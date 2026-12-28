package quests

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestPandemoniumMigrationAndVariants(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("panmigrate")
	q := env.pan

	// Legacy ladder: stage 7 (pre-versioning) → 16, then
	// version stamped 3.
	q.quest.SetStage(p, 7)
	q.migrateStage(&plugins.PlayerLoginEvent{Player: p})
	if q.stage(p) != panStageSalvaged {
		t.Fatalf("migrated stage = %d, want %d", q.stage(p), panStageSalvaged)
	}
	if p81Attr(p, panStageVersionAttr) != panStageVersion {
		t.Fatalf("stage version not stamped")
	}
	// Jim's variant follows the stage.
	q.quest.SetStage(p, 0)
	if got := q.jimVariant(p, panStageSentToJim); got != "talking-to-junior-jim" {
		t.Fatalf("jim sent-to-jim variant = %q", got)
	}
	// Will/Anne talk at stage 0 starts a transcript.
	env.requests = nil
	q.willAnneTalkTo(&plugins.NpcInteractionEvent{
		Player: p, NpcID: panWillNPC, ClickType: 1,
	})
	if req := env.lastRequest(); req == nil || req.VariantPage != panPage {
		t.Fatalf("will talk request = %+v", req)
	}
}

func TestPandemoniumBoardedLeftAndFacility(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("panflow")
	q := env.pan

	q.quest.SetStage(p, panStageJobAccepted)
	q.handleBoarded(map[string]any{"player": p})
	if q.stage(p) != panStageRaftBoarded {
		t.Fatalf("stage after boarded = %d", q.stage(p))
	}
	q.handleLeft(map[string]any{"player": p, "reason": "disembark"})
	if q.stage(p) != panStagePortSarim {
		t.Fatalf("stage after left = %d", q.stage(p))
	}
	// Facility cost is provided for the quest raft hold;
	// built advances 28 → 30.
	q.quest.SetStage(p, panStageCupGiven)
	p.GetSailing().Boats = append(p.GetSailing().Boats,
		game.OwnedBoat{Slot: 0, Type: "raft"})
	cost := map[string]any{
		"player": p, "hotspot": 0, "facility": panRaftHoldRow,
	}
	q.handleFacilityCost(cost)
	if provided, _ := cost["provided"].(bool); !provided {
		t.Fatalf("facility cost not provided: %v", cost)
	}
	q.handleFacilityBuilt(map[string]any{
		"player": p, "hotspot": 0, "facility": panRaftHoldRow,
	})
	if q.stage(p) != panStageHoldBuilt {
		t.Fatalf("stage after facility built = %d", q.stage(p))
	}
}

func TestPandemoniumRewardAndJournal(t *testing.T) {
	env := newP161cEnv(t)
	p, _ := newTestPlayer("panreward")
	q := env.pan

	q.grantReward(p, q.quest, CompleteOptions{})
	if got := p.Inventory().GetAmount(panCouponItem); got != panCoupons-1 {
		t.Fatalf("reward coupons = %d, want %d", got, panCoupons-1)
	}
	if !p81Has(p, panSpyglassItem, 1) {
		t.Fatalf("reward spyglass missing")
	}
	lines := q.buildJournal(p, q.quest, panStageStarted, nil)
	if len(lines) == 0 || !strings.Contains(lines[0], "Will") {
		t.Fatalf("started journal = %v", lines)
	}
	// Reset edge clears cargo state without panicking.
	q.handleStageChanged(&game.QuestStageChangedEvent{
		Player: p, Key: "pandemonium", Stage: 0,
	})
}
