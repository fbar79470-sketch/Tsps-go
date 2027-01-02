package quests

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 207: Song of the Elves claims Arianwyn from
// Mourning's End Part II while in progress (fallthrough
// to generic dialogue + chapter variant selection), and
// does not claim before starting or after completing.
func TestClaimArianwyn207(t *testing.T) {
	env := newP170cEnv(t)
	p := game.NewPlayer("arianwyn207",
		game.Location{X: 2330, Y: 3170, Z: 0})

	claim := func() map[string]any {
		req := map[string]any{"player": p, "npcId": 9014,
			"handled": false}
		env.hub.EmitCustomEvent(
			"quest-song-of-the-elves:claim-arianwyn", req)
		return req
	}
	if req := claim(); req["fallthrough"] == true {
		t.Fatalf("claimed before starting: %v", req)
	}
	env.elves.quest.SetStage(p, soeStageStarted)
	if req := claim(); req["fallthrough"] != true {
		t.Fatalf("not claimed in progress: %v", req)
	}
	env.elves.quest.SetStage(p, soeStageComplete)
	if req := claim(); req["fallthrough"] == true {
		t.Fatalf("claimed after completing: %v", req)
	}
}
