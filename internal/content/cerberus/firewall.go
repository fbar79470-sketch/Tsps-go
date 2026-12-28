package cerberus

// firewall.go is FireWall.Cerberus.js: three Flames close
// the arena between its entrance and Cerberus as she
// stands for a fight, and go as she despawns after her
// death (or when the arena empties and she sits). The
// flames are solid; Pass or Quick Pass crosses one,
// taking 5 damage each way. Pass does what Quick Pass
// does (no capture of Pass upstream).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	fireWallShape    = 10
	fireWallRotation = 3
	fireWallDamage   = 5
)

// objectManager resolves the object registry lazily, the
// mining precedent; objectsFn overrides it in tests.
func (s *state) objectManager() plugins.ObjectManagerAPI {
	if s.objectsFn != nil {
		return s.objectsFn()
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

// placeFireWall stands the arena's flames (place). A
// wall already up stays.
func (s *state) placeFireWall(a *arena) {
	if a == nil || len(a.fireWall) > 0 || s.tables == nil {
		return
	}
	objects := s.objectManager()
	if objects == nil {
		return
	}
	for _, tile := range a.def.flames {
		flame := game.NewGameObject(s.tables.Flames, tile,
			fireWallShape, fireWallRotation, nil)
		objects.Register(flame, true)
		a.fireWall = append(a.fireWall, flame)
	}
}

// clearFireWall takes the arena's flames down (clear).
func (s *state) clearFireWall(a *arena) {
	if a == nil || len(a.fireWall) == 0 {
		return
	}
	flames := a.fireWall
	a.fireWall = nil
	if objects := s.objectManager(); objects != nil {
		for _, flame := range flames {
			objects.Deregister(flame, true)
		}
	}
}

// arenaOfFlame is arenaOfFlame: the arena whose wall has
// a flame on this tile, or nil.
func (s *state) arenaOfFlame(at game.Location) *arena {
	for _, a := range s.arenas {
		for _, tile := range a.def.flames {
			if tile.X == at.X && tile.Y == at.Y && at.Z == 0 {
				return a
			}
		}
	}
	return nil
}

// fireWallFarTile is crossing's far side: one tile
// beyond the flame, away from the player.
func fireWallFarTile(player *game.Player, flame game.Location) game.Location {
	dy := -1
	if player.Location().Y < flame.Y {
		dy = 1
	}
	return game.Location{X: flame.X, Y: flame.Y + dy, Z: 0}
}

// passFireWall is pass: Pass / Quick Pass on a flame
// steps the player over it to the far tile (the runner's
// two-tile tick upstream; queued steps here), taking the
// burn as they cross.
func (s *state) passFireWall(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s.tables == nil ||
		event.ObjectID != s.tables.Flames {
		return false
	}
	if s.arenaOfFlame(event.Location) == nil {
		return false
	}
	player := event.Player
	far := fireWallFarTile(player, event.Location)
	s.later(1, func() {
		if !player.IsRegistered() {
			return
		}
		if queue := player.MovementQueue(); queue != nil {
			queue.Reset(true)
			queue.AddSteps(far)
		}
	})
	s.later(2, func() {
		if player.IsRegistered() &&
			player.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
			hurtPlayer(player, fireWallDamage)
		}
	})
	return true
}
