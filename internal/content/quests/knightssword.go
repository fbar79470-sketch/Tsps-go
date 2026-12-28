package quests

import (
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Knight's Sword (KnightsSword.Quest.js, 500
// lines): revision 240 capture and the OSRS Wiki. Words
// come from npc-dialogues.json ("The Knight's Sword" /
// "Squire" / "Thurgo" pages): the Squire starts it,
// Reldo points to Thurgo, a redberry pie earns his
// trust, Sir Vyvin's portrait shows the sword, and
// blurite ore + two iron bars make the replacement.
// This file supplies the variant selector, the
// condition answers, the start hook, the pie/portrait/
// materials hand-overs, Sir Vyvin's cupboard, and the
// completion.

const (
	knightsVarp              = 122
	knightsStageNotStarted   = 0
	knightsStageFindReldo    = 1
	knightsStageFindDwarf    = 2
	knightsStageGavePie      = 3
	knightsStageAskPortrait  = 4
	knightsStageFindPortrait = 5
	knightsStageFindMaterial = 6
	knightsStageComplete     = 7

	squireNPCID   = 4737 // SQUIRE_14
	thurgoNPCID   = 4733
	sirVyvinNPCID = 4736

	portraitItemID     = 666
	bluriteSwordItemID = 667
	bluriteOreItemID   = 668
	redberryPieItemID  = 2325
	ironBarItemID      = 2351

	knightsCupboardClosedID = 2271 // CUPBOARD_8
	knightsCupboardOpenID   = 2272 // CUPBOARD_9
	knightsCupboardAnim     = 536

	knightsSmithingXP = 12725
	knightsJingle     = 153

	knightsGiantDwarfPieAttribute = "quest.giant_dwarf.pie"

	knightsStartHook          = "quest:the-knight-s-sword:start"
	knightsPieHandoverStepID  = "1U_fgy" // "You hand over the pie."
	knightsPortraitGiveStepID = "3_D_pF" // action "Portrait"
	knightsSwordSmithStepID   = "7zBX9C" // "You give the blurite ore and iron bars…"
	knightsSwordHandinStepID  = "7-huYO" // action "Blurite sword"
	knightsPieTailAnchor      = "QZPa_e"

	knightsPageSquire = "Squire"
	knightsPageQuest  = "The Knight's Sword"
	knightsPageThurgo = "Thurgo"

	knightsVariantAfterQuest     = "standard-dialogue-after-the-knight-s-sword"
	knightsVariantSquireStart    = "talking-to-the-squire"
	knightsVariantSquireEarly    = "talking-to-the-squire-talking-to-the-squire-again-after-starting-the-quest-but-before-talking-to-thurgo"
	knightsVariantSquireAfterPie = "talking-to-the-squire-after-giving-thurgo-a-redberry-pie"
	knightsVariantSquireWithPort = "talking-to-the-squire-after-giving-thurgo-a-redberry-pie-talking-to-the-squire-again-after-finding-the-portrait"
	knightsVariantSquireNoPort   = "talking-to-the-squire-after-giving-thurgo-a-redberry-pie-talking-to-the-squire-again-before-finding-the-portrait"
	knightsVariantSquireSword    = "giving-the-sword-to-the-squire"
	knightsVariantSquireNoSword  = "creating-the-sword-talking-to-the-squire-before-making-the-sword"
	knightsVariantThurgoEarly    = "talking-to-the-squire-talking-to-thurgo-before-talking-to-reldo"
	knightsVariantThurgoPie      = "talking-to-thurgo-talking-to-thurgo-with-a-redberry-pie"
	knightsVariantThurgoNoPie    = "talking-to-thurgo-talking-to-thurgo-without-a-redberry-pie"
	knightsVariantThurgoPortrait = "giving-thurgo-the-portrait"
	knightsVariantThurgoNoPort   = "talking-to-thurgo-talking-to-thurgo-again-without-the-portrait"
	knightsVariantSwordMade      = "creating-the-sword-after-the-sword-has-been-made"
	knightsVariantSwordBoth      = "creating-the-sword-giving-both-the-iron-bars-and-blurite-to-thurgo"
	knightsVariantSwordBarsOnly  = "creating-the-sword-talking-to-thurgo-with-only-the-iron-bars"
	knightsVariantSwordOreOnly   = "creating-the-sword-talking-to-thurgo-with-only-the-blurite"
	knightsVariantSwordNone      = "creating-the-sword-talking-to-thurgo-without-the-materials"
	knightsVariantReldo          = "talking-to-reldo"

	knightsStartMessage = "You've started a new quest: <col=081190>The Knight's Sword</col>"
)

var knightsReldoNPCIDs = map[int]bool{4242: true, 4243: true}

// Giant Dwarf dwarven battleaxe ids (axe-repair branch).
var knightsGiantDwarfAxeIDs = []int{5056, 5057, 5058, 5059}

// knightsSword is The Knight's Sword content state.
type knightsSword struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func knightsHasItem(p *game.Player, itemID, amount int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) >= amount
}

func knightsWieldingSword(p *game.Player) bool {
	equipment := p.Equipment()
	return equipment != nil && equipment.ItemAt(game.WeaponSlot).ID() == bluriteSwordItemID
}

func knightsOwnsSword(p *game.Player) bool {
	return knightsHasItem(p, bluriteSwordItemID, 1) || knightsWieldingSword(p)
}

// knightsJournal renders the journal lines by stage
// (buildJournal).
func knightsJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == knightsStageNotStarted {
		return []string{
			"I can start this quest by talking to the <col=800000>Squire</col>",
			"in the courtyard of the <col=800000>White Knights' Castle</col>.",
			"",
			"I need <col=800000>level 10 Mining</col> to obtain blurite ore.",
		}
	}
	lines := []string{"<str>I agreed to help replace Sir Vyvin's lost family sword.</str>", ""}
	switch {
	case stage == knightsStageFindReldo:
		lines = append(lines, "I should ask <col=800000>Reldo</col> in Varrock Palace about Imcando dwarves.")
	case stage == knightsStageFindDwarf:
		lines = append(lines,
			"Reldo said an Imcando dwarf lives on Asgarnia's southern peninsula.",
			"A <col=800000>redberry pie</col> may help me earn his trust.")
	case stage == knightsStageGavePie:
		lines = append(lines, "I earned <col=800000>Thurgo's</col> trust. I should ask him to make the sword.")
	case stage == knightsStageAskPortrait:
		lines = append(lines, "Thurgo needs a picture. I should ask the <col=800000>Squire</col> where to find one.")
	case stage == knightsStageFindPortrait:
		if knightsHasItem(p, portraitItemID, 1) {
			lines = append(lines,
				"<str>I found Sir Vyvin's portrait showing the sword.</str>",
				"I should take it to <col=800000>Thurgo</col>.")
		} else {
			lines = append(lines,
				"I need the <col=800000>portrait</col> from the cupboard in Sir Vyvin's room.",
				"I must search it while Sir Vyvin is distracted.")
		}
	case stage == knightsStageFindMaterial:
		if knightsOwnsSword(p) {
			lines = append(lines,
				"<str>Thurgo made the replacement blurite sword.</str>",
				"I should return it to the <col=800000>Squire</col>.")
		} else {
			lines = append(lines,
				"Thurgo needs <col=800000>one blurite ore</col> and <col=800000>two iron bars</col>.",
				"Blurite is found in the icy cave beneath the cliffs near his home.")
		}
	case stage >= knightsStageComplete:
		lines = append(lines,
			"<str>Thurgo made a replacement and I returned it to the Squire.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

// knightsReward grants the completion reward: 12,725
// Smithing XP (reward).
func knightsReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillSmithing, knightsSmithingXP)
	}
}

// metThurgo reports whether the player already met
// Thurgo (Giant Dwarf complete, or its pie attribute).
func (k *knightsSword) metThurgo(p *game.Player) bool {
	request := map[string]any{"player": p, "key": "the_giant_dwarf", "complete": false}
	k.rt.emitEvent("quest:is-complete", request)
	complete, _ := request["complete"].(bool)
	if complete {
		return true
	}
	switch value := p.GetAttribute(knightsGiantDwarfPieAttribute).(type) {
	case bool:
		return value
	case nil:
		return false
	default:
		return attrInt(value) != 0
	}
}

// selectVariant picks each NPC's conversation by stage
// and carried items (selectVariant).
func (k *knightsSword) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player := ctx.Player
	stage := k.quest.GetStage(player)

	if ctx.NpcID == squireNPCID {
		switch {
		case stage >= knightsStageComplete:
			return plugins.DialogueVariantOnPage(knightsPageSquire, knightsVariantAfterQuest)
		case stage == knightsStageNotStarted:
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireStart)
		case stage <= knightsStageFindDwarf:
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireEarly)
		case stage <= knightsStageAskPortrait:
			// Keep old stage-3 saves resumable; the line
			// callback commits the portrait request.
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireAfterPie)
		case stage == knightsStageFindPortrait:
			if knightsHasItem(player, portraitItemID, 1) {
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireWithPort)
			}
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireNoPort)
		default:
			if knightsOwnsSword(player) {
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireSword)
			}
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSquireNoSword)
		}
	}

	if ctx.NpcID == thurgoNPCID {
		switch {
		case stage == knightsStageNotStarted:
			return nil
		case stage >= knightsStageComplete:
			return plugins.DialogueVariantOnPage(knightsPageThurgo, knightsVariantAfterQuest)
		case stage == knightsStageFindReldo:
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantThurgoEarly)
		case stage == knightsStageFindDwarf:
			if knightsHasItem(player, redberryPieItemID, 1) {
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantThurgoPie)
			}
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantThurgoNoPie)
		case stage <= knightsStageFindPortrait:
			if stage == knightsStageFindPortrait && knightsHasItem(player, portraitItemID, 1) {
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantThurgoPortrait)
			}
			return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantThurgoNoPort)
		default:
			// Stage 6: pick by what the player carries.
			if knightsOwnsSword(player) {
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSwordMade)
			}
			hasBars := knightsHasItem(player, ironBarItemID, 2)
			hasOre := knightsHasItem(player, bluriteOreItemID, 1)
			switch {
			case hasBars && hasOre:
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSwordBoth)
			case hasBars:
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSwordBarsOnly)
			case hasOre:
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSwordOreOnly)
			default:
				return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantSwordNone)
			}
		}
	}

	if knightsReldoNPCIDs[ctx.NpcID] && stage == knightsStageFindReldo {
		return plugins.DialogueVariantOnPage(knightsPageQuest, knightsVariantReldo)
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions (answerCondition).
func (k *knightsSword) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player := event.Player
	value := strings.ToLower(event.Text)
	answer := func(b bool) *bool { return &b }
	if event.NpcID == squireNPCID {
		switch {
		case strings.Contains(value, "hasn't met thurgo"):
			return answer(!k.metThurgo(player))
		case strings.Contains(value, "already met thurgo"):
			return answer(k.metThurgo(player))
		case strings.Contains(value, "without 10 mining"):
			if strings.Contains(value, "20 combat") {
				return answer(false) // The menu hook supplies the warning once.
			}
			mining := 0
			if skills := player.Skills(); skills != nil {
				mining = skills.CurrentLevel(game.SkillMining)
			}
			return answer(mining < 10)
		case strings.Contains(value, "wielding the sword"):
			return answer(knightsWieldingSword(player))
		case strings.Contains(value, "sword is in the player's inventory"):
			return answer(knightsHasItem(player, bluriteSwordItemID, 1))
		}
		return nil
	}
	if event.NpcID == thurgoNPCID {
		switch {
		case strings.Contains(value, "hasn't already met thurgo"):
			return answer(!k.metThurgo(player))
		case strings.Contains(value, "already met thurgo"):
			return answer(k.metThurgo(player))
		}
	}
	return nil
}

// handleStartHook starts the quest on the accepted
// start hook, skipping Reldo when Thurgo is known.
func (k *knightsSword) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != squireNPCID || event.Hook != knightsStartHook {
		return
	}
	if k.quest.GetStage(event.Player) >= knightsStageFindReldo {
		return
	}
	stage := knightsStageFindReldo
	if k.metThurgo(event.Player) {
		stage = knightsStageFindDwarf
	}
	k.quest.SetStage(event.Player, stage)
	event.Player.SendMessage(knightsStartMessage)
}

// handleLine commits the Reldo, picture-request and
// portrait-search stage advances (handleQuestLine).
func (k *knightsSword) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if knightsReldoNPCIDs[event.NPCID] &&
		strings.HasPrefix(event.Text, "Well, not totally random.") &&
		k.quest.GetStage(player) == knightsStageFindReldo {
		event.Before = func() { k.quest.SetStage(player, knightsStageFindDwarf) }
	}
	if event.NPCID == thurgoNPCID &&
		k.quest.GetStage(player) == knightsStageGavePie &&
		strings.Contains(event.Text, "Could you bring me a picture") {
		event.Before = func() { k.quest.SetStage(player, knightsStageAskPortrait) }
	}
	if event.NPCID == squireNPCID &&
		event.Text == "Ok, I'll try and get that then." &&
		k.quest.GetStage(player) >= knightsStageGavePie &&
		k.quest.GetStage(player) <= knightsStageAskPortrait {
		event.Before = func() { k.quest.SetStage(player, knightsStageFindPortrait) }
	}
}

// warnBeforeStart warns below Mining 10 / combat 20
// before the start menu (warnBeforeStart).
func (k *knightsSword) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != squireNPCID {
		return
	}
	if !strings.Contains(event.Prompt, "Start The Knight's Sword") {
		return
	}
	mining, combat := 0, 0
	if skills := event.Player.Skills(); skills != nil {
		mining = skills.CurrentLevel(game.SkillMining)
		combat = skills.CombatLevel()
	}
	switch {
	case mining < 10 && combat < 20:
		event.Warning = "Before starting this quest, be aware that one or more of your skill levels are lower than what is required to fully complete it. Your combat level is also lower than the recommended level of 20."
	case mining < 10:
		event.Warning = "Before starting this quest, be aware that one or more of your skill levels are lower than what is required to fully complete it."
	case combat < 20:
		event.Warning = "Before starting this quest, be aware that your combat level is lower than the recommended level of 20."
	}
}

// knightsFindTail returns the steps after the step
// with the given id, searching nested option steps
// (findTail); nil when the anchor is missing.
func knightsFindTail(steps []definition.DialogueStep, id string) []definition.DialogueStep {
	for i := range steps {
		if steps[i].ID == id {
			return steps[i+1:]
		}
		for _, option := range steps[i].Options {
			if tail := knightsFindTail(option.Steps, id); tail != nil {
				return tail
			}
		}
	}
	return nil
}

// giantDwarfOwnsThurgo reports whether Giant Dwarf
// owns Thurgo while its axe-repair branch is active
// and the player holds the axe.
func (k *knightsSword) giantDwarfOwnsThurgo(p *game.Player) bool {
	started := map[string]any{"player": p, "key": "the_giant_dwarf", "started": false}
	k.rt.emitEvent("quest:is-started", started)
	if isStarted, _ := started["started"].(bool); !isStarted {
		return false
	}
	complete := map[string]any{"player": p, "key": "the_giant_dwarf", "complete": false}
	k.rt.emitEvent("quest:is-complete", complete)
	if isComplete, _ := complete["complete"].(bool); isComplete {
		return false
	}
	for _, itemID := range knightsGiantDwarfAxeIDs {
		if knightsHasItem(p, itemID, 1) {
			return true
		}
	}
	return false
}

// thurgoTalkTo replays the sword-request tail at stage
// 3 without a second pie (thurgoTalkTo): a pie handover
// sets stage 3 before the captured tail is shown, so a
// cancel/logout before it resumes here.
func (k *knightsSword) thurgoTalkTo(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != thurgoNPCID ||
		k.quest.GetStage(event.Player) != knightsStageGavePie {
		return false
	}
	if k.giantDwarfOwnsThurgo(event.Player) {
		return false
	}
	k.rt.startTranscriptSelect(event.Player, thurgoNPCID, knightsPageQuest,
		knightsVariantThurgoPie, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if tail := knightsFindTail(steps, knightsPieTailAnchor); tail != nil {
				return tail
			}
			return []definition.DialogueStep{}
		})
	return true
}

// feedThurgo plays the pie hand-over box sequence, then
// the sword-request tail (feedThurgo).
func (k *knightsSword) feedThurgo(event *game.NpcDialogueActionEvent) {
	player := event.Player
	event.Handled = true
	if k.quest.GetStage(player) != knightsStageFindDwarf ||
		!knightsHasItem(player, redberryPieItemID, 1) {
		event.End = true
		return
	}
	if inv := player.Inventory(); inv != nil {
		inv.DeleteNumber(redberryPieItemID, 1)
	}
	k.quest.SetStage(player, knightsStageGavePie)
	manager := player.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewItemStatementDialogue(0, redberryPieItemID, "You hand over the pie.<br> <br> "))
	manager.StartDialogues(chain)
	current := manager.GetCurrent()
	valid := func() bool {
		return player.IsRegistered() && manager.GetCurrent() == current
	}
	disableContinue := func() {
		if sender := questSenderOf(player); sender != nil {
			sender.SendInterfaceFlagsRange(193<<16, -1, -1, 0)
			sender.SendInterfaceScriptWithArgs(2868, game.ClientScriptString(""))
		}
	}
	disableContinue()
	scheduleLater(k.rt, 3, func() {
		if !valid() {
			return
		}
		game.SendItemStatementDialogue(player, redberryPieItemID,
			"You hand over the pie.<br>Thurgo eats the pie.<br> ")
		disableContinue()
	})
	scheduleLater(k.rt, 9, func() {
		if !valid() {
			return
		}
		done := game.NewDialogueChainBuilder()
		done.Add(game.NewItemStatementDialogue(0, redberryPieItemID,
			"You hand over the pie.<br>Thurgo eats the pie.<br>Thurgo pats his stomach."))
		done.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			k.rt.startTranscriptSelect(player, thurgoNPCID, knightsPageQuest,
				knightsVariantThurgoPie, nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if tail := knightsFindTail(steps, knightsPieTailAnchor); tail != nil {
						return tail
					}
					return []definition.DialogueStep{}
				})
		})))
		manager.StartDialogues(done)
	})
}

// handleAction runs the pie/portrait/materials/sword
// hand-overs (handleDialogueAction).
func (k *knightsSword) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	inv := player.Inventory()

	if event.NPCID == thurgoNPCID {
		switch event.StepID {
		case knightsPieHandoverStepID:
			k.feedThurgo(event)
		case "4UKOc3":
			event.Box = &game.NpcDialogueBox{Statement: true}
		case "KYiD0w":
			if !knightsHasItem(player, portraitItemID, 1) {
				event.End = true
				return
			}
			event.Text = "You give the portrait to Thurgo. Thurgo studies the portrait."
			event.Box = &game.NpcDialogueBox{Items: []int{portraitItemID}}
		case knightsPortraitGiveStepID:
			if k.quest.GetStage(player) != knightsStageFindPortrait ||
				!knightsHasItem(player, portraitItemID, 1) {
				event.End = true
				event.Handled = true
				return
			}
			if inv != nil {
				inv.DeleteNumber(portraitItemID, 1)
			}
			k.quest.SetStage(player, knightsStageFindMaterial)
			event.Handled = true
		case knightsSwordSmithStepID:
			if k.quest.GetStage(player) != knightsStageFindMaterial ||
				!knightsHasItem(player, bluriteOreItemID, 1) ||
				!knightsHasItem(player, ironBarItemID, 2) ||
				knightsOwnsSword(player) {
				event.End = true
				return
			}
			event.Box = &game.NpcDialogueBox{Items: []int{bluriteSwordItemID}}
			if inv != nil {
				inv.DeleteNumber(bluriteOreItemID, 1)
				inv.DeleteNumber(ironBarItemID, 2)
				inv.Adds(bluriteSwordItemID, 1)
			}
			// Leave handled false so the message shows.
		}
		return
	}

	if event.NPCID == squireNPCID && event.StepID == "40MG6g" {
		event.Box = &game.NpcDialogueBox{Statement: true}
		return
	}
	if event.NPCID == squireNPCID && event.StepID == knightsSwordHandinStepID {
		event.Handled = true
		event.End = true
		if k.quest.GetStage(player) != knightsStageFindMaterial ||
			!knightsHasItem(player, bluriteSwordItemID, 1) {
			return
		}
		if inv != nil {
			inv.DeleteNumber(bluriteSwordItemID, 1)
		}
		k.quest.Complete(player, CompleteOptions{})
		event.Handled = true
		event.End = true
	}
}

// searchCupboard hands over the portrait once the
// squire has pointed to it, while Sir Vyvin is not
// watching (searchCupboard).
func (k *knightsSword) searchCupboard(player *game.Player) {
	if k.quest.GetStage(player) < knightsStageFindPortrait || k.quest.IsComplete(player) {
		player.SendMessage("There is just a load of junk in here.")
		return
	}
	if knightsHasItem(player, portraitItemID, 1) {
		player.SendMessage("You have already taken the portrait.")
		return
	}
	if inv := player.Inventory(); inv == nil || inv.IsFull() {
		player.SendMessage("You need a free inventory space.")
		return
	}
	if k.rt.npcsFunc != nil {
		for _, npc := range k.rt.npcsFunc() {
			if npc == nil || npc.ID != sirVyvinNPCID {
				continue
			}
			at := npc.Location()
			if at.Z != 2 || at.X < 2983 || at.X > 2989 || at.Y < 3333 || at.Y > 3337 {
				continue
			}
			dx, dy := npc.GetFace().Dx(), npc.GetFace().Dy()
			if target := npc.GetInteractingMobile(); target != nil {
				loc := target.Location()
				dx, dy = loc.X-at.X, loc.Y-at.Y
			} else if face, ok := npc.PositionToFace(); ok {
				dx, dy = face.X-at.X, face.Y-at.Y
			}
			here := player.Location()
			if (here.X-at.X)*dx+(here.Y-at.Y)*dy >= 0 {
				player.SendMessage("You can't search the cupboard while Sir Vyvin is watching you.")
				return
			}
		}
	}
	manager := player.GetDialogueManager()
	if manager == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, "You find a small portrait in here which you take."))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		if !knightsHasItem(player, portraitItemID, 1) &&
			k.quest.GetStage(player) >= knightsStageFindPortrait &&
			!k.quest.IsComplete(player) {
			if inv := player.Inventory(); inv != nil && !inv.IsFull() {
				inv.Adds(portraitItemID, 1)
			} else if inv != nil {
				inv.Full()
			}
		}
		manager.Reset()
	})))
	manager.StartDialogues(chain)
}

// openCupboard swaps Sir Vyvin's cupboard to its open
// model (openCupboard).
func (k *knightsSword) openCupboard(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != knightsCupboardClosedID {
		return false
	}
	event.Player.PerformAnimation(knightsCupboardAnim, 0)
	replaceQuestObject(k.api, event.Object, knightsCupboardOpenID)
	return true
}

// searchCupboardObject searches the open cupboard.
func (k *knightsSword) searchCupboardObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != knightsCupboardOpenID {
		return false
	}
	k.searchCupboard(event.Player)
	return true
}

// shutCupboard swaps the cupboard back to closed.
func (k *knightsSword) shutCupboard(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != knightsCupboardOpenID {
		return false
	}
	replaceQuestObject(k.api, event.Object, knightsCupboardClosedID)
	return true
}

// handleItemOnNpc starts the hand-over conversation
// for quest items used on Thurgo/the Squire.
func (k *knightsSword) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	stage := k.quest.GetStage(player)
	variant := ""
	switch {
	case event.NpcID == thurgoNPCID && event.ItemID == portraitItemID &&
		stage == knightsStageFindPortrait:
		variant = knightsVariantThurgoPortrait
	case event.NpcID == thurgoNPCID && event.ItemID == redberryPieItemID &&
		stage == knightsStageFindDwarf:
		variant = knightsVariantThurgoPie
	case event.NpcID == thurgoNPCID &&
		(event.ItemID == bluriteOreItemID || event.ItemID == ironBarItemID) &&
		stage == knightsStageFindMaterial:
		if choice := k.selectVariant(&plugins.NpcDialogueContext{
			Player: player, NpcID: thurgoNPCID,
		}); choice != nil {
			variant = choice.Variant
		}
	case event.NpcID == squireNPCID && event.ItemID == bluriteSwordItemID &&
		stage == knightsStageFindMaterial:
		variant = knightsVariantSquireSword
	}
	if variant == "" {
		return
	}
	event.Handled = true
	k.rt.startTranscript(player, event.NpcID, knightsPageQuest, variant, event.Target)
}

// registerKnightsSword registers The Knight's Sword
// and its hooks (registerKnightsSwordQuest).
func registerKnightsSword(rt *runtime, api *plugins.Api) *knightsSword {
	jingle := knightsJingle
	scrollItem := bluriteSwordItemID
	k := &knightsSword{rt: rt, api: api}
	k.quest = rt.registerQuest(api, QuestDef{
		Key:                "the_knights_sword",
		Name:               "The Knight's Sword",
		VarpID:             knightsVarp,
		HasVarp:            true,
		StartedValue:       intPtr(knightsStageFindReldo),
		CompletionValue:    intPtr(knightsStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillSmithing, Amount: knightsSmithingXP, Label: "Smithing"}},
		ScrollItemID:       &scrollItem,
		BuildJournal:       knightsJournal,
		OnReward:           knightsReward,
	})
	api.OnNpcDialogueVariant(k.selectVariant)
	api.OnNpcDialogueCondition(k.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", k.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", k.handleLine)
	api.OnCustomEvent("npc-dialogue:menu", k.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:action", k.handleAction)
	api.OnObjectInteractionNamed("Cupboard", map[string]plugins.ObjectInteractionHandler{
		"Open":   k.openCupboard,
		"Search": k.searchCupboardObject,
		"Shut":   k.shutCupboard,
	})
	api.OnNpcInteraction("Thurgo", map[string]plugins.NpcInteractionHandler{
		"Talk-to": k.thurgoTalkTo,
	})
	api.OnItemOnNpc(k.handleItemOnNpc, nil)
	return k
}
