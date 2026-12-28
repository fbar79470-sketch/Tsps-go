package main

import (
	"fmt"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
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

// applyEntryQuickPrayers loads the carried save's
// quick-prayer selection onto the live player at login
// (PlayerSave.applyToPlayer: player.getQuickPrayers()
// .setPrayers(this.quickPrayers), PlayerSave.ts:678). Saved
// entries resolve by config id, the hydration key
// (JsonPlayerPersistence.hydrateQuickPrayers); an entry
// whose config id names no prayer is dropped. It follows
// the applyEntryFightType precedent: called from
// prepareCarriedSave in both branches. A nil player or save
// is a no-op.
func applyEntryQuickPrayers(p *game.Player, carried *persist.PlayerSave) {
	if p == nil || carried == nil {
		return
	}
	selected := make([]bool, game.PrayerCount)
	for _, entry := range carried.QuickPrayers {
		if entry == nil {
			continue
		}
		if prayerID, ok := game.PrayerForConfigID(entry.ConfigID); ok {
			selected[prayerID] = true
		}
	}
	game.SetQuickPrayerSelection(p, selected)
}

// installOrbComponents resolves the prayer-orb and
// special-attack-orb component uids from the cache gamevals
// (QuickPrayers.PRAYER_ORB_COMPONENTS, QuickPrayers.ts:
// 136-137; SPECIAL_ATTACK_ORB_COMPONENTS,
// NetworkBuilder.ts:199-204) and installs them on the game
// registries the widget route reads. TS resolves lazily and
// drops unresolvable names; with nil defs (NoCache mode)
// both lists stay empty and the orb routes are inert — the
// prayer-book quick button, the setup interface, and the
// combat-tab spec buttons still work.
func installOrbComponents(defs *cache.CacheDefinitions) {
	if defs == nil {
		return
	}
	resolve := func(names ...string) []int {
		var ids []int
		for _, name := range names {
			if id, ok, err := defs.GetComponentId(name); err == nil && ok {
				ids = append(ids, id)
			}
		}
		return ids
	}
	game.SetPrayerOrbIDs(resolve("orbs:prayerbutton", "orbs_osm:prayerbutton"))
	game.SetSpecialAttackOrbIDs(resolve(
		"orbs:specbutton", "orbs_nomap:specbutton",
		"orbs_osm:specbutton", "orbs_osm_nomap:specbutton"))
}

// quickPrayerSaveEntries converts the live selection to
// persist entries for the save snapshot (see buildSnapshot
// in savewiring.go): one entry per prayer id, nil where
// unselected.
func quickPrayerSaveEntries(p *game.Player) []*persist.QuickPrayer {
	entries := game.QuickPrayerSaveEntries(p)
	out := make([]*persist.QuickPrayer, len(entries))
	for i, entry := range entries {
		if !entry.Selected {
			continue
		}
		out[i] = &persist.QuickPrayer{
			Requirement: entry.Requirement,
			ButtonID:    entry.ButtonID,
			ConfigID:    entry.ConfigID,
			DrainEffect: entry.DrainEffect,
			Hint:        entry.Hint,
			PrayerID:    entry.PrayerID,
			Name:        entry.Name,
		}
	}
	return out
}
