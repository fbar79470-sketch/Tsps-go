package sailing

import (
	"testing"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// Gangplank sub-unit tests: hand-built fixtures (no cache),
// with the real imported data installed onto a fresh Sailing.

// capturingSession records game messages and sounds.
type sailingSession struct {
	gameMessages []string
	sounds       []int
}

func (s *sailingSession) SendPacket(packet []byte) {}
func (s *sailingSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *sailingSession) SendDestination(x, y int)      {}
func (s *sailingSession) SendVarp(id, value int)        {}
func (s *sailingSession) FlushTick(cycle int64) error   { return nil }
func (s *sailingSession) Close(code int, reason string) {}
func (s *sailingSession) IsOpen() bool                  { return true }
func (s *sailingSession) SendGameMessage(message string) {
	s.gameMessages = append(s.gameMessages, message)
}
func (s *sailingSession) SendTypedGameMessage(chatType int, message, from string) {}
func (s *sailingSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *sailingSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}

var (
	_ game.SessionPort       = (*sailingSession)(nil)
	_ game.ChatMessageSender = (*sailingSession)(nil)
	_ game.SoundSender       = (*sailingSession)(nil)
)

// fakeObject is the clicked loc.
type fakeObject struct {
	id  int
	loc game.Location
}

func (o fakeObject) ID() int                 { return o.id }
func (o fakeObject) Location() game.Location { return o.loc }
func (o fakeObject) Type() int               { return 10 }
func (o fakeObject) Face() int               { return 0 }

// fakeDef is the clicked loc's definition: name + menu.
type fakeDef struct {
	id    int
	name  string
	menus []string
}

func (d fakeDef) ID() int                   { return d.id }
func (d fakeDef) Name() string              { return d.name }
func (d fakeDef) SizeX() int                { return 1 }
func (d fakeDef) SizeY() int                { return 1 }
func (d fakeDef) BlockingMask() int         { return 0 }
func (d fakeDef) Interactions() []string    { return d.menus }
func (d fakeDef) IsClippedDecoration() bool { return false }

var _ plugins.ObjectDefinition = fakeDef{}
var _ plugins.GameObject = fakeObject{}

// gangplankFixture is a loaded hub with only the Sailing
// plugin, the content installed on a fresh Sailing runtime,
// and a TaskManager the delayed commits run on.
type gangplankFixture struct {
	hub     *plugins.Hub
	sailing *game.Sailing
	tasks   *game.TaskManager
	content *Content
}

func newGangplankFixture(t *testing.T) *gangplankFixture {
	t.Helper()
	content := loadReal(t)
	sailing := game.NewSailing(game.NewBoatManager(nil), game.Location{X: 3210, Y: 3219, Z: 0})
	content.Install(sailing)
	prevContent := current
	t.Cleanup(func() { current = prevContent })
	SetContent(content)
	fixture := &gangplankFixture{
		sailing: sailing,
		tasks:   game.NewTaskManager(),
		content: content,
	}
	fixture.hub = plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{})
	fixture.hub.SetSailing(sailing)
	fixture.hub.SetTaskManager(fixture.tasks)
	fixture.hub.Load()
	return fixture
}

func newSailingPlayer(t *testing.T, name string, loc game.Location) (*game.Player, *sailingSession) {
	t.Helper()
	p := game.NewPlayer(name, loc)
	p.SetRegistered(true)
	session := &sailingSession{}
	p.Session = session
	return p, session
}

// click runs one object interaction through the hub.
func click(hub *plugins.Hub, player *game.Player, def fakeDef, object fakeObject, clickType int) bool {
	return hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player:     player,
		Object:     object,
		Definition: def,
		ObjectID:   def.id,
		ClickType:  clickType,
		Location:   object.loc,
	})
}

// runTasks advances the TaskManager a few cycles, so the
// delayed commits fire (upstream: fade, a tick, commit, a
// tick, fade back).
func runTasks(tm *game.TaskManager) {
	for cycle := int64(1); cycle <= 6; cycle++ {
		tm.Process(cycle)
	}
}

func TestBoardBoat(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, session := newSailingPlayer(t, "alice", game.Location{X: 3050, Y: 3193, Z: 0})
	if _, ok := fixture.sailing.GiveBoat(player, "raft", "port_sarim", game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	sarim := fixture.content.Dock("port_sarim")
	gp := sarim.Gangplank
	def := fakeDef{id: 1, name: "Gangplank", menus: []string{"Board", "", "Disembark"}}
	object := fakeObject{id: 1, loc: game.Location{X: gp.X, Y: gp.Y, Z: gp.Z}}
	if !click(fixture.hub, player, def, object, 1) {
		t.Fatal("Board click not claimed")
	}
	runTasks(fixture.tasks)
	if fixture.sailing.InstanceAboard(player) == nil {
		t.Fatal("player is not aboard after the commit")
	}
	if !contains(session.gameMessages, "You board your boat.") {
		t.Errorf("messages = %v, want the boarding line", session.gameMessages)
	}
	if !containsInt(session.sounds, soundBoardBoat) {
		t.Errorf("sounds = %v, want %d", session.sounds, soundBoardBoat)
	}
}

func TestBoardWithoutABoatRefuses(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, _ := newSailingPlayer(t, "bob", game.Location{X: 3050, Y: 3193, Z: 0})
	sarim := fixture.content.Dock("port_sarim")
	gp := sarim.Gangplank
	def := fakeDef{id: 1, name: "Gangplank", menus: []string{"Board"}}
	object := fakeObject{id: 1, loc: game.Location{X: gp.X, Y: gp.Y, Z: gp.Z}}
	if !click(fixture.hub, player, def, object, 1) {
		t.Fatal("Board click not claimed despite a refusal")
	}
	if fixture.sailing.InstanceAboard(player) != nil {
		t.Error("player boarded without a boat")
	}
}

func TestBoardUnknownLocationFallsThrough(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, _ := newSailingPlayer(t, "carol", game.Location{X: 2600, Y: 3400, Z: 0})
	def := fakeDef{id: 9, name: "Gangplank", menus: []string{"Board"}}
	object := fakeObject{id: 9, loc: game.Location{X: 2600, Y: 3400, Z: 0}}
	if click(fixture.hub, player, def, object, 1) {
		t.Error("a gangplank at no dock claimed the click")
	}
}

func TestDisembarkAtMooredPort(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, session := newSailingPlayer(t, "dave", game.Location{X: 3050, Y: 3193, Z: 0})
	if _, ok := fixture.sailing.GiveBoat(player, "raft", "port_sarim", game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	if refused := fixture.sailing.Board(player, "port_sarim", nil); refused != "" {
		t.Fatalf("Board refused: %s", refused)
	}
	sarim := fixture.content.Dock("port_sarim")
	gp := sarim.Gangplank
	def := fakeDef{id: 1, name: "Gangplank", menus: []string{"Board", "", "Disembark"}}
	object := fakeObject{id: 1, loc: game.Location{X: gp.X, Y: gp.Y, Z: gp.Z}}
	if !click(fixture.hub, player, def, object, 3) {
		t.Fatal("Disembark click not claimed")
	}
	runTasks(fixture.tasks)
	if fixture.sailing.InstanceAboard(player) != nil {
		t.Error("player still aboard after disembarking")
	}
	boat := fixture.sailing.ActiveBoat(player)
	if boat == nil || boat.Location.Dock != "port_sarim" {
		t.Fatalf("boat location = %+v, want docked at port_sarim", boat)
	}
	if !contains(session.gameMessages, "You disembark at Port Sarim.") {
		t.Errorf("messages = %v, want the disembark line", session.gameMessages)
	}
}

func TestDockAtBuoy(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, session := newSailingPlayer(t, "eve", game.Location{X: 3050, Y: 3193, Z: 0})
	if _, ok := fixture.sailing.GiveBoat(player, "raft", "the_pandemonium", game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	if refused := fixture.sailing.Board(player, "the_pandemonium", nil); refused != "" {
		t.Fatalf("Board refused: %s", refused)
	}
	sarim := fixture.content.Dock("port_sarim")
	buoy := sarim.Buoy
	def := fakeDef{id: 2, name: "Buoy", menus: []string{"Dock"}}
	object := fakeObject{id: 2, loc: game.Location{X: buoy.X, Y: buoy.Y, Z: buoy.Z}}
	if !click(fixture.hub, player, def, object, 1) {
		t.Fatal("Dock click not claimed")
	}
	runTasks(fixture.tasks)
	boat := fixture.sailing.ActiveBoat(player)
	if boat == nil || boat.Location.Dock != "port_sarim" {
		t.Fatalf("boat location = %+v, want docked at port_sarim", boat)
	}
	if fixture.sailing.LastPortOf(*boat) != "port_sarim" {
		t.Errorf("last port = %q, want port_sarim", fixture.sailing.LastPortOf(*boat))
	}
	if !containsInt(session.sounds, soundDock) {
		t.Errorf("sounds = %v, want %d", session.sounds, soundDock)
	}
}

func TestLevelRefusal(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, _ := newSailingPlayer(t, "fred", game.Location{X: 3050, Y: 3193, Z: 0})
	player.Skills().SetCurrentLevel(game.SkillSailing, 1, true)
	player.Skills().SetMaxLevel(game.SkillSailing, 1)
	// The Pandemonium's level (the intro port) gates docking.
	port := fixture.content.Dock("the_pandemonium")
	if port.Level < 1 {
		t.Fatalf("pandemonium level = %d, want >= 1", port.Level)
	}
	high := *port
	high.Level = 10
	if got := levelRefusal(player, &high, "dock"); got == "" {
		t.Error("level refusal empty below the port's level")
	}
	high.MooringPoint = true
	player.Skills().SetMaxLevel(game.SkillSailing, 10)
	if got := levelRefusal(player, &high, "dock"); got != "" {
		t.Errorf("mooring point refused at max level 10: %s", got)
	}
	player.Skills().SetMaxLevel(game.SkillSailing, 1)
	if got := levelRefusal(player, &high, "dock"); got == "" {
		t.Error("mooring point allowed at max level 1")
	}
	if got := levelRefusal(player, port, "dock"); got != "" {
		t.Errorf("the port's own level refused a level-%d player: %s", port.Level, got)
	}
}

func TestDisembarkTooFarRefuses(t *testing.T) {
	fixture := newGangplankFixture(t)
	player, _ := newSailingPlayer(t, "gail", game.Location{X: 3050, Y: 3193, Z: 0})
	if _, ok := fixture.sailing.GiveBoat(player, "raft", "the_pandemonium", game.BoatName{}); !ok {
		t.Fatal("GiveBoat failed")
	}
	if refused := fixture.sailing.Board(player, "the_pandemonium", nil); refused != "" {
		t.Fatalf("Board refused: %s", refused)
	}
	// The boat is at the Pandemonium, far from Port Sarim's
	// gangplank: the click still claims (a deck hears why),
	// but the answer is the too-far message box.
	sarim := fixture.content.Dock("port_sarim")
	gp := sarim.Gangplank
	def := fakeDef{id: 1, name: "Gangplank", menus: []string{"Board", "", "Disembark"}}
	object := fakeObject{id: 1, loc: game.Location{X: gp.X, Y: gp.Y, Z: gp.Z}}
	if !click(fixture.hub, player, def, object, 3) {
		t.Fatal("Disembark click not claimed")
	}
	runTasks(fixture.tasks)
	if fixture.sailing.InstanceAboard(player) == nil {
		t.Error("player disembarked from a boat far from the dock")
	}
}

func contains(list []string, want string) bool {
	for _, got := range list {
		if got == want {
			return true
		}
	}
	return false
}

func containsInt(list []int, want int) bool {
	for _, got := range list {
		if got == want {
			return true
		}
	}
	return false
}
