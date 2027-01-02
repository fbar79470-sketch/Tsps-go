# Phase 236 — Gap-fixing batch 36 (2027-01-02)

HEAD 381811a (Phase 235, content 685/685, quests 198/198,
~92 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 235 remaining list. Highest impact fixable — two
more Demonic Pacts, a Pest Control scoreboard whose wins
are finally counted, and a Giants' Foundry scoreboard
whose lifetime reputation survives spending:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver, forager, angler, trapper,
   pilferer, runesmith, alchemist and artisan existed;
   `::league pact` refused everything else, and
   Cooking/Smithing had no boost pact (Firemaking,
   Fletching, Farming, Construction still have none).
2. Scoreboard HUDs beyond the boss bar: Pest Control
   tracked commendation points, the waiting boat and the
   live match with no scoreboard, and wins were never
   counted (`pest-control:won` fired for diaries only).
3. Scoreboard HUDs beyond the boss bar: Giants' Foundry
   tracked reputation, swords and the preform with no
   scoreboard, and spending reputation in Kovac's shop
   erased the only record of earning it.

## Fixes

- smallbatch/batch236.go + batch223.go: chef pact —
  `::league pact chef`; a landed accurate hit raises
  current Cooking by 1, capped at max+5 (core table),
  never lowering a higher boost. Forger pact —
  `::league pact forger`; same for Smithing.
  Echo hits trigger neither.
- pestcontrol/scoreboard236.go + match.go: Pest Control
  scoreboard — `::pestcontrol` and
  `pest-control:scoreboard` {player, points, pointsCap,
  wins, inMatch, waitingBoat} report the asking player's
  standing; a rewarded win increments the persisted
  lifetime wins counter (never counted before).
- smallbatch/batch236.go + batch198_items.go: Giants'
  Foundry scoreboard — `::foundry` and
  `giants-foundry:scoreboard` {player, reputation,
  reputationEarned, swords, preformTier, toolStage,
  temperature, bladeAffordable, bladeReputationNeeded}
  report the standing; handing in a sword counts
  persisted lifetime reputation earned (never counted
  before).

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
artisan/chef/forger (Firemaking/Fletching/Farming/
Construction boost pacts still missing), region
classifier is a core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (bit value unverified), Trouble Brewing
vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare
Zone dream arena scene, Fishing Trawler sea scene,
Shades of Mort'ton catacombs scene, Wintertodt arena
scene, Guardians of the Rift Temple of the Eye scene,
Rogues' Den maze scene, Hallowed Sepulchre floor
scenes, Brimhaven flashing-pillar scene, Blast Furnace
machinery jobs, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits.
None live/phone-verified.
