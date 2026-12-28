package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/firemaking"
)

// installFiremakingTables resolves the Firemaking content
// tables against the loaded cache definitions and installs
// them on the registered Firemaking plugin, plus the
// members-world flag. It runs before hub Load (see
// newPluginHub): Register builds the ground-click
// registration from the tables, so a call after Load is too
// late for it. A table load failure fails the boot, matching
// loadDefinitions: a cache whose gameval names do not resolve
// is a config error, not a degradation. With nil defs
// (NoCache mode) the tables stay uninstalled and every
// Firemaking handler degrades to a no-op, the same
// no-definitions degradation as the rest of the server; the
// members-world flag is still installed, as it does not
// depend on the cache.
//
// Firemaking is F2P (Members: false on the plugin) — the
// flag only gates the members-only branches (coloured logs
// and bow lighting), as TS does it.
func installFiremakingTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		firemaking.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := firemaking.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading firemaking tables: %w", err)
	}
	firemaking.SetTables(tables)
	return nil
}
