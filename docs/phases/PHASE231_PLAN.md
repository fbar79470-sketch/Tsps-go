# Phase 231 — Gap-fixing batch 31 (2027-01-02)

HEAD 88be085 (Phase 230, content 685/685, quests 198/198,
~107 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 230 remaining list. Highest impact fixable — two
more Demonic Pacts, a Tempoross scoreboard with no ghost
game, and a Nightmare Zone scoreboard with no ghost
dream:

1. Other Demonic Pacts/combat masteries: only echo, leech,
   sparing, siphon, momentum, swift, greed, fury, ward,
   aegis, precision, focus, sorcery, devotion and
   endurance existed; `::league pact` refused everything
   else, and Hitpoints/Slayer had no boost pact beside
   the other combat-adjacent stats.
2. Scoreboard HUDs beyond the boss bar: Tempoross tracked
   in-game points/energy and banked permits/subdued with
   no scoreboard, and a logout mid-game left the in-game
   flag, points and drained energy set.
3. Scoreboard HUDs beyond the boss bar: Nightmare Zone
   tracked points/coffer and dream mode/kills with no
   scoreboard outside Dominic's dialogue, waking left the
   dream-kill count stale, and a logout mid-dream left
   the dream set.

## Fixes

- smallbatch/batch231.go + batch223.go: vitality pact —
  `::league pact vitality`; a landed accurate hit raises
  current Hitpoints by 1, capped at max+5 (core table),
  never lowering a higher boost. Reaper pact —
  `::league pact reaper`; same for Slayer. Echo hits
  trigger neither.
- smallbatch/batch231.go + batch197_world.go: Tempoross
  scoreboard — `::tempoross` and `tempoross:scoreboard`
  {player, points, energy, inGame, permits, subdued,
  permitsAtSubdue} report the asking player's standing;
  logout mid-game ends the game (flag/points cleared,
  energy reset), banked permits/subdued stand. Cove
  scene remains a named gap.
- smallbatch/batch231.go + batch198_items.go: Nightmare
  Zone scoreboard — `::nmz` and
  `nightmare-zone:scoreboard` {player, points, coffer,
  dream, inDream, dreamKills, imbuesAffordable} report
  banked and in-dream standing; waking clears the stale
  dream-kill count and logout mid-dream clears the dream
  and its kills, points/coffer stand. Dream arena scene
  remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode rooms,
scoreboard HUDs beyond the boss bar, Trouble Brewing,
Soul Wars, Last Man Standing, Clan Wars, Fight Pits,
Barbarian Assault, Bounty Hunter, Mage Training Arena,
Pyramid Plunder, Volcanic Mine, Tempoross and Nightmare
Zone, shared/PvP minigame instances, other Demonic Pacts
and combat masteries beyond echo/leech/sparing/siphon/
momentum/swift/greed/fury/ward/aegis/precision/focus/
sorcery/devotion/endurance/vitality/reaper, region
classifier is a core-table approximation (exact borders,
underground and instance tiles ungated), PvP-world
map-flags bit (bit value unverified), Trouble Brewing
vat scene, Soul Wars avatar/graveyard scene, LMS
fog/load-out scene, Clan Wars arena scene, Fight Pits
arena scene, Barbarian Assault arena scene, Bounty
Hunter crater scene, Mage Training Arena room scenes,
Pyramid Plunder timed-room scene, Volcanic Mine
vent/boulder scene, Tempoross cove scene, Nightmare Zone
dream arena scene, Maze/Pillory scenes, Moons camp
scene, chatbox-driven interfaces, in-process registries
(matchmaking queues, Soul Wars/LMS/Clan Wars/Fight
Pits/Volcanic Mine counts included), Phase 200
engine-owned persistence limits. None live/phone-verified.
