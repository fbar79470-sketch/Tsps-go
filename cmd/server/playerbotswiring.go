package main

// playerbotswiring.go installs the PlayerBots seams (Phase
// 125 slice 1): the sessionless IsBot factory (PestControl
// precedent) and the world player list. Bots spawn only when
// pluginConfig "PlayerBots:ai" enables them; model keys come
// from the environment, never here.

import (
	"log"

	"tsps-go/internal/cache"
	"tsps-go/internal/content/playerbots"
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

func installPlayerBotsWiring(hub *plugins.Hub, world *game.World, itemDefs game.ItemDefinitionSource, defs *cache.CacheDefinitions, logger *log.Logger) {
	playerbots.SetLogger(logger.Printf)
	playerbots.SetSpawnSeam(func(username string, loc game.Location) *game.Player {
		bot := game.NewPlayer(username, loc)
		bot.IsBot = true
		bot.DisplayName = username
		if itemDefs != nil {
			bot.SetItemDefinitions(itemDefs)
		}
		if hub != nil {
			bot.EmitCustomEvent = hub.EmitCustomEvent
		}
		world.QueueAddPlayer(bot)
		return bot
	}, world.Players().All)
	playerbots.SetDespawnSeam(func(p *game.Player) {
		world.QueueRemovePlayer(p.GetIndex())
	})
	playerbots.SetNpcSeam(func(loc game.Location, radius int) []playerbots.SpotNPC {
		var out []playerbots.SpotNPC
		for _, npc := range world.NPCsNear(loc, radius, nil) {
			spot := playerbots.SpotNPC{NPC: npc}
			if defs != nil {
				if def := defs.GetNpc(npc.ContentID()); def != nil {
					spot.Name = def.Name
					spot.Actions = def.Actions
				}
			}
			out = append(out, spot)
		}
		return out
	})
}
