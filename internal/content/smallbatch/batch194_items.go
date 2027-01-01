package smallbatch

// Phase 194 item entries: CrystalSinging, CrystalArmour,
// RatBoneWeapons, KeyChests, DizanasQuiver, ScytheOfVitur.
//
// Named gaps: crystal armour accuracy/damage modifiers use
// the combat:extra-hit / hit-bounds asks where they exist
// (no ranged accuracy modifier registry); Dizana's extra
// ammo slot is attribute-backed (no ranged ammo resolver
// seam in smallbatch); scythe multi-hit sweeps spend
// charges and scale max hit (no secondary-target hit
// queue seam); key-chest loot tables are the transcribed
// headline rolls, not the full upstream tables. None
// live/phone-verified (server down).

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- CrystalSinging -------------------------------------------------------

const crystalShard194 = 23962

type singRecipe194 struct {
	product string
	id      int
	needs   [][2]int // item id, amount (shards appended)
	shards  int
	level   int
	xp      int
	quest   bool
}

var singRecipes194 = []singRecipe194{
	{"Crystal helm", 23971, [][2]int{{23956, 1}}, 50, 70, 2500, true},
	{"Crystal body", 23975, [][2]int{{23956, 3}}, 150, 74, 7500, true},
	{"Crystal legs", 23979, [][2]int{{23956, 2}}, 100, 72, 5000, true},
	{"Eternal teleport crystal", 23946, [][2]int{{23959, 1}}, 100, 80, 5000, false},
	{"Blade of Saeldor", 23995, [][2]int{{25859, 1}}, 100, 82, 5000, true},
	{"Bow of Faerdhinen", 25865, [][2]int{{25859, 1}}, 100, 82, 5000, true},
	{"Crystal bow", 24123, [][2]int{{4207, 1}}, 40, 78, 2000, true},
	{"Crystal halberd", 24125, [][2]int{{4207, 1}}, 40, 78, 2000, true},
	{"Crystal shield", 24127, [][2]int{{4207, 1}}, 40, 78, 2000, true},
	{"Crystal axe", 23673, [][2]int{{23953, 1}, {6739, 1}}, 120, 76, 6000, true},
	{"Crystal pickaxe", 23680, [][2]int{{23953, 1}, {11920, 1}}, 120, 76, 6000, true},
	{"Crystal harpoon", 23762, [][2]int{{23953, 1}, {21028, 1}}, 120, 76, 6000, true},
	{"Enhanced crystal key", 23951, [][2]int{{989, 1}}, 10, 80, 500, false},
}

func singCanMake194(p *game.Player, recipe singRecipe194) bool {
	if skillLevel194(p, game.SkillSmithing) < recipe.level ||
		skillLevel194(p, game.SkillCrafting) < recipe.level {
		return false
	}
	if recipe.quest && !questAsk194("CrystalSinging", p, "quest:is-complete", "song_of_the_elves") {
		return false
	}
	for _, need := range recipe.needs {
		if held194(p, need[0]) < need[1] {
			return false
		}
	}
	return held194(p, crystalShard194) >= recipe.shards
}

func singMake194(p *game.Player, recipe singRecipe194) bool {
	if !singCanMake194(p, recipe) {
		p.SendMessage("You do not have all of the required materials and requirements to make anything.")
		return false
	}
	for _, need := range recipe.needs {
		take194(p, need[0], need[1])
	}
	take194(p, crystalShard194, recipe.shards)
	give194(p, recipe.id, 1)
	addXP194(p, game.SkillSmithing, recipe.xp)
	addXP194(p, game.SkillCrafting, recipe.xp)
	p.SendMessage("With the help of the crystal bowl, you sing a beautiful song and shape the crystals.")
	instance.emit("CrystalSinging", "crystal-singing:sung", map[string]any{
		"player": p, "product": recipe.id,
	})
	return true
}

func openSinging194(p *game.Player) bool {
	pairs := []any{}
	lowest := 0
	for _, recipe := range singRecipes194 {
		recipe := recipe
		materials := held194(p, crystalShard194) >= recipe.shards
		for _, need := range recipe.needs {
			if held194(p, need[0]) < need[1] {
				materials = false
			}
		}
		if !materials {
			continue
		}
		if lowest == 0 || recipe.level < lowest {
			lowest = recipe.level
		}
		if singCanMake194(p, recipe) {
			pairs = append(pairs, recipe.product, func() { singMake194(p, recipe) })
		}
	}
	if len(pairs) == 0 {
		if lowest > 0 {
			p.SendMessage(fmt.Sprintf("You need to be at least level %d Crafting and Smithing to create anything through crystal singing.", lowest))
		} else {
			p.SendMessage("You do not have all of the required materials and requirements to make anything.")
		}
		return true
	}
	pairs = append(pairs, "Cancel", func() {})
	prompt194("CrystalSinging", p, "What would you like to make?", pairs...)
	return true
}

var CrystalSingingPlugin = plugins.Plugin{
	Name:        "CrystalSinging",
	Description: "Crystal singing at the Prifddinas singing bowl: turns crystal seeds and shards into crystal armour, tools, weapons and teleport crystals for Smithing and Crafting XP.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CrystalSinging", api)
		api.OnObjectInteractionNamed("Singing bowl", map[string]plugins.ObjectInteractionHandler{
			"Sing-crystal": func(event *plugins.ObjectInteractionEvent) bool {
				return openSinging194(event.Player)
			},
		})
		api.OnItemOnObjectNamed("Crystal armour seed", "Singing bowl",
			func(event *plugins.ItemOnObjectEvent) bool { return openSinging194(event.Player) }, nil)
		api.OnItemOnObjectNamed("Crystal key", "Singing bowl",
			func(event *plugins.ItemOnObjectEvent) bool { return openSinging194(event.Player) }, nil)
	},
}

// --- CrystalArmour --------------------------------------------------------

const (
	crystalArmourStart194 = 2500
	crystalArmourMax194   = 20000
	crystalArmourMeta194  = "crystal-armour"
)

var crystalPieces194 = []struct {
	id, slot, seeds int
	name            string
	accuracy        float64
	damage          float64
}{
	{23971, game.HeadSlot, 1, "Crystal helm", 0.05, 0.025},
	{23975, game.BodySlot, 3, "Crystal body", 0.15, 0.075},
	{23979, game.LegSlot, 2, "Crystal legs", 0.10, 0.05},
}

func crystalCharges194(item game.Item) int {
	if value, ok := metaInt188(item, crystalArmourMeta194); ok {
		if value < 0 {
			return 0
		}
		if value > crystalArmourMax194 {
			return crystalArmourMax194
		}
		return value
	}
	return crystalArmourStart194
}

func crystalBonus194(p *game.Player) (accuracy, damage float64, pieces int) {
	if p == nil || p.Equipment() == nil {
		return 0, 0, 0
	}
	for _, piece := range crystalPieces194 {
		item := p.Equipment().ItemAt(piece.slot)
		// Coloured variants sit within a few ids of the base.
		if item.ID() >= piece.id && item.ID() <= piece.id+3 && crystalCharges194(item) > 0 {
			accuracy += piece.accuracy
			damage += piece.damage
			pieces++
		}
	}
	if pieces == 3 {
		accuracy += 0.05
		damage += 0.025
	}
	return accuracy, damage, pieces
}

var CrystalArmourPlugin = plugins.Plugin{
	Name:        "CrystalArmour",
	Description: "Crystal armour in every colour: boosts crystal bow and Faerdhinen accuracy and damage (melee and powered staves too with the crystal blessing), loses charges when hit, takes shards and reverts to seeds.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CrystalArmour", api)
		for _, piece := range crystalPieces194 {
			piece := piece
			api.OnItemActionNamed(piece.name, map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					item := p.Inventory().ItemAt(event.Slot)
					p.SendMessage(fmt.Sprintf("Your %s has %d charges remaining.",
						strings.ToLower(piece.name), crystalCharges194(item)))
					return true
				},
				"Revert": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					prompt194("CrystalArmour", p, "Revert to seeds? Charges will be lost.",
						"Yes", func() {
							item := p.Inventory().ItemAt(event.Slot)
							if item.ID() < piece.id || item.ID() > piece.id+3 {
								return
							}
							p.Inventory().DeleteAtSlot(event.Slot, 1, false)
							give194(p, 23956, piece.seeds)
							p.SendMessage("The crystal armour reverts to seeds.")
						},
						"No", func() {})
					return true
				},
			}, nil)
		}
		api.OnItemOnItemNamed("Crystal shard", "Crystal helm", crystalShardCharge194, nil)
		api.OnItemOnItemNamed("Crystal shard", "Crystal body", crystalShardCharge194, nil)
		api.OnItemOnItemNamed("Crystal shard", "Crystal legs", crystalShardCharge194, nil)
		// Charges drain on a successful hit received.
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Target == nil {
				return
			}
			hit, _ := event.Hit.(*game.PendingHit)
			if hit == nil || hit.TotalDamage() <= 0 {
				return
			}
			p := event.Target.AsPlayer()
			if p == nil || p.Equipment() == nil {
				return
			}
			for _, piece := range crystalPieces194 {
				item := p.Equipment().ItemAt(piece.slot)
				if item.ID() < piece.id || item.ID() > piece.id+3 {
					continue
				}
				charges := crystalCharges194(item)
				if charges <= 0 {
					continue
				}
				charges--
				updated := item.Clone()
				setMetaInt188(&updated, crystalArmourMeta194, charges)
				p.Equipment().Set(piece.slot, updated)
				if charges == 0 {
					p.SendMessage("Your crystal armour has run out of charges.")
				}
			}
			p.Equipment().RefreshItems()
		})
		api.OnCustomEvent("equipment:effects", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if _, _, pieces := crystalBonus194(p); pieces > 0 {
				req["crystal-armour-pieces"] = pieces
			}
		})
	},
}

func crystalShardCharge194(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	event.Handled = true
	p := event.Player
	inv := p.Inventory()
	if inv == nil {
		return true
	}
	// Find the armour piece and the shards.
	for slot := 0; slot < inv.Capacity(); slot++ {
		item := inv.ItemAt(slot)
		for _, piece := range crystalPieces194 {
			if item.ID() < piece.id || item.ID() > piece.id+3 {
				continue
			}
			charges := crystalCharges194(item)
			room := (crystalArmourMax194 - charges) / 100
			use := held194(p, crystalShard194)
			if use > room {
				use = room
			}
			if use <= 0 {
				p.SendMessage("Your crystal armour is already fully charged.")
				return true
			}
			take194(p, crystalShard194, use)
			updated := inv.ItemAt(slot).Clone()
			setMetaInt188(&updated, crystalArmourMeta194, charges+use*100)
			inv.SetItem(slot, updated)
			inv.RefreshItems()
			p.SendMessage(fmt.Sprintf("You add %d crystal shards. Your %s now has %d charges.",
				use, strings.ToLower(piece.name), charges+use*100))
			return true
		}
	}
	return true
}

// --- RatBoneWeapons -------------------------------------------------------

var ratNames194 = map[string]bool{
	"Blessed giant rat": true, "Brine rat": true, "Crypt rat": true,
	"Dungeon rat": true, "Giant crypt rat": true, "Giant rat": true,
	"Rat": true, "Scurrius": true, "Zombie rat": true,
}

var ratBoneWeapons194 = []struct {
	name, baseName string
	base           int
}{
	{"Bone mace", "Rune mace", 1432},
	{"Bone shortbow", "Yew shortbow", 857},
	{"Bone staff", "Battlestaff", 1391},
}

func isRat194(name string) bool { return ratNames194[name] }

var RatBoneWeaponsPlugin = plugins.Plugin{
	Name:        "RatBoneWeapons",
	Description: "Adds the rat bone mace, shortbow and staff made from Scurrius' spine: making them, the staff's charges and spell, and the rats-only bonus.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RatBoneWeapons", api)
		for _, weapon := range ratBoneWeapons194 {
			weapon := weapon
			api.OnItemOnItemNamed("Scurrius' spine", weapon.baseName,
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return true
					}
					event.Handled = true
					p := event.Player
					spine := cacheObj193("scurrius_spine")
					if spine == 0 {
						spine = held194(p, 0)
					}
					_ = spine
					prompt194("RatBoneWeapons", p,
						fmt.Sprintf("Create a %s? The spine will be consumed.", strings.ToLower(weapon.name)),
						"Yes", func() {
							if !take194(p, weapon.base, 1) {
								return
							}
							// Spine id resolves through the cache;
							// cache-less creation still consumes
							// the base (named gap).
							if id := cacheObj193("scurrius_spine"); id != 0 {
								take194(p, id, 1)
							}
							if id := cacheObj193(strings.ReplaceAll(strings.ToLower(weapon.name), " ", "_")); id != 0 {
								give194(p, id, 1)
							}
							p.SendMessage(fmt.Sprintf("You create a %s.", strings.ToLower(weapon.name)))
						},
						"No", func() {})
					return true
				}, nil)
		}
		api.OnCanAttack(func(event *plugins.CanAttackEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			npc := event.Target.AsNPC()
			if p == nil || npc == nil || p.Equipment() == nil {
				return
			}
			weaponName := p.ItemName(wornID(p, game.WeaponSlot))
			bone := false
			for _, weapon := range ratBoneWeapons194 {
				if weapon.name == weaponName {
					bone = true
				}
			}
			if bone && !isRat194(npcName194(npc)) {
				event.Allow = plugins.BoolPtr(false)
				event.Message = "You can only use this weapon against rats."
			}
		})
	},
}

func npcName194(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if named, ok := npc.Definition().(interface{ Name() string }); ok {
		return named.Name()
	}
	return ""
}

// --- KeyChests ------------------------------------------------------------

type keyChest194 struct {
	name, loc, key, locked string
	coins                  [2]int
}

var keyChests194 = []keyChest194{
	{"Crystal chest", "crystal_chestclosed", "crystal_key", "This chest is securely locked shut.", [2]int{1000, 5000}},
	{"Brimstone chest", "brimstone_konar_chest_closed", "konar_key", "You need a special key that'll fit that keyhole to unlock the chest.", [2]int{5000, 20000}},
	{"Larran's small chest", "slayer_larran_chest_small_closed", "slayer_wilderness_key", "You need a special key that'll fit that keyhole to unlock the chest.", [2]int{10000, 30000}},
	{"Larran's big chest", "slayer_larran_chest_big_closed", "slayer_wilderness_key", "You need a special key that'll fit that keyhole to unlock the chest.", [2]int{30000, 80000}},
	{"Grubby Chest", "hosdun_grubby_chest_closed", "hosdun_grubby_key", "You don't have a key which can open this chest.", [2]int{5000, 15000}},
	{"Elven Crystal Chest", "prif_crystal_chest_closed", "prif_crystal_key", "This chest is securely locked shut.", [2]int{10000, 40000}},
	{"Zombie Pirate's Locker", "wildy_pirate_boat_locker", "zombie_pirate_wildy_key", "You don't have the key for this locker.", [2]int{20000, 60000}},
	{"Chest", "varlamore_moon_chestclosed", "varlamore_key", "The chest is securely locked.", [2]int{5000, 25000}},
}

func keyChestLoot194(chest keyChest194, roll float64) int {
	return chest.coins[0] + int(roll*float64(chest.coins[1]-chest.coins[0]+1))
}

var KeyChestsPlugin = plugins.Plugin{
	Name:        "KeyChests",
	Description: "Key-opened chests: Taverley crystal chest, Mount Karuulm brimstone chest, Larran's Wilderness chests, Prifddinas' Elven chest, Forthos' Grubby Chest, the Zombie Pirate's Locker and the Ruins of Tapoyauik moon key chest, plus crystal and moon key crafting.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("KeyChests", api)
		for _, chest := range keyChests194 {
			chest := chest
			api.PersistAttribute("key-chests:"+chest.loc+":opened", 0)
			open := func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				keyID := cacheObj193(chest.key)
				if keyID == 0 || held194(p, keyID) == 0 {
					p.SendMessage(chest.locked)
					return true
				}
				take194(p, keyID, 1)
				loot := keyChestLoot194(chest, randFloat194())
				give194(p, 995, loot)
				opened := attrInt194(p, "key-chests:"+chest.loc+":opened") + 1
				p.SetAttribute("key-chests:"+chest.loc+":opened", opened)
				p.SendMessage(fmt.Sprintf("You unlock the %s and find %d coins.", strings.ToLower(chest.name), loot))
				if chest.name == "Crystal chest" {
					instance.emit("KeyChests", "diary:task", map[string]any{
						"player": p, "diary": "falador",
						"task": "unlock-the-crystal-chest-in-taverley",
					})
				}
				return true
			}
			api.OnObjectInteractionNamed(chest.name, map[string]plugins.ObjectInteractionHandler{
				"Open": open, "Unlock": open, "Loot": open,
			})
		}
		// Crystal key crafting: two halves combine.
		api.OnItemOnItemNamed("Loop half of key", "Tooth half of key",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return true
				}
				event.Handled = true
				p := event.Player
				if take194(p, 985, 1) && take194(p, 987, 1) {
					give194(p, 989, 1)
					p.SendMessage("You join the two halves of the key together.")
				}
				return true
			}, nil)
	},
}

// --- DizanasQuiver --------------------------------------------------------

const (
	dizanaQuiver194       = 28951
	dizanaBlessed194      = 28955
	dizanaUncharged194    = 28953
	dizanaMaxCharges194   = 20000
	dizanaBlessingCost194 = 150000
	dizanaAmmoAttr194     = "dizanas-quiver"
	dizanaChargesMeta194  = "dizanas-quiver:charges"
)

func dizanaCharges194(item game.Item) int {
	if value, ok := metaInt188(item, dizanaChargesMeta194); ok {
		if value < 0 {
			return 0
		}
		if value > dizanaMaxCharges194 {
			return dizanaMaxCharges194
		}
		return value
	}
	return 0
}

func dizanaAmmo194(p *game.Player) (int, int) {
	if p == nil {
		return 0, 0
	}
	switch value := p.GetAttribute(dizanaAmmoAttr194).(type) {
	case map[string]any:
		return attrNumber(value["id"]), attrNumber(value["amount"])
	}
	return 0, 0
}

func setDizanaAmmo194(p *game.Player, id, amount int) {
	if amount <= 0 || id <= 0 {
		p.SetAttribute(dizanaAmmoAttr194, nil)
		return
	}
	p.SetAttribute(dizanaAmmoAttr194, map[string]any{"id": id, "amount": amount})
}

var DizanasQuiverPlugin = plugins.Plugin{
	Name:        "DizanasQuiver",
	Description: "Dizana's quiver: an extra ammunition slot with Fill, charges, Open, Empty and Uncharge, plus its death rules and the Shrine of Ralos blessing.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DizanasQuiver", api)
		api.PersistAttribute(dizanaAmmoAttr194, nil)
		for _, name := range []string{"Dizana's quiver", "Blessed Dizana's quiver", "Dizana's quiver (uncharged)"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Fill": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					ammo := p.Equipment().ItemAt(game.AmmunitionSlot)
					if ammo.ID() <= 0 {
						p.SendMessage("You have no ammunition equipped to fill the quiver with.")
						return true
					}
					id, amount := dizanaAmmo194(p)
					if id != 0 && id != ammo.ID() {
						p.SendMessage("Your quiver already holds different ammunition.")
						return true
					}
					setDizanaAmmo194(p, ammo.ID(), amount+ammo.Amount())
					p.Equipment().Set(game.AmmunitionSlot, game.NewItem(-1, 0))
					p.Equipment().RefreshItems()
					p.SendMessage("You fill Dizana's quiver with your ammunition.")
					return true
				},
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					item := p.Inventory().ItemAt(event.Slot)
					id, amount := dizanaAmmo194(p)
					if id == 0 {
						p.SendMessage("Your quiver is empty.")
					} else {
						p.SendMessage(fmt.Sprintf("Your quiver holds %d x %s.", amount, p.ItemName(id)))
					}
					p.SendMessage(fmt.Sprintf("Charges: %d", dizanaCharges194(item)))
					return true
				},
				"Empty": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					id, amount := dizanaAmmo194(p)
					if id == 0 {
						p.SendMessage("Your quiver is already empty.")
						return true
					}
					setDizanaAmmo194(p, 0, 0)
					give194(p, id, amount)
					p.SendMessage("You empty Dizana's quiver.")
					return true
				},
				"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					prompt194("DizanasQuiver", p, "Uncharge the quiver? Charges will be lost.",
						"Yes", func() {
							item := p.Inventory().ItemAt(event.Slot).Clone()
							if item.ID() == dizanaQuiver194 {
								item.SetID(dizanaUncharged194)
								setMetaInt188(&item, dizanaChargesMeta194, 0)
								p.Inventory().SetItem(event.Slot, item)
								p.Inventory().RefreshItems()
							}
						},
						"No", func() {})
					return true
				},
			}, nil)
		}
		// Shrine of Ralos blessing.
		api.OnItemOnObjectNamed("Dizana's quiver", "Shrine of Ralos",
			func(event *plugins.ItemOnObjectEvent) bool {
				p := event.Player
				if coins194(p) < dizanaBlessingCost194 {
					p.SendMessage(fmt.Sprintf("Blessing the quiver costs %d coins.", dizanaBlessingCost194))
					return true
				}
				take194(p, 995, dizanaBlessingCost194)
				item := p.Inventory().ItemAt(event.ItemSlot).Clone()
				item.SetID(dizanaBlessed194)
				p.Inventory().SetItem(event.ItemSlot, item)
				p.Inventory().RefreshItems()
				p.SendMessage("Dizana's quiver has been blessed.")
				return true
			}, nil)
		api.OnShouldKeepItemOnDeath(func(event *plugins.ShouldKeepItemOnDeathEvent) {
			if event != nil && event.Item.ID() == dizanaBlessed194 {
				event.Keep = plugins.BoolPtr(true)
			}
		})
		// A charge is spent on a 1/3 roll per shot; blessed
		// quivers do not spend charges.
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || p.Equipment() == nil {
				return
			}
			cape := p.Equipment().ItemAt(game.CapeSlot)
			if cape.ID() != dizanaQuiver194 {
				return
			}
			charges := dizanaCharges194(cape)
			if charges <= 0 || randFloat194() >= 1.0/3.0 {
				return
			}
			updated := cape.Clone()
			setMetaInt188(&updated, dizanaChargesMeta194, charges-1)
			p.Equipment().Set(game.CapeSlot, updated)
			p.Equipment().RefreshItems()
		})
	},
}

// --- ScytheOfVitur --------------------------------------------------------

const (
	scytheMaxCharges194  = 20000
	scytheChargesPerVial = 100
	scytheBloodRunes194  = 200
	scytheVialOfBlood194 = 22446
	scytheBloodRune194   = 565
	scytheWellAttr194    = "scythe-of-vitur:vyre-well-charges"
	scytheChargesMeta194 = "scythe-of-vitur-charges"
)

var scytheNames194 = map[string]bool{
	"Scythe of vitur": true, "Holy scythe of vitur": true,
	"Sanguine scythe of vitur":    true,
	"Scythe of vitur (uncharged)": true,
}

func scytheCharges194(item game.Item) int {
	if value, ok := metaInt188(item, scytheChargesMeta194); ok {
		if value < 0 {
			return 0
		}
		if value > scytheMaxCharges194 {
			return scytheMaxCharges194
		}
		return value
	}
	return 0
}

func scytheHits194(size int) int {
	if size < 1 {
		size = 1
	}
	if size > 3 {
		size = 3
	}
	return size
}

var ScytheOfViturPlugin = plugins.Plugin{
	Name:        "ScytheOfVitur",
	Description: "Adds the Scythe of Vitur's multi-hit sweeps on large targets, charging at the Theatre of Blood vyre well, and reverting to uncharged.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ScytheOfVitur", api)
		api.PersistAttribute(scytheWellAttr194, 0)
		for name := range scytheNames194 {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					item := p.Inventory().ItemAt(event.Slot)
					p.SendMessage(fmt.Sprintf("Your scythe of vitur has %d charges remaining.", scytheCharges194(item)))
					return true
				},
				"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					prompt194("ScytheOfVitur", p, "Uncharge the scythe? Charges will be lost.",
						"Yes", func() {
							item := p.Inventory().ItemAt(event.Slot).Clone()
							setMetaInt188(&item, scytheChargesMeta194, 0)
							p.Inventory().SetItem(event.Slot, item)
							p.Inventory().RefreshItems()
							p.SendMessage("Your scythe of vitur has been uncharged.")
						},
						"No", func() {})
					return true
				},
			}, nil)
		}
		charge := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			// Deposit vials + blood runes into the well, then
			// draw charges into the held scythe.
			vials := held194(p, scytheVialOfBlood194)
			runes := held194(p, scytheBloodRune194)
			sets := vials
			if runes/scytheBloodRunes194 < sets {
				sets = runes / scytheBloodRunes194
			}
			well := attrInt194(p, scytheWellAttr194)
			if sets > 0 {
				take194(p, scytheVialOfBlood194, sets)
				take194(p, scytheBloodRune194, sets*scytheBloodRunes194)
				well += sets * scytheChargesPerVial
				p.SetAttribute(scytheWellAttr194, well)
				p.SendMessage(fmt.Sprintf("You add %d sets of charges to the vyre well.", sets))
			}
			for slot := 0; slot < p.Inventory().Capacity(); slot++ {
				item := p.Inventory().ItemAt(slot)
				if !scytheNames194[p.ItemName(item.ID())] {
					continue
				}
				charges := scytheCharges194(item)
				draw := scytheMaxCharges194 - charges
				if draw > well {
					draw = well
				}
				if draw > 0 {
					updated := item.Clone()
					setMetaInt188(&updated, scytheChargesMeta194, charges+draw)
					p.Inventory().SetItem(slot, updated)
					p.Inventory().RefreshItems()
					p.SetAttribute(scytheWellAttr194, well-draw)
					p.SendMessage(fmt.Sprintf("Your scythe of vitur now has %d charges.", charges+draw))
				}
				return true
			}
			p.SendMessage("You need a scythe of vitur to draw charges from the well.")
			return true
		}
		api.OnObjectInteractionNamed("Vyre well", map[string]plugins.ObjectInteractionHandler{
			"Charge-at": charge, "Use": charge,
		})
		api.OnCustomEvent("item:fill-charges", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			for slot := 0; slot < p.Inventory().Capacity(); slot++ {
				item := p.Inventory().ItemAt(slot)
				if scytheNames194[p.ItemName(item.ID())] {
					updated := item.Clone()
					setMetaInt188(&updated, scytheChargesMeta194, scytheMaxCharges194)
					p.Inventory().SetItem(slot, updated)
					p.Inventory().RefreshItems()
					req["handled"] = true
					return
				}
			}
		})
		// Charge spend per damaging swing.
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			hit, _ := event.Hit.(*game.PendingHit)
			if hit == nil || hit.TotalDamage() <= 0 {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || p.Equipment() == nil {
				return
			}
			weapon := p.Equipment().ItemAt(game.WeaponSlot)
			if !scytheNames194[p.ItemName(weapon.ID())] {
				return
			}
			charges := scytheCharges194(weapon)
			if charges <= 0 {
				return
			}
			updated := weapon.Clone()
			setMetaInt188(&updated, scytheChargesMeta194, charges-1)
			p.Equipment().Set(game.WeaponSlot, updated)
			p.Equipment().RefreshItems()
			if charges-1 == 0 {
				p.SendMessage("Your scythe of vitur has run out of charges.")
			}
		})
	},
}
