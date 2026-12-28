package interfaces

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// HitpointsXpRate, WorldMapPlayers, WorldMapPosition
// (Phase 88 batch 2).

var (
	hpRateSent   = map[*game.Player]float64{}
	mapDotTicks  = map[*game.Player]int{}
	openMaps     = map[*game.Player]*openMapState{}
	boatMapQueue = map[*game.Player]bool{}
)

type openMapState struct {
	ticks int
	last  *game.Location
}

func sendHitpointsRate(p *game.Player, rate float64) {
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 {
		return
	}
	shared.mu.Lock()
	if hpRateSent[p] == rate {
		shared.mu.Unlock()
		return
	}
	hpRateSent[p] = rate
	shared.mu.Unlock()
	if s := senderOf(p); s != nil {
		s.SendContentData("server", []protocol.ContentDataset{
			{Key: "hitpointsXpRate", Rows: []any{rate}},
		})
	}
}

// HitpointsXpRatePlugin is HitpointsXpRate.plugin.js.
var HitpointsXpRatePlugin = plugins.Plugin{
	Name: "Hitpoints XP Rate",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.mu.Lock()
			delete(hpRateSent, event.Player)
			shared.mu.Unlock()
			sendHitpointsRate(event.Player, shared.experienceMultiplier())
		})
		api.OnCustomEvent("skills:experience-gained", func(payload any) {
			gained, ok := payload.(game.SkillsExperienceGainedPayload)
			if ok && gained.Multiplied && gained.Skill == game.SkillHitpoints {
				sendHitpointsRate(gained.Player, gained.Rate)
			}
		})
	},
}

// WorldMapPlayersPlugin is WorldMapPlayers.plugin.js.
var WorldMapPlayersPlugin = plugins.Plugin{
	Name:        "World Map Players",
	Description: "Gives admins a live dot on the world map for every online player, with bots marked differently, refreshed every few ticks.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			p := event.Player
			s := senderOf(p)
			if s == nil || !s.IsWorldMapOpen() || !shared.hasAdminRights(p) {
				shared.mu.Lock()
				delete(mapDotTicks, p)
				shared.mu.Unlock()
				return
			}
			shared.mu.Lock()
			tick := mapDotTicks[p]
			mapDotTicks[p] = tick + 1
			shared.mu.Unlock()
			if tick%4 != 0 {
				return
			}
			rows := []any{}
			for _, other := range shared.players() {
				loc := other.Location()
				bot := 0
				if other.IsPlayerBot() {
					bot = 1
				}
				rows = append(rows, []any{loc.X, loc.Y, loc.Z, bot})
			}
			s.SendContentData("server", []protocol.ContentDataset{
				{Key: "worldMapPlayers", Rows: rows},
			})
		})
	},
}

func sendMapPosition(p *game.Player, loc game.Location) {
	s := senderOf(p)
	if s == nil {
		return
	}
	packed := packMapCoord(loc)
	if packed != s.GetWorldMapPosition() {
		s.SendWorldMapPosition(loc)
	}
}

// packMapCoord is packWorldMapCoord (WorldMapProtocol.ts).
func packMapCoord(loc game.Location) int {
	level := clampInt(loc.Z, 0, 3)
	return (level << 28) | ((loc.X & 0x3fff) << 14) | (loc.Y & 0x3fff)
}

func sendBoatMapPositions() {
	shared.mu.Lock()
	queued := make([]*game.Player, 0, len(boatMapQueue))
	for p := range boatMapQueue {
		queued = append(queued, p)
	}
	boatMapQueue = map[*game.Player]bool{}
	boatTile := shared.boatTile
	shared.mu.Unlock()
	if boatTile == nil {
		return
	}
	for _, p := range queued {
		if tile, aboard := boatTile(p); aboard {
			if s := senderOf(p); s != nil && s.IsWorldMapOpen() {
				sendMapPosition(p, tile)
			}
		}
	}
}

// WorldMapPositionPlugin is WorldMapPosition.plugin.js.
// The boat leg registers through the injected after-tick
// source at first use (BoatManager.onAfterTick).
var WorldMapPositionPlugin = plugins.Plugin{
	Name:        "WorldMapPosition",
	Description: "Keeps the world map's player marker up to date while the map is open, on land or aboard a boat.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		shared.mu.Lock()
		shared.worldMapPositionLoaded = true
		afterTick := shared.boatAfterTick
		shared.mu.Unlock()
		if afterTick != nil {
			afterTick(sendBoatMapPositions)
		}
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			p := event.Player
			s := senderOf(p)
			if s == nil || !s.IsWorldMapOpen() {
				shared.mu.Lock()
				delete(openMaps, p)
				shared.mu.Unlock()
				return
			}
			shared.mu.Lock()
			state := openMaps[p]
			if state == nil {
				state = &openMapState{ticks: -1}
				openMaps[p] = state
			}
			tickStart := state.last
			loc := p.Location()
			state.last = &loc
			state.ticks++
			due := state.ticks%3 == 0
			boatTile := shared.boatTile
			shared.mu.Unlock()
			if !due {
				return
			}
			if boatTile != nil {
				if _, aboard := boatTile(p); aboard {
					shared.mu.Lock()
					boatMapQueue[p] = true
					shared.mu.Unlock()
					return
				}
			}
			if tickStart != nil {
				sendMapPosition(p, *tickStart)
			}
		})
	},
}
