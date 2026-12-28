package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/herblore"
)

// installHerbloreTables resolves the Herblore content tables
// against the loaded cache definitions and installs them on
// the registered Herblore plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub). A table load
// failure fails the boot, matching loadDefinitions: a cache
// whose gameval names do not resolve is a config error, not
// a degradation. With nil defs (NoCache mode) the tables stay
// uninstalled and every Herblore handler degrades to a
// no-op, the same no-definitions degradation as the rest of
// the server; the members-world flag is still installed, as
// it does not depend on the cache.
//
// Herblore is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
func installHerbloreTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		herblore.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := herblore.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading herblore tables: %w", err)
	}
	herblore.SetTables(tables)
	return nil
}
