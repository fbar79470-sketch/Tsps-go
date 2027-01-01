package smallbatch

// Phase 191 items/weapons: Bonecrusher, AshSanctifier,
// BladeOfSaeldor, BowOfFaerdhinen, AncientSceptre,
// ShadowflameQuadrant, FangOfTheHound, ImbuedHeart,
// AmuletOfChemistry, BrimstoneRing, EnchantedBolts.

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/content/herblore"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/content/upstreamdelta"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- charge devices (Bonecrusher / AshSanctifier) ---------------------

type chargeDevice191 struct {
	plugin, name, readyVerb, fuelName string
	itemID, fuelID, perFuel           int
	chargesAttr, inactiveAttr         string
	withdrawalAttr                    string
	chargeSound                       int // 0 = silent
	toggleSounds                      bool
	promptAmount                      bool // ash asks; bonecrusher takes all
}

var bonecrusher191 = chargeDevice191{
	plugin: "Bonecrusher", name: "bonecrusher",
	readyVerb: "crush bones", fuelName: "ectotokens",
	itemID: 13116, fuelID: 4278, perFuel: 25,
	chargesAttr:    "bonecrusher:charges",
	inactiveAttr:   "bonecrusher:inactive",
	withdrawalAttr: "bonecrusher:withdrawal-charges",
	chargeSound:    1413, toggleSounds: true,
}

var ashSanctifier191 = chargeDevice191{
	plugin: "AshSanctifier", name: "ash sanctifier",
	readyVerb: "scatter ashes", fuelName: "death runes",
	itemID: 25781, fuelID: 560, perFuel: 10,
	chargesAttr:    "ash-sanctifier:charges",
	inactiveAttr:   "ash-sanctifier:inactive",
	withdrawalAttr: "ash-sanctifier:withdrawal-charges",
	promptAmount:   true,
}

const maxDeviceCharges191 = 2147483647

func (d chargeDevice191) charges(p *game.Player) int {
	return attrInt188(p, d.chargesAttr)
}

func (d chargeDevice191) active(p *game.Player) bool {
	return attrInt188(p, d.inactiveAttr) == 0
}

func (d chargeDevice191) status(p *game.Player) string {
	count := d.charges(p)
	if count <= 0 {
		return fmt.Sprintf(
			"The %s has no charges. It can be charged with %s.",
			d.name, d.fuelName)
	}
	if d.active(p) {
		return fmt.Sprintf(
			"The %s has %s charges. It is active and ready to %s.",
			d.name, comma189(count), d.readyVerb)
	}
	return fmt.Sprintf(
		"The %s has %s charges. It has been deactivated, and will not %s now.",
		d.name, comma189(count), d.readyVerb)
}

func (d chargeDevice191) register(api *plugins.Api) {
	instance.remember(d.plugin, api)
	api.PersistAttribute(d.chargesAttr, 0)
	api.PersistAttribute(d.inactiveAttr, 0)
	api.PersistAttribute(d.withdrawalAttr, 0)
	itemName := "Bonecrusher"
	fuelName := "Ecto-token"
	if d.plugin == "AshSanctifier" {
		itemName, fuelName = "Ash sanctifier", "Death rune"
	}
	api.OnItemActionNamed(itemName, map[string]plugins.ItemActionHandler{
		"Check": func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			event.Player.SendMessage(d.status(event.Player))
			return true
		},
		"Activity": func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			activating := !d.active(p)
			if activating {
				p.SetAttribute(d.inactiveAttr, 0)
				p.SendMessage(fmt.Sprintf(
					"The %s is active and ready to %s.", d.name, d.readyVerb))
			} else {
				p.SetAttribute(d.inactiveAttr, 1)
				p.SendMessage(fmt.Sprintf(
					"The %s has been deactivated, and will not %s now.",
					d.name, d.readyVerb))
			}
			if d.toggleSounds {
				if activating {
					sendSound191(p, 975)
				} else {
					sendSound191(p, 974)
				}
			}
			return true
		},
		"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			fuel := d.charges(p) / d.perFuel
			if fuel > 0 && p.Inventory().GetAddableAmount(
				game.NewItem(d.fuelID, fuel)) >= fuel {
				p.Inventory().Adds(d.fuelID, fuel)
				p.Inventory().RefreshItems()
				p.SetAttribute(d.chargesAttr,
					d.charges(p)-fuel*d.perFuel)
			}
			p.SendMessage(d.status(p))
			return true
		},
	}, nil)
	api.OnItemOnItemNamed(fuelName, itemName,
		func(event *plugins.PluginItemOnItemEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			room := (maxDeviceCharges191 - d.charges(p) + d.perFuel - 1) / d.perFuel
			most := min(p.Inventory().GetAmount(d.fuelID), room)
			if most <= 0 {
				return true
			}
			if d.promptAmount {
				enteredAmount188(p, fmt.Sprintf(
					"How many death runes do you want to add? (1 - %s)",
					comma189(most)), func(amount int) {
					d.addFuel(p, amount)
				})
				return true
			}
			d.addFuel(p, most)
			return true
		}, nil)
	api.OnCustomEvent("destroy-item:destroyed", func(payload any) {
		query, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := query["player"].(*game.Player)
		if p == nil || attrNumber(query["itemId"]) != d.itemID {
			return
		}
		fuel := d.charges(p) / d.perFuel
		p.SetAttribute(d.chargesAttr, 0)
		if fuel > 0 {
			if api := instance.api(d.plugin); api != nil {
				if manager := api.GetItemOnGroundManager(); manager != nil {
					manager.Register(game.NewItemOnGround(
						game.GroundItemSeenByPlayer, p.Username,
						p.Location(), d.fuelID, fuel,
						nil, true, -1, false, nil))
				}
			}
		}
	})
	api.OnCustomEvent(game.BankItemOpEventName, func(payload any) {
		event, ok := payload.(*game.BankItemOpEvent)
		if !ok || event == nil || event.Op != 9 ||
			event.Item.ID() != d.itemID || event.Player == nil {
			return
		}
		event.Handled = true
		p, tab, slot := event.Player, event.Tab, event.Slot
		if tab < 0 || slot < 0 || !game.BankIsOpen(p) {
			return
		}
		bank := p.Bank(tab)
		if bank == nil || bank.ItemAt(slot).ID() != d.itemID {
			return
		}
		enteredAmount188(p, fmt.Sprintf(
			"Set withdrawal charges (0 - %s; 0 disables):",
			comma189(maxDeviceCharges191)), func(amount int) {
			if amount < 0 || amount > maxDeviceCharges191 ||
				!game.BankIsOpen(p) {
				return
			}
			if bank := p.Bank(tab); bank == nil ||
				bank.ItemAt(slot).ID() != d.itemID {
				return
			}
			p.SetAttribute(d.withdrawalAttr, amount)
		})
	})
	api.OnCustomEvent(game.BankWithdrawnItemsEventName, func(payload any) {
		event, ok := payload.(*game.BankWithdrawnItemsEvent)
		if !ok || event == nil || event.Player == nil {
			return
		}
		p := event.Player
		if !game.BankIsOpen(p) ||
			!p.Inventory().Contains(d.itemID) {
			return
		}
		found := false
		for _, item := range event.Items {
			if item.ID() == d.itemID {
				found = true
			}
		}
		wanted := attrInt188(p, d.withdrawalAttr)
		if !found || wanted <= d.charges(p) ||
			wanted > maxDeviceCharges191 {
			return
		}
		needed := (wanted - d.charges(p) + d.perFuel - 1) / d.perFuel
		consumed := 0
		for tab := 0; tab < p.BankCount() && needed > 0; tab++ {
			bank := p.Bank(tab)
			if bank == nil {
				continue
			}
			available := min(needed, bank.GetAmount(d.fuelID))
			if available <= 0 {
				continue
			}
			bank.Delete(d.fuelID, available)
			needed -= available
			consumed += available
		}
		if consumed > 0 {
			p.SetAttribute(d.chargesAttr, min(maxDeviceCharges191,
				d.charges(p)+consumed*d.perFuel))
		}
	})
}

func (d chargeDevice191) addFuel(p *game.Player, wanted int) {
	if !p.Inventory().Contains(d.itemID) || wanted <= 0 {
		return
	}
	room := (maxDeviceCharges191 - d.charges(p) + d.perFuel - 1) / d.perFuel
	fuel := min(wanted, p.Inventory().GetAmount(d.fuelID), room)
	if fuel <= 0 {
		return
	}
	p.Inventory().DeleteNumber(d.fuelID, fuel)
	p.Inventory().RefreshItems()
	p.SetAttribute(d.chargesAttr, min(maxDeviceCharges191,
		d.charges(p)+fuel*d.perFuel))
	p.SendMessage(d.status(p))
	if d.chargeSound > 0 {
		sendSound191(p, d.chargeSound)
	}
}

// deviceDrops191 crushes/scatters generated drops through
// prayer:bury, one charge each, noted drops skipped.
func (d chargeDevice191) deviceDrops191(
	event *npcdrops.GeneratedEvent, ashes bool, diary string) {
	if event == nil || event.Killer == nil {
		return
	}
	p := event.Killer
	if d.charges(p) <= 0 || !d.active(p) ||
		!p.Inventory().Contains(d.itemID) {
		return
	}
	scale := -1.0
	for i := range event.Drops {
		drop := &event.Drops[i]
		if drop.Noted {
			continue
		}
		for drop.Amount > 0 && d.charges(p) > 0 {
			if scale < 0 {
				scale = 0.5
				if diaryComplete189(d.plugin, p, diary, "elite") {
					scale = 1
				}
			}
			request := &prayer.BuryRequest{
				Player: p, ItemID: drop.ItemID, Scale: scale,
				Ashes: ashes, Crushed: !ashes,
			}
			instance.emit(d.plugin, "prayer:bury", request)
			if !request.Handled {
				break
			}
			left := d.charges(p) - 1
			p.SetAttribute(d.chargesAttr, left)
			if !ashes && left%100 == 0 {
				p.SendMessage(fmt.Sprintf(
					"Your bonecrusher has %s charges left.",
					comma189(left)))
			}
			drop.Amount--
		}
	}
	kept := event.Drops[:0]
	for _, drop := range event.Drops {
		if drop.Amount > 0 {
			kept = append(kept, drop)
		}
	}
	event.Drops = kept
}

var BonecrusherPlugin = plugins.Plugin{
	Name:        "Bonecrusher",
	Description: "Bonecrusher: while charged and active in the inventory, crushes the bones a kill drops for Prayer XP, in full with the elite Morytania diary.",
	Members:     true,
	Register: func(api *plugins.Api) {
		bonecrusher191.register(api)
		api.OnCustomEvent("npc-drops:generated", func(payload any) {
			if event, ok := payload.(*npcdrops.GeneratedEvent); ok {
				bonecrusher191.deviceDrops191(event, false, "morytania")
			}
		})
	},
}

var AshSanctifierPlugin = plugins.Plugin{
	Name:        "AshSanctifier",
	Description: "Ash sanctifier: Tyss gives it after the hard Kourend & Kebos diary; charged with death runes, it scatters the ashes demons drop for Prayer XP.",
	Members:     true,
	Register: func(api *plugins.Api) {
		ashSanctifier191.register(api)
		api.OnCustomEvent("npc-drops:generated", func(payload any) {
			event, ok := payload.(*npcdrops.GeneratedEvent)
			if !ok || event == nil || event.NPC == nil {
				return
			}
			def := event.NPC.Definition()
			demon, ok := def.(interface{ HasAttribute(string) bool })
			if !ok || !demon.HasAttribute("demon") {
				return
			}
			if named, ok := def.(interface{ Name() string }); ok &&
				named.Name() == "Skotizo" {
				return
			}
			ashSanctifier191.deviceDrops191(event, true, "kourend")
		})
		api.OnNpcDialogueCondition(ashClaimCondition191)
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event == nil || event.NPCID != 7050 ||
				event.Text != "Thanks for your efforts throughout the tasks set. Here, you may have this." ||
				event.Player == nil {
				return
			}
			p := event.Player
			event.Before = func() {
				if !ownsSanctifier191(p) &&
					p.Inventory().GetFreeSlots() > 0 {
					p.Inventory().Adds(ashSanctifier191.itemID, 1)
					p.Inventory().RefreshItems()
				}
			}
		})
	},
}

func ownsSanctifier191(p *game.Player) bool {
	if p.Inventory().Contains(ashSanctifier191.itemID) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil &&
			bank.GetAmount(ashSanctifier191.itemID) > 0 {
			return true
		}
	}
	return false
}

func ashClaimCondition191(
	event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != 7050 || event.Player == nil {
		return nil
	}
	var answer bool
	switch event.StepID {
	case "5fxbwj":
		answer = !diaryComplete189("AshSanctifier",
			event.Player, "kourend", "hard")
	case "-Gwngq":
		answer = !ownsSanctifier191(event.Player) &&
			event.Player.Inventory().GetFreeSlots() <= 0
	case "Qq8FOu":
		answer = !ownsSanctifier191(event.Player)
	case "JJzaV6":
		answer = ownsSanctifier191(event.Player)
	default:
		return nil
	}
	return &answer
}

// --- crystal weapons (BladeOfSaeldor / BowOfFaerdhinen) ---------------

type crystalWeapon191 struct {
	plugin, name, chargedName, inactiveName, metaKey string
	chargedID, inactiveID, usedPerPercent            int
}

var blade191 = crystalWeapon191{
	plugin: "BladeOfSaeldor", name: "blade of Saeldor",
	chargedName:  "Blade of Saeldor",
	inactiveName: "Blade of Saeldor (inactive)",
	metaKey:      "blade-of-saeldor:charges",
	chargedID:    23995, inactiveID: 23997, usedPerPercent: 1000,
}

var bow191 = crystalWeapon191{
	plugin: "BowOfFaerdhinen", name: "bow of Faerdhinen",
	chargedName:  "Bow of Faerdhinen",
	inactiveName: "Bow of Faerdhinen (inactive)",
	metaKey:      "bow-of-faerdhinen:charges",
	chargedID:    25865, inactiveID: 25862, usedPerPercent: 2000,
}

const (
	crystalNewCharges191 = 10000
	crystalMaxCharges191 = 20000
	crystalShardID191    = 23962
)

func (w crystalWeapon191) chargesUsed(item game.Item) (int, int) {
	raw, ok := item.GetMetaValue(w.metaKey)
	if ok && len(raw) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err == nil {
			charges := attrNumber(obj["charges"])
			if charges < 0 {
				charges = 0
			}
			if charges > crystalMaxCharges191 {
				charges = crystalMaxCharges191
			}
			used := attrNumber(obj["used"])
			if used < 0 {
				used = 0
			}
			return charges, used
		}
	}
	if item.ID() == w.chargedID {
		return crystalNewCharges191, 0
	}
	return 0, 0
}

func (w crystalWeapon191) store(item *game.Item, charges, used int) {
	raw, _ := json.Marshal(map[string]any{
		"charges": charges, "used": used,
	})
	item.SetMetaValue(w.metaKey, raw)
	if charges > 0 && item.ID() == w.inactiveID {
		item.SetID(w.chargedID)
	}
	if charges <= 0 && item.ID() == w.chargedID {
		item.SetID(w.inactiveID)
	}
}

func (w crystalWeapon191) progress(item game.Item) int {
	_, used := w.chargesUsed(item)
	return min(100, used/w.usedPerPercent)
}

// useCharge191 spends one charge from the worn weapon; the
// last charge leaves it charged until attack-finished.
func (w crystalWeapon191) useCharge191(p *game.Player) {
	if p == nil {
		return
	}
	item := p.Equipment().Get(game.WeaponSlot)
	if item.ID() != w.chargedID {
		return
	}
	skip, extra := consumeChargeAsk188(w.plugin, p, item.ID())
	charges, used := w.chargesUsed(item)
	if skip {
		if extra > 0 {
			w.store(&item, min(crystalMaxCharges191, charges+extra), used)
			p.Equipment().Set(game.WeaponSlot, item)
		}
		return
	}
	left := max(0, charges-1)
	if left == 0 {
		raw, _ := json.Marshal(map[string]any{
			"charges": 0, "used": used + 1,
		})
		item.SetMetaValue(w.metaKey, raw)
		p.Equipment().Set(game.WeaponSlot, item)
		crystalSpent191.Store(p, w.plugin)
		return
	}
	w.store(&item, left, used+1)
	p.Equipment().Set(game.WeaponSlot, item)
	if left%500 == 0 {
		p.SendMessage(fmt.Sprintf(
			"<col=ff0000>Your %s has %d charges remaining.</col>",
			w.name, left))
	}
}

var crystalSpent191 sync.Map

func (w crystalWeapon191) attackFinished191(p *game.Player) {
	if p == nil {
		return
	}
	if plugin, ok := crystalSpent191.Load(p); !ok ||
		plugin != w.plugin {
		return
	}
	crystalSpent191.Delete(p)
	item := p.Equipment().Get(game.WeaponSlot)
	if item.ID() != w.chargedID {
		return
	}
	charges, used := w.chargesUsed(item)
	if charges != 0 {
		return
	}
	w.store(&item, 0, used)
	p.Equipment().Set(game.WeaponSlot, item)
	refresh188(p)
	p.Flags = p.Flags.Set(game.FlagAppearance)
	game.AssignWeaponInterface(p)
}

func (w crystalWeapon191) register(api *plugins.Api) {
	instance.remember(w.plugin, api)
	api.OnCustomEvent("combat:attack-finished", func(payload any) {
		event, ok := payload.(*game.CombatAttackEvent)
		if ok && event != nil && event.Attacker != nil {
			w.attackFinished191(event.Attacker.AsPlayer())
		}
	})
	api.OnItemActionNamed(w.chargedName,
		map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				item := inventoryItemAt191(p, event.Slot, event.ItemID)
				if item.ID() != w.chargedID {
					return false
				}
				charges, _ := w.chargesUsed(item)
				p.SendMessage(fmt.Sprintf(
					"Your %s has %s charges remaining, and %d%% progress towards corruption.",
					w.name, comma189(charges), w.progress(item)))
				return true
			},
		}, nil)
	noted := false
	for _, name := range []string{w.chargedName, w.inactiveName} {
		api.OnItemOnItemNamed("Crystal shard", name,
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				slot := event.UsedWithItemSlot
				item := event.UsedWithItem
				if event.UsedItemID == w.chargedID ||
					event.UsedItemID == w.inactiveID {
					slot, item = event.UsedItemSlot, event.UsedItem
				}
				if item.ID() != w.chargedID &&
					item.ID() != w.inactiveID {
					return false
				}
				event.Handled = true
				charges, used := w.chargesUsed(item)
				room := (crystalMaxCharges191 - charges + 99) / 100
				if room < 1 {
					p.SendMessage(fmt.Sprintf(
						"Your %s cannot hold any more charges.", w.name))
					return true
				}
				enteredAmount188(p, fmt.Sprintf(
					"How many shards do you wish to add? (0 - %d)", room),
					func(amount int) {
						current := p.Inventory().ItemAt(slot)
						if current.ID() != w.chargedID &&
							current.ID() != w.inactiveID {
							return
						}
						charges, used := w.chargesUsed(current)
						room := (crystalMaxCharges191 - charges + 99) / 100
						count := min(amount, room,
							p.Inventory().GetAmount(crystalShardID191))
						if count < 1 {
							return
						}
						p.Inventory().DeleteNumber(crystalShardID191, count)
						w.store(&current, min(crystalMaxCharges191,
							charges+count*100), used)
						p.Inventory().Set(slot, current)
						refresh188(p)
						p.Flags = p.Flags.Set(game.FlagAppearance)
						game.AssignWeaponInterface(p)
					})
				_ = used
				return true
			}, &plugins.ItemUseFilter{Noted: &noted})
	}
}

func inventoryItemAt191(p *game.Player, slot, itemID int) game.Item {
	if slot >= 0 && slot < 28 {
		if item := p.Inventory().ItemAt(slot); item.ID() == itemID {
			return item
		}
	}
	if item := p.Equipment().Get(game.WeaponSlot); item.ID() == itemID {
		return item
	}
	for i := 0; i < 28; i++ {
		if item := p.Inventory().ItemAt(i); item.ID() == itemID {
			return item
		}
	}
	return game.NewItem(-1, 0)
}

var BladeOfSaeldorPlugin = plugins.Plugin{
	Name:        "BladeOfSaeldor",
	Description: "Blade of Saeldor: uses one charge per swing and handles the inactive form, built on the shared crystal-weapon charge code.",
	Members:     true,
	Register: func(api *plugins.Api) {
		blade191.register(api)
		api.OnCustomEvent("combat:attack-started", func(payload any) {
			event, ok := payload.(*game.CombatAttackEvent)
			if !ok || event == nil || event.Attacker == nil ||
				event.Method == nil ||
				event.Method.Type() != game.CombatTypeMelee {
				return
			}
			blade191.useCharge191(event.Attacker.AsPlayer())
		})
	},
}

var bowAmmoRegistered191 bool

var BowOfFaerdhinenPlugin = plugins.Plugin{
	Name:        "BowOfFaerdhinen",
	Description: "Bow of Faerdhinen: uses one charge per shot, hit or miss, and has its inactive form, built on the shared crystal-weapon charge code.",
	Members:     true,
	Register: func(api *plugins.Api) {
		bow191.register(api)
		if !bowAmmoRegistered191 {
			bowAmmoRegistered191 = true
			game.RegisterRangedAmmoHandler(
				func(*game.Player, int, bool) *bool { return nil },
				func(p *game.Player, _ game.Location, _ int) bool {
					if p == nil ||
						wornID(p, game.WeaponSlot) != bow191.chargedID {
						return false
					}
					bow191.useCharge191(p)
					return true
				})
		}
	},
}

// --- AncientSceptre ---------------------------------------------------

var ancientSceptres191 = map[int]bool{
	27624: true, 27626: true, // ancient + locked
	28260: true, 28473: true, // blood
	28262: true, 28474: true, // ice
	28264: true, 28475: true, // smoke
	28266: true, 28476: true, // shadow
}

var bloodSceptres191 = map[int]bool{28260: true, 28473: true}
var iceSceptres191 = map[int]bool{28262: true, 28474: true}

// ancientSpellFamily191 maps Ancient spell ids to family.
var ancientSpellFamily191 = map[int]string{
	12939: "smoke", 12963: "smoke", 12951: "smoke", 12975: "smoke",
	12987: "shadow", 13011: "shadow", 12999: "shadow", 13023: "shadow",
	12901: "blood", 12919: "blood", 12911: "blood", 12929: "blood",
	12861: "ice", 12881: "ice", 12871: "ice", 12891: "ice",
}

var ancientOverheals191 sync.Map // *game.MagicHitEffectsPayload -> int
var iceAccuracyRegistered191 bool

var AncientSceptrePlugin = plugins.Plugin{
	Name:        "AncientSceptre",
	Description: "Ancient sceptre passive: boosts the Ancient magic smoke, shadow, blood and ice spell effects by 10%, for the quartz sceptres too; the blood ancient sceptre's Blood spells overheal by 10%; the ice ancient sceptre's Ice spells are 10% more accurate against targets that can be frozen.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AncientSceptre", api)
		api.OnCustomEvent("magic:hit-effects", func(payload any) {
			event, ok := payload.(*game.MagicHitEffectsPayload)
			if !ok || event == nil || !event.Allowed ||
				event.Attacker == nil || event.Spell == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil ||
				!ancientSceptres191[wornID(p, game.WeaponSlot)] {
				return
			}
			family := ancientSpellFamily191[event.Spell.SpellID()]
			if family == "" {
				return
			}
			event.EffectMultiplier *= 1.1
			if family == "blood" &&
				bloodSceptres191[wornID(p, game.WeaponSlot)] {
				ancientOverheals191.Store(event,
					p.Skills().CurrentLevel(game.SkillHitpoints))
			}
		})
		api.OnCustomEvent("magic:hit-effects-applied", func(payload any) {
			event, ok := payload.(*game.MagicHitEffectsPayload)
			if !ok || event == nil || event.Attacker == nil {
				return
			}
			beforeValue, ok := ancientOverheals191.LoadAndDelete(event)
			if !ok {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || event.Hit == nil {
				return
			}
			before := beforeValue.(int)
			maxHP := p.Skills().MaxLevel(game.SkillHitpoints)
			heal := bloodSpellHeal191(p, event)
			target := min(before+heal,
				max(before, int(float64(maxHP)*1.1)))
			if current := p.Skills().CurrentLevel(
				game.SkillHitpoints); target > current {
				p.Skills().SetCurrentLevels(game.SkillHitpoints, target)
			}
		})
		if !iceAccuracyRegistered191 {
			iceAccuracyRegistered191 = true
			// Go has no additive magic-accuracy-percent
			// registry; the +10% is applied as a roll scale
			// (named deviation in docs/SEAMS.md).
			game.RegisterMagicAccuracyModifier(
				func(attacker *game.Mobile, roll int) int {
					if attacker == nil {
						return roll
					}
					p := attacker.AsPlayer()
					if p == nil ||
						!iceSceptres191[wornID(p, game.WeaponSlot)] {
						return roll
					}
					spell := attacker.GetCombat().SelectedSpell()
					if spell == nil ||
						ancientSpellFamily191[spell.SpellID()] != "ice" {
						return roll
					}
					if !canBeFrozen191(attacker.GetCombat().Target()) {
						return roll
					}
					return roll * 110 / 100
				})
		}
	},
}

// bloodSpellHeal191 is BloodbarkArmour's bloodSpellHeal:
// floor(damage * 0.25 * multiplier), scaled by bloodbark
// pieces worn (2% each over the 25% base).
func bloodSpellHeal191(p *game.Player,
	event *game.MagicHitEffectsPayload) int {
	if event == nil || event.Hit == nil {
		return 0
	}
	multiplier := event.EffectMultiplier
	if multiplier == 0 {
		multiplier = 1
	}
	base := int(float64(event.Hit.TotalDamage()) * 0.25 * multiplier)
	pieces := 0
	for _, slot := range []int{
		game.HeadSlot, game.BodySlot, game.LegSlot,
		game.HandsSlot, game.FeetSlot,
	} {
		name := strings.ToLower(itemName189(p, wornID(p, slot)))
		if strings.Contains(name, "bloodbark") {
			pieces++
		}
	}
	return base * (25 + 2*pieces) / 25
}

func canBeFrozen191(target *game.Mobile) bool {
	if target == nil {
		return false
	}
	timers := target.GetTimers()
	if timers.Has(game.TimerKeyFreeze) ||
		timers.Has(game.TimerKeyFreezeImmunity) {
		return false
	}
	if game.HasCombatFlag(target, "combat:unfreezable") {
		return false
	}
	if npc := target.AsNPC(); npc != nil {
		if def, ok := npc.Definition().(interface {
			FreezeResistance() int
		}); ok && def.FreezeResistance() >= 100 {
			return false
		}
	}
	return true
}

// --- ShadowflameQuadrant ----------------------------------------------

const shadowflameID191 = 33253

// elementalSpells191: standard elemental spell id ->
// projectile, end graphic (transcribed).
var elementalSpells191 = map[int][2]int{
	1152: {91, 92}, 1154: {94, 95}, 1156: {97, 98}, 1158: {100, 101},
	1160: {118, 119}, 1163: {121, 122}, 1166: {124, 125}, 1169: {127, 128},
	1172: {133, 134}, 1175: {136, 137}, 1177: {139, 140}, 1181: {130, 131},
	1183: {159, 160}, 1185: {162, 163}, 1188: {165, 166}, 1189: {156, 157},
	21876: {1456, 1457}, 21877: {1459, 1460},
	21878: {1462, 1463}, 21879: {1465, 1466},
}

var shadowLaunched191 sync.Map // *game.PendingHit -> bool
var shadowMeleeRegistered191 bool

var ShadowflameQuadrantPlugin = plugins.Plugin{
	Name:        "ShadowflameQuadrant",
	Description: "The Shadowflame quadrant's second elemental spell, its spells counting as the target's weakness, and its 8-tile reach without melee.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ShadowflameQuadrant", api)
		if !shadowMeleeRegistered191 {
			shadowMeleeRegistered191 = true
			game.RegisterMeleeAllowed(func(p *game.Player) bool {
				return wornID(p, game.WeaponSlot) != shadowflameID191
			})
			game.RegisterMeleeAttackDistance(
				func(p *game.Player, fallback int) int {
					if wornID(p, game.WeaponSlot) == shadowflameID191 {
						return 8
					}
					return fallback
				})
		}
		api.OnPlayerDealtDamage(shadowLaunch191)
		api.OnCombatHitResolved(shadowLand191)
		api.OnCustomEvent("elemental-spells:weakness",
			func(payload any) {
				request, ok := payload.(*upstreamdelta.
					Batch4AElementalWeaknessRequest)
				if !ok || request == nil || request.Weakness == nil ||
					request.Element == 0 || request.Spell == nil ||
					request.Attacker == nil {
					return
				}
				if _, elemental := elementalSpells191[request.Spell.SpellID()]; !elemental {
					return
				}
				p := request.Attacker.AsPlayer()
				if p == nil ||
					wornID(p, game.WeaponSlot) != shadowflameID191 {
					return
				}
				request.Weakness.Type = request.Element
			})
	},
}

func shadowLaunch191(event *plugins.PlayerDealtDamageEvent) {
	if event == nil || event.Player == nil || event.Target == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil ||
		hit.CombatType() != game.CombatTypeMagic ||
		!hit.HandleAfterHitEffects() {
		return
	}
	if _, launched := shadowLaunched191.Load(hit); launched {
		return
	}
	spell := hit.Spell()
	if spell == nil {
		return
	}
	row, elemental := elementalSpells191[spell.SpellID()]
	if !elemental ||
		wornID(event.Player, game.WeaponSlot) != shadowflameID191 {
		return
	}
	var victim game.ProjectileMobile
	if target := event.Target.AsPlayer(); target != nil {
		victim = target
	} else if target := event.Target.AsNPC(); target != nil {
		victim = target
	}
	if victim != nil {
		projectile := game.CreateProjectile(event.Player, victim,
			row[0], 0, 20, 43, 31).WithEndDelay(30)
		projectile.SendProjectile()
		endCycle := projectile.GetTiming().EndCycleOffset
		sound := game.SoundSpellFailSplash
		if hit.IsAccurate() {
			sound = game.ImpactSoundFor(spell)
		}
		if sound.ID() > 0 {
			loc := event.Target.Location()
			game.PlayAreaSound(game.PlayAreaSoundOptions{
				SoundID: sound.ID(), Source: event.Target,
				X: loc.X, Y: loc.Y, Level: loc.Z,
				Loops:  sound.LoopType(),
				Delay:  endCycle + sound.Delay(),
				Radius: game.MagicImpactSoundRadius,
			})
		}
		graphic := 85 // splash
		if hit.IsAccurate() {
			graphic = row[1]
		}
		event.Target.PerformGraphic(graphic, 0, endCycle)
	}
	game.SendSound(event.Player, game.CastSoundFor(spell))
	shadowLaunched191.Store(hit, true)
}

func shadowLand191(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil {
		return
	}
	if _, launched := shadowLaunched191.LoadAndDelete(hit); !launched {
		return
	}
	queued := 0
	if combat := event.Target.GetCombat(); combat != nil &&
		combat.HitQueue() != nil {
		queued = combat.HitQueue().QueuedDamage()
	}
	remaining := mobileHitpoints191(event.Target) - queued
	if !hit.IsAccurate() || remaining <= 0 {
		return
	}
	damage := min(remaining, hit.TotalDamage()*40/100)
	delay := max(0, 1-game.HitProcessingDelay(hit))
	noAfter := false
	second := game.NewPendingHitConfig(event.Attacker, event.Target,
		game.MagicMethod, game.PendingHitConfig{
			Delay: delay, StatusDamage: true, Damage: &damage,
			HandleAfterHitEffects: &noAfter,
			SpellContext:          hit.SpellContext(),
		})
	second.SetSpell(hit.Spell())
	game.AddPendingHit(second)
}

func mobileHitpoints191(mobile *game.Mobile) int {
	if mobile == nil {
		return 0
	}
	if p := mobile.AsPlayer(); p != nil {
		return p.Skills().CurrentLevel(game.SkillHitpoints)
	}
	if npc := mobile.AsNPC(); npc != nil {
		return npc.CurrentHitpoints()
	}
	return 0
}

// --- FangOfTheHound ---------------------------------------------------

const fangID191 = 33249

type flamesSpell191 struct{ maxHit int }

func (s *flamesSpell191) SpellID() int          { return fangID191 }
func (s *flamesSpell191) MaximumHit() int       { return s.maxHit }
func (s *flamesSpell191) BaseExperience() int   { return 0 }
func (s *flamesSpell191) SplashExperience() int { return 0 }
func (s *flamesSpell191) AttackSpeed() int      { return 5 }
func (s *flamesSpell191) HitDelay() int         { return -1 }
func (s *flamesSpell191) CanCast(*game.Player, bool) bool {
	return true
}
func (s *flamesSpell191) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s *flamesSpell191) StartCast(*game.Mobile, *game.Mobile)             {}
func (s *flamesSpell191) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s *flamesSpell191) SpellRadius() int                                 { return 0 }

var fangHits191 sync.Map // *game.PendingHit -> bool (special)

var FangOfTheHoundPlugin = plugins.Plugin{
	Name:    "FangOfTheHound",
	Members: true,
	Register: func(api *plugins.Api) {
		instance.remember("FangOfTheHound", api)
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Attacker == nil ||
				event.CombatType != plugins.CombatTypeMelee {
				return
			}
			hit, ok := event.Hit.(*game.PendingHit)
			if !ok || hit == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || wornID(p, game.WeaponSlot) != fangID191 ||
				!leagueSix190("FangOfTheHound", p) {
				return
			}
			special := p.GetCombat().IsSpecialActivated() &&
				game.CombatSpecialForItem(fangID191) != nil &&
				game.CombatSpecialForItem(fangID191).ID == "fang_of_the_hound"
			fangHits191.Store(hit, special)
		})
		api.OnPlayerDealtDamage(func(event *plugins.PlayerDealtDamageEvent) {
			if event == nil || event.Player == nil || event.Target == nil {
				return
			}
			hit, ok := event.Hit.(*game.PendingHit)
			if !ok || hit == nil {
				return
			}
			specialValue, ok := fangHits191.LoadAndDelete(hit)
			if !ok || !hit.IsAccurate() {
				return
			}
			if special, _ := specialValue.(bool); !special &&
				randFloat191() >= 0.05 {
				return
			}
			castFlames191(event.Player, event.Target, hit.Delay())
		})
		api.OnItemActionNamed("Fang of the hound",
			map[string]plugins.ItemActionHandler{
				"Inspect": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					event.Player.PerformAnimation(
						cacheSeq190("human_karambit_inspect", -1), 0)
					return true
				},
			}, nil)
	},
}

func castFlames191(p *game.Player, target *game.Mobile, delay int) {
	if p == nil || target == nil || mobileHitpoints191(target) <= 0 {
		return
	}
	maxHit := 10
	if npc := target.AsNPC(); npc != nil {
		percent := fireWeakness191(p, target)
		if percent > 0 {
			maxHit += 10 * percent / 100
		}
	}
	spell := &flamesSpell191{maxHit: maxHit}
	previous := p.GetCombat().CastSpell()
	p.GetCombat().SetCastSpell(spell)
	rollAccuracy := false
	hit := game.NewPendingHitConfig(&p.Mobile, target,
		game.MagicMethod, game.PendingHitConfig{
			Delay: delay, RollAccuracy: &rollAccuracy,
			Ordinary: true,
		})
	hit.SetSpell(spell)
	p.GetCombat().SetCastSpell(previous)
	game.AddPendingHit(hit)
	size := 1
	if npc := target.AsNPC(); npc != nil {
		size = npc.Size()
	}
	if size < 1 {
		size = 1
	}
	if size > 5 {
		size = 5
	}
	schedule189("FangOfTheHound", max(0, delay), func(int) bool {
		if mobileHitpoints191(target) > 0 {
			target.PerformGraphic(3742+size-1, 0, 0)
		}
		return true
	})
}

// fireWeakness191 asks elemental-spells:weakness for the
// target's fire weakness percent.
func fireWeakness191(p *game.Player, target *game.Mobile) int {
	npc := target.AsNPC()
	if npc == nil {
		return 0
	}
	var weakness *upstreamdelta.Batch4AWeakness
	if def, ok := npc.Definition().(interface {
		ElementalWeakness() (definition.ElementalWeakness, bool)
	}); ok {
		if value, has := def.ElementalWeakness(); has {
			weakness = &upstreamdelta.Batch4AWeakness{
				Type: value.Type, Percent: value.Percent,
			}
		}
	}
	request := &upstreamdelta.Batch4AElementalWeaknessRequest{
		Attacker: &p.Mobile, Target: target,
		Spell: &flamesSpell191{maxHit: 10}, Element: 4,
		Weakness: weakness,
	}
	instance.emit("FangOfTheHound", "elemental-spells:weakness", request)
	percent := request.Added
	if request.Weakness != nil && request.Weakness.Type == 4 {
		percent += request.Weakness.Percent
	}
	if percent < 0 {
		return 0
	}
	return percent
}

// --- ImbuedHeart ------------------------------------------------------

const (
	imbuedHeartID191    = 20724
	saturatedHeartID191 = 27641
	ancientEssenceID191 = 27616
	heartReadyAttr191   = "imbued-heart:ready-at"
	heartUntilAttr191   = "imbued-heart:saturated-until"
)

var ImbuedHeartPlugin = plugins.Plugin{
	Name:        "ImbuedHeart",
	Description: "Adds the imbued and saturated hearts' Invigorate Magic boost with its seven-minute (five for saturated) shared cooldown, and the saturated upgrade.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ImbuedHeart", api)
		api.PersistAttribute(heartReadyAttr191, 0)
		api.PersistAttribute(heartUntilAttr191, 0)
		api.OnItemActionNamed("Imbued heart",
			map[string]plugins.ItemActionHandler{
				"Invigorate": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					invigorate191(event.Player, false, event.ItemID)
					return true
				},
			}, nil)
		api.OnItemActionNamed("Saturated heart",
			map[string]plugins.ItemActionHandler{
				"Invigorate": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					invigorate191(event.Player, true, event.ItemID)
					return true
				},
			}, nil)
		noted := false
		api.OnItemOnItemNamed("Ancient essence", "Imbued heart",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Handled = true
				saturatePrompt191(event.Player)
				return true
			}, &plugins.ItemUseFilter{Noted: &noted})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event != nil {
				heartProcess191(event.Player)
			}
		})
		api.OnCustomEvent("stats:boost-held", func(payload any) {
			request, ok := payload.(*consumablesBoostHeld191)
			if !ok || request == nil || request.Player == nil {
				return
			}
			p := request.Player
			until := int64(attrNumber(p.GetAttribute(heartUntilAttr191)))
			max := p.Skills().MaxLevel(game.SkillMagic)
			capLevel := max + max/10 + 4
			if until > time.Now().UnixMilli() &&
				p.Skills().CurrentLevel(game.SkillMagic) <= capLevel {
				if request.Held == nil {
					request.Held = map[int]bool{}
				}
				request.Held[game.SkillMagic] = true
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil {
				resetHeart191(event.Player)
			}
		})
		for _, name := range []string{
			"pool-of-refreshment:drunk", "free-for-all-portal:used",
		} {
			api.OnCustomEvent(name, func(payload any) {
				if query, ok := payload.(map[string]any); ok {
					if p, ok := query["player"].(*game.Player); ok {
						resetHeart191(p)
					}
				}
			})
		}
	},
}

// consumablesBoostHeld191 mirrors consumables.BoostHeldRequest
// without an import cycle risk; the real payload type is
// matched in heartBoostHeld191 below.
type consumablesBoostHeld191 = consumables.BoostHeldRequest

func heartBoostedLevel191(base, flat int) int {
	return base + base/10 + flat
}

func invigorate191(p *game.Player, saturated bool, itemID int) {
	now := time.Now().UnixMilli()
	ready := int64(attrNumber(p.GetAttribute(heartReadyAttr191)))
	if ready > now {
		minutes := (ready - now + 59999) / 60000
		p.SendMessage(fmt.Sprintf(
			"The heart is still drained of its power. Judging by how it feels, it will be ready in around %d minutes.",
			minutes))
		return
	}
	flat, cooldown := 1, int64(7*60*1000)
	if saturated {
		flat, cooldown = 4, 5*60*1000
	}
	p.SetAttribute(heartReadyAttr191, int(now+cooldown))
	boostSkill191(p, game.SkillMagic, flat)
	if saturated {
		p.SetAttribute(heartUntilAttr191, int(now+cooldown))
	}
	graphic := 1316
	if saturated {
		graphic = cacheSpot190("imbued_heart_impact02", -1)
	}
	p.PerformGraphic(graphic, 0, 0)
	sendSound191(p, 6847)
	heartProcess191(p)
	instance.emit("ImbuedHeart", "imbued-heart:invigorated",
		map[string]any{"player": p, "itemId": itemID})
}

func boostSkill191(p *game.Player, skill int, flat int) {
	max := p.Skills().MaxLevel(skill)
	current := p.Skills().CurrentLevel(skill)
	boost := max/10 + flat
	if current < max+boost {
		p.Skills().IncreaseCurrentLevel(skill, boost, max+boost)
	}
}

func heartProcess191(p *game.Player) {
	if p == nil {
		return
	}
	now := time.Now().UnixMilli()
	ready := int64(attrNumber(p.GetAttribute(heartReadyAttr191)))
	until := int64(attrNumber(p.GetAttribute(heartUntilAttr191)))
	steps := 0
	if ready > now {
		steps = int((ready - now + 5999) / 6000)
	}
	ticks := 0
	if until > now {
		ticks = int((until - now + 599) / 600)
	}
	sendVarbitName191(p, "imbued_heart_timer", steps, func() {
		heart := "imbued"
		if until > 0 {
			heart = "saturated"
		}
		p.SendMessage(fmt.Sprintf(
			"<col=ff3045>Your %s heart has regained its magical power.</col>",
			heart))
	})
	if until > 0 && ticks == 0 {
		p.SetAttribute(heartUntilAttr191, 0)
		max := p.Skills().MaxLevel(game.SkillMagic)
		current := p.Skills().CurrentLevel(game.SkillMagic)
		if current > max && current <= heartBoostedLevel191(max, 4) {
			p.Skills().SetCurrentLevels(game.SkillMagic, max)
		}
	}
	sendVarbitName191(p, "saturated_heart_time", ticks, func() {
		p.SendMessage("<col=ff3045>The effects of the saturated heart have worn off.")
	})
	base := 0
	if ticks > 0 {
		base = heartBoostedLevel191(
			p.Skills().MaxLevel(game.SkillMagic), 4)
	}
	sendVarbitName191(p, "saturated_heart_base", base, nil)
}

// sendVarbitName191 sends a cache varbit when changed;
// onZero runs when it falls to 0 from above.
func sendVarbitName191(p *game.Player, name string, value int,
	onZero func()) {
	if cacheDefs == nil || p.Session == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(name)
	if err != nil || !ok {
		return
	}
	sender, ok := p.Session.(interface {
		SendVarbit(int, int)
		GetVarbit(int) int
	})
	if !ok || sender.GetVarbit(id) == value {
		return
	}
	was := sender.GetVarbit(id)
	sender.SendVarbit(id, value)
	if was > 0 && value == 0 && onZero != nil {
		onZero()
	}
}

func resetHeart191(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(heartReadyAttr191, 0)
	p.SetAttribute(heartUntilAttr191, 0)
	for _, name := range []string{
		"imbued_heart_timer", "saturated_heart_time",
		"saturated_heart_base",
	} {
		sendVarbitName191(p, name, 0, nil)
	}
}

func saturatePrompt191(p *game.Player) {
	if p.Inventory().GetAmount(ancientEssenceID191) < 150000 {
		startDialogue191(p, game.NewItemStatementDialogue(
			0, imbuedHeartID191,
			"You'll need 150,000 ancient essence to saturate your<br>imbued heart."))
		return
	}
	option := game.NewOptionDialogue(1, recoilOptionAction{
		fn: func(chosen game.DialogueOption) {
			removeInterface191(p)
			if chosen == 1 {
				saturateHeart191(p)
			}
		}}, "Yes.", "No.")
	option.SetTitle("Do you wish to saturate your imbued heart?")
	startDialogue191(p,
		game.NewStatementDialogue(0,
			"Do you wish to use 150,000 ancient essence to saturate your imbued heart? This process is non-reversible."),
		option)
}

func saturateHeart191(p *game.Player) {
	slot := -1
	for i := 0; i < 28; i++ {
		if p.Inventory().ItemAt(i).ID() == imbuedHeartID191 {
			slot = i
			break
		}
	}
	if slot < 0 ||
		p.Inventory().GetAmount(ancientEssenceID191) < 150000 {
		return
	}
	p.Inventory().DeleteNumber(ancientEssenceID191, 150000)
	p.Inventory().Set(slot, game.NewItem(saturatedHeartID191, 1))
	p.Inventory().RefreshItems()
	p.PerformGraphic(cacheSpot190("imbued_heart_impact03", -1), 0, 70)
	sendSound191(p, 6654)
	p.Skills().AddExperience(game.SkillMagic, 500)
	startDialogue191(p, game.NewItemStatementDialogue(
		0, saturatedHeartID191,
		"You use 150,000 ancient essence to saturate your<br>imbued heart, turning it into a saturated heart."))
}

// --- AmuletOfChemistry ------------------------------------------------

const (
	chemistryID191    = 21163
	alchemistID191    = 29988
	chemistryAttr191  = "amulet-of-chemistry:charges"
	chemistryStopAttr = "amulet-of-chemistry:stop-on-break"
	alchemistMeta191  = "alchemists-amulet:charges"
	alchemistMax191   = 5000
)

func alchemistIDs191() (charged, uncharged int) {
	return cacheObj191("amulet_of_chemistry_imbued_charged", alchemistID191),
		cacheObj191("amulet_of_chemistry_imbued_uncharged", -1)
}

var AmuletOfChemistryPlugin = plugins.Plugin{
	Name:        "AmuletOfChemistry",
	Description: "Amulet of chemistry: 5% extra-dose chance with five charges. Alchemist's amulet: 15% chance, charging, noted refunds and persistent item charges.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AmuletOfChemistry", api)
		api.PersistAttribute(chemistryAttr191, 5)
		api.PersistAttribute(chemistryStopAttr, false)
		api.OnCustomEvent("herblore:mix", chemistryMix191)
		api.OnCustomEvent("herblore:made", chemistryMade191)
		api.OnItemActionNamed("Amulet of chemistry",
			map[string]plugins.ItemActionHandler{
				"Options": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					removeInterface191(p)
					if api := instance.api("AmuletOfChemistry"); api != nil {
						api.SendMultiChatboxPrompt(p, "Select an option",
							"Check charges.", func(who *game.Player) {
								removeInterface191(who)
								who.SendMessage(fmt.Sprintf(
									"Your amulet of chemistry has %s left.",
									chemistryChargeText191(chemistryCharges191(who))))
							},
							"Toggle action when amulet breaks.",
							func(who *game.Player) {
								if api := instance.api("AmuletOfChemistry"); api != nil {
									api.SendMultiChatboxPrompt(who,
										"When your amulet breaks, what would you like to do?",
										"Stop making potions when my amulet breaks.",
										func(w *game.Player) {
											removeInterface191(w)
											w.SetAttribute(chemistryStopAttr, true)
										},
										"Continue making potions when my amulet breaks.",
										func(w *game.Player) {
											removeInterface191(w)
											w.SetAttribute(chemistryStopAttr, false)
										})
								}
							})
					}
					return true
				},
				"Break": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p, slot := event.Player, event.Slot
					if api := instance.api("AmuletOfChemistry"); api != nil {
						api.SendMultiChatboxPrompt(p, fmt.Sprintf(
							"Status: %s left.",
							chemistryChargeText191(chemistryCharges191(p))),
							"Break the amulet.", func(who *game.Player) {
								removeInterface191(who)
								if who.Inventory().ItemAt(slot).ID() != chemistryID191 {
									return
								}
								who.Inventory().DeleteNumber(chemistryID191, 1)
								who.Inventory().RefreshItems()
								who.SetAttribute(chemistryAttr191, 5)
								startDialogue191(who,
									game.NewItemStatementDialogue(0, chemistryID191,
										"The amulet shatters. Your next amulet of chemistry will<br>start afresh from 5 charges."))
							},
							"Cancel.", func(who *game.Player) {
								removeInterface191(who)
							})
					}
					return true
				},
			}, nil)
		api.OnItemActionNamed("Alchemist's amulet",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					item := inventoryItemAt191(event.Player,
						event.Slot, event.ItemID)
					event.Player.SendMessage(fmt.Sprintf(
						"Your alchemist's amulet has %s charges remaining.",
						comma189(alchemistCharges191(item))))
					return true
				},
				"Charge": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					alchemistChargePrompt191(event.Player, event.Slot)
					return true
				},
				"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p, slot := event.Player, event.Slot
					if api := instance.api("AmuletOfChemistry"); api != nil {
						api.SendMultiChatboxPrompt(p,
							"Uncharge your alchemist's amulet?",
							"Uncharge (remaining partial charges will be lost).",
							func(who *game.Player) {
								removeInterface191(who)
								alchemistUncharge191(who, slot)
							},
							"Cancel.", func(who *game.Player) {
								removeInterface191(who)
							})
					}
					return true
				},
			}, nil)
		noted := false
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil || event.Handled {
				return
			}
			charged, uncharged := alchemistIDs191()
			amuletSlot := -1
			if event.UsedItemID == charged || event.UsedItemID == uncharged {
				amuletSlot = event.UsedItemSlot
			} else if event.UsedWithItemID == charged ||
				event.UsedWithItemID == uncharged {
				amuletSlot = event.UsedWithItemSlot
			}
			if amuletSlot < 0 ||
				(event.UsedItemID != chemistryID191 &&
					event.UsedWithItemID != chemistryID191) {
				return
			}
			event.Handled = true
			alchemistChargePrompt191(event.Player, amuletSlot)
		}, &plugins.ItemUseFilter{Noted: &noted})
		api.OnCustomEvent("omnishop:purchase", func(payload any) {
			request, ok := payload.(*game.OmnishopPurchaseRequest)
			if !ok || request == nil || request.Player == nil ||
				request.Shop != "mixology_rewards" ||
				request.Stock != "mixology_stock_amulet" {
				return
			}
			charged, _ := alchemistIDs191()
			item := game.NewItem(charged, 1)
			setMetaInt188(&item, alchemistMeta191, 50)
			request.Player.Inventory().Add(item, false)
			request.Player.Inventory().RefreshItems()
			request.Handled = true
			instance.emit("AmuletOfChemistry", "collection-log:obtain",
				map[string]any{
					"player": request.Player, "itemId": charged,
					"amount": 1,
				})
		})
	},
}

func chemistryCharges191(p *game.Player) int {
	value := p.GetAttribute(chemistryAttr191)
	if value == nil {
		return 5
	}
	charges := attrNumber(value)
	if charges < 1 {
		return 1
	}
	if charges > 5 {
		return 5
	}
	return charges
}

func chemistryChargeText191(left int) string {
	if left == 1 {
		return "one charge"
	}
	return fmt.Sprintf("%d charges", left)
}

// extraDose191 is withExtraDose: the product with one dose
// more, or 0.
func extraDose191(p *game.Player, productID int) int {
	name := itemName189(p, productID)
	if strings.HasSuffix(strings.ToLower(name), "(unf)") ||
		strings.HasPrefix(strings.ToLower(name), "guthix rest(") {
		return 0
	}
	if from := cacheObj191("3dosehaemostaticdressing", -1); from > 0 &&
		productID == from {
		return cacheObj191("4dosehaemostaticdressing", 0)
	}
	request := &consumables.DoseFamilyRequest{ItemID: productID}
	instance.emit("AmuletOfChemistry", "potions:dose-family", request)
	if request.Family == nil || request.Family.Doses < 1 ||
		request.Family.Doses >= 4 {
		return 0
	}
	if request.Family.Doses+1 < len(request.Family.ByDose) {
		return request.Family.ByDose[request.Family.Doses+1]
	}
	return 0
}

func productDoses191(p *game.Player, productID int) int {
	request := &consumables.DoseFamilyRequest{ItemID: productID}
	instance.emit("AmuletOfChemistry", "potions:dose-family", request)
	if request.Family != nil && request.Family.Doses > 0 {
		return request.Family.Doses
	}
	return 4
}

func chemistryMix191(payload any) {
	mix, ok := payload.(*herblore.HerbloreMixEvent)
	if !ok || mix == nil || mix.Player == nil {
		return
	}
	p := mix.Player
	// Alchemist's amulet first (its own charge), then
	// chemistry; upstream registers chemistry first but
	// the worn amulet is one or the other.
	charged, _ := alchemistIDs191()
	if wornID(p, game.AmuletSlot) == charged {
		item := p.Equipment().Get(game.AmuletSlot)
		if alchemistCharges191(item) > 0 {
			if product := extraDose191(p, mix.ProductID); product > 0 &&
				randFloat191() < 0.15 {
				mix.ProductID = product
				mix.ExtraDose = true
				mix.AlchemistExtraDose = product
			}
		}
		return
	}
	if wornID(p, game.AmuletSlot) != chemistryID191 ||
		randFloat191() >= 0.05 {
		return
	}
	if product := extraDose191(p, mix.ProductID); product > 0 {
		mix.ProductID = product
		mix.ExtraDose = true
	}
}

func chemistryMade191(payload any) {
	made, ok := payload.(*herblore.HerbloreMadeEvent)
	if !ok || made == nil || made.Player == nil || made.Mix == nil {
		return
	}
	p, mix := made.Player, made.Mix
	if mix.AlchemistExtraDose != nil {
		product, _ := mix.AlchemistExtraDose.(int)
		mix.AlchemistExtraDose = nil
		supplied := mix.ExtraDose
		mix.ExtraDose = false
		if !supplied || made.ItemID != product ||
			mix.ProductID != product {
			return
		}
		item := p.Equipment().Get(game.AmuletSlot)
		charged, uncharged := alchemistIDs191()
		if item.ID() != charged {
			return
		}
		left := alchemistCharges191(item) - 1
		setAlchemistCharges191(&item, left, charged, uncharged)
		p.Equipment().Set(game.AmuletSlot, item)
		message := "Your alchemist's amulet helps you create an extra dose."
		if left == 0 {
			message += " It has run out of charges."
			refresh188(p)
		}
		p.SendMessage(message)
		return
	}
	if !mix.ExtraDose {
		return
	}
	left := chemistryCharges191(p) - 1
	base := fmt.Sprintf(
		"Your amulet of chemistry helps you create a %d-dose potion.",
		productDoses191(p, mix.ProductID))
	switch {
	case left > 1:
		p.SetAttribute(chemistryAttr191, left)
		p.SendTypedMessage(105, fmt.Sprintf("%s It has %s left.",
			base, chemistryChargeText191(left)), "")
	case left == 1:
		p.SetAttribute(chemistryAttr191, left)
		p.SendMessage(fmt.Sprintf(
			"%s <col=ff0000>It has %s left.</col>",
			base, chemistryChargeText191(left)))
	default:
		p.SetAttribute(chemistryAttr191, 5)
		p.Equipment().Set(game.AmuletSlot, game.NewItem(-1, 0))
		p.Equipment().RefreshItems()
		p.Flags = p.Flags.Set(game.FlagAppearance)
		p.SendMessage(base + " <col=ff0000>It then crumbles to dust.</col>")
		mix.Stop = p.GetAttribute(chemistryStopAttr) == true
	}
}

func alchemistCharges191(item game.Item) int {
	charged, _ := alchemistIDs191()
	if item.ID() != charged {
		return 0
	}
	charges, ok := metaInt188(item, alchemistMeta191)
	if !ok {
		return 0
	}
	if charges < 0 {
		return 0
	}
	if charges > alchemistMax191 {
		return alchemistMax191
	}
	return charges
}

func setAlchemistCharges191(item *game.Item, charges, charged,
	uncharged int) {
	if charges > 0 {
		item.SetID(charged)
		setMetaInt188(item, alchemistMeta191, charges)
	} else {
		item.SetID(uncharged)
		setMetaInt188(item, alchemistMeta191, 0)
	}
}

func alchemistChargePrompt191(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	charged, uncharged := alchemistIDs191()
	if item.ID() != charged && item.ID() != uncharged {
		// Worn amulet.
		item = p.Equipment().Get(game.AmuletSlot)
		slot = -1
		if item.ID() != charged && item.ID() != uncharged {
			return
		}
	}
	if alchemistMax191-alchemistCharges191(item) < 10 {
		p.SendMessage("Your alchemist's amulet cannot hold any more amulets of chemistry.")
		return
	}
	if p.Inventory().GetAmount(chemistryID191) == 0 {
		p.SendMessage("You need an amulet of chemistry to charge your alchemist's amulet.")
		return
	}
	enteredAmount188(p,
		"How many amulets of chemistry would you like to use?",
		func(amount int) {
			current := item
			if slot >= 0 {
				current = p.Inventory().ItemAt(slot)
			} else {
				current = p.Equipment().Get(game.AmuletSlot)
			}
			if current.ID() != charged && current.ID() != uncharged {
				return
			}
			count := min(max(0, amount),
				p.Inventory().GetAmount(chemistryID191),
				(alchemistMax191-alchemistCharges191(current))/10)
			if count <= 0 {
				return
			}
			p.Inventory().DeleteNumber(chemistryID191, count)
			total := alchemistCharges191(current) + count*10
			setAlchemistCharges191(&current, total, charged, uncharged)
			if slot >= 0 {
				p.Inventory().Set(slot, current)
			} else {
				p.Equipment().Set(game.AmuletSlot, current)
			}
			refresh188(p)
			plural := "s"
			if count == 1 {
				plural = ""
			}
			p.SendMessage(fmt.Sprintf(
				"You add %s amulet%s of chemistry. Your alchemist's amulet now has %s charges.",
				comma189(count), plural, comma189(total)))
		})
}

func alchemistUncharge191(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	charged, uncharged := alchemistIDs191()
	worn := false
	if item.ID() != charged && item.ID() != uncharged {
		item = p.Equipment().Get(game.AmuletSlot)
		worn = true
		if item.ID() != charged && item.ID() != uncharged {
			return
		}
	}
	count := alchemistCharges191(item) / 10
	noteID := chemistryID191
	if defs := p.ItemDefinitions(); defs != nil {
		_ = defs
	}
	if count > 0 && p.Inventory().GetAddableAmount(
		game.NewItem(noteID, count)) < count {
		p.SendMessage("You don't have enough inventory space to uncharge your alchemist's amulet.")
		return
	}
	if count > 0 {
		p.Inventory().Adds(noteID, count)
	}
	setAlchemistCharges191(&item, 0, charged, uncharged)
	if worn {
		p.Equipment().Set(game.AmuletSlot, item)
	} else {
		p.Inventory().Set(slot, item)
	}
	refresh188(p)
	p.SendMessage("You uncharge your alchemist's amulet.")
}

// --- BrimstoneRing ----------------------------------------------------

var brimstoneParts191 = []struct {
	name string
	id   int
}{
	{"Hydra's eye", 22973},
	{"Hydra's fang", 22971},
	{"Hydra's heart", 22969},
}

const brimstoneRingID191 = 22975

var brimstoneDecisions191 sync.Map // *game.Player -> [2]int64

var BrimstoneRingPlugin = plugins.Plugin{
	Name:        "BrimstoneRing",
	Description: "Brimstone ring: combine the Hydra's eye, fang and heart, with a confirmation and a Proceed or Cancel prompt.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BrimstoneRing", api)
		noted := false
		for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
			api.OnItemOnItemNamed(
				brimstoneParts191[pair[0]].name,
				brimstoneParts191[pair[1]].name,
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					if !brimstoneHasParts191(p) {
						return false
					}
					event.Handled = true
					option := game.NewOptionDialogue(1,
						recoilOptionAction{fn: func(
							chosen game.DialogueOption) {
							removeInterface191(p)
							if chosen == 1 {
								combineBrimstone191(p)
							}
						}},
						"Proceed with the combination.", "Cancel.")
					option.SetTitle("Select an option")
					startDialogue191(p,
						game.NewStatementDialogue(0,
							"Are you sure you wish to combine the <col=ff0000>Hydra Heart, the Hydra Eye, and Hydra Fang into the Brimstone Ring? This cannot be reversed.</col>"),
						option)
					return true
				}, &plugins.ItemUseFilter{Noted: &noted})
		}
		api.OnCustomEvent("combat:magic-defence-roll",
			func(payload any) {
				request, ok := payload.(*game.MagicDefenceRollPayload)
				if !ok || request == nil || request.Attacker == nil ||
					request.Target == nil ||
					request.Target == request.Attacker {
					return
				}
				p := request.Attacker.AsPlayer()
				if p == nil ||
					wornID(p, game.RingSlot) != brimstoneRingID191 ||
					p.GetCombat().Target() != request.Target {
					return
				}
				if brimstoneProcced191(p) {
					request.DefenceRoll = request.DefenceRoll * 90 / 100
				}
			})
	},
}

func brimstoneHasParts191(p *game.Player) bool {
	for _, part := range brimstoneParts191 {
		if p.Inventory().GetAmount(part.id) < 1 {
			return false
		}
	}
	return true
}

func combineBrimstone191(p *game.Player) {
	if !brimstoneHasParts191(p) {
		return
	}
	for _, part := range brimstoneParts191 {
		p.Inventory().DeleteNumber(part.id, 1)
	}
	p.Inventory().Adds(brimstoneRingID191, 1)
	p.Inventory().RefreshItems()
	startDialogue191(p, game.NewItemStatementDialogue(
		0, brimstoneRingID191,
		"You successfully combine the Hydra Heart, the Hydra Eye, and the Hydra Fang into the Brimstone Ring."))
}

func brimstoneProcced191(p *game.Player) bool {
	cycle := cycle190("BrimstoneRing")
	if previous, ok := brimstoneDecisions191.Load(p); ok {
		decision := previous.([2]int64)
		if decision[0] == cycle {
			return decision[1] == 1
		}
	}
	procced := randFloat191()*100 < 25
	value := int64(0)
	if procced {
		value = 1
		p.SendTypedMessage(105,
			"<col=ff0000>Your attack ignored 10% of your opponent's magic defence.</col>",
			"")
	}
	brimstoneDecisions191.Store(p, [2]int64{cycle, value})
	return procced
}

// --- EnchantedBolts ---------------------------------------------------

type bolt191 struct {
	effect          string
	names           []string
	spotanim        int
	sound           int
	chanceNPC       float64
	chancePlayer    float64
	ignoresAccuracy bool
}

var bolts191 = []bolt191{
	{"lucky-lightning", []string{"Opal bolts (e)", "Opal dragon bolts (e)"}, 749, 2918, 0.05, 0.05, true},
	{"earths-fury", []string{"Jade bolts (e)", "Jade dragon bolts (e)"}, 755, 2916, 0, 0.06, true},
	{"sea-curse", []string{"Pearl bolts (e)", "Pearl dragon bolts (e)"}, 750, 2920, 0.06, 0.06, true},
	{"down-to-earth", []string{"Topaz bolts (e)", "Topaz dragon bolts (e)"}, 757, 2914, 0, 0.04, true},
	{"clear-mind", []string{"Sapphire bolts (e)", "Sapphire dragon bolts (e)"}, 751, 2912, 0.25, 0.05, false},
	{"magical-poison", []string{"Emerald bolts (e)", "Emerald dragon bolts (e)"}, 752, 2919, 0.55, 0.54, false},
	{"blood-forfeit", []string{"Ruby bolts (e)", "Ruby dragon bolts (e)"}, 754, 2911, 0.06, 0.11, true},
	{"armour-piercing", []string{"Diamond bolts (e)", "Diamond dragon bolts (e)", "Diamond ascension bolts (e)"}, 758, 2913, 0.1, 0.05, true},
	{"dragons-breath", []string{"Dragonstone bolts (e)", "Dragonstone dragon bolts (e)"}, 756, 2915, 0.06, 0.06, false},
	{"life-leech", []string{"Onyx bolts (e)", "Onyx dragon bolts (e)", "Onyx ascension bolts (e)"}, 753, 2917, 0.11, 0.1, false},
}

type boltShot191 struct {
	player *game.Player
	target *game.Mobile
	pvp    bool
	zaryte bool
	damage int
}

var boltLanding191 sync.Map // *game.PendingHit -> *boltShot191 + effect

type boltLandingEntry191 struct {
	bolt *bolt191
	shot *boltShot191
}

var EnchantedBoltsPlugin = plugins.Plugin{
	Name:        "EnchantedBolts",
	Description: "Enchanted crossbow bolt effects: gem proc chances, graphics, sounds, poison, drains and leech, plus a ::boltproc testing command.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("EnchantedBolts", api)
		api.OnCombatHitDamage(rollBolt191)
		api.OnCombatHitResolved(landBolt191)
		api.RegisterCommand("boltproc",
			func(event *game.CommandEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Player.SetAttribute(
					"enchanted-bolts:force-proc", true)
				event.Player.SendMessage(
					"Your next enchanted bolt will activate its effect.")
				return true
			}, game.RightsDeveloper,
			"Force the next enchanted bolt effect")
	},
}

func boltFor191(p *game.Player) *bolt191 {
	ammo := p.GetCombat().Ammunition()
	if ammo == nil || ammo.ItemID <= 0 {
		return nil
	}
	name := itemName189(p, ammo.ItemID)
	for i := range bolts191 {
		for _, boltName := range bolts191[i].names {
			if name == boltName {
				return &bolts191[i]
			}
		}
	}
	return nil
}

func boltProcs191(bolt *bolt191, shot *boltShot191,
	accurate bool) bool {
	p := shot.player
	if p.GetAttribute("enchanted-bolts:force-proc") == true {
		p.SetAttribute("enchanted-bolts:force-proc", false)
		return true
	}
	traits := game.ActiveTraitsFor(game.PlayerCombatant(p))
	if traits != nil && traits.GuaranteedEnchantedBoltEffect &&
		accurate {
		return true
	}
	if !bolt.ignoresAccuracy && !accurate {
		return false
	}
	chance := bolt.chanceNPC
	if shot.pvp {
		chance = bolt.chancePlayer
	}
	if chance <= 0 {
		return false
	}
	if diaryComplete189("EnchantedBolts", p, "kandarin", "hard") {
		chance *= 1.1
	}
	if traits != nil && traits.EnchantedBoltEffectChanceMultiplier != nil &&
		*traits.EnchantedBoltEffectChanceMultiplier > 0 {
		chance *= *traits.EnchantedBoltEffectChanceMultiplier
	}
	request := map[string]any{
		"player": p, "target": shot.target,
		"effect": bolt.effect, "chance": chance,
	}
	instance.emit("EnchantedBolts", "combat:bolt-effect-chance", request)
	if value, ok := request["chance"].(float64); ok &&
		!math.IsNaN(value) && !math.IsInf(value, 0) {
		chance = value
	}
	ammoID := -1
	if ammo := p.GetCombat().Ammunition(); ammo != nil {
		ammoID = ammo.ItemID
	}
	proc := map[string]any{
		"player": p, "target": shot.target,
		"itemId": ammoID, "chance": chance,
	}
	instance.emit("EnchantedBolts", "combat:bolt-proc-chance", proc)
	if value, ok := proc["chance"].(float64); ok {
		chance = value
	}
	return randFloat191() < chance
}

func rollBolt191(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil ||
		event.CombatType != plugins.CombatTypeRanged {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	bolt := boltFor191(p)
	if bolt == nil {
		return
	}
	hit, _ := event.Hit.(*game.PendingHit)
	damage, _ := event.Damage.(*game.HitDamage)
	if hit == nil || damage == nil {
		return
	}
	shot := &boltShot191{
		player: p, target: event.Target,
		pvp:    event.Target.AsPlayer() != nil,
		zaryte: wornID(p, game.WeaponSlot) == 26374,
	}
	if !boltProcs191(bolt, shot, event.Accurate) ||
		boltBlocked191(bolt, shot) {
		return
	}
	if !boltShoot191(bolt, shot, event, damage) {
		return
	}
	shot.damage = damage.Damage()
	event.Target.PerformGraphic(bolt.spotanim, 0, hit.Delay())
	game.SendSoundEffect(p, bolt.sound, 1, hit.Delay(), 255)
	if boltHasLand191(bolt.effect) {
		boltLanding191.Store(hit,
			&boltLandingEntry191{bolt: bolt, shot: shot})
	}
}

func boltHasLand191(effect string) bool {
	switch effect {
	case "earths-fury", "down-to-earth", "clear-mind",
		"magical-poison", "blood-forfeit", "life-leech":
		return true
	}
	return false
}

func npcAttribute191(target *game.Mobile, attribute string) bool {
	npc := target.AsNPC()
	if npc == nil {
		return false
	}
	def, ok := npc.Definition().(interface {
		HasAttribute(string) bool
	})
	return ok && def.HasAttribute(attribute)
}

func suppliedRunes191(p *game.Player) []int {
	request := map[string]any{"player": p, "runes": []int{}}
	instance.emit("EnchantedBolts", "elemental-staves:runes", request)
	runes, _ := request["runes"].([]int)
	return runes
}

func boltBlocked191(bolt *bolt191, shot *boltShot191) bool {
	target := shot.target
	switch bolt.effect {
	case "earths-fury":
		if !shot.pvp ||
			game.PrayerActive(target, game.PrayerProtectFromMagic) {
			return true
		}
		agility := target.AsPlayer().Skills().
			CurrentLevel(game.SkillAgility)
		dodge := -16 + float64(agility-1)*126/98
		return randFloat191()*100 < dodge
	case "sea-curse":
		if shot.pvp {
			for _, runeID := range suppliedRunes191(target.AsPlayer()) {
				if runeID == 555 { // water rune
					return true
				}
			}
		}
	case "down-to-earth":
		return !shot.pvp
	case "dragons-breath":
		if shot.pvp {
			return protectedDragonfire191(target.AsPlayer())
		}
		return npcAttribute191(target, "fiery") ||
			npcAttribute191(target, "dragon")
	case "life-leech":
		return npcAttribute191(target, "undead")
	}
	return false
}

func protectedDragonfire191(p *game.Player) bool {
	if p == nil {
		return false
	}
	if game.PrayerActive(&p.Mobile, game.PrayerProtectFromMagic) {
		return true
	}
	// Dragon protection gear by name (shield slot).
	name := strings.ToLower(itemName189(p, wornID(p, game.ShieldSlot)))
	return strings.Contains(name, "dragonfire") ||
		strings.Contains(name, "anti-dragon") ||
		strings.Contains(name, "dragonfire ward")
}

func boltShoot191(bolt *bolt191, shot *boltShot191,
	event *plugins.CombatHitDamageEvent,
	damage *game.HitDamage) bool {
	p := shot.player
	ranged := p.Skills().CurrentLevel(game.SkillRanged)
	add := func(bonus int) {
		damage.SetDamage(damage.Damage() + bonus)
		event.Accurate = true
	}
	switch bolt.effect {
	case "lucky-lightning":
		divisor := 10
		if shot.zaryte {
			divisor = 9
		}
		add(ranged / divisor)
	case "sea-curse":
		fiery := false
		if shot.pvp {
			target := shot.target.AsPlayer()
			fiery = wornID(target, game.CapeSlot) == 6570
			if !fiery {
				for _, runeID := range suppliedRunes191(target) {
					if runeID == 554 {
						fiery = true
					}
				}
			}
		} else {
			fiery = npcAttribute191(shot.target, "fiery")
		}
		divisor := 20
		if fiery {
			divisor = 15
		}
		if shot.zaryte {
			divisor -= 2
		}
		add(ranged / divisor)
	case "blood-forfeit":
		hp := p.Skills().CurrentLevel(game.SkillHitpoints)
		if hp/10 < 1 {
			return false
		}
		percent, capDamage := 20, 100
		if shot.zaryte {
			percent, capDamage = 22, 110
		}
		forfeit := mobileHitpoints191(shot.target) * percent / 100
		damage.SetDamage(min(capDamage, forfeit))
		event.Accurate = true
	case "armour-piercing":
		percent := 115
		if shot.zaryte {
			percent = 126
		}
		rerollBolt191(shot, event, damage, percent)
	case "dragons-breath":
		percent := 20
		if shot.zaryte {
			percent = 22
		}
		add(ranged * percent / 100)
	case "life-leech":
		percent := 120
		if shot.zaryte {
			percent = 132
		}
		rerollBolt191(shot, event, damage, percent)
	}
	return true
}

func rerollBolt191(shot *boltShot191,
	event *plugins.CombatHitDamageEvent,
	damage *game.HitDamage, percent int) {
	maxHit := game.SourceMaxHit(game.PlayerCombatant(shot.player),
		game.CombatTypeRanged)
	if game.Hooks.ModifyRangedMaxHit != nil {
		if modified := game.Hooks.ModifyRangedMaxHit(
			&shot.player.Mobile, shot.target, maxHit); modified != nil {
			maxHit = *modified
		}
	}
	effectMax := maxHit * percent / 100
	rolled := 0
	if effectMax > 0 {
		rolled = int(randFloat191() * float64(effectMax+1))
		if rolled > effectMax {
			rolled = effectMax
		}
	}
	damage.SetDamage(rolled)
	event.Accurate = true
}

func landBolt191(event *plugins.CombatHitResolvedEvent) {
	if event == nil {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil {
		return
	}
	value, ok := boltLanding191.LoadAndDelete(hit)
	if !ok || !hit.HandleAfterHitEffects() {
		return
	}
	entry := value.(*boltLandingEntry191)
	bolt, shot := entry.bolt, entry.shot
	p, target := shot.player, shot.target
	switch bolt.effect {
	case "earths-fury":
		game.StunTicks(target, 8, false, false)
	case "down-to-earth":
		if targetPlayer := target.AsPlayer(); targetPlayer != nil {
			targetPlayer.Skills().DecreaseCurrentLevel(
				int(game.SkillMagic), 1, 0)
		}
	case "clear-mind":
		if !shot.pvp {
			npc := target.AsNPC()
			instance.emit("EnchantedBolts", "combat:clear-mind",
				map[string]any{"player": p, "npc": npc})
			restorePrayer191(p, npcBaseRanged191(npc)/10/8)
			return
		}
		targetPlayer := target.AsPlayer()
		drain := min(p.Skills().CurrentLevel(game.SkillRanged)/20,
			max(0, mobileHitpoints191(target)-shot.damage))
		targetPlayer.Skills().DecreaseCurrentLevel(
			int(game.SkillPrayer), drain, 0)
		restorePrayer191(p, drain/2)
	case "magical-poison":
		severity := 25
		if shot.zaryte {
			severity = 27
		}
		game.PoisonEntity(target, severity, 1)
	case "blood-forfeit":
		cost := p.Skills().CurrentLevel(game.SkillHitpoints) / 10
		if cost > 0 {
			addPendingDamage191(p, cost)
		}
	case "life-leech":
		heal191(p, shot.damage/4)
	}
}

func npcBaseRanged191(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	if def, ok := npc.Definition().(interface {
		BaseAttack(game.CombatType) int
	}); ok {
		return def.BaseAttack(game.CombatTypeRanged)
	}
	return 0
}

func restorePrayer191(p *game.Player, amount int) {
	current := p.Skills().CurrentLevel(game.SkillPrayer)
	maxPrayer := p.Skills().MaxLevel(game.SkillPrayer)
	if amount > 0 && current < maxPrayer {
		p.Skills().SetCurrentLevels(game.SkillPrayer,
			min(maxPrayer, current+amount))
	}
}

func heal191(p *game.Player, amount int) {
	if amount <= 0 {
		return
	}
	current := p.Skills().CurrentLevel(game.SkillHitpoints)
	maxHP := p.Skills().MaxLevel(game.SkillHitpoints)
	if current < maxHP {
		p.Skills().SetCurrentLevels(game.SkillHitpoints,
			min(maxHP, current+amount))
	}
}
