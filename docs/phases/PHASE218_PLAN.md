# Phase 218 — Gap-fixing batch 18 (2027-01-02)

HEAD b5f6378 (Phase 217, content 685/685, quests 198/198,
~146 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 665 literal EmitCustomEvent names / 826
OnCustomEvent names. Highest impact fixable — cores that
landed without their producer or asker:

1. Zombie Walk/Dance emotes lock on the gravedigger
   random event, but no gravedigger event existed in the
   table; Stronghold of Security claims sent raw emote
   varbit ids but never emitted `emotes:unlock`, so the
   Emotes persistence never recorded Idea/Stamp/Flap/Doh.
2. Trouble Brewing joined a team and teleported, but
   nothing brewed and no game ended:
   `trouble-brewing:completed` (pieces-of-eight payer +
   Morytania diary listener) had no producer.
3. `adminpanel:teleport-destinations` had ~20
   contributors (map and typed shapes) and no asker.

## Fixes

- smallbatch/batch199.go + batch217.go: gravedigger
  event (Leo, appended so chooser indices do not shift);
  completion walks emote_zombie_walk then
  emote_zombie_dance. shortcuts/stronghold.go: claims
  and login re-emit `emotes:unlock` with the
  sos_emote_* names beside the raw varbit send.
- smallbatch/batch218.go + batch195_world.go: joining
  starts a game (brews reset), talking to your captain
  brews one rum from a full ingredient set (consumed
  across slots; buckets do not stack), Honest Jimmy
  ends the game emitting `trouble-brewing:completed`
  {won: brews>0, brews} and clears the team (no double
  pay). Vat scene/team score remain named gaps.
- admincommands/tele218.go: `::tele <name>` collects
  the catalogue in both payload shapes, de-duplicates,
  exact-then-substring matches and teleports;
  `::tele list` prints names; coordinates unchanged.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
Ket-Rak infinite kills, Wilderness per-boss tallies,
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
book:open viewer, league:pact-echo-hit and combat charge
sparing, PvP-world map-flags bit, league region gating,
moons-of-peril:camps-open (no camps core to ask),
song-of-the-elves:claims-light-pillar, Trouble Brewing
vat scene/team score, Maze/Pillory random-event scenes
and per-event reward tables beyond the shared core,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits. None
live/phone-verified.
