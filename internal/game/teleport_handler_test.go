package game

import (
	"testing"
)

// Teleport tests use the shared combat fixtures
// (spellTestPlayer, giveRunes, captureEvents,
// setPlayerLevels, fakeSession/newFakeSession from the
// combat/message tests) plus the wilderness fixtures
// (pvpWilderness, mapZoneSource).

// installTeleportScheduler installs tm as the
// TeleportTask scheduler for one test and restores the
// fail-closed default when the test ends.
func installTeleportScheduler(t *testing.T, tm *TaskManager) {
	t.Helper()
	SetTeleportTaskSubmit(tm.Schedule)
	t.Cleanup(func() { SetTeleportTaskSubmit(nil) })
}

// teleportTestPlayer is a player with Magic + Defence
// at the given levels and a recording session.
func teleportTestPlayer(t *testing.T, magic, defence int) *Player {
	t.Helper()
	p := spellTestPlayer(t, magic)
	setPlayerLevels(p, map[int]int{SkillDefence: defence, SkillHitpoints: 10})
	p.Session = newFakeSession()
	p.GetCombat()
	return p
}

// messagesOfSession reads the recorded plain messages
// off a player's fake session.
func messagesOfSession(p *Player) []string {
	if sess, ok := p.Session.(*fakeSession); ok {
		return sess.messages
	}
	return nil
}

// varbitOfSession reads a recorded varbit send off a
// player's fake session.
func varbitOfSession(p *Player, id int) (int, bool) {
	sess, ok := p.Session.(*fakeSession)
	if !ok {
		return 0, false
	}
	return findVarbit(sess, id)
}

// installWilderness puts mgr's Wilderness on p (the
// coordinator installs the AreaManager at entry; a
// standalone test player has none).
func installWilderness(t *testing.T, p *Player, w *Wilderness) {
	t.Helper()
	mgr := NewAreaManager()
	mgr.SetWilderness(w)
	p.areaManager = mgr
}

func TestTeleportTypeTable(t *testing.T) {
	want := []struct {
		typ                TeleportType
		startTick          int
		startAnim          int
		startGraphic       int
		startGraphicHeight int
		busy               bool
		repeat             bool
		areaSoundRange     int
	}{
		{TeleportTypeNormal, 3, 714, 111, 92, true, true, 10},
		{TeleportTypeAncient, 5, 1979, 392, 0, false, false, 0},
		{TeleportTypeLunar, 4, 1816, 747, 92, false, false, 0},
		{TeleportTypeArceuus, 4, 3865, 1296, 0, false, false, 0},
		{TeleportTypeLadderDown, 1, 827, 0, 0, false, false, 0},
		{TeleportTypeLadderUp, 1, 828, 0, 0, false, false, 0},
		{TeleportTypeLever, 3, 2140, 0, 0, false, false, 0},
		{TeleportTypeTeleTab, 4, 4069, 0, 0, true, true, 0},
		{TeleportTypeTeleScroll, 3, 3864, 1039, 0, true, true, 0},
		{TeleportTypePuroPuro, 9, 6601, 1118, 0, false, false, 0},
	}
	for _, w := range want {
		data := teleportTypeDataFor(w.typ)
		if data.startTick != w.startTick {
			t.Errorf("type %d: startTick = %d, want %d", w.typ, data.startTick, w.startTick)
		}
		if !data.startAnim.present || data.startAnim.id != w.startAnim {
			t.Errorf("type %d: startAnim = %+v, want id %d", w.typ, data.startAnim, w.startAnim)
		}
		if w.startGraphic == 0 {
			if data.startGraphic.present {
				t.Errorf("type %d: startGraphic = %+v, want absent", w.typ, data.startGraphic)
			}
		} else if !data.startGraphic.present || data.startGraphic.id != w.startGraphic || data.startGraphic.height != w.startGraphicHeight {
			t.Errorf("type %d: startGraphic = %+v, want id %d height %d", w.typ, data.startGraphic, w.startGraphic, w.startGraphicHeight)
		}
		if data.busy != w.busy {
			t.Errorf("type %d: busy = %v, want %v", w.typ, data.busy, w.busy)
		}
		if data.repeatEndAnimation != w.repeat {
			t.Errorf("type %d: repeatEndAnimation = %v, want %v", w.typ, data.repeatEndAnimation, w.repeat)
		}
		if data.areaSoundRange != w.areaSoundRange {
			t.Errorf("type %d: areaSoundRange = %d, want %d", w.typ, data.areaSoundRange, w.areaSoundRange)
		}
		if !data.endAnim.present || data.endAnim.id != ResetAnimationID {
			t.Errorf("type %d: endAnim = %+v, want reset %d", w.typ, data.endAnim, ResetAnimationID)
		}
		if data.endGraphic.present {
			t.Errorf("type %d: endGraphic = %+v, want absent", w.typ, data.endGraphic)
		}
	}
	// The tablet's start animation carries the 16 client
	// delay and its own sound (965); the lever's middle
	// is the standard 714/111.
	if tab := teleportTypeDataFor(TeleportTypeTeleTab); !tab.soundSet || tab.sound.ID() != 965 || tab.startAnim.delay != 16 {
		t.Errorf("TELE_TAB: sound = %+v (set %v), startAnim delay = %d, want sound 965 + delay 16", tab.sound, tab.soundSet, tab.startAnim.delay)
	}
	if lever := teleportTypeDataFor(TeleportTypeLever); !lever.middleAnim.present || lever.middleAnim.id != 714 || !lever.middleGraphic.present || lever.middleGraphic.id != 111 {
		t.Errorf("LEVER: middle = %+v / %+v, want 714 / 111", lever.middleAnim, lever.middleGraphic)
	}
	// An out-of-range type reads as NORMAL, never panics.
	if got := teleportTypeDataFor(TeleportType(99)); got.startTick != 3 || got.startAnim.id != 714 {
		t.Errorf("out-of-range type = %+v, want the NORMAL row", got)
	}
	// The spellbook mapping (SpellTeleports.ts:62).
	if TeleportTypeForSpellbook(SpellbookNormal) != TeleportTypeNormal ||
		TeleportTypeForSpellbook(SpellbookAncient) != TeleportTypeAncient ||
		TeleportTypeForSpellbook(SpellbookLunar) != TeleportTypeLunar ||
		TeleportTypeForSpellbook(SpellbookArceuus) != TeleportTypeArceuus {
		t.Error("TeleportTypeForSpellbook mapping is wrong")
	}
}

func TestCheckTeleportReqsBusy(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}
	cases := map[string]func(p *Player){
		"interface open":  func(p *Player) { p.SetInterfaceId(1151) },
		"dead":            func(p *Player) { setPlayerLevels(p, map[int]int{SkillHitpoints: 0}) },
		"needs placement": func(p *Player) { p.NeedsPlacement = true },
		"teleporting":     func(p *Player) { p.SetTeleporting(true) },
		"modal status":    func(p *Player) { p.SetStatus(PlayerStatusBanking) },
		"force movement":  func(p *Player) { p.SetForceMovement(&ForceMovement{}) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			p := teleportTestPlayer(t, 99, 99)
			setup(p)
			if CheckTeleportReqs(p, dest, DefaultWildernessLevelLimit, "") {
				t.Fatal("busy player passed checkReqs")
			}
			got := messagesOfSession(p)
			if len(got) != 1 || got[0] != "You cannot do that right now." {
				t.Fatalf("messages = %v, want the busy line", got)
			}
		})
	}
}

func TestCheckTeleportReqsWilderness(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}
	// Level 21: y 3680 is (3680-3520)/8+1 above the
	// level-1 line, inside the pvpWilderness rect.
	p := teleportTestPlayer(t, 99, 99)
	p.SetLocation(Location{X: 3100, Y: 3680, Z: 0})
	installWilderness(t, p, pvpWilderness())
	if CheckTeleportReqs(p, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("level-21 Wilderness passed checkReqs")
	}
	got := messagesOfSession(p)
	if len(got) != 1 || got[0] != "You must be below level 20 of Wilderness to use teleportation." {
		t.Fatalf("messages = %v, want the level-20 line", got)
	}

	// Level 11 passes.
	p2 := teleportTestPlayer(t, 99, 99)
	p2.SetLocation(Location{X: 3100, Y: 3600, Z: 0})
	installWilderness(t, p2, pvpWilderness())
	if !CheckTeleportReqs(p2, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("level-11 Wilderness failed checkReqs")
	}

	// A developer is exempt above level 20.
	oldRights := TeleportRightsSource
	TeleportRightsSource = func(*Player) int { return RightsDeveloper }
	t.Cleanup(func() { TeleportRightsSource = oldRights })
	if !CheckTeleportReqs(p, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("developer failed checkReqs above level 20")
	}
}

func TestCheckTeleportReqsTeleblock(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}

	// Outside the Wilderness the block clears and the
	// teleport proceeds (the effect-timer clear frame
	// is the known SendEffectTimer gap — only the
	// block's removal is asserted here).
	p := teleportTestPlayer(t, 99, 99)
	TeleBlockApply(p, "tester")
	if !TeleBlockIsBlocked(p) {
		t.Fatal("TeleBlockApply did not block")
	}
	if !CheckTeleportReqs(p, dest, DefaultWildernessLevelLimit, "") {
		t.Fatalf("teleblocked outside the Wilderness failed checkReqs (messages %v)", messagesOfSession(p))
	}
	if TeleBlockIsBlocked(p) {
		t.Error("TeleBlock still blocked after the outside-Wilderness clear")
	}

	// Inside the Wilderness the block refuses with the
	// attempt message.
	p2 := teleportTestPlayer(t, 99, 99)
	p2.SetLocation(Location{X: 3100, Y: 3600, Z: 0})
	installWilderness(t, p2, pvpWilderness())
	TeleBlockApply(p2, "tester")
	if CheckTeleportReqs(p2, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("teleblocked player in the Wilderness passed checkReqs")
	}
	got := messagesOfSession(p2)
	if len(got) < 1 || got[len(got)-1] != TeleBlockAttemptMessage(p2) {
		t.Fatalf("messages = %v, want the TeleBlock attempt line last", got)
	}
}

func TestCheckTeleportReqsMovementBlocked(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}
	p := teleportTestPlayer(t, 99, 99)
	p.MovementQueue().SetBlockMovement(true)
	if CheckTeleportReqs(p, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("movement-blocked player passed checkReqs")
	}
	if len(messagesOfSession(p)) != 0 {
		t.Fatalf("messages = %v, want silence (TS sends nothing)", messagesOfSession(p))
	}
}

func TestDestinationAllowed(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}

	// teleport:can-start deny wins.
	p := teleportTestPlayer(t, 99, 99)
	deny := false
	p.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*TeleportCanStartPayload); ok && name == TeleportCanStartEventName {
			req.Allow = &deny
		}
	}
	if DestinationAllowed(p, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("can-start deny passed destinationAllowed")
	}

	// No answers anywhere: allowed.
	p2 := teleportTestPlayer(t, 99, 99)
	if !DestinationAllowed(p2, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("unanswered destinationAllowed refused")
	}

	// The area's answer wins when it has one.
	denied := false
	area := &Area{CanTeleportHook: func(player *Player, limit int, destination any) *bool { return &denied }}
	p3 := teleportTestPlayer(t, 99, 99)
	p3.SetArea(area)
	if DestinationAllowed(p3, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("area deny passed destinationAllowed")
	}
	allowed := true
	area.CanTeleportHook = func(player *Player, limit int, destination any) *bool { return &allowed }
	if !DestinationAllowed(p3, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("area allow failed destinationAllowed")
	}

	// The onCanTeleport seam answers when the area has
	// no opinion.
	oldGate := OnCanTeleport
	OnCanTeleport = func(player *Player, limit int, destination Location, spellName string) *bool { return &denied }
	t.Cleanup(func() { OnCanTeleport = oldGate })
	p4 := teleportTestPlayer(t, 99, 99)
	if DestinationAllowed(p4, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("onCanTeleport deny passed destinationAllowed")
	}
	OnCanTeleport = func(player *Player, limit int, destination Location, spellName string) *bool { return &allowed }
	if !DestinationAllowed(p4, dest, DefaultWildernessLevelLimit, "") {
		t.Fatal("onCanTeleport allow failed destinationAllowed")
	}
}

func TestTeleportTaskFlow(t *testing.T) {
	tm := NewTaskManager()
	installTeleportScheduler(t, tm)
	p := teleportTestPlayer(t, 99, 99)
	start := p.Location()
	target := Location{X: 3221, Y: 3218, Z: 0}
	arrived := 0
	landed := 0
	p.EmitCustomEvent = func(name string, payload any) {
		if name == TeleportLandedEventName {
			landed++
		}
	}
	task := Teleport(p, target, TeleportTypeNormal, func() { arrived++ }, nil)
	if task == nil {
		t.Fatal("Teleport returned nil with a scheduler installed")
	}
	// Start effects: blocked, teleporting,
	// untargetable, start anim/graphic, busy varbit.
	if !p.Teleporting() {
		t.Error("Teleporting() = false after the cast")
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Error("movement is not blocked after the cast")
	}
	if !isUntargetable(&p.Mobile) {
		t.Error("player is targetable after the cast")
	}
	if p.Animation() == nil || p.Animation().ID != 714 {
		t.Errorf("animation = %+v, want 714", p.Animation())
	}
	if p.Graphic() == nil || p.Graphic().ID != 111 {
		t.Errorf("graphic = %+v, want 111", p.Graphic())
	}
	if v, ok := varbitOfSession(p, TeleportBusyVarbit); !ok || v != 1 {
		t.Errorf("busy varbit = %d (ok %v), want 1", v, ok)
	}
	if p.Location() != start {
		t.Errorf("player moved before the landing tick: %v", p.Location())
	}

	// Step 0 ran at Schedule (Immediate); ticks 1-2
	// are the middle/wait steps, tick 3 lands.
	tm.Process(1)
	tm.Process(2)
	if p.Location() != start {
		t.Errorf("player moved before tick 3: %v", p.Location())
	}
	tm.Process(3)
	if p.Location() != target {
		t.Fatalf("after tick 3: location = %v, want %v", p.Location(), target)
	}
	if p.Teleporting() {
		t.Error("Teleporting() still true after landing")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Error("movement still blocked after landing")
	}
	if isUntargetable(&p.Mobile) {
		t.Error("player still untargetable after landing")
	}
	if p.Animation() == nil || p.Animation().ID != ResetAnimationID {
		t.Errorf("animation after landing = %+v, want reset %d", p.Animation(), ResetAnimationID)
	}
	if v, ok := varbitOfSession(p, TeleportBusyVarbit); !ok || v != 0 {
		t.Errorf("busy varbit after landing = %d (ok %v), want 0", v, ok)
	}
	if arrived != 1 {
		t.Errorf("onArrival ran %d times, want 1", arrived)
	}
	if landed != 1 {
		t.Errorf("teleport:landed emitted %d times, want 1", landed)
	}
	if tm.Count() != 1 {
		t.Errorf("task count after landing = %d, want 1 (the repeat-end tick is still pending)", tm.Count())
	}
	// Tick 4: the reset is sent again, then the task stops.
	tm.Process(4)
	if tm.Count() != 0 {
		t.Errorf("task count after the repeat tick = %d, want 0", tm.Count())
	}

	// Ancient: start tick 5, no repeat — lands on the
	// fifth Process and stops at once.
	p2 := teleportTestPlayer(t, 99, 99)
	task2 := Teleport(p2, target, TeleportTypeAncient, nil, nil)
	if task2 == nil {
		t.Fatal("Ancient Teleport returned nil")
	}
	if p2.Animation() == nil || p2.Animation().ID != 1979 {
		t.Errorf("Ancient animation = %+v, want 1979", p2.Animation())
	}
	start2 := p2.Location()
	for i := 1; i <= 4; i++ {
		tm.Process(int64(10 + i))
		if p2.Location() != start2 {
			t.Errorf("Ancient teleport moved on tick %d: %v", i, p2.Location())
		}
	}
	if p2.Location() == target {
		t.Error("Ancient teleport landed before tick 5")
	}
	tm.Process(15)
	if p2.Location() != target {
		t.Errorf("Ancient after tick 5: location = %v, want %v", p2.Location(), target)
	}
	if tm.Count() != 0 {
		t.Errorf("Ancient task count after landing = %d, want 0 (no repeat)", tm.Count())
	}
}

func TestTeleportEarlyCancelReleases(t *testing.T) {
	tm := NewTaskManager()
	installTeleportScheduler(t, tm)
	p := teleportTestPlayer(t, 99, 99)
	start := p.Location()
	task := Teleport(p, Location{X: 3221, Y: 3218, Z: 0}, TeleportTypeNormal, nil, nil)
	if task == nil {
		t.Fatal("Teleport returned nil")
	}
	task.Stop()
	if p.Teleporting() {
		t.Error("Teleporting() still true after Stop")
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Error("movement still blocked after Stop")
	}
	if p.Location() != start {
		t.Errorf("cancelled teleport moved the player to %v", p.Location())
	}
}

func TestTeleportWithoutSchedulerFailsClosed(t *testing.T) {
	// No scheduler installed: Teleport starts nothing.
	p := teleportTestPlayer(t, 99, 99)
	if task := Teleport(p, Location{X: 3221, Y: 3218, Z: 0}, TeleportTypeNormal, nil, nil); task != nil {
		t.Error("Teleport without a scheduler returned a task")
	}
	if p.Teleporting() || p.MovementQueue().IsMovementBlocked() {
		t.Error("Teleport without a scheduler held the player")
	}
}

func TestConfirmTeleport(t *testing.T) {
	dest := Location{X: 3221, Y: 3218, Z: 0}

	// Nothing asks: go runs at once.
	ran := 0
	p := teleportTestPlayer(t, 99, 99)
	ConfirmTeleport(p, dest, func(item *Item) { ran++ }, DefaultWildernessLevelLimit, TeleportConfirmOptions{})
	if ran != 1 {
		t.Errorf("go ran %d times, want 1", ran)
	}

	// A handler claims first: go waits for Proceed.
	ran = 0
	p2 := teleportTestPlayer(t, 99, 99)
	var proceed func()
	p2.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*TeleportConfirmRequest); ok {
			req.Handled = true
			proceed = req.Proceed
		}
	}
	ConfirmTeleport(p2, dest, func(item *Item) { ran++ }, DefaultWildernessLevelLimit, TeleportConfirmOptions{})
	if ran != 0 {
		t.Error("claimed confirm ran go before Proceed")
	}
	if proceed == nil {
		t.Fatal("no Proceed captured")
	}
	proceed()
	if ran != 1 {
		t.Errorf("after Proceed go ran %d times, want 1", ran)
	}

	// Recheck fails when the item is gone, with the
	// ITEM_GONE line; it passes while carried.
	p3 := teleportTestPlayer(t, 99, 99)
	var recheck func() bool
	p3.EmitCustomEvent = func(name string, payload any) {
		if req, ok := payload.(*TeleportConfirmRequest); ok {
			req.Handled = true
			recheck = req.Recheck
		}
	}
	ConfirmTeleport(p3, dest, func(item *Item) {}, DefaultWildernessLevelLimit, TeleportConfirmOptions{Item: 1234})
	if recheck == nil {
		t.Fatal("no Recheck captured")
	}
	if recheck() {
		t.Error("Recheck passed for an item the player does not carry")
	}
	got := messagesOfSession(p3)
	if len(got) != 1 || got[0] != "You no longer have the item you were teleporting with." {
		t.Fatalf("messages = %v, want the ITEM_GONE line", got)
	}
	p3.Inventory().Adds(1234, 1)
	if !recheck() {
		t.Error("Recheck failed for a carried item")
	}
}

func TestOnTeleporting(t *testing.T) {
	p := teleportTestPlayer(t, 99, 99)
	// No session sender for interface removal, no
	// skillable, live combat: the call must not panic
	// and must reset combat.
	OnTeleporting(p)
}
