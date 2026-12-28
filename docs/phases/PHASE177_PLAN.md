# Phase 177 — u-root builder + runner images, tsnet + SSH

Tyler: builder image that pulls latest and builds, prebuilt runner
image, tsnet + SSH server in the image.

## Deliverables

1. **Runner image** refreshed at HEAD: prebuilt server + gateway +
   definitions, now also `/bin/tsps-remote`.
2. **Builder image**: runner + Go toolchain tarball
   (`/usr/local/go.tar.gz`, sha256-checked download at image build
   time). On boot `tsps-init` extracts the toolchain (persist disk
   when present), downloads the latest branch tarball from GitHub
   (no git binary in image — snapshot, not clone), builds
   `./cmd/server` in-VM, syncs definitions, runs the fresh binary.
   Any failure falls back to the prebuilt server.
3. **SSH**: `tsps-remote` serves SSH on :22, shell = gosh.
   Password generated, printed to console, persisted on state
   disk; `/persist/authorized_keys` also accepted; host key
   persisted. Never runs unauthenticated.
4. **tsnet**: embedded Tailscale in `tsps-remote` (separate module
   `deploy/uroot/remote/`, tailscale deps stay out of main
   go.mod). With an auth key (`tsps.tsnet_authkey=` or
   `/persist/tsnet-authkey`) the node joins the tailnet and SSH +
   gateway/game/WorldAdmin ports are proxied over it.

## Cmdline

`tsps.ssh`, `tsps.ssh_port`, `tsps.tsnet`, `tsps.tsnet_authkey`,
`tsps.tsnet_hostname`, `tsps.tsnet_control_url`, `tsps.build`,
`tsps.repo`, `tsps.branch` — see deploy/uroot/README.md.

## Verification

- uinit config tests; remote module tests (auth, exec).
- Images built amd64+arm64, both modes; sizes recorded.
- amd64 QEMU boot: runner (server/gateway/WorldAdmin/SSH) and
  builder (toolchain extract; source download expected to fail
  under proxy-only host egress → prebuilt fallback verified).
- arm64 built, not booted (no arm64 kernel here).
