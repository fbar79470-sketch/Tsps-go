package castlewars

// Castle Wars bot roles (Bots.CastleWars.js createBotTree and
// its actions): the per-role selector priority lists and the
// actions they run — combat targeting with engage/leash
// ranges, the flag cycle, escort, guard/doorman/side-doorman
// posts, battlements, catapult fire, bandage supply/healing,
// practice scorer/defender behaviour and the attacker door
// push. Worker A (bots.go) owns botState, spawning, loadouts
// and the tick driver; worker B (bots_routes.go) owns route
// tables and the route runner. This file only decides what a
// bot does this tick.
//
// Named gaps against upstream, from the A/B contract surface:
//   - runBotRoute reports busy-or-not, so a stuck route reads
//     as a finished one; the end-of-route actions (capture,
//     score, hold) are the fallback either way.
//   - Flag "back" folds into "out" (the route runner resumes
//     on the bot's floor) and field carriers use
//     flagHomeRoute; post returns run worker B's post routes
//     when off-floor or far, else walk.
//   - Supply stocking gives the item directly in the respawn
//     room instead of walking to the table object (upstream's
//     rock table ids are the rune-pouch tables in Go's supply
//     data, so the item is named directly either way).
//   - canEngage has no combat-range/LOS engine seam: the
//     walk-line check reads the supplies tileBlocked seam and
//     fails open when it is unwired.
//   - One shared click throttle (botState.nextClickCycle)
//     stands in for upstream's per-action timers; the scorer
//     crossbow/shield re-equip is worker A's loadout job.
//   - The defender hold deadline rides nextWanderCycle, the
//     one unused cycle field for that role.

import (
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Engagement ranges (tiles) and supply targets, transcribed
// from Bots.CastleWars.js.
const (
	botAttackerEngageRange = 4
	botAttackerLeash       = 8
	botGuardEngageRange    = 10
	botGuardLeash          = 12
	botGuardHoldRange      = 3
	botDoormanEngageRange  = 7
	botDoormanLeash        = 10
	botDoormanClearRadius  = 2
	botDroppedFlagRadius   = 10
	botRecoverFlagRadius   = 8
	botEscortRadius        = 16
	botEscortEngageRange   = 6
	botEscortStandRange    = 2
	botArcherEngageRange   = 12
	botArcherLeash         = 4
	botBandageTarget       = 8
	botRockTarget          = 14
	botBandageCarrierReach = 3
	botCatapultRadius      = 2
	botCatapultHoldRange   = 9
	botDefenderBaseRange   = 16
	botScorerEngageRange   = 10
)

// Heal thresholds (fractions of max Hitpoints).
const (
	botBandageHealBelow = 0.75
	botBandageSelfBelow = 0.4
)

// Click throttles in ticks (upstream milliseconds at 0.6s a
// tick, rounded up): flag/door/bandage/stand/table.
const (
	botFlagClickTicks     = 2 // 1200ms
	botRoleDoorClickTicks = 4 // 2000ms
	botBandageTicks       = 3 // 1800ms
	botStandRetryTicks    = 5 // 3000ms
	botTableClickTicks    = 2 // 700ms
	botDefenderHoldTicks  = 4 // 2200ms
	botPracticeCombatMs   = 2500
	botPracticeCooldown   = 6000
)

// Flag cycle modes (upstream FLAG_MODE).
const (
	botFlagOut  = "out"
	botFlagHome = "home"
	botFlagBack = "back"
)

// botChebyshev is the tile distance bots measure in.
func botChebyshev(a, b game.Location) int {
	return maxInt(abs(a.X-b.X), abs(a.Y-b.Y))
}

// botClickReady throttles an action through the shared
// nextClickCycle: true (and re-armed) when the wait is over.
func (s *state) botClickReady(st *botState, ticks int64) bool {
	if s.cycle() < st.nextClickCycle {
		return false
	}
	st.nextClickCycle = s.cycle() + ticks
	return true
}

// botWalk walks p toward loc and reports the tick spent.
func (s *state) botWalk(p *game.Player, st *botState, loc game.Location) bool {
	walkBotTowards(s, p, st, loc)
	return true
}

// botReturnViaRoute returns to post: worker B's transcribed
// post route when off-floor, far, or already running it (the
// climb/barrier steps walkBotTowards cannot do), else a walk.
func (s *state) botReturnViaRoute(p *game.Player, st *botState,
	post game.Location, route []routeStep) bool {
	if len(st.route) > 0 || p.Location().Z != post.Z ||
		botChebyshev(p.Location(), post) > 12 {
		if s.botRunRoute(p, st, route) {
			return true
		}
		if p.Location().Z != post.Z {
			return true // stuck off-floor; retry next tick
		}
	}
	return s.botWalk(p, st, post)
}

// botRunRoute runs route to completion across ticks: true
// while the runner is busy, false once it reports done (or
// stuck — see the file header). An empty route is done.
func (s *state) botRunRoute(p *game.Player, st *botState, route []routeStep) bool {
	if len(route) == 0 {
		return false
	}
	if len(st.route) == 0 {
		beginRoute(st, route)
	}
	if runBotRoute(s, p, st) {
		return true
	}
	st.route = nil
	return false
}

// botFlagDropLoc is where t's dropped standard lies.
func (s *state) botFlagDropLoc(t team) game.Location {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flagDropLoc[t]
}

// botHitpoints is p's current/max Hitpoints.
func botHitpoints(p *game.Player) (int, int) {
	skills := p.Skills()
	return skills.CurrentLevel(game.SkillHitpoints),
		skills.MaxLevel(game.SkillHitpoints)
}

// botIsEnemy reports whether other is a live opponent of p's
// team in the same private area.
func (s *state) botIsEnemy(p, other *game.Player, t team) bool {
	if other == nil || other == p {
		return false
	}
	if hp, _ := botHitpoints(other); hp <= 0 {
		return false
	}
	otherTeam := s.teamOf(other)
	if otherTeam == teamNone || otherTeam == t {
		return false
	}
	return other.PrivateArea() == p.PrivateArea()
}

// botWalkLineBlocked samples the straight tile line to the
// target through the tileBlocked seam (the river, a castle
// wall); unwired, nothing blocks.
func (s *state) botWalkLineBlocked(p, target *game.Player) bool {
	from, to := p.Location(), target.Location()
	if from.Z != to.Z {
		return true
	}
	steps := botChebyshev(from, to)
	if steps <= 1 {
		return false
	}
	blocked := s.sup().tileBlocked
	if blocked == nil {
		return false
	}
	for i := 1; i < steps; i++ {
		loc := game.Location{
			X: from.X + (to.X-from.X)*i/steps,
			Y: from.Y + (to.Y-from.Y)*i/steps,
			Z: from.Z,
		}
		if blocked(loc, p) {
			return true
		}
	}
	return false
}

// botCanEngage reports whether chasing target is sensible:
// adjacent, or on an unclipped walk line. Melee bots pacing
// the river bank forever is what this prevents; the role
// route does the crossing instead.
func (s *state) botCanEngage(p, target *game.Player) bool {
	if botChebyshev(p.Location(), target.Location()) <= 1 &&
		p.Location().Z == target.Location().Z {
		return true
	}
	return !s.botWalkLineBlocked(p, target)
}

// botNearestEnemy is the nearest enemy on p's floor within
// maxDistance (Chebyshev) matching filter (nil = any).
// Enemies behind a clipped walk line are skipped.
func (s *state) botNearestEnemy(p *game.Player, t team, maxDistance int,
	filter func(*game.Player) bool) *game.Player {
	loc := p.Location()
	var best *game.Player
	bestDistance := maxDistance + 1
	for _, other := range s.participants() {
		if !s.botIsEnemy(p, other, t) || other.Location().Z != loc.Z {
			continue
		}
		if filter != nil && !filter(other) {
			continue
		}
		distance := botChebyshev(loc, other.Location())
		if distance >= bestDistance || !s.botCanEngage(p, other) {
			continue
		}
		best, bestDistance = other, distance
	}
	return best
}

// botNearestEnemyCarrier is an enemy standard carrier in
// range; they break the flag standoff.
func (s *state) botNearestEnemyCarrier(p *game.Player, t team, maxDistance int,
	filter func(*game.Player) bool) *game.Player {
	return s.botNearestEnemy(p, t, maxDistance, func(other *game.Player) bool {
		return s.cwCarriedFlagTeam(other) != teamNone &&
			(filter == nil || filter(other))
	})
}

// botPlayerOfMobile maps a combat mobile back to its
// participant player, or nil.
func (s *state) botPlayerOfMobile(m *game.Mobile) *game.Player {
	if m == nil {
		return nil
	}
	for _, other := range s.participants() {
		if &other.Mobile == m {
			return other
		}
	}
	return nil
}

// botCurrentEnemyTarget is the current combat target when it
// is still a live enemy inside the role's leash of anchor
// (p's own tile when anchor is nil).
func (s *state) botCurrentEnemyTarget(p *game.Player, t team,
	anchor *game.Location, leash int) *game.Player {
	target := s.botPlayerOfMobile(p.GetCombat().Target())
	if target == nil || !s.botIsEnemy(p, target, t) {
		return nil
	}
	if target.Location().Z != p.Location().Z || !s.botCanEngage(p, target) {
		return nil
	}
	origin := p.Location()
	if anchor != nil {
		origin = *anchor
	}
	if botChebyshev(target.Location(), origin) > leash {
		return nil
	}
	return target
}

// botAttackEnemies attacks the nearest reachable enemy (a
// carrier in range takes priority, switching off the current
// fight), or keeps the current fight going. False when
// nobody is in range.
func (s *state) botAttackEnemies(p *game.Player, st *botState, t team,
	engageRange int, anchor *game.Location, leash int) bool {
	current := s.botCurrentEnemyTarget(p, t, anchor, leash)
	carrier := s.botNearestEnemyCarrier(p, t, engageRange, nil)
	if current != nil {
		if carrier == nil || carrier == current {
			return true
		}
		p.GetCombat().Reset()
	} else if p.GetCombat().Target() != nil {
		p.GetCombat().Reset()
	}
	target := carrier
	if target == nil {
		target = s.botNearestEnemy(p, t, engageRange, nil)
	}
	if target == nil {
		return false
	}
	p.GetCombat().Attack(&target.Mobile)
	return true
}

// botAttackTarget attacks one chosen target.
func (s *state) botAttackTarget(p, target *game.Player) bool {
	if target == nil {
		return false
	}
	p.GetCombat().Attack(&target.Mobile)
	return true
}

// --- Supplies and bandages ----------------------------------

// botTakeSupply stocks itemID up to target while standing in
// the respawn room (see the file header on tables).
func (s *state) botTakeSupply(p *game.Player, st *botState, t team,
	itemID, target int, message string) bool {
	if !teams[t].respawnBounds.Inside(p.Location()) {
		return false
	}
	if p.Inventory().GetAmount(itemID) >= target ||
		p.Inventory().GetFreeSlots() == 0 {
		return false
	}
	if s.botClickReady(st, botTableClickTicks) {
		s.giveSupply(p, itemID, 5, message)
	}
	return true
}

func (s *state) botTakeBandages(p *game.Player, st *botState, t team) bool {
	return s.botTakeSupply(p, st, t, itemBandages, botBandageTarget,
		"You get some bandages.")
}

func (s *state) botTakeRocks(p *game.Player, st *botState, t team) bool {
	return s.botTakeSupply(p, st, t, itemRock, botRockTarget,
		"You get a rock.")
}

// botBandageChoice picks who p bandages: the most hurt
// teammate in reach (the flag bearer first, from a step
// further), else p itself when critical. Nil when nobody
// qualifies.
func (s *state) botBandageChoice(p *game.Player, t team) *game.Player {
	if p.Inventory().GetAmount(itemBandages) <= 0 {
		return nil
	}
	loc := p.Location()
	var best *game.Player
	bestScore := 0
	for _, other := range s.participants() {
		if other == p || s.teamOf(other) != t ||
			other.PrivateArea() != p.PrivateArea() ||
			other.Location().Z != loc.Z {
			continue
		}
		carrying := s.cwCarriedFlagTeam(other) != teamNone
		reach := 2
		if carrying {
			reach = botBandageCarrierReach
		}
		if botChebyshev(loc, other.Location()) > reach {
			continue
		}
		current, max := botHitpoints(other)
		if max <= 0 || float64(current)/float64(max) > botBandageHealBelow {
			continue
		}
		score := max - current
		if carrying {
			score += max
		}
		if score > bestScore {
			best, bestScore = other, score
		}
	}
	if best != nil {
		return best
	}
	current, max := botHitpoints(p)
	if max > 0 && float64(current)/float64(max) <= botBandageSelfBelow {
		return p
	}
	return nil
}

// botBandageTeammate bandages the chosen teammate (or self),
// throttled.
func (s *state) botBandageTeammate(p *game.Player, st *botState, t team) bool {
	choice := s.botBandageChoice(p, t)
	if choice == nil || !s.botClickReady(st, botBandageTicks) {
		return false
	}
	return s.useBandageOn(p, choice)
}

// --- Flag handling ------------------------------------------

// botReserveFlagSpace makes room to stow weapon and shield
// by dropping replenishable arena supplies.
func botReserveFlagSpace(p *game.Player) bool {
	needed := 0
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot} {
		if p.Equipment().ItemAt(slot).ID() > 0 {
			needed++
		}
	}
	inv := p.Inventory()
	for _, id := range []int{itemBandages, itemExplosivePotion,
		itemBucketOfWater, itemBarricade} {
		for inv.GetFreeSlots() < needed && inv.Contains(id) {
			inv.Delete(id, 1)
		}
	}
	return inv.GetFreeSlots() >= needed
}

// botRecoverOwnFlag returns a loose own standard inside the
// castle; it heads every role's selector.
func (s *state) botRecoverOwnFlag(p *game.Player, st *botState, t team) bool {
	if s.cwFlagStateOf(t) != flagDropped || !cwInsideCastle(p.Location(), t) {
		return false
	}
	drop := s.botFlagDropLoc(t)
	if drop.Z != p.Location().Z ||
		botChebyshev(drop, p.Location()) > botRecoverFlagRadius {
		return false
	}
	if botChebyshev(drop, p.Location()) > 1 {
		return s.botWalk(p, st, drop)
	}
	if s.botClickReady(st, botFlagClickTicks) {
		p.GetCombat().Reset()
		s.cwPickupDroppedFlag(p, t)
	}
	return true
}

// botTeamFlagCarrier is the teammate carrying the enemy
// standard, or nil.
func (s *state) botTeamFlagCarrier(t team) *game.Player {
	enemy := t.opposing()
	for _, other := range s.participants() {
		if s.teamOf(other) == t && s.cwCarriedFlagTeam(other) == enemy {
			return other
		}
	}
	return nil
}

// botCarrierThreat is the enemy most dangerous to the
// carrier: their attacker first, else the nearest one.
func (s *state) botCarrierThreat(p *game.Player, t team,
	carrier *game.Player, engageRange int) *game.Player {
	if attacker := s.botPlayerOfMobile(carrier.GetCombat().Attacker()); attacker != nil &&
		s.botIsEnemy(p, attacker, t) && s.botCanEngage(p, attacker) {
		return attacker
	}
	carrierLoc := carrier.Location()
	var best *game.Player
	bestDistance := engageRange + 1
	for _, other := range s.participants() {
		if !s.botIsEnemy(p, other, t) || other.Location().Z != carrierLoc.Z {
			continue
		}
		distance := botChebyshev(other.Location(), carrierLoc)
		if distance >= bestDistance || !s.botCanEngage(p, other) {
			continue
		}
		best, bestDistance = other, distance
	}
	return best
}

// botEscortFlagCarrier walks with a teammate carrying the
// enemy standard and fights whoever closes in.
func (s *state) botEscortFlagCarrier(p *game.Player, st *botState, t team) bool {
	if s.cwCarriedFlagTeam(p) != teamNone {
		return false
	}
	carrier := s.botTeamFlagCarrier(t)
	if carrier == nil || carrier == p {
		return false
	}
	loc, carrierLoc := p.Location(), carrier.Location()
	if loc.Z != carrierLoc.Z || botChebyshev(loc, carrierLoc) > botEscortRadius {
		return false
	}
	threat := s.botCarrierThreat(p, t, carrier, botEscortEngageRange)
	if threat == nil {
		threat = s.botCurrentEnemyTarget(p, t, &carrierLoc, botEscortEngageRange)
	}
	if threat != nil {
		return s.botAttackTarget(p, threat)
	}
	if botChebyshev(loc, carrierLoc) > botEscortStandRange {
		return s.botWalk(p, st, carrierLoc)
	}
	return true
}

// botPracticeState is the bot's practice tool state, created
// on first use.
func (s *state) botPracticeState(st *botState) *practiceState {
	if st.practice == nil {
		st.practice = &practiceState{role: string(st.role)}
	}
	return st.practice
}

// botPracticeCtx is one practice-tool tick's inputs; the NPC
// list is the live barricades.
func (s *state) botPracticeCtx(p *game.Player) practiceCtx {
	m := s.mech()
	m.mu.Lock()
	npcs := make([]*game.NPC, 0, len(m.barricades))
	for npc := range m.barricades {
		npcs = append(npcs, npc)
	}
	m.mu.Unlock()
	return practiceCtx{player: p, nowMs: time.Now().UnixMilli(), npcs: npcs}
}

// botScorerTools runs the scorer's barricade tools toward
// goal: clear a blocking barricade, and drop a defensive one
// behind a pursuer. True while a tool is working.
func (s *state) botScorerTools(p *game.Player, st *botState, t team,
	goal game.Location) bool {
	practice := s.botPracticeState(st)
	practice.goal = &goal
	ctx := s.botPracticeCtx(p)
	if s.cwCarriedFlagTeam(p) == teamNone {
		target := s.botNearestEnemyCarrier(p, t, botScorerEngageRange, nil)
		if target == nil {
			target = s.botNearestEnemy(p, t, botScorerEngageRange, nil)
		}
		if target != nil &&
			s.practiceScorerDefence(ctx, practice, target) == practiceRunning {
			return true
		}
	}
	return s.practiceScorerTools(ctx, practice) == practiceRunning
}

// botFlagCycle is the whole flag loop: out to the enemy
// standard, capture it (or pick a dropped one up), carry it
// home and score at the own stand, then go again. A scorer
// whose teammate has the standard escorts or holds at the
// enemy stand instead of parking on it.
func (s *state) botFlagCycle(p *game.Player, st *botState, t team) bool {
	enemy := t.opposing()
	if st.flagMode == "" {
		st.flagMode = botFlagOut
	}
	switch st.flagMode {
	case botFlagHome:
		if s.cwCarriedFlagTeam(p) == teamNone {
			// Died, or the flag went home: start again.
			st.flagMode, st.route = botFlagOut, nil
			return true
		}
		stand := teams[t].standLocation
		if st.role == roleScorer && s.botScorerTools(p, st, t, stand) {
			return true
		}
		if p.Location().Z == stand.Z && botChebyshev(p.Location(), stand) <= 1 {
			if s.botClickReady(st, botStandRetryTicks) {
				s.cwReturnCarriedFlag(p)
			}
			if s.cwCarriedFlagTeam(p) == teamNone {
				st.flagMode, st.route = botFlagBack, nil
			}
			return true
		}
		s.botRunRoute(p, st, flagHomeRoute(t))
		return true
	case botFlagBack:
		if s.cwCarriedFlagTeam(p) != teamNone {
			st.flagMode, st.route = botFlagHome, nil
			return true
		}
		// The descent folds into the next out run (header).
		st.flagMode, st.route = botFlagOut, nil
		return true
	}

	// Out.
	if s.cwCarriedFlagTeam(p) != teamNone {
		// Enemy flag captured, or own flag picked up mid-raid;
		// the own stand sorts scoring from returning.
		st.flagMode, st.route = botFlagHome, nil
		return true
	}
	if st.role == roleScorer && s.cwFlagStateOf(enemy) == flagCarried {
		if carrier := s.botTeamFlagCarrier(t); carrier != nil && carrier != p &&
			p.Location().Z == teams[enemy].standLocation.Z &&
			s.botEscortFlagCarrier(p, st, t) {
			st.route = nil
			return true
		}
		// Hold at the enemy stand until it offers a flag again.
		stand := teams[enemy].standLocation
		if p.Location().Z != stand.Z || botChebyshev(p.Location(), stand) > 1 {
			s.botRunRoute(p, st, flagOutRoute(t))
		}
		return true
	}
	stand := teams[enemy].standLocation
	if st.role == roleScorer && s.botScorerTools(p, st, t, stand) {
		return true
	}
	if p.Location().Z != stand.Z || botChebyshev(p.Location(), stand) > 1 {
		s.botRunRoute(p, st, flagOutRoute(t))
		return true
	}
	// At the enemy stand: an own standard dropped nearby is
	// fetched first, then the enemy standard is taken.
	if s.cwFlagStateOf(t) == flagDropped {
		drop := s.botFlagDropLoc(t)
		if drop.Z == p.Location().Z &&
			botChebyshev(drop, stand) <= botDroppedFlagRadius {
			if botChebyshev(drop, p.Location()) > 1 {
				return s.botWalk(p, st, drop)
			}
			if s.botClickReady(st, botFlagClickTicks) && botReserveFlagSpace(p) {
				s.cwPickupDroppedFlag(p, t)
			}
			return true
		}
	}
	if s.botClickReady(st, botStandRetryTicks) && botReserveFlagSpace(p) {
		switch s.cwFlagStateOf(enemy) {
		case flagSafe:
			s.cwCaptureFlag(p, enemy)
		case flagDropped:
			drop := s.botFlagDropLoc(enemy)
			if drop.Z == p.Location().Z &&
				botChebyshev(drop, stand) <= botDroppedFlagRadius {
				if botChebyshev(drop, p.Location()) > 1 {
					return s.botWalk(p, st, drop)
				}
				s.cwPickupDroppedFlag(p, enemy)
			}
		}
	}
	if s.cwCarriedFlagTeam(p) != teamNone {
		st.flagMode, st.route = botFlagHome, nil
	}
	return true
}

// botCarryEnemyFlagHome carries a recovered enemy standard
// home along the flag route and scores it.
func (s *state) botCarryEnemyFlagHome(p *game.Player, st *botState, t team) bool {
	if s.cwCarriedFlagTeam(p) != t.opposing() {
		// Scored, died, or it went home: re-gear (the weapon
		// was stowed to pick the flag up) and resume.
		st.route, st.equipped = nil, false
		return false
	}
	stand := teams[t].standLocation
	if p.Location().Z == stand.Z && botChebyshev(p.Location(), stand) <= 1 {
		if s.botClickReady(st, botStandRetryTicks) {
			s.cwReturnCarriedFlag(p)
		}
		return true
	}
	s.botRunRoute(p, st, flagHomeRoute(t))
	return true
}

// botRecoverEnemyFlag picks up a loose enemy standard in
// reach, or carries one already in hand home.
func (s *state) botRecoverEnemyFlag(p *game.Player, st *botState, t team) bool {
	enemy := t.opposing()
	if carried := s.cwCarriedFlagTeam(p); carried != teamNone {
		return carried == enemy && s.botCarryEnemyFlagHome(p, st, t)
	}
	if s.cwFlagStateOf(enemy) != flagDropped {
		return false
	}
	drop := s.botFlagDropLoc(enemy)
	if drop.Z != p.Location().Z ||
		botChebyshev(drop, p.Location()) > botRecoverFlagRadius {
		return false
	}
	if botChebyshev(drop, p.Location()) > 1 {
		return s.botWalk(p, st, drop)
	}
	if !botReserveFlagSpace(p) {
		return false
	}
	if s.botClickReady(st, botFlagClickTicks) {
		s.cwPickupDroppedFlag(p, enemy)
	}
	return true
}

// --- Guard and doormen --------------------------------------

// botGuardReturnFlag fetches the team's dropped flag near
// the stand and clicks the stand to put it back.
func (s *state) botGuardReturnFlag(p *game.Player, st *botState, t team) bool {
	carried := s.cwCarriedFlagTeam(p)
	if carried != teamNone && carried != t {
		return false
	}
	stand := teams[t].standLocation
	if carried == t {
		if p.Location().Z != stand.Z || botChebyshev(p.Location(), stand) > 1 {
			return s.botWalk(p, st, stand)
		}
		if s.botClickReady(st, botFlagClickTicks) {
			s.cwReturnCarriedFlag(p)
		}
		return true
	}
	if s.cwFlagStateOf(t) != flagDropped {
		return false
	}
	drop := s.botFlagDropLoc(t)
	if drop.Z != stand.Z || botChebyshev(drop, stand) > botDroppedFlagRadius {
		return false
	}
	if p.Location().Z != drop.Z || botChebyshev(p.Location(), drop) > 1 {
		return s.botWalk(p, st, drop)
	}
	if s.botClickReady(st, botFlagClickTicks) {
		s.cwPickupDroppedFlag(p, t)
	}
	return true
}

// botGuardPost returns the guard to the stand after a chase
// or a respawn.
func (s *state) botGuardPost(p *game.Player, st *botState, t team) bool {
	stand := guardPostLoc(t)
	if p.Location().Z == stand.Z &&
		botChebyshev(p.Location(), stand) <= botGuardHoldRange {
		return false
	}
	return s.botReturnViaRoute(p, st, stand, cwBotGuardRoute(t))
}

// botTeammateNearDoor reports whether a teammate stands on
// or next to the doorway; don't shut it on them.
func (s *state) botTeammateNearDoor(p *game.Player, t team,
	clear []game.Location) bool {
	for _, other := range s.participants() {
		if other == p || s.teamOf(other) != t ||
			other.PrivateArea() != p.PrivateArea() ||
			other.Location().Z != p.Location().Z {
			continue
		}
		for _, tile := range clear {
			if botChebyshev(other.Location(), tile) <= botDoormanClearRadius {
				return true
			}
		}
	}
	return false
}

// botDoormanCloseDoor shuts the team's own large door once
// teammates have cleared it, from the outside station.
func (s *state) botDoormanCloseDoor(p *game.Player, st *botState, t team) bool {
	post := doormanPostLoc(t)
	if p.Location().Z != post.Z {
		return false
	}
	door := largeDoors[t]
	doorwayY := door.leaves[0].loc.Y
	if sign(p.Location().Y-doorwayY) != sign(post.Y-doorwayY) {
		return false
	}
	om := s.cwObjectManager()
	if om == nil {
		return false
	}
	open := -1
	for i, leaf := range door.open {
		if om.Get(leaf.id, leaf.loc) != nil {
			open = i
			break
		}
	}
	if open < 0 {
		return false
	}
	if botChebyshev(p.Location(), door.open[open].loc) > 2 {
		return s.botWalk(p, st, post)
	}
	clear := []game.Location{door.leaves[0].loc, door.leaves[1].loc}
	if s.botTeammateNearDoor(p, t, clear) {
		return false
	}
	if s.botClickReady(st, botRoleDoorClickTicks) {
		for i := range door.open {
			from, to := door.open[i], door.leaves[i]
			s.swapObject(&from, &to)
		}
	}
	return true
}

// botDoormanPost returns to the exact doorway post tile.
func (s *state) botDoormanPost(p *game.Player, st *botState, t team) bool {
	post := doormanPostLoc(t)
	if p.Location() == post {
		return false
	}
	return s.botReturnViaRoute(p, st, post, cwBotDoormanRoute(t))
}

// botSideDoormanLockDoor relocks the team's side door as
// soon as it stands open.
func (s *state) botSideDoormanLockDoor(p *game.Player, st *botState, t team) bool {
	post := sideDoorPostLoc(t)
	if p.Location().Z != post.Z {
		return false
	}
	m := s.mech()
	m.mu.Lock()
	door := m.openSideDoors[t]
	m.mu.Unlock()
	if door == nil {
		return false
	}
	if botChebyshev(p.Location(), door.opened.loc) > 2 {
		return s.botWalk(p, st, post)
	}
	if s.botClickReady(st, botRoleDoorClickTicks) {
		s.lockSideDoor(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: sideDoors[t].openID,
			Location: door.opened.loc,
		})
	}
	return true
}

// botSideDoormanPost returns to the side door.
func (s *state) botSideDoormanPost(p *game.Player, st *botState, t team) bool {
	post := sideDoorPostLoc(t)
	if p.Location().Z == post.Z && botChebyshev(p.Location(), post) <= 1 {
		return false
	}
	return s.botReturnViaRoute(p, st, post, cwBotSideDoorRoute(t))
}

// --- Battlements and catapult -------------------------------

// botBattlementPost holds a battlements tile.
func (s *state) botBattlementPost(p *game.Player, st *botState,
	post game.Location) bool {
	if p.Location().Z == post.Z && botChebyshev(p.Location(), post) <= 1 {
		return false
	}
	return s.botReturnViaRoute(p, st, post, cwBotBattlementRoute(st.team))
}

// botDensestEnemyCluster is the floor-0 enemy tile with the
// most enemies around it; catapult shots land on floor 0.
func (s *state) botDensestEnemyCluster(p *game.Player, t team) (game.Location, bool) {
	var enemies []game.Location
	for _, other := range s.participants() {
		if s.botIsEnemy(p, other, t) && other.Location().Z == 0 {
			enemies = append(enemies, other.Location())
		}
	}
	var best game.Location
	bestScore := 0
	for _, loc := range enemies {
		score := 0
		for _, other := range enemies {
			if botChebyshev(loc, other) <= botCatapultRadius {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = loc, score
		}
	}
	return best, bestScore > 0
}

// botCatapultFire drops a rock on the biggest enemy cluster
// whenever the machine is ready.
func (s *state) botCatapultFire(p *game.Player, st *botState, t team) bool {
	if botChebyshev(p.Location(), catapults[t].at) > botCatapultHoldRange {
		return false
	}
	target, ok := s.botDensestEnemyCluster(p, t)
	if !ok {
		return false
	}
	return s.cwCatapultBotFire(p, target.X, target.Y)
}

// --- Practice scorer/defender -------------------------------

// botPracticeCombatTurn bounds practice fights to a short
// burst with a gap, so the route keeps moving.
func (s *state) botPracticeCombatTurn(p *game.Player, st *botState) bool {
	now := time.Now().UnixMilli()
	if st.practiceCombatUntil != 0 && now >= st.practiceCombatUntil {
		p.GetCombat().Reset()
		st.practiceCombatUntil = 0
	}
	if st.practiceCombatUntil == 0 {
		if now < st.nextPracticeCombatAt {
			return false
		}
		st.practiceCombatUntil = now + botPracticeCombatMs
		st.nextPracticeCombatAt = now + botPracticeCooldown
	}
	return true
}

// botScorerCombat takes one short ranged burst at a nearby
// threat, then goes back to scoring.
func (s *state) botScorerCombat(p *game.Player, st *botState, t team) bool {
	if teams[t].respawnBounds.Inside(p.Location()) ||
		s.cwCarriedFlagTeam(p) != teamNone {
		return false
	}
	target := s.botNearestEnemyCarrier(p, t, botScorerEngageRange, nil)
	if target == nil {
		target = s.botNearestEnemy(p, t, botScorerEngageRange, nil)
	}
	if target == nil {
		st.practiceCombatUntil = 0
		if p.GetCombat().Target() != nil {
			p.GetCombat().Reset()
		}
		return false
	}
	return s.botPracticeCombatTurn(p, st) && s.botAttackTarget(p, target)
}

// botDefenderTarget is the enemy a defender fights: carriers
// first, only inside the defender's own castle.
func (s *state) botDefenderTarget(p *game.Player, t team) *game.Player {
	inside := func(other *game.Player) bool {
		return cwInsideCastle(other.Location(), t) &&
			other.Location().Z == p.Location().Z
	}
	if carrier := s.botNearestEnemyCarrier(p, t, botDefenderBaseRange, inside); carrier != nil {
		return carrier
	}
	return s.botNearestEnemy(p, t, botDefenderBaseRange, inside)
}

// botDefenderTools maintains the defender's blockade at its
// post, before the fight so combat cannot starve it.
func (s *state) botDefenderTools(p *game.Player, st *botState, t team) bool {
	practice := s.botPracticeState(st)
	if st.defenderPost != nil {
		post := *st.defenderPost
		practice.post = &post
		practice.defenderPost = &post
	}
	target := s.botDefenderTarget(p, t)
	return s.practiceDefenderTools(s.botPracticeCtx(p), practice, target) == practiceRunning
}

// botDefenderAttack freezes (or spears) the intruder in
// bounded bursts.
func (s *state) botDefenderAttack(p *game.Player, st *botState, t team) bool {
	if teams[t].respawnBounds.Inside(p.Location()) {
		return false
	}
	if current := s.botPlayerOfMobile(p.GetCombat().Target()); current != nil &&
		!(cwInsideCastle(current.Location(), t) &&
			current.Location().Z == p.Location().Z) {
		p.GetCombat().Reset()
	}
	target := s.botDefenderTarget(p, t)
	if target == nil {
		if p.GetCombat().Target() != nil {
			p.GetCombat().Reset()
		}
		return false
	}
	if !s.botPracticeCombatTurn(p, st) {
		return false
	}
	practice := s.botPracticeState(st)
	return s.practiceDefenderAttack(s.botPracticeCtx(p), practice, target) == practiceRunning
}

// botDefenderPostCrowded reports whether another defender
// already stands on the post.
func (s *state) botDefenderPostCrowded(p *game.Player, t team,
	post game.Location) bool {
	for other, otherState := range s.bots {
		if other == p || otherState == nil ||
			otherState.role != roleDefender || s.teamOf(other) != t {
			continue
		}
		if other.PrivateArea() == p.PrivateArea() && other.Location() == post {
			return true
		}
	}
	return false
}

// botNextDefenderPost picks the next patrol post: a full
// squad keeps its assigned floors covered, a small squad
// circulates the whole base; crowded posts are skipped.
func (s *state) botNextDefenderPost(p *game.Player, st *botState, t team,
	posts []game.Location) (int, game.Location) {
	defenders := 0
	for other, otherState := range s.bots {
		if otherState != nil && otherState.role == roleDefender &&
			s.teamOf(other) == t {
			defenders++
		}
	}
	homeFloor := -1
	if defenders >= len(posts) && len(posts) > 0 {
		homeFloor = posts[variantIndex(p, len(posts))].Z
	}
	fallbackIndex, fallback := st.defenderPostIndex, posts[st.defenderPostIndex%len(posts)]
	for offset := 1; offset <= len(posts); offset++ {
		index := (st.defenderPostIndex + offset) % len(posts)
		post := posts[index]
		if homeFloor >= 0 && post.Z != homeFloor {
			continue
		}
		if fallbackIndex == st.defenderPostIndex {
			fallbackIndex, fallback = index, post
		}
		if !s.botDefenderPostCrowded(p, t, post) {
			return index, post
		}
	}
	return fallbackIndex, fallback
}

// botDefenderMoveToNextPost starts travelling to the next
// choke point from the current floor.
func (s *state) botDefenderMoveToNextPost(p *game.Player, st *botState,
	t team, posts []game.Location) bool {
	index, post := s.botNextDefenderPost(p, st, t, posts)
	st.defenderPostIndex = index
	st.defenderPost = &post
	st.nextWanderCycle = 0
	st.route = nil
	s.botRunRoute(p, st, defenderPostRoute(t, post, p.Location().Z))
	return true
}

// botDefenderPatrol moves to the next choke point, holds it
// briefly, then continues the patrol. Clearing a barricade
// that blocks the travel route pauses it.
func (s *state) botDefenderPatrol(p *game.Player, st *botState, t team) bool {
	posts := defenderPostLocs(t)
	if len(posts) == 0 {
		return false
	}
	if st.defenderPost == nil {
		st.defenderPostIndex = variantIndex(p, len(posts))
		post := posts[st.defenderPostIndex]
		st.defenderPost = &post
	}
	post := *st.defenderPost
	occupied := false
	m := s.mech()
	m.mu.Lock()
	for npc := range m.barricades {
		if npc.Location() == post {
			occupied = true
			break
		}
	}
	m.mu.Unlock()
	holding := p.Location() == post ||
		(occupied && p.Location().Z == post.Z &&
			botChebyshev(p.Location(), post) <= 1)
	if holding {
		st.route = nil
		if st.nextWanderCycle == 0 {
			st.nextWanderCycle = s.cycle() + botDefenderHoldTicks
			return true
		}
		if s.cycle() < st.nextWanderCycle {
			return true
		}
		return s.botDefenderMoveToNextPost(p, st, t, posts)
	}
	if len(st.route) == 0 && s.botDefenderPostCrowded(p, t, post) {
		return s.botDefenderMoveToNextPost(p, st, t, posts)
	}
	st.nextWanderCycle = 0
	practice := s.botPracticeState(st)
	practice.goal = &post
	practice.defenderPost = &post
	if s.practiceScorerTools(s.botPracticeCtx(p), practice) == practiceRunning {
		return true
	}
	s.botRunRoute(p, st, defenderPostRoute(t, post, p.Location().Z))
	return true
}

// --- Attacker -----------------------------------------------

// botEnemyDoorApproach is the tile outside the enemy large
// door attackers hold on.
func botEnemyDoorApproach(t team) game.Location {
	if t == teamSaradomin {
		return game.Location{X: 2371, Y: 3118, Z: 0}
	}
	return game.Location{X: 2428, Y: 3089, Z: 0}
}

// botEnemyDoorClosed reports whether the enemy large door
// still stands shut (health left and a closed leaf up; with
// no object registry the health pool alone decides).
func (s *state) botEnemyDoorClosed(t team) bool {
	enemy := t.opposing()
	if s.getTeamVar(enemy, tvDoorHealth) <= 0 {
		return false
	}
	om := s.cwObjectManager()
	if om == nil {
		return true
	}
	for _, leaf := range largeDoors[enemy].leaves {
		if om.Get(leaf.id, leaf.loc) != nil {
			return true
		}
	}
	return false
}

// botAttackEnemyDoor swings at the enemy large door when
// adjacent; the swing is rooted, so no walking meanwhile.
func (s *state) botAttackEnemyDoor(p *game.Player, st *botState, t team) bool {
	if !s.botEnemyDoorClosed(t) {
		return false
	}
	enemy := t.opposing()
	nearest := largeDoors[enemy].leaves[0]
	for _, leaf := range largeDoors[enemy].leaves[1:] {
		if botChebyshev(p.Location(), leaf.loc) <
			botChebyshev(p.Location(), nearest.loc) {
			nearest = leaf
		}
	}
	if p.Location().Z != nearest.loc.Z ||
		botChebyshev(p.Location(), nearest.loc) > 2 {
		return false
	}
	if s.botClickReady(st, botRoleDoorClickTicks) {
		if p.GetCombat().Target() != nil {
			p.GetCombat().Reset()
		}
		s.attackDoor(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: nearest.id, Location: nearest.loc,
		})
	}
	return true
}

// botAttackerVariant is the bot's attacker variant index
// (0 island bridge, 1 stepping stones, 2 tunnels, 3
// door-only); attackerRoutes pairs out/raid per variant.
func botAttackerVariant(st *botState) int {
	return ((st.variant % 4) + 4) % 4
}

// botAttackerDoorRoute runs the attacker's out variant to
// the enemy door.
func (s *state) botAttackerDoorRoute(p *game.Player, st *botState, t team) bool {
	if st.outDone {
		return false
	}
	routes := attackerRoutes(t)
	if len(routes) < 8 {
		return false
	}
	if s.botRunRoute(p, st, routes[2*botAttackerVariant(st)]) {
		return true
	}
	st.outDone = true
	return false
}

// botAttackerRaidRoute pushes through the open/broken enemy
// door up to the flag room. A shut door leaves the bashing
// node (checked first) to do its job; the tunnel variant
// surfaces inside and does not wait for the door, and the
// door-only variant never raids.
func (s *state) botAttackerRaidRoute(p *game.Player, st *botState, t team) bool {
	if !st.outDone || st.raidDone {
		return false
	}
	routes := attackerRoutes(t)
	if len(routes) < 8 {
		return false
	}
	raid := routes[2*botAttackerVariant(st)+1]
	if len(raid) == 0 {
		return false
	}
	if botAttackerVariant(st) != 2 && s.botEnemyDoorClosed(t) &&
		!cwInsideCastle(p.Location(), t.opposing()) {
		return false
	}
	if s.botRunRoute(p, st, raid) {
		return true
	}
	st.raidDone = true
	return false
}

// botHoldNearDoor holds just outside the enemy door.
func (s *state) botHoldNearDoor(p *game.Player, st *botState, t team) bool {
	approach := botEnemyDoorApproach(t)
	if p.Location().Z != 0 || botChebyshev(p.Location(), approach) <= 1 {
		return true
	}
	return s.botWalk(p, st, approach)
}

// --- Selector ------------------------------------------------

// processBotRole runs one tick of a Castle Wars bot's role:
// recoverOwnFlag first, then the role's selector priority
// list exactly as upstream createBotTree orders it. The
// final idle node keeps post-holding bots alive; flag and
// scorer trees end in the flag cycle, which always runs.
func processBotRole(s *state, p *game.Player, st *botState) {
	if s == nil || p == nil || st == nil {
		return
	}
	t := st.team
	if t == teamNone {
		t = s.teamOf(p)
	}
	if t == teamNone {
		return
	}
	if s.botRecoverOwnFlag(p, st, t) {
		return
	}
	idle := func() bool { return true }
	var actions []func() bool
	switch st.role {
	case roleScorer:
		actions = []func() bool{
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botScorerCombat(p, st, t) },
			func() bool { return s.botFlagCycle(p, st, t) },
		}
	case roleDefender:
		actions = []func() bool{
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botDefenderTools(p, st, t) },
			func() bool { return s.botDefenderAttack(p, st, t) },
			func() bool { return s.botGuardReturnFlag(p, st, t) },
			func() bool { return s.botDefenderPatrol(p, st, t) },
			idle,
		}
	case roleGuard:
		stand := teams[t].standLocation
		actions = []func() bool{
			func() bool {
				return s.botAttackEnemies(p, st, t, botGuardEngageRange, &stand, botGuardLeash)
			},
			func() bool { return s.botGuardReturnFlag(p, st, t) },
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botGuardPost(p, st, t) },
			idle,
		}
	case roleFlag:
		actions = []func() bool{
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botEscortFlagCarrier(p, st, t) },
			func() bool { return s.botFlagCycle(p, st, t) },
		}
	case roleDoorman:
		post := doormanPostLoc(t)
		actions = []func() bool{
			func() bool { return s.botDoormanCloseDoor(p, st, t) },
			func() bool {
				return s.botAttackEnemies(p, st, t, botDoormanEngageRange, &post, botDoormanLeash)
			},
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botDoormanPost(p, st, t) },
			idle,
		}
	case roleSideDoorman:
		post := sideDoorPostLoc(t)
		actions = []func() bool{
			func() bool { return s.botSideDoormanLockDoor(p, st, t) },
			func() bool {
				return s.botAttackEnemies(p, st, t, botDoormanEngageRange, &post, botDoormanLeash)
			},
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botSideDoormanPost(p, st, t) },
			idle,
		}
	case roleArcher, roleMage:
		post := battlementPostLoc(t, st.role, variantIndex(p, 2))
		actions = []func() bool{
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool {
				return s.botAttackEnemies(p, st, t, botArcherEngageRange, &post, botArcherLeash)
			},
			func() bool { return s.botBattlementPost(p, st, post) },
		}
	case roleCatapult:
		post := catapultPostLoc(t)
		actions = []func() bool{
			func() bool { return s.botTakeRocks(p, st, t) },
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botCatapultFire(p, st, t) },
			func() bool {
				return s.botAttackEnemies(p, st, t, botArcherEngageRange, &post, botArcherLeash)
			},
			func() bool { return s.botBattlementPost(p, st, post) },
		}
	default: // attacker
		actions = []func() bool{
			func() bool { return s.botRecoverEnemyFlag(p, st, t) },
			func() bool { return s.botTakeBandages(p, st, t) },
			func() bool { return s.botBandageTeammate(p, st, t) },
			func() bool { return s.botEscortFlagCarrier(p, st, t) },
			func() bool { return s.botAttackEnemyDoor(p, st, t) },
			func() bool {
				return s.botAttackEnemies(p, st, t, botAttackerEngageRange, nil, botAttackerLeash)
			},
			func() bool { return s.botAttackerDoorRoute(p, st, t) },
			func() bool { return s.botAttackerRaidRoute(p, st, t) },
			func() bool { return s.botHoldNearDoor(p, st, t) },
		}
	}
	for _, action := range actions {
		if action() {
			return
		}
	}
}
