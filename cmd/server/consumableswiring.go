package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/cerberus"
	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/content/dragons"
	"osrs-go-server/internal/content/kingblackdragon"
	"osrs-go-server/internal/game"
)

// Consumables wiring (Phase 69): the Food + Potions tables
// (the food name index, the potion registry, the dose
// families) and the Dragons family id sets, installed
// before hub Load so the plugins' Register functions read
// them (the orb cure buttons, the dragon providers).

// installConsumablesTables loads the consumables tables
// from the cache and installs them on the registered Food
// and Potions plugins. A load failure fails the boot (a
// cache whose names do not resolve is a config error).
// With nil defs (NoCache mode) the tables stay
// uninstalled and every handler degrades to a no-op, as
// TS without CacheDefinitions would find no food and no
// potion. pvpWorld is the world definition's global
// "pvp" tag (WorldDefinition.hasGlobalWorldTag: an
// unbounded zone carrying the tag).
func installConsumablesTables(worldDef *config.World, defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := consumables.LoadFromCache(defs, hasGlobalWorldTag(worldDef, "pvp"))
	if err != nil {
		return fmt.Errorf("loading consumables tables: %w", err)
	}
	consumables.SetTables(tables)
	return nil
}

// installDragonsTables resolves the dragon family id sets
// from the cache and installs them on the registered
// Dragons plugin. With nil defs (NoCache mode) the
// providers stay unregistered.
func installDragonsTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := dragons.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading dragons tables: %w", err)
	}
	dragons.SetTables(tables)
	return nil
}

// installKingBlackDragonTables resolves the King Black
// Dragon NPC ids from the cache and installs them on the
// registered KingBlackDragon plugin. With nil defs
// (NoCache mode) the combat provider stays unregistered;
// the ladder and lever still wire.
func installKingBlackDragonTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := kingblackdragon.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading king black dragon tables: %w", err)
	}
	kingblackdragon.SetTables(tables)
	return nil
}

// installGlobalWorldTags installs the world definition's
// global tags (unbounded zones) on the game seam
// (Phase 203 gap fix): BlightedSpellSacks' PvP-world term
// and the teleport gate's bot exemption ask
// game.HasGlobalWorldTag, which nothing fed before.
func installGlobalWorldTags(worldDef *config.World) {
	if worldDef == nil {
		game.SetGlobalWorldTags(nil)
		return
	}
	var tags []string
	for _, zone := range worldDef.Zones {
		if zone.Bounded {
			continue
		}
		tags = append(tags, zone.Tags...)
	}
	game.SetGlobalWorldTags(tags)
}

// hasGlobalWorldTag is WorldDefinition.hasGlobalWorldTag:
// an unbounded zone carrying the tag covers the whole map.
func hasGlobalWorldTag(worldDef *config.World, tag string) bool {
	if worldDef == nil {
		return false
	}
	for _, zone := range worldDef.Zones {
		if zone.Bounded {
			continue
		}
		for _, zoneTag := range zone.Tags {
			if zoneTag == tag {
				return true
			}
		}
	}
	return false
}

// installCerberusTables resolves the Cerberus gameval ids
// from the cache and installs them on the registered
// Cerberus plugin. With nil defs (NoCache mode) the boss
// stays inert except its persisted kill attribute.
func installCerberusTables(defs *cache.CacheDefinitions) error {
	if defs == nil {
		return nil
	}
	tables, err := cerberus.LoadFromCache(defs)
	if err != nil {
		return fmt.Errorf("loading cerberus tables: %w", err)
	}
	cerberus.SetTables(tables)
	return nil
}
