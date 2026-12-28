package shortcuts

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages   []string
	varbits    [][2]int
	interfaces []int
	scripts    []int
	removals   int
}

func (f *fakeSession) SendPacket([]byte)                        {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int)        {}
func (f *fakeSession) SendDestination(int, int)                 {}
func (f *fakeSession) SendVarp(int, int)                        {}
func (f *fakeSession) FlushTick(int64) error                    { return nil }
func (f *fakeSession) Close(int, string)                        {}
func (f *fakeSession) IsOpen() bool                             { return true }
func (f *fakeSession) SendGameMessage(m string)                 { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(int, string, string) {}
func (f *fakeSession) SendVarbit(id, v int)                     { f.varbits = append(f.varbits, [2]int{id, v}) }
func (f *fakeSession) SendInterface(id int)                     { f.interfaces = append(f.interfaces, id) }
func (f *fakeSession) CloseInterface(int)                       {}
func (f *fakeSession) SendInterfaceRemoval()                    { f.removals++ }
func (f *fakeSession) SendSoundEffect(int, int, int, int)       {}
func (f *fakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {
}
func (f *fakeSession) SendInterfaceScriptWithArgs(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}

type fakeDef struct {
	id   int
	name string
	acts []string
}

func (d fakeDef) ID() int                   { return d.id }
func (d fakeDef) Name() string              { return d.name }
func (d fakeDef) SizeX() int                { return 1 }
func (d fakeDef) SizeY() int                { return 1 }
func (d fakeDef) BlockingMask() int         { return 0 }
func (d fakeDef) Interactions() []string    { return d.acts }
func (d fakeDef) IsClippedDecoration() bool { return false }

func setup(t *testing.T) (*plugins.Hub, *game.TaskManager) {
	t.Helper()
	tm := game.NewTaskManager()
	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(tm)
	hub.Load()
	if len(hub.Loaded()) != 1 {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	return hub, tm
}

func playerAt(x, y, z int) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", loc(x, y, z))
	s := &fakeSession{}
	p.Session = s
	return p, s
}

func click(hub *plugins.Hub, p *game.Player, id int, name, option string, at game.Location) bool {
	return hub.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: p, Object: game.NewGameObject(id, at, 10, 0, nil),
		Definition: fakeDef{id, name, []string{option, "", "", "", ""}},
		ObjectID:   id, ClickType: 1, Option: option, HasOption: true, Location: at,
	})
}

func tick(tm *game.TaskManager, n int) {
	for i := int64(1); i <= int64(n); i++ {
		tm.Process(i)
	}
}

func TestMotherlodeCrawlAndGuildGate(t *testing.T) {
	hub, tm := setup(t)
	p, _ := playerAt(3060, 9765, 0)
	if !click(hub, p, 26654, "Cave", "Enter", loc(3060, 9766, 0)) {
		t.Fatal("crawl not claimed")
	}
	tick(tm, 3)
	if p.Location() != loc(3728, 5692, 0) {
		t.Fatalf("crawl dest = %v", p.Location())
	}
	// Guild exit refuses below Mining 60, claims the click.
	p2, s2 := playerAt(3718, 5678, 0)
	if !click(hub, p2, 30375, "Tunnel", "Exit", loc(3718, 5678, 0)) {
		t.Fatal("guild exit not claimed")
	}
	tick(tm, 3)
	if p2.Location() != loc(3718, 5678, 0) || len(s2.messages) != 1 {
		t.Fatalf("guild gate: loc=%v msgs=%v", p2.Location(), s2.messages)
	}
	p2.Skills().SetLevel(game.SkillMining, 60)
	click(hub, p2, 30375, "Tunnel", "Exit", loc(3718, 5678, 0))
	tick(tm, 3)
	if p2.Location() != loc(3054, 9744, 0) {
		t.Fatalf("guild exit dest = %v", p2.Location())
	}
}

func TestWesternDarkTunnelOnly(t *testing.T) {
	hub, tm := setup(t)
	p, s := playerAt(3744, 5641, 0)
	if !click(hub, p, 10047, "Dark tunnel", "Enter", loc(3744, 5642, 0)) {
		t.Fatal("western tunnel not claimed")
	}
	if len(s.messages) != 1 { // Agility 54 refusal
		t.Fatalf("msgs = %v", s.messages)
	}
	p.Skills().SetLevel(game.SkillAgility, 54)
	click(hub, p, 10047, "Dark tunnel", "Enter", loc(3744, 5642, 0))
	tick(tm, 4)
	if p.Location() != loc(3745, 5646, 0) {
		t.Fatalf("western dest = %v", p.Location())
	}
	// Eastern pair falls through to Agility (unclaimed here).
	p2, _ := playerAt(3759, 5670, 0)
	if click(hub, p2, 10047, "Dark tunnel", "Enter", loc(3760, 5670, 0)) {
		t.Fatal("eastern tunnel claimed by shortcuts, want Agility")
	}
}

func TestKrakenCrevice(t *testing.T) {
	hub, _ := setup(t)
	p, _ := playerAt(2280, 10016, 0)
	if !click(hub, p, 537, "Crevice", "Enter", loc(2280, 10017, 0)) || p.Location() != loc(2280, 10022, 0) {
		t.Fatalf("enter: loc=%v", p.Location())
	}
	if !click(hub, p, 538, "Crevice", "Use", loc(2280, 10021, 0)) || p.Location() != loc(2280, 10016, 0) {
		t.Fatalf("use: loc=%v", p.Location())
	}
	// Wrong tile falls through.
	if click(hub, p, 537, "Crevice", "Enter", loc(2281, 10017, 0)) {
		t.Fatal("wrong-tile crevice claimed")
	}
}

func TestStrongholdTravel(t *testing.T) {
	hub, tm := setup(t)
	p, s := playerAt(3081, 3421, 0)
	if !click(hub, p, 20790, "Entrance", "Climb-down", loc(3081, 3421, 0)) || p.Location() != loc(1859, 5243, 0) {
		t.Fatalf("entrance: loc=%v", p.Location())
	}
	// Portal refuses at low combat, opens at 26.
	if !click(hub, p, 20786, "Portal", "Use", loc(1860, 5243, 0)) || p.Location() != loc(1859, 5243, 0) {
		t.Fatalf("portal gate: loc=%v msgs=%v", p.Location(), s.messages)
	}
	for _, sk := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillHitpoints} {
		p.Skills().SetLevel(sk, 99)
	}
	click(hub, p, 20786, "Portal", "Use", loc(1860, 5243, 0))
	if p.Location() != loc(1914, 5222, 0) {
		t.Fatalf("portal dest = %v", p.Location())
	}
	// Down-ladder shows warning 579; Yes descends to floor 2.
	p.SetLocation(loc(1914, 5222, 0))
	if !click(hub, p, 20785, "Ladder", "Climb-down", loc(1914, 5223, 0)) {
		t.Fatal("down ladder not claimed")
	}
	if len(s.interfaces) == 0 || s.interfaces[len(s.interfaces)-1] != 579 || len(s.varbits) == 0 || s.varbits[0] != [2]int{3854, 1} {
		t.Fatalf("warning: ifaces=%v varbits=%v", s.interfaces, s.varbits)
	}
	hub.EmitInterfaceActionClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: 579<<16 | 17, GroupID: 579, HasGroupID: true, ChildID: 17, HasChildID: true,
	})
	tick(tm, 3)
	if p.Location() != loc(2042, 5245, 0) {
		t.Fatalf("descend dest = %v", p.Location())
	}
	// Bone chain to surface; unrelated ladder falls through.
	if !click(hub, p, 23732, "Bone Chain", "Climb-up", loc(2358, 5215, 0)) || p.Location() != sosSurface {
		t.Fatalf("bone chain: loc=%v", p.Location())
	}
	if click(hub, p, 12345, "Ladder", "Climb-down", loc(3081, 3421, 0)) {
		t.Fatal("unrelated ladder claimed")
	}
}

func TestTearsChasm(t *testing.T) {
	hub, _ := setup(t)
	p, s := playerAt(3241, 9498, 2)
	npc := game.NewNPC(lightCreatureID, loc(3225, 9517, 2))
	ev := &plugins.NpcRouteEvent{Player: p, NPC: npc, NpcID: lightCreatureID, Range: 1}
	hub.EmitNpcRoute(ev)
	if ev.Range != 10 || !ev.IgnoreProjectileClip {
		t.Fatalf("route = %+v", ev)
	}
	// No lantern: refusal, claimed.
	if !hub.EmitNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NPC: npc, NpcID: lightCreatureID, ClickType: 1,
		DefinitionName: "Light creature", Action: "Attract",
	}) || len(s.messages) != 1 {
		t.Fatalf("attract refusal: msgs=%v", s.messages)
	}
	p.Inventory().Adds(sapphireLantern, 1)
	hub.EmitNpcInteraction(&plugins.NpcInteractionEvent{
		Player: p, NPC: npc, NpcID: lightCreatureID, ClickType: 1,
		DefinitionName: "Light creature", Action: "Attract",
	})
	if len(s.messages) != 2 {
		t.Fatalf("attract msgs = %v", s.messages)
	}
	if !click(hub, p, tearsRocksID, "Rocks", "Climb", loc(3229, 9505, 2)) {
		t.Fatal("rocks not claimed")
	}
	if click(hub, p, 9999, "Rocks", "Climb", loc(3229, 9505, 2)) {
		t.Fatal("other rocks claimed")
	}
}
