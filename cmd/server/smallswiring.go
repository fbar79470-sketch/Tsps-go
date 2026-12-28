package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/smalls"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// installSmallsSeams installs cache definitions + GE price
// (BrokenItems forms, SlayerHelmet recolours, pet seq, cat
// name) and the roof checker (StrayDogs indoor follow).
func installSmallsSeams(defs *cache.CacheDefinitions, store *definition.Store, world *game.World) {
	smalls.SetCacheDefinitions(defs)
	if store != nil {
		smalls.SetGEPriceOf(func(id int) int {
			if def := store.Item(id); def != nil {
				return def.GrandExchangeValue()
			}
			return 0
		})
	}
	if world != nil {
		smalls.SetWorldSeams(world.RegionManager())
	}
}
