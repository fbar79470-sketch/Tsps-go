# Phase 200 — Engine/persistence/tool batch (15 entries, 670 -> 685/685) + gap fixes (2027-01-01)

HEAD a0d22a1 (Phase 199, content 670/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. Upstream reference
~/workspace/tsps-main (685 `*.plugin.js` entries), read-only;
nothing copied verbatim — ids/data transcribed, logic
reimplemented. gopls ~/go/bin/gopls per file.

## Census (remaining 15)

ArceuusQuestLock, Authoring.CacheEditor (registered name
CacheEditorAuthoring), Autosave, Catalog.CacheEditor
(CacheEditorCatalog), DefinitionArchives, EditModeApi,
ElementalSpells ("Elemental Spells"), IndexedDbPlayerPersistence,
ItemDefinitionLoader, JsonPlayerPersistence, NpcSpawns,
ProceduralRegionStream, Reanimation, SqlitePlayerPersistence,
StressTestBots. Members flags as upstream: only Reanimation is
members:true; the other 14 load on both world types (members
active 668 -> 683, F2P active 251 -> 265 if all land).

## Dispositions (honest claim vs implement)

Already live as engine/other-plugin code — split registration
out so the entry owns its hooks, no double registration:

- ArceuusQuestLock: the AKD lock hook moves from the Arceuus
  plugin to its own registration (internal/content/arceuus).
- Reanimation: the Prayer-XP kill reward + Zealot's-robes
  head-consumed answer move likewise (members:true).
- StressTestBots: stress spawning stays in playerbots but only
  runs when the StressTestBots plugin itself is registered;
  still env-gated (STRESS_TEST_BOT_COUNT, off by default).

Already live as engine — register the entry over the live
system, wire the missing seam, name what stays engine-owned:

- Autosave: saveCoordinator already runs the staggered
  autosave; the plugin answers autosave:status from the wired
  intervals. Backend/scheduling stay engine-owned.
- JsonPlayerPersistence / SqlitePlayerPersistence: persist
  stores already live; backend choice stays the server flag
  (not plugin load order). Plugins answer persistence:status.
  Sqlite additionally gains ListSnapshots/RestoreSnapshot in
  persist and answers save-history:list/-restore (gap fix:
  SaveHistory's seam was unanswered since Phase 198).
- IndexedDbPlayerPersistence: inert unless BROWSER_HOST=1
  (upstream); PBKDF2-HMAC-SHA256 password core implemented in
  persist; no IndexedDB sync bridge exists in the Go host
  (named gap).
- NpcSpawns: definition.Load already registers both sources;
  plugin answers npc-spawns:status. Disabling the plugin does
  not unload spawns (named gap, engine boot order).
- ItemDefinitionLoader: custom items already load at boot and
  the custom-items/-models/item-alchemy endpoints already
  serve; plugin adds the login customItems/customModels
  dataset send (missing) + status. Sampled-animation packets
  and custom-model pipeline absent (named gap).
- DefinitionArchives: cache registry already live; plugin
  wires definition-archives:install (transport limit, loc
  despawn guard, publish, broadcast) + login send (missing).

Missing cores implemented:

- Elemental Spells: family max-hit scaling, matching-amulet
  +2, fragment absorption (Break, persisted bits), elemental
  weakness on max hit and attack roll, emitting
  elemental-spells:element/-weakness so existing content
  (Devil's element, Shadowflame, Fang) modifies it. Engine
  gains the combat:magic-max-hit and
  combat:magic-attack-roll(-modify) emits (gap fix: Zorya's
  tome listened for both, nobody emitted) and
  OriginalMaxHit on the base-max-hit payload.
- CacheEditorCatalog: read-only cache-editor content
  endpoints (tools/kinds/custom-models/inspect/search/fields/
  assets/used-by) over the cache facade + login
  customDefinitions send. Overlay application already happens
  at boot (ApplyCustomOverlays).
- CacheEditorAuthoring: loopback-only writable service,
  only when CACHE_EDITOR_ENABLED=1 and not browser-host
  (upstream gates): origin allow-list, bounded JSON bodies,
  /definitions snapshot + validated overlay save (writes only
  to CACHE_EDITOR_OVERLAY_FILE when set). Asset upload/
  extract/Blender library not ported (named gap).
- EditModeApi: dev-only "world" content endpoint (world
  definition, map-save-base, object/npc spawn documents);
  production env disables it. Landscape/map-plan/template
  resources not ported (named gap).
- ProceduralRegionStream: owner commands
  procregion/procregionhere/cleargen/procregscan/
  procreglearn/dumphouse/dumpterrain/genterrain/buildhouse/
  genhouse/genstreet/checkhouse over a deterministic seeded
  town/house/street/terrain generator core (layout data +
  procedural-region:generated event). Streaming generated
  terrain/object packs to the client is the named gap (no Go
  pack encoder for generated placements).

## Verify

build/vet/gofmt, CGO-free build, gopls per touched file,
race on affected packages, ONE full suite via
scripts/test-cache.sh --full counted from the log.
Commit locally only; never GATEWAY_SURVEY.md /
PHASE139_PLAN.md / caches (main tree, untouched).
