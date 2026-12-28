package quests

import (
	"strings"

	"osrs-go-server/internal/content/smithing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Doric's Quest (DoricsQuest.Quest.js, 188 lines): the
// first ported quest. Words come from npc-dialogues.json:
// stage 0 plays "Doric's Quest"/starting-off, in progress
// the without/returning variants by carried items, and
// complete plays "Doric"/after-doric-s-quest. This file
// supplies the variant selector, the condition answers,
// the start hook (stage + starter pickaxe), the hand-in,
// and the anvil gate.

const (
	doricsVarp         = 31
	doricsStageStarted = 10
	doricsStageDone    = 100

	doricNPCID        = 3893
	doricsAnvilID     = 2031
	doricsWhetstoneID = 10641

	clayItemID          = 434
	copperOreItemID     = 436
	ironOreItemID       = 440
	bronzePickaxeItemID = 1265
	steelPickaxeItemID  = 1269
	coinsItemID         = 995

	doricsCoinsReward   = 180
	doricsMiningXP      = 1300
	doricsMiningHelp    = 15
	doricsJingle        = 154
	doricsStartMessage  = "You've started a new quest: <col=081190>Doric's Quest</col>"
	doricsStartLine     = "Clay is what I use more than anything"
	doricsWarnMessage   = "Before starting this quest, be aware that one or more of your skill levels are lower than recommended."
	doricsStatementStep = "UgCEfK"
)

// doricsRequirement is one hand-in requirement.
type doricsRequirement struct {
	itemID int
	amount int
	label  string
}

var doricsRequirements = []doricsRequirement{
	{itemID: clayItemID, amount: 6, label: "6 Clay"},
	{itemID: copperOreItemID, amount: 4, label: "4 Copper ore"},
	{itemID: ironOreItemID, amount: 2, label: "2 Iron ore"},
}

// doricsHandInMessages are the transcript message steps
// that play the hand-in box + animations.
var doricsHandInMessages = map[string]bool{"NpBbL9": true, "n6fQmN": true}

// doricsHandInActions are the transcript action steps
// whose action means the player hands the materials over.
var doricsHandInActions = map[string]bool{"wEuzw0": true, "M4gVPX": true}

// dorics is the Doric's Quest content state.
type dorics struct {
	rt    *runtime
	quest *Quest
}

func doricsHasAll(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, req := range doricsRequirements {
		if inv.GetAmount(req.itemID) < req.amount {
			return false
		}
	}
	return true
}

func doricsHasExact(p *game.Player) bool {
	inv := p.Inventory()
	if inv == nil {
		return false
	}
	for _, req := range doricsRequirements {
		if inv.GetAmount(req.itemID) != req.amount {
			return false
		}
	}
	return true
}

func doricsMiningLevel(p *game.Player) int {
	if skills := p.Skills(); skills != nil {
		return skills.CurrentLevel(game.SkillMining)
	}
	return 0
}

// doricsReward hands out the completion reward: 180
// coins + 1,300 Mining XP.
func doricsReward(p *game.Player, q *Quest, opts CompleteOptions) {
	giveReward(p, coinsItemID, doricsCoinsReward)
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMining, doricsMiningXP)
	}
}

// doricsJournal renders the journal lines by stage.
func doricsJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= doricsStageDone {
		return []string{
			"<str>I have spoken to Doric.</str>",
			"<str>I have collected some clay, copper and</str>",
			"<str>iron ore, and Doric let me use his anvils.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= doricsStageStarted {
		lines := []string{
			"I have spoken to <col=800000>Doric</col>.",
			"",
			"To use his anvils, I need to bring him:",
		}
		inv := p.Inventory()
		for _, req := range doricsRequirements {
			carried := 0
			if inv != nil {
				carried = inv.GetAmount(req.itemID)
			}
			if carried >= req.amount {
				lines = append(lines, "<str>"+req.label+"</str>")
			} else {
				lines = append(lines, req.label)
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Doric</col> who is <col=800000>north of Falador</col>.",
		"",
		"There aren't any requirements for this quest,",
		"but level <col=800000>15 Mining</col> will help.",
	}
}

// selectVariant picks Doric's conversation by stage and
// carried materials (selectVariant).
func (d *dorics) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != doricNPCID {
		return nil
	}
	stage := d.quest.GetStage(ctx.Player)
	if stage >= doricsStageDone {
		return plugins.DialogueVariantOnPage("Doric", "after-doric-s-quest")
	}
	if stage >= doricsStageStarted {
		if doricsHasAll(ctx.Player) {
			return plugins.DialogueVariantOnPage("Doric's Quest", "starting-off-returning-with-all-the-materials")
		}
		return plugins.DialogueVariantOnPage("Doric's Quest", "starting-off-talking-to-doric-without-all-of-the-materials")
	}
	return plugins.DialogueVariantOnPage("Doric's Quest", "starting-off")
}

// answerCondition answers the transcript's wiki prose
// conditions (answerCondition).
func (d *dorics) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != doricNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "does not already have all of the materials"):
		return answer(!doricsHasAll(event.Player))
	case strings.Contains(value, "already has all of the materials"):
		return answer(doricsHasAll(event.Player))
	case strings.Contains(value, "has the exact amounts"):
		return answer(doricsHasExact(event.Player))
	case strings.Contains(value, "does not have 15 mining"):
		return answer(doricsMiningLevel(event.Player) < doricsMiningHelp)
	}
	return nil
}

// handleLine commits the quest start on Doric's clay
// line (handleLine): a full inventory refuses without
// committing, so the promised pickaxe can be handed over.
func (d *dorics) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != doricNPCID || !strings.HasPrefix(event.Text, doricsStartLine) {
		return
	}
	player := event.Player
	event.Before = func() {
		if d.quest.GetStage(player) >= doricsStageStarted {
			return
		}
		inv := player.Inventory()
		if inv == nil {
			return
		}
		if inv.IsFull() {
			inv.Full()
			return
		}
		d.quest.SetStage(player, doricsStageStarted)
		player.SendMessage(doricsStartMessage)
		inv.Adds(bronzePickaxeItemID, 1)
	}
}

// handleMessage plays the hand-in box and animations on
// the transcript's message steps (handleMessage).
func (d *dorics) handleMessage(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != doricNPCID {
		return
	}
	if event.StepID == doricsStatementStep {
		event.Box = &game.NpcDialogueBox{Statement: true}
		return
	}
	if !doricsHandInMessages[event.StepID] {
		return
	}
	if !doricsHasAll(event.Player) || d.quest.IsComplete(event.Player) {
		event.End = true
		return
	}
	event.Box = &game.NpcDialogueBox{Items: []int{copperOreItemID}}
	event.Player.PerformAnimation(3071, 0)
	doric := event.NPC
	if doric == nil {
		doric = d.rt.findNPC(event.Player, doricNPCID, 8)
	}
	if doric != nil {
		doric.PerformAnimation(3072, 0)
	}
}

// warnBeforeStart warns below the recommended Mining
// level before the start menu (warnBeforeStart).
func (d *dorics) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == doricNPCID && strings.Contains(event.Prompt, "Start Doric's Quest") &&
		doricsMiningLevel(event.Player) < doricsMiningHelp {
		event.Warning = doricsWarnMessage
	}
}

// handleHandIn consumes the materials and completes the
// quest on the transcript's hand-in actions
// (handleHandIn).
func (d *dorics) handleHandIn(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != doricNPCID || !doricsHandInActions[event.StepID] {
		return
	}
	event.Handled = true
	event.End = true
	if d.quest.GetStage(event.Player) < doricsStageStarted ||
		d.quest.IsComplete(event.Player) || !doricsHasAll(event.Player) {
		return
	}
	inv := event.Player.Inventory()
	if inv == nil {
		return
	}
	for _, req := range doricsRequirements {
		inv.DeleteNumber(req.itemID, req.amount)
	}
	d.quest.Complete(event.Player, CompleteOptions{})
}

// handleSmithy gates Doric's anvils (handleSmithy):
// before completion the refusal transcript plays and the
// interaction is claimed; after completion (or for any
// other object) it falls through. Returns whether the
// gate claimed the interaction.
func (d *dorics) handleSmithy(p *game.Player, objectID int) bool {
	if p == nil {
		return false
	}
	// false: an object hook that returns anything else
	// claims the click, and Smith on every other anvil
	// would never reach the Smithing plugin.
	if (objectID != doricsAnvilID && objectID != doricsWhetstoneID) || d.quest.IsComplete(p) {
		return false
	}
	variant := "starting-off-attempting-to-use-his-anvils-before-the-quest"
	if objectID == doricsWhetstoneID {
		variant = "starting-off-attempting-to-use-his-whetstone-before-the-quest"
	}
	d.rt.startTranscript(p, doricNPCID, "Doric's Quest", variant, nil)
	return true
}

// handleSmithyObject is the object-interaction form.
func (d *dorics) handleSmithyObject(event *plugins.ObjectInteractionEvent) bool {
	if event == nil {
		return false
	}
	return d.handleSmithy(event.Player, event.ObjectID)
}

// handleSmithyAccess is the smithing:anvil-access form:
// deny + handled + transcript (TS sets both bits on the
// shared event object).
func (d *dorics) handleSmithyAccess(payload any) {
	req, ok := payload.(*smithing.AnvilAccessRequest)
	if !ok || req == nil || req.Player == nil || req.Object == nil {
		return
	}
	if d.handleSmithy(req.Player, req.Object.ID()) {
		req.Denied = true
		req.Handled = true
	}
}

// registerDorics registers Doric's Quest and its hooks
// (registerDoricsQuestQuest).
func registerDorics(rt *runtime, api *plugins.Api) *dorics {
	jingle := doricsJingle
	scrollItem := steelPickaxeItemID
	d := &dorics{rt: rt}
	d.quest = rt.registerQuest(api, QuestDef{
		Key:                "dorics_quest",
		Name:               "Doric's Quest",
		VarpID:             doricsVarp,
		HasVarp:            true,
		StartedValue:       intPtr(doricsStageStarted),
		CompletionValue:    intPtr(doricsStageDone),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillMining, Amount: doricsMiningXP, Label: "Mining"}},
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "Use of Doric's anvils",
		BuildJournal:       doricsJournal,
		OnReward:           doricsReward,
	})
	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	api.OnCustomEvent("npc-dialogue:action", d.handleMessage)
	api.OnCustomEvent("npc-dialogue:menu", d.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:action", d.handleHandIn)
	api.OnObjectInteractionNamed("Anvil", map[string]plugins.ObjectInteractionHandler{
		"Smith": d.handleSmithyObject,
	})
	api.OnObjectInteractionNamed("Doric's Whetstone", map[string]plugins.ObjectInteractionHandler{
		"Use": d.handleSmithyObject,
	})
	api.OnCustomEvent("smithing:anvil-access", d.handleSmithyAccess)
	return d
}

func intPtr(v int) *int { return &v }
