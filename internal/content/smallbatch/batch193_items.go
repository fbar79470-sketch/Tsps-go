package smallbatch

// Phase 193 items and charge weapons: TonalzticsOfRalos,
// PharaohsSceptre, WebweaverBow, TumekensShadow,
// RevenantWeapons, Obligator, LithicSceptre, EyeOfAyak,
// RingOfElements, DragonfireShield, AccursedSceptre,
// Trident. See batch193.go header for named gaps. Powered
// staves reuse the Phase 192 poweredMethod192; ether
// weapons share the activation-deposit shape (1,000 ether
// deposit, 16,000 charges) with the deposit tracked in
// item meta so uncharge/dismantle only refund paid ether.
//
// Named gaps: Tonalztics' second hit and Obligator's
// Thrust reach are approximated by max-hit scaling (no
// multi-hit melee seam for these); Tumeken's bonus
// tripling reads the magic-damage permille only (accuracy
// tripling has no seam); Lithic Shatter stacks are
// tracked and spent on the built-in spell's max hit, the
// Explosive Shatter special itself is not registered;
// DragonfireShield absorb listens on dragonfire:breath
// asks and its blast is the Activate/Operate action, not
// a special-attack bar entry; Pharaoh recharge artefacts
// resolve through cache gamevals (cache-less refuses).

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	etherID193       = 21820
	soulRune193      = 566
	chaosRune193     = 562
	deathRune193     = 560
	fireRune193      = 554
	earthRune193     = 557
	bodyRune193      = 559
	natureRune193    = 561
	aetherRune193    = 30843
	activation193    = 1000
	etherMax193      = 16000
	dismantleEther19 = 7500
)

func magicLevel193(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 1
	}
	return p.Skills().CurrentLevel(game.SkillMagic)
}

func inWilderness193(p *game.Player) bool {
	return p != nil && wildernessLevel191(p) > 0
}

// spendOnAttack193 spends one worn charge per attack of
// the given type (ranged/melee ether weapons).
func spendOnAttack193(weapon chargeWeapon192, combatType game.CombatType) func(any) {
	return func(payload any) {
		event, ok := payload.(*game.CombatAttackEvent)
		if !ok || event == nil || event.Attacker == nil ||
			event.Method == nil || event.Method.Type() != combatType {
			return
		}
		if p := event.Attacker.AsPlayer(); p != nil &&
			weapon.isWeapon(wornID(p, game.WeaponSlot)) {
			weapon.spendWornCharge(p)
		}
	}
}

// etherWeapon193 wraps chargeWeapon192 with the 1,000
// ether activation deposit: charging an unactivated
// weapon pays the deposit first; uncharge refunds it.
type etherWeapon193 struct {
	chargeWeapon192
	depositMeta string
	paidMeta    string
	label       string
}

func (w etherWeapon193) activated(item game.Item) bool {
	paid, _ := metaInt188(item, w.paidMeta)
	return paid > 0 || w.charges(item) > 0
}

func (w etherWeapon193) chargeEther(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if !w.isWeapon(item.ID()) {
		return
	}
	ether := p.Inventory().GetAmount(etherID193)
	deposit := 0
	if !w.activated(item) {
		deposit = activation193
	}
	if ether < deposit {
		p.SendMessage(fmt.Sprintf(
			"You need %s revenant ether to activate the weapon.",
			comma189(activation193)))
		return
	}
	most := ether - deposit
	if room := w.max - w.charges(item); most > room {
		most = room
	}
	if most < 0 {
		most = 0
	}
	if deposit == 0 && most <= 0 {
		p.SendMessage(fmt.Sprintf("Your %s cannot hold any more ether.", w.label))
		return
	}
	enteredAmount188(p, fmt.Sprintf(
		"How many ether would you like to add? (0 - %s)", comma189(most)),
		func(amount int) {
			current := p.Inventory().ItemAt(slot)
			if !w.isWeapon(current.ID()) {
				return
			}
			ether := p.Inventory().GetAmount(etherID193)
			deposit := 0
			if !w.activated(current) {
				deposit = activation193
			}
			added := amount
			if added > ether-deposit {
				added = ether - deposit
			}
			if room := w.max - w.charges(current); added > room {
				added = room
			}
			if added < 0 {
				added = 0
			}
			if ether < deposit || (deposit == 0 && added <= 0) {
				return
			}
			p.Inventory().DeleteNumber(etherID193, deposit+added)
			if deposit > 0 {
				updated := p.Inventory().ItemAt(slot)
				setMetaInt188(&updated, w.paidMeta, 1)
				p.Inventory().SetItem(slot, updated)
				p.SendMessage(fmt.Sprintf(
					"You use %s ether to activate the weapon.",
					comma189(activation193)))
			}
			w.setSlotCharges(p, slot, false, w.charges(current)+added)
			if added > 0 {
				p.SendMessage(fmt.Sprintf(
					"You add %s revenant ether to your weapon, giving it a total of %s charges.",
					comma189(added), comma189(w.charges(p.Inventory().ItemAt(slot)))))
			}
			p.Inventory().RefreshItems()
		})
}

func (w etherWeapon193) unchargeEther(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	count := w.charges(item)
	paid, _ := metaInt188(item, w.paidMeta)
	refund := count
	if paid > 0 {
		refund += activation193
	}
	if refund <= 0 {
		p.SendMessage(fmt.Sprintf("Your %s has no charges to remove.", w.label))
		return
	}
	if p.Inventory().GetAddableAmount(game.NewItem(etherID193, refund)) < refund {
		p.SendMessage("You don't have enough inventory space to uncharge it.")
		return
	}
	w.setSlotCharges(p, slot, false, 0)
	updated := p.Inventory().ItemAt(slot)
	updated.SetMetaValue(w.paidMeta, nil)
	p.Inventory().SetItem(slot, updated)
	p.Inventory().Adds(etherID193, refund)
	p.Inventory().RefreshItems()
	p.SendMessage(fmt.Sprintf("You uncharge your %s, regaining %s revenant ether.",
		w.label, comma189(refund)))
}

func (w etherWeapon193) dismantle(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if w.charges(item) > 0 {
		p.SendMessage("You must uncharge it before dismantling it.")
		return
	}
	paid, _ := metaInt188(item, w.paidMeta)
	if paid <= 0 {
		p.SendMessage("This weapon was never activated, so it cannot be dismantled for ether.")
		return
	}
	confirmCraft192(p, fmt.Sprintf(
		"Dismantle your %s for %s revenant ether?", w.label,
		comma189(dismantleEther19)), func() {
		current := p.Inventory().ItemAt(slot)
		if !w.isWeapon(current.ID()) || w.charges(current) > 0 {
			return
		}
		p.Inventory().SetItem(slot, game.NewItem(-1, 0))
		p.Inventory().Adds(etherID193, dismantleEther19)
		p.Inventory().RefreshItems()
		p.SendMessage(fmt.Sprintf("You dismantle your %s for %s revenant ether.",
			w.label, comma189(dismantleEther19)))
	})
}

func (w etherWeapon193) registerEther(api *plugins.Api, names []string) {
	for _, name := range names {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Player.SendMessage(fmt.Sprintf(
					"Your %s has %s charges left powering it.", w.label,
					comma189(w.charges(event.Player.Inventory().ItemAt(event.Slot)))))
				return true
			},
			"Charge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				w.chargeEther(event.Player, event.Slot)
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				w.unchargeEther(event.Player, event.Slot)
				return true
			},
			"Dismantle": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				w.dismantle(event.Player, event.Slot)
				return true
			},
		}, nil)
		api.OnItemOnItemNamed("Revenant ether", name,
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				slot := event.UsedWithItemSlot
				if w.isWeapon(event.UsedItemID) {
					slot = event.UsedItemSlot
				}
				w.chargeEther(event.Player, slot)
				return true
			}, nil)
	}
	api.OnCustomEvent("item:fill-charges", w.fillCharges)
}

// --- TonalzticsOfRalos ----------------------------------------------------

var tonalztics193 = chargeWeapon192{
	plugin: "TonalzticsOfRalos", display: "Tonalztics of Ralos",
	meta: "tonalztics-of-ralos:charges", max: 20000,
	pairs:  map[int]int{28922: 28919},
	fuel:   []chargeFuel192{{28924, 1, "sunfire splinters"}},
	ranOut: "Your Tonalztics of Ralos has run out of charges.",
}

var tonalzticsOnce193 sync.Once

var TonalzticsOfRalosPlugin = plugins.Plugin{
	Name:        "TonalzticsOfRalos",
	Description: "Adds Tonalztics of Ralos, a thrown weapon charged with Sunfire splinters, one charge per throw, with Check, Charge and Uncharge.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TonalzticsOfRalos", api)
		tonalztics193.registerActions(api, []string{"Tonalztics of Ralos"}, true)
		api.OnCustomEvent("combat:attack-started",
			spendOnAttack193(tonalztics193, game.CombatTypeRanged))
		tonalzticsOnce193.Do(func() {
			// Charged throws hit up to 75% harder in total
			// (the second hit); approximated as max-hit
			// scaling, named in the file header.
			game.RegisterRangedHitModifier(func(attacker *game.Mobile, maxHit int) int {
				p := attacker.AsPlayer()
				if p != nil && tonalztics193.wornCharged(p) {
					return maxHit * 175 / 100
				}
				return maxHit
			})
		})
	},
}

// --- PharaohsSceptre ------------------------------------------------------

const (
	pharaohChargesAttr193 = "pharaohs-sceptre:charges"
	pharaohLastAttr193    = "pharaohs-sceptre:last"
	pharaohNecroAttr193   = "pharaohs-sceptre:necropolis"
)

var pharaohDestinations193 = []struct {
	name  string
	tile  game.Location
	necro bool
}{
	{"Jalsavrah", game.Location{X: 1935, Y: 4429, Z: 3}, false},
	{"Jaleustrophos", game.Location{X: 3341, Y: 2827, Z: 0}, false},
	{"Jaldraocht", game.Location{X: 3232, Y: 2896, Z: 0}, false},
	{"Jaltevas", game.Location{X: 3314, Y: 2720, Z: 0}, true},
}

func pharaohCapacity193(p *game.Player) int {
	for _, tier := range []struct {
		name string
		cap  int
	}{{"elite", 100}, {"hard", 50}, {"medium", 25}, {"easy", 10}} {
		req := map[string]any{"player": p, "diary": "desert",
			"tier": tier.name, "complete": false}
		instance.emit("PharaohsSceptre", "diary:is-complete", req)
		if complete, _ := req["complete"].(bool); complete {
			return tier.cap
		}
	}
	return 3
}

func pharaohCharges193(p *game.Player) int {
	if value := p.GetAttribute(pharaohChargesAttr193); value != nil {
		return attrNumber(value)
	}
	// A sceptre found in Pyramid Plunder starts charged.
	for _, item := range p.Inventory().Items() {
		if item.ID() == 9050 {
			return 3
		}
	}
	return 0
}

func pharaohTeleport193(p *game.Player, slot int, index int) {
	dest := pharaohDestinations193[index]
	if dest.necro {
		if attuned, _ := p.GetAttribute(pharaohNecroAttr193).(bool); !attuned {
			p.SendMessage("You must commune with the obelisk in the Necropolis before you can teleport there.")
			return
		}
	}
	charges := pharaohCharges193(p)
	if charges <= 0 {
		p.SendMessage("Your sceptre has no charges left. The guardian mummy in Jalsavrah can recharge it.")
		return
	}
	if !game.CheckTeleportReqs(p, dest.tile, 30, "") {
		return
	}
	p.SetAttribute(pharaohChargesAttr193, charges-1)
	p.SetAttribute(pharaohLastAttr193, index)
	if charges-1 <= 0 {
		item := p.Inventory().ItemAt(slot)
		if item.ID() == 9044 || item.ID() == 9050 {
			item.SetID(26945)
			p.Inventory().SetItem(slot, item)
			p.Inventory().RefreshItems()
		}
		p.SendMessage("Your sceptre has run out of charges.")
	}
	schedule193("PharaohsSceptre", 3, func() { p.SetLocation(dest.tile) })
}

var PharaohsSceptrePlugin = plugins.Plugin{
	Name:        "PharaohsSceptre",
	Description: "Adds the Pharaoh's sceptre: teleports to the great pyramids, charges, Desert Diary capacity and recharging at the guardian mummy.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PharaohsSceptre", api)
		api.PersistAttribute(pharaohChargesAttr193, 0)
		api.PersistAttribute(pharaohLastAttr193, 0)
		api.PersistAttribute(pharaohNecroAttr193, false)
		actions := map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				charges := pharaohCharges193(event.Player)
				if charges <= 0 {
					event.Player.SendMessage("Your sceptre has no charges left.")
				} else {
					event.Player.SendMessage(fmt.Sprintf(
						"Your sceptre has %d charge%s left.", charges, plural193(charges)))
				}
				return true
			},
			"Teleport": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p, slot := event.Player, event.Slot
				pairs := []any{}
				for index, dest := range pharaohDestinations193 {
					index := index
					pairs = append(pairs, dest.name, func() {
						pharaohTeleport193(p, slot, index)
					})
				}
				api.SendMultiChatboxPrompt(p,
					"Where would you like to teleport to?", pairs...)
				return true
			},
			"Last-Teleport": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				index := attrInt188(event.Player, pharaohLastAttr193)
				if index < 0 || index >= len(pharaohDestinations193) {
					index = 0
				}
				pharaohTeleport193(event.Player, event.Slot, index)
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				charges := pharaohCharges193(p)
				if charges <= 0 {
					p.SendMessage("Your sceptre has no charges left.")
					return true
				}
				slot := event.Slot
				confirmCraft192(p, fmt.Sprintf(
					"Uncharge the sceptre? Its %d charge%s will be lost.",
					charges, plural193(charges)), func() {
					p.SetAttribute(pharaohChargesAttr193, 0)
					item := p.Inventory().ItemAt(slot)
					item.SetID(26945)
					p.Inventory().SetItem(slot, item)
					p.Inventory().RefreshItems()
					p.SendMessage("You remove the charges from your sceptre.")
				})
				return true
			},
		}
		for index, dest := range pharaohDestinations193 {
			index := index
			actions[dest.name] = func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				pharaohTeleport193(event.Player, event.Slot, index)
				return true
			}
		}
		api.OnItemActionNamed("Pharaoh's sceptre", actions, nil)
		api.OnObjectInteractionNamed("Obelisk",
			map[string]plugins.ObjectInteractionHandler{
				"Commune": func(event *plugins.ObjectInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					if cacheDefs != nil {
						if id, ok, err := cacheDefs.GetLocId("necropolis_obelisk"); err == nil && ok && event.ObjectID != id {
							return false
						}
					}
					event.Player.SetAttribute(pharaohNecroAttr193, true)
					event.Player.SendMessage("The obelisk attunes itself to your sceptre.")
					instance.emit("PharaohsSceptre", "pharaohs-sceptre:communed",
						map[string]any{"player": event.Player})
					return true
				},
			})
		// Recharge at the guardian mummy: artefacts of one
		// material (gold 6, stone 12, pottery 24) for a full
		// recharge, resolved through cache gamevals.
		api.OnNpcInteraction("Guardian mummy",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					if pharaohCharges193(p) >= pharaohCapacity193(p) {
						dialogueBox188(p, game.NewNpcDialogue(0, event.NpcID,
							"Your sceptre is already fully charged.").WithSpeakerName("Guardian mummy"))
						return true
					}
					dialogueBox188(p, game.NewNpcDialogue(0, event.NpcID,
						"I can recharge your sceptre for artefacts of a single material: 6 gold, 12 stone, or 24 pottery.").WithSpeakerName("Guardian mummy"))
					api.SendMultiChatboxPrompt(p, "Select an Option",
						"I want to charge my sceptre.", func() {
							pharaohRecharge193(p)
						},
						"Never mind.", func() {})
					return true
				},
			})
	},
}

func pharaohRecharge193(p *game.Player) {
	if cacheDefs == nil {
		p.SendMessage("The guardian mummy cannot recharge your sceptre right now.")
		return
	}
	materials := []struct {
		name string
		cost int
		keys []string
	}{
		{"gold", 6, []string{"golden_scarab", "golden_statuette", "golden_seal", "golden_ornament", "golden_goblet", "golden_figure"}},
		{"stone", 12, []string{"stone_scarab", "stone_statuette", "stone_seal", "stone_ornament", "stone_goblet", "stone_figure"}},
		{"pottery", 24, []string{"pottery_scarab", "pottery_statuette", "pottery_seal", "pottery_ornament", "pottery_goblet", "pottery_figure"}},
	}
	for _, material := range materials {
		ids := []int{}
		for _, key := range material.keys {
			if id := cacheObj193(key); id > 0 {
				ids = append(ids, id)
			}
			if id := cacheObj193("cert_" + key); id > 0 {
				ids = append(ids, id)
			}
		}
		if amountOf193(p, ids) >= material.cost {
			takeOf193(p, ids, material.cost)
			p.SetAttribute(pharaohChargesAttr193, pharaohCapacity193(p))
			for slot, item := range p.Inventory().Items() {
				if item.ID() == 26945 {
					item.SetID(9044)
					p.Inventory().SetItem(slot, item)
					break
				}
			}
			p.Inventory().RefreshItems()
			p.SendMessage(fmt.Sprintf("Your sceptre now has %d charges.",
				pharaohCapacity193(p)))
			return
		}
	}
	p.SendMessage("You need artefacts of a single material: 6 gold, 12 stone, or 24 pottery.")
}

// --- WebweaverBow ---------------------------------------------------------

var webweaver193 = etherWeapon193{
	chargeWeapon192: chargeWeapon192{
		plugin: "WebweaverBow", display: "webweaver bow",
		meta: "webweaver-bow:charges", max: etherMax193,
		pairs:  map[int]int{27655: 27652},
		fuel:   []chargeFuel192{{etherID193, 1, "revenant ether"}},
		ranOut: "Your webweaver bow has run out of charges.",
	},
	paidMeta: "webweaver-bow:activated", label: "bow",
}

var webweaverOnce193 sync.Once

var WebweaverBowPlugin = plugins.Plugin{
	Name:        "WebweaverBow",
	Description: "Adds the webweaver bow: activation and charging with revenant ether, Uncharge and Dismantle, and its damage bonus including an imbued Slayer helmet bonus.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("WebweaverBow", api)
		webweaver193.registerEther(api, []string{"Webweaver bow"})
		api.OnCustomEvent("combat:attack-started",
			spendOnAttack193(webweaver193.chargeWeapon192, game.CombatTypeRanged))
		webweaverOnce193.Do(func() {
			// +100% accuracy/damage vs NPCs in the
			// Wilderness while charged (Wiki), approximated
			// on the max-hit/roll modifiers.
			game.RegisterRangedHitModifier(func(attacker *game.Mobile, maxHit int) int {
				p := attacker.AsPlayer()
				if p != nil && webweaver193.wornCharged(p) && inWilderness193(p) {
					return maxHit * 2
				}
				return maxHit
			})
			game.RegisterRangedAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				p := attacker.AsPlayer()
				if p != nil && webweaver193.wornCharged(p) && inWilderness193(p) {
					return roll * 2
				}
				return roll
			})
		})
	},
}

// --- TumekensShadow -------------------------------------------------------

var tumekens193 = chargeWeapon192{
	plugin: "TumekensShadow", display: "Tumeken's shadow",
	meta: "tumekens-shadow-charges", max: 20000,
	pairs: map[int]int{27275: 27277, 28547: 28549},
	fuel: []chargeFuel192{
		{soulRune193, 2, "soul runes"},
		{chaosRune193, 5, "chaos runes"},
	},
	ranOut: "Your Tumeken's shadow has run out of charges.",
}

var tumekensOnce193 sync.Once
var tumekensMethodOnce193 sync.Once

func tumekensMultiplier193(p *game.Player) int {
	req := map[string]any{"player": p, "inTombs": false}
	instance.emit("TumekensShadow", "toa:in-tombs", req)
	if in, _ := req["inTombs"].(bool); in {
		return 4
	}
	return 3
}

var TumekensShadowPlugin = plugins.Plugin{
	Name:        "TumekensShadow",
	Description: "Adds Tumeken's shadow as a built-in-spell powered staff that triples magic bonuses, quadruples them in the Tombs of Amascut, and cannot be used on players.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TumekensShadow", api)
		tumekens193.registerActions(api, []string{"Tumeken's shadow"}, true)
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       tumekens193,
			spellFor: func(p *game.Player) *poweredSpell192 {
				return &poweredSpell192{id: 0, speed: 5,
					maxHit: magicLevel193(p)/3 + 1}
			},
			speed:     5,
			noCharges: "Tumeken's shadow has no charges! You need to charge it with soul runes and chaos runes.",
		}
		registerPowered192(&tumekensMethodOnce193, method)
		tumekensOnce193.Do(func() {
			game.RegisterMagicDamageBonusModifier(func(mobile *game.Mobile, permille int) int {
				p := mobile.AsPlayer()
				if p == nil || !tumekens193.isWeapon(wornID(p, game.WeaponSlot)) {
					return permille
				}
				scaled := permille * tumekensMultiplier193(p)
				if scaled > 1000 {
					scaled = 1000
				}
				return scaled
			})
		})
	},
}

// --- RevenantWeapons ------------------------------------------------------

var revenant193 = etherWeapon193{
	chargeWeapon192: chargeWeapon192{
		plugin: "RevenantWeapons", display: "revenant weapon",
		meta: "revenant-weapon:charges", max: etherMax193,
		pairs: map[int]int{22545: 22542, 27660: 27657, 22550: 22547},
		fuel:  []chargeFuel192{{etherID193, 1, "revenant ether"}},
	},
	paidMeta: "revenant-weapon:activated", label: "weapon",
}

var revenantOnce193 sync.Once

var RevenantWeaponsPlugin = plugins.Plugin{
	Name:        "RevenantWeapons",
	Description: "Adds Viggora's chainmace, the Ursine chainmace and Craw's bow: revenant ether charging, Wilderness damage bonus, uncharging and dismantling.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RevenantWeapons", api)
		revenant193.registerEther(api, []string{
			"Viggora's chainmace", "Ursine chainmace", "Craw's bow"})
		api.OnCustomEvent("combat:attack-started", func(payload any) {
			event, ok := payload.(*game.CombatAttackEvent)
			if !ok || event == nil || event.Attacker == nil {
				return
			}
			if p := event.Attacker.AsPlayer(); p != nil &&
				revenant193.isWeapon(wornID(p, game.WeaponSlot)) {
				revenant193.spendWornCharge(p)
			}
		})
		revenantOnce193.Do(func() {
			// +50% accuracy/damage vs NPCs in the
			// Wilderness while charged (Wiki).
			scale := func(attacker *game.Mobile, value int) int {
				p := attacker.AsPlayer()
				if p != nil && revenant193.wornCharged(p) && inWilderness193(p) {
					return value * 3 / 2
				}
				return value
			}
			game.RegisterMeleeHitModifier(scale)
			game.RegisterRangedHitModifier(scale)
			game.RegisterMeleeAccuracyModifier(scale)
			game.RegisterRangedAccuracyModifier(scale)
		})
	},
}

// --- Obligator ------------------------------------------------------------

var obligator193 = chargeWeapon192{
	plugin: "Obligator", display: "Obligator",
	meta: "obligator-charges", max: 20000,
	pairs:  map[int]int{34715: 34717},
	ranOut: "Your Obligator has run out of charges.",
}

var ObligatorPlugin = plugins.Plugin{
	Name:        "Obligator",
	Description: "Adds the Obligator chain mace's multi-roll Thrust with reach behind the target and single-target Smash, plus charging with shards and runes.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Obligator", api)
		charge := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p, slot := event.Player, event.Slot
			item := p.Inventory().ItemAt(slot)
			room := (obligator193.max - obligator193.charges(item)) / 30
			batches := room
			for _, fuel := range []struct{ id, per int }{
				{34669, 1}, {natureRune193, 60}, {deathRune193, 60},
			} {
				if byFuel := p.Inventory().GetAmount(fuel.id) / fuel.per; byFuel < batches {
					batches = byFuel
				}
			}
			if room <= 0 {
				p.SendMessage("Your Obligator cannot hold any more charges.")
				return true
			}
			if batches <= 0 {
				p.SendMessage("You need an ascension shard, 60 nature runes and 60 death runes for 30 charges.")
				return true
			}
			p.Inventory().DeleteNumber(34669, batches)
			p.Inventory().DeleteNumber(natureRune193, batches*60)
			p.Inventory().DeleteNumber(deathRune193, batches*60)
			obligator193.setSlotCharges(p, slot, false,
				obligator193.charges(item)+batches*30)
			p.SendMessage(fmt.Sprintf("You add %s charges to your Obligator.",
				comma189(batches*30)))
			return true
		}
		api.OnItemActionNamed("Obligator", map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Player.SendMessage(fmt.Sprintf(
					"Your Obligator has %s charges left.",
					comma189(obligator193.charges(
						event.Player.Inventory().ItemAt(event.Slot)))))
				return true
			},
			"Charge": charge,
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p, slot := event.Player, event.Slot
				count := obligator193.charges(p.Inventory().ItemAt(slot))
				batches := count / 30
				if batches <= 0 {
					p.SendMessage("Your Obligator has no charges to remove.")
					return true
				}
				obligator193.setSlotCharges(p, slot, false, count-batches*30)
				p.Inventory().Adds(34669, batches)
				p.Inventory().Adds(natureRune193, batches*60)
				p.Inventory().Adds(deathRune193, batches*60)
				p.Inventory().RefreshItems()
				p.SendMessage("You uncharge your Obligator.")
				return true
			},
		}, nil)
		for _, fuelName := range []string{"Ascension shards", "Nature rune", "Death rune"} {
			api.OnItemOnItemNamed(fuelName, "Obligator",
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					slot := event.UsedWithItemSlot
					if obligator193.isWeapon(event.UsedItemID) {
						slot = event.UsedItemSlot
					}
					return charge(&plugins.PluginItemActionEvent{
						Player: event.Player, Slot: slot})
				}, nil)
		}
		api.OnCustomEvent("combat:attack-started",
			spendOnAttack193(obligator193, game.CombatTypeMelee))
		api.OnCustomEvent("item:fill-charges", obligator193.fillCharges)
	},
}

// --- LithicSceptre --------------------------------------------------------

var lithic193 = chargeWeapon192{
	plugin: "LithicSceptre", display: "lithic sceptre",
	meta: "lithic-sceptre-charges", max: 10000,
	pairs: map[int]int{33255: 33257},
	fuel: []chargeFuel192{
		{bodyRune193, 1, "body runes"},
		{earthRune193, 3, "earth runes"},
	},
	ranOut: "<col=ff3045>Your lithic sceptre has run out of charges!</col>",
}

var lithicMethodOnce193 sync.Once

const lithicStacksAttr193 = "lithic-sceptre:stacks"

func lithicStacks193(p *game.Player) int {
	stacks := attrInt188(p, lithicStacksAttr193)
	if stacks < 0 {
		return 0
	}
	if stacks > 14 {
		return 14
	}
	return stacks
}

var LithicSceptrePlugin = plugins.Plugin{
	Name:        "LithicSceptre",
	Description: "The Lithic sceptre: its built-in spell, rune charges, Shatter stacks for Explosive Shatter.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LithicSceptre", api)
		api.PersistAttribute(lithicStacksAttr193, 0)
		lithic193.registerActions(api, []string{"Lithic sceptre"}, false)
		// Charge by using runes on it (chargeAll shape).
		for _, fuelName := range []string{"Body rune", "Earth rune"} {
			api.OnItemOnItemNamed(fuelName, "Lithic sceptre",
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					slot := event.UsedWithItemSlot
					if lithic193.isWeapon(event.UsedItemID) {
						slot = event.UsedItemSlot
					}
					lithic193.chargeAll(event.Player, slot)
					return true
				}, nil)
		}
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       lithic193,
			spellFor: func(p *game.Player) *poweredSpell192 {
				maxHit := magicLevel193(p)/3 - 10
				if maxHit < 10 {
					maxHit = 10
				}
				return &poweredSpell192{id: 0, speed: 4, maxHit: maxHit}
			},
			speed:     4,
			noCharges: "Your lithic sceptre has no charges! You need to charge it with body runes and earth runes.",
			onCast: func(p *game.Player) {
				if stacks := lithicStacks193(p); stacks < 14 {
					p.SetAttribute(lithicStacksAttr193, stacks+1)
				}
			},
		}
		registerPowered192(&lithicMethodOnce193, method)
		api.OnCustomEvent("lithic-sceptre:stacks", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				p, _ := req["player"].(*game.Player)
				req["stacks"] = lithicStacks193(p)
			}
		})
		api.OnCustomEvent("teleport:landed", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if p, _ := req["player"].(*game.Player); p != nil {
					p.SetAttribute(lithicStacksAttr193, 0)
				}
			}
		})
	},
}

// --- EyeOfAyak ------------------------------------------------------------

var eye193 = chargeWeapon192{
	plugin: "EyeOfAyak", display: "Eye of Ayak",
	meta: "eye-of-ayak-charges", max: 50000,
	pairs:  map[int]int{31113: 31115},
	ranOut: "The Eye of Ayak has run out of charges.",
}

var eyeMethodOnce193 sync.Once

func eyeMaterial193(item game.Item) string {
	raw, ok := item.GetMetaValue("eye-of-ayak:material")
	if !ok {
		return ""
	}
	var material string
	_ = json.Unmarshal(raw, &material)
	return material
}

var EyeOfAyakPlugin = plugins.Plugin{
	Name:        "EyeOfAyak",
	Description: "Eye of Ayak: powered staff charged with demon tears or runes, with Check, Uncharge and Dismantle, casting every 3 ticks.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("EyeOfAyak", api)
		chargeWith := func(p *game.Player, slot int, tears bool) {
			item := p.Inventory().ItemAt(slot)
			if !eye193.isWeapon(item.ID()) {
				return
			}
			material := "runes"
			if tears {
				material = "tears"
			}
			if current := eyeMaterial193(item); eye193.charges(item) > 0 && current != "" && current != material {
				p.SendMessage("The Eye of Ayak is already charged with " + current + ".")
				return
			}
			afford := eye193.max - eye193.charges(item)
			if tears {
				if byFuel := p.Inventory().GetAmount(31111); byFuel < afford {
					afford = byFuel
				}
			} else {
				if byFuel := p.Inventory().GetAmount(deathRune193) / 2; byFuel < afford {
					afford = byFuel
				}
				if byFuel := p.Inventory().GetAmount(chaosRune193); byFuel < afford {
					afford = byFuel
				}
			}
			if afford <= 0 {
				p.SendMessage("You need demon tears, or two death runes and a chaos rune, for each charge.")
				return
			}
			enteredAmount188(p, "How many charges do you wish to add?",
				func(amount int) {
					current := p.Inventory().ItemAt(slot)
					added := amount
					if added > afford {
						added = afford
					}
					if added <= 0 || !eye193.isWeapon(current.ID()) {
						return
					}
					if tears {
						p.Inventory().DeleteNumber(31111, added)
					} else {
						p.Inventory().DeleteNumber(deathRune193, added*2)
						p.Inventory().DeleteNumber(chaosRune193, added)
					}
					eye193.setSlotCharges(p, slot, false, eye193.charges(current)+added)
					updated := p.Inventory().ItemAt(slot)
					raw, _ := json.Marshal(material)
					updated.SetMetaValue("eye-of-ayak:material", raw)
					p.Inventory().SetItem(slot, updated)
					p.Inventory().RefreshItems()
					p.SendMessage(fmt.Sprintf(
						"You add %s charges to the Eye of Ayak.", comma189(added)))
				})
		}
		api.OnItemActionNamed("Eye of Ayak", map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Player.SendMessage(fmt.Sprintf(
					"The Eye of Ayak has %s charges remaining.",
					comma189(eye193.charges(event.Player.Inventory().ItemAt(event.Slot)))))
				return true
			},
			"Charge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				event.Player.SendMessage("Use demon tears or runes on it to charge it.")
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p, slot := event.Player, event.Slot
				item := p.Inventory().ItemAt(slot)
				count := eye193.charges(item)
				if count <= 0 {
					p.SendMessage("The Eye of Ayak has no charges to remove.")
					return true
				}
				material := eyeMaterial193(item)
				confirmCraft192(p, "Fully uncharge the Eye of Ayak?", func() {
					eye193.setSlotCharges(p, slot, false, 0)
					updated := p.Inventory().ItemAt(slot)
					updated.SetMetaValue("eye-of-ayak:material", nil)
					p.Inventory().SetItem(slot, updated)
					if material == "tears" {
						p.Inventory().Adds(31111, count)
					} else {
						p.Inventory().Adds(deathRune193, count*2)
						p.Inventory().Adds(chaosRune193, count)
					}
					p.Inventory().RefreshItems()
					p.SendMessage("You uncharge the Eye of Ayak.")
				})
				return true
			},
		}, nil)
		for _, row := range []struct {
			name  string
			tears bool
		}{{"Demon tear", true}, {"Death rune", false}, {"Chaos rune", false}} {
			row := row
			api.OnItemOnItemNamed(row.name, "Eye of Ayak",
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					slot := event.UsedWithItemSlot
					if eye193.isWeapon(event.UsedItemID) {
						slot = event.UsedItemSlot
					}
					chargeWith(event.Player, slot, row.tears)
					return true
				}, nil)
		}
		api.OnCustomEvent("item:fill-charges", eye193.fillCharges)
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       eye193,
			spellFor: func(p *game.Player) *poweredSpell192 {
				maxHit := magicLevel193(p)/3 - 6
				if maxHit < 0 {
					maxHit = 0
				}
				return &poweredSpell192{id: 0, speed: 3, maxHit: maxHit}
			},
			speed:     3,
			noCharges: "The Eye of Ayak has no charges! You need to charge it with demon tears or runes.",
		}
		registerPowered192(&eyeMethodOnce193, method)
	},
}

// --- RingOfElements -------------------------------------------------------

const ringElementsAttr193 = "ring-of-elements:charges"

var ringElementsDests193 = []struct {
	name string
	tile game.Location
}{
	{"Air Altar", game.Location{X: 2983, Y: 3292, Z: 0}},
	{"Water Altar", game.Location{X: 3185, Y: 3165, Z: 0}},
	{"Earth Altar", game.Location{X: 3306, Y: 3474, Z: 0}},
	{"Fire Altar", game.Location{X: 3313, Y: 3255, Z: 0}},
}

func ringElementsCharges193(p *game.Player) int {
	charges := attrInt188(p, ringElementsAttr193)
	if charges < 0 {
		return 0
	}
	if charges > 10000 {
		return 10000
	}
	return charges
}

func ringElementsSync193(p *game.Player) {
	charges := ringElementsCharges193(p)
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetVarbitId("ring_of_the_elements_charges"); err == nil && ok {
			game.SendVarbit(p, id, charges)
		}
	}
	target := 26815
	if charges > 0 {
		target = 26818
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() >= 26815 && item.ID() <= 26819 {
			item.SetID(target)
			p.Inventory().SetItem(slot, item)
		}
	}
	if p.Equipment() != nil {
		if item := p.Equipment().ItemAt(game.RingSlot); item.ID() >= 26815 && item.ID() <= 26819 {
			item.SetID(target)
			p.Equipment().SetItem(game.RingSlot, item)
		}
	}
	refresh188(p)
}

var RingOfElementsPlugin = plugins.Plugin{
	Name:        "RingOfElements",
	Description: "Charges the ring of the elements with runes and teleports beside the four elemental altars, one charge each, with a bank uncharge option.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfElements", api)
		api.PersistAttribute(ringElementsAttr193, 0)
		actions := map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				charges := ringElementsCharges193(event.Player)
				event.Player.SendMessage(fmt.Sprintf(
					"Your ring of the elements has %s charge%s remaining.",
					comma189(charges), plural193(charges)))
				return true
			},
			"Teleport": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				pairs := []any{}
				for _, dest := range ringElementsDests193 {
					dest := dest
					pairs = append(pairs, dest.name, func() {
						ringElementsTeleport193(p, dest.tile)
					})
				}
				api.SendMultiChatboxPrompt(p,
					"Where would you like to teleport to?", pairs...)
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				req := map[string]any{"player": p, "nearBank": false}
				instance.emit("RingOfElements", "league:near-bank", req)
				if near, _ := req["nearBank"].(bool); !near {
					charges := ringElementsCharges193(p)
					p.SendMessage(fmt.Sprintf(
						"Your ring of the elements has %s charge%s remaining.",
						comma189(charges), plural193(charges)))
					return true
				}
				charges := ringElementsCharges193(p)
				if charges <= 0 {
					p.SendMessage("Your ring of the elements has no charges remaining.")
					return true
				}
				confirmCraft192(p, "Uncharge the ring of the elements?", func() {
					p.SetAttribute(ringElementsAttr193, 0)
					ringElementsSync193(p)
					p.SendMessage("You uncharge your ring of the elements.")
				})
				return true
			},
		}
		for _, dest := range ringElementsDests193 {
			dest := dest
			actions[dest.name] = func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				ringElementsTeleport193(event.Player, dest.tile)
				return true
			}
		}
		api.OnItemActionNamed("Ring of the elements", actions, nil)
		// Charging: elemental runes, one charge per rune.
		for _, runeName := range []string{"Air rune", "Water rune", "Earth rune", "Fire rune"} {
			api.OnItemOnItemNamed(runeName, "Ring of the elements",
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					runeID := event.UsedItemID
					if runeID >= 26815 && runeID <= 26819 {
						runeID = event.UsedWithItemID
					}
					room := 10000 - ringElementsCharges193(p)
					afford := p.Inventory().GetAmount(runeID)
					if afford > room {
						afford = room
					}
					if afford <= 0 {
						p.SendMessage("Your ring of the elements cannot hold any more charges.")
						return true
					}
					enteredAmount188(p, "How many charges do you wish to add?",
						func(amount int) {
							added := amount
							if added > afford {
								added = afford
							}
							if added <= 0 {
								return
							}
							p.Inventory().DeleteNumber(runeID, added)
							p.SetAttribute(ringElementsAttr193,
								ringElementsCharges193(p)+added)
							ringElementsSync193(p)
							p.SendMessage(fmt.Sprintf(
								"You add %s charges to your ring of the elements.",
								comma189(added)))
						})
					return true
				}, nil)
		}
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				ringElementsSync193(event.Player)
			}
		})
	},
}

func ringElementsTeleport193(p *game.Player, tile game.Location) {
	charges := ringElementsCharges193(p)
	if charges <= 0 {
		p.SendMessage("Your ring of the elements has no charges remaining.")
		return
	}
	if !game.CheckTeleportReqs(p, tile, game.DefaultWildernessLevelLimit, "") {
		return
	}
	p.SetAttribute(ringElementsAttr193, charges-1)
	ringElementsSync193(p)
	if charges-1 <= 5 {
		p.SendMessage(fmt.Sprintf(
			"Your ring of the elements has %d charge%s remaining.",
			charges-1, plural193(charges-1)))
	}
	p.SetLocation(tile)
}

// --- DragonfireShield -----------------------------------------------------

type dfsShield193 struct {
	name      string
	charged   int
	uncharged int
	maxHit    int
	absorbs   bool
}

var dfsShields193 = []dfsShield193{
	{"Dragonfire shield", 11283, 11284, 25, true},
	{"Dragonfire ward", 22002, 22003, 25, true},
	{"Ancient wyvern shield", 21633, 21634, 15, false},
}

func dfsShieldOf193(id int) *dfsShield193 {
	for index := range dfsShields193 {
		if dfsShields193[index].charged == id ||
			dfsShields193[index].uncharged == id {
			return &dfsShields193[index]
		}
	}
	return nil
}

func dfsCharges193(item game.Item) int {
	if value, ok := metaInt188(item, "dragonfire-shield"); ok {
		if value < 0 {
			return 0
		}
		if value > 50 {
			return 50
		}
		return value
	}
	// A charged shield with no saved count is full.
	if shield := dfsShieldOf193(item.ID()); shield != nil &&
		item.ID() == shield.charged {
		return 50
	}
	return 0
}

func dfsSetCharges193(item *game.Item, count int) {
	shield := dfsShieldOf193(item.ID())
	if shield == nil {
		return
	}
	if count > 50 {
		count = 50
	}
	if count > 0 {
		item.SetID(shield.charged)
		if count < 50 {
			setMetaInt188(item, "dragonfire-shield", count)
		} else {
			item.SetMetaValue("dragonfire-shield", nil)
		}
		return
	}
	item.SetID(shield.uncharged)
	item.SetMetaValue("dragonfire-shield", nil)
}

var dfsOnce193 sync.Once

var DragonfireShieldPlugin = plugins.Plugin{
	Name:        "DragonfireShield",
	Description: "Dragonfire shield, ward and ancient wyvern shield: charges, Inspect, Check, Empty, absorbing dragonfire, the blast special and bonus defence per charge.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DragonfireShield", api)
		for _, shield := range dfsShields193 {
			shield := shield
			api.OnItemActionNamed(shield.name, map[string]plugins.ItemActionHandler{
				"Inspect": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					charges := dfsCharges193(event.Player.Inventory().ItemAt(event.Slot))
					if charges > 0 {
						event.Player.SendMessage(fmt.Sprintf(
							"The shield has %d charges.", charges))
					} else {
						event.Player.SendMessage("The shield has no charges.")
					}
					return true
				},
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					charges := dfsCharges193(event.Player.Inventory().ItemAt(event.Slot))
					if charges > 0 {
						event.Player.SendMessage(fmt.Sprintf(
							"The shield has %d charges.", charges))
					} else {
						event.Player.SendMessage("The shield has no charges.")
					}
					return true
				},
				"Empty": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p, slot := event.Player, event.Slot
					item := p.Inventory().ItemAt(slot)
					if dfsCharges193(item) <= 0 {
						p.SendMessage("The shield has no charges.")
						return true
					}
					dfsSetCharges193(&item, 0)
					p.Inventory().SetItem(slot, item)
					p.Inventory().RefreshItems()
					p.PerformAnimation(6700, 0)
					p.PerformGraphic(1168, 0, 0)
					p.SendMessage("You vent the shield's remaining charges harmlessly into the air.")
					return true
				},
				"Activate": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					dfsBlast193(event.Player, shield)
					return true
				},
				"Operate": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					dfsBlast193(event.Player, shield)
					return true
				},
			}, nil)
		}
		// Bottled dragonbreath charges the shield/ward;
		// fossils and numulites charge the wyvern shield.
		api.OnItemOnItemNamed("Bottled dragonbreath", "Dragonfire shield",
			dfsBottle193, nil)
		api.OnItemOnItemNamed("Bottled dragonbreath", "Dragonfire ward",
			dfsBottle193, nil)
		for _, fossil := range []string{
			"Fossilised roots", "Fossilised stump", "Fossilised branch",
			"Fossilised leaf", "Fossilised mushroom", "Fossilised dung",
		} {
			api.OnItemOnItemNamed(fossil, "Ancient wyvern shield",
				dfsFossil193, nil)
		}
		// Absorbing dragonfire: breath asks carry the
		// target; a worn absorbing shield gains a charge.
		api.OnCustomEvent("dragonfire:breath", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil || p.Equipment() == nil {
				return
			}
			item := p.Equipment().ItemAt(game.ShieldSlot)
			shield := dfsShieldOf193(item.ID())
			if shield == nil || !shield.absorbs {
				return
			}
			charges := dfsCharges193(item)
			if charges >= 50 {
				return
			}
			dfsSetCharges193(&item, charges+1)
			p.Equipment().SetItem(game.ShieldSlot, item)
			refresh188(p)
			p.PerformAnimation(6695, 0)
			p.SendMessage("Your " + strings.ToLower(shield.name) + " glows more brightly.")
			req["absorbed"] = true
		})
		dfsOnce193.Do(func() {
			// +1 defence per charge, approximated on the
			// effective-defence modifier.
			game.RegisterDefenseModifier(func(defender *game.Mobile, level int) int {
				p := defender.AsPlayer()
				if p == nil || p.Equipment() == nil {
					return level
				}
				item := p.Equipment().ItemAt(game.ShieldSlot)
				if dfsShieldOf193(item.ID()) == nil {
					return level
				}
				return level + dfsCharges193(item)
			})
		})
	},
}

func dfsBottle193(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	slot := event.UsedWithItemSlot
	if event.UsedItemID != 23002 {
		slot = event.UsedItemSlot
	}
	item := p.Inventory().ItemAt(slot)
	if dfsShieldOf193(item.ID()) == nil {
		return true
	}
	if dfsCharges193(item) >= 50 {
		p.SendMessage("Your dragonfire shield is already fully charged.")
		return true
	}
	p.Inventory().DeleteNumber(23002, 1)
	dfsSetCharges193(&item, dfsCharges193(item)+1)
	p.Inventory().SetItem(slot, item)
	p.Inventory().RefreshItems()
	p.SendMessage("You charge your shield using the bottled dragonbreath.")
	return true
}

func dfsFossil193(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	slot := event.UsedWithItemSlot
	if dfsShieldOf193(event.UsedItemID) != nil {
		slot = event.UsedItemSlot
	}
	item := p.Inventory().ItemAt(slot)
	if dfsShieldOf193(item.ID()) == nil {
		return true
	}
	if dfsCharges193(item) >= 50 {
		p.SendMessage("Your ancient wyvern shield is already fully charged.")
		return true
	}
	if p.Inventory().GetAmount(21555) < 500 {
		p.SendMessage("You need 500 numulites to charge the shield with a fossil.")
		return true
	}
	fossilID := event.UsedItemID
	if dfsShieldOf193(fossilID) != nil {
		fossilID = event.UsedWithItemID
	}
	p.Inventory().DeleteNumber(fossilID, 1)
	p.Inventory().DeleteNumber(21555, 500)
	dfsSetCharges193(&item, dfsCharges193(item)+1)
	p.Inventory().SetItem(slot, item)
	p.Inventory().RefreshItems()
	p.SendMessage("Your ancient wyvern shield glows more brightly.")
	return true
}

func dfsBlast193(p *game.Player, shield dfsShield193) {
	if p.Equipment() == nil {
		return
	}
	item := p.Equipment().ItemAt(game.ShieldSlot)
	if dfsShieldOf193(item.ID()) == nil || dfsCharges193(item) <= 0 {
		p.SendMessage("The shield has no charges.")
		return
	}
	target := p.GetCombat().Target()
	if target == nil {
		p.SendMessage("You need a target to unleash the shield's fire.")
		return
	}
	dfsSetCharges193(&item, dfsCharges193(item)-1)
	p.Equipment().SetItem(game.ShieldSlot, item)
	refresh188(p)
	p.PerformAnimation(6696, 0)
	p.PerformGraphic(1165, 0, 0)
	damage := int(randFloat193() * float64(shield.maxHit+1))
	hit := game.NewHitDamage(damage, game.HitMaskRed).SetSource(&p.Mobile)
	if combat := target.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{hit})
	}
	if p.Skills() != nil {
		p.Skills().AddExperience(game.SkillDefence, damage*4)
	}
}

// --- AccursedSceptre ------------------------------------------------------

var accursed193 = etherWeapon193{
	chargeWeapon192: chargeWeapon192{
		plugin: "AccursedSceptre", display: "sceptre",
		meta: "accursed-sceptre-charges", max: etherMax193,
		pairs: map[int]int{27665: 27662, 22555: 22552},
		fuel:  []chargeFuel192{{etherID193, 1, "revenant ether"}},
	},
	paidMeta: "accursed-sceptre:activated", label: "sceptre",
}

var accursedMethodOnce193 sync.Once
var accursedOnce193 sync.Once

var AccursedSceptrePlugin = plugins.Plugin{
	Name:        "AccursedSceptre",
	Description: "Accursed sceptre and Thammaron's sceptre: powered-staff casting on revenant ether charges, Wilderness NPC bonus, Check, Swap and Uncharge.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AccursedSceptre", api)
		accursed193.registerEther(api, []string{
			"Accursed sceptre", "Thammaron's sceptre"})
		// Swap between the accursed and Thammaron's forms.
		swap := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p, slot := event.Player, event.Slot
			item := p.Inventory().ItemAt(slot)
			swaps := map[int]int{
				27665: 22555, 27662: 22552,
				22555: 27665, 22552: 27662,
			}
			if next, ok := swaps[item.ID()]; ok {
				item.SetID(next)
				p.Inventory().SetItem(slot, item)
				p.Inventory().RefreshItems()
			}
			return true
		}
		for _, name := range []string{"Accursed sceptre", "Thammaron's sceptre"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Swap": swap,
			}, nil)
		}
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       accursed193.chargeWeapon192,
			spellFor: func(p *game.Player) *poweredSpell192 {
				offset := -6
				if wornID(p, game.WeaponSlot) == 22555 {
					offset = -8
				}
				maxHit := magicLevel193(p)/3 + offset
				if maxHit < 0 {
					maxHit = 0
				}
				return &poweredSpell192{id: 0, speed: 4, maxHit: maxHit}
			},
			speed:     4,
			noCharges: "There is not enough revenant ether left powering your sceptre.",
		}
		registerPowered192(&accursedMethodOnce193, method)
		accursedOnce193.Do(func() {
			// +50% magic accuracy/damage vs NPCs in the
			// Wilderness while charged (Wiki).
			game.RegisterMagicHitModifier(func(attacker *game.Mobile, maxHit int) int {
				p := attacker.AsPlayer()
				if p != nil && accursed193.wornCharged(p) && inWilderness193(p) {
					return maxHit * 3 / 2
				}
				return maxHit
			})
			game.RegisterMagicAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				p := attacker.AsPlayer()
				if p != nil && accursed193.wornCharged(p) && inWilderness193(p) {
					return roll * 3 / 2
				}
				return roll
			})
		})
	},
}

// --- Trident --------------------------------------------------------------

type tridentRow193 struct {
	weapon chargeWeapon192
	name   string
	offset int
	minHit int
	venom  bool
}

var tridentRows193 = []tridentRow193{
	{chargeWeapon192{
		plugin: "Trident", display: "Trident of the seas",
		meta: "trident-charges", max: 2500,
		pairs: map[int]int{11907: 11908},
		fuel: []chargeFuel192{
			{deathRune193, 1, "death runes"},
			{chaosRune193, 1, "chaos runes"},
			{fireRune193, 5, "fire runes"},
			{coinsID193, 10, "coins"},
		},
	}, "Trident of the seas", -5, 1, false},
	{chargeWeapon192{
		plugin: "Trident", display: "Trident of the swamp",
		meta: "trident-charges", max: 2500,
		pairs: map[int]int{12899: 12900},
		fuel: []chargeFuel192{
			{deathRune193, 1, "death runes"},
			{chaosRune193, 1, "chaos runes"},
			{fireRune193, 5, "fire runes"},
			{12934, 1, "Zulrah's scales"},
		},
	}, "Trident of the swamp", -2, 4, true},
	{chargeWeapon192{
		plugin: "Trident", display: "Trident of the seas (e)",
		meta: "trident-charges", max: 20000,
		pairs: map[int]int{22288: 22290},
		fuel: []chargeFuel192{
			{deathRune193, 1, "death runes"},
			{chaosRune193, 1, "chaos runes"},
			{fireRune193, 5, "fire runes"},
			{coinsID193, 10, "coins"},
		},
	}, "Trident of the seas (e)", -5, 1, false},
	{chargeWeapon192{
		plugin: "Trident", display: "Trident of the swamp (e)",
		meta: "trident-charges", max: 20000,
		pairs: map[int]int{22292: 22294},
		fuel: []chargeFuel192{
			{deathRune193, 1, "death runes"},
			{chaosRune193, 1, "chaos runes"},
			{fireRune193, 5, "fire runes"},
			{12934, 1, "Zulrah's scales"},
		},
	}, "Trident of the swamp (e)", -2, 4, true},
}

var tridentMethodOnces193 [4]sync.Once

var TridentPlugin = plugins.Plugin{
	Name:        "Trident",
	Description: "Adds the tridents of the seas and the swamp, with charging, uncharging, powered-staff casting and the swamp trident's chance to venom.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Trident", api)
		for index, row := range tridentRows193 {
			row := row
			// Uncharge refunds runes/scales, not coins:
			// registerActions would refund coins too, so
			// seas rows override Uncharge below.
			row.weapon.registerActions(api, []string{row.name}, true)
			if !row.venom {
				api.OnItemActionNamed(row.name, map[string]plugins.ItemActionHandler{
					"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						p, slot := event.Player, event.Slot
						count := row.weapon.charges(p.Inventory().ItemAt(slot))
						if count <= 0 {
							p.SendMessage(fmt.Sprintf(
								"Your %s has no charges to remove.", row.name))
							return true
						}
						row.weapon.setSlotCharges(p, slot, false, 0)
						p.Inventory().Adds(deathRune193, count)
						p.Inventory().Adds(chaosRune193, count)
						p.Inventory().Adds(fireRune193, count*5)
						p.Inventory().RefreshItems()
						p.SendMessage(fmt.Sprintf(
							"You uncharge your %s. The coins are not refunded.", row.name))
						return true
					},
				}, nil)
			}
			method := poweredMethod192{
				CombatMethod: game.MagicMethod,
				weapon:       row.weapon,
				spellFor: func(p *game.Player) *poweredSpell192 {
					maxHit := magicLevel193(p)/3 + row.offset
					if maxHit < row.minHit {
						maxHit = row.minHit
					}
					return &poweredSpell192{id: 0, speed: 4, maxHit: maxHit}
				},
				speed:     4,
				noCharges: fmt.Sprintf("Your %s has no charges!", row.name),
				onHit: func(hit *game.PendingHit) {
					if row.venom && hit.Target() != nil &&
						randFloat193() < 0.25 {
						game.PoisonEntity(hit.Target(), 6, 2)
					}
				},
			}
			registerPowered192(&tridentMethodOnces193[index], method)
		}
	},
}
