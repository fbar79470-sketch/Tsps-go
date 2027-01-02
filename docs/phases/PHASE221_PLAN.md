# Phase 221 — Gap-fixing batch 21 (2027-01-02)

HEAD af6dcaf (Phase 220, content 685/685, quests 198/198,
~137 named-gap clauses). Tyler approved processing; commit
locally only, parent merges/pushes/archives, no deploy.
No verbatim upstream imports; ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per touched file.

## Census

Phase 220 remaining list. Highest impact fixable — a mode
the cores never track, a removal that never happens, and
a team score that is really a solo tally:

1. Raid mode variants (CM/EM/HM/XM): the CoX/ToB/ToA
   encounter cores track no mode, so Challenge/Entry/Hard/
   Expert completions have no tally and their Combat
   Achievements monsters (already in the CA data tables)
   never count or restore.
2. Grouping kicked/leaving removal: grouping:kick and
   grouping:leave mark members kicked/leaving and they
   stay listed forever — no timestamp, no period, no
   sweep; a kicked/leaving leader also blocks step-down
   handover candidates.
3. Trouble Brewing team score: brews are a per-player
   tally and won is just brews > 0; there is no red/blue
   team score, no opposing score and no draw.

## Fixes

- smallbatch/batch221.go + batch199.go command/advance +
  batch213.go restore table: CoX challenge, ToB entry/
  hard and ToA entry/expert modes. `::cox cm`, `::tob
  hard`, `::toa expert` (aliases em/hm/xm/story) start a
  run in that mode; the run mode is tracked per player,
  completion bumps a persisted per-mode counter, emits
  the mode Combat Achievements kill (count synced) and
  carries mode in the completed payload; the kill-count
  restore answerer covers the five mode monsters; status
  lists mode tallies. Leaving clears the run mode. Mode
  reward scaling/rooms remain named gaps.
- interfaces/grouping.go (+ groupingpanel.go get sweep):
  kicked/leaving marks carry persisted timestamps
  (kickedAt/leavingAt in groups.json; legacy flags are
  stamped on first sweep, so they get a full period).
  After the removal period (7 days, core table) a sweep
  on login and on grouping:get removes expired members,
  handing leadership to the step-down successor or the
  longest-tenured remaining member (kicked/leaving
  members are skipped as successors) and dissolving a
  group left empty. Unkick/stay clear the timestamp.
- smallbatch/batch221.go + batch218.go: shared red/blue
  team scores. Joining registers the player in the game,
  brewing adds to the team score, finishing compares
  team vs opposing score (won only when ahead; draw
  flagged; payload carries teamScore/opposingScore/draw)
  and the scores reset when the last participant
  finishes. Vat scene remains a named gap.

## Remaining (named, not hidden)

Templated raid/minigame scenes, raid mode reward scaling
and mode rooms, scoreboard HUDs beyond the boss bar,
group matchmaking, shared/PvP minigame instances,
league:pact-echo-hit and combat charge sparing, PvP-world
map-flags bit (bit value unverified), league region
gating, Trouble Brewing vat scene, Maze/Pillory scenes
and per-event reward tables, Moons camp scene/supplies,
chatbox-driven interfaces, in-process registries, Phase
200 engine-owned persistence limits. None
live/phone-verified.
