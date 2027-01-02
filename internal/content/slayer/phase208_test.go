package slayer

import (
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
)

// Phase 208: Mortimer's clue modifier pushes a multiplier
// rule onto npc-drops:tertiary-chance (the carrier landed
// with the imbued ring of wealth rule).
func TestClueChanceMultiplier208(t *testing.T) {
	s := newTestShared(t)
	p, _ := newTestPlayer("clue208")
	setVarpDirect(t, s, p, "slayer_count", 10)
	s.tables.TaskByID[30] = &TaskRow{Row: 30, ID: 30, Name: "Skotizo", DisplayName: "Skotizo"}
	if s.tables.npcNames == nil {
		s.tables.npcNames = map[int]string{}
	}
	s.tables.npcNames[1] = "Skotizo"
	setVarpDirect(t, s, p, "slayer_target", 30)
	setVarbitDirect(t, s, p, "slayer_modifier_id", modifierClues)
	setVarbitDirect(t, s, p, "slayer_modifier_value", 50)
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200, Z: 0})
	req := &npcdrops.TertiaryChanceEvent{Player: p, NPC: npc, NpcID: 1}
	s.clueChance(req)
	if len(req.Rules) != 1 {
		t.Fatalf("rules = %v, want one multiplier rule", req.Rules)
	}
	if req.Rules[0].Multiplier != 1.5 {
		t.Errorf("multiplier = %v, want 1.5", req.Rules[0].Multiplier)
	}
	if !npcdrops.MatchNamePattern(req.Rules[0].Pattern, "Clue scroll (hard)") {
		t.Errorf("pattern %q does not match a clue scroll", req.Rules[0].Pattern)
	}
	// No modifier: no rule.
	setVarbitDirect(t, s, p, "slayer_modifier_id", 0)
	req2 := &npcdrops.TertiaryChanceEvent{Player: p, NPC: npc, NpcID: 1}
	s.clueChance(req2)
	if len(req2.Rules) != 0 {
		t.Errorf("rules without modifier = %v, want none", req2.Rules)
	}
}
