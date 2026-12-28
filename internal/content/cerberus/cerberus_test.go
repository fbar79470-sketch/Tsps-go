package cerberus

// Cerberus tests, mirroring upstream tests/cerberus.test.cjs
// (the attack table, souls, lava, the task-gated winch and
// the kill) plus the arena wake/reset, can-attack gate and
// combat-method plan the Go seams add.

import (
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// testTables carries the rev-242 ids the upstream test
// resolves (attacking/sitting/souls/winch/lava pool) and
// distinct stand-ins for the rest.
func testTables() *Tables {
	return &Tables{
		Attacking: 5862, Sitting: 5863, Resetting: 5866,
		SoulRanged: 5867, SoulMagic: 5868, SoulMelee: 5869,
		Winch: 23104, Portcullis: 23105, Flames: 23109, Caves: []int{23106, 23107, 23108},
		SeqStand: 1, SeqSit: 2, SeqMagic: 3, SeqRanged: 4, SeqMelee: 5,
		SeqHowl: 6, SeqLava: 7, SeqSoulRanged: 8, SeqSoulMagic: 9, SeqSoulMelee: 10,
		SpotMagic: 11, SpotRanged: 12, SpotLavaFlight: 13, SpotLavaPool: 1246,
		SpotSoulMelee: 14,
	}
}

type fakeSession struct {
	messages []string
	varps    map[int]int
	graphics []int
}

func (f *fakeSession) SendPacket([]byte)                       {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int)       {}
func (f *fakeSession) SendDestination(int, int)                {}
func (f *fakeSession) FlushTick(int64) error                   { return nil }
func (f *fakeSession) Close(int, string)                       {}
func (f *fakeSession) IsOpen() bool                            { return true }
func (f *fakeSession) SendGameMessage(m string)                { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) { f.messages = append(f.messages, m) }
func (f *fakeSession) SendVarp(id, value int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = value
}
func (f *fakeSession) SendGraphic(id, _, _, _, _, _ int) {
	f.graphics = append(f.graphics, id)
}

type stubItemDefs struct {
	game.ItemDefinitionSource
	names map[int]string
}

func (d stubItemDefs) ItemName(id int) string { return d.names[id] }
func (d stubItemDefs) IsNoted(int) bool       { return false }

// stubNPCDef is Cerberus' definition shape: 5x5, 600 hp.
type stubNPCDef struct{ size, hitpoints int }

func (d stubNPCDef) Size() int                         { return d.size }
func (d stubNPCDef) IsAggressive() bool                { return false }
func (d stubNPCDef) BuildsAggressionTolerance() bool   { return true }
func (d stubNPCDef) CombatFollowDistance() int         { return 7 }
func (d stubNPCDef) AggressionRange(float64) int       { return 8 }
func (d stubNPCDef) HuntRange() int                    { return 3 }
func (d stubNPCDef) CombatLevel() int                  { return 318 }
func (d stubNPCDef) Respawn() int                      { return 25 }
func (d stubNPCDef) Hitpoints() int                    { return d.hitpoints }
func (d stubNPCDef) AttackType() definition.CombatType { return definition.CombatTypeMagic }

// harness is a state with recording seams.
type harness struct {
	state   *state
	onTask  func(*slayer.SlayerTaskEvent) bool
	events  []string
	spawned []*game.NPC
	removed []*game.NPC
	laters  []laterCall
	// caTotal, when set, answers combat-achievements:kill
	// like the real plugin (announce + total).
	caTotal *int
}

type laterCall struct {
	ticks  int
	action func()
}

func newHarness() *harness {
	h := &harness{}
	s := newState()
	s.tables = testTables()
	s.rand = func() float64 { return 0.5 }
	s.emit = func(name string, payload any) {
		h.events = append(h.events, name)
		switch name {
		case "slayer:on-task":
			if req, ok := payload.(*slayer.SlayerTaskEvent); ok && h.onTask != nil {
				req.OnTask = h.onTask(req)
			}
		case "combat-achievements:kill":
			if h.caTotal != nil {
				if m, ok := payload.(map[string]any); ok {
					if announce, ok := m["announce"].(func(int)); ok {
						announce(*h.caTotal)
					}
					m["total"] = *h.caTotal
				}
			}
		}
	}
	s.spawnFn = func(id int, at game.Location) *game.NPC {
		npc := game.NewNPC(id, at)
		npc.Visible = true
		npc.SetRegistered(true)
		npc.SetDefinition(stubNPCDef{size: 1, hitpoints: 10})
		npc.GetCombat()
		h.spawned = append(h.spawned, npc)
		return npc
	}
	s.removeFn = func(npc *game.NPC) {
		npc.SetRegistered(false)
		h.removed = append(h.removed, npc)
	}
	s.laterFn = func(ticks int, action func()) {
		h.laters = append(h.laters, laterCall{ticks, action})
	}
	h.state = s
	return h
}

func (h *harness) west() *arena { return h.state.arenas[0] }

// placeCerberus puts a sitting Cerberus in the west arena
// through its area, as the world spawn + AreaManager do.
func (h *harness) placeCerberus(hitpoints int) *game.NPC {
	npc := game.NewNPC(h.state.tables.Sitting, loc(1238, 1250))
	npc.Visible = true
	npc.SetRegistered(true)
	npc.SetDefinition(stubNPCDef{size: 5, hitpoints: 600})
	npc.SetHitpoints(hitpoints)
	npc.GetCombat()
	h.west().area.Enter(npc)
	return npc
}

var nextTestIndex = 100

func testPlayer(name string, at game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, at)
	// Distinct MobileList slots: area membership keys by index.
	nextTestIndex++
	p.SetIndex(nextTestIndex)
	p.SetRegistered(true)
	p.GetCombat() // bind combatant identity for AsPlayer
	fs := &fakeSession{}
	p.Session = fs
	p.SetItemDefinitions(stubItemDefs{names: map[int]string{1540: "Anti-dragon shield"}})
	p.Skills().SetMaxLevel(game.SkillHitpoints, 99)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, false)
	p.Skills().SetMaxLevel(game.SkillPrayer, 99)
	p.Skills().SetCurrentLevel(game.SkillPrayer, 99, false)
	return p, fs
}

// queuedDamage is the typeless damage waiting on a player.
func queuedDamage(p *game.Player) int {
	return p.GetCombat().HitQueue().QueuedDamage()
}

func TestLoadFromCacheSeed(t *testing.T) {
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent: %v", err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	// The upstream test's resolved ids.
	if tables.Attacking != 5862 || tables.Sitting != 5863 ||
		tables.SoulRanged != 5867 || tables.SoulMagic != 5868 || tables.SoulMelee != 5869 {
		t.Errorf("npc ids = %d/%d/%d/%d/%d, want 5862/5863/5867/5868/5869",
			tables.Attacking, tables.Sitting, tables.SoulRanged, tables.SoulMagic, tables.SoulMelee)
	}
	if tables.Winch != 23104 {
		t.Errorf("winch = %d, want 23104", tables.Winch)
	}
	if tables.SpotLavaPool != 1246 {
		t.Errorf("lava pool spotanim = %d, want 1246", tables.SpotLavaPool)
	}
	if tables.Resetting == 0 || tables.Portcullis == 0 || len(tables.Caves) != 3 ||
		tables.SeqStand == 0 || tables.SeqHowl == 0 || tables.SpotMagic == 0 {
		t.Errorf("unresolved ids in %+v", tables)
	}
	if empty, err := LoadFromCache(nil); err != nil || empty == nil {
		t.Errorf("LoadFromCache(nil) = %v, %v", empty, err)
	}
}

func TestPluginMetadata(t *testing.T) {
	if Plugin.Name != "Cerberus" || !Plugin.Members {
		t.Errorf("plugin = %q members=%v, want Cerberus members", Plugin.Name, Plugin.Members)
	}
}

func TestWinchTaskGateAndPeek(t *testing.T) {
	h := newHarness()
	h.placeCerberus(600)
	player, fs := testPlayer("a", loc(1292, 1254))
	winch := &plugins.ObjectInteractionEvent{Player: player, Location: loc(1291, 1254)}

	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	if !h.state.turnWinch(winch) {
		t.Fatal("winch not claimed")
	}
	if len(fs.messages) == 0 || fs.messages[len(fs.messages)-1] != noTaskMessage {
		t.Fatalf("messages = %v, want the no-task refusal", fs.messages)
	}
	if player.Location() != loc(1292, 1254) {
		t.Fatalf("moved to %v off task", player.Location())
	}

	h.onTask = func(req *slayer.SlayerTaskEvent) bool {
		return req.NpcID == h.state.tables.Attacking
	}
	h.state.turnWinch(winch)
	if player.Location() != loc(1240, 1226) {
		t.Fatalf("entry = %v, want (1240,1226)", player.Location())
	}
	h.west().area.Enter(player)
	h.state.peekWinch(winch)
	if fs.messages[len(fs.messages)-1] != peekOneMsg {
		t.Fatalf("peek = %q, want %q", fs.messages[len(fs.messages)-1], peekOneMsg)
	}
	if h.state.turnWinch(&plugins.ObjectInteractionEvent{
		Player: player, Location: loc(1000, 1000)}) {
		t.Error("a winch nowhere near an arena was claimed")
	}
}

func TestOnTaskAskedAsAttackingForm(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	player, _ := testPlayer("a", loc(1292, 1254))
	var asked []int
	h.onTask = func(req *slayer.SlayerTaskEvent) bool {
		asked = append(asked, req.NpcID)
		return true
	}
	if !h.state.onTask(player, npc) {
		t.Fatal("onTask = false")
	}
	if len(asked) != 1 || asked[0] != h.state.tables.Attacking {
		t.Fatalf("asked about %v, want [%d]", asked, h.state.tables.Attacking)
	}
}

func TestKeyMasterConditions(t *testing.T) {
	h := newHarness()
	h.placeCerberus(600)
	player, _ := testPlayer("a", loc(1292, 1254))
	ask := func(step string) *bool {
		return h.state.keyMasterCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: player},
			StepID:             step, HasStepID: true,
		})
	}
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return true }
	if got := ask(keyMasterOnTask); got == nil || !*got {
		t.Errorf("on-task step on task = %v, want true", got)
	}
	if got := ask(keyMasterNoTask); got == nil || *got {
		t.Errorf("no-task step on task = %v, want false", got)
	}
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	if got := ask(keyMasterNoTask); got == nil || !*got {
		t.Errorf("no-task step off task = %v, want true", got)
	}
	if got := ask("other"); got != nil {
		t.Errorf("unrelated step = %v, want nil", *got)
	}
}

func TestPortcullisAndCaveExits(t *testing.T) {
	h := newHarness()
	player, _ := testPlayer("a", loc(1240, 1226))
	if !h.state.leaveArena(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: h.state.tables.Portcullis, Location: loc(1239, 1225)}) {
		t.Fatal("portcullis not claimed")
	}
	if player.Location() != loc(1292, 1253) {
		t.Fatalf("outside = %v, want the hall side of the winch (1292,1253)", player.Location())
	}
	if h.state.leaveArena(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: 1, Location: loc(1239, 1225)}) {
		t.Error("a non-portcullis was claimed as the exit")
	}
	if !h.state.leaveLair(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: h.state.tables.Caves[1]}) {
		t.Fatal("cave not claimed")
	}
	if player.Location() != loc(2873, 9847) {
		t.Fatalf("cave exit = %v, want (2873,9847)", player.Location())
	}
}

func TestEchoEntryReasksTask(t *testing.T) {
	h := newHarness()
	h.placeCerberus(600)
	player, fs := testPlayer("a", loc(1292, 1254))
	var held *EchoEntryEvent
	// Intercept the echo ask the way a league consumer would.
	origEmit := h.state.emit
	h.state.emit = func(name string, payload any) {
		if name == "echo-boss:entry" {
			held = payload.(*EchoEntryEvent)
			held.Handled = true
			return
		}
		origEmit(name, payload)
	}
	h.onTask = func(req *slayer.SlayerTaskEvent) bool {
		return req.NpcID == h.state.tables.Attacking
	}
	winch := &plugins.ObjectInteractionEvent{Player: player, Location: loc(1291, 1254)}
	if !h.state.turnWinch(winch) {
		t.Fatal("winch not claimed")
	}
	if held == nil || held.Boss != "cerberus" {
		t.Fatalf("echo entry = %+v, want cerberus", held)
	}
	if player.Location().Y != 1254 {
		t.Fatal("moved before the menu was answered")
	}
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	held.Enter()
	if player.Location().Y != 1254 {
		t.Fatal("let in after the task ended")
	}
	if fs.messages[len(fs.messages)-1] != noTaskMessage {
		t.Fatalf("messages = %v, want the refusal", fs.messages)
	}
	h.onTask = func(req *slayer.SlayerTaskEvent) bool {
		return req.NpcID == h.state.tables.Attacking
	}
	held.Enter()
	if player.Location() != loc(1240, 1226) {
		t.Fatalf("entry = %v, want (1240,1226)", player.Location())
	}
	// Off task the menu is never asked for.
	held = nil
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	other, _ := testPlayer("b", loc(1292, 1254))
	h.state.turnWinch(&plugins.ObjectInteractionEvent{Player: other, Location: loc(1291, 1254)})
	if held != nil {
		t.Error("echo menu asked off task")
	}
}

func TestWakeAndReset(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	arena := h.west()
	arena.process(npc)
	if arena.fight != nil {
		t.Fatal("fight started in an empty arena")
	}
	player, _ := testPlayer("a", loc(1240, 1244))
	arena.area.Enter(player)
	arena.process(npc)
	if arena.fight == nil {
		t.Fatal("no fight with a player inside")
	}
	if npc.ContentID() != h.state.tables.Attacking {
		t.Fatalf("form = %d, want attacking", npc.ContentID())
	}
	npc.SetHitpoints(123)
	arena.area.Leave(player, false)
	if arena.fight != nil {
		t.Fatal("fight survived the last player leaving")
	}
	if npc.ContentID() != h.state.tables.Sitting {
		t.Fatalf("form = %d, want sitting", npc.ContentID())
	}
	if npc.CurrentHitpoints() != 600 {
		t.Fatalf("hitpoints = %d, want full 600", npc.CurrentHitpoints())
	}
}

func TestCanAttackGate(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	arena := h.west()
	player, fs := testPlayer("a", loc(1240, 1244))
	arena.area.Enter(player)

	// Sitting (no fight yet): unattackable.
	if got := arena.canAttack(player, npc, nil); got == nil || *got {
		t.Fatalf("sitting canAttack = %v, want false", got)
	}
	arena.process(npc) // wake
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	if got := arena.canAttack(player, npc, nil); got == nil || *got {
		t.Fatalf("off-task canAttack = %v, want false", got)
	}
	if len(fs.messages) == 0 || fs.messages[len(fs.messages)-1] != noTaskMessage {
		t.Fatalf("messages = %v, want the refusal", fs.messages)
	}
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return true }
	if got := arena.canAttack(player, npc, nil); got != nil {
		t.Fatalf("on-task canAttack = %v, want nil (no opinion)", *got)
	}
	// Souls are unattackable; other targets are no opinion.
	soul := game.NewNPC(h.state.tables.SoulMagic, loc(1240, 1256))
	soul.GetCombat()
	if got := arena.canAttack(player, soul, nil); got == nil || *got {
		t.Fatalf("soul canAttack = %v, want false", got)
	}
	other := game.NewNPC(9999, loc(1240, 1240))
	other.GetCombat()
	if got := arena.canAttack(player, other, nil); got != nil {
		t.Fatalf("other canAttack = %v, want nil", *got)
	}
}

func TestCerberusHitOffTaskZeroed(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	player, _ := testPlayer("a", loc(1240, 1244))
	damage := game.NewHitDamage(40, game.HitMaskRed)
	event := &plugins.CombatHitDamageEvent{
		Attacker: &player.Mobile, Target: &npc.Mobile, Damage: damage,
	}
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return false }
	h.state.cerberusHit(event)
	if damage.Damage() != 0 {
		t.Fatalf("off-task damage = %d, want 0", damage.Damage())
	}
	damage.SetDamage(40)
	h.onTask = func(*slayer.SlayerTaskEvent) bool { return true }
	h.state.cerberusHit(event)
	if damage.Damage() != 40 {
		t.Fatalf("on-task damage = %d, want 40", damage.Damage())
	}
}

func TestDeathCountsKillAndSlayerXP(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	arena := h.west()
	player, fs := testPlayer("a", loc(1240, 1244))
	arena.area.Enter(player)
	arena.process(npc)
	f := arena.fight
	f.summonSouls(player)
	if len(h.spawned) != 3 {
		t.Fatalf("spawned %d souls, want 3", len(h.spawned))
	}
	npc.SetNpcTransformationID(h.state.tables.Attacking)
	h.state.cerberusDeath(&plugins.NpcDeathEvent{NPC: npc, Killer: player})
	if !f.stopped || arena.fight != nil {
		t.Fatal("fight not cleared on death")
	}
	if len(h.removed) != 3 {
		t.Fatalf("removed %d souls, want 3", len(h.removed))
	}
	want := "Your Cerberus kill count is: <col=ff0000>1</col>."
	if len(fs.messages) == 0 || fs.messages[len(fs.messages)-1] != want {
		t.Fatalf("messages = %v, want %q", fs.messages, want)
	}
	if got := attrInt(player, killsAttribute); got != 1 {
		t.Fatalf("kills attribute = %d, want 1", got)
	}
	// No CA answer: the varp is sent directly.
	if fs.varps[killCountVarp] != 1 {
		t.Fatalf("varp %d = %d, want 1", killCountVarp, fs.varps[killCountVarp])
	}
	kill := &slayer.SlayerTaskKillEvent{Player: player, NPC: npc, XP: 600}
	h.state.slayerXP(kill)
	if kill.XP != 690 {
		t.Fatalf("slayer xp = %d, want 690", kill.XP)
	}
}

func TestDeathThroughCombatAchievements(t *testing.T) {
	h := newHarness()
	total := 41
	h.caTotal = &total
	npc := h.placeCerberus(600)
	npc.SetNpcTransformationID(h.state.tables.Attacking)
	player, fs := testPlayer("a", loc(1240, 1244))
	player.SetAttribute(killsAttribute, 40)
	h.state.cerberusDeath(&plugins.NpcDeathEvent{NPC: npc, Killer: player})
	want := "Your Cerberus kill count is: <col=ff0000>41</col>."
	if len(fs.messages) == 0 || fs.messages[len(fs.messages)-1] != want {
		t.Fatalf("messages = %v, want %q (announced by CA)", fs.messages, want)
	}
	if got := attrInt(player, killsAttribute); got != 41 {
		t.Fatalf("kills attribute = %d, want 41", got)
	}
	if _, sent := fs.varps[killCountVarp]; sent {
		t.Error("varp sent directly despite a CA total (CA sends it)")
	}
}

func TestSendKillCountOnLogin(t *testing.T) {
	h := newHarness()
	player, fs := testPlayer("a", loc(3222, 3218))
	h.state.sendKillCount(&plugins.PlayerLoginEvent{Player: player})
	if len(fs.varps) != 0 {
		t.Fatalf("varps = %v, want none at 0 kills", fs.varps)
	}
	player.SetAttribute(killsAttribute, 7)
	h.state.sendKillCount(&plugins.PlayerLoginEvent{Player: player})
	if fs.varps[killCountVarp] != 7 {
		t.Fatalf("varp = %d, want 7", fs.varps[killCountVarp])
	}
}

type fakeObjects struct {
	plugins.ObjectManagerAPI
	registered   []plugins.GameObject
	deregistered []plugins.GameObject
}

func (f *fakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.registered = append(f.registered, obj)
}
func (f *fakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	f.deregistered = append(f.deregistered, obj)
}

// TestFireWall: waking stands three flames across the
// arena entrance, clearing takes them down, and Pass
// queues the crossing to the far tile with the burn.
func TestFireWall(t *testing.T) {
	h := newHarness()
	objects := &fakeObjects{}
	h.state.objectsFn = func() plugins.ObjectManagerAPI { return objects }
	west := h.west()
	h.state.placeFireWall(west)
	h.state.placeFireWall(west) // already up: no doubles
	if len(objects.registered) != 3 || len(west.fireWall) != 3 {
		t.Fatalf("registered = %d wall = %d, want 3/3",
			len(objects.registered), len(west.fireWall))
	}
	for i, flame := range objects.registered {
		if flame.ID() != h.state.tables.Flames ||
			flame.Location() != west.def.flames[i] {
			t.Fatalf("flame %d = %d at %v", i, flame.ID(), flame.Location())
		}
	}
	h.state.clearFireWall(west)
	if len(objects.deregistered) != 3 || len(west.fireWall) != 0 {
		t.Fatalf("deregistered = %d wall = %d, want 3/0",
			len(objects.deregistered), len(west.fireWall))
	}

	// Pass from the entrance side crosses north, burning.
	p, _ := testPlayer("passer", loc(1240, 1241))
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: h.state.tables.Flames, Location: loc(1240, 1242)}
	if !h.state.passFireWall(ev) {
		t.Fatal("pass not claimed")
	}
	if len(h.laters) != 2 {
		t.Fatalf("laters = %d, want walk + burn", len(h.laters))
	}
	h.laters[0].action()
	if q := p.MovementQueue(); q == nil || q.Size() == 0 {
		t.Fatal("crossing not queued")
	} else if dest, ok := q.GetDestination(); !ok || dest != loc(1240, 1243) {
		t.Fatalf("crossing destination = %v %v, want (1240,1243)", dest, ok)
	}
	h.laters[1].action()
	if got := queuedDamage(p); got != fireWallDamage {
		t.Fatalf("burn damage = %d, want %d", got, fireWallDamage)
	}
	// A flame tile in no arena is not claimed.
	ev.Location = loc(3200, 3200)
	if h.state.passFireWall(ev) {
		t.Fatal("pass claimed outside the arenas")
	}
}
