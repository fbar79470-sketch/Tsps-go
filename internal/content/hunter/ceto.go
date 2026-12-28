package hunter

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Ceto.Hunter.js — Ceto: pay (numulite), tunnel enter/pay,
// dialogue. Citations are line numbers in Ceto.Hunter.js.
//
// Her dialogue is her Wiki transcript (npc-dialogues.json,
// "Ceto"); Talk-to is the transcript's standard dialogue and
// Pay / tunnel Enter / Pay play its other sections. The Go
// dialogue system plays transcripts through
// "npc-dialogue:start"; the condition/action/line handlers
// below answer the transcript's steps, exactly as TS does.
// Until the Ceto transcript lands in Go's dialogue data, the
// start requests go unhandled and the options do nothing —
// the handlers are live, the leg is data-bound (the banker
// precedent, bank.go talkToBanker).

// cetoTunnelLoc is DRIFT_NET_TUNNEL (:11): the tunnel beside
// Ceto. TS hardcodes the numeric id 30958 (it is not an
// ObjectIdentifiers entry — TUNNEL_47, 30532, is the
// herbiboar trail-end tunnel, a different object), so the
// port carries the same constant with the same citation.
// The cache check for it is in the resolution test.
const cetoTunnelLoc = 30958

// cetoEntersLine is ENTERS_LINE (:12).
const cetoEntersLine = "The player enters the drift net fishing instance."

// cetoPermanentLine is PERMANENT_LINE (:13).
const cetoPermanentLine = "Thanks - no more entry fees for you!"

// cetoPayText is PAY_TEXT (:14).
const cetoPayText = "200 numulites to Ceto"

// ensureCetoState allocates the Ceto slice state (Ceto keeps
// no TS module state — the struct holds only the resolved-id
// cache used by the handlers).
func (s *shared) ensureCetoState() {
	if s.cetoState == nil {
		s.cetoState = &cetoState{}
	}
}

// cetoIsCeto is Ceto.Hunter.js isCeto (:16-18).
func (s *shared) cetoIsCeto(npcID int) bool {
	return npcID != 0 && npcID == s.resolveNPCIDD("CETO")
}

// cetoNumulites is Ceto.Hunter.js numulites (:20-22).
func (s *shared) cetoNumulites(p *game.Player, amount int) bool {
	if p == nil {
		return false
	}
	return p.Inventory().GetAmount(s.resolveItemIDD("NUMULITE")) >= amount
}

// cetoConditions is Ceto.Hunter.js conditions (:26-43): the
// transcript's conditions, by their Wiki prose (lower-cased
// keys — the condition handler lower-cases the step text).
func (s *shared) cetoConditions(p *game.Player) map[string]bool {
	levels := s.driftNetLevels(p)
	until := attrInt64(s.driftNetAttr(p)["until"])
	permanent := until == -1
	day := !permanent && until > s.nowFunc().UnixMilli()
	paid := permanent || day
	return map[string]bool{
		"if does not have the level requirements to drift net fish:":                                       !levels,
		"if the player does not have the level requirements to drift net fish:":                            !levels,
		"if the player has the level requirements to drift net fish, but has not paid for any access:":     levels && !paid,
		"if the player has the level requirements to drift net fish, but has not paid for a day's access:": levels && !paid,
		"if the player has the level requirements to drift net fish, but doesn't have enough numulites:":   levels && !paid && !s.cetoNumulites(p, 200),
		"if the player has the level requirements to drift net fish, and has enough numulites:":            levels && !paid && s.cetoNumulites(p, 200),
		"if the player has 200 numulites:":                                                                 s.cetoNumulites(p, 200),
		"if the player has at least 200 numulites in their inventory:":                                     s.cetoNumulites(p, 200),
		"if the player does not have at least 200 numulites in their inventory:":                           !s.cetoNumulites(p, 200),
		"if the player has 20,000 numulites in their inventory:":                                           s.cetoNumulites(p, 20000),
		"if the player does not have at least 20,000 numulites in their inventory:":                        !s.cetoNumulites(p, 20000),
		"if the player has paid to access the instance for the day:":                                       day,
		"if the player has paid to access for the day:":                                                    day,
		"if the player has paid for permanent access:":                                                     permanent,
		"if the player has already paid for any kind of access:":                                           paid,
	}
}

// cetoCondition is Ceto.Hunter.js condition (:45-48).
func (s *shared) cetoCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || !s.cetoIsCeto(event.NpcID) {
		return nil
	}
	value, ok := s.cetoConditions(event.Player)[strings.TrimSpace(strings.ToLower(event.Text))]
	if !ok {
		return nil
	}
	return &value
}

// cetoAction is Ceto.Hunter.js action (:52-62): "gives 200
// numulites to Ceto" pays for the day; "enters the instance"
// goes in.
func (s *shared) cetoAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil {
		return
	}
	if !s.cetoIsCeto(event.NPCID) || event.Kind == "message" {
		return
	}
	if event.Action == "give" && event.Text == cetoPayText {
		event.Handled = true
		if !s.driftNetBuyDay(event.Player) {
			event.End = true
		}
	} else if event.Text == cetoEntersLine {
		event.Handled = true
		event.End = true
		hunterInterfaceRemoval(event.Player)
		s.driftNetEnter(event.Player)
	}
}

// cetoLine is Ceto.Hunter.js line (:66-69): her thanks for
// permanent access is where the 20,000 numulites change
// hands.
func (s *shared) cetoLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil {
		return
	}
	if !s.cetoIsCeto(event.NPCID) || event.Text != cetoPermanentLine {
		return
	}
	if !s.driftNetBuyPermanent(event.Player) {
		event.Skip = true
	}
}

// cetoPlay is Ceto.Hunter.js play (:71-75).
func (s *shared) cetoPlay(p *game.Player, npc *game.NPC, variant string) bool {
	req := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: s.resolveNPCIDD("CETO"), HasNPCID: true,
		DefinitionName: "Ceto", Variant: variant, HasVariant: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

// cetoPay is Ceto.Hunter.js pay (:77-80).
func (s *shared) cetoPay(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.cetoPlay(event.Player, event.NPC, "right-click-pay-option")
	return true
}

// cetoTunnel is Ceto.Hunter.js tunnel (:82-87).
func (s *shared) cetoTunnel(event *plugins.ObjectInteractionEvent, variant string) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ObjectID != cetoTunnelLoc {
		return false
	}
	obj := asGameObject(event.Object)
	if obj != nil && s.nearbyObject(event.Player, obj) {
		s.cetoPlay(event.Player, nil, variant)
	}
	return true
}

// cetoTunnelEnter is Ceto.Hunter.js tunnelEnter (:89-91).
func (s *shared) cetoTunnelEnter(event *plugins.ObjectInteractionEvent) bool {
	return s.cetoTunnel(event, "entering-the-tunnel")
}

// cetoTunnelPay is Ceto.Hunter.js tunnelPay (:93-95).
func (s *shared) cetoTunnelPay(event *plugins.ObjectInteractionEvent) bool {
	return s.cetoTunnel(event, "entering-the-tunnel-right-click-pay-option")
}

// registerCeto wires the Ceto hooks (Hunter.plugin.js:102-107):
// Pay on Ceto, Enter/Pay on the Tunnel, the dialogue
// condition, and the npc-dialogue:action / :line handlers.
//
// NOTE: "Tunnel" is ALSO a tracking-object name owned by
// Worker C (Inspect/Search/Attack). addObjectByName keeps
// separate hook entries per registration, so this Enter/Pay
// map is registered independently — never merged with the
// tracking map.
func (s *shared) registerCeto(api *plugins.Api) {
	s.ensureCetoState()
	api.OnNpcInteraction("Ceto", map[string]plugins.NpcInteractionHandler{
		"Pay": s.cetoPay,
	})
	api.OnObjectInteractionNamed("Tunnel", map[string]plugins.ObjectInteractionHandler{
		"Enter": s.cetoTunnelEnter,
		"Pay":   s.cetoTunnelPay,
	})
	api.OnNpcDialogueCondition(s.cetoCondition)
	api.OnCustomEvent("npc-dialogue:action", s.cetoAction)
	api.OnCustomEvent("npc-dialogue:line", s.cetoLine)
}
