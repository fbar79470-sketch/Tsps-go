# Phase 105 — Magic Carpets

Upstream: `plugins/world/MagicCarpets.plugin.js` (444 lines) +
`plugins/world/data/magic-carpets.json` (953 lines, SHA-256
6fa69285a223d43341c1df6cb980827b3a3cd5ea9ebe34ea41ca6d3f3599f26f),
transcribed to Go literals in `internal/content/magiccarpets/data.go`
(no verbatim JSON import). Members plugin. Content 146 -> 147/577.

## Census

- 8 stations: Shantay Pass hub (Uzer/Bedabin/Pollnivneach-north),
  Pollnivneach-south hub (Sophanem/Menaphos/Nardah), each spoke
  flies back to its hub. 12 captured routes (steps + camera shots,
  land tick, walk-off tile).
- Quest-gated destinations hidden until complete: Uzer (The Golem),
  Sophanem/Menaphos (Icthlarin's Little Helper) via
  `quest:is-complete` (fail-closed: unregistered = hidden).
- Fares: 200, Ring of Charos(a) 6465 worn 100, Rogue Trader cheap
  (`rogue-trader:cheap-flights` query, unanswered in Go = not cheap)
  100 / 75 with ring, free after hard Desert Diary
  (`diary:is-complete` desert/hard).
- Travel option: nearest station within 8 (Chebyshev) of merchant,
  multi prompt title fare/free, destinations + Cancel.
- Talk-to transcript: condition answers (station from/at, quest
  conditions The Golem / Icthlarin / The Feud + incomplete,
  monkeyspeak amulet 4021 in inventory/bank excl. search tab);
  travel lines depart on continue (`npc-dialogue:line` After).
- Ride task: walk to takeoff (1 tile/tick), silence song 147 +
  carpet jingle 132, sit 2266 after 2 ticks, raise 2262 + sound
  1196 + hide-carpets varbit 1773 + flying render anim 6936 x7 +
  displayed carpet 5614 weapon / no shield, captured force-movement
  steps (cardinal angle mapping, default 30 cycles), camera
  moveto/lookat/reset shots, tabs hidden/restored (161 slots
  76,82,77,78,79,80,81,87,88; script 915 args 9/1), land 2263 +
  sound 1195, step off, diary tasks (Shantay->Pollnivneach-north,
  Shantay->Uzer) via `diary:task`.
- Teleport blocked while riding (`onCanTeleport`); logout
  fast-forwards to walk-off; death abandons (undo, no move,
  movement lock left to death).

## Go seams

Existing: OnNpcInteraction, SendMultiChatboxPrompt,
OnNpcDialogueCondition, npc-dialogue:line payload, OnCanTeleport,
OnPlayerLogout, TaskManager, ForceMovement, camera sender,
SendTabInterface, quest/diary custom events.

Added (minimal, generic): Player render animations +
displayed-equipment override state (appearance.go), read by
SyncAnimations and liveAppearanceInput; setter flags APPEARANCE and
fires OnEquipmentChanged rebuild hook.

## Gaps (named)

- `rogue-trader:cheap-flights` unanswered (Rogue Trader unported):
  cheap fares never apply until it lands.
- Jingle length (45909ms resume scheduling) not modelled: Go
  SendJingle delay is packet delay, sent 0 (precedent elsewhere).
- sendSong via SendPacket EncodePlaySong (no exported SendSong;
  sailing/quests precedent); music resume state not noted.
- Not live/phone-verified (VM down).
