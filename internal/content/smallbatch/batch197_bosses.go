package smallbatch

// Phase 197 boss entries: The Whisperer, PhantomMuspah,
// Vorkath, GemstoneCrab, Yama, WildernessBosses,
// Hueycoatl, Araxxor, RoyalTitans, Nightmare,
// DoomOfMokhaiotl.
//
// Named gaps: encounter cores only (private instances,
// HUDs/scoreboards, echo/awakened variants beyond the orb
// gate, exact attack rotations/hazard scripts, group
// scaling). None live/phone-verified.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// bossDeath197 registers a kill-count death handler for
// NPCs whose name contains any of match.
func bossDeath197(api *plugins.Api, attr, label string,
	match []string, extra func(p *game.Player)) {
	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		if event == nil || event.Killer == nil {
			return
		}
		name := strings.ToLower(npcName194(event.NPC))
		hit := false
		for _, part := range match {
			if strings.Contains(name, part) {
				hit = true
			}
		}
		if !hit {
			return
		}
		p := event.Killer
		killCount195(p, attr, label)
		// Phase 212: the generic Wilderness label cannot
		// name its byEvent CA monster; the NPC name can.
		wildernessCA212(api, p, name)
		if extra != nil {
			extra(p)
		}
	})
}

// petRoll197 rolls a boss pet through the Pets gap fix.
func petRoll197(api *plugins.Api, p *game.Player, itemID int, rate float64) {
	if randFloat197() < rate {
		api.EmitCustomEvent("pets:award", map[string]any{
			"player": p, "itemId": itemID, "awarded": false})
	}
}

// --- The Whisperer --------------------------------------------------------

func whispererPhase197(fraction float64) string {
	switch {
	case fraction > 0.75:
		return "phase-one"
	case fraction > 0.5:
		return "phase-two"
	case fraction > 0.25:
		return "phase-three"
	default:
		return "enraged"
	}
}

var WhispererPlugin = plugins.Plugin{
	Name:        "The Whisperer",
	Description: "The Whisperer: its site and the fight.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("The Whisperer", api)
		api.PersistAttribute("whisperer:kills", 0)
		api.PersistAttribute("whisperer:awakened-kills", 0)
		api.OnNpcInteraction("Odd Figure",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"The Odd Figure whispers of the thing below the Stranglewood.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Teleporter",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					awakened := hasNamed195(p, "Awakener's orb")
					p.SetAttribute("whisperer:inside", true)
					enterInstance202(api, p, "whisperer", "The Whisperer", 1, 1)
					p.SetAttribute("whisperer:awakened", awakened)
					if awakened {
						p.SendMessage("The orb hums. The Whisperer awakens, far stronger.")
					} else {
						p.SendMessage("You descend to the Whisperer's lair.")
					}
					if id := npcID195("whisperer"); id != 0 {
						api.SpawnNpc(id, p.Location(), p)
					}
					return true
				},
			})
		api.OnItemActionNamed("Blackstone fragment",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"Whisperer kills: %d (awakened: %d).",
						attrInt194(p, "whisperer:kills"),
						attrInt194(p, "whisperer:awakened-kills")))
					return true
				},
			}, nil)
		bossDeath197(api, "whisperer:kills", "Whisperer",
			[]string{"whisperer"}, func(p *game.Player) {
				if attrBool194(p, "whisperer:awakened") {
					done := attrInt194(p, "whisperer:awakened-kills") + 1
					p.SetAttribute("whisperer:awakened-kills", done)
					p.SetAttribute("whisperer:awakened", false)
				}
				p.SetAttribute("whisperer:inside", false)
				exitInstance202(p, "whisperer")
				petRoll197(api, p, 28246, 1.0/2000) // Wisp
			})
	},
}

// --- PhantomMuspah --------------------------------------------------------

// muspahForm197: five forms by health fraction.
func muspahForm197(fraction float64) string {
	switch {
	case fraction > 0.8:
		return "melee"
	case fraction > 0.6:
		return "ranged"
	case fraction > 0.4:
		return "magic"
	case fraction > 0.2:
		return "shielded"
	default:
		return "final"
	}
}

var PhantomMuspahPlugin = plugins.Plugin{
	Name:        "PhantomMuspah",
	Description: "The Phantom Muspah past Secrets of the North: a private lair, its five forms and spikes, lightning clouds, shockwave, corruption and loot.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PhantomMuspah", api)
		api.PersistAttribute("phantom-muspah:kills", 0)
		api.OnObjectInteractionNamed("Crevice",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(p.Location(), 2970, 3930, 60) &&
						!near196(event.Location, 2970, 3930, 60) {
						return false
					}
					p.SetAttribute("phantom-muspah:inside", true)
					enterInstance202(api, p, "phantom-muspah", "Phantom Muspah", 1, 1)
					p.SendMessage("You squeeze into the Phantom Muspah's lair.")
					if id := npcID195("phantom_muspah"); id != 0 {
						api.SpawnNpc(id, p.Location(), p)
					}
					return true
				},
			})
		api.OnItemActionNamed("Frozen cache",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					if !take194(p, event.ItemID, 1) {
						return true
					}
					give194(p, 995, 25000)
					p.SendMessage("You thaw the frozen cache and find supplies and coins.")
					api.EmitCustomEvent("phantom-muspah:frozen-cache",
						map[string]any{"player": p})
					return true
				},
			}, nil)
		bossDeath197(api, "phantom-muspah:kills", "Phantom Muspah",
			[]string{"phantom muspah", "muspah"}, func(p *game.Player) {
				p.SetAttribute("phantom-muspah:inside", false)
				exitInstance202(p, "phantom-muspah")
				if randFloat197() < 0.02 {
					p.SendMessage("The Muspah leaves a frozen cache!")
				}
			})
	},
}

// --- Vorkath --------------------------------------------------------------

// vorkathSpecial197: specials alternate acid/spawn every
// six standard attacks (upstream rotation core).
func vorkathSpecial197(standards int) string {
	if standards <= 0 || standards%6 != 0 {
		return ""
	}
	if (standards/6)%2 == 1 {
		return "acid"
	}
	return "spawn"
}

var VorkathPlugin = plugins.Plugin{
	Name:        "Vorkath",
	Description: "Vorkath after Dragon Slayer II: wake her on Ungael, fight her fireballs and acid, rapid-fire and freeze specials, with Torfinn returning items on death.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Vorkath", api)
		api.PersistAttribute("vorkath:kills", 0)
		api.OnNpcInteraction("Vorkath",
			map[string]plugins.NpcInteractionHandler{
				"Poke": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("vorkath:attacks", 0)
					p.SendMessage("You poke Vorkath. She wakes, furious!")
					api.SpawnNpc(8061, game.Location{
						X: 2269, Y: 4062}, p)
					return true
				},
			})
		api.OnNpcInteraction("Torfinn",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if attrBool194(p, "vorkath:items-held") {
						if !take194(p, 995, 100000) {
							p.SendMessage("Torfinn: 100,000 coins and your items are yours.")
							return true
						}
						p.SetAttribute("vorkath:items-held", false)
						p.SendMessage("Torfinn returns your items.")
						return true
					}
					p.SendMessage(fmt.Sprintf(
						"Torfinn: You've killed Vorkath %d times.",
						attrInt194(p, "vorkath:kills")))
					return true
				},
			})
		bossDeath197(api, "vorkath:kills", "Vorkath",
			[]string{"vorkath"}, func(p *game.Player) {
				petRoll197(api, p, 21992, 1.0/3000) // Vorki
				if randFloat197() < 0.01 {
					p.SendMessage("Vorkath drops a skeletal visage!")
				}
			})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil && event.Player != nil &&
				near196(event.Player.Location(), 2269, 4062, 30) {
				event.Player.SetAttribute("vorkath:items-held", true)
			}
		})
	},
}

// --- GemstoneCrab ---------------------------------------------------------

var gemstoneMines197 = []struct {
	name string
	loc  game.Location
}{
	{"Tlati Rainforest", game.Location{X: 2908, Y: 10311}},
	{"Cam Torum", game.Location{X: 2915, Y: 10311}},
	{"Aldarin", game.Location{X: 2912, Y: 10307}},
}

// gemstoneMine197 rotates the crab between mines every ten
// minutes (upstream burrow timer core).
func gemstoneMine197(unixMinutes int64) int {
	return int(unixMinutes/10) % len(gemstoneMines197)
}

func gemstoneGem197(roll float64) string {
	switch {
	case roll < 0.05:
		return "Uncut dragonstone"
	case roll < 0.2:
		return "Uncut diamond"
	case roll < 0.45:
		return "Uncut ruby"
	case roll < 0.7:
		return "Uncut emerald"
	default:
		return "Uncut sapphire"
	}
}

var GemstoneCrabPlugin = plugins.Plugin{
	Name:        "GemstoneCrab",
	Description: "The Gemstone Crab world boss in the Tlati Rainforest: a ten-minute timer that burrows between three mines and leaves a shell to mine for gems.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GemstoneCrab", api)
		api.PersistAttribute("gemstone-crab:kills", 0)
		api.OnCustomEvent("gemstone-crab:location", func(payload any) {
			if m, ok := payload.(map[string]any); ok {
				mine := gemstoneMines197[gemstoneMine197(
					int64(libraryDay197())*1440)]
				m["mine"] = mine.name
				m["location"] = mine.loc
			}
		})
		for _, object := range []string{"Cave", "Rocks", "Saltpetre"} {
			object := object
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Mine": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if skillLevel194(p, game.SkillMining) < 40 {
							p.SendMessage("You need a Mining level of 40.")
							return true
						}
						addXP194(p, game.SkillMining, 100)
						gem := gemstoneGem197(randFloat197())
						p.SendMessage("You mine the crab's shell and find an " +
							strings.ToLower(gem) + ".")
						return true
					},
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						mine := gemstoneMines197[gemstoneMine197(
							int64(libraryDay197())*1440)]
						p.SendMessage("The Gemstone Crab is currently at " +
							mine.name + ".")
						_ = object
						return true
					},
				})
		}
		bossDeath197(api, "gemstone-crab:kills", "Gemstone Crab",
			[]string{"gemstone crab"}, func(p *game.Player) {
				p.SendMessage("The crab burrows away, leaving its shell to mine.")
				api.EmitCustomEvent("gemstone-crab:burrowed",
					map[string]any{"player": p})
			})
	},
}

// --- Yama -----------------------------------------------------------------

// yamaPhase197: three phases by health fraction.
func yamaPhase197(fraction float64) int {
	switch {
	case fraction > 0.66:
		return 1
	case fraction > 0.33:
		return 2
	default:
		return 3
	}
}

var YamaPlugin = plugins.Plugin{
	Name:        "Yama",
	Description: "Yama at the bottom of the Chasm of Fire: the Voice of Yama, a solo instance, the three-phase fight with the Judge of Yama, and the loot.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Yama", api)
		api.PersistAttribute("yama:kills", 0)
		api.PersistAttribute("yama:contract-signed", false)
		api.OnNpcInteraction("Voice of Yama",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "yama:contract-signed") {
						prompt194("Yama", p, "Sign Yama's contract?",
							"Sign", func() {
								p.SetAttribute("yama:contract-signed", true)
								p.SendMessage("You sign the contract. Yama awaits below.")
							},
							"Refuse", func() {})
						return true
					}
					p.SendMessage("The Voice of Yama: The throne room is open to you.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Glowing portal",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "yama:contract-signed") {
						p.SendMessage("You must sign Yama's contract first.")
						return true
					}
					p.SetAttribute("yama:inside", true)
					enterInstance202(api, p, "yama", "Yama", 1, 1)
					p.SendMessage("You step through to Yama's throne room.")
					if id := npcID195("yama"); id != 0 {
						api.SpawnNpc(id, p.Location(), p)
					}
					return true
				},
			})
		bossDeath197(api, "yama:kills", "Yama",
			[]string{"yama"}, func(p *game.Player) {
				p.SetAttribute("yama:inside", false)
				exitInstance202(p, "yama")
				petRoll197(api, p, 28960, 1.0/2500) // Smol heredit
			})
	},
}

// --- WildernessBosses -----------------------------------------------------

type wildyBoss197 struct {
	name, cave string
	petItem    int
}

var wildyBosses197 = []wildyBoss197{
	{"Callisto", "Callisto's cave", 13178},
	{"Artio", "Artio's cave", 13178},
	{"Vet'ion", "Vet'ion's cave", 13179},
	{"Calvar'ion", "Calvar'ion's cave", 13179},
	{"Venenatis", "Venenatis' cave", 13177},
	{"Spindel", "Spindel's cave", 13177},
	{"Scorpia", "Scorpia's cave", 13181},
}

func wildyBossByName197(name string) (wildyBoss197, bool) {
	for _, boss := range wildyBosses197 {
		if strings.EqualFold(boss.name, name) {
			return boss, true
		}
	}
	return wildyBoss197{}, false
}

var WildernessBossesPlugin = plugins.Plugin{
	Name:        "WildernessBosses",
	Description: "The Wilderness bosses: Callisto, Vet'ion, Venenatis, Scorpia and their single variants, in their caves for a fee.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("WildernessBosses", api)
		api.PersistAttribute("wilderness-bosses:kills", 0)
		for _, object := range []string{
			"Cave", "Cave Entrance", "Cavern", "Crevice", "Memorial"} {
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						fee := 50000
						if attrBool194(p, "wilderness-bosses:discount") {
							fee = 25000
						}
						prompt194("WildernessBosses", p,
							fmt.Sprintf("Pay %d coins to enter?", fee),
							"Pay", func() {
								if !take194(p, 995, fee) {
									p.SendMessage("You don't have enough coins.")
									return
								}
								p.SetAttribute(
									"wilderness-bosses:fee-paid", true)
								p.SendMessage("You enter the boss cave. The Wilderness rules apply!")
								api.EmitCustomEvent("wilderness:rules",
									map[string]any{"player": p})
							},
							"Cancel", func() {})
						return true
					},
				})
		}
		bossDeath197(api, "wilderness-bosses:kills", "Wilderness boss",
			[]string{"callisto", "artio", "vet'ion", "calvar'ion",
				"venenatis", "spindel", "scorpia"},
			func(p *game.Player) {
				petRoll197(api, p, 13178, 1.0/2000)
				if randFloat197() < 0.005 {
					p.SendMessage("The boss drops a Voidwaker piece!")
				}
			})
	},
}

// --- Hueycoatl ------------------------------------------------------------

// hueycoatlShield197: the half-health shield threshold.
func hueycoatlShield197(headHP int) bool {
	return headHP <= 1250
}

const hueycoatlTotalHP197 = 5*250 + 2500 + 300

var HueycoatlPlugin = plugins.Plugin{
	Name:        "Hueycoatl",
	Description: "The Hueycoatl in the Darkfrost, Varlamore: a public or private fight with five body segments, Rain Fire, pillars, the half-health shield and a final phase.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Hueycoatl", api)
		api.PersistAttribute("hueycoatl:kills", 0)
		for _, object := range []string{
			"Chain", "Slope", "Meeting flag",
			"Meeting flag (private)", "Rockslide (private)"} {
			object := object
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Climb": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						private := strings.Contains(object, "private")
						p.SetAttribute("hueycoatl:inside-private", private)
						p.SetLocation(game.Location{X: 1528, Y: 3284})
						p.SendMessage("You climb to the Hueycoatl's summit.")
						if id := npcID195("hueycoatl"); id != 0 {
							api.SpawnNpc(id,
								game.Location{X: 1509, Y: 3290}, p)
						}
						return true
					},
				})
		}
		bossDeath197(api, "hueycoatl:kills", "Hueycoatl",
			[]string{"hueycoatl"}, func(p *game.Player) {
				petRoll197(api, p, 29836, 1.0/2500) // Nid family
				if randFloat197() < 0.01 {
					p.SendMessage("The Hueycoatl drops a tome of earth!")
				}
			})
	},
}

// --- Araxxor --------------------------------------------------------------

// araxxorEnraged197: enrage at 25% health.
func araxxorEnraged197(fraction float64) bool {
	return fraction <= 0.25
}

var AraxxorPlugin = plugins.Plugin{
	Name:        "Araxxor",
	Description: "Araxxor in the Morytania spider lair: a solo instance with eggs, acid specials, the 25% enrage, a harvestable corpse and Combat Achievements.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Araxxor", api)
		api.PersistAttribute("araxxor:kills", 0)
		api.PersistAttribute("araxxor:halberd-pieces", 0)
		api.OnNpcInteraction("Araxxor",
			map[string]plugins.NpcInteractionHandler{
				"Harvest": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if attrInt194(p, "araxxor:corpse") <= 0 {
						p.SendMessage("There is no corpse to harvest.")
						return true
					}
					p.SetAttribute("araxxor:corpse", 0)
					give194(p, 995, 30000)
					p.SendMessage("You harvest Araxxor's corpse for loot.")
					pieces := attrInt194(p, "araxxor:halberd-pieces")
					if pieces < 3 && randFloat197() < 0.02 {
						p.SetAttribute("araxxor:halberd-pieces", pieces+1)
						p.SendMessage("You find a noxious halberd piece!")
					}
					return true
				},
			})
		bossDeath197(api, "araxxor:kills", "Araxxor",
			[]string{"araxxor"}, func(p *game.Player) {
				p.SetAttribute("araxxor:corpse", 1)
				p.SendMessage("Araxxor collapses. Harvest the corpse for loot.")
				petRoll197(api, p, 29836, 1.0/3000) // Nid
			})
	},
}

// --- RoyalTitans ----------------------------------------------------------

// titanWeakness197: Branda is weak to water/ice, Eldric to
// fire (upstream elemental rows core).
func titanWeakness197(boss, element string) bool {
	switch strings.ToLower(boss) {
	case "branda":
		return element == "water" || element == "ice"
	case "eldric":
		return element == "fire"
	}
	return false
}

var RoyalTitansPlugin = plugins.Plugin{
	Name:        "RoyalTitans",
	Description: "Branda and Eldric in the Asgarnian Ice Dungeon: a 1-2 player instance with stomps, elemental rows, Elemental Blast and per-player corpse claims.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RoyalTitans", api)
		api.PersistAttribute("royal-titans:kills", 0)
		api.OnCustomEvent("twinflame:weakness", func(payload any) {
			if m, ok := payload.(map[string]any); ok {
				boss, _ := m["boss"].(string)
				element, _ := m["element"].(string)
				m["weak"] = titanWeakness197(boss, element)
			}
		})
		api.OnObjectInteractionNamed("Entrance",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(p.Location(), 2950, 9574, 40) &&
						!near196(event.Location, 2950, 9574, 40) {
						return false
					}
					p.SetLocation(game.Location{X: 2911, Y: 9573})
					api.SpawnNpc(12596, game.Location{X: 2906, Y: 9566}, p)
					api.SpawnNpc(14147, game.Location{X: 2914, Y: 9566}, p)
					p.SendMessage("Branda and Eldric stir in the ice dungeon.")
					return true
				},
			})
		for _, boss := range []string{"Branda the Fire Queen", "Eldric the Ice King"} {
			api.OnNpcInteraction(boss,
				map[string]plugins.NpcInteractionHandler{
					"Claim": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						if attrInt194(p, "royal-titans:corpse") <= 0 {
							p.SendMessage("There is no corpse to claim.")
							return true
						}
						p.SetAttribute("royal-titans:corpse", 0)
						give194(p, 995, 40000)
						p.SendMessage("You claim your share of the titan's loot.")
						return true
					},
				})
		}
		bossDeath197(api, "royal-titans:kills", "Royal Titan",
			[]string{"branda", "eldric"}, func(p *game.Player) {
				p.SetAttribute("royal-titans:corpse", 1)
				p.SendMessage("A titan falls. Claim the corpse for loot.")
			})
	},
}

// --- Nightmare ------------------------------------------------------------

// nightmarePhase197: phases by health fraction, Phosani
// adds a final phase.
func nightmarePhase197(fraction float64, phosani bool) string {
	switch {
	case fraction > 0.66:
		return "phase-one"
	case fraction > 0.33:
		return "phase-two"
	case phosani && fraction > 0.1:
		return "phase-three"
	default:
		return "final"
	}
}

var NightmarePlugin = plugins.Plugin{
	Name:        "Nightmare",
	Description: "The Nightmare and Phosani's Nightmare in Slepe: totems, husks, parasites, sleepwalkers and the sanctuary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Nightmare", api)
		api.PersistAttribute("nightmare:kills", 0)
		api.PersistAttribute("nightmare:phosani-kills", 0)
		for _, npc := range []string{"The Nightmare", "Phosani"} {
			npc := npc
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Challenge": func(event *plugins.NpcInteractionEvent) bool {
						p := event.Player
						phosani := npc == "Phosani"
						p.SetAttribute("nightmare:inside", true)
						enterInstance202(api, p, "nightmare", "The Nightmare", 1, 1)
						p.SetAttribute("nightmare:phosani", phosani)
						if phosani {
							p.SendMessage("Phosani's Nightmare awaits. This is a solo fight.")
						} else {
							p.SendMessage("You enter the Nightmare's dream.")
						}
						return true
					},
				})
		}
		for _, object := range []string{
			"Energy Barrier", "Pool of Nightmares"} {
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						p.SetAttribute("nightmare:inside", true)
						enterInstance202(api, p, "nightmare", "The Nightmare", 1, 1)
						p.SendMessage("You pass into the dream.")
						return true
					},
					"Leave": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						p.SetAttribute("nightmare:inside", false)
						exitInstance202(p, "nightmare")
						p.SendMessage("You leave the dream.")
						return true
					},
				})
		}
		bossDeath197(api, "nightmare:kills", "Nightmare",
			[]string{"nightmare"}, func(p *game.Player) {
				if attrBool194(p, "nightmare:phosani") {
					done := attrInt194(p, "nightmare:phosani-kills") + 1
					p.SetAttribute("nightmare:phosani-kills", done)
					p.SetAttribute("nightmare:phosani", false)
				}
				p.SetAttribute("nightmare:inside", false)
				exitInstance202(p, "nightmare")
				petRoll197(api, p, 24491, 1.0/2000) // Little nightmare
			})
	},
}

// --- DoomOfMokhaiotl ------------------------------------------------------

// doomDelve197: delve level rewards scale with depth.
func doomDelve197(level int) int {
	if level < 1 {
		return 0
	}
	return level * level * 1000
}

var DoomOfMokhaiotlPlugin = plugins.Plugin{
	Name:        "DoomOfMokhaiotl",
	Description: "The Doom of Mokhaiotl: the ruins' entrance, the lobby and the delves.",
	Register: func(api *plugins.Api) {
		instance.remember("DoomOfMokhaiotl", api)
		api.PersistAttribute("doom:delves", 0)
		api.PersistAttribute("doom:deepest", 0)
		for _, object := range []string{
			"Ruins", "Entrance", "Portal", "Stone"} {
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if !near196(p.Location(), 1310, 9557, 80) &&
							!near196(event.Location, 1310, 9557, 80) {
							return false
						}
						level := attrInt194(p, "doom:level") + 1
						p.SetAttribute("doom:level", level)
						p.SetAttribute("doom:in-delve", true)
						p.SendMessage(fmt.Sprintf(
							"You delve to level %d of the ruins.", level))
						return true
					},
					"Leave": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						level := attrInt194(p, "doom:level")
						if level > attrInt194(p, "doom:deepest") {
							p.SetAttribute("doom:deepest", level)
						}
						delves := attrInt194(p, "doom:delves") + 1
						p.SetAttribute("doom:delves", delves)
						p.SetAttribute("doom:level", 0)
						p.SetAttribute("doom:in-delve", false)
						give194(p, 995, doomDelve197(level))
						p.SendMessage(fmt.Sprintf(
							"You leave the delve with your loot. (deepest: %d)",
							attrInt194(p, "doom:deepest")))
						return true
					},
				})
		}
		bossDeath197(api, "doom:kills", "Doom of Mokhaiotl",
			[]string{"mokhaiotl", "doom"}, func(p *game.Player) {
				level := attrInt194(p, "doom:level")
				p.SendMessage(fmt.Sprintf(
					"The Doom falls on delve level %d. Delve deeper or leave with the loot.",
					level))
				petRoll197(api, p, 29836, 1.0/3000)
			})
	},
}
