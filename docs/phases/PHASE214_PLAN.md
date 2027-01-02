# Phase 214 — Gap-fixing batch 14 (2027-01-01)

HEAD 747db93 (Phase 213, content 685/685, quests 198/198,
~158 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 240 literal EmitCustomEvent names / 828
OnCustomEvent names, 75 literal emit-only, 110 listen-only
never mentioned elsewhere. Diary-producer payload check
(listener field reads vs producer keys) plus a reward-shop
give check. Highest impact fixable — dead actions whose
owner core already landed:

1. Miscellania approval: `miscApproval198` asks
   `miscellania:get-approval` with `{approval: nil}` but
   Throne of Miscellania answers `value` (0-127), so the
   Managing Miscellania core always fell back to its own
   attribute (default 100). Its `approval-changed` emit
   carries `{approval: percent}` but the Fremennik diary
   reads `value`/`max`, so that path never credited the
   100%-support task.
2. Shades of Mort'ton pyres: the minigame core burns
   remains for Prayer XP but emits nothing — the quest's
   stage 75/80 listeners (`shades-of-mortton:pyre-logs` /
   `-cremated`), the Morytania magic/redwood diary task
   (reads `wood`) and the Treasure Trails skill challenge
   (reads `remains`) were all dead, and the pyre logs were
   never consumed.
3. Reward shops that take points and give nothing:
   Barbarian Assault granite body (95 points, diary task
   then needs the equip) and Mage Training Arena master
   wand / infinity top. MTA also deducted Bones to
   Peaches points before its Magic 60 check, so a refusal
   still charged.

## Fixes

- batch214.go: `miscApprovalFrom214` (value 0-127 beside
  approval), `miscApprovalChanged214` payload
  (approval percent + value/max), pyre-log table +
  `pyreWood214`/`takePyreLogs214`, reward item ids.
- batch198.go: miscApproval198 reads both keys;
  bumpMiscApproval198 emits the diary shape too.
- batch195.go: pyre burn consumes held pyre logs (wood
  from the log name; sacred-oil-only burns keep wood "")
  and emits `shades-of-mortton:pyre-logs` then
  `shades-of-mortton:cremated` {player, wood, remains,
  level}.
- batch197_world.go: granite body given (10564).
- batch196_world.go: MTA item rewards given (6914/6916);
  Bones to Peaches Magic check before points move.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
Ket-Rak infinite kills, Wilderness per-boss tallies,
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
book:open viewer, league:pact-echo-hit and combat charge
sparing, PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits. None
live/phone-verified.
