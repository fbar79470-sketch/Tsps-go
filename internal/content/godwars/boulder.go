package godwars

// boulder.go is WildernessGodWarsBoulder.plugin.js: the
// boulder in the Wilderness God Wars hallway, moved aside at
// 60 Strength. The cavern side pays 5.5 Strength XP.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	wildernessBoulderNPC      = 6621
	wildernessBoulderStrength = 60
	wildernessBoulderXPTenths = 55 // 5.5 XP, in tenths
	wildernessBoulderHallwayX = 3052
	wildernessBoulderCavernX  = 3055
	wildernessBoulderY        = 10165
	wildernessBoulderZ        = 3
)

func (s *state) boulderPlugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "WildernessGodWarsBoulder",
		Description: "The boulder blocking the Wilderness God Wars hallway, moved aside at 60 Strength.",
		Members:     true,
		Register: func(api *plugins.Api) {
			s.api = api
			s.emit = api.EmitCustomEvent
			api.OnNpcClick([]int{wildernessBoulderNPC}, 1, s.moveWildernessBoulder)
		},
	}
}

// moveWildernessBoulder is the boulder's Move option: one move
// a tick, 60 Strength (boostable), XP only going in.
func (s *state) moveWildernessBoulder(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	cycle := s.cycle()
	if last, moved := s.lastBoulderMove[player]; moved && last == cycle {
		return true
	}
	if skillLevel(player, game.SkillStrength) < wildernessBoulderStrength {
		player.SendMessage("You need a Strength level of 60 to move this boulder.")
		return true
	}
	s.lastBoulderMove[player] = cycle
	player.SendMessage("You move the boulder aside and slip past.")
	if player.Location().X >= wildernessBoulderCavernX {
		if skills := player.Skills(); skills != nil {
			skills.AddExperiences(game.SkillStrength, wildernessBoulderXPTenths)
		}
		game.MovePlayerTo(player, game.Location{X: wildernessBoulderHallwayX, Y: wildernessBoulderY, Z: wildernessBoulderZ})
	} else {
		game.MovePlayerTo(player, game.Location{X: wildernessBoulderCavernX, Y: wildernessBoulderY, Z: wildernessBoulderZ})
	}
	return true
}
