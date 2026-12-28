// Package grandtreedoors is the Go port of the GrandTree
// area plugin (server/plugins/areas/GrandTree.plugin.js,
// 102 lines): the Tree Gnome Stronghold front doors
// (1967/1968) swap to their open leaves (1969/1970), walk
// the player through the doorway tile by tile, and shut
// again after five ticks.
//
// Named gap: the doorway walk steps through the movement
// queue where TS glides with ObstacleRunner (the agility
// runner is package-private).
package grandtreedoors

import (
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	westLeaf     = 1967
	eastLeaf     = 1968
	westLeafOpen = 1969
	eastLeafOpen = 1970
	doorShape    = 10
	doorSound    = 62
	shutTicks    = 5
)

type sender interface {
	SendSoundEffect(soundID, loopType, delay, volume int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type grandTreeDoors struct {
	api  *plugins.Api
	open map[game.Location]plugins.GameObject
}

var shared = &grandTreeDoors{open: make(map[game.Location]plugins.GameObject)}

func openLeafID(closedID int) int {
	if closedID == westLeaf {
		return westLeafOpen
	}
	return eastLeafOpen
}

func (d *grandTreeDoors) later(key any, ticks int, fn func()) {
	tasks := d.api.GetTaskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// doorwayPath is the tile-by-tile crossing: align with
// the doorway column, step onto the door row, then past
// it. The west leaf (face 0) crosses onto the tile east
// of it; the east leaf (face 2) crosses its own tile.
func doorwayPath(p *game.Player, door plugins.GameObject) []game.Location {
	at := p.Location()
	doorAt := door.Location()
	column := doorAt.X
	if door.ID() == westLeaf {
		column = doorAt.X + 1
	}
	direction := 1
	if at.Y > doorAt.Y {
		direction = -1
	}
	var path []game.Location
	if at.X != column {
		path = append(path, game.Location{X: column, Y: at.Y, Z: at.Z})
	}
	path = append(path,
		game.Location{X: column, Y: doorAt.Y, Z: at.Z},
		game.Location{X: column, Y: doorAt.Y + direction, Z: at.Z})
	return path
}

func (d *grandTreeDoors) toggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.Object == nil {
		return
	}
	if event.ObjectID != westLeaf && event.ObjectID != eastLeaf {
		return
	}
	p, door := event.Player, event.Object
	event.Handled = true
	at := door.Location()
	if _, already := d.open[at]; already {
		return
	}
	objects := d.api.GetObjectManager()
	if objects == nil {
		return
	}
	openLeaf := game.NewGameObject(openLeafID(door.ID()), at, doorShape, door.Face(), nil)
	objects.ReplaceInPlace(door, openLeaf)
	d.open[at] = openLeaf
	if s := senderOf(p); s != nil {
		s.SendSoundEffect(doorSound, 1, 0, 255)
	}
	path := doorwayPath(p, door)
	d.later(p, 1, func() {
		if queue := p.MovementQueue(); queue != nil {
			for _, tile := range path {
				queue.WalkToTile(tile, nil, nil, false, 0)
			}
		}
	})
	d.later(openLeaf, shutTicks, func() {
		delete(d.open, at)
		closed := game.NewGameObject(door.ID(), at, doorShape, door.Face(), nil)
		objects.ReplaceInPlace(openLeaf, closed)
	})
}

// Plugin is the registered GrandTree area plugin.
var Plugin = plugins.Plugin{
	Name:        "GrandTree",
	Description: "Tree Gnome Stronghold front doors: the leaves swing open, walk you through, and shut behind you.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		api.OnCustomEvent("door:toggle", shared.toggle)
	},
}

func init() { plugins.Register(Plugin) }
