package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// installSlayerTables resolves the Slayer content tables
// against the loaded cache definitions and installs them on
// the registered Slayer plugin, plus the members-world flag.
// It runs before hub Load (see newPluginHub): Masters
// registers the Assignment option per master name from the
// tables, so a call after Load is too late for it. A table
// load failure fails the boot, matching loadDefinitions: a
// cache whose gameval names do not resolve is a config error,
// not a degradation. With nil defs (NoCache mode) the tables
// stay uninstalled and every Slayer handler degrades to a
// no-op, the same no-definitions degradation as the rest of
// the server; the members-world flag is still installed, as
// it does not depend on the cache.
//
// Slayer is members-only (Members: true on the plugin) —
// the flag gates the members-only branches as TS does it.
func installSlayerTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		slayer.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := slayer.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading slayer tables: %w", err)
	}
	slayer.SetTables(tables)
	return nil
}

// installSlayerWilderness installs the world's Wilderness
// on the Slayer plugin (the fishing SetWilderness
// precedent): Krystilia's tasks count only in the
// Wilderness, and Larran's keys drop more often in the
// Wilderness Slayer Cave.
func installSlayerWilderness(w *game.Wilderness) {
	slayer.SetWilderness(w)
}

// installSlayerDefinitionSeams installs the definition
// Store lookups Slayer's task-level scan and task-XP total
// read through: NPC(id).SlayerLevel() and
// NPC(id).Hitpoints(). It runs after loadGameDefinitions
// (the Store does not exist before it) and before the engine
// starts. Without it every monster reads Slayer level 1 and
// hitpoints 0 (the seams' nil defaults); see data.go.
func installSlayerDefinitionSeams(store *definition.Store) {
	if store == nil {
		return
	}
	slayer.SetNpcSlayerLevel(func(id int) int {
		return store.NPC(id).SlayerLevel()
	})
	slayer.SetNpcHitpoints(func(id int) int {
		return store.NPC(id).Hitpoints()
	})
}
