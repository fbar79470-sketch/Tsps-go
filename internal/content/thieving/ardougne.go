package thieving

import (
	"math"
	"math/rand/v2"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ArdougneCastleDoors (ArdougneCastleDoors.Thieving.js, 122
// lines): the two pick-lockable castle doors at (2572, 3288,
// 1) and (2572, 3305, 1), object id DOOR_283.

const (
	// ardougneRequiredLevel is the Thieving level required
	// (REQUIRED_LEVEL).
	ardougneRequiredLevel = 61
	// ardougneXP is the XP of a successful pick (THIEVING_XP,
	// 50 whole XP).
	ardougneXP = 50
	// ardougneTrapLow/High is the trap-avoid chart
	// (TRAP_LOW/TRAP_HIGH).
	ardougneTrapLow, ardougneTrapHigh = 200, 270
	// ardougneLockLow/High is the lock chart
	// (LOCK_LOW/LOCK_HIGH).
	ardougneLockLow, ardougneLockHigh = 4, 40
)

// ardougneDoors maps a door tile to its inside test (DOORS,
// ArdougneCastleDoors.Thieving.js:8-11): the 3288 door is
// inside when the player stands at y <= 3287, the 3305 door
// when y >= 3306.
var ardougneDoors = map[game.Location]func(y int) bool{
	{X: 2572, Y: 3288, Z: 1}: func(y int) bool { return y <= 3287 },
	{X: 2572, Y: 3305, Z: 1}: func(y int) bool { return y >= 3306 },
}

// ardougneChanceNumerator is the chart numerator
// (chanceNumerator, ArdougneCastleDoors.Thieving.js:13-17):
// the level capped 1..99, the result clamped 0..256.
func ardougneChanceNumerator(low, high, level int) int {
	capped := level
	if capped < 1 {
		capped = 1
	}
	if capped > 99 {
		capped = 99
	}
	numerator := 1 + int(math.Floor(float64(low*(99-capped))/98+float64(high*(capped-1))/98+0.5))
	if numerator < 0 {
		return 0
	}
	if numerator > 256 {
		return 256
	}
	return numerator
}

// ardougneRoll rolls a chart (roll,
// ArdougneCastleDoors.Thieving.js:19-21).
func ardougneRoll(low, high, level int) bool {
	return rand.IntN(256) < ardougneChanceNumerator(low, high, level)
}

// openThroughDoors emits door:open for the doors system
// (openThroughDoors, ArdougneCastleDoors.Thieving.js:40-50).
// The payload is the doors package's own DoorOpenEvent —
// its consumer type-asserts that exact type, so a local
// copy would never reach the engine (the firemaking /
// slayer cross-content import precedent). The Go shape
// carries Player / Object / Definition / Handled only;
// requestOpen derives the id, tile, and click type from
// them.
func (s *shared) openThroughDoors(event *plugins.ObjectInteractionEvent) {
	if s == nil || s.emit == nil || event == nil {
		return
	}
	s.emit("door:open", &doors.DoorOpenEvent{
		Player: event.Player, Object: event.Object,
		Definition: event.Definition,
	})
}

// ardougneTryPickLock is the pick-lock attempt (tryPickLock,
// ArdougneCastleDoors.Thieving.js:58-75): the trap roll runs
// FIRST — a failed trap deals max-HP/10 damage even when the
// level check then refuses — then the level gate, then the
// lock roll, then 50 XP and the door:open emit.
func (s *shared) ardougneTryPickLock(event *plugins.ObjectInteractionEvent) {
	player := event.Player
	level := thievingLevel(player)
	if !ardougneRoll(ardougneTrapLow, ardougneTrapHigh, level) {
		damage := 0
		if player.Skills() != nil {
			damage = player.Skills().MaxLevel(game.SkillHitpoints) / 10
		}
		message(player, "You trigger a trap and take damage.")
		player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	}
	if level < ardougneRequiredLevel {
		message(player, "You need level "+itoa(ardougneRequiredLevel)+" Thieving to pick this lock.")
		return
	}
	if !ardougneRoll(ardougneLockLow, ardougneLockHigh, level) {
		message(player, "You fail to pick the lock.")
		return
	}
	grantXp(player, ardougneXP*10, 1)
	s.openThroughDoors(event)
}

// castleDoor is the before-interaction handler
// (handleCastleDoor, ArdougneCastleDoors.Thieving.js:77-103).
// A door that is already open claims the click and does
// nothing; inside + "Open" falls through to the normal door
// system; inside otherwise emits door:open; outside + "Open"
// refuses; outside + "Pick-lock" tries the lock.
func (s *shared) castleDoor(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return
	}
	if event.ObjectID != s.tables.Door283ID {
		return
	}
	insideTest, ok := ardougneDoors[event.Location]
	if !ok {
		return
	}
	player := event.Player
	inside := insideTest(player.Location().Y)
	option := ""
	if event.HasOption {
		option = strings.ToLower(event.Option)
	} else if event.Definition != nil && event.ClickType >= 1 && event.ClickType <= len(event.Definition.Interactions()) {
		option = strings.ToLower(event.Definition.Interactions()[event.ClickType-1])
	}
	// alreadyOpen: the boundary tile past the door is
	// walkable (RegionManager.canMove, :88-89).
	boundaryY := event.Location.Y
	if event.Location.Y == 3288 {
		boundaryY--
	} else {
		boundaryY++
	}
	alreadyOpen := false
	if s.regionManager != nil {
		alreadyOpen = s.regionManager.CanMoveInArea(event.Location.X, event.Location.Y, event.Location.X, boundaryY, event.Location.Z, 1, 1, player.PrivateArea())
	}
	if alreadyOpen {
		event.Handled = true
		return
	}
	if inside && option == "open" {
		return
	}
	event.Handled = true
	if inside {
		s.openThroughDoors(event)
		return
	}
	if option == "open" {
		message(player, "The door is locked from this side. Pick-lock it to open it.")
		return
	}
	if option == "pick-lock" {
		s.ardougneTryPickLock(event)
	}
}
