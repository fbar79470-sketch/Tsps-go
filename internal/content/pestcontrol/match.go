package pestcontrol

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type playerState struct {
	activity int
	damage   int
	sent     map[string]any
}

type portal struct {
	portalData
	index    int
	npc      *game.NPC
	shielded bool
	dead     bool
}

type structureBase struct {
	kind   string
	fullID int
	loc    game.Location
	typ    int
	face   int
	group  string
}

type structure struct {
	structureBase
	object    *game.GameObject
	damage    int
	maxDamage int
	open      bool
}

type npcInfo struct {
	kind         string // knight, squire, portal, or pest type
	portalKey    string
	nextAction   int
	nextTeleport int
	structure    *structure
	exploded     bool
}

type match struct {
	s       *state
	boat    boat
	area    *game.PrivateArea
	players map[*game.Player]*playerState
	npcs    map[*game.NPC]*npcInfo
	portals map[string]*portal
	// portalByNpc indexes portal NPCs.
	portalByNpc    map[*game.NPC]*portal
	structures     map[string]*structure
	bots           map[*game.Player]*bot
	knight         *game.NPC
	squire         *game.NPC
	elapsed        int
	lastCycle      int64
	ended          bool
	shieldOrder    [4]string
	shieldsDropped int
}

func (s *state) choosePortalOrder() [4]string {
	return portalOrders[int(s.randFloat()*float64(len(portalOrders)))%len(portalOrders)]
}

func newMatch(s *state, b boat, players []*game.Player) *match {
	m := &match{
		s: s, boat: b,
		players: map[*game.Player]*playerState{}, npcs: map[*game.NPC]*npcInfo{},
		portals: map[string]*portal{}, portalByNpc: map[*game.NPC]*portal{},
		structures: map[string]*structure{}, bots: map[*game.Player]*bot{},
		lastCycle: -1, shieldOrder: s.choosePortalOrder(),
	}
	area := game.NewPrivateArea([]game.Boundary{gameBounds})
	m.area = area
	// Replace the default postEnter/postLeave with the match's,
	// keeping PrivateArea Add/Remove semantics (upstream
	// PestControlMatchArea extends PrivateArea).
	area.Area.PostEnterHook = func(actor game.AreaActor) {
		area.Add(actor)
		if p := actor.AsPlayer(); p != nil {
			m.onPlayerEnter(p)
		}
	}
	area.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if p := actor.AsPlayer(); p != nil {
			m.onPlayerLeave(p, logout)
		}
		area.Remove(actor)
		if len(area.Area.GetPlayers()) == 0 && !m.ended {
			// PrivateArea.postLeave destroys when empty; the
			// match finish path destroys explicitly.
		}
	}
	area.Area.ProcessHook = func(actor game.AreaActor) {
		m.processOnce()
		if npc := actor.AsNPC(); npc != nil {
			if npc != m.knight {
				npc.GetCombat().SetAttackDelay(0)
			}
			m.processPest(npc)
		}
		if p := actor.AsPlayer(); p != nil {
			m.updateOverlay(p, false)
		}
	}

	m.initializeStructures()
	knightIDs := []int{2950, 2951, 2952, 2953}
	m.knight = m.spawnNPC(knightIDs[s.randInt(0, 3)], knightLoc, "knight", "")
	m.knight.MovementQueue().SetBlockMovement(true)
	m.knight.MovementQueue().Reset(true)
	m.squire = m.spawnNPC(2949, gameSquireLoc, "squire", "")

	for i, data := range portalDatas {
		npc := m.spawnNPC(b.shieldedIDs[i], game.Location{X: data.x, Y: data.y}, "portal", data.key)
		npc.SetHitpoints(b.portalHP)
		npc.SetAttribute("combat:no-retaliate", true)
		st := &portal{portalData: data, index: i, npc: npc, shielded: true}
		m.portals[data.key] = st
		m.portalByNpc[npc] = st
	}

	var botPlayers []*game.Player
	for _, p := range players {
		if p.IsPlayerBot() {
			botPlayers = append(botPlayers, p)
		}
	}
	assignments := assignRoles(len(botPlayers))
	for i, botP := range botPlayers {
		if assignments[i].role == roleRepairer {
			equipRepairer(botP)
		}
		m.bots[botP] = newBot(m, botP, assignments[i])
	}
	for _, p := range players {
		m.players[p] = &playerState{activity: 100, sent: map[string]any{}}
		moveBetweenAreas(p, area.Area, gameStart)
	}
	return m
}

func (m *match) spawnNPC(id int, loc game.Location, kind, portalKey string) *game.NPC {
	var npc *game.NPC
	if m.s.api != nil {
		npc = m.s.api.SpawnNpc(id, loc, nil)
	}
	if npc == nil {
		// No spawner installed (tests inject via spawnOverride).
		if m.s.spawnOverride != nil {
			npc = m.s.spawnOverride(id, loc)
		}
	}
	if npc == nil {
		npc = game.NewNPC(id, loc)
	}
	npc.SetSkipDefaultRespawn(true)
	npc.GetCombat() // bind combatant identity for event resolution
	m.area.Enter(npc)
	m.npcs[npc] = &npcInfo{kind: kind, portalKey: portalKey, nextAction: m.elapsed}
	return npc
}

// --- Structures ------------------------------------------------------------

func gateGroupKey(loc game.Location) string {
	switch {
	case loc.X == 2643:
		return "west"
	case loc.X == 2670:
		return "east"
	case loc.Y == 2585:
		return "south"
	}
	return ""
}

func (s *state) scanStructureBases() []structureBase {
	if s.structuresScan {
		return s.structureBases
	}
	s.structuresScan = true
	if s.api == nil || s.api.GetObjectManager() == nil {
		return nil
	}
	mgr := s.api.GetObjectManager()
	for x := gameBounds.X(); x <= gameBounds.X2(); x++ {
		for y := gameBounds.Y(); y <= gameBounds.Y2(); y++ {
			loc := game.Location{X: x, Y: y}
			for _, obj := range mgr.MapObjectsAt(loc) {
				id := obj.ID()
				if id < structureMinID || id > structureMaxID {
					continue
				}
				switch {
				case id >= barricadeBase && id <= barricadeBase+8:
					shape := (id - barricadeBase) % 3
					s.structureBases = append(s.structureBases, structureBase{
						kind: "barricade", fullID: barricadeBase + shape,
						loc: obj.Location(), typ: obj.Type(), face: obj.Face()})
				case id >= gateBase && id <= gateBase+3:
					closed := id
					if id%2 == 0 {
						closed = id - 1
					}
					s.structureBases = append(s.structureBases, structureBase{
						kind: "gate", fullID: closed,
						loc: obj.Location(), typ: obj.Type(), face: obj.Face(),
						group: gateGroupKey(obj.Location())})
				}
			}
		}
	}
	return s.structureBases
}

func (m *match) initializeStructures() {
	for _, base := range m.s.scanStructureBases() {
		obj := game.NewGameObject(base.fullID, base.loc, base.typ, base.face, m.area)
		if mgr := m.objectManager(); mgr != nil {
			mgr.Register(obj, false)
		}
		maxDamage := 2
		if base.kind == "gate" {
			maxDamage = 3
		}
		key := fmt.Sprintf("%d,%d,%d", base.loc.X, base.loc.Y, base.typ)
		m.structures[key] = &structure{structureBase: base, object: obj, maxDamage: maxDamage}
	}
}

func (m *match) objectManager() plugins.ObjectManagerAPI {
	if m.s.api == nil {
		return nil
	}
	return m.s.api.GetObjectManager()
}

func (m *match) replaceStructure(st *structure) {
	damageOffset := st.damage * 3
	if st.kind == "gate" {
		damageOffset = st.damage * 4
	}
	openOffset := 0
	face := st.face
	loc := st.loc
	if st.kind == "gate" && st.open {
		openOffset = 1
		rot := 3
		if st.fullID == gateBase {
			rot = 1
		}
		face = (st.face + rot) & 3
		switch {
		case loc.X == 2643:
			loc.X--
		case loc.X == 2670:
			loc.X++
		case loc.Y == 2585:
			loc.Y--
		}
	}
	typ := st.typ
	if st.damage >= st.maxDamage {
		typ = 22 // LocModelType.FLOOR_DECORATION
	}
	replacement := game.NewGameObject(st.fullID+damageOffset+openOffset, loc, typ, face, m.area)
	if mgr := m.objectManager(); mgr != nil {
		mgr.Deregister(st.object, true)
	}
	m.area.DetachObject(st.object)
	st.object = replacement
	if mgr := m.objectManager(); mgr != nil {
		mgr.Register(replacement, true)
	}
}

func (m *match) resetStructures() {
	for _, st := range m.structures {
		if st.damage == 0 && !st.open {
			continue
		}
		st.damage = 0
		st.open = false
		m.replaceStructure(st)
	}
}

func (m *match) cleanupStructures() {
	if mgr := m.objectManager(); mgr != nil {
		for _, st := range m.structures {
			mgr.Deregister(st.object, false)
		}
	}
	for _, st := range m.structures {
		m.area.DetachObject(st.object)
	}
	m.structures = map[string]*structure{}
}

// --- Lifecycle -------------------------------------------------------------

func (m *match) onPlayerEnter(p *game.Player) {
	if _, ok := m.players[p]; !ok || m.ended {
		return
	}
	p.GetCombat() // bind combatant identity
	p.SetAttribute(matchAttr, m)
	if snd := senderOf(p); snd != nil {
		snd.SendSubInterface(overlayHUDUID, gameOverlay, 1)
	}
	p.SendMessage("You must defend the Void Knight and destroy the four portals!")
	m.updateOverlay(p, true)
}

func (m *match) onPlayerLeave(p *game.Player, logout bool) {
	closeOverlay(p)
	p.SetAttribute(matchAttr, nil)
	if _, ok := m.players[p]; !ok {
		return
	}
	delete(m.players, p)
	delete(m.bots, p)
	if logout {
		p.SetLocation(m.boat.returnLoc)
	}
	if !m.ended && len(m.players) == 0 {
		m.finish(false, "All players left the island.")
	}
}

func (m *match) processOnce() {
	if m.ended {
		return
	}
	cycle := m.s.cycle()
	if cycle == m.lastCycle {
		return
	}
	m.lastCycle = cycle
	m.elapsed++
	if m.knight != nil && m.knight.CurrentHitpoints() <= 0 {
		m.finish(false, "The Void Knight was killed. The island is lost.")
		return
	}
	allDead := true
	for _, portal := range m.portals {
		if !portal.dead {
			allDead = false
		}
	}
	if allDead {
		m.finish(true, "All four portals have been destroyed!")
		return
	}
	if m.elapsed >= gameTicks {
		m.finish(true, "The Void Knight completed the ritual!")
		return
	}
	nextShield := firstShieldTick + m.shieldsDropped*shieldInterval
	if m.shieldsDropped < 4 && m.elapsed >= nextShield {
		m.dropNextShield()
	}
	if m.elapsed%pestSpawnEvery == 0 {
		m.spawnWave()
	}
	if m.elapsed%5 == 0 {
		for _, st := range m.players {
			st.activity = clampActivity(st.activity - 1)
		}
	}
	for _, b := range m.bots {
		b.tick(m.s.nowMs())
	}
}

func (m *match) dropNextShield() {
	key := m.shieldOrder[m.shieldsDropped]
	m.shieldsDropped++
	portal := m.portals[key]
	if portal == nil || portal.dead || !portal.shielded {
		return
	}
	portal.shielded = false
	portal.npc.SetNpcTransformationID(m.boat.unshieldedIDs[portal.index])
	for p := range m.players {
		p.SendMessage(fmt.Sprintf("The <col=%s>%s</col> portal shield has dropped!", portal.colour, portal.name))
	}
}

func (m *match) randomPestType() string {
	total := 0
	for _, w := range spawnWeights {
		total += w.weight
	}
	roll := int(m.s.randFloat() * float64(total))
	for _, w := range spawnWeights {
		roll -= w.weight
		if roll < 0 {
			return w.typ
		}
	}
	return "shifter"
}

func (m *match) livePests() int {
	n := 0
	for npc, info := range m.npcs {
		if isPest(info.kind) && npc.CurrentHitpoints() > 0 {
			n++
		}
	}
	return n
}

func isPest(kind string) bool {
	_, ok := pestIDs[kind]
	return ok
}

func (m *match) spawnWave() {
	var live []*portal
	for _, data := range portalDatas {
		if portal := m.portals[data.key]; portal != nil && !portal.dead {
			live = append(live, portal)
		}
	}
	pests := m.livePests()
	if len(live) == 0 || pests >= maxPests {
		return
	}
	for i := 0; i < len(live) && pests+i < maxPests; i++ {
		portal := live[i]
		typ := m.randomPestType()
		ids := pestIDs[typ][m.boat.pestTier]
		id := ids[m.s.randInt(0, len(ids)-1)]
		npc := m.spawnNPC(id, game.Location{X: portal.spawnX, Y: portal.spawnY}, typ, portal.key)
		if typ == "ravager" || typ == "splatter" || typ == "spinner" {
			npc.MovementCoordinator().SetRadius(0)
		} else {
			npc.MovementCoordinator().SetRadius(64)
		}
		if hp, ok := pestHitpoints[typ]; ok {
			npc.SetHitpoints(hp[m.boat.pestTier])
		}
	}
}

func routePest(npc *game.NPC, x, y int) {
	q := npc.MovementQueue()
	if dest, ok := q.GetDestination(); ok && dest.X == x && dest.Y == y && (q.Size() > 0 || q.IsMoving()) {
		return
	}
	q.RequestWalk(game.Location{X: x, Y: y}, nil)
}

func (m *match) processPest(npc *game.NPC) {
	info := m.npcs[npc]
	if m.ended || info == nil || !isPest(info.kind) || npc.CurrentHitpoints() <= 0 {
		return
	}
	switch info.kind {
	case "spinner":
		m.processSpinner(npc, info)
		return
	case "splatter", "ravager":
		m.processStructurePest(npc, info)
		return
	}
	target := m.knight
	if target == nil || target.CurrentHitpoints() <= 0 {
		return
	}
	if info.kind == "shifter" && m.elapsed >= info.nextTeleport &&
		npc.Location().Distance(target.Location()) > 1 {
		npc.PerformGraphic(654, 0, 0)
		dx := 1
		if m.s.randFloat() < 0.5 {
			dx = -1
		}
		dest := target.Location().Add(dx, 0)
		npc.SetLocation(dest)
		npc.NeedsPlacement = true
		npc.PerformGraphic(654, 0, 0)
		info.nextTeleport = m.elapsed + 15
	}
	if npc.GetCombat().Target() != &target.Mobile {
		npc.GetCombat().Attack(&target.Mobile)
	}
}

func (m *match) processSpinner(npc *game.NPC, info *npcInfo) {
	npc.GetCombat().Reset()
	portal := m.portals[info.portalKey]
	if portal == nil || portal.dead {
		return
	}
	if npc.Location().Distance(portal.npc.Location()) > 3 {
		routePest(npc, portal.x, portal.y)
		return
	}
	if m.elapsed < info.nextAction || portal.npc.CurrentHitpoints() >= m.boat.portalHP {
		return
	}
	info.nextAction = m.elapsed + 4
	npc.PerformGraphic(658, 0, 0)
	npc.PerformAnimation(3911, 0)
	heal := 10 + m.s.randInt(0, 10)
	portal.npc.SetHitpoints(min(m.boat.portalHP, portal.npc.CurrentHitpoints()+heal))
}

func (m *match) closestStandingStructure(npc *game.NPC) *structure {
	var best *structure
	bestDist := 1 << 30
	for _, st := range m.structures {
		if st.damage >= st.maxDamage {
			continue
		}
		if d := npc.Location().Distance(st.object.Location()); d < bestDist {
			best, bestDist = st, d
		}
	}
	return best
}

func (m *match) processStructurePest(npc *game.NPC, info *npcInfo) {
	npc.GetCombat().Reset()
	st := info.structure
	if st == nil || st.damage >= st.maxDamage {
		st = m.closestStandingStructure(npc)
		info.structure = st
	}
	if st == nil {
		return
	}
	at := st.object.Location()
	if npc.Location().Distance(at) > 1 {
		routePest(npc, at.X, at.Y)
		return
	}
	if info.kind == "splatter" {
		m.explodeSplatter(npc, info)
		npc.SetHitpoints(0)
		return
	}
	if m.elapsed >= info.nextAction {
		info.nextAction = m.elapsed + 6
		if anim := npc.GetAttackAnim(nil); anim >= 0 {
			npc.PerformAnimation(anim, 0)
		}
		st.damage = min(st.maxDamage, st.damage+1)
		m.replaceStructure(st)
	}
}

func (m *match) handleDamage(p *game.Player, target *game.NPC, damage int) {
	st := m.players[p]
	if st == nil || damage <= 0 {
		return
	}
	if _, ok := m.npcs[target]; !ok {
		return
	}
	st.damage += damage
	priority := m.portalByNpc[target] != nil || spinnerIDSet[target.ID]
	mult := 1
	if priority {
		mult = 2
	}
	st.activity = clampActivity(st.activity + damage*mult)
}

func (m *match) handleNpcDeath(npc *game.NPC) {
	info := m.npcs[npc]
	if info == nil {
		return
	}
	npc.SetSkipDefaultRespawn(true)
	if portal := m.portalByNpc[npc]; portal != nil && !portal.dead {
		portal.dead = true
		portal.shielded = false
		if m.knight != nil {
			m.knight.SetHitpoints(m.knight.CurrentHitpoints() + 50)
		}
		m.burstSpinners(portal.key)
		return
	}
	if info.kind == "splatter" {
		m.explodeSplatter(npc, info)
	}
}

func (m *match) explodeSplatter(npc *game.NPC, info *npcInfo) {
	if info.exploded {
		return
	}
	info.exploded = true
	npc.PerformGraphic(650, 0, 0)
	for _, st := range m.structures {
		if st.damage >= st.maxDamage || st.object.Location().Distance(npc.Location()) > 1 {
			continue
		}
		st.damage = min(st.maxDamage, st.damage+1)
		m.replaceStructure(st)
	}
	for p := range m.players {
		if p.Location().Distance(npc.Location()) <= 1 {
			dmg := 5 + m.s.randInt(0, 19)
			p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(dmg, game.HitMaskRed)})
		}
	}
	for other, otherInfo := range m.npcs {
		if other == npc || other == m.knight || other == m.squire || other.CurrentHitpoints() <= 0 {
			continue
		}
		if portal := m.portalByNpc[other]; portal != nil && portal.shielded {
			continue
		}
		_ = otherInfo
		if other.Location().Distance(npc.Location()) <= 1 {
			dmg := 5 + m.s.randInt(0, 19)
			other.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(dmg, game.HitMaskRed)})
		}
	}
}

func (m *match) burstSpinners(portalKey string) {
	for npc, info := range m.npcs {
		if info.kind != "spinner" || info.portalKey != portalKey || npc.CurrentHitpoints() <= 0 {
			continue
		}
		npc.PerformAnimation(3911, 0)
		for p := range m.players {
			if p.Location().Distance(npc.Location()) <= 3 {
				p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(5, game.HitMaskGreen)})
				p.SetPoisonDamage(1)
			}
		}
		npc.SetHitpoints(0)
	}
}

func (m *match) handleObject(p *game.Player, obj plugins.GameObject, clickType int) bool {
	if obj == nil {
		return false
	}
	if obj.ID() == islandLadderID {
		at := obj.Location()
		face := obj.Face()
		px, py := p.Location().X, p.Location().Y
		down := (face == 1 && px < at.X) || (face == 3 && px > at.X) || (face == 0 && py < at.Y)
		var dest game.Location
		if down {
			dest = at
			switch face {
			case 0:
				dest.Y++
			case 1:
				dest.X++
			default:
				dest.X--
			}
		} else {
			dest = at
			switch face {
			case 0:
				dest.Y--
			case 1:
				dest.X--
			case 3:
				dest.X++
			}
		}
		game.MovePlayerTo(p, dest)
		return true
	}
	var st *structure
	for _, entry := range m.structures {
		if entry.object.ID() == obj.ID() && entry.object.Location() == obj.Location() {
			st = entry
			break
		}
	}
	if st == nil {
		return false
	}
	if st.kind == "gate" && clickType == 1 && st.damage >= st.maxDamage {
		p.SendMessage("It's been totally destroyed!")
		return true
	}
	if st.kind == "gate" && clickType == 1 {
		open := !st.open
		for _, part := range m.structures {
			if part.kind != "gate" || part.group != st.group {
				continue
			}
			part.open = open
			m.replaceStructure(part)
		}
		return true
	}
	if clickType == 3 && st.damage > 0 {
		inv := p.Inventory()
		if !inv.Contains(hammerItem) {
			p.SendMessage("You'll need a hammer to make any repairs!")
			return true
		}
		if !inv.Contains(logsItem) {
			p.SendMessage("You'll need some logs to make any repairs!")
			return true
		}
		inv.Delete(logsItem, 1)
		p.PerformAnimation(3931, 0) // pest_repair
		game.SendSoundEffect(p, 1728, 1, 0, 1)
		st.damage--
		m.replaceStructure(st)
		p.Skills().AddExperiences(game.SkillCrafting, 5)
		if act := m.players[p]; act != nil {
			act.activity = clampActivity(act.activity + 8)
		}
		return true
	}
	return false
}

func (m *match) updateOverlay(p *game.Player, force bool) {
	st := m.players[p]
	snd := senderOf(p)
	if st == nil || snd == nil {
		return
	}
	send := func(key string, value any, action func()) {
		if !force && st.sent[key] == value {
			return
		}
		st.sent[key] = value
		action()
	}
	remaining := formatTicks(gameTicks - m.elapsed)
	send("time", remaining, func() {
		snd.SendString("Time remaining: "+remaining, (gameOverlay<<16)|5)
	})
	knightHP := 0
	if m.knight != nil {
		knightHP = m.knight.CurrentHitpoints()
	}
	send("knight", knightHP, func() {
		snd.SendString(fmt.Sprintf("Void Knight: %d", knightHP), (gameOverlay<<16)|6)
	})
	send("damage", st.damage, func() {
		snd.SendString(fmt.Sprintf("Damage: %d", st.damage), (gameOverlay<<16)|7)
	})
	send("activity", st.activity, func() { snd.SendVarbit(activityVarbit, st.activity) })
	for _, portal := range m.portals {
		hp := max(0, portal.npc.CurrentHitpoints())
		idx := portal.index
		send(fmt.Sprintf("portal-hp-%d", idx), hp, func() {
			snd.SendString(fmt.Sprint(hp), (gameOverlay<<16)|(21+idx))
		})
		dead, shielded := portal.dead, portal.shielded
		send(fmt.Sprintf("portal-dead-%d", idx), dead, func() {
			snd.SendInterfaceDisplayState((gameOverlay<<16)|(17+idx), !dead)
		})
		send(fmt.Sprintf("portal-shield-%d", idx), shielded, func() {
			snd.SendInterfaceDisplayState((gameOverlay<<16)|(26+idx*2), !shielded)
		})
	}
}

// combatAchievementBonus is the extra commendation points a
// game awards with the Easy, Medium or Hard Combat
// Achievement rewards claimed (1, 2 or 3); a claimed tier
// must still meet its point threshold.
func (m *match) combatAchievementBonus(p *game.Player) int {
	for _, tier := range []struct {
		name  string
		bonus int
	}{{"Hard", 3}, {"Medium", 2}, {"Easy", 1}} {
		req := &combatAchievementsTierRequest{Player: p, Tier: tier.name}
		m.s.emitEvent("combat-achievements:tier", req)
		if req.Claimed && req.CurrentThresholdMet {
			return tier.bonus
		}
	}
	return 0
}

type combatAchievementsTierRequest struct {
	Player              *game.Player
	Tier                string
	Claimed             bool
	CurrentThresholdMet bool
}

func (m *match) commendationsFor(p *game.Player, points int) int {
	award := &MinigamePointsEvent{Player: p, Minigame: "pest-control", Points: points}
	m.s.emitEvent("minigame:points", award)
	return award.Points + m.combatAchievementBonus(p)
}

func (m *match) finish(won bool, reason string) {
	if m.ended {
		return
	}
	m.ended = true
	m.resetStructures()
	players := make([]*game.Player, 0, len(m.players))
	for p := range m.players {
		players = append(players, p)
	}
	for _, p := range players {
		if p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			// Death began in the match; the death that lands
			// after finish stays safe (onPlayerBeforeDeath mark).
			m.s.dying[p] = true
		}
		st := m.players[p]
		switch {
		case won && st != nil && st.activity >= minRewardAct:
			commendations := m.commendationsFor(p, m.boat.points)
			m.s.emitEvent("pest-control:won", &PestControlWonEvent{Player: p, Boat: m.boat.key})
			noteWin236(p)
			setPoints(p, getPoints(p)+commendations)
			coins := p.Skills().CombatLevel() * 10
			p.Inventory().Adds(coinsItem, coins)
			p.SendMessage(fmt.Sprintf("Congratulations! You receive %d Void Knight commendation points and %d coins.", commendations, coins))
		case won:
			p.SendMessage("The Void Knights noticed your lack of activity, so you receive no reward.")
		default:
			p.SendMessage(reason)
		}
		restorePlayer(p)
		closeOverlay(p)
		p.SetAttribute(matchAttr, nil)
		delete(m.players, p)
		if p.IsPlayerBot() {
			m.s.logout(p)
		} else {
			m.area.Leave(p, false)
			game.MovePlayerTo(p, m.boat.returnLoc)
		}
	}
	m.bots = map[*game.Player]*bot{}
	m.cleanupStructures()
	m.cleanupNPCs()
	m.area.Destroy()
	delete(m.s.matches, m)
}

func (m *match) cleanupNPCs() {
	for npc := range m.npcs {
		npc.GetCombat().Reset()
		npc.MovementQueue().Reset(true)
		npc.Visible = false
		if m.s.api != nil {
			m.s.api.RemoveNpc(npc)
		}
	}
	m.npcs = map[*game.NPC]*npcInfo{}
}

// pestMethod is the Defiler (ranged) / Torcher (magic) combat
// method: projectile + distance-scaled landing tick.
type pestMethod struct {
	game.BaseCombatMethod
	ranged bool
}

const pestProjectileDelay = 62

func (pm *pestMethod) Type() game.CombatType {
	if pm.ranged {
		return game.CombatTypeRanged
	}
	return game.CombatTypeMagic
}

func (pm *pestMethod) AttackDistance(attacker *game.Mobile) int {
	if pm.ranged {
		return 6
	}
	return 10
}

func (pm *pestMethod) endCycles(attacker, target *game.Mobile) int {
	perTile := 10
	if pm.ranged {
		perTile = 5
	}
	return game.ArrivalCycles(attacker, target, pestProjectileDelay+5, perTile)
}

func (pm *pestMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHit(attacker, target, pm, game.TicksToLand(pm.endCycles(attacker, target)))}
}

func (pm *pestMethod) Start(attacker, target *game.Mobile) {
	if npc := attacker.AsNPC(); npc != nil {
		if anim := npc.GetAttackAnim(nil); anim >= 0 {
			npc.PerformAnimation(anim, 0)
		}
	}
	source := projectileMobile(attacker)
	victim := projectileMobile(target)
	if source == nil || victim == nil {
		return
	}
	if pm.ranged {
		game.CreateProjectile(source, victim, 656, pestProjectileDelay, pm.endCycles(attacker, target), 35, 43).SendProjectile()
	} else {
		game.CreateProjectile(source, victim, 647, pestProjectileDelay, pm.endCycles(attacker, target), 50, 43).SendProjectile()
	}
}

func projectileMobile(m *game.Mobile) game.ProjectileMobile {
	if m == nil {
		return nil
	}
	if npc := m.AsNPC(); npc != nil {
		return npc
	}
	if p := m.AsPlayer(); p != nil {
		return p
	}
	return nil
}
