package quests

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 208: quest scene model swaps apply the player NPC
// transformation (landed phase 81) and clear it on scene
// end — Corsair Colin scene and Demon Slayer vision end.
func TestSceneTransformation208(t *testing.T) {
	h := newHarness(t)
	q := h.rt.corsair
	if q == nil {
		t.Fatal("corsair not registered")
	}
	p, _ := newTestPlayer("scene208")
	q.beginScene(p, "colin", game.Location{X: 2528, Y: 2841, Z: 1}, colin2NPCID)
	if got := p.NpcTransformationID(); got != colin2NPCID {
		t.Fatalf("transformation in scene = %d, want %d", got, colin2NPCID)
	}
	q.endScene(p)
	if got := p.NpcTransformationID(); got != -1 {
		t.Fatalf("transformation after scene = %d, want -1", got)
	}
	// A model-less scene leaves the player human.
	q.beginScene(p, "telescope", game.Location{X: 2528, Y: 2816, Z: 0}, -1)
	if got := p.NpcTransformationID(); got != -1 {
		t.Fatalf("transformation in telescope scene = %d, want -1", got)
	}
	q.endScene(p)
}
