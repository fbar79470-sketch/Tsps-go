# Phase 103 — Slayer Tower

Upstream: `areas/SlayerTower.plugin.js` (150 lines), members.
Dependency read: `world/Darkness.plugin.js` `hasLightSource` only
(187 lines; the Darkness plugin itself — Lumbridge Swamp Caves
insect damage / attack gate — is NOT this phase and stays with
the queued Lanterns batch; its light-source id sets are
transcribed here so the basement overlay lifts correctly).

## Census

- Entrance double door at (3428,3535): closed leaves 2108/2111
  rot 1 in the doorway; open leaves 2112/2113 a tile north,
  rot 0/2. Opening either swings both + gargoyle statues
  (3426,3534)/(3430,3534) 5116→5117 type 10 rot 2; closing
  reverses. Sounds open 46/2717/2717, close 60/2718/2718.
  Shared world state (one entranceOpen flag); redundant
  open/close clicks claim without re-swinging. Upstream runs
  before objects/Doors (areas/ ordering) → Go claims via
  OnBeforeObjectInteraction (Stronghold/blackknights precedent),
  matching leaf id+tile+option open/close only.
- Basement ladder: top 30191 → landing (3412,9932,3); bottom
  30192 → exit (3417,3536,0). Claims `ladders:climb`, emits
  `ladders:climbUp` with explicit destination (reach anim both
  ways, ladders mechanism owns movement).
- Basement area bounds (3392..3455, 9920..9983, plane 3):
  darkness overlay while no light source — varbit 278 = 1/0,
  sub-interface (161<<16|1) group 97 type 1 / close on light
  or leave (not on logout). Sent only on change per player
  (WeakMap → map, deleted on leave). Process hook re-checks
  each tick (lighting/extinguishing downstairs).
- Light source (Darkness.hasLightSource transcribed): carried
  lit set in inventory or equipment, equipped-only set in
  equipment, Firemaking cape perk via `skillcape:has-perk`
  {FIREMAKING, inventory:true}.

## Go seams (all exist)

OnBeforeObjectInteraction, OnCustomEvent ladders:climb /
EmitCustomEvent ladders:climbUp (ladders.ClimbClaimEvent /
ClimbEvent), Api.GetObjectManager Register/Deregister/Get,
Api.RegisterArea + game.NewArea/NewBoundary hooks,
session SendVarbit/SendSubInterface/CloseSubInterface/SendSound.

## Gaps (named)

- Darkness plugin proper unported (caves damage/attack gate) —
  queued Lanterns batch; only its hasLightSource sets ride here.
- No ObjectManager installed → swing still claims + sounds,
  leaves/statues don't move (never stuck: generic Doors is
  claimed either way, matching upstream claim shape).
- Not live/phone-verified (VM down).
