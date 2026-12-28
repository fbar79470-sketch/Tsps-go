package main

// pestcontrolwiring.go installs the Pest Control seams (Phase
// 93): the lander bot factory (PlayerBots is unported, so bots
// are sessionless IsBot players with a fixed melee loadout
// scaled to the boat, instead of upstream's generated PvP
// loadout), the world player list, and the bot logout path.

import (
	"osrs-go-server/internal/content/pestcontrol"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func installPestControlWiring(hub *plugins.Hub, world *game.World, itemDefs game.ItemDefinitionSource) {
	pestcontrol.SetWorldSeams(world.Players().All, nil)
	pestcontrol.SetBotLogout(func(p *game.Player) {
		if p != nil && p.IsRegistered() {
			world.QueueRemovePlayer(p.GetIndex())
		}
	})
	pestcontrol.SetBotFactory(func(username string, loc game.Location, boatKey string, boatLevel int) *game.Player {
		bot := game.NewPlayer(username, loc)
		bot.IsBot = true
		bot.DisplayName = username
		if itemDefs != nil {
			bot.SetItemDefinitions(itemDefs)
		}
		if hub != nil {
			bot.EmitCustomEvent = hub.EmitCustomEvent
		}
		stat := boatLevel
		if stat < 60 {
			stat = 60
		}
		if stat > 99 {
			stat = 99
		}
		for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
			game.SkillHitpoints, game.SkillRanged, game.SkillMagic} {
			bot.Skills().SetLevel(skill, stat)
		}
		bot.Skills().SetLevel(game.SkillPrayer, 70)
		equipment := map[int]int{
			game.HeadSlot:   10828, // Helm of neitiznot
			game.CapeSlot:   6568,  // Obsidian cape
			game.AmuletSlot: 6585,  // Amulet of fury
			game.WeaponSlot: 4151,  // Abyssal whip
			game.BodySlot:   10551, // Fighter torso
			game.ShieldSlot: 12954, // Dragon defender
			game.LegSlot:    4087,  // Dragon platelegs
			game.HandsSlot:  7462,  // Barrows gloves
			game.FeetSlot:   11840, // Dragon boots
			game.RingSlot:   2550,  // Ring of recoil
		}
		for slot, id := range equipment {
			bot.Equipment().Set(slot, game.NewItem(id, 1))
		}
		bot.Inventory().Adds(385, 10) // Sharks
		world.QueueAddPlayer(bot)
		return bot
	})
}
