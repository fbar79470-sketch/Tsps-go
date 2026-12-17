package main

import (
	"tsps-go/internal/cache"
	"tsps-go/internal/config"
	"tsps-go/internal/content/charterships"
	"tsps-go/internal/content/equipmentstats"
	"tsps-go/internal/content/interfaces"
	"tsps-go/internal/content/settings"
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
