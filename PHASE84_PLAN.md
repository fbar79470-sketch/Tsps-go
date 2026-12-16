# Phase 84 — Dwarf Cannon quest + dwarf multicannon

Upstream (read-only `~/tsps-bfd81e3`, commit bfd81e3):
`server/plugins/quests/quests/DwarfCannon.Quest.js` (554 lines),
`server/plugins/items/DwarfCannon.plugin.js` (23) +
`dwarfcannon/{Ammo 162, Common 183, Data 97, Decay 136, Firing 190,
Nulodion 61, Ornament 48, Restrictions 53, Setup 154}.js`,
`server/plugins/items/data/cannon-restrictions.json` (72 restrictions),
`server/tests/dwarf-cannon.test.cjs` (848 lines, key behaviours mirrored).
No verbatim import: restrictions/zones transcribed into Go tables citing
source. HEAD a13cca2, content 74/577, quests 37/193, 6,084 tests.
Tyler's VM down: no deploy, local commits only, no push.

## Quest census (DwarfCannon.Quest.js)

- Key `dwarf_cannon`, name "Dwarf Cannon", varp 0, started 1,
  completion 11, 1 QP, reward 750 Crafting XP, scroll item ammo mould
  (4, retained from Nulodion), label "An ammo mould", other rewards:
  use dwarf multicannons / make cannonballs / Black Guard membership.
  Cannonball smithing (`internal/content/smithing/cannonballs.go`)
  already gates on this key — completion must flip it (test).
- Saved stages: 1 repair railings, 2 railings reported (check
  watchtower), 3 find cave (remains taken / report done), 4 find Lollk,
  5 return to Lawgof, 6 repair cannon, 7 inspected (unused by
  transitions except journal/interface window), 8 cannon repaired,
  9 speak to Nulodion, 10 return notes, 11 complete.
  Native varp mapping (`nativeProgress`): stage 2 → 1 (Quest Helper /
  remains multiloc), 5 → 6, 6 → 7, else identity.
- NPCs: Captain Lawgof 5191, Nulodion 1400, Lollk 5190. Transcript
  pages "Dwarf Cannon" / "Captain Lawgof" (post-quest). Variant
  selection by stage (+ dwarf remains held at stage ≥3); Nulodion
  variants only stages 9/10 (null otherwise — his shop/lost-cannon
  dialogue is the cannon plugin's, below); Lollk variant at stage 4.
  Lawgof talk at stage 4 replays the rescue instructions sliced after
  step KcffSR (`remindAboutLollk`, onNpcInteraction Talk-to claim).
  Talking to Lawgof at stage 2 advances to 3 as the variant is picked.
- Prose conditions: no hammer / no railing / ≥1 railing / no inventory
  space (Nulodion stage 9 counts missing notes+mould) / already has
  remains / lost toolkit / lost notes / lost ammo mould / missing
  notes-or-mould.
- Start hook `quest:dwarf-cannon:start`: top up to 6 railings (14) +
  hammer (2347), stage 1. Dialogue actions: dTVH6M hammer, 09BKsq
  railing, KcffSR remains hand-in (stage 3→4, delete remains 0),
  VYQQX5 Lollk runs off (4→5), dqO_5X toolkit (1) hand-out (5→6, needs
  a free slot), R6x03x replacement toolkit (stages 6–7), A9qG_N toolkit
  returned (8→9), udZI3D Nulodion notes (3) + ammo mould (4) (9→10,
  free-slot check), vxwzuL/3LMqqz lost notes/mould replacements
  (stage 10), c8LrCL complete (stage ≥10, notes+mould held, notes
  deleted, mould kept).
- Objects: railings 15590–15595 Inspect; remains object 0 Take at
  (2567,3444,2); crate object 1 Search at (2571,9850,0); quest cannon
  15597 Inspect + toolkit-on-cannon; mud pile 13 Climb-over at
  (2621,9796,0) → (2623,3391,0).
- Railings: persisted attributes `dwarf-cannon:rails-fixed` (count) +
  `dwarf-cannon:rails-fixed-mask`; fixed varbits 2240–2245 resent on
  login. Inspect flow: stage ≥2 or already-fixed → "I've fixed all
  these railings now."; wrong stage → broken-railing statement box;
  stage 1 → statement box then attempt: no railing → player line;
  "You attempt to repalce the broken railing..." (transcript spelling);
  no hammer → message; else anim 4190, 5-tick countdown (keyed to the
  player upstream — walk/fight cancels; Go task + revalidation),
  50% success (unverified upstream): success consumes a railing, sets
  mask/varbit/count, "This railing is now fixed.", sixth → stage 2 +
  fixed-all line. Failure: one of 4 messages, 0–2 damage
  (HitDamage red/blue), one of 4 force-chat cries.
- Remains: stages 3 only effectively (<3 or ≥4 claim silently);
  already carrying → player line; else add remains, message, player
  line. Crate: stage 4 → Lollk transcript variant; else "You search
  the crate but find nothing."
- Cannon inspect: <6 claim silently; ≥8 fixed line; toolkit held →
  fix-it line; else Black Guard line.
- Repair interface 409: toolkit on cannon 15597 at stages 6–7 opens
  it (varbits 2235/2236/2237 tools, 2238 safety, 2239 spring zeroed;
  mechanism component (409<<16)|5 anim 3196 idle). Tool buttons 1–3
  select (varbit + raw model pairs 15328/15326, 15330/15329,
  15332/15331 — no Go raw-model sender seam: see gaps). Part targets
  7 safety (needs tool varbit 2236), 8 spring (2237), 9 gear (2235,
  needs safety+spring set) → close interface, stage 8, "Well done!
  You've fixed the cannon! Better go and tell Captain Lawgof."
  Anims: spring 3197, safety+spring 3199, safety alone 3201.
  Clicks gated on group 409, stages 6–7, interface 409 open.
- Journal per stage (upstream buildJournal verbatim lines).

## Cannon census (items/DwarfCannon.plugin.js, members)

Kinds: plain parts 6/8/10/12, locs 7/8/9/6, broken 14916, fire anims
506–513, turn 514–521; ornament parts 26520/26522/26524/26526, locs
43029/43030/43031/43027, broken 43028, fire 9230–9237, turn
9239–9246 (uncaptured upstream). One cannon per owner username.
Persisted attributes: `dwarf-cannon:state` {kind,x,y,z,stage,steel,
granite}, `dwarf-cannon:lost` {kind,stage[,steel,granite]},
`dwarf-cannon:recovered-ammo` {steel,granite}, `dwarf-cannon:load-x`.
Attribute values must survive save round-trip (map[string]any /
float64 reads).

- Vars: varp 1 firing flag 1<<20, varp 2 stage 1–4, varp 3 balls,
  varp 4 owned packed coord `(z<<28)|(x<<14)|y` of SW tile, varp 3551
  owned-temp (same, −1 picked up); varbit 1968 world 301%128=45,
  varbit 2180 setup time (process cycle), varbit 17870 load-x,
  varbit 12393 busy. sendVars sends only changes; login resends all
  (+ firing flag); clearVars: owned = player tile, temp −1, world/
  setup-time/balls/stage/firing 0.
- Setup ("Set-up" on cannon base / base (or)): refusals in order —
  one cannon already ("You cannot construct more than one cannon at a
  time."), missing/mixed parts, boat aboard → default restriction,
  restricted area message, 3×3 footprint obstructed ("There isn't
  enough space to set up a cannon here."). Footprint: centre = player
  tile, SW = centre−(1,1); obstructed = any footprint tile clipping &
  (BLOCKED_MASK | inner wall/corner flags) — outer-edge walls allowed.
  Busy varbit 1, movement reset; after 2 ticks (still on centre tile,
  refusal re-checked) base placed: spam part messages, anim 827,
  area sound 2876, loc per stage, face centre, save+vars; player runs
  off to first unblocked exit of 8 (SW-south first, captured) with
  walk/run directions; stand +2, barrels +3, furnace +3 ticks (each
  revalidates: owner registered, within 5 of centre, part held);
  stage 4 emits `dwarf-cannon:set-up`, +1 tick auto-loads to capacity.
  Recovered ammo seeds the new cannon (consumed once).
- Ammo: capacity 30, Combat Achievements Medium 35 / Hard 45 /
  Elite 60 (`combat-achievements:tier` query, unanswered = 30).
  Load granite (21728) first; steel (2) only while no granite loaded.
  Messages "You load the cannon with N (granite) cannonball(s)."
  Object options on "Dwarf multicannon": Fire (top up, no balls →
  "You need to load the cannon with cannonballs first.", firing flag
  next tick, turning from tick after), Empty (balls back atomically —
  stack-headroom aware preview, "You unload your cannon and receive
  Steel/Granite cannonball x N.", stop firing, flag clears next tick),
  Load X (first: busy + enter-amount prompt "Set load-x cannonballs
  (1 - CAP):", sets persisted amount + varbit 17870 + message; then
  loads that many; full → "Your cannon is already fully loaded.").
  Settings setting 450 click asks the same. Someone else's cannon →
  "This isn't your cannon."; no cannon at loc → fall through.
- Firing task (1 tick, per cannon): decay first, then firing. Owner
  gone/unregistered → stop. Direction order N,NE,E,SE,S,SW,W,NW; one
  turn per tick (turn sound 2877 + turn anim to new direction); if a
  target is in the facing zone it is shot first (fire anim, sound
  1667), then the turn, same tick. Zones: 8 transcribed polygons
  (49 central tiles match Wiki double-shot diagram; outer unverified).
  Target: NPC within 20, same plane, in zone, projectile ray from the
  3×3 cannon bounds to NPC bounds clear; canTarget: registered,
  hp > 0, not untargetable/dying, owner null-or-owner, same private
  area, definition has "Attack", name not in NO_CANNON_NPCS (Sand
  crab, Ammonite crab, Demonic gorilla, Kurask, Battle mage,
  Kolodion, Turoth, Vyrewatch Sentinel, Spiked Turoth, King kurask),
  not a sea creature, no attack-immunity timer, singles rule (owner's
  foe / NPC's foe), canAttackByPolicy. Attacker-of-owner preferred,
  else nearest. Shot: granite first, ball consumed + vars/save,
  projectile 53 steel / 1443 granite, heights 36→35, angle 2,
  progress 11, cycles 35 straight / 40 diagonal; accuracy roll =
  owner's style (ranged weapon → Ranged; powered staff → higher of
  Ranged/melee rolls; else melee) vs Ranged defence "heavy"; damage
  uniform 0..30 steel / 0..35 granite capped at NPC hp, 0 on miss;
  PendingHit delay 0, no accuracy re-roll, no XP, no after-hit
  effects — lands next tick; Ranged XP 2/damage paid on resolved hit
  (onCombatHitResolved, cannonball method identity), no Hitpoints XP.
  Out of ammo: stop + red "<col=ef1020>Your cannon is out of ammo.</col>"
  always; low/no-ammo notification popups per varbits 14175/14176/
  14177 (`notification:show`, title "Dwarf multicannon").
- Decay: age ticks while standing (also logged out); stage 4 breaks
  at 2500 ticks (25 min): broken loc, stop firing, "Your cannon has
  broken!"; gone at 3500 (10 more): loc removed, lost attribute with
  kind/stage/ammo, state cleared, vars cleared, red decayed message
  naming Nulodion. Repair (broken loc): age 0, whole loc, message.
  Pick-up (whole/broken/partial locs): parts so far + balls back
  atomically (preview incl. stack headroom), spam "You pick up the
  cannon. It's really heavy.", sound 2581, vars cleared, state
  cleared; no space → refusal, cannon untouched. Logout: stays up,
  stops firing, owner detached (setup stalls, decay continues).
  Login: load-x varbit resent; live cannon reattaches + vars resent;
  saved state with no live cannon (restart/world-hop) → lost to
  Nulodion + decayed message. `::cannondecay` developer command
  fast-forwards to next decay step. Death: upstream has no death hook
  (cannon stays up; verified by absence in Decay/Firing).
- Nulodion (1400) dialogue conditions/actions (transcript-owned
  words): sale — <6 free slots / ≥750,000 coins + space / <750,000;
  action line pays 750,000 for 4 plain parts + ammo mould +
  instruction manual (5), revalidated at payment. Reclaim — cannon
  still set up / <stage free slots (text says 4) / lost by
  world-hop-or-despawn / still has cannon; action "The dwarf gives
  you a new cannon." returns lost parts (kind/stage preserved),
  recovered ammo attribute set, revalidated (no standing cannon,
  space). No separate shop binding upstream — sale is dialogue.
- Ornament: shattered cannon ornament kit (26528) on each plain part
  → (or) part; Dismantle on (or) part → plain part + kit (needs a
  free slot, message otherwise). Kinds don't mix (setup parts check).
- Restrictions: 72 named areas transcribed (name, message, polygon
  areas with optional plane, one quest-gated: Tower of Magic only
  while `the_ascent_of_arceuus` stage 1–13 via `quest:get-stage`);
  default "You can't set up a cannon here." for private/instanced
  areas and boat. Even-odd polygon on tile coords. Entries with no
  areas upstream (instance-only names) never match by tile.

## Go seams: existing vs needed

Existing: quest runtime (`registerQuest`, variant/condition/action/
hook events, journal, varp mapping, `scheduleLater`, transcript
start + step slicing), object/item-on-object/item-action/item-on-item
hub families, interface-action clicks, dialogue boxes, HitDamage/
HitQueue, PendingHit + AddPendingHit, RollAccuracy/SpecialRolls,
GetMethod, MultiCombatBetween, CanAttackByPolicy, projectile builder,
object registry (Register/Deregister, type 10 face 0), RegionManager
clipping/blocked (game), tasks, persisted attributes, entered-amount
action, area sounds, object animation sender, combat-hit-resolved
hook, custom events (quest:get-stage, combat-achievements:tier,
notification:show, settings:setting-clicked, dwarf-cannon:set-up).
Needed (content-package seams installed by cmd/server, precedent:
farming/warriorsguild SetWorldSeams): task manager + cycle (or hub
GetTaskManager/Core.Cycle), online players (viewers), online NPCs
(target scan), RegionManager (footprint/ray/blocked), NPC info
(name+actions by id, for Attack option + immune names), boat-aboard
check. Sea-creature check: sailing owns the table — answer a
`sea-combat:creature-of` query there or fail open (gap). Raw-model
interface send (repair tool models) has no session seam — check
protocol/session for an encoder to wire; else gap with varbit-only
selection. Enter-amount prompt send: check session seam used by
shops/settings. Powered-staff detection: check GetMethod surface.

## Plan

1. Quest file `internal/content/quests/dwarfcannon.go` + registration
   (quests 37→38; registry-count tests 37→38) + quest tests
   (start/railings/remains/crate/toolkit/interface/Nulodion/complete/
   reward, smithing gate flip via quest:is-complete answer).
2. Cannon package `internal/content/dwarfcannon/` (data incl.
   transcribed restrictions + zones, common/setup/ammo/firing/decay/
   nulodion/ornament), plugin wiring in cmd/server (content 74→75),
   world seams, cannon tests mirroring upstream key behaviours
   (setup ticks/messages/vars, refusals, firing rotation/hit/XP,
   zones diagram, ammo granite-first/empty/load-x, pickup atomicity,
   decay/repair/lose/reclaim, logout/login, ornament, restrictions
   samples + Tower of Magic gate, Nulodion sale).
3. Build/vet/gofmt, CGO-free build, full serialized suite to
   `~/workspace/phase84-tests.log` counted from log, race on affected
   packages, AgentMcp scratch live leg if feasible (quest stage set,
   cannon setup, fire at NPC), PORT_STATUS gap entry 79
   (quests 37→38, content 74→75), logical commits, no push.
