# Phase 179 — SQLite save service over HTTP (central saves)

Tyler: SQLite over HTTP central saves. Worlds on different machines
share one save service instead of one shared directory (Phase 175).

## Census (HEAD d36978b)

- Persistence (`internal/persist`): character saves behind the
  `SaveStore` interface (json files / memory / SQLite WAL
  `players.sqlite`, key = profile storage key, history table);
  accounts (`accounts.json`) and display names
  (`display-names.json`) are whole-file registries with Phase 175
  cross-process file lock + reload-on-change; punishments are four
  text lists (Bans/IPBans/IPMutes/Mutes) with reload-on-change.
  All three registries are concrete types used directly by
  `session.LoginDeps` and cmd/server wiring — no interface seam.
- Multiworld (Phase 175): `--worlds/--world-id/--shared-saves`,
  `--login-server`; account leases are O_EXCL files in
  `<shared>/leases/` (45s TTL, heartbeat refresh, refcount);
  population heartbeats are files in `<shared>/worlds/` (30s TTL).
  Lease acquisition is one closure in buildServer
  (`AcquireAccountLease`); already-online = lease refused.
- Deps: only x/crypto, gorilla/websocket, modernc.org/sqlite.
  This phase adds none: net/http + database/sql + the existing
  pure-Go SQLite driver.

## Design

New package `internal/savesvc`, same binary, three modes:

1. `--save-server`: HTTP service over one SQLite DB. Tables:
   `player_saves`/`player_save_history` (exact Phase 5 schema, via
   `persist.SQLiteStore`, so the central DB is also a valid
   players.sqlite), `documents` (accounts / display-names /
   punishments whole-registry JSON with a version counter),
   `leases`, `heartbeats`. Bearer-token auth (constant-time
   compare of SHA-256 digests); no token = refuse to start unless
   `--save-server-insecure-loopback` with a loopback bind.
   Optional TLS cert/key flags; plain HTTP otherwise (document:
   trusted LAN / Tailscale / reverse proxy).
2. World mode `--save-server-url URL` (+ token flag/env): character
   saves via a remote `SaveStore`; the three registries sync their
   whole document through the service (fetch-before-structural-
   write, compare-and-swap on version, throttled ETag reload on
   reads — the Phase 175 shared-file semantics over HTTP); account
   leases via the service (acquire/heartbeat/release, 45s TTL,
   same already-online semantics); population heartbeats posted
   to / read from the service. `--shared-saves` + URL together is
   an error. Boot fails closed if the service is unreachable or
   auth fails, and if local accounts exist but the service has no
   accounts document yet (run the import first — never silently
   start empty over real saves).
3. `--import-saves DIR`: reads a shared-saves dir (or a
   single-world `data/saves`) — accounts.json, display-names.json,
   punishment lists, `characters/*.json` (+ profile subdirs),
   `players.sqlite` rows (read-only) — and posts it to the
   service's import endpoint. Source untouched. Idempotent:
   existing documents/characters are skipped unless
   `--import-overwrite`; counts reported.

Registry seam: `persist.DocumentStore` (load with known-version /
CAS save) implemented by the savesvc client; `EnableRemote` on
Accounts/DisplayNames/Punishment hooks the existing
reload/save points. No session/wiring type changes. Character
raw-row helpers (`PutRawSave`/`RawSave`/`SaveKeys`) and
`EncodeSave`/`DecodeSave` exported from persist for the service.

Single-world default (no new flags) is unchanged.

## Gaps / later

- Registry writes are whole-document CAS: two worlds writing the
  same registry in the same instant → one gets a conflict error
  (structural op fails, retry succeeds after reload), never a
  lost update. Character saves are per-key, no such contention.
- Saves are synchronous HTTP on the tick goroutine (autosave ≤10/
  tick, 5s client timeout): fine on LAN/Tailscale, not for a
  high-latency WAN link.
- No cross-world chat/GE (unchanged from Phase 175).
- Token is one shared secret for all worlds; no per-world tokens
  or revocation list.
