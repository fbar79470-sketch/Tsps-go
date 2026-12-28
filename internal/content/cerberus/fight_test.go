package cerberus

import (
	"testing"

	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
)

// specialsOver runs the attack count and returns the
// 1-based attack numbers of each special kind.
func specialsOver(t *testing.T, hitpoints, attacks int) map[special][]int {
	t.Helper()
	h := newHarness()
	npc := h.placeCerberus(hitpoints)
	f := h.state.beginFight(h.west(), npc)
	got := map[special][]int{}
	for n := 1; n <= attacks; n++ {
		if kind := f.nextSpecial(); kind != specialNone {
			got[kind] = append(got[kind], n)
		}
		f.counted()
	}
	return got
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestFullHealthTripleOnly(t *testing.T) {
	got := specialsOver(t, 600, 30)
	if !equalInts(got[specialTriple], []int{1, 11, 21}) {
		t.Errorf("triple at %v, want [1 11 21]", got[specialTriple])
	}
	if len(got[specialSouls]) != 0 || len(got[specialLava]) != 0 {
		t.Errorf("souls %v lava %v at full health, want none", got[specialSouls], got[specialLava])
	}
}

func TestBelow200SoulsAndLava(t *testing.T) {
	got := specialsOver(t, 150, 35)
	// Wiki table: 1 COMBO, 5 LAVA, 7 GHOSTS, 10 LAVA,
	// 11 COMBO, 14 GHOSTS, 15 LAVA, 20 LAVA, 21 COMBO...
	if !equalInts(got[specialTriple], []int{1, 11, 21, 31}) {
		t.Errorf("triple at %v, want [1 11 21 31]", got[specialTriple])
	}
	if !equalInts(got[specialSouls], []int{7, 14, 28, 35}) {
		t.Errorf("souls at %v, want [7 14 28 35]", got[specialSouls])
	}
	if !equalInts(got[specialLava], []int{5, 10, 15, 20, 25, 30}) {
		t.Errorf("lava at %v, want [5 10 15 20 25 30]", got[specialLava])
	}
}

func TestSoulsOnlyBetween200And400AndSkip(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	f := h.state.beginFight(h.west(), npc)
	f.attacks = 4
	if got := f.nextSpecial(); got != specialNone {
		t.Errorf("attack 5 at 300hp = %v, want ordinary", got)
	}
	f.attacks = 6
	if got := f.nextSpecial(); got != specialSouls {
		t.Errorf("attack 7 at 300hp = %v, want souls", got)
	}
	h.state.rand = func() float64 { return 0.05 }
	if got := f.nextSpecial(); got != specialNone {
		t.Errorf("skipped souls = %v, want ordinary (10%% skip)", got)
	}
	// Exactly 400/200 are not below the thresholds.
	npc.SetHitpoints(400)
	h.state.rand = func() float64 { return 0.5 }
	if got := f.nextSpecial(); got != specialNone {
		t.Errorf("attack 7 at 400hp = %v, want ordinary", got)
	}
	npc.SetHitpoints(200)
	f.attacks = 4
	if got := f.nextSpecial(); got != specialNone {
		t.Errorf("attack 5 at 200hp = %v, want ordinary", got)
	}
}

func TestHitDelaysAndOrdinaryStyle(t *testing.T) {
	if hitDelay(styleMagic, 1) != 1 || hitDelay(styleMagic, 5) != 3 {
		t.Error("magic hit delays wrong")
	}
	if hitDelay(styleRanged, 3) != 2 || hitDelay(styleMelee, 0) != 0 {
		t.Error("ranged/melee hit delays wrong")
	}
	h := newHarness()
	for i := 0; i < 20; i++ {
		h.state.rand = func() float64 { return float64(i) / 20 }
		if got := h.state.ordinaryStyle(false); got == styleMelee {
			t.Fatalf("ordinaryStyle(false) at %d = melee", i)
		}
	}
	h.state.rand = func() float64 { return 0.99 }
	if got := h.state.ordinaryStyle(true); got != styleMelee {
		t.Errorf("ordinaryStyle(true) high roll = %v, want melee", got)
	}
}

func TestBesideHer(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600) // 5x5 at (1238,1250)
	cases := []struct {
		at   game.Location
		want bool
	}{
		{loc(1240, 1249), true},  // south edge
		{loc(1243, 1252), true},  // east edge
		{loc(1237, 1249), false}, // diagonal off the corner
		{loc(1240, 1252), false}, // under her
		{loc(1240, 1247), false}, // two tiles south
	}
	for _, c := range cases {
		if got := besideHer(c.at, npc); got != c.want {
			t.Errorf("besideHer(%v) = %v, want %v", c.at, got, c.want)
		}
	}
}

func TestSoulHitDamageAndDrain(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	f := h.state.beginFight(h.west(), npc)
	player, _ := testPlayer("a", loc(1240, 1244))
	soulNPC := game.NewNPC(h.state.tables.SoulMagic, loc(1240, 1256))
	soulNPC.GetCombat()
	s := &soul{npc: soulNPC, kind: styleMagic, target: player}

	f.soulHit(s)
	if got := queuedDamage(player); got != 30 {
		t.Fatalf("unprotected soul damage = %d, want 30", got)
	}
	// Praying when it lands, too late, does not help: the
	// prayed flag was captured as the soul attacked.
	if !game.ActivatePrayer(player, game.PrayerProtectFromMagic) {
		t.Fatal("prayer did not activate")
	}
	f.soulHit(s)
	if got := queuedDamage(player); got != 60 {
		t.Fatalf("late-prayer soul damage total = %d, want 60", got)
	}
	s.prayed = true
	before := player.Skills().CurrentLevel(game.SkillPrayer)
	f.soulHit(s)
	if drained := before - player.Skills().CurrentLevel(game.SkillPrayer); drained != 30 {
		t.Fatalf("prayed drain = %d, want 30", drained)
	}
	player.Equipment().Set(game.ShieldSlot, game.NewItem(12821, 1)) // spectral
	before = player.Skills().CurrentLevel(game.SkillPrayer)
	f.soulHit(s)
	if drained := before - player.Skills().CurrentLevel(game.SkillPrayer); drained != 15 {
		t.Fatalf("spectral drain = %d, want 15", drained)
	}
	if got := queuedDamage(player); got != 60 {
		t.Fatalf("damage after prayed hits = %d, want still 60", got)
	}
}

func TestWardAndElysianSoul(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	f := h.state.beginFight(h.west(), npc)
	soulNPC := game.NewNPC(h.state.tables.SoulMelee, loc(1240, 1256))
	soulNPC.GetCombat()

	warded, _ := testPlayer("w", loc(1240, 1244))
	// Ward of Arceuus live: its until-cycle stamp ahead of
	// the combat cycle (0 in tests).
	warded.SetAttribute(game.ArceuusWardUntilAttribute, float64(1<<40))
	s := &soul{npc: soulNPC, kind: styleMagic, target: warded, prayed: true}
	before := warded.Skills().CurrentLevel(game.SkillPrayer)
	f.soulHit(s)
	if drained := before - warded.Skills().CurrentLevel(game.SkillPrayer); drained != 20 {
		t.Fatalf("ward drain = %d, want 20", drained)
	}
	warded.Equipment().Set(game.ShieldSlot, game.NewItem(12821, 1))
	before = warded.Skills().CurrentLevel(game.SkillPrayer)
	f.soulHit(s)
	if drained := before - warded.Skills().CurrentLevel(game.SkillPrayer); drained != 10 {
		t.Fatalf("ward+spectral drain = %d, want 10", drained)
	}

	elysian, _ := testPlayer("e", loc(1240, 1244))
	elysian.Equipment().Set(game.ShieldSlot, game.NewItem(game.ElysianSpiritShieldID, 1))
	s = &soul{npc: soulNPC, kind: styleMelee, target: elysian}
	h.state.rand = func() float64 { return 0 }
	f.soulHit(s)
	if got := queuedDamage(elysian); got != 22 {
		t.Fatalf("elysian soul damage = %d, want 22", got)
	}
	h.state.rand = func() float64 { return 0.99 }
	f.soulHit(s)
	if got := queuedDamage(elysian); got != 52 {
		t.Fatalf("elysian-miss total = %d, want 52 (22+30)", got)
	}
}

func TestSoulsSummonOrderAndStop(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	f := h.state.beginFight(h.west(), npc)
	player, _ := testPlayer("a", loc(1240, 1244))
	f.summonSouls(player)
	if len(f.souls) != 3 {
		t.Fatalf("souls = %d, want 3", len(f.souls))
	}
	kinds := map[style]bool{}
	for i, s := range f.souls {
		if s.npc.Location().X != 1239+i {
			t.Errorf("soul %d at x=%d, want %d (west to east)", i, s.npc.Location().X, 1239+i)
		}
		if s.attackAt-f.tickCount != 4+2*i {
			t.Errorf("soul %d attacks in %d ticks, want %d", i, s.attackAt-f.tickCount, 4+2*i)
		}
		kinds[s.kind] = true
		if !game.HasCombatFlag(&s.npc.Mobile, game.CombatFlagNoRetaliate) {
			t.Errorf("soul %d can retaliate", i)
		}
	}
	if len(kinds) != 3 {
		t.Errorf("soul kinds = %v, want one of each", kinds)
	}
	f.stop()
	if len(h.removed) != 3 || len(f.souls) != 0 {
		t.Fatalf("after stop removed=%d souls=%d, want 3/0", len(h.removed), len(f.souls))
	}
	if h.state.fightOf(npc) != nil {
		t.Error("fight still attached after stop")
	}
}

func TestDepartingTargetLosesSouls(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	arena := h.west()
	f := h.state.beginFight(arena, npc)
	arena.fight = f
	target, _ := testPlayer("t", loc(1240, 1244))
	remaining, _ := testPlayer("r", loc(1241, 1244))
	arena.area.Enter(target)
	arena.area.Enter(remaining)
	f.target = target
	f.summonSouls(target)
	// One soul has launched; departure cancels its impact
	// as well as future launches.
	f.tickCount = f.souls[0].attackAt
	f.tickSouls()
	game.MovePlayerTo(target, loc(3222, 3218))
	f.forget(target)
	for i := 0; i < 15; i++ {
		f.tick([]*game.Player{remaining})
	}
	if got := queuedDamage(target); got != 0 {
		t.Fatalf("departed target took %d soul damage, want 0", got)
	}
	if len(h.removed) != 3 || len(f.souls) != 0 {
		t.Fatalf("removed=%d souls=%d, want 3/0", len(h.removed), len(f.souls))
	}
	if f.target != remaining {
		t.Error("fight did not retarget the remaining player")
	}
	f.stop()
}

func TestSoulsRejectOutOfArenaTarget(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(300)
	f := h.state.beginFight(h.west(), npc)
	target, _ := testPlayer("t", loc(1240, 1244))
	f.summonSouls(target)
	game.MovePlayerTo(target, loc(3222, 3218))
	for i := 0; i < 15; i++ {
		f.tickCount++
		f.tickSouls()
	}
	if got := queuedDamage(target); got != 0 {
		t.Fatalf("out-of-arena target took %d, want 0", got)
	}
	if len(f.souls) != 0 || len(h.removed) != 3 {
		t.Fatalf("souls=%d removed=%d, want 0/3", len(f.souls), len(h.removed))
	}
}

func TestDyingClearsPoolsAndWaitingSouls(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(150)
	arena := h.west()
	f := h.state.beginFight(arena, npc)
	arena.fight = f
	player, _ := testPlayer("a", loc(1240, 1244))
	arena.area.Enter(player)
	f.spewLava(player)
	f.summonSouls(player)
	npc.SetHitpoints(0)
	f.tick([]*game.Player{player})
	if len(f.pools) != 0 {
		t.Fatalf("pools = %d after death tick, want 0", len(f.pools))
	}
	if len(h.removed) != 3 {
		t.Fatalf("removed %d waiting souls, want 3", len(h.removed))
	}
	if got := queuedDamage(player); got != 0 {
		t.Fatalf("player took %d, want 0", got)
	}
}

// varyingRand cycles through [0,1) so randomInt offsets
// differ per call (a constant rand makes every lava pool
// land on the target tile and dedupe to one).
func varyingRand() func() float64 {
	i := 0
	return func() float64 {
		i++
		return float64(i%10) / 10
	}
}

func TestLavaPools(t *testing.T) {
	h := newHarness()
	h.state.rand = varyingRand()
	npc := h.placeCerberus(150)
	arena := h.west()
	f := h.state.beginFight(arena, npc)
	arena.fight = f
	on, onFS := testPlayer("on", loc(1240, 1244))
	off, _ := testPlayer("off", loc(1250, 1230))
	arena.area.Enter(on)
	arena.area.Enter(off)
	f.spewLava(on)
	if len(f.pools) != 3 {
		t.Fatalf("pools = %d, want 3", len(f.pools))
	}
	if f.pools[0].tile != loc(1240, 1244) {
		t.Fatalf("first pool at %v, want under the target", f.pools[0].tile)
	}
	var ticks []int
	previous := 0
	for i := 0; i < 14; i++ {
		f.tickCount++
		f.tickPools([]*game.Player{on, off})
		if now := queuedDamage(on); now != previous {
			ticks = append(ticks, now-previous)
			previous = now
		}
	}
	want := []int{10, 15, 15, 15, 15, 15}
	if !equalInts(ticks, want) {
		t.Fatalf("lava ticks = %v, want %v", ticks, want)
	}
	if got := queuedDamage(off); got != 0 {
		t.Fatalf("off-pool player took %d, want 0", got)
	}
	if len(f.pools) != 0 {
		t.Fatalf("pools = %d after expiry, want 0", len(f.pools))
	}
	if len(onFS.graphics) == 0 {
		t.Error("no lava pool graphic sent to arena players")
	}
}

func TestLavaTickDamageProtection(t *testing.T) {
	player, _ := testPlayer("a", loc(1240, 1244))
	if got := lavaTickDamageFor(player); got != 15 {
		t.Fatalf("plain = %d, want 15", got)
	}
	player.Equipment().Set(game.ShieldSlot, game.NewItem(1540, 1)) // anti-dragon shield
	if got := lavaTickDamageFor(player); got != 12 {
		t.Fatalf("shielded = %d, want 12", got)
	}
	player.Equipment().Set(game.ShieldSlot, game.NewItem(-1, 0))
	dragonfire.SetProtection(player, dragonfire.TierAntifire, 360, "antifire potion")
	if got := lavaTickDamageFor(player); got != 15 {
		t.Fatalf("antifire alone = %d, want 15", got)
	}
	if !game.ActivatePrayer(player, game.PrayerProtectFromMagic) {
		t.Fatal("prayer did not activate")
	}
	if got := lavaTickDamageFor(player); got != 12 {
		t.Fatalf("antifire+magic prayer = %d, want 12", got)
	}
	dragonfire.SetProtection(player, dragonfire.TierSuperAntifire, 360, "super antifire potion")
	if got := lavaTickDamageFor(player); got != 11 {
		t.Fatalf("super antifire = %d, want 11", got)
	}
}

func TestCombatMethodOrdinaryAndSpecials(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	arena := h.west()
	f := h.state.beginFight(arena, npc)
	arena.fight = f
	player, _ := testPlayer("a", loc(1240, 1244))
	method := &cerberusMethod{state: h.state}
	if method.AttackSpeed(&npc.Mobile) != 6 || method.AttackDistance(&npc.Mobile) != 10 {
		t.Fatal("attack speed/distance wrong")
	}

	// Attack 1 is the triple: magic planned now, ranged
	// and melee follow-ups scheduled 2 and 4 ticks out.
	method.Start(&npc.Mobile, &player.Mobile)
	hits := method.Hits(&npc.Mobile, &player.Mobile)
	if len(hits) != 1 || method.Type() != game.CombatTypeMagic {
		t.Fatalf("triple opener hits=%d type=%v, want 1 magic", len(hits), method.Type())
	}
	if hits[0].TotalDamage() > maxHit {
		t.Fatalf("triple magic total = %d, want capped at %d", hits[0].TotalDamage(), maxHit)
	}
	if len(h.laters) != 2 || h.laters[0].ticks != 2 || h.laters[1].ticks != 4 {
		t.Fatalf("triple follow-ups = %+v, want 2 and 4 ticks", h.laters)
	}
	if f.attacks != 1 {
		t.Fatalf("attacks counted = %d, want 1", f.attacks)
	}

	// Ordinary attack at range: magic or ranged, never melee.
	h.state.rand = func() float64 { return 0 }
	method.Start(&npc.Mobile, &player.Mobile)
	hits = method.Hits(&npc.Mobile, &player.Mobile)
	if len(hits) != 1 || method.Type() != game.CombatTypeMagic {
		t.Fatalf("ordinary hits=%d type=%v, want 1 magic", len(hits), method.Type())
	}
	if hits[0].Delay() != hitDelay(styleMagic, distanceToFootprint(player.Location(), npc)) {
		t.Fatalf("magic delay = %d", hits[0].Delay())
	}

	// Souls special: howl, no planned hit, souls summoned.
	h.state.rand = func() float64 { return 0.5 }
	npc.SetHitpoints(300)
	f.attacks = 6
	method.Start(&npc.Mobile, &player.Mobile)
	if hits := method.Hits(&npc.Mobile, &player.Mobile); hits == nil || len(hits) != 0 {
		t.Fatalf("souls hits = %v, want empty non-nil", hits)
	}
	if len(f.souls) != 3 {
		t.Fatalf("souls = %d, want 3", len(f.souls))
	}
	if text, _, ok := npc.LastForceChat(); !ok || text != soulsChat {
		t.Fatalf("force chat = %q/%v, want %q", text, ok, soulsChat)
	}

	// Lava special below 200.
	h.state.rand = varyingRand()
	npc.SetHitpoints(150)
	f.attacks = 9 // attack 10: lava (triple is 11)
	method.Start(&npc.Mobile, &player.Mobile)
	if len(f.pools) != 3 {
		t.Fatalf("pools = %d, want 3", len(f.pools))
	}
	if text, _, _ := npc.LastForceChat(); text != lavaChat {
		t.Fatalf("force chat = %q, want %q", text, lavaChat)
	}
	f.stop()
}

func TestTripleFollowUpsRespectArena(t *testing.T) {
	h := newHarness()
	npc := h.placeCerberus(600)
	arena := h.west()
	f := h.state.beginFight(arena, npc)
	arena.fight = f
	player, _ := testPlayer("a", loc(1240, 1244))
	method := &cerberusMethod{state: h.state}
	method.Start(&npc.Mobile, &player.Mobile) // triple
	if len(h.laters) != 2 {
		t.Fatalf("laters = %d, want 2", len(h.laters))
	}
	// Target leaves before the follow-ups: neither lands.
	game.MovePlayerTo(player, loc(3222, 3218))
	for _, later := range h.laters {
		later.action()
	}
	if player.GetCombat().HitQueue().HasPendingHitFrom(&npc.Mobile) {
		t.Fatal("a triple follow-up queued after the target left")
	}
	f.stop()

	// Inside the arena both follow-ups queue.
	h2 := newHarness()
	npc2 := h2.placeCerberus(600)
	f2 := h2.state.beginFight(h2.west(), npc2)
	h2.west().fight = f2
	player2, _ := testPlayer("b", loc(1240, 1244))
	method2 := &cerberusMethod{state: h2.state}
	method2.Start(&npc2.Mobile, &player2.Mobile)
	for _, later := range h2.laters {
		later.action()
	}
	if !player2.GetCombat().HitQueue().HasPendingHitFrom(&npc2.Mobile) {
		t.Fatal("triple follow-ups did not queue inside the arena")
	}
	f2.stop()
}
