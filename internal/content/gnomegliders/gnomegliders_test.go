package gnomegliders

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	game.SessionPort
	varbits    map[int]int
	varps      map[int]int
	interfaces []int
	removals   int
	messages   []string
}

func newFakeSender() *fakeSender {
	return &fakeSender{varbits: map[int]int{}, varps: map[int]int{}}
}
func (s *fakeSender) SendVarbit(id, value int)                      { s.varbits[id] = value }
func (s *fakeSender) SendVarp(id, value int)                        { s.varps[id] = value }
func (s *fakeSender) SendInterface(id int)                          { s.interfaces = append(s.interfaces, id) }
func (s *fakeSender) SendInterfaceRemoval()                         { s.removals++ }
func (s *fakeSender) SendSubInterface(int, int, int)                {}
func (s *fakeSender) CloseSubInterface(int)                         {}
func (s *fakeSender) SendClientScript(int, ...game.ClientScriptArg) {}
func (s *fakeSender) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSender) SendTypedGameMessage(int, string, string) {}

func TestGliderFlightAndLocks(t *testing.T) {
	g := &gliders{states: map[*game.Player]*state{}}
	tasks := game.NewTaskManager()
	questDone := false
	var captured *plugins.Api
	answerer := plugins.Plugin{
		Name: "QuestAnswerer",
		Register: func(api *plugins.Api) {
			captured = api
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if req, ok := payload.(*game.QuestStateRequest); ok {
					req.Answered = true
					req.Complete = questDone && req.Key == grandTreeQuest
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{answerer},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(tasks)
	hub.Load()
	g.api = captured

	p := game.NewPlayer("glider", destinations[0].landing)
	p.SetRegistered(true)
	sess := newFakeSender()
	p.Session = sess

	// Locked before The Grand Tree.
	event := &plugins.NpcInteractionEvent{
		Player: p, NpcID: 6091, DefinitionName: "Captain Errdo", Action: "Glider",
	}
	if !g.gliderOption(event) {
		t.Fatal("glider option not claimed")
	}
	found := false
	for _, message := range sess.messages {
		if message == "You need to have completed The Grand Tree to use the gnome gliders." {
			found = true
		}
	}
	if !found {
		t.Fatal("grand tree refusal missing")
	}

	questDone = true
	if !g.gliderOption(event) || len(sess.interfaces) == 0 ||
		sess.interfaces[len(sess.interfaces)-1] != mapInterface {
		t.Fatal("glider map not opened")
	}
	// Fly to Gandius (button 16) through the map click.
	g.mapClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (mapInterface << 16) | 16,
	})
	if sess.varps[journeyVarp] != (0<<14)|1 {
		t.Fatalf("journey varp = %d", sess.varps[journeyVarp])
	}
	for cycle := int64(1); cycle <= 5; cycle++ {
		tasks.Process(cycle)
	}
	if p.Location() != destinations[1].landing {
		t.Fatalf("landing = %v, want %v", p.Location(), destinations[1].landing)
	}
	if sess.varps[journeyVarp] != -1 || sess.varbits[previousVarbit] != 1 {
		t.Fatalf("flight cleanup varp %d previous %d",
			sess.varps[journeyVarp], sess.varbits[previousVarbit])
	}
	// Ape Atoll destination stays locked (MM2 unported).
	if g.unlocked(p, destinations[6]) {
		t.Fatal("Ape Atoll glider unlocked without MM2")
	}
	if g.unlocked(p, destinations[5]) {
		t.Fatal("Feldip glider unlocked without One Small Favour")
	}
}

func (s *fakeSender) SendDestination(int, int) {}
func (s *fakeSender) SendPacket([]byte)        {}
