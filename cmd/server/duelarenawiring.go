package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/duelarena"
)

// Duel Arena (Phase 115): cache id tables, the
// members-world flag ranked play reads, and the duel
// zone boundaries, installed before hub Load so the
// object/button hooks register against resolved ids.
func installDuelArenaTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	tables, err := duelarena.LoadFromCache(defs)
	if err != nil {
		return err
	}
	duelarena.SetTables(tables)
	if worldDef != nil {
		duelarena.SetMembersWorld(worldDef.MembersWorld)
		duelarena.SetDuelZone(newZoneBoundarySource(worldDef).ZoneBoundaries("duel"))
	}
	return nil
}
