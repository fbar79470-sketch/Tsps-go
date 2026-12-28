package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Cook's Assistant (CooksAssistant.Quest.js, 247 lines):
// the words come from npc-dialogues.json: stage 0 plays
// "Cook's Assistant"/starting-off, in progress
// talking-to-the-cook-again, and complete plays
// "Cook (Lumbridge)"/standard-dialogue-after-cook-s-assistant.
// This file supplies the variant selector, the condition
// answers, the start hook, the ingredient hand-overs
// (a delivered-ingredients bitmask persisted per
// player), and the completion on the Cook's last line.
// Registering the quest flips the Lumbridge range gate
// in cooking (quest:is-complete cooks_assistant).

const (
	cooksVarp          = 29
	cooksStageStarted  = 1
	cooksStageComplete = 2

	cookNPCID = 4626 // COOK_7

	bucketOfMilkItemID = 1927
	eggItemID          = 1944
	potOfFlourItemID   = 1933
	potItemID          = 1931
	bucketItemID       = 1925
	cakeItemID         = 1891

	cooksCookingXP    = 300
	cooksJingle       = 152
	cooksStartHook    = "quest:cook-s-assistant:start"
	cooksStartMessage = "You've started a new quest: <col=081190>Cook's Assistant</col>"

	cooksHandoverMessageID = "qPWhXs"
	cooksMissingMessageID  = "UxCH5X"

	cooksDeliveredAttribute = "cooks-assistant:delivered-ingredients"
)

// cooksRequirement is one required ingredient; the
// delivered bitmask indexes this order.
type cooksRequirement struct {
	itemID int
	label  string
}

var cooksRequirements = []cooksRequirement{
	{itemID: bucketOfMilkItemID, label: "a bucket of milk"},
	{itemID: eggItemID, label: "an egg"},
	{itemID: potOfFlourItemID, label: "a pot of flour"},
}

// cooksMissingOrder is the transcript's "You still need
// to get" order.
var cooksMissingOrder = []int{bucketOfMilkItemID, potOfFlourItemID, eggItemID}

// cooksHandoverLines keys the Cook transcript's
// hand-over lines to the item the player gives.
var cooksHandoverLines = map[string]int{
	"Here's a bucket of milk.": bucketOfMilkItemID,
	"Here's a pot of flour.":   potOfFlourItemID,
	"Here's a fresh egg.":      eggItemID,
}

// cooks is the Cook's Assistant content state.
type cooks struct {
	rt           *runtime
	quest        *Quest
	pendingStart map[*game.Player]bool
}

// carries reports whether the player carries the item:
// the inventory, or (for milk) a bottomless milk bucket
// holding regular milk (carries; the bottomless-milk
// hooks are emitted for the future bucket port).
func (c *cooks) carries(p *game.Player, itemID int) bool {
	if inv := p.Inventory(); inv != nil && inv.GetAmount(itemID) > 0 {
		return true
	}
	if itemID != bucketOfMilkItemID {
		return false
	}
	request := map[string]any{"player": p, "type": itemID, "holds": false}
	c.rt.emitEvent("bottomless-milk:holds", request)
	holds, _ := request["holds"].(bool)
	return holds
}

// takeOne removes one of the item: from the inventory,
// or (for milk) one bottomless-bucket use (takeOne).
func (c *cooks) takeOne(p *game.Player, itemID int) bool {
	if inv := p.Inventory(); inv != nil && inv.GetAmount(itemID) > 0 {
		inv.DeleteNumber(itemID, 1)
		return true
	}
	if itemID != bucketOfMilkItemID {
		return false
	}
	use := map[string]any{"player": p, "type": itemID, "spent": false}
	c.rt.emitEvent("bottomless-milk:spend", use)
	spent, _ := use["spent"].(bool)
	return spent
}

func cooksDelivered(p *game.Player) int {
	return attrInt(p.GetAttribute(cooksDeliveredAttribute))
}

// deliverIngredient hands one ingredient over and marks
// its bit (deliverIngredient).
func (c *cooks) deliverIngredient(p *game.Player, itemID int) {
	index := -1
	for i, req := range cooksRequirements {
		if req.itemID == itemID {
			index = i
			break
		}
	}
	if index < 0 || cooksDelivered(p)&(1<<index) != 0 {
		return
	}
	if !c.takeOne(p, itemID) {
		return
	}
	p.SetAttribute(cooksDeliveredAttribute, cooksDelivered(p)|(1<<index))
}

// hasAllIngredients reports whether every ingredient is
// delivered or carried (hasAllIngredients).
func (c *cooks) hasAllIngredients(p *game.Player) bool {
	delivered := cooksDelivered(p)
	for i, req := range cooksRequirements {
		if delivered&(1<<i) == 0 && !c.carries(p, req.itemID) {
			return false
		}
	}
	return true
}

// hasAnyIngredient reports whether at least one
// undelivered ingredient is carried (hasAnyIngredient).
func (c *cooks) hasAnyIngredient(p *game.Player) bool {
	delivered := cooksDelivered(p)
	for i, req := range cooksRequirements {
		if delivered&(1<<i) == 0 && c.carries(p, req.itemID) {
			return true
		}
	}
	return false
}

const cooksAllDelivered = (1 << 3) - 1

// cooksReward grants the completion reward: 300 Cooking
// XP (grantReward).
func cooksReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillCooking, cooksCookingXP)
	}
}

// cooksJournal renders the journal lines by stage
// (buildJournal).
func cooksJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= cooksStageComplete {
		return []string{
			"<str>It was the Duke of Lumbridge's birthday, but his cook had</str>",
			"<str>forgotten to buy the ingredients he needed to make him a</str>",
			"<str>cake. I brought the cook an egg, some flour and some milk and</str>",
			"<str>the cook made a delicious looking cake with them.</str>",
			"",
			"<str>As a reward he now lets me use his high quality range which</str>",
			"<str>lets me burn things less whenever I wish to cook there.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= cooksStageStarted {
		lines := []string{
			"It is the <col=800000>Duke of Lumbridge's</col> birthday.",
			"His <col=800000>cook</col> needs the following ingredients:",
			"",
		}
		delivered := cooksDelivered(p)
		for i, req := range cooksRequirements {
			if delivered&(1<<i) != 0 {
				lines = append(lines, "<str>"+req.label+"</str>")
			} else {
				lines = append(lines, req.label)
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to the",
		"<col=800000>Cook</col> in the kitchen on the ground floor",
		"of <col=800000>Lumbridge Castle</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// selectVariant picks the Cook's conversation by stage
// (selectVariant).
func (c *cooks) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != cookNPCID {
		return nil
	}
	stage := c.quest.GetStage(ctx.Player)
	if stage >= cooksStageComplete {
		return plugins.DialogueVariantOnPage("Cook (Lumbridge)", "standard-dialogue-after-cook-s-assistant")
	}
	if stage >= cooksStageStarted {
		return plugins.DialogueVariantOnPage("Cook's Assistant", "talking-to-the-cook-again")
	}
	return plugins.DialogueVariantOnPage("Cook's Assistant", "starting-off")
}

// answerCondition answers the Cook transcript's prose
// conditions (answerCondition). Order matters: the
// negative forms contain the positive substrings.
func (c *cooks) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != cookNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	inv := event.Player.Inventory()
	has := func(itemID int) bool { return inv != nil && inv.GetAmount(itemID) > 0 }
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "does not have an empty pot"):
		return answer(!has(potItemID))
	case strings.Contains(value, "has an empty pot"):
		return answer(has(potItemID))
	case strings.Contains(value, "does not have an empty bucket"):
		return answer(!has(bucketItemID))
	case strings.Contains(value, "has an empty bucket"):
		return answer(has(bucketItemID))
	case strings.Contains(value, "already has the necessary items"):
		return answer(c.hasAllIngredients(event.Player))
	case strings.Contains(value, "doesn't have the necessary items"):
		return answer(!c.hasAllIngredients(event.Player))
	case strings.Contains(value, "has not obtained anything yet"):
		return answer(!c.hasAnyIngredient(event.Player) && cooksDelivered(event.Player) != cooksAllDelivered)
	case strings.Contains(value, "hasn't handed in at least one item"):
		return answer(cooksDelivered(event.Player) != cooksAllDelivered)
	case strings.Contains(value, "has brought all the ingredients"):
		return answer(c.hasAllIngredients(event.Player))
	case strings.Contains(value, "has not brought all the ingredients"):
		return answer(!c.hasAllIngredients(event.Player))
	case strings.Contains(value, "has the ingredients"):
		return answer(c.hasAnyIngredient(event.Player) || cooksDelivered(event.Player) == cooksAllDelivered)
	case strings.Contains(value, "free-to-play world"):
		return answer(!c.rt.membersWorld)
	case strings.Contains(value, "members' world"):
		return answer(c.rt.membersWorld)
	}
	return nil
}

// handleLine commits the quest start, plays the
// hand-over lines and completes on the Cook's last
// line (handleDialogueLine). The transcript always
// reads all three "Here's a ..." lines; the ones for
// ingredients the player is not carrying are skipped.
func (c *cooks) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != cookNPCID {
		return
	}
	player := event.Player
	if event.Text == "Yes, I'll help you." && c.pendingStart[player] {
		event.After = func() {
			delete(c.pendingStart, player)
			if c.quest.GetStage(player) != 0 {
				return
			}
			c.quest.SetStage(player, cooksStageStarted)
			player.SendMessage(cooksStartMessage)
		}
	}
	if itemID, isHandover := cooksHandoverLines[event.Text]; isHandover {
		index := -1
		for i, req := range cooksRequirements {
			if req.itemID == itemID {
				index = i
				break
			}
		}
		if index >= 0 && (cooksDelivered(player)&(1<<index) != 0 || !c.carries(player, itemID)) {
			event.Skip = true
		} else if index >= 0 {
			event.After = func() { c.deliverIngredient(player, itemID) }
		}
	}
	if event.Text == "Maybe, but I won't be holding my breath." {
		event.After = func() {
			if c.quest.GetStage(player) == cooksStageStarted && cooksDelivered(player) == cooksAllDelivered {
				c.quest.Complete(player, CompleteOptions{})
			}
		}
	}
}

// handleStartHook records the accepted start (the "Yes."
// choice on "Start the Cook's Assistant quest?" carries
// the quest slug; handleStartHook).
func (c *cooks) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != cookNPCID || event.Hook != cooksStartHook || c.quest.GetStage(event.Player) != 0 {
		return
	}
	c.pendingStart[event.Player] = true
}

// handleHandIn plays the all-at-once hand-over box and
// the still-needed statement (handleHandIn).
func (c *cooks) handleHandIn(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != cookNPCID {
		return
	}
	if c.quest.GetStage(event.Player) != cooksStageStarted {
		return
	}
	player := event.Player
	if event.StepID == cooksHandoverMessageID && c.hasAllIngredients(player) {
		event.Box = &game.NpcDialogueBox{Items: []int{potOfFlourItemID, bucketOfMilkItemID}}
		event.After = func() {
			for _, req := range cooksRequirements {
				c.deliverIngredient(player, req.itemID)
			}
		}
	}
	if event.StepID == cooksMissingMessageID {
		delivered := cooksDelivered(player)
		lines := []string{"You still need to get:"}
		for _, itemID := range cooksMissingOrder {
			for i, req := range cooksRequirements {
				if req.itemID == itemID && delivered&(1<<i) == 0 {
					lines = append(lines, strings.ToUpper(req.label[:1])+req.label[1:])
				}
			}
		}
		event.Text = strings.Join(lines, "<br>")
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
}

// registerCooks registers Cook's Assistant and its hooks
// (registerCooksAssistantQuest).
func registerCooks(rt *runtime, api *plugins.Api) *cooks {
	jingle := cooksJingle
	scrollItem := cakeItemID
	c := &cooks{rt: rt, pendingStart: make(map[*game.Player]bool)}
	c.quest = rt.registerQuest(api, QuestDef{
		Key:                "cooks_assistant",
		Name:               "Cook's Assistant",
		VarpID:             cooksVarp,
		HasVarp:            true,
		StartedValue:       intPtr(cooksStageStarted),
		CompletionValue:    intPtr(cooksStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillCooking, Amount: cooksCookingXP, Label: "Cooking"}},
		ScrollItemID:       &scrollItem,
		BuildJournal:       cooksJournal,
		OnReward:           cooksReward,
	})
	api.PersistAttribute(cooksDeliveredAttribute, 0)
	api.OnNpcDialogueVariant(c.selectVariant)
	api.OnNpcDialogueCondition(c.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", c.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", c.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", c.handleHandIn)
	return c
}
