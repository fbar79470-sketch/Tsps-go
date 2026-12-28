package sailing

import (
	"path/filepath"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// fakeSession captures what the sailing content sends.
type fakeSession struct {
	messages   []string
	varbits    map[int]int
	varps      map[int]int
	scripts    []int
	subs       []subSent
	flags      []flagsSent
	invs       []invSent
	tabIfaces  []tabSent
	removals   int
	chatClosed int
	chatbox    int
}

type subSent struct{ target, group, typ int }
type flagsSent struct{ uid, from, to, setting int }
type invSent struct {
	id, capacity int
	slots        []protocol.ItemSlot
}
type tabSent struct{ tab, group int }

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int)      {}
func (s *fakeSession) FlushTick(cycle int64) error   { return nil }
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = map[int]int{}
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) SendVarp(id, value int) {
	if s.varps == nil {
		s.varps = map[int]int{}
	}
	s.varps[id] = value
}
func (s *fakeSession) SendSound(id, volume, delay int) {}
func (s *fakeSession) SendPacketBytes(packet []byte)   {}
func (s *fakeSession) SendInterface(id int)            {}
func (s *fakeSession) SendSubInterface(targetUID, groupID, typ int) {
	s.subs = append(s.subs, subSent{targetUID, groupID, typ})
}
func (s *fakeSession) CloseSubInterface(targetUID int) {}
func (s *fakeSession) SendInterfaceFlagsRange(uid, from, to, setting int) {
	s.flags = append(s.flags, flagsSent{uid, from, to, setting})
}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptID)
}
func (s *fakeSession) SendInterfaceRemoval()                  { s.removals++ }
func (s *fakeSession) SendString(text string, uid int)        {}
func (s *fakeSession) SendInterfaceAnimation(uid, animID int) {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, amount int) {
}
func (s *fakeSession) SendInterfaceDisplayState(uid int, hidden bool) {}
func (s *fakeSession) SendTabInterface(tabID, interfaceID int) {
	s.tabIfaces = append(s.tabIfaces, tabSent{tabID, interfaceID})
}
func (s *fakeSession) SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot) {
	s.invs = append(s.invs, invSent{inventoryID, capacity, slots})
}
func (s *fakeSession) CloseChatboxFor(owner any) bool                 { s.chatClosed++; return true }
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatbox = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(npcID, uid int)          {}
func (s *fakeSession) SendPlayerHeadOnInterface(uid int)              {}
func (s *fakeSession) SendInterfaceScript(scriptID int)               {}
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return s.chatbox == groupID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }

func newSailingTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3070, Y: 2987, Z: 0})
	p.SetRegistered(true)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	session := &fakeSession{varbits: map[int]int{}, varps: map[int]int{}}
	p.Session = session
	return p, session
}

// newSailingTestWorld loads the real tables, a hub with
// the Sailing plugin, and the engine sailing core.
func newSailingTestWorld(t *testing.T) (*shared, *game.Sailing, *plugins.Hub) {
	t.Helper()
	tables, _ := loadRealTables(t)
	plugin.tables = tables
	plugin.members = true
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	manager := game.NewBoatManager(nil)
	core := game.NewSailing(manager, game.Location{X: 3070, Y: 2987, Z: 0})
	core.SetEmit(hub.EmitCustomEvent)
	hub.SetSailing(core)
	RegisterContent(core)
	hub.SetMultiChatboxPrompt(game.NewMultiChatboxPrompt(nil))
	hub.Load()
	tasks := game.NewTaskManager()
	plugin.tasks = tasks
	// Trial completions persist the scoreboard through
	// scoreFile, whose production default is the relative
	// data/saves path: from a test's working directory
	// (the package dir) that is the tracked fixture, and
	// every completion churned it. Point every test world
	// at a temp file and drop any records an earlier test
	// loaded (the shared plugin outlives one test).
	plugin.trialState.scoreFile = filepath.Join(t.TempDir(), "barracuda-trials.json")
	plugin.trialState.scoreSaved = nil
	return plugin, core, hub
}

func TestBoardedVarbitsAndPanel(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("boarder")
	boat, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName())
	if !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		owned = &boat
	}
	row, _ := s.boatType("raft")
	values := s.boardedVarbits(row, owned)
	if values[varbitBoardedBoat] != 1 || values[varbitBoardedBoatType] != 0 {
		t.Fatalf("boarded varbits = %v", values)
	}
	if values[varbitBoatSpawned] != owned.Slot+1 {
		t.Fatalf("boat spawned = %d, want %d", values[varbitBoatSpawned], owned.Slot+1)
	}
	if values[varbitSidepanelPlayerRole] != roleCaptain {
		t.Fatalf("role = %d, want captain", values[varbitSidepanelPlayerRole])
	}
	if values[varbitSidepanelBoatMoveMode] != moveMoored {
		t.Fatalf("move mode = %d, want moored", values[varbitSidepanelBoatMoveMode])
	}
	// Guest form drops the own-boat varbits and the captain role.
	guest := s.guestVarbits(row, owned, 3)
	for _, id := range ownBoatVarbits {
		if _, present := guest[id]; present {
			t.Fatalf("guest varbits kept own-boat varbit %d", id)
		}
	}
	if guest[varbitSidepanelPlayerRole] != 0 || guest[varbitSidepanelPlayersOnBoard] != 3 {
		t.Fatalf("guest role/count = %d/%d", guest[varbitSidepanelPlayerRole], guest[varbitSidepanelPlayersOnBoard])
	}
	// applyBoarded mounts the panel with scripts and flags.
	s.applyBoarded(p, owned, 0)
	if session.varbits[varbitBoardedBoat] != 1 {
		t.Fatal("applyBoarded did not send boarded varbit")
	}
	if len(session.subs) != 1 || session.subs[0].group != sidepanelGroup {
		t.Fatalf("subs = %+v, want one 937 mount", session.subs)
	}
	if session.varps[varpSidepanelBoatType] != row.SidepanelBoatType {
		t.Fatalf("boat type varp = %d, want %d", session.varps[varpSidepanelBoatType], row.SidepanelBoatType)
	}
	foundInit := false
	for _, script := range session.scripts {
		if script == scriptSidepanelInit {
			foundInit = true
		}
	}
	if !foundInit {
		t.Fatal("sidepanel init script not sent")
	}
	// Leaving clears the boarded state.
	s.onLeft(p, nil, "disembark")
	if session.varbits[varbitBoardedBoat] != 0 {
		t.Fatal("onLeft did not clear boarded varbit")
	}
	if session.varps[varpSidepanelBoatType] != -1 {
		t.Fatal("onLeft did not clear boat varps")
	}
	if len(session.tabIfaces) == 0 {
		t.Fatal("onLeft did not send the tab interface reset")
	}
}

func TestClickTabAndSwitchCombatTab(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("tabber")
	event := &plugins.InterfaceActionClickEvent{Player: p, GroupID: sidepanelGroup, ChildID: 34}
	s.clickTab(event)
	if !event.Handled || session.varbits[varbitSidepanelTabs] != sidepanelTabStats {
		t.Fatalf("clickTab: handled=%v tabs=%d", event.Handled, session.varbits[varbitSidepanelTabs])
	}
	// Off a boat with no Pandemonium progress, View does nothing.
	view := &plugins.InterfaceActionClickEvent{Player: p, GroupID: combatOptionsGroup, ChildID: viewSailingOptionsChild}
	s.switchCombatTab(view)
	if !view.Handled {
		t.Fatal("switchCombatTab did not claim the View click")
	}
	if len(session.subs) != 0 {
		t.Fatal("off-boat sidepanel mounted without Pandemonium progress")
	}
	// With the intro done, the off-boat panel mounts.
	session.varbits[varbitSailingIntro] = 50
	s.switchCombatTab(&plugins.InterfaceActionClickEvent{Player: p, GroupID: combatOptionsGroup, ChildID: viewSailingOptionsChild})
	if len(session.subs) != 1 {
		t.Fatalf("off-boat sidepanel subs = %+v", session.subs)
	}
	// Back to combat options clears visibility.
	s.switchCombatTab(&plugins.InterfaceActionClickEvent{Player: p, GroupID: sidepanelGroup, ChildID: viewCombatOptionsChild})
	if session.varbits[varbitSidepanelVisible] != 0 {
		t.Fatal("combat options switch did not clear visibility")
	}
}

func TestBoatSelectionChoose(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("chooser")
	if _, ok := core.GiveBoat(p, "skiff", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	chosen := -1
	s.openBoatSelection(p, selectionBoard, s.dockByID("the_pandemonium"), func(slot int) { chosen = slot }, nil)
	if session.varbits[varbitSelectionMode] != selectionBoard {
		t.Fatal("selection mode varbit not sent")
	}
	if len(session.invs) != 1 || session.invs[0].id != sentInventoryIDOf(core.ActiveBoat(p)) {
		t.Fatalf("cargo inventories sent = %+v", session.invs)
	}
	event := &plugins.InterfaceActionClickEvent{Player: p, GroupID: selectionGroup, ChildID: selectionBoats, Action: 1}
	s.chooseBoat(event)
	if !event.Handled || chosen != 0 {
		t.Fatalf("chooseBoat: handled=%v chosen=%d", event.Handled, chosen)
	}
	if session.varbits[varbitSelectionMode] != 0 {
		t.Fatal("selection mode not reset after choice")
	}
	// A close without a choice clears busy for summon mode.
	s.openBoatSelection(p, selectionSummon, s.dockByID("the_pandemonium"), func(int) {}, nil)
	if session.varbits[varbitBusy] != 1 {
		t.Fatal("summon did not set busy")
	}
	s.selectionClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: selectionGroup})
	if session.varbits[varbitBusy] != 0 {
		t.Fatal("selection close did not clear busy")
	}
}

func TestStaticShipDamageAndSpec(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	ship := s.spawnStaticShip("the_zenith", nil, false, nil, nil, nil, 0, 0)
	if ship == nil {
		t.Fatal("the_zenith did not spawn")
	}
	if ship.maxHitpoints != 260 {
		t.Fatalf("zenith max HP = %d, want 260", ship.maxHitpoints)
	}
	dealt, hp, sunk, already := s.damageStaticShip(ship, 100)
	if dealt != 100 || hp != 160 || sunk || already {
		t.Fatalf("damage = %d/%d sunk=%v already=%v", dealt, hp, sunk, already)
	}
	dealt, hp, sunk, _ = s.damageStaticShip(ship, 999)
	if dealt != 160 || hp != 0 || !sunk {
		t.Fatalf("sinking damage = %d/%d sunk=%v", dealt, hp, sunk)
	}
	if _, _, _, already := s.damageStaticShip(ship, 10); !already {
		t.Fatal("damage on a sunk ship not alreadySunk")
	}
	s.disposeStaticShip(ship)
	if s.staticShip(ship.boat.EntityIndex) != nil {
		t.Fatal("disposed ship still registered")
	}
}

func TestCargoOperations(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("hauler")
	boat, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName())
	if !ok {
		t.Fatal("GiveBoat refused")
	}
	owned := core.ActiveBoat(p)
	if owned == nil {
		owned = &boat
	}
	// Repair kits count by hitpoints repaired.
	owned.Cargo = []*game.CargoSlot{{ID: 31964, Amount: 2}, {ID: 31982, Amount: 1}}
	if got := repairKitUses(owned); got != 60 {
		t.Fatalf("repairKitUses = %d, want 60", got)
	}
	// Store/take round trip on an unstackable.
	owned.Cargo = nil
	if stored := s.storeCargo(owned, 31964, 3); stored != 3 {
		t.Fatalf("stored = %d, want 3", stored)
	}
	if taken := s.takeCargo(owned, 0, 31964, 2); taken != 2 {
		t.Fatalf("taken = %d, want 2", taken)
	}
	if countIn(owned, 31964) != 1 {
		t.Fatalf("countIn = %d, want 1", countIn(owned, 31964))
	}
	// fitCargoInto compacts into a smaller capacity.
	owned.Cargo = []*game.CargoSlot{nil, nil, {ID: 31964, Amount: 1}}
	if !fitCargoInto(owned, 2) || owned.Cargo[0] == nil {
		t.Fatal("fitCargoInto did not compact")
	}
	owned.Cargo = []*game.CargoSlot{{ID: 1, Amount: 1}, {ID: 2, Amount: 1}, {ID: 3, Amount: 1}}
	if fitCargoInto(owned, 2) {
		t.Fatal("fitCargoInto accepted too much cargo")
	}
}

func TestDropWarningAsksOnlyAboard(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("dropper")
	if s.dropWarningAsks(p) {
		t.Fatal("drop warning asks ashore")
	}
	if _, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	if !s.dropWarningAsks(p) {
		t.Fatal("drop warning does not ask aboard")
	}
	proceeded := ""
	request := &game.DropWarningRequest{Player: p, Proceed: func(name string) { proceeded = name }}
	s.dropWarning(request)
	if !request.Warned {
		t.Fatal("dropWarning did not warn")
	}
	// The dialogue is open; continue to the options, then
	// answer "Put it down" (resume child 1).
	p.GetDialogueManager().Advance()
	p.GetDialogueManager().HandleResume(game.OptionsWidgetID, 1)
	_ = session
	if proceeded != dropWarningName {
		t.Fatalf("proceeded = %q, want %q", proceeded, dropWarningName)
	}
	// Answered warnings don't ask again.
	again := &game.DropWarningRequest{Player: p, Answered: []string{dropWarningName}}
	s.dropWarning(again)
	if again.Warned {
		t.Fatal("answered drop warning asked again")
	}
}

func TestTeleportWarningWrapsProceed(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("teleporter")
	ran := false
	request := &game.TeleportConfirmRequest{Player: p, Proceed: func() { ran = true }}
	// Ashore: no wrap.
	s.confirmItemTeleport(request)
	request.Proceed()
	if !ran {
		t.Fatal("ashore teleport did not proceed at once")
	}
	ran = false
	if _, ok := core.GiveBoat(p, "raft", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	request2 := &game.TeleportConfirmRequest{Player: p, Proceed: func() { ran = true }}
	s.confirmItemTeleport(request2)
	request2.Proceed()
	if ran {
		t.Fatal("aboard teleport proceeded without asking")
	}
	// Continue past the statement to the question, answer yes.
	p.GetDialogueManager().Advance()
	prompts := hub.MultiChatboxPrompt()
	if _, _, ok := prompts.GetPending(p); !ok {
		t.Fatal("no teleport prompt pending after continue")
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("teleport prompt click did not consume the yes")
	}
	if !ran {
		t.Fatal("teleport did not proceed after yes")
	}
}

func TestLoadoutFacilities(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	chosen := s.loadoutFacilities("sloop", loadouts["default"])
	if len(chosen) == 0 {
		t.Fatal("no facilities chosen for a sloop")
	}
	hotspots := s.tables.hotspotsOf("sloop")
	if len(chosen) != len(hotspots) {
		t.Fatalf("chosen %d hotspots, want %d", len(chosen), len(hotspots))
	}
	for _, spot := range hotspots {
		row := chosen[spot.ID]
		allowed := false
		for _, candidate := range spot.Allowed {
			if candidate == row {
				allowed = true
			}
		}
		if !allowed {
			t.Fatalf("hotspot %d chose row %d, not allowed", spot.ID, row)
		}
	}
}
