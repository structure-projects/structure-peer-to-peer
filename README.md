# structure-peer-to-peer

Client side of a privately-operated peer-to-peer mesh network. Tailscale is the underlying driver
and a self-hosted [Headscale](https://headscale.net) instance is the control plane; this repo does
not reimplement WireGuard or the coordination protocol. It bundles, supervises and configures the
official Tailscale client for every target platform.

`stp2p` is a single Go binary that serves the CLI today and, in later phases, backs the desktop and
mobile clients through the same interface.

| Distribution | Status | How it gets its key |
|---|---|---|
| CLI (macOS arm64, Linux) | **available** | auth key from flag / env / config file |
| Docker client + gateway | **available** | `TS_AUTHKEY` env |
| Desktop (Windows / macOS / Ubuntu) | Phase 2 — Tauri 2 + Go sidecar | portal login, then pull from the management API |
| Mobile (iOS / Android) | Phase 3 | same as desktop |

## Quickstart

Requires Go 1.24+, and root for the commands that touch the daemon.

```bash
make deps     # fetch the pinned tailscale/tailscaled into ./bin
make build    # -> bin/stp2p

cp configs/config.example.yaml configs/config.yaml   # gitignored; edit loginServer
sudo bin/stp2p start --auth-key "$TAILSCALE_AUTHKEY"
bin/stp2p status
sudo bin/stp2p stop
```

Run it as `bin/stp2p`, not from a copy elsewhere: the daemon binaries are looked up next to the
executable first, and when running as root the current directory is deliberately **not** searched, so
a writable working directory cannot supply the `tailscaled` that root then executes.

`make deps` installs one pinned version and refuses anything else. On Linux it downloads the static
tarball and checks it against a digest committed in `scripts/tailscale-checksums.txt`; upstream's own
`.sha256` sidecar travels the same TLS channel as the tarball, so it detects corruption rather than a
compromised origin. Upstream publishes no macOS tarball and Homebrew cannot be held at a version, so
on macOS the pinned tag is built from source with `go install tailscale.com/cmd/…@vX.Y.Z`, where the
Go checksum database is the integrity guarantee. To move the pin, bump `VERSION` in
`scripts/install-binaries.sh` and add the new digests (the file documents how to regenerate them).

A node that advertises routes — a gateway — is the same binary with one extra setting:

```bash
sudo bin/stp2p start --mode gateway --advertise-routes 172.24.0.0/16
```

Routes must also be approved on the control plane, and the host needs `net.ipv4.ip_forward=1`.

### Commands

Mutating commands require root. Read-only commands never do, and every command accepts `--json`.

| Command | |
|---|---|
| `start` / `stop` / `restart` | daemon lifecycle plus `tailscale up`/`down` |
| `status` | node and tailnet state, with a peer table |
| `ps` | the local `tailscaled` process only |
| `debug` (`doctor`) | paths, binaries, daemon, status, and a list of concrete problems |
| `kill-all` | terminate every `tailscaled` and clear stale sockets |
| `fix-symlink` | repair the legacy `/var/run/tailscaled.socket` |
| `config` | the effective configuration, auth key redacted |
| `version` | version, commit, build date, API version |

`--json` output uses one envelope for every command, so a consumer does not special-case per
command:

```json
{ "apiVersion": "v1alpha1", "ok": true, "data": {}, "error": { "code": "", "message": "" } }
```

## Docker

The official `tailscale/tailscale` image is used as-is — see `docker/README.md` for why there is no
custom image. Client and gateway differ only in `TS_EXTRA_ARGS`.

```bash
cd docker/client            # or docker/gateway
cp .env.example .env        # set TS_AUTHKEY; .env is gitignored
docker compose up -d
docker exec tailscale-client tailscale status
```

Linux hosts only: `network_mode: host` and `/dev/net/tun` do not work under Docker Desktop's VM.

## Building and releasing

```bash
make cross    # compile-check every supported target, producing nothing
make dist     # cross-compile and package into dist/*.tar.gz + SHA256SUMS
```

Targets are `darwin/{arm64,amd64}` and `linux/{amd64,arm64}` — every platform Phase 1 claims to
support. Windows is absent because it does not compile: `internal/daemon` is built only for
`darwin || linux`. It arrives with the Phase 2 desktop client, which needs a Windows Service helper
anyway. Override with `make dist TARGETS="linux/amd64"`.

Each archive mirrors the repository layout, because the binary resolver looks next to the executable
first:

```
stp2p_<version>_<os>_<arch>/
  bin/stp2p
  scripts/install-binaries.sh      # run this to fetch the pinned tailscale binaries
  scripts/tailscale-checksums.txt
  README.md  LICENSE
```

The `tailscale` binaries are deliberately not bundled: that would triple the download for something
upstream already distributes, and it would make this repo responsible for redistributing them.

Pushing a `v*` tag runs `.github/workflows/release.yml`, which tests, packages with `VERSION` set to
the tag, and publishes the archives and `SHA256SUMS` with `gh release create --verify-tag`.

## Continuous integration

`.github/workflows/ci.yml` runs on macOS and Linux:

| Job | |
|---|---|
| `test` | gofmt, `go vet`, `make test`, and a floor on total coverage |
| `lint` | `make lint`, so CI and a developer's machine use the same pinned golangci-lint |
| `secrets` | `scripts/check-no-secrets.sh` over tracked files |
| `cross` | `make cross` and `make dist` — the only real check that the build tags stay consistent |
| `smoke` | `make deps` (cached) then `make verify` |
| `connectivity` | `scripts/verify-connectivity.sh` as root |

The connectivity job is the end-to-end check. Its first tier needs no credentials: it starts the real
`tailscaled`, asserts the daemon is up and its socket is reachable over `--socket=`, that `start`
against an unreachable control plane reports rather than hangs, and that `stop` cleans up and is
idempotent. The second tier joins the real mesh, waits for `BackendState: Running`, checks the
assigned address is inside `100.64.0.0/10`, and pings `STP2P_PEER` if one is configured. It needs
repository secrets and is **skipped, not failed,** when they are absent — a pull request from a fork
gets no secrets and must still exercise the first tier.

| | |
|---|---|
| `secrets.TAILSCALE_AUTHKEY` | a pre-auth key for the CI tailnet |
| `vars.STP2P_LOGIN_SERVER` | the control-plane URL |
| `vars.STP2P_PEER` | optional; a hostname to ping |

The script sandboxes its state under a temp directory, restores `/var/run/tailscaled.socket` to
whatever it pointed at, and never calls `kill-all`, so it is safe to run on a machine with its own
`tailscaled`:

```bash
sudo make connectivity
```

## Configuration

Layered, lowest precedence first:

```
defaults -> config file -> /etc/tailscale/env.conf -> ./.tailscale.env -> TAILSCALE_* env -> CLI flags
```

See `configs/config.example.yaml` for the full schema and `configs/README.md` for details. The
control-plane URL is never compiled in.

Where the auth key comes from is a pluggable seam (`internal/provision.Provisioner`):

| `provisioner:` | |
|---|---|
| `manual` | flag / env / config file. All the CLI and Docker need |
| `file` | a pre-seeded `NodeConfig` JSON document |
| `mock` | tests |
| `backend` | pull from the management API. **Not implemented** — config validates, `start` fails with a clear message |

The management backend does not exist yet; `internal/provision/backend_contract.md` specifies the
API and OAuth flow it must satisfy so the server side has a target.

## Architecture

```
cmd/stp2p          cobra wiring and output rendering, no logic
internal/
  controller       the one orchestrator; implements pkg/p2papi.Service
  daemon           tailscaled lifecycle: start, poll, escalating stop, cleanup
  tsclient         wrapper over the `tailscale` CLI, always with --socket
  provision        where a NodeConfig comes from (manual / file / mock / backend)
  binary           locates the bundled tailscale binaries
  config           layered load and cross-validation
  paths            platform path resolution, build-tagged per OS
pkg/p2papi         the only package desktop and mobile shims may import
```

Everything under `internal/` is free to change; `pkg/p2papi` is the contract. Client and gateway are
one code path throughout, differing only by configuration.

## Development

```bash
make test     # go test -race -coverprofile=coverage.out ./...
make lint     # golangci-lint run ./...
make verify   # secret scan + phase 1 smoke test
```

`make connectivity` (as root) additionally exercises the real daemon; see
[Continuous integration](#continuous-integration).

The controller and its collaborators are injected, so the full start/stop flow is tested without
root, without a daemon, and without the tailscale binaries.

**Never commit a real pre-auth key.** `.env` and `configs/config.yaml` are gitignored, examples
carry placeholders only, and `scripts/check-no-secrets.sh` (part of `make verify`) fails the build
on anything key-shaped in a tracked file.

## Roadmap

- **Phase 1 — done:** Go core, CLI, Docker client and gateway; macOS arm64 and Linux.
- **Phase 2:** Tauri 2 desktop app driving `stp2p` as a sidecar, a privileged helper
  (launchd / systemd / Windows Service) so the GUI need not run as root, Windows path support, and
  portal login (authorization code + PKCE, loopback redirect) wired to the management API.
- **Phase 3:** mobile clients.

## License

See [LICENSE](LICENSE).
