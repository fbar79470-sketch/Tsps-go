package combatachievements

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	varbits  map[int]int
	varps    map[int]int
	messages []string
	subs     [][3]int
	closed   []int
	scripts  []int
	flags    [][4]int
	worldMap bool
}

func newFakeSession() *fakeSession {
	return &fakeSession{varbits: map[int]int{}, varps: map[int]int{}}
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
func (f *fakeSession) SendSubInterface(target, group, typ int) {
	f.subs = append(f.subs, [3]int{target, group, typ})
}
func (f *fakeSession) CloseInterface(group int) { f.closed = append(f.closed, group) }
func (f *fakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, [4]int{uid, from, to, flags})
}
func (f *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) IsWorldMapOpen() bool         { return f.worldMap }
func (f *fakeSession) ToggleWorldMap(game.Location) { f.worldMap = !f.worldMap }

// testState builds a synthetic data set: Easy threshold 2
// (two 1-point tasks), Medium cumulative 6.
func testState() *state {
	barrows := &monster{key: 5, name: "Barrows", tasksVarbit: 12900, killVarps: []int{1502}, byEvent: true}
	kbd := &monster{key: 30, name: "King Black Dragon", tasksVarbit: -1, killVarps: []int{1600}, npcNames: []string{"King Black Dragon"}}
	tasks := []*task{
		{id: 0, name: "Pray for Success", tier: 1, typ: typeMechanical, monster: barrows, killCount: -1},
		{id: 1, name: "Barrows Novice", tier: 1, typ: typeKillCount, monster: barrows, killCount: 1, description: "Open Barrows chest once."},
		{id: 40, name: "KBD Veteran", tier: 2, typ: typeKillCount, monster: kbd, killCount: 10},
		{id: 41, name: "Perfect KBD", tier: 2, typ: typePerfection, monster: kbd, killCount: -1},
	}
	tiers := []*tier{
		{tier: 1, index: 0, name: "Easy", lamp: 111, hilt: 222, tasks: tasks[:2], threshold: 2},
		{tier: 2, index: 1, name: "Medium", tasks: tasks[2:], threshold: 6},
		{tier: 3, index: 2, name: "Hard", threshold: 6},
		{tier: 4, index: 3, name: "Elite", threshold: 6},
		{tier: 5, index: 4, name: "Master", threshold: 6},
		{tier: 6, index: 5, name: "Grandmaster", threshold: 6},
	}
	barrows.tasks = tasks[:2]
	kbd.tasks = tasks[2:]
	d := &dataSet{
		tasks: map[int]*task{}, byName: map[string]*task{},
		tiers: tiers, monsters: map[int]*monster{5: barrows, 30: kbd},
		byMonster:   map[string]*monster{"barrows": barrows, "king black dragon": kbd},
		byNPCName:   map[string]*monster{"king black dragon": kbd},
		bossList:    []bossEntry{{position: 0, name: "Barrows", monster: barrows}},
		bossStructs: map[int]int{0: 999},
		totalPoints: 6,
	}
	for _, t := range tasks {
		d.tasks[t.id] = t
		d.byName[strings.ToLower(t.name)] = t
	}
	return &state{data: d}
}

func testPlayer() (*game.Player, *fakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3222, Y: 3218})
	fs := newFakeSession()
	p.Session = fs
	return p, fs
}

func TestKillCountTarget(t *testing.T) {
	cases := []struct {
		typ  int
		desc string
		want int
	}{
		{typeKillCount, "Kill the King Black Dragon 10 times.", 10},
		{typeKillCount, "Open Obor's chest once.", 1},
		{typeKillCount, "Kill a Black Dragon.", 1},
		{typeKillCount, "Kill Zulrah 1,000 times.", 1000},
		{typeKillCount, "Kill Vorkath in less than 54 seconds.", -1},
		{typeKillCount, "Kill the Corporeal Beast solo.", -1},
		{typeSpeed, "Kill Vorkath in less than 54 seconds.", -1},
	}
	for _, c := range cases {
		if got := killCountTarget(c.typ, c.desc); got != c.want {
			t.Errorf("killCountTarget(%d, %q) = %d, want %d", c.typ, c.desc, got, c.want)
		}
	}
}

func TestCompletePointsAndTierUnlock(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	if !s.complete(p, s.load().taskNamed("Pray for Success"), false) {
		t.Fatal("first complete failed")
	}
	if s.complete(p, s.load().taskNamed("Pray for Success"), false) {
		t.Fatal("repeat complete succeeded")
	}
	if got := s.points(p); got != 1 {
		t.Fatalf("points = %d, want 1", got)
	}
	if fs.varps[taskVarps[0]] != 1 {
		t.Fatalf("task varp = %d, want 1", fs.varps[taskVarps[0]])
	}
	// Kill event finishes the kill-count task and unlocks Easy.
	payload := map[string]any{"player": p, "monster": "Barrows", "count": 1}
	s.onKill(payload)
	if payload["total"] != 1 {
		t.Fatalf("total = %v, want 1", payload["total"])
	}
	if got := s.points(p); got != 2 {
		t.Fatalf("points = %d, want 2", got)
	}
	if fs.varbits[tierStatusVarbits[0]] != 1 {
		t.Fatalf("easy status varbit = %d, want 1", fs.varbits[tierStatusVarbits[0]])
	}
	joined := strings.Join(fs.messages, "\n")
	if !strings.Contains(joined, "unlock Easy Tier rewards") {
		t.Fatalf("no unlock message: %q", joined)
	}
	// Tier query answers struct payloads.
	req := &struct {
		Player              *game.Player
		Tier                string
		Unlocked            bool
		Claimed             bool
		CurrentThresholdMet bool
	}{Player: p, Tier: "Easy"}
	s.onTier(req)
	if !req.Unlocked || req.Claimed || !req.CurrentThresholdMet {
		t.Fatalf("tier answer = %+v", req)
	}
	s.setClaimed(p, s.load().tiers[0])
	s.onTier(req)
	if !req.Claimed {
		t.Fatal("claimed not answered after setClaimed")
	}
}

func TestKillCountRestoreRetroactive(t *testing.T) {
	s := testState()
	p, _ := testPlayer()
	p.SetAttribute(killsAttribute, map[string]any{"5": float64(3)}) // legacy key
	if got := s.killCount(p, s.load().monsterNamed("Barrows")); got != 3 {
		t.Fatalf("legacy count = %d, want 3", got)
	}
	s.restoreKills(p)
	if !s.isComplete(p, 1) {
		t.Fatal("kill-count task not retroactively completed")
	}
}

func TestInterfaceOpenAndClicks(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.onOpen(map[string]any{"player": p})
	if len(fs.subs) != 1 || fs.subs[0][1] != groupOverview {
		t.Fatalf("subs = %v, want overview", fs.subs)
	}
	// Overview tier button opens Tasks filtered to Easy.
	if !s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (groupOverview << 16) | 8, Slot: 0, HasSlot: true,
	}) {
		t.Fatal("tier click not handled")
	}
	if s.viewValue(p, varbitFilterTier) != 1 {
		t.Fatalf("tier filter = %d, want 1", s.viewValue(p, varbitFilterTier))
	}
	if fs.subs[len(fs.subs)-1][1] != groupTasks {
		t.Fatalf("last sub = %v, want tasks", fs.subs[len(fs.subs)-1])
	}
	// Burger to Bosses, then boss row opens boss page.
	s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (groupTasks << 16) | 25, Slot: 14, HasSlot: true,
	})
	if fs.subs[len(fs.subs)-1][1] != groupBosses {
		t.Fatalf("burger sub = %v, want bosses", fs.subs[len(fs.subs)-1])
	}
	s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (groupBosses << 16) | 15, Slot: 0, HasSlot: true,
	})
	if fs.subs[len(fs.subs)-1][1] != groupBoss {
		t.Fatalf("boss sub = %v, want boss page", fs.subs[len(fs.subs)-1])
	}
	if fs.varps[personalBestVarp] != -1 {
		t.Fatalf("personal best varp = %d, want -1", fs.varps[personalBestVarp])
	}
	if s.click(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (999 << 16) | 1,
	}) {
		t.Fatal("foreign group click handled")
	}
}

func TestCommandAndSummary(t *testing.T) {
	s := testState()
	p, fs := testPlayer()
	s.caCommand(&game.CommandEvent{Player: p, Parts: []string{"ca", "kc", "King", "Black", "Dragon", "10"}})
	if !s.isComplete(p, 40) {
		t.Fatal("kc command did not finish kill-count task")
	}
	summary := map[string]any{"player": p}
	s.onSummary(summary)
	if summary["completed"] != 1 {
		t.Fatalf("summary completed = %v, want 1", summary["completed"])
	}
	s.caCommand(&game.CommandEvent{Player: p, Parts: []string{"ca", "reset"}})
	if s.points(p) != 0 || s.killCount(p, s.load().monsterNamed("King Black Dragon")) != 0 {
		t.Fatal("reset did not clear")
	}
	if len(fs.messages) == 0 {
		t.Fatal("no command messages")
	}
}

func TestNPCNames(t *testing.T) {
	if got := npcNamesFor("Black Dragons", true); len(got) != 2 || got[1] != "Black Dragon" {
		t.Fatalf("plural names = %v", got)
	}
	if got := npcNamesFor("Nightmare, The", false); got[0] != "The Nightmare" {
		t.Fatalf("article names = %v", got)
	}
	if got := npcNamesFor("DK: Rex", false); len(got) != 2 || got[1] != "Dagannoth Rex" {
		t.Fatalf("dk names = %v", got)
	}
}
