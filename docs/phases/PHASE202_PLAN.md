# Phase 202 — Gap-fixing batch 2 (2027-01-01)

HEAD 843116f (Phase 201, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS inert paragraphs, docs/SEAMS.md known
limits, 76 per-file "Named gaps" headers (~230 clauses
remaining after Phase 201), plus a hub-event census:
82 literal EmitCustomEvent names with no OnCustomEvent
(149 counting the instance.emit/emitEvent helpers), most
of them notifications; the asks among them are the fixable
class. Highest impact per the queue: the instances/HUD
seams every encounter core names, plus unanswered asks
whose answerer core has landed.

Findings:

1. Encounter cores (encounter199: CoX, Fractured Archive,
   ToB, ToA, Maggot King) are chat-only: no PrivateArea
   instance, and no boss-hud:* emits — interfaces/bosshud.go
   itself notes "No Go boss emits them yet". The engine
   instance system (PrivateArea, private-area:entered,
   destroy-on-empty) and the boss HUD (interface 303) both
   exist unwired from these cores.
2. `escape-crystal:anywhere` still unanswered: inside a
   raid core the crystal refuses outside the Wilderness,
   even though Phase 201 made raids claim it.
3. `league:complete-task` emitted (slayer helm assembly,
   mummy ablaze) with no listener: LeagueMode records no
   completed tasks.
4. `skillcape:has-perk` answered only for the typed
   payload; the map-payload asker (carried-light check,
   FIREMAKING + inventory) reads false forever.

## Fixes

- batch202.go: reusable instance+HUD seam for encounter
  cores — per-player PrivateArea over the entry map square
  (counts-as-main-world until templated raid scenes exist,
  so visibility/combat with the not-yet-spawned boss is not
  broken), boss-hud:show/update/hide across room
  progression, walk-out/leave/complete all tear the
  instance and HUD down, `::x leave` added. Wired into
  encounter199 (5 entries).
- EscapeCrystal answers escape-crystal:anywhere from the
  raid-claimed state.
- LeagueMode listens league:complete-task: deduped,
  persisted completed-task list, league:task-complete
  re-emitted (no invented point values).
- SkillCapes answerPerk accepts the map payload shape too.

## Remaining (named, not hidden)

Templated raid/minigame scenes (real instance coords,
spawned bosses, exact rotations/hazards), scoreboard HUDs
beyond the boss bar, group matchmaking, book:open viewer,
league:pact-echo-hit and combat:consume-charge sparing
(no producer data), PvP-world tag term, chatbox-driven
interfaces, in-process registries, Phase 200 engine-owned
persistence limits. None live/phone-verified.
