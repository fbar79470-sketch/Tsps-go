package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Monk's Friend (MonksFriend.Quest.js, 436 lines, members).
// Brother Omad (4244) and Brother Cedric (4245) are indexed on
// the "Monk's Friend" transcript page; this file answers its
// two prose conditions, selects the variant by stage, runs
// the start hook and turns the shared hand-in actions into
// stage changes.
//
// Stages (varp 30): 10 started, 20 blanket returned, 30
// looking for Cedric, 40 finding water, 50 given water, 60
// fixing cart, 70 cart fixed, 80 complete.
//
// The stone circle's ladder is canonical object 16680, which
// the cache does not place on the map, so the circle is an
// Area that spawns it on entry ("A ladder mysteriously
// appears.") and removes it once the last player leaves. The
// final Omad transcript shows the eight-rune item box before
// the party; normal bags are paid there, while a full bag is
// settled by the completion reward after the dancing
// overheads (giveReward's ground-drop overflow stands in for
// upstream forceAdd).

const (
	monksFriendVarp            = 30
	monksStageStarted          = 10
	monksStageReturnedBlanket  = 20
	monksStageLookingForCedric = 30
	monksStageFindingWater     = 40
	monksStageGivenWater       = 50
	monksStageFixingCart       = 60
	monksStageFixedCart        = 70
	monksStageComplete         = 80

	brotherOmadNPCID   = 4244
	brotherCedricNPCID = 4245
	ardougneMonkNPCID  = 4246

	childsBlanketItemID = 90
	plankItemID         = 960
	lawRuneItemID       = 563

	monksHiddenLadderLoc = 16680
	monksCaveLadderLoc   = 17385

	monksFriendPage          = "Monk's Friend"
	monksDancingVariant      = "brother-cedric-dancing-cutscene"
	monksDancingActionID     = "KiiD54"
	monksStartHook           = "quest:monk-s-friend:start"
	monksCompleteActionID    = "QwqMu_"
	monksBlanketMessageID    = "bT1LEg"
	monksWaterMessageID      = "w4kh6u"
	monksLogsMessageID       = "nd6lda"
	monksPlankMessageID      = "Gil6fA"
	monksRuneBoxMessageID    = "iTAzwR"
	monksPartyUntilAttr      = "monks-friend:party-until"
	monksRunePaidAttr        = "monks-friend:rune-reward-paid"
	monksRunePendingAttr     = "monks-friend:rune-reward-pending"
	monksPartyDurationMillis = 20 * 60 * 1000
	monksRuneRewardCount     = 8
)

var (
	monksHiddenLadderTile = game.Location{X: 2561, Y: 3222, Z: 0}
	monksCaveLadderTile   = game.Location{X: 2561, Y: 9622, Z: 0}
	monksCaveDestination  = game.Location{X: 2561, Y: 9621, Z: 0}
	monksCaveReturn       = game.Location{X: 2561, Y: 3221, Z: 0}
	monksStoneCircle      = game.NewBoundary(2557, 2565, 3217, 3225, 0)
)

type monksFriend struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	// The hidden ladder exists only while the stone circle
	// has a player in it.
	hiddenLadder *game.GameObject
	area         *game.Area
}

func monksHasWood(p *game.Player) bool {
	return p81Has(p, logsItemID, 1) || p81Has(p, plankItemID, 1)
}

func monksFriendJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	blanket := "<str>I recovered the child's blanket for Brother Omad.</str>"
	switch {
	case stage >= monksStageComplete:
		return []string{
			blanket,
			"<str>I helped Brother Cedric repair his cart.</str>",
			"<str>I returned to the monastery for the party.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= monksStageFixedCart:
		return []string{blanket, "<str>I repaired Brother Cedric's cart.</str>",
			"I should return to <col=800000>Brother Omad</col>."}
	case stage >= monksStageFixingCart:
		return []string{blanket, "Brother Cedric needs some ordinary <col=800000>logs</col>",
			"to repair his broken cart."}
	case stage >= monksStageGivenWater:
		return []string{blanket, "<str>I sobered Brother Cedric up with water.</str>",
			"I should ask whether he needs more help."}
	case stage >= monksStageFindingWater:
		return []string{blanket, "Brother Cedric is drunk. I need to bring him",
			"a <col=800000>jug of water</col>."}
	case stage >= monksStageLookingForCedric:
		return []string{blanket, "I should find <col=800000>Brother Cedric</col> on the road",
			"south of the Ardougne zoo."}
	case stage >= monksStageReturnedBlanket:
		return []string{blanket, "I should ask <col=800000>Brother Omad</col> about the party."}
	case stage >= monksStageStarted:
		return []string{
			"Brother Omad asked me to recover a child's blanket.",
			"The thieves' cave is hidden beneath a <col=800000>ring of stones</col>",
			"south-west of the Clock Tower.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Brother Omad</col> at the monastery south of",
		"<col=800000>Ardougne</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

func (m *monksFriend) partyActive(p *game.Player) bool {
	until := int64(attrInt(p.GetAttribute(monksPartyUntilAttr)))
	return until > time.Now().UnixMilli()
}

func (m *monksFriend) runeRewardPaid(p *game.Player) bool {
	return attrInt(p.GetAttribute(monksRunePaidAttr)) == 1
}

func (m *monksFriend) runeRewardPending(p *game.Player) bool {
	return attrInt(p.GetAttribute(monksRunePendingAttr)) == 1
}

func (m *monksFriend) markRuneRewardPaid(p *game.Player) {
	p.SetAttribute(monksRunePaidAttr, 1)
	p.SetAttribute(monksRunePendingAttr, 0)
}

func (m *monksFriend) canHoldRuneReward(p *game.Player) bool {
	// Law runes stack, so an existing stack always takes it.
	return p81Has(p, lawRuneItemID, 1) || p81FreeSlots(p) > 0
}

// grantRunesAtBox pays the eight runes at the transcript's
// item box when they fit; otherwise the deferred drop is
// remembered for the completion reward. Both flags persist
// so a re-talk or relog cannot pay twice.
func (m *monksFriend) grantRunesAtBox(p *game.Player) {
	if m.runeRewardPaid(p) || m.runeRewardPending(p) {
		return
	}
	if !m.canHoldRuneReward(p) {
		p.SetAttribute(monksRunePendingAttr, 1)
		return
	}
	before := p.Inventory().GetAmount(lawRuneItemID)
	p.Inventory().Adds(lawRuneItemID, monksRuneRewardCount)
	if p.Inventory().GetAmount(lawRuneItemID) == before+monksRuneRewardCount {
		m.markRuneRewardPaid(p)
	} else {
		p.SetAttribute(monksRunePendingAttr, 1)
	}
}

// settleRuneReward runs from the completion reward after
// the dancing: settle once, or fall back if no box ran.
func (m *monksFriend) settleRuneReward(p *game.Player) {
	if m.runeRewardPaid(p) {
		p.SetAttribute(monksRunePendingAttr, 0)
		return
	}
	giveReward(p, lawRuneItemID, monksRuneRewardCount)
	m.markRuneRewardPaid(p)
}

func (m *monksFriend) reward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillWoodcutting, 2000)
	}
	// The party chatter runs "for 20 minutes"; after that the
	// named Brother Omad page is the post-quest variant.
	p.SetAttribute(monksPartyUntilAttr, time.Now().UnixMilli()+monksPartyDurationMillis)
	m.settleRuneReward(p)
}

func (m *monksFriend) omadVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= monksStageComplete:
		if m.partyActive(p) {
			return p81Variant(monksFriendPage, "post-quest-dialogue-for-20-minutes-talking-to-brother-omad")
		}
		return p81Variant("Brother Omad", "standard-dialogue-post-quest")
	case stage >= monksStageFixedCart:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-omad-after-finding-and-helping-brother-cedric")
	case stage >= monksStageGivenWater:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-omad-after-giving-brother-cedric-water")
	case stage >= monksStageFindingWater:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-omad-after-finding-brother-cedric")
	case stage >= monksStageLookingForCedric:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-omad-before-finding-brother-cedric")
	case stage >= monksStageReturnedBlanket:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-omad-again")
	case stage >= monksStageStarted:
		if p81Has(p, childsBlanketItemID, 1) {
			return p81Variant(monksFriendPage, "child-s-blanket-talking-to-brother-omad-after-retrieving-the-blanket")
		}
		return p81Variant(monksFriendPage, "getting-started-talking-to-brother-omad-before-retrieving-the-blanket")
	}
	return p81Variant(monksFriendPage, "getting-started-talking-to-brother-omad")
}

func (m *monksFriend) cedricVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage >= monksStageComplete:
		// After completion Cedric is on his own page.
		return p81Variant("Brother Cedric", "after-monk-s-friend")
	case stage >= monksStageFixedCart:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-again-before-returning")
	case stage >= monksStageFixingCart:
		if monksHasWood(p) {
			return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-while-holding-some-wood")
		}
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-before-getting-some-wood")
	case stage >= monksStageGivenWater:
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-after-giving-him-water-before-accepting-to-help-with-the-cart")
	case stage >= monksStageFindingWater:
		if p81Has(p, jugOfWaterItemID, 1) {
			return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-with-water")
		}
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-before-getting-water")
	case stage >= monksStageLookingForCedric:
		// The dump has no action for this transition; the
		// reference advances when Cedric asks for water, so
		// do it as the conversation begins.
		m.quest.SetStage(p, monksStageFindingWater)
		return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric")
	}
	return p81Variant(monksFriendPage, "brother-cedric-talking-to-brother-cedric-before-agreeing-to-find-him")
}

func (m *monksFriend) monkVariant(stage int, p *game.Player) *plugins.NpcDialogueVariantChoice {
	switch {
	case stage < monksStageStarted:
		return p81Variant("Monk", "ardougne-monastery-before-monk-s-friend")
	case stage >= monksStageComplete:
		if m.partyActive(p) {
			return p81Variant(monksFriendPage, "post-quest-dialogue-for-20-minutes-talking-to-the-monks")
		}
		return p81Variant("Monk", "ardougne-monastery-after-monk-s-friend")
	case stage >= monksStageReturnedBlanket:
		return p81Variant(monksFriendPage, "child-s-blanket-talking-to-a-monk-after-retrieving-the-blanket")
	}
	// Ardougne Monastery monks do not heal, so the quest
	// line is correct here, not the generic healing menu.
	return p81Variant(monksFriendPage, "getting-started-monk-overhead")
}

func (m *monksFriend) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := m.quest.GetStage(ctx.Player)
	switch ctx.NpcID {
	case brotherOmadNPCID:
		return m.omadVariant(stage, ctx.Player)
	case brotherCedricNPCID:
		return m.cedricVariant(stage, ctx.Player)
	case ardougneMonkNPCID:
		// The Ardougne monastery monks share the party
		// chatter for the same window.
		return m.monkVariant(stage, ctx.Player)
	}
	return nil
}

// answerCondition answers the wood leg's sibling conditions.
// Logs are the canonical hand-over, so the plank branch is
// false while logs are held and once the cart is repaired
// (else a player carrying both would hand over both).
func (m *monksFriend) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if event.NpcID != brotherOmadNPCID && event.NpcID != brotherCedricNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "has logs"):
		return p81Answer(p81Has(event.Player, logsItemID, 1))
	case strings.Contains(value, "has a plank"):
		if p81Has(event.Player, logsItemID, 1) {
			return p81Answer(false)
		}
		if m.quest.GetStage(event.Player) >= monksStageFixedCart {
			return p81Answer(false)
		}
		return p81Answer(p81Has(event.Player, plankItemID, 1))
	}
	return nil
}

func (m *monksFriend) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != brotherOmadNPCID || event.Hook != monksStartHook {
		return
	}
	if m.quest.GetStage(event.Player) < monksStageStarted {
		m.quest.SetStage(event.Player, monksStageStarted)
	}
}

func (m *monksFriend) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	value := strings.ToLower(event.Option)
	stage := m.quest.GetStage(event.Player)
	if event.NPCID == brotherOmadNPCID && stage >= monksStageReturnedBlanket && stage < monksStageLookingForCedric {
		if strings.Contains(value, "where should i look") {
			m.quest.SetStage(event.Player, monksStageLookingForCedric)
		}
		return
	}
	if event.NPCID == brotherCedricNPCID && stage >= monksStageGivenWater && stage < monksStageFixingCart {
		if strings.Contains(value, "yes") && strings.Contains(value, "happy to") {
			m.quest.SetStage(event.Player, monksStageFixingCart)
		}
	}
}

// handleAction turns the transcript's hand-over messages
// into item consumption + stage changes, the rune box into
// the reward handover, and the dancing action into the
// cutscene variant's steps.
func (m *monksFriend) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	stage := m.quest.GetStage(p)
	if event.NPCID == brotherOmadNPCID && event.StepID == monksRuneBoxMessageID &&
		stage >= monksStageFixedCart && stage < monksStageComplete {
		event.Box = &game.NpcDialogueBox{Items: []int{lawRuneItemID}}
		m.grantRunesAtBox(p)
		return
	}
	if event.StepID == monksDancingActionID {
		var steps []definition.DialogueStep
		if record := m.rt.transcriptRecord(monksFriendPage); record != nil {
			steps = record.Variants[monksDancingVariant]
		}
		event.Handled = true
		event.Steps = steps
		return
	}
	if event.StepID == monksCompleteActionID {
		if !m.quest.IsComplete(p) && stage >= monksStageFixedCart {
			m.quest.Complete(p, CompleteOptions{})
		}
		event.Handled = true
		event.End = true
		return
	}
	if event.NPCID == brotherOmadNPCID && event.StepID == monksBlanketMessageID &&
		p81Has(p, childsBlanketItemID, 1) {
		p81Delete(p, childsBlanketItemID, 1)
		p.SendMessage("You hand the monk the child's blanket.")
		if stage < monksStageReturnedBlanket {
			m.quest.SetStage(p, monksStageReturnedBlanket)
		}
		event.Handled = true
		return
	}
	if event.NPCID == brotherCedricNPCID && event.StepID == monksWaterMessageID &&
		p81Has(p, jugOfWaterItemID, 1) {
		p81Delete(p, jugOfWaterItemID, 1)
		p.SendMessage("You hand the monk a jug of water.")
		if stage < monksStageGivenWater {
			m.quest.SetStage(p, monksStageGivenWater)
		}
		event.Handled = true
		return
	}
	if event.NPCID == brotherCedricNPCID &&
		(event.StepID == monksLogsMessageID || event.StepID == monksPlankMessageID) {
		itemID := logsItemID
		if event.StepID == monksPlankMessageID {
			itemID = plankItemID
		}
		// One hand-over repairs the cart.
		if stage >= monksStageFixedCart || !p81Has(p, itemID, 1) {
			event.Handled = true
			return
		}
		p81Delete(p, itemID, 1)
		p.SendMessage("You help Cedric repair the cart.")
		if stage < monksStageFixedCart {
			m.quest.SetStage(p, monksStageFixedCart)
		}
		event.Handled = true
	}
}

// handleLadderInteraction works the ladders into and out of
// the thieves' cave, scoped to their tiles (16680 is a
// common dungeon-entrance ladder).
func (m *monksFriend) handleLadderInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID == monksHiddenLadderLoc && event.Location == monksHiddenLadderTile {
		p81Move(event.Player, monksCaveDestination)
		event.Handled = true
	} else if event.ObjectID == monksCaveLadderLoc && event.Location == monksCaveLadderTile {
		p81Move(event.Player, monksCaveReturn)
		event.Handled = true
	}
}

func (m *monksFriend) stoneCircleEnter(actor game.AreaActor) {
	if actor == nil || !actor.IsPlayer() {
		return
	}
	if m.hiddenLadder == nil {
		m.hiddenLadder = game.NewGameObject(monksHiddenLadderLoc, monksHiddenLadderTile, 10, 1, nil)
		if manager := m.api.GetObjectManager(); manager != nil {
			manager.Register(m.hiddenLadder, true)
		}
	}
	actor.AsPlayer().SendMessage("A ladder mysteriously appears.")
}

func (m *monksFriend) stoneCircleLeave(actor game.AreaActor, logout bool) {
	if actor == nil || !actor.IsPlayer() || m.hiddenLadder == nil {
		return
	}
	if m.area != nil && len(m.area.GetPlayers()) > 0 {
		return
	}
	if manager := m.api.GetObjectManager(); manager != nil {
		manager.Deregister(m.hiddenLadder, true)
	}
	m.hiddenLadder = nil
}

func registerMonksFriend(rt *runtime, api *plugins.Api) *monksFriend {
	m := &monksFriend{rt: rt, api: api}
	// No fixed starting value (a wall-clock deadline), but
	// it must survive relog.
	api.PersistAttribute(monksPartyUntilAttr)
	api.PersistAttribute(monksRunePaidAttr, 0)
	api.PersistAttribute(monksRunePendingAttr, 0)
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "monks_friend",
		Name:            "Monk's Friend",
		VarpID:          monksFriendVarp,
		HasVarp:         true,
		StartedValue:    intPtr(monksStageStarted),
		CompletionValue: intPtr(monksStageComplete),
		QuestPoints:     1,
		XPRewards:       []XPReward{{SkillID: game.SkillWoodcutting, Amount: 2000, Label: "Woodcutting"}},
		ScrollItemID:    intPtr(lawRuneItemID),
		RewardItemLabel: "8 Law runes",
		BuildJournal:    monksFriendJournal,
		OnReward:        m.reward,
	})
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnObjectInteraction(m.handleLadderInteraction)
	m.area = game.NewArea("Monk's Friend stone circle", []game.Boundary{monksStoneCircle})
	m.area.PostEnterHook = m.stoneCircleEnter
	m.area.PostLeaveHook = m.stoneCircleLeave
	api.RegisterArea(m.area)
	return m
}
