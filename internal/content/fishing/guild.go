// Guild is the Go port of the Fishing Guild's invisible
// boost (plugins/skills/fishing/Guild.Fishing.js, commit
// bfd81e3): inside the guild, an invisible +7 Fishing
// boost applies to catch rolls. The core loop adds it to
// catchLevel (plugin.js:~655; Guild.Fishing.js:22-28).
//
// The guild's map region runs from the door wall up to the
// docks (x 2560–2623, y 3394–3436, z 0). It holds only the
// guild's own spots, so these bounds stand in for the
// fenced grounds. Kylie Minnow's platform (y 3437 up) is
// not part of the guild and gets no boost.
//
// The Guild DOOR (deferred in Phase 35, wired Phase 99):
// the `door:toggle` claim below for DOOR_422 (20925) at
// (2611,3394,0) only. Entering needs 68 current Fishing
// (boosts count); leaving is always allowed. The cross
// hides the door for the crossing player and walks one tile
// through the doorway under the ObstacleRunner busy lock,
// re-sending the door on finish.
package fishing

import (
	"fmt"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- Guild constants (Guild.Fishing.js:7-18) ----

const (
	// guildInvisibleBoostValue is INVISIBLE_BOOST: +7
	// Fishing inside the guild.
	guildInvisibleBoostValue = 7
	// guildMinX / guildMaxX / guildMinY / guildMaxY /
	// guildZ are GUILD_BOUNDS: the guild's map region, from
	// the door wall (y 3394) up to the docks (y 3436).
	guildMinX = 2560
	guildMaxX = 2623
	guildMinY = 3394
	guildMaxY = 3436
	guildZ    = 0
)

// isInGuild reports whether the player is inside the
// Fishing Guild (isInGuild, Guild.Fishing.js): the
// location within the guild bounds, z 0.
func (f *fishing) isInGuild(player *game.Player) bool {
	if player == nil {
		return false
	}
	loc := player.Location()
	return loc.Z == guildZ && loc.X >= guildMinX && loc.X <= guildMaxX &&
		loc.Y >= guildMinY && loc.Y <= guildMaxY
}

// guildInvisibleBoost is the guild's invisible Fishing
// boost (invisibleBoost, Guild.Fishing.js): +7 inside the
// guild, 0 outside. The core loop adds it to catchLevel.
func (f *fishing) guildInvisibleBoost(player *game.Player) int {
	if f.isInGuild(player) {
		return guildInvisibleBoostValue
	}
	return 0
}

const (
	guildLevelRequirement = 68
	guildDoorID           = 20925 // DOOR_422
)

// guildDoorTile is the door's tile: a wall on its south
// edge, so the tile is inside and the tile south outside.
var guildDoorTile = game.Location{X: 2611, Y: 3394, Z: 0}

// registerGuildDoor wires the door:toggle claim.
func (f *fishing) registerGuildDoor(api *plugins.Api) {
	api.OnCustomEvent("door:toggle", f.useGuildDoor)
}

// useGuildDoor answers "door:toggle" for the guild front
// door only; every other door falls through to Doors.
func (f *fishing) useGuildDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if request.ObjectID != guildDoorID || request.Location != guildDoorTile {
		return
	}
	request.Handled = true
	player := request.Player
	entering := player.Location().Y < guildDoorTile.Y
	if entering && fishingLevel(player) < guildLevelRequirement {
		player.SendMessage(fmt.Sprintf("You need a Fishing level of %d to enter the Fishing Guild.", guildLevelRequirement))
		return
	}
	target := game.Location{X: guildDoorTile.X, Y: guildDoorTile.Y - 1, Z: guildDoorTile.Z}
	if entering {
		target.Y = guildDoorTile.Y
	}
	f.crossGuildDoor(player, request.Object, target)
}

// guildDoorSender is the per-player loc send surface.
type guildDoorSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
}

// crossGuildDoor steps the player through the doorway,
// hiding the door for them while they pass. A start that is
// not one tile away lands straight on the target, as
// upstream moveTo does.
func (f *fishing) crossGuildDoor(player *game.Player, door plugins.GameObject, target game.Location) {
	if agility.IsBusy(player) {
		return
	}
	from := player.Location()
	dx, dy := target.X-from.X, target.Y-from.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy != 1 {
		game.MovePlayerTo(player, target)
		return
	}
	var sender guildDoorSender
	if player.Session != nil {
		sender, _ = player.Session.(guildDoorSender)
	}
	if sender != nil && door != nil {
		loc := door.Location()
		sender.SendObjectRemoval(loc.X, loc.Y, loc.Z, door.Type(), door.Face())
	}
	agility.RunObstacleOnFinish(player, door, []agility.ObstacleStep{
		agility.WaitStep(1),
		agility.WalkStep(target),
	}, false, func(bool) {
		if sender != nil && door != nil {
			loc := door.Location()
			sender.SendObject(door.ID(), loc.X, loc.Y, loc.Z, door.Type(), door.Face())
		}
	})
}
