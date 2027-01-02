package sailing

import (
	"osrs-go-server/internal/game"
)

// Phase 206 gap fixes: Pandemonium's sailing seams had no
// listeners, so Jim's cargo port task and raft grant were
// dialogue-only. Sailing answers them from the port-task
// slots and GiveBoat that already landed.

// registerPhase206 wires the Phase 206 seams.
func (s *shared) registerPhase206() {
	s.api.OnCustomEvent("port-tasks:assign", s.portAssign206)
	s.api.OnCustomEvent("port-tasks:release", s.portRelease206)
	s.api.OnCustomEvent("sailing:grant-boat", s.grantBoat206)
}

// payloadMap206 reads a map custom-event payload.
func payloadMap206(payload any) (map[string]any, *game.Player) {
	m, _ := payload.(map[string]any)
	if m == nil {
		return nil, nil
	}
	p, _ := m["player"].(*game.Player)
	return m, p
}

// payloadInt206 reads an int-ish map value.
func payloadInt206(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// portAssign206 answers "port-tasks:assign" {player, id,
// accepted}: the task seats in the first free slot (the
// quest assign bypasses the board's level-unlocked slot
// limit, as Jim hands the task over directly). Already
// held reads accepted; unknown id or no free slot reads
// refused.
func (s *shared) portAssign206(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	id := payloadInt206(m["id"])
	if id <= 0 || s.portTaskByID(id) == nil {
		m["accepted"] = false
		return
	}
	slots := s.portSlots(p)
	free := -1
	for i, slot := range slots {
		if slot != nil && slot.ID == id {
			m["accepted"] = true
			return
		}
		if slot == nil && free < 0 {
			free = i
		}
	}
	if free < 0 {
		m["accepted"] = false
		return
	}
	slots[free] = &portTaskSlot{ID: id}
	s.portSetSlots(p, slots)
	m["accepted"] = true
}

// portRelease206 answers "port-tasks:release" {player,
// id}: the slot holding the task clears (quest reset).
func (s *shared) portRelease206(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	id := payloadInt206(m["id"])
	slots := s.portSlots(p)
	changed := false
	for i, slot := range slots {
		if slot != nil && slot.ID == id {
			slots[i] = nil
			changed = true
		}
	}
	if changed {
		s.portSetSlots(p, slots)
	}
}

// grantBoat206 answers "sailing:grant-boat" {player,
// type, dock, bare}: a boat of the type moored at the
// dock in the next free slot, accepted/slot written
// back. A player who already owns that type keeps it
// (accepted, existing slot) so a repeated grant is a
// no-op.
func (s *shared) grantBoat206(payload any) {
	m, p := payloadMap206(payload)
	if m == nil || p == nil {
		return
	}
	boatType, _ := m["type"].(string)
	dock, _ := m["dock"].(string)
	if boatType == "" || dock == "" {
		m["accepted"] = false
		return
	}
	if state := p.GetSailing(); state != nil {
		for i := range state.Boats {
			if state.Boats[i].Type == boatType {
				m["accepted"] = true
				m["slot"] = state.Boats[i].Slot
				return
			}
		}
	}
	core := s.sailingCore()
	if core == nil {
		m["accepted"] = false
		return
	}
	boat, ok := core.GiveBoat(p, boatType, dock, s.randomBoatName())
	if !ok {
		m["accepted"] = false
		return
	}
	s.sendBoatVarbits(p)
	m["accepted"] = true
	m["slot"] = boat.Slot
}
