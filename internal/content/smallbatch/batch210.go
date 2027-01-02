package smallbatch

import "osrs-go-server/internal/game"

// Phase 210 gap fixes: interface:closed is emitted as a
// value game.InterfaceClosedEvent (SetInterfaceId and the
// session close path), but the Patchy, Book of scrolls and
// transform-ring listeners asserted map[string]any and never
// fired. interfaceClosed210 reads both shapes.
func interfaceClosed210(payload any) (*game.Player, int, bool) {
	switch event := payload.(type) {
	case game.InterfaceClosedEvent:
		return event.Player, event.InterfaceID, true
	case *game.InterfaceClosedEvent:
		if event != nil {
			return event.Player, event.InterfaceID, true
		}
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p, attrNumber(event["interfaceId"]), true
	}
	return nil, 0, false
}
