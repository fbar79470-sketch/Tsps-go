package construction

import (
	"testing"
)

func TestPrizeChestLimit(t *testing.T) {
	for _, c := range []struct {
		key  string
		want int
		ok   bool
	}{
		{"OAK_PRIZE_CHEST", 20000, true},
		{"TEAK_PRIZE_CHEST", 50000, true},
		{"MAHOGANY_PRIZE_CHEST", 100000, true},
		{"NOPE", 0, false},
	} {
		got, ok := prizeChestLimit(c.key)
		if got != c.want || ok != c.ok {
			t.Errorf("prizeChestLimit(%q): got (%d, %v), want (%d, %v)", c.key, got, ok, c.want, c.ok)
		}
	}
}

func TestPrizeOfAndSet(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "OAK_PRIZE_CHEST"})
	if got := prizeOf(h); got != 0 {
		t.Errorf("prizeOf fresh: got %d, want 0", got)
	}
	setPrizeOf(h, 5000)
	if got := prizeOf(h); got != 5000 {
		t.Errorf("prizeOf after set: got %d, want 5000", got)
	}
	setPrizeOf(h, 0)
	if got := prizeOf(h); got != 0 {
		t.Errorf("prizeOf after clear: got %d, want 0", got)
	}
	if got := prizeOf(nil); got != 0 {
		t.Errorf("prizeOf nil house: got %d, want 0", got)
	}
}

func TestPrizeChestIn(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "MAHOGANY_PRIZE_CHEST"})
	if got := prizeChestIn(h); got != "MAHOGANY_PRIZE_CHEST" {
		t.Errorf("prizeChestIn: got %q, want MAHOGANY_PRIZE_CHEST", got)
	}
	bare := newC2Player("bare")
	h2 := newC2House(t, bare, "GAMES_ROOM", map[string]string{"CENTREPIECE": "HANGMAN"})
	if got := prizeChestIn(h2); got != "" {
		t.Errorf("prizeChestIn no chest: got %q, want empty", got)
	}
	if got := prizeChestIn(nil); got != "" {
		t.Errorf("prizeChestIn nil house: got %q, want empty", got)
	}
}

func TestPrizeOfferedGame(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "OAK_PRIZE_CHEST"})
	if got := prizeOfferedGame(h); got != "" {
		t.Errorf("prizeOfferedGame fresh: got %q, want empty", got)
	}
	if got := prizeOfferedGame(nil); got != "" {
		t.Errorf("prizeOfferedGame nil house: got %q, want empty", got)
	}
}
