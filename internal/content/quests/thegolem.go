package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// The Golem (TheGolem.Quest.js, 1,028 lines, members).
// Words come from "The Golem" transcript page; this file
// supplies the variant selector for the clay golem
// (917/918/5134/5135/5136 + the 6277 transform
// placeholder), Elissa (5138) and Curator Haig Halen
// (5214), prose-condition answers, the start hook, soft
// clay repairs, the letter/statuette hunt, the temple
// statue puzzle, the demon's lair and the reprogramming.
//
// Stages (varbit 346 golem_a, varp 437 bits 0-4): 1
// repair golem, 2 open portal, 3 find statuette, 4
// statuette replaced, 5 portal opened, 6 demon dead, 7
// convince golem, 10 complete. Sibling varbits 347
// golem_b, 348 golem_clay, 349-352 statuette facings,
// 353 head open, 354 throne gems, 355 retrieved
// statuette, 356 seen underground; persisted attributes
// replay them after login. The letter (3479,3092) and
// strange implement (2713,4913) are owner floor spawns
// on login / zone enter. Varmen's notes are transcribed
// in thegolem_data.go.

const (
	tgPage          = "The Golem"
	tgVarp          = 437
	tgVarbit        = 346
	tgVarbitB       = 347
	tgVarbitClay    = 348
	tgVarbitHead    = 353
	tgVarbitGems    = 354
	tgVarbitTaken   = 355
	tgVarbitSeen    = 356
	tgStageRepair   = 1
	tgStagePortal   = 2
	tgStageFind     = 3
	tgStageReplaced = 4
	tgStageOpened   = 5
	tgStageDemon    = 6
	tgStageConvince = 7
	tgStageComplete = 10

	tgCraftingLevel = 20
	tgThievingLevel = 25
	tgClayRepairs   = 4

	tgElissaID        = 5138
	tgCuratorID       = 5214
	tgDesertPhoenixID = 5137
	tgGolemChatHead   = 5134

	tgLetterID     = 4615
	tgNotesID      = 4616
	tgCabinetKeyID = 4617
	tgStatuetteID  = 4618
	tgImplementID  = 4619
	tgMushroomID   = 4620
	tgFeatherID    = 4621
	tgInkID        = 4622
	tgQuillID      = 4623
	tgProgramID    = 4624
	tgSoftClayID   = 1761
	tgClayID       = 434
	tgVialID       = 229
	tgPestleID     = 233
	tgPapyrusID    = 970
	tgHammerID     = 2347
	tgChiselID     = 1755
	tgRubyID       = 1603
	tgEmeraldID    = 1605
	tgSapphireID   = 1607

	tgBookcaseID    = 6292
	tgDisplayCaseID = 24626
	tgMushroomsID   = 6311
	tgTempleDoorID  = 6310
	tgSurfaceStairs = 6373
	tgTempleStairs  = 6372
	tgDemonPortalID = 6282

	tgTimelineGroup = 534
	tgLetterGroup   = 220
	tgStudySequence = 6383
	tgBusyVarbit    = 12393

	tgStartHook       = "quest:the-golem:start"
	tgRepairDoneMsgID = "qjXp0f"
	tgLetterAttr      = "quest.the_golem.letter"
	tgClayAttr        = "quest.the_golem.clay"
	tgStatueAttr      = "quest.the_golem.statuettes"
	tgGemsAttr        = "quest.the_golem.throne_gems"
	tgRetrievedAttr   = "quest.the_golem.retrieved_statuette"
	tgSeenAttr        = "quest.the_golem.seen_underground"
	tgHeadOpenAttr    = "quest.the_golem.head_open"
	tgNotesTitle      = "The Ruins of Uzer"
)

var tgGolemIDs = map[int]bool{
	917: true, 918: true, 5134: true, 5135: true, 5136: true, 6277: true,
}

var tgThroneIDs = map[int]bool{6300: true, 6301: true, 6302: true}

type tgAlcove struct {
	slot, objectID, bit, x, y, target int
}

var tgAlcoves = []tgAlcove{
	{0, 6303, 349, 2718, 4899, 1},
	{1, 6304, 350, 2718, 4896, 1},
	{2, 6305, 351, 2725, 4899, 0},
	{3, 6306, 352, 2725, 4896, 2},
}

var tgAlcoveIDs = map[int]bool{
	6303: true, 6304: true, 6305: true, 6306: true,
	6307: true, 6308: true, 6309: true,
}

var tgOwnConditionIDs = map[string]bool{
	"Ji7EyT": true, "1V3-sZ": true, "mZfxeU": true, "LP56DN": true,
	"HuSKOr": true, "1_61bg": true, "V8x72C": true, "cVN5bN": true,
	"TeT63s": true, "0dQN2w": true,
}

var tgLetterLines = []string{
	"", "",
	"Dearest Varmen,",
	"I hope this finds you well. Here are the books you asked for.",
	"There has been an exciting development closer to home --",
	"another city from the same period has been discovered east",
	"of Varrock, and we are starting a huge excavation project",
	"here. I don't know if the museum will be able to finance your",
	"expedition as well as this one, so I fear your current trip will be",
	"the last.",
	"May Saradomin grant you a safe journey home.",
	"Your loving Elissa.",
	"", "", "",
}

type theGolem struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (g *theGolem) letterProgress(p *game.Player) int { return p81Attr(p, tgLetterAttr) }
func (g *theGolem) clayUsed(p *game.Player) int       { return p81Attr(p, tgClayAttr) }

func (g *theGolem) statueValue(p *game.Player, slot int) int {
	return (p81Attr(p, tgStatueAttr) >> (slot * 2)) & 3
}

func (g *theGolem) setStatueValue(p *game.Player, slot, value int) {
	shift := slot * 2
	packed := p81Attr(p, tgStatueAttr)
	p.SetAttribute(tgStatueAttr, (packed&^(3<<shift))|((value&3)<<shift))
}

func tgSetVarbit(p *game.Player, id, value int) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func tgFlagVarbit(p *game.Player, id int, on bool) {
	value := 0
	if on {
		value = 1
	}
	tgSetVarbit(p, id, value)
}

func (g *theGolem) syncVarbits(p *game.Player) {
	tgSetVarbit(p, tgVarbitB, g.letterProgress(p))
	tgSetVarbit(p, tgVarbitClay, g.clayUsed(p))
	for slot := 0; slot < 4; slot++ {
		tgSetVarbit(p, 349+slot, g.statueValue(p, slot))
	}
	tgFlagVarbit(p, tgVarbitHead, p81Flag(p, tgHeadOpenAttr))
	tgFlagVarbit(p, tgVarbitGems, p81Flag(p, tgGemsAttr))
	tgFlagVarbit(p, tgVarbitTaken, p81Flag(p, tgRetrievedAttr))
	tgFlagVarbit(p, tgVarbitSeen, p81Flag(p, tgSeenAttr))
}

func (g *theGolem) ensureGroundItem(p *game.Player, itemID int, tile game.Location) {
	if p81Has(p, itemID, 1) {
		return
	}
	manager := g.api.GetItemOnGroundManager()
	if manager == nil {
		return
	}
	if manager.GetGroundItem(p.Username, itemID, tile) != nil {
		return
	}
	manager.Register(game.NewItemOnGround(
		game.GroundItemSeenByPlayer, p.Username, tile,
		itemID, 1, nil, false, -1, false, nil))
}

func (g *theGolem) ensureSpawns(p *game.Player) {
	if g.letterProgress(p) == 0 {
		g.ensureGroundItem(p, tgLetterID, game.Location{X: 3479, Y: 3092, Z: 0})
	}
	if g.quest.IsStarted(p) && !g.quest.IsComplete(p) {
		g.ensureGroundItem(p, tgImplementID, game.Location{X: 2713, Y: 4913, Z: 0})
	}
}

func tgAlcoveAt(loc game.Location, objectID int, hasLoc bool) (tgAlcove, bool) {
	if hasLoc {
		for _, alcove := range tgAlcoves {
			if absInt(loc.X-alcove.x) <= 1 && absInt(loc.Y-alcove.y) <= 1 {
				return alcove, true
			}
		}
		return tgAlcove{}, false
	}
	for _, alcove := range tgAlcoves {
		if alcove.objectID == objectID {
			return alcove, true
		}
	}
	return tgAlcove{}, false
}

func (g *theGolem) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by talking to the <col=800000>golem</col> in the",
			"ruined city of <col=800000>Uzer</col>, in the desert east of the",
			"<col=800000>Shantay Pass</col>.",
			"",
			"I will need level 20 Crafting and level 25 Thieving.",
		}
	}
	lines := []string{"<str>I have spoken to the golem.</str>"}
	if stage < tgStagePortal {
		lines = append(lines,
			"The <col=800000>golem</col> asked me to repair him with soft clay.",
			"",
			"Repairs done: "+itoa(g.clayUsed(p))+"/"+itoa(tgClayRepairs)+".")
		return lines
	}
	lines = append(lines, "<str>I have repaired the golem.</str>")
	if stage >= tgStageOpened {
		lines = append(lines,
			"<str>The golem asked me to open the portal so it can defeat a demon.</str>",
			"<str>I have opened the portal.</str>")
	} else {
		lines = append(lines,
			"The <col=800000>golem</col> asked me to open the portal so it can",
			"defeat the great demon.")
		switch {
		case stage < tgStageFind:
			lines = append(lines, "I should go down the stairs in <col=800000>Uzer</col> and work out how to open the portal.")
		case !p81Flag(p, tgRetrievedAttr):
			lines = append(lines, "To open the portal I need the missing <col=800000>statuette</col>, which is in the <col=800000>Varrock Museum</col>.")
		case stage < tgStageReplaced:
			lines = append(lines, "I have the missing statuette and should put it back in the temple in <col=800000>Uzer</col>.")
		default:
			lines = append(lines, "I have replaced the statuette and should turn the statuettes to open the door.")
		}
	}
	switch g.letterProgress(p) {
	case 1:
		lines = append(lines, "", "Maybe I should speak to <col=800000>Elissa</col> at the <col=800000>Digsite</col> about the letter I found in Uzer.")
	case 2:
		lines = append(lines, "", "Elissa told me that <col=800000>Varmen's expedition notes</col> are in the library in the <col=800000>Exam Centre</col>.")
	}
	switch {
	case stage == tgStageDemon:
		lines = append(lines, "", "I saw the demon's skeleton in its lair. I should inform the <col=800000>golem</col> that it is dead.")
	case stage >= tgStageConvince:
		lines = append(lines, "",
			"<str>I told the golem that the demon was dead, but it did not believe me!</str>",
			"I should find some way to convince the <col=800000>golem</col> that its task is done.")
	}
	if stage >= tgStageComplete {
		lines = append(lines, "",
			"<str>I reprogrammed the golem so that it knows its task is complete.</str>",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

func (g *theGolem) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := g.quest.GetStage(p)
	switch {
	case tgGolemIDs[npcID]:
		variant := "talking-to-the-golem-to-start-the-quest"
		switch {
		case stage >= tgStageComplete:
			variant = "post-quest-talking-to-the-golem"
		case stage >= tgStageConvince:
			variant = "returning-to-uzer-talking-to-the-golem-again-after-being-told-the-demon-must-be-defeated"
		case stage == tgStageDemon:
			variant = "returning-to-uzer-talking-to-the-golem-after-entering-the-throne-of-the-demon"
		case stage >= tgStageOpened:
			variant = "returning-to-uzer-talking-to-the-golem-after-opening-the-portal"
		case stage >= tgStagePortal:
			variant = "using-the-soft-clay-on-the-golem-talking-to-the-golem-again-after-learning-about-the-demon"
		case stage >= tgStageRepair:
			variant = "talking-to-the-golem-to-start-the-quest-talking-to-the-golem-after-starting-the-quest"
		}
		return p81Variant(tgPage, variant)
	case npcID == tgElissaID:
		switch {
		case stage >= tgStageFind:
			return p81Variant(tgPage, "talking-to-elissa-in-the-digsite-talking-to-elissa-after-reading-varmen-s-notes")
		case g.letterProgress(p) >= 2:
			return p81Variant(tgPage, "talking-to-elissa-in-the-digsite-talking-to-elissa-again-after-learning-where-the-notes-are")
		default:
			return p81Variant(tgPage, "talking-to-elissa-in-the-digsite")
		}
	case npcID == tgCuratorID:
		if g.quest.IsComplete(p) {
			return nil
		}
		if stage < tgStageRepair && !p81Flag(p, tgRetrievedAttr) {
			return nil
		}
		if p81Flag(p, tgRetrievedAttr) || stage >= tgStageReplaced {
			return p81Variant(tgPage, "visiting-the-varrock-museum-talking-to-curator-haig-after-losing-the-statuette")
		}
		return p81Variant(tgPage, "visiting-the-varrock-museum-talking-to-curator-haig-in-the-varrock-museum")
	}
	return nil
}

func (g *theGolem) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	ownsNPC := tgGolemIDs[event.NpcID] || event.NpcID == tgElissaID ||
		event.NpcID == tgCuratorID || event.NpcID == tgDesertPhoenixID
	if !ownsNPC && !tgOwnConditionIDs[event.StepID] {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	has := func(id int) bool { return p81Has(p, id, 1) }
	switch {
	case strings.Contains(value, "not yet learned about the display case"):
		return p81Answer(g.quest.GetStage(p) < tgStageFind)
	case strings.Contains(value, "does not have the key"):
		return p81Answer(!has(tgCabinetKeyID))
	case strings.Contains(value, "already has the statuette"):
		return p81Answer(p81Flag(p, tgRetrievedAttr) || has(tgStatuetteID))
	case strings.Contains(value, "already a statuette in the alcove"):
		return p81Answer(g.quest.GetStage(p) >= tgStageReplaced)
	case strings.Contains(value, "first time the player has entered the portal"):
		return p81Answer(g.quest.GetStage(p) == tgStageOpened)
	case strings.Contains(value, "no chisel"):
		return p81Answer(!has(tgChiselID) || !has(tgHammerID))
	case strings.Contains(value, "already has a phoenix feather or quill pen"):
		return p81Answer(has(tgFeatherID) || has(tgQuillID))
	case strings.Contains(value, "player succeeds"):
		return p81Answer(p.Skills().CurrentLevel(game.SkillThieving) >= tgThievingLevel)
	case strings.Contains(value, "player fails"):
		return p81Answer(p.Skills().CurrentLevel(game.SkillThieving) < tgThievingLevel)
	case strings.Contains(value, "not learned that the demon is dead"):
		return p81Answer(g.quest.GetStage(p) < tgStageDemon)
	}
	return nil
}

func (g *theGolem) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !tgGolemIDs[event.NPCID] || event.Hook != tgStartHook {
		return
	}
	if g.quest.GetStage(event.Player) < tgStageRepair {
		g.quest.SetStage(event.Player, tgStageRepair)
	}
}

var (
	tgNotesLinePattern = regexp.MustCompile(`(?i)notes he made are in the library`)
	tgDemonLinePattern = regexp.MustCompile(`(?i)demon must be defeated.*task incomplete`)
)

func (g *theGolem) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == tgElissaID && tgNotesLinePattern.MatchString(event.Text) {
		if g.letterProgress(p) < 2 {
			p.SetAttribute(tgLetterAttr, 2)
			tgSetVarbit(p, tgVarbitB, 2)
		}
	}
	if tgGolemIDs[event.NPCID] && tgDemonLinePattern.MatchString(event.Text) {
		if g.quest.GetStage(p) == tgStageDemon {
			g.quest.SetStage(p, tgStageConvince)
		}
	}
}

func (g *theGolem) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.StepID == tgRepairDoneMsgID && tgGolemIDs[event.NPCID] {
		if g.quest.GetStage(event.Player) < tgStagePortal {
			g.quest.SetStage(event.Player, tgStagePortal)
		}
	}
}

func (g *theGolem) markSeenUnderground(p *game.Player) {
	if p81Flag(p, tgSeenAttr) {
		return
	}
	p81SetFlag(p, tgSeenAttr, true)
	tgSetVarbit(p, tgVarbitSeen, 1)
}

func (g *theGolem) showLetter(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for index, line := range tgLetterLines {
		sender.SendString(line, (tgLetterGroup<<16)|(index+1))
	}
	sender.SendInterfaceScriptWithArgs(2524,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(tgLetterGroup)
}

func (g *theGolem) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return
	}
	p := event.Player
	switch event.ItemID {
	case tgLetterID:
		g.showLetter(p)
		if g.letterProgress(p) == 0 {
			p.SetAttribute(tgLetterAttr, 1)
			tgSetVarbit(p, tgVarbitB, 1)
		}
		event.Handled = true
	case tgNotesID:
		g.rt.openBook(p, tgNotesTitle, tgNotesPages, nil)
		if g.letterProgress(p) == 2 {
			p.SetAttribute(tgLetterAttr, 3)
			tgSetVarbit(p, tgVarbitB, 3)
		}
		event.Handled = true
	}
}

func (g *theGolem) repairGolem(p *game.Player, npcID int) {
	stage := g.quest.GetStage(p)
	switch {
	case stage <= 0:
		p.SendMessage("Maybe you should ask the golem first!")
		return
	case stage >= tgStagePortal:
		p.SendMessage("You have already repaired the golem.")
		return
	case p.Skills().CurrentLevel(game.SkillCrafting) < tgCraftingLevel:
		p.SendMessage("You need level 20 crafting to repair the golem.")
		return
	case !p81Has(p, tgSoftClayID, 1):
		return
	}
	p81Delete(p, tgSoftClayID, 1)
	used := g.clayUsed(p) + 1
	p.SetAttribute(tgClayAttr, used)
	tgSetVarbit(p, tgVarbitClay, used)
	variants := map[int]string{
		1: "using-the-soft-clay-on-the-golem-after-using-the-first-soft-clay",
		2: "using-the-soft-clay-on-the-golem-after-using-the-second-soft-clay",
		3: "using-the-soft-clay-on-the-golem-after-using-the-third-soft-clay",
		4: "using-the-soft-clay-on-the-golem-after-using-the-fourth-soft-clay",
	}
	if variant, ok := variants[used]; ok {
		g.rt.startTranscript(p, npcID, tgPage, variant, nil)
	}
}

func (g *theGolem) openGolemHead(p *game.Player, npcID int) {
	p81SetFlag(p, tgHeadOpenAttr, true)
	tgSetVarbit(p, tgVarbitHead, 1)
	g.rt.startTranscriptSelect(p, npcID, tgPage,
		"returning-to-uzer-using-the-strange-implement-on-the-golem-without-the-new-instructions",
		nil, func(steps []definition.DialogueStep) []definition.DialogueStep {
			out := steps[:0:0]
			for _, step := range steps {
				if step.ID != "tzrMiL" {
					out = append(out, step)
				}
			}
			return out
		})
}

func (g *theGolem) closeGolemHead(p *game.Player) {
	p81SetFlag(p, tgHeadOpenAttr, false)
	tgSetVarbit(p, tgVarbitHead, 0)
	p.SendMessage("The golem's skull shuts automatically.")
}

func (g *theGolem) completeWhenDialogueEnds(p *game.Player, attempts int) {
	g.rt.p81Later(p, 1, func() {
		if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() && attempts > 0 {
			g.completeWhenDialogueEnds(p, attempts-1)
			return
		}
		g.quest.Complete(p, CompleteOptions{})
		g.rt.p81Later(p, 2, func() { g.closeGolemHead(p) })
	})
}

func (g *theGolem) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !tgGolemIDs[event.NpcID] {
		return
	}
	p := event.Player
	switch event.ItemID {
	case tgSoftClayID:
		event.Handled = true
		g.repairGolem(p, event.NpcID)
	case tgClayID:
		event.Handled = true
		p.SendMessage("The clay is not soft enough to stick to the golem.")
	case tgImplementID:
		event.Handled = true
		if p81Flag(p, tgHeadOpenAttr) {
			p.SendMessage("The golem's head is already open.")
			return
		}
		g.openGolemHead(p, event.NpcID)
	case tgProgramID:
		event.Handled = true
		if !p81Flag(p, tgHeadOpenAttr) {
			p.SendMessage("You can't see a way to put the instructions in the golem's skull.")
			return
		}
		if g.quest.IsComplete(p) {
			p.SendMessage("You have already reprogrammed the golem.")
			return
		}
		if g.quest.GetStage(p) < tgStageConvince {
			return
		}
		p81Delete(p, tgProgramID, 1)
		g.rt.startTranscript(p, event.NpcID, tgPage,
			"returning-to-uzer-after-using-the-strange-implement-on-the-golem-in-uzer-and-adding-the-new-instructions", nil)
		g.completeWhenDialogueEnds(p, 100)
	}
}

func (g *theGolem) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	has := func(id int) bool {
		return event.UsedItemID == id || event.UsedWithItemID == id
	}
	switch {
	case has(tgMushroomID) && has(tgPestleID):
		event.Handled = true
		if !p81Has(p, tgMushroomID, 1) {
			return
		}
		p81Delete(p, tgMushroomID, 1)
		if !p81Has(p, tgVialID, 1) {
			p.SendMessage("You crush the mushroom, but you have no vial to put the dye in and it goes everywhere!")
			return
		}
		p81Delete(p, tgVialID, 1)
		p81Give(p, tgInkID, 1)
		p.SendMessage("You crush the mushroom and pour the juice into a vial.")
	case has(tgInkID) && has(tgFeatherID):
		event.Handled = true
		p81Delete(p, tgInkID, 1)
		p81Delete(p, tgFeatherID, 1)
		p81Give(p, tgQuillID, 1)
		p.SendMessage("You dip the phoenix feather into the dye.")
	case has(tgPapyrusID) && has(tgFeatherID):
		event.Handled = true
		p.SendMessage("You will need some kind of ink to write with.")
	case has(tgPapyrusID) && has(tgQuillID):
		event.Handled = true
		if g.quest.GetStage(p) != tgStageConvince {
			p.SendMessage("You don't know what to write.")
			return
		}
		p81Delete(p, tgPapyrusID, 1)
		p81Give(p, tgProgramID, 1)
		p.SendMessage("You write on the papyrus: YOUR TASK IS DONE")
	}
}

const (
	tgCaseDate        = "3rd Age - yr 3000-4000"
	tgCaseDescription = "This statuette was found in an underground temple in the ruined city of Uzer, which was destroyed late in the 3rd Age, suddenly, due to causes unknown. It probably represents one of the clay golems that the craftsmen of the city built as warriors and servants. The statuette was originally part of a mechanism whose purpose is unknown."
	tgCaseStolen      = "Recently this display was stolen and its whereabouts are unknown."
)

func (g *theGolem) studyDisplayCase(p *game.Player) {
	stolen := p81Flag(p, tgRetrievedAttr)
	text := tgCaseDate + "<br><br>" + tgCaseDescription
	modelChild, modelID := 49, 25576
	if stolen {
		text += "<br><br>" + tgCaseStolen
		modelChild, modelID = 35, 25568
	}
	modelUID := (tgTimelineGroup << 16) | modelChild
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendVarbit(tgBusyVarbit, 1)
	p.PerformAnimation(tgStudySequence, 0)
	sender.SendString(text, (tgTimelineGroup<<16)|2)
	sender.SendString("30", (tgTimelineGroup<<16)|84)
	if p.Session != nil {
		p.Session.SendPacket(protocol.EncodeWidgetSetModel(modelUID, modelID))
	}
	sender.SendClientScript(65,
		game.ClientScriptInt(0), game.ClientScriptInt(5),
		game.ClientScriptInt(0), game.ClientScriptInt(modelUID))
	sender.SendInterfaceScriptWithArgs(2524,
		game.ClientScriptInt(0), game.ClientScriptInt(100))
	sender.SendInterface(tgTimelineGroup)
}

func (g *theGolem) openDisplayCase(p *game.Player) {
	if p81Flag(p, tgRetrievedAttr) || p81Has(p, tgStatuetteID, 1) {
		p.SendMessage("You have already taken the statuette.")
		return
	}
	if p81FreeSlots(p) < 1 {
		p.SendMessage("You do not have enough space for the statuette in your backpack.")
		return
	}
	p81SetFlag(p, tgRetrievedAttr, true)
	tgSetVarbit(p, tgVarbitTaken, 1)
	p81Give(p, tgStatuetteID, 1)
	p.SendMessage("You open the cabinet and retrieve the statuette.")
}

func (g *theGolem) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == tgStatuetteID && tgAlcoveIDs[event.ObjectID]:
		event.Handled = true
		alcove, ok := tgAlcoveAt(event.Location, event.ObjectID, true)
		if !ok || alcove.slot != 3 {
			p.SendMessage("There is already a statuette in this alcove.")
			return
		}
		if g.quest.GetStage(p) >= tgStageReplaced {
			g.rt.startTranscript(p, tgGolemChatHead, tgPage,
				"returning-to-uzer-using-statuette-on-alcove", nil)
			return
		}
		if !p81Has(p, tgStatuetteID, 1) {
			return
		}
		p81Delete(p, tgStatuetteID, 1)
		g.setStatueValue(p, 3, 1)
		tgSetVarbit(p, 352, 1)
		g.rt.startTranscript(p, tgGolemChatHead, tgPage,
			"returning-to-uzer-using-statuette-on-alcove", nil)
		g.quest.SetStage(p, tgStageReplaced)
	case event.ItemID == tgCabinetKeyID && event.ObjectID == tgDisplayCaseID:
		event.Handled = true
		g.openDisplayCase(p)
	case (event.ItemID == tgHammerID || event.ItemID == tgChiselID) && tgThroneIDs[event.ObjectID]:
		event.Handled = true
		if p81Flag(p, tgGemsAttr) {
			p.SendMessage("You have already removed the gems from the throne.")
			return
		}
		if !p81Has(p, tgHammerID, 1) || !p81Has(p, tgChiselID, 1) {
			p.SendMessage("You'll need a chisel as well as a hammer to get the gems.")
			return
		}
		if p81FreeSlots(p) < 6 {
			p.SendMessage("You don't have enough free space to remove all six gems.")
			return
		}
		p81SetFlag(p, tgGemsAttr, true)
		tgSetVarbit(p, tgVarbitGems, 1)
		p81Give(p, tgRubyID, 2)
		p81Give(p, tgEmeraldID, 2)
		p81Give(p, tgSapphireID, 2)
		p.SendMessage("You prise the gems from the demon's throne.")
	}
}

func (g *theGolem) turnStatuette(p *game.Player, alcove tgAlcove) {
	if g.quest.GetStage(p) >= tgStageOpened {
		p.SendMessage("The statuette is now locked in place.")
		return
	}
	current := g.statueValue(p, alcove.slot)
	if alcove.slot == 3 && (current == 0 || current == 3) {
		p.SendMessage("The statuette is missing from this alcove.")
		return
	}
	next := 0
	if alcove.slot == 3 {
		if current == 1 {
			next = 2
		} else {
			next = 1
		}
	} else if current == 1 {
		next = 0
	} else {
		next = 1
	}
	tgSetVarbit(p, alcove.bit, next)
	g.setStatueValue(p, alcove.slot, next)
	facing := "right"
	if next == 1 {
		facing = "left"
	}
	p.SendMessage("You turn the statuette to the " + facing + ".")
	for _, entry := range tgAlcoves {
		if g.statueValue(p, entry.slot) != entry.target {
			return
		}
	}
	p.SendMessage("The door grinds open.")
	g.quest.SetStage(p, tgStageOpened)
}

func (g *theGolem) useTempleDoor(p *game.Player) {
	if g.quest.GetStage(p) < tgStageOpened {
		p.SendMessage("You can't find any way to open the door.")
		return
	}
	p81Move(p, game.Location{X: 2720, Y: 4884, Z: 2})
	g.rt.startTranscript(p, tgGolemChatHead, tgPage,
		"returning-to-uzer-entering-the-portal", nil)
	if g.quest.GetStage(p) == tgStageOpened {
		g.quest.SetStage(p, tgStageDemon)
	}
}

func (g *theGolem) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != tgTempleDoorID {
		return
	}
	stage := g.quest.GetStage(event.Player)
	if stage < tgStageRepair || stage >= tgStageComplete {
		return
	}
	event.Handled = true
	g.useTempleDoor(event.Player)
}

func (g *theGolem) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == tgMushroomsID:
		event.Handled = true
		if !p81Has(p, tgMushroomID, 1) {
			p81Give(p, tgMushroomID, 1)
		}
		p.SendMessage("You pick a mushroom.")
	case event.ObjectID == tgBookcaseID:
		event.Handled = true
		if absInt(event.Location.X-3366) > 2 || absInt(event.Location.Y-3332) > 2 {
			p.SendMessage("You search the bookcase.")
			return
		}
		if g.letterProgress(p) < 2 {
			p.SendMessage("You search the bookcase, but find nothing useful.")
			return
		}
		p.SendMessage("You search the bookcase...")
		if !p81Has(p, tgNotesID, 1) {
			p81Give(p, tgNotesID, 1)
			p.SendMessage("You find Varmen's expedition notes.")
		}
	case event.ObjectID == tgDisplayCaseID:
		option := p81OptionOf(event)
		if strings.Contains(option, "study") {
			event.Handled = true
			g.studyDisplayCase(p)
			return
		}
		if !strings.Contains(option, "open") {
			return
		}
		event.Handled = true
		if !p81Has(p, tgCabinetKeyID, 1) {
			p.SendMessage("The cabinet is locked.")
			return
		}
		g.openDisplayCase(p)
	case tgAlcoveIDs[event.ObjectID]:
		event.Handled = true
		if alcove, ok := tgAlcoveAt(event.Location, event.ObjectID, true); ok {
			g.turnStatuette(p, alcove)
		}
	case event.ObjectID == tgTempleDoorID:
		stage := g.quest.GetStage(p)
		if stage < tgStageRepair || stage >= tgStageComplete {
			return
		}
		event.Handled = true
		g.useTempleDoor(p)
	case event.ObjectID == tgSurfaceStairs:
		event.Handled = true
		p81Move(p, game.Location{X: 2721, Y: 4886, Z: 0})
	case event.ObjectID == tgTempleStairs:
		event.Handled = true
		p81Move(p, game.Location{X: 3492, Y: 3092, Z: 0})
	case event.ObjectID == tgDemonPortalID:
		stage := g.quest.GetStage(p)
		if stage < tgStageDemon || stage >= tgStageComplete {
			return
		}
		event.Handled = true
		p.SendMessage("You step into the portal.")
		p81Move(p, game.Location{X: 2721, Y: 4911, Z: 0})
	}
}

func (g *theGolem) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	action := strings.ToLower(p81NpcOptionOf(event))
	if tgGolemIDs[event.NpcID] && action == "talk-to" {
		if selected := g.selectVariant(&plugins.NpcDialogueContext{Player: p, NpcID: event.NpcID}); selected != nil {
			g.rt.startTranscript(p, event.NpcID, tgPage, selected.Variant, event.NPC)
			return true
		}
		return false
	}
	if event.NpcID == tgCuratorID && action == "talk-to" {
		if g.letterProgress(p) >= 3 && g.quest.GetStage(p) < tgStageFind {
			g.quest.SetStage(p, tgStageFind)
		}
		if p81Flag(p, tgRetrievedAttr) &&
			g.quest.GetStage(p) >= tgStageFind &&
			g.quest.GetStage(p) < tgStageReplaced &&
			!p81Has(p, tgStatuetteID, 1) && p81FreeSlots(p) > 0 {
			p81Give(p, tgStatuetteID, 1)
			p.SendMessage("Curator Haig gives you another statuette from the display case.")
		}
		return false
	}
	if event.NpcID == tgCuratorID && action == "pickpocket" {
		if g.letterProgress(p) < 3 {
			p.SendMessage("The curator doesn't seem to have anything of value.")
			return true
		}
		if g.quest.GetStage(p) < tgStageFind {
			g.quest.SetStage(p, tgStageFind)
		}
		if p81Has(p, tgCabinetKeyID, 1) || p81Flag(p, tgRetrievedAttr) {
			p.SendMessage("You have already taken the display cabinet key.")
			return true
		}
		if p.Skills().CurrentLevel(game.SkillThieving) < tgThievingLevel {
			p.SendMessage("You need level 25 Thieving to pickpocket the curator.")
			return true
		}
		p81Give(p, tgCabinetKeyID, 1)
		p.SendMessage("You pickpocket the curator and take the display cabinet key.")
		return true
	}
	if event.NpcID == tgDesertPhoenixID && strings.Contains(action, "feather") {
		if p81Has(p, tgFeatherID, 1) || p81Has(p, tgQuillID, 1) {
			p.SendMessage("You already have a phoenix tail-feather.")
			return true
		}
		p.SendMessage("You attempt to grab the phoenix's tail-feather.")
		if p.Skills().CurrentLevel(game.SkillThieving) >= tgThievingLevel {
			p81Give(p, tgFeatherID, 1)
			p.SendMessage("You grab the feather and pull your hand back before the phoenix reacts.")
			g.api.EmitCustomEvent("diary:task", map[string]any{
				"player": p, "diary": "desert",
				"task": "steal-a-feather-from-the-desert-phoenix"})
		} else {
			p.SendMessage("You fail to grab the feather.")
			p.SendMessage("You've been stunned!")
		}
		return true
	}
	return false
}

func (g *theGolem) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	g.rt.refreshQuestList(p, false)
	if g.quest.IsComplete(p) && p81Flag(p, tgHeadOpenAttr) {
		g.closeGolemHead(p)
	}
	g.syncVarbits(p)
	g.ensureSpawns(p)
}

func registerTheGolem(rt *runtime, api *plugins.Api) *theGolem {
	g := &theGolem{rt: rt, api: api}
	for _, attr := range []string{
		tgLetterAttr, tgClayAttr, tgStatueAttr, tgGemsAttr,
		tgRetrievedAttr, tgSeenAttr, tgHeadOpenAttr,
	} {
		api.PersistAttribute(attr)
	}
	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_golem",
		Name:            tgPage,
		VarpID:          tgVarp,
		HasVarp:         true,
		VarbitID:        tgVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(tgStageRepair),
		CompletionValue: intPtr(tgStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 1000, Label: "Crafting"},
			{SkillID: game.SkillThieving, Amount: 1000, Label: "Thieving"},
		},
		ScrollItemID: intPtr(tgStatuetteID),
		BuildJournal: g.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCrafting, 1000)
			p.Skills().AddExperiences(game.SkillThieving, 1000)
		},
	})
	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", g.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnItemAction(g.handleItemAction)
	api.OnItemOnItem(g.handleItemOnItem, nil)
	api.OnItemOnNpc(g.handleItemOnNpc, nil)
	api.OnItemOnObject(g.handleItemOnObject, nil)
	api.OnObjectInteraction(g.handleObject)
	api.OnCustomEvent("interface:closed", func(payload any) {
		var player *game.Player
		var interfaceID int
		switch event := payload.(type) {
		case game.InterfaceClosedEvent:
			player, interfaceID = event.Player, event.InterfaceID
		case *game.InterfaceClosedEvent:
			if event != nil {
				player, interfaceID = event.Player, event.InterfaceID
			}
		}
		if player != nil && interfaceID == tgTimelineGroup {
			tgSetVarbit(player, tgBusyVarbit, 0)
		}
	})
	api.OnInterfaceActionButton([]int{(tgTimelineGroup << 16) | 1},
		func(event *plugins.InterfaceActionClickEvent) bool {
			if event != nil && event.Player != nil {
				if sender := p81SenderOf(event.Player); sender != nil {
					sender.SendInterfaceRemoval()
				}
			}
			return true
		})
	api.OnCustomEvent("door:toggle", g.handleDoorToggle)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to":      g.handleNpcInteraction,
		"Pickpocket":   g.handleNpcInteraction,
		"Grab":         g.handleNpcInteraction,
		"Grab-feather": g.handleNpcInteraction,
	})
	api.OnPlayerLogin(g.handleLogin)
	api.OnZoneEnter((&k132aZone{minX: 3465, maxX: 3505, minY: 3075, maxY: 3105, levels: []int{0}}).pluginZone(),
		func(event *plugins.ZoneEvent) {
			if event != nil && event.Player != nil && !event.Player.IsPlayerBot() {
				g.ensureSpawns(event.Player)
			}
		})
	api.OnZoneEnter((&k132aZone{minX: 2706, maxX: 2738, minY: 4881, maxY: 4918, levels: []int{0}}).pluginZone(),
		func(event *plugins.ZoneEvent) {
			if event != nil && event.Player != nil && !event.Player.IsPlayerBot() {
				g.markSeenUnderground(event.Player)
				g.ensureSpawns(event.Player)
			}
		})
	return g
}
