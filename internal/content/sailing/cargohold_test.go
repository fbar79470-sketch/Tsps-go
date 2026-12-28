package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// portTestDefs answers container stackability from the
// loaded tables, as production wiring does.
type portTestDefs struct{ s *shared }

func (d portTestDefs) IsStackable(id int) bool      { return d.s.isStackable(id) }
func (d portTestDefs) IsNoted(id int) bool          { return false }
func (d portTestDefs) WeightGrams(id int) int       { return 0 }
func (d portTestDefs) EquipmentSlot(id int) int     { return -1 }
func (d portTestDefs) IsDoubleHanded(id int) bool   { return false }
func (d portTestDefs) Requirements(id int) []int    { return nil }
func (d portTestDefs) CombatRequirement(id int) int { return 0 }
func (d portTestDefs) IsTradeable(id int) bool      { return false }
func (d portTestDefs) IsSellable(id int) bool       { return false }
func (d portTestDefs) IsDropable(id int) bool       { return false }
func (d portTestDefs) UnNote(id int) int            { return id }
func (d portTestDefs) PlaceholderID(id int) int     { return -1 }

// seedPortRand replaces the package random source with a
// fixed sequence (the last value repeats).
func seedPortRand(t *testing.T, values ...float64) {
	t.Helper()
	previous := mathRandFloat64
	at := 0
	mathRandFloat64 = func() float64 {
		value := values[at]
		if at < len(values)-1 {
			at++
		}
		return value
	}
	t.Cleanup(func() { mathRandFloat64 = previous })
}

// boardTestPlayer gives the player a raft and boards it,
// so the cargo hold can open.
func boardTestPlayer(t *testing.T, s *shared, core *game.Sailing, name string) (*game.Player, *fakeSession, *game.OwnedBoat) {
	t.Helper()
	p, session := newSailingTestPlayer(name)
	p.SetItemDefinitions(portTestDefs{s: s})
	if _, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := core.ActiveBoat(p)
	if boat == nil || core.InstanceAboard(p) == nil {
		t.Fatal("player not aboard after Board")
	}
	return p, session, boat
}

func TestCargoHoldOpenDepositWithdraw(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session, boat := boardTestPlayer(t, s, core, "hauler")

	s.cargoHoldOpen(&plugins.ObjectInteractionEvent{Player: p})
	if p.GetInterfaceId() != cargoHoldGroup {
		t.Fatalf("interface = %d, want %d", p.GetInterfaceId(), cargoHoldGroup)
	}
	foundHold, foundSide := false, false
	for _, sub := range session.subs {
		if sub.group == cargoHoldGroup {
			foundHold = true
		}
		if sub.group == cargoSideGroup {
			foundSide = true
		}
	}
	if !foundHold || !foundSide {
		t.Fatalf("subs = %+v, want hold and side mounts", session.subs)
	}
	if session.varps[varpCargoInventory] != inventoryIDOf(boat) {
		t.Fatalf("cargo inventory varp = %d, want %d", session.varps[varpCargoInventory], inventoryIDOf(boat))
	}
	if len(session.invs) == 0 || session.invs[len(session.invs)-1].id != sentInventoryIDOf(boat) {
		t.Fatalf("cargo inventories = %+v", session.invs)
	}

	// Deposit a stackable supply and withdraw by op
	// amounts.
	supply := 31971
	if !s.isStackable(supply) || s.categoryOf(supply) != "supplies" {
		t.Fatalf("supply item 31971: stackable=%v category=%q, want stackable supplies", s.isStackable(supply), s.categoryOf(supply))
	}
	p.Inventory().Adds(supply, 100)
	coinSlot := p.Inventory().GetSlotForItemID(supply)
	s.cargoDeposit(p, coinSlot, supply, 40)
	if got := countIn(boat, supply); got != 40 {
		t.Fatalf("hold supply = %d, want 40", got)
	}
	if got := p.Inventory().GetAmount(supply); got != 60 {
		t.Fatalf("inventory supply = %d, want 60", got)
	}
	// Op 3 withdraws 5.
	holdSlot := -1
	for i, entry := range boat.Cargo {
		if entry != nil && entry.ID == supply {
			holdSlot = i
		}
	}
	s.cargoItemOp(p, 3, holdSlot, supply, true)
	if got := p.Inventory().GetAmount(supply); got != 65 {
		t.Fatalf("inventory coins after op3 = %d, want 65", got)
	}
	// Quantity mode 5 via its button, then op 1 withdraws 5.
	s.cargoClickHold(&plugins.InterfaceActionClickEvent{Player: p, GroupID: cargoHoldGroup, ChildID: 21, Action: 1})
	if session.varbits[varbitCargoQuantity] != 1 {
		t.Fatalf("quantity varbit = %d, want 1", session.varbits[varbitCargoQuantity])
	}
	s.cargoItemOp(p, 1, holdSlot, supply, true)
	if got := p.Inventory().GetAmount(supply); got != 70 {
		t.Fatalf("inventory coins after mode-5 op1 = %d, want 70", got)
	}
	// X prompts: op 5 arms the entered-amount action.
	s.cargoItemOp(p, 5, holdSlot, supply, true)
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("op 5 did not arm an amount action")
	}
	action.Execute(10)
	if got := p.Inventory().GetAmount(supply); got != 80 {
		t.Fatalf("inventory coins after X=10 = %d, want 80", got)
	}
	// Examine answers with the item's examine or name.
	s.cargoItemOp(p, 10, holdSlot, supply, true)
	if len(session.messages) == 0 {
		t.Fatal("examine sent no message")
	}
}

func TestCargoHoldDepositAllAndRefusals(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session, boat := boardTestPlayer(t, s, core, "storer")
	s.cargoHoldOpen(&plugins.ObjectInteractionEvent{Player: p})

	shrimps := 0 // a non-stackable fish-category item
	for _, id := range s.tables.Cargo.Categories["fish"].ItemIDs {
		if s.categoryOf(id) == "fish" && !s.isStackable(id) {
			shrimps = id
			break
		}
	}
	if shrimps == 0 {
		t.Skip("no non-stackable fish item")
	}
	p.Inventory().Adds(shrimps, 3)
	p.Inventory().Adds(4151, 1) // Abyssal whip: not storable
	s.cargoDepositAll(p, "")
	if got := countIn(boat, shrimps); got != 3 {
		t.Fatalf("hold shrimps = %d, want 3", got)
	}
	if got := p.Inventory().GetAmount(4151); got != 1 {
		t.Fatalf("whip left the inventory: %d", got)
	}
	// Depositing the whip by hand is refused.
	whipSlot := p.Inventory().GetSlotForItemID(4151)
	s.cargoDeposit(p, whipSlot, 4151, 1)
	found := false
	for _, message := range session.messages {
		if message == cargoCannotStore {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the cannot-store line", session.messages)
	}
	// A full hold refuses more.
	capacity := s.capacityOf(boat)
	boat.Cargo = make([]*game.CargoSlot, capacity)
	for i := range boat.Cargo {
		boat.Cargo[i] = &game.CargoSlot{ID: shrimps, Amount: 1}
	}
	p.Inventory().Adds(shrimps, 1)
	s.cargoDeposit(p, p.Inventory().GetSlotForItemID(shrimps), shrimps, 1)
	found = false
	for _, message := range session.messages {
		if message == "Your cargo hold is full." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the full line", session.messages)
	}
}

func TestCargoHoldTools(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session, _ := boardTestPlayer(t, s, core, "tooler")
	s.cargoHoldOpen(&plugins.ObjectInteractionEvent{Player: p})

	spyglass := 31803
	p.Inventory().Adds(spyglass, 1)
	s.cargoDeposit(p, p.Inventory().GetSlotForItemID(spyglass), spyglass, 1)
	if !cargoToolsContains(p, 1) {
		t.Fatal("spyglass not in the tools compartment")
	}
	if p.Inventory().Contains(spyglass) {
		t.Fatal("spyglass still in inventory after storing")
	}
	// A second spyglass is refused.
	p.Inventory().Adds(spyglass, 1)
	s.cargoDeposit(p, p.Inventory().GetSlotForItemID(spyglass), spyglass, 1)
	found := false
	for _, message := range session.messages {
		if message == "You already have a spyglass in your tools compartment." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the already-have line", session.messages)
	}
	// Taking it back collects it (the inventory copy blocks
	// nothing: the spyglass has no refuseIfHeld).
	p.Inventory().DeleteNumber(spyglass, 1)
	s.cargoTakeTool(p, 1)
	if cargoToolsContains(p, 1) || !p.Inventory().Contains(spyglass) {
		t.Fatal("spyglass not collected back")
	}
	found = false
	for _, message := range session.messages {
		if message == "You collect a spyglass from the tools compartment." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the collect line", session.messages)
	}

	// Diving gear stores part by part.
	helmet, apparatus := 7534, 7535
	p.Inventory().Adds(helmet, 1)
	s.cargoDeposit(p, p.Inventory().GetSlotForItemID(helmet), helmet, 1)
	if !cargoToolsContains(p, 4) {
		t.Fatal("diving gear slot not marked stored")
	}
	if parts := s.cargoStoredToolParts(p, s.toolAt(4)); len(parts) != 1 || parts[0] != helmet {
		t.Fatalf("stored parts = %v, want just the helmet", parts)
	}
	s.cargoTakeTool(p, 4)
	if !p.Inventory().Contains(helmet) || p.Inventory().Contains(apparatus) {
		t.Fatal("taking diving gear back gave the wrong parts")
	}

	// The crowbar refuses while one is held.
	crowbar := 31807
	p.Inventory().Adds(crowbar, 1)
	s.cargoDeposit(p, p.Inventory().GetSlotForItemID(crowbar), crowbar, 1)
	p.Inventory().Adds(crowbar, 1)
	s.cargoTakeTool(p, 3)
	found = false
	for _, message := range session.messages {
		if message == "You already have a crowbar in your inventory." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the crowbar refusal", session.messages)
	}
	if !cargoToolsContains(p, 3) {
		t.Fatal("crowbar left the compartment despite the refusal")
	}
}

func TestCargoHoldCrateFlow(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session, boat := boardTestPlayer(t, s, core, "courier")
	task := s.portTaskByID(1) // Pandemonium platebody delivery
	if task == nil || task.Crate == 0 {
		t.Fatal("task 1 missing")
	}
	held := s.portSlots(p)
	held[0] = &portTaskSlot{ID: task.ID, Taken: 1}
	s.portWriteSlots(p, held)
	if s.storeCargo(boat, task.Crate, 1) != 1 {
		t.Fatal("crate did not store")
	}
	s.cargoHoldOpen(&plugins.ObjectInteractionEvent{Player: p})
	slot := -1
	for i, entry := range boat.Cargo {
		if entry != nil && entry.ID == task.Crate {
			slot = i
		}
	}
	s.cargoItemOp(p, 1, slot, task.Crate, true)
	if crate, ok := s.portHeldCrate(p); !ok || crate != task.Crate {
		t.Fatalf("held crate = %d/%v, want %d", crate, ok, task.Crate)
	}
	if session.varbits[varbitPortCarryingCargo] != 1 || session.varbits[varbitPortLastCargoTaken] != 1 {
		t.Fatalf("carrying varbits = %d/%d", session.varbits[varbitPortCarryingCargo], session.varbits[varbitPortLastCargoTaken])
	}
	if session.removals == 0 {
		t.Fatal("withdrawing a crate did not close the hold")
	}
	// Deposit-held puts it back, with the delayed line.
	s.cargoHoldDepositHeld(&plugins.ObjectInteractionEvent{Player: p})
	if _, ok := s.portHeldCrate(p); ok {
		t.Fatal("crate still held after Deposit-held")
	}
	if got := countIn(boat, task.Crate); got != 1 {
		t.Fatalf("hold crates = %d, want 1", got)
	}
	s.tasks.Process(1)
	found := false
	for _, message := range session.messages {
		if message == "You deposit some cargo into the cargo hold." {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v, want the deposit line", session.messages)
	}
}
