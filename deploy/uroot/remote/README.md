# osrs-remote

Remote-access sidecar for the osrs-go-server u-root initramfs image: an SSH
server on the LAN plus, when an auth key is provided, an embedded
Tailscale node (tsnet, userspace WireGuard — no `/dev/net/tun` needed)
exposing SSH and TCP proxies for the game/admin ports on the tailnet.

It is its own Go module (`osrs-remote`) so the large `tailscale.com`
dependency tree stays out of the main osrs-go-server module. Build it like
the server:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o osrs-remote .
```

Note the pinned `tailscale.com v1.88.4`: newer releases require a
newer Go than the repo's 1.25.1 toolchain (v1.90+ needs Go 1.25.3+,
latest needs 1.27+). Bump it when the toolchain moves.

## Configuration (environment only)

| Variable | Default | Meaning |
|---|---|---|
| `OSRS_SSH_PORT` | `22` | LAN SSH listen port (`0.0.0.0`) |
| `OSRS_SSH_PASSWORD` | — | Enables password auth |
| `OSRS_AUTHORIZED_KEYS` | — | Path to an `authorized_keys` file; enables public-key auth |
| `OSRS_HOST_KEY_FILE` | — | Host key path; generated (ed25519, mode 0600) and persisted on first use. Unset = ephemeral key, new fingerprint every boot |
| `OSRS_SHELL` | autodetect | Shell override; default tries `/bbin/gosh`, `/bin/gosh`, `/bin/sh` |
| `OSRS_TSNET_AUTHKEY` | — | Tailscale auth key; unset disables tsnet (LAN SSH only) |
| `OSRS_TSNET_HOSTNAME` | `osrs-go-server` | Tailnet node name (MagicDNS) |
| `OSRS_TSNET_DIR` | `/persist/tsnet` if `/persist` exists, else `/root/tsnet` | tsnet state dir (node identity; keep on the persist disk) |
| `OSRS_TSNET_CONTROL_URL` | Tailscale | Coordination server URL (e.g. Headscale) |
| `OSRS_PROXY_PORTS` | `43594,43596,49600` | Comma list of ports proxied from the tailnet to `127.0.0.1:<same port>`; `none` disables |

At least one of `OSRS_SSH_PASSWORD` / a non-empty
`OSRS_AUTHORIZED_KEYS` file is required — with neither, osrs-remote
logs an error and exits non-zero rather than running an open shell.

Typical supervisor wiring: put `authorized_keys` and the host key on
the persist disk (`/persist/authorized_keys`, `/persist/host_key`),
pass the auth key from the kernel command line or a persist file, and
the node keeps its identity across reboots. Without a persist disk
everything still works, but the host key and tailnet node are new
every boot (use a reusable auth key in that case).

## Behaviour

- SSH: password (constant-time compare, failure delay, max 10 tries)
  and/or public-key auth, any username. Shell requests run gosh with
  a PTY; exec requests run `gosh -c <cmd>` (PTY if requested).
  `window-change`, `TERM` passthrough, `signal`, and `exit-status`
  are supported, as is `direct-tcpip` (`ssh -L` forwarding; targets
  unrestricted since an authenticated user already has a shell).
  Remote forwarding (`ssh -R`) is refused.
- tsnet: node is non-ephemeral; SSH is served on tailnet `:22` with
  the same handler/auth as LAN, and each proxy port is forwarded to
  loopback. Tailnet IPs and the MagicDNS name are logged when known.
  If tsnet fails to come up, the error is logged and LAN SSH keeps
  running.
- All log lines are prefixed `[osrs-remote]`. The SSH password and
  tsnet auth key are stripped from shell environments.
- SIGINT/SIGTERM shut down cleanly.

Not covered: SFTP/SCP subsystem (use `ssh host 'cat > file'` style
transfers, or add a subsystem later), SSH agent forwarding, X11.
