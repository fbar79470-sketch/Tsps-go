package drakansmedallion

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages  []string
	varbits   map[int]int
	sounds    [][4]int
	chatboxID int
	strings   map[int]string
}

func (f *fakeSession) SendChatboxInterface(groupID int, _ bool) { f.chatboxID = groupID }
func (f *fakeSession) SendNpcHeadOnInterface(int, int)          {}
func (f *fakeSession) SendPlayerHeadOnInterface(int)            {}
func (f *fakeSession) SendInterfaceAnimation(int, int)          {}
func (f *fakeSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *fakeSession) SendClientScript(int, ...game.ClientScriptArg) {}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int)    {}
func (f *fakeSession) SendItemOnInterfaces(int, int, int)            {}
func (f *fakeSession) SendInterfaceScript(int)                       {}
func (f *fakeSession) SendInterfaceRemoval()                         { f.chatboxID = 0 }
func (f *fakeSession) IsChatboxInterface(groupID int) bool {
	return groupID == f.chatboxID
}
func (f *fakeSession) WithChatboxOwner(_ any, present func()) { present() }
func (f *fakeSession) SendPacket([]byte)                      {}
func (f *fakeSession) SendVarbit(id, v int)                   { f.varbits[id] = v }
func (f *fakeSession) GetVarbit(id int) int                   { return f.varbits[id] }
func (f *fakeSession) SendRunEnergy(int, bool, int, int)      {}
func (f *fakeSession) SendDestination(int, int)               {}
func (f *fakeSession) SendVarp(int, int)                      {}
func (f *fakeSession) FlushTick(int64) error                  { return nil }
func (f *fakeSession) Close(int, string)                      {}
func (f *fakeSession) IsOpen() bool                           { return true }
func (f *fakeSession) SendGameMessage(m string)               { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendSoundEffect(id, loop, delay, volume int) {
	f.sounds = append(f.sounds, [4]int{id, loop, delay, volume})
}
func (f *fakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type harness struct {
	hub      *plugins.Hub
	tm       *game.TaskManager
	registry *game.MultiChatboxPrompt
	cycle    int64
	// sinsComplete mirrors Sins of the Father's listener:
	// Darkmeyer is appended only for a completed player.
	sinsComplete bool
	// payloads records the destinations/catalogue event
	// payloads exactly as quest listeners receive them.
	payloads []map[string]any
}

func setup(t *testing.T) *harness {
	t.Helper()
	h := &harness{tm: game.NewTaskManager()}
	quests := plugins.Plugin{
		Name: "TestQuests",
		Register: func(api *plugins.Api) {
			appendDarkmeyer := func(payload any, gated bool) {
				request, ok := payload.(map[string]any)
				if !ok {
					return
				}
				h.payloads = append(h.payloads, request)
				if gated {
					p, _ := request["player"].(*game.Player)
					if p == nil || !h.sinsComplete {
						return
					}
				}
				destinations, _ := request["destinations"].([]any)
				request["destinations"] = append(destinations, map[string]any{
					"label": "Darkmeyer",
					"tile":  game.Location{X: 3592, Y: 3337, Z: 0},
				})
			}
			api.OnCustomEvent("drakan-medallion:destinations", func(payload any) {
				appendDarkmeyer(payload, true)
			})
			api.OnCustomEvent("drakan-medallion:catalogue", func(payload any) {
				appendDarkmeyer(payload, false)
			})
		},
	}
	h.hub = plugins.NewHub([]plugins.Plugin{Plugin, quests},
		plugins.HubOptions{MembersWorld: true})
	h.hub.SetTaskManager(h.tm)
	h.registry = game.NewMultiChatboxPrompt(nil)
	h.hub.SetMultiChatboxPrompt(h.registry)
	h.hub.SetItemResolver(func(id int) (string, bool) {
		switch id {
		case medallionItem, medallionItem2:
			return "Drakan's medallion", false
		case slepeyTablet:
			return "Slepey tablet", false
		}
		return "", false
	})
	h.hub.SetItemActionsResolver(func(id int) []string {
		switch id {
		case medallionItem, medallionItem2:
			return []string{"Teleport", "Wear", "Drop"}
		case slepeyTablet:
			return []string{"Inspect", "Drop"}
		}
		return nil
	})
	h.hub.Load()
	game.SetTeleportTaskSubmit(h.tm.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })
	return h
}

func (h *harness) tick(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tm.Process(h.cycle)
	}
}

func newPlayer() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	s := &fakeSession{varbits: map[int]int{}}
	p.Session = s
	p.Inventory().Adds(medallionItem, 1)
	return p, s
}

func (h *harness) action(p *game.Player, event *plugins.PluginItemActionEvent) bool {
	event.Player = p
	if event.ItemID == 0 {
		event.ItemID = medallionItem
	}
	if event.InterfaceID == 0 {
		event.InterfaceID = 3214 // inventory
	}
	if event.ClickType == 0 {
		event.ClickType = 1
	}
	event.Slot = p.Inventory().GetSlotForItemID(event.ItemID)
	return h.hub.EmitItemAction(event)
}

func labels(dests []destination) []string {
	out := make([]string, len(dests))
	for i, d := range dests {
		out[i] = d.label
	}
	return out
}

func TestDestinationsEventShapeAndPromptOrder(t *testing.T) {
	h := setup(t)
	h.sinsComplete = true
	p, _ := newPlayer()
	p.SetAttribute(slepeAttr, true)
	p.SetAttribute(castleShrineAttr, true)

	if !h.action(p, &plugins.PluginItemActionEvent{Option: "Teleport"}) {
		t.Fatal("Teleport not claimed")
	}
	// The quest listener saw {player, destinations:[]any
	// of {label, tile:game.Location}}.
	if len(h.payloads) != 1 {
		t.Fatalf("payloads = %d", len(h.payloads))
	}
	if h.payloads[0]["player"] != any(p) {
		t.Fatal("payload player mismatch")
	}
	entries, ok := h.payloads[0]["destinations"].([]any)
	if !ok || len(entries) != 3 {
		t.Fatalf("destinations = %#v", h.payloads[0]["destinations"])
	}
	first, _ := entries[0].(map[string]any)
	if first["label"] != "Ver Sinhaza" ||
		first["tile"] != any(game.Location{X: 3649, Y: 3230, Z: 0}) {
		t.Fatalf("first entry = %#v", first)
	}
	_, options, ok := h.registry.GetPending(p)
	want := []string{"Ver Sinhaza.", "Darkmeyer.", "Slepe.", "Castle Drakan."}
	if !ok || strings.Join(options, "|") != strings.Join(want, "|") {
		t.Fatalf("prompt ok=%v options=%v", ok, options)
	}
	// Pick Darkmeyer (option 2) and land there.
	if !h.registry.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("prompt pick not consumed")
	}
	h.tick(6)
	if p.Location() != (game.Location{X: 3592, Y: 3337, Z: 0}) {
		t.Fatalf("loc = %v", p.Location())
	}
}

func TestPromptOnlyVerSinhazaByDefault(t *testing.T) {
	setup(t)
	p, _ := newPlayer()
	dests := instance.destinationsFor(p)
	if got := labels(dests); len(got) != 1 || got[0] != "Ver Sinhaza" {
		t.Fatalf("destinations = %v", got)
	}
}

func TestSubmenuLockedAndDirect(t *testing.T) {
	h := setup(t)
	p, s := newPlayer()
	if !h.action(p, &plugins.PluginItemActionEvent{
		Option: "Teleport", SubOption: "Slepe",
	}) {
		t.Fatal("submenu click not claimed")
	}
	if !s.has(lockedMessage) {
		t.Fatalf("messages = %v", s.messages)
	}
	if p.Location() != (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatalf("locked submenu moved player to %v", p.Location())
	}
	if !h.action(p, &plugins.PluginItemActionEvent{
		Option: "Teleport", SubOption: "Ver Sinhaza.",
	}) {
		t.Fatal("submenu Ver Sinhaza not claimed")
	}
	h.tick(6)
	if p.Location() != verSinhaza.tile {
		t.Fatalf("loc = %v", p.Location())
	}
}

func TestWornOptionsByNameAndClickType(t *testing.T) {
	h := setup(t)
	h.sinsComplete = true
	p, s := newPlayer()
	p.SetAttribute(slepeAttr, true)
	p.SetAttribute(castleShrineAttr, true)
	// Move the medallion to equipment so the confirm
	// item check reads the worn copy.
	p.Inventory().DeleteNumber(medallionItem, 1)
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(medallionItem, 1))

	worn := func(option string, click int) bool {
		return h.hub.EmitItemAction(&plugins.PluginItemActionEvent{
			Player: p, InterfaceID: game.EquipmentInventoryInterfaceID,
			ItemID: medallionItem, Slot: game.AmuletSlot,
			ClickType: click, Option: option,
		})
	}
	if !worn("Castle Drakan", 5) {
		t.Fatal("worn Castle Drakan not claimed")
	}
	h.tick(6)
	if p.Location() != castleDrakan.tile {
		t.Fatalf("loc = %v", p.Location())
	}
	h.tick(10)               // let the teleport busy state clear
	p.NeedsPlacement = false // sync placement marker, cleared per tick live
	// Option-less worn click: click type 4 is Slepe.
	if !worn("", 4) {
		t.Fatal("worn click-type Slepe not claimed")
	}
	h.tick(6)
	if p.Location() != slepe.tile {
		t.Fatalf("loc = %v messages=%v", p.Location(), s.messages)
	}
}

func TestWornLockedFallsThrough(t *testing.T) {
	h := setup(t)
	p, _ := newPlayer()
	if h.hub.EmitItemAction(&plugins.PluginItemActionEvent{
		Player: p, InterfaceID: game.EquipmentInventoryInterfaceID,
		ItemID: medallionItem, Slot: game.AmuletSlot,
		ClickType: 3, Option: "Darkmeyer",
	}) {
		t.Fatal("locked worn Darkmeyer claimed")
	}
	h.tick(6)
	if p.Location() != (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatalf("locked worn option moved player to %v", p.Location())
	}
}

func TestSlepeyTabletUnlockAndInspect(t *testing.T) {
	h := setup(t)
	p, s := newPlayer()
	p.Inventory().Adds(slepeyTablet, 1)
	tabletSlot := p.Inventory().GetSlotForItemID(slepeyTablet)
	medallionSlot := p.Inventory().GetSlotForItemID(medallionItem)
	use := func() bool {
		return h.hub.EmitItemOnItem(&plugins.PluginItemOnItemEvent{
			Player:           p,
			UsedItemID:       slepeyTablet,
			UsedItemSlot:     tabletSlot,
			UsedWithItemID:   medallionItem,
			UsedWithItemSlot: medallionSlot,
		})
	}
	if !use() {
		t.Fatal("tablet use not claimed")
	}
	if p.Inventory().Contains(slepeyTablet) {
		t.Fatal("tablet not consumed")
	}
	if !slepeUnlocked(p) {
		t.Fatal("Slepe not unlocked")
	}
	if len(s.sounds) != 2 || s.sounds[0] != [4]int{581, 1, 0, 0} ||
		s.sounds[1] != [4]int{3146, 1, 10, 0} {
		t.Fatalf("sounds = %v", s.sounds)
	}
	if s.chatboxID != 11 { // objectbox_double
		t.Fatalf("chatbox = %d, want 11", s.chatboxID)
	}
	if !s.has("surge of power") {
		t.Fatalf("messages = %v", s.messages)
	}
	if got := labels(instance.destinationsFor(p)); len(got) != 2 || got[1] != "Slepe" {
		t.Fatalf("destinations after unlock = %v", got)
	}
	// A second tablet is kept once Slepe is unlocked.
	p.Inventory().Adds(slepeyTablet, 1)
	tabletSlot = p.Inventory().GetSlotForItemID(slepeyTablet)
	if !use() {
		t.Fatal("second tablet use not claimed")
	}
	if !p.Inventory().Contains(slepeyTablet) {
		t.Fatal("second tablet consumed after unlock")
	}
	// Inspect opens the objectbox (193) first page.
	if !h.action(p, &plugins.PluginItemActionEvent{
		ItemID: slepeyTablet, Option: "Inspect",
	}) {
		t.Fatal("Inspect not claimed")
	}
	if s.chatboxID != 193 {
		t.Fatalf("chatbox = %d, want 193", s.chatboxID)
	}
	if !s.has("You inspect the tablet") {
		t.Fatalf("messages = %v", s.messages)
	}
}

func TestSpareTabletCrumbles(t *testing.T) {
	h := setup(t)
	p, s := newPlayer()
	p.Inventory().Adds(slepeyTablet, 1)
	ground := &game.ItemOnGround{ItemID: slepeyTablet,
		Position: game.Location{X: 3200, Y: 3200, Z: 0}}
	event := &plugins.GroundItemPickupEvent{
		Player: p, GroundItem: ground, GroundItemID: slepeyTablet,
		ClickType: 1, Location: game.Location{X: 3200, Y: 3200, Z: 0},
	}
	if !h.hub.EmitGroundItemPickup(event) {
		t.Fatal("spare tablet pickup not claimed")
	}
	if !s.has(spareTabletMsg) {
		t.Fatalf("messages = %v", s.messages)
	}
	// Without one held, the pickup proceeds.
	p2, _ := newPlayer()
	event2 := &plugins.GroundItemPickupEvent{
		Player: p2, GroundItem: ground, GroundItemID: slepeyTablet,
		ClickType: 1, Location: game.Location{X: 3200, Y: 3200, Z: 0},
	}
	if h.hub.EmitGroundItemPickup(event2) {
		t.Fatal("first tablet pickup claimed")
	}
}

func TestCatalogueAndAdminpanel(t *testing.T) {
	h := setup(t)
	dests := instance.catalogueDestinations()
	want := []string{"Ver Sinhaza", "Darkmeyer", "Slepe", "Castle Drakan"}
	if got := labels(dests); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("catalogue = %v", got)
	}
	// Catalogue payload carries no player and starts
	// with this plugin's two destinations.
	if len(h.payloads) != 1 {
		t.Fatalf("payloads = %d", len(h.payloads))
	}
	if _, hasPlayer := h.payloads[0]["player"]; hasPlayer {
		t.Fatal("catalogue payload has player")
	}
	request := map[string]any{"list": []any{}}
	h.hub.EmitCustomEvent("adminpanel:teleport-destinations", request)
	list, _ := request["list"].([]any)
	if len(list) != 4 {
		t.Fatalf("adminpanel list = %#v", request["list"])
	}
	last, _ := list[3].(map[string]any)
	if last["key"] != "Castle Drakan" || last["name"] != "Castle Drakan" ||
		last["tile"] != any([3]int{3167, 7707, 0}) {
		t.Fatalf("adminpanel Castle Drakan = %#v", last)
	}
	path, _ := last["path"].([]string)
	if strings.Join(path, "/") != "Jewellery/Drakan's medallion" {
		t.Fatalf("adminpanel path = %v", path)
	}
}

func TestWildernessCapConstant(t *testing.T) {
	// teleportTo passes wildernessLimit to both
	// CheckTeleportReqs and ConfirmTeleport; the level
	// gate itself is engine-tested
	// (internal/game teleport_handler_test.go).
	if wildernessLimit != 20 {
		t.Fatalf("wildernessLimit = %d", wildernessLimit)
	}
}
