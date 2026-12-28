package thieving

import (
	"math"
	"math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// HamTrapdoor (HamTrapdoor.Thieving.js, 120 lines): the H.A.M.
// hideout entrance trapdoor at (3166, 3252, 0).
//
// Phase 75: Climb-down is the captured loc-teleports entry
// (ham_multi_trapdoor, tick 0, sound 91, to 3149,9652,0): the
// sound plays on the click tick, the move lands a tick later
// (LocTeleports.travel moveTick), loc-teleports:arrived
// fires, and the arrived listener resets the open varbit
// (HamTrapdoor.Thieving.js arrived).

const (
	// hamTrapdoorID is the trapdoor object id (HAM_TRAPDOOR_ID).
	hamTrapdoorID = 5492
	// hamTrapdoorX/Y/Z is the entrance tile (isEntrance).
	hamTrapdoorX, hamTrapdoorY, hamTrapdoorZ = 3166, 3252, 0
	// hamOpenVarbit is the open varbit (OPEN_VARBIT).
	hamOpenVarbit = 235
	// hamPickAnimation / hamOpenAnimation are the pick / open
	// animations (PICK_ANIMATION / OPEN_ANIMATION).
	hamPickAnimation = 537
	hamOpenAnimation = 536
	// hamPickSound / hamFailureSound / hamSuccessSound are the
	// pick / failure / success sounds (PICK_SOUND /
	// FAILURE_SOUND / SUCCESS_SOUND).
	hamPickSound    = 2402
	hamFailureSound = 2581
	hamSuccessSound = 52
	// hamAttemptMessage is the attempt spam line
	// (ATTEMPT_MESSAGE).
	hamAttemptMessage = "You attempt to pick the lock on the trap door."
	// hamNumbMessage is the failure line (NUMB_MESSAGE).
	hamNumbMessage = "You fail to pick the lock - your fingers get numb from fumbling with the lock."
	// hamAttemptTicks is the ticks a pick-lock attempt takes
	// (ATTEMPT_TICKS).
	hamAttemptTicks = 9
)

// hamAttempts is the running pick-lock attempt per player
// (attempts, HamTrapdoor.Thieving.js).
type hamAttempt struct {
	task    *game.Task
	elapsed int
	origin  game.Location
	area    *game.PrivateArea
}

// hamSuccessChance is the entrance chart (successChance,
// HamTrapdoor.Thieving.js:25-29): 10/250 bare-handed, 60/254
// with a lockpick or hair clip; no repeated-failure scaling.
func hamSuccessChance(level int, lockpick bool) float64 {
	low, high := 10, 250
	if lockpick {
		low, high = 60, 254
	}
	value := math.Floor(float64(low*(99-level))/98 + float64(high*(level-1))/98 + 0.5)
	return math.Max(0, math.Min(1, (value+1)/256))
}

// hamFumbled drains a Thieving level on a failure (fumbled,
// HamTrapdoor.Thieving.js:37-45): the numb line, Thieving -1
// (floor 1), and the skill frame update.
func hamFumbled(player *game.Player) {
	if player == nil || player.Skills() == nil {
		return
	}
	spam(player, hamNumbMessage)
	level := player.Skills().CurrentLevel(game.SkillThieving) - 1
	if level < 1 {
		level = 1
	}
	player.Skills().SetCurrentLevels(game.SkillThieving, level)
	player.Skills().UpdateSkill(game.SkillThieving)
}

// hamPickLock starts a pick-lock attempt (pickLock,
// HamTrapdoor.Thieving.js:47-96): one attempt per player,
// Thieving 1 to go on, a 9-tick loop keyed to the player.
// Tick 1 plays the pick animation + sound (the sound also
// plays at the click); tick 9 rolls the chart — success opens
// the trapdoor (+3.8 XP), failure pays 0.5 XP (which
// truncates to 0 in Go, the Herblore gap 38 class), numbs a
// level, and restarts the loop from tick 0.
func (s *shared) hamPickLock(player *game.Player) {
	if player == nil || s == nil {
		return
	}
	if _, running := s.hamAttempts[player]; running || thievingLevel(player) < 1 {
		return
	}
	origin := player.Location()
	attempt := &hamAttempt{origin: origin, area: player.PrivateArea()}
	// The task's OnStop hook does NOT run on a done=true
	// finish (task.go), so the attempt entry is deleted
	// explicitly on every true return, as the TS stop() does.
	finish := func() bool {
		if s.hamAttempts[player] == attempt {
			delete(s.hamAttempts, player)
		}
		return true
	}
	task := game.NewTask(1, func(cycle int64) bool {
		if player == nil || !player.IsRegistered() || hitpoints(player) <= 0 ||
			player.Location() != origin || player.PrivateArea() != attempt.area ||
			player.MovementQueue().IsMovementBlocked() ||
			s.getVarbit(player, hamOpenVarbit) == 1 || thievingLevel(player) < 1 {
			return finish()
		}
		attempt.elapsed++
		if attempt.elapsed == 1 {
			animate(player, hamPickAnimation, 0)
			sound(player, hamPickSound)
		}
		if attempt.elapsed < hamAttemptTicks {
			return false
		}
		lockpick := player.Inventory().Contains(s.tables.LockpickID) || player.Inventory().Contains(s.tables.HairClipID)
		if rand.Float64() < hamSuccessChance(thievingLevel(player), lockpick) {
			spam(player, "You pick the lock on the trapdoor.")
			s.setVarbit(player, hamOpenVarbit, 1)
			animate(player, hamOpenAnimation, 0)
			sound(player, hamSuccessSound)
			grantXp(player, 38, 1)
			return finish()
		}
		sound(player, hamFailureSound)
		grantXp(player, 5, 1)
		hamFumbled(player)
		attempt.elapsed = 0
		spam(player, hamAttemptMessage)
		return false
	})
	task.Key = player.Index
	task.OnStop = func() {
		if s.hamAttempts[player] == attempt {
			delete(s.hamAttempts, player)
		}
	}
	attempt.task = task
	s.hamAttempts[player] = attempt
	spam(player, hamAttemptMessage)
	sound(player, hamPickSound)
	s.schedule(task)
}

// hamTrapdoor is the before-interaction handler (useTrapdoor,
// HamTrapdoor.Thieving.js:98-112): the entrance only, in the
// main world, clicks 1/2/5. An open trapdoor's click 1 falls
// through unclaimed (the Climb-down transport does not exist
// in Go). Click 1 on a locked door refuses; click 2 on an
// open door closes it; click 5 on a locked door pick-locks it.
func (s *shared) hamTrapdoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return
	}
	loc := event.Location
	if event.ObjectID != hamTrapdoorID || loc.X != hamTrapdoorX || loc.Y != hamTrapdoorY || loc.Z != hamTrapdoorZ {
		return
	}
	player := event.Player
	if player.PrivateArea() != nil {
		return
	}
	switch event.ClickType {
	case 1, 2, 5:
	default:
		return
	}
	opened := s.getVarbit(player, hamOpenVarbit) == 1
	// The open variant's option 1 is Climb-down: the captured
	// loc-teleports transport (Phase 75).
	if opened && event.ClickType == 1 && !player.MovementQueue().IsMovementBlocked() {
		event.Handled = true
		s.hamClimbDown(player)
		return
	}
	event.Handled = true
	if player.MovementQueue().IsMovementBlocked() {
		return
	}
	switch event.ClickType {
	case 1:
		message(player, "This trapdoor is locked.")
	case 2:
		if opened {
			s.setVarbit(player, hamOpenVarbit, 0)
		}
	case 5:
		if !opened {
			s.hamPickLock(player)
		}
	}
}

// hamCancel stops a player's pick-lock attempt on world input
// (cancel, HamTrapdoor.Thieving.js:120-122).
func (s *shared) hamCancel(payload any) {
	event, ok := payload.(*plugins.WorldInputEvent)
	if !ok || event == nil || event.Player == nil || s == nil {
		return
	}
	if attempt, running := s.hamAttempts[event.Player]; running && attempt.task != nil {
		attempt.task.Stop()
	}
}

// hamClimbSound is the loc-teleports entry's sound.
const hamClimbSound = 91

// hamClimbDown travels to the hideout (3149, 9652, 0): sound
// now, move next tick with movement blocked, then
// loc-teleports:arrived (LocTeleports.travel/runSteps).
func (s *shared) hamClimbDown(player *game.Player) {
	sound(player, hamClimbSound)
	start := player.Location()
	area := player.PrivateArea()
	player.MovementQueue().SetBlockMovement(true)
	player.MovementQueue().Reset(true)
	unblocked := false
	unblock := func() {
		if !unblocked {
			unblocked = true
			player.MovementQueue().SetBlockMovement(false)
		}
	}
	task := game.NewTask(1, func(cycle int64) bool {
		if !player.IsRegistered() || hitpoints(player) <= 0 ||
			player.Location() != start || player.PrivateArea() != area {
			unblock()
			return true
		}
		landing := game.Location{X: 3149, Y: 9652, Z: 0}
		game.MovePlayerTo(player, landing)
		unblock()
		if player.Location() == landing {
			s.emit("loc-teleports:arrived", map[string]any{
				"player":   player,
				"objectId": hamTrapdoorID,
				"location": game.Location{X: hamTrapdoorX, Y: hamTrapdoorY, Z: hamTrapdoorZ},
			})
		}
		return true
	})
	task.Key = player.Index
	task.OnStop = unblock
	s.schedule(task)
}

// hamArrived resets the open varbit on arrival in the hideout
// (HamTrapdoor.Thieving.js arrived).
func (s *shared) hamArrived(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := m["player"].(*game.Player)
	objectID, _ := m["objectId"].(int)
	if player == nil || objectID != hamTrapdoorID {
		return
	}
	s.setVarbit(player, hamOpenVarbit, 0)
}
