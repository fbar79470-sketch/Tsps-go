package smallbatch

// Phase 192 charge weapons: VenatorBow, ToxicStaffOfTheDead,
// SanguinestiStaff, WarpedSceptre, ZoryasTome. See batch192.go
// header for named gaps. Powered staves register a combat
// method resolver (game.RegisterCombatMethodResolver) wrapping
// game.MagicMethod with a built-in spell, following the
// Salamanders/FangOfTheHound precedents; cast graphics are
// best-effort (animation + projectile where the seam exists).

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared charge-weapon helpers ---------------------------------------------

type chargeWeapon192 struct {
	plugin, display string
	meta            string
	max             int
	pairs           map[int]int // charged -> uncharged
	fuel            []chargeFuel192
	ranOut          string
}

type chargeFuel192 struct {
	id, per int
	name    string
}

func (w chargeWeapon192) charges(item game.Item) int {
	charges, _ := metaInt188(item, w.meta)
	if charges < 0 {
		return 0
	}
	if charges > w.max {
		return w.max
	}
	return charges
}

func (w chargeWeapon192) isWeapon(id int) bool {
	if _, ok := w.pairs[id]; ok {
		return true
	}
	for _, uncharged := range w.pairs {
		if uncharged == id {
			return true
		}
	}
	return false
}

func (w chargeWeapon192) setCharges(item *game.Item, count int) {
	if count > w.max {
		count = w.max
	}
	if count > 0 {
		for charged, uncharged := range w.pairs {
			if item.ID() == uncharged {
				item.SetID(charged)
			}
		}
		setMetaInt188(item, w.meta, count)
		return
	}
	if uncharged, ok := w.pairs[item.ID()]; ok {
		item.SetID(uncharged)
	}
	item.SetMetaValue(w.meta, nil)
}

// setSlotCharges rewrites the weapon in an inventory (worn=false)
// or equipment (worn=true) slot.
func (w chargeWeapon192) setSlotCharges(p *game.Player, slot int, worn bool, count int) {
	item := p.Inventory().ItemAt(slot)
	if worn {
		item = p.Equipment().ItemAt(slot)
	}
	w.setCharges(&item, count)
	if worn {
		p.Equipment().SetItem(slot, item)
	} else {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
}

func (w chargeWeapon192) affordable(p *game.Player, item game.Item) int {
	afford := w.max - w.charges(item)
	for _, fuel := range w.fuel {
		if byFuel := p.Inventory().GetAmount(fuel.id) / fuel.per; byFuel < afford {
			afford = byFuel
		}
	}
	if afford < 0 {
		return 0
	}
	return afford
}

func (w chargeWeapon192) fuelText() string {
	parts := []string{}
	for _, fuel := range w.fuel {
		parts = append(parts, fmt.Sprintf("%d %s", fuel.per, fuel.name))
	}
	return strings.Join(parts, " and ")
}

// promptCharge asks how many charges to add (entered amount),
// paying plain fuel stacks.
func (w chargeWeapon192) promptCharge(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if !w.isWeapon(item.ID()) {
		return
	}
	if w.charges(item) >= w.max {
		p.SendMessage(fmt.Sprintf("Your %s is already fully charged.", w.display))
		return
	}
	afford := w.affordable(p, item)
	if afford < 1 {
		p.SendMessage(fmt.Sprintf("You need %s for each charge.", w.fuelText()))
		return
	}
	enteredAmount188(p,
		fmt.Sprintf("How many charges do you want to apply? (Up to %s)", comma189(afford)),
		func(amount int) {
			current := p.Inventory().ItemAt(slot)
			if !w.isWeapon(current.ID()) {
				return
			}
			added := amount
			if max := w.affordable(p, current); added > max {
				added = max
			}
			if added <= 0 {
				return
			}
			for _, fuel := range w.fuel {
				p.Inventory().DeleteNumber(fuel.id, added*fuel.per)
			}
			w.setSlotCharges(p, slot, false, w.charges(current)+added)
			message := fmt.Sprintf("You apply %s charge%s to your %s.",
				comma189(added), map[bool]string{true: "", false: "s"}[added == 1],
				w.display)
			p.SendMessage(message)
			itemBox192(p, p.Inventory().ItemAt(slot).ID(), message)
		})
}

// chargeAll pays as much fuel as held (Toxic staff / Zorya's tome).
func (w chargeWeapon192) chargeAll(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	if !w.isWeapon(item.ID()) {
		return
	}
	added := w.affordable(p, item)
	if added <= 0 {
		p.SendMessage(fmt.Sprintf("Your %s cannot hold any more charges.", w.display))
		return
	}
	for _, fuel := range w.fuel {
		p.Inventory().DeleteNumber(fuel.id, added*fuel.per)
	}
	w.setSlotCharges(p, slot, false, w.charges(item)+added)
	p.SendMessage(fmt.Sprintf("You add %s charges to your %s.",
		comma189(added), w.display))
}

func (w chargeWeapon192) check(p *game.Player, slot int) {
	p.SendMessage(fmt.Sprintf("Your %s has %s charges remaining.",
		w.display, comma189(w.charges(p.Inventory().ItemAt(slot)))))
}

func (w chargeWeapon192) uncharge(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	count := w.charges(item)
	if count <= 0 {
		p.SendMessage(fmt.Sprintf("Your %s has no charges to remove.", w.display))
		return
	}
	for _, fuel := range w.fuel {
		refund := count * fuel.per
		if p.Inventory().GetAddableAmount(game.NewItem(fuel.id, refund)) < refund {
			p.SendMessage("You don't have enough inventory space to uncharge it.")
			return
		}
	}
	w.setSlotCharges(p, slot, false, 0)
	parts := []string{}
	for _, fuel := range w.fuel {
		p.Inventory().Adds(fuel.id, count*fuel.per)
		parts = append(parts, fmt.Sprintf("%s %s", comma189(count*fuel.per), fuel.name))
	}
	p.Inventory().RefreshItems()
	p.SendMessage(fmt.Sprintf("You uncharge your %s, regaining %s.",
		w.display, strings.Join(parts, " and ")))
}

func (w chargeWeapon192) fillCharges(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	item, _ := req["item"].(*game.Item)
	if item == nil {
		if value, ok := req["item"].(game.Item); ok {
			item = &value
		}
	}
	if item == nil || !w.isWeapon(item.ID()) {
		return
	}
	w.setCharges(item, w.max)
	req["item"] = *item
	req["handled"] = true
}

// spendWornCharge spends one charge from the worn weapon,
// honouring combat:consume-charge sparing.
func (w chargeWeapon192) spendWornCharge(p *game.Player) bool {
	item := p.Equipment().ItemAt(game.WeaponSlot)
	if _, charged := w.pairs[item.ID()]; !charged || w.charges(item) <= 0 {
		return false
	}
	skip, extra := consumeChargeAsk188(w.plugin, p, item.ID())
	if skip {
		if extra > 0 {
			w.setSlotCharges(p, game.WeaponSlot, true, w.charges(item)+extra)
		}
		return true
	}
	left := w.charges(item) - 1
	w.setSlotCharges(p, game.WeaponSlot, true, left)
	if left <= 0 && w.ranOut != "" {
		p.SendMessage(w.ranOut)
	}
	return true
}

func (w chargeWeapon192) wornCharged(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	item := p.Equipment().ItemAt(game.WeaponSlot)
	_, charged := w.pairs[item.ID()]
	return charged && w.charges(item) > 0
}

func (w chargeWeapon192) registerActions(api *plugins.Api, names []string, prompt bool) {
	for _, name := range names {
		actions := map[string]plugins.ItemActionHandler{
			"Check": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				w.check(event.Player, event.Slot)
				return true
			},
			"Charge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				if prompt {
					w.promptCharge(event.Player, event.Slot)
				} else {
					event.Player.SendMessage(fmt.Sprintf(
						"Use %s on it to charge it.", w.fuelText()))
				}
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				w.uncharge(event.Player, event.Slot)
				return true
			},
		}
		api.OnItemActionNamed(name, actions, nil)
	}
	for _, fuel := range w.fuel {
		for _, name := range names {
			api.OnItemOnItemNamed(fuel.nameTitle(), name,
				func(event *plugins.PluginItemOnItemEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					slot := event.UsedWithItemSlot
					if w.isWeapon(event.UsedItemID) {
						slot = event.UsedItemSlot
					}
					if prompt {
						w.promptCharge(event.Player, slot)
					} else {
						w.chargeAll(event.Player, slot)
					}
					return true
				}, nil)
		}
	}
	api.OnCustomEvent("item:fill-charges", w.fillCharges)
}

func (f chargeFuel192) nameTitle() string {
	if f.name == "" {
		return ""
	}
	return strings.ToUpper(f.name[:1]) + f.name[1:]
}

// poweredSpell192 is a built-in staff spell.
type poweredSpell192 struct {
	id, maxHit, speed int
	anim, graphic     int
	projectile        int
}

func (s *poweredSpell192) SpellID() int          { return s.id }
func (s *poweredSpell192) MaximumHit() int       { return s.maxHit }
func (s *poweredSpell192) BaseExperience() int   { return 0 }
func (s *poweredSpell192) SplashExperience() int { return 0 }
func (s *poweredSpell192) AttackSpeed() int      { return s.speed }
func (s *poweredSpell192) HitDelay() int         { return -1 }
func (s *poweredSpell192) CanCast(*game.Player, bool) bool {
	return true
}
func (s *poweredSpell192) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s *poweredSpell192) StartCast(attacker, target *game.Mobile) {
	if attacker == nil {
		return
	}
	if s.anim > 0 {
		attacker.PerformAnimation(s.anim, 0)
	}
	if s.graphic > 0 {
		attacker.PerformGraphic(s.graphic, 0, 0)
	}
	if s.projectile > 0 && target != nil {
		var victim game.ProjectileMobile
		if player := target.AsPlayer(); player != nil {
			victim = player
		} else if npc := target.AsNPC(); npc != nil {
			victim = npc
		}
		if victim != nil {
			if p := attacker.AsPlayer(); p != nil {
				game.CreateProjectile(p, victim, s.projectile, 0, 20, 43, 31).
					SendProjectile()
			}
		}
	}
}
func (s *poweredSpell192) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s *poweredSpell192) SpellRadius() int                                 { return 0 }

// poweredMethod192 wraps MagicMethod for a charged staff.
type poweredMethod192 struct {
	game.CombatMethod
	weapon     chargeWeapon192
	spellFor   func(p *game.Player) *poweredSpell192
	speed      int
	speedFor   func(p *game.Player) int
	noCharges  string
	onCast     func(p *game.Player)
	onHit      func(hit *game.PendingHit)
	registered *sync.Once
}

func (m poweredMethod192) CanAttack(attacker, target *game.Mobile) bool {
	p := attacker.AsPlayer()
	if p == nil {
		return false
	}
	if !m.weapon.wornCharged(p) {
		if m.noCharges != "" {
			p.SendMessage(m.noCharges)
		}
		if p.GetCombat() != nil {
			p.GetCombat().Reset()
		}
		return false
	}
	m.weapon.spendWornCharge(p)
	if m.onCast != nil {
		m.onCast(p)
	}
	if p.GetCombat() != nil {
		p.GetCombat().SetCastSpell(m.spellFor(p))
	}
	return true
}

func (m poweredMethod192) CanPursue(attacker, target *game.Mobile) bool {
	return m.weapon.wornCharged(attacker.AsPlayer())
}

func (m poweredMethod192) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	p := attacker.AsPlayer()
	hit := game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: 1})
	if p != nil {
		hit.SetSpell(m.spellFor(p))
	}
	if m.onHit != nil {
		m.onHit(hit)
	}
	return []*game.PendingHit{hit}
}

func (m poweredMethod192) AttackSpeed(attacker *game.Mobile) int {
	if m.speedFor != nil {
		if p := attacker.AsPlayer(); p != nil {
			return m.speedFor(p)
		}
	}
	return m.speed
}

func (m poweredMethod192) AttackDistance(attacker *game.Mobile) int {
	distance := 7
	if p := attacker.AsPlayer(); p != nil && p.GetCombat() != nil &&
		p.GetCombat().FightType() != nil &&
		p.GetCombat().FightType().Style == game.FightStyleDefensive {
		distance += 2
	}
	return distance
}

func (m poweredMethod192) Finished(attacker, target *game.Mobile) {
	if p := attacker.AsPlayer(); p != nil && p.GetCombat() != nil {
		p.GetCombat().SetPreviousCast(m.spellFor(p))
		p.GetCombat().SetCastSpell(nil)
	}
}

func registerPowered192(once *sync.Once, method poweredMethod192) {
	once.Do(func() {
		game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
			if attacker == nil || attacker.Equipment() == nil {
				return nil
			}
			if !method.weapon.isWeapon(wornID(attacker, game.WeaponSlot)) {
				return nil
			}
			return method
		})
	})
}

// --- VenatorBow ---------------------------------------------------------------

var venator192 = chargeWeapon192{
	plugin: "VenatorBow", display: "venator bow",
	meta: "venator-bow:charges", max: 50000,
	pairs:  map[int]int{27610: 27612, 30434: 30436},
	fuel:   []chargeFuel192{{27616, 1, "ancient essence"}},
	ranOut: "Your venator bow has run out of charges.",
}

func mobileSize192(m *game.Mobile) int {
	if m == nil {
		return 1
	}
	if npc := m.AsNPC(); npc != nil {
		if size := npc.Size(); size > 0 {
			return size
		}
	}
	return 1
}

func bounceDistance192(origin, candidate *game.Mobile) int {
	if origin.Location().Z != candidate.Location().Z {
		return 1 << 30
	}
	ox, oy := origin.Location().X, origin.Location().Y
	size := mobileSize192(origin)
	x1, y1, x2, y2 := ox, oy, ox+size-1, oy+size-1
	if size > 2 {
		half := size / 2
		x1, y1, x2, y2 = ox+half, oy+half, ox+half, oy+half
	}
	cx, cy := candidate.Location().X, candidate.Location().Y
	csize := mobileSize192(candidate)
	dx := max(0, x1-(cx+csize-1), cx-x2)
	dy := max(0, y1-(cy+csize-1), cy-y2)
	return max(dx, dy)
}

func venatorBounceTargets192(p *game.Player, primary *game.Mobile) []*game.Mobile {
	targets := []*game.Mobile{}
	hit := map[*game.Mobile]bool{primary: true}
	origin := primary
	for bounce := 0; bounce < 2; bounce++ {
		var best []*game.Mobile
		bestDistance := 1 << 30
		candidates := []*game.Mobile{}
		for _, npc := range p.LocalNPCs() {
			candidates = append(candidates, &npc.Mobile)
		}
		for _, player := range p.LocalPlayers() {
			candidates = append(candidates, &player.Mobile)
		}
		for _, candidate := range candidates {
			if candidate == origin || candidate == &p.Mobile {
				continue
			}
			if hit[candidate] && !(bounce == 1 && candidate == primary) {
				continue
			}
			distance := bounceDistance192(origin, candidate)
			if distance > 2 || distance > bestDistance {
				continue
			}
			reach := 2 + mobileSize192(origin) + mobileSize192(candidate)
			if !game.CanAttackSecondaryTarget(&p.Mobile, origin, candidate, reach) {
				continue
			}
			if distance < bestDistance {
				best = nil
				bestDistance = distance
			}
			best = append(best, candidate)
		}
		if len(best) == 0 {
			break
		}
		next := best[int(randFloat192()*float64(len(best)))%len(best)]
		targets = append(targets, next)
		hit[next] = true
		origin = next
	}
	return targets
}

type venatorMethod192 struct{ game.CombatMethod }

func (m venatorMethod192) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := m.CombatMethod.Hits(attacker, target)
	p := attacker.AsPlayer()
	if p == nil {
		return hits
	}
	if game.AreaAttackSpreads(attacker, target) {
		primaryDelay := 1
		if len(hits) > 0 {
			primaryDelay = hits[0].Delay()
		}
		origin := target
		for index, bounceTarget := range venatorBounceTargets192(p, target) {
			// Bounce max: two-thirds of the bow's max against
			// that target (per-target modifiers approximated
			// by the plain ranged max).
			maxHit := game.CalculateMaxRangedHit(
				game.PlayerCombatant(p), false) * 2 / 3
			damage := 0
			if maxHit > 0 {
				damage = int(randFloat192() * float64(maxHit+1))
			}
			delay := primaryDelay
			if index == 1 {
				delay++
			}
			hit := game.NewPendingHitConfig(attacker, bounceTarget, m,
				game.PendingHitConfig{Delay: delay, Damage: &damage})
			hits = append(hits, hit)
			var victim game.ProjectileMobile
			if player := bounceTarget.AsPlayer(); player != nil {
				victim = player
			} else if npc := bounceTarget.AsNPC(); npc != nil {
				victim = npc
			}
			if victim != nil {
				var source game.ProjectileMobile
				if player := origin.AsPlayer(); player != nil {
					source = player
				} else if npc := origin.AsNPC(); npc != nil {
					source = npc
				}
				if source != nil {
					game.CreateProjectile(source, victim, 2007, 0, 15, 31, 31).
						SendProjectile()
				}
			}
			sendSound191(p, []int{6672, 6735}[index])
			origin = bounceTarget
		}
	}
	venator192.spendWornCharge(p)
	if item := p.Equipment().ItemAt(game.WeaponSlot); venator192.charges(item) > 0 {
		left := venator192.charges(item)
		if left%500 == 0 || left == 100 || left == 50 {
			p.SendMessage(fmt.Sprintf(
				"Your venator bow has <col=ff0000>%s charges</col> remaining.",
				comma189(left)))
		}
	}
	return hits
}

var venatorOnce192 sync.Once

var VenatorBowPlugin = plugins.Plugin{
	Name:        "VenatorBow",
	Description: "Venator bow and echo version: ancient essence charges, ricochet shots to extra targets in multicombat, shard combining and bank charge configuration.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("VenatorBow", api)
		venatorOnce192.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || !venator192.wornCharged(attacker) {
					return nil
				}
				return venatorMethod192{game.RangedMethod}
			})
		})
		names := []string{"Venator bow", "Venator bow (uncharged)",
			"Echo venator bow", "Echo venator bow (uncharged)"}
		venator192.registerActions(api, names, true)
		api.OnItemActionNamed("Venator shard",
			map[string]plugins.ItemActionHandler{
				"Combine": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					held := p.Inventory().GetAmount(27614)
					if held < 5 {
						words := []string{"zero", "one", "two", "three", "four", "five"}
						text := fmt.Sprintf(
							"Creating a venator bow requires five venator shards. You need %s more.",
							words[5-held])
						p.SendMessage(text)
						statement192(p, text)
						return true
					}
					api.SendMultiChatboxPrompt(p,
						"Do you wish to use five venator shards to create a venator bow? This process is non-reversible.",
						"Yes.", func(who *game.Player) {
							if who == nil || who.Inventory().GetAmount(27614) < 5 {
								return
							}
							who.Inventory().DeleteNumber(27614, 5)
							who.Inventory().Adds(27612, 1)
							who.Inventory().RefreshItems()
							sendSound191(who, 6647)
							itemBox192(who, 27612,
								"You use five venator shards to create a venator bow.")
						},
						"No.", func(*game.Player) {})
					return true
				}}, nil)
		api.OnCustomEvent(game.BankItemOpEventName, func(payload any) {
			req, ok := payload.(*game.BankItemOpEvent)
			if !ok || req == nil || req.Player == nil || req.Op != 9 ||
				!venator192.isWeapon(req.Item.ID()) {
				return
			}
			req.Handled = true
			p := req.Player
			if req.Item.Amount() != 1 {
				p.SendMessage("You can only configure one venator bow at a time.")
				return
			}
			banked := 0
			for tab := 0; tab < p.BankCount(); tab++ {
				if bank := p.Bank(tab); bank != nil {
					banked += bank.GetAmount(27616)
				}
			}
			most := venator192.charges(req.Item) + banked
			if most > venator192.max {
				most = venator192.max
			}
			item, tab, slot := req.Item, req.Tab, req.Slot
			enteredAmount188(p, fmt.Sprintf(
				"How many charges do you want your venator bow to have? (0 - %s)",
				comma189(most)), func(amount int) {
				bank := p.Bank(tab)
				if bank == nil {
					return
				}
				current := bank.ItemAt(slot)
				if !venator192.isWeapon(current.ID()) {
					return
				}
				_ = item
				have := venator192.charges(current)
				target := amount
				if target > have+banked {
					target = have + banked
				}
				if target > venator192.max {
					target = venator192.max
				}
				if target < 0 || target == have {
					return
				}
				if target > have {
					remaining := target - have
					for t := 0; t < p.BankCount() && remaining > 0; t++ {
						b := p.Bank(t)
						if b == nil {
							continue
						}
						take := min(b.GetAmount(27616), remaining)
						if take > 0 {
							b.DeleteNumber(27616, take)
							remaining -= take
						}
					}
				} else {
					refund := have - target
					if bank.GetAddableAmount(game.NewItem(27616, refund)) < refund {
						p.SendMessage("Not enough space in bank.")
						return
					}
					bank.Adds(27616, refund)
				}
				venator192.setCharges(&current, target)
				bank.SetItem(slot, current)
				p.SendMessage(fmt.Sprintf(
					"Your venator bow has <col=ff0000>%s charges</col> remaining.",
					comma189(target)))
			})
		})
	},
}

// --- ToxicStaffOfTheDead ------------------------------------------------------

var toxicStaff192 = chargeWeapon192{
	plugin: "ToxicStaffOfTheDead", display: "toxic staff",
	meta: "toxic-staff-charges", max: 11000,
	pairs:  map[int]int{12904: 12902, 14704: 12902},
	fuel:   []chargeFuel192{{12934, 1, "Zulrah's scales"}},
	ranOut: "Your toxic staff has run out of scales.",
}

var ToxicStaffOfTheDeadPlugin = plugins.Plugin{
	Name:        "ToxicStaffOfTheDead",
	Description: "Toxic staff of the dead: Zulrah's scales charge it, combat drains scales, hits may envenom (always against NPCs with a serpentine helm), fang dismantling.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ToxicStaffOfTheDead", api)
		api.PersistAttribute("toxic-staff:combat-charge-at", nil)
		toxicStaff192.registerActions(api,
			[]string{"Toxic staff of the dead", "Toxic staff of the dead (uncharged)"},
			false)
		api.OnItemActionNamed("Toxic staff of the dead (uncharged)",
			map[string]plugins.ItemActionHandler{
				"Dismantle": func(event *plugins.PluginItemActionEvent) bool {
					if event == nil || event.Player == nil {
						return false
					}
					p := event.Player
					slot := event.Slot
					item := p.Inventory().ItemAt(slot)
					if toxicStaff192.charges(item) > 0 {
						p.SendMessage("Uncharge your toxic staff before removing the fang.")
						return true
					}
					if restricted192(item) {
						p.SendMessage("You cannot do that with a preset item.")
						return true
					}
					api.SendMultiChatboxPrompt(p, "Remove the fang from the staff?",
						"Yes.", func(who *game.Player) {
							if who == nil {
								return
							}
							current := who.Inventory().ItemAt(slot)
							if current.ID() != 12902 {
								return
							}
							if who.Inventory().GetFreeSlots() < 1 {
								who.SendMessage("You don't have enough inventory space to do that.")
								return
							}
							current.SetID(11791)
							current.SetMetaValue(toxicStaff192.meta, nil)
							who.Inventory().SetItem(slot, current)
							who.Inventory().Adds(12932, 1)
							who.Inventory().RefreshItems()
							who.SendMessage("You remove the magic fang from the staff.")
						},
						"No.", func(*game.Player) {})
					return true
				}}, nil)
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			hit, ok := event.Hit.(*game.PendingHit)
			if !ok || hit == nil || !hit.IsAccurate() || hit.TotalDamage() <= 0 {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || !toxicStaff192.wornCharged(p) || event.Target.IsVenomed() {
				return
			}
			helm := wornID(p, game.HeadSlot)
			guaranteed := event.Target.AsNPC() != nil &&
				(helm == 12931 || helm == 15317)
			if !guaranteed && randFloat192() >= 0.25 {
				return
			}
			game.PoisonEntity(event.Target, 6, 2)
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil || event.Player.IsPlayerBot() {
				return
			}
			p := event.Player
			if !toxicStaff192.wornCharged(p) || p.GetCombat() == nil ||
				p.GetCombat().Target() == nil {
				p.SetAttribute("toxic-staff:combat-charge-at", nil)
				return
			}
			now := time.Now().UnixMilli()
			chargedAt := int64(attrNumber(p.GetAttribute("toxic-staff:combat-charge-at")))
			if chargedAt > 0 && now-chargedAt < 60000 {
				return
			}
			item := p.Equipment().ItemAt(game.WeaponSlot)
			left := toxicStaff192.charges(item) - 10
			toxicStaff192.setSlotCharges(p, game.WeaponSlot, true, left)
			if left <= 0 {
				p.SendMessage(toxicStaff192.ranOut)
			}
			p.SetAttribute("toxic-staff:combat-charge-at", now)
		})
	},
}

// --- SanguinestiStaff ---------------------------------------------------------

var sanguinesti192 = chargeWeapon192{
	plugin: "SanguinestiStaff", display: "Sanguinesti staff",
	meta: "sanguinesti-staff-charges", max: 20000,
	pairs:  map[int]int{22323: 22481, 25731: 25733},
	fuel:   []chargeFuel192{{565, 2, "blood runes"}},
	ranOut: "Your Sanguinesti staff has run out of charges.",
}

var sanguinestiProcced192 sync.Map // *game.PendingHit -> bool
var sanguinestiOnce192 sync.Once

func sanguinestiMaxHit192(p *game.Player) int {
	level := 1
	if p != nil && p.Skills() != nil {
		level = p.Skills().CurrentLevel(game.SkillMagic)
	}
	return max(6, level/3)
}

var SanguinestiStaffPlugin = plugins.Plugin{
	Name:        "SanguinestiStaff",
	Description: "Sanguinesti staff: built-in spell scaling with Magic, blood rune charging, life-leech proc healing the caster, uncharged wield refusal.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SanguinestiStaff", api)
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       sanguinesti192,
			spellFor: func(p *game.Player) *poweredSpell192 {
				return &poweredSpell192{id: 22323,
					maxHit: sanguinestiMaxHit192(p), speed: 4,
					anim: 1167, graphic: 1540, projectile: 1539}
			},
			speed:     4,
			noCharges: "Your Sanguinesti staff has no charges! You need to charge it with blood runes.",
			onHit: func(hit *game.PendingHit) {
				if hit.IsAccurate() && randFloat192() < 0.2 {
					hit.SetTotalDamage(hit.TotalDamage() + 8)
					sanguinestiProcced192.Store(hit, true)
				}
			},
		}
		registerPowered192(&sanguinestiOnce192, method)
		sanguinesti192.registerActions(api, []string{
			"Sanguinesti staff", "Sanguinesti staff (uncharged)",
			"Holy sanguinesti staff", "Holy sanguinesti staff (uncharged)"}, true)
		api.OnCanEquip(func(event *plugins.CanEquipEvent) {
			if event == nil || event.Player == nil {
				return
			}
			names := map[int]string{
				22481: "Sanguinesti staff (uncharged)",
				25733: "Holy sanguinesti staff (uncharged)",
			}
			if name, ok := names[event.Item.ID()]; ok {
				allow := false
				event.Allow = &allow
				event.Player.SendMessage(fmt.Sprintf(
					"Your %s has no charges! You can use blood runes to power the staff.",
					name))
			}
		})
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			hit, ok := event.Hit.(*game.PendingHit)
			if !ok || hit == nil {
				return
			}
			if _, procced := sanguinestiProcced192.LoadAndDelete(hit); !procced {
				return
			}
			if p := event.Attacker.AsPlayer(); p != nil {
				heal191(p, hit.TotalDamage()/2)
			}
		})
	},
}

// --- WarpedSceptre ------------------------------------------------------------

var warped192 = chargeWeapon192{
	plugin: "WarpedSceptre", display: "warped sceptre",
	meta: "warped-sceptre", max: 20000,
	pairs:  map[int]int{28585: 28583, 28586: 28584},
	fuel:   []chargeFuel192{{562, 2, "chaos runes"}, {557, 5, "earth runes"}},
	ranOut: "<col=ff3045>Your warped sceptre has run out of charges!</col>",
}

var warpedOnce192 sync.Once

func warpedMaxHit192(p *game.Player) int {
	level := 1
	if p != nil && p.Skills() != nil {
		level = p.Skills().CurrentLevel(game.SkillMagic)
	}
	return (8*level + 96) / 37
}

func syncWarpedVarbit192(p *game.Player) {
	if p == nil {
		return
	}
	count := 0
	if warped192.wornCharged(p) {
		count = warped192.charges(p.Equipment().ItemAt(game.WeaponSlot))
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(16155, count)
	}
}

var WarpedSceptrePlugin = plugins.Plugin{
	Name:        "WarpedSceptre",
	Description: "Warped sceptre: chaos and earth rune charges, built-in spell scaling with Magic, worn-charge varbit, uncharged equip refusal.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("WarpedSceptre", api)
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       warped192,
			spellFor: func(p *game.Player) *poweredSpell192 {
				return &poweredSpell192{id: 28585,
					maxHit: warpedMaxHit192(p), speed: 4,
					anim: 10500, graphic: 2567, projectile: 2569}
			},
			speed:     4,
			noCharges: "Your warped sceptre has no charges! You need to charge it with chaos runes and earth runes.",
			onCast:    syncWarpedVarbit192,
		}
		registerPowered192(&warpedOnce192, method)
		warped192.registerActions(api, []string{
			"Warped sceptre", "Warped sceptre (uncharged)"}, true)
		api.OnCanEquip(func(event *plugins.CanEquipEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if event.Item.ID() == 28583 || event.Item.ID() == 28584 {
				allow := false
				event.Allow = &allow
				event.Player.SendMessage(
					"Your warped sceptre must be charged with runes before it can be used. You need 2 chaos runes and 5 earth runes per charge.")
			}
		})
		api.OnCustomEvent("equipment:changed", func(payload any) {
			syncWarpedVarbit192(playerOf(payload))
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				syncWarpedVarbit192(event.Player)
			}
		})
	},
}

// --- ZoryasTome ---------------------------------------------------------------

var zoryas192 = chargeWeapon192{
	plugin: "ZoryasTome", display: "Zorya's tome",
	meta: "zoryas-tome-charges", max: 20000,
	pairs:  map[int]int{34725: 34727},
	fuel:   []chargeFuel192{{9075, 3, "astral runes"}, {561, 2, "nature runes"}},
	ranOut: "Your Zorya's tome has run out of charges.",
}

type zoryasBuff192 struct {
	attacks int
	expires time.Time
}

var zoryas192State = struct {
	sync.Mutex
	buffs   map[*game.Player]*zoryasBuff192
	casts   map[*game.Player]string
	special map[*game.PendingHit]bool
}{buffs: map[*game.Player]*zoryasBuff192{},
	casts:   map[*game.Player]string{},
	special: map[*game.PendingHit]bool{}}

func zoryasBuffAttacks192(p *game.Player) int {
	zoryas192State.Lock()
	defer zoryas192State.Unlock()
	buff := zoryas192State.buffs[p]
	if buff == nil || buff.attacks <= 0 || time.Now().After(buff.expires) {
		return 0
	}
	return buff.attacks
}

var zoryasOnce192 sync.Once

var ZoryasTomePlugin = plugins.Plugin{
	Name:        "ZoryasTome",
	Description: "Zorya's tome: astral and nature rune charges, built-in spell, Zorya's flow special buffing the next attacks.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ZoryasTome", api)
		method := poweredMethod192{
			CombatMethod: game.MagicMethod,
			weapon:       zoryas192,
			spellFor: func(p *game.Player) *poweredSpell192 {
				zoryas192State.Lock()
				kind := zoryas192State.casts[p]
				zoryas192State.Unlock()
				if kind == "special" {
					return &poweredSpell192{id: 34725, maxHit: 18, speed: 3,
						anim: 15140, graphic: 4432, projectile: 4428}
				}
				return &poweredSpell192{id: 34725, maxHit: 18, speed: 3,
					anim: 15139, graphic: 4433, projectile: 4427}
			},
			speed: 3,
			speedFor: func(p *game.Player) int {
				zoryas192State.Lock()
				kind := zoryas192State.casts[p]
				zoryas192State.Unlock()
				if kind == "buffed" {
					return 2
				}
				return 3
			},
			noCharges: "Your Zorya's tome has no charges! You need to charge it with astral and nature runes.",
			onCast: func(p *game.Player) {
				zoryas192State.Lock()
				defer zoryas192State.Unlock()
				if p.GetCombat() != nil && p.GetCombat().IsSpecialActivated() &&
					p.GetCombat().SpecialPercentage() >= 50 {
					p.GetCombat().SetSpecialPercentage(
						p.GetCombat().SpecialPercentage() - 50)
					zoryas192State.casts[p] = "special"
				} else if buff := zoryas192State.buffs[p]; buff != nil &&
					buff.attacks > 0 && time.Now().Before(buff.expires) {
					buff.attacks--
					zoryas192State.casts[p] = "buffed"
				} else {
					zoryas192State.casts[p] = "normal"
				}
			},
			onHit: func(hit *game.PendingHit) {
				p := hit.Attacker().AsPlayer()
				if p == nil {
					return
				}
				zoryas192State.Lock()
				kind := zoryas192State.casts[p]
				if kind == "special" {
					zoryas192State.special[hit] = true
				}
				zoryas192State.Unlock()
				if kind == "special" || kind == "buffed" {
					hit.SetTotalDamage(hit.TotalDamage() * 16 / 10)
				}
			},
		}
		registerPowered192(&zoryasOnce192, method)
		zoryasOnce192.Do(func() {})
		game.RegisterCombatSpecial(&game.CombatSpecial{
			ID: "zoryas_tome", ItemIDs: []int{34725}, DrainAmount: 50,
			Method: method,
		})
		zoryas192.registerActions(api, []string{
			"Zorya's tome", "Zorya's tome (uncharged)"}, false)
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			hit, ok := event.Hit.(*game.PendingHit)
			if !ok || hit == nil {
				return
			}
			zoryas192State.Lock()
			special := zoryas192State.special[hit]
			delete(zoryas192State.special, hit)
			zoryas192State.Unlock()
			p := event.Attacker.AsPlayer()
			if !special || p == nil || !hit.IsAccurate() {
				return
			}
			attacks := 3
			if zoryasBuffAttacks192(p) > 0 {
				attacks = 5
			}
			zoryas192State.Lock()
			zoryas192State.buffs[p] = &zoryasBuff192{
				attacks: attacks, expires: time.Now().Add(30 * time.Second)}
			zoryas192State.Unlock()
		})
		// Accuracy/damage boosts for special and buffed casts
		// ride the magic roll events (Phase 200 gap fix: the
		// engine now emits both, typed).
		boostKind := func(p *game.Player) bool {
			if p == nil {
				return false
			}
			zoryas192State.Lock()
			kind := zoryas192State.casts[p]
			zoryas192State.Unlock()
			return kind == "special" || kind == "buffed"
		}
		api.OnCustomEvent("combat:magic-max-hit", func(payload any) {
			req, ok := payload.(*game.MagicMaxHitPayload)
			if !ok || req == nil || req.Attacker == nil ||
				!boostKind(req.Attacker.AsPlayer()) {
				return
			}
			if req.MaxHit > 0 {
				req.MaxHit = req.MaxHit * 16 / 10
			}
		})
		api.OnCustomEvent("combat:magic-attack-roll-modify", func(payload any) {
			req, ok := payload.(*game.MagicAttackRollPayload)
			if !ok || req == nil || req.Attacker == nil ||
				!boostKind(req.Attacker.AsPlayer()) {
				return
			}
			if req.AttackRoll > 0 {
				req.AttackRoll = req.AttackRoll * 25 / 10
			}
		})
	},
}
