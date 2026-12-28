# Phase 159 — Go gateway G5 up translators

Client→server: ISAAC-unmasked reader over GameClientProt table,
dispatch ~50 message types to TSPS bridge packets (native +
high-level client opcodes), rest dropped+counted. Spec: Kotlin
gateway/up/{Upstream,WorldOps,PlayerDesign}.kt (542 LOC) +
COVERAGE up rows. Java sidecar stays working path; Go gateway
opt-in GATEWAY_PORT. Server down, not live/phone-verified.

- A: reader/framing + movement/clicks (op npc/loc/obj/player,
  examine, world-entity) — up_reader.go, up_clicks.go
- B: chat/commands/PM/friends/clan/report/filters — up_chat.go
- C: interface buttons/drag/dialogs/trade/design/misc —
  up_interface.go, up_design.go

Then G6 HTTP extras.
