# Backend provisioning contract

Status: **not implemented.** `backend.go` returns `ErrNotImplemented`. This file records the
protocol the server side has to satisfy so the client can be finished without another round of
design.

Scope: how a desktop or mobile client turns *a human logging in* into a `NodeConfig`. The CLI and
Docker paths never use this — they use `provisioner: manual`.

## Actors

| Actor | Repo / service | Role |
|---|---|---|
| Client | this repo | Public OAuth client. Cannot hold a secret. |
| Portal | `structure-portal-center/structure-oauth` | Identity provider. Issues the JWT. |
| Management API | `structure-peer-to-peer-server` | Exchanges a JWT for a `NodeConfig`. **Does not exist yet.** |
| Headscale | `headscale/headscale:0.25` | Control plane. Only the management API talks to it. |

The client must never hold Headscale admin credentials. It receives one pre-auth key scoped to one
node.

## Step 1 — authenticate against the portal

**Authorization Code + PKCE with a loopback redirect (RFC 8252).**

```
GET  {portal}/oauth2/authorize
       ?response_type=code
       &client_id={clientId}
       &redirect_uri=http://127.0.0.1:{ephemeral_port}/callback
       &scope=openid profile
       &state={random}
       &code_challenge={S256(verifier)}
       &code_challenge_method=S256

POST {portal}/oauth2/token
       grant_type=authorization_code
       code={code}
       redirect_uri=http://127.0.0.1:{ephemeral_port}/callback
       client_id={clientId}
       code_verifier={verifier}

GET  {portal}/oauth2/jwks        # for local verification of the id_token
```

Why this flow and not another:

- The portal supports PKCE and public clients, so no client secret has to be shipped inside a
  desktop binary.
- The portal does **not** support the Device Authorization Grant. A desktop app therefore cannot use
  the "enter this code on another device" flow — it must open the system browser and listen on
  loopback.
- The redirect port must be ephemeral and bound before the browser is opened. The portal has to
  allow `http://127.0.0.1` with **any** port for this client, which RFC 8252 §7.3 explicitly
  requires.

Mobile (Phase 3) uses the same flow with a custom scheme or app-link redirect instead of loopback.

### Client obligations (normative)

These are the parts that are easy to leave out and expensive to leave out. They are requirements on
`backend.go`, not on the server:

1. **`state` MUST be compared, not merely sent.** It is generated per attempt with a CSPRNG and any
   callback whose `state` does not match exactly is discarded without exchanging the code. Sending a
   `state` that is never checked is the same as having none.
2. **`code_verifier` MUST be per-attempt** and never reused, logged, or persisted. A retry generates
   a new verifier and a new `state`.
3. **The loopback listener MUST bind before the browser opens**, accept exactly one callback, and
   then close — including on timeout and on user cancellation. A listener left running is a local
   endpoint that will accept somebody else's redirect.
4. **The listener MUST bind `127.0.0.1`, never `0.0.0.0`.** The latter accepts a callback from
   anywhere on the network.
5. **The authorization code and the tokens MUST NOT reach the log**, at any verbosity. The existing
   `redactArgs` in `internal/tsclient` is the precedent: the value never becomes loggable in the
   first place.
6. **The `id_token` MUST be verified against `/oauth2/jwks`** — signature, `iss`, `aud`, `exp` —
   before any claim from it is used or displayed.

## Step 2 — exchange the token for a NodeConfig

```
POST {managementApi}/api/v1alpha1/nodes/provision
Authorization: Bearer {access_token}
Content-Type: application/json

{
  "hostname": "macbookpro",
  "os": "darwin",
  "arch": "arm64",
  "clientVersion": "0.1.0",
  "mode": "client"
}
```

Response, which must deserialize into `provision.NodeConfig`:

```json
{
  "loginServer": "https://api.network.structured.cn",
  "authKey": "<headscale pre-auth key>",
  "hostname": "macbookpro",
  "acceptRoutes": true,
  "acceptDns": false,
  "advertiseRoutes": [],
  "tags": ["tag:client"],
  "expiry": "2026-09-18T00:00:00Z"
}
```

Requirements on the server:

1. **The key is minted per request**, single-use, and scoped by ACL tag. The client does not choose
   its own tags — the server derives them from the authenticated identity.
2. **`expiry` is the key's expiry, not the session's.** The client uses it to say "your key expired"
   instead of surfacing an opaque control-plane rejection. Omit it only if genuinely unknown.
3. **`mode`/`advertiseRoutes` are server-authoritative.** A client asking to be a gateway must be
   refused unless its identity is allowed to advertise those routes; otherwise any laptop could
   hijack traffic for a subnet.
4. **Errors are typed, not prose.** At minimum: unauthenticated, node quota exceeded, node revoked,
   routes not permitted. The client maps these to actionable messages.
5. **Re-provisioning must be idempotent per hostname**, or the tailnet accumulates one dead node per
   reinstall.

## Open questions the server has to close first

- **Two identity sources.** Headscale has its own OIDC configuration, and the portal is a separate
  provider. Whether Headscale trusts the portal directly or whether the management API is the only
  Headscale client is flagged as undecided in the server repo's `CLAUDE.md`. This must be settled
  before any of the above is built — it decides whether step 2 exists at all.
- **Headscale 0.25 pre-auth key semantics** (reusable vs single-use, expiry granularity, ACL tag
  assignment) are not pinned in the server's deployment config. `NodeConfig.Tags` and
  `NodeConfig.Expiry` exist to carry whatever is decided.
- **Token lifetime and refresh.** If access tokens are short-lived, the client needs a refresh token
  to re-provision after a key expires without a fresh browser round trip.

## Client-side work this unblocks

`backend.go` currently returns `ErrNotImplemented`. Implementing it means: a loopback HTTP listener,
PKCE verifier generation, a system-browser opener per platform, JWKS verification, secure token
storage (Keychain / DPAPI / libsecret), and this HTTP call. That is Phase 2 work and none of it
changes the `Provisioner` interface — which is the point of the seam.
