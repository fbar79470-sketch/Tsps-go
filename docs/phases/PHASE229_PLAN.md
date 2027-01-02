# Phase 229 — Gap-fixing batch 29 (2027-01-02)

HEAD 82a9116 (Phase 228, content 685/685, quests 198/198,
~113 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 228 remaining list. Highest impact fixable — two
more Demonic Pacts, a Bounty Hunter scoreboard with kill/
death counters and no ghost crater state, and a Mage
Training Arena scoreboard:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis and precision existed; `::league pact` refused
   everything else, and Ranged/Magic had no boost pact
   beside Strength/Defence/Attack.
2. Scoreboard HUDs beyond the boss bar: Bounty Hunter
   tracked points/emblem/target with no scoreboard and no
   kill/death counters, and a logout inside the crater
   left the inside flag and target set for the next
   session.
3. Scoreboard HUDs beyond the boss bar: Mage Training
   Arena tracked per-room Pizazz Points with no scoreboard
   outside the rewards dialogue.

## Fixes

- smallbatch/batch229.go + batch223.go: focus pact —
  `::league pact focus`; a landed accurate hit raises
  current Ranged by 1, capped at max+5 (core table),
  never lowering a higher boost. Sorcery pact —
  `::league pact sorcery`; same for Magic. Echo hits
  trigger neither.
- smallbatch/batch229.go + batch199.go: Bounty Hunter
  scoreboard — `::bountyhunter score` and
  `bounty-hunter:scoreboard` {player, points, emblemTier,
  emblemValue, target, inside, teleportUnlocked, kills,
  targetKills, deaths} report the asking player's
  standing; crater kills now increment the persisted
  `bounty-hunter:kills`/`-target-kills`, a crater death
  increments `bounty-hunter:deaths` and clears the target,
  and logout inside clears the inside flag and target.
  Crater scene remains a named gap.
- smallbatch/batch229.go + batch196_world.go: Mage
  Training Arena scoreboard — `::mta` and
  `mage-training-arena:scoreboard` {player, points,
  totalPoints, hatGiven, bonesToPeaches, affordable}
  report per-room Pizazz Points and which headline rewards
  are currently affordable. Room scenes remain named gaps.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter and Mage Training Arena,
shared/PvP minigame instances, other Demonic Pacts and
combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery, region classifier is a core-table approximation
(exact borders, underground and instance tiles ungated),
PvP-world map-flags bit (bit value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty Hunter
crater scene, Mage Training Arena room scenes, Maze/
Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits counts included),
Phase 200 engine-owned persistence limits. None
live/phone-verified.
