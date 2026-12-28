package main

// playerbotswiring.go installs the PlayerBots seams (Phase
// 125 slice 1; slice 4 item resolver + NPC combat level): the sessionless IsBot factory (PestControl
// precedent) and the world player list. Bots spawn only when
// pluginConfig "PlayerBots:ai" enables them; model keys come
// from the environment, never here.

import (
	"log"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/playerbots"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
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
	playerbots.SetItemResolver(func(key string) int {
		if defs == nil {
			return 0
		}
		if id, ok, _ := defs.GetObjId(key); ok {
			return id
		}
		return 0
	})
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
					spot.CombatLevel = def.CombatLevel
				}
			}
			out = append(out, spot)
		}
		return out
	})
}
