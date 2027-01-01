# Phase 185 — Small playable batch (2027-01-01)

HEAD 57d93ee (Phase 184, content 330/685, quests 198/198).
Tyler approved processing; parent pushes/archives, no deploy.
Worktree ~/workspace/tsps-go-phase185, branch
phase185-smallbatch. Upstream reference is
~/workspace/tsps-main (a2f38f71, 685 `*.plugin.js` entries —
matches the denominator; ~/tsps-bfd81e3 is the old 577-entry
checkout, ~/workspace/tsps-upstream-client is a partial
371-entry client tree). Read-only; nothing copied verbatim.

## Census (remaining by area)

Method: upstream entry names vs the members-world loaded list
in cmd/server/pluginwiring_test.go (330 loaded). 322 loaded
names match an upstream entry; 8 loaded are Go splits/renames
(Arceuus, Lunar, Shortcuts, WildernessRemainder,
SaradominSword, HighwaymanToll, Splitbark, Hitpoints XP
Rate). 363 upstream entries are not loaded; a few of those
are registered but default-off (e.g. TutorialIsland) or
covered under another name, so ~355 are truly absent.

| Area | Loaded/Total | Missing |
|---|---|---|
| accounts | 0/1 | 1 |
| achievements | 4/5 | 1 (AdventurePaths) |
| agent | 1/1 | 0 |
| areas | 65/67 | 2 |
| bosses | 6/50 | 44 |
| bots | 1/2 | 1 |
| combat | 8/27 | 19 |
| commands | 1/9 | 8 |
| events | 0/1 | 1 |
| interface | 62/66 | 4 |
| items | 53/171 | 118 |
| minigames | 7/56 | 49 |
| modes | 3/8 | 5 |
| npcs | 33/83 | 50 |
| objects | 17/31 | 14 |
| persistence | 0/5 | 5 |
| quests | 2/4 | 2 (helper/command; quests themselves 198/198) |
| skills | 29/30 | 1 |
| tools | 1/3 | 2 |
| treasuretrails | 5/5 | 0 |
| world | 24/60 | 36 |

The bulk left is bosses (44), minigames/raids (49), items
(118) and npcs (50) — mostly medium/large units. Per the
migration plan order (engine seams first, then content piece
by piece) and biggest playable value per phase, this phase
takes small self-contained entries whose producers already
emit waiting events/seams in Go, so each lands live rather
than inert: prayer:bone-restore has no subscriber,
mining:ore-yield none, game.Hooks.AmmoRecoveryPercent is
never assigned, duelarena already answers
phoenix-necklace:eligible, skillcapes already answers
skillcape:ammo-recovery, Karamja diary already listens for
banana-tree:picked.

## Batch (10 entries, ~587 upstream lines)

New package internal/content/smallbatch, Go-native behind
the hook registry, following upstreamdelta/smalls patterns.
Item ids transcribed from upstream ItemIdentifiers; the
Ava's metallic-interference gameval list transcribed (40-line
JSON, resolved through cache definitions at runtime, with a
name-pattern fallback when no cache is installed).

| Entry | Up | Seam |
|---|---|---|
| DragonboneNecklace | 28 | prayer:bone-restore |
| RingOfVisibility | 43 | equipment:changed + bootstrap varbit |
| MythicalCape | 46 | onItemAction Teleport + adminpanel catalogue |
| BraceletOfClay | 60 | mining:ore-yield (export payload type) |
| GoblinMail | 37 | onCanEquip + bootstrap/equipment repair |
| RockCake | 77 | onItemAction Eat/Guzzle |
| AvasAccumulator | 78 | Hooks.AmmoRecoveryPercent + skillcape event |
| PhoenixNecklace | 93 | combat:damage-applied + eligible/will-trigger |
| BananaTree | 103 | onObjectInteraction Pick/Search + regrow task |
| RottenTomatoCrate | 22 | onObjectInteraction Buy -> shop 1267 |

Content 330 -> 340/685 if all ten land. Members flags as
upstream (GoblinMail/AvasAccumulator/BananaTree have none;
the rest members). Plugin-list tests: members +10, F2P +3.

Named gaps expected: goblin-form:ended has no Go emitter
(quest setGoblinForm does not emit it; bootstrap/equipment
repair still runs); phoenix-necklace:will-trigger has no
asker yet (ring of life does not ask); rock-cake pending-
damage read has no Go seam (current Hitpoints used);
banana-tree private-area identity via concrete object only.
None live/phone-verified (server down).

## Verify

build/vet/gofmt, CGO-free build, race on smallbatch +
mining (payload export) + cmd/server (plugin list), ONE full
suite `go test ./... -p 1 -count=1 -v` counted from log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).
