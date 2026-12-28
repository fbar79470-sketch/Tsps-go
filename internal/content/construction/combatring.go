package construction

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Combat rings — the combat room's rings, racks and balance
// beam (CombatRings.Construction.js, 289 lines).
//
// Climb-over on the ropes plays
// human_get_over_combatring_nogloves (redgloves/bluegloves
// when wearing boxing gloves) and moves the player a tile
// across. The boxing ring refuses "You can't wear weapons or
// armour in the boxing ring (except boxing gloves).", the
// fencing ring "You can't wear any armour in the fencing
// ring."; the combat ring and the ranging pedestals' barrier
// (Walk-through) take anything. Players inside the same ring
// can fight, and a player beaten there is put outside it at
// full health with their items (Wiki). Racks offer "What do
// you want to take?" with gloves, wooden sword and shield and
// the pugel by tier. The balance beam: "Climbing on to beam."
// (balance_beam_getup, wields the pugel: "You must have a
// pugel stick to fight on the balance beam.", "You must free
// your hands so you can wield the pugel stick.") only at an
// end ("You should get on the balance beam at one end."), and
// Get-down plays balance_beam_jumpoff and takes the pugel
// off. Pugel blows knock the other player off instead of
// hurting; how often, and the defeat and knock-off messages,
// are this server's (CombatRings.Construction.js:1-17).
//
// GAPS:
//   - Ring tiles: TS enumerates the ring's mat tiles from
//     the house furniture (fightTiles) and steps the climber
//     onto one. Slice B's furniture positions do not exist
//     yet, so entry steps to the tile mirrored across the
//     rope from the climber (the ring lies across the rope
//     from outside), and ring membership is tracked from
//     climb events instead of tile reads. Leaving steps back
//     onto the rope tile, exactly as TS does.
//   - Beaten in a ring: TS prevents the death
//     (onPlayerBeforeDeath) and puts the loser outside,
//     healed, with their items. Go has no before-death
//     family (plan §1.3), so this cannot land — no death
//     handler is registered, and the gap is recorded here
//     rather than silently dropped.
//   - Pugel-blow XP: TS sets hit.experience = false; the Go
//     PendingHit has no experience setter, so a 0-damage
//     pugel blow keeps whatever XP the engine grants for it
//     (0 damage normally pays none).

// ringKnockOffChance is the pugel knock-off chance
// (CombatRings.Construction.js:21, KNOCK_OFF_CHANCE = 1/3).
const ringKnockOffChance = 1.0 / 3.0

// ringBeamReach is the beam's melee reach
// (CombatRings.Construction.js:22, BEAM_REACH = 3).
const ringBeamReach = 3

// ringMember is one player's ring membership, tracked from
// climb events (see the file header).
type ringMember struct {
	ring  string
	house *House
}

// beamMember is one player's balance-beam membership, with
// the tile they stood on before stepping on (the Get-down /
// knock-off return tile).
type beamMember struct {
	house *House
	entry game.Location
}

var (
	ringMu      sync.Mutex
	ringMembers = map[*game.Player]*ringMember{}
	beamMembers = map[*game.Player]*beamMember{}
)

// ringOfRope returns the ring a rope loc belongs to, or "".
func ringOfRope(ids *c2IDs, objectID int) string {
	if ids == nil {
		return ""
	}
	for ring, ropes := range ids.ringRopes {
		for _, id := range ropes {
			if id == objectID {
				return ring
			}
		}
	}
	return ""
}

// ringRule returns a ring's equipment rule ("boxing",
// "fencing", or "" for no rule).
func ringRule(ring string) string {
	switch ring {
	case "boxing":
		return "boxing"
	case "fencing":
		return "fencing"
	}
	return ""
}

// wornItems returns the player's worn items as (slot, id)
// pairs.
func wornItems(p *game.Player) [][2]int {
	var out [][2]int
	eq := p.Equipment()
	for slot := 0; slot < game.EquipmentCapacity; slot++ {
		if id := eq.ItemAt(slot).ID(); id > 0 {
			out = append(out, [2]int{slot, id})
		}
	}
	return out
}

// allowedInRing is CombatRings.allowedIn
// (CombatRings.Construction.js:71-81): the boxing and fencing
// equipment rules, with their refusals.
func allowedInRing(p *game.Player, rule string, ids *c2IDs) bool {
	if ids == nil {
		return true
	}
	worn := wornItems(p)
	if rule == "boxing" {
		for _, item := range worn {
			if item[1] != ids.redGloves && item[1] != ids.blueGloves {
				p.SendMessage("You can't wear weapons or armour in the boxing ring (except boxing gloves).")
				return false
			}
		}
	}
	if rule == "fencing" {
		for _, item := range worn {
			if item[0] != game.WeaponSlot && item[0] != game.AmmunitionSlot {
				p.SendMessage("You can't wear any armour in the fencing ring.")
				return false
			}
		}
	}
	return true
}

// signOf returns -1, 0 or 1.
func signOf(v int) int {
	if v < 0 {
		return -1
	}
	if v > 0 {
		return 1
	}
	return 0
}

// climbOver is CombatRings.climbOver
// (CombatRings.Construction.js:83-110).
func climbOver(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	ids := c2ids()
	ring := ringOfRope(ids, ev.ObjectID)
	if ring == "" {
		return false
	}
	ringMu.Lock()
	member := ringMembers[p]
	inside := member != nil && member.ring == ring && member.house == h
	ringMu.Unlock()
	here := p.Location()
	if inside {
		// Leaving: TS moves the player onto the rope tile.
		ringMu.Lock()
		delete(ringMembers, p)
		ringMu.Unlock()
		p.PerformAnimation(climbAnim(p, ids), 0)
		p.MovementQueue().RequestWalk(ev.Location, nil)
		emitClearBurn(p)
		return true
	}
	// Entering: the ring lies across the rope from the
	// climber — step to the mirrored tile (see the header).
	if !allowedInRing(p, ringRule(ring), ids) {
		return true
	}
	dx := signOf(ev.Location.X - here.X)
	dy := signOf(ev.Location.Y - here.Y)
	if dx == 0 && dy == 0 {
		dy = 1
	}
	to := game.Location{X: ev.Location.X + dx, Y: ev.Location.Y + dy, Z: ev.Location.Z}
	p.PerformAnimation(climbAnim(p, ids), 0)
	p.MovementQueue().RequestWalk(to, nil)
	ringMu.Lock()
	ringMembers[p] = &ringMember{ring: ring, house: h}
	ringMu.Unlock()
	return true
}

// climbAnim picks the climb-over animation by the gloves worn
// (CombatRings.Construction.js:19-22, CLIMB).
func climbAnim(p *game.Player, ids *c2IDs) int {
	if ids == nil {
		return 0
	}
	switch p.Equipment().ItemAt(game.HandsSlot).ID() {
	case ids.redGloves:
		return ids.climbRed
	case ids.blueGloves:
		return ids.climbBlue
	}
	return ids.climbNone
}

// emitClearBurn emits "combat:clear-burn" for a player
// leaving a ring (CombatRings.Construction.js:109, 141: an
// emit-only map[string]any payload).
func emitClearBurn(p *game.Player) {
	if plugin != nil && plugin.emit != nil {
		plugin.emit("combat:clear-burn", map[string]any{"target": p})
	}
}

// canFightInRing is CombatRings.canFight
// (CombatRings.Construction.js:113-118): players in the same
// ring, or both on the beam, may fight. It answers the
// OnCanAttack hook: true when both are in the same fight,
// false when exactly one is, nil (undecided) otherwise.
func canFightInRing(ev *plugins.CanAttackEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	attacker := ev.Attacker.AsPlayer()
	target := ev.Target.AsPlayer()
	if attacker == nil || target == nil {
		return
	}
	ringMu.Lock()
	aRing := ringMembers[attacker]
	bRing := ringMembers[target]
	aBeam := beamMembers[attacker]
	bBeam := beamMembers[target]
	ringMu.Unlock()
	aIn := aRing != nil || aBeam != nil
	bIn := bRing != nil || bBeam != nil
	if !aIn && !bIn {
		return
	}
	same := false
	if aRing != nil && bRing != nil && aRing.ring == bRing.ring && aRing.house == bRing.house {
		same = true
	}
	if aBeam != nil && bBeam != nil && aBeam.house == bBeam.house {
		same = true
	}
	ev.Allow = plugins.BoolPtr(same)
}

// rackItems is the rack menu per furniture key
// (CombatRings.Construction.js:44-48, RACKS).
func rackItems(ids *c2IDs, key string) [][2]any {
	if ids == nil {
		return nil
	}
	gloves := [][2]any{{"Red boxing gloves", ids.redGloves}, {"Blue boxing gloves", ids.blueGloves}}
	switch key {
	case "GLOVE_RACK":
		return gloves
	case "WEAPONS_RACK":
		return append(append([][2]any{}, gloves...),
			[2]any{"Wooden shortsword", ids.woodenSword},
			[2]any{"Wooden shield", ids.woodenShield})
	case "EXTRA_WEAPONS_RACK":
		return append(append([][2]any{}, gloves...),
			[2]any{"Wooden shortsword", ids.woodenSword},
			[2]any{"Wooden shield", ids.woodenShield},
			[2]any{"Pugel stick", ids.pugel})
	}
	return nil
}

// searchRack is CombatRings.searchRack
// (CombatRings.Construction.js:163-176).
func searchRack(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	items := rackItems(c2ids(), key)
	if items == nil {
		return false
	}
	if plugin == nil || plugin.api == nil {
		return true
	}
	pairs := []any{}
	for _, item := range items {
		label, _ := item[0].(string)
		id, _ := item[1].(int)
		if id < 0 {
			continue
		}
		pairs = append(pairs, label, plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
			if player.Inventory().GetFreeSlots() == 0 {
				player.SendMessage("You don't have enough inventory space.")
				return
			}
			player.Inventory().Adds(id, 1)
			player.Inventory().RefreshItems()
		}))
	}
	if len(pairs) == 0 {
		return true
	}
	plugin.api.SendMultiChatboxPrompt(p, "What do you want to take?", pairs...)
	return true
}

// standOnBeam is CombatRings.standOnBeam
// (CombatRings.Construction.js:178-200).
func standOnBeam(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	if houseFor(p) == nil {
		return false
	}
	ids := c2ids()
	if ids == nil {
		return false
	}
	if ev.ObjectID == ids.beamMiddle {
		p.SendMessage("You should get on the balance beam at one end.")
		return true
	}
	if ev.ObjectID != ids.beamEndL && ev.ObjectID != ids.beamEndR {
		return false
	}
	eq := p.Equipment()
	wielded := eq.ItemAt(game.WeaponSlot).ID() == ids.pugel
	if !wielded && !p.Inventory().Contains(ids.pugel) {
		p.SendMessage("You must have a pugel stick to fight on the balance beam.")
		return true
	}
	hands := eq.ItemAt(game.WeaponSlot).ID() > 0 || eq.ItemAt(game.ShieldSlot).ID() > 0
	if !wielded && hands {
		p.SendMessage("You must free your hands so you can wield the pugel stick.")
		return true
	}
	p.SendMessage("Climbing on to beam.")
	if !wielded {
		p.Inventory().Delete(ids.pugel, 1)
		p.Inventory().RefreshItems()
		eq.Set(game.WeaponSlot, game.NewItem(ids.pugel, 1))
		eq.RefreshItems()
	}
	entry := p.Location()
	p.PerformAnimation(ids.beamGetUp, 0)
	p.MovementQueue().RequestWalk(ev.Location, nil)
	ringMu.Lock()
	beamMembers[p] = &beamMember{house: houseFor(p), entry: entry}
	ringMu.Unlock()
	return true
}

// offBeam is CombatRings.offBeam
// (CombatRings.Construction.js:202-207): the jump/fall off,
// pugel unequipped, back to the entry tile.
func offBeam(p *game.Player, anim int) {
	ids := c2ids()
	ringMu.Lock()
	member := beamMembers[p]
	delete(beamMembers, p)
	ringMu.Unlock()
	if member == nil {
		return
	}
	if anim >= 0 {
		p.PerformAnimation(anim, 0)
	}
	p.GetCombat().Reset()
	if ids != nil && p.Equipment().ItemAt(game.WeaponSlot).ID() == ids.pugel {
		p.Equipment().Set(game.WeaponSlot, game.NewItem(-1, 0))
		p.Equipment().RefreshItems()
		p.Inventory().Adds(ids.pugel, 1)
		p.Inventory().RefreshItems()
	}
	p.MovementQueue().RequestWalk(member.entry, nil)
}

// getDown is CombatRings.getDown
// (CombatRings.Construction.js:234-238).
func getDown(ev *plugins.ObjectInteractionEvent) bool {
	h := houseFor(ev.Player)
	if h == nil {
		return false
	}
	ringMu.Lock()
	_, onBeam := beamMembers[ev.Player]
	ringMu.Unlock()
	if !onBeam {
		return false
	}
	ids := c2ids()
	anim := -1
	if ids != nil {
		anim = ids.beamJumpOff
	}
	offBeam(ev.Player, anim)
	return true
}

// routeToBeam is CombatRings.routeToBeam
// (CombatRings.Construction.js:212-230): the beam is fenced
// off, so Stand-on walks to the tile past its end, and the
// beam's other options act from where the player stands on
// it. Without the furniture tile set the "past the end" tile
// cannot be computed, so the route only pins the destination
// to the player's own tile while they are on the beam.
func routeToBeam(ev *plugins.ObjectRouteEvent) {
	ids := c2ids()
	if ids == nil {
		return
	}
	if ev.ObjectID != ids.beamEndL && ev.ObjectID != ids.beamEndR && ev.ObjectID != ids.beamMiddle {
		return
	}
	if houseFor(ev.Player) == nil {
		return
	}
	ringMu.Lock()
	_, onBeam := beamMembers[ev.Player]
	ringMu.Unlock()
	if onBeam {
		here := ev.Player.Location()
		ev.Destination = &here
	}
}

// pugelBlow is CombatRings.pugelBlow
// (CombatRings.Construction.js:241-255): pugel blows on the
// beam don't hurt; a landed one may knock the other off.
func pugelBlow(ev *plugins.CombatHitDamageEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	attacker := ev.Attacker.AsPlayer()
	target := ev.Target.AsPlayer()
	if attacker == nil || target == nil {
		return
	}
	ringMu.Lock()
	_, onBeam := beamMembers[attacker]
	ringMu.Unlock()
	if !onBeam {
		return
	}
	if damage, ok := ev.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
	if !ev.Accurate || rand.Float64() >= ringKnockOffChance {
		return
	}
	ids := c2ids()
	anim := -1
	if ids != nil {
		anim = ids.beamFallOff
	}
	offBeam(target, anim)
	target.SendMessage("You have been knocked off the balance beam!")
	attacker.SendMessage("You knock " + target.GetDisplayName() + " off the balance beam!")
}

// beamReach is CombatRings.beamReach
// (CombatRings.Construction.js:258-265): players at the two
// ends of the beam can reach each other.
func beamReach(ev *plugins.CombatAttackDistanceEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	if ev.CombatType != plugins.CombatTypeMelee {
		return
	}
	attacker := ev.Attacker.AsPlayer()
	target := ev.Target.AsPlayer()
	if attacker == nil || target == nil {
		return
	}
	ringMu.Lock()
	_, onBeam := beamMembers[attacker]
	ringMu.Unlock()
	if onBeam && ev.Distance < ringBeamReach {
		ev.Distance = ringBeamReach
	}
}

// leftCombatRoom is CombatRings.leftCombatRoom
// (CombatRings.Construction.js:268-276): the combat room's
// gloves, wooden weapons and pugels stay in the house.
func leftCombatRoom(p *game.Player) {
	if p == nil {
		return
	}
	ids := c2ids()
	if ids == nil {
		return
	}
	houseOnly := []int{ids.redGloves, ids.blueGloves, ids.woodenSword, ids.woodenShield, ids.pugel}
	eq := p.Equipment()
	for slot := 0; slot < game.EquipmentCapacity; slot++ {
		for _, id := range houseOnly {
			if id >= 0 && eq.ItemAt(slot).ID() == id {
				eq.Set(slot, game.NewItem(-1, 0))
			}
		}
	}
	eq.RefreshItems()
	for _, id := range houseOnly {
		if id >= 0 {
			if amount := p.Inventory().GetAmount(id); amount > 0 {
				p.Inventory().Delete(id, amount)
			}
		}
	}
	p.Inventory().RefreshItems()
	ringMu.Lock()
	delete(ringMembers, p)
	delete(beamMembers, p)
	ringMu.Unlock()
}

// allowBountyHunterWeapons is
// CombatRings.allowBountyHunterWeapons
// (CombatRings.Construction.js:278-284): the combat ring is a
// bounty-hunter weapon area. The event payload is a
// map[string]any in Go (the TS event is a plain object); an
// unexpected shape is ignored.
func allowBountyHunterWeapons(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	attacker, _ := m["attacker"].(*game.Player)
	target, _ := m["target"].(*game.Player)
	if attacker == nil || target == nil {
		return
	}
	ha := houseFor(attacker)
	if ha == nil || houseFor(target) != ha {
		return
	}
	ringMu.Lock()
	aRing := ringMembers[attacker]
	bRing := ringMembers[target]
	ringMu.Unlock()
	if aRing != nil && bRing != nil && aRing.ring == "combat" && aRing.ring == bRing.ring && aRing.house == bRing.house {
		m["allowed"] = true
	}
}

// registerCombatRing wires the combat rings
// (CombatRings.Construction.js attachCombatRings:286-299).
// The onPlayerBeforeDeath hook (beatenInRing) has no Go
// family (plan §1.3) and is deliberately NOT registered — see
// the file header.
func (s *shared) registerCombatRing(api *plugins.Api) {
	api.OnObjectInteractionNamed("Boxing ring", map[string]plugins.ObjectInteractionHandler{"Climb-over": climbOver})
	api.OnObjectInteractionNamed("Fencing ring", map[string]plugins.ObjectInteractionHandler{"Climb-over": climbOver})
	api.OnObjectInteractionNamed("Combat ring", map[string]plugins.ObjectInteractionHandler{"Climb-over": climbOver})
	api.OnObjectInteractionNamed("Magic barrier", map[string]plugins.ObjectInteractionHandler{"Walk-through": climbOver})
	api.OnObjectInteractionNamed("Glove Rack", map[string]plugins.ObjectInteractionHandler{"Search": searchRack})
	api.OnObjectInteractionNamed("Weapons Rack", map[string]plugins.ObjectInteractionHandler{"Search": searchRack})
	api.OnObjectInteractionNamed("Balance beam", map[string]plugins.ObjectInteractionHandler{"Stand-on": standOnBeam, "Get-down": getDown})
	api.OnObjectRoute(routeToBeam)
	api.OnCanAttack(canFightInRing)
	api.OnCombatHitDamage(pugelBlow)
	api.OnCombatAttackDistance(beamReach)
	api.OnCustomEvent("bounty-hunter:weapon-area", allowBountyHunterWeapons)
}
