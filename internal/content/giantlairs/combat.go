package giantlairs

// combat.go is Obor.GiantLairs.js + Bryophyta.GiantLairs.js.

import (
	"math"
	"regexp"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Obor data (giant-boss-lairs.json "obor").
const (
	oborPitRocks   = 29491
	oborPitTopY    = 9807
	oborPitBottomY = 9804
	oborMaxMelee   = 22
	oborMaxRanged  = 26
	oborAnimMelee  = 4666
	oborAnimStamp  = 7183
	// knockback 1/4, 5 tiles, anim 12212, cycles [20,40]
	// stamp 1/3 adjacent, 1/2 distant
	rockfallGraphic     = 60
	rockfallHeight      = 96
	rockfallCyclesTile  = 6
	rockfallOrigin      = 140
	rockfallOriginDelay = 40
	rockfallPlayerAnim  = 7212
	rangedImpactGraphic = 98
	rangedImpactHeight  = 160
	rangedImpactDelay   = 20
	rangedPlayerAnim    = 7210
	rangedImpactSound   = 2841
	climbAnim           = 1148
	climbSound          = 2454
)

var rockfallSounds = []int{860, 1464}

// Bryophyta data (giant-boss-lairs.json "bryophyta").
const (
	growthlingID     = 8194
	bryoMaxMelee     = 16
	bryoMaxMagic     = 10
	bryoAnimMelee    = 4658
	bryoAnimMagic    = 7173
	bryoProjID       = 139
	bryoProjStart    = 51
	bryoProjStartH   = 43
	bryoProjEndH     = 31
	bryoProjCurve    = 16
	bryoProjSound    = 128
	bryoImpactGfx    = 140
	bryoImpactHeight = 124
	bryoImpactSound  = 129
	// poison 8 at 1/4; growthlings 1/5, 3, cooldown 20, radius 5
	logsWithAxe    = 32536
	logsWithoutAxe = 5582
	bronzeAxe      = 1351
	logsReturnTick = 49
)

var logsTile = loc(3228, 9932)

const (
	pruneMessage  = "You prune the Growthling."
	noAxeMessage  = "Cut the growthling down with an axe or secateurs."
	logsTakeMsg   = "You take a bronze axe from the logs."
	logsHaveAxe   = "You already have an axe."
	climbInMsg    = "You climb into the pit."
	climbOutMsg   = "You climb out of the pit."
	cameraShakeOn = 4
)

func footprint(npc *game.NPC) (minX, minY, maxX, maxY int) {
	at := npc.Location()
	size := npc.Size()
	if size <= 0 {
		size = 2
	}
	return at.X, at.Y, at.X + size - 1, at.Y + size - 1
}

// inReach: next to footprint, diagonals don't count.
func inReach(npc *game.NPC, target *game.Mobile) bool {
	minX, minY, maxX, maxY := footprint(npc)
	at := target.Location()
	dx, dy := 0, 0
	if at.X < minX {
		dx = minX - at.X
	} else if at.X > maxX {
		dx = at.X - maxX
	}
	if at.Y < minY {
		dy = minY - at.Y
	} else if at.Y > maxY {
		dy = at.Y - maxY
	}
	return dx+dy == 1
}

func shake(p *game.Player, randomAmp int) {
	if snd := senderOf(p); snd != nil {
		snd.SendCameraShake(4, randomAmp, 0, map[bool]int{true: 1, false: 0}[randomAmp > 0])
	}
}

// rockLine is Obor.rockLine.
func rockLine(npc *game.NPC, target *game.Mobile) (origin game.Location, tiles []game.Location) {
	minX, minY, maxX, maxY := footprint(npc)
	to := target.Location()
	fromX := max(minX, min(maxX, to.X))
	fromY := max(minY, min(maxY, to.Y))
	steps := max(abs(to.X-fromX), abs(to.Y-fromY))
	for i := 1; i <= steps; i++ {
		x := int(math.Round(float64(fromX) + float64(to.X-fromX)*float64(i)/float64(steps)))
		y := int(math.Round(float64(fromY) + float64(to.Y-fromY)*float64(i)/float64(steps)))
		tiles = append(tiles, game.Location{X: x, Y: y, Z: to.Z})
	}
	return game.Location{X: fromX, Y: fromY, Z: to.Z}, tiles
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// stamp is Obor.stamp.
func (s *state) stamp(npc *game.NPC, target *game.Player) {
	origin, tiles := rockLine(npc, &target.Mobile)
	if len(tiles) == 0 {
		return
	}
	game.SendGlobalGraphic(rockfallOrigin, 0, rockfallOriginDelay, origin, target.Area())
	s.later(target, 1, func() {
		if !target.IsRegistered() || npc.CurrentHitpoints() <= 0 {
			return
		}
		for i, tile := range tiles {
			game.SendGlobalGraphic(rockfallGraphic, rockfallHeight,
				rockfallCyclesTile*(i+1), tile, target.Area())
		}
		landing := rockfallCyclesTile * len(tiles)
		target.PerformAnimation(rockfallPlayerAnim, landing)
		if snd := senderOf(target); snd != nil {
			for _, sound := range rockfallSounds {
				snd.SendSound(sound, 1, 0)
			}
		}
		shake(target, cameraShakeOn)
		s.later(target, 1, func() {
			if target.IsRegistered() {
				shake(target, 0)
			}
		})
	})
}

// knockbackPath is Obor.knockbackPath.
func (s *state) knockbackPath(npc *game.NPC, target *game.Player) (tile game.Location, moved int, facing int) {
	minX, minY, maxX, maxY := footprint(npc)
	at := target.Location()
	cx := float64(minX+maxX) / 2
	cy := float64(minY+maxY) / 2
	horizontal := math.Abs(float64(at.X)-cx) >= math.Abs(float64(at.Y)-cy)
	dx, dy := 0, 0
	if horizontal {
		dx = sign(float64(at.X) - cx)
	} else {
		dy = sign(float64(at.Y) - cy)
	}
	// Facing back towards Obor: 0 north 1 east 2 south 3 west.
	facing = map[[2]int]int{{0, -1}: 0, {-1, 0}: 1, {0, 1}: 2, {1, 0}: 3}[[2]int{-dx, -dy}]
	tile = at
	for moved < 5 {
		next := game.Location{X: tile.X + dx, Y: tile.Y + dy, Z: tile.Z}
		if s.canMove != nil && !s.canMove(tile, next, target.PrivateArea()) {
			break
		}
		tile = next
		moved++
	}
	return tile, moved, facing
}

func sign(v float64) int {
	if v < 0 {
		return -1
	}
	return 1
}

// slide is the ObstacleRunner approximation (plan): a
// ForceMovement glide over ticks with busy varbit handling
// by the caller.
func (s *state) slide(p *game.Player, dest game.Location, anim, speed, reverse, facing, ticks int, onFinish func()) {
	start := p.Location()
	fm := &game.ForceMovement{
		Start: start,
		Delta: game.Location{X: dest.X - start.X, Y: dest.Y - start.Y, Z: 0},
		Speed: speed, ReverseSpeed: reverse, Direction: facing, Animation: anim,
	}
	tm := s.tasks
	if s.api != nil {
		if t := s.api.GetTaskManager(); t != nil {
			tm = t
		}
	}
	if tm != nil {
		tm.Schedule(game.NewForceMovementTask(p, ticks, fm).Task())
	} else {
		game.MovePlayerTo(p, dest)
	}
	if onFinish != nil {
		s.later(p, ticks, onFinish)
	}
}

func (s *state) knockback(npc *game.NPC, target *game.Player) bool {
	tile, moved, facing := s.knockbackPath(npc, target)
	if moved == 0 {
		return false
	}
	if snd := senderOf(target); snd != nil {
		snd.SendVarbit(busyVarbit, 1)
	}
	s.slide(target, tile, 12212, 20, 40, facing, 2, func() {
		if target.IsRegistered() {
			if snd := senderOf(target); snd != nil {
				snd.SendVarbit(busyVarbit, 0)
			}
		}
	})
	return true
}

func (s *state) boulderLands(target *game.Player) {
	target.PerformGraphic(rangedImpactGraphic, rangedImpactHeight, rangedImpactDelay)
	target.PerformAnimation(rangedPlayerAnim, rangedImpactDelay)
	if snd := senderOf(target); snd != nil {
		snd.SendSound(rangedImpactSound, 1, rangedImpactDelay)
	}
	shake(target, cameraShakeOn)
	s.later(target, 1, func() {
		if target.IsRegistered() {
			shake(target, 0)
		}
	})
}

// oborMethod is OborCombatMethod.
type oborMethod struct {
	game.BaseCombatMethod
	state   *state
	stance  game.CombatType
	action  string // melee | boulder | stamp
	reach   int
	knocked bool
}

func (m *oborMethod) Type() game.CombatType { return m.stance }
func (m *oborMethod) AttackDistance(*game.Mobile) int {
	if m.reach > 0 {
		return m.reach
	}
	return 1
}
func (m *oborMethod) PlaysBlockAnimation() bool {
	return m.action == "melee" && !m.knocked
}

func (m *oborMethod) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	player := target.AsPlayer()
	if npc == nil {
		return
	}
	s := m.state
	adjacent := inReach(npc, target)
	stampOdds := 2
	if adjacent {
		stampOdds = 3
	}
	switch {
	case s.roll(stampOdds):
		m.action = "stamp"
	case adjacent:
		m.action = "melee"
	default:
		m.action = "boulder"
	}
	if s.roll(2) {
		m.reach = 1
	} else {
		m.reach = 8
	}
	m.knocked = false
	if m.action == "stamp" {
		m.stance = game.CombatTypeRanged
		attacker.PerformAnimation(oborAnimStamp, 0)
		if player != nil {
			s.stamp(npc, player)
		}
		return
	}
	attacker.PerformAnimation(oborAnimMelee, 0)
	if m.action == "melee" {
		m.stance = game.CombatTypeMelee
		m.knocked = player != nil && s.roll(4) && s.knockback(npc, player)
	} else {
		m.stance = game.CombatTypeRanged
	}
}

func (m *oborMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	delay := 1
	if m.action == "stamp" || m.knocked {
		delay = 2
	}
	hit := game.NewPendingHit(attacker, target, m, delay)
	if m.stance == game.CombatTypeMelee {
		game.ApplyStyleDamage(hit, oborMaxMelee, 0, false)
		return []*game.PendingHit{hit}
	}
	// Ranged: bypass prayer, then halve through Protect
	// from Missiles (Obor.rangedDamage).
	game.ApplyStyleDamage(hit, oborMaxRanged, 0, true)
	if player := target.AsPlayer(); player != nil &&
		game.PrayerActive(target, game.PrayerProtectFromMissiles) {
		if hits := hit.Hits(); len(hits) > 0 {
			hits[0].SetDamage(hits[0].Damage() / 2)
			hit.UpdateTotalDamage()
		}
	}
	return []*game.PendingHit{hit}
}

func (m *oborMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.action == "boulder" && hit != nil {
		if player := hit.Target().AsPlayer(); player != nil {
			m.state.boulderLands(player)
		}
	}
}

// climbRocks is Obor.climbRocks.
func (s *state) climbRocks(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != oborPitRocks {
		return false
	}
	p := event.Player
	down := p.Location().Y >= oborPitTopY-1
	x := event.Location.X
	from, to := oborPitBottomY, oborPitTopY
	if down {
		from, to = oborPitTopY, oborPitBottomY
	}
	snd := senderOf(p)
	if snd != nil {
		snd.SendVarbit(busyVarbit, 1)
		snd.SendSoundEffect(climbSound, 3, 0, 1)
	}
	if p.Location().X != x || p.Location().Y != from {
		game.MovePlayerTo(p, loc(x, from))
	}
	if down {
		p.SendMessage(climbInMsg)
	} else {
		p.SendMessage(climbOutMsg)
	}
	var boss *game.NPC
	if sess := s.sessionOf(p); sess != nil {
		boss = sess.boss
	}
	aggro := func() {
		if down && boss != nil && boss.CurrentHitpoints() > 0 {
			if combat := boss.GetCombat(); combat != nil && combat.Target() != &p.Mobile {
				combat.Attack(&p.Mobile)
			}
		}
	}
	aggro()
	s.slide(p, loc(x, to), climbAnim, 10, 90, 0, 3, func() {
		if !p.IsRegistered() {
			return
		}
		if snd != nil {
			snd.SendVarbit(busyVarbit, 0)
		}
		aggro()
	})
	return true
}

// --- Bryophyta ---

var (
	axeNameRe   = regexp.MustCompile(`(?i)(^|\s)axe(\s\(.*\))?$`)
	notAxeRe    = regexp.MustCompile(`(?i)^(zombie|blessed) axe`)
	secateursID = map[int]bool{7409: true, 11711: true}
)

func isAxeName(name string) bool {
	return axeNameRe.MatchString(name) && !notAxeRe.MatchString(name)
}

func canPrune(p *game.Player) bool {
	if p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.WeaponSlot).ID()
	if id <= 0 {
		return false
	}
	if secateursID[id] {
		return true
	}
	return isAxeName(p.ItemName(id))
}

func distanceFrom(npc *game.NPC, target *game.Mobile) int {
	at := npc.Location()
	size := npc.Size()
	if size <= 0 {
		size = 3
	}
	to := target.Location()
	dx := max(at.X-to.X, 0, to.X-(at.X+size-1))
	dy := max(at.Y-to.Y, 0, to.Y-(at.Y+size-1))
	return max(dx, dy)
}

func (sess *lairSession) liveGrowthlings() []*game.NPC {
	kept := sess.growthlings[:0]
	for _, npc := range sess.growthlings {
		if npc.IsRegistered() && npc.CurrentHitpoints() > 0 {
			kept = append(kept, npc)
		}
	}
	sess.growthlings = kept
	return kept
}

func (s *state) freeTileNear(npc *game.NPC, sess *lairSession) (game.Location, bool) {
	centre := npc.Location()
	area := sess.lair.area
	for attempt := 0; attempt < 20; attempt++ {
		x := centre.X + 1 + s.randInt(11) - 5
		y := centre.Y + 1 + s.randInt(11) - 5
		if x < area.X() || x > area.X2() || y < area.Y() || y > area.Y2() {
			continue
		}
		tile := loc(x, y)
		if s.blocked != nil && s.blocked(tile, sess.area) {
			continue
		}
		return tile, true
	}
	return game.Location{}, false
}

// maybeSummon is Bryophyta.maybeSummon.
func (s *state) maybeSummon(npc *game.NPC, target *game.Mobile) {
	sess := s.sessionForNPC(npc)
	if sess == nil || !s.roll(5) {
		return
	}
	now := s.cycle()
	if len(sess.liveGrowthlings()) > 0 || now-sess.lastSummon < 20 {
		return
	}
	sess.lastSummon = now
	sess.summoned = true
	for i := 0; i < 3; i++ {
		tile, ok := s.freeTileNear(npc, sess)
		if !ok {
			continue
		}
		growthling := sess.spawnNPC(growthlingID, tile)
		if growthling == nil {
			continue
		}
		sess.growthlings = append(sess.growthlings, growthling)
		if player := target.AsPlayer(); player != nil {
			if combat := growthling.GetCombat(); combat != nil {
				combat.Attack(&player.Mobile)
			}
		}
	}
}

// bryophytaMethod is BryophytaCombatMethod.
type bryophytaMethod struct {
	game.BaseCombatMethod
	state   *state
	stance  game.CombatType
	landing int
}

func (m *bryophytaMethod) Type() game.CombatType           { return m.stance }
func (m *bryophytaMethod) AttackDistance(*game.Mobile) int { return 8 }

func (m *bryophytaMethod) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	if npc == nil {
		return
	}
	adjacent := distanceFrom(npc, target) <= 1
	if adjacent && m.state.roll(2) {
		m.stance = game.CombatTypeMelee
	} else {
		m.stance = game.CombatTypeMagic
	}
	if m.stance == game.CombatTypeMelee {
		attacker.PerformAnimation(bryoAnimMelee, 0)
	} else {
		attacker.PerformAnimation(bryoAnimMagic, 0)
		m.landing = 46 + 10*max(1, distanceFrom(npc, target))
		if player := target.AsPlayer(); player != nil {
			game.CreateProjectile(npc, player, bryoProjID, bryoProjStart,
				m.landing, bryoProjStartH, bryoProjEndH).
				WithAngle(bryoProjCurve).SendProjectile()
			if snd := senderOf(player); snd != nil {
				snd.SendSound(bryoProjSound, 1, 0)
			}
		}
	}
	m.state.maybeSummon(npc, target)
}

func (m *bryophytaMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	melee := m.stance == game.CombatTypeMelee
	delay := 1
	if !melee {
		delay = max(1, (m.landing+29)/30)
	}
	hit := game.NewPendingHit(attacker, target, m, delay)
	maxHit := bryoMaxMagic
	if melee {
		maxHit = bryoMaxMelee
	}
	game.ApplyStyleDamage(hit, maxHit, 0, false)
	if !melee {
		if player := target.AsPlayer(); player != nil {
			player.PerformGraphic(bryoImpactGfx, bryoImpactHeight, m.landing)
			if snd := senderOf(player); snd != nil {
				snd.SendSound(bryoImpactSound, 1, m.landing)
			}
		}
	}
	return []*game.PendingHit{hit}
}

func (m *bryophytaMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil || m.stance != game.CombatTypeMelee {
		return
	}
	if hit.TotalDamage() > 0 && hit.Target().AsPlayer() != nil && m.state.roll(4) {
		game.PoisonEntity(hit.Target(), 8*5, 1)
	}
}

// modifyHit is Bryophyta.modifyHit via OnCombatHitDamage,
// plus last-green tracking for A Slow Death.
func (s *state) modifyHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	if npc.ContentID() == lairBySlug("bryophyta").boss {
		sess := s.sessionForNPC(npc)
		if sess == nil {
			return
		}
		if damage != nil && damage.Damage() > 0 {
			sess.lastGreen = damage.Mask() == game.HitMaskGreen
		}
		if len(sess.liveGrowthlings()) > 0 && damage != nil {
			damage.SetDamage(0)
		}
		return
	}
	if npc.ContentID() != growthlingID {
		return
	}
	player := event.Attacker.AsPlayer()
	if player == nil || damage == nil {
		return
	}
	if !canPrune(player) {
		player.SendMessage(noAxeMessage)
		if left := max(0, npc.CurrentHitpoints()-1); damage.Damage() > left {
			damage.SetDamage(left)
		}
		return
	}
	player.SendMessage(pruneMessage)
	damage.SetDamage(max(1, npc.CurrentHitpoints()))
	event.Accurate = true
}

// takeAxe is Bryophyta.takeAxe.
func (s *state) takeAxe(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != logsWithAxe {
		return false
	}
	p := event.Player
	sess := s.sessionOf(p)
	if sess == nil || sess.lair.slug != "bryophyta" {
		return true
	}
	hasAxe := false
	if p.Inventory() != nil {
		for _, item := range p.Inventory().Items() {
			if item.ID() > 0 && isAxeName(p.ItemName(item.ID())) {
				hasAxe = true
			}
		}
	}
	if p.Equipment() != nil {
		if id := p.Equipment().ItemAt(game.WeaponSlot).ID(); id > 0 && isAxeName(p.ItemName(id)) {
			hasAxe = true
		}
	}
	say := func(d game.Dialogue) {
		if dm := p.GetDialogueManager(); dm != nil {
			dm.StartDialogues(game.NewDialogueChainBuilder().Add(d).
				Add(game.NewEndDialogue(1)))
		}
	}
	if hasAxe {
		say(game.NewStatementDialogue(0, logsHaveAxe))
		return true
	}
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() <= 0 {
		if p.Inventory() != nil {
			p.Inventory().Full()
		}
		return true
	}
	p.Inventory().Adds(bronzeAxe, 1)
	say(game.NewItemStatementDialogue(0, bronzeAxe, logsTakeMsg))
	place := func(id int) {
		if s.api == nil {
			return
		}
		if objects := s.api.GetObjectManager(); objects != nil {
			objects.Register(game.NewGameObject(id, logsTile, 10, 0, sess.area), true)
		}
	}
	place(logsWithoutAxe)
	sess.schedule(logsReturnTick, func() { place(logsWithAxe) })
	return true
}
