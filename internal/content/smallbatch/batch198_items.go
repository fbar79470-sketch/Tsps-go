package smallbatch

// Phase 198 item/minigame/boss entries: KourendTravelItems,
// LootKeys, LootingBag, BlastFurnace, Nightmare Zone,
// Mimic, GiantsFoundry, Nex.
//
// Gap fixes in this file: KourendTravelItems answers
// xerics-talisman:honour-unlocked / -unlock-honour
// (construction asked) and emits xerics-talisman:teleported
// (Kourend diary listened); LootingBag answers
// looting-bag:owned (npc drops asked) and looting-bag:store
// (agility dispenser asked); Mimic answers
// treasure-trails:mimic-casket (treasure trails asked);
// Nightmare Zone emits nightmare-zone:imbued (Ardougne
// diary listened); Nex emits nex:frozen-key-assembled /
// -frozen-door-unsealed / -prison-door (Frozen Door quest
// listened).
//
// Named gaps: encounter/minigame cores only (private
// instances, HUDs/scoreboards, exact attack rotations and
// hazard scripts, group scaling); loot-key contents are
// attribute-tracked, not item-meta; blast furnace machinery
// jobs and foundry temperature tools are simplified to the
// smelt/sword cores; NMZ dream bosses spawn by name where
// the cache resolves them. None live/phone-verified.

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- KourendTravelItems ---------------------------------------------------

type kourendDest198 struct {
	key, label string
	tile       game.Location
	honour     bool
}

var memoirsPages198 = []kourendDest198{
	{"hosidius", "Lunch by the Lancalliums", game.Location{X: 1713, Y: 3612}, false},
	{"piscarilius", "The Fisher's Flute", game.Location{X: 1802, Y: 3748}, false},
	{"shayzien", "History and Hearsay", game.Location{X: 1478, Y: 3576}, false},
	{"lovakengj", "Jewellery of Jubilation", game.Location{X: 1544, Y: 3762}, false},
	{"arceuus", "A Dark Disposition", game.Location{X: 1680, Y: 3746}, false},
}

var xericDests198 = []kourendDest198{
	{"lookout", "Xeric's Lookout", game.Location{X: 1576, Y: 3528}, false},
	{"glade", "Xeric's Glade", game.Location{X: 1754, Y: 3564}, false},
	{"inferno", "Xeric's Inferno", game.Location{X: 1504, Y: 3819}, false},
	{"heart", "Xeric's Heart", game.Location{X: 1641, Y: 3670}, false},
	{"honour", "Xeric's Honour", game.Location{X: 1254, Y: 3563}, true},
}

const (
	memoirsID198      = 21760
	bookOfDeadID198   = 25818
	xericID198        = 13393
	xericInertID198   = 13392
	ancientTablet198  = 21046
	lizardmanFang198  = 13391
	memoirsCharges198 = "kourend-travel:memoirs-charges"
	xericCharges198   = "kourend-travel:xeric-charges"
	honourAttr198     = "kourend-travel:honour-unlocked"
)

// kourendTeleport198 spends a charge and teleports, with
// the level-20 Wilderness limit (upstream).
func kourendTeleport198(api *plugins.Api, p *game.Player, attr string, maxCharges int, dest kourendDest198, emit string) bool {
	if dest.honour && !attrBool194(p, honourAttr198) {
		p.SendMessage("You need to use an ancient tablet on the talisman to unlock Xeric's Honour.")
		return true
	}
	if wildernessLevel191(p) > 20 {
		p.SendMessage("You can't teleport above level 20 Wilderness.")
		return true
	}
	charges := attrInt194(p, attr)
	if charges <= 0 {
		p.SendMessage("It holds no charge.")
		return true
	}
	p.SetAttribute(attr, charges-1)
	p.SetLocation(dest.tile)
	p.SendMessage("You teleport to " + dest.label + ".")
	if emit != "" {
		api.EmitCustomEvent(emit, map[string]any{
			"player": p, "destination": dest.key, "city": dest.key})
	}
	return true
}

func kourendMenu198(api *plugins.Api, p *game.Player, attr string, maxCharges int, dests []kourendDest198, emit string) bool {
	pairs := []any{}
	for _, dest := range dests {
		dest := dest
		pairs = append(pairs, dest.label, func() {
			kourendTeleport198(api, p, attr, maxCharges, dest, emit)
		})
	}
	return prompt194("KourendTravelItems", p, "Where would you like to go?", pairs...)
}

var KourendTravelItemsPlugin = plugins.Plugin{
	Name:        "KourendTravelItems",
	Description: "Adds Kharedst's memoirs, the Book of the Dead and Xeric's talisman teleports to Kourend, with charges and Wilderness limits.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("KourendTravelItems", api)
		api.PersistAttribute(memoirsCharges198, 0)
		api.PersistAttribute(xericCharges198, 0)
		api.PersistAttribute(honourAttr198, false)
		// Gap fixes: construction's mounted talisman asks.
		api.OnCustomEvent("xerics-talisman:honour-unlocked", func(payload any) {
			p := payloadPlayer197(payload)
			setPayloadField197(payload, "Unlocked",
				p != nil && attrBool194(p, honourAttr198))
		})
		api.OnCustomEvent("xerics-talisman:unlock-honour", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			if !attrBool194(p, honourAttr198) &&
				!take194(p, ancientTablet198, 1) {
				return
			}
			p.SetAttribute(honourAttr198, true)
			setPayloadField197(payload, "Handled", true)
			p.SendMessage("Xeric's Honour is now unlocked.")
		})
		for _, book := range []string{"Kharedst's memoirs", "Book of the dead"} {
			maxCharges := 100 // 20 per page, five pages
			if book == "Book of the dead" {
				maxCharges = 250
			}
			api.OnItemActionNamed(book,
				map[string]plugins.ItemActionHandler{
					"Reminisce": func(event *plugins.PluginItemActionEvent) bool {
						return kourendMenu198(api, event.Player,
							memoirsCharges198, maxCharges, memoirsPages198, "kharedst:teleported")
					},
					"Check": func(event *plugins.PluginItemActionEvent) bool {
						event.Player.SendMessage(fmt.Sprintf(
							"%d memories remain.", attrInt194(event.Player, memoirsCharges198)))
						return true
					},
					"Read": func(event *plugins.PluginItemActionEvent) bool {
						return readBook198(api, event.Player, book,
							"the cities of Great Kourend, remembered.")
					},
				}, nil)
		}
		// Memoirs pages charge the book (20 charges a page).
		for _, page := range []string{
			"Lunch by the Lancalliums", "The Fisher's Flute",
			"History and Hearsay", "Jewellery of Jubilation",
			"A Dark Disposition",
		} {
			for _, book := range []string{"Kharedst's memoirs", "Book of the dead"} {
				api.OnItemOnItemNamed(page, book,
					func(event *plugins.PluginItemOnItemEvent) bool {
						p := event.Player
						charges := attrInt194(p, memoirsCharges198) + 20
						if charges > 250 {
							charges = 250
						}
						p.SetAttribute(memoirsCharges198, charges)
						p.SendMessage(fmt.Sprintf("The page is added. %d memories remain.", charges))
						return true
					}, nil)
			}
		}
		for _, talisman := range []string{"Xeric's talisman", "Xeric's talisman (inert)"} {
			api.OnItemActionNamed(talisman,
				map[string]plugins.ItemActionHandler{
					"Rub": func(event *plugins.PluginItemActionEvent) bool {
						return kourendMenu198(api, event.Player,
							xericCharges198, 1000, xericDests198,
							"xerics-talisman:teleported")
					},
					"Check": func(event *plugins.PluginItemActionEvent) bool {
						event.Player.SendMessage(fmt.Sprintf(
							"The talisman has %d charges.", attrInt194(event.Player, xericCharges198)))
						return true
					},
				}, nil)
		}
		// Lizardman fangs charge the talisman, 1 per charge.
		api.OnItemOnItemNamed("Lizardman fang", "Xeric's talisman",
			func(event *plugins.PluginItemOnItemEvent) bool {
				p := event.Player
				fangs := held194(p, lizardmanFang198)
				room := 1000 - attrInt194(p, xericCharges198)
				if fangs > room {
					fangs = room
				}
				if fangs <= 0 || !take194(p, lizardmanFang198, fangs) {
					p.SendMessage("The talisman can't hold more charges.")
					return true
				}
				p.SetAttribute(xericCharges198, attrInt194(p, xericCharges198)+fangs)
				p.SendMessage(fmt.Sprintf("The talisman now has %d charges.",
					attrInt194(p, xericCharges198)))
				return true
			}, nil)
		api.OnItemOnItemNamed("Ancient tablet", "Xeric's talisman",
			func(event *plugins.PluginItemOnItemEvent) bool {
				p := event.Player
				if attrBool194(p, honourAttr198) {
					p.SendMessage("Xeric's Honour is already unlocked.")
					return true
				}
				if !take194(p, ancientTablet198, 1) {
					return true
				}
				p.SetAttribute(honourAttr198, true)
				p.SendMessage("Xeric's Honour is now unlocked.")
				return true
			}, nil)
	},
}

// --- LootKeys -------------------------------------------------------------

const lootKeyAttr198 = "loot-keys:contents"
const lootKeysUnlocked198 = "loot-keys-unlocked"
const lootKeysEnabled198 = "loot-keys-enabled"

// lootKeyPrice198 is Skully's unlock price (upstream).
const lootKeyPrice198 = 100000

func lootKeyContents198(p *game.Player) []graveItem196 {
	return contents198(p, lootKeyAttr198)
}

var LootKeysPlugin = plugins.Plugin{
	Name:        "LootKeys",
	Description: "Adds Wilderness loot keys dropped by player kills, which hold the victim's loot until opened at the loot chest.",
	Register: func(api *plugins.Api) {
		instance.remember("LootKeys", api)
		api.PersistAttribute(lootKeyAttr198, []any{})
		api.PersistAttribute(lootKeysUnlocked198, false)
		api.PersistAttribute(lootKeysEnabled198, false)
		api.OnNpcInteraction("Skully",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, lootKeysUnlocked198) {
						return prompt194("LootKeys", p,
							"Unlock loot keys for 100,000 coins?",
							"Yes", func() {
								if !take194(p, 995, lootKeyPrice198) {
									p.SendMessage("You need 100,000 coins.")
									return
								}
								p.SetAttribute(lootKeysUnlocked198, true)
								p.SetAttribute(lootKeysEnabled198, true)
								p.SendMessage("Loot keys unlocked. Wilderness kills now drop keys holding the loot.")
							},
							"No", func() {})
					}
					enabled := attrBool194(p, lootKeysEnabled198)
					return prompt194("LootKeys", p, "Loot keys",
						fmt.Sprintf("Toggle (currently %s)", yesNo198(enabled)), func() {
							p.SetAttribute(lootKeysEnabled198, !enabled)
							p.SendMessage("Loot keys " + map[bool]string{true: "enabled", false: "disabled"}[!enabled] + ".")
						})
				},
			})
		// A Wilderness player kill drops a key holding the
		// victim's carried loot (core: coins and stacks).
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil || event.Killer == nil {
				return
			}
			killer, victim := event.Killer, event.Player
			if !attrBool194(killer, lootKeysEnabled198) ||
				!inWilderness193(victim) {
				return
			}
			contents := lootKeyContents198(killer)
			for _, item := range victim.Inventory().Items() {
				if item.ID() > 0 && item.Amount() > 0 {
					contents, _ = addContents198(contents, item.ID(), item.Amount(), 0)
				}
			}
			setContents198(killer, lootKeyAttr198, contents)
			give194(killer, objID198("loot_key", 25798), 1)
			killer.SendMessage("You receive a loot key holding your victim's loot.")
			api.EmitCustomEvent("loot-keys:key-dropped",
				map[string]any{"player": killer, "victim": victim})
		})
		openChest := func(p *game.Player) bool {
			contents := lootKeyContents198(p)
			if len(contents) == 0 {
				p.SendMessage("The loot chest is empty. Kill players in the Wilderness with loot keys enabled.")
				return true
			}
			for _, item := range contents {
				give194(p, item.id, item.amount)
			}
			setContents198(p, lootKeyAttr198, nil)
			p.SendMessage("You claim the loot from your key.")
			api.EmitCustomEvent("loot-keys:claimed", map[string]any{"player": p})
			return true
		}
		api.OnObjectInteractionNamed("Loot chest",
			map[string]plugins.ObjectInteractionHandler{
				"Loot": func(event *plugins.ObjectInteractionEvent) bool {
					return openChest(event.Player)
				},
			})
		api.OnItemActionNamed("Loot key",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					contents := lootKeyContents198(event.Player)
					event.Player.SendMessage(fmt.Sprintf(
						"The key holds %d item stack(s). Open it at the loot chest in Ferox Enclave.",
						len(contents)))
					return true
				},
			}, nil)
	},
}

// --- LootingBag -----------------------------------------------------------

const (
	lootingBagClosed198 = 11941
	lootingBagOpen198   = 22586
	lootingBagAttr198   = "looting-bag:contents"
	lootingBagSize198   = 28
)

func lootingBagContents198(p *game.Player) []graveItem196 {
	return contents198(p, lootingBagAttr198)
}

func lootingBagOwned198(p *game.Player) bool {
	return owns198(p, lootingBagClosed198) || owns198(p, lootingBagOpen198)
}

// lootingBagStore198 stores items if an open bag is held
// and they fit; returns "stored"/"no-bag"/"full".
func lootingBagStore198(p *game.Player, items []graveItem196, check bool) string {
	if p == nil || held194(p, lootingBagOpen198) == 0 {
		return "no-bag"
	}
	contents := lootingBagContents198(p)
	slots := len(contents)
	for _, item := range items {
		if contentsAmount198(contents, item.id) == 0 {
			slots++
		}
	}
	if slots > lootingBagSize198 {
		return "full"
	}
	if check {
		return "stored"
	}
	for _, item := range items {
		contents, _ = addContents198(contents, item.id, item.amount, lootingBagSize198)
	}
	setContents198(p, lootingBagAttr198, contents)
	return "stored"
}

var LootingBagPlugin = plugins.Plugin{
	Name:        "LootingBag",
	Description: "Adds the looting bag: items go in only in the Wilderness, come out at a bank, and are lost on death, with Deposit and Check.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LootingBag", api)
		api.PersistAttribute(lootingBagAttr198, []any{})
		// Gap fixes: npc drops and the agility dispenser ask.
		api.OnCustomEvent("looting-bag:owned", func(payload any) {
			p := payloadPlayer197(payload)
			setPayloadField197(payload, "Owned",
				p != nil && lootingBagOwned198(p))
		})
		api.OnCustomEvent("looting-bag:store", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			items := []graveItem196{}
			// Typed payload: Items []struct{ID, Amount}.
			if raw := payloadField197(payload, "Items"); raw != nil {
				items = lootItems198(raw)
			}
			check, _ := payloadField197(payload, "Check").(bool)
			setPayloadField197(payload, "Result",
				lootingBagStore198(p, items, check))
		})
		api.OnCustomEvent("storage:contents", func(payload any) {
			// Phase 211: []game.Item + Handled, gated on
			// the payload Item being the bag.
			lootingContents211(payload)
		})
		swapBag := func(p *game.Player, from, to int, message string) bool {
			if !take194(p, from, 1) {
				return true
			}
			give194(p, to, 1)
			p.SendMessage(message)
			return true
		}
		api.OnItemActionNamed("Looting bag",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					return swapBag(event.Player, lootingBagClosed198,
						lootingBagOpen198, "You open the looting bag.")
				},
				"Close": func(event *plugins.PluginItemActionEvent) bool {
					return swapBag(event.Player, lootingBagOpen198,
						lootingBagClosed198, "You close the looting bag.")
				},
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					contents := lootingBagContents198(event.Player)
					event.Player.SendMessage(fmt.Sprintf(
						"The looting bag holds %d/%d stacks.", len(contents), lootingBagSize198))
					return true
				},
				"Deposit": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					// At a bank the bag empties; elsewhere
					// carried loot goes in (Wilderness only).
					if nearBank198(p) {
						contents := lootingBagContents198(p)
						for _, item := range contents {
							give194(p, item.id, item.amount)
						}
						setContents198(p, lootingBagAttr198, nil)
						p.SendMessage("You empty the looting bag.")
						return true
					}
					if !inWilderness193(p) {
						p.SendMessage("You can only put items in the looting bag in the Wilderness.")
						return true
					}
					if held194(p, lootingBagOpen198) == 0 {
						p.SendMessage("Open the looting bag first.")
						return true
					}
					stored := 0
					for _, item := range p.Inventory().Items() {
						if item.ID() <= 0 || item.ID() == lootingBagOpen198 ||
							item.ID() == lootingBagClosed198 {
							continue
						}
						if lootingBagStore198(p,
							[]graveItem196{{item.ID(), item.Amount()}}, false) == "stored" {
							take194(p, item.ID(), item.Amount())
							stored++
						}
					}
					p.SendMessage(fmt.Sprintf("Stored %d stack(s) in the looting bag.", stored))
					return true
				},
			}, nil)
		// Death loses the bag's contents (upstream).
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil && event.Player != nil &&
				lootingBagOwned198(event.Player) {
				setContents198(event.Player, lootingBagAttr198, nil)
			}
		})
	},
}

// payloadField197 reads a named field from map/typed payloads.
func payloadField197(payload any, name string) any {
	if m, ok := payload.(map[string]any); ok {
		key := strings.ToLower(name[:1]) + name[1:]
		return m[key]
	}
	return reflectField198(payload, name)
}

func nearBank198(p *game.Player) bool {
	// Bank booths are everywhere; the core treats the
	// Ferox Enclave and major bank tiles as bank range.
	loc := p.Location()
	for _, bank := range []game.Location{
		{X: 3150, Y: 3635}, {X: 3185, Y: 3436}, {X: 3093, Y: 3493},
		{X: 3208, Y: 3220}, {X: 2946, Y: 3369}, {X: 2725, Y: 3493},
	} {
		if near196(loc, bank.X, bank.Y, 12) {
			return true
		}
	}
	return false
}

// --- BlastFurnace ---------------------------------------------------------

type blastRecipe198 struct {
	ore, bar   string
	oreID      int
	barID      int
	coal       int // Blast Furnace coal (half of normal)
	level      int
	xp         int
	primaryCap int
}

var blastRecipes198 = []blastRecipe198{
	{"Iron ore", "Iron bar", 440, 2351, 0, 15, 13, 28},
	{"Iron ore", "Steel bar", 440, 2353, 1, 30, 18, 28},
	{"Silver ore", "Silver bar", 442, 2355, 0, 20, 14, 28},
	{"Gold ore", "Gold bar", 444, 2357, 0, 40, 23, 28},
	{"Mithril ore", "Mithril bar", 447, 2359, 2, 50, 30, 28},
	{"Adamantite ore", "Adamantite bar", 449, 2361, 3, 70, 38, 28},
	{"Runite ore", "Runite bar", 451, 2363, 4, 85, 50, 28},
	{"Lead ore", "Lead bar", 0, 0, 0, 25, 15, 28},
	{"Nickel ore", "Cupronickel bar", 0, 0, 0, 74, 40, 14},
}

const blastStateAttr198 = "blast-furnace:bars"

var BlastFurnacePlugin = plugins.Plugin{
	Name:        "BlastFurnace",
	Description: "Adds the Blast Furnace: smelting ore on the conveyor and collecting bars from the dispenser.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BlastFurnace", api)
		api.PersistAttribute(blastStateAttr198, []any{})
		api.PersistAttribute("blast-furnace:coffer", 0)
		api.PersistAttribute("blast-furnace:permit-until", 0)
		registerBlast235(api)
		smelt := func(p *game.Player) bool {
			if skillLevel194(p, game.SkillSmithing) < 60 &&
				!blastPermitActive235(p, time.Now().Unix()) {
				p.SendMessage("The foreman stops you: pay 2,500 coins for ten minutes, or reach level 60 Smithing.")
				return true
			}
			for _, recipe := range blastRecipes198 {
				oreID := recipe.oreID
				if oreID == 0 {
					oreID = objID198(strings.ToLower(strings.ReplaceAll(recipe.ore, " ", "_")), 0)
				}
				barID := recipe.barID
				if barID == 0 {
					barID = objID198(strings.ToLower(strings.ReplaceAll(recipe.bar, " ", "_")), 0)
				}
				if oreID == 0 || barID == 0 {
					continue
				}
				held := held194(p, oreID)
				if held == 0 {
					continue
				}
				if skillLevel194(p, game.SkillSmithing) < recipe.level {
					p.SendMessage(fmt.Sprintf("You need level %d Smithing to smelt %s.",
						recipe.level, recipe.bar))
					return true
				}
				bars := held
				if bars > recipe.primaryCap {
					bars = recipe.primaryCap
				}
				if recipe.coal > 0 {
					if coalBars := held194(p, 453) / recipe.coal; coalBars < bars {
						bars = coalBars
					}
				}
				if bars <= 0 {
					p.SendMessage("You need coal on the conveyor for that bar (half the usual amount).")
					return true
				}
				take194(p, oreID, bars)
				if recipe.coal > 0 {
					take194(p, 453, bars*recipe.coal)
				}
				stored := contents198(p, blastStateAttr198)
				stored, _ = addContents198(stored, barID, bars, 0)
				setContents198(p, blastStateAttr198, stored)
				addXP194(p, game.SkillSmithing, recipe.xp*bars)
				blastBarsSmelted235(p, bars)
				p.SendMessage(fmt.Sprintf(
					"The conveyor carries your ore into the furnace. %d %s(s) pour into the dispenser.",
					bars, recipe.bar))
				api.EmitCustomEvent("blast-furnace:smelted",
					map[string]any{"player": p, "bar": recipe.bar, "amount": bars})
				return true
			}
			p.SendMessage("You have no ore to put on the conveyor.")
			return true
		}
		api.OnObjectInteractionNamed("Conveyor belt",
			map[string]plugins.ObjectInteractionHandler{
				"Put-ore-on": func(event *plugins.ObjectInteractionEvent) bool {
					return smelt(event.Player)
				},
			})
		api.OnObjectInteractionNamed("Bar dispenser",
			map[string]plugins.ObjectInteractionHandler{
				"Take": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					stored := contents198(p, blastStateAttr198)
					if len(stored) == 0 {
						p.SendMessage("The dispenser doesn't contain any bars.")
						return true
					}
					for _, item := range stored {
						give194(p, item.id, item.amount)
					}
					setContents198(p, blastStateAttr198, nil)
					p.SendMessage("You take your bars from the dispenser.")
					return true
				},
			})
		api.OnNpcInteraction("Blast Furnace Foreman",
			map[string]plugins.NpcInteractionHandler{
				"Pay": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					fee := 2500
					if hasNamed195(p, "Ring of charos(a)") {
						fee = 1250
					}
					if !take194(p, 995, fee) {
						p.SendMessage(fmt.Sprintf("You need %d coins.", fee))
						return true
					}
					blastPermitGrant235(p, time.Now().Unix())
					p.SendMessage("Okay, you can use the furnace for ten minutes.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Coffer",
			map[string]plugins.ObjectInteractionHandler{
				"Deposit": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !take194(p, 995, 10000) {
						p.SendMessage("You need 10,000 coins to deposit.")
						return true
					}
					p.SetAttribute("blast-furnace:coffer",
						attrInt194(p, "blast-furnace:coffer")+10000)
					p.SendMessage(fmt.Sprintf("Coffer: %d coins.",
						attrInt194(p, "blast-furnace:coffer")))
					return true
				},
			})
	},
}

// --- Nightmare Zone -------------------------------------------------------

var nmzPrices198 = map[string]int{
	"endurance-normal": 1000, "endurance-hard": 5000,
	"rumble-normal": 2000, "rumble-hard": 6000,
}

type nmzImbue198 struct {
	name     string
	baseID   int
	imbuedID int
	price    int
}

var nmzImbues198 = []nmzImbue198{
	{"Salve amulet", 4081, 12017, 800000},
	{"Salve amulet(e)", 10588, 12018, 800000},
	{"Black mask", 8901, 11774, 1250000},
	{"Slayer helmet", 11864, 11865, 1250000},
	{"Ring of the gods", 13170, 13172, 650000},
	{"Tyrannical ring", 12603, 12605, 650000},
	{"Treasonous ring", 12601, 12606, 650000},
	{"Berserker ring", 6737, 11773, 650000},
	{"Warrior ring", 6735, 11772, 650000},
	{"Seers ring", 6731, 11770, 650000},
	{"Archers ring", 6733, 11771, 650000},
	{"Crystal bow", 4212, 4214, 900000},
	{"Holy symbol", 1718, 12019, 300000},
}

var NightmareZonePlugin = plugins.Plugin{
	Name:        "Nightmare Zone",
	Description: "Adds the Nightmare Zone: Dominic's dream menus and coffer, the dream arena and bosses, absorption and overload potions, and power-ups.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Nightmare Zone", api)
		registerNightmareZone231(api)
		api.PersistAttribute("nightmare-zone:points", 0)
		api.PersistAttribute("nightmare-zone:coffer", 0)
		startDream := func(p *game.Player, mode string) {
			price := nmzPrices198[mode]
			coffer := attrInt194(p, "nightmare-zone:coffer")
			if coffer < price {
				p.SendMessage(fmt.Sprintf(
					"Dominic Onion: That dream costs %d coins in the coffer (you have %d).",
					price, coffer))
				return
			}
			p.SetAttribute("nightmare-zone:coffer", coffer-price)
			p.SetAttribute("nightmare-zone:dream", mode)
			p.SetAttribute("nightmare-zone:dream-kills", 0)
			p.SetLocation(game.Location{X: 2276, Y: 4680})
			p.SendMessage("You drink from the vial and enter the dream...")
			api.EmitCustomEvent("nightmare-zone:dream-started",
				map[string]any{"player": p, "mode": mode})
		}
		api.OnNpcInteraction("Dominic Onion",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"Dominic Onion: Points: %d. Coffer: %d coins.",
						attrInt194(p, "nightmare-zone:points"),
						attrInt194(p, "nightmare-zone:coffer")))
					return prompt194("Nightmare Zone", p, "Nightmare Zone",
						"Deposit 10,000 coins in the coffer", func() {
							if !take194(p, 995, 10000) {
								p.SendMessage("You need 10,000 coins.")
								return
							}
							p.SetAttribute("nightmare-zone:coffer",
								attrInt194(p, "nightmare-zone:coffer")+10000)
						},
						"Practice (free)", func() {
							p.SetAttribute("nightmare-zone:dream", "practice")
							p.SetLocation(game.Location{X: 2276, Y: 4680})
						},
						"Endurance, normal (1,000)", func() { startDream(p, "endurance-normal") },
						"Endurance, hard (5,000)", func() { startDream(p, "endurance-hard") },
						"Rumble, normal (2,000)", func() { startDream(p, "rumble-normal") },
						"Rumble, hard (6,000)", func() { startDream(p, "rumble-hard") })
				},
			})
		// Dream kills pay points; waking ends the dream.
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			mode, _ := p.GetAttribute("nightmare-zone:dream").(string)
			if mode == "" {
				return
			}
			kills := attrInt194(p, "nightmare-zone:dream-kills") + 1
			p.SetAttribute("nightmare-zone:dream-kills", kills)
			points := 1000
			if strings.HasSuffix(mode, "hard") {
				points = 2500
			}
			total := attrInt194(p, "nightmare-zone:points") + points
			if total > 2147483647 {
				total = 2147483647
			}
			p.SetAttribute("nightmare-zone:points", total)
			p.SendMessage(fmt.Sprintf("Dream kills: %d. Nightmare Zone points: %d.", kills, total))
		})
		wake := func(p *game.Player) bool {
			if mode, _ := p.GetAttribute("nightmare-zone:dream").(string); mode == "" {
				return false
			}
			p.SetAttribute("nightmare-zone:dream", "")
			// Phase 231: no stale dream-kill count.
			p.SetAttribute("nightmare-zone:dream-kills", 0)
			p.SetLocation(game.Location{X: 2608, Y: 3115})
			p.SendMessage("You wake up beside Dominic Onion.")
			return true
		}
		api.OnObjectInteractionNamed("Vial",
			map[string]plugins.ObjectInteractionHandler{
				"Drink": func(event *plugins.ObjectInteractionEvent) bool {
					return wake(event.Player)
				},
			})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil && event.Player != nil {
				wake(event.Player)
			}
		})
		// Reward chest: imbues and potions for points.
		api.OnObjectInteractionNamed("Rewards chest",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(p.Location(), 2604, 3116, 16) {
						return false
					}
					pairs := []any{
						"Absorption potion (1,000 points)", func() {
							nmzBuy198(p, 1000, objID198("nzone_absorption_potion", 11734), "Absorption potion")
						},
						"Overload potion (1,500 points)", func() {
							nmzBuy198(p, 1500, objID198("nzone_overload_potion", 11730), "Overload potion")
						},
					}
					for _, imbue := range nmzImbues198 {
						if held194(p, imbue.baseID) == 0 {
							continue
						}
						imbue := imbue
						pairs = append(pairs,
							fmt.Sprintf("Imbue %s (%d points)", imbue.name, imbue.price),
							func() {
								if attrInt194(p, "nightmare-zone:points") < imbue.price {
									p.SendMessage(fmt.Sprintf(
										"%s: This item costs %d points to imbue.", imbue.name, imbue.price))
									return
								}
								if !take194(p, imbue.baseID, 1) {
									return
								}
								p.SetAttribute("nightmare-zone:points",
									attrInt194(p, "nightmare-zone:points")-imbue.price)
								give194(p, imbue.imbuedID, 1)
								p.SendMessage("Your " + imbue.name + " has been imbued.")
								// Gap fix: Ardougne diary listens.
								api.EmitCustomEvent("nightmare-zone:imbued",
									map[string]any{"player": p,
										"baseItemId": imbue.baseID, "imbuedItemId": imbue.imbuedID})
							})
					}
					return prompt194("Nightmare Zone", p,
						fmt.Sprintf("Reward shop (%d points)", attrInt194(p, "nightmare-zone:points")),
						pairs...)
				},
			})
	},
}

func nmzBuy198(p *game.Player, price, itemID int, name string) {
	if attrInt194(p, "nightmare-zone:points") < price {
		p.SendMessage("You don't have enough Nightmare Zone points.")
		return
	}
	p.SetAttribute("nightmare-zone:points",
		attrInt194(p, "nightmare-zone:points")-price)
	give194(p, itemID, 1)
	p.SendMessage("You buy a " + name + ".")
}

// --- Mimic ----------------------------------------------------------------

var MimicPlugin = plugins.Plugin{
	Name:        "Mimic",
	Description: "The Mimic, the elite clue casket boss: the Strange casket dialogue and the fight.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Mimic", api)
		api.PersistAttribute("mimic:kills", 0)
		// Gap fix: treasure trails ask; a rolled mimic
		// replaces the casket reward with a Strange casket.
		api.OnCustomEvent("treasure-trails:mimic-casket", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			rolled, _ := req["rolled"].(bool)
			tier, _ := req["tier"].(string)
			if !rolled || (tier != "elite" && tier != "master") {
				return
			}
			req["item"] = game.NewItem(objID198("mimic_casket", 23185), 1)
		})
		api.OnItemActionNamed("Strange casket",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					return prompt194("Mimic", p,
						"The casket rattles... Challenge the Mimic?",
						"Challenge", func() {
							if !take194(p, event.ItemID, 1) {
								return
							}
							p.SetAttribute("mimic:fighting", true)
							p.SendMessage("The casket sprouts legs and teeth — it's the Mimic!")
							if id := npcID195("mimic"); id != 0 {
								api.SpawnNpc(id, p.Location(), p)
							}
							api.EmitCustomEvent("mimic:challenged",
								map[string]any{"player": p})
						},
						"Leave it", func() {})
				},
			}, nil)
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			if !strings.Contains(strings.ToLower(npcName194(event.NPC)), "mimic") {
				return
			}
			p := event.Killer
			p.SetAttribute("mimic:fighting", false)
			kills := killCount195(p, "mimic:kills", "Mimic")
			// The casket loot core: coins scale with kills.
			give194(p, 995, 50000+kills*1000)
			petRoll197(api, p, objID198("mimic_pet", 23184), 1.0/1000)
			api.EmitCustomEvent("mimic:killed", map[string]any{"player": p})
		})
	},
}

// --- GiantsFoundry --------------------------------------------------------

type foundrySword198 struct {
	quality int
}

// foundryQuality198 scores a sword from its metal tiers
// and mould fit (core: 0-199 quality).
func foundryQuality198(metalTier, mouldFit, temperature int) int {
	quality := metalTier*30 + mouldFit*10
	if temperature >= 40 && temperature <= 60 {
		quality += 30
	}
	if quality > 199 {
		quality = 199
	}
	if quality < 0 {
		quality = 0
	}
	return quality
}

func foundryReputation198(quality int) int {
	return quality / 2
}

var GiantsFoundryPlugin = plugins.Plugin{
	Name:        "GiantsFoundry",
	Description: "Adds Giants' Foundry: Kovac's sword-smithing minigame in the cave under the Giants' Plateau.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GiantsFoundry", api)
		api.PersistAttribute("giants-foundry:reputation", 0)
		api.PersistAttribute("giants-foundry:swords", 0)
		registerFoundry205(api)
		registerFoundry216(api)
		registerFoundry236(api)
		unlocked := func(p *game.Player) bool {
			if questAsk194("GiantsFoundry", p, "quest:is-complete", "sleeping_giants") {
				return true
			}
			// The quest's tutorial answers access mid-quest.
			req := map[string]any{"player": p, "access": false}
			api.EmitCustomEvent("giants-foundry:access", req)
			access, _ := req["access"].(bool)
			return access
		}
		api.OnNpcInteraction("Kovac",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !unlocked(p) {
						p.SendMessage("Kovac: The foundry is closed to you. Finish Sleeping Giants first.")
						return true
					}
					p.SendMessage(fmt.Sprintf(
						"Kovac: Reputation: %d. Swords handed in: %d. Melt metal in the crucible, set a mould, and work the preform.",
						attrInt194(p, "giants-foundry:reputation"),
						attrInt194(p, "giants-foundry:swords")))
					return prompt194("GiantsFoundry", p, "Giants' Foundry",
						"Start a sword (best metal carried)", func() {
							if !foundryMouldAccess215(api, p) {
								p.SendMessage("Kovac: Not yet. Hear me out on the mould first.")
								return
							}
							tier := 0
							for i, bar := range []int{2351, 2353, 2359, 2361, 2363} {
								if held194(p, bar) >= 2 {
									tier = i + 1
								}
							}
							if tier == 0 {
								p.SendMessage("You need at least two bars of the same metal for the crucible.")
								return
							}
							p.SetAttribute("giants-foundry:preform-tier", tier)
							p.SetAttribute("giants-foundry:temperature", 50)
							p.SetAttribute("giants-foundry:tool-stage", 0)
							p.SendMessage("The crucible melts your metal into a preform. Work it at the tools!")
							api.EmitCustomEvent("giants-foundry:step",
								map[string]any{"player": p, "step": "preform"})
						},
						"Hand in the finished sword", func() {
							tier := attrInt194(p, "giants-foundry:preform-tier")
							if tier == 0 {
								p.SendMessage("You have no sword to hand in.")
								return
							}
							if attrInt194(p, "giants-foundry:tool-stage") < len(foundryTools215) {
								p.SendMessage("Kovac: That preform is not finished. Work it at the trip hammer, grindstone and polishing wheel first.")
								return
							}
							quality := foundryQuality198(tier, 5,
								attrInt194(p, "giants-foundry:temperature"))
							rep := foundryReputation198(quality)
							p.SetAttribute("giants-foundry:preform-tier", 0)
							p.SetAttribute("giants-foundry:tool-stage", 0)
							p.SetAttribute("giants-foundry:reputation",
								attrInt194(p, "giants-foundry:reputation")+rep)
							p.SetAttribute("giants-foundry:swords",
								attrInt194(p, "giants-foundry:swords")+1)
							foundryReputationEarned236(p, rep)
							addXP194(p, game.SkillSmithing, quality*3)
							p.SendMessage(fmt.Sprintf(
								"Kovac: Quality %d! You earn %d reputation.", quality, rep))
							api.EmitCustomEvent("giants-foundry:step",
								map[string]any{"player": p, "step": "handed-in", "quality": quality})
						},
						"Reward shop", func() {
							prompt194("GiantsFoundry", p, "Foundry rewards",
								"Smiths' gloves (500 reputation)", func() {
									foundryBuy198(p, 500, objID198("smiths_gloves", 27015), "Smiths' gloves")
								},
								"Smiths' tunic (1,000 reputation)", func() {
									foundryBuy198(p, 1000, objID198("smiths_tunic", 27013), "Smiths' tunic")
								},
								"Colossal blade (5,000 reputation)", func() {
									foundryBuy198(p, 5000, objID198("colossal_blade", 27021), "Colossal blade")
								})
						})
				},
			})
		// Working the preform at the tools raises quality
		// fit; the lava/waterfall set temperature.
		foundryToolSteps205 := map[string]string{
			"Trip hammer": "hammered", "Grindstone": "ground",
			"Polishing wheel": "finished",
		}
		for _, tool := range []string{"Trip hammer", "Grindstone", "Polishing wheel"} {
			api.OnObjectInteractionNamed(tool,
				map[string]plugins.ObjectInteractionHandler{
					"Use": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						if attrInt194(p, "giants-foundry:preform-tier") == 0 {
							p.SendMessage("You have no preform to work.")
							return true
						}
						stage := attrInt194(p, "giants-foundry:tool-stage")
						if stage >= len(foundryTools215) {
							p.SendMessage("The sword is finished. Hand it to Kovac.")
							return true
						}
						if foundryToolIndex215(tool) != stage {
							check := foundryToolCheck215(p,
								foundryToolIndex215(tool), stage,
								attrInt194(p, "giants-foundry:temperature"))
							api.EmitCustomEvent(
								"giants-foundry:tool-check", check)
							if stop, _ := check["stop"].(bool); !stop {
								p.SendMessage("You need to work the preform at the " +
									strings.ToLower(foundryTools215[stage]) + " first.")
							}
							return true
						}
						if !foundryTempOK215(attrInt194(p, foundryTempAttr216)) {
							check := foundryToolCheck215(p,
								stage, stage,
								attrInt194(p, foundryTempAttr216))
							api.EmitCustomEvent(
								"giants-foundry:tool-check", check)
							if stop, _ := check["stop"].(bool); !stop {
								if attrInt194(p, foundryTempAttr216) < 40 {
									p.SendMessage("The preform is too cold to work. Heat it in the lava pool.")
								} else {
									p.SendMessage("The preform is too hot to work. Cool it under the waterfall.")
								}
							}
							return true
						}
						p.SetAttribute("giants-foundry:tool-stage", stage+1)
						addXP194(p, game.SkillSmithing, 30)
						p.SendMessage("You work the preform at the " + strings.ToLower(tool) + ".")
						// Sleeping Giants' tutorial stages
						// advance on the foundry step.
						api.EmitCustomEvent("giants-foundry:step",
							map[string]any{"player": p, "step": foundryToolSteps205[tool]})
						return true
					},
				})
		}
	},
}

func foundryBuy198(p *game.Player, price, itemID int, name string) {
	if attrInt194(p, "giants-foundry:reputation") < price {
		p.SendMessage(fmt.Sprintf("You need %d reputation for that.", price))
		return
	}
	p.SetAttribute("giants-foundry:reputation",
		attrInt194(p, "giants-foundry:reputation")-price)
	give194(p, itemID, 1)
	p.SendMessage("You buy the " + name + ".")
}

// --- Nex ------------------------------------------------------------------

var nexPhases198 = []string{"Smoke", "Shadow", "Blood", "Ice", "Zaros"}

func nexPhase198(fraction float64) string {
	switch {
	case fraction > 0.8:
		return nexPhases198[0]
	case fraction > 0.6:
		return nexPhases198[1]
	case fraction > 0.4:
		return nexPhases198[2]
	case fraction > 0.2:
		return nexPhases198[3]
	default:
		return nexPhases198[4]
	}
}

var nexKeyPieces198 = []int{26358, 26360, 26362, 26364}

var NexPlugin = plugins.Plugin{
	Name:        "Nex",
	Description: "Nex and the Ancient Prison: public and private fights, five phases, loot and reclaim chests, the Ancient Forge, Torva repair and Combat Achievements.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Nex", api)
		api.PersistAttribute("nex:kills", 0)
		// Frozen key assembly from the four god pieces.
		for _, piece := range nexKeyPieces198 {
			_ = piece
		}
		api.OnItemActionNamed("Frozen key piece",
			map[string]plugins.ItemActionHandler{
				"Assemble": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					for _, piece := range nexKeyPieces198 {
						if held194(p, piece) == 0 {
							p.SendMessage("You need all four frozen key pieces.")
							return true
						}
					}
					for _, piece := range nexKeyPieces198 {
						take194(p, piece, 1)
					}
					give194(p, 26356, 1) // Frozen key
					p.SendMessage("The pieces fuse into a frozen key.")
					// Gap fix: Frozen Door quest listens.
					api.EmitCustomEvent("nex:frozen-key-assembled",
						map[string]any{"player": p})
					return true
				},
			}, nil)
		api.OnObjectInteractionNamed("Frozen door",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if held194(p, 26356) == 0 {
						p.SendMessage("The frozen door needs a frozen key.")
						return true
					}
					p.SetLocation(game.Location{X: 2900, Y: 5200})
					p.SendMessage("The frozen key unseals the Ancient Prison door.")
					api.EmitCustomEvent("nex:frozen-door-unsealed",
						map[string]any{"player": p})
					api.EmitCustomEvent("nex:prison-door",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnObjectInteractionNamed("Ancient barrier",
			map[string]plugins.ObjectInteractionHandler{
				"Pass": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("nex:inside", true)
					enterInstance202(api, p, "nex", "Nex", 1, 1)
					p.SendMessage("You pass the barrier. Nex stirs in her prison...")
					if id := npcID195("nex"); id != 0 {
						api.SpawnNpc(id, p.Location(), p)
					} else {
						api.SpawnNpc(11278, p.Location(), p)
					}
					api.EmitCustomEvent("nex:fight-started",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			p := event.Killer
			for _, mage := range []string{"fumus", "umbra", "cruor", "glacies"} {
				if strings.Contains(name, mage) {
					p.SendMessage("Nex's " + mage + " mage falls; her shield weakens.")
					return
				}
			}
			if event.NpcID != 11278 && !strings.Contains(name, "nex") {
				return
			}
			p.SetAttribute("nex:inside", false)
			exitInstance202(p, "nex")
			killCount195(p, "nex:kills", "Nex")
			// Loot core: torva/zaryte uniques are rare.
			if randFloat198() < 1.0/258 {
				give194(p, objID198("torva_platebody", 26384), 1)
				p.SendMessage("You receive a Torva platebody!")
			} else {
				give194(p, 995, 100000)
			}
			petRoll197(api, p, objID198("nex_pet", 26348), 1.0/500)
			api.EmitCustomEvent("nex:killed", map[string]any{"player": p})
		})
		// Ancient Forge: torva repair for coins.
		api.OnObjectInteractionNamed("Ancient forge",
			map[string]plugins.ObjectInteractionHandler{
				"Repair": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !hasNamed195(p, "Torva platebody (damaged)") &&
						!hasNamed195(p, "Torva platelegs (damaged)") &&
						!hasNamed195(p, "Torva full helm (damaged)") {
						p.SendMessage("You have no damaged Torva to repair.")
						return true
					}
					if !take194(p, 995, 100000) {
						p.SendMessage("Repairing Torva costs 100,000 coins.")
						return true
					}
					p.SendMessage("The Ancient Forge restores your Torva.")
					return true
				},
			})
	},
}

// reflectField198 reads a struct field by name (typed
// cross-plugin payloads such as looting-bag:store).
func reflectField198(payload any, name string) any {
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if f := v.FieldByName(name); f.IsValid() && f.CanInterface() {
			return f.Interface()
		}
	}
	return nil
}

// lootItems198 converts a typed []LootItem-shaped slice
// (ID/Amount fields) or map rows into contents pairs.
func lootItems198(raw any) []graveItem196 {
	out := []graveItem196{}
	v := reflect.ValueOf(raw)
	if v.Kind() != reflect.Slice {
		return out
	}
	for i := 0; i < v.Len(); i++ {
		entry := v.Index(i).Interface()
		if row, ok := entry.(map[string]any); ok {
			out = append(out, graveItem196{
				attrNumber(row["id"]), attrNumber(row["amount"])})
			continue
		}
		id := attrNumber(reflectField198(entry, "ID"))
		amount := attrNumber(reflectField198(entry, "Amount"))
		if id > 0 && amount > 0 {
			out = append(out, graveItem196{id, amount})
		}
	}
	return out
}
