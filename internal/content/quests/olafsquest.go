package quests

import (
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Olaf's Quest (OlafsQuest.Quest.js, 1,237 lines,
// members). Olaf Hradson, shipwrecked north-east of
// Rellekka, asks for windswept logs to carve presents for
// Ingrid and Volf; delivering them earns his plans, damp
// planks for his fire, and Sven's last map. Digging
// beside the windswept tree drops into the Brine Rat
// Cavern: picture-wall puzzle, walkway barrel repairs,
// rusty-gate keyhole, and the undead captain Ulfric
// guarding Sven's chest. Words come from the "Olaf's
// Quest" transcript page.
//
// Stages (varbit 3534 "olaf_quest_var", varp 994 bits
// 0-10): 10 asked for logs, 20 logs given / delivering
// carvings, 30 both presents delivered, 40 damp planks
// given, 50 fire lit, 60 map given, 70 in the cavern, 80
// complete. Sibling varbits 3535/3536 (deliveries), 3537
// (fire multi-loc: 1 embers, 0 fire), 3539 (Ulfric
// killed), 3540 (treasure), 3541-3544 (skull disks),
// 3545 (gate), 3547/3548 (walkway repairs) are written
// directly and replayed on login/bootstrap.
//
// Requirement: The Fremennik Trials (40 Woodcutting, 50
// Firemaking and the rest are enforced at their steps,
// as upstream). Rewards: 1 Quest point, 12,000 Defence
// XP, 20,000 coins, 4 cut rubies and a parchment.
//
// Gaps (upstream's own, kept): the wall and gate are not
// object-swapped (searching/opening after solving moves
// the player through); the slippery bridge fall chance
// is not rolled and the walkway hotspots are ensured at
// the wiki tiles at runtime; lighting the fire combines
// the planks and tinderbox steps into one item-on-object
// action; Olaf's food option hands the map over without
// consuming food, with a plugin-side replay guard for
// the confession tail; Ulfric is a per-player owner-only
// spawn and the rise NPC only provides the chathead.

const (
	oqPage      = "Olaf's Quest"
	oqStartHook = "quest:olaf-s-quest:start"

	oqOlafNPC       = 4488
	oqVolfNPC       = 4489
	oqIngridNPC     = 4490
	oqUlfricNPC     = 4500
	oqUlfricRiseNPC = 4505

	oqTreeObject      = 18137
	oqFireObject      = 14169
	oqFireBaseObject  = 14170
	oqEmbersObject    = 14171
	oqMultiFireObject = 14172
	oqChestClosed     = 14197
	oqChestOpen       = 14196
	oqPictureWall     = 23156
	oqWalkway1Object  = 23213
	oqWalkway2Object  = 23214
	oqRustyGateObject = 23216

	oqDampPlanks    = 11031
	oqCrudeCarving  = 11032
	oqCruderCarving = 11033
	oqSvensMap      = 11034
	oqWindsweptLogs = 11035
	oqParchment     = 11036
	oqRottenBarrel  = 11044
	oqRottenBarrel2 = 11045
	oqRepairRope    = 11046
	oqRope          = 954
	oqTinderbox     = 590
	oqSpade         = 952
	oqBread         = 2309
	oqShark         = 385
	oqCoins         = 995
	oqRuby          = 1603

	oqVarp             = 994
	oqVarbitStage      = 3534
	oqVarbitVolf       = 3535
	oqVarbitIngrid     = 3536
	oqVarbitFire       = 3537
	oqVarbitKilled     = 3539
	oqVarbitTreasure   = 3540
	oqVarbitRightDisk  = 3541
	oqVarbitBottomDisk = 3542
	oqVarbitLeftDisk   = 3543
	oqVarbitTopDisk    = 3544
	oqVarbitGateDone   = 3545
	oqVarbitWalkway1   = 3547
	oqVarbitWalkway2   = 3548

	oqGateInterface = 252
	oqWallInterface = 253

	oqStageStarted   = 10
	oqStageLogsGiven = 20
	oqStagePresents  = 30
	oqStagePlanks    = 40
	oqStageFireLit   = 50
	oqStageMapGiven  = 60
	oqStageInCave    = 70
	oqStageComplete  = 80

	oqBitsAttr = "quest.olafs_quest.bits"
	oqWallAttr = "olafs-quest:wall"

	oqBitIngrid     = 1 << 0
	oqBitVolf       = 1 << 1
	oqBitWalkway1   = 1 << 2
	oqBitWalkway2   = 1 << 3
	oqBitWallOpen   = 1 << 4
	oqBitGateOpen   = 1 << 5
	oqBitFight      = 1 << 6
	oqBitUlfricDead = 1 << 7

	oqDigAnimation    = 830
	oqWallLeverAnim   = 6125
	oqWallModelScript = 233
	oqWallModelTilt   = 512
	oqWallSpinStep    = 512
	oqWallModelZoom   = 420
	oqWallActionFlag  = 1 << 1
	oqWallConfirm     = 12
	oqGateTileX       = 2725
	oqGateTileY       = 10168
	oqRepairRopes     = 3
)

var (
	oqSkeletonNPCs = map[int]bool{
		4491: true, 4492: true, 4493: true, 4494: true, 4495: true,
		4496: true, 4497: true, 4498: true, 4499: true,
	}
	oqFireObjects = map[int]bool{
		oqFireObject: true, oqFireBaseObject: true,
		oqEmbersObject: true, oqMultiFireObject: true,
	}
	oqCaveExits      = map[int]bool{23157: true, 23158: true}
	oqWalkwayObjects = map[int]bool{oqWalkway1Object: true, oqWalkway2Object: true}
	// Gate keys: cross, square, triangle, hexagon, star.
	oqGateKeys = []int{11039, 11040, 11041, 11042, 11043}
	// Keyhole components 9-13 with the key each accepts.
	oqGateKeyholes = []struct{ component, itemID int }{
		{9, 11040}, {10, 11039}, {11, 11041}, {12, 11042}, {13, 11043},
	}
	oqGateKeyComponents = []int{8, 14}

	oqTreeTile      = game.Location{X: 2748, Y: 3734, Z: 0}
	oqCaveEntryTile = game.Location{X: 2694, Y: 10124, Z: 0}
	oqCaveExitTile  = game.Location{X: 2726, Y: 3731, Z: 0}
	oqUlfricTile    = game.Location{X: 2745, Y: 10161, Z: 0}
	oqWalkwaySpots  = []struct{ id, x, y int }{
		{oqWalkway1Object, 2722, 10168},
		{oqWalkway2Object, 2724, 10168},
	}
)

// The four skull disks; value 4 is solved and each lever
// rotates its pair +1, wrapping 4 -> 1. The initial state
// (right=3, top=2, left=1, bottom=2) is the one the wiki
// order right/up/left/down solves.
type oqDisk struct {
	key       string
	component int
	modelID   int
}

var oqWallDisks = []oqDisk{
	{"right", 4, 24136}, {"top", 5, 24138},
	{"left", 6, 24135}, {"bottom", 7, 24134},
}

var oqWallLevers = map[int][2]string{
	8:  {"left", "right"},
	9:  {"top", "left"},
	10: {"left", "bottom"},
	11: {"top", "bottom"},
}

const oqWallInitialPacked = 3 | (2 << 3) | (1 << 6) | (2 << 9)

const (
	oqVTrialsIncomplete = "talking-to-olaf-if-the-fremennik-trials-has-not-been-completed"
	oqVStart            = "talking-to-olaf-if-the-fremennik-trials-has-been-completed"
	oqVNoLogs           = "talking-to-olaf-talking-to-olaf-again-without-the-windswept-logs"
	oqVLogs             = "talking-to-olaf-talking-to-olaf-with-the-windswept-logs"
	oqVDelivering       = "delivering-the-presents-talking-to-olaf-again"
	oqVIngridDeliver    = "delivering-the-presents-ingrid-s-present"
	oqVIngridAgain      = "delivering-the-presents-ingrid-s-present-talking-to-ingrid-again"
	oqVVolfDeliver      = "delivering-the-presents-volf-s-present"
	oqVVolfAgain        = "delivering-the-presents-volf-s-present-talking-to-volf-again"
	oqVPlans            = "talking-to-olaf-after-the-presents-have-been-delivered"
	oqVCold             = "talking-to-olaf-after-the-presents-have-been-delivered-talking-to-olaf-again-if-the-fire-has-not-lighten-up"
	oqVFireLit          = "talking-to-olaf-after-the-presents-have-been-delivered-lighting-up-the-fire"
	oqVAfterwards       = "talking-to-olaf-after-the-presents-have-been-delivered-talking-to-olaf-afterwards"
	oqVAfterMap         = "talking-to-olaf-after-the-presents-have-been-delivered-talking-to-olaf-again-after-getting-sven-s-last-map"
	oqVReclaimMap       = "talking-to-olaf-after-the-presents-have-been-delivered-talking-to-olaf-again-after-getting-sven-s-last-map-reclaiming-back-the-map-if-lost"
	oqVDig              = "entering-the-brine-rat-cavern-when-digging-beside-the-windswept-tree"
	oqVWallAttempt      = "entering-the-brine-rat-cavern-attempting-to-open-the-picture-wall"
	oqVWallOpen         = "entering-the-brine-rat-cavern-opening-the-picture-wall"
	oqVChestOpen        = "entering-the-brine-rat-cavern-opening-the-chest-inside-the-shipwreck"
	oqVChestAfter       = "entering-the-brine-rat-cavern-opening-the-chest-inside-the-shipwreck-after-ulfric-has-been-defeated"

	oqCondIngridNot = "F3uj3T"
	oqCondIngridYes = "2OfZ4k"
	oqCondVolfNot   = "5JJakl"
	oqCondVolfYes   = "EObsHe"

	oqActCarve    = "b5Mnae"
	oqActBread    = "cWJG2g"
	oqActShark    = "sQYWRb"
	oqActPlanks   = "X7TD0c"
	oqActMap      = "C8kt_f"
	oqActReclaim  = "ScOeTx"
	oqActComplete = "QKeIBs"

	oqFoodOption     = "Alright, here, have some food. Now give me the map."
	oqRefuseOption   = "Not a chance."
	oqRefuseFollowUp = "Okay, okay, I was only asking."
	oqMapConfession  = "Well, regardless, you've more than earned this map. It was the last one my grandfather, Sven the Helmsman, ever made."
)

type oqSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendInterfaceAnimation(uid, animationID int)
}

func oqSenderOf(p *game.Player) oqSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(oqSender)
	return sender
}

type olafsQuest struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	ulfricByPlayer  map[*game.Player]*game.NPC
	wallMessageSeen map[*game.Player]bool
	gateKeyByPlayer map[*game.Player]int
	foodTailPending map[*game.Player]bool
	foodTailArmed   map[*game.Player]bool
	hotspotsEnsured bool
}

func (o *olafsQuest) bits(p *game.Player) int { return p81Attr(p, oqBitsAttr) }

func (o *olafsQuest) hasBit(p *game.Player, bit int) bool {
	return o.bits(p)&bit != 0
}

func (o *olafsQuest) setBit(p *game.Player, bit int) {
	p.SetAttribute(oqBitsAttr, o.bits(p)|bit)
}

func oqSendVarbit(p *game.Player, varbitID, value int) {
	if sender := oqSenderOf(p); sender != nil {
		sender.SendVarbit(varbitID, value)
	}
}

func (o *olafsQuest) trialsComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "fremennik_trials"}
	o.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func oqResolvedObjectID(event *plugins.ObjectInteractionEvent) int {
	if event.Definition != nil {
		return event.Definition.ID()
	}
	return event.ObjectID
}

func oqStepThrough(p *game.Player, location game.Location) {
	current := p.Location()
	dx := current.X - location.X
	dy := current.Y - location.Y
	var destination game.Location
	if absInt(dx) >= absInt(dy) {
		step := 1
		if dx < 0 {
			step = -1
		}
		destination = game.Location{X: location.X - step, Y: location.Y, Z: current.Z}
	} else {
		step := 1
		if dy < 0 {
			step = -1
		}
		destination = game.Location{X: location.X, Y: location.Y - step, Z: current.Z}
	}
	p81Move(p, destination)
}

func (o *olafsQuest) play(p *game.Player, npcID int, variant string) {
	o.rt.startTranscript(p, npcID, oqPage, variant, nil)
}

// ---- journal and reward ----

func (o *olafsQuest) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= oqStageComplete {
		return []string{
			"<str>Olaf Hradson asked me to help him win back his family's</str>",
			"<str>respect after his shipwreck near Rellekka.</str>",
			"<str>I delivered his carvings, lit his fire and took up the map</str>",
			"<str>of his grandfather, Sven the Helmsman.</str>",
			"<str>In the Brine Rat Cavern I solved the picture wall, crossed</str>",
			"<str>the walkway and defeated the undead captain Ulfric, claiming</str>",
			"<str>Sven's treasure.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Olaf Hradson</col>",
			"north-east of <col=800000>Rellekka</col>.",
			"",
			"I must have completed <col=800000>The Fremennik Trials</col>.",
		}
	}
	lines := []string{
		"<str>Olaf Hradson asked me to help him win back his family's</str>",
		"<str>respect after his shipwreck near Rellekka.</str>",
		"",
	}
	switch {
	case stage < oqStagePresents:
		lines = append(lines,
			"I need to chop <col=800000>windswept logs</col> from the tree east of Olaf",
			"and take the carvings to his wife and son in Rellekka.")
	case stage < oqStagePlanks:
		lines = append(lines, "I delivered the carvings and should return to <col=800000>Olaf</col>.")
	case stage < oqStageFireLit:
		lines = append(lines,
			"Olaf gave me <col=800000>damp planks</col>; I should use them on his",
			"<col=800000>embers</col> and light the fire with a tinderbox.")
	case stage < oqStageMapGiven:
		lines = append(lines, "The fire is lit; I should talk to <col=800000>Olaf</col> and claim his map.")
	case stage < oqStageInCave:
		lines = append(lines,
			"I have <col=800000>Sven's last map</col>; I should dig beside the",
			"<col=800000>windswept tree</col> to enter the cavern.")
	default:
		lines = append(lines,
			"In the <col=800000>Brine Rat Cavern</col> I must solve the picture wall,",
			"repair the walkway, open the gate and claim Sven's treasure.")
	}
	return lines
}

func (o *olafsQuest) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillDefence, 12000)
	// Three rubies here; the fourth is the scroll item.
	for i := 0; i < 3; i++ {
		giveReward(p, oqRuby, 1)
	}
	giveReward(p, oqCoins, 20000)
	giveReward(p, oqParchment, 1)
}

// ---- variant selection ----

func (o *olafsQuest) selectOlafVariant(p *game.Player) string {
	stage := o.quest.GetStage(p)
	switch {
	case stage <= 0:
		if o.trialsComplete(p) {
			return oqVStart
		}
		return oqVTrialsIncomplete
	case stage < oqStageLogsGiven:
		if p81Has(p, oqWindsweptLogs, 1) {
			return oqVLogs
		}
		return oqVNoLogs
	case stage < oqStagePresents:
		return oqVDelivering
	case stage < oqStagePlanks:
		return oqVPlans
	case stage < oqStageFireLit:
		return oqVCold
	case stage < oqStageMapGiven:
		return oqVAfterwards
	case !p83Owned(p, oqSvensMap) && stage < oqStageInCave:
		return oqVReclaimMap
	default:
		return oqVAfterMap
	}
}

// Destroyed carvings/planks are replaced by Olaf when
// the next conversation begins (no transcript branch).
func (o *olafsQuest) restoreLostQuestItems(p *game.Player) {
	switch o.quest.GetStage(p) {
	case oqStageLogsGiven:
		if !o.hasBit(p, oqBitIngrid) && !p83Owned(p, oqCrudeCarving) {
			p81Give(p, oqCrudeCarving, 1)
		}
		if !o.hasBit(p, oqBitVolf) && !p83Owned(p, oqCruderCarving) {
			p81Give(p, oqCruderCarving, 1)
		}
	case oqStagePlanks:
		if !p83Owned(p, oqDampPlanks) {
			p81Give(p, oqDampPlanks, 1)
		}
	}
}

func (o *olafsQuest) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	// A quest reset leaves the sibling bits behind.
	if o.quest.GetStage(p) <= 0 {
		if o.bits(p) != 0 {
			p.SetAttribute(oqBitsAttr, 0)
		}
		p.SetAttribute(oqWallAttr, oqWallInitialPacked)
	}
	stage := o.quest.GetStage(p)
	switch ctx.NpcID {
	case oqOlafNPC:
		o.restoreLostQuestItems(p)
		return plugins.DialogueVariant(o.selectOlafVariant(p))
	case oqIngridNPC:
		if stage < oqStageLogsGiven {
			if o.trialsComplete(p) {
				return plugins.DialogueVariant("after-the-fremennik-trials-but-before-olaf-s-quest")
			}
			return plugins.DialogueVariant("before-and-during-the-fremennik-trials")
		}
		if o.quest.IsComplete(p) {
			return plugins.DialogueVariant("after-olaf-s-quest")
		}
		if stage == oqStageLogsGiven && !o.hasBit(p, oqBitIngrid) &&
			p81Has(p, oqCrudeCarving, 1) {
			return plugins.DialogueVariant(oqVIngridDeliver)
		}
		return plugins.DialogueVariant(oqVIngridAgain)
	case oqVolfNPC:
		if stage < oqStageLogsGiven {
			if o.trialsComplete(p) {
				return plugins.DialogueVariant("after-the-fremennik-trials-but-before-olaf-s-quest")
			}
			return plugins.DialogueVariant("before-the-fremennik-trials")
		}
		if o.quest.IsComplete(p) {
			return plugins.DialogueVariant("after-olaf-s-quest")
		}
		if stage == oqStageLogsGiven && !o.hasBit(p, oqBitVolf) &&
			p81Has(p, oqCruderCarving, 1) {
			return plugins.DialogueVariant(oqVVolfDeliver)
		}
		return plugins.DialogueVariant(oqVVolfAgain)
	}
	return nil
}

func (o *olafsQuest) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != oqOlafNPC {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case oqCondIngridNot:
		return p81Answer(!o.hasBit(p, oqBitIngrid))
	case oqCondIngridYes:
		return p81Answer(o.hasBit(p, oqBitIngrid))
	case oqCondVolfNot:
		return p81Answer(!o.hasBit(p, oqBitVolf))
	case oqCondVolfYes:
		return p81Answer(o.hasBit(p, oqBitVolf))
	}
	return nil
}

func (o *olafsQuest) handleStartHook(event *game.NpcDialogueHookEvent) {
	if event == nil || event.Player == nil || event.NPCID != oqOlafNPC ||
		event.Hook != oqStartHook {
		return
	}
	if o.quest.GetStage(event.Player) < oqStageStarted {
		o.quest.SetStage(event.Player, oqStageStarted)
	}
}

// afterDialogue runs action once the chatbox is free.
func (o *olafsQuest) afterDialogue(p *game.Player, action func(), attempts int) {
	o.rt.p81Later(&struct{}{}, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil &&
			manager.IsActive() && attempts > 0 {
			o.afterDialogue(p, action, attempts-1)
			return
		}
		action()
	})
}

func oqSelectVolfConditions(steps []definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	for _, step := range steps {
		if step.Type == "condition" &&
			(step.ID == oqCondVolfNot || step.ID == oqCondVolfYes) {
			out = append(out, step)
		}
	}
	return out
}

// The runtime collapses sibling conditions to the first
// true one, dropping Volf's half; replay it as a
// follow-up after Ingrid's half has played.
func (o *olafsQuest) handleCondition(event *game.NpcDialogueConditionEvent) {
	if event == nil || event.Player == nil || event.NPCID != oqOlafNPC {
		return
	}
	if event.StepID != oqCondIngridNot && event.StepID != oqCondIngridYes {
		return
	}
	p := event.Player
	o.afterDialogue(p, func() {
		if o.quest.GetStage(p) != oqStageLogsGiven {
			return
		}
		o.rt.startTranscriptSelect(p, oqOlafNPC, oqPage, oqVDelivering, nil,
			oqSelectVolfConditions)
	}, 40)
}

// oqSelectMapTail is the tail the food option's jump
// should reach: the shared confession line onward.
func oqSelectMapTail(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			if option.Text != oqRefuseOption {
				continue
			}
			for i, candidate := range option.Steps {
				if candidate.Type == "line" &&
					(candidate.Text == oqMapConfession || candidate.NPCText == oqMapConfession) {
					return option.Steps[i+1:]
				}
			}
			var out []definition.DialogueStep
			for _, candidate := range option.Steps {
				if candidate.PlayerText != oqRefuseOption {
					out = append(out, candidate)
				}
			}
			return out
		}
	}
	return nil
}

// Safety net for the food option: if the chat closes
// still at stage 50, replay the correct continuation.
func (o *olafsQuest) handleChoice(event *game.NpcDialogueChoiceEvent) {
	if event == nil || event.Player == nil || event.NPCID != oqOlafNPC ||
		event.Option != oqFoodOption {
		return
	}
	p := event.Player
	if o.quest.GetStage(p) != oqStageFireLit {
		return
	}
	o.foodTailPending[p] = true
	o.afterDialogue(p, func() {
		if o.quest.GetStage(p) != oqStageFireLit {
			return
		}
		delete(o.foodTailPending, p)
		delete(o.foodTailArmed, p)
		o.rt.startTranscriptSelect(p, oqOlafNPC, oqPage, oqVAfterwards, nil,
			oqSelectMapTail)
	}, 40)
}

// Drop the refuse echo and repeated confession line the
// food branch's jump resolves into.
func (o *olafsQuest) handleDialogueLine(event *game.NpcDialogueLineEvent) {
	if event == nil || event.Player == nil || event.NPCID != oqOlafNPC ||
		!o.foodTailPending[event.Player] {
		return
	}
	p := event.Player
	if event.Text == oqMapConfession {
		if o.foodTailArmed[p] {
			event.Skip = true
			delete(o.foodTailPending, p)
			delete(o.foodTailArmed, p)
		} else {
			o.foodTailArmed[p] = true
		}
		return
	}
	if !o.foodTailArmed[p] {
		return
	}
	if event.Text == oqRefuseOption || event.Text == oqRefuseFollowUp {
		event.Skip = true
		return
	}
	delete(o.foodTailPending, p)
	delete(o.foodTailArmed, p)
}

func (o *olafsQuest) markPresentDelivered(p *game.Player) {
	if o.hasBit(p, oqBitIngrid) && o.hasBit(p, oqBitVolf) &&
		o.quest.GetStage(p) < oqStagePresents {
		o.quest.SetStage(p, oqStagePresents)
	}
}

func (o *olafsQuest) handleAction(event *game.NpcDialogueActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	switch event.NPCID {
	case oqOlafNPC, oqIngridNPC, oqVolfNPC, oqUlfricRiseNPC:
	default:
		return
	}
	p := event.Player
	switch event.StepID {
	case oqActCarve:
		if o.quest.GetStage(p) >= oqStageLogsGiven || !p81Has(p, oqWindsweptLogs, 1) {
			return
		}
		p81Delete(p, oqWindsweptLogs, 1)
		p81Give(p, oqCrudeCarving, 1)
		p81Give(p, oqCruderCarving, 1)
		o.quest.SetStage(p, oqStageLogsGiven)
	case oqActBread:
		event.Handled = true
		if o.hasBit(p, oqBitIngrid) || !p81Has(p, oqCrudeCarving, 1) {
			return
		}
		p81Delete(p, oqCrudeCarving, 1)
		p81Give(p, oqBread, 1)
		o.setBit(p, oqBitIngrid)
		oqSendVarbit(p, oqVarbitIngrid, 1)
		o.markPresentDelivered(p)
	case oqActShark:
		event.Handled = true
		if o.hasBit(p, oqBitVolf) || !p81Has(p, oqCruderCarving, 1) {
			return
		}
		p81Delete(p, oqCruderCarving, 1)
		p81Give(p, oqShark, 1)
		o.setBit(p, oqBitVolf)
		oqSendVarbit(p, oqVarbitVolf, 1)
		o.markPresentDelivered(p)
	case oqActPlanks:
		event.Handled = true
		stage := o.quest.GetStage(p)
		if stage >= oqStagePlanks || stage < oqStagePresents {
			return
		}
		p81Give(p, oqDampPlanks, 1)
		oqSendVarbit(p, oqVarbitFire, 1) // burns down to embers
		o.quest.SetStage(p, oqStagePlanks)
	case oqActMap:
		delete(o.foodTailPending, p)
		delete(o.foodTailArmed, p)
		if o.quest.GetStage(p) >= oqStageMapGiven {
			return
		}
		if !p81Has(p, oqSvensMap, 1) {
			p81Give(p, oqSvensMap, 1)
		}
		o.quest.SetStage(p, oqStageMapGiven)
	case oqActReclaim:
		event.Handled = true
		if !p83Owned(p, oqSvensMap) {
			p81Give(p, oqSvensMap, 1)
		}
	case oqActComplete:
		event.Handled = true
		event.End = true
		if o.quest.GetStage(p) >= oqStageInCave && !o.quest.IsComplete(p) {
			oqSendVarbit(p, oqVarbitTreasure, 1)
			o.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- picture wall ----

func (o *olafsQuest) wallState(p *game.Player) map[string]int {
	packed := p81Attr(p, oqWallAttr)
	if packed <= 0 {
		return map[string]int{"right": 3, "bottom": 2, "left": 1, "top": 2}
	}
	return map[string]int{
		"right": packed & 7, "bottom": (packed >> 3) & 7,
		"left": (packed >> 6) & 7, "top": (packed >> 9) & 7,
	}
}

func (o *olafsQuest) saveWallState(p *game.Player, state map[string]int) {
	packed := state["right"]&7 | (state["bottom"]&7)<<3 |
		(state["left"]&7)<<6 | (state["top"]&7)<<9
	p.SetAttribute(oqWallAttr, packed)
	oqSendVarbit(p, oqVarbitRightDisk, state["right"])
	oqSendVarbit(p, oqVarbitBottomDisk, state["bottom"])
	oqSendVarbit(p, oqVarbitLeftDisk, state["left"])
	oqSendVarbit(p, oqVarbitTopDisk, state["top"])
}

func (o *olafsQuest) sendWallDisk(p *game.Player, disk oqDisk, value int) {
	sender := oqSenderOf(p)
	if sender == nil {
		return
	}
	angleY := ((4 - value) & 3) * oqWallSpinStep
	sender.SendClientScript(oqWallModelScript,
		game.ClientScriptInt((oqWallInterface<<16)|disk.component),
		game.ClientScriptInt(disk.modelID),
		game.ClientScriptInt(0), game.ClientScriptInt(0),
		game.ClientScriptInt(oqWallModelTilt),
		game.ClientScriptInt(angleY),
		game.ClientScriptInt(0),
		game.ClientScriptInt(oqWallModelZoom),
		game.ClientScriptInt(-1))
}

func (o *olafsQuest) openWallInterface(p *game.Player) {
	state := o.wallState(p)
	o.saveWallState(p, state)
	sender := oqSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(oqWallInterface)
	for _, disk := range oqWallDisks {
		o.sendWallDisk(p, disk, state[disk.key])
	}
	for _, component := range []int{8, 9, 10, 11, 12} {
		sender.SendInterfaceFlagsRange((oqWallInterface<<16)|component,
			-1, -1, oqWallActionFlag)
	}
}

func (o *olafsQuest) confirmWallPuzzle(p *game.Player) {
	state := o.wallState(p)
	for _, disk := range oqWallDisks {
		if state[disk.key] != 4 {
			return
		}
	}
	o.saveWallState(p, state)
	for _, disk := range oqWallDisks {
		o.sendWallDisk(p, disk, state[disk.key])
	}
	o.setBit(p, oqBitWallOpen)
	p.CloseInterface(oqWallInterface)
	o.play(p, oqUlfricRiseNPC, oqVWallOpen)
}

func (o *olafsQuest) handleWallClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.ButtonID>>16 != oqWallInterface || event.Action != 1 {
		return false
	}
	p := event.Player
	component := event.ButtonID & 0xffff
	if o.quest.GetStage(p) < oqStageInCave || o.hasBit(p, oqBitWallOpen) {
		return true
	}
	if component == oqWallConfirm {
		o.confirmWallPuzzle(p)
		return true
	}
	affected, ok := oqWallLevers[component]
	if !ok {
		return true
	}
	state := o.wallState(p)
	for _, key := range affected {
		state[key] = state[key]%4 + 1
	}
	o.saveWallState(p, state)
	if sender := oqSenderOf(p); sender != nil {
		sender.SendInterfaceAnimation((oqWallInterface<<16)|component, oqWallLeverAnim)
	}
	for _, key := range affected {
		for _, disk := range oqWallDisks {
			if disk.key == key {
				o.sendWallDisk(p, disk, state[key])
			}
		}
	}
	return true
}

func (o *olafsQuest) handlePictureWall(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != oqPictureWall && oqResolvedObjectID(event) != oqPictureWall {
		return false
	}
	p := event.Player
	if o.quest.GetStage(p) < oqStageInCave {
		return false
	}
	if o.hasBit(p, oqBitWallOpen) {
		oqStepThrough(p, event.Location)
		return true
	}
	if !o.wallMessageSeen[p] {
		o.wallMessageSeen[p] = true
		o.play(p, oqUlfricRiseNPC, oqVWallAttempt)
		return true
	}
	o.openWallInterface(p)
	return true
}

// ---- rusty gate ----

func (o *olafsQuest) firstHeldGateKey(p *game.Player) int {
	for _, keyID := range oqGateKeys {
		if p81Has(p, keyID, 1) {
			return keyID
		}
	}
	return 0
}

func (o *olafsQuest) moveAcrossGate(p *game.Player) {
	x := oqGateTileX - 1
	if p.Location().X <= oqGateTileX {
		x = oqGateTileX + 1
	}
	p81Move(p, game.Location{X: x, Y: oqGateTileY, Z: 0})
}

func (o *olafsQuest) openGateInterface(p *game.Player, usedKeyID int) {
	o.gateKeyByPlayer[p] = usedKeyID
	sender := oqSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterface(oqGateInterface)
	for _, component := range oqGateKeyComponents {
		sender.SendItemOnInterfaces((oqGateInterface<<16)|component, usedKeyID, 1)
	}
	for _, keyhole := range oqGateKeyholes {
		uid := (oqGateInterface << 16) | keyhole.component
		sender.SendItemOnInterfaces(uid, keyhole.itemID, 1)
		sender.SendInterfaceFlagsRange(uid, -1, -1, oqWallActionFlag)
	}
}

func (o *olafsQuest) presentGateKeyhole(p *game.Player, usedKeyID int) bool {
	if o.quest.GetStage(p) < oqStageInCave {
		return false
	}
	if o.hasBit(p, oqBitGateOpen) {
		o.moveAcrossGate(p)
		return true
	}
	keyID := usedKeyID
	if keyID == 0 || !p81Has(p, keyID, 1) {
		keyID = o.firstHeldGateKey(p)
	}
	if keyID == 0 {
		p.SendMessage("The gate is locked. One of the skeletons here must carry a key.")
		return true
	}
	o.openGateInterface(p, keyID)
	return true
}

func (o *olafsQuest) handleGateClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil ||
		event.ButtonID>>16 != oqGateInterface || event.Action != 1 {
		return false
	}
	p := event.Player
	component := event.ButtonID & 0xffff
	keyItemID := 0
	for _, keyhole := range oqGateKeyholes {
		if keyhole.component == component {
			keyItemID = keyhole.itemID
		}
	}
	if keyItemID == 0 {
		return false
	}
	if o.quest.GetStage(p) < oqStageInCave || o.hasBit(p, oqBitGateOpen) {
		return true
	}
	if expected := o.gateKeyByPlayer[p]; expected != 0 && keyItemID != expected {
		return true
	}
	if !p81Has(p, keyItemID, 1) {
		return true
	}
	p81Delete(p, keyItemID, 1)
	delete(o.gateKeyByPlayer, p)
	o.setBit(p, oqBitGateOpen)
	oqSendVarbit(p, oqVarbitGateDone, 1)
	p.SendMessage("You turn the key in the lock and the gate swings open.")
	p.CloseInterface(oqGateInterface)
	o.moveAcrossGate(p)
	return true
}

func (o *olafsQuest) handleGateOpen(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != oqRustyGateObject && oqResolvedObjectID(event) != oqRustyGateObject {
		return false
	}
	return o.presentGateKeyhole(event.Player, 0)
}

func (o *olafsQuest) claimGateToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	if event.ObjectID != oqRustyGateObject {
		return
	}
	if o.presentGateKeyhole(event.Player, 0) {
		event.Handled = true
	}
}

func (o *olafsQuest) handleCaveExit(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !oqCaveExits[event.ObjectID] && !oqCaveExits[oqResolvedObjectID(event)] {
		return false
	}
	if o.quest.GetStage(event.Player) < oqStageInCave {
		return false
	}
	p81Move(event.Player, oqCaveExitTile)
	return true
}

// ---- chest / Ulfric ----

func (o *olafsQuest) startUlfricFight(p *game.Player) {
	o.setBit(p, oqBitFight)
	npc := p81SpawnOwner(o.api, oqUlfricNPC, oqUlfricTile, p)
	if npc != nil {
		o.ulfricByPlayer[p] = npc
	}
	o.play(p, oqUlfricRiseNPC, oqVChestOpen)
}

func (o *olafsQuest) handleChestOpen(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != oqChestClosed && event.ObjectID != oqChestOpen {
		return false
	}
	p := event.Player
	if o.quest.GetStage(p) < oqStageInCave {
		return false
	}
	if !o.hasBit(p, oqBitUlfricDead) {
		if alive := o.ulfricByPlayer[p]; o.hasBit(p, oqBitFight) &&
			alive != nil && alive.IsRegistered() {
			p.SendMessage("Ulfric guards the chest!")
			return true
		}
		o.startUlfricFight(p)
		return true
	}
	o.play(p, oqUlfricRiseNPC, oqVChestAfter)
	return true
}

// ---- tree, dig, fire, walkway ----

func (o *olafsQuest) handleChop(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != oqTreeObject && oqResolvedObjectID(event) != oqTreeObject {
		return false
	}
	p := event.Player
	stage := o.quest.GetStage(p)
	if stage < oqStageStarted || o.quest.IsComplete(p) {
		return false
	}
	request := &woodcutting.AxeRequest{Player: p}
	o.api.EmitCustomEvent("woodcutting:axe", request)
	if request.Axe == nil {
		p.SendMessage("You need an axe to chop down this tree.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillWoodcutting) < 50 {
		p.SendMessage("You need a Woodcutting level of 50 to chop this tree.")
		return true
	}
	if p81Has(p, oqWindsweptLogs, 1) {
		p.SendMessage("You already have some windswept logs.")
		return true
	}
	p.PerformAnimation(request.Axe.AnimationID, 0)
	p81Give(p, oqWindsweptLogs, 1)
	p.SendMessage("You get some windswept logs.")
	return true
}

func (o *olafsQuest) handleDig(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != oqSpade {
		return false
	}
	p := event.Player
	loc := p.Location()
	if absInt(loc.X-oqTreeTile.X) > 8 || absInt(loc.Y-oqTreeTile.Y) > 8 {
		return false
	}
	if o.quest.GetStage(p) < oqStageMapGiven {
		p.SendMessage("You shovel some snow. Congratulations!")
		return true
	}
	p.PerformAnimation(oqDigAnimation, 0)
	o.ensureWalkwayHotspots()
	o.play(p, oqUlfricRiseNPC, oqVDig)
	p81Move(p, oqCaveEntryTile)
	if o.quest.GetStage(p) < oqStageInCave {
		o.quest.SetStage(p, oqStageInCave)
	}
	return true
}

func (o *olafsQuest) lightOlafFire(p *game.Player) {
	stage := o.quest.GetStage(p)
	if stage < oqStagePlanks || stage >= oqStageFireLit {
		p.SendMessage("You have no reason to do that.")
		return
	}
	if !p81Has(p, oqTinderbox, 1) {
		p.SendMessage("You need a tinderbox to light the fire.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillFiremaking) < 40 {
		p.SendMessage("You need a Firemaking level of 40 to light this fire.")
		return
	}
	p81Delete(p, oqDampPlanks, 1)
	oqSendVarbit(p, oqVarbitFire, 0)
	o.play(p, oqUlfricRiseNPC, oqVFireLit)
	o.quest.SetStage(p, oqStageFireLit)
}

func (o *olafsQuest) ensureWalkwayHotspots() {
	if o.hotspotsEnsured {
		return
	}
	o.hotspotsEnsured = true
	manager := o.api.GetObjectManager()
	if manager == nil {
		return
	}
	for _, spot := range oqWalkwaySpots {
		loc := game.Location{X: spot.x, Y: spot.y, Z: 0}
		if manager.Get(spot.id, loc) == nil {
			manager.Register(game.NewGameObject(spot.id, loc, 10, 0, nil), true)
		}
	}
}

func oqHeldRepairRopes(p *game.Player) int {
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	return inv.GetAmount(oqRepairRope) + inv.GetAmount(oqRope)
}

func oqTakeRepairRopes(p *game.Player, amount int) {
	remaining := amount
	for _, ropeID := range []int{oqRepairRope, oqRope} {
		if remaining <= 0 {
			break
		}
		have := 0
		if inv := p.Inventory(); inv != nil {
			have = inv.GetAmount(ropeID)
		}
		take := min(have, remaining)
		if take > 0 {
			p81Delete(p, ropeID, take)
			remaining -= take
		}
	}
}

func (o *olafsQuest) repairWalkway(p *game.Player, objectID, barrelItemID int) {
	if o.quest.GetStage(p) < oqStageInCave {
		return
	}
	bit, varbitID := oqBitWalkway2, oqVarbitWalkway2
	if objectID == oqWalkway1Object {
		bit, varbitID = oqBitWalkway1, oqVarbitWalkway1
	}
	if o.hasBit(p, bit) {
		p.SendMessage("This section of the walkway is already repaired.")
		return
	}
	if oqHeldRepairRopes(p) < oqRepairRopes {
		p.SendMessage("You need three ropes to secure the barrel in place.")
		return
	}
	p81Delete(p, barrelItemID, 1)
	oqTakeRepairRopes(p, oqRepairRopes)
	o.setBit(p, bit)
	oqSendVarbit(p, varbitID, 1)
	p.SendMessage("You secure the barrel across the broken walkway.")
}

func (o *olafsQuest) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := event.ObjectID
	if definition := o.api.ObjectDefinition(objectID, p); definition != nil {
		objectID = definition.ID()
	}
	for _, keyID := range oqGateKeys {
		if event.ItemID == keyID && objectID == oqRustyGateObject {
			if o.quest.GetStage(p) < oqStageInCave {
				return
			}
			event.Handled = true
			o.presentGateKeyhole(p, event.ItemID)
			return
		}
	}
	if event.ItemID == oqDampPlanks && oqFireObjects[objectID] {
		event.Handled = true
		o.lightOlafFire(p)
		return
	}
	if (event.ItemID == oqRottenBarrel || event.ItemID == oqRottenBarrel2) &&
		oqWalkwayObjects[objectID] {
		event.Handled = true
		o.repairWalkway(p, objectID, event.ItemID)
	}
}

func (o *olafsQuest) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil {
		return
	}
	if event.NpcID == oqUlfricNPC {
		if event.NPC == nil || event.NPC.Owner() == nil {
			return
		}
		owner := event.NPC.Owner()
		delete(o.ulfricByPlayer, owner)
		o.setBit(owner, oqBitUlfricDead)
		oqSendVarbit(owner, oqVarbitKilled, 1)
		return
	}
	if !oqSkeletonNPCs[event.NpcID] || event.Killer == nil {
		return
	}
	killer := event.Killer
	if o.quest.GetStage(killer) < oqStageInCave || o.quest.IsComplete(killer) {
		return
	}
	if o.firstHeldGateKey(killer) != 0 {
		return
	}
	keyID := oqGateKeys[p81RandInt(len(oqGateKeys))]
	p81Drop(killer, keyID, 1, event.Location)
}

// ---- lifecycle ----

func (o *olafsQuest) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if npc := o.ulfricByPlayer[p]; npc != nil {
		o.api.RemoveNpc(npc)
	}
	delete(o.ulfricByPlayer, p)
	delete(o.gateKeyByPlayer, p)
	delete(o.foodTailPending, p)
	delete(o.foodTailArmed, p)
}

func (o *olafsQuest) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if o.quest.GetStage(p) <= 0 {
		if o.bits(p) != 0 {
			p.SetAttribute(oqBitsAttr, 0)
		}
		p.SetAttribute(oqWallAttr, oqWallInitialPacked)
	}
	o.ensureWalkwayHotspots()
	o.rt.refreshQuestList(p, false)
}

func (o *olafsQuest) syncExtraVarbits(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil {
		return
	}
	stage := o.quest.GetStage(p)
	switch {
	case stage >= oqStageFireLit:
		oqSendVarbit(p, oqVarbitFire, 0)
	case stage >= oqStagePlanks:
		oqSendVarbit(p, oqVarbitFire, 1)
	}
	if o.hasBit(p, oqBitIngrid) {
		oqSendVarbit(p, oqVarbitIngrid, 1)
	}
	if o.hasBit(p, oqBitVolf) {
		oqSendVarbit(p, oqVarbitVolf, 1)
	}
	if o.hasBit(p, oqBitUlfricDead) {
		oqSendVarbit(p, oqVarbitKilled, 1)
	}
	if stage >= oqStageComplete {
		oqSendVarbit(p, oqVarbitTreasure, 1)
	}
	if o.hasBit(p, oqBitWalkway1) {
		oqSendVarbit(p, oqVarbitWalkway1, 1)
	}
	if o.hasBit(p, oqBitWalkway2) {
		oqSendVarbit(p, oqVarbitWalkway2, 1)
	}
	if o.hasBit(p, oqBitGateOpen) {
		oqSendVarbit(p, oqVarbitGateDone, 1)
	}
	state := o.wallState(p)
	oqSendVarbit(p, oqVarbitRightDisk, state["right"])
	oqSendVarbit(p, oqVarbitBottomDisk, state["bottom"])
	oqSendVarbit(p, oqVarbitLeftDisk, state["left"])
	oqSendVarbit(p, oqVarbitTopDisk, state["top"])
}

func registerOlafsQuest(rt *runtime, api *plugins.Api) *olafsQuest {
	o := &olafsQuest{
		rt: rt, api: api,
		ulfricByPlayer:  map[*game.Player]*game.NPC{},
		wallMessageSeen: map[*game.Player]bool{},
		gateKeyByPlayer: map[*game.Player]int{},
		foodTailPending: map[*game.Player]bool{},
		foodTailArmed:   map[*game.Player]bool{},
	}
	api.PersistAttribute(oqBitsAttr)
	api.PersistAttribute(oqWallAttr, oqWallInitialPacked)
	o.quest = rt.registerQuest(api, QuestDef{
		Key:             "olafs_quest",
		Name:            oqPage,
		VarpID:          oqVarp,
		HasVarp:         true,
		VarbitID:        oqVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(oqStageStarted),
		CompletionValue: intPtr(oqStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillDefence, Amount: 12000, Label: "Defence"},
		},
		RewardItemID:    intPtr(oqRuby),
		RewardItemLabel: "4 cut rubies, 20,000 coins and a piece of parchment",
		OtherRewards:    []string{"Access to the Brine Rat Cavern"},
		BuildJournal:    o.buildJournal,
		OnReward:        o.grantReward,
	})

	noted := false
	api.OnNpcDialogueVariant(o.selectVariant)
	api.OnNpcDialogueCondition(o.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueHookEvent); ok {
			o.handleStartHook(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			o.handleAction(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:condition", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueConditionEvent); ok {
			o.handleCondition(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueChoiceEvent); ok {
			o.handleChoice(event)
		}
	})
	api.OnCustomEvent("npc-dialogue:line", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueLineEvent); ok {
			o.handleDialogueLine(event)
		}
	})
	api.OnCustomEvent("door:toggle", o.claimGateToggle)
	api.OnObjectInteractionNamed("Windswept tree", map[string]plugins.ObjectInteractionHandler{
		"Chop down": o.handleChop,
	})
	api.OnObjectInteractionNamed("Picture wall", map[string]plugins.ObjectInteractionHandler{
		"Search": o.handlePictureWall,
	})
	api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
		"Open": o.handleGateOpen,
	})
	api.OnObjectInteractionNamed("Chest", map[string]plugins.ObjectInteractionHandler{
		"Open": o.handleChestOpen,
	})
	api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{
		"Exit": o.handleCaveExit,
	})
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": o.handleDig,
	}, nil)
	api.OnItemOnObject(o.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	var gateButtons, wallButtons []int
	for _, keyhole := range oqGateKeyholes {
		gateButtons = append(gateButtons, (oqGateInterface<<16)|keyhole.component)
	}
	for _, component := range []int{8, 9, 10, 11, 12} {
		wallButtons = append(wallButtons, (oqWallInterface<<16)|component)
	}
	api.OnInterfaceActionButton(gateButtons, o.handleGateClick)
	api.OnInterfaceActionButton(wallButtons, o.handleWallClick)
	api.OnNpcDeath(o.handleNpcDeath)
	api.OnPlayerLogout(o.handleLogout)
	api.OnPlayerLogin(o.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", o.syncExtraVarbits)
	return o
}
