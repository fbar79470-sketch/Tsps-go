package castlewars

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// mechFakeSession adds the catapult/object send surfaces to
// the lobby fake session.
type mechFakeSession struct {
	*fakeSession
}

func (f *mechFakeSession) SendInterface(id int) { f.record("interface %d", id) }
func (f *mechFakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.record("flags %d %d %d %d", uid, from, to, flags)
}
func (f *mechFakeSession) SendInterfacePosition(uid, x, y int) {
	f.record("pos %d %d %d", uid, x, y)
}
func (f *mechFakeSession) CloseInterface(id int) { f.record("closeinterface %d", id) }
func (f *mechFakeSession) SendObject(id, x, y, z, typ, face int) {
	f.record("object %d %d %d %d %d %d", id, x, y, z, typ, face)
}
func (f *mechFakeSession) SendObjectRemoval(x, y, z, typ, face int) {
	f.record("objectremoval %d %d %d %d %d", x, y, z, typ, face)
}
func (f *mechFakeSession) SendObjectAnimation(id, x, y, z, typ, face, anim int) {
	f.record("objectanim %d %d", id, anim)
}

// mechMatch starts a 1v1 game with deterministic rolls
// (randInt returns min) and registered, healthy players.
func mechMatch(t *testing.T) (*state, *game.Player, *game.Player, *int64) {
	t.Helper()
	s, sara, zam, cycle, _ := cwTestMatch(t)
	s.mech().randInt = func(min, max int) int { return min }
	for _, p := range []*game.Player{sara, zam} {
		p.SetRegistered(true)
		p.Skills().SetLevel(game.SkillHitpoints, 50)
	}
	return s, sara, zam, cycle
}

func mechObject(id, x, y, z, typ, face int) *game.GameObject {
	return game.NewGameObject(id, game.Location{X: x, Y: y, Z: z}, typ, face, nil)
}

func mechObjEvent(p *game.Player, obj *game.GameObject) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, Object: obj, ObjectID: obj.ID(), Location: obj.Location(),
	}
}

func mechItemEvent(p *game.Player, obj *game.GameObject, itemID, slot int) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{
		Player: p, Object: obj, ObjectID: obj.ID(),
		ItemID: itemID, ItemSlot: slot, Location: obj.Location(),
	}
}

func mechGive(t *testing.T, p *game.Player, itemID int) int {
	t.Helper()
	p.Inventory().Adds(itemID, 1)
	for slot, item := range p.Inventory().Items() {
		if item.ID() == itemID {
			return slot
		}
	}
	t.Fatalf("item %d not in inventory", itemID)
	return -1
}

func mechSession(p *game.Player) *mechFakeSession {
	if sess, ok := p.Session.(*mechFakeSession); ok {
		return sess
	}
	sess := &mechFakeSession{fakeSession: p.Session.(*fakeSession)}
	p.Session = sess
	return sess
}

func TestMechRegisterHookAssigned(t *testing.T) {
	if shared.registerMechanics == nil {
		t.Fatal("init did not assign registerMechanics")
	}
}

func TestMechLargeDoorBatterBreakRepair(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	s.mech().randInt = func(min, max int) int { return max } // 15 per swing
	leaf := mechObject(objLargeDoor24, 2426, 3088, 0, 0, 3)

	// Own door: refused. Enemy door: battering starts.
	if !s.attackDoor(mechObjEvent(sara, leaf)) {
		t.Fatal("own-door attack not claimed")
	}
	if len(s.mech().attackers) != 0 {
		t.Fatal("own-door attack registered an attacker")
	}
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3089, Z: 0})
	if !s.attackDoor(mechObjEvent(zam, leaf)) {
		t.Fatal("enemy-door attack not claimed")
	}
	s.setTeamVar(teamSaradomin, tvDoorHealth, 20)
	for i := 0; i < 5; i++ { // swings on ticks 0 and 4
		s.mechProcess(zam)
	}
	if got := s.getTeamVar(teamSaradomin, tvDoorHealth); got != 0 {
		t.Fatalf("door health = %d, want 0", got)
	}
	if len(s.mech().attackers) != 0 {
		t.Fatal("attacker not cleared after break")
	}
	swaps := s.mech().swaps
	if len(swaps) != 2 || swaps[0].to.id != objBrokenDoor2 || swaps[1].to.id != objBrokenDoor {
		t.Fatalf("break swaps = %+v", swaps)
	}

	// Repair: enemy refused, owner needs a toolkit, then
	// the door is whole again and the toolkit kept.
	broken := mechObject(objBrokenDoor2, 2426, 3087, 0, 0, 0)
	s.repairDoor(mechObjEvent(zam, broken))
	s.repairDoor(mechObjEvent(sara, broken))
	if got := s.getTeamVar(teamSaradomin, tvDoorHealth); got != 0 {
		t.Fatalf("door repaired without toolkit, health %d", got)
	}
	mechGive(t, sara, itemToolkit)
	s.repairDoor(mechObjEvent(sara, broken))
	if got := s.getTeamVar(teamSaradomin, tvDoorHealth); got != doorMaxHealth {
		t.Fatalf("door health after repair = %d", got)
	}
	if !sara.Inventory().Contains(itemToolkit) {
		t.Fatal("toolkit consumed by repair")
	}
}

func TestMechLargeDoorGuard(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	leaf := mechObject(objLargeDoor24, 2426, 3088, 0, 0, 3)
	toggle := func(p *game.Player) *doors.DoorToggleEvent {
		req := &doors.DoorToggleEvent{Player: p, Object: leaf, ObjectID: leaf.ID(), Location: leaf.Location()}
		s.mechDoorToggle(req)
		return req
	}
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3089, Z: 0}) // outside Sara
	if req := toggle(zam); !req.Handled {
		t.Fatal("enemy outside not refused the large door")
	}
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3087, Z: 0}) // already inside
	if req := toggle(zam); req.Handled {
		t.Fatal("enemy inside refused the large door")
	}
	game.MovePlayerTo(sara, game.Location{X: 2426, Y: 3089, Z: 0})
	if req := toggle(sara); req.Handled {
		t.Fatal("owner refused own large door")
	}
}

func TestMechSideDoorLockUnlockPick(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	locked := mechObject(objSideDoorSara, 2415, 3073, 0, 0, 2)

	// Attacker outside fails the pick on a non-1 roll.
	game.MovePlayerTo(zam, game.Location{X: 2414, Y: 3073, Z: 0})
	s.mech().randInt = func(min, max int) int { return 2 }
	s.unlockSideDoor(mechObjEvent(zam, locked))
	if s.getTeamVar(teamSaradomin, tvDoorUnlocked) != 0 {
		t.Fatal("failed pick unlocked the side door")
	}
	// A 1 picks it: opened one tile out from face 2 (+x).
	s.mech().randInt = func(min, max int) int { return 1 }
	s.unlockSideDoor(mechObjEvent(zam, locked))
	if s.getTeamVar(teamSaradomin, tvDoorUnlocked) != 1 {
		t.Fatal("picked side door not marked unlocked")
	}
	open := s.mech().openSideDoors[teamSaradomin]
	if open == nil || open.opened.id != objSideDoorSaraOp ||
		open.opened.loc != (game.Location{X: 2416, Y: 3073, Z: 0}) || open.opened.face != 3 {
		t.Fatalf("opened side door = %+v", open)
	}
	// Lock it again.
	openObj := mechObject(objSideDoorSaraOp, 2416, 3073, 0, 0, 3)
	if !s.lockSideDoor(mechObjEvent(sara, openObj)) {
		t.Fatal("lock not claimed")
	}
	if s.getTeamVar(teamSaradomin, tvDoorUnlocked) != 0 {
		t.Fatal("locked side door still marked unlocked")
	}
	// Owner unlocks freely, no roll.
	s.mech().randInt = func(min, max int) int { return max }
	s.unlockSideDoor(mechObjEvent(sara, locked))
	if s.getTeamVar(teamSaradomin, tvDoorUnlocked) != 1 {
		t.Fatal("owner could not unlock own side door")
	}
}

func TestMechTunnelBlastAndCollapse(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	rocks := mechObject(objRocksFull, 2401, 9494, 0, 10, 0)

	// Two explosive potions clear both layers.
	slot := mechGive(t, sara, itemExplosivePotion)
	if !s.blastRocks(mechItemEvent(sara, rocks, itemExplosivePotion, slot)) {
		t.Fatal("blast rocks not claimed")
	}
	if s.mech().tunnelLayer[0] != 1 || sara.Inventory().Contains(itemExplosivePotion) {
		t.Fatal("first blast did not halve the pile / consume the potion")
	}
	half := mechObject(objRocksHalf, 2401, 9494, 0, 10, 0)
	slot = mechGive(t, sara, itemExplosivePotion)
	s.blastRocks(mechItemEvent(sara, half, itemExplosivePotion, slot))
	if s.mech().tunnelLayer[0] != 0 || s.getTeamVar(teamSaradomin, tvTunnelNSClear) != 1 {
		t.Fatal("second blast did not clear the tunnel")
	}

	// Collapsing on a victim under the patch kills them;
	// collapsing again keeps the potion.
	game.MovePlayerTo(zam, game.Location{X: 2402, Y: 9495, Z: 0})
	wall := mechObject(objCaveWall, 2400, 9493, 0, 0, 0)
	slot = mechGive(t, sara, itemExplosivePotion)
	s.blastWall(mechItemEvent(sara, wall, itemExplosivePotion, slot))
	if s.mech().tunnelLayer[0] != 2 || s.getTeamVar(teamSaradomin, tvTunnelNSClear) != 0 {
		t.Fatal("collapse did not re-block the tunnel")
	}
	if got := zam.GetCombat().HitQueue().QueuedDamage(); got != 50 {
		t.Fatalf("crush damage queued = %d, want full 50hp", got)
	}
	slot = mechGive(t, sara, itemExplosivePotion)
	s.blastWall(mechItemEvent(sara, wall, itemExplosivePotion, slot))
	if !sara.Inventory().Contains(itemExplosivePotion) {
		t.Fatal("potion consumed collapsing an already-blocked tunnel")
	}
	// A cave wall that is not a patch corner falls through.
	elsewhere := mechObject(objCaveWall, 2400, 9400, 0, 0, 0)
	if s.blastWall(mechItemEvent(sara, elsewhere, itemExplosivePotion, slot)) {
		t.Fatal("non-patch cave wall claimed")
	}
}

func TestMechTunnelMining(t *testing.T) {
	s, sara, _, _ := mechMatch(t)
	s.emit = func(name string, payload any) {
		switch req := payload.(type) {
		case *mining.BestPickaxeRequest:
			req.Pickaxe = &mining.Pickaxe{ID: itemBronzePickaxe, AttemptIntervalTicks: 2, Animation: 624}
		case *mining.RollIntervalRequest:
			ticks := 2
			req.Ticks = &ticks
		}
	}
	game.MovePlayerTo(sara, game.Location{X: 2400, Y: 9494, Z: 0})
	rocks := mechObject(objRocksFull, 2401, 9494, 0, 10, 0)
	if !s.mineRocks(mechObjEvent(sara, rocks)) {
		t.Fatal("mine rocks not claimed")
	}
	s.processMiner(sara)
	if s.mech().tunnelLayer[0] != 2 {
		t.Fatal("layer cleared before the interval elapsed")
	}
	s.processMiner(sara) // interval done: full -> half
	if s.mech().tunnelLayer[0] != 1 {
		t.Fatalf("layer = %d after one interval, want half", s.mech().tunnelLayer[0])
	}
	s.processMiner(sara)
	s.processMiner(sara) // half -> clear
	if s.mech().tunnelLayer[0] != 0 || s.getTeamVar(teamSaradomin, tvTunnelNSClear) != 1 {
		t.Fatal("mining did not clear the tunnel")
	}
	if len(s.mech().miners) != 0 {
		t.Fatal("miner not stopped after clearing")
	}

	// No pickaxe: refused out loud, no miner.
	s.emit = func(name string, payload any) {}
	s.mineRocks(mechObjEvent(sara, rocks))
	if len(s.mech().miners) != 0 {
		t.Fatal("miner started without a pickaxe")
	}
}

func TestMechTunnelFlagDropTile(t *testing.T) {
	s, _, _, _ := mechMatch(t)
	// Blocked patch: the standard goes home.
	if _, ok := s.tunnelFlagDropTile(game.Location{X: 2401, Y: 9494, Z: 0}); ok {
		t.Fatal("blocked patch accepted a flag drop")
	}
	// Outside every patch: unchanged.
	outside := game.Location{X: 2400, Y: 3100, Z: 0}
	if loc, ok := s.tunnelFlagDropTile(outside); !ok || loc != outside {
		t.Fatalf("outside drop = %v,%v", loc, ok)
	}
	// Cleared NS patch: inside floor corner along y.
	s.setTunnelLayer(0, 0)
	if loc, ok := s.tunnelFlagDropTile(game.Location{X: 2402, Y: 9494, Z: 0}); !ok ||
		loc != (game.Location{X: 2402, Y: 9493, Z: 0}) {
		t.Fatalf("NS south drop = %v,%v", loc, ok)
	}
	if loc, ok := s.tunnelFlagDropTile(game.Location{X: 2401, Y: 9495, Z: 0}); !ok ||
		loc != (game.Location{X: 2401, Y: 9496, Z: 0}) {
		t.Fatalf("NS north drop = %v,%v", loc, ok)
	}
	// Cleared EW patch: inside floor corner along x.
	s.setTunnelLayer(1, 0)
	if loc, ok := s.tunnelFlagDropTile(game.Location{X: 2409, Y: 9504, Z: 0}); !ok ||
		loc != (game.Location{X: 2408, Y: 9504, Z: 0}) {
		t.Fatalf("EW west drop = %v,%v", loc, ok)
	}
	if !s.isTunnelRockTile(game.Location{X: 2391, Y: 9502, Z: 0}) ||
		s.isTunnelRockTile(game.Location{X: 2391, Y: 9502, Z: 1}) {
		t.Fatal("isTunnelRockTile wrong")
	}
}

func TestMechCatapultOperateAimFire(t *testing.T) {
	s, sara, zam, cycle := mechMatch(t)
	sess := mechSession(sara)
	catapult := mechObject(objCatapultSara, 2413, 3088, 0, 11, 3)

	// Enemy and rockless owner are refused.
	s.operateCatapult(mechObjEvent(zam, catapult))
	s.operateCatapult(mechObjEvent(sara, catapult))
	if len(s.mech().aims) != 0 {
		t.Fatal("aim opened for enemy / without a rock")
	}
	mechGive(t, sara, itemRock)
	if !s.operateCatapult(mechObjEvent(sara, catapult)) {
		t.Fatal("operate not claimed")
	}
	if !sess.called("interface 54") {
		t.Fatalf("catapult interface not sent: %v", sess.calls)
	}
	// Aim: x+2, z+1, clamped at 0 below.
	click := func(child int) {
		s.adjustAim(&plugins.InterfaceActionClickEvent{Player: sara, ButtonID: catapultUID(child)})
	}
	click(catapultBtnXUp)
	click(catapultBtnXUp)
	click(catapultBtnZUp)
	click(catapultBtnZDown)
	click(catapultBtnZDown) // clamps at 0
	aim := s.mech().aims[sara]
	if aim == nil || aim.horizontal != 2 || aim.vertical != 0 {
		t.Fatalf("aim = %+v", aim)
	}
	if got := landingTile(*aim); got != (game.Location{X: 2411, Y: 3091, Z: 0}) {
		t.Fatalf("landing tile = %v, want (2411,3091,0)", got)
	}
	// Fire: rock consumed, splash lands after the flight.
	game.MovePlayerTo(zam, game.Location{X: 2411, Y: 3091, Z: 0})
	s.fireCatapult(&plugins.InterfaceActionClickEvent{Player: sara, ButtonID: catapultUID(catapultBtnFire)})
	if sara.Inventory().Contains(itemRock) {
		t.Fatal("rock not consumed on fire")
	}
	if got := zam.GetCombat().HitQueue().QueuedDamage(); got != 0 {
		t.Fatalf("splash applied before flight, queued %d", got)
	}
	*cycle += catapultFlightTicks
	s.mechProcess(sara)
	if got := zam.GetCombat().HitQueue().QueuedDamage(); got != catapultSplashMin {
		t.Fatalf("splash damage queued = %d, want %d", got, catapultSplashMin)
	}
}

func TestMechCatapultBreakRepairBotFire(t *testing.T) {
	s, sara, zam, cycle := mechMatch(t)
	catapult := mechObject(objCatapultSara, 2413, 3088, 0, 11, 3)

	// Own-team break refused; enemy break works.
	slot := mechGive(t, sara, itemExplosivePotion)
	s.breakCatapult(mechItemEvent(sara, catapult, itemExplosivePotion, slot))
	if s.getTeamVar(teamSaradomin, tvCatapultBroken) != 0 {
		t.Fatal("own catapult broken by owner")
	}
	slot = mechGive(t, zam, itemExplosivePotion)
	s.breakCatapult(mechItemEvent(zam, catapult, itemExplosivePotion, slot))
	if s.getTeamVar(teamSaradomin, tvCatapultBroken) != 1 {
		t.Fatal("enemy break did not mark catapult broken")
	}
	// Bot fire refuses while broken; repair needs toolkit.
	mechGive(t, sara, itemRock)
	if s.cwCatapultBotFire(sara, 2400, 3100) {
		t.Fatal("bot fire launched from a broken catapult")
	}
	broken := mechObject(objCatapultSaraBrk, 2413, 3088, 0, 10, 3)
	s.repairCatapultObject(mechObjEvent(sara, broken))
	if s.getTeamVar(teamSaradomin, tvCatapultBroken) != 1 {
		t.Fatal("catapult repaired without a toolkit")
	}
	mechGive(t, sara, itemToolkit)
	s.repairCatapultObject(mechObjEvent(sara, broken))
	if s.getTeamVar(teamSaradomin, tvCatapultBroken) != 0 {
		t.Fatal("catapult not repaired")
	}
	// Bot fire launches once, then cools down.
	if !s.cwCatapultBotFire(sara, 2400, 3100) {
		t.Fatal("bot fire refused when ready")
	}
	mechGive(t, sara, itemRock)
	if s.cwCatapultBotFire(sara, 2400, 3100) {
		t.Fatal("bot fire ignored its cooldown")
	}
	*cycle += catapultBotCooldownTicks
	if !s.cwCatapultBotFire(sara, 2400, 3100) {
		t.Fatal("bot fire still cooling down after the cooldown")
	}
	// Landing inversion stays inside the reachable grid.
	if got := clicksForTarget(teamSaradomin, 2412, 3091); got != (game.Location{X: 2412, Y: 3091, Z: 0}) {
		t.Fatalf("clicksForTarget origin = %v", got)
	}
	if got := clicksForTarget(teamZamorak, 9999, 9999); got.X > 2387+15 || got.Y < 3116-15 {
		t.Fatalf("clicksForTarget out of grid = %v", got)
	}
}

// mechBarricades installs spawn/remove overrides and
// returns the removed list.
func mechBarricades(s *state) *[]*game.NPC {
	removed := &[]*game.NPC{}
	s.mech().spawnOverride = func(id int, loc game.Location) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetHitpoints(50)
		return npc
	}
	s.mech().removeOverride = func(npc *game.NPC) bool {
		*removed = append(*removed, npc)
		return true
	}
	return removed
}

func mechSetupBarricade(t *testing.T, s *state, p *game.Player) *game.NPC {
	t.Helper()
	mechGive(t, p, itemBarricade)
	before := len(s.mech().barricades)
	s.setupBarricade(&plugins.PluginItemActionEvent{Player: p, ItemID: itemBarricade})
	if len(s.mech().barricades) != before+1 {
		t.Fatal("barricade not set up")
	}
	for npc := range s.mech().barricades {
		if npc.Location() == p.Location() {
			return npc
		}
	}
	t.Fatal("placed barricade not found")
	return nil
}

func TestMechBarricadeSetupCapAndTiles(t *testing.T) {
	s, sara, _, _ := mechMatch(t)
	mechBarricades(s)
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	npc := mechSetupBarricade(t, s, sara)
	if npc.ID != npcBarricadeSaradomin {
		t.Fatalf("barricade npc id = %d", npc.ID)
	}
	if sara.Inventory().Contains(itemBarricade) {
		t.Fatal("barricade item not consumed")
	}
	if s.barricadeCount[teamSaradomin] != 1 {
		t.Fatalf("overlay barricade count = %d", s.barricadeCount[teamSaradomin])
	}
	// Same tile again: blocked by the tracked barricade.
	mechGive(t, sara, itemBarricade)
	s.setupBarricade(&plugins.PluginItemActionEvent{Player: sara, ItemID: itemBarricade})
	if len(s.mech().barricades) != 1 {
		t.Fatal("second barricade stacked on the same tile")
	}
	// Stepping stones and tunnel rock tiles refuse.
	for _, loc := range []game.Location{
		{X: 2419, Y: 3123, Z: 0}, // stepping stone
		{X: 2401, Y: 9494, Z: 0}, // tunnel patch
	} {
		game.MovePlayerTo(sara, loc)
		s.setupBarricade(&plugins.PluginItemActionEvent{Player: sara, ItemID: itemBarricade})
		if len(s.mech().barricades) != 1 {
			t.Fatalf("barricade placed on refused tile %v", loc)
		}
	}
	// Cap: fill to 10, the next is refused.
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	for i := 0; i < maxBarricades-1; i++ {
		s.trackBarricade(game.NewNPC(npcBarricadeSaradomin,
			game.Location{X: 2400 + i, Y: 3100, Z: 0}), teamSaradomin)
	}
	game.MovePlayerTo(sara, game.Location{X: 2421, Y: 3100, Z: 0})
	s.setupBarricade(&plugins.PluginItemActionEvent{Player: sara, ItemID: itemBarricade})
	if s.barricadeTeamCount(teamSaradomin) != maxBarricades {
		t.Fatalf("barricade count = %d, cap %d exceeded or not reached",
			s.barricadeTeamCount(teamSaradomin), maxBarricades)
	}
	// Death frees a slot.
	s.releaseDeadBarricade(npc)
	if s.barricadeTeamCount(teamSaradomin) != maxBarricades-1 ||
		s.barricadeCount[teamSaradomin] != maxBarricades-1 {
		t.Fatal("dead barricade did not free its slot")
	}
}

func TestMechBarricadeBurnExtinguishBlowUp(t *testing.T) {
	s, sara, zam, cycle := mechMatch(t)
	removed := mechBarricades(s)
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	npc := mechSetupBarricade(t, s, sara)

	// The Burn option only explains itself.
	s.requireManualBurn(&plugins.NpcInteractionEvent{Player: zam, NPC: npc})
	if isBurningBarricade(npc) {
		t.Fatal("Burn option lit the barricade")
	}
	// Tinderbox use lights it (transform id+1).
	mechGive(t, zam, itemTinderbox)
	game.MovePlayerTo(zam, game.Location{X: 2421, Y: 3100, Z: 0})
	s.useItemOnBarricade(&plugins.PluginItemOnNpcEvent{
		Player: zam, Target: npc, ItemID: itemTinderbox,
	})
	if !isBurningBarricade(npc) || npc.ContentID() != npc.ID+1 {
		t.Fatal("tinderbox did not light the barricade")
	}
	// A burning barricade cannot be blown up.
	slot := mechGive(t, zam, itemExplosivePotion)
	s.blowUpBarricade(zam, npc, slot)
	if !s.isBarricade(npc) || !zam.Inventory().Contains(itemExplosivePotion) {
		t.Fatal("burning barricade blown up / potion consumed")
	}
	// Extinguish: water becomes an empty bucket, burn ends.
	mechGive(t, sara, itemBucketOfWater)
	game.MovePlayerTo(sara, game.Location{X: 2419, Y: 3100, Z: 0})
	s.extinguishBarricade(&plugins.NpcInteractionEvent{Player: sara, NPC: npc})
	if isBurningBarricade(npc) || sara.Inventory().Contains(itemBucketOfWater) ||
		!sara.Inventory().Contains(itemBucket) {
		t.Fatal("extinguish did not swap water for bucket / clear burn")
	}
	*cycle += burnTicks + 1
	s.mechProcess(sara)
	if !s.isBarricade(npc) {
		t.Fatal("extinguished barricade burned down anyway")
	}
	// Light it again and let it burn down.
	s.burnBarricade(zam, npc)
	*cycle += burnTicks
	s.mechProcess(sara)
	if s.isBarricade(npc) || len(*removed) != 1 {
		t.Fatal("barricade did not burn down")
	}
	// Explosive potion destroys a fresh one outright.
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	npc2 := mechSetupBarricade(t, s, sara)
	slot = mechGive(t, zam, itemExplosivePotion)
	before := zam.Inventory().GetAmount(itemExplosivePotion)
	s.blowUpBarricade(zam, npc2, slot)
	if s.isBarricade(npc2) || zam.Inventory().GetAmount(itemExplosivePotion) != before-1 {
		t.Fatal("explosive potion did not destroy the barricade")
	}
	if s.barricadeCount[teamSaradomin] != 0 {
		t.Fatalf("overlay count after removal = %d", s.barricadeCount[teamSaradomin])
	}
}

func TestMechExplosiveDrop(t *testing.T) {
	s, sara, _, _ := mechMatch(t)
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	slot := mechGive(t, sara, itemExplosivePotion)
	e := &plugins.ItemDropEvent{
		Player: sara, ItemID: itemExplosivePotion, Slot: slot, DropToGround: true,
	}
	s.dropExplosive(e)
	if !e.Handled || e.DropToGround {
		t.Fatal("explosive drop not claimed / still drops")
	}
	if sara.Inventory().Contains(itemExplosivePotion) {
		t.Fatal("dropped explosive potion kept")
	}
	if got := sara.GetCombat().HitQueue().QueuedDamage(); got != explosiveDropDamage {
		t.Fatalf("drop damage queued = %d, want %d", got, explosiveDropDamage)
	}
	if text, _, ok := sara.LastForceChat(); !ok || text != "Ow!" {
		t.Fatalf("force chat = %q,%v", text, ok)
	}
	// Other items fall through.
	other := &plugins.ItemDropEvent{Player: sara, ItemID: itemRock, DropToGround: true}
	s.dropExplosive(other)
	if other.Handled {
		t.Fatal("rock drop claimed by explosives")
	}
}

func TestMechRopeHangAndClimb(t *testing.T) {
	s, sara, _, cycle := mechMatch(t)
	// Battlement face 2: the rope hangs one tile east.
	battlement := mechObject(objBattlementsSara, 2420, 3080, 1, 0, 2)
	slot := mechGive(t, sara, itemRope)
	if !s.hangRope(mechItemEvent(sara, battlement, itemRope, slot)) {
		t.Fatal("hang rope not claimed")
	}
	ropeTile := game.Location{X: 2421, Y: 3080, Z: 0}
	if top, ok := s.mech().ropes[ropeTile]; !ok || top != battlement.Location() {
		t.Fatalf("ropes = %v", s.mech().ropes)
	}
	if sara.Inventory().Contains(itemRope) {
		t.Fatal("rope item not consumed")
	}
	// A second rope on the same tile is refused, kept.
	slot = mechGive(t, sara, itemRope)
	s.hangRope(mechItemEvent(sara, battlement, itemRope, slot))
	if !sara.Inventory().Contains(itemRope) || len(s.mech().ropes) != 1 {
		t.Fatal("duplicate rope hung / item consumed")
	}
	// Climb: lands on the battlement a tick later.
	game.MovePlayerTo(sara, ropeTile)
	rope := mechObject(objClimbingRope, ropeTile.X, ropeTile.Y, 0, ropeObjectType, 0)
	if !s.climbRope(mechObjEvent(sara, rope)) {
		t.Fatal("climb rope not claimed")
	}
	*cycle++
	s.mechProcess(sara)
	if sara.Location() != battlement.Location() {
		t.Fatalf("climb landed at %v, want %v", sara.Location(), battlement.Location())
	}
}

func TestMechNavigationClimbs(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	cases := []struct {
		obj  *game.GameObject
		want game.Location
	}{
		{mechObject(objLadder195, 2421, 3073, 0, 0, 0), game.Location{X: 2421, Y: 3074, Z: 1}},
		{mechObject(objLadder46, 2421, 3073, 1, 0, 0), game.Location{X: 2421, Y: 3074, Z: 0}},
		{mechObject(objStaircase13, 2430, 3081, 2, 0, 0), game.Location{X: 2427, Y: 3081, Z: 1}},
		{mechObject(objGate26, 2399, 3099, 0, 0, 0), game.Location{X: 2399, Y: 9500, Z: 0}},
		{mechObject(objGate26, 2400, 9508, 0, 0, 0), game.Location{X: 2400, Y: 9507, Z: 0}},
		{mechObject(objLadder63, 2429, 3074, 1, 0, 0), game.Location{X: 2429, Y: 3075, Z: 2}},
		{mechObject(objStaircase17, 2416, 3074, 0, 0, 0), game.Location{X: 2415, Y: 3083, Z: 0}},
	}
	for _, c := range cases {
		if !s.climb(sara, c.obj) {
			t.Fatalf("climb %d at %v not claimed", c.obj.ID(), c.obj.Location())
		}
		if sara.Location() != c.want {
			t.Fatalf("climb %d landed %v, want %v", c.obj.ID(), sara.Location(), c.want)
		}
	}
	// A staircase at a non-route tile falls through.
	if s.climb(sara, mechObject(objStaircase13, 2400, 3100, 0, 0, 0)) {
		t.Fatal("non-castle staircase claimed")
	}
	// Trapdoors: the blocked team is refused, the other drops.
	trapdoor := mechObject(objTrapdoor16, 2429, 3074, 0, 0, 0)
	game.MovePlayerTo(zam, game.Location{X: 2429, Y: 3074, Z: 0})
	if !s.climb(zam, trapdoor) || zam.Location().Z != 0 {
		t.Fatal("blocked team dropped through its trapdoor")
	}
	if !s.climb(sara, trapdoor) || sara.Location() != (game.Location{X: 2429, Y: 3075, Z: 1}) {
		t.Fatalf("trapdoor landed %v", sara.Location())
	}
	// A standard carrier may not climb into a respawn room.
	s.cwCarryFlag(sara, teamZamorak)
	game.MovePlayerTo(sara, game.Location{X: 2429, Y: 3074, Z: 0})
	s.climb(sara, trapdoor)
	if sara.Location() != (game.Location{X: 2429, Y: 3074, Z: 0}) {
		t.Fatal("flag carrier climbed into the respawn room")
	}
}

func TestMechNavigationBarrierStoneRoutes(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	barrier := mechObject(objBarrierSara, 2426, 3080, 1, 0, 0)
	// Enemy team is refused at the barrier.
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3080, Z: 1})
	e := mechObjEvent(zam, barrier)
	s.useCastleObject(e)
	if !e.Handled {
		t.Fatal("barrier click not claimed")
	}
	// Route: approach from the player's side tile.
	route := &plugins.ObjectRouteEvent{
		Player: sara, Object: barrier, ObjectID: objBarrierSara,
		SourceLocation: game.Location{X: 2426, Y: 3085, Z: 1},
	}
	s.mechObjectRoute(route)
	if route.Destination == nil || *route.Destination != (game.Location{X: 2426, Y: 3081, Z: 1}) {
		t.Fatalf("barrier route destination = %v", route.Destination)
	}
	// Door route: threshold from the player's own side.
	leaf := mechObject(objLargeDoor24, 2426, 3088, 0, 0, 3)
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3095, Z: 0})
	doorRoute := &plugins.ObjectRouteEvent{
		Player: zam, Object: leaf, ObjectID: objLargeDoor24,
		SourceLocation: zam.Location(),
	}
	s.mechObjectRoute(doorRoute)
	if doorRoute.Destination == nil || *doorRoute.Destination != (game.Location{X: 2426, Y: 3088, Z: 0}) {
		t.Fatalf("door route destination = %v", doorRoute.Destination)
	}
	game.MovePlayerTo(zam, game.Location{X: 2426, Y: 3080, Z: 0})
	doorRoute = &plugins.ObjectRouteEvent{
		Player: zam, Object: leaf, ObjectID: objLargeDoor24,
		SourceLocation: zam.Location(),
	}
	s.mechObjectRoute(doorRoute)
	if doorRoute.Destination == nil || doorRoute.Destination.Y != 3087 {
		t.Fatalf("inside door route destination = %v", doorRoute.Destination)
	}
	// Stepping stone: hop one tile; diagonal refused.
	game.MovePlayerTo(sara, game.Location{X: 2419, Y: 3123, Z: 0})
	stone := mechObject(objSteppingStone, 2419, 3125, 0, 10, 0)
	s.hopSteppingStone(sara, stone)
	if dest, ok := sara.MovementQueue().GetDestination(); !ok ||
		dest != (game.Location{X: 2419, Y: 3124, Z: 0}) {
		t.Fatalf("stone hop destination = %v,%v", dest, ok)
	}
	sara.MovementQueue().Reset(true)
	s.hopSteppingStone(sara, mechObject(objSteppingStone, 2420, 3124, 0, 10, 0))
	if _, ok := sara.MovementQueue().GetDestination(); ok {
		t.Fatal("diagonal stone hop queued")
	}
}

func TestMechResetRebuildsCastle(t *testing.T) {
	s, sara, zam, _ := mechMatch(t)
	removed := mechBarricades(s)
	// Break a door, clear a tunnel, hang a rope, place a
	// barricade, open a side door.
	s.breakDoor(teamSaradomin)
	s.setTunnelLayer(0, 0)
	s.setTeamVar(teamSaradomin, tvTunnelNSClear, 1)
	battlement := mechObject(objBattlementsSara, 2420, 3080, 1, 0, 2)
	s.hangRope(mechItemEvent(sara, battlement, itemRope, mechGive(t, sara, itemRope)))
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3100, Z: 0})
	mechSetupBarricade(t, s, sara)
	s.openSideDoor(teamZamorak, mechObject(objSideDoorZam, 2384, 3134, 0, 0, 0))
	if len(s.mech().swaps) == 0 {
		t.Fatal("no swaps recorded before reset")
	}
	_ = zam

	s.resetMechanics()
	m := s.mech()
	if len(m.swaps) != 0 || len(m.ropes) != 0 || len(m.openSideDoors) != 0 ||
		len(m.barricades) != 0 || len(*removed) != 1 {
		t.Fatalf("reset left state: swaps=%d ropes=%d side=%d barricades=%d removed=%d",
			len(m.swaps), len(m.ropes), len(m.openSideDoors), len(m.barricades), len(*removed))
	}
	for i, layer := range m.tunnelLayer {
		if layer != 2 {
			t.Fatalf("tunnel %d layer = %d after reset", i, layer)
		}
	}
	if s.barricadeCount[teamSaradomin] != 0 {
		t.Fatal("barricade count not re-synced on reset")
	}
}
