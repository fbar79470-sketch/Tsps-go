// Dusuri, by the Mining Guild (Dusuri.ShootingStars.js;
// her transcript is in npc-dialogues.json). The first
// conversation is her introduction; on its "If you ever
// come across one, I'd be happy to trade you for any
// stardust you find." star_trader_met goes to 1, which
// turns her into star_trader_2op with the Trade option.
// After that she uses the standard transcript, whose
// conditions ask whether the player has mined a star,
// carries stardust, and whether the world is a members
// world. Her shop buys its stock back at 80% from its
// shops.json data; no hook is needed here.
package shootingstars

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// gainsTradeSteps are the transcript actions "Dusuri
// gains a 'Trade' right-click option"
// (Dusuri.GAINS_TRADE_STEPS).
var gainsTradeSteps = map[string]bool{
	"TUeyGg": true,
	"OIVWkR": true,
}

const (
	introductionVariant = "introduction-dialogue"
	standardVariant     = "standard-dialogue"
)

// isDusuri reports whether npcID is Dusuri: star_trader
// (the spawned multinpc) or the star_trader_1op / _2op it
// shows as (Dusuri.isDusuri).
func (s *stars) isDusuri(npcID int) bool {
	return s.tablesOK() && s.tables.DusuriIDs[npcID]
}

// dusuriVariant picks Dusuri's transcript variant
// (Dusuri.onDialogueVariant): the introduction until met.
func (s *stars) dusuriVariant(context *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if context == nil || !s.isDusuri(context.NpcID) {
		return nil
	}
	if hasMetTrader(context.Player) {
		return plugins.DialogueVariant(standardVariant)
	}
	return plugins.DialogueVariant(introductionVariant)
}

// dusuriCondition answers Dusuri's transcript conditions
// (Dusuri.answerCondition), in TS's order.
func (s *stars) dusuriCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || !s.isDusuri(event.NpcID) {
		return nil
	}
	player := event.Player
	condition := event.Text
	answer := func(value bool) *bool { return &value }
	if strings.Contains(condition, "has not interacted with a shooting star") {
		return answer(!hasMined(player))
	}
	if strings.Contains(condition, "has interacted with a shooting star") {
		return answer(hasMined(player))
	}
	stardust := player != nil && player.Inventory() != nil &&
		player.Inventory().GetAmount(s.tables.StardustID) > 0
	if strings.Contains(condition, "does not have stardust") {
		return answer(!stardust)
	}
	if strings.Contains(condition, "has stardust") {
		return answer(stardust)
	}
	if strings.Contains(condition, "free-to-play world") {
		return answer(!s.isMembersWorld())
	}
	if strings.Contains(condition, "members world") {
		return answer(s.isMembersWorld())
	}
	return nil
}

// dusuriAction handles "npc-dialogue:action"
// (Dusuri.onDialogueAction): the Trade-gaining steps mark
// Dusuri met.
func (s *stars) dusuriAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || !s.isDusuri(event.NPCID) || !gainsTradeSteps[event.StepID] {
		return
	}
	event.Handled = true
	s.markTraderMet(event.Player)
}
