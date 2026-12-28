package achievementdiaries

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Twiggy O'Korn's Achievement Diary cape and hood
// (Cape.AchievementDiaries.js), using her imported Talk-to
// transcript: the variant and condition hooks pick the
// completed-all-diaries conversation, and the
// npc-dialogue:action steps commit the sale, the replacement
// hood, and the descriptive receipt. All-diaries-complete is
// read from this package's own progress (TS asks
// diary:all-complete, which this package answers);
// quest-cape:can-use decides the trimmed cape.
const (
	diaryCapePrice = 99000

	twiggyNPCID            = 5527
	coinsItemID            = 995
	diaryCapeTrimmedItemID = 13069
	diaryHoodItemID        = 13070
	diaryCapeItemID        = 19476

	diaryCapeCompleteVariant = "standard-dialogue-if-the-player-has-completed-all-achievement-diaries"
	diaryCapeOwnedVariant    = "standard-dialogue-if-the-player-has-an-achievement-diary-cape-in-their-bank-or-inventory"
)

// diaryCapeOwned reports whether the player holds either
// cape variant in inventory or bank (the search tab is a
// view, not storage, and does not count).
func diaryCapeOwned(player *game.Player) bool {
	if player == nil {
		return false
	}
	for _, id := range []int{diaryCapeItemID, diaryCapeTrimmedItemID} {
		if inventory := player.Inventory(); inventory != nil && inventory.Contains(id) {
			return true
		}
		for tab := 0; tab < player.BankCount(); tab++ {
			if tab == game.BankSearchTabIndex {
				continue
			}
			if bank := player.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
				return true
			}
		}
	}
	return false
}

func (s *state) diaryCapeVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.NpcID != twiggyNPCID || event.Player == nil ||
		!s.allComplete(event.Player) {
		return nil
	}
	if diaryCapeOwned(event.Player) {
		return plugins.DialogueVariant(diaryCapeOwnedVariant)
	}
	return plugins.DialogueVariant(diaryCapeCompleteVariant)
}

func (s *state) diaryCapeCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != twiggyNPCID || event.Player == nil {
		return nil
	}
	inventory := event.Player.Inventory()
	if inventory == nil {
		return nil
	}
	enoughCoins := inventory.GetAmount(coinsItemID) >= diaryCapePrice
	enoughSpace := inventory.GetFreeSlots() >= 2
	var answer bool
	switch event.StepID {
	case "rY_q1o", "djujm5":
		answer = !enoughCoins
	case "Q8V1Xr", "nPYAs0":
		answer = enoughCoins && !enoughSpace
	case "AvsC0t", "VPVZQm":
		answer = enoughCoins && enoughSpace
	case "r1Btt5":
		answer = inventory.GetFreeSlots() < 1
	case "C1nfpR":
		answer = inventory.GetFreeSlots() >= 1
	default:
		return nil
	}
	return &answer
}

// diaryCapeAction answers the transcript's message steps:
// the cape+hood sale (TkdagW first purchase, VYbFWp
// replacement), the replacement hood (wOENj7), and the
// descriptive receipt (IrG5Gq, already committed by the sale
// step). Each rechecks after confirmation and before the
// transcript's success message.
func (s *state) diaryCapeAction(payload any) {
	player := payloadPlayer(payload)
	npcID, _ := payloadInt(payload, "NpcId")
	kind, _ := payloadString(payload, "Kind")
	stepID, _ := payloadString(payload, "StepID")
	if player == nil || npcID != twiggyNPCID {
		return
	}
	if stepID == "IrG5Gq" {
		if action, _ := payloadString(payload, "Action"); action == "receive" {
			setPayloadField(payload, "Handled", true)
		}
		return
	}
	if kind != "message" {
		return
	}
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	switch stepID {
	case "TkdagW", "VYbFWp":
		if !s.allComplete(player) ||
			(stepID == "VYbFWp" && !diaryCapeOwned(player)) ||
			inventory.GetAmount(coinsItemID) < diaryCapePrice ||
			inventory.GetFreeSlots() < 2 {
			setPayloadField(payload, "End", true)
			player.SendMessage("You can no longer buy the cape and hood. Please speak to Twiggy again.")
			return
		}
		request := map[string]any{"player": player, "canUse": false}
		s.emit("quest-cape:can-use", request)
		cape := diaryCapeItemID
		if canUse, _ := request["canUse"].(bool); canUse {
			cape = diaryCapeTrimmedItemID
		}
		inventory.DeleteNumber(coinsItemID, diaryCapePrice)
		inventory.Adds(cape, 1)
		inventory.Adds(diaryHoodItemID, 1)
		inventory.RefreshItems()
	case "wOENj7":
		if !s.allComplete(player) || !diaryCapeOwned(player) ||
			inventory.GetFreeSlots() < 1 {
			setPayloadField(payload, "End", true)
			player.SendMessage("You can no longer receive a hood. Please speak to Twiggy again.")
			return
		}
		inventory.Adds(diaryHoodItemID, 1)
		inventory.RefreshItems()
	}
}

// registerCape wires the Cape listeners.
func (s *state) registerCape(api *plugins.Api) {
	api.OnNpcDialogueVariant(s.diaryCapeVariant)
	api.OnNpcDialogueCondition(s.diaryCapeCondition)
	api.OnCustomEvent("npc-dialogue:action", s.diaryCapeAction)
}
