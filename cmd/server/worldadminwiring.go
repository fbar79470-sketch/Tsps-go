package main

// WorldAdmin wiring (Phase 76): installs the admin page seams.
// Live-player reads/writes marshal onto the tick goroutine through
// the adapter's tick task queue, so the HTTP goroutine never races
// the engine. Rights live in the carried save (the command gate
// reads it there), so a live rights change mutates the carried
// save on the tick goroutine and snapshots it with reason
// "world-admin-rights", matching upstream's setRights + save.

import (
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"

	"osrs-go-server/internal/content/playerbots"
	"osrs-go-server/internal/content/website"
	"osrs-go-server/internal/content/worldadmin"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

func installWorldAdminSeams(hub *plugins.Hub, world *game.World, adapter *worldAdapter, coordinator *saveCoordinator, saves persist.SaveStore, punishment *persist.Punishment, tickRateMs int, logger *log.Logger) {
	findLive := func(name string) *game.Player {
		key := persist.Key(name)
		for _, p := range world.Players().All() {
			if p != nil && !p.IsBot && persist.Key(p.Username) == key {
				return p
			}
		}
		return nil
	}
	_, jsonSaves := saves.(*persist.JSONFileStore)
	worldadmin.SetSeams(worldadmin.Seams{
		DefinitionsDir: filepath.Join("data", "definitions"),
		ImportedDir:    filepath.Join("data", "imported-plugins"),
		Loaded: func() bool {
			for _, name := range hub.Loaded() {
				if name == "WorldAdmin" {
					return true
				}
			}
			return false
		},
		Catalog: hub.Catalog,
		LivePlayers: func() []worldadmin.LivePlayer {
			var out []worldadmin.LivePlayer
			adapter.tickTasks.run(func() {
				for _, p := range world.Players().All() {
					if p == nil {
						continue
					}
					rights := game.RightsNone
					if save, ok := coordinator.carriedSave(p); ok && save != nil {
						rights = save.Rights.ID
					}
					out = append(out, worldadmin.LivePlayer{
						Username: p.Username,
						Bot:      p.IsBot,
						Rights:   rights,
						Combat:   p.Skills().CombatLevel(),
						Total:    p.Skills().TotalLevel(),
					})
				}
			})
			return out
		},
		Kick: func(name string) bool {
			kicked := false
			adapter.tickTasks.run(func() {
				if p := findLive(name); p != nil {
					p.RequestLogout()
					kicked = true
				}
			})
			return kicked
		},
		SetLiveRights: func(name string, rights int) (bool, error) {
			found := false
			var err error
			adapter.tickTasks.run(func() {
				p := findLive(name)
				if p == nil {
					return
				}
				save, ok := coordinator.carriedSave(p)
				if !ok || save == nil {
					return
				}
				save.Rights = persist.RightsByID(rights)
				found = true
				err = coordinator.snapshot(p, "world-admin-rights")
			})
			return found, err
		},
		SavedPlayers: func() ([]worldadmin.SavedPlayer, error) {
			lister, ok := saves.(interface {
				List(persist.Profile) ([]*persist.PlayerSave, error)
			})
			if !ok {
				return nil, nil
			}
			list, err := lister.List(persist.ProfileMain)
			if err != nil {
				return nil, err
			}
			out := make([]worldadmin.SavedPlayer, 0, len(list))
			for _, save := range list {
				out = append(out, worldadmin.SavedPlayer{
					Username:  save.DisplayName,
					Rights:    save.Rights.ID,
					MaxLevels: save.Skills.MaxLevel,
					Save:      adminSaveSubset(save),
				})
			}
			return out, nil
		},
		SaveExists: func(name string) bool {
			return saves.Exists(name, persist.ProfileMain)
		},
		UpdateOfflineRights: func(name string, rights int) (bool, error) {
			save, err := saves.Load(name, persist.ProfileMain)
			if err != nil {
				return false, nil
			}
			save.Rights = persist.RightsByID(rights)
			if err := saves.Save(save, "world-admin-rights"); err != nil {
				return true, err
			}
			return true, nil
		},
		ImportLostCity: func(username, password string, data []byte, overwrite bool) (any, int, error) {
			online := false
			adapter.tickTasks.run(func() { online = findLive(username) != nil })
			if online {
				return nil, 409, fmt.Errorf("%s is online; kick them before importing over their save", username)
			}
			if saves.Exists(username, persist.ProfileMain) && !overwrite {
				return nil, 409, fmt.Errorf("a save for %s already exists; tick overwrite to replace it", username)
			}
			imp, err := persist.ConvertLostCitySave(data, username, password)
			if err != nil {
				return nil, 400, err
			}
			if err := saves.Save(imp.Save, "lostcity-import"); err != nil {
				return nil, 500, err
			}
			return map[string]any{
				"imported": true, "summary": imp.Summary, "warnings": imp.Warnings,
			}, 201, nil
		},
		BotsStatus: func() any {
			var status any
			adapter.tickTasks.run(func() { status = playerbots.AdminStatus() })
			return status
		},
		BotsAction: func(body map[string]any) (any, error) {
			var status any
			var err error
			adapter.tickTasks.run(func() { status, err = playerbots.AdminAction(body) })
			return status, err
		},
		Monitor: func() worldadmin.MonitorInfo {
			// Gateway counters are process-wide atomics (see
			// gatewaywiring.go); tick/world facts marshal onto
			// the tick goroutine, which owns ServerPerf.
			info := worldadmin.MonitorInfo{
				TickRateMs:      tickRateMs,
				GatewayEnabled:  gatewayStats.enabled.Load(),
				GatewayPort:     int(gatewayStats.port.Load()),
				GatewayConns:    gatewayStats.conns.Load(),
				GatewayJS5Conns: gatewayStats.js5Conns.Load(),
				GatewaySessions: gatewayStats.sessions.Load(),
				GatewayLogins:   gatewayStats.logins.Load(),
			}
			adapter.tickTasks.run(func() {
				summary := world.Perf().Summary(100)
				info.TickNumber = summary.LastTickNumber
				info.TickSamples = summary.Ticks
				info.TickAvgMs = summary.AvgTickMs
				info.TickMaxMs = summary.MaxTickMs
				info.TickDriftAvgMs = summary.AvgDriftMs
				info.TickDriftMaxMs = summary.MaxDriftMs
				info.NPCs = world.NPCs().Len()
				info.Tasks = world.Tasks().Count()
				for _, phase := range summary.TopPhases {
					if len(info.TopPhases) >= 8 {
						break
					}
					info.TopPhases = append(info.TopPhases, worldadmin.MonitorPhase{
						Name: phase.Name, AvgMs: phase.AvgMs, MaxMs: phase.MaxMs,
					})
				}
			})
			return info
		},
		NewsList: func() (any, error) {
			return website.News().List()
		},
		NewsAdd: func(title, body, author string) (any, error) {
			return website.News().Add(title, body, author)
		},
		NewsDelete: func(id string) error {
			return website.News().Delete(id)
		},
		Punishment:  punishment,
		JSONSaves:   jsonSaves,
		ApplyLiveXP: game.SetExperienceRate,
		Logger:      logger,
	})
}

// adminSaveSubset is the gameplay-only save view the page may see:
// skills, inventory, equipment, banks, position, appearance, and
// the kill counters when a save carries them. Credentials and
// remembered login tokens never leave the server.
func adminSaveSubset(save *persist.PlayerSave) map[string]any {
	subset := map[string]any{}
	put := func(key string, value any) {
		raw, err := json.Marshal(value)
		if err != nil {
			return
		}
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err == nil {
			subset[key] = decoded
		}
	}
	put("skills", save.Skills)
	put("inventory", save.Inventory)
	put("equipment", save.Equipment)
	put("banks", save.Banks)
	if save.Position != nil {
		put("position", save.Position)
	}
	put("appearance", save.Appearance)
	for _, key := range []string{"totalKills", "deaths", "highestKillstreak"} {
		if raw, ok := save.Extra[key]; ok {
			var decoded any
			if err := json.Unmarshal(raw, &decoded); err == nil {
				subset[key] = decoded
			}
		}
	}
	return subset
}
