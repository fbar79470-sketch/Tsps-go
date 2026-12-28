# Phase 155 — Go gateway G2 login

G2 per GATEWAY_SURVEY.md: login channel + TSPS bridge. Java sidecar
stays working path; Go gateway opt-in via GATEWAY_PORT.

- `internal/gateway/login` — RSA login block decrypt, username/
  password/token, ISAAC seeds, NopProofOfWork, response codes,
  ISAAC opcode cipher for game channel.
- `internal/gateway/bridge` — WS to Go server as player, X-Real-IP,
  native HANDSHAKE, login result → RS code, token save.
- Wiring in cmd/server gateway listener: non-JS5 opcodes route to
  login instead of close.

Remaining: G3 session/self-sync, G4 down, G5 up, G6 HTTP extras.
Not live/phone-verified (server down).
