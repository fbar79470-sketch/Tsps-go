package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/drakansmedallion"
)

// installDrakansMedallionSeams installs the cache
// definitions the medallion plugin resolves the
// slepe_teleport_unlocked varbit through.
func installDrakansMedallionSeams(defs *cache.CacheDefinitions) {
	drakansmedallion.SetCacheDefinitions(defs)
}
