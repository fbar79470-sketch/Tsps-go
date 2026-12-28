package construction

import (
	"osrs-go-server/internal/plugins"
)

// Slice C1 — SuperiorGarden.Construction.js (35 lines):
// the superior garden's spirit tree and fairy ring.
// The handlers exist but travel FAILS CLOSED: there is no
// spirit-tree network in Go (gap 40) and no fairy-ring
// network either, so the emits go unanswered. No network is
// built here.

// superiorGardenAt returns the superior-garden furniture an
// event clicked, when the player is in a house.
func (s *shared) superiorGardenAt(ev *plugins.ObjectInteractionEvent) (string, bool) {
	if ev == nil || ev.Player == nil || houseFor(ev.Player) == nil {
		return "", false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil {
		return "", false
	}
	switch b.Key {
	case "SPIRIT_TREE", "FAIRY_RING", "SPIRITUAL_FAIRY_TREE":
		return b.Key, true
	}
	return "", false
}

// spiritTreeTravelRequest forwards a spirit-tree travel request
// (SuperiorGarden.Construction.js:12-16). Emit-only map
// payload: with no spirit-tree network the request goes
// unanswered and the player stays put. (The house-side answerer
// for travel TO the house is house.go's spiritTreeTravel.)
func (s *shared) spiritTreeTravelRequest(ev *plugins.ObjectInteractionEvent) bool {
	key, ok := s.superiorGardenAt(ev)
	if !ok || (key != "SPIRIT_TREE" && key != "SPIRITUAL_FAIRY_TREE") {
		return false
	}
	p := ev.Player
	s.emitEvent("spirit-trees:open", map[string]any{"player": p, "location": p.Location()})
	return true
}

// spiritTreeLastDestination forwards a last-destination
// request (SuperiorGarden.Construction.js:18-22).
func (s *shared) spiritTreeLastDestination(ev *plugins.ObjectInteractionEvent) bool {
	key, ok := s.superiorGardenAt(ev)
	if !ok || (key != "SPIRIT_TREE" && key != "SPIRITUAL_FAIRY_TREE") {
		return false
	}
	p := ev.Player
	s.emitEvent("spirit-trees:last-destination", map[string]any{"player": p, "location": p.Location()})
	return true
}

// fairyRingZanaris forwards a fairy-ring Zanaris request
// (SuperiorGarden.Construction.js:24-28).
func (s *shared) fairyRingZanaris(ev *plugins.ObjectInteractionEvent) bool {
	key, ok := s.superiorGardenAt(ev)
	if !ok || (key != "FAIRY_RING" && key != "SPIRITUAL_FAIRY_TREE") {
		return false
	}
	p := ev.Player
	s.emitEvent("fairy-rings:zanaris", map[string]any{"player": p, "location": p.Location()})
	return true
}

// fairyRingConfigure forwards a fairy-ring configure request
// (SuperiorGarden.Construction.js:30-32).
func (s *shared) fairyRingConfigure(ev *plugins.ObjectInteractionEvent) bool {
	key, ok := s.superiorGardenAt(ev)
	if !ok || (key != "FAIRY_RING" && key != "SPIRITUAL_FAIRY_TREE") {
		return false
	}
	p := ev.Player
	s.emitEvent("fairy-rings:configure", map[string]any{"player": p, "location": p.Location()})
	return true
}

// fairyRingLastDestination forwards a fairy-ring
// last-destination request
// (SuperiorGarden.Construction.js:33-35).
func (s *shared) fairyRingLastDestination(ev *plugins.ObjectInteractionEvent) bool {
	key, ok := s.superiorGardenAt(ev)
	if !ok || (key != "FAIRY_RING" && key != "SPIRITUAL_FAIRY_TREE") {
		return false
	}
	p := ev.Player
	s.emitEvent("fairy-rings:last-destination", map[string]any{"player": p, "location": p.Location()})
	return true
}

// registerSuperiorGarden wires the superior garden
// (SuperiorGarden.Construction.js attachSuperiorGarden).
func (s *shared) registerSuperiorGarden(api *plugins.Api) {
	api.OnObjectInteractionNamed("Spirit tree", map[string]plugins.ObjectInteractionHandler{
		"Travel":           func(ev *plugins.ObjectInteractionEvent) bool { return s.spiritTreeTravelRequest(ev) },
		"Last-destination": func(ev *plugins.ObjectInteractionEvent) bool { return s.spiritTreeLastDestination(ev) },
	})
	api.OnObjectInteractionNamed("Fairy ring", map[string]plugins.ObjectInteractionHandler{
		"Zanaris":          func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingZanaris(ev) },
		"Configure":        func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingConfigure(ev) },
		"Last-destination": func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingLastDestination(ev) },
	})
	api.OnObjectInteractionNamed("Spiritual fairy tree", map[string]plugins.ObjectInteractionHandler{
		"Tree":                  func(ev *plugins.ObjectInteractionEvent) bool { return s.spiritTreeTravelRequest(ev) },
		"Ring-Zanaris":          func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingZanaris(ev) },
		"Ring-configure":        func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingConfigure(ev) },
		"Ring-last-destination": func(ev *plugins.ObjectInteractionEvent) bool { return s.fairyRingLastDestination(ev) },
	})
}
