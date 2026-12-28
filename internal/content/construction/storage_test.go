package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Storage tests: the "storage:amount" / "storage:take"
// answerers (the mutate-the-request contract), the
// "construction:materials" consumer, the plank sack, the
// costume storage, and the tool stores.

// setupStorageTables installs the real tables and
// resolves the storage ids for one test.
func setupStorageTables(t *testing.T) *Tables {
	t.Helper()
	tables, _ := loadRealTables(t)
	old := plugin.tables
	plugin.tables = tables
	plugin.resolveServantIDs()
	plugin.resolveStorageIDs()
	plugin.resolveCostumeIDs()
	plugin.buildCostumeAllowed()
	t.Cleanup(func() { plugin.tables = old })
	return tables
}

func storageTestPlayer(t *testing.T) *game.Player {
	t.Helper()
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetItemDefinitions(testItemDefs{})
	return p
}

func TestStorageAmountAndTake(t *testing.T) {
	setupStorageTables(t)
	if plankSackItemID <= 0 {
		t.Fatal("plankSackItemID unresolved")
	}
	if len(plankSackPlankIDs) == 0 {
		t.Fatal("plankSackPlankIDs empty")
	}
	plankID := plankSackPlankIDs[0]
	p := storageTestPlayer(t)
	p.Inventory().Adds(plankSackItemID, 1)
	setPlankSackContents(p, map[int]int{plankID: 7})

	t.Run("AmountAdds", func(t *testing.T) {
		req := &StorageAmountRequest{Player: p, ItemID: plankID}
		plugin.onStorageAmount(req)
		if req.Amount != 7 {
			t.Errorf("storage:amount: got %d, want 7", req.Amount)
		}
		// The answer ADDS: a pre-filled amount keeps its value.
		req.Amount = 3
		plugin.onStorageAmount(req)
		if req.Amount != 10 {
			t.Errorf("storage:amount over 3: got %d, want 10", req.Amount)
		}
	})
	t.Run("AmountNonPlank", func(t *testing.T) {
		req := &StorageAmountRequest{Player: p, ItemID: 999999}
		plugin.onStorageAmount(req)
		if req.Amount != 0 {
			t.Errorf("storage:amount non-plank: got %d, want 0", req.Amount)
		}
	})
	t.Run("AmountWithoutSack", func(t *testing.T) {
		other := storageTestPlayer(t)
		setPlankSackContents(other, map[int]int{plankID: 7})
		req := &StorageAmountRequest{Player: other, ItemID: plankID}
		plugin.onStorageAmount(req)
		if req.Amount != 0 {
			t.Errorf("storage:amount without sack: got %d, want 0", req.Amount)
		}
	})
	t.Run("Take", func(t *testing.T) {
		req := &StorageTakeRequest{Player: p, ItemID: plankID, Amount: 3}
		plugin.onStorageTake(req)
		if req.Taken != 3 {
			t.Errorf("storage:take of 3: got %d, want 3", req.Taken)
		}
		if got := plankSackContents(p)[plankID]; got != 4 {
			t.Errorf("sack after take: got %d, want 4", got)
		}
	})
	t.Run("TakeMoreThanHeld", func(t *testing.T) {
		req := &StorageTakeRequest{Player: p, ItemID: plankID, Amount: 100}
		plugin.onStorageTake(req)
		if req.Taken != 4 {
			t.Errorf("storage:take of 100 over 4 held: got %d, want 4", req.Taken)
		}
		if got := plankSackContents(p)[plankID]; got != 0 {
			t.Errorf("sack after over-take: got %d, want 0", got)
		}
	})
}

func TestConstructionMaterialsClamp(t *testing.T) {
	p := storageTestPlayer(t)
	req := &MaterialsRequest{
		Player:    p,
		Buildable: nil,
		Materials: [][2]int{{960, 5}, {8778, -2}, {8780, 0}},
	}
	plugin.onConstructionMaterials(req)
	if got := req.Materials[0][1]; got != 5 {
		t.Errorf("materials[0]: got %d, want 5 (untouched)", got)
	}
	if got := req.Materials[1][1]; got != 0 {
		t.Errorf("materials[1] negative: got %d, want 0 (clamped)", got)
	}
	if got := req.Materials[2][1]; got != 0 {
		t.Errorf("materials[2]: got %d, want 0", got)
	}
	plugin.onConstructionMaterials(nil)
	plugin.onConstructionMaterials("not a request")
}

func TestFillAndEmptyPlankSack(t *testing.T) {
	setupStorageTables(t)
	plankID := plankSackPlankIDs[0]
	p := storageTestPlayer(t)
	p.Inventory().Adds(plankSackItemID, 1)
	p.Inventory().Adds(plankID, 30)
	if got := plugin.fillPlankSack(p); got != 28 {
		t.Errorf("fill 30 planks: moved %d, want 28 (capacity)", got)
	}
	if got := plankSackTotal(plankSackContents(p)); got != 28 {
		t.Errorf("sack after fill: got %d, want 28", got)
	}
	if got := p.Inventory().GetAmount(plankID); got != 2 {
		t.Errorf("inventory after fill: got %d, want 2", got)
	}
	// Planks stack, so empty moves all 28 back.
	if got := plugin.emptyPlankSack(p); got != 28 {
		t.Errorf("empty: moved %d, want 28", got)
	}
	if got := plankSackTotal(plankSackContents(p)); got != 0 {
		t.Errorf("sack after empty: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(plankID); got != 30 {
		t.Errorf("inventory after empty: got %d, want 30", got)
	}
}

func TestCheckPlankSack(t *testing.T) {
	setupStorageTables(t)
	p := storageTestPlayer(t)
	if got := plugin.checkPlankSack(p); got != "The plank sack is empty." {
		t.Errorf("check empty: got %q", got)
	}
	plankID := plankSackPlankIDs[0]
	setPlankSackContents(p, map[int]int{plankID: 3})
	got := plugin.checkPlankSack(p)
	if got == "The plank sack is empty." {
		t.Errorf("check with 3 planks: got %q", got)
	}
}

func TestCostumeCapacity(t *testing.T) {
	cases := []struct {
		hotspot, buildable string
		want               int
	}{
		{"ARMOUR_CASE", "OAK_ARMOUR_CASE", 25},
		{"ARMOUR_CASE", "TEAK_ARMOUR_CASE", 50},
		{"CAPE_RACK", "OAK_CAPE_RACK", 0},
		{"CAPE_RACK", "TEAK_CAPE_RACK", 1},
		{"CAPE_RACK", "MAHOGANY_CAPE_RACK", 5},
		{"CAPE_RACK", "GILDED_CAPE_RACK", 10},
		{"MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", 7},
		{"MAGIC_WARDROBE", "CARVED_OAK_MAGIC_WARDROBE", 14},
		{"MAGIC_WARDROBE", "TEAK_MAGIC_WARDROBE", 21},
		{"MAGIC_WARDROBE", "CARVED_TEAK_MAGIC_WARDROBE", 28},
		{"MAGIC_WARDROBE", "MAHOGANY_MAGIC_WARDROBE", 35},
		{"MAGIC_WARDROBE", "GILDED_MAGIC_WARDROBE", 42},
		{"FANCY_DRESS_BOX", "OAK_FANCY_DRESS_BOX", 2},
		{"FANCY_DRESS_BOX", "TEAK_FANCY_DRESS_BOX", 4},
	}
	for _, tc := range cases {
		if got := costumeCapacity(tc.hotspot, tc.buildable); got != tc.want {
			t.Errorf("costumeCapacity(%s, %s): got %d, want %d", tc.hotspot, tc.buildable, got, tc.want)
		}
	}
	if got := costumeCapacity("TREASURE_CHEST", "OAK_TREASURE_CHEST"); got <= 0 {
		t.Errorf("costumeCapacity treasure chest: got %d, want infinite", got)
	}
}

func TestChestTiers(t *testing.T) {
	if got := chestTiers("OAK_TREASURE_CHEST"); got != 2 {
		t.Errorf("chestTiers oak: got %d, want 2", got)
	}
	if got := chestTiers("TEAK_TREASURE_CHEST"); got != 3 {
		t.Errorf("chestTiers teak: got %d, want 3", got)
	}
	if got := chestTiers("MAHOGANY_TREASURE_CHEST"); got != 6 {
		t.Errorf("chestTiers mahogany: got %d, want 6", got)
	}
}

func TestCostumeSetsUsed(t *testing.T) {
	allowed := map[int]int{100: 100, 101: 100, 200: 200}
	stored := map[int]int{100: 2, 101: 1, 200: 1}
	if got := costumeSetsUsed("ARMOUR_CASE", stored, allowed); got != 2 {
		t.Errorf("costumeSetsUsed: got %d, want 2 (two pieces of one set count once)", got)
	}
	if got := costumeSetsUsed("ARMOUR_CASE", map[int]int{}, allowed); got != 0 {
		t.Errorf("costumeSetsUsed empty: got %d, want 0", got)
	}
}

// costumeTestAllowed injects a small allowed map for one
// test, restoring it after.
func costumeTestAllowed(t *testing.T, hotspot string, allowed map[int]int) {
	t.Helper()
	old := costumeAllowed[hotspot]
	costumeAllowed[hotspot] = allowed
	t.Cleanup(func() {
		if old == nil {
			delete(costumeAllowed, hotspot)
		} else {
			costumeAllowed[hotspot] = old
		}
	})
}

// inventorySlotOf finds an item's slot, or -1.
func inventorySlotOf(p *game.Player, itemID int) int {
	inv := p.Inventory()
	for slot := 0; slot < 28; slot++ {
		if inv.ItemAt(slot).ID() == itemID {
			return slot
		}
	}
	return -1
}

func TestDepositAndWithdrawCostume(t *testing.T) {
	p := storageTestPlayer(t)
	costumeTestAllowed(t, "MAGIC_WARDROBE", map[int]int{100: 100, 101: 100})
	p.Inventory().Adds(100, 1)
	p.Inventory().Adds(101, 1)
	p.Inventory().Adds(999, 1)

	slot := inventorySlotOf(p, 100)
	if got := plugin.depositCostume(p, "MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", slot, true); got != "stored" {
		t.Fatalf("depositCostume: got %q, want stored", got)
	}
	if got := costumeStored(p, "MAGIC_WARDROBE")[100]; got != 1 {
		t.Errorf("stored after deposit: got %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(100); got != 0 {
		t.Errorf("inventory after deposit: got %d, want 0", got)
	}
	// A non-owner cannot deposit.
	slot = inventorySlotOf(p, 101)
	if got := plugin.depositCostume(p, "MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", slot, false); got != "refused" {
		t.Errorf("deposit as guest: got %q, want refused", got)
	}
	// An item the wardrobe does not take.
	slot = inventorySlotOf(p, 999)
	if got := plugin.depositCostume(p, "MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", slot, true); got != "wrong" {
		t.Errorf("deposit wrong item: got %q, want wrong", got)
	}
	// Withdraw the stored piece.
	if !plugin.withdrawCostume(p, "MAGIC_WARDROBE", 100, true) {
		t.Fatal("withdrawCostume: false")
	}
	if got := costumeStored(p, "MAGIC_WARDROBE")[100]; got != 0 {
		t.Errorf("stored after withdraw: got %d, want 0", got)
	}
	if got := p.Inventory().GetAmount(100); got != 1 {
		t.Errorf("inventory after withdraw: got %d, want 1", got)
	}
	if plugin.withdrawCostume(p, "MAGIC_WARDROBE", 100, true) {
		t.Error("withdraw of nothing stored: got true, want false")
	}
}

func TestDepositCostumeLimit(t *testing.T) {
	p := storageTestPlayer(t)
	// An oak magic wardrobe holds 7 sets.
	allowed := map[int]int{}
	for id := 1000; id < 1008; id++ {
		allowed[id] = id
		p.Inventory().Adds(id, 1)
	}
	costumeTestAllowed(t, "MAGIC_WARDROBE", allowed)
	for id := 1000; id < 1007; id++ {
		slot := inventorySlotOf(p, id)
		if got := plugin.depositCostume(p, "MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", slot, true); got != "stored" {
			t.Fatalf("deposit %d: got %q, want stored", id, got)
		}
	}
	slot := inventorySlotOf(p, 1007)
	if got := plugin.depositCostume(p, "MAGIC_WARDROBE", "OAK_MAGIC_WARDROBE", slot, true); got != "limit" {
		t.Errorf("8th set in a 7-set wardrobe: got %q, want limit", got)
	}
}

func TestToolStoreLookup(t *testing.T) {
	tables := setupStorageTables(t)
	if len(toolStoreByLoc) == 0 {
		t.Fatal("toolStoreByLoc empty after resolveStorageIDs")
	}
	p := storageTestPlayer(t)
	// Rack 6786 holds SAW, HAMMER, CHISEL, SHEARS.
	if !plugin.searchToolStore(p, 6786) {
		t.Fatal("searchToolStore(6786): false")
	}
	sawID := resolveItemID(tables, "saw", "Saw")
	if sawID <= 0 {
		t.Fatal("saw unresolved")
	}
	if !p.Inventory().Contains(sawID) {
		t.Error("searchToolStore: saw not in inventory")
	}
	hammerID := resolveItemID(tables, "hammer", "Hammer")
	if !p.Inventory().Contains(hammerID) {
		t.Error("searchToolStore: hammer not in inventory")
	}
	if plugin.searchToolStore(p, 123456) {
		t.Error("searchToolStore(unknown loc): got true, want false")
	}
}

func TestBankCargoAndAmount(t *testing.T) {
	tables := setupStorageTables(t)
	p := storageTestPlayer(t)
	save := houseSaveFor(p)
	save["servant"] = map[string]any{
		"id":    221,
		"cargo": map[string]any{"itemId": 960, "amount": 5, "bank": false},
	}
	_ = tables
	if !plugin.bankCargo(p) {
		t.Fatal("bankCargo: false")
	}
	if got := p.Bank(0).GetAmount(960); got != 5 {
		t.Errorf("bank after cargo: got %d, want 5", got)
	}
	if cargo := servantCargo(servantState(save)); cargo != nil {
		t.Errorf("cargo after bank: got %+v, want nil", cargo)
	}
	// Amounts total across tabs.
	p.Bank(0).Adds(960, 3)
	p.Bank(1).Adds(960, 4)
	if got := plugin.bankAmount(p, 960); got != 12 {
		t.Errorf("bankAmount across tabs: got %d, want 12", got)
	}
}
