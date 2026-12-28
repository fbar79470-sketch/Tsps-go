// The ghost disciples hand over the ecto-tokens worship
// earns and, after the hard Morytania diary, the
// bonecrusher (Disciples.Ectofuntus.js). Their Wiki
// transcript (npc-dialogues.json, NPC 2988) holds the
// words; this picks the variant and answers its
// conditions. A ghostspeak amulet or Morytania legs 2 or
// better are needed to understand them.
//
// The condition prose and speech lines below are verified
// verbatim against the Ghost disciple transcript in
// data/definitions/npc-dialogues.json: "If the player has
// a full inventory" and "If the player has room in their
// inventory" carry no colon there, the bonecrusher pair
// carry one.
package ectofuntus

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	ghostDiscipleName = "Ghost disciple"

	noGhostspeakVariant = "without-a-ghostspeak-amulet"
	claimVariant        = "claiming-tokens"
	bonecrusherVariant  = "after-completing-the-hard-morytania-diary"

	fullInventoryCondition  = "If the player has a full inventory"
	roomInventoryCondition  = "If the player has room in their inventory"
	noBonecrusherCondition  = "If the player does not have a bonecrusher:"
	hasBonecrusherCondition = "If the player already has a bonecrusher:"

	claimLine       = "Certainly, mortal. Here's [number] ectotokens."
	noRoomLine      = "I have [number] ectotokens waiting for you mortal, but you do not have room in your inventory for them."
	bonecrusherLine = "Compliments of Morytania for your efforts throughout the tasks set."
)

// registerDisciples wires the disciple hooks
// (Disciples.Ectofuntus.js attachDisciples).
func (e *ectofuntus) registerDisciples(api *plugins.Api) {
	api.OnNpcDialogueVariant(e.dialogueVariant)
	api.OnNpcDialogueCondition(e.dialogueCondition)
	api.OnCustomEvent(plugins.NpcDialogueLineEventName, e.dialogueLine)
}

// isDisciple reports whether a dialogue definition is a
// Ghost disciple (Disciples isDisciple).
func isDisciple(definition plugins.NpcDefinition) bool {
	return definition != nil && definition.Name() == ghostDiscipleName
}

// understands reports whether the player can understand
// the disciples: a ghostspeak amulet in the amulet slot
// or Morytania legs 2-4 in the leg slot (Disciples
// understands). The 18651-18653 legs are not in TS's set
// and do not count.
func understands(player *game.Player) bool {
	if player == nil || player.Equipment() == nil {
		return false
	}
	equipment := player.Equipment()
	amulet := equipment.ItemAt(game.AmuletSlot).ID()
	legs := equipment.ItemAt(game.LegSlot).ID()
	return amulet == GhostspeakAmuletID || amulet == GhostspeakAmulet2ID ||
		legs == MorytaniaLegs2ID || legs == MorytaniaLegs3ID || legs == MorytaniaLegs4ID
}

// hardDiaryDone asks diary:is-complete for the hard
// Morytania diary (Disciples hardDiaryDone): an
// unanswered query is not complete (fail-closed).
func (e *ectofuntus) hardDiaryDone(player *game.Player) bool {
	if e.diaryIsComplete != nil {
		if v, ok := e.diaryIsComplete(player, "morytania", "hard"); ok {
			return v
		}
		return false
	}
	req := &DiaryCompleteRequest{Player: player, Diary: "morytania", Tier: "hard"}
	e.emitEvent(DiaryCompleteEventName, req)
	return req.Answered && req.Complete
}

// ownsBonecrusher reports whether the player owns a
// bonecrusher: carried, or held in any bank tab
// (Disciples ownsBonecrusher, over game.BankContains).
func ownsBonecrusher(player *game.Player) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	return player.Inventory().Contains(BonecrusherID) ||
		game.BankContains(player, game.NewItem(BonecrusherID, 1))
}

// hasRoomForTokens reports whether every unclaimed token
// fits (Disciples hasRoomForTokens): add() can clamp an
// existing token stack even when the inventory has a free
// slot, so the addable amount must equal the count.
func (e *ectofuntus) hasRoomForTokens(player *game.Player) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	count := e.tokens(player)
	if count <= 0 {
		return false
	}
	return player.Inventory().GetAddableAmount(game.NewItem(EctoTokenID, count)) == count
}

// dialogueVariant picks the disciple transcript variant
// (Disciples dialogueVariant): no ghostspeak, then
// claiming, then the diary variant, else the default.
func (e *ectofuntus) dialogueVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil || !isDisciple(event.Definition) {
		return nil
	}
	player := event.Player
	if !understands(player) {
		return plugins.DialogueVariant(noGhostspeakVariant)
	}
	if e.tokens(player) > 0 {
		return plugins.DialogueVariant(claimVariant)
	}
	if e.hardDiaryDone(player) {
		return plugins.DialogueVariant(bonecrusherVariant)
	}
	return nil
}

// dialogueCondition answers the disciple transcript's
// conditions (Disciples dialogueCondition), on the exact
// trimmed prose.
func (e *ectofuntus) dialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !isDisciple(event.Definition) {
		return nil
	}
	player := event.Player
	var answer bool
	switch strings.TrimSpace(event.Text) {
	case fullInventoryCondition:
		answer = !e.hasRoomForTokens(player)
	case roomInventoryCondition:
		answer = e.hasRoomForTokens(player)
	case noBonecrusherCondition:
		answer = !ownsBonecrusher(player)
	case hasBonecrusherCondition:
		answer = ownsBonecrusher(player)
	default:
		return nil
	}
	return &answer
}

// claimTokens hands over the unclaimed tokens (Disciples
// claimTokens).
func (e *ectofuntus) claimTokens(player *game.Player) {
	count := e.tokens(player)
	if count <= 0 || !e.hasRoomForTokens(player) {
		return
	}
	player.Inventory().Adds(EctoTokenID, count)
	e.setTokens(player, 0)
}

// giveBonecrusher hands over the bonecrusher (Disciples
// giveBonecrusher): no room check, as TS adds regardless.
func (e *ectofuntus) giveBonecrusher(player *game.Player) {
	if player == nil || player.Inventory() == nil || ownsBonecrusher(player) {
		return
	}
	player.Inventory().Adds(BonecrusherID, 1)
}

// dialogueLine fills the [number] blanks and arms the
// hand-overs (Disciples dialogueLine): the claim adds the
// tokens as its line is reached, the bonecrusher line
// adds the crusher.
func (e *ectofuntus) dialogueLine(payload any) {
	request, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.DefinitionName != ghostDiscipleName {
		return
	}
	player := request.Player
	switch request.Text {
	case claimLine:
		request.Text = strings.Replace(request.Text, "[number]", formatGrouped(e.tokens(player)), 1)
		request.Before = func() { e.claimTokens(player) }
	case noRoomLine:
		request.Text = strings.Replace(request.Text, "[number]", formatGrouped(e.tokens(player)), 1)
	case bonecrusherLine:
		request.Before = func() { e.giveBonecrusher(player) }
	}
}

// formatGrouped renders a count with en-GB comma grouping
// (TS toLocaleString("en-GB")): 1000 -> "1,000".
func formatGrouped(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
