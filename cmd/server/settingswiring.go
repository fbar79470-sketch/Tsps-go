package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/charterships"
	"osrs-go-server/internal/content/equipmentstats"
	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/content/settings"
)

// installSettingsTables injects the cache definitions (catalog,
// varbit resolution, XP orb components) and world.json's forced
// gameframe into the Settings plugin before hub Load.
func installSettingsTables(worldDef *config.World, defs *cache.CacheDefinitions) {
	settings.SetCacheDefinitions(defs)
	equipmentstats.SetCacheDefinitions(defs)
	charterships.SetCacheDefinitions(defs)
	interfaces.SetCacheDefinitions(defs)
	if worldDef != nil {
		settings.SetWorldGameframe(worldDef.Gameframe)
		interfaces.SetWorld(worldDef.Name, "REGULAR")
	}
}
