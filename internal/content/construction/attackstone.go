package construction

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Attack stones — the combat room's attack stone
// (AttackStone.Construction.js, 148 lines).
//
// Set-up ("You activate the stone.", "The stone is already
// set up.", "You cannot set up an attack stone while in
// building mode.") puts out the combat stone
// (poh_tbt_<stone>_000), which players Hit and which never
// fights back. Its three digits crack with the crush, stab
// and slash damage it has taken (an elder maul hit of 32 on
// clay shows _300), and at no hitpoints "You shatter the
// stone!" leaves poh_tbt_<stone>_destroyed. Now and then
// "Fragments of stone hit you in the face!" for 1-2 damage.
// Hits give 2.5% of their damage as experience in the attack
// style's skills and none in Hitpoints (Wiki); whoever dealt
// the most damage wins. How often fragments fly is this
// server's (AttackStone.Construction.js:1-25).
//
// GAP: the usual combat XP cannot be suppressed in Go —
// PendingHit has no experience setter, and the
// OnCanGainExperience hook cannot tell a stone hit from any
// other gain — so stone hits currently also pay normal combat
// XP (a deviation from TS, where the stone pays only its own
// 2.5%). The stone's own XP is still granted below.

// attackStoneXPShare is the stone's XP share
// (AttackStone.Construction.js:24, XP_SHARE = 0.025).
const attackStoneXPShare = 0.025

// attackStoneChipChance is the fragment chance
// (AttackStone.Construction.js:25, CHIP_CHANCE = 1/10).
const attackStoneChipChance = 0.1

// attackStoneChipDamage is the fragment damage cap
// (AttackStone.Construction.js:26, CHIP_DAMAGE = 2 — the
// fragments hit for 1-2).
const attackStoneChipDamage = 2

// attackStoneDigits maps a fight-type bonus to the crack
// digit it feeds (AttackStone.Construction.js:28-29:
// BONUS_TO_DIGIT { 0: STAB, 1: SLASH, 2: CRUSH } — the bonus
// type ids are the game's BonusAttack* constants).
var attackStoneBonusDigit = map[int]int{
	game.BonusAttackStab:  1,
	game.BonusAttackSlash: 2,
	game.BonusAttackCrush: 0,
}

// attackStoneType maps a buildable key to its stone
// (AttackStone.Construction.js:23).
var attackStoneType = map[string]string{
	"CLAY_ATTACK_STONE":      "clay",
	"LIMESTONE_ATTACK_STONE": "limestone",
	"MARBLE_ATTACK_STONE":    "marble",
}

// attackStoneState is one house's set-up stone
// (AttackStone.Construction.js:30: house -> { npc, forms,
// furniture, damage, styles }).
type attackStoneState struct {
	npc       *game.NPC
	stone     string
	furniture string
	damage    map[*game.Player]int
	owed      map[*game.Player]map[int]float64
	styles    [3]int // crush, stab, slash damage taken
}

var (
	attackStoneMu    sync.Mutex
	attackStones     = map[*House]*attackStoneState{}
	attackStoneHouse = map[*game.NPC]*House{}
)

// attackStoneCrackDigits computes the crack form's three
// digits from the damage taken per style
// (AttackStone.Construction.js stoneHit:78-83: each digit is
// min(3, floor(4 * dealt / maxHP))).
func attackStoneCrackDigits(styles [3]int, maxHP int) string {
	if maxHP <= 0 {
		return "000"
	}
	digits := ""
	for _, dealt := range styles {
		d := (4 * dealt) / maxHP
		if d > 3 {
			d = 3
		}
		digits += string(rune('0' + d))
	}
	return digits
}

// attackStoneWinner picks the winner from the damage table
// (AttackStone.Construction.js stoneBroke:92-96): the top
// damager, or nil on a tie (or no damage).
func attackStoneWinner(damage map[*game.Player]int) *game.Player {
	var winner *game.Player
	best := 0
	tied := false
	for p, dealt := range damage {
		if dealt > best {
			winner, best, tied = p, dealt, false
		} else if dealt == best && dealt > 0 {
			tied = true
		}
	}
	if tied || winner == nil {
		return nil
	}
	return winner
}

// setUpStone is AttackStone.setUp
// (AttackStone.Construction.js:32-50).
func setUpStone(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	stone, ok := attackStoneType[key]
	if !ok {
		return false
	}
	if h.BuildingMode {
		p.SendMessage("You cannot set up an attack stone while in building mode.")
		return true
	}
	attackStoneMu.Lock()
	_, active := attackStones[h]
	attackStoneMu.Unlock()
	if active {
		p.SendMessage("The stone is already set up.")
		return true
	}
	offerPrize(p, h, "stone", func() {
		ids := c2ids()
		if ids == nil {
			return
		}
		attackStoneMu.Lock()
		if _, active := attackStones[h]; active {
			attackStoneMu.Unlock()
			return
		}
		if houseFor(p) != h || h.BuildingMode {
			attackStoneMu.Unlock()
			return
		}
		forms := ids.stoneForms[stone]
		npc := spawnC2NPC(forms["000"], ev.Location, p)
		if npc == nil {
			attackStoneMu.Unlock()
			return
		}
		st := &attackStoneState{
			npc: npc, stone: stone, furniture: key,
			damage: map[*game.Player]int{},
			owed:   map[*game.Player]map[int]float64{},
		}
		attackStones[h] = st
		attackStoneHouse[npc] = h
		attackStoneMu.Unlock()
		p.SendMessage("You activate the stone.")
	}, nil, nil)
	return true
}

// hitStone is AttackStone.hit (AttackStone.Construction.js:52-56):
// Hit on the combat stone attacks it.
func hitStone(ev *plugins.NpcInteractionEvent) bool {
	attackStoneMu.Lock()
	_, ok := attackStoneHouse[ev.NPC]
	attackStoneMu.Unlock()
	if !ok {
		return false
	}
	ev.Player.GetCombat().Attack(&ev.NPC.Mobile)
	return true
}

// stoneHitNoUsualXP is AttackStone.noUsualExperience
// (AttackStone.Construction.js:59-61). See the file header:
// there is no Go seam to suppress the usual XP, so this
// handler records the hit for the stone's own tally and the
// suppression itself is a documented gap.
func stoneHitNoUsualXP(ev *plugins.CombatHitDamageEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	if ev.Attacker.AsPlayer() == nil {
		return
	}
	npc := ev.Target.AsNPC()
	if npc == nil {
		return
	}
	attackStoneMu.Lock()
	_, ok := attackStoneHouse[npc]
	attackStoneMu.Unlock()
	if !ok {
		return
	}
	// No-op by design: the suppression has no Go seam (see
	// the header). The stone's own XP is granted in
	// stoneHitResolved.
}

// stoneHitResolved is AttackStone.stoneHit
// (AttackStone.Construction.js:64-90): tally the damage, give
// the stone's experience, crack it, throw fragments.
func stoneHitResolved(ev *plugins.CombatHitResolvedEvent) {
	if ev == nil || ev.Attacker == nil || ev.Target == nil {
		return
	}
	attacker := ev.Attacker.AsPlayer()
	if attacker == nil {
		return
	}
	target := ev.Target.AsNPC()
	if target == nil {
		return
	}
	attackStoneMu.Lock()
	h, ok := attackStoneHouse[target]
	st := attackStones[h]
	attackStoneMu.Unlock()
	if !ok || st == nil || st.npc != target {
		return
	}
	hit, _ := ev.Hit.(*game.PendingHit)
	if hit == nil {
		return
	}
	damage := hit.TotalDamage()
	attackStoneMu.Lock()
	st.damage[attacker] += damage
	attackStoneMu.Unlock()
	giveStoneExperience(st, attacker, hit.Skills(), float64(damage)*attackStoneXPShare)
	// The hit queue applies the damage after this hook.
	// Current HP is the NPC's Hitpoints field (there is no
	// Hitpoints() getter on *NPC — the Phase 54 lesson: a
	// 0 field reads as unset, so fall back to full health).
	maxHP := target.Definition().Hitpoints()
	currentHP := target.Hitpoints
	if currentHP <= 0 {
		currentHP = maxHP
	}
	if currentHP-damage <= 0 {
		ids := c2ids()
		if ids != nil {
			if destroyed, ok := ids.stoneDestroyed[st.stone]; ok && destroyed >= 0 {
				target.SetNpcTransformationID(destroyed)
			}
		}
		attacker.SendMessage("You shatter the stone!")
		return
	}
	digit := 1 // STAB by default; ranged hits crack the stab digit too.
	if hit.CombatMethod() != nil && hit.CombatMethod().Type() == game.CombatTypeMelee {
		if bonus, ok := attackStoneBonusDigit[attacker.GetCombat().FightType().BonusType]; ok {
			digit = bonus
		} else {
			digit = 0
		}
	}
	attackStoneMu.Lock()
	st.styles[digit] += damage
	digits := attackStoneCrackDigits(st.styles, maxHP)
	attackStoneMu.Unlock()
	ids := c2ids()
	if ids != nil {
		if id, ok := ids.stoneForms[st.stone][digits]; ok && id >= 0 {
			if digits == "000" {
				target.SetNpcTransformationID(-1)
			} else {
				target.SetNpcTransformationID(id)
			}
		}
	}
	if damage > 0 && rand.Float64() < attackStoneChipChance {
		chip := 1 + rand.Intn(attackStoneChipDamage)
		attacker.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(chip, game.HitMaskRed)})
		attacker.SendMessage("Fragments of stone hit you in the face!")
	}
}

// giveStoneExperience is AttackStone.giveExperience
// (AttackStone.Construction.js:93-101): a few points of
// damage earn a fraction of a point, so the remainder carries
// to the next hit.
func giveStoneExperience(st *attackStoneState, p *game.Player, skills []int, experience float64) {
	if st == nil || p == nil || len(skills) == 0 || experience <= 0 {
		return
	}
	attackStoneMu.Lock()
	owed, ok := st.owed[p]
	if !ok {
		owed = map[int]float64{}
		st.owed[p] = owed
	}
	for _, skill := range skills {
		total := owed[skill] + experience/float64(len(skills))
		whole := int(total)
		owed[skill] = total - float64(whole)
		if whole > 0 {
			attackStoneMu.Unlock()
			p.Skills().AddExperience(skill, whole)
			attackStoneMu.Lock()
		}
	}
	attackStoneMu.Unlock()
}

// stoneBroke is AttackStone.stoneBroke
// (AttackStone.Construction.js:103-115): the stone's NPC died
// — announce the top damager, award the prize, pack away.
func stoneBroke(ev *plugins.NpcDeathEvent) {
	if ev == nil || ev.NPC == nil {
		return
	}
	attackStoneMu.Lock()
	h, ok := attackStoneHouse[ev.NPC]
	st := attackStones[h]
	attackStoneMu.Unlock()
	if !ok || st == nil || st.npc != ev.NPC {
		return
	}
	winner := attackStoneWinner(st.damage)
	if winner != nil && len(st.damage) > 1 {
		for _, occupant := range occupantsOf(h) {
			occupant.SendMessage(winner.GetDisplayName() + " dealt the most damage to the stone!")
		}
	}
	awardPrize(h, "stone", winner, nil)
	finishStone(h, st)
}

// finishStone is AttackStone.finish
// (AttackStone.Construction.js:117-125).
func finishStone(h *House, st *attackStoneState) {
	attackStoneMu.Lock()
	delete(attackStones, h)
	if st != nil && st.npc != nil {
		delete(attackStoneHouse, st.npc)
	}
	npc := (*game.NPC)(nil)
	if st != nil {
		npc = st.npc
	}
	attackStoneMu.Unlock()
	withdrawPrize(h, "stone", nil)
	removeC2NPC(npc)
}

// resetStone packs the stone away in building mode
// (AttackStone.Construction.js resetStone:128-131).
func resetStone(h *House) {
	attackStoneMu.Lock()
	st := attackStones[h]
	building := h != nil && h.BuildingMode
	attackStoneMu.Unlock()
	if st != nil && building {
		finishStone(h, st)
	}
}

// registerAttackStone wires the attack stone
// (AttackStone.Construction.js attachAttackStone:133-139).
func (s *shared) registerAttackStone(api *plugins.Api) {
	api.OnObjectInteractionNamed("Attack stone", map[string]plugins.ObjectInteractionHandler{"Set-up": setUpStone})
	api.OnNpcInteraction("Combat stone", map[string]plugins.NpcInteractionHandler{"Hit": hitStone})
	api.OnCombatHitDamage(stoneHitNoUsualXP)
	api.OnCombatHitResolved(stoneHitResolved)
	api.OnNpcDeath(stoneBroke)
}
