// Barracuda Trials tests: the ranks from the cache, the
// start gates, the run timer and rank thresholds, the
// hazards' damage, the supplies' XP, the mechanics and the
// scoreboard's persistence.
package sailing

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// trialRegionSource adapts the seed cache's maps to the
// template-region seam (the cmd/server adapter's shape), so
// the trials' map locs read in tests as they do live.
type trialRegionSource struct{ maps *cache.CacheMaps }

func (s *trialRegionSource) RegionIDs() []int { return s.maps.GetRegionIDs() }

func (s *trialRegionSource) RegionData(regionID int) (terrain, objects []byte, ok bool) {
	data, ok := s.maps.GetRegion(regionID)
	if !ok {
		return nil, nil, false
	}
	return data.TerrainData, data.ObjectData, true
}

// trialTestClock is a test world with a controllable clock
// and the players seam the trial ticks read.
type trialTestClock struct {
	s       *shared
	core    *game.Sailing
	clock   int64
	players []*game.Player
}

func newTrialTestWorld(t *testing.T) *trialTestClock {
	t.Helper()
	s, core, _ := newSailingTestWorld(t)
	world := &trialTestClock{s: s, core: core, clock: 1000}
	oldCycle, oldPlayers := s.cycleFunc, s.playersFunc
	s.cycleFunc = func() int64 { return world.clock }
	s.playersFunc = func() []*game.Player { return world.players }
	t.Cleanup(func() { s.cycleFunc, s.playersFunc = oldCycle, oldPlayers })
	// The map locs (crates, rapids, portals) read template
	// regions; install the seed cache's, as the server does.
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	keys, err := cache.LoadKeys(filepath.Join(seedCachePath, "keys.json"))
	if err != nil {
		t.Fatalf("LoadKeys: %v", err)
	}
	maps, err := cache.NewCacheMapsFromStore(store, keys)
	if err != nil {
		t.Fatalf("NewCacheMapsFromStore: %v", err)
	}
	game.SetTemplateRegionSource(&trialRegionSource{maps: maps}, true)
	t.Cleanup(func() { game.SetTemplateRegionSource(nil, false) })
	// The loc cache may hold an earlier test's empty read.
	s.trialState.locCache = map[string][]trialMapLoc{}
	return world
}

// advance moves the clock on and processes the tasks.
func (w *trialTestClock) advance(ticks int) {
	for i := 0; i < ticks; i++ {
		w.clock++
		w.s.tasks.Process(w.clock)
	}
}

func (w *trialTestClock) player(t *testing.T, name string, level int) (*game.Player, *fakeSession) {
	t.Helper()
	p, session := portTestPlayer(t, w.s, name, level)
	w.players = append(w.players, p)
	return p, session
}

// aboard gives the player a boat of the type and boards it.
func (w *trialTestClock) aboard(t *testing.T, p *game.Player, boatType string) *game.Boat {
	t.Helper()
	if _, ok := w.core.GiveBoat(p, boatType, "the_pandemonium", w.s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := w.core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := w.s.trialOwnBoat(p)
	if boat == nil {
		t.Fatal("no boat aboard after boarding")
	}
	return boat
}

// place puts the boat's centre on a tile, standing still.
func trialPlaceBoatAt(boat *game.Boat, x, y int) {
	boat.FineX = x*128 + 64
	boat.FineY = y*128 + 64
	boat.PrevFineX = boat.FineX
	boat.PrevFineY = boat.FineY
}

func trialHasMessage(session *fakeSession, part string) bool {
	for _, message := range session.messages {
		if strings.Contains(message, part) {
			return true
		}
	}
	return false
}

func TestTrialRanksFromCache(t *testing.T) {
	w := newTrialTestWorld(t)
	for _, key := range []string{"tempor_tantrum", "jubbly_jive", "gwenith_glide"} {
		trial := w.s.trialByKey(key)
		if trial == nil {
			t.Fatalf("trial %s missing", key)
		}
		ranks := w.s.trialRanksOf(trial)
		if len(ranks) != 4 {
			t.Fatalf("%s: %d ranks, want 4", key, len(ranks))
		}
		if ranks[1].name != "Swordfish" || ranks[2].name != "Shark" || ranks[3].name != "Marlin" {
			t.Fatalf("%s: rank names = %q %q %q", key, ranks[1].name, ranks[2].name, ranks[3].name)
		}
		for rank := 1; rank <= 3; rank++ {
			r := ranks[rank]
			if r.limitTicks <= 0 || r.objectives <= 0 || r.supplies <= 0 || r.xp <= 0 {
				t.Fatalf("%s rank %d = %+v, want positive limit/objectives/supplies/xp", key, rank, r)
			}
			if r.reward <= 0 {
				t.Fatalf("%s rank %d reward = %d, want an item", key, rank, r.reward)
			}
		}
		// Higher ranks ask for more, so their limits grow
		// with their objectives (the Tempor Tantrum's
		// Swordfish allows 180 ticks, its Marlin 450).
		if ranks[3].objectives <= ranks[1].objectives {
			t.Fatalf("%s: Marlin objectives %d not over Swordfish %d", key, ranks[3].objectives, ranks[1].objectives)
		}
		if ranks[3].xp <= ranks[1].xp {
			t.Fatalf("%s: Marlin xp %v not over Swordfish %v", key, ranks[3].xp, ranks[1].xp)
		}
	}
}

func TestTrialFormatTicksAndGrouping(t *testing.T) {
	cases := map[int]string{0: "0:00.00", 1: "0:00.60", 448: "4:28.80", 6000: "60:00.00"}
	for ticks, want := range cases {
		if got := trialFormatTicks(ticks); got != want {
			t.Fatalf("trialFormatTicks(%d) = %q, want %q", ticks, got, want)
		}
	}
	if got := trialGroupCount(1234567); got != "1,234,567" {
		t.Fatalf("trialGroupCount = %q", got)
	}
	if got := trialGroupFloat(1500); got != "1,500" {
		t.Fatalf("trialGroupFloat = %q", got)
	}
	if got := trialNumberWord(4); got != "four" {
		t.Fatalf("trialNumberWord = %q", got)
	}
}

func TestTrialProgressRoundTrip(t *testing.T) {
	w := newTrialTestWorld(t)
	p, _ := w.player(t, "progressor", 30)
	trial := w.s.trialByKey("tempor_tantrum")
	w.s.trialUpdateProgress(p, trial, func(saved *trialProgress) {
		saved.intro = true
		saved.count = 7
		saved.firsts = [3]bool{true, false, false}
		saved.pbs = [3]int{448, 0, 0}
		saved.previous = 2
		saved.extra = map[string]any{"whirlpool": true}
	})
	got := w.s.trialProgressOf(p, trial)
	if !got.intro || got.count != 7 || got.previous != 2 || got.pbs[0] != 448 || !trialBool(got.extra["whirlpool"]) {
		t.Fatalf("progress = %+v", got)
	}
	if !w.s.trialRankBeaten(p, trial, 1) || w.s.trialRankBeaten(p, trial, 2) {
		t.Fatal("rankBeaten wrong after progress write")
	}
	// A save/load round trip turns the numbers into
	// float64s; the read must survive it.
	raw, err := json.Marshal(p.GetAttribute(trialProgressAttribute))
	if err != nil {
		t.Fatal(err)
	}
	var loaded map[string]any
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	p.SetAttribute(trialProgressAttribute, loaded)
	got = w.s.trialProgressOf(p, trial)
	if got.count != 7 || got.pbs[0] != 448 || !got.firsts[0] {
		t.Fatalf("progress after JSON round trip = %+v", got)
	}
}

func TestTrialRefusalGate(t *testing.T) {
	w := newTrialTestWorld(t)
	tempor := w.s.trialByKey("tempor_tantrum")
	gwenith := w.s.trialByKey("gwenith_glide")

	// The Sailing level gate.
	low, _ := w.player(t, "lowlevel", 1)
	if got := w.s.trialRefusal(low, tempor); !strings.Contains(got, "Sailing level of 30") {
		t.Fatalf("level refusal = %q", got)
	}
	// The Regicide gate fails closed (no quest system).
	high, _ := w.player(t, "highlevel", 99)
	if got := w.s.trialRefusal(high, gwenith); !strings.Contains(got, "Regicide") {
		t.Fatalf("quest refusal = %q", got)
	}
	// Ashore with the level, no boat refusal yet.
	if got := w.s.trialRefusal(high, tempor); got != "" {
		t.Fatalf("ashore refusal = %q, want none", got)
	}
	// A raft is not a skiff.
	rafter, _ := w.player(t, "rafter", 99)
	w.aboard(t, rafter, "raft")
	if got := w.s.trialRefusal(rafter, tempor); got != "Only a skiff may take part in the Barracuda Trials." {
		t.Fatalf("skiff refusal = %q", got)
	}
	// A skiff's resistances decide the rest.
	skiffer, _ := w.player(t, "skiffer", 99)
	w.aboard(t, skiffer, "skiff")
	stats := w.s.tables.boatStats(w.s.trialActiveBoat(skiffer))
	want := ""
	if stats.StormResistance < tempor.Requires.StormResistance {
		want = "Your boat's sails aren't strong enough to withstand the storm."
	} else if stats.RapidResistance < tempor.Requires.RapidResistance {
		want = "Your boat's helm isn't strong enough for the rapids here."
	}
	if got := w.s.trialRefusal(skiffer, tempor); got != want {
		t.Fatalf("resistance refusal = %q, want %q (stats %+v)", got, want, stats)
	}
}

func TestTrialTimerStartsOnMove(t *testing.T) {
	w := newTrialTestWorld(t)
	p, _ := w.player(t, "timer", 99)
	boat := w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("tempor_tantrum")
	run := w.s.trialFreshRun(trial, 1)
	run.started = true
	w.s.trialState.runs[p] = run

	boat.MoveMode = game.BoatMoveModeStopped
	w.s.trialStartTimer(p, run, boat)
	if run.timing {
		t.Fatal("timer started while stopped")
	}
	boat.MoveMode = game.BoatMoveModeFull
	w.s.trialStartTimer(p, run, boat)
	if !run.timing || run.timerStart != w.s.trialClock() {
		t.Fatalf("timing = %v start = %d clock = %d", run.timing, run.timerStart, w.s.trialClock())
	}
}

func TestTrialCompleteThresholds(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "finisher", 99)
	w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("tempor_tantrum")
	rankData := w.s.trialRanksOf(trial)[1]

	// Inside the limit: the rank is achieved, first time,
	// with the bonus XP and the reward.
	run := w.s.trialFreshRun(trial, 1)
	run.started = true
	w.s.trialState.runs[p] = run
	xpBefore := p.Skills().Experience(game.SkillSailing)
	w.s.trialComplete(p, run, rankData.limitTicks)
	saved := w.s.trialProgressOf(p, trial)
	if !saved.firsts[0] || saved.pbs[0] != rankData.limitTicks || saved.count != 1 {
		t.Fatalf("saved after achieved run = %+v", saved)
	}
	if !trialHasMessage(session, "achieved the") || !trialHasMessage(session, "new personal best") {
		t.Fatalf("messages = %v", session.messages)
	}
	wantXP := int(math.Floor(rankData.xp + rankData.bonusXP + 1e-6))
	if got := p.Skills().Experience(game.SkillSailing) - xpBefore; got != wantXP {
		t.Fatalf("xp gained = %d, want %d (xp %v + bonus %v)", got, wantXP, rankData.xp, rankData.bonusXP)
	}
	if !p.Inventory().ContainsNumber(rankData.reward) {
		t.Fatal("first-time reward not in inventory")
	}

	// Over the limit: completed, but the rank is not
	// achieved and the best stands.
	run2 := w.s.trialFreshRun(trial, 1)
	run2.started = true
	w.s.trialState.runs[p] = run2
	session.messages = nil
	w.s.trialComplete(p, run2, rankData.limitTicks+100)
	saved = w.s.trialProgressOf(p, trial)
	if saved.count != 2 || saved.pbs[0] != rankData.limitTicks {
		t.Fatalf("saved after slow run = %+v", saved)
	}
	if trialHasMessage(session, "achieved the") {
		t.Fatalf("slow run claimed the rank: %v", session.messages)
	}
	if !trialHasMessage(session, "You have completed the") {
		t.Fatalf("messages = %v", session.messages)
	}

	// Unranked never achieves, however fast.
	run0 := w.s.trialFreshRun(trial, 0)
	run0.started = true
	w.s.trialState.runs[p] = run0
	session.messages = nil
	w.s.trialComplete(p, run0, 1)
	if trialHasMessage(session, "achieved the") {
		t.Fatalf("unranked run claimed a rank: %v", session.messages)
	}
}

func TestTrialOutOfBounds(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "strayer", 99)
	boat := w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("tempor_tantrum")
	run := w.s.trialFreshRun(trial, 1)
	run.started, run.timing = true, true
	w.s.trialState.runs[p] = run
	trialPlaceBoatAt(boat, 1000, 1000)

	for i := 0; i < trialOutOfBoundsMax; i++ {
		w.s.trialCheckBounds(p, run, boat)
	}
	warnings := 0
	for _, message := range session.messages {
		if strings.Contains(message, "out of bounds") {
			warnings++
		}
	}
	if warnings != 1 {
		t.Fatalf("out-of-bounds warnings = %d, want 1 (%v)", warnings, session.messages)
	}
	w.advance(3)
	if w.s.trialState.runs[p] != nil {
		t.Fatal("run survived out of bounds")
	}
	if !trialHasMessage(session, "progress in the Tempor Tantrum has been lost") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestTrialCollectableXPAndCoupon(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "collector", 99)
	boat := w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("tempor_tantrum")
	crates := w.s.trialCrateTiles(trial)
	valid := -1
	for k, crate := range crates {
		if crate[0] >= 0 {
			valid = k
			break
		}
	}
	if valid < 0 {
		t.Fatalf("no crate tiles from the map (%d crates)", len(crates))
	}
	run := w.s.trialFreshRun(trial, 1)
	run.started, run.timing = true, true
	run.remaining = map[int]bool{valid: true}
	w.s.trialState.runs[p] = run
	trialPlaceBoatAt(boat, crates[valid][0], crates[valid][1])

	oldRand := mathRandFloat64
	mathRandFloat64 = func() float64 { return 0 }
	defer func() { mathRandFloat64 = oldRand }()

	xpBefore := p.Skills().Experience(game.SkillSailing)
	w.s.trialCollectSupplies(p, run, boat)
	if len(run.remaining) != 0 || run.crates != 1 {
		t.Fatalf("remaining = %v crates = %d", run.remaining, run.crates)
	}
	if got := p.Skills().Experience(game.SkillSailing) - xpBefore; got != trial.CrateXP {
		t.Fatalf("crate xp = %d, want %d", got, trial.CrateXP)
	}
	if id := w.s.trialVarbit(trialObjectiveVarbit(valid)); id >= 0 && session.varbits[id] != 0 {
		t.Fatalf("objective varbit = %d, want 0", session.varbits[id])
	}
	if trial.Coupon.Item > 0 && !p.Inventory().ContainsNumber(trial.Coupon.Item) {
		t.Fatal("coupon not granted on a forced roll")
	}
	if !trialHasMessage(session, "You find something inside the crate") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestTrialHazardDamage(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "hazard", 99)
	boat := w.aboard(t, p, "skiff")
	owned := w.s.trialActiveBoat(p)
	maxHP := float64(w.s.tables.boatStats(owned).Hitpoints)

	// Lightning: 3-5 damage and the slow, which lifts
	// after its ticks.
	w.s.trialCloudHit(p, boat)
	if owned.Hitpoints > maxHP-3 || owned.Hitpoints < maxHP-5 {
		t.Fatalf("hp after strike = %v, want %v-3..5", owned.Hitpoints, maxHP)
	}
	if boat.SpeedBonuses["lightning"] != trialStrikeSlow {
		t.Fatalf("lightning bonus = %d", boat.SpeedBonuses["lightning"])
	}
	if !trialHasMessage(session, "lightning strike reduces the speed") {
		t.Fatalf("messages = %v", session.messages)
	}
	for i := 0; i < trialStrikeSlowFor; i++ {
		w.s.trialTickClouds()
	}
	if _, slowed := boat.SpeedBonuses["lightning"]; slowed {
		t.Fatal("lightning slow never lifted")
	}

	// Rapids on the Tempor course.
	tempor := w.s.trialByKey("tempor_tantrum")
	rapids := w.s.trialRapidsOf(tempor)
	if len(rapids) == 0 {
		t.Fatal("no rapids locs on the Tempor course")
	}
	rapid := rapids[0]
	for _, loc := range rapids {
		if trialRapids[loc.id].tier > trialRapids[rapid.id].tier {
			rapid = loc
		}
	}
	tier := trialRapids[rapid.id].tier
	hpBefore := owned.Hitpoints
	trialPlaceBoatAt(boat, rapid.x, rapid.y)
	w.s.trialTickHazards()
	state := w.s.trialHazardStateOf(boat)
	if w.s.trialRapidResistance(p) < tier {
		if owned.Hitpoints != hpBefore-trialWeakHelmDamage {
			t.Fatalf("hp after weak-helm rapids = %v, want %v", owned.Hitpoints, hpBefore-trialWeakHelmDamage)
		}
		if state.stacks != 0 {
			t.Fatalf("stacks = %d, want 0 after a weak helm", state.stacks)
		}
		if !trialHasMessage(session, "helm was not strong enough") {
			t.Fatalf("messages = %v", session.messages)
		}
	} else {
		if state.stacks <= 0 || boat.SpeedBonuses["rapids"] != trialRapidStep*state.stacks {
			t.Fatalf("stacks = %d bonus = %d", state.stacks, boat.SpeedBonuses["rapids"])
		}
	}

	// A fetid pool on the Jubbly course caps the speed.
	jubbly := w.s.trialByKey("jubbly_jive")
	pools := w.s.trialPoolsOf(jubbly)
	if len(pools) == 0 {
		t.Fatal("no fetid pools on the Jubbly course")
	}
	trialPlaceBoatAt(boat, pools[0].x, pools[0].y)
	w.s.trialTickHazards()
	if boat.SpeedLimits["fetid"] != trialPoolSpeed {
		t.Fatalf("fetid limit = %d, want %d", boat.SpeedLimits["fetid"], trialPoolSpeed)
	}
	if !trialHasMessage(session, "fetid pools significantly reduce") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestTrialSelectionGate(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "selector", 99)
	boat := w.aboard(t, p, "skiff")
	helm := p.GetIndex()
	boat.HelmPlayerID = &helm
	trial := w.s.trialByKey("tempor_tantrum")

	w.s.trialOpenSelection(p, trial)
	click := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: trialSelectionGroup, HasGroupID: true,
		ChildID: trialSelectionClick, HasChildID: true, Slot: 2, HasSlot: true,
	}
	w.s.trialSelectionClick(click)
	if !trialHasMessage(session, "You need to achieve the Swordfish rank") {
		t.Fatalf("messages = %v", session.messages)
	}
	if w.s.trialState.runs[p] != nil {
		t.Fatal("run started past the rank gate")
	}

	w.s.trialUpdateProgress(p, trial, func(saved *trialProgress) { saved.firsts[0] = true })
	w.s.trialSelectionClick(click)
	run := w.s.trialState.runs[p]
	if run == nil || run.rank != 2 {
		t.Fatalf("run after beating Swordfish = %+v", run)
	}
}

func TestTrialTemporRum(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "rumrunner", 99)
	w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("tempor_tantrum")
	run := w.s.trialFreshRun(trial, 0)
	temporMechanic.start(w.s, p, run)
	w.s.trialState.runs[p] = run

	w.s.trialDeliverRum(p, run)
	if !trialHasMessage(session, "You don't have any rum to deliver") {
		t.Fatalf("messages = %v", session.messages)
	}
	w.s.trialCollectRum(p, run)
	if !run.tempor.holding || run.tempor.collected != 1 {
		t.Fatalf("rum state = %+v", run.tempor)
	}
	w.s.trialCollectRum(p, run)
	if !trialHasMessage(session, "You already have some rum") {
		t.Fatalf("messages = %v", session.messages)
	}
	w.s.trialDeliverRum(p, run)
	if run.tempor.holding || run.tempor.delivered != 1 {
		t.Fatalf("rum state = %+v", run.tempor)
	}
	if !trialHasMessage(session, "You deliver the rum shipment") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestTrialJubblyThrowAndLure(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "jubbly", 99)
	w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("jubbly_jive")
	run := w.s.trialFreshRun(trial, 0)
	jubblyMechanic.start(w.s, p, run)
	w.s.trialState.runs[p] = run
	jubbly := run.jubbly

	// A throw with no toads is refused; with toads the
	// pillar fills after the landing ticks.
	w.s.trialThrowToad(p, run, 0)
	if !trialHasMessage(session, "You don't have any balloon toads") {
		t.Fatalf("messages = %v", session.messages)
	}
	jubbly.toads = 2
	w.s.trialThrowToad(p, run, 0)
	if jubbly.toads != 1 || !jubbly.pending[0] {
		t.Fatalf("toads = %d pending = %v", jubbly.toads, jubbly.pending)
	}
	w.advance(trialLandTicks)
	w.s.trialJubblyRunTimers(jubbly)
	if jubbly.pillars[0] != 2 {
		t.Fatalf("pillar 0 = %d, want 2 (toad waiting)", jubbly.pillars[0])
	}

	// The hop to the last outcrop lures a jubbly.
	jubbly.at = trialLurePillar - 1
	jubbly.since = w.s.trialClock() - trialMinStay
	jubbly.pillars[trialLurePillar] = 2
	jubbly.landed[trialLurePillar] = w.s.trialClock() - trialToadWait
	w.s.trialJubblyHop(p, run)
	if jubbly.lured != 1 || jubbly.pillars[trialLurePillar] != 3 {
		t.Fatalf("lured = %d pillar 7 = %d", jubbly.lured, jubbly.pillars[trialLurePillar])
	}
	if !trialHasMessage(session, "successfully lure a jubbly") {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestTrialGwenithImbue(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "glider", 99)
	boat := w.aboard(t, p, "skiff")
	trial := w.s.trialByKey("gwenith_glide")
	run := w.s.trialFreshRun(trial, 3)
	gwenithMechanic.start(w.s, p, run)
	w.s.trialState.runs[p] = run

	clans := trialClansOf(run)
	if len(clans) == 0 {
		t.Fatal("Marlin needs no clans")
	}
	for _, clan := range clans {
		if id := w.s.trialVarbit(trialCrystalVarbit(clan)); id >= 0 && session.varbits[id] != 1 {
			t.Fatalf("crystal %s deactivated varbit = %d, want 1 at start", clan, session.varbits[id])
		}
	}
	// Through the Ithell return portal: the crystal imbues.
	portal := gwenithPortal{back: &trialReturnPortals[0]}
	w.s.trialEnterPortal(p, boat, portal)
	if !run.gwenith.imbued["ithell"] {
		t.Fatalf("imbued = %v", run.gwenith.imbued)
	}
	if !trialHasMessage(session, "You imbue the Crystal of Ithell") {
		t.Fatalf("messages = %v", session.messages)
	}
	if id := w.s.trialVarbit(trialCrystalVarbit("ithell")); id >= 0 && session.varbits[id] != 0 {
		t.Fatalf("ithell varbit = %d, want 0 after imbue", session.varbits[id])
	}
	// The portal index builds from the map.
	if portals := w.s.trialGwenithPortals(); len(portals) == 0 {
		t.Fatal("no portals indexed from the map")
	}
}

// TestTrialScoreboardTestIsolation pins the Phase 69 B4
// fix: a completion recorded in a test world writes the
// temp scoreboard file, never the tracked fixture at the
// production default path (whose relative form resolves
// into the package dir under go test).
func TestTrialScoreboardTestIsolation(t *testing.T) {
	w := newTrialTestWorld(t)
	if w.s.trialState.scoreFile == trialScoreboardFile {
		t.Fatalf("scoreFile = %q, want a temp file", w.s.trialState.scoreFile)
	}
	before, err := os.ReadFile(trialScoreboardFile)
	if err != nil {
		t.Skipf("tracked fixture absent (%v)", err)
	}
	p, _ := w.player(t, "isolated", 99)
	trial := w.s.trialByKey("tempor_tantrum")
	w.s.trialScoreboardRecord(map[string]any{"player": p, "trial": trial, "rank": 2, "ticks": 300, "achieved": true})
	after, err := os.ReadFile(trialScoreboardFile)
	if err != nil {
		t.Fatalf("fixture read after record: %v", err)
	}
	if string(before) != string(after) {
		t.Fatal("tracked scoreboard fixture changed during the test")
	}
	if _, err := os.Stat(w.s.trialState.scoreFile); err != nil {
		t.Fatalf("temp scoreboard file: %v", err)
	}
}

func TestTrialScoreboardPersistence(t *testing.T) {
	w := newTrialTestWorld(t)
	p, session := w.player(t, "scorer", 99)
	trial := w.s.trialByKey("tempor_tantrum")
	file := filepath.Join(t.TempDir(), "saves", "barracuda-trials.json")
	w.s.trialState.scoreFile = file
	w.s.trialState.scoreSaved = nil

	w.s.trialScoreboardRecord(map[string]any{"player": p, "trial": trial, "rank": 2, "ticks": 300, "achieved": true})
	w.s.trialScoreboardRecord(map[string]any{"player": p, "trial": trial, "rank": 2, "ticks": 250, "achieved": true})
	w.s.trialScoreboardRecord(map[string]any{"player": p, "trial": trial, "rank": 1, "ticks": 100, "achieved": false})
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("scoreboard file: %v", err)
	}
	// Reload from disk: only achieved completions counted,
	// the best kept.
	w.s.trialState.scoreSaved = nil
	entry := w.s.trialScoreRecordOf(trial)
	if entry.Completions != 2 || entry.Ranks[1] != 2 || entry.Best[1] != 250 || entry.Ranks[0] != 0 {
		t.Fatalf("record = %+v", entry)
	}

	w.s.trialScoreboardShow(p, trial)
	if p.GetInterfaceId() != trialScoreboardGroup {
		t.Fatalf("interface = %d, want the scoreboard", p.GetInterfaceId())
	}
	found := false
	for _, sub := range session.subs {
		if sub.group == trialScoreboardGroup {
			found = true
		}
	}
	if !found {
		t.Fatalf("subs = %v, want the scoreboard sub", session.subs)
	}
}

func TestTrialMasterConditions(t *testing.T) {
	w := newTrialTestWorld(t)
	p, _ := w.player(t, "talker", 40)
	boat := w.aboard(t, p, "skiff")
	helm := p.GetIndex()
	boat.HelmPlayerID = &helm
	tempor := w.s.trialByKey("tempor_tantrum")

	answer := func(text string) *bool {
		return w.s.trialAnswerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: tempor.Master.NPC},
			Text:               text,
		})
	}
	if got := answer("If the player is below 30 Sailing:"); got == nil || *got {
		t.Fatalf("below 30 at 40 = %v", got)
	}
	if got := answer("If the player has 30+ Sailing:"); got == nil || !*got {
		t.Fatalf("30+ at 40 = %v", got)
	}
	if got := answer("If the player is manning the helm:"); got == nil || !*got {
		t.Fatalf("manning = %v", got)
	}
	if got := answer("If the player does not have any rewards to reclaim:"); got == nil || !*got {
		t.Fatalf("no rewards = %v", got)
	}
	if got := answer("Something unrelated:"); got != nil {
		t.Fatalf("unrelated condition answered %v", got)
	}
	// A lost reward flips the reclaim answer.
	reward := w.s.trialRanksOf(tempor)[1].reward
	w.s.trialUpdateProgress(p, tempor, func(saved *trialProgress) { saved.firsts[0] = true })
	if got := answer("If the player does not have any rewards to reclaim:"); got == nil || *got {
		t.Fatalf("no rewards with a lost reward = %v", got)
	}
	p.Inventory().AddItem(game.NewItem(reward, 1))
	if got := answer("If the player does not have any rewards to reclaim:"); got == nil || !*got {
		t.Fatalf("no rewards holding the reward = %v", got)
	}
}
