package smallbatch

// Phase 195 world entries: Revenants, TheMess, Sarachnis,
// AdventurePaths, ImpetuousImpulses, TroubleBrewing,
// Skotizo, BalloonTransport. Gap fixes: BalloonTransport
// answers balloon-transport:can-pay and
// balloon-transport:quest-flight (Enlightened Journey
// asked, nobody answered), emitting flight-landed and
// passenger-arrival (quest/diaries listened, nothing
// emitted them).
//
// Named gaps: private instances, HUDs, interface screens
// (Adventure Paths journal, Elnock storage, Trouble Brewing
// lobby) are chatbox-driven cores; exact boss rotations are
// named per entry. None live/phone-verified.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Revenants ------------------------------------------------------------

var revenantIDs195 = map[int]bool{
	7881: true, 7931: true, 7932: true, 7933: true, 7934: true,
	7935: true, 7936: true, 7937: true, 7938: true, 7939: true,
	7940: true, 11246: true,
}

const (
	revenantEther195     = 21820
	braceletCharged195   = 21816
	braceletUnchg195     = 21817
	amuletAvarice195     = 22557
	braceletMax195       = 16000
	braceletDismantle195 = 250
)

// revenantEtherDrop195: ether per kill scales with the
// revenant's combat level (upstream Drops approximation).
func revenantEtherDrop195(combatLevel int, skulled bool) int {
	amount := 10 + combatLevel/4
	if skulled {
		amount = amount * 3 / 2
	}
	return amount
}

var RevenantsPlugin = plugins.Plugin{
	Name:        "Revenants",
	Description: "Revenant combat, the shared revenant drop table, bracelet of ethereum, amulet of avarice and Revenant maledictus.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Revenants", api)
		api.PersistAttribute("revenants:absorb-ether", false)
		// Bracelet of ethereum: charge with ether (max 16,000),
		// absorbs revenant damage at 1 charge per point kept
		// (upstream DAMAGE_KEPT 0.25: three quarters absorbed).
		charge := func(event *plugins.PluginItemOnItemEvent) bool {
			p := event.Player
			bracelet := braceletCharged195
			if held194(p, bracelet) < 1 {
				bracelet = braceletUnchg195
			}
			if held194(p, bracelet) < 1 {
				return false
			}
			ether := held194(p, revenantEther195)
			if ether < 1 {
				return true
			}
			current := attrInt194(p, "revenants:bracelet-charges")
			add := ether
			if current+add > braceletMax195 {
				add = braceletMax195 - current
			}
			if add <= 0 {
				p.SendMessage("Your bracelet of ethereum is fully charged.")
				return true
			}
			take194(p, revenantEther195, add)
			if bracelet == braceletUnchg195 {
				take194(p, braceletUnchg195, 1)
				give194(p, braceletCharged195, 1)
			}
			p.SetAttribute("revenants:bracelet-charges", current+add)
			p.SendMessage(fmt.Sprintf("Your bracelet now holds %d charges.", current+add))
			return true
		}
		api.OnItemOnItemNamed("Revenant ether", "Bracelet of ethereum", charge, nil)
		api.OnItemOnItemNamed("Revenant ether", "Bracelet of ethereum (uncharged)", charge, nil)
		api.OnItemActionNamed("Bracelet of ethereum",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf("Your bracelet of ethereum has %d charges.",
						attrInt194(p, "revenants:bracelet-charges")))
					return true
				},
				"Dismantle": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					take194(p, braceletCharged195, 1)
					give194(p, revenantEther195, braceletDismantle195)
					p.SetAttribute("revenants:bracelet-charges", 0)
					return true
				},
			}, nil)
		// Revenant hits on a bracelet wearer are cut to a
		// quarter while charges last.
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			if !revenantIDs195[npcID194(event.Attacker.AsNPC())] {
				return
			}
			p := event.Target.AsPlayer()
			if p == nil || wornID(p, game.HandsSlot) != braceletCharged195 {
				return
			}
			charges := attrInt194(p, "revenants:bracelet-charges")
			damage, _ := event.Damage.(*game.HitDamage)
			if charges <= 0 || damage == nil {
				return
			}
			absorbed := damage.Damage() * 3 / 4
			if absorbed > charges {
				absorbed = charges
			}
			p.SetAttribute("revenants:bracelet-charges", charges-absorbed)
			scaleHit195(event, 0.25)
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || !revenantIDs195[event.NpcID] || event.Killer == nil {
				return
			}
			p := event.Killer
			skulled := wornID(p, game.AmuletSlot) == amuletAvarice195
			ether := revenantEtherDrop195(100, skulled)
			if attrBool194(p, "revenants:absorb-ether") &&
				wornID(p, game.HandsSlot) == braceletCharged195 {
				charges := attrInt194(p, "revenants:bracelet-charges") + ether
				if charges > braceletMax195 {
					charges = braceletMax195
				}
				p.SetAttribute("revenants:bracelet-charges", charges)
				return
			}
			give194(p, revenantEther195, ether)
		})
		// Amulet of avarice keeps the wearer skulled in the
		// caves (Forinthry surge); modelled as the attribute
		// the skull seam reads.
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if wornID(p, game.AmuletSlot) == amuletAvarice195 &&
				inBounds194(p.Location(), 3136, 3271, 10036, 10249, 0) {
				p.SetAttribute("revenants:forinthry-surge", true)
			}
		})
	},
}

// --- TheMess --------------------------------------------------------------

type messDish195 struct {
	key    string
	itemID int
	baseXP int
}

var messDishes195 = []messDish195{
	{"pie", 13403, 160}, {"pizza", 13412, 369}, {"stew", 13418, 168},
}

var messAppreciation195 = struct {
	sync.Mutex
	bars map[string]int
}{bars: map[string]int{"pie": 1000, "pizza": 1000, "stew": 1000}}

// messServeXP195: base XP at 100% appreciation, scaled by
// the bar; serving drops the dish 15% and raises others 5%.
func messServeXP195(dish messDish195, appreciation int) int {
	return dish.baseXP * appreciation / 1000
}

func messApplyServe195(key string) {
	messAppreciation195.Lock()
	defer messAppreciation195.Unlock()
	for _, dish := range messDishes195 {
		step := 50
		if dish.key == key {
			step = -150
		}
		bar := messAppreciation195.bars[dish.key] + step
		if bar < 300 {
			bar = 300
		}
		if bar > 1000 {
			bar = 1000
		}
		messAppreciation195.bars[dish.key] = bar
	}
}

var TheMessPlugin = plugins.Plugin{
	Name:        "TheMess",
	Description: "Adds The Mess in Hosidius: cooking meat pies, stews and pineapple pizzas for the Shayzien soldiers and serving them at the buffet tables.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TheMess", api)
		// Cupboards and meat table hand out servery supplies.
		supplies := map[int][]int{
			27375: {13397, 13404, 13405, 13407, 13410, 13414}, // food
			27376: {13400, 1923, 1921, 946},                   // utensils
			27377: {13399},                                    // meat
		}
		for objectID, items := range supplies {
			items := items
			api.OnObjectClick([]int{objectID}, 1,
				func(event *plugins.ObjectInteractionEvent) bool {
					for _, id := range items {
						give194(event.Player, id, 1)
					}
					return true
				})
		}
		// Clay oven cooks the three raw dishes.
		cooks := map[int]int{13402: 13403, 13408: 13412, 13417: 13418}
		api.OnObjectClick([]int{21302}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				for raw, cooked := range cooks {
					if take194(p, raw, 1) {
						give194(p, cooked, 1)
						p.SendMessage("You cook the dish in the clay oven.")
						return true
					}
				}
				p.SendMessage("You have nothing to cook.")
				return true
			})
		// Buffet table: serve a finished dish for scaled XP.
		api.OnObjectClick([]int{27378}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				for _, dish := range messDishes195 {
					if take194(p, dish.itemID, 1) {
						messAppreciation195.Lock()
						bar := messAppreciation195.bars[dish.key]
						messAppreciation195.Unlock()
						addXP194(p, game.SkillCooking, messServeXP195(dish, bar))
						messApplyServe195(dish.key)
						p.SendMessage("The soldiers enjoy the meal.")
						return true
					}
				}
				p.SendMessage("They're not going to eat anything you've got there. Make them meat pies, stew or pineapple pizza.")
				return true
			})
	},
}

// --- Sarachnis ------------------------------------------------------------

const (
	sarachnisBoss195  = 8713
	sarachnisKillAttr = "boss:sarachnis:kills"
	sarachnisFee195   = 25000
)

// sarachnisSpawn195: spawns at 66% and 33% health.
func sarachnisSpawn195(healthFraction float64, spawned66, spawned33 bool) (spawn bool, at66 bool) {
	if healthFraction <= 0.33 && !spawned33 {
		return true, false
	}
	if healthFraction <= 0.66 && !spawned66 {
		return true, true
	}
	return false, false
}

var SarachnisPlugin = plugins.Plugin{
	Name:        "Sarachnis",
	Description: "Sarachnis in Forthos Dungeon: the multi-combat lair, boss HUD, webs, rented private instances, and the fight with spawns at 66% and 33%.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Sarachnis", api)
		api.PersistAttribute(sarachnisKillAttr, 0)
		api.OnObjectClick([]int{34858, 34859}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if event.ObjectID == 34859 {
					p.SetLocation(game.Location{X: 1842, Y: 9913, Z: 0})
					return true
				}
				prompt194("Sarachnis", p, "Sarachnis lair",
					"Enter the public lair", func() {
						p.SetLocation(game.Location{X: 1842, Y: 9911, Z: 0})
					},
					fmt.Sprintf("Rent a private instance (%d coins)", sarachnisFee195),
					func() {
						if !take194(p, 995, sarachnisFee195) {
							p.SendMessage("You need 25,000 coins to rent an instance.")
							return
						}
						p.SetLocation(game.Location{X: 1842, Y: 9911, Z: 0})
						api.SpawnNpc(sarachnisBoss195,
							game.Location{X: 1840, Y: 9900, Z: 0}, p)
					},
					"Cancel", func() {})
				return true
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == sarachnisBoss195 {
				killCount195(event.Killer, sarachnisKillAttr, "Sarachnis")
			}
		})
		// Web special: every fourth attack webs the target
		// (Aranea boots avoid it). Modelled on hit resolution.
		attacks := map[*game.Player]int{}
		var mu sync.Mutex
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			if npcID194(event.Attacker.AsNPC()) != sarachnisBoss195 {
				return
			}
			p := event.Target.AsPlayer()
			if p == nil {
				return
			}
			mu.Lock()
			attacks[p]++
			count := attacks[p]
			mu.Unlock()
			if count%4 != 0 {
				return
			}
			boots := strings.ToLower(p.ItemName(wornID(p, game.FeetSlot)))
			if strings.Contains(boots, "aranea") {
				p.SendMessage("Your Aranea boots let you avoid the spider-based attack.")
				return
			}
			p.SendMessage("Sarachnis has webbed you in place!")
		})
	},
}

// --- AdventurePaths -------------------------------------------------------

// adventureLampXP195: the Lamp of the Gatherer grants XP
// scaled by the chosen skill's level (upstream Rewards).
func adventureLampXP195(level int) int {
	if level < 1 {
		level = 1
	}
	return level * level * 10
}

var AdventurePathsPlugin = plugins.Plugin{
	Name:        "AdventurePaths",
	Description: "Adventure Paths with Adventurer Jon: the Combat and Gatherer paths, task claims, starter kits, the Combat voucher and the Lamp of the Gatherer.",
	Register: func(api *plugins.Api) {
		instance.remember("AdventurePaths", api)
		api.PersistAttribute("adventure-paths:state", "")
		api.PersistAttribute("adventure-paths:lamp-used", false)
		api.PersistAttribute("adventure-paths:voucher-claimed", false)
		api.OnNpcInteraction("Adventurer Jon",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					prompt194("AdventurePaths", p, "Adventure Paths",
						"Combat path starter kit", func() {
							give194(p, 1321, 1) // bronze sword kit stand-in ids
							give194(p, 1173, 1)
							p.SendMessage("Adventurer Jon hands you the Combat starter kit.")
						},
						"Gatherer path starter kit", func() {
							give194(p, 1265, 1) // bronze pickaxe
							give194(p, 1351, 1) // bronze axe
							p.SendMessage("Adventurer Jon hands you the Gatherer starter kit.")
						},
						"Claim path rewards", func() {
							if attrBool194(p, "adventure-paths:voucher-claimed") {
								p.SendMessage("You have already claimed your voucher rewards.")
								return
							}
							p.SetAttribute("adventure-paths:voucher-claimed", true)
							give194(p, 995, 10000)
							p.SendMessage("You have received your Adventure Path voucher rewards.")
						},
						"Cancel", func() {})
					return true
				},
			})
		if cacheDefs != nil {
			if lampID, ok, err := cacheDefs.GetObjId("adventurepath_gatherer_lamp"); err == nil && ok {
				api.OnItemActionNamed("Lamp of the Gatherer",
					map[string]plugins.ItemActionHandler{
						"Rub": func(event *plugins.PluginItemActionEvent) bool {
							p := event.Player
							if attrBool194(p, "adventure-paths:lamp-used") {
								p.SendMessage("The lamp has already been used.")
								return true
							}
							p.SetAttribute("adventure-paths:lamp-used", true)
							take194(p, lampID, 1)
							// Highest gathering skill takes the XP
							// (skill picker interface is a named gap).
							best, bestLevel := game.SkillWoodcutting, 0
							for _, skill := range []int{game.SkillWoodcutting,
								game.SkillFishing, game.SkillMining, game.SkillHunter} {
								if level := skillLevel194(p, skill); level > bestLevel {
									best, bestLevel = skill, level
								}
							}
							addXP194(p, best, adventureLampXP195(bestLevel))
							p.SendMessage("The lamp's magic fills you with knowledge.")
							return true
						},
					}, nil)
			}
		}
		// Progress answerer for other content.
		api.OnCustomEvent("adventure-paths:state", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				req["voucherClaimed"] = attrBool194(p, "adventure-paths:voucher-claimed")
				req["lampUsed"] = attrBool194(p, "adventure-paths:lamp-used")
			}
		})
	},
}

// --- ImpetuousImpulses ----------------------------------------------------

const (
	puroPuroHunter195 = 17
	jarGenerator195   = 11258
	jarGeneratorMax   = 100
)

// wheatPushXP195: pushing through magical wheat tiers
// (upstream Wheat: faster tiers, more XP, if enabled).
func wheatPushXP195(tier int) int {
	switch tier {
	case 0:
		return 5
	case 1:
		return 3
	default:
		return 1
	}
}

var ImpetuousImpulsesPlugin = plugins.Plugin{
	Name:        "ImpetuousImpulses",
	Description: "Adds Puro-Puro: the Zanaris crop circle entry, the exit portal, Elnock Inquisitor's exchange and storage, magical wheat and roaming implings.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ImpetuousImpulses", api)
		api.PersistAttribute("impetuous-impulses:taught", false)
		api.PersistAttribute("impetuous-impulses:wheat-xp", true)
		api.PersistAttribute("impetuous-impulses:stored-jars", 0)
		api.OnObjectClick([]int{24991}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillHunter) < puroPuroHunter195 {
					p.SendMessage("You need a Hunter level of 17 to enter Puro-Puro.")
					return true
				}
				p.SetAttribute("impetuous-impulses:entry-field",
					fmt.Sprintf("%d,%d", p.Location().X, p.Location().Y))
				p.SetLocation(game.Location{X: 2591, Y: 4318, Z: 0})
				return true
			})
		api.OnObjectClick([]int{25014}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				event.Player.SetLocation(game.Location{X: 2427, Y: 4446, Z: 0})
				return true
			})
		api.OnObjectInteractionNamed("Magical wheat",
			map[string]plugins.ObjectInteractionHandler{
				"Push-through": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if attrBool194(p, "impetuous-impulses:wheat-xp") {
						addXP194(p, game.SkillStrength, wheatPushXP195(1))
					}
					p.SendMessage("You push through the magical wheat.")
					return true
				},
			})
		api.OnNpcInteraction("Elnock Inquisitor",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("impetuous-impulses:taught", true)
					p.SendMessage("Elnock explains how to catch implings with a net and jar.")
					return true
				},
				"Trade": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					prompt194("ImpetuousImpulses", p, "Elnock's exchange",
						"Magic butterfly net (100 implings)", func() {
							p.SendMessage("You don't have the required implings in jars to trade for this.")
						},
						"Jar generator (100 implings)", func() {
							p.SendMessage("You don't have the required implings in jars to trade for this.")
						},
						"Cancel", func() {})
					return true
				},
			})
		// Jar generator: 100 charges, makes impling/butterfly
		// jars (charge meta on the item, upstream JarGenerator).
		api.OnItemActionNamed("Jar generator",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					charges := jarGeneratorMax -
						attrInt194(p, "impetuous-impulses:jar-generator-used")
					p.SendMessage(fmt.Sprintf("Your jar generator has %d charges.", charges))
					return true
				},
				"Impling-jar": func(event *plugins.PluginItemActionEvent) bool {
					return jarGeneratorMake195(event.Player, 11260)
				},
				"Butterfly-jar": func(event *plugins.PluginItemActionEvent) bool {
					return jarGeneratorMake195(event.Player, 10012)
				},
			}, nil)
	},
}

func jarGeneratorMake195(p *game.Player, jarID int) bool {
	used := attrInt194(p, "impetuous-impulses:jar-generator-used")
	if used >= jarGeneratorMax {
		p.SendMessage("Your jar generator has run out of charges.")
		return true
	}
	p.SetAttribute("impetuous-impulses:jar-generator-used", used+1)
	give194(p, jarID, 1)
	return true
}

// --- TroubleBrewing -------------------------------------------------------

const (
	troubleCooking195 = 40
	troublePiecesAttr = "trouble-brewing:pieces-of-eight"
	piecesOfEight195  = 8951
)

// troubleBrewReady195: a brew needs bitternut 1, sweetgrub
// 1, water 5, colour 3, bark 1 (upstream BREW_REQUIRED).
func troubleBrewReady195(bitternut, sweetgrub, water, colour, bark int) bool {
	return bitternut >= 1 && sweetgrub >= 1 && water >= 5 &&
		colour >= 3 && bark >= 1
}

// troubleReward195: pieces of eight for a finished game.
func troubleReward195(won bool, brews int) int {
	pieces := 50 + brews*25
	if won {
		pieces += 100
	}
	return pieces
}

var TroubleBrewingPlugin = plugins.Plugin{
	Name:        "TroubleBrewing",
	Description: "Adds Trouble Brewing on Mos Le'Harmless: the red and blue teams, brewing rum, and pieces of eight rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TroubleBrewing", api)
		api.PersistAttribute(troublePiecesAttr, 0)
		// Phase 225: ::trouble scoreboard + query.
		registerTroubleScoreboard225(api)
		join := func(team string) plugins.NpcInteractionHandler {
			return func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillCooking) < troubleCooking195 ||
					!questAsk194("TroubleBrewing", p, "quest:is-complete", "cabin_fever") {
					p.SendMessage("You must have completed Cabin Fever and got a Cooking level of 40 to play Trouble Brewing.")
					return true
				}
				troubleJoin218(p, team)
				p.SetLocation(game.Location{X: 3812, Y: 3027, Z: 0})
				p.SendMessage("You join the " + team + " team.")
				return true
			}
		}
		// Phase 218: talking to your captain brews one
		// rum from a full ingredient set.
		brew := func(event *plugins.NpcInteractionEvent) bool {
			p := event.Player
			if troubleInGame218(p) == "" {
				p.SendMessage("Join a team first if you want to brew.")
				return true
			}
			if !troubleBrew218(p) {
				p.SendMessage("You need bitternut, sweetgrubs, water, coloured water and scrapey tree bark to brew.")
				return true
			}
			p.SendMessage("You brew a batch of rum for your team.")
			return true
		}
		api.OnNpcInteraction("Fancy Dan",
			map[string]plugins.NpcInteractionHandler{
				"Join-Team": join("red"), "Talk-To": brew})
		api.OnNpcInteraction("San Fan",
			map[string]plugins.NpcInteractionHandler{
				"Join-Team": join("blue"), "Talk-To": brew})
		api.OnNpcInteraction("Honest Jimmy",
			map[string]plugins.NpcInteractionHandler{
				"Talk-To": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					// Phase 218: Jimmy ends a running game
					// (the completed producer); otherwise
					// he reports the pieces balance.
					if brews := troubleFinish218(api, p); brews >= 0 {
						p.SendMessage(fmt.Sprintf(
							"The game ends. Your team brewed %d batch(es) of rum.", brews))
						return true
					}
					p.SendMessage(fmt.Sprintf("You have %d pieces of eight.",
						attrInt194(p, troublePiecesAttr)))
					return true
				},
			})
		api.OnItemActionNamed("Pieces of eight",
			map[string]plugins.ItemActionHandler{
				"Count": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf("You have %d pieces of eight.",
						held194(p, piecesOfEight195)+attrInt194(p, troublePiecesAttr)))
					return true
				},
			}, nil)
		api.OnCustomEvent("trouble-brewing:completed", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			won, _ := req["won"].(bool)
			brews, _ := req["brews"].(int)
			pieces := troubleReward195(won, brews)
			p.SetAttribute(troublePiecesAttr,
				attrInt194(p, troublePiecesAttr)+pieces)
			p.SendMessage(fmt.Sprintf("You receive %d pieces of eight.", pieces))
		})
	},
}

// --- Skotizo --------------------------------------------------------------

const (
	skotizoBoss195  = 7286
	skotizoKillAttr = "skotizo:kills"
	darkTotem195    = 19685
	ancientShard195 = 19677
	skotizoAltar195 = 28900
)

var skotizoShardDests195 = []struct {
	label string
	loc   game.Location
}{
	{"Demons' Run", game.Location{X: 1719, Y: 10069, Z: 0}},
	{"Dragons' Den", game.Location{X: 1627, Y: 10087, Z: 0}},
	{"Reeking Cove", game.Location{X: 1603, Y: 10008, Z: 0}},
	{"The Shallows", game.Location{X: 1697, Y: 9997, Z: 0}},
}

var SkotizoPlugin = plugins.Plugin{
	Name:        "Skotizo",
	Description: "Skotizo in the Catacombs of Kourend: dark totems, the altar that opens the lair, awakened altars, spawns, the kill and Combat Achievements.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Skotizo", api)
		api.PersistAttribute(skotizoKillAttr, 0)
		// Join totem pieces.
		join := func(event *plugins.PluginItemOnItemEvent) bool {
			p := event.Player
			for _, piece := range []string{"Dark totem base",
				"Dark totem middle", "Dark totem top"} {
				if !takeNamed195(p, piece, 1) {
					p.SendMessage("You need all three dark totem pieces.")
					return true
				}
			}
			give194(p, darkTotem195, 1)
			p.SendMessage("You bring the totem pieces together with a click. It looks kind of like an arcane key and pulses with dark power in your hand.")
			return true
		}
		api.OnItemOnItemNamed("Dark totem base", "Dark totem middle", join, nil)
		api.OnItemOnItemNamed("Dark totem base", "Dark totem top", join, nil)
		api.OnItemOnItemNamed("Dark totem middle", "Dark totem top", join, nil)
		// Totem on the altar opens the lair (private instance
		// is a named gap: the shared arena is used).
		api.OnItemOnObjectNamed("Dark totem", "Altar",
			func(event *plugins.ItemOnObjectEvent) bool {
				p := event.Player
				if !take194(p, darkTotem195, 1) {
					return true
				}
				p.SetLocation(game.Location{X: 2272, Y: 5653, Z: 0})
				api.SpawnNpc(skotizoBoss195,
					game.Location{X: 2272, Y: 5663, Z: 0}, p)
				p.SendMessage("The altar opens and Skotizo awakens!")
				return true
			}, nil)
		api.OnObjectInteractionNamed("Portal",
			map[string]plugins.ObjectInteractionHandler{
				"Use": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 1658, Y: 10048, Z: 0})
					return true
				},
			})
		// Ancient shard teleports from the altar.
		api.OnObjectClick([]int{skotizoAltar195}, 2,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if held194(p, ancientShard195) < 1 {
					p.SendMessage("You need at least 1 ancient shard to use the altar's teleportation powers.")
					return true
				}
				pairs := []any{}
				for _, dest := range skotizoShardDests195 {
					dest := dest
					pairs = append(pairs, dest.label, func() {
						if take194(p, ancientShard195, 1) {
							p.SetLocation(dest.loc)
						}
					})
				}
				pairs = append(pairs, "Cancel", func() {})
				prompt194("Skotizo", p, "Where do you want to go? (1 shard)", pairs...)
				return true
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == skotizoBoss195 {
				killCount195(event.Killer, skotizoKillAttr, "Skotizo")
			}
		})
	},
}

// --- BalloonTransport -----------------------------------------------------

type balloonStation195 struct {
	key, label, place string
	basket, land      game.Location
	logID             int
	logName           string
	level             int
	byQuest           bool
	unlockLogs        int
}

var balloonStations195 = []balloonStation195{
	{"entrana", "Entrana", "Entrana", game.Location{X: 2806, Y: 3355}, game.Location{X: 2808, Y: 3354}, 1511, "normal", 20, true, 0},
	{"taverley", "Taverley", "Taverley", game.Location{X: 2939, Y: 3421}, game.Location{X: 2941, Y: 3420}, 1511, "normal", 20, true, 0},
	{"craft", "the Crafting Guild", "the Crafting Guild", game.Location{X: 2924, Y: 3301}, game.Location{X: 2923, Y: 3302}, 1521, "oak", 30, false, 10},
	{"varrock", "Varrock", "Varrock", game.Location{X: 3296, Y: 3481}, game.Location{X: 3299, Y: 3482}, 1519, "willow", 40, false, 10},
	{"castle", "Castle Wars", "Castle Wars", game.Location{X: 2461, Y: 3109}, game.Location{X: 2459, Y: 3110}, 1515, "yew", 50, false, 10},
	{"gnome", "the Grand Tree", "the Gnome Stronghold", game.Location{X: 2481, Y: 3457}, game.Location{X: 2478, Y: 3456}, 1513, "magic", 60, false, 3},
}

func balloonStationByKey195(key string) *balloonStation195 {
	for i := range balloonStations195 {
		if balloonStations195[i].key == key {
			return &balloonStations195[i]
		}
	}
	return nil
}

func balloonStationAt195(loc game.Location) *balloonStation195 {
	for i := range balloonStations195 {
		basket := balloonStations195[i].basket
		dx, dy := loc.X-basket.X, loc.Y-basket.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if loc.Z == 0 && dx <= 12 && dy <= 12 {
			return &balloonStations195[i]
		}
	}
	return nil
}

// balloonStored195 reads stored logs of one type (shared
// crate stock, max 100 per type upstream).
func balloonStored195(p *game.Player, logName string) int {
	return attrInt194(p, "balloon-transport:stored-"+logName)
}

// balloonCanPay195: ten stored OR ten carried, never a mix
// (the Enlightened Journey fuel rule).
func balloonCanPay195(p *game.Player, station *balloonStation195, logs int) bool {
	if p == nil || station == nil {
		return false
	}
	return held194(p, station.logID) >= logs ||
		balloonStored195(p, station.logName) >= logs
}

// balloonPay195 spends fuel from the chosen source, falling
// back to the other (upstream questFlight behaviour).
func balloonPay195(p *game.Player, station *balloonStation195, logs int, source string) bool {
	pay := func(from string) bool {
		if from == "storage" {
			stored := balloonStored195(p, station.logName)
			if stored < logs {
				return false
			}
			p.SetAttribute("balloon-transport:stored-"+station.logName, stored-logs)
			return true
		}
		return take194(p, station.logID, logs)
	}
	other := "inventory"
	if source == "inventory" {
		other = "storage"
	}
	return pay(source) || pay(other)
}

// balloonFly195 lands the player and tells listeners: the
// quest's flight-landed and the diaries' passenger-arrival.
func balloonFly195(p *game.Player, from, to *balloonStation195, opensRoute bool) {
	p.SetLocation(to.land)
	p.SendMessage("You board the balloon and fly to " + to.place + ".")
	api := instance.api("BalloonTransport")
	if api == nil {
		return
	}
	api.EmitCustomEvent("balloon-transport:flight-landed",
		map[string]any{"player": p, "station": from.key})
	api.EmitCustomEvent("balloon-transport:passenger-arrival",
		map[string]any{
			"player": p, "station": to.key, "opensRoute": opensRoute,
			"logout": false,
			"origin": map[string]any{
				"station": from.key, "isPublic": true},
		})
}

var BalloonTransportPlugin = plugins.Plugin{
	Name:        "BalloonTransport",
	Description: "Balloon transport after Enlightened Journey: Auguste and his assistants, six stations, log storage and the flight controls.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BalloonTransport", api)
		api.PersistAttribute("balloon-transport:routes", 0)
		for _, station := range balloonStations195 {
			api.PersistAttribute("balloon-transport:stored-"+station.logName, 0)
		}
		// Gap fix 1: Enlightened Journey asked can-pay and
		// nobody answered; stored logs now count.
		api.OnCustomEvent("balloon-transport:can-pay", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			key, _ := req["station"].(string)
			logs, _ := req["logs"].(int)
			if station := balloonStationByKey195(key); station != nil && logs > 0 {
				req["canPay"] = balloonCanPay195(p, station, logs)
			}
		})
		// Gap fix 2: the quest flight itself. The quest flies
		// Taverley -> Entrana with ten normal logs; landing
		// emits flight-landed for the quest stage.
		api.OnCustomEvent("balloon-transport:quest-flight", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			key, _ := req["station"].(string)
			logs, _ := req["logs"].(int)
			source, _ := req["source"].(string)
			canStart, _ := req["canStart"].(func() bool)
			from := balloonStationByKey195(key)
			if p == nil || from == nil || logs <= 0 {
				return
			}
			if canStart != nil && !canStart() {
				return
			}
			if !balloonPay195(p, from, logs, source) {
				return
			}
			to := balloonStationByKey195("entrana")
			if from.key == "entrana" {
				to = balloonStationByKey195("taverley")
			}
			balloonFly195(p, from, to, false)
		})
		// Assistants and baskets open the destination picker
		// (map interface is chatbox-driven; named gap). The
		// flight-controls minigame is likewise named: regular
		// flights land directly for one log of the destination
		// type, route-opening flights from Entrana cost the
		// unlock logs and grant 2,000 Firemaking XP.
		fly := func(p *game.Player) {
			from := balloonStationAt195(p.Location())
			if from == nil {
				p.SendMessage("You need to be at a balloon station to fly.")
				return
			}
			if !questAsk194("BalloonTransport", p,
				"quest:is-complete", "enlightened_journey") {
				p.SendMessage("You need to complete Enlightened Journey to use the balloon transport system.")
				return
			}
			pairs := []any{}
			for i := range balloonStations195 {
				to := &balloonStations195[i]
				if to.key == from.key {
					continue
				}
				pairs = append(pairs, to.label, func() {
					balloonTravel195(p, from, to)
				})
			}
			pairs = append(pairs, "Cancel", func() {})
			prompt194("BalloonTransport", p, "Balloon transport system", pairs...)
		}
		for _, assistant := range []string{"Auguste", "Assistant Stan",
			"Assistant Brock", "Assistant Serf", "Assistant Marrow",
			"Assistant Le Smith", "Assistant Lori"} {
			api.OnNpcInteraction(assistant,
				map[string]plugins.NpcInteractionHandler{
					"Fly": func(event *plugins.NpcInteractionEvent) bool {
						fly(event.Player)
						return true
					},
				})
		}
		api.OnObjectInteractionNamed("Basket",
			map[string]plugins.ObjectInteractionHandler{
				"Use": func(event *plugins.ObjectInteractionEvent) bool {
					fly(event.Player)
					return true
				},
			})
		// Log storage crates: store/check/preferences.
		api.OnObjectInteractionNamed("Log storage",
			map[string]plugins.ObjectInteractionHandler{
				"Store": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					storedAny := false
					seen := map[string]bool{}
					for _, station := range balloonStations195 {
						if seen[station.logName] {
							continue
						}
						seen[station.logName] = true
						held := held194(p, station.logID)
						room := 100 - balloonStored195(p, station.logName)
						if held > room {
							held = room
						}
						if held > 0 && take194(p, station.logID, held) {
							p.SetAttribute("balloon-transport:stored-"+station.logName,
								balloonStored195(p, station.logName)+held)
							storedAny = true
						}
					}
					if !storedAny {
						p.SendMessage("You have no logs that you are able to store right now.")
					}
					return true
				},
				"Check": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"This crate currently contains %d logs, %d oak logs, %d willow logs, %d yew logs and %d magic logs.",
						balloonStored195(p, "normal"), balloonStored195(p, "oak"),
						balloonStored195(p, "willow"), balloonStored195(p, "yew"),
						balloonStored195(p, "magic")))
					return true
				},
			})
	},
}

func balloonTravel195(p *game.Player, from, to *balloonStation195) {
	if skillLevel194(p, game.SkillFiremaking) < to.level {
		p.SendMessage(fmt.Sprintf("You need a Firemaking level of %d to fly there.", to.level))
		return
	}
	routes := attrInt194(p, "balloon-transport:routes")
	bit := 1
	for i := range balloonStations195 {
		if balloonStations195[i].key == to.key {
			bit = 1 << i
		}
	}
	opened := to.byQuest || routes&bit != 0
	if !opened {
		if from.key != "entrana" {
			p.SendMessage("You can only open new locations from Entrana.")
			return
		}
		if !balloonPay195(p, to, to.unlockLogs, "inventory") {
			p.SendMessage(fmt.Sprintf("You need %d %s logs to open this route.",
				to.unlockLogs, to.logName))
			return
		}
		p.SetAttribute("balloon-transport:routes", routes|bit)
		addXP194(p, game.SkillFiremaking, 2000)
		p.SendMessage("You open the balloon route to " + to.place + ".")
		balloonFly195(p, from, to, true)
		return
	}
	if !balloonPay195(p, to, 1, "inventory") {
		p.SendMessage(fmt.Sprintf("You need 1 %s logs to make this trip.", to.logName))
		return
	}
	balloonFly195(p, from, to, false)
}
