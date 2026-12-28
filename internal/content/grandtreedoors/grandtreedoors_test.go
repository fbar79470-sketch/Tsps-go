package grandtreedoors

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	game.SessionPort
	sounds []int
}

func (s *fakeSender) SendSoundEffect(id, loop, delay, volume int) {
	s.sounds = append(s.sounds, id)
}
func (s *fakeSender) SendGameMessage(string)                   {}
func (s *fakeSender) SendTypedGameMessage(int, string, string) {}

type fakeObjects struct {
	replaced [][2]int
}

func (f *fakeObjects) Register(plugins.GameObject, bool)   {}
func (f *fakeObjects) Deregister(plugins.GameObject, bool) {}
func (f *fakeObjects) ReplaceInPlace(outgoing, incoming plugins.GameObject) {
	f.replaced = append(f.replaced, [2]int{outgoing.ID(), incoming.ID()})
}
func (f *fakeObjects) ObjectsAt(game.Location) []plugins.GameObject { return nil }
func (f *fakeObjects) MapObjectsAt(game.Location) []plugins.GameObject {
	return nil
}
func (f *fakeObjects) ObjectsInRegion(int, int) []plugins.GameObject { return nil }
func (f *fakeObjects) Exists(int, game.Location) bool                { return false }
func (f *fakeObjects) Get(int, game.Location) plugins.GameObject     { return nil }
func (f *fakeObjects) Find(*game.Player, int, game.Location) plugins.GameObject {
	return nil
}
func (f *fakeObjects) StillStands(*game.Player, int, game.Location, plugins.GameObject) bool {
	return false
}
func (f *fakeObjects) ExistsObject(plugins.GameObject) bool { return false }
func (f *fakeObjects) Definition(int, *game.Player) plugins.ObjectDefinition {
	return nil
}
func (f *fakeObjects) RemovePluginObjects() int             { return 0 }
func (f *fakeObjects) RemovedObjects() []plugins.GameObject { return nil }

func TestGrandTreeDoors(t *testing.T) {
	d := &grandTreeDoors{open: map[game.Location]plugins.GameObject{}}
	tasks := game.NewTaskManager()
	var captured *plugins.Api
	capture := plugins.Plugin{
		Name:     "Capture",
		Register: func(api *plugins.Api) { captured = api },
	}
	hub := plugins.NewHub([]plugins.Plugin{capture},
		plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	hub.SetTaskManager(tasks)
	objects := &fakeObjects{}
	hub.SetObjectManager(objects)
	hub.Load()
	d.api = captured

	p := game.NewPlayer("door", game.Location{X: 2465, Y: 3494, Z: 0})
	p.SetRegistered(true)
	sess := &fakeSender{}
	p.Session = sess
	door := game.NewGameObject(westLeaf, game.Location{X: 2465, Y: 3495, Z: 0}, doorShape, 0, nil)
	event := &doors.DoorToggleEvent{
		Player: p, Object: door, ObjectID: westLeaf,
		Location: door.Location(),
	}
	d.toggle(event)
	if !event.Handled {
		t.Fatal("door toggle not claimed")
	}
	if len(objects.replaced) != 1 || objects.replaced[0] != [2]int{westLeaf, westLeafOpen} {
		t.Fatalf("replaced = %v", objects.replaced)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != doorSound {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	// Duplicate toggle while open is a no-op.
	d.toggle(&doors.DoorToggleEvent{
		Player: p, Object: door, ObjectID: westLeaf, Location: door.Location(),
	})
	if len(objects.replaced) != 1 {
		t.Fatal("duplicate door open")
	}
	for cycle := int64(1); cycle <= 6; cycle++ {
		tasks.Process(cycle)
	}
	if len(objects.replaced) != 2 || objects.replaced[1] != [2]int{westLeafOpen, westLeaf} {
		t.Fatalf("shut replaced = %v", objects.replaced)
	}
}

func (s *fakeSender) SendDestination(int, int) {}
func (s *fakeSender) SendPacket([]byte)        {}
