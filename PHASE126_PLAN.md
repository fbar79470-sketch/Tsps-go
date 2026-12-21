# Phase 126 — PlayerBots slice 2: scripted activities

Tyler ordered bots (2026-12-20); slice plan in PHASE125_PLAN.md.
HEAD dc478d4 (content 212/577, quests 70/193, 6,629 tests).
VM down: no deploy; parent pushes/archives.

## Census (upstream slice-2 surface)

- `brain/ActivityRegistry` 481 + `data/definitions/
  bot-activities.json`: 4 tiers, 3 templates (chop_trees,
  mine_rocks, catch_fish), 18 activities — 12 skilling
  (normal/oak/willow/yew, copper-tin/iron/coal/mithril,
  net/fly/lobster/harpoon), combat_training, pvp,
  pvp_engage, roam, follow_owner, bank_trip. Skilling
  templates: equip/ensure tool → interact/fish until
  inventory full (stall 120s) → weighted choose of
  drop / sell / light-fire (chop), drop / sell / smelt+bank /
  smelt+sell / smelt+drop (mine), cook+bank/drop/sell
  variants (fish; see template).
- Actions: InteractObject 487 (catalog ids by cache name +
  option filter, claims one gatherer/object, spread over 6
  nearest, skip unreachable), Fish 315, Cook 208, Bank 361,
  EquipTool, EnsureItem, DropItems, SellItems, LightFire,
  Smelt, Choose/OrElse, WalkTo, Wander.
- Navigation: behaviours/navigation 1,122 (segmented routes,
  long-route planner + routes data, object reach),
  DoorOpening 409, ShortcutCrossing 223, Climbing,
  DitchCrossing, TraversalAssist 784.
- Sites: brain/Sites + SiteSpawner 268 + bot-sites.json —
  one skilling site (lumbridge, **enabled:false**, switch
  15–25 min, bots woodcutting 5 / mining 5 / fishing 5 /
  combat_training novices 5 + intermediates 5) plus PvP
  sites (slice 4). Site levels/outfits in SiteSpawner
  (agility 99, tier outfits, weapon slot free for tool).
  Config `PlayerBots:sites` overrides replace per-site
  top-level properties whole.

## Slice 2 design (Go)

- Transcribe tiers/templates/activities/sites into Go
  literals (no verbatim JSON import). Activity selection:
  highest eligible activity for the bot's mode at its skill
  level (requires gate), capacity tracked per activity.
- Scripted population: `PlayerBots:sites` config declaration;
  shipped lumbridge site stays disabled by default (upstream
  parity — boot unchanged); enabling it (or counts via
  override) spawns staggered sessionless bots per mode count
  (combat_training counts named but deferred to slice 4 —
  logged, not spawned). AI bots (slice 1) also pick a
  skilling activity at their place when activities enabled
  via sites config `activities:true` on a place-named site,
  else keep wandering (default unchanged).
- Brain state machine per bot: seek resource (object scan by
  definition name + option within radius, claim map one
  gatherer/object, spread pick among nearest) → walk
  (MovementQueue.RequestWalk; door opening: emit object
  interaction on closed doors blocking the leg) → interact
  (EmitObjectInteraction Chop down/Mine; fishing via
  EmitNpcInteraction on Fishing spot NPCs from the NPC seam)
  → until inventory full or stall → disposition choose
  (drop / bank at nearest known booth tile / cook fish on
  range-or-fire then bank/drop; sell falls back to drop —
  no shop seam for sessionless bots yet) → repeat; activity
  switch on site switchMinutes timer.
- Tools granted on assignment (bronze axe/pickaxe, net/rod/
  pot/harpoon + bait, tinderbox) — EnsureItem/EquipTool
  analogue; levels: site `levels` applied (agility 99),
  else rolled in tier band for the mode.
- Navigation: segmented walk (re-request in ≤20-tile legs),
  stuck detection (no progress → skip target 2 min, pick
  another), door-open emits, home/site return leg. Long
  routes/shortcut crossing deferred (named gap).

## Gaps named in slice 2

Combat training + PvP sites (slice 4), sell-to-shop (drop
fallback), smelt/light-fire dispositions (drop/bank/cook
only), long-route planner + shortcut/climb/ditch crossing,
outfits (levels only), persistence (slice 3).
