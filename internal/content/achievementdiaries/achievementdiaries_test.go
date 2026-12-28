package achievementdiaries

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeSender implements SessionPort + the package sender surface.
type fakeSender struct {
	open     bool
	varbits  [][2]int
	varbit   map[int]int
	varps    map[int]int
	scripts  []int
	mounts   [][3]int
	strings  map[int]string
	removals int
	messages []string
	flags    [][4]int
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbit: map[int]int{}, varps: map[int]int{}, strings: map[int]string{}}
}
func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) SendVarp(id, value int)            { s.varps[id] = value }
func (s *fakeSender) GetVarp(id int) int                { return s.varps[id] }
func (s *fakeSender) GetVarbit(id int) int              { return s.varbit[id] }
func (s *fakeSender) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, [2]int{id, value})
	s.varbit[id] = value
}
func (s *fakeSender) SendString(text string, uid int) { s.strings[uid] = text }
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}
func (s *fakeSender) SendInterface(id int) {}
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
}
func (s *fakeSender) SendInterfaceRemoval() { s.removals++ }
func (s *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	s.flags = append(s.flags, [4]int{uid, from, to, flags})
}
func (s *fakeSender) SendSound(id, volume, delay int) {}
func (s *fakeSender) SendGameMessage(text string)     { s.messages = append(s.messages, text) }

func testState(t *testing.T) *state {
	t.Helper()
	tables, err := Load("../../../" + DefaultPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	s := newState()
	s.tables = tables
	return s
}

func testPlayer(at game.Location) (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", at)
	sess := newFakeSender()
	p.Session = sess
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 10)
	return p, sess
}

func TestLoadCounts(t *testing.T) {
	s := testState(t)
	if len(s.tables.Diaries) != 12 {
		t.Fatalf("diaries = %d", len(s.tables.Diaries))
	}
	lumbridge := s.tables.ByKey["lumbridge"]
	if lumbridge == nil || lumbridge.NPC != "Mikasi" || lumbridge.Index != 6 {
		t.Fatalf("lumbridge = %+v", lumbridge)
	}
	if got := len(lumbridge.Tiers["easy"].Tasks); got != 12 {
		t.Fatalf("lumbridge easy tasks = %d", got)
	}
	if lamp := s.tables.Lamps[13145]; lamp.XP != 2500 || lamp.MinLevel != 30 {
		t.Fatalf("lamp 13145 = %+v", lamp)
	}
}

func TestCompleteTaskIdempotentAndVarbits(t *testing.T) {
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	task := "learn-your-age-from-hans-in-lumbridge"
	if !s.completeTask(p, "lumbridge", task) {
		t.Fatal("first complete returned false")
	}
	if s.completeTask(p, "lumbridge", task) {
		t.Fatal("second complete returned true")
	}
	if s.completeTask(p, "lumbridge", "no-such-task") || s.completeTask(p, "nope", task) {
		t.Fatal("unknown diary/task completed")
	}
	if len(sess.messages) != 1 || !strings.Contains(sess.messages[0], "an easy task in the Lumbridge & Draynor area") {
		t.Fatalf("messages = %v", sess.messages)
	}
	diary := s.tables.ByKey["lumbridge"]
	if sess.varbit[diary.StartedVarbit] != 1 {
		t.Fatalf("started varbit = %v", sess.varbits)
	}
	if sess.varbit[diary.Tiers["easy"].CountVarbit] != 1 {
		t.Fatalf("count varbit = %v", sess.varbits)
	}
	if !s.hasTask(p, "lumbridge", task) || !s.isStarted(p, diary) {
		t.Fatal("stored progress missing")
	}
}

func TestTierCompleteAnnounceAndClaim(t *testing.T) {
	scheduleInline = true
	defer func() { scheduleInline = false }()
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	p.SetRegistered(true)
	diary := s.tables.ByKey["lumbridge"]
	for _, task := range diary.Tiers["easy"].Tasks {
		s.completeTask(p, "lumbridge", task.Key)
	}
	if !s.isTierComplete(p, diary, "easy") {
		t.Fatal("easy not complete")
	}
	if sess.varbit[diary.Tiers["easy"].CompleteVarbit] != 1 {
		t.Fatalf("complete varbit not sent: %v", sess.varbits)
	}
	if s.claimableTier(p, diary) != "easy" {
		t.Fatal("easy not claimable")
	}
	if !s.grantReward(p, diary, "easy", s.generation(p, "lumbridge", "easy")) {
		t.Fatal("grant failed")
	}
	if !p.Inventory().Contains(13125) || !p.Inventory().Contains(13145) {
		t.Fatal("reward items missing (explorer's ring 1 + lamp)")
	}
	if !s.isRewardClaimed(p, "lumbridge", "easy") || sess.varbit[diary.Tiers["easy"].RewardVarbit] != 1 {
		t.Fatal("claim not stored/sent")
	}
	// Reset clears tasks + rewards and resends zeros.
	s.resetTiers(p, diary, []string{"easy"})
	if s.isTierComplete(p, diary, "easy") || s.isRewardClaimed(p, "lumbridge", "easy") {
		t.Fatal("reset left progress")
	}
	if sess.varbit[diary.Tiers["easy"].CountVarbit] != 0 {
		t.Fatal("reset did not resend zero count")
	}
}

func TestRestoreAndMigration(t *testing.T) {
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	p.SetAttribute("diary.lumbridge.tasks", []any{
		"learn-your-age-from-hans-in-lumbridge",
		"learn-your-age-from-hans-in-lumbridge",
		"bogus-task",
	})
	p.SetAttribute("diary.lumbridge.rewards", []any{"easy", "bogus"})
	s.restoreProgress(p)
	if p.GetAttribute("diary.lumbridge.tasks") != nil {
		t.Fatal("legacy attribute not cleared")
	}
	if !s.hasTask(p, "lumbridge", "learn-your-age-from-hans-in-lumbridge") {
		t.Fatal("migrated task missing")
	}
	if !s.isRewardClaimed(p, "lumbridge", "easy") {
		t.Fatal("migrated reward missing")
	}
	diary := s.tables.ByKey["lumbridge"]
	if sess.varbit[diary.StartedVarbit] != 1 || sess.varbit[diary.Tiers["easy"].RewardVarbit] != 1 {
		t.Fatalf("restore varbits = %v", sess.varbits)
	}
	// onlySet: no zero varbits on restore.
	for _, sent := range sess.varbits {
		if sent[1] == 0 {
			t.Fatalf("restore sent zero varbit %v", sent)
		}
	}
}

type diaryTaskStruct struct {
	Player *game.Player
	Diary  string
	Task   string
}

type diaryTaskWithAnswer struct {
	Player    *game.Player
	Diary     string
	Task      string
	Completed bool
}

type diaryIsCompleteStruct struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func TestAnswerersPayloadShapes(t *testing.T) {
	s := testState(t)
	p, _ := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})

	// Struct without an answer field: completes, no write-back.
	s.onDiaryTask(&diaryTaskStruct{Player: p, Diary: "lumbridge", Task: "enter-the-h-a-m-hideout"})
	if !s.hasTask(p, "lumbridge", "enter-the-h-a-m-hideout") {
		t.Fatal("struct diary:task did not complete")
	}
	// Struct with answer field.
	withAnswer := &diaryTaskWithAnswer{Player: p, Diary: "lumbridge", Task: "kill-a-zombie-in-draynor-sewers"}
	s.onDiaryTask(withAnswer)
	if !withAnswer.Completed {
		t.Fatal("completed not written back")
	}
	// Map shape.
	m := map[string]any{"player": p, "diary": "lumbridge", "task": "slay-a-cave-bug-beneath-lumbridge-swamp"}
	s.onDiaryTask(m)
	if m["completed"] != true {
		t.Fatalf("map completed = %v", m["completed"])
	}
	// Invalid input leaves the answer untouched.
	bad := map[string]any{"player": p, "diary": "nope", "task": "x", "completed": "sentinel"}
	s.onDiaryTask(bad)
	if bad["completed"] != "sentinel" {
		t.Fatal("invalid diary:task touched the answer")
	}
	// is-complete / is-started / has-task / is-reward-claimed.
	complete := &diaryIsCompleteStruct{Player: p, Diary: "lumbridge", Tier: "easy"}
	s.onDiaryIsComplete(complete)
	if complete.Complete {
		t.Fatal("easy reported complete with 3/12 tasks")
	}
	started := map[string]any{"player": p, "diary": "lumbridge"}
	s.onDiaryIsStarted(started)
	if started["started"] != true {
		t.Fatal("started not answered")
	}
	has := map[string]any{"player": p, "diary": "lumbridge", "task": "enter-the-h-a-m-hideout"}
	s.onDiaryHasTask(has)
	if has["done"] != true {
		t.Fatal("done not answered")
	}
	claimed := map[string]any{"player": p, "diary": "lumbridge", "tier": "easy", "claimed": "sentinel"}
	s.onDiaryIsRewardClaimed(claimed)
	if claimed["claimed"] != false {
		t.Fatalf("claimed = %v", claimed["claimed"])
	}
	badTier := map[string]any{"player": p, "diary": "lumbridge", "tier": "bogus", "complete": "sentinel"}
	s.onDiaryIsComplete(badTier)
	if badTier["complete"] != "sentinel" {
		t.Fatal("bad tier touched the answer")
	}
	// all-complete + tokkul fail closed before completion.
	all := map[string]any{"player": p}
	s.onDiaryAllComplete(all)
	if all["complete"] != false {
		t.Fatal("all-complete true early")
	}
	tokkul := map[string]any{"player": p, "amount": 100}
	s.onDiaryTokkul(tokkul)
	if tokkul["amount"] != 100 {
		t.Fatal("tokkul doubled without Karamja elite")
	}
	karamja := s.tables.ByKey["karamja"]
	for _, task := range karamja.Tiers["elite"].Tasks {
		s.completeTask(p, "karamja", task.Key)
	}
	s.onDiaryTokkul(tokkul)
	if tokkul["amount"] != 200 {
		t.Fatalf("tokkul = %v, want 200", tokkul["amount"])
	}
	// Karamja completeValue 2 on easy/medium/hard.
	if karamja.Tiers["easy"].completeValue() != 2 || karamja.Tiers["elite"].completeValue() != 1 {
		t.Fatal("karamja complete values wrong")
	}
}

func TestDiaryCommand(t *testing.T) {
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	run := func(parts ...string) string {
		sess.messages = nil
		s.diaryCommand(&game.CommandEvent{Player: p, Parts: append([]string{"diary"}, parts...)})
		return sess.messages[len(sess.messages)-1]
	}
	if got := run("lumbridge"); !strings.HasPrefix(got, "Lumbridge & Draynor: easy 0/12") {
		t.Fatalf("describe = %q", got)
	}
	if got := run("nope"); got != `No diary matches "nope".` {
		t.Fatalf("no match = %q", got)
	}
	if got := run("lumbridge", "complete"); got != diaryCommandUsage {
		t.Fatalf("action without tier = %q", got)
	}
	if got := run("lumbridge", "easy", "complete"); !strings.Contains(got, "easy 12/12") {
		t.Fatalf("complete = %q", got)
	}
	if got := run("lumbridge", "easy", "reset"); !strings.Contains(got, "easy 0/12") {
		t.Fatalf("reset = %q", got)
	}
}

func TestJournalLinesAndOpen(t *testing.T) {
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.completeTask(p, "lumbridge", "learn-your-age-from-hans-in-lumbridge")
	diary := s.tables.ByKey["lumbridge"]
	lines := s.journalLines(p, diary)
	if !strings.HasPrefix(lines[0], "<col=ffff00>") {
		t.Fatalf("header line = %q", lines[0])
	}
	foundStruck := false
	for _, line := range lines {
		if strings.HasPrefix(line, "<str>") {
			foundStruck = true
		}
	}
	if !foundStruck {
		t.Fatal("finished task not struck through")
	}
	s.journalClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (259 << 16) | 2, GroupID: 259, HasGroupID: true,
		ChildID: 2, HasChildID: true, Slot: diary.Index, HasSlot: true,
		OpID: 1, HasOpID: true,
	})
	if sess.varps[pageposVarp] != len(lines) {
		t.Fatalf("pagepos = %d, want %d", sess.varps[pageposVarp], len(lines))
	}
	if sess.strings[(741<<16)|2] != "<col=800000>Achievement Diary - Lumbridge & Draynor" {
		t.Fatalf("title = %q", sess.strings[(741<<16)|2])
	}
	if len(sess.mounts) != 1 || sess.mounts[0] != [3]int{mainModalUID, 741, 0} {
		t.Fatalf("mounts = %v", sess.mounts)
	}
	if sess.varbit[busyVarbit] != 1 {
		t.Fatal("busy varbit not set")
	}
	s.interfaceClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 741})
	if sess.varbit[busyVarbit] != 0 {
		t.Fatal("busy varbit not cleared on close")
	}
}

func TestClaimConversationAndReclaim(t *testing.T) {
	s := testState(t)
	p, _ := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	diary := s.tables.ByKey["lumbridge"]
	// Nothing to claim: falls through.
	if s.talkToRewardNPC(&plugins.NpcInteractionEvent{Player: p, DefinitionName: "Mikasi", NpcID: 9999}) {
		t.Fatal("talk-to claimed with nothing to claim")
	}
	for _, task := range diary.Tiers["easy"].Tasks {
		s.completeTask(p, "lumbridge", task.Key)
	}
	if !s.talkToRewardNPC(&plugins.NpcInteractionEvent{Player: p, DefinitionName: "Mikasi", NpcID: 9999}) {
		t.Fatal("talk-to did not claim")
	}
	// Drive the dialogue chain to the end (resume advances).
	for i := 0; i < 40 && p.GetDialogueManager().IsActive(); i++ {
		p.GetDialogueManager().Advance()
	}
	if !s.isRewardClaimed(p, "lumbridge", "easy") {
		t.Fatal("claim conversation did not grant")
	}
	if !p.Inventory().Contains(13125) {
		t.Fatal("ring not granted")
	}
	// Reclaim while owning: refused with the message.
	p2, sess2 := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	s.claimTier(p2, diary, "easy")
	action := &game.NpcDialogueActionEvent{
		Player: p2, DefinitionName: "Mikasi", Kind: "message",
		Text: "Mikasi gives you another explorer's ring.",
	}
	s.reclaim(action)
	if !action.Handled {
		t.Fatal("reclaim not handled")
	}
	if !p2.Inventory().Contains(13125) {
		t.Fatal("reclaim did not hand back the ring")
	}
	found := false
	for _, message := range sess2.messages {
		if message == action.Text {
			found = true
		}
	}
	if !found {
		t.Fatalf("reclaim message not sent: %v", sess2.messages)
	}
	// Second reclaim while owning: refused.
	sess2.messages = nil
	s.reclaim(&game.NpcDialogueActionEvent{
		Player: p2, DefinitionName: "Mikasi", Kind: "message",
		Text: "Mikasi gives you another explorer's ring.",
	})
	if len(sess2.messages) != 1 || !strings.Contains(sess2.messages[0], "You don't need another") {
		t.Fatalf("second reclaim messages = %v", sess2.messages)
	}
}

func TestLampRubAndGrant(t *testing.T) {
	s := testState(t)
	p, _ := testPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	p.Inventory().Adds(13145, 1)
	p.Skills().SetMaxLevels(game.SkillAttack, 30, false)
	// No api: emit drops, but pending is recorded by rubLamp
	// only through the emit... rubLamp records pending first.
	if !s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 13145, Slot: 0}) {
		t.Fatal("rub not claimed")
	}
	request := s.pendingLamps[p]
	if request == nil {
		t.Fatal("no pending lamp")
	}
	text := s.grantLamp(p, request, game.SkillAttack, "Attack")
	if text == nil || !strings.Contains(*text, "2,500 Attack experience") {
		t.Fatalf("grant text = %v", text)
	}
	if p.Inventory().Contains(13145) {
		t.Fatal("lamp not consumed")
	}
	if p.Skills().Experience(game.SkillAttack) == 0 {
		t.Fatal("no XP granted")
	}
	// Unknown lamp item falls through.
	if s.rubLamp(&plugins.PluginItemActionEvent{Player: p, ItemID: 995, Slot: 0}) {
		t.Fatal("coins claimed as lamp")
	}
}

func TestBonesToPeaches(t *testing.T) {
	game.InstallStandardSpells()
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3290, Y: 3175, Z: 0}) // Al Kharid palace
	p.Skills().SetMaxLevels(game.SkillMagic, 60, false)
	p.Skills().SetCurrentLevels(game.SkillMagic, 60)
	for _, id := range []int{561, 561, 555, 555, 555, 555, 557, 557, 557, 557, 526, 532} {
		p.Inventory().Adds(id, 1)
	}
	event := &plugins.SpellCastEvent{Player: p, SpellName: "Bones to Peaches"}
	s.castBonesToPeaches(event)
	if !event.Handled {
		t.Fatal("cast not handled")
	}
	if p.Inventory().Contains(526) || p.Inventory().Contains(532) {
		t.Fatal("bones not converted")
	}
	peaches := 0
	for _, item := range p.Inventory().GetValidItems() {
		if item.ID() == peachID {
			peaches += item.Amount()
		}
	}
	if peaches != 2 {
		t.Fatalf("peaches = %d", peaches)
	}
	// Unlock attribute present and false: refused.
	p2, sess2 := testPlayer(game.Location{X: 3290, Y: 3175, Z: 0})
	p2.SetAttribute(bonesUnlockAttribute, false)
	s.castBonesToPeaches(&plugins.SpellCastEvent{Player: p2, SpellName: "Bones to Peaches"})
	if len(sess2.messages) != 1 || sess2.messages[0] != bonesUnlockMessage {
		t.Fatalf("gated messages = %v", sess2.messages)
	}
	_ = sess
}

func TestEmoteDispatch(t *testing.T) {
	s := testState(t)
	p, sess := testPlayer(game.Location{X: 3090, Y: 3255, Z: 0}) // Wise Old Man house
	// Plain emote.
	if !s.performEmote(p, 0, 1) {
		t.Fatal("wave not performed")
	}
	// Locked emote: statement dialogue, no perform.
	if !s.performEmote(p, 24, 1) {
		t.Fatal("locked emote not claimed")
	}
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("lock message dialogue not started")
	}
	p.GetDialogueManager().Reset()
	// Quest cape without quest-cape:can-use answer: refused.
	p.Equipment().Set(game.CapeSlot, game.NewItem(9813, 1))
	sess.messages = nil
	if !s.performEmote(p, skillcapeSlot, 1) {
		t.Fatal("skillcape emote not claimed")
	}
	if len(sess.messages) != 1 || !strings.Contains(sess.messages[0], "complete every quest") {
		t.Fatalf("quest cape messages = %v", sess.messages)
	}
	// Out of range.
	if s.performEmote(p, 56, 1) {
		t.Fatal("slot 56 performed")
	}
}

func (s *fakeSender) SendTypedGameMessage(chatType int, text, from string) {
	s.messages = append(s.messages, text)
}
