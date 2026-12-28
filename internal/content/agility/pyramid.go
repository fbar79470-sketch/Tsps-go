package agility

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// pyramid.go — the Agility Pyramid's location helpers and the
// top/level varbit sync, ported from
// AgilityPyramid.Agility.js:238-310. The course itself (stairs,
// tilts, blocks, doorway) lives in courses.go; this file is the
// login/process-side sync the entry plugin registers.

// onPyramid is whether a location is on the pyramid
// (AgilityPyramid.Agility.js:261-266): the interior (x
// 3038-3052, y 4690-4705, any plane) or the exterior above
// ground level (z >= 1, x 3350-3380, y 2826-2856).
func onPyramid(loc game.Location) bool {
	if loc.X >= 3038 && loc.X <= 3052 && loc.Y >= 4690 && loc.Y <= 4705 {
		return true
	}
	return loc.Z >= 1 && loc.X >= 3350 && loc.X <= 3380 && loc.Y >= 2826 && loc.Y <= 2856
}

// syncPyramidTop re-sends the top varbit at login
// (AgilityPyramid.Agility.js:275-279): a taken top stays taken
// while the player is still on the pyramid; off it, the top
// clears (a relog on the course keeps it — the attribute is
// saved).
func (s *shared) syncPyramidTop(event *plugins.PlayerLoginEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if player.GetAttribute(attrPyramidTop) != true {
		return
	}
	if !onPyramid(player.Location()) {
		s.clearPyramidTop(player)
		return
	}
	s.setVarbit(player, pyramidTopVarbit, 1)
}

// syncPyramidLevel re-sends the pyramid level at login
// (AgilityPyramid.Agility.js:286-291): sent from the floor
// stood on, when above 0; off the pyramid it stays 0.
func (s *shared) syncPyramidLevel(event *plugins.PlayerLoginEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if !onPyramid(player.Location()) {
		return
	}
	if level := pyramidLevelOf(player.Location()); level > 0 {
		s.setVarbit(player, pyramidLevelVarbit, level)
	}
}

// clearPyramidTop clears a taken top once its player is off
// the pyramid by any way but the doorway (a teleport, a
// death, the stairs down), checked every player-process tick
// (AgilityPyramid.Agility.js:294-298).
func (s *shared) clearPyramidTop(player *game.Player) {
	if s == nil || player == nil {
		return
	}
	if player.GetAttribute(attrPyramidTop) != true || onPyramid(player.Location()) {
		return
	}
	player.SetAttribute(attrPyramidTop, false)
	s.setVarbit(player, pyramidTopVarbit, 0)
}

// leavePyramid is out through the doorway: the top can be
// taken again, and the player is back on the ground
// (AgilityPyramid.Agility.js:301-305).
func (s *shared) leavePyramid(player *game.Player) {
	if s == nil || player == nil {
		return
	}
	player.SetAttribute(attrPyramidTop, false)
	s.setVarbit(player, pyramidTopVarbit, 0)
	s.setVarbit(player, pyramidLevelVarbit, 0)
}

// pyramidCompletionXP is completionXp
// (AgilityPyramid.Agility.js:307-310): min(1000, 300 + 8 *
// max Agility level), in whole XP. The doorway's XPFn is
// pyramidDoorwayXP in courses.go; this is the same rule for
// callers without a step context.
func pyramidCompletionXP(player *game.Player) int {
	level := 1
	if player != nil && player.Skills() != nil {
		level = player.Skills().MaxLevel(game.SkillAgility)
	}
	xp := 300 + 8*level
	if xp > 1000 {
		xp = 1000
	}
	return xp
}
