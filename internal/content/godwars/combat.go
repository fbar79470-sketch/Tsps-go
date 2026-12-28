package godwars

// combat.go is Combat.GodWars.js: the captured-spec attack
// method the generals and bodyguards share, engage-on-sight
// in a chamber, and the Armadyl melee denial.

import (
	"strings"

	"osrs-go-server/internal/game"
)

// projectileSpec is one attack's projectile flight.
type projectileSpec struct {
	id                     int
	start, base, perTile   int
	angle, progress        int
	startHeight, endHeight float64
}

// gfxSpec is a graphic on the NPC or the target.
type gfxSpec struct {
	id, height int
	delay      int  // target gfx: cycles, unless impact
	impact     bool // target gfx lands with the projectile
}

// attackSpec is one captured attack (Combat.GodWars attack()).
type attackSpec struct {
	style         game.CombatType
	anim          int
	sound         int
	minHit        int
	maxHit        int // 0 = definition max
	npcGfx        *gfxSpec
	projectile    *projectileSpec
	targetGfx     *gfxSpec
	room          bool
	accuracyAs    *game.CombatType
	alwaysHits    bool
	throughPrayer bool
	say           string
	special       bool
	hitDelay      int // 0 = derive from projectile
}

func stylePtr(style game.CombatType) *game.CombatType { return &style }

// flightCycles is Combat.flightCycles.
func flightCycles(spec *projectileSpec, distance int) int {
	end := spec.base + spec.perTile*distance
	if end <= spec.start+1 {
		return spec.start + 5 + 10*distance
	}
	return end
}

// centreDistance is Projectile.centreOf distance: Chebyshev
// between footprint centres.
func centreDistance(a *game.NPC, b *game.Player) int {
	ca, cb := game.CentreOf(a), game.CentreOf(b)
	return max(abs(ca.X-cb.X), abs(ca.Y-cb.Y))
}

// godWarsMethod is one general/bodyguard combat method: a
// chooser over captured specs.
type godWarsMethod struct {
	game.BaseCombatMethod
	state  *state
	reach  int
	choose func(s *state, npc *game.NPC, target *game.Player) attackSpec
	onHit  func(s *state, hit *game.PendingHit, spec attackSpec)

	chosen    attackSpec
	hasChosen bool
	victims   []*game.Player
}

func (m *godWarsMethod) Type() game.CombatType {
	if !m.hasChosen {
		return game.CombatTypeMelee
	}
	return m.chosen.style
}

func (m *godWarsMethod) AttackDistance(*game.Mobile) int {
	if m.reach > 0 {
		return m.reach
	}
	return 1
}

func (m *godWarsMethod) AccuracyDefenceType(game.CombatType) *game.CombatType {
	if m.hasChosen {
		return m.chosen.accuracyAs
	}
	return nil
}

// roomVictims is Combat.roomVictims: living players in the
// chamber, primary target first.
func (m *godWarsMethod) roomVictims(npc *game.NPC, primary *game.Player) []*game.Player {
	victims := []*game.Player{}
	seen := map[*game.Player]bool{}
	add := func(p *game.Player) {
		if p != nil && !seen[p] && skillLevel(p, game.SkillHitpoints) > 0 {
			seen[p] = true
			victims = append(victims, p)
		}
	}
	add(primary)
	if inst := m.state.instanceOf(npc); inst != nil {
		for _, p := range inst.tia.GetPlayers() {
			add(p)
		}
		return victims
	}
	f := factionForNpc(npc.ID)
	if f == nil || m.state.playersFn == nil {
		return victims
	}
	for _, p := range m.state.playersFn() {
		if p == nil || p.PrivateArea() != nil {
			continue
		}
		if f.room.contains(p.Location()) &&
			max(abs(p.Location().X-npc.Location().X), abs(p.Location().Y-npc.Location().Y)) <= 16 {
			add(p)
		}
	}
	return victims
}

func (m *godWarsMethod) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if npc == nil {
		return
	}
	m.chosen = m.choose(m.state, npc, player)
	m.hasChosen = true
	spec := m.chosen
	attacker.PerformAnimation(spec.anim, 0)
	if spec.npcGfx != nil {
		attacker.PerformGraphic(spec.npcGfx.id, spec.npcGfx.height, 0)
	}
	if spec.sound > 0 {
		areaSound(attacker, spec.sound)
	}
	if spec.say != "" {
		attacker.ForceChat(spec.say)
	}
	m.victims = nil
	if player != nil {
		if spec.room {
			m.victims = m.roomVictims(npc, player)
		} else {
			m.victims = []*game.Player{player}
		}
	}
	for _, victim := range m.victims {
		end := 0
		if spec.projectile != nil {
			end = flightCycles(spec.projectile, centreDistance(npc, victim))
			game.CreateProjectile(npc, victim, spec.projectile.id,
				spec.projectile.start, end, spec.projectile.startHeight, spec.projectile.endHeight).
				WithAngle(spec.projectile.angle).WithProgress(spec.projectile.progress).SendProjectile()
		}
		if spec.targetGfx != nil {
			delay := spec.targetGfx.delay
			if spec.targetGfx.impact {
				delay = end
			}
			victim.Mobile.PerformGraphic(spec.targetGfx.id, spec.targetGfx.height, delay)
		}
	}
}

func (m *godWarsMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if !m.hasChosen {
		m.Start(attacker, target)
	}
	spec := m.chosen
	npc := attacker.AsNPC()
	maxHit := spec.maxHit
	if maxHit == 0 && npc != nil {
		if def, ok := npc.Definition().(interface{ MaxHit() int }); ok {
			maxHit = def.MaxHit()
		}
	}
	victims := m.victims
	if len(victims) == 0 {
		if player := target.AsPlayer(); player != nil {
			victims = []*game.Player{player}
		} else {
			return []*game.PendingHit{game.NewPendingHit(attacker, target, m, 0)}
		}
	}
	hits := make([]*game.PendingHit, 0, len(victims))
	for _, victim := range victims {
		delay := spec.hitDelay
		if delay == 0 && spec.projectile != nil {
			end := flightCycles(spec.projectile, centreDistance(npc, victim))
			delay = game.TicksToLand(end)
		}
		config := game.PendingHitConfig{Delay: delay, BypassProtectionPrayer: spec.throughPrayer}
		if spec.alwaysHits {
			noAccuracy := false
			config.RollAccuracy = &noAccuracy
		}
		if m.onHit != nil {
			after := true
			config.HandleAfterHitEffects = &after
		}
		hit := game.NewPendingHitConfig(attacker, &victim.Mobile, m, config)
		game.ApplyStyleDamage(hit, maxHit, spec.minHit, spec.throughPrayer)
		hits = append(hits, hit)
	}
	return hits
}

func (m *godWarsMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.onHit != nil && m.hasChosen {
		m.onHit(m.state, hit, m.chosen)
	}
}

// instanceOf finds the private chamber an NPC belongs to.
func (s *state) instanceOf(npc *game.NPC) *chamberInstance {
	if mark := s.chamberNPCs[npc]; mark != nil {
		return mark.instance
	}
	return nil
}

// engage is Combat.engage: generals and bodyguards attack on
// sight and never retreat.
func (s *state) engage(player *game.Player, f *faction, npcs []*game.NPC) {
	if player == nil || f == nil {
		return
	}
	ids := map[int]bool{f.general: true}
	for _, id := range f.bodyguards {
		ids[id] = true
	}
	for _, npc := range npcs {
		if npc == nil || !ids[npc.ID] || npc.CurrentHitpoints() <= 0 {
			continue
		}
		if npc.PrivateArea() != player.PrivateArea() {
			continue
		}
		if !game.HasCombatFlag(&npc.Mobile, game.CombatFlagNoRetreat) {
			game.SetCombatFlag(&npc.Mobile, game.CombatFlagNoRetreat, true)
		}
		combat := npc.GetCombat()
		if combat != nil && combat.Target() == nil && !game.InCombat(&npc.Mobile) {
			combat.Attack(&player.Mobile)
		}
	}
}

// deniesMelee is Combat.deniesMelee: Armadyl's army flies too
// high for melee, halberds and salamanders aside.
func (s *state) deniesMelee(attacker, target game.AreaActor, method any) *bool {
	if attacker == nil || target == nil || !attacker.IsPlayer() || target.IsPlayer() {
		return nil
	}
	npc := target.AsNPC()
	if npc == nil {
		return nil
	}
	f := factionForNpc(npc.ID)
	if f == nil || f.key != "armadyl" {
		return nil
	}
	combatMethod, ok := method.(game.CombatMethod)
	if !ok || combatMethod == nil || combatMethod.Type() != game.CombatTypeMelee {
		return nil
	}
	name := strings.ToLower(weaponName(attacker.AsPlayer()))
	if strings.Contains(name, "halberd") || strings.Contains(name, "salamander") {
		return nil
	}
	attacker.AsPlayer().SendMessage(npcName(npc) + " is flying too high for you to attack using melee.")
	denied := false
	return &denied
}
