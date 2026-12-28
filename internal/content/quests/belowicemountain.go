package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Below Ice Mountain (BelowIceMountain.Quest.js, 2,042
// lines; capture 1636). Words come from
// npc-dialogues.json; this file supplies the Willow /
// Marley / Checkal / Atlas / Burntof / Cook / Charlie /
// Ramarno variant selectors and prose-condition answers,
// the 16-quest-point start, the three recruitments
// (Checkal's Atlas training montage instance and flex
// emote, Marley's steak sandwich through the Cook and
// the knife/bread/meat CreationMenu, Burntof's drink
// and rock-paper-scissors scene), the ruins-entrance
// cutscene (fuse, explosion, rubble, Marley's tripwire),
// the Ancient Guardian arena instance (combat or the
// four structural pillars), Willow's bag, Ramarno's
// arrival and the completion that flips Camdozaal
// access (the ruins entrance morph and the post-quest
// Ramarno dialogue; registering the quest also flips
// the below_ice_mountain readers from fail-closed to
// the player's real stage). Registered before Shield
// of Arrav, which stays last among the Varrock-sharing
// quests. The capture tables (workout timeline +
// rebuild templates) are transcribed by generator in
// belowicemountain_data.go with their source hashes;
// no verbatim JSON import.
//
// Named gaps: Go has no player NPC-transformation
// state (appearance.go), so the entrance cutscene's
// Marley stretch plays untransformed where upstream
// swaps the player to Marley's model (the Demon Slayer
// precedent). MovementQueue.addFirstStep has no Go
// form, so scripted actor walks ride AddSteps (the
// QuestScenes precedent). The session has no exported
// sendSong, so scene songs go out as the play-song
// packet with the audio:play-song event. The guardian
// arena's contains() playable-room restriction has no
// Area hook form; the template holes stay blocked
// through the instance clip grid instead. NPC
// setFlag("combat:no-regen") has no Go flag store on
// mobiles, so the guardian regenerates as a normal
// NPC. The training line lookup reads the transcript
// record through the runtime seam; with no record
// installed the Atlas lines are dropped (the montage
// still plays and completes).

const (
	bimVarp            = 2951
	bimMainVarbit      = 12063
	bimMarleyVarbit    = 12064
	bimCheckalVarbit   = 12065
	bimBurntofVarbit   = 12066
	bimRewardVarbit    = 12067
	bimFlexVarbit      = 12062
	bimWorkoutVarbit   = 12131
	bimRamarnoVarbit   = 12068
	bimQuestPointsReq  = 16
	bimPage            = "Below Ice Mountain"
	bimEntranceVariant = "the-ruins-of-camdozaal-talking-to-willow"

	bimStageStarted      = 1
	bimStageRecruited    = 2
	bimStageGuardian     = 3
	bimStageGuardianDead = 4
	bimStageComplete     = 5

	bimMemberNone       = 0
	bimMemberInProgress = 5
	bimMemberRecruited  = 40

	willowNPCID          = 10655 // Willow
	marleyNPCID          = 10656 // Marley
	checkalNPCID         = 10657 // Checkal
	atlasNPCID           = 10658 // Atlas
	burntofNPCID         = 10659 // Burntof
	burntof2NPCID        = 10660 // Burntof
	willow2NPCID         = 10661 // Willow (scene)
	marley2NPCID         = 10662 // Marley (scene)
	checkal2NPCID        = 10663 // Checkal (scene)
	burntof3NPCID        = 10664 // Burntof (scene)
	guardianAwakeNPCID   = 10665 // Ancient Guardian (awakening)
	fuseNPCID            = 10667 // <col=00ffff>Fuse</col>
	tina2NPCID           = 10668 // Tina
	ramarnoSceneNPCID    = 10670 // Ramarno (scene)
	ramarnoNPCID         = 10684 // Ramarno (chathead)
	ramarnoResolvedNPCID = 10685 // Ramarno (resolved click id)
	ramarnoWorldNPCID    = 10702 // Ramarno (world spawn)
	ancientGuardianNPCID = 10654 // Ancient Guardian
	cook2NPCID           = 2895  // Cook (Blue Moon Inn)

	bimKnifeItemID         = 946   // Knife
	bimBreadItemID         = 2309  // Bread
	bimCookedMeatItemID    = 2142  // Cooked meat
	bimSteakSandwichItemID = 25631 // Steak sandwich
	bimBreadcrumbsItemID   = 7515  // Breadcrumbs
	bimCoinsPileObjectID   = 1003  // coin-pile model on the bag box
	bimBeerItemID          = 1917  // Beer
	bimAsgarnianAleItemID  = 1905  // Asgarnian ale
	bimDwarvenStoutItemID  = 1913  // Dwarven stout
	bimMindBombItemID      = 1907  // Wizard's mind bomb

	ruinsEntranceBaseObjectID = 41357 // bim_entrance morph base
	ruinsEntranceObjectID     = 41439 // Ruins Entrance
	ruinsEntrance2ObjectID    = 41440 // Ruins Entrance (scene)
	tripwireObjectID          = 41442 // Tripwire
	ruinsExitObjectID         = 41446 // Ruins Exit
	willowsBagObjectID        = 41448 // Willow's bag
	rubbleObjectID            = 41454 // Rubble
	structuralPillarObjectID  = 41458 // Structural pillar
	brokenPillarObjectID      = 41459 // Broken pillar
	bigDoor5ObjectID          = 41483 // Big Door
	bigDoor6ObjectID          = 41484 // Big Door
	explosionObjectID         = 20246 // capture-only explosion loc

	bimFlexAnimationID   = 8917
	bimFlexLoopSeq       = 12064
	bimRockFallGraphicID = 60
	bimMarleyEatSeq      = 829
	bimMarleyEatSound    = 2393
	bimBurntofPlantSeq   = 7205
	bimCheckalClearSeq   = 827
	bimTrapDisableSeq    = 881
	bimTripwireStepSeq   = 1236
	bimDisarmSeq         = 827
	bimBagLookSeq        = 857
	bimBagRummageSeq     = 6840
	bimBagPickupSeq      = 827
	bimFuseHissTicks     = 3
	bimSceneLineHold     = 2
	bimAtmosphericVarbit = 16110

	bimMainProgressAttr  = "below-ice-mountain:progress"
	bimCheckalPromptAttr = "below-ice-mountain:flex-requested"
	bimRewardPendingAttr = "below-ice-mountain:reward-pending"
	bimStorySceneAttr    = "below-ice-mountain:scene"
	bimTrainingAttr      = "below-ice-mountain:training"
	bimCheckalAttr       = "quest.below_ice_mountain.checkal"
	bimMarleyAttr        = "quest.below_ice_mountain.marley"
	bimBurntofAttr       = "quest.below_ice_mountain.burntof"
	bimBurntofAskedAttr  = "quest.below_ice_mountain.burntof-asked"
	bimAtlasSessionsAttr = "quest.below_ice_mountain.atlas-sessions"
	bimAtlasDeclinedAttr = "quest.below_ice_mountain.atlas-declined"
	bimFlexUnlockedAttr  = "quest.below_ice_mountain.flex-unlocked"
	bimCookTalkedAttr    = "quest.below_ice_mountain.cook-talked"
	bimSandwichMadeAttr  = "quest.below_ice_mountain.sandwich-made"
	bimMetRamarnoAttr    = "quest.below_ice_mountain.met-ramarno"
	bimPillarsMinedAttr  = "quest.below_ice_mountain.pillars-mined"
	bimDT2StageAttr      = "quest.desert_treasure_ii.stage"

	// Condition step ids on the quest page.
	bimCondStrength99       = "CdEohS"
	bimCondStrengthNot99    = "YEdgkU"
	bimCondAtlasHasCoins    = "-zuNtr"
	bimCondAtlasNoCoins     = "Z_TXng"
	bimCondNotLastRecruit   = "p3MZVl"
	bimCondLastRecruit      = "RPjNZ9"
	bimCondBurntofNoDrink   = "EX9T0U"
	bimCondBurntofHasDrink  = "L2PHG2"
	bimCondBurntofNoDrink2  = "CXxHKd"
	bimCondBurntofHasDrink2 = "kZrigp"
	bimCondBurntofStout     = "gHbQLF"
	bimCondBurntofAle       = "uzDIC-"
	bimCondBurntofBomb      = "OsDb1T"
	bimCondBurntofNotLast   = "h3U6R5"
	bimCondBurntofLast      = "_wuChA"
	bimCondMarleyNotLast    = "Yky2FJ"
	bimCondMarleyLast       = "mVCBES"

	// Action step ids.
	bimActionTrainStart      = "_RwWTk"
	bimActionFlexUnlock      = "q4GQkU"
	bimActionTrainEnd        = "Ajwwje"
	bimActionAtlasPayPrompt  = "YGoPl5"
	bimActionAtlasPayPrompt2 = "isCXxq"
	bimActionAtlasReplay     = "zwa0Ry"
	bimActionCheckalFlex     = "pPaqOe"
	bimActionCheckalFlex2    = "7_PDqd"
	bimActionBurntofDrink    = "vaTm6G"
	bimActionBurntofDrink2   = "EW_TIu"
	bimActionRPSStart        = "Lv8k9i"
	bimActionRPSRound1       = "yRUinL"
	bimActionRPSRound2       = "jyevbC"
	bimActionRPSRound3       = "QWyd4M"
	bimActionRPSCheat        = "OMpRy5"
	bimActionRPSTina         = "wuLdBo"
	bimActionRPSEnd          = "CU6FG0"
	bimActionMarleyHandover  = "jgz4nU"
	bimActionCutsceneBegin   = "fOQUgc"
	bimActionCutsceneInside  = "1Pscfp"
	bimActionGuardianWakes   = "wWX1Ws"
	bimActionCutsceneEnd     = "6g-zlD"
	bimActionBagRummage      = "zy3NHn"
	bimActionDoorsOpen       = "D1Y7Rh"
	bimActionRamarnoDeparts  = "i5wpmS"

	bimMarleyEatsStep = "below-ice-mountain:marley-eats"
	bimBagWalkStep    = "below-ice-mountain:bag-walk"
	bimBagPickupStep  = "below-ice-mountain:bag-pickup"

	// Crew order in the exterior scene's actor list.
	bimCrewCheckal = 0
	bimCrewBurntof = 1
	bimCrewWillow  = 2
	bimCrewMarley  = 3
)

var (
	bimAlcoholItemIDs = []int{bimBeerItemID, bimAsgarnianAleItemID, bimDwarvenStoutItemID, bimMindBombItemID}
	bimDialogueNPCIDs = map[int]bool{
		willowNPCID: true, marleyNPCID: true, checkalNPCID: true,
		atlasNPCID: true, burntofNPCID: true, burntof2NPCID: true,
		ramarnoNPCID: true, ramarnoResolvedNPCID: true,
		ramarnoWorldNPCID: true, cook2NPCID: true,
		charlieTrampNPCID: true,
	}
	bimRamarnoIDs      = map[int]bool{ramarnoNPCID: true, ramarnoResolvedNPCID: true, ramarnoWorldNPCID: true}
	bimRamarnoWorldIDs = map[int]bool{ramarnoResolvedNPCID: true, ramarnoWorldNPCID: true}
	// Held inside-the-ruins lines (no continue for two ticks).
	bimHeldSceneLines = []string{
		"You're impressed?", "Thrilled?", "Of course it's about the money", "We're not a team",
		"Yep, and you were", "But your usefulness", "I can't risk you",
	}
	// Burntof's overhead asides, keyed by the line they ride.
	bimBurntofAsides = [][2]string{
		{"You don't find it exciting?", "Yaaa*hic*aawn"},
		{"It's not about the money", "Hmm..."},
		{"We're not a team", "Theshe markings look familiar..."},
		{"I can't risk you", "I've sheen thish before..."},
	}
	bimBranchContinueIDs = map[string]bool{"W0vwlg": true, "KNloP7": true, "_siJEW": true}
	bimDialogueStepIDs   = map[string]bool{
		bimActionTrainStart: true, bimActionFlexUnlock: true, bimActionTrainEnd: true,
		bimActionAtlasPayPrompt: true, bimActionAtlasPayPrompt2: true, bimActionAtlasReplay: true,
		bimActionCheckalFlex: true, bimActionCheckalFlex2: true,
		bimActionBurntofDrink: true, bimActionBurntofDrink2: true,
		bimActionRPSStart: true, bimActionRPSRound1: true, bimActionRPSRound2: true,
		bimActionRPSRound3: true, bimActionRPSCheat: true, bimActionRPSTina: true,
		bimActionRPSEnd: true, bimActionMarleyHandover: true,
		bimActionCutsceneBegin: true, bimActionCutsceneInside: true,
		bimActionGuardianWakes: true, bimActionCutsceneEnd: true,
		bimActionBagRummage: true, bimActionDoorsOpen: true, bimActionRamarnoDeparts: true,
		"tVCp4g": true, "eFwiMS": true, "Gu5UTk": true, "SISipN": true, "mjLSh6": true,
		"bR-g2A": true, "JSFicf": true, "_xHt7N": true, "RDp8vn": true, "9cN7I_": true,
		"yEp2qP": true, "bxSVrN": true,
		"W0vwlg": true, "KNloP7": true, "_siJEW": true,
	}
	bimCheckalTile       = game.Location{X: 3087, Y: 3415, Z: 0}
	bimEntranceArrival   = game.Location{X: 2996, Y: 3494, Z: 0}
	bimRuinsArrival      = game.Location{X: 2951, Y: 5770, Z: 0}
	bimPillarTiles       = []struct{ x, y, face int }{{2947, 5771, 3}, {2947, 5778, 3}, {2958, 5771, 1}, {2958, 5778, 1}}
	bimRPSBeats          = map[string]string{"Rock": "Paper", "Paper": "Scissors", "Scissors": "Rock"}
	bimRPSLoses          = map[string]string{"Rock": "Scissors", "Paper": "Rock", "Scissors": "Paper"}
	bimBagRummageMessage = definition.DialogueStep{Type: "message", Text: "You rummage through Willow's bag...", HasText: true, ID: "below-ice-mountain:statement"}
	bimBagCoinsMessage   = definition.DialogueStep{Type: "message", Text: "You find a pile of coins!", HasText: true, ID: "below-ice-mountain:coins-found"}
	bimBagPickupAction   = definition.DialogueStep{Type: "action", ID: bimBagPickupStep}
)

func bimIntPtr(v int) *int { return &v }

// bimSender is the session surface the quest sends
// through (PacketSender).
type bimSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendSound(soundID, volume, delay int)
	SendPacket(packet []byte)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendGraphic(id, height, delay, x, y, level int)
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
}

func bimSenderOf(p *game.Player) bimSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(bimSender)
	return sender
}

// bimChunkDest is where one source chunk lands in a
// scene instance (setSceneTemplate's sourceChunks).
type bimChunkDest struct {
	x, y, plane, rotation int
}

// bimScene is one TrainingScene / GuardianArena: a
// templated instance whose chunks come from a capture
// rebuild palette.
type bimScene struct {
	owner       *game.Player
	name        string
	sourcePlane int
	tia         *game.TemplatedInstanceArea
	template    *bimTemplate
	sourceChunk map[[3]int]bimChunkDest

	crew    []*game.NPC
	burntof *game.NPC
	fuse    *game.NPC
	// awakening is the guardian-wakes actor.
	awakening *game.NPC
	explosion *game.GameObject
	rubble    *game.GameObject
	tripwires []*game.GameObject
	// workoutActors is the training montage cast.
	workoutActors map[string]*game.NPC
	// mined is the arena's mined pillar indexes.
	mined map[int]bool
}

// belowIceMountain is the quest content state; the maps
// are the TS WeakMaps/Maps.
type belowIceMountain struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	guardians    map[*game.Player]*game.NPC
	rpsPicks     map[*game.Player]string
	arenas       map[*game.Player]*bimScene
	training     map[*game.Player]*bimScene
	mining       map[*game.Player]int
	storyScenes  map[*game.Player]*bimScene
	offeredDrink map[*game.Player]int
	// drinkBox carries the drink step's item id (the
	// TS step.itemId; DialogueStep has no such field).
	drinkBox map[*game.Player]int
}

// later runs fn after ticks (a CountdownTask).
func (b *belowIceMountain) later(ticks int, fn func()) {
	tasks := b.rt.taskManager()
	if tasks == nil {
		return
	}
	tasks.Schedule(game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	}))
}

// ---- small helpers ----

func bimAttr(player *game.Player, attribute string) int {
	return attrInt(player.GetAttribute(attribute))
}

func bimSetFlag(player *game.Player, attribute string, on bool) {
	if on {
		player.SetAttribute(attribute, 1)
	} else {
		player.SetAttribute(attribute, 0)
	}
}

func (b *belowIceMountain) memberState(player *game.Player, attribute string) int {
	value := bimAttr(player, attribute)
	// Old saves used 1 for an errand and 2 for a recruit.
	if value == 2 {
		return bimMemberRecruited
	}
	if value == 1 {
		if attribute == bimCheckalAttr && bimAttr(player, bimAtlasSessionsAttr) != 0 {
			return 15
		}
		if attribute == bimMarleyAttr && bimAttr(player, bimCookTalkedAttr) != 0 {
			return 10
		}
		return bimMemberInProgress
	}
	return value
}

func (b *belowIceMountain) setMemberState(player *game.Player, attribute string, value int) {
	player.SetAttribute(attribute, value)
	b.syncVariables(player)
}

func (b *belowIceMountain) mainProgress(stage int, player *game.Player) int {
	switch {
	case stage >= bimStageComplete:
		return 120
	case stage == bimStageGuardianDead:
		return 40
	case stage == bimStageGuardian:
		if bimAttr(player, bimMainProgressAttr) == 30 {
			return 30
		}
		return 35
	case stage == bimStageRecruited:
		if bimAttr(player, bimMainProgressAttr) == 25 {
			return 25
		}
		return 20
	case stage == bimStageStarted:
		for _, key := range []string{bimCheckalAttr, bimMarleyAttr, bimBurntofAttr} {
			if b.memberState(player, key) >= 40 {
				return 15
			}
		}
		if v := bimAttr(player, bimMainProgressAttr); v != 0 {
			return v
		}
		return 10
	}
	return 0
}

func (b *belowIceMountain) setMainProgress(player *game.Player, value int) {
	player.SetAttribute(bimMainProgressAttr, value)
	b.syncVariables(player)
}

func (b *belowIceMountain) syncVariables(player *game.Player) {
	sender := bimSenderOf(player)
	if sender == nil || b.quest == nil {
		return
	}
	stage := b.quest.GetStage(player)
	progress := b.mainProgress(stage, player)
	sender.SendVarbit(bimMainVarbit, progress)
	for _, pair := range []struct {
		attribute string
		varbit    int
	}{{bimMarleyAttr, bimMarleyVarbit}, {bimCheckalAttr, bimCheckalVarbit}, {bimBurntofAttr, bimBurntofVarbit}} {
		value := b.memberState(player, pair.attribute)
		if stage >= bimStageGuardian {
			if progress >= 35 {
				value = 50
			} else {
				value = 45
			}
		}
		sender.SendVarbit(pair.varbit, value)
	}
	flex := 0
	if bimAttr(player, bimFlexUnlockedAttr) != 0 || bimAttr(player, bimAtlasSessionsAttr) > 0 {
		flex = 1
	}
	sender.SendVarbit(bimFlexVarbit, flex)
	workout := bimAttr(player, bimAtlasSessionsAttr) - 1
	if workout < 0 {
		workout = 0
	}
	sender.SendVarbit(bimWorkoutVarbit, workout)
	reward := 0
	if stage >= bimStageComplete {
		reward = 1
	}
	sender.SendVarbit(bimRewardVarbit, reward)
	sender.SendVarbit(bimRamarnoVarbit, bimAttr(player, bimMetRamarnoAttr))
}

func bimHeld(player *game.Player, itemID, amount int) bool {
	inv := player.Inventory()
	return inv != nil && inv.GetAmount(itemID) >= amount
}

func bimCoins(player *game.Player) int {
	if inv := player.Inventory(); inv != nil {
		return inv.GetAmount(coinsItemID)
	}
	return 0
}

func bimHasAlcohol(player *game.Player) bool {
	for _, itemID := range bimAlcoholItemIDs {
		if bimHeld(player, itemID, 1) {
			return true
		}
	}
	return false
}

func (b *belowIceMountain) takeAlcohol(player *game.Player) int {
	preferred := b.offeredDrink[player]
	delete(b.offeredDrink, player)
	order := bimAlcoholItemIDs
	if preferred != 0 {
		order = []int{preferred}
		for _, id := range bimAlcoholItemIDs {
			if id != preferred {
				order = append(order, id)
			}
		}
	}
	for _, itemID := range order {
		if bimHeld(player, itemID, 1) {
			player.Inventory().DeleteNumber(itemID, 1)
			return itemID
		}
	}
	return 0
}

func (b *belowIceMountain) allRecruited(player *game.Player) bool {
	return b.memberState(player, bimCheckalAttr) >= bimMemberRecruited &&
		b.memberState(player, bimMarleyAttr) >= bimMemberRecruited &&
		b.memberState(player, bimBurntofAttr) >= bimMemberRecruited
}

// finalRecruit asks whether everyone else is already
// recruited (the last/not-last lines resolve before the
// speaker's own state moves to 40).
func (b *belowIceMountain) finalRecruit(player *game.Player, npcID int) bool {
	var current string
	switch npcID {
	case checkalNPCID:
		current = bimCheckalAttr
	case marleyNPCID:
		current = bimMarleyAttr
	case burntofNPCID, burntof2NPCID:
		current = bimBurntofAttr
	default:
		return false
	}
	for _, attribute := range []string{bimCheckalAttr, bimMarleyAttr, bimBurntofAttr} {
		if attribute != current && b.memberState(player, attribute) < bimMemberRecruited {
			return false
		}
	}
	return true
}

func bimMoveTo(player *game.Player, tile game.Location) {
	game.MovePlayerTo(player, tile)
}

func (b *belowIceMountain) resetQuestState(player *game.Player) {
	b.setMemberState(player, bimCheckalAttr, bimMemberNone)
	b.setMemberState(player, bimMarleyAttr, bimMemberNone)
	b.setMemberState(player, bimBurntofAttr, bimMemberNone)
	bimSetFlag(player, bimBurntofAskedAttr, false)
	bimSetFlag(player, bimAtlasDeclinedAttr, false)
	bimSetFlag(player, bimCookTalkedAttr, false)
	bimSetFlag(player, bimSandwichMadeAttr, false)
	bimSetFlag(player, bimMetRamarnoAttr, false)
	player.SetAttribute(bimAtlasSessionsAttr, 0)
	player.SetAttribute(bimPillarsMinedAttr, 0)
}

// checkAllRecruited moves the story to the ruins
// entrance once the third recruit is in.
func (b *belowIceMountain) checkAllRecruited(player *game.Player) {
	b.syncVariables(player)
	if b.quest.GetStage(player) == bimStageStarted && b.allRecruited(player) {
		b.quest.SetStage(player, bimStageRecruited)
	}
}

// ---- transcript variant selection ----

func (b *belowIceMountain) selectVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil || !bimDialogueNPCIDs[event.NpcID] {
		return nil
	}
	player := event.Player
	var variant string
	switch event.NpcID {
	case willowNPCID:
		variant = b.selectWillowVariant(player)
	case marleyNPCID:
		variant = b.selectMarleyVariant(player)
	case checkalNPCID:
		variant = b.selectCheckalVariant(player)
	case atlasNPCID:
		variant = b.selectAtlasVariant(player)
	case burntofNPCID, burntof2NPCID:
		variant = b.selectBurntofVariant(player)
	case cook2NPCID:
		variant = b.selectCookVariant(player)
	case charlieTrampNPCID:
		variant = b.selectCharlieVariant(player)
	default:
		if bimRamarnoIDs[event.NpcID] {
			variant = b.selectRamarnoVariant(player)
		}
	}
	if variant == "" {
		return nil
	}
	return plugins.DialogueVariantOnPage(bimPage, variant)
}

func (b *belowIceMountain) selectWillowVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	switch {
	case stage == 0:
		return "willow-the-archaeologist-talking-to-willow"
	case stage == bimStageStarted:
		if b.mainProgress(stage, player) < 10 {
			return "willow-the-archaeologist-talking-to-willow"
		}
		return "willow-the-archaeologist-talking-to-willow-again"
	case stage == bimStageRecruited:
		if b.mainProgress(stage, player) == 25 {
			return "the-ruins-of-camdozaal-talking-to-willow-talking-to-willow-again-if-the-player-chose-no"
		}
		return bimEntranceVariant
	case stage >= bimStageComplete:
		return "post-quest-dialogue-willow"
	}
	return ""
}

func (b *belowIceMountain) selectMarleyVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	if stage < bimStageStarted {
		return ""
	}
	if stage >= bimStageComplete {
		return "post-quest-dialogue-marley"
	}
	state := b.memberState(player, bimMarleyAttr)
	switch {
	case state == bimMemberNone:
		return "marley-the-thief-talking-to-marley"
	case state < bimMemberRecruited && bimHeld(player, bimSteakSandwichItemID, 1):
		return "marley-the-thief-returning-to-marley"
	case state == 35:
		return "marley-the-thief-returning-to-marley"
	case state < bimMemberRecruited:
		return "marley-the-thief-talking-to-marley-talking-to-marley-again"
	}
	return "marley-the-thief-returning-to-marley-talking-to-marley-at-ice-mountain"
}

func (b *belowIceMountain) selectCheckalVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	if stage < bimStageStarted {
		return ""
	}
	if stage >= bimStageComplete {
		return "post-quest-dialogue-checkal"
	}
	state := b.memberState(player, bimCheckalAttr)
	switch {
	case state == bimMemberNone:
		return "checkal-the-strongman-talking-to-checkal"
	case state < bimMemberRecruited:
		if state >= 20 {
			return "checkal-the-strongman-talking-to-checkal-again-before-showing-muscles"
		}
		if state < 15 && bimAttr(player, bimAtlasSessionsAttr) == 0 {
			return "checkal-the-strongman-talking-to-checkal-talking-to-checkal-again"
		}
		return "checkal-the-strongman-talking-to-checkal-after-completing-atlas-training"
	}
	return "checkal-the-strongman-talking-to-checkal-again-before-showing-muscles-talking-to-checkal-at-ice-mountain"
}

func (b *belowIceMountain) selectAtlasVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	sessions := bimAttr(player, bimAtlasSessionsAttr)
	if stage >= bimStageComplete {
		switch sessions {
		case 0:
			return ""
		case 1:
			return "after-the-completion-of-below-ice-mountain-first-workout"
		case 2:
			return "after-the-completion-of-below-ice-mountain-second-workout"
		}
		return "after-the-completion-of-below-ice-mountain-subsequent-workouts"
	}
	if stage < bimStageStarted || b.memberState(player, bimCheckalAttr) == bimMemberNone {
		return ""
	}
	checkal := b.memberState(player, bimCheckalAttr)
	if checkal < 15 && sessions == 0 {
		if bimAttr(player, bimAtlasDeclinedAttr) != 0 {
			return "checkal-the-strongman-talking-to-atlas-again-if-the-player-said-no-to-training-session"
		}
		return "checkal-the-strongman-talking-to-atlas"
	}
	if sessions <= 1 {
		return "checkal-the-strongman-talking-to-atlas-again-after-first-training-session"
	}
	if sessions == 2 {
		return "checkal-the-strongman-talking-to-atlas-again-after-second-training-session"
	}
	return "checkal-the-strongman-subsequent-training-sessions"
}

func (b *belowIceMountain) selectBurntofVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	if stage < bimStageStarted {
		return ""
	}
	if stage >= bimStageComplete {
		return "post-quest-dialogue-burntof"
	}
	state := b.memberState(player, bimBurntofAttr)
	switch {
	case state == bimMemberNone:
		if bimAttr(player, bimBurntofAskedAttr) != 0 {
			return "burntof-master-of-explosives-talking-to-burntof-again-before-he-gets-a-beer"
		}
		return "burntof-master-of-explosives-talking-to-burntof"
	case state < 10:
		return "burntof-master-of-explosives-talking-to-burntof-again-before-he-gets-a-beer"
	case state < bimMemberRecruited:
		return "burntof-master-of-explosives-rock-paper-scissors"
	}
	return "burntof-master-of-explosives-talking-to-burntof-at-ice-mountain"
}

func (b *belowIceMountain) selectCookVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	if stage < bimStageStarted || stage >= bimStageComplete {
		return ""
	}
	state := b.memberState(player, bimMarleyAttr)
	if state < bimMemberInProgress || state >= bimMemberRecruited {
		return ""
	}
	if bimAttr(player, bimSandwichMadeAttr) != 0 {
		return "marley-the-thief-making-the-steak-sandwich-talking-to-the-cook-after-managing-to-make-yourself-a-steak-sandwich"
	}
	if bimAttr(player, bimCookTalkedAttr) != 0 {
		return "marley-the-thief-making-the-steak-sandwich-talking-to-the-cook-again"
	}
	return "marley-the-thief-making-the-steak-sandwich-talking-to-the-cook"
}

func (b *belowIceMountain) selectCharlieVariant(player *game.Player) string {
	stage := b.quest.GetStage(player)
	if stage < bimStageStarted || stage >= bimStageComplete {
		return ""
	}
	return "marley-the-thief-talking-to-charlie-the-tramp"
}

func (b *belowIceMountain) selectRamarnoVariant(player *game.Player) string {
	if b.quest.GetStage(player) < bimStageComplete {
		return ""
	}
	if bimAttr(player, bimMetRamarnoAttr) == 0 {
		return "post-quest-dialogue-ramarno"
	}
	return "" // His own page: subsequent/forge dialogue.
}

// handleRamarnoTalk routes the world spawn's clicks
// through the quest variant before NpcDialogues takes
// them, playing through the named chathead.
func (b *belowIceMountain) handleRamarnoTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || !bimRamarnoWorldIDs[event.NpcID] || event.ClickType != 1 {
		return false
	}
	// Ramarno is also the Whisperer chapter's guide in
	// Desert Treasure II; that quest owns him while active.
	dt2Stage := bimAttr(event.Player, bimDT2StageAttr)
	if dt2Stage > 0 && dt2Stage < 12 {
		return false
	}
	variant := b.selectRamarnoVariant(event.Player)
	if variant == "" {
		return false
	}
	event.Handled = true
	b.rt.startTranscript(event.Player, ramarnoNPCID, bimPage, variant, event.NPC)
	return true
}

// ---- prose-condition answers ----

func (b *belowIceMountain) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !bimDialogueNPCIDs[event.NpcID] {
		return nil
	}
	player := event.Player
	var answer bool
	switch event.StepID {
	case bimCondStrength99:
		answer = player.Skills().CurrentLevel(game.SkillStrength) >= 99
	case bimCondStrengthNot99:
		answer = player.Skills().CurrentLevel(game.SkillStrength) < 99
	case bimCondAtlasHasCoins:
		answer = bimCoins(player) >= 25000
	case bimCondAtlasNoCoins:
		answer = bimCoins(player) < 25000
	case bimCondNotLastRecruit, bimCondBurntofNotLast, bimCondMarleyNotLast:
		answer = !b.finalRecruit(player, event.NpcID)
	case bimCondLastRecruit, bimCondBurntofLast, bimCondMarleyLast:
		answer = b.finalRecruit(player, event.NpcID)
	case bimCondBurntofNoDrink, bimCondBurntofNoDrink2:
		answer = !bimHasAlcohol(player)
	case bimCondBurntofHasDrink, bimCondBurntofHasDrink2:
		answer = bimHasAlcohol(player)
	case bimCondBurntofStout:
		answer = bimHeld(player, bimDwarvenStoutItemID, 1)
	case bimCondBurntofAle:
		answer = bimHeld(player, bimAsgarnianAleItemID, 1)
	case bimCondBurntofBomb:
		answer = bimHeld(player, bimMindBombItemID, 1)
	default:
		return nil
	}
	return &answer
}

// ---- choice handling ----

func bimNormaliseOption(option string) string {
	return strings.TrimRight(strings.ToLower(strings.TrimSpace(option)), ".!")
}

func (b *belowIceMountain) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	pick := bimNormaliseOption(event.Option)
	if event.NPCID == willowNPCID && pick == "yes" && b.quest.GetStage(player) == 0 {
		if bimAttr(player, questPointsAttribute) < bimQuestPointsReq {
			return
		}
		b.resetQuestState(player)
		player.SetAttribute(bimMainProgressAttr, 5)
		b.quest.SetStage(player, bimStageStarted)
		player.SendMessage("You've started a new quest: <col=081190>Below Ice Mountain</col>")
		return
	}
	if event.NPCID == atlasNPCID {
		if pick == "no" && b.memberState(player, bimCheckalAttr) == bimMemberInProgress {
			bimSetFlag(player, bimAtlasDeclinedAttr, true)
		}
		if pick == "yes" {
			bimSetFlag(player, bimAtlasDeclinedAttr, false)
		}
		return
	}
	if event.NPCID == burntofNPCID || event.NPCID == burntof2NPCID {
		if pick == "" {
			return
		}
		sign := strings.ToUpper(pick[:1]) + pick[1:]
		if _, ok := bimRPSBeats[sign]; ok {
			b.rpsPicks[player] = sign
		}
	}
}

func bimStatement(player *game.Player, text string) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (b *belowIceMountain) handleWillowTalk(event *plugins.NpcInteractionEvent) bool {
	player := event.Player
	if b.quest.GetStage(player) == bimStageRecruited && b.mainProgress(bimStageRecruited, player) == 25 {
		event.Handled = true
		b.rt.startTranscriptSelect(player, willowNPCID, bimPage, bimEntranceVariant, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return steps
				}
				return []definition.DialogueStep{
					{Type: "line", Speaker: "Willow", HasSpeaker: true, Text: "Are you finally ready to crack these ruins open?", HasText: true},
					steps[len(steps)-1],
				}
			})
		return true
	}
	if b.quest.GetStage(player) != 0 || bimAttr(player, questPointsAttribute) >= bimQuestPointsReq {
		return false
	}
	player.SendMessage("You need 16 Quest points to start Below Ice Mountain.")
	event.Handled = true
	return true
}

func (b *belowIceMountain) handleAtlasTalk(event *plugins.NpcInteractionEvent) bool {
	variant := b.selectAtlasVariant(event.Player)
	if variant == "" {
		return false
	}
	event.Handled = true
	return b.rt.startTranscript(event.Player, atlasNPCID, bimPage, variant, event.NPC)
}

func (b *belowIceMountain) handleStageChanged(payload any) {
	if event, ok := payload.(*game.QuestStageChangedEvent); ok && event != nil && event.Key == "below_ice_mountain" {
		b.syncVariables(event.Player)
	}
}

// handleFlex answers the flex emote in front of Checkal.
func (b *belowIceMountain) handleFlex(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := request["player"].(*game.Player)
	sequence, _ := request["sequence"].(int)
	if player == nil || (sequence != bimFlexAnimationID && sequence != bimFlexLoopSeq) {
		return
	}
	if bimAttr(player, bimCheckalPromptAttr) == 0 {
		return
	}
	if b.quest.GetStage(player) != bimStageStarted || b.memberState(player, bimCheckalAttr) != 20 {
		return
	}
	tile := player.Location()
	dx, dy := tile.X-bimCheckalTile.X, tile.Y-bimCheckalTile.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if tile.Z != 0 || max(dx, dy) > 3 {
		return
	}
	bimSetFlag(player, bimCheckalPromptAttr, false)
	b.later(3, func() {
		if !player.IsRegistered() || b.memberState(player, bimCheckalAttr) != 20 {
			return
		}
		b.rt.startTranscriptSelect(player, checkalNPCID, bimPage,
			"checkal-the-strongman-talking-to-checkal-after-completing-atlas-training", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) <= 5 {
					return nil
				}
				return steps[5:]
			})
	})
}

// handleRewardClosed plays Ramarno's post-quest
// dialogue once the completion scroll closes.
func (b *belowIceMountain) handleRewardClosed(payload any) {
	var player *game.Player
	var interfaceID int
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		player, interfaceID = event.Player, event.InterfaceID
	case *game.InterfaceClosedEvent:
		if event != nil {
			player, interfaceID = event.Player, event.InterfaceID
		}
	default:
		return
	}
	if player == nil || interfaceID != 153 || !b.quest.IsComplete(player) ||
		bimAttr(player, bimRewardPendingAttr) == 0 || bimAttr(player, bimMetRamarnoAttr) != 0 {
		return
	}
	bimSetFlag(player, bimRewardPendingAttr, false)
	b.rt.startTranscript(player, ramarnoNPCID, bimPage, "post-quest-dialogue-ramarno", nil)
}

// ---- scene instances ----

func bimTemplateAt(tick int) *bimTemplate {
	for i := range bimTemplates {
		if bimTemplates[i].tick == tick {
			return &bimTemplates[i]
		}
	}
	return nil
}

// setTemplate swaps a scene's rebuild palette
// (setSceneTemplate).
func (s *bimScene) setTemplate(template *bimTemplate) {
	if template == nil || s.template == template {
		return
	}
	s.template = template
	s.sourceChunk = make(map[[3]int]bimChunkDest)
	for plane := 0; plane < 4; plane++ {
		for x := 0; x < s.tia.WidthChunks(); x++ {
			for y := 0; y < s.tia.HeightChunks(); y++ {
				s.tia.SetChunk(plane, x, y, nil)
			}
		}
		for x := 0; x < 13; x++ {
			for y := 0; y < 13; y++ {
				packed := template.palette[plane][x][y]
				if packed == -1 {
					continue
				}
				chunk := game.TemplateChunk{
					SourcePlane:  int(packed>>24) & 3,
					SourceChunkX: int(packed>>14) & 1023,
					SourceChunkY: int(packed>>3) & 2047,
					Rotation:     int(packed>>1) & 3,
				}
				toX := template.centerX - 6 + x - template.baseX
				toY := template.centerY - 6 + y - template.baseY
				s.tia.SetChunk(plane, toX, toY, &chunk)
				s.sourceChunk[[3]int{chunk.SourcePlane, chunk.SourceChunkX, chunk.SourceChunkY}] =
					bimChunkDest{x: toX, y: toY, plane: plane, rotation: chunk.Rotation}
			}
		}
	}
}

// sourceTile maps a source-map tile into the instance
// (sourceSceneTile); a tile outside the capture
// template reads as the instance origin rather than
// throwing into the tick.
func (s *bimScene) sourceTile(x, y, plane int) game.Location {
	chunk, ok := s.sourceChunk[[3]int{plane, x >> 3, y >> 3}]
	if !ok {
		return s.tia.Tile(0, 0, plane)
	}
	localX, localY := game.RotateChunkTile(x&7, y&7, chunk.rotation)
	return s.tia.Tile(chunk.x*8+localX, chunk.y*8+localY, chunk.plane)
}

func (s *bimScene) tile(x, y int) game.Location {
	return s.sourceTile(x, y, s.sourcePlane)
}

// newTrainingScene builds one TrainingScene (18x13) and
// wires its canTeleport/canAttack/postLeave hooks.
func (b *belowIceMountain) newTrainingScene(player *game.Player, name string, sourcePlane int) *bimScene {
	if name == "" {
		name = "Barbarian Workout"
	}
	scene := &bimScene{
		owner: player, name: name, sourcePlane: sourcePlane,
		tia: game.NewTemplatedInstanceArea(18, 13),
	}
	area := scene.tia.PrivateArea.Area
	no := false
	area.CanTeleportHook = func(*game.Player, int, any) *bool { return &no }
	area.CanAttackHook = func(game.AreaActor, game.AreaActor, any) *bool { return &no }
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == scene.owner {
			if b.training[scene.owner] == scene {
				delete(b.training, scene.owner)
			}
			if b.storyScenes[scene.owner] == scene {
				delete(b.storyScenes, scene.owner)
			}
			if queue := scene.owner.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := scene.owner.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
			if sender := bimSenderOf(scene.owner); sender != nil {
				sender.CloseSubInterface(sceneFadeUID)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return scene
}

// destroyScene removes the scene's NPCs and destroys
// the instance (TrainingScene.destroy).
func (b *belowIceMountain) destroyScene(scene *bimScene) {
	if scene == nil || scene.tia.Destroyed() {
		return
	}
	for _, actor := range scene.tia.PrivateArea.Area.GetNPCs() {
		b.api.RemoveNpc(actor)
	}
	scene.tia.Destroy()
}

func (b *belowIceMountain) sceneActor(player *game.Player, scene *bimScene, id, x, y, face int) *game.NPC {
	tile := scene.tile(x, y)
	actor := b.api.SpawnNpc(id, tile, player)
	if actor != nil {
		actor.SetOwnerOnly(true)
		if coordinator := actor.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		if face >= 0 {
			actor.SetFace(game.Direction(face))
		}
		scene.tia.PrivateArea.Area.Enter(actor)
	}
	return actor
}

func bimSceneCamera(player *game.Player, scene *bimScene, camera, look *[3]int) {
	sender := bimSenderOf(player)
	if sender == nil {
		return
	}
	if camera != nil {
		tile := scene.tile(camera[0], camera[1])
		sender.SendCameraMoveTo(tile.X, tile.Y, camera[2], protocol.CameraMotionRates(232, 232, false))
	}
	if look != nil {
		tile := scene.tile(look[0], look[1])
		sender.SendCameraLookAt(tile.X, tile.Y, look[2], protocol.CameraMotionRates(232, 232, false))
	}
}

// bimCameraRates is sceneCamera with explicit rates:
// camera/look carry {x, y, height, rate, rate2}.
func bimCameraRates(player *game.Player, scene *bimScene, camera, look *[5]int) {
	sender := bimSenderOf(player)
	if sender == nil {
		return
	}
	if camera != nil {
		tile := scene.tile(camera[0], camera[1])
		sender.SendCameraMoveTo(tile.X, tile.Y, camera[2], protocol.CameraMotionRates(camera[3], camera[4], false))
	}
	if look != nil {
		tile := scene.tile(look[0], look[1])
		sender.SendCameraLookAt(tile.X, tile.Y, look[2], protocol.CameraMotionRates(look[3], look[4], false))
	}
}

func bimCam(x, y, height int) *[3]int { return &[3]int{x, y, height} }
func bimCamR(x, y, height, rate, rate2 int) *[5]int {
	return &[5]int{x, y, height, rate, rate2}
}

// bimFade is sceneFade: interface 174 driven by
// clientscript 948.
func bimFade(player *game.Player, out bool, cycles int) {
	sender := bimSenderOf(player)
	if sender == nil {
		return
	}
	if cycles == 0 {
		cycles = 50
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(cycles),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

// bimFadeArgs sends a captured fade argument list.
func bimFadeArgs(player *game.Player, fade [5]int) {
	sender := bimSenderOf(player)
	if sender == nil {
		return
	}
	args := make([]protocol.ScriptArg, 5)
	for i, v := range fade {
		args[i] = protocol.ScriptArgInt(v)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

func (b *belowIceMountain) transitionFade(player *game.Player, scene *bimScene, fadeInTick, fadeOutTick int) {
	if fadeOutTick != 0 {
		b.sceneLater(player, scene, fadeOutTick, func() { bimFade(player, true, 0) })
	} else {
		bimFade(player, true, 0)
	}
	b.sceneLater(player, scene, fadeInTick, func() { bimFade(player, false, 0) })
}

// sceneTail finds the steps after stepID, searching
// option branches and nested bodies.
func bimSceneTail(steps []definition.DialogueStep, stepID string) []definition.DialogueStep {
	for i := range steps {
		if steps[i].ID == stepID {
			return steps[i+1:]
		}
		for _, option := range steps[i].Options {
			if found := bimSceneTail(option.Steps, stepID); found != nil {
				return found
			}
		}
		if steps[i].Steps != nil {
			if found := bimSceneTail(steps[i].Steps, stepID); found != nil {
				return found
			}
		}
	}
	return nil
}

// pauseSceneAction blanks the chatbox and resumes the
// transcript after the anchor step (pauseSceneAction).
func (b *belowIceMountain) pauseSceneAction(event *game.NpcDialogueActionEvent, variant string, ticks int, beforeResume func(), prefix []definition.DialogueStep, tailStepID string) {
	player, npcID := event.Player, event.NPCID
	area := player.PrivateArea()
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	game.SendStatementDialogue(player, "", false)
	b.later(ticks, func() {
		if !player.IsRegistered() || player.PrivateArea() != area {
			return
		}
		if beforeResume != nil {
			beforeResume()
		}
		b.rt.startTranscriptSelect(player, npcID, bimPage, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return append(append([]definition.DialogueStep(nil), prefix...),
					bimSceneTail(steps, tailStepID)...)
			})
	})
	event.Handled = true
}

func (b *belowIceMountain) sceneLater(player *game.Player, scene *bimScene, ticks int, action func()) {
	b.later(ticks, func() {
		if player.IsRegistered() && (scene == nil || player.PrivateArea() == scene.tia.PrivateArea) {
			action()
		}
	})
}

func (b *belowIceMountain) sceneRun(player *game.Player, scene *bimScene, x, y, ticks int) {
	start := player.Location()
	end := scene.tile(x, y)
	dx, dy := end.X-start.X, end.Y-start.Y
	direction := 2
	if bimAbs(dx) > bimAbs(dy) {
		if dx > 0 {
			direction = 1
		} else {
			direction = 3
		}
	} else if dy > 0 {
		direction = 0
	}
	force := game.NewForceMovementTask(player, ticks, &game.ForceMovement{
		Start: start, Delta: game.Location{X: dx, Y: dy, Z: 0},
		Speed: 0, ReverseSpeed: ticks * 30, Direction: direction, Animation: 824,
	})
	if tasks := b.rt.taskManager(); tasks != nil {
		tasks.Schedule(force.Task())
	}
}

func bimAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func bimSceneWalk(actor *game.NPC, scene *bimScene, path [][2]int) {
	if actor == nil || actor.MovementQueue() == nil {
		return
	}
	for _, step := range path {
		actor.MovementQueue().AddSteps(scene.tile(step[0], step[1]))
	}
}

func bimPlaceCrew(scene *bimScene, tiles [][5]int) {
	for _, placement := range tiles {
		member, x, y, faceX, faceY := placement[0], placement[1], placement[2], placement[3], placement[4]
		if member < 0 || member >= len(scene.crew) || scene.crew[member] == nil {
			continue
		}
		actor := scene.crew[member]
		actor.SetLocation(scene.tile(x, y))
		face := scene.tile(faceX, faceY)
		actor.SetPositionToFace(&face)
	}
}

// fuseHiss repeats the fuse's overhead hiss every three
// ticks until the explosion removes it.
func (b *belowIceMountain) fuseHiss(player *game.Player, scene *bimScene) {
	if scene.fuse == nil {
		return
	}
	scene.fuse.ForceChat("Tsssss...")
	b.sceneLater(player, scene, bimFuseHissTicks, func() { b.fuseHiss(player, scene) })
}

// recruitExit fades a recruit out and resumes after the
// line that ended the conversation.
func (b *belowIceMountain) recruitExit(player *game.Player, npcID int, variant, lineText string, fadeInTicks, lineTicks int) {
	bimFade(player, true, 0)
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	game.SendStatementDialogue(player, "", false)
	b.later(fadeInTicks, func() {
		if player.IsRegistered() {
			bimFade(player, false, 0)
		}
	})
	b.later(lineTicks, func() {
		if !player.IsRegistered() {
			return
		}
		b.rt.startTranscriptSelect(player, npcID, bimPage, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for i := range steps {
					if steps[i].Text == lineText {
						return steps[i+1:]
					}
				}
				return nil
			})
	})
}

func bimSound(player *game.Player, soundID, delay int) {
	if sender := bimSenderOf(player); sender != nil {
		sender.SendSound(soundID, 1, delay)
	}
}

// bimCameraShake is CameraShake.send(sender,
// "atmospheric", slot, random): the atmospheric master
// varbit gates it inline.
func bimCameraShake(player *game.Player, slot, randomAmplitude int) {
	sender := bimSenderOf(player)
	if sender == nil {
		return
	}
	if randomAmplitude == 0 || sender.GetVarbit(bimAtmosphericVarbit) != 1 {
		sender.SendCameraShake(slot, randomAmplitude, 0, 0)
	}
}

func (b *belowIceMountain) sendSong(player *game.Player, trackID int) {
	if sender := bimSenderOf(player); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	}
	b.rt.emitEvent("audio:play-song", map[string]any{"player": player, "trackId": trackID})
}

func bimFreeze(player *game.Player, active bool) {
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
}

// ---- rock-paper-scissors scene ----

func (b *belowIceMountain) startRpsScene(event *game.NpcDialogueActionEvent) {
	player := event.Player
	scene := b.newTrainingScene(player, "Rock, paper, scissors", 1)
	scene.setTemplate(bimTemplateAt(903))
	b.storyScenes[player] = scene
	player.SetAttribute(bimStorySceneAttr, 1)
	scene.tia.PrivateArea.Area.Enter(player)
	bimMoveTo(player, scene.tile(2956, 3369))
	bimFreeze(player, true)
	scene.burntof = b.sceneActor(player, scene, burntof3NPCID, 2956, 3370, -1)
	face := scene.tile(2956, 3370)
	player.SetPositionToFace(&face)
	b.sceneLater(player, scene, 1, func() { bimSound(player, 3424, 0) })
	b.sceneLater(player, scene, 4, func() {
		bimSceneCamera(player, scene, bimCam(2961, 3369, 400), bimCam(2955, 3369, 180))
	})
	b.transitionFade(player, scene, 4, 0)
	b.pauseSceneAction(event, "burntof-master-of-explosives-rock-paper-scissors", 5, nil, nil, event.StepID)
}

func (b *belowIceMountain) endStoryScene(player *game.Player, tile game.Location) {
	scene := b.storyScenes[player]
	if scene == nil {
		return
	}
	delete(b.storyScenes, player)
	player.SetAttribute(bimStorySceneAttr, 0)
	player.SetForceMovement(nil)
	bimFreeze(player, false)
	if sender := bimSenderOf(player); sender != nil {
		sender.SendCameraReset()
	}
	bimMoveTo(player, tile)
	b.destroyScene(scene)
}

// ---- entrance cutscene ----

func (b *belowIceMountain) sourceObject(scene *bimScene, id, x, y, face, typ int) *game.GameObject {
	object := game.NewGameObject(id, scene.tile(x, y), typ, face, scene.tia.PrivateArea)
	if manager := b.api.GetObjectManager(); manager != nil {
		manager.Register(object, true)
	}
	return object
}

func (b *belowIceMountain) startEntranceScene(event *game.NpcDialogueActionEvent) {
	player := event.Player
	scene := b.newTrainingScene(player, "Opening Camdozaal", 0)
	scene.setTemplate(bimTemplateAt(1943))
	b.storyScenes[player] = scene
	player.SetAttribute(bimStorySceneAttr, 2)
	scene.tia.PrivateArea.Area.Enter(player)
	bimMoveTo(player, scene.tile(2995, 3495))
	bimFreeze(player, true)
	scene.crew = []*game.NPC{
		b.sceneActor(player, scene, checkal2NPCID, 2994, 3494, 4),
		b.sceneActor(player, scene, burntof3NPCID, 2996, 3492, 2),
		b.sceneActor(player, scene, willow2NPCID, 2997, 3494, 3),
		b.sceneActor(player, scene, marley2NPCID, 2996, 3496, 7),
	}
	for index, actor := range scene.crew {
		if actor == nil {
			continue
		}
		faceX := 2997
		if index == bimCrewWillow {
			faceX = 2996
		}
		face := scene.tile(faceX, 3494)
		actor.SetPositionToFace(&face)
	}
	b.sceneLater(player, scene, 4, func() {
		bimSceneCamera(player, scene, bimCam(2990, 3490, 600), bimCam(2997, 3494, 400))
	})
	b.transitionFade(player, scene, 4, 0)
	b.pauseSceneAction(event, bimEntranceVariant, 6, nil, nil, event.StepID)
}

func (b *belowIceMountain) handleEntranceSceneAction(event *game.NpcDialogueActionEvent) bool {
	player, stepID := event.Player, event.StepID
	scene := b.storyScenes[player]
	if scene == nil {
		return false
	}
	switch stepID {
	case "tVCp4g", "eFwiMS", "Gu5UTk", "SISipN", "mjLSh6", "bR-g2A",
		"JSFicf", "_xHt7N", "RDp8vn", "9cN7I_", "yEp2qP", "bxSVrN":
	default:
		return false
	}
	event.Handled = true
	switch stepID {
	case "tVCp4g":
		var burntof *game.NPC
		if len(scene.crew) > bimCrewBurntof {
			burntof = scene.crew[bimCrewBurntof]
		}
		bimSceneWalk(burntof, scene, [][2]int{{2997, 3493}, {2998, 3493}, {2998, 3494}})
		if burntof != nil {
			burntof.PerformAnimation(bimBurntofPlantSeq, 0)
		}
		b.sceneLater(player, scene, 3, func() {
			if burntof != nil {
				burntof.PerformAnimation(bimBurntofPlantSeq, 0)
			}
		})
		b.sceneLater(player, scene, 8, func() {
			bimSceneCamera(player, scene, bimCam(2989, 3501, 700), bimCam(2997, 3494, 350))
			bimPlaceCrew(scene, [][5]int{
				{bimCrewCheckal, 2993, 3500, 2993, 3498},
				{bimCrewWillow, 2997, 3488, 2994, 3493},
				{bimCrewMarley, 2996, 3500, 2996, 3499},
			})
			scene.fuse = b.sceneActor(player, scene, fuseNPCID, 2999, 3494, -1)
		})
		b.sceneLater(player, scene, 6, func() { bimFade(player, true, 15) })
		b.pauseSceneAction(event, bimEntranceVariant, 8, nil, nil, stepID)
	case "eFwiMS":
		bimSound(player, 4977, 0)
		bimFade(player, false, 0)
		b.pauseSceneAction(event, bimEntranceVariant, 3, nil, nil, stepID)
	case "Gu5UTk":
		b.sceneRun(player, scene, 2991, 3501, 4)
		player.ForceChat("Aaah!")
		b.sceneLater(player, scene, 2, func() {
			bimCameraRates(player, scene, bimCamR(2991, 3500, 800, 1, 1), bimCamR(2997, 3494, 400, 232, 232))
		})
		b.sceneLater(player, scene, 6, func() {
			bimCameraShake(player, 0, 75)
			if scene.fuse != nil {
				b.api.RemoveNpc(scene.fuse)
				scene.fuse = nil
			}
			scene.explosion = b.sourceObject(scene, explosionObjectID, 2998, 3493, 0, 10)
		})
		b.sceneLater(player, scene, 13, func() {
			if scene.explosion != nil {
				if manager := b.api.GetObjectManager(); manager != nil {
					manager.Deregister(scene.explosion, true)
				}
			}
		})
		b.transitionFade(player, scene, 16, 11)
		b.sceneLater(player, scene, 16, func() {
			if sender := bimSenderOf(player); sender != nil {
				sender.SendCameraReset()
			}
			bimSceneCamera(player, scene, bimCam(2990, 3490, 600), bimCam(2997, 3494, 400))
			bimPlaceCrew(scene, [][5]int{
				{bimCrewCheckal, 2994, 3493, 2995, 3491},
				{bimCrewBurntof, 2995, 3491, 2996, 3494},
				{bimCrewWillow, 2997, 3492, 2995, 3493},
				{bimCrewMarley, 2995, 3495, 2995, 3493},
			})
		})
		b.pauseSceneAction(event, bimEntranceVariant, 18, func() {
			bimMoveTo(player, scene.tile(2996, 3496))
			b.sourceObject(scene, ruinsEntrance2ObjectID, 2999, 3493, 1, 10)
			scene.rubble = b.sourceObject(scene, rubbleObjectID, 2998, 3493, 1, 10)
		}, nil, stepID)
	case "SISipN":
		var checkal *game.NPC
		if len(scene.crew) > bimCrewCheckal {
			checkal = scene.crew[bimCrewCheckal]
		}
		heave := func() {
			if checkal != nil {
				checkal.PerformAnimation(bimCheckalClearSeq, 0)
			}
		}
		bimSceneWalk(checkal, scene, [][2]int{{2995, 3494}, {2996, 3494}, {2997, 3494}})
		b.sceneLater(player, scene, 4, heave)
		b.sceneLater(player, scene, 6, func() {
			bimSceneWalk(checkal, scene, [][2]int{{2996, 3494}, {2995, 3494}, {2994, 3494}})
		})
		b.sceneLater(player, scene, 9, heave)
		b.sceneLater(player, scene, 11, func() {
			bimSceneWalk(checkal, scene, [][2]int{{2995, 3493}, {2996, 3493}, {2997, 3493}})
		})
		b.sceneLater(player, scene, 14, heave)
		b.sceneLater(player, scene, 14, func() { bimFade(player, true, 15) })
		b.pauseSceneAction(event, bimEntranceVariant, 16, nil, nil, stepID)
	case "mjLSh6":
		event.Steps = []definition.DialogueStep{
			{Type: "message", Text: "Checkal sets to work clearing out the rubble...", HasText: true, ID: "below-ice-mountain:statement"},
		}
	case "bR-g2A":
		b.sceneLater(player, scene, 1, func() { bimFade(player, false, 0) })
		b.pauseSceneAction(event, bimEntranceVariant, 2, func() {
			if scene.rubble != nil {
				if manager := b.api.GetObjectManager(); manager != nil {
					manager.Deregister(scene.rubble, true)
				}
			}
		}, nil, stepID)
	case "JSFicf":
		for _, actor := range scene.crew {
			if actor != nil {
				b.api.RemoveNpc(actor)
			}
		}
		scene.setTemplate(bimTemplateAt(2031))
		// The Marley transformation is dropped (see header).
		bimMoveTo(player, scene.tile(2952, 5763))
		scene.tripwires = []*game.GameObject{
			b.sourceObject(scene, tripwireObjectID, 2952, 5766, 0, 10),
			b.sourceObject(scene, tripwireObjectID, 2953, 5766, 0, 10),
		}
		b.sceneLater(player, scene, 3, func() {
			bimSceneCamera(player, scene, bimCam(2954, 5771, 500), bimCam(2952, 5764, 250))
		})
		b.transitionFade(player, scene, 3, 0)
		b.pauseSceneAction(event, bimEntranceVariant, 5, nil, nil, stepID)
	case "_xHt7N":
		player.PerformAnimation(bimTrapDisableSeq, 0)
		bimSound(player, 4981, 0)
		b.pauseSceneAction(event, bimEntranceVariant, 1, nil, nil, stepID)
	case "RDp8vn":
		force := game.NewForceMovementTask(player, 2, &game.ForceMovement{
			Start: player.Location(), Delta: game.Location{X: 0, Y: 1, Z: 0},
			Speed: 20, ReverseSpeed: 50, Direction: 0, Animation: bimTripwireStepSeq,
		})
		if tasks := b.rt.taskManager(); tasks != nil {
			tasks.Schedule(force.Task())
		}
		b.pauseSceneAction(event, bimEntranceVariant, 3, nil, nil, stepID)
	case "9cN7I_":
		if len(scene.crew) > 0 && scene.crew[0] != nil {
			scene.crew[0].MovementQueue().AddSteps(scene.tile(2953, 5775))
		}
		bimSound(player, 2400, 0)
	case "yEp2qP":
		bimCameraShake(player, 0, 50)
		bimSound(player, 4988, 0)
		if sender := bimSenderOf(player); sender != nil {
			for _, fall := range []struct{ x, y, delay int }{
				{2950, 5775, 50}, {2950, 5772, 90}, {2957, 5772, 160},
				{2956, 5776, 0}, {2953, 5777, 180},
			} {
				tile := scene.tile(fall.x, fall.y)
				sender.SendGraphic(bimRockFallGraphicID, 0, fall.delay, tile.X, tile.Y, tile.Z)
			}
		}
		b.sceneLater(player, scene, 4, func() { bimCameraShake(player, 0, 20) })
		b.sceneLater(player, scene, 9, func() { bimCameraShake(player, 0, 5) })
		b.pauseSceneAction(event, bimEntranceVariant, 8, nil, nil, stepID)
	case "bxSVrN":
		if sender := bimSenderOf(player); sender != nil {
			sender.SendCameraReset()
		}
		bimSceneCamera(player, scene, bimCam(2946, 5768, 700), bimCam(2953, 5774, 100))
	}
	return true
}

// ---- training montage ----

func (b *belowIceMountain) trainingAction(player *game.Player, scene *bimScene, event bimWorkoutEvent) {
	if b.training[player] != scene || !player.IsRegistered() {
		return
	}
	// The template in force at this montage tick.
	var template *bimTemplate
	for i := range bimTemplates {
		if bimTemplates[i].tick <= 345+event.tick && bimTemplates[i].tick <= 548 {
			template = &bimTemplates[i]
		}
	}
	scene.setTemplate(template)
	if event.origin != nil {
		for _, actor := range scene.tia.PrivateArea.Area.GetNPCs() {
			b.api.RemoveNpc(actor)
		}
		scene.workoutActors = make(map[string]*game.NPC)
	}
	if event.position != nil {
		player.SetForceMovement(nil)
		bimMoveTo(player, scene.tile(event.position[0], event.position[1]))
	}
	if event.actor != nil {
		cue := event.actor
		actor := scene.workoutActors[cue.key]
		if cue.remove && actor != nil {
			b.api.RemoveNpc(actor)
			delete(scene.workoutActors, cue.key)
		} else {
			if cue.hasID {
				if actor != nil {
					b.api.RemoveNpc(actor)
				}
				actor = b.sceneActor(player, scene, cue.id, cue.position[0], cue.position[1], cue.face)
				if actor != nil {
					scene.workoutActors[cue.key] = actor
				}
			} else if actor != nil && cue.position != nil {
				actor.SetLocation(scene.tile(cue.position[0], cue.position[1]))
			}
			if actor != nil && cue.walk != nil {
				actor.MovementQueue().AddSteps(scene.tile(cue.walk[0], cue.walk[1]))
			}
			if actor != nil && cue.animation != nil {
				actor.PerformAnimation(*cue.animation, 0)
			}
			if actor != nil && cue.hasChat {
				actor.ForceChat(cue.chat)
			}
			if actor != nil && cue.graphic != nil {
				actor.PerformGraphic(cue.graphic[0], 0, cue.graphic[1])
			}
		}
	}
	sender := bimSenderOf(player)
	if event.cameraReset && sender != nil {
		sender.SendCameraReset()
	}
	if event.fade != nil {
		bimFadeArgs(player, *event.fade)
	}
	if event.clearDialogue {
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		game.SendStatementDialogue(player, "", false)
	}
	if event.tileGraphic != nil && sender != nil {
		tile := scene.tile(event.tileGraphic.position[0], event.tileGraphic.position[1])
		sender.SendGraphic(event.tileGraphic.id, 0, event.tileGraphic.delay, tile.X, tile.Y, tile.Z)
	}
	if event.projectile != nil && sender != nil {
		cue := event.projectile
		sender.SendProjectile(
			scene.tile(cue.source[0], cue.source[1]),
			scene.tile(cue.target[0], cue.target[1]),
			0, cue.end, cue.id, float64(cue.startHeight), float64(cue.endHeight),
			-1, cue.start, cue.angle, cue.progress, -1)
	}
	for _, sound := range event.sounds {
		bimSound(player, sound[0], sound[1])
	}
	if event.animation != nil {
		player.PerformAnimation(*event.animation, event.animationDelay)
	}
	if event.walk != nil {
		b.sceneRun(player, scene, event.walk[0], event.walk[1], event.walk[2])
	}
	if event.camera != nil {
		bimCameraRates(player, scene, event.camera, nil)
	}
	if event.look != nil {
		bimCameraRates(player, scene, nil, event.look)
	}
	if event.line != nil {
		b.trainingLine(player, *event.line)
	}
}

// trainingLine shows one Atlas montage line from the
// transcript (the steps after the first menu option).
func (b *belowIceMountain) trainingLine(player *game.Player, index int) {
	record := b.rt.transcriptRecord(bimPage)
	if record == nil {
		return
	}
	steps := record.Variants["checkal-the-strongman-talking-to-atlas"]
	if len(steps) == 0 {
		return
	}
	last := steps[len(steps)-1]
	if len(last.Options) == 0 || index < 0 || index >= len(last.Options[0].Steps) {
		return
	}
	line := last.Options[0].Steps[index]
	strong := "strongman"
	if appearance := player.Appearance(); appearance != nil && !appearance.IsMale() {
		strong = "strongwoman"
	}
	text := strings.ReplaceAll(line.Text, "[strongman/strongwoman]", strong)
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewNpcDialogue(0, atlasNPCID, text))
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
	if sender := bimSenderOf(player); sender != nil {
		sender.SendInterfaceFlagsRange((231<<16)|5, -1, -1, 0)
	}
}

func (b *belowIceMountain) startTraining(player *game.Player) {
	if b.training[player] != nil {
		return
	}
	scene := b.newTrainingScene(player, "", 0)
	scene.workoutActors = make(map[string]*game.NPC)
	scene.setTemplate(&bimTemplates[0])
	b.training[player] = scene
	player.SetAttribute(bimTrainingAttr, 1)
	scene.tia.PrivateArea.Area.Enter(player)
	first := bimWorkout[0].position
	bimMoveTo(player, scene.tile(first[0], first[1]))
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
	}
	if sender := bimSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	b.rt.emitEvent("music:unlock-track", map[string]any{"player": player, "trackId": 689})
	b.sendSong(player, 689)
	for _, event := range bimWorkout {
		event := event
		b.later(max(1, event.tick), func() { b.trainingAction(player, scene, event) })
	}
	b.later(206, func() {
		if b.training[player] != scene || !player.IsRegistered() {
			return
		}
		if b.memberState(player, bimCheckalAttr) < 15 {
			b.setMemberState(player, bimCheckalAttr, 15)
		}
		bimSetFlag(player, bimFlexUnlockedAttr, true)
		sessions := bimAttr(player, bimAtlasSessionsAttr) + 1
		if sessions > 65536 {
			sessions = 65536
		}
		player.SetAttribute(bimAtlasSessionsAttr, sessions)
		bimSetFlag(player, bimAtlasDeclinedAttr, false)
		b.syncVariables(player)
		b.rt.startTranscriptSelect(player, atlasNPCID, bimPage,
			"checkal-the-strongman-talking-to-atlas", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) == 0 {
					return nil
				}
				last := steps[len(steps)-1]
				if len(last.Options) == 0 || len(last.Options[0].Steps) <= 7 {
					return nil
				}
				return last.Options[0].Steps[7:]
			})
	})
}

func (b *belowIceMountain) stopTraining(player *game.Player, returnToHall bool) {
	scene := b.training[player]
	if scene == nil {
		return
	}
	delete(b.training, player)
	player.SetAttribute(bimTrainingAttr, 0)
	player.SetForceMovement(nil)
	bimFreeze(player, false)
	if sender := bimSenderOf(player); sender != nil {
		sender.SendCameraReset()
		sender.CloseSubInterface(sceneFadeUID)
	}
	for _, npc := range scene.tia.PrivateArea.Area.GetNPCs() {
		b.api.RemoveNpc(npc)
	}
	if returnToHall {
		bimMoveTo(player, game.Location{X: 3075, Y: 3440, Z: 0})
	}
	b.destroyScene(scene)
}

// ---- dialogue lines ----

func (b *belowIceMountain) fillRpsSigns(player *game.Player, text string) string {
	pick := b.rpsPicks[player]
	if pick == "" {
		pick = "Rock"
	}
	burntofs := bimRPSBeats[pick]
	replacer := strings.NewReplacer(
		"[winning sign]", strings.ToLower(bimRPSBeats[pick]),
		"[losing sign]", strings.ToLower(bimRPSLoses[pick]),
		"[chosen sign]", strings.ToLower(pick),
		"[sign that gets beaten by Burntof's]", strings.ToLower(bimRPSLoses[bimRPSLoses[pick]]),
		"[sign that beats Burntof's]", strings.ToLower(bimRPSBeats[burntofs]),
	)
	return replacer.Replace(text)
}

func (b *belowIceMountain) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, text := event.Player, event.NPCID, event.Text
	after := func(action func()) { event.After = action }
	before := func(action func()) {
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			action()
		}
	}
	scene := b.storyScenes[player]
	if scene == nil {
		scene = b.arenas[player]
	}
	if scene != nil {
		if event.Step.Presentation == "overhead" {
			event.Skip = true
			return
		}
		for _, start := range bimHeldSceneLines {
			if strings.HasPrefix(text, start) {
				event.HoldTicks = bimSceneLineHold
			}
		}
		for _, aside := range bimBurntofAsides {
			if strings.HasPrefix(text, aside[0]) {
				chat := aside[1]
				before(func() {
					if len(scene.crew) > 0 && scene.crew[0] != nil {
						scene.crew[0].ForceChat(chat)
					}
				})
			}
		}
		sound := func(id int) { bimSound(player, id, 0) }
		switch {
		case strings.HasPrefix(text, "Jusht got to plashe"):
			before(func() { sound(4980) })
		case strings.HasPrefix(text, "... little bit of dyn"):
			before(func() { sound(4990); b.fuseHiss(player, scene) })
		case text == "... and there we go!":
			before(func() { sound(4992) })
		case text == "Now we light the fushe!":
			before(func() { sound(4987) })
		case strings.HasPrefix(text, "Clock'sh ticking"):
			before(func() {
				sound(4973)
				if len(scene.crew) > bimCrewBurntof {
					bimSceneWalk(scene.crew[bimCrewBurntof], scene,
						[][2]int{{2997, 3493}, {2996, 3492}, {2995, 3491}, {2994, 3490}, {2994, 3489}})
				}
			})
		case text == "Right, let's see what hidden surprises you have in store for me.":
			after(func() {
				bimCameraRates(player, scene, nil, bimCamR(2952, 5764, 250, 1, 1))
				bimCameraRates(player, scene, bimCamR(2954, 5772, 500, 1, 1), nil)
				b.sceneRun(player, scene, 2952, 5764, 1)
			})
		case text == "That would have been nasty.":
			after(func() {
				b.sceneLater(player, scene, 1, func() {
					bimCameraRates(player, scene, nil, bimCamR(2952, 5766, 250, 1, 1))
					bimCameraRates(player, scene, bimCamR(2954, 5773, 500, 1, 1), nil)
					b.sceneRun(player, scene, 2952, 5766, 2)
				})
			})
		case text == "Now to disarm it...":
			before(func() { player.PerformAnimation(bimDisarmSeq, 0); sound(4982) })
		case text == "Maybe this will work?":
			before(func() { player.PerformAnimation(bimDisarmSeq, 0); sound(4978) })
		case text == "That got it!":
			before(func() {
				player.PerformAnimation(bimDisarmSeq, 0)
				sound(4991)
				sound(4981)
				for _, wire := range scene.tripwires {
					if manager := b.api.GetObjectManager(); manager != nil {
						manager.Deregister(wire, true)
					}
				}
				scene.tripwires = nil
			})
			after(func() {
				if b.quest.GetStage(player) == bimStageRecruited {
					b.quest.SetStage(player, bimStageGuardian)
				}
				b.setMainProgress(player, 30)
			})
		case strings.HasPrefix(text, "Looks like Willow left a bag behind"):
			before(func() {
				face := scene.tile(2950, 5769)
				player.SetPositionToFace(&face)
				player.PerformAnimation(bimBagLookSeq, 0)
			})
		case text == "You're impressed? There's nothing here but dust and fallen rocks.":
			before(func() {
				b.sceneLater(player, scene, 2, func() {
					bimCameraRates(player, scene, bimCamR(2959, 5768, 800, 2, 2), nil)
				})
			})
		case strings.HasPrefix(text, "Thrilled?"):
			before(func() {
				if len(scene.crew) > 0 {
					bimSceneWalk(scene.crew[0], scene, [][2]int{{2949, 5773}, {2949, 5774}, {2949, 5775}})
				}
			})
		case strings.HasPrefix(text, "Of course it's about the money"):
			before(func() {
				if len(scene.crew) > 0 {
					bimSceneWalk(scene.crew[0], scene, [][2]int{{2950, 5776}, {2951, 5777}, {2951, 5778}})
				}
			})
		case strings.HasPrefix(text, "We're not a team"):
			before(func() {
				if len(scene.crew) > 0 && scene.crew[0] != nil {
					face := scene.tile(2951, 5779)
					scene.crew[0].SetPositionToFace(&face)
				}
			})
		case strings.HasPrefix(text, "But your usefulness"):
			before(func() {
				if len(scene.crew) > 0 {
					bimSceneWalk(scene.crew[0], scene, [][2]int{{2951, 5777}, {2951, 5776}, {2951, 5775}})
				}
			})
		case strings.HasPrefix(text, "I can't risk you"):
			before(func() {
				if len(scene.crew) > 0 {
					bimSceneWalk(scene.crew[0], scene, [][2]int{{2950, 5775}})
					b.sceneLater(player, scene, 3, func() {
						bimSceneWalk(scene.crew[0], scene, [][2]int{{2951, 5775}, {2952, 5775}, {2953, 5775}})
					})
				}
			})
		case strings.HasPrefix(text, "It's not about the money though, right?"):
			before(func() {
				if len(scene.crew) > 0 && scene.crew[0] != nil {
					face := scene.tile(2947, 5775)
					scene.crew[0].SetPositionToFace(&face)
				}
				bimCameraRates(player, scene, bimCamR(2952, 5763, 800, 2, 2), bimCamR(2952, 5773, 70, 1, 1))
			})
		case text == "What was that noise?":
			before(func() {
				if len(scene.crew) > 3 && scene.crew[3] != nil {
					face := scene.tile(2953, 5775)
					scene.crew[3].SetPositionToFace(&face)
				}
				bimCameraRates(player, scene, bimCamR(2946, 5768, 700, 5, 5), bimCamR(2953, 5774, 100, 5, 5))
			})
		case text == "Uh... it wasn't me!":
			before(func() {
				for index, tile := range [][2]int{{2953, 5771}, {2953, 5775}, {2953, 5775}} {
					if index < len(scene.crew) && scene.crew[index] != nil {
						face := scene.tile(tile[0], tile[1])
						scene.crew[index].SetPositionToFace(&face)
					}
				}
			})
		case strings.HasPrefix(text, "Holy Zamorak!"):
			before(func() {
				if len(scene.crew) > 3 && scene.crew[3] != nil {
					face := scene.tile(2952, 5778)
					scene.crew[3].SetPositionToFace(&face)
				}
			})
		case text == "What the!":
			after(func() {
				b.sceneLater(player, scene, 1, func() {
					bimCameraRates(player, scene, bimCamR(2955, 5772, 450, 2, 2), bimCamR(2952, 5778, 250, 5, 5))
				})
			})
		}
	}
	if npcID == willowNPCID {
		if text == "What happened?" && b.quest.GetStage(player) == bimStageStarted &&
			b.mainProgress(bimStageStarted, player) < 7 {
			after(func() { b.setMainProgress(player, 7) })
		}
		if strings.HasPrefix(text, "I have no idea where he is these days") &&
			b.quest.GetStage(player) == bimStageStarted {
			after(func() { b.setMainProgress(player, 10) })
		}
		if strings.HasPrefix(text, "Exactly. So who are you to judge?") {
			after(func() { b.setMainProgress(player, 25) })
		}
	}
	if npcID == checkalNPCID {
		if strings.HasPrefix(text, "If you can survive his rigorous") {
			after(func() { b.setMemberState(player, bimCheckalAttr, 5) })
		}
		if text == "Thank you my friend, I will meet you there." {
			after(func() {
				b.setMemberState(player, bimCheckalAttr, 40)
				b.checkAllRecruited(player)
				b.recruitExit(player, checkalNPCID,
					"checkal-the-strongman-talking-to-checkal-after-completing-atlas-training", text, 4, 5)
			})
		}
	}
	if npcID == atlasNPCID && text == "My work is done. Return to Checkal and show him your new-found muscles." {
		after(func() {
			b.stopTraining(player, true)
			bimFade(player, false, 0)
		})
	}
	if npcID == atlasNPCID && text == "That's a lot of money!" {
		after(func() { b.setMemberState(player, bimCheckalAttr, 10) })
	}
	if text == "I can't believe they ran so quickly. I suppose I should take care of this thing." {
		after(func() {
			area := b.arenas[player]
			if area == nil || b.quest.GetStage(player) != bimStageGuardian {
				return
			}
			for _, actor := range area.crew {
				if actor != nil {
					b.api.RemoveNpc(actor)
				}
			}
			if area.awakening != nil {
				b.api.RemoveNpc(area.awakening)
			}
			b.sceneLater(player, area, 2, func() {
				if sender := bimSenderOf(player); sender != nil {
					sender.SendCameraReset()
				}
			})
			b.sceneLater(player, area, 5, func() {
				delete(b.storyScenes, player)
				player.SetAttribute(bimStorySceneAttr, 0)
				bimFreeze(player, false)
				bimFade(player, false, 0)
				if guardian := b.spawnGuardian(player); guardian != nil && guardian.GetCombat() != nil {
					guardian.GetCombat().Attack(&player.Mobile)
				}
			})
		})
	}
	if npcID == marleyNPCID {
		if strings.HasPrefix(text, "Don't be like that!") {
			after(func() { b.setMemberState(player, bimMarleyAttr, 5) })
		}
		if text == "Excellent! I'll be on my way then." {
			after(func() {
				b.setMemberState(player, bimMarleyAttr, 40)
				b.checkAllRecruited(player)
				b.recruitExit(player, marleyNPCID, "marley-the-thief-returning-to-marley", text, 3, 5)
			})
		}
		if b.memberState(player, bimMarleyAttr) == 35 &&
			(text == "Hey Marley. I've managed to get your Steak sandwich." ||
				text == "Ah, just in time for my afternoon snack. Pass it over.") {
			event.Skip = true
		}
	}
	if npcID == cook2NPCID && (strings.HasPrefix(text, "To start, you need") ||
		strings.HasPrefix(text, "Then, you take some bread.")) {
		after(func() {
			bimSetFlag(player, bimCookTalkedAttr, true)
			b.setMemberState(player, bimMarleyAttr, 10)
		})
	}
	if npcID == burntofNPCID || npcID == burntof2NPCID {
		if text == "Are you Burntof?" {
			after(func() {
				bimSetFlag(player, bimBurntofAskedAttr, true)
				b.setMemberState(player, bimBurntofAttr, 5)
			})
		}
		if strings.Contains(text, "have the game upshtairs away from everyone.") {
			after(func() {
				b.rt.startTranscript(player, burntofNPCID, bimPage,
					"burntof-master-of-explosives-rock-paper-scissors", nil)
			})
		}
		if text == "Hmmm... *hic*" {
			after(func() { b.setMemberState(player, bimBurntofAttr, 15) })
		}
		if text == "Are you okay Burntof? I clearly beat you. Check my hand again." {
			after(func() {
				b.setMemberState(player, bimBurntofAttr, 40)
				b.checkAllRecruited(player)
			})
		}
	}
	if bimRamarnoIDs[npcID] && text == "Bless my beard..." &&
		b.quest.GetStage(player) == bimStageGuardianDead {
		after(func() {
			area := b.arenas[player]
			b.transitionFade(player, area, 8, 3)
			b.sceneLater(player, area, 5, func() {
				if sender := bimSenderOf(player); sender != nil {
					sender.SendCameraReset()
				}
			})
			b.later(8, func() {
				if b.quest.GetStage(player) != bimStageGuardianDead ||
					(area != nil && player.PrivateArea() != area.tia.PrivateArea) {
					return
				}
				bimMoveTo(player, game.Location{X: 2950, Y: 5769, Z: 0})
				if area != nil {
					b.destroyScene(area)
				}
				bimFreeze(player, false)
				b.quest.Complete(player, CompleteOptions{})
			})
		})
	}
	if bimRamarnoIDs[npcID] && strings.HasPrefix(text, "So I find barronite in the ruins") {
		after(func() {
			player.SetAttribute(bimMetRamarnoAttr, 2)
			b.syncVariables(player)
		})
	}
	if bimRamarnoIDs[npcID] && strings.HasPrefix(text, "The player will automatically speak") {
		event.Skip = true
		return
	}
	if npcID == atlasNPCID && strings.Contains(text, "[times done]") {
		event.Text = strings.ReplaceAll(text, "[times done]",
			strconv.Itoa(bimAttr(player, bimAtlasSessionsAttr)))
		text = event.Text
	}
	event.Text = b.fillRpsSigns(player, text)
}

// ---- dialogue actions ----

func (b *belowIceMountain) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, stepID := event.Player, event.NPCID, event.StepID
	switch stepID {
	case "below-ice-mountain:statement":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Statement: true}
		return
	case "below-ice-mountain:coins-found":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{bimCoinsPileObjectID}}
		return
	case "below-ice-mountain:drink":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{b.drinkBox[player]}}
		return
	case "below-ice-mountain:sandwich":
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: []int{bimSteakSandwichItemID}}
		return
	case bimMarleyEatsStep:
		marley := event.NPC
		bite := func() {
			if marley != nil {
				marley.PerformAnimation(bimMarleyEatSeq, 0)
			}
			bimSound(player, bimMarleyEatSound, 0)
		}
		bite()
		b.later(2, bite)
		b.later(4, bite)
		b.pauseSceneAction(event, "marley-the-thief-returning-to-marley", 6, nil, nil, bimActionMarleyHandover)
		return
	case bimBagWalkStep:
		if area := b.arenas[player]; area != nil {
			b.sceneRun(player, area, 2951, 5769, 4)
			b.sceneLater(player, area, 5, func() {
				face := area.tile(2950, 5769)
				player.SetPositionToFace(&face)
			})
		}
		b.pauseSceneAction(event, "finishing-up", 6, func() {
			player.ForceChat("Hmm...")
			player.PerformAnimation(bimBagRummageSeq, 0)
		}, []definition.DialogueStep{bimBagRummageMessage, bimBagPickupAction, bimBagCoinsMessage},
			bimActionBagRummage)
		return
	case bimBagPickupStep:
		b.later(1, func() { player.PerformAnimation(bimBagPickupSeq, 0) })
		b.pauseSceneAction(event, "finishing-up", 3, nil,
			[]definition.DialogueStep{bimBagCoinsMessage}, bimActionBagRummage)
		return
	}
	if !bimDialogueStepIDs[stepID] {
		return
	}
	switch stepID {
	case bimActionCheckalFlex, bimActionCheckalFlex2:
		if npcID != checkalNPCID || b.memberState(player, bimCheckalAttr) < 15 {
			return
		}
		event.Handled = true
		event.End = true
		b.setMemberState(player, bimCheckalAttr, 20)
		bimSetFlag(player, bimCheckalPromptAttr, true)
		bimStatement(player, "Show your strength by <col=ef1020>flexing</col> your muscles.")
	case bimActionTrainStart:
		event.Handled = true
		b.startTraining(player)
	case bimActionFlexUnlock:
		event.Handled = true
		bimSetFlag(player, bimFlexUnlockedAttr, true)
		b.syncVariables(player)
		player.PerformAnimation(bimFlexAnimationID, 0)
		b.pauseSceneAction(event, "checkal-the-strongman-talking-to-atlas", 6, nil,
			[]definition.DialogueStep{
				{Type: "message", Text: "You have unlocked the <col=ef1020>flex</col> emote!", HasText: true, ID: "below-ice-mountain:statement"},
			}, stepID)
	case bimActionTrainEnd, bimActionAtlasPayPrompt, bimActionAtlasPayPrompt2:
		event.Handled = true
	case bimActionAtlasReplay:
		event.Handled = true
		if !bimHeld(player, coinsItemID, 25000) {
			return
		}
		player.Inventory().DeleteNumber(coinsItemID, 25000)
		b.startTraining(player)
	case bimActionBurntofDrink, bimActionBurntofDrink2:
		if npcID != burntofNPCID && npcID != burntof2NPCID {
			return
		}
		event.Handled = true
		drink := b.takeAlcohol(player)
		if drink == 0 {
			event.End = true
			return
		}
		b.setMemberState(player, bimBurntofAttr, 10)
		b.drinkBox[player] = drink
		b.rt.startTranscriptSelect(player, burntofNPCID, bimPage,
			"burntof-master-of-explosives-talking-to-burntof", nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				tail := bimSceneTail(steps, bimActionBurntofDrink)
				if len(tail) == 0 {
					return nil
				}
				remark := "That'sh good shtuff."
				switch drink {
				case bimDwarvenStoutItemID:
					remark = "Ah! A [lad/lass] of fhine taste *hic*. I love Dwarven shtout!"
				case bimMindBombItemID:
					remark = "No messhing around with you! Only the strong stuff, I like it!"
				}
				first := tail[0]
				first.Text = remark
				first.HasText = true
				out := []definition.DialogueStep{
					{Type: "message", Text: "You give Burntof the drink.", HasText: true,
						ID: "below-ice-mountain:drink"},
					first,
				}
				return append(out, tail[1:]...)
			})
	case bimActionRPSStart:
		b.startRpsScene(event)
	case bimActionRPSTina:
		if scene := b.storyScenes[player]; scene != nil {
			tina := b.sceneActor(player, scene, tina2NPCID, 2956, 3373, -1)
			if tina != nil {
				tina.MovementQueue().AddSteps(scene.tile(2955, 3373))
				tina.MovementQueue().AddSteps(scene.tile(2955, 3371))
				tina.MovementQueue().AddSteps(scene.tile(2956, 3371))
			}
			b.sceneLater(player, scene, 7, func() {
				if scene.burntof != nil {
					face := scene.tile(2956, 3371)
					scene.burntof.SetPositionToFace(&face)
				}
				if tina != nil {
					face := scene.tile(2956, 3370)
					tina.SetPositionToFace(&face)
				}
			})
		}
		b.pauseSceneAction(event, "burntof-master-of-explosives-rock-paper-scissors", 8, nil, nil, stepID)
	case bimActionRPSRound1, bimActionRPSRound2, bimActionRPSRound3, bimActionRPSCheat:
		scene := b.storyScenes[player]
		if stepID != bimActionRPSCheat {
			player.PerformAnimation(8928, 0)
			player.ForceChat("Rock, paper, scissors!")
			if scene != nil && scene.burntof != nil {
				scene.burntof.PerformAnimation(8921, 0)
				scene.burntof.ForceChat("Rock, paper, uhm... scissors!")
			}
		}
		message := definition.DialogueStep{
			Type: "message", Text: b.fillRpsSigns(player, event.Text), HasText: true,
			ID: "below-ice-mountain:statement",
		}
		ticks := 5
		if stepID == bimActionRPSCheat {
			ticks = 2
		}
		b.pauseSceneAction(event, "burntof-master-of-explosives-rock-paper-scissors", ticks, nil,
			[]definition.DialogueStep{message}, stepID)
	case bimActionRPSEnd:
		scene := b.storyScenes[player]
		bimSound(player, 2401, 0)
		b.sceneLater(player, scene, 3, func() { bimFade(player, true, 0) })
		b.pauseSceneAction(event, "burntof-master-of-explosives-rock-paper-scissors", 8, func() {
			b.endStoryScene(player, game.Location{X: 2956, Y: 3368, Z: 0})
			bimFade(player, false, 0)
		}, nil, stepID)
	case bimActionMarleyHandover:
		if npcID != marleyNPCID {
			return
		}
		event.Handled = true
		if bimHeld(player, bimSteakSandwichItemID, 1) {
			player.Inventory().DeleteNumber(bimSteakSandwichItemID, 1)
			b.setMemberState(player, bimMarleyAttr, 35)
			event.Steps = []definition.DialogueStep{
				{Type: "message", Text: "You give the steak sandwich to Marley.", HasText: true, ID: "below-ice-mountain:sandwich"},
				{Type: "action", ID: bimMarleyEatsStep},
			}
		}
	case bimActionCutsceneBegin:
		b.startEntranceScene(event)
	case bimActionCutsceneInside:
		event.Handled = true
		old := b.storyScenes[player]
		delete(b.storyScenes, player)
		arena := b.enterArena(player)
		b.storyScenes[player] = arena
		b.destroyScene(old)
		bimMoveTo(player, arena.tile(2953, 5769))
		bimFreeze(player, true)
		arena.crew = []*game.NPC{
			b.sceneActor(player, arena, burntof3NPCID, 2950, 5772, 7),
			b.sceneActor(player, arena, checkal2NPCID, 2956, 5770, 3),
			b.sceneActor(player, arena, marley2NPCID, 2952, 5772, 7),
			b.sceneActor(player, arena, willow2NPCID, 2953, 5771, 6),
		}
		for index, actor := range arena.crew {
			if actor == nil {
				continue
			}
			faceY := 5770
			if index == 1 {
				faceY = 5771
			}
			face := arena.tile(2953, faceY)
			actor.SetPositionToFace(&face)
		}
		face := arena.tile(2953, 5770)
		player.SetPositionToFace(&face)
		b.sceneLater(player, arena, 3, func() {
			bimSceneCamera(player, arena, bimCam(2952, 5761, 200), bimCam(2952, 5768, 50))
		})
		b.sceneLater(player, arena, 5, func() {
			bimCameraRates(player, arena, bimCamR(2952, 5763, 800, 2, 2), bimCamR(2952, 5771, 50, 1, 1))
		})
		if b.quest.GetStage(player) == bimStageRecruited {
			b.quest.SetStage(player, bimStageGuardian)
		}
		b.setMainProgress(player, 30)
		b.sceneLater(player, arena, 3, func() {
			b.rt.emitEvent("music:unlock-track", map[string]any{"player": player, "trackId": 691})
			b.sendSong(player, 691)
		})
		b.transitionFade(player, arena, 5, 0)
		b.pauseSceneAction(event, bimEntranceVariant, 7, nil, nil, stepID)
	case bimActionGuardianWakes:
		event.Handled = true
		if area := b.arenas[player]; area != nil {
			area.awakening = b.sceneActor(player, area, guardianAwakeNPCID, 2952, 5778, -1)
			if area.awakening != nil {
				area.awakening.PerformAnimation(8944, 0)
				face := area.tile(2953, 5769)
				area.awakening.SetPositionToFace(&face)
			}
			bimCameraRates(player, area, bimCamR(2948, 5771, 700, 1, 1), bimCamR(2953, 5778, 100, 1, 1))
			bimCameraShake(player, 0, 5)
			b.sceneLater(player, area, 2, func() {
				if sender := bimSenderOf(player); sender != nil {
					sender.SendCameraReset()
				}
				bimCameraRates(player, area, bimCamR(2948, 5771, 700, 232, 232), bimCamR(2952, 5778, 150, 2, 2))
			})
			bimSound(player, 4972, 0)
		}
		b.setMainProgress(player, 35)
		if b.arenas[player] == nil {
			b.spawnGuardian(player)
		}
		b.pauseSceneAction(event, bimEntranceVariant, 5, nil, nil, stepID)
	case bimActionCutsceneEnd:
		bimFade(player, true, 15)
		b.pauseSceneAction(event, bimEntranceVariant, 2, nil, nil, stepID)
	case bimActionBagRummage:
		event.Handled = true
		if b.quest.GetStage(player) == bimStageGuardianDead {
			bimSetFlag(player, bimRewardPendingAttr, true)
			if area := b.arenas[player]; area != nil {
				bimCameraRates(player, area, bimCamR(2955, 5772, 450, 2, 2), bimCamR(2951, 5769, 300, 2, 2))
			}
			event.Steps = []definition.DialogueStep{
				{Type: "action", ID: bimBagWalkStep},
				bimBagRummageMessage, bimBagPickupAction, bimBagCoinsMessage,
			}
		}
	case bimActionDoorsOpen:
		event.Handled = true
		area := b.arenas[player]
		if area != nil {
			b.sourceObject(area, bigDoor5ObjectID, 2951, 5780, 0, 10)
			b.sourceObject(area, bigDoor6ObjectID, 2954, 5780, 0, 10)
			face := area.tile(2952, 5778)
			player.SetPositionToFace(&face)
			ramarno := b.sceneActor(player, area, ramarnoSceneNPCID, 2952, 5778, -1)
			b.sceneLater(player, area, 1, func() {
				if ramarno != nil {
					face := area.tile(2951, 5769)
					ramarno.SetPositionToFace(&face)
				}
			})
		}
		bimCameraShake(player, 0, 15)
		b.sceneLater(player, area, 3, func() {
			if sender := bimSenderOf(player); sender != nil {
				sender.SendCameraReset()
			}
			if area != nil {
				bimSceneCamera(player, area, bimCam(2955, 5772, 450), bimCam(2951, 5769, 300))
			}
		})
		bimSound(player, 67, 0)
		bimSound(player, 4994, 0)
		b.pauseSceneAction(event, "finishing-up", 3, nil, nil, stepID)
	case bimActionRamarnoDeparts:
		event.Handled = true
		bimFade(player, true, 0)
		event.Steps = []definition.DialogueStep{
			{Type: "message", Text: "Ramarno departs for his workshop.", HasText: true, ID: "below-ice-mountain:statement"},
		}
		b.later(3, func() {
			if !player.IsRegistered() {
				return
			}
			bimSetFlag(player, bimMetRamarnoAttr, true)
			b.syncVariables(player)
			bimFade(player, false, 0)
		})
	default:
		if bimBranchContinueIDs[stepID] {
			event.Handled = true
			return
		}
		b.handleEntranceSceneAction(event)
	}
}

// ---- guardian arena ----

// newArena builds one GuardianArena (13x13 over the
// 2054 rebuild) with its canAttack/postLeave hooks.
func (b *belowIceMountain) newArena(player *game.Player) *bimScene {
	scene := &bimScene{
		owner: player, name: "Below Ice Mountain", sourcePlane: 0,
		tia:   game.NewTemplatedInstanceArea(13, 13),
		mined: make(map[int]bool),
	}
	scene.setTemplate(bimTemplateAt(2054))
	area := scene.tia.PrivateArea.Area
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		guardian := b.guardians[player]
		allowed := guardian != nil &&
			((attacker.AsPlayer() == player && target.AsNPC() == guardian) ||
				(target.AsPlayer() == player && attacker.AsNPC() == guardian))
		return &allowed
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == player {
			if npc := b.guardians[player]; npc != nil {
				b.api.RemoveNpc(npc)
			}
			delete(b.guardians, player)
			delete(b.arenas, player)
			delete(b.mining, player)
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return scene
}

func (b *belowIceMountain) enterArena(player *game.Player) *bimScene {
	area := b.arenas[player]
	if area == nil || area.tia.Destroyed() {
		area = b.newArena(player)
		b.arenas[player] = area
	}
	area.tia.PrivateArea.Area.Enter(player)
	bimMoveTo(player, area.tile(bimRuinsArrival.X, bimRuinsArrival.Y))
	hasPillar := false
	for _, object := range area.tia.PrivateArea.GetObjects() {
		if object.ID() == structuralPillarObjectID {
			hasPillar = true
		}
	}
	if !hasPillar {
		for _, tile := range bimPillarTiles {
			object := game.NewGameObject(structuralPillarObjectID,
				area.tile(tile.x, tile.y), 10, tile.face, area.tia.PrivateArea)
			if manager := b.api.GetObjectManager(); manager != nil {
				manager.Register(object, true)
			}
		}
	}
	return area
}

func (b *belowIceMountain) spawnGuardian(player *game.Player) *game.NPC {
	if existing := b.guardians[player]; existing != nil && existing.IsRegistered() {
		return existing
	}
	area := b.arenas[player]
	if area == nil {
		area = b.enterArena(player)
	}
	tile := area.tile(2952, 5778)
	npc := b.api.SpawnNpc(ancientGuardianNPCID, game.Location{X: tile.X, Y: tile.Y, Z: 0}, player)
	if npc != nil {
		// combat:no-regen has no Go flag store (see header).
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		area.tia.PrivateArea.Area.Enter(npc)
		b.guardians[player] = npc
	}
	return npc
}

func (b *belowIceMountain) positionForFinishingScene(player *game.Player, area *bimScene) {
	bimMoveTo(player, area.tile(2952, 5773))
	face := area.tile(2952, 5774)
	player.SetPositionToFace(&face)
	player.PerformAnimation(-1, 0)
}

func (b *belowIceMountain) defeatGuardian(player *game.Player) {
	if b.quest.GetStage(player) != bimStageGuardian {
		return
	}
	b.quest.SetStage(player, bimStageGuardianDead)
	delete(b.guardians, player)
	if combat := player.GetCombat(); combat != nil {
		combat.Reset()
	}
	bimFreeze(player, true)
	area := b.arenas[player]
	b.transitionFade(player, area, 7, 1)
	b.sceneLater(player, area, 6, func() {
		b.positionForFinishingScene(player, area)
		if sender := bimSenderOf(player); sender != nil {
			sender.SendCameraReset()
		}
	})
	b.sceneLater(player, area, 7, func() {
		bimSceneCamera(player, area, bimCam(2957, 5777, 450), bimCam(2952, 5773, 300))
	})
	b.later(9, func() {
		if b.quest.GetStage(player) == bimStageGuardianDead &&
			(area == nil || player.PrivateArea() == area.tia.PrivateArea) {
			b.rt.startTranscript(player, ramarnoNPCID, bimPage, "finishing-up", nil)
		}
	})
}

func (b *belowIceMountain) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NpcID != ancientGuardianNPCID {
		return
	}
	player := event.Killer
	if player == nil || b.guardians[player] != event.NPC {
		return
	}
	b.defeatGuardian(player)
}

func (b *belowIceMountain) handlePlayerLogout(event *plugins.PlayerLogoutEvent) {
	player := event.Player
	if npc := b.guardians[player]; npc != nil {
		delete(b.guardians, player)
		b.api.RemoveNpc(npc)
	}
	arena := b.arenas[player]
	delete(b.arenas, player)
	b.destroyScene(arena)
	b.stopTraining(player, true)
	if b.storyScenes[player] != nil {
		tile := bimEntranceArrival
		if bimAttr(player, bimStorySceneAttr) == 1 {
			tile = game.Location{X: 2956, Y: 3368, Z: 0}
		}
		b.endStoryScene(player, tile)
	}
}

// ---- object interactions ----

func (b *belowIceMountain) handleEntrance(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	stage := b.quest.GetStage(player)
	if stage < bimStageRecruited {
		event.Handled = true
		player.SendMessage("The way is blocked.")
		return
	}
	event.Handled = true
	switch {
	case stage == bimStageRecruited:
		b.rt.startTranscript(player, willowNPCID, bimPage, bimEntranceVariant, nil)
	case stage >= bimStageComplete:
		bimMoveTo(player, game.Location{X: 2952, Y: 5762, Z: 0})
	default:
		b.enterArena(player)
		if stage == bimStageGuardian {
			player.SetAttribute(bimPillarsMinedAttr, 0)
			if guardian := b.spawnGuardian(player); guardian != nil && guardian.GetCombat() != nil {
				guardian.GetCombat().Attack(&player.Mobile)
			}
		}
	}
}

func (b *belowIceMountain) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.ClickType != 1 {
		return
	}
	switch event.ObjectID {
	case ruinsEntranceObjectID, ruinsEntranceBaseObjectID:
		b.handleEntrance(event)
	case ruinsExitObjectID:
		event.Handled = true
		bimMoveTo(event.Player, bimEntranceArrival)
	case structuralPillarObjectID:
		b.handlePillarMine(event)
	}
}

func (b *belowIceMountain) handleWillowsBag(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != willowsBagObjectID ||
		b.quest.GetStage(event.Player) != bimStageGuardianDead {
		return false
	}
	event.Handled = true
	if area := b.arenas[event.Player]; area != nil &&
		event.Player.PrivateArea() == area.tia.PrivateArea {
		b.positionForFinishingScene(event.Player, area)
	}
	b.rt.startTranscript(event.Player, ramarnoNPCID, bimPage, "finishing-up", nil)
	return true
}

func (b *belowIceMountain) handlePillarMine(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	if b.quest.GetStage(player) != bimStageGuardian {
		return
	}
	event.Handled = true
	area := b.arenas[player]
	if area == nil || player.PrivateArea() != area.tia.PrivateArea {
		return
	}
	location := event.Location
	index := -1
	for i, tile := range bimPillarTiles {
		if area.tile(tile.x, tile.y).Equals(location) {
			index = i
		}
	}
	if _, miningNow := b.mining[player]; index < 0 || area.mined[index] || miningNow {
		return
	}
	if player.Skills().CurrentLevel(game.SkillMining) < 10 {
		player.SendMessage("You need a Mining level of at least 10 to mine this rock.")
		return
	}
	request := &mining.BestPickaxeRequest{Player: player}
	b.rt.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		player.SendMessage("You don't have a pickaxe which you can use.")
		return
	}
	player.PerformAnimation(request.Pickaxe.Animation, 0)
	b.mining[player] = index
	// shortcut: capture 1636 takes the combat route; the
	// eight-tick mining delay is unverified against a
	// mining capture (upstream's own note).
	b.later(8, func() {
		if current, ok := b.mining[player]; !ok || current != index {
			return
		}
		delete(b.mining, player)
		if player.PrivateArea() != area.tia.PrivateArea ||
			b.quest.GetStage(player) != bimStageGuardian ||
			!player.Location().IsWithinDistance(location, 2) {
			return
		}
		area.mined[index] = true
		player.PerformAnimation(-1, 0)
		for _, object := range area.tia.PrivateArea.GetObjects() {
			if object.ID() == structuralPillarObjectID && object.Location().Equals(location) {
				if manager := b.api.GetObjectManager(); manager != nil {
					manager.Deregister(object, true)
				}
			}
		}
		broken := game.NewGameObject(brokenPillarObjectID, location, 10,
			bimPillarTiles[index].face, area.tia.PrivateArea)
		if manager := b.api.GetObjectManager(); manager != nil {
			manager.Register(broken, true)
		}
		player.Skills().AddExperiences(game.SkillMining, 10)
		if guardian := b.guardians[player]; guardian != nil {
			damage := min(10, guardian.CurrentHitpoints())
			guardian.SetHitpoints(guardian.CurrentHitpoints() - damage)
			game.AddTickHit(&guardian.Mobile, game.NewHitDamage(damage, game.HitMaskRed))
			if guardian.CurrentHitpoints() <= 0 {
				b.api.RemoveNpc(guardian)
				b.defeatGuardian(player)
			}
		}
	})
}

// ---- items ----

func (b *belowIceMountain) knowsSandwich(player *game.Player) bool {
	return b.quest.IsComplete(player) || b.memberState(player, bimMarleyAttr) >= 10
}

func (b *belowIceMountain) makeSandwich(player *game.Player, amount int) {
	inv := player.Inventory()
	if !b.knowsSandwich(player) || !bimHeld(player, bimKnifeItemID, 1) ||
		!bimHeld(player, bimBreadItemID, 1) || !bimHeld(player, bimCookedMeatItemID, 1) {
		return
	}
	inv.DeleteNumber(bimBreadItemID, 1)
	inv.DeleteNumber(bimCookedMeatItemID, 1)
	inv.Adds(bimSteakSandwichItemID, 1)
	bimSetFlag(player, bimSandwichMadeAttr, true)
	player.PerformAnimation(8938, 0)
	player.SendMessage("You combine the cooked meat and bread to make a Steak sandwich!")
	if amount > 1 {
		b.later(3, func() {
			if player.IsRegistered() {
				b.makeSandwich(player, amount-1)
			}
		})
	}
}

func (b *belowIceMountain) handleKnifeSandwich(event *plugins.PluginItemOnItemEvent) bool {
	player := event.Player
	if !b.knowsSandwich(player) {
		return false
	}
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if !pair[bimKnifeItemID] || (!pair[bimBreadItemID] && !pair[bimCookedMeatItemID]) {
		return false
	}
	if !bimHeld(player, bimKnifeItemID, 1) {
		return false
	}
	event.Handled = true
	if pair[bimCookedMeatItemID] {
		b.makeSandwich(player, 1)
		return true
	}
	if !bimHeld(player, bimBreadItemID, 1) {
		return true
	}
	// Bread used on the knife preserves its ordinary
	// breadcrumbs action.
	if event.UsedItemID == bimBreadItemID {
		player.Inventory().DeleteNumber(bimBreadItemID, 1)
		player.Inventory().Adds(bimBreadcrumbsItemID, 1)
		return true
	}
	maxAmount := player.Inventory().GetAmount(bimBreadItemID)
	lastAmount := 1
	menu := game.NewCreationMenu("How many do you wish to make?",
		[]int{bimBreadcrumbsItemID, bimSteakSandwichItemID},
		func(itemID, amount int) {
			if itemID == bimSteakSandwichItemID {
				b.makeSandwich(player, max(1, min(amount, 28)))
				return
			}
			if itemID != bimBreadcrumbsItemID || !bimHeld(player, bimKnifeItemID, 1) {
				return
			}
			count := max(0, min(amount, player.Inventory().GetAmount(bimBreadItemID)))
			player.Inventory().DeleteNumber(bimBreadItemID, count)
			player.Inventory().Adds(bimBreadcrumbsItemID, count)
		},
		game.CreationMenuOptions{
			Labels:     []string{"Breadcrumbs", "Steak sandwich"},
			Mode:       0,
			MaxAmount:  &maxAmount,
			LastAmount: &lastAmount,
		})
	if player.Session != nil {
		if sender, ok := player.Session.(game.CreationMenuSender); ok {
			lastItem, hasLastItem := player.CreationMenuLastItem()
			sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
		}
	}
	return true
}

func (b *belowIceMountain) handleItemOnCrew(event *plugins.PluginItemOnNpcEvent) {
	player := event.Player
	if b.quest.GetStage(player) != bimStageStarted {
		return
	}
	isAlcohol := false
	for _, id := range bimAlcoholItemIDs {
		if event.ItemID == id {
			isAlcohol = true
		}
	}
	if (event.NpcID == burntofNPCID || event.NpcID == burntof2NPCID) && isAlcohol &&
		b.memberState(player, bimBurntofAttr) < 10 && bimHeld(player, event.ItemID, 1) {
		event.Handled = true
		b.offeredDrink[player] = event.ItemID
		b.handleAction(&game.NpcDialogueActionEvent{
			Player: player, NPCID: burntofNPCID, StepID: bimActionBurntofDrink,
		})
	} else if event.NpcID == marleyNPCID && event.ItemID == bimSteakSandwichItemID &&
		b.memberState(player, bimMarleyAttr) >= bimMemberInProgress &&
		b.memberState(player, bimMarleyAttr) < bimMemberRecruited &&
		bimHeld(player, event.ItemID, 1) {
		event.Handled = true
		b.rt.startTranscript(player, marleyNPCID, bimPage, "marley-the-thief-returning-to-marley", event.Target)
	}
}

func (b *belowIceMountain) handleItemOnRamarno(event *plugins.PluginItemOnNpcEvent) {
	if !bimRamarnoIDs[event.NpcID] {
		return
	}
	player := event.Player
	if b.quest.GetStage(player) < bimStageComplete || bimAttr(player, bimMetRamarnoAttr) != 0 {
		return
	}
	event.Handled = true
	player.SendMessage("Ramarno still looks shocked. Perhaps you should talk to him first.")
}

// ---- journal and reward ----

func (b *belowIceMountain) memberLine(player *game.Player, attribute, label string) string {
	if b.memberState(player, attribute) >= bimMemberRecruited {
		return "<str>I recruited " + label + ".</str>"
	}
	return "I still need to convince <col=800000>" + label + "</col>."
}

func (b *belowIceMountain) journal(player *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= bimStageComplete {
		return []string{
			"<str>Willow asked me to help her break into ancient ruins beneath</str>",
			"<str>Ice Mountain, and I recruited her old crew to do it.</str>",
			"<str>Inside we woke an Ancient Guardian, which I defeated.</str>",
			"<str>I met Ramarno, the last of the Imcando dwarves of Camdozaal.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == 0 {
		return []string{
			"I can start this quest by talking to <col=800000>Willow</col>",
			"on the path south of <col=800000>Ice Mountain</col>.",
		}
	}
	lines := []string{
		"<str>Willow asked me to help her break into ancient ruins beneath</str>",
		"<str>Ice Mountain, and to recruit her old excavation team.</str>",
		"",
	}
	if stage == bimStageStarted {
		lines = append(lines,
			b.memberLine(player, bimBurntofAttr, "Burntof"),
			b.memberLine(player, bimCheckalAttr, "Checkal"),
			b.memberLine(player, bimMarleyAttr, "Marley"))
		return lines
	}
	lines = append(lines, "<str>All three of the crew have agreed to help Willow.</str>")
	if stage == bimStageRecruited {
		return append(lines, "",
			"I should meet Willow at the ruins entrance on the west",
			"side of <col=800000>Ice Mountain</col>.")
	}
	lines = append(lines, "<str>Burntof blew the rocks open and we entered the ruins.</str>")
	if stage == bimStageGuardian {
		return append(lines, "",
			"An <col=800000>Ancient Guardian</col> woke up and the crew ran off.",
			"I should defeat it, or mine the four structural pillars.")
	}
	lines = append(lines, "<str>I defeated the Ancient Guardian.</str>", "",
		"I should search <col=800000>Willow's bag</col> for anything useful.")
	return lines
}

func (b *belowIceMountain) handleLogin(event *plugins.PlayerLoginEvent) {
	player := event.Player
	b.syncVariables(player)
	if bimAttr(player, bimStorySceneAttr) != 0 && b.quest.GetStage(player) < bimStageGuardian {
		tile := bimEntranceArrival
		if bimAttr(player, bimStorySceneAttr) == 1 {
			tile = game.Location{X: 2956, Y: 3368, Z: 0}
		}
		bimMoveTo(player, tile)
		player.SetAttribute(bimStorySceneAttr, 0)
	}
	if bimAttr(player, bimTrainingAttr) != 0 {
		player.SetAttribute(bimTrainingAttr, 0)
		bimFreeze(player, false)
		bimMoveTo(player, game.Location{X: 3075, Y: 3440, Z: 0})
	}
	stage := b.quest.GetStage(player)
	if stage == bimStageGuardian || stage == bimStageGuardianDead {
		b.enterArena(player)
		if stage == bimStageGuardian {
			if guardian := b.spawnGuardian(player); guardian != nil && guardian.GetCombat() != nil {
				guardian.GetCombat().Attack(&player.Mobile)
			}
		}
	}
	b.rt.refreshQuestList(player, false)
}

// registerBelowIceMountain wires the quest (the
// registerBelowIceMountainQuest body, in its order).
func registerBelowIceMountain(rt *runtime, api *plugins.Api) *belowIceMountain {
	b := &belowIceMountain{
		rt: rt, api: api,
		guardians:    make(map[*game.Player]*game.NPC),
		rpsPicks:     make(map[*game.Player]string),
		arenas:       make(map[*game.Player]*bimScene),
		training:     make(map[*game.Player]*bimScene),
		mining:       make(map[*game.Player]int),
		storyScenes:  make(map[*game.Player]*bimScene),
		offeredDrink: make(map[*game.Player]int),
		drinkBox:     make(map[*game.Player]int),
	}
	rt.belowIceMountain = b
	jingle := 152
	rewardItem := coinsItemID
	scrollItem := bimSteakSandwichItemID
	b.quest = rt.registerQuest(api, QuestDef{
		Key:  "below_ice_mountain",
		Name: "Below Ice Mountain",
		// varpId 2951 with the main varbit 12063 carrying
		// the wire progress (varbitValue mainProgress).
		VarpID:          bimVarp,
		HasVarp:         true,
		VarbitID:        bimMainVarbit,
		HasVarbit:       true,
		VarbitValue:     func(stage int, p *game.Player) int { return b.mainProgress(stage, p) },
		StartedValue:    intPtr(bimStageStarted),
		CompletionValue: intPtr(bimStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: 1200, Label: "Mining"},
		},
		RewardItemID:       &rewardItem,
		RewardItemLabel:    "2,000 Coins",
		ScrollItemID:       &scrollItem,
		CompletionJingleID: &jingle,
		OtherRewards:       []string{"Access to the Ruins of", "Camdozaal"},
		BuildJournal:       b.journal,
		OnReward: func(player *game.Player, quest *Quest, opts CompleteOptions) {
			// registerQuest supplies the final coin; the
			// bag holds the other 1,999.
			giveReward(player, coinsItemID, 1999)
			if opts.experience() {
				player.Skills().AddExperiences(game.SkillMining, 1200)
			}
		},
	})
	for _, attribute := range []string{
		bimCheckalAttr, bimMarleyAttr, bimBurntofAttr, bimBurntofAskedAttr,
		bimAtlasSessionsAttr, bimAtlasDeclinedAttr, bimFlexUnlockedAttr,
		bimCookTalkedAttr, bimSandwichMadeAttr, bimMetRamarnoAttr,
		bimPillarsMinedAttr, bimMainProgressAttr, bimCheckalPromptAttr,
		bimRewardPendingAttr, bimTrainingAttr, bimStorySceneAttr,
	} {
		api.PersistAttribute(attribute, 0)
	}
	api.OnNpcInteraction("Willow", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.handleWillowTalk,
	})
	api.OnNpcInteraction("Atlas", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.handleAtlasTalk,
	})
	api.OnCustomEvent("player:emote", b.handleFlex)
	api.OnCustomEvent("quest:stage-changed", b.handleStageChanged)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if player := bootstrapPlayer(payload); player != nil {
			b.syncVariables(player)
		}
	})
	api.OnCustomEvent("interface:closed", b.handleRewardClosed)
	api.OnPlayerLogin(b.handleLogin)
	api.OnPlayerLogout(b.handlePlayerLogout)
	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.handleRamarnoTalk,
	})
	api.OnCustomEvent("npc-dialogue:choice", b.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", b.handleLine)
	api.OnCustomEvent("npc-dialogue:action", b.handleAction)
	api.OnNpcDeath(b.handleNpcDeath)
	api.OnObjectInteraction(b.handleObjectInteraction)
	api.OnObjectInteractionNamed("Willow's bag", map[string]plugins.ObjectInteractionHandler{
		"Investigate": b.handleWillowsBag,
	})
	api.OnItemOnItemNamed("Knife", "Bread", b.handleKnifeSandwich, nil)
	api.OnItemOnItemNamed("Knife", "Cooked meat", b.handleKnifeSandwich, nil)
	api.OnItemOnNpc(b.handleItemOnCrew, nil)
	api.OnItemOnNpc(b.handleItemOnRamarno, nil)
	return b
}
