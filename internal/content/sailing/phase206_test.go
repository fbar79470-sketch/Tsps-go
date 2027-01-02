package sailing

import "testing"

// Phase 206: Pandemonium's port-tasks:assign/-release and
// sailing:grant-boat seams.
func TestPandemoniumSeams206(t *testing.T) {
	s, _, hub := newSailingTestWorld(t)
	p, _ := portTestPlayer(t, s, "pandemonium206", 1)

	// Jim's cargo task (599) seats in the first slot.
	req := map[string]any{"player": p, "id": 599, "accepted": true}
	hub.EmitCustomEvent("port-tasks:assign", req)
	if req["accepted"] != true {
		t.Fatalf("assign 599: %v", req)
	}
	slots := s.portSlots(p)
	if slots[0] == nil || slots[0].ID != 599 {
		t.Fatalf("slots after assign: %+v", slots)
	}
	// Re-assign is idempotent; unknown id refuses.
	hub.EmitCustomEvent("port-tasks:assign", req)
	if req["accepted"] != true {
		t.Fatalf("re-assign 599: %v", req)
	}
	bad := map[string]any{"player": p, "id": 999999, "accepted": true}
	hub.EmitCustomEvent("port-tasks:assign", bad)
	if bad["accepted"] != false {
		t.Fatalf("assign unknown: %v", bad)
	}
	// Release clears it.
	hub.EmitCustomEvent("port-tasks:release",
		map[string]any{"player": p, "id": 599})
	if slots := s.portSlots(p); slots[0] != nil {
		t.Fatalf("slots after release: %+v", slots)
	}

	// The raft grant moors a raft at the Pandemonium.
	grant := map[string]any{"player": p, "type": "raft",
		"dock": "the_pandemonium", "bare": true}
	hub.EmitCustomEvent("sailing:grant-boat", grant)
	if grant["accepted"] != true {
		t.Fatalf("grant raft: %v", grant)
	}
	state := p.GetSailing()
	if state == nil || len(state.Boats) != 1 ||
		state.Boats[0].Type != "raft" {
		t.Fatalf("boats after grant: %+v", state)
	}
	// A second grant is a no-op keeping the same slot.
	again := map[string]any{"player": p, "type": "raft",
		"dock": "the_pandemonium", "bare": true}
	hub.EmitCustomEvent("sailing:grant-boat", again)
	if again["accepted"] != true || again["slot"] != grant["slot"] ||
		len(p.GetSailing().Boats) != 1 {
		t.Fatalf("re-grant raft: %v boats=%d", again,
			len(p.GetSailing().Boats))
	}
}
