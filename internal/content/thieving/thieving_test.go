package thieving

import (
	"math"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fake ids (hand-built fixtures only; no live cache) ----

const (
	fxCoins     = 995
	fxPouch     = 22521
	fxJunk      = 1001
	fxClueEasy  = 2677
	fxClueBoxE  = 24362
	fxClueMed   = 2801
	fxClueBoxM  = 24363
	fxClueHard  = 2722
	fxClueBoxH  = 24364
	fxClueElite = 12073
	fxClueBoxX  = 24365
)

// ---- fake item definitions ----

type fakeItemDefs struct {
	stackable map[int]bool
	names     map[int]string
}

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
func (f fakeItemDefs) ItemName(id int) string       { return f.names[id] }
func (f fakeItemDefs) IsMembersItem(id int) bool    { return false }

func testItemDefs() fakeItemDefs {
	return fakeItemDefs{
		stackable: map[int]bool{fxCoins: true},
		names: map[int]string{
			fxCoins: "Coins", fxPouch: "Coin pouch", fxJunk: "Junk",
		},
	}
}

// ---- fake session ----
// Implements game.SessionPort plus the ChatMessageSender,
// varbit and SoundSender extensions, capturing what content
// sends. A nil session drops everything; this fake lets
// tests observe messages, spam, varbits and sounds.

type fakeSession struct {
	messages []string
	spam     []string
	varbits  map[int]int
	sounds   []int
}

func (s *fakeSession) SendPacket(packet []byte) {}
func (s *fakeSession) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {
}
func (s *fakeSession) SendDestination(x, y int) {}
func (s *fakeSession) SendVarp(id, value int)   {}
func (s *fakeSession) FlushTick(cycle int64) error {
	return nil
}
func (s *fakeSession) Close(code int, reason string) {}
func (s *fakeSession) IsOpen() bool                  { return true }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.spam = append(s.spam, message)
}
func (s *fakeSession) SendVarbit(id, value int) {
	if s.varbits == nil {
		s.varbits = make(map[int]int)
	}
	s.varbits[id] = value
}
func (s *fakeSession) GetVarbit(id int) int { return s.varbits[id] }
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundID)
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
	s.sounds = append(s.sounds, soundID)
}

// ---- players, instances, ticks ----

func newTestPlayer(name string) *game.Player {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.SetItemDefinitions(testItemDefs())
	setTestLevel(p, game.SkillHitpoints, 10)
	return p
}

func setTestLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func setThieving(p *game.Player, level int) { setTestLevel(p, game.SkillThieving, level) }

// ---- fixture tables ----

func fixtureTables() *Tables {
	return &Tables{
		PouchCoins: map[int][2]int{fxPouch: {50, 50}},
		CoinsID:    fxCoins,
		ClueIDs: map[string][2]int{
			"easy":   {fxClueEasy, fxClueBoxE},
			"medium": {fxClueMed, fxClueBoxM},
			"hard":   {fxClueHard, fxClueBoxH},
			"elite":  {fxClueElite, fxClueBoxX},
		},
		SupportedBandits: map[int]bool{734: true, 3549: true},
		BlackjackCharts: map[string][2]int{
			"pollnivnian_bandit": {80, 240},
			"menaphite_thug":     {78, 240},
		},
		BusyVarbitID: 9001,
	}
}

type emittedEvent struct {
	name    string
	payload any
}

func newTestThieving() (*shared, *[]emittedEvent, *game.TaskManager) {
	s := newShared(fixtureTables())
	var emitted []emittedEvent
	s.emit = func(name string, payload any) { emitted = append(emitted, emittedEvent{name, payload}) }
	tm := game.NewTaskManager()
	s.tasks = tm
	return s, &emitted, tm
}

// ---- charts ----

func TestPickpocketSuccessChanceEndpoints(t *testing.T) {
	s, _, _ := newTestThieving()
	p := newTestPlayer("alice")
	target := &targetRow{Low: 64, High: 128}
	// Level 1 reads (low+1)/256; level 99 reads (high+1)/256
	// (Pickpocket.Thieving.js successChance).
	setThieving(p, 1)
	if got := successChance(s, p, target, 0); got != 65.0/256 {
		t.Errorf("successChance level 1 = %v, want %v", got, 65.0/256)
	}
	setThieving(p, 99)
	if got := successChance(s, p, target, 0); got != 129.0/256 {
		t.Errorf("successChance level 99 = %v, want %v", got, 129.0/256)
	}
	// A +10 chanceBonus multiplies low/high down by 110/100
	// (int math: 64 -> 70, 128 -> 140); level 50 then reads
	// (1 + floor(70*49/98 + 140*49/98 + 0.5))/256 = 106/256.
	setThieving(p, 50)
	if got := successChance(s, p, target, 10); got != 106.0/256 {
		t.Errorf("successChance level 50 bonus 10 = %v, want %v", got, 106.0/256)
	}
	// A degenerate chart clamps to [0, 1].
	if got := successChance(s, p, &targetRow{Low: -1000, High: -500}, 0); got != 0 {
		t.Errorf("successChance degenerate = %v, want 0", got)
	}
	if got := successChance(s, p, nil, 0); got != 0 {
		t.Errorf("successChance nil target = %v, want 0", got)
	}
}

func TestRateOf(t *testing.T) {
	cases := []struct {
		rate string
		want float64
	}{
		{"Always", 1},
		{"3/4", 0.75},
		{"1/256", 1.0 / 256},
		{"0", 0},
		{"", 0},
		{"nonsense", 0},
		{"1/0", 0},
	}
	for _, tc := range cases {
		if got := rateOf(tc.rate); got != tc.want {
			t.Errorf("rateOf(%q) = %v, want %v", tc.rate, got, tc.want)
		}
	}
}

func TestRollAmount(t *testing.T) {
	// A scalar amount pays itself; a range stays in range.
	if got := rollAmount([2]int{3, 3}); got != 3 {
		t.Errorf("rollAmount([3,3]) = %v, want 3", got)
	}
	for i := 0; i < 100; i++ {
		if got := rollAmount([2]int{2, 5}); got < 2 || got > 5 {
			t.Fatalf("rollAmount([2,5]) = %v, want in [2,5]", got)
		}
	}
}

func TestArdougneChanceNumerator(t *testing.T) {
	// The trap chart (200/270) at level 61 reads 244; the
	// lock chart (4/40) at 61 reads 27
	// (ArdougneCastleDoors.Thieving.js chanceNumerator).
	if got := ardougneChanceNumerator(200, 270, 61); got != 244 {
		t.Errorf("ardougneChanceNumerator(200,270,61) = %v, want 244", got)
	}
	if got := ardougneChanceNumerator(4, 40, 61); got != 27 {
		t.Errorf("ardougneChanceNumerator(4,40,61) = %v, want 27", got)
	}
	// The level caps at 1..99 and the result at 0..256.
	if got := ardougneChanceNumerator(200, 270, 0); got != ardougneChanceNumerator(200, 270, 1) {
		t.Errorf("ardougneChanceNumerator level 0 = %v, want the level-1 value", got)
	}
	if got := ardougneChanceNumerator(200, 270, 150); got != ardougneChanceNumerator(200, 270, 99) {
		t.Errorf("ardougneChanceNumerator level 150 = %v, want the level-99 value", got)
	}
	if got := ardougneChanceNumerator(-1000, -500, 50); got != 0 {
		t.Errorf("ardougneChanceNumerator degenerate = %v, want 0", got)
	}
}

func TestHamSuccessChance(t *testing.T) {
	// 10/250 bare-handed, 60/254 with a lockpick
	// (HamTrapdoor.Thieving.js successChance): level 1 bare
	// reads 11/256, level 99 bare 251/256, level 1 with a
	// lockpick 61/256, level 99 with one 255/256.
	cases := []struct {
		level    int
		lockpick bool
		want     float64
	}{
		{1, false, 11.0 / 256},
		{99, false, 251.0 / 256},
		{1, true, 61.0 / 256},
		{99, true, 255.0 / 256},
	}
	for _, tc := range cases {
		if got := hamSuccessChance(tc.level, tc.lockpick); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("hamSuccessChance(%d, %v) = %v, want %v", tc.level, tc.lockpick, got, tc.want)
		}
	}
}

func TestSoulSuccessChance(t *testing.T) {
	// -23/153 at level 28 reads 26/256; a lockpick adds 26
	// to both and reads 52/256 (SoulChest.Thieving.js
	// successChance, Mod Ash).
	if got := soulSuccessChance(28, false); got != 26.0/256 {
		t.Errorf("soulSuccessChance(28, false) = %v, want %v", got, 26.0/256)
	}
	if got := soulSuccessChance(28, true); got != 52.0/256 {
		t.Errorf("soulSuccessChance(28, true) = %v, want %v", got, 52.0/256)
	}
	// Level 1 reads (low+1)/256 — negative, so clamped to 0.
	if got := soulSuccessChance(1, false); got != 0 {
		t.Errorf("soulSuccessChance(1, false) = %v, want 0", got)
	}
}

func TestStealLine(t *testing.T) {
	cases := []struct {
		name, want string
	}{
		{"cake", "You steal a cake."},
		{"silk", "You steal a silk."},
		{"apple", "You steal an apple."},
		{"shrimps", "You steal some shrimps."},
		{"Steel cannonball", "You steal a steel cannonball."},
	}
	for _, tc := range cases {
		if got := stealLine(tc.name); got != tc.want {
			t.Errorf("stealLine(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestClueItems(t *testing.T) {
	tables, _ := loadRealTables(t)
	cases := map[string][2]int{
		"easy":   {2677, 24362},
		"medium": {2801, 24363},
		"hard":   {2722, 24364},
		"elite":  {12073, 24365},
	}
	for tier, want := range cases {
		scroll, box := tables.ClueItems(tier)
		if scroll != want[0] || box != want[1] {
			t.Errorf("ClueItems(%q) = (%d, %d), want (%d, %d)", tier, scroll, box, want[0], want[1])
		}
	}
	if scroll, box := tables.ClueItems("none"); scroll != 0 || box != 0 {
		t.Errorf("ClueItems(none) = (%d, %d), want (0, 0)", scroll, box)
	}
}

// ---- coin pouch ----

func TestOpenOnePouch(t *testing.T) {
	s, _, _ := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	p.Inventory().Add(game.NewItem(fxPouch, 2), true)
	if !s.openOnePouch(&plugins.PluginItemActionEvent{Player: p, ItemID: fxPouch}) {
		t.Fatalf("openOnePouch refused a pouch it should open")
	}
	if got := p.Inventory().GetAmount(fxCoins); got != 50 {
		t.Errorf("coins after one pouch = %d, want 50", got)
	}
	if got := p.Inventory().GetAmount(fxPouch); got != 1 {
		t.Errorf("pouches after one pouch = %d, want 1", got)
	}
	if len(sess.messages) != 1 || sess.messages[0] != "You open the pouch and find 50 coins." {
		t.Errorf("messages = %v, want the one-pouch line", sess.messages)
	}
}

func TestOpenAllPouches(t *testing.T) {
	s, emitted, _ := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	p.Inventory().Add(game.NewItem(fxPouch, 3), true)
	if !s.openAllPouches(&plugins.PluginItemActionEvent{Player: p, ItemID: fxPouch}) {
		t.Fatalf("openAllPouches refused pouches it should open")
	}
	if got := p.Inventory().GetAmount(fxCoins); got != 150 {
		t.Errorf("coins after three pouches = %d, want 150", got)
	}
	if got := p.Inventory().GetAmount(fxPouch); got != 0 {
		t.Errorf("pouches after open-all = %d, want 0", got)
	}
	if len(sess.spam) != 1 || sess.spam[0] != "You open all of the pouches and receive a total of 150 coins." {
		t.Errorf("spam = %v, want the open-all line", sess.spam)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != openSound {
		t.Errorf("sounds = %v, want [%d]", sess.sounds, openSound)
	}
	if len(*emitted) != 1 || (*emitted)[0].name != "coin-pouch:opened" {
		t.Errorf("emitted = %v, want one coin-pouch:opened", *emitted)
	}
}

func TestOpenPouchRefusal(t *testing.T) {
	s, _, _ := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	// A full inventory, two pouches, no coins: opening one
	// frees no slot (the other pouch stays) and the coins
	// have nowhere to go.
	p.Inventory().Add(game.NewItem(fxPouch, 2), true)
	for i := 0; i < 26; i++ {
		p.Inventory().Add(game.NewItem(fxJunk+i, 1), true)
	}
	if p.Inventory().GetFreeSlots() != 0 {
		t.Fatalf("test setup: free slots = %d, want 0", p.Inventory().GetFreeSlots())
	}
	if s.openOnePouch(&plugins.PluginItemActionEvent{Player: p, ItemID: fxPouch}) {
		t.Fatalf("openOnePouch opened a pouch whose coins would not fit")
	}
	if got := p.Inventory().GetAmount(fxPouch); got != 2 {
		t.Errorf("pouches after refusal = %d, want 2 (untouched)", got)
	}
	if got := p.Inventory().GetAmount(fxCoins); got != 0 {
		t.Errorf("coins after refusal = %d, want 0", got)
	}
	if len(sess.messages) != 1 || sess.messages[0] != noSpace {
		t.Errorf("messages = %v, want [%q]", sess.messages, noSpace)
	}
}

// ---- blackjacking ----

func TestBlackjackReadyFeudRefusal(t *testing.T) {
	s, _, _ := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	setThieving(p, 65)
	npc := game.NewNPC(734, game.Location{X: 3200, Y: 3200, Z: 0})
	// No quest system answers quest:get-stage, so the stage
	// reads 0 and The Feud refuses the knock-out.
	ok, claimed := s.blackjackReady(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 734})
	if ok || !claimed {
		t.Errorf("blackjackReady = (%v, %v), want (false, true)", ok, claimed)
	}
	if len(sess.messages) != 1 || sess.messages[0] != "You need to learn how to use a blackjack during The Feud first." {
		t.Errorf("messages = %v, want the Feud line", sess.messages)
	}
}

func TestBlackjackReadyUnsupported(t *testing.T) {
	s, _, _ := newTestThieving()
	p := newTestPlayer("alice")
	npc := game.NewNPC(1, game.Location{X: 3200, Y: 3200, Z: 0})
	// An unsupported NPC is neither ok nor claimed: the
	// click falls through to the next handler.
	if ok, claimed := s.blackjackReady(&plugins.NpcInteractionEvent{Player: p, NPC: npc, NpcID: 1}); ok || claimed {
		t.Errorf("blackjackReady unsupported = (%v, %v), want (false, false)", ok, claimed)
	}
}

// ---- step runner ----

func TestStepRunnerTiming(t *testing.T) {
	s, _, tm := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	finished := false
	s.runSteps(p, nil, []step{
		{kind: stepMsg, msg: "first"},
		{kind: stepWait, wait: 1},
		{kind: stepVarbit, varbitID: 9001, varbitValue: 1},
		{kind: stepWait, wait: 1},
		{kind: stepMsg, msg: "second"},
	}, func(completed bool) { finished = completed })
	if !p.MovementQueue().IsMovementBlocked() {
		t.Fatalf("movement is not blocked while a run plays")
	}
	// Tick 1: the first line, then the wait.
	tm.Process(1)
	if len(sess.spam) != 1 || sess.spam[0] != "first" {
		t.Fatalf("after tick 1 spam = %v, want [first]", sess.spam)
	}
	if got := sess.GetVarbit(9001); got != 0 {
		t.Errorf("after tick 1 varbit 9001 = %d, want 0 (still waiting)", got)
	}
	// Tick 2: the wait ends, the varbit lands, then the wait.
	tm.Process(2)
	if got := sess.GetVarbit(9001); got != 1 {
		t.Errorf("after tick 2 varbit 9001 = %d, want 1", got)
	}
	if len(sess.spam) != 1 {
		t.Errorf("after tick 2 spam = %v, want only [first]", sess.spam)
	}
	// Tick 3: the second wait ends, the second line lands,
	// the run finishes and movement unblocks.
	tm.Process(3)
	if len(sess.spam) != 2 || sess.spam[1] != "second" {
		t.Errorf("after tick 3 spam = %v, want [first second]", sess.spam)
	}
	if !finished {
		t.Errorf("run did not finish on tick 3")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement is still blocked after the run")
	}
	if s.isStepBusy(p) {
		t.Errorf("player is still busy after the run")
	}
}

func TestStepRunnerDeathEndsRun(t *testing.T) {
	s, _, tm := newTestThieving()
	p := newTestPlayer("alice")
	sess := &fakeSession{}
	p.Session = sess
	completed := true
	s.runSteps(p, nil, []step{
		{kind: stepMsg, msg: "first"},
		{kind: stepWait, wait: 10},
		{kind: stepMsg, msg: "second"},
	}, func(done bool) { completed = done })
	tm.Process(1)
	// The player dies mid-run: the next tick finishes it
	// early, incomplete, and the second line never lands.
	setTestLevel(p, game.SkillHitpoints, 0)
	tm.Process(2)
	if completed {
		t.Errorf("death finished the run as completed")
	}
	if len(sess.spam) != 1 {
		t.Errorf("spam after death = %v, want only [first]", sess.spam)
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Errorf("movement is still blocked after the death")
	}
}
