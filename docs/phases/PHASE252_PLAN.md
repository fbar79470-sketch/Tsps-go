# Phase 252 — Gap-fixing batch 52 (2027-01-02)

HEAD 490ecfb (Phase 251, content 685/685, quests 198/198,
~44 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 251 remaining list. Boost pacts cover every skill
and the minigame scoreboards are done, so this batch is
three more standings whose record was on-the-item/at-the-
object only:

1. Scoreboard HUDs beyond the boss bar: blowpipe scales
   and darts were visible only in the Check line on the
   pipe itself, and loads, checks and dismantles left no
   record.
2. Scoreboard HUDs beyond the boss bar: skillcape 99s,
   capes owned and boosts taken were visible only in the
   skills tab, the bank and the moment of wearing, and
   boosts left no record.
3. Scoreboard HUDs beyond the boss bar: Stronghold of
   Security floors claimed, sceptre charges and portal
   standing were visible only inside the Stronghold, and
   entries, descents and portal refusals left no record.

## Fixes

- toxicblowpipe/scoreboard252.go + charge.go +
  toxicblowpipe.go: blowpipe scoreboard — `::blowpipe`
  and `toxic-blowpipe:scoreboard` {player, scalesLoaded,
  dartsLoaded, checks, dismantles, lastDartID, pipesHeld,
  pipeWorn, pipeID, pipeName, scales, scalesMax, dartID,
  dartAmount, dartsMax, ready, totalScales, totalDarts}
  report the standing anywhere (worn pipe focused, else
  first carried); scales/darts actually loaded, a Check
  action and a dismantle count lifetime (the internal
  post-load check line counts no check).
- skillcapes/scoreboard252.go + boost.go + skillcapes.go:
  skillcape scoreboard — `::skillcape` and
  `skillcape:scoreboard` {player, boosts, lastBoostSkill,
  skillsAt99, skillsTotal, maxed, capesHeld,
  capeSkillsHeld, hoodsHeld, maxCapeHeld, wornCapeID,
  wornSkill, wornMaxCape, skills99} report the standing;
  a boost that actually raises a skill counts lifetime
  (below-99, already-above-99 and cooldown refusals
  count nothing).
- shortcuts/scoreboard252.go + shortcuts.go +
  stronghold.go: Stronghold of Security scoreboard —
  `::stronghold` and `stronghold-of-security:scoreboard`
  {player, entries, descents, portalUses,
  portalRefusals, claims, floorsClaimed, floorsTotal,
  complete, claimedFloors, sceptreHeld, sceptreImbued,
  sceptreCharges, sceptreMax, bootsHeld, warningsShown,
  descentWarningOff} report the standing; an entrance
  climb, a descent that actually schedules, a portal use
  or refusal and a first-time floor claim count lifetime
  (a repeat claim and an unscheduled descent count
  nothing).

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler, Shades of Mort'ton, Wintertodt,
Guardians of the Rift, Rogues' Den, Hallowed Sepulchre,
Brimhaven Agility Arena and Blast Furnace,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery/devotion/endurance/vitality/reaper/delver/
forager/angler/trapper/pilferer/runesmith/alchemist/
artisan/chef/forger/pyre/fletcher/grove/mason (boost
pacts cover every skill), region classifier is a
core-table approximation (exact borders, underground and
instance tiles ungated), PvP-world map-flags bit (bit
value unverified), Trouble Brewing vat scene, Soul Wars
avatar/graveyard scene, LMS fog/load-out scene, Clan
Wars arena scene, Fight Pits arena scene, Barbarian
Assault arena scene, Bounty Hunter crater scene, Mage
Training Arena room scenes, Pyramid Plunder timed-room
scene, Volcanic Mine vent/boulder scene, Tempoross cove
scene, Nightmare Zone dream arena scene, Fishing
Trawler sea scene, Shades of Mort'ton catacombs scene,
Wintertodt arena scene, Guardians of the Rift Temple of
the Eye scene, Rogues' Den maze scene, Hallowed
Sepulchre floor scenes, Brimhaven flashing-pillar scene,
Blast Furnace machinery jobs, Maze/Pillory scenes, Moons
camp scene, chatbox-driven interfaces, in-process
registries (matchmaking queues, Soul Wars/LMS/Clan
Wars/Fight Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits.
None live/phone-verified.
