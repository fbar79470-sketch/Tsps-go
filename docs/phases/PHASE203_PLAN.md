# Phase 203 — Gap-fixing batch 3 (2027-01-01)

HEAD 9296c23 (Phase 202, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS inert paragraphs, docs/SEAMS.md known
limits, 76 per-file "Named gaps" headers (~225 clauses
remaining after Phase 202), plus a hub-event census:
664 distinct literal emit names, 784 distinct literal
listener names, 229 emit-only names (mostly notifications;
constant-named listeners undercount), 9 ask-shaped
(result/handled readback) emit-only names. Of those 9,
most are optional hooks with a working fallback
(deaths-office greet/collect, side-journal shortcut,
tutorial-island leave, song-of-the-elves claim) — not
gaps. Highest impact fixable:

1. The Phase 202 instance+HUD seam only covers the five
   encounter199 raids. Solo/private boss cores with an
   inside flag still run chat-only: TzHaar-Ket-Rak (195),
   Whisperer / Phantom Muspah / Yama / Nightmare (197),
   Nex (198). Shared-world minigames (Guardians of the
   Rift, Wintertodt) and PvP cores (Bounty Hunter, Clan
   Wars, LMS, Soul Wars) are deliberately not per-player
   instanced.
2. No world-tag seam: the world definition's global tags
   (unbounded zones) are read only by consumables wiring.
   BlightedSpellSacks' PvP-world term is unanswered and
   the teleport Wilderness gate has no PvP-world bot
   exemption (both named gaps).
3. `combat-achievements:reset-best` is emitted by the CA
   interface with no listener; the only personal-best
   producer (Brutus, ides.go) never hears the reset, so
   the reset button is dead.

Also found: enterInstance202 shows the boss HUD but
registers nothing when the player is already in a real
private area, so exitInstance202 can never hide it.

## Fixes

- batch202 seam: HUD-only registration when a real
  private area already holds the player (exit hides the
  HUD, clears the inside flag); wired into the six solo
  boss cores above (entry enter, death/leave exit,
  Ket-Rak HUD counts Jads remaining).
- game.SetGlobalWorldTags / HasGlobalWorldTag (atomic,
  boot-installed from unbounded world zones in
  cmd/server); BlightedSpellSacks allows blighted sacks
  on a PvP-tagged world; teleport Wilderness-level gate
  exempts player bots on a PvP-tagged world.
- Ides of Milk answers combat-achievements:reset-best
  for Brutus (clears the stored best, handled=true).

## Remaining (named, not hidden)

Templated raid/minigame scenes (real instance coords,
spawned bosses, exact rotations/hazards), scoreboard
HUDs beyond the boss bar, group matchmaking, shared/PvP
minigame instances, book:open viewer (interface 680
component ids unknown — chat summary stands),
league:pact-echo-hit and combat:consume-charge/
-melee-charge sparing (no producer data), PvP-world
map-flags bit and wilderness attack-range branch (bit /
configured range unknown), league region gating for
LadyOfTheWaves (no region boundary data), chatbox-driven
interfaces, in-process registries, Phase 200
engine-owned persistence limits. None
live/phone-verified.
