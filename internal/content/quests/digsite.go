package quests

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Dig Site (DigSite.Quest.js, 586 lines). Words
// come from "The Dig Site" transcript page; this file
// supplies variant selection for the examiners, the
// three students, the researcher, Terry Balando, the
// curator, the panning guide, the workmen and Doug
// Deeping, the start hook (25 Thieving / 10 Herblore /
// 10 Agility), prose conditions, and the exam/discovery
// stage progression. The letter loop (unstamped 682 ->
// curator stamps -> sealed 683 -> examiner takes it) is
// kept in two attributes. Side content in-file: the
// teddy bush and panning (tea permission, tray, mud
// reward table).
//
// Stages (varp 131): 1 started, 2-4 passed the three
// exams, 7 chemical compound, 8 ancient talisman, 9
// complete. Upstream gaps carried: the exams are
// sign-the-certificate (talking to the stage's student),
// and the digging/winch/explosive minigames are not
// simulated — Terry's progress and the temple discovery
// are driven by the certificates and compound steps.

const (
	digPage      = "The Dig Site"
	digVarp      = 131
	digStartHook = "quest:the-dig-site:start"

	digStageStarted  = 1
	digStageExams    = 4
	digStageCompound = 7
	digStageTalisman = 8
	digStageComplete = 9

	digStudentGreenNPC  = 3632
	digStudentPurpleNPC = 3633
	digStudentOrangeNPC = 3634
	digResearcherNPC    = 3638
	digTerryNPC         = 3639
	digCuratorNPC       = 5214
	digPanningGuideNPC  = 3640
	digDougNPC          = 3629

	digCert1Item       = 691
	digCert2Item       = 692
	digCert3Item       = 693
	digCompoundItem    = 707
	digTalismanItem    = 681
	digTrowelItem      = 676
	digUnstampedItem   = 682
	digStampedItem     = 683
	digTeaItem         = 1978
	digEmptyTrayItem   = 677
	digNuggetsTrayItem = 678
	digMudTrayItem     = 679
	digTeddyItem       = 673
	digCoinsItem       = 995
	digNuggetsItem     = 680
	digOysterItem      = 407
	digOpalItem        = 1625
	digJadeItem        = 1627
	digSpecialCupItem  = 672
	digBushObject      = 2358
	digCompleteAction  = "NwSdYK"
	digStampedAttr     = "quest.the_dig_site.letter_stamped"
	digDeliveredAttr   = "quest.the_dig_site.letter_delivered"
	digPanningAttr     = "dig-site:panning-permission"
	digPanningVarbit   = 2544
	digGuideVariant    = "the-first-exam-the-student-in-the-orange-shirt-talking-to-the-panning-guide"
	digTeaThanks       = "Ah! Lovely! You can't beat a good cuppa... You're free to pan all you want."
	digNettleTeaThanks = "Urg! Is that what you call tea? Oh well, I suppose it will do; you can pan all you want."
	digSearchAnimation = 832
	digPanAnimation    = 4593
	digEmptyTrayExpr   = 554
	digFullTrayExpr    = 576
	digMiningXP        = 15300
	digHerbloreXP      = 2000
)

var (
	digExaminerNPCs = map[int]bool{3635: true, 3636: true, 3637: true}
	digWorkmanNPCs  = map[int]bool{3628: true, 3630: true, 3631: true}
	digNettleTeas   = []int{4239, 4240, 4242, 4243, 4245, 4246}
	digCertificates = map[int]int{
		digStageStarted:     digCert1Item,
		digStageStarted + 1: digCert2Item,
		digStageStarted + 2: digCert3Item,
	}
	// Panning tray (mud) reward table out of 40 rolls:
	// cumulative end, item, message, box item (0 = item).
	digPanRewards = []struct {
		end, itemID, boxID int
		text               string
	}{
		{4, digCoinsItem, 0, "You find some coins within the mud."},
		{8, digNuggetsItem, digNuggetsTrayItem, "You find some gold nuggets within the mud."},
		{11, digOysterItem, 0, "You find an oyster within the mud!"},
		{14, digOpalItem, 0, "You find a gem within the mud!"},
		{17, digJadeItem, 0, "You find a gem within the mud!"},
		{20, digSpecialCupItem, 0, "You find a special cup in the mud."},
	}
)

type digSite struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	panning map[*game.Player]bool
	// randRoll is the tray-search roll (tests pin it).
	randRoll func() int
}

func (q *digSite) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *digSite) delivered(p *game.Player) bool {
	return p83AttrBool(p, digDeliveredAttr)
}
func (q *digSite) stamped(p *game.Player) bool {
	return p83AttrBool(p, digStampedAttr)
}
func (q *digSite) canPan(p *game.Player) bool {
	return p83AttrBool(p, digPanningAttr)
}
func (q *digSite) holdsLetter(p *game.Player) bool {
	return p83Held(p, digUnstampedItem, 1) || p83Held(p, digStampedItem, 1)
}
func (q *digSite) awaitingLetter(p *game.Player) bool {
	return q.stage(p) == digStageStarted && !q.delivered(p)
}

func (q *digSite) giveLetter(p *game.Player, itemID int) {
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space for the letter.")
		return
	}
	p.Inventory().Adds(itemID, 1)
}

func (q *digSite) stampLetter(p *game.Player) {
	if p83Held(p, digUnstampedItem, 1) {
		p.Inventory().DeleteNumber(digUnstampedItem, 1)
		p.Inventory().Adds(digStampedItem, 1)
	}
	p.SetAttribute(digStampedAttr, true)
}

func (q *digSite) deliverLetter(p *game.Player) {
	p.Inventory().DeleteNumber(digStampedItem, 1)
	p.SetAttribute(digDeliveredAttr, true)
}

func (q *digSite) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= digStageComplete:
		return []string{
			"<str>I passed the Dig Site examinations.</str>",
			"<str>I uncovered an ancient altar beneath the Dig Site.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= digStageTalisman:
		return []string{
			"Terry Balando has asked me to investigate the dig shafts.",
			"I should bring the <col=800000>ancient talisman</col> to the museum curator.",
		}
	case stage >= digStageExams:
		return []string{
			"I passed the three examinations.",
			"I should speak to <col=800000>Terry Balando</col> at the Exam Centre.",
		}
	case q.awaitingLetter(p):
		if q.stamped(p) {
			return []string{
				"The curator stamped my letter of recommendation.",
				"I should take it back to the <col=800000>Examiner</col>.",
			}
		}
		return []string{
			"The examiner gave me a letter of recommendation.",
			"I should get it stamped by the <col=800000>Curator</col> of Varrock's museum.",
		}
	case stage >= digStageStarted:
		return []string{
			"The examiner wants proof that I studied the Dig Site.",
			"I should interview all <col=800000>three students</col>.",
		}
	default:
		return []string{
			"I can start this quest by talking to an <col=800000>Examiner</col> in the <col=800000>Exam Centre</col> south of the <col=800000>Digsite</col>.",
		}
	}
}

func (q *digSite) questStarted(p *game.Player, key string) bool {
	quest := q.rt.byKey[key]
	return quest != nil && quest.IsStarted(p)
}

func (q *digSite) questComplete(p *game.Player, key string) bool {
	quest := q.rt.byKey[key]
	return quest != nil && quest.IsComplete(p)
}

func (q *digSite) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := plugins.DialogueVariant
	switch {
	case digExaminerNPCs[ctx.NpcID]:
		switch {
		case stage == 0:
			return variant("starting-the-quest")
		case q.awaitingLetter(p):
			if !p83Held(p, digStampedItem, 1) {
				return variant("starting-the-quest-talking-to-an-examiner-again")
			}
			q.deliverLetter(p)
			return variant("the-first-exam-taking-the-exam")
		case stage == digStageStarted:
			return variant("the-first-exam-taking-the-exam-repeating-the-exam")
		case stage < digStageExams:
			return variant("the-first-exam-taking-the-exam")
		case stage < digStageCompound:
			return variant("the-second-exam")
		case stage < digStageTalisman:
			return variant("the-third-exam")
		default:
			return variant("the-third-exam-talking-to-the-examiner-again")
		}
	case ctx.NpcID == digStudentGreenNPC ||
		ctx.NpcID == digStudentPurpleNPC ||
		ctx.NpcID == digStudentOrangeNPC:
		// Each student signs one certificate; talking to
		// the stage's student stands in for the exam.
		right := (ctx.NpcID == digStudentGreenNPC && stage == digStageStarted) ||
			(ctx.NpcID == digStudentPurpleNPC && stage == digStageStarted+1) ||
			(ctx.NpcID == digStudentOrangeNPC && stage == digStageStarted+2)
		if certificate, ok := digCertificates[stage]; ok && right &&
			!q.awaitingLetter(p) {
			if p.Inventory().GetFreeSlots() < 1 {
				p.SendMessage("You don't have enough inventory space for the certificate.")
			} else {
				p.Inventory().Adds(certificate, 1)
				p.SendMessage("The student signs your certificate.")
				q.quest.SetStage(p, stage+1)
			}
		}
		switch stage {
		case digStageStarted:
			return variant("the-first-exam-the-student-in-the-green-top-asking-the-student-for-help")
		case digStageStarted + 1:
			return variant("the-first-exam-the-student-in-the-purple-skirt-asking-the-student-for-help")
		case digStageStarted + 2:
			return variant("the-first-exam-the-student-in-the-orange-shirt-asking-the-student-for-help")
		default:
			return variant("the-first-exam-the-student-in-the-green-top-talking-to-the-student-again")
		}
	case ctx.NpcID == digResearcherNPC:
		switch {
		case stage < digStageExams:
			return variant("the-first-exam-talking-to-the-researcher-before-completing-the-first-exam")
		case stage < digStageCompound:
			return variant("the-second-exam-talking-to-the-researcher")
		case stage < digStageTalisman:
			return variant("the-third-exam-talking-to-the-researcher")
		default:
			return variant("making-a-discovery-talking-to-the-researcher")
		}
	case ctx.NpcID == digTerryNPC:
		// Terry is Desert Treasure I's translator once
		// its etchings chain has started and The Dig
		// Site is not active (upstream registers DT
		// first and its selector yields while Dig Site
		// is active; Go registration order is the
		// reverse, so the yield lives here).
		if q.questStarted(p, "desert_treasure_i") &&
			!q.questComplete(p, "desert_treasure_i") &&
			!(stage >= digStageStarted && stage < digStageComplete) {
			return nil
		}
		switch {
		case stage == digStageExams:
			// No certificate check: a lost one can't stop
			// him. Any held still go.
			var certificates []int
			for _, id := range []int{digCert1Item, digCert2Item, digCert3Item} {
				if p83Held(p, id, 1) {
					certificates = append(certificates, id)
				}
			}
			if p.Inventory().GetFreeSlots()+len(certificates) < 1 {
				p.SendMessage("You don't have enough inventory space for the compound.")
			} else {
				for _, id := range certificates {
					p.Inventory().DeleteNumber(id, 1)
				}
				p.Inventory().Adds(digCompoundItem, 1)
				p.SendMessage("Terry Balando hands you a chemical compound.")
				q.quest.SetStage(p, digStageCompound)
			}
			return variant("making-a-discovery-talking-to-terry-again")
		case stage == digStageCompound:
			if p83Held(p, digCompoundItem, 1) {
				p.Inventory().DeleteNumber(digCompoundItem, 1)
				p.Inventory().Adds(digTalismanItem, 1)
				p.SendMessage("You uncover a strange talisman.")
				q.quest.SetStage(p, digStageTalisman)
			}
			return variant("making-a-discovery-talking-to-terry-again")
		case stage >= digStageTalisman:
			return variant("making-a-discovery-turning-in-the-stone-table")
		default:
			return variant("making-a-discovery-talking-to-terry-balando")
		}
	case ctx.NpcID == digCuratorNPC:
		// The Golem reuses the curator while its museum
		// step is active (unregistered: never yields yet).
		if q.questStarted(p, "the_golem") && !q.questComplete(p, "the_golem") {
			return nil
		}
		if !q.awaitingLetter(p) {
			return nil
		}
		if !q.stamped(p) && p83Held(p, digUnstampedItem, 1) {
			q.stampLetter(p)
			return variant("starting-the-quest-getting-the-curator-s-approval")
		}
		if q.stamped(p) {
			return variant("starting-the-quest-getting-the-curator-s-approval-talking-the-curator-again")
		}
		return nil
	case ctx.NpcID == digPanningGuideNPC:
		return variant(digGuideVariant)
	case digWorkmanNPCs[ctx.NpcID]:
		return variant("making-a-discovery-talking-to-terry-again-giving-a-workman-the-invitation")
	case ctx.NpcID == digDougNPC:
		return variant("making-a-discovery-talking-to-doug-deeping")
	}
	return nil
}

func (q *digSite) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	known := digExaminerNPCs[event.NpcID] || digWorkmanNPCs[event.NpcID] ||
		event.NpcID == digStudentGreenNPC || event.NpcID == digStudentPurpleNPC ||
		event.NpcID == digStudentOrangeNPC || event.NpcID == digResearcherNPC ||
		event.NpcID == digTerryNPC || event.NpcID == digCuratorNPC ||
		event.NpcID == digPanningGuideNPC || event.NpcID == digDougNPC
	if !known {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "does not have a trowel"):
		return answer(!p83Held(p, digTrowelItem, 1))
	case strings.Contains(value, "has a trowel"):
		return answer(p83Held(p, digTrowelItem, 1))
	case strings.Contains(value, "doesn't have the key"):
		return answer(true)
	case strings.Contains(value, "already has the key"):
		return answer(false)
	}
	if event.NpcID == digPanningGuideNPC {
		tea := !q.canPan(p) && p83Held(p, digTeaItem, 1)
		nettle := false
		if !q.canPan(p) {
			for _, id := range digNettleTeas {
				if p83Held(p, id, 1) {
					nettle = true
				}
			}
		}
		switch {
		case strings.Contains(value, "does not have a cup of tea"):
			return answer(!tea && !nettle)
		case strings.Contains(value, "has a cup of nettle tea"):
			return answer(!tea && nettle)
		case strings.Contains(value, "has a cup of tea"):
			return answer(tea)
		}
	}
	if event.NpcID == digCuratorNPC {
		switch {
		case strings.Contains(value, "another unstamped letter"):
			if !p83Held(p, digUnstampedItem, 1) {
				return answer(false)
			}
			q.stampLetter(p)
			return answer(true)
		case strings.Contains(value, "still has the letter"),
			strings.Contains(value, "still have the letter"):
			return answer(p83Held(p, digStampedItem, 1))
		case strings.Contains(value, "lost the letter"):
			if q.holdsLetter(p) {
				return answer(false)
			}
			q.giveLetter(p, digStampedItem)
			return answer(true)
		}
	} else if digExaminerNPCs[event.NpcID] {
		switch {
		case strings.Contains(value, "still has the letter"),
			strings.Contains(value, "still have the letter"):
			return answer(q.holdsLetter(p))
		case strings.Contains(value, "lost the letter"):
			if q.holdsLetter(p) {
				return answer(false)
			}
			q.giveLetter(p, digUnstampedItem)
			return answer(true)
		}
	}
	switch {
	case strings.Contains(value, "shield of arrav hasn't been completed"):
		return answer(!q.questComplete(p, "shield_of_arrav"))
	case strings.Contains(value, "shield of arrav has been completed"):
		return answer(q.questComplete(p, "shield_of_arrav"))
	}
	return nil
}

var digRequiredSkills = []struct {
	skill, level int
	label        string
}{
	{game.SkillThieving, 25, "Thieving"},
	{game.SkillHerblore, 10, "Herblore"},
	{game.SkillAgility, 10, "Agility"},
}

func (q *digSite) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !digExaminerNPCs[event.NPCID] || event.Hook != digStartHook {
		return
	}
	p := event.Player
	if q.stage(p) >= digStageStarted {
		return
	}
	missing := false
	for _, req := range digRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label +
				" level of at least " + itoa(req.level) +
				" to start this quest.")
			missing = true
		}
	}
	if missing {
		return
	}
	q.quest.SetStage(p, digStageStarted)
	p.SetAttribute(digStampedAttr, false)
	p.SetAttribute(digDeliveredAttr, false)
	q.giveLetter(p, digUnstampedItem)
}

// acceptTea consumes the tea at slot and grants panning.
func (q *digSite) acceptTea(p *game.Player, slot int) bool {
	if q.canPan(p) || slot < 0 {
		return false
	}
	id := p.Inventory().ForSlot(slot).ID()
	isTea := id == digTeaItem
	for _, teaID := range digNettleTeas {
		if id == teaID {
			isTea = true
		}
	}
	if !isTea {
		return false
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	p.SetAttribute(digPanningAttr, true)
	if sender := p83SenderOf(p); sender != nil {
		sender.SendVarbit(digPanningVarbit, 1)
	}
	return true
}

func (q *digSite) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	if event.NpcID == digPanningGuideNPC &&
		(event.ItemID == digTeaItem || containsInt(digNettleTeas, event.ItemID)) {
		event.Handled = true
		accepted := q.acceptTea(p, event.Slot)
		text := "You're free to pan all you want."
		if accepted {
			if event.ItemID == digTeaItem {
				text = digTeaThanks
			} else {
				text = digNettleTeaThanks
			}
		}
		p.GetDialogueManager().StartDialogues(
			game.NewDialogueChainBuilder().Add(
				game.NewNpcDialogue(0, event.NpcID, text)))
		return
	}
	if event.ItemID != digUnstampedItem && event.ItemID != digStampedItem {
		return
	}
	switch {
	case digExaminerNPCs[event.NpcID]:
		event.Handled = true
		switch {
		case event.ItemID == digUnstampedItem:
			q.rt.startTranscript(p, event.NpcID, digPage,
				"starting-the-quest-using-an-unstamped-letter-on-the-examiner", nil)
		case q.awaitingLetter(p):
			q.deliverLetter(p)
			q.rt.startTranscript(p, event.NpcID, digPage,
				"the-first-exam-taking-the-exam", nil)
		default:
			q.rt.startTranscript(p, event.NpcID, digPage,
				"the-first-exam-taking-the-exam-using-another-stamped-letter-on-the-examiner", nil)
		}
	case event.NpcID == digCuratorNPC:
		if event.ItemID == digStampedItem {
			event.Handled = true
			q.rt.startTranscript(p, event.NpcID, digPage,
				"starting-the-quest-getting-the-curator-s-approval-using-the-stamped-letter-on-the-curator", nil)
		} else if q.awaitingLetter(p) {
			event.Handled = true
			first := !q.stamped(p)
			q.stampLetter(p)
			variant := "starting-the-quest-getting-the-curator-s-approval-talking-the-curator-again"
			if first {
				variant = "starting-the-quest-getting-the-curator-s-approval"
			}
			q.rt.startTranscript(p, event.NpcID, digPage, variant, nil)
		}
	}
}

func containsInt(list []int, value int) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

// handleGuideLine: the guide's thanks line consumes
// the tea before it plays.
func (q *digSite) handleGuideLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil ||
		event.NPCID != digPanningGuideNPC ||
		(event.Text != digTeaThanks && event.Text != digNettleTeaThanks) {
		return
	}
	p := event.Player
	before := event.Before
	event.Before = func() {
		if before != nil {
			before()
		}
		if event.Text == digTeaThanks {
			q.acceptTea(p, p.Inventory().GetSlotForItemID(digTeaItem))
			return
		}
		for _, id := range digNettleTeas {
			if p83Held(p, id, 1) {
				q.acceptTea(p, p.Inventory().GetSlotForItemID(id))
				return
			}
		}
	}
}

func (q *digSite) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != digTerryNPC || event.StepID != digCompleteAction {
		return
	}
	if !q.quest.IsComplete(event.Player) {
		q.quest.Complete(event.Player, CompleteOptions{})
	}
}

// searchTeddyBush: the bush holds a teddy until the
// exams are done.
func (q *digSite) searchTeddyBush(p *game.Player) {
	p.PerformAnimation(digSearchAnimation, 0)
	p.SendMessage("You search the bush...")
	switch {
	case q.stage(p) >= digStageExams || p83Owned(p, digTeddyItem):
		p.SendMessage("You find nothing of interest.")
	case p.Inventory().IsFull():
		p.Inventory().Full()
	default:
		p.Inventory().Adds(digTeddyItem, 1)
		p83ItemStatement(p, digTeddyItem, "You find a teddy bear.")
	}
}

func (q *digSite) pan(p *game.Player) {
	if q.panning[p] {
		return
	}
	if !q.canPan(p) {
		q.rt.startTranscript(p, digPanningGuideNPC, digPage, digGuideVariant, nil)
		return
	}
	slot := p.Inventory().GetSlotForItemID(digEmptyTrayItem)
	if slot < 0 {
		if p83Held(p, digMudTrayItem, 1) {
			p83PlayerLine(p,
				"I already have a full panning tray; perhaps I should<br>search it first.",
				digFullTrayExpr)
		} else {
			p.SendMessage("You need a panning tray to pan here!")
		}
		return
	}
	start := p.Location()
	tray := p.Inventory().ForSlot(slot)
	q.panning[p] = true
	p.PerformAnimation(digPanAnimation, 0)
	scheduleLater(q.rt, 4, func() {
		delete(q.panning, p)
		if p.Location() != start || p.Inventory().ForSlot(slot).ID() != tray.ID() {
			return
		}
		p.Inventory().SetItem(slot, game.NewItem(digMudTrayItem, 1))
		p.Skills().AddExperiences(game.SkillFishing, 2)
		p.Skills().AddExperiences(game.SkillMining, 2)
		p83ItemStatement(p, digMudTrayItem, "You lift the full tray from the water.")
	})
}

func (q *digSite) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	option := strings.ToLower(event.Option)
	switch {
	case event.ObjectID == digBushObject && strings.Contains(option, "search"):
		q.searchTeddyBush(event.Player)
		event.Handled = true
	case strings.Contains(option, "pan") &&
		(event.Definition == nil ||
			event.Definition.Name() == "Panning point"):
		// Panning point (named upstream; the loc id is
		// not in the quest file).
		q.pan(event.Player)
		event.Handled = true
	}
}

// searchTray rolls the mud reward table.
func (q *digSite) searchTray(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if event.ItemID == digEmptyTrayItem {
		p83PlayerLine(p, "Err, why am I searching an empty tray?", digEmptyTrayExpr)
		return true
	}
	if event.ItemID != digMudTrayItem {
		return false
	}
	inventory := p.Inventory()
	if inventory.IsFull() {
		inventory.Full()
		return true
	}
	roll := q.randRoll()
	var found *struct {
		end, itemID, boxID int
		text               string
	}
	for i := range digPanRewards {
		if roll < digPanRewards[i].end {
			found = &digPanRewards[i]
			break
		}
	}
	if found != nil && found.itemID == digSpecialCupItem &&
		(q.quest.IsComplete(p) || p83Held(p, digSpecialCupItem, 1)) {
		found = nil
	}
	amount := 1
	if found != nil && found.itemID == digCoinsItem {
		amount = 1 + rand.Intn(10)
	}
	if found != nil &&
		inventory.GetAddableAmount(game.NewItem(found.itemID, amount)) < amount {
		inventory.Full()
		return true
	}
	p.SendMessage("You search the contents of the tray...")
	inventory.SetItem(event.Slot, game.NewItem(digEmptyTrayItem, 1))
	if found != nil {
		inventory.Adds(found.itemID, amount)
		boxID := found.boxID
		if boxID == 0 {
			boxID = found.itemID
		}
		p83ItemStatement(p, boxID, found.text)
	} else {
		p83ItemStatement(p, digMudTrayItem, "The tray contains only plain mud.")
	}
	return true
}

func registerDigSite(rt *runtime, api *plugins.Api) *digSite {
	q := &digSite{
		rt: rt, api: api,
		panning:  make(map[*game.Player]bool),
		randRoll: func() int { return rand.Intn(40) },
	}
	rt.digSite = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_dig_site",
		Name:            "The Dig Site",
		VarpID:          digVarp,
		HasVarp:         true,
		StartedValue:    intPtr(digStageStarted),
		CompletionValue: intPtr(digStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillMining, Amount: digMiningXP, Label: "Mining"},
			{SkillID: game.SkillHerblore, Amount: digHerbloreXP, Label: "Herblore"},
		},
		RewardItemID:    intPtr(digTalismanItem),
		RewardItemLabel: "Ancient talisman",
		OtherRewards:    []string{"Access to the Dig Site's deeper dig shafts"},
		BuildJournal:    q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillMining, digMiningXP)
			p.Skills().AddExperiences(game.SkillHerblore, digHerbloreXP)
		},
	})
	api.PersistAttribute(digStampedAttr, false)
	api.PersistAttribute(digDeliveredAttr, false)
	api.PersistAttribute(digPanningAttr, false)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleGuideLine)
	api.OnObjectInteraction(q.handleObject)
	api.OnItemActionNamed("Panning tray",
		map[string]plugins.ItemActionHandler{"Search": q.searchTray}, nil)
	api.OnItemOnNpc(q.handleItemOnNpc, nil)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		rt.refreshQuestList(event.Player, false)
		if sender := p83SenderOf(event.Player); sender != nil {
			value := 0
			if q.canPan(event.Player) {
				value = 1
			}
			sender.SendVarbit(digPanningVarbit, value)
		}
	})
	return q
}
