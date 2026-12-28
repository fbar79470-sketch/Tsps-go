package slayer

// Keys (Keys.Slayer.js): Slayer keys.
//
// A kill that counts for a Konar task may drop a brimstone
// key, one for a Krystilia task a Larran's key. Neither is on
// any monster's own table; the chance follows the monster's
// combat level (Wiki: Brimstone key, Larran's key):
//
//   - Brimstone key: 1 in 100 + floor((100 - L)^2 / 5) below
//     level 100, 1 in 120 - floor(L / 5) from 100, capped at
//     1 in 50 from level 350.
//   - Larran's key: 1 in floor(3/10 x (80 - L)^2) + 100 up to
//     level 80, 1 in floor(-5/27 x L) + 115 up to 350, 1 in 50
//     above.
//   - Monsters with a Slayer level requirement: the chance is
//     20% higher. Larran's key: another 15% inside the
//     Wilderness Slayer Cave.
//   - A superior Slayer monster on such a task always drops
//     the key.
//
// The key lands with the kill's loot, on slayer:task-kill,
// which is only sent for kills that count: Konar's in her
// area, Krystilia's in the Wilderness.
//
// Deviation: TS places the key through the "npc-drops:place"
// custom event; no Go listener exists for that event, so the
// key is placed directly through game.Hooks.DropGroundItem
// (the same hook the death/ammo paths use). This closes
// Phase 50 gap 33(i) (keys had no placement path).

import (
	"math"

	"osrs-go-server/internal/game"
)

const (
	slayerRequirementBoost = 1.2
	slayerCaveBoost        = 1.15
)

// keySpec is one master's key.
type keySpec struct {
	objName     string // cache obj gameval name
	denominator func(level int) int
	caveBoost   bool
}

// keySpecs are the keys by master id (Keys.Slayer.js: KEYS).
var keySpecs = map[int]keySpec{
	konarID:     {objName: "konar_key", denominator: brimstoneDenominator},
	krystiliaID: {objName: "slayer_wilderness_key", denominator: larranDenominator, caveBoost: true},
}

// brimstoneDenominator is the 1-in-N brimstone key chance for
// a monster of combat level L.
func brimstoneDenominator(level int) int {
	if level >= 350 {
		return 50
	}
	if level >= 100 {
		return 120 - level/5
	}
	return 100 + (100-level)*(100-level)/5
}

// larranDenominator is the 1-in-N Larran's key chance for a
// monster of combat level L.
func larranDenominator(level int) int {
	if level > 350 {
		return 50
	}
	if level > 80 {
		return int(math.Floor((-5.0/27.0)*float64(level))) + 115
	}
	return int(math.Floor(0.3*float64((80-level)*(80-level)))) + 100
}

// inSlayerCave reports whether a location is inside the
// Wilderness Slayer Cave (Keys.Slayer.js:
// WILDERNESS_SLAYER_CAVE).
func inSlayerCave(loc game.Location) bool {
	return loc.X >= wildernessCaveMinX && loc.X <= wildernessCaveMaxX &&
		loc.Y >= wildernessCaveMinY && loc.Y <= wildernessCaveMaxY
}

// keyChance is the chance (0-1) that this kill drops the key
// (Keys.Slayer.js: chance).
func (s *shared) keyChance(spec keySpec, npc *game.NPC) float64 {
	// A guaranteed brimstone key on a Konar task, but a
	// guaranteed Larran's key only "on-task in the Wilderness
	// Slayer Cave"; elsewhere a Krystilia superior rolls like
	// any other kill.
	if s.isSuperior(npc) && (!spec.caveBoost || inSlayerCave(npc.Location())) {
		return 1
	}
	level := s.npcCombatLevel(npc)
	if level < 1 {
		level = 1
	}
	result := 1 / float64(spec.denominator(level))
	if s.npcSlayerLevel(npc) > 1 {
		result *= slayerRequirementBoost
	}
	if spec.caveBoost && inSlayerCave(npc.Location()) {
		result *= slayerCaveBoost
	}
	return result
}

// keysTaskKill answers slayer:task-kill (Keys.Slayer.js:
// taskKill): sent before the kill is taken off the task (a
// kill counted as on task with offTask set is no task's).
func (s *shared) keysTaskKill(payload any) {
	kill, ok := payload.(*SlayerTaskKillEvent)
	if !ok || kill == nil || kill.OffTask || kill.Player == nil || kill.NPC == nil {
		return
	}
	task := s.taskContextOf(kill.Player)
	spec, ok := keySpecs[task.MasterID]
	if !ok {
		return
	}
	if s.float() >= s.keyChance(spec, kill.NPC) {
		return
	}
	if s.tables == nil {
		return
	}
	itemID, ok := s.tables.ObjIDs[spec.objName]
	if !ok {
		return
	}
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, 1), kill.NPC.Location(), kill.Player)
	}
}

// registerKeys wires Keys.
func (s *shared) registerKeys() {
	s.api.OnCustomEvent("slayer:task-kill", s.keysTaskKill)
}
