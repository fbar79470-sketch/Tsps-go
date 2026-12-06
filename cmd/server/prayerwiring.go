package main

import (
	"fmt"

	"tsps-go/internal/cache"
	"tsps-go/internal/config"
	"tsps-go/internal/content/prayer"
)

// installPrayerTables resolves the Prayer content tables
// against the loaded cache definitions and installs them on
// the registered Prayer plugin, plus the members-world flag
// and the item-members lookup. It runs before hub Load (see
// newPluginHub): Register captures the shared instance, so a
// call after Load is too late for the tables. A table load
// failure fails the boot, matching loadDefinitions: a cache
// whose gameval names do not resolve is a config error, not a
// degradation. With nil defs (NoCache mode) the tables stay
// uninstalled and every Prayer handler degrades to a no-op,
// the same no-definitions degradation as the rest of the
// server; the members-world flag is still installed, as it
// does not depend on the cache.
//
// The BoneAltars tables (Phase 64) install the same way:
// the offering seq/spotanim, the Chaos altar loc and the
// Zealot's robes objs resolve against the cache, fail the
// boot when a gameval is missing, and stay uninstalled
// (handlers no-op) with nil defs.
//
// The members half of the TS sequential-burying check arrives
// here too (Prayer.plugin.js:340-341, isMembersWorld gate):
// the world definition's MembersWorld flag, and an isMembers
// lookup closed over the loaded definitions
// (CacheDefinitions.getItem(id)?.isMembers). Prayer is F2P
// (Members: false on the plugin) — the flag only gates members
// bones in sequential burying, as TS does it.
func installPrayerTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if worldDef != nil {
		prayer.SetMembersWorld(worldDef.MembersWorld)
	}
	if defs == nil {
		return nil
	}
	tables, err := prayer.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading prayer tables: %w", err)
	}
	prayer.SetTables(tables)
	prayer.SetIsMembersItem(func(id int) bool {
		item := defs.GetItem(id)
		return item != nil && item.IsMembers
	})
	boneAltarsTables, err := prayer.LoadBoneAltarsFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading bone altars tables: %w", err)
	}
	prayer.SetBoneAltarsTables(boneAltarsTables)
	return nil
}
