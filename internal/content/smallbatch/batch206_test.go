package smallbatch

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 206 gap fixes: party-room:fill-chest and
// item-retrieval:items.

type partyChestItem206 struct {
	ID     int
	Amount int
}

type partyChestResult206 struct {
	OK     bool
	Reason string
}

type partyChestRequest206 struct {
	ObjectID int
	Items    []partyChestItem206
	Handled  bool
	Result   *partyChestResult206
}

func TestPartyRoomFillChest206(t *testing.T) {
	partyChest195.Lock()
	partyChest195.offers = nil
	partyChest195.Unlock()
	hub := plugins.NewHub([]plugins.Plugin{PartyRoomPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()

	// A non-chest object falls through unhandled.
	other := &partyChestRequest206{ObjectID: 12345,
		Items: []partyChestItem206{{1038, 1}}}
	hub.EmitCustomEvent("party-room:fill-chest", other)
	if other.Handled {
		t.Fatal("non-chest object handled")
	}

	req := &partyChestRequest206{ObjectID: partyChestClosed195,
		Items: []partyChestItem206{{1038, 1}, {1040, 1}}}
	hub.EmitCustomEvent("party-room:fill-chest", req)
	if !req.Handled || req.Result == nil || !req.Result.OK {
		t.Fatalf("fill-chest: handled=%v result=%+v", req.Handled, req.Result)
	}
	partyChest195.Lock()
	offers := len(partyChest195.offers)
	partyChest195.offers = nil
	partyChest195.Unlock()
	if offers != 2 {
		t.Fatalf("chest offers = %d, want 2", offers)
	}

	// Over capacity refuses with the full reason.
	big := &partyChestRequest206{ObjectID: partyChestOpen195}
	for i := 0; i <= partyCapacity195; i++ {
		big.Items = append(big.Items, partyChestItem206{1038, 1})
	}
	hub.EmitCustomEvent("party-room:fill-chest", big)
	if !big.Handled || big.Result == nil || big.Result.OK ||
		big.Result.Reason != "full" {
		t.Fatalf("over-capacity: handled=%v result=%+v", big.Handled, big.Result)
	}
}

func TestItemRetrievalItems206(t *testing.T) {
	hub := plugins.NewHub([]plugins.Plugin{GravestonesPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	p, _ := testPlayer()
	setGraveItems196(p, "gravestones:grave",
		[]graveItem196{{id: 4151, amount: 1}})
	setGraveItems196(p, "gravestones:office",
		[]graveItem196{{id: 995, amount: 500}})

	req := map[string]any{"player": p, "items": []any{}}
	hub.EmitCustomEvent("item-retrieval:items", req)
	items, _ := req["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("retrieval items = %v, want 2 rows", req["items"])
	}
	found := map[int]int{}
	for _, raw := range items {
		row, _ := raw.(map[string]any)
		found[attrNumber(row["itemId"])] = attrNumber(row["amount"])
	}
	if found[4151] != 1 || found[995] != 500 {
		t.Fatalf("retrieval rows = %v", found)
	}

	// Empty storage answers empty, not untouched.
	empty, _ := testPlayer()
	req = map[string]any{"player": empty, "items": []any{}}
	hub.EmitCustomEvent("item-retrieval:items", req)
	if items, _ := req["items"].([]any); len(items) != 0 {
		t.Fatalf("empty retrieval = %v", req["items"])
	}
}
