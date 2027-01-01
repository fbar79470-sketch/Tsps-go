// Package smallbatch ports small upstream entries whose Go
// seams already exist. Phase 185
// (docs/phases/PHASE185_PLAN.md), ten entries:
// DragonboneNecklace, RingOfVisibility, MythicalCape,
// BraceletOfClay and GoblinMail in this file; RockCake,
// AvasAccumulator and PhoenixNecklace in items.go;
// BananaTree and RottenTomatoCrate in world.go. Phase 186
// (docs/phases/PHASE186_PLAN.md), eighteen more:
// PvpTutorial, RisingSunInn, SkullPrevention,
// BountyHunterWeapons, DesertTreasureScoreboards,
// ClickTeleport, ChargeFade, TrainingSkeleton in
// batch186.go; LeafyPalmTree, SandPits, Spade,
// AttackDummies, ZombiePirates in batch186_world.go;
// AncientRings, RingOfRecoil, Baraek, MartinThwait,
// RingOfLife in batch186_items.go. Phase 187
// (docs/phases/PHASE187_PLAN.md), twenty-four more:
// SpellRuneSaving, DevilsElement, Killerwatt,
// CanifisCitizens, CapeOfSkulls,
// HarmonisedNightmareStaff in batch187.go;
// VolcanicForge, CrystalRecolour, NeverKeptOnDeath,
// QuestRewardDeathCoins, EternalTeleportCrystal,
// AvernicDefender, Chronicle, Emblems, EmptyContainers
// in batch187_items.go; Chests, Caique, SwampBubbles,
// Tyss, RuniteGolem, Bartenders, Signposts,
// PlayerOnlineTimer, Monster Inspect in
// batch187_world.go. Phase 188
// (docs/phases/PHASE188_PLAN.md), twenty-four more in
// batch188.go, batch188_items.go and batch188_world.go.
// Phase 189 (docs/phases/PHASE189_PLAN.md), twenty-four
// more in batch189.go, batch189_items.go and
// batch189_world.go. Phase 190
// (docs/phases/PHASE190_PLAN.md), twenty-four more in
// batch190.go, batch190_items.go and batch190_world.go.
// Phase 191 (docs/phases/PHASE191_PLAN.md), twenty-four
// more in batch191.go, batch191_items.go and
// batch191_world.go. Phase 192, twenty-four more in
// batch192*.go. Phase 193, twenty-four more in
// batch193.go, batch193_items.go and batch193_world.go.
// Transcribed/reimplemented from tsps-main server/plugins;
// item ids transcribed from upstream ItemIdentifiers. No
// verbatim imports (the Ava's interference gameval list is
// transcribed data, resolved through the cache).
//
// Each entry's producer already existed in Go with no
// consumer: prayer:bone-restore, mining:ore-yield,
// game.Hooks.AmmoRecoveryPercent (never assigned before this
// phase), phoenix-necklace:eligible (duelarena answers),
// skillcape:ammo-recovery (skillcapes answers) and
// banana-tree:picked (Karamja diary listens).
//
// Phase 185's named gaps were closed in Phase 186 at
// Tyler's "Fix gaps": Land of the Goblins now emits
// goblin-form:ended when the form ends; RingOfLife asks
// phoenix-necklace:will-trigger before saving; rock cake
// reads game.Player.HitpointsAfterPendingDamage.
package smallbatch

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

type state struct {
	apis map[string]*plugins.Api
	// banana trees picked down a stage, by tile key.
	trees map[string]*treeState
}

var instance = &state{apis: map[string]*plugins.Api{}, trees: map[string]*treeState{}}

func (s *state) remember(name string, api *plugins.Api) {
	if s.apis == nil {
		s.apis = map[string]*plugins.Api{}
	}
	s.apis[name] = api
}

func (s *state) emit(from, name string, payload any) {
	if api := s.apis[from]; api != nil {
		api.EmitCustomEvent(name, payload)
	}
}

// cacheDefs resolves varbit/obj gamevals; installed by
// SetCacheDefinitions from cmd/server (the drakansmedallion
// precedent). Nil leaves the shadow-realm varbit unsent and
// Ava's interference on its name-pattern fallback.
var cacheDefs *cache.CacheDefinitions

// SetCacheDefinitions installs the cache definitions.
func SetCacheDefinitions(defs *cache.CacheDefinitions) { cacheDefs = defs }

func init() {
	plugins.Register(DragonboneNecklacePlugin)
	plugins.Register(RingOfVisibilityPlugin)
	plugins.Register(MythicalCapePlugin)
	plugins.Register(BraceletOfClayPlugin)
	plugins.Register(GoblinMailPlugin)
	plugins.Register(RockCakePlugin)
	plugins.Register(AvasAccumulatorPlugin)
	plugins.Register(PhoenixNecklacePlugin)
	plugins.Register(BananaTreePlugin)
	plugins.Register(RottenTomatoCratePlugin)
	plugins.Register(PvpTutorialPlugin)
	plugins.Register(RisingSunInnPlugin)
	plugins.Register(SkullPreventionPlugin)
	plugins.Register(BountyHunterWeaponsPlugin)
	plugins.Register(DesertTreasureScoreboardsPlugin)
	plugins.Register(ClickTeleportPlugin)
	plugins.Register(ChargeFadePlugin)
	plugins.Register(TrainingSkeletonPlugin)
	plugins.Register(LeafyPalmTreePlugin)
	plugins.Register(SandPitsPlugin)
	plugins.Register(SpadePlugin)
	plugins.Register(AttackDummiesPlugin)
	plugins.Register(ZombiePiratesPlugin)
	plugins.Register(AncientRingsPlugin)
	plugins.Register(RingOfRecoilPlugin)
	plugins.Register(BaraekPlugin)
	plugins.Register(MartinThwaitPlugin)
	plugins.Register(RingOfLifePlugin)
	plugins.Register(SpellRuneSavingPlugin)
	plugins.Register(DevilsElementPlugin)
	plugins.Register(KillerwattPlugin)
	plugins.Register(CanifisCitizensPlugin)
	plugins.Register(CapeOfSkullsPlugin)
	plugins.Register(HarmonisedNightmareStaffPlugin)
	plugins.Register(VolcanicForgePlugin)
	plugins.Register(CrystalRecolourPlugin)
	plugins.Register(NeverKeptOnDeathPlugin)
	plugins.Register(QuestRewardDeathCoinsPlugin)
	plugins.Register(EternalTeleportCrystalPlugin)
	plugins.Register(AvernicDefenderPlugin)
	plugins.Register(ChroniclePlugin)
	plugins.Register(EmblemsPlugin)
	plugins.Register(EmptyContainersPlugin)
	plugins.Register(ChestsPlugin)
	plugins.Register(CaiquePlugin)
	plugins.Register(SwampBubblesPlugin)
	plugins.Register(TyssPlugin)
	plugins.Register(RuniteGolemPlugin)
	plugins.Register(BartendersPlugin)
	plugins.Register(SignpostsPlugin)
	plugins.Register(PlayerOnlineTimerPlugin)
	plugins.Register(MonsterInspectPlugin)
	plugins.Register(AggressionTogglePlugin)
	plugins.Register(SaveEventsPlugin)
	plugins.Register(RetributionPlugin)
	plugins.Register(PvpStatisticsPlugin)
	plugins.Register(ExactMoveCommandPlugin)
	plugins.Register(HeadbarColourCommandsPlugin)
	plugins.Register(TableItemsPlugin)
	plugins.Register(WysonPlugin)
	plugins.Register(WineOfZamorakPlugin)
	plugins.Register(DairyCowPlugin)
	plugins.Register(BerryBushesPlugin)
	plugins.Register(NoteExchangePlugin)
	plugins.Register(RejuvenationPoolPlugin)
	plugins.Register(PegasianBootsPlugin)
	plugins.Register(AvernicTreadsPlugin)
	plugins.Register(MithrilSeedsPlugin)
	plugins.Register(HoopSnakePlugin)
	plugins.Register(WeaponPoisonPlugin)
	plugins.Register(OrnateMaulHandlePlugin)
	plugins.Register(GiantsoulAmuletPlugin)
	plugins.Register(CrystalHalberdPlugin)
	plugins.Register(ArclightPlugin)
	plugins.Register(PennantPlugin)
	plugins.Register(SoulreaperAxePlugin)
	plugins.Register(MultiHitWeaponsPlugin)
	plugins.Register(AscensionCrossbowsPlugin)
	plugins.Register(TwistedBowPlugin)
	plugins.Register(KerisPlugin)
	plugins.Register(VoidEquipmentPlugin)
	plugins.Register(BurnsPlugin)
	plugins.Register(SlayersStaffPlugin)
	plugins.Register(IbansStaffPlugin)
	plugins.Register(BlightedSpellSacksPlugin)
	plugins.Register(GoadingPotionPlugin)
	plugins.Register(SurgePotionPlugin)
	plugins.Register(LunarCuresPlugin)
	plugins.Register(CamuletPlugin)
	plugins.Register(BottomlessMilkBucketPlugin)
	plugins.Register(PendantOfAtesPlugin)
	plugins.Register(MaxGearPlugin)
	plugins.Register(BrutusPlugin)
	plugins.Register(LakeMolchBoatyPlugin)
	plugins.Register(LadyOfTheWavesPlugin)
	plugins.Register(SilkMerchantPlugin)
	plugins.Register(MagicMushtreesPlugin)
	plugins.Register(ZahurPlugin)
	plugins.Register(BankDepositBoothPlugin)
	plugins.Register(ApothecaryPlugin)
	plugins.Register(AnimationStallsPlugin)
	plugins.Register(NaturesRecurvePlugin)
	plugins.Register(EclipseAtlatlPlugin)
	plugins.Register(FrostweaverPlugin)
	plugins.Register(VsHelmPlugin)
	plugins.Register(DrygoreBlowpipePlugin)
	plugins.Register(KingsBarragePlugin)
	plugins.Register(ChinchompasPlugin)
	plugins.Register(RingOfSufferingPlugin)
	plugins.Register(SalamandersPlugin)
	plugins.Register(SerpentineHelmPlugin)
	plugins.Register(RingOfEndurancePlugin)
	plugins.Register(AmuletOfBloodFuryPlugin)
	plugins.Register(GiantEggSacPlugin)
	plugins.Register(SulphurNaguaPlugin)
	plugins.Register(UndeadDruidsPlugin)
	plugins.Register(SkeletalWyvernPlugin)
	plugins.Register(WyrmsPlugin)
	plugins.Register(CamdozaalGolemsPlugin)
	plugins.Register(ShiloCartPlugin)
	plugins.Register(CountDraynorPlugin)
	plugins.Register(SirVyvinPlugin)
	plugins.Register(SirReniteePlugin)
	plugins.Register(PlayerHitSoundsPlugin)
	plugins.Register(PluginPerfCommandPlugin)
	plugins.Register(NpcRivalriesPlugin)
	plugins.Register(ForgottenFourRewardsPlugin)
	plugins.Register(AsyffPlugin)
	plugins.Register(LostPropertyPlugin)
	plugins.Register(BonecrusherPlugin)
	plugins.Register(AshSanctifierPlugin)
	plugins.Register(BladeOfSaeldorPlugin)
	plugins.Register(BowOfFaerdhinenPlugin)
	plugins.Register(AncientSceptrePlugin)
	plugins.Register(ShadowflameQuadrantPlugin)
	plugins.Register(FangOfTheHoundPlugin)
	plugins.Register(ChaosFanaticPlugin)
	plugins.Register(ElderChaosDruidPlugin)
	plugins.Register(DerangedArchaeologistPlugin)
	plugins.Register(ScenerySearchPlugin)
	plugins.Register(EscapeCrystalPlugin)
	plugins.Register(ChaosElementalPlugin)
	plugins.Register(CrazyArchaeologistPlugin)
	plugins.Register(ImbuedHeartPlugin)
	plugins.Register(AmuletOfChemistryPlugin)
	plugins.Register(BrimstoneRingPlugin)
	plugins.Register(EnchantedBoltsPlugin)
	plugins.Register(HomeTeleportsPlugin)
	plugins.Register(AltarsPlugin)
	plugins.Register(EventSchedulerPlugin)
	plugins.Register(SeasonalRaresPlugin)
	plugins.Register(DormantNpcsPlugin)
	plugins.Register(PatchyPlugin)
	plugins.Register(TindelMarchantPlugin)
	plugins.Register(EliteVoidKnightPlugin)
	plugins.Register(ItemStylesPlugin)
	plugins.Register(OpenableItemsPlugin)
	plugins.Register(OrnamentKitsPlugin)
	plugins.Register(SteelKeyRingPlugin)
	plugins.Register(MasterScrollBookPlugin)
	plugins.Register(TransformationRingsPlugin)
	plugins.Register(RingOfShadowsPlugin)
	plugins.Register(AncientRingCraftingPlugin)
	plugins.Register(CircletOfWaterPlugin)
	plugins.Register(ElementalTomesPlugin)
	plugins.Register(FerociousGlovesPlugin)
	plugins.Register(BoltPouchPlugin)
	plugins.Register(VenatorBowPlugin)
	plugins.Register(ToxicStaffOfTheDeadPlugin)
	plugins.Register(SanguinestiStaffPlugin)
	plugins.Register(WarpedSceptrePlugin)
	plugins.Register(ZoryasTomePlugin)
	plugins.Register(MultiCombatApiPlugin)
	plugins.Register(GameUpdatePlugin)
	plugins.Register(FishingCranePlugin)
	plugins.Register(HolidayRewardsPlugin)
	plugins.Register(TonalzticsOfRalosPlugin)
	plugins.Register(GeDecantersPlugin)
	plugins.Register(BarnabyFerryPlugin)
	plugins.Register(PharaohsSceptrePlugin)
	plugins.Register(ArcheryCompetitionPlugin)
	plugins.Register(HolidayToysPlugin)
	plugins.Register(ElvargPlugin)
	plugins.Register(WebweaverBowPlugin)
	plugins.Register(TumekensShadowPlugin)
	plugins.Register(RevenantWeaponsPlugin)
	plugins.Register(ObligatorPlugin)
	plugins.Register(LithicSceptrePlugin)
	plugins.Register(EyeOfAyakPlugin)
	plugins.Register(RingOfElementsPlugin)
	plugins.Register(DragonfireShieldPlugin)
	plugins.Register(AccursedSceptrePlugin)
	plugins.Register(GiantMolePlugin)
	plugins.Register(TridentPlugin)
	plugins.Register(LeversPlugin)
	plugins.Register(MusicPlugin)
	plugins.Register(MakeOverMagePlugin)
	plugins.Register(GolemCraftingPlugin)
	plugins.Register(DisplayNamePlugin)
	plugins.Register(PlayerCommandsPlugin)
	plugins.Register(MakeoverPlugin)
	plugins.Register(BondsPlugin)
	plugins.Register(HardcoreWorldPlugin)
	plugins.Register(IronmanPlugin)
	plugins.Register(CreatureCreationPlugin)
	plugins.Register(TzhaarFightPitsPlugin)
	plugins.Register(DemonicGorillasPlugin)
	plugins.Register(IntelligenceGatheringPlugin)
	plugins.Register(StealingArtefactsPlugin)
	plugins.Register(KalphiteQueenPlugin)
	plugins.Register(CanoesPlugin)
	plugins.Register(LocTeleportsPlugin)
	plugins.Register(GnomeRestaurantPlugin)
	plugins.Register(FerriesPlugin)
	plugins.Register(CrystalSingingPlugin)
	plugins.Register(CrystalArmourPlugin)
	plugins.Register(RatBoneWeaponsPlugin)
	plugins.Register(KeyChestsPlugin)
	plugins.Register(DizanasQuiverPlugin)
	plugins.Register(ScytheOfViturPlugin)
	plugins.Register(ShadesOfMorttonPlugin)
	plugins.Register(CorporealBeastPlugin)
	plugins.Register(TzhaarFightCavesPlugin)
	plugins.Register(DagannothKingsPlugin)
	plugins.Register(WildernessChestsPlugin)
	plugins.Register(PartyRoomPlugin)
	plugins.Register(ThermonuclearSmokeDevilPlugin)
	plugins.Register(ShellbaneGryphonPlugin)
	plugins.Register(RevenantsPlugin)
	plugins.Register(TheMessPlugin)
	plugins.Register(SarachnisPlugin)
	plugins.Register(AdventurePathsPlugin)
	plugins.Register(ImpetuousImpulsesPlugin)
	plugins.Register(TroubleBrewingPlugin)
	plugins.Register(SkotizoPlugin)
	plugins.Register(BalloonTransportPlugin)
	plugins.Register(TzHaarKetRakPlugin)
	plugins.Register(MadAngelPlugin)
	plugins.Register(RunePouchPlugin)
	plugins.Register(GrotesqueGuardiansPlugin)
	plugins.Register(TormentedDemonsPlugin)
	plugins.Register(KrakenPlugin)
	plugins.Register(LeviathanPlugin)
	plugins.Register(EquipmentEffectsPlugin)
	plugins.Register(GnomeBallPlugin)
	plugins.Register(GravestonesPlugin)
	plugins.Register(StrangePlantPlugin)
	plugins.Register(DrJekyllPlugin)
	plugins.Register(SorceresssGardenPlugin)
	plugins.Register(FishingTrawlerPlugin)
	plugins.Register(AlchemicalHydraPlugin)
	plugins.Register(ZalcanoPlugin)
	plugins.Register(NpcDialoguesPlugin)
	plugins.Register(PvpModePlugin)
	plugins.Register(AmoxliatlPlugin)
	plugins.Register(OstenPlugin)
	plugins.Register(PyramidPlunderPlugin)
	plugins.Register(VolcanicMinePlugin)
	plugins.Register(VardorvisPlugin)
	plugins.Register(RoguesDenPlugin)
	plugins.Register(MageTrainingArenaPlugin)
	plugins.Register(ScurriusPlugin)
	plugins.Register(ZulrahPlugin)
	plugins.Register(TaiBwoWannaiCleanupPlugin)
	plugins.Register(DukeSucellusPlugin)
	plugins.Register(InfernoPlugin)
	plugins.Register(AbyssalSirePlugin)
	plugins.Register(KillStreaksPlugin)
	plugins.Register(TempleTrekkingPlugin)
	plugins.Register(BrimhavenAgilityArenaPlugin)
	plugins.Register(WhispererPlugin)
	plugins.Register(PhantomMuspahPlugin)
	plugins.Register(QuetzalsPlugin)
	plugins.Register(DiaryRewardsPlugin)
	plugins.Register(ArceuusLibraryPlugin)
	plugins.Register(MasteringMixologyPlugin)
	plugins.Register(VorkathPlugin)
	plugins.Register(GemstoneCrabPlugin)
	plugins.Register(BarbarianAssaultPlugin)
	plugins.Register(YamaPlugin)
	plugins.Register(WildernessBossesPlugin)
	plugins.Register(HueycoatlPlugin)
	plugins.Register(AraxxorPlugin)
	plugins.Register(RoyalTitansPlugin)
	plugins.Register(HallowedSepulchrePlugin)
	plugins.Register(StorageItemsPlugin)
	plugins.Register(NightmarePlugin)
	plugins.Register(TemporossPlugin)
	plugins.Register(DoomOfMokhaiotlPlugin)
	plugins.Register(ChuggingBarrelPlugin)
	plugins.Register(GauntletPlugin)
	plugins.Register(PetsPlugin)
	plugins.Register(SaveHistoryPlugin)
	plugins.Register(KeldagrimMinecartsPlugin)
	plugins.Register(ManagingMiscellaniaPlugin)
	plugins.Register(BirthdayAnniversaryPlugin)
	plugins.Register(EasterEventsPlugin)
	plugins.Register(GoblinBookPlugin)
	plugins.Register(LovakengjMinecartsPlugin)
	plugins.Register(TutorsPlugin)
	plugins.Register(HalloweenEventsPlugin)
	plugins.Register(ColosseumPlugin)
	plugins.Register(KourendTravelItemsPlugin)
	plugins.Register(ChristmasDinnerPlugin)
	plugins.Register(ChampionsChallengePlugin)
	plugins.Register(GiantsFoundryPlugin)
	plugins.Register(ReadingBooksPlugin)
	plugins.Register(LootKeysPlugin)
	plugins.Register(LootingBagPlugin)
	plugins.Register(BlastFurnacePlugin)
	plugins.Register(NightmareZonePlugin)
	plugins.Register(MimicPlugin)
	plugins.Register(CamdozaalPlugin)
	plugins.Register(RogueTraderPlugin)
	plugins.Register(NexPlugin)
	plugins.Register(ForestryPlugin)
	plugins.Register(BarbarianTrainingPlugin)
	plugins.Register(BountyHunterPlugin)
	plugins.Register(ClanWarsPlugin)
	plugins.Register(ClansPlugin)
	plugins.Register(ForestryMembersPlugin)
	plugins.Register(OfflineQuestHelperPlugin)
	plugins.Register(RandomEventsPlugin)
	plugins.Register(SpecialAttacksPlugin)
	plugins.Register(ChambersOfXericPlugin)
	plugins.Register(FracturedArchivePlugin)
	plugins.Register(GuardiansOfTheRiftPlugin)
	plugins.Register(TheatreOfBloodPlugin)
	plugins.Register(TombsOfAmascutPlugin)
	plugins.Register(MaggotKingPlugin)
	plugins.Register(MoonsOfPerilPlugin)
	plugins.Register(WintertodtPlugin)
	plugins.Register(LastManStandingPlugin)
	plugins.Register(LeagueModePlugin)
	plugins.Register(SoulWarsPlugin)
	plugins.Register(FreeToPlayPlugin)
	plugins.Register(CharactersPlugin)
	plugins.Register(CrossFloorPlugin)
	plugins.Register(VoiceChatPlugin)
	plugins.Register(FreeMovementPlugin)
	plugins.Register(ElementalSpellsPlugin)
	plugins.Register(AutosavePlugin)
	plugins.Register(JsonPlayerPersistencePlugin)
	plugins.Register(SqlitePlayerPersistencePlugin)
	plugins.Register(IndexedDbPlayerPersistencePlugin)
	plugins.Register(NpcSpawnsPlugin)
	plugins.Register(ItemDefinitionLoaderPlugin)
	plugins.Register(DefinitionArchivesPlugin)
	plugins.Register(CacheEditorCatalogPlugin)
	plugins.Register(CacheEditorAuthoringPlugin)
	plugins.Register(EditModeApiPlugin)
	plugins.Register(ProceduralRegionStreamPlugin)
}

func wornID(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(slot).ID()
}

// --- DragonboneNecklace ------------------------------------------

const dragonboneNecklaceID = 22111 // DRAGONBONE_NECKLACE

var DragonboneNecklacePlugin = plugins.Plugin{
	Name:        "DragonboneNecklace",
	Description: "Dragonbone necklace: while worn, burying or crushing bones restores Prayer points.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DragonboneNecklace", api)
		api.OnCustomEvent(prayer.BoneRestoreEventName, boneRestore)
	},
}

// boneRestore is upstream boneRestore: a worn necklace gives
// back the bone's Prayer restore (never less than another
// subscriber already granted, e.g. Catacombs of Kourend).
func boneRestore(payload any) {
	event, ok := payload.(*prayer.BoneRestoreRequest)
	if !ok || event == nil {
		return
	}
	if wornID(event.Player, game.AmuletSlot) != dragonboneNecklaceID {
		return
	}
	if event.Points > event.Restore {
		event.Restore = event.Points
	}
}

// --- RingOfVisibility --------------------------------------------

const (
	ringOfVisibilityID    = 4657  // RING_OF_VISIBILITY
	ringOfShadowsID       = 28327 // RING_OF_SHADOWS
	ringOfShadowsUncharge = 28329 // RING_OF_SHADOWS_UNCHARGED_
	shadowRealmVarbit     = "shadow_realm_visibility"
)

var RingOfVisibilityPlugin = plugins.Plugin{
	Name:        "RingOfVisibility",
	Description: "Lets a worn ring of visibility or ring of shadows reveal the shadow realm's hidden NPCs and objects by setting the shadow realm varbit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfVisibility", api)
		api.OnCustomEvent("equipment:changed", syncVisibility)
		api.OnCustomEvent("player:bootstrap-complete", syncVisibility)
	},
}

// visibilityValue is upstream visibility: 1 for the ring of
// visibility, 2 for the ring of shadows (charged or not), 0
// otherwise.
func visibilityValue(p *game.Player) int {
	switch wornID(p, game.RingSlot) {
	case ringOfVisibilityID:
		return 1
	case ringOfShadowsID, ringOfShadowsUncharge:
		return 2
	}
	return 0
}

type varbitReader interface{ GetVarbit(id int) int }
type varbitSender interface{ SendVarbit(id, value int) }

func playerOf(payload any) *game.Player {
	switch event := payload.(type) {
	case *game.EquipmentChangedEvent:
		if event != nil {
			return event.Player
		}
	case *game.Player:
		return event
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	}
	return nil
}

// syncVisibility is upstream sync: send the varbit when it
// changes. No cache (or unknown gameval) leaves it unsent,
// as upstream.
func syncVisibility(payload any) {
	p := playerOf(payload)
	if p == nil || p.Session == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(shadowRealmVarbit)
	if err != nil || !ok {
		return
	}
	value := visibilityValue(p)
	if reader, ok := p.Session.(varbitReader); ok && reader.GetVarbit(id) == value {
		return
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

// --- MythicalCape -------------------------------------------------

var mythsGuildTile = game.Location{X: 2458, Y: 2850, Z: 0}

var MythicalCapePlugin = plugins.Plugin{
	Name:        "MythicalCape",
	Description: "Lets the mythical cape teleport the player to the Myths' Guild from the inventory or worn, with no charges, as does the Mythical max cape.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MythicalCape", api)
		for _, name := range []string{"Mythical cape", "Mythical max cape"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Teleport": mythicalTeleport,
			}, nil)
		}
		api.OnCustomEvent("adminpanel:teleport-destinations", describeMythicalTeleport)
	},
}

// mythicalTeleport is upstream teleport: standard checks and
// confirm flow, Wilderness level 20 cap, no charges.
func mythicalTeleport(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !game.CheckTeleportReqs(p, mythsGuildTile, 20, "") {
		return true
	}
	game.ConfirmTeleport(p, mythsGuildTile, func(*game.Item) {
		game.Teleport(p, mythsGuildTile, game.TeleportTypeNormal, nil, nil)
	}, 20, game.TeleportConfirmOptions{Item: event.ItemID})
	return true
}

func describeMythicalTeleport(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	request["list"] = append(list, map[string]any{
		"path": []string{"Items", "Mythical cape"},
		"key":  "myths-guild",
		"name": "Myths' Guild",
		"tile": [3]int{mythsGuildTile.X, mythsGuildTile.Y, mythsGuildTile.Z},
	})
}

// --- BraceletOfClay -----------------------------------------------

const (
	braceletOfClayID = 11074 // BRACELET_OF_CLAY
	clayID           = 434   // CLAY
	softClayID       = 1761  // SOFT_CLAY
	braceletCharges  = "bracelet-of-clay:charges"
	braceletMax      = 28
)

var BraceletOfClayPlugin = plugins.Plugin{
	Name:        "BraceletOfClay",
	Description: "Bracelet of clay: softens mined clay and gives two soft clay per success at the soft clay rocks, crumbling after 28 uses.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BraceletOfClay", api)
		api.PersistAttribute(braceletCharges, braceletMax)
		api.OnCustomEvent("mining:ore-yield", braceletOreYield)
	},
}

func chargesLeft(p *game.Player) int {
	if p == nil {
		return braceletMax
	}
	switch v := p.GetAttribute(braceletCharges).(type) {
	case int:
		if v < 0 {
			return 0
		}
		if v > braceletMax {
			return braceletMax
		}
		return v
	case float64:
		return chargesLeftInt(int(v))
	}
	return braceletMax
}

func chargesLeftInt(v int) int {
	if v < 0 {
		return 0
	}
	if v > braceletMax {
		return braceletMax
	}
	return v
}

func spendBraceletCharge(p *game.Player) {
	left := chargesLeft(p) - 1
	if left > 0 {
		p.SetAttribute(braceletCharges, left)
		return
	}
	p.SetAttribute(braceletCharges, braceletMax)
	if p.Equipment() != nil {
		p.Equipment().Set(game.HandsSlot, game.NewItem(-1, 0))
		p.Equipment().RefreshItems()
	}
	p.SendMessage("Your bracelet of clay crumbles to dust.")
}

// braceletOreYield is upstream oreYield: clay mined as soft
// clay; soft clay rocks give one more. The charge spends
// only once the ore is really kept (the Spend callback).
func braceletOreYield(payload any) {
	event, ok := payload.(*mining.OreYieldEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if wornID(event.Player, game.HandsSlot) != braceletOfClayID {
		return
	}
	switch {
	case event.OreID == clayID:
		event.OreID = softClayID
	case event.OreID == softClayID && event.Rock == "Soft clay rocks":
		event.Amount++
	default:
		return
	}
	p := event.Player
	event.Spend = func() { spendBraceletCharge(p) }
}

// --- GoblinMail ---------------------------------------------------

// Goblin mail ids (ItemIdentifiers, transcribed): orange,
// blue, plain, red, black, yellow, green, purple, pink,
// white. Upstream matches by name pattern; the id set is the
// same items.
var goblinMailIDs = map[int]bool{
	286: true, 287: true, 288: true, 289: true,
	9054: true, 9055: true, 9056: true, 9057: true,
	9058: true, 9059: true, 26567: true, 26568: true,
}

const goblinFormVarbit = 13612 // lotg_player_is_a_goblin

var GoblinMailPlugin = plugins.Plugin{
	Name:        "GoblinMail",
	Description: "Stops goblin mail being worn unless the player is in the Land of the Goblins goblin form, and unequips it if they stop being one.",
	Register: func(api *plugins.Api) {
		instance.remember("GoblinMail", api)
		api.OnCanEquip(canWearGoblinMail)
		api.OnCustomEvent("player:bootstrap-complete", repairGoblinMail)
		api.OnCustomEvent("equipment:changed", repairGoblinMail)
		api.OnCustomEvent("goblin-form:ended", repairGoblinMail)
	},
}

func inGoblinForm(p *game.Player) bool {
	if p == nil || p.Session == nil {
		return false
	}
	reader, ok := p.Session.(varbitReader)
	return ok && reader.GetVarbit(goblinFormVarbit) == 1
}

func canWearGoblinMail(event *plugins.CanEquipEvent) {
	if event == nil || !goblinMailIDs[event.Item.ID()] {
		return
	}
	if inGoblinForm(event.Player) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	event.Player.SendMessage("This armour is too small for you. It was made for a goblin.")
}

// repairGoblinMail is upstream repairHumanGoblinMail: worn
// mail comes off when the player is not a goblin, unless the
// inventory has no room (never destroy or drop it).
func repairGoblinMail(payload any) {
	p := playerOf(payload)
	if p == nil || inGoblinForm(p) {
		return
	}
	if !goblinMailIDs[wornID(p, game.BodySlot)] {
		return
	}
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("Make an inventory space to remove the goblin mail; it is too small for you.")
		return
	}
	listeners.Unequip(p, game.BodySlot)
}
