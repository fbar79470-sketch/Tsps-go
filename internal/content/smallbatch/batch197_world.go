package smallbatch

// Phase 197 minigame entries: TempleTrekking,
// BrimhavenAgilityArena, MasteringMixology,
// BarbarianAssault, HallowedSepulchre, Tempoross,
// Gauntlet.
//
// BarbarianAssault emits barbarian-assault:wave-complete
// and -granite-body-bought (the Kandarin diary listened,
// nothing emitted).
//
// Named gaps: minigame cores only (private instances,
// HUDs/scoreboards, group matchmaking, exact obstacle/
// hazard scripts, mixology order interface chatbox-driven,
// Tempoross sea simulation, Gauntlet maze generation).
// None live/phone-verified.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- TempleTrekking -------------------------------------------------------

type trekFollower197 struct {
	name, difficulty string
	monsters         int
}

var trekFollowers197 = []trekFollower197{
	{"Fyiona Fray", "easy", 3}, {"Dalcian Fang", "easy", 3},
	{"Jayene Kliyn", "medium", 4}, {"Valantay Eppel", "medium", 4},
	{"Smiddi Ryak", "hard", 5}, {"Zachory Bragg", "hard", 5},
	{"Rolayne Twickit", "easy", 3}, {"Ksenia", "medium", 4},
	{"Flaygian Screwte", "hard", 5},
}

// trekRewardCount197: reward count scales with trek points
// between the token's low/high range (upstream formula).
func trekRewardCount197(points, low, high int) int {
	if points < 325 {
		points = 325
	}
	if points > 8000 {
		points = 8000
	}
	return low + (high-low)*(points-325)/(8000-325)
}

func trekToken197(difficulty string) int {
	switch difficulty {
	case "easy":
		return 10936 // blue
	case "medium":
		return 10934 // yellow
	default:
		return 10935 // red
	}
}

var TempleTrekkingPlugin = plugins.Plugin{
	Name:        "TempleTrekking",
	Description: "Adds Temple Trekking and the Burgh de Rott Ramble: escorting a follower between Burgh de Rott and Paterdomus, with events on the way and a reward token.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TempleTrekking", api)
		api.PersistAttribute("temple-trekking:trips", 0)
		api.PersistAttribute("temple-trekking:points", 0)
		registerTrek237(api)
		for _, follower := range trekFollowers197 {
			follower := follower
			api.OnNpcInteraction(follower.name,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						prompt194("TempleTrekking", p,
							"Escort "+follower.name+" ("+
								follower.difficulty+")?",
							"Yes, let's go", func() {
								p.SetAttribute("temple-trekking:follower",
									follower.name)
								p.SetAttribute("temple-trekking:difficulty",
									follower.difficulty)
								p.SetAttribute("temple-trekking:events", 0)
								// A fresh escort starts from zero: an
								// abandoned trek's persisted points
								// must not ghost into this one.
								p.SetAttribute("temple-trekking:points", 0)
								p.SendMessage("You set off through Mort Myre Swamp with " +
									follower.name + ".")
							},
							"No", func() {})
						return true
					},
				})
		}
		// Route events: paths, bridges, boats, trees.
		eventDone := func(p *game.Player, what string, points int) {
			if attrInt194(p, "temple-trekking:events") == 0 &&
				p.GetAttribute("temple-trekking:follower") == nil {
				return
			}
			events := attrInt194(p, "temple-trekking:events") + 1
			p.SetAttribute("temple-trekking:events", events)
			total := attrInt194(p, "temple-trekking:points") + points
			p.SetAttribute("temple-trekking:points", total)
			p.SendMessage(fmt.Sprintf(
				"You get past %s. (%d events, %d trek points)",
				what, events, total))
		}
		for _, object := range []string{
			"Path", "Broken bridge", "Fixed bridge",
			"Partially broken bridge", "Slightly broken bridge",
			"Boat", "Swamp tree", "Swamp tree branch", "Backpack"} {
			object := object
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Continue": func(event *plugins.ObjectInteractionEvent) bool {
						eventDone(event.Player, "the "+strings.ToLower(object), 500)
						return true
					},
					"Fix": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if !hasNamed195(p, "Plank") || !hasNamed195(p, "Hammer") {
							p.SendMessage("You need a plank and a hammer to fix the bridge.")
							return true
						}
						takeNamed195(p, "Plank", 1)
						eventDone(p, "the broken bridge", 500)
						return true
					},
					"Board": func(event *plugins.ObjectInteractionEvent) bool {
						eventDone(event.Player, "the boat crossing", 500)
						return true
					},
				})
		}
		// Arrival: hand in at either end for the token.
		finish := func(event *plugins.NpcInteractionEvent) bool {
			p := event.Player
			difficulty, _ := p.GetAttribute(
				"temple-trekking:difficulty").(string)
			if difficulty == "" {
				p.SendMessage("You aren't escorting anyone.")
				return true
			}
			points := attrInt194(p, "temple-trekking:points")
			if points < 325 {
				points = 325
			}
			p.SetAttribute("temple-trekking:token-points", points)
			trekPointsEarned237(p, points)
			give194(p, trekToken197(difficulty), 1)
			trips := attrInt194(p, "temple-trekking:trips") + 1
			p.SetAttribute("temple-trekking:trips", trips)
			p.SetAttribute("temple-trekking:follower", nil)
			p.SetAttribute("temple-trekking:difficulty", "")
			p.SetAttribute("temple-trekking:points", 0)
			p.SetAttribute("temple-trekking:events", 0)
			p.SendMessage("Many thanks for getting me safely here. Here's your reward token.")
			api.EmitCustomEvent("temple-trekking:completed",
				map[string]any{"player": p, "trips": trips,
					"points": points})
			return true
		}
		for _, npc := range []string{"Abidor Crank", "Hiylik Myna"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": finish,
				})
		}
		// Reward token exchange (chatbox core).
		api.OnItemActionNamed("Reward token",
			map[string]plugins.ItemActionHandler{
				"Exchange": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					points := attrInt194(p, "temple-trekking:token-points")
					type reward struct {
						name      string
						id        int
						low, high int
					}
					rewards := []reward{
						{"Pure essence", 7936, 50, 660},
						{"Bow string", 1777, 100, 300},
						{"Silver bar", 2355, 5, 150},
						{"Herb box", 11849, 1, 1},
					}
					pairs := []any{}
					for _, r := range rewards {
						r := r
						count := trekRewardCount197(points, r.low, r.high)
						pairs = append(pairs,
							fmt.Sprintf("%s x %d", r.name, count),
							func() {
								if take194(p, event.ItemID, 1) {
									give194(p, r.id, count)
									p.SendMessage("You exchange the token.")
								}
							})
					}
					prompt194("TempleTrekking", p,
						"Exchange the reward token for?", pairs...)
					return true
				},
			}, nil)
	},
}

// --- BrimhavenAgilityArena ------------------------------------------------

var brimhavenObstacles197 = map[string]struct {
	xp, level int
}{
	"Balancing rope":  {10, 1},
	"Log balance":     {12, 1},
	"Balancing ledge": {16, 1},
	"Monkey bars":     {14, 1},
	"Low wall":        {8, 1},
	"Rope swing":      {20, 1},
	"Plank":           {6, 1},
	"Pillar":          {18, 1},
	"Hand holds":      {22, 20},
	"Climbing rope":   {10, 1},
}

func inBrimhavenArena197(loc game.Location) bool {
	return inBounds194(loc, 2759, 2806, 9544, 9592, 3)
}

var BrimhavenAgilityArenaPlugin = plugins.Plugin{
	Name:        "BrimhavenAgilityArena",
	Description: "Adds the Brimhaven Agility Arena: pay Cap'n Izzy, tag the flashing pillar for tickets, and spend them at the dispenser.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BrimhavenAgilityArena", api)
		api.PersistAttribute("brimhaven-agility-arena:laps", 0)
		api.PersistAttribute("brimhaven-agility-arena:tickets", 0)
		registerBrimhaven235(api)
		api.OnNpcInteraction("Cap'n Izzy No-Beard",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !take194(p, 995, 200) {
						p.SendMessage("Cap'n Izzy: 200 coins to enter the arena, matey.")
						return true
					}
					p.SendMessage("You give Cap'n Izzy the 200 coin entrance fee.")
					p.SetLocation(game.Location{X: 2805, Y: 9590, Z: 3})
					return true
				},
				"Pay": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !take194(p, 995, 200) {
						p.SendMessage("You need 200 coins to enter.")
						return true
					}
					p.SetLocation(game.Location{X: 2805, Y: 9590, Z: 3})
					return true
				},
			})
		for name, obstacle := range brimhavenObstacles197 {
			name, obstacle := name, obstacle
			handlers := map[string]plugins.ObjectInteractionHandler{}
			for _, option := range []string{
				"Walk-across", "Cross", "Climb", "Swing-on",
				"Balance-across", "Tag", "Climb-over"} {
				handlers[option] = func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !inBrimhavenArena197(p.Location()) &&
						!inBrimhavenArena197(event.Location) {
						return false
					}
					if skillLevel194(p, game.SkillAgility) < obstacle.level {
						p.SendMessage(fmt.Sprintf(
							"You need an Agility level of %d for that.",
							obstacle.level))
						return true
					}
					xp := obstacle.xp
					if wearsAny195(p, game.HandsSlot,
						"karamja gloves 2", "karamja gloves 3",
						"karamja gloves 4") {
						xp = xp * 11 / 10
					}
					addXP194(p, game.SkillAgility, xp)
					if name == "Pillar" {
						laps := attrInt194(p,
							"brimhaven-agility-arena:laps") + 1
						p.SetAttribute("brimhaven-agility-arena:laps", laps)
						tickets := attrInt194(p,
							"brimhaven-agility-arena:tickets") + 1
						p.SetAttribute(
							"brimhaven-agility-arena:tickets", tickets)
						brimhavenTicketEarned235(p)
						p.SendMessage(fmt.Sprintf(
							"Your Agility Arena lap count is: %d.", laps))
						p.SendMessage("You have received an Agility Arena Ticket and Brimhaven Voucher!")
						api.EmitCustomEvent("diary:task", map[string]any{
							"player": p, "diary": "karamja",
							"task": "claim-a-ticket-from-the-agility-arena-in-brimhaven"})
					}
					return true
				}
			}
			api.OnObjectInteractionNamed(name, handlers)
		}
		api.OnObjectInteractionNamed("Ticket Dispenser",
			map[string]plugins.ObjectInteractionHandler{
				"Exchange": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					tickets := attrInt194(p,
						"brimhaven-agility-arena:tickets")
					if tickets <= 0 {
						p.SendMessage("You have no tickets to exchange.")
						return true
					}
					prompt194("BrimhavenAgilityArena", p,
						fmt.Sprintf("Spend tickets (%d)?", tickets),
						"Agility XP (240 per ticket)", func() {
							addXP194(p, game.SkillAgility, tickets*240)
							p.SetAttribute(
								"brimhaven-agility-arena:tickets", 0)
							p.SendMessage("You exchange your tickets for Agility XP.")
						},
						"Toadflax (3 tickets)", func() {
							if tickets < 3 {
								p.SendMessage("You need 3 tickets.")
								return
							}
							p.SetAttribute(
								"brimhaven-agility-arena:tickets", tickets-3)
							p.SendMessage("The dispenser gives you some toadflax.")
						},
						"Pirate's hook (800 tickets)", func() {
							if tickets < 800 {
								p.SendMessage("You need 800 tickets.")
								return
							}
							p.SetAttribute(
								"brimhaven-agility-arena:tickets", tickets-800)
							p.SendMessage("The dispenser gives you a pirate's hook.")
						})
					return true
				},
			})
	},
}

// --- MasteringMixology ----------------------------------------------------

type mixologyPotion197 struct {
	code, name string
	paste      [3]int // mox, aga, lye (letters)
	xp         int
	resin      [3]int
}

var mixologyPotions197 = []mixologyPotion197{
	{"MMM", "Mammoth-might mix", [3]int{3, 0, 0}, 190, [3]int{20, 0, 0}},
	{"MMA", "Mystic mana amalgam", [3]int{2, 1, 0}, 215, [3]int{20, 10, 0}},
	{"MML", "Marley's moonlight", [3]int{2, 0, 1}, 240, [3]int{20, 0, 10}},
	{"AAA", "Alco-augmentator", [3]int{0, 3, 0}, 190, [3]int{0, 20, 0}},
	{"AAM", "Azure aura mix", [3]int{1, 2, 0}, 265, [3]int{10, 20, 0}},
	{"AAL", "Aqualux amalgam", [3]int{0, 2, 1}, 290, [3]int{0, 20, 10}},
	{"LLL", "Liplack liquor", [3]int{0, 0, 3}, 190, [3]int{0, 0, 20}},
	{"LLM", "Megalite liquid", [3]int{1, 0, 2}, 315, [3]int{10, 0, 20}},
	{"LLA", "Anti-leech lotion", [3]int{0, 1, 2}, 340, [3]int{0, 10, 20}},
	{"MAL", "Mixalot", [3]int{1, 1, 1}, 365, [3]int{10, 10, 10}},
}

func mixologyPotionByCode197(code string) (mixologyPotion197, bool) {
	for _, potion := range mixologyPotions197 {
		if potion.code == strings.ToUpper(code) {
			return potion, true
		}
	}
	return mixologyPotion197{}, false
}

// mixologyOrder197: three standing orders rotate by day.
func mixologyOrders197(day int) []mixologyPotion197 {
	orders := make([]mixologyPotion197, 0, 3)
	for i := 0; i < 3; i++ {
		orders = append(orders,
			mixologyPotions197[(day+i*3)%len(mixologyPotions197)])
	}
	return orders
}

func mixologyResin197(p *game.Player) [3]int {
	return [3]int{
		attrInt194(p, "mastering-mixology:mox-resin"),
		attrInt194(p, "mastering-mixology:aga-resin"),
		attrInt194(p, "mastering-mixology:lye-resin"),
	}
}

var MasteringMixologyPlugin = plugins.Plugin{
	Name:        "MasteringMixology",
	Description: "Adds Mastering Mixology, the Herblore minigame in the Alchemical Society lab: refine herbs to paste, mix ordered potions, earn resin.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MasteringMixology", api)
		for _, reagent := range []string{"mox", "aga", "lye"} {
			api.PersistAttribute("mastering-mixology:"+reagent+"-paste", 0)
			api.PersistAttribute("mastering-mixology:"+reagent+"-resin", 0)
		}
		// Refiner: herbs/unfinished potions to paste.
		refine := map[string]struct {
			reagent string
			paste   int
		}{
			"Guam leaf": {"mox", 10}, "Marrentill": {"mox", 13},
			"Tarromin": {"mox", 15}, "Harralander": {"mox", 20},
			"Ranarr weed": {"lye", 26}, "Toadflax": {"lye", 32},
			"Irit leaf": {"aga", 30}, "Avantoe": {"lye", 30},
			"Kwuarm": {"lye", 33}, "Snapdragon": {"lye", 40},
			"Cadantine": {"aga", 34}, "Lantadyme": {"aga", 40},
			"Dwarf weed": {"aga", 42}, "Torstol": {"aga", 44},
		}
		api.OnObjectInteractionNamed("Aga refiner",
			map[string]plugins.ObjectInteractionHandler{
				"Refine": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					refined := 0
					if p.Inventory() != nil {
						for _, item := range p.Inventory().Items() {
							row, ok := refine[p.ItemName(item.ID())]
							if !ok {
								continue
							}
							attr := "mastering-mixology:" + row.reagent + "-paste"
							total := attrInt194(p, attr) + row.paste
							if total > 3000 {
								total = 3000
							}
							p.SetAttribute(attr, total)
							take194(p, item.ID(), 1)
							refined++
						}
					}
					p.SendMessage(fmt.Sprintf(
						"You refine %d herbs into paste.", refined))
					return true
				},
			})
		for _, station := range []string{
			"Mox mixer", "Aga mixer", "Lye mixer",
			"Agitator", "Retort", "Alembic", "Conveyor belt"} {
			api.OnObjectInteractionNamed(station,
				map[string]plugins.ObjectInteractionHandler{
					"Mix": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if skillLevel194(p, game.SkillHerblore) < 60 {
							p.SendMessage("You need a Herblore level of 60 to mix here.")
							return true
						}
						pairs := []any{}
						orders := mixologyOrders197(libraryDay197())
						for _, potion := range mixologyPotions197 {
							potion := potion
							ordered := false
							for _, order := range orders {
								if order.code == potion.code {
									ordered = true
								}
							}
							label := potion.name + " (" + potion.code + ")"
							if ordered {
								label += " — ordered"
							}
							pairs = append(pairs, label, func() {
								mixologyMix197(p, potion, ordered)
							})
						}
						prompt194("MasteringMixology", p,
							"Mix which potion?", pairs...)
						return true
					},
				})
		}
		api.OnItemActionNamed("Mixology lab notes",
			map[string]plugins.ItemActionHandler{
				"Read": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					resin := mixologyResin197(p)
					p.SendMessage(fmt.Sprintf(
						"Resin — Mox: %d, Aga: %d, Lye: %d.",
						resin[0], resin[1], resin[2]))
					return true
				},
			}, nil)
		api.OnObjectInteractionNamed("Staircase",
			map[string]plugins.ObjectInteractionHandler{
				"Climb-down": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if near196(p.Location(), 1394, 9331, 8) {
						p.SetLocation(game.Location{X: 1388, Y: 2918})
						return true
					}
					return false
				},
			})
	},
}

func mixologyMix197(p *game.Player, potion mixologyPotion197, ordered bool) {
	reagents := []string{"mox", "aga", "lye"}
	for i, letters := range potion.paste {
		need := letters * 10
		if attrInt194(p, "mastering-mixology:"+reagents[i]+"-paste") < need {
			p.SendMessage("You don't have enough " + reagents[i] + " paste.")
			return
		}
	}
	for i, letters := range potion.paste {
		attr := "mastering-mixology:" + reagents[i] + "-paste"
		p.SetAttribute(attr, attrInt194(p, attr)-letters*10)
	}
	xp := potion.xp
	if !ordered {
		xp /= 3
	}
	addXP194(p, game.SkillHerblore, xp)
	if ordered {
		for i, resin := range potion.resin {
			attr := "mastering-mixology:" + reagents[i] + "-resin"
			p.SetAttribute(attr, attrInt194(p, attr)+resin)
		}
		p.SendMessage("You mix the ordered " + potion.name + " and earn resin.")
	} else {
		p.SendMessage("You mix a " + potion.name + ".")
	}
}

// --- BarbarianAssault -----------------------------------------------------

var baRoles197 = []string{"attacker", "defender", "collector", "healer"}

func baPoints197(p *game.Player, role string) int {
	return attrInt194(p, "barbarian-assault:points-"+role)
}

func baAddPoints197(p *game.Player, role string, amount int) int {
	total := baPoints197(p, role) + amount
	if total < 0 {
		total = 0
	}
	p.SetAttribute("barbarian-assault:points-"+role, total)
	return total
}

// baWavePoints197: honour points for completing a wave.
func baWavePoints197(wave int) int {
	if wave < 1 {
		return 0
	}
	if wave > 10 {
		wave = 10
	}
	return 5 + wave*2
}

var BarbarianAssaultPlugin = plugins.Plugin{
	Name:        "BarbarianAssault",
	Description: "Runs Barbarian Assault: Commander Connad, the Outpost ladder, role assignment and the nine waves plus the final Queen wave in private arenas.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BarbarianAssault", api)
		registerBarbarianAssault228(api)
		for _, role := range baRoles197 {
			api.PersistAttribute("barbarian-assault:points-"+role, 0)
			api.PersistAttribute("barbarian-assault:level-"+role, 1)
		}
		api.PersistAttribute("barbarian-assault:queen-kills", 0)
		api.OnNpcInteraction("Commander Connad",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					for _, role := range baRoles197 {
						role := role
						pairs = append(pairs,
							"Play as "+role, func() {
								p.SetAttribute("barbarian-assault:role", role)
								p.SetAttribute("barbarian-assault:wave", 1)
								p.SetLocation(game.Location{
									X: 1889, Y: 5454})
								p.SendMessage("Wave 1 begins. Good luck, " + role + "!")
							})
					}
					prompt194("BarbarianAssault", p,
						"Choose your role", pairs...)
					return true
				},
			})
		// Wave completion via the horn/pool core: each use
		// completes the current wave for the player's role.
		completeWave := func(p *game.Player) {
			role, _ := p.GetAttribute("barbarian-assault:role").(string)
			wave := attrInt194(p, "barbarian-assault:wave")
			if role == "" || wave < 1 {
				p.SendMessage("You aren't in a Barbarian Assault game.")
				return
			}
			points := baWavePoints197(wave)
			baAddPoints197(p, role, points)
			api.EmitCustomEvent("barbarian-assault:wave-complete",
				map[string]any{"player": p, "wave": wave, "role": role})
			if wave >= 10 {
				kills := attrInt194(p, "barbarian-assault:queen-kills") + 1
				p.SetAttribute("barbarian-assault:queen-kills", kills)
				p.SetAttribute("barbarian-assault:wave", 0)
				p.SetAttribute("barbarian-assault:role", "")
				p.SendMessage("The Penance Queen is defeated! You earn bonus honour points.")
				baAddPoints197(p, role, 80)
				api.EmitCustomEvent("barbarian-assault:queen-kill",
					map[string]any{"player": p, "kills": kills})
				if randFloat197() < 1.0/1500 {
					api.EmitCustomEvent("pets:award", map[string]any{
						"player": p, "itemId": 12703,
						"source": "barbarian-assault", "awarded": false})
				}
				return
			}
			p.SetAttribute("barbarian-assault:wave", wave+1)
			p.SendMessage(fmt.Sprintf(
				"Wave %d complete! +%d honour points. Wave %d begins.",
				wave, points, wave+1))
		}
		for _, object := range []string{
			"Horn of glory", "Pool of refreshment", "Ladder"} {
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Use": func(event *plugins.ObjectInteractionEvent) bool {
						if !near196(event.Player.Location(), 1889, 5454, 60) &&
							!near196(event.Location, 1889, 5454, 60) {
							return false
						}
						completeWave(event.Player)
						return true
					},
				})
		}
		// Role levelling + granite body at the reward shop.
		api.OnNpcInteraction("Captain Cain",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					for _, role := range baRoles197 {
						role := role
						pairs = append(pairs,
							fmt.Sprintf("Level up %s (%d points)",
								role, baPoints197(p, role)),
							func() {
								level := attrInt194(p,
									"barbarian-assault:level-"+role)
								if level >= 5 {
									p.SendMessage("That role is already level 5.")
									return
								}
								cost := level * 200
								if baPoints197(p, role) < cost {
									p.SendMessage(fmt.Sprintf(
										"You need %d honour points.", cost))
									return
								}
								baAddPoints197(p, role, -cost)
								p.SetAttribute(
									"barbarian-assault:level-"+role, level+1)
								p.SendMessage(fmt.Sprintf(
									"Your %s level is now %d.", role, level+1))
								api.EmitCustomEvent(
									"barbarian-assault:role-levelled",
									map[string]any{"player": p,
										"role": role, "level": level + 1})
							})
					}
					pairs = append(pairs, "Buy granite body (95 points)",
						func() {
							for _, role := range baRoles197 {
								if baPoints197(p, role) >= 95 {
									baAddPoints197(p, role, -95)
									give194(p, graniteBody214, 1)
									p.SendMessage("You buy a granite body.")
									api.EmitCustomEvent(
										"barbarian-assault:granite-body-bought",
										map[string]any{"player": p})
									return
								}
							}
							p.SendMessage("You need 95 honour points in one role.")
						})
					prompt194("BarbarianAssault", p,
						"Barbarian Assault rewards", pairs...)
					return true
				},
			})
	},
}

// --- HallowedSepulchre ----------------------------------------------------

var hallowedFloors197 = []struct {
	floor, agility, xp int
}{
	{1, 52, 1000}, {2, 62, 2000}, {3, 72, 4000},
	{4, 82, 7000}, {5, 92, 12000},
}

func hallowedFloorFor197(agility int) int {
	floor := 0
	for _, row := range hallowedFloors197 {
		if agility >= row.agility {
			floor = row.floor
		}
	}
	return floor
}

// hallowedMarks197: Hallowed marks for a floor completion.
func hallowedMarks197(floor int, coffin bool) int {
	if floor < 1 || floor > 5 {
		return 0
	}
	marks := floor * 2
	if coffin {
		marks += floor
	}
	return marks
}

var HallowedSepulchrePlugin = plugins.Plugin{
	Name:        "HallowedSepulchre",
	Description: "Adds the Hallowed Sepulchre: the lobby under Darkmeyer and five timed floors of Agility obstacles, traps, coffins and obelisks.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("HallowedSepulchre", api)
		api.PersistAttribute("hallowed-sepulchre:marks", 0)
		api.PersistAttribute("hallowed-sepulchre:completions", 0)
		registerSepulchre234(api)
		enter := func(p *game.Player, floor int) {
			row := hallowedFloors197[floor-1]
			if skillLevel194(p, game.SkillAgility) < row.agility {
				p.SendMessage(fmt.Sprintf(
					"You need an Agility level of %d for floor %d.",
					row.agility, floor))
				return
			}
			p.SetAttribute("hallowed-sepulchre:floor", floor)
			p.SendMessage(fmt.Sprintf(
				"You enter floor %d of the Hallowed Sepulchre.", floor))
		}
		for _, object := range []string{
			"Portal", "Obelisk", "Coffin", "Hallowed coffin"} {
			object := object
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						floor := attrInt194(p, "hallowed-sepulchre:floor")
						if floor < 1 {
							enter(p, 1)
							return true
						}
						if floor >= 5 {
							p.SendMessage("There is no floor beyond this one.")
							return true
						}
						enter(p, floor+1)
						return true
					},
					"Search": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						floor := attrInt194(p, "hallowed-sepulchre:floor")
						if floor < 1 {
							return false
						}
						marks := hallowedMarks197(floor, object != "Obelisk")
						total := attrInt194(p, "hallowed-sepulchre:marks") + marks
						p.SetAttribute("hallowed-sepulchre:marks", total)
						addXP194(p, game.SkillAgility,
							hallowedFloors197[floor-1].xp/10)
						p.SendMessage(fmt.Sprintf(
							"You loot %d Hallowed marks. (%d total)",
							marks, total))
						return true
					},
					"Complete": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						floor := attrInt194(p, "hallowed-sepulchre:floor")
						if floor < 1 {
							return false
						}
						addXP194(p, game.SkillAgility,
							hallowedFloors197[floor-1].xp)
						done := attrInt194(p,
							"hallowed-sepulchre:completions") + 1
						p.SetAttribute("hallowed-sepulchre:completions", done)
						p.SetAttribute("hallowed-sepulchre:floor", 0)
						p.SendMessage(fmt.Sprintf(
							"You complete the Hallowed Sepulchre. (%d completions)",
							done))
						return true
					},
				})
		}
		api.OnItemActionNamed("Hallowed token",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"You have %d Hallowed marks.",
						attrInt194(p, "hallowed-sepulchre:marks")))
					return true
				},
			}, nil)
		api.OnItemActionNamed("Hallowed crystal shard",
			map[string]plugins.ItemActionHandler{
				"Teleport": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					if !take194(p, event.ItemID, 1) {
						return true
					}
					p.SetLocation(game.Location{X: 3650, Y: 3300})
					p.SendMessage("The shard teleports you to Darkmeyer.")
					return true
				},
			}, nil)
	},
}

// --- Tempoross ------------------------------------------------------------

// temporossPoints197: reward points for fish cooked/loaded.
func temporossPoints197(cooked, raw int) int {
	return cooked*15 + raw*10
}

func temporossReward197(points int, roll float64) string {
	switch {
	case roll < 0.01:
		return "Tackle box"
	case roll < 0.03:
		return "Fish barrel"
	case roll < 0.06:
		return "Tome of water (empty)"
	case roll < 0.12:
		return "Dragon harpoon"
	case points >= 4000:
		return "Reward casket"
	default:
		return "Reward casket"
	}
}

var TemporossPlugin = plugins.Plugin{
	Name:        "Tempoross",
	Description: "Adds Tempoross, the Spirit Anglers' cove: fish, cook, load the cannons, douse the fires and subdue the storm for reward permits.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Tempoross", api)
		registerTempoross231(api)
		api.PersistAttribute("tempoross:subdued", 0)
		api.PersistAttribute("tempoross:permits", 0)
		for _, npc := range []string{
			"Ferryman Nathwood", "Ferryman Sathwood", "Spirit Angler"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						prompt194("Tempoross", p, "Sail to Tempoross?",
							"Yes", func() {
								p.SetAttribute("tempoross:in-game", true)
								p.SetAttribute("tempoross:points", 0)
								p.SetAttribute("tempoross:energy", 100)
								p.SendMessage("The ferry sets sail for the cove. Fish, cook and load the cannons!")
							},
							"No", func() {})
						return true
					},
				})
		}
		act := func(p *game.Player, what string, points int) {
			if !attrBool194(p, "tempoross:in-game") {
				p.SendMessage("You aren't in a Tempoross game.")
				return
			}
			total := attrInt194(p, "tempoross:points") + points
			p.SetAttribute("tempoross:points", total)
			energy := attrInt194(p, "tempoross:energy") - 5
			p.SetAttribute("tempoross:energy", energy)
			p.SendMessage(fmt.Sprintf(
				"You %s. (%d points, Tempoross energy %d%%)",
				what, total, energy))
			if energy <= 0 {
				permits := total / 2000
				if permits < 1 {
					permits = 1
				}
				held := attrInt194(p, "tempoross:permits") + permits
				p.SetAttribute("tempoross:permits", held)
				subdued := attrInt194(p, "tempoross:subdued") + 1
				p.SetAttribute("tempoross:subdued", subdued)
				p.SetAttribute("tempoross:in-game", false)
				p.SendMessage(fmt.Sprintf(
					"Tempoross is subdued! You earn %d reward permits.",
					permits))
				api.EmitCustomEvent("tempoross:subdued",
					map[string]any{"player": p, "permits": permits})
				// Phase 213: byEvent CA monster.
				caCompletion213(api, p, "Tempoross", subdued)
			}
		}
		api.OnNpcInteraction("Fishing spot",
			map[string]plugins.NpcInteractionHandler{
				"Harpoon": func(event *plugins.NpcInteractionEvent) bool {
					if skillLevel194(event.Player, game.SkillFishing) < 35 {
						event.Player.SendMessage("You need a Fishing level of 35.")
						return true
					}
					addXP194(event.Player, game.SkillFishing, 50)
					act(event.Player, "harpoon a harpoonfish", 10)
					return true
				},
			})
		for object, row := range map[string]struct {
			what   string
			points int
		}{
			"Shrine":      {"cook harpoonfish at the shrine", 15},
			"Totem pole":  {"repair the totem pole", 20},
			"Mast":        {"repair the mast", 20},
			"Water pump":  {"fill buckets at the pump", 5},
			"Reward pool": {"fish from the reward pool", 0},
		} {
			object, row := object, row
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Use": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if object == "Reward pool" {
							permits := attrInt194(p, "tempoross:permits")
							if permits <= 0 {
								p.SendMessage("You have no reward permits.")
								return true
							}
							p.SetAttribute("tempoross:permits", permits-1)
							reward := temporossReward197(
								attrInt194(p, "tempoross:points"),
								randFloat197())
							p.SendMessage("You fish up: " + reward + ".")
							if reward == "Tackle box" ||
								reward == "Fish barrel" {
								// Storage containers land via
								// StorageItems names.
								p.SendMessage("It is added to your collection.")
							}
							return true
						}
						if object == "Shrine" {
							addXP194(p, game.SkillCooking, 50)
						}
						act(p, row.what, row.points)
						return true
					},
					"Cook": func(event *plugins.ObjectInteractionEvent) bool {
						addXP194(event.Player, game.SkillCooking, 50)
						act(event.Player, row.what, row.points)
						return true
					},
				})
		}
		api.OnItemActionNamed("Casket",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					if take194(p, event.ItemID, 1) {
						give194(p, 995, 5000)
						p.SendMessage("You open the casket and find some coins.")
					}
					return true
				},
			}, nil)
	},
}

// --- Gauntlet -------------------------------------------------------------

// gauntletPrepTicks197: preparation time by mode.
func gauntletPrepTicks197(corrupted bool) int {
	if corrupted {
		return 750
	}
	return 1000
}

// gauntletTier197: crystal armour tier from shards gathered.
func gauntletTier197(shards int) int {
	switch {
	case shards >= 60:
		return 3
	case shards >= 30:
		return 2
	case shards >= 10:
		return 1
	default:
		return 0
	}
}

var GauntletPlugin = plugins.Plugin{
	Name:        "Gauntlet",
	Description: "Adds the Gauntlet and Corrupted Gauntlet: the lobby under Prifddinas, the maze built for each run and the Crystalline Hunllef.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Gauntlet", api)
		api.PersistAttribute("gauntlet:completions", 0)
		api.PersistAttribute("gauntlet:corrupted-completions", 0)
		start := func(p *game.Player, corrupted bool) {
			mode := "Gauntlet"
			if corrupted {
				mode = "Corrupted Gauntlet"
			}
			p.SetAttribute("gauntlet:in-run", true)
			p.SetAttribute("gauntlet:corrupted", corrupted)
			p.SetAttribute("gauntlet:shards", 0)
			p.SetLocation(game.Location{X: 3032, Y: 6127, Z: 1})
			p.SendMessage(fmt.Sprintf(
				"You enter the %s. You have %d ticks to prepare.",
				mode, gauntletPrepTicks197(corrupted)))
			api.EmitCustomEvent("gauntlet:starting-kit",
				map[string]any{"player": p, "corrupted": corrupted})
		}
		for _, object := range []string{
			"Portal", "Corrupted portal", "Reward Chest",
			"Singing Bowl", "Node", "Range", "Water Pump",
			"Tool Storage", "Egniol Potions"} {
			object := object
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if !near196(p.Location(), 3032, 6127, 40) &&
							!near196(event.Location, 3032, 6127, 40) {
							return false
						}
						start(p, object == "Corrupted portal")
						return true
					},
					"Gather": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if !attrBool194(p, "gauntlet:in-run") {
							return false
						}
						shards := attrInt194(p, "gauntlet:shards") + 10
						p.SetAttribute("gauntlet:shards", shards)
						p.SendMessage(fmt.Sprintf(
							"You gather crystal shards. (%d, tier %d armour)",
							shards, gauntletTier197(shards)))
						return true
					},
					"Open": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if object != "Reward Chest" {
							return false
						}
						if attrInt194(p, "gauntlet:pending-reward") <= 0 {
							p.SendMessage("The chest is empty.")
							return true
						}
						p.SetAttribute("gauntlet:pending-reward", 0)
						give194(p, 995, 20000)
						if randFloat197() < 1.0/800 {
							api.EmitCustomEvent("pets:award",
								map[string]any{"player": p,
									"itemId":  23757,
									"source":  "gauntlet",
									"awarded": false})
						}
						p.SendMessage("You claim your Gauntlet reward.")
						return true
					},
				})
		}
		// Hunllef kill completes the run.
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			if !strings.Contains(name, "hunllef") {
				return
			}
			p := event.Killer
			if !attrBool194(p, "gauntlet:in-run") {
				return
			}
			corrupted := attrBool194(p, "gauntlet:corrupted")
			attr := "gauntlet:completions"
			if corrupted {
				attr = "gauntlet:corrupted-completions"
			}
			done := attrInt194(p, attr) + 1
			p.SetAttribute(attr, done)
			p.SetAttribute("gauntlet:in-run", false)
			p.SetAttribute("gauntlet:pending-reward", 1)
			p.SendMessage(fmt.Sprintf(
				"The Hunllef falls! Gauntlet completions: %d.", done))
			api.EmitCustomEvent("gauntlet:end", map[string]any{
				"player": p, "corrupted": corrupted,
				"completions": done})
			// Phase 213: Hunllef is a byEvent CA monster.
			caCompletion213(api, p,
				gauntletMonster213(corrupted), done)
		})
		for _, crystal := range []string{
			"Teleport crystal", "Corrupted teleport crystal"} {
			crystal := crystal
			api.OnItemActionNamed(crystal,
				map[string]plugins.ItemActionHandler{
					"Teleport": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						p.SetLocation(game.Location{X: 3032, Y: 6127, Z: 1})
						p.SendMessage("The crystal teleports you to the Gauntlet lobby.")
						_ = crystal
						return true
					},
				}, nil)
		}
	},
}
