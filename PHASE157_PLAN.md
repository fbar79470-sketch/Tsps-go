# Phase 157 — Go gateway G4 down translators part 1

G4 per GATEWAY_SURVEY.md, first sub-slices. Java sidecar stays
working path; Go gateway opt-in via GATEWAY_PORT. Server down,
not live/phone-verified.

- Vars/interfaces: varp/varbit, interface open/close, widget
  updates, runscript (down/Interfaces.kt spec).
- Items/bank: container updates incl. equipment 94
  (down/Items.kt spec).
- Full sync: other players in PLAYER_INFO + NPC_INFO
  (down/PlayerSync.kt, NpcSync.kt, ActorBlocks.kt spec).
- Wiring: SelfSession routes non-mirror packets to translators,
  sends results; tick sends full sync.

Remaining G4: chat/social/clans, world, trade, audio/camera.
Then G5 up, G6 HTTP extras.
