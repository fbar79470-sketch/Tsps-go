package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Druidic Ritual (DruidicRitual.Quest.js, 222 lines,
// members). The words come from the "Druidic Ritual"
// transcript page and drive both NPCs: Kaqemeex (5045)
// starting-the-quest -> ...-again -> finishing-up, and
// Sanfew (5044) talking-to-sanfew ->
// gathering-the-ingredients. Post-quest Kaqemeex plays
// "Kaqemeex"/after-druidic-ritual; Sanfew between the
// hand-in and completion plays "Sanfew"/after-druidic-
// ritual unless One Small Favour needs him. This file
// supplies the variant selector, the prose-condition
// answers, the start hook, the Cauldron of Thunder
// meat-dipping and the completion action. Sanfew's
// transcript has no hand-in action, so its positive
// condition (zWTpyU) consumes the four enchanted meats
// when chosen. Registering the quest flips the Herblore
// gate (herblore.go answers quest:is-complete
// druidic_ritual).

const (
	druidicVarp           = 80
	druidicStageStarted   = 1
	druidicStageGathering = 2
	druidicStageReturn    = 3
	druidicStageComplete  = 4

	kaqemeexNPCID = 5045
	sanfewNPCID   = 5044

	cauldronOfThunderObjectID = 2142

	rawBeefItemID       = 2132
	rawRatMeatItemID    = 2134
	rawBearMeatItemID   = 2136
	rawChickenItemID    = 2138
	enchantedBeefItemID = 522
	enchantedRatItemID  = 523
	enchantedBearItemID = 524
	enchantedChickenID  = 525

	druidicQuestPoints  = 4
	druidicHerbloreXP   = 250
	druidicStartHook    = "quest:druidic-ritual:start"
	druidicCompleteStep = "0QWHJ-"
	druidicHandInStep   = "zWTpyU"
	druidicPage         = "Druidic Ritual"
)

// druidicRawToEnchanted maps a raw meat to its
// enchanted form (RAW_TO_ENCHANTED).
var druidicRawToEnchanted = map[int]int{
	rawBeefItemID:     enchantedBeefItemID,
	rawRatMeatItemID:  enchantedRatItemID,
	rawBearMeatItemID: enchantedBearItemID,
	rawChickenItemID:  enchantedChickenID,
}

// druidicEnchantedMeats are the four enchanted meats in
// journal order.
var druidicEnchantedMeats = []int{
	enchantedBeefItemID, enchantedRatItemID, enchantedBearItemID, enchantedChickenID,
}

var druidicMeatLabels = []string{
	"Enchanted beef", "Enchanted rat meat", "Enchanted bear meat", "Enchanted chicken",
}

// druidic is the Druidic Ritual content state.
type druidic struct {
	rt    *runtime
	quest *Quest
}

func druidicHeld(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

func druidicHasAllMeats(p *game.Player) bool {
	for _, itemID := range druidicEnchantedMeats {
		if !druidicHeld(p, itemID) {
			return false
		}
	}
	return true
}

// druidicReward grants the completion reward: 250
// Herblore XP (grantReward).
func druidicReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillHerblore, druidicHerbloreXP)
	}
}

// druidicJournal renders the journal lines by stage
// (buildJournal).
func druidicJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= druidicStageComplete {
		return []string{
			"<str>I helped the druids purify their stone circle.</str>",
			"<str>Kaqemeex taught me the Herblore skill.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= druidicStageReturn {
		return []string{
			"<str>I took the enchanted meats to Sanfew.</str>",
			"I should return to <col=800000>Kaqemeex</col> at the",
			"stone circle in <col=800000>Taverley</col>.",
		}
	}
	if stage >= druidicStageGathering {
		lines := []string{
			"Sanfew needs four raw meats dipped in the",
			"<col=800000>Cauldron of Thunder</col> beneath Taverley:",
			"",
		}
		for i, itemID := range druidicEnchantedMeats {
			if druidicHeld(p, itemID) {
				lines = append(lines, "<str>"+druidicMeatLabels[i]+"</str>")
			} else {
				lines = append(lines, druidicMeatLabels[i])
			}
		}
		return lines
	}
	if stage >= druidicStageStarted {
		return []string{
			"Kaqemeex asked me to help purify the druids'",
			"stone circle. I should speak to <col=800000>Sanfew</col>",
			"upstairs in the Taverley herb shop.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Kaqemeex</col> at the stone circle north of",
		"<col=800000>Taverley</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// oneSmallFavourNeedsSanfew reports whether One Small
// Favour owns Sanfew's dialogue (its stages 10, 11 and
// 30); the quest is unported, so the registry lookup
// answers false until it lands (oneSmallFavourNeedsSanfew).
func (d *druidic) oneSmallFavourNeedsSanfew(p *game.Player) bool {
	osf := d.rt.questByKey("one_small_favour")
	if osf == nil || !osf.IsStarted(p) || osf.IsComplete(p) {
		return false
	}
	stage := osf.GetStage(p)
	return stage == 10 || stage == 11 || stage == 30
}

// selectVariant picks each druid's conversation by
// stage (selectVariant). TS returns bare variant names;
// Go names the page explicitly (the after-quest
// variants live on the NPCs' own pages).
func (d *druidic) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := d.quest.GetStage(ctx.Player)
	if ctx.NpcID == kaqemeexNPCID {
		if stage >= druidicStageComplete {
			return plugins.DialogueVariantOnPage("Kaqemeex", "after-druidic-ritual")
		}
		if stage >= druidicStageReturn {
			return plugins.DialogueVariantOnPage(druidicPage, "finishing-up")
		}
		if stage >= druidicStageStarted {
			return plugins.DialogueVariantOnPage(druidicPage, "starting-the-quest-talking-to-kaqemeex-again")
		}
		return plugins.DialogueVariantOnPage(druidicPage, "starting-the-quest")
	}
	if ctx.NpcID == sanfewNPCID {
		if stage == druidicStageStarted {
			return plugins.DialogueVariantOnPage(druidicPage, "talking-to-sanfew")
		}
		if stage == druidicStageGathering {
			return plugins.DialogueVariantOnPage(druidicPage, "gathering-the-ingredients")
		}
		// After the hand-in there is no Druidic-specific
		// Sanfew variant; the post-quest one is canonical
		// once the player owns it back from other quests.
		if stage >= druidicStageComplete {
			return nil
		}
		if stage == druidicStageReturn && !d.oneSmallFavourNeedsSanfew(ctx.Player) {
			return plugins.DialogueVariantOnPage("Sanfew", "after-druidic-ritual")
		}
		return nil
	}
	return nil
}

// answerCondition answers Sanfew's prose conditions
// (answerCondition). The "doesn't" form is checked
// first: it contains "does have" only across the
// apostrophe, but order keeps the intent plain.
func (d *druidic) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != sanfewNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "doesn't have all four meats"):
		return answer(!druidicHasAllMeats(event.Player))
	case strings.Contains(value, "does have all four meats"):
		return answer(druidicHasAllMeats(event.Player))
	case strings.Contains(value, "raw chicken"):
		return answer(druidicHeld(event.Player, rawChickenItemID))
	case strings.Contains(value, "raw beef"):
		return answer(druidicHeld(event.Player, rawBeefItemID))
	case strings.Contains(value, "raw rat meat"):
		return answer(druidicHeld(event.Player, rawRatMeatItemID))
	case strings.Contains(value, "raw bear meat"):
		return answer(druidicHeld(event.Player, rawBearMeatItemID))
	}
	return nil
}

// handleStartHook starts the quest on the "Yes." choice
// (handleStartHook; no pending state — the stage
// commits at once).
func (d *druidic) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != kaqemeexNPCID || event.Hook != druidicStartHook {
		return
	}
	if d.quest.GetStage(event.Player) < druidicStageStarted {
		d.quest.SetStage(event.Player, druidicStageStarted)
	}
}

// handleLine advances to the gathering stage when the
// player accepts Sanfew's request (handleLine).
func (d *druidic) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != sanfewNPCID || event.Text != "Ok, I'll do that then." {
		return
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == druidicPage {
			onPage = true
			break
		}
	}
	if !onPage || d.quest.GetStage(event.Player) != druidicStageStarted {
		return
	}
	d.quest.SetStage(event.Player, druidicStageGathering)
}

// handleAction completes the quest on Kaqemeex's
// finishing-up action (handleAction).
func (d *druidic) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != kaqemeexNPCID || event.StepID != druidicCompleteStep {
		return
	}
	if d.quest.GetStage(event.Player) >= druidicStageReturn && !d.quest.IsComplete(event.Player) {
		d.quest.Complete(event.Player, CompleteOptions{})
	}
}

// handleCondition hands the meats over when Sanfew's
// positive branch is chosen (handleCondition).
func (d *druidic) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != sanfewNPCID || event.StepID != druidicHandInStep {
		return
	}
	if !druidicHasAllMeats(event.Player) {
		return
	}
	inv := event.Player.Inventory()
	if inv == nil {
		return
	}
	for _, itemID := range druidicEnchantedMeats {
		inv.DeleteNumber(itemID, 1)
	}
	d.quest.SetStage(event.Player, druidicStageReturn)
}

// handleItemOnCauldron enchants a raw meat dipped in
// the Cauldron of Thunder (handleItemOnCauldron).
func (d *druidic) handleItemOnCauldron(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != cauldronOfThunderObjectID {
		return
	}
	enchanted, ok := druidicRawToEnchanted[event.ItemID]
	if !ok {
		return
	}
	if d.quest.GetStage(event.Player) != druidicStageGathering {
		event.Player.SendMessage("You have no reason to dip that in the cauldron.")
		event.Handled = true
		return
	}
	inv := event.Player.Inventory()
	if inv == nil {
		return
	}
	inv.DeleteNumber(event.ItemID, 1)
	inv.Adds(enchanted, 1)
	event.Player.SendMessage("You dip the raw meat into the Cauldron of Thunder.")
	event.Handled = true
}

// registerDruidic registers Druidic Ritual and its hooks
// (registerDruidicRitualQuest). No completion jingle
// override: the runtime default (238) applies, as in TS.
func registerDruidic(rt *runtime, api *plugins.Api) *druidic {
	d := &druidic{rt: rt}
	d.quest = rt.registerQuest(api, QuestDef{
		Key:             "druidic_ritual",
		Name:            "Druidic Ritual",
		VarpID:          druidicVarp,
		HasVarp:         true,
		StartedValue:    intPtr(druidicStageStarted),
		CompletionValue: intPtr(druidicStageComplete),
		QuestPoints:     druidicQuestPoints,
		XPRewards:       []XPReward{{SkillID: game.SkillHerblore, Amount: druidicHerbloreXP, Label: "Herblore"}},
		OtherRewards:    []string{"Access to the Herblore skill"},
		BuildJournal:    druidicJournal,
		OnReward:        druidicReward,
	})
	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", d.handleCondition)
	noted := false
	api.OnItemOnObject(d.handleItemOnCauldron, &plugins.ItemUseFilter{Noted: &noted})
	return d
}
