# Phase 107 — Shantay Pass

Upstream: `plugins/areas/ShantayPass.plugin.js` (16 lines, no
members flag) + `plugins/areas/shantaypass/` —
Common.ShantayPass.js (128), Gate.ShantayPass.js (216),
Jail.ShantayPass.js (270), Shantay.ShantayPass.js (129).
One package `internal/content/shantaypass`, one plugin value.
Content 150 -> 151/577. Behaviour transcribed; no code or data
copied verbatim (dialogue text is the game's own lines, as in
prior phases).

## Census

- Common: persisted attributes `shantay-pass:met`,
  `shantay-pass:jailed`, `shantay-pass:escaped` (all false);
  Shantay NPC 4642, fine 5 coins. Tick-delayed actions that
  drop if the player unregistered; forced one-tile steps
  (setLocation + walking direction + region change); coin /
  banked-coin counts (bank search tab excluded);
  `quest:is-complete` / `quest:is-started` / `diary:is-complete`
  (desert) / `ironman:mode` queries; one-off NPC dialogue line;
  `npc-dialogue:start` variant playback for Shantay.
- Gate (loc 4031, x 3302-3305, y 3116): "Go-through" on
  "Shantay pass" only from the tile north/south of the gate
  row. Southbound needs a Shantay pass (1854) or elite Desert
  diary; without, gate guard (4648) refuses in dialogue.
  Desert warning interface 565 first (until toggled off):
  varbit 3860 counts showings to 6, then "Don't ask me this
  again" (child 20) sets 7 + toggled-off message; proceed
  (17) / stay out (18) children; mainmodal script 2524;
  don't-ask layer hidden before 6 showings. Crossing: a tick
  after arrival, step onto gate row (pass consumed + message
  on first step unless elite diary), next tick through,
  next tick unblock + face travel direction; movement blocked
  during. Desert-robes diary task when crossing south in
  shirt 1833 / robe 1835 / boots 1837. Northbound free, no
  warning. Guard "Pass" (NPC "Shantay Guard") walks the
  player tile-by-tile to the gate's north tile (x clamped to
  gate span) then crosses as above; refused at/below gate
  row or off plane 0. "Look-at" reads the billboard: three
  statement dialogues. Warning varbit restored on login.
  Pending crossing is a (non-persisted) attribute.
- Shantay (NPC 4642): transcript played by NpcDialogues;
  this unit answers its 15 prose conditions (met/unmet,
  Tourist Trap complete/started, escaped/not, 5 coins in
  inventory/bank, ultimate ironman, free-to-play world,
  inventory space; Leagues condition always false) and its
  actions: purchase message takes 5 coins, gives pass, item
  box (refused with message + end when pass cannot be held);
  hand-over message takes the 5-coin fine; unlock message
  releases the jail; jail action locks up; open_interface
  Bank opens the bank a tick later (handled + end);
  teleport "Port Sarim jail" sends there. Introduction line
  sets `met`; "[him/her]" replaced by appearance gender.
  "Buy-pass" NPC interaction plays the buy-pass-dialogue
  variant. Free-to-play worlds cannot buy (condition-driven).
- Jail: arrest sets `jailed`, closes interface, 3 ticks
  later moves player to cell (3296,3124) and plays
  "arrested" variant. Prison door 2692 at (3297,3124) click
  1: jailed from inside steps to door tile, locked variant
  dialogue; escaped players get the escaped variant;
  otherwise steps through while door swings (open leaf 1548
  at (3298,3124) rot 3, invisible wall 38848 on door tile,
  sound 71, closes after 2 ticks). Port Sarim: fade out
  (overlay 174 on (161<<16)|1, script 948), move to
  (3014,3180) after 2 ticks, fade in, overlay closed 2
  ticks later; `port-sarim-prisoner` persisted attribute.
  Its door 9565 at (3014,3182): Open = "fairly well locked";
  Pick-lock (click 5) only from inside the cell, attempts
  every 11 ticks (anim 2094, sound 2402), chance by
  Thieving level / lockpick 1523 / failures (ramp 4, Mod
  Ash endpoints), fail XP 0.5, success XP 4 (members only),
  success message, step through swinging door (9566 at
  (3014,3181), sounds 52+71). A new Pick-lock click
  supersedes the old attempt chain; moving off stops it.
  Cell areas (Shantay 3295-3297 x 3122-3126; Port Sarim
  3013-3014 x 3180-3181): leaving without paying (not
  logout, no longer inside) sets `escaped` and clears the
  prisoner flag.

## Seams (all existing)

Object/NPC interaction by name, object click by id,
interface-action click, player login, NPC dialogue
condition, `npc-dialogue:line` / `npc-dialogue:action` /
`npc-dialogue:start` custom events, quest/diary/ironman
queries, `diary:task` emit, persisted attributes, areas
with PostLeave hook, task manager, dialogue chain builder,
`game.BankOpen`, `game.MovePlayerTo`, per-player object
send/removal + interface/varbit/script sends via session
assertion. Members-world flag via `SetMembersWorld` wired
in cmd/server/pluginwiring.go (guilds precedent) — the
plugin itself has no members flag and loads on F2P worlds.
Tourist Trap quest references Shantay Pass only as a tile /
journal text; no seam conflict.

## Expected gaps

- 0.5 fail XP truncates in the integer XP store (Phase 106
  precedent) — no fail XP granted.
- Fade overlay postScripts mount-then-script (charter
  precedent, same packet order).
- Pick-lock ramp (4 failures to top chance) is upstream's
  own unpublished-rate choice, kept.
- Transcript itself is npc-dialogues data (already in Go);
  if a variant is absent the start emit is inert, as with
  banker dialogue.
