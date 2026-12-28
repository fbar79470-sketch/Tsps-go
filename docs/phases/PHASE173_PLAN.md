# Phase 173 — `--gateway=go|java|none` server arg

Tyler asked for a server arg to choose the RuneLite gateway.

## Behavior

- `--gateway=go`: in-binary Go gateway. Port from `GATEWAY_PORT`,
  default 43594.
- `--gateway=java`: launch the Java/Kotlin sidecar as a child process
  (stopped with the server). Discovery, in order: `GATEWAY_BIN`
  (launcher executable), `GATEWAY_JAR` (`java -jar`), then
  `~/gateway/tsps-gateway/bin/tsps-gateway`,
  `./tsps-gateway/bin/tsps-gateway`,
  `./gateway/tsps-gateway/bin/tsps-gateway`, `./runelite-gateway.jar`,
  `~/gateway/runelite-gateway.jar`. Missing sidecar (or missing
  `java` for a jar) is a clear startup error naming what was searched
  and the env vars to set. Child env: `GATEWAY_PORT` (default 43594),
  `WEBSOCKET_PORT` (game port), `GATEWAY_BIND_HOST` (default
  `0.0.0.0`, matching start-server-gateway.sh), `PUBLIC_HOST` /
  `JAVA_OPTS` passed through. Working directory `GATEWAY_ROOT` or the
  sidecar root (the folder holding `server/` + `tsps-gateway/`).
  Child output is logged with a `[gateway-java]` prefix; unexpected
  exit is logged.
- `--gateway=none`: no gateway, even if `GATEWAY_PORT` is set.
- Flag unset (compat): `GATEWAY_PORT` set → Go gateway on that port;
  unset → none. Existing deployments unchanged.
- Invalid value or invalid `GATEWAY_PORT` → startup error.

## Files

- `cmd/server/main.go`: `--gateway` flag.
- `cmd/server/gatewayarg.go`: resolution + Java launcher (new).
- `cmd/server/gatewaywiring.go`: Go listener takes resolved port.
- `cmd/server/server.go`: `Options.Gateway`, Start/Stop wiring.
- Docs: `docs/gateway.md`, `docs/running.md`, `README.md`.
- Tests: `cmd/server/gatewayarg_test.go` (resolution table, discovery,
  missing-sidecar error, fake sidecar launch/stop).
