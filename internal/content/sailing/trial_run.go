// A Barracuda Trial run, as live (Run.BarracudaTrials.js):
//
//	start (rank chosen at tick T): T fade out; T+1 the
//	timer varps, the rank, the lost supplies, the master's
//	form, "Test Your Sails" unlocked (the first time, its
//	line before the others), "You prepare to begin the
//	X..." and "The timer will start as soon as your boat
//	begins to move.", the boat teleported to the start and
//	stopped, the hint arrow, the track, fade in and the
//	first HUD update; T+2 the HUD (931) and its reset
//	button. The boat waits moored (move mode 4); the timer
//	starts on the tick the player sets the sails.
//	every tick: the HUD (script 8605), lost supplies, the
//	trial's own goings-on, out of bounds.
//	completion (all objectives and crates, last one at F):
//	F+2 the HUD closes and the screen fades; F+3 the boat
//	moored, the count, the rank's first time, the best
//	time, the completion messages, the first rank's bonus
//	XP and reward, then the boat back at the start,
//	stopped. The trial's XP is paid whatever the time; the
//	rank only within its limit.
//	An exit: the HUD closes and the screen fades a tick
//	after the answer, and the next tick the variables
//	clear, the area's track plays and the screen fades
//	back in.
//	reset button: op1 a menu (restart, exit, stay), op2 an
//	instant restart, op3 an exit menu.
//
// Ours (not captured): out of bounds for 17 ticks (10
// seconds) ends the run as an exit would.
//
// The rank selection (932) is Selection.BarracudaTrials.js.
package sailing

import (
	"encoding/binary"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Run constants (Run.BarracudaTrials.js).
const (
	trialHUDGroup       = 931
	trialHUDReset       = 7
	trialOverlayHUD     = (161 << 16) | 8
	trialScriptHUD      = 8605
	trialFadeCycles     = 15
	trialSongTrials     = 835
	trialSoundUnmoor    = 10837
	trialHintSlot       = 6
	trialOutOfBoundsMax = 17
)

// trialSoundComplete is SOUND_COMPLETE (Run).
var trialSoundComplete = []int{10833, 2655}

// Selection constants (Selection.BarracudaTrials.js).
const (
	trialSelectionGroup       = 932
	trialSelectionClick       = 6
	trialSelectionRewardClick = 7
	trialMainModal            = (161 << 16) | 16
	trialScriptMainModalOpen  = 2524
	trialScriptExamineItem    = 6003
	trialIfEventOp1           = 1 << 1
)

// trialExamineLayout is examine_item's layout per reward
// slot (Selection EXAMINE_LAYOUT).
var trialExamineLayout = map[int][3]int{1: {30, 18, 12}, 2: {30, 18, 12}, 3: {100, 300, 200}}

// trialRun is one run in progress (Run freshRun).
type trialRun struct {
	trial       *TrialRow
	rank        int
	rankData    trialRank
	generated   int
	timerStart  int
	timing      bool
	started     bool
	crates      int
	remaining   map[int]bool
	finishing   bool
	outOfBounds int
	hudAt       int
	boat        *game.Boat
	// The trial's own mechanics' state (Run run.state).
	tempor  *temporState
	jubbly  *jubblyState
	gwenith *gwenithState
}

// trialMechanic is each trial's own mechanics (Tempor/
// Jubbly/Gwenith units), by trial key (Run mechanics).
type trialMechanic struct {
	start     func(s *shared, p *game.Player, run *trialRun)
	tick      func(s *shared, p *game.Player, run *trialRun, boat *game.Boat)
	hud       func(s *shared, p *game.Player, run *trialRun) (first, second, flag int, text string)
	done      func(s *shared, p *game.Player, run *trialRun) bool
	end       func(s *shared, p *game.Player, run *trialRun, packets bool)
	runTimers func(s *shared, run *trialRun)
}

// trialMechanics is the mechanics registry (Run
// registerMechanic), filled in trial_courses.go.
var trialMechanics = map[string]*trialMechanic{}

func (s *shared) trialMechanicOf(run *trialRun) *trialMechanic {
	if run == nil {
		return nil
	}
	return trialMechanics[run.trial.Key]
}

// trialFade is a run's fade: the minimap stays shown, and
// the HP bar overlay hides with each fade (Run trialFade).
func (s *shared) trialFade(p *game.Player, out bool) {
	s.fade(p, out, trialFadeCycles, false)
	s.emitEvent("boss-hud:reset", map[string]any{"player": p})
}

// trialHintPacket encodes a hint arrow (encodeHintArrow,
// ClientProtocol.ts:2228-2236): type, a, b, c, d. The Go
// protocol package has the opcode but no encoder yet.
func trialHintPacket(typ, a, b, c, d int) []byte {
	payload := make([]byte, 7)
	payload[0] = byte(typ & 0xff)
	binary.BigEndian.PutUint16(payload[1:3], uint16(a&0xffff))
	binary.BigEndian.PutUint16(payload[3:5], uint16(b&0xffff))
	payload[5] = byte(c & 0xff)
	payload[6] = byte(d & 0xff)
	packet, err := protocol.EncodePacket(protocol.ServerHintArrow, payload)
	if err != nil {
		return nil
	}
	return packet
}

func trialSendPacket(p *game.Player, packet []byte) {
	if p == nil || packet == nil {
		return
	}
	if w, ok := p.Session.(packetSender); ok {
		w.SendPacket(packet)
	}
}

// trialSendWorldEntityHint is sendWorldEntityHint
// (PacketSender.ts:759-763): type 4.
func trialSendWorldEntityHint(p *game.Player, entityIndex, height int) {
	trialSendPacket(p, trialHintPacket(4, entityIndex, 0, height, 0))
}

// trialSendPositionalHint is sendPositionalHint
// (PacketSender.ts:723-741): type 2, the position packed
// into d.
func trialSendPositionalHint(p *game.Player, x, y, tilePosition, height, plane int) {
	if tilePosition < 2 || tilePosition > 6 {
		tilePosition = 2
	}
	trialSendPacket(p, trialHintPacket(2, x, y, height, ((tilePosition&0x07)<<2)|(plane&0x03)))
}

// trialClearHintArrow is clearHintArrow
// (PacketSender.ts:765-768): type 0.
func trialClearHintArrow(p *game.Player) {
	trialSendPacket(p, trialHintPacket(0, 0, 0, 0, 0))
}

// trialSendSong is sendSong (PacketSender.ts:270-278): the
// play-song packet and the "audio:play-song" event. The Go
// session has no exported SendSong, so the packet goes
// through the packet sender (the session's music state is
// not updated — a degradation the coordinator can close by
// exporting a session song sender).
func (s *shared) trialSendSong(p *game.Player, trackID int) {
	trialSendPacket(p, protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	s.emitEvent("audio:play-song", map[string]any{"player": p, "trackId": trackID})
}

// trialAreaSong re-sends the area's own track after "Test
// Your Sails" (Run areaSong). The Go session owns area
// tracks (SetMusicAreaTrackSource) and exposes no content
// accessor, so this degrades to nothing: the session
// resumes area music when the trial track ends. Recorded
// as a degradation for gap 45.
func (s *shared) trialAreaSong(p *game.Player) {}

// trialSendHint puts the trial's arrow over its boat (the
// rum or toad boat), or none (the Gwenith Glide, or with
// All Settings' "Barracuda trials hint arrow" off) (Run
// sendHint).
func (s *shared) trialSendHint(p *game.Player, run *trialRun) {
	hint := run.trial.Hint
	if hint.Ship == "" {
		return
	}
	index, ok := s.trialShipEntityIndex(hint.Ship)
	if !ok {
		return
	}
	if s.getTrialVarbit(p, "sailing_barracuda_trials_hintarrow_disabled") == 1 {
		return
	}
	s.sendTrialVarbit(p, "current_hint_arrow", trialHintSlot)
	trialSendWorldEntityHint(p, index, hint.Height)
}

// trialClearHint takes the trial's arrow down (Run
// clearHint).
func (s *shared) trialClearHint(p *game.Player) {
	s.sendTrialVarbit(p, "current_hint_arrow", 0)
	trialClearHintArrow(p)
}

// trialSendStart sends the run's state variables at the
// start (or a restart) (Run sendStart).
func (s *shared) trialSendStart(p *game.Player, run *trialRun) {
	s.sendTrialVarp(p, "sailing_bt_time_generated", run.generated)
	s.sendTrialVarbit(p, "sailing_bt_in_trial", run.rank+1)
	for k := 0; k < run.rankData.supplies; k++ {
		s.sendTrialVarbit(p, trialObjectiveVarbit(k), 1)
	}
	s.sendTrialOwnVarbit(p, run.trial, "master_state", 2)
	s.trialUpdateProgress(p, run.trial, func(saved *trialProgress) { saved.previous = run.rank + 1 })
	s.sendTrialOwnVarbit(p, run.trial, "previous_attempt", run.rank+1)
}

// trialObjectiveVarbit is sailing_bt_objective<k>.
func trialObjectiveVarbit(k int) string {
	return "sailing_bt_objective" + strconv.Itoa(k)
}

// trialMoor moors the boat for the run (move mode 4): the
// sails come down with their sound and the sail button off
// only if they were up (Run moor, over Helm's
// setSailMode "stop").
func (s *shared) trialMoor(p *game.Player, boat *game.Boat) {
	if boat.MoveMode != game.BoatMoveModeStopped {
		s.setSailMode(p, boat, "stop")
	}
	sendVarbit(p, varbitSidepanelBoatMoveMode, moveMoored)
}

// trialPlaceBoat teleports the boat to the trial's start,
// moored and stopped (Run placeBoat).
func (s *shared) trialPlaceBoat(p *game.Player, run *trialRun) {
	boat := s.trialOwnBoat(p)
	if boat == nil {
		return
	}
	run.boat = boat
	s.trialMoor(p, boat)
	// The catcher's motes go at the start (rsprox 907 11701).
	s.emptyWindMotes(p)
	if manager := s.boatManager(); manager != nil {
		angle := run.trial.Start.Angle
		manager.Teleport(boat, game.BoatTeleportTarget{FineX: run.trial.Start.FineX, FineY: run.trial.Start.FineY, Angle: &angle})
	}
	// Moored at the start: the way it had under full sail is
	// lost, or it drifts before the timer starts.
	boat.Velocity = 0
	trialClearSpeed(boat)
}

// trialStopBoat stops the boat on the click (Start-trial,
// Start-previous-rank and the scoreboards) (Run stopBoat).
func (s *shared) trialStopBoat(p *game.Player) {
	boat := s.trialOwnBoat(p)
	if boat == nil {
		return
	}
	if boat.MoveMode != game.BoatMoveModeStopped {
		s.setSailMode(p, boat, "stop")
	} else {
		sendVarbit(p, varbitSidepanelBoatMoveMode, moveStopped)
	}
}

// trialFreshRun is Run freshRun.
func (s *shared) trialFreshRun(trial *TrialRow, rank int) *trialRun {
	return &trialRun{
		trial:     trial,
		rank:      rank,
		rankData:  s.trialRanksOf(trial)[rank],
		generated: s.trialClock(),
		remaining: map[int]bool{},
		hudAt:     -1,
	}
}

// trialStart starts a run at a rank (0 unranked to 3
// Marlin): fades, places the boat, opens the HUD (Run
// start).
func (s *shared) trialStart(p *game.Player, trial *TrialRow, rank int, restart bool) *trialRun {
	run := s.trialFreshRun(trial, rank)
	for k := 0; k < run.rankData.supplies; k++ {
		run.remaining[k] = true
	}
	s.trialState.runs[p] = run
	sendInterfaceRemoval(p)
	s.trialFade(p, true)
	s.later(p, 1, func() {
		if s.trialState.runs[p] != run {
			return
		}
		run.generated = s.trialClock()
		s.trialSendStart(p, run)
		s.emitEvent("music:unlock-track", map[string]any{"player": p, "trackId": trialSongTrials})
		if restart {
			p.SendMessage("You reset your progress in the " + trialBlue(trial.Name) + ".")
		} else {
			p.SendMessage("You prepare to begin the " + trialBlue(trial.Name) + "...")
			p.SendMessage("The timer will start as soon as your boat begins to move.")
		}
		s.trialPlaceBoat(p, run)
		if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.start != nil {
			mechanic.start(s, p, run)
		}
		s.trialSendHint(p, run)
		s.trialSendSong(p, trialSongTrials)
		s.trialFade(p, false)
		run.started = true
		s.trialSendHud(p, run)
	})
	s.later(p, 2, func() {
		if s.trialState.runs[p] != run {
			return
		}
		closeSubInterface(p, overlayAtmosphereUID)
		s.trialOpenHud(p)
	})
	return run
}

// trialStartTimer starts the timer on the tick the player
// gets the boat moving (Run startTimer).
func (s *shared) trialStartTimer(p *game.Player, run *trialRun, boat *game.Boat) {
	if run.timing || !run.started || boat.MoveMode == game.BoatMoveModeStopped {
		return
	}
	run.timing = true
	run.timerStart = s.trialClock()
	s.sendTrialVarp(p, "sailing_bt_time_start", run.timerStart)
}

// trialSendHud runs script 8605 with the run's progress
// (Run sendHud).
func (s *shared) trialSendHud(p *game.Player, run *trialRun) {
	if !run.started || run.hudAt == s.trialClock() {
		return
	}
	run.hudAt = s.trialClock()
	first, second, flag, text := 0, 0, 0, ""
	if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.hud != nil {
		first, second, flag, text = mechanic.hud(s, p, run)
	}
	sendClientScript(p, trialScriptHUD,
		game.ClientScriptInt(run.trial.DBRow),
		game.ClientScriptInt(first),
		game.ClientScriptInt(second),
		game.ClientScriptInt(run.crates),
		game.ClientScriptInt(flag),
		game.ClientScriptInt(run.rank),
		game.ClientScriptInt(run.rankData.limitTicks),
		game.ClientScriptInt(run.rankData.objectives),
		game.ClientScriptInt(run.rankData.supplies),
		game.ClientScriptString(text),
		game.ClientScriptInt(s.trialClock()),
	)
}

// trialClear clears the run's variables and HUD: on
// completion, an exit, leaving the boat or logging out
// (Run clear).
func (s *shared) trialClear(p *game.Player, run *trialRun, packets bool) {
	if s.trialState.runs[p] == run {
		delete(s.trialState.runs, p)
	}
	if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.end != nil {
		mechanic.end(s, p, run, packets)
	}
	if boat := s.trialOwnBoat(p); boat != nil {
		trialClearSpeed(boat)
	}
	if !packets {
		return
	}
	s.sendTrialVarp(p, "sailing_bt_time_start", 0)
	s.sendTrialVarp(p, "sailing_bt_time_generated", 0)
	s.sendTrialVarbit(p, "sailing_bt_in_trial", 0)
	for k := 0; k < run.rankData.supplies; k++ {
		s.sendTrialVarbit(p, trialObjectiveVarbit(k), 0)
	}
	s.sendTrialOwnVarbit(p, run.trial, "master_state", s.trialMasterState(p, run.trial))
	s.trialClearHint(p)
	s.trialCloseHud(p)
}

// trialOpenHud opens the HUD (931) and its reset button
// (Run openHud).
func (s *shared) trialOpenHud(p *game.Player) {
	sendSubInterface(p, trialOverlayHUD, trialHUDGroup, 1)
	sendInterfaceFlags(p, (trialHUDGroup<<16)|trialHUDReset, 0, 1, (1<<1)|(1<<2)|(1<<3))
}

// trialCloseHud closes the HUD (Run closeHud).
func (s *shared) trialCloseHud(p *game.Player) {
	closeSubInterface(p, trialOverlayHUD)
}

// trialExit leaves the trial where the boat is (Run exit).
func (s *shared) trialExit(p *game.Player, run *trialRun, text string) {
	run.finishing = true
	s.later(p, 1, func() {
		if s.trialState.runs[p] != run {
			return
		}
		s.trialCloseHud(p)
		s.trialFade(p, true)
	})
	s.later(p, 2, func() {
		if s.trialState.runs[p] != run {
			return
		}
		s.trialClear(p, run, true)
		if text != "" {
			p.SendMessage(text)
		}
		s.trialSendSong(p, trialSongTrials)
		s.trialAreaSong(p)
		s.trialFade(p, false)
	})
	s.later(p, 4, func() { closeSubInterface(p, overlayAtmosphereUID) })
}

// trialRestart is an instant restart from the start (Run
// restart).
func (s *shared) trialRestart(p *game.Player, run *trialRun) {
	s.trialClear(p, run, true)
	s.trialStart(p, run.trial, run.rank, true)
}

// trialFinish: the objectives are done; the HUD closes 2
// ticks later, the completion comes on the 3rd (Run
// finish).
func (s *shared) trialFinish(p *game.Player, run *trialRun) {
	if run.finishing {
		return
	}
	run.finishing = true
	s.later(p, 2, func() {
		if s.trialState.runs[p] != run {
			return
		}
		s.trialCloseHud(p)
		s.trialFade(p, true)
	})
	s.later(p, 3, func() {
		if s.trialState.runs[p] != run {
			return
		}
		s.trialComplete(p, run, s.trialClock()-run.timerStart)
	})
}

// trialComplete pays out a finished run (Run complete).
func (s *shared) trialComplete(p *game.Player, run *trialRun, ticks int) {
	trial, rank, rankData := run.trial, run.rank, run.rankData
	achieved := rank > 0 && ticks <= rankData.limitTicks
	before := s.trialProgressOf(p, trial)
	firstTime := achieved && !before.firsts[rank-1]
	best := achieved && (before.pbs[rank-1] == 0 || ticks < before.pbs[rank-1])
	saved := s.trialUpdateProgress(p, trial, func(next *trialProgress) {
		next.count++
		if firstTime {
			next.firsts[rank-1] = true
		}
		if best {
			next.pbs[rank-1] = ticks
		}
	})
	s.sendTrialVarp(p, "sailing_bt_trial_"+trial.Key+"_completed", saved.count)
	if firstTime {
		s.sendTrialOwnVarbit(p, trial, trialRankKeys[rank]+"_first", 1)
	}
	if best {
		s.sendTrialOwnVarbit(p, trial, "pb_"+trialRankKeys[rank], ticks)
	}
	if achieved {
		p.SendMessage("You have completed the " + trialBlue(trial.Name) + " and achieved the " + trialBlue(rankData.name+" rank") + ".")
	} else {
		p.SendMessage("You have completed the " + trialBlue(trial.Name) + ".")
	}
	bestText := ""
	if best {
		bestText = " (new personal best)"
	}
	p.SendMessage("Time: " + trialBlue(trialFormatTicks(ticks)) + bestText + ".")
	p.SendMessage("Your " + trial.Name + " completion count is: " + trialBlue(trialGroupCount(saved.count)))
	xp := rankData.xp
	if firstTime {
		xp += rankData.bonusXP
		p.SendMessage("You receive an additional " + trialBlue(trialGroupFloat(rankData.bonusXP)+" XP") + " for reaching a new Barracuda rank!")
	}
	if firstTime && rankData.reward > 0 {
		s.emitEvent("collection-log:obtain", map[string]any{"player": p, "itemId": rankData.reward})
		name := s.trialItemName(rankData.reward)
		if name == "" {
			name = "a reward"
		}
		p.SendMessage("You receive a reward for reaching a new Barracuda rank: " + trialBlue(name) + "!")
		// Ours: with no room it waits with the master ("Do I
		// have any rewards to claim?").
		if p.Inventory() != nil && p.Inventory().GetFreeSlots() > 0 {
			p.Inventory().AddItem(game.NewItem(rankData.reward, 1))
		}
	}
	s.emitEvent("barracuda-trials:completed", map[string]any{"player": p, "trial": trial, "rank": rank, "ticks": ticks, "achieved": achieved})
	s.trialClear(p, run, true)
	if boat := s.trialOwnBoat(p); boat != nil {
		boat.MoveMode = game.BoatMoveModeStopped
		sendVarbit(p, varbitSidepanelBoatMoveMode, moveMoored)
		sendVarbit(p, varbitSidepanelSailToggled, 0)
		if manager := s.boatManager(); manager != nil {
			manager.Teleport(boat, game.BoatTeleportTarget{FineX: trial.Start.FineX, FineY: trial.Start.FineY})
		}
		boat.Velocity = 0
	}
	for _, sound := range trialSoundComplete {
		playSound(p, sound, 0)
	}
	s.trialSendSong(p, trialSongTrials)
	s.trialAreaSong(p)
	s.trialFade(p, false)
	grantSailingXP(p, xp)
	s.later(p, 1, func() {
		if _, running := s.trialState.runs[p]; running {
			return
		}
		sendVarbit(p, varbitSidepanelBoatMoveMode, moveStopped)
		playSound(p, trialSoundUnmoor, 0)
		closeSubInterface(p, overlayAtmosphereUID)
	})
}

// trialTickRuns is one tick of every run: supplies, the
// trial's own tick, bounds, completion, the HUD (Run
// tickRuns).
func (s *shared) trialTickRuns() {
	for p, run := range s.trialState.runs {
		if !p.IsRegistered() || s.trialOwnBoat(p) == nil {
			s.trialClear(p, run, p.IsRegistered())
			continue
		}
		if run.finishing {
			s.trialRunTimers(run)
			s.trialSendHud(p, run)
			continue
		}
		boat := s.trialOwnBoat(p)
		s.trialStartTimer(p, run, boat)
		if run.timing {
			s.trialCollectSupplies(p, run, boat)
			if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.tick != nil {
				mechanic.tick(s, p, run, boat)
			}
			if !s.trialCheckBounds(p, run, boat) {
				continue
			}
		}
		if s.trialState.runs[p] != run {
			continue
		}
		if len(run.remaining) == 0 {
			if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.done != nil && mechanic.done(s, p, run) {
				s.trialFinish(p, run)
			}
		}
		s.trialSendHud(p, run)
	}
}

// trialRunTimers fires a finishing run's mechanic timers
// (Run runTimers).
func (s *shared) trialRunTimers(run *trialRun) {
	if mechanic := s.trialMechanicOf(run); mechanic != nil && mechanic.runTimers != nil {
		mechanic.runTimers(s, run)
	}
}

// trialCheckBounds: out of bounds, the warning once, and
// ours: back within 10 seconds or the run ends (Run
// checkBounds).
func (s *shared) trialCheckBounds(p *game.Player, run *trialRun, boat *game.Boat) bool {
	if trialInBounds(run.trial, boat.TileX(), boat.TileY()) {
		run.outOfBounds = 0
		return true
	}
	run.outOfBounds++
	if run.outOfBounds == 1 {
		p.SendMessage("<col=ff3045>You are out of bounds for the " + run.trial.Name + ". Return within 10 seconds or your progress will be lost.")
		s.trialSendSong(p, trialSongTrials)
	}
	if run.outOfBounds < trialOutOfBoundsMax {
		return true
	}
	s.trialExit(p, run, "<col=ff3045>You didn't return in time, so your progress in the "+run.trial.Name+" has been lost.")
	return false
}

// trialResetTitle/trialExitTitle are RESET_TITLE and
// EXIT_TITLE (Run).
const (
	trialResetTitle = "Restart this Barracuda Trial? Your progress will be lost."
	trialExitTitle  = "Exit this Barracuda Trial? Your progress will be lost."
)

// trialHudClick is the HUD reset button (Run clickHud).
func (s *shared) trialHudClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !event.HasGroupID || event.GroupID != trialHUDGroup || !event.HasChildID || event.ChildID != trialHUDReset {
		return
	}
	p := event.Player
	run := s.trialState.runs[p]
	event.Handled = true
	if run == nil || run.finishing {
		return
	}
	op := event.Action
	if op == 2 {
		s.trialRestart(p, run)
		return
	}
	if op == 3 {
		s.api.SendMultiChatboxPrompt(p, trialExitTitle,
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				if s.trialState.runs[p] == run {
					s.trialExit(p, run, "")
				}
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {}),
		)
		return
	}
	s.api.SendMultiChatboxPrompt(p, trialResetTitle,
		"Yes, restart the trial.", plugins.PromptCallback(func(*game.Player, int, string) {
			if s.trialState.runs[p] == run {
				s.trialRestart(p, run)
			}
		}),
		"No, exit the trial instead.", plugins.PromptCallback(func(*game.Player, int, string) {
			if s.trialState.runs[p] == run {
				s.trialExit(p, run, "")
			}
		}),
		"No, remain in the trial.", plugins.PromptCallback(func(*game.Player, int, string) {}),
	)
}

// trialOnLogin sends the trial progress at login (Run
// onLogin).
func (s *shared) trialOnLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.trialSendProgress(event.Player)
}

// trialRunOnLogout clears a run at logout (Run onLogout).
func (s *shared) trialRunOnLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if run := s.trialState.runs[event.Player]; run != nil {
		s.trialClear(event.Player, run, false)
	}
}

// trialRunOnLeft clears a run when the player leaves the
// boat (Run onLeft, sailing:left).
func (s *shared) trialRunOnLeft(payload any) {
	p := trialEventPlayer(payload)
	if p == nil {
		return
	}
	run := s.trialState.runs[p]
	if run == nil {
		return
	}
	s.trialClear(p, run, true)
	// A tick on, from wherever they ended up (a sunk boat's
	// player is back at the dock).
	s.later(p, 1, func() { s.trialAreaSong(p) })
}

// trialEventPlayer reads the player of a custom-event
// payload in the package's map form.
func trialEventPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		p, _ := m["player"].(*game.Player)
		return p
	}
	return nil
}

// ---------------------------------------------------------------------------
// The rank selection (932) — Selection.BarracudaTrials.js
// ---------------------------------------------------------------------------

// trialOpenSelection opens the rank selection (Selection
// openSelection).
func (s *shared) trialOpenSelection(p *game.Player, trial *TrialRow) {
	s.sendTrialVarp(p, "sailing_bt_trial_data_if", trial.DBRow)
	sendClientScript(p, trialScriptMainModalOpen, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	p.SetInterfaceId(trialSelectionGroup)
	sendSubInterface(p, trialMainModal, trialSelectionGroup, 0)
	sendInterfaceFlags(p, (trialSelectionGroup<<16)|trialSelectionClick, 0, 3, trialIfEventOp1)
	sendInterfaceFlags(p, (trialSelectionGroup<<16)|trialSelectionRewardClick, 1, 3, trialIfEventOp1)
	s.trialState.selectionOpen[p] = trial
}

// trialExamineReward shows a reward's examine (Selection
// examineReward).
func (s *shared) trialExamineReward(p *game.Player, trial *TrialRow, slot int) {
	ranks := s.trialRanksOf(trial)
	if slot < 0 || slot >= len(ranks) {
		return
	}
	reward := ranks[slot].reward
	if reward <= 0 {
		return
	}
	examine := ""
	if s.ready() && s.tables.defs != nil {
		if item := s.tables.defs.GetItem(reward); item != nil && item.Examine != nil {
			examine = *item.Examine
		}
	}
	layout := trialExamineLayout[slot]
	sendClientScript(p, trialScriptExamineItem,
		game.ClientScriptInt(reward),
		game.ClientScriptInt(1),
		game.ClientScriptString(examine),
		game.ClientScriptInt(0),
		game.ClientScriptInt(layout[0]),
		game.ClientScriptInt(1),
		game.ClientScriptInt(layout[1]),
		game.ClientScriptInt(layout[2]),
	)
}

// trialSelectionClick is the selection's click (Selection
// click). Ours: a rank whose previous rank hasn't been
// beaten is refused with a message.
func (s *shared) trialSelectionClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || !event.HasGroupID || event.GroupID != trialSelectionGroup {
		return
	}
	p := event.Player
	trial := s.trialState.selectionOpen[p]
	if trial == nil || p.GetInterfaceId() != trialSelectionGroup {
		return
	}
	event.Handled = true
	if event.ChildID == trialSelectionRewardClick {
		s.trialExamineReward(p, trial, event.Slot)
		return
	}
	if event.ChildID != trialSelectionClick || !event.HasSlot {
		return
	}
	rank := event.Slot
	if rank < 0 || rank > 3 {
		return
	}
	if !s.trialRankBeaten(p, trial, rank-1) {
		ranks := s.trialRanksOf(trial)
		p.SendMessage("You need to achieve the " + ranks[rank-1].name + " rank in the " + trial.Name + " before attempting the " + ranks[rank].name + " rank.")
		return
	}
	delete(s.trialState.selectionOpen, p)
	s.emitEvent("barracuda-trials:rank-chosen", map[string]any{"player": p, "trial": trial, "rank": rank})
}

// trialSelectionClosed forgets a closed selection
// (Selection closed).
func (s *shared) trialSelectionClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok || event.Player == nil {
		return
	}
	if event.InterfaceID == trialSelectionGroup {
		delete(s.trialState.selectionOpen, event.Player)
	}
}

// trialSelectionForget forgets the selection at logout
// (Selection forget).
func (s *shared) trialSelectionForget(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		delete(s.trialState.selectionOpen, event.Player)
	}
}

// trialSelectionIsOpen reports whether the selection is
// open for the player (Selection isOpen).
func (s *shared) trialSelectionIsOpen(p *game.Player) bool {
	_, ok := s.trialState.selectionOpen[p]
	return ok
}
