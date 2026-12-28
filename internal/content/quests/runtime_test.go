// Quest runtime tests (fixtures only, no live server):
// stage thresholds, complete() order and options, the
// answerers, the login flow, header stats, row actions,
// journal/overview/scroll sends, and ::quest.
package quests

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// ---- fixtures ----

type stringSend struct {
	uid  int
	text string
}

type flagsSend struct {
	uid, from, to, flags int
}

type scriptSend struct {
	id   int
	args []game.ClientScriptArg
}

type varSend struct {
	id, value int
}

// fakeSession records everything the runtime sends
// (the prayer fakeSession precedent, extended to the
// questSender surface).
type fakeSession struct {
	game.SessionPort
	messages   []string
	strings    []stringSend
	flags      []flagsSend
	scripts    []scriptSend
	varps      []varSend
	varbits    []varSend
	varpState  map[int]int
	varbitStat map[int]int
	jingles    []int
	items      []struct{ uid, itemID, amount int }
	subs       []struct{ target, group, typ int }
	closedSubs []int
	interfaces []int
	removals   int
	mapToggles int
	mapOpen    bool
	// Scene/book sends (phase 78).
	packets       [][]byte
	mounts        []mountSend
	closedMounts  []*session.SubInterfaceMount
	tabInterfaces []struct{ tab, group int }
	tabSetups     []int
	cameraMoves   []cameraSend
	cameraLooks   []cameraSend
	cameraResets  int
	cameraUnlocks []bool
	cameraShakes  [][4]int
	graphics      []graphicSend
	sounds        [][3]int
	interfaceScr  []int
	clientScripts []scriptSend
	chatboxIfaces []int
	chatboxGroup  int
	npcHeads      []struct{ npcID, uid int }
	projectiles   []projectileSend
	objectAnims   []struct{ objID, x, y, z, typ, face, anim int }
	inventories   []struct {
		id, capacity int
		slots        []protocol.ItemSlot
	}
	angles        [][4]int
	displayStates []struct {
		uid  int
		hide bool
	}
}

type mountSend struct {
	target, group, typ int
	options            protocol.WidgetOpenSubOptions
	mount              *session.SubInterfaceMount
}

type cameraSend struct {
	x, y, height int
	motion       protocol.CameraMotion
}

type graphicSend struct {
	id, height, delay, x, y, level int
}

type projectileSend struct {
	start, end   game.Location
	speed        int
	projectileID int
}

func newFakeSession() *fakeSession {
	return &fakeSession{varpState: map[int]int{}, varbitStat: map[int]int{}}
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendString(text string, uid int) {
	s.strings = append(s.strings, stringSend{uid, text})
}
func (s *fakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, flagsSend{uid, from, to, flags})
}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, amount int) {
	s.items = append(s.items, struct{ uid, itemID, amount int }{uid, itemID, amount})
}
func (s *fakeSession) SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptSend{scriptID, append([]game.ClientScriptArg(nil), args...)})
}
func (s *fakeSession) SendSubInterface(targetUID, groupID, typ int) {
	s.subs = append(s.subs, struct{ target, group, typ int }{targetUID, groupID, typ})
	if groupID == 595 {
		s.mapOpen = true
	}
}
func (s *fakeSession) CloseSubInterface(targetUID int) {
	s.closedSubs = append(s.closedSubs, targetUID)
}
func (s *fakeSession) SendInterface(id int)     { s.interfaces = append(s.interfaces, id) }
func (s *fakeSession) SendInterfaceRemoval()    { s.removals++ }
func (s *fakeSession) SendJingle(id, delay int) { s.jingles = append(s.jingles, id) }
func (s *fakeSession) SendVarp(id, value int) {
	s.varps = append(s.varps, varSend{id, value})
	s.varpState[id] = value
}
func (s *fakeSession) GetVarp(id int) int { return s.varpState[id] }
func (s *fakeSession) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, varSend{id, value})
	s.varbitStat[id] = value
}
func (s *fakeSession) GetVarbit(id int) int         { return s.varbitStat[id] }
func (s *fakeSession) ToggleWorldMap(game.Location) { s.mapToggles++; s.mapOpen = !s.mapOpen }
func (s *fakeSession) IsWorldMapOpen() bool         { return s.mapOpen }
func (s *fakeSession) SendChatboxInterface(id int, scrollable bool) {
	s.chatboxIfaces = append(s.chatboxIfaces, id)
	s.chatboxGroup = id
}
func (s *fakeSession) SendNpcHeadOnInterface(npcID, uid int) {
	s.npcHeads = append(s.npcHeads, struct{ npcID, uid int }{npcID, uid})
}
func (s *fakeSession) SendPlayerHeadOnInterface(int)   {}
func (s *fakeSession) SendInterfaceAnimation(int, int) {}
func (s *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.clientScripts = append(s.clientScripts, scriptSend{id, append([]game.ClientScriptArg(nil), args...)})
}
func (s *fakeSession) SendInterfaceScript(id int) {
	s.interfaceScr = append(s.interfaceScr, id)
}
func (s *fakeSession) SendGraphic(id, height, delay, x, y, level int) {
	s.graphics = append(s.graphics, graphicSend{id, height, delay, x, y, level})
}
func (s *fakeSession) SendCameraUnlock(unlock bool) {
	s.cameraUnlocks = append(s.cameraUnlocks, unlock)
}
func (s *fakeSession) SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	s.cameraShakes = append(s.cameraShakes, [4]int{slot, randomAmplitude, sineAmplitude, sineFrequency})
}
func (s *fakeSession) SendSound(soundID, volume, delay int) {
	s.sounds = append(s.sounds, [3]int{soundID, volume, delay})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, [3]int{soundID, volume, delay})
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) IsChatboxInterface(groupID int) bool {
	return s.chatboxGroup == groupID
}
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }

func (s *fakeSession) SendPacket(packet []byte) {
	s.packets = append(s.packets, append([]byte(nil), packet...))
}
func (s *fakeSession) MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	mount := &session.SubInterfaceMount{}
	s.mounts = append(s.mounts, mountSend{targetUID, groupID, typ, options, mount})
	return mount
}
func (s *fakeSession) CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool {
	s.closedMounts = append(s.closedMounts, mount)
	return true
}
func (s *fakeSession) SendTabInterface(tabID, interfaceID int) {
	s.tabInterfaces = append(s.tabInterfaces, struct{ tab, group int }{tabID, interfaceID})
}
func (s *fakeSession) SendGameframeTabSetup(group int) { s.tabSetups = append(s.tabSetups, group) }
func (s *fakeSession) SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion) {
	s.cameraMoves = append(s.cameraMoves, cameraSend{x, y, height, motion})
}
func (s *fakeSession) SendCameraLookAt(x, y, height int, motion protocol.CameraMotion) {
	s.cameraLooks = append(s.cameraLooks, cameraSend{x, y, height, motion})
}
func (s *fakeSession) SendCameraReset() { s.cameraResets++ }
func (s *fakeSession) SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int) {
	s.projectiles = append(s.projectiles, projectileSend{start, end, speed, projectileID})
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendObjectAnimation(objID, x, y, z, objType, objFace, animID int) {
	s.objectAnims = append(s.objectAnims, struct{ objID, x, y, z, typ, face, anim int }{objID, x, y, z, objType, objFace, animID})
}
func (s *fakeSession) SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot) {
	s.inventories = append(s.inventories, struct {
		id, capacity int
		slots        []protocol.ItemSlot
	}{inventoryID, capacity, append([]protocol.ItemSlot(nil), slots...)})
}
func (s *fakeSession) SendInterfaceAngle(uid, angleX, angleY, zoom int) {
	s.angles = append(s.angles, [4]int{uid, angleX, angleY, zoom})
}
func (s *fakeSession) SendInterfaceDisplayState(uid int, hide bool) {
	s.displayStates = append(s.displayStates, struct {
		uid  int
		hide bool
	}{uid, hide})
}

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if m == want {
			return true
		}
	}
	return false
}

func (s *fakeSession) stringAt(uid int) (string, bool) {
	for _, send := range s.strings {
		if send.uid == uid {
			return send.text, true
		}
	}
	return "", false
}

func (s *fakeSession) scriptIDs() []int {
	var out []int
	for _, send := range s.scripts {
		out = append(out, send.id)
	}
	return out
}

// fakeItemDefs marks coins stackable (the thieving
// precedent); without definitions every item takes a
// slot and the 180-coin reward cannot stack.
type fakeItemDefs struct{}

func (fakeItemDefs) IsStackable(id int) bool {
	// Coins, steel nails (Dragon Slayer I's repair) and
	// mithril seeds (Waterfall Quest reward).
	return id == coinsItemID || id == dsSteelNailsItemID || id == wfMithrilSeeds
}
func (fakeItemDefs) IsNoted(id int) bool          { return false }
func (fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (fakeItemDefs) Requirements(id int) []int    { return nil }
func (fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (fakeItemDefs) IsTradeable(id int) bool      { return false }
func (fakeItemDefs) IsSellable(id int) bool       { return false }
func (fakeItemDefs) IsDropable(id int) bool       { return false }
func (fakeItemDefs) UnNote(id int) int            { return id }
func (fakeItemDefs) PlaceholderID(id int) int     { return -1 }

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 2952, Y: 3451, Z: 0})
	p.SetRegistered(true)
	p.SetItemDefinitions(fakeItemDefs{})
	session := newFakeSession()
	p.Session = session
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 10)
	return p, session
}

type emittedEvent struct {
	name    string
	payload any
}

// harness is one loaded hub holding a fresh quest
// runtime, with a recording emit and a fake dialogue
// playback answering npc-dialogue:start.
type harness struct {
	rt      *runtime
	hub     *plugins.Hub
	tasks   *game.TaskManager
	emitted []emittedEvent
	// Scene-quest recording (phase 78 batch 2): actors
	// spawned/removed and locs registered through the hub.
	spawned []*game.NPC
	removed []*game.NPC
	objects []plugins.GameObject
	// startHandled answers npc-dialogue:start (the
	// playback stand-in): nil leaves requests unhandled.
	startHandled func(*game.StartNamedRequest)
	// prompts is the multi-chatbox prompt registry
	// (the Restless Ghost skull drop confirm).
	prompts *game.MultiChatboxPrompt
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{rt: newRuntime(), tasks: game.NewTaskManager()}
	h.rt.tasks = h.tasks
	h.rt.npcName = func(id int, p *game.Player) string {
		if id == doricNPCID {
			return "Doric"
		}
		return ""
	}
	playback := plugins.Plugin{
		Name: "FakePlayback",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if req, ok := payload.(*game.StartNamedRequest); ok && h.startHandled != nil {
					h.startHandled(req)
				}
			})
			// Record lamp opens (X Marks the Spot's own
			// lamp rides xpreward:open; no xpreward plugin
			// in the harness).
			api.OnCustomEvent("xpreward:open", func(payload any) {
				h.emitted = append(h.emitted, emittedEvent{name: "xpreward:open", payload: payload})
			})
			// Record quest-lamp grants (Romeo & Juliet's
			// antique lamp; no quest-lamps plugin here).
			api.OnCustomEvent("quest-lamps:give", func(payload any) {
				h.emitted = append(h.emitted, emittedEvent{name: "quest-lamps:give", payload: payload})
			})
		},
	}
	h.hub = plugins.NewHub(
		[]plugins.Plugin{h.rt.plugin(), playback},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true},
	)
	h.hub.SetTaskManager(h.tasks)
	h.prompts = game.NewMultiChatboxPrompt(nil)
	h.hub.SetMultiChatboxPrompt(h.prompts)
	h.hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		h.spawned = append(h.spawned, npc)
		return npc
	})
	h.hub.SetNpcRemover(func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		npc.SetRegistered(false)
		return true
	})
	h.hub.SetObjectManager(harnessObjectManager{h: h})
	h.hub.Load()
	orig := h.rt.emit
	h.rt.emit = func(name string, payload any) {
		h.emitted = append(h.emitted, emittedEvent{name: name, payload: payload})
		if orig != nil {
			orig(name, payload)
		}
	}
	return h
}

// harnessObjectManager records scene loc registrations.
type harnessObjectManager struct{ h *harness }

func (m harnessObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.h.objects = append(m.h.objects, obj)
}
func (m harnessObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {}
func (m harnessObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {}
func (m harnessObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject     { return nil }
func (m harnessObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject  { return nil }
func (m harnessObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return nil
}
func (m harnessObjectManager) Exists(id int, loc game.Location) bool { return false }
func (m harnessObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m harnessObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return nil
}
func (m harnessObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return false
}
func (m harnessObjectManager) ExistsObject(obj plugins.GameObject) bool { return false }
func (m harnessObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return nil
}
func (m harnessObjectManager) RemovePluginObjects() int             { return 0 }
func (m harnessObjectManager) RemovedObjects() []plugins.GameObject { return nil }

// processTicks advances the harness task manager.
func (h *harness) processTicks(cycles int) {
	for cycle := int64(1); cycle <= int64(cycles); cycle++ {
		h.tasks.Process(cycle)
	}
}

func (h *harness) findEmitted(name string) []any {
	var out []any
	for _, ev := range h.emitted {
		if ev.name == name {
			out = append(out, ev.payload)
		}
	}
	return out
}

func (h *harness) dorics(t *testing.T) *Quest {
	t.Helper()
	quest := h.rt.questByKey("dorics_quest")
	if quest == nil {
		t.Fatal("dorics_quest not registered")
	}
	return quest
}

// processTasks runs the task manager a few cycles.
func (h *harness) processTasks() {
	for cycle := int64(1); cycle <= 4; cycle++ {
		h.tasks.Process(cycle)
	}
}

// fixtureMetadata builds a small quest table: Doric's
// Quest (id 11, released), an unreleased quest, a
// miniquest, and a subquest of Doric's.
func fixtureMetadata() *Metadata {
	meta := &Metadata{
		byName:  map[string]*Row{},
		byID:    map[int]*Row{},
		byRowID: map[int]*Row{},
	}
	add := func(row *Row) {
		meta.rows = append(meta.rows, row)
		meta.byName[normalizeQuestName(row.DisplayName)] = row
		meta.byRowID[row.RowID] = row
		if row.ID >= 0 {
			meta.byID[row.ID] = row
			if !meta.hasMaxID || row.ID > meta.maxID {
				meta.maxID, meta.hasMaxID = row.ID, true
			}
		}
	}
	add(&Row{RowID: 100, ID: 11, DisplayName: "Doric's Quest", Type: 0,
		EndState: 100, EndStatePresent: true, QuestPoints: 1,
		StartCoord: 48369018, StartCoordPresent: true, MapElement: 726, MapElementPresent: true})
	add(&Row{RowID: 101, ID: 12, DisplayName: "Unreleased Quest", Type: 0,
		ReleaseType: 0, ReleaseTypePresent: true, QuestPoints: 5})
	add(&Row{RowID: 102, ID: 13, DisplayName: "A Miniquest", Type: 1, QuestPoints: 0})
	add(&Row{RowID: 103, ID: 14, DisplayName: "Doric Subquest", Type: 0,
		ParentQuest: []int{100}, QuestPoints: 2})
	return meta
}

// ---- stage semantics ----

func TestStageThresholds(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("stage")
	quest := h.dorics(t)
	if quest.IsStarted(p) || quest.IsComplete(p) {
		t.Fatal("fresh player started/complete")
	}
	quest.SetStage(p, 9)
	if quest.IsStarted(p) {
		t.Fatal("stage 9 started (threshold 10)")
	}
	quest.SetStage(p, 10)
	if !quest.IsStarted(p) || quest.IsComplete(p) {
		t.Fatal("stage 10 should be started, not complete")
	}
	quest.SetStage(p, 100)
	if !quest.IsComplete(p) {
		t.Fatal("stage 100 should be complete")
	}
	// Attribute kinds: a JSON-round-tripped float reads.
	p.SetAttribute(stageAttribute("dorics_quest"), float64(42))
	if got := quest.GetStage(p); got != 42 {
		t.Fatalf("float stage = %d, want 42", got)
	}
	p.SetAttribute(stageAttribute("dorics_quest"), "junk")
	if got := quest.GetStage(p); got != 0 {
		t.Fatalf("junk stage = %d, want 0", got)
	}
}

func TestSetStageSendsAndEmits(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("setstage")
	quest := h.dorics(t)
	quest.SetStage(p, 10)
	if got := session.GetVarp(doricsVarp); got != 10 {
		t.Fatalf("varp 31 = %d, want 10", got)
	}
	changed := h.findEmitted("quest:stage-changed")
	if len(changed) != 1 {
		t.Fatalf("stage-changed emits = %d, want 1", len(changed))
	}
	event, ok := changed[0].(*game.QuestStageChangedEvent)
	if !ok || event.Key != "dorics_quest" || event.Stage != 10 || event.Player != p {
		t.Fatalf("stage-changed payload = %#v", changed[0])
	}
	// The list refresh sent row flags for the fixture range.
	found := false
	for _, f := range session.flags {
		if f.uid == questListEntryUID && f.from == 0 && f.to == 14 && f.flags == questListEntryFlag {
			found = true
		}
	}
	if !found {
		t.Fatalf("list flags not sent: %+v", session.flags)
	}
}

// ---- complete() ----

func TestCompleteFlow(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("complete")
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageStarted)
	h.emitted = nil
	if !quest.Complete(p, CompleteOptions{}) {
		t.Fatal("complete returned false")
	}
	if got := quest.GetStage(p); got != doricsStageDone {
		t.Fatalf("stage = %d, want 100", got)
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("varp 101 = %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(coinsItemID); got != doricsCoinsReward {
		t.Fatalf("coins = %d, want 180", got)
	}
	if got := p.Skills().Experience(game.SkillMining); got != doricsMiningXP {
		t.Fatalf("mining xp = %d, want 1300", got)
	}
	if len(session.jingles) != 1 || session.jingles[0] != doricsJingle {
		t.Fatalf("jingles = %v, want [154]", session.jingles)
	}
	if !session.hasMessage("Congratulations, you've completed a quest: <col=081190>Doric's Quest</col>") {
		t.Fatalf("completion message missing: %v", session.messages)
	}
	completed := h.findEmitted("quest:completed")
	if len(completed) != 1 {
		t.Fatalf("quest:completed emits = %d, want 1", len(completed))
	}
	// The scroll is deferred: nothing opened yet.
	if len(session.interfaces) != 0 {
		t.Fatalf("scroll opened immediately: %v", session.interfaces)
	}
	h.processTasks()
	if len(session.interfaces) != 1 || session.interfaces[0] != completedGroup {
		t.Fatalf("scroll interface = %v, want [153]", session.interfaces)
	}
	if text, _ := session.stringAt((completedGroup << 16) | completedTitleChild); text != "Congratulations!" {
		t.Fatalf("scroll title = %q", text)
	}
	if text, _ := session.stringAt((completedGroup << 16) | completedNameChild); text != "You have completed Doric's Quest!" {
		t.Fatalf("scroll name = %q", text)
	}
	if text, _ := session.stringAt((completedGroup << 16) | completedPointsChild); text != "Quest points: 1" {
		t.Fatalf("scroll points = %q", text)
	}
	if len(session.items) != 1 || session.items[0].itemID != steelPickaxeItemID {
		t.Fatalf("scroll item = %+v, want steel pickaxe", session.items)
	}
	wantLines := []string{"You are awarded:", "1 Quest Point", "1,300 Mining XP", "Use of Doric's anvils"}
	for i, want := range wantLines {
		text, _ := session.stringAt((completedGroup << 16) | (completedFirstLine + i))
		if text != want {
			t.Fatalf("scroll line %d = %q, want %q", i, text, want)
		}
	}
	// Idempotent: a second complete is a no-op.
	if quest.Complete(p, CompleteOptions{}) {
		t.Fatal("second complete returned true")
	}
	if got := session.GetVarp(questPointsVarp); got != 1 {
		t.Fatalf("varp 101 after re-complete = %d, want 1", got)
	}
}

func TestCompleteOptions(t *testing.T) {
	h := newHarness(t)
	p, session := newTestPlayer("options")
	quest := h.dorics(t)
	no := false
	if !quest.Complete(p, CompleteOptions{Experience: &no, Scroll: &no, Announce: &no}) {
		t.Fatal("complete returned false")
	}
	if !quest.ExperienceWithheld(p) {
		t.Fatal("experience not withheld")
	}
	if len(session.jingles) != 0 {
		t.Fatalf("jingles = %v, want none", session.jingles)
	}
	if session.hasMessage("Congratulations, you've completed a quest: <col=081190>Doric's Quest</col>") {
		t.Fatal("announce sent despite announce:false")
	}
	h.processTasks()
	if len(session.interfaces) != 0 {
		t.Fatalf("scroll opened despite scroll:false: %v", session.interfaces)
	}
	// The withheld list survives the []any save shape.
	p.SetAttribute(experienceWithheldAttribute, []any{"dorics_quest"})
	if !quest.ExperienceWithheld(p) {
		t.Fatal("withheld lost on []any shape")
	}
}

func TestGiveRewardOverflow(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("overflow")
	// Fill the inventory with unstackable junk.
	for i := 0; i < game.InventoryCapacity; i++ {
		p.Inventory().Add(game.NewItem(1265, 1), true)
	}
	var dropped []game.Item
	old := game.Hooks.DropGroundItem
	game.Hooks.DropGroundItem = func(item game.Item, loc game.Location, owner *game.Player) {
		dropped = append(dropped, item)
	}
	defer func() { game.Hooks.DropGroundItem = old }()
	giveReward(p, coinsItemID, 180)
	if len(dropped) != 1 || dropped[0].ID() != coinsItemID || dropped[0].Amount() != 180 {
		t.Fatalf("dropped = %+v, want 180 coins on the floor", dropped)
	}
	_ = h
}

// ---- answerers ----

func TestAnswerersTyped(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("answer")
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageStarted)

	complete := &game.QuestStateRequest{Player: p, Key: "dorics_quest"}
	h.rt.answerIsComplete(complete)
	if !complete.Answered || complete.Complete {
		t.Fatalf("is-complete = %+v, want answered false", complete)
	}
	started := &game.QuestStateRequest{Player: p, Key: "dorics_quest"}
	h.rt.answerIsStarted(started)
	if !started.Answered || !started.Started {
		t.Fatalf("is-started = %+v, want answered true", started)
	}
	stage := &game.QuestStageRequest{Player: p, Key: "dorics_quest"}
	h.rt.answerGetStage(stage)
	if !stage.Answered || stage.Stage != doricsStageStarted {
		t.Fatalf("get-stage = %+v, want 10", stage)
	}
	// Unregistered quest: unanswered (fail closed at readers).
	unknown := &game.QuestStateRequest{Player: p, Key: "song_of_the_elves"}
	h.rt.answerIsComplete(unknown)
	if unknown.Answered {
		t.Fatal("song_of_the_elves answered; must stay unanswered")
	}
	// Already answered (runecrafting's rune_mysteries): untouched.
	pre := &game.QuestStateRequest{Player: p, Key: "dorics_quest", Answered: true, Complete: true}
	h.rt.answerIsComplete(pre)
	if !pre.Complete {
		t.Fatal("pre-answered request overwritten")
	}
}

func TestAnswerersMap(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("mapanswer")
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageDone)

	byKey := map[string]any{"player": p, "key": "dorics_quest", "complete": false}
	h.rt.answerIsComplete(byKey)
	if byKey["complete"] != true {
		t.Fatalf("map key answer = %v, want true", byKey["complete"])
	}
	byName := map[string]any{"player": p, "name": "the Doric's Quest!", "stage": 0}
	h.rt.answerGetStage(byName)
	if byName["stage"] != doricsStageDone {
		t.Fatalf("map name answer = %v, want 100", byName["stage"])
	}
	unknown := map[string]any{"player": p, "key": "legends_quest", "complete": false}
	h.rt.answerIsComplete(unknown)
	if unknown["complete"] != false {
		t.Fatal("unknown map quest answered")
	}
}

func TestQuestShopPicker(t *testing.T) {
	h := newHarness(t)
	p, _ := newTestPlayer("shop")
	quest := h.dorics(t)
	pick := func(shops ...string) string {
		event := &game.NpcDialogueShopEvent{Player: p, Shops: shops}
		h.rt.pickQuestShopVersion(event)
		if event.Shop == nil {
			return ""
		}
		return *event.Shop
	}
	shops := []string{"General (Doric's Quest)", "General (Before Doric's Quest)", "General (During Doric's Quest)", "General (After Doric's Quest)"}
	if got := pick(shops...); got != "General (Before Doric's Quest)" {
		t.Fatalf("not started pick = %q", got)
	}
	quest.SetStage(p, doricsStageStarted)
	// First applying version wins: "Before" still
	// applies while started-not-complete.
	if got := pick(shops...); got != "General (Before Doric's Quest)" {
		t.Fatalf("started pick = %q", got)
	}
	if got := pick("General (During Doric's Quest)", "General (After Doric's Quest)"); got != "General (During Doric's Quest)" {
		t.Fatalf("during pick = %q", got)
	}
	quest.SetStage(p, doricsStageDone)
	if got := pick(shops...); got != "General (Doric's Quest)" {
		t.Fatalf("complete pick = %q (plain version first)", got)
	}
	if got := pick("General (After Doric's Quest)"); got != "General (After Doric's Quest)" {
		t.Fatalf("after pick = %q", got)
	}
	// A shop already picked stays.
	set := "Preset"
	event := &game.NpcDialogueShopEvent{Player: p, Shops: shops, Shop: &set}
	h.rt.pickQuestShopVersion(event)
	if *event.Shop != "Preset" {
		t.Fatal("preset shop overwritten")
	}
}

// ---- login flow + header stats ----

func TestLoginFlow(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("login")
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageDone)
	session.varps, session.varbits, session.flags = nil, nil, nil

	h.rt.holdLoginQuestList(&plugins.PlayerLoginEvent{Player: p, Username: "login"})
	h.rt.loginHeaderStats(&plugins.PlayerLoginEvent{Player: p, Username: "login"})
	h.rt.loginQuestVarps(&plugins.PlayerLoginEvent{Player: p, Username: "login"})
	// A refresh during the hold sends no flags yet.
	h.rt.refreshQuestList(p, false)
	if len(session.flags) != 0 {
		t.Fatalf("flags sent during hold: %+v", session.flags)
	}
	if got := session.GetVarp(doricsVarp); got != doricsStageDone {
		t.Fatalf("login varp 31 = %d, want 100", got)
	}
	h.rt.sendLoginQuestList(p)
	if len(session.flags) != 1 {
		t.Fatalf("flags after bootstrap = %+v, want one range", session.flags)
	}
	// Header stats: varp 101 = 0 (points never granted by
	// setStage), 1782 = 1+0+2 (released rows; unreleased
	// excluded), 6347 = 1 (Doric complete by client varp),
	// 11877 = 1 (main rows), 14162 = 0.
	if got := session.GetVarbit(questPointsTotalVarbit); got != 3 {
		t.Fatalf("1782 = %d, want 3", got)
	}
	if got := session.GetVarbit(questsCompletedVarbit); got != 1 {
		t.Fatalf("6347 = %d, want 1", got)
	}
	if got := session.GetVarbit(questsTotalVarbit); got != 1 {
		t.Fatalf("11877 = %d, want 1", got)
	}
	if got := session.GetVarbit(miniquestsCompletedVarbit); got != 0 {
		t.Fatalf("14162 = %d, want 0", got)
	}
	// Logout releases the hold state.
	h.rt.releaseLoginQuestList(&plugins.PlayerLogoutEvent{Player: p})
	if _, held := h.rt.loginHold[p]; held {
		t.Fatal("hold survived logout")
	}
}

// ---- row actions / journal / overview ----

func rowAction(p *game.Player, slot, op int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: questListEntryUID,
		Slot: slot, HasSlot: true, OpID: op, HasOpID: true,
	}
}

func TestRowActionJournalComplete(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("journal")
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageDone)
	h.rt.questListAction(rowAction(p, 11, 2))
	if len(session.subs) != 1 || session.subs[0].group != journalGroup {
		t.Fatalf("journal mount = %+v", session.subs)
	}
	if got := session.GetVarp(latestQuestJournal); got != 100 {
		t.Fatalf("varp 3679 = %d, want row 100", got)
	}
	if got := session.GetVarp(varpQJLines); got != 5 {
		t.Fatalf("varp 4398 = %d, want 5 lines", got)
	}
	title, _ := session.stringAt((journalGroup << 16) | journalTitleChild)
	if title != "<col=7f0000>Doric's Quest</col>" {
		t.Fatalf("journal title = %q", title)
	}
	line0, _ := session.stringAt((journalGroup << 16) | journalFirstLine)
	if line0 != "<str>I have spoken to Doric.</str>" {
		t.Fatalf("journal line 0 = %q", line0)
	}
	line4, _ := session.stringAt((journalGroup << 16) | (journalFirstLine + 4))
	if line4 != "<col=ff0000>QUEST COMPLETE!</col>" {
		t.Fatalf("journal line 4 = %q", line4)
	}
	ids := session.scriptIDs()
	if len(ids) != 2 || ids[0] != scriptQJReset || ids[1] != scriptQJScroll {
		t.Fatalf("journal scripts = %v", ids)
	}
}

func TestRowActionOverviewAndView(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("overview")
	// Not started: OP2 opens the overview (start sentence
	// from the journal's wrapped line).
	h.rt.questListAction(rowAction(p, 11, 2))
	if len(session.subs) != 1 || session.subs[0].group != overviewGroup {
		t.Fatalf("overview mount = %+v", session.subs)
	}
	if len(session.scripts) != 1 || session.scripts[0].id != scriptOverviewSetup {
		t.Fatalf("overview scripts = %+v", session.scripts)
	}
	args := session.scripts[0].args
	if len(args) != 10 {
		t.Fatalf("overview args = %d, want 10", len(args))
	}
	// The start sentence: journal lines joined, </col> -> navy.
	want := "speaking to <col=800000>Doric<col=000080> who is <col=800000>north of Falador<col=000080>."
	if args[1].StringValue() != want {
		t.Fatalf("start sentence = %q, want %q", args[1].StringValue(), want)
	}
	// OP1 while started still views the overview.
	quest := h.dorics(t)
	quest.SetStage(p, doricsStageStarted)
	session.subs, session.scripts = nil, nil
	h.rt.questListAction(rowAction(p, 11, 1))
	if len(session.subs) != 1 || session.subs[0].group != overviewGroup {
		t.Fatalf("OP1 view mount = %+v, want overview", session.subs)
	}
	// OP1 with start text in the data file (Cook's
	// Assistant row added on the fly).
	meta := fixtureMetadata()
	meta.rows = append(meta.rows, &Row{RowID: 200, ID: 30, DisplayName: "Cook's Assistant"})
	meta.byID[30] = meta.rows[len(meta.rows)-1]
	h.rt.metadata = meta
	session.subs, session.scripts = nil, nil
	h.rt.questListAction(rowAction(p, 30, 1))
	if len(session.scripts) != 1 || session.scripts[0].args[1].StringValue() != questStartText["Cook's Assistant"] {
		t.Fatalf("cook overview = %+v", session.scripts)
	}
}

func TestRowActionMapAndWiki(t *testing.T) {
	h := newHarness(t)
	h.rt.metadata = fixtureMetadata()
	p, session := newTestPlayer("mapwiki")
	h.rt.questListAction(rowAction(p, 11, 3))
	if session.mapToggles != 1 {
		t.Fatalf("map toggles = %d, want 1", session.mapToggles)
	}
	if len(session.scripts) != 1 || session.scripts[0].id != scriptWorldMapMark {
		t.Fatalf("map scripts = %+v", session.scripts)
	}
	args := session.scripts[0].args
	if args[1].IntValue() != 48369018 || args[2].IntValue() != 726 {
		t.Fatalf("map args = %+v", args)
	}
	session.scripts = nil
	h.rt.questListAction(rowAction(p, 11, 5))
	if len(session.scripts) != 1 || session.scripts[0].id != scriptWikiLookup {
		t.Fatalf("wiki scripts = %+v", session.scripts)
	}
	if got := session.scripts[0].args[4].StringValue(); got != "Doric's Quest/Quick guide" {
		t.Fatalf("wiki arg = %q", got)
	}
	// Unreleased row and out-of-range op do nothing.
	session.scripts = nil
	h.rt.questListAction(rowAction(p, 12, 2))
	h.rt.questListAction(rowAction(p, 11, 6))
	if len(session.scripts) != 0 || len(session.subs) != 0 {
		t.Fatal("unreleased/op6 action produced output")
	}
}

func TestJournalTextAndStartSentence(t *testing.T) {
	if got := journalText("I have spoken to <col=800000>Doric</col>."); got != "<col=000080>I have spoken to <col=800000>Doric<col=000080>." {
		t.Fatalf("journalText = %q", got)
	}
	if got := journalText("<str>done</str>"); got != "<str>done</str>" {
		t.Fatalf("journalText struck = %q", got)
	}
	if got := journalText(""); got != "" {
		t.Fatalf("journalText empty = %q", got)
	}
	row := &Row{DisplayName: "Doric's Quest"}
	lines := []string{"I can start this quest by speaking to", "<col=800000>Doric</col> who is <col=800000>north of Falador</col>."}
	if got := startSentence(row, lines); got != "speaking to <col=800000>Doric<col=000080> who is <col=800000>north of Falador<col=000080>." {
		t.Fatalf("startSentence = %q", got)
	}
	if got := startSentence(row, []string{"Nothing here."}); got != "" {
		t.Fatalf("startSentence none = %q", got)
	}
	cook := &Row{DisplayName: "Cook's Assistant"}
	if got := startSentence(cook, nil); got != questStartText["Cook's Assistant"] {
		t.Fatalf("startSentence data file = %q", got)
	}
}

func TestRewardLines(t *testing.T) {
	h := newHarness(t)
	quest := h.dorics(t)
	got := rewardLines(quest)
	want := []string{"You are awarded:", "1 Quest Point", "1,300 Mining XP", "Use of Doric's anvils"}
	if len(got) != len(want) {
		t.Fatalf("rewardLines = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rewardLines[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if groupThousands(1234567) != "1,234,567" || groupThousands(0) != "0" || groupThousands(-42) != "-42" {
		t.Fatal("groupThousands wrong")
	}
}

// ---- scroll deferral ----

func TestScrollWaitsForChatbox(t *testing.T) {
	h := newHarness(t)
	p, session := newTestPlayer("scrollwait")
	quest := h.dorics(t)
	p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(game.NewPlayerDialogue(0, "Hi.")))
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("dialogue manager did not activate")
	}
	quest.Complete(p, CompleteOptions{})
	h.processTasks()
	if len(session.interfaces) != 0 {
		t.Fatal("scroll opened while dialogue active")
	}
	p.GetDialogueManager().Reset()
	h.processTasks()
	if len(session.interfaces) != 1 || session.interfaces[0] != completedGroup {
		t.Fatalf("scroll after dialogue = %v", session.interfaces)
	}
}

func TestScrollSkipsUnregistered(t *testing.T) {
	h := newHarness(t)
	p, session := newTestPlayer("scrollskip")
	quest := h.dorics(t)
	quest.Complete(p, CompleteOptions{})
	p.SetRegistered(false)
	h.processTasks()
	if len(session.interfaces) != 0 {
		t.Fatal("scroll opened for unregistered player")
	}
}

// ---- ::quest ----

func TestQuestCommand(t *testing.T) {
	h := newHarness(t)
	p, session := newTestPlayer("cmd")
	quest := h.dorics(t)
	run := func(parts ...string) {
		session.messages = nil
		if !h.rt.questCommand(&game.CommandEvent{Player: p, Parts: append([]string{"quest"}, parts...)}) {
			t.Fatalf("command %v returned false", parts)
		}
	}
	run()
	if !session.hasMessage(questCommandUsage) {
		t.Fatalf("usage = %v", session.messages)
	}
	run("nope")
	if !session.hasMessage(`No quest matches "nope".`) {
		t.Fatalf("no match = %v", session.messages)
	}
	run("doric")
	if !session.hasMessage("Doric's Quest: stage 0 (not started; completes at 100).") {
		t.Fatalf("describe = %v", session.messages)
	}
	run("dorics_quest", "10")
	if quest.GetStage(p) != 10 {
		t.Fatalf("stage after set = %d", quest.GetStage(p))
	}
	run("Doric's Quest", "complete")
	if !quest.IsComplete(p) || session.GetVarp(questPointsVarp) != 1 {
		t.Fatal("complete via command failed")
	}
	run("doric", "complete")
	if !session.hasMessage("Doric's Quest is already complete.") {
		t.Fatalf("already complete = %v", session.messages)
	}
	run("doric", "reset")
	if quest.GetStage(p) != 0 || session.GetVarp(questPointsVarp) != 0 {
		t.Fatalf("reset: stage %d points %d, want 0/0", quest.GetStage(p), session.GetVarp(questPointsVarp))
	}
	if !strings.Contains(session.messages[len(session.messages)-1], "stage 0") {
		t.Fatalf("reset describe = %v", session.messages)
	}
}
