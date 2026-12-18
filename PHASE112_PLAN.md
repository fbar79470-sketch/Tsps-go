# Phase 112 — Lightbearer + Ring of Wealth

Tyler queued. Upstream `items/Lightbearer.plugin.js` (54) +
`items/RingOfWealth.plugin.js` (308). HEAD c3116bc, content
160/577, quests 70/193, 6,475 tests.

## Census (upstream vs Go)

Already in Go (Phase 100, jewellery pkg): wealth teleports
(prompt/sub-op/worn ACTIONS, quest locks, charge spend),
Features coin-collection toggle + attribute, fountain recharge.
Imbued clue-doubling while woodcutting/fishing (own packages).

Missing:
1. Lightbearer: special restore 25 vs 50 ticks worn (ids
   25975/25976 only, upstream-faithful), swap restart rules
   (on: restart at 25 only if >25 left; off: always 50),
   login remember. Go restore task is flat-50, no remaining/
   restart seam — add to game/special_restore.go (task map,
   delay resolves worn ring, repeat re-resolves each cycle).
2. Wealth imbue: scroll 12783 on unimbued ring + 50k coins ->
   imbued id (charged variants map transcribed).
3. Death imbue: imbued ring -> unimbued + 50k coins (killer
   inventory if loot-owner is killer, else ground for victim;
   non-PvP: ExtraDrops with the death). Needs death-item
   mutation read-back seam (event Item is a value copy today):
   adapter + DropDeathItems honour hook-mutated Item for
   kept/dropped/untradeable.
4. Coin collection: currency 995/6529/21555 into pack up to
   addable amount, remainder ground (NpcDrops placeDrops).
5. RDT: worn wealth removes nothing rows from rareDrop/gem/
   megaRare shared pools, outOf = weight sum (roller).
6. Imbued + Wilderness: non-beginner clue tertiary x2
   (tertiary rule multiplier support in roller).

Port as two plugin values in jewellery pkg (Lightbearer,
RingOfWealth) + npcdrops/game seams. Content 160 -> 162/577.
No verbatim imports; ids/maps transcribed.
