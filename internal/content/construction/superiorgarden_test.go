package construction

import (
	"osrs-go-server/internal/game"
	"testing"
)

// ---- superior garden ----

func TestSuperiorGardenFailsClosed(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("SuperiorGarden")
	c1House(t, s, p, "SUPERIOR_GARDEN", map[string]string{"tree": "SPIRIT_TREE"})
	treeID := c1ObjectID(s, "SPIRIT_TREE")
	if treeID == 0 {
		t.Skip("SPIRIT_TREE has no loc id")
	}
	if !s.spiritTreeTravelRequest(c1ObjEvent(p, treeID, "Travel")) {
		t.Fatal("spiritTreeTravelRequest should claim the tree")
	}
	if !emits.saw("spirit-trees:open") {
		t.Errorf("emits = %v; want spirit-trees:open", emits.names)
	}
	// Travel fails closed: the player stays put.
	if p.Location() != (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Errorf("location = %+v; travel should fail closed", p.Location())
	}
}

func TestFairyRingFailsClosed(t *testing.T) {
	s, emits := c1TestShared(t)
	p, _ := c1TestPlayer("FairyRing")
	c1House(t, s, p, "SUPERIOR_GARDEN", map[string]string{"ring": "FAIRY_RING"})
	ringID := c1ObjectID(s, "FAIRY_RING")
	if ringID == 0 {
		t.Skip("FAIRY_RING has no loc id")
	}
	if !s.fairyRingZanaris(c1ObjEvent(p, ringID, "Zanaris")) {
		t.Fatal("fairyRingZanaris should claim the ring")
	}
	if !emits.saw("fairy-rings:zanaris") {
		t.Errorf("emits = %v; want fairy-rings:zanaris", emits.names)
	}
}
