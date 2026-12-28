# Phase 182 plan — rename project to osrs-go-server

Tyler: "Rename project to osrs-go-server", "All".

Census (tracked files, excl. historical `docs/phases/` and `data/`):
~4,595 `tsps-go` occurrences, almost all Go import paths
(`"tsps-go/internal/..."`). Non-import identity sites: README/NOTICE/
docs titles, deploy/uroot scripts+README, start-server-gateway.sh,
android workflow binary name, uinit/remote defaults, website cookie.

Rename:
- Go module `tsps-go` → `osrs-go-server`; all imports follow.
  `deploy/uroot/remote` module `tsps-remote` → `osrs-remote`.
- Binaries/images: `tsps-server-linux-arm64` →
  `osrs-go-server-linux-arm64`; u-root `tsps-init`/`tsps-remote` →
  `osrs-init`/`osrs-remote`, `/etc/tsps-mode` → `/etc/osrs-mode`,
  server root `/tsps` → `/osrs`, `initramfs-tsps-*` →
  `initramfs-osrs-*`.
- u-root cmdline prefix `tsps.*` → `osrs.*`; tsnet hostname default
  `tsps-go` → `osrs-go-server`; builder repo default
  `fbar79470-sketch/osrs-go-server`.
- Env vars `TSPS_*` → `OSRS_*` (breaking; no fallback), except
  `TSPS_DATA_DIR`/`TSPS_ROOT` which point at the upstream TSPS
  checkout and keep their meaning.
- Website session cookie `tsps_session` → `osrs_session` (existing
  website logins invalidated). WorldAdmin title → osrs-go-server.
- README/docs/NOTICE/scripts prose `tsps-go` → `osrs-go-server`.
- GitHub repo rename via `gh` if permitted; update local remote.

Kept (upstream/protocol references, not this project's name):
TSPS upstream mentions, `tsps-main`/`tsps-bfd81e3` checkout paths,
`SendTsps`/gateway protocol identifiers, `tsps-gateway` Java sidecar
name, historical `docs/phases/` plans, `data/` definitions.
Local directory `~/workspace/tsps-go` and Drive folder/archives are
outside the repo; parent/Tyler rename if wanted.
