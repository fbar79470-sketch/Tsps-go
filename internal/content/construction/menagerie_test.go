package construction

import (
	"testing"
)

func TestMenagerieParseDefinitions(t *testing.T) {
	request := map[string]any{"pets": []any{
		map[string]any{"itemId": 100, "petId": 200, "houseNpcId": 300, "familyItemId": 100},
		map[string]any{"itemId": 101, "petId": 201, "houseNpcId": 0, "familyItemId": 100},
		"not a pet",
	}}
	defs := menagerieParseDefinitions(request)
	if len(defs) != 2 {
		t.Fatalf("menagerieParseDefinitions: got %d defs, want 2", len(defs))
	}
	if defs[0].itemID != 100 || defs[0].petID != 200 || defs[0].houseNPCID != 300 {
		t.Errorf("menagerieParseDefinitions[0]: got %+v, want item 100 pet 200 npc 300", defs[0])
	}
	// A zero house NPC id falls back to the pet id.
	if defs[1].houseNPCID != 201 {
		t.Errorf("menagerieParseDefinitions[1] npc: got %d, want 201", defs[1].houseNPCID)
	}
	// An empty request parses to nothing.
	if got := menagerieParseDefinitions(map[string]any{}); len(got) != 0 {
		t.Errorf("menagerieParseDefinitions empty: got %d, want 0", len(got))
	}
}

func TestMenagerieFurnitureKey(t *testing.T) {
	for _, key := range []string{"OAK_HOUSE", "TEAK_HABITAT", "SCRATCHING_POST", "PET_ARENA", "BIRD_FEEDER", "PET_LIST", "HOUSE"} {
		if !menagerieFurnitureKey(key) {
			t.Errorf("menagerieFurnitureKey(%q): got false, want true", key)
		}
	}
	for _, key := range []string{"HANGMAN", "JESTER", "PET", ""} {
		if menagerieFurnitureKey(key) {
			t.Errorf("menagerieFurnitureKey(%q): got true, want false", key)
		}
	}
}

func TestMenagerieStoredRoundTrip(t *testing.T) {
	p := newC2Player("keeper")
	if got := menagerieStored(p); len(got) != 0 {
		t.Errorf("menagerieStored fresh: got %v, want empty", len(got))
	}
	menagerieSetStored(p, map[int]bool{3: true, 7: true})
	stored := menagerieStored(p)
	if !stored[3] || !stored[7] || stored[5] {
		t.Errorf("menagerieStored round-trip: got %v, want {3,7}", stored)
	}
	menagerieSetStored(p, map[int]bool{})
	if got := menagerieStored(p); len(got) != 0 {
		t.Errorf("menagerieStored after clear: got %v, want empty", got)
	}
}

func TestMenagerieWantedSlots(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "MENAGERIE_INDOORS", map[string]string{"CENTREPIECE": "OAK_HOUSE"})
	// Building mode: nothing roams.
	h.BuildingMode = true
	menagerieSetStored(owner, map[int]bool{1: true})
	if got := menagerieWantedSlots(h, owner); len(got) != 0 {
		t.Errorf("wantedSlots building mode: got %v, want none", got)
	}
	h.BuildingMode = false
	if got := menagerieWantedSlots(h, owner); len(got) != 1 {
		t.Errorf("wantedSlots stored one: got %v, want one slot", got)
	}
	// Closed menagerie: nothing roams.
	owner.SetAttribute(menagerieClosedAttr, true)
	if got := menagerieWantedSlots(h, owner); len(got) != 0 {
		t.Errorf("wantedSlots closed: got %v, want none", got)
	}
	owner.SetAttribute(menagerieClosedAttr, false)
	// No owner: nothing roams.
	if got := menagerieWantedSlots(h, nil); len(got) != 0 {
		t.Errorf("wantedSlots nil owner: got %v, want none", got)
	}
}

func TestHeldInMenagerie(t *testing.T) {
	p := newC2Player("keeper")
	menagerieSetStored(p, map[int]bool{2: true})
	// With no pet system answering, no slot resolves, so
	// nothing is held — the call must still not panic.
	payload := map[string]any{"player": p, "itemId": 100}
	heldInMenagerie(payload)
	if payload["held"] != nil {
		t.Errorf("heldInMenagerie unanswered: got held=%v, want unset", payload["held"])
	}
	// Bad payloads are ignored.
	heldInMenagerie(nil)
	heldInMenagerie("not a map")
	heldInMenagerie(map[string]any{"player": p})
}

func TestRefreshPetsEmpty(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "MENAGERIE_INDOORS", map[string]string{"CENTREPIECE": "OAK_HOUSE"})
	// No stored pets: the roaming map stays empty.
	refreshPets(h)
	refreshPets(nil)
}
