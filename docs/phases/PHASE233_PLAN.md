# Phase 233 — Gap-fixing batch 33 (2027-01-02)

HEAD 9e5166a (Phase 232, content 685/685, quests 198/198,
~101 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 232 remaining list. Highest impact fixable — two
more Demonic Pacts (the other gathering skills), a
Wintertodt scoreboard with no ghost round, and a
Guardians of the Rift scoreboard with a live games
counter:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver and forager existed;
   `::league pact` refused everything else, and Fishing/
   Hunter had no boost pact beside Mining/Woodcutting.
2. Scoreboard HUDs beyond the boss bar: Wintertodt tracked
   points, kills, warmth and the inside flag with only a
   points/kills line, and a logout inside left the inside
   flag, warmth and cold ticks set (the cold kept biting
   ashore next session).
3. Scoreboard HUDs beyond the boss bar: Guardians of the
   Rift tracked points and a persisted games counter that
   nothing ever incremented, with no scoreboard, and a
   logout inside left the inside flag set (abyssal kills
   outside still paid points).

## Fixes

- smallbatch/batch233.go + batch223.go: angler pact —
  `::league pact angler`; a landed accurate hit raises
  current Fishing by 1, capped at max+5 (core table),
  never lowering a higher boost. Trapper pact —
  `::league pact trapper`; same for Hunter. Echo hits
  trigger neither.
- smallbatch/batch233.go + batch199_raids.go: Wintertodt
  scoreboard — `::wintertodt` and
  `wintertodt:scoreboard` {player, points, kills, inside,
  warmth, crates, pointsToCrate} report the asking
  player's standing; logout inside ends the round exactly
  as leaving through the Doors of Dinh does (inside flag,
  warmth and cold ticks cleared), points/kills stand.
  Arena scene remains a named gap.
- smallbatch/batch233.go + batch199_raids.go: Guardians
  of the Rift scoreboard — `::gotr` and
  `guardians-of-the-rift:scoreboard` {player, points,
  games, inside, searchesAffordable, amuletObtained,
  ownsAmulet} report the standing; entering counts a game
  (the counter was persisted but never incremented) and
  logout inside clears the inside flag, points/games
  stand. Temple of the Eye scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross, Nightmare
Zone, Fishing Trawler, Shades of Mort'ton, Wintertodt
and Guardians of the Rift, shared/PvP minigame
instances, other Demonic Pacts and combat masteries
beyond echo/leech/sparing/siphon/momentum/swift/greed/
fury/ward/aegis/precision/focus/sorcery/devotion/
endurance/vitality/reaper/delver/forager/angler/trapper,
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
Guardians of the Rift Temple of the Eye scene,
Maze/Pillory scenes, Moons camp scene, chatbox-driven
interfaces, in-process registries (matchmaking queues,
Soul Wars/LMS/Clan Wars/Fight Pits/Volcanic Mine counts
included), Phase 200 engine-owned persistence limits.
None live/phone-verified.
