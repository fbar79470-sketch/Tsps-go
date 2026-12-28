# Phase 156 — Go gateway G3 session/self-sync

G3 per GATEWAY_SURVEY.md: login → game screen. Java sidecar stays
working path; Go gateway opt-in via GATEWAY_PORT.

- `internal/gateway/session` — GatewaySession state machine + 600 ms
  tick loop, game-channel framing (ISAAC opcode, prot sizes),
  buffered pre-login messages, SERVER_TICK_END.
- Self-only PLAYER_INFO + REBUILD_LOGIN/NORMAL_V2/REGION_V2
  encoders, appearance block.
- EntityMirror self-tracking from TSPS server packets, scene/zone
  tracking, native-only field audit.
- Wiring: gatewayLogin hands off to session instead of closing.

Remaining: G4 down translators, G5 up, G6 HTTP extras.
Not live/phone-verified (server down).
