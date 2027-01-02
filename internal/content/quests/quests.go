// Package quests is the quest system: the runtime
// (QuestRuntime.js + QuestList.QuestRuntime.js +
// Quests.plugin.js registration mechanics), the ::quest
// admin command, and the ported quests — Doric's Quest
// first; sixty-eight registered in phase 87 batch 3
// (sixty-seven completable + Learning the Ropes inert until
// Tutorial Island exists). The runtime answers the
// three quest queries (quest:is-complete / is-started
// / get-stage) for
// registered quests; unported quests stay unanswered and
// fail closed at their readers, exactly as upstream with
// the quest plugin absent.
//
// Residuals (gap 51): SideJournalDefaults (the side
// journal tab mounting) is unported, so the quest tab
// does not open 399 in real play yet — the runtime sends
// login varps + header stats, refreshes flags on stage
// change, and answers row actions at packet level.
// The startDialogue step runner, Chathead Animations,
// and the quest-gated Equipment/Shops gates are
// deferred; diaries stay closed (Tan Leather keeps
// refusing). Books (392 + indexed 680) landed phase 78.
package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// shared is the instance behind Plugin; the Set*
// installers operate on it.
var shared = newRuntime()

func init() {
	plugins.Register(Plugin)
	// QuestCape (phase 92) registers beside Quests, as
	// upstream's quests/ directory holds both plugins.
	plugins.Register(QuestCapePlugin)
}

// SetMetadata installs the cache quest table. cmd/server
// calls it before hub Load; nil reads as an empty table
// (header totals zero, no list flags — the TS no-cache
// reading).
func SetMetadata(m *Metadata) { shared.metadata = m }

// MetadataInstalled returns the installed metadata (for
// tests).
func MetadataInstalled() *Metadata { return shared.metadata }

// SetWorldSeams installs the world seams: the online NPC
// list (the Doric animation scan) and the task-manager
// fallback. cmd/server calls it at world build.
func SetWorldSeams(npcs func() []*game.NPC, tasks *game.TaskManager) {
	shared.npcsFunc = npcs
	shared.tasks = tasks
}

// SetNpcNameResolver installs the NPC definition name
// resolver (startTranscript's definition name).
// cmd/server calls it after the definition load.
func SetNpcNameResolver(fn func(id int, p *game.Player) string) {
	shared.npcName = fn
}

// SetTranscriptRecord installs the transcript page
// reader (loadTranscripts(api)[page]). cmd/server calls
// it with the dialogue playback's record lookup; nil
// reads as no page (Goblin Diplomacy's mid-quest menu
// then falls back to the armour variant alone).
func SetTranscriptRecord(fn func(page string) *definition.TranscriptRecord) {
	shared.transcripts = fn
}

// SetGamevalResolver installs the cache gameval
// name-to-id resolver (CacheDefinitions.getNpcId and
// friends; kind "npc"/"loc"/"seq"/"varbit"/"varp").
// cmd/server calls it with the cache definitions.
func SetGamevalResolver(fn func(kind, name string) (int, bool)) {
	shared.gamevals = fn
}

// SetMembersWorld installs the members-world flag
// (WorldDefinition.isMembersWorld()). cmd/server calls
// it before hub Load with the world definition's flag;
// it defaults true (the TS no-world fixture path).
func SetMembersWorld(members bool) {
	shared.membersWorld = members
}

// SetClippingSource installs the tile clipping reader
// (RegionManager.getClipping). cmd/server calls it at
// world build; nil reads every tile as open.
func SetClippingSource(fn func(x, y, z int) int32) {
	shared.clipping = fn
}

// Plugin is the registered Quests plugin value.
var Plugin = shared.plugin()

func (rt *runtime) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Quests",
		Description: "The quest runtime and the ported quests: stages, quest points, the side-journal quest list, journals and completion scrolls. Doric's Quest, Cook's Assistant, Witch's Potion, Druidic Ritual, Rune Mysteries, Sheep Shearer, Vampyre Slayer, The Knight's Sword, Imp Catcher, Goblin Diplomacy, X Marks the Spot, Prince Ali Rescue, The Restless Ghost, Romeo & Juliet, Black Knights' Fortress, Ernest the Chicken, Pirate's Treasure, The Ides of Milk, The Corsair Curse, Demon Slayer, Misthalin Mystery, Dragon Slayer I, Below Ice Mountain, Tree Gnome Village, The Grand Tree, Monkey Madness I, Lost City, Priest in Peril, Waterfall Quest, The Dig Site, Temple of Ikov, Death Plateau, Troll Stronghold, The Tourist Trap, Desert Treasure I, Dwarf Cannon, Jungle Potion, Monk's Friend, Elemental Workshop I, Gertrude's Cat, Fishing Contest, Alfred Grimhand's Barcrawl, Horror from the Deep, Enter the Abyss, Merlin's Crystal, Nature Spirit, Plague City, Biohazard, In Search of the Myreque, Shilo Village, Heroes' Quest, Scorpion Catcher, The Fremennik Trials, Murder Mystery, Family Crest, Fight Arena, Clock Tower, Tribal Totem, In Aid of the Myreque, Recruitment Drive, The Lost Tribe, Wanted!, Witch's House, Holy Grail, Sea Slug, Rag and Bone Man I, Client of Kourend, The Queen of Thieves, The Tale of the Righteous, The Depths of Despair, The Garden of Death, Tears of Guthix, Sheep Herder, Hazeel Cult, Observatory Quest, Big Chompy Bird Hunting, Bear Your Soul, Skippy and the Mogres, Rag and Bone Man II, Vale Totems, Troll Romance, Devious Minds, In Search of Knowledge, The Ascent of Arceuus, Sleeping Giants, Eadgar's Ruse, Curse of the Empty Lord, His Faithful Servants, The Golem, Daddy's Home, The Forsaken Tower, Hand in the Sand, Creature of Fenkenstrain, Getting Ahead, A Porcine of Interest, Bone Voyage, The Eyes of Glouphrie, Shadows of Custodia, Between a Rock..., Fairytale I - Growing Pains, Enlightened Journey, Children of the Sun, Haunted Mine, Olaf's Quest, Mountain Daughter, Eagles' Peak, A Night at the Theatre, At First Light, Ribbiting Tale, Meat and Greet, Tai Bwo Wannai Trio, My Arm's Big Adventure, Fairytale II - Cure a Queen, Rum Deal, Ghosts Ahoy, What Lies Below, A Ruff Situation, Elemental Workshop II, Spirits of the Elid, Scrambled!, Zogre Flesh Eaters, Grim Tales, Throne of Miscellania, Ethically Acquired Antiquities, Making Friends with My Arm, Making History, Family Pest, The Frozen Door, Prying Times, Current Affairs, Tower of Life, The Slug Menace, A Soul's Bane, Animal Magnetism, The Writing's on the Wall, Shades of Mort'ton, Twilight's Promise, Death to the Dorgeshuun, Royal Trouble, Icthlarin's Little Helper, Enakhra's Lament, Garden of Tranquillity, Cold War, Watchtower, Pandemonium, The Feud, Darkness of Hallowvale, Hopespear's Will, Mudfoot's Big Adventure, Roving Elves, Mourning's End Part II, The Heart of Darkness, Regicide, Curse of Arrav, Contact!, Dream Mentor, A Tail of Two Cats, The Red Reef, Swan Song, Ratcatchers, King's Ransom, Mourning's End Part I, Troubled Tortugans, Another Slice of H.A.M., Defender of Varrock, Forgettable Tale of a Drunken Dwarf, While Guthix Sleeps, The Great Brain Robbery, Fallen From Grace, Underground Pass, A Taste of Hope, The Fremennik Isles, One Small Favour, The Path of Glouphrie, Death on the Isle, The Giant Dwarf, Crab Quest, Land of the Goblins, Perilous Moons, Legends' Quest, Beneath Cursed Sands, Monkey Madness II, Secrets of the North, Cabin Fever, The Fremennik Exiles, Lunar Diplomacy, A Kingdom Divided, Dragon Slayer II, The Final Dawn, Shadow of the Storm, Temple of the Eye, Recipe for Disaster, Sins of the Father, Song of the Elves, The Blood Moon Rises, Desert Treasure II and Shield of Arrav are ported, and Learning the Ropes is registered inert until Tutorial Island exists; all upstream quests are registered.",
		Register: func(api *plugins.Api) {
			rt.api = api
			rt.emit = api.EmitCustomEvent
			rt.register(api)
		},
	}
}

// register wires the widgets, the quests, and the admin
// command (Quests.plugin.js register, in its order:
// widgets first so the login hold precedes every quest's
// own login hook, then the quests). Attach-only.
func (rt *runtime) register(api *plugins.Api) {
	rt.registerWidgets(api)
	registerDorics(rt, api)
	registerCooks(rt, api)
	registerWitchs(rt, api)
	registerDruidic(rt, api)
	registerRuneMysteries(rt, api)
	registerSheepShearer(rt, api)
	registerVampyreSlayer(rt, api)
	registerKnightsSword(rt, api)
	registerLearningTheRopes(rt, api)
	registerImpCatcher(rt, api)
	registerGoblinDiplomacy(rt, api)
	registerXMarksTheSpot(rt, api)
	registerPrinceAliRescue(rt, api)
	registerRestlessGhost(rt, api)
	registerRomeoAndJuliet(rt, api)
	registerBlackKnightsFortress(rt, api)
	registerErnestTheChicken(rt, api)
	registerPiratesTreasure(rt, api)
	registerIdesOfMilk(rt, api)
	registerCorsairCurse(rt, api)
	registerDemonSlayer(rt, api)
	registerMisthalinMystery(rt, api)
	registerDragonSlayer(rt, api)
	registerBelowIceMountain(rt, api)
	registerTreeGnomeVillage(rt, api)
	registerGrandTree(rt, api)
	registerMonkeyMadness(rt, api)
	registerLostCity(rt, api)
	registerPriestInPeril(rt, api)
	registerWaterfallQuest(rt, api)
	registerDigSite(rt, api)
	registerTempleOfIkov(rt, api)
	registerDeathPlateau(rt, api)
	registerTrollStronghold(rt, api)
	registerTouristTrap(rt, api)
	registerDesertTreasure(rt, api)
	registerDwarfCannon(rt, api)
	registerJunglePotion(rt, api)
	registerMonksFriend(rt, api)
	registerElementalWorkshopI(rt, api)
	registerGertrudesCat(rt, api)
	registerFishingContest(rt, api)
	registerBarcrawl(rt, api)
	registerHorrorFromTheDeep(rt, api)
	registerEnterTheAbyss(rt, api)
	// Holy Grail registers before Merlin's Crystal, as
	// upstream (alphabetical): the two share Arthur,
	// Merlin and the knights, and Holy Grail defers to
	// Merlin's Crystal while that is incomplete.
	registerHolyGrail(rt, api)
	registerMerlinsCrystal(rt, api)
	registerNatureSpirit(rt, api)
	registerPlagueCity(rt, api)
	registerBiohazard(rt, api)
	registerInSearchOfTheMyreque(rt, api)
	registerShiloVillage(rt, api)
	registerHeroesQuest(rt, api)
	registerScorpionCatcher(rt, api)
	registerFremennikTrials(rt, api)
	registerMurderMystery(rt, api)
	// Family Pest registers before Family Crest, as
	// upstream: dialogue variant hooks are first-answer.
	registerFamilyPest(rt, api)
	registerFamilyCrest(rt, api)
	registerFightArena(rt, api)
	registerClockTower(rt, api)
	registerTribalTotem(rt, api)
	registerInAidOfTheMyreque(rt, api)
	registerRecruitmentDrive(rt, api)
	registerLostTribe(rt, api)
	registerWanted(rt, api)
	registerWitchsHouse(rt, api)
	registerSeaSlug(rt, api)
	registerRagAndBoneManI(rt, api)
	registerClientOfKourend(rt, api)
	registerQueenOfThieves(rt, api)
	registerTaleOfTheRighteous(rt, api)
	registerDepthsOfDespair(rt, api)
	registerGardenOfDeath(rt, api)
	registerTearsOfGuthix(rt, api)
	registerSheepHerder(rt, api)
	registerHazeelCult(rt, api)
	registerObservatoryQuest(rt, api)
	registerBigChompyBirdHunting(rt, api)
	registerBearYourSoul(rt, api)
	registerSkippyAndTheMogres(rt, api)
	registerRagAndBoneManII(rt, api)
	registerValeTotems(rt, api)
	registerTrollRomance(rt, api)
	registerDeviousMinds(rt, api)
	registerInSearchOfKnowledge(rt, api)
	registerAscentOfArceuus(rt, api)
	registerSleepingGiants(rt, api)
	registerEadgarsRuse(rt, api)
	registerCurseOfTheEmptyLord(rt, api)
	registerHisFaithfulServants(rt, api)
	// Shadow of the Storm registers before The Golem, as
	// upstream (alphabetical): its golem Talk-to claim and
	// variant selector must win.
	registerShadowOfTheStorm(rt, api)
	registerTheGolem(rt, api)
	registerDaddysHome(rt, api)
	registerForsakenTower(rt, api)
	registerHandInTheSand(rt, api)
	registerCreatureOfFenkenstrain(rt, api)
	registerGettingAhead(rt, api)
	registerPorcineOfInterest(rt, api)
	registerBoneVoyage(rt, api)
	registerEyesOfGlouphrie(rt, api)
	registerShadowsOfCustodia(rt, api)
	registerBetweenARock(rt, api)
	registerFairytaleI(rt, api)
	registerEnlightenedJourney(rt, api)
	registerChildrenOfTheSun(rt, api)
	registerHauntedMine(rt, api)
	registerOlafsQuest(rt, api)
	registerMountainDaughter(rt, api)
	registerEaglesPeak(rt, api)
	registerANightAtTheTheatre(rt, api)
	registerAtFirstLight(rt, api)
	registerRibbitingTale(rt, api)
	registerMeatAndGreet(rt, api)
	registerTaiBwoWannaiTrio(rt, api)
	registerMyArmsBigAdventure(rt, api)
	registerFairytaleII(rt, api)
	registerRumDeal(rt, api)
	registerGhostsAhoy(rt, api)
	registerWhatLiesBelow(rt, api)
	registerARuffSituation(rt, api)
	registerElementalWorkshopII(rt, api)
	registerSpiritsOfTheElid(rt, api)
	registerScrambled(rt, api)
	registerZogreFleshEaters(rt, api)
	registerGrimTales(rt, api)
	registerThroneOfMiscellania(rt, api)
	registerEthicallyAcquiredAntiquities(rt, api)
	registerMakingFriendsWithMyArm(rt, api)
	registerMakingHistory(rt, api)
	registerFrozenDoor(rt, api)
	registerPryingTimes(rt, api)
	registerCurrentAffairs(rt, api)
	registerTowerOfLife(rt, api)
	registerSlugMenace(rt, api)
	registerSoulsBane(rt, api)
	registerAnimalMagnetism(rt, api)
	registerWritingsOnTheWall(rt, api)
	registerShadesOfMortton(rt, api)
	registerTwilightsPromise(rt, api)
	registerDeathToTheDorgeshuun(rt, api)
	registerRoyalTrouble(rt, api)
	registerIcthlarinsLittleHelper(rt, api)
	registerEnakhrasLament(rt, api)
	registerGardenOfTranquillity(rt, api)
	registerColdWar(rt, api)
	registerWatchtower(rt, api)
	registerPandemonium(rt, api)
	registerTheFeud(rt, api)
	registerDarknessOfHallowvale(rt, api)
	registerHopespearsWill(rt, api)
	registerMudfootsBigAdventure(rt, api)
	registerRovingElves(rt, api)
	registerMourningsEndPartII(rt, api)
	registerTheHeartOfDarkness(rt, api)
	registerRegicide(rt, api)
	registerCurseOfArrav(rt, api)
	registerContact(rt, api)
	registerDreamMentor(rt, api)
	registerTailOfTwoCats(rt, api)
	registerRedReef(rt, api)
	registerSwanSong(rt, api)
	registerRatcatchers(rt, api)
	registerKingsRansom(rt, api)
	registerMourningsEndPartI(rt, api)
	registerTroubledTortugans(rt, api)
	registerAnotherSliceOfHAM(rt, api)
	registerDefenderOfVarrock(rt, api)
	registerForgettableTale(rt, api)
	registerWhileGuthixSleeps(rt, api)
	registerGreatBrainRobbery(rt, api)
	registerFallenFromGrace(rt, api)
	registerUndergroundPass(rt, api)
	registerTasteOfHope(rt, api)
	registerTheFremennikIsles(rt, api)
	registerOneSmallFavour(rt, api)
	registerPathOfGlouphrie(rt, api)
	registerDeathOnTheIsle(rt, api)
	registerGiantDwarf(rt, api)
	registerCrabQuest(rt, api)
	registerLandOfTheGoblins(rt, api)
	registerPerilousMoons(rt, api)
	registerLegendsQuest(rt, api)
	registerBeneathCursedSands(rt, api)
	registerMonkeyMadnessII(rt, api)
	registerSecretsOfTheNorth(rt, api)
	registerCabinFever(rt, api)
	registerFremennikExiles(rt, api)
	registerLunarDiplomacy(rt, api)
	registerAKingdomDivided(rt, api)
	registerDragonSlayerII(rt, api)
	registerTheFinalDawn(rt, api)
	registerTempleOfTheEye(rt, api)
	registerRecipeForDisaster(rt, api)
	registerSinsOfTheFather(rt, api)
	registerSongOfTheElves(rt, api)
	registerTheBloodMoonRises(rt, api)
	registerDesertTreasureII(rt, api)
	rt.registerEquipmentGate(api)
	// Shield of Arrav registers last among the
	// Varrock-sharing quests, as upstream.
	registerShieldOfArrav(rt, api)
	rt.registerScoreboard242(api)
	api.RegisterCommand("quest", rt.questCommand, game.RightsAdministrator,
		"Show or set a quest's progress: ::quest <name> [complete|reset|<stage>]")
}

// registerWidgets wires the runtime's widget hooks
// (registerQuestWidgets; books first, as upstream).
func (rt *runtime) registerWidgets(api *plugins.Api) {
	rt.registerBooks(api)
	api.OnInterfaceActionButton([]int{questListEntryUID}, rt.questListAction)
	api.OnInterfaceActionButton([]int{
		(journalGroup << 16) | journalCloseChild,
		(journalGroup << 16) | journalSwitchChild,
	}, rt.closeFloater)
	api.OnInterfaceActionButton([]int{(overviewGroup << 16) | 9}, rt.closeFloater)
	api.OnInterfaceActionButton([]int{(overviewGroup << 16) | 7}, rt.showStartOnMap)
	api.OnInterfaceActionButton([]int{(completedGroup << 16) | completedCloseChild}, rt.closeScroll)
	api.OnCustomEvent("quest:list-refresh", rt.listRefresh)
	api.OnPlayerLevelUp(rt.refreshQuestRequirements)
	api.OnCustomEvent("quest:is-complete", rt.answerIsComplete)
	api.OnCustomEvent("quest:is-started", rt.answerIsStarted)
	api.OnCustomEvent("quest:get-stage", rt.answerGetStage)
	api.OnCustomEvent("npc-dialogue:shop", rt.pickQuestShopVersion)
	api.OnPlayerLogin(rt.holdLoginQuestList)
	api.OnCustomEvent("player:bootstrap-complete", rt.sendLoginQuestList)
	api.OnPlayerLogout(rt.releaseLoginQuestList)
	api.OnPlayerLogin(rt.loginHeaderStats)
	api.OnPlayerLogin(rt.loginQuestVarps)
}
