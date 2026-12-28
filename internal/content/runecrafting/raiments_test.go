package runecrafting

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Raiments tests: the bonus math with a controlled rand,
// and the pieces-worn count against the real cache names.
// Live legs (client visible) are in PHASE59_PLAN.md §7.

func TestBonusFor(t *testing.T) {
	// (runes, pieces, rand) -> bonus.
	// 28 runes, 1 piece (M=1): floor(28/10)=2, remainder 8.
	cases := []struct {
		runes, pieces int
		rand          float64
		want          int
	}{
		{28, 1, 0.0, 3},   // remainder chance hits: (2+1)*1
		{28, 1, 0.9, 2},   // remainder chance misses: 2*1
		{28, 4, 0.0, 18},  // full set (M=6): (2+1)*6
		{28, 4, 0.9, 12},  // full set, miss: 2*6
		{5, 2, 0.0, 2},    // no whole share, chance hits: 1*2
		{5, 2, 0.9, 0},    // no whole share, chance misses
		{100, 3, 0.5, 30}, // exact tens, no remainder: 10*3
		{100, 0, 0.0, 0},  // no pieces, no bonus
		{0, 4, 0.0, 0},    // no runes, no bonus
	}
	for _, tc := range cases {
		got := bonusFor(tc.runes, tc.pieces, func() float64 { return tc.rand })
		if got != tc.want {
			t.Errorf("bonusFor(%d, %d, rand %.1f): got %d, want %d",
				tc.runes, tc.pieces, tc.rand, got, tc.want)
		}
	}
}

func TestPiecesWorn(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("Robe")
	if got := s.piecesWorn(p); got != 0 {
		t.Errorf("bare player: got %d pieces, want 0", got)
	}
	// The Eye pieces (ItemIdentifiers.ts: HAT_OF_THE_EYE
	// 26850, ROBE_TOP_OF_THE_EYE 26852,
	// ROBE_BOTTOMS_OF_THE_EYE 26854, BOOTS_OF_THE_EYE
	// 26856) — the cache names must carry the prefixes
	// raiments.go matches on.
	pieces := []struct {
		slot   int
		id     int
		prefix string
	}{
		{game.HeadSlot, 26850, "Hat of the Eye"},
		{game.BodySlot, 26852, "Robe top of the Eye"},
		{game.LegSlot, 26854, "Robe bottoms of the Eye"},
		{game.FeetSlot, 26856, "Boots of the Eye"},
	}
	for _, piece := range pieces {
		def := s.tables.defs.GetItem(piece.id)
		if def == nil {
			t.Fatalf("no cache item %d", piece.id)
		}
		if len(def.Name) < len(piece.prefix) || def.Name[:len(piece.prefix)] != piece.prefix {
			t.Fatalf("item %d name %q, want prefix %q", piece.id, def.Name, piece.prefix)
		}
		p.Equipment().Set(piece.slot, game.NewItem(piece.id, 1))
	}
	if got := s.piecesWorn(p); got != 4 {
		t.Errorf("full set: got %d pieces, want 4", got)
	}
	// One piece alone counts once.
	p2, _ := newTestPlayer("Robe")
	p2.Equipment().Set(game.HeadSlot, game.NewItem(26850, 1))
	if got := s.piecesWorn(p2); got != 1 {
		t.Errorf("hat only: got %d pieces, want 1", got)
	}
}
