#!/usr/bin/env bash
#
# Connectivity checks for a real host: does stp2p actually bring up tailscaled,
# reach it over the socket, and read its state back — on this OS, with these
# binaries. This is what the unit tests cannot prove, because they run against
# fakes with no daemon at all.
#
# Two tiers:
#
#   local  always runs. No control plane and no credentials: `tailscale up` is
#          pointed at an unreachable address and expected to fail, which leaves a
#          healthy unauthenticated daemon behind — exactly the state that proves
#          the supervisor, the socket path and the status parser all work.
#
#   live   runs only when TAILSCALE_AUTHKEY and STP2P_LOGIN_SERVER are both set.
#          Joins the real mesh, waits for Running, and optionally pings a peer.
#          Skipped cleanly when the credentials are absent, so a fork without
#          repository secrets still gets the local tier.
#
# Needs root, because tailscaled creates a tunnel interface:
#
#   sudo ./scripts/verify-connectivity.sh
#   sudo -E STP2P_PEER=some-node ./scripts/verify-connectivity.sh   # live tier
#
# State, run and log directories are redirected into a temporary directory, so a
# run never touches an existing installation's state.

set -uo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

BIN="./bin/stp2p"
failures=0
skipped=0
WORK=""
SAVED_SYMLINK=""
HAD_SYMLINK=0

pass() { printf '  ok    %s\n' "$*"; }
fail() { printf '  FAIL  %s\n' "$*" >&2; failures=$((failures + 1)); }
skip() { printf '  skip  %s\n' "$*"; skipped=$((skipped + 1)); }
step() { printf '\n== %s\n' "$*"; }

# Reads one field out of an envelope. jq when available; otherwise a flat grep,
# which is enough for the scalar fields this script asserts on. `// empty` is
# avoided deliberately: jq's alternative operator treats false as absent, which
# would turn every "must be false" assertion into a silent pass.
field() {
  local path="$1" json="$2" key
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$json" | jq -r "$path" 2>/dev/null | sed 's/^null$//'
    return
  fi
  key="${path##*.}"
  printf '%s' "$json" | grep -o "\"${key}\": *\"\{0,1\}[^\",}]*" | head -n1 | sed 's/.*: *"\{0,1\}//'
}

# Leaves the host as it was found: our daemon stopped, our temp state gone, and
# the legacy symlink pointing wherever it pointed before. Start rewrites that
# symlink, and on a developer machine it may well have belonged to a real daemon.
cleanup() {
  if [[ -x "$BIN" ]]; then
    "$BIN" stop >/dev/null 2>&1 || true
  fi

  local link=/var/run/tailscaled.socket current
  current="$(readlink "$link" 2>/dev/null || true)"
  if [[ -n "$WORK" && -n "$current" && "$current" == *"$WORK"* ]]; then
    if [[ "$HAD_SYMLINK" -eq 1 ]]; then
      ln -sfn "$SAVED_SYMLINK" "$link" 2>/dev/null || true
    else
      rm -f "$link" 2>/dev/null || true
    fi
  fi

  [[ -n "$WORK" ]] && rm -rf "$WORK"
  return 0
}
trap cleanup EXIT

step "preconditions"
if [[ "$(id -u)" -ne 0 ]]; then
  printf 'error: this script must run as root; tailscaled needs to create a tunnel interface\n' >&2
  printf '       try: sudo %s\n' "$0" >&2
  exit 1
fi
pass "running as root"

for name in stp2p tailscale tailscaled; do
  if [[ -x "./bin/${name}" ]]; then
    pass "bin/${name}"
  else
    printf 'error: bin/%s is missing; run `make build && make deps` first\n' "$name" >&2
    exit 1
  fi
done

WORK="$(mktemp -d)"
export TAILSCALE_STATE_DIR="${WORK}/state"
export TAILSCALE_RUN_DIR="${WORK}/run"
export TAILSCALE_LOG_FILE="${WORK}/tailscaled.log"
mkdir -p "$TAILSCALE_STATE_DIR" "$TAILSCALE_RUN_DIR"
pass "sandboxed state in ${WORK}"

if link_target="$(readlink /var/run/tailscaled.socket 2>/dev/null)"; then
  HAD_SYMLINK=1
  SAVED_SYMLINK="$link_target"
  pass "recorded the existing legacy symlink for restoration"
fi

step "binaries are resolvable by stp2p itself"
debug="$("$BIN" debug --json 2>/dev/null)"
for name in tailscale tailscaled; do
  if command -v jq >/dev/null 2>&1; then
    found="$(printf '%s' "$debug" | jq -r --arg n "$name" '.data.binaries[] | select(.name == $n) | .found')"
  else
    # "name": "tailscale" cannot match the tailscaled entry: the closing quote is
    # part of the pattern.
    found="$(printf '%s' "$debug" | grep -A3 "\"name\": \"${name}\"" \
      | grep -o '"found": [a-z]*' | head -n1 | awk '{print $2}')"
  fi
  if [[ "$found" == "true" ]]; then
    pass "resolved ${name}"
  else
    fail "stp2p cannot resolve ${name}"
  fi
done

step "local tier: daemon comes up and answers over its socket"
# 127.0.0.1:1 refuses immediately, but `tailscale up` keeps retrying until its own
# timeout, so this deliberately takes up to tsclient.DefaultUpTimeout.
export TAILSCALE_LOGIN_SERVER="http://127.0.0.1:1"
# Assembled at runtime so this file does not itself look like a leaked key to
# scripts/check-no-secrets.sh. The value is irrelevant — nothing can validate it.
bogus_key="$(printf '0123456789abcdef%.0s' 1 2 3)"

printf '  ...  waiting for `tailscale up` to time out against an unreachable control plane\n'
if TAILSCALE_AUTHKEY="$bogus_key" "$BIN" start >"${WORK}/start.log" 2>&1; then
  fail "start succeeded against an unreachable control plane, which cannot be right"
else
  pass "start reported the unreachable control plane instead of hanging"
fi

status="$("$BIN" status --json 2>/dev/null)"
if [[ "$(field '.data.daemonRunning' "$status")" == "true" ]]; then
  pass "daemon is running"
else
  fail "daemon is not running after start"
  printf '%s\n' "$status" >&2
  tail -20 "${WORK}/start.log" >&2 || true
fi

socket="$(field '.data.socket' "$status")"
if [[ -n "$socket" && -S "$socket" ]]; then
  pass "socket exists at ${socket}"
else
  fail "socket missing at '${socket}'"
fi

# An unauthenticated daemon is the expected outcome: it proves the CLI reached the
# daemon and the status parser understood the answer.
backend="$(field '.data.backendState' "$status")"
case "$backend" in
  NeedsLogin|Starting|NoState|Stopped)
    pass "backendState is ${backend}, so the CLI reached the daemon" ;;
  "")
    fail "backendState is empty; the CLI could not read the daemon state" ;;
  *)
    fail "unexpected backendState ${backend} with no control plane" ;;
esac

if [[ "$(field '.data.running' "$("$BIN" ps --json 2>/dev/null)")" == "true" ]]; then
  pass "ps sees the daemon process"
else
  fail "ps does not see the daemon process"
fi

step "local tier: stop cleans up"
if "$BIN" stop >/dev/null 2>&1; then
  pass "stop"
else
  fail "stop"
fi
if [[ -n "$socket" && -e "$socket" ]]; then
  fail "socket ${socket} survived stop, which blocks the next start"
else
  pass "socket removed"
fi
if [[ "$(field '.data.daemonRunning' "$("$BIN" status --json 2>/dev/null)")" == "false" ]]; then
  pass "status reports the node stopped"
else
  fail "status still reports the daemon running after stop"
fi
if "$BIN" stop >/dev/null 2>&1; then
  pass "stop is idempotent"
else
  fail "a second stop failed; stopping a stopped node must not be an error"
fi

step "live tier: real mesh"
if [[ -z "${TAILSCALE_AUTHKEY:-}" || -z "${STP2P_LOGIN_SERVER:-}" ]]; then
  skip "set TAILSCALE_AUTHKEY and STP2P_LOGIN_SERVER to join the real mesh"
else
  export TAILSCALE_LOGIN_SERVER="$STP2P_LOGIN_SERVER"
  export TAILSCALE_HOSTNAME="${TAILSCALE_HOSTNAME:-stp2p-ci-$(uname -s | tr '[:upper:]' '[:lower:]')-$$}"

  if "$BIN" start >"${WORK}/live.log" 2>&1; then
    pass "start joined ${STP2P_LOGIN_SERVER} as ${TAILSCALE_HOSTNAME}"
  else
    fail "start failed"
    tail -30 "${WORK}/live.log" >&2 || true
  fi

  state=""
  ipv4=""
  for _ in $(seq 1 30); do
    live="$("$BIN" status --json 2>/dev/null)"
    state="$(field '.data.backendState' "$live")"
    ipv4="$(field '.data.ipv4' "$live")"
    [[ "$state" == "Running" ]] && break
    sleep 2
  done

  if [[ "$state" == "Running" ]]; then
    pass "backendState == Running"
  else
    fail "backendState == ${state:-unknown} after 60s"
  fi

  # 100.64.0.0/10 is the only range the control plane hands out, so an address
  # outside it means we are talking to something unexpected.
  case "$ipv4" in
    100.6[4-9].*|100.[7-9][0-9].*|100.1[0-1][0-9].*|100.12[0-7].*)
      pass "assigned ${ipv4} from 100.64.0.0/10" ;;
    "")
      fail "no IPv4 was assigned" ;;
    *)
      fail "assigned ${ipv4}, which is outside 100.64.0.0/10" ;;
  esac

  if [[ -n "${STP2P_PEER:-}" ]]; then
    socket="$(field '.data.socket' "$("$BIN" status --json 2>/dev/null)")"
    if ./bin/tailscale --socket="$socket" ping -c 3 "$STP2P_PEER" >"${WORK}/ping.log" 2>&1; then
      pass "reached peer ${STP2P_PEER}"
      grep -m1 'pong' "${WORK}/ping.log" | sed 's/^/        /' || true
    else
      fail "could not reach peer ${STP2P_PEER}"
      tail -5 "${WORK}/ping.log" >&2 || true
    fi
  else
    skip "set STP2P_PEER to a peer hostname to test end-to-end reachability"
  fi

  if "$BIN" stop >/dev/null 2>&1; then
    pass "stop left the mesh"
  else
    fail "stop"
  fi
fi

printf '\n'
if [[ "$failures" -ne 0 ]]; then
  printf 'verify-connectivity: %d check(s) failed, %d skipped\n' "$failures" "$skipped" >&2
  exit 1
fi
printf 'verify-connectivity: all checks passed (%d skipped)\n' "$skipped"
