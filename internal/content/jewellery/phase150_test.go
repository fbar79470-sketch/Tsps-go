package jewellery

import "testing"

// Ring of dueling menu labels and the totem's wrong-item /
// nothing-to-recharge lines.
func TestPhase150DuelingMenuAndTotem(t *testing.T) {
	h := setup(t)
	p, s := player()
	p.Inventory().Adds(2552, 1) // ring of dueling(8)
	h.action(p, 2552, "Rub")
	_, options, ok := h.registry.GetPending(p)
	if !ok || len(options) < 5 || options[0] != "Emir's Arena." || options[4] != "Nowhere." {
		t.Fatalf("dueling menu ok=%v options=%v", ok, options)
	}
	h.pick(p, 5) // Nowhere.
	// Totem: wrong item, then nothing fitting.
	p.Inventory().Adds(995, 1)
	if !h.useOnObject(p, 995, totemPole5) {
		t.Fatal("totem wrong-item not claimed")
	}
	if !s.has("nothing interesting happens") {
		t.Fatalf("messages = %v", s.messages)
	}
	h.quests["legends_quest"] = true
	p.Inventory().Adds(11105, 1) // full skills necklace: nothing to recharge
	h.useOnObject(p, 11105, totemPole5)
	if !s.has("You don't have any jewellery that the totem can recharge.") {
		t.Fatalf("messages = %v", s.messages)
	}
}
