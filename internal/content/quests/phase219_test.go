package quests

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 219: Song of the Elves claims the Pillar of Light
// from Mourning's End Part II while in progress.

func TestLightPillarClaim219(t *testing.T) {
	env := newP170cEnv(t)
	p := game.NewPlayer("phase219pillar",
		game.Location{X: 3222, Y: 3218})
	claim := func() bool {
		req := map[string]any{"player": p, "claimed": false}
		env.rt.api.EmitCustomEvent(
			"song-of-the-elves:claims-light-pillar", req)
		claimed, _ := req["claimed"].(bool)
		return claimed
	}
	if claim() {
		t.Fatal("pillar claimed before SotE started")
	}
	env.elves.quest.SetStage(p, 20)
	if !claim() {
		t.Fatal("pillar not claimed during SotE")
	}
	env.elves.quest.SetStage(p, soeStageComplete)
	if claim() {
		t.Fatal("pillar claimed after SotE complete")
	}
}
