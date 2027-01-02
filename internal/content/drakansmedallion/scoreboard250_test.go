package drakansmedallion

import (
	"strings"
	"testing"

	"osrs-go-server/internal/plugins"
)

// Phase 250: Drakan's medallion scoreboard.

func TestDrakanScoreboard250(t *testing.T) {
	h := setup(t)
	p, _ := newPlayer()
	board := instance.drakanScoreboard250(p)
	if board["teleports"] != 0 ||
		board["destinationsUnlocked"] != 1 ||
		board["destinationsTotal"] != 4 ||
		board["medallionHeld"] != true ||
		board["slepeUnlocked"] != false {
		t.Fatalf("empty scoreboard = %v", board)
	}
	// Locked submenu destination counts no teleport.
	if !h.action(p, &plugins.PluginItemActionEvent{
		Option: "Teleport", SubOption: "Slepe",
	}) {
		t.Fatal("submenu click not claimed")
	}
	board = instance.drakanScoreboard250(p)
	if board["teleports"] != 0 || board["lockedAttempts"] != 1 {
		t.Fatalf("locked counted as teleport: %v", board)
	}
	// Inspecting then using a Slepey tablet unlocks Slepe.
	p.Inventory().Adds(slepeyTablet, 1)
	if !h.action(p, &plugins.PluginItemActionEvent{
		Option: "Inspect", ItemID: slepeyTablet,
	}) {
		t.Fatal("inspect not claimed")
	}
	tabletSlot := p.Inventory().GetSlotForItemID(slepeyTablet)
	medallionSlot := p.Inventory().GetSlotForItemID(medallionItem)
	if !h.hub.EmitItemOnItem(&plugins.PluginItemOnItemEvent{
		Player:           p,
		UsedItemID:       slepeyTablet,
		UsedItemSlot:     tabletSlot,
		UsedWithItemID:   medallionItem,
		UsedWithItemSlot: medallionSlot,
	}) {
		t.Fatal("tablet use not claimed")
	}
	board = instance.drakanScoreboard250(p)
	if board["tabletsInspected"] != 1 ||
		board["slepeUnlocks"] != 1 ||
		board["slepeUnlocked"] != true ||
		board["destinationsUnlocked"] != 2 ||
		board["tabletsHeld"] != 0 {
		t.Fatalf("unlocked scoreboard = %v", board)
	}
	// A direct teleport counts once it proceeds.
	if !h.action(p, &plugins.PluginItemActionEvent{
		Option: "Teleport", SubOption: "Ver Sinhaza.",
	}) {
		t.Fatal("submenu Ver Sinhaza not claimed")
	}
	h.tick(6)
	if p.Location() != verSinhaza.tile {
		t.Fatalf("loc = %v", p.Location())
	}
	board = instance.drakanScoreboard250(p)
	if board["teleports"] != 1 ||
		board["lastDestination"] != "Ver Sinhaza" {
		t.Fatalf("scoreboard = %v", board)
	}
	// A spare tablet picked up while holding one crumbles.
	p.Inventory().Adds(slepeyTablet, 1)
	ev := &plugins.GroundItemPickupEvent{
		Player: p, GroundItemID: slepeyTablet,
	}
	instance.crumbleSpareTablet(ev)
	board = instance.drakanScoreboard250(p)
	if !ev.Handled || board["sparesCrumbled"] != 1 {
		t.Fatalf("crumble scoreboard = %v handled=%v", board, ev.Handled)
	}
	line := instance.drakanScoreboardLine250(p)
	if !strings.Contains(line, "1 teleport(s) lifetime") ||
		!strings.Contains(line, "2 of 4 destinations unlocked") {
		t.Fatalf("scoreboard line = %q", line)
	}
	if board := instance.drakanScoreboard250(nil); board["teleports"] != 0 {
		t.Fatalf("nil scoreboard = %v", board)
	}
}
