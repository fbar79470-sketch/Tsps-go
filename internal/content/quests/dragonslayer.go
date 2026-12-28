package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Dragon Slayer I (DragonSlayer.Quest.js, 1,758 lines).
// Words come from npc-dialogues.json; this file supplies
// the Guildmaster/Oziach/Duke Horacio/Oracle/Klarense/
// Wormbrain/Ned variant selectors and prose-condition
// answers, the 32-quest-point start, the three map
// pieces (Melzar's Maze with its coloured-key doors,
// exit doors, basement ladder and Melzar the Mad's
// combat-method provider; Thalzar's piece behind the
// Oracle's offering door; Lozar's piece from Wormbrain
// by coin or by drop), the anti-dragon shield hand-over,
// buying and repairing the Lady Lumbridge, Captain
// Ned's voyage scene to Crandor (templated instance,
// journey/route/clouds/Elvarg/fly interfaces, fireballs,
// the crash landing), Crandor itself (the Elvarg intro
// scene, the low wall, the climbing rope, the secret
// Karamja wall and its map-square-change unlock), the
// Elvarg kill and head-cut scene, and completion at
// Oziach. Registered before Shield of Arrav, which
// stays last among the Varrock-sharing quests; the
// Duke Horacio selector defers to The Ides of Milk's
// stage-10 permit and Ned's to Prince Ali Rescue's wig
// request, as upstream. Registering the quest flips
// the rune/dragon platebody equip gate (and the other
// dragon_slayer_i readers) from fail-closed to the
// player's real stage.
//
// Named gaps: the ground-item registerLocation seam
// does not reach content, so Elvarg's head and
// Melzar's cabbage ride game.Hooks.DropGroundItem
// (the Demon Slayer sewer-key precedent) and the
// cabbage's public 100-tick despawn is the hook's
// default instead. No RegionManager blocked-tile seam
// reaches content, so the cabbage tile is picked by a
// wall-blind walk inside the maze basement bounds
// where upstream walks only through open edges. The
// session has no exported sendSong, so scene songs go
// out as the play-song packet with the audio:play-song
// event (the Demon Slayer precedent). MapObjects.get
// has no content form, so swapChest checks the object
// manager's ObjectsAt for an already-swapped chest.

const (
	dsVarp = 176

	dsStageNotStarted  = 0
	dsStageGuildmaster = 1
	dsStageOziach      = 2
	dsStageBoughtShip  = 3
	dsStageRepair1     = 4
	dsStageRepair2     = 5
	dsStageRepair3     = 7
	dsStageNedReady    = 8
	dsStageCrandor     = 9
	dsStageComplete    = 10

	dsIdesPermitDukeStage = 10
	dsRequiredQuestPoints = 32

	guildmasterNPCID = 814 // Guildmaster
	elvargIntroNPCID = 817 // Elvarg (intro actor)
	klarenseNPCID    = 819 // Klarense
	wormbrainNPCID   = 820 // Wormbrain
	oracleNPCID      = 821 // Oracle
	oziachNPCID      = 822 // Oziach
	melzarNPCID      = 823 // Melzar the Mad
	captainNedNPCID  = 824 // Captain Ned (scene actor)
	captainNed2NPCID = 5864
	elvargLegacyID   = 816
	nedLegacy1ID     = 818
	nedLegacy2ID     = 5865
	elvarg3NPCID     = 6349
	elvargNPCID      = 8033
	jenkinsSceneID   = 826 // Cabin Boy Jenkins (scene actor)

	dsCoinsItemID       = 995
	dsSilkItemID        = 950
	dsPlankItemID       = 960
	dsHammerItemID      = 2347
	dsLobsterPotItemID  = 301
	dsMindBombItemID    = 1907 // Wizard's mind bomb
	dsUnfiredBowlItemID = 1791
	dsSteelNailsItemID  = 1539
	dsAntiDragonShield  = 1540
	dsMapMelzarItemID   = 1535 // Map part (Melzar's)
	dsMapWormbrainID    = 1536 // Map part (Lozar's)
	dsMapOracleItemID   = 1537 // Map part (Thalzar's)
	dsCrandorMapItemID  = 1538
	dsCabbageItemID     = 1965
	dsMazeKeyItemID     = 1542
	dsRedKeyItemID      = 1543
	dsOrangeKeyItemID   = 1544
	dsYellowKeyItemID   = 1545
	dsBlueKeyItemID     = 1546
	dsMagentaKeyItemID  = 1547
	dsGreenKeyItemID    = 1548
	dsElvargsHeadItemID = 11279
	dsWigItemID         = 2419
	dsWig2ItemID        = 2421

	dsMagicDoorID       = 25115
	dsOracleChestShutID = 2587
	dsOracleChestOpenID = 2588
	dsShipHoleID        = 25036 // nameless in cache; option Repair
	dsGangplank15ID     = 2593
	dsGangplank16ID     = 2594
	dsMelzarEntranceID  = 2595
	dsRedDoorID         = 2596
	dsOrangeDoorID      = 2597
	dsYellowDoorID      = 2598
	dsBlueDoorID        = 2599
	dsMagentaDoorID     = 2600
	dsGreenDoorID       = 2601
	dsMelzarExitDoorID  = 2602
	dsMelzarChestShutID = 2603
	dsMelzarChestOpenID = 2604
	dsCrandorOpeningID  = 25154
	dsCrandorRopeID     = 25213
	dsCrandorWallID     = 25161
	dsCrandorShortcutID = 2606
	dsShortcutOpenID    = 25039
	dsMelzarLadderID    = 2605
	dsElvargBodyID      = 25202
	dsElvargHeadlessID  = 25203
	dsFireSmallID       = 25156
	dsFireLargeID       = 25155

	dsPage               = "Dragon Slayer I"
	dsOziachPage         = "Oziach"
	dsOraclePage         = "Oracle"
	dsKlarensePage       = "Klarense"
	dsStartHook          = "quest:dragon-slayer-i:start"
	dsVoyageVariant      = "the-dragon-of-crandor-sailing-to-crandor"
	dsDukeShieldVariant  = "protection-from-a-dragon-s-breath-talking-to-duke-horacio"
	dsMelzarFightVariant = "melzar-s-map-piece-fighting-melzar-the-mad"

	dsAttrOracle         = "dragon-slayer.oracle"
	dsAttrNedAsked       = "dragon-slayer.ned-asked"
	dsAttrOziachCongrats = "dragon-slayer.oziach-congrats"
	dsAttrShortcut       = "dragon-slayer.shortcut"
	dsQuestPointsAttr    = "quest.points"
	dsOfferingsAttr      = "dragon-slayer:offerings"
	dsInstructionsAttr   = "dragon-slayer:instructions"
	dsNedKnowsAttr       = "dragon-slayer:ned-knows-ship-fixed"
	dsElvargSeenAttr     = "dragon-slayer:elvarg-seen"
	dsElvargKilledAttr   = "dragon-slayer:elvarg-killed"
	dsExplainedAttr      = "dragon-slayer:champion-explained-elvarg"

	dsShortcutVarbit  = 3741
	dsMelzarMazeTrack = 365
	dsSilenceTrack    = 147
	dsCrandorWallY    = 9636
	dsLairWestX       = 2847
	dsElvargFootprint = 4

	dsSceneOverlayUID       = (161 << 16) | 1
	dsFadeInterface         = 174
	dsJourneyInterface      = 299
	dsCloudsInterface       = 543
	dsRouteInterface        = 544
	dsElvargInterface       = 545
	dsFlyInterface          = 546
	dsMainModalOpenScript   = 2524
	dsShipJourneyBackground = 0x2a1e06

	dsDoorWalkAnimation   = 819
	dsChestOpenAnimation  = 536
	dsChestOpenSound      = 52
	dsChestCloseSound     = 51
	dsMelzarLockedSound   = 2402
	dsHeadCutSound        = 3744
	dsHeadOffSound        = 3745
	dsElvargFootstepSound = 3753
	dsFireballID          = 1155
	dsFireImpactGraphic   = 1154
	dsAtmosphericVarbit   = 16110

	// Instruction bits (Guildmaster follow-ups; set means
	// the question has not been asked yet).
	dsInstructionMelzar    = 0
	dsInstructionOracle    = 1
	dsInstructionWormbrain = 2
	dsInstructionShip      = 3
	dsInstructionShield    = 4
)

var (
	dsMapPieces = []int{dsMapMelzarItemID, dsMapWormbrainID, dsMapOracleItemID}
	dsMazeKeys  = []int{dsRedKeyItemID, dsOrangeKeyItemID, dsYellowKeyItemID,
		dsBlueKeyItemID, dsMagentaKeyItemID, dsGreenKeyItemID}
	dsMazeDoors = []int{dsRedDoorID, dsOrangeDoorID, dsYellowDoorID,
		dsBlueDoorID, dsMagentaDoorID, dsGreenDoorID}
	dsOfferings = []int{dsSilkItemID, dsUnfiredBowlItemID,
		dsLobsterPotItemID, dsMindBombItemID}
	dsOfferingVarbits = []int{3747, 3748, 3749, 3750}
	dsShipVarbits     = []int{1835, 1836, 1837}
	dsElvargIDs       = map[int]bool{
		elvargLegacyID: true, elvargIntroNPCID: true,
		elvarg3NPCID: true, elvargNPCID: true,
	}
	dsNedIDs = map[int]bool{
		nedLegacy1ID: true, nedLegacy2ID: true,
		captainNedNPCID: true, nedNPCID: true, captainNed2NPCID: true,
	}
	dsPassThroughDoors = map[int]bool{
		dsMelzarEntranceID: true, dsMelzarExitDoorID: true,
		dsRedDoorID: true, dsOrangeDoorID: true, dsYellowDoorID: true,
		dsBlueDoorID: true, dsMagentaDoorID: true, dsGreenDoorID: true,
	}
	dsDukeShieldSteps = map[string]bool{
		"KoKING": true, "LnbjYr": true, "if_uB3": true,
		"igRDii": true, "emj6I8": true,
	}
	dsOracleLidSteps = map[string]bool{
		"kMeD2O": true, "a4P9BG": true, "BHT54J": true, "87eeuP": true,
	}
	// Cache rev241 exit-door placements in Melzar's Maze;
	// one-way from the room side (exitX -1) to the corridor.
	dsMelzarExitDoors = []struct{ x, y, z, exitX int }{
		{2938, 3252, 0, -1},
		{2931, 9640, 0, -1},
		{2927, 9649, 0, -1},
		{2924, 9654, 0, -1},
	}
	dsMelzarBasementLadderTile = game.Location{X: 2932, Y: 3240, Z: 0}
	dsMelzarBasementTile       = game.Location{X: 2932, Y: 9640, Z: 0}
	dsCrandorLairTile          = game.Location{X: 2833, Y: 9658, Z: 0}
	dsCrandorSurfaceTile       = game.Location{X: 2833, Y: 3256, Z: 0}
	dsCrashLanding             = game.Location{X: 2849, Y: 3238, Z: 0}
	dsMapStudy                 = []struct {
		item    int
		variant string
		step    string
	}{
		{dsMapMelzarItemID, "melzar-s-map-piece-studying-melzar-s-map-part", "wjI3Hx"},
		{dsMapOracleItemID, "thalzar-s-map-piece-studying-thalzar-s-map-part", "Vk_HYB"},
		{dsMapWormbrainID, "lozar-s-map-piece-studying-lozar-s-map-part", "2JFb8u"},
	}
)

// dsSender is the session surface the quest sends
// through (PacketSender).
type dsSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendJingle(id, delay int)
	SendSound(soundID, volume, delay int)
	SendPacket(packet []byte)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraUnlock(unlock bool)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendGraphic(id, height, delay, x, y, level int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func dsSenderOf(p *game.Player) dsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(dsSender)
	return sender
}

// dsScene is one VoyageScene: the Ned voyage (intro
// false, 5x5 chunks over 2056,5504 plane 1) or the
// Elvarg intro (8x8 over 2816,9600 plane 0).
type dsScene struct {
	owner          *game.Player
	intro          bool
	tia            *game.TemplatedInstanceArea
	originX        int
	originY        int
	plane          int
	returnTile     game.Location
	actors         []*game.NPC
	ned            *game.NPC
	jenkins        *game.NPC
	elvarg         *game.NPC
	cameraReleased bool
}

// sourceTile maps a source-map tile into the instance
// (VoyageScene.sourceTile).
func (s *dsScene) sourceTile(x, y, z int) game.Location {
	return s.tia.Tile(x-s.originX, y-s.originY, z)
}

// dsToken is one actions/doorWalks entry (the TS token
// objects keyed in WeakMaps).
type dsToken struct{ player *game.Player }

// dragonSlayer is the quest content state; the maps are
// the TS WeakMaps/WeakSets.
type dragonSlayer struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	scenes       map[*game.Player]*dsScene
	actions      map[*game.Player]*dsToken
	doorWalks    map[*game.Player]*dsToken
	pendingStart map[*game.Player]bool
	chestInUse   map[*game.Player]plugins.GameObject
	melzarPlans  map[*game.NPC]*melzarPlanEntry
	melzarShouts []string
	shoutsLoaded bool
}

func (d *dragonSlayer) later(key any, ticks int, fn func()) {
	tasks := d.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

func (d *dragonSlayer) cancelTasks(key any) {
	if tasks := d.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(key)
	}
}

// ---- attribute / inventory helpers ----

func dsSaved(p *game.Player, key string) int {
	return attrInt(p.GetAttribute(key))
}

func dsAskedAbout(p *game.Player, bit int) bool {
	return dsSaved(p, dsInstructionsAttr)&(1<<bit) == 0
}

func dsHasItem(p *game.Player, itemID, amount int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) >= amount
}

func dsHasCrandorMap(p *game.Player) bool { return dsHasItem(p, dsCrandorMapItemID, 1) }

func dsHasAllMapPieces(p *game.Player) bool {
	for _, id := range dsMapPieces {
		if !dsHasItem(p, id, 1) {
			return false
		}
	}
	return true
}

// dsOwns is carried or banked (bank tabs only: the
// search tab repeats them, placeholders hold 0).
func dsOwns(p *game.Player, itemID int) bool {
	if dsHasItem(p, itemID, 1) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

// dsOwnsMapPiece: a piece is owned on its own or inside
// the joined Crandor map, carried or banked.
func dsOwnsMapPiece(p *game.Player, itemID int) bool {
	return dsOwns(p, itemID) || dsOwns(p, dsCrandorMapItemID)
}

func dsQuestPoints(p *game.Player) int { return dsSaved(p, dsQuestPointsAttr) }

func dsOracleState(p *game.Player) int { return dsSaved(p, dsAttrOracle) }

func dsOfferingsState(p *game.Player) int {
	if saved := dsSaved(p, dsOfferingsAttr); saved != 0 {
		return saved
	}
	if dsOracleState(p) >= 3 {
		return 15
	}
	return 0
}

func (d *dragonSlayer) completedQuest(p *game.Player, key string) bool {
	q := d.rt.questByKey(key)
	return q != nil && q.IsComplete(p)
}

func (d *dragonSlayer) questStageOf(p *game.Player, key string) int {
	request := &game.QuestStageRequest{Player: p, Key: key}
	d.api.EmitCustomEvent("quest:get-stage", request)
	return request.Stage
}

func (d *dragonSlayer) princeNeedsWig(p *game.Player) bool {
	stage := d.questStageOf(p, "prince_ali_rescue")
	return stage >= 20 && stage < 100 &&
		!dsHasItem(p, dsWigItemID, 1) && !dsHasItem(p, dsWig2ItemID, 1)
}

func (d *dragonSlayer) idesNeedsDukePermit(p *game.Player) bool {
	return d.questStageOf(p, "the_ides_of_milk") == dsIdesPermitDukeStage
}

// dsOnNedShip: Ned waits on the Lady Lumbridge's deck
// (or its underground copy).
func dsOnNedShip(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 1 && abs(loc.X-3048) <= 5 &&
		(abs(loc.Y-3207) <= 5 || abs(loc.Y-9639) <= 5)
}

// wireStage is the varp 176 value the client sees.
func (d *dragonSlayer) wireStage(stage int, p *game.Player) int {
	switch stage {
	case dsStageCrandor:
		if dsSaved(p, dsElvargKilledAttr) != 0 {
			return 9
		}
		return 8
	case dsStageNedReady:
		return 7
	case dsStageRepair3:
		return 6
	case dsStageRepair1, dsStageRepair2:
		return 3
	}
	return stage
}

// syncState sends the quest's varbits (syncState).
func (d *dragonSlayer) syncState(p *game.Player) {
	d.unlockShortcutAfterLeaving(p)
	sender := dsSenderOf(p)
	if sender == nil {
		return
	}
	stage := d.quest.GetStage(p)
	oracle := 0
	if dsOracleState(p) >= 2 {
		oracle = 1
	}
	shortcut := 0
	if p.GetAttribute(dsAttrShortcut) == true {
		shortcut = 1
	}
	nedAsked := 0
	if p.GetAttribute(dsAttrNedAsked) == true {
		nedAsked = 1
	}
	sender.SendVarbit(1832, oracle)
	sender.SendVarbit(dsShortcutVarbit, shortcut)
	sender.SendVarbit(3751, nedAsked)
	sender.SendVarbit(3752, dsSaved(p, dsNedKnowsAttr))
	sender.SendVarbit(18306, dsSaved(p, dsExplainedAttr))
	for bit, id := range dsOfferingVarbits {
		sender.SendVarbit(id, (dsOfferingsState(p)>>bit)&1)
	}
	repairStages := []int{dsStageRepair1, dsStageRepair2, dsStageRepair3}
	for bit, id := range dsShipVarbits {
		value := 0
		if stage < dsStageCrandor && stage >= repairStages[bit] {
			value = 1
		}
		sender.SendVarbit(id, value)
	}
	for bit := 0; bit < 5; bit++ {
		sender.SendVarbit(3742+bit, (dsSaved(p, dsInstructionsAttr)>>bit)&1)
	}
}

func (d *dragonSlayer) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dsStageComplete:
		return []string{"<str>I slew Elvarg and became a true dragon slayer.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case stage >= dsStageCrandor:
		return []string{"Enter Crandor's volcano and defeat <col=800000>Elvarg</col>."}
	case stage >= dsStageNedReady:
		return []string{"Board the Lady Lumbridge with Captain Ned and sail to Crandor."}
	case stage >= dsStageRepair3:
		return []string{"Bring the completed Crandor map to <col=800000>Ned</col> in Draynor."}
	case stage >= dsStageBoughtShip:
		return []string{
			"Repair all three holes in the Lady Lumbridge with planks",
			"and 30 steel nails per hole. Complete the three map pieces.",
		}
	case stage >= dsStageOziach:
		return []string{
			"Find the three Crandor map pieces: in Melzar's Maze,",
			"behind the Oracle's magic door, and from Wormbrain.",
			"Obtain an anti-dragon shield from Duke Horacio.",
		}
	case stage >= dsStageGuildmaster:
		return []string{"Speak to <col=800000>Oziach</col> near Edgeville."}
	}
	return []string{"I can start this quest by talking to the <col=800000>Guildmaster</col> in the <col=800000>Champions' Guild</col>."}
}

// reward is onReward: the head is optional proof; OSRS
// also removes banked heads on completion.
func (d *dragonSlayer) reward(p *game.Player, q *Quest, opts CompleteOptions) {
	if p.Inventory() != nil {
		if amount := p.Inventory().GetAmount(dsElvargsHeadItemID); amount > 0 {
			p.Inventory().DeleteNumber(dsElvargsHeadItemID, amount)
		}
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			if amount := bank.GetAmount(dsElvargsHeadItemID); amount > 0 {
				bank.DeleteNumber(dsElvargsHeadItemID, amount)
			}
		}
	}
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillStrength, 18650)
		skills.AddExperiences(game.SkillDefence, 18650)
	}
}

func dsGiveItem(p *game.Player, itemID int) bool {
	if p.Inventory() == nil || p.Inventory().IsFull() {
		p.SendMessage("You need more free inventory space.")
		return false
	}
	p.Inventory().Adds(itemID, 1)
	return true
}

func dsDropItem(p *game.Player, itemID int, loc game.Location) {
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, 1), loc, p)
	}
}

// dsHasKey is KeyAvailability.hasKey: carried, or stored
// in a carried steel key ring.
func (d *dragonSlayer) dsHasKey(p *game.Player, itemID int) bool {
	if dsHasItem(p, itemID, 1) {
		return true
	}
	request := map[string]any{"player": p, "itemId": itemID, "available": false}
	d.api.EmitCustomEvent("steel-key-ring:contains", request)
	available, _ := request["available"].(bool)
	return available
}

// ---- scenes (voyage + Elvarg intro) ----

func dsFreeze(p *game.Player) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	game.SendStatementDialogue(p, "", false)
}

// dsFade is the scene fade: interface 174 driven by
// clientscript 948 (black ? 0 : 255 alpha, 50 cycles).
func dsFade(p *game.Player, black bool) {
	sender := dsSenderOf(p)
	if sender == nil {
		return
	}
	alpha := 255
	if black {
		alpha = 0
	}
	sender.MountSubInterfaceWithOptions(dsSceneOverlayUID, dsFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: 948, Args: []protocol.ScriptArg{
					protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
					protocol.ScriptArgInt(0), protocol.ScriptArgInt(alpha),
					protocol.ScriptArgInt(50),
				}},
			},
		})
}

func (d *dragonSlayer) dsSendSong(p *game.Player, trackID int) {
	if sender := dsSenderOf(p); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	}
	d.rt.emitEvent("audio:play-song", map[string]any{"player": p, "trackId": trackID})
}

// dsCameraShake is CameraShake.send(sender,
// "atmospheric", ...): the atmospheric master varbit
// gates it inline; a stopping shake always sends.
func dsCameraShake(p *game.Player, slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	sender := dsSenderOf(p)
	if sender == nil {
		return
	}
	stopping := randomAmplitude == 0 && sineAmplitude == 0
	if stopping || sender.GetVarbit(dsAtmosphericVarbit) != 1 {
		sender.SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency)
	}
}

func dsSound(p *game.Player, soundID, delay int) {
	if sender := dsSenderOf(p); sender != nil {
		sender.SendSound(soundID, 1, delay)
	}
}

// newScene builds one VoyageScene and wires its
// canTeleport/canAttack/postLeave hooks.
func (d *dragonSlayer) newScene(p *game.Player, intro bool) *dsScene {
	size := 5
	originX, originY, plane := 2056, 5504, 1
	if intro {
		size = 8
		originX, originY, plane = 2816, 9600, 0
	}
	tia := game.NewTemplatedInstanceArea(size, size)
	for z := 0; z < 3; z++ {
		for x := 0; x < size; x++ {
			for y := 0; y < size; y++ {
				tia.SetChunk(z, x, y, &game.TemplateChunk{
					SourceChunkX: originX/8 + x,
					SourceChunkY: originY/8 + y,
					SourcePlane:  z,
					Rotation:     0,
				})
			}
		}
	}
	scene := &dsScene{
		owner: p, intro: intro, tia: tia,
		originX: originX, originY: originY, plane: plane,
		returnTile: p.Location(),
	}
	area := tia.PrivateArea.Area
	no := false
	area.CanTeleportHook = func(player *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return &no
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == scene.owner {
			owner := scene.owner
			delete(d.scenes, owner)
			d.cancelTasks(scene)
			for _, npc := range scene.actors {
				d.api.RemoveNpc(npc)
			}
			if queue := owner.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := owner.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
			if sender := dsSenderOf(owner); sender != nil {
				sender.SendVarbit(6719, 0)
				sender.SendVarbit(542, 0)
				sender.SendVarbit(4606, 0)
				sender.CloseSubInterface(dsSceneOverlayUID)
				if !scene.cameraReleased {
					sender.SendCameraUnlock(false)
					sender.SendCameraReset()
				}
			}
			if logout {
				game.MovePlayerTo(owner, scene.returnTile)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return scene
}

func (d *dragonSlayer) sceneActor(scene *dsScene, id, x, y int) *game.NPC {
	at := scene.sourceTile(x, y, scene.plane)
	npc := d.api.SpawnNpc(id, at, scene.owner)
	if npc != nil {
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		scene.tia.PrivateArea.Area.Enter(npc)
		scene.actors = append(scene.actors, npc)
	}
	return npc
}

// dsCamera sends a camera move/look pair; scene nil
// reads source-map tiles directly.
func dsCamera(p *game.Player, scene *dsScene, move, look *[3]int, rate int, lookFirst bool) {
	sender := dsSenderOf(p)
	if sender == nil {
		return
	}
	motion := protocol.CameraMotionRates(rate, rate, false)
	resolve := func(tile *[3]int) game.Location {
		if scene != nil {
			return scene.sourceTile(tile[0], tile[1], scene.plane)
		}
		return game.Location{X: tile[0], Y: tile[1], Z: 0}
	}
	if lookFirst && look != nil {
		at := resolve(look)
		sender.SendCameraLookAt(at.X, at.Y, look[2], motion)
	}
	if move != nil {
		at := resolve(move)
		sender.SendCameraMoveTo(at.X, at.Y, move[2], motion)
	}
	if !lookFirst && look != nil {
		at := resolve(look)
		sender.SendCameraLookAt(at.X, at.Y, look[2], motion)
	}
}

func dsTile(x, y, height int) *[3]int { return &[3]int{x, y, height} }

// voyageContinue resumes the voyage transcript after
// the anchor step.
func (d *dragonSlayer) voyageContinue(p *game.Player, anchor string) {
	d.rt.startTranscriptSelect(p, captainNedNPCID, dsPage, dsVoyageVariant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for i := range steps {
				if steps[i].ID == anchor {
					return steps[i+1:]
				}
			}
			return steps
		})
}

func (d *dragonSlayer) beginVoyage(p *game.Player) {
	if d.quest.GetStage(p) != dsStageNedReady || d.scenes[p] != nil || d.actions[p] != nil {
		return
	}
	scene := d.newScene(p, false)
	d.scenes[p] = scene
	dsFreeze(p)
	dsFade(p, true)
	if sender := dsSenderOf(p); sender != nil {
		sender.SendVarbit(6719, 2)
		sender.SendVarbit(542, 1)
		sender.SendVarbit(4606, 1)
	}
	d.later(scene, 2, func() {
		for axis := 0; axis < 5; axis++ {
			dsCameraShake(p, axis, 0, 0, 0)
		}
		d.dsSendSong(p, dsSilenceTrack)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendJingle(172, 0)
			sender.SendInterfaceScriptWithArgs(dsMainModalOpenScript,
				game.ClientScriptInt(dsShipJourneyBackground), game.ClientScriptInt(0))
			sender.SendInterface(dsJourneyInterface)
			sender.SendClientScript(1131, game.ClientScriptInt(3))
		}
	})
	d.later(scene, 14, func() {
		if sender := dsSenderOf(p); sender != nil {
			sender.SendInterfaceScriptWithArgs(dsMainModalOpenScript,
				game.ClientScriptInt(-1), game.ClientScriptInt(-1))
			sender.SendInterface(dsRouteInterface)
		}
	})
	d.later(scene, 20, func() {
		// The player stands south of Ned the whole
		// voyage, facing east at first.
		game.MovePlayerTo(p, scene.sourceTile(2066, 5516, scene.plane))
		scene.tia.PrivateArea.Area.Enter(p)
		face := scene.sourceTile(2067, 5516, scene.plane)
		p.SetPositionToFace(&face)
		scene.ned = d.sceneActor(scene, captainNedNPCID, 2066, 5517)
		scene.jenkins = d.sceneActor(scene, jenkinsSceneID, 2063, 5518)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		dsFade(p, false)
		d.voyageContinue(p, "P3s5v9")
	})
}

func (d *dragonSlayer) fireAt(scene *dsScene, source, target [2]int, delay int) {
	sender := dsSenderOf(scene.owner)
	if sender == nil {
		return
	}
	at := scene.sourceTile(target[0], target[1], scene.plane)
	sender.SendProjectile(scene.sourceTile(source[0], source[1], scene.plane), at,
		0, 55, dsFireballID, 1000, 0, -1, delay, 0, 0, -1)
	sender.SendGraphic(dsFireImpactGraphic, 0, delay+55, at.X, at.Y, at.Z)
	dsSound(scene.owner, 3741, delay+55)
}

func (d *dragonSlayer) sceneFire(scene *dsScene, id, x, y, z int) {
	object := game.NewGameObject(id, scene.sourceTile(x, y, z), 10, 0, scene.tia.PrivateArea)
	if manager := d.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
}

// handleVoyageAction plays the voyage transcript's
// scene steps.
func (d *dragonSlayer) handleVoyageAction(event *game.NpcDialogueActionEvent) {
	p, stepID := event.Player, event.StepID
	scene := d.scenes[p]
	if scene == nil || scene.intro {
		return
	}
	switch stepID {
	case "m7RQ3q":
		event.Handled = true
		event.End = true
		dsFreeze(p)
		game.SendStatementDialogue(p, "Clouds surround the ship.", false)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendSubInterface(dsSceneOverlayUID, dsCloudsInterface, 1)
		}
		d.dsSendSong(p, 360)
		dsSound(p, 3762, 0)
		d.later(scene, 5, func() { d.voyageContinue(p, stepID) })
	case "yVgKdy":
		event.Handled = true
		event.End = true
		dsFreeze(p)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendSubInterface(dsSceneOverlayUID, dsElvargInterface, 1)
		}
		dsSound(p, 3754, 0)
		d.later(scene, 1, func() {
			if sender := dsSenderOf(p); sender != nil {
				sender.CloseSubInterface(dsSceneOverlayUID)
			}
			d.voyageContinue(p, stepID)
		})
	case "1XD38w":
		event.Handled = true
		event.End = true
		dsFreeze(p)
		dsSound(p, 3750, 0)
		dsCamera(p, scene, dsTile(2072, 5517, 300), dsTile(2062, 5515, 100), 232, false)
		dsCamera(p, scene, dsTile(2072, 5520, 300), nil, 1, false)
		d.later(scene, 1, func() {
			face := scene.sourceTile(2062, 5515, scene.plane)
			p.SetPositionToFace(&face)
		})
		for _, shot := range []struct {
			from, to [2]int
			delay    int
		}{
			{[2]int{2076, 5526}, [2]int{2065, 5516}, 0},
			{[2]int{2073, 5526}, [2]int{2064, 5516}, 30},
			{[2]int{2078, 5526}, [2]int{2063, 5516}, 60},
		} {
			d.fireAt(scene, shot.from, shot.to, shot.delay)
		}
		d.later(scene, 2, func() {
			if scene.ned != nil {
				scene.ned.PerformAnimation(2105, 0)
			}
			if scene.jenkins != nil {
				scene.jenkins.PerformAnimation(4280, 0)
			}
		})
		for i := 0; i < 3; i++ {
			i := i
			d.later(scene, 2+i, func() { d.sceneFire(scene, dsFireSmallID, 2065-i, 5516, 1) })
		}
		d.later(scene, 4, func() { d.voyageContinue(p, stepID) })
	case "07qPBA":
		event.Handled = true
		event.End = true
		dsFreeze(p)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendSubInterface(dsSceneOverlayUID, dsFlyInterface, 1)
		}
		dsSound(p, 3751, 0)
		d.later(scene, 2, func() {
			if scene.jenkins != nil {
				dsMoveNPC(scene.jenkins, scene.sourceTile(2066, 5518, scene.plane))
			}
		})
		d.later(scene, 1, func() {
			d.sceneFire(scene, dsFireLargeID, 2060, 5516, 2)
			d.sceneFire(scene, dsFireSmallID, 2061, 5518, 2)
		})
		d.later(scene, 3, func() {
			if sender := dsSenderOf(p); sender != nil {
				sender.CloseSubInterface(dsSceneOverlayUID)
			}
			dsCamera(p, scene, dsTile(2068, 5518, 300), dsTile(2062, 5518, 100), 232, false)
			dsCamera(p, scene, dsTile(2074, 5526, 300), nil, 1, false)
			dsCameraShake(p, 1, 0, 5, 8)
			if scene.jenkins != nil {
				dsMoveNPC(scene.jenkins, scene.sourceTile(2066, 5518, scene.plane))
			}
			d.sceneFire(scene, dsFireLargeID, 2064, 5516, 1)
			for i := 0; i < 5; i++ {
				d.fireAt(scene, [2]int{2057 + i*3, 5522}, [2]int{2063 + i, 5518}, i*30)
			}
		})
		// The player hops to plane 2 on the same tile
		// and back the next tick.
		d.later(scene, 1, func() {
			game.MovePlayerTo(p, scene.sourceTile(2066, 5516, 2))
		})
		d.later(scene, 2, func() {
			game.MovePlayerTo(p, scene.sourceTile(2066, 5516, 1))
		})
		d.later(scene, 4, func() {
			face := scene.sourceTile(2062, 5518, scene.plane)
			p.SetPositionToFace(&face)
		})
		d.later(scene, 5, func() {
			if scene.jenkins != nil {
				scene.jenkins.PerformAnimation(6649, 6)
			}
		})
		d.later(scene, 7, func() {
			if scene.jenkins != nil {
				scene.jenkins.PerformAnimation(836, 0)
			}
			dsSound(p, 513, 0)
			dsSound(p, 512, 0)
		})
		for i := 0; i < 5; i++ {
			i := i
			d.later(scene, 4+i, func() { d.sceneFire(scene, dsFireSmallID, 2063+i, 5518, 1) })
		}
		d.later(scene, 9, func() {
			d.sceneFire(scene, dsFireLargeID, 2062, 5517, 1)
			d.voyageContinue(p, stepID)
		})
	case "9r5-VW":
		event.Handled = true
		event.End = true
		dsFreeze(p)
		dsCameraShake(p, 0, 20, 0, 0)
		dsSound(p, 3742, 0)
		game.SendStatementDialogue(p, "<col=800000>CRASH!", false)
		dsFade(p, true)
		d.later(scene, 3, func() {
			scene.cameraReleased = true
			if sender := dsSenderOf(p); sender != nil {
				sender.SendCameraReset()
			}
		})
		d.later(scene, 4, func() {
			scene.returnTile = dsCrashLanding
			scene.tia.PrivateArea.Area.Leave(p, false)
			game.MovePlayerTo(p, scene.returnTile)
			d.quest.SetStage(p, dsStageCrandor)
			d.syncState(p)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(true)
			}
			if combat := p.GetCombat(); combat != nil {
				combat.SetUntargetable(true)
			}
			p.PerformAnimation(4191, 0)
			dsCamera(p, nil, dsTile(2854, 3241, 300), dsTile(2849, 3238, 200), 232, false)
			dsFade(p, false)
			game.SendStatementDialogue(p,
				"You are knocked unconscious and later awake on an ash-strewn<br>beach.", false)
			token := &dsToken{player: p}
			d.actions[p] = token
			d.later(token, 5, func() {
				if d.actions[p] != token {
					return
				}
				delete(d.actions, p)
				if queue := p.MovementQueue(); queue != nil {
					queue.SetBlockMovement(false)
				}
				if combat := p.GetCombat(); combat != nil {
					combat.SetUntargetable(false)
				}
				if sender := dsSenderOf(p); sender != nil {
					sender.SendCameraUnlock(false)
					sender.SendCameraReset()
					sender.SendInterfaceRemoval()
					sender.CloseSubInterface(dsSceneOverlayUID)
				}
				d.dsSendSong(p, 170)
			})
		})
	}
}

func dsMoveNPC(npc *game.NPC, loc game.Location) {
	if npc == nil {
		return
	}
	npc.SetLocation(loc)
	npc.NeedsPlacement = true
}

// cleanup is the logout/disconnect teardown.
func (d *dragonSlayer) cleanup(p *game.Player) {
	delete(d.pendingStart, p)
	if scene := d.scenes[p]; scene != nil {
		if p.Area() == scene.tia.PrivateArea.Area {
			scene.tia.PrivateArea.Area.Leave(p, true)
		} else {
			d.cancelTasks(scene)
			scene.tia.Destroy()
			delete(d.scenes, p)
		}
	}
	if walk := d.doorWalks[p]; walk != nil {
		d.cancelTasks(walk)
		delete(d.doorWalks, p)
	}
	if token := d.actions[p]; token != nil {
		d.cancelTasks(token)
		delete(d.actions, p)
		if sender := dsSenderOf(p); sender != nil {
			sender.SendCameraUnlock(false)
			sender.SendCameraReset()
			sender.CloseSubInterface(dsSceneOverlayUID)
		}
	}
	p.SetForceMovement(nil)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
	}
}

// ---- transcript selection ----

func dsVariant(page, variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, variant)
}

func (d *dragonSlayer) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := d.quest.GetStage(p)

	switch {
	case npcID == guildmasterNPCID:
		switch {
		case stage >= dsStageComplete:
			return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-the-guildmaster-after-slaying-elvarg")
		case stage == dsStageNotStarted:
			if dsQuestPoints(p) < dsRequiredQuestPoints {
				return nil
			}
			return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-the-guildmaster")
		case stage == dsStageGuildmaster:
			return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-the-guildmaster-talking-to-the-guildmaster-again-before-talking-to-oziach")
		case stage == dsStageOziach:
			return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-the-guildmaster-after-talking-to-oziach")
		}
		return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-the-guildmaster-again")

	case npcID == dukeHoracioNPCID:
		// Defer while Ides of Milk needs its stage-10
		// permit dialogue; otherwise claim him while
		// Dragon Slayer still owes a shield.
		if stage < dsStageGuildmaster || dsHasItem(p, dsAntiDragonShield, 1) ||
			d.idesNeedsDukePermit(p) {
			return nil
		}
		return dsVariant(dsPage, dsDukeShieldVariant)

	case npcID == oziachNPCID:
		if stage == dsStageGuildmaster {
			return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-oziach")
		}
		if (stage == dsStageCrandor && dsSaved(p, dsElvargKilledAttr) != 0) ||
			stage >= dsStageComplete {
			if stage < dsStageComplete || p.GetAttribute(dsAttrOziachCongrats) != true {
				return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-oziach-after-slaying-elvarg")
			}
			return dsVariant(dsOziachPage, "after-completing-dragon-slayer-i")
		}
		if stage >= dsStageOziach {
			return dsVariant(dsPage, "a-quest-for-the-rune-platebody-talking-to-oziach-talking-to-oziach-before-slaying-the-dragon")
		}
		return nil

	case npcID == oracleNPCID:
		if stage < dsStageOziach || !dsAskedAbout(p, dsInstructionOracle) {
			return nil
		}
		if !dsOwnsMapPiece(p, dsMapOracleItemID) {
			return dsVariant(dsPage, "thalzar-s-map-piece-talking-to-the-oracle")
		}
		return dsVariant(dsOraclePage, "standard-dialogue")

	case npcID == klarenseNPCID:
		switch {
		case stage >= dsStageComplete:
			return dsVariant(dsKlarensePage, "after-dragon-slayer-i")
		case stage == dsStageCrandor:
			return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-klarense-after-reaching-crandor")
		case stage >= dsStageBoughtShip:
			return dsVariant(dsPage, "an-old-crandorian-ship-talking-to-klarense-after-purchasing-the-lady-lumbridge")
		}
		// No pre-Oziach refusal variant; the purchase is
		// refused in the condition handler instead.
		return dsVariant(dsPage, "an-old-crandorian-ship-talking-to-klarense")

	case npcID == wormbrainNPCID:
		if stage < dsStageOziach || !dsAskedAbout(p, dsInstructionWormbrain) ||
			dsOwnsMapPiece(p, dsMapWormbrainID) {
			return nil
		}
		return dsVariant(dsPage, "lozar-s-map-piece-talking-to-wormbrain")

	case dsNedIDs[npcID]:
		// Completed Dragon Slayer no longer owns Ned.
		if stage >= dsStageComplete {
			return nil
		}
		// An active Prince Ali wig request outranks DS
		// land dialogue; DS keeps only the on-ship
		// departure window.
		if d.princeNeedsWig(p) && !(stage == dsStageNedReady && dsOnNedShip(p)) {
			return nil
		}
		if stage == dsStageCrandor {
			return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-ned-after-reaching-crandor")
		}
		if stage >= dsStageNedReady {
			if dsOnNedShip(p) {
				return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-ned-on-the-lady-lumbridge")
			}
			return dsVariant(dsPage, "the-dragon-of-crandor-talking-to-ned-after-giving-him-the-crandor-map")
		}
		if stage >= dsStageOziach {
			if p.GetAttribute(dsAttrNedAsked) != true {
				return dsVariant(dsPage, "an-old-crandorian-ship-finding-a-willing-captain-ned")
			}
			return dsVariant(dsPage, "an-old-crandorian-ship-finding-a-willing-captain-talking-to-ned-again-if-the-player-wasn-t-ready-the-first-time")
		}
		return nil
	}
	return nil
}

// ---- prose conditions ----

func dsAnswer(value bool) *bool { return &value }

func (d *dragonSlayer) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p, npcID := event.Player, event.NpcID
	value := strings.ToLower(event.Text)
	stage := d.quest.GetStage(p)
	contains := func(s string) bool { return strings.Contains(value, s) }

	switch {
	case npcID == guildmasterNPCID:
		switch {
		case contains("completed pandemonium"):
			return dsAnswer(d.completedQuest(p, "pandemonium"))
		case contains("45 combat or 33 magic"):
			skills := p.Skills()
			return dsAnswer(skills != nil &&
				(skills.CombatLevel() < 45 || skills.CurrentLevel(game.SkillMagic) < 33))
		case contains("does not have the key"):
			return dsAnswer(!dsHasItem(p, dsMazeKeyItemID, 1))
		case contains("free inventory space"):
			return dsAnswer(!dsHasItem(p, dsMazeKeyItemID, 1) &&
				p.Inventory() != nil && p.Inventory().IsFull())
		case contains("key in their key ring"):
			return dsAnswer(false)
		case contains("key in their inventory or bank"):
			return dsAnswer(dsHasItem(p, dsMazeKeyItemID, 1))
		}
	case npcID == oziachNPCID:
		switch {
		case contains("murder mystery has been completed"):
			return dsAnswer(d.completedQuest(p, "murder_mystery"))
		case contains("elvarg's head"):
			return dsAnswer(dsHasItem(p, dsElvargsHeadItemID, 1))
		}
	case npcID == wormbrainNPCID:
		switch {
		case contains("does not have enough coins"):
			return dsAnswer(!dsHasItem(p, dsCoinsItemID, 10000))
		case contains("has enough coins"):
			return dsAnswer(dsHasItem(p, dsCoinsItemID, 10000))
		}
	case npcID == klarenseNPCID:
		switch {
		case contains("does not have enough coins"):
			return dsAnswer(!dsHasItem(p, dsCoinsItemID, 2000))
		case contains("has enough coins"):
			return dsAnswer(dsHasItem(p, dsCoinsItemID, 2000))
		case contains("has not fixed the ship"):
			return dsAnswer(stage < dsStageRepair3)
		case contains("has fixed the ship"):
			return dsAnswer(stage >= dsStageRepair3)
		}
	case dsNedIDs[npcID]:
		mapReady := dsHasCrandorMap(p) || dsHasAllMapPieces(p)
		switch {
		case contains("shortcut has been opened"):
			return dsAnswer(p.GetAttribute(dsAttrShortcut) == true)
		case contains("hasn't bought the ship yet"):
			return dsAnswer(stage < dsStageBoughtShip)
		case contains("hasn't repaired the ship yet"):
			return dsAnswer(stage < dsStageRepair3)
		case contains("does not have the completed map or all 3 pieces"):
			return dsAnswer(!mapReady)
		case contains("has the completed map or all 3 pieces"):
			return dsAnswer(mapReady)
		case contains("does not have the completed map"):
			return dsAnswer(!dsHasCrandorMap(p))
		case contains("has all three map parts"):
			return dsAnswer(dsHasAllMapPieces(p))
		case contains("has the completed map"):
			return dsAnswer(dsHasCrandorMap(p))
		}
	case npcID == dukeHoracioNPCID:
		switch {
		case contains("does not have an anti-dragon shield"):
			return dsAnswer(!dsHasItem(p, dsAntiDragonShield, 1))
		case contains("during dragon slayer i"):
			return dsAnswer(stage >= dsStageGuildmaster && stage < dsStageComplete)
		case contains("has not finished dragon slayer i"):
			return dsAnswer(stage < dsStageComplete)
		case contains("has finished dragon slayer i"):
			return dsAnswer(stage >= dsStageComplete)
		}
	}
	return nil
}

// ---- lines, menu, hook ----

func (d *dragonSlayer) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text

	if npcID == guildmasterNPCID && strings.HasPrefix(text, "You'll have to speak to Oziach") {
		event.Before = func() {
			if !d.pendingStart[p] || d.quest.GetStage(p) != 0 ||
				dsQuestPoints(p) < dsRequiredQuestPoints {
				return
			}
			delete(d.pendingStart, p)
			d.quest.SetStage(p, dsStageGuildmaster)
			p.SendMessage("You've started a new quest: <col=081190>Dragon Slayer I</col>")
		}
	}
	if npcID == oziachNPCID && text == "Slay the dragon of Crandor!" {
		event.Before = func() {
			if d.quest.GetStage(p) != dsStageGuildmaster {
				return
			}
			p.SetAttribute(dsInstructionsAttr, 31)
			d.quest.SetStage(p, dsStageOziach)
			d.syncState(p)
		}
	}
	if npcID == klarenseNPCID && text == "Okey-dokey! She's all yours!" {
		event.Before = func() {
			if d.quest.GetStage(p) != dsStageOziach || !dsHasItem(p, dsCoinsItemID, 2000) {
				return
			}
			p.Inventory().DeleteNumber(dsCoinsItemID, 2000)
			d.quest.SetStage(p, dsStageBoughtShip)
		}
	}
	if npcID == oracleNPCID && strings.HasPrefix(text, "The map's behind a door below") {
		event.Before = func() {
			if dsOracleState(p) < 2 {
				p.SetAttribute(dsAttrOracle, 2)
			}
			if sender := dsSenderOf(p); sender != nil {
				sender.SendVarbit(1832, 1)
			}
		}
	}
	if dsNedIDs[npcID] && text == "Crandor?" {
		event.Before = func() {
			p.SetAttribute(dsAttrNedAsked, true)
			if sender := dsSenderOf(p); sender != nil {
				sender.SendVarbit(3751, 1)
			}
		}
	}
	if dsNedIDs[npcID] && text == "Just show me the map and we can get ready to go!" {
		event.Before = func() {
			p.SetAttribute(dsNedKnowsAttr, 1)
			if sender := dsSenderOf(p); sender != nil {
				sender.SendVarbit(3752, 1)
			}
		}
	}
	if npcID == guildmasterNPCID {
		clues := []string{"Melzar built a castle", "Thalzar was the most paranoid",
			"A few weeks ago", "Quite a specific one", "That part shouldn't be too difficult"}
		for bit, prefix := range clues {
			if strings.HasPrefix(text, prefix) {
				bit := bit
				event.Before = func() {
					p.SetAttribute(dsInstructionsAttr,
						dsSaved(p, dsInstructionsAttr)&^(1<<bit))
					if sender := dsSenderOf(p); sender != nil {
						sender.SendVarbit(3742+bit, 0)
					}
				}
			}
		}
		if strings.HasPrefix(text, "Thirty years ago") {
			event.Before = func() {
				p.SetAttribute(dsExplainedAttr, 1)
				if sender := dsSenderOf(p); sender != nil {
					sender.SendVarbit(18306, 1)
				}
			}
		}
	}

	scene := d.scenes[p]
	if scene == nil || scene.intro || npcID != captainNedNPCID {
		return
	}
	if event.Step.Speaker == "Cabin Boy Jenkins" {
		id := jenkinsSceneID
		event.SpeakerID = &id
	} else if event.Step.Speaker == "Captain Ned" {
		id := captainNedNPCID
		event.SpeakerID = &id
	}
	switch {
	case strings.HasPrefix(text, "Ah, it's good to feel"):
		event.Before = func() {
			dsCamera(p, scene, dsTile(2077, 5518, 100), dsTile(2069, 5517, 25), 232, true)
			dsCamera(p, scene, dsTile(2074, 5516, 100), nil, 1, false)
			dsCameraShake(p, 1, 0, 10, 8)
		}
	case strings.HasPrefix(text, "And this is a mighty"):
		event.Before = func() {
			dsCamera(p, scene, dsTile(2073, 5516, 100), dsTile(2066, 5517, 25), 1, false)
		}
	case strings.HasPrefix(text, "How much longer"):
		event.Before = func() {
			dsCamera(p, scene, dsTile(2069, 5513, 300), dsTile(2066, 5517, 100), 1, false)
		}
	case strings.HasPrefix(text, "Looks like there's a storm"):
		event.Before = func() {
			dsCameraShake(p, 1, 0, 0, 0)
			dsCamera(p, scene, dsTile(2074, 5525, 1500), dsTile(2064, 5520, 300), 232, true)
			dsCamera(p, scene, dsTile(2064, 5525, 1500), nil, 1, false)
			if sender := dsSenderOf(p); sender != nil {
				sender.CloseSubInterface(dsSceneOverlayUID)
			}
		}
	case text == "We're going to sink!":
		event.Before = func() {
			dsCamera(p, scene, dsTile(2074, 5526, 600), dsTile(2066, 5517, 100), 232, false)
			dsCamera(p, scene, dsTile(2064, 5518, 400), nil, 1, false)
			dsCameraShake(p, 1, 0, 10, 8)
		}
	case text == "We're going to crash!":
		event.Before = func() {
			dsCamera(p, scene, dsTile(2064, 5518, 400), nil, 2, false)
		}
	}
	if face := d.voyageFacing(scene, event.Step, text); face != nil {
		before := event.Before
		event.Before = func() {
			p.SetPositionToFace(face)
			if before != nil {
				before()
			}
		}
	}
}

// voyageFacing: the player turns to Ned or Jenkins as
// each speaks, and to the land ahead.
func (d *dragonSlayer) voyageFacing(scene *dsScene, step definition.DialogueStep, text string) *game.Location {
	switch {
	case step.Speaker == "Captain Ned" && scene.ned != nil:
		loc := scene.ned.Location()
		return &loc
	case step.Speaker == "Cabin Boy Jenkins" && scene.jenkins != nil:
		loc := scene.jenkins.Location()
		return &loc
	case text == "Look! Land ahead!":
		loc := scene.sourceTile(2072, 5517, scene.plane)
		return &loc
	}
	return nil
}

// guildmasterOtherOptions rebuilds the Guildmaster's
// "shows other options" menu after an answer.
func (d *dragonSlayer) guildmasterOtherOptions(payload any) {
	notice, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || notice == nil || notice.NPCID != guildmasterNPCID ||
		notice.Via != "other" || notice.Chosen == "" {
		return
	}
	const mapQuestion = "Where can I find a map to Crandor?"
	const retell = "What's so special about this dragon?"
	pieceQuestions := []string{
		"Where is Melzar's map piece?",
		"Where is Thalzar's map piece?",
		"Where is Lozar's map piece?",
	}
	var options []definition.DialogueOptionStep
	var outer []definition.DialogueOptionStep
	for _, menu := range notice.History {
		options = append(options, menu.Step.Options...)
		for _, option := range menu.Step.Options {
			if option.Text == mapQuestion {
				outer = menu.Step.Options
			}
		}
	}
	if outer == nil {
		return
	}
	chosenIsPiece := false
	for _, q := range pieceQuestions {
		if q == notice.Chosen {
			chosenIsPiece = true
		}
	}
	var pieces []definition.DialogueOptionStep
	if chosenIsPiece {
		for _, q := range pieceQuestions {
			if q == notice.Chosen {
				continue
			}
			for _, option := range options {
				if option.Text == q {
					pieces = append(pieces, option)
					break
				}
			}
		}
	}
	var topics []definition.DialogueOptionStep
	for _, option := range outer {
		if option.Text == retell || option.Text == notice.Chosen {
			continue
		}
		if len(pieces) > 0 && option.Text == mapQuestion {
			continue
		}
		topics = append(topics, option)
	}
	notice.Options = append(pieces, topics...)
}

func (d *dragonSlayer) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Hook != dsStartHook || event.NPCID != guildmasterNPCID {
		return
	}
	p := event.Player
	if d.quest.GetStage(p) != dsStageNotStarted {
		return
	}
	if dsQuestPoints(p) < dsRequiredQuestPoints {
		p.SendMessage("Only champions with at least 32 Quest Points may take this challenge.")
		return
	}
	d.pendingStart[p] = true
}

// ---- dialogue actions: hand-ins and completion ----

func (d *dragonSlayer) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	stage := d.quest.GetStage(p)

	if npcID == guildmasterNPCID && stepID == "fTWupR" {
		skills := p.Skills()
		combatLow := skills != nil && skills.CombatLevel() < 45
		magicLow := skills != nil && skills.CurrentLevel(game.SkillMagic) < 33
		if combatLow {
			event.Text = "Before starting this quest, be aware that your combat level is lower than the recommended level of 45."
			if magicLow {
				event.Text += " One or more of your skill levels are also lower than recommended."
			}
		} else {
			event.Text = "One or more of your skill levels are lower than recommended."
		}
		event.Box = &game.NpcDialogueBox{Statement: true}
		return
	}

	if npcID == wormbrainNPCID && stepID == "I8YYjs" {
		if dsHasItem(p, dsCoinsItemID, 10000) && !dsOwnsMapPiece(p, dsMapWormbrainID) {
			inventory := p.Inventory()
			if inventory.IsFull() && inventory.GetAmount(dsCoinsItemID) > 10000 {
				p.SendMessage("You need a free inventory slot for the map piece.")
				event.Handled = true
				event.End = true
				return
			}
			inventory.DeleteNumber(dsCoinsItemID, 10000)
			if !dsGiveItem(p, dsMapWormbrainID) {
				inventory.Adds(dsCoinsItemID, 10000)
				event.Handled = true
				event.End = true
			}
		}
		return // leave the transcript's own message to play
	}

	if d.handleMapChestStep(event) {
		return
	}
	for _, studied := range dsMapStudy {
		if studied.step == stepID {
			event.Box = &game.NpcDialogueBox{Items: []int{studied.item}}
			return
		}
	}

	// The hand-overs are item boxes showing what is given.
	handOver := -1
	if npcID == guildmasterNPCID && stepID == "xUz7Ja" {
		handOver = dsMazeKeyItemID
	} else if npcID == dukeHoracioNPCID && dsDukeShieldSteps[stepID] {
		handOver = dsAntiDragonShield
	}
	if handOver >= 0 {
		if !dsHasItem(p, handOver, 1) && p.Inventory() != nil && !p.Inventory().IsFull() {
			p.Inventory().Adds(handOver, 1)
		}
		event.Box = &game.NpcDialogueBox{Items: []int{handOver}}
		return
	}

	if dsNedIDs[npcID] && (stepID == "PjZiNz" || stepID == "fvCrJ7" || stepID == "nJiC7S") {
		if stage >= dsStageRepair3 && stage < dsStageNedReady {
			switch {
			case dsHasCrandorMap(p):
				p.Inventory().DeleteNumber(dsCrandorMapItemID, 1)
			case dsHasAllMapPieces(p):
				for _, id := range dsMapPieces {
					p.Inventory().DeleteNumber(id, 1)
				}
			default:
				return
			}
			p.SetAttribute(dsNedKnowsAttr, 1)
			if sender := dsSenderOf(p); sender != nil {
				sender.SendVarbit(3752, 1)
			}
			d.quest.SetStage(p, dsStageNedReady)
		}
		event.Box = &game.NpcDialogueBox{Items: []int{dsCrandorMapItemID}}
		return
	}

	if npcID == oziachNPCID && stepID == "0KEI_n" {
		if stage >= dsStageComplete {
			p.SetAttribute(dsAttrOziachCongrats, true)
			event.Handled = true
			event.End = true
			return
		}
		if stage != dsStageCrandor || dsSaved(p, dsElvargKilledAttr) == 0 {
			event.Handled = true
			event.End = true
			return
		}
		d.quest.Complete(p, CompleteOptions{})
		p.SetAttribute(dsAttrOziachCongrats, true)
		event.Handled = true
		event.End = true
		return
	}

	if dsNedIDs[npcID] && stepID == "1nn6tK" {
		event.Handled = true
		event.End = true
		d.beginVoyage(p)
	}
	if d.scenes[p] != nil && npcID == captainNedNPCID {
		d.handleVoyageAction(event)
	}
}

// ---- map pieces, maze / Oracle / ship / Crandor objects ----

func dsIndexOf(ids []int, id int) int {
	for i, candidate := range ids {
		if candidate == id {
			return i
		}
	}
	return -1
}

func (d *dragonSlayer) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.UsedItemID == event.UsedWithItemID {
		return
	}
	if dsIndexOf(dsMapPieces, event.UsedItemID) < 0 ||
		dsIndexOf(dsMapPieces, event.UsedWithItemID) < 0 {
		return
	}
	if dsHasAllMapPieces(p) {
		for _, id := range dsMapPieces {
			p.Inventory().DeleteNumber(id, 1)
		}
		p.Inventory().Adds(dsCrandorMapItemID, 1)
		p.SendMessage("You put the three pieces together and assemble a map that shows the route through the reefs to Crandor.")
	} else {
		p.SendMessage("You still need one more piece of map.")
	}
	event.Handled = true
}

func (d *dragonSlayer) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, itemID, objectID := event.Player, event.ItemID, event.ObjectID
	stage := d.quest.GetStage(p)

	if itemID == dsMazeKeyItemID && objectID == dsMelzarEntranceID {
		d.handleMelzarEntranceClick(p, event.Object, event.Location)
		event.Handled = true
		return
	}

	if doorIndex := dsIndexOf(dsMazeDoors, objectID); doorIndex >= 0 &&
		dsIndexOf(dsMazeKeys, itemID) >= 0 {
		if itemID != dsMazeKeys[doorIndex] {
			p.SendMessage("This key doesn't fit this door.")
			event.Handled = true
			return
		}
		event.Handled = true
		if d.actions[p] != nil || !dsHasItem(p, itemID, 1) {
			return
		}
		d.crossMazeDoor(p, event.Object, event.Location, func() bool {
			if !dsHasItem(p, itemID, 1) {
				return false
			}
			p.Inventory().DeleteNumber(itemID, 1)
			p.SendMessage("The key disintegrates as it unlocks the door.")
			return true
		})
		return
	}

	if objectID == dsMagicDoorID && dsIndexOf(dsOfferings, itemID) >= 0 {
		event.Handled = true
		if stage < dsStageOziach || dsOracleState(p) < 2 || !dsHasItem(p, itemID, 1) {
			return
		}
		bit := dsIndexOf(dsOfferings, itemID)
		if dsOfferingsState(p)&(1<<bit) != 0 {
			p.SendMessage("You have already put that into the opening in the door.")
			return
		}
		p.Inventory().DeleteNumber(itemID, 1)
		p.SetAttribute(dsOfferingsAttr, dsOfferingsState(p)|(1<<bit))
		if sender := dsSenderOf(p); sender != nil {
			sender.SendVarbit(dsOfferingVarbits[bit], 1)
		}
		p.SendMessage([]string{
			"You put the silk into the opening in the door.",
			"You put the unfired bowl into the opening in the door.",
			"You put the Lobster pot into the opening in the door.",
			"You pour the Wizard's Mind Bomb into the opening in the door.",
		}[bit])
		if dsOfferingsState(p) == 15 {
			p.SetAttribute(dsAttrOracle, 3)
			token := &dsToken{player: p}
			d.actions[p] = token
			object := event.Object
			d.later(token, 1, func() {
				if d.actions[p] != token {
					return
				}
				delete(d.actions, p)
				p.SendMessage("The door opens...")
				at := event.Location
				if object != nil {
					at = object.Location()
					if sender := dsSenderOf(p); sender != nil {
						sender.SendPacket(protocol.EncodeLocAnim(object.ID(),
							at.X, at.Y, at.Z, object.Type(), object.Face(), 6636))
					}
				}
				d.crossMagicDoor(p, at)
			})
		}
		return
	}
	if itemID == dsPlankItemID && objectID == dsShipHoleID {
		d.repairShip(p)
		event.Handled = true
	}
}

// crossMazeDoor crosses a maze door: Doors opens it as
// live does and onOpen (spending a key) runs as it
// opens, returning false to keep it shut. Without that
// door, the player is walked one tile past the edge the
// door blocks (face 0 west, 1 north, 2 east, 3 south).
func (d *dragonSlayer) crossMazeDoor(p *game.Player, object plugins.GameObject, location game.Location, onOpen func() bool) {
	if d.doorWalks[p] != nil {
		return
	}
	if object != nil && dsPassThroughDoors[object.ID()] {
		if onOpen != nil && !onOpen() {
			return
		}
		request := &doors.DoorOpenEvent{Player: p, Object: object}
		d.api.EmitCustomEvent("door:open", request)
		if request.Handled {
			return
		}
		onOpen = nil
	}
	face := 0
	if object != nil {
		face = object.Face() & 0x3
	}
	pos := p.Location()
	if face == 0 || face == 2 {
		throughX := location.X + 1
		if face == 0 {
			throughX = location.X - 1
		}
		acrossX := throughX
		if pos.X != location.X {
			if pos.X < location.X {
				acrossX = location.X + 1
			} else {
				acrossX = location.X - 1
			}
		}
		d.walkAcross(p, game.Location{X: acrossX, Y: location.Y, Z: location.Z}, onOpen)
		return
	}
	throughY := location.Y - 1
	if face == 1 {
		throughY = location.Y + 1
	}
	acrossY := throughY
	if pos.Y != location.Y {
		if pos.Y < location.Y {
			acrossY = location.Y + 1
		} else {
			acrossY = location.Y - 1
		}
	}
	d.walkAcross(p, game.Location{X: location.X, Y: acrossY, Z: location.Z}, onOpen)
}

func dsWalkDirection(dx, dy int) int {
	switch {
	case dy > 0:
		return 0
	case dx > 0:
		return 1
	case dy < 0:
		return 2
	}
	return 3
}

// walkAcross walks the player to the tile across a door
// instead of teleporting: ForceMovement, walk animation
// 819, 30 client cycles and one tick per tile. onArrive
// runs only on landing and returns false to refuse it.
func (d *dragonSlayer) walkAcross(p *game.Player, to game.Location, onArrive func() bool) {
	if d.actions[p] != nil || d.doorWalks[p] != nil {
		return
	}
	from := p.Location()
	dx, dy := to.X-from.X, to.Y-from.Y
	ticks := max(1, abs(dx), abs(dy))
	movement := &game.ForceMovement{
		Start: from, Delta: game.Location{X: dx, Y: dy},
		Speed: 0, ReverseSpeed: 30 * ticks,
		Direction: dsWalkDirection(dx, dy), Animation: dsDoorWalkAnimation,
	}
	token := &dsToken{player: p}
	d.doorWalks[p] = token
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.SetForceMovement(movement)
	d.later(token, ticks, func() {
		if d.doorWalks[p] != token {
			return
		}
		delete(d.doorWalks, p)
		if p.ForceMovement() != movement {
			return
		}
		p.SetForceMovement(nil)
		if onArrive != nil && !onArrive() {
			return
		}
		game.MovePlayerTo(p, to)
	})
}

func (d *dragonSlayer) handleShipHoleClick(event *plugins.ObjectInteractionEvent) bool {
	d.repairShip(event.Player)
	return true
}

// claimShipGangplank: the Lady Lumbridge's gangplanks
// are this quest's, not the generic crossing's.
func (d *dragonSlayer) claimShipGangplank(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.ObjectID != dsGangplank15ID && request.ObjectID != dsGangplank16ID {
		return
	}
	if d.quest.GetStage(request.Player) < dsStageBoughtShip {
		request.Handled = true
		request.Player.SendMessage("The ship is not ready to sail yet.")
	}
	// Ned waits on deck; boarding does not start the voyage.
}

func (d *dragonSlayer) handleGangplankClick(event *plugins.ObjectInteractionEvent) bool {
	if d.quest.GetStage(event.Player) >= dsStageBoughtShip {
		return false
	}
	event.Player.SendMessage("You must buy the ship before boarding it.")
	return true
}

func (d *dragonSlayer) crossMagicDoor(p *game.Player, loc game.Location) {
	px := p.Location().X
	acrossX := loc.X - 1
	if px <= loc.X {
		acrossX = loc.X + 1
	}
	d.walkAcross(p, game.Location{X: acrossX, Y: loc.Y, Z: loc.Z}, nil)
}

func (d *dragonSlayer) handleMagicDoorClick(p *game.Player, object plugins.GameObject, location game.Location) {
	if dsOfferingsState(p) != 15 {
		p.SendMessage("You can't see any way to open the door.")
		return
	}
	if d.actions[p] != nil {
		return
	}
	at := location
	if object != nil {
		at = object.Location()
	}
	d.crossMagicDoor(p, at)
}

func (d *dragonSlayer) handleMelzarEntranceClick(p *game.Player, object plugins.GameObject, location game.Location) {
	at := location
	if object != nil {
		at = object.Location()
	}
	// The same exterior door on the building's east side
	// is the way out of the north-east ladder room.
	if p.Location().X < at.X {
		d.crossMazeDoor(p, object, at, nil)
		return
	}
	if d.quest.GetStage(p) < dsStageOziach || !d.dsHasKey(p, dsMazeKeyItemID) {
		p.SendMessage("This door is securely locked.")
		dsSound(p, dsMelzarLockedSound, 0)
		return
	}
	if d.actions[p] != nil || d.doorWalks[p] != nil {
		return
	}
	p.SendMessage("You use the key and the door opens.")
	d.crossMazeDoor(p, object, at, nil)
}

func (d *dragonSlayer) handleMazeDoorClick(p *game.Player, object plugins.GameObject, objectID int, location game.Location) {
	doorIndex := dsIndexOf(dsMazeDoors, objectID)
	if doorIndex < 0 {
		return
	}
	key := dsMazeKeys[doorIndex]
	if !dsHasItem(p, key, 1) {
		p.SendMessage("This door is securely locked.")
		return
	}
	if d.actions[p] != nil {
		return
	}
	at := location
	if object != nil {
		at = object.Location()
	}
	d.crossMazeDoor(p, object, at, func() bool {
		if !dsHasItem(p, key, 1) {
			return false
		}
		p.Inventory().DeleteNumber(key, 1)
		p.SendMessage("The key disintegrates as it unlocks the door.")
		return true
	})
}

// claimQuestDoor answers Doors' door:toggle event for
// the quest doors (Doors claims Open first).
func (d *dragonSlayer) claimQuestDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	p := request.Player
	id := request.ObjectID
	if request.Object != nil {
		id = request.Object.ID()
	}
	// The open leaf is gated like the closed wall.
	if id == dsShortcutOpenID {
		d.handleCrandorShortcutClick(p, request.Object)
		request.Handled = true
		return
	}
	if id != dsCrandorShortcutID && id != dsMagicDoorID && id != dsMelzarEntranceID &&
		id != dsMelzarExitDoorID && dsIndexOf(dsMazeDoors, id) < 0 {
		return
	}
	option := ""
	if request.Definition != nil {
		interactions := request.Definition.Interactions()
		if request.ClickType >= 1 && request.ClickType <= len(interactions) {
			option = interactions[request.ClickType-1]
		}
	}
	if option != "Open" {
		return
	}
	request.Handled = true
	switch {
	case id == dsCrandorShortcutID:
		d.handleCrandorShortcutClick(p, request.Object)
	case id == dsMagicDoorID:
		d.handleMagicDoorClick(p, request.Object, request.Location)
	case id == dsMelzarEntranceID:
		d.handleMelzarEntranceClick(p, request.Object, request.Location)
	case id == dsMelzarExitDoorID:
		d.handleMelzarExitDoorClick(p, request.Object, request.Location)
	default:
		d.handleMazeDoorClick(p, request.Object, id, request.Location)
	}
}

// handleMelzarExitDoorClick: brown exit doors are
// one-way from the room side into the maze/exit
// corridor; the other side is refused (claimed either
// way, so Doors cannot carry the player back through).
func (d *dragonSlayer) handleMelzarExitDoorClick(p *game.Player, object plugins.GameObject, location game.Location) {
	if object == nil {
		return
	}
	at := object.Location()
	var placement *struct{ x, y, z, exitX int }
	for i := range dsMelzarExitDoors {
		door := &dsMelzarExitDoors[i]
		if door.x == at.X && door.y == at.Y && door.z == at.Z {
			placement = door
			break
		}
	}
	if placement == nil {
		return
	}
	pos := p.Location()
	dx, dy := pos.X-placement.x, pos.Y-placement.y
	if abs(dx) > 1 || abs(dy) > 1 {
		return
	}
	if placement.exitX == 1 {
		if dx >= 0 {
			return
		}
	} else if dx < 0 {
		return
	}
	d.crossMazeDoor(p, object, location, nil)
}

// claimMelzarBasementLadder: the one-way basement entry
// keeps the climb animation by handing the real
// destination to Ladders' climbDown.
func (d *dragonSlayer) claimMelzarBasementLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.ObjectID != dsMelzarLadderID {
		return
	}
	if request.Object == nil || request.Object.Location() != dsMelzarBasementLadderTile {
		return
	}
	request.Handled = true
	destination := dsMelzarBasementTile
	d.api.EmitCustomEvent("ladders:climbDown", &ladders.ClimbEvent{
		Player: request.Player, Destination: &destination,
	})
}

func (d *dragonSlayer) studyMapPiece(event *plugins.PluginItemActionEvent) bool {
	for _, piece := range dsMapStudy {
		if piece.item == event.ItemID {
			d.rt.startTranscript(event.Player, 0, dsPage, piece.variant, nil)
			return true
		}
	}
	return false
}

// swapChest replaces a chest with its open/shut form,
// unless another player already swapped it.
func (d *dragonSlayer) swapChest(object plugins.GameObject, nextID int) plugins.GameObject {
	manager := d.api.GetObjectManager()
	if manager == nil || object == nil {
		return object
	}
	for _, existing := range manager.ObjectsAt(object.Location()) {
		if existing.ID() == nextID {
			return object
		}
	}
	manager.Deregister(object, true)
	var area *game.PrivateArea
	if placed, ok := object.(*game.GameObject); ok {
		area = placed.PrivateArea()
	}
	next := game.NewGameObject(nextID, object.Location(), object.Type(), object.Face(), area)
	manager.Register(next, true)
	return next
}

func (d *dragonSlayer) openChest(p *game.Player, object plugins.GameObject, openID int) {
	p.PerformAnimation(dsChestOpenAnimation, 0)
	dsSound(p, dsChestOpenSound, 0)
	d.swapChest(object, openID)
}

func (d *dragonSlayer) shutChest(p *game.Player, object plugins.GameObject, shutID int) {
	d.swapChest(object, shutID)
	dsSound(p, dsChestCloseSound, 0)
}

func dsNeedsOracleMap(p *game.Player) bool {
	return dsOracleState(p) >= 3 && !dsOwnsMapPiece(p, dsMapOracleItemID)
}

func (d *dragonSlayer) needsMelzarMap(p *game.Player) bool {
	return d.quest.GetStage(p) >= dsStageOziach && !dsOwnsMapPiece(p, dsMapMelzarItemID)
}

// Open: while the map is still inside, the Oracle
// chest's lid inscription plays first.
func (d *dragonSlayer) handleOracleChestOpen(event *plugins.ObjectInteractionEvent) bool {
	p, object := event.Player, event.Object
	if object == nil {
		return true
	}
	if !dsNeedsOracleMap(p) {
		d.openChest(p, object, dsOracleChestOpenID)
		return true
	}
	d.chestInUse[p] = object
	d.rt.startTranscriptSelect(p, 0, dsPage,
		"thalzar-s-map-piece-searching-the-chest", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var lid []definition.DialogueStep
			for _, step := range steps {
				if dsOracleLidSteps[step.ID] {
					lid = append(lid, step)
				}
			}
			return lid
		})
	return true
}

func (d *dragonSlayer) handleMelzarChestOpen(event *plugins.ObjectInteractionEvent) bool {
	if event.Object == nil {
		return true
	}
	event.Player.SendMessage("You open the chest.")
	d.openChest(event.Player, event.Object, dsMelzarChestOpenID)
	return true
}

// Search: the map piece in an item box as the lid shuts.
func (d *dragonSlayer) searchMapChest(event *plugins.ObjectInteractionEvent, variant, foundStep string, needsMap bool, mapItem int, nothing string) bool {
	p, object := event.Player, event.Object
	if object == nil {
		return true
	}
	if !needsMap {
		p.SendMessage(nothing)
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		dsGiveItem(p, mapItem)
		return true
	}
	d.chestInUse[p] = object
	d.rt.startTranscriptSelect(p, 0, dsPage, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.ID == foundStep {
					return []definition.DialogueStep{step}
				}
			}
			return nil
		})
	return true
}

func (d *dragonSlayer) handleOracleChestSearch(event *plugins.ObjectInteractionEvent) bool {
	return d.searchMapChest(event, "thalzar-s-map-piece-searching-the-chest", "X_Dgh7",
		dsNeedsOracleMap(event.Player), dsMapOracleItemID, "You find nothing useful.")
}

func (d *dragonSlayer) handleMelzarChestSearch(event *plugins.ObjectInteractionEvent) bool {
	return d.searchMapChest(event, "melzar-s-map-piece-searching-the-chest", "Cql70f",
		d.needsMelzarMap(event.Player), dsMapMelzarItemID, "You find nothing in the chest.")
}

func (d *dragonSlayer) handleMapChestClose(event *plugins.ObjectInteractionEvent) bool {
	if event.Object == nil {
		return true
	}
	shutID := dsMelzarChestShutID
	if event.ObjectID == dsOracleChestOpenID {
		shutID = dsOracleChestShutID
	}
	d.shutChest(event.Player, event.Object, shutID)
	return true
}

// handleMapChestStep plays the chest transcripts' own
// steps: lid inscription boxes, then open/found.
func (d *dragonSlayer) handleMapChestStep(event *game.NpcDialogueActionEvent) bool {
	p, stepID := event.Player, event.StepID
	if dsOracleLidSteps[stepID] {
		event.Box = &game.NpcDialogueBox{Statement: true}
		if stepID == "87eeuP" {
			event.After = func() {
				object := d.chestInUse[p]
				delete(d.chestInUse, p)
				if object != nil {
					d.openChest(p, object, dsOracleChestOpenID)
				}
			}
		}
		return true
	}
	var mapItem, shutID int
	switch stepID {
	case "X_Dgh7":
		mapItem, shutID = dsMapOracleItemID, dsOracleChestShutID
	case "Cql70f":
		mapItem, shutID = dsMapMelzarItemID, dsMelzarChestShutID
	default:
		return false
	}
	object := d.chestInUse[p]
	delete(d.chestInUse, p)
	if !dsGiveItem(p, mapItem) {
		event.Handled = true
		event.End = true
		return true
	}
	event.Box = &game.NpcDialogueBox{Items: []int{mapItem}}
	if object != nil {
		d.shutChest(p, object, shutID)
	}
	return true
}

// ---- Crandor ----

func (d *dragonSlayer) handleCrandorOpeningClick(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if d.scenes[p] != nil || d.actions[p] != nil {
		return true
	}
	if dsSaved(p, dsElvargSeenAttr) != 0 {
		game.MovePlayerTo(p, dsCrandorLairTile)
		return true
	}
	scene := d.newScene(p, true)
	scene.returnTile = dsCrandorLairTile
	d.scenes[p] = scene
	dsFreeze(p)
	dsFade(p, true)
	if sender := dsSenderOf(p); sender != nil {
		sender.SendVarbit(6719, 2)
		sender.SendVarbit(542, 1)
	}
	for axis := 0; axis < 5; axis++ {
		dsCameraShake(p, axis, 0, 0, 0)
	}
	// The player waits out of shot in the scene's
	// south-west corner; Elvarg appears facing west,
	// seven footsteps sound and she walks five tiles west.
	d.later(scene, 3, func() {
		game.MovePlayerTo(p, scene.sourceTile(2840, 9624, 0))
		scene.tia.PrivateArea.Area.Enter(p)
	})
	d.later(scene, 4, func() {
		scene.elvarg = d.sceneActor(scene, elvargIntroNPCID, 2854, 9638)
		if scene.elvarg != nil {
			face := scene.sourceTile(2840, 9639, 0)
			scene.elvarg.SetPositionToFace(&face)
		}
		dsCamera(p, scene, dsTile(2848, 9639, 475), dsTile(2856, 9650, 150), 232, true)
		dsFade(p, false)
	})
	d.later(scene, 7, func() {
		dsCamera(p, scene, dsTile(2848, 9639, 250), dsTile(2866, 9640, 150), 2, true)
	})
	d.later(scene, 9, func() {
		for step := 1; step <= 7; step++ {
			dsSound(p, dsElvargFootstepSound, 25*step)
		}
		if scene.elvarg != nil && scene.elvarg.MovementQueue() != nil {
			scene.elvarg.MovementQueue().AddSteps(scene.sourceTile(2849, 9638, 0))
		}
	})
	d.later(scene, 13, func() { dsFade(p, true) })
	d.later(scene, 16, func() {
		scene.cameraReleased = true
		if sender := dsSenderOf(p); sender != nil {
			if translator, ok := p.Session.(interface{ SendCameraTranslate(dx, dy int) }); ok {
				translator.SendCameraTranslate(2816-scene.tia.GetBaseX(), 9600-scene.tia.GetBaseY())
			}
		}
		p.SetAttribute(dsElvargSeenAttr, 1)
		scene.tia.PrivateArea.Area.Leave(p, false)
		game.MovePlayerTo(p, scene.returnTile)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(true)
		}
		if combat := p.GetCombat(); combat != nil {
			combat.SetUntargetable(true)
		}
		token := &dsToken{player: p}
		d.actions[p] = token
		d.later(token, 1, func() {
			if d.actions[p] == token {
				dsFade(p, false)
			}
		})
		d.later(token, 4, func() {
			if d.actions[p] != token {
				return
			}
			delete(d.actions, p)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := p.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
			if sender := dsSenderOf(p); sender != nil {
				sender.SendCameraUnlock(false)
				sender.SendCameraReset()
				sender.SendInterfaceRemoval()
				sender.CloseSubInterface(dsSceneOverlayUID)
			}
		})
	})
	return true
}

// climbCrandorRope: both tiles are plane 0; the lair is
// the map's +6400 underground copy, so the side the
// player is on decides the destination.
func (d *dragonSlayer) climbCrandorRope(p *game.Player) {
	if d.scenes[p] != nil || d.actions[p] != nil {
		return
	}
	inLair := p.Location().Y >= 6400
	if inLair {
		game.MovePlayerTo(p, dsCrandorSurfaceTile)
	} else {
		game.MovePlayerTo(p, dsCrandorLairTile)
	}
	// The diary route: through the secret wall, past the
	// demons, then this rope to the surface.
	if inLair && p.GetAttribute(dsAttrShortcut) == true {
		d.api.EmitCustomEvent("dragon-slayer:crandor-visited",
			map[string]any{"player": p})
	}
}

// dsOnCrandor: Crandor surface plus the dungeon north
// of the secret wall; the Karamja side is y<=9600.
func dsOnCrandor(p *game.Player) bool {
	at := p.Location()
	if at.Z != 0 {
		return false
	}
	return (at.X >= 2810 && at.X <= 2872 && at.Y >= 3228 && at.Y <= 3312) ||
		(at.X >= 2821 && at.X <= 2872 && at.Y >= 9601 && at.Y <= 9663)
}

func dsOpenCrandorShortcut(p *game.Player) {
	if p.GetAttribute(dsAttrShortcut) == true {
		return
	}
	p.SetAttribute(dsAttrShortcut, true)
	if sender := dsSenderOf(p); sender != nil {
		sender.SendVarbit(dsShortcutVarbit, 1)
	}
}

// unlockShortcutAfterLeaving: sailing to Crandor then
// teleporting out (or dying) without opening the secret
// entrance unlocks it by itself. Private scenes are not
// the island.
func (d *dragonSlayer) unlockShortcutAfterLeaving(p *game.Player) {
	if d.quest.GetStage(p) != dsStageCrandor || dsSaved(p, dsElvargKilledAttr) != 0 {
		return
	}
	if p.GetAttribute(dsAttrShortcut) == true || dsOnCrandor(p) {
		return
	}
	if d.scenes[p] != nil || d.actions[p] != nil || p.PrivateArea() != nil {
		return
	}
	dsOpenCrandorShortcut(p)
}

func (d *dragonSlayer) handleCrandorShortcutClick(p *game.Player, object plugins.GameObject) {
	if d.quest.GetStage(p) < dsStageCrandor {
		return
	}
	if p.GetAttribute(dsAttrShortcut) != true {
		p.SendMessage("You found a secret door.<br>You remember where the secret door is for future reference.")
	}
	dsOpenCrandorShortcut(p)
	d.api.EmitCustomEvent("dragon-slayer:crandor-wall", map[string]any{"player": p})
	// Doors swings the wall open, walks the player
	// across and shuts it.
	if object != nil {
		d.api.EmitCustomEvent("door:open", &doors.DoorOpenEvent{Player: p, Object: object})
	}
}

func (d *dragonSlayer) handleCrandorRopeClick(event *plugins.ObjectInteractionEvent) bool {
	d.climbCrandorRope(event.Player)
	return true
}

func (d *dragonSlayer) handleMapSquareChange(event *plugins.PlayerMapSquareChangeEvent) {
	if event != nil && event.Player != nil {
		d.unlockShortcutAfterLeaving(event.Player)
	}
}

// claimCrandorRope claims the rope's Climb before
// Ladders' generic prompt can guess a plane.
func (d *dragonSlayer) claimCrandorRope(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil ||
		request.ObjectID != dsCrandorRopeID {
		return
	}
	request.Handled = true
	d.climbCrandorRope(request.Player)
}

// handleCrandorWallClick is the low wall between the
// entrance rope and Elvarg's chamber.
func (d *dragonSlayer) handleCrandorWallClick(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if d.scenes[p] != nil || d.actions[p] != nil {
		return true
	}
	entering := p.Location().X < 2846
	if entering && d.quest.GetStage(p) < dsStageOziach {
		p.SendMessage("You have no reason to enter the dragon's lair.")
		return true
	}
	elvargAlive := dsSaved(p, dsElvargKilledAttr) == 0
	if entering && elvargAlive {
		d.api.EmitCustomEvent("elvarg:enter", map[string]any{
			"player": p, "handled": false, "aggressive": false,
		})
	}
	p.SendTypedMessage(protocol.ChatTypeSpam, "You climb over the low wall.", "")
	// The wall is two tiles long; cross on the clicked row.
	y := dsCrandorWallY
	if event.Location.Y != 0 {
		y = event.Location.Y
	} else if event.Object != nil {
		y = event.Object.Location().Y
	}
	startX, endX, direction := 2847, 2845, 3
	if entering {
		startX, endX, direction = 2845, 2847, 1
	}
	start := game.Location{X: startX, Y: y, Z: 0}
	end := game.Location{X: endX, Y: y, Z: 0}
	token := &dsToken{player: p}
	d.actions[p] = token
	game.MovePlayerTo(p, start)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.SetForceMovement(&game.ForceMovement{
		Start: start, Delta: game.Location{X: end.X - start.X},
		Speed: 30, ReverseSpeed: 94, Direction: direction, Animation: 839,
	})
	p.PerformAnimation(839, 30)
	// Live moves the player as the jump starts, and
	// Elvarg breathes the next tick.
	if entering && elvargAlive {
		d.later(token, 1, func() {
			if d.actions[p] == token {
				d.api.EmitCustomEvent("elvarg:enter", map[string]any{
					"player": p, "handled": false, "aggressive": true, "entering": true,
				})
			}
		})
	}
	d.later(token, 4, func() {
		if d.actions[p] != token {
			return
		}
		delete(d.actions, p)
		p.SetForceMovement(nil)
		game.MovePlayerTo(p, end)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if entering && elvargAlive {
			d.api.EmitCustomEvent("elvarg:enter", map[string]any{
				"player": p, "handled": false, "aggressive": true,
			})
		} else if !entering {
			d.api.EmitCustomEvent("elvarg:leave", map[string]any{"player": p})
		}
	})
	return true
}

// ---- ship repair ----

func (d *dragonSlayer) repairShip(p *game.Player) {
	stage := d.quest.GetStage(p)
	if stage >= dsStageCrandor {
		if dsSaved(p, dsAttrShortcut) != 0 {
			p.SendMessage("You don't need to mess about with broken ships now that you have found the secret passage from Karamja.")
		} else {
			p.SendMessage("The ship doesn't need repairing.")
		}
		return
	}
	if stage < dsStageBoughtShip || stage >= dsStageRepair3 {
		p.SendMessage("The ship doesn't need repairing.")
		return
	}
	if !dsHasItem(p, dsPlankItemID, 1) {
		p.SendMessage("You'll need to use wooden planks on this hole to patch it up.")
		return
	}
	if !dsHasItem(p, dsSteelNailsItemID, 30) {
		p.SendMessage("You need 30 steel nails to attach the plank with.")
		return
	}
	if !dsHasItem(p, dsHammerItemID, 1) {
		p.SendMessage("You need a hammer to attach the plank with.")
		return
	}
	if d.actions[p] != nil {
		return
	}
	token := &dsToken{player: p}
	d.actions[p] = token
	p.PerformAnimation(3676, 0)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	d.later(token, 2, func() {
		if d.actions[p] != token {
			return
		}
		delete(d.actions, p)
		if queue := p.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if d.quest.GetStage(p) != stage || !dsHasItem(p, dsPlankItemID, 1) ||
			!dsHasItem(p, dsSteelNailsItemID, 30) || !dsHasItem(p, dsHammerItemID, 1) {
			return
		}
		p.Inventory().DeleteNumber(dsPlankItemID, 1)
		p.Inventory().DeleteNumber(dsSteelNailsItemID, 30)
		next := dsStageRepair3
		switch stage {
		case dsStageBoughtShip:
			next = dsStageRepair1
		case dsStageRepair1:
			next = dsStageRepair2
		}
		d.quest.SetStage(p, next)
		d.syncState(p)
		text := "You nail a final plank over the hole. You have successfully patched the hole in the ship."
		if next != dsStageRepair3 {
			more := "one more plank"
			if next == dsStageRepair1 {
				more = "more planks"
			}
			text = "You nail a plank over the hole, but you still need " + more +
				" to close the hole completely."
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.StartDialogues(
				game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
		}
	})
}

// ---- Melzar's Maze area + combat ----

// melzarMazeArea: all three floors (and the basement)
// play "The Maze"; its process shouts Melzar's fight
// lines.
func (d *dragonSlayer) melzarMazeArea() *game.Area {
	boundaries := []game.Boundary{
		game.NewBoundary(2921, 2940, 3238, 3259, 0),
		game.NewBoundary(2921, 2940, 3238, 3259, 1),
		game.NewBoundary(2921, 2940, 3238, 3259, 2),
		game.NewBoundary(2921, 2940, 9638, 9659, 0),
	}
	area := game.NewArea("MelzarMazeArea", boundaries)
	area.MusicTrackHook = func(player *game.Player) (int, bool) {
		return dsMelzarMazeTrack, true
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.AsNPC() != nil {
			d.shoutInFight(actor.AsNPC())
		}
	}
	return area
}

// melzarFightLines reads the transcript's four overhead
// lines for the fight, once.
func (d *dragonSlayer) melzarFightLines() []string {
	if d.shoutsLoaded {
		return d.melzarShouts
	}
	d.shoutsLoaded = true
	record := d.rt.transcriptRecord(dsPage)
	if record == nil {
		return nil
	}
	for _, step := range record.Variants[dsMelzarFightVariant] {
		for _, option := range step.Options {
			for _, branch := range option.Steps {
				if branch.Presentation == "overhead" && branch.Text != "" {
					d.melzarShouts = append(d.melzarShouts, branch.Text)
				}
			}
		}
	}
	return d.melzarShouts
}

func (d *dragonSlayer) shoutInFight(npc *game.NPC) {
	if npc.ContentID() != melzarNPCID {
		return
	}
	if npc.Hitpoints <= 0 || npc.GetCombat() == nil || npc.GetCombat().Target() == nil {
		return
	}
	lines := d.melzarFightLines()
	if len(lines) == 0 || rand.Float64() >= 1.0/3.0 {
		return
	}
	npc.ForceChat(lines[rand.Intn(len(lines))])
}

// melzarSpell wraps one standard spell as Melzar casts
// it: his cast animation/projectile/flight, damage
// capped at his max hit 5, hit timed to the projectile.
type melzarSpell struct {
	game.CombatSpell
	anim       int
	projectile int
	start      int
	endAtOne   int
	hitDelay   int
}

func (s *melzarSpell) MaximumHit() int {
	if max := s.CombatSpell.MaximumHit(); max < 5 {
		return max
	}
	return 5
}

func (s *melzarSpell) HitDelay() int { return s.hitDelay }

func (s *melzarSpell) StartCast(caster, target *game.Mobile) {
	caster.PerformAnimation(s.anim, 0)
	speed := game.ArrivalCycles(caster, target, s.endAtOne-10, 10)
	var source, victim game.ProjectileMobile
	if npc := caster.AsNPC(); npc != nil {
		source = npc
	} else if player := caster.AsPlayer(); player != nil {
		source = player
	}
	if player := target.AsPlayer(); player != nil {
		victim = player
	} else if npc := target.AsNPC(); npc != nil {
		victim = npc
	}
	if source != nil && victim != nil {
		game.CreateProjectile(source, victim, s.projectile, s.start, speed, 43, 31).
			SendProjectile()
	}
}

// melzarSpells builds the three wrapped spells (Fire
// Strike, Curse, Weaken) from the registered bases.
func melzarSpells() (fireStrike, curse, weaken *melzarSpell) {
	build := func(spellID, anim, projectile, start, endAtOne int) *melzarSpell {
		base := game.GetCombatSpell(spellID)
		if base == nil {
			return nil
		}
		return &melzarSpell{
			CombatSpell: base, anim: anim, projectile: projectile,
			start: start, endAtOne: endAtOne, hitDelay: -1,
		}
	}
	return build(1158, 9144, 100, 51, 61),
		build(1161, 11428, 109, 51, 90),
		build(1157, 11426, 106, 44, 60)
}

// castAt copies a spell with its hit delay timed to its
// own projectile's flight to this target.
func melzarCastAt(spell *melzarSpell, npc *game.NPC, target *game.Mobile) *melzarSpell {
	if spell == nil {
		return nil
	}
	cast := *spell
	cast.hitDelay = game.TicksToLand(
		game.ArrivalCycles(npc, target, spell.endAtOne-10, 10))
	return &cast
}

// melzarPlan is one rolled attack: a spell, the cabbage
// cast, a kick, or walking in (approach).
type melzarPlan struct {
	spell    *melzarSpell
	cabbage  bool
	kick     bool
	approach bool
}

type melzarPlanEntry struct {
	plan   melzarPlan
	target *game.Mobile
}

type melzarAttackRow struct {
	under         int
	spell         *melzarSpell
	cabbage       bool
	unlessLowered int // skill index, -1 for none
}

func melzarLowered(target *game.Mobile, skill int) bool {
	player := target.AsPlayer()
	if player == nil || player.Skills() == nil {
		return false
	}
	skills := player.Skills()
	return skills.CurrentLevel(skill) < skills.MaxLevel(skill)
}

// rollMelzarAttack rolls LostCity's tables on 0-127:
// the first row the roll is under whose stat (if any)
// the player still has at full wins.
func rollMelzarAttack(target *game.Mobile, table []melzarAttackRow, otherwise melzarPlan) melzarPlan {
	roll := rand.Intn(128)
	for _, row := range table {
		if roll >= row.under {
			continue
		}
		if row.unlessLowered >= 0 && melzarLowered(target, row.unlessLowered) {
			continue
		}
		return melzarPlan{spell: row.spell, cabbage: row.cabbage}
	}
	return otherwise
}

func (d *dragonSlayer) melzarPlanFor(npc *game.NPC) melzarPlan {
	var target *game.Mobile
	if npc.GetCombat() != nil {
		target = npc.GetCombat().Target()
	}
	beside := target != nil && dsDistance(npc.Location(), target.Location()) <= 1
	if kept := d.melzarPlans[npc]; kept != nil && kept.target == target &&
		!(kept.plan.approach && beside) {
		return kept.plan
	}
	fireStrike, curse, weaken := melzarSpells()
	var plan melzarPlan
	if beside {
		plan = rollMelzarAttack(target, []melzarAttackRow{
			{under: 20, spell: weaken, unlessLowered: game.SkillStrength},
			{under: 40, spell: curse, unlessLowered: game.SkillDefence},
			{under: 60, spell: fireStrike, unlessLowered: -1},
			{under: 80, cabbage: true, unlessLowered: -1},
		}, melzarPlan{kick: true})
	} else {
		plan = rollMelzarAttack(target, []melzarAttackRow{
			{under: 8, spell: weaken, unlessLowered: game.SkillStrength},
			{under: 16, spell: fireStrike, unlessLowered: -1},
			{under: 24, cabbage: true, unlessLowered: -1},
		}, melzarPlan{approach: true})
	}
	// Without the magic plugin's registered spells a
	// spell plan degrades to the table's otherwise.
	if !plan.kick && !plan.cabbage && !plan.approach && plan.spell == nil {
		if beside {
			plan = melzarPlan{kick: true}
		} else {
			plan = melzarPlan{approach: true}
		}
	}
	d.melzarPlans[npc] = &melzarPlanEntry{plan: plan, target: target}
	return plan
}

// dsDistance is the Chebyshev tile distance.
func dsDistance(a, b game.Location) int {
	return max(abs(a.X-b.X), abs(a.Y-b.Y))
}

// castCabbage drops a cabbage on a free tile near
// Melzar in a puff of smoke; it deals no damage and
// stops the player attacking him.
func (d *dragonSlayer) castCabbage(npc *game.NPC, target *game.Mobile) {
	npc.PerformAnimation(710, 0)
	npc.PerformGraphic(177, 92, 0)
	if player := target.AsPlayer(); player != nil &&
		player.GetCombat() != nil && player.GetCombat().Target() != nil &&
		player.GetCombat().Target().AsNPC() == npc {
		player.GetCombat().Reset()
	}
	d.later(npc, 1, func() {
		tile, ok := dsCabbageTile(npc)
		player := target.AsPlayer()
		if !ok || player == nil {
			return
		}
		dsDropItem(player, dsCabbageItemID, tile)
		if sender := dsSenderOf(player); sender != nil {
			sender.SendGraphic(86, 124, 0, tile.X, tile.Y, tile.Z)
		}
	})
}

// dsCabbageTile picks a random tile 1-7 from Melzar
// inside the maze basement bounds (wall-blind; see the
// file header).
func dsCabbageTile(npc *game.NPC) (game.Location, bool) {
	at := npc.Location()
	seen := map[[2]int]bool{{at.X, at.Y}: true}
	queue := []game.Location{at}
	var tiles []game.Location
	for len(queue) > 0 {
		here := queue[0]
		queue = queue[1:]
		for _, step := range [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
			x, y := here.X+step[0], here.Y+step[1]
			if seen[[2]int{x, y}] || max(abs(x-at.X), abs(y-at.Y)) > 7 {
				continue
			}
			if x < 2921 || x > 2940 || y < 9638 || y > 9659 {
				continue
			}
			seen[[2]int{x, y}] = true
			tile := game.Location{X: x, Y: y, Z: at.Z}
			queue = append(queue, tile)
			if max(abs(x-at.X), abs(y-at.Y)) >= 1 {
				tiles = append(tiles, tile)
			}
		}
	}
	if len(tiles) == 0 {
		return game.Location{}, false
	}
	return tiles[rand.Intn(len(tiles))], true
}

// melzarCombat is MelzarCombat: Fire Strike, Curse,
// Weaken, the cabbage spell or (beside the player) a
// kick, on LostCity's tables. Built for each attack.
type melzarCombat struct {
	game.CombatMethod
	d    *dragonSlayer
	npc  *game.NPC
	made *melzarPlan
}

func (m *melzarCombat) plan() melzarPlan {
	if m.npc == nil {
		return melzarPlan{kick: true}
	}
	return m.d.melzarPlanFor(m.npc)
}

func (m *melzarCombat) current() melzarPlan {
	if m.made != nil {
		return *m.made
	}
	return m.plan()
}

func (m *melzarCombat) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	plan := m.d.melzarPlanFor(npc)
	if plan.approach {
		plan = melzarPlan{kick: true}
	}
	m.made = &plan
	switch {
	case plan.kick:
		npc.PerformAnimation(423, 0)
	case plan.cabbage:
		m.d.castCabbage(npc, target)
	default:
		if cast := melzarCastAt(plan.spell, npc, target); cast != nil {
			npc.GetCombat().SetCastSpell(cast)
		}
		m.CombatMethod.Start(attacker, target)
	}
}

func (m *melzarCombat) Type() game.CombatType {
	plan := m.current()
	if plan.kick || plan.approach {
		return game.CombatTypeMelee
	}
	return m.CombatMethod.Type()
}

func (m *melzarCombat) AttackDistance(attacker *game.Mobile) int {
	plan := m.current()
	if plan.kick || plan.approach {
		return 1
	}
	return m.CombatMethod.AttackDistance(attacker)
}

func (m *melzarCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	plan := m.current()
	if plan.kick {
		return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 1)}
	}
	if plan.cabbage {
		return []*game.PendingHit{}
	}
	return m.CombatMethod.Hits(attacker, target)
}

func (m *melzarCombat) AttackSpeed(attacker *game.Mobile) int {
	if m.current().cabbage {
		return 5
	}
	return 4
}

func (m *melzarCombat) Finished(attacker, target *game.Mobile) {
	if npc := attacker.AsNPC(); npc != nil {
		delete(m.d.melzarPlans, npc)
		if npc.GetCombat() != nil {
			npc.GetCombat().SetCastSpell(nil)
		}
	}
}

// ---- NPC deaths: Wormbrain's map piece and Elvarg ----

func (d *dragonSlayer) owedWormbrainMap(p *game.Player) bool {
	return d.quest.GetStage(p) >= dsStageOziach &&
		dsAskedAbout(p, dsInstructionWormbrain) &&
		!dsOwnsMapPiece(p, dsMapWormbrainID)
}

// withholdWormbrainMap keeps Wormbrain's guaranteed map
// piece off the floor for anyone not owed one.
func (d *dragonSlayer) withholdWormbrainMap(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || event.NpcID != wormbrainNPCID || event.Context == nil {
		return
	}
	if event.Player == nil || !d.owedWormbrainMap(event.Player) {
		if event.Context.HandledItemIDs == nil {
			event.Context.HandledItemIDs = map[int]bool{}
		}
		event.Context.HandledItemIDs[dsMapWormbrainID] = true
	}
}

func (d *dragonSlayer) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	killer, npcID := event.Killer, event.NpcID
	stage := d.quest.GetStage(killer)

	if dsElvargIDs[npcID] {
		if stage != dsStageCrandor || dsSaved(killer, dsElvargKilledAttr) != 0 {
			return
		}
		area := killer.PrivateArea()
		at := event.Location
		if event.NPC != nil {
			at = event.NPC.Location()
		}
		body := game.NewGameObject(dsElvargBodyID, at, 10, 1, area)
		if manager := d.api.GetObjectManager(); manager != nil {
			manager.Register(body, true)
		}
		token := &dsToken{player: killer}
		d.actions[killer] = token
		killer.SetAttribute(dsElvargKilledAttr, 1)
		if queue := killer.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.SetBlockMovement(true)
		}
		if combat := killer.GetCombat(); combat != nil {
			combat.SetUntargetable(true)
		}
		// The player is walked to the tile west of her
		// head, turns to it and cuts.
		cutX := at.X + dsElvargFootprint
		if at.X-1 >= dsLairWestX {
			cutX = at.X - 1
		}
		cutTile := game.Location{X: cutX, Y: at.Y + 1, Z: at.Z}
		d.later(token, 1, func() {
			if sender := dsSenderOf(killer); sender != nil {
				sender.SendVarp(dsVarp, 9)
			}
			if d.actions[killer] == token {
				dsWalkToHeadCut(killer, cutTile)
			}
		})
		d.later(token, 4, func() {
			if d.actions[killer] != token {
				return
			}
			dsLandHeadCut(killer, cutTile)
			face := game.Location{X: at.X, Y: at.Y + 1, Z: at.Z}
			killer.SetPositionToFace(&face)
		})
		d.later(token, 5, func() {
			if d.actions[killer] != token {
				return
			}
			dsLandHeadCut(killer, cutTile)
			killer.PerformAnimation(6654, 0)
			dsSound(killer, dsHeadCutSound, 35)
		})
		d.later(token, 11, func() {
			if d.actions[killer] != token {
				return
			}
			if manager := d.api.GetObjectManager(); manager != nil {
				manager.Deregister(body, true)
				headless := game.NewGameObject(dsElvargHeadlessID, at, 10, 1, area)
				manager.Register(headless, true)
			}
			killer.PerformAnimation(6655, 0)
			if !dsHasItem(killer, dsElvargsHeadItemID, 1) {
				if killer.Inventory() != nil && killer.Inventory().IsFull() {
					dsDropItem(killer, dsElvargsHeadItemID, at)
				} else {
					dsGiveItem(killer, dsElvargsHeadItemID)
				}
			}
			killer.SendMessage("You cut off Elvarg's head as proof of your victory!")
			dsSound(killer, dsHeadOffSound, 0)
			d.dsSendSong(killer, dsSilenceTrack)
			if sender := dsSenderOf(killer); sender != nil {
				sender.SendJingle(267, 0)
			}
			// Seq 6655 is 10.0 ticks in the cache: the
			// player is held to its end.
			d.later(token, 10, func() {
				delete(d.actions, killer)
				if queue := killer.MovementQueue(); queue != nil {
					queue.SetBlockMovement(false)
				}
				if combat := killer.GetCombat(); combat != nil {
					combat.SetUntargetable(false)
				}
			})
		})
		return
	}

	if npcID == wormbrainNPCID && d.owedWormbrainMap(killer) {
		killer.SendMessage("Wormbrain drops a map piece on the floor.")
	}
}

// dsWalkToHeadCut glides the player toward the cutting
// tile in the ticks before the turn.
func dsWalkToHeadCut(p *game.Player, to game.Location) {
	from := p.Location()
	dx, dy := to.X-from.X, to.Y-from.Y
	tiles := max(abs(dx), abs(dy))
	if tiles == 0 || tiles > 10 || from.Z != to.Z {
		return
	}
	ticks := min(tiles, 3)
	p.SetForceMovement(&game.ForceMovement{
		Start: from, Delta: game.Location{X: dx, Y: dy},
		Speed: 0, ReverseSpeed: 30 * ticks,
		Direction: dsWalkDirection(dx, dy), Animation: dsDoorWalkAnimation,
	})
}

func dsLandHeadCut(p *game.Player, to game.Location) {
	if p.ForceMovement() != nil {
		p.SetForceMovement(nil)
	}
	if p.Location() != to {
		game.MovePlayerTo(p, to)
	}
}

// ---- registration ----

func (d *dragonSlayer) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		d.syncState(event.Player)
	}
}

func (d *dragonSlayer) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		d.cleanup(event.Player)
	}
}

func (d *dragonSlayer) handleDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event != nil && event.Player != nil {
		d.cleanup(event.Player)
	}
}

func registerDragonSlayer(rt *runtime, api *plugins.Api) *dragonSlayer {
	d := &dragonSlayer{
		rt: rt, api: api,
		scenes:       make(map[*game.Player]*dsScene),
		actions:      make(map[*game.Player]*dsToken),
		doorWalks:    make(map[*game.Player]*dsToken),
		pendingStart: make(map[*game.Player]bool),
		chestInUse:   make(map[*game.Player]plugins.GameObject),
		melzarPlans:  make(map[*game.NPC]*melzarPlanEntry),
	}
	rt.dragonSlayer = d
	scrollItem := dsElvargsHeadItemID
	jingle := 152
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "dragon_slayer_i",
		Name:            "Dragon Slayer I",
		VarpID:          dsVarp,
		HasVarp:         true,
		VarpValue:       d.wireStage,
		StartedValue:    intPtr(dsStageGuildmaster),
		CompletionValue: intPtr(dsStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillStrength, Amount: 18650, Label: "Strength"},
			{SkillID: game.SkillDefence, Amount: 18650, Label: "Defence"},
		},
		ScrollItemID:       &scrollItem,
		CompletionJingleID: &jingle,
		OtherRewards: []string{
			"Ability to equip Rune and",
			"Dragon Platebodies",
		},
		BuildJournal: d.journal,
		OnReward:     d.reward,
	})
	for _, key := range []string{dsOfferingsAttr, dsInstructionsAttr, dsNedKnowsAttr,
		dsElvargSeenAttr, dsElvargKilledAttr, dsExplainedAttr} {
		api.PersistAttribute(key, 0)
	}
	api.RegisterArea(d.melzarMazeArea())
	api.RegisterNpcCombatMethodProvider([]int{melzarNPCID},
		func(npc *game.NPC) any {
			return &melzarCombat{CombatMethod: game.MagicMethod, d: d, npc: npc}
		}, false)
	api.PersistAttribute(dsAttrOracle, 0)
	api.PersistAttribute(dsAttrNedAsked)
	api.PersistAttribute(dsAttrOziachCongrats)
	api.PersistAttribute(dsAttrShortcut)

	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", d.handleDialogueLine)
	api.OnPlayerLogin(d.handleLogin)
	api.OnPlayerMapSquareChange(d.handleMapSquareChange)
	api.OnPlayerLogout(d.handleLogout)
	api.OnPlayerDisconnect(d.handleDisconnect)
	api.OnCustomEvent("npc-dialogue:action", d.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:menu", d.guildmasterOtherOptions)
	api.OnItemOnItem(d.handleItemOnItem, nil)
	api.OnItemOnObject(d.handleItemOnObject, nil)
	api.OnObjectFirstClick([]int{dsShipHoleID}, d.handleShipHoleClick)
	api.OnObjectFirstClick([]int{dsGangplank15ID, dsGangplank16ID}, d.handleGangplankClick)
	api.OnCustomEvent("ladders:climb", d.claimShipGangplank)
	api.OnCustomEvent("ladders:climb", d.claimCrandorRope)
	api.OnCustomEvent("ladders:climb", d.claimMelzarBasementLadder)
	api.OnCustomEvent("door:toggle", d.claimQuestDoor)
	api.OnObjectFirstClick([]int{dsMagicDoorID}, func(event *plugins.ObjectInteractionEvent) bool {
		d.handleMagicDoorClick(event.Player, event.Object, event.Location)
		return true
	})
	api.OnObjectFirstClick([]int{dsMelzarEntranceID}, func(event *plugins.ObjectInteractionEvent) bool {
		d.handleMelzarEntranceClick(event.Player, event.Object, event.Location)
		return true
	})
	api.OnObjectFirstClick([]int{dsMelzarExitDoorID}, func(event *plugins.ObjectInteractionEvent) bool {
		d.handleMelzarExitDoorClick(event.Player, event.Object, event.Location)
		return true
	})
	api.OnObjectFirstClick(dsMazeDoors, func(event *plugins.ObjectInteractionEvent) bool {
		d.handleMazeDoorClick(event.Player, event.Object, event.ObjectID, event.Location)
		return true
	})
	api.OnItemActionNamed("Map part", map[string]plugins.ItemActionHandler{
		"Study": d.studyMapPiece,
	}, nil)
	api.OnObjectFirstClick([]int{dsOracleChestShutID}, d.handleOracleChestOpen)
	api.OnObjectFirstClick([]int{dsOracleChestOpenID}, d.handleOracleChestSearch)
	api.OnObjectFirstClick([]int{dsMelzarChestShutID}, d.handleMelzarChestOpen)
	api.OnObjectFirstClick([]int{dsMelzarChestOpenID}, d.handleMelzarChestSearch)
	api.OnObjectSecondClick([]int{dsOracleChestOpenID, dsMelzarChestOpenID}, d.handleMapChestClose)
	api.OnObjectFirstClick([]int{dsCrandorOpeningID}, d.handleCrandorOpeningClick)
	api.OnObjectFirstClick([]int{dsCrandorRopeID}, d.handleCrandorRopeClick)
	api.OnObjectFirstClick([]int{dsCrandorWallID}, d.handleCrandorWallClick)
	api.OnObjectFirstClick([]int{dsCrandorShortcutID}, func(event *plugins.ObjectInteractionEvent) bool {
		d.handleCrandorShortcutClick(event.Player, event.Object)
		return true
	})
	api.OnNpcDeath(d.handleNpcDeath)
	api.OnCustomEvent("npc-drops:context", d.withholdWormbrainMap)
	return d
}
