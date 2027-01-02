# Phase 212 — Gap-fixing batch 12 (2027-01-01)

HEAD f3b2b4b (Phase 211, content 685/685, quests 198/198,
~165 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 240 literal EmitCustomEvent names / 828
OnCustomEvent names, 75 literal emit-only, 110 listen-only
by mention scan, plus a diary-producer payload check
(listener field reads vs producer map keys/struct fields).
Highest impact fixable — dead actions whose owner core
already landed:

1. `fishing-trawler:catch-awarded` producer sent
   `{player, item: "raw_mantaray"}` per manta; the
   Ardougne diary reads `fish: [{itemId, amount}]` (the
   whole net award, clearing its stage each award), so
   the manta stage never recorded.
2. `arceuus-library:book-handed-in` producer sent
   `{player, customer: <name>, book}`; the Kourend diary
   reads `npcId` against {7047, 7048, 7049}, so the
   hand-in task never completed. The producer's own
   customer-id is a 1/2/3 index, not the NPC id, and no
   name-to-NPC-id mapping exists in the repo.
3. Combat Achievements counts byEvent monsters only from
   `combat-achievements:kill` (its NPC-death counter
   skips them: Barrows, Bryophyta/Obor and Cerberus
   already emit), but the smallbatch boss cores record
   kills through `killCount195` and never emit — Zulrah
   (also the Western diary task), Scurrius, Skotizo,
   Vardorvis, Nex, Amoxliatl, Abyssal Sire, Araxxor,
   Doom of Mokhaiotl, Royal Titans, Wintertodt, Moons
   of Peril and the three raids never counted. The
   Wilderness bosses share one generic label, so
   Callisto/Venenatis/Vet'ion need the NPC name.

## Fixes

- batch212.go: `caKill212` from `killCount195` — emits
  `combat-achievements:kill {player, monster, count}`
  only for byEvent labels (aliases: Royal Titan, Moons
  of Peril chest; Vardorvis (Awakened) emits without
  count so the awakened tally cannot overwrite the
  normal one). Non-byEvent labels stay silent (the CA
  NPC-death counter already counts them; emitting
  would double-count). `wildernessCA212` maps the
  death NPC name for Callisto/Venenatis/Vet'ion.
- Trawler net payout aggregates the resolved catch and
  emits `catch-awarded {player, fish: [{itemId,
  amount}]}` once, empty fish included so a stale
  diary stage clears.
- Kourend diary hand-in also accepts the producer's
  `customer` name (Sam / Professor Gracklebone /
  Villia); the npcId shape is kept.

## Remaining (named, not hidden)

byEvent CA producers still missing where no killCount195
label exists: Tempoross, TzTok-Jad, TzKal-Zuk,
TzHaar-Ket-Rak, Crystalline/Corrupted Hunllef, Fortis
Colosseum, wilderness single variants (Artio/Spindel/
Calvar'ion), raid mode variants (CM/EM/HM/XM). Plus the
Phase 211 remainder: templated raid/minigame scenes,
scoreboard HUDs beyond the boss bar, group matchmaking,
shared/PvP minigame instances, kicked/leaving removal
and step-down timing, book:open viewer,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit, league region gating,
giants-foundry:process/-leave,
song-of-the-elves:claims-light-pillar, Trouble Brewing
game-end producer, random-event completion/rewards,
adminpanel:teleport-destinations contributors,
chatbox-driven interfaces, in-process registries,
Phase 200 engine-owned persistence limits. None
live/phone-verified.
