package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 214: Miscellania approval seam, Shades pyre
// emits/consumption helpers, reward-shop item ids.

func TestMiscApproval214(t *testing.T) {
	// Throne of Miscellania answers value on 0-127.
	if pct, ok := miscApprovalFrom214(
		map[string]any{"value": 127}); !ok || pct != 100 {
		t.Fatalf("value 127 = %d, %v", pct, ok)
	}
	if pct, ok := miscApprovalFrom214(
		map[string]any{"value": 63}); !ok || pct != 49 {
		t.Fatalf("value 63 = %d, %v", pct, ok)
	}
	// The older approval key still reads.
	if pct, ok := miscApprovalFrom214(
		map[string]any{"approval": 127}); !ok || pct != 100 {
		t.Fatalf("approval 127 = %d, %v", pct, ok)
	}
	if _, ok := miscApprovalFrom214(
		map[string]any{"approval": nil}); ok {
		t.Fatal("unanswered approval read as answered")
	}
	// The changed payload carries the diary's value/max
	// beside the percent.
	p := game.NewPlayer("phase214",
		game.Location{X: 3222, Y: 3218})
	payload := miscApprovalChanged214(p, 100)
	if payload["approval"] != 100 ||
		payload["value"] != 127 || payload["max"] != 127 {
		t.Fatalf("changed payload = %v", payload)
	}
}

func TestPyreLogs214(t *testing.T) {
	if pyreWood214(3448) != "magic" ||
		pyreWood214(19672) != "redwood" ||
		pyreWood214(3438) != "logs" ||
		pyreWood214(995) != "" {
		t.Fatal("pyre wood table wrong")
	}
	p := game.NewPlayer("phase214pyre",
		game.Location{X: 3222, Y: 3218})
	if wood := takePyreLogs214(p); wood != "" {
		t.Fatalf("empty inventory wood = %q", wood)
	}
	p.Inventory().Adds(3448, 1)
	p.Inventory().Adds(19672, 1)
	// Table order: magic is taken before redwood.
	if wood := takePyreLogs214(p); wood != "magic" {
		t.Fatalf("first burn wood = %q", wood)
	}
	if held194(p, 3448) != 0 || held194(p, 19672) != 1 {
		t.Fatal("pyre logs not consumed exactly once")
	}
	if wood := takePyreLogs214(p); wood != "redwood" {
		t.Fatalf("second burn wood = %q", wood)
	}
}

func TestRewardItems214(t *testing.T) {
	if graniteBody214 != 10564 {
		t.Fatal("granite body id wrong")
	}
	if mtaRewardItem214("Master wand") != 6914 ||
		mtaRewardItem214("Infinity top") != 6916 ||
		mtaRewardItem214("Bones to peaches") != 0 {
		t.Fatal("MTA reward items wrong")
	}
}
