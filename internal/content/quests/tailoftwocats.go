package quests

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// A Tail of Two Cats (members), ported from
// TailOfTwoCats.Quest.js (1,390 lines).
//
// Stages (varbit 1028, wire-mapped): 1 started (Hild), 2
// amulet enchanted, 3 found Bob, 4 asked Gertrude, 5 asked
// Reldo, 6 told Bob, 10 chores, 20 chores done, 30 Unferth
// ill, 40 Apothecary/disguise, 50 cured, 60 Bob back, 70
// complete. Rewards: 2 QP, a present (two 2,500-XP antique
// lamps, skills over 30, and a mouse toy) and a Doctor's or
// Nurse hat. Chore sub-varbits 1029-1033 ride varp 568.
//
// Gaps (upstream's, kept): Bob is a static spawn and cannot
// wander; the catspeak amulet(e) "Open" locate interface is
// not implemented; the cutscene summary plays the
// post-hypnosis tail without the teleport option; the hat
// choice alternates on re-ask; the patch grows after 20
// minutes; 5 Kudos are not modelled. Go-side: the cat
// follower is found by scanning the runtime NPC list (no
// follower seam); with no NPC list installed that reads as
// no follower, so the Sphinx amulet branch fails closed.

const (
	tocPage      = "A Tail of Two Cats"
	tocStartHook = "quest:a-tail-of-two-cats:start"
	tocPrereqKey = "ictlharins_little_helper"

	tocVarp            = 568
	tocVarbitQuest     = 1028
	tocVarbitTidyHouse = 1029
	tocVarbitWarm      = 1030
	tocVarbitFeed      = 1031
	tocVarbitTidyHuman = 1032
	tocVarbitGarden    = 1033
	tocVarbitBobHidden = 6144
	tocVarbitNeiteSeen = 6145

	tocStageStarted   = 1
	tocStageEnchanted = 2
	tocStageFoundBob  = 3
	tocStageGertrude  = 4
	tocStageReldo     = 5
	tocStageToldBob   = 6
	tocStageChores    = 10
	tocStageChoresOK  = 20
	tocStageMedical   = 30
	tocStageApoth     = 40
	tocStageCured     = 50
	tocStageBobBack   = 60
	tocStageComplete  = 70

	tocHildNPC       = 4112
	tocBobNPC        = 8034
	tocUnferthNPC    = 4237
	tocApothecaryNPC = 5036

	tocCatspeakItem    = 4677
	tocCatspeakEItem   = 6544
	tocDeathRuneItem   = 560
	tocTinderboxItem   = 590
	tocPotatoSeedItem  = 5318
	tocDoctorsHatItem  = 6547
	tocNurseHatItem    = 6548
	tocRecipeItem      = 6546
	tocChoresItem      = 6545
	tocPresentItem     = 6542
	tocMouseToyItem    = 6541
	tocAntiqueLampItem = 6543
	tocLampXP          = 2500
	tocPatchObject     = 9399
	tocTableObject     = 9435
	tocBedObject       = 9438
	tocFireplaceObject = 9442
	tocBookcaseObject  = 9443
	tocPatchGrowthMS   = 20 * 60 * 1000
	tocHatDoctor       = 0
	tocHatNurse        = 1
	tocFlagHildMet     = 1 << 0
	tocHildReclaimVar  = "standard-dialogue-after-completing-a-tale-of-two-cats-and-losing-the-catspeak-amulet-e"
	tocBobReclaimVar   = "reclaiming-mouse-toy"
	tocFlagsAttr       = "quest.a_tail_of_two_cats.flags"
	tocChoresAttr      = "quest.a_tail_of_two_cats.chores"
	tocHatAttr         = "quest.a_tail_of_two_cats.hat"
	tocPatchAttr       = "quest.a_tail_of_two_cats.patch"
)

var (
	tocWireStage = map[int]int{
		tocStageStarted: 5, tocStageEnchanted: 15, tocStageFoundBob: 20,
		tocStageGertrude: 25, tocStageReldo: 30, tocStageToldBob: 35,
		tocStageChores: 40, tocStageChoresOK: 45, tocStageMedical: 50,
		tocStageApoth: 55, tocStageCured: 60, tocStageBobBack: 65,
		tocStageComplete: 70,
	}
	tocUnferthNPCs  = map[int]bool{4237: true, 4238: true, 4239: true, 4240: true, 4241: true}
	tocGertrudeNPCs = map[int]bool{7284: true, 7723: true}
	tocReldoNPCs    = map[int]bool{4242: true, 4243: true}
	tocSphinxNPCs   = map[int]bool{2637: true, 4209: true}
	tocCatNPCs      = map[int]bool{
		1619: true, 1620: true, 1621: true, 1622: true, 1623: true, 1624: true,
		5591: true, 5592: true, 5593: true, 5594: true, 5595: true, 5596: true,
		5597: true, 5598: true, 5599: true, 5600: true, 5601: true, 5602: true,
		5603: true, 5604: true, 1625: true,
	}
	tocCatspeakItems = map[int]bool{tocCatspeakItem: true, tocCatspeakEItem: true}
	tocCatItems      = []int{
		1555, 1556, 1557, 1558, 1559, 1560, 1561, 1562, 1563, 1564, 1565,
		1566, 1567, 1568, 1569, 1570, 1571, 1572, 7581, 7582, 7583,
	}
	tocCakeItems     = map[int]bool{1897: true, 1898: true}
	tocMilkItems     = map[int]bool{1927: true, 1928: true}
	tocShearsItems   = map[int]bool{1735: true, 1736: true, 5603: true}
	tocRakeItems     = map[int]bool{5341: true, 5342: true}
	tocDibberItems   = map[int]bool{5343: true, 5344: true}
	tocVialItems     = map[int]bool{227: true, 228: true}
	tocRobeTopItems  = map[int]bool{1833: true, 1834: true, 540: true, 541: true}
	tocRobeLegItems  = map[int]bool{1835: true, 1836: true, 538: true, 539: true}
	tocBurthorpeTile = game.Location{X: 2923, Y: 3563, Z: 0}
	tocCleanMessages = map[string]string{
		"54NMoa": "You have found a recipe but do not have the space in your inventory for it.",
		"rvvb71": "You find nothing of interest.",
		"3GqgYz": "The table is bare.",
		"dyw-c-": "The table has an empty cake stand and empty milk glass on it.",
		"vXAoOg": "The table has a chocolate cake and empty milk glass on it.",
		"eIUeQY": "The table has a chocolate cake and full milk glass on it.",
	}
	tocCutsceneActions = map[string]bool{
		"oM_XLm": true, "sFWpWr": true, "rTsL08": true, "QPBp_6": true,
		"ldKrip": true, "w3r0oK": true, "qbg5Z1": true, "0yQwFB": true,
		"v9fKhL": true, "bYn47U": true, "8Y-TyB": true,
	}
	tocLogsPattern = regexp.MustCompile(`(?i)logs$`)
)

// tocChoreBits packs one chore value into the chores attr.
type tocChoreBits struct{ shift, mask, varbit int }

var (
	tocBitsTidyHouse = tocChoreBits{0, 0x1, tocVarbitTidyHouse}
	tocBitsWarm      = tocChoreBits{1, 0x3, tocVarbitWarm}
	tocBitsFeed      = tocChoreBits{3, 0x7, tocVarbitFeed}
	tocBitsTidyHuman = tocChoreBits{6, 0xf, tocVarbitTidyHuman}
	tocBitsGarden    = tocChoreBits{10, 0xf, tocVarbitGarden}
)

type tailOfTwoCats struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu          sync.Mutex
	lampPending map[*game.Player]*tocLampRequest
}

type tocLampRequest struct {
	item game.Item
	slot int
}

func (t *tailOfTwoCats) stage(p *game.Player) int { return t.quest.GetStage(p) }

func tocWire(stage int, p *game.Player) int {
	if wire, ok := tocWireStage[stage]; ok {
		return wire
	}
	return stage
}

func tocOwns(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) || k132aBanked(p, itemID) {
		return true
	}
	if p == nil || p.Equipment() == nil {
		return false
	}
	for slot := 0; slot <= 13; slot++ {
		if p.Equipment().ItemAt(slot).ID() == itemID {
			return true
		}
	}
	return false
}

func tocGive(p *game.Player, itemID int) bool {
	if p == nil || p.Inventory() == nil || p81FreeSlots(p) <= 0 {
		return false
	}
	before := p.Inventory().GetAmount(itemID)
	p81Give(p, itemID, 1)
	return p.Inventory().GetAmount(itemID) == before+1
}

func (t *tailOfTwoCats) flags(p *game.Player) int { return p81Attr(p, tocFlagsAttr) }

func (t *tailOfTwoCats) chore(p *game.Player, bits tocChoreBits) int {
	return (p81Attr(p, tocChoresAttr) >> bits.shift) & bits.mask
}

func (t *tailOfTwoCats) setChore(p *game.Player, bits tocChoreBits, value int) {
	packed := (p81Attr(p, tocChoresAttr) &^ (bits.mask << bits.shift)) |
		((value & bits.mask) << bits.shift)
	p.SetAttribute(tocChoresAttr, packed)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(bits.varbit, value&bits.mask)
	}
}

func (t *tailOfTwoCats) tidyHouse(p *game.Player) int { return t.chore(p, tocBitsTidyHouse) }
func (t *tailOfTwoCats) warm(p *game.Player) int      { return t.chore(p, tocBitsWarm) }
func (t *tailOfTwoCats) feed(p *game.Player) int      { return t.chore(p, tocBitsFeed) }
func (t *tailOfTwoCats) tidyHuman(p *game.Player) int { return t.chore(p, tocBitsTidyHuman) }
func (t *tailOfTwoCats) garden(p *game.Player) int    { return t.chore(p, tocBitsGarden) }

func (t *tailOfTwoCats) hatType(p *game.Player) int {
	if p81Attr(p, tocHatAttr) == tocHatNurse {
		return tocHatNurse
	}
	return tocHatDoctor
}

func (t *tailOfTwoCats) catFollower(p *game.Player) *game.NPC {
	if t.rt == nil || t.rt.npcsFunc == nil || p == nil {
		return nil
	}
	for _, npc := range t.rt.npcsFunc() {
		if npc != nil && npc.Owner() == p && tocCatNPCs[npc.ContentID()] {
			return npc
		}
	}
	return nil
}

func (t *tailOfTwoCats) ownsCat(p *game.Player) bool {
	if t.catFollower(p) != nil {
		return true
	}
	for _, id := range tocCatItems {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func tocWearingCatspeak(p *game.Player) bool {
	return p != nil && p.Equipment() != nil &&
		tocCatspeakItems[p.Equipment().ItemAt(game.AmuletSlot).ID()]
}

func tocHasCatspeak(p *game.Player) bool {
	return p81Has(p, tocCatspeakItem, 1) ||
		(p != nil && p.Equipment() != nil &&
			p.Equipment().ItemAt(game.AmuletSlot).ID() == tocCatspeakItem)
}

func tocHasHat(p *game.Player) bool {
	if p != nil && p.Equipment() != nil {
		head := p.Equipment().ItemAt(game.HeadSlot).ID()
		if head == tocDoctorsHatItem || head == tocNurseHatItem {
			return true
		}
	}
	return p81Has(p, tocDoctorsHatItem, 1) || p81Has(p, tocNurseHatItem, 1)
}

func tocCanCure(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	eq := p.Equipment()
	head := eq.ItemAt(game.HeadSlot).ID()
	vial := false
	for id := range tocVialItems {
		vial = vial || p81Has(p, id, 1)
	}
	return (head == tocDoctorsHatItem || head == tocNurseHatItem) &&
		tocRobeTopItems[eq.ItemAt(game.BodySlot).ID()] &&
		tocRobeLegItems[eq.ItemAt(game.LegSlot).ID()] &&
		eq.ItemAt(game.WeaponSlot).ID() <= 0 &&
		eq.ItemAt(game.ShieldSlot).ID() <= 0 && vial
}

func (t *tailOfTwoCats) choresDone(p *game.Player) bool {
	return t.tidyHouse(p) == 1 && t.warm(p) == 2 && t.feed(p) == 4 &&
		t.tidyHuman(p) == 8 && t.garden(p) == 8
}

func (t *tailOfTwoCats) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(tocVarbitTidyHouse, t.tidyHouse(p))
	sender.SendVarbit(tocVarbitWarm, t.warm(p))
	sender.SendVarbit(tocVarbitFeed, t.feed(p))
	sender.SendVarbit(tocVarbitTidyHuman, t.tidyHuman(p))
	sender.SendVarbit(tocVarbitGarden, t.garden(p))
	stage := t.stage(p)
	bobHidden, neite := 0, 0
	if stage >= tocStageChores && stage < tocStageCured {
		bobHidden = 1
	}
	if stage >= tocStageCured {
		neite = 1
	}
	sender.SendVarbit(tocVarbitBobHidden, bobHidden)
	sender.SendVarbit(tocVarbitNeiteSeen, neite)
}

func (t *tailOfTwoCats) finishChore(p *game.Player) {
	if t.stage(p) != tocStageChores || !t.choresDone(p) {
		return
	}
	t.quest.SetStage(p, tocStageChoresOK)
	if cat := t.catFollower(p); cat != nil {
		t.rt.startTranscript(p, cat.ContentID(), tocPage,
			"unferth-s-chores-after-finishing-the-chores", cat)
		return
	}
	p.SendMessage("Well done, that's all the chores finished!")
	p.SendMessage("Let's talk to Unferth to see if there's anything else we can do.")
}

func (t *tailOfTwoCats) patchGrowAt(p *game.Player) int64 {
	return int64(attrInt(p.GetAttribute(tocPatchAttr)))
}

func (t *tailOfTwoCats) growPotatoes(p *game.Player) bool {
	growAt := t.patchGrowAt(p)
	if t.stage(p) != tocStageChores || t.garden(p) >= 8 ||
		growAt <= 0 || time.Now().UnixMilli() < growAt {
		return false
	}
	t.setChore(p, tocBitsGarden, 8)
	p.SetAttribute(tocPatchAttr, int64(0))
	return true
}

func (t *tailOfTwoCats) finishPotatoes(p *game.Player) {
	if t.stage(p) != tocStageChores || t.garden(p) >= 8 {
		return
	}
	t.setChore(p, tocBitsGarden, 8)
	p.SetAttribute(tocPatchAttr, int64(0))
	if t.choresDone(p) {
		t.finishChore(p)
		return
	}
	t.rt.startTranscript(p, tocUnferthNPC, tocPage,
		"unferth-s-chores-tending-the-garden", nil)
}

func (t *tailOfTwoCats) refreshPatch(p *game.Player) {
	if growAt := t.patchGrowAt(p); growAt > 0 && time.Now().UnixMilli() >= growAt {
		t.finishPotatoes(p)
	}
}

// ---- variant selection ----

func (t *tailOfTwoCats) canReclaimMouseToy(p *game.Player) bool {
	return t.quest.IsComplete(p) && tocWearingCatspeak(p) &&
		!tocOwns(p, tocMouseToyItem) && !tocOwns(p, tocPresentItem) &&
		!k132aQuestComplete(t.rt, p, "dragon_slayer_ii")
}

func (t *tailOfTwoCats) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, stage := ctx.Player, t.stage(ctx.Player)
	switch {
	case tocUnferthNPCs[ctx.NpcID]:
		switch {
		case stage >= tocStageComplete:
			return nil
		case stage >= tocStageBobBack:
			return p81Variant(tocPage, "back-to-bob-returning-to-unferth")
		case stage >= tocStageCured:
			return p81Variant(tocPage, "medical-emergency-talking-to-unferth-after-curing-him")
		case stage >= tocStageApoth:
			return p81Variant(tocPage, "medical-emergency-returning-to-unferth")
		case stage >= tocStageMedical:
			return p81Variant(tocPage, "medical-emergency-talking-to-unferth-again")
		case stage >= tocStageChoresOK:
			t.quest.SetStage(p, tocStageMedical)
			return p81Variant(tocPage, "medical-emergency")
		case stage >= tocStageChores:
			return p81Variant(tocPage, "unferth-s-chores")
		case stage >= tocStageEnchanted:
			return p81Variant(tocPage, "returning-to-bob-talking-to-unferth")
		case stage >= tocStageStarted:
			return p81Variant(tocPage, "starting-out-talking-to-unferth-again")
		default:
			return p81Variant(tocPage, "starting-out")
		}
	case ctx.NpcID == tocBobNPC:
		if t.canReclaimMouseToy(p) {
			return p81Variant("Bob (cat)", tocBobReclaimVar)
		}
		switch stage {
		case tocStageEnchanted:
			t.quest.SetStage(p, tocStageFoundBob)
			return p81Variant(tocPage, "finding-bob")
		case tocStageFoundBob, tocStageGertrude:
			return p81Variant(tocPage, "finding-bob-talking-to-bob-again")
		case tocStageReldo:
			t.quest.SetStage(p, tocStageToldBob)
			return p81Variant(tocPage, "returning-to-bob")
		case tocStageToldBob:
			return p81Variant(tocPage, "returning-to-bob-talking-to-bob-again")
		case tocStageCured:
			return p81Variant(tocPage, "back-to-bob")
		}
		return nil
	case tocCatNPCs[ctx.NpcID]:
		switch stage {
		case tocStageChores:
			return p81Variant(tocPage, "unferth-s-chores-talking-to-your-cat-about-chores")
		case tocStageChoresOK:
			return p81Variant(tocPage, "unferth-s-chores-talking-to-your-cat-after-finishing-the-chores")
		}
		return nil
	case ctx.NpcID == tocHildNPC:
		if stage >= tocStageEnchanted && !tocOwns(p, tocCatspeakEItem) {
			return p81Variant("Hild", tocHildReclaimVar)
		}
		if stage != tocStageStarted {
			return nil
		}
		if t.flags(p)&tocFlagHildMet != 0 {
			return p81Variant(tocPage, "starting-out-talking-to-hild-again-before-enchanting-the-amulet")
		}
		p.SetAttribute(tocFlagsAttr, t.flags(p)|tocFlagHildMet)
		return p81Variant(tocPage, "starting-out-talking-to-hild")
	case tocReldoNPCs[ctx.NpcID]:
		switch stage {
		case tocStageGertrude:
			return p81Variant(tocPage, "finding-bob-talking-to-reldo")
		case tocStageReldo:
			return p81Variant(tocPage, "finding-bob-talking-to-reldo-again")
		}
		return nil
	case tocSphinxNPCs[ctx.NpcID]:
		if stage == tocStageChores {
			return p81Variant(tocPage, "returning-to-bob-talking-to-the-sphinx-again")
		}
		return nil
	case ctx.NpcID == tocApothecaryNPC:
		if stage == tocStageMedical {
			return p81Variant(tocPage, "medical-emergency-talking-to-the-apothecary")
		}
		if stage >= tocStageApoth && stage < tocStageComplete {
			return p81Variant(tocPage, "medical-emergency-talking-to-the-apothecary-again")
		}
		return nil
	}
	return nil
}

// ---- conditions ----

func (t *tailOfTwoCats) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	questNPC := tocUnferthNPCs[event.NpcID] || event.NpcID == tocBobNPC ||
		tocGertrudeNPCs[event.NpcID] || tocReldoNPCs[event.NpcID] ||
		tocSphinxNPCs[event.NpcID] || tocCatNPCs[event.NpcID] ||
		event.NpcID == tocHildNPC || event.NpcID == tocApothecaryNPC
	if !questNPC {
		return nil
	}
	text := strings.ToLower(event.Text)
	if tocSphinxNPCs[event.NpcID] {
		switch {
		case strings.Contains(text, "lost the amulet of catspeak"):
			hasAny := p81Has(p, tocCatspeakItem, 1) ||
				p81Has(p, tocCatspeakEItem, 1) || tocWearingCatspeak(p)
			return p81Answer(k132aQuestComplete(t.rt, p, tocPrereqKey) &&
				t.catFollower(p) != nil && !hasAny)
		case strings.Contains(text, "catspeak amulet is not worn"):
			return p81Answer(!tocWearingCatspeak(p))
		case strings.Contains(text, "catspeak amulet is worn"):
			return p81Answer(tocWearingCatspeak(p))
		}
	}
	answer := func(v bool) *bool { return p81Answer(v) }
	switch event.StepID {
	case "pZkgC1":
		return answer(!k132aQuestComplete(t.rt, p, tocPrereqKey))
	case "1FzJGG":
		return answer(!t.ownsCat(p))
	case "iSyLD_":
		return answer(t.ownsCat(p) && t.catFollower(p) == nil)
	case "rTGaaG":
		return answer(t.catFollower(p) != nil)
	case "eCOJsV", "a0xGzc", "KTrsmr", "FI_EF6", "3O6jMh", "g3oo3a", "Pxl8kI":
		return answer(!tocWearingCatspeak(p))
	case "r6MLd6", "9UWr3v", "HJ1dcX", "OF_n39", "hauDHC", "5k3DLO",
		"qRIP23", "Nblcpl", "Bl6-CX":
		return answer(tocWearingCatspeak(p))
	case "RL5b-i", "jJvdhF", "lFgOmg":
		return answer(!p81Has(p, tocDeathRuneItem, 5))
	case "ocyd9v":
		return answer(p81Has(p, tocDeathRuneItem, 5) && !tocHasCatspeak(p))
	case "WFnYdQ", "dGGdBa":
		return answer(p81Has(p, tocDeathRuneItem, 5) && tocHasCatspeak(p))
	case "JrXnu4":
		return answer(p.Inventory() != nil && p.Inventory().IsFull())
	case "z6MmKU":
		return answer(false)
	case "jTyME6":
		return answer(t.tidyHouse(p) == 0)
	case "Sv7Ppp":
		return answer(t.tidyHouse(p) == 1)
	case "vTkT3S":
		return answer(t.warm(p) < 2)
	case "kuYsv_":
		return answer(t.warm(p) == 2)
	case "IOpYt3":
		return answer(t.feed(p) < 4)
	case "fMIuT7":
		return answer(t.feed(p) == 4)
	case "uNwQjO":
		return answer(t.tidyHuman(p) < 8)
	case "7fh1wM":
		return answer(t.tidyHuman(p) == 8)
	case "o5X9o-":
		return answer(t.garden(p) < 3)
	case "zb5Jl9":
		return answer(t.garden(p) >= 3 && t.garden(p) < 8)
	case "5Kme2w", "VnYEs9":
		return answer(t.garden(p) == 8)
	case "J-EJxI":
		return answer(true)
	case "28so23":
		return answer(!p81Has(p, tocRecipeItem, 1) && p81FreeSlots(p) > 0)
	case "tXALht":
		return answer(!p81Has(p, tocRecipeItem, 1) && p81FreeSlots(p) <= 0)
	case "QNUt0l":
		return answer(p81Has(p, tocRecipeItem, 1))
	case "EVHMj3":
		return answer(t.stage(p) < tocStageChores)
	case "FxZYRO":
		return answer(t.stage(p) >= tocStageChores && t.feed(p) <= 1)
	case "2ClYvM":
		return answer(t.feed(p) == 3)
	case "9WfTK9":
		return answer(t.feed(p) == 4)
	case "jZyrKO", "qTxDW1":
		return answer(t.hatType(p) != tocHatNurse)
	case "FgxNOb", "M253qm":
		return answer(t.hatType(p) == tocHatNurse)
	case "Tdu3b3":
		return answer(t.stage(p) >= tocStageApoth && !tocHasHat(p))
	case "y21iOQ":
		return answer(!tocCanCure(p))
	case "De2r23":
		return answer(tocCanCure(p))
	}
	return nil
}

// ---- dialogue events ----

func (t *tailOfTwoCats) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != tocStartHook ||
		!tocUnferthNPCs[event.NPCID] {
		return
	}
	if t.stage(event.Player) == 0 {
		t.quest.SetStage(event.Player, tocStageStarted)
	}
}

func (t *tailOfTwoCats) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	stage := t.stage(event.Player)
	switch {
	case tocGertrudeNPCs[event.NPCID] &&
		event.Option == "Ask about Bob's parents." && stage == tocStageFoundBob:
		t.quest.SetStage(event.Player, tocStageGertrude)
	case tocReldoNPCs[event.NPCID] &&
		event.Option == "I have a cat related question." && stage == tocStageGertrude:
		t.quest.SetStage(event.Player, tocStageReldo)
	}
}

func tocCanReceiveEnchanted(p *game.Player) bool {
	return p81FreeSlots(p) > 0 || p81Has(p, tocCatspeakItem, 1) ||
		(p.Inventory() != nil && p.Inventory().GetAmount(tocDeathRuneItem) == 5)
}

func (t *tailOfTwoCats) grantEnchantedAmulet(p *game.Player) bool {
	if tocOwns(p, tocCatspeakEItem) || !p81Has(p, tocDeathRuneItem, 5) ||
		!tocHasCatspeak(p) || !tocCanReceiveEnchanted(p) {
		return false
	}
	p81Delete(p, tocDeathRuneItem, 5)
	if p81Has(p, tocCatspeakItem, 1) {
		p81Delete(p, tocCatspeakItem, 1)
	} else if p.Equipment() != nil {
		p.Equipment().DeleteNumber(tocCatspeakItem, 1)
	}
	if !p81Has(p, tocCatspeakEItem, 1) {
		giveReward(p, tocCatspeakEItem, 1)
	}
	if !p81Has(p, tocCatspeakEItem, 1) {
		return false
	}
	if t.stage(p) < tocStageEnchanted {
		t.quest.SetStage(p, tocStageEnchanted)
	}
	return true
}

func (t *tailOfTwoCats) startChores(p *game.Player) {
	tocGive(p, tocChoresItem)
	if t.feed(p) < 1 {
		t.setChore(p, tocBitsFeed, 1)
	}
	if t.tidyHuman(p) < 4 {
		t.setChore(p, tocBitsTidyHuman, 4)
	}
	if t.stage(p) < tocStageChores {
		t.quest.SetStage(p, tocStageChores)
	}
	t.syncVarbits(p)
}

func (t *tailOfTwoCats) giveHat(p *game.Player, hat int) {
	p.SetAttribute(tocHatAttr, hat)
	item := tocDoctorsHatItem
	if hat == tocHatNurse {
		item = tocNurseHatItem
	}
	if !p81Has(p, item, 1) {
		tocGive(p, item)
	}
	if t.stage(p) < tocStageApoth {
		t.quest.SetStage(p, tocStageApoth)
	}
}

func (t *tailOfTwoCats) cureUnferth(p *game.Player) {
	for id := range tocVialItems {
		if p81Has(p, id, 1) {
			p81Delete(p, id, 1)
			break
		}
	}
	if t.stage(p) < tocStageCured {
		t.quest.SetStage(p, tocStageCured)
	}
	t.syncVarbits(p)
}

func (t *tailOfTwoCats) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == "GPZQex" && event.NPCID == tocHildNPC &&
		t.stage(p) >= tocStageEnchanted {
		event.Handled = true
		if !t.grantEnchantedAmulet(p) {
			p.SendMessage("You need the amulet, five death runes and room for the enchanted amulet.")
		}
		return
	}
	if event.Kind == "message" {
		if clean, ok := tocCleanMessages[event.StepID]; ok {
			event.Handled = true
			p.SendMessage(clean)
		}
		switch event.StepID {
		case "vA_xBM":
			event.Handled = true
			if tocGive(p, tocCatspeakItem) {
				text := event.Text
				if text == "" {
					text = "The Sphinx hands you an amulet of catspeak."
				}
				p.SendMessage(text)
			} else {
				p.SendMessage("You need an open inventory slot before the Sphinx can give you an amulet.")
			}
		case "4OiD70":
			if !p81Has(p, tocDeathRuneItem, 5) || !tocHasCatspeak(p) ||
				!tocCanReceiveEnchanted(p) {
				event.Handled = true
				p.SendMessage("I need an open inventory slot before Hild can enchant the amulet.")
			}
		case "XfUKZ6":
			if !t.grantEnchantedAmulet(p) {
				event.Handled = true
			}
		case "5-sEgA", "_Fpj9r":
			t.startChores(p)
		case "oU28T9":
			tocGive(p, tocRecipeItem)
		case "nlTu2_", "Va-d-n":
			t.giveHat(p, tocHatDoctor)
		case "hPJgTu", "UUtW8M":
			t.giveHat(p, tocHatNurse)
		case "Ijadj5":
			t.cureUnferth(p)
		}
		return
	}
	switch event.StepID {
	case "OxgFrB":
		event.Handled = true
		p81Move(p, tocBurthorpeTile)
	case "EmFpdJ":
		event.Handled = true
		p.SendMessage(event.Text)
		p81Move(p, tocBurthorpeTile)
		if t.stage(p) < tocStageBobBack {
			t.quest.SetStage(p, tocStageBobBack)
			t.syncVarbits(p)
		}
	case "-5euge":
		event.Handled = true
		event.End = true
		if !t.quest.IsComplete(p) {
			t.quest.Complete(p, CompleteOptions{})
		}
	default:
		if tocCutsceneActions[event.StepID] {
			event.Handled = true
			p.SendMessage(event.Text)
		}
	}
}

func (t *tailOfTwoCats) handleReclaimLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil || event.NPCID != tocBobNPC ||
		event.Text != "You're welcome!" {
		return
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page != "Bob (cat)" {
			continue
		}
		for _, variant := range page.Variants {
			onPage = onPage || variant == tocBobReclaimVar
		}
	}
	if !onPage {
		return
	}
	p := event.Player
	event.After = func() {
		if t.canReclaimMouseToy(p) && !tocGive(p, tocMouseToyItem) {
			p.SendMessage("You need an open inventory slot before Bob can give you a mouse toy.")
		}
	}
}

// ---- cutscene splicing ----

func tocCloneSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	if steps == nil {
		return nil
	}
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		out[i].Steps = tocCloneSteps(step.Steps)
		if step.Options != nil {
			options := make([]definition.DialogueOptionStep, len(step.Options))
			for j, option := range step.Options {
				options[j] = option
				options[j].Steps = tocCloneSteps(option.Steps)
			}
			out[i].Options = options
		}
	}
	return out
}

func (t *tailOfTwoCats) variantSteps(name string) []definition.DialogueStep {
	if record := t.rt.transcriptRecord(tocPage); record != nil {
		return record.Variants[name]
	}
	return nil
}

func tocSummarySteps(cutscene []definition.DialogueStep) []definition.DialogueStep {
	start := 0
	for i, step := range cutscene {
		if strings.Contains(step.Text, "no longer under my influence") {
			start = i
			break
		}
	}
	clone := tocCloneSteps(cutscene[start:])
	var strip func([]definition.DialogueStep)
	strip = func(list []definition.DialogueStep) {
		for i := range list {
			kept := list[i].Options[:0]
			for _, option := range list[i].Options {
				if !strings.HasPrefix(strings.ToLower(option.Text), "yes, teleport") {
					kept = append(kept, option)
				}
			}
			list[i].Options = kept
			strip(list[i].Steps)
			for j := range list[i].Options {
				strip(list[i].Options[j].Steps)
			}
		}
	}
	strip(clone)
	return clone
}

func (t *tailOfTwoCats) selectSphinxOptions(steps []definition.DialogueStep) []definition.DialogueStep {
	clone := tocCloneSteps(steps)
	cutscene := t.variantSteps("returning-to-bob-cutscene")
	summary := tocSummarySteps(cutscene)
	var apply func([]definition.DialogueStep)
	apply = func(list []definition.DialogueStep) {
		for i := range list {
			for j := range list[i].Options {
				text := strings.ToLower(list[i].Options[j].Text)
				switch {
				case strings.HasPrefix(text, "view the cutscene"):
					list[i].Options[j].Steps = tocCloneSteps(cutscene)
				case strings.HasPrefix(text, "skip cutscene"):
					list[i].Options[j].Steps = tocCloneSteps(summary)
				}
				apply(list[i].Options[j].Steps)
			}
			apply(list[i].Steps)
		}
	}
	apply(clone)
	return clone
}

func tocSelectLostHat(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type == "condition" && step.ID == "Tdu3b3" {
			return step.Steps
		}
	}
	return steps
}

// ---- Talk-to interceptions ----

func (t *tailOfTwoCats) talkToGertrude(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tocGertrudeNPCs[event.NpcID] {
		return false
	}
	switch t.stage(event.Player) {
	case tocStageFoundBob:
		event.Handled = true
		t.rt.startTranscript(event.Player, event.NpcID, tocPage,
			"finding-bob-talking-to-gertrude", event.NPC)
		return true
	case tocStageGertrude:
		event.Handled = true
		t.rt.startTranscript(event.Player, event.NpcID, tocPage,
			"finding-bob-talking-to-gertrude-again", event.NPC)
		return true
	}
	return false
}

func (t *tailOfTwoCats) talkToSphinx(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !tocSphinxNPCs[event.NpcID] ||
		t.stage(event.Player) != tocStageToldBob {
		return false
	}
	event.Handled = true
	t.rt.startTranscriptSelect(event.Player, event.NpcID, tocPage,
		"returning-to-bob-talking-to-the-sphinx", event.NPC, t.selectSphinxOptions)
	return true
}

func (t *tailOfTwoCats) talkToApothecary(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != tocApothecaryNPC ||
		t.stage(event.Player) < tocStageApoth || tocHasHat(event.Player) {
		return false
	}
	event.Handled = true
	t.rt.startTranscriptSelect(event.Player, tocApothecaryNPC, tocPage,
		"medical-emergency-talking-to-the-apothecary-again", event.NPC,
		tocSelectLostHat)
	return true
}

// ---- objects and items ----

func (t *tailOfTwoCats) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case tocBedObject:
		event.Handled = true
		t.refreshPatch(p)
		if t.stage(p) < tocStageChores {
			t.rt.startTranscript(p, tocUnferthNPC, tocPage,
				"unferth-s-chores-tidying-the-house", nil)
			return
		}
		if t.tidyHouse(p) == 1 {
			return
		}
		t.setChore(p, tocBitsTidyHouse, 1)
		t.finishChore(p)
	case tocTableObject:
		event.Handled = true
		t.rt.startTranscript(p, tocUnferthNPC, tocPage,
			"unferth-s-chores-feeding-the-human-table", nil)
	case tocBookcaseObject:
		event.Handled = true
		t.rt.startTranscript(p, tocUnferthNPC, tocPage,
			"unferth-s-chores-feeding-the-human-bookshelf", nil)
	}
}

func (t *tailOfTwoCats) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.ObjectID {
	case tocPatchObject:
		t.refreshPatch(p)
		if t.stage(p) != tocStageChores {
			return
		}
		if tocRakeItems[event.ItemID] {
			event.Handled = true
			if t.garden(p) < 3 {
				t.setChore(p, tocBitsGarden, 3)
			}
			return
		}
		if event.ItemID != tocPotatoSeedItem {
			return
		}
		event.Handled = true
		if t.garden(p) != 3 {
			return
		}
		dibber := false
		for id := range tocDibberItems {
			dibber = dibber || p81Has(p, id, 1)
		}
		if !dibber {
			p.SendMessage("You need a seed dibber to plant the seeds.")
			return
		}
		if !p81Has(p, tocPotatoSeedItem, 4) {
			p.SendMessage("You need four potato seeds to plant in this patch.")
			return
		}
		p81Delete(p, tocPotatoSeedItem, 4)
		t.setChore(p, tocBitsGarden, 4)
		p.SetAttribute(tocPatchAttr, time.Now().UnixMilli()+tocPatchGrowthMS)
	case tocFireplaceObject:
		if t.stage(p) != tocStageChores {
			return
		}
		if event.ItemID == tocTinderboxItem {
			event.Handled = true
			switch t.warm(p) {
			case 1:
				t.setChore(p, tocBitsWarm, 2)
				t.finishChore(p)
			case 0:
				p.SendMessage("You'll need to put some logs in the fireplace first.")
			}
			return
		}
		if !tocLogsPattern.MatchString(p.ItemName(event.ItemID)) {
			return
		}
		event.Handled = true
		if t.warm(p) != 0 {
			return
		}
		p81Delete(p, event.ItemID, 1)
		t.setChore(p, tocBitsWarm, 1)
	case tocTableObject:
		cake, milk := tocCakeItems[event.ItemID], tocMilkItems[event.ItemID]
		if (!cake && !milk) || t.stage(p) != tocStageChores {
			return
		}
		event.Handled = true
		if cake {
			if t.feed(p) >= 3 {
				return
			}
			p81Delete(p, event.ItemID, 1)
			if t.feed(p) == 2 {
				t.setChore(p, tocBitsFeed, 4)
			} else {
				t.setChore(p, tocBitsFeed, 3)
			}
		} else {
			if t.feed(p) == 0 || t.feed(p) == 2 || t.feed(p) == 4 {
				return
			}
			p81Delete(p, event.ItemID, 1)
			if t.feed(p) == 3 {
				t.setChore(p, tocBitsFeed, 4)
			} else {
				t.setChore(p, tocBitsFeed, 2)
			}
		}
		t.finishChore(p)
	}
}

func (t *tailOfTwoCats) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		!tocUnferthNPCs[event.NpcID] || !tocShearsItems[event.ItemID] {
		return
	}
	p := event.Player
	if t.stage(p) != tocStageChores || t.tidyHuman(p) >= 8 {
		return
	}
	event.Handled = true
	t.setChore(p, tocBitsTidyHuman, 8)
	t.finishChore(p)
}

func (t *tailOfTwoCats) openPresent(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tocPresentItem {
		return false
	}
	p := event.Player
	if p81FreeSlots(p)+1 < 3 {
		p.SendMessage("You need more inventory space to open the present.")
		return true
	}
	p81Delete(p, tocPresentItem, 1)
	p81Give(p, tocAntiqueLampItem, 2)
	p81Give(p, tocMouseToyItem, 1)
	return true
}

func (t *tailOfTwoCats) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != tocAntiqueLampItem {
		return false
	}
	p := event.Player
	request := &tocLampRequest{item: p.Inventory().Get(event.Slot), slot: event.Slot}
	t.mu.Lock()
	t.lampPending[p] = request
	t.mu.Unlock()
	t.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: 30,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, statName string) *string {
			return t.confirmLamp(p, request, skill, statName)
		},
	})
	return true
}

func (t *tailOfTwoCats) confirmLamp(p *game.Player, request *tocLampRequest, skill int, statName string) *string {
	t.mu.Lock()
	pending := t.lampPending[p]
	if pending == request {
		delete(t.lampPending, p)
	}
	t.mu.Unlock()
	held := p.Inventory().Get(request.slot)
	if pending != request || held.ID() != request.item.ID() ||
		held.Amount() != request.item.Amount() {
		return nil
	}
	before := p.Skills().Experience(skill)
	p.Skills().AddExperienceWithMultipliers(skill, tocLampXP, true)
	if p.Skills().Experience(skill) == before {
		return nil
	}
	p.Inventory().DeleteAtSlot(request.slot, 1, true)
	name := statName
	if name == "" {
		name = game.SkillName(skill)
	}
	text := "You have been awarded " + strconv.Itoa(tocLampXP) + " " + name + " XP!"
	return &text
}

// ---- growth / login ----

func (t *tailOfTwoCats) handleAdvanceTime(payload any) {
	var p *game.Player
	var ms int64
	var mark func()
	if request, ok := payload.(map[string]any); ok {
		p, _ = request["player"].(*game.Player)
		ms = int64(attrInt(request["ms"]))
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			value = value.Elem()
		}
		if value.Kind() == reflect.Struct {
			if field := value.FieldByName("Player"); field.IsValid() {
				p, _ = field.Interface().(*game.Player)
			}
			if field := value.FieldByName("Ms"); field.IsValid() {
				ms = int64(attrInt(field.Interface()))
			}
			if field := value.FieldByName("HandledBy"); field.IsValid() && field.CanAddr() {
				if slice, ok := field.Addr().Interface().(*[]string); ok && slice != nil {
					mark = func() { *slice = append(*slice, "TailOfTwoCats") }
				}
			}
		}
	}
	if p == nil || ms <= 0 {
		return
	}
	growAt := t.patchGrowAt(p)
	if growAt <= 0 {
		return
	}
	next := growAt - ms
	if next < 0 {
		next = 0
	}
	p.SetAttribute(tocPatchAttr, next)
	if next <= time.Now().UnixMilli() {
		t.finishPotatoes(p)
	}
	if mark != nil {
		mark()
	}
}

func (t *tailOfTwoCats) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	t.rt.refreshQuestList(p, false)
	if t.growPotatoes(p) {
		p.SendMessage("Perhaps I should have a look and see if Unferth's potatoes have grown...")
		if t.stage(p) == tocStageChores && t.choresDone(p) {
			t.quest.SetStage(p, tocStageChoresOK)
		}
	}
}

// ---- journal ----

func (t *tailOfTwoCats) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= tocStageComplete:
		return []string{
			"<str>Unferth asked me to find his missing cat Bob.</str>",
			"<str>With Hild's help and an enchanted catspeak amulet I</str>",
			"<str>tracked Bob down, and the Sphinx proved he was once</str>",
			"<str>Robert the Strong. I looked after Unferth, cured his</str>",
			"<str>imaginary illness, and Bob came home with Neite.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= tocStageBobBack:
		return []string{
			"<str>Bob and Neite went on holiday while I looked after</str>",
			"<str>Unferth and cured his imaginary illness.</str>",
			"",
			"Bob should be back now; I should speak to <col=800000>Unferth</col>.",
		}
	case stage >= tocStageCured:
		return []string{
			"<str>Bob and Neite went on holiday while I looked after</str>",
			"<str>Unferth. I disguised as a doctor and 'cured' him.</str>",
			"",
			"My cat says <col=800000>Bob</col> should be back by now.",
		}
	case stage >= tocStageApoth:
		return []string{
			"<str>Bob and Neite went on holiday while I looked after</str>",
			"<str>Unferth. He thinks he is ill, so the Apothecary in</str>",
			"<str>Varrock told me to dress as a doctor or nurse and</str>",
			"<str>give him a vial of water.</str>",
			"",
			"I should visit <col=800000>Unferth</col> in white robes, wearing a hat",
			"and with a vial of water.",
		}
	case stage >= tocStageMedical:
		return []string{
			"<str>Bob and Neite went on holiday while I looked after</str>",
			"<str>Unferth.</str>",
			"",
			"Unferth says he is ill; I should fetch the",
			"<col=800000>Apothecary</col> from Varrock.",
		}
	case stage >= tocStageChoresOK:
		return []string{
			"<str>Bob and Neite went on holiday while I looked after</str>",
			"<str>Unferth, and I have finished his list of chores.</str>",
			"",
			"I should speak to <col=800000>Unferth</col>.",
		}
	case stage >= tocStageChores:
		line := func(undone, done string, isDone bool) string {
			if isDone {
				return "<str>" + done + "</str>"
			}
			return "I still need to " + undone + "."
		}
		return []string{
			"<str>Bob asked me to look after Unferth while he and</str>",
			"<str>Neite are away, and gave me a list of chores.</str>",
			"",
			line("<col=800000>tidy the house</col>", "I have tidied the house", t.tidyHouse(p) == 1),
			line("<col=800000>warm the human</col>", "I have warmed the human", t.warm(p) == 2),
			line("<col=800000>feed the human</col>", "I have fed the human", t.feed(p) == 4),
			line("<col=800000>tidy the human</col>", "I have tidied the human", t.tidyHuman(p) == 8),
			line("<col=800000>tend the garden</col>", "I have tended the garden", t.garden(p) == 8),
		}
	case stage >= tocStageToldBob:
		return []string{
			"<str>Bob has no memory of his parents, but my cat thinks</str>",
			"<str>he may be Robert the Strong.</str>",
			"",
			"The <col=800000>Sphinx</col> in Sophanem may be able to unlock Bob's",
			"memories.",
		}
	case stage >= tocStageReldo:
		return []string{
			"<str>Reldo told me the legend of Robert the Strong and</str>",
			"<str>the dragonkin. My cat thinks Bob is Robert.</str>",
			"",
			"I should tell <col=800000>Bob</col> what we have learned.",
		}
	case stage >= tocStageGertrude:
		return []string{
			"<str>Gertrude found Bob as a kitten but knows nothing of</str>",
			"<str>his parents; my cat thinks he may be Robert the Strong.</str>",
			"",
			"<col=800000>Reldo</col> in the Varrock Palace library may know more.",
		}
	case stage >= tocStageFoundBob:
		return []string{
			"<str>I found Bob. He is in love with Neite and knows</str>",
			"<str>nothing of his parents; Gertrude looked after him</str>",
			"<str>as a kitten.</str>",
			"",
			"I should ask <col=800000>Gertrude</col> about Bob's parents.",
		}
	case stage >= tocStageEnchanted:
		return []string{
			"<str>Unferth asked me to find his missing cat Bob.</str>",
			"<str>Hild enchanted my catspeak amulet for five death runes</str>",
			"<str>so that I can locate Bob.</str>",
			"",
			"I should use the <col=800000>catspeak amulet(e)</col> to find Bob.",
		}
	case stage >= tocStageStarted:
		return []string{
			"<str>Unferth's cat Bob is missing, and he asked me to help.</str>",
			"",
			"His friend <col=800000>Hild</col>, just up the road, may be able to",
			"locate Bob.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Unferth</col> in his",
		"house in Burthorpe.",
		"",
		"I must have a cat with me and wear my catspeak amulet.",
		"Requirements: <col=800000>Icthlarin's Little Helper</col>.",
	}
}

func registerTailOfTwoCats(rt *runtime, api *plugins.Api) *tailOfTwoCats {
	t := &tailOfTwoCats{rt: rt, api: api, lampPending: map[*game.Player]*tocLampRequest{}}
	api.PersistAttribute(tocFlagsAttr, 0)
	api.PersistAttribute(tocChoresAttr, 0)
	api.PersistAttribute(tocHatAttr, 0)
	api.PersistAttribute(tocPatchAttr, int64(0))
	present := tocPresentItem
	t.quest = rt.registerQuest(api, QuestDef{
		Key: "a_tail_of_two_cats", Name: tocPage,
		VarpID: tocVarp, HasVarp: true,
		VarbitID: tocVarbitQuest, HasVarbit: true,
		VarbitValue:     tocWire,
		StartedValue:    intPtr(tocStageStarted),
		CompletionValue: intPtr(tocStageComplete),
		QuestPoints:     2,
		RewardItemID:    &present,
		RewardItemLabel: "A present",
		OtherRewards:    []string{"A Doctor's hat or Nurse hat"},
		BuildJournal:    t.buildJournal,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", t.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnCustomEvent("npc-dialogue:line", t.handleReclaimLine)
	api.OnCustomEvent("agent:advance-time", t.handleAdvanceTime)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			t.syncVarbits(p)
		}
	})
	api.OnPlayerLogin(t.handleLogin)
	api.OnNpcInteraction("Gertrude", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkToGertrude,
	})
	api.OnNpcInteraction("Sphinx", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkToSphinx,
	})
	api.OnNpcInteraction("Apothecary", map[string]plugins.NpcInteractionHandler{
		"Talk-to": t.talkToApothecary,
	})
	api.OnObjectInteraction(t.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(t.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(t.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Present", map[string]plugins.ItemActionHandler{
		"Open": t.openPresent,
	}, nil)
	api.OnItemActionNamed("Antique lamp", map[string]plugins.ItemActionHandler{
		"Rub": t.rubLamp,
	}, nil)
	return t
}
