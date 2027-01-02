package smallbatch

// Phase 196 world/minigame entries: Osten, PyramidPlunder,
// VolcanicMine, RoguesDen, MageTrainingArena,
// TaiBwoWannaiCleanup, Inferno, KillStreaks.
//
// Gap fix in this file: TaiBwoWannaiCleanup answers
// tai-bwo-wannai-cleanup:favour/-add-favour/-spend-favour
// (My Arm's Big Adventure asked, nobody answered) and emits
// :favour-gained (Karamja diary listened, nothing emitted).
//
// Named gaps: minigame cores only (timers/instances/HUDs,
// trap layouts, point-shop interface, favour overlay,
// Inferno wave scripts/Zuk, glow rendering). None
// live/phone-verified.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Osten ----------------------------------------------------------------

const (
	ostenCost196     = 15
	markOfGrace196   = 11849
	ostenRecolour196 = "osten:recolour"
	ostenRevert196   = "osten:revert"
)

var ostenHouses196 = []struct{ house, quest string }{
	{"Arceuus", "the-ascent-of-arceuus"},
	{"Hosidius", "the-depths-of-despair"},
	{"Lovakengj", "the-forsaken-tower"},
	{"Piscarilius", "the-queen-of-thieves"},
	{"Shayzien", "tale-of-the-righteous"},
}

// ostenColoured196 finds the house-coloured graceful piece
// for a base piece, from the Phase 192 ornament table.
func ostenColoured196(base int, house string) int {
	for _, row := range ornamentRows192 {
		if row.kit == 0 && row.base == base &&
			strings.HasPrefix(row.name, house+" graceful ") {
			return row.result
		}
	}
	return 0
}

// ostenBase196 maps a coloured piece back to its base.
func ostenBase196(id int) (base int, house string) {
	for _, row := range ornamentRows192 {
		if row.kit != 0 || (row.result != id && row.worn != id) {
			continue
		}
		for _, h := range append(append([]string{}, func() []string {
			names := []string{}
			for _, e := range ostenHouses196 {
				names = append(names, e.house)
			}
			return names
		}()...), "Kourend") {
			if strings.HasPrefix(row.name, h+" graceful ") {
				return row.base, h
			}
		}
	}
	return 0, ""
}

func ostenUnlocked196(p *game.Player, house string) bool {
	if house == "Kourend" {
		for _, entry := range ostenHouses196 {
			if !questAsk194("Osten", p, "quest:is-complete", entry.quest) {
				return false
			}
		}
		return true
	}
	for _, entry := range ostenHouses196 {
		if entry.house == house {
			return questAsk194("Osten", p, "quest:is-complete", entry.quest)
		}
	}
	return false
}

var OstenPlugin = plugins.Plugin{
	Name:        "Osten",
	Description: "Lets Osten recolour graceful pieces to the Kourend house colours for 15 marks of grace each, after each house's quest, and revert them for free.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Osten", api)
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil ||
				event.DefinitionName != "Osten" {
				return
			}
			p := event.Player
			base, current := ostenBase196(event.ItemID)
			if base == 0 {
				// A plain graceful piece?
				for _, row := range ornamentRows192 {
					if row.kit == 0 && row.base == event.ItemID &&
						strings.Contains(row.name, " graceful ") {
						base = event.ItemID
						break
					}
				}
			}
			if base == 0 {
				return
			}
			event.Handled = true
			pairs := []any{}
			houses := []string{}
			for _, entry := range ostenHouses196 {
				houses = append(houses, entry.house)
			}
			houses = append(houses, "Kourend")
			for _, house := range houses {
				house := house
				if house == current || !ostenUnlocked196(p, house) {
					continue
				}
				pairs = append(pairs, house+".", func() {
					if held194(p, markOfGrace196) < ostenCost196 {
						p.SendMessage("You need 15 marks of grace for that.")
						return
					}
					result := ostenColoured196(base, house)
					if result == 0 || !take194(p, event.ItemID, 1) {
						return
					}
					take194(p, markOfGrace196, ostenCost196)
					give194(p, result, 1)
					api.EmitCustomEvent(ostenRecolour196,
						map[string]any{"player": p, "house": house})
					p.SendMessage("Osten recolours your graceful piece.")
				})
			}
			if current != "" {
				pairs = append(pairs, "Revert to plain.", func() {
					if take194(p, event.ItemID, 1) {
						give194(p, base, 1)
						api.EmitCustomEvent(ostenRevert196,
							map[string]any{"player": p})
						p.SendMessage("Osten reverts the piece to plain graceful.")
					}
				})
			}
			if len(pairs) == 0 {
				p.SendMessage("Osten: Come back once you've helped a house of Kourend.")
				return
			}
			pairs = append(pairs, "Cancel", func() {})
			prompt194("Osten", p, "Which colours?", pairs...)
		}, nil)
		api.OnNpcInteraction("Osten",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"Osten: Use a graceful piece on me and I'll recolour it " +
							"for 15 marks of grace.")
					return true
				},
			})
	},
}

// --- PyramidPlunder -------------------------------------------------------

type pyramidRoom196 struct {
	level, x, y                 int
	urnXP, chestXP, doorXP      int
	sarcophagusXP, sceptreDenom int
}

// Rooms transcribed (level/entry/XP/sceptre denominator).
var pyramidRooms196 = []pyramidRoom196{
	{21, 1927, 4477, 60, 40, 40, 20, 4200},
	{31, 1954, 4477, 90, 60, 60, 30, 2800},
	{41, 1977, 4471, 150, 100, 100, 50, 1600},
	{51, 1927, 4453, 215, 140, 140, 70, 950},
	{61, 1965, 4444, 300, 200, 200, 100, 800},
	{71, 1927, 4424, 450, 300, 300, 150, 750},
	{81, 1943, 4421, 675, 450, 450, 225, 650},
	{91, 1974, 4420, 825, 550, 0, 275, 650},
}

// Artefacts Simon Templeton buys (gameval, coins).
var pyramidArtefacts196 = []struct {
	gameval string
	coins   int
}{
	{"ntk_ivory_comb", 50}, {"ntk_scarab_pottery", 75},
	{"ntk_statuette_pottery", 100}, {"ntk_seal_stone", 150},
	{"ntk_scarab_stone", 175}, {"ntk_statuette_stone", 200},
	{"ntk_seal_gold", 750}, {"ntk_scarab_gold", 1000},
	{"ntk_statuette_gold", 1250},
}

// pyramidRoomFor196: the deepest room a Thieving level opens.
func pyramidRoomFor196(level int) int {
	room := 0
	for i, r := range pyramidRooms196 {
		if level >= r.level {
			room = i + 1
		}
	}
	return room
}

var PyramidPlunderPlugin = plugins.Plugin{
	Name:        "PyramidPlunder",
	Description: "Adds Pyramid Plunder in Sophanem: eight timed rooms of urns and chests, the Pharaoh's sceptre and Simon Templeton buying artefacts.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PyramidPlunder", api)
		registerPyramidPlunder230(api)
		api.PersistAttribute("pyramid-plunder:run", 0)
		api.PersistAttribute("pyramid-plunder:played", 0)
		api.PersistAttribute("pyramid-plunder:grand-gold-chests", 0)
		artefact := func(p *game.Player, room int) {
			if cacheDefs == nil {
				return
			}
			// Deeper rooms skew to the pricier artefacts.
			idx := int(randFloat196() * float64(len(pyramidArtefacts196)))
			if room >= 6 && idx < 3 {
				idx += 3
			}
			if id, ok, err := cacheDefs.GetObjId(
				pyramidArtefacts196[idx].gameval); err == nil && ok {
				give194(p, id, 1)
			}
		}
		sceptreRoll := func(p *game.Player, room int) {
			denom := pyramidRooms196[room-1].sceptreDenom
			if denom > 0 && randFloat196() < 1/float64(denom) && cacheDefs != nil {
				if id, ok, err := cacheDefs.GetObjId(
					"pharaohs_sceptre"); err == nil && ok {
					give194(p, id, 1)
					p.SendMessage("You find a Pharaoh's sceptre!")
				}
			}
		}
		roomOf := func(p *game.Player) int {
			room := attrInt194(p, "pyramid-plunder:run")
			if room < 1 || room > len(pyramidRooms196) {
				return 1
			}
			return room
		}
		// The Guardian Mummy lets you in (21 Thieving,
		// Icthlarin's Little Helper started upstream).
		api.OnNpcInteraction("Guardian mummy",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillThieving) < 21 {
						p.SendMessage("You need a Thieving level of 21 to play Pyramid Plunder.")
						return true
					}
					p.SetAttribute("pyramid-plunder:run", 1)
					p.SetAttribute("pyramid-plunder:played",
						attrInt194(p, "pyramid-plunder:played")+1)
					room := pyramidRooms196[0]
					p.SetLocation(game.Location{X: room.x, Y: room.y, Z: 0})
					p.SendMessage("You have five minutes. Plunder what you can!")
					api.EmitCustomEvent("pyramid-plunder:played",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnObjectInteractionNamed("Urn",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					room := roomOf(p)
					if randFloat196() < 0.2 {
						p.SendMessage("A snake bites you!")
						if p.Skills() != nil {
							hp := p.Skills().CurrentLevel(game.SkillHitpoints) - 2
							if hp < 1 {
								hp = 1
							}
							p.Skills().SetCurrentLevel(game.SkillHitpoints, hp, true)
						}
						return true
					}
					addXP194(p, game.SkillThieving, pyramidRooms196[room-1].urnXP)
					artefact(p, room)
					return true
				},
			})
		api.OnObjectInteractionNamed("Grand Gold Chest",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					room := roomOf(p)
					addXP194(p, game.SkillThieving, pyramidRooms196[room-1].chestXP)
					artefact(p, room)
					sceptreRoll(p, room)
					p.SetAttribute("pyramid-plunder:grand-gold-chests",
						attrInt194(p, "pyramid-plunder:grand-gold-chests")+1)
					// Desert diary listens for this.
					api.EmitCustomEvent("pyramid-plunder:chest-searched",
						map[string]any{"player": p, "room": room})
					return true
				},
			})
		api.OnObjectInteractionNamed("Sarcophagus",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					room := roomOf(p)
					addXP194(p, game.SkillStrength,
						pyramidRooms196[room-1].sarcophagusXP)
					artefact(p, room)
					sceptreRoll(p, room)
					api.EmitCustomEvent("pyramid-plunder:sarcophagus-opened",
						map[string]any{"player": p, "room": room})
					return true
				},
			})
		api.OnObjectInteractionNamed("Tomb door",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					room := roomOf(p)
					if room >= len(pyramidRooms196) {
						p.SendMessage("This is the deepest room.")
						return true
					}
					next := pyramidRooms196[room]
					if skillLevel194(p, game.SkillThieving) < next.level {
						p.SendMessage(fmt.Sprintf(
							"You need a Thieving level of %d for the next room.",
							next.level))
						return true
					}
					addXP194(p, game.SkillThieving, pyramidRooms196[room-1].doorXP)
					p.SetAttribute("pyramid-plunder:run", room+1)
					p.SetLocation(game.Location{X: next.x, Y: next.y, Z: 0})
					return true
				},
			})
		// Simon Templeton buys artefacts (and pyramid tops).
		api.OnNpcInteraction("Simon Templeton",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					sold, coins := 0, 0
					if cacheDefs != nil {
						for _, art := range pyramidArtefacts196 {
							id, ok, err := cacheDefs.GetObjId(art.gameval)
							if err != nil || !ok {
								continue
							}
							for held194(p, id) > 0 && take194(p, id, 1) {
								sold++
								coins += art.coins
							}
						}
					}
					if sold == 0 {
						p.SendMessage("Simon: Bring me artefacts from the pyramid!")
						return true
					}
					give194(p, 995, coins)
					api.EmitCustomEvent("pyramid-plunder:artefacts-sold",
						map[string]any{"player": p, "count": sold})
					p.SendMessage(fmt.Sprintf(
						"Simon buys %d artefact(s) for %d coins.", sold, coins))
					return true
				},
			})
	},
}

// --- VolcanicMine ---------------------------------------------------------

const (
	volcanicMining196 = 50
	volcanicCap196    = 30 // cap throws per game (core)
)

// volcanicRewardXP196: exit XP scales points by Mining level.
func volcanicRewardXP196(points, miningLevel int) int {
	if points <= 0 || miningLevel <= 0 {
		return 0
	}
	return points * miningLevel / 60
}

var VolcanicMinePlugin = plugins.Plugin{
	Name:        "VolcanicMine",
	Description: "Adds the Volcanic Mine on Fossil Island: Petrified Pete, vents, gas, lava, the boulder, hazards and the reward on exit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("VolcanicMine", api)
		registerVolcanicMine230(api)
		api.PersistAttribute("volcanic-mine:points", 0)
		api.PersistAttribute("volcanic-mine:throws", 0)
		api.PersistAttribute("volcanic-mine:larger-vessel", false)
		api.OnNpcInteraction("Petrified Pete",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					prompt194("VolcanicMine", p, "Petrified Pete",
						"Enter the Volcanic Mine", func() {
							if skillLevel194(p, game.SkillMining) < volcanicMining196 {
								p.SendMessage("You need a Mining level of 50 to enter the Volcanic Mine.")
								return
							}
							volcanicEnter230(p)
							p.SetLocation(game.Location{X: 3819, Y: 10244, Z: 0})
							p.SendMessage("Cap the vents, mine the boulder, watch the lava!")
						},
						"Not now", func() {})
					return true
				},
			})
		// Capping a vent and chipping the boulder earn points.
		work := func(points, xp int, message string) plugins.ObjectInteractionHandler {
			return func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if !volcanicWork230(p, points) {
					return false
				}
				addXP194(p, game.SkillMining, xp)
				p.SendMessage(message)
				return true
			}
		}
		api.OnObjectInteractionNamed("Vent", map[string]plugins.ObjectInteractionHandler{
			"Cap": work(15, 5, "You cap the vent."),
		})
		api.OnObjectInteractionNamed("Boulder", map[string]plugins.ObjectInteractionHandler{
			"Mine": work(5, 5, "You chip a fragment from the boulder."),
		})
		// The exit ladder pays points + Mining XP.
		api.OnObjectInteractionNamed("Ladder",
			map[string]plugins.ObjectInteractionHandler{
				"Climb": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					points, in := volcanicLeave230(p)
					if !in {
						return false
					}
					balance := attrInt194(p, "volcanic-mine:points") + points
					p.SetAttribute("volcanic-mine:points", balance)
					addXP194(p, game.SkillMining,
						volcanicRewardXP196(points, skillLevel194(p, game.SkillMining)))
					api.EmitCustomEvent("minigame:points", map[string]any{
						"player": p, "minigame": "volcanic-mine", "points": points})
					p.SetLocation(game.Location{X: 3813, Y: 3816, Z: 0})
					p.SendMessage(fmt.Sprintf(
						"You leave with %d Volcanic Mine points.", points))
					return true
				},
			})
	},
}

// --- RoguesDen ------------------------------------------------------------

var roguePieces196 = []struct {
	label string
	id    int
	bit   int
}{
	{"Mask", 5554, 1}, {"Top", 5553, 2}, {"Trousers", 5555, 4},
	{"Boots", 5557, 8}, {"Gloves", 5556, 16},
}

const rogueCrate196 = 5560

// rogueNextPiece196: the first piece not yet owned.
func rogueNextPiece196(mask int) int {
	for i, piece := range roguePieces196 {
		if mask&piece.bit == 0 {
			return i
		}
	}
	return -1
}

var RoguesDenPlugin = plugins.Plugin{
	Name:        "Rogues' Den",
	Description: "Adds Rogues' Den in Burthorpe: its traps and agility obstacles, the wall and lobby safes and the equipment crate rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Rogues' Den", api)
		api.PersistAttribute("rogues-den:pieces", 0)
		api.PersistAttribute("rogues-den:in-maze", false)
		api.PersistAttribute("rogues-den:lobby-safe-cracked", 0)
		registerRogues234(api)
		// Brian runs the lobby; the maze entrance starts a run.
		api.OnNpcInteraction("Brian O'Richard",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"Brian: Get through the maze and crack the wall safe for a rogue crate.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Curtain",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillThieving) < 50 ||
						skillLevel194(p, game.SkillAgility) < 50 {
						p.SendMessage("You need 50 Thieving and 50 Agility for Rogues' Den.")
						return true
					}
					p.SetAttribute("rogues-den:in-maze", true)
					p.SetLocation(game.Location{X: 3046, Y: 4991, Z: 1})
					return true
				},
			})
		// The wall safe at the maze end pays a rogue crate.
		api.OnObjectInteractionNamed("Wall safe",
			map[string]plugins.ObjectInteractionHandler{
				"Crack": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "rogues-den:in-maze") {
						p.SendMessage("The safe is locked tight.")
						return true
					}
					roguesMazeCompleted234(p)
					addXP194(p, game.SkillThieving, 100)
					give194(p, rogueCrate196, 1)
					p.SendMessage("You crack the wall safe and take a rogue crate!")
					p.SetLocation(game.Location{X: 3046, Y: 4978, Z: 1})
					return true
				},
			})
		// The lobby safe is practice (Falador diary listens).
		api.OnObjectInteractionNamed("Safe",
			map[string]plugins.ObjectInteractionHandler{
				"Crack": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					addXP194(p, game.SkillThieving, 50)
					p.SetAttribute("rogues-den:lobby-safe-cracked",
						attrInt194(p, "rogues-den:lobby-safe-cracked")+1)
					api.EmitCustomEvent("rogues-den:lobby-safe-cracked",
						map[string]any{"player": p})
					p.SendMessage("You crack the safe.")
					return true
				},
			})
		// Opening a crate gives the next rogue piece.
		api.OnItemActionNamed("Rogue crate",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					mask := attrInt194(p, "rogues-den:pieces")
					next := rogueNextPiece196(mask)
					if !take194(p, rogueCrate196, 1) {
						return true
					}
					if next < 0 {
						give194(p, 995, 1000)
						p.SendMessage("You already own the full rogue outfit; the crate held coins.")
						return true
					}
					piece := roguePieces196[next]
					give194(p, piece.id, 1)
					p.SetAttribute("rogues-den:pieces", mask|piece.bit)
					api.EmitCustomEvent("collection-log:obtain",
						map[string]any{"player": p, "itemId": piece.id})
					p.SendMessage("Opening the crate, you find a Rogue " +
						strings.ToLower(piece.label) + ".")
					return true
				},
			}, nil)
	},
}

// --- MageTrainingArena ----------------------------------------------------

var mtaPointTypes196 = []string{
	"telekinetic", "alchemist", "enchantment", "graveyard",
}

func mtaPoints196(p *game.Player, kind string) int {
	return attrInt194(p, "mage-training-arena:"+kind+"-points")
}

func mtaAddPoints196(p *game.Player, kind string, amount int) int {
	points := mtaPoints196(p, kind) + amount
	if points < 0 {
		points = 0
	}
	p.SetAttribute("mage-training-arena:"+kind+"-points", points)
	return points
}

// mtaReward196: Pizazz costs for the headline rewards.
var mtaRewards196 = []struct {
	name  string
	costs map[string]int
}{
	{"Bones to peaches", map[string]int{
		"telekinetic": 200, "alchemist": 300,
		"enchantment": 2000, "graveyard": 600}},
	{"Master wand", map[string]int{
		"telekinetic": 240, "alchemist": 240,
		"enchantment": 2400, "graveyard": 240}},
	{"Infinity top", map[string]int{
		"telekinetic": 400, "alchemist": 450,
		"enchantment": 4000, "graveyard": 450}},
}

func mtaCanAfford196(p *game.Player, costs map[string]int) bool {
	for kind, cost := range costs {
		if mtaPoints196(p, kind) < cost {
			return false
		}
	}
	return true
}

var MageTrainingArenaPlugin = plugins.Plugin{
	Name:        "MageTrainingArena",
	Description: "Adds the Mage Training Arena: the entrance hall, Pizazz Points and the Telekinetic, Enchanting, Alchemists' and Creature Graveyard rooms.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MageTrainingArena", api)
		registerMageTrainingArena229(api)
		for _, kind := range mtaPointTypes196 {
			api.PersistAttribute("mage-training-arena:"+kind+"-points", 0)
		}
		api.PersistAttribute("mage-training-arena:hat-given", false)
		api.PersistAttribute("mage-training-arena:bones-to-peaches", false)
		// The Entrance Guardian gives the progress hat.
		api.OnNpcInteraction("Entrance Guardian",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "mage-training-arena:hat-given") {
						p.SetAttribute("mage-training-arena:hat-given", true)
						give194(p, 6887, 1) // progress hat
						p.SendMessage("The Entrance Guardian gives you a progress hat.")
					} else {
						p.SendMessage("Earn Pizazz Points in the four rooms.")
					}
					return true
				},
			})
		// Room guardians award their room's points (core:
		// completing a room cycle through its guardian).
		rooms := map[string]string{
			"Telekinetic Guardian": "telekinetic",
			"Alchemist Guardian":   "alchemist",
			"Enchantment Guardian": "enchantment",
			"Graveyard Guardian":   "graveyard",
		}
		for name, kind := range rooms {
			kind := kind
			api.OnNpcInteraction(name,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						if !attrBool194(p, "mage-training-arena:hat-given") {
							p.SendMessage("You need a progress hat from the Entrance Guardian.")
							return true
						}
						points := mtaAddPoints196(p, kind, 10)
						addXP194(p, game.SkillMagic, 50)
						p.SendMessage(fmt.Sprintf(
							"You earn %s Pizazz Points. Total: %d.", kind, points))
						return true
					},
				})
		}
		// The Rewards Guardian trades points (chatbox shop).
		api.OnNpcInteraction("Rewards Guardian",
			map[string]plugins.NpcInteractionHandler{
				"Trade-with": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					for _, reward := range mtaRewards196 {
						reward := reward
						pairs = append(pairs, reward.name, func() {
							if !mtaCanAfford196(p, reward.costs) {
								p.SendMessage("You don't have enough Pizazz Points.")
								return
							}
							if reward.name == "Bones to peaches" &&
								skillLevel194(p, game.SkillMagic) < 60 {
								p.SendMessage("You need a Magic level of 60 to learn Bones to Peaches.")
								return
							}
							for kind, cost := range reward.costs {
								mtaAddPoints196(p, kind, -cost)
							}
							if reward.name == "Bones to peaches" {
								p.SetAttribute(
									"mage-training-arena:bones-to-peaches", true)
								api.EmitCustomEvent(
									"mage-training-arena:bones-to-peaches",
									map[string]any{"player": p})
							} else if itemID := mtaRewardItem214(
								reward.name); itemID != 0 {
								give194(p, itemID, 1)
							}
							p.SendMessage("You buy: " + reward.name + ".")
						})
					}
					pairs = append(pairs, "Cancel", func() {})
					prompt194("MageTrainingArena", p, "Pizazz Points", pairs...)
					return true
				},
			})
	},
}

// --- TaiBwoWannaiCleanup --------------------------------------------------

const (
	taiBwoFavourAttr196 = "tai-bwo-wannai-cleanup:points"
	taiBwoMaxPoints196  = 1000
)

// taiBwoPercentage196: favour points shown as a percentage.
func taiBwoPercentage196(points int) int {
	if points < 0 {
		return 0
	}
	if points > taiBwoMaxPoints196 {
		points = taiBwoMaxPoints196
	}
	return points / 10
}

// taiBwoGain196 adds favour points, emitting favour-gained
// (gap fix: the Karamja diary listened, nothing emitted).
func taiBwoGain196(p *game.Player, points int) int {
	before := attrInt194(p, taiBwoFavourAttr196)
	total := before + points
	if total > taiBwoMaxPoints196 {
		total = taiBwoMaxPoints196
	}
	if total < 0 {
		total = 0
	}
	p.SetAttribute(taiBwoFavourAttr196, total)
	// Phase 245: lifetime favour credited counts the
	// capped gain only; spending counts nothing.
	if credited := total - before; points > 0 && credited > 0 {
		p.SetAttribute(taiBwoFavourEarnedAttr245,
			attrInt194(p, taiBwoFavourEarnedAttr245)+credited)
	}
	if api := instance.api("TaiBwoWannaiCleanup"); api != nil && points > 0 {
		api.EmitCustomEvent("tai-bwo-wannai-cleanup:favour-gained",
			map[string]any{"player": p, "percentage": taiBwoPercentage196(total)})
	}
	return total
}

var TaiBwoWannaiCleanupPlugin = plugins.Plugin{
	Name:        "TaiBwoWannaiCleanup",
	Description: "Adds Tai Bwo Wannai Cleanup: hacking the jungle, mending the fence, trading sticks and their shop, machetes, parcels and the Hardwood Grove.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TaiBwoWannaiCleanup", api)
		api.PersistAttribute(taiBwoFavourAttr196, 0)
		api.PersistAttribute("tai-bwo-wannai-cleanup:asked-gabooty", false)
		registerTaiBwoScoreboard245(api)
		// Gap fix: My Arm's Big Adventure asked, unanswered.
		api.OnCustomEvent("tai-bwo-wannai-cleanup:favour", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req != nil && p != nil {
				req["percentage"] = taiBwoPercentage196(
					attrInt194(p, taiBwoFavourAttr196))
			}
		})
		api.OnCustomEvent("tai-bwo-wannai-cleanup:add-favour", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			taiBwoGain196(p, payloadInt196(req["percentage"])*10)
			req["handled"] = true
		})
		api.OnCustomEvent("tai-bwo-wannai-cleanup:spend-favour", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req != nil && p != nil {
				taiBwoGain196(p, -payloadInt196(req["percentage"])*10)
			}
		})
		// Hacking jungle earns favour + Woodcutting XP; a
		// machete is required (upstream Jungle unit).
		api.OnObjectInteractionNamed("Jungle",
			map[string]plugins.ObjectInteractionHandler{
				"Hack": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !hasNamed195(p, "machete") &&
						!strings.Contains(strings.ToLower(
							p.ItemName(wornID(p, game.WeaponSlot))), "machete") {
						p.SendMessage("You need a machete to hack the jungle.")
						return true
					}
					addXP194(p, game.SkillWoodcutting, 32)
					total := taiBwoGain196(p, 10)
					p.SendMessage(fmt.Sprintf(
						"You hack away the jungle. Favour: %d%%.",
						taiBwoPercentage196(total)))
					if randFloat196() < 0.1 {
						give194(p, 6281, 1) // trading sticks bundle core
						p.SendMessage("You find some trading sticks.")
					}
					return true
				},
			})
		// Mending the fence earns favour + Crafting XP.
		api.OnObjectInteractionNamed("Fence",
			map[string]plugins.ObjectInteractionHandler{
				"Repair": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					addXP194(p, game.SkillCrafting, 10)
					taiBwoGain196(p, 5)
					p.SendMessage("You mend the fence.")
					return true
				},
			})
		// Gabooty trades sticks; favour gates his shop.
		api.OnNpcInteraction("Gabooty",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("tai-bwo-wannai-cleanup:asked-gabooty", true)
					p.SendMessage(fmt.Sprintf(
						"Gabooty: Your favour with the village is %d%%.",
						taiBwoPercentage196(attrInt194(p, taiBwoFavourAttr196))))
					return true
				},
				"Trade": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if taiBwoPercentage196(attrInt194(p, taiBwoFavourAttr196)) < 60 {
						p.SendMessage("Gabooty won't trade until the village trusts you (60% favour).")
						return true
					}
					p.SendMessage("Gabooty shows you his trading-stick wares.")
					return true
				},
			})
	},
}

// --- Inferno --------------------------------------------------------------

const (
	infernoFinalWave196 = 69
	infernoTokkul196    = 16440
	infernoEntrance196  = 30352
	fireCapeID196       = 6570
	infernalCape196     = 21295
)

// infernoWave196: monster count per wave (core of the
// upstream wave table: nibblers plus tiered spawns).
func infernoWave196(wave int) int {
	if wave < 1 {
		return 0
	}
	if wave >= infernoFinalWave196 {
		return 1 // TzKal-Zuk
	}
	return 3 + wave/6
}

// infernoTokkulFor196: completion TokKul, half share scaled
// by waves cleared on a failed run (upstream Run unit).
func infernoTokkulFor196(wavesCleared int, completed bool) int {
	if completed {
		return infernoTokkul196
	}
	if wavesCleared <= 0 {
		return 0
	}
	return infernoTokkul196 / 2 * wavesCleared / infernoFinalWave196
}

type infernoRun196 struct {
	wave  int
	alive int
}

var infernoRuns196 = struct {
	sync.Mutex
	byPlayer map[*game.Player]*infernoRun196
}{byPlayer: map[*game.Player]*infernoRun196{}}

func infernoStartWave196(p *game.Player, wave int) {
	api := instance.api("Inferno")
	run := &infernoRun196{wave: wave}
	infernoRuns196.Lock()
	infernoRuns196.byPlayer[p] = run
	infernoRuns196.Unlock()
	p.SetAttribute("inferno:wave", wave)
	p.SendMessage(fmt.Sprintf("<col=ef1020>Wave: %d</col>", wave))
	if api == nil {
		return
	}
	// Spawn the wave core: nibblers early, Jad/Zuk late
	// (exact rotations are a named gap).
	ids := []int{7692} // Jal-Nib
	switch {
	case wave >= infernoFinalWave196:
		ids = []int{7706} // TzKal-Zuk
	case wave >= 67:
		ids = []int{7700, 7700, 7700} // triple Jad wave core
	case wave >= 60:
		ids = []int{7699, 7700}
	case wave >= 30:
		ids = []int{7692, 7697, 7698}
	case wave >= 10:
		ids = []int{7692, 7695}
	}
	for i, id := range ids {
		at := game.Location{X: 2265 + i*3, Y: 5345, Z: 0}
		if api.SpawnNpc(id, at, p) != nil {
			run.alive++
		}
	}
	if run.alive == 0 {
		run.alive = infernoWave196(wave)
	}
}

func infernoFinish196(p *game.Player, wavesCleared int, completed bool) {
	infernoRuns196.Lock()
	delete(infernoRuns196.byPlayer, p)
	infernoRuns196.Unlock()
	p.SetAttribute("inferno:wave", 0)
	p.SetLocation(game.Location{X: 2495, Y: 5113, Z: 0})
	if reward := infernoTokkulFor196(wavesCleared, completed); reward > 0 {
		give194(p, tokkul195, diaryTokkul209("Inferno", p, reward))
	}
	if completed {
		done := attrInt194(p, "inferno:completions") + 1
		p.SetAttribute("inferno:completions", done)
		// Phase 213: TzKal-Zuk is a byEvent CA monster.
		caCompletion213(instance.api("Inferno"), p,
			"TzKal-Zuk", done)
		give194(p, infernalCape196, 1)
		if api := instance.api("Inferno"); api != nil {
			api.EmitCustomEvent("collection-log:obtain",
				map[string]any{"player": p, "itemId": infernalCape196})
		}
		p.SendMessage("You have defeated TzKal-Zuk! Take this infernal cape.")
	} else {
		p.SendMessage("You have been defeated!")
	}
}

var InfernoPlugin = plugins.Plugin{
	Name:        "Inferno",
	Description: "Adds the Inferno: entry through the cave, the wave run, Zuk and the supports, saved progress, and a developer ::infernowave command.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Inferno", api)
		api.PersistAttribute("inferno:wave", 0)
		api.PersistAttribute("inferno:start-wave", 1)
		api.PersistAttribute("inferno:completions", 0)
		api.PersistAttribute("inferno:cape-sacrificed", false)
		enter := func(p *game.Player) {
			// First entry sacrifices a fire cape (upstream).
			if !attrBool194(p, "inferno:cape-sacrificed") {
				if !take194(p, fireCapeID196, 1) {
					p.SendMessage("TzHaar-Ket-Keh requires a fire cape sacrifice first.")
					return
				}
				p.SetAttribute("inferno:cape-sacrificed", true)
			}
			p.SetLocation(game.Location{X: 2270, Y: 5344, Z: 0})
			start := attrInt194(p, "inferno:start-wave")
			if start < 1 {
				start = 1
			}
			infernoStartWave196(p, start)
		}
		api.OnObjectClick([]int{infernoEntrance196}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				enter(event.Player)
				return true
			})
		api.OnNpcInteraction("TzHaar-Ket-Keh",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					prompt194("Inferno", p, "TzHaar-Ket-Keh",
						"Enter the Inferno", func() { enter(p) },
						"Exchange infernal cape", func() {
							if !take194(p, infernalCape196, 1) {
								p.SendMessage("You need an infernal cape to exchange with TzHaar-Ket-Keh.")
								return
							}
							if randFloat196() < 0.01 {
								p.SendMessage("TzHaar-Ket-Keh hands you a Jal-nib pet!")
								api.EmitCustomEvent("pets:award",
									map[string]any{"player": p, "pet": "jal-nib"})
							} else {
								p.SendMessage("The cape is gone. No pet this time.")
							}
						},
						"Cancel", func() {})
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			infernoRuns196.Lock()
			run := infernoRuns196.byPlayer[p]
			infernoRuns196.Unlock()
			if run == nil {
				return
			}
			run.alive--
			if run.alive > 0 {
				return
			}
			if run.wave >= infernoFinalWave196 {
				infernoFinish196(p, infernoFinalWave196, true)
				return
			}
			infernoStartWave196(p, run.wave+1)
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			infernoRuns196.Lock()
			run := infernoRuns196.byPlayer[event.Player]
			infernoRuns196.Unlock()
			if run != nil {
				infernoFinish196(event.Player, run.wave-1, false)
			}
		})
		api.OnShouldDropItemsOnDeath(func(event *plugins.ShouldDropItemsOnDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			infernoRuns196.Lock()
			_, inRun := infernoRuns196.byPlayer[event.Player]
			infernoRuns196.Unlock()
			if inRun {
				event.ShouldDrop = plugins.BoolPtr(false)
			}
		})
		api.RegisterCommand("infernowave", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			var wave int
			fmt.Sscanf(commandTail194(event), "%d", &wave)
			if wave < 1 || wave > infernoFinalWave196 {
				event.Player.SendMessage("Usage: ::infernowave <1-69>")
				return true
			}
			event.Player.SetAttribute("inferno:start-wave", wave)
			event.Player.SendMessage(fmt.Sprintf("Inferno start wave set to %d.", wave))
			return true
		}, game.RightsDeveloper, "Set the Inferno start wave")
	},
}

// --- KillStreaks ----------------------------------------------------------

const (
	bloodMoney196       = 13307
	killStreakBase196   = 150
	killStreakStep196   = 25
	killStreakMile196   = 100
	killStreakMaxPay196 = 10
)

// killStreakReward196: blood money for a kill at a streak
// (base + step per streak, milestone every five, capped).
func killStreakReward196(streak int) int {
	if streak < 1 {
		return 0
	}
	payStreak := streak
	if payStreak > killStreakMaxPay196 {
		payStreak = killStreakMaxPay196
	}
	reward := killStreakBase196 + killStreakStep196*(payStreak-1)
	if streak%5 == 0 {
		reward += killStreakMile196
	}
	return reward
}

// killStreakTier196: glow preset/intensity by streak tier
// (upstream colour tiers 3/6/10/15/20/30).
func killStreakTier196(streak int) (preset, intensity int, label string) {
	tiers := []struct {
		min, preset int
		label       string
	}{
		{30, 6, "Infernal"}, {20, 5, "Royal"}, {15, 2, "Gold"},
		{10, 4, "Ice"}, {6, 3, "Toxic"}, {3, 1, "Blood"},
	}
	for _, tier := range tiers {
		if streak >= tier.min {
			return tier.preset, 1 + (streak-tier.min)/3, tier.label
		}
	}
	return 0, 0, ""
}

var KillStreaksPlugin = plugins.Plugin{
	Name:        "KillStreaks",
	Description: "PvP kill streaks with rewards and glow effects, plus commands to view them.",
	Register: func(api *plugins.Api) {
		instance.remember("KillStreaks", api)
		api.PersistAttribute("killstreaks:total-kills", 0)
		api.PersistAttribute("killstreaks:highest-streak", 0)
		api.PersistAttribute("killstreaks:deaths", 0)
		api.PersistAttribute("pvp:killstreak", 0)
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event == nil || event.Victim == nil {
				return
			}
			victim := event.Victim
			victim.SetAttribute("killstreaks:deaths",
				attrInt194(victim, "killstreaks:deaths")+1)
			victim.SetAttribute("pvp:killstreak", 0)
			victim.SetAttribute("visual:glow-preset", 0)
			victim.SetAttribute("visual:glow-intensity", 0)
			killer := event.Killer
			if killer == nil || killer == victim {
				return
			}
			streak := attrInt194(killer, "pvp:killstreak") + 1
			killer.SetAttribute("pvp:killstreak", streak)
			killer.SetAttribute("killstreaks:total-kills",
				attrInt194(killer, "killstreaks:total-kills")+1)
			if streak > attrInt194(killer, "killstreaks:highest-streak") {
				killer.SetAttribute("killstreaks:highest-streak", streak)
			}
			preset, intensity, label := killStreakTier196(streak)
			killer.SetAttribute("visual:glow-preset", preset)
			killer.SetAttribute("visual:glow-intensity", intensity)
			if label != "" {
				killer.SendMessage(fmt.Sprintf(
					"Killstreak: %d (%s glow).", streak, label))
			} else {
				killer.SendMessage(fmt.Sprintf("Killstreak: %d.", streak))
			}
			// Blood money pays while PvP presets are live
			// (this batch registers PvpMode alongside).
			reward := killStreakReward196(streak)
			give194(killer, bloodMoney196, reward)
			killer.SendMessage(fmt.Sprintf(
				"You've received %d blood money for that kill!", reward))
			api.EmitCustomEvent("pvp:stats-changed",
				map[string]any{"player": killer})
		})
		api.RegisterCommand("kdr", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			kills := attrInt194(p, "killstreaks:total-kills")
			deaths := attrInt194(p, "killstreaks:deaths")
			ratio := float64(kills)
			if deaths > 0 {
				ratio = float64(kills) / float64(deaths)
			}
			p.SendMessage(fmt.Sprintf(
				"Kills: %d, deaths: %d, K/D: %.1f, highest streak: %d.",
				kills, deaths, ratio,
				attrInt194(p, "killstreaks:highest-streak")))
			return true
		}, 0, "Say your kill/death ratio")
	},
}
