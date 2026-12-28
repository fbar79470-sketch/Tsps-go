package main

import (
	"log"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/barrows"
	"osrs-go-server/internal/game"
)

// installBarrowsWiring decodes region 14231's tunnel scenery
// (Phase 101): placements whose cache definition transform
// varbit is a door varbit (469-484), the ladder varbit
// (4743) or the chest varbit (1394), plane 0 only, as
// upstream getTunnelMap. Counts are validated (64 doors,
// 4 ladders, 1 chest); a mismatch logs and leaves the map
// unset, so door/ladder/chest clicks fall through.
func installBarrowsWiring(world *game.World, defs *cache.CacheDefinitions) {
	if world == nil || world.RegionManager() == nil || defs == nil {
		return
	}
	regions := world.RegionManager()
	barrows.SetCollisionSeams(regions.BlockedInArea,
		func(from, to game.Location, area *game.PrivateArea) bool {
			return regions.CanMoveStartInArea(from, to, 1, area)
		})
	regions.LoadRegion(3552, 9696)
	placements, ok := regions.Placements(14231)
	if !ok {
		log.Printf("barrows: region 14231 placements unavailable; tunnel map unset")
		return
	}
	tunnelMap := &barrows.TunnelMap{}
	for _, placement := range placements {
		if placement.Level != 0 {
			continue
		}
		def := defs.GetObject(placement.ID)
		if def == nil {
			continue
		}
		object := barrows.TunnelObject{
			ID: placement.ID, X: placement.X, Y: placement.Y, Z: placement.Level,
			Type: placement.Type, Face: placement.Direction, Varbit: def.TransformVarbit,
		}
		switch {
		case def.TransformVarbit >= 469 && def.TransformVarbit <= 484:
			tunnelMap.Doors = append(tunnelMap.Doors, object)
		case def.TransformVarbit == 4743:
			tunnelMap.Ladders = append(tunnelMap.Ladders, object)
		case def.TransformVarbit == 1394:
			chest := object
			tunnelMap.Chest = &chest
		}
	}
	if len(tunnelMap.Doors) != 64 || len(tunnelMap.Ladders) != 4 || tunnelMap.Chest == nil {
		log.Printf("barrows: region 14231 tunnel map incomplete (doors=%d ladders=%d chest=%v); unset",
			len(tunnelMap.Doors), len(tunnelMap.Ladders), tunnelMap.Chest != nil)
		return
	}
	barrows.SetTunnelMap(tunnelMap)
}
