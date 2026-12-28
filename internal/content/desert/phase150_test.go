package desert

import (
	"encoding/json"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pouring into a preset waterskin keeps both items' meta.
func TestPourPreservesMeta(t *testing.T) {
	h := setup(t, 0)
	p, _ := playerAt(game.Location{X: 3200, Y: 3000})
	meta := map[string]json.RawMessage{"preset": json.RawMessage("true")}
	p.Inventory().SetItem(0, game.NewItemWithMeta(1929, 1, meta))
	p.Inventory().SetItem(1, game.NewItemWithMeta(waterskins[1], 1, meta))
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 1929, UsedItemSlot: 0,
		UsedWithItemID: waterskins[1], UsedWithItemSlot: 1,
	}
	h.hub.EmitItemOnItem(ev)
	if !ev.Handled {
		t.Fatal("pour not handled")
	}
	for _, slot := range []int{0, 1} {
		if _, ok := p.Inventory().ItemAt(slot).Meta()["preset"]; !ok {
			t.Errorf("slot %d lost meta: %v", slot, p.Inventory().ItemAt(slot).Meta())
		}
	}
}
