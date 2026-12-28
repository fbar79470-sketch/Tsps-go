package castlewars

import (
	"fmt"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeSession struct {
	messages []string
	calls    []string
	varps    map[int]int
}

func (f *fakeSession) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}
func (f *fakeSession) SendSubInterface(uid, group, typ int) {
	f.record("sub %d %d %d", uid, group, typ)
}
func (f *fakeSession) CloseSubInterface(uid int)       { f.record("close %d", uid) }
func (f *fakeSession) SendString(text string, uid int) { f.record("string %d %q", uid, text) }
func (f *fakeSession) SendVarbit(id, value int)        { f.record("varbit %d=%d", id, value) }
func (f *fakeSession) SendPlayerOption(slot int, option string, priority bool) {
	f.record("option %d %q %v", slot, option, priority)
}
func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(id, value int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = value
}
func (f *fakeSession) FlushTick(int64) error { return nil }
func (f *fakeSession) Close(int, string)     {}
func (f *fakeSession) IsOpen() bool          { return true }
func (f *fakeSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}
func (f *fakeSession) called(substr string) bool {
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

func newTestState() *state {
	s := newState()
	s.registerAreas(nil) // nil Api: RegisterArea no-ops, hooks still build
	return s
}

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, lobbyTeleport)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func TestChooseTeamBalance(t *testing.T) {
	cases := []struct {
		counts    [3]int
		requested team
		want      team
		ok        bool
	}{
		{[3]int{}, teamNone, teamZamorak, true},               // Guthix tie -> Zamorak
		{[3]int{0, 1, 0}, teamNone, teamZamorak, true},        // smaller side
		{[3]int{0, 0, 1}, teamNone, teamSaradomin, true},      // smaller side
		{[3]int{0, 2, 2}, teamNone, teamZamorak, true},        // tie again
		{[3]int{0, 1, 1}, teamSaradomin, teamSaradomin, true}, // equal: allowed
		{[3]int{0, 0, 1}, teamSaradomin, teamSaradomin, true}, // smaller: allowed
		{[3]int{0, 2, 1}, teamSaradomin, teamNone, false},     // bigger: full
		{[3]int{0, 1, 2}, teamZamorak, teamNone, false},       // bigger: full
	}
	for _, c := range cases {
		got, ok := chooseTeam(c.counts, c.requested)
		if got != c.want || ok != c.ok {
			t.Errorf("chooseTeam(%v, %d) = %d,%v want %d,%v",
				c.counts, c.requested, got, ok, c.want, c.ok)
		}
	}
}

func TestEntryRefusals(t *testing.T) {
	s := newTestState()
	s.isFood = func(_ *game.Player, id int) bool { return id == 385 } // shark

	cape, capeSess := newTestPlayer("cape")
	cape.Equipment().Set(game.CapeSlot, game.NewItem(1052, 1))
	if s.joinWaitingRoom(cape, teamSaradomin) {
		t.Fatal("cape wearer joined")
	}
	if !capeSess.has("You can't wear capes in the arena.") {
		t.Errorf("cape refusal message missing: %v", capeSess.messages)
	}
	if s.teamOf(cape) != teamNone {
		t.Errorf("cape wearer queued as %d", s.teamOf(cape))
	}

	food, foodSess := newTestPlayer("food")
	food.Inventory().SetItem(0, game.NewItem(385, 1))
	if s.joinWaitingRoom(food, teamNone) {
		t.Fatal("food carrier joined")
	}
	if !foodSess.has("You may not bring your own consumables") {
		t.Errorf("food refusal message missing: %v", foodSess.messages)
	}

	// Cape is checked before food.
	both, bothSess := newTestPlayer("both")
	both.Equipment().Set(game.CapeSlot, game.NewItem(1052, 1))
	both.Inventory().SetItem(0, game.NewItem(385, 1))
	if reason := s.entryRefusal(both); !strings.Contains(reason, "capes") {
		t.Errorf("entryRefusal = %q, want cape reason first", reason)
	}
	_ = bothSess

	clean, _ := newTestPlayer("clean")
	clean.Inventory().SetItem(0, game.NewItem(4151, 1)) // not food
	if reason := s.entryRefusal(clean); reason != "" {
		t.Errorf("clean entryRefusal = %q, want empty", reason)
	}
}

func TestJoinGuthixBalanceColoursOverlayCountdown(t *testing.T) {
	s := newTestState()
	checks := 0
	s.onCountdownCheck = func() { checks++ }

	first, firstSess := newTestPlayer("first")
	if !s.joinWaitingRoom(first, teamNone) {
		t.Fatal("first Guthix join refused")
	}
	if got := s.teamOf(first); got != teamZamorak {
		t.Errorf("first Guthix team = %d, want Zamorak (tie)", got)
	}
	if id := first.Equipment().ItemAt(game.CapeSlot).ID(); id != itemZamorakCloak {
		t.Errorf("first cloak = %d, want %d", id, itemZamorakCloak)
	}
	if !firstSess.has("You have been added to the Zamorak team.") {
		t.Errorf("added message missing: %v", firstSess.messages)
	}
	if !firstSess.has("Waiting for players to join the other team.") {
		t.Errorf("waiting message missing: %v", firstSess.messages)
	}
	if !firstSess.called(fmt.Sprintf("sub %d %d 1", overlayHUDUID, waitingRoomInterface)) {
		t.Errorf("waiting overlay not sent: %v", firstSess.calls)
	}
	if first.Location() != teams[teamZamorak].waitingRoom {
		t.Errorf("first location = %v, want waiting room", first.Location())
	}

	second, _ := newTestPlayer("second")
	if !s.joinWaitingRoom(second, teamNone) {
		t.Fatal("second Guthix join refused")
	}
	if got := s.teamOf(second); got != teamSaradomin {
		t.Errorf("second Guthix team = %d, want Saradomin (balance)", got)
	}
	if checks != 2 {
		t.Errorf("countdown checks = %d, want 2 (one per join)", checks)
	}

	// Leaving re-checks the countdown (B cancels if a side empties).
	s.leaveWaitingRoom(second)
	if checks != 3 {
		t.Errorf("countdown checks after leave = %d, want 3", checks)
	}
	if s.teamOf(second) != teamNone {
		t.Errorf("second still queued as %d", s.teamOf(second))
	}
	if second.Location() != lobbyTeleport {
		t.Errorf("second location = %v, want lobby", second.Location())
	}
	if id := second.Equipment().ItemAt(game.CapeSlot).ID(); id > 0 {
		t.Errorf("cloak not stripped on leave, cape slot = %d", id)
	}
}

func TestTeamFullAndGameRunningRefusals(t *testing.T) {
	s := newTestState()
	for i := 0; i < 2; i++ {
		p, _ := newTestPlayer(fmt.Sprintf("sara%d", i))
		s.waiting[p] = teamSaradomin
	}
	zam, _ := newTestPlayer("zam")
	s.waiting[zam] = teamZamorak

	late, lateSess := newTestPlayer("late")
	if s.joinWaitingRoom(late, teamSaradomin) {
		t.Fatal("joined the bigger team")
	}
	if !lateSess.has("The Saradomin team is full, try Zamorak.") {
		t.Errorf("team-full message missing: %v", lateSess.messages)
	}
	// The smaller team still accepts.
	if !s.joinWaitingRoom(late, teamZamorak) {
		t.Fatal("smaller team refused join")
	}

	s.phase = phasePlaying
	runner, runnerSess := newTestPlayer("runner")
	if s.joinWaitingRoom(runner, teamNone) {
		t.Fatal("joined during a running game")
	}
	if !runnerSess.has("There's already a Castle Wars game running. Please wait.") {
		t.Errorf("running-game message missing: %v", runnerSess.messages)
	}
}

func TestWaitingExitPortalAndCleanup(t *testing.T) {
	s := newTestState()
	p, sess := newTestPlayer("leaver")
	if !s.joinWaitingRoom(p, teamSaradomin) {
		t.Fatal("join refused")
	}
	p.Inventory().SetItem(0, game.NewItem(itemBandages, 1))
	p.Inventory().SetItem(1, game.NewItem(itemSaradominBanner, 1))
	p.Inventory().SetItem(2, game.NewItem(4151, 1)) // own item stays

	e := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: objWaitingExitPortal1, ClickType: 1,
		Location: teams[teamSaradomin].waitingRoom,
	}
	s.onObject(e)
	if !e.Handled {
		t.Fatal("exit portal not handled")
	}
	if p.Location() != lobbyTeleport || s.teamOf(p) != teamNone {
		t.Errorf("after exit: loc %v team %d, want lobby/none", p.Location(), s.teamOf(p))
	}
	for slot, want := range map[int]int{0: -1, 1: -1, 2: 4151} {
		if id := p.Inventory().ItemAt(slot).ID(); id != want {
			t.Errorf("inventory slot %d = %d, want %d", slot, id, want)
		}
	}
	if !sess.called(fmt.Sprintf("close %d", overlayHUDUID)) {
		t.Errorf("overlay not closed: %v", sess.calls)
	}
}

func TestCountdownTimerConversion(t *testing.T) {
	s := newTestState()
	if got := s.countdownSecondsLeft(); got != 0 {
		t.Errorf("idle countdown = %d, want 0", got)
	}
	s.phase = phaseCountdown
	s.ticksLeft = startCountdownTicks
	if got := s.countdownSecondsLeft(); got != startCountdownSeconds {
		t.Errorf("countdown seconds = %d, want %d", got, startCountdownSeconds)
	}
	s.phase = phasePlaying
	s.ticksLeft = gameTicks
	if got := s.gameMinutesLeft(); got != gameSeconds/60 {
		t.Errorf("game minutes = %d, want %d", got, gameSeconds/60)
	}
}

func TestBounds(t *testing.T) {
	if !inGameBounds(game.Location{X: 2400, Y: 3100, Z: 0}) {
		t.Error("surface polygon point not in game bounds")
	}
	if !inGameBounds(game.Location{X: 2380, Y: 9510, Z: 0}) {
		t.Error("tunnel box point not in game bounds")
	}
	if inGameBounds(game.Location{X: 2400, Y: 3060, Z: 0}) {
		t.Error("south of arena in game bounds")
	}
	if inGameBounds(teams[teamSaradomin].waitingRoom) {
		t.Error("waiting room in game bounds")
	}
	if got := waitingTeamAt(teams[teamZamorak].waitingRoom); got != teamZamorak {
		t.Errorf("waitingTeamAt(zam room) = %d", got)
	}
	if !inLobbyBounds(lobbyTeleport) {
		t.Error("lobby teleport not in lobby bounds")
	}
}

func TestProtectTeamColours(t *testing.T) {
	s := newTestState()
	p, sess := newTestPlayer("queued")
	if !s.joinWaitingRoom(p, teamSaradomin) {
		t.Fatal("join refused")
	}
	if verdict := s.protectTeamColours(p, game.CapeSlot); verdict == nil || *verdict {
		t.Errorf("cape verdict = %v, want false", verdict)
	}
	if !sess.has("You can't remove your team's colours.") {
		t.Errorf("colours message missing: %v", sess.messages)
	}
	if verdict := s.protectTeamColours(p, game.HeadSlot); verdict != nil {
		t.Errorf("head verdict = %v, want nil", verdict)
	}
}
