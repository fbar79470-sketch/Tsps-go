package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/shortcuts"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// installStrongholdSeams gives the Stronghold question doors
// their partner-door lookup: map objects at a tile from the
// world registry, names from cache definitions (Phase 97).
// Nil defs read empty names, so doors pass unasked.
func installStrongholdSeams(world *game.World, defs *cache.CacheDefinitions) {
	if world == nil {
		return
	}
	registry := world.GameObjects()
	shortcuts.SetObjectsAtTile(func(loc game.Location) []plugins.GameObject {
		placed := registry.ObjectsAtTile(loc)
		out := make([]plugins.GameObject, 0, len(placed))
		for _, obj := range placed {
			out = append(out, obj)
		}
		return out
	})
	shortcuts.SetObjectName(func(id int) string {
		if defs == nil {
			return ""
		}
		if loc := defs.GetObject(id); loc != nil {
			return loc.Name
		}
		return ""
	})
}
