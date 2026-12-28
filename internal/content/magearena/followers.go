package magearena

import (
	"fmt"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// followers.go is Followers.MageArena.js: Mage Arena II's three
// followers — Justiciar Zachariah (Saradomin), Derwen (Guthix)
// and Porazdir (Zamorak) — summoned by the Enchanted symbol for
// the player who found them.
//
// Each appears at its spawn tile (spawning form + animation for
// the Justiciar/Derwen), then attacks its owner: god-spell casts
// every 6 ticks (Derwen/Porazdir drain Defence/Magic), melee
// beside the target, Derwen's healing energy balls, and the
// Wiki specials (Ice Barrage, Tele Block, Porazdir's energy
// ball, the Justiciar's shock wave) one attack in five — the
// specials' timing is the upstream TSPS choice. Protection
// prayers halve rather than block. Only its own god spell hurts
// a follower; remains drop for the killer only, can't be banked
// and are always lost on death. A follower goes when it dies,
// its owner logs out/dies/leaves the Wilderness, or the symbol's
// locations rotate. No despawn timer (none recorded upstream).

const (
	followerSpawnSound    = 1930
	splashGraphic         = 85
	splashHeight          = 124
	followerAttackSpeed   = 6
	followerSpawnRadius   = 5
	followerCentreOffset  = 1
	followerSize          = 3
	summonFirst           = 2
	summonEvery           = 6
	healerHeal            = 5
	healIntervalTicks     = 10
	watchIntervalTicks    = 5
	specialChance         = 5
	specialLandTicks      = 2
	shockWaveBindTicks    = 8
	boundAttackSpeed      = 3
	barrageMaxHit         = 30
	barrageFreezeTicks    = 32
	barrageGraphic        = 369
	barrageGraphicHeight  = 100
	energyBallMax         = 30
	energyBallRange       = 12
	energyBallMessage     = "Porazdir fires a ball of energy directly linked to his power!"
	teleBlockSeconds      = 120
	teleBlockProtSeconds  = 60
	protectedDamageFactor = 0.5
)

type followerMagic struct {
	anim        int
	gfx         int
	height      int
	sound       int
	splashSound int
	maxHit      int
	drain       int
	message     string
}

type followerCombat struct {
	spawnAnim   int
	spawnTicks  int
	special     string // "shockWave" | "energyBall" | ""
	meleeMaxHit int
	magic       followerMagic
	// Derwen's healer summon/heal projectiles.
	hasSummon  bool
	summonProj int
	healProj   int
}

var followerCombats = map[string]followerCombat{
	"saradomin": {
		spawnAnim: 7964, spawnTicks: 2, special: "shockWave", meleeMaxHit: 43,
		magic: followerMagic{anim: 7962, gfx: 1518, height: 128, sound: 1659, splashSound: 1656, maxHit: 26, drain: -1},
	},
	"guthix": {
		spawnAnim: 7844, spawnTicks: 3, meleeMaxHit: 16,
		hasSummon: true, summonProj: 1512, healProj: 1513,
		magic: followerMagic{anim: 7849, gfx: 1511, height: 96, sound: 1653, splashSound: 227,
			maxHit: 43, drain: game.SkillDefence, message: "You feel weakened."},
	},
	"zamorak": {
		spawnAnim: 0, spawnTicks: 0, special: "energyBall", meleeMaxHit: 16,
		magic: followerMagic{anim: 7841, gfx: 78, height: 0, sound: 1655, splashSound: 227,
			maxHit: 43, drain: game.SkillMagic, message: "You feel your magical powers weaken."},
	},
}

type followerState struct {
	player         *game.Player
	follower       *follower
	combat         followerCombat
	point          int
	attacks        int
	healers        map[*game.NPC]bool
	bound          bool
	teleBlockUntil int64
}

func (s *shared) stateOf(npc *game.NPC) *followerState {
	if npc == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active[npc]
}

func followerAlive(npc *game.NPC) bool {
	return npc != nil && npc.IsRegistered() && npc.CurrentHitpoints() > 0
}

// edgeDistance is tiles from the NPC's footprint to the target,
// 0 when adjacent (upstream edgeDistance: footprint gap - 1,
// so beside reads 0 and overlapping reads -1).
func edgeDistance(npc *game.NPC, target *game.Mobile) int {
	a := npc.Location()
	b := target.Location()
	size := npc.Size()
	if size < 1 {
		size = followerSize
	}
	dx := max(a.X-b.X, 0, b.X-(a.X+size-1))
	dy := max(a.Y-b.Y, 0, b.Y-(a.Y+size-1))
	return max(dx, dy) - 1
}

// besideSide: beside the footprint on a side, not a corner.
func besideSide(npc *game.NPC, target *game.Mobile) bool {
	a := npc.Location()
	b := target.Location()
	size := npc.Size()
	if size < 1 {
		size = followerSize
	}
	inX := b.X >= a.X && b.X < a.X+size
	inY := b.Y >= a.Y && b.Y < a.Y+size
	return edgeDistance(npc, target) == 0 && (inX || inY)
}

// followerOfPlayer is the player's live follower of this god;
// one taken out of the world by something else is forgotten.
func (s *shared) followerOfPlayer(p *game.Player, f *follower) *followerState {
	s.mu.Lock()
	var found *followerState
	var foundNPC *game.NPC
	for npc, state := range s.active {
		if state.player == p && state.follower == f {
			found, foundNPC = state, npc
			break
		}
	}
	s.mu.Unlock()
	if found == nil {
		return nil
	}
	if foundNPC.IsRegistered() {
		return found
	}
	s.dismiss(foundNPC, found)
	return nil
}

// spawnTile is a free 3x3 footprint whose centre is within the
// map's 5-tile circle round the spawn point.
func (s *shared) spawnTile(point [2]int) *game.Location {
	free := func(x, y int) bool {
		for ox := 0; ox < followerSize; ox++ {
			for oy := 0; oy < followerSize; oy++ {
				if s.tileBlocked(game.Location{X: x + ox, Y: y + oy, Z: 0}) {
					return false
				}
			}
		}
		return true
	}
	var tiles []game.Location
	for dx := -followerSpawnRadius; dx <= followerSpawnRadius; dx++ {
		for dy := -followerSpawnRadius; dy <= followerSpawnRadius; dy++ {
			x := point[0] + dx - followerCentreOffset
			y := point[1] + dy - followerCentreOffset
			if dx*dx+dy*dy <= followerSpawnRadius*followerSpawnRadius && free(x, y) {
				tiles = append(tiles, game.Location{X: x, Y: y, Z: 0})
			}
		}
	}
	if len(tiles) == 0 {
		return nil
	}
	tile := tiles[s.rand(len(tiles))]
	return &tile
}

// summon brings the follower in at its spawn tile: one per
// spawn point at a time, one of each per player.
func (s *shared) summon(p *game.Player, f *follower, pointIndex int, tile [2]int) *game.NPC {
	if s.followerOfPlayer(p, f) != nil {
		return nil
	}
	s.mu.Lock()
	for _, state := range s.active {
		if state.point == pointIndex {
			s.mu.Unlock()
			return nil
		}
	}
	s.mu.Unlock()
	npc := s.spawnNPC(f.npcID, game.Location{X: tile[0], Y: tile[1], Z: 0}, p)
	if npc == nil {
		return nil
	}
	if coord := npc.MovementCoordinator(); coord != nil {
		coord.SetRadius(0)
	}
	npc.GetCombat()
	p.GetCombat()
	combat := followerCombats[f.god.key]
	state := &followerState{
		player: p, follower: f, combat: combat, point: pointIndex,
		healers: map[*game.NPC]bool{},
	}
	s.mu.Lock()
	s.active[npc] = state
	s.mu.Unlock()
	s.every(watchIntervalTicks, func() bool { return s.watch(npc) })
	game.SendSound(npc, game.NewSound(followerSpawnSound, 1, 0, 0))
	if f.spawningID != 0 {
		npc.SetNpcTransformationID(f.spawningID)
	}
	if combat.spawnAnim != 0 {
		npc.PerformAnimation(combat.spawnAnim, 0)
	}
	s.later(max(1, combat.spawnTicks), func() {
		if !npc.IsRegistered() {
			return
		}
		if f.spawningID != 0 {
			npc.SetNpcTransformationID(-1)
		}
		if p.IsRegistered() {
			npc.GetCombat().Attack(&p.Mobile)
		}
	})
	return npc
}

func (s *shared) ownerInWilderness(p *game.Player) bool {
	return p != nil && p.IsRegistered() && s.inWilderness(p)
}

// watch dismisses the follower once its owner leaves the
// Wilderness, freeing its spawn point.
func (s *shared) watch(npc *game.NPC) bool {
	state := s.stateOf(npc)
	if state == nil || !npc.IsRegistered() || npc.CurrentHitpoints() <= 0 {
		return false
	}
	if s.ownerInWilderness(state.player) {
		return true
	}
	s.dismiss(npc, state)
	return false
}

func (s *shared) dismiss(npc *game.NPC, state *followerState) {
	s.mu.Lock()
	delete(s.active, npc)
	s.mu.Unlock()
	s.release(state)
	if npc.IsRegistered() {
		s.removeNPC(npc)
	}
}

// release takes its energy balls with it and fades its Tele
// Block if still running (a later one stays).
func (s *shared) release(state *followerState) {
	for healer := range state.healers {
		if healer.IsRegistered() {
			s.removeNPC(healer)
		}
	}
	state.healers = map[*game.NPC]bool{}
	if s.now() < state.teleBlockUntil && game.TeleBlockIsBlocked(state.player) {
		game.TeleBlockRemove(state.player)
	}
	state.teleBlockUntil = 0
}

func drainSkill(target *game.Player, skill int) {
	if target == nil || target.Skills() == nil {
		return
	}
	level := target.Skills().CurrentLevel(skill)
	target.Skills().SetCurrentLevel(skill, max(0, level-(1+level*5/100)), true)
}

// ballTile is Derwen's ball target: 2-4 tiles from the player
// toward him.
func (s *shared) ballTile(npc *game.NPC, target *game.Mobile) game.Location {
	from := target.Location()
	centre := game.CentreOf(npc)
	dx := sign(centre.X - from.X)
	dy := sign(centre.Y - from.Y)
	steps := 2 + s.rand(3)
	return game.Location{X: from.X + dx*steps, Y: from.Y + dy*steps, Z: from.Z}
}

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	default:
		return 0
	}
}

// landingTicks: ticks until a projectile ending at end client
// cycles lands (106 -> 3, 86 -> 2).
func landingTicks(end int) int {
	return max(1, end/30)
}

// summonHealer fires Derwen's energy ball; it heals him while
// both live.
func (s *shared) summonHealer(npc *game.NPC, target *game.Mobile, state *followerState) {
	npc.PerformAnimation(state.combat.magic.anim, 0)
	tile := s.ballTile(npc, target)
	start := game.CentreOf(npc)
	end := 46 + 10*start.Distance(tile)
	game.NewProjectile(start, tile, nil, state.combat.summonProj, 30, end, 100, 20, nil).SendProjectile()
	s.later(landingTicks(end), func() {
		if s.stateOf(npc) == nil || !npc.IsRegistered() {
			return
		}
		ball := s.spawnNPC(energyBallNPCID, tile, state.player)
		if ball == nil {
			return
		}
		if coord := ball.MovementCoordinator(); coord != nil {
			coord.SetRadius(0)
		}
		ball.GetCombat()
		s.mu.Lock()
		state.healers[ball] = true
		s.mu.Unlock()
		s.every(healIntervalTicks, func() bool { return s.heal(npc, ball, state) })
	})
}

func (s *shared) heal(npc, ball *game.NPC, state *followerState) bool {
	alive := func() bool {
		return ball.IsRegistered() && ball.CurrentHitpoints() > 0 &&
			s.stateOf(npc) != nil && npc.IsRegistered() && npc.CurrentHitpoints() > 0
	}
	if !alive() {
		s.mu.Lock()
		delete(state.healers, ball)
		s.mu.Unlock()
		return false
	}
	game.NewProjectile(game.CentreOf(ball), game.CentreOf(npc), npc,
		state.combat.healProj, 0, 106, 10, 220, nil).WithAngle(20).SendProjectile()
	s.later(landingTicks(106), func() {
		if alive() {
			npc.SetHitpoints(min(npc.Definition().Hitpoints(),
				npc.CurrentHitpoints()+healerHeal))
		}
	})
	return true
}

// --- damage rolling ---

type followerAttack struct {
	style  game.CombatType
	maxHit int
	spec   *followerMagic
}

// rollDamage rolls a follower hit: protection prayers don't
// block it but the matching one halves it.
func rollDamage(hit *game.PendingHit, target *game.Mobile, style game.CombatType, maxHit int) {
	game.ApplyStyleDamage(hit, maxHit, 0, true)
	prayer := game.PrayerProtectFromMagic
	if style == game.CombatTypeMelee {
		prayer = game.PrayerProtectFromMelee
	}
	if target != nil && target.AsPlayer() != nil && game.PrayerActive(target, prayer) {
		for _, splat := range hit.Hits() {
			splat.SetDamage(int(float64(splat.Damage()) * protectedDamageFactor))
		}
		hit.UpdateTotalDamage()
	}
}

// magicHit builds a follower magic hit with accuracy and
// protection-prayer handling, as its own casts have.
func (s *shared) magicHit(npc *game.NPC, target *game.Mobile, maxHit int) *game.PendingHit {
	method := &followerMethod{s: s, attack: &followerAttack{
		style: game.CombatTypeMagic, maxHit: maxHit,
	}}
	hit := game.NewPendingHit(npcMobile(npc), target, method, 0)
	rollDamage(hit, target, game.CombatTypeMagic, maxHit)
	return hit
}

func npcMobile(npc *game.NPC) *game.Mobile {
	if npc == nil {
		return nil
	}
	return &npc.Mobile
}

// dragTile is the nearest free tile on a side of the follower,
// toward the player, in the Wilderness.
func (s *shared) dragTile(npc *game.NPC, target *game.Mobile) (game.Location, bool) {
	at := npc.Location()
	size := npc.Size()
	if size < 1 {
		size = followerSize
	}
	from := target.Location()
	var sides []game.Location
	for i := 0; i < size; i++ {
		sides = append(sides,
			game.Location{X: at.X + i, Y: at.Y - 1, Z: at.Z},
			game.Location{X: at.X + i, Y: at.Y + size, Z: at.Z},
			game.Location{X: at.X - 1, Y: at.Y + i, Z: at.Z},
			game.Location{X: at.X + size, Y: at.Y + i, Z: at.Z})
	}
	var best game.Location
	found := false
	for _, tile := range sides {
		if s.tileBlocked(tile) {
			continue
		}
		if wild := s.wilderness(); wild != nil && !wild.IsInLocation(tile) {
			continue
		}
		if !found || tile.Distance(from) < best.Distance(from) {
			best, found = tile, true
		}
	}
	return best, found
}

// iceBarrage at the tile the player stood on: dodged by
// leaving it.
func (s *shared) iceBarrage(npc *game.NPC, target *game.Mobile) {
	npc.PerformAnimation(npc.GetAttackAnim(target), 0)
	aimed := target.Location()
	s.later(specialLandTicks, func() {
		if s.stateOf(npc) == nil || !followerAlive(npc) ||
			!target.IsRegistered() || target.Location() != aimed {
			return
		}
		hit := s.magicHit(npc, target, barrageMaxHit)
		target.GetCombat().HitQueue().AddPendingHit(hit, s.now())
		if !hit.IsAccurate() {
			target.PerformGraphic(splashGraphic, splashHeight, 0)
			return
		}
		target.PerformGraphic(barrageGraphic, barrageGraphicHeight, 0)
		game.FreezeTicks(target, barrageFreezeTicks, nil, npcMobile(npc), "ice")
	})
}

// teleBlockSpecial: 2 minutes, 1 with Protect from Magic,
// fading when the follower dies.
func (s *shared) teleBlockSpecial(npc *game.NPC, target *game.Mobile, state *followerState) {
	npc.PerformAnimation(npc.GetAttackAnim(target), 0)
	s.later(specialLandTicks, func() {
		player := target.AsPlayer()
		if s.stateOf(npc) == nil || !followerAlive(npc) || player == nil ||
			!target.IsRegistered() || game.TeleBlockIsBlocked(player) {
			return
		}
		if !s.magicHit(npc, target, 0).IsAccurate() {
			target.PerformGraphic(splashGraphic, splashHeight, 0)
			return
		}
		seconds := game.TeleBlockApplySeconds(player, npcName(npc),
			teleBlockSeconds, teleBlockProtSeconds)
		state.teleBlockUntil = s.now() + int64(seconds)*1000/game.TickRateMs
	})
}

func npcName(npc *game.NPC) string {
	// Definition name for the Tele Block line; the follower
	// names are known by id.
	switch npc.ID {
	case 7858:
		return "Justiciar Zachariah"
	case 7859:
		return "Derwen"
	case 7860:
		return "Porazdir"
	}
	return "Kolodion"
}

// energyBallSpecial: through prayer, up to 30 up close and
// nothing from 12 tiles.
func (s *shared) energyBallSpecial(npc *game.NPC, target *game.Mobile) {
	npc.PerformAnimation(followerCombats["zamorak"].magic.anim, 0)
	if player := target.AsPlayer(); player != nil {
		player.SendMessage(energyBallMessage)
	}
	s.later(specialLandTicks, func() {
		if s.stateOf(npc) == nil || !followerAlive(npc) || !target.IsRegistered() {
			return
		}
		distance := edgeDistance(npc, target) + 1
		if distance >= energyBallRange {
			return
		}
		capHit := int(float64(energyBallMax*(energyBallRange-distance))/(energyBallRange-1) + 0.5)
		lo := capHit / 2
		damage := lo + s.rand(capHit-lo+1)
		target.GetCombat().HitQueue().AddPendingDamage(
			[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	})
}

// shockWave at the player's tile: still there, they're pulled
// beside him and bound.
func (s *shared) shockWave(npc *game.NPC, target *game.Mobile, state *followerState) {
	npc.PerformAnimation(npc.GetAttackAnim(target), 0)
	aimed := target.Location()
	s.later(specialLandTicks, func() {
		if s.stateOf(npc) == nil || !followerAlive(npc) ||
			!target.IsRegistered() || target.Location() != aimed {
			return
		}
		tile, ok := s.dragTile(npc, target)
		if !ok {
			return
		}
		target.SetLocation(tile)
		empty := ""
		game.FreezeTicks(target, shockWaveBindTicks, &empty, npcMobile(npc), "bind")
		if !target.GetTimers().Has(game.TimerKeyFreeze) {
			return
		}
		state.bound = true
		s.later(shockWaveBindTicks, func() { state.bound = false })
	})
}

func (s *shared) magicAttack(npc *game.NPC, state *followerState) *followerAttack {
	spec := state.combat.magic
	npc.PerformAnimation(spec.anim, 0)
	return &followerAttack{style: game.CombatTypeMagic, maxHit: spec.maxHit, spec: &spec}
}

// meleeOrMagic: melee only beside the target, on a side
// (bound, always; otherwise half the time), else the god spell.
func (s *shared) meleeOrMagic(npc *game.NPC, target *game.Mobile, state *followerState) *followerAttack {
	if besideSide(npc, target) && (state.bound || s.rand(2) == 0) {
		npc.PerformAnimation(npc.GetAttackAnim(target), 0)
		return &followerAttack{style: game.CombatTypeMelee, maxHit: state.combat.meleeMaxHit}
	}
	return s.magicAttack(npc, state)
}

// chooseAttack: Derwen's summon on its turn; otherwise, while
// not bound, a special one time in five; otherwise melee or
// the god spell. Nil means no hit this attack.
func (s *shared) chooseAttack(npc *game.NPC, target *game.Mobile, state *followerState) *followerAttack {
	state.attacks++
	if state.combat.hasSummon && state.attacks >= summonFirst &&
		(state.attacks-summonFirst)%summonEvery == 0 {
		s.summonHealer(npc, target, state)
		return nil
	}
	if !state.bound && s.rand(specialChance) == 0 {
		options := []string{"barrage"}
		if player := target.AsPlayer(); player == nil || !game.TeleBlockIsBlocked(player) {
			options = append(options, "teleBlock")
		}
		if state.combat.special != "" {
			options = append(options, state.combat.special)
		}
		switch options[s.rand(len(options))] {
		case "barrage":
			s.iceBarrage(npc, target)
		case "teleBlock":
			s.teleBlockSpecial(npc, target, state)
		case "shockWave":
			s.shockWave(npc, target, state)
		case "energyBall":
			s.energyBallSpecial(npc, target)
		}
		return nil
	}
	return s.meleeOrMagic(npc, target, state)
}

// followerMethod is the followers' combat method (per-attack
// instance, singleton false upstream).
type followerMethod struct {
	game.BaseCombatMethod
	s      *shared
	attack *followerAttack
}

func (m *followerMethod) Type() game.CombatType {
	if m.attack != nil {
		return m.attack.style
	}
	return game.CombatTypeMagic
}

func (m *followerMethod) AttackDistance(*game.Mobile) int { return 10 }

func (m *followerMethod) AttackSpeed(attacker *game.Mobile) int {
	// The fast sword only for a bound player still beside him.
	if attacker != nil {
		if npc := attacker.AsNPC(); npc != nil {
			if state := m.s.stateOf(npc); state != nil && state.bound {
				if target := attacker.GetCombat().Target(); target != nil &&
					besideSide(npc, target) {
					return boundAttackSpeed
				}
			}
		}
	}
	return followerAttackSpeed
}

func (m *followerMethod) Start(attacker, target *game.Mobile) {
	m.attack = nil
	if attacker == nil || target == nil {
		return
	}
	npc := attacker.AsNPC()
	if npc == nil {
		return
	}
	if state := m.s.stateOf(npc); state != nil {
		m.attack = m.s.chooseAttack(npc, target, state)
	}
}

func (m *followerMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.attack == nil {
		return nil
	}
	hit := game.NewPendingHit(attacker, target, m, 1)
	rollDamage(hit, target, m.attack.style, m.attack.maxHit)
	if m.attack.style == game.CombatTypeMagic && m.attack.spec != nil {
		spec := m.attack.spec
		if hit.IsAccurate() {
			target.PerformGraphic(spec.gfx, spec.height, 30)
			game.SendSound(target, game.NewSound(spec.sound, 1, 30, 0))
		} else {
			target.PerformGraphic(splashGraphic, splashHeight, 30)
			game.SendSound(target, game.NewSound(spec.splashSound, 1, 30, 0))
		}
	}
	return []*game.PendingHit{hit}
}

func (m *followerMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.attack == nil || m.attack.spec == nil || hit == nil || !hit.IsAccurate() {
		return
	}
	spec := m.attack.spec
	if spec.drain < 0 {
		return
	}
	player := hit.Target().AsPlayer()
	if player == nil {
		return
	}
	drainSkill(player, spec.drain)
	player.SendMessage(spec.message)
}

// --- hooks ---

// godSpellOnly: only its own god spell hurts a follower
// (upstream onNpcHitModify; Go rides OnCombatHitDamage, the
// spell read from the attacker's cast state).
func (s *shared) godSpellOnly(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	state := s.stateOf(event.Target.AsNPC())
	if state == nil {
		return
	}
	spellID := 0
	if attacker := event.Attacker.AsPlayer(); attacker != nil {
		if spell := spellOf(attacker); spell != nil {
			spellID = spell.SpellID()
		}
	}
	if spellID != state.follower.god.spellID {
		if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
			damage.SetDamage(0)
		}
	}
}

var remainsNames = map[int]string{
	21797: "Justiciar's hand",
	21798: "Ent's roots",
	21799: "Demon's heart",
}

// remainsDrop: its remains only for an owner who doesn't
// already carry them; the drop is announced as live.
func (s *shared) remainsDrop(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil || event.Killer == nil {
		return
	}
	state := s.stateOf(event.NPC)
	if state == nil {
		return
	}
	f := state.follower
	index := -1
	for i, drop := range event.Drops {
		if drop.ItemID == f.remainsID {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	if carriesRemains(event.Killer, f) {
		event.Drops = append(event.Drops[:index], event.Drops[index+1:]...)
		return
	}
	name := event.Killer.ItemName(f.remainsID)
	if name == "" {
		name = remainsNames[f.remainsID]
	}
	event.Killer.SendMessage(fmt.Sprintf("<col=ef1020>Untradeable drop: %s</col>", name))
}

// followerDied: forgotten a tick later, so the drop handlers
// on this same event still see its state.
func (s *shared) followerDied(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	state := s.stateOf(event.NPC)
	if state == nil {
		return
	}
	s.release(state)
	npc := event.NPC
	s.later(1, func() {
		s.mu.Lock()
		delete(s.active, npc)
		s.mu.Unlock()
	})
}

// dismissFor removes the player's followers (logout, death,
// locations moved). One already dying is left to its death.
func (s *shared) dismissFor(p *game.Player) {
	s.mu.Lock()
	type entry struct {
		npc   *game.NPC
		state *followerState
	}
	var entries []entry
	for npc, state := range s.active {
		if state.player == p && npc.CurrentHitpoints() > 0 {
			entries = append(entries, entry{npc, state})
		}
	}
	s.mu.Unlock()
	for _, e := range entries {
		s.dismiss(e.npc, e.state)
	}
}

func (s *shared) refuseBank(event *plugins.CanBankItemEvent) {
	if event != nil && followerByRemains(event.Item.ID()) != nil {
		allow := false
		event.Allow = &allow
	}
}

func (s *shared) loseOnDeath(event *plugins.ShouldKeepItemOnDeathEvent) {
	if event != nil && followerByRemains(event.Item.ID()) != nil {
		keep := false
		event.Keep = &keep
	}
}

func (s *shared) remainsDestroyPrompt(payload any) {
	prompt, ok := payload.(map[string]any)
	if !ok {
		return
	}
	id, _ := prompt["itemId"].(int)
	if f := followerByRemains(id); f != nil {
		prompt["warning"] = fmt.Sprintf(
			"You will have to locate and defeat the %s again.", f.destroyBeing)
	}
}

func (s *shared) registerFollowers(api *plugins.Api) {
	for i := range followers {
		f := &followers[i]
		api.RegisterNpcCombatMethodProvider([]int{f.npcID},
			func(*game.NPC) any { return &followerMethod{s: s} }, false)
	}
	api.OnCombatHitDamage(s.godSpellOnly)
	api.OnCustomEvent("npc-drops:roll", s.remainsDrop)
	api.OnNpcDeath(s.followerDied)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.dismissFor(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil {
			s.dismissFor(event.Player)
		}
	})
	api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
		if event != nil {
			s.dismissFor(event.Victim)
		}
	})
	api.OnCanBankItem(s.refuseBank)
	api.OnShouldKeepItemOnDeath(s.loseOnDeath)
	api.OnCustomEvent("destroy-item:prompt", s.remainsDestroyPrompt)
}
