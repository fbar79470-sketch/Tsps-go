package duelarena

import (
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

type fakeSession struct {
	player     *game.Player
	messages   []string
	varbits    map[int]int
	packets    int
	scripts    []int
	options    map[int]string
	interface_ int
}

func (f *fakeSession) SendPacket([]byte)                 { f.packets++ }
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
}
func (f *fakeSession) SendString(string, int) {}
func (f *fakeSession) SendInterface(id int) {
	f.interface_ = id
	if f.player != nil {
		f.player.SetInterfaceId(id)
	}
}
func (f *fakeSession) SendInterfaceRemoval() {
	f.interface_ = -1
	if f.player != nil {
		f.player.SetInterfaceId(-1)
	}
}
func (f *fakeSession) SendSubInterface(int, int, int)             {}
func (f *fakeSession) CloseSubInterface(int)                      {}
func (f *fakeSession) CloseInterface(int)                         {}
func (f *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *fakeSession) SendInterfaceDisplayState(int, bool)        {}
func (f *fakeSession) SendPlayerOption(slot int, option string, _ bool) {
	if f.options == nil {
		f.options = map[int]string{}
	}
	f.options[slot] = option
}
func (f *fakeSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) SendItemOnInterfaces(int, int, int) {}
func (f *fakeSession) SendEnterAmountPrompt(string)       {}
func (f *fakeSession) SendSound(int, int, int)            {}
func (f *fakeSession) SendJingle(int, int)                {}
func (f *fakeSession) SendTabInterface(int, int)          {}
func (f *fakeSession) SendConfiguredInterface(reference any) (*definition.InterfaceLayoutDefinition, error) {
	switch reference {
	case "duel-offer":
		f.SendInterface(cacheOptionsGroup)
	case "duel-confirm":
		f.SendInterface(confirmGroup)
	}
	return nil, nil
}
func (f *fakeSession) MountSubInterfaceWithOptions(int, int, int, protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	return nil
}

type fakeDefs struct {
	stackable map[int]bool
	slots     map[int]int
	reqs      map[int][]int
	bonuses   map[int][]float64
}

func (d *fakeDefs) IsStackable(id int) bool { return d.stackable[id] }
func (d *fakeDefs) IsNoted(int) bool        { return false }
func (d *fakeDefs) WeightGrams(int) int     { return 0 }
func (d *fakeDefs) EquipmentSlot(id int) int {
	if slot, ok := d.slots[id]; ok {
		return slot
	}
	return -1
}
func (d *fakeDefs) IsDoubleHanded(int) bool      { return false }
func (d *fakeDefs) Requirements(id int) []int    { return d.reqs[id] }
func (d *fakeDefs) CombatRequirement(int) int    { return 0 }
func (d *fakeDefs) IsTradeable(int) bool         { return true }
func (d *fakeDefs) IsSellable(int) bool          { return true }
func (d *fakeDefs) IsDropable(int) bool          { return true }
func (d *fakeDefs) UnNote(id int) int            { return id }
func (d *fakeDefs) PlaceholderID(int) int        { return -1 }
func (d *fakeDefs) DeathComponents(int) []int    { return nil }
func (d *fakeDefs) StandAnim(int) int            { return -1 }
func (d *fakeDefs) WalkAnim(int) int             { return -1 }
func (d *fakeDefs) ItemBonuses(id int) []float64 { return d.bonuses[id] }

func testTables() *Tables {
	t := &Tables{
		components: map[string]int{},
		varbits:    map[string]int{},
		interfaces: map[string]int{},
		locs:       map[string]int{},
		objs:       map[string]int{},
		enum:       map[int]int{},
	}
	next := 1000
	assign := func(names []string, into map[string]int) {
		for _, name := range names {
			into[name] = next
			next++
		}
	}
	assign(componentNames, t.components)
	assign(varbitNames, t.varbits)
	// Interface ids the screens compare against.
	t.interfaces[unrankedInterface] = 757
	t.interfaces[suppliesInterface] = 758
	t.interfaces[shareInterface] = 421
	next = 2000
	for _, name := range interfaceNames {
		if _, ok := t.interfaces[name]; !ok {
			t.interfaces[name] = next
			next++
		}
	}
	assign(locNames, t.locs)
	assign(objNames, t.objs)
	// Enum 4390: value v -> item 10000+v, up to 500.
	for v := 1; v <= 500; v++ {
		t.enum[v] = 10000 + v
	}
	t.enumEnd = 500
	return t
}

type fixture struct {
	s       *state
	tasks   *game.TaskManager
	cycle   int64
	now     int64
	emitted []string
	prompts []struct {
		title string
		pairs []any
	}
}

func newFixture() *fixture {
	f := &fixture{tasks: game.NewTaskManager(), now: 1700000000000}
	s := newState()
	s.tables = testTables()
	s.tasks = f.tasks
	s.cycleFn = func() int64 { return f.cycle }
	s.nowMs = func() int64 { return f.now }
	s.randInt = func(n int) int { return 0 }
	s.emit = func(name string, payload any) {
		f.emitted = append(f.emitted, name)
		if name == "duelarena:duel-won" {
			s.duelWon(payload)
		}
	}
	s.prompt = func(_ *game.Player, title string, pairs ...any) bool {
		f.prompts = append(f.prompts, struct {
			title string
			pairs []any
		}{title, pairs})
		return true
	}
	s.duelZone = []game.Boundary{game.NewBoundary(3300, 3400, 3200, 3300, 0)}
	f.s = s
	return f
}

func (f *fixture) tick(n int) {
	for i := 0; i < n; i++ {
		f.cycle++
		f.tasks.Process(f.cycle)
	}
}

func (f *fixture) player(name string, x, y int) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: x, Y: y, Z: 0})
	sess := &fakeSession{player: p}
	p.Session = sess
	p.GetCombat()
	p.SetItemDefinitions(&fakeDefs{
		stackable: map[int]bool{995: true},
		slots:     map[int]int{},
		reqs:      map[int][]int{},
		bonuses:   map[int][]float64{},
	})
	p.Skills().SetMaxLevels(game.SkillHitpoints, 99, false)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, false)
	p.SetRegistered(true)
	return p, sess
}

func hasMessage(sess *fakeSession, part string) bool {
	for _, m := range sess.messages {
		if strings.Contains(m, part) {
			return true
		}
	}
	return false
}

func TestLegacyDuelFlow(t *testing.T) {
	f := newFixture()
	a, aSess := f.player("alice", 3360, 3270)
	b, bSess := f.player("bob", 3361, 3270)
	a.Inventory().SetItem(0, game.NewItem(995, 1000))
	b.Inventory().SetItem(0, game.NewItem(995, 500))

	f.s.request(a, b)
	if !hasMessage(aSess, "You've sent a duel challenge to bob.") {
		t.Fatalf("challenge message missing: %v", aSess.messages)
	}
	f.s.request(b, a)
	sess := f.s.sessions[a]
	if sess == nil || sess.stage != "options" {
		t.Fatal("session not on options")
	}
	if a.GetInterfaceId() != cacheOptionsGroup {
		t.Fatalf("alice interface = %d", a.GetInterfaceId())
	}
	// Toggle No Food, then both accept to confirm, accept to fight.
	f.s.handleInterface(&plugins.InterfaceActionClickEvent{
		Player: a, ButtonID: uid(cacheOptionsGroup, 38),
		OpID: 1, HasOpID: true,
	})
	if !hasRule(a, game.DuelRuleNoFood) {
		t.Fatal("No Food not set")
	}
	f.s.accept(a, sess, "duelarena:accept")
	if !hasMessage(bSess, "alice has accepted.") {
		t.Fatalf("accept message missing: %v", bSess.messages)
	}
	f.s.accept(b, sess, "duelarena:accept")
	if sess.stage != "confirm" {
		t.Fatalf("stage = %s", sess.stage)
	}
	f.s.accept(a, sess, "duelarena:accept")
	f.s.accept(b, sess, "duelarena:accept")
	if sess.stage != "fight" {
		t.Fatalf("stage = %s", sess.stage)
	}
	if !arenaBoundary.Inside(a.Location()) {
		t.Fatalf("alice not in arena: %v", a.Location())
	}
	f.tick(8)
	if a.Dueling().State() != game.DuelStateInDuel {
		t.Fatalf("state = %v", a.Dueling().State())
	}
	// Forfeit.
	f.s.handleOption(&plugins.PlayerOptionEvent{
		Player: b, Target: a, Option: forfeitOption,
	})
	if f.s.sessions[a] != nil {
		t.Fatal("session survived forfeit")
	}
	if !hasMessage(aSess, "You won the duel!") ||
		!hasMessage(bSess, "You lost the duel!") {
		t.Fatalf("result messages: %v / %v", aSess.messages, bSess.messages)
	}
	if attrNumber(a, legacyWinsAttr) != 1 || attrNumber(b, legacyLossesAttr) != 1 {
		t.Fatal("scoreboard counters not bumped")
	}
	if a.Location() != arenaExit {
		t.Fatalf("alice exit = %v", a.Location())
	}
}

func TestLegacyStaking(t *testing.T) {
	f := newFixture()
	f.s.staking = true
	a, aSess := f.player("alice", 3360, 3270)
	b, _ := f.player("bob", 3361, 3270)
	a.Inventory().SetItem(0, game.NewItem(995, 1000))
	b.Inventory().SetItem(0, game.NewItem(995, 500))
	f.s.request(a, b)
	f.s.request(b, a)
	sess := f.s.sessions[a]
	if a.GetInterfaceId() != optionsGroup {
		t.Fatalf("staking interface = %d", a.GetInterfaceId())
	}
	// Stake 100 coins (action 5 = X, entered amount).
	f.s.handleStake(&plugins.InterfaceActionClickEvent{
		Player: a, ButtonID: (85 << 16), Slot: 0, HasSlot: true,
		ItemID: 995, HasItemID: true, OpID: 5, HasOpID: true,
	})
	action := a.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("no entered amount action")
	}
	action.Execute(100)
	if got := sess.offers[a][0].Amount(); got != 100 {
		t.Fatalf("offer = %d", got)
	}
	if text := f.s.stakeText(a); !strings.Contains(text, "x 100") {
		t.Fatalf("stake text = %q", text)
	}
	// Remove 40.
	f.s.handleStake(&plugins.InterfaceActionClickEvent{
		Player: a, ButtonID: uid(optionsGroup, uiYourItems),
		Slot: 0, HasSlot: true, ItemID: 995, HasItemID: true,
		OpID: 5, HasOpID: true,
	})
	a.GetEnteredAmountAction().Execute(40)
	if got := sess.offers[a][0].Amount(); got != 60 {
		t.Fatalf("offer after remove = %d", got)
	}
	// Both accept twice; bob forfeits; alice keeps stake + winnings.
	for i := 0; i < 2; i++ {
		f.s.accept(a, sess, "duelarena:accept")
		f.s.accept(b, sess, "duelarena:accept")
	}
	if sess.stage != "fight" {
		t.Fatalf("stage = %s", sess.stage)
	}
	if got := a.Inventory().GetAmount(995); got != 940 {
		t.Fatalf("alice coins in fight = %d", got)
	}
	f.tick(8)
	f.s.end(sess, b)
	if got := a.Inventory().GetAmount(995); got != 1000 {
		t.Fatalf("alice coins after win = %d", got)
	}
	if !hasMessage(aSess, "You won the duel!") {
		t.Fatal("win message missing")
	}
}

func TestLegacyCanStartBlocks(t *testing.T) {
	f := newFixture()
	a, _ := f.player("alice", 3360, 3270)
	b, bSess := f.player("bob", 3361, 3270)
	f.s.request(a, b)
	f.s.request(b, a)
	sess := f.s.sessions[a]
	// All combat styles off.
	mask := game.DuelRuleNoMelee.ConfigID() |
		game.DuelRuleNoRanged.ConfigID() | game.DuelRuleNoMagic.ConfigID()
	f.s.setRules(sess, mask, false)
	f.s.accept(a, sess, "duelarena:accept")
	if sess.accepted[a] {
		t.Fatal("accepted with no combat style")
	}
	if !hasMessage(bSess, "Enable at least one combat style.") {
		t.Fatalf("block message missing: %v", bSess.messages)
	}
}

func TestUnrankedDuelBattle(t *testing.T) {
	f := newFixture()
	a, aSess := f.player("alice", 3360, 3270)
	b, bSess := f.player("bob", 3361, 3270)
	a.Inventory().SetItem(0, game.NewItem(995, 777))
	a.Skills().SetMaxLevels(game.SkillAttack, 70, false)

	f.s.invite(a, b)
	if !hasMessage(aSess, "Challenging bob...") {
		t.Fatalf("invite messages: %v", aSess.messages)
	}
	f.s.challenge(b, a)
	screen := f.s.duelScreens[a]
	if screen == nil {
		t.Fatal("no duel screen")
	}
	if !hasMessage(aSess, "unofficial duel") {
		t.Fatal("unofficial message missing")
	}
	// Choose Zerker, accept build, accept loadout.
	f.s.chooseBuild(&plugins.InterfaceActionClickEvent{
		Player: a, Slot: 1, HasSlot: true,
	})
	if screen.build != 1 {
		t.Fatalf("build = %d", screen.build)
	}
	f.s.acceptBuild(&plugins.InterfaceActionClickEvent{Player: a})
	f.s.acceptBuild(&plugins.InterfaceActionClickEvent{Player: b})
	if screen.stage != "loadout" {
		t.Fatalf("stage = %s", screen.stage)
	}
	f.s.acceptLoadout(&plugins.InterfaceActionClickEvent{Player: a})
	f.s.acceptLoadout(&plugins.InterfaceActionClickEvent{Player: b})
	fight := f.s.fightOf[a]
	if fight == nil {
		t.Fatal("fight did not start")
	}
	if attrNumber(a, participationAttr) != 1 {
		t.Fatal("participation not counted")
	}
	if a.Skills().MaxLevel(game.SkillAttack) != 75 {
		t.Fatalf("zerker attack = %d", a.Skills().MaxLevel(game.SkillAttack))
	}
	if a.Inventory().GetAmount(995) != 0 {
		t.Fatal("own inventory not stashed")
	}
	// Countdown: 10..FIGHT! over 21 ticks.
	f.tick(25)
	if !fight.begun {
		t.Fatal("fight not begun")
	}
	// Bob dies: decide + died + portal out.
	fight.dyingStarts(b)
	fight.died(b)
	if !fight.over || fight.winner != a {
		t.Fatal("winner not decided")
	}
	if attrNumber(a, winsAttr) != 1 {
		t.Fatal("win not counted")
	}
	fight.portal(b)
	if f.s.fightOf[b] != nil {
		t.Fatal("bob still in fight")
	}
	fight.portal(a)
	if f.s.fightOf[a] != nil {
		t.Fatal("alice still in fight")
	}
	if a.Inventory().GetAmount(995) != 777 {
		t.Fatalf("stash not restored: %d", a.Inventory().GetAmount(995))
	}
	if a.Skills().MaxLevel(game.SkillAttack) != 1 && a.Skills().MaxLevel(game.SkillAttack) != 70 {
		t.Fatalf("attack restored = %d", a.Skills().MaxLevel(game.SkillAttack))
	}
	_ = bSess
}

func TestLoadoutEditorAndShare(t *testing.T) {
	f := newFixture()
	a, _ := f.player("alice", 3360, 3270)
	b, _ := f.player("bob", 3361, 3270)

	// Default loadout round-trips through copyLoadout.
	value := f.s.loadout(a, 0)
	if value.worn["hat"] != 419 || value.inventory[0] != 4 {
		t.Fatalf("default loadout = %+v", value)
	}
	// Chest editor: discard inventory slot 0, add item 10.
	f.s.openChest(a, 0)
	if a.GetInterfaceId() != 758 {
		t.Fatalf("chest interface = %d", a.GetInterfaceId())
	}
	click := func(part string, slot, op int) {
		f.s.editorClick(suppliesInterface, &plugins.InterfaceActionClickEvent{
			Player: a, ButtonID: f.s.columnUID(suppliesInterface, 0, part),
			Slot: slot, HasSlot: true, OpID: op, HasOpID: true,
		})
	}
	click("inventory", 0, 1)
	if got := f.s.loadout(a, 0).inventory[0]; got != 0 {
		t.Fatalf("slot0 after discard = %d", got)
	}
	click("items_list", 10, 1)
	if got := f.s.loadout(a, 0).inventory[0]; got != 10 {
		t.Fatalf("slot0 after add = %d", got)
	}
	click("spellbook_menu", 2, 1)
	if got := f.s.loadout(a, 0).spellbook; got != 1 {
		t.Fatalf("spellbook = %d", got)
	}
	// Drag inventory 0 -> trash.
	f.s.editorDrag(suppliesInterface, &plugins.WidgetActionEvent{
		Player: a,
		Packet: protocol.WidgetDrag{
			SourceWidgetID: int32(f.s.columnUID(suppliesInterface, 0, "inventory")),
			SourceSlot:     0,
			TargetWidgetID: int32(f.s.columnUID(suppliesInterface, 0, "trash")),
			TargetSlot:     -1,
		},
	})
	if got := f.s.loadout(a, 0).inventory[0]; got != 0 {
		t.Fatalf("slot0 after trash = %d", got)
	}
	// Sharing: offer both ways opens both screens.
	a.SetInterfaceId(-1)
	f.s.offerShare(a, b)
	f.s.offerShare(b, a)
	if f.s.shareViewing[a] != b || f.s.shareViewing[b] != a {
		t.Fatal("share not open both ways")
	}
	// Copy bob's build 0 over alice's.
	f.s.askCopy(a, b, 0, shareInterface+":popup", nil)
	a.GetEnteredAmountAction().Execute(1)
	if got := f.s.loadout(a, 0).inventory[0]; got != 4 {
		t.Fatalf("copied slot0 = %d", got)
	}
}

func TestStashSaveRestore(t *testing.T) {
	f := newFixture()
	a, _ := f.player("alice", 3360, 3270)
	a.Inventory().SetItem(0, game.NewItem(995, 42))
	a.SetPoisonDamage(6)
	a.SetAttribute("ring-of-recoil:damage", 9)
	exit := game.Location{X: 3358, Y: 3273, Z: 0}
	if !f.s.stashSave(a, exit, afflictionOf(a)) {
		t.Fatal("stash save failed")
	}
	if f.s.stashSave(a, exit, nil) {
		t.Fatal("second stash save should fail")
	}
	if a.Inventory().GetAmount(995) != 0 {
		t.Fatal("inventory not cleared")
	}
	if attrNumber(a, "ring-of-recoil:damage") != 0 {
		t.Fatal("character attribute not reset")
	}
	// Snapshot rewrites the save.
	save := map[string]any{"attributes": map[string]any{}}
	f.s.stashSnapshot(map[string]any{"player": a, "save": save})
	if save["position"] != exit {
		t.Fatalf("snapshot position = %v", save["position"])
	}
	if !f.s.stashRestore(a) {
		t.Fatal("restore failed")
	}
	if a.Inventory().GetAmount(995) != 42 {
		t.Fatal("inventory not restored")
	}
	if a.PoisonDamage() != 6 {
		t.Fatalf("poison restored = %d", a.PoisonDamage())
	}
	if attrNumber(a, "ring-of-recoil:damage") != 9 {
		t.Fatal("character attribute not restored")
	}
}

func TestRankMath(t *testing.T) {
	if stakeAgainst(2500, 2500) != 25 || gainAgainst(2500, 2500) != 25 {
		t.Fatal("equal ranks should stake/gain 25")
	}
	if stakeAgainst(3500, 2500) <= gainAgainst(3500, 2500) {
		t.Fatal("higher rank should stake more than it gains")
	}
	if title := rankTitle(2500); title != "Steel III" {
		t.Fatalf("title = %q", title)
	}
	if title := rankTitle(6500); title != "Dragon" {
		t.Fatalf("title = %q", title)
	}
	if title := rankTitle(0); title != "Bronze I" {
		t.Fatalf("title = %q", title)
	}
	// Rotation: from 2026-11-04, builds [1,2,0] weekly.
	from := time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC)
	if got := weeklyBuild(from.UnixMilli()); got != 1 {
		t.Fatalf("week 0 build = %d", got)
	}
	if got := weeklyBuild(from.AddDate(0, 0, 7).UnixMilli()); got != 2 {
		t.Fatalf("week 1 build = %d", got)
	}
	if got := weeklyBuild(from.AddDate(0, 0, 14).UnixMilli()); got != 0 {
		t.Fatalf("week 2 build = %d", got)
	}
}

func TestRankedMatchFlow(t *testing.T) {
	f := newFixture()
	a, aSess := f.player("alice", 3360, 3270)
	b, bSess := f.player("bob", 3361, 3270)
	// Sign up both (group join answers a tick later).
	f.s.viewers[a] = true
	f.s.viewers[b] = true
	f.s.signUp(a)
	f.s.signUp(b)
	f.tick(1)
	if len(f.s.signedUp) != 2 {
		t.Fatalf("signed up = %d", len(f.s.signedUp))
	}
	// Pairing every 5 ticks invites both, 15 rank up front.
	f.tick(6)
	m := f.s.matchOf[a]
	if m == nil {
		t.Fatal("no match invited")
	}
	if got := f.s.rankOf(a); got != 2485 {
		t.Fatalf("rank after upfront = %d", got)
	}
	if !hasMessage(aSess, "awaits you!") {
		t.Fatalf("invite message missing: %v", aSess.messages)
	}
	// Both go upstairs: swap stakes 25.
	m.arrive(a, stagingLandings["pvpa_stagingarea_entry"])
	m.arrive(b, stagingLandings["pvpa_stagingarea_entry02"])
	if !m.swapped || m.stakes[a] != 25 || m.gains[a] != 25 {
		t.Fatalf("swap stakes = %v gains = %v", m.stakes, m.gains)
	}
	if got := f.s.rankOf(a); got != 2475 {
		t.Fatalf("rank after swap = %d", got)
	}
	// Ready both: fight starts.
	m.toggleReady(a)
	m.toggleReady(b)
	fight := f.s.fightOf[a]
	if fight == nil {
		t.Fatal("ranked fight did not start")
	}
	if attrNumber(a, rankedParticipationAttr) != 1 {
		t.Fatal("ranked participation not counted")
	}
	f.tick(25)
	fight.dyingStarts(b)
	fight.died(b)
	// Winner: stake back + gain 25, 16 points. Loser: 12 points.
	if got := f.s.rankOf(a); got != 2525 {
		t.Fatalf("winner rank = %d", got)
	}
	if got := f.s.pointsOf(a); got != 16 {
		t.Fatalf("winner points = %d", got)
	}
	if got := f.s.pointsOf(b); got != 12 {
		t.Fatalf("loser points = %d", got)
	}
	if !hasMessage(aSess, "increased your ranking") {
		t.Fatalf("ranked won message missing: %v", aSess.messages)
	}
	fight.portal(b)
	if !hasMessage(bSess, "decreased your ranking") {
		t.Fatalf("ranked lost message missing: %v", bSess.messages)
	}
	fight.portal(a)
	if m.phase != "over" {
		t.Fatalf("match phase = %s", m.phase)
	}
}

func TestRankedLapseAndAbandon(t *testing.T) {
	f := newFixture()
	a, aSess := f.player("alice", 3360, 3270)
	b, _ := f.player("bob", 3361, 3270)
	m := f.s.newMatch([2]*game.Player{a, b})
	m.invite()
	// Alice goes up, bob never does: invitation lapses.
	m.arrive(a, stagingLandings["pvpa_stagingarea_entry"])
	f.tick(rankedData.inviteTicks + 2)
	if m.phase != "over" {
		t.Fatalf("phase = %s", m.phase)
	}
	if got := f.s.rankOf(a); got != 2500 {
		t.Fatalf("arrived player refunded rank = %d", got)
	}
	if got := f.s.rankOf(b); got != 2485 {
		t.Fatalf("no-show keeps paying: rank = %d", got)
	}
	if !hasMessage(aSess, "took too long to arrive") {
		t.Fatalf("lapse message missing: %v", aSess.messages)
	}

	// Abandon after swap: stake kept, opponent refunded.
	f2 := newFixture()
	c, _ := f2.player("carol", 3360, 3270)
	d, dSess := f2.player("dave", 3361, 3270)
	m2 := f2.s.newMatch([2]*game.Player{c, d})
	m2.invite()
	m2.arrive(c, stagingLandings["pvpa_stagingarea_entry"])
	m2.arrive(d, stagingLandings["pvpa_stagingarea_entry02"])
	m2.abandon(c, false)
	if got := f2.s.rankOf(c); got != 2475 {
		t.Fatalf("abandoner rank = %d", got)
	}
	if got := f2.s.rankOf(d); got != 2500 {
		t.Fatalf("opponent refunded rank = %d", got)
	}
	if !hasMessage(dSess, "opponent left") {
		t.Fatalf("abandon message missing: %v", dSess.messages)
	}
}

func TestGroupSnapshots(t *testing.T) {
	f := newFixture()
	a, _ := f.player("alice", 3360, 3270)
	b, _ := f.player("bob", 3361, 3270)
	f.s.viewers[a] = true
	f.s.members[b] = "signed"
	settings := f.s.settingsSnapshot()
	if len(settings.Members) != 2 || settings.Members[0].Name != "PvPA Duels" {
		t.Fatalf("settings = %+v", settings)
	}
	if settings.Settings[0].ID != 33 || settings.Settings[0].Value != 1006 {
		t.Fatalf("group setting = %+v", settings.Settings)
	}
	channel := f.s.channelSnapshot()
	if len(channel.Users) != 2 {
		t.Fatalf("channel users = %d", len(channel.Users))
	}
	if f.s.channelRank(a) != -1 {
		t.Fatal("viewer rank should be -1")
	}
	// Rank 2500 -> tier 2 -> 102.
	if f.s.channelRank(b) != 102 {
		t.Fatalf("member rank = %d", f.s.channelRank(b))
	}
	f.s.groupInvited(b)
	if f.s.channelRank(b) != 112 {
		t.Fatalf("invited rank = %d", f.s.channelRank(b))
	}
}

func TestHospitalAndScoreboard(t *testing.T) {
	f := newFixture()
	a, aSess := f.player("alice", 3360, 3270)
	a.Skills().SetCurrentLevel(game.SkillHitpoints, 50, false)
	if !f.s.healOption(&plugins.NpcInteractionEvent{
		Player: a, DefinitionName: "Jaraah",
	}) {
		t.Fatal("heal option refused")
	}
	// floor(99*0.2)+2 = 21.
	if hitpoints(a) != 71 {
		t.Fatalf("hp after heal = %d", hitpoints(a))
	}
	if !hasMessage(aSess, "Jaraah heals you for 21 Hitpoints.") {
		t.Fatalf("heal message missing: %v", aSess.messages)
	}
	if f.s.healOption(&plugins.NpcInteractionEvent{
		Player: a, DefinitionName: "Banker",
	}) {
		t.Fatal("non-nurse healed")
	}
	// Scoreboard view only for the pvpa loc.
	a.SetAttribute(legacyWinsAttr, 1234)
	event := &plugins.ObjectInteractionEvent{
		Player: a, ObjectID: f.s.tables.locID("pvpa_scoreboard"),
	}
	if !f.s.scoreboardView(event) {
		t.Fatal("scoreboard view refused")
	}
	if text := scoreboardText(a); !strings.Contains(text, "Wins: 1,234") {
		t.Fatalf("scoreboard text = %q", text)
	}
	event.ObjectID++
	if f.s.scoreboardView(event) {
		t.Fatal("foreign scoreboard claimed")
	}
}

func TestDuelInterfaceBuild(t *testing.T) {
	definition := buildDuelInterface()
	if definition["groupId"] != optionsGroup {
		t.Fatal("group id")
	}
	widgets := definition["widgets"].([]any)
	// root + title + 2 panels x3 + 11 slots x3 + 11 rows x3.
	if len(widgets) != 1+1+6+33+33 {
		t.Fatalf("widgets = %d", len(widgets))
	}
}
