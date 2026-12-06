package game

import "testing"

// Thrall system tests (Slice D1): the ArceuusThralls.ts port
// driven through a ticking world with the thrall wiring
// installed (the npc_death_respawn_test.go shape). Summoning
// happens between Process calls, as a cast during a player
// turn does; the thrall task ticks in the task_manager phase
// and the add queue drains later the same cycle, so a
// thrall's first acting tick is the second Process after the
// summon.

type thrallEvent struct {
	name    string
	payload any
}

// thrallTestWorld builds a ticking world with the thrall
// wiring installed (definition sources serve one fake
// definition with attack anim 13686) and the combat cycle
// source bound. Globals are restored on cleanup.
func thrallTestWorld(t *testing.T) *World {
	t.Helper()
	resetCombatHooks(t)
	w := NewWorld(Location{X: 3000, Y: 3000, Z: 0})
	def := newCombatFakeDef()
	def.attackAnim = 13686
	w.InstallThrallWiring(
		func(int) int { return 10 },
		func(int) NPCDefinition { return def },
	)
	w.Hooks.CombatHits = ProcessAllHitQueues
	SetCombatCycleSource(w.ProcessCycle)
	t.Cleanup(func() {
		SetThrallWiring(nil, nil, nil, nil, nil)
		SetCombatCycleSource(nil)
		lastHitQueueCycle = 0
	})
	return w
}

// thrallTestPlayer adds a player to the world at (x, y) with
// Magic and Prayer 99 and a recording custom-event sink.
func thrallTestPlayer(t *testing.T, w *World, x, y int) (*Player, *[]thrallEvent) {
	t.Helper()
	player := NewPlayer("thraller", Location{X: x, Y: y, Z: 0})
	player.Session = newFakeSession()
	player.GetCombat() // bind identity
	setPlayerLevels(player, map[int]int{SkillMagic: 99, SkillPrayer: 99, SkillHitpoints: 99})
	events := &[]thrallEvent{}
	player.EmitCustomEvent = func(name string, payload any) {
		*events = append(*events, thrallEvent{name, payload})
	}
	w.QueueAddPlayer(player)
	w.Process()
	if !player.IsRegistered() {
		t.Fatal("player not registered after add drain")
	}
	return player, events
}

// thrallTestTarget adds a stationary NPC that never fights
// back, at full 100 hitpoints.
func thrallTestTarget(t *testing.T, w *World, x, y int) *NPC {
	t.Helper()
	def := newCombatFakeDef()
	def.fightBack = false
	target := NewNPC(3036, Location{X: x, Y: y, Z: 0})
	target.Visible = true
	target.SetDefinition(def)
	target.SetHitpoints(100)
	target.GetCombat() // bind identity
	w.QueueAddNPC(target)
	w.Process()
	if !target.IsRegistered() {
		t.Fatal("target not registered after add drain")
	}
	return target
}

// engageThrallTarget makes target the player's combat target
// without the player ever swinging or walking in: the attack
// delay and the manual-movement window hold the player's own
// combat still while Target() stays set for the thrall task.
func engageThrallTarget(player *Player, target *NPC) {
	player.GetCombat().Attack(&target.Mobile)
	player.GetCombat().SetAttackDelay(100000)
	player.GetCombat().PreserveMovementForTicks(100000)
}

func thrallEventsNamed(events []thrallEvent, name string) []any {
	var out []any
	for _, e := range events {
		if e.name == name {
			out = append(out, e.payload)
		}
	}
	return out
}

func processN(w *World, n int) {
	for i := 0; i < n; i++ {
		w.Process()
	}
}

var ghostSpec = ThrallSpec{NpcID: 10880, PrayerCost: 6, MaxHit: 3, AttackDistance: 6, RiseAnim: 13683, ImpactGraphic: 1903}

func TestSummonThrallSpawnsMarkedNpcAndDeductsPrayer(t *testing.T) {
	w := thrallTestWorld(t)
	player, events := thrallTestPlayer(t, w, 3000, 3000)

	if !SummonThrall(player, ghostSpec) {
		t.Fatal("SummonThrall returned false with wiring installed")
	}
	if got := player.Skills().CurrentLevel(SkillPrayer); got != 93 {
		t.Errorf("prayer after summon = %d, want 93 (99-6)", got)
	}
	thrall := CurrentThrall(player)
	if thrall == nil {
		t.Fatal("CurrentThrall nil after summon")
	}
	if thrall.ID != 10880 {
		t.Errorf("thrall id = %d, want 10880", thrall.ID)
	}
	if thrall.Owner() != player {
		t.Error("thrall owner is not the player")
	}
	if !thrall.IsPet() {
		t.Error("thrall is not marked pet")
	}
	if !thrall.GetCombat().Untargetable() {
		t.Error("thrall is not untargetable")
	}
	if thrall.GetFollowing() != &player.Mobile {
		t.Error("thrall is not following the player")
	}
	if !thrall.skipDefaultRespawn {
		t.Error("thrall does not skip the default respawn")
	}
	if !thrall.Location().Equals(player.Location()) {
		t.Errorf("thrall at %v, want the player's tile %v", thrall.Location(), player.Location())
	}
	if thrall.Animation() == nil || thrall.Animation().ID != 13683 {
		t.Errorf("rise animation = %v, want 13683", thrall.Animation())
	}
	if thrall.Graphic() == nil || thrall.Graphic().ID != 1903 {
		t.Errorf("impact graphic = %v, want 1903", thrall.Graphic())
	}
	durations := thrallEventsNamed(*events, ThrallDurationEventName)
	if len(durations) != 1 {
		t.Fatalf("duration events = %d, want 1", len(durations))
	}
	if payload := durations[0].(*ThrallDurationPayload); payload.Ticks != 99 || payload.Player != player {
		t.Errorf("duration payload = %+v, want Ticks 99 for the player", payload)
	}

	w.Process()
	if !thrall.IsRegistered() {
		t.Error("thrall not registered after the add drain")
	}
	found := false
	for _, n := range w.NPCs().All() {
		if n == thrall {
			found = true
		}
	}
	if !found {
		t.Error("thrall not in the world NPC list")
	}
}

func TestSummonThrallFailsWithoutWiring(t *testing.T) {
	resetCombatHooks(t)
	SetThrallWiring(nil, nil, nil, nil, nil)
	SetNpcRespawnScheduler(nil)
	SetNpcRemover(nil)
	t.Cleanup(func() {
		SetThrallWiring(nil, nil, nil, nil, nil)
		SetNpcRespawnScheduler(nil)
		SetNpcRemover(nil)
	})
	player := NewPlayer("unwired", Location{X: 3000, Y: 3000, Z: 0})
	player.GetCombat()
	setPlayerLevels(player, map[int]int{SkillMagic: 99, SkillPrayer: 99})

	if SummonThrall(player, ghostSpec) {
		t.Fatal("SummonThrall succeeded with no world wiring")
	}
	if got := player.Skills().CurrentLevel(SkillPrayer); got != 99 {
		t.Errorf("prayer after failed summon = %d, want 99 (unchanged)", got)
	}
	if CurrentThrall(player) != nil {
		t.Error("failed summon left a thrall attribute")
	}
}

func TestThrallDurationEventIsMutable(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	player.EmitCustomEvent = func(name string, payload any) {
		if name == ThrallDurationEventName {
			payload.(*ThrallDurationPayload).Ticks = 3
		}
	}
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	// Duration 3: task ticks count 2 (pre-drain), 1, then 0
	// removes. The thrall stands registered after two
	// cycles and is gone after the third.
	processN(w, 2)
	if !thrall.IsRegistered() {
		t.Fatal("thrall gone before its mutated duration ran out")
	}
	w.Process()
	if thrall.IsRegistered() {
		t.Error("thrall still registered after its mutated duration ran out")
	}
	if CurrentThrall(player) != nil {
		t.Error("thrall attribute not cleared at expiry")
	}
}

func TestThrallExpiresAfterMagicLevelTicks(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	player.Skills().SetCurrentLevel(SkillMagic, 5, false)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 4)
	if !thrall.IsRegistered() {
		t.Fatal("thrall expired before 5 ticks")
	}
	w.Process()
	if thrall.IsRegistered() {
		t.Error("thrall still registered after 5 ticks (Magic level 5)")
	}
	if CurrentThrall(player) != nil {
		t.Error("thrall attribute not cleared at expiry")
	}
	// Expiry is a removal, not a death: no respawn clone
	// ever joins.
	processN(w, 40)
	for _, n := range w.NPCs().All() {
		if n.ID == 10880 {
			t.Error("a thrall respawned after expiry")
		}
	}
}

func TestResummonRemovesPreviousThrall(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("first summon failed")
	}
	first := CurrentThrall(player)
	processN(w, 2)
	if !first.IsRegistered() {
		t.Fatal("first thrall not registered")
	}
	zombieSpec := ThrallSpec{NpcID: 10886, PrayerCost: 6, MaxHit: 3, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}
	if !SummonThrall(player, zombieSpec) {
		t.Fatal("second summon failed")
	}
	second := CurrentThrall(player)
	if second == first || second.ID != 10886 {
		t.Fatalf("current thrall = %v, want the new zombie", second)
	}
	if got := player.Skills().CurrentLevel(SkillPrayer); got != 87 {
		t.Errorf("prayer after two summons = %d, want 87", got)
	}
	processN(w, 2)
	if first.IsRegistered() {
		t.Error("previous thrall still registered after resummon")
	}
	if !second.IsRegistered() {
		t.Error("new thrall not registered after resummon")
	}
	count := 0
	for _, n := range w.NPCs().All() {
		if n.ID == 10880 || n.ID == 10886 {
			count++
		}
	}
	if count != 1 {
		t.Errorf("thralls in world = %d, want 1", count)
	}
}

func TestThrallFollowsPlayerWithoutTarget(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 2)
	player.SetLocation(Location{X: 3006, Y: 3000, Z: 0})
	processN(w, 10)
	if gap := footprintGap(thrall.Location(), thrall.Size(), player.Location(), 1); gap > 1 {
		t.Errorf("thrall gap to player = %d, want <= 1 (followed)", gap)
	}
	if thrall.GetFollowing() != &player.Mobile {
		t.Error("thrall stopped following the player")
	}
}

func TestThrallAttacksPlayerTargetEveryFourTicks(t *testing.T) {
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	w := thrallTestWorld(t)
	player, events := thrallTestPlayer(t, w, 3000, 3000)
	target := thrallTestTarget(t, w, 3003, 3000)
	engageThrallTarget(player, target)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	animBefore := thrall.AnimationGeneration()

	// Acting ticks start on the second Process after the
	// summon; the 4th acting tick (Process 5) lands the
	// first hit, the 8th (Process 9) the second.
	processN(w, 4)
	if target.Hitpoints != 100 {
		t.Fatalf("target hp after 4 cycles = %d, want 100 (no early hit)", target.Hitpoints)
	}
	w.Process()
	if target.Hitpoints != 97 {
		t.Fatalf("target hp after first attack tick = %d, want 97 (max hit 3)", target.Hitpoints)
	}
	hit := target.GetCombat().HitQueue().LastAppliedHit()
	if hit == nil || hit.Origin() != HitDamageOriginThrall {
		t.Fatalf("last applied hit origin = %v, want thrall", hit)
	}
	if hit.Source() != &player.Mobile {
		t.Error("thrall hit source is not the player")
	}
	if hit.Mask() != HitMaskRed {
		t.Errorf("thrall hit mask = %v, want RED", hit.Mask())
	}
	if !target.GetCombat().DamageMapContains(&player.Mobile) {
		t.Error("thrall damage not credited to the player (addDamage)")
	}
	if killer := target.GetCombat().GetKiller(false); killer != player {
		t.Errorf("killer = %v, want the player", killer)
	}
	if thrall.AnimationGeneration() <= animBefore {
		t.Error("thrall played no attack animation")
	}
	attacks := thrallEventsNamed(*events, ThrallAttackEventName)
	maxHits := thrallEventsNamed(*events, ThrallMaxHitEventName)
	if len(attacks) != 1 || len(maxHits) != 1 {
		t.Fatalf("attack/max-hit events = %d/%d, want 1/1", len(attacks), len(maxHits))
	}
	if payload := attacks[0].(*ThrallAttackPayload); payload.Thrall != thrall || payload.Target.NPC() != target {
		t.Errorf("attack payload = %+v, want the thrall and target", payload)
	}
	if payload := maxHits[0].(*ThrallMaxHitPayload); payload.MaxHit != 3 {
		t.Errorf("max-hit payload = %d, want 3", payload.MaxHit)
	}
	if thrall.GetInteractingMobile() != &target.Mobile {
		t.Error("thrall is not facing its target through interaction")
	}
	if thrall.GetFacingDirection() != DirEast {
		t.Errorf("thrall facing = %v, want east toward its target", thrall.GetFacingDirection())
	}

	processN(w, 3)
	if target.Hitpoints != 97 {
		t.Fatalf("target hp between attack ticks = %d, want 97", target.Hitpoints)
	}
	w.Process()
	if target.Hitpoints != 94 {
		t.Errorf("target hp after second attack tick = %d, want 94", target.Hitpoints)
	}
}

func TestThrallAttackCancelBlocksHit(t *testing.T) {
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	target := thrallTestTarget(t, w, 3003, 3000)
	engageThrallTarget(player, target)
	cancelled := 0
	player.EmitCustomEvent = func(name string, payload any) {
		if name == ThrallAttackEventName {
			payload.(*ThrallAttackPayload).Cancelled = true
			cancelled++
		}
	}
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	animBefore := thrall.AnimationGeneration()
	processN(w, 9)
	if cancelled == 0 {
		t.Fatal("thrall-attack event never fired")
	}
	if target.Hitpoints != 100 {
		t.Errorf("target hp = %d, want 100 (every hit cancelled)", target.Hitpoints)
	}
	if thrall.AnimationGeneration() <= animBefore {
		t.Error("cancelled attacks played no animation (the thrall still attacks)")
	}
}

func TestThrallMaxHitEventRaisesCap(t *testing.T) {
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	target := thrallTestTarget(t, w, 3003, 3000)
	engageThrallTarget(player, target)
	player.EmitCustomEvent = func(name string, payload any) {
		if name == ThrallMaxHitEventName {
			payload.(*ThrallMaxHitPayload).MaxHit = 10
		}
	}
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	processN(w, 5)
	if target.Hitpoints != 90 {
		t.Errorf("target hp = %d, want 90 (raised max hit 10)", target.Hitpoints)
	}
}

func TestThrallMovementGhostStopsAtRangeZombieClosesIn(t *testing.T) {
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	target := thrallTestTarget(t, w, 3010, 3000)
	engageThrallTarget(player, target)

	if !SummonThrall(player, ghostSpec) {
		t.Fatal("ghost summon failed")
	}
	ghost := CurrentThrall(player)
	// The pursuit destination is the ranged destination 6
	// tiles west of the target.
	processN(w, 2)
	dest, ok := ghost.GetAttribute(thrallPursuitAttribute).(Location)
	if !ok || !dest.Equals(Location{X: 3004, Y: 3000, Z: 0}) {
		t.Errorf("ghost pursuit destination = %v (ok %v), want (3004,3000)", dest, ok)
	}
	processN(w, 10)
	if !ghost.Location().Equals(Location{X: 3004, Y: 3000, Z: 0}) {
		t.Errorf("ghost at %v, want (3004,3000): it stops at attack distance 6", ghost.Location())
	}
	if gap := footprintGap(ghost.Location(), ghost.Size(), target.Location(), 1); gap != 6 {
		t.Errorf("ghost gap to target = %d, want 6", gap)
	}

	zombieSpec := ThrallSpec{NpcID: 10886, PrayerCost: 6, MaxHit: 3, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}
	if !SummonThrall(player, zombieSpec) {
		t.Fatal("zombie summon failed")
	}
	zombie := CurrentThrall(player)
	processN(w, 12)
	if gap := footprintGap(zombie.Location(), zombie.Size(), target.Location(), 1); gap != 1 {
		t.Errorf("zombie gap to target = %d, want 1 (closed to melee)", gap)
	}
	if !zombie.Location().Equals(Location{X: 3009, Y: 3000, Z: 0}) {
		t.Errorf("zombie at %v, want (3009,3000)", zombie.Location())
	}
}

func TestThrallStepsOffOverlappedTarget(t *testing.T) {
	setFixedRandom(t, func(max int) int { return max }, 0.5)
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	target := thrallTestTarget(t, w, 3000, 3000)
	engageThrallTarget(player, target)
	zombieSpec := ThrallSpec{NpcID: 10886, PrayerCost: 6, MaxHit: 3, AttackDistance: 1, RiseAnim: 13685, ImpactGraphic: 1905}
	if !SummonThrall(player, zombieSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 6)
	if OverlapsEntities(combatantFor(&thrall.Mobile), combatantFor(&target.Mobile)) {
		t.Error("thrall still overlaps its target")
	}
	if gap := footprintGap(thrall.Location(), thrall.Size(), target.Location(), 1); gap != 1 {
		t.Errorf("thrall gap after stepping off = %d, want 1", gap)
	}
	processN(w, 4)
	if target.Hitpoints >= 100 {
		t.Error("thrall never hit the target it stepped off")
	}
}

func TestThrallRemovedWhenPlayerUnregisters(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 2)
	if !thrall.IsRegistered() {
		t.Fatal("thrall not registered")
	}
	w.QueueRemovePlayer(player.Index)
	processN(w, 3)
	if player.IsRegistered() {
		t.Fatal("player still registered after removal")
	}
	if thrall.IsRegistered() {
		t.Error("thrall still registered after the player left")
	}
	if CurrentThrall(player) != nil {
		t.Error("thrall attribute not cleared when the player left")
	}
}

func TestRemoveThrallClearsAndRemoves(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 2)
	RemoveThrall(player)
	if CurrentThrall(player) != nil {
		t.Fatal("RemoveThrall left the attribute set")
	}
	processN(w, 2)
	if thrall.IsRegistered() {
		t.Error("thrall still registered after RemoveThrall")
	}
	// Removing again is a no-op.
	RemoveThrall(player)
}

func TestThrallIsNotAttackable(t *testing.T) {
	w := thrallTestWorld(t)
	player, _ := thrallTestPlayer(t, w, 3000, 3000)
	if !SummonThrall(player, ghostSpec) {
		t.Fatal("summon failed")
	}
	thrall := CurrentThrall(player)
	processN(w, 2)
	if ValidTarget(&player.Mobile, &thrall.Mobile) {
		t.Error("owner can validly target the thrall (untargetable must refuse)")
	}
	other, _ := thrallTestPlayer(t, w, 3002, 3000)
	if ValidTarget(&other.Mobile, &thrall.Mobile) {
		t.Error("another player can validly target the thrall")
	}
}
