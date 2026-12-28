package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestJesterStep(t *testing.T) {
	show := &jesterShow{}
	if got := jesterStep(show); got != 1 {
		t.Errorf("jesterStep first: got %d, want 1", got)
	}
	if got := jesterStep(show); got != 2 {
		t.Errorf("jesterStep second: got %d, want 2", got)
	}
	// A different show counts from 1.
	other := &jesterShow{}
	if got := jesterStep(other); got != 1 {
		t.Errorf("jesterStep other show: got %d, want 1", got)
	}
}

func TestJesterTickNoShow(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "JESTER"})
	// A show that was never registered ends immediately.
	if !jesterTick(h, &jesterShow{}) {
		t.Error("jesterTick unregistered show: got continue, want stop")
	}
}

func TestJesterCopiedBadPayload(t *testing.T) {
	// Non-map and incomplete payloads are ignored, never a
	// panic.
	jesterCopied(nil)
	jesterCopied("not a map")
	jesterCopied(map[string]any{"player": newC2Player("x")})
}

func TestJesterCopiedScores(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "JESTER"})
	npc := game.NewNPC(8001, game.Location{X: 3200, Y: 3200, Z: 0})
	show := &jesterShow{
		npc:    npc,
		emote:  7,
		copied: map[*game.Player]bool{},
		scores: map[*game.Player]int{},
	}
	jesterMu.Lock()
	jesterShows[h] = show
	jesterMu.Unlock()
	t.Cleanup(func() {
		jesterMu.Lock()
		delete(jesterShows, h)
		jesterMu.Unlock()
	})
	p := newC2Player("mimer")
	setActiveHouse(p, h)
	t.Cleanup(func() { setActiveHouse(p, nil) })
	jesterCopied(map[string]any{"player": p, "sequence": 7})
	if got := show.scores[p]; got != 1 {
		t.Errorf("jesterCopied score: got %d, want 1", got)
	}
	// A second copy of the same emote does not score again.
	jesterCopied(map[string]any{"player": p, "sequence": 7})
	if got := show.scores[p]; got != 1 {
		t.Errorf("jesterCopied repeat: got %d, want 1", got)
	}
	// A different emote does not score.
	jesterCopied(map[string]any{"player": p, "sequence": 8})
	if got := show.scores[p]; got != 1 {
		t.Errorf("jesterCopied wrong emote: got %d, want 1", got)
	}
}

func TestResetJester(t *testing.T) {
	owner := newC2Player("owner")
	h := newC2House(t, owner, "GAMES_ROOM", map[string]string{"CENTREPIECE": "JESTER"})
	jesterMu.Lock()
	jesterShows[h] = &jesterShow{copied: map[*game.Player]bool{}, scores: map[*game.Player]int{}}
	jesterMu.Unlock()
	t.Cleanup(func() {
		jesterMu.Lock()
		delete(jesterShows, h)
		jesterMu.Unlock()
	})
	resetJester(h)
	jesterMu.Lock()
	_, still := jesterShows[h]
	jesterMu.Unlock()
	if !still {
		t.Error("resetJester outside building mode: show ended, want kept")
	}
	h.BuildingMode = true
	resetJester(h)
	jesterMu.Lock()
	_, still = jesterShows[h]
	jesterMu.Unlock()
	if still {
		t.Error("resetJester in building mode: show survives, want ended")
	}
}
