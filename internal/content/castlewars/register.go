package castlewars

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var shared = newState()

func init() { plugins.Register(Plugin) }

// Plugin is the registered CastleWars plugin value
// (CastleWars.plugin.js: members content, seedBots config,
// dependsOn Food/Mining/Ladders/Potions/Omnishop).
var Plugin = shared.plugin()

// SetFoodChecker installs the Food plugin's isFoodItem check
// used by the entry refusal (coordinator wiring; consumables
// has no exported checker yet).
func SetFoodChecker(fn func(p *game.Player, itemID int) bool) {
	shared.isFood = fn
}

// SetBotSeams installs the Castle Wars bot seams
// (coordinator wiring, the playerbots precedent): spawn
// creates a sessionless IsBot player at loc, despawn
// removes one from the world, players lists the world.
// A nil spawn is fail-closed: no bots seed or populate.
func SetBotSeams(spawn func(username string, loc game.Location) *game.Player,
	despawn func(p *game.Player), players func() []*game.Player) {
	shared.botSpawn = spawn
	shared.botDespawn = despawn
	shared.botPlayers = players
}

func (s *state) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "CastleWars",
		Description: "Adds the Castle Wars team minigame, with its shared match state and one unit for each part of the game.",
		Members:     true,
		DependsOn:   []string{"Food", "Mining", "Ladders", "Potions", "Omnishop"},
		Config: map[string]plugins.ConfigDeclaration{
			seedBotsConfigKey: {
				Type: "boolean", Label: "Seed Castle Wars with bots",
				Default: false, HasDefault: true,
				Help: "Development aid: fills the lobby with bots. Leave off so production lobbies are players only.",
			},
		},
		Register: s.register,
	}
}

// register wires the lobby/areas units, then worker B's game
// and flags units when their hooks are assigned.
func (s *state) register(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	api.PersistAttribute(combatXPDisabledAttr, false)
	s.registerAreas(api)
	api.OnObjectInteraction(s.onObject)
	// Lanthus: Talk-to opens the practice settings, Trade
	// the reward shop, Disable-XP the combat XP toggle.
	api.OnNpcInteraction("Lanthus", map[string]plugins.NpcInteractionHandler{
		"Talk-to":    s.openSettingsFromLanthus,
		"Trade":      s.openRewardShop,
		"Disable-XP": s.toggleCombatExperience,
	})
	// Login-inside, logout/disconnect cleanup and team-colour
	// equip protection are worker B's hooks (game.go
	// cwRegisterGame); the lobby helpers they share
	// (restoreLoginInside/playerGone/protectTeamColours) stay
	// in lobby.go.
	if s.registerGame != nil {
		s.registerGame(api)
	}
	if s.registerFlags != nil {
		s.registerFlags(api)
	}
	if s.registerMechanics != nil {
		s.registerMechanics(api)
	}
	if s.registerSupplies != nil {
		s.registerSupplies(api)
	}
	if s.registerBots != nil {
		s.registerBots(api)
	}
}
