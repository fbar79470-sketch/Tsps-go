package upstreamdelta

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch8a-prefixed) ---

type batch8aFakeSession struct {
	*batch4cSession
	subInterfaces []int
	closedSubs    []int
	enterPrompts  []string
	aborts        int
	playerOptions []string
}

func (s *batch8aFakeSession) SendSubInterface(_, groupID, _ int) {
	s.subInterfaces = append(s.subInterfaces, groupID)
}
func (s *batch8aFakeSession) CloseSubInterface(targetUID int) {
	s.closedSubs = append(s.closedSubs, targetUID)
}
func (s *batch8aFakeSession) SendEnterInputPrompt(title string) {
	s.enterPrompts = append(s.enterPrompts, title)
}
func (s *batch8aFakeSession) AbortInputPrompt() { s.aborts++ }
func (s *batch8aFakeSession) SendPlayerOption(_ int, option string, _ bool) {
	s.playerOptions = append(s.playerOptions, option)
}

type batch8aFakeDefs struct {
	tradeable map[int]bool
	ge        map[int]int
}

func (batch8aFakeDefs) IsStackable(int) bool      { return true }
func (batch8aFakeDefs) IsNoted(int) bool          { return false }
func (batch8aFakeDefs) WeightGrams(int) int       { return 0 }
func (batch8aFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch8aFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch8aFakeDefs) Requirements(int) []int    { return nil }
func (batch8aFakeDefs) CombatRequirement(int) int { return 0 }
func (d batch8aFakeDefs) IsTradeable(id int) bool { return d.tradeable[id] }
func (batch8aFakeDefs) IsSellable(int) bool       { return true }
func (batch8aFakeDefs) IsDropable(int) bool       { return true }
func (batch8aFakeDefs) UnNote(id int) int         { return id }
func (batch8aFakeDefs) PlaceholderID(int) int     { return -1 }
func (d batch8aFakeDefs) GrandExchangeValue(id int) int {
	return d.ge[id]
}

type batch8aEmit struct {
	name    string
	payload any
}

type batch8aPrompt struct {
	title  string
	labels []string
	choose []func()
}

type batch8aHarness struct {
	state     *batch8aState
	now       int64
	modes     map[*game.Player]string
	groups    map[*game.Player]map[string]any
	players   []*game.Player
	emits     []batch8aEmit
	prompts   []batch8aPrompt
	ids       map[string]int
	nextID    map[string]int
	itemNames map[int]string
	ge        map[int]int
	tradeable map[int]bool
	npcName   string
	teleports []game.Location
	banks     int
	tasks     []batch8aUnlockTask
	killCount int
	diaryDone bool
	caDone    bool
}

func batch8aNewHarness(t *testing.T) *batch8aHarness {
	t.Helper()
	h := &batch8aHarness{
		now:       1_800_000_000_000,
		modes:     map[*game.Player]string{},
		groups:    map[*game.Player]map[string]any{},
		ids:       map[string]int{},
		nextID:    map[string]int{"interface": 700, "obj": 30000, "loc": 40000, "npc": 9000, "varbit": 10000, "varp": 2000},
		itemNames: map[int]string{},
		ge:        map[int]int{},
		tradeable: map[int]bool{},
	}
	h.state = newBatch8aState()
	h.state.storePath = filepath.Join(t.TempDir(), "group-ironman.json")
	h.state.nowFn = func() int64 { return h.now }
	h.state.onlinePlayers = func() []*game.Player { return h.players }
	h.state.idFn = h.id
	h.state.itemNameFn = func(id int) string { return h.itemNames[id] }
	h.state.geValueFn = func(id int) int { return h.ge[id] }
	h.state.npcNameFn = func(*game.NPC, int) string { return h.npcName }
	h.state.teleportFn = func(_ *game.Player, destination game.Location) {
		h.teleports = append(h.teleports, destination)
	}
	h.state.bankFn = func(*game.Player) { h.banks++ }
	h.state.unlockTasksFn = func() []batch8aUnlockTask { return h.tasks }
	h.state.tradeableNamesFn = func() map[string]bool {
		return map[string]bool{"slayer helm": true, "magic shortbow": true, "torags platebody": true}
	}
	h.state.prompt = func(player *game.Player, title string, pairs ...any) bool {
		prompt := batch8aPrompt{title: title}
		for i := 0; i+1 < len(pairs); i += 2 {
			label, _ := pairs[i].(string)
			callback, _ := pairs[i+1].(plugins.PromptCallback)
			prompt.labels = append(prompt.labels, label)
			index := len(prompt.labels) - 1
			prompt.choose = append(prompt.choose, func() { callback(player, index, label) })
		}
		h.prompts = append(h.prompts, prompt)
		return true
	}
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch8aEmit{name, payload})
		m, _ := payload.(map[string]any)
		if m == nil {
			return
		}
		player, _ := m["player"].(*game.Player)
		switch name {
		case "ironman:mode":
			if mode, ok := h.modes[player]; ok {
				m["mode"] = mode
			}
		case "ironman:set-mode":
			h.modes[player], _ = m["mode"].(string)
		case "grouping:get":
			if group := h.groups[player]; group != nil {
				m["group"] = group
			}
		case "grouping:same-group":
			other, _ := m["other"].(*game.Player)
			mine, theirs := h.groups[player], h.groups[other]
			m["same"] = mine != nil && theirs != nil && mine["id"] == theirs["id"]
			if mine != nil {
				m["ironman"] = mine["ironman"]
			}
		case "collection-log:kill-count":
			m["count"] = h.killCount
		case "diary:is-complete":
			m["complete"] = h.diaryDone
		case "combat-achievements:tier":
			m["allTasksDone"] = h.caDone
		}
	}
	return h
}

// id assigns stable fake cache ids; components pack
// their interface's id in the high half.
func (h *batch8aHarness) id(kind, name string) (int, bool) {
	key := kind + ":" + name
	if id, ok := h.ids[key]; ok {
		return id, true
	}
	if kind == "component" {
		iface, _, _ := strings.Cut(name, ":")
		group, _ := h.id("interface", iface)
		child := h.nextID["component:"+iface]
		h.nextID["component:"+iface] = child + 1
		h.ids[key] = group<<16 | (child + 1)
		return h.ids[key], true
	}
	id := h.nextID[kind]
	h.nextID[kind] = id + 1
	h.ids[key] = id
	return id, true
}

func (h *batch8aHarness) player(name, mode string) (*game.Player, *batch8aFakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3100, Y: 3040})
	p.SetRegistered(true)
	p.GetCombat()
	p.SetIndex(len(h.players) + 1)
	p.LongUsername = game.StringToLong(batch8aAccountKey(p))
	p.SetItemDefinitions(batch8aFakeDefs{tradeable: h.tradeable, ge: h.ge})
	sess := &batch8aFakeSession{batch4cSession: &batch4cSession{}}
	p.Session = sess
	h.players = append(h.players, p)
	if mode != "" {
		h.modes[p] = mode
	}
	return p, sess
}

// group builds an upstream-shaped snapshot and assigns
// it to the named players.
func (h *batch8aHarness) group(id int, leader *game.Player, members ...*game.Player) map[string]any {
	entries := []map[string]any{}
	for _, member := range members {
		role := "member"
		if member == leader {
			role = "leader"
		}
		entries = append(entries, map[string]any{
			"account": batch8aAccountKey(member), "name": member.Username,
			"role": role, "online": true, "joined": h.now,
		})
	}
	snapshot := map[string]any{
		"id": id, "name": "Testers", "ironman": true,
		"leader": batch8aAccountKey(leader), "members": entries,
	}
	for _, member := range members {
		h.groups[member] = snapshot
	}
	return snapshot
}

func (h *batch8aHarness) emitsNamed(name string) []any {
	var out []any
	for _, emit := range h.emits {
		if emit.name == name {
			out = append(out, emit.payload)
		}
	}
	return out
}

func batch8aHasMessage(sess *batch8aFakeSession, want string) bool {
	for _, message := range sess.messages {
		if message == want {
			return true
		}
	}
	return false
}

func batch8aAnyMessage(sess *batch8aFakeSession, substr string) bool {
	for _, message := range sess.messages {
		if strings.Contains(message, substr) {
			return true
		}
	}
	return false
}

// formedRanked sets up a formed ranked group with
// prestige whose originals are the given members.
func (h *batch8aHarness) formedRanked(id int, leader *game.Player, members ...*game.Player) *batch8aRecord {
	h.group(id, leader, members...)
	record := h.state.batch8aStoreEnsure(id, "ranked")
	record.Formed = h.now
	record.Prestige = true
	for _, member := range members {
		record.Originals = append(record.Originals, batch8aAccountKey(member))
	}
	h.state.batch8aStoreUpdate(record)
	return record
}

func TestBatch8aRegistration(t *testing.T) {
	if GroupIronmanPlugin.Name != "GroupIronman" || GroupIronmanPlugin.Members {
		t.Errorf("plugin = %+v, want GroupIronman, both worlds", GroupIronmanPlugin)
	}
	if !strings.Contains(GroupIronmanPlugin.Description, "Group Ironman's rules") {
		t.Errorf("description = %q", GroupIronmanPlugin.Description)
	}
	found := 0
	for _, plugin := range plugins.DefaultPlugins() {
		if plugin.Name == "GroupIronman" {
			found++
		}
	}
	if found != 1 {
		t.Errorf("registered %d times, want 1 (init)", found)
	}
}

func TestBatch8aStoreRoundtrip(t *testing.T) {
	h := batch8aNewHarness(t)
	record := h.state.batch8aStoreEnsure(7, "hardcore")
	record.Formed = h.now
	record.Prestige = true
	record.Lives = 3
	record.Originals = []string{"alice", "bob"}
	record.Received["bob"] = &batch8aReceived{Week: 1, Value: 42}
	record.Unlocks = []int{0, 33}
	h.state.batch8aStoreUpdate(record)
	h.state.batch8aSetPendingChoice("carol", true)

	fresh := newBatch8aState()
	fresh.storePath = h.state.storePath
	loaded := fresh.batch8aStoreGet(7)
	if loaded == nil || loaded.Variant != "hardcore" || loaded.Lives != 3 ||
		loaded.Received["bob"].Value != 42 || len(loaded.Unlocks) != 2 {
		t.Fatalf("loaded = %+v", loaded)
	}
	if !fresh.batch8aHasPendingChoice("carol") {
		t.Error("pending choice lost")
	}
	fresh.batch8aStoreRemove(7)
	if fresh.batch8aStoreGet(7) != nil {
		t.Error("record survived remove")
	}

	// A corrupt file is never clobbered.
	if err := os.WriteFile(h.state.storePath, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	corrupt := newBatch8aState()
	corrupt.storePath = h.state.storePath
	corrupt.batch8aStoreEnsure(9, "ranked")
	raw, _ := os.ReadFile(h.state.storePath)
	if string(raw) != "{nope" {
		t.Errorf("corrupt file replaced with %q", raw)
	}
}

func TestBatch8aForm(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, memberSess := h.player("Bob", "group")
	h.group(1, leader, leader, member)

	if h.state.batch8aForm(member, false) {
		t.Error("member formed the group")
	}
	if !batch8aHasMessage(memberSess, batch8aLeaderOnly) {
		t.Errorf("member messages = %v", memberSess.messages)
	}
	if !h.state.batch8aForm(leader, false) {
		t.Fatal("leader could not form")
	}
	record := h.state.batch8aStoreGet(1)
	if record.Formed != h.now || !record.Prestige || len(record.Originals) != 2 {
		t.Errorf("record = %+v", record)
	}
	for _, sess := range []*batch8aFakeSession{leaderSess, memberSess} {
		if !batch8aHasMessage(sess, "Your group has been formed.") ||
			!batch8aHasMessage(sess, "Your group has Group Prestige.") {
			t.Errorf("messages = %v", sess.messages)
		}
	}
	if h.state.batch8aForm(leader, false) {
		t.Error("formed twice")
	}
	if !batch8aHasMessage(leaderSess, "Your group has already been formed.") {
		t.Errorf("messages = %v", leaderSess.messages)
	}

	// Too small, no-prestige, hardcore lives, no group.
	solo, soloSess := h.player("Carol", "group")
	h.group(2, solo, solo)
	if h.state.batch8aForm(solo, false) || !batch8aHasMessage(soloSess, "A group needs at least two members to be formed.") {
		t.Errorf("solo form messages = %v", soloSess.messages)
	}
	dave, _ := h.player("Dave", "group")
	erin, _ := h.player("Erin", "group")
	h.group(3, dave, dave, erin)
	h.state.batch8aForm(dave, true)
	if record := h.state.batch8aStoreGet(3); record.Prestige {
		t.Error("noprestige group kept prestige")
	}
	frank, _ := h.player("Frank", "group-hardcore")
	grace, _ := h.player("Grace", "group-hardcore")
	heidi, _ := h.player("Heidi", "group-hardcore")
	h.group(4, frank, frank, grace, heidi)
	h.state.batch8aForm(frank, true)
	if record := h.state.batch8aStoreGet(4); !record.Prestige || record.Lives != 3 || record.Variant != "hardcore" {
		t.Errorf("hardcore record = %+v", record)
	}
	ivan, ivanSess := h.player("Ivan", "group")
	if h.state.batch8aForm(ivan, false) || !batch8aHasMessage(ivanSess, "You aren't in a Group Ironman group.") {
		t.Errorf("groupless messages = %v", ivanSess.messages)
	}
}

func TestBatch8aCanJoinAndJoined(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")
	snapshot := h.group(1, leader, leader, member)
	h.state.batch8aForm(leader, false)

	// An experienced joiner: warn, confirm, convert.
	joiner, _ := h.player("Carol", "group")
	joiner.SetAttribute(batch8aExperiencedAttribute, true)
	request := map[string]any{"player": joiner, "inviter": leader, "stage": "invite", "group": snapshot, "allowed": true}
	h.state.batch8aCanJoin(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "makes your group Unranked") {
		t.Fatalf("first invite = %v", request)
	}
	joinRequest := map[string]any{"player": joiner, "inviter": leader, "stage": "join", "group": snapshot, "allowed": true}
	h.state.batch8aCanJoin(joinRequest)
	if joinRequest["allowed"] != false {
		t.Error("unconfirmed join allowed")
	}
	request = map[string]any{"player": joiner, "inviter": leader, "stage": "invite", "group": snapshot, "allowed": true}
	h.state.batch8aCanJoin(request)
	if request["allowed"] != true {
		t.Fatalf("confirming invite = %v", request)
	}
	snapshot = h.group(1, leader, leader, member, joiner)
	h.state.batch8aJoined(h.state.batch8aParseGroup(snapshot), "carol")
	record := h.state.batch8aStoreGet(1)
	if record.Variant != "unranked" || record.Prestige {
		t.Errorf("record after conversion = %+v", record)
	}
	if h.modes[leader] != "group-unranked" || h.modes[joiner] != "group-unranked" {
		t.Errorf("modes = %v", h.modes)
	}
	if !batch8aHasMessage(leaderSess, "Your group is now an Unranked group.") {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}

	// Prestige-only cost: a fresh joiner into a formed
	// prestige group warns about prestige, then the join
	// loses it without converting.
	h2 := batch8aNewHarness(t)
	leader2, _ := h2.player("Alice", "group")
	member2, member2Sess := h2.player("Bob", "group")
	snapshot2 := h2.group(1, leader2, leader2, member2)
	h2.state.batch8aForm(leader2, false)
	fresh, _ := h2.player("Carol", "group")
	for i := 0; i < 2; i++ {
		request := map[string]any{"player": fresh, "inviter": leader2, "stage": "invite", "group": snapshot2, "allowed": true}
		h2.state.batch8aCanJoin(request)
		if i == 0 && !strings.Contains(request["reason"].(string), "cost your group its Group Prestige") {
			t.Fatalf("prestige warning = %v", request)
		}
		if i == 1 && request["allowed"] != true {
			t.Fatalf("confirming invite = %v", request)
		}
	}
	snapshot2 = h2.group(1, leader2, leader2, member2, fresh)
	h2.state.batch8aJoined(h2.state.batch8aParseGroup(snapshot2), "carol")
	if record := h2.state.batch8aStoreGet(1); record.Variant != "ranked" || record.Prestige {
		t.Errorf("record = %+v", record)
	}
	if !batch8aHasMessage(member2Sess, "Your group has lost its Group Prestige.") {
		t.Errorf("member messages = %v", member2Sess.messages)
	}

	// Already in a group; hardcore rules; unranked group.
	outsider, _ := h2.player("Dave", "group")
	request = map[string]any{"player": member2, "inviter": outsider, "stage": "invite", "allowed": true}
	h2.state.batch8aCanJoin(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "already in a group") {
		t.Errorf("already-in-group = %v", request)
	}
	hcLeader, _ := h2.player("Erin", "group-hardcore")
	hcMember, _ := h2.player("Frank", "group-hardcore")
	hcSnapshot := h2.group(2, hcLeader, hcLeader, hcMember)
	ranked, _ := h2.player("Grace", "group")
	request = map[string]any{"player": ranked, "inviter": hcLeader, "stage": "invite", "group": hcSnapshot, "allowed": true}
	h2.state.batch8aCanJoin(request)
	if request["allowed"] != false {
		t.Error("ranked player invited to hardcore group")
	}
	h2.state.batch8aForm(hcLeader, false)
	hcJoiner, _ := h2.player("Heidi", "group-hardcore")
	request = map[string]any{"player": hcJoiner, "inviter": hcLeader, "stage": "invite", "group": hcSnapshot, "allowed": true}
	h2.state.batch8aCanJoin(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "can't take new members") {
		t.Errorf("formed hardcore invite = %v", request)
	}
	unLeader, _ := h2.player("Ivan", "group-unranked")
	unSnapshot := h2.group(3, unLeader, unLeader)
	request = map[string]any{"player": ranked, "inviter": unLeader, "stage": "invite", "group": unSnapshot, "allowed": true}
	h2.state.batch8aCanJoin(request)
	if request["allowed"] != true {
		t.Errorf("unranked group invite = %v", request)
	}
	unSnapshot = h2.group(3, unLeader, unLeader, ranked)
	h2.state.batch8aJoined(h2.state.batch8aParseGroup(unSnapshot), "grace")
	if h2.modes[ranked] != "group-unranked" {
		t.Errorf("joiner mode = %q", h2.modes[ranked])
	}
}

func TestBatch8aVariantsMisc(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group-hardcore")
	member, memberSess := h.player("Bob", "group-hardcore")
	snapshot := h.group(1, leader, leader, member)
	h.state.batch8aCreated(h.state.batch8aParseGroup(snapshot))
	if record := h.state.batch8aStoreGet(1); record == nil || record.Variant != "hardcore" {
		t.Fatalf("created record = %+v", record)
	}
	// Leaving period: none while forming, untouched once formed.
	request := map[string]any{"groupId": 1, "period": true}
	h.state.batch8aLeavingPeriod(request)
	if request["period"] != false {
		t.Error("forming group got a leaving period")
	}
	h.state.batch8aForm(leader, false)
	request = map[string]any{"groupId": 1, "period": true}
	h.state.batch8aLeavingPeriod(request)
	if request["period"] != true {
		t.Error("formed group lost its leaving period")
	}
	// A banned member costs prestige; the of-account
	// query is answered by the harness only if wired,
	// so answer it through a wrapped emit.
	original := h.state.emit
	h.state.emit = func(name string, payload any) {
		original(name, payload)
		if name == "grouping:of-account" {
			payload.(map[string]any)["groups"] = []any{snapshot}
		}
	}
	h.state.batch8aMemberBanned(map[string]any{"name": "Bob"})
	if h.state.batch8aStoreGet(1).Prestige {
		t.Error("prestige survived a ban")
	}
	if !batch8aHasMessage(memberSess, "Your group has lost its Group Prestige.") {
		t.Errorf("member messages = %v", memberSess.messages)
	}
	// Login puts a member's mode right, never back up
	// from Unranked.
	record := h.state.batch8aStoreGet(1)
	record.Variant = "ranked"
	h.state.batch8aStoreUpdate(record)
	h.state.batch8aVariantsLogin(member)
	if h.modes[member] != "group" {
		t.Errorf("member mode after login = %q", h.modes[member])
	}
	record.Variant = "unranked"
	h.state.batch8aStoreUpdate(record)
	h.modes[member] = "group"
	h.state.batch8aVariantsLogin(member)
	if h.modes[member] != "group-unranked" {
		t.Errorf("member mode = %q", h.modes[member])
	}
	record.Variant = "ranked"
	h.state.batch8aStoreUpdate(record)
	h.state.batch8aVariantsLogin(member)
	if h.modes[member] != "group-unranked" {
		t.Error("unranked member promoted at login")
	}
}

func TestBatch8aHardcore(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group-hardcore")
	member, memberSess := h.player("Bob", "group-hardcore")
	h.group(1, leader, leader, member)
	h.state.batch8aForm(leader, false) // 2 lives

	// A safe death costs nothing; a dangerous one does.
	h.state.batch8aHardcoreDeath(&plugins.PlayerDeathEvent{Player: member, HasItemsLost: true, ItemsLost: false})
	if h.state.batch8aStoreGet(1).Lives != 2 {
		t.Fatal("safe death cost a life")
	}
	h.state.batch8aHardcoreDeath(&plugins.PlayerDeathEvent{Player: member, HasItemsLost: true, ItemsLost: true})
	if h.state.batch8aStoreGet(1).Lives != 1 {
		t.Fatal("dangerous death cost no life")
	}
	if !batch8aHasMessage(leaderSess, "Bob has died. Your group has 1 life left.") {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}
	// The last life: downgrade to ranked.
	h.state.batch8aHardcoreDeath(&plugins.PlayerDeathEvent{Player: member, HasItemsLost: true, ItemsLost: true})
	record := h.state.batch8aStoreGet(1)
	if record.Variant != "ranked" || h.modes[leader] != "group" || h.modes[member] != "group" {
		t.Errorf("record = %+v modes = %v", record, h.modes)
	}
	if !batch8aHasMessage(memberSess, "Your group has lost its Hardcore status. You are now a Group Ironman.") {
		t.Errorf("member messages = %v", memberSess.messages)
	}

	// Unsafe area and departure cost lives; ring of life.
	h2 := batch8aNewHarness(t)
	leader2, _ := h2.player("Alice", "group-hardcore")
	member2, _ := h2.player("Bob", "group-hardcore")
	third, _ := h2.player("Carol", "group-hardcore")
	snapshot := h2.group(1, leader2, leader2, member2, third)
	h2.state.batch8aForm(leader2, false) // 3 lives
	area := game.NewArea("Pest Control", nil)
	area.SetPluginName("PestControl")
	member2.SetArea(area)
	h2.state.batch8aHardcoreDeath(&plugins.PlayerDeathEvent{Player: member2, HasItemsLost: true, ItemsLost: false})
	if h2.state.batch8aStoreGet(1).Lives != 2 {
		t.Error("unsafe-area death cost no life")
	}
	h2.state.batch8aHardcoreDeparted(h2.state.batch8aParseGroup(snapshot), "carol")
	if h2.state.batch8aStoreGet(1).Lives != 1 {
		t.Error("departure cost no life")
	}
	request := map[string]any{"player": member2, "allowed": false}
	h2.state.batch8aRingOfLifeEscape(request)
	if request["allowed"] != true {
		t.Error("ring of life refused in Pest Control")
	}
	member2.SetArea(nil)
	request = map[string]any{"player": member2, "allowed": false}
	h2.state.batch8aRingOfLifeEscape(request)
	if request["allowed"] != false {
		t.Error("ring of life allowed outside the listed areas")
	}
}

func TestBatch8aLeavingAndWipe(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	leaver, leaverSess := h.player("Bob", "group")
	snapshot := h.group(1, leader, leader, leaver)
	h.state.batch8aForm(leader, false)
	h.state.batch8aLeavingDeparted(h.state.batch8aParseGroup(snapshot), 1, "bob")
	if !h.state.batch8aHasPendingChoice("bob") {
		t.Fatal("no pending choice")
	}
	leavingID, _ := h.id("interface", "gim_leaving")
	if len(leaverSess.ifaces) != 1 || leaverSess.ifaces[0] != leavingID {
		t.Errorf("interfaces = %v", leaverSess.ifaces)
	}
	if !batch8aHasMessage(leaverSess, "You have left your group. Choose what you become.") {
		t.Errorf("messages = %v", leaverSess.messages)
	}

	// Ranked: tradeables and caskets go, quest items stay.
	h.tradeable[100] = true
	h.itemNames[101] = "Reward casket (hard)"
	h.itemNames[102] = "Quest item"
	h.itemNames[103] = "Slayer helm (i)"
	h.itemNames[104] = "Scroll box (hard)"
	leaver.Inventory().SetItem(0, game.NewItem(100, 5))
	leaver.Inventory().SetItem(1, game.NewItem(101, 1))
	leaver.Inventory().SetItem(2, game.NewItem(102, 1))
	leaver.Equipment().SetItem(0, game.NewItem(103, 1))
	leaver.Bank(0).SetItem(0, game.NewItem(100, 9))
	leaver.Bank(0).SetItem(1, game.NewItem(104, 1))
	delete(h.groups, leaver)
	h.state.batch8aChoose(leaver, "ranked")
	if leaver.Inventory().ContainsNumber(100) || leaver.Inventory().ContainsNumber(101) ||
		!leaver.Inventory().ContainsNumber(102) || leaver.Equipment().ContainsNumber(103) ||
		leaver.Bank(0).ContainsNumber(100) || !leaver.Bank(0).ContainsNumber(104) {
		t.Error("wipe kept or deleted the wrong items")
	}
	if !batch8aIsExperienced(leaver) || h.modes[leaver] != "group" {
		t.Errorf("experienced/mode = %v %q", batch8aIsExperienced(leaver), h.modes[leaver])
	}
	if h.state.batch8aHasPendingChoice("bob") {
		t.Error("pending choice survived the choice")
	}
	if len(h.emitsNamed("grouping:create")) != 1 || len(h.emitsNamed(batch8aWipeEvent)) != 1 ||
		len(h.emitsNamed("persistence:save")) != 1 {
		t.Errorf("emits = %v", h.emits)
	}
	if !batch8aHasMessage(leaverSess, "Your tradeable items have been deleted. You lead a new group.") {
		t.Errorf("messages = %v", leaverSess.messages)
	}

	// Unranked and regular choices; the two-click button.
	for _, choice := range []struct{ name, mode string }{
		{"unranked", "group-unranked"}, {"regular", "none"},
	} {
		player, _ := h.player("P"+choice.name, "group")
		h.state.batch8aSetPendingChoice(batch8aAccountKey(player), true)
		h.state.batch8aChoose(player, choice.name)
		if h.modes[player] != choice.mode {
			t.Errorf("%s mode = %q", choice.name, h.modes[player])
		}
	}
	clicker, _ := h.player("Clicker", "group-unranked")
	h.state.batch8aSetPendingChoice("clicker", true)
	competitive, _ := h.id("component", "gim_leaving:gim_competitive_button")
	event := &plugins.InterfaceActionClickEvent{Player: clicker, ButtonID: competitive}
	h.state.batch8aLeavingClick(event)
	h.state.batch8aLeavingClick(event)
	if !h.state.batch8aHasPendingChoice("clicker") {
		t.Error("unranked player chose ranked")
	}
	gimButton, _ := h.id("component", "gim_leaving:gim_button")
	event.ButtonID = gimButton
	h.state.batch8aLeavingClick(event)
	if !h.state.batch8aHasPendingChoice("clicker") {
		t.Error("one click confirmed")
	}
	h.state.batch8aLeavingClick(event)
	if h.state.batch8aHasPendingChoice("clicker") {
		t.Error("second click did not confirm")
	}

	// Wipe form marks.
	wipePlayer, _ := h.player("Wiper", "group")
	for name, want := range map[string]bool{
		"Slayer helm (or)": true, "Torag's platebody 100": false,
		"Torags platebody 75": true, "Magic shortbow (i)": true,
		"Reward casket": true, "Dragon bones": false,
	} {
		h.itemNames[200] = name
		if got := h.state.batch8aLost(wipePlayer, game.NewItem(200, 1)); got != want {
			t.Errorf("lost(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestBatch8aUnrankedSwitch(t *testing.T) {
	h := batch8aNewHarness(t)
	player, playerSess := h.player("Alice", "ironman")
	change := map[string]any{"player": player, "from": "ironman", "to": "group-unranked", "allowed": true}
	h.state.batch8aChangeMode(change)
	if change["allowed"] != false || !strings.Contains(change["reason"].(string), "in 7 days") {
		t.Fatalf("change = %v", change)
	}
	if batch8aAttrInt64(player, batch8aUnrankedAtAttribute) != h.now+7*batch8aDayMs {
		t.Error("settle time not saved")
	}
	h.state.batch8aSettle(player)
	if h.modes[player] != "ironman" {
		t.Error("settled early")
	}
	h.now += 7 * batch8aDayMs
	h.state.batch8aSettle(player)
	if h.modes[player] != "group-unranked" ||
		!batch8aHasMessage(playerSess, "You are now an Unranked Group Ironman.") {
		t.Errorf("mode/messages = %q %v", h.modes[player], playerSess.messages)
	}

	// Choosing again cancels; in a group and from none refuse.
	other, _ := h.player("Bob", "hardcore")
	change = map[string]any{"player": other, "from": "hardcore", "to": "group-unranked", "allowed": true}
	h.state.batch8aChangeMode(change)
	change = map[string]any{"player": other, "from": "hardcore", "to": "group-unranked", "allowed": true}
	h.state.batch8aChangeMode(change)
	if !strings.Contains(change["reason"].(string), "stay as you are") ||
		batch8aAttrInt64(other, batch8aUnrankedAtAttribute) != 0 {
		t.Errorf("cancel = %v", change)
	}
	leader, _ := h.player("Carol", "group")
	h.group(1, leader, leader, other)
	change = map[string]any{"player": other, "from": "hardcore", "to": "group-unranked", "allowed": true}
	h.state.batch8aChangeMode(change)
	if !strings.Contains(change["reason"].(string), "Leave your group first") {
		t.Errorf("in-group change = %v", change)
	}
	regular, _ := h.player("Dave", "none")
	change = map[string]any{"player": regular, "from": "none", "to": "group-unranked", "allowed": true}
	h.state.batch8aChangeMode(change)
	if !strings.Contains(change["reason"].(string), "Only Ironmen") {
		t.Errorf("regular change = %v", change)
	}
	change = map[string]any{"player": other, "from": "hardcore", "to": "group-unranked", "allowed": true, "upgrades": true}
	h.state.batch8aChangeMode(change)
	if change["allowed"] != true {
		t.Error("tutorial upgrade intercepted")
	}
}

func TestBatch8aWealth(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	original, _ := h.player("Bob", "group")
	newcomer, newcomerSess := h.player("Carol", "group")
	record := h.formedRanked(1, leader, leader, original)
	h.group(1, leader, leader, original, newcomer)
	// Carol joined just now: week 0, 1M cap.
	if left, limited := h.state.batch8aRemaining(newcomer); !limited || left != 1000000 {
		t.Fatalf("remaining = %d %v", left, limited)
	}
	if _, limited := h.state.batch8aRemaining(original); limited {
		t.Error("original limited")
	}
	h.ge[100] = 600000
	request := map[string]any{"player": newcomer, "groupId": 1}
	h.state.batch8aStorageLimit(request)
	if request["remaining"] != int64(1000000) {
		t.Errorf("storage limit = %v", request)
	}
	withdraw := map[string]any{"player": newcomer, "items": []map[string]any{{"id": 100, "amount": 2}}, "allowed": true}
	h.state.batch8aCanWithdraw(withdraw)
	if withdraw["allowed"] != false || !strings.Contains(withdraw["reason"].(string), "1,000,000") {
		t.Errorf("can-withdraw = %v", withdraw)
	}
	h.state.batch8aWithdrawn(map[string]any{"player": newcomer, "items": []game.Item{game.NewItem(100, 1)}})
	if left, _ := h.state.batch8aRemaining(newcomer); left != 400000 {
		t.Errorf("remaining after withdrawn = %d", left)
	}
	// Week 2 cap is 50M, counted on its own; week 5 none.
	snapshot := h.groups[newcomer]
	for _, entry := range snapshot["members"].([]map[string]any) {
		if entry["account"] == "carol" {
			entry["joined"] = h.now - 2*batch8aWeekMs
		}
	}
	if left, limited := h.state.batch8aRemaining(newcomer); !limited || left != 50000000 {
		t.Errorf("week 2 remaining = %d %v", left, limited)
	}
	for _, entry := range snapshot["members"].([]map[string]any) {
		if entry["account"] == "carol" {
			entry["joined"] = h.now - 5*batch8aWeekMs
		}
	}
	if _, limited := h.state.batch8aRemaining(newcomer); limited {
		t.Error("week 5 still limited")
	}
	for _, entry := range snapshot["members"].([]map[string]any) {
		if entry["account"] == "carol" {
			entry["joined"] = h.now
		}
	}
	_ = record

	// Trades between group mates.
	leader.Trading().Container().Add(game.NewItem(100, 1), false)
	event := &plugins.CanTradeEvent{Player: leader, Target: newcomer}
	h.state.batch8aCanTrade(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("over-cap trade allowed")
	}
	if !batch8aAnyMessage(newcomerSess, "400,000") {
		t.Errorf("newcomer messages = %v", newcomerSess.messages)
	}
	h.state.batch8aTradeCompleted(&plugins.TradeCompletedEvent{
		Player: newcomer, Partner: leader, Received: []game.Item{game.NewItem(100, 1)},
	})
	if left, _ := h.state.batch8aRemaining(newcomer); left != 0 {
		t.Errorf("remaining after trade = %d", left)
	}
	// An outsider's trade is not counted.
	outsider, _ := h.player("Dave", "group")
	h.state.batch8aTradeCompleted(&plugins.TradeCompletedEvent{
		Player: newcomer, Partner: outsider, Received: []game.Item{game.NewItem(100, 1)},
	})
	if got := record.Received["carol"].Value; got != 1200000 {
		t.Errorf("received = %d", got)
	}
}

func TestBatch8aRestrictions(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	original, _ := h.player("Bob", "group")
	newcomer, newcomerSess := h.player("Carol", "group")
	record := h.formedRanked(1, leader, leader, original)
	h.group(1, leader, leader, original, newcomer)
	h.itemNames[4151] = "Abyssal whip"
	h.itemNames[4152] = "Crystal helm (basic)"

	event := &plugins.CanEquipEvent{Player: newcomer, Item: game.NewItem(4151, 1)}
	h.state.batch8aCanEquipRestricted(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("restricted whip equippable")
	}
	if !batch8aHasMessage(newcomerSess, "You need to have killed Abyssal Sire before you can use that.") {
		t.Errorf("messages = %v", newcomerSess.messages)
	}
	// The Gauntlet's own crystal equipment is excepted.
	event = &plugins.CanEquipEvent{Player: newcomer, Item: game.NewItem(4152, 1)}
	h.state.batch8aCanEquipRestricted(event)
	if event.Allow != nil {
		t.Error("excepted item refused")
	}
	// An original is unrestricted; a kill lifts it; so
	// does a collection-log count.
	event = &plugins.CanEquipEvent{Player: original, Item: game.NewItem(4151, 1)}
	h.state.batch8aCanEquipRestricted(event)
	if event.Allow != nil {
		t.Error("original refused")
	}
	h.npcName = "Abyssal demon"
	h.state.batch8aKill(map[string]any{"player": newcomer, "npcId": 415, "damagers": []*game.Player{newcomer}})
	event = &plugins.CanEquipEvent{Player: newcomer, Item: game.NewItem(4151, 1)}
	h.state.batch8aCanEquipRestricted(event)
	if event.Allow != nil {
		t.Error("whip still refused after the kill")
	}
	// After five weeks the restriction lapses.
	newcomer.SetAttribute(batch8aKillsAttribute, []any{})
	snapshot := h.groups[newcomer]
	for _, entry := range snapshot["members"].([]map[string]any) {
		if entry["account"] == "carol" {
			entry["joined"] = h.now - 5*batch8aWeekMs
		}
	}
	event = &plugins.CanEquipEvent{Player: newcomer, Item: game.NewItem(4151, 1)}
	h.state.batch8aCanEquipRestricted(event)
	if event.Allow != nil {
		t.Error("restriction held past five weeks")
	}

	// Outsider help on a prestige boss costs prestige.
	outsider, _ := h.player("Dave", "none")
	h.npcName = "Nex"
	h.state.batch8aKill(map[string]any{
		"player": leader, "npcId": 11278,
		"damagers": []*game.Player{leader, original},
	})
	if !record.Prestige {
		t.Fatal("group-only kill cost prestige")
	}
	h.state.batch8aKill(map[string]any{
		"player": leader, "npcId": 11278,
		"damagers": []*game.Player{leader, outsider},
	})
	if record.Prestige {
		t.Error("outsider-assisted kill kept prestige")
	}
}

func TestBatch8aPvm(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	member, memberSess := h.player("Bob", "group")
	record := h.formedRanked(1, leader, leader, member)
	outsider, _ := h.player("Carol", "none")

	// Prestige: warn, then go ahead, then lose it on start.
	request := map[string]any{
		"players":  []*game.Player{leader, member, outsider},
		"activity": "Chambers of Xeric", "allowed": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "Start again") {
		t.Fatalf("first start = %v", request)
	}
	if !batch8aAnyMessage(memberSess, "will cost your group its Group Prestige") {
		t.Errorf("member messages = %v", memberSess.messages)
	}
	request = map[string]any{
		"players":  []*game.Player{leader, member, outsider},
		"activity": "Chambers of Xeric", "allowed": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != true {
		t.Fatalf("second start = %v", request)
	}
	h.state.batch8aPvmStarted(map[string]any{"players": []*game.Player{leader, member, outsider}})
	if record.Prestige {
		t.Error("prestige survived the start")
	}
	// Group-only starts never warn.
	record.Prestige = true
	request = map[string]any{"players": []*game.Player{leader, member}, "activity": "Nex", "allowed": true}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != true {
		t.Error("group-only start refused")
	}
	// The confirms path warns the asker only.
	request = map[string]any{
		"players": []*game.Player{leader, outsider}, "activity": "Theatre of Blood",
		"allowed": true, "confirms": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != true {
		t.Error("confirms path refused")
	}
	request = map[string]any{
		"players": []*game.Player{leader, outsider}, "activity": "Theatre of Blood", "allowed": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != true {
		t.Error("warned start refused")
	}

	// Hardcore with outsiders is refused outright.
	hcLeader, _ := h.player("Dave", "group-hardcore")
	hcMember, _ := h.player("Erin", "group-hardcore")
	h.group(2, hcLeader, hcLeader, hcMember)
	h.state.batch8aForm(hcLeader, false)
	request = map[string]any{
		"players": []*game.Player{hcLeader, hcMember, outsider}, "activity": "Nex", "allowed": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "Dave is in a Hardcore group") {
		t.Errorf("hardcore start = %v", request)
	}
	request = map[string]any{
		"players": []*game.Player{outsider, hcMember}, "entrant": hcMember,
		"activity": "Nex", "allowed": true,
	}
	h.state.batch8aPvmCanStart(request)
	if request["allowed"] != false || !strings.Contains(request["reason"].(string), "Your group is a Hardcore group") {
		t.Errorf("hardcore entrant = %v", request)
	}
	// Team size is the group.
	size := map[string]any{"player": leader, "size": 5}
	h.state.batch8aTeamSize(size)
	if size["size"] != 2 {
		t.Errorf("team size = %v", size)
	}
	size = map[string]any{"player": outsider, "size": 5}
	h.state.batch8aTeamSize(size)
	if size["size"] != 5 {
		t.Errorf("outsider team size = %v", size)
	}
}

func TestBatch8aUnlocks(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")
	record := h.formedRanked(1, leader, leader, member)
	questCondition := batch8aUnlockConditions[29]
	totalCondition := batch8aUnlockConditions[44]
	h.tasks = []batch8aUnlockTask{
		{bit: 29, slots: 5, condition: &questCondition},
		{bit: 44, slots: 10, condition: &totalCondition},
	}
	leader.SetAttribute("quest.points", 60)

	// Not eligible for five weeks after forming.
	if weeks := h.state.batch8aWeeksToWait(record); weeks != 5 {
		t.Errorf("weeks to wait = %d", weeks)
	}
	request := map[string]any{"player": leader, "groupId": 1}
	h.state.batch8aCapacity(request)
	if request["capacity"] != 80 || len(record.Unlocks) != 0 {
		t.Errorf("early capacity = %v unlocks %v", request, record.Unlocks)
	}
	h.now += 5 * batch8aWeekMs
	if weeks := h.state.batch8aWeeksToWait(record); weeks != 0 {
		t.Errorf("weeks to wait after five = %d", weeks)
	}
	request = map[string]any{"player": leader, "groupId": 1}
	h.state.batch8aCapacity(request)
	if request["capacity"] != 85 || len(record.Unlocks) != 1 || record.Unlocks[0] != 29 {
		t.Errorf("capacity = %v unlocks %v", request, record.Unlocks)
	}
	if !batch8aHasMessage(leaderSess, "Your group storage has gained 5 spaces, 85 in all.") {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}
	// Total level 500 unlocks the second task.
	for skill := 0; skill < game.SkillCount; skill++ {
		leader.Skills().SetMaxLevel(skill, 25)
	}
	request = map[string]any{"player": leader, "groupId": 1}
	h.state.batch8aCapacity(request)
	if request["capacity"] != 95 {
		t.Errorf("capacity = %v", request)
	}
	if words := batch8aBitWords(record); words[0] != 1<<29 || words[1] != 1<<12 {
		t.Errorf("bit words = %v", words)
	}
	// The unlocks button shows varps, popup and script;
	// Close emits popup-closed for the storage host.
	sharedPopup, _ := h.id("component", "shared_bank:popup")
	button := map[string]any{"player": leader, "groupId": 1, "popup": sharedPopup}
	h.state.batch8aStorageButton(button)
	if button["handled"] != true || len(leaderSess.subInterfaces) != 1 {
		t.Errorf("button = %v subInterfaces %v", button, leaderSess.subInterfaces)
	}
	if1, _ := h.id("varp", "if1")
	if leaderSess.varps[if1] != 1<<29 {
		t.Errorf("if1 varp = %d", leaderSess.varps[if1])
	}
	exit, _ := h.id("component", "gim_shared_bank_unlocks:exit")
	h.state.batch8aUnlocksClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: exit})
	if len(leaderSess.closedSubs) != 1 || len(h.emitsNamed("group-storage:popup-closed")) != 1 {
		t.Errorf("closed = %v emits %v", leaderSess.closedSubs, h.emits)
	}
	// Diary and combat-achievement conditions ask out.
	diaryCondition := batch8aUnlockConditions[36]
	if h.state.batch8aMet(leader, &diaryCondition) {
		t.Error("diary condition met unanswered")
	}
	h.diaryDone = true
	if !h.state.batch8aMet(leader, &diaryCondition) {
		t.Error("diary condition unmet when answered")
	}
	caCondition := batch8aUnlockConditions[40]
	if h.state.batch8aMet(leader, &caCondition) {
		t.Error("CA condition met unanswered")
	}
	h.caDone = true
	if !h.state.batch8aMet(leader, &caCondition) {
		t.Error("CA condition unmet when answered")
	}
	// Spaces cap at 200.
	record.Unlocks = []int{29, 44}
	h.tasks = []batch8aUnlockTask{{bit: 29, slots: 500}, {bit: 44, slots: 500}}
	h.state.unlockTasks = nil
	h.state.tasksBuilt = false
	if spaces := h.state.batch8aSpaces(record); spaces != 200 {
		t.Errorf("spaces = %d", spaces)
	}
}

func TestBatch8aChat(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, memberSess := h.player("Bob", "group")
	ignorer, ignorerSess := h.player("Carol", "group")
	h.group(1, leader, leader, member, ignorer)
	ignorer.Relations().AddIgnore(leader.GetLongUsername())

	event := &plugins.SocialPacketEvent{
		Player: leader,
		Packet: game.SocialPacket{Kind: game.SocialPacketClanChat, ClanType: 1, Text: "  hello <b>group</b>  "},
	}
	h.state.batch8aChat(event)
	if !event.Handled {
		t.Fatal("group line not handled")
	}
	if len(memberSess.packets) != 1 || len(leaderSess.packets) != 1 {
		t.Errorf("packets leader/member = %d/%d", len(leaderSess.packets), len(memberSess.packets))
	}
	if !strings.Contains(string(memberSess.packets[0]), "|hello bgroup/b") {
		t.Errorf("packet = %q", memberSess.packets[0])
	}
	if len(ignorerSess.packets) != 0 {
		t.Error("ignoring member got the line")
	}
	// Other clan types and non-group speakers.
	event = &plugins.SocialPacketEvent{
		Player: leader,
		Packet: game.SocialPacket{Kind: game.SocialPacketClanChat, ClanType: 0, Text: "hi"},
	}
	h.state.batch8aChat(event)
	if event.Handled {
		t.Error("clan type 0 claimed")
	}
	outsider, outsiderSess := h.player("Dave", "group")
	event = &plugins.SocialPacketEvent{
		Player: outsider,
		Packet: game.SocialPacket{Kind: game.SocialPacketClanChat, ClanType: 1, Text: "hi"},
	}
	h.state.batch8aChat(event)
	if !event.Handled || !batch8aHasMessage(outsiderSess, "You are not in a group.") {
		t.Errorf("outsider handled/messages = %v %v", event.Handled, outsiderSess.messages)
	}
}

func TestBatch8aCommandsAndEvents(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group-hardcore")
	member, _ := h.player("Bob", "group-hardcore")
	snapshot := h.group(1, leader, leader, member)
	h.state.batch8aCommand(&game.CommandEvent{Player: leader, Parts: []string{"gim"}})
	if !batch8aAnyMessage(leaderSess, "Hardcore Group Ironman, forming (::gim form), no Group Prestige") {
		t.Errorf("describe = %v", leaderSess.messages)
	}
	h.state.batch8aCommand(&game.CommandEvent{Player: leader, Parts: []string{"gim", "form"}})
	h.state.batch8aCommand(&game.CommandEvent{Player: leader, Parts: []string{"gim", "info"}})
	if !batch8aAnyMessage(leaderSess, "formed, Group Prestige, 2 lives left, you have Individual Prestige") {
		t.Errorf("describe formed = %v", leaderSess.messages)
	}
	h.state.batch8aCommand(&game.CommandEvent{Player: leader, Parts: []string{"gim", "wat"}})
	if !batch8aHasMessage(leaderSess, batch8aGimUsage) {
		t.Errorf("usage = %v", leaderSess.messages)
	}

	// grouping:changed dispatch: left costs a life and
	// sets the pending choice; disbanded drops the record.
	h.state.batch8aChanged(map[string]any{
		"type": "left", "group": snapshot, "groupId": 1, "target": "bob",
	})
	if h.state.batch8aStoreGet(1).Lives != 1 || !h.state.batch8aHasPendingChoice("bob") {
		t.Errorf("after left: record %+v pending %v",
			h.state.batch8aStoreGet(1), h.state.batch8aHasPendingChoice("bob"))
	}
	h.state.batch8aChanged(map[string]any{"type": "disbanded", "groupId": 1})
	if h.state.batch8aStoreGet(1) != nil {
		t.Error("record survived disband")
	}
}

func TestBatch8aGoSnapshotDerivationAndInert(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")
	// The Go Grouping snapshot shape: no ironman flag,
	// no name, members with account/name/role/online/joined.
	snapshot := map[string]any{
		"id": 5, "profile": "main", "cap": 5, "leader": "alice",
		"members": []map[string]any{
			{"account": "alice", "name": "Alice", "role": "leader", "online": true, "joined": h.now},
			{"account": "bob", "name": "Bob", "role": "member", "online": true, "joined": h.now},
		},
		"invites": []map[string]any{},
	}
	h.groups[leader] = snapshot
	h.groups[member] = snapshot
	group, memberEntry, account := h.state.batch8aGroupOf(member)
	if group == nil || !group.ironman || account != "bob" ||
		memberEntry == nil || memberEntry.role != "member" {
		t.Fatalf("derived group = %+v member %+v account %q", group, memberEntry, account)
	}
	if !h.state.batch8aForm(leader, false) {
		t.Error("could not form from a Go-shaped snapshot")
	}
	// The record alone marks the group Ironman once
	// nobody logged in plays a Group Ironman mode.
	h.modes[leader] = "none"
	h.modes[member] = "none"
	if group, _, _ := h.state.batch8aGroupOf(member); group == nil || !group.ironman {
		t.Error("record did not mark the group Ironman")
	}

	// Without Ironman answering, nobody is a Group
	// Ironman and mode queries read "none".
	h2 := batch8aNewHarness(t)
	player, _ := h2.player("Alice", "")
	if h2.state.batch8aModeOf(player) != "none" || h2.state.batch8aIsGroupIronman(player) {
		t.Error("unanswered ironman:mode not none")
	}
	if batch8aVariantOfMode("group") != "ranked" || batch8aModeOfVariant("hardcore") != "group-hardcore" {
		t.Error("variant tables wrong")
	}
}

func TestBatch8aNode(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")
	h.group(1, leader, leader, member)
	lumbridge, _ := h.id("loc", "gim_portal_lumbridge")
	nodePortal, _ := h.id("loc", "gim_portal")
	boat, _ := h.id("loc", "gim_boat")
	chest, _ := h.id("loc", "gim_bank_chest")

	// Lumbridge portal to The Node; other portals fall through.
	if !h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: leader, ObjectID: lumbridge}) {
		t.Fatal("lumbridge portal refused")
	}
	if len(h.teleports) != 1 || h.teleports[0] != batch8aNodeArrival {
		t.Errorf("teleports = %v", h.teleports)
	}
	if h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: leader, ObjectID: 12345}) {
		t.Error("foreign portal claimed")
	}
	// Forming group: told to form or leave first.
	h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: leader, ObjectID: nodePortal})
	if !batch8aHasMessage(leaderSess, batch8aNotFormed) || len(h.teleports) != 1 {
		t.Errorf("forming portal messages/teleports = %v %v", leaderSess.messages, h.teleports)
	}
	// Formed: mainland, experienced.
	h.state.batch8aForm(leader, false)
	h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: leader, ObjectID: nodePortal})
	if len(h.teleports) != 2 || h.teleports[1] != batch8aLumbridgeArrival || !batch8aIsExperienced(leader) {
		t.Errorf("teleports/experienced = %v %v", h.teleports, batch8aIsExperienced(leader))
	}
	// No group: choose a mode first.
	solo, _ := h.player("Carol", "group")
	h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: solo, ObjectID: nodePortal})
	prompt := h.prompts[len(h.prompts)-1]
	if prompt.title != batch8aChooseMode || len(prompt.labels) != 5 {
		t.Fatalf("prompt = %+v", prompt)
	}
	prompt.choose[0]() // Become an Ironman.
	if h.modes[solo] != "ironman" || !batch8aIsExperienced(solo) {
		t.Errorf("solo mode/experienced = %q %v", h.modes[solo], batch8aIsExperienced(solo))
	}
	// A non-Group-Ironman is refused everywhere.
	regular, regularSess := h.player("Dave", "none")
	h.state.batch8aPortal(&plugins.ObjectInteractionEvent{Player: regular, ObjectID: lumbridge})
	h.state.batch8aRowboat(&plugins.ObjectInteractionEvent{Player: regular, ObjectID: boat})
	if !batch8aHasMessage(regularSess, batch8aNotGroupIronman) ||
		!batch8aHasMessage(regularSess, batch8aBoatRefused) {
		t.Errorf("regular messages = %v", regularSess.messages)
	}
	// Rowboat and helm teleport to The Node.
	before := len(h.teleports)
	h.state.batch8aRowboat(&plugins.ObjectInteractionEvent{Player: member, ObjectID: boat})
	h.state.batch8aHelmTeleport(&plugins.PluginItemActionEvent{Player: member})
	if len(h.teleports) != before+2 {
		t.Errorf("teleports = %v", h.teleports)
	}
	if len(h.emitsNamed("tutorial-island:leave")) != 1 {
		t.Error("rowboat did not ask tutorial-island:leave")
	}
	// Maggie's bank: new adventurers only.
	h.state.batch8aChest(&plugins.ObjectInteractionEvent{Player: member, ObjectID: chest})
	if h.banks != 1 {
		t.Error("chest did not open the bank")
	}
	h.state.batch8aMaggieBank(&plugins.NpcInteractionEvent{Player: leader})
	if h.banks != 1 || !batch8aHasMessage(leaderSess, batch8aBankRefused) {
		t.Errorf("banks/messages = %d %v", h.banks, leaderSess.messages)
	}
	// Tutorial destination.
	request := map[string]any{"player": member}
	h.state.batch8aTutorialDestination(request)
	if request["location"] != batch8aNodeArrival || request["welcome"] != batch8aArrived {
		t.Errorf("destination = %v", request)
	}
	// Tony's choices.
	choice := &game.NpcDialogueChoiceEvent{
		Player: leader, DefinitionName: batch8aTonyName, Option: batch8aManageOption,
	}
	h.state.batch8aNodeChoice(choice)
	if !choice.End {
		t.Error("manage choice did not end the dialogue")
	}
	prompt = h.prompts[len(h.prompts)-1]
	if len(prompt.labels) != 5 || prompt.labels[0] != batch8aStatusOption {
		t.Errorf("manage prompt = %+v", prompt)
	}
	h.state.batch8aNodeChoice(&game.NpcDialogueChoiceEvent{
		Player: member, DefinitionName: batch8aTonyName, Option: batch8aYesLeave,
	})
	if len(h.emitsNamed("grouping:leave")) != 1 {
		t.Error("leave choice did not emit grouping:leave")
	}
	rename := &game.NpcDialogueChoiceEvent{
		Player: leader, DefinitionName: batch8aTonyName, Option: batch8aRenameOption,
	}
	h.state.batch8aNodeChoice(rename)
	if !rename.End || len(leaderSess.enterPrompts) != 1 {
		t.Errorf("rename end/prompts = %v %v", rename.End, leaderSess.enterPrompts)
	}
	leader.GetEnteredSyntaxAction().Execute("New Name")
	renames := h.emitsNamed("grouping:rename")
	if len(renames) != 1 || renames[0].(map[string]any)["name"] != "New Name" {
		t.Errorf("renames = %v", renames)
	}
	bankChoice := &game.NpcDialogueChoiceEvent{
		Player: member, DefinitionName: batch8aMaggieName, Option: batch8aBankOption,
	}
	h.state.batch8aNodeChoice(bankChoice)
	if !bankChoice.End || h.banks != 2 {
		t.Errorf("bank choice end/banks = %v %d", bankChoice.End, h.banks)
	}
	// No group: Tony offers creation.
	groupless, _ := h.player("Erin", "group")
	h.state.batch8aNodeChoice(&game.NpcDialogueChoiceEvent{
		Player: groupless, DefinitionName: batch8aTonyName, Option: batch8aManageOption,
	})
	prompt = h.prompts[len(h.prompts)-1]
	if len(prompt.labels) != 2 || prompt.labels[0] != batch8aCreateOption {
		t.Fatalf("create prompt = %+v", prompt)
	}
	prompt.choose[0]()
	if len(h.emitsNamed("grouping:create")) != 1 {
		t.Error("create did not emit grouping:create")
	}
}

func TestBatch8aArmour(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, _ := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")
	third, _ := h.player("Carol", "group")
	h.group(1, leader, leader, member, third)

	if line := h.state.batch8aGiveArmour(leader); line != batch8aArmourGiven {
		t.Fatalf("give = %q", line)
	}
	platebody, _ := h.id("obj", "group_ironman_platebody03")
	if !leader.Inventory().ContainsNumber(platebody) {
		t.Error("size-3 platebody not given")
	}
	if line := h.state.batch8aGiveArmour(leader); line != batch8aArmourAlready {
		t.Errorf("second give = %q", line)
	}
	// A wrong-size platebody crumbles on equip.
	wrong, _ := h.id("obj", "group_ironman_platebody02")
	leader.Inventory().Add(game.NewItem(wrong, 1), false)
	event := &plugins.CanEquipEvent{Player: leader, Item: game.NewItem(wrong, 1)}
	h.state.batch8aCrumble(event)
	if event.Allow == nil || *event.Allow || leader.Inventory().ContainsNumber(wrong) {
		t.Error("wrong-size platebody did not crumble")
	}
	event = &plugins.CanEquipEvent{Player: leader, Item: game.NewItem(platebody, 1)}
	h.state.batch8aCrumble(event)
	if event.Allow != nil {
		t.Error("right-size platebody refused")
	}
	// Adam's set.
	request := map[string]any{"player": leader}
	h.state.batch8aAdamArmour(request)
	if items, _ := request["items"].([]int); len(items) != 4 {
		t.Errorf("adam items = %v", request["items"])
	}

	// The other crate switches mode (before the mainland,
	// outside a group), crumbling the old armour.
	solo, soloSess := h.player("Dave", "group")
	rankedHelm, _ := h.id("obj", "group_ironman_helm")
	solo.Inventory().Add(game.NewItem(rankedHelm, 1), false)
	hardcoreCrate, _ := h.id("loc", "gim_armour_crate_hardcore")
	h.state.batch8aCrate(&plugins.ObjectInteractionEvent{Player: solo, ObjectID: hardcoreCrate})
	prompt := h.prompts[len(h.prompts)-1]
	if !strings.Contains(prompt.title, "Become a Hardcore Group Ironman?") ||
		!strings.Contains(prompt.title, "old armour will crumble") {
		t.Fatalf("crate prompt = %q", prompt.title)
	}
	prompt.choose[0]()
	if h.modes[solo] != "group-hardcore" {
		t.Errorf("solo mode = %q", h.modes[solo])
	}
	if solo.Inventory().ContainsNumber(rankedHelm) {
		t.Error("old armour kept")
	}
	hardcoreHelm, _ := h.id("obj", "hardcore_group_ironman_helm")
	if !solo.Inventory().ContainsNumber(hardcoreHelm) {
		t.Error("hardcore set not given")
	}
	if !batch8aHasMessage(soloSess, batch8aArmourOldArmour) {
		t.Errorf("solo messages = %v", soloSess.messages)
	}
	// Own crate just hands out; unranked at the hardcore
	// crate is refused; experienced players are told no.
	rankedCrate, _ := h.id("loc", "gim_armour_crate")
	unranked, unrankedSess := h.player("Erin", "group-unranked")
	h.state.batch8aCrate(&plugins.ObjectInteractionEvent{Player: unranked, ObjectID: hardcoreCrate})
	if !batch8aHasMessage(unrankedSess, batch8aArmourUnranked) {
		t.Errorf("unranked messages = %v", unrankedSess.messages)
	}
	h.state.batch8aCrate(&plugins.ObjectInteractionEvent{Player: unranked, ObjectID: rankedCrate})
	unrankedHelm, _ := h.id("obj", "group_ironman_helm_unranked")
	if !unranked.Inventory().ContainsNumber(unrankedHelm) {
		t.Error("unranked set not given at the ranked crate")
	}
	experienced, _ := h.player("Frank", "group")
	experienced.SetAttribute(batch8aExperiencedAttribute, true)
	h.state.batch8aCrate(&plugins.ObjectInteractionEvent{Player: experienced, ObjectID: hardcoreCrate})
	if h.modes[experienced] != "group" {
		t.Error("experienced player switched mode")
	}
}

func TestBatch8aTab(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, _ := h.player("Bob", "group")

	// No group: the limited panel.
	request := map[string]any{"player": leader}
	h.state.batch8aGimTab(request)
	limited, _ := h.id("interface", "gim_limited_sidepanel")
	if request["tab"] != 4 || request["group"] != limited {
		t.Fatalf("limited tab = %v", request)
	}
	request["onMount"].(func())()
	if len(leaderSess.packets) != 2 || len(leaderSess.scripts) != 1 ||
		leaderSess.scripts[0] != batch8aLimitedScript {
		t.Errorf("limited mount packets/scripts = %d %v", len(leaderSess.packets), leaderSess.scripts)
	}
	// Create Group only works on The Node.
	button, _ := h.id("component", "gim_limited_sidepanel:button")
	leader.SetLocation(game.Location{X: 3200, Y: 3200})
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: button})
	if len(h.emitsNamed("grouping:create")) != 0 {
		t.Error("created off The Node")
	}
	leader.SetLocation(game.Location{X: 3100, Y: 3040})
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: button})
	if len(h.emitsNamed("grouping:create")) != 1 {
		t.Error("not created on The Node")
	}

	// Forming: the creation panel; Confirm forms, Cancel
	// disbands for the leader, contents kicks.
	h.group(1, leader, leader, member)
	request = map[string]any{"player": leader}
	h.state.batch8aGimTab(request)
	creation, _ := h.id("interface", "gim_creation_sidepanel")
	if request["group"] != creation {
		t.Fatalf("creation tab = %v", request)
	}
	request["onMount"].(func())()
	inviteHelp, _ := h.id("component", "gim_creation_sidepanel:invite")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: inviteHelp})
	if !batch8aHasMessage(leaderSess, batch8aInviteHelp) {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}
	contents, _ := h.id("component", "gim_creation_sidepanel:contents")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{
		Player: leader, ButtonID: contents, Slot: 1, HasSlot: true,
	})
	kicks := h.emitsNamed("grouping:kick")
	if len(kicks) != 1 || kicks[0].(map[string]any)["target"] != "Bob" {
		t.Errorf("kicks = %v", kicks)
	}
	nameButton, _ := h.id("component", "gim_creation_sidepanel:name")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: nameButton})
	if len(leaderSess.enterPrompts) != 1 {
		t.Errorf("name prompts = %v", leaderSess.enterPrompts)
	}
	confirm, _ := h.id("component", "gim_creation_sidepanel:confirm")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: confirm})
	if record := h.state.batch8aStoreGet(1); record == nil || record.Formed == 0 {
		t.Fatal("Confirm did not form the group")
	}
	// Formed: the side panel with clan packets; Invite
	// toggles; Settings opens; Refresh refreshes.
	request = map[string]any{"player": leader}
	h.state.batch8aGimTab(request)
	sidepanel, _ := h.id("interface", "gim_sidepanel")
	if request["group"] != sidepanel {
		t.Fatalf("formed tab = %v", request)
	}
	packetsBefore := len(leaderSess.packets)
	request["onMount"].(func())()
	if len(leaderSess.packets) != packetsBefore+2 {
		t.Errorf("formed mount packets = %d", len(leaderSess.packets))
	}
	affinity, _ := h.id("varbit", "gim_affinitystatus")
	if leaderSess.varbits[affinity] != 3 {
		t.Errorf("affinity = %d", leaderSess.varbits[affinity])
	}
	invite, _ := h.id("component", "gim_sidepanel:invite")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: invite})
	invitation, _ := h.id("varbit", "gim_invitationstatus")
	if leaderSess.varbits[invitation] != batch8aStatusInviting {
		t.Errorf("invitation status = %d", leaderSess.varbits[invitation])
	}
	refresh, _ := h.id("component", "gim_sidepanel:refresh")
	h.state.batch8aTabClick(&plugins.InterfaceActionClickEvent{Player: leader, ButtonID: refresh})
	if len(h.emitsNamed("side-channels:refresh")) == 0 {
		t.Error("refresh did not emit")
	}
	// A record change refreshes logged-in members; a
	// mode change refreshes the player.
	before := len(h.emitsNamed("side-channels:refresh"))
	h.state.batch8aStoreUpdate(h.state.batch8aStoreGet(1))
	h.state.batch8aModeChanged(map[string]any{"player": member})
	if got := len(h.emitsNamed("side-channels:refresh")); got != before+3 {
		t.Errorf("refreshes = %d, want %d", got, before+3)
	}
	// grouping:changed refreshes the touched players.
	h.state.batch8aTabChanged(map[string]any{"players": []*game.Player{leader}})
	if got := len(h.emitsNamed("side-channels:refresh")); got != before+4 {
		t.Errorf("refreshes = %d", got)
	}
	// Not a Group Ironman: no tab answer.
	regular, _ := h.player("Carol", "none")
	request = map[string]any{"player": regular}
	h.state.batch8aGimTab(request)
	if _, present := request["tab"]; present {
		t.Error("regular player got a GIM tab")
	}
}

func TestBatch8aSettings(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, memberSess := h.player("Bob", "group")
	h.group(1, leader, leader, member)
	h.state.batch8aForm(leader, false)

	h.state.batch8aSettingsOpen(leader)
	settings, _ := h.id("interface", "gim_settings")
	if len(leaderSess.ifaces) != 1 || leaderSess.ifaces[0] != settings {
		t.Errorf("interfaces = %v", leaderSess.ifaces)
	}
	if len(leaderSess.scripts) != 4 || leaderSess.scripts[0] != batch8aStaticScript {
		t.Errorf("scripts = %v", leaderSess.scripts)
	}
	uid := func(name string) int {
		id, _ := h.id("component", "gim_settings:"+name)
		return id
	}
	click := func(player *game.Player, name string) {
		h.state.batch8aSettingsClick(&plugins.InterfaceActionClickEvent{Player: player, ButtonID: uid(name)})
	}
	click(leader, "hiscores")
	if !batch8aHasMessage(leaderSess, batch8aNotAvailable) {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}
	click(member, "name")
	if !batch8aHasMessage(memberSess, batch8aNotLeader) {
		t.Errorf("member messages = %v", memberSess.messages)
	}
	click(leader, "name")
	if len(leaderSess.enterPrompts) != 1 {
		t.Errorf("rename prompts = %v", leaderSess.enterPrompts)
	}
	click(leader, "abdication")
	prompt := h.prompts[len(h.prompts)-1]
	if prompt.title != batch8aWhoLeads || len(prompt.labels) != 1 {
		t.Fatalf("step-down prompt = %+v", prompt)
	}
	prompt.choose[0]()
	if len(h.emitsNamed("grouping:promote")) != 1 {
		t.Error("promote not emitted")
	}
	click(leader, "members")
	prompt = h.prompts[len(h.prompts)-1]
	if prompt.title != batch8aWhichMember {
		t.Fatalf("members prompt = %+v", prompt)
	}
	prompt.choose[0]()
	prompt = h.prompts[len(h.prompts)-1]
	if prompt.title != "Remove Bob from the group?" {
		t.Fatalf("remove prompt = %+v", prompt)
	}
	prompt.choose[0]()
	if len(h.emitsNamed("grouping:kick")) != 1 {
		t.Error("kick not emitted")
	}
	click(leader, "quit")
	if len(h.emitsNamed("grouping:leave")) != 1 {
		t.Error("leave not emitted")
	}
	click(leader, "storage_unlocks")
	if len(leaderSess.subInterfaces) != 1 {
		t.Errorf("unlocks subInterfaces = %v", leaderSess.subInterfaces)
	}
	click(leader, "close")
	if leaderSess.removals != 1 {
		t.Errorf("removals = %d", leaderSess.removals)
	}
	// grouping:changed redraws rows for whoever has the
	// settings open.
	leader.SetInterfaceId(settings)
	scriptsBefore := len(leaderSess.scripts)
	h.state.batch8aSettingsChanged(map[string]any{"players": []*game.Player{leader, member}})
	if len(leaderSess.scripts) != scriptsBefore+4 {
		t.Errorf("scripts after changed = %d", len(leaderSess.scripts))
	}
}

func TestBatch8aRecruitingAndHouses(t *testing.T) {
	h := batch8aNewHarness(t)
	leader, leaderSess := h.player("Alice", "group")
	member, memberSess := h.player("Bob", "group")
	target, targetSess := h.player("Carol", "group")
	snapshot := h.group(1, leader, leader, member)

	// Apply on The Node invites; a member may not.
	route := &plugins.PlayerOptionRouteEvent{Player: leader, Target: target, Option: 1}
	h.state.batch8aApply(route)
	if !route.Handled || len(h.emitsNamed("grouping:invite")) != 1 {
		t.Errorf("apply handled/invites = %v %d", route.Handled, len(h.emitsNamed("grouping:invite")))
	}
	route = &plugins.PlayerOptionRouteEvent{Player: member, Target: target, Option: 1}
	h.state.batch8aApply(route)
	if !batch8aHasMessage(memberSess, batch8aLeaderOnly) {
		t.Errorf("member messages = %v", memberSess.messages)
	}
	// Off The Node, Apply is not claimed.
	leader.SetLocation(game.Location{X: 3200, Y: 3200})
	route = &plugins.PlayerOptionRouteEvent{Player: leader, Target: target, Option: 1}
	h.state.batch8aApply(route)
	if route.Handled {
		t.Error("apply claimed off The Node")
	}
	leader.SetLocation(game.Location{X: 3100, Y: 3040})
	// Formed group: Inviting must be on.
	h.state.batch8aForm(leader, false)
	route = &plugins.PlayerOptionRouteEvent{Player: leader, Target: target, Option: 1}
	h.state.batch8aApply(route)
	if !batch8aHasMessage(leaderSess, batch8aNotInviting) {
		t.Errorf("leader messages = %v", leaderSess.messages)
	}
	h.state.batch8aToggleInviting(leader)
	route = &plugins.PlayerOptionRouteEvent{Player: leader, Target: target, Option: 1}
	h.state.batch8aApply(route)
	if len(h.emitsNamed("grouping:invite")) != 2 {
		t.Error("inviting leader could not apply")
	}
	// The creation panel's Invite target.
	inviteUID, _ := h.id("component", "gim_creation_sidepanel:invite")
	spell := map[string]any{"player": leader, "target": target, "spellWidget": inviteUID}
	h.state.batch8aTargetInvite(spell)
	if spell["handled"] != true || len(h.emitsNamed("grouping:invite")) != 3 {
		t.Errorf("target invite = %v", spell)
	}
	// The invitation chat line (formed: 112).
	h.state.batch8aInvited(map[string]any{
		"type": "invited", "group": snapshot, "actor": "alice", "target": "carol",
	})
	if len(targetSess.packets) != 1 ||
		!strings.Contains(string(targetSess.packets[0]), "|Alice wants you to join their group.") {
		t.Errorf("invitee packets = %q", targetSess.packets)
	}
	// The Node area shows and hides Apply.
	area := h.state.batch8aNodeArea()
	area.PostEnterHook(leader)
	area.PostLeaveHook(leader, false)
	if len(leaderSess.playerOptions) != 2 ||
		leaderSess.playerOptions[0] != "Apply" || leaderSess.playerOptions[1] != "" {
		t.Errorf("player options = %v", leaderSess.playerOptions)
	}

	// Houses: choose, previous, and the refusals.
	var picked *game.Player
	request := map[string]any{
		"player": leader, "previous": false,
		"pick": func(player *game.Player) { picked = player },
	}
	h.state.batch8aGroupHouse(request)
	if request["handled"] != true {
		t.Fatal("group house not handled")
	}
	prompt := h.prompts[len(h.prompts)-1]
	if prompt.title != batch8aHouseTitle || len(prompt.labels) != 1 || prompt.labels[0] != "Bob" {
		t.Fatalf("house prompt = %+v", prompt)
	}
	prompt.choose[0]()
	if picked != member || leader.GetAttribute(batch8aLastHouseAttribute) != "bob" {
		t.Errorf("picked/last = %v %v", picked, leader.GetAttribute(batch8aLastHouseAttribute))
	}
	picked = nil
	h.state.batch8aGroupHouse(map[string]any{
		"player": leader, "previous": true,
		"pick": func(player *game.Player) { picked = player },
	})
	if picked != member {
		t.Error("previous house not picked")
	}
	solo, soloSess := h.player("Dave", "group")
	h.group(2, solo, solo)
	h.state.batch8aGroupHouse(map[string]any{"player": solo, "previous": true, "pick": func(*game.Player) {}})
	h.state.batch8aGroupHouse(map[string]any{"player": solo, "previous": false, "pick": func(*game.Player) {}})
	if !batch8aHasMessage(soloSess, batch8aHouseNoPrevious) ||
		!batch8aHasMessage(soloSess, batch8aHouseNoneOnline) {
		t.Errorf("solo messages = %v", soloSess.messages)
	}
}
