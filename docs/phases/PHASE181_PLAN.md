# Phase 181 — Browser client on website /play

Tyler: "Can we add the browser client too?" / "Website" (2026-12-28).

## Census (HEAD f7173fc)

- Phase 176 website: own listener (8080), server-rendered pages,
  seams installed by `cmd/server/websitewiring.go`. No /play route.
- TS client (`tsps-main/client`) already targets this mount:
  `package.json` `"homepage": "/play"`, so a production build emits
  asset URLs under `/play/static/...`; `config/clientEnv.ts`
  fetches the server list from `${PUBLIC_URL}/servers.json`
  (= `/play/servers.json`, shape `[{name,address,secure,maxPlayers}]`,
  address `host:gamePort`) and the cache from
  `${PUBLIC_URL}/caches/` (= `/play/caches/caches.json` + rev dir).
  Default WS is `ws://localhost:43594` with page-host substitution,
  so a correct generated `servers.json` is what makes world select
  point at the real game port (43596 on the VM, where the gateway
  owns 43594).
- No `client/build` in tsps-main; an older build exists in
  `~/tsps-full/client/build`. Building is `yarn build` in client/
  (needs node_modules; not done here — assets are operator-supplied).
- Go server root already has `caches/` (caches.json + rev-242 dir,
  untracked, never committed).
- Multiworld registry (Phase 175) carries per-world host/gamePort;
  `mw.worlds.Worlds` is reachable at website-seam install time, as
  is the resolved game port (`opts.Port` / `WEBSOCKET_PORT` / 43594).

## Slice landed this phase

1. `internal/content/website/play.go`: `/play` → `/play/`;
   `/play/*` serves the built client from a configured directory
   (`WEBSITE_PLAY_DIR`, else auto-detect `client/build`,
   `../tsps-main/client/build`, `play`) with SPA fallback to
   `index.html` for extensionless paths, path-traversal guard, and
   immutable caching for hashed `/play/static/` assets. No client
   assets (and no Jagex assets) are copied into this repo — the
   directory is operator-supplied, like `caches/`.
2. `/play/servers.json` is generated per request (overrides any
   baked-in file): one entry per multiworld world, else a single
   entry for this world; host from the registry or the request
   Host, `secure` from TLS / `X-Forwarded-Proto`, address
   `host:gamePort` — this is the client's world-select list and
   its WebSocket target.
3. `/play/caches/*` serves the server cache dir
   (`WEBSITE_CACHE_DIR`, default `caches`) so the client can load
   the rev-242 cache from the same origin.
4. No build configured/found: `/play/` renders a setup page (build
   command, env vars, world list with WS URLs) instead of 404.
5. Nav + homepage gain a Play link/button. Docs: running.md env
   table + Browser client section.

## Gaps

- Client build itself not produced or phone-verified here; the
  click-to-move black-screen crash (phone memory pressure suspect)
  is a client issue this phase does not fix.
- `secure:true` worlds need the game WS behind TLS (wss) — the
  game port itself is plain ws; terminate TLS in a proxy.
- Service worker in the build may cache an old client; hashed
  assets are immutable, index/servers.json are no-cache.
