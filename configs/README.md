# Configuration

## Files

| File | Purpose |
|---|---|
| `config.example.yaml` | Full annotated schema. Copy to `config.yaml` and edit. |
| `node.example.json` | A `NodeConfig` document for `provisioner: file`. |

`config.yaml` and `node.json` are gitignored — only the `.example.*` files belong in the repo.

## Search order for `config.yaml`

With no `--config` flag, the first match wins:

1. `./configs/config.yaml`
2. `./config.yaml`
3. `/etc/stp2p/config.yaml`

Passing `--config <path>` skips the search, and a missing file is then an error.

## Layer precedence

Lowest to highest. Each layer only overrides the keys it actually sets.

1. Built-in defaults
2. `config.yaml`
3. `/etc/tailscale/env.conf`
4. `./.tailscale.env`
5. `TAILSCALE_*` environment variables
6. CLI flags

Layers 3 and 4 are shell-style `KEY=VALUE` files (`#` comments, optional
`export` prefix, optional quotes) and are inherited from the reference shell
implementation so existing hosts keep working.

## Environment variables

| Variable | Config key |
|---|---|
| `TAILSCALE_MODE` | `mode` |
| `TAILSCALE_PROVISIONER` | `provisioner` |
| `TAILSCALE_VERSION` | `tailscale.version` |
| `TAILSCALE_LOGIN_SERVER` | `tailscale.loginServer` |
| `TAILSCALE_PORT` | `tailscale.port` |
| `TAILSCALE_HOSTNAME` | `tailscale.hostname` |
| `TAILSCALE_ACCEPT_ROUTES` | `tailscale.acceptRoutes` |
| `TAILSCALE_ACCEPT_DNS` | `tailscale.acceptDns` |
| `TAILSCALE_ADVERTISE_ROUTES` | `tailscale.advertiseRoutes` (comma-separated) |
| `TAILSCALE_USERSPACE` | `tailscale.userspace` |
| `TAILSCALE_STATE_DIR` | `paths.stateDir` |
| `TAILSCALE_RUN_DIR` | `paths.runDir` |
| `TAILSCALE_LOG_FILE` | `paths.logFile` |
| `TAILSCALE_AUTHKEY` | `provision.manual.authKey` |
| `TAILSCALE_NODE_CONFIG` | `provision.file.path` |
| `TAILSCALE_BACKEND_URL` | `provision.backend.baseUrl` |
| `TAILSCALE_BACKEND_CLIENT_ID` | `provision.backend.clientId` |

These are the native client's variables. The Docker deployments in `docker/`
use the official image's own `TS_*` variables instead — see `docker/README.md`.

## Validation rules

- `apiVersion` must be `v1alpha1`.
- `tailscale.loginServer` must be an absolute `https://` URL; `http://` is only
  accepted for loopback hosts, for local Headscale development.
- `tailscale.port` must be 1–65535.
- `mode: gateway` requires a non-empty `tailscale.advertiseRoutes`;
  `mode: client` requires it to be empty. This pair of rules is what keeps
  client and gateway on one code path — advertising routes is the only
  difference between them.
- `provisioner: file` requires `provision.file.path`.
- `provisioner: backend` validates with empty settings on purpose, so config can
  be staged before the management API exists. It fails at use, not at load.

All problems are reported together, so one round trip fixes a broken file.
