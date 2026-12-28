package castlewars

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// cwTestMatch starts a 1v1 game through the countdown path
// and returns the state, both players and the cycle knob.
func cwTestMatch(t *testing.T) (*state, *game.Player, *game.Player, *int64, *[]string) {
	t.Helper()
	s := newTestState()
	cycle := int64(1000)
	s.cycleFn = func() int64 { return cycle }
	var emits []string
	s.emit = func(name string, payload any) { emits = append(emits, name) }
	sara, _ := newTestPlayer("sara")
	zam, _ := newTestPlayer("zam")
	s.waiting[sara] = teamSaradomin
	s.waiting[zam] = teamZamorak
	s.countdownCheck()
	if s.phase != phaseCountdown || s.ticksLeft != startCountdownTicks {
		t.Fatalf("countdown not started: phase=%d ticks=%d", s.phase, s.ticksLeft)
	}
	s.ticksLeft = 1
	s.tick(cycle)
	if s.phase != phasePlaying || len(s.inGame) != 2 || len(s.waiting) != 0 {
		t.Fatalf("match not started: phase=%d inGame=%d waiting=%d", s.phase, len(s.inGame), len(s.waiting))
	}
	if sara.Location() != teams[teamSaradomin].startRoom || zam.Location() != teams[teamZamorak].startRoom {
		t.Fatalf("start rooms: sara=%v zam=%v", sara.Location(), zam.Location())
	}
	return s, sara, zam, &cycle, &emits
}

func cwHasEmit(emits []string, name string) bool {
	for _, e := range emits {
		if e == name {
			return true
		}
	}
	return false
}

func TestCwTicketsAndResult(t *testing.T) {
	cases := []struct {
		own, other, tickets int
		result              string
	}{
		{1, 0, 3, "win"},  // shut-out win
		{2, 1, 2, "win"},  // win
		{0, 1, 1, "loss"}, // loss
		{0, 0, 1, "tie"},  // 0-0 draw
		{2, 2, 2, "tie"},  // scoring draw
	}
	for _, c := range cases {
		if got := cwTickets(c.own, c.other); got != c.tickets {
			t.Errorf("cwTickets(%d,%d)=%d want %d", c.own, c.other, got, c.tickets)
		}
		if result, _ := cwResult(c.own, c.other); result != c.result {
			t.Errorf("cwResult(%d,%d)=%q want %q", c.own, c.other, result, c.result)
		}
	}
}

func TestCwCountdownCancelsWhenSideEmpties(t *testing.T) {
	s := newTestState()
	s.cycleFn = func() int64 { return 0 }
	sara, _ := newTestPlayer("sara")
	zam, _ := newTestPlayer("zam")
	s.waiting[sara] = teamSaradomin
	s.countdownCheck()
	if s.phase != phaseIdle {
		t.Fatal("countdown started with one side queued")
	}
	s.waiting[zam] = teamZamorak
	s.countdownCheck()
	if s.phase != phaseCountdown {
		t.Fatal("countdown did not start with both sides queued")
	}
	delete(s.waiting, zam)
	s.tick(0)
	if s.phase != phaseIdle || s.ticksLeft != 0 {
		t.Fatalf("countdown not cancelled: phase=%d ticks=%d", s.phase, s.ticksLeft)
	}
}

func TestCwEndMatchRewards(t *testing.T) {
	s, sara, zam, cycle, emits := cwTestMatch(t)
	s.scores[teamSaradomin] = 2
	*cycle += rewardMinimumTicks
	s.endMatch()
	if s.phase != phaseIdle || len(s.inGame) != 0 {
		t.Fatalf("match not ended: phase=%d inGame=%d", s.phase, len(s.inGame))
	}
	if got := sara.Inventory().GetAmount(itemCastleWarsTicket); got != 3 {
		t.Errorf("shut-out winner tickets=%d want 3", got)
	}
	if got := zam.Inventory().GetAmount(itemCastleWarsTicket); got != 1 {
		t.Errorf("loser tickets=%d want 1", got)
	}
	if sara.Location() != lobbyTeleport || zam.Location() != lobbyTeleport {
		t.Errorf("not returned to lobby: %v %v", sara.Location(), zam.Location())
	}
	if s.scores != [3]int{} || s.flagState[teamSaradomin] != flagSafe || s.flagState[teamZamorak] != flagSafe {
		t.Errorf("state not reset: scores=%v flags=%v", s.scores, s.flagState)
	}
	for _, name := range []string{"castlewars:started-player", "castlewars:player-result",
		"minigame:points", "castlewars:game-won", "castlewars:reset"} {
		if !cwHasEmit(*emits, name) {
			t.Errorf("missing emit %s in %v", name, *emits)
		}
	}
}

func TestCwEndMatchUnderRewardMinimum(t *testing.T) {
	s, sara, zam, cycle, _ := cwTestMatch(t)
	s.scores[teamSaradomin] = 1
	*cycle += rewardMinimumTicks - 1
	s.endMatch()
	if sara.Inventory().GetAmount(itemCastleWarsTicket) != 0 ||
		zam.Inventory().GetAmount(itemCastleWarsTicket) != 0 {
		t.Error("tickets paid under the 15-minute minimum")
	}
	sess := sara.Session.(*fakeSession)
	if !sess.has("You must play at least 15 minutes") {
		t.Errorf("minimum message missing: %v", sess.messages)
	}
}

func TestCwFlagCaptureScoreAndReturn(t *testing.T) {
	s, sara, _, _, _ := cwTestMatch(t)
	// Take the Zamorak standard from its stand.
	s.cwUseFlagObject(&plugins.ObjectInteractionEvent{Player: sara, ObjectID: objZamorakStandardSafe})
	if s.flagState[teamZamorak] != flagCarried || s.flagCarrier[teamZamorak] != sara {
		t.Fatalf("capture failed: state=%d carrier=%v", s.flagState[teamZamorak], s.flagCarrier[teamZamorak])
	}
	if id := sara.Equipment().ItemAt(game.WeaponSlot).ID(); id != itemZamorakBanner {
		t.Fatalf("banner not equipped: %d", id)
	}
	// Score it at the Saradomin stand.
	s.cwUseFlagObject(&plugins.ObjectInteractionEvent{Player: sara, ObjectID: objSaradominStandardSafe})
	if s.scores[teamSaradomin] != 1 || s.flagState[teamZamorak] != flagSafe {
		t.Fatalf("score failed: scores=%v flag=%d", s.scores, s.flagState[teamZamorak])
	}
	if id := sara.Equipment().ItemAt(game.WeaponSlot).ID(); id > 0 {
		t.Fatalf("banner still equipped after score: %d", id)
	}
	// Own flag dropped inside its own castle returns on pickup.
	s.flagState[teamSaradomin] = flagDropped
	s.flagDropLoc[teamSaradomin] = game.Location{X: 2426, Y: 3076, Z: 1}
	s.cwUseFlagObject(&plugins.ObjectInteractionEvent{Player: sara, ObjectID: objSaradominStandardDrop})
	if s.flagState[teamSaradomin] != flagSafe {
		t.Fatalf("own-flag castle return failed: %d", s.flagState[teamSaradomin])
	}
}

func TestCwFlagDropAndPickup(t *testing.T) {
	s, sara, zam, _, _ := cwTestMatch(t)
	s.cwCaptureFlag(sara, teamZamorak)
	field := game.Location{X: 2400, Y: 3100, Z: 0}
	game.MovePlayerTo(sara, field)
	s.dropCarriedFlag(sara)
	if s.flagState[teamZamorak] != flagDropped || s.flagDropLoc[teamZamorak] != field {
		t.Fatalf("drop failed: state=%d loc=%v", s.flagState[teamZamorak], s.flagDropLoc[teamZamorak])
	}
	// The Zamorak player picks their own dropped flag up in the field.
	game.MovePlayerTo(zam, field)
	s.cwUseFlagObject(&plugins.ObjectInteractionEvent{Player: zam, ObjectID: objZamorakStandardDrop})
	if s.flagState[teamZamorak] != flagCarried || s.flagCarrier[teamZamorak] != zam {
		t.Fatalf("pickup failed: state=%d carrier=%v", s.flagState[teamZamorak], s.flagCarrier[teamZamorak])
	}
	// Dropping on the stepping stones returns it home.
	game.MovePlayerTo(zam, game.Location{X: 2419, Y: 3123, Z: 0})
	s.dropCarriedFlag(zam)
	if s.flagState[teamZamorak] != flagSafe {
		t.Fatalf("stepping-stone return failed: %d", s.flagState[teamZamorak])
	}
}

func TestCwFreeHands(t *testing.T) {
	s, sara, _, _, _ := cwTestMatch(t)
	sara.Equipment().Set(game.WeaponSlot, game.NewItem(4151, 1))
	sara.Equipment().Set(game.ShieldSlot, game.NewItem(1201, 1))
	for i := 0; i < 28; i++ {
		sara.Inventory().Adds(995, 1)
	}
	s.cwCaptureFlag(sara, teamZamorak)
	if s.flagState[teamZamorak] != flagSafe {
		t.Fatal("capture succeeded with a full inventory")
	}
	sess := sara.Session.(*fakeSession)
	if !sess.has("two free inventory spaces") {
		t.Errorf("free-hands message missing: %v", sess.messages)
	}
	sara.Inventory().Delete(995, 2)
	s.cwCaptureFlag(sara, teamZamorak)
	if s.flagState[teamZamorak] != flagCarried {
		t.Fatal("capture failed with two free spaces")
	}
	if sara.Inventory().GetAmount(4151) != 1 || sara.Inventory().GetAmount(1201) != 1 {
		t.Error("weapon/shield not unequipped into inventory")
	}
	if id := sara.Equipment().ItemAt(game.ShieldSlot).ID(); id > 0 {
		t.Errorf("shield still equipped: %d", id)
	}
}

func TestCwTakeFromAfterHold(t *testing.T) {
	s, sara, zam, cycle, _ := cwTestMatch(t)
	mate, mateSess := newTestPlayer("mate")
	s.inGame[mate] = &participant{team: teamSaradomin, joinedTick: *cycle, idleTicks: spawnIdleTicks}
	s.cwCaptureFlag(sara, teamZamorak)
	game.MovePlayerTo(sara, game.Location{X: 2400, Y: 3100, Z: 0})
	game.MovePlayerTo(mate, game.Location{X: 2401, Y: 3100, Z: 0})
	_ = zam
	e := &plugins.PlayerOptionEvent{Player: mate, Target: sara, Option: takeFromOptionSlot}
	*cycle += cwFlagHoldTicks - 1
	s.cwTakeFrom(e)
	if s.flagCarrier[teamZamorak] != sara {
		t.Fatal("take-from succeeded before the three-minute hold")
	}
	if !mateSess.has("three minutes") {
		t.Errorf("hold message missing: %v", mateSess.messages)
	}
	*cycle++
	s.cwTakeFrom(e)
	if s.flagCarrier[teamZamorak] != mate {
		t.Fatal("take-from failed after the three-minute hold")
	}
	if id := mate.Equipment().ItemAt(game.WeaponSlot).ID(); id != itemZamorakBanner {
		t.Errorf("banner not transferred: %d", id)
	}
}

func TestCwDeathRespawnAndFlagDrop(t *testing.T) {
	s, sara, zam, _, _ := cwTestMatch(t)
	s.cwCaptureFlag(sara, teamZamorak)
	field := game.Location{X: 2400, Y: 3100, Z: 0}
	game.MovePlayerTo(sara, field)
	sara.SetAttribute(cwDyingAttr, true)
	e := &plugins.PlayerDeathEvent{Player: sara, Killer: zam}
	s.cwPlayerDeath(e)
	if !e.Handled {
		t.Fatal("death not handled")
	}
	if s.flagState[teamZamorak] != flagDropped || s.flagDropLoc[teamZamorak] != field {
		t.Errorf("flag not dropped at death tile: state=%d loc=%v", s.flagState[teamZamorak], s.flagDropLoc[teamZamorak])
	}
	if !teams[teamSaradomin].respawnBounds.Inside(sara.Location()) {
		t.Errorf("respawn outside start room bounds: %v", sara.Location())
	}
	if s.inGame[sara].deaths != 1 || s.inGame[zam].kills != 1 {
		t.Errorf("deaths/kills not counted: %d/%d", s.inGame[sara].deaths, s.inGame[zam].kills)
	}
	if id := sara.Equipment().ItemAt(game.WeaponSlot).ID(); id > 0 {
		t.Errorf("banner still equipped after death: %d", id)
	}
}

func TestCwRulesAndLeaveEndsGame(t *testing.T) {
	s, sara, zam, cycle, _ := cwTestMatch(t)
	mate, _ := newTestPlayer("mate")
	s.inGame[mate] = &participant{team: teamSaradomin, joinedTick: *cycle, idleTicks: spawnIdleTicks}

	sara.GetCombat() // binds Mobile->Player identity for AsPlayer
	mate.GetCombat()
	zam.GetCombat()
	friendly := &plugins.CanAttackEvent{Attacker: &sara.Mobile, Target: &mate.Mobile}
	s.cwCanAttack(friendly)
	if friendly.Allow == nil || *friendly.Allow {
		t.Error("friendly fire allowed")
	}
	enemy := &plugins.CanAttackEvent{Attacker: &sara.Mobile, Target: &zam.Mobile}
	s.cwCanAttack(enemy)
	if enemy.Allow == nil || !*enemy.Allow {
		t.Error("enemy attack refused")
	}
	teleport := &plugins.CanTeleportEvent{Player: sara}
	s.cwCanTeleport(teleport)
	if teleport.Allow == nil || *teleport.Allow {
		t.Error("teleport allowed in game")
	}

	// Zamorak leaves: the side empties and the game ends.
	s.leaveGame(zam, "")
	if s.phase != phaseIdle || len(s.inGame) != 0 {
		t.Fatalf("game did not end on side emptying: phase=%d inGame=%d", s.phase, len(s.inGame))
	}
	if zam.Location() != lobbyTeleport || sara.Location() != lobbyTeleport {
		t.Error("players not returned to lobby")
	}
}

func TestCwFlagTiles(t *testing.T) {
	if !cwIsSteppingStone(game.Location{X: 2418, Y: 3122}) ||
		!cwIsSteppingStone(game.Location{X: 2378, Y: 3088}) ||
		cwIsSteppingStone(game.Location{X: 2400, Y: 3100}) {
		t.Error("stepping-stone tiles wrong")
	}
	if cwCatapultReturnTeam(game.Location{X: 2383, Y: 3116}) != teamZamorak ||
		cwCatapultReturnTeam(game.Location{X: 2412, Y: 3088}) != teamSaradomin ||
		cwCatapultReturnTeam(game.Location{X: 2383, Y: 3116, Z: 1}) != teamNone {
		t.Error("catapult return tiles wrong")
	}
	if !cwInsideCastle(game.Location{X: 2429, Y: 3074, Z: 3}, teamSaradomin) ||
		cwInsideCastle(game.Location{X: 2414, Y: 3074, Z: 0}, teamSaradomin) ||
		!cwInsideCastle(game.Location{X: 2370, Y: 3133, Z: 3}, teamZamorak) {
		t.Error("castle interior bounds wrong")
	}
}
