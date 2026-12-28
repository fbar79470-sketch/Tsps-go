package main

import (
	"encoding/json"
	"os"
	"strconv"
	"time"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

// Phase 88 batch 2/3 interface seams: world facts the
// interface plugins read, installed once the world, hub,
// shops, saves and registries exist. Each source is the
// live system; unwired legs stay fail-closed in the
// interfaces package.
func installInterfacesWiring(
	hub *plugins.Hub,
	world *game.World,
	worldDef *config.World,
	wilderness *game.Wilderness,
	shops *game.ShopManager,
	coordinator *saveCoordinator,
	saves persist.SaveStore,
	displayNames *persist.DisplayNames,
	punishment *persist.Punishment,
) {
	if world != nil {
		interfaces.SetOnlinePlayers(world.Players().All)
		interfaces.SetDefaultLocation(world.Spawn())
		if manager := world.BoatManager(); manager != nil {
			interfaces.SetBoatSource(
				func(p *game.Player) (game.Location, bool) {
					if manager.GetBoatAboard(&p.Mobile) == nil {
						return game.Location{}, false
					}
					return manager.RootLocation(&p.Mobile), true
				},
				manager.OnAfterTick,
			)
		}
	}
	if worldDef != nil {
		interfaces.SetMembersWorld(worldDef.MembersWorld)
		interfaces.SetExperienceMultiplier(worldDef.ExperienceMultiplier)
		if hub != nil {
			flags := []string{}
			if worldDef.MembersWorld {
				flags = append(flags, "members")
			}
			hub.SetWorldInfo(worldDef.Name, flags)
		}
	}
	if wilderness != nil {
		interfaces.SetWildernessLevels(
			func(loc game.Location) int { return wilderness.LevelAt(loc.X, loc.Y) },
			func(loc game.Location) bool { return wilderness.IsMulti(loc.X, loc.Y, loc.Z) },
		)
	}
	if shops != nil {
		interfaces.SetShopOpener(func(p *game.Player, shopID int) {
			shops.Open(p, shopID, true, 0)
		})
		// CustomShops (Phase 88 batch 4): the list re-reads
		// custom-shops.json each call, as upstream does,
		// keeping rows whose shop definition exists.
		interfaces.SetCustomShopSource(
			func() []interfaces.CustomShopEntry {
				raw, err := os.ReadFile("data/definitions/custom-shops.json")
				if err != nil {
					return nil
				}
				var rows []struct {
					ID   *float64 `json:"id"`
					Icon *float64 `json:"icon"`
				}
				if json.Unmarshal(raw, &rows) != nil {
					return nil
				}
				entries := []interfaces.CustomShopEntry{}
				for _, row := range rows {
					if row.ID == nil {
						continue
					}
					definition, ok := shops.ShopDefinition(int(*row.ID))
					if !ok {
						continue
					}
					icon := -1
					if row.Icon != nil && *row.Icon == float64(int(*row.Icon)) {
						icon = int(*row.Icon)
					}
					entries = append(entries, interfaces.CustomShopEntry{
						ID: definition.ID, Name: definition.Name, IconItemID: icon,
					})
				}
				return entries
			},
			func(p *game.Player, shopID, targetUID int) bool {
				return shops.Open(p, shopID, true, targetUID)
			},
		)
	}
	if coordinator != nil {
		interfaces.SetSaveRequester(func(p *game.Player, reason string) {
			coordinator.schedule(p)
		})
		interfaces.SetProfileSource(func(p *game.Player) string {
			if save, ok := coordinator.carriedSave(p); ok && save != nil {
				return string(save.EffectiveProfile())
			}
			return "main"
		})
	}
	if displayNames != nil {
		interfaces.SetDisplayNames(
			func(username string) (string, string, bool) {
				entry, ok := displayNames.EntryOf(username)
				if !ok {
					return "", "", false
				}
				return entry.Name, displayNames.PreviousNameOf(username, time.Now()), true
			},
			func(username string) string {
				return displayNames.PreviousNameOf(username, time.Now())
			},
			func(name string) (string, bool) {
				return displayNames.OwnerOf(name, time.Now())
			},
			func(name string) (string, bool) {
				return displayNames.Resolve(name, time.Now())
			},
		)
	}
	if punishment != nil {
		interfaces.SetMutedSource(func(p *game.Player) bool {
			return punishment.Muted(p.Username)
		})
	}
	if saves != nil {
		interfaces.SetOfflineChannelProfile(func(username string) (interfaces.OfflineChannelProfile, bool) {
			save, err := saves.Load(username, persist.ProfileMain)
			if err != nil || save == nil {
				return interfaces.OfflineChannelProfile{}, false
			}
			profile := interfaces.OfflineChannelProfile{
				ChannelName: save.FriendsChatChannelName,
				EntryRank:   save.FriendsChatEntryRank,
				TalkRank:    save.FriendsChatTalkRank,
				KickRank:    save.FriendsChatKickRank,
				FriendRanks: map[int64]int{},
			}
			for _, hash := range save.Friends {
				if value, err := strconv.ParseInt(hash, 10, 64); err == nil {
					profile.Friends = append(profile.Friends, value)
				}
			}
			for _, hash := range save.Ignores {
				if value, err := strconv.ParseInt(hash, 10, 64); err == nil {
					profile.Ignores = append(profile.Ignores, value)
				}
			}
			for hash, rank := range save.FriendRanks {
				if value, err := strconv.ParseInt(hash, 10, 64); err == nil {
					profile.FriendRanks[value] = rank
				}
			}
			return profile, true
		})
	}
}
