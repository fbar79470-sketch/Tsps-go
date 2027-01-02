package toxicblowpipe

import (
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 252: loads, checks and dismantles count lifetime;
// the scoreboard reports live scales/darts/readiness.
func TestBlowpipeScoreboard252(t *testing.T) {
	p, _ := newPlayer(t)
	board := blowpipeScoreboard252(p)
	if board["scalesLoaded"] != 0 || board["pipesHeld"] != 0 ||
		board["ready"] != false {
		t.Fatalf("fresh board = %v", board)
	}
	// Load scales then darts into a carried pipe.
	p.Inventory().Adds(12924, 1)
	p.Inventory().Adds(scalesItem, 500)
	p.Inventory().Adds(11230, 100)
	chargeScales(p, 0, 1)
	chargeDarts(p, 0, 2)
	board = blowpipeScoreboard252(p)
	if board["scalesLoaded"] != 500 || board["dartsLoaded"] != 100 ||
		board["lastDartID"] != 11230 || board["scales"] != 500 ||
		board["dartAmount"] != 100 || board["dartID"] != 11230 ||
		board["ready"] != true || board["pipesHeld"] != 1 {
		t.Fatalf("after load board = %v", board)
	}
	// Check action counts; the internal post-load check
	// lines above did not.
	item := p.Inventory().ItemAt(0)
	if !checkAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: item.ID(), Slot: 0,
	}) {
		t.Fatal("check action refused")
	}
	if board = blowpipeScoreboard252(p); board["checks"] != 1 {
		t.Fatalf("after check board = %v", board)
	}
	// Dismantle an empty pipe counts; a charged one does not.
	p.Inventory().Adds(12924, 1)
	slot := -1
	for i, held := range p.Inventory().Items() {
		if held.ID() == 12924 {
			slot = i
		}
	}
	if slot < 0 || !dismantleAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 12924, Slot: slot,
	}) {
		t.Fatal("dismantle refused")
	}
	if board = blowpipeScoreboard252(p); board["dismantles"] != 1 {
		t.Fatalf("after dismantle board = %v", board)
	}
	if line := blowpipeScoreboardLine252(p); line == "" {
		t.Fatal("empty scoreboard line")
	}
	if nilBoard := blowpipeScoreboard252(nil); nilBoard["scalesLoaded"] != 0 {
		t.Fatalf("nil board = %v", nilBoard)
	}
}
