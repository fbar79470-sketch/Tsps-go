# Phase 108 — Karamja + Brimhaven Dungeon

Upstream: `plugins/areas/Karamja.plugin.js` (67, no members
flag) + `plugins/areas/BrimhavenDungeon.plugin.js` (22,
members) with `brimhavendungeon/Entry.BrimhavenDungeon.js`
(237) + `Vines.BrimhavenDungeon.js` (172) +
`areas/data/brimhaven-dungeon.json` (12, transcribed to Go
literals — no verbatim JSON import). One package
`internal/content/karamja`, two plugin values.
Content 151 -> 153/577.

## Census

- Karamja: Rocks 2856,3168 "Climb-down" -> (2855|2858,9568)
  by player side (x<=2856 west), no animation; Cave entrance
  2863,9571 "Enter" -> TzHaar 2480,5175; Climbing rope
  2856,9569 claimed via `ladders:climb`, emits
  `ladders:climbUp` to (side x,3168). Tile-exact, fall
  through otherwise. No diary emits upstream here.
- Entry: Saniboch (tribesman_doorman) Talk-to transcript
  conditions (5 prose + step -AWo6p inverted) and payment
  lines answered via `npc-dialogue:action` (875 once /
  1,000,000 permanent, coins item box, already-covered and
  can't-pay legs); "Pay" on Saniboch or the Dungeon entrance
  (dungeon_tree_closed) plays the right-click variant by
  state (permanent/paid/poor/once-with-Yes-rewrite/menu)
  via `npc-dialogue:start` exact; entrance "Enter" needs
  paid/permanent (else Pay flow), pickup anim 832, movement
  held 1 tick, inside 2713,9564, one-visit fee consumed.
  Attributes `brimhaven-dungeon:permanent-access` /
  `:entry-paid` persisted false; varbits
  karam_dungeon_entryfee / karam_dungeon_permanentaccess
  synced on login/pay/consume (ids resolved from cache
  definitions installed by pluginwiring; NoCache = no sync,
  Pay dialogue fail-closed — named gap).
- Vines: 5 vines (levels 10/27/22/34/34, tiles transcribed).
  Chop-down from outer side needs best usable axe
  (`woodcutting:axe` per held item, blessed axe excluded —
  also absent from Woodcutting's axe table) + Woodcutting
  level; from inner, by hand, first roll. Try message +
  swing, roll every 2 ticks at transcribed cut-chance chart
  (tier capped 7), swing again tick 2 then every 4; success
  message, vine deregistered for everyone, regrow 1 tick,
  walk through ignoring clipping (2-tick pass token), no XP,
  `brimhaven-dungeon:vines-cut` emit. Stops on move/death/
  logout/vine already cut; player tasks cancelled on start.
- Exit: loc teleport karam_dungeon_exit (20878 "Leave" at
  2714,9564 -> 2745,3152, tick 0) — LocTeleports plugin is
  NOT ported in Go, so this one entry is wired in-package
  (OnObjectClick 20878 op 1, tile-checked). Rest of
  loc-teleports.json remains unported (named gap).
- Karamja.Agility.js shortcuts (67): already in Go agility
  (shortcutscripts.go brimhavenRiver/karamjaStrongTree/
  karamjaVines + shortcuts.go entries) — verified, not
  duplicated. Karamja diary unported; no diary emits in
  these upstream files, so nothing to fail closed.
