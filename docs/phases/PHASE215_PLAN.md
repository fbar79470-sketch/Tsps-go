# Phase 215 — Gap-fixing batch 15 (2027-01-01)

HEAD 62001bf (Phase 214, content 685/685, quests 198/198,
~155 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 226 literal EmitCustomEvent names / 828
OnCustomEvent names, 74 literal emit-only, 110 listen-only
never mentioned elsewhere (Phase 214 method; literal-name
count varies with wrapper emits). Quest/smallbatch
listener check (no other file mentions the name) plus an
owner-core check. Highest impact fixable — quest seams
whose owner core already landed but never emits/asks:

1. Sailing port tasks: Prying Times listens
   `sailing:port-task-completed` {player, task:{id}} for
   its delivery task (600), but the ledger/bounty
   completion cores count, pay and replace on the board
   without emitting it; only the quest's one-tick
   re-check covered the stage.
2. Moons of Peril: Perilous Moons answers
   `moons-of-peril:can-enter` and counts
   `moons-of-peril:killed` {player, moon:"blood"|...},
   but the boss core credited moon kills and opened the
   lunar chest without asking or emitting either (the
   quest's own NPC-death fallback masked the kill side).
3. Giants' Foundry: Sleeping Giants answers
   `giants-foundry:mould-access` (refused mid-quest
   before the mould briefing) and `giants-foundry:
   tool-check` (Kovac's wrong-tool/wrong-temperature
   lines, sets stop), but the foundry core started
   swords without the mould ask and let the preform be
   worked at any tool in any order, handing in
   unworked.

## Fixes

- sailing/phase215.go: `portTaskCompleted215` emits
  `sailing:port-task-completed` {player, task:{id, name,
  type}}; called from courier completion
  (porttask_ledger.go) and bounty hand-in
  (porttask_bounty.go).
- smallbatch/batch215.go: moon slug + killed payload,
  `moonsCanEnter215` (default allowed when unanswered),
  foundry tool order (hammer/grind/polish), temperature
  band, tool-check payload, `foundryMouldAccess215`
  (default allowed when unanswered).
- batch199_raids.go: moon kill credit and chest open
  ask can-enter; a credited kill emits
  `moons-of-peril:killed`.
- batch198_items.go: start-sword asks mould-access and
  resets tool stage; tool use enforces order via
  tool-check (stop honoured, wrong tool does not
  progress); hand-in requires the finished stage.
- batch205.go: commission seats tool stage 0; discard
  resets it.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
Ket-Rak infinite kills, Wilderness per-boss tallies,
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
book:open viewer, league:pact-echo-hit and combat charge
sparing, PvP-world map-flags bit, league region gating,
giants-foundry:process/-leave, moons-of-peril:camps-open
(no camps core to ask), song-of-the-elves:
claims-light-pillar, Trouble Brewing game-end producer,
random-event completion/rewards, adminpanel:
teleport-destinations contributors, chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits. None
live/phone-verified.
