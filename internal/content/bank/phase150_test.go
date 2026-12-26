package bank

import "testing"

// Burgh de Rott's "Bank Booth" (Bank) and Sleeping Giants'
// "Big chest" (Use) open the bank.
func TestBankBoothCapitalAndBigChestOpen(t *testing.T) {
	hub := testHub(t)
	opens, _, _ := installStubFlows(t)
	cycle := int64(5)
	hub.SetCycleSource(func() int64 { return cycle })
	p := newTestPlayer("alice")
	booth := fakeObjectDef{name: "Bank Booth", interactions: []string{"", "Bank", "", "", ""}}
	if !hub.EmitObjectInteraction(objectEvent(p, booth, 2)) {
		t.Fatal("Bank Booth Bank: want handled")
	}
	cycle++
	chest := fakeObjectDef{name: "Big chest", interactions: []string{"Use", "", "", "", ""}}
	if !hub.EmitObjectInteraction(objectEvent(p, chest, 1)) {
		t.Fatal("Big chest Use: want handled")
	}
	if *opens != 2 {
		t.Fatalf("opens = %d, want 2", *opens)
	}
}
