package agility

import (
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// hooks.go — the entry-plugin hook registration, ported from
// Agility.plugin.js register (lines 819-843), in TS order:
// Grace's toggle, the object route, the first click over all
// indexed object ids, the option interactions by object name,
// the ladders claim, the Agility Trainer hand-in, the tile
// obstacle area, the teleport block, the run-energy pause,
// logout (obstacle fast-forward, mark pause), login (mark
// resume, pyramid sync), the per-tick pyramid-top clear, and
// the taken-item credits.

// registerHooks attaches every Agility hook to the hub api.
// With no tables installed it registers nothing (the
// no-definitions degradation: handlers would have nothing
// to look up).
func (s *shared) registerHooks() {
	if s.api == nil {
		return
	}
	api := s.api
	api.OnNpcInteraction("Grace", map[string]plugins.NpcInteractionHandler{
		"Toggle Counter": s.toggleLapCounter,
	})
	api.OnObjectRoute(s.routeToObstacle)
	if len(s.indexedObjectIDs()) > 0 {
		api.OnObjectFirstClick(s.indexedObjectIDs(), s.operateObstacle)
	}
	s.registerOptionInteractions(api)
	api.OnCustomEvent(LaddersClimbEventName, s.claimLadderObstacle)
	api.OnNpcInteraction("Agility Trainer", map[string]plugins.NpcInteractionHandler{
		"Give-Stick": s.operateNpcObstacle,
	})
	if area := s.tileObstacleArea(); area != nil {
		api.RegisterArea(area)
	}
	api.OnCanTeleport(s.blockTeleportMidObstacle)
	api.RegisterRunEnergyRestoreModifier(s.pauseEnergyRecoveryMidObstacle)
	api.OnPlayerLogout(s.finishObstacleOnLogout)
	api.OnPlayerLogout(s.pauseMarksOnLogout)
	api.OnPlayerLogin(s.resumeMarksOnLogin)
	api.OnPlayerLogin(s.syncPyramidTop)
	api.OnPlayerLogin(s.syncPyramidLevel)
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		if event != nil {
			s.clearPyramidTop(event.Player)
		}
	})
	api.OnCustomEvent(GroundItemsTakenEventName, s.creditMarkTaken)
	api.OnCustomEvent(CourseFindTakenEventName, s.courseFindTaken)
	s.registerAgilityScoreboard246(api)
}

// indexedObjectIDs is every indexed object id (course
// obstacles and shortcuts), sorted, for the first-click
// registration (Agility.plugin.js:827:
// [...OBSTACLES_BY_OBJECT.keys()] — buildIndex indexes
// shortcuts into the same map).
func (s *shared) indexedObjectIDs() []int {
	if s.tables == nil {
		return nil
	}
	seen := map[int]bool{}
	for id := range s.tables.ByObject {
		seen[id] = true
	}
	for id := range s.tables.ByShortcutObject {
		seen[id] = true
	}
	ids := make([]int, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// registerOptionInteractions registers the named option
// interactions (Agility.plugin.js registerOptionInteractions):
// every indexed obstacle with an option, grouped by the
// object's cache name, each option handled by operateObstacle.
// A "null" or unknown name is skipped (the cache has no name
// for the id).
func (s *shared) registerOptionInteractions(api *plugins.Api) {
	if s.tables == nil || api == nil {
		return
	}
	handlersByName := map[string]map[string]plugins.ObjectInteractionHandler{}
	add := func(objectID int, option string) {
		if option == "" {
			return
		}
		name := s.tables.ObjectNames[objectID]
		if name == "" || name == "null" {
			return
		}
		handlers, ok := handlersByName[name]
		if !ok {
			handlers = map[string]plugins.ObjectInteractionHandler{}
			handlersByName[name] = handlers
		}
		handlers[option] = s.operateObstacle
	}
	for id, entries := range s.tables.ByObject {
		for _, entry := range entries {
			add(id, entry.Option)
		}
	}
	for id, entries := range s.tables.ByShortcutObject {
		for _, entry := range entries {
			add(id, entry.Option)
		}
	}
	names := make([]string, 0, len(handlersByName))
	for name := range handlersByName {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		api.OnObjectInteractionNamed(name, handlersByName[name])
	}
}

// tileObstacleArea is every tile obstacle's tiles as one Area
// (Agility.plugin.js createTileObstacleArea): one 1x1 boundary
// per tile, so only players standing on one are asked. The
// process hook plays the tile obstacle; leaving clears the
// player's last-stepped tile.
func (s *shared) tileObstacleArea() *game.Area {
	if s.tables == nil || len(s.tables.ByTile) == 0 {
		return nil
	}
	tiles := make([]game.Location, 0, len(s.tables.ByTile))
	for tile := range s.tables.ByTile {
		tiles = append(tiles, tile)
	}
	sort.Slice(tiles, func(i, j int) bool {
		if tiles[i].X != tiles[j].X {
			return tiles[i].X < tiles[j].X
		}
		if tiles[i].Y != tiles[j].Y {
			return tiles[i].Y < tiles[j].Y
		}
		return tiles[i].Z < tiles[j].Z
	})
	boundaries := make([]game.Boundary, 0, len(tiles))
	for _, tile := range tiles {
		boundaries = append(boundaries, game.NewBoundary(tile.X, tile.X, tile.Y, tile.Y, tile.Z))
	}
	area := game.NewArea("agility-tile-obstacles", boundaries)
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.stepOntoTile(actor.AsPlayer())
		}
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.IsPlayer() {
			delete(s.lastTile, actor.AsPlayer())
		}
	}
	return area
}
