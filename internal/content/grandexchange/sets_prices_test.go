package grandexchange

// Tests for Sets + Prices, mirroring upstream
// tests/grand-exchange-sets.test.cjs and
// grand-exchange-prices.test.cjs where they cover the
// units (open flags, pack/unpack incl. noted and stackable
// variants, preset refusal, contents message, can-pack
// veto, price lists at guide prices, examine, display
// toggle). Recipes are fixture enums behind enumValuesFn;
// the guide price is id*10, as in the upstream prices
// harness.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Fixture items: set 1000 (note 1001) of pieces
// 1002/1003/1004 (notes 1102/1103/1104), and stackable
// set 2000 (note 2001) of stackable pieces 2002/2003.
var fixtureNames = map[int]string{
	1000: "Test set", 1001: "Test set",
	1002: "Piece one", 1003: "Piece two", 1004: "Piece three",
	2000: "Page set", 2001: "Page set",
	2002: "Page one", 2003: "Page two",
	1511: "Logs",
}

var fixtureNotes = map[int]int{
	1000: 1001, 1002: 1102, 1003: 1103, 1004: 1104,
	2000: 2001, 2002: 2102, 2003: 2103,
}

type fixtureDefs struct{}

func (fixtureDefs) IsStackable(id int) bool {
	return id == 2002 || id == 2003 || (id >= 1001 && id <= 1001) ||
		id == 1102 || id == 1103 || id == 1104 || id == 2001 || id == 2102 || id == 2103
}
func (fixtureDefs) IsNoted(id int) bool {
	for _, note := range fixtureNotes {
		if note == id {
			return true
		}
	}
	return false
}
func (fixtureDefs) WeightGrams(int) int       { return 0 }
func (fixtureDefs) EquipmentSlot(int) int     { return -1 }
func (fixtureDefs) IsDoubleHanded(int) bool   { return false }
func (fixtureDefs) Requirements(int) []int    { return nil }
func (fixtureDefs) CombatRequirement(int) int { return 0 }
func (fixtureDefs) IsTradeable(int) bool      { return true }
func (fixtureDefs) IsSellable(int) bool       { return true }
func (fixtureDefs) IsDropable(int) bool       { return true }
func (fixtureDefs) PlaceholderID(int) int     { return -1 }
func (fixtureDefs) UnNote(id int) int {
	for base, note := range fixtureNotes {
		if note == id {
			return base
		}
	}
	return id
}
func (fixtureDefs) NoteID(id int) int {
	if note, ok := fixtureNotes[id]; ok {
		return note
	}
	return -1
}
func (fixtureDefs) ItemName(id int) string {
	if name, ok := fixtureNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Item %d", id)
}
func (fixtureDefs) ItemExamine(id int) string {
	return "Examine " + fixtureDefs{}.ItemName(id) + "."
}
func (fixtureDefs) ItemValue(id int) int                  { return id }
func (fixtureDefs) ItemBloodMoneyValue(int) int           { return 0 }
func (fixtureDefs) ItemHasGrandExchangeValue(int) bool    { return true }
func (fixtureDefs) ItemGrandExchangeValue(id int) int     { return id * 10 }
func (fixtureDefs) ItemGrandExchangeSellValue(id int) int { return id * 10 }
func (fixtureDefs) ItemHighAlchValue(int) int             { return 0 }
func (fixtureDefs) ItemHasHighAlchValue(int) bool         { return false }
func (fixtureDefs) ItemLowAlchValue(int) int              { return 0 }
func (fixtureDefs) ItemHasLowAlchValue(int) bool          { return false }

// fakeSender records the sender surface plus chat messages;
// SendInterfaceRemoval clears the interface id, as the real
// session (and the upstream harness) does.
type fakeSender struct {
	player                         *game.Player
	calls                          []string
	messages                       []string
	varbits                        map[int]int
	packets                        [][]byte
	inventoryID, inventoryCapacity int
	inventorySlots                 []protocol.ItemSlot
}

func (f *fakeSender) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}
func (f *fakeSender) SendVarbit(id, value int) {
	f.record("varbit %d=%d", id, value)
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSender) GetVarbit(id int) int { return f.varbits[id] }
func (f *fakeSender) SendVarp(id, value int) {
	f.record("varp %d=%d", id, value)
}
func (f *fakeSender) SendVarpLong(id int, value int64) {
	f.record("varplong %d=%d", id, value)
}
func (f *fakeSender) SendPacket(packet []byte) {
	f.record("packet %d bytes", len(packet))
	f.packets = append(f.packets, packet)
}
func (f *fakeSender) SendSubInterface(targetUID, groupID, typ int) {
	f.record("sub %d %d %d", targetUID, groupID, typ)
}
func (f *fakeSender) CloseSubInterface(targetUID int) { f.record("close %d", targetUID) }
func (f *fakeSender) SendInterfaceRemoval() {
	f.record("removal")
	f.player.SetInterfaceId(-1)
}
func (f *fakeSender) SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int) {
	f.record("flags %d %d %d %d", uid, fromSlot, toSlot, flags)
}
func (f *fakeSender) SendInterfaceDisplayState(uid int, hidden bool) {
	f.record("display %d %v", uid, hidden)
}
func (f *fakeSender) SendSound(soundID, volume, delay int) {
	f.record("sound %d", soundID)
}
func (f *fakeSender) SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot) {
	f.record("inventory %d %d", inventoryID, capacity)
	f.inventoryID, f.inventoryCapacity, f.inventorySlots = inventoryID, capacity, slots
}
func (f *fakeSender) SendEnterAmountPrompt(title string) { f.record("prompt %s", title) }
func (f *fakeSender) AbortInputPrompt()                  { f.record("abortprompt") }
func (f *fakeSender) SendGameMessage(message string)     { f.messages = append(f.messages, message) }
func (f *fakeSender) SendTypedGameMessage(chatType int, message, from string) {
	f.messages = append(f.messages, message)
}
func (f *fakeSender) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (f *fakeSender) SendDestination(x, y int)    {}
func (f *fakeSender) FlushTick(cycle int64) error { return nil }
func (f *fakeSender) Close(code int, reason string) {
}
func (f *fakeSender) IsOpen() bool { return true }

func (f *fakeSender) hasCall(want string) bool {
	for _, call := range f.calls {
		if call == want {
			return true
		}
	}
	return false
}

func newTestPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("set-trader", game.Location{X: 3164, Y: 3487, Z: 0})
	p.SetItemDefinitions(fixtureDefs{})
	sender := &fakeSender{player: p}
	p.Session = sender
	return p, sender
}

// installFixtureEnums points enumValuesFn at the fixture
// recipes for the test's duration.
func installFixtureEnums(t *testing.T) {
	t.Helper()
	enums := map[int]cache.ParamsMap{
		recipeList:   {0: int32(5000), 1: int32(5001)},
		recipeByItem: {1000: int32(5000), 2000: int32(5001)},
		5000:         {-1: int32(1000), 0: int32(1002), 1: int32(1003), 2: int32(1004)},
		5001:         {-1: int32(2000), 0: int32(2002), 1: int32(2003)},
	}
	enumValuesFn = func(s *state, id int) (cache.ParamsMap, bool) {
		values, ok := enums[id]
		return values, ok
	}
	t.Cleanup(func() { enumValuesFn = nil })
}

func newTestState() *state {
	s := newState()
	s.membersWorld = true
	return s
}

func heldCounts(p *game.Player) map[int]int {
	counts := map[int]int{}
	for _, item := range p.Inventory().Items() {
		if item.ID() >= 0 && item.Amount() > 0 {
			counts[item.ID()] += item.Amount()
		}
	}
	return counts
}

func give(p *game.Player, ids ...int) {
	for _, id := range ids {
		p.Inventory().Adds(id, 1)
	}
}

func packEvent(p *game.Player, slot, set int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: setsMainItems, Action: 1,
		Slot: slot, HasSlot: true, ItemID: set, HasItemID: true,
	}
}

func unpackEvent(p *game.Player, id int) *plugins.InterfaceActionClickEvent {
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == id {
			slot = i
			break
		}
	}
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: setsSideItems, Action: 1,
		Slot: slot, HasSlot: true, ItemID: id, HasItemID: true,
	}
}

func TestOpenSetsMountsAndFlags(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()
	p, sender := newTestPlayer()
	p.SetInterfaceId(geHistory)
	if !s.openSets(p) {
		t.Fatal("openSets = false")
	}
	if len(sender.calls) == 0 || sender.calls[0] != "removal" {
		t.Errorf("first call = %v, want removal (closes history first)", sender.calls)
	}
	if p.GetInterfaceId() != setsInterface {
		t.Errorf("interface = %d, want %d", p.GetInterfaceId(), setsInterface)
	}
	for _, want := range []string{
		fmt.Sprintf("sub %d %d 0", mainModalUID, setsInterface),
		fmt.Sprintf("sub %d %d 3", sideModalUID, setsSideInterface),
		fmt.Sprintf("flags %d 0 1 %d", setsMainItems, setsItemEvents),
		fmt.Sprintf("flags %d 0 27 %d", setsSideItems, setsItemEvents),
	} {
		if !sender.hasCall(want) {
			t.Errorf("missing call %q in %v", want, sender.calls)
		}
	}
}

func TestPackUnpackPlainAndNoted(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()

	p, _ := newTestPlayer()
	s.openSets(p)
	give(p, 1002, 1003, 1004)
	if !s.pack(packEvent(p, 0, 1000)) {
		t.Fatal("pack = false")
	}
	if got := heldCounts(p); len(got) != 1 || got[1000] != 1 {
		t.Fatalf("after pack = %v, want one set 1000", got)
	}
	if !s.unpack(unpackEvent(p, 1000)) {
		t.Fatal("unpack = false")
	}
	if got := heldCounts(p); got[1002] != 1 || got[1003] != 1 || got[1004] != 1 || len(got) != 3 {
		t.Fatalf("after unpack = %v, want the three pieces", got)
	}

	noted, _ := newTestPlayer()
	s.openSets(noted)
	give(noted, 1102, 1103, 1104)
	// Native opId works without an optional item-id hint.
	event := packEvent(noted, 0, 1000)
	event.Action, event.OpID, event.HasOpID, event.HasItemID = 0, 1, true, false
	if !s.pack(event) {
		t.Fatal("noted pack = false")
	}
	if got := heldCounts(noted); len(got) != 1 || got[1001] != 1 {
		t.Fatalf("after noted pack = %v, want one noted set 1001", got)
	}
	if !s.unpack(unpackEvent(noted, 1001)) {
		t.Fatal("noted unpack = false")
	}
	if got := heldCounts(noted); got[1102] != 1 || got[1103] != 1 || got[1104] != 1 || len(got) != 3 {
		t.Fatalf("after noted unpack = %v, want the three noted pieces", got)
	}
}

func TestPackStackablePiecesProduceNotedSet(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()
	p, _ := newTestPlayer()
	s.openSets(p)
	give(p, 2002, 2003)
	if !s.pack(packEvent(p, 1, 2000)) {
		t.Fatal("pack = false")
	}
	if got := heldCounts(p); len(got) != 1 || got[2001] != 1 {
		t.Fatalf("after pack = %v, want one noted set 2001", got)
	}
}

func TestPackPresetRefusalAndContentsMessage(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()

	preset, sender := newTestPlayer()
	s.openSets(preset)
	meta := map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}
	preset.Inventory().Add(game.NewItemWithMeta(1002, 1, meta), false)
	give(preset, 1003, 1004)
	if !s.pack(packEvent(preset, 0, 1000)) {
		t.Fatal("pack = false")
	}
	if len(sender.messages) != 1 || sender.messages[0] != presetText {
		t.Errorf("messages = %v, want [%q]", sender.messages, presetText)
	}
	if got := heldCounts(preset); got[1000] != 0 || len(got) != 3 {
		t.Errorf("after refused pack = %v, want pieces untouched", got)
	}

	missing, sender := newTestPlayer()
	s.openSets(missing)
	give(missing, 1002)
	if !s.pack(packEvent(missing, 0, 1000)) {
		t.Fatal("pack = false")
	}
	want := "Contents: Piece one, Piece two, Piece three."
	if len(sender.messages) != 1 || sender.messages[0] != want {
		t.Errorf("messages = %v, want [%q]", sender.messages, want)
	}
}

func TestPackCanPackVeto(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()
	hub := plugins.NewHub([]plugins.Plugin{
		{Name: "Veto", Register: func(api *plugins.Api) {
			api.OnCustomEvent("item-sets:can-pack", func(payload any) {
				request := payload.(map[string]any)
				request["allow"] = false
				request["player"].(*game.Player).SendMessage("Ultimate Ironmen cannot pack item sets.")
			})
		}},
		{Name: "GrandExchangeSets", Register: func(api *plugins.Api) {
			s.api = api
			attachSets(s, api)
			attachPrices(s, api)
		}},
	}, plugins.HubOptions{})
	hub.Load()

	p, sender := newTestPlayer()
	s.openSets(p)
	give(p, 1002, 1003, 1004)
	if !s.pack(packEvent(p, 0, 1000)) {
		t.Fatal("pack = false, want handled (vetoed)")
	}
	if got := heldCounts(p); got[1000] != 0 || len(got) != 3 {
		t.Errorf("after vetoed pack = %v, want pieces untouched", got)
	}
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0], "Ultimate Ironmen") {
		t.Errorf("messages = %v, want the veto message", sender.messages)
	}
	// Unpacking is not blocked by the veto.
	box, _ := newTestPlayer()
	s.openSets(box)
	give(box, 1000)
	if !s.unpack(unpackEvent(box, 1000)) {
		t.Fatal("unpack = false")
	}
	if got := heldCounts(box); len(got) != 3 {
		t.Errorf("after unpack = %v, want the three pieces", got)
	}
}

func TestSetsDialogueAction(t *testing.T) {
	installFixtureEnums(t)
	s := newTestState()
	p, sender := newTestPlayer()
	action := &game.NpcDialogueActionEvent{Player: p, Action: "open_interface", Target: setsTarget}
	s.setsDialogueAction(action)
	if !action.Handled {
		t.Error("action not handled")
	}
	if len(sender.calls) == 0 || sender.calls[0] != "removal" {
		t.Errorf("first call = %v, want removal", sender.calls)
	}
	if p.GetInterfaceId() != setsInterface {
		t.Errorf("interface = %d, want %d", p.GetInterfaceId(), setsInterface)
	}
	other, _ := newTestPlayer()
	ignored := &game.NpcDialogueActionEvent{Player: other, Action: "open_interface", Target: "Grand Exchange"}
	s.setsDialogueAction(ignored)
	if ignored.Handled {
		t.Error("Grand Exchange target handled by sets")
	}
}

func TestPriceListsShape(t *testing.T) {
	want := map[string]struct {
		inventory int
		title     string
		size      int
	}{
		"Farid Morrisane (ores and bars)": {118, "Ores and Bars", 32},
		"Murky Matt (runes)":              {119, "Runes", 23},
		"Bob Barter (herbs)":              {120, "Herbs and Potions", 80},
		"Relobo Blinyo (logs)":            {433, "Logs", 11},
		"Hofuthand (weapons and armour)":  {434, "Weapons and Armour", 98},
	}
	if len(priceLists) != len(want) || len(priceExpertNames) != len(want) {
		t.Fatalf("lists = %d, names = %d, want %d each", len(priceLists), len(priceExpertNames), len(want))
	}
	for name, entry := range want {
		list, ok := priceLists[name]
		if !ok {
			t.Errorf("missing list %q", name)
			continue
		}
		if list.inventory != entry.inventory || list.title != entry.title || len(list.items) != entry.size {
			t.Errorf("%s = {%d %q %d items}, want {%d %q %d}",
				name, list.inventory, list.title, len(list.items), entry.inventory, entry.title, entry.size)
		}
	}
	herbs := priceLists["Bob Barter (herbs)"].items
	if fmt.Sprint(herbs[:4]) != "[229 227 199 249]" {
		t.Errorf("herbs head = %v, want [229 227 199 249]", herbs[:4])
	}
}

func TestOpenPricesSendsGuidePricesAndMounts(t *testing.T) {
	s := newTestState()
	for _, name := range priceExpertNames {
		list := priceLists[name]
		p, sender := newTestPlayer()
		event := &plugins.NpcInteractionEvent{Player: p, DefinitionName: name, Action: "Prices"}
		if !s.openPrices(event) {
			t.Fatalf("%s: openPrices = false", name)
		}
		if p.GetInterfaceId() != pricelistInterface {
			t.Errorf("%s: interface = %d, want %d", name, p.GetInterfaceId(), pricelistInterface)
		}
		if sender.inventoryID != list.inventory || sender.inventoryCapacity != len(list.items) ||
			len(sender.inventorySlots) != len(list.items) {
			t.Errorf("%s: inventory send = %d/%d/%d slots, want %d/%d",
				name, sender.inventoryID, sender.inventoryCapacity, len(sender.inventorySlots),
				list.inventory, len(list.items))
		}
		for i, slot := range sender.inventorySlots {
			if slot.Slot != i || slot.ItemID != list.items[i] || slot.Quantity != list.items[i]*10 {
				t.Errorf("%s slot %d = %+v, want item %d at guide price %d",
					name, i, slot, list.items[i], list.items[i]*10)
			}
		}
		if !sender.hasCall(fmt.Sprintf("sub %d %d 0", mainModalUID, pricelistInterface)) {
			t.Errorf("%s: missing mount in %v", name, sender.calls)
		}
		if !sender.hasCall(fmt.Sprintf("flags %d 0 %d %d", pricelistList, len(list.items)-1, pricelistListEvents)) {
			t.Errorf("%s: missing flags range in %v", name, sender.calls)
		}
		if len(sender.packets) != 2 {
			t.Errorf("%s: script packets = %d, want 2 (2524 + 799)", name, len(sender.packets))
		} else if !bytes.Contains(sender.packets[1], []byte(list.title)) {
			t.Errorf("%s: script 799 packet lacks title %q", name, list.title)
		}
	}
	unknown, _ := newTestPlayer()
	if s.openPrices(&plugins.NpcInteractionEvent{Player: unknown, DefinitionName: "Grand Exchange Clerk"}) {
		t.Error("openPrices for a non-expert = true")
	}
}

func TestPricesExamineAndDisplayToggle(t *testing.T) {
	s := newTestState()
	p, sender := newTestPlayer()
	s.openPrices(&plugins.NpcInteractionEvent{Player: p, DefinitionName: "Relobo Blinyo (logs)", Action: "Prices"})

	examine := &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: pricelistList, Action: 10, Slot: 0, HasSlot: true,
	}
	if !s.examinePrice(examine) {
		t.Fatal("examine = false")
	}
	if len(sender.messages) == 0 || sender.messages[0] != "Examine Logs." {
		t.Errorf("messages = %v, want examine text first", sender.messages)
	}
	examine.Action = 1
	if s.examinePrice(examine) {
		t.Error("examine op 1 = true")
	}
	examine.Action, examine.Slot = 10, 99
	if s.examinePrice(examine) {
		t.Error("examine slot 99 = true")
	}

	toggle := &plugins.InterfaceActionClickEvent{Player: p, ButtonID: pricelistDisplayMode}
	if !s.togglePriceDisplay(toggle) || sender.varbits[pricelistDisplayModeVB] != 1 {
		t.Errorf("toggle on: varbit = %d, want 1", sender.varbits[pricelistDisplayModeVB])
	}
	if !s.togglePriceDisplay(toggle) || sender.varbits[pricelistDisplayModeVB] != 0 {
		t.Errorf("toggle off: varbit = %d, want 0", sender.varbits[pricelistDisplayModeVB])
	}

	p.SetInterfaceId(-1)
	examine.Slot = 0
	if s.examinePrice(examine) {
		t.Error("examine with list closed = true")
	}
	if s.togglePriceDisplay(toggle) {
		t.Error("toggle with list closed = true")
	}
}
