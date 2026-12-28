package construction

import (
	"testing"

	"osrs-go-server/internal/game"
)

// Servant tests: the hire/pay/fire gates, the pay-left
// legacy migration, and the errand validation (the
// Phase 60 slice D units). The id-resolution tests load
// the real rev-242 cache (loadRealTables skips when it is
// absent); the pure-logic tests need no cache.

// testItemDefs is a minimal ItemDefinitionSource for
// tests: everything stacks (so bulk Adds fit in the
// inventory), nothing is noted, and no item has a note
// form. Without it, nothing stacks and Adds silently
// drops what does not fit in 28 slots.
type testItemDefs struct{}

func (testItemDefs) IsStackable(id int) bool      { return true }
func (testItemDefs) IsNoted(id int) bool          { return false }
func (testItemDefs) WeightGrams(id int) int       { return 0 }
func (testItemDefs) EquipmentSlot(id int) int     { return -1 }
func (testItemDefs) IsDoubleHanded(id int) bool   { return false }
func (testItemDefs) Requirements(id int) []int    { return nil }
func (testItemDefs) CombatRequirement(id int) int { return 0 }
func (testItemDefs) IsTradeable(id int) bool      { return true }
func (testItemDefs) IsSellable(id int) bool       { return true }
func (testItemDefs) IsDropable(id int) bool       { return true }
func (testItemDefs) UnNote(id int) int            { return id }
func (testItemDefs) PlaceholderID(id int) int     { return -1 }
func (testItemDefs) NoteID(id int) int            { return -1 }

// setupServantTables installs the real tables on the
// shared singleton for one test, restoring them after.
func setupServantTables(t *testing.T) *Tables {
	t.Helper()
	tables, _ := loadRealTables(t)
	old := plugin.tables
	plugin.tables = tables
	plugin.resolveServantIDs()
	t.Cleanup(func() { plugin.tables = old })
	return tables
}

// servantTestPlayer builds a player with an owned house
// holding two bedrooms with beds, Construction at level,
// and 100,000 coins.
func servantTestPlayer(t *testing.T, tables *Tables, level int) *game.Player {
	t.Helper()
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetItemDefinitions(testItemDefs{})
	p.Skills().SetMaxLevels(game.SkillConstruction, level, false)
	p.Inventory().Adds(tables.CoinsID, 100000)
	save := houseSaveFor(p)
	save["owned"] = true
	for _, cell := range [][2]int{{3, 4}, {3, 5}} {
		room := SetRoomAt(save, 1, cell[0], cell[1], "BEDROOM", 0)
		if room == nil {
			t.Fatalf("SetRoomAt bedroom %v: nil", cell)
		}
		room.SetFurniture("DOUBLE_BED", "OAK_DOUBLE_BED")
	}
	t.Cleanup(func() {
		delete(servantRuntimes, p)
		setActiveHouse(p, nil)
	})
	return p
}

// dogsbodyDef returns the level-20 servant definition.
func dogsbodyDef(t *testing.T, tables *Tables) *ServantDef {
	t.Helper()
	for i := range tables.Servants {
		if tables.Servants[i].Level == 20 {
			return &tables.Servants[i]
		}
	}
	t.Fatal("no level-20 servant in tables")
	return nil
}

func TestServantPayLeftLegacyMigration(t *testing.T) {
	// Saves from before the counter held `uses` — 8 a wage
	// — and migrate to pay (ServantFullPay 16, errand 2).
	state := map[string]any{"uses": 3}
	if got := servantPayLeft(state); got != 10 {
		t.Errorf("servantPayLeft(uses 3): got %d, want 10", got)
	}
	if _, ok := state["uses"]; ok {
		t.Error("servantPayLeft: legacy uses key not deleted")
	}
	if pay, _ := state["pay"].(int); pay != 10 {
		t.Errorf("servantPayLeft: migrated pay %v, want 10", state["pay"])
	}
	// 8 uses spend the whole wage; it floors at 0.
	state = map[string]any{"uses": 9}
	if got := servantPayLeft(state); got != 0 {
		t.Errorf("servantPayLeft(uses 9): got %d, want 0", got)
	}
}

func TestServantPayLeftAndCharge(t *testing.T) {
	state := map[string]any{"pay": 5}
	if got := servantPayLeft(state); got != 5 {
		t.Errorf("servantPayLeft(pay 5): got %d, want 5", got)
	}
	servantCharge(state, 2)
	if got := servantPayLeft(state); got != 3 {
		t.Errorf("after charge 2: got %d, want 3", got)
	}
	servantCharge(state, 10)
	if got := servantPayLeft(state); got != 0 {
		t.Errorf("after over-charge: got %d, want 0", got)
	}
	if got := servantPayLeft(nil); got != 0 {
		t.Errorf("servantPayLeft(nil): got %d, want 0", got)
	}
}

func TestFormatCoins(t *testing.T) {
	cases := []struct {
		amount int
		want   string
	}{
		{0, "0"}, {500, "500"}, {1000, "1,000"},
		{1234567, "1,234,567"}, {-2500, "-2,500"},
	}
	for _, tc := range cases {
		if got := formatCoins(tc.amount); got != tc.want {
			t.Errorf("formatCoins(%d): got %q, want %q", tc.amount, got, tc.want)
		}
	}
}

func TestHasServantBeds(t *testing.T) {
	save := defaultHouse()
	if hasServantBeds(save) {
		t.Error("hasServantBeds(default): got true, want false")
	}
	room := SetRoomAt(save, 1, 3, 4, "BEDROOM", 0)
	room.SetFurniture("DOUBLE_BED", "OAK_DOUBLE_BED")
	if hasServantBeds(save) {
		t.Error("hasServantBeds(one bed): got true, want false")
	}
	room2 := SetRoomAt(save, 1, 3, 5, "BEDROOM", 0)
	room2.SetFurniture("SINGLE_BED", "OAK_SINGLE_BED")
	if !hasServantBeds(save) {
		t.Error("hasServantBeds(two beds): got false, want true")
	}
}

// TestHasServantBedsUsesBuildableKeys pins the keys(r) contract
// (Servants.Construction.js:65: Object.values of room.furniture):
// the bed test reads BUILDABLE keys, not hotspot keys. A bed on a
// hotspot whose own name does not end in _BED must still count.
func TestHasServantBedsUsesBuildableKeys(t *testing.T) {
	save := defaultHouse()
	room := SetRoomAt(save, 1, 3, 4, "BEDROOM", 0)
	room.SetFurniture("BED", "OAK_DOUBLE_BED")
	room2 := SetRoomAt(save, 1, 3, 5, "BEDROOM", 0)
	room2.SetFurniture("BED", "TEAK_BED")
	if !hasServantBeds(save) {
		t.Error("hasServantBeds(hotspot BED): got false, want true")
	}
	if !houseHasFurniture(save, func(k string) bool { return k == "OAK_DOUBLE_BED" }) {
		t.Error("houseHasFurniture(OAK_DOUBLE_BED): got false, want true")
	}
	if houseHasFurniture(save, func(k string) bool { return k == "BED" }) {
		t.Error("houseHasFurniture(BED hotspot): got true, want false")
	}
}

func TestServantDefFor(t *testing.T) {
	tables, _ := loadRealTables(t)
	save := map[string]any{"servant": map[string]any{"id": 221}}
	def := servantDefFor(tables, save)
	if def == nil {
		t.Fatal("servantDefFor(221): nil")
	}
	if def.Level != 20 || def.Wage != 500 {
		t.Errorf("servantDefFor(221): level %d wage %d, want 20/500", def.Level, def.Wage)
	}
	if got := servantDefFor(tables, map[string]any{"servant": map[string]any{"id": 999999}}); got != nil {
		t.Errorf("servantDefFor(unknown): got %+v, want nil", got)
	}
	if got := servantDefFor(tables, nil); got != nil {
		t.Errorf("servantDefFor(nil save): got %+v, want nil", got)
	}
}

func TestHireServantGate(t *testing.T) {
	tables := setupServantTables(t)
	def := dogsbodyDef(t, tables)

	t.Run("LevelTooLow", func(t *testing.T) {
		p := servantTestPlayer(t, tables, 1)
		if got := plugin.hireServantGate(p, def); got != hireLevelTooLow {
			t.Errorf("gate at level 1: got %v, want hireLevelTooLow", got)
		}
	})
	t.Run("NoBedroom", func(t *testing.T) {
		p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
		p.SetItemDefinitions(testItemDefs{})
		p.Skills().SetMaxLevels(game.SkillConstruction, 99, false)
		p.Inventory().Adds(tables.CoinsID, 100000)
		houseSaveFor(p)["owned"] = true
		if got := plugin.hireServantGate(p, def); got != hireNoBedroom {
			t.Errorf("gate without beds: got %v, want hireNoBedroom", got)
		}
	})
	t.Run("CannotPay", func(t *testing.T) {
		p := servantTestPlayer(t, tables, 99)
		p.Inventory().Delete(tables.CoinsID, 100000)
		if got := plugin.hireServantGate(p, def); got != hireCannotPay {
			t.Errorf("gate without coins: got %v, want hireCannotPay", got)
		}
	})
	t.Run("OK", func(t *testing.T) {
		p := servantTestPlayer(t, tables, 99)
		if got := plugin.hireServantGate(p, def); got != hireOK {
			t.Errorf("gate ready: got %v, want hireOK", got)
		}
	})
	t.Run("AlreadyHired", func(t *testing.T) {
		p := servantTestPlayer(t, tables, 99)
		if !plugin.hireServant(p, def) {
			t.Fatal("hireServant: false")
		}
		if got := plugin.hireServantGate(p, def); got != hireAlreadyHired {
			t.Errorf("gate after hire: got %v, want hireAlreadyHired", got)
		}
	})
}

func TestHireAndFireServant(t *testing.T) {
	tables := setupServantTables(t)
	def := dogsbodyDef(t, tables)
	p := servantTestPlayer(t, tables, 99)
	coinsBefore := p.Inventory().GetAmount(tables.CoinsID)
	if !plugin.hireServant(p, def) {
		t.Fatal("hireServant: false")
	}
	if got := p.Inventory().GetAmount(tables.CoinsID); got != coinsBefore-def.Wage {
		t.Errorf("coins after hire: got %d, want %d", got, coinsBefore-def.Wage)
	}
	save := houseSaveFor(p)
	if got := servantDefFor(tables, save); got == nil || got.NPCID != def.NPCID {
		t.Errorf("hired servant: got %+v, want NPCID %d", got, def.NPCID)
	}
	if got := servantPayLeft(servantState(save)); got != ServantFullPay {
		t.Errorf("pay after hire: got %d, want %d", got, ServantFullPay)
	}
	if !plugin.fireServant(p) {
		t.Fatal("fireServant: false")
	}
	if got := servantDefFor(tables, save); got != nil {
		t.Errorf("servant after fire: got %+v, want nil", got)
	}
	if plugin.fireServant(p) {
		t.Error("fireServant twice: got true, want false")
	}
}

func TestPayServantFromInventory(t *testing.T) {
	tables := setupServantTables(t)
	def := dogsbodyDef(t, tables)
	p := servantTestPlayer(t, tables, 99)
	if !plugin.hireServant(p, def) {
		t.Fatal("hireServant: false")
	}
	save := houseSaveFor(p)
	servantState(save)["pay"] = 0
	coinsBefore := p.Inventory().GetAmount(tables.CoinsID)
	if !plugin.payServant(p) {
		t.Fatal("payServant: false")
	}
	if got := servantPayLeft(servantState(save)); got != ServantFullPay {
		t.Errorf("pay after payServant: got %d, want %d", got, ServantFullPay)
	}
	if got := p.Inventory().GetAmount(tables.CoinsID); got != coinsBefore-def.Wage {
		t.Errorf("coins after pay: got %d, want %d", got, coinsBefore-def.Wage)
	}
	// No pay left and no coins: unpaid.
	servantState(save)["pay"] = 0
	p.Inventory().Delete(tables.CoinsID, p.Inventory().GetAmount(tables.CoinsID))
	if plugin.payServant(p) {
		t.Error("payServant broke: got true, want false")
	}
}

func TestPayServantFromMoneyBag(t *testing.T) {
	tables := setupServantTables(t)
	def := dogsbodyDef(t, tables)
	p := servantTestPlayer(t, tables, 99)
	if !plugin.hireServant(p, def) {
		t.Fatal("hireServant: false")
	}
	save := houseSaveFor(p)
	// A money bag in the house, holding the wage, and no
	// coins in the inventory.
	room := SetRoomAt(save, 1, 2, 4, "PARLOUR", 0)
	room.SetFurniture("SERVANTS_MONEYBAG", "SERVANTS_MONEYBAG")
	save["servantMoney"] = 5000
	servantState(save)["pay"] = 0
	p.Inventory().Delete(tables.CoinsID, p.Inventory().GetAmount(tables.CoinsID))
	if !plugin.payServant(p) {
		t.Fatal("payServant from money bag: false")
	}
	if got := servantMoney(save); got != 5000-def.Wage {
		t.Errorf("money bag after pay: got %d, want %d", got, 5000-def.Wage)
	}
	if got := servantPayLeft(servantState(save)); got != ServantFullPay {
		t.Errorf("pay after money-bag pay: got %d, want %d", got, ServantFullPay)
	}
}

// hiredAtHome hires the dogsbody, enters the house, and
// returns the player and house.
func hiredAtHome(t *testing.T, tables *Tables) (*game.Player, *House) {
	t.Helper()
	def := dogsbodyDef(t, tables)
	p := servantTestPlayer(t, tables, 99)
	if !plugin.hireServant(p, def) {
		t.Fatal("hireServant: false")
	}
	save := houseSaveFor(p)
	house := &House{Save: save, Owner: p}
	setActiveHouse(p, house)
	plugin.EnterServantHouse(p, house)
	if plugin.ownerContext(p) == nil {
		t.Fatal("ownerContext: nil after entering the house")
	}
	return p, house
}

func TestStartServantTaskFetch(t *testing.T) {
	tables := setupServantTables(t)
	p, _ := hiredAtHome(t, tables)
	if len(servantFetchIDs) == 0 {
		t.Fatal("servantFetchIDs empty after resolveServantIDs")
	}
	plankID := servantFetchIDs[0]
	p.Bank(0).Adds(plankID, 10)
	before := p.Bank(0).GetAmount(plankID)
	if !plugin.startServantTask(p, ServantTask{Kind: "fetch", ItemID: plankID, Amount: 5}) {
		t.Fatal("startServantTask(fetch): false")
	}
	save := houseSaveFor(p)
	cargo := servantCargo(servantState(save))
	if cargo == nil {
		t.Fatal("cargo: nil after fetch start")
	}
	if got := numInt(cargo["amount"]); got != 5 {
		t.Errorf("cargo amount: got %d, want 5", got)
	}
	if got := numInt(cargo["itemId"]); got != plankID {
		t.Errorf("cargo item: got %d, want %d", got, plankID)
	}
	if got := p.Bank(0).GetAmount(plankID); got != before-5 {
		t.Errorf("bank after fetch: got %d, want %d", got, before-5)
	}
	if got := servantPayLeft(servantState(save)); got != ServantFullPay-2 {
		t.Errorf("pay after errand: got %d, want %d", got, ServantFullPay-2)
	}
	// A second errand cannot start while cargo is out.
	if plugin.startServantTask(p, ServantTask{Kind: "fetch", ItemID: plankID, Amount: 1}) {
		t.Error("second errand with cargo out: got true, want false")
	}
}

func TestStartServantTaskValidation(t *testing.T) {
	tables := setupServantTables(t)
	p, _ := hiredAtHome(t, tables)
	plankID := servantFetchIDs[0]
	p.Bank(0).Adds(plankID, 10)

	t.Run("FetchNonMaterial", func(t *testing.T) {
		// Coins are not a fetch material.
		if plugin.startServantTask(p, ServantTask{Kind: "fetch", ItemID: tables.CoinsID, Amount: 5}) {
			t.Error("fetch of coins: got true, want false")
		}
	})
	t.Run("SawmillBelowLevel", func(t *testing.T) {
		// The dogsbody is level 20; sawmill runs need 30.
		logID := 1511
		p.Inventory().Adds(logID, 5)
		if plugin.startServantTask(p, ServantTask{Kind: "sawmill", ItemID: logID, Amount: 1}) {
			t.Error("sawmill at level 20: got true, want false")
		}
	})
	t.Run("ZeroAmount", func(t *testing.T) {
		if plugin.startServantTask(p, ServantTask{Kind: "fetch", ItemID: plankID, Amount: 0}) {
			t.Error("zero-amount errand: got true, want false")
		}
	})
}
