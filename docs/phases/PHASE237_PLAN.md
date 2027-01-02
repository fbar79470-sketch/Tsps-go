# Phase 237 — Gap-fixing batch 37 (2027-01-02)

HEAD d8c26a7 (Phase 236, content 685/685, quests 198/198,
~89 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 236 remaining list. Highest impact fixable — two
more Demonic Pacts, a Temple Trekking scoreboard whose
lifetime points survive the per-trek reset (and whose
abandoned-trek points no longer ghost into the next
escort), and a Warriors' Guild scoreboard whose lifetime
tokens survive claiming:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion, endurance,
   vitality, reaper, delver, forager, angler, trapper,
   pilferer, runesmith, alchemist, artisan, chef and
   forger existed; `::league pact` refused everything
   else, and Firemaking/Fletching had no boost pact
   (Farming, Construction still have none).
2. Scoreboard HUDs beyond the boss bar: Temple Trekking
   tracked trips, trek points and the escorted follower
   with no scoreboard; finishing reset the points with
   no lifetime record, the reward token's points were
   not persisted (a relog before exchanging paid the
   floor reward), and starting a new escort never reset
   the persisted points, so an abandoned trek's points
   ghosted into the next one.
3. Scoreboard HUDs beyond the boss bar: the Warriors'
   Guild tracked the token ledger, keg ledger, defender
   tier and basement unlock with no scoreboard, and
   claiming tokens zeroed the ledger, erasing the only
   record of earning them.

## Fixes

- smallbatch/batch237.go + batch223.go: pyre pact —
  `::league pact pyre`; a landed accurate hit raises
  current Firemaking by 1, capped at max+5 (core table),
  never lowering a higher boost. Fletcher pact —
  `::league pact fletcher`; same for Fletching.
  Echo hits trigger neither.
- smallbatch/batch237.go + batch197_world.go: Temple
  Trekking scoreboard — `::trek` and
  `temple-trekking:scoreboard` {player, trips,
  pointsEarned, escorting, follower, difficulty, events,
  points, tokenPoints} report the standing; finishing a
  trek counts persisted lifetime points earned (never
  counted before), the reward token's points persist
  across a relog, and a fresh escort starts from zero
  points (abandoned-trek ghost closed).
- warriorsguild/scoreboard237.go + warriorsguild.go:
  Warriors' Guild scoreboard — `::warriors` and
  `warriors-guild:scoreboard` {player, tokensLedger,
  tokensCarried, tokensEarned, kegTokens, defenderTier,
  defender, nextDefender, basementUnlocked,
  entryTokensNeeded} report the standing; crediting
  tokens counts persisted lifetime tokens earned,
  multiplier included (never counted before).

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
artisan/chef/forger/pyre/fletcher (Farming/Construction
boost pacts still missing), region classifier is a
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
