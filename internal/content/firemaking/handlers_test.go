// Firemaking behaviour tests (fixtures only, no live server).
package firemaking

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// ---- fixtures ----

type typedMessage struct {
	chatType int
	message  string
}

// fakeSession is a minimal DialogueSender + ChatMessageSender
// + SoundSender + CreationMenuSender for the handler tests:
// it embeds the (nil) SessionPort interface to satisfy the
// Player.Session field type and records messages, sounds,
// graphics, and the last creation menu (the prayer
// fakeSession precedent, extended with the creation-menu and
// graphic sends Firemaking uses).
type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	typed     []typedMessage
	sounds    []int
	graphics  []int
	menu      *game.CreationMenu
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(string, int)                         {}
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)             {}
func (s *fakeSession) SendInterfaceScript(int)                        {}
func (s *fakeSession) SendInterfaceRemoval()                          { s.chatboxID = -1 }
func (s *fakeSession) SendDestination(x, y int)                       {}
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }
func (s *fakeSession) SendCreationMenu(menu *game.CreationMenu, itemName func(id int) string, lastItem int, hasLastItem bool) {
	s.menu = menu
}
func (s *fakeSession) CloseCreationMenu() { s.menu = nil }
func (s *fakeSession) SendGraphic(graphicID, height, delay, x, y, level int) {
	s.graphics = append(s.graphics, graphicID)
}
func (s *fakeSession) IsOpen() bool { return true }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasTyped(chatType int, want string) bool {
	for _, m := range s.typed {
		if m.chatType == chatType && strings.Contains(m.message, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasSound(id int) bool {
	for _, got := range s.sounds {
		if got == id {
			return true
		}
	}
	return false
}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillFiremaking, 1)
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func give(p *game.Player, id, amount int) {
	for i := 0; i < amount; i++ {
		p.Inventory().Add(game.NewItem(id, 1), true)
	}
}

func slotOf(p *game.Player, id int) int {
	for i, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			return i
		}
	}
	return -1
}

func countItem(p *game.Player, id int) int {
	n := 0
	for _, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			n += item.Amount()
		}
	}
	return n
}

func firemakingXP(p *game.Player) int { return p.Skills().Experience(game.SkillFiremaking) }

// fakeObjectDef is a plugins.ObjectDefinition naming one
// object, with a controllable clipped-decoration flag.
type fakeObjectDef struct {
	id      int
	name    string
	clipped bool
}

func (d fakeObjectDef) ID() int                { return d.id }
func (d fakeObjectDef) Name() string           { return d.name }
func (d fakeObjectDef) SizeX() int             { return 1 }
func (d fakeObjectDef) SizeY() int             { return 1 }
func (d fakeObjectDef) BlockingMask() int      { return 0 }
func (d fakeObjectDef) Interactions() []string { return nil }
func (d fakeObjectDef) IsClippedDecoration() bool {
	return d.clipped
}

// fakeObjectManager is a minimal plugins.ObjectManagerAPI
// recording registrations, with seeded map originals for
// the MapObjectsAt half of the tile-block rule (the doors
// fakeObjectManager precedent, extended with a Definition
// lookup).
type fakeObjectManager struct {
	registered []plugins.GameObject
	seeded     map[game.Location][]plugins.GameObject
	defs       map[int]fakeObjectDef
}

func newFakeObjectManager() *fakeObjectManager {
	return &fakeObjectManager{
		seeded: make(map[game.Location][]plugins.GameObject),
		defs:   make(map[int]fakeObjectDef),
	}
}

func (m *fakeObjectManager) seed(obj plugins.GameObject) {
	m.seeded[obj.Location()] = append(m.seeded[obj.Location()], obj)
}

func (m *fakeObjectManager) Register(obj plugins.GameObject, playerUpdate bool) {
	m.registered = append(m.registered, obj)
}

func (m *fakeObjectManager) Deregister(obj plugins.GameObject, playerUpdate bool) {
	kept := m.registered[:0]
	for _, r := range m.registered {
		if r == obj {
			continue
		}
		kept = append(kept, r)
	}
	m.registered = kept
}

func (m *fakeObjectManager) ReplaceInPlace(outgoing, incoming plugins.GameObject) {
	m.Deregister(outgoing, true)
	m.Register(incoming, true)
}

func (m *fakeObjectManager) ObjectsAt(loc game.Location) []plugins.GameObject {
	var out []plugins.GameObject
	for _, r := range m.registered {
		if r.Location() == loc {
			out = append(out, r)
		}
	}
	return out
}

func (m *fakeObjectManager) MapObjectsAt(loc game.Location) []plugins.GameObject {
	out := append([]plugins.GameObject(nil), m.seeded[loc]...)
	return append(out, m.ObjectsAt(loc)...)
}

func (m *fakeObjectManager) ObjectsInRegion(regionX, regionY int) []plugins.GameObject {
	return append([]plugins.GameObject(nil), m.registered...)
}

func (m *fakeObjectManager) Exists(id int, loc game.Location) bool {
	return len(m.ObjectsAt(loc)) > 0
}

func (m *fakeObjectManager) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range m.seeded[loc] {
		if obj.ID() == id {
			return obj
		}
	}
	for _, obj := range m.registered {
		if obj.ID() == id && obj.Location() == loc {
			return obj
		}
	}
	return nil
}

func (m *fakeObjectManager) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return m.Get(id, loc)
}

func (m *fakeObjectManager) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return m.Get(id, loc) != nil
}

func (m *fakeObjectManager) ExistsObject(obj plugins.GameObject) bool {
	if obj == nil {
		return false
	}
	return m.Get(obj.ID(), obj.Location()) == obj
}

func (m *fakeObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	if d, ok := m.defs[id]; ok {
		return d
	}
	return nil
}

func (m *fakeObjectManager) RemovePluginObjects() int { return 0 }
func (m *fakeObjectManager) RemovedObjects() []plugins.GameObject {
	return nil
}

func (m *fakeObjectManager) hasRegistered(id int, loc game.Location) bool {
	for _, r := range m.registered {
		if r.ID() == id && r.Location() == loc {
			return true
		}
	}
	return false
}

// fakeGroundStore is a slice-backed ground-item world for
// the package-level ground seams.
type fakeGroundStore struct {
	items []*game.ItemOnGround
}

func (s *fakeGroundStore) get(owner string, itemID int, loc game.Location) *game.ItemOnGround {
	for _, it := range s.items {
		if it == nil || it.PendingRemoval || it.ItemID != itemID {
			continue
		}
		if !it.Position.Equals(loc) {
			continue
		}
		if owner == "" {
			if it.Owner != "" {
				continue
			}
		} else if it.Owner != owner {
			continue
		}
		return it
	}
	return nil
}

func (s *fakeGroundStore) register(item *game.ItemOnGround) {
	s.items = append(s.items, item)
}

func (s *fakeGroundStore) deregister(item *game.ItemOnGround) {
	for i, it := range s.items {
		if it == item {
			s.items = append(s.items[:i], s.items[i+1:]...)
			return
		}
	}
}

// installGroundSeams installs the fake ground store on the
// package-level seams and restores the uninstalled state
// afterwards.
func installGroundSeams(t *testing.T, store *fakeGroundStore) {
	t.Helper()
	SetRegisterGroundItem(store.register)
	SetDeregisterGroundItem(store.deregister)
	SetGetGroundItem(store.get)
	t.Cleanup(func() {
		SetRegisterGroundItem(nil)
		SetDeregisterGroundItem(nil)
		SetGetGroundItem(nil)
	})
}

// newTestFiremaking builds an instance over fixture tables
// with a fake object manager, a fake ground store, an
// always-succeeding roll, and a 150-tick fire lifetime.
func newTestFiremaking(t *testing.T) (*firemaking, *fakeGroundStore, *fakeObjectManager) {
	t.Helper()
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	objects := newFakeObjectManager()
	f.objects = objects
	f.randFloat = func() float64 { return 0 }
	f.rollLifetime = func() int { return 150 }
	store := &fakeGroundStore{}
	installGroundSeams(t, store)
	return f, store, objects
}

// itemOnItemEvent builds an item-on-item event for a pair
// held in the player's inventory.
func itemOnItemEvent(p *game.Player, usedID, withID int) *plugins.PluginItemOnItemEvent {
	return &plugins.PluginItemOnItemEvent{
		Player:           p,
		UsedItem:         game.NewItem(usedID, 1),
		UsedItemID:       usedID,
		UsedItemSlot:     slotOf(p, usedID),
		UsedWithItem:     game.NewItem(withID, 1),
		UsedWithItemID:   withID,
		UsedWithItemSlot: slotOf(p, withID),
	}
}

// startInventoryLight starts an inventory lighting attempt
// through the item-on-item handler and fails the test when
// it does not start.
func startInventoryLight(t *testing.T, f *firemaking, p *game.Player, logID int) {
	t.Helper()
	tables := f.tables
	ev := itemOnItemEvent(p, tables.TinderboxID, logID)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Fatal("tinderbox on logs must start the attempt")
	}
	if !f.hasSession(p) {
		t.Fatal("attempt must leave a session")
	}
}

// driveTicks runs processTick for cycles [from, to].
func driveTicks(f *firemaking, from, to int64) {
	for c := from; c <= to; c++ {
		f.processTick(c)
	}
}

// ---- plugin metadata / seams ----

func TestPluginMetadata(t *testing.T) {
	if Plugin.Name != "Firemaking" {
		t.Errorf("Plugin.Name = %q, want %q", Plugin.Name, "Firemaking")
	}
	if Plugin.Members {
		t.Error("Plugin.Members must be false (Firemaking is F2P)")
	}
}

func TestMembersWorldSeam(t *testing.T) {
	SetMembersWorld(false)
	if MembersWorldInstalled() {
		t.Fatal("SetMembersWorld(false) must report false")
	}
	SetMembersWorld(true)
	if !MembersWorldInstalled() {
		t.Fatal("SetMembersWorld(true) must report true")
	}
}

func TestTablesSeam(t *testing.T) {
	tables := loadFixtureTables(t)
	SetTables(tables)
	if TablesInstalled() != tables {
		t.Fatal("SetTables must install the tables")
	}
	SetTables(nil)
	if TablesInstalled() != nil {
		t.Fatal("SetTables(nil) must clear the tables")
	}
}

func TestRegisterThroughHub(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	hub := plugins.NewHub([]plugins.Plugin{f.plugin()}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0)})
	hub.Load()
	// The hub loads without error; the handlers are wired
	// (a log-xp query through the hub reaches the answerer).
	req := &woodcutting.FiremakingLogXPRequest{LogID: fixtureID("logs")}
	hub.EmitCustomEvent("firemaking:log-xp", req)
	if !req.HasXP || req.XP != 40 {
		t.Fatalf("hub log-xp answer = %+v, want XP 40 HasXP true", req)
	}
}

// ---- bow detection ----

func TestIsFiremakingBow(t *testing.T) {
	f := newFiremaking()
	names := map[int]string{
		841:   "Shortbow",
		842:   "Oak shortbow",
		861:   "Magic longbow",
		9185:  "Rune crossbow",
		20997: "Twisted bow",
		11235: "Dark bow",
		1511:  "Logs",
	}
	f.itemName = func(_ *game.Player, id int) string { return names[id] }
	p, _ := newTestPlayer("alice")
	cases := []struct {
		id   int
		want bool
	}{
		{841, true}, {842, true}, {861, true},
		{9185, false}, {20997, false}, {11235, false},
		{1511, false}, {999999, false},
	}
	for _, c := range cases {
		if got := f.isFiremakingBow(p, c.id); got != c.want {
			t.Errorf("isFiremakingBow(%d %q) = %v, want %v", c.id, names[c.id], got, c.want)
		}
	}
}

// ---- pyromancer ----

func wearPyromancer(t *testing.T, p *game.Player, pieces ...string) {
	t.Helper()
	slots := map[string]int{
		"hood": game.HeadSlot, "garb": game.BodySlot,
		"robe": game.LegSlot, "boots": game.FeetSlot,
	}
	ids := map[string]int{
		"hood": fixtureID("pyromancer_hood"), "garb": fixtureID("pyromancer_top"),
		"robe": fixtureID("pyromancer_bottom"), "boots": fixtureID("pyromancer_boots"),
	}
	for _, piece := range pieces {
		p.Equipment().Set(slots[piece], game.NewItem(ids[piece], 1))
	}
}

func TestPyromancerMultiplier(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	p, _ := newTestPlayer("alice")
	if got := f.xpMultiplier(p); got != 1 {
		t.Errorf("multiplier with nothing worn = %v, want 1", got)
	}
	wearPyromancer(t, p, "hood")
	if got := f.xpMultiplier(p); got != 1.004 {
		t.Errorf("multiplier with hood = %v, want 1.004", got)
	}
	wearPyromancer(t, p, "garb", "robe", "boots")
	if got := f.xpMultiplier(p); got != 1.025 {
		t.Errorf("multiplier with full set = %v, want 1.025", got)
	}
	// The _2 variants count as the same piece.
	p2, _ := newTestPlayer("bob")
	p2.Equipment().Set(game.HeadSlot, game.NewItem(fixtureID("placeholder_pyromancer_hood"), 1))
	if got := f.xpMultiplier(p2); got != 1.004 {
		t.Errorf("multiplier with hood_2 = %v, want 1.004", got)
	}
}

func TestPyromancerSetText(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	p, _ := newTestPlayer("alice")
	req := &game.EquipmentEffectsRequest{Player: p}
	f.addPyromancerSetText(req)
	if len(req.SetTexts) != 0 {
		t.Fatalf("partial set must add no text, got %v", req.SetTexts)
	}
	wearPyromancer(t, p, "hood", "garb", "robe", "boots")
	f.addPyromancerSetText(req)
	if len(req.SetTexts) != 1 || req.SetTexts[0] != 20 {
		t.Fatalf("full set SetTexts = %v, want [20]", req.SetTexts)
	}
	// A wrong-typed payload is ignored.
	f.addPyromancerSetText("not a request")
}

// ---- answerers ----

func TestAnswerLogXp(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	req := &woodcutting.FiremakingLogXPRequest{LogID: fixtureID("logs")}
	f.answerLogXp(req)
	if !req.HasXP || req.XP != 40 {
		t.Errorf("log-xp for logs = %+v, want XP 40 HasXP true", req)
	}
	magic := &woodcutting.FiremakingLogXPRequest{LogID: fixtureID("magic_logs")}
	f.answerLogXp(magic)
	// Whole XP, truncated: 303.8 -> 303.
	if !magic.HasXP || magic.XP != 303 {
		t.Errorf("log-xp for magic logs = %+v, want XP 303 HasXP true", magic)
	}
	unknown := &woodcutting.FiremakingLogXPRequest{LogID: 999999}
	f.answerLogXp(unknown)
	if unknown.HasXP || unknown.XP != 0 {
		t.Errorf("log-xp for unknown log = %+v, want unanswered", unknown)
	}
	f.answerLogXp("not a request") // No panic.
}

func TestAnswerXpMultiplier(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	p, _ := newTestPlayer("alice")
	req := &woodcutting.FiremakingXPMultiplierRequest{Player: p, Multiplier: 1}
	f.answerXpMultiplier(req)
	if req.Multiplier != 1 {
		t.Errorf("multiplier with nothing worn = %v, want 1", req.Multiplier)
	}
	wearPyromancer(t, p, "hood", "garb", "robe", "boots")
	f.answerXpMultiplier(req)
	if req.Multiplier != 1.025 {
		t.Errorf("multiplier with full set = %v, want 1.025", req.Multiplier)
	}
	f.answerXpMultiplier(nil) // No panic.
}

// ---- inventory lighting flow ----

func TestInventoryLightFullFlow(t *testing.T) {
	f, store, objects := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	if countItem(p, logs) != 0 {
		t.Fatal("the log must leave the inventory on the click tick")
	}
	if store.get("alice", logs, p.Location()) == nil {
		t.Fatal("the log must appear underfoot on the click tick")
	}
	if !session.hasTyped(spamChatType, "You attempt to light the logs.") {
		t.Error("missing attempt spam line")
	}

	// Ticks 1–2: no roll yet (first roll at +3).
	driveTicks(f, 1, 2)
	if f.sessions[p] == nil || f.sessions[p].hasCatchTick {
		t.Fatal("no roll must happen before tick 3")
	}
	// Tick 3: the roll hits (rand 0); the player steps away.
	driveTicks(f, 3, 3)
	sess := f.sessions[p]
	if sess == nil || !sess.hasCatchTick || sess.catchTick != 4 {
		t.Fatalf("after the hit, catchTick = %v, want 4", sess)
	}
	if p.MovementQueue().Size() == 0 {
		t.Fatal("the player must step away after a hit")
	}
	dest, ok := p.MovementQueue().GetDestination()
	if !ok || dest != (game.Location{X: 3199, Y: 3200, Z: 0}) {
		t.Fatalf("step-away destination = %+v, want west (3199, 3200)", dest)
	}
	// Tick 4: the fire catches.
	driveTicks(f, 4, 4)
	if f.hasSession(p) {
		t.Fatal("the session must end when the fire catches")
	}
	if store.get("alice", logs, game.Location{X: 3200, Y: 3200, Z: 0}) != nil {
		t.Fatal("the ground log must be consumed")
	}
	if !objects.hasRegistered(fixtureLocID("fire"), game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatal("the fire object must be registered on the tile")
	}
	if got := firemakingXP(p); got != 40 {
		t.Errorf("Firemaking XP = %d, want 40 (not 400: tenths must convert)", got)
	}
	if !session.hasSound(2596) {
		t.Error("missing fire-success sound 2596")
	}
	if !session.hasTyped(spamChatType, "The fire catches and the logs begin to burn.") {
		t.Error("missing catch spam line")
	}
	// The fire burns out after its 150-tick lifetime and
	// leaves ashes on the tile.
	driveTicks(f, 5, 154)
	if objects.hasRegistered(fixtureLocID("fire"), game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatal("the fire must deregister on burnout")
	}
	if store.get("alice", fixtureID("ashes"), game.Location{X: 3200, Y: 3200, Z: 0}) == nil {
		t.Fatal("ashes must be left on the tile on burnout")
	}
}

func TestInventoryLightFailedRollRetries(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 1)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	// A failing roll (0.99 > 65/256 at level 1).
	f.randFloat = func() float64 { return 0.99 }
	startInventoryLight(t, f, p, logs)
	driveTicks(f, 3, 3)
	sess := f.sessions[p]
	if sess == nil || sess.hasCatchTick {
		t.Fatal("a failed roll must not catch")
	}
	if sess.nextActionTick != 7 {
		t.Errorf("nextActionTick after a fail = %d, want 7 (+4)", sess.nextActionTick)
	}
	if p.MovementQueue().Size() != 0 {
		t.Error("a failed roll must not step the player away")
	}
	// The next attempt at tick 7 succeeds.
	f.randFloat = func() float64 { return 0 }
	driveTicks(f, 7, 7)
	if !f.sessions[p].hasCatchTick {
		t.Fatal("the retry roll must catch on a hit")
	}
}

func TestInventoryLightLevelGate(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 1)
	oak := fixtureID("oak_logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, oak, 1)
	ev := itemOnItemEvent(p, f.tables.TinderboxID, oak)
	f.handleItemOnItem(ev)
	if ev.Handled {
		t.Error("a below-level attempt must not be claimed")
	}
	if f.hasSession(p) {
		t.Error("a below-level attempt must leave no session")
	}
	if !session.hasMessage("You need a Firemaking level of at least 15 to light those logs.") {
		t.Errorf("messages = %q, want the level gate", session.messages)
	}
	if countItem(p, oak) != 1 {
		t.Error("the log must stay in the inventory on a refused attempt")
	}
}

func TestInventoryLightNoTinderbox(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	logs := fixtureID("logs")
	give(p, logs, 1)
	ev := itemOnItemEvent(p, f.tables.TinderboxID, logs)
	f.handleItemOnItem(ev)
	if ev.Handled || f.hasSession(p) {
		t.Error("lighting without a tinderbox must not start")
	}
	if !session.hasMessage("You need a tinderbox to light fires.") {
		t.Errorf("messages = %q, want the tinderbox line", session.messages)
	}
}

func TestInventoryLightTileBlocked(t *testing.T) {
	f, _, objects := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	// A runtime object on the tile blocks.
	objects.Register(game.NewGameObject(1234, p.Location(), 10, 0, nil), true)
	ev := itemOnItemEvent(p, f.tables.TinderboxID, logs)
	f.handleItemOnItem(ev)
	if ev.Handled || f.hasSession(p) {
		t.Fatal("a blocked tile must refuse the attempt")
	}
	if !session.hasMessage("You can't light a fire here.") {
		t.Errorf("messages = %q, want the blocked-tile line", session.messages)
	}
	if countItem(p, logs) != 1 {
		t.Error("the log must stay in the inventory on a blocked tile")
	}
}

func TestTileBlockRules(t *testing.T) {
	loc := game.Location{X: 3200, Y: 3200, Z: 0}
	cases := []struct {
		name    string
		typ     int
		clipped bool
		seeded  bool
		want    bool
	}{
		{"shape-22 non-clipped map original", 22, false, true, false},
		{"shape-22 clipped map original", 22, true, true, true},
		{"shape-10 map original", 10, false, true, true},
		{"shape-22 clipped runtime object", 22, true, false, true},
		{"shape-22 non-clipped runtime object", 22, false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, _, objects := newTestFiremaking(t)
			p, _ := newTestPlayer("alice")
			objects.defs[777] = fakeObjectDef{id: 777, name: "tuft", clipped: c.clipped}
			obj := game.NewGameObject(777, loc, c.typ, 0, nil)
			if c.seeded {
				objects.seed(obj)
			} else {
				objects.Register(obj, true)
			}
			if got := f.isFireTileBlocked(p, loc); got != c.want {
				t.Errorf("isFireTileBlocked = %v, want %v", got, c.want)
			}
		})
	}
}

func TestGroundLogMissingStopsSession(t *testing.T) {
	f, store, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	// Someone takes the ground log before the first roll.
	ground := store.get("alice", logs, p.Location())
	store.deregister(ground)
	driveTicks(f, 3, 3)
	if f.hasSession(p) {
		t.Fatal("a session whose ground log vanished must stop")
	}
}

func TestWalkAwayStopsSession(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	// The player steps off the log before the first roll:
	// the queue is non-empty, so the session stops on the
	// movement check alone.
	p.MovementQueue().RequestWalk(game.Location{X: 3205, Y: 3200, Z: 0}, nil)
	driveTicks(f, 1, 1)
	if f.hasSession(p) {
		t.Fatal("a session with a pending walk must stop")
	}
}

// ---- no-claim behaviour ----

func TestItemOnItemNoClaimUnrelatedPairs(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	oak := fixtureID("oak_logs")
	give(p, logs, 2)
	give(p, oak, 1)
	// Logs on oak logs: no tinderbox, no bow, no
	// firelighter — nothing to claim.
	ev := itemOnItemEvent(p, logs, oak)
	f.handleItemOnItem(ev)
	if ev.Handled {
		t.Error("logs on oak logs must not be claimed")
	}
	// Tinderbox on a non-log item: no claim.
	give(p, 995, 1) // coins
	ev2 := itemOnItemEvent(p, f.tables.TinderboxID, 995)
	f.handleItemOnItem(ev2)
	if ev2.Handled {
		t.Error("tinderbox on coins must not be claimed")
	}
	// A non-firemaking bow on logs: no claim.
	f.itemName = func(_ *game.Player, id int) string {
		if id == 11235 {
			return "Dark bow"
		}
		return ""
	}
	give(p, 11235, 1)
	ev3 := itemOnItemEvent(p, 11235, logs)
	f.handleItemOnItem(ev3)
	if ev3.Handled {
		t.Error("dark bow on logs must not be claimed")
	}
	if f.hasSession(p) {
		t.Error("no session must start for unclaimed pairs")
	}
}

func TestBowLighting(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	f.itemName = func(_ *game.Player, id int) string {
		if id == 841 {
			return "Shortbow"
		}
		return ""
	}
	p, session := newTestPlayer("alice")
	p.SetAttribute("barbarian-training:firemaking", true)
	oak := fixtureID("oak_logs")
	give(p, 841, 1)
	give(p, oak, 1)
	// Bow lighting needs log level + 20: oak needs 35.
	setLevel(p, game.SkillFiremaking, 30)
	ev := itemOnItemEvent(p, 841, oak)
	f.handleItemOnItem(ev)
	if ev.Handled || f.hasSession(p) {
		t.Error("bow lighting below level 35 must not start")
	}
	if !session.hasMessage("You need a Firemaking level of at least 35 to light those logs.") {
		t.Errorf("messages = %q, want the bow level gate", session.messages)
	}
	setLevel(p, game.SkillFiremaking, 35)
	ev2 := itemOnItemEvent(p, 841, oak)
	f.handleItemOnItem(ev2)
	if !ev2.Handled || !f.hasSession(p) {
		t.Error("bow lighting at level 35 must start")
	}
	// Phase 216: without Otto's lesson the bow is refused
	// even at level.
	p2, session2 := newTestPlayer("bob")
	setLevel(p2, game.SkillFiremaking, 35)
	give(p2, 841, 1)
	give(p2, oak, 1)
	ev3 := itemOnItemEvent(p2, 841, oak)
	f.handleItemOnItem(ev3)
	if !ev3.Handled || f.hasSession(p2) {
		t.Error("untaught bow lighting must be claimed and refused")
	}
	if !session2.hasMessage("You need to learn how to light fires with a bow from Otto Godblessed first.") {
		t.Errorf("messages = %q, want the Otto gate", session2.messages)
	}
}

func TestBowLightingMembersOnly(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	f.membersWorld = false
	f.itemName = func(_ *game.Player, id int) string {
		if id == 841 {
			return "Shortbow"
		}
		return ""
	}
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, 841, 1)
	give(p, logs, 1)
	ev := itemOnItemEvent(p, 841, logs)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Error("bow lighting on a F2P world must still claim the use")
	}
	if f.hasSession(p) {
		t.Error("bow lighting on a F2P world must not start")
	}
	if !session.hasMessage("You need to be on a members' world to light fires with a bow.") {
		t.Errorf("messages = %q, want the members line", session.messages)
	}
}

// ---- coloured logs + firelighters ----

func TestFirelighterCoatsLogs(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	redLighter := fixtureID("gnomish_firelighter_red")
	redLogs := fixtureID("red_logs")
	logs := fixtureID("logs")
	give(p, logs, 1)
	give(p, redLighter, 1)
	ev := itemOnItemEvent(p, redLighter, logs)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Error("firelighter on logs must be claimed")
	}
	if countItem(p, redLogs) != 1 {
		t.Errorf("red logs = %d, want 1", countItem(p, redLogs))
	}
	if countItem(p, logs) != 0 || countItem(p, redLighter) != 0 {
		t.Error("both inputs must be consumed")
	}
	if !session.hasTyped(spamChatType, "You coat the logs with the red chemicals.") {
		t.Errorf("typed = %+v, want the coating line", session.typed)
	}
}

func TestFirelighterMembersOnly(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	f.membersWorld = false
	p, session := newTestPlayer("alice")
	logs := fixtureID("logs")
	give(p, logs, 1)
	give(p, fixtureID("gnomish_firelighter_red"), 1)
	ev := itemOnItemEvent(p, fixtureID("gnomish_firelighter_red"), logs)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Error("firelighter use on a F2P world must still claim the use")
	}
	if countItem(p, fixtureID("red_logs")) != 0 {
		t.Error("no coloured logs may be made on a F2P world")
	}
	if !session.hasMessage("You need to be on a members' world to use firelighters.") {
		t.Errorf("messages = %q, want the members line", session.messages)
	}
}

func TestColouredLogLightsColouredFire(t *testing.T) {
	f, store, objects := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	redLogs := fixtureID("red_logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, redLogs, 1)
	startInventoryLight(t, f, p, redLogs)
	driveTicks(f, 1, 4)
	if !objects.hasRegistered(fixtureLocID("red_fire"), p.Location()) {
		t.Fatal("red logs must light fire_24, not the ordinary fire")
	}
	if got := firemakingXP(p); got != 50 {
		t.Errorf("Firemaking XP = %d, want 50 for coloured logs", got)
	}
	_ = store
}

// ---- mining helmet ----

func TestMiningHelmetLighting(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 65)
	unlit := fixtureID("cave_goblin_mining_helmet_unlit")
	lit := fixtureID("cave_goblin_mining_helmet_lit")
	give(p, f.tables.TinderboxID, 1)
	give(p, unlit, 1)
	ev := itemOnItemEvent(p, f.tables.TinderboxID, unlit)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Error("tinderbox on an unlit mining helmet must be claimed")
	}
	if countItem(p, lit) != 1 || countItem(p, unlit) != 0 {
		t.Error("the helmet must change id to the lit form in place")
	}
	if !session.hasMessage("You light your mining helmet.") {
		t.Errorf("messages = %q, want the helmet line", session.messages)
	}
}

func TestMiningHelmetLevelGate(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 64)
	unlit := fixtureID("cave_goblin_mining_helmet_unlit")
	give(p, f.tables.TinderboxID, 1)
	give(p, unlit, 1)
	ev := itemOnItemEvent(p, f.tables.TinderboxID, unlit)
	f.handleItemOnItem(ev)
	if !ev.Handled {
		t.Error("the helmet use must still claim the use below 65")
	}
	if countItem(p, unlit) != 1 {
		t.Error("the helmet must stay unlit below 65")
	}
	if !session.hasMessage("You need a Firemaking level of at least 65 to light a mining helmet.") {
		t.Errorf("messages = %q, want the helmet level gate", session.messages)
	}
}

// ---- ground lighting ----

func TestGroundItemLightOp4(t *testing.T) {
	f, store, objects := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, "alice", p.Location(), logs, 1, nil, true, -1, false, nil)
	store.register(ground)
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItemID: logs, ClickType: 4, Location: p.Location(),
	}
	if !f.handleGroundItemLight(ev) {
		t.Fatal("Light op4 on a ground log must start the attempt")
	}
	driveTicks(f, 1, 4)
	if !objects.hasRegistered(fixtureLocID("fire"), p.Location()) {
		t.Fatal("the ground log must light")
	}
	if got := firemakingXP(p); got != 40 {
		t.Errorf("Firemaking XP = %d, want 40", got)
	}
}

func TestGroundItemLightNoClaimUnknown(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	ev := &plugins.GroundItemClickEvent{
		Player: p, GroundItemID: 995, ClickType: 4, Location: p.Location(),
	}
	if f.handleGroundItemLight(ev) {
		t.Error("Light op4 on a non-log must not be claimed")
	}
}

func TestItemOnGroundItemSameTile(t *testing.T) {
	f, store, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, "alice", p.Location(), logs, 1, nil, true, -1, false, nil)
	store.register(ground)
	ev := &plugins.PluginItemOnGroundItemEvent{
		Player: p, InventoryItem: game.NewItem(f.tables.TinderboxID, 1),
		InventoryItemID: f.tables.TinderboxID, GroundItemID: logs, Location: p.Location(),
	}
	f.handleItemOnGroundItem(ev)
	if !ev.Handled || !f.hasSession(p) {
		t.Fatal("tinderbox on a ground log underfoot must start the attempt")
	}
}

func TestItemOnGroundItemTooFar(t *testing.T) {
	f, store, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	far := game.Location{X: 3230, Y: 3200, Z: 0}
	store.register(game.NewItemOnGround(game.GroundItemSeenByPlayer, "alice", far, logs, 1, nil, true, -1, false, nil))
	ev := &plugins.PluginItemOnGroundItemEvent{
		Player: p, InventoryItem: game.NewItem(f.tables.TinderboxID, 1),
		InventoryItemID: f.tables.TinderboxID, GroundItemID: logs, Location: far,
	}
	f.handleItemOnGroundItem(ev)
	if ev.Handled || f.hasSession(p) {
		t.Error("a ground use from 30 tiles away must not start")
	}
}

func TestItemOnGroundItemNoClaimNonTinderbox(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	logs := fixtureID("logs")
	ev := &plugins.PluginItemOnGroundItemEvent{
		Player: p, InventoryItem: game.NewItem(logs, 1),
		InventoryItemID: logs, GroundItemID: logs, Location: p.Location(),
	}
	f.handleItemOnGroundItem(ev)
	if ev.Handled {
		t.Error("logs on a ground log must not be claimed")
	}
}

// ---- campfires ----

func lightFire(t *testing.T, f *firemaking, p *game.Player, logID int) *game.GameObject {
	t.Helper()
	give(p, f.tables.TinderboxID, 1)
	give(p, logID, 1)
	startInventoryLight(t, f, p, logID)
	driveTicks(f, 1, 4)
	// The light queues a 1-step step-away walk, and the
	// test harness never ticks the movement queue. In
	// production the step completes within a tick; clear
	// the queue here to simulate that, or the TS-faithful
	// "moved" check in processFiremakingTick (a session
	// with no catch tick and a non-empty queue stops)
	// would stop any session started afterwards, e.g. a
	// tend, at the next tick.
	p.MovementQueue().Reset(true)
	// Find the spawned fire object among the tracked fires.
	for _, state := range f.fires {
		if state.location == p.Location() {
			return state.object
		}
	}
	t.Fatal("no fire object spawned")
	return nil
}

func TestCampfireTendConvertsAndExtends(t *testing.T) {
	f, _, objects := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	fire := lightFire(t, f, p, logs)
	if fire == nil {
		t.Fatal("no fire")
	}
	// Tend with a second log: one log type in the
	// inventory, so it tends directly (no menu).
	give(p, logs, 2)
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), ItemID: logs, Location: fire.Location(),
	}
	f.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("logs on a fire must be claimed for tending")
	}
	if !f.hasSession(p) {
		t.Fatal("tending must leave a session")
	}
	// The first tend lands 9 ticks after the tend start
	// (tick 4 + 9 = 13).
	driveTicks(f, 5, 12)
	if objects.hasRegistered(fixtureLocID("forestry_fire"), fire.Location()) {
		t.Fatal("the fire must not convert before the tend tick")
	}
	driveTicks(f, 13, 13)
	if !objects.hasRegistered(fixtureLocID("forestry_fire"), fire.Location()) {
		t.Fatal("tending must convert the fire to a campfire")
	}
	if objects.hasRegistered(fixtureLocID("fire"), fire.Location()) {
		t.Fatal("the fire object must be replaced by the campfire")
	}
	if got := firemakingXP(p); got != 80 {
		t.Errorf("Firemaking XP = %d, want 80 (light 40 + tend 40)", got)
	}
	if countItem(p, logs) != 1 {
		t.Errorf("logs left = %d, want 1 (one tended)", countItem(p, logs))
	}
	state := f.fireStateFor(objects.Get(fixtureLocID("forestry_fire"), fire.Location()))
	if state == nil || !state.campfire {
		t.Fatal("the campfire must be tracked as a campfire")
	}
	// Remaining ticks: created at 102, then one tick of
	// processFires (tick 14 has not run) — the tend set
	// 102 at tick 13; processFires at tick 13 ran first
	// (fire 150 -> 149... the fire state was converted
	// after), so it reads 102.
	if state.remainingTicks != 102 {
		t.Errorf("campfire remaining = %d, want 102", state.remainingTicks)
	}
	// A second tend 9 ticks later extends by 3, to 105
	// minus the ticks burned in between (ticks 14–22 burn
	// 9: 102-9+3 = 96).
	driveTicks(f, 14, 22)
	if state.remainingTicks != 96 {
		t.Errorf("campfire remaining at tick 22 = %d, want 96", state.remainingTicks)
	}
	_ = session
}

func TestCampfireCheckTiers(t *testing.T) {
	f, _, objects := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	fire := lightFire(t, f, p, logs)
	give(p, logs, 1)
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), ItemID: logs, Location: fire.Location(),
	}
	f.handleItemOnObject(ev)
	driveTicks(f, 5, 13)
	campfire := objects.Get(fixtureLocID("forestry_fire"), fire.Location())
	if campfire == nil {
		t.Fatal("no campfire to check")
	}
	check := &plugins.ObjectInteractionEvent{
		Player: p, Object: campfire, ObjectID: campfire.ID(), Location: campfire.Location(),
	}
	if !f.handleCheckCampfire(check) {
		t.Fatal("Check on a campfire must be claimed")
	}
	// The statement dialogue carries the tier message for
	// the remaining ticks (102 -> "The flames flicker
	// gently.").
	if msg, ok := f.checkCampfireMessage(campfire); !ok || msg != "The flames flicker gently." {
		t.Errorf("check message = %q, %v, want the 118 tier", msg, ok)
	}
	// Check on an untracked object falls through.
	other := game.NewGameObject(999, game.Location{X: 3300, Y: 3300, Z: 0}, 10, 0, nil)
	if f.handleCheckCampfire(&plugins.ObjectInteractionEvent{Player: p, Object: other, ObjectID: 999}) {
		t.Error("Check on an untracked object must fall through")
	}
}

func TestCampfireNearbyRefusal(t *testing.T) {
	f, _, objects := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	fire := lightFire(t, f, p, logs)
	// A campfire 3 tiles away blocks converting this fire.
	near := game.NewGameObject(fixtureLocID("forestry_fire"), game.Location{X: 3203, Y: 3200, Z: 0}, 10, 0, nil)
	objects.Register(near, true)
	f.fires[near] = &fireState{object: near, location: near.Location(), campfire: true, remainingTicks: 200}
	give(p, logs, 1)
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), ItemID: logs, Location: fire.Location(),
	}
	f.handleItemOnObject(ev)
	driveTicks(f, 5, 13)
	if !session.hasMessage("There's a Forester's Campfire nearby, help tend to that one or move further away.") {
		t.Errorf("messages = %q, want the nearby-campfire refusal", session.messages)
	}
	if f.hasSession(p) {
		t.Error("the tend session must stop on the refusal")
	}
	if objects.hasRegistered(fixtureLocID("forestry_fire"), fire.Location()) {
		t.Error("the fire must not convert next to another campfire")
	}
}

func TestTendNoLogsMessage(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	fire := lightFire(t, f, p, logs)
	// No logs left in the inventory: Tend-to says so.
	ev := &plugins.ObjectInteractionEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), Location: fire.Location(), Option: "Tend-to",
	}
	if !f.handleTendToCampfire(ev) {
		t.Fatal("Tend-to must be claimed")
	}
	if !session.hasMessage("You have no logs to add.") {
		t.Errorf("messages = %q, want the no-logs line", session.messages)
	}
	if f.hasSession(p) {
		t.Error("no tend session must start without logs")
	}
}

func TestTendMultipleLogTypesOffersMenu(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, session := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	oak := fixtureID("oak_logs")
	fire := lightFire(t, f, p, logs)
	give(p, oak, 1)
	give(p, logs, 1)
	ev := &plugins.ObjectInteractionEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), Location: fire.Location(), Option: "Tend-to",
	}
	if !f.handleTendToCampfire(ev) {
		t.Fatal("Tend-to must be claimed")
	}
	if session.menu == nil {
		t.Fatal("several log types must offer the CreationMenu")
	}
	if got := session.menu.Title(); got != "What would you like to burn?" {
		t.Errorf("menu title = %q, want the burn prompt", got)
	}
	if len(session.menu.Items()) != 2 {
		t.Errorf("menu items = %v, want the two log types", session.menu.Items())
	}
	// Choosing oak starts a tend session for oak.
	session.menu.Execute(oak, 1)
	if !f.hasSession(p) || f.sessions[p].log.ID != oak {
		t.Fatal("choosing oak must start an oak tend session")
	}
}

func TestTendStopsWhenLogsRunOut(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	fire := lightFire(t, f, p, logs)
	give(p, logs, 1) // exactly one log to tend with
	ev := &plugins.ItemOnObjectEvent{
		Player: p, Object: fire, ObjectID: fire.ID(), ItemID: logs, Location: fire.Location(),
	}
	f.handleItemOnObject(ev)
	driveTicks(f, 5, 13)
	if f.hasSession(p) {
		t.Error("the tend session must stop when the logs run out")
	}
	if countItem(p, logs) != 0 {
		t.Error("the last log must be consumed by the tend")
	}
}

func TestFindBestBurnableLog(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 30)
	give(p, fixtureID("logs"), 1)
	give(p, fixtureID("willow_logs"), 1)
	give(p, fixtureID("oak_logs"), 1)
	if got := f.findBestBurnableLog(p, 0); got == nil || got.ID != fixtureID("willow_logs") {
		t.Fatalf("best burnable = %v, want willow (highest level held)", got)
	}
	if got := f.findBestBurnableLog(p, fixtureID("oak_logs")); got == nil || got.ID != fixtureID("oak_logs") {
		t.Fatalf("preferred oak = %v, want oak", got)
	}
	// Preferred log above the player's level falls back to
	// the best burnable.
	if got := f.findBestBurnableLog(p, fixtureID("magic_logs")); got == nil || got.ID != fixtureID("willow_logs") {
		t.Fatalf("preferred magic (unburnable) = %v, want willow", got)
	}
	p2, _ := newTestPlayer("bob")
	if got := f.findBestBurnableLog(p2, 0); got != nil {
		t.Errorf("best burnable with no logs = %v, want nil", got)
	}
}

// ---- interrupts ----

func TestDisconnectStopsSession(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	f.handlePlayerDisconnect(&plugins.PlayerDisconnectEvent{Player: p})
	if f.hasSession(p) {
		t.Error("disconnect must stop the session")
	}
}

func TestInteractionClearedStopsSession(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	f.handleInteractionCleared(&interactionClearedEvent{Player: p})
	if f.hasSession(p) {
		t.Error("interaction-cleared must stop the session")
	}
	f.handleInteractionCleared("not an event") // No panic.
}

func TestLevelUpPausesSession(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	setLevel(p, game.SkillFiremaking, 50)
	logs := fixtureID("logs")
	give(p, f.tables.TinderboxID, 1)
	give(p, logs, 1)
	startInventoryLight(t, f, p, logs)
	var resume, cancel func()
	payload := &skillactions.LevelUpPopupOpenedPayload{
		Player: p, Skill: game.SkillFiremaking,
		Pause: func(_ any, r, c func()) { resume, cancel = r, c },
	}
	f.handlePlayerLevelUp(payload)
	sess := f.sessions[p]
	if sess == nil || !sess.levelUpPaused {
		t.Fatal("level-up must pause the session")
	}
	// A paused session does not advance: the roll at tick 3
	// is skipped while paused.
	driveTicks(f, 3, 3)
	if sess.hasCatchTick {
		t.Error("a paused session must not roll")
	}
	resume()
	if sess.levelUpPaused {
		t.Error("resume must clear the pause")
	}
	driveTicks(f, 4, 4)
	if !sess.hasCatchTick {
		t.Error("the resumed session must roll on the next tick")
	}
	_ = cancel
	// No Pause on the event stops the session instead.
	f.handlePlayerLevelUp(&skillactions.LevelUpPopupOpenedPayload{Player: p, Skill: game.SkillFiremaking})
	if f.hasSession(p) {
		t.Error("a level-up with no pop-up must stop the session")
	}
}

// ---- grant XP truncation ----

func TestGrantXpTruncatesFractional(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	p, _ := newTestPlayer("alice")
	magic := f.tables.LogByID(fixtureID("magic_logs"))
	f.grantFiremakingLogXp(p, magic, false)
	if got := firemakingXP(p); got != 303 {
		t.Errorf("magic XP = %d, want 303 (303.8 truncated, not 3038)", got)
	}
	// Full Pyromancer set: 303.8 * 1.025 = 311.395 -> 311.
	wearPyromancer(t, p, "hood", "garb", "robe", "boots")
	f.grantFiremakingLogXp(p, magic, false)
	if got := firemakingXP(p); got != 303+311 {
		t.Errorf("magic XP with full set = %d, want 614", got)
	}
	// Full set on plain logs: 40 * 1.025 = 41 exactly, but
	// float64 reads 400 x 1.025 as 409.999... tenths — the
	// grant's +1e-6 epsilon (SkillManager.ts:145-147) must
	// rescue it, or the set pays 40 (the live-found bug).
	logs := f.tables.LogByID(fixtureID("logs"))
	f.grantFiremakingLogXp(p, logs, false)
	if got := firemakingXP(p); got != 303+311+41 {
		t.Errorf("logs XP with full set = %d, want 655", got)
	}
}

func TestGrantXpBowFlagEmitsSuccess(t *testing.T) {
	f, _, _ := newTestFiremaking(t)
	var emitted []string
	f.emit = func(name string, payload any) { emitted = append(emitted, name) }
	p, _ := newTestPlayer("alice")
	f.grantFiremakingLogXp(p, f.tables.LogByID(fixtureID("logs")), true)
	found := false
	for _, name := range emitted {
		if name == "firemaking:success" {
			found = true
		}
	}
	if !found {
		t.Errorf("emitted = %v, want firemaking:success", emitted)
	}
}

func TestEnsureTaskSchedulesOnce(t *testing.T) {
	f := newFiremaking()
	f.tables = loadFixtureTables(t)
	tasks := game.NewTaskManager()
	f.tasks = tasks
	f.ensureTask()
	f.ensureTask()
	// The task runs through the manager: Process ticks it
	// (processTick records the cycle), and a second
	// ensureTask schedules nothing more — one Process per
	// cycle advances the tick by exactly one cycle.
	tasks.Process(1)
	if f.tick != 1 {
		t.Fatalf("tick after Process(1) = %d, want 1", f.tick)
	}
	tasks.Process(2)
	if f.tick != 2 {
		t.Fatalf("tick after Process(2) = %d, want 2", f.tick)
	}
	if !f.taskScheduled {
		t.Fatal("taskScheduled must be true after ensureTask")
	}
}
