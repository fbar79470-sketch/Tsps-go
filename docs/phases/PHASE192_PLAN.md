# Phase 192 — Small playable batch 8 + gap fixes (2027-01-01)

HEAD 4ff0c53 (Phase 191, content 478/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining)

Method as Phase 191: upstream entry filenames vs the
members-world loaded list in cmd/server/pluginwiring_test.go
(478 loaded). 223 upstream entries have no Go plugin
registration by that name; ~16 are renames already counted
and a few more are live as engine/builtin code without a
registration — not re-claimed here. True size measured by
following local `require()`s from each entry. This phase
takes the smallest self-contained entries whose Go seams
already exist or whose missing seam is one of this phase's
gap fixes: spellbook altars (Altars — prayer half already
live in internal/content/prayer, spellbook half missing),
item open/recolour/style/key-ring/scroll-book storage
(OpenableItems, OrnamentKits, ItemStyles, SteelKeyRing,
MasterScrollBook), seasonal/event windows (EventScheduler,
SeasonalRares), transformation rings, dormant scenery NPCs,
Patchy/Tindel/EliteVoidKnight dialogue, and charge weapons
and items (RingOfShadows, AncientRingCrafting,
CircletOfWater, ElementalTomes, FerociousGloves,
VenatorBow, ToxicStaffOfTheDead, SanguinestiStaff,
WarpedSceptre, ZoryasTome, BoltPouch).

## Batch (24 entries)

Extends internal/content/smallbatch (batch192*.go).
Members flags as upstream: 16 members, 8 free (Altars,
OpenableItems, OrnamentKits, ItemStyles, SteelKeyRing,
EventScheduler, TransformationRings, SeasonalRares).
Plugin-list tests: members +24, F2P +8.
Content 478 -> 502/685 if all land.

## Gap fixes

1. `desert-heat:protect` has an asker (desert heat strike)
   and no answerer: CircletOfWater answers it, spending a
   charge per protected strike.
2. `player-death:cosmetic` has an asker (game death loot)
   and no answerer: OrnamentKits answers it for ornamented
   items.
3. `arceuus:is-spellbook-unlocked` has an answerer (Tyss)
   and no asker: Altars' Dark/Occult altar switch asks it
   before switching to Arceuus.

## Named gaps expected

Weapon swing profiles (animations/projectiles) have no Go
registry for the new charge weapons; interface-heavy
entries (Patchy sewing, SteelKeyRing check-keys,
MasterScrollBook, ItemStyles chooser) drive the native
interfaces through the existing interface seams where they
exist and otherwise use chatbox prompts, named per entry.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on smallbatch + affected packages, ONE full suite
via scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).
