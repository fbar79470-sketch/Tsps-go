package areas

import (
	"math"
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type mlSession struct {
	*fakeSession
	subOpened [][3]int
	subClosed []int
}

func (s *mlSession) SendSubInterface(uid, group, typ int) {
	s.subOpened = append(s.subOpened, [3]int{uid, group, typ})
}
func (s *mlSession) CloseSubInterface(uid int) { s.subClosed = append(s.subClosed, uid) }

// mlTestCtx builds an isolated context: deterministic rand queue
// (last value repeats), pickaxe answerer, captured emits.
func mlTestCtx(randValues ...float64) (*motherlodeCtx, *[]string) {
	s := testState()
	index := 0
	s.rand = func() float64 {
		if len(randValues) == 0 {
			return 0
		}
		value := randValues[min(index, len(randValues)-1)]
		index++
		return value
	}
	emitted := &[]string{}
	s.emit = func(name string, payload any) {
		*emitted = append(*emitted, name)
		if request, ok := payload.(*mining.BestPickaxeRequest); ok {
			request.Pickaxe = &mining.Pickaxe{ID: 1275, Animation: 624, AttemptIntervalTicks: 3}
		}
	}
	s.objects = newFakeObjects()
	return newMotherlodeCtx(s), emitted
}

func mlPlayer(loc game.Location) (*game.Player, *mlSession) {
	p, sess := newPlayer(loc)
	wrapped := &mlSession{fakeSession: sess}
	p.Session = wrapped
	return p, wrapped
}

func mlEvent(p *game.Player, objectID int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{Player: p, ObjectID: objectID, Location: loc}
}

func TestMotherlodeUpperLevelAndOreRolls(t *testing.T) {
	for _, c := range []struct {
		x, y, z int
		upper   bool
	}{
		{3760, 5675, 0, true}, {3755, 5675, 0, true}, {3755, 5672, 0, false},
		{3737, 5681, 0, true}, {3740, 5681, 0, false}, {3745, 5681, 0, true},
		{3760, 5675, 1, false}, {3748, 5672, 0, false},
	} {
		if got := mlIsUpperLevel(c.x, c.y, c.z); got != c.upper {
			t.Errorf("upper(%d,%d,%d) = %v, want %v", c.x, c.y, c.z, got, c.upper)
		}
	}
	if got := mlSuccessChance(7, 7, 30); math.Abs(got-8.0/256) > 1e-9 {
		t.Errorf("nugget chance = %v, want 8/256 (1/32)", got)
	}
	if got := mlSuccessChance(60, 105, 99); got != 106.0/256 {
		t.Errorf("pay-dirt chance at 99 = %v, want 106/256", got)
	}

	c, _ := mlTestCtx(0)
	if key := c.rollOre(30, 1); key != "nugget" {
		t.Errorf("roll 0 = %q, want nugget", key)
	}
	c, _ = mlTestCtx(0.99)
	if key := c.rollOre(99, 1); key != "coal" {
		t.Errorf("roll .99 = %q, want coal", key)
	}
	c, _ = mlTestCtx(0.1)
	if key := c.rollOre(85, 1); key != "adamantite" {
		t.Errorf("roll .1 at 85 = %q, want adamantite", key)
	}
	// Below runite's level it cannot roll even on 0 after nugget fails.
	c, _ = mlTestCtx(0.05, 0)
	if key := c.rollOre(84, 1); key != "adamantite" {
		t.Errorf("roll at 84 = %q, want adamantite (no runite)", key)
	}
}

func TestMotherlodeStateRoundTrip(t *testing.T) {
	p, _ := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	st := mlPlayerState{
		sack:    map[string]int{"coal": 3, "nugget": 2},
		machine: []string{"gold"}, held: []string{"mithril", "coal"},
		biggerSack: true,
	}
	mlSave(p, st)
	got := mlStateOf(p)
	if got.sackTotal() != 5 || got.capacity() != 189 || got.space() != 189-5-1 {
		t.Fatalf("state = %+v total %d cap %d space %d", got, got.sackTotal(), got.capacity(), got.space())
	}
	if len(got.machine) != 1 || len(got.held) != 2 || !got.biggerSack || got.upperLevel {
		t.Fatalf("round trip = %+v", got)
	}
	// Save/restore shape: numbers come back float64, lists []any.
	p.SetAttribute(mlStateAttribute, map[string]any{
		"sack":       map[string]any{"coal": float64(4)},
		"machine":    []any{"gold", "coal"},
		"held":       []any{},
		"upperLevel": true,
	})
	got = mlStateOf(p)
	if got.sack["coal"] != 4 || len(got.machine) != 2 || !got.upperLevel || got.capacity() != 108 {
		t.Fatalf("restored = %+v", got)
	}
}

func TestMotherlodeVeinMiningAndDepletion(t *testing.T) {
	c, emitted := mlTestCtx(0)
	tile := game.Location{X: 3730, Y: 5650, Z: 0}
	vein := &mlVein{tile: tile, depletedID: 26665, oreID: 26661, typ: 10, depletesAt: -1, respawnsAt: -1}
	c.veins[tile] = vein
	p, sess := mlPlayer(game.Location{X: 3731, Y: 5650, Z: 0})

	// Level gate first.
	p.Skills().SetLevel(game.SkillMining, 29)
	if !c.mineVein(mlEvent(p, 26661, tile)) {
		t.Fatal("vein click not claimed")
	}
	if len(sess.messages) != 1 || sess.messages[0] != "You need a Mining level of 30 to mine this vein." {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Not a vein / unspawned vein falls through.
	if c.mineVein(mlEvent(p, 26665, tile)) {
		t.Fatal("depleted vein claimed")
	}
	if c.mineVein(mlEvent(p, 26661, game.Location{X: 1, Y: 1, Z: 0})) {
		t.Fatal("unspawned vein claimed")
	}

	p.Skills().SetLevel(game.SkillMining, 50)
	xpBefore := p.Skills().Experience(game.SkillMining)
	if !c.mineVein(mlEvent(p, 26661, tile)) {
		t.Fatal("vein click not claimed at 50")
	}
	if sess.messages[len(sess.messages)-1] != "You swing your pick at the rock." {
		t.Fatalf("messages = %v", sess.messages)
	}
	for i := 0; i < 3; i++ {
		c.tick()
	}
	if p.Inventory().GetAmount(mlPayDirt) != 1 {
		t.Fatalf("pay-dirt = %d, want 1", p.Inventory().GetAmount(mlPayDirt))
	}
	if st := mlStateOf(p); len(st.held) != 1 || st.held[0] != "nugget" {
		t.Fatalf("held = %v, want [nugget] (rand 0)", st.held)
	}
	if gained := p.Skills().Experience(game.SkillMining) - xpBefore; gained != 60 {
		t.Fatalf("mining XP gained = %d, want 60", gained)
	}
	// The first roll lands on Mining's fixed 2-tick delay, so
	// the lifespan clock starts a tick earlier than the old
	// pickaxe-paced first roll.
	if vein.depletesAt != c.now+37 {
		t.Fatalf("depletesAt = %d, want %d (lower lifespan min)", vein.depletesAt, c.now+37)
	}
	found := map[string]bool{}
	for _, name := range *emitted {
		found[name] = true
	}
	for _, name := range []string{"mining:best-pickaxe", "minigame:chance", "pets:skilling-roll", "mining:xp-multiplier", "mining:gem-roll"} {
		if !found[name] {
			t.Errorf("event %q not emitted (%v)", name, *emitted)
		}
	}

	// Depletion swaps the loc and stops the miner silently.
	objects := c.objects.(*fakeObjects)
	objects.standing[tile] = mlLoc(26661, tile, 10, 0)
	vein.depletesAt = c.now + 1
	c.tick()
	if vein.respawnsAt != c.now+159 {
		t.Fatalf("respawnsAt = %d, want %d (lower respawn min)", vein.respawnsAt, c.now+159)
	}
	if standing := objects.standing[tile]; standing == nil || standing.ID() != 26665 {
		t.Fatalf("standing = %v, want depleted 26665", standing)
	}
	if len(c.miners) != 0 {
		t.Fatal("miner kept mining a depleted vein")
	}
	// Respawn swaps back.
	vein.respawnsAt = c.now + 1
	c.tick()
	if standing := objects.standing[tile]; standing == nil || standing.ID() != 26661 {
		t.Fatalf("standing after respawn = %v, want live 26661", standing)
	}
}

func TestMotherlodeDepositWashAndSack(t *testing.T) {
	c, _ := mlTestCtx(0)
	p, sess := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	p.Skills().SetLevel(game.SkillMining, 50)

	// Empty sack / nothing to deposit.
	if !c.searchSack(mlEvent(p, mlSack, game.Location{X: 3749, Y: 5669, Z: 0})) {
		t.Fatal("sack click not claimed")
	}
	if sess.messages[len(sess.messages)-1] != "The sack is empty." {
		t.Fatalf("messages = %v", sess.messages)
	}
	if !c.deposit(mlEvent(p, mlHopper, mlLowerHopper)) {
		t.Fatal("hopper click not claimed")
	}
	if sess.messages[len(sess.messages)-1] != "You don't have any pay-dirt to deposit." {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Upper hopper is gated on Percy's unlock.
	p.Inventory().Adds(mlPayDirt, 2)
	mlSave(p, mlPlayerState{sack: map[string]int{}, held: []string{"coal", "gold"}})
	if !c.deposit(mlEvent(p, mlHopper, mlUpperHopper)) {
		t.Fatal("upper hopper click not claimed")
	}
	if p.Inventory().GetAmount(mlPayDirt) != 2 {
		t.Fatal("upper hopper took pay-dirt without the unlock")
	}

	// Deposit both; held ores carry into the machine.
	xpBefore := p.Skills().Experience(game.SkillMining)
	if !c.deposit(mlEvent(p, mlHopper, mlLowerHopper)) {
		t.Fatal("deposit not claimed")
	}
	st := mlStateOf(p)
	if len(st.machine) != 2 || st.machine[0] != "coal" || st.machine[1] != "gold" || len(st.held) != 0 {
		t.Fatalf("after deposit = %+v", st)
	}
	if p.Inventory().GetAmount(mlPayDirt) != 0 {
		t.Fatal("pay-dirt not taken")
	}
	// Still cleaning while the batch floats.
	c.searchSack(mlEvent(p, mlSack, game.Location{X: 3749, Y: 5669, Z: 0}))
	if sess.messages[len(sess.messages)-1] != "Your pay-dirt is still being cleaned." {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Jammed wheels: the batch waits at the channel top.
	c.tickBatches() // appears
	for i := 0; i < 15; i++ {
		c.tickBatches()
	}
	if st := mlStateOf(p); st.sackTotal() != 0 {
		t.Fatalf("washed while both wheels jammed: %+v", st)
	}
	// One wheel turning is enough: 11 tiles to the sack.
	c.repairStrut(c.struts[0])
	for i := 0; i < mlChannelTiles; i++ {
		c.tickBatches()
	}
	st = mlStateOf(p)
	if st.sack["coal"] != 1 || st.sack["gold"] != 1 || len(st.machine) != 0 {
		t.Fatalf("after wash = %+v", st)
	}
	if gained := p.Skills().Experience(game.SkillMining) - xpBefore; gained != 30 {
		t.Fatalf("wash XP = %d, want 15+15", gained)
	}
	if sess.messages[len(sess.messages)-1] != "Some ore is ready to be collected from the sack." {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Collect from the sack.
	if !c.searchSack(mlEvent(p, mlSack, game.Location{X: 3749, Y: 5669, Z: 0})) {
		t.Fatal("sack collect not claimed")
	}
	if p.Inventory().GetAmount(453) != 1 || p.Inventory().GetAmount(444) != 1 {
		t.Fatalf("collected coal %d gold %d", p.Inventory().GetAmount(453), p.Inventory().GetAmount(444))
	}
	if st := mlStateOf(p); st.sackTotal() != 0 {
		t.Fatalf("sack not emptied: %+v", st)
	}
}

func TestMotherlodeSackFullAndNuggetStack(t *testing.T) {
	c, emitted := mlTestCtx(0)
	p, sess := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})

	// Sack-full deposit refusal and partial deposit message.
	mlSave(p, mlPlayerState{sack: map[string]int{"coal": 107}})
	p.Inventory().Adds(mlPayDirt, 3)
	c.deposit(mlEvent(p, mlHopper, mlLowerHopper))
	if sess.messages[len(sess.messages)-1] != "The sack can't hold all of your pay-dirt, so you keep the rest." {
		t.Fatalf("messages = %v", sess.messages)
	}
	if p.Inventory().GetAmount(mlPayDirt) != 2 {
		t.Fatalf("kept pay-dirt = %d, want 2", p.Inventory().GetAmount(mlPayDirt))
	}
	c.deposit(mlEvent(p, mlHopper, mlLowerHopper))
	if sess.messages[len(sess.messages)-1] != "The sack is too full to hold any more pay-dirt. You should collect your ore first." {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Full inventory: nothing collects; nuggets already carried stack.
	p2, sess2 := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	for i := 0; i < 28; i++ {
		p2.Inventory().Adds(1000+i, 1)
	}
	mlSave(p2, mlPlayerState{sack: map[string]int{"nugget": 5, "coal": 2}})
	c.searchSack(mlEvent(p2, mlSack, game.Location{X: 3749, Y: 5669, Z: 0}))
	if sess2.messages[len(sess2.messages)-1] != "Your inventory is too full to hold any more ore." {
		t.Fatalf("messages = %v", sess2.messages)
	}
	if st := mlStateOf(p2); st.sackTotal() != 7 {
		t.Fatalf("sack changed on full inventory: %+v", st)
	}
	p2.Inventory().DeleteNumber(1000, 1)
	p2.Inventory().Adds(mlGoldenNugget, 1)
	for i := 0; p2.Inventory().GetFreeSlots() > 0; i++ {
		p2.Inventory().Adds(2000+i, 1)
	}
	c.searchSack(mlEvent(p2, mlSack, game.Location{X: 3749, Y: 5669, Z: 0}))
	if p2.Inventory().GetAmount(mlGoldenNugget) != 6 {
		t.Fatalf("nuggets = %d, want 1+5 stacked", p2.Inventory().GetAmount(mlGoldenNugget))
	}
	if st := mlStateOf(p2); st.sack["coal"] != 2 || st.sack["nugget"] != 0 {
		t.Fatalf("sack after nugget collect = %+v", st)
	}
	found := false
	for _, name := range *emitted {
		if name == "motherlode:nuggets" {
			found = true
		}
	}
	if !found {
		t.Error("motherlode:nuggets not emitted")
	}
}

func TestMotherlodeStrutRepairAndPercyLines(t *testing.T) {
	c, emitted := mlTestCtx(0)
	p, sess := mlPlayer(game.Location{X: 3742, Y: 5670, Z: 0})
	p.Skills().SetLevel(game.SkillSmithing, 10)
	strut := c.struts[0]

	if c.hammerStrut(mlEvent(p, mlBrokenStrut, game.Location{X: 1, Y: 1, Z: 0})) {
		t.Fatal("non-strut tile claimed")
	}
	if !c.hammerStrut(mlEvent(p, mlBrokenStrut, strut.strut)) {
		t.Fatal("strut click not claimed")
	}
	if sess.messages[len(sess.messages)-1] != "You need a hammer to repair the strut." {
		t.Fatalf("messages = %v", sess.messages)
	}

	p.Inventory().Adds(mlHammer, 1)
	xpBefore := p.Skills().Experience(game.SkillSmithing)
	if !c.hammerStrut(mlEvent(p, mlBrokenStrut, strut.strut)) {
		t.Fatal("strut click not claimed with hammer")
	}
	c.tickMachine() // rand 0: repair succeeds first tick
	if strut.broken {
		t.Fatal("strut still broken after successful repair roll")
	}
	if strut.breaksAt != c.now+194 {
		t.Fatalf("breaksAt = %d, want %d (2 rounds of 97)", strut.breaksAt, c.now+194)
	}
	if gained := p.Skills().Experience(game.SkillSmithing) - xpBefore; gained != 15 {
		t.Fatalf("smithing XP = %d, want 10*1.5", gained)
	}
	found := false
	for _, name := range *emitted {
		if name == "motherlode:strut-repaired" {
			found = true
		}
	}
	if !found {
		t.Error("motherlode:strut-repaired not emitted (Falador diary)")
	}
	if got := mlRepairChance(p); math.Abs(got-(0.12+0.15*9.0/98)) > 1e-9 {
		t.Errorf("repair chance at 10 = %v", got)
	}

	// Percy lines: every 6 ticks, by how many wheels are jammed.
	c.now = 6
	if lines := c.percyLines(); len(lines) != 3 || lines[0] != mlPercyOneBroken[0] {
		t.Fatalf("one-broken lines = %v", lines)
	}
	c.breakStrut(strut)
	if lines := c.percyLines(); len(lines) != 3 || lines[0] != mlPercyBothBroken[0] {
		t.Fatalf("both-broken lines = %v", lines)
	}
	c.now = 7
	if lines := c.percyLines(); lines != nil {
		t.Fatalf("lines off-cycle = %v", lines)
	}

	// ::mlmstrut breaks a working strut, then reports both broken.
	c.repairStrut(c.struts[1])
	if !c.forceBreak(&game.CommandEvent{Player: p}) || !c.struts[1].broken {
		t.Fatal("forceBreak did not break the working strut")
	}
	c.forceBreak(&game.CommandEvent{Player: p})
	if sess.messages[len(sess.messages)-1] != "Both struts are already broken." {
		t.Fatalf("messages = %v", sess.messages)
	}
}

func TestMotherlodeRockfall(t *testing.T) {
	c, _ := mlTestCtx(0)
	tile := game.Location{X: 3750, Y: 5650, Z: 0}
	object := mlLoc(26679, tile, 10, 0)
	objects := c.objects.(*fakeObjects)
	objects.standing[tile] = object
	p, _ := mlPlayer(tile)
	p.Skills().SetLevel(game.SkillMining, 50)
	c.state.players = func() []*game.Player { return []*game.Player{p} }

	event := mlEvent(p, 26679, tile)
	event.Object = object
	if !c.mineRockfall(event) {
		t.Fatal("rockfall click not claimed")
	}
	if c.mineRockfall(mlEvent(p, 26661, tile)) {
		t.Fatal("non-rockfall claimed")
	}
	xpBefore := p.Skills().Experience(game.SkillMining)
	c.tick()
	if len(c.cleared) != 0 {
		t.Fatal("rockfall cleared before 2 ticks")
	}
	c.tick()
	if len(c.cleared) != 1 || objects.standing[tile] != nil {
		t.Fatalf("cleared = %d standing = %v", len(c.cleared), objects.standing[tile])
	}
	if gained := p.Skills().Experience(game.SkillMining) - xpBefore; gained != 10 {
		t.Fatalf("rockfall XP = %d, want 10", gained)
	}
	if c.cleared[0].collapsesAt != c.now+78 {
		t.Fatalf("collapsesAt = %d, want %d", c.cleared[0].collapsesAt, c.now+78)
	}
	// Collapse, then land on the player: pushed to a free neighbour.
	c.cleared[0].collapsesAt = c.now + 1
	c.tick()
	if len(c.cleared) != 1 || c.cleared[0].landsAt != c.now+1 {
		t.Fatalf("after collapse cleared = %+v", c.cleared)
	}
	c.tick()
	if len(c.cleared) != 0 {
		t.Fatal("rockfall did not land")
	}
	if standing := objects.standing[tile]; standing == nil || standing.ID() != 26679 {
		t.Fatalf("standing after land = %v", standing)
	}
	if p.Location() != (game.Location{X: 3750, Y: 5651, Z: 0}) {
		t.Fatalf("player pushed to %v, want north neighbour", p.Location())
	}
}

func TestMotherlodeCratesLadderAndHUD(t *testing.T) {
	c, _ := mlTestCtx(0)
	p, sess := mlPlayer(game.Location{X: 3752, Y: 5673, Z: 0})

	hammerCrate := game.Location{X: 3752, Y: 5674, Z: 0}
	if !c.searchCrate(mlEvent(p, 0, hammerCrate)) {
		t.Fatal("crate click not claimed")
	}
	if p.Inventory().GetAmount(mlHammer) != 1 {
		t.Fatal("hammer not found in crate")
	}
	c.searchCrate(mlEvent(p, 0, hammerCrate))
	if sess.messages[len(sess.messages)-1] != "You search the crate but find nothing." {
		t.Fatalf("messages = %v", sess.messages)
	}
	pickaxeCrate := game.Location{X: 3758, Y: 5671, Z: 0}
	c.searchCrate(mlEvent(p, 0, pickaxeCrate))
	if p.Inventory().GetAmount(mlBronzePickaxe) != 1 {
		t.Fatal("bronze pickaxe not found in crate")
	}
	if c.searchCrate(mlEvent(p, 0, game.Location{X: 3750, Y: 5670, Z: 0})) {
		t.Fatal("non-crate tile claimed")
	}

	// Ladder gate, then climb up and down (no task manager: the
	// delayed move runs at once in tests).
	ladderFoot := game.Location{X: 3755, Y: 5673, Z: 0}
	if !c.climb(mlEvent(p, mlLadderBottom, ladderFoot)) {
		t.Fatal("ladder click not claimed")
	}
	if sess.messages[len(sess.messages)-1] != "You need to pay Prospector Percy to access the upper level of the mine." {
		t.Fatalf("messages = %v", sess.messages)
	}
	if p.Location().Y == 5675 {
		t.Fatal("climbed without paying Percy")
	}
	mlSave(p, mlPlayerState{sack: map[string]int{"coal": 3}, upperLevel: true, biggerSack: true})
	if !c.climb(mlEvent(p, mlLadderBottom, ladderFoot)) {
		t.Fatal("ladder click not claimed after unlock")
	}
	if p.Location() != (game.Location{X: 3755, Y: 5675, Z: 0}) {
		t.Fatalf("climbed to %v", p.Location())
	}
	if !c.climb(mlEvent(p, mlLadderTop, game.Location{X: 3755, Y: 5676, Z: 0})) {
		t.Fatal("ladder-top click not claimed")
	}
	if p.Location() != (game.Location{X: 3755, Y: 5672, Z: 0}) {
		t.Fatalf("climbed down to %v", p.Location())
	}
	if c.climb(mlEvent(p, 19043, ladderFoot)) {
		t.Fatal("generic ladder claimed")
	}

	// HUD enter/leave with varbit sync.
	sess.varbits = nil
	c.enterMine(&plugins.ZoneEvent{Player: p})
	wantVarbits := [][2]int{{mlVarbitSack, 3}, {mlVarbitBiggerSack, 1}, {mlVarbitUpperLevel, 0}}
	if len(sess.varbits) != len(wantVarbits) {
		t.Fatalf("varbits = %v, want %v", sess.varbits, wantVarbits)
	}
	for i, want := range wantVarbits {
		if sess.varbits[i] != want {
			t.Fatalf("varbits = %v, want %v", sess.varbits, wantVarbits)
		}
	}
	if len(sess.subOpened) != 1 || sess.subOpened[0] != [3]int{mlOverlayHUDUID, mlHUD, 1} {
		t.Fatalf("HUD opened = %v", sess.subOpened)
	}
	c.leaveMine(&plugins.ZoneEvent{Player: p})
	if len(sess.subClosed) != 1 || sess.subClosed[0] != mlOverlayHUDUID {
		t.Fatalf("HUD closed = %v", sess.subClosed)
	}
}

func TestMotherlodePercyUnlocks(t *testing.T) {
	c, _ := mlTestCtx(0)
	p, _ := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	p.Skills().SetLevel(game.SkillMining, 57)
	p.Inventory().Adds(mlGoldenNugget, 100)

	condition := func(text string) *bool {
		return c.percyCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: mlPercyNPC},
			Text:               text,
		})
	}
	if answer := condition("If the player has none of the three upgrades unlocked:"); answer == nil || !*answer {
		t.Fatal("none-unlocked condition wrong")
	}
	if answer := condition("If the player has 100 nuggets and is at least level 54 Mining:"); answer == nil || !*answer {
		t.Fatal("100-nuggets condition wrong at 57 Mining")
	}
	if answer := condition("If the player does not have 100 nuggets:"); answer == nil || *answer {
		t.Fatal("does-not-have-100 condition wrong")
	}
	if answer := condition("If the player is not at least level 57 Mining:"); answer == nil || *answer {
		t.Fatal("not-57 condition wrong")
	}
	if answer := c.percyCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 1234},
		Text:               "If the player has none of the three upgrades unlocked:",
	}); answer != nil {
		t.Fatal("condition answered for another NPC")
	}
	if answer := condition("If the player is happy:"); answer != nil {
		t.Fatal("unknown condition answered")
	}

	// The pay step buys; replaying it does not charge again.
	pay := func(step string) {
		c.percyPays(&game.NpcDialogueActionEvent{
			Player: p, NPCID: mlPercyNPC, StepID: step, Kind: "message",
		})
	}
	pay("oc01u6")
	if !mlStateOf(p).upperLevel || mlNuggets(p) != 0 {
		t.Fatalf("after upper-level purchase state = %+v nuggets %d", mlStateOf(p), mlNuggets(p))
	}
	p.Inventory().Adds(mlGoldenNugget, 100)
	pay("oc01u6")
	if mlNuggets(p) != 100 {
		t.Fatal("replayed pay step charged again")
	}
	if answer := condition("If the player has 100 nuggets and is at least level 54 Mining:"); answer == nil || *answer {
		t.Fatal("owned upper level still answers has-100 true")
	}
	if answer := condition("If the player has only the upper level unlocked:"); answer == nil || !*answer {
		t.Fatal("only-upper condition wrong")
	}

	// Bigger sack (200) and upper hopper (50).
	p.Inventory().Adds(mlGoldenNugget, 100)
	pay("percyBiggerSack")
	if !mlStateOf(p).biggerSack || mlNuggets(p) != 0 || mlStateOf(p).capacity() != 189 {
		t.Fatalf("after bigger-sack purchase = %+v nuggets %d", mlStateOf(p), mlNuggets(p))
	}
	pay("gj_wc0") // cannot afford
	if mlStateOf(p).upperHopper {
		t.Fatal("upper hopper bought without nuggets")
	}
	p.Inventory().Adds(mlGoldenNugget, 50)
	pay("gj_wc0")
	if !mlStateOf(p).upperHopper || mlNuggets(p) != 0 {
		t.Fatalf("after upper-hopper purchase = %+v nuggets %d", mlStateOf(p), mlNuggets(p))
	}
	if answer := condition("If the player has the upper level, bigger sack, and super hopper unlocked:"); answer == nil || !*answer {
		t.Fatal("all-unlocked condition wrong")
	}
	// Non-message steps and other NPCs never buy.
	p2, _ := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	p2.Inventory().Adds(mlGoldenNugget, 100)
	c.percyPays(&game.NpcDialogueActionEvent{Player: p2, NPCID: mlPercyNPC, StepID: "oc01u6", Kind: ""})
	c.percyPays(&game.NpcDialogueActionEvent{Player: p2, NPCID: 1234, StepID: "oc01u6", Kind: "message"})
	if mlStateOf(p2).upperLevel || mlNuggets(p2) != 100 {
		t.Fatal("non-message/other-NPC step bought the unlock")
	}
}

func TestMotherlodeSpawnStartAndRoute(t *testing.T) {
	c, _ := mlTestCtx(0)
	objects := c.objects.(*fakeObjects)
	lower := game.Location{X: 3730, Y: 5650, Z: 0}
	upper := game.Location{X: 3760, Y: 5675, Z: 0}
	objects.standing[lower] = mlLoc(26665, lower, 10, 1)
	objects.standing[upper] = mlLoc(26668, upper, 10, 3)
	c.spawnAllVeins()
	if len(c.veins) != 2 {
		t.Fatalf("veins spawned = %d, want 2", len(c.veins))
	}
	if objects.standing[lower].ID() != 26661 || objects.standing[upper].ID() != 26664 {
		t.Fatalf("live veins = %d/%d", objects.standing[lower].ID(), objects.standing[upper].ID())
	}
	if c.veins[lower].upper || !c.veins[upper].upper {
		t.Fatal("vein upper flags wrong")
	}
	if c.veins[upper].face != 3 {
		t.Fatal("vein face not carried from depleted loc")
	}

	c.startMachine()
	for _, strut := range c.struts {
		if strut.broken {
			t.Fatal("strut broken after machine start")
		}
	}
	if !c.waterShown || !c.isFlowing() {
		t.Fatal("water not flowing after start")
	}
	// Both wheels jam: water hides on the next machine tick.
	c.breakStrut(c.struts[0])
	c.breakStrut(c.struts[1])
	c.tickMachine()
	if c.waterShown {
		t.Fatal("water shown with both wheels jammed")
	}

	// Upper-hopper routing goes to the railing tile.
	route := &plugins.ObjectRouteEvent{
		ObjectID: mlHopper, Object: mlLoc(mlHopper, mlUpperHopper, 10, 0),
	}
	c.routeToHopper(route)
	if route.Destination == nil || *route.Destination != mlUpperHopperApproach {
		t.Fatalf("route destination = %v", route.Destination)
	}
	route = &plugins.ObjectRouteEvent{
		ObjectID: mlHopper, Object: mlLoc(mlHopper, mlLowerHopper, 10, 0),
	}
	c.routeToHopper(route)
	if route.Destination != nil {
		t.Fatal("lower hopper route overridden")
	}

	// Login resume queues machine pay-dirt once; forget clears it.
	p, _ := mlPlayer(game.Location{X: 3748, Y: 5670, Z: 0})
	mlSave(p, mlPlayerState{sack: map[string]int{}, machine: []string{"coal", "coal"}})
	c.resumeMachine(p)
	c.resumeMachine(p)
	if len(c.batches[p]) != 1 || len(c.batches[p][0].ores) != 2 {
		t.Fatalf("resumed batches = %+v", c.batches[p])
	}
	c.forgetMachine(p)
	if len(c.batches[p]) != 0 {
		t.Fatal("batches kept after forget")
	}
}
