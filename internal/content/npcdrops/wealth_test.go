package npcdrops

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestWealthCoinCollectAndRDTPool(t *testing.T) {
	ground := installGround(t)
	killer, _ := testPlayer(&fakeDefs{stackable: map[int]bool{995: true}})
	killer.Equipment().Set(game.RingSlot, game.NewItem(11980, 1))
	n := testDrops(nil)
	n.placeDrops(killer, []Drop{{ItemID: 995, Amount: 500}, {ItemID: 526, Amount: 1}},
		game.Location{X: 3185, Y: 3244})
	if killer.Inventory().GetAmount(995) != 500 {
		t.Fatalf("coins in pack = %d, want 500", killer.Inventory().GetAmount(995))
	}
	if len(*ground) != 1 || (*ground)[0].item.ID() != 526 {
		t.Fatalf("ground = %v, want bones only", *ground)
	}
	// Toggle off: coins go to ground.
	killer.SetAttribute("ring-of-wealth-auto-collect", false)
	n.placeDrops(killer, []Drop{{ItemID: 995, Amount: 10}}, game.Location{X: 3185, Y: 3244})
	if len(*ground) != 2 || (*ground)[1].item.ID() != 995 {
		t.Fatalf("ground after toggle off = %v", *ground)
	}

	// RDT pool: nothing rows removed while ring worn, so every
	// roll lands the item; without ring, scripted roll in the
	// nothing band misses.
	shared := map[string]*SharedTable{"rareDrop": {Entries: []SharedEntry{
		{Nothing: true, Weight: 100, OutOf: 128},
		{ItemID: 1247, Weight: 28, OutOf: 128, Quantity: [2]int{1, 1}},
	}}}
	r := NewRoller(shared)
	r.RNG = &scriptedRNG{ints: []int{0}}
	if drops := r.RollSharedTable("rareDrop", KillContext{Player: killer}); len(drops) != 1 || drops[0].ItemID != 1247 {
		t.Fatalf("worn RDT drops = %v, want spear", drops)
	}
	bare, _ := testPlayer(nil)
	r.RNG = &scriptedRNG{ints: []int{0}}
	if drops := r.RollSharedTable("rareDrop", KillContext{Player: bare}); len(drops) != 0 {
		t.Fatalf("bare RDT drops = %v, want none", drops)
	}
}

func TestWealthWildernessClueDouble(t *testing.T) {
	killer, _ := testPlayer(nil)
	killer.Equipment().Set(game.RingSlot, game.NewItem(20786, 1)) // imbued (5)
	table := &Table{Tertiary: []Entry{
		{Name: "Clue scroll (hard)", ItemID: 12073, Weight: 1, OutOf: 100},
		{Name: "Clue scroll (beginner)", ItemID: 23182, Weight: 1, OutOf: 100},
	}}
	r := NewRoller(nil)
	// Float 0.015: hits 1/100 only when doubled (0.015*100=1.5 < 2);
	// beginner not doubled, same float misses.
	r.RNG = &scriptedRNG{floats: []float64{0.015, 0.015}}
	drops := r.RollTable(table, KillContext{Player: killer, InWilderness: true})
	if len(drops) != 1 || drops[0].ItemID != 12073 {
		t.Fatalf("drops = %v, want hard clue only", drops)
	}
}
