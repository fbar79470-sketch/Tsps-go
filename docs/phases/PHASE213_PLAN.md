# Phase 213 — Gap-fixing batch 13 (2027-01-01)

HEAD a77cc6d (Phase 212, content 685/685, quests 198/198,
~162 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 235 literal EmitCustomEvent names / 828
OnCustomEvent names, 73 literal emit-only, 110 listen-only
never mentioned elsewhere. Highest impact fixable — the
byEvent Combat Achievements producers Phase 212 named as
still missing. CA counts its byEvent monsters only from
`combat-achievements:kill` (its NPC-death counter skips
them), and `restoreKills` asks `combat-achievements:
kill-count`, which only Barrows and the giant lairs
answer. The cores below already track persisted
completion counters; CA never heard about any of them:

1. Tempoross (`tempoross:subdued`), Gauntlet
   (`gauntlet:completions` / `gauntlet:corrupted-
   completions`, Hunllef kill), Colosseum
   (`colosseum:sol-kills`), Inferno
   (`inferno:completions`) — counters exist, no emit.
2. Fight Caves and TzHaar-Ket-Rak — no completion
   counter at all (wave / last-completed challenge only),
   so Jad/Ket-Rak kills were uncountable.
3. Wilderness single variants Artio/Spindel/Calvar'ion —
   Phase 212 left them unmapped; the CA collection-log
   table already pairs them with Callisto/Venenatis/
   Vet'ion ("Callisto and Artio" etc.), so they count
   for those monsters.
4. Pre-existing tallies (Phase 212 monsters included)
   never restored into CA on login: nobody answered
   `combat-achievements:kill-count` for smallbatch.

## Fixes

- batch213.go: `caCompletion213` emits
  `combat-achievements:kill {player, monster, count}`
  with the post-increment persisted tally as count (CA
  adds one and raises to count, so sync is exact).
  Wired at Tempoross subdue, Hunllef death (Crystalline
  vs Corrupted by run mode), Sol Heredit death (Fortis
  Colosseum), Inferno completion (TzKal-Zuk), Fight
  Cave Jad win (TzTok-Jad, new persisted
  `tzhaar:fight-cave-completions`), Ket-Rak finite
  challenge completion (new persisted
  `tzhaar-ket-rak:completions`; infinite Jad kills do
  not emit — no CA count semantics for them in repo).
- `wildernessCA212` maps Artio→Callisto, Spindel→
  Venenatis, Calvar'ion→Vet'ion beside the group forms.
- `combat-achievements:kill-count` answerer for every
  smallbatch byEvent monster with a per-monster
  persisted tally (Phase 212 + 213 sets), registered
  from TzhaarFightCaves like earlier register* seams.
  Wilderness bosses excluded: their tally is one shared
  counter including Scorpia, so it cannot answer
  per-monster.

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
