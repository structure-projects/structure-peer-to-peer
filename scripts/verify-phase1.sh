#!/usr/bin/env bash
#
# Phase 1 smoke test: everything that can be checked without a live control plane.
#
# Run as an ordinary user. The privileged end-to-end path (start -> status -> stop)
# needs root, a reachable control plane and a real pre-auth key, so it only runs
# when explicitly asked for:
#
#   sudo TAILSCALE_AUTHKEY=tskey-... STP2P_VERIFY_LIVE=1 ./scripts/verify-phase1.sh
#
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

BIN="./bin/stp2p"
failures=0
skipped=0

pass() { printf '  ok    %s\n' "$*"; }
fail() { printf '  FAIL  %s\n' "$*" >&2; failures=$((failures + 1)); }
skip() { printf '  skip  %s\n' "$*"; skipped=$((skipped + 1)); }
step() { printf '\n== %s\n' "$*"; }

# Runs a command expecting a specific exit code, so both success and the
# deliberate failure paths (root gating) are assertable the same way.
# Leaves the combined output in $OUT for the caller to inspect.
OUT=""
expect_exit() {
  local want="$1" label="$2"
  shift 2
  local status
  OUT="$("$@" 2>&1)" && status=0 || status=$?
  if [[ "$status" -eq "$want" ]]; then
    pass "$label"
    return 0
  fi
  fail "$label (exit ${status}, wanted ${want})"
  printf '%s\n' "$OUT" >&2
  return 1
}

step "toolchain"
command -v go >/dev/null && pass "go $(go version | awk '{print $3}')" || { fail "go is not installed"; exit 1; }
if command -v jq >/dev/null; then
  have_jq=1
  pass "jq present"
else
  have_jq=0
  skip "jq absent — JSON payloads will only be checked for parseability by go"
fi

step "formatting and vet"
unformatted="$(gofmt -l . | grep -v '^$' || true)"
if [[ -z "$unformatted" ]]; then
  pass "gofmt clean"
else
  fail "gofmt: $(printf '%s' "$unformatted" | tr '\n' ' ')"
fi
if go vet ./... >/tmp/stp2p-vet.log 2>&1; then
  pass "go vet"
else
  fail "go vet — see /tmp/stp2p-vet.log"
fi

step "build"
if go build -o "$BIN" ./cmd/stp2p; then
  pass "host build -> ${BIN}"
else
  fail "host build"
  exit 1
fi
# The per-OS files in internal/paths and internal/daemon are build-tagged, so a
# Linux build is the only thing that proves the tags are consistent.
crossdir="$(mktemp -d)"
trap 'rm -rf "$crossdir"' EXIT
if GOOS=linux GOARCH=amd64 go build -o "${crossdir}/" ./... ; then
  pass "cross build linux/amd64"
else
  fail "cross build linux/amd64 — check //go:build tags"
fi

step "read-only commands work unprivileged"
for cmd in version config status ps debug; do
  expect_exit 0 "stp2p ${cmd}" "$BIN" "$cmd" || true
done

step "JSON envelope"
for cmd in version config status ps debug; do
  payload="$("$BIN" "$cmd" --json 2>/dev/null || true)"
  if [[ "$have_jq" -eq 1 ]]; then
    if printf '%s' "$payload" | jq -e '.apiVersion == "v1alpha1" and .ok == true and (.error | not)' >/dev/null 2>&1; then
      pass "stp2p ${cmd} --json"
    else
      fail "stp2p ${cmd} --json: bad envelope"
      printf '%s\n' "$payload" >&2
    fi
  elif printf '%s' "$payload" | grep -q '"apiVersion": "v1alpha1"'; then
    pass "stp2p ${cmd} --json (shallow check)"
  else
    fail "stp2p ${cmd} --json: no apiVersion"
  fi
done

step "auth key never appears in output"
# Assembled at runtime so this script does not itself look like a leaked key to
# scripts/check-no-secrets.sh.
probe="tskey-auth-verifyprobe$(printf '%016d' 0)"
if "$BIN" config --json --auth-key "$probe" 2>&1 | grep -q "$probe"; then
  fail "config leaked the auth key"
else
  pass "config redacts the auth key"
fi

step "mutating commands require root"
if [[ "$(id -u)" -eq 0 ]]; then
  skip "running as root — root gating is covered by cmd/stp2p tests"
else
  for cmd in start stop restart kill-all fix-symlink; do
    if expect_exit 1 "stp2p ${cmd} refused" "$BIN" "$cmd"; then
      printf '%s' "$OUT" | grep -q 'must run as root' \
        || fail "stp2p ${cmd}: message does not mention root"
    fi
  done
  envelope="$("$BIN" start --json 2>/dev/null || true)"
  if [[ "$have_jq" -eq 1 ]]; then
    if printf '%s' "$envelope" | jq -e '.ok == false and .error.code == "needs_root"' >/dev/null 2>&1; then
      pass "refusal is a needs_root envelope on stdout"
    else
      fail "refusal envelope wrong: ${envelope}"
    fi
  else
    printf '%s' "$envelope" | grep -q 'needs_root' \
      && pass "refusal mentions needs_root" \
      || fail "refusal envelope wrong: ${envelope}"
  fi
fi

step "config validation"
# The client/gateway split is a single code path guarded by this check; if it ever
# stops failing, a client could silently advertise routes.
if "$BIN" config --mode client --advertise-routes 10.0.0.0/24 >/dev/null 2>&1; then
  fail "client with advertise-routes was accepted"
else
  pass "client with advertise-routes rejected"
fi
if "$BIN" config --mode gateway >/dev/null 2>&1; then
  fail "gateway without advertise-routes was accepted"
else
  pass "gateway without advertise-routes rejected"
fi
if "$BIN" config --provisioner backend >/dev/null 2>&1; then
  pass "provisioner: backend validates (fails only at use)"
else
  fail "provisioner: backend must validate so config can be staged before the server exists"
fi

step "bundled binaries"
for name in tailscale tailscaled; do
  if [[ -x "./bin/${name}" ]]; then
    pass "bin/${name}"
  else
    skip "bin/${name} missing — run make deps before any live test"
  fi
done

step "docker compose files"
if command -v docker >/dev/null; then
  for stack in client gateway; do
    if (cd "docker/${stack}" && TS_AUTHKEY=placeholder TS_EXTRA_ARGS=--login-server=https://example.invalid \
        docker compose config >/dev/null 2>&1); then
      pass "docker/${stack} compose config"
    else
      fail "docker/${stack} compose config"
    fi
  done
else
  skip "docker absent — compose files unverified"
fi

if [[ "${STP2P_VERIFY_LIVE:-0}" == "1" ]]; then
  step "live end-to-end"
  if [[ "$(id -u)" -ne 0 ]]; then
    fail "STP2P_VERIFY_LIVE=1 needs root"
  else
    expect_exit 0 "stp2p start" "$BIN" start || true
    if [[ "$have_jq" -eq 1 ]]; then
      state="$("$BIN" status --json | jq -r '.data.backendState')"
    else
      state="$("$BIN" status --json | grep -o '"backendState": "[^"]*"' | cut -d'"' -f4)"
    fi
    [[ "$state" == "Running" ]] && pass "backendState == Running" || fail "backendState == ${state}"
    expect_exit 0 "stp2p stop" "$BIN" stop || true
  fi
else
  step "live end-to-end"
  skip "set STP2P_VERIFY_LIVE=1 (as root, with a real key) to exercise the mesh"
fi

printf '\n'
if [[ "$failures" -ne 0 ]]; then
  printf 'verify-phase1: %d check(s) failed, %d skipped\n' "$failures" "$skipped" >&2
  exit 1
fi
printf 'verify-phase1: all checks passed (%d skipped)\n' "$skipped"
