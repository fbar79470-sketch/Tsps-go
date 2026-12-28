package spirittrees

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	game.SessionPort
	varbits  map[int]int
	subs     [][3]int
	messages []string
}

func (s *fakeSender) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = map[int]int{}
	}
	s.varbits[id] = value
}
func (s *fakeSender) SendInterface(int)     {}
func (s *fakeSender) SendInterfaceRemoval() {}
func (s *fakeSender) SendSubInterface(t, g, ty int) {
	s.subs = append(s.subs, [3]int{t, g, ty})
}
func (s *fakeSender) CloseSubInterface(int)                                    {}
func (s *fakeSender) SendInterfaceFlagsRange(int, int, int, int)               {}
func (s *fakeSender) SendClientScript(int, ...game.ClientScriptArg)            {}
func (s *fakeSender) SendInterfaceScriptWithArgs(int, ...game.ClientScriptArg) {}
func (s *fakeSender) SendString(string, int)                                   {}
func (s *fakeSender) SendItemOnInterfaces(int, int, int)                       {}
func (s *fakeSender) SendChatboxInterface(int, bool)                           {}
func (s *fakeSender) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSender) SendTypedGameMessage(int, string, string) {}

func TestSpiritTreeTravelAndGates(t *testing.T) {
	s := &spiritTrees{
		menus: map[*game.Player]*menuState{},
		trips: map[*game.Player]int{},
	}
	tasks := game.NewTaskManager()
	complete := map[string]bool{}
	var captured *plugins.Api
	answerer := plugins.Plugin{
		Name: "QuestAnswerer",
		Register: func(api *plugins.Api) {
			captured = api
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if req, ok := payload.(*game.QuestStateRequest); ok {
					// Destination quests unregistered:
					// only the two gate quests answer.
					if req.Key == tgvQuest || req.Key == grandTreeQuest {
						req.Answered = true
						req.Complete = complete[req.Key]
					}
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{answerer},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(tasks)
	hub.Load()
	s.api = captured

	p := game.NewPlayer("spirit", trees[0].at)
	p.SetRegistered(true)
	sess := &fakeSender{}
	p.Session = sess

	// Network locked before Tree Gnome Village.
	s.openMenu(p, 0, trees[0].at, false)
	if s.menus[p] != nil {
		t.Fatal("menu opened without TGV")
	}
	complete[tgvQuest] = true
	// Stronghold tree leave needs The Grand Tree.
	s.openMenu(p, 1, trees[1].at, false)
	if s.menus[p] != nil {
		t.Fatal("stronghold menu opened without Grand Tree")
	}
	complete[grandTreeQuest] = true
	s.openMenu(p, 0, trees[0].at, false)
	if s.menus[p] == nil {
		t.Fatal("menu not opened")
	}
	// Travel to Grand Exchange (index 3).
	s.travel(p, 3)
	for cycle := int64(1); cycle <= 4; cycle++ {
		tasks.Process(cycle)
	}
	if p.Location() != trees[3].landing {
		t.Fatalf("landing = %v, want %v", p.Location(), trees[3].landing)
	}
	if sess.varbits[previousVarbit] != 4 {
		t.Fatalf("previous varbit = %d, want 4", sess.varbits[previousVarbit])
	}
	// Prifddinas fails open (Song of the Elves unregistered).
	if !s.destinationOpen(p, trees[5]) {
		t.Fatal("prifddinas should fail open unregistered")
	}
	// Grown patch unavailable until grown.
	if s.treeAvailable(p, trees[6]) {
		t.Fatal("port sarim patch available ungrown")
	}
}

func (s *fakeSender) SendDestination(int, int) {}
func (s *fakeSender) SendPacket([]byte)        {}
