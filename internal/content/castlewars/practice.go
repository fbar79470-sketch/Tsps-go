package castlewars

// Practice bot tools (Practice.CastleWars.js): the scorer
// and defender behaviours' barricade handling and defender
// combat, consumed by the Castle Wars bots (slice 3). The
// helpers take their NPC list and clock as inputs and read
// the emit/route seams on suppliesState, because content
// has no world NPC list, item-on-npc emit or long-route
// planner yet; nil seams fail closed (the tool reports
// failure instead of acting blind).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	practiceScorer   = "scorer"
	practiceDefender = "defender"

	practiceRunning = "running"
	practiceFailure = "failure"

	practiceClearReactionMs     = 1200
	practiceClearTimeoutMs      = 8000
	practiceClearRetryMs        = 6000
	practiceDefenceIntervalMs   = 6000
	practiceDefenceEnemyRange   = 8
	practiceDefenceLightTimeout = 3000
	practiceActionIntervalMs    = 600

	itemZamorakianHasta = 11889
	itemKodaiWand       = 21006
)

// practiceCtx is one bot tick's inputs.
type practiceCtx struct {
	player *game.Player
	nowMs  int64
	npcs   []*game.NPC
}

// practiceState is one practice bot's tool state (the
// upstream behaviour state fields these tools read/write).
type practiceState struct {
	role         string
	goal         *game.Location // practiceGoal
	post         *game.Location // practicePost
	defenderPost *game.Location
	pendingClimb bool

	pendingClear *practicePendingClear
	clearBackoff *practiceClearBackoff
	defenceLight *practiceDefenceLight

	nextToolAt         int64
	nextBarricadeAt    int64
	nextDefencePlaceAt int64
}

type practicePendingClear struct {
	npc       *game.NPC
	goalKey   string
	startedAt int64
	at        int64
}

type practiceClearBackoff struct {
	npc     *game.NPC
	goalKey string
	until   int64
}

type practiceDefenceLight struct {
	npc *game.NPC
	at  int64
}

func isPracticeRole(role string) bool {
	return role == practiceScorer || role == practiceDefender
}

// practiceGear equips id in slot, reporting a change.
func practiceGear(p *game.Player, slot, id int) bool {
	if p.Equipment().ItemAt(slot).ID() == id {
		return false
	}
	p.Equipment().Set(slot, game.NewItem(id, 1))
	return true
}

// practiceSupply tops an inventory item up to amount.
func practiceSupply(p *game.Player, id, amount int) {
	if have := p.Inventory().GetAmount(id); have < amount {
		p.Inventory().Adds(id, amount-have)
	}
}

func tileDistance(a, b game.Location) int {
	return abs(a.X-b.X) + abs(a.Y-b.Y)
}

// practiceBarricadeTeam is the team a barricade NPC belongs
// to, by its standard-world variant id.
func practiceBarricadeTeam(npc *game.NPC) team {
	if npc == nil {
		return teamNone
	}
	switch npc.ContentID() {
	case npcBarricadeSaradomin, npcBarricadeSaradomin + 1: // +1 is the burning form
		return teamSaradomin
	case npcBarricadeZamorak, npcBarricadeZamorak + 1:
		return teamZamorak
	}
	return teamNone
}

// practiceBarricadeBurning reports the burning form (the
// transformation id is the barricade id + 1, and ContentID
// carries it while transformed).
func practiceBarricadeBurning(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	id := npc.ContentID()
	return id == npcBarricadeSaradomin+1 || id == npcBarricadeZamorak+1
}

func isPracticeBarricade(npc *game.NPC) bool {
	return practiceBarricadeTeam(npc) != teamNone
}

func practiceSameAreaAndFloor(p *game.Player, npc *game.NPC) bool {
	return npc.Location().Z == p.Location().Z &&
		npc.PrivateArea() == p.PrivateArea()
}

// practiceReachable reports whether p can reach the NPC
// (PathFinder.reachedEntity; the seam defaults to same or
// adjacent tile).
func (s *state) practiceReachable(p *game.Player, npc *game.NPC) bool {
	if p.Location() == npc.Location() {
		return true
	}
	if reached := s.sup().reachedEntity; reached != nil {
		return reached(p, npc)
	}
	return tileDistance(p.Location(), npc.Location()) <= 1
}

func practiceInTeamRespawn(t team, loc game.Location) bool {
	return t != teamNone && teams[t].respawnBounds.Inside(loc)
}

func (s *state) practiceInRespawn(p *game.Player, loc game.Location) bool {
	return practiceInTeamRespawn(s.teamOf(p), loc)
}

func (s *state) practiceInAnyRespawn(p *game.Player, loc game.Location) bool {
	if s.practiceInRespawn(p, loc) {
		return true
	}
	return practiceInTeamRespawn(s.teamOf(p).opposing(), loc)
}

// practiceUseOnBarricade uses an inventory item on a
// barricade through the item-on-npc emit, keeping tool
// supplies topped up for the session.
func (s *state) practiceUseOnBarricade(p *game.Player, npc *game.NPC, itemID int, allowOverlap bool) bool {
	if npc == nil || !isPracticeBarricade(npc) || !practiceSameAreaAndFloor(p, npc) {
		return false
	}
	loc, npcLoc := p.Location(), npc.Location()
	if s.practiceInRespawn(p, loc) || s.practiceInAnyRespawn(p, npcLoc) {
		return false
	}
	dx, dy := abs(npcLoc.X-loc.X), abs(npcLoc.Y-loc.Y)
	overlapping := dx == 0 && dy == 0
	cardinal := dx+dy == 1
	// Overlap is only for a freshly placed barricade being
	// lit; the native handler steps aside.
	if !cardinal && !(overlapping && allowOverlap && itemID == itemTinderbox) {
		return false
	}
	if !overlapping && !s.practiceReachable(p, npc) {
		return false
	}
	if itemID == itemBucketOfWater && !p.Inventory().Contains(itemID) {
		p.Inventory().Delete(itemBucket, 1)
	}
	practiceSupply(p, itemID, 1)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == itemID {
			slot = i
			break
		}
	}
	if slot < 0 {
		return false
	}
	emit := s.sup().emitItemOnNpc
	if emit == nil {
		return false
	}
	return emit(&plugins.PluginItemOnNpcEvent{
		Player: p, Target: npc, NpcID: npc.ContentID(),
		TargetIndex: npc.GetIndex(),
		Item:        p.Inventory().Items()[slot], ItemID: itemID, Slot: slot,
	})
}

// practiceNearestBarricade finds the closest reachable
// barricade within radius (Manhattan).
func (s *state) practiceNearestBarricade(p *game.Player, npcs []*game.NPC, radius int) *game.NPC {
	var nearest *game.NPC
	distance := radius + 1
	for _, npc := range npcs {
		if npc == nil || !isPracticeBarricade(npc) || !practiceSameAreaAndFloor(p, npc) {
			continue
		}
		if next := tileDistance(p.Location(), npc.Location()); next < distance &&
			s.practiceReachable(p, npc) {
			nearest, distance = npc, next
		}
	}
	return nearest
}

func practiceGoalKey(goal *game.Location) string {
	if goal == nil {
		return ""
	}
	return itoa(goal.X) + "," + itoa(goal.Y) + "," + itoa(goal.Z)
}

// practiceQueuedNextPosition is the next queued tile that
// is not the player's own.
func practiceQueuedNextPosition(p *game.Player) *game.Location {
	for _, point := range p.MovementQueue().Points() {
		if point != p.Location() {
			next := point
			return &next
		}
	}
	return nil
}

// practiceNextRouteTile is the next tile movement is
// actually taking, preferring the queued path over a
// derived one.
func practiceNextRouteTile(p *game.Player, goal *game.Location) *game.Location {
	if goal == nil {
		return nil
	}
	if queued := practiceQueuedNextPosition(p); queued != nil {
		return queued
	}
	p.MovementQueue().RequestWalk(*goal, nil)
	return practiceQueuedNextPosition(p)
}

type practiceStep struct {
	loc      game.Location
	diagonal bool
}

// practiceIntendedStep is the cardinal/diagonal step toward
// next, or nil when movement can still advance diagonally
// or there is no step.
func practiceIntendedStep(p *game.Player, next *game.Location) *practiceStep {
	if next == nil {
		return nil
	}
	loc := p.Location()
	if next.Z != loc.Z {
		return nil
	}
	dx, dy := signOf(next.X-loc.X), signOf(next.Y-loc.Y)
	if dx == 0 && dy == 0 {
		return nil
	}
	if dx != 0 && dy != 0 {
		// Match movement's diagonal/cardinal fallbacks: only
		// clear when none can advance.
		movement := p.MovementQueue()
		for _, step := range [][2]int{{dx, dy}, {dx, 0}, {0, dy}} {
			if movement.CanWalkTo(loc.Transform(step[0], step[1]), loc) {
				return nil
			}
		}
	}
	return &practiceStep{
		loc:      game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z},
		diagonal: dx != 0 && dy != 0,
	}
}

func signOf(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}
	return 0
}

// practiceBarricadeBlocksNext reports whether the barricade
// blocks the intended next step.
func (s *state) practiceBarricadeBlocksNext(p *game.Player, npc *game.NPC, next *game.Location) bool {
	if next == nil || !isPracticeBarricade(npc) || !npc.IsRegistered() ||
		npc.CurrentHitpoints() <= 0 || !practiceSameAreaAndFloor(p, npc) {
		return false
	}
	loc, npcLoc := p.Location(), npc.Location()
	if s.practiceInRespawn(p, loc) || s.practiceInAnyRespawn(p, npcLoc) {
		return false
	}
	step := practiceIntendedStep(p, next)
	if step == nil || tileDistance(loc, npcLoc) != 1 {
		return false
	}
	var blocks bool
	if step.diagonal {
		blocks = (npcLoc.X == step.loc.X && npcLoc.Y == loc.Y) ||
			(npcLoc.X == loc.X && npcLoc.Y == step.loc.Y)
	} else {
		blocks = npcLoc.X == step.loc.X && npcLoc.Y == step.loc.Y
	}
	return blocks && s.practiceReachable(p, npc)
}

func (s *state) practiceBarricadeBlocksGoal(p *game.Player, npc *game.NPC, goal *game.Location) bool {
	return s.practiceBarricadeBlocksNext(p, npc, practiceNextRouteTile(p, goal))
}

// practiceBlockingBarricade finds the nearest barricade
// blocking the route to goal.
func (s *state) practiceBlockingBarricade(p *game.Player, npcs []*game.NPC, goal *game.Location) *game.NPC {
	next := practiceNextRouteTile(p, goal)
	if next == nil {
		return nil
	}
	var best *game.NPC
	bestDistance := 0
	for _, npc := range npcs {
		if !s.practiceBarricadeBlocksNext(p, npc, next) {
			continue
		}
		if distance := tileDistance(p.Location(), npc.Location()); best == nil || distance < bestDistance {
			best, bestDistance = npc, distance
		}
	}
	return best
}

func (s *state) practiceStillBlocking(p *game.Player, npcs []*game.NPC, npc *game.NPC, goal *game.Location) bool {
	found := false
	for _, candidate := range npcs {
		if candidate == npc {
			found = true
			break
		}
	}
	return found && s.practiceBarricadeBlocksNext(p, npc, practiceNextRouteTile(p, goal))
}

// practiceWalkAroundBarricades routes around barricades
// instead of dismantling the team's practice course. The
// long-route planner is a seam; without it this fails and
// the caller clears the barricade as upstream would when
// no route exists.
func (s *state) practiceWalkAroundBarricades(ctx practiceCtx, goal *game.Location) bool {
	p := ctx.player
	plan := s.sup().planRoute
	if plan == nil || goal == nil {
		return false
	}
	blocked := map[[2]int]bool{}
	for _, npc := range ctx.npcs {
		if isPracticeBarricade(npc) && practiceSameAreaAndFloor(p, npc) {
			at := npc.Location()
			blocked[[2]int{at.X, at.Y}] = true
		}
	}
	waypoints := plan(p, p.Location(), *goal, blocked)
	if len(waypoints) == 0 {
		return false
	}
	movement := p.MovementQueue()
	movement.Reset(false)
	for _, point := range waypoints {
		movement.AddCheckpoint(point)
	}
	return true
}

// practiceScorerTools clears a barricade blocking the
// scorer's (or a returning defender's) route: explosive
// potion, or a bucket of water on a burning one, after a
// reaction beat and with a timeout/backoff.
func (s *state) practiceScorerTools(ctx practiceCtx, st *practiceState) string {
	p := ctx.player
	goal := st.goal
	key := practiceGoalKey(goal)
	playerInSpawn := s.practiceInRespawn(p, p.Location())
	pending := st.pendingClear
	if pending != nil && (playerInSpawn || pending.goalKey != key ||
		!s.practiceStillBlocking(p, ctx.npcs, pending.npc, goal)) {
		st.pendingClear = nil
		pending = nil
	}
	if playerInSpawn {
		return practiceFailure
	}
	if pending == nil {
		npc := s.practiceBlockingBarricade(p, ctx.npcs, goal)
		if npc == nil {
			return practiceFailure
		}
		if st.role == practiceDefender && st.defenderPost != nil &&
			npc.Location() == *st.defenderPost {
			return practiceFailure
		}
		if st.role == practiceDefender &&
			practiceBarricadeTeam(npc) == s.teamOf(p) &&
			s.practiceWalkAroundBarricades(ctx, goal) {
			return practiceRunning
		}
		if st.clearBackoff != nil && st.clearBackoff.npc == npc &&
			st.clearBackoff.goalKey == key && ctx.nowMs < st.clearBackoff.until {
			return practiceFailure
		}
		// React to a newly selected obstruction after the
		// same beat a player would need.
		st.pendingClear = &practicePendingClear{
			npc: npc, goalKey: key,
			startedAt: ctx.nowMs, at: ctx.nowMs + practiceClearReactionMs,
		}
		return practiceRunning
	}
	if ctx.nowMs-pending.startedAt >= practiceClearTimeoutMs {
		st.clearBackoff = &practiceClearBackoff{
			npc: pending.npc, goalKey: key, until: ctx.nowMs + practiceClearRetryMs,
		}
		st.pendingClear = nil
		return practiceFailure
	}
	if ctx.nowMs < pending.at {
		return practiceRunning
	}
	itemID := itemExplosivePotion
	if practiceBarricadeBurning(pending.npc) {
		itemID = itemBucketOfWater
	}
	s.practiceUseOnBarricade(p, pending.npc, itemID, false)
	pending.at = ctx.nowMs + practiceClearReactionMs
	st.nextToolAt = pending.at
	return practiceRunning
}

// practiceDefenderTools maintains the defender's blockade:
// douse a quiet own barricade, light one an intruder is
// crossing, and place a fresh barricade at the post.
func (s *state) practiceDefenderTools(ctx practiceCtx, st *practiceState, target *game.Player) string {
	p := ctx.player
	if s.practiceInAnyRespawn(p, p.Location()) {
		return practiceFailure
	}
	if npc := s.practiceNearestBarricade(p, ctx.npcs, 1); npc != nil && ctx.nowMs >= st.nextToolAt {
		own := practiceBarricadeTeam(npc) == s.teamOf(p) && s.teamOf(p) != teamNone
		burning := practiceBarricadeBurning(npc)
		intruderClose := target != nil && p.Location().Distance(target.Location()) <= 3
		overlapping := p.Location() == npc.Location()
		// Keep a burning blockade while an intruder is on
		// it; a quiet own barricade is saved from an adjacent
		// tile (the native handler cannot douse while
		// standing on it).
		itemID := 0
		switch {
		case burning && own && !intruderClose && !overlapping:
			itemID = itemBucketOfWater
		case !burning && intruderClose:
			itemID = itemTinderbox
		}
		if itemID != 0 {
			used := s.practiceUseOnBarricade(p, npc, itemID, itemID == itemTinderbox)
			st.nextToolAt = ctx.nowMs + 1800
			if used {
				return practiceRunning
			}
		}
	}
	if st.post == nil || p.Location() != *st.post {
		return practiceFailure
	}
	if ctx.nowMs < st.nextBarricadeAt {
		return practiceFailure
	}
	if s.barricadeCountOf(s.teamOf(p)) >= s.barricadeLimit() {
		return practiceFailure
	}
	practiceSupply(p, itemBarricade, 1)
	before := p.Inventory().GetAmount(itemBarricade)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == itemBarricade {
			slot = i
			break
		}
	}
	if slot < 0 || s.api == nil {
		return practiceFailure
	}
	s.api.EmitItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: itemBarricade, Slot: slot,
		ClickType: 1, Option: "Set-up",
	})
	placed := p.Inventory().GetAmount(itemBarricade) < before
	if placed {
		st.nextBarricadeAt = ctx.nowMs + 6000
	} else {
		st.nextBarricadeAt = ctx.nowMs + 1200
	}
	if !placed {
		return practiceFailure
	}
	st.nextToolAt = ctx.nowMs + practiceActionIntervalMs
	return practiceRunning
}

// barricadeCountOf is a team's live barricade count (the
// status overlay's count; worker A's barricades maintain
// it).
func (s *state) barricadeCountOf(t team) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t == teamNone {
		return 0
	}
	return s.barricadeCount[t]
}

func practiceFindBarricadeAt(p *game.Player, npcs []*game.NPC, loc game.Location) *game.NPC {
	for _, npc := range npcs {
		if isPracticeBarricade(npc) && npc.Location() == loc &&
			practiceSameAreaAndFloor(p, npc) {
			return npc
		}
	}
	return nil
}

func practiceBehindTravel(p *game.Player, targetLoc, travel game.Location) bool {
	loc := p.Location()
	dx, dy := signOf(travel.X-loc.X), signOf(travel.Y-loc.Y)
	if dx == 0 && dy == 0 {
		return false
	}
	return (targetLoc.X-loc.X)*dx+(targetLoc.Y-loc.Y)*dy < 0
}

// practiceScorerDefence drops a defensive barricade behind
// a pursuer, steps aside and lights it on the next beats.
// New placements are throttled; finishing an already
// placed one is not.
func (s *state) practiceScorerDefence(ctx practiceCtx, st *practiceState, target *game.Player) string {
	p := ctx.player
	loc := p.Location()
	if s.practiceInRespawn(p, loc) {
		st.defenceLight = nil
		return practiceFailure
	}
	if pending := st.defenceLight; pending != nil {
		npc := pending.npc
		if npc == nil || !isPracticeBarricade(npc) || !practiceSameAreaAndFloor(p, npc) {
			st.defenceLight = nil
			return practiceFailure
		}
		if practiceBarricadeBurning(npc) {
			st.defenceLight = nil
			return practiceRunning
		}
		if ctx.nowMs-pending.at > practiceDefenceLightTimeout {
			st.defenceLight = nil
			return practiceFailure
		}
		distance := tileDistance(loc, npc.Location())
		if distance > 1 {
			st.defenceLight = nil
			return practiceFailure
		}
		if distance == 0 {
			return practiceRunning
		}
		if !s.practiceUseOnBarricade(p, npc, itemTinderbox, false) {
			st.defenceLight = nil
			return practiceFailure
		}
		if practiceBarricadeBurning(npc) {
			st.defenceLight = nil
		}
		return practiceRunning
	}
	if target == nil || ctx.nowMs < st.nextDefencePlaceAt {
		return practiceFailure
	}
	goal := st.goal
	if goal == nil || *goal == loc {
		return practiceFailure
	}
	movement := p.MovementQueue()
	travel := practiceQueuedNextPosition(p)
	if travel == nil || movement.IsStepBlocked() || st.pendingClimb {
		return practiceFailure
	}
	targetLoc := target.Location()
	if targetLoc.Z != loc.Z {
		return practiceFailure
	}
	if maxInt(abs(targetLoc.X-loc.X), abs(targetLoc.Y-loc.Y)) > practiceDefenceEnemyRange {
		return practiceFailure
	}
	if target.PrivateArea() != p.PrivateArea() || !practiceBehindTravel(p, targetLoc, *travel) {
		return practiceFailure
	}
	if st.pendingClear != nil || s.practiceBlockingBarricade(p, ctx.npcs, goal) != nil {
		return practiceFailure
	}
	if s.barricadeCountOf(s.teamOf(p)) >= s.barricadeLimit() {
		return practiceFailure
	}
	dx, dy := signOf(travel.X-loc.X), signOf(travel.Y-loc.Y)
	var exit *game.Location
	for _, step := range [][2]int{{dx, 0}, {0, dy}} {
		if step[0] == 0 && step[1] == 0 {
			continue
		}
		candidate := loc.Transform(step[0], step[1])
		if movement.CanWalkTo(candidate, loc) {
			exit = &candidate
			break
		}
	}
	if exit == nil {
		return practiceFailure
	}
	practiceSupply(p, itemBarricade, 1)
	before := p.Inventory().GetAmount(itemBarricade)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == itemBarricade {
			slot = i
			break
		}
	}
	if slot < 0 || s.api == nil {
		return practiceFailure
	}
	s.api.EmitItemAction(&plugins.PluginItemActionEvent{
		Player: p, ItemID: itemBarricade, Slot: slot,
		ClickType: 1, Option: "Set-up",
	})
	st.nextDefencePlaceAt = ctx.nowMs + practiceDefenceIntervalMs
	if p.Inventory().GetAmount(itemBarricade) >= before {
		return practiceFailure
	}
	// Stop the route for the short place/step-off/light
	// sequence; the next beats pause anyway.
	movement.Reset(false)
	movement.AddCheckpoint(*exit)
	if placed := practiceFindBarricadeAt(p, ctx.npcs, loc); placed != nil {
		st.defenceLight = &practiceDefenceLight{npc: placed, at: ctx.nowMs}
	}
	return practiceRunning
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// practiceIceSpells are the defender's freeze spells, best
// first (CombatSpells ICE_BARRAGE/BLITZ/BURST/RUSH).
var practiceIceSpells = []struct {
	id    int
	level int
}{
	{12891, 94}, {12871, 82}, {12881, 70}, {12861, 58},
}

// practiceDefenderAttack freezes the intruder with the best
// ice spell the defender can cast, or spears a frozen
// adjacent target with a Zamorakian hasta special.
func (s *state) practiceDefenderAttack(ctx practiceCtx, st *practiceState, target *game.Player) string {
	if target == nil {
		return practiceFailure
	}
	p := ctx.player
	spear := p.Location().Distance(target.Location()) == 1 &&
		target.GetTimers().Has(game.TimerKeyFreeze) &&
		p.GetCombat().SpecialPercentage() >= 25
	weapon := itemKodaiWand
	if spear {
		weapon = itemZamorakianHasta
	}
	if practiceGear(p, game.WeaponSlot, weapon) {
		p.Equipment().RefreshItems()
		game.AssignWeaponInterface(p)
	}
	if spear {
		p.GetCombat().SetCastSpell(nil)
		game.SetAutocast(p, nil)
		p.GetCombat().SetSpecialActivated(true)
		p.GetCombat().Attack(&target.Mobile)
		return practiceRunning
	}
	p.GetCombat().SetSpecialActivated(false)
	level := p.Skills().CurrentLevel(game.SkillMagic)
	var spell game.CombatSpell
	for _, ice := range practiceIceSpells {
		if ice.level <= level {
			spell = game.GetCombatSpell(ice.id)
			break
		}
	}
	if spell == nil {
		p.GetCombat().Attack(&target.Mobile)
		return practiceRunning
	}
	game.SetAutocast(p, spell)
	p.GetCombat().CastSpellOn(&target.Mobile, spell)
	return practiceRunning
}
