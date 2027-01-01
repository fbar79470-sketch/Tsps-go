# Seam index

How content plugs into the Go engine, and where to look
before porting an upstream entry. Tyler asked for this
index 2027-01-01 (Phase 186); it is curated, not
exhaustive — census commands below regenerate the raw
lists. Update it when a phase adds a seam other content
will reuse.

## Rules of thumb

- Go-native content registers a `plugins.Plugin` in its
  package `init()`; `cmd/server` imports the package and
  the hub loads it if the world (members/F2P) and plugin
  switches allow. Loaded lists are pinned in
  `cmd/server/pluginwiring_test.go`.
- Cross-content talk is hub events: `api.Emit(name,
  payload)` / `api.On(name, handler)`; askers pass a
  `map[string]any` or a typed request struct and read the
  answer back out. An event with an asker and no answerer
  (or the reverse) is a named gap — check both sides.
- Engine hooks live on `game.Hooks` / plugin `On*`
  callbacks (`OnCanAttack`, `OnCanEquip`, `OnNpcDeath`,
  `OnNpcRoute`, item/object/npc actions by name or id).
- Cache gamevals (varp/varbit/seq ids by name) resolve
  through installed cache definitions
  (`smallbatch.SetCacheDefinitions` pattern); no cache
  means the feature silently skips unless upstream throws.
- Diagnostics/refs/rename: `~/go/bin/gopls` v0.25.0
  (Tyler, 2027-01-01). Multi-file `gopls check` can OOM
  this VM; run it per file with `GOMEMLIMIT=2GiB`.

## Census commands

```sh
# every hub event name mentioned in content
grep -rhoE '"[a-z][a-z0-9-]*:[a-z][a-z0-9-]*"' \
  --include='*.go' internal | sort -u
# who asks / who answers one event
grep -rn '"phoenix-necklace:will-trigger"' --include='*.go' internal
# per-file named-gap headers (live gap record)
grep -rln 'Named gaps' --include='*.go' internal
# upstream entries not loaded: *.plugin.js names vs the
# members list in cmd/server/pluginwiring_test.go
# (method in docs/phases/PHASE185_PLAN.md)
```

## Seams added/used by Phases 185-186

| Seam | Side | Where |
|---|---|---|
| `prayer:bone-restore` | ask | smallbatch DragonboneNecklace |
| `mining:ore-yield` | ask | smallbatch BraceletOfClay |
| `game.Hooks.AmmoRecoveryPercent` | hook | smallbatch AvasAccumulator |
| `phoenix-necklace:eligible` | ask | duelarena answers |
| `phoenix-necklace:will-trigger` | ask | smallbatch RingOfLife asks (186); PhoenixNecklace answers |
| `goblin-form:ended` | emit | quests Land of the Goblins emits (186); GoblinMail listens |
| `skillcape:ammo-recovery` | ask | skillcapes answers |
| `skillcape:ring-of-life` | ask | skillcapes answers; RingOfLife asks |
| `banana-tree:picked` | emit | Karamja diary listens |
| `bounty-hunter:weapon-area` | ask | BountyHunterWeapons asks; construction/FFA answer |
| `quest:is-complete`, `quest:completed` | ask/emit | DesertTreasureScoreboards |
| `player:world-input` | emit | ClickTeleport listens (modifier flag 2 = ctrl) |
| `magic:charge-cast` | emit | ChargeFade listens |
| `spade:before-dig` | ask | Spade; dig content can refuse |
| `sand-pit:filled`, `dummies:hit` | emit | SandPits / AttackDummies |
| `npc-drops:table` | ask | ZombiePirates picks `zombie_pirate` table |
| `diary:is-complete` | ask | ZombiePirates, RingOfLife toggle |
| `combat-achievements:count`, `desert-treasure-ii:boss-defeated` | ask | AncientRings |
| `npc-dialogue:action`, `npc-dialogue:start` | emit/ask | Baraek, MartinThwait |
| `ring-of-life:can-escape`, `ring-of-life:activate` | ask | RingOfLife; upstreamdelta answers can-escape |
| `respawn-point:location` | ask | RingOfLife; upstreamdelta answers |
| `adminpanel:teleport-destinations` | ask | RingOfLife contributes |
| `game.Player.HitpointsAfterPendingDamage()` | engine | rock cake (186); current HP minus `HitQueue.AccumulatedDamage()` |
| `game.CheckTeleportPlayerReqs` | engine | player-side teleport gates only (186); RingOfLife can-escape path |
| `game.NPC.SkipDefaultRespawn()` getter | engine | TrainingSkeleton (186) |
| incoming-damage modifier (`RegisterIncomingDamageModifier`) | hook | RingOfLife save trigger |
| `game.WouldSkull` | engine | SkullPrevention |

## Seams added/used by Phase 187

| Seam | Side | Where |
|---|---|---|
| `onSpellOnNpc` hub family + `EmitSpellOnNpc` wiring | hook | plugins/spells.go; cmd/server/spellwiring.go; Monster Inspect claims scripted casts |
| `magic:resolve-spell` (`game.SpellResolveEvent`) | ask | Monster Inspect supplies its spell by name+widget |
| `magic:can-examine-npc` | ask | Lunar Monster Examine + Monster Inspect ask (187 emitter); PrifddinasRabbit answers |
| `magic:can-resurrect-thrall` | ask | Arceuus Resurrect asks (187 emitter); PrifddinasRabbit answers |
| `combat:magic-defence-roll` (`game.MagicDefenceRollPayload`) | ask | `SpecialRolls` magic-vs-magic (187 emitter); PrifddinasRabbit answers |
| `mining.GemRollRequest` / `mining.NpcRockMinedEvent` aliases | types | Motherlode gem pre-roll (187 fix); RuniteGolem listens |
| `magic:rune-saving` | ask | SpellRuneSaving answers |
| `elemental-spells:weakness` + `league:profile` | ask | DevilsElement answers/asks; inert until LeagueMode + Added is read |
| `items:never-kept-on-death` | ask | NeverKeptOnDeath answers |
| `player:online-seconds`, `player:lifetime-seconds` | ask | PlayerOnlineTimer answers (map payload) |
| `arceuus:is-spellbook-unlocked` | ask | Tyss answers; no Go asker yet |
| `caique:pecked`, `swamp-bubbles:gas-collected`, `tyss:spellbook-switched`, `runite-golem:mined`, `elven-teleport-crystal:teleported` | emit | Phase 187 entries |

## Known seam limits (named, not hidden)

- `OnCanAttack` has no message field: refusal lines are
  sent by the content only on method-carrying
  (chosen-attack) checks; secondary checks stay silent.
- No world-players broadcast seam for plugins:
  AttackDummies' defend animation goes to the hitter
  only (upstream: viewers within 15 tiles).
- Object forPlayer transform resolution is not exposed
  to smallbatch: SandPits' Chart-landmark exclusion reads
  base cache definition actions.

## Test-result caching workflow

`scripts/test-cache.sh` caches package test results keyed
by the git tree hash of the working copy plus the Go
version, so re-running an unchanged package during a
phase is instant and shows the recorded summary instead
of recompiling. It is a development convenience only:

```sh
scripts/test-cache.sh ./internal/content/smallbatch/
scripts/test-cache.sh --full   # bypass cache, full suite
```

- Cache lives in `.testcache/` (gitignored), one file
  per package+key, storing exit code and the `ok` line.
- Any working-tree change changes the key; stale results
  are never reused for changed code.
- Phase close still runs the full suite uncached and
  counts it from the log (`go test ./... -p 1 -count=1
  -v`), exactly as before. A cached result is never
  reported as the suite result.
