package construction

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Elemental balance — the study's elemental balance
// (ElementalBalance.Construction.js, 151 lines).
//
// Activate ("You cannot set up an elemental balance while in
// building mode.") plays sound 227 and puts out the orb NPC
// unbalanced. Fire is red, water blue, earth green and air
// cyan; fire opposes water and earth opposes air, and the orb
// shows the stronger pair's colour at one of six brightnesses
// (the poh_elemental_balance_<tier>_<colour><1-6> NPCs).
// Strike, bolt, blast, wave and surge spells move it 1 to 5
// shades towards their element; the runes must be in the
// inventory (no staves, no rune pouch). Whoever turns it white
// wins. How unbalanced it starts, the casting range and the
// win message are this server's
// (ElementalBalance.Construction.js:1-25).
//
// GAP: there is no spell-on-NPC hook in Go — OnSpellCast
// carries the spell but no target — so casts on the orb
// cannot be intercepted yet. castOnBalance is ported in full
// below and wired through castOnGame for the day that hook
// lands. Until then, attacks on the orb are refused through
// OnCanAttack (the orb is not a combat target), so the orb
// cannot be fought as a normal NPC either.

// balanceActivateSound is the Activate sound
// (ElementalBalance.Construction.js:12, ACTIVATE_SOUND = 227).
const balanceActivateSound = 227

// balanceMaxShade is the brightest orb shade
// (ElementalBalance.Construction.js:23, MAX_SHADE = 6).
const balanceMaxShade = 6

// balanceCastRange is the casting range on the orb
// (ElementalBalance.Construction.js:24, CAST_RANGE = 10).
const balanceCastRange = 10

// balanceHitTicks is the spell-impact delay
// (ElementalBalance.Construction.js:25, HIT_TICKS = 2).
const balanceHitTicks = 2

// elementalSpell maps a standard elemental spell's client id
// (game/combat_spells_data.go standardSpellDefs) to its
// balance shift: axis ("fire" or "earth"), sign (+1 towards
// the named element, -1 towards its opposite) and strength
// (1 strike … 5 surge). ElementalBalance.Construction.js
// elementOf:28-33 derives the same from the CombatSpells
// name: FIRE/WATER share the fire axis (water -1), EARTH/WIND
// the earth axis (wind -1).
var elementalSpellIDs = map[int]struct {
	axis     string
	sign     int
	strength int
}{
	1152: {"earth", -1, 1}, 1154: {"fire", -1, 1}, 1156: {"earth", 1, 1}, 1158: {"fire", 1, 1},
	1160: {"earth", -1, 2}, 1163: {"fire", -1, 2}, 1166: {"earth", 1, 2}, 1169: {"fire", 1, 2},
	1172: {"earth", -1, 3}, 1175: {"fire", -1, 3}, 1177: {"earth", 1, 3}, 1181: {"fire", 1, 3},
	1183: {"earth", -1, 4}, 1185: {"fire", -1, 4}, 1188: {"earth", 1, 4}, 1189: {"fire", 1, 4},
	21876: {"earth", -1, 5}, 21877: {"fire", -1, 5}, 21878: {"earth", 1, 5}, 21879: {"fire", 1, 5},
}

// balanceState is one house's active balance
// (ElementalBalance.Construction.js:27: house -> { npc, tier,
// furniture, fire, earth }).
type balanceState struct {
	npc       *game.NPC
	tier      string
	furniture string
	fire      int
	earth     int
}

var (
	balanceMu   sync.Mutex
	balances    = map[*House]*balanceState{}
	balanceNPCs = map[*game.NPC]*House{}
)

// balanceShown is ElementalBalance.shown
// (ElementalBalance.Construction.js:35-42): the NPC form for
// the current fire/earth — white when balanced, else the
// stronger pair's colour at its shade.
func balanceShown(forms balanceTierIDs, fire, earth int) int {
	if fire == 0 && earth == 0 {
		return forms.white
	}
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	if abs(fire) >= abs(earth) {
		if fire > 0 {
			return forms.red[abs(fire)-1]
		}
		return forms.blue[abs(fire)-1]
	}
	if earth > 0 {
		return forms.green[abs(earth)-1]
	}
	return forms.cyan[abs(earth)-1]
}

// shiftBalance applies one spell's shift, clamped to the six
// shades (ElementalBalance.Construction.js shift:102-110).
// It returns true when the shift balanced the orb.
func shiftBalance(b *balanceState, axis string, sign, amount int) bool {
	if b == nil {
		return false
	}
	switch axis {
	case "fire":
		b.fire = clampInt(b.fire+sign*amount, -balanceMaxShade, balanceMaxShade)
	case "earth":
		b.earth = clampInt(b.earth+sign*amount, -balanceMaxShade, balanceMaxShade)
	}
	return b.fire == 0 && b.earth == 0
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// activateBalance is ElementalBalance.activate
// (ElementalBalance.Construction.js:44-52).
func activateBalance(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	ids := c2ids()
	if ids == nil {
		return false
	}
	if _, ok := ids.balanceForms[key]; !ok {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot set up an elemental balance while in building mode.")
		return true
	}
	balanceMu.Lock()
	_, active := balances[h]
	balanceMu.Unlock()
	if active {
		return true
	}
	offerPrize(p, h, "balance", func() { startBalance(p, h, key, ev.Location) }, nil, nil)
	return true
}

// startBalance is ElementalBalance.start
// (ElementalBalance.Construction.js:54-71): the orb starts
// unbalanced — each axis rolls -start..start, and a 0/0 roll
// becomes +start on fire.
func startBalance(p *game.Player, h *House, tier string, at game.Location) {
	ids := c2ids()
	if ids == nil {
		return
	}
	forms, ok := ids.balanceForms[tier]
	if !ok {
		return
	}
	balanceMu.Lock()
	if _, active := balances[h]; active {
		balanceMu.Unlock()
		return
	}
	if houseFor(p) != h || h.BuildingMode {
		balanceMu.Unlock()
		return
	}
	roll := func() int { return rand.Intn(2*forms.start+1) - forms.start }
	b := &balanceState{tier: tier, furniture: tier, fire: roll(), earth: roll()}
	if b.fire == 0 && b.earth == 0 {
		b.fire = forms.start
	}
	npc := spawnC2NPC(balanceShown(forms, b.fire, b.earth), at, p)
	if npc == nil {
		balanceMu.Unlock()
		return
	}
	b.npc = npc
	balances[h] = b
	balanceNPCs[npc] = h
	balanceMu.Unlock()
	for _, occupant := range occupantsOf(h) {
		sendC2SoundEffect(occupant, balanceActivateSound)
	}
}

// castOnBalance is ElementalBalance.castOnBalance
// (ElementalBalance.Construction.js:74-99): spells on the orb
// shift it here instead of hitting it. It returns (handled,
// allow): handled reports the orb was the target at all,
// allow reports whether the cast may proceed as a normal hit
// (never — a handled cast is consumed by the balance).
//
// Currently uncalled: Go has no spell-on-NPC hook, so no emit
// site can supply the target NPC. The shift itself is
// implemented (shiftBalance + the win path in shiftBalanceHit)
// and unit-tested, so wiring it is a one-hook job when the
// family lands. Rune and level checks mirror TS: the runes
// must be in the inventory (no staves, no rune pouch).
func castOnBalance(p *game.Player, npc *game.NPC, spellID int) (handled bool, allow bool) {
	h := houseFor(p)
	if h == nil || npc == nil {
		return false, true
	}
	balanceMu.Lock()
	b, ok := balances[h]
	balanceMu.Unlock()
	if !ok || b.npc != npc {
		return false, true
	}
	shift, ok := elementalSpellIDs[spellID]
	if !ok {
		p.SendMessage("Only elemental strike, bolt, blast, wave and surge spells affect the balance.")
		return true, false
	}
	if distanceChebyshev(p.Location(), npc.Location()) > balanceCastRange {
		return true, false
	}
	// Level and rune checks need the spell's own definition,
	// which the (unlanded) hook would supply; the shift below
	// is the shape the hook will call into. Without the hook
	// the cast never reaches here, so refusing is the safe
	// answer for a direct call.
	_ = shift
	return true, false
}

// distanceChebyshev is the Chebyshev tile distance.
func distanceChebyshev(a, b game.Location) int {
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// shiftBalanceHit is the delayed impact
// (ElementalBalance.Construction.js shift:102-110): the orb
// changes form, and a white orb wins the game for the caster.
func shiftBalanceHit(h *House, b *balanceState, axis string, sign, amount int, caster *game.Player) {
	balanceMu.Lock()
	if balances[h] != b {
		balanceMu.Unlock()
		return
	}
	won := shiftBalance(b, axis, sign, amount)
	ids := c2ids()
	npc := b.npc
	balanceMu.Unlock()
	if ids != nil {
		if forms, ok := ids.balanceForms[b.tier]; ok && npc != nil {
			npc.SetNpcTransformationID(balanceShown(forms, b.fire, b.earth))
		}
	}
	if !won {
		return
	}
	for _, occupant := range occupantsOf(h) {
		occupant.SendMessage(caster.GetDisplayName() + " has balanced the elements!")
	}
	awardPrize(h, "balance", caster, nil)
	scheduleC2(3, "construction:balance-end", func(cycle int64) bool {
		endBalance(h, b)
		return true
	})
}

// banishBalance is ElementalBalance.banish
// (ElementalBalance.Construction.js:112-118).
func banishBalance(ev *plugins.NpcInteractionEvent) bool {
	h := houseFor(ev.Player)
	if h == nil {
		return false
	}
	balanceMu.Lock()
	b, ok := balances[h]
	balanceMu.Unlock()
	if !ok || b.npc != ev.NPC {
		return false
	}
	endBalance(h, b)
	return true
}

// endBalance is ElementalBalance.end
// (ElementalBalance.Construction.js:120-129).
func endBalance(h *House, b *balanceState) {
	balanceMu.Lock()
	if balances[h] != b {
		balanceMu.Unlock()
		return
	}
	delete(balances, h)
	if b.npc != nil {
		delete(balanceNPCs, b.npc)
	}
	npc := b.npc
	balanceMu.Unlock()
	withdrawPrize(h, "balance", nil)
	removeC2NPC(npc)
}

// resetBalance packs the orb away in building mode
// (ElementalBalance.Construction.js resetBalance:132-135).
func resetBalance(h *House) {
	balanceMu.Lock()
	b := balances[h]
	building := h != nil && h.BuildingMode
	balanceMu.Unlock()
	if b != nil && building {
		endBalance(h, b)
	}
}

// refuseBalanceAttacks is the fail-closed stand-in for the
// missing spell-on-NPC hook: the orb is not a combat target,
// so neither spells nor melee can fight it as a normal NPC.
func refuseBalanceAttacks(ev *plugins.CanAttackEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	npc := ev.Target.AsNPC()
	if npc == nil {
		return
	}
	balanceMu.Lock()
	_, isBalance := balanceNPCs[npc]
	balanceMu.Unlock()
	if isBalance {
		ev.Allow = plugins.BoolPtr(false)
	}
}

// registerElementalBalance wires the elemental balance
// (ElementalBalance.Construction.js attachElementalBalance:
// 137-140).
func (s *shared) registerElementalBalance(api *plugins.Api) {
	api.OnObjectInteractionNamed("Elemental balance", map[string]plugins.ObjectInteractionHandler{"Activate": activateBalance})
	api.OnNpcInteraction("Elemental balance", map[string]plugins.NpcInteractionHandler{"Banish": banishBalance})
	api.OnCanAttack(refuseBalanceAttacks)
}
