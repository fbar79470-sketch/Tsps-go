# Phase 154 — Go gateway G0/G1

Tyler ordered the Go gateway port (survey: GATEWAY_SURVEY.md, untracked).
Java sidecar stays the working path; Go gateway is opt-in only
(`GATEWAY_PORT` env unset = no TCP listener), so nothing changes for
the live setup until G2+ lands and Tyler flips it.

## This phase (G0+G1 foundations)

- `internal/gateway/gwcrypto` — ISAAC, RSA keypair load/generate
  (1024-bit, Kotlin `keys/rsa.txt` format), XTEA, Huffman codec from
  cache table bytes.
- `internal/gateway/js5` — TCP JS5 server: handshake opcode 15 +
  revision + 4 seed ints (242 accept byte 0, else byte 6), group
  serving from `internal/cache.Store` (version trailer stripped),
  master index 255:255 (CRC+version per archive), 512-byte block
  framing.
- `internal/gateway/prot` — rev-242 opcode tables extracted from
  rsprot jars (client/server/js5/login), generated Go tables + tests.
- `cmd/server` wiring: `GATEWAY_PORT`/`GATEWAY_BIND_HOST` env, JS5
  listener over the ensured cache store, RSA keygen on enable.
  Login/game opcodes on the TCP port are G2 — connections that are
  not JS5 are closed until then.

## Remaining slices

- G2 login: RSA login block, ISAAC seeds, proof-of-work nop,
  TSPS WebSocket bridge with X-Real-IP, response codes.
- G3 session skeleton + self sync: state machine, 600ms tick,
  self-only PLAYER_INFO, REBUILD, native-field audit.
- G4 down translators (14 Kotlin files, domain sub-slices).
- G5 up translators (~50 message types, WorldOps, PlayerDesign).
- G6 HTTP extras: /api/* registry + /regions.

## Gaps named up front

- ClientCachePatches / CustomSprites / league-content refresh not
  ported in G1 — plain cache served; patched groups differ from the
  Java gateway until ported.
- Per-message field layouts (103 decoders/198 encoders) extraction
  tooling may land partially; opcode tables are the G0 deliverable.
- Not live/phone-verified (server down); js5-probe equivalent is
  covered by loopback tests.
