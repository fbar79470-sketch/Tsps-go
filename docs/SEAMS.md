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
| `arceuus:is-spellbook-unlocked` | ask | Tyss answers; Altars asks since Phase 192 (gap fix) |
| `caique:pecked`, `swamp-bubbles:gas-collected`, `tyss:spellbook-switched`, `runite-golem:mined`, `elven-teleport-crystal:teleported` | emit | Phase 187 entries |

## Seams added/used by Phase 188

| Seam | Side | Where |
|---|---|---|
| `onNpcAggressionTolerance` hub family (`Api.OnNpcAggressionTolerance`, `Hub.EmitNpcAggressionTolerance`, `game.Hooks.OnNpcAggressionTolerance`) | hook | plugins/aggression.go; AggressionToggle answers; area override still wins |
| `CanAttackEvent.Message` + denial-message store (`Hub.EmitCanAttackDecision`, `game.Hooks.OnCanAttackDecision`, `game.TakePluginDenialMessage`) | hook | refusal line spoken once on the chosen attack; SkullPrevention/BountyHunterWeapons migrated |
| `Api.WorldPlayers()` (`Hub.SetWorldPlayersSource`) | engine | plugins/worldplayers.go; AttackDummies viewers, Retribution targets |
| `Api.MembersWorld()` | engine | Wyson mole trade, NoteExchange members merchants |
| `persistence:save` | ask | SaveEvents answers via `game.Hooks.RequestSave`; PvpStatistics asks |
| `player:dying` (`game.PlayerDyingEvent`) | emit | Retribution + PvpStatistics listen (KillerNPC since Phase 190) |
| `combat:melee-charge`, `combat:consume-charge` | ask | CrystalHalberd/Arclight ask; no Go answerer yet |
| `bottomless-milk:fillable`, `bottomless-milk:add-milk` | ask | DairyCow asks; no answerer until BottomlessMilkBucket |
| `retribution:trigger`, `collection-log:is-item`, `quest:is-started` | ask | Retribution/SaveEvents/DairyCow ask |
| `pvp:stats`, `pvp:count-stats`, `pvp:stats-changed` | ask/emit | PvpStatistics |
| `giantsoul-amulet:teleported`, `rejuvenation-pool:restored`, `pennant:crystal-acorn` | emit | Phase 188 entries |
| `magic:telekinetic-grab-cast`, `ground-items:reward` | listen | WineOfZamorak handlers await Go emitters |

## Seams added/used by Phase 189

| Seam | Side | Where |
|---|---|---|
| `ground-items:reward` (`listeners.GroundItemsRewardEvent`, noted -> note id) | emit | listeners/pickup.go; WineOfZamorak noted wine live (gap fix) |
| `Api.WorldNPCs()` (`Hub.SetWorldNPCsSource`) | engine | plugins/worldplayers.go; WineOfZamorak guards, Retribution NPC targets (gap fix) |
| `combat:magic-base-max-hit` (`game.MagicBaseMaxHitPayload`) | emit | game/combat_formulas.go GetMagicHitBounds; SlayersStaff answers (gap fix) |
| `RegisterCombatEffectiveLevelModifier`, `RegisterMagicDamageBonusModifier` | engine | game/combat_formulas.go; VoidEquipment set bonuses |
| `consumables.RegisterRequest.CanUseMessageFunc` | engine | dynamic refusal line; SurgePotion wait text |
| `magic:spell-cost` sack answer, `potions:register` drinks | ask | BlightedSpellSacks; GoadingPotion/SurgePotion |
| `combat:burn` / `-remaining` / `consume-burn` / `clear-burn` / `burn-immune` | answer/ask | Burns answers; EclipseAtlatl/Drygore ask |
| `bottomless-milk:holds` / `spend` / `fillable` / `add-milk` | answer | BottomlessMilkBucket; DairyCow/quests ask |
| `slayer:task-kill` XP, `toa:in-tombs`, `camulet:teleported`, `lady-of-the-waves:sailed`, `apothecary:strength-potion-made` | answer/ask/emit | Phase 189 entries |

## Seams added/used by Phase 190

| Seam | Side | Where |
|---|---|---|
| `onAnimationStall` hub family (`Api.OnAnimationStall`, `Hub.EmitAnimationStall`, `game.Hooks.OnAnimationStall`, `game.AnimationStallEvent`) | hook | plugins/animationstall.go; consulted in OnAnimationStarted (kind none/partial/full, ticks, holdsHits); AnimationStalls answers (empty table, as upstream) (gap fix) |
| `NpcDeathEvent.LastDamagerWeaponID` (damage-time worn weapon, death capture) | emit | game/combat.go + combat_death.go; Keris heal reads it (gap fix) |
| `PlayerDyingEvent.KillerNPC` (last NPC damager) | emit | game/combat_death.go; PvpStatistics eligibility carries it, counting unchanged (gap fix) |
| `combat-special:cost` (`Hooks.SpecialAttackCost` phase carrier check/drain, `CombatSpecial.CostPhase`) | ask | cmd/server/combatwiring.go emits; VsHelm answers, spent only on drain |
| `league:profile`, `league:pact-echo-hit`, `slayer:helmet` | ask/answer | NaturesRecurve/VsHelm/KingsBarrage/DrygoreBlowpipe; inert until LeagueMode |
| `equipment:effects` set texts 42/43, `eclipse-atlatl:full-set`, `serpentine-helm:protection` | answer | Frostweaver/EclipseAtlatl/SerpentineHelm; no Go askers for the queries yet |
| `combat:bolt-proc-chance`, `combat:extra-hit`, `combat:ranged-ice-*` | answer | KingsBarrage; EnchantedBolts asks since Phase 191, ice answered inline |
| `potions:stamina-effect` (`consumables.PotionsStaminaEffectRequest`), run-energy drain modifier, `equipment:changed` | answer | RingOfEndurance doubling/halving/passive |
| `bank:inventory-op` (`game.BankInventoryOpEvent`), `league:near-bank` | listen/ask | GiantEggSac bank Empty live; near-bank answered Phase 191 |
| `camdozaal:area-process/enter/leave`, `shilo-cart:arrived`, `sir-renitee:crest-changed/identified`, `blood-fury:created` | emit | Phase 190 entries |
| `settings:option-chosen`, `bestiary:encounters`, `ladders:climb` claim | listen/answer | PlayerHitSounds; CountDraynor |

## Seams added/used by Phase 191

| Seam | Side | Where |
|---|---|---|
| `combat:attack-started` / `combat:attack-finished` (`game.CombatAttackEvent`) | emit | game/combat_hooks.go + cmd/server/combatwiring.go; BladeOfSaeldor spends, crystal last-charge swap (gap fix) |
| `combat:reflected-damage` (`game.ReflectedDamageEvent`, `Hooks.OnReflectedDamage`) | emit | game/combat_hitqueue.go; PlayerHitSounds hears rebounds (gap fix) |
| `league:near-bank` answerer (map + typed struct payloads, distance/chests options) | answer | cmd/server/nearbankwiring.go; hunter pouches, GiantEggSac, ScalyBlueDragonhide, EtchedFangs, ChuggingBarrel askers now answered (gap fix) |
| `combat:damage-apply` (`Hooks.OnCombatDamageApply`) | emit | game/combat_death.go DecrementHealth; EscapeCrystal AFK/ring save |
| `game.PerfSummary(limitTicks)` | engine | game/serverperf.go; PluginPerfCommand `::serverperf` |
| `HerbloreMixEvent.ExtraDose` / `AlchemistExtraDose` | emit | herblore/events.go; AmuletOfChemistry extra dose |
| `combat:bolt-effect-chance` / `combat:bolt-proc-chance` | ask | EnchantedBolts asks; KingsBarrage answers the latter |
| `npc-rivalries:add`, `npc-drops:reward-state(-commit)`, `escape-crystal:*`, `imbued-heart:invigorated`, `combat:npc-teleports-player`, `magic:home-teleport-landed` | answer/ask/emit | Phase 191 entries |
| `smallbatch.SetRegionManager` | engine | cmd/server/pluginwiring.go; ChaosElemental teleport + ElderChaosDruid pull landing tiles |


## Seams added/used by Phase 192

| Seam | Side | Where |
|---|---|---|
| `arceuus:is-spellbook-unlocked` asker | ask | Altars Dark/Occult switch; Tyss answers (gap fix) |
| `desert-heat:protect` answerer | answer | CircletOfWater spends a worn charge; desert heat asks (gap fix) |
| `player-death:cosmetic` answerer | answer | OrnamentKits marks ornamented items cosmetic (gap fix) |
| `combat:magic-hit-bounds` (`game.MagicHitBoundsPayload`) | emit | game/combat_formulas.go GetMagicHitBounds; ElementalTomes answers matching elemental spells (gap fix) |
| `events:active/status/completed/record-completion/grant-reward`, `holiday-rewards:unlock` | answer/ask | EventScheduler + SeasonalRares |
| `teleport-scroll:read/configure`, `storage:death-containers` | emit/answer | MasterScrollBook + BoltPouch death emptying |
| `dormant-npcs:slept`, `bestiary:encounters` | emit/answer | DormantNpcs |
| `ornament-kits:applied`, `openable-items:rolled`, `steel-key-ring:contains/received`, `item-styles:choose/chosen` | emit/answer | Phase 192 item entries |
| `elemental-tomes:bank-charge-targets`, `item:fill-charges` | answer | ElementalTomes + charge weapons |
| combat method resolvers (Venator ricochet, powered staves) | engine | game.RegisterCombatMethodResolver; batch192_world.go |

## Seams added/used by Phase 193

| Seam | Side | Where |
|---|---|---|
| `holiday-rewards:unlock` answerer | answer | HolidayRewards; SeasonalRares asks (gap fix) |
| `elvarg:enter` / `elvarg:leave` answerer | answer | Elvarg spawns/aggroes/stands down; Dragon Slayer asks (gap fix) |
| `music:unlock-track` answerer | answer | Music records unlock + message; quests/sailing ask (gap fix) |
| `smallbatch.SetMultiCombatBounds` | engine | cmd/server/pluginwiring.go zone boundaries; MultiCombatApi `multi-combat` content endpoint |
| `GameUpdate:start/cancel/status`, `GameUpdate:shutdown-due` | answer/emit | GameUpdate; shutdown-due has no server consumer yet |
| `dragonfire:breath` | emit/answer | Elvarg breath emits, DragonfireShield absorbs a charge |
| `lever:teleport`, `ferries:travel` (ask), `archery-competition:score`, `piscarilius-crane:repaired`, `lithic-sceptre:stacks`, `music:air-guitar-unlocked` | answer/ask/emit | Phase 193 entries |

## Seams added/used by Phase 194

| Seam | Side | Where |
|---|---|---|
| `ferries:travel` answerer (map + typed payloads via reflection, transcribed route table) | answer | Ferries; quest crossings + Barnaby ask (gap fix) |
| `ironman:mode` answerer | answer | Ironman; construction/diaries/bankspace ask (gap fix) |
| `canoes:stored-axe` answerer | answer | Canoes; agentmcp unlocks ask (gap fix) |
| `ferries:arrived`, `entrana:boarded` | emit | Ferries landings |
| `ironman:mode-changed`, `display-names:changed`, `makeover:applied`, `fight-pits:champion/-entered`, `intelligence-gathering:delivered`, `crystal-singing:sung`, `loc-teleports:arrived`, `hardcore-world:reset/-transfer` | emit | Phase 194 entries |
| `makeover-mage:open`, `makeover-mage:unlock-halloween-skins`, `account:skip-onboarding`, `makeover:open`, `loc-teleports:ask`, `item:fill-charges` (scythe) | answer | Phase 194 entries |

## Seams added/used by Phase 195

| Seam | Side | Where |
|---|---|---|
| `balloon-transport:can-pay` answerer (stored logs count, never a mix) | answer | BalloonTransport; Enlightened Journey asks (gap fix) |
| `balloon-transport:quest-flight` answerer | answer | BalloonTransport flies Taverley<->Entrana, spends fuel (gap fix) |
| `balloon-transport:flight-landed`, `balloon-transport:passenger-arrival` | emit | BalloonTransport landings; quest + Ardougne/Varrock diaries listen |
| `fight-caves:entered` | emit | TzhaarFightCaves entry; Karamja diary listens (gap fix) |
| `salve:applies`, `stats:hitpoints-regen`, `magic:hit-effects-applied`, `adventure-paths:state`, `trouble-brewing:completed`, `tormented-demons:killed` | answer/emit | Phase 195 entries |
| `RegisterSpellRuneSource` (rune pouch) | engine | RunePouch supplies spell runes from stored slots |

## Known seam limits (named, not hidden)

- Object forPlayer transform resolution is not exposed
  to smallbatch: SandPits' Chart-landmark exclusion reads
  base cache definition actions.
- No NPC headbar state and no exact-move visual seam:
  HeadbarColourCommands' fill shows nothing,
  ExactMoveCommand glide/snap both plain-move
  (`::ifcolour` is live).
- Keris sun-partisan accuracy/heal ask `toa:in-tombs`
  (no Go answerer until Tombs of Amascut); the kill heal
  reads `NpcDeathEvent.LastDamagerWeaponID` since
  Phase 190;
  BlightedSpellSacks' PvP-world tag term is unanswered;
  GoadingPotion goads from LocalNPCs with no
  projectile-ray check; LadyOfTheWaves' league
  destinationAllowed check is unanswered; Apothecary
  interface ids resolve through the cache (cache-less
  open refuses); BankDepositBooth examine sends the
  item name only.
- SaveEvents has no GE-value term (no definition
  surface); PvpStatistics counts an NPC killer as an
  other death (upstream behaviour; `KillerNPC` is carried
  on `PlayerDyingEvent` since Phase 190).
- League-gated Phase 190 entries (NaturesRecurve,
  VsHelm, KingsBarrage, DrygoreBlowpipe) are inert until
  LeagueMode answers `league:profile`; GiantEggSac
  cut-open and PlayerHitSounds reflected damage were
  closed in Phase 191 (near-bank answerer,
  reflected-damage emitter); NPC combat-XP
  multipliers and CountDraynor's garlic stat override /
  PrivateArea canAttack gate have no Go seam.

- Phase 191 named gaps: FangOfTheHound inert until
  LeagueMode answers `league:profile`, swing profile has
  no Go registry; NpcRivalries hunts wherever watched
  (no map-square gating); ForgottenFourRewards has no
  npcdrops asker (ordered reward tables still fail
  closed in the Go roller); EscapeCrystal
  settings/claimed/escape depend on Theatre of
  Blood/activities answering; AncientSceptre ice
  accuracy is a roll scale, not additive percent
  points; ShadowflameQuadrant melee registration is a
  process-global single lookup; PluginPerfCommand live
  stream is timer-goroutine based; ElderChaosDruid pull
  runs on player-process ticks, not a pre-combat task;
  EnchantedBolts gate is the equipped bolt name (no
  weapon boltEffects profile registry).

- Phase 192 named gaps: DormantNpcs ticks from
  player-process hooks (timing scales with watched
  players), awake HP/aggression-tolerance/return-home
  omitted; ItemStyles cache-less refuses, worn-item and
  multi-group styles plus availability rules omitted;
  Patchy pick uses interface slot approximation;
  OrnamentKits Barrows degraded/Echo stages and
  worn-slot revert omitted; OpenableItems stack ceilings
  omitted; ElementalTomes accuracy/stat-drain boosts have
  no seam; BoltPouch drag between slots approximated by
  interface clicks, ground pickup reads an attribute
  mirror of take_ammo_toggle; Venator bounce max uses the
  plain ranged max (per-target modifiers approximated)
  and fixed-damage bounce hits; powered-staff cast
  graphics are animation/projectile best-effort;
  SeasonalRares main-profile-only gate omitted;
  Tindel/EliteVoid dialogue outcome steps simplified to
  chat/immediate upgrade. None live/phone-verified.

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

- Phase 193 named gaps: GameUpdate has no system-update
  packet or plugin shutdown seam (chat countdown +
  GameUpdate:shutdown-due emit); BarnabyFerry sails
  directly until Ferries answers ferries:travel;
  Tonalztics/Obligator multi-hit approximated; Tumeken
  accuracy tripling, Lithic Explosive Shatter special,
  Elvarg private-area gate, GiantMole hidden burrow
  phase, Music playlists/jukebox have no Go seam yet.
  None live/phone-verified.

- Phase 194 named gaps: MakeOverMage/Makeover designer
  interfaces are chatbox-driven (no interface-flag seam);
  DisplayName registry is in-process, not persisted;
  PlayerCommands ::changepassword/::thread refuse (no
  account/HTTP seam); Bonds pouch is chatbox-driven;
  HardcoreWorld inert unless config enables it; Ironman
  group/trading/loot restrictions beyond mode+trade gate
  omitted; GolemCrafting upstream register is empty;
  encounter cores only (gorilla boulders, KQ cocoons,
  Fight Pits monster schedule/HUD, gnome catalogue,
  gang pins, LocTeleports captured warps, key-chest full
  loot tables, Dizana ammo resolver, scythe secondary
  hits, crystal ranged-accuracy modifier). None
  live/phone-verified.

- Phase 195 named gaps: boss/minigame encounter cores only
  (private instances, HUDs/scoreboards, echo variants,
  exact attack rotations/hazard scripts, Fight Cave healer
  second wave, Sarachnis spawn thresholds tracked by helper
  only, Party Room balloon ground items, Adventure Paths
  journal/voucher catalogue, Elnock storage interface,
  Trouble Brewing game loop, balloon flight-controls
  minigame, RunePouch bank/loadout views, EquipmentEffects
  accuracy-roll effects and prayer-drain shields). None
  live/phone-verified.

- Phase 196 named gaps: boss/minigame encounter cores only
  (private instances, HUDs/scoreboards, echo/awakened
  variants, exact attack rotations/hazard scripts, Zulrah
  rotations, Sire lungs/tentacle phases, Inferno wave
  scripts/Zuk supports, grave/preset/Pizazz interfaces
  chatbox-driven, Sorceress elemental patrols, trawler
  sea simulation, GnomeBall wingers/ball physics);
  StrangePlant/DrJekyll register random-event definitions
  and interactions, but the RandomEvents scheduler is not
  ported yet, so they do not spawn on their own. Closed:
  gravestones:state/-pay-fee/-coffer-adjust/-office-take/
  -makes-grave/-fee, amoxliatl:quest-fight/-won/-defeated,
  tai-bwo-wannai-cleanup:favour/-add-favour/-spend-favour/
  -favour-gained. None live/phone-verified.

- Phase 197 named gaps: boss/minigame encounter cores only
  (private instances, HUDs/scoreboards, echo/awakened
  variants beyond the orb gate, exact attack
  rotations/hazard scripts, group matchmaking, Gauntlet
  maze generation, Tempoross sea simulation); quetzal
  flight is a teleport core, diary/mixology/chugging/pet
  interfaces chatbox-driven, library layout rotates daily,
  pet catalogue is the core table (metamorphosis by
  family, dialogue transcripts omitted). Closed:
  pets:definitions/-current/-award/-skilling-roll/-owns/
  -summon/-release, storage:room/-gather/-amount/-take/
  -contents, arceuus-library:shelf-claim/-book-handed-in,
  barbarian-assault:wave-complete/-granite-body-bought.
  None live/phone-verified.

- Phase 198 named gaps: encounter/minigame cores only
  (private instances, HUDs/scoreboards, exact attack
  rotations/hazard scripts, group scaling); seasonal
  scenes/dialogue transcripts and cutscenes not reproduced
  (progress/reward cores off the EventScheduler window);
  SaveHistory asks a save-history:* seam no Go persistence
  plugin answers yet, so ::snapshots/::rollback refuse as
  upstream without the SQLite backend; book reading emits
  book:open (no exported book-viewer seam) with a chatbox
  summary; minecart rides are teleport cores; Miscellania
  interface chatbox-driven, bonus tables core rolls;
  loot-key contents attribute-tracked, not item-meta;
  blast-furnace machinery jobs and foundry temperature
  tools simplified to the smelt/sword cores. Closed:
  miscellania:open/-collect/-check, looting-bag:owned/
  -store, xerics-talisman:honour-unlocked/-unlock-honour/
  -teleported, rogue-trader:cheap-flights,
  treasure-trails:mimic-casket, nightmare-zone:imbued,
  nex:frozen-key-assembled/-frozen-door-unsealed/
  -prison-door. None live/phone-verified.

- Phase 199 named gaps: raid/minigame/boss encounter cores
  only (private instances, HUDs/scoreboards, exact attack
  rotations/hazard scripts, group matchmaking, bots);
  LeagueMode profile/task/relic/region core, not the full
  task catalogue; Clans/ClanWars chat-channel cores (no
  clan-tab packet seam); CrossFloor/VoiceChat/
  FreeMovement policy/signalling/step cores (no
  visibility/audio/client-input seam; first two
  default-off upstream and here); SpecialAttacks catalogue
  over the engine special-attack system;
  OfflineQuestHelper in-process plugin messages (no bridge
  seam); Characters registry in-process. Closed:
  random-events:list/-start/-definitions, tob:has-completion/
  -bmr-start/-completed, lumbridge-guide:amulet-status,
  barbarian-training:smithing, barbarian_herblore[:started],
  forestry:event-spawned/-completed (ForestryMembers
  listens). Remaining 15 upstream entries are
  engine/persistence/tool. None live/phone-verified.

- Phase 200 named gaps: persistence backend choice,
  autosave scheduling and NPC spawn loading stay
  engine-owned (the Autosave/Json/Sqlite/IndexedDb/NpcSpawns
  entries answer status; disabling them does not switch or
  stop the engine system); IndexedDB sync bridge absent
  (PBKDF2 core in persist, inert outside BROWSER_HOST);
  online pending snapshot restores refused; custom-model
  pipeline/sampled-animation packets absent; cache-editor
  asset upload/extract/library + used-by index not ported,
  overlay save env-gated; EditModeApi landscape/map-plan/
  template resources not ported; ProceduralRegionStream
  plan generation only, no client pack streaming. Closed:
  save-history:list/-restore, combat:magic-max-hit,
  combat:magic-attack-roll(-modify), OriginalMaxHit,
  elemental-spells:element/-weakness (weakness calc),
  customItems/definitionArchives/customDefinitions login
  sends, definition-archives:install, Mobile.registered
  race. Content 685/685. None live/phone-verified.

## Seams closed by Phase 201 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `league:profile` answerer (league number 1-6, default 6 on the league profile, nil otherwise; points/regions/relics alongside) | answer | LeagueMode (batch199_world.go + batch201.go); DevilsElement, NaturesRecurve, VsHelm, KingsBarrage, DrygoreBlowpipe, FangOfTheHound askers now live on league characters |
| `world:map-flags` league bit (1073741824) | answer | LeagueMode; Wilderness map-flags varp asks |
| `toa:in-tombs` answerer (both `inside` and `inTombs` keys, raid-core inside flag) | answer | TombsOfAmascut (batch199_raids.go); Keris + Tumeken's shadow ask |
| `colosseum:has-rank` answerer (Glory rank table in batch201.go; best or current-run Glory) | answer | Colosseum (batch198_world.go); jewellery box/jewellery/respawn ask. Title table corrected to the same ranks (Rookie..Grand Champion) |
| `account:chat-icon` answerer (mode icons 2/3/10/41/42/43) + `account:refresh-chat-icons` emit on mode change | answer/emit | Ironman (batch194.go); StaffCrowns asks/listens |
| `ironman:set-mode` answerer (`handled`) | answer | Ironman; league login (batch8a) asks |
| hub `EmitCanBank`/`EmitCanBankItem` from servant banking | ask | construction servants.go; replaces dead `bank:can-bank`/`bank:can-bank-item` custom events that bypassed BankPin |
| `escape-crystal:settings`/`-claimed` answerers (persisted settings, `::escapecrystal`; claimed inside ToB/CoX/ToA/Fractured Archive cores) | answer | EscapeCrystal (batch191.go + batch201.go); `escape-crystal:anywhere` still unanswered |
| GameUpdate shutdown consumer (`smallbatch.SetGameUpdateShutdownHook`) | engine | cmd/server/main.go graceful shutdown on countdown zero, beside `GameUpdate:shutdown-due` emit |

## Seams closed by Phase 202 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| encounter instance + boss HUD (`enterInstance202`/`exitInstance202`/`hud202`, batch202.go): per-player PrivateArea over the entry map square, counts-as-main-world until templated raid scenes exist; `boss-hud:show/update/hide` across room progression; walk-out/leave/complete tear down instance + HUD | engine/emit | encounter199 cores (CoX, Fractured Archive, ToB, ToA, Maggot King); interfaces/bosshud.go answers boss-hud:* |
| `escape-crystal:anywhere` answerer (allowed where a raid core claims the crystal) | answer | EscapeCrystal (batch201.go + batch202.go) |
| `league:complete-task` listener (deduped persisted `league:tasks-completed`, re-emits `league:task-complete`; no invented points) | listen | LeagueMode (batch199_world.go + batch202.go); slayer-helm assembly + mummy-ablaze emit |
| `skillcape:has-perk` map-payload answer (`{player, skill, inventory, result}` beside the typed request) | answer | SkillCapes answerPerk (common.go); carried-light FIREMAKING check asks |

## Seams closed by Phase 203 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| encounter instance + boss HUD extended to solo boss cores (TzHaar-Ket-Rak, Whisperer, Phantom Muspah, Yama, Nightmare, Nex): entry enter, death/leave exit, Ket-Rak HUD counts Jads remaining; HUD-only registration when a real private area already holds the player so exit can hide the HUD | engine/emit | batch195_bosses.go, batch197_bosses.go, batch198_items.go, batch202.go seam; shared/PvP minigames deliberately not per-player instanced |
| `game.SetGlobalWorldTags` / `game.HasGlobalWorldTag` (atomic; boot-installed from unbounded world zones) | engine | internal/game/world_tags.go; cmd/server installGlobalWorldTags; BlightedSpellSacks PvP-world term and teleport Wilderness-gate bot exemption now read it |
| `combat-achievements:reset-best` answerer (Brutus: clears stored best, handled=true) | answer | quests/ides.go resetBrutusBest; CA interface reset button emits |

## Seams closed by Phase 204 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `grouping:create`/`-rename`/`-kick`/`-unkick`/`-promote`/`-cancel-step-down`/`-of-account` answerers; group record/snapshot/groups.json grow name, stepDown successor, member kicked flag (omitempty, back-compatible); kick marks, promote names the step-down successor (honoured on leader leave) | answer | interfaces/grouping.go + groupingpanel.go; GroupIronman (batch8_a) node/settings/sidepanel emit, account:banned asks of-account |
| `grouping:can-join` ask at invite and join stages (allowed/reason; refusal surfaced, second invite confirms a warning) | ask | interfaces/grouping.go groupCanJoin; GroupIronman restrictions answer |
| `sorceress-s-garden:osman-help-status`/`-helped` (persisted flag; map unlocked/asked and struct Asked shapes) | answer/listen | Sorceress's Garden (batch196.go); minigame-teleport gate, Prince Ali, Contact ask/emit |
| `skillcapes:buy`/`-hood` by skill key (99 gate, 99,000 coins, room; hood for cape owners) | answer | skillcapes/sellers.go buyEvent/hoodEvent; Mudfoot's Big Adventure dialogue emits |
| `construction:in-menagerie` (own house, not building mode, menagerie room at player tile) | answer | construction/menagerie.go inMenagerie; Fremennik diary pet-rock task asks |

## Seams closed by Phase 205 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `Api.SendMultiChatboxPrompt` accepts `func()` and `func(*Player, int, string)` callbacks beside `PromptCallback`, and paginates >5 options behind "More options..." (index/label preserved) | engine | internal/plugins/dialogue.go; ~100 content call sites (prompt194's 65 plus direct sites) passed func() and were silently rejected whole; 7-option prompts (Ironman tutor) likewise |
| `grouping:leave`/`-stay`/`-disband` answerers; member leaving flag on record/snapshot/groups.json (omitempty); leave asks `grouping:leaving-period` — formed group marks leaving (stay cancels), otherwise immediate leave | answer/ask | interfaces/grouping.go + groupingpanel.go; GroupIronman node/settings/sidepanel emit, its leaving-period answer now asked |
| `ironman:open-setup` answerer (mode-choice prompt, Handled, OnClosed exactly once) and typed `ironman:mode` (Mode + Label beside the map shape) | answer | Ironman (batch194.go + batch205.go); Tutorial Island dialogue/skip offer emit/ask |
| `pets:wily-cat-status`/`-train-wily-cat`/`-naming-candidate` (held overgrown 1567-1572/7581 convert to wily 6555-6560/7585; persisted trained flag) | answer | Pets (batch197.go + batch205.go); Ratcatchers emits |
| `giants-foundry:start-commission`/`-discard-preform` listeners; foundry tool use emits `giants-foundry:step` hammered/ground/finished; `giants-foundry:access`/`-mould-access` answered in the map shape too | listen/emit/answer | GiantsFoundry (batch198_items.go + batch205.go), quests/sleepinggiants.go |

## Seams closed by Phase 206 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `skillcape:has-perk` local-struct askers (Herblore, Consumables/Prayer) alias `game.SkillcapePerkRequest` | ask | herblore/events.go, consumables/events.go; SkillCapes answerPerk already answered the shared type + map shape |
| `hunter:rumours-completed` typed shape ({Player, Completed} by reflection, beside the map shape) | answer | hunter/rumours.go rumourCompletedCount; Cooking asks typed, read 0 forever |
| `farming:use-water` map shape ({player, check, used}, beside the typed request) | answer | farming/services.go onUseWater; Construction garden plants ask map, planting always refused |
| `slayer:check` map shape ({player, handled}, beside the typed event) | answer | slayer/checks.go checkEvent; slayer ring/helm Check did nothing |
| `construction:random-house` answerer (random location/style grant when houseless, existing house left alone, handled either way) | answer | construction/house.go randomHouse; rotten potato Setup POH |
| `party-room:fill-chest` answerer (offers up to capacity, Result OK/full, non-chest falls through) | answer | smallbatch/batch195.go PartyRoom; rotten potato party hats |
| `item-retrieval:items` answerer (grave + office rows {itemId, amount}) | answer | smallbatch/batch196.go Gravestones; Hunter rumours + Treasure Trails capacity read empty |
| `port-tasks:assign`/`-release` answerers (first free slot / clear slot; accepted written back) and `sailing:grant-boat` (GiveBoat at named dock, accepted/slot) | answer | sailing/phase206.go; Pandemonium Jim cargo task + raft grant |

## Seams closed by Phase 207 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `sailing:shipyard-visit` answerer (beginVisit for the boat docked at the named dock, questVisit honoured, accepted/slot) | answer | sailing/phase207.go; Pandemonium shipyard action fell back to a tile teleport |
| `sailing:pandemonium-tutorial-ship` answerer (owner-only tutorial static ship spawn/reuse + board + supplied panel, accepted/boat) and `sailing:leave-supplied-panel` map shape | answer | sailing/phase207.go, panel.go; tutorial voyage played at the dock, panel lease never ended |
| `sailing:red-reef-ships` answerer (owner-only Zenith/pirate static ships spawn/reuse, accepted) and `sailing:leave-static-ship` | answer | sailing/phase207.go; Red Reef ships never spawned |
| `quest-song-of-the-elves:claim-arianwyn` fallthrough claim (SOTE in progress) | answer | quests/songoftheelves.go + mourningsendpartii.go contract; ME2 after-page blocked SOTE chapter dialogue |
| Clans guest state (`clans:guest` persisted, `::clans guest <name>/leave`, `clans:guest` ask, `clans:release-guest` clears guest only) | answer | smallbatch/batch207.go; Duel Arena release fired unheard, no guesting existed |
| `duelarena:can-stake` and `grand-exchange:can-open` Ironman vetoes (any ironman mode) | answer | smallbatch/batch207.go registerIronman207; ironmen could stake duels and open the GE |
| `construction:costume-retrieve` answerer (inspect counts family across costume hotspots; retrieve removes one stored item and gives the output, taken) | answer | construction/phase207.go; Diango duplicated costume-stored holiday items |

## Seams closed by Phase 208 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Quest scene model swap applied (`Player.SetNpcTransformationID`, landed phase 81): Demon Slayer vision (Wally) and Corsair Colin/Gnocci scenes transform on entry, clear on end | engine | quests/demonslayer.go, quests/corsair.go; model id was carried and dropped |
| Transformed-player worn-inventory send on equipment refresh (`SendWornInventory`, Equipment.ts:72-74) | engine | game/container.go RefreshItems; adapter already handled ContainerWornInventory |
| Mortimer clue modifier pushes `TertiaryChanceRule{Pattern: /^clue scroll/, Multiplier: boost}` | answer | slayer/tasks.go clueChance; Multiplier carrier landed with imbued ring of wealth |
| `equipment:changed` typed shape for Ides of Milk (cowbell charges) and HolidayRewards (worn scan marks holiday pieces used); map shape kept | listen | quests/ides.go, smallbatch/batch193.go; producer emits *game.EquipmentChangedEvent |
| `equipment:effects` typed shape for carpenter outfit (line appended to Lines); map shape kept | answer | construction/carpenteroutfit.go; EquipmentStats emits *game.EquipmentEffectsRequest |

## Seams closed by Phase 209 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `diary:*` answerers set `Answered` beside Complete/Started/Done/Claimed (map + typed) | answer | achievementdiaries/answerers.go; Herblore + Ectofuntus diary bonuses required it and read false forever |
| `ferries:departed` {player, route, from} at departure | emit | smallbatch/batch194_world.go ferryTravel194; Karamja diary listened, only arrival was emitted |
| `stealing-artefacts:handed-in`, `gnome-restaurant:delivered` | emit | smallbatch/batch194_world.go hand-in / delivery completion; Kourend + Western diary tasks |
| `kharedst:teleported` (memoirs menu emit name; payload gains `city` beside `destination`) | emit | smallbatch/batch198_items.go; Kourend memoirs-cities task |
| `garden-of-tranquillity:white-tree-fruit` on fruit pick | emit | quests/gardenoftranquillity.go; Varrock diary task |
| `diary:tokkul` asked before Fight Cave / Inferno / TzHaar-Ket-Rak rewards (`diaryTokkul209`) | ask | smallbatch/batch195.go, batch195_bosses.go, batch196_world.go; elite Karamja doubling never applied |
| `collection-log:kill-count` answerer (category tally via categoryCounts) | answer | collectionlog/collectionlog.go onKillCount; Group Ironman restrictions asked |

## Seams closed by Phase 210 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `equipment:changed` change detail (Equipped/ItemID/Slot diffed per refresh; first refresh baseline, no detail) | emit | game/player.go recordEquipmentChange + LastEquipmentChange; cmd/server/appearancewiring.go emits it; Varrock spottier-cape diary task and Ardougne salve detail now reachable |
| `equipment:changed` typed shape for Shadow of the Storm (darklight-removal scene); map kept | listen | quests/shadowofthestorm.go equipmentChanged |
| `interface:closed` typed shape (value/pointer game.InterfaceClosedEvent) for Patchy, Book of scrolls, transform-ring unmorph; map kept | listen | smallbatch/batch210.go interfaceClosed210; batch192.go, batch192_items.go |
| `player:bootstrap-complete` *game.Player shape for Fallen from Grace flag varps; map kept | listen | quests/fallenfromgrace.go |
| `agent:advance-time` typed shape (Player/Ms/HandledBy by reflection) for BankPin timers; map kept | listen | interfaces/phase210.go advanceTime210; bankpin.go |

## Seams closed by Phase 211 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `storage:contents` typed answer (Contents []game.Item + Handled) for StorageItems containers (tackle box etc., matched by payload Item name; map amount kept) and the looting bag (gated on the payload Item being the bag) | answer | smallbatch/batch211.go storageContents211/lootingContents211; batch197.go, batch198_items.go listeners; Entrana ferry refused every bag/box before |
| `setPayloadField197` type guard (assignable/convertible check before reflect Set) | engine | smallbatch/batch197.go; answerer/asker field-type mismatch skips instead of panicking |
| `charter-ships:arrived` from/to as slug strings (was *destination with unexported slug) | emit | charterships/charterships.go; Karamja shipyard charter diary task now reachable |

## Seams closed by Phase 212 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `combat-achievements:kill` from `killCount195` for byEvent labels only (Zulrah, Scurrius, Skotizo, Vardorvis, Nex, Amoxliatl, Abyssal Sire, Araxxor, Doom of Mokhaiotl, Royal Titans, Wintertodt, Moons of Peril, CoX/ToB/ToA; count synced except Vardorvis (Awakened); non-byEvent labels silent, CA NPC-death counter owns them) | emit | smallbatch/batch212.go caKill212, batch195.go; Western Zulrah diary task rides the same event |
| `combat-achievements:kill` for Callisto/Venenatis/Vet'ion by death NPC name (shared Wilderness label cannot name them; Artio/Spindel/Calvar'ion variants unmapped) | emit | smallbatch/batch212.go wildernessCA212, batch197_bosses.go bossDeath197 |
| `fishing-trawler:catch-awarded` whole-award shape `{player, fish: [{itemId, amount}]}` once per net payout, empty award included (was per-manta `{item: "raw_mantaray"}`) | emit | smallbatch/batch196.go net payout, batch212.go trawlerAward212; Ardougne manta stage now records/clears |
| `arceuus-library:book-handed-in` customer-name shape accepted beside npcId (producer sends the name; its customer-id is a 1/2/3 index, not 7047-7049) | listen | achievementdiaries/kourend.go kourendBookHandedIn; Kourend hand-in task now completes |

## Seams closed by Phase 213 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `combat-achievements:kill` from completion cores (Tempoross subdue, Crystalline/Corrupted Hunllef, Fortis Colosseum Sol kill, TzKal-Zuk, TzTok-Jad, TzHaar-Ket-Rak finite challenge; count synced from the persisted tally, new `tzhaar:fight-cave-completions` / `tzhaar-ket-rak:completions` counters; Ket-Rak infinite kills silent) | emit | smallbatch/batch213.go caCompletion213; batch195.go, batch195_bosses.go, batch196_world.go, batch197_world.go, batch198_world.go |
| `combat-achievements:kill` for Wilderness single variants (Artio→Callisto, Spindel→Venenatis, Calvar'ion→Vet'ion, per the CA collection-log pairing) | emit | smallbatch/batch212.go wildernessCA212 |
| `combat-achievements:kill-count` answerer for smallbatch byEvent monsters with per-monster tallies (Phase 212 + 213 sets; shared Wilderness counter excluded, never lowers another answerer) | answer | smallbatch/batch213.go answerCAKillCount213, registered from TzhaarFightCaves; CA restoreKills asks |

## Seams closed by Phase 214 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `miscellania:get-approval` value key read (0-127 beside approval) and `miscellania:approval-changed` value/max beside approval percent | ask/emit | smallbatch/batch214.go miscApprovalFrom214/miscApprovalChanged214, batch198.go; Throne answers value, Fremennik diary reads value/max |
| `shades-of-mortton:pyre-logs` + `shades-of-mortton:cremated` {player, wood, remains, level} on pyre burn; held pyre logs consumed (any wood, not just plain "pyre logs") | emit | smallbatch/batch195.go, batch214.go pyreLogs214/takePyreLogs214; quest stages, Morytania diary and Treasure Trails listen |
| Reward-shop items actually given: BA granite body 10564, MTA master wand 6914 / infinity top 6916; MTA Bones to Peaches Magic check before points move | engine | smallbatch/batch197_world.go, batch196_world.go, batch214.go mtaRewardItem214 |

## Seams closed by Phase 215 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `sailing:port-task-completed` {player, task:{id, name, type}} on courier completion and bounty hand-in | emit | sailing/phase215.go portTaskCompleted215, porttask_ledger.go, porttask_bounty.go; Prying Times delivery task 600 listened, only its re-check covered the stage |
| `moons-of-peril:can-enter` asked before moon-kill credit and lunar chest (default allowed unanswered) and `moons-of-peril:killed` {player, moon slug} on a credited kill | ask/emit | smallbatch/batch215.go moonsCanEnter215/moonsKilled215, batch199_raids.go; Perilous Moons answers/counts, camps-open still unasked (no camps core) |
| `giants-foundry:mould-access` asked at start-sword (default allowed unanswered) and `giants-foundry:tool-check` {player, rightTool, rightTemperature, requiredTool, tool, temperature, minimum, stop} on wrong-tool work; tool order hammer→grind→polish enforced, hand-in requires finished | ask/emit | smallbatch/batch215.go foundryMouldAccess215/foundryToolCheck215, batch198_items.go, batch205.go; Sleeping Giants answers both, process/-leave still unlistened |

## Seams closed by Phase 216 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `fishing:barehand-unlocked` answerer (typed + map; Otto's fishing lesson attribute) and bow-firemaking lesson gate | answer/engine | smallbatch/batch216.go barehandAnswer216 (BarbarianTraining); firemaking/handlers.go; barehand harpoon fishing was locked forever, bow lighting needed no lesson |
| Random-event NPC completion (Genie, Sergeant Damien, Mime, Rick Turpentine, Mysterious Old Man, Evil Bob: Talk-to completes the matching active event via the shared reward core, Dismiss clears unpaid; Maze/Pillory still message-only) | engine | smallbatch/batch216.go registerRandom216/completeRandom216 (RandomEvents); spawned events could only expire |
| `giants-foundry:process`/`-leave` listeners (preform cools 1 per 10 workshop ticks, leave resets the counter) + lava pool/waterfall temperature (+30/-30 post-quest, clamped 0-100) + wrong-temperature `giants-foundry:tool-check` on the right tool | listen/engine | smallbatch/batch216.go registerFoundry216 (GiantsFoundry), batch198_items.go; temperature was fixed at 50, band/tool-check always passed |

## Seams closed by Phase 217 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `emotes:unlock` {player, varbit, unlocked} on Mime completion (walks glassbox/climbrope/lean/glasswall to the first fresh unlock) and Drill Demon completion (shared varbit) | emit | smallbatch/batch217.go unlockRandomEmote217, batch216.go completeRandom216; Emotes answered, nothing produced, mime/drill emotes locked forever |
| Serpentine helm immunity on the player poison clock (ProtectBriefly poison+venom, charged-with-scales only; was StartPoisonImmunity, the NPC timer player checks never read, granted even uncharged) | engine | smallbatch/batch217.go serpentineProtect217/serpentineProtection217, batch190_items.go upkeep + protection answerer |
| Wintertodt warmth/cold (100 on entry, -1 per 10 ticks inside, brazier +25, empty warmth bites 2 per 10 ticks) and `ring-of-life:activate` asked when a bite would leave a tenth of Hitpoints | engine/ask | smallbatch/batch217.go wintertodtCold217/registerWintertodt217, batch199_raids.go entry/brazier; RingOfLife low-warmth save had no asker, inside cost nothing |

## Seams closed by Phase 218 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `emotes:unlock` for gravedigger (zombie walk then dance; Leo added to the random-event table, appended) and Stronghold of Security claims/login (`sos_emote_flap/doh/idea/stamp`; was raw varbit ids only, Emotes persistence never recorded) | emit | smallbatch/batch199.go, batch217.go randomEmoteVarbits217; shortcuts/stronghold.go sosUnlockEmote218 |
| `trouble-brewing:completed` {player, won, brews} game-end producer (join starts, captain brews from a full ingredient set, Honest Jimmy ends; team cleared, no double pay) | emit/engine | smallbatch/batch218.go, batch195_world.go; pieces payer + Morytania diary listened, nothing produced |
| `adminpanel:teleport-destinations` asker (`::tele <name>`/`list`, map + typed Batch2A shapes merged/de-duplicated) | ask | admincommands/tele218.go; ~20 contributors, no asker |

## Seams closed by Phase 219 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `song-of-the-elves:claims-light-pillar` answerer (claimed while SotE started-not-complete; ME2 payload now carries the player; SotE handles the pillar search then) | answer | quests/songoftheelves.go, quests/mourningsendpartii.go; emitted with no answerer and no player |
| Maze/Pillory random-event completion (Maze shrine target + 180s deadline, arrival pays shared reward + time-scaled coins, expiry clears; Pillory three shape locks via `::pillory <shape>`/Unlock prompt; scenes still named gaps) | engine | smallbatch/batch219.go, batch199.go start hook; both were message-only, could only expire |
| `book:open` viewer (dialogue-box page title+summary, handled=true; chat fallback without a dialogue manager; book interface still a named gap) | answer | smallbatch/batch219.go answerBook219 (ReadingBooks), batch198.go summary payload; emitted with no viewer |

## Seams closed by Phase 220 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Wilderness per-boss tallies (`wilderness-bosses:<boss>:kills` persisted, shared tally kept), pet from the dead boss, CA kill group-count sync + `combat-achievements:kill-count` restore for Callisto/Venenatis/Vet'ion groups | engine/emit/answer | smallbatch/batch220.go wildyKill220/registerWildy220, batch197_bosses.go; shared tally blocked CA sync/restore (batch213) and every pet was Callisto's |
| Ket-Rak Jad-only death guard, infinite HUD kill updates, respawn-failure run exit with reward | engine | smallbatch/batch220.go ketRakJad220, batch195_bosses.go; any NPC death advanced a run, failed respawn stalled it |
| `moons-of-peril:camps-open` asker (`::moons camp` in Neypotzli, explicit false refuses, unanswered allowed; open camp restores run energy) | ask/engine | smallbatch/batch220.go moonsCamp220, batch199_raids.go; Perilous Moons answered, nothing asked, camps had no core |

## Seams closed by Phase 221 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Raid mode variants (CoX challenge, ToB entry/hard, ToA entry/expert via `::cox cm`/`::tob hard`/`::toa expert` aliases; run mode tracked, persisted per-mode counters, mode `combat-achievements:kill` count-synced, kill-count restore for the five mode monsters, completed payload carries mode) | engine/emit/answer | smallbatch/batch221.go, batch199.go command/advance, batch213.go restore table; cores tracked no mode, mode CA never counted |
| Grouping kicked/leaving removal (persisted kickedAt/leavingAt, 7-day core period, sweep on login + `grouping:get`, legacy marks stamped on first sweep, leader handover skips kicked/leaving successors, empty group dissolves) | engine | interfaces/grouping.go groupSweepRemovals, groupingpanel.go; marked members stayed listed forever |
| Trouble Brewing team score (shared red/blue score, brew adds to team, finish compares opposing score with draw flag + teamScore/opposingScore payload, reset after last participant) | engine/emit | smallbatch/batch221.go, batch218.go; won was solo brews > 0 |

## Seams closed by Phase 222 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Raid mode reward scaling (entry half coins/unique chance, challenge/hard 3/2, expert double, normal unchanged; completed payload carries rewardScale) | engine/emit | smallbatch/batch222.go, batch199.go advance; mode completions rolled the normal reward |
| Moons camp supplies (`::moons supplies` at an open Neypotzli camp restores Hitpoints/Prayer/run energy + prayer potion + 2 monkfish, once per lunar-chest cycle, `moons-of-peril:supplies` emitted) | engine/emit | smallbatch/batch222.go moonsSupplies222, batch199_raids.go; camp only restored run energy |
| League region gating (unlock points threshold by unlock order, points not spent; `league:region` answerer {player, region, unlocked}) | engine/answer | smallbatch/batch222.go, batch199_world.go; unlock was free and nothing answered region queries |

## Seams closed by Phase 223 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| `league:pact-echo-hit` answerer + echo producer (`::league pact echo`, persisted `league:pact`; landed hit queues a marked fixed-damage echo at half total, no XP; echoes never re-echo, marker drops on resolve) | answer/emit | smallbatch/batch223.go, batch199_world.go; Nature's recurve / Drygore blowpipe guard could never trip, no echo hit existed |
| `combat:consume-charge` + `ranged:ammo-saving` answerers (Ava's recovery rate 60/72/80; ranged charged weapons only, melee/magic charges never spared; thrown units roll independently) | answer | smallbatch/batch223.go, items.go; charged weapons and chinchompas asked, nothing answered |
| Per-event random-event coin table beside the mystery-box core (`random-events:completed` payload carries `coins`) | engine/emit | smallbatch/batch223.go, batch196.go; every event paid the same core |

## Seams closed by Phase 224 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Leech Demonic Pact (`::league pact leech`; landed accurate hit heals a tenth of its total, min 1, capped at max Hitpoints, overheal never lowered; echo hits never leech) | engine | smallbatch/batch224.go pactLeech224, batch223.go pact names; only the echo pact existed |
| `combat:melee-charge` answerer (sparing pact, 25% core rate; Ava's ranged charged weapons excluded so a swing never rolls twice — every asker emits melee-charge + consume-charge with one query map, only the first name is answered) | answer | smallbatch/batch224.go answerMeleeCharge224; crystal halberd/Arclight/tentacle/powered-staff charges asked with no melee/magic answerer |
| League region travel consumer (`::league travel <region>` to the region capital tile, core table, only when unlocked; locked/unknown/non-league refuse; `league:travelled` emitted; walking across a locked border still ungated) | engine/emit | smallbatch/batch224.go leagueTravel224, batch199_world.go; league:region answered Phase 222 with no consumer |

## Seams closed by Phase 225 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Siphon + momentum Demonic Pacts (`::league pact siphon` restores Prayer a tenth of a landed hit, min 1, capped, overheal never lowered; `::league pact momentum` adds 5 special-attack energy, capped at 100; echo hits trigger neither) | engine | smallbatch/batch225.go pactSiphon225/pactMomentum225, batch223.go pact names; only echo/leech/sparing existed |
| Trouble Brewing scoreboard (`::trouble` + `trouble-brewing:scoreboard` {player, red, blue, redPlayers, bluePlayers, leader, team, brews}; vat scene still a named gap) | engine/answer | smallbatch/batch225.go troubleScoreboard225, batch195_world.go; team score landed Phase 221 with no scoreboard |
| Group matchmaking (`grouping:matchmake` {player, activity, size, queued, matched, position, reason} queues groupless/solo players, target size from payload/activity maxSize/2 capped at group cap, first queued leads the formed group, `grouping:can-join` gates joins, `grouping:matched` emitted; cancel/logout/`::group matchmake`/`::group unqueue` dequeue; queues in-process) | engine/emit/answer | interfaces/phase225.go matchmake225/matchForm225, groupingpanel.go; groups formed only by direct invite |

## Seams closed by Phase 226 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Locked league region walking gate (core-table surface region classifier, unknown/underground/instance tiles open; map-square crossing into a locked region from unlocked/unclassified ground puts the player back, clears the route, `league:region-blocked` emitted; already inside locked ground never trapped; non-league never gated) | engine/emit | smallbatch/batch226.go leagueBorder226/leagueRegionAt226, batch199_world.go; travel refused locked regions Phase 224 but walking in was ungated |
| Swift + greed Demonic Pacts (`::league pact swift` restores 5% run energy per landed hit, capped at 100; `::league pact greed` pays coins a tenth of a landed hit, min 1; echo hits trigger neither) | engine | smallbatch/batch226.go pactSwift226/pactGreed226, batch223.go pact names; only echo/leech/sparing/siphon/momentum existed |
| Soul Wars souls score + scoreboard (portal joins register red/blue counts, rejoin moves, logout removes, last leave resets souls; `soul-wars:offer-soul` {player, accepted, red, blue} offers while inside; `::soulwars score` + `soul-wars:scoreboard` {player, red, blue, redPlayers, bluePlayers, leader, team}; avatar/graveyard scene still a named gap) | engine/emit/answer | smallbatch/batch226.go soulWarsScoreboard226, batch199_world.go; no team souls score or counts existed |

## Seams closed by Phase 227 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| LMS alive registry + last-standing win (join registers, defeat/logout removes, lone survivor of a 2+ game wins: wins counter, 50-point bonus, `last-man-standing:won`; `::lms score` + `last-man-standing:scoreboard` {player, alive, inside, points, wins, rank}; solo entrant wins nothing; fog/load-out scene still a named gap) | engine/emit/answer | smallbatch/batch227.go, batch199_world.go; wins was never incremented and no alive count existed |
| Fury + ward Demonic Pacts (`::league pact fury` raises current Strength by 1 per landed hit, capped at max+5, higher boost never lowered; `::league pact ward` grants 10s brief poison+venom protection per landed hit; echo hits trigger neither) | engine | smallbatch/batch227.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed existed |
| Clan Wars battle scoreboard (`::clanwars score` + `clan-wars:scoreboard` {player, clan, fighting, clans, totalFighting, leader, clanWins, wins}, leader "" on a tie; logout mid-battle removes the ghost fighter; arena scene still a named gap) | engine/answer | smallbatch/batch227.go, batch199.go; per-clan fighters/wins tracked with no scoreboard |

## Seams closed by Phase 228 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Aegis + precision Demonic Pacts (`::league pact aegis` raises current Defence by 1 per landed hit, `::league pact precision` raises Attack; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch228.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward existed |
| Fight Pits scoreboard + wins + logout ghost (`::fightpits` + `fight-pits:scoreboard` {player, champion, participants, active, inside, wins}; crowns increment persisted `fight-pits:wins`; logout mid-round removes the participant and crowns a lone survivor of an active round; arena scene still a named gap) | engine/answer | smallbatch/batch228.go, batch194_world.go; participants/champion tracked with no scoreboard, no wins counter, ghost blocked the champion |
| Barbarian Assault scoreboard (`::ba` + `barbarian-assault:scoreboard` {player, role, wave, queenKills, totalPoints, points, levels} report per-role honour points/levels and queen kills; private arena scene still a named gap) | engine/answer | smallbatch/batch228.go, batch197_world.go; points/levels tracked with no scoreboard outside the reward dialogue |

## Seams closed by Phase 229 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Focus + sorcery Demonic Pacts (`::league pact focus` raises current Ranged by 1 per landed hit, `::league pact sorcery` raises Magic; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch229.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision existed |
| Bounty Hunter scoreboard + counters + logout ghost (`::bountyhunter score` + `bounty-hunter:scoreboard` {player, points, emblemTier, emblemValue, target, inside, teleportUnlocked, kills, targetKills, deaths}; kills/target kills/deaths persisted, crater death clears target, logout inside clears inside flag + target; crater scene still a named gap) | engine/answer | smallbatch/batch229.go, batch199.go; points/emblem/target tracked with no scoreboard, no counters, ghost crater state survived logout |
| Mage Training Arena scoreboard (`::mta` + `mage-training-arena:scoreboard` {player, points, totalPoints, hatGiven, bonesToPeaches, affordable} report per-room Pizazz Points and affordable headline rewards; room scenes still named gaps) | engine/answer | smallbatch/batch229.go, batch196_world.go; points tracked with no scoreboard outside the rewards dialogue |

## Seams closed by Phase 230 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Devotion + endurance Demonic Pacts (`::league pact devotion` raises current Prayer by 1 per landed hit, `::league pact endurance` raises Agility; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch230.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery existed |
| Pyramid Plunder scoreboard + logout ghost (`::pyramid` + `pyramid-plunder:scoreboard` {player, room, inRun, played, grandGoldChests, deepestRoom, nextRoomLevel}; logout mid-run clears the persisted run room; timed-room scene still a named gap) | engine/answer | smallbatch/batch230.go, batch196_world.go; run/plays/chests tracked with no scoreboard, ghost run survived logout |
| Volcanic Mine scoreboard + session registry + logout bank (`::volcanic` + `volcanic-mine:scoreboard` {player, points, sessionPoints, inside, playersInside, throws, largerVessel, throwCap}; session registry package-level, logout inside banks session points with no exit XP and clears the session; vent/boulder scene still a named gap) | engine/answer | smallbatch/batch230.go, batch196_world.go; points tracked with no scoreboard, session closure-local and ghosted across logout |

## Seams closed by Phase 231 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Vitality + reaper Demonic Pacts (`::league pact vitality` raises current Hitpoints by 1 per landed hit, `::league pact reaper` raises Slayer; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch231.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance existed |
| Tempoross scoreboard + logout ghost (`::tempoross` + `tempoross:scoreboard` {player, points, energy, inGame, permits, subdued, permitsAtSubdue}; logout mid-game clears flag/points and resets energy, banked permits/subdued stand; cove scene still a named gap) | engine/answer | smallbatch/batch231.go, batch197_world.go; points/energy/permits tracked with no scoreboard, ghost game survived logout |
| Nightmare Zone scoreboard + logout ghost (`::nmz` + `nightmare-zone:scoreboard` {player, points, coffer, dream, inDream, dreamKills, imbuesAffordable}; waking clears stale dream-kills, logout mid-dream clears dream/kills, points/coffer stand; dream arena scene still a named gap) | engine/answer | smallbatch/batch231.go, batch198_items.go; points/coffer/dream tracked with no scoreboard, ghost dream survived logout |

## Seams closed by Phase 232 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Delver + forager Demonic Pacts (`::league pact delver` raises current Mining by 1 per landed hit, `::league pact forager` raises Woodcutting; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch232.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper existed |
| Fishing Trawler scoreboard + logout ghost (`::trawler` + `fishing-trawler:scoreboard` {player, points, atSea, shareEarned, reward, fishInNet}; logout mid-voyage clears flag/points and banks the catch share at the 50-point minimum like the gangplank return, banked reward stands; sea scene still a named gap) | engine/answer | smallbatch/batch232.go, batch196.go; points/at-sea/reward tracked with no scoreboard, ghost voyage survived logout |
| Shades of Mort'ton scoreboard + chest counters (`::shades` + `shades-of-mortton:scoreboard` {player, pyresLit, chestsOpened, chestCoins}; chest handler persists chests-opened/chest-coins; catacombs scene still a named gap) | engine/answer | smallbatch/batch232.go, batch195.go; pyres tracked with no scoreboard, chest loot untracked |

## Seams closed by Phase 233 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Angler + trapper Demonic Pacts (`::league pact angler` raises current Fishing by 1 per landed hit, `::league pact trapper` raises Hunter; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch233.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager existed |
| Wintertodt scoreboard + logout ghost (`::wintertodt` + `wintertodt:scoreboard` {player, points, kills, inside, warmth, crates, pointsToCrate}; logout inside clears inside flag/warmth/cold ticks like the doors exit, points/kills stand; arena scene still a named gap) | engine/answer | smallbatch/batch233.go, batch199_raids.go; points/kills/warmth tracked with no scoreboard, ghost round survived logout |
| Guardians of the Rift scoreboard + games counter + logout ghost (`::gotr` + `guardians-of-the-rift:scoreboard` {player, points, games, inside, searchesAffordable, amuletObtained, ownsAmulet}; entering increments the persisted games counter, logout inside clears the inside flag; Temple of the Eye scene still a named gap) | engine/answer | smallbatch/batch233.go, batch199_raids.go; points tracked with no scoreboard, games counter never incremented, ghost inside flag survived logout |

## Seams closed by Phase 234 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Pilferer + runesmith Demonic Pacts (`::league pact pilferer` raises current Thieving by 1 per landed hit, `::league pact runesmith` raises Runecrafting; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch234.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager/angler/trapper existed |
| Rogues' Den scoreboard + completions counter + logout ghost (`::rogues` + `rogues-den:scoreboard` {player, piecesOwned, nextPiece, fullOutfit, inMaze, completions, lobbySafeCracked}; wall-safe crack increments persisted completions, logout mid-maze clears the in-maze flag; maze scene still a named gap) | engine/answer | smallbatch/batch234.go, batch196_world.go; pieces/in-maze tracked with no scoreboard, completions never counted, ghost in-maze flag survived logout |
| Hallowed Sepulchre scoreboard + logout ghost (`::sepulchre` + `hallowed-sepulchre:scoreboard` {player, marks, completions, floor, inRun, highestFloorUnlocked, nextFloorAgility}; logout mid-run clears the floor; floor scenes still named gaps) | engine/answer | smallbatch/batch234.go, batch197_world.go; marks/completions/floor tracked with no scoreboard, ghost floor survived logout |

## Seams closed by Phase 235 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Alchemist + artisan Demonic Pacts (`::league pact alchemist` raises current Herblore by 1 per landed hit, `::league pact artisan` raises Crafting; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch235.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager/angler/trapper/pilferer/runesmith existed |
| Brimhaven Agility Arena scoreboard + lifetime tickets (`::brimhaven` + `brimhaven-agility-arena:scoreboard` {player, laps, tickets, ticketsEarned, xpValue, hookAffordable, hookTicketsNeeded}; pillar tag increments persisted tickets-earned; flashing-pillar scene still a named gap) | engine/answer | smallbatch/batch235.go, batch197_world.go; laps/tickets tracked with no scoreboard, spending erased the earning record |
| Blast Furnace scoreboard + lifetime bars + permit expiry (`::blastfurnace` + `blast-furnace:scoreboard` {player, barsInDispenser, barKinds, coffer, permitActive, permitMinutesLeft, barsSmelted, smithingLevel, freeUse}; smelt increments persisted bars-smelted; permit is a real 600s expiry, legacy flag expired; machinery jobs still a named gap) | engine/answer | smallbatch/batch235.go, batch198_items.go; dispenser/coffer tracked with no scoreboard, permit boolean never expired |

## Seams closed by Phase 236 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Chef + forger Demonic Pacts (`::league pact chef` raises current Cooking by 1 per landed hit, `::league pact forger` raises Smithing; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch236.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager/angler/trapper/pilferer/runesmith/alchemist/artisan existed |
| Pest Control scoreboard + wins counter (`::pestcontrol` + `pest-control:scoreboard` {player, points, pointsCap, wins, inMatch, waitingBoat}; rewarded win increments persisted `pest-control:wins`) | engine/answer | pestcontrol/scoreboard236.go, match.go finish; points/boat/match tracked with no scoreboard, wins never counted |
| Giants' Foundry scoreboard + lifetime reputation (`::foundry` + `giants-foundry:scoreboard` {player, reputation, reputationEarned, swords, preformTier, toolStage, temperature, bladeAffordable, bladeReputationNeeded}; sword hand-in increments persisted reputation-earned) | engine/answer | smallbatch/batch236.go, batch198_items.go; reputation/swords/preform tracked with no scoreboard, spending erased the earning record |

## Seams closed by Phase 237 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Pyre + fletcher Demonic Pacts (`::league pact pyre` raises current Firemaking by 1 per landed hit, `::league pact fletcher` raises Fletching; both capped at max+5, higher boost never lowered; echo hits trigger neither) | engine | smallbatch/batch237.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager/angler/trapper/pilferer/runesmith/alchemist/artisan/chef/forger existed |
| Temple Trekking scoreboard + lifetime points + ghost fix (`::trek` + `temple-trekking:scoreboard` {player, trips, pointsEarned, escorting, follower, difficulty, events, points, tokenPoints}; finish increments persisted points-earned, token points persisted, fresh escort resets points) | engine/answer | smallbatch/batch237.go, batch197_world.go; trips/points/follower tracked with no scoreboard, token points lost on relog, abandoned-trek points ghosted into the next escort |
| Warriors' Guild scoreboard + lifetime tokens (`::warriors` + `warriors-guild:scoreboard` {player, tokensLedger, tokensCarried, tokensEarned, kegTokens, defenderTier, defender, nextDefender, basementUnlocked, entryTokensNeeded}; credit increments persisted tokens-earned, multiplier included) | engine/answer | warriorsguild/scoreboard237.go, warriorsguild.go credit; ledger/defender tracked with no scoreboard, claiming erased the earning record |

## Seams closed by Phase 238 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Grove + mason Demonic Pacts (`::league pact grove` raises current Farming by 1 per landed hit, `::league pact mason` raises Construction; both capped at max+5, higher boost never lowered; echo hits trigger neither; boost pacts now cover every skill) | engine | smallbatch/batch238.go, batch223.go pact names; only echo/leech/sparing/siphon/momentum/swift/greed/fury/ward/aegis/precision/focus/sorcery/devotion/endurance/vitality/reaper/delver/forager/angler/trapper/pilferer/runesmith/alchemist/artisan/chef/forger/pyre/fletcher existed |
| Barrows scoreboard + lifetime points/kills (`::barrows` + `barrows:scoreboard` {player, chests, pointsEarned, killsEarned, points, kills, brothersKilled, brothersTotal, tunnel, looted}; chest loot increments persisted points-earned/kills-earned; asking starts no run) | engine/answer | barrows/scoreboard238.go, run.go searchChest; points/kills/brothers/chests tracked with no scoreboard, fresh-run reset erased the points/kills record |
| Tears of Guthix scoreboard + lifetime visits/tears (`::tears` + `tears-of-guthix:scoreboard` {player, visits, tearsCollected, personalBest, stories, lastVisitDay}; drinking increments persisted visits/tears-collected) | engine/answer | tearsofguthix/scoreboard238.go, cave.go drink; only personal best + last-visit tracked, visits/tears never counted |

## Seams closed by Phase 239 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| God Wars scoreboard + lifetime essence (`::godwars` + `godwars:scoreboard` {player, essenceEarned, totalKills, per-faction Kills/Essence, ancientEssence, doorEssenceRequired}; follower-kill essence increments persisted essence-earned, admin `::essence` counts nothing) | engine/answer | godwars/scoreboard239.go, dungeon.go creditKill; essence wiped on entry/spent at doors and general kills varp-only, no scoreboard or lifetime record |
| Ectofuntus scoreboard + lifetime tokens/worships (`::ecto` + `ectofuntus:scoreboard` {player, tokens, tokensCap, tokensEarned, worships, grinderStatus, grinderBone}; worship increments persisted tokens-earned/worships) | engine/answer | ectofuntus/scoreboard239.go, worship.go; unclaimed tokens zeroed on claim, no scoreboard, tokens/worships never counted lifetime |
| Treasure Trails scoreboard (`::clues` + `treasure-trails:scoreboard` {player, beginner, easy, medium, hard, elite, master, total, stashBuilt}; read-only) | engine/answer | treasuretrails/scoreboard239.go, register.go; per-tier completions/STASH built tracked with no scoreboard or total |

## Seams closed by Phase 240 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Castle Wars scoreboard + lifetime tickets (`::castlewars` + `castlewars:scoreboard` {player, games, wins, losses, ties, ticketsCarried, ticketsEarned, saradominSeasonWins, zamorakSeasonWins}; tickets delivered increment persisted tickets-earned, bots excluded) | engine/answer | castlewars/scoreboard240.go, game.go rewardPlayer; record lobby-object-only, spending erased the earning record, ties never derived |
| Slayer scoreboard + lifetime points/tasks (`::slayer` + `slayer:scoreboard` {player, points, pointsCap, pointsEarned, tasksCompleted, streak, wildernessStreak, mortimerStreak, task, taskRemaining, taskOriginal, master}; capped grants and every completed task increment persisted totals, admin `::slayerpoints` counts nothing) | engine/answer | slayer/scoreboard240.go, state.go grantPoints, tasks.go complete; points spent in Rewards, streaks per-master, no scoreboard or lifetime record |
| Shooting Stars scoreboard + lifetime dust/successes (`::stars` + `shooting-stars:scoreboard` {player, stardustCarried, stardustEarned, successes, starsFound, bonusDust, traderMet, mined}; successful attempt increments persisted stardust-earned/successes) | engine/answer | shootingstars/scoreboard240.go, mining.go giveDust; only owner `::star` world report, dust spent/charged with no lifetime record |

## Seams closed by Phase 241 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Duel Arena scoreboard + lifetime reward points (`::duel` + `duel-arena:scoreboard` {player, legacyWins, legacyLosses, legacyDuels, unrankedWins, unrankedParticipation, unrankedLosses, rankedWins, rankedParticipation, rankedLosses, rank, rankTitle, rewardPoints, rewardPointsCap, rewardPointsEarned, winStreak}; ranked-match grants increment persisted points-earned, shop credits count nothing) | engine/answer | duelarena/scoreboard241.go, matchmaking.go won; legacy record hospital-object-only, losses never derived, spending erased the earning record |
| Combat Achievements scoreboard (`::achievements` + `combat-achievements:scoreboard` {player, points, totalPoints, tasksCompleted, tasksTotal, per-tier Tasks/TasksTotal, tiersClaimed, tiersClaimable, nextTier, nextTierThreshold, pointsToNextTier}; read-only) | engine/answer | combatachievements/scoreboard241.go, combatachievements.go; standing interface/admin-command only, next tier never reported |
| Achievement Diaries scoreboard (`::diaries` + `diary:scoreboard` {player, tasksCompleted, tasksTotal, tiersCompleted, tiersTotal, diariesCompleted, diariesTotal, rewardsClaimed, easy/medium/hard/eliteTiersCompleted}; read-only) | engine/answer | achievementdiaries/scoreboard241.go, achievementdiaries.go; totals across twelve diaries journal/admin-command only |

## Seams closed by Phase 242 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Collection Log scoreboard (`::collection` + `collection-log:scoreboard` {player, slotsFilled, slotsTotal, categoriesCompleted, categoriesTotal, totalObtained, categoryCountsTotal, recentItems}; read-only) | engine/answer | collectionlog/scoreboard242.go, collectionlog.go; slots interface/admin-command only, completed categories never derived |
| Quests scoreboard (`::quests` + `quest:scoreboard` {player, questsCompleted, questsTotal, questsStarted, questsNotStarted, questPoints, questPointsTotal}; read-only) | engine/answer | quests/scoreboard242.go, quests.go; progress quest-list/admin-command only, totals never reported |
| Varrock Museum scoreboard (`::kudos` + `museum:scoreboard` {player, kudos, kudosMax, kudosRemaining, artefactsDisplayed, artefactsTotal, reportsCompleted, reportsTotal, quizCasesCompleted, quizCasesTotal, quizRewarded, relicsClaimed, relicsTotal}; read-only) | engine/answer | museum/scoreboard242.go, museum.go; Kudos museum-HUD/object only, per-source remainder never reported |

## Seams closed by Phase 243 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| PvP scoreboard (`::pvp` + `pvp:scoreboard` {player, playerKills, botKills, totalKills, pvpDeaths, botDeaths, otherDeaths, totalDeaths, kdr, elo, killstreak, playerKillstreak, botKillstreak}; read-only) | engine/answer | smallbatch/batch243.go, batch188.go; record custom-summary-interface/query only, totals never derived |
| Fairy Ring scoreboard (`::fairyrings` + `fairy-rings:scoreboard` {player, codesUsed, codesTotal, codesRemaining, favourites, favouritesMax, lastCode}; read-only) | engine/answer | fairyrings/scoreboard243.go, fairyrings.go; travel log dial-interface only, codes-used total/remainder never derived |
| Prayer unlocks scoreboard (`::prayers` + `prayer-unlocks:scoreboard` {player, scrollsUnlocked, scrollsTotal, lockingUnlocked, lockingTotal, upgradesUnlocked, upgradesTotal, preserve, rigour, augury, deadeye, mysticvigour, knightWaves, gatedUnlocked, gatedTotal}; read-only, effective state incl. live bypasses) | engine/answer | prayerunlocks/scoreboard243.go, prayerunlocks.go; unlocks prayer-book only, gated total never derived |

## Seams closed by Phase 244 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Mage Arena scoreboard (`::magearena` + `mage-arena:scoreboard` {player, castsRequired, saradominCharges, saradominUnlocked, guthixCharges, guthixUnlocked, zamorakCharges, zamorakUnlocked, spellsUnlocked, spellsTotal, capeReceived, remainsHeld, remainsTotal}; read-only, charges clamped) | engine/answer | magearena/scoreboard244.go, magearena.go; charging/cape/remains refusal-message/statue/Kolodion only, spells-unlocked total never derived |
| Hunter rumours scoreboard (`::rumours` + `hunter-rumours:scoreboard` {player, completed, assignments, activeHunter, activeTier, outfitPieces, outfitTotal, outfitComplete, enhanced, perfected, tornEnhanced, tornPerfected, rumoursToEnhanced, rumoursToPerfected}; read-only, state not allocated) | engine/answer | hunter/scoreboard244.go, hunter.go; standing guild-dialogue/sack only, torn-blueprint distance never derived |
| Tithe Farm scoreboard + lifetime points/fruit (`::tithe` + `tithe-farm:scoreboard` {player, points, pointsCap, pointsEarned, fruitDeposited, sackScore, bologaUnlocked, inFarm}; deposit increments persisted lifetime totals, capped credited amount only, refunds count nothing) | engine/answer | farming/scoreboard244.go, farming.go, tithe.go deposit; points spent/refunded and sack score reset, no scoreboard or lifetime record |

## Seams closed by Phase 245 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Mahogany Homes scoreboard + lifetime points (`::mahogany` + `mahogany-homes:scoreboard` {player, points, pointsEarned, contractsCompleted, contractsCap, activeContract, contractHome, contractCity, contractTier, contractTierIndex, contractRemaining, contractWorkTotal, lastTier, lastTierIndex, rewardsAffordable, rewardsTotal}; finished contract increments persisted points-earned by credited award, shop spending/repeat rewards count nothing) | engine/answer | construction/scoreboard245.go, mahoganyhomes.go reward; points spent in Amy's shop, standing contractor-dialogue/completion-message only, rewards affordable never derived |
| Motherlode Mine scoreboard + lifetime nuggets (`::motherlode` + `motherlode:scoreboard` {player, nuggets, nuggetsCollected, sackTotal, sackCapacity, sackSpace, nuggetsInSack, payDirtHeld, payDirtWashing, upperLevel, biggerSack, upperHopper, unlocksOwned, unlocksTotal, nextUnlock, nextUnlockCost, nuggetsToNextUnlock, inMine}; sack search increments persisted nuggets-collected by nuggets actually taken) | engine/answer | areas/scoreboard245.go, motherlode.go searchSack; standing sack/HUD/Percy-dialogue only, next-unlock distance never derived |
| Tai Bwo Wannai Cleanup scoreboard + lifetime favour (`::taibwo` + `tai-bwo-wannai-cleanup:scoreboard` {player, favourPoints, favourMax, favourPercentage, favourEarned, gabootyGate, gabootyUnlocked, percentageToGabooty, pointsToGabooty, askedGabooty}; favour gain increments persisted favour-earned by capped credited points, spending counts nothing) | engine/answer | smallbatch/batch245.go, batch196_world.go taiBwoGain196; favour hack-message/Gabooty-dialogue only, 60% gate distance never derived |

## Seams closed by Phase 246 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Agility scoreboard + lifetime marks (`::agility` + `agility:scoreboard` {player, totalLaps, coursesLapped, bestCourse, bestCourseLaps, marksHeld, marksBanked, marksCollected, markCooldownMinutesLeft, lapCounterOff, pyramidTop}; credited course mark increments persisted marks-collected, dropped marks count nothing) | engine/answer | agility/scoreboard246.go, marks.go creditMarkTaken; laps lap-counter-message only, marks held with no lifetime record, cooldown invisible |
| Sawmill scoreboard + lifetime conversions (`::sawmill` + `sawmill:scoreboard` {player, planksMade, coinsSpent, couponsRedeemed, vouchersUsed, logsHeld, planksHeld, coinsHeld, lastAmount, cheapestPlank, cheapestCost}; conversion increments persisted totals, refused conversion counts nothing) | engine/answer | sawmill/scoreboard246.go, sawmill.go convert; planks inventory-only, coins/coupons spent unrecorded, remembered amount menu-only |
| Charter Ships scoreboard + lifetime voyages (`::charter` + `charter-ships:scoreboard` {player, voyages, coinsSpent, previousDestination, previousDestinationName, currentPort, currentPortName, atPort, skipConfirmation, destinationsTotal, destinationsAvailable, coinsHeld}; paid fare increments persisted voyages/coins-spent, unpaid fare counts nothing) | engine/answer | charterships/scoreboard246.go, charterships.go sail; voyages/fares unrecorded, previous destination trader-only |

## Seams closed by Phase 247 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Grand Exchange scoreboard + lifetime trades (`::exchange` + `grand-exchange:scoreboard` {player, trades, buys, sells, buyQuantity, sellQuantity, buyTotal, sellTotal, taxPaid, historyEntries, historyLimit, activeOffers, finishedOffers, abortedOffers, slotsTotal, slotsFree, coinsHeld}; recorded history row increments persisted lifetime totals, unfinished/aborted offers count nothing) | engine/answer | grandexchange/scoreboard247.go, core.go recordHistory; history capped at 40 rows so lifetime totals aged out, standing exchange-interface only |
| Magic Carpets scoreboard + lifetime flights (`::carpet` + `magic-carpets:scoreboard` {player, flights, coinsSpent, freeFlights, lastFrom, lastFromName, lastTo, lastToName, currentStation, currentStationName, atStation, riding, currentFare, destinationsFromHere, stationsTotal, routesTotal, coinsHeld}; departure increments persisted flights/fares/route, refused departure counts nothing) | engine/answer | magiccarpets/scoreboard247.go, magiccarpets.go depart; flights/fares unrecorded, fare travel-menu only, free diary flights indistinguishable |
| Enchant Jewellery scoreboard + lifetime pieces (`::enchant` + `enchant-jewellery:scoreboard` {player, piecesEnchanted, casts, xpEarned, lastSpell, lastItemID, lastProductID, magicLevel, spellsUnlocked, spellsTotal, nextSpell, nextSpellLevel, enchantableHeld, cosmicRunesHeld}; successful cast increments persisted pieces/casts/XP, refused cast counts nothing) | engine/answer | enchantjewellery/scoreboard247.go, cast.go enchant; pieces inventory-only, casts/XP unrecorded, spell unlocks spellbook-only |

## Seams closed by Phase 248 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Gnome Gliders scoreboard + lifetime flights (`::glider` + `gnome-gliders:scoreboard` {player, flights, quickFlights, lastFrom, lastTo, previousDestination, previousIndex, destinationsTotal, destinationsUnlocked, destinationsLocked, grandTreeComplete, currentStop, atStop, flying, mapOpen, pilotsTotal}; departure increments persisted flights/quick/route, refused departure counts nothing) | engine/answer | gnomegliders/scoreboard248.go, gnomegliders.go fly; flights unrecorded, previous stop pilot-option only, locked stops map-only |
| Spirit Trees scoreboard + lifetime trips (`::spirittree` + `spirit-trees:scoreboard` {player, trips, lastFrom, lastDestination, lastDestinationIndex, treesTotal, treesAvailable, grownAvailable, grownTotal, houseTreeBuilt, networkUnlocked, strongholdLeaveUnlocked, currentTree, atTree, menuOpen}; departure increments persisted trips/origin, refused departure counts nothing) | engine/answer | spirittrees/scoreboard248.go, spirittrees.go travel; only last destination remembered menu-only, tree availability menu-only |
| Bolt Enchanting scoreboard + lifetime bolts (`::bolts` + `bolt-enchanting:scoreboard` {player, boltsEnchanted, casts, xpEarned, lastGem, lastInputID, lastOutputID, magicLevel, gemsUnlocked, gemsTotal, recipesTotal, nextGem, nextGemLevel, enchantableHeld, enchantedHeld, cosmicRunesHeld, enchanting, setsRemaining}; successful cast increments persisted bolts/casts/XP, refused cast counts nothing) | engine/answer | boltenchanting/scoreboard248.go, cast.go castOnce; bolts inventory-only, casts/XP unrecorded, gem unlocks spellbook/menu-only |

## Seams closed by Phase 249 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Eagle Transport scoreboard + lifetime flights (`::eagles` + `eagle-transport:scoreboard` {player, flights, outboundFlights, returnFlights, lastFrom, lastTo, questComplete, ropeHeld, eyriesTotal, destinationsTotal, currentEyrie, atEyrie, travelling, desertUnblocked, vineStage}; departure increments persisted flights/direction/route, refused departure counts nothing) | engine/answer | eagletransport/scoreboard249.go, flight.go fly; flights unrecorded, quest/rope gates eagle-only, current eyrie nowhere reported |
| Crafting Spells scoreboard + lifetime casts (`::craftspells` + `crafting-spells:scoreboard` {player, casts, orbCasts, lunarCasts, itemsMade, magicXpEarned, craftingXpEarned, lastSpell, magicLevel, spellsUnlocked, spellsTotal, nextSpell, nextSpellLevel, unpoweredOrbsHeld, chargedOrbsHeld, flaxHeld, hidesHeld, sandHeld, charging, chargingSpell, queuedSpell}; successful cast increments persisted casts/items/XP, refused or queued counts nothing until it lands) | engine/answer | craftingspells/scoreboard249.go, chargeorbs.go chargeOnce, lunar.go castLunar; products inventory-only, casts/XP unrecorded, spell unlocks spellbook-only |
| Dwarf Cannon scoreboard + lifetime setups/shots (`::cannon` + `dwarf-cannon:scoreboard` {player, setups, shots, steelShots, graniteShots, damageDealt, rangedXpEarned, lastKind, placed, kind, stage, broken, firing, ballsLoaded, steelLoaded, graniteLoaded, capacity, loadX, steelBallsHeld, graniteBallsHeld, partsHeld, ticksToBreak}; completed setup, each shot with rolled damage and resolved-hit Ranged XP increment persisted totals, refused setup counts nothing) | engine/answer | dwarfcannon/scoreboard249.go, setup.go nextPart, firing.go shoot/payExperience; setups/shots/damage unrecorded, stage/load/decay at-the-cannon only |

## Seams closed by Phase 250 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Shantay Pass scoreboard + lifetime crossings (`::shantay` + `shantay-pass:scoreboard` {player, crossings, desertEntries, desertExits, passesBought, passesTaken, finesPaid, jailings, portSarimTransfers, escapes, pickAttempts, locksPicked, lastCrossing, met, jailed, escaped, portSarimPrisoner, warningsShown, warningOff, passesHeld, coinsHeld, bankedCoins, canEnterDesert, eliteDiary, wearsDesertRobes, inShantayCell, inPortSarimCell, atGate, membersWorld, passPrice}; completed crossing/purchase/fine/jailing/transfer/escape/pick increments persisted totals, refused crossing or purchase counts nothing) | engine/answer | shantaypass/scoreboard250.go, shantaypass.go walkThrough/dialogueAction/lockUp/sendToPortSarim/attemptPick/pickedOpen/cellArea; crossings/passes/jail record unrecorded, desert gate and jail standing at-the-gate/cell only |
| Drakan's medallion scoreboard + lifetime teleports (`::drakan` + `drakan-medallion:scoreboard` {player, teleports, lastDestination, slepeUnlocks, tabletsInspected, sparesCrumbled, lockedAttempts, destinationsUnlocked, destinationsTotal, unlocked, slepeUnlocked, castleShrinePrayed, medallionHeld, medallionWorn, tabletsHeld, wildernessLimit}; teleport proceeding past confirm, Slepe unlock, tablet inspect and crumbled spare increment persisted totals, refused/locked teleport counts no teleport) | engine/answer | drakansmedallion/scoreboard250.go, drakansmedallion.go teleportTo/teleportFromInventory/teleportWorn/useSlepeyTablet/inspectTablet/crumbleSpareTablet; teleports unrecorded, unlocks prompt-only, tablets gone without trace |
| Greegrees scoreboard + lifetime transforms (`::greegree` + `greegree:scoreboard` {player, transforms, reverts, wrenches, equipRefusals, lastForm, formsTotal, form, transformed, walkOnly, npcID, wornGreegreeID, wornForm, greegreesHeld, formsHeld, inTransformZone, inApeAtoll, monkeyMadnessII, bootstrapped}; non-silent transform/revert, wrench and refused equip increment persisted totals, silent bootstrap re-apply counts nothing) | engine/answer | greegrees/scoreboard250.go, greegrees.go transform/wrenchOff/canEquip; transforms unrecorded, current form query-only, wrenches/refusals gone without trace |

## Seams closed by Phase 251 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Entrana scoreboard + lifetime crossings (`::entrana` + `entrana:scoreboard` {player, boardings, returns, refusals, lastRefusalReason, boarded, admissible, refusalReason, carriedItems}; completed boarding/return and refused boarding with reason increment persisted totals) | engine/answer | entrana/scoreboard251.go, entrana.go dialogueAction; crossings/refusals unrecorded, admissibility boarding-dialogue only |
| Wilderness Ditch scoreboard + lifetime crossings (`::ditch` + `wilderness-ditch:scoreboard` {player, crossings, northbound, southbound, eastbound, westbound, blocked, lastDirection, northOfDitch, forceMoving, clickDelayReady}; scheduled jump increments persisted totals by direction, guarded click counts blocked only) | engine/answer | wildernessditch/scoreboard251.go, wildernessditch.go crossDitch; jumps and guard-swallowed clicks gone without trace |
| Graceful outfit scoreboard + lifetime activations (`::graceful` + `graceful:scoreboard` {player, activations, fullSetActivations, bestPieces, piecesWorn, piecesTotal, fullSet, substituteCape, bonusPercent, weightKg, wornPieces}; signature change onto a positive bonus increments persisted activations, unchanged restore calls count nothing) | engine/answer | gracefuloutfit/scoreboard251.go, gracefuloutfit.go applyGracefulRunEnergy; pieces/bonus/full-set standing run-energy/equipment-panel only |

## Seams closed by Phase 252 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Toxic blowpipe scoreboard + lifetime loads (`::blowpipe` + `toxic-blowpipe:scoreboard` {player, scalesLoaded, dartsLoaded, checks, dismantles, lastDartID, pipesHeld, pipeWorn, pipeID, pipeName, scales, scalesMax, dartID, dartAmount, dartsMax, ready, totalScales, totalDarts}; actual scale/dart load, Check action and dismantle increment persisted totals, internal post-load check line counts nothing) | engine/answer | toxicblowpipe/scoreboard252.go, charge.go chargeScales/chargeDarts/checkAction/dismantleAction; scales/darts Check-line-on-the-pipe only, loads/checks/dismantles unrecorded |
| Skillcape scoreboard + lifetime boosts (`::skillcape` + `skillcape:scoreboard` {player, boosts, lastBoostSkill, skillsAt99, skillsTotal, maxed, capesHeld, capeSkillsHeld, hoodsHeld, maxCapeHeld, wornCapeID, wornSkill, wornMaxCape, skills99}; boost that raises a skill increments persisted boosts, refused boost counts nothing) | engine/answer | skillcapes/scoreboard252.go, boost.go boostCape; 99s/capes skills-tab/bank only, boosts gone without trace |
| Stronghold of Security scoreboard + lifetime entries (`::stronghold` + `stronghold-of-security:scoreboard` {player, entries, descents, portalUses, portalRefusals, claims, floorsClaimed, floorsTotal, complete, claimedFloors, sceptreHeld, sceptreImbued, sceptreCharges, sceptreMax, bootsHeld, warningsShown, descentWarningOff}; entrance, scheduled descent, portal use/refusal and first-time claim increment persisted totals, repeat claim/unscheduled descent count nothing) | engine/answer | shortcuts/scoreboard252.go, shortcuts.go sosEnter/sosDescend/sosPortal, stronghold.go sosClaim; floors/sceptre/portal standing inside-the-Stronghold only, entries/descents/refusals unrecorded |

## Seams closed by Phase 253 (gap-fixing)

| Seam | Side | Where |
|---|---|---|
| Charged jewellery scoreboard + lifetime teleports (`::jewellery` + `jewellery:scoreboard` {player, teleports, chargesUsed, crumbles, checks, piecesRecharged, eternalCreated, rechargeSpellCasts, lastPiece, lastDestination, piecesHeld, piecesWorn, chargedPieces, spentPieces, eternalPieces, totalCharges, kindsHeld, kinds, wealthWorn, wealthAutoCollect}; arrived teleport, finite charge spent/crumble, Check and actually-recharged piece increment persisted totals, refused recharge counts nothing) | engine/answer | jewellery/scoreboard253.go, jewellery.go useCharge/teleport/subOp, recharge.go rechargeAtFountain/castRechargeDragonstone; charges Check-line-on-the-piece only, teleports/recharges unrecorded |
| Prayer scoreboard + lifetime burials (`::prayer` + `prayer:scoreboard` {player, bonesBuried, groundBonesBuried, remoteBuried, totalBuried, ashesScattered, xpEarned, altarPrays, pointsRestored, fullAltarPrays, lastBoneID, prayerLevel, currentPoints, maxPoints, pointsMissing, full, bonesHeld, ashesHeld, burying, buryWithoutAsking}; consumed bone (hand/ground/remote), scattered ashes, granted XP and restoring/full altar pray increment persisted totals) | engine/answer | prayer/scoreboard253.go, bury.go buryRequest/award/consumeBone/scatterAshes, ground.go buryGroundBone, altars.go handlePrayerAltar; burials/altar record moment-only, points skills-tab only |
| Spell teleport scoreboard + lifetime tablets (`::tablets` + `spell-teleports:scoreboard` {player, tabletsBroken, tabletRefusals, warningsShown, warningsConfirmed, warningsDeclined, lastTablet, tabletsHeld, tabletKindsHeld, tabletKinds, houseTabletsHeld, tabletKindsTotal, warningsOn, warningsTotal, warningSpellsOn, magicLevel}; broken/refused tablet and shown/confirmed/declined warning increment persisted totals) | engine/answer | spellteleports/scoreboard253.go, spellteleports.go confirmSpell/breakTablet; tablets/warnings unrecorded, carried/on standing inventory/settings only |
