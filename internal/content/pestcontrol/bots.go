package pestcontrol

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Bots.PestControl.js: roles and per-tick behaviour. The
// upstream behaviour tree collapses to the same selector order
// evaluated once per match tick.
const (
	roleDefender = "defender"
	roleAttacker = "attacker"
	roleRepairer = "repairer"

	botRoleAttr  = "pest-control:bot-role"
	botSquadAttr = "pest-control:bot-squad"

	squads           = 4
	maxDefenders     = 4
	repairLogs       = 12
	walkRetryMs      = 600
	objectClickMs    = 1200
	stuckTimeoutMs   = 8000
	attackerEngage   = 6
	spinnerEngage    = 10
	defenderEngage   = 6
	defenderLeash    = 12
	repairerEngage   = 8
	gateClearRadius  = 2
	gateLeaveRadius  = 4
	openOption       = 1
	repairOption     = 3
	repairerPostDist = 3
)

var repairerThresholds = []int{8, 12}

var fortBounds = game.NewBoundary(2643, 2670, 2585, 2624, 0)

type gateTiles struct {
	inside, outside [2]int
	away            [2]int
}

var gateData = map[string]gateTiles{
	"west":  {inside: [2]int{2644, 2592}, outside: [2]int{2642, 2592}, away: [2]int{-1, 0}},
	"east":  {inside: [2]int{2669, 2592}, outside: [2]int{2671, 2592}, away: [2]int{1, 0}},
	"south": {inside: [2]int{2656, 2586}, outside: [2]int{2656, 2584}, away: [2]int{0, -1}},
}

var gateOrder = []string{"west", "south", "east"}
var portalGates = map[string]string{"purple": "west", "blue": "east", "yellow": "south", "red": "south"}

var stagingOffsets = [][2]int{
	{-2, -2}, {2, -2}, {-2, 2}, {2, 2}, {0, -3}, {0, 3}, {-3, 0}, {3, 0},
	{-3, -3}, {3, -3}, {-3, 3}, {3, 3}, {-1, -3}, {1, 3},
}
var knightPostOffsets = [][2]int{
	{-2, 1}, {-1, 1}, {0, 1}, {1, 1}, {2, 1},
	{-2, 0}, {-1, 0}, {1, 0}, {2, 0},
	{-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1},
}
var repairerLaterals = []int{0, 2, -2, 4, -4}

type assignment struct {
	role  string
	squad int // -1 for defenders
	post  int
}

func assignRoles(count int) []assignment {
	if count <= 0 {
		return nil
	}
	defenders := 0
	if count >= 2 {
		defenders = min(maxDefenders, max(1, (count+5)/6)) // ceil(count/6)
	}
	repairers := 0
	for _, threshold := range repairerThresholds {
		if count >= threshold {
			repairers++
		}
	}
	attackers := count - defenders - repairers
	var roles []assignment
	for i := 0; i < defenders; i++ {
		roles = append(roles, assignment{role: roleDefender, squad: -1, post: i})
	}
	for i := 0; i < attackers; i++ {
		roles = append(roles, assignment{role: roleAttacker, squad: i % squads, post: i / squads})
	}
	for i := 0; i < repairers; i++ {
		roles = append(roles, assignment{role: roleRepairer, squad: i % squads, post: i})
	}
	return roles
}

func chebyshev(loc game.Location, x, y int) int {
	return max(abs(loc.X-x), abs(loc.Y-y))
}
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func insideFort(loc game.Location) bool { return fortBounds.Inside(loc) }

func squadPortal(m *match, squad int) *portal {
	var alive []*portal
	for _, key := range m.shieldOrder {
		if p := m.portals[key]; p != nil && !p.dead {
			alive = append(alive, p)
		}
	}
	if len(alive) == 0 {
		return nil
	}
	return alive[squad%len(alive)]
}

func (m *match) livePest(npc *game.NPC) bool {
	info := m.npcs[npc]
	return info != nil && isPest(info.kind) && npc.CurrentHitpoints() > 0
}

func nearestNPC(loc game.Location, candidates []*game.NPC, maxDistance int) *game.NPC {
	var best *game.NPC
	bestDistance := maxDistance + 1
	for _, npc := range candidates {
		at := npc.Location()
		if d := chebyshev(loc, at.X, at.Y); d < bestDistance {
			best, bestDistance = npc, d
		}
	}
	return best
}

// chooseDefenceTarget: pests hitting the knight (his attacker or
// a hit queued on him), one at random.
func (m *match) chooseDefenceTarget(candidates []*game.NPC) *game.NPC {
	knight := m.knight
	if knight == nil {
		return nil
	}
	attacker := knight.GetCombat().Attacker()
	var engaged []*game.NPC
	for _, npc := range candidates {
		if !m.livePest(npc) || npc.GetCombat().Target() != &knight.Mobile {
			continue
		}
		if &npc.Mobile != attacker && !knight.GetCombat().HitQueue().HasPendingHitFrom(&npc.Mobile) {
			continue
		}
		engaged = append(engaged, npc)
	}
	if len(engaged) == 0 {
		return nil
	}
	return engaged[m.s.randInt(0, len(engaged)-1)]
}

func (m *match) chooseDefenderTarget(canReach func(*game.NPC) bool) *game.NPC {
	var reachable, all []*game.NPC
	for npc := range m.npcs {
		all = append(all, npc)
		if canReach(npc) {
			reachable = append(reachable, npc)
		}
	}
	_ = all
	if engaged := m.chooseDefenceTarget(reachable); engaged != nil {
		return engaged
	}
	var approaching []*game.NPC
	for _, npc := range reachable {
		if m.livePest(npc) && insideFort(npc.Location()) {
			approaching = append(approaching, npc)
		}
	}
	return nearestNPC(m.knight.Location(), approaching, defenderEngage)
}

// chooseAttackTarget: spinner on the squad portal, then the
// unshielded portal, then nearest pest, then the bot's attacker.
func (m *match) chooseAttackTarget(p *game.Player, portal *portal, engageRange int) *game.NPC {
	loc := p.Location()
	if insideFort(loc) {
		return nil
	}
	var pests []*game.NPC
	for npc := range m.npcs {
		if m.livePest(npc) && !insideFort(npc.Location()) {
			pests = append(pests, npc)
		}
	}
	if portal != nil && !portal.dead {
		var spinners []*game.NPC
		for _, npc := range pests {
			if info := m.npcs[npc]; info.kind == "spinner" && info.portalKey == portal.key {
				spinners = append(spinners, npc)
			}
		}
		if spinner := nearestNPC(loc, spinners, spinnerEngage); spinner != nil {
			return spinner
		}
		if !portal.shielded && portal.npc.CurrentHitpoints() > 0 {
			return portal.npc
		}
	}
	if nearby := nearestNPC(loc, pests, engageRange); nearby != nil {
		return nearby
	}
	if attacker := p.GetCombat().Attacker(); attacker != nil {
		if npc := attacker.AsNPC(); npc != nil {
			for _, pest := range pests {
				if pest == npc {
					return npc
				}
			}
		}
	}
	return nil
}

func nearestDamagedStructure(m *match, loc game.Location) *structure {
	inside := insideFort(loc)
	var best *structure
	bestDistance := 1 << 30
	for _, st := range m.structures {
		if st.damage <= 0 {
			continue
		}
		if st.kind != "gate" && insideFort(st.loc) != inside {
			continue
		}
		if d := chebyshev(loc, st.loc.X, st.loc.Y); d < bestDistance {
			best, bestDistance = st, d
		}
	}
	return best
}

func gateParts(m *match, name string) []*structure {
	var out []*structure
	for _, st := range m.structures {
		if st.kind == "gate" && st.group == name {
			out = append(out, st)
		}
	}
	return out
}

func gateClosed(parts []*structure) bool {
	if len(parts) == 0 {
		return false
	}
	for _, part := range parts {
		if !part.open && part.damage < part.maxDamage {
			return true
		}
	}
	return false
}

func gateOpen(parts []*structure) bool {
	if len(parts) == 0 {
		return false
	}
	anyOpen := false
	for _, part := range parts {
		if !part.open && part.damage < part.maxDamage {
			return false
		}
		if part.open && part.damage < part.maxDamage {
			anyOpen = true
		}
	}
	return anyOpen
}

func gateFor(portalKey string, detours int) string {
	base := 0
	for i, name := range gateOrder {
		if name == portalGates[portalKey] {
			base = i
		}
	}
	return gateOrder[(base+detours)%len(gateOrder)]
}

func repairerPost(gateName string, index int) [2]int {
	gate := gateData[gateName]
	lateral := repairerLaterals[index%len(repairerLaterals)]
	return [2]int{
		gate.outside[0] + gate.away[0]*repairerPostDist + gate.away[1]*lateral,
		gate.outside[1] + gate.away[1]*repairerPostDist + gate.away[0]*lateral,
	}
}

type progressState struct {
	destinationKey string
	lastTile       string
	lastMovedAt    int64
}

func trackProgress(st *progressState, loc game.Location, destinationKey string, nowMs int64, moving bool) bool {
	tile := fmt.Sprintf("%d,%d,%d", loc.X, loc.Y, loc.Z)
	if st.destinationKey != destinationKey || tile != st.lastTile {
		st.destinationKey = destinationKey
		st.lastTile = tile
		st.lastMovedAt = nowMs
		return false
	}
	if !moving && nowMs-st.lastMovedAt > stuckTimeoutMs {
		st.lastMovedAt = nowMs
		return true
	}
	return false
}

type bot struct {
	m      *match
	player *game.Player
	role   string
	squad  int
	post   int

	detours     int
	nextWalkAt  int64
	nextClickAt int64
	progress    progressState
	gateToClose string
}

func newBot(m *match, p *game.Player, a assignment) *bot {
	p.SetAttribute(botRoleAttr, a.role)
	if a.squad >= 0 {
		p.SetAttribute(botSquadAttr, a.squad)
	} else {
		p.SetAttribute(botSquadAttr, nil)
	}
	return &bot{m: m, player: p, role: a.role, squad: a.squad, post: a.post}
}

func equipRepairer(p *game.Player) int {
	inv := p.Inventory()
	if !inv.Contains(hammerItem) && inv.GetFreeSlots() > 0 {
		inv.Adds(hammerItem, 1)
	}
	logs := min(repairLogs, inv.GetFreeSlots())
	if logs > 0 {
		inv.Adds(logsItem, logs)
	}
	return logs
}

func (b *bot) tick(nowMs int64) {
	switch b.role {
	case roleDefender:
		if b.defend() {
			return
		}
		b.holdPost(nowMs)
	case roleRepairer:
		if b.repair(nowMs) {
			return
		}
		if b.fight(nil, repairerEngage) {
			return
		}
		b.goOut(nowMs, b.repairerPostTile())
	default:
		if b.fight(b.portal(), attackerEngage) {
			return
		}
		b.goOut(nowMs, b.stagingTile())
	}
}

func (b *bot) active() bool {
	if b.player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || b.m.players[b.player] == nil {
		b.progress.destinationKey = ""
		b.gateToClose = ""
		return false
	}
	return true
}

func (b *bot) portal() *portal {
	squad := b.squad
	if squad < 0 {
		squad = 0
	}
	return squadPortal(b.m, squad)
}

// walkTowards returns "running" or "stuck".
func (b *bot) walkTowards(nowMs int64, x, y int) string {
	if b.player.NeedsPlacement {
		return "running"
	}
	q := b.player.MovementQueue()
	moving := q.Size() > 0
	if trackProgress(&b.progress, b.player.Location(), fmt.Sprintf("%d,%d", x, y), nowMs, moving) {
		b.detours++
		return "stuck"
	}
	if !moving && nowMs >= b.nextWalkAt {
		q.RequestWalk(game.Location{X: x, Y: y}, nil)
		b.nextWalkAt = nowMs + walkRetryMs
	}
	return "running"
}

func (b *bot) clickStructure(nowMs int64, st *structure, clickType int) {
	if nowMs < b.nextClickAt {
		return
	}
	b.nextClickAt = nowMs + objectClickMs
	if b.m.s.api != nil {
		b.m.s.api.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
			Player: b.player, Object: st.object, ObjectID: st.object.ID(),
			ClickType: clickType, Location: st.object.Location(),
		})
		return
	}
	b.m.handleObject(b.player, st.object, clickType)
}

func (b *bot) nearestGatePart(parts []*structure) *structure {
	var best *structure
	bestDistance := 2
	for _, part := range parts {
		if d := chebyshev(b.player.Location(), part.loc.X, part.loc.Y); d < bestDistance {
			best, bestDistance = part, d
		}
	}
	return best
}

func (b *bot) goOut(nowMs int64, destination [2]int) bool {
	if !b.active() {
		return false
	}
	loc := b.player.Location()
	portal := b.portal()
	portalKey := ""
	if portal != nil {
		portalKey = portal.key
	}
	gateName := gateFor(portalKey, b.detours)
	parts := gateParts(b.m, gateName)
	if insideFort(loc) {
		gate := gateData[gateName]
		if gateClosed(parts) {
			if part := b.nearestGatePart(parts); part != nil {
				b.clickStructure(nowMs, part, openOption)
				b.gateToClose = gateName
				return true
			}
			b.walkTowards(nowMs, gate.inside[0], gate.inside[1])
			return true
		}
		b.gateToClose = gateName
		b.walkTowards(nowMs, destination[0], destination[1])
		return true
	}
	b.closeGateBehind(nowMs)
	if chebyshev(loc, destination[0], destination[1]) <= 1 {
		return true
	}
	b.walkTowards(nowMs, destination[0], destination[1])
	return true
}

func (b *bot) closeGateBehind(nowMs int64) {
	if b.gateToClose == "" {
		return
	}
	gate := gateData[b.gateToClose]
	parts := gateParts(b.m, b.gateToClose)
	loc := b.player.Location()
	nearGate := min(chebyshev(loc, gate.inside[0], gate.inside[1]),
		chebyshev(loc, gate.outside[0], gate.outside[1]))
	if nearGate > gateLeaveRadius || !gateOpen(parts) {
		b.gateToClose = ""
		return
	}
	part := b.nearestGatePart(parts)
	if part == nil {
		return
	}
	for other := range b.m.players {
		if other == b.player || other.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			continue
		}
		at := other.Location()
		if chebyshev(at, gate.inside[0], gate.inside[1]) <= gateClearRadius ||
			chebyshev(at, gate.outside[0], gate.outside[1]) <= gateClearRadius {
			return
		}
	}
	b.clickStructure(nowMs, part, openOption)
	b.gateToClose = ""
}

func (b *bot) stagingTile() [2]int {
	spawn := [2]int{knightLoc.X, knightLoc.Y}
	if portal := b.portal(); portal != nil {
		spawn = [2]int{portal.spawnX, portal.spawnY}
	}
	offset := stagingOffsets[(b.post+b.detours)%len(stagingOffsets)]
	return [2]int{spawn[0] + offset[0], spawn[1] + offset[1]}
}

func (b *bot) repairerPostTile() [2]int {
	portalKey := ""
	if portal := b.portal(); portal != nil {
		portalKey = portal.key
	}
	return repairerPost(gateFor(portalKey, b.detours), b.post+b.detours)
}

func (b *bot) attack(target *game.NPC) bool {
	combat := b.player.GetCombat()
	if combat.Target() == &target.Mobile {
		return true
	}
	// Match guard (knight/squire/shielded portal) is the
	// can-attack refusal; bots never pick those targets.
	combat.Attack(&target.Mobile)
	return true
}

func (b *bot) disengage() bool {
	combat := b.player.GetCombat()
	if current := combat.Target(); current != nil {
		if npc := current.AsNPC(); npc != nil {
			if info := b.m.npcs[npc]; info != nil && (isPest(info.kind) || b.m.portalByNpc[npc] != nil) {
				combat.Reset()
			}
		}
	}
	return false
}

func (b *bot) fight(portal *portal, engageRange int) bool {
	if !b.active() {
		return false
	}
	target := b.m.chooseAttackTarget(b.player, portal, engageRange)
	if target == nil {
		return b.disengage()
	}
	return b.attack(target)
}

func (b *bot) defend() bool {
	if !b.active() || b.m.knight == nil {
		return false
	}
	knightAt := b.m.knight.Location()
	nearKnight := func(npc *game.NPC, r int) bool {
		return chebyshev(npc.Location(), knightAt.X, knightAt.Y) <= r
	}
	// Ranged/magic bots reach over the wall; the fixed loadout
	// is melee, so reach is inside-fort unless the bot's combat
	// method says otherwise (checked through equipment-free
	// method type when available).
	overWalls := false
	if method := game.GetMethod(&b.player.Mobile); method != nil {
		overWalls = method.Type() == game.CombatTypeRanged || method.Type() == game.CombatTypeMagic
	}
	canReach := func(npc *game.NPC) bool { return overWalls || insideFort(npc.Location()) }
	if current := b.player.GetCombat().Target(); current != nil {
		if npc := current.AsNPC(); npc != nil && b.m.livePest(npc) && canReach(npc) &&
			nearKnight(npc, defenderLeash) &&
			(b.m.chooseDefenceTarget([]*game.NPC{npc}) != nil || nearKnight(npc, defenderEngage)) {
			return true
		}
	}
	target := b.m.chooseDefenderTarget(canReach)
	if target == nil || !nearKnight(target, defenderLeash) {
		return b.disengage()
	}
	return b.attack(target)
}

func (b *bot) holdPost(nowMs int64) bool {
	if !b.active() {
		return false
	}
	offset := knightPostOffsets[b.post%len(knightPostOffsets)]
	x, y := knightLoc.X+offset[0], knightLoc.Y+offset[1]
	if chebyshev(b.player.Location(), x, y) <= 1 {
		return true
	}
	b.walkTowards(nowMs, x, y)
	return true
}

func (b *bot) canRepair() bool {
	inv := b.player.Inventory()
	return inv.Contains(hammerItem) && inv.Contains(logsItem)
}

func (b *bot) repair(nowMs int64) bool {
	if !b.active() || !b.canRepair() {
		return false
	}
	st := nearestDamagedStructure(b.m, b.player.Location())
	if st == nil {
		return false
	}
	if chebyshev(b.player.Location(), st.loc.X, st.loc.Y) <= 1 {
		if b.player.GetCombat().Target() != nil {
			b.player.GetCombat().Reset()
		}
		b.clickStructure(nowMs, st, repairOption)
		return true
	}
	return b.walkTowards(nowMs, st.loc.X, st.loc.Y) != "stuck"
}
