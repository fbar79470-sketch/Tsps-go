package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// His Faithful Servants (HisFaithfulServants.Quest.js,
// 359 lines, miniquest, DT2 prerequisite). Talk to the
// Strange Old Man, defeat the six Barrows brothers and
// take the strange icon from the chest, return it; he
// destroys it and hands over a dusty lamp (20,000 Prayer
// XP) and a crypt map.
//
// Cache quest row 3250: varbit 14973 "hfs" (varp 3894),
// ends at 10. Words come from the "His Faithful Servants"
// transcript. The Barrows plugin owns the brothers and
// chest, so the icon is added on its collection-log loot
// event (and, in Go, also on "barrows:chest-looted": the
// Go chest emits collection-log per item before saving
// the looted run, so the attribute only reads looted by
// the chest-looted emit; the chest-count dedupe keeps
// the pair to one attempt, as upstream).
//
// The reward bits 14974/14975 have no exposed polarity
// contract, so lamp/map used state is durable attributes.

const (
	hfsVarp           = 3894
	hfsVarbit         = 14973
	hfsStageStarted   = 2
	hfsStageIcon      = 4
	hfsStageHandedIn  = 6
	hfsStageDestroyed = 8
	hfsStageComplete  = 10

	hfsStrangeOldManID = 1671 // NpcIdentifiers.STRANGE_OLD_MAN
	hfsStrangeIconID   = 28130
	hfsShatteredIconID = 28131
	hfsDustyLampID     = 28132
	hfsCryptMapID      = 28133
	hfsCrumblingTomeID = 4707
	hfsCrumblingTome2  = 15731
	hfsPrayerXP        = 20000

	hfsPage              = "His Faithful Servants"
	hfsIntro             = "starting-out-talking-to-the-strange-old-man"
	hfsWithoutIcon       = "starting-out-talking-to-him-again-without-the-icon"
	hfsWithIcon          = "giving-the-strange-icon"
	hfsGivenRecovery     = "giving-the-strange-icon-if-the-player-gives-the-strange-old-man-the-icon"
	hfsDestroyedRecovery = "giving-the-strange-icon-if-the-strange-old-man-destroyed-the-icon"
	hfsClaimLater        = "giving-the-strange-icon-if-the-player-claims-the-lamp-or-map-later"

	hfsMsgGiveTome      = "MykpJe"
	hfsMsgGiveIcon      = "UbCs8y"
	hfsMsgIconDestroyed = "F5Q98i"
	hfsMsgReward        = "ShNyAX"
	hfsMsgClaimBoth     = "QxZGeY"
	hfsMsgClaimLamp     = "PSnOhU"
	hfsMsgClaimMap      = "I0bAY_"

	hfsBarrowsAttr = "barrows"
	hfsLampUsed    = "his-faithful-servants:lamp-used"
	hfsMapUsed     = "his-faithful-servants:crypt-map-studied"
	hfsPriestKey   = "priest_in_peril"
	hfsStartMsg    = "You've started a new miniquest: <col=081190>His Faithful Servants</col>"
)

type hisFaithfulServants struct {
	rt       *runtime
	api      *plugins.Api
	quest    *Quest
	attempts map[*game.Player]int
}

func (h *hisFaithfulServants) ownsIcon(p *game.Player) bool {
	return p83Owned(p, hfsStrangeIconID)
}
func (h *hisFaithfulServants) ownsTome(p *game.Player) bool {
	return p83Owned(p, hfsCrumblingTomeID) || p83Owned(p, hfsCrumblingTome2)
}
func (h *hisFaithfulServants) lampUsed(p *game.Player) bool {
	return p81Attr(p, hfsLampUsed) == 1
}
func (h *hisFaithfulServants) mapUsed(p *game.Player) bool {
	return p81Attr(p, hfsMapUsed) == 1
}

func (h *hisFaithfulServants) missingRewards(p *game.Player) []int {
	var missing []int
	if !h.lampUsed(p) && !p83Owned(p, hfsDustyLampID) {
		missing = append(missing, hfsDustyLampID)
	}
	if !h.mapUsed(p) && !p83Owned(p, hfsCryptMapID) {
		missing = append(missing, hfsCryptMapID)
	}
	return missing
}

func (h *hisFaithfulServants) giveRewards(p *game.Player, missing []int) bool {
	if p81FreeSlots(p) < len(missing) {
		p.Inventory().Full()
		return false
	}
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	return true
}

func (h *hisFaithfulServants) play(p *game.Player, variant string) bool {
	return h.rt.startTranscript(p, hfsStrangeOldManID, hfsPage, variant, nil)
}

func (h *hisFaithfulServants) variantFor(p *game.Player) (string, bool) {
	stage := h.quest.GetStage(p)
	switch {
	case stage >= hfsStageStarted && stage < hfsStageHandedIn:
		if h.ownsIcon(p) {
			return hfsWithIcon, true
		}
		return hfsWithoutIcon, true
	case stage == hfsStageHandedIn:
		return hfsGivenRecovery, true
	case stage == hfsStageDestroyed:
		return hfsDestroyedRecovery, true
	case stage >= hfsStageComplete && len(h.missingRewards(p)) > 0:
		return hfsClaimLater, true
	case stage == 0 && k132aQuestComplete(h.rt, p, hfsPriestKey):
		return hfsIntro, true
	}
	return "", false
}

func (h *hisFaithfulServants) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != hfsStrangeOldManID {
		return nil
	}
	if variant, ok := h.variantFor(ctx.Player); ok {
		return p81Variant(hfsPage, variant)
	}
	return nil
}

func (h *hisFaithfulServants) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != hfsStrangeOldManID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "does not have the crumbling tome") {
		return p81Answer(!h.ownsTome(p))
	}
	if strings.Contains(value, "has the crumbling tome") {
		return p81Answer(h.ownsTome(p))
	}
	missing := h.missingRewards(p)
	has := func(id int) bool {
		for _, m := range missing {
			if m == id {
				return true
			}
		}
		return false
	}
	if strings.Contains(value, "has not claimed the lamp nor the map") {
		return p81Answer(has(hfsDustyLampID) && has(hfsCryptMapID))
	}
	if strings.Contains(value, "has not claimed the lamp") {
		return p81Answer(has(hfsDustyLampID))
	}
	if strings.Contains(value, "has not claimed the map") {
		return p81Answer(has(hfsCryptMapID))
	}
	return nil
}

func (h *hisFaithfulServants) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != hfsStrangeOldManID || event.Text != "It's time." {
		return
	}
	player := event.Player
	event.Before = func() {
		if h.quest.GetStage(player) != 0 || !k132aQuestComplete(h.rt, player, hfsPriestKey) {
			return
		}
		h.quest.SetStage(player, hfsStageStarted)
		player.SendMessage(hfsStartMsg)
	}
}

func (h *hisFaithfulServants) handleNpcTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if variant, ok := h.variantFor(event.Player); ok {
		return h.play(event.Player, variant)
	}
	return false
}

func (h *hisFaithfulServants) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != hfsStrangeOldManID {
		return
	}
	p := event.Player
	switch event.StepID {
	case hfsMsgGiveTome:
		if h.ownsTome(p) {
			return
		}
		if p81FreeSlots(p) < 1 {
			p.Inventory().Full()
			event.Handled = true
			event.End = true
			return
		}
		p81Give(p, hfsCrumblingTomeID, 1)
		event.Box = &game.NpcDialogueBox{Items: []int{hfsCrumblingTomeID}}
	case hfsMsgGiveIcon:
		if h.quest.GetStage(p) < hfsStageIcon || h.quest.IsComplete(p) || !p81Has(p, hfsStrangeIconID, 1) {
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, hfsStrangeIconID, 1)
		h.quest.SetStage(p, hfsStageHandedIn)
		event.Box = &game.NpcDialogueBox{Items: []int{hfsStrangeIconID}}
	case hfsMsgIconDestroyed:
		if h.quest.GetStage(p) < hfsStageHandedIn || h.quest.IsComplete(p) {
			event.Handled = true
			event.End = true
			return
		}
		h.quest.SetStage(p, hfsStageDestroyed)
		event.Box = &game.NpcDialogueBox{Items: []int{hfsShatteredIconID}}
	case hfsMsgReward:
		if h.quest.IsComplete(p) {
			event.Box = &game.NpcDialogueBox{Items: []int{hfsDustyLampID, hfsCryptMapID}}
			event.Handled = true
			event.End = true
			return
		}
		if !h.giveRewards(p, h.missingRewards(p)) {
			event.Handled = true
			event.End = true
			return
		}
		event.Box = &game.NpcDialogueBox{Items: []int{hfsDustyLampID, hfsCryptMapID}}
		h.quest.Complete(p, CompleteOptions{})
	default:
		var claimBox []int
		switch event.StepID {
		case hfsMsgClaimBoth:
			claimBox = []int{hfsDustyLampID, hfsCryptMapID}
		case hfsMsgClaimLamp:
			claimBox = []int{hfsDustyLampID}
		case hfsMsgClaimMap:
			claimBox = []int{hfsCryptMapID}
		default:
			return
		}
		if !h.giveRewards(p, h.missingRewards(p)) {
			event.Handled = true
			event.End = true
			return
		}
		event.Box = &game.NpcDialogueBox{Items: claimBox}
		if h.quest.GetStage(p) < hfsStageComplete {
			if p81Has(p, hfsStrangeIconID, 1) {
				p81Delete(p, hfsStrangeIconID, 1)
			}
			h.quest.Complete(p, CompleteOptions{})
		}
	}
}

// handleChestLoot reads the Barrows run attribute
// (map[string]any: looted, killed, chests).
func (h *hisFaithfulServants) handleChestLoot(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	run, _ := p.GetAttribute(hfsBarrowsAttr).(map[string]any)
	if run == nil {
		return
	}
	looted, _ := run["looted"].(bool)
	killed, _ := run["killed"].([]any)
	if !looted || len(killed) != 6 {
		return
	}
	stage := h.quest.GetStage(p)
	if stage < hfsStageStarted || stage >= hfsStageHandedIn || h.ownsIcon(p) {
		return
	}
	chest := attrInt(run["chests"])
	if attempted, seen := h.attempts[p]; seen && attempted == chest {
		return
	}
	h.attempts[p] = chest
	before := p.Inventory().GetAmount(hfsStrangeIconID)
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return
	}
	p81Give(p, hfsStrangeIconID, 1)
	if p.Inventory().GetAmount(hfsStrangeIconID) <= before {
		return
	}
	h.quest.SetStage(p, hfsStageIcon)
}

func (h *hisFaithfulServants) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != hfsDustyLampID {
		return false
	}
	p, slot := event.Player, event.Slot
	if h.lampUsed(p) {
		p.SendMessage("You have already used the dusty lamp.")
		return true
	}
	if !p81Has(p, hfsDustyLampID, 1) || p.Inventory().ItemAt(slot).ID() != hfsDustyLampID {
		return false
	}
	h.api.SendMultiChatboxPrompt(p, "Use the lamp to receive 20,000 Prayer experience?",
		"Yes.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			if h.lampUsed(player) || !p81Has(player, hfsDustyLampID, 1) ||
				player.Inventory().ItemAt(slot).ID() != hfsDustyLampID {
				return
			}
			before := player.Skills().Experience(game.SkillPrayer)
			player.Skills().AddExperiences(game.SkillPrayer, hfsPrayerXP)
			if player.Skills().Experience(game.SkillPrayer) == before {
				return
			}
			player.Inventory().DeleteAtSlot(slot, 1, true)
			player.SetAttribute(hfsLampUsed, 1)
			p85Play(player, []p85Step{p85ItemStatement(hfsDustyLampID,
				"Your wish has been granted! You have been awarded 20,000 Prayer experience!")})
		}),
		"No.", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			if sender := p81SenderOf(player); sender != nil {
				sender.SendInterfaceRemoval()
			}
		}))
	return true
}

func (h *hisFaithfulServants) studyMap(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != hfsCryptMapID {
		return false
	}
	p, slot := event.Player, event.Slot
	if h.mapUsed(p) {
		p.SendMessage("You have already studied the crypt map.")
		return true
	}
	if p.Inventory().ItemAt(slot).ID() != hfsCryptMapID {
		return false
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	p.SetAttribute(hfsMapUsed, 1)
	h.api.EmitCustomEvent("barrows:minimap-reveal", map[string]any{"player": p})
	p85Play(p, []p85Step{p85ItemStatement(hfsCryptMapID,
		"It's a map of the Barrows Crypt. You carefully study it and memorise all the details. You then discard it.")})
	return true
}

func (h *hisFaithfulServants) preventLampBanking(event *plugins.CanBankItemEvent) {
	if event == nil || event.Player == nil || event.Item.ID() != hfsDustyLampID {
		return
	}
	allow := false
	event.Allow = &allow
	if !event.Quiet {
		event.Player.SendMessage("The dusty lamp cannot be placed in the bank.")
	}
}

func (h *hisFaithfulServants) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= hfsStageComplete:
		return []string{
			"<str>I retrieved the strange icon from the Barrows for the</str>",
			"<str>Strange Old Man, who destroyed it.</str>",
			"<str>He gave me a dusty lamp and a crypt map.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	case stage >= hfsStageHandedIn:
		return []string{"I should return to the <col=800000>Strange Old Man</col> for my reward."}
	case stage >= hfsStageIcon:
		return []string{"I have the <col=800000>strange icon</col>; I should take it to the",
			"<col=800000>Strange Old Man</col> at the Barrows."}
	case stage >= hfsStageStarted:
		return []string{"I need to defeat all six <col=800000>Barrows brothers</col> and",
			"search the chest for the <col=800000>strange icon</col>."}
	default:
		return []string{
			"I can start this miniquest by talking to the",
			"<col=800000>Strange Old Man</col> at the Barrows, east of Mort'ton.",
			"",
			"I must have completed <col=800000>Priest in Peril</col>.",
		}
	}
}

func registerHisFaithfulServants(rt *runtime, api *plugins.Api) *hisFaithfulServants {
	h := &hisFaithfulServants{rt: rt, api: api, attempts: map[*game.Player]int{}}
	api.PersistAttribute(hfsLampUsed, 0)
	api.PersistAttribute(hfsMapUsed, 0)
	h.quest = rt.registerQuest(api, QuestDef{
		Key:             "his_faithful_servants",
		Name:            hfsPage,
		VarpID:          hfsVarp,
		HasVarp:         true,
		VarbitID:        hfsVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(hfsStageStarted),
		CompletionValue: intPtr(hfsStageComplete),
		QuestPoints:     0,
		ScrollItemID:    intPtr(hfsDustyLampID),
		OtherRewards:    []string{"Dusty lamp (20,000 Prayer XP)", "Crypt map"},
		BuildJournal:    h.journal,
	})
	api.OnNpcDialogueVariant(h.selectVariant)
	api.OnNpcDialogueCondition(h.answerCondition)
	api.OnNpcInteraction("Strange Old Man", map[string]plugins.NpcInteractionHandler{
		"Talk-to": h.handleNpcTalk,
	})
	api.OnCustomEvent("npc-dialogue:line", h.handleLine)
	api.OnCustomEvent("npc-dialogue:action", h.handleDialogueAction)
	api.OnCustomEvent("collection-log:obtain", h.handleChestLoot)
	api.OnCustomEvent("barrows:chest-looted", h.handleChestLoot)
	api.OnItemActionNamed("Dusty lamp", map[string]plugins.ItemActionHandler{"Rub": h.rubLamp}, nil)
	api.OnItemActionNamed("Crypt map", map[string]plugins.ItemActionHandler{"Study": h.studyMap}, nil)
	api.OnCanBankItem(h.preventLampBanking)
	return h
}
