package charterships

import (
	"osrs-go-server/internal/cache"
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/session"
)

type fakeSender struct {
	open       bool
	varbit     map[int]int
	varp       map[int]int
	varbits    [][2]int
	interfaces []int
	mounts     [][3]int
	closes     []int
	removals   int
	flags      [][4]int
	scripts    []int
	jingles    []int
	messages   []string
	occupied   bool
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbit: map[int]int{}, varp: map[int]int{}}
}
func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(id, value int)            { s.varp[id] = value }
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) GetVarbit(id int) int              { return s.varbit[id] }
func (s *fakeSender) GetVarp(id int) int                { return s.varp[id] }
func (s *fakeSender) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, [2]int{id, value})
	s.varbit[id] = value
}
func (s *fakeSender) SendInterface(id int) { s.interfaces = append(s.interfaces, id) }
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
}
func (s *fakeSender) CloseSubInterface(target int) { s.closes = append(s.closes, target) }
func (s *fakeSender) SendInterfaceRemoval()        { s.removals++ }
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}
func (s *fakeSender) SendJingle(id, delay int) { s.jingles = append(s.jingles, id) }
func (s *fakeSender) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSender) GetSubInterfaceAt(int) (*session.SubInterfaceMount, bool) {
	return nil, s.occupied
}

// fixtureDefs marks coins stackable.
type fixtureDefs struct{}

func (fixtureDefs) IsStackable(id int) bool            { return id == coinsID }
func (fixtureDefs) IsNoted(int) bool                   { return false }
func (fixtureDefs) WeightGrams(int) int                { return 0 }
func (fixtureDefs) EquipmentSlot(int) int              { return -1 }
func (fixtureDefs) IsDoubleHanded(int) bool            { return false }
func (fixtureDefs) Requirements(int) []int             { return nil }
func (fixtureDefs) CombatRequirement(int) int          { return 0 }
func (fixtureDefs) IsTradeable(int) bool               { return true }
func (fixtureDefs) IsSellable(int) bool                { return true }
func (fixtureDefs) IsDropable(int) bool                { return true }
func (fixtureDefs) UnNote(id int) int                  { return id }
func (fixtureDefs) PlaceholderID(int) int              { return -1 }
func (fixtureDefs) DeathComponents(int) []int          { return nil }
func (fixtureDefs) StandAnim(int) int                  { return -1 }
func (fixtureDefs) WalkAnim(int) int                   { return -1 }
func (fixtureDefs) RunAnim(int) int                    { return -1 }
func (fixtureDefs) InventoryActions(int) []string      { return nil }
func (fixtureDefs) GroundActions(int) []string         { return nil }
func (fixtureDefs) ShiftClickIndex(int) int            { return -1 }
func (fixtureDefs) ItemName(int) string                { return "" }
func (fixtureDefs) ItemExamine(int) string             { return "" }
func (fixtureDefs) ItemValue(int) int                  { return 0 }
func (fixtureDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (fixtureDefs) ItemHasGrandExchangeValue(int) bool { return false }
func (fixtureDefs) ItemGrandExchangeValue(int) int     { return 0 }
func (fixtureDefs) ItemHighAlchValue(int) int          { return 0 }
func (fixtureDefs) ItemHasHighAlchValue(int) bool      { return false }
func (fixtureDefs) ItemLowAlchValue(int) int           { return 0 }
func (fixtureDefs) ItemHasLowAlchValue(int) bool       { return false }
func (fixtureDefs) ItemBonuses(int) []float64          { return nil }
func (fixtureDefs) WeaponAttackSpeed(int) int          { return 0 }
func (fixtureDefs) WeaponAttackRange(int) int          { return 1 }
func (fixtureDefs) WeaponInterfaceName(int) string     { return "" }
func (fixtureDefs) WeaponAttackAnim(int, string) int   { return -1 }
func (fixtureDefs) WeaponBlockAnim(int) int            { return 424 }

const (
	vbPrevious = 101
	vbConfirm  = 102
	vbSailing  = 103
	vbMinimap  = 104
	vbBusy     = 105
	vpFever    = 201
	vpPriest   = 202
	vpDragon   = 203
	mapGroup   = 700
	sideGroup  = 701
	markersUID = (700 << 16) | 5
	listUID    = (701 << 16) | 5
	rumID      = 431
)

var (
	sarimDeck   = game.Location{X: 3038, Y: 3234, Z: 1}
	brimDeck    = game.Location{X: 2760, Y: 3238, Z: 1}
	mosDeck     = game.Location{X: 3671, Y: 2959, Z: 1}
	crandorDeck = game.Location{X: 2855, Y: 3238, Z: 1}
)

func testRows() []*destination {
	return []*destination{
		{index: 0, slug: "portsarim", id: 1, name: "Port Sarim", inlineName: "Port Sarim", deck: &sarimDeck,
			zoneLow: game.Location{X: 3020, Y: 3200}, zoneHigh: game.Location{X: 3060, Y: 3260}, hasZone: true},
		{index: 1, slug: "brimhaven", id: 2, name: "Brimhaven", inlineName: "Brimhaven", deck: &brimDeck,
			zoneLow: game.Location{X: 2740, Y: 3200}, zoneHigh: game.Location{X: 2780, Y: 3260}, hasZone: true},
		{index: 2, slug: "mosleharmless", id: 3, name: "Mos Le'Harmless", inlineName: "Mos Le'Harmless", deck: &mosDeck,
			zoneLow: game.Location{X: 3650, Y: 2930}, zoneHigh: game.Location{X: 3690, Y: 2980}, hasZone: true},
		{index: 3, slug: "crandor", id: 4, name: "Crandor", inlineName: "Crandor", deck: &crandorDeck},
		{index: 4, slug: "tempestus", id: 5, name: "Tempestus", inlineName: "Tempestus", deck: &brimDeck},
	}
}

type harness struct {
	p        *game.Player
	s        *fakeSender
	tm       *game.TaskManager
	prompts  []promptRecord
	questOK  bool
	cycleNow int64
	events   []string
	arrived  map[string]any
}

type promptRecord struct {
	title string
	pairs []any
}

func (h *harness) choose(label string) {
	last := h.prompts[len(h.prompts)-1]
	for i := 0; i+1 < len(last.pairs); i += 2 {
		if last.pairs[i] == label {
			last.pairs[i+1].(func())()
			return
		}
	}
	panic("no prompt option " + label)
}

func (h *harness) tickTasks(n int) {
	for i := 0; i < n; i++ {
		h.tm.Process(h.cycleNow)
		h.cycleNow++
	}
}

func setup(t *testing.T) *harness {
	t.Helper()
	h := &harness{cycleNow: 100, tm: game.NewTaskManager()}
	cacheMu.Lock()
	rowsCache, rowsSet = testRows(), true
	cacheMu.Unlock()
	testIDs = map[string]int{
		"varbit:" + previousDestVarbit:   vbPrevious,
		"varbit:" + confirmWarningVarbit: vbConfirm,
		"varbit:" + sailingContentVarbit: vbSailing,
		"varbit:" + minimapStateVarbit:   vbMinimap,
		"varbit:" + busyVarbit:           vbBusy,
		"varp:fever_quest":               vpFever,
		"varp:priestperil":               vpPriest,
		"varp:dragonquest":               vpDragon,
		"interface:" + mapInterfaceName:  mapGroup,
		"interface:" + sideInterface:     sideGroup,
		"component:" + mapMarkersName:    markersUID,
		"component:" + sideListName:      listUID,
		"obj:karamja_rum":                rumID,
	}
	promptFn = func(p *game.Player, title string, pairs ...any) bool {
		h.prompts = append(h.prompts, promptRecord{title, pairs})
		return true
	}
	scheduleFn = func(task *game.Task) { h.tm.Schedule(task) }
	cycleFn = func() int64 { return h.cycleNow }
	emitFn = func(name string, payload any) {
		h.events = append(h.events, name)
		if name == "charter-ships:arrived" {
			h.arrived, _ = payload.(map[string]any)
		}
		if req, ok := payload.(*game.QuestStateRequest); ok {
			req.Complete = h.questOK
		}
		if req, ok := payload.(*game.StartNamedRequest); ok && req.Select != nil {
			steps := []definition.DialogueStep{
				{Type: "condition", Text: "If the player has Karamja rum:", Steps: []definition.DialogueStep{{NPCText: "No rum!", HasNPC: true}}},
				{Type: "condition", Text: "Crandor is too dangerous", Steps: []definition.DialogueStep{{NPCText: "No.", HasNPC: true}}},
			}
			if len(req.Select(steps)) > 0 {
				req.Handled = true
			}
		}
	}
	t.Cleanup(func() {
		promptFn, scheduleFn, cycleFn, emitFn, testIDs = nil, nil, nil, nil, nil
		cacheMu.Lock()
		rowsCache, rowsSet = nil, false
		cacheMu.Unlock()
		stateMu.Lock()
		voyages, traderOf, reasked = map[*game.Player]*voyage{}, map[*game.Player]*traderRef{}, map[*game.Player]int64{}
		stateMu.Unlock()
	})
	h.p = game.NewPlayer("sailor", game.Location{X: 3038, Y: 3234, Z: 0})
	h.s = newFakeSender()
	h.p.Session = h.s
	h.p.SetItemDefinitions(fixtureDefs{})
	h.p.SetRegistered(true)
	return h
}

func (h *harness) giveCoins(n int) { h.p.Inventory().SetItem(0, game.NewItem(coinsID, n)) }

func TestFareDiscounts(t *testing.T) {
	h := setup(t)
	rows := destinations()
	sarim, brim, mos := rows[0], rows[1], rows[2]
	if fare, ok := fareFor(h.p, sarim, brim); !ok || fare != 1600 {
		t.Fatalf("sarim->brim = %d %v, want 1600", fare, ok)
	}
	h.p.Equipment().SetItem(game.RingSlot, game.NewItem(ringOfCharosAID, 1))
	if fare, _ := fareFor(h.p, sarim, brim); fare != 800 {
		t.Fatalf("charos fare = %d, want 800", fare)
	}
	h.questOK = true
	if fare, _ := fareFor(h.p, sarim, brim); fare != 400 {
		t.Fatalf("charos+cabin fare = %d, want 400", fare)
	}
	// Mos Le'Harmless fares already include Cabin Fever: only charos halves.
	base, _ := fareBetween("Port Sarim", "Mos Le'Harmless")
	if fare, _ := fareFor(h.p, sarim, mos); fare != base/2 {
		t.Fatalf("mos fare = %d, want %d (charos only)", fare, base/2)
	}
	if _, ok := fareFor(h.p, sarim, sarim); ok {
		t.Fatal("same-port fare should not exist")
	}
}

func TestAvailabilityRules(t *testing.T) {
	h := setup(t)
	rows := destinations()
	sarim, mos, crandor, tempestus := rows[0], rows[2], rows[3], rows[4]
	if available(h.p, sarim, mos) {
		t.Fatal("Mos Le'Harmless open without quest varps")
	}
	h.s.varp[vpFever], h.s.varp[vpPriest] = 140, 61
	if !available(h.p, sarim, mos) {
		t.Fatal("Mos Le'Harmless closed with quest varps met")
	}
	if available(h.p, sarim, tempestus) {
		t.Fatal("Tempestus never offered")
	}
	if available(h.p, sarim, crandor) {
		t.Fatal("Crandor open outside Dragon Slayer")
	}
	h.s.varp[vpDragon] = 5
	if !available(h.p, sarim, crandor) {
		t.Fatal("Crandor closed during Dragon Slayer")
	}
	h.s.varp[vpDragon] = 10
	if available(h.p, sarim, crandor) {
		t.Fatal("Crandor open after Dragon Slayer")
	}
}

func TestOpenMapAndSail(t *testing.T) {
	h := setup(t)
	h.giveCoins(5000)
	if !charter(&plugins.NpcInteractionEvent{Player: h.p, DefinitionName: "Trader Stan", NpcID: 1}) {
		t.Fatal("charter not handled")
	}
	if len(h.s.interfaces) != 1 || h.s.interfaces[0] != mapGroup {
		t.Fatalf("interfaces = %v", h.s.interfaces)
	}
	if len(h.s.mounts) != 1 || h.s.mounts[0] != [3]int{sideModal, sideGroup, sideModalType} {
		t.Fatalf("mounts = %v", h.s.mounts)
	}
	if len(h.s.flags) != 2 || h.s.flags[0][2] != 9 || h.s.flags[0][3] != op1Flags {
		t.Fatalf("flags = %v", h.s.flags)
	}
	h.p.SetInterfaceId(mapGroup)
	h.tickTasks(1)
	if h.s.varbit[vbBusy] != 1 {
		t.Fatal("busy not set after map open tick")
	}
	// Pick Brimhaven (row 1) on the list: slot 2.
	chooseOnMap(&plugins.InterfaceActionClickEvent{Player: h.p, ButtonID: listUID, Slot: 2, HasSlot: true})
	if len(h.prompts) != 1 || h.prompts[0].title != "Sail to Brimhaven for 1,600 coins?" {
		t.Fatalf("prompts = %+v", h.prompts)
	}
	h.choose("Yes.")
	if got := h.p.Inventory().GetAmount(coinsID); got != 3400 {
		t.Fatalf("coins = %d, want 3400", got)
	}
	if len(h.s.jingles) != 1 || h.s.jingles[0] != sailJingle {
		t.Fatalf("jingles = %v", h.s.jingles)
	}
	if h.p.GetAttribute(previousDestAttr) != 2 || h.s.varbit[vbPrevious] != 2 {
		t.Fatal("previous destination not set")
	}
	h.tickTasks(1)
	if h.s.varbit[vbMinimap] != minimapOff {
		t.Fatal("minimap not off at tick 1")
	}
	h.tickTasks(2)
	if h.p.Location() != brimDeck {
		t.Fatalf("landed at %v, want %v", h.p.Location(), brimDeck)
	}
	h.tickTasks(1)
	if h.s.varbit[vbMinimap] != 0 || h.s.varbit[vbBusy] != 0 {
		t.Fatal("minimap/busy not restored at tick 4")
	}
	h.tickTasks(2)
	if voyageOf(h.p) != nil {
		t.Fatal("voyage not cleared at tick 6")
	}
	joined := strings.Join(h.events, ",")
	if !strings.Contains(joined, "charter-ships:arrived") {
		t.Fatalf("events = %v", h.events)
	}
	// Phase 211: from/to are slug strings the diary can
	// read, not destination structs with unexported slug.
	if h.arrived["from"] != "portsarim" || h.arrived["to"] != "brimhaven" {
		t.Fatalf("arrived payload = %v", h.arrived)
	}
}

func TestInsufficientCoins(t *testing.T) {
	h := setup(t)
	h.giveCoins(100)
	rows := destinations()
	if !choose(h.p, rows[1]) {
		t.Fatal("choose failed")
	}
	if len(h.prompts) != 1 || h.prompts[0].title != "Sailing to Brimhaven costs 1,600 coins." {
		t.Fatalf("prompts = %+v", h.prompts)
	}
	if len(h.prompts[0].pairs) != 4 {
		t.Fatalf("short-fare prompt options = %d, want 2", len(h.prompts[0].pairs)/2)
	}
	h.choose("Cancel")
	if h.s.varbit[vbBusy] != 0 || voyageOf(h.p) != nil {
		t.Fatal("cancel left state")
	}
}

func TestFareChangeReask(t *testing.T) {
	h := setup(t)
	h.giveCoins(5000)
	h.p.Equipment().SetItem(game.RingSlot, game.NewItem(ringOfCharosAID, 1))
	rows := destinations()
	choose(h.p, rows[1]) // half fare 800
	if h.prompts[0].title != "Sail to Brimhaven for 800 coins?" {
		t.Fatalf("prompt = %q", h.prompts[0].title)
	}
	h.p.Equipment().SetItem(game.RingSlot, game.Item{})
	h.choose("Yes, and don't ask again.")
	if len(h.prompts) != 2 || h.prompts[1].title != "Sail to Brimhaven for 1,600 coins?" {
		t.Fatalf("reask prompts = %+v", h.prompts)
	}
	if skipConfirmation(h.p) {
		t.Fatal("skip set by stale answer")
	}
	// Same-tick answer ignored (re-asked), next tick sails.
	h.choose("Yes.")
	if voyageOf(h.p) != nil {
		t.Fatal("same-tick answer sailed")
	}
	h.cycleNow++
	h.choose("Yes.")
	if voyageOf(h.p) == nil {
		t.Fatal("later-tick answer did not sail")
	}
	if got := h.p.Inventory().GetAmount(coinsID); got != 3400 {
		t.Fatalf("coins = %d, want 3400", got)
	}
}

func TestSkipConfirmationAndCharterTo(t *testing.T) {
	h := setup(t)
	h.giveCoins(10000)
	setSkipConfirmation(h.p, true)
	rows := destinations()
	choose(h.p, rows[1])
	if len(h.prompts) != 0 || voyageOf(h.p) == nil {
		t.Fatal("skip-confirmation did not sail at once")
	}
	h.tickTasks(6)
	// Back at Brimhaven deck zone; Charter-to Port Sarim is previous? No:
	// previous is Brimhaven and player is there -> crew question variant.
	ev := &plugins.NpcInteractionEvent{Player: h.p, DefinitionName: "Trader Crewmember", NpcID: 2,
		ClickType: 5, Actions: []string{"Talk-to", "Trade", "Charter", "", "Charter-to Brimhaven"}}
	emitFn = func(name string, payload any) {
		h.events = append(h.events, name)
		if req, ok := payload.(*game.StartNamedRequest); ok && req.Variant == currentPortVar {
			req.Handled = true
		}
	}
	if !charterToLast(ev) || !ev.Handled {
		t.Fatal("charter-to at current port not handled")
	}
}

func TestCargoRefusalAndCrandor(t *testing.T) {
	h := setup(t)
	h.giveCoins(5000)
	h.p.Inventory().SetItem(1, game.NewItem(rumID, 1))
	if !charter(&plugins.NpcInteractionEvent{Player: h.p, DefinitionName: "Trader Stan", NpcID: 1}) {
		t.Fatal("charter not handled")
	}
	if len(h.s.interfaces) != 0 {
		t.Fatal("map opened despite rum")
	}
	h.p.Inventory().DeleteNumber(rumID, 1)
	h.s.varp[vpDragon] = 5
	rows := destinations()
	if !choose(h.p, rows[3]) {
		t.Fatal("crandor choose failed")
	}
	if voyageOf(h.p) != nil || len(h.prompts) != 0 {
		t.Fatal("crandor sailed/prompted instead of refusal")
	}
}

func TestVoyageInterruptAndDeath(t *testing.T) {
	h := setup(t)
	h.giveCoins(10000)
	setSkipConfirmation(h.p, true)
	rows := destinations()
	choose(h.p, rows[1])
	h.tickTasks(1)
	voyageInterrupted(h.p, game.Location{X: 3200, Y: 3200})
	if voyageOf(h.p) != nil || h.s.varbit[vbMinimap] != 0 {
		t.Fatal("interrupt did not cancel voyage")
	}
	h.tickTasks(6)
	if h.p.Location() == brimDeck {
		t.Fatal("interrupted voyage landed")
	}
}

func TestSetting294AndRestore(t *testing.T) {
	h := setup(t)
	confirmationSettingClicked(map[string]any{"player": h.p, "settingId": 294, "handled": false})
	if !skipConfirmation(h.p) || h.s.varbit[vbConfirm] != 1 {
		t.Fatal("setting 294 did not toggle skip on")
	}
	h.p.SetAttribute(previousDestAttr, float64(2))
	restore(&plugins.PlayerLoginEvent{Player: h.p})
	if h.s.varbit[vbPrevious] != 2 {
		t.Fatal("login restore previous destination failed")
	}
}

func TestMapClosed(t *testing.T) {
	h := setup(t)
	h.s.varbit[vbBusy] = 1
	mapClosed(&game.InterfaceClosedEvent{Player: h.p, InterfaceID: mapGroup})
	if len(h.s.closes) != 1 || h.s.closes[0] != sideModal || h.s.varbit[vbBusy] != 0 {
		t.Fatalf("closes=%v busy=%d", h.s.closes, h.s.varbit[vbBusy])
	}
}

// TestDestinationsRealCache loads chartering_destinations from
// the rev-242 seed cache (skips when absent).
func TestDestinationsRealCache(t *testing.T) {
	const seedCache = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"
	store, err := cache.OpenStore(seedCache)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{Revision: 242}, store)
	if err != nil {
		t.Fatal(err)
	}
	rows := loadDestinations(defs)
	if len(rows) < 20 {
		t.Fatalf("destinations = %d, want >= 20", len(rows))
	}
	var sarim *destination
	for _, row := range rows {
		if row.slug == "portsarim" {
			sarim = row
		}
		if row.name == "" {
			t.Fatalf("row %d (%s) has no name", row.index, row.slug)
		}
	}
	if sarim == nil || sarim.deck == nil || sarim.deck.Z != 1 || !sarim.hasZone {
		t.Fatalf("portsarim row = %+v", sarim)
	}
	cacheMu.Lock()
	rowsCache, rowsSet = rows, true
	cacheMu.Unlock()
	defer func() {
		cacheMu.Lock()
		rowsCache, rowsSet = nil, false
		cacheMu.Unlock()
	}()
	if port := portAt(game.Location{X: 3038, Y: 3234, Z: 0}); port == nil || port.slug != "portsarim" {
		t.Fatalf("portAt Port Sarim dock = %+v", port)
	}
	for _, name := range []string{mapInterfaceName, sideInterface} {
		if _, ok, err := defs.GetInterfaceId(name); err != nil || !ok {
			t.Fatalf("interface %s unresolved: %v %v", name, ok, err)
		}
	}
	for _, name := range []string{mapMarkersName, sideListName} {
		if _, ok, err := defs.GetComponentId(name); err != nil || !ok {
			t.Fatalf("component %s unresolved: %v %v", name, ok, err)
		}
	}
	for _, name := range []string{previousDestVarbit, confirmWarningVarbit, sailingContentVarbit, minimapStateVarbit, busyVarbit} {
		if _, ok, err := defs.GetVarbitId(name); err != nil || !ok {
			t.Fatalf("varbit %s unresolved: %v %v", name, ok, err)
		}
	}
}
