package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Hazeel Cult (HazeelCult.Quest.js, 997 lines, members).
// The words come from the "Hazeel Cult" transcript page;
// this plugin supplies the variant selector for Ceril,
// Clivet, Alomone, Butler Jones, the mansion guard,
// Henryeta and the cultists; the start hook; the side
// choice; the prose-condition answers; the
// poison-on-range, evidence cupboard and Alomone death;
// the sewer valves / raft; the Hazeel-side crate key,
// secret wall, hidden ladder and scroll chest; and the
// two completion actions.
//
// Stages (varp 223): 2 started, 3 spoke to Clivet, 4
// chose a side, 5 poisoned the food, 6 finished the side
// task, 7 returned the armour / found the scroll, 9
// complete (the cache DB row's completion threshold).
// The chosen side is kept in a player attribute (0
// Carnillean, 1 Hazeel); the wiki's 225 varp is not read
// by this runtime.
//
// Named gaps: the partial-completion scroll's frame
// updater clear has no Go surface (the sends overwrite
// every line, as upstream's setText does after clearing);
// the raft's movement block rides the movement queue as
// upstream, and its task is the runtime's scheduler
// (scheduleLater runs inline with no task manager, the
// sheep precedent).

const (
	hcPage    = "Hazeel Cult"
	hcVarp    = 223
	hcStart   = "quest:hazeel-cult:start"
	hcSideKey = "quest.hazeel_cult.side"
	// One bit per sewervalve1..5: 1 = right, 0 = left.
	// The native start has sewervalve3 right and the
	// rest left; the target is right, right, left,
	// right, right (OSRS Wiki Quick guide and Quest
	// Helper's ObjectIDs).
	hcValvesKey     = "quest.hazeel_cult.valve-directions"
	hcValveInitial  = 1 << 2
	hcValveTarget   = (1 << 0) | (1 << 1) | (1 << 3) | (1 << 4)
	hcMarkGivenKey  = "hazeel-cult:mark-given"
	hcAlomoneHostil = "hazeel-cult:alomone-hostile"

	hcStageNotStarted       = 0
	hcStageStarted          = 2
	hcStageSpokenToClivet   = 3
	hcStageChosenSide       = 4
	hcStagePoisonedFood     = 5
	hcStageFinishedSideTask = 6
	hcStageReturnedArmour   = 7
	hcStageComplete         = 9

	hcSideCarnillean = 0
	hcSideHazeel     = 1

	// NPC ids (NpcIdentifiers in the cache dump).
	hcCerilNPCID    = 12085
	hcClivetNPCID   = 12049
	hcClivet2NPCID  = 12095
	hcAlomoneNPCID  = 12092
	hcAlomone2NPCID = 12093
	hcAlomone3NPCID = 12094
	hcJonesNPCID    = 12089
	// 1202 is the id the world spawn actually uses;
	// 12101 is the post-quest variant.
	hcHenryetaNPCID  = 1202
	hcHenryeta2NPCID = 12101

	// Object ids (ObjectIdentifiers in the cache dump).
	hcPoisonRangeID           = 2859
	hcRaftID                  = 2849
	hcCaveEntranceID          = 2852
	hcSewerStairsID           = 2853
	hcMansionBasementLadderID = 46717
	hcBasementLadderID        = 46716
	hcHideoutChestID          = 46713
	hcMansionStairsUpID       = 46704
	hcMansionStairsDownID     = 46705
	hcCrateID                 = 2858
	// These four ids have no ObjectIdentifier constants
	// in this cache dump. The transform parents are what
	// the map actually places; 46902 resolves to the
	// Knock-at wall 46707 and 46903 resolves to the
	// Search chest 46710.
	hcSecretWallID       = 46707
	hcSecretWallParentID = 46902
	hcScrollChestID      = 46710
	hcScrollChestOpenID  = 46712
	hcScrollChestParent  = 46903
	hcHiddenLadderUpID   = 16683
	hcHiddenLadderDownID = 16679

	// Item ids (ItemIdentifiers in the cache dump).
	hcPoisonID       = 273
	hcArmourID       = 2405
	hcScrollID       = 2403
	hcChestKeyID     = 2404
	hcMarkID         = 2406
	hcPartialReward  = 5
	hcRewardCoins    = 2000
	hcRewardThieving = 1500

	// Semantic Gameval IDs in the active cache; QH's old
	// numeric comments differ.
	hcVarbitClivetLocation = 14769
	hcVarbitAlomoneVis     = 14770
	hcVarbitGivenArmour    = 14772
	hcVarbitJonesCutscene  = 14773
	hcVarbitPoisonSuccess  = 14775
	hcVarbitGivenAmulet    = 14776
	hcVarbitGivenScroll    = 14780

	// The fake "reward" shown when the armour is handed
	// in: same scroll, no point.
	hcPartialScrollMessageID = "o-fWjz"
	hcCompletedGroup         = 153
	hcCompletedTitleChild    = 3
	hcCompletedNameChild     = 4
	hcCompletedRewardChild   = 5
	hcCompletedPointsChild   = 6
	hcCompletedFirstLine     = 8
	hcCompletedLineCount     = 8
	hcCompletedCloseChild    = 16

	hcCarnilleanCompleteAction = "LtuQhV"
	hcHazeelCompleteAction     = "O8EM1e"
	// The hidden-room entry action step.
	hcHiddenRoomActionID = "w_5wEv"
)

var (
	hcCerilIDs    = map[int]bool{hcCerilNPCID: true}
	hcClivetIDs   = map[int]bool{hcClivetNPCID: true, hcClivet2NPCID: true}
	hcAlomoneIDs  = map[int]bool{hcAlomoneNPCID: true, hcAlomone2NPCID: true, hcAlomone3NPCID: true}
	hcJonesIDs    = map[int]bool{hcJonesNPCID: true}
	hcGuardIDs    = map[int]bool{12045: true, 12087: true, 12088: true}
	hcHenryetaIDs = map[int]bool{hcHenryetaNPCID: true, hcHenryeta2NPCID: true}
	hcCultistIDs  = map[int]bool{1207: true, 12048: true, 12096: true, 12097: true, 12098: true}

	hcEvidenceCupboardIDs = map[int]bool{2850: true, 2851: true}
	hcValveIDs            = []int{2844, 2845, 2846, 2847, 2848}
	hcSecretWallIDs       = map[int]bool{hcSecretWallID: true, hcSecretWallParentID: true}
	hcScrollChestIDs      = map[int]bool{hcScrollChestID: true, hcScrollChestOpenID: true, hcScrollChestParent: true}

	hcHiddenLadderTile    = game.Location{X: 2573, Y: 3271, Z: 1}
	hcHiddenRoomTile      = game.Location{X: 2572, Y: 3271, Z: 1}
	hcHiddenRoomExitTile  = game.Location{X: 2571, Y: 3270, Z: 1}
	hcHiddenLadderTopTile = game.Location{X: 2573, Y: 3271, Z: 2}
	hcHideoutTile         = game.Location{X: 2606, Y: 9692, Z: 0}
	hcCaveRaftTile        = game.Location{X: 2567, Y: 9679, Z: 0}
	hcRaftReturnTile      = game.Location{X: 2568, Y: 9681, Z: 0}
	// Capture 1694 tick [6564]: cave 2852 lands beside
	// the raft at (2570,9682), not the disconnected
	// Clock Tower landing (2584,9633).
	hcSewerLanding = game.Location{X: 2570, Y: 9682, Z: 0}
	// Standable north edge of cave 2852's active-cache
	// 4x4 footprint.
	hcSewerStairsSurface   = game.Location{X: 2587, Y: 3237, Z: 0}
	hcMansionBasement      = game.Location{X: 2544, Y: 9695, Z: 0}
	hcMansionFromBasement  = game.Location{X: 2570, Y: 3268, Z: 0}
	hcMansionBasementLad   = game.Location{X: 2570, Y: 3267, Z: 0}
	hcBasementLadderObject = game.Location{X: 2544, Y: 9694, Z: 0}
	// Both staircase objects sit in collision, so neither
	// is reached by a plain click. The up route walks to
	// the walkable tile south of the ground-floor base
	// (2568,3271) and climbs to the first-floor landing
	// east of the top (2570,3268), from which the
	// corridor through door 1540 reaches the cupboard at
	// (2573,3267). Climbing down mirrors it.
	hcStairsUpFrom   = game.Location{X: 2568, Y: 3271, Z: 0}
	hcStairsUpTo     = game.Location{X: 2570, Y: 3268, Z: 1}
	hcStairsDownFrom = game.Location{X: 2570, Y: 3268, Z: 1}
	hcStairsDownTo   = game.Location{X: 2568, Y: 3271, Z: 0}

	// The placed old ids resolve to Fight Arena actors
	// (1198/1203/1204/1206). Current HC transform
	// parents 11972/11974/11976 are not placed in
	// npc-spawns.json. These owner-only actors therefore
	// supply the actual HC conversations.
	hcCerilTile   = game.Location{X: 2565, Y: 3271, Z: 0}
	hcJonesTile   = game.Location{X: 2569, Y: 3272, Z: 0}
	hcClivetTile  = game.Location{X: 2566, Y: 9683, Z: 0}
	hcAlomoneTile = game.Location{X: 2609, Y: 9670, Z: 0}
)

// Island landings from the original Hazeel Cult flow.
// The current transcript labels three correct valves
// "fourth" and four correct "third", so counts 3 and 4
// use those islands rather than the earlier 2004
// third/fourth order. The 2004 third-island tile
// (2599,9712) is blocked in this cache; the walkable
// landing east of the raft is (2600,9711).
var hcRaftStops = map[int]struct {
	name string
	tile game.Location
}{
	1: {"first", game.Location{X: 2578, Y: 9687, Z: 0}},
	2: {"second", game.Location{X: 2593, Y: 9694, Z: 0}},
	3: {"fourth", game.Location{X: 2616, Y: 9725, Z: 0}},
	4: {"third", game.Location{X: 2600, Y: 9711, Z: 0}},
}

// Transcript message ids whose canonical effect is
// handing the player an item.
var hcMessageItems = map[string]int{
	"dWE8Mb": hcPoisonID, "PNetGb": hcPoisonID, "wpWRaW": hcPoisonID,
	"6FjnaM": hcMarkID, "OreiUm": hcMarkID, "DHANak": hcMarkID, "H1owA_": hcMarkID,
	"k4IIqS": hcChestKeyID,
	"4avyol": hcScrollID,
}

// hcSender is the session surface the quest sends
// through (PacketSender).
type hcSender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendSound(soundID, volume, delay int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
}

func hcSenderOf(p *game.Player) hcSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(hcSender)
	return sender
}

// hcSideQuery is the "hazeel-cult:get-side" payload.
type hcSideQuery struct {
	Player *game.Player
	Side   int
}

type hcActors struct {
	ceril, clivet, jones, alomone *game.NPC
}

type hazeelCult struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu     sync.Mutex
	actors map[*game.Player]*hcActors
}

func (h *hazeelCult) side(p *game.Player) int { return p81Attr(p, hcSideKey) }

func (h *hazeelCult) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= hcStageComplete {
		second := "<str>I stopped the cult and exposed Butler Jones.</str>"
		if h.side(p) == hcSideHazeel {
			second = "<str>I helped the cult resurrect Lord Hazeel.</str>"
		}
		return []string{
			"<str>I uncovered the plot surrounding the Carnillean family.</str>",
			second,
			"<col=ff0000>Quest complete!",
		}
	}
	if stage < hcStageStarted {
		return []string{
			"I can start this quest by speaking to",
			"<col=800000>Ceril Carnillean<col=000080> south-west of Ardougne.",
		}
	}
	lines := []string{"<str>Ceril asked me to recover his stolen family armour.</str>"}
	if stage < hcStageSpokenToClivet {
		return append(lines, "I should investigate the cave near the Clock Tower.")
	}
	lines = append(lines, "<str>Clivet told me the cult's version of the mansion's history.</str>")
	if stage < hcStageChosenSide {
		return append(lines, "I must decide whether to help the Carnilleans or the cult.")
	}
	if h.side(p) == hcSideHazeel {
		switch {
		case stage < hcStagePoisonedFood:
			lines = append(lines, "I must pour Clivet's poison into the mansion's range.")
		case stage < hcStageFinishedSideTask:
			lines = append(lines, "I should return to Clivet, then meet Alomone in the hideout.")
		case stage < hcStageReturnedArmour:
			lines = append(lines, "I must find the Hazeel scroll hidden inside the mansion.")
		default:
			lines = append(lines, "I should take the Hazeel scroll to Alomone.")
		}
	} else {
		switch {
		case stage < hcStageFinishedSideTask:
			lines = append(lines, "I must defeat Alomone and recover the Carnillean armour.")
		case stage < hcStageReturnedArmour:
			lines = append(lines, "I should return the Carnillean armour to Ceril.")
		default:
			lines = append(lines, "Jones escaped Ceril's suspicion. I need evidence from the upstairs cupboard.")
		}
	}
	return lines
}

func hcReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillThieving, hcRewardThieving)
	p81Give(p, coinsItemID, hcRewardCoins)
}

func (h *hazeelCult) syncAuxiliaryState(p *game.Player) {
	sender := hcSenderOf(p)
	if sender == nil {
		return
	}
	stage := h.quest.GetStage(p)
	carnillean := h.side(p) == hcSideCarnillean
	bit := func(on bool) int {
		if on {
			return 1
		}
		return 0
	}
	sender.SendVarbit(hcVarbitClivetLocation, bit(carnillean && stage >= hcStageChosenSide))
	alomoneVis := 0
	if carnillean && stage >= hcStageFinishedSideTask {
		alomoneVis = 2
	} else if carnillean && p81Flag(p, hcAlomoneHostil) {
		alomoneVis = 1
	}
	sender.SendVarbit(hcVarbitAlomoneVis, alomoneVis)
	sender.SendVarbit(hcVarbitGivenArmour, bit(carnillean && stage >= hcStageReturnedArmour))
	sender.SendVarbit(hcVarbitJonesCutscene, bit(carnillean && stage >= hcStageComplete))
	sender.SendVarbit(hcVarbitPoisonSuccess, bit(!carnillean && stage >= hcStagePoisonedFood))
	sender.SendVarbit(hcVarbitGivenAmulet, bit(p81Flag(p, hcMarkGivenKey) || p81Has(p, hcMarkID, 1)))
	sender.SendVarbit(hcVarbitGivenScroll, bit(!carnillean && stage >= hcStageComplete))
}

func (h *hazeelCult) setStage(p *game.Player, stage int) {
	h.quest.SetStage(p, stage)
	h.syncAuxiliaryState(p)
}

func hcBare(variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariant(variant)
}

func (h *hazeelCult) cerilVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	if stage == hcStageNotStarted {
		return hcBare("starting-off")
	}
	if h.side(p) == hcSideHazeel {
		switch {
		case stage >= hcStageComplete:
			return p81Variant("Ceril Carnillean", "after-hazeel-cult-sided-with-hazeel")
		case stage >= hcStageReturnedArmour:
			return hcBare("the-scroll-talking-to-ceril")
		case stage >= hcStagePoisonedFood:
			return hcBare("joining-the-hazeel-side-talking-to-ceril-after-the-poisoning")
		default:
			return hcBare("joining-the-hazeel-side-talking-to-ceril")
		}
	}
	if stage >= hcStageComplete {
		return hcBare("after-quest-completion-talking-to-ceril")
	}
	if stage == hcStageFinishedSideTask && p81Has(p, hcArmourID, 1) {
		p81Delete(p, hcArmourID, 1)
		p81Give(p, coinsItemID, hcPartialReward)
		h.setStage(p, hcStageReturnedArmour)
		return hcBare("joining-the-carnillean-side-returning-the-armour")
	}
	if stage >= hcStageFinishedSideTask {
		return hcBare("joining-the-carnillean-side-returning-the-armour-talking-to-cecil")
	}
	return hcBare("starting-off-talking-to-ceril-again")
}

func (h *hazeelCult) clivetVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	if stage < hcStageStarted {
		return nil
	}
	if stage == hcStageStarted {
		h.setStage(p, hcStageSpokenToClivet)
		return hcBare("confronting-the-hazeel-cult")
	}
	if stage == hcStageSpokenToClivet {
		return hcBare("confronting-the-hazeel-cult-talking-to-clivet-again-before-joining")
	}
	if h.side(p) == hcSideHazeel {
		switch {
		case stage >= hcStageComplete:
			return p81Variant("Clivet", "after-hazeel-cult-sided-with-hazeel")
		case stage >= hcStageReturnedArmour:
			return hcBare("the-scroll-talking-to-clivet-again")
		case stage >= hcStagePoisonedFood:
			return hcBare("the-scroll-talking-to-clivet")
		default:
			return hcBare("joining-the-hazeel-side-talking-to-clivet-again")
		}
	}
	return hcBare("joining-the-carnillean-side-talking-to-clivet")
}

func (h *hazeelCult) alomoneVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	if h.side(p) == hcSideHazeel {
		switch {
		case stage >= hcStageComplete:
			return p81Variant("Alomone", "after-hazeel-cult")
		case stage >= hcStageReturnedArmour:
			return hcBare("the-scroll-talking-to-alomone-after-obtaining-the-scroll")
		case stage >= hcStageFinishedSideTask:
			return hcBare("the-scroll-talking-to-alomone-again")
		case stage >= hcStagePoisonedFood:
			h.setStage(p, hcStageFinishedSideTask)
			return hcBare("the-scroll-talking-to-alomone")
		default:
			return nil
		}
	}
	if stage >= hcStageFinishedSideTask {
		return hcBare("joining-the-carnillean-side-if-alomone-is-alive")
	}
	if stage >= hcStageChosenSide {
		return hcBare("joining-the-carnillean-side-talking-to-alomone")
	}
	return nil
}

func (h *hazeelCult) jonesVariant(p *game.Player) *plugins.NpcDialogueVariantChoice {
	stage := h.quest.GetStage(p)
	if stage < hcStageStarted {
		return nil
	}
	if stage == hcStageStarted {
		return hcBare("starting-off-talking-to-butler-jones")
	}
	if h.side(p) == hcSideHazeel {
		switch {
		case stage >= hcStageComplete:
			return p81Variant("Butler Jones", "after-hazeel-cult")
		case stage >= hcStageReturnedArmour:
			if p81Has(p, hcScrollID, 1) {
				return hcBare("the-scroll-talking-to-jones-after-obtaining-the-scroll")
			}
			return hcBare("the-scroll-talking-to-butler-jones")
		case stage >= hcStagePoisonedFood:
			return hcBare("joining-the-hazeel-side-talking-to-butler-jones-after-the-poisoning")
		default:
			return hcBare("joining-the-hazeel-side-talking-to-butler-jones")
		}
	}
	if stage >= hcStageComplete {
		return nil
	}
	if stage >= hcStageFinishedSideTask {
		return hcBare("joining-the-carnillean-side-returning-the-armour-talking-to-butler-jones")
	}
	return hcBare("joining-the-carnillean-side-talking-to-butler-jones")
}

func (h *hazeelCult) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	switch {
	case hcCerilIDs[npcID]:
		return h.cerilVariant(p)
	case hcClivetIDs[npcID]:
		return h.clivetVariant(p)
	case hcAlomoneIDs[npcID]:
		return h.alomoneVariant(p)
	case hcJonesIDs[npcID]:
		return h.jonesVariant(p)
	}
	stage := h.quest.GetStage(p)
	if hcGuardIDs[npcID] {
		if stage < hcStageStarted {
			return hcBare("starting-off-talking-to-the-guard")
		}
		if stage >= hcStageComplete {
			if h.side(p) == hcSideHazeel {
				return p81Variant("Guard (Carnillean)", "after-hazeel-cult-sided-with-hazeel")
			}
			return hcBare("after-quest-completion-talking-to-guard")
		}
		if h.side(p) == hcSideHazeel {
			return hcBare("joining-the-hazeel-side-talking-to-the-guard")
		}
		return hcBare("starting-off-talking-to-the-guard")
	}
	if hcHenryetaIDs[npcID] {
		if stage < hcStageStarted {
			return hcBare("starting-off-talking-to-henryeta")
		}
		if stage >= hcStageComplete {
			if h.side(p) == hcSideHazeel {
				return p81Variant("Henryeta Carnillean", "after-hazeel-cult-sided-with-hazeel")
			}
			return hcBare("after-quest-completion-talking-to-henryeta")
		}
		if h.side(p) == hcSideHazeel {
			return hcBare("joining-the-hazeel-side-talking-to-henryeta")
		}
		return hcBare("joining-the-carnillean-side-returning-the-armour-talking-to-henryeta")
	}
	if hcCultistIDs[npcID] {
		if stage < hcStageChosenSide {
			return nil
		}
		if h.side(p) == hcSideHazeel {
			return hcBare("the-scroll-talking-to-a-hazeel-cultist")
		}
		return hcBare("joining-the-carnillean-side-talking-to-hazeel-cultist")
	}
	return nil
}

func hcIsQuestNPC(npcID int) bool {
	return hcCerilIDs[npcID] || hcClivetIDs[npcID] || hcAlomoneIDs[npcID] ||
		hcJonesIDs[npcID] || hcGuardIDs[npcID] || hcHenryetaIDs[npcID] || hcCultistIDs[npcID]
}

func (h *hazeelCult) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !hcIsQuestNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	full := p81FreeSlots(p) <= 0
	switch {
	case strings.Contains(value, "below level 10 combat"):
		return p81Answer(p.Skills().CombatLevel() < 10)
	case strings.Contains(value, "full inventory"):
		return p81Answer(full)
	case strings.Contains(value, "inventory space") || strings.Contains(value, "enough space") ||
		strings.Contains(value, "enough room"):
		return p81Answer(!full)
	case strings.Contains(value, "does not have the scroll") || strings.Contains(value, "without the scroll"):
		return p81Answer(!p81Has(p, hcScrollID, 1))
	case strings.Contains(value, "has the scroll"):
		return p81Answer(p81Has(p, hcScrollID, 1))
	case strings.Contains(value, "does not have the amulet") || strings.Contains(value, "lost that amulet") ||
		strings.Contains(value, "does not have hazeel's mark"):
		return p81Answer(!p81Has(p, hcMarkID, 1))
	case strings.Contains(value, "has poison"):
		return p81Answer(p81Has(p, hcPoisonID, 1))
	case strings.Contains(value, "no poison"):
		return p81Answer(!p81Has(p, hcPoisonID, 1))
	}
	return nil
}

// The Hazeel-side choice carries no hook; set the side
// from the words.
func (h *hazeelCult) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || !hcClivetIDs[event.NPCID] {
		return
	}
	p := event.Player
	if h.quest.GetStage(p) > hcStageChosenSide {
		return
	}
	text := strings.ToLower(event.Option)
	switch {
	case strings.Contains(text, "i'll help you") || strings.Contains(text, "i will help") ||
		strings.Contains(text, "i'll help the cult"):
		p.SetAttribute(hcSideKey, hcSideHazeel)
		h.setStage(p, hcStageChosenSide)
	case strings.Contains(text, "won't help you") || strings.Contains(text, "i will stop you") ||
		strings.Contains(text, "i won't help"):
		p.SetAttribute(hcSideKey, hcSideCarnillean)
		h.setStage(p, hcStageChosenSide)
	}
}

func (h *hazeelCult) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !hcCerilIDs[event.NPCID] || event.Hook != hcStart {
		return
	}
	if h.quest.GetStage(event.Player) < hcStageStarted {
		event.Player.SetAttribute(hcSideKey, hcSideCarnillean)
		h.setStage(event.Player, hcStageStarted)
	}
}

func (h *hazeelCult) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Kind == "message" {
		if itemID, ok := hcMessageItems[event.StepID]; ok {
			if !p81Has(p, itemID, 1) && p81FreeSlots(p) > 0 {
				p81Give(p, itemID, 1)
				if itemID == hcMarkID && p81Has(p, hcMarkID, 1) {
					p81SetFlag(p, hcMarkGivenKey, true)
					h.syncAuxiliaryState(p)
				}
				if itemID == hcScrollID && h.side(p) == hcSideHazeel &&
					!h.quest.IsComplete(p) && h.quest.GetStage(p) < hcStageReturnedArmour {
					h.setStage(p, hcStageReturnedArmour)
				}
			}
			return
		}
	}
	if event.StepID == hcHiddenRoomActionID {
		if h.side(p) == hcSideHazeel && h.quest.GetStage(p) >= hcStageFinishedSideTask {
			p81Move(p, hcHiddenRoomTile)
			p.SendMessage("You push against the wall and slip into the hidden room.")
		}
		return
	}
	if h.quest.IsComplete(p) {
		return
	}
	if event.StepID == hcPartialScrollMessageID && event.Kind == "message" && hcCerilIDs[event.NPCID] {
		h.showPartialCompletionScroll(p)
		return
	}
	if event.StepID == hcCarnilleanCompleteAction && hcCerilIDs[event.NPCID] &&
		h.side(p) == hcSideCarnillean {
		h.completeQuest(p)
		return
	}
	if event.StepID == hcHazeelCompleteAction && hcAlomoneIDs[event.NPCID] &&
		h.side(p) == hcSideHazeel && p81Has(p, hcScrollID, 1) {
		p81Delete(p, hcScrollID, 1)
		h.completeQuest(p)
	}
}

// Pouring the poison into the mansion range advances the
// Hazeel side.
func (h *hazeelCult) handlePoisonRange(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID != hcPoisonRangeID || event.ItemID != hcPoisonID {
		return
	}
	p := event.Player
	event.Handled = true
	if h.side(p) != hcSideHazeel || h.quest.GetStage(p) != hcStageChosenSide {
		p.SendMessage("You decide not to put poison in the food.")
		return
	}
	p81Delete(p, hcPoisonID, 1)
	h.setStage(p, hcStagePoisonedFood)
	p.SendMessage("You pour the poison into the bubbling food.")
}

// Searching the cupboard after returning the armour
// exposes Jones.
func (h *hazeelCult) handleEvidenceCupboard(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !hcEvidenceCupboardIDs[event.ObjectID] {
		return
	}
	p := event.Player
	event.Handled = true
	if h.side(p) == hcSideHazeel || h.quest.GetStage(p) != hcStageReturnedArmour {
		p.SendMessage("You search the cupboard but find nothing of interest.")
		return
	}
	h.rt.startTranscript(p, hcCerilNPCID, hcPage,
		"joining-the-carnillean-side-accusing-the-butler", nil)
}

// Crate in the mansion kitchen: the Hazeel-side chest
// key.
func (h *hazeelCult) handleCrate(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != hcCrateID {
		return
	}
	if !strings.Contains(p81OptionOf(event), "search") {
		return
	}
	event.Handled = true
	p := event.Player
	if h.side(p) != hcSideHazeel || h.quest.GetStage(p) < hcStageFinishedSideTask ||
		h.quest.IsComplete(p) || p81Has(p, hcChestKeyID, 1) {
		p.SendMessage("You search the crate but find nothing of interest.")
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You search the crate and find an old key hidden at the bottom, but you don't have enough room to take it.")
		return
	}
	p81Give(p, hcChestKeyID, 1)
	p.SendMessage("You search the crate and find an old key hidden at the bottom.")
}

// Hidden wall on the first floor; knocking opens the
// ladder room.
func (h *hazeelCult) handleSecretWall(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !hcSecretWallIDs[event.ObjectID] {
		return
	}
	if !strings.Contains(p81OptionOf(event), "knock") {
		return
	}
	p := event.Player
	if h.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	if h.side(p) != hcSideHazeel || h.quest.GetStage(p) < hcStageFinishedSideTask {
		p.SendMessage("You knock on the wall but hear nothing unusual.")
		return
	}
	location := p.Location()
	inHiddenRoom := location.Z == 1 &&
		absInt(location.X-hcHiddenRoomTile.X) <= 1 && location.Y == hcHiddenRoomTile.Y
	if inHiddenRoom {
		p81Move(p, hcHiddenRoomExitTile)
		p.SendMessage("You push the wall aside and step back into the corridor.")
		return
	}
	h.rt.startTranscript(p, hcCerilNPCID, hcPage, "the-scroll-using-the-knock-at-wall", nil)
}

// Chest in the hidden room: the Hazeel scroll, opened
// with the crate key. itemID is 0 for a plain click.
func (h *hazeelCult) handleScrollChestObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || !hcScrollChestIDs[event.ObjectID] {
		return
	}
	option := p81OptionOf(event)
	if !strings.Contains(option, "search") && !strings.Contains(option, "open") {
		return
	}
	event.Handled = true
	h.openScrollChest(event.Player)
}

func (h *hazeelCult) handleScrollChestItem(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !hcScrollChestIDs[event.ObjectID] {
		return
	}
	if event.ItemID != hcChestKeyID {
		return
	}
	event.Handled = true
	h.openScrollChest(event.Player)
}

func (h *hazeelCult) openScrollChest(p *game.Player) {
	if h.side(p) != hcSideHazeel || h.quest.GetStage(p) < hcStageFinishedSideTask ||
		h.quest.IsComplete(p) {
		p.SendMessage("You search the chest but find nothing.")
		return
	}
	if p81Has(p, hcScrollID, 1) {
		p.SendMessage("You already have the scroll from this chest.")
		return
	}
	if !p81Has(p, hcChestKeyID, 1) {
		p.SendMessage("The chest is locked. It looks like it needs a key.")
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You unlock the chest and find a scroll inside, but you don't have enough room to take it.")
		return
	}
	p81Give(p, hcScrollID, 1)
	h.setStage(p, hcStageReturnedArmour)
	p.SendMessage("You unlock the chest and find a scroll inside.")
}

// Defeating Alomone on the Carnillean side recovers the
// family armour.
func (h *hazeelCult) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil ||
		!hcAlomoneIDs[event.NpcID] {
		return
	}
	p := event.Killer
	h.mu.Lock()
	tracked := h.actors[p]
	h.mu.Unlock()
	if tracked == nil || tracked.alomone != event.NPC {
		return
	}
	stage := h.quest.GetStage(p)
	if h.side(p) != hcSideCarnillean || stage < hcStageChosenSide ||
		stage >= hcStageFinishedSideTask {
		return
	}
	h.setStage(p, hcStageFinishedSideTask)
	p.SendMessage("Alomone falls. The Carnillean armour is now unguarded.")
}

// When Alomone's last line lands he turns into the
// attackable variant. There is no transcript action to
// hang this off, so watch the line itself.
func (h *hazeelCult) handleAlomoneLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.NPCID != hcAlomoneNPCID || event.NPC == nil {
		return
	}
	if !strings.Contains(strings.ToLower(event.Text), "live long enough") {
		return
	}
	event.NPC.SetNpcTransformationID(hcAlomone2NPCID)
	if event.Player != nil {
		p81SetFlag(event.Player, hcAlomoneHostil, true)
		h.syncAuxiliaryState(event.Player)
	}
}

// Cave entrance, sewer stairs and the mansion basement
// ladder travel.
func (h *hazeelCult) handleTravel(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	option := p81OptionOf(event)
	p := event.Player
	objectTile := event.Location
	atHiddenLadder := objectTile.X == hcHiddenLadderTile.X &&
		objectTile.Y == hcHiddenLadderTile.Y
	atHiddenLadderBottom := atHiddenLadder && objectTile.Z == hcHiddenLadderTile.Z
	atHiddenLadderTop := atHiddenLadder && objectTile.Z == hcHiddenLadderTopTile.Z
	hazeelHiddenRoom := h.side(p) == hcSideHazeel &&
		h.quest.GetStage(p) >= hcStageFinishedSideTask
	var to game.Location
	var message string
	switch {
	case event.ObjectID == hcCaveEntranceID && strings.Contains(option, "enter"):
		to, message = hcSewerLanding, "You climb down into the Ardougne sewers."
	case event.ObjectID == hcSewerStairsID && strings.Contains(option, "climb-up"):
		to, message = hcSewerStairsSurface, "You climb up the stairs to the surface."
	case event.ObjectID == hcMansionBasementLadderID && strings.Contains(option, "climb-down"):
		to, message = hcMansionBasement, "You climb down into the mansion basement."
	case event.ObjectID == hcBasementLadderID && strings.Contains(option, "climb-up"):
		to, message = hcMansionFromBasement, "You climb up into the mansion."
	case event.ObjectID == hcMansionStairsUpID && strings.Contains(option, "climb-up"):
		to, message = hcStairsUpTo, "You climb the stairs to the first floor."
	case event.ObjectID == hcMansionStairsDownID && strings.Contains(option, "climb-down"):
		to, message = hcStairsDownTo, "You climb down the stairs."
	case event.ObjectID == hcHiddenLadderUpID && strings.Contains(option, "climb-up") &&
		atHiddenLadderBottom && hazeelHiddenRoom:
		to, message = hcHiddenLadderTopTile, "You climb up into the hidden room."
	case event.ObjectID == hcHiddenLadderDownID && strings.Contains(option, "climb-down") &&
		atHiddenLadderTop && hazeelHiddenRoom:
		to, message = hcHiddenLadderTile, "You climb down the ladder."
	default:
		return
	}
	event.Handled = true
	p81Move(p, to)
	p.SendMessage(message)
}

// The staircase tiles are blocked from every side
// (accessMask 27/30), so a plain object click cannot
// route to them. Route to a walkable neighbour first;
// the interaction then fires there and the ladders:climb
// claim below moves the player.
func (h *hazeelCult) routeMansionStairs(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	location := event.Player.Location()
	if event.ObjectID == hcMansionStairsUpID && location.Z == 0 {
		destination := hcStairsUpFrom
		event.Destination = &destination
	} else if event.ObjectID == hcMansionStairsDownID && location.Z == 1 {
		destination := hcStairsDownFrom
		event.Destination = &destination
	}
}

// Claims the mansion staircase click before Ladders'
// generic fallback guesses a landing.
func (h *hazeelCult) claimMansionStairs(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	location := request.Player.Location()
	if request.ObjectID == hcMansionStairsUpID && location.Z == 0 {
		p81Move(request.Player, hcStairsUpTo)
		request.Handled = true
	} else if request.ObjectID == hcMansionStairsDownID && location.Z == 1 {
		p81Move(request.Player, hcStairsDownTo)
		request.Handled = true
	}
}

// The basement ladder is also a blocked-click loc.
// Capture 1694 tick [6698] shows a plain Climb-down from
// (2569,3271) through (2570,3268) to the basement;
// Ladders would otherwise guess a surface landing and
// preempt handleTravel. Claim only the two mansion
// tiles.
func (h *hazeelCult) claimMansionBasementLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.Player == nil ||
		request.Object == nil {
		return
	}
	location := request.Object.Location()
	if request.ObjectID == hcMansionBasementLadderID && location == hcMansionBasementLad {
		p81Move(request.Player, hcMansionBasement)
		request.Handled = true
	} else if request.ObjectID == hcBasementLadderID && location == hcBasementLadderObject {
		p81Move(request.Player, hcMansionFromBasement)
		request.Handled = true
	}
}

// Looting the hideout chest after Alomone's death
// recovers the family armour.
func (h *hazeelCult) handleHideoutChest(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != hcHideoutChestID {
		return
	}
	option := p81OptionOf(event)
	if !strings.Contains(option, "search") && !strings.Contains(option, "open") {
		return
	}
	event.Handled = true
	p := event.Player
	if h.side(p) != hcSideCarnillean ||
		h.quest.GetStage(p) < hcStageFinishedSideTask ||
		h.quest.IsComplete(p) || p81Has(p, hcArmourID, 1) {
		p.SendMessage("You search the chest but find nothing.")
		return
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You search the chest and find some armour, but you don't have enough room to take it.")
		return
	}
	p81Give(p, hcArmourID, 1)
	p.SendMessage("Inside the chest you find the Carnillean family armour.")
}

func hcCorrectValves(value int) int {
	correct := 0
	for correct < len(hcValveIDs) &&
		((value>>correct)&1) == ((hcValveTarget>>correct)&1) {
		correct++
	}
	return correct
}

func (h *hazeelCult) handleValve(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	index := -1
	for i, id := range hcValveIDs {
		if id == event.ObjectID {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	p := event.Player
	right := ((p81Attr(p, hcValvesKey) >> index) & 1) == 1
	direction, turn := "left", "right"
	if right {
		direction, turn = "right", "left"
	}
	h.api.SendMultiChatboxPrompt(p,
		"The valve is currently turned to the "+direction+".",
		"Turn it to the "+turn+".",
		plugins.PromptCallback(func(*game.Player, int, string) {
			value := p81Attr(p, hcValvesKey)
			if right {
				value &^= 1 << index
			} else {
				value |= 1 << index
			}
			p.SetAttribute(hcValvesKey, value)
			hcRaftBox(p, "You turn the valve to the "+turn+
				". Beneath your feet you hear the sudden sound of rushing water.", true)
		}),
		"Do nothing.",
		plugins.PromptCallback(func(*game.Player, int, string) {
			hcRaftBox(p, "You leave the valve alone.", true)
		}),
	)
	event.Handled = true
}

// The raft's lines are message boxes (Wiki
// Transcript:Hazeel Cult has them as {{tbox}}), each
// with its mesbox chat line. rsprox 226/01694.txt ticks
// 6569-6575: the box, with no "Click here to continue",
// and the fade out (fade_overlay, 174) with synth 2372
// delay 30; the teleport three ticks later (6572); the
// fade back in with the box again, now continuable, a
// tick after that (6573); the overlay closes two ticks
// later.
const (
	hcOverlayAtmosphereUID = (161 << 16) | 1
	hcFadeOverlay          = 174
	hcFadeScript           = 948
	hcFadeCycles           = 50
	hcRaftSound            = 2372
	hcRaftMoveTicks        = 3
	hcRaftFadeInTicks      = 4
	hcRaftCloseTicks       = 6
)

func hcRaftBox(p *game.Player, text string, canContinue bool) {
	if canContinue {
		if manager := p.GetDialogueManager(); manager != nil {
			chain := game.NewDialogueChainBuilder().
				Add(game.NewStatementDialogue(0, text))
			manager.StartDialogues(chain)
			return
		}
	}
	game.SendStatementDialogue(p, text, false)
}

func hcRaftFade(p *game.Player, out bool) {
	sender := hcSenderOf(p)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(hcFadeCycles),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(hcOverlayAtmosphereUID, hcFadeOverlay, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: hcFadeScript, Args: args},
			},
		})
}

func (h *hazeelCult) rideRaft(p *game.Player, tile game.Location, text string) {
	hcRaftBox(p, text, false)
	hcRaftFade(p, true)
	if sender := hcSenderOf(p); sender != nil {
		sender.SendSound(hcRaftSound, 1, 30)
	}
	movement := p.MovementQueue()
	if movement != nil {
		movement.SetBlockMovement(true)
		movement.Reset(true)
	}
	unblock := func() {
		if movement != nil {
			movement.SetBlockMovement(false)
		}
	}
	scheduleLater(h.rt, hcRaftMoveTicks, func() {
		if p.IsRegistered() {
			p81Move(p, tile)
		}
	})
	scheduleLater(h.rt, hcRaftFadeInTicks, func() {
		unblock()
		if p.IsRegistered() {
			hcRaftFade(p, false)
			hcRaftBox(p, text, true)
		}
	})
	scheduleLater(h.rt, hcRaftCloseTicks, func() {
		unblock()
		if sender := hcSenderOf(p); sender != nil {
			sender.CloseSubInterface(hcOverlayAtmosphereUID)
		}
	})
}

func (h *hazeelCult) handleRaft(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != hcRaftID {
		return
	}
	p := event.Player
	event.Handled = true
	// Wiki Transcript:Hazeel Cult, "Trying to use the
	// raft": before the player has chosen a side.
	if h.quest.GetStage(p) < hcStageChosenSide {
		h.rt.startTranscript(p, hcClivetNPCID, hcPage,
			"starting-off-trying-to-use-the-raft", nil)
		return
	}
	tile := event.Location
	atCave := tile.X == hcCaveRaftTile.X && tile.Y == hcCaveRaftTile.Y &&
		tile.Z == hcCaveRaftTile.Z
	if !atCave {
		h.rideRaft(p, hcRaftReturnTile, "The raft flows back to the cave entrance.")
		return
	}
	correct := hcCorrectValves(p81Attr(p, hcValvesKey))
	switch {
	case correct == 0:
		hcRaftBox(p, "The current is flowing against the raft. It won't move.", true)
	case correct == len(hcValveIDs):
		h.rideRaft(p, hcHideoutTile,
			"The raft washes up the sewer until it reaches the end of the passage.")
	default:
		stop := hcRaftStops[correct]
		h.rideRaft(p, stop.tile,
			"The raft washes up the sewer and stops at the "+stop.name+
				" island. You'll need to find the right combination of the five sewer valves above if you want to go further.")
	}
}

// Spawns one owner-only NPC per key for the player, if
// that key is not already tracked. Only actors tracked
// by this plugin are removed; SOTN's marked copies
// belong to it.
func (h *hazeelCult) spawnTracked(p *game.Player, slot **game.NPC, id int, tile game.Location) {
	if *slot != nil {
		return
	}
	if npc := p81SpawnOwner(h.api, id, tile, p); npc != nil {
		*slot = npc
	}
}

// SOTN supplies its own Alomone only during its cult
// investigation.
func (h *hazeelCult) northOwnsAlomone(p *game.Player) bool {
	request := &game.QuestStageRequest{Player: p, Key: "secrets_of_the_north"}
	h.api.EmitCustomEvent("quest:get-stage", request)
	return request.Stage >= 7 && request.Stage < 13
}

// Hazeel allies retain their living contacts; killed
// Alomone and arrested Jones do not return.
func (h *hazeelCult) ensureQuestNpcs(p *game.Player) {
	if p == nil || p.IsBot {
		return
	}
	h.mu.Lock()
	entry := h.actors[p]
	if entry == nil {
		entry = &hcActors{}
		h.actors[p] = entry
	}
	h.mu.Unlock()
	h.spawnTracked(p, &entry.ceril, hcCerilNPCID, hcCerilTile)
	h.spawnTracked(p, &entry.clivet, hcClivetNPCID, hcClivetTile)
	if h.quest.IsComplete(p) && h.side(p) == hcSideCarnillean {
		return
	}
	h.spawnTracked(p, &entry.jones, hcJonesNPCID, hcJonesTile)
	alomoneDead := h.side(p) == hcSideCarnillean &&
		h.quest.GetStage(p) >= hcStageFinishedSideTask
	if !alomoneDead && !h.northOwnsAlomone(p) {
		h.spawnTracked(p, &entry.alomone, hcAlomoneNPCID, hcAlomoneTile)
	} else if entry.alomone != nil {
		h.api.RemoveNpc(entry.alomone)
		entry.alomone = nil
	}
}

func (h *hazeelCult) handleSharedStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Key == "secrets_of_the_north" {
		h.ensureQuestNpcs(event.Player)
	}
}

func (h *hazeelCult) clearNpcs(p *game.Player) {
	h.mu.Lock()
	entry := h.actors[p]
	delete(h.actors, p)
	h.mu.Unlock()
	if entry == nil {
		return
	}
	for _, npc := range []*game.NPC{entry.ceril, entry.clivet, entry.jones, entry.alomone} {
		if npc != nil {
			h.api.RemoveNpc(npc)
		}
	}
}

// Completion rebuilds only the contacts who remain alive
// on the chosen branch.
func (h *hazeelCult) completeQuest(p *game.Player) {
	if !h.quest.Complete(p, CompleteOptions{}) {
		return
	}
	h.syncAuxiliaryState(p)
	h.clearNpcs(p)
	h.ensureQuestNpcs(p)
}

// Fills the wiki transcript's "[player name]" blank in
// Ceril's start.
func (h *hazeelCult) fillPlayerName(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !hcCerilIDs[event.NPCID] {
		return
	}
	if !strings.Contains(event.Text, "[player name]") {
		return
	}
	event.Text = strings.ReplaceAll(
		strings.ReplaceAll(event.Text, "[player name]", event.Player.GetDisplayName()),
		"[Player name]", event.Player.GetDisplayName())
}

// The armour hand-in's fake reward scroll (5 coins, no
// quest point), per the wiki.
func (h *hazeelCult) openPartialCompletionScroll(p *game.Player) {
	sender := hcSenderOf(p)
	if sender == nil {
		return
	}
	setText := func(uid int, text string) { sender.SendString(text, uid) }
	sender.SendInterfaceRemoval()
	sender.SendInterface(hcCompletedGroup)
	sender.SendInterfaceFlagsRange(
		(hcCompletedGroup<<16)|hcCompletedCloseChild, -1, -1, 1<<1)
	setText((hcCompletedGroup<<16)|hcCompletedTitleChild, "Congratulations!")
	setText((hcCompletedGroup<<16)|hcCompletedNameChild,
		"You have... kind of... completed Hazeel Cult!")
	sender.SendItemOnInterfaces((hcCompletedGroup<<16)|hcCompletedRewardChild,
		coinsItemID, hcPartialReward)
	points := attrInt(p.GetAttribute(questPointsAttribute))
	setText((hcCompletedGroup<<16)|hcCompletedPointsChild,
		"Total Quest Points: "+itoa(points))
	lines := []string{"You are awarded:", itoa(hcPartialReward) + " Coins"}
	for i := 0; i < hcCompletedLineCount; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		setText((hcCompletedGroup<<16)|(hcCompletedFirstLine+i), line)
	}
}

// The hand-in dialogue closes right after its last
// message, so open the scroll a tick later.
func (h *hazeelCult) showPartialCompletionScroll(p *game.Player) {
	if !p.IsRegistered() {
		return
	}
	scheduleLater(h.rt, 1, func() {
		if !p.IsRegistered() {
			return
		}
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
			h.showPartialCompletionScroll(p)
			return
		}
		h.openPartialCompletionScroll(p)
	})
}

func (h *hazeelCult) answerPublicSideQuery(payload any) {
	if query, ok := payload.(*hcSideQuery); ok && query != nil && query.Player != nil {
		query.Side = h.side(query.Player)
	}
}

func (h *hazeelCult) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		h.syncAuxiliaryState(p)
	}
}

func (h *hazeelCult) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if p81Has(p, hcMarkID, 1) {
		p81SetFlag(p, hcMarkGivenKey, true)
	}
	h.syncAuxiliaryState(p)
	h.ensureQuestNpcs(p)
	h.rt.refreshQuestList(p, false)
}

func (h *hazeelCult) handleZoneEnter(event *plugins.ZoneEvent) {
	if event != nil && event.Player != nil {
		h.ensureQuestNpcs(event.Player)
	}
}

func (h *hazeelCult) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		h.clearNpcs(event.Player)
	}
}

func (h *hazeelCult) handleDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event != nil && event.Player != nil {
		h.clearNpcs(event.Player)
	}
}

func registerHazeelCult(rt *runtime, api *plugins.Api) *hazeelCult {
	h := &hazeelCult{rt: rt, api: api, actors: map[*game.Player]*hcActors{}}
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "hazeel_cult",
		Name:            "Hazeel Cult",
		VarpID:          hcVarp,
		HasVarp:         true,
		StartedValue:    intPtr(hcStageStarted),
		CompletionValue: intPtr(hcStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: hcRewardThieving, Label: "Thieving"},
		},
		ScrollItemID:    intPtr(coinsItemID),
		RewardItemLabel: "2,000 coins",
		OtherRewards: []string{
			"A permanent choice between the Carnillean family and the Cult of Hazeel",
		},
		BuildJournal: h.journal,
		OnReward:     hcReward,
	})
	api.OnCustomEvent("player:bootstrap-complete", h.handleBootstrap)
	api.OnCustomEvent("quest:stage-changed", h.handleSharedStageChanged)
	api.PersistAttribute(hcMarkGivenKey, false)
	api.PersistAttribute(hcAlomoneHostil, false)
	api.PersistAttribute(hcSideKey)
	api.PersistAttribute(hcValvesKey, hcValveInitial)

	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", h.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", h.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", h.handleAction)
	api.OnCustomEvent("npc-dialogue:line", h.handleAlomoneLine)
	api.OnCustomEvent("npc-dialogue:line", h.fillPlayerName)
	api.OnCustomEvent("hazeel-cult:get-side", h.answerPublicSideQuery)
	api.OnCustomEvent("ladders:climb", h.claimMansionStairs)
	api.OnCustomEvent("ladders:climb", h.claimMansionBasementLadder)
	noted := false
	api.OnItemOnObject(h.handlePoisonRange, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(h.handleScrollChestItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectRoute(h.routeMansionStairs)
	api.OnObjectInteraction(h.handleEvidenceCupboard)
	api.OnObjectInteraction(h.handleCrate)
	api.OnObjectInteraction(h.handleSecretWall)
	api.OnObjectInteraction(h.handleScrollChestObject)
	api.OnObjectInteraction(h.handleValve)
	api.OnObjectInteraction(h.handleRaft)
	api.OnObjectInteraction(h.handleTravel)
	api.OnObjectInteraction(h.handleHideoutChest)
	api.OnNpcDeath(h.handleNpcDeath)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 2555, MaxX: 2585, MinY: 3258, MaxY: 3285, Levels: []int{0, 1},
	}, h.handleZoneEnter)
	api.OnZoneEnter(&plugins.Zone{
		MinX: 2540, MaxX: 2630, MinY: 9615, MaxY: 9725, Levels: []int{0},
	}, h.handleZoneEnter)
	api.OnPlayerLogin(h.handleLogin)
	api.OnPlayerLogout(h.handleLogout)
	api.OnPlayerDisconnect(h.handleDisconnect)
	return h
}
