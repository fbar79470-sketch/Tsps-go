# Phase 106 — Waterskins + Desert Heat + Water Sources

Upstream: `plugins/items/Waterskins.plugin.js` (155 lines, members),
`plugins/areas/DesertHeat.plugin.js` (236 lines, members) +
`plugins/areas/data/desert-heat.json` (71 lines, SHA-256
93985d8c042e7d749353d53324431d5e801fe52f619555d703e95226fc39eddb,
transcribed to Go literals — no verbatim JSON import),
`plugins/world/WaterSources.plugin.js` (109 lines, no members flag).
One package `internal/content/desert`, three plugin values.
Content 147 -> 150/577.

## Census

- Waterskins: Cut on "Kharidian cactus (Healthy)" 2670->2671 /
  44029->44030 (dry swap, regrow 100 ticks). Needs knife 946
  (anim 911) or wielded slashing weapon (slash bonus > 0,
  anim 395), else refusal. Cut lands 1 tick after arrival
  (walk-off cancels); anim + sound 2500 (delay 15), cactus
  dries whatever the outcome. Success roll on current
  Woodcutting: 12% at 1 to 99% at 99 linear; fail spam +
  0.4 XP (integer XP store truncates to 0 — named gap);
  success 10 XP, emptiest non-full skin +1 dose, sound 2401,
  spam, `diary:task` desert
  cut-a-desert-cactus-open-to-fill-a-waterskin; all full/none
  message. Pour item-on-item (noted:false, either order):
  bucket of water 4 / bowl 3 / jug 2 / vial 1 doses into a
  non-full skin (cap 4), container empties, sound 2401,
  "You fill the waterskin." Full skin falls through unhandled.
  Skin ids by doses 0-4: 1831, 1829, 1827, 1825, 1823.
- DesertHeat: heat boxes (5, incl. plane ranges) minus town
  boxes (6, plane 0 only). Followed per 64x64 map square
  (login + map-square change; logout drops state); one
  1-tick task visits only near-heat players. Timer starts on
  first tick in heat: base 150, armour category per slot
  (head 2/-10, body 7/-40, legs 8/-30, hands 16/-10,
  shield 18/-10, feet 17/-10), heat-resistant names add
  instead (29 items transcribed). Interval sent as varbit
  13137 when it changes. Strike at 0, held while busy /
  dialogue active / interruptible interface open / dead:
  Desert amulet 4 (13136) worn shrugs off;
  `desert-heat:protect` query (CircletOfWater answers,
  unported = unprotected); emptiest waterskin with water
  drunk (spam, anim 829, sound 2401); else choc-ice 6794
  eaten healing 7 (never lowers HP); else thirst messages +
  1-10 red damage. Leaving heat drops the timer.
  `agent:advance-time` test hook (reflection payload read,
  hunter precedent).
- WaterSources: item-on-object (noted:false, Fallback so
  quest/minigame source handlers keep the click, matching
  upstream load order). Containers jug/vial/bucket/bowl/
  empty cup/empty fishbowl/kettle + waterskins 0-3 -> full
  (skin refills to 4). Sources by forPlayer loc name:
  fountain/sink/gold sink/well/tap/water barrel (+suffix
  words), water pump/waterpump/pump and drain/pump and tub
  (bare message). One fill per tick until none left or the
  player moves; anim 832, sound 2609 (2615 at a well), meta
  preserved, first fill spam message + `water-source:filled`
  emit {Player, ObjectID, Name, ItemID, FilledID, Location}
  (Falador diary consumer already listening).

## Seams added

- `game.ItemCategorySource` optional item-definition read
  (cache category) + cmd/server adapter over CacheDefinitions
  (nil defs = -1, no armour penalty).
- `game.Player.HasInterruptibleInterface` exported wrapper
  over the existing session read.

## Gaps (named)

- Cactus/water-source repeat tasks keyed to player index
  upstream (any click cancels); Go checks registered +
  location unchanged (a same-tile click does not cancel).
- 0.4 fail XP truncates in the integer XP store.
- Circlet of water protection unheard until that plugin
  lands; Humidify waterskin fill is Lunar's, already ported
  there if present.
- Not live/phone-verified.
