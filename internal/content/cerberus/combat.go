package cerberus

// combat.go is Combat.Cerberus.js: her combat method
// (Wiki: Cerberus, Cerberus/Strategies; stats from
// monsters-complete).
//
//   - an ordinary attack is magic (a hellfire ball) or
//     ranged (a spinning bone ball) at range, or melee (a
//     bite) when the target is beside her; 23 at most,
//     every 6 ticks;
//   - the triple attack is magic, then ranged, then
//     melee, 2 ticks apart; its bite reaches the target
//     wherever they are;
//   - "Aaarrrooooooo" summons the souls and
//     "Grrrrrrrrrrrrrr" spews lava (fight.go); neither
//     hits on its own.
//
// Protection prayers block her attacks entirely, as for
// any NPC.

import "osrs-go-server/internal/game"

// style is one attack style.
type style int

const (
	styleMagic style = iota
	styleRanged
	styleMelee
)

// hitDelay is the OSRS projectile hit delay: magic
// 1 + (1 + d) / 3, ranged 1 + (3 + d) / 6 ticks.
func hitDelay(kind style, distance int) int {
	switch kind {
	case styleMagic:
		return 1 + (1+distance)/3
	case styleRanged:
		return 1 + (3+distance)/6
	}
	return 0
}

// besideHer reports whether a tile is beside her
// footprint, not diagonally off a corner (NPC melee
// range).
func besideHer(at game.Location, npc *game.NPC) bool {
	base := npc.Location()
	size := max(1, npc.Size())
	insideX := at.X >= base.X && at.X < base.X+size
	insideY := at.Y >= base.Y && at.Y < base.Y+size
	if insideX && insideY {
		return false
	}
	return (insideX && (at.Y == base.Y-1 || at.Y == base.Y+size)) ||
		(insideY && (at.X == base.X-1 || at.X == base.X+size))
}

// ordinaryStyle chooses an ordinary attack: a bite only
// from beside her, else magic or ranged evenly.
func (s *state) ordinaryStyle(adjacent bool) style {
	styles := []style{styleMagic, styleRanged}
	if adjacent {
		styles = append(styles, styleMelee)
	}
	return styles[int(s.rand()*float64(len(styles)))]
}

type plannedHit struct {
	kind  style
	delay int
}

// cerberusMethod is CerberusCombat: the plan and current
// style are per-instance state (one method per NPC).
type cerberusMethod struct {
	game.BaseCombatMethod
	state *state
	plan  []plannedHit
	style style
}

// Type is the current attack's combat type (magic by
// default, as upstream).
func (m *cerberusMethod) Type() game.CombatType {
	switch m.style {
	case styleMelee:
		return game.CombatTypeMelee
	case styleRanged:
		return game.CombatTypeRanged
	}
	return game.CombatTypeMagic
}

// AttackDistance is 10.
func (m *cerberusMethod) AttackDistance(*game.Mobile) int { return attackDistance }

// AttackSpeed is 6 ticks.
func (m *cerberusMethod) AttackSpeed(*game.Mobile) int { return attackSpeed }

// shoot fires the magic/ranged projectile and returns
// its hit delay.
func (m *cerberusMethod) shoot(npc *game.NPC, target *game.Mobile, kind style) int {
	distance := distanceToFootprint(target.Location(), npc)
	delay := hitDelay(kind, distance)
	id := m.state.tables.SpotMagic
	if kind == styleRanged {
		id = m.state.tables.SpotRanged
	}
	if victim := target.AsPlayer(); victim != nil {
		game.CreateProjectile(npc, victim, id, 20, delay*30, 60, 31).SendProjectile()
	}
	return delay
}

func (m *cerberusMethod) seqFor(kind style) int {
	switch kind {
	case styleRanged:
		return m.state.tables.SeqRanged
	case styleMelee:
		return m.state.tables.SeqMelee
	}
	return m.state.tables.SeqMagic
}

// capped caps a hit at her maximum (the splats as well
// as the total, so the cap is what lands in Go).
func capped(hit *game.PendingHit) *game.PendingHit {
	for _, damage := range hit.Hits() {
		if damage.Damage() > maxHit {
			damage.SetDamage(maxHit)
		}
	}
	hit.UpdateTotalDamage()
	if hit.TotalDamage() > maxHit {
		hit.SetTotalDamage(maxHit)
	}
	return hit
}

// Hits rolls the planned hits; a souls/lava attack plans
// none (an empty slice, so the swing still renews).
func (m *cerberusMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hits := []*game.PendingHit{}
	if attacker == nil || target == nil {
		return hits
	}
	for _, planned := range m.plan {
		m.style = planned.kind
		hits = append(hits, capped(game.NewPendingHit(attacker, target, m, planned.delay)))
	}
	if len(m.plan) > 0 {
		m.style = m.plan[0].kind
	}
	return hits
}

// Start decides the attack: a special, the triple, or an
// ordinary style.
func (m *cerberusMethod) Start(attacker, target *game.Mobile) {
	m.plan = nil
	m.style = styleMagic
	if attacker == nil {
		return
	}
	npc := attacker.AsNPC()
	if npc == nil {
		return
	}
	f := m.state.fightOf(npc)
	if f == nil || f.stopped || target == nil {
		return
	}
	special := f.nextSpecial()
	f.counted()
	player := target.AsPlayer()
	switch special {
	case specialSouls:
		npc.PerformAnimation(m.state.tables.SeqHowl, 0)
		npc.ForceChat(soulsChat)
		if player != nil {
			f.summonSouls(player)
		}
		return
	case specialLava:
		npc.PerformAnimation(m.state.tables.SeqLava, 0)
		npc.ForceChat(lavaChat)
		if player != nil {
			f.spewLava(player)
		}
		return
	case specialTriple:
		m.plan = m.triple(npc, target, f)
		return
	}
	kind := m.state.ordinaryStyle(besideHer(target.Location(), npc))
	npc.PerformAnimation(m.seqFor(kind), 0)
	delay := 0
	if kind != styleMelee {
		delay = m.shoot(npc, target, kind)
	}
	m.plan = []plannedHit{{kind: kind, delay: delay}}
}

// triple is magic now, ranged 2 ticks on, the bite 2
// after that. Each later hit is rolled as it launches,
// so the prayer up at that moment is the one that counts
// (Wiki), and none comes once the fight is over or the
// target has left the arena.
func (m *cerberusMethod) triple(npc *game.NPC, target *game.Mobile, f *fight) []plannedHit {
	npc.PerformAnimation(m.state.tables.SeqMagic, 0)
	magicDelay := m.shoot(npc, target, styleMagic)
	follow := func(kind style) {
		current := m.state.fightOf(npc)
		if current == nil || current.stopped || !target.IsRegistered() ||
			!current.arena.contains(target.Location()) {
			return
		}
		npc.PerformAnimation(m.seqFor(kind), 0)
		delay := 0
		if kind == styleRanged {
			delay = m.shoot(npc, target, styleRanged)
		}
		method := &cerberusMethod{state: m.state, style: kind}
		game.AddPendingHit(capped(game.NewPendingHit(&npc.Mobile, target, method, delay)))
	}
	m.state.later(tripleSpacing, func() { follow(styleRanged) })
	m.state.later(tripleSpacing*2, func() { follow(styleMelee) })
	return []plannedHit{{kind: styleMagic, delay: magicDelay}}
}
