package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Phase 211: storage:contents typed answers (Entrana's
// ContentsRequest shape) for the tackle box and the
// looting bag, plus the setPayloadField197 type guard.

type contentsRequest211 struct {
	Player   *game.Player
	Item     game.Item
	Contents []game.Item
	Handled  bool
}

func TestStorageContents211TackleBox(t *testing.T) {
	p := game.NewPlayer("phase211", game.Location{X: 3222, Y: 3218})
	p.SetItemDefinitions(fakeDefs{names: map[int]string{
		10821: "Tackle box", 314: "Feather",
	}})
	setStorageContents197(p, "Tackle box",
		[]graveItem196{{314, 50}})
	req := &contentsRequest211{Player: p, Item: game.NewItem(10821, 1)}
	storageContents211(req)
	if !req.Handled || len(req.Contents) != 1 ||
		req.Contents[0].ID() != 314 || req.Contents[0].Amount() != 50 {
		t.Fatalf("tackle box answer = %+v", req)
	}
	// An empty box still answers, so Entrana lets it pass.
	empty := game.NewPlayer("phase211b", game.Location{X: 3222, Y: 3218})
	empty.SetItemDefinitions(fakeDefs{names: map[int]string{
		10821: "Tackle box",
	}})
	req2 := &contentsRequest211{Player: empty, Item: game.NewItem(10821, 1)}
	storageContents211(req2)
	if !req2.Handled || len(req2.Contents) != 0 {
		t.Fatalf("empty tackle box answer = %+v", req2)
	}
	// A non-container item is not answered here.
	req3 := &contentsRequest211{Player: p, Item: game.NewItem(314, 1)}
	storageContents211(req3)
	if req3.Handled {
		t.Fatal("feather answered as a storage container")
	}
}

func TestLootingContents211(t *testing.T) {
	p := game.NewPlayer("phase211c", game.Location{X: 3222, Y: 3218})
	if p.Inventory() == nil {
		t.Skip("player has no inventory in this harness")
	}
	p.Inventory().Adds(lootingBagClosed198, 1)
	setContents198(p, lootingBagAttr198, []graveItem196{{995, 100}})
	req := &contentsRequest211{
		Player: p, Item: game.NewItem(lootingBagClosed198, 1),
	}
	lootingContents211(req)
	if !req.Handled || len(req.Contents) != 1 ||
		req.Contents[0].ID() != 995 || req.Contents[0].Amount() != 100 {
		t.Fatalf("looting bag answer = %+v", req)
	}
	// A tackle-box ask is not answered with bag contents.
	req2 := &contentsRequest211{Player: p, Item: game.NewItem(10821, 1)}
	lootingContents211(req2)
	if req2.Handled {
		t.Fatal("tackle box answered by the looting bag")
	}
}

func TestSetPayloadField197TypeGuard211(t *testing.T) {
	req := &contentsRequest211{}
	// The pre-211 looting-bag write: must skip, not panic.
	setPayloadField197(req, "Contents", []graveItem196{{995, 1}})
	if req.Contents != nil {
		t.Fatalf("mismatched write landed: %+v", req.Contents)
	}
	setPayloadField197(req, "Handled", true)
	if !req.Handled {
		t.Fatal("matching write skipped")
	}
	setPayloadField197(req, "Contents", []game.Item{game.NewItem(995, 1)})
	if len(req.Contents) != 1 {
		t.Fatal("typed contents write skipped")
	}
}
