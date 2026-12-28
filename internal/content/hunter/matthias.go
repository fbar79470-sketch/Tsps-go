package hunter

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Matthias.Hunter.js — Matthias's one-time falconry investment
// (Wiki: Falconry): players "may invest in Matthias' operation
// for a one-time fee of 500,000 coins", after which his falcons
// are lent without the 500-coin fee. His transcript
// (npc-dialogues.json, "Matthias") asks the four conditions
// below and takes the coins on its give step (_q4osw);
// Catching.Hunter.js hire() skips the fee once invested.

// matthiasInvestment is Matthias.Hunter.js INVESTMENT.
const matthiasInvestment = 500000

// registerMatthias wires the Matthias hooks
// (Hunter.plugin.js: the Matthias dialogue condition and the
// npc-dialogue:action listener).
func (s *shared) registerMatthias(api *plugins.Api) {
	api.OnNpcDialogueCondition(s.matthiasCondition)
	api.OnCustomEvent("npc-dialogue:action", s.matthiasAction)
}

// matthiasInvested is Matthias.Hunter.js invested.
func (s *shared) matthiasInvested(p *game.Player) bool {
	if p == nil {
		return false
	}
	invested, _ := p.GetAttribute(matthiasAttribute).(bool)
	return invested
}

// matthiasCoins is Matthias.Hunter.js coins.
func (s *shared) matthiasCoins(p *game.Player) int {
	if p == nil {
		return 0
	}
	return p.Inventory().GetAmount(s.resolveItemID("COINS"))
}

// matthiasCondition is Matthias.Hunter.js condition.
func (s *shared) matthiasCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Definition == nil || event.Definition.Name() != "Matthias" {
		return nil
	}
	var out bool
	switch event.Text {
	case "If the player hasn't invested in the Falconry area:":
		out = !s.matthiasInvested(event.Player)
	case "If the player has invested in the Falconry area already:":
		out = s.matthiasInvested(event.Player)
	case "If the player does not have 500,000 coins in their inventory:":
		out = s.matthiasCoins(event.Player) < matthiasInvestment
	case "If the player has 500,000 coins in their inventory:":
		out = s.matthiasCoins(event.Player) >= matthiasInvestment
	default:
		return nil
	}
	return &out
}

// matthiasAction is Matthias.Hunter.js action: "Unlock
// permanent access for 500,000 coins?" Yes — the transcript's
// give step.
func (s *shared) matthiasAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil {
		return
	}
	if event.Action != "give" {
		return
	}
	target := event.Target
	if target == "" {
		target = event.Text
	}
	if target != "500,000 coins" {
		return
	}
	if event.DefinitionName != "Matthias" {
		return
	}
	event.Handled = true
	p := event.Player
	if p == nil {
		return
	}
	if s.matthiasInvested(p) || s.matthiasCoins(p) < matthiasInvestment {
		return
	}
	p.Inventory().DeleteNumber(s.resolveItemID("COINS"), matthiasInvestment)
	p.SetAttribute(matthiasAttribute, true)
}
