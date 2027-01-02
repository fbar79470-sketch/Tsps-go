package quests

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Ides of Milk (IdesOfMilk.Quest.js, 1,081 lines,
// plus ides-of-milk/CowbellAmulet.Quest.js, 128). Words
// come from npc-dialogues.json; this file supplies the
// Cassius/Gillie/Seth/Duke variant selectors and the
// step-id condition answers, the start hook and combat-15
// menu warning, the milestone lines, the book/samples/
// amulet/lamp transcript actions, Seth's shelves and the
// group-392 book (pages transcribed from
// data/ides-of-milk-book.json), drinking both samples
// (cough + 1 damage, Gillie proximity), the bull gate
// (door:toggle + object), the private cow-field arena
// with its actionless gates, Brutus' combat-method
// provider (melee cap, charge/stomp specials, Demonic
// Brutus via abyssal potato), kill counting/personal
// best, quest-loot suppression, the magic lamp through
// xpreward:open, login stage-schema migration and
// varbits, and the cowbell amulet (ring/charge/check/
// uncharge/teleport, air-rune charges in item meta).
//
// Named gaps: Go has no Ironman mode (the ironman
// condition answers false, as playerdeath.go records), no
// combat-XP-multiplier NPC seam (setCombatXpMultiplier(2)
// has no Go form), no RegionManager clipping seam in the
// quests package (the charge destination keeps its
// boundary check; the wall-mask check is unported), no
// per-player LOC_ADD_CHANGE send (the arena gates
// register in the private area and the standing gates
// restore through door:state on leave; the Shield/
// Ernest precedent), no NPC exact-move glide (the charge
// lands with SetLocation + placement suppression), no
// custom TeleportType animation/graphic (the cowbell
// teleport rides game.Teleport with the normal type and
// plays the amulet animation/graphic itself), and no
// world process-cycle seam (fight duration is measured
// on a monotonic clock in 600ms ticks). Boss kill-count
// spam filtering (BossKillCount) has no Go form; the
// line sends as a plain message.

const (
	idesVarp   = 5412
	idesVarbit = 20106

	idesStageAccepted     = 1
	idesStageEmpire       = 2
	idesStageStarted      = 3
	idesStageGroats       = 4
	idesStageBook         = 4
	idesStageSample       = 6
	idesStageSampled      = 8
	idesStagePermit       = 10
	idesStageDuke         = 12
	idesStageGillieSample = 14
	idesStageSecondDrunk  = 16
	idesStageBullTask     = 18
	idesStageBrutusDead   = 20
	idesStageGillieTold   = 21
	idesStageComplete     = 22

	cassiusNPCID       = 15632
	gillieGroatsNPCID  = 4628
	sethGroatsNPCID    = 1351
	bullNPCID          = 15625
	questBrutusNPCID   = 15626
	demonicBrutusNPCID = 15628
	mappedBullNPCID    = 15624

	idesShelvesObjectID = 60785 // Shelves

	groatsBookItemID     = 33126 // The Groats Principles
	firstSampleItemID    = 33128 // Milk sample
	secondSampleItemID   = 33130 // Milk sample
	cowbellAmuletItemID  = 33103 // Cowbell amulet
	chargedCowbellItemID = 33104 // Cowbell amulet
	idesMagicLampItemID  = 33117 // Magic lamp
	abyssalPotatoItemID  = 33118
	airRuneItemID        = 556
	idesLampXP           = 1000
	idesJingle           = 154

	idesSethTalkedAttr   = "quest.the_ides_of_milk.seth"
	idesGillieTalkedAttr = "quest.the_ides_of_milk.gillie"
	idesRewardAttr       = "quest.the_ides_of_milk.reward"
	idesLampUsedAttr     = "quest.the_ides_of_milk.lamp"
	idesBestAttr         = "ides-of-milk:brutus-best-ticks"
	idesStageSchemaAttr  = "ides-of-milk:stage-schema"
	idesDontAskAttr      = "ides-of-milk:dont-ask-again"

	gillieInformationVarbit = 20107
	sethInformationVarbit   = 20108
	idesRewardVarbit        = 20109
	idesLampVarbit          = 20110
	idesDontAskVarbit       = 20160
	cowbellChargesVarbit    = 20097
	cowbellChargesMetaKey   = "cowbell-amulet:charges"
	cowbellMaxCharges       = 1000
	cowbellBellSound        = 2192
	cowbellTeleportAnim     = 13811
	cowbellTeleportGraphic  = 3603

	idesPage      = "The Ides of Milk"
	idesStartHook = "quest:the-ides-of-milk:start"
	brutusMonster = "Brutus"

	idesAnimEat        = 829
	idesAnimCough      = 11267
	brutusAnimAtk      = 13783
	brutusAnimCharge   = 13778
	brutusAnimStomp    = 13785
	brutusAnimSpawn    = 13790
	stompGroundGraphic = 3588
	stompBullGraphic   = 3589
)

var (
	idesBullTile       = game.Location{X: 3261, Y: 3287, Z: 0}
	idesGillieTile     = game.Location{X: 3254, Y: 3274, Z: 0}
	cowbellDestination = game.Location{X: 3253, Y: 3271, Z: 0}

	bullGateObjectIDs = map[int]bool{60760: true, 60763: true}
	idesExitGateIDs   = map[int]bool{60762: true, 60765: true}
	idesLegacyStages  = []int{0, 3, 4, 4, 6, 8, 10, 12, 14, 18, 18, 20, 21}
	idesCombatSkills  = []int{
		game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic, game.SkillHitpoints, game.SkillPrayer,
	}
	idesConditionIDs = map[string]bool{
		"nFcTGN": true, "UGwoXz": true, "P1dfHS": true, "iRWhJf": true,
		"3dp-G-": true, "MeCHpF": true, "g99Opl": true, "Si4XUQ": true,
		"aOfzEg": true, "iVxuGF": true, "8iIMZ6": true, "1qWPVz": true,
		"Q-sZIb": true, "mn6454": true, "wgvV7v": true, "CltN0x": true,
		"bo0hmW": true, "jS5Ned": true, "gROlcY": true, "rQeSSv": true,
		"m2cjiq": true, "0MczJn": true, "eeHo4c": true,
	}
)

// arenaGate is one actionless arena gate leaf and the
// standing map gate it replaces.
type arenaGate struct {
	object, standing, x, y, face int
}

var idesArenaGates = []arenaGate{
	{60762, 60760, 3263, 3294, 1},
	{60761, 60763, 3262, 3294, 1},
	{60764, 1560, 3253, 3267, 0},
	{60765, 1558, 3253, 3266, 0},
}

// idesBookPages transcribes data/ides-of-milk-book.json.
var idesBookPages = []BookPage{
	{Lines: map[int]string{
		44: "The Groats Principles.", 45: "", 46: "Principle One.", 47: "",
		48: "Happy animals make happy", 49: "farmers. It is crucial to",
		50: "ensure your animals have", 51: "everything they could need:",
		52: "space, food, water. Without", 53: "those essentials met, you'll",
		54: "spend your time running", 55: "around trying to make them",
		56: "happy and healthy. Not to", 57: "mention, unhappy animals",
		58: "produce worse quality",
		60: "produce!", 61: "", 62: "The Groats name lives and",
		63: "dies on its reputation, and", 64: "that reputation relies on",
		65: "producing the highest quality", 66: "milk and eggs.", 67: "",
		68: "Principle Two.", 69: "", 70: "Never take more than you",
		71: "need. Greed will rot not only", 72: "your soul, but your land.",
		73: "Your animals will remain", 74: "healthier when not pushed to",
	}},
	{Lines: map[int]string{
		44: "their limits.", 45: "", 46: "Principle Three.", 47: "",
		48: "Always squirrel money away", 49: "from the tax collector. It's",
		50: "not a good citizen that avoids", 51: "all of their taxes, but a smart",
		52: "one keeps a little back. The", 53: "more you can invest into",
		54: "your farm and your animals,", 55: "the more you can give back",
		56: "later on in your life.", 57: "", 58: "",
		60: "", 61: "", 62: "", 63: "", 64: "", 65: "", 66: "",
		67: "", 68: "", 69: "", 70: "", 71: "", 72: "", 73: "", 74: "",
	}},
}

// bullArena is one player's private cow-field fight
// (BullArena).
type bullArena struct {
	player *game.Player
	area   *game.PrivateArea
	bull   *game.NPC

	demonic         bool
	meleeRemaining  int
	nextSpecial     string
	stompsRemaining int
	special         string
	standingGates   []plugins.GameObject
	startTime       time.Time
	respawnTask     *game.Task
	faceTask        *game.Task
}

// idesOfMilk is the quest content state.
type idesOfMilk struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	fights      map[*game.Player]*bullArena
	lampPending map[*game.Player]*idesLampRequest
}

type idesLampRequest struct {
	item game.Item
	slot int
}

func idesHeld(p *game.Player, itemID int) bool {
	return p.Inventory() != nil && p.Inventory().GetAmount(itemID) > 0
}

func idesFreeSlots(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetFreeSlots()
}

func idesGrantItem(p *game.Player, itemID int) bool {
	if idesHeld(p, itemID) {
		return true
	}
	if idesFreeSlots(p) < 1 {
		return false
	}
	p.Inventory().Adds(itemID, 1)
	return true
}

func idesHasEquippedAmulet(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == cowbellAmuletItemID || item.ID() == chargedCowbellItemID {
			return true
		}
	}
	return false
}

func idesHasAmulet(p *game.Player) bool {
	return idesHeld(p, cowbellAmuletItemID) || idesHeld(p, chargedCowbellItemID) ||
		idesHasEquippedAmulet(p)
}

func idesSethTalked(p *game.Player) bool {
	return shieldAttr(p, idesSethTalkedAttr) != 0
}

func idesGillieTalked(p *game.Player) bool {
	return shieldAttr(p, idesGillieTalkedAttr) != 0
}

func idesNearGillie(p *game.Player) bool {
	loc := p.Location()
	dx := loc.X - idesGillieTile.X
	if dx < 0 {
		dx = -dx
	}
	dy := loc.Y - idesGillieTile.Y
	if dy < 0 {
		dy = -dy
	}
	if dy > dx {
		dx = dy
	}
	return dx <= 3 && loc.Z == 0
}

func (q *idesOfMilk) advanceToGroats(p *game.Player) {
	if idesSethTalked(p) && idesGillieTalked(p) && q.quest.GetStage(p) < idesStageGroats {
		q.quest.SetStage(p, idesStageGroats)
	}
}

func (q *idesOfMilk) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= idesStageComplete {
		return []string{
			"<str>Cassius asked me to research the Groats family's milk</str>",
			"<str>methods so he could start a milk empire of his own.</str>",
			"<str>His milk came from the Groats herd and tasted awful, and</str>",
			"<str>I slew the bull Brutus to save Gillie's herd.</str>",
			"<str>Cassius cut ties with me, but Gillie rewarded my help.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Cassius</col>",
			"by the <col=800000>Lumbridge pond</col>, south of the windmill.",
			"",
			"There are no requirements for this quest.",
		}
	}
	lines := []string{
		"Cassius wants me to learn how the <col=800000>Groats</col> family",
		"make their animals so productive.",
		"",
	}
	if idesSethTalked(p) {
		lines = append(lines, "<str>I spoke to Seth Groats about his principles.</str>")
	} else {
		lines = append(lines, "I should speak to <col=800000>Seth Groats</col> in the farmhouse north of the cow field.")
	}
	if idesGillieTalked(p) {
		lines = append(lines, "<str>I spoke to Gillie Groats about keeping her cows happy.</str>")
	} else {
		lines = append(lines, "I should speak to <col=800000>Gillie Groats</col> in the cow field.")
	}
	if stage >= idesStageBook && stage < idesStageSample && idesHeld(p, groatsBookItemID) {
		lines = append(lines, "<str>I found Seth's book of principles on the shelves.</str>")
		lines = append(lines, "I should take the <col=800000>book</col> to <col=800000>Cassius</col>.")
	} else if stage == idesStageGroats {
		lines = append(lines, "I should search the <col=800000>shelves</col> for Seth's book.")
	}
	if stage >= idesStageSample && stage < idesStagePermit {
		lines = append(lines, "<str>Cassius gave me a sample of his milk to try.</str>")
		if stage >= idesStageSampled {
			lines = append(lines, "<str>The milk was awful and made me cough.</str>")
		}
	}
	if stage >= idesStagePermit && stage < idesStageDuke {
		lines = append(lines, "I should take <col=800000>Cassius' sample</col> to the <col=800000>Duke</col>.")
	}
	if stage >= idesStageDuke && stage < idesStageBullTask {
		lines = append(lines, "<str>The Duke said to speak to Gillie Groats about the permit.</str>")
		lines = append(lines, "I should drink the sample in front of <col=800000>Gillie Groats</col>.")
	}
	_, fighting := q.fights[p]
	if stage == idesStageBullTask && !fighting {
		lines = append(lines, "<str>Gillie asked me to deal with the aggressive bull.</str>")
		lines = append(lines, "I should open the <col=800000>gate</col> north-east of Gillie.")
	}
	if stage >= idesStageBullTask && stage < idesStageBrutusDead && fighting {
		lines = append(lines, "<str>I released the bull into the field.</str>")
		lines = append(lines, "I should defeat the <col=800000>bull</col>.")
	}
	if stage >= idesStageBrutusDead && stage < idesStageComplete {
		lines = append(lines, "<str>I defeated the bull, which turned out to be Brutus.</str>")
		lines = append(lines, "I should tell <col=800000>Gillie Groats</col>.")
	}
	if stage >= idesStageGillieTold {
		lines = append(lines, "<str>Gillie told me to confront Cassius about the bull.</str>")
		lines = append(lines, "I should speak to <col=800000>Cassius</col>.")
	}
	return lines
}

func idesVariant(variant string) *plugins.NpcDialogueVariantChoice {
	if variant == "" {
		return nil
	}
	return &plugins.NpcDialogueVariantChoice{Page: idesPage, Variant: variant}
}

func (q *idesOfMilk) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := q.quest.GetStage(p)
	switch npcID {
	case cassiusNPCID:
		switch {
		case stage >= idesStageComplete:
			return idesVariant("post-quest-talking-to-cassius")
		case stage >= idesStageGillieTold:
			return idesVariant("facing-the-bull-returning-to-cassius")
		case stage >= idesStageDuke:
			if idesHeld(p, secondSampleItemID) {
				return idesVariant("talking-to-the-duke-talking-to-cassius")
			}
			return idesVariant("returning-to-cassius-talking-to-cassius-again")
		case stage == idesStagePermit:
			return idesVariant("returning-to-cassius-talking-to-cassius-again")
		case stage == idesStageSampled:
			return idesVariant("returning-to-cassius-after-sampling-the-milk-resume")
		case stage == idesStageSample:
			if idesHeld(p, firstSampleItemID) {
				return idesVariant("returning-to-cassius-talking-to-cassius-before-sampling-the-milk")
			}
			return idesVariant("returning-to-cassius-reclaiming-the-milk-sample")
		case stage == 5:
			return idesVariant("returning-to-cassius-reclaiming-the-milk-sample")
		case stage >= idesStageGroats:
			return idesVariant("returning-to-cassius")
		case stage >= idesStageStarted:
			return idesVariant("starting-off-talking-to-cassius-again-before-talking-to-both-gillie-and-seth")
		}
		return nil
	case gillieGroatsNPCID:
		switch {
		case stage >= idesStageComplete:
			return idesVariant(q.postQuestGillieVariant(p))
		case stage >= idesStageGillieTold:
			return idesVariant("facing-the-bull-talking-to-gillie-again")
		case stage >= idesStageBrutusDead:
			return idesVariant("facing-the-bull-talking-to-gillie")
		case stage >= idesStageBullTask:
			return idesVariant("talking-to-the-duke-talking-to-gillie-again-2")
		case stage == idesStageGillieSample:
			return idesVariant("talking-to-the-duke-talking-to-gillie-again")
		case stage == idesStageDuke:
			return idesVariant("talking-to-the-duke-talking-to-gillie")
		case stage >= idesStageStarted && stage <= idesStageGroats:
			return idesVariant("starting-off-talking-to-gillie")
		case stage == idesStageSecondDrunk:
			return idesVariant("talking-to-the-duke-drinking-the-second-sample")
		}
		return nil
	case sethGroatsNPCID:
		if stage <= 0 || stage >= idesStageComplete {
			return nil
		}
		if idesSethTalked(p) {
			return idesVariant("starting-off-talking-to-seth-again")
		}
		return idesVariant("starting-off-talking-to-seth")
	case dukeHoracioNPCID:
		switch {
		case stage >= idesStageComplete:
			return nil
		case stage == idesStagePermit:
			return idesVariant("talking-to-the-duke")
		case stage >= idesStageDuke:
			return idesVariant("talking-to-the-duke-talking-to-the-duke-again")
		}
		return nil
	}
	return nil
}

func (q *idesOfMilk) postQuestGillieVariant(p *game.Player) string {
	if shieldAttr(p, idesRewardAttr) == 0 {
		return "post-quest-talking-to-gillie"
	}
	if shieldAttr(p, idesLampUsedAttr) == 0 && !idesHeld(p, idesMagicLampItemID) {
		return "post-quest-talking-to-gillie-again-if-the-player-doesn-t-have-the-lamp-and-hasn-t-used-it-yet"
	}
	if !idesHasAmulet(p) {
		return "post-quest-talking-to-gillie-without-a-cowbell-amulet"
	}
	return ""
}

func (q *idesOfMilk) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !idesConditionIDs[event.StepID] {
		return nil
	}
	p := event.Player
	answer := func(v bool) *bool { return &v }
	switch event.StepID {
	case "nFcTGN":
		return answer(false)
	case "UGwoXz":
		return answer(!idesSethTalked(p))
	case "P1dfHS":
		return answer(idesSethTalked(p))
	case "iRWhJf":
		return answer(false) // no Ironman mode in Go
	case "3dp-G-":
		return answer(true)
	case "MeCHpF":
		return answer(!idesSethTalked(p) || idesHeld(p, groatsBookItemID))
	case "aOfzEg", "8iIMZ6":
		return answer(!idesHeld(p, groatsBookItemID))
	case "iVxuGF":
		return answer(idesHeld(p, groatsBookItemID))
	case "mn6454", "jS5Ned":
		return answer(!idesHeld(p, secondSampleItemID))
	case "bo0hmW", "gROlcY":
		return answer(idesHeld(p, secondSampleItemID))
	case "g99Opl", "1qWPVz", "wgvV7v", "rQeSSv", "eeHo4c":
		return answer(idesFreeSlots(p) < 1)
	case "Si4XUQ", "Q-sZIb", "CltN0x":
		return answer(idesFreeSlots(p) >= 1)
	case "m2cjiq":
		extra := 1
		if idesHasAmulet(p) {
			extra = 0
		}
		return answer(idesFreeSlots(p)-extra < 1)
	case "0MczJn":
		extra := 1
		if idesHasAmulet(p) {
			extra = 0
		}
		return answer(idesFreeSlots(p)-extra >= 1)
	}
	return nil
}

// handleConditionStep records the Gillie visit.
func (q *idesOfMilk) handleConditionStep(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == "UGwoXz" || event.StepID == "P1dfHS" {
		p := event.Player
		p.SetAttribute(idesGillieTalkedAttr, 1)
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(gillieInformationVarbit, 1)
		}
		q.advanceToGroats(p)
	}
}

func (q *idesOfMilk) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	stage := q.quest.GetStage(p)
	switch {
	case npcID == cassiusNPCID && text == "Of milk." && stage == idesStageAccepted:
		event.Before = func() { q.quest.SetStage(p, idesStageEmpire) }
	case npcID == cassiusNPCID && strings.HasPrefix(text, "Not to mention, my associate Brutus") && stage < idesStageStarted:
		event.Before = func() { q.quest.SetStage(p, idesStageStarted) }
	case npcID == sethGroatsNPCID && strings.HasPrefix(text, "Anyway, feel free to grab me book") && stage >= idesStageStarted:
		event.Before = func() {
			p.SetAttribute(idesSethTalkedAttr, 1)
			if sender := questSenderOf(p); sender != nil {
				sender.SendVarbit(sethInformationVarbit, 1)
			}
			q.advanceToGroats(p)
		}
	case npcID == dukeHoracioNPCID && stage == idesStagePermit && strings.HasPrefix(text, "Why not speak to Gillie Groats?"):
		event.Before = func() { q.quest.SetStage(p, idesStageDuke) }
	case npcID == gillieGroatsNPCID && stage == idesStageDuke && text == "It definitely won't hurt your chances.":
		event.Before = func() { q.quest.SetStage(p, idesStageGillieSample) }
	case npcID == gillieGroatsNPCID && stage == idesStageSecondDrunk && strings.HasPrefix(text, "Perhaps you'd be interested in dealing with him?"):
		event.Before = func() { q.quest.SetStage(p, idesStageBullTask) }
	case npcID == gillieGroatsNPCID && stage == idesStageBrutusDead && strings.HasPrefix(text, "Why don't you go and talk to him about it"):
		event.Before = func() { q.quest.SetStage(p, idesStageGillieTold) }
	}
}

func (q *idesOfMilk) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != cassiusNPCID || event.Hook != idesStartHook {
		return
	}
	if q.quest.GetStage(event.Player) == 0 {
		q.quest.SetStage(event.Player, idesStageAccepted)
	}
}

func (q *idesOfMilk) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if strings.Contains(event.Prompt, "Start The Ides of Milk quest") &&
		event.Player.Skills().CombatLevel() < 15 {
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 15."
	}
}

func (q *idesOfMilk) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, stepID := event.Player, event.StepID
	if event.NPCID != 0 && event.NPCID != cassiusNPCID && event.NPCID != sethGroatsNPCID &&
		event.NPCID != gillieGroatsNPCID && event.NPCID != bullNPCID {
		return
	}
	box := func(itemID int) { event.Box = &game.NpcDialogueBox{Items: []int{itemID}} }
	switch stepID {
	case "kbEA-p":
		event.Handled = true
	case "y7Vpgm":
		idesGrantItem(p, groatsBookItemID)
		box(groatsBookItemID)
	case "CPf4Gm":
		if !idesHeld(p, groatsBookItemID) || q.quest.GetStage(p) != idesStageBook {
			event.End = true
			return
		}
		p.Inventory().DeleteNumber(groatsBookItemID, 1)
		q.quest.SetStage(p, 5)
		box(groatsBookItemID)
	case "Z5eNNH":
		if !idesGrantItem(p, firstSampleItemID) {
			event.End = true
			return
		}
		if q.quest.GetStage(p) == 5 {
			q.quest.SetStage(p, idesStageSample)
		}
		box(firstSampleItemID)
	case "HHZ-6k":
		idesGrantItem(p, firstSampleItemID)
		if q.quest.GetStage(p) == 5 {
			q.quest.SetStage(p, idesStageSample)
		}
		box(firstSampleItemID)
	case "gAirRb":
		if !idesGrantItem(p, secondSampleItemID) {
			event.End = true
			return
		}
		if q.quest.GetStage(p) == idesStageSampled {
			q.quest.SetStage(p, idesStagePermit)
		}
		box(secondSampleItemID)
	case "4bCa8j":
		idesGrantItem(p, secondSampleItemID)
	case "mKQNRL", "kaznTu":
		if stepID == "kaznTu" {
			p.SetAttribute(idesDontAskAttr, 1)
			if sender := questSenderOf(p); sender != nil {
				sender.SendVarbit(idesDontAskVarbit, 1)
			}
		}
		q.spawnBull(p)
		event.Handled = true
	case "K6Gvs6":
		if !idesGrantItem(p, cowbellAmuletItemID) {
			event.End = true
			return
		}
		p.SetAttribute(idesRewardAttr, 1)
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(idesRewardVarbit, 1)
		}
		box(chargedCowbellItemID)
	case "YGE9x4", "hoJ1qn":
		idesGrantItem(p, idesMagicLampItemID)
		box(idesMagicLampItemID)
	case "2ePb5b":
		if !idesHasAmulet(p) {
			idesGrantItem(p, cowbellAmuletItemID)
		}
	case "O4owU9":
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) && q.quest.GetStage(p) == idesStageGillieTold {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "9FVdU5":
		event.Handled = true
	case "HSM347":
		event.Handled = true
		event.Box = statementBox()
	case "fc4Kit":
		event.Handled = true
	}
}

// ---- bull arena ----

func (q *idesOfMilk) later(owner any, ticks int, fn func()) *game.Task {
	tasks := q.rt.taskManager()
	if tasks == nil {
		return nil
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = owner
	tasks.Schedule(task)
	return task
}

func (q *idesOfMilk) currentWorldGates(standing []plugins.GameObject) []plugins.GameObject {
	event := &doors.DoorStateEvent{Objects: standing}
	q.api.EmitCustomEvent("door:state", event)
	return event.Objects
}

func (q *idesOfMilk) spawnArenaBull(arena *bullArena) {
	if arena.area.Destroyed() || arena.bull != nil {
		return
	}
	npc := q.api.SpawnNpc(questBrutusNPCID, idesBullTile, arena.player)
	if npc == nil {
		return
	}
	arena.bull = npc
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	if q.quest.IsComplete(arena.player) {
		arena.meleeRemaining = 4 + rand.Intn(2)
		if rand.Float64() < 0.5 {
			arena.nextSpecial = "stomp"
		} else {
			arena.nextSpecial = "charge"
		}
	} else {
		arena.meleeRemaining = 3
		arena.nextSpecial = "charge"
	}
	arena.stompsRemaining = 0
	arena.respawnTask = nil
	arena.startTime = time.Now()
	arena.area.Enter(npc)
	npc.PerformAnimation(brutusAnimSpawn, 0)
}

func (q *idesOfMilk) spawnBull(p *game.Player) {
	if q.fights[p] != nil {
		return
	}
	if q.quest.GetStage(p) != idesStageBullTask && !q.quest.IsComplete(p) {
		return
	}
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(3240, 3268, 3265, 3301, 0),
	})
	arena := &bullArena{player: p, area: area, meleeRemaining: 3, nextSpecial: "charge"}
	q.fights[p] = arena
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		allowed := (attacker == game.AreaActor(p) && arena.bull != nil && target == game.AreaActor(arena.bull)) ||
			(arena.bull != nil && attacker == game.AreaActor(arena.bull) && target == game.AreaActor(p))
		return &allowed
	}
	area.NpcAggressionHook = func(player *game.Player, npc *game.NPC) *bool {
		aggressive := player == p && npc == arena.bull
		return &aggressive
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == p {
			// The standing-gate restore reads the world's
			// current leaves through door:state; the
			// per-player loc sends are the named gap.
			q.currentWorldGates(arena.standingGates)
			if tasks := q.rt.taskManager(); tasks != nil {
				tasks.CancelTasks(arena)
			}
			delete(q.fights, p)
			if sender := questSenderOf(p); sender != nil {
				sender.SendVarbit(12393, 0)
				sender.SendVarbit(6719, 0)
			}
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := p.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(12393, 1)
		sender.SendVarbit(6719, 2)
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(true)
		combat.Reset()
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewStatementDialogue(0, "The bull enters. The cows scatter.")))
	}
	game.SendStatementDialogue(p, "The bull enters. The cows scatter.", false)
	q.later(arena, 2, func() {
		if arena.area.Destroyed() || q.fights[p] != arena {
			return
		}
		game.MovePlayerTo(p, game.Location{X: 3262, Y: 3294, Z: 0})
		arena.area.Enter(p)
		arena.standingGates = nil
		for _, gate := range idesArenaGates {
			arena.standingGates = append(arena.standingGates,
				game.NewGameObject(gate.standing, game.Location{X: gate.x, Y: gate.y, Z: 0}, 0, gate.face, nil))
		}
		q.currentWorldGates(arena.standingGates)
		if manager := q.api.GetObjectManager(); manager != nil {
			for _, gate := range idesArenaGates {
				manager.Register(game.NewGameObject(gate.object,
					game.Location{X: gate.x, Y: gate.y, Z: 0}, 0, gate.face, arena.area), true)
			}
		}
		q.spawnArenaBull(arena)
		if arena.bull == nil {
			q.leaveFight(p)
			return
		}
		q.later(arena, 2, func() {
			if arena.area.Destroyed() {
				return
			}
			if sender := questSenderOf(p); sender != nil {
				sender.SendVarbit(12393, 0)
				sender.SendVarbit(6719, 0)
				sender.SendInterfaceRemoval()
			}
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			if combat := p.GetCombat(); combat != nil {
				combat.SetUntargetable(false)
			}
			if manager := p.GetDialogueManager(); manager != nil {
				manager.Reset()
			}
		})
	})
}

func (q *idesOfMilk) leaveFight(p *game.Player) {
	arena := q.fights[p]
	if arena == nil {
		return
	}
	if tasks := q.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(arena)
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(12393, 0)
		sender.SendVarbit(6719, 0)
	}
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if combat := p.GetCombat(); combat != nil {
		combat.SetUntargetable(false)
		combat.Reset()
	}
	if arena.bull != nil {
		q.api.RemoveNpc(arena.bull)
	}
	if p.PrivateArea() == arena.area {
		arena.area.Leave(p, false)
	} else {
		arena.area.Destroy()
	}
	delete(q.fights, p)
}

func (q *idesOfMilk) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	var arena *bullArena
	for _, fight := range q.fights {
		if fight.bull == event.NPC {
			arena = fight
			break
		}
	}
	if arena == nil {
		return
	}
	event.NPC.SetSkipDefaultRespawn(true)
	p := arena.player
	if event.Killer != p {
		return
	}
	if q.quest.IsComplete(p) {
		if !arena.demonic {
			q.countBrutusKill(p, arena.fightTicks(), true)
		}
		arena.bull = nil
		arena.demonic = false
		arena.area.Detach(event.NPC)
		q.api.RemoveNpc(event.NPC)
		arena.respawnTask = q.later(arena, event.NPC.Definition().Respawn(), func() {
			q.spawnArenaBull(arena)
		})
		return
	}
	q.countBrutusKill(p, 0, false)
	q.leaveFight(p)
	if q.quest.GetStage(p) == idesStageBullTask {
		q.quest.SetStage(p, idesStageBrutusDead)
		p.SendMessage("You notice a strange tag float to the ground as the bull falls. It reads 'Brutus'.")
		q.rt.startTranscript(p, bullNPCID, idesPage, "facing-the-bull-after-killing-brutus", nil)
	}
}

func (arena *bullArena) fightTicks() int {
	if arena.startTime.IsZero() {
		return 0
	}
	return int(time.Since(arena.startTime) / (600 * time.Millisecond))
}

// formatTicks prints a fight length as m:ss.cc.
func formatIdesTicks(ticks int) string {
	centis := int(math.Round(float64(ticks) * 60))
	minutes := centis / 6000
	seconds := (centis % 6000) / 100
	return fmt.Sprintf("%d:%02d.%02d", minutes, seconds, centis%100)
}

func (q *idesOfMilk) countBrutusKill(p *game.Player, ticks int, announced bool) {
	request := map[string]any{
		"player": p, "monster": brutusMonster,
	}
	if announced {
		request["announce"] = func(kills int) {
			p.SendMessage(fmt.Sprintf("Your Brutus kill count is: <col=ff0000>%d</col>.", kills))
			best := attrInt(p.GetAttribute(idesBestAttr))
			if best == 0 || ticks < best {
				p.SetAttribute(idesBestAttr, ticks)
				q.api.EmitCustomEvent("boss:personal-best", map[string]any{
					"player": p, "boss": brutusMonster, "ticks": ticks,
				})
				p.SendMessage(fmt.Sprintf("Fight duration: <col=ff0000>%s</col> (new personal best)", formatIdesTicks(ticks)))
			} else {
				p.SendMessage(fmt.Sprintf("Fight duration: <col=ff0000>%s</col>. Personal best: %s",
					formatIdesTicks(ticks), formatIdesTicks(best)))
			}
		}
	}
	q.api.EmitCustomEvent("combat-achievements:kill", request)
}

func (q *idesOfMilk) answerBrutusBest(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || request["monster"] != brutusMonster {
		return
	}
	if best := attrInt(p.GetAttribute(idesBestAttr)); best > 0 {
		request["best"] = best
	}
}

// resetBrutusBest answers combat-achievements:reset-best
// for Brutus: clear the stored best and mark handled so
// the interface zeroes its varp.
func (q *idesOfMilk) resetBrutusBest(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || request["monster"] != brutusMonster {
		return
	}
	p.SetAttribute(idesBestAttr, 0)
	request["handled"] = true
}

func (q *idesOfMilk) ringForBull(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	arena := q.fights[p]
	if arena != nil && q.quest.IsComplete(p) && arena.bull == nil && arena.respawnTask != nil {
		arena.respawnTask.Stop()
		arena.respawnTask = q.later(arena, 13, func() { q.spawnArenaBull(arena) })
	}
}

func (q *idesOfMilk) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	q.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func (q *idesOfMilk) feedAbyssalPotato(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != abyssalPotatoItemID ||
		event.NpcID != questBrutusNPCID {
		return
	}
	p, target := event.Player, event.Target
	event.Handled = true
	arena := q.fights[p]
	if !q.quest.IsComplete(p) || arena == nil || arena.bull != target || arena.demonic {
		p.SendMessage("You need to release Brutus in your own cow-field encounter after The Ides of Milk.")
		return
	}
	if !q.questComplete(p, "desert_treasure_ii") {
		p.SendMessage("You need to complete Desert Treasure II before feeding an abyssal potato to Brutus.")
		return
	}
	if p.Inventory().GetAmount(abyssalPotatoItemID) < 1 {
		return
	}
	q.api.SendMultiChatboxPrompt(p, "Feed the abyssal potato to Brutus and fight Demonic Brutus?",
		"Yes", plugins.PromptCallback(func(*game.Player, int, string) {
			if q.fights[p] != arena || arena.bull != target || arena.demonic ||
				!q.quest.IsComplete(p) || !q.questComplete(p, "desert_treasure_ii") ||
				p.Inventory().GetAmount(abyssalPotatoItemID) < 1 {
				return
			}
			at := target.Location()
			demonic := q.api.SpawnNpc(demonicBrutusNPCID, at, p)
			if demonic == nil {
				p.SendMessage("Brutus cannot be transformed right now. Your abyssal potato was not used.")
				return
			}
			p.Inventory().DeleteNumber(abyssalPotatoItemID, 1)
			arena.area.Detach(target)
			q.api.RemoveNpc(target)
			demonic.SetSkipDefaultRespawn(true)
			demonic.SetOwnerOnly(true)
			if coordinator := demonic.MovementCoordinator(); coordinator != nil {
				coordinator.SetRadius(0)
			}
			demonic.SetStatDrainImmune(true)
			arena.bull = demonic
			arena.demonic = true
			arena.startTime = time.Now()
			arena.area.Enter(demonic)
		}), "No", plugins.PromptCallback(func(*game.Player, int, string) {}))
}

// ---- Brutus combat method ----

// brutusMethod is BrutusCombat: melee capped at 3 (never
// lethal on the quest fight), charge/stomp specials in
// the arena, Demonic Brutus bypassing protection prayer.
type brutusMethod struct {
	game.BaseCombatMethod
	q *idesOfMilk
}

func (m *brutusMethod) Type() game.CombatType { return game.CombatTypeMelee }

func (m *brutusMethod) arenaOf(attacker *game.Mobile) *bullArena {
	if attacker == nil || m.q == nil {
		return nil
	}
	npc := attacker.AsNPC()
	if npc == nil {
		return nil
	}
	for _, arena := range m.q.fights {
		if arena.bull == npc {
			return arena
		}
	}
	return nil
}

func stompTiles(at, target game.Location) [][2]int {
	x, y := at.X+1, at.Y+1
	dx := sign(target.X - x)
	dy := sign(target.Y - y)
	if dy == 0 && dx == 0 {
		dy = 1
	}
	cornerX, cornerY := x+2*dx, y+2*dy
	if dx == 0 {
		return [][2]int{{x - 1, cornerY}, {x, cornerY}, {x + 1, cornerY}}
	}
	if dy == 0 {
		return [][2]int{{cornerX, y - 1}, {cornerX, y}, {cornerX, y + 1}}
	}
	return [][2]int{
		{cornerX, cornerY}, {cornerX - dx, cornerY}, {cornerX - 2*dx, cornerY},
		{cornerX, cornerY - dy}, {cornerX, cornerY - 2*dy},
	}
}

// chargeDestination is the four-tile cardinal dash end,
// kept inside the arena boundary (the wall-mask clipping
// check is the named gap in the file header).
func chargeDestination(npc *game.NPC, arena *bullArena, target game.Location) (game.Location, bool) {
	at := npc.Location()
	size := npc.Size()
	deltaX := target.X - at.X - 1
	deltaY := target.Y - at.Y - 1
	dx, dy := 0, 0
	if abs(deltaX) > abs(deltaY) {
		dx = sign(deltaX)
	} else {
		dy = sign(deltaY)
		if dy == 0 {
			dy = 1
		}
	}
	end := game.Location{X: at.X + 4*dx, Y: at.Y + 4*dy, Z: at.Z}
	boundary := game.NewBoundary(3240, 3268, 3265, 3301, 0)
	if !boundary.Inside(end) ||
		!boundary.Inside(game.Location{X: end.X + size - 1, Y: end.Y + size - 1, Z: end.Z}) {
		return game.Location{}, false
	}
	return end, true
}

func (m *brutusMethod) nextAttack(npc *game.NPC, arena *bullArena, player *game.Player) string {
	if arena == nil || player == nil {
		return ""
	}
	at, target := npc.Location(), player.Location()
	distance := at.X - target.X
	if v := target.X - at.X - 2; v > distance {
		distance = v
	}
	if v := at.Y - target.Y; v > distance {
		distance = v
	}
	if v := target.Y - at.Y - 2; v > distance {
		distance = v
	}
	attack := ""
	switch {
	case arena.stompsRemaining > 0:
		attack = "stomp"
	case distance > 1:
		attack = "charge"
	case arena.meleeRemaining > 0:
		attack = ""
	default:
		attack = arena.nextSpecial
	}
	if attack == "charge" {
		if _, ok := chargeDestination(npc, arena, target); !ok {
			if distance > 1 {
				return ""
			}
			return "stomp"
		}
	}
	return attack
}

func (m *brutusMethod) AttackDistance(attacker *game.Mobile) int {
	arena := m.arenaOf(attacker)
	if arena != nil {
		npc := attacker.AsNPC()
		if npc != nil && npc.GetCombat() != nil && npc.GetCombat().Target() != nil &&
			m.nextAttack(npc, arena, npc.GetCombat().Target().AsPlayer()) != "" {
			return 16
		}
	}
	return 1
}

func (m *brutusMethod) AttackSpeed(attacker *game.Mobile) int {
	arena := m.arenaOf(attacker)
	if arena != nil {
		npc := attacker.AsNPC()
		if npc != nil && npc.GetCombat() != nil && npc.GetCombat().Target() != nil &&
			m.nextAttack(npc, arena, npc.GetCombat().Target().AsPlayer()) != "" {
			return 8
		}
		return 5
	}
	return m.BaseCombatMethod.AttackSpeed(attacker)
}

func (m *brutusMethod) Start(attacker, target *game.Mobile) {
	arena := m.arenaOf(attacker)
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if arena == nil || npc == nil || player == nil {
		game.MeleeMethod.Start(attacker, target)
		return
	}
	q := m.q
	at := npc.Location()
	arena.special = m.nextAttack(npc, arena, player)
	if arena.special == "" {
		arena.meleeRemaining--
		npc.PerformAnimation(brutusAnimAtk, 0)
		return
	}
	charge := arena.special == "charge"
	aimed := player.Location()
	end, _ := chargeDestination(npc, arena, aimed)
	if charge {
		if queue := npc.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.SetBlockMovement(true)
		}
	}
	if !charge && arena.stompsRemaining == 0 {
		if q.quest.IsComplete(player) {
			arena.stompsRemaining = 3
		} else {
			arena.stompsRemaining = 1 + rand.Intn(3)
		}
	}
	var tiles [][2]int
	if !charge {
		tiles = stompTiles(at, aimed)
		arena.stompsRemaining--
	}
	if charge || arena.stompsRemaining == 0 {
		if q.quest.IsComplete(player) {
			arena.meleeRemaining = 4 + rand.Intn(2)
			if charge {
				arena.nextSpecial = "stomp"
			} else {
				arena.nextSpecial = "charge"
			}
		} else {
			arena.meleeRemaining = 1 + rand.Intn(6)
			if rand.Float64() < 0.5 {
				arena.nextSpecial = "charge"
			} else {
				arena.nextSpecial = "stomp"
			}
		}
	}
	game.SetCombatFlag(&npc.Mobile, game.CombatFlagKeepFacing, true)
	npc.SetMobileInteraction(nil)
	npc.SetPositionToFace(&aimed)
	if charge {
		npc.ForceChat("*growls*")
		npc.PerformAnimation(brutusAnimCharge, 60)
	} else {
		npc.ForceChat("*snorts*")
		npc.PerformAnimation(brutusAnimStomp, 30)
	}
	windup := 4
	if charge && q.quest.IsComplete(player) {
		windup = 3
	}
	if arena.faceTask != nil {
		arena.faceTask.Stop()
	}
	faceTicks := 6
	if charge {
		faceTicks = windup + 2
	}
	arena.faceTask = q.later(arena, faceTicks, func() {
		game.SetCombatFlag(&npc.Mobile, game.CombatFlagKeepFacing, false)
		npc.SetPositionToFace(nil)
		if charge {
			if queue := npc.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
		}
		if !arena.area.Destroyed() && arena.bull == npc && npc.CurrentHitpoints() > 0 &&
			player.PrivateArea() == arena.area && npc.GetCombat() != nil &&
			npc.GetCombat().Target() == &player.Mobile {
			npc.SetMobileInteraction(&player.Mobile)
		}
	})
	q.later(arena, windup, func() {
		if arena.area.Destroyed() || npc.CurrentHitpoints() <= 0 ||
			player.PrivateArea() != arena.area {
			return
		}
		current := player.Location()
		underBull := current.X >= at.X && current.X <= at.X+2 &&
			current.Y >= at.Y && current.Y <= at.Y+2
		hit := false
		if charge {
			hit = !underBull &&
				current.X >= min(at.X, end.X) && current.X <= max(at.X, end.X)+2 &&
				current.Y >= min(at.Y, end.Y) && current.Y <= max(at.Y, end.Y)+2
		} else {
			for _, tile := range tiles {
				if current.X == tile[0] && current.Y == tile[1] {
					hit = true
				}
			}
		}
		if !charge {
			npc.PerformGraphic(stompBullGraphic, 0, 0)
			if sender, ok := player.Session.(interface {
				SendGraphic(id, height, delay, x, y, level int)
			}); ok && sender != nil {
				for _, tile := range tiles {
					sender.SendGraphic(stompGroundGraphic, 0, 0, tile[0], tile[1], 0)
				}
			}
		} else {
			npc.SetLocation(end)
			npc.NeedsPlacement = false
		}
		if hit {
			var damage int
			if arena.demonic {
				damage = 45 + rand.Intn(12)
			} else {
				hp := player.Skills().MaxLevel(game.SkillHitpoints)
				low := min(15, max(1, int(math.Floor(float64(hp)*0.3))))
				high := min(19, max(1, int(math.Floor(float64(hp)*0.4))))
				damage = low + rand.Intn(high-low+1)
			}
			if combat := player.GetCombat(); combat != nil && combat.HitQueue() != nil {
				combat.HitQueue().AddPendingDamage([]*game.HitDamage{
					game.NewHitDamage(damage, game.HitMaskRed).SetSource(&npc.Mobile),
				})
			}
		}
	})
}

func (m *brutusMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	arena := m.arenaOf(attacker)
	if arena == nil {
		return game.MeleeMethod.Hits(attacker, target)
	}
	if arena.special != "" {
		return []*game.PendingHit{}
	}
	if arena.demonic {
		return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m,
			game.PendingHitConfig{BypassProtectionPrayer: true})}
	}
	hit := game.NewPendingHit(attacker, target, m, 0)
	capDamage := 3
	if player := target.AsPlayer(); player != nil && !m.q.quest.IsComplete(player) {
		if remaining := player.Skills().CurrentLevel(game.SkillHitpoints) - 1; remaining < capDamage {
			capDamage = remaining
		}
		if capDamage < 0 {
			capDamage = 0
		}
	}
	if hit.TotalDamage() > capDamage {
		hit.SetTotalDamage(capDamage)
	}
	return []*game.PendingHit{hit}
}

// ---- samples, lamp, shelves, gate ----

func (q *idesOfMilk) damageFromSample(p *game.Player) {
	if p.Skills().CurrentLevel(game.SkillHitpoints) <= 1 {
		return
	}
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(1, game.HitMaskGreen),
		})
	}
}

func (q *idesOfMilk) drinkFirstSample(p *game.Player) {
	if q.quest.GetStage(p) != idesStageSample || !idesHeld(p, firstSampleItemID) {
		return
	}
	p.Inventory().DeleteNumber(firstSampleItemID, 1)
	p.PerformAnimation(idesAnimEat, 0)
	q.quest.SetStage(p, idesStageSampled)
	variant := "returning-to-cassius-after-sampling-the-milk"
	q.rt.startTranscriptSelect(p, cassiusNPCID, idesPage, variant, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) > 1 {
				return steps[:1]
			}
			return steps
		})
	q.later(p, 3, func() {
		p.PerformAnimation(idesAnimCough, 0)
		q.damageFromSample(p)
	})
	q.later(p, 5, func() {
		q.rt.startTranscriptSelect(p, cassiusNPCID, idesPage, variant, nil,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 2 {
					return steps[2:]
				}
				return nil
			})
	})
}

func (q *idesOfMilk) drinkSecondSample(p *game.Player) {
	stage := q.quest.GetStage(p)
	if !idesHeld(p, secondSampleItemID) {
		return
	}
	if stage == idesStageGillieSample && idesNearGillie(p) {
		p.Inventory().DeleteNumber(secondSampleItemID, 1)
		p.PerformAnimation(idesAnimEat, 0)
		q.quest.SetStage(p, idesStageSecondDrunk)
		q.rt.startTranscript(p, gillieGroatsNPCID, idesPage,
			"talking-to-the-duke-drinking-the-second-sample", nil)
		return
	}
	if stage == idesStageGillieSample {
		q.rt.startTranscript(p, gillieGroatsNPCID, idesPage,
			"talking-to-the-duke-talking-to-gillie-again-attempting-to-drink-the-sample-while-not-next-to-gillie", nil)
		return
	}
	if stage == idesStagePermit || stage == idesStageDuke {
		q.rt.startTranscript(p, cassiusNPCID, idesPage,
			"returning-to-cassius-attempting-to-drink-the-second-sample", nil)
	}
}

func (q *idesOfMilk) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == groatsBookItemID && event.Option == "Read" && idesHeld(p, groatsBookItemID):
		event.Handled = true
		q.rt.openBook(p, "The Groats Principles", idesBookPages, nil)
	case event.ItemID == firstSampleItemID && event.Option == "Destroy" &&
		q.quest.GetStage(p) == idesStageSample:
		p.SendMessage("Why would you want to destroy such good milk? Do you not wish to taste it?")
	case event.ItemID == firstSampleItemID && event.Option == "Drink":
		event.Handled = true
		q.drinkFirstSample(p)
	case event.ItemID == secondSampleItemID && event.Option == "Drink":
		event.Handled = true
		q.drinkSecondSample(p)
	case event.ItemID == idesMagicLampItemID && event.Option == "Rub":
		event.Handled = true
		q.rubLamp(p, event.Slot)
	}
}

func (q *idesOfMilk) rubLamp(p *game.Player, slot int) {
	request := &idesLampRequest{item: p.Inventory().Get(slot), slot: slot}
	q.lampPending[p] = request
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player: p,
		Title:  "Choose the stat you wish to be advanced!",
		Skills: idesCombatSkills,
		OnConfirm: func(skill int, statName string) *string {
			return q.confirmLamp(p, request, skill, statName)
		},
	})
}

func (q *idesOfMilk) confirmLamp(p *game.Player, request *idesLampRequest, skill int, statName string) *string {
	combatSkill := false
	for _, id := range idesCombatSkills {
		if id == skill {
			combatSkill = true
		}
	}
	if !combatSkill || !q.quest.IsComplete(p) || shieldAttr(p, idesLampUsedAttr) != 0 {
		return nil
	}
	if q.lampPending[p] != request {
		return nil
	}
	delete(q.lampPending, p)
	inv := p.Inventory()
	if held := inv.Get(request.slot); held.ID() != request.item.ID() ||
		held.Amount() != request.item.Amount() {
		return nil
	}
	skills := p.Skills()
	before := skills.Experience(skill)
	skills.AddExperienceWithMultipliers(skill, idesLampXP, true)
	if skills.Experience(skill) == before {
		return nil
	}
	inv.DeleteAtSlot(request.slot, 1, true)
	p.SetAttribute(idesLampUsedAttr, 1)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(idesLampVarbit, 1)
	}
	name := statName
	if name == "" {
		name = game.SkillName(skill)
	}
	text := fmt.Sprintf("<col=0000ff>Your wish has been granted!</col> You have been awarded 1,000 %s experience!", name)
	return &text
}

func (q *idesOfMilk) searchShelves(p *game.Player) {
	if !idesSethTalked(p) || q.quest.GetStage(p) < idesStageStarted {
		return
	}
	q.rt.startTranscript(p, sethGroatsNPCID, idesPage, "starting-off-searching-the-shelf", nil)
}

func (q *idesOfMilk) useBullGate(p *game.Player) {
	stage := q.quest.GetStage(p)
	switch {
	case q.quest.IsComplete(p):
		if shieldAttr(p, idesDontAskAttr) != 0 {
			q.spawnBull(p)
			return
		}
		q.rt.startTranscript(p, bullNPCID, idesPage, "facing-the-bull", nil)
	case stage >= idesStageBrutusDead:
		q.rt.startTranscript(p, bullNPCID, idesPage, "facing-the-bull-attempting-to-open-the-gate-again", nil)
	case stage >= idesStageBullTask:
		q.rt.startTranscript(p, bullNPCID, idesPage, "facing-the-bull", nil)
	default:
		q.rt.startTranscript(p, bullNPCID, idesPage, "starting-off-attempting-to-release-the-bull-early", nil)
	}
}

func (q *idesOfMilk) claimBullGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if idesExitGateIDs[request.ObjectID] && q.fights[request.Player] != nil {
		request.Handled = true
		q.leaveFight(request.Player)
		game.MovePlayerTo(request.Player, game.Location{X: 3252, Y: 3266, Z: 0})
		return
	}
	if !bullGateObjectIDs[request.ObjectID] {
		return
	}
	request.Handled = true
	q.useBullGate(request.Player)
}

func (q *idesOfMilk) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if idesExitGateIDs[event.ObjectID] && q.fights[event.Player] != nil {
		event.Handled = true
		q.leaveFight(event.Player)
		game.MovePlayerTo(event.Player, game.Location{X: 3252, Y: 3266, Z: 0})
		return
	}
	if event.ObjectID == idesShelvesObjectID {
		event.Handled = true
		q.searchShelves(event.Player)
		return
	}
	if bullGateObjectIDs[event.ObjectID] {
		event.Handled = true
		q.useBullGate(event.Player)
	}
}

func (q *idesOfMilk) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	q.leaveFight(event.Player)
	delete(q.lampPending, event.Player)
}

func (q *idesOfMilk) suppressQuestLoot(payload any) {
	event, ok := payload.(*npcdrops.ClaimEvent)
	if !ok || event == nil || event.NPC == nil || event.Killer == nil {
		return
	}
	for _, arena := range q.fights {
		if arena.bull == event.NPC && q.quest.GetStage(event.Killer) < idesStageComplete {
			event.Handled = true
			return
		}
	}
}

func (q *idesOfMilk) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if shieldAttr(p, idesStageSchemaAttr) == 0 {
		if old := q.quest.GetStage(p); old > 0 && old < len(idesLegacyStages) {
			q.quest.SetStage(p, idesLegacyStages[old])
		}
		p.SetAttribute(idesStageSchemaAttr, 1)
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(gillieInformationVarbit, shieldAttr(p, idesGillieTalkedAttr))
		sender.SendVarbit(sethInformationVarbit, shieldAttr(p, idesSethTalkedAttr))
		sender.SendVarbit(idesRewardVarbit, shieldAttr(p, idesRewardAttr))
		sender.SendVarbit(idesLampVarbit, shieldAttr(p, idesLampUsedAttr))
	}
	q.rt.refreshQuestList(p, false)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(idesDontAskVarbit, shieldAttr(p, idesDontAskAttr))
	}
	q.showEquippedCharges(p)
}

// ---- cowbell amulet ----

// cowbellRef locates one amulet copy: container + slot.
type cowbellRef struct {
	equipment bool
	slot      int
	item      game.Item
}

func cowbellIsAmulet(id int) bool {
	return id == cowbellAmuletItemID || id == chargedCowbellItemID
}

func cowbellCharges(item game.Item) int {
	raw, ok := item.GetMetaValue(cowbellChargesMetaKey)
	if !ok {
		return 0
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0
	}
	charges := int(value)
	if charges < 0 {
		return 0
	}
	if charges > cowbellMaxCharges {
		return cowbellMaxCharges
	}
	return charges
}

// cowbellFind resolves the clicked amulet: the inventory
// slot from the event, else the worn amulet.
func cowbellFind(p *game.Player, event *plugins.PluginItemActionEvent) (cowbellRef, bool) {
	if event != nil && p.Inventory() != nil {
		if item := p.Inventory().Get(event.Slot); cowbellIsAmulet(item.ID()) {
			return cowbellRef{slot: event.Slot, item: item}, true
		}
	}
	if p.Equipment() != nil {
		if item := p.Equipment().Get(game.AmuletSlot); cowbellIsAmulet(item.ID()) {
			return cowbellRef{equipment: true, slot: game.AmuletSlot, item: item}, true
		}
	}
	if p.Inventory() != nil {
		for slot, item := range p.Inventory().Items() {
			if cowbellIsAmulet(item.ID()) {
				return cowbellRef{slot: slot, item: item}, true
			}
		}
	}
	return cowbellRef{}, false
}

func (q *idesOfMilk) cowbellShowMessage(p *game.Player, text string, itemID int) {
	if manager := p.GetDialogueManager(); manager != nil {
		if itemID != 0 {
			manager.StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewItemStatementDialogue(0, itemID, text)))
		} else {
			manager.StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewStatementDialogue(0, text)))
		}
	}
}

func (q *idesOfMilk) cowbellSetCharges(p *game.Player, ref cowbellRef, amount int) {
	item := ref.item
	if amount > 0 {
		item.SetMetaValue(cowbellChargesMetaKey, json.RawMessage(fmt.Sprintf("%d", amount)))
		item.SetID(chargedCowbellItemID)
	} else {
		item.SetMetaValue(cowbellChargesMetaKey, nil)
		item.SetID(cowbellAmuletItemID)
	}
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(cowbellChargesVarbit, amount)
	}
	if ref.equipment {
		p.Equipment().SetItem(ref.slot, item)
		p.Equipment().RefreshItems()
		p.Flags = p.Flags.Set(game.FlagAppearance)
	} else {
		p.Inventory().SetItem(ref.slot, item)
		p.Inventory().RefreshItems()
	}
}

// plainAirRunes counts unrestricted air runes
// (plainAmount); takePlainAirRunes removes them.
func plainAirRunes(p *game.Player) int {
	total := 0
	for _, item := range p.Inventory().Items() {
		if item.ID() == airRuneItemID && !item.IsPresetItem() &&
			!item.IsUntradeable() && !item.IsUnbankable() {
			total += item.Amount()
		}
	}
	return total
}

func takePlainAirRunes(p *game.Player, amount int) {
	inv := p.Inventory()
	items := inv.Items()
	for slot, item := range items {
		if amount <= 0 {
			break
		}
		if item.ID() != airRuneItemID || item.IsPresetItem() ||
			item.IsUntradeable() || item.IsUnbankable() {
			continue
		}
		take := min(amount, item.Amount())
		amount -= take
		if take >= item.Amount() {
			inv.SetItem(slot, game.NewItem(-1, 0))
		} else {
			item.SetAmount(item.Amount() - take)
			inv.SetItem(slot, item)
		}
	}
	inv.RefreshItems()
}

func (q *idesOfMilk) cowbellRing(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if _, ok := cowbellFind(p, event); !ok {
		return false
	}
	for _, delay := range []int{0, 8, 16} {
		game.SendSoundEffect(p, cowbellBellSound, 1, delay, 1)
	}
	q.cowbellShowMessage(p, "You ring the bell.", chargedCowbellItemID)
	q.api.EmitCustomEvent("ides-of-milk:cowbell-ring", map[string]any{"player": p})
	return true
}

func (q *idesOfMilk) cowbellCharge(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	ref, ok := cowbellFind(p, event)
	if !ok {
		return false
	}
	if cowbellCharges(ref.item) >= cowbellMaxCharges {
		q.cowbellShowMessage(p, "The amulet is already fully charged.", 0)
		return true
	}
	if p.Inventory().GetAmount(airRuneItemID) <= 0 {
		q.cowbellShowMessage(p, "You don't have any Air Runes to charge the amulet with.", 0)
		return true
	}
	if plainAirRunes(p) <= 0 {
		q.cowbellShowMessage(p, "Preset items cannot be used for this.", 0)
		return true
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) {
			if amount <= 0 {
				return
			}
			current, ok := cowbellFind(p, event)
			if !ok {
				return
			}
			used := min(amount, cowbellMaxCharges-cowbellCharges(current.item), plainAirRunes(p))
			if used <= 0 {
				return
			}
			takePlainAirRunes(p, used)
			// Re-find: taking runes may have shifted nothing,
			// but the amulet copy must be current.
			if current, ok = cowbellFind(p, event); ok {
				q.cowbellSetCharges(p, current, cowbellCharges(current.item)+used)
			}
		},
	})
	if p.Session != nil {
		p.Session.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{
			protocol.ScriptArgString("How many Air Runes would you like to add?"),
		}))
	}
	return true
}

func (q *idesOfMilk) cowbellChargeWithRune(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	var amuletID int
	if event.UsedItemID == airRuneItemID {
		amuletID = event.UsedWithItemID
	} else if event.UsedWithItemID == airRuneItemID {
		amuletID = event.UsedItemID
	} else {
		return
	}
	if !cowbellIsAmulet(amuletID) {
		return
	}
	event.Handled = q.cowbellCharge(&plugins.PluginItemActionEvent{
		Player: event.Player, ItemID: amuletID, Slot: -1,
	})
}

func (q *idesOfMilk) cowbellCheck(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	ref, ok := cowbellFind(p, event)
	if !ok {
		return false
	}
	remaining := cowbellCharges(ref.item)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(cowbellChargesVarbit, remaining)
	}
	plural := "s"
	if remaining == 1 {
		plural = ""
	}
	q.cowbellShowMessage(p, fmt.Sprintf("Your cowbell amulet has %d charge%s remaining.", remaining, plural), 0)
	return true
}

func (q *idesOfMilk) cowbellUncharge(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	ref, ok := cowbellFind(p, event)
	if !ok {
		return false
	}
	remaining := cowbellCharges(ref.item)
	if remaining <= 0 {
		return true
	}
	if plainAirRunes(p) == 0 && p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You need a free inventory slot for the Air Runes.")
		return true
	}
	p.Inventory().Adds(airRuneItemID, remaining)
	if current, ok := cowbellFind(p, event); ok {
		q.cowbellSetCharges(p, current, 0)
	}
	return true
}

func (q *idesOfMilk) cowbellTeleport(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	ref, ok := cowbellFind(p, event)
	if !ok {
		return false
	}
	if cowbellCharges(ref.item) <= 0 {
		q.cowbellShowMessage(p, "Your cowbell amulet has no charges remaining.", 0)
		return true
	}
	if !game.CheckTeleportReqs(p, cowbellDestination, 20, "") {
		return true
	}
	amuletID := ref.item.ID()
	game.ConfirmTeleport(p, cowbellDestination, func(item *game.Item) {
		current, ok := cowbellFind(p, event)
		if !ok || cowbellCharges(current.item) <= 0 {
			return
		}
		q.cowbellSetCharges(p, current, cowbellCharges(current.item)-1)
		p.PerformAnimation(cowbellTeleportAnim, 0)
		p.PerformGraphic(cowbellTeleportGraphic, 0, 0)
		game.Teleport(p, cowbellDestination, game.TeleportTypeNormal, func() {
			if q.rt.npcsFunc == nil {
				return
			}
			for _, npc := range q.rt.npcsFunc() {
				if npc == nil || !npc.Location().IsWithinDistance(p.Location(), 10) {
					continue
				}
				name := q.rt.npcDefinitionName(npc.ContentID(), p)
				if name == "Cow" || name == "Cow calf" {
					if name == "Cow calf" {
						npc.ForceChat("M-Moo?")
					} else {
						npc.ForceChat("Moo?")
					}
					break
				}
			}
		}, nil)
	}, 20, game.TeleportConfirmOptions{Item: amuletID})
	return true
}

func (q *idesOfMilk) showEquippedCharges(p *game.Player) {
	if p == nil || p.Equipment() == nil {
		return
	}
	item := p.Equipment().Get(game.AmuletSlot)
	if cowbellIsAmulet(item.ID()) {
		if sender := questSenderOf(p); sender != nil {
			sender.SendVarbit(cowbellChargesVarbit, cowbellCharges(item))
		}
	}
}

func registerIdesOfMilk(rt *runtime, api *plugins.Api) *idesOfMilk {
	q := &idesOfMilk{
		rt: rt, api: api,
		fights:      make(map[*game.Player]*bullArena),
		lampPending: make(map[*game.Player]*idesLampRequest),
	}
	rt.ides = q
	jingle := idesJingle
	scrollItem := secondSampleItemID
	q.quest = rt.registerQuest(api, QuestDef{
		Key:                "the_ides_of_milk",
		Name:               "The Ides of Milk",
		VarpID:             idesVarp,
		HasVarp:            true,
		VarbitID:           idesVarbit,
		HasVarbit:          true,
		StartedValue:       intPtr(idesStageAccepted),
		CompletionValue:    intPtr(idesStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		ScrollItemID:       &scrollItem,
		OtherRewards:       []string{"Access to Brutus' Field", "Gillie's Cowbell Supply"},
		BuildJournal:       q.journal,
	})
	api.PersistAttribute(idesSethTalkedAttr, 0)
	api.PersistAttribute(idesGillieTalkedAttr, 0)
	api.PersistAttribute(idesRewardAttr, 0)
	api.PersistAttribute(idesBestAttr, 0)
	api.PersistAttribute(idesLampUsedAttr, 0)
	api.PersistAttribute(idesStageSchemaAttr, 0)
	api.PersistAttribute(idesDontAskAttr, 0)

	pen := game.NewArea("BullPen", []game.Boundary{
		game.NewBoundary(3259, 3268, 3294, 3301, 0),
	})
	pen.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		if npc, ok := attacker.(*game.NPC); ok && npc != nil && npc.ContentID() == mappedBullNPCID {
			no := false
			return &no
		}
		if npc, ok := target.(*game.NPC); ok && npc != nil && npc.ContentID() == mappedBullNPCID {
			no := false
			return &no
		}
		return nil
	}
	api.RegisterArea(pen)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:menu", q.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:condition", q.handleConditionStep)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("door:toggle", q.claimBullGate)
	api.OnCustomEvent("npc-drops:claim", q.suppressQuestLoot)
	api.OnCustomEvent("ides-of-milk:cowbell-ring", q.ringForBull)
	api.OnObjectInteraction(q.handleObjectInteraction)
	api.OnItemAction(q.handleItemAction)
	api.OnItemOnNpc(q.feedAbyssalPotato, nil)
	api.OnNpcDeath(q.handleNpcDeath)
	api.RegisterNpcCombatMethodProvider([]int{questBrutusNPCID}, func(npc *game.NPC) any {
		return &brutusMethod{q: q}
	}, false)
	api.OnCustomEvent("combat-achievements:personal-best", q.answerBrutusBest)
	// Gap fix (Phase 203): the CA interface's reset button
	// emits combat-achievements:reset-best; nobody listened,
	// so the only stored best (Brutus) could never reset.
	api.OnCustomEvent("combat-achievements:reset-best", q.resetBrutusBest)
	api.OnPlayerLogout(q.handleLogout)
	api.OnPlayerLogin(q.handleLogin)

	// CowbellAmulet.Quest.js
	api.OnItemActionNamed("Cowbell amulet", map[string]plugins.ItemActionHandler{
		"Ring": q.cowbellRing, "Charge": q.cowbellCharge,
		"Teleport": q.cowbellTeleport, "Check": q.cowbellCheck,
		"Uncharge": q.cowbellUncharge,
	}, nil)
	noted := false
	api.OnItemOnItem(q.cowbellChargeWithRune, &plugins.ItemUseFilter{Noted: &noted})
	// Phase 208: equipment:changed is emitted typed
	// (*game.EquipmentChangedEvent); the map shape is the
	// treasure-trails stash re-emit. Both refresh charges.
	api.OnCustomEvent("equipment:changed", func(payload any) {
		switch event := payload.(type) {
		case *game.EquipmentChangedEvent:
			if event != nil {
				q.showEquippedCharges(event.Player)
			}
		case map[string]any:
			if p, ok := event["player"].(*game.Player); ok {
				q.showEquippedCharges(p)
			}
		}
	})
	return q
}
