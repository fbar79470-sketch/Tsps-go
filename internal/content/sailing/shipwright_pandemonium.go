// The shipwrights before The Pandemonium is done
// (shipwright/Pandemonium.Shipwright.js): their services
// wait, and Talk-to is the pre-quest conversation. There
// is no quest system in Go yet, so the gate fails closed —
// every ordinary shipwright refuses service until a
// quest:is-complete answerer exists. Junior Jim isn't a
// dock's shipwright by name, so his services run.
package sailing

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	pandemoniumTalkVariant    = "before-completing-pandemonium"
	pandemoniumServiceVariant = "before-completing-pandemonium-buy-boat-customise-boat-or-recover-boat"
	pandemoniumFallback       = "You need to complete the Pandemonium quest to fully access the Sailing skill."
)

// pandemoniumDone reports whether The Pandemonium is
// complete (the charting slice's quest:is-complete query;
// unanswered reads incomplete).
func (s *shared) pandemoniumDone(p *game.Player) bool {
	return s.questComplete(p, "pandemonium")
}

// waitingOnPandemonium reports whether a shipwright's
// services wait for The Pandemonium: an ordinary
// shipwright (a dock's, named "Shipwright …") before it's
// done (Pandemonium.Shipwright.js:19-21).
func (s *shared) waitingOnPandemonium(p *game.Player, name string) bool {
	return strings.HasPrefix(name, "Shipwright ") &&
		s.dockForShipwright(name) != nil && !s.pandemoniumDone(p)
}

// selectPandemoniumVariant picks the pre-quest Talk-to
// conversation while a shipwright waits
// (Pandemonium.Shipwright.js:24-26).
func (s *shared) selectPandemoniumVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	name := ""
	if ctx.Definition != nil {
		name = ctx.Definition.Name()
	}
	if s.waitingOnPandemonium(ctx.Player, name) {
		return plugins.DialogueVariant(pandemoniumTalkVariant)
	}
	return nil
}

// unlessBeforePandemonium runs a shipwright service,
// unless the shipwright is waiting on The Pandemonium: then
// the service conversation plays (or the fallback line)
// and the service doesn't run (Pandemonium.Shipwright.js:30-41).
func (s *shared) unlessBeforePandemonium(event *plugins.NpcInteractionEvent, service func() bool) bool {
	if !s.waitingOnPandemonium(event.Player, event.DefinitionName) {
		return service()
	}
	request := &game.StartNamedRequest{
		Player:         event.Player,
		NPC:            event.NPC,
		NPCID:          event.NpcID,
		HasNPCID:       true,
		DefinitionName: event.DefinitionName,
		Variant:        pandemoniumServiceVariant,
		VariantPage:    event.DefinitionName,
		HasVariant:     true,
		Exact:          true,
	}
	s.emitEvent("npc-dialogue:start", request)
	if !request.Handled {
		event.Player.SendMessage(pandemoniumFallback)
	}
	return true
}
