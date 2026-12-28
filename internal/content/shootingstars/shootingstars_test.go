// Shooting Stars behaviour tests, ported from
// server/tests/shooting-stars.test.cjs: landing maths,
// the landing → mining depletion → despawn lifecycle,
// dust and XP accounting, the noticeboard, Dusuri, the
// gem table and the event answerers. The celestial ring
// tests are in celestialring_test.go.
package shootingstars

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ---- fixtures ----

type emittedEvent struct {
	name    string
	payload any
}

// fakeObjectDef is a plugins.ObjectDefinition naming one
// object (the mining fakeObjectDef shape).
type fakeObjectDef struct {
	name         string
	interactions []string
}

func (d fakeObjectDef) ID() int                   { return 0 }
func (d fakeObjectDef) Name() string              { return d.name }
func (d fakeObjectDef) SizeX() int                { return 1 }
func (d fakeObjectDef) SizeY() int                { return 1 }
func (d fakeObjectDef) BlockingMask() int         { return 0 }
func (d fakeObjectDef) Interactions() []string    { return d.interactions }
func (d fakeObjectDef) IsClippedDecoration() bool { return false }

// fakeObjects is an in-memory plugins.ObjectManagerAPI.
type fakeObjects struct {
	byTile map[game.Location][]plugins.GameObject
}

func newFakeObjects() *fakeObjects {
	return &fakeObjects{byTile: make(map[game.Location][]plugins.GameObject)}
}

func (f *fakeObjects) Register(obj plugins.GameObject, playerUpdate bool) {
	if obj != nil {
		f.byTile[obj.Location()] = append(f.byTile[obj.Location()], obj)
	}
}

func (f *fakeObjects) Deregister(obj plugins.GameObject, playerUpdate bool) {
	if obj == nil {
		return
	}
	loc := obj.Location()
	kept := f.byTile[loc][:0]
	for _, o := range f.byTile[loc] {
		if o != obj {
			kept = append(kept, o)
		}
	}
	f.byTile[loc] = kept
}

func (f *fakeObjects) ReplaceInPlace(outgoing, incoming plugins.GameObject) {
	f.Deregister(outgoing, false)
	f.Register(incoming, false)
}

func (f *fakeObjects) ObjectsAt(loc game.Location) []plugins.GameObject { return f.byTile[loc] }
func (f *fakeObjects) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return f.byTile[loc]
}
func (f *fakeObjects) ObjectsInRegion(regionX, regionY int) []plugins.GameObject { return nil }
func (f *fakeObjects) Exists(id int, loc game.Location) bool {
	return len(f.byTile[loc]) > 0
}
func (f *fakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	for _, obj := range f.byTile[loc] {
		if obj.ID() == id {
			return obj
		}
	}
	return nil
}
func (f *fakeObjects) Find(player *game.Player, id int, loc game.Location) plugins.GameObject {
	return f.Get(id, loc)
}
func (f *fakeObjects) StillStands(player *game.Player, id int, loc game.Location, obj plugins.GameObject) bool {
	return f.Get(id, loc) == obj
}
func (f *fakeObjects) ExistsObject(obj plugins.GameObject) bool {
	return obj != nil && f.Get(obj.ID(), obj.Location()) == obj
}
func (f *fakeObjects) Definition(id int, player *game.Player) plugins.ObjectDefinition { return nil }
func (f *fakeObjects) RemovePluginObjects() int                                        { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject                            { return nil }

// fakeItemDefs makes stardust and crystal shards stackable
// (the arceuus fakeItemDefs shape).
type fakeItemDefs struct{ stackable map[int]bool }

func (f fakeItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f fakeItemDefs) IsNoted(id int) bool          { return false }
func (f fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeItemDefs) Requirements(id int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool      { return true }
func (f fakeItemDefs) IsSellable(id int) bool       { return true }
func (f fakeItemDefs) IsDropable(id int) bool       { return true }
func (f fakeItemDefs) UnNote(id int) int            { return id }
func (f fakeItemDefs) PlaceholderID(id int) int     { return -1 }

type typedMessage struct {
	chatType int
	message  string
}

type stringSend struct {
	uid  int
	text string
}

type scriptSend struct {
	id   int
	args []game.ClientScriptArg
}

// fakeSession records what the plugin sends a player (the
// ralosrise fakeSession shape, extended with jingles,
// packets, interfaces and client scripts).
type fakeSession struct {
	game.SessionPort
	messages []string
	typed    []typedMessage
	sounds   []int
	varbits  map[int]int
	jingles  []int
	packets  [][]byte
	ifaces   []int
	strings  []stringSend
	scripts  []scriptSend
	chatbox  int
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType, message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int                           { return s.varbits[id] }
func (s *fakeSession) SendJingle(id, delay int)                       { s.jingles = append(s.jingles, id) }
func (s *fakeSession) SendPacket(packet []byte)                       { s.packets = append(s.packets, packet) }
func (s *fakeSession) SendInterface(id int)                           { s.ifaces = append(s.ifaces, id) }
func (s *fakeSession) CloseChatboxFor(owner any) bool                 { return true }
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatbox = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(text string, uid int) {
	s.strings = append(s.strings, stringSend{uid, text})
}
func (s *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptSend{id, args})
}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, zoom int) {}
func (s *fakeSession) SendInterfaceScript(int)                    {}
func (s *fakeSession) SendInterfaceRemoval()                      { s.chatbox = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool        { return groupID == s.chatbox }
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }

// boxText is the mesbox/statement lines, minus the
// continue prompt.
func (s *fakeSession) boxText() []string {
	var out []string
	for _, send := range s.strings {
		if send.text != "Click here to continue" {
			out = append(out, send.text)
		}
	}
	return out
}

func (s *fakeSession) spam() []string {
	var out []string
	for _, m := range s.typed {
		if m.chatType == protocol.ChatTypeSpam {
			out = append(out, m.message)
		}
	}
	return out
}

func (s *fakeSession) hasMessage(want string) bool {
	for _, message := range s.messages {
		if strings.Contains(message, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) hasSound(want int) bool {
	for _, sound := range s.sounds {
		if sound == want {
			return true
		}
	}
	return false
}

// stringAt is the last string sent to a component uid.
func (s *fakeSession) stringAt(uid int) (string, bool) {
	for i := len(s.strings) - 1; i >= 0; i-- {
		if s.strings[i].uid == uid {
			return s.strings[i].text, true
		}
	}
	return "", false
}

// testEnv is one plugin registration over the fixture
// tables with the event answerers the TS test's fakeApi
// installs.
type testEnv struct {
	t       *testing.T
	s       *stars
	hub     *plugins.Hub
	objects *fakeObjects

	players  []*game.Player
	emits    []emittedEvent
	handlers map[string][]func(any)

	spawned []*game.NPC
	removed []*game.NPC

	randQueue []float64
	randValue float64
	now       int64

	pickaxe      *mining.Pickaxe
	xpMultiplier float64
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{
		t:            t,
		objects:      newFakeObjects(),
		handlers:     make(map[string][]func(any)),
		randValue:    0.5,
		now:          1_700_000_000_000,
		xpMultiplier: 1,
		pickaxe:      &mining.Pickaxe{ID: fixtureID("rune_pickaxe"), Key: "rune", AttemptIntervalTicks: 3, Animation: 624},
	}
	s := newStars()
	s.tables = loadFixtureTables(t)
	env.s = s
	s.ticksToLanding = 1 << 30 // the scheduler lands nothing unless a test says so
	s.resetBoardForTests()     // no file IO unless a board test loads
	s.randFloat = func() float64 {
		if len(env.randQueue) > 0 {
			value := env.randQueue[0]
			env.randQueue = env.randQueue[1:]
			return value
		}
		return env.randValue
	}
	s.nowFunc = func() int64 { return env.now }
	s.playersFunc = func() []*game.Player { return env.players }
	s.emit = env.emit
	// Area sounds broadcast to the network players.
	game.SetNetworkPlayerSource(func() []*game.Player { return env.players })

	hub := plugins.NewHub([]plugins.Plugin{s.plugin()}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	env.hub = hub
	hub.SetObjectManager(env.objects)
	hub.SetNpcSpawner(func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		env.spawned = append(env.spawned, npc)
		return npc
	})
	hub.SetNpcRemover(func(npc *game.NPC) bool {
		env.removed = append(env.removed, npc)
		return true
	})
	resolver := newFixtureResolver()
	hub.SetItemResolver(func(id int) (string, bool) {
		return resolver.names[id], id == fixtureID("cert_elven_signet")
	})
	hub.SetItemActionsResolver(func(id int) []string {
		return []string{"Charge", "Check", "Uncharge", "", "Drop"}
	})
	hub.Load()
	// Register captured the hub emit; the tests dispatch
	// through env.emit so answerers can be faked.
	s.emit = env.emit

	// The answerers the TS test's fakeApi installs.
	env.on("shooting-stars:landed", s.boardLanded)
	env.on("shooting-stars:current", s.locateStar)
	env.on("shooting-stars:forecast", s.forecast)
	env.on("random-events:eligibility", s.denyRandomEvents)
	env.on("mining:level-boost", s.addBoost)
	env.on("mining:best-pickaxe", func(payload any) {
		if request, ok := payload.(*mining.BestPickaxeRequest); ok {
			request.Pickaxe = env.pickaxe
		}
	})
	env.on("mining:roll-interval", func(payload any) {
		if request, ok := payload.(*mining.RollIntervalRequest); ok && request.Pickaxe != nil {
			ticks := request.Pickaxe.AttemptIntervalTicks
			request.Ticks = &ticks
		}
	})
	env.on("mining:xp-multiplier", func(payload any) {
		if request, ok := payload.(*mining.XpMultiplierRequest); ok {
			request.Multiplier *= env.xpMultiplier
		}
	})
	return env
}

func (e *testEnv) on(name string, handler func(any)) {
	e.handlers[name] = append(e.handlers[name], handler)
}

func (e *testEnv) emit(name string, payload any) {
	e.emits = append(e.emits, emittedEvent{name: name, payload: payload})
	for _, handler := range e.handlers[name] {
		handler(payload)
	}
}

// emitted returns the payloads emitted under name.
func (e *testEnv) emitted(name string) []any {
	var out []any
	for _, event := range e.emits {
		if event.name == name {
			out = append(out, event.payload)
		}
	}
	return out
}

// player builds a registered player west of the Varrock
// star tile, Mining 99.
func (e *testEnv) player(username string) (*game.Player, *fakeSession) {
	e.t.Helper()
	p := game.NewPlayer(username, game.Location{X: 3257, Y: 3408, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{varbits: make(map[int]int), chatbox: -1}
	p.Session = session
	p.SetItemDefinitions(fakeItemDefs{stackable: map[int]bool{
		e.s.tables.StardustID:     true,
		e.s.tables.CrystalShardID: true,
	}})
	setLevel(p, game.SkillHitpoints, 99)
	setLevel(p, game.SkillMining, 99)
	e.players = append(e.players, p)
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func give(p *game.Player, obj string, amount int) {
	p.Inventory().Adds(fixtureID(obj), amount)
}

func amountOf(p *game.Player, id int) int { return p.Inventory().GetAmount(id) }

func xpOf(p *game.Player, skill int) int { return p.Skills().Experience(skill) }

// runTicks advances the plugin's global tick (the TS
// runTicks helper).
func (e *testEnv) runTicks(n int) {
	for range n {
		e.s.processTick(0)
	}
}

// landedStar lands a star at the Varrock site and runs its
// landing ticks (the TS landedStar helper).
func (e *testEnv) landedStar(size int) *starState {
	e.t.Helper()
	index := varrockSiteIndex(e.t)
	star := e.s.land(&e.s.tables.Sites[index], size, index)
	for range LandingTicks {
		e.s.starTick(star)
	}
	return star
}

func starEvent(p *game.Player, star *starState, option string) *plugins.ObjectInteractionEvent {
	click := 1
	if option == "Prospect" {
		click = 2
	}
	return &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     star.object,
		ObjectID:   star.object.ID(),
		Definition: fakeObjectDef{name: "Crashed Star", interactions: []string{"Mine", "Prospect"}},
		ClickType:  click,
		Option:     option,
		HasOption:  true,
		Location:   game.Location{X: star.x, Y: star.y, Z: star.z},
	}
}

// clickMine clicks Mine on the star.
func (e *testEnv) clickMine(p *game.Player, star *starState) bool {
	return e.s.mine(starEvent(p, star, "Mine"))
}

// ---- landing maths (TS tests: landing maths, site rolls) ----

func TestRollSize(t *testing.T) {
	env := newTestEnv(t)
	env.randQueue = []float64{0}
	if got := rollSize(env.s.roll); got != 9 {
		t.Errorf("rollSize(0) = %d, want 9", got)
	}
	env.randQueue = []float64{0.999}
	if got := rollSize(env.s.roll); got != 6 {
		t.Errorf("rollSize(0.999) = %d, want 6", got)
	}
	env.randQueue = []float64{0.5}
	if got := rollSize(env.s.roll); got != 7 {
		t.Errorf("rollSize(0.5) = %d, want 7", got)
	}
}

func TestNextInterval(t *testing.T) {
	env := newTestEnv(t)
	env.randQueue = []float64{0}
	if got := env.s.nextInterval(); got != 7500 {
		t.Errorf("nextInterval(0) = %d, want 7500", got)
	}
	env.randQueue = []float64{0.999}
	if got := env.s.nextInterval(); got < 10400 || got > 10500 {
		t.Errorf("nextInterval(0.999) = %d, want 10400..10500", got)
	}
	if got := minutesToTicks(1.5); got != 150 {
		t.Errorf("minutesToTicks(1.5) = %d, want 150", got)
	}
	if got := minutesToTicks(0.004); got != 1 {
		t.Errorf("minutesToTicks(0.004) = %d, want 1 (at least one tick)", got)
	}
}

// regularSiteList is the sites a roll can land on:
// everything but Darkmeyer, in order.
func regularSiteList() []int {
	var out []int
	for i := range siteRows {
		if i != darkmeyerSiteIndex {
			out = append(out, i)
		}
	}
	return out
}

func TestRollSite(t *testing.T) {
	env := newTestEnv(t)
	regular := regularSiteList()
	if len(regular) != 82 {
		t.Fatalf("regular sites = %d, want 82", len(regular))
	}
	// Roll 0 → the first regular site; roll near 1 → the last.
	env.randQueue = []float64{0}
	if got := rollSite(env.s.roll, -1); got != regular[0] {
		t.Errorf("rollSite(0) = %d, want %d", got, regular[0])
	}
	env.randQueue = []float64{0.99999}
	if got := rollSite(env.s.roll, -1); got != regular[len(regular)-1] {
		t.Errorf("rollSite(0.99999) = %d, want %d", got, regular[len(regular)-1])
	}
	// Rolling the previous site again redirects to Darkmeyer.
	varrock := varrockSiteIndex(t)
	position := -1
	for i, index := range regular {
		if index == varrock {
			position = i
		}
	}
	env.randQueue = []float64{(float64(position) + 0.5) / float64(len(regular))}
	if got := rollSite(env.s.roll, varrock); got != darkmeyerSiteIndex {
		t.Errorf("repeat rollSite = %d, want Darkmeyer %d", got, darkmeyerSiteIndex)
	}
	// After Darkmeyer the roll is a regular site again.
	env.randQueue = []float64{(float64(position) + 0.5) / float64(len(regular))}
	if got := rollSite(env.s.roll, darkmeyerSiteIndex); got != varrock {
		t.Errorf("rollSite after Darkmeyer = %d, want Varrock %d", got, varrock)
	}
	// No roll ever lands on Darkmeyer directly.
	for i := range 82 {
		env.randQueue = []float64{(float64(i) + 0.5) / 82}
		if got := rollSite(env.s.roll, -1); got == darkmeyerSiteIndex {
			t.Fatalf("roll %d landed on Darkmeyer", i)
		}
	}
}

func TestDustChanceAndRequirements(t *testing.T) {
	if got := dustChance(1); got != 29 {
		t.Errorf("dustChance(1) = %v, want 29", got)
	}
	if got := dustChance(99); got != 46 {
		t.Errorf("dustChance(99) = %v, want 46", got)
	}
	if got := dustChance(50); got < 37.4 || got > 37.6 {
		t.Errorf("dustChance(50) = %v, want ~37.5", got)
	}
	if got := dustChance(0); got != 29 {
		t.Errorf("dustChance(0) = %v, want 29 (clamped)", got)
	}
	if got := dustChance(120); got != 46 {
		t.Errorf("dustChance(120) = %v, want 46 (clamped)", got)
	}
	if got := levelRequired(&starState{size: 7}); got != 70 {
		t.Errorf("levelRequired(size 7) = %d, want 70", got)
	}
	if got := headbarFill(0); got != 50 {
		t.Errorf("headbarFill(0) = %d, want 50", got)
	}
	if got := headbarFill(10); got != 45 {
		t.Errorf("headbarFill(10) = %d, want 45", got)
	}
	if got := headbarFill(100); got != 0 {
		t.Errorf("headbarFill(100) = %d, want 0", got)
	}
}

// TestForecastDarkmeyer: a repeat forecast rolls the same
// site, redirects to Darkmeyer, and the scheduled landing
// replaces the old star there (TS Darkmeyer test).
func TestForecastDarkmeyer(t *testing.T) {
	env := newTestEnv(t)
	env.s.startScheduler()
	if env.s.ticksToLanding < 2000 || env.s.ticksToLanding > 5000 {
		t.Errorf("first countdown = %d, want 2000..5000", env.s.ticksToLanding)
	}
	old := env.landedStar(9)
	// Every roll lands on Varrock, the site just used.
	regular := regularSiteList()
	position := -1
	for i, index := range regular {
		if index == varrockSiteIndex(t) {
			position = i
		}
	}
	env.randValue = (float64(position) + 0.5) / float64(len(regular))
	env.s.ticksToLanding = 1
	forecast := map[string]any{"region": nil, "minutes": 0}
	env.s.forecast(forecast)
	if forecast["region"] != "Morytania" {
		t.Errorf("forecast region = %v, want Morytania", forecast["region"])
	}
	if minutes, _ := forecast["minutes"].(float64); minutes != 0.01 {
		t.Errorf("forecast minutes = %v, want 0.01", forecast["minutes"])
	}
	if env.s.nextSiteIndex != darkmeyerSiteIndex {
		t.Fatalf("next site = %d, want Darkmeyer", env.s.nextSiteIndex)
	}
	// The forecast is stable: a second ask does not re-roll.
	again := map[string]any{"region": nil, "minutes": 0}
	env.s.forecast(again)
	if again["region"] != "Morytania" || env.s.nextSiteIndex != darkmeyerSiteIndex {
		t.Error("second forecast re-rolled")
	}
	// The scheduled tick replaces the old star.
	env.runTicks(1)
	if !old.gone || old.object != nil || old.headbarNPC != nil {
		t.Error("old star not fully removed")
	}
	star := env.s.star
	if star == nil || star.x != 3635 || star.y != 3340 {
		t.Fatalf("new star = %+v, want Darkmeyer 3635,3340", star)
	}
	if env.s.lastSiteIndex != darkmeyerSiteIndex {
		t.Errorf("last site = %d, want Darkmeyer", env.s.lastSiteIndex)
	}
	if env.s.nextSiteIndex != varrockSiteIndex(t) {
		t.Errorf("next site = %d, want Varrock", env.s.nextSiteIndex)
	}
	if env.s.ticksToLanding < 7500 || env.s.ticksToLanding > 10500 {
		t.Errorf("next countdown = %d, want 7500..10500", env.s.ticksToLanding)
	}
}

// TestStarLands: the landing loc crashes into the size
// loc and spawns the headbar NPC (TS landing-loc test).
func TestStarLands(t *testing.T) {
	env := newTestEnv(t)
	index := varrockSiteIndex(t)
	star := env.s.land(&env.s.tables.Sites[index], 8, index)
	if star.object.ID() != env.s.tables.LandingLoc {
		t.Errorf("falling object = %d, want the landing loc", star.object.ID())
	}
	if star.landingTicks <= 0 {
		t.Error("star landed before its ticks")
	}
	for range LandingTicks {
		env.s.starTick(star)
	}
	if star.landingTicks > 0 {
		t.Error("star not landed after its ticks")
	}
	if star.object.ID() != env.s.tables.SizeLoc(8) {
		t.Errorf("crashed object = %d, want the size-8 loc", star.object.ID())
	}
	if star.headbarNPC == nil || star.headbarNPC.ID != env.s.tables.HeadbarNPC {
		t.Errorf("headbar npc = %v, want %d", star.headbarNPC, env.s.tables.HeadbarNPC)
	}
	if star.headbarFill != 50 {
		t.Errorf("headbar fill = %d, want 50", star.headbarFill)
	}
	if len(env.objects.ObjectsAt(game.Location{X: 3258, Y: 3408, Z: 0})) != 1 {
		t.Error("star object not registered on its tile")
	}
	// The landed emit reached the noticeboard.
	if len(env.emitted("shooting-stars:landed")) != 1 {
		t.Error("landed event not emitted")
	}
}

// TestStarCommand: ::star describes, spawns and despawns
// (Landing.starCommand).
func TestStarCommand(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("commander")
	command := func(parts ...string) {
		env.s.starCommand(&game.CommandEvent{Player: p, Base: "star", Parts: append([]string{"star"}, parts...)})
	}
	command()
	if !session.hasMessage("No star has landed.") {
		t.Errorf("messages = %v, want the no-star line", session.messages)
	}
	command("spawn", "9", "here")
	star := env.s.star
	if star == nil || star.size != 9 || star.x != 3258 || star.y != 3408 {
		t.Fatalf("spawned star = %+v, want size 9 at 3258,3408", star)
	}
	if !session.hasMessage("Star at ::star spawn here") {
		t.Errorf("messages = %v", session.messages)
	}
	command()
	if !session.hasMessage("landing, found by nobody yet") {
		t.Errorf("describe = %v", session.messages)
	}
	// An out-of-range size rolls one; the site number is taken.
	command("spawn", "42", "1")
	if env.s.star == nil || env.s.star.size < 6 || env.s.star.size > 9 {
		t.Errorf("rolled star = %+v", env.s.star)
	}
	if env.s.star.x != env.s.tables.Sites[1].X || env.s.star.y != env.s.tables.Sites[1].Y {
		t.Errorf("site-1 star at %d,%d, want %d,%d", env.s.star.x, env.s.star.y, env.s.tables.Sites[1].X, env.s.tables.Sites[1].Y)
	}
	// An out-of-range site number rolls a site.
	command("spawn", "9", "999")
	if env.s.star == nil || env.s.star.size != 9 {
		t.Errorf("star after bad site = %+v", env.s.star)
	}
}

// TestCurrentAndEligibility: the current-star answerer
// and the random-event exclusion (TS random-events test).
func TestCurrentAndEligibility(t *testing.T) {
	env := newTestEnv(t)
	// No star: nothing answers.
	current := &CurrentRequest{}
	env.s.locateStar(current)
	if current.Tile != nil {
		t.Error("current answered with no star")
	}
	index := varrockSiteIndex(t)
	star := env.s.land(&env.s.tables.Sites[index], 9, index)
	// A falling star does not exclude random events.
	near := func(x, y, z int) bool {
		p := game.NewPlayer("probe", game.Location{X: x, Y: y, Z: z})
		request := &EligibilityRequest{Player: p}
		env.s.denyRandomEvents(request)
		return request.Allowed != nil && !*request.Allowed
	}
	if near(3258, 3408, 0) {
		t.Error("falling star excluded random events")
	}
	for range LandingTicks {
		env.s.starTick(star)
	}
	// The current tile is the star's south-west tile.
	env.s.locateStar(current)
	if current.Tile == nil || *current.Tile != [3]int{3257, 3408, 0} {
		t.Errorf("current tile = %v, want [3257 3408 0]", current.Tile)
	}
	if !near(3258, 3408, 0) || !near(3273, 3423, 0) {
		t.Error("landed star did not exclude its tiles")
	}
	if near(3274, 3408, 0) {
		t.Error("tile at +16 excluded")
	}
	if near(3258, 3408, 1) {
		t.Error("different plane excluded")
	}
	// An existing invitation is overridden.
	p := game.NewPlayer("invited", game.Location{X: 3258, Y: 3408, Z: 0})
	allowed := true
	request := &EligibilityRequest{Player: p, Allowed: &allowed}
	env.s.denyRandomEvents(request)
	if request.Allowed == nil || *request.Allowed {
		t.Error("existing allowed=true not overridden")
	}
	// Removal releases the exclusion.
	env.s.removeStar(star)
	if near(3258, 3408, 0) {
		t.Error("removed star still excludes")
	}
	fresh := &CurrentRequest{}
	env.s.locateStar(fresh)
	if fresh.Tile != nil {
		t.Error("current answered after removal")
	}
}

// ---- discovery and mining (TS tests) ----

func TestDiscovery(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, session := env.player("finder")
	if !env.clickMine(p, star) {
		t.Fatal("discovery click not claimed")
	}
	if len(session.jingles) != 1 || session.jingles[0] != 287 {
		t.Errorf("jingles = %v, want [287]", session.jingles)
	}
	box := session.boxText()
	if len(box) == 0 || !strings.Contains(box[0], "first person to find this star") {
		t.Errorf("mesbox = %v", box)
	}
	if session.varbits[env.s.tables.BonusDustVarbit] != 300 {
		t.Errorf("bonus varbit = %d, want 300", session.varbits[env.s.tables.BonusDustVarbit])
	}
	if session.varbits[env.s.tables.MinedVarbit] != 1 {
		t.Errorf("mined varbit = %d, want 1", session.varbits[env.s.tables.MinedVarbit])
	}
	if star.discoveredBy != "finder" {
		t.Errorf("discoveredBy = %q, want finder", star.discoveredBy)
	}
	if env.s.sessions[p] != nil {
		t.Error("discovery click started mining")
	}
	// The board recorded the finder.
	if len(env.s.board.records) != 1 || env.s.board.records[0].Finder == nil || *env.s.board.records[0].Finder != "finder" {
		t.Errorf("board = %+v", env.s.board.records)
	}
	if attributeInt(p, StarsFoundAttribute) != 1 {
		t.Error("stars-found attribute not incremented")
	}
}

// TestMiningLoop: swing, miss, doubled dust, XP, sound,
// bonus countdown (TS mining test).
func TestMiningLoop(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, session := env.player("miner")
	env.clickMine(p, star) // discovery: bonus 300
	before := xpOf(p, game.SkillMining)
	env.clickMine(p, star) // start mining
	if session.varbits[env.s.tables.LastMinedSizeVarbit] != 9 {
		t.Errorf("last-mined varbit = %d, want 9", session.varbits[env.s.tables.LastMinedSizeVarbit])
	}
	if len(session.spam()) != 0 {
		t.Error("swing message sent on the click tick")
	}
	env.runTicks(1)
	if spam := session.spam(); len(spam) != 1 || spam[0] != "You swing your pick at the star." {
		t.Errorf("spam = %v, want the swing line", spam)
	}
	// A miss: 0.5 fails the gem table and the 46% dust roll.
	env.randValue = 0.5
	env.runTicks(3)
	if got := amountOf(p, env.s.tables.StardustID); got != 0 {
		t.Errorf("stardust after miss = %d, want 0", got)
	}
	// A hit: the bonus doubles the dust.
	env.randValue = 0.1
	env.runTicks(3)
	if got := amountOf(p, env.s.tables.StardustID); got != 2 {
		t.Errorf("stardust after hit = %d, want 2", got)
	}
	if got := xpOf(p, game.SkillMining) - before; got != 32 {
		t.Errorf("Mining XP = %d, want 32", got)
	}
	if !session.hasSound(3600) {
		t.Errorf("sounds = %v, want 3600", session.sounds)
	}
	// The mining events rode along.
	if len(env.emitted("mining:count-ore")) != 1 {
		t.Error("count-ore not emitted")
	}
	if len(env.emitted("minigame:points")) != 1 {
		t.Error("minigame:points not emitted")
	}
	success := env.emitted("mining:success")
	if len(success) != 1 {
		t.Fatalf("success emits = %d, want 1", len(success))
	}
	if event, ok := success[0].(*mining.SuccessEvent); !ok || event.PetBase != 521550 || event.Skill != game.SkillMining {
		t.Errorf("success payload = %+v", success[0])
	}
	// Spend the bonus down: at 1 left the next hit uses it up.
	env.s.setBonusDust(p, 1)
	env.runTicks(3)
	if got := amountOf(p, env.s.tables.StardustID); got != 4 {
		t.Errorf("stardust after bonus hit = %d, want 4", got)
	}
	if !session.hasMessage("Your star discovery bonus has been used up.") {
		t.Errorf("messages = %v, want the used-up line", session.messages)
	}
	env.runTicks(3)
	if got := amountOf(p, env.s.tables.StardustID); got != 5 {
		t.Errorf("stardust after bonus = %d, want 5 (single)", got)
	}
}

// TestMiningF2P: free-to-play worlds give 16 XP.
func TestMiningF2P(t *testing.T) {
	env := newTestEnv(t)
	env.s.membersWorld = false
	star := env.landedStar(9)
	p, _ := env.player("freeplayer")
	env.clickMine(p, star)
	before := xpOf(p, game.SkillMining)
	env.clickMine(p, star)
	env.randValue = 0.1
	env.runTicks(4)
	if got := xpOf(p, game.SkillMining) - before; got != 16 {
		t.Errorf("F2P Mining XP = %d, want 16", got)
	}
}

// TestProspectorMultiplier: the xp-multiplier answer
// scales the grant; Go XP is integral, so 32.8 truncates
// to 32 (residual (b)).
func TestProspectorMultiplier(t *testing.T) {
	env := newTestEnv(t)
	env.xpMultiplier = 1.025
	star := env.landedStar(9)
	p, _ := env.player("prospector")
	env.clickMine(p, star)
	before := xpOf(p, game.SkillMining)
	env.clickMine(p, star)
	env.randValue = 0.1
	env.runTicks(4)
	payloads := env.emitted("mining:xp-multiplier")
	if len(payloads) != 1 {
		t.Fatalf("xp-multiplier emits = %d", len(payloads))
	}
	if request, ok := payloads[0].(*mining.XpMultiplierRequest); !ok || request.Multiplier != 1.025 {
		t.Errorf("multiplier payload = %+v", payloads[0])
	}
	if got := xpOf(p, game.SkillMining) - before; got != 32 {
		t.Errorf("XP with prospector = %d, want 32 (32.8 truncated)", got)
	}
}

// TestMiningRefusals: no pickaxe, the level gate (with
// the poke), and a full inventory.
func TestMiningRefusals(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(7)
	p, session := env.player("refused")
	env.clickMine(p, star) // discovery
	env.pickaxe = nil
	env.clickMine(p, star)
	if !session.hasMessage("You don't have a pickaxe which you can use.") {
		t.Errorf("messages = %v", session.messages)
	}
	env.pickaxe = &mining.Pickaxe{ID: fixtureID("rune_pickaxe"), Key: "rune", AttemptIntervalTicks: 3, Animation: 624}
	setLevel(p, game.SkillMining, 60)
	env.clickMine(p, star)
	if !session.hasMessage("You need a Mining level of at least 70 to mine this layer.") {
		t.Errorf("messages = %v", session.messages)
	}
	if star.pokedTick != env.s.tick {
		t.Errorf("pokedTick = %d, want %d", star.pokedTick, env.s.tick)
	}
	if env.s.sessions[p] != nil {
		t.Error("refused player is mining")
	}
	// A full inventory with no stardust stack refuses.
	setLevel(p, game.SkillMining, 99)
	for range 28 {
		give(p, "rune_pickaxe", 1)
	}
	env.clickMine(p, star)
	if !session.hasMessage("Not enough space in your inventory.") {
		t.Errorf("messages = %v", session.messages)
	}
	if env.s.sessions[p] != nil {
		t.Error("full-inventory player is mining")
	}
	// With a stardust stack carried, mining goes on.
	p.Inventory().DeleteNumber(fixtureID("rune_pickaxe"), 1)
	give(p, "star_dust", 1)
	env.clickMine(p, star)
	if env.s.sessions[p] == nil {
		t.Error("player with a stardust stack did not start mining")
	}
}

// TestSwingVarbits: time-since-landed and last-mined-size
// ride the clicks and the swing (TS swing test).
func TestSwingVarbits(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, session := env.player("watcher")
	env.clickMine(p, star)
	env.runTicks(5)
	if !env.s.prospect(starEvent(p, star, "Prospect")) {
		t.Fatal("Prospect not claimed")
	}
	if got := session.varbits[env.s.tables.TimeSinceLandedVarbit]; got != 5 {
		t.Errorf("prospect time varbit = %d, want 5", got)
	}
	env.clickMine(p, star)
	if got := session.varbits[env.s.tables.LastMinedSizeVarbit]; got != 9 {
		t.Errorf("last-mined varbit = %d, want 9", got)
	}
	env.runTicks(1)
	if got := session.varbits[env.s.tables.TimeSinceLandedVarbit]; got != 6 {
		t.Errorf("swing time varbit = %d, want 6", got)
	}
	// The noreachforward sequence resolves; a keyless
	// pickaxe keeps its own animation.
	if got := env.s.swingAnimation(&mining.Pickaxe{Key: "infernal", Animation: 4482}); got != 7002 {
		t.Errorf("infernal swing = %d, want the noreachforward seq", got)
	}
	if got := env.s.swingAnimation(&mining.Pickaxe{Animation: 624}); got != 624 {
		t.Errorf("keyless swing = %d, want 624", got)
	}
}

// TestBonusMessages: every 50 bonus dust, the reminder
// (TS bonus-message test).
func TestBonusMessages(t *testing.T) {
	if got := bonusLeftMessage(250); got != "Your star discovery bonus will grant you another 250 star dust before it runs out." {
		t.Errorf("bonusLeftMessage(250) = %q", got)
	}
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, session := env.player("bonused")
	env.clickMine(p, star)
	env.s.setBonusDust(p, 251)
	env.clickMine(p, star)
	env.randValue = 0.1
	env.runTicks(4)
	if got := bonusDust(p); got != 250 {
		t.Errorf("bonus = %d, want 250", got)
	}
	if !session.hasMessage("Your star discovery bonus will grant you another 250 star dust before it runs out.") {
		t.Errorf("messages = %v", session.messages)
	}
}

// TestLayers: the star depletes through its sizes while
// mined, pauses unmined, and disintegrates (TS layers
// test).
func TestLayers(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(2)
	p, session := env.player("layered")
	env.clickMine(p, star)
	env.clickMine(p, star)
	env.randValue = 0.99 // every attempt misses; the layer still wears
	env.runTicks(70)
	if star.percent != 10 {
		t.Errorf("percent = %d, want 10", star.percent)
	}
	if star.headbarFill != 45 {
		t.Errorf("headbar fill = %d, want 45", star.headbarFill)
	}
	// Stop mining: no progress.
	env.s.forget(p)
	env.runTicks(100)
	if star.percent != 10 {
		t.Errorf("percent unmined = %d, want 10", star.percent)
	}
	// Resume: the layer gives way, sessions stop.
	env.clickMine(p, star)
	env.runTicks(630)
	if star.size != 1 || star.object.ID() != env.s.tables.SizeLoc(1) {
		t.Errorf("star = size %d loc %d, want size 1", star.size, star.object.ID())
	}
	if env.s.sessions[p] != nil {
		t.Error("session survived the layer change")
	}
	if !session.hasSound(4925) {
		t.Errorf("sounds = %v, want the layer sound 4925", session.sounds)
	}
	// The last layer disintegrates.
	env.clickMine(p, star)
	env.runTicks(700)
	if !star.gone {
		t.Error("star not gone after the last layer")
	}
	if !session.hasMessage("The star disintegrates into dust.") {
		t.Errorf("messages = %v", session.messages)
	}
	if !session.hasSound(4923) {
		t.Errorf("sounds = %v, want the despawn sound 4923", session.sounds)
	}
	env.runTicks(2)
	if env.s.star != nil {
		t.Error("star still in the world two ticks after disintegrating")
	}
	if len(env.removed) != 1 {
		t.Errorf("headbar removals = %d, want 1", len(env.removed))
	}
	if len(env.objects.ObjectsAt(game.Location{X: 3258, Y: 3408, Z: 0})) != 0 {
		t.Error("star object still registered")
	}
}

// TestProspectText: the Prospect readout (TS prospect
// test).
func TestProspectText(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, session := env.player("prospector2")
	env.clickMine(p, star)
	if !env.s.prospect(starEvent(p, star, "Prospect")) {
		t.Fatal("Prospect not claimed")
	}
	if !session.hasSound(2661) {
		t.Errorf("sounds = %v, want 2661", session.sounds)
	}
	box := session.boxText()
	want := "This is a size-9 star. A Mining level of at least 90 is required to mine this layer. It has been mined 0% of the way to the next layer."
	if len(box) == 0 || box[len(box)-1] != want {
		t.Errorf("prospect box = %v, want %q", box, want)
	}
	star.size = 1
	star.percent = 78
	env.s.prospect(starEvent(p, star, "Prospect"))
	box = session.boxText()
	want = "This is a size-1 star. A Mining level of at least 10 is required to mine this layer. It has been mined 78% of the way to the core."
	if box[len(box)-1] != want {
		t.Errorf("prospect box = %v, want %q", box, want)
	}
	// A Prospect elsewhere falls through.
	away := starEvent(p, star, "Prospect")
	away.Location = game.Location{X: 3200, Y: 3200, Z: 0}
	if env.s.prospect(away) {
		t.Error("Prospect claimed away from the star")
	}
}

// TestMiningStops: walking away or dying ends the session.
func TestMiningStops(t *testing.T) {
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, _ := env.player("walker")
	env.clickMine(p, star)
	env.clickMine(p, star)
	env.runTicks(1)
	if env.s.sessions[p] == nil {
		t.Fatal("not mining")
	}
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	env.runTicks(1)
	if env.s.sessions[p] != nil {
		t.Error("session survived walking away")
	}
	p.SetLocation(game.Location{X: 3257, Y: 3408, Z: 0})
	env.clickMine(p, star)
	if env.s.sessions[p] == nil {
		t.Fatal("not mining again")
	}
	setLevel(p, game.SkillHitpoints, 0)
	env.runTicks(1)
	if env.s.sessions[p] != nil {
		t.Error("session survived death")
	}
}

// ---- noticeboard (TS noticeboard test) ----

func TestNoticeboard(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("boardreader")
	base := int64(1_700_000_000_000)
	for i := range 6 {
		star := &starState{landedAt: base + int64(i)*3_600_000}
		env.s.boardLanded(&landedEvent{star: star})
	}
	latest := &starState{landedAt: base + 5*3_600_000}
	env.s.boardDiscovered(p, latest)
	env.now = base + 5*3_600_000 + 8*60_000
	times, finders, personal := env.s.boardLines(p, env.now)
	wantTimes := []string{"4 hour 8 minutes ago", "3 hour 8 minutes ago", "2 hour 8 minutes ago", "1 hour 8 minutes ago", "8 minutes ago"}
	for i, want := range wantTimes {
		if times[i] != want {
			t.Errorf("times[%d] = %q, want %q", i, times[i], want)
		}
	}
	if finders[4] != "boardreader" {
		t.Errorf("finders[4] = %q", finders[4])
	}
	if finders[0] != "" {
		t.Errorf("finders[0] = %q, want empty", finders[0])
	}
	if personal != "Stars Personally Found: 1" {
		t.Errorf("personal = %q", personal)
	}
	// Read opens interface 47 with the lines on their
	// components.
	event := &plugins.ObjectInteractionEvent{
		Player:     p,
		Definition: fakeObjectDef{name: "Shooting Star Noticeboard", interactions: []string{"Read"}},
		Option:     "Read",
		HasOption:  true,
		Location:   game.Location{X: 3219, Y: 3429, Z: 0},
	}
	if !env.s.readBoard(event) {
		t.Fatal("Read not claimed")
	}
	if len(session.ifaces) != 1 || session.ifaces[0] != 47 {
		t.Errorf("interfaces = %v, want [47]", session.ifaces)
	}
	if text, ok := session.stringAt((47 << 16) | 10); !ok || text != "8 minutes ago" {
		t.Errorf("component 10 = %q/%v", text, ok)
	}
	if text, ok := session.stringAt((47 << 16) | 15); !ok || text != "boardreader" {
		t.Errorf("component 15 = %q/%v", text, ok)
	}
	if text, ok := session.stringAt((47 << 16) | 16); !ok || text != "Stars Personally Found: 1" {
		t.Errorf("component 16 = %q/%v", text, ok)
	}
}

// TestNoticeboardPersistence: the board survives a reload
// from its save file.
func TestNoticeboardPersistence(t *testing.T) {
	env := newTestEnv(t)
	file := t.TempDir() + "/shooting-stars.json"
	env.s.board.file = file
	env.s.board.persist = true
	env.s.board.loaded = false
	env.s.board.records = nil
	p, _ := env.player("saver")
	star := &starState{landedAt: 12345}
	env.s.boardLanded(&landedEvent{star: star})
	env.s.boardDiscovered(p, star)
	// A fresh registration over the same file reads it back.
	other := newStars()
	other.tables = loadFixtureTables(t)
	other.board.file = file
	records := other.board.load()
	if len(records) != 1 || records[0].LandedAt != 12345 ||
		records[0].Finder == nil || *records[0].Finder != "saver" {
		t.Errorf("reloaded board = %+v", records)
	}
}

// ---- Dusuri (TS Dusuri test) ----

func TestDusuri(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("trader")
	trader := 6001 // star_trader fixture id
	if choice := env.s.dusuriVariant(&plugins.NpcDialogueContext{Player: p, NpcID: trader}); choice == nil || choice.Variant != "introduction-dialogue" {
		t.Errorf("variant before met = %+v, want introduction", choice)
	}
	if choice := env.s.dusuriVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 3094}); choice != nil {
		t.Errorf("variant for a stranger = %+v, want nil", choice)
	}
	condition := func(text string) *bool {
		return env.s.dusuriCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: trader},
			Text:               text,
		})
	}
	if got := condition("Player has not interacted with a shooting star"); got == nil || !*got {
		t.Errorf("not-interacted = %v, want true", got)
	}
	if got := condition("Player has stardust"); got == nil || *got {
		t.Errorf("has stardust = %v, want false", got)
	}
	if got := condition("The world is a members world"); got == nil || !*got {
		t.Errorf("members world = %v, want true", got)
	}
	env.s.membersWorld = false
	if got := condition("The world is a free-to-play world"); got == nil || !*got {
		t.Errorf("free-to-play world = %v, want true", got)
	}
	env.s.membersWorld = true
	// The gains-trade step marks her met.
	action := &game.NpcDialogueActionEvent{Player: p, NPCID: trader, StepID: "TUeyGg"}
	env.s.dusuriAction(action)
	if !action.Handled {
		t.Error("gains-trade action not handled")
	}
	if session.varbits[env.s.tables.TraderMetVarbit] != 1 {
		t.Errorf("trader-met varbit = %d, want 1", session.varbits[env.s.tables.TraderMetVarbit])
	}
	if choice := env.s.dusuriVariant(&plugins.NpcDialogueContext{Player: p, NpcID: 6003}); choice == nil || choice.Variant != "standard-dialogue" {
		t.Errorf("variant after met = %+v, want standard", choice)
	}
	env.s.markMined(p)
	if got := condition("Player has interacted with a shooting star"); got == nil || !*got {
		t.Errorf("interacted = %v, want true", got)
	}
	give(p, "star_dust", 5)
	if got := condition("Player has stardust"); got == nil || !*got {
		t.Errorf("has stardust after dust = %v, want true", got)
	}
	if got := condition("Player does not have stardust"); got == nil || *got {
		t.Errorf("does-not-have = %v, want false", got)
	}
	if got := condition("Something else entirely"); got != nil {
		t.Errorf("unknown condition = %v, want nil", *got)
	}
	// A stranger's action is ignored.
	other := &game.NpcDialogueActionEvent{Player: p, NPCID: 3094, StepID: "TUeyGg"}
	env.s.dusuriAction(other)
	if other.Handled {
		t.Error("stranger action handled")
	}
}

// ---- gem table (TS gem test) ----

func TestGemTable(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.player("gemmer")
	env.randQueue = []float64{0.5}
	if env.s.rollGemTable(p) {
		t.Error("0.5 hit the gem table")
	}
	env.randQueue = []float64{0.003, 0.999}
	if !env.s.rollGemTable(p) {
		t.Fatal("0.003 missed the gem table")
	}
	if got := amountOf(p, fixtureID("uncut_diamond")); got != 1 {
		t.Errorf("diamonds = %d, want 1", got)
	}
	if len(env.emitted("storage:gather")) != 1 {
		t.Error("storage:gather not emitted")
	}
	// A charged glory quadruples the chance.
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(fixtureID("amulet_of_glory_4"), 1))
	if !env.s.wearsChargedGlory(p) {
		t.Error("glory(4) not charged")
	}
	env.randQueue = []float64{0.01, 0.01}
	if !env.s.rollGemTable(p) {
		t.Error("0.01 with glory missed")
	}
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(fixtureID("amulet_of_glory"), 1))
	if env.s.wearsChargedGlory(p) {
		t.Error("plain glory counts as charged")
	}
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(fixtureID("amulet_of_eternal_glory"), 1))
	if !env.s.wearsChargedGlory(p) {
		t.Error("eternal glory not charged")
	}
}

// ---- login restore ----

func TestLoginRestore(t *testing.T) {
	env := newTestEnv(t)
	p, session := env.player("returning")
	p.SetAttribute(MinedAttribute, true)
	p.SetAttribute(TraderMetAttribute, true)
	p.SetAttribute(BonusDustAttribute, 120)
	env.s.restoreVarbits(&plugins.PlayerLoginEvent{Player: p, Username: "returning"})
	if session.varbits[env.s.tables.MinedVarbit] != 1 {
		t.Errorf("mined varbit = %d", session.varbits[env.s.tables.MinedVarbit])
	}
	if session.varbits[env.s.tables.TraderMetVarbit] != 1 {
		t.Errorf("trader varbit = %d", session.varbits[env.s.tables.TraderMetVarbit])
	}
	if session.varbits[env.s.tables.BonusDustVarbit] != 120 {
		t.Errorf("bonus varbit = %d", session.varbits[env.s.tables.BonusDustVarbit])
	}
}

// ---- hub hooks ----

func TestPluginAndHubHooks(t *testing.T) {
	if Plugin.Name != "ShootingStars" || Plugin.Members {
		t.Fatalf("Plugin = %q members %v, want ShootingStars/false", Plugin.Name, Plugin.Members)
	}
	env := newTestEnv(t)
	star := env.landedStar(9)
	p, _ := env.player("hubber")
	if !env.hub.EmitObjectInteraction(starEvent(p, star, "Mine")) {
		t.Error("Mine not claimed through the hub")
	}
	if star.discoveredBy != "hubber" {
		t.Error("hub Mine did not discover the star")
	}
	if !env.hub.EmitObjectInteraction(starEvent(p, star, "Prospect")) {
		t.Error("Prospect not claimed through the hub")
	}
	read := &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     game.NewGameObject(41230, game.Location{X: 3219, Y: 3429, Z: 0}, 10, 0, nil),
		ObjectID:   41230,
		Definition: fakeObjectDef{name: "Shooting Star Noticeboard", interactions: []string{"Read"}},
		ClickType:  1,
		Option:     "Read",
		HasOption:  true,
		Location:   game.Location{X: 3219, Y: 3429, Z: 0},
	}
	if !env.hub.EmitObjectInteraction(read) {
		t.Error("Read not claimed through the hub")
	}
	// A Mine click away from the star falls through.
	away := starEvent(p, star, "Mine")
	away.Location = game.Location{X: 3200, Y: 3200, Z: 0}
	if env.hub.EmitObjectInteraction(away) {
		t.Error("Mine claimed away from the star")
	}
	// Charge through the hub arms the amount prompt.
	ring := game.NewItem(fixtureID("celestial_ring"), 1)
	p.Inventory().SetItem(0, ring)
	give(p, "star_dust", 20)
	charge := &plugins.PluginItemActionEvent{Player: p, InterfaceID: game.InventoryInterfaceID, ItemID: fixtureID("celestial_ring"), Slot: 0, ClickType: 1}
	if !env.hub.EmitItemAction(charge) {
		t.Fatal("Charge not claimed through the hub")
	}
	if p.GetEnteredAmountAction() == nil {
		t.Fatal("amount prompt not armed")
	}
	p.GetEnteredAmountAction().Execute(15)
	if got := charges(p.Inventory().ItemAt(0)); got != 15 {
		t.Errorf("ring charges = %d, want 15", got)
	}
	// Stardust on the ring through the hub.
	use := &plugins.PluginItemOnItemEvent{
		Player:           p,
		UsedItemID:       fixtureID("star_dust"),
		UsedItemSlot:     1,
		UsedWithItemID:   fixtureID("celestial_ring_charged"),
		UsedWithItemSlot: 0,
	}
	if !env.hub.EmitItemOnItem(use) {
		t.Fatal("stardust-on-ring not claimed through the hub")
	}
	// The forecast answers through the hub's custom events.
	env.s.ticksToLanding = 250
	forecast := map[string]any{"region": nil, "minutes": 0}
	env.hub.EmitCustomEvent("shooting-stars:forecast", forecast)
	if forecast["region"] == nil || forecast["minutes"] != 2.5 {
		t.Errorf("hub forecast = %v", forecast)
	}
}
