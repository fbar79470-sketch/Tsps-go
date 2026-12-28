package guilds

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// MythsGuild (areas/MythsGuild.plugin.js, members): the
// Mythic Statue down to the basement and the guild dog's
// Pet. MythsGuildBarrier (areas/MythsGuildBarrier.plugin.js,
// members): the magical barriers, open after Dragon Slayer
// II — unregistered in Go quests yet, so the quest query
// answers incomplete and every barrier refuses until DS2
// lands (upstream's answer for an incomplete quest).
const (
	mythsBasementX = 1937
	mythsBasementY = 9008
	mythsBasementZ = 1
	guildDogID     = 8041
	dogLine        = "Who's a good doggy!"
	dogAnswer      = "She gives you a look of appreciation."
	petAnimation   = 827 // human_pickupfloor

	barrierQuest       = "Dragon Slayer II"
	barrierPassMessage = "You pass through the barrier."
	barrierRefused     = "You need to complete Dragon Slayer II to pass through the barrier."
	barrierFaceTicks   = 1
)

// barrierLocIDs are the three barrier locs: bridge, dungeon
// and Lithkren Vault.
var barrierLocIDs = map[int]bool{
	31616: true, // ds2_guild_bridge_entrance
	31617: true, // ds2_guild_dungeon_entrance
	32153: true, // ds2_lithkren_vault_barrier
}

func (s *state) mythsEnterBasement(event *plugins.ObjectInteractionEvent) bool {
	game.MovePlayerTo(event.Player, game.Location{X: mythsBasementX, Y: mythsBasementY, Z: mythsBasementZ})
	return true
}

// mythsPetDog: another Dog has its own handler, so anything
// that is not this one declines.
func (s *state) mythsPetDog(event *plugins.NpcInteractionEvent) bool {
	if event.NpcID != guildDogID {
		return false
	}
	player := event.Player
	player.PerformAnimation(petAnimation, 0)
	player.ForceChat(dogLine)
	player.SendMessage(dogAnswer)
	return true
}

// barrierAcross is the tile beyond a 1x1 barrier for a
// player standing beside it on a side (not a corner).
func barrierAcross(barrier, from game.Location) (game.Location, bool) {
	if from.Z != barrier.Z {
		return game.Location{}, false
	}
	dx, dy := barrier.X-from.X, barrier.Y-from.Y
	if abs(dx)+abs(dy) != 1 {
		return game.Location{}, false
	}
	return game.Location{X: barrier.X + dx, Y: barrier.Y + dy, Z: barrier.Z}, true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *state) barrierQuestComplete(player *game.Player) bool {
	req := &game.QuestStateRequest{Player: player, Key: barrierQuest}
	s.emitEvent("quest:is-complete", req)
	return req.Complete
}

func (s *state) mythsBarrierPass(event *plugins.ObjectInteractionEvent) bool {
	if !barrierLocIDs[event.ObjectID] {
		return false
	}
	player := event.Player
	if agility.IsBusy(player) {
		return true
	}
	if !s.barrierQuestComplete(player) {
		player.SendMessage(barrierRefused)
		return true
	}
	barrier := event.Object.Location()
	to, ok := barrierAcross(barrier, player.Location())
	if !ok {
		return true
	}
	agility.RunObstacle(player, event.Object, []agility.ObstacleStep{
		agility.FaceStep(barrier),
		agility.WaitStep(barrierFaceTicks),
		agility.SpamStep(barrierPassMessage),
		agility.TeleStep(to),
	}, false)
	return true
}

// MythsGuildPlugin is the registered MythsGuild plugin.
var MythsGuildPlugin = plugins.Plugin{
	Name:        "MythsGuild",
	Description: "The Myths' Guild's statue down to its basement, and the guild dog's Pet.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnObjectInteractionNamed("Mythic Statue", map[string]plugins.ObjectInteractionHandler{
			"Enter": shared.mythsEnterBasement,
		})
		api.OnNpcInteraction("Dog", map[string]plugins.NpcInteractionHandler{
			"Pet": shared.mythsPetDog,
		})
	},
}

// MythsGuildBarrierPlugin is the registered barrier plugin.
var MythsGuildBarrierPlugin = plugins.Plugin{
	Name:        "MythsGuildBarrier",
	Description: "The Myths' Guild magical barriers (bridge and basement) and the Lithkren Vault barriers: open after Dragon Slayer II.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnObjectInteractionNamed("Magical Barrier", map[string]plugins.ObjectInteractionHandler{
			"Pass": shared.mythsBarrierPass,
		})
		api.OnObjectInteractionNamed("Barrier", map[string]plugins.ObjectInteractionHandler{
			"Pass": shared.mythsBarrierPass,
		})
	},
}

func init() {
	plugins.Register(MythsGuildPlugin)
	plugins.Register(MythsGuildBarrierPlugin)
}
