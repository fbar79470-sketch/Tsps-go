package sailing

// The fishier bladderier stout (FishierStout.Charting.js,
// TrollCombat.Charting.js): drinking it blacks the
// player out into a troll arena instance; leaving by
// its exits wakes them in the Troll Stronghold longhall.
// Three reward drinks each pay 100 Sailing XP once.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	fishierKey        = "drink_crate_fishier_stout"
	fishierWarning    = "You take a close look at the expiry date on this drink. It looks like it will be extremely potent and dangerous. Are you sure you want to drink this?"
	fishierFadeCycles = 50
)

var (
	fishierLonghall = game.Location{X: 2659, Y: 3674, Z: 0}
	fishierSource   = [2]int{2880, 3584}
	fishierTrolls   = []struct {
		gameval string
		x, y    int
	}{
		{"sailing_charting_drink_troll_dad", 36, 28},
		{"sailing_charting_drink_troll_ice", 26, 28},
		{"sailing_charting_drink_troll_thrower", 31, 23},
	}
	fishierRewards = []struct{ suffix, line string }{
		{"water", "It burns."},
		{"ice", "It burns, but cold."},
		{"stew", "It burns, but with chunks."},
	}
)

// fishierScene is one blackout in progress
// (FishierStout scenes).
type fishierScene struct {
	player *game.Player
	tia    *game.TemplatedInstanceArea
	npcs   []*game.NPC
	tasks  []*game.Task
	ended  bool
}

func (s *shared) registerChartFishier() {
	s.api.OnBeforeObjectInteraction(s.fishierExit)
	s.api.OnItemAction(s.fishierRewardDrink)
	s.api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		s.fishierEnd(event.Player, true)
		s.trollKnockbackCleanup(event.Player)
	})
	s.api.OnPlayerLogin(s.fishierLogin)
}

func (s *shared) fishierWarn(p *game.Player, consume func()) {
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, fishierWarning))
	chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
		s.api.SendMultiChatboxPrompt(p, drinkChoiceText,
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) { consume() }),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) { sendInterfaceRemoval(p) }),
		)
	})))
	p.GetDialogueManager().StartDialogues(chain)
}

func (s *shared) fishierLater(scene *fishierScene, ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		if s.ensureChart().scenes[scene.player] == scene && scene.player.IsRegistered() {
			action()
		}
		return true
	})
	scene.tasks = append(scene.tasks, task)
	tm.Schedule(task)
}

func (s *shared) fishierFade(p *game.Player, out bool) {
	s.fade(p, out, fishierFadeCycles, false)
}

func fishierControls(p *game.Player, blocked bool) {
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(blocked)
	}
	p.GetCombat().SetUntargetable(blocked)
	sendVarbit(p, varbitMinimapState, boolInt(blocked)*2)
}

// fishierEnd ends a scene: its trolls out, the instance
// destroyed, controls back (FishierStout end).
func (s *shared) fishierEnd(p *game.Player, logout bool) {
	st := s.ensureChart()
	scene := st.scenes[p]
	if scene == nil || scene.ended {
		return
	}
	scene.ended = true
	delete(st.scenes, p)
	for _, task := range scene.tasks {
		task.Stop()
	}
	scene.tasks = nil
	if scene.tia != nil {
		for _, npc := range scene.npcs {
			scene.tia.Remove(npc)
			if s.removeNPC != nil {
				s.removeNPC(npc)
			}
		}
		if p.Area() == scene.tia.Area && scene.tia.HasMember(p) {
			scene.tia.Leave(p, logout)
		}
		scene.tia.Destroy()
	}
	p.SetAttribute(attrFishierArena, false)
	fishierControls(p, false)
	closeSubInterface(p, overlayAtmosphereUID)
	if logout {
		p.SetLocation(fishierLonghall)
	}
}

// fishierDockBoat docks the boat the player drank on,
// dropping its courier crates (FishierStout dockBoat).
// The Fremennik Trials gate fails closed, so the boat
// docks at Port Sarim (upstream's own fallback).
func (s *shared) fishierDockBoat(p *game.Player) {
	core := s.sailingCore()
	if core == nil {
		return
	}
	owned := core.ActiveBoat(p)
	if core.InstanceAboard(p) == nil || owned == nil {
		return
	}
	dock := "port_sarim"
	if sailingMaxLevel(p) >= 62 && s.questComplete(p, "the_fremennik_trials") {
		dock = "rellekka"
	}
	if core.Disembark(p, dock) != "" {
		return
	}
	owned.Location = game.DockedBoatLocation(dock)
	crates := map[int]bool{}
	if s.tables != nil {
		for _, task := range s.tables.PortTasks.Tasks {
			if task.Crate != 0 {
				crates[task.Crate] = true
			}
		}
	}
	for i, slot := range owned.Cargo {
		if slot != nil && crates[slot.ID] {
			owned.Cargo[i] = nil
		}
	}
}

func (s *shared) fishierEnter(scene *fishierScene) {
	p := scene.player
	s.fishierDockBoat(p)
	tia := s.fishierNewArena(scene)
	if tia == nil {
		s.fishierEnd(p, false)
		s.fishierFade(p, false)
		return
	}
	scene.tia = tia
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			tia.SetChunk(0, x, y, &game.TemplateChunk{
				SourceChunkX: fishierSource[0]/8 + x,
				SourceChunkY: fishierSource[1]/8 + y,
				SourcePlane:  0,
				Rotation:     0,
			})
		}
	}
	tia.Enter(p)
	game.MovePlayerTo(p, tia.Tile(31, 28, 0))
	p.SetAttribute(attrFishierArena, true)
}

// fishierNewArena builds the arena instance (multi,
// teleportable, its trolls aggressive only to the
// drinker; leaving ends the scene).
func (s *shared) fishierNewArena(scene *fishierScene) (tia *game.TemplatedInstanceArea) {
	defer func() {
		if recover() != nil {
			tia = nil
		}
	}()
	owner := scene.player
	tia = game.NewTemplatedInstanceArea(8, 8)
	tia.Area.IsMultiHook = func() bool { return true }
	tia.Area.CanTeleportHook = func(*game.Player, int, any) *bool {
		allowed := true
		return &allowed
	}
	tia.Area.NpcAggressionHook = func(player *game.Player, npc *game.NPC) *bool {
		aggressive := player == owner && npc.Owner() == player
		return &aggressive
	}
	prev := tia.Area.PostLeaveHook
	tia.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if p := actor.AsPlayer(); p != nil && p == owner && s.ensureChart().scenes[p] == scene {
			s.fishierEnd(p, logout)
		}
		if prev != nil {
			prev(actor, logout)
		}
	}
	return tia
}

func (s *shared) fishierSpawn(scene *fishierScene) {
	s.registerTrollCombat()
	for _, troll := range fishierTrolls {
		at := scene.tia.Tile(troll.x, troll.y, 0)
		npc := s.api.SpawnNpc(s.chartNpcID(troll.gameval), at, scene.player)
		if npc == nil {
			continue
		}
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		scene.tia.Enter(npc)
		scene.npcs = append(scene.npcs, npc)
		// The introduction overhead line reads quest
		// transcripts, which Go does not have.
		npc.GetCombat().Attack(&scene.player.Mobile)
	}
}

func (s *shared) fishierStart(p *game.Player) {
	s.fishierEnd(p, false)
	scene := &fishierScene{player: p}
	s.ensureChart().scenes[p] = scene
	sendInterfaceRemoval(p)
	fishierControls(p, true)
	s.fishierFade(p, true)
	s.fishierLater(scene, 2, func() { p.SendMessage("... until you black out...") })
	s.fishierLater(scene, 3, func() { s.fishierEnter(scene) })
	s.fishierLater(scene, 6, func() {
		p.SendMessage("And wake up somewhere strange.")
		s.fishierFade(p, false)
		fishierControls(p, false)
	})
	s.fishierLater(scene, 7, func() { s.fishierSpawn(scene) })
	s.fishierLater(scene, 8, func() { closeSubInterface(p, overlayAtmosphereUID) })
}

func (s *shared) fishierExit(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	scene := s.ensureChart().scenes[p]
	if scene == nil || scene.tia == nil || p.Area() != scene.tia.Area || event.ClickType != 1 {
		return
	}
	if event.ObjectID != s.chartLocID("troll_stronghold_arena_exit_left") && event.ObjectID != s.chartLocID("troll_stronghold_arena_exit_right") {
		return
	}
	event.Handled = true
	s.fishierEnd(p, false)
	game.MovePlayerTo(p, fishierLonghall)
}

func (s *shared) fishierRewardDrink(event *plugins.PluginItemActionEvent) {
	if !equalFoldOption("Drink", s.drinkOption(event)) {
		return
	}
	index := -1
	for i, reward := range fishierRewards {
		if s.chartObjID("sailing_charting_drink_crate_fishier_stout_"+reward.suffix) == event.ItemID {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	event.Handled = true
	p := event.Player
	current := p.Inventory().ItemAt(event.Slot)
	if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || p.Status() != game.PlayerStatusNone || current.ID() != event.ItemID || current.Amount() < 1 {
		return
	}
	p.Inventory().DeleteAtSlot(event.Slot, 1, true)
	if seq := s.chartSeqID("human_eat"); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	p.SendMessage("You take a drink.")
	p.SendMessage(fishierRewards[index].line)
	rewards := attrIntOf(p.GetAttribute(attrFishierRewards))
	if rewards&(1<<uint(index)) == 0 {
		p.SetAttribute(attrFishierRewards, rewards|(1<<uint(index)))
		sendVarbit(p, s.chartVarbitID("sailing_charting_drink_crate_fishier_stout_"+fishierRewards[index].suffix), 1)
		grantSailingXP(p, 100)
	}
}

func (s *shared) fishierLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	rewards := attrIntOf(p.GetAttribute(attrFishierRewards))
	for i, reward := range fishierRewards {
		sendVarbit(p, s.chartVarbitID("sailing_charting_drink_crate_fishier_stout_"+reward.suffix), (rewards>>uint(i))&1)
	}
	// Session instances cannot survive a restart; never
	// hydrate a player into freed tiles.
	if arena, _ := p.GetAttribute(attrFishierArena).(bool); arena {
		p.SetAttribute(attrFishierArena, false)
		game.MovePlayerTo(p, fishierLonghall)
		fishierControls(p, false)
	}
}

// ---------------------------------------------------------------------------
// Troll combat (TrollCombat.Charting.js). The upstream
// numbers are labelled estimates there; they are kept.
// ---------------------------------------------------------------------------

const (
	trollMaxHit            = 23 // melee (Wiki) and magic (estimate)
	trollFreezeTicks       = 3
	trollMagicDelay        = 1
	trollAdjacentMeleeOdds = 3 // one in three
	trollTeleportOdds      = 4 // one in four per distant attack
	trollDaddySpecialOdds  = 3 // one in three
	trollStunTicks         = 3
	trollKnockbackTiles    = 5
)

func (s *shared) chartSpotanimID(name string) int {
	if s.tables == nil || s.tables.defs == nil {
		return -1
	}
	id, ok, err := s.tables.defs.GetSpotanimId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// trollArenaFor is the arena an NPC and its target are
// fighting in, or nil (TrollCombat arenaFor).
func (s *shared) trollArenaFor(npc *game.NPC, target *game.Mobile) *game.TemplatedInstanceArea {
	if npc == nil || target == nil {
		return nil
	}
	player := target.AsPlayer()
	if player == nil || !player.IsRegistered() || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return nil
	}
	if !npc.IsRegistered() || npc.Hitpoints <= 0 || npc.Owner() != player {
		return nil
	}
	scene := s.ensureChart().scenes[player]
	if scene == nil || scene.tia == nil {
		return nil
	}
	if npc.Area() != scene.tia.Area || player.Area() != scene.tia.Area {
		return nil
	}
	for _, member := range scene.npcs {
		if member == npc {
			return scene.tia
		}
	}
	return nil
}

func (s *shared) registerTrollCombat() {
	st := s.ensureChart()
	if st.trollCombatRegistered {
		return
	}
	rocksID := s.chartNpcID("sailing_charting_drink_troll_ice")
	daddyID := s.chartNpcID("sailing_charting_drink_troll_dad")
	if rocksID < 0 || daddyID < 0 {
		return
	}
	st.trollCombatRegistered = true
	st.rocksID = rocksID
	st.daddyID = daddyID
	s.api.RegisterNpcCombatMethodProvider([]int{rocksID}, func(npc *game.NPC) any {
		return s.newRocksMethod(npc)
	}, false)
	s.api.RegisterNpcCombatMethodProvider([]int{daddyID}, func(npc *game.NPC) any {
		return s.newDaddyMethod(npc)
	}, false)
}

// trollAfterApplied runs effect once the hit's damage
// has been applied, while the fight is still on
// (TrollCombat afterApplied): lethal hits and removed
// owners schedule no post-death movement or freeze.
func (s *shared) trollAfterApplied(hit *game.PendingHit, effect func()) {
	if hit == nil || !hit.IsAccurate() {
		return
	}
	hits := hit.Hits()
	if len(hits) == 0 {
		return
	}
	hits[0].OnApplied(func(int) {
		if s.trollArenaFor(hit.Attacker().AsNPC(), hit.Target()) != nil {
			effect()
		}
	})
}

// rocksMethod is Rocks' combat (TrollCombat
// RocksCombat): magic, or melee against Protect from
// Magic or sometimes when cardinally adjacent; its roll
// is 0-23 either way (upstream overrides the roll on
// combat:hit-rolled; Go's fixed-damage config is the
// same seam — accuracy, protection and caps stay the
// engine's).
type rocksMethod struct {
	game.BaseCombatMethod
	s   *shared
	npc *game.NPC
	typ game.CombatType
}

func (s *shared) newRocksMethod(npc *game.NPC) *rocksMethod {
	method := &rocksMethod{s: s, npc: npc, typ: game.CombatTypeMagic}
	target := npc.GetCombat().Target()
	if s.trollArenaFor(npc, target) != nil {
		at := npc.Location()
		to := target.Location()
		cardinal := abs(to.X-at.X)+abs(to.Y-at.Y) == 1
		if game.PrayerActive(target, game.PrayerProtectFromMagic) || (cardinal && int(mathRandFloat64()*trollAdjacentMeleeOdds) == 0) {
			method.typ = game.CombatTypeMelee
		}
	}
	return method
}

func (m *rocksMethod) Type() game.CombatType { return m.typ }

func (m *rocksMethod) AttackDistance(attacker *game.Mobile) int {
	if m.typ == game.CombatTypeMelee {
		return 1
	}
	return 10
}

func (m *rocksMethod) Start(attacker, target *game.Mobile) {
	m.s.trollTeleportBeside(m.npc, target)
	if anim := attacker.GetAttackAnim(target); anim != -1 {
		attacker.PerformAnimation(anim, 0)
	}
}

func (m *rocksMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	roll := int(mathRandFloat64() * (trollMaxHit + 1))
	delay := 0
	if m.typ == game.CombatTypeMagic {
		delay = trollMagicDelay
	}
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
		Delay:  delay,
		Damage: &roll,
	})}
}

func (m *rocksMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.typ != game.CombatTypeMagic {
		return
	}
	m.s.trollAfterApplied(hit, func() {
		target := hit.Target()
		if player := target.AsPlayer(); player != nil && player.MovementQueue() != nil {
			player.MovementQueue().CancelWalkTo()
		}
		target.GetCombat().Reset()
		if graphic := m.s.chartSpotanimID("ice_barrage_impact"); graphic >= 0 {
			target.PerformGraphic(graphic, 0, 10)
		}
		game.FreezeTicks(target, trollFreezeTicks, nil, &m.npc.Mobile, "ice")
	})
}

// daddyMethod is Daddy's combat (TrollCombat
// DaddyCombat): melee, one attack in three the
// treetrunk special that knocks the player back.
type daddyMethod struct {
	game.BaseCombatMethod
	s       *shared
	npc     *game.NPC
	special bool
}

func (s *shared) newDaddyMethod(npc *game.NPC) *daddyMethod {
	return &daddyMethod{
		s:       s,
		npc:     npc,
		special: s.trollArenaFor(npc, npc.GetCombat().Target()) != nil && int(mathRandFloat64()*trollDaddySpecialOdds) == 0,
	}
}

func (m *daddyMethod) Type() game.CombatType { return game.CombatTypeMelee }

func (m *daddyMethod) AttackDistance(attacker *game.Mobile) int { return 1 }

func (m *daddyMethod) PlaysBlockAnimation() bool { return !m.special }

func (m *daddyMethod) Start(attacker, target *game.Mobile) {
	if m.special {
		if seq := m.s.chartSeqID("troll_treetrunk_attack"); seq >= 0 {
			attacker.PerformAnimation(seq, 0)
		}
		return
	}
	if anim := attacker.GetAttackAnim(target); anim != -1 {
		attacker.PerformAnimation(anim, 0)
	}
}

func (m *daddyMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{})}
}

func (m *daddyMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if m.special {
		m.s.trollAfterApplied(hit, func() { m.s.trollKnockBack(m.npc, hit.Target()) })
	}
}

// trollOccupied reports whether a living actor's
// footprint covers loc (TrollCombat occupied).
func trollOccupied(tia *game.TemplatedInstanceArea, loc game.Location, except *game.Mobile) bool {
	for _, npc := range tia.GetNPCs() {
		if &npc.Mobile == except || !npc.IsRegistered() || npc.Hitpoints <= 0 {
			continue
		}
		at := npc.Location()
		if at.Z == loc.Z && loc.X >= at.X && loc.X < at.X+npc.Size() && loc.Y >= at.Y && loc.Y < at.Y+npc.Size() {
			return true
		}
	}
	for _, player := range tia.GetPlayers() {
		if &player.Mobile == except || !player.IsRegistered() || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
			continue
		}
		at := player.Location()
		if at.Z == loc.Z && loc.X >= at.X && loc.X < at.X+1 && loc.Y >= at.Y && loc.Y < at.Y+1 {
			return true
		}
	}
	return false
}

// trollLegalTile: in the arena, unblocked, unoccupied
// (TrollCombat legalTile).
func (s *shared) trollLegalTile(tia *game.TemplatedInstanceArea, mobile *game.Mobile, loc game.Location) bool {
	if !tia.Contains(loc) {
		return false
	}
	if s.blockedFunc != nil && s.blockedFunc(loc, mobile.PrivateArea()) {
		return false
	}
	return !trollOccupied(tia, loc, mobile)
}

// trollCanMoveStart approximates RegionManager
// .canMovestart for a 1x1 actor: a diagonal step needs
// both corner tiles unblocked. The sailing shared has
// no movement-collision seam, so the corner check reads
// the blocked seam only.
func (s *shared) trollCanMoveStart(mobile *game.Mobile, from, to game.Location) bool {
	dx := signOf(to.X - from.X)
	dy := signOf(to.Y - from.Y)
	if dx == 0 || dy == 0 {
		return true
	}
	if s.blockedFunc == nil {
		return true
	}
	area := mobile.PrivateArea()
	return !s.blockedFunc(game.Location{X: from.X + dx, Y: from.Y, Z: from.Z}, area) &&
		!s.blockedFunc(game.Location{X: from.X, Y: from.Y + dy, Z: from.Z}, area)
}

func (s *shared) trollTeleportBeside(npc *game.NPC, target *game.Mobile) {
	tia := s.trollArenaFor(npc, target)
	if tia == nil {
		return
	}
	at := npc.Location()
	to := target.Location()
	if chebyshev(at.X, at.Y, to.X, to.Y) <= 1 {
		return
	}
	if int(mathRandFloat64()*trollTeleportOdds) != 0 {
		return
	}
	for _, offset := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {-1, -1}, {-1, 1}, {1, -1}, {1, 1}} {
		destination := game.Location{X: to.X + offset[0], Y: to.Y + offset[1], Z: to.Z}
		if !s.trollLegalTile(tia, &npc.Mobile, destination) {
			continue
		}
		if graphic := s.chartSpotanimID("legends_lightbeam"); graphic >= 0 {
			npc.PerformGraphic(graphic, 0, 0)
		}
		npc.SetLocation(destination)
		npc.SetMobileInteraction(target)
		return
	}
}

// trollKnockBack sends the player flying away from
// Daddy, up to five tiles, stunned (TrollCombat
// knockBack).
func (s *shared) trollKnockBack(npc *game.NPC, target *game.Mobile) {
	tia := s.trollArenaFor(npc, target)
	if tia == nil {
		return
	}
	player := target.AsPlayer()
	if player == nil || player.ForceMovement() != nil {
		return
	}
	start := player.Location()
	center := npc.Location()
	half := npc.Size() / 2
	dx := signOf(start.X - center.X - half)
	dy := signOf(start.Y - center.Y - half)
	if dx == 0 && dy == 0 {
		return
	}
	end := start
	for step := 1; step <= trollKnockbackTiles; step++ {
		candidate := game.Location{X: start.X + dx*step, Y: start.Y + dy*step, Z: start.Z}
		if !s.trollLegalTile(tia, target, candidate) || !s.trollCanMoveStart(target, end, candidate) {
			break
		}
		end = candidate
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.CancelWalkTo()
	}
	game.StunTicks(target, trollStunTicks, false, false)
	flyback := s.chartSeqID("human_troll_flyback")
	if flyback >= 0 {
		player.PerformAnimation(flyback, 20)
	}
	if end == start {
		return
	}
	// Fly backwards while facing the attacker.
	faceX := center.X + half - start.X
	faceY := center.Y + half - start.Y
	facing := 2
	if abs(faceX) >= abs(faceY) {
		if faceX > 0 {
			facing = 1
		} else {
			facing = 3
		}
	} else if faceY > 0 {
		facing = 0
	}
	destination := end
	movement := &game.ForceMovement{
		Start:        start,
		Delta:        game.Location{X: end.X - start.X, Y: end.Y - start.Y, Z: 0},
		Speed:        20,
		ReverseSpeed: 40,
		Direction:    facing,
		Animation:    flyback,
	}
	task := game.NewForceMovementTask(player, 2, movement)
	valid := func() bool {
		return s.trollArenaFor(npc, target) == tia && player.Location() == start &&
			s.trollLegalTile(tia, target, destination) && s.trollCanMoveStart(target, start, destination)
	}
	inner := task.Task()
	inner.OnTick = func(int64) {
		if !valid() {
			inner.Stop()
		}
	}
	prevStop := inner.OnStop
	inner.OnStop = func() {
		if prevStop != nil {
			prevStop()
		}
		st := s.ensureChart()
		if st.knockbacks[player] == task {
			delete(st.knockbacks, player)
		}
	}
	st := s.ensureChart()
	st.knockbacks[player] = task
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(inner)
	}
	// Placement cancels NPC combat; resume it a tick
	// after the glide lands, without restoring the
	// player's interrupted action.
	s.chartLater(3, func() {
		if s.trollArenaFor(npc, target) == tia && player.Location() == destination && !player.NeedsPlacement && npc.GetCombat().Target() == nil {
			npc.GetCombat().Attack(target)
		}
	})
}

func (s *shared) trollKnockbackCleanup(p *game.Player) {
	st := s.ensureChart()
	if task := st.knockbacks[p]; task != nil {
		task.Task().Stop()
		delete(st.knockbacks, p)
	}
}
