package hunter

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pitfalls.Hunter.js — pitfall traps: build, tease, jump
// (spiked pit), chinchompa/kyatt pitfalls. Citations are line
// numbers in Pitfalls.Hunter.js. The tease/jump choreography
// follows the rsprox captures quoted in the file header
// (:3-17).

// Pitfall constants (Pitfalls.Hunter.js:25-71).
const (
	pitJumpSound      = 2635
	pitCollapseSound  = 2638
	pitLeapSound      = 2619
	pitSoundRange     = 5
	pitTeaseSound     = 2524
	pitEdgeTick       = 3
	pitLeapTick       = 5
	pitFallAfterStep  = 2
	pitFullAfterFall  = 3
	pitRefusalTicks   = 3
	pitLandTick       = 7
	pitLeapDelay      = 20
	pitResumeTick     = 9
	pitLeapBiteTick   = 11
	pitChaseTicks     = 100
	pitChaseRange     = 16
	pitChaseRadius    = 64
	pitKnockAnim      = 5206
	pitKnockSound     = 513
	pitKnockDelay     = 14
	pitKnockStart     = 10
	pitKnockEnd       = 36
	pitKnockTiles     = 2
	pitKnockTicks     = 2
	pitBiteAnim       = 5228
	pitBiteSound      = 666
	pitBiteFirst      = 3
	pitBiteEvery      = 4
	pitBiteBlock      = 511
	pitBiteSoundDelay = 20
)

const pitNoStick = "I don't want to lose a finger by poking it. Maybe I should get a professional teasing implement instead."

// pitTease is one teased creature (Pitfalls.Hunter.js tease,
// :92-107).
type pitTease struct {
	player    *game.Player
	npc       *game.NPC
	creature  *CreatureRow
	due       int64
	attack    int64
	radius    int
	hasRadius bool
	paused    bool
}

// pitRun is one creature mid-jump over a pit
// (Pitfalls.Hunter.js run, :197-220).
type pitRun struct {
	kind    string // "catch" or "leap"
	state   *pitTease
	trap    *hunterTrap
	dir     int
	at      int64
	size    int
	edge    game.Location
	base    game.Location
	blocked bool
	steps   []int
	fallAt  int
	fullAt  int
	landing game.Location
	value   int
	fallen  bool
}

// pitLater is a timed one-off (Pitfalls.Hunter.js later, :22).
type pitLater struct {
	due int64
	run func()
}

// ensurePitfallState allocates the pitfall state maps.
func (s *shared) ensurePitfallState() {
	if s.pitfallState == nil {
		s.pitfallState = &pitfallState{}
	}
	if s.pitfallState.teased == nil {
		s.pitfallState.teased = map[*game.NPC]*pitTease{}
	}
	if s.pitfallState.lastPit == nil {
		s.pitfallState.lastPit = map[*game.NPC]*game.GameObject{}
	}
	if s.pitfallState.runs == nil {
		s.pitfallState.runs = map[*game.NPC]*pitRun{}
	}
}

// registerPitfalls wires the Pitfalls hooks
// (Hunter.plugin.js:76, 80-81): the "Pit" Trap action rides
// the runtime pitBuild chain (broavBuild || pitfallBuild),
// the "Spiked pit" Jump + Dismantle, and Tease rides
// onAnyNpcInteraction in runtime.go.
func (s *shared) registerPitfalls(api *plugins.Api) {
	s.ensurePitfallState()
	api.OnObjectInteractionNamed("Pit", map[string]plugins.ObjectInteractionHandler{
		"Trap": s.pitBuild,
	})
	api.OnObjectInteractionNamed("Spiked pit", map[string]plugins.ObjectInteractionHandler{
		"Jump":      s.pitfallJump,
		"Dismantle": s.trapDismantle,
	})
}

// pitfallBuild is Pitfalls.build (Pitfalls.Hunter.js:74-79),
// the pit step of the pit-build dispatch.
func (s *shared) pitfallBuild(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if !s.tablesOK() || s.tables.defs == nil {
		return false
	}
	def := s.tables.defs.GetObject(event.ObjectID)
	if def == nil || len(def.Transforms) == 0 || def.Transforms[0] != s.hunterLocID("PIT_4") {
		return false
	}
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	s.lay(event.Player, "pit", object.Location(), object, nil, 0, 0)
	return true
}

// pitfallTease is Pitfalls.tease (Pitfalls.Hunter.js:81-107),
// wired by Hunter.plugin.js as the "Tease" action of
// onAnyNpcInteraction.
func (s *shared) pitfallTease(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	creature := s.tables.CreatureByNPC[event.NpcID]
	if creature == nil || creature.Trap != "pit" {
		return false
	}
	if !s.hasTool(p, s.hunterItemID("TEASING_STICK")) && !s.hasTool(p, s.hunterItemID("HUNTERS_SPEAR")) {
		p.SendMessage(pitNoStick)
		return true
	}
	if !requireLevel(p, creature.Level, game.SkillHunter) || !s.nearbyNPC(p, npc, 2) || !s.available(npc) {
		return true
	}
	state := &pitTease{player: p, npc: npc, creature: creature, due: s.tick + pitChaseTicks, attack: s.tick + pitBiteFirst}
	started := s.begin(p, 1, animTease, func() {
		if !s.available(npc) || !s.nearbyNPC(p, npc, 2) || !requireLevel(p, creature.Level, game.SkillHunter) {
			return
		}
		s.ensurePitfallState()
		s.reserve(npc)
		s.pitfallState.teased[npc] = state
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			state.radius = coordinator.GetRadius()
			state.hasRadius = true
			coordinator.SetRadius(maxInt(state.radius, pitChaseRadius))
		}
		npc.MovementQueue().Reset(true)
		npc.SetFollowing(p)
	}, nil)
	if started {
		hunterSound(p, pitTeaseSound, 0)
	}
	return true
}

// pitChasing answers the player's teased creatures
// (Pitfalls.Hunter.js chasing, :109-111).
func (s *shared) pitChasing(p *game.Player) []*pitTease {
	if s.pitfallState == nil {
		return nil
	}
	var out []*pitTease
	for _, state := range s.pitfallState.teased {
		if state.player == p {
			out = append(out, state)
		}
	}
	return out
}

// pitRelease ends one creature's chase
// (Pitfalls.Hunter.js release, :114-125).
func (s *shared) pitRelease(state *pitTease) {
	if s.pitfallState == nil || s.pitfallState.teased[state.npc] != state {
		return
	}
	delete(s.pitfallState.teased, state.npc)
	if state.hasRadius && state.npc.MovementCoordinator() != nil {
		state.npc.MovementCoordinator().SetRadius(state.radius)
	}
	if run, ok := s.pitfallState.runs[state.npc]; ok && run.kind == "leap" {
		s.pitLand(state.npc, run)
	}
	if s.reserved[state.npc] {
		delete(s.reserved, state.npc)
	}
	if _, ok := s.pitfallState.runs[state.npc]; ok {
		return
	}
	state.npc.SetFollowing(nil)
	state.npc.MovementQueue().Reset(true)
}

// clearPitfalls clears a player's pitfall state
// (Pitfalls.Hunter.js clear, :127-129).
func (s *shared) clearPitfalls(p *game.Player) {
	for _, state := range s.pitChasing(p) {
		s.pitRelease(state)
	}
}

// shutdownPitfalls stops the pitfall timers at shutdown
// (Pitfalls.Hunter.js shutdown, :395-403).
func (s *shared) shutdownPitfalls() {
	if s.pitfallState == nil {
		return
	}
	for npc, run := range s.pitfallState.runs {
		if run.kind == "leap" {
			s.pitLand(npc, run)
		} else if !run.fallen {
			s.pitAbort(npc, run)
		} else {
			delete(s.pitfallState.runs, npc)
		}
	}
	for _, state := range s.pitfallState.teased {
		s.pitRelease(state)
	}
	for _, later := range s.pitfallState.later {
		later.run()
	}
	s.pitfallState.later = nil
}

// pitFootprint is a pit base's footprint, turned with its
// rotation (Pitfalls.Hunter.js footprint, :132-137).
func (s *shared) pitFootprint(base *game.GameObject) (x0, y0, x1, y1, z int) {
	sizeX, sizeY := 2, 2
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetObject(base.ID()); def != nil {
			sizeX, sizeY = def.SizeX, def.SizeY
		}
	}
	turned := base.Face()%2 == 1
	width, length := sizeX, sizeY
	if turned {
		width, length = sizeY, sizeX
	}
	at := base.Location()
	return at.X, at.Y, at.X + width - 1, at.Y + length - 1, at.Z
}

// pitHeading is which way a jump from `from` crosses the pit
// (Pitfalls.Hunter.js heading, :142-149).
func (s *shared) pitHeading(base *game.GameObject, from game.Location) int {
	x0, y0, x1, y1, _ := s.pitFootprint(base)
	gapX := 0
	if from.X < x0 {
		gapX = x0 - from.X
	} else if from.X > x1 {
		gapX = from.X - x1
	}
	gapY := 0
	if from.Y < y0 {
		gapY = y0 - from.Y
	} else if from.Y > y1 {
		gapY = from.Y - y1
	}
	alongY := gapY > gapX || (gapY == gapX && base.Face()%2 == 0)
	if alongY {
		if from.Y < y0 {
			return 0
		}
		return 2
	}
	if from.X < x0 {
		return 1
	}
	return 3
}

// pitBeyond is the tile beyond the pit on the line through
// `from` (Pitfalls.Hunter.js beyond, :152-157).
func (s *shared) pitBeyond(base *game.GameObject, from game.Location, dir int) game.Location {
	x0, y0, x1, y1, z := s.pitFootprint(base)
	x := minInt(maxInt(from.X, x0), x1)
	y := minInt(maxInt(from.Y, y0), y1)
	switch dir {
	case 0:
		return game.Location{X: x, Y: y1 + 1, Z: z}
	case 1:
		return game.Location{X: x1 + 1, Y: y, Z: z}
	case 2:
		return game.Location{X: x, Y: y0 - 1, Z: z}
	default:
		return game.Location{X: x0 - 1, Y: y, Z: z}
	}
}

// pitCrossing is where a creature of `size` crosses a pit
// heading `dir` (Pitfalls.Hunter.js crossing, :160-166).
func (s *shared) pitCrossing(base *game.GameObject, dir, size int) (edge, baseLoc, landing game.Location) {
	x0, y0, x1, y1, z := s.pitFootprint(base)
	loc := func(x, y int) game.Location { return game.Location{X: x, Y: y, Z: z} }
	switch dir {
	case 0:
		return loc(x0, y0-size), loc(x0, y0), loc(x0, y1+1)
	case 1:
		return loc(x0-size, y0), loc(x0, y0), loc(x1+1, y0)
	case 2:
		return loc(x0, y1+1), loc(x0, y0), loc(x0, y0-size)
	default:
		return loc(x1+1, y0), loc(x0, y0), loc(x0-size, y0)
	}
}

// pitFullValue is the full pit's varbit value
// (Pitfalls.Hunter.js fullValue, :169-171).
func pitFullValue(base *game.GameObject, dir int) int {
	if dir == (base.Face()+2)%4 {
		return 3
	}
	return 4
}

// pitCenter is a trap's centre tile
// (Pitfalls.Hunter.js center, :173-176).
func (s *shared) pitCenter(trap *hunterTrap) game.Location {
	x0, y0, x1, y1, z := s.pitFootprint(trap.base)
	return game.Location{X: (x0 + x1) >> 1, Y: (y0 + y1) >> 1, Z: z}
}

// pitAntelope reports whether the creature is an antelope
// (Pitfalls.Hunter.js antelope, :178-181).
func (s *shared) pitAntelope(creature *CreatureRow) bool {
	return creature.NPC == s.creatureNPCID("SUNLIGHT_ANTELOPE") || creature.NPC == s.creatureNPCID("MOONLIGHT_ANTELOPE")
}

// pitfallJump is Pitfalls.jump (Pitfalls.Hunter.js:183-220).
// The destination-blocked read (RegionManager.blocked) has
// no Go seam, so a blocked landing is not refused — see the
// report.
func (s *shared) pitfallJump(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	trap := s.ownedTrap(p, object)
	if trap == nil || trap.kind != "pit" {
		return false
	}
	if !s.nearbyObject(p, object, 3) || trap.state != "idle" {
		return true
	}
	center := s.pitCenter(trap)
	near := func() *pitTease {
		var close []*pitTease
		for _, state := range s.pitChasing(p) {
			if s.pitfallState != nil {
				if _, running := s.pitfallState.runs[state.npc]; running {
					continue
				}
			}
			if distance(state.npc.Location(), center) <= 5 {
				close = append(close, state)
			}
		}
		if len(close) == 0 {
			return nil
		}
		best := close[0]
		for _, state := range close[1:] {
			if distance(state.npc.Location(), center) < distance(best.npc.Location(), center) {
				best = state
			}
		}
		if s.pitfallState != nil {
			if last, ok := s.pitfallState.lastPit[best.npc]; ok && last == trap.base {
				return best
			}
		}
		for _, state := range close {
			if s.pitfallState == nil {
				continue
			}
			if last, ok := s.pitfallState.lastPit[state.npc]; !ok || last != trap.base {
				return state
			}
		}
		return best
	}
	state := near()
	if state != nil && !s.pitBaseTransforms(trap.base, state.creature.Caught) {
		p.SendMessage("Lure this creature across a different pit.")
		return true
	}
	from := p.Location()
	dir := s.pitHeading(trap.base, from)
	destination := s.pitBeyond(trap.base, from, dir)
	jumpedAt := s.tick
	started := s.begin(p, 2, animJump, func() {
		p.SetForceMovement(nil)
		if s.trapState == nil || !s.trapState.traps[trap] || trap.state != "idle" {
			return
		}
		p.SetLocation(destination)
		follower := near()
		if follower == nil || distance(follower.npc.Location(), center) > 5 {
			return
		}
		if follower != state && !s.pitBaseTransforms(trap.base, follower.creature.Caught) {
			return
		}
		s.pitJumpWith(follower, p, trap, dir, jumpedAt)
	}, func() { p.SetForceMovement(nil) })
	if started {
		s.pitSound(trap, pitJumpSound, from)
		p.MovementQueue().Reset(true)
		p.SetForceMovement(&game.ForceMovement{
			Start: from, Delta: game.Location{X: destination.X - from.X, Y: destination.Y - from.Y},
			Speed: 0, ReverseSpeed: 60, Direction: dir, Animation: animJump,
		})
	}
	return true
}

// pitJumpWith is Pitfalls.jumpWith (Pitfalls.Hunter.js:223-233).
func (s *shared) pitJumpWith(state *pitTease, p *game.Player, trap *hunterTrap, dir int, jumpedAt int64) {
	if s.pitfallState != nil {
		if last, ok := s.pitfallState.lastPit[state.npc]; ok && last == trap.base {
			text := fmt.Sprintf("The %s won't jump the same pit twice in a row.", pitShortName(s, state))
			s.ensurePitfallState()
			s.pitfallState.later = append(s.pitfallState.later, pitLater{
				due: jumpedAt + pitRefusalTicks,
				run: func() {
					if p.IsRegistered() {
						p.SendMessage(text)
					}
				},
			})
			return
		}
	}
	if !requireLevel(p, state.creature.Level, game.SkillHunter) {
		return
	}
	bonus := 0.0
	if s.hasTool(p, s.hunterItemID("HUNTERS_SPEAR")) {
		bonus = 0.05
	}
	success := s.chance(p, state.creature, bonus, state.creature.Level)
	s.pitRun(state, trap, dir, success, jumpedAt)
}

// pitShortName is Pitfalls.shortName
// (Pitfalls.Hunter.js:236-239).
func pitShortName(s *shared, state *pitTease) string {
	name := ""
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetNpc(state.npc.ContentID()); def != nil && def.Name != "" {
			name = def.Name
		}
	}
	if name == "" && state.creature != nil {
		name = state.creature.Key
	}
	parts := strings.Fields(strings.ToLower(name))
	if len(parts) == 0 {
		return "creature"
	}
	return parts[len(parts)-1]
}

// pitCatchSchedule is Pitfalls.catchSchedule
// (Pitfalls.Hunter.js:247-254).
func pitCatchSchedule(tiles int) []int {
	if tiles <= 0 {
		return nil
	}
	if tiles == 1 {
		return []int{6}
	}
	last := maxInt(5, 3+2*(tiles-2))
	early := []int{}
	for i := 0; i < maxInt(0, tiles-2); i++ {
		early = append(early, 3+2*i)
	}
	return append(append(early, last), last+1)
}

// pitRun starts the creature over the pit after the
// player's jump (Pitfalls.Hunter.js run, :257-276).
func (s *shared) pitRun(state *pitTease, trap *hunterTrap, dir int, success bool, jumpedAt int64) {
	s.ensurePitfallState()
	npc, queue := state.npc, state.npc.MovementQueue()
	npc.SetFollowing(nil)
	queue.Reset(true)
	size := npc.Size()
	edge, baseLoc, landing := s.pitCrossing(trap.base, dir, size)
	steps := pitCatchSchedule(int(distance(npc.Location(), baseLoc)))
	fallAt := maxInt(8, 5+pitFallAfterStep)
	if len(steps) > 0 {
		fallAt = maxInt(8, steps[len(steps)-1]+pitFallAfterStep)
	}
	kind := "leap"
	if success {
		kind = "catch"
	}
	s.pitfallState.runs[npc] = &pitRun{
		kind: kind, state: state, trap: trap, dir: dir, at: jumpedAt, size: size,
		edge: edge, base: baseLoc, blocked: queue.IsMovementBlocked(), steps: steps,
		fallAt: fallAt, fullAt: fallAt + pitFullAfterFall, landing: landing,
		value: pitFullValue(trap.base, dir),
	}
	queue.SetBlockMovement(true)
	if success {
		s.pitRelease(state)
		s.reserve(npc)
		delete(s.pitfallState.lastPit, npc)
		trap.state = "closing"
		if trap.expires < jumpedAt+int64(fallAt+pitFullAfterFall+2) {
			trap.expires = jumpedAt + int64(fallAt+pitFullAfterFall+2)
		}
	} else {
		s.pitfallState.lastPit[npc] = trap.base
	}
}

// pitMoveTowards moves the creature to `to`, or one tile
// towards it (Pitfalls.Hunter.js moveTowards, :282-287). Go
// has no exactMove (in-view placement) seam, so SetLocation
// stands in — see the report.
func pitMoveTowards(npc *game.NPC, to game.Location, oneTile bool) {
	at := npc.Location()
	if at == to {
		return
	}
	if oneTile {
		npc.SetLocation(game.Location{X: at.X + signInt(to.X-at.X), Y: at.Y + signInt(to.Y-at.Y), Z: at.Z})
		return
	}
	npc.SetLocation(to)
}

func signInt(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}

// pitAdvance is Pitfalls.advance (Pitfalls.Hunter.js:289-332).
func (s *shared) pitAdvance(npc *game.NPC, r *pitRun) {
	elapsed := int(s.tick - r.at)
	if !npc.IsRegistered() {
		if r.kind == "catch" && !r.fallen {
			s.pitAbort(npc, r)
			if s.trapState != nil && s.trapState.traps[r.trap] && r.trap.state == "closing" {
				s.setPitState(r.trap, "idle", nil, trapPitIdleValue)
			}
		} else {
			delete(s.pitfallState.runs, npc)
		}
		return
	}
	if r.kind == "catch" {
		if elapsed > r.fullAt {
			delete(s.pitfallState.runs, npc)
			npc.PerformAnimation(resetAnimation, 0)
			return
		}
		if s.trapState == nil || !s.trapState.traps[r.trap] || r.trap.state != "closing" {
			if r.fallen {
				delete(s.pitfallState.runs, npc)
			} else {
				s.pitAbort(npc, r)
			}
			return
		}
		for _, step := range r.steps {
			if elapsed == step {
				pitMoveTowards(npc, r.base, true)
			}
		}
		if elapsed == r.fallAt {
			pitMoveTowards(npc, r.base, false)
			s.pitFall(npc, r)
		}
		if elapsed == r.fullAt {
			s.setPitState(r.trap, "caught", r.state.creature, r.value)
			if sound := pitFullSound(s, r.state.creature.NPC); sound > 0 {
				s.pitSound(r.trap, sound, r.trap.base.Location())
			}
		}
		return
	}
	if elapsed == pitEdgeTick {
		pitMoveTowards(npc, r.edge, true)
	}
	if elapsed == pitLeapTick {
		s.pitLeap(npc, r)
	}
	if elapsed >= pitLandTick {
		s.pitLand(npc, r)
	}
}

// pitFullSound answers the full-pit creature sound
// (Pitfalls.Hunter.js FULL_SOUNDS, :42-44).
func pitFullSound(s *shared, npcID int) int {
	sounds := map[string]int{
		"SABRE_TOOTHED_KYATT": 836, "HORNED_GRAAHK": 667,
		"SPINED_LARUPIA": 667, "SUNLIGHT_ANTELOPE": 7890,
	}
	for key, sound := range sounds {
		if s.creatureNPCID(key) == npcID {
			return sound
		}
	}
	return 0
}

// pitLeap is Pitfalls.leap (Pitfalls.Hunter.js:334-352). The
// two leap projectiles fly four tiles across; the per-viewer
// send uses the session projectile seam.
func (s *shared) pitLeap(npc *game.NPC, r *pitRun) {
	anim := 5231
	if s.pitAntelope(r.state.creature) {
		anim = 10929
	}
	npc.PerformAnimation(anim, pitLeapDelay)
	ahead := s.pitAhead(r)
	npc.SetPositionToFace(&ahead)
	at := npc.Location()
	steps := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	dx, dy := steps[r.dir][0], steps[r.dir][1]
	far := r.size - 1
	graphics := pitLeapGraphics(s, npc.ContentID())
	corners := [][][2]int{
		{{1, 1}, {0, 0}}, {{1, 0}, {0, 1}}, {{0, 0}, {1, 1}}, {{0, 1}, {1, 0}},
	}[r.dir]
	for _, viewer := range s.pitViewers(r.state.player, r.trap) {
		for i, graphic := range graphics {
			if i >= 2 {
				break
			}
			start := game.Location{X: at.X + corners[i][0]*far, Y: at.Y + corners[i][1]*far, Z: at.Z}
			end := game.Location{X: start.X + dx*4, Y: start.Y + dy*4, Z: start.Z}
			hunterSendProjectile(viewer, start, end, 90, graphic)
		}
	}
	hunterAreaSound(r.state.player, pitLeapSound, at, pitSoundRange)
}

// pitLeapGraphics answers the leap projectile graphics
// (Pitfalls.Hunter.js LEAP_GRAPHICS, :38-40).
func pitLeapGraphics(s *shared, npcID int) []int {
	graphics := map[string][]int{
		"SABRE_TOOTHED_KYATT": {937, 938}, "SPINED_LARUPIA": {939, 940},
		"HORNED_GRAAHK": {941, 942}, "SUNLIGHT_ANTELOPE": {2800, 2801},
		"MOONLIGHT_ANTELOPE": {2802, 2803},
	}
	for key, g := range graphics {
		if s.creatureNPCID(key) == npcID {
			return g
		}
	}
	return nil
}

// pitAhead is where a leaping creature faces
// (Pitfalls.Hunter.js ahead, :354-357).
func (s *shared) pitAhead(r *pitRun) game.Location {
	steps := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	dx, dy := steps[r.dir][0], steps[r.dir][1]
	return game.Location{X: r.edge.X + dx*20, Y: r.edge.Y + dy*20, Z: r.edge.Z}
}

// pitViewers answers the players who see a pit event
// (Pitfalls.Hunter.js viewers, :359-362).
func (s *shared) pitViewers(p *game.Player, trap *hunterTrap) []*game.Player {
	seen := map[*game.Player]bool{}
	var out []*game.Player
	add := func(player *game.Player) {
		if player != nil && !seen[player] && player.PrivateArea() == trap.area {
			seen[player] = true
			out = append(out, player)
		}
	}
	add(p)
	if s.playersFunc != nil {
		for _, player := range s.playersFunc() {
			add(player)
		}
	}
	return out
}

// pitKnockBack knocks a player standing on the landing back
// two tiles (Pitfalls.Hunter.js knockBack, :364-379). The
// blocked-tile read (RegionManager.blocked) has no Go seam,
// so the knock-back is not refused on a blocked tile — see
// the report.
func (s *shared) pitKnockBack(p *game.Player, r *pitRun) {
	if p == nil {
		return
	}
	at, l := p.Location(), r.landing
	steps := [][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	dx, dy := steps[r.dir][0], steps[r.dir][1]
	under := at.Z == l.Z && at.X >= l.X && at.X < l.X+r.size && at.Y >= l.Y && at.Y < l.Y+r.size
	if !under || p.ForceMovement() != nil || s.actions[p] != nil {
		return
	}
	to := game.Location{X: at.X + dx*pitKnockTiles, Y: at.Y + dy*pitKnockTiles, Z: at.Z}
	p.MovementQueue().Reset(true)
	p.SetForceMovement(&game.ForceMovement{
		Start: at, Delta: game.Location{X: to.X - at.X, Y: to.Y - at.Y},
		Speed: pitKnockStart, ReverseSpeed: pitKnockEnd, Direction: r.dir, Animation: pitKnockAnim,
	})
	p.SetLocation(to)
	hunterSound(p, pitKnockSound, pitKnockDelay)
	movement := p.ForceMovement()
	s.ensurePitfallState()
	s.pitfallState.later = append(s.pitfallState.later, pitLater{
		due: s.tick + pitKnockTicks,
		run: func() {
			if p.ForceMovement() == movement {
				p.SetForceMovement(nil)
			}
		},
	})
}

// pitFall is Pitfalls.fall (Pitfalls.Hunter.js:381-391).
func (s *shared) pitFall(npc *game.NPC, r *pitRun) {
	creature := r.state.creature
	r.fallen = true
	s.setPitState(r.trap, "closing", nil, trapPitClosingValue)
	anim := animCatFall
	if s.pitAntelope(creature) {
		anim = animAntelopeFall
	}
	npc.PerformAnimation(anim, 0)
	graphic := 933
	if r.value == 4 {
		graphic = 935
	}
	npc.PerformGraphic(graphic, 0, 0)
	s.pitSound(r.trap, pitCollapseSound, s.pitCenter(r.trap))
	npc.MovementQueue().SetBlockMovement(r.blocked)
	s.hide(npc, pitFullAfterFall+1, pitFullAfterFall)
}

// pitAbort frees a creature whose pit went before it fell
// (Pitfalls.Hunter.js abort, :394-398).
func (s *shared) pitAbort(npc *game.NPC, r *pitRun) {
	if s.pitfallState == nil {
		return
	}
	delete(s.pitfallState.runs, npc)
	npc.MovementQueue().SetBlockMovement(r.blocked)
	if s.reserved[npc] {
		delete(s.reserved, npc)
	}
}

// pitLand is Pitfalls.land (Pitfalls.Hunter.js:400-413). Go
// has no telejump seam, so SetLocation stands in — see the
// report.
func (s *shared) pitLand(npc *game.NPC, r *pitRun) {
	if s.pitfallState == nil {
		return
	}
	delete(s.pitfallState.runs, npc)
	if !npc.IsRegistered() {
		return
	}
	npc.SetLocation(r.landing)
	ahead := s.pitAhead(r)
	npc.SetPositionToFace(&ahead)
	if r.state.player.IsRegistered() {
		s.pitKnockBack(r.state.player, r)
	}
	resume := func() {
		if !npc.IsRegistered() {
			return
		}
		npc.MovementQueue().SetBlockMovement(r.blocked)
		if s.pitfallState != nil && s.pitfallState.teased[npc] == r.state {
			npc.SetFollowing(r.state.player)
		}
	}
	r.state.paused = true
	if r.at+pitLeapBiteTick > r.state.attack {
		r.state.attack = r.at + pitLeapBiteTick
	}
	s.pitfallState.later = append(s.pitfallState.later, pitLater{
		due: r.at + pitResumeTick,
		run: func() {
			r.state.paused = false
			resume()
		},
	})
}

// pitSound plays a pit area sound (Pitfalls.Hunter.js
// pitSound, :415-417).
func (s *shared) pitSound(trap *hunterTrap, soundID int, at ...game.Location) {
	if soundID <= 0 {
		return
	}
	tile := s.pitCenter(trap)
	if len(at) > 0 {
		tile = at[0]
	}
	hunterAreaSound(trap.player, soundID, tile, pitSoundRange)
}

// processPitfalls is Pitfalls.process
// (Pitfalls.Hunter.js:419-435).
func (s *shared) processPitfalls() {
	if s.pitfallState == nil {
		return
	}
	for npc, r := range s.pitfallState.runs {
		s.pitAdvance(npc, r)
	}
	for i := len(s.pitfallState.later) - 1; i >= 0; i-- {
		if s.tick >= s.pitfallState.later[i].due {
			run := s.pitfallState.later[i].run
			s.pitfallState.later = append(s.pitfallState.later[:i], s.pitfallState.later[i+1:]...)
			run()
		}
	}
	for _, state := range s.pitfallState.teased {
		p, npc := state.player, state.npc
		if _, running := s.pitfallState.runs[npc]; running || state.paused {
			continue
		}
		if s.tick >= state.due || !npc.IsRegistered() || !npc.Visible || !p.IsRegistered() ||
			!s.nearbyNPC(p, npc, pitChaseRange) {
			s.pitRelease(state)
			continue
		}
		if npc.GetFollowing() == nil || npc.FollowingPlayer() != p {
			npc.SetFollowing(p)
		}
		if s.tick >= state.attack && s.pitTouching(npc, p) && p.ForceMovement() == nil {
			state.attack = s.tick + pitBiteEvery
			s.pitBite(state)
		}
	}
}

// pitTouching reports whether a creature stands next to the
// player (Pitfalls.Hunter.js touching, :438-444).
func (s *shared) pitTouching(npc *game.NPC, p *game.Player) bool {
	at, loc := npc.Location(), p.Location()
	size := npc.Size()
	if at.Z != loc.Z || npc.PrivateArea() != p.PrivateArea() {
		return false
	}
	gap := func(point, start int) int {
		return maxInt(0, maxInt(start-point, point-(start+size-1)))
	}
	return maxInt(gap(loc.X, at.X), gap(loc.Y, at.Y)) <= 1
}

// pitBite is Pitfalls.bite (Pitfalls.Hunter.js:446-465).
func (s *shared) pitBite(state *pitTease) {
	p, npc, creature := state.player, state.npc, state.creature
	npc.PerformAnimation(pitBiteAnim, 0)
	loc := p.Location()
	npc.SetPositionToFace(&loc)
	hunterSound(p, pitBiteSound, 0)
	gear := [][3]int{
		{s.hunterItemID("KYATT_HAT"), s.hunterItemID("KYATT_TOP"), s.hunterItemID("KYATT_LEGS")},
		{s.hunterItemID("GRAAHK_HEADDRESS"), s.hunterItemID("GRAAHK_TOP"), s.hunterItemID("GRAAHK_LEGS")},
		{s.hunterItemID("LARUPIA_HAT"), s.hunterItemID("LARUPIA_TOP"), s.hunterItemID("LARUPIA_LEGS")},
	}
	multipliers := []float64{0.4, 0.6, 0.8}
	multiplier := 1.0
	for i, set := range gear {
		worn := true
		for _, id := range set {
			found := false
			for _, item := range p.Equipment().Items() {
				if item.ID() == id {
					found = true
				}
			}
			if !found {
				worn = false
			}
		}
		if worn {
			multiplier = multipliers[i]
		}
	}
	max := 5
	if creature.NPC == s.creatureNPCID("SABRE_TOOTHED_KYATT") || creature.NPC == s.creatureNPCID("HORNED_GRAAHK") {
		max = 7
	}
	protected := game.PrayerActive(&p.Mobile, game.PrayerProtectFromMelee)
	damage := 0
	if !protected {
		damage = int(float64(roll(0, max)) * multiplier)
	}
	if !protected {
		p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	}
	if p.ForceMovement() == nil && s.actions[p] == nil {
		if block := p.GetBlockAnim(); block >= 0 {
			p.PerformAnimation(block, 0)
		}
	}
	if damage > 0 {
		hunterSound(p, []int{518, 519, 520, 521}[roll(0, 3)], pitBiteSoundDelay)
	} else {
		hunterSound(p, pitBiteBlock, pitBiteSoundDelay)
	}
}
