package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Witch's Potion (WitchsPotion.Quest.js, 249 lines):
// the words come from npc-dialogues.json: stage 0 plays
// "Witch's Potion"/starting-off-talking-to-hetty, in
// progress the none/some/all acquiring variants by
// carried ingredients, ingredients given plays
// ...-again-before-drinking-from-the-cauldron, and
// complete plays "Hetty"/standard-dialogue-after-
// completing-witch-s-potion. This file supplies the
// variant selector, the condition answers (the "only
// has" prose sets), the start hook, the hand-in, the
// cauldron drink (which completes the quest), and the
// rat's-tail drop on rat death.

const (
	witchsVarp             = 67
	witchsStageStarted     = 1
	witchsStageGiven       = 2
	witchsStageComplete    = 3
	hettyNPCID             = 4619
	hettyCauldronObjectID  = 2024 // CAULDRON_2
	eyeOfNewtItemID        = 221
	ratsTailItemID         = 300
	onionItemID            = 1957
	burntMeatItemID        = 2146
	witchsMagicXP          = 325
	witchsJingle           = 154
	witchsStartHook        = "quest:witch-s-potion:start"
	witchsStartMessage     = "You've started a new quest: <col=081190>Witch's Potion</col>"
	witchsHandInStep       = "Q5Eb7j"
	witchsDrinkMessageStep = "oLsPKg"
	witchsCompleteStep     = "OpbvIv"
	witchsCauldronMissLine = "As nice as that looks, I think I'll give it a miss for now."
)

// witchsRequirement is one required ingredient.
type witchsRequirement struct {
	itemID int
	label  string
}

var witchsRequirements = []witchsRequirement{
	{itemID: eyeOfNewtItemID, label: "An eye of newt"},
	{itemID: ratsTailItemID, label: "A rat's tail"},
	{itemID: onionItemID, label: "An onion"},
	{itemID: burntMeatItemID, label: "A piece of burnt meat"},
}

// witchsConditionItems are the item keywords as they
// appear in the wiki condition prose.
var witchsConditionItems = []struct {
	itemID   int
	keywords []string
}{
	{itemID: ratsTailItemID, keywords: []string{"rat's tail", "rats tail"}},
	{itemID: burntMeatItemID, keywords: []string{"burnt meat"}},
	{itemID: onionItemID, keywords: []string{"onion"}},
	{itemID: eyeOfNewtItemID, keywords: []string{"eye of newt"}},
}

// witchsRatNPCIDs are the rats that drop a rat's tail
// (RAT_NPC_IDS: the enumerated rats plus 6224-6229,
// which have no generated identifier).
var witchsRatNPCIDs = map[int]bool{
	1020: true, 1021: true, 1022: true, 2492: true, 2513: true,
	2854: true, 2855: true, 4610: true, 4611: true, 4612: true,
	4613: true, 4614: true, 4615: true, 4616: true, 4617: true,
	4618: true, 6224: true, 6225: true, 6226: true, 6227: true,
	6228: true, 6229: true,
}

// witchs is the Witch's Potion content state.
type witchs struct {
	rt       *runtime
	quest    *Quest
	accepted map[*game.Player]bool
}

func witchsHasItem(p *game.Player, itemID int) bool {
	inv := p.Inventory()
	return inv != nil && inv.GetAmount(itemID) > 0
}

func witchsHeldCount(p *game.Player) int {
	held := 0
	for _, req := range witchsRequirements {
		if witchsHasItem(p, req.itemID) {
			held++
		}
	}
	return held
}

func witchsHasAll(p *game.Player) bool {
	return witchsHeldCount(p) == len(witchsRequirements)
}

// witchsReward grants the completion reward: 325 Magic
// XP (reward).
func witchsReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if skills := p.Skills(); skills != nil {
		skills.AddExperiences(game.SkillMagic, witchsMagicXP)
	}
}

// witchsJournal renders the journal lines by stage
// (buildJournal).
func witchsJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= witchsStageComplete {
		return []string{
			"<str>I brought Hetty an onion, a rat's tail,</str>",
			"<str>a piece of burnt meat and an eye of newt.</str>",
			"<str>I drank from her cauldron and my magic power increased.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= witchsStageGiven {
		return []string{
			"<str>I brought Hetty all the ingredients for her potion.</str>",
			"",
			"I should <col=800000>drink from the cauldron</col> and improve my magic.",
		}
	}
	if stage >= witchsStageStarted {
		lines := []string{
			"<str>I spoke to Hetty in Rimmington.</str>",
			"She can increase my magic power if I bring:",
			"",
		}
		for _, req := range witchsRequirements {
			if witchsHasItem(p, req.itemID) {
				lines = append(lines, "<str>"+req.label+"</str>")
			} else {
				lines = append(lines, req.label)
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Hetty</col> in her house in <col=800000>Rimmington</col>,",
		"west of <col=800000>Port Sarim</col>.",
		"",
		"There aren't any requirements for this quest.",
	}
}

// selectVariant picks Hetty's conversation by stage and
// carried ingredients (selectVariant).
func (w *witchs) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != hettyNPCID {
		return nil
	}
	stage := w.quest.GetStage(ctx.Player)
	if stage >= witchsStageComplete {
		return plugins.DialogueVariantOnPage("Hetty", "standard-dialogue-after-completing-witch-s-potion")
	}
	if stage >= witchsStageGiven {
		return plugins.DialogueVariantOnPage("Witch's Potion", "acquiring-the-items-talking-to-hetty-again-before-drinking-from-the-cauldron")
	}
	if stage >= witchsStageStarted {
		held := witchsHeldCount(ctx.Player)
		if held == len(witchsRequirements) {
			return plugins.DialogueVariantOnPage("Witch's Potion", "acquiring-the-items-talking-to-hetty-with-all-the-items")
		}
		if held == 0 {
			return plugins.DialogueVariantOnPage("Witch's Potion", "acquiring-the-items-talking-to-hetty-with-none-of-the-items")
		}
		return plugins.DialogueVariantOnPage("Witch's Potion", "acquiring-the-items-talking-to-hetty-with-some-of-the-items")
	}
	return plugins.DialogueVariantOnPage("Witch's Potion", "starting-off-talking-to-hetty")
}

// answerCondition answers the "only has" prose
// conditions: the mentioned set must equal the held set
// (conditionMatches). Returns nil for other prose.
func (w *witchs) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != hettyNPCID {
		return nil
	}
	value := strings.ToLower(event.Text)
	if !strings.HasPrefix(value, "if the player only has") {
		return nil
	}
	mentioned := make(map[int]bool)
	for _, item := range witchsConditionItems {
		for _, keyword := range item.keywords {
			if strings.Contains(value, keyword) {
				mentioned[item.itemID] = true
				break
			}
		}
	}
	held := 0
	for _, req := range witchsRequirements {
		if witchsHasItem(event.Player, req.itemID) {
			held++
			if !mentioned[req.itemID] {
				answer := false
				return &answer
			}
		}
	}
	answer := len(mentioned) == held
	return &answer
}

// handleStartHook records the accepted start (handleStartHook).
func (w *witchs) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != hettyNPCID || event.Hook != witchsStartHook {
		return
	}
	if w.quest.GetStage(event.Player) >= witchsStageStarted {
		return
	}
	w.accepted[event.Player] = true
}

// handleHandIn plays the hand-over statement box
// (handleHandIn): the transcript prints its own
// hand-over line; without all four ingredients the
// conversation ends.
func (w *witchs) handleHandIn(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != hettyNPCID || event.StepID != witchsHandInStep {
		return
	}
	if !witchsHasAll(event.Player) {
		event.Handled = true
		event.End = true
		return
	}
	event.Box = &game.NpcDialogueBox{Statement: true}
}

// handleLine commits the quest start on Hetty's
// ingredient list and hands the ingredients over on
// "Ok, now drink from the cauldron." (renderQuestLine).
func (w *witchs) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != hettyNPCID {
		return
	}
	player := event.Player
	if strings.HasPrefix(event.Text, "You need an eye of newt, a rat's tail, an onion...") {
		event.Before = func() {
			if !w.accepted[player] || w.quest.GetStage(player) != 0 {
				return
			}
			delete(w.accepted, player)
			w.quest.SetStage(player, witchsStageStarted)
			player.SendMessage(witchsStartMessage)
		}
	}
	if event.Text == "Ok, now drink from the cauldron." {
		event.Before = func() {
			if w.quest.GetStage(player) != witchsStageStarted || !witchsHasAll(player) {
				return
			}
			inv := player.Inventory()
			if inv == nil {
				return
			}
			for _, req := range witchsRequirements {
				inv.DeleteNumber(req.itemID, 1)
			}
			w.quest.SetStage(player, witchsStageGiven)
		}
	}
}

// handleCauldronAction plays the drink box and completes
// the quest on the transcript's completion action
// (handleCauldronAction).
func (w *witchs) handleCauldronAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != hettyNPCID {
		return
	}
	if event.StepID == witchsDrinkMessageStep {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	if event.StepID == witchsCompleteStep && w.quest.GetStage(event.Player) == witchsStageGiven {
		w.quest.Complete(event.Player, CompleteOptions{})
		event.Handled = true
		event.End = true
	}
}

// handleCauldronClick plays the drink transcript once
// the ingredients are given, else the player's refusal
// line (handleCauldronClick).
func (w *witchs) handleCauldronClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if w.quest.GetStage(player) == witchsStageGiven {
		hetty := w.rt.findNPC(player, hettyNPCID, 8)
		w.rt.startTranscript(player, hettyNPCID, "Witch's Potion", "acquiring-the-items-drinking-from-the-cauldron", hetty)
		return true
	}
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewPlayerDialogue(0, witchsCauldronMissLine)))
	}
	return true
}

// handleRatDeath drops a rat's tail from rats while the
// quest is in progress and none is carried
// (handleRatDeath).
func (w *witchs) handleRatDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	if !witchsRatNPCIDs[event.NpcID] {
		return
	}
	stage := w.quest.GetStage(event.Killer)
	if stage < witchsStageStarted || stage >= witchsStageComplete {
		return
	}
	if witchsHasItem(event.Killer, ratsTailItemID) {
		return
	}
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(ratsTailItemID, 1), event.Location, event.Killer)
	}
}

// registerWitchs registers Witch's Potion and its hooks
// (registerWitchsPotionQuest).
func registerWitchs(rt *runtime, api *plugins.Api) *witchs {
	jingle := witchsJingle
	scrollItem := eyeOfNewtItemID
	w := &witchs{rt: rt, accepted: make(map[*game.Player]bool)}
	w.quest = rt.registerQuest(api, QuestDef{
		Key:                "witchs_potion",
		Name:               "Witch's Potion",
		VarpID:             witchsVarp,
		HasVarp:            true,
		StartedValue:       intPtr(witchsStageStarted),
		CompletionValue:    intPtr(witchsStageComplete),
		QuestPoints:        1,
		CompletionJingleID: &jingle,
		XPRewards:          []XPReward{{SkillID: game.SkillMagic, Amount: witchsMagicXP, Label: "Magic"}},
		ScrollItemID:       &scrollItem,
		BuildJournal:       witchsJournal,
		OnReward:           witchsReward,
	})
	api.OnNpcDialogueVariant(w.selectVariant)
	api.OnNpcDialogueCondition(w.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", w.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", w.handleHandIn)
	api.OnCustomEvent("npc-dialogue:action", w.handleCauldronAction)
	api.OnCustomEvent("npc-dialogue:line", w.handleLine)
	api.OnNpcDeath(w.handleRatDeath)
	api.OnObjectFirstClick([]int{hettyCauldronObjectID}, w.handleCauldronClick)
	return w
}
