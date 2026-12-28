// BarbarianPyres behaviour tests: the 9 upstream tests
// (server/tests/barbarian-pyres.test.cjs) ported, plus the
// spirit, ownership, Firemaking-gate, bow, near, and
// table round-trip cases upstream lacks.
package firemaking

import (
	"io"
	"log"
	"strconv"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

// pyreSiteTile is the upstream fixture tile (a real
// rev-242 Pyre site placement).
var pyreSiteTile = game.Location{X: 2503, Y: 3498, Z: 0}

const (
	pyreAxeID       = 1351 // "Rune axe" via the name override
	pyreBowID       = 861  // "Magic shortbow"
	pyreCrossbowID  = 9185 // "Rune crossbow"
	pyreTwistedID   = 20997
	redwoodPyreLogs = 19672 // redwood pyre logs: builds nothing
)

// pyreItemNames is the item-name override for axe/bow
// detection (the upstream fixture's ItemDefinition map,
// extended with the axe exclusions).
var pyreItemNames = map[int]string{
	pyreAxeID:      "Rune axe",
	pyreBowID:      "Magic shortbow",
	pyreCrossbowID: "Rune crossbow",
	pyreTwistedID:  "Twisted bow",
	1275:           "Rune pickaxe",
	1373:           "Rune battleaxe",
	9001:           "Rune thrownaxe",
	9002:           "Dragon halberd",
	9003:           "Infernal axe",
	590:            "Tinderbox",
}

type pyreSpawnCall struct {
	id    int
	loc   game.Location
	owner *game.Player
	npc   *game.NPC
}

type pyreFixture struct {
	p       *barbarianPyres
	fm      *firemaking
	tables  *Tables
	objects *fakeObjectManager
	tasks   *game.TaskManager
	cycle   int64
	events  []string
	built   []*BarbarianPyreBuiltPayload
	spawns  []pyreSpawnCall
	removed []*game.NPC
}

func newPyreFixture(t *testing.T) *pyreFixture {
	t.Helper()
	fm := newFiremaking()
	fm.tables = loadFixtureTables(t)
	objects := newFakeObjectManager()
	fm.objects = objects
	tasks := game.NewTaskManager()
	fm.tasks = tasks
	fm.itemName = func(_ *game.Player, id int) string { return pyreItemNames[id] }
	f := &pyreFixture{fm: fm, tables: fm.tables, objects: objects, tasks: tasks}
	p := newBarbarianPyres(fm)
	f.p = p
	p.emit = func(name string, payload any) {
		f.events = append(f.events, name)
		if built, ok := payload.(*BarbarianPyreBuiltPayload); ok {
			f.built = append(f.built, built)
		}
	}
	p.spawnNpc = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		f.spawns = append(f.spawns, pyreSpawnCall{id: id, loc: loc, owner: owner, npc: npc})
		return npc
	}
	p.removeNpc = func(npc *game.NPC) bool {
		f.removed = append(f.removed, npc)
		npc.SetRegistered(false)
		return true
	}
	return f
}

// drive processes n task ticks.
func (f *pyreFixture) drive(n int) {
	for i := 0; i < n; i++ {
		f.cycle++
		f.tasks.Process(f.cycle)
	}
}

// site builds the Pyre site object at the fixture tile
// (type 22, face 3, as placed).
func (f *pyreFixture) site() *game.GameObject {
	return game.NewGameObject(f.tables.PyreSiteID, pyreSiteTile, 22, 3, nil)
}

// current returns the most recently registered object
// (the upstream fixture's objects.at(-1)).
func (f *pyreFixture) current(t *testing.T) *game.GameObject {
	t.Helper()
	if len(f.objects.registered) == 0 {
		t.Fatal("no object registered yet")
	}
	obj, ok := f.objects.registered[len(f.objects.registered)-1].(*game.GameObject)
	if !ok {
		t.Fatalf("last registered object is %T, want *game.GameObject", f.objects.registered[len(f.objects.registered)-1])
	}
	return obj
}

func newPyrePlayer(name string, crafting, firemaking int) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, pyreSiteTile)
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillCrafting, crafting)
	setLevel(p, game.SkillFiremaking, firemaking)
	return p, session
}

func constructEvent(p *game.Player, obj *game.GameObject) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, Object: obj, ObjectID: obj.ID(), ClickType: 1,
		Option: "construct", HasOption: true, Location: obj.Location(),
	}
}

func pyreItemEvent(p *game.Player, obj *game.GameObject, itemID int) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{
		Player: p, Object: obj, ObjectID: obj.ID(),
		Item: game.NewItem(itemID, 1), ItemID: itemID, ItemSlot: slotOf(p, itemID),
		Location: obj.Location(),
	}
}

func lastMessage(s *fakeSession) string {
	if len(s.messages) == 0 {
		return ""
	}
	return s.messages[len(s.messages)-1]
}

func craftingXP(p *game.Player) int { return p.Skills().Experience(game.SkillCrafting) }

// buildMagic builds a magic-log pyre for p (axe + magic
// logs granted by the caller) and returns the boat.
func (f *pyreFixture) buildMagic(t *testing.T, p *game.Player) *game.GameObject {
	t.Helper()
	if !f.p.handleConstruct(constructEvent(p, f.site())) {
		t.Fatal("Construct on the Pyre site must claim")
	}
	boat := f.current(t)
	if boat.ID() != f.tables.PyreBoatID {
		t.Fatalf("after build object = %d, want boat %d", boat.ID(), f.tables.PyreBoatID)
	}
	return boat
}

// loadBones places bones on the boat and returns the
// bones boat.
func (f *pyreFixture) loadBones(t *testing.T, p *game.Player, boat *game.GameObject, bonesID int) *game.GameObject {
	t.Helper()
	ev := pyreItemEvent(p, boat, bonesID)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("bones on the boat must be handled")
	}
	loaded := f.current(t)
	if loaded.ID() != f.tables.PyreBoatBonesID {
		t.Fatalf("after bones object = %d, want %d", loaded.ID(), f.tables.PyreBoatBonesID)
	}
	return loaded
}

// light lights the loaded pyre with the tinderbox.
func (f *pyreFixture) light(t *testing.T, p *game.Player, loaded *game.GameObject) {
	t.Helper()
	ev := pyreItemEvent(p, loaded, f.tables.TinderboxID)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("tinderbox on the loaded pyre must be handled")
	}
	if got := f.current(t).ID(); got != f.tables.PyreLitID {
		t.Fatalf("after light object = %d, want lit %d", got, f.tables.PyreLitID)
	}
}

// ---- metadata / registration ----

func TestBarbarianPyresPluginMetadata(t *testing.T) {
	if BarbarianPyresPlugin.Name != "BarbarianPyres" {
		t.Errorf("Name = %q, want BarbarianPyres", BarbarianPyresPlugin.Name)
	}
	if !BarbarianPyresPlugin.Members {
		t.Error("Members must be true (members: true upstream)")
	}
	if !strings.Contains(BarbarianPyresPlugin.Description, "Otto's Grotto") {
		t.Errorf("Description = %q, want the upstream text", BarbarianPyresPlugin.Description)
	}
}

func TestBarbarianPyresRegisterThroughHub(t *testing.T) {
	f := newPyreFixture(t)
	hub := plugins.NewHub([]plugins.Plugin{f.fm.plugin(), f.p.plugin()}, plugins.HubOptions{
		Logger: log.New(io.Discard, "", 0), MembersWorld: true,
	})
	hub.Load()
	found := false
	for _, name := range hub.Loaded() {
		if name == "BarbarianPyres" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Loaded = %v, want BarbarianPyres", hub.Loaded())
	}
	// A log on the site through the hub emit builds the
	// boat (the plain item-on-object registration).
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	ev := pyreItemEvent(p, f.site(), fixtureID("magic_logs"))
	if !hub.EmitItemOnObject(ev) || !ev.Handled {
		t.Fatal("hub item-on-object must handle the log on the site")
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatID {
		t.Fatalf("object after hub build = %d, want boat %d", got, f.tables.PyreBoatID)
	}
	// Disconnect through the hub restores the site.
	hub.EmitPlayerDisconnect(&plugins.PlayerDisconnectEvent{Player: p, Username: "alice"})
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object after hub disconnect = %d, want site %d", got, f.tables.PyreSiteID)
	}
	if len(f.p.pyres) != 0 {
		t.Fatalf("pyres after disconnect = %d, want 0", len(f.p.pyres))
	}
}

// ---- upstream test 1: magic + chewed ----

func TestPyreMagicChewedEmitsBuilt(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	magic := fixtureID("magic_logs")
	give(p, pyreAxeID, 1)
	give(p, magic, 2)
	give(p, f.tables.ChewedBonesID, 1)

	boat := f.buildMagic(t, p)
	if got := countItem(p, magic); got != 1 {
		t.Fatalf("magic logs after build = %d, want 1", got)
	}
	if got := lastMessage(session); got != "You place the logs on the pyre." {
		t.Fatalf("build message = %q", got)
	}
	if got := craftingXP(p); got != 75 {
		t.Fatalf("Crafting XP = %d, want 75 (75.9 truncated)", got)
	}

	f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	if got := countItem(p, f.tables.ChewedBonesID); got != 0 {
		t.Fatalf("chewed bones after placing = %d, want 0", got)
	}
	if got := lastMessage(session); got != "You place the bones on the pyre." {
		t.Fatalf("bones message = %q", got)
	}
	if len(f.events) != 1 || f.events[0] != BarbarianPyreBuiltEventName {
		t.Fatalf("events = %v, want exactly [%s]", f.events, BarbarianPyreBuiltEventName)
	}
	if len(f.built) != 1 || f.built[0].Player != p || f.built[0].LogsID != magic || f.built[0].BonesID != f.tables.ChewedBonesID {
		t.Fatalf("built payload = %+v, want player/logs %d/bones %d", f.built, magic, f.tables.ChewedBonesID)
	}
}

// ---- upstream test 2: mangled never emits ----

func TestPyreMangledNeverEmits(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.MangledBonesID, 1)
	boat := f.buildMagic(t, p)
	f.loadBones(t, p, boat, f.tables.MangledBonesID)
	if len(f.events) != 0 {
		t.Fatalf("events = %v, want none for mangled bones", f.events)
	}
}

// Chewed bones on a non-magic boat emit nothing either.
func TestPyreChewedNonMagicNoEmit(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("yew_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	boat := f.buildMagic(t, p)
	f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	if len(f.events) != 0 {
		t.Fatalf("events = %v, want none for yew + chewed", f.events)
	}
}

// ---- upstream test 3: no axe / no logs ----

func TestPyreRefusesWithoutAxeOrLogs(t *testing.T) {
	f := newPyreFixture(t)
	magic := fixtureID("magic_logs")

	noAxe, s1 := newPyrePlayer("alice", 99, 99)
	give(noAxe, magic, 1)
	if !f.p.handleConstruct(constructEvent(noAxe, f.site())) {
		t.Fatal("Construct must claim even when refused")
	}
	if got := countItem(noAxe, magic); got != 1 {
		t.Fatalf("no-axe build consumed logs: %d left", got)
	}
	if got := lastMessage(s1); got != "You need an axe to carve the pyre." {
		t.Fatalf("no-axe message = %q", got)
	}
	if len(f.p.pyres) != 0 || len(f.objects.registered) != 0 {
		t.Fatal("no-axe build must leave no pyre and no swap")
	}

	noLogs, s2 := newPyrePlayer("bob", 99, 99)
	give(noLogs, pyreAxeID, 1)
	f.p.handleConstruct(constructEvent(noLogs, f.site()))
	if got := lastMessage(s2); got != "You need some logs to build the pyre." {
		t.Fatalf("no-logs message = %q", got)
	}
	if len(f.p.pyres) != 0 {
		t.Fatal("no-logs build must leave no pyre")
	}

	// A pickaxe is not an axe.
	pick, s3 := newPyrePlayer("carol", 99, 99)
	give(pick, 1275, 1)
	give(pick, magic, 1)
	f.p.handleConstruct(constructEvent(pick, f.site()))
	if got := lastMessage(s3); got != "You need an axe to carve the pyre." {
		t.Fatalf("pickaxe message = %q", got)
	}
	if got := countItem(pick, magic); got != 1 {
		t.Fatalf("pickaxe build consumed logs: %d left", got)
	}
}

// ---- upstream test 4: tinderbox lighting ----

func TestPyreTinderboxLighting(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	f.light(t, p, loaded)
	if got := lastMessage(session); got != "You light the pyre." {
		t.Fatalf("light message = %q", got)
	}
	if got := firemakingXP(p); got != 303 {
		t.Fatalf("Firemaking XP = %d, want 303 (303.8 truncated, raw)", got)
	}
	// The tinderbox is not consumed.
	if got := countItem(p, f.tables.TinderboxID); got != 1 {
		t.Fatalf("tinderbox after light = %d, want 1", got)
	}
}

// ---- upstream test 5: item-on-site picks the used log ----

func TestPyreItemOnSitePicksUsedLog(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	magic, maple := fixtureID("magic_logs"), fixtureID("maple_logs")
	give(p, pyreAxeID, 1)
	give(p, magic, 1)
	give(p, maple, 1)
	give(p, f.tables.ChewedBonesID, 1)
	ev := pyreItemEvent(p, f.site(), magic)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("magic logs on the site must be handled")
	}
	if got := countItem(p, magic); got != 0 {
		t.Fatalf("magic logs = %d, want 0 (consumed)", got)
	}
	if got := countItem(p, maple); got != 1 {
		t.Fatalf("maple logs = %d, want 1 (kept)", got)
	}
	if got := lastMessage(session); got != "You place the logs on the pyre." {
		t.Fatalf("build message = %q", got)
	}
}

// Construct picks by table order: plain logs beat magic.
func TestPyreConstructPicksTableOrder(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	logs, magic := fixtureID("logs"), fixtureID("magic_logs")
	give(p, pyreAxeID, 1)
	give(p, magic, 1)
	give(p, logs, 1)
	f.buildMagic(t, p)
	if got := countItem(p, logs); got != 0 {
		t.Fatalf("plain logs = %d, want 0 (table order wins)", got)
	}
	if got := countItem(p, magic); got != 1 {
		t.Fatalf("magic logs = %d, want 1 (kept)", got)
	}
	if got := craftingXP(p); got != 10 {
		t.Fatalf("Crafting XP = %d, want 10 (plain logs row)", got)
	}
}

// ---- upstream test 6: redwood vs redwood pyre logs ----

func TestPyreRedwoodBuildsPyreLogsDoNot(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	redwood := fixtureID("redwood_logs")
	give(p, pyreAxeID, 1)
	give(p, redwood, 1)
	give(p, redwoodPyreLogs, 1)

	ev := pyreItemEvent(p, f.site(), redwoodPyreLogs)
	f.p.handleItemOnObject(ev)
	if ev.Handled {
		t.Fatal("redwood pyre logs on the site must fall through")
	}
	if got := countItem(p, redwoodPyreLogs); got != 1 {
		t.Fatalf("redwood pyre logs = %d, want 1", got)
	}
	ev2 := pyreItemEvent(p, f.site(), redwood)
	f.p.handleItemOnObject(ev2)
	if !ev2.Handled {
		t.Fatal("redwood logs on the site must be handled")
	}
	if got := countItem(p, redwood); got != 0 {
		t.Fatalf("redwood logs = %d, want 0", got)
	}
	if got := countItem(p, redwoodPyreLogs); got != 1 {
		t.Fatalf("redwood pyre logs = %d, want 1", got)
	}
	if got := lastMessage(session); got != "You place the logs on the pyre." {
		t.Fatalf("build message = %q", got)
	}
	if got := craftingXP(p); got != 87 {
		t.Fatalf("Crafting XP = %d, want 87", got)
	}
}

// ---- upstream test 7: burnt pyre restores the site ----

func TestPyreBurntRestoresSite(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	f.light(t, p, loaded)

	f.drive(6)
	if len(f.p.pyres) != 1 {
		t.Fatal("pyre must be retained until the floating boat clears")
	}
	if got := f.current(t).ID(); got != f.tables.PyreFloatingID {
		t.Fatalf("object after 6 ticks = %d, want floating %d", got, f.tables.PyreFloatingID)
	}
	if len(f.spawns) != 0 {
		t.Fatal("chewed bones must spawn no spirit")
	}
	f.drive(6)
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object after 12 ticks = %d, want site %d", got, f.tables.PyreSiteID)
	}
	if len(f.p.pyres) != 0 {
		t.Fatalf("pyres = %d, want 0", len(f.p.pyres))
	}
	// The next player can build on the restored site.
	next, _ := newPyrePlayer("bob", 99, 99)
	give(next, pyreAxeID, 1)
	give(next, fixtureID("magic_logs"), 1)
	if !f.p.handleConstruct(constructEvent(next, f.current(t))) {
		t.Fatal("next Construct must claim")
	}
	if got := countItem(next, fixtureID("magic_logs")); got != 0 {
		t.Fatalf("next player's magic logs = %d, want 0", got)
	}
}

// ---- upstream test 8: logout releases, stale task safe ----

func TestPyreLogoutReleasesStaleTaskSafe(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	f.light(t, p, loaded)

	f.p.handleDisconnect(&plugins.PlayerDisconnectEvent{Player: p, Username: "alice"})
	if len(f.p.pyres) != 0 {
		t.Fatalf("pyres after disconnect = %d, want 0", len(f.p.pyres))
	}
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object after disconnect = %d, want site %d", got, f.tables.PyreSiteID)
	}
	// A new pyre on the tile survives the old lighting task.
	next, _ := newPyrePlayer("bob", 99, 99)
	give(next, pyreAxeID, 1)
	give(next, fixtureID("magic_logs"), 1)
	f.buildMagic(t, next)
	f.drive(12)
	if got := f.current(t).ID(); got != f.tables.PyreBoatID {
		t.Fatalf("object after stale task = %d, want boat %d (not clobbered)", got, f.tables.PyreBoatID)
	}
	if len(f.p.pyres) != 1 {
		t.Fatalf("pyres = %d, want the new pyre retained", len(f.p.pyres))
	}
	for _, use := range f.p.pyres {
		if use.player != next {
			t.Fatal("retained pyre must belong to the next player")
		}
	}
	f.p.handleDisconnect(&plugins.PlayerDisconnectEvent{Player: next, Username: "bob"})
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object after second disconnect = %d, want site %d", got, f.tables.PyreSiteID)
	}
}

// ---- upstream test 9: achey/camphor/ironwood/rosewood ----

func TestPyreWikiRowsLevelsAndXP(t *testing.T) {
	cases := []struct {
		obj     string
		level   int
		craftXP int // whole XP after truncation
	}{
		{"achey_tree_logs", 11, 10},
		{"camphor_logs", 76, 61},
		{"ironwood_logs", 90, 80},
		{"rosewood_logs", 97, 105},
	}
	for _, c := range cases {
		f := newPyreFixture(t)
		p, session := newPyrePlayer("alice", c.level, c.level)
		id := fixtureID(c.obj)
		give(p, pyreAxeID, 1)
		give(p, id, 1)
		ev := pyreItemEvent(p, f.site(), id)
		f.p.handleItemOnObject(ev)
		if got := lastMessage(session); got != "You place the logs on the pyre." {
			t.Errorf("%s build message = %q", c.obj, got)
		}
		if got := countItem(p, id); got != 0 {
			t.Errorf("%s logs = %d, want 0", c.obj, got)
		}
		if got := craftingXP(p); got != c.craftXP {
			t.Errorf("%s Crafting XP = %d, want %d", c.obj, got, c.craftXP)
		}

		f2 := newPyreFixture(t)
		low, lowSession := newPyrePlayer("bob", c.level-1, 99)
		give(low, pyreAxeID, 1)
		give(low, id, 1)
		f2.p.handleItemOnObject(pyreItemEvent(low, f2.site(), id))
		want := "You need a Crafting level of at least " + strconv.Itoa(c.level) + " to build that pyre."
		if got := lastMessage(lowSession); got != want {
			t.Errorf("%s low-level message = %q, want %q", c.obj, got, want)
		}
		if got := countItem(low, id); got != 1 {
			t.Errorf("%s low-level logs = %d, want 1 (kept)", c.obj, got)
		}
	}
}

// ---- spirit spawn + expiry ----

func TestPyreMangledSpiritSpawnAndExpiry(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.MangledBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.MangledBonesID)
	f.light(t, p, loaded)

	f.drive(6) // float: spirit spawns
	if len(f.spawns) != 1 {
		t.Fatalf("spawns = %d, want 1", len(f.spawns))
	}
	spawn := f.spawns[0]
	if spawn.id != f.tables.FerociousSpiritID || spawn.id != 5566 {
		t.Errorf("spawn id = %d, want 5566", spawn.id)
	}
	if spawn.loc != pyreSiteTile {
		t.Errorf("spawn loc = %+v, want %+v", spawn.loc, pyreSiteTile)
	}
	if spawn.owner != p {
		t.Error("spawn owner must be the pyre's player")
	}
	if got := spawn.npc.MovementCoordinator().GetRadius(); got != 0 {
		t.Errorf("spirit wander radius = %d, want 0", got)
	}
	if len(f.removed) != 0 {
		t.Fatal("spirit must not expire before 300 ticks")
	}
	f.drive(6) // restore site; spirit outlives the pyre
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object = %d, want site restored", got)
	}
	if len(f.removed) != 0 {
		t.Fatal("spirit must still live after the pyre restores")
	}
	f.drive(300) // expiry task (300 ticks from the float)
	if len(f.removed) != 1 || f.removed[0] != spawn.npc {
		t.Fatalf("removed = %v, want the spirit exactly once", f.removed)
	}
	f.drive(10)
	if len(f.removed) != 1 {
		t.Fatalf("removed = %d after extra ticks, want still 1", len(f.removed))
	}
}

// A mangled pyre whose owner leaves before floating
// spawns nothing (the reset wins, the task no-ops).
func TestPyreMangledLogoutBeforeFloatNoSpirit(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.MangledBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.MangledBonesID)
	f.light(t, p, loaded)
	p.SetRegistered(false)
	f.p.handleDisconnect(&plugins.PlayerDisconnectEvent{Player: p, Username: "alice"})
	f.drive(12)
	if len(f.spawns) != 0 {
		t.Fatalf("spawns = %d, want 0 after logout before float", len(f.spawns))
	}
	if got := f.current(t).ID(); got != f.tables.PyreSiteID {
		t.Fatalf("object = %d, want site %d", got, f.tables.PyreSiteID)
	}
}

// ---- ownership ----

func TestPyreOwnershipRefusal(t *testing.T) {
	f := newPyreFixture(t)
	owner, _ := newPyrePlayer("alice", 99, 99)
	give(owner, pyreAxeID, 1)
	give(owner, fixtureID("magic_logs"), 1)
	give(owner, f.tables.ChewedBonesID, 1)
	boat := f.buildMagic(t, owner)

	other, otherSession := newPyrePlayer("bob", 99, 99)
	give(other, f.tables.ChewedBonesID, 1)
	give(other, f.tables.TinderboxID, 1)
	ev := pyreItemEvent(other, boat, f.tables.ChewedBonesID)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("non-owner bones use must be handled")
	}
	if got := lastMessage(otherSession); got != "This pyre belongs to someone else." {
		t.Fatalf("ownership message = %q", got)
	}
	if got := countItem(other, f.tables.ChewedBonesID); got != 1 {
		t.Fatalf("non-owner bones = %d, want 1 (kept)", got)
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatID {
		t.Fatalf("object = %d, want boat unchanged", got)
	}
	// Ownership precedes item validity (TS order): any
	// item from a non-owner draws the same refusal.
	ev2 := pyreItemEvent(other, boat, f.tables.TinderboxID)
	f.p.handleItemOnObject(ev2)
	if !ev2.Handled || lastMessage(otherSession) != "This pyre belongs to someone else." {
		t.Fatalf("non-owner tinderbox use: handled=%v message=%q", ev2.Handled, lastMessage(otherSession))
	}
	// The owner proceeds normally afterwards.
	f.loadBones(t, owner, boat, f.tables.ChewedBonesID)
	ev3 := pyreItemEvent(other, f.current(t), f.tables.TinderboxID)
	f.p.handleItemOnObject(ev3)
	if !ev3.Handled || lastMessage(otherSession) != "This pyre belongs to someone else." {
		t.Fatalf("non-owner light use: handled=%v message=%q", ev3.Handled, lastMessage(otherSession))
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatBonesID {
		t.Fatalf("object = %d, want bones boat unchanged", got)
	}
}

// ---- Firemaking gates (bones + light) ----

func TestPyreFiremakingGates(t *testing.T) {
	f := newPyreFixture(t)
	// Crafting 85 builds magic; Firemaking 84 cannot load.
	p, session := newPyrePlayer("alice", 85, 84)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	ev := pyreItemEvent(p, boat, f.tables.ChewedBonesID)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("bones below the Firemaking gate must be handled")
	}
	if got := lastMessage(session); got != "You need a Firemaking level of at least 85 to light that pyre." {
		t.Fatalf("bones gate message = %q", got)
	}
	if got := countItem(p, f.tables.ChewedBonesID); got != 1 {
		t.Fatalf("bones = %d, want 1 (gate precedes consuming)", got)
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatID {
		t.Fatalf("object = %d, want boat unchanged", got)
	}

	// Raise Firemaking, load, then drain below the gate:
	// lighting refuses with no XP and no swap.
	setLevel(p, game.SkillFiremaking, 85)
	loaded := f.loadBones(t, p, boat, f.tables.ChewedBonesID)
	setLevel(p, game.SkillFiremaking, 84)
	ev2 := pyreItemEvent(p, loaded, f.tables.TinderboxID)
	f.p.handleItemOnObject(ev2)
	if !ev2.Handled {
		t.Fatal("lighting below the Firemaking gate must be handled")
	}
	if got := lastMessage(session); got != "You need a Firemaking level of at least 85 to light that pyre." {
		t.Fatalf("light gate message = %q", got)
	}
	if got := firemakingXP(p); got != 0 {
		t.Fatalf("Firemaking XP = %d, want 0 (gate precedes XP)", got)
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatBonesID {
		t.Fatalf("object = %d, want bones boat unchanged", got)
	}
}

// ---- bow lighting / fall-throughs ----

func TestPyreBowLightingAndFallThrough(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	give(p, pyreBowID, 1)
	give(p, pyreCrossbowID, 1)
	give(p, pyreTwistedID, 1)
	boat := f.buildMagic(t, p)
	loaded := f.loadBones(t, p, boat, f.tables.ChewedBonesID)

	for _, id := range []int{pyreCrossbowID, pyreTwistedID, f.tables.ChewedBonesID} {
		ev := pyreItemEvent(p, loaded, id)
		f.p.handleItemOnObject(ev)
		if ev.Handled {
			t.Errorf("item %d on the loaded pyre must fall through", id)
		}
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatBonesID {
		t.Fatalf("object = %d, want bones boat unchanged", got)
	}
	ev := pyreItemEvent(p, loaded, pyreBowID)
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("bow on the loaded pyre must be handled")
	}
	if got := lastMessage(session); got != "You light the pyre." {
		t.Fatalf("bow light message = %q", got)
	}
	if got := firemakingXP(p); got != 303 {
		t.Fatalf("Firemaking XP = %d, want 303", got)
	}
	if got := countItem(p, pyreBowID); got != 1 {
		t.Fatalf("bow = %d, want 1 (not consumed)", got)
	}
}

// A non-bone item on the boat falls through for the owner.
func TestPyreNonBoneOnBoatFallsThrough(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.TinderboxID, 1)
	boat := f.buildMagic(t, p)
	ev := pyreItemEvent(p, boat, f.tables.TinderboxID)
	f.p.handleItemOnObject(ev)
	if ev.Handled {
		t.Fatal("tinderbox on the unloaded boat must fall through")
	}
	if got := f.current(t).ID(); got != f.tables.PyreBoatID {
		t.Fatalf("object = %d, want boat unchanged", got)
	}
}

// ---- occupied + near ----

func TestPyreOccupiedRefusal(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 2)
	f.buildMagic(t, p)
	// A second log on the (stale) site object claims and
	// refuses: the tile is taken.
	ev := pyreItemEvent(p, f.site(), fixtureID("magic_logs"))
	f.p.handleItemOnObject(ev)
	if !ev.Handled {
		t.Fatal("log on an occupied site must be handled")
	}
	if got := lastMessage(session); got != "There is already a pyre here." {
		t.Fatalf("occupied message = %q", got)
	}
	if got := countItem(p, fixtureID("magic_logs")); got != 1 {
		t.Fatalf("magic logs = %d, want 1 (kept)", got)
	}
}

func TestPyreNearRules(t *testing.T) {
	f := newPyreFixture(t)
	p, session := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	// Out of reach: Construct claims silently.
	p.SetLocation(game.Location{X: pyreSiteTile.X + 3, Y: pyreSiteTile.Y, Z: 0})
	if !f.p.handleConstruct(constructEvent(p, f.site())) {
		t.Fatal("far Construct must still claim")
	}
	if len(session.messages) != 0 {
		t.Fatalf("far Construct messages = %v, want silent", session.messages)
	}
	if got := countItem(p, fixtureID("magic_logs")); got != 1 {
		t.Fatalf("far build consumed logs: %d left", got)
	}
	// Two tiles away builds (interaction distance 2).
	p.SetLocation(game.Location{X: pyreSiteTile.X + 2, Y: pyreSiteTile.Y, Z: 0})
	boat := f.buildMagic(t, p)
	// Out of reach bones fall through unhandled.
	p.SetLocation(game.Location{X: pyreSiteTile.X + 3, Y: pyreSiteTile.Y, Z: 0})
	ev := pyreItemEvent(p, boat, f.tables.ChewedBonesID)
	f.p.handleItemOnObject(ev)
	if ev.Handled {
		t.Fatal("far bones use must fall through")
	}
	if got := countItem(p, f.tables.ChewedBonesID); got != 1 {
		t.Fatalf("far bones consumed: %d left", got)
	}
	p.SetLocation(pyreSiteTile)
	f.loadBones(t, p, boat, f.tables.ChewedBonesID)
}

// pyreSizedDef is a sized ObjectDefinition for the
// footprint near check.
type pyreSizedDef struct {
	id    int
	sizeX int
	sizeY int
}

func (d pyreSizedDef) ID() int                   { return d.id }
func (d pyreSizedDef) Name() string              { return "funeral pyre" }
func (d pyreSizedDef) SizeX() int                { return d.sizeX }
func (d pyreSizedDef) SizeY() int                { return d.sizeY }
func (d pyreSizedDef) BlockingMask() int         { return 0 }
func (d pyreSizedDef) Interactions() []string    { return nil }
func (d pyreSizedDef) IsClippedDecoration() bool { return false }

// The boat is 1x2: near is footprint-aware, so a player
// two tiles past the far end still reaches it.
func TestPyreNearFootprint(t *testing.T) {
	f := newPyreFixture(t)
	// Swap in a 1x2 boat definition through a sized fake
	// (the shared fakeObjectDef is fixed 1x1).
	sized := &pyreSizedObjectManager{fakeObjectManager: f.objects, defs: map[int]plugins.ObjectDefinition{
		f.tables.PyreBoatID: pyreSizedDef{id: f.tables.PyreBoatID, sizeX: 1, sizeY: 2},
	}}
	f.fm.objects = sized

	p, _ := newPyrePlayer("alice", 99, 99)
	give(p, pyreAxeID, 1)
	give(p, fixtureID("magic_logs"), 1)
	give(p, f.tables.ChewedBonesID, 1)
	boat := f.buildMagic(t, p) // face 3: footprint 2 wide, 1 long
	// Face 3 is a quarter turn: width 2 (x 2503..2504),
	// length 1 (y 3498). Two tiles north is out of reach;
	// two tiles east of the far column reaches.
	p.SetLocation(game.Location{X: pyreSiteTile.X, Y: pyreSiteTile.Y + 3, Z: 0})
	ev := pyreItemEvent(p, boat, f.tables.ChewedBonesID)
	f.p.handleItemOnObject(ev)
	if ev.Handled {
		t.Fatal("bones 3 tiles north of a 2x1 footprint must fall through")
	}
	p.SetLocation(game.Location{X: pyreSiteTile.X + 3, Y: pyreSiteTile.Y, Z: 0})
	ev2 := pyreItemEvent(p, boat, f.tables.ChewedBonesID)
	f.p.handleItemOnObject(ev2)
	if !ev2.Handled {
		t.Fatal("bones 2 tiles past the footprint's far column must be handled")
	}
}

type pyreSizedObjectManager struct {
	*fakeObjectManager
	defs map[int]plugins.ObjectDefinition
}

func (m *pyreSizedObjectManager) Definition(id int, player *game.Player) plugins.ObjectDefinition {
	return m.defs[id]
}

// ---- axe / bow units ----

func TestPyreIsAxe(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	cases := []struct {
		id   int
		want bool
	}{
		{pyreAxeID, true}, // Rune axe
		{9003, true},      // Infernal axe
		{1275, false},     // Rune pickaxe
		{1373, false},     // Rune battleaxe
		{9001, false},     // Rune thrownaxe
		{9002, false},     // Dragon halberd
		{590, false},      // Tinderbox
		{999999, false},   // no name
	}
	for _, c := range cases {
		if got := f.p.isAxe(p, c.id); got != c.want {
			t.Errorf("isAxe(%d %q) = %v, want %v", c.id, pyreItemNames[c.id], got, c.want)
		}
	}
}

func TestPyreBowDetection(t *testing.T) {
	f := newPyreFixture(t)
	p, _ := newPyrePlayer("alice", 99, 99)
	cases := []struct {
		id   int
		want bool
	}{
		{pyreBowID, true},
		{pyreCrossbowID, false},
		{pyreTwistedID, false},
		{590, false},
	}
	for _, c := range cases {
		if got := f.fm.isFiremakingBow(p, c.id); got != c.want {
			t.Errorf("isFiremakingBow(%d %q) = %v, want %v", c.id, pyreItemNames[c.id], got, c.want)
		}
	}
}

// ---- tables round-trip ----

func TestPyreLogRoundTrip(t *testing.T) {
	spec := []struct {
		obj                  string
		realID               int
		craft, firemaking    int
		craftTenths, fmTenth int
	}{
		{"logs", 1511, 11, 11, 100, 400},
		{"achey_tree_logs", 2862, 11, 11, 100, 400},
		{"oak_logs", 1521, 25, 25, 150, 600},
		{"willow_logs", 1519, 40, 40, 225, 900},
		{"teak_logs", 6333, 45, 45, 262, 1050},
		{"arctic_pine_log", 10810, 52, 52, 312, 1250},
		{"maple_logs", 1517, 55, 55, 337, 1350},
		{"mahogany_logs", 6332, 60, 60, 393, 1575},
		{"yew_logs", 1515, 70, 70, 506, 2025},
		{"camphor_logs", 32904, 76, 76, 612, 2450},
		{"magic_logs", 1513, 85, 85, 759, 3038},
		{"ironwood_logs", 32907, 90, 90, 800, 3200},
		{"redwood_logs", 19669, 95, 95, 870, 3500},
		{"rosewood_logs", 32910, 97, 97, 1050, 4200},
	}
	if len(pyreLogRows) != len(spec) {
		t.Fatalf("pyre rows = %d, want %d", len(pyreLogRows), len(spec))
	}
	fixture := loadFixtureTables(t)
	if len(fixture.PyreLogs) != len(spec) || len(fixture.PyreByID) != len(spec) {
		t.Fatalf("fixture pyre tables: rows=%d byID=%d, want %d", len(fixture.PyreLogs), len(fixture.PyreByID), len(spec))
	}
	for i, want := range spec {
		row := fixture.PyreLogs[i]
		if row.Obj != want.obj || row.CraftLevel != want.craft || row.FiremakingLevel != want.firemaking ||
			row.CraftXPTenths != want.craftTenths || row.FiremakingXPTenths != want.fmTenth {
			t.Errorf("row %d = %+v, want %s %d/%d %d/%d", i, row, want.obj, want.craft, want.firemaking, want.craftTenths, want.fmTenth)
		}
		if row.ID != fixtureID(want.obj) {
			t.Errorf("row %s fixture ID = %d, want %d", want.obj, row.ID, fixtureID(want.obj))
		}
		if got := fixture.PyreLogByID(row.ID); got != row {
			t.Errorf("PyreLogByID(%d) = %v, want the %s row", row.ID, got, want.obj)
		}
		// The pyre and lighting tables agree on item ids.
		if lighting := fixture.LogByID(row.ID); lighting == nil || lighting.Obj != want.obj {
			t.Errorf("lighting row for %s = %v, want the shared gameval row", want.obj, lighting)
		}
	}
	if fixture.PyreSiteID != 25286 || fixture.PyreBoatID != 25265 || fixture.PyreBoatBonesID != 25266 ||
		fixture.PyreLitID != 25267 || fixture.PyreFloatingID != 25293 {
		t.Errorf("fixture pyre locs = %d/%d/%d/%d/%d", fixture.PyreSiteID, fixture.PyreBoatID, fixture.PyreBoatBonesID, fixture.PyreLitID, fixture.PyreFloatingID)
	}
	if fixture.ChewedBonesID != 11338 || fixture.MangledBonesID != 11337 || fixture.FerociousSpiritID != 5566 {
		t.Errorf("fixture bones/spirit = %d/%d/%d", fixture.ChewedBonesID, fixture.MangledBonesID, fixture.FerociousSpiritID)
	}
	if fixture.MagicLogsID != fixtureID("magic_logs") {
		t.Errorf("MagicLogsID = %d, want %d", fixture.MagicLogsID, fixtureID("magic_logs"))
	}

	// Real rev-242 cache: every pyre id resolves to the
	// upstream numeric constant.
	real, _ := loadRealTables(t)
	for i, want := range spec {
		if got := real.PyreLogs[i].ID; got != want.realID {
			t.Errorf("real row %s ID = %d, want %d", want.obj, got, want.realID)
		}
	}
	if real.PyreSiteID != 25286 || real.PyreBoatID != 25265 || real.PyreBoatBonesID != 25266 ||
		real.PyreLitID != 25267 || real.PyreFloatingID != 25293 {
		t.Errorf("real pyre locs = %d/%d/%d/%d/%d, want 25286/25265/25266/25267/25293",
			real.PyreSiteID, real.PyreBoatID, real.PyreBoatBonesID, real.PyreLitID, real.PyreFloatingID)
	}
	if real.ChewedBonesID != 11338 || real.MangledBonesID != 11337 || real.MagicLogsID != 1513 || real.FerociousSpiritID != 5566 {
		t.Errorf("real bones/magic/spirit = %d/%d/%d/%d, want 11338/11337/1513/5566",
			real.ChewedBonesID, real.MangledBonesID, real.MagicLogsID, real.FerociousSpiritID)
	}
}

func TestPyreLoadMissingGamevalFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.locs, "brut_burned_ground")
	delete(r.npcs, "brut_angry_spirit_bad")
	_, err := Load(r)
	if err == nil {
		t.Fatal("Load with missing pyre gamevals must fail")
	}
	if !strings.Contains(err.Error(), "brut_burned_ground") || !strings.Contains(err.Error(), "brut_angry_spirit_bad") {
		t.Fatalf("Load error = %v, want both missing gamevals listed", err)
	}
}
