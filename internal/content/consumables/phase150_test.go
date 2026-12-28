package consumables

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 150 food fixes: spam eat lines (game for marked
// foods), candy not counted, cocktail glass left in a free
// slot, mystery-meat full-health line.
func TestPhase150Food(t *testing.T) {
	h := newHarness(t)
	p, sess := h.player("alice")
	maxed(p)

	// Halloween candy: eaten, not counted.
	slot := give(t, p, h.foodID("Red candy"))
	h.eat(p, slot)
	if !sess.hasSpam("You eat the candy. Yum!") {
		t.Fatalf("candy spam = %v", sess.typed)
	}
	if len(sess.varpSends) != 0 {
		t.Fatalf("candy counted: %v", sess.varpSends)
	}

	for i := 0; i < 5; i++ {
		h.tick(p)
	} // past the candy eat delay
	// Araxyte venom sac keeps game messages.
	slot = give(t, p, h.foodID("Araxyte venom sac"))
	h.eat(p, slot)
	if len(sess.messages) == 0 {
		t.Fatal("venom sac sent no game message")
	}

	// Fruit blast leaves its glass in the first free slot,
	// not the drunk slot, when one exists before it.
	p2, _ := h.player("bob")
	maxed(p2)
	setCurrent(p2, game.SkillHitpoints, 50)
	p2.Inventory().SetItem(5, game.NewItem(h.foodID("Fruit blast"), 1))
	h.eat(p2, 5)
	if got := itemAt(p2, 0); got != h.foodID("Cocktail glass") {
		t.Fatalf("glass slot 0 = %d, want cocktail glass %d", got, h.foodID("Cocktail glass"))
	}
	if got := itemAt(p2, 5); got != -1 {
		t.Fatalf("drunk slot = %d, want empty", got)
	}

	// Mystery meat at full health uses its taste line.
	p3, sess3 := h.player("carol")
	maxed(p3)
	slot = give(t, p3, h.foodID("Cooked mystery meat"))
	h.eat(p3, slot)
	if !sess3.hasSpam("It tastes concerningly nice.") {
		t.Fatalf("mystery meat spam = %v", sess3.typed)
	}
}
