package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/smallbatch"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
)

// Phase 200 seams: persistence status + save-history provider
// for the Autosave/Json/Sqlite/IndexedDb entries, and the
// EditModeApi world report. Backend choice stays here (the
// server flag), not in plugin load order.

func installBatch200Seams(
	opts Options, central bool, env config.Env,
	world *game.World, worldDef *config.World,
	intervalTicks, minIntervalTicks int,
	sqliteStore *persist.SQLiteStore,
) {
	backend := opts.SaveBackend
	if backend == "" {
		backend = "json"
	}
	if central {
		backend = "central"
	}
	smallbatch.SetPersistenceStatus(smallbatch.PersistenceStatus200{
		Backend:          backend,
		AutosaveInterval: intervalTicks,
		AutosaveMin:      minIntervalTicks,
		BrowserHost:      env.BrowserHost,
	})
	if sqliteStore != nil && !central {
		smallbatch.SetSaveHistoryProvider(
			func(name string, limit int) ([]string, bool) {
				snapshots, err := sqliteStore.ListSnapshots(
					name, limit, persist.ProfileMain)
				if err != nil {
					return nil, false
				}
				rows := make([]string, 0, len(snapshots))
				for _, snap := range snapshots {
					rows = append(rows, fmt.Sprintf(
						"#%d %s (%s, %d bytes)",
						snap.ID, snap.SavedAt, snap.Reason, snap.Bytes))
				}
				return rows, true
			},
			func(name string, id int64, ageMs int64) (string, bool) {
				// Pending online restores are a named gap:
				// refuse rather than overwrite a live player.
				if world != nil {
					for _, player := range world.Players().All() {
						if player != nil && strings.EqualFold(
							player.Username, name) {
							return "", false
						}
					}
				}
				if id <= 0 && ageMs > 0 {
					snapshots, err := sqliteStore.ListSnapshots(
						name, 200, persist.ProfileMain)
					if err != nil {
						return "", false
					}
					cutoff := time.Now().Add(
						-time.Duration(ageMs) * time.Millisecond)
					for _, snap := range snapshots {
						at, err := time.Parse(
							"2006-01-02T15:04:05.000Z", snap.SavedAt)
						if err == nil && !at.After(cutoff) {
							id = snap.ID
							break
						}
					}
					if id <= 0 {
						return "", false
					}
				}
				snap, err := sqliteStore.RestoreSnapshot(
					name, id, persist.ProfileMain)
				if err != nil || snap == nil {
					return "", false
				}
				return fmt.Sprintf("#%d from %s (%s)",
					snap.ID, snap.SavedAt, snap.Reason), true
			},
		)
	} else {
		smallbatch.SetSaveHistoryProvider(nil, nil)
	}
	smallbatch.SetEditModeProvider(func() map[string]any {
		if worldDef == nil {
			return map[string]any{}
		}
		zones := make([]map[string]any, 0, len(worldDef.Zones))
		for _, zone := range worldDef.Zones {
			zones = append(zones, map[string]any{
				"tags":    zone.Tags,
				"bounded": zone.Bounded,
				"minX":    zone.MinX, "maxX": zone.MaxX,
				"minY": zone.MinY, "maxY": zone.MaxY, "z": zone.Z,
			})
		}
		disabled := []string{}
		for name, enabled := range worldDef.Plugins {
			if !enabled {
				disabled = append(disabled, name)
			}
		}
		return map[string]any{
			"name":        worldDef.Name,
			"description": worldDef.Description,
			"spawn": map[string]any{
				"x": worldDef.Spawn.X, "y": worldDef.Spawn.Y,
				"z": worldDef.Spawn.Z,
			},
			"membersWorld":    worldDef.MembersWorld,
			"zones":           zones,
			"disabledPlugins": disabled,
		}
	}, filepath.Join("data", "definitions"))
}
