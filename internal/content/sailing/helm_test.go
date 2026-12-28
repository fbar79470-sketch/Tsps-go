package sailing

import (
	"math"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

func sailButtonEvent(p *game.Player, slot int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: sidepanelGroup, HasGroupID: true,
		ChildID: sidepanelFacilitiesChild, HasChildID: true,
		Slot: slot, HasSlot: true,
	}
}

func TestSailButtonTransition(t *testing.T) {
	cases := []struct {
		slot, moveMode int
		want           string
		ok             bool
	}{
		{0, moveStopped, "full", true},
		{0, moveMoored, "full", true},
		{0, moveHalf, "stop", true},
		{0, moveFull, "stop", true},
		{0, moveReverse, "stop", true},
		{1, moveStopped, "reverse", true},
		{1, moveMoored, "reverse", true},
		{1, moveFull, "half", true},
		{1, moveHalf, "stop", true},
		{1, moveReverse, "", false},
		{2, moveStopped, "half", true},
		{2, moveMoored, "half", true},
		{2, moveHalf, "full", true},
		{2, moveReverse, "stop", true},
		{2, moveFull, "", false},
		{3, moveStopped, "", false},
		{-1, moveStopped, "", false},
	}
	for _, c := range cases {
		got, ok := sailButtonTransition(c.slot, c.moveMode)
		if got != c.want || ok != c.ok {
			t.Errorf("slot %d mode %d = %q,%v want %q,%v", c.slot, c.moveMode, got, ok, c.want, c.ok)
		}
	}
}

func TestSailSound(t *testing.T) {
	cases := []struct {
		from, to int
		want     int
		ok       bool
	}{
		{moveStopped, moveFull, soundSailsFull, true},
		{moveMoored, moveFull, soundSailsFull, true},
		{moveHalf, moveFull, soundSpeedRaise, true},
		{moveStopped, moveHalf, soundSailsSet, true},
		{moveFull, moveHalf, soundSpeedLower, true},
		{moveFull, moveStopped, soundUnsetFull, true},
		{moveHalf, moveStopped, soundUnsetHalf, true},
		{moveReverse, moveStopped, 0, false},
		{moveStopped, moveReverse, 0, false},
		{moveFull, moveFull, 0, false},
	}
	for _, c := range cases {
		got, ok := sailSound(c.from, c.to)
		if got != c.want || ok != c.ok {
			t.Errorf("sound %d->%d = %d,%v want %d,%v", c.from, c.to, got, ok, c.want, c.ok)
		}
	}
}

func TestTakeHelmLockIn(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("helmsman")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	if !s.takeHelm(p, boat, nil) {
		t.Fatal("takeHelm refused")
	}
	if boat.HelmPlayerID == nil || *boat.HelmPlayerID != p.GetIndex() {
		t.Fatal("helm player not set")
	}
	if boat.Heading != boat.Angle {
		t.Fatal("heading not settled to the angle")
	}
	if session.varbits[varbitFacilityLockedIn] != helmLockedIn {
		t.Fatalf("locked in = %d", session.varbits[varbitFacilityLockedIn])
	}
	if session.varbits[varbitSidepanelPlayerAtHelm] != 1 {
		t.Fatal("player at helm varbit not set")
	}
	if session.varbits[varbitSidepanelHelmStatus] != helmNavigating {
		t.Fatal("helm status not navigating")
	}
	if session.varbits[varbitSidepanelBoatMoveMode] != moveMoored {
		t.Fatalf("move mode = %d, want moored", session.varbits[varbitSidepanelBoatMoveMode])
	}
}

func TestSailButtons(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("buttoner")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.takeHelm(p, boat, nil)

	click := func(slot int) {
		event := sailButtonEvent(p, slot)
		s.clickSailButton(event)
		if !event.Handled {
			t.Fatalf("slot %d not handled", slot)
		}
	}
	click(0) // moored -> full
	if session.varbits[varbitSidepanelBoatMoveMode] != moveFull || boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("slot 0 did not set full sail")
	}
	if session.varbits[varbitSidepanelSailToggled] != 1 {
		t.Fatal("sail toggled not set")
	}
	click(2) // already full
	if !hasMessage(session, "The boat is already going as fast as it can.") {
		t.Fatalf("messages = %v", session.messages)
	}
	click(1) // full -> half
	if session.varbits[varbitSidepanelBoatMoveMode] != moveHalf || boat.MoveMode != game.BoatMoveModeHalf {
		t.Fatal("slot 1 did not lower to half")
	}
	click(1) // half -> stop
	if session.varbits[varbitSidepanelBoatMoveMode] != moveStopped || boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("slot 1 did not stop")
	}
	if session.varbits[varbitSidepanelSailToggled] != 0 {
		t.Fatal("sail toggled not cleared")
	}
	click(1) // stopped -> reverse
	if session.varbits[varbitSidepanelBoatMoveMode] != moveReverse || boat.MoveMode != game.BoatMoveModeReverse {
		t.Fatal("slot 1 did not reverse")
	}
	click(1) // already reversing
	if !hasMessage(session, "The boat is already reversing.") {
		t.Fatalf("messages = %v", session.messages)
	}
	click(2) // reverse -> stop
	if boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("slot 2 did not stop the reversing boat")
	}
}

func TestLeaveHelmStopsBoat(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("leaver2")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.takeHelm(p, boat, nil)
	s.setSailMode(p, boat, "full")
	s.helmLeave(p, boat)
	if boat.HelmPlayerID != nil {
		t.Fatal("helm player not cleared")
	}
	if boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("boat not stopped on leaving the helm")
	}
	if session.varbits[varbitFacilityLockedIn] != 0 || session.varbits[varbitSidepanelPlayerAtHelm] != 0 {
		t.Fatal("lock-in varbits not cleared")
	}
	if session.varbits[varbitSidepanelHelmStatus] != helmFree {
		t.Fatal("helm status not free")
	}
	if session.varbits[varbitSidepanelBoatMoveMode] != moveStopped {
		t.Fatal("move mode varbit not stopped")
	}
}

func TestLeaveHelmUnderSail(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("sailon")
	session.varbits[varbitStopWhenLeavingHelmDisabled] = 1
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.takeHelm(p, boat, nil)
	s.setSailMode(p, boat, "full")
	s.helmLeave(p, boat)
	if boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("boat did not sail on with the setting unticked")
	}
	if session.varbits[varbitSidepanelBoatMoveMode] != moveFull {
		t.Fatal("move mode varbit changed under sail")
	}
	if session.varbits[varbitSidepanelHelmStatus] != helmFree || session.varbits[varbitSidepanelPlayerAtHelm] != 0 {
		t.Fatal("helm not freed under sail")
	}
}

func TestToggleHelm(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("toggler")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: p, Location: p.Location()}
	if !s.toggleHelm(event) {
		t.Fatal("toggleHelm fell through")
	}
	if boat.HelmPlayerID == nil {
		t.Fatal("toggle did not take the helm")
	}
	s.toggleHelm(event)
	if boat.HelmPlayerID != nil {
		t.Fatal("toggle did not leave the helm")
	}
}

func TestAdjustSails(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("adjuster")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	event := &plugins.ObjectInteractionEvent{Player: p, Location: p.Location()}
	// Nobody at the helm: refused.
	s.adjustSails("full")(event)
	if !hasMessage(session, "You or a crewmate must be navigating at the helm to adjust the sails.") {
		t.Fatalf("messages = %v", session.messages)
	}
	s.takeHelm(p, boat, nil)
	s.adjustSails("full")(event)
	if boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("Set did not raise full sail")
	}
	s.adjustSails("full")(event) // already set: no-op
	if boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("second Set changed the sails")
	}
	s.adjustSails("stop")(event)
	if boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("Un-set did not lower the sails")
	}
}

func TestTrimGustAndLull(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("trimmer")
	defer installPlayers(p)()
	boat := boardOwnBoat(t, s, core, p, "sloop", "the_pandemonium")
	owned := core.ActiveBoat(p)
	owned.Parts.Sails = 3 // trim_xp 48
	s.takeHelm(p, boat, nil)
	if s.trimSails(p, boat, &p.Mobile, false) {
		t.Fatal("trimmed with no gust")
	}
	s.setSailMode(p, boat, "full")
	wind := s.helm().winds[boat]
	if wind == nil {
		t.Fatal("no wind after setting sail")
	}
	wind.nextGust = 0
	s.tickWind(boat, wind)
	if !hasMessage(session, gustMessage) {
		t.Fatalf("messages = %v", session.messages)
	}
	if !s.canTrim(boat) {
		t.Fatal("gust not trimmable")
	}
	before := p.Skills().Experience(game.SkillSailing)
	if !s.trimSails(p, boat, &p.Mobile, false) {
		t.Fatal("trim refused during a gust")
	}
	if boat.BoostSpeed == nil || *boat.BoostSpeed != game.BurstStep {
		t.Fatal("trim did not set the burst speed")
	}
	if !s.isTrimmed(boat) {
		t.Fatal("not trimmed after trimSails")
	}
	wantXP := int(math.Floor(s.tables.PartsXP.TrimXP[3] + 1e-6))
	if got := p.Skills().Experience(game.SkillSailing) - before; got != wantXP {
		t.Fatalf("trim XP = %d, want %d", got, wantXP)
	}
	if !hasMessage(session, trimMessage) {
		t.Fatalf("messages = %v", session.messages)
	}
	// The boost ends: the lull.
	wind.boostEnds = wind.clock
	s.tickWind(boat, wind)
	if boat.BoostSpeed != nil || s.isTrimmed(boat) {
		t.Fatal("boost survived the lull")
	}
	if !hasMessage(session, lullMessage) {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestCrewTrimPaysThroughEvent(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("captain2")
	defer installPlayers(p)()
	boat := boardOwnBoat(t, s, core, p, "sloop", "the_pandemonium")
	owned := core.ActiveBoat(p)
	owned.Parts.Sails = 3
	npc := game.NewNPC(1, p.Location())
	npc.SetRegistered(true)
	boat.HelmCrew = &npc.Mobile
	s.setSailMode(p, boat, "full")
	wind := s.helm().winds[boat]
	wind.nextGust = 0
	s.tickWind(boat, wind) // gust starts
	s.tickWind(boat, wind)
	s.tickWind(boat, wind)
	s.tickWind(boat, wind) // 3 ticks in: the crewmate trims
	if boat.BoostSpeed == nil {
		t.Fatal("crewmate did not trim the gust")
	}
	// The crew slice pays the captain a share of 48 XP by
	// Helmsmanship; with no crew aboard the share is 0, so
	// only the burst is asserted here.
}

func TestWindCatcherStoreAndRelease(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("catcher")
	defer installPlayers(p)()
	boat, owned, _ := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, 59684))
	owned.Parts.Sails = 3
	s.setCatcherEnabled(p, true)
	processTicks(2)
	if !owned.WindCatcherOn {
		t.Fatal("catcher not enabled")
	}
	if session.varbits[varbitCatcherEnabled] != 1 {
		t.Fatal("enabled varbit not sent")
	}
	specLoc(t, s, boat, 59683) // loc switched on
	s.takeHelm(p, boat, nil)
	s.setSailMode(p, boat, "full")
	wind := s.helm().winds[boat]
	wind.nextGust = 0
	s.tickWind(boat, wind)
	before := p.Skills().Experience(game.SkillSailing)
	if !s.trimSails(p, boat, &p.Mobile, false) {
		t.Fatal("trim refused")
	}
	if catcherMotes(owned) != 1 || catcherOwed(owned) != 1 {
		t.Fatalf("motes/owed = %v/%v", catcherMotes(owned), catcherOwed(owned))
	}
	if boat.BoostSpeed != nil {
		t.Fatal("stored trim gave a burst")
	}
	wantStored := int(math.Floor(math.Round(s.tables.PartsXP.TrimXP[3]*storedTrimXPShare) + 1e-6))
	if got := p.Skills().Experience(game.SkillSailing) - before; got != wantStored {
		t.Fatalf("stored trim XP = %d, want %d", got, wantStored)
	}
	processTicks(1)
	if session.varbits[varbitCatcherCharges] != 1 {
		t.Fatal("charges varbit not sent after storing")
	}
	before = p.Skills().Experience(game.SkillSailing)
	s.releaseWindMote(p)
	if catcherMotes(owned) != 0 || catcherOwed(owned) != 0 {
		t.Fatal("mote not consumed on release")
	}
	if boat.BoostSpeed == nil {
		t.Fatal("release gave no burst")
	}
	if got := p.Skills().Experience(game.SkillSailing) - before; got != 40 {
		t.Fatalf("release XP = %d, want 40 (full XP owed)", got)
	}
	if !hasMessage(session, releasedText) {
		t.Fatalf("messages = %v", session.messages)
	}
	s.releaseWindMote(p)
	if !hasMessage(session, noMotesText) {
		t.Fatalf("messages = %v", session.messages)
	}
	// Panel release with a fresh mote.
	setCatcherMotes(owned, 1)
	hotspot := s.tables.hotspotAt(owned, specLoc(t, s, boat, 59683).X, specLoc(t, s, boat, 59683).Y)
	event := sailButtonEvent(p, facilityRowSlot(hotspot, 0))
	s.catcherPanelClick(event)
	if !event.Handled || catcherMotes(owned) != 0 {
		t.Fatal("panel release did not consume the mote")
	}
}

func TestWindCatcherOrbRelease(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("orber")
	defer installPlayers(p)()
	boat, owned, _ := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, 59684))
	owned.WindCatcherOn = true
	setCatcherMotes(owned, 1)
	s.takeHelm(p, boat, nil)
	orbID, ok, err := s.tables.defs.GetComponentId("orbs:specbutton")
	if err != nil || !ok {
		t.Skip("orb component not in cache")
	}
	event := &plugins.WidgetActionEvent{
		Player: p,
		Packet: protocol.WidgetAction{WidgetID: int32(orbID), ButtonNum: 1, HasButtonNum: true},
	}
	s.catcherOrbClick(event)
	if !event.Handled {
		t.Fatal("orb click not handled at the helm")
	}
	if catcherMotes(owned) != 0 {
		t.Fatal("orb release did not consume the mote")
	}
}

func TestAnchorDropRaiseAndReminder(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("anchorer")
	boat, owned, _ := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, 59687))
	loc := specLoc(t, s, boat, 59687)
	event := &plugins.ObjectInteractionEvent{Player: p, Location: deckTileOf(boat, loc)}
	if !s.dropAnchor(event) {
		t.Fatal("dropAnchor fell through")
	}
	if !owned.AnchorDown {
		t.Fatal("anchor not down")
	}
	if boat.SpeedLimits[anchorLimit] != 0 {
		t.Fatal("anchor speed limit not set")
	}
	if !hasMessage(session, anchorDroppedText) {
		t.Fatalf("messages = %v", session.messages)
	}
	processTicks(anchorLoweredTicks)
	specLoc(t, s, boat, 59688) // lowered loc swapped in
	// Dropping again: already in use.
	s.dropAnchor(event)
	processTicks(anchorInUseTicks)
	if !hasMessage(session, anchorInUseText) {
		t.Fatalf("messages = %v", session.messages)
	}
	// Setting sail with the anchor down reminds once.
	s.setSailMode(p, boat, "full")
	processTicks(anchorReminderTick)
	if !hasMessage(session, anchorReminderText) {
		t.Fatalf("messages = %v", session.messages)
	}
	if session.varbits[varbitAnchorRemind] != 1 {
		t.Fatal("reminder varbit not set")
	}
	s.setSailMode(p, boat, "half")
	processTicks(anchorReminderTick)
	reminders := 0
	for _, message := range session.messages {
		if message == anchorReminderText {
			reminders++
		}
	}
	if reminders != 1 {
		t.Fatalf("reminders = %d, want 1", reminders)
	}
	// Raise.
	event.Location = deckTileOf(boat, specLoc(t, s, boat, 59688))
	if !s.raiseAnchor(event) {
		t.Fatal("raiseAnchor fell through")
	}
	if owned.AnchorDown {
		t.Fatal("anchor still down after raise")
	}
	if _, held := boat.SpeedLimits[anchorLimit]; held {
		t.Fatal("anchor speed limit not lifted")
	}
	processTicks(anchorRaisedTicks)
	specLoc(t, s, boat, 59687)
}

func TestLeaveHelmEvent(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("eventleaver")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.takeHelm(p, boat, nil)
	request := &leaveHelmEvent{Player: p}
	s.leaveHelmFor(request)
	if !request.Left || boat.HelmPlayerID != nil {
		t.Fatal("leave-helm did not release the helm")
	}
	request = &leaveHelmEvent{Player: p}
	s.leaveHelmFor(request)
	if request.Left {
		t.Fatal("leave-helm reported left when not at the helm")
	}
}

func TestSuppliedHelm(t *testing.T) {
	s, _, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("sceneowner")
	ship := s.spawnStaticShip("the_zenith", p, true, nil, nil, nil, 0, 0)
	if ship == nil {
		t.Fatal("the_zenith did not spawn")
	}
	if refusal := s.boardStaticShip(p, ship); refusal != "" {
		t.Fatalf("boardStaticShip refused: %s", refusal)
	}
	request := &takeHelmRequest{Player: p, Boat: ship.boat}
	s.takeSuppliedHelm(request)
	if !request.Accepted {
		t.Fatal("supplied helm refused")
	}
	if ship.boat.HelmPlayerID == nil || *ship.boat.HelmPlayerID != p.GetIndex() {
		t.Fatal("supplied helm player not set")
	}
	if session.varbits[varbitFacilityLockedIn] != helmLockedIn {
		t.Fatal("supplied helm did not lock in")
	}
	// Reapplying is accepted without toggling off.
	s.takeSuppliedHelm(request)
	if !request.Accepted || ship.boat.HelmPlayerID == nil {
		t.Fatal("reapplied supplied helm not accepted")
	}
	sails := &setSuppliedSailsRequest{Player: p, Boat: ship.boat, Mode: "full"}
	s.setSuppliedSails(sails)
	if !sails.Accepted || ship.boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("set-supplied-sails refused")
	}
	leave := &leaveHelmBoatRequest{Player: p, Boat: ship.boat}
	s.leaveHelmFor(leave)
	if !leave.Left || ship.boat.HelmPlayerID != nil {
		t.Fatal("boat-scoped leave-helm did not release")
	}
	if ship.boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("supplied ship did not stop on release")
	}
	// A boat-scoped leave for another boat never falls through.
	s.takeSuppliedHelm(request)
	other := &leaveHelmBoatRequest{Player: p, Boat: &game.Boat{}}
	s.leaveHelmFor(other)
	if other.Left || ship.boat.HelmPlayerID == nil {
		t.Fatal("foreign boat-scoped leave released the supplied helm")
	}
	s.leaveStaticShip(p)
	s.disposeStaticShip(ship)
}

func TestEscapeBoat(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("escaper")
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	_ = boat
	event := &plugins.ObjectInteractionEvent{Player: p, Location: p.Location()}
	s.escapeBoat(event)
	p.GetDialogueManager().Advance()
	prompts := hub.MultiChatboxPrompt()
	if _, _, ok := prompts.GetPending(p); !ok {
		t.Fatal("no escape prompt pending")
	}
	// No: stay on the boat.
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("escape prompt did not consume No")
	}
	if core.InstanceAboard(p) == nil {
		t.Fatal("escaped after answering No")
	}
	// Yes: the boat is lost at sea.
	s.escapeBoat(event)
	p.GetDialogueManager().Advance()
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("escape prompt did not consume Yes")
	}
	if core.InstanceAboard(p) != nil {
		t.Fatal("still aboard after escaping")
	}
	owned := boatBySlot(p, 0)
	if owned.Location.Kind != game.BoatLocationSunk {
		t.Fatalf("boat location = %v, want sunk", owned.Location.Kind)
	}
	if !hasMessage(session, abandoned) {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestRaiseSailForHeading(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("header")
	defer installPlayers(p)()
	boat := boardOwnBoat(t, s, core, p, "raft", "the_pandemonium")
	s.takeHelm(p, boat, nil) // moored
	s.raiseSailForHeading(&p.Mobile, boat)
	if boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("first heading did not raise full sail")
	}
	s.setSailMode(p, boat, "stop") // stopped at the helm
	s.raiseSailForHeading(&p.Mobile, boat)
	if boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("first-time-only raised sail from stopped")
	}
	session.varbits[varbitStartBoatWhenSettingHeading] = startAlways
	s.raiseSailForHeading(&p.Mobile, boat)
	if boat.MoveMode != game.BoatMoveModeFull {
		t.Fatal("Always did not raise sail from stopped")
	}
	s.setSailMode(p, boat, "stop")
	session.varbits[varbitStartBoatWhenSettingHeading] = startNever
	s.raiseSailForHeading(&p.Mobile, boat)
	if boat.MoveMode != game.BoatMoveModeStopped {
		t.Fatal("Never raised sail")
	}
}

type fakeObjectDef struct {
	name         string
	interactions []string
}

func (d *fakeObjectDef) ID() int                   { return 1 }
func (d *fakeObjectDef) Name() string              { return d.name }
func (d *fakeObjectDef) SizeX() int                { return 1 }
func (d *fakeObjectDef) SizeY() int                { return 1 }
func (d *fakeObjectDef) BlockingMask() int         { return 0 }
func (d *fakeObjectDef) Interactions() []string    { return d.interactions }
func (d *fakeObjectDef) IsClippedDecoration() bool { return false }

type fakeObject struct{ location game.Location }

func (o *fakeObject) ID() int                 { return 1 }
func (o *fakeObject) Location() game.Location { return o.location }
func (o *fakeObject) Type() int               { return 10 }
func (o *fakeObject) Face() int               { return 0 }

func TestRouteToHelmAndLeaveForOtherLoc(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("router")
	boat := boardOwnBoat(t, s, core, p, "sloop", "the_pandemonium")
	row, _ := s.boatType("sloop")
	var helmTile game.Location
	for _, loc := range s.deckLocRows(boat) {
		if loc.Helm {
			helmTile = game.Location{X: boat.DeckBaseX() + loc.X, Y: boat.DeckBaseY() + loc.Y, Z: loc.Level}
			break
		}
	}
	event := &plugins.ObjectRouteEvent{
		Player: p, Object: &fakeObject{location: helmTile},
		Definition: &fakeObjectDef{name: "Helm", interactions: []string{"Navigate"}},
		ClickType:  1, SourceLocation: p.Location(),
	}
	s.routeToHelm(event)
	want := game.Location{X: helmTile.X + row.HelmStand.X, Y: helmTile.Y + row.HelmStand.Y, Z: helmTile.Z}
	if event.Destination == nil || *event.Destination != want {
		t.Fatalf("destination = %v, want %v", event.Destination, want)
	}
	// At the helm, clicking another loc leaves it; the
	// helm itself doesn't.
	s.takeHelm(p, boat, nil)
	other := &plugins.ObjectRouteEvent{
		Player: p, Object: &fakeObject{location: helmTile},
		Definition: &fakeObjectDef{name: "Salvaging hook", interactions: []string{"Deploy"}},
		ClickType:  1, SourceLocation: p.Location(),
	}
	s.leaveHelmForOtherLoc(other)
	if boat.HelmPlayerID != nil {
		t.Fatal("clicking another loc did not leave the helm")
	}
	s.takeHelm(p, boat, nil)
	s.leaveHelmForOtherLoc(event)
	if boat.HelmPlayerID == nil {
		t.Fatal("clicking the helm left the helm")
	}
}
