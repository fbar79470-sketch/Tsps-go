# Phase 100 — Jewellery teleports

Tyler queued 2026-12-17. HEAD 1536498 (content 140/577, 6,372 tests).
VM down: no deploy; parent pushes/archives. Usage 87%: one full suite.

## Census (upstream ~/tsps-bfd81e3, read-only)

- `plugins/items/Jewellery.plugin.js` (326): Rub/worn/sub-op handling,
  destination prompt paging, charge use on arrival, locks
  (quest/Kourend/colosseum), burning-amulet Wilderness confirm,
  slayer-ring sub-ops (Check/Teleport/Master/Partner/Log).
- `plugins/items/Teleports.Jewellery.js` (350): piece table — glory,
  glory (t), games, dueling, skills, combat, burning, digsite,
  passage, slayer, returning + ring-of-wealth destinations.
  Item ids resolved from ItemIdentifiers.ts (transcribed, no import).
- `plugins/items/Recharge.Jewellery.js` (123): Fountain of Heroes (4,
  Heroes' Quest), Fountain of Rune (6, eternal-glory 1/25,000),
  Legends' totem pole (4, Legends' Quest; Ardougne hard diary task),
  ring of wealth at Rune (5); noted skills/combat at Rune only.
- `plugins/items/RechargeDragonstone.Jewellery.js` (105): Lunar 89,
  4 water/1 astral/1 soul, 97.5 XP, 40 Defence, hard Fremennik diary,
  glories always, skills/combat after Legends' Quest, inventory only.

Ring of wealth teleports ride the destinations table (charge use,
prompt/sub-op/worn order from RingOfWealth.plugin.js ACTIONS);
imbue/death-imbue/coin-collection stay with the queued Wealth batch.

## Go seams (all exist)

OnItemAction (option/subOp/clickType/interface), SendMultiChatboxPrompt,
CheckTeleportReqs/ConfirmTeleport/Teleport (NORMAL, arrival callback),
statement dialogue, quest:is-complete (game.QuestStateRequest),
diary:is-complete/diary:task payloads, OnItemOnObject, OnSpellCast,
item defs (IsNoted/UnNote/ItemNoteIDSource), zeah varbit 4897 via
session GetVarbit. One small addition: plugins.Api.ObjectDefinition
(forPlayer name/id — fountain morph parents, totem variant ids).

## Gaps named up front

- Worn-option cache params 451+ have no Go accessor (itemaction.go
  gap): option-less worn clicks fall back to destination position,
  as upstream does when the cache names nothing.
- Spell XP 97.5 truncates to 97 (integer XP store, skills.go).
- Legends' Quest / Tears of Guthix / Bone Voyage / DS2 / Haunted Mine
  / Mourning's End II / Throne / Between a Rock unregistered:
  their locks fail closed, as upstream unanswered queries do.
- Not live/phone-verified (VM down).
