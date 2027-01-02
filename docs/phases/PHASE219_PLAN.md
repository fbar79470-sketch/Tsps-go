# Phase 219 — Gap-fixing batch 19 (2027-01-02)

HEAD be39bb5 (Phase 218, content 685/685, quests 198/198,
~143 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Hub census: 430 literal emit names (EmitCustomEvent/emit/
Emit) / 840 OnCustomEvent names. Highest impact fixable —
named gaps whose owner core landed without its answerer,
completion or viewer:

1. `song-of-the-elves:claims-light-pillar` emitted by
   Mourning's End Part II with no answerer (and no player
   in the payload, so none could answer per-player).
2. Maze/Pillory random events are message-only: starting
   one sets the active flag with no way to complete or be
   paid; only the ten-minute expiry clears them.
3. `book:open` emitted by GoblinBook/ReadingBooks with no
   viewer; reading falls back to a chatbox summary line.

## Fixes

- quests/mourningsendpartii.go: claim payload carries the
  player. quests/songoftheelves.go: answers claimed while
  Song of the Elves is started-not-complete and handles
  the Pillar of Light search itself then; before/after,
  ME2's search stands.
- smallbatch/batch219.go + batch199.go hook: Maze sets a
  shrine target tile and a three-minute deadline on start;
  reaching it completes through the shared reward core
  plus a time-scaled coin bonus, expiry clears the event.
  Pillory sets three locks with a shown key shape;
  `::pillory <shape>` (or Unlock on a Pillory object for
  the prompt) answers each lock, third completes. Scenes
  (maze instance, pillory model) remain named gaps.
- smallbatch/batch219.go + batch198.go: readBook198 puts
  the summary in the payload; ReadingBooks answers
  book:open with a dialogue-box page (title + summary),
  handled=true; no dialogue manager keeps the chatbox
  fallback. Book interface remains a named gap.

## Remaining (named, not hidden)

Raid mode variants (CM/EM/HM/XM — cores track no mode),
Ket-Rak infinite kills, Wilderness per-boss tallies,
templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal and step-down timing,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit, league region gating,
moons-of-peril:camps-open (no camps core to ask),
Trouble Brewing vat scene/team score, Maze/Pillory scenes
and per-event reward tables beyond the shared core,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits. None
live/phone-verified.
