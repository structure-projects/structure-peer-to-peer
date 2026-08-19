# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project intent

`structure-peer-to-peer` is the **client side** of a privately-operated P2P mesh network.
Tailscale is the underlying driver — this repo does not reimplement WireGuard or the coordination
protocol, it wraps and distributes the Tailscale client for every target platform:

| Distribution | Provisioning model |
|---|---|
| Desktop (Windows / macOS / Ubuntu) | User logs into **IAM**, client then pulls its config (login server, auth key, routes) from the management backend |
| Mobile (iOS / Android) | Same as desktop — IAM login then backend config pull |
| CLI | **Auth key only** — no IAM login, no backend call. Key comes from a flag / env / config file |
| Docker | Auth key via env, same as CLI |

The control plane is **not** in this repo. It lives in the sibling repo
`../structure-peer-to-peer-server` (Headscale, pinned to `headscale/headscale:0.25`, plus a
management API/UI). Read that repo's `CLAUDE.md` before touching anything that talks to the
server — it documents the Headscale API surface, the ACL/permissions model, and the OIDC path.

**Current state: Phase 1 (Go core + CLI + Docker).** Desktop (Tauri 2 + Go sidecar) is Phase 2 and
mobile is Phase 3; neither exists yet. Windows is deliberately unsupported in Phase 1 —
`internal/paths/paths_unsupported.go` fails loudly rather than guessing at path and signal
semantics.

## Commands

```bash
make deps      # download the pinned tailscale/tailscaled into ./bin (needed before start)
make build     # -> bin/stp2p
make test      # go test -race -coverprofile=coverage.out ./...
make lint      # golangci-lint run ./... (falls back to `go run` when not installed)
make fmt       # gofmt -w . && go mod tidy
make verify    # check-no-secrets.sh + verify-phase1.sh
make cross     # compile-check darwin/linux x arm64/amd64 — the real build-tag check
make dist      # cross-compile and package into dist/*.tar.gz + SHA256SUMS
sudo make connectivity   # real daemon + socket; joins the mesh only when a key is present
```

```bash
go test -race ./internal/controller/...            # one package
go test -race -run TestStartFetchesConfig ./internal/controller/...   # one test
GOOS=linux go build ./...                          # cross-compile check (build tags)
```

Running it (mutating commands require root; read-only ones must never require it):

```bash
sudo bin/stp2p start                # resolve binaries -> fetch NodeConfig -> start daemon -> up
bin/stp2p status --json | jq .       # unprivileged read
bin/stp2p debug                      # paths, binaries, daemon, status, problems
sudo bin/stp2p stop
```

## Architecture

One binary, `stp2p`, assembled in `cmd/stp2p` (cobra wiring only — no logic there) around a single
orchestration facade:

```
cmd/stp2p ──> internal/controller.Controller ──> internal/daemon.Supervisor   (tailscaled lifecycle)
                     │                       ──> internal/tsclient.Client     (the `tailscale` CLI)
                     │                       ──> internal/provision.Provisioner (where the key comes from)
                     │                       ──> internal/binary.Resolver     (where the binaries are)
                     └── implements pkg/p2papi.Service
```

Facts that are not obvious from any single file:

- **`Controller` is the only orchestrator.** Every consumer — CLI today, the Phase 2 Tauri sidecar
  and mobile shims later — goes through `pkg/p2papi.Service`, which `Controller` implements. All of
  its collaborators are injected via `controller.Options`, so the whole flow is testable with no
  root, no daemon, and no tailscale binaries (see `controller_test.go`).
- **`internal/` vs `pkg/` is load-bearing.** Go's own visibility rule is what keeps the desktop and
  mobile surface down to `pkg/p2papi`. `NodeConfig` deliberately lives in `internal/provision` so
  the unsettled management-API shape is not a published contract.
- **Credentials are fetched *before* the daemon starts** in `Controller.Start`. Reversing that
  leaves an orphaned daemon with no session when a key is missing.
- **Error codes are assigned in `internal/controller/errors.go`**, not in `cmd/`, so the Phase 2
  socket server classifies failures identically to the CLI. Every subcommand answers with the same
  envelope: `{apiVersion, ok, data, error{code,message}}`.
- **Client vs. gateway is one code path.** `config.Validate()` requires `advertiseRoutes` non-empty
  for `mode: gateway` and empty for `mode: client`; `upConfig` passes `Reset: true` so switching
  roles clears the previous role's routes. Docker mirrors this: the two compose stacks differ only
  in `TS_EXTRA_ARGS`.
- **Platform differences are build-tagged, not branched at runtime**: `internal/paths/paths_darwin.go`
  applies the `/private/var` rewrite, `paths_linux.go` passes through, `paths_unsupported.go` errors.
- **Status is a hand-rolled DTO** (`internal/tsclient/status.go`) parsed from `tailscale status --json`.
  Importing `tailscale.com/ipn/ipnstate` would drag in most of the Tailscale module graph; a local
  struct also ignores new upstream fields instead of breaking the build.
- **The binary resolver drops the working directory when euid is 0** (`internal/binary/alongside.go`).
  Mutating commands need root, and searching `./tailscaled` as root would execute whatever a writable
  current directory contains. The documented workflow `sudo bin/stp2p start` is unaffected because the
  directory holding `stp2p` is searched first.
- **Every blocking call is bounded.** `tailscale up` waits forever by default, so against an
  unreachable control plane `stp2p start` looked hung with no output; `tsclient.DefaultUpTimeout`
  caps it, as `daemon.DefaultReadyTimeout` caps the socket poll. Neither is a config key yet — both
  are injectable, and get promoted if they ever flake.
- **The pinned tailscale version is enforced two different ways** (`scripts/install-binaries.sh`).
  Linux gets the static tarball checked against a committed digest; macOS has no upstream tarball and
  Homebrew cannot be version-pinned, so it builds the exact tag with `go install` and relies on the Go
  checksum database. `make deps` refuses a version other than the pin unless
  `TAILSCALE_ALLOW_UNPINNED=1`.
- **Windows is excluded from `TARGETS` and every CI matrix because it does not compile,** not because
  it is untested. Adding it means writing `paths_windows.go` and a service supervisor, which is
  Phase 2 work.



These are the working prototypes this repo is meant to productize. Read them rather than
inventing a new approach.

### `/Users/chuck/vpn_macos_m1/` — native desktop reference (macOS arm64)

`tailscale-vpn.sh` (~700 lines) is the de-facto spec for the native client's supervisor logic.
The important, non-obvious behaviors it encodes:

- **Ships `tailscale` + `tailscaled` binaries alongside the wrapper.** The client is expected to
  bundle and supervise its own daemon, not depend on a system-installed Tailscale.
- **The CLI talks to the daemon over a unix socket, which must be selected explicitly.** The script
  exports `TAILSCALE_SOCKET`, but **tailscale 1.92.3 ignores that env var** — verified against the
  real binary. Only `tailscale --socket=<path>` works, otherwise the CLI silently uses
  `/var/run/tailscaled.socket` and may hit a different daemon. `internal/tsclient/socket.go`
  prepends the flag to every invocation, and a test asserts it is never omitted.
- **macOS rewrites every `/var` path to `/private/var`.** State dir, run dir, socket, PID file and
  log file all get `sed`-prefixed on Darwin. Getting this wrong is the most common breakage.
- **A symlink `/var/run/tailscaled.socket -> <run_dir>/tailscaled.sock` is created deliberately**
  (`fix-symlink` subcommand exists just for repairing it) because some consumers look for the
  legacy path. Our own code always passes `--socket`, so the symlink is a convenience for
  third-party tooling only — `Controller.Start` warns and continues if it cannot be created.
- Config resolution order is layered: built-in defaults → `/etc/tailscale/env.conf` (system) →
  `./.tailscale.env` (per-install) → `TAILSCALE_*` env vars. Preserve this precedence; the
  backend-pulled config should land in the system/per-install layer, not be hardcoded.
- Shutdown is escalating (`kill` → wait → `kill -9`) and cleans up the socket and PID file,
  because a stale socket blocks the next start.

### `structure-pro/docker-compose/dev-ops-tools/{netclient,netgateway}` — container reference

Both use `tailscale/tailscale:latest` with `network_mode: host`, `privileged: true`,
`cap_add: [NET_ADMIN, SYS_MODULE, NET_RAW]`, and mount `/dev/net/tun` plus a host dir for
`/var/lib/tailscale`. **The only meaningful difference between client and gateway is
`TS_EXTRA_ARGS`:**

- `netclient`: `--login-server=... --accept-dns=false --accept-routes`
- `netgateway`: adds `--advertise-routes=172.24.0.0/16` — this is what makes a node a subnet
  router. Keep client/gateway as one codepath differing by config, not two implementations.

`scripts/init.sh` in each creates `./data/tailscale` and then sources a shared
`../../../scripts/gen_service_yaml.sh` helper from the `structure-pro` monorepo — it only works
from within that repo's directory layout.

## Configuration surface shared across all distributions

Every distribution ends up setting the same handful of knobs; keep one config schema and map it
to native flags vs. `TS_*` env vars per target:

| Concept | Native flag | Docker env |
|---|---|---|
| Control plane URL | `--login-server` | inside `TS_EXTRA_ARGS` |
| Pre-auth key | `--authkey` | `TS_AUTHKEY` |
| State location | `--state=<dir>/tailscaled.state` | `TS_STATE_DIR` |
| Accept pushed routes | `--accept-routes` | inside `TS_EXTRA_ARGS` |
| DNS takeover | `--accept-dns=false` (off everywhere today) | inside `TS_EXTRA_ARGS` |
| Advertise subnet (gateway) | `--advertise-routes=<cidr>` | inside `TS_EXTRA_ARGS` |
| WireGuard port | `--port` (41641) | host network |

Production login server observed in all reference configs: `https://api.network.structured.cn`.
The server repo's dev deployment uses a LAN `server_url` instead, so this must always be
configurable, never compiled in. Node addresses come from `100.64.0.0/10`.

## IAM integration (design constraint, not yet built)

Authentication is **not** owned by `structure-iam`. Per that project's README, the auth center
(`structure-oauth`) was moved to the **Portal**, which provides OAuth 2.0 / OIDC / SAML 2.0 /
CAS 3.0 / LDAP / social / MFA; IAM only consumes the resulting token. So the desktop/mobile login
flow is: client → Portal auth → token → P2P management backend → mesh config.

Headscale also has its own OIDC block (commented out in the server repo). **These are two
different sources of truth for identity** — the server repo's `CLAUDE.md` flags this as an
undecided architectural choice. Do not assume one; check before wiring.

The requirement is explicitly that key acquisition stays **pluggable**: automatic pull from the
backend *and* manual key entry must both be supported. Design the config layer with that seam
from the start rather than retrofitting it.

## Secrets

The reference `.env` files and `tailscale-vpn.sh` contain **live pre-auth keys** in plaintext.
Do not copy those values into this repo, into examples, or into commits. `.env` is gitignored;
ship `.example` files with placeholders only. Tailscale/Headscale state directories hold private
keys and must never be committed.

`scripts/check-no-secrets.sh` enforces this over tracked files and runs as part of `make verify`.
It knows two kinds of legitimate false positive: values in its `allowed_values` allowlist (which
must be obviously fake to a human, e.g. `tskey-auth-example`), and node keys whose hex is one digit
repeated 64 times, which is how the `internal/tsclient/testdata` fixtures are written. Add to the
allowlist only when the value is unmistakably not a credential. `stp2p config` redacts the auth key
so its output can be pasted into a bug report.

## Shared organization rule sets

`../structure-agent-rules` (`VERSION` 0.2.0) holds the org's stack-specific agent rules and wikis,
installed per-project rather than globally. The `gin`, `tauri` and `react` stacks are **already
installed here** (see `.structure-agent-rules.manifest`), which is why `wiki/`, `changes/`,
`.claude/skills/` and `.claude/commands/` are tracked. The org workflow expects a change proposal
under `changes/proposals/` before coding — honour it.

Re-run or extend the install with:

```bash
../structure-agent-rules/install.sh --target . --stacks <stack list> [--commands]
```

The `gin` rules apply even though there is no HTTP server yet: they are the org's Go conventions
(`cmd/` assembly only, interface and implementation never in the same file, viper + zap + testify).
Deliberate deviations: no `gorm`/`gin`/`swag`/`wire` (this is a supervisor, not a service) and no
`.air.toml`. `gin` becomes literal in Phase 2 when `stp2p serve` exposes a local API to Tauri.

Stacks still to install: `cross-platform/mobile/flutter`, `cross-platform/native/{android,ios}` at
Phase 3. Note `../structure-flutter` also exists in the org and may already provide mobile
scaffolding.