package greegrees

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSender struct {
	game.SessionPort
	graphics []int
	sounds   []int
	varps    map[int]int
	closed   []int
	tabs     []int
	messages []string
}

func (s *fakeSender) SendGraphic(id, height, delay, x, y, level int) {
	s.graphics = append(s.graphics, id)
}
func (s *fakeSender) SendSoundEffect(id, loop, delay, volume int) {
	s.sounds = append(s.sounds, id)
}
func (s *fakeSender) SendVarp(id, value int) {
	if s.varps == nil {
		s.varps = map[int]int{}
	}
	s.varps[id] = value
}
func (s *fakeSender) SendSubInterface(int, int, int)                {}
func (s *fakeSender) CloseSubInterface(uid int)                     { s.closed = append(s.closed, uid) }
func (s *fakeSender) SendInterfaceFlagsRange(int, int, int, int)    {}
func (s *fakeSender) SendClientScript(int, ...game.ClientScriptArg) {}
func (s *fakeSender) SendTabInterface(tab, group int)               { s.tabs = append(s.tabs, group) }
func (s *fakeSender) SendGameMessage(message string)                { s.messages = append(s.messages, message) }
func (s *fakeSender) SendTypedGameMessage(int, string, string)      {}

func TestGreegreeFormAndWrench(t *testing.T) {
	g := &greegrees{bootstrapped: map[*game.Player]bool{}}
	p := game.NewPlayer("monkey", game.Location{X: 2800, Y: 2760, Z: 0})
	p.SetRegistered(true)
	sess := &fakeSender{}
	p.Session = sess
	g.bootstrapped[p] = true

	// Equip gate refuses off-island.
	offIsland := game.NewPlayer("off", game.Location{X: 3200, Y: 3200, Z: 0})
	offIsland.Session = &fakeSender{}
	event := &plugins.CanEquipEvent{Player: offIsland, Item: game.NewItem(4031, 1)}
	g.canEquip(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("off-island greegree equip allowed")
	}

	// Wield on Ape Atoll transforms.
	p.Equipment().Set(game.WeaponSlot, game.NewItem(4031, 1))
	g.sync(p)
	if p.NpcTransformationID() != 1469 {
		t.Fatalf("transformation = %d, want 1469", p.NpcTransformationID())
	}
	if f, ok := g.currentForm(p); !ok || f.key != "karamjan-monkey" {
		t.Fatalf("form = %+v", f)
	}
	if len(sess.graphics) == 0 || sess.graphics[0] != transformGraphic {
		t.Fatal("transform graphic missing")
	}
	// Area rules: cannot attack, not aggressed.
	area := g.areaHooks()
	if allow := area.CanAttackHook(p, p, nil); allow == nil || *allow {
		t.Fatal("monkey form can attack")
	}
	if allow := area.NpcAggressionHook(p, nil); allow == nil || *allow {
		t.Fatal("monkey form aggressed")
	}
	// Leaving the zone wrenches it off into the inventory.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	area.PostLeaveHook(p, false)
	if p.NpcTransformationID() != -1 {
		t.Fatalf("transformation after wrench = %d", p.NpcTransformationID())
	}
	if p.Inventory().GetAmount(4031) != 1 {
		t.Fatal("greegree not back in inventory")
	}
	// Zombie form is walk-only.
	zombie := game.NewPlayer("zombie", game.Location{X: 2800, Y: 2760, Z: 0})
	zombie.Session = &fakeSender{}
	zombie.SetRunning(true)
	g.transform(zombie, forms[4030], true)
	area.ProcessHook(zombie)
	if zombie.IsRunning() {
		t.Fatal("zombie form running")
	}
}

func (s *fakeSender) SendDestination(int, int) {}
func (s *fakeSender) SendPacket([]byte)        {}
