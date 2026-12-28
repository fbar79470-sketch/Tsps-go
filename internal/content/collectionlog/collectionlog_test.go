package collectionlog

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

type fakeSession struct {
	varbits  map[int]int
	varps    map[int]int
	messages []string
	subs     [][3]int
	closed   []int
	scripts  []scriptCall
	flags    [][4]int
	inv      []invCall
	sounds   []int
	removals int
	open     map[int]bool
}

type scriptCall struct {
	id   int
	args []int
}

type invCall struct {
	id, capacity int
	slots        []protocol.ItemSlot
}

func newFakeSession() *fakeSession {
	return &fakeSession{
		varbits: map[int]int{}, varps: map[int]int{}, open: map[int]bool{},
	}
}
func (f *fakeSession) SendPacket([]byte)                        {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int)        {}
func (f *fakeSession) SendDestination(int, int)                 {}
func (f *fakeSession) SendVarp(id, value int)                   { f.varps[id] = value }
func (f *fakeSession) FlushTick(int64) error                    { return nil }
func (f *fakeSession) Close(int, string)                        {}
func (f *fakeSession) IsOpen() bool                             { return true }
func (f *fakeSession) SendGameMessage(text string)              { f.messages = append(f.messages, text) }
func (f *fakeSession) SendTypedGameMessage(int, string, string) {}
func (f *fakeSession) SendVarbit(id, value int)                 { f.varbits[id] = value }
func (f *fakeSession) GetVarbit(id int) int                     { return f.varbits[id] }
func (f *fakeSession) CloseInterface(group int) {
	f.closed = append(f.closed, group)
	f.open[group] = false
}
func (f *fakeSession) IsSubInterfaceOpen(group int) bool                    { return f.open[group] }
func (f *fakeSession) SendInterfaceRemoval()                                { f.removals++ }
func (f *fakeSession) SendSoundEffect(id, _, _, _ int)                      { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *fakeSession) SendSubInterface(target, group, typ int) {
	f.subs = append(f.subs, [3]int{target, group, typ})
	f.open[group] = true
}
func (f *fakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, [4]int{uid, from, to, flags})
}
func (f *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	call := scriptCall{id: id}
	for _, arg := range args {
		call.args = append(call.args, arg.IntValue())
	}
	f.scripts = append(f.scripts, call)
}
func (f *fakeSession) SendInventory(id, capacity int, slots []protocol.ItemSlot) {
	f.inv = append(f.inv, invCall{id, capacity, slots})
}

// testState builds a synthetic log: Bosses (Zulrah, Dagannoth
// Kings) and Other (Slayer); item 1002 is in two boss
// categories and Slayer, so it counts for Bosses only.
func testState() *state {
	bosses := &tab{structID: 471, index: 0, name: "Bosses", offset: 0, maxKey: 1,
		items: map[int]bool{1001: true, 1002: true, 1003: true}}
	other := &tab{structID: 475, index: 1, name: "Other", offset: 2, maxKey: 0,
		items: map[int]bool{1004: true}}
	zulrah := &category{key: 0, structID: 100, name: "Zulrah",
		items: []int{1001, 1002}, tab: bosses}
	dks := &category{key: 1, structID: 101, name: "Dagannoth Kings",
		items: []int{1003, 1002}, tab: bosses}
	slayer := &category{key: 0, structID: 200, name: "Slayer",
		items: []int{1002, 1004}, tab: other}
	bosses.categories = []*category{zulrah, dks}
	other.categories = []*category{slayer}
	d := &dataSet{
		tabs:               []*tab{bosses, other},
		categoriesByStruct: map[int]*category{100: zulrah, 101: dks, 200: slayer},
		categoriesByItem: map[int][]*category{
			1001: {zulrah}, 1002: {zulrah, dks, slayer},
			1003: {dks}, 1004: {slayer},
		},
		categoryTotal: 3, itemTotal: 4, maxCategorySize: 2,
	}
	names := map[int]string{
		1001: "Tanzanite fang", 1002: "Abyssal dagger",
		1003: "Dragon axe", 1004: "Slayer helmet",
	}
	return &state{
		data:         d,
		itemNameFunc: func(id int) string { return names[id] },
		npcNameFunc: func(id int) string {
			return map[int]string{2042: "Zulrah", 2265: "Dagannoth Rex"}[id]
		},
		notifyBits: [2]int{4, 7},
	}
}

func testPlayer() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3222, Y: 3218})
	fs := newFakeSession()
	p.Session = fs
	return p, fs
}

func TestObtainNewItemAnnouncesAndCounts(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	var emitted []string
	s.emitFunc = func(name string, payload any) { emitted = append(emitted, name) }
	var laterTicks []int
	s.laterFunc = func(ticks int, action func()) { laterTicks = append(laterTicks, ticks) }

	if !s.obtain(p, 1001, 1, false, false) {
		t.Fatal("first obtain not new")
	}
	if got := s.obtained(p, 1001); got != 1 {
		t.Fatalf("obtained = %d", got)
	}
	if fs.varps[varpUnsynced] != 1 {
		t.Fatalf("unsynced = %d", fs.varps[varpUnsynced])
	}
	if len(fs.messages) != 1 ||
		!strings.Contains(fs.messages[0], "Tanzanite fang") {
		t.Fatalf("messages = %v", fs.messages)
	}
	if len(fs.sounds) != 1 || fs.sounds[0] != newItemSoundID {
		t.Fatalf("sounds = %v", fs.sounds)
	}
	want := []string{"collection-log:slot-filled", "notification:show",
		"collection-log:new-item", "persistence:save"}
	if strings.Join(emitted, ",") != strings.Join(want, ",") {
		t.Fatalf("emitted = %v", emitted)
	}
	if len(laterTicks) != 1 || laterTicks[0] != countsDelay {
		t.Fatalf("later = %v", laterTicks)
	}
	if recent := s.recent(p); len(recent) != 1 || recent[0][0] != 1001 {
		t.Fatalf("recent = %v", recent)
	}

	// Again: counts up, no announcement, not new.
	if s.obtain(p, 1001, 2, false, false) {
		t.Fatal("second obtain reported new")
	}
	if got := s.obtained(p, 1001); got != 3 {
		t.Fatalf("obtained = %d", got)
	}
	if len(fs.messages) != 1 {
		t.Fatalf("messages after repeat = %v", fs.messages)
	}
	// Unlogged and non-positive amounts log nothing.
	if s.obtain(p, 9999, 1, false, false) || s.obtain(p, 1002, 0, false, false) {
		t.Fatal("unlogged/zero obtain reported new")
	}
	if s.obtained(p, 1002) != 0 {
		t.Fatal("zero amount logged")
	}
}

func TestObtainEnsureAndSilent(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	var emitted []string
	s.emitFunc = func(name string, payload any) { emitted = append(emitted, name) }
	s.laterFunc = func(int, func()) {}

	if !s.obtain(p, 1002, 5, true, false) {
		t.Fatal("ensure obtain not new")
	}
	if got := s.obtained(p, 1002); got != 1 {
		t.Fatalf("ensure obtained = %d, want 1", got)
	}
	// Ensure is announced (not silent) but is not a new-item.
	for _, name := range emitted {
		if name == "collection-log:new-item" {
			t.Fatal("ensure emitted new-item")
		}
	}
	if len(fs.messages) != 1 {
		t.Fatalf("ensure messages = %v", fs.messages)
	}
	if s.obtain(p, 1002, 5, true, false) {
		t.Fatal("ensure repeat reported new")
	}
	if got := s.obtained(p, 1002); got != 1 {
		t.Fatalf("ensure repeat obtained = %d", got)
	}

	emitted = nil
	if !s.obtain(p, 1003, 1, false, true) {
		t.Fatal("silent obtain not new")
	}
	if len(fs.messages) != 1 || len(fs.sounds) != 1 {
		t.Fatalf("silent announced: %v %v", fs.messages, fs.sounds)
	}
	// Slot-filled still fires; new-item does not.
	if strings.Join(emitted, ",") !=
		"collection-log:slot-filled,persistence:save" {
		t.Fatalf("silent emitted = %v", emitted)
	}
}

func TestNotifySettingGatesAnnouncement(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.laterFunc = func(int, func()) {}
	s.setNotifySetting(p, notifyChat) // chat only
	s.obtain(p, 1001, 1, false, false)
	if len(fs.messages) != 1 || len(fs.sounds) != 0 {
		t.Fatalf("chat-only: %v %v", fs.messages, fs.sounds)
	}
	s.setNotifySetting(p, 0)
	s.obtain(p, 1002, 1, false, false)
	if len(fs.messages) != 1 {
		t.Fatalf("off still messaged: %v", fs.messages)
	}
	s.setNotifySetting(p, 99)
	if got := s.notifySetting(p); got != 7 {
		t.Fatalf("clamped setting = %d", got)
	}
	p.SetAttribute(notifyAttribute, "bogus")
	if got := s.notifySetting(p); got != notifyDefault {
		t.Fatalf("bogus setting = %d", got)
	}
}

func TestCountsAndUniqueAcrossTabs(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.laterFunc = func(int, func()) {}
	s.obtain(p, 1002, 1, false, true) // Bosses + Slayer item
	s.obtain(p, 1004, 1, false, true) // Other only
	if got := s.uniqueCount(p, nil); got != 2 {
		t.Fatalf("unique = %d", got)
	}
	s.sendCounts(p, false)
	if fs.varps[varpCount] != 2 || fs.varps[varpCountMax] != 4 ||
		fs.varps[varpHighscores] != 2 {
		t.Fatalf("count varps = %v", fs.varps)
	}
	if fs.varps[varpTabCount[0]] != 1 || fs.varps[varpTabMax[0]] != 3 ||
		fs.varps[varpTabCount[1]] != 1 || fs.varps[varpTabMax[1]] != 1 {
		t.Fatalf("tab varps = %v", fs.varps)
	}
}

func TestRestoreLoginSendsOnlySet(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.restore(p)
	if _, sent := fs.varps[varpCount]; sent {
		t.Fatal("zero count sent on login")
	}
	if fs.varps[varpCountMax] != 4 || fs.varps[varpTabMax[0]] != 3 {
		t.Fatalf("maxes = %v", fs.varps)
	}
	if fs.varps[varpRecentItem] != emptyRecent {
		t.Fatalf("recent empty = %d", fs.varps[varpRecentItem])
	}
	if fs.varbits[notifyVarbit] != notifyDefault {
		t.Fatalf("notify varbit = %d", fs.varbits[notifyVarbit])
	}
}

func TestObtainEventShapes(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	s.laterFunc = func(int, func()) {}

	// Map, amount absent defaults to 1, added answered.
	m := map[string]any{"player": p, "itemId": 1001}
	s.onObtain(m)
	if m["added"] != true || s.obtained(p, 1001) != 1 {
		t.Fatalf("map obtain: %v obtained %d", m, s.obtained(p, 1001))
	}
	// Map, amount 0 is a real 0.
	m = map[string]any{"player": p, "itemId": 1002, "amount": 0}
	s.onObtain(m)
	if m["added"] != false || s.obtained(p, 1002) != 0 {
		t.Fatalf("zero obtain: %v", m)
	}
	// Category guard: wrong category refuses, added unset.
	m = map[string]any{"player": p, "itemId": 1001, "category": "Slayer"}
	s.onObtain(m)
	if _, set := m["added"]; set {
		t.Fatalf("guard set added: %v", m)
	}
	m = map[string]any{"player": p, "itemId": 1001, "amount": 2,
		"category": "Zulrah", "silent": true}
	s.onObtain(m)
	if m["added"] != false || s.obtained(p, 1001) != 3 {
		t.Fatalf("guarded obtain: %v obtained %d", m, s.obtained(p, 1001))
	}
	// Struct payload (agility/sailing/pest-control shape).
	type obtainEvent struct {
		Player *game.Player
		ItemID int
		Amount int
		Ensure bool
		Added  bool
	}
	ev := &obtainEvent{Player: p, ItemID: 1003, Amount: 1, Ensure: true}
	s.onObtain(ev)
	if !ev.Added || s.obtained(p, 1003) != 1 {
		t.Fatalf("struct obtain: %+v", ev)
	}
}

func TestQueries(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	s.laterFunc = func(int, func()) {}
	s.obtain(p, 1001, 3, false, true)
	s.obtain(p, 1004, 1, false, true)

	m := map[string]any{"player": p}
	s.slotsQuery(m)
	if m["count"] != 2 {
		t.Fatalf("slots total = %v", m)
	}
	m = map[string]any{"player": p, "category": "zulrah"}
	s.slotsQuery(m)
	if m["count"] != 1 {
		t.Fatalf("slots category = %v", m)
	}
	m = map[string]any{"player": p, "category": "Nope"}
	s.slotsQuery(m)
	if _, set := m["count"]; set {
		t.Fatalf("slots unknown set count: %v", m)
	}
	m = map[string]any{"player": p, "itemId": 1001}
	s.obtainedQuery(m)
	if m["count"] != 3 {
		t.Fatalf("obtained = %v", m)
	}
	m = map[string]any{"player": p, "itemId": 9999}
	s.obtainedQuery(m)
	if _, set := m["count"]; set {
		t.Fatalf("obtained unlogged set count: %v", m)
	}
	m = map[string]any{"itemId": 1002}
	s.isLoggedItem(m)
	if m["logged"] != true {
		t.Fatalf("is-item = %v", m)
	}
	m = map[string]any{"itemId": 9999}
	s.isLoggedItem(m)
	if m["logged"] != false {
		t.Fatalf("is-item unlogged = %v", m)
	}
}

func TestCountAndCategoryCountAnswer(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.onCount(map[string]any{"player": p, "category": "Zulrah"})
	s.onCount(map[string]any{"player": p, "category": "zulrah", "amount": 2})
	zulrah := s.load().categoriesNamed("Zulrah")[0]
	if got := s.categoryCounts(p, zulrah); got != [3]int{3, 0, 0} {
		t.Fatalf("category counts = %v", got)
	}
	// A plugin keeping the count answers instead, with extras.
	s.emitFunc = func(name string, payload any) {
		if name == "collection-log:category-count" {
			m := payload.(map[string]any)
			if m["category"] != "Zulrah" || m["struct"] != 100 {
				t.Errorf("category-count request = %v", m)
			}
			m["count"] = 42
			m["extraCounts"] = []int{7, 8}
		}
	}
	if got := s.categoryCounts(p, zulrah); got != [3]int{42, 7, 8} {
		t.Fatalf("answered counts = %v", got)
	}
	s.sendCategoryCounts(p, zulrah)
	if fs.varps[2048] != 42 || fs.varps[2941] != 7 || fs.varps[2942] != 8 {
		t.Fatalf("count varps = %v", fs.varps)
	}
}

type rollDrop struct{ ItemID, Amount int }
type rollEvent struct {
	Killer *game.Player
	NpcID  int
	Drops  []rollDrop
}

func TestLootRollTalliesAndLogsAfterEdit(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	var deferred []func()
	s.laterFunc = func(ticks int, action func()) {
		if ticks == 0 {
			deferred = append(deferred, action)
		}
	}
	ev := &rollEvent{Killer: p, NpcID: 2265,
		Drops: []rollDrop{{ItemID: 9999, Amount: 1}}}
	s.onLoot(ev)
	// A later handler edits the roll before the read.
	ev.Drops = []rollDrop{{ItemID: 1003, Amount: 1}, {ItemID: 1002, Amount: 2}}
	if s.obtained(p, 1003) != 0 {
		t.Fatal("loot read before handlers finished")
	}
	for _, action := range deferred {
		action()
	}
	if s.obtained(p, 1003) != 1 || s.obtained(p, 1002) != 2 {
		t.Fatalf("loot obtained 1003=%d 1002=%d",
			s.obtained(p, 1003), s.obtained(p, 1002))
	}
	// Dagannoth Rex tallies Dagannoth Kings.
	dks := s.load().categoriesNamed("Dagannoth Kings")[0]
	if got := s.counts(p)[dks.structID]; got != 1 {
		t.Fatalf("dks count = %d", got)
	}

	// countKill: false logs without tallying (map form).
	s.onLoot(map[string]any{
		"player": p, "npcName": "Zulrah", "countKill": false,
		"drops": []map[string]any{{"itemId": 1001}},
	})
	for _, action := range deferred[1:] {
		action()
	}
	if s.obtained(p, 1001) != 1 {
		t.Fatalf("pet re-roll obtained = %d", s.obtained(p, 1001))
	}
	zulrah := s.load().categoriesNamed("Zulrah")[0]
	if got := s.counts(p)[zulrah.structID]; got != 0 {
		t.Fatalf("zulrah count = %d, want no tally", got)
	}
}

func TestRewardShopPurchase(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	s.laterFunc = func(int, func()) {}
	type purchase struct {
		Player        *game.Player
		ShopName      string
		ItemID        int
		Amount        int
		OriginalStock bool
	}
	s.onPurchase(&purchase{p, "Mahogany Homes Reward Shop", 1004, 1, true})
	if s.obtained(p, 1004) != 1 {
		t.Fatal("reward shop purchase not logged")
	}
	s.onPurchase(&purchase{p, "Mahogany Homes Reward Shop", 1003, 1, false})
	s.onPurchase(&purchase{p, "Varrock General Store", 1003, 1, true})
	if s.obtained(p, 1003) != 0 {
		t.Fatal("non-original/non-reward purchase logged")
	}
}

func TestSettingClickedAndVarpTransmit(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	cycle := int64(100)
	s.cycleFunc = func() int64 { return cycle }

	// Row 85 toggles chat off (default 3 -> 2).
	m := map[string]any{"player": p, "settingId": 85, "handled": false}
	s.handleSettingClicked(m)
	if m["handled"] != true || s.notifySetting(p) != 2 {
		t.Fatalf("row 85: %v setting %d", m, s.notifySetting(p))
	}
	// The client transmits the whole varp first (bits at 4..6
	// = 1, chat only), then the row click arrives: no
	// double toggle.
	s.handleVarpTransmit(map[string]any{
		"player": p, "varpId": notifyVarp, "value": 1 << 4, "handled": false,
	})
	if s.notifySetting(p) != 1 || fs.varps[notifyVarp] != 1<<4 {
		t.Fatalf("transmit: setting %d varp %d",
			s.notifySetting(p), fs.varps[notifyVarp])
	}
	m = map[string]any{"player": p, "settingId": 171, "handled": false}
	s.handleSettingClicked(m)
	if m["handled"] != true || s.notifySetting(p) != 1 {
		t.Fatalf("transmitted click double-toggled: setting %d",
			s.notifySetting(p))
	}
	// A stale transmission no longer suppresses the toggle.
	s.handleVarpTransmit(map[string]any{
		"player": p, "varpId": notifyVarp, "value": 1 << 4, "handled": false,
	})
	cycle += 5
	m = map[string]any{"player": p, "settingId": 171, "handled": false}
	s.handleSettingClicked(m)
	if s.notifySetting(p) != 3 {
		t.Fatalf("stale transmit: setting %d", s.notifySetting(p))
	}
	// Other rows/varps are not ours.
	m = map[string]any{"player": p, "settingId": 86, "handled": false}
	s.handleSettingClicked(m)
	if m["handled"] != false {
		t.Fatal("row 86 handled")
	}
}

func TestOpenDrawAndClicks(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.laterFunc = func(int, func()) {}
	s.obtain(p, 1002, 4, false, true)

	s.open(p, "Dagannoth Kings")
	if fs.removals != 1 {
		t.Fatalf("removals = %d", fs.removals)
	}
	if len(fs.subs) != 1 || fs.subs[0] != [3]int{floaterUID, groupCollection, overlayType} {
		t.Fatalf("subs = %v", fs.subs)
	}
	if fs.varbits[lastTabVarbit] != 0 || fs.varbits[lastCategoryVarbit] != 1 {
		t.Fatalf("last varbits = %v", fs.varbits)
	}
	if len(fs.inv) != 1 || fs.inv[0].id != collectionTransmit ||
		fs.inv[0].capacity != 2 {
		t.Fatalf("transmit = %+v", fs.inv)
	}
	// Obtained items packed from slot 0 in category order:
	// 1003 unobtained, 1002 obtained x4.
	slots := fs.inv[0].slots
	if slots[0].ItemID != 1002 || slots[0].Quantity != 4 ||
		slots[1].ItemID != -1 || slots[1].Quantity != 0 {
		t.Fatalf("slots = %+v", slots)
	}
	draw := fs.scripts[len(fs.scripts)-1]
	if draw.id != scriptDraw || draw.args[0] != 0 || draw.args[5] != 471 ||
		draw.args[6] != 1 {
		t.Fatalf("draw = %+v", draw)
	}

	// Tab button 5 (Other) selects its first category.
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, 5),
	}) {
		t.Fatal("tab click unhandled")
	}
	if fs.varbits[lastTabVarbit] != 1 || fs.varbits[lastCategoryVarbit] != 0 {
		t.Fatalf("tab varbits = %v", fs.varbits)
	}
	// Category row on the Bosses background (child 11, slot 0).
	s.selectTab(p, 0)
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, 11),
		Slot: 0, HasSlot: true,
	}) {
		t.Fatal("category click unhandled")
	}
	if fs.varbits[lastCategoryVarbit] != 0 {
		t.Fatalf("category varbit = %v", fs.varbits)
	}
	// Search key sends obtained items with global numbers.
	fs.scripts = nil
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, keysFirst),
	}) {
		t.Fatal("search key unhandled")
	}
	// 1002 is in Zulrah (global 0), Dagannoth Kings (1),
	// Slayer (2): one script each.
	if len(fs.scripts) != 3 {
		t.Fatalf("search scripts = %+v", fs.scripts)
	}
	for i, call := range fs.scripts {
		if call.id != scriptSearchItem || call.args[0] != 1002 ||
			call.args[1] != 4 || call.args[2] != i {
			t.Fatalf("search script %d = %+v", i, call)
		}
	}
	// Search result global 2 switches to the Other tab.
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, searchResults),
		Slot: 2, HasSlot: true,
	}) {
		t.Fatal("search result unhandled")
	}
	if fs.varbits[lastTabVarbit] != 1 {
		t.Fatalf("search result tab = %v", fs.varbits)
	}
	// Burger -> Overview, overview section -> back to log.
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, childBurger),
		Slot: burgerOverview, HasSlot: true,
	}) {
		t.Fatal("burger unhandled")
	}
	if !fs.open[groupOverview] {
		t.Fatal("overview not open")
	}
	if fs.varbits[runedayVarbit] != today() {
		t.Fatalf("runeday = %d want %d", fs.varbits[runedayVarbit], today())
	}
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupOverview, overviewBurger),
		Slot: burgerViewLog, HasSlot: true,
	}) {
		t.Fatal("overview burger unhandled")
	}
	// Combat Achievements button emits for the current category.
	var caCategory string
	s.emitFunc = func(name string, payload any) {
		if name == "combat-achievements:open" {
			caCategory = payload.(map[string]any)["collectionLogCategory"].(string)
		}
	}
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, combatAchievementsButton),
	}) {
		t.Fatal("CA button unhandled")
	}
	if caCategory != "Slayer" {
		t.Fatalf("CA category = %q", caCategory)
	}
	// Close, and unrelated clicks stay unhandled.
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(groupCollection, childClose),
	}) {
		t.Fatal("close unhandled")
	}
	if s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: uid(999, 1),
	}) {
		t.Fatal("unrelated click handled")
	}
	// collection-log:close closes whichever group is open.
	s.open(p, "")
	s.onClose(map[string]any{"player": p})
	if fs.open[groupCollection] {
		t.Fatal("close event left log open")
	}
}

func TestClogCommand(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.laterFunc = func(int, func()) {}
	run := func(parts ...string) {
		s.clogCommand(&game.CommandEvent{Player: p, Parts: parts})
	}
	run("clog", "Tanzanite", "fang", "3")
	if s.obtained(p, 1001) != 3 {
		t.Fatalf("clog item obtained = %d", s.obtained(p, 1001))
	}
	if last := fs.messages[len(fs.messages)-1]; last != "Tanzanite fang: 3 obtained." {
		t.Fatalf("clog message = %q", last)
	}
	run("clog", "1002")
	if s.obtained(p, 1002) != 1 {
		t.Fatal("clog by id failed")
	}
	run("clog", "count", "Dagannoth", "Kings", "17")
	dks := s.load().categoriesNamed("Dagannoth Kings")[0]
	if s.counts(p)[dks.structID] != 17 {
		t.Fatalf("clog count = %d", s.counts(p)[dks.structID])
	}
	run("clog", "count", "Nope", "5")
	if last := fs.messages[len(fs.messages)-1]; !strings.Contains(last, "No collection log category") {
		t.Fatalf("clog count unknown = %q", last)
	}
	run("clog", "Coins")
	if last := fs.messages[len(fs.messages)-1]; last != `"Coins" is not in the collection log.` {
		t.Fatalf("clog unknown item = %q", last)
	}
	run("clog")
	if last := fs.messages[len(fs.messages)-1]; last != clogUsage {
		t.Fatalf("clog usage = %q", last)
	}
	run("clog", "reset")
	if s.uniqueCount(p, nil) != 0 || len(s.recent(p)) != 0 {
		t.Fatal("clog reset left progress")
	}
	if last := fs.messages[len(fs.messages)-1]; last != "Your collection log has been cleared." {
		t.Fatalf("clog reset message = %q", last)
	}
}

func TestSaveShapeReload(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	// JSON-reloaded attribute shapes.
	p.SetAttribute(itemsAttribute, map[string]any{"1001": float64(2)})
	p.SetAttribute(countsAttribute, map[string]any{"100": float64(9)})
	p.SetAttribute(recentAttribute, []any{[]any{float64(1001), float64(9000)}})
	p.SetAttribute(notifyAttribute, float64(1))
	if s.obtained(p, 1001) != 2 || s.counts(p)[100] != 9 {
		t.Fatal("reloaded maps misread")
	}
	if recent := s.recent(p); len(recent) != 1 || recent[0] != [2]int{1001, 9000} {
		t.Fatalf("reloaded recent = %v", recent)
	}
	if s.notifySetting(p) != 1 {
		t.Fatalf("reloaded notify = %d", s.notifySetting(p))
	}
}

func TestNoCacheFailsClosed(t *testing.T) {
	s := &state{}
	p, fs := testPlayer()
	if s.obtain(p, 1001, 1, false, false) {
		t.Fatal("obtain without cache reported new")
	}
	s.open(p, "")
	if len(fs.subs) != 0 {
		t.Fatal("open without cache sent an interface")
	}
	m := map[string]any{"player": p, "itemId": 1001}
	s.obtainedQuery(m)
	if _, set := m["count"]; set {
		t.Fatal("obtained without cache answered")
	}
}

// TestPluginRegistersThroughHub loads the plugin in a real
// hub and answers an obtain emit end to end.
func TestPluginRegistersThroughHub(t *testing.T) {
	savedAPI, savedData := shared.api, shared.data
	defer func() { shared.api, shared.data = savedAPI, savedData }()
	shared.data = testState().data
	shared.itemNameFunc = func(int) string { return "Tanzanite fang" }
	defer func() { shared.itemNameFunc = nil }()
	shared.laterFunc = func(int, func()) {}
	defer func() { shared.laterFunc = nil }()

	hub := plugins.NewHub([]plugins.Plugin{Plugin}, plugins.HubOptions{})
	hub.Load()
	p, _ := testPlayer()
	m := map[string]any{"player": p, "itemId": 1001, "amount": 2}
	hub.EmitCustomEvent("collection-log:obtain", m)
	if m["added"] != true || shared.obtained(p, 1001) != 2 {
		t.Fatalf("hub obtain: %v obtained %d", m, shared.obtained(p, 1001))
	}
	slots := map[string]any{"player": p}
	hub.EmitCustomEvent("collection-log:slots", slots)
	if slots["count"] != 1 {
		t.Fatalf("hub slots: %v", slots)
	}
}
