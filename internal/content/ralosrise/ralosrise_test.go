// Ralos' Rise behaviour tests, ported from
// server/tests/ralos-rise.test.cjs (17 cases): the altar's
// blessing, the chisel loop, and the bowl's fill,
// sacrifice loop, refill, refusals, Check and saved state.
// Boxes are observed through the fake session: the box
// text rides SendString, its chat-log line rides the
// mesbox typed message (115) with <br> stripped — the TS
// boxText/logged pair.
package ralosrise

import (
	"io"
	"log"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// ---- fixtures ----

type typedMessage struct {
	chatType int
	message  string
}

// fakeSession records what the server sends (the prayer
// fakeSession shape, plus varbits, box strings, item-box
// items, and owner-scoped chatbox closes).
type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	typed     []typedMessage
	sounds    []int
	varbits   map[int]int
	strings   []string
	boxItems  []int
	closed    []any
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) CloseChatboxFor(owner any) bool {
	s.closed = append(s.closed, owner)
	return true
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(text string, uid int)                { s.strings = append(s.strings, text) }
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(uid, itemID, zoom int) {
	s.boxItems = append(s.boxItems, itemID)
}
func (s *fakeSession) SendInterfaceScript(int)                    {}
func (s *fakeSession) SendInterfaceRemoval()                      { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool        { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }

// boxText returns the box strings sent (the TS boxText:
// the dialogue text, <br> intact), excluding the continue
// line.
func (s *fakeSession) boxText() []string {
	var out []string
	for _, text := range s.strings {
		if text != "Click here to continue" {
			out = append(out, text)
		}
	}
	return out
}

// logged returns the mesbox chat-log lines (the TS
// sent.logged: <br> stripped to spaces).
func (s *fakeSession) logged() []string {
	var out []string
	for _, m := range s.typed {
		if m.chatType == 115 {
			out = append(out, m.message)
		}
	}
	return out
}

func (s *fakeSession) spam() []string {
	var out []string
	for _, m := range s.typed {
		if m.chatType == spamChatType {
			out = append(out, m.message)
		}
	}
	return out
}

// fakeItemDefs makes the shard stacks stackable (the
// arceuus fakeItemDefs shape).
type fakeItemDefs struct{ stackable map[int]bool }

func (f fakeItemDefs) IsStackable(id int) bool      { return f.stackable[id] }
func (f fakeItemDefs) IsNoted(id int) bool          { return false }
func (f fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (f fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (f fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (f fakeItemDefs) Requirements(id int) []int    { return nil }
func (f fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (f fakeItemDefs) IsTradeable(id int) bool      { return false }
func (f fakeItemDefs) IsSellable(id int) bool       { return false }
func (f fakeItemDefs) IsDropable(id int) bool       { return false }
func (f fakeItemDefs) UnNote(id int) int            { return id }
func (f fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (f fakeItemDefs) ItemName(id int) string       { return "" }
func (f fakeItemDefs) IsMembersItem(id int) bool    { return false }

// testEnv is one test's plugin instance over fixture
// tables with a controllable cycle.
type testEnv struct {
	r     *ralos
	cycle int64
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	env := &testEnv{cycle: 1}
	r := newRalos()
	r.tables = loadFixtureTables(t)
	r.cycleFunc = func() int64 { return env.cycle }
	r.randFloat = func() float64 { return 0.99 }
	r.emit = func(name string, payload any) {}
	env.r = r
	return env
}

// runTicks advances the world n ticks (the TS runTicks:
// cycle++ then every running task ticks).
func (e *testEnv) runTicks(n int) {
	for i := 0; i < n; i++ {
		e.cycle++
		e.r.processTick(e.cycle)
	}
}

// playerOpts mirrors the TS playerWith options.
type playerOpts struct {
	prayer     int // max Prayer (default 99)
	points     int // current Prayer points (default: prayer)
	pointsSet  bool
	worn       []string
	attributes map[string]int
}

type slotItem struct {
	id     int
	amount int
}

func item(obj string) slotItem { return slotItem{id: fixtureID(obj), amount: 1} }
func stack(obj string, amount int) slotItem {
	return slotItem{id: fixtureID(obj), amount: amount}
}

// playerWith builds a player carrying items in slot order
// (the TS playerWith).
func (e *testEnv) playerWith(items []slotItem, opts playerOpts) (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 1457, Y: 3187, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	p.SetItemDefinitions(fakeItemDefs{stackable: map[int]bool{
		e.r.tables.ShardID: true, e.r.tables.SoulShardID: true,
	}})
	setLevel(p, game.SkillHitpoints, 10)
	prayer := opts.prayer
	if prayer == 0 {
		prayer = 99
	}
	points := prayer
	if opts.pointsSet {
		points = opts.points
	}
	setPrayer(p, prayer, points)
	for slot, entry := range items {
		p.Inventory().SetItem(slot, game.NewItem(entry.id, entry.amount))
	}
	for i, name := range opts.worn {
		p.Equipment().Set(i, game.NewItem(fixtureID(name), 1))
	}
	for key, value := range opts.attributes {
		p.SetAttribute(key, value)
	}
	return p, session
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetMaxLevel(skill, level)
	p.Skills().SetCurrentLevel(skill, level, true)
}

func setPrayer(p *game.Player, max, points int) {
	p.Skills().SetMaxLevel(game.SkillPrayer, max)
	p.Skills().SetCurrentLevel(game.SkillPrayer, points, true)
}

func amountOf(p *game.Player, id int) int { return p.Inventory().GetAmount(id) }
func xpOf(p *game.Player, skill int) int  { return p.Skills().Experience(skill) }

func slotID(p *game.Player, slot int) int { return p.Inventory().Get(slot).ID() }

func objectEvent(p *game.Player, name string, interactions []string, clickType int) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     game.NewGameObject(1, p.Location(), 10, 0, nil),
		Definition: fakeObjectDef{name: name, interactions: interactions},
		ObjectID:   1,
		ClickType:  clickType,
		Location:   p.Location(),
	}
}

type fakeObjectDef struct {
	name         string
	interactions []string
}

func (d fakeObjectDef) ID() int                { return 1 }
func (d fakeObjectDef) Name() string           { return d.name }
func (d fakeObjectDef) SizeX() int             { return 1 }
func (d fakeObjectDef) SizeY() int             { return 1 }
func (d fakeObjectDef) BlockingMask() int      { return 0 }
func (d fakeObjectDef) Interactions() []string { return d.interactions }
func (d fakeObjectDef) IsClippedDecoration() bool {
	return false
}

func blessEvent(p *game.Player) *plugins.ObjectInteractionEvent {
	return objectEvent(p, "Exposed altar", []string{"Bless"}, 1)
}

func bowlEvent(p *game.Player, option string) *plugins.ObjectInteractionEvent {
	interactions := []string{"Fill"}
	click := 1
	if option != "Fill" {
		interactions = []string{"Sacrifice", "Check"}
		click = 1
		if option == "Check" {
			click = 2
		}
	}
	return objectEvent(p, "Libation bowl", interactions, click)
}

func equalStrings(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %q, want %q", what, got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %q, want %q", what, i, got[i], want[i])
		}
	}
}

func equalInts(t *testing.T, what string, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s = %v, want %v", what, got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s[%d] = %d, want %d", what, i, got[i], want[i])
		}
	}
}

// ---- hooks & members (TS test 1) ----

func TestPluginMembersAndHooks(t *testing.T) {
	if Plugin.Name != "RalosRise" || !Plugin.Members {
		t.Fatalf("Plugin = %q members %v, want RalosRise/true", Plugin.Name, Plugin.Members)
	}
	env := newTestEnv(t)
	hub := plugins.NewHub([]plugins.Plugin{env.r.plugin()}, plugins.HubOptions{Logger: log.New(io.Discard, "", 0), MembersWorld: true})
	resolver := newFixtureResolver()
	hub.SetItemResolver(func(id int) (string, bool) {
		name := resolver.names[id]
		return name, id == fixtureID("dragon_bones_noted")
	})
	hub.SetItemActionsResolver(func(id int) []string {
		return []string{"Break-down", "", "", "", "Drop"}
	})
	hub.Load()

	// The altar's Bless claims.
	p, _ := env.playerWith([]slotItem{item("bones")}, playerOpts{})
	if !hub.EmitObjectInteraction(blessEvent(p)) {
		t.Error("Bless not claimed through the hub")
	}
	// The bowl's three options claim.
	p2, _ := env.playerWith([]slotItem{item("jug_wine_blessed"), stack("blessed_bone_shard", 10)}, playerOpts{})
	if !hub.EmitObjectInteraction(bowlEvent(p2, "Fill")) {
		t.Error("Fill not claimed through the hub")
	}
	p3, _ := env.playerWith([]slotItem{stack("blessed_bone_shard", 10)}, playerOpts{attributes: map[string]int{ChargeAttribute: 100}})
	if !hub.EmitObjectInteraction(bowlEvent(p3, "Sacrifice")) {
		t.Error("Sacrifice not claimed through the hub")
	}
	if !hub.EmitObjectInteraction(bowlEvent(p3, "Check")) {
		t.Error("Check not claimed through the hub")
	}
	// Every breakable name carries Break-down + the chisel use.
	for _, name := range []string{"Blessed bones", "Blessed superior dragon bones", "Sun-kissed bones", "Blessed bone statuette", "Alan's blessed bones"} {
		found := false
		for _, breakable := range env.r.tables.BreakableNames {
			if breakable == name {
				found = true
			}
		}
		if !found {
			t.Errorf("breakable names missing %q", name)
		}
	}
	// Break-down through the hub breaks one.
	p4, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_bones")}, playerOpts{})
	ev := &plugins.PluginItemActionEvent{Player: p4, InterfaceID: game.InventoryInterfaceID, ItemID: fixtureID("blessed_bones"), Slot: 1, ClickType: 1}
	if !hub.EmitItemAction(ev) {
		t.Fatal("Break-down not claimed through the hub")
	}
	if got := amountOf(p4, fixtureID("blessed_bone_shard")); got != 4 {
		t.Errorf("shards after hub Break-down = %d, want 4", got)
	}
	// Chisel-on-bone through the hub breaks one; the plain
	// dagannoth bones (same display name) fall through.
	p5, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_dagannoth_bones")}, playerOpts{})
	use := &plugins.PluginItemOnItemEvent{Player: p5, UsedItemID: fixtureID("chisel"), UsedWithItemID: fixtureID("blessed_dagannoth_bones")}
	if !hub.EmitItemOnItem(use) {
		t.Fatal("chisel-on-blessed-dagannoth not claimed")
	}
	if got := amountOf(p5, fixtureID("blessed_bone_shard")); got != 100 {
		t.Errorf("shards = %d, want 100", got)
	}
	p6, _ := env.playerWith([]slotItem{item("chisel"), item("dagannoth_king_bones")}, playerOpts{})
	plain := &plugins.PluginItemOnItemEvent{Player: p6, UsedItemID: fixtureID("chisel"), UsedWithItemID: fixtureID("dagannoth_king_bones")}
	if hub.EmitItemOnItem(plain) {
		t.Error("chisel-on-plain-dagannoth claimed, want fall-through")
	}
}

// ---- altar (TS tests 3-5) ----

func TestBlessAllAtOnce(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{
		item("jug_wine"), item("jug_wine"), item("jug_sunfire_wine"),
		item("bones"), item("dragon_bones"), item("wolf_bones"), item("dragon_bones_superior"),
	}, playerOpts{prayer: 69})
	noted := fixtureID("dragon_bones_noted")
	p.Inventory().SetItem(10, game.NewItem(noted, 5))
	if !env.r.bless(blessEvent(p)) {
		t.Fatal("bless = false, want claimed")
	}
	want := []string{"jug_wine_blessed", "jug_wine_blessed", "jug_sunfire_wine_blessed", "blessed_bones", "blessed_dragon_bones", "wolf_bones", "dragon_bones_superior"}
	for slot, name := range want {
		if got := slotID(p, slot); got != fixtureID(name) {
			t.Errorf("slot %d = %d, want %s (%d)", slot, got, name, fixtureID(name))
		}
	}
	if got := slotID(p, 10); got != noted {
		t.Errorf("noted slot = %d, want untouched %d", got, noted)
	}
	equalStrings(t, "messages", sess.messages, []string{"You bless 3 jugs of wine on the altar.", "You bless 2 bones on the altar."})
	if p.Animation() == nil || p.Animation().ID != env.r.tables.SeqBless {
		t.Errorf("animation = %v, want %d", p.Animation(), env.r.tables.SeqBless)
	}
	equalInts(t, "sounds", sess.sounds, []int{2674})
	if xp := xpOf(p, game.SkillPrayer); xp != 0 {
		t.Errorf("prayer XP = %d, want 0 (no experience for blessing)", xp)
	}
}

func TestBlessAlanAndBreakdown(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.playerWith([]slotItem{item("alan_bones"), item("chisel")}, playerOpts{})
	env.r.bless(blessEvent(p))
	if got := slotID(p, 0); got != fixtureID("blessed_alan_bones") {
		t.Fatalf("alan slot = %d, want blessed_alan_bones", got)
	}
	env.cycle++
	if !env.r.breakDown(&plugins.PluginItemActionEvent{Player: p, ItemID: fixtureID("blessed_alan_bones"), Slot: 0, ClickType: 1}) {
		t.Fatal("breakDown = false")
	}
	if got := amountOf(p, fixtureID("blessed_alan_bones")); got != 0 {
		t.Errorf("blessed alan = %d, want 0", got)
	}
	if got := amountOf(p, fixtureID("blessed_bone_shard")); got != 5 {
		t.Errorf("shards = %d, want 5", got)
	}
	if xp := xpOf(p, game.SkillCrafting); xp != 5 {
		t.Errorf("crafting XP = %d, want 5", xp)
	}
}

func TestBlessRefusals(t *testing.T) {
	env := newTestEnv(t)
	nothing, sess := env.playerWith([]slotItem{item("wolf_bones"), item("bones_burnt")}, playerOpts{})
	env.r.bless(blessEvent(nothing))
	equalStrings(t, "nothing box", sess.boxText(), []string{"You don't have anything suitable to bless on this altar. You'll either<br>need to bring bones or wines to bless."})
	equalStrings(t, "nothing logged", sess.logged(), []string{"You don't have anything suitable to bless on this altar. You'll either need to bring bones or wines to bless."})
	if nothing.Animation() != nil && nothing.Animation().ID == env.r.tables.SeqBless {
		t.Error("bless animation played on refusal")
	}

	low, lowSess := env.playerWith([]slotItem{item("bones")}, playerOpts{prayer: 29})
	env.r.bless(blessEvent(low))
	if got := slotID(low, 0); got != fixtureID("bones") {
		t.Errorf("low slot = %d, want bones untouched", got)
	}
	equalStrings(t, "low box", lowSess.boxText(), []string{"You need a Prayer level of 30 to bless anything on this altar."})

	superior, supSess := env.playerWith([]slotItem{item("dragon_bones_superior")}, playerOpts{prayer: 69})
	env.r.bless(blessEvent(superior))
	if got := slotID(superior, 0); got != fixtureID("dragon_bones_superior") {
		t.Errorf("superior slot = %d, want untouched", got)
	}
	if boxes := supSess.boxText(); len(boxes) != 1 || !strings.Contains(boxes[0], "70") {
		t.Errorf("superior box = %q, want the 70 line", boxes)
	}
	able, _ := env.playerWith([]slotItem{item("dragon_bones_superior")}, playerOpts{prayer: 70})
	env.r.bless(blessEvent(able))
	if got := slotID(able, 0); got != fixtureID("blessed_dragon_bones_superior") {
		t.Errorf("able slot = %d, want blessed superior", got)
	}
}

// ---- break-down loop (TS tests 6-8) ----

func TestChiselLoopCadence(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{item("chisel"), item("blessed_bones"), item("blessed_dagannoth_bones"), item("blessed_bones")}, playerOpts{})
	use := &plugins.PluginItemOnItemEvent{Player: p, UsedItemID: fixtureID("chisel"), UsedWithItemID: fixtureID("blessed_bones")}
	if !env.r.chiselOnBone(use) {
		t.Fatal("chiselOnBone = false")
	}
	shard := fixtureID("blessed_bone_shard")
	if got := amountOf(p, shard); got != 4 {
		t.Fatalf("shards = %d, want 4", got)
	}
	if p.Animation() == nil || p.Animation().ID != env.r.tables.SeqBreakdown {
		t.Errorf("animation = %v, want breakdown seq", p.Animation())
	}
	env.runTicks(3)
	if got := amountOf(p, shard); got != 4 {
		t.Errorf("shards after 3 ticks = %d, want 4", got)
	}
	env.runTicks(1)
	if got := amountOf(p, shard); got != 8 {
		t.Errorf("shards after 4 ticks = %d, want 8", got)
	}
	env.runTicks(8)
	if got := amountOf(p, fixtureID("blessed_bones")); got != 0 {
		t.Errorf("blessed bones = %d, want 0", got)
	}
	if got := amountOf(p, fixtureID("blessed_dagannoth_bones")); got != 1 {
		t.Errorf("dagannoth = %d, want 1 (only that kind)", got)
	}
	if xp := xpOf(p, game.SkillCrafting); xp != 10 {
		t.Errorf("crafting XP = %d, want 10 (5 each)", xp)
	}
	equalInts(t, "sounds", sess.sounds, []int{2586, 2586})
	if env.r.breakSessions[p] != nil {
		t.Error("break session still running, want stopped")
	}

	// Break-down, and the already-blessed items.
	statuette, _ := env.playerWith([]slotItem{item("chisel"), item("varlamore_bone_statuette02"), item("sun_kissed_bone")}, playerOpts{})
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: statuette, ItemID: fixtureID("varlamore_bone_statuette02"), ClickType: 1})
	env.cycle++ // the next click, a tick later: one break-down a tick
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: statuette, ItemID: fixtureID("sun_kissed_bone"), ClickType: 1})
	if got := amountOf(statuette, shard); got != 170 {
		t.Errorf("statuette+sun-kissed shards = %d, want 170", got)
	}
}

func TestOneBreakPerTick(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_bones"), item("blessed_bones"), item("blessed_bones")}, playerOpts{})
	env.cycle++
	for i := 0; i < 3; i++ {
		env.r.chiselOnBone(&plugins.PluginItemOnItemEvent{Player: p, UsedItemID: fixtureID("chisel"), UsedWithItemID: fixtureID("blessed_bones")})
	}
	if got := amountOf(p, fixtureID("blessed_bone_shard")); got != 4 {
		t.Errorf("shards = %d, want 4 (one bone's)", got)
	}
	if got := amountOf(p, fixtureID("blessed_bones")); got != 2 {
		t.Errorf("bones = %d, want 2", got)
	}
}

func TestBreakdownRefusalsAndFallthrough(t *testing.T) {
	env := newTestEnv(t)
	noChisel, sess := env.playerWith([]slotItem{item("blessed_bones")}, playerOpts{})
	if !env.r.breakDown(&plugins.PluginItemActionEvent{Player: noChisel, ItemID: fixtureID("blessed_bones"), ClickType: 1}) {
		t.Error("no-chisel breakDown = false, want claimed refusal")
	}
	if got := amountOf(noChisel, fixtureID("blessed_bones")); got != 1 {
		t.Errorf("bones = %d, want 1", got)
	}
	equalStrings(t, "no-chisel message", sess.messages, []string{"You need a chisel to break down the bones."})

	low, lowSess := env.playerWith([]slotItem{item("chisel"), item("blessed_dragon_bones_superior")}, playerOpts{prayer: 69})
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: low, ItemID: fixtureID("blessed_dragon_bones_superior"), ClickType: 1})
	if got := amountOf(low, fixtureID("blessed_bone_shard")); got != 0 {
		t.Errorf("shards = %d, want 0", got)
	}
	equalStrings(t, "low message", lowSess.messages, []string{"You need a Prayer level of 70 to break down these bones."})

	// Chisel precedes level: no chisel at 69 still says chisel.
	both, bothSess := env.playerWith([]slotItem{item("blessed_dragon_bones_superior")}, playerOpts{prayer: 69})
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: both, ItemID: fixtureID("blessed_dragon_bones_superior"), ClickType: 1})
	equalStrings(t, "chisel-first message", bothSess.messages, []string{"You need a chisel to break down the bones."})

	// Plain dagannoth bones share the blessed name: not ours.
	plain, _ := env.playerWith([]slotItem{item("chisel"), item("dagannoth_king_bones")}, playerOpts{})
	if env.r.chiselOnBone(&plugins.PluginItemOnItemEvent{Player: plain, UsedItemID: fixtureID("chisel"), UsedWithItemID: fixtureID("dagannoth_king_bones")}) {
		t.Error("plain dagannoth chisel use claimed, want fall-through")
	}
	// Unknown ids fall through.
	if env.r.startBreaking(plain, fixtureID("wolf_bones")) {
		t.Error("wolf bones startBreaking = true, want false")
	}
}

// ---- bowl fill & sacrifice (TS tests 10-13) ----

func TestFillFirstJugAndSacrificeAtPlus4(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{
		item("jug_wine"), item("jug_sunfire_wine_blessed"), item("jug_wine_blessed"), stack("blessed_bone_shard", 150),
	}, playerOpts{})
	if !env.r.fill(bowlEvent(p, "Fill")) {
		t.Fatal("fill = false")
	}
	if got := slotID(p, 1); got != fixtureID("jug_empty") {
		t.Errorf("slot 1 = %d, want jug_empty (first blessed jug poured)", got)
	}
	if got := slotID(p, 2); got != fixtureID("jug_wine_blessed") {
		t.Errorf("slot 2 = %d, want jug_wine_blessed untouched", got)
	}
	if got := charge(p); got != 400 {
		t.Errorf("charge = %d, want 400", got)
	}
	if sess.varbits[env.r.tables.ChargeVarbit] != 400 || sess.varbits[env.r.tables.WineTypeVarbit] != 1 {
		t.Errorf("varbits = %v, want charge 400 type 1", sess.varbits)
	}
	equalStrings(t, "fill box", sess.boxText(), []string{"You pour some blessed sunfire wine into the libation<br>bowl."})
	equalInts(t, "fill box items", sess.boxItems, []int{fixtureID("jug_sunfire_wine_blessed")})
	if p.Animation() == nil || p.Animation().ID != env.r.tables.SeqFill {
		t.Errorf("animation = %v, want fill seq", p.Animation())
	}
	equalInts(t, "sounds", sess.sounds, []int{2401})
	shard := fixtureID("blessed_bone_shard")
	env.runTicks(3)
	if got := amountOf(p, shard); got != 150 {
		t.Errorf("shards after 3 ticks = %d, want 150", got)
	}
	env.runTicks(1)
	if got := amountOf(p, shard); got != 50 {
		t.Errorf("shards after 4 ticks = %d, want 50", got)
	}
	if got := charge(p); got != 300 {
		t.Errorf("charge = %d, want 300", got)
	}
	if len(sess.closed) != 1 || sess.closed[0] != fillBoxOwner {
		t.Errorf("closed = %v, want the fill box owner", sess.closed)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 600 {
		t.Errorf("prayer XP = %d, want 600 (6 a shard sunfire)", xp)
	}

	none, noneSess := env.playerWith([]slotItem{item("jug_wine")}, playerOpts{})
	env.r.fill(bowlEvent(none, "Fill"))
	equalStrings(t, "no-wine box", noneSess.boxText(), []string{"You don't have any blessed wine to fill the libation bowl with."})
	if got := charge(none); got != 0 {
		t.Errorf("charge = %d, want 0", got)
	}
}

func TestSacrificeRefillOutOfWine(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{stack("blessed_bone_shard", 950), item("jug_wine_blessed")},
		playerOpts{points: 50, pointsSet: true, attributes: map[string]int{ChargeAttribute: 200}})
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	shard := fixtureID("blessed_bone_shard")
	if got := amountOf(p, shard); got != 850 {
		t.Fatalf("shards = %d, want 850", got)
	}
	if got := charge(p); got != 100 {
		t.Errorf("charge = %d, want 100", got)
	}
	if got := prayerPoints(p); got != 48 {
		t.Errorf("points = %d, want 48", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 500 {
		t.Errorf("XP = %d, want 500", xp)
	}
	if p.Animation() == nil || p.Animation().ID != env.r.tables.SeqSacrifice {
		t.Errorf("animation = %v, want sacrifice seq", p.Animation())
	}
	equalInts(t, "sounds", sess.sounds, []int{958})

	// Another click on the same tick does nothing more; on
	// the next tick it sacrifices at once and refills.
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	if got := amountOf(p, shard); got != 850 {
		t.Errorf("shards after same-tick click = %d, want 850", got)
	}
	env.cycle++
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	if got := amountOf(p, shard); got != 750 {
		t.Errorf("shards = %d, want 750", got)
	}
	if got := charge(p); got != 400 {
		t.Errorf("charge = %d, want 400 (refilled same tick)", got)
	}
	if got := slotID(p, 1); got != fixtureID("jug_empty") {
		t.Errorf("jug slot = %d, want jug_empty", got)
	}
	equalStrings(t, "refill spam", sess.spam(), []string{"You pour some more blessed wine into the libation bowl."})
	equalInts(t, "sounds", sess.sounds, []int{958, 958, 2401})

	// Left alone: every 4 ticks, then the second jug runs out.
	env.runTicks(16)
	if got := amountOf(p, shard); got != 350 {
		t.Errorf("shards = %d, want 350", got)
	}
	if got := charge(p); got != 0 {
		t.Errorf("charge = %d, want 0", got)
	}
	equalStrings(t, "out-of-wine box", sess.boxText(), []string{"You don't have enough blessed wine to sacrifice any more shards<br>into the libation bowl."})
	env.runTicks(8)
	if got := amountOf(p, shard); got != 350 {
		t.Errorf("shards after stop = %d, want 350", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 3000 {
		t.Errorf("XP = %d, want 3000 (6 sacrifices of 500)", xp)
	}
}

func TestBowlRefusalsStartVsContinue(t *testing.T) {
	env := newTestEnv(t)
	filled := map[string]int{ChargeAttribute: 400}
	noShards, sess := env.playerWith(nil, playerOpts{attributes: filled})
	env.r.sacrificeOption(bowlEvent(noShards, "Sacrifice"))
	equalStrings(t, "no-shards box", sess.boxText(), []string{"You don't have any blessed bone shards to sacrifice into the libation<br>bowl."})

	noPrayer, sess2 := env.playerWith([]slotItem{stack("blessed_bone_shard", 10)}, playerOpts{points: 1, pointsSet: true, attributes: filled})
	env.r.sacrificeOption(bowlEvent(noPrayer, "Sacrifice"))
	equalStrings(t, "no-prayer box", sess2.boxText(), []string{"You need at least two prayer points to sacrifice blessed bone shards<br>into the libation bowl."})
	if got := amountOf(noPrayer, fixtureID("blessed_bone_shard")); got != 10 {
		t.Errorf("shards = %d, want 10", got)
	}

	// Shards are checked before points: neither → noShards.
	neither, sessN := env.playerWith(nil, playerOpts{points: 0, pointsSet: true, attributes: filled})
	env.r.sacrificeOption(bowlEvent(neither, "Sacrifice"))
	equalStrings(t, "neither box", sessN.boxText(), []string{"You don't have any blessed bone shards to sacrifice into the libation<br>bowl."})

	running, sess3 := env.playerWith([]slotItem{stack("blessed_bone_shard", 500)}, playerOpts{points: 3, pointsSet: true, attributes: filled})
	env.r.sacrificeOption(bowlEvent(running, "Sacrifice"))
	if got := prayerPoints(running); got != 1 {
		t.Errorf("points = %d, want 1", got)
	}
	equalStrings(t, "continue box", sess3.boxText(), []string{"You need at least two prayer points to continue sacrificing blessed<br>bone shards into the libation bowl."})
	env.runTicks(8)
	if got := amountOf(running, fixtureID("blessed_bone_shard")); got != 400 {
		t.Errorf("shards = %d, want 400 (stopped)", got)
	}

	low, sess4 := env.playerWith([]slotItem{stack("blessed_bone_shard", 10)}, playerOpts{prayer: 29, attributes: filled})
	env.r.sacrificeOption(bowlEvent(low, "Sacrifice"))
	if got := amountOf(low, fixtureID("blessed_bone_shard")); got != 10 {
		t.Errorf("shards = %d, want 10", got)
	}
	equalStrings(t, "low message", sess4.messages, []string{"You need a Prayer level of 30 to sacrifice at the libation bowl."})

	// Fill with a refusal pending: the bowl stays filled
	// silently, no loop, no box 4 ticks later.
	silent, sess5 := env.playerWith([]slotItem{item("jug_wine_blessed")}, playerOpts{})
	env.r.fill(bowlEvent(silent, "Fill"))
	if got := charge(silent); got != 400 {
		t.Errorf("charge = %d, want 400", got)
	}
	env.runTicks(8)
	if boxes := sess5.boxText(); len(boxes) != 1 {
		t.Errorf("boxes = %q, want only the fill box", boxes)
	}
	if env.r.bowlSessions[silent] != nil {
		t.Error("bowl session running after refused fill, want none")
	}
}

func TestZealotPerShardSave(t *testing.T) {
	env := newTestEnv(t)
	rolls := make([]float64, 100)
	for i := range rolls {
		if i < 10 {
			rolls[i] = 0.01
		} else {
			rolls[i] = 0.99
		}
	}
	env.r.randFloat = func() float64 {
		roll := rolls[0]
		rolls = rolls[1:]
		return roll
	}
	p, _ := env.playerWith([]slotItem{stack("blessed_bone_shard", 100)}, playerOpts{
		worn:       []string{"shades_prayer_helm", "shades_prayer_top", "shades_prayer_bottom", "shades_prayer_boots"},
		attributes: map[string]int{ChargeAttribute: 400},
	})
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	if got := amountOf(p, fixtureID("blessed_bone_shard")); got != 10 {
		t.Errorf("shards = %d, want 10 (10 saved)", got)
	}
	if got := charge(p); got != 300 {
		t.Errorf("charge = %d, want 300 (charges drop by full count)", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 500 {
		t.Errorf("XP = %d, want 500 (XP for every shard offered)", xp)
	}
	// No robes, no rolls.
	rolled := false
	env.r.randFloat = func() float64 { rolled = true; return 0 }
	bare, _ := env.playerWith(nil, playerOpts{})
	if got := env.r.savedShards(bare, 100); got != 0 || rolled {
		t.Errorf("savedShards without robes = %d rolled %v, want 0/false", got, rolled)
	}
}

// ---- soul shards (TS tests 14-16) ----

func TestSoulShardsFill(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{stack("league_soul_shard", 250)}, playerOpts{points: 1, pointsSet: true})
	env.r.fill(bowlEvent(p, "Fill"))
	soul := fixtureID("league_soul_shard")
	if got := amountOf(p, soul); got != 150 {
		t.Fatalf("soul shards = %d, want 150", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 550 {
		t.Errorf("XP = %d, want 550", xp)
	}
	if got := prayerPoints(p); got != 1 {
		t.Errorf("points = %d, want 1 (no Prayer points spent)", got)
	}
	if got := charge(p); got != 0 {
		t.Errorf("charge = %d, want 0 (no wine)", got)
	}
	if p.Animation() == nil || p.Animation().ID != env.r.tables.SeqSacrifice {
		t.Errorf("animation = %v, want sacrifice seq", p.Animation())
	}
	equalInts(t, "sounds", sess.sounds, []int{958})
	env.runTicks(4)
	if got := amountOf(p, soul); got != 50 {
		t.Errorf("soul = %d, want 50", got)
	}
	env.runTicks(4)
	if got := amountOf(p, soul); got != 0 {
		t.Errorf("soul = %d, want 0", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 1375 {
		t.Errorf("XP = %d, want 1375 (550+550+275)", xp)
	}
	equalStrings(t, "no-soul box", sess.boxText(), []string{"You don't have any soul shards to sacrifice into the libation bowl."})
	env.runTicks(8)
	if xp := xpOf(p, game.SkillPrayer); xp != 1375 {
		t.Errorf("XP after stop = %d, want 1375", xp)
	}
}

func TestSoulShardsOneKindPerLoop(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith([]slotItem{stack("blessed_bone_shard", 150), stack("league_soul_shard", 120)},
		playerOpts{points: 50, pointsSet: true, attributes: map[string]int{ChargeAttribute: 400}})
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	env.runTicks(8)
	if got := amountOf(p, fixtureID("blessed_bone_shard")); got != 0 {
		t.Errorf("blessed shards = %d, want 0", got)
	}
	if got := amountOf(p, fixtureID("league_soul_shard")); got != 120 {
		t.Errorf("soul shards = %d, want 120 (they wait)", got)
	}
	equalStrings(t, "box", sess.boxText(), []string{"You don't have any blessed bone shards to sacrifice into the libation<br>bowl."})
	if xp := xpOf(p, game.SkillPrayer); xp != 750 {
		t.Errorf("XP = %d, want 750 (500+250)", xp)
	}
	env.cycle++
	env.r.sacrificeOption(bowlEvent(p, "Sacrifice"))
	env.runTicks(8)
	if got := amountOf(p, fixtureID("league_soul_shard")); got != 0 {
		t.Errorf("soul = %d, want 0", got)
	}
	if got := charge(p); got != 250 {
		t.Errorf("charge = %d, want 250 (soul shards burn no wine)", got)
	}
	if got := prayerPoints(p); got != 46 {
		t.Errorf("points = %d, want 46 (nor Prayer points)", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 1410 {
		t.Errorf("XP = %d, want 1410 (750+550+110)", xp)
	}
	boxes := sess.boxText()
	if len(boxes) != 2 || boxes[1] != "You don't have any soul shards to sacrifice into the libation bowl." {
		t.Errorf("boxes = %q, want no-soul second", boxes)
	}
}

func TestSoulShardsUseOnBowl(t *testing.T) {
	env := newTestEnv(t)
	soul := env.r.tables.SoulShardID
	bowlLoc := env.r.tables.BowlLocIDs[0]
	use := func(p *game.Player, itemID, objectID int) bool {
		ev := &plugins.ItemOnObjectEvent{Player: p, Object: game.NewGameObject(objectID, p.Location(), 10, 0, nil), ObjectID: objectID, ItemID: itemID}
		env.r.useOnBowl(ev)
		return ev.Handled
	}
	low, sess := env.playerWith([]slotItem{stack("league_soul_shard", 100)}, playerOpts{prayer: 29})
	if !use(low, soul, bowlLoc) {
		t.Error("low use = unhandled, want handled (level gate refuses)")
	}
	equalStrings(t, "low message", sess.messages, []string{"You need a Prayer level of 30 to sacrifice at the libation bowl."})
	if got := amountOf(low, soul); got != 100 {
		t.Errorf("soul = %d, want 100", got)
	}
	p, _ := env.playerWith([]slotItem{stack("league_soul_shard", 100)}, playerOpts{prayer: 30})
	if use(p, env.r.tables.ShardID, bowlLoc) {
		t.Error("blessed shard use claimed, want pass-through")
	}
	if use(p, soul, 99999) {
		t.Error("soul use on wrong object claimed, want pass-through")
	}
	if !use(p, soul, bowlLoc) {
		t.Error("soul use = unhandled, want handled")
	}
	if got := amountOf(p, soul); got != 0 {
		t.Errorf("soul = %d, want 0", got)
	}
	if xp := xpOf(p, game.SkillPrayer); xp != 550 {
		t.Errorf("XP = %d, want 550", xp)
	}
}

// ---- Check, persistence, login (TS test 17) ----

func TestCheckPersistenceLogin(t *testing.T) {
	env := newTestEnv(t)
	p, sess := env.playerWith(nil, playerOpts{attributes: map[string]int{ChargeAttribute: 237, WineTypeAttribute: 1}})
	env.r.check(bowlEvent(p, "Check"))
	equalStrings(t, "check", sess.messages, []string{"The libation bowl has enough blessed sunfire wine left to sacrifice 237 more blessed bone shards."})
	env.r.login(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbits[env.r.tables.ChargeVarbit] != 237 || sess.varbits[env.r.tables.WineTypeVarbit] != 1 {
		t.Errorf("login varbits = %v, want 237/1", sess.varbits)
	}
	// Wine type alone also resends.
	typeOnly, sess2 := env.playerWith(nil, playerOpts{attributes: map[string]int{WineTypeAttribute: 1}})
	env.r.login(&plugins.PlayerLoginEvent{Player: typeOnly})
	if sess2.varbits[env.r.tables.WineTypeVarbit] != 1 {
		t.Errorf("type-only login varbits = %v, want type resent", sess2.varbits)
	}
	fresh, sess3 := env.playerWith(nil, playerOpts{})
	env.r.login(&plugins.PlayerLoginEvent{Player: fresh})
	if len(sess3.varbits) != 0 {
		t.Errorf("fresh login varbits = %v, want none (empty bowl)", sess3.varbits)
	}
	// Check is ungated and falls back to the first wine.
	lowCheck, sess4 := env.playerWith(nil, playerOpts{prayer: 1, attributes: map[string]int{ChargeAttribute: 5, WineTypeAttribute: 9}})
	env.r.check(bowlEvent(lowCheck, "Check"))
	equalStrings(t, "fallback check", sess4.messages, []string{"The libation bowl has enough blessed wine left to sacrifice 5 more blessed bone shards."})
}

// ---- loop guards: walk-stop, death, pause ----

func TestLoopWalkStopAndPause(t *testing.T) {
	env := newTestEnv(t)
	p, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_bones"), item("blessed_bones"), item("blessed_bones")}, playerOpts{})
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: p, ItemID: fixtureID("blessed_bones"), ClickType: 1})
	if p.GetSkill() == nil {
		t.Fatal("skill slot empty, want the break session")
	}
	// Walking stops the loop through the skill Cancel.
	p.Skills().StopSkillable()
	if env.r.breakSessions[p] != nil {
		t.Error("break session survived StopSkillable")
	}
	env.runTicks(8)
	if got := amountOf(p, fixtureID("blessed_bone_shard")); got != 4 {
		t.Errorf("shards = %d, want 4 (loop stopped)", got)
	}

	// The movement guard stops a loop whose player moved.
	p2, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_bones"), item("blessed_bones")}, playerOpts{})
	env.cycle++
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: p2, ItemID: fixtureID("blessed_bones"), ClickType: 1})
	p2.SetLocation(game.Location{X: 1458, Y: 3187, Z: 0})
	env.runTicks(4)
	if env.r.breakSessions[p2] != nil {
		t.Error("break session survived a walk")
	}
	if got := amountOf(p2, fixtureID("blessed_bone_shard")); got != 4 {
		t.Errorf("shards = %d, want 4", got)
	}

	// The level-up pause freezes the elapsed counter.
	p3, _ := env.playerWith([]slotItem{item("chisel"), item("blessed_bones"), item("blessed_bones")}, playerOpts{})
	env.cycle++
	env.r.breakDown(&plugins.PluginItemActionEvent{Player: p3, ItemID: fixtureID("blessed_bones"), ClickType: 1})
	var resume func()
	env.r.pauseBreaking(&skillactions.LevelUpPopupOpenedPayload{
		Player: p3,
		Skill:  game.SkillCrafting,
		Pause:  func(action any, resumeFn, cancelFn func()) { resume = resumeFn },
	})
	env.runTicks(8)
	if got := amountOf(p3, fixtureID("blessed_bone_shard")); got != 4 {
		t.Errorf("shards while paused = %d, want 4 (frozen)", got)
	}
	resume()
	env.runTicks(4)
	if got := amountOf(p3, fixtureID("blessed_bone_shard")); got != 8 {
		t.Errorf("shards after resume = %d, want 8", got)
	}
}
