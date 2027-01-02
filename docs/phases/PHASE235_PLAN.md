# Phase 235 — Gap-fixing batch 35 (2027-01-02)

HEAD eefad10 (Phase 234, content 685/685, quests 198/198,
~95 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 234 remaining list. Highest impact fixable — two
more Demonic Pacts, a Brimhaven scoreboard whose lifetime
tickets survive spending, and a Blast Furnace scoreboard
with a permit that actually expires:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver, forager, angler, trapper,
   pilferer and runesmith existed; `::league pact` refused
   everything else, and Herblore/Crafting had no boost pact.
2. Scoreboard HUDs beyond the boss bar: Brimhaven Agility
   Arena tracked laps and tickets with no scoreboard, and
   spending tickets erased the only record of earning them.
3. Scoreboard HUDs beyond the boss bar: Blast Furnace
   tracked dispenser bars, the coffer and a permit flag
   with no scoreboard and no lifetime smelted count, and
   the "ten minute" permit was a boolean that never
   expired (one payment, free use forever below 60).

## Fixes

- smallbatch/batch235.go + batch223.go: alchemist pact —
  `::league pact alchemist`; a landed accurate hit raises
  current Herblore by 1, capped at max+5 (core table),
  never lowering a higher boost. Artisan pact —
  `::league pact artisan`; same for Crafting.
  Echo hits trigger neither.
- smallbatch/batch235.go + batch197_world.go: Brimhaven
  scoreboard — `::brimhaven` and
  `brimhaven-agility-arena:scoreboard` {player, laps,
  tickets, ticketsEarned, xpValue, hookAffordable,
  hookTicketsNeeded} report the asking player's standing;
  tagging the pillar counts a persisted lifetime
  tickets-earned total (never counted before). Flashing-
  pillar scene remains a named gap.
- smallbatch/batch235.go + batch198_items.go: Blast
  Furnace scoreboard — `::blastfurnace` and
  `blast-furnace:scoreboard` {player, barsInDispenser,
  barKinds, coffer, permitActive, permitMinutesLeft,
  barsSmelted, smithingLevel, freeUse} report the
  standing; smelting counts persisted lifetime bars
  (never counted before) and the foreman permit is a real
  ten-minute expiry (legacy flag value reads expired).
  Machinery jobs remain a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler, Shades of Mort'ton, Wintertodt,
Guardians of the Rift, Rogues' Den, Hallowed Sepulchre,
Brimhaven Agility Arena and Blast Furnace, shared/PvP
minigame instances, other Demonic Pacts and combat
masteries beyond echo/leech/sparing/siphon/momentum/
swift/greed/fury/ward/aegis/precision/focus/sorcery/
devotion/endurance/vitality/reaper/delver/forager/
angler/trapper/pilferer/runesmith/alchemist/artisan,
region classifier is a core-table approximation (exact
borders, underground and instance tiles ungated),
PvP-world map-flags bit (bit value unverified), Trouble
Brewing vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Fishing Trawler sea scene, Shades of
Mort'ton catacombs scene, Wintertodt arena scene,
Guardians of the Rift Temple of the Eye scene, Rogues'
Den maze scene, Hallowed Sepulchre floor scenes,
Brimhaven flashing-pillar scene, Blast Furnace machinery
jobs, Maze/Pillory scenes, Moons camp scene,
chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits.
None live/phone-verified.
