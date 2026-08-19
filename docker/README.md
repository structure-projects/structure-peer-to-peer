# Docker deployment

Two deployments, one image, one difference: a **client** consumes the mesh, a **gateway** also
advertises a subnet into it. That difference is a single flag in `TS_EXTRA_ARGS`.

```bash
cd client            # or: cd gateway
cp .env.example .env
$EDITOR .env         # paste the pre-auth key — .env is gitignored, keep it that way
docker compose up -d
docker compose logs -f
```

## Why there is no custom image

The official `tailscale/tailscale` image already does everything this project would otherwise have
to reimplement: it runs `tailscaled` as PID 1, reads `TS_AUTHKEY` / `TS_EXTRA_ARGS` / `TS_STATE_DIR`
from the environment, and calls `tailscale up` on start. Building our own would mean rewriting that
entrypoint and taking on base-image CVE patching for zero functional gain.

`stp2p` is therefore **not used inside these containers**. It exists for hosts where we supervise
the daemon ourselves — bare metal, VMs, desktops. In Docker the image is the supervisor. The two
paths share the control-plane configuration, not the process management.

## Pin the image outside development

`.env.example` pins a tag. A tag can move; for anything that is not a laptop, pin the digest:

```bash
docker buildx imagetools inspect tailscale/tailscale:v1.92.3 --format '{{.Manifest.Digest}}'
# then in .env:
TS_IMAGE=tailscale/tailscale@sha256:<digest>
```

## Gateway hosts need IP forwarding

A subnet router only routes if the **host** kernel forwards. Because these compose files use
`network_mode: host`, container-level `sysctls` do not apply — set it on the host:

```bash
echo 'net.ipv4.ip_forward = 1'          | sudo tee /etc/sysctl.d/99-tailscale.conf
echo 'net.ipv6.conf.all.forwarding = 1' | sudo tee -a /etc/sysctl.d/99-tailscale.conf
sudo sysctl -p /etc/sysctl.d/99-tailscale.conf
```

Advertised routes must also be **approved** in the control plane before peers use them. With
Headscale:

```bash
headscale nodes list
headscale nodes approve-routes -i <node-id> -r 172.24.0.0/16
```

## Verify

```bash
docker exec tailscale-client tailscale status
docker exec tailscale-gateway tailscale status --json | jq '.Peer[].PrimaryRoutes'
```

The gateway's own advertisement is visible from another node as a non-empty `PrimaryRoutes` on the
gateway's peer entry. Seeing it there — not locally — is what proves the control plane accepted it.

## Linux only

`network_mode: host` and `/dev/net/tun` are Linux mechanisms. On Docker Desktop for macOS or Windows
the container gets the VM's network, not the host's, so a gateway there advertises routes that lead
nowhere. Use `bin/stp2p` on those platforms instead.

## Capabilities, not `privileged`

The reference compose files used `privileged: true`. These do not: `NET_ADMIN`, `SYS_MODULE`,
`NET_RAW` and the `/dev/net/tun` mount are what `tailscaled` needs, and `privileged` would hand over
every remaining capability plus the host's device tree — on a gateway, which forwards other machines'
traffic, that is the worst container to over-grant.

`SYS_MODULE` is only needed to load the `tun` module on a host where it is not already loaded. If
`lsmod | grep tun` shows it present, drop that capability too.

Not yet verified on a live Linux host — see "Known limitations" in `changes/changelog/v0.1.0.md`. If
the container reports it cannot create a TUN device, the diagnosis is the tun module or the device
mount, not the capability set; `TS_USERSPACE=true` is the documented way to run without `/dev/net/tun`
at all.

## Secrets

`TS_AUTHKEY` is a credential. It lives in `.env`, which is gitignored, and it is never written to a
compose file or an example. `scripts/check-no-secrets.sh` fails the build if a real key shape appears
anywhere in the tree.
