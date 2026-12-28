package barrows

import (
	"math/rand/v2"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

func testState(seed uint64) *state {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b9))
	s := newState()
	s.randInt = func(min, max int) int { return min + rng.IntN(max-min+1) }
	return s
}

func TestLayoutInvariants(t *testing.T) {
	s := testState(1)
	for i := 0; i < 200; i++ {
		r := s.freshRun(0)
		if len(r.openDoors) != 8 {
			t.Fatalf("openDoors = %d, want 8 (7 spanning + puzzle)", len(r.openDoors))
		}
		seen := map[int]bool{}
		for _, d := range r.openDoors {
			if seen[d] {
				t.Fatalf("duplicate door %d", d)
			}
			seen[d] = true
		}
		if !seen[r.puzzleDoor] {
			t.Fatal("puzzle door not open")
		}
		centre := false
		for _, link := range doorLinks {
			if link[0] == r.puzzleDoor && (link[1] == 4 || link[2] == 4) {
				centre = true
			}
		}
		if !centre {
			t.Fatal("puzzle door does not lead to centre")
		}
		// All eight outer rooms connected through open outer doors.
		connected := map[int]bool{0: true}
		for changed := true; changed; {
			changed = false
			for _, link := range doorLinks {
				if !seen[link[0]] || link[1] == 4 || link[2] == 4 {
					continue
				}
				if connected[link[1]] != connected[link[2]] {
					connected[link[1]], connected[link[2]] = true, true
					changed = true
				}
			}
		}
		if len(connected) != 8 {
			t.Fatalf("connected rooms = %d, want 8", len(connected))
		}
		corner := false
		for _, c := range corners {
			if r.exitRoom == c {
				corner = true
			}
		}
		if !corner {
			t.Fatalf("exitRoom %d not a corner", r.exitRoom)
		}
	}
}

func TestRunEncodeDecodeRoundTrip(t *testing.T) {
	s := testState(2)
	r := s.freshRun(7)
	r.killed = []int{0, 3}
	r.points, r.looted = 500, true
	// Simulate a JSON reload: numbers as float64, lists []any.
	encoded := r.encode()
	encoded["points"] = float64(500)
	encoded["killed"] = []any{float64(0), float64(3)}
	decoded := decodeRun(encoded)
	if decoded == nil || decoded.chests != 7 || decoded.points != 500 ||
		len(decoded.killed) != 2 || !decoded.looted || len(decoded.openDoors) != 8 {
		t.Fatalf("decoded = %+v", decoded)
	}
	if decodeRun(nil) != nil || decodeRun(map[string]any{"tunnel": 9}) != nil {
		t.Fatal("invalid run should decode nil")
	}
}

func TestRewardRollBoundsAndTable(t *testing.T) {
	s := testState(3)
	if got := s.rollRewards(&run{}, false); got != nil {
		t.Fatalf("zero potential rewards = %v, want nil", got)
	}
	valid := map[int]bool{995: true, 558: true, 562: true, 560: true, 565: true,
		4740: true, 987: true, 985: true, 1149: true, 12073: true}
	for _, id := range rewardEquipment {
		valid[id] = true
	}
	for i := 0; i < 500; i++ {
		r := &run{killed: []int{0, 1, 2, 3, 4, 5}, points: 1000}
		rewards := s.rollRewards(r, true)
		equipment := 0
		for _, item := range rewards {
			if !valid[item.ID()] {
				t.Fatalf("unexpected reward %d", item.ID())
			}
			if item.Amount() <= 0 {
				t.Fatalf("reward %d amount %d", item.ID(), item.Amount())
			}
			for _, id := range rewardEquipment {
				if item.ID() == id {
					equipment++
					if item.Amount() != 1 {
						t.Fatal("equipment reward stacked")
					}
				}
			}
		}
		if equipment > 7 {
			t.Fatalf("equipment pieces = %d, want <= 7 rolls", equipment)
		}
	}
	// Diary bonus: rune amounts scale by floor(1.5x). Force the
	// same seed both ways and compare rune totals.
	runeTotal := func(bonus bool) int {
		st := testState(42)
		total := 0
		for i := 0; i < 100; i++ {
			for _, item := range st.rollRewards(&run{killed: []int{0}, points: 880}, bonus) {
				if item.ID() == 558 || item.ID() == 562 || item.ID() == 560 || item.ID() == 565 {
					total += item.Amount()
				}
			}
		}
		return total
	}
	if runeTotal(true) <= runeTotal(false) {
		t.Fatal("diary rune bonus did not increase rune total")
	}
}

func TestDurabilityStagesAndRepairCost(t *testing.T) {
	for remaining, want := range map[int]int{1000: 0, 751: 0, 750: 1, 501: 1, 500: 2, 251: 2, 250: 3, 1: 3, 0: 4} {
		if stageFor(remaining) != want {
			t.Fatalf("stageFor(%d) = %d, want %d", remaining, stageFor(remaining), want)
		}
	}
	item := game.NewItem(4708, 1) // Ahrim's hood, helm cost 60/pt
	if got, _ := durability(item); got != 1000 {
		t.Fatalf("pristine durability = %d", got)
	}
	if !setDurability(&item, 749) {
		t.Fatal("setDurability failed")
	}
	if item.ID() != 4857 { // 4856+0*6+1
		t.Fatalf("stage id = %d, want 4857", item.ID())
	}
	if got, _ := durability(item); got != 749 {
		t.Fatalf("durability = %d, want 749", got)
	}
	if cost := repairCost(item); cost != 251*60 {
		t.Fatalf("repair cost = %d, want %d", cost, 251*60)
	}
	weapon := game.NewItem(4718, 1) // Dharok's greataxe, 100/pt
	setDurability(&weapon, 0)
	if !isBroken(weapon.ID()) || repairCost(weapon) != 1000*100 {
		t.Fatalf("broken weapon id=%d cost=%d", weapon.ID(), repairCost(weapon))
	}
	if isBarrowsItem(4856 + 5) { // noted broken
		t.Fatal("noted broken counted as barrows item")
	}
	if base, ok := baseItemID(weapon.ID()); !ok || base != 4718 {
		t.Fatalf("base = %d %v", base, ok)
	}
}

type fakeSender struct {
	varbits   map[int]int
	subs      [][3]int
	closed    []int
	scripts   []int
	objects   int
	removals  int
	sounds    []int
	jingle    int
	shake     bool
	reset     bool
	packets   int
	inventory []protocol.ItemSlot
}

func newFakeSender() *fakeSender { return &fakeSender{varbits: map[int]int{}} }
func (f *fakeSender) SendVarbit(id, value int) {
	f.varbits[id] = value
}
func (f *fakeSender) SendSubInterface(uid, group, typ int) {
	f.subs = append(f.subs, [3]int{uid, group, typ})
}
func (f *fakeSender) CloseInterface(group int) { f.closed = append(f.closed, group) }
func (f *fakeSender) SendInterfaceRemoval()    {}
func (f *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {}
func (f *fakeSender) SendInventory(id, capacity int, slots []protocol.ItemSlot) {
	f.inventory = slots
}
func (f *fakeSender) SendObject(id, x, y, z, typ, face int)       { f.objects++ }
func (f *fakeSender) SendObjectRemoval(x, y, z, typ, face int)    { f.removals++ }
func (f *fakeSender) SendSoundEffect(id, loop, delay, volume int) { f.sounds = append(f.sounds, id) }
func (f *fakeSender) SendJingle(id, delay int)                    { f.jingle = id }
func (f *fakeSender) SendCameraShake(a, b, c, d int)              { f.shake = true }
func (f *fakeSender) SendCameraReset()                            { f.reset = true }
func (f *fakeSender) SendPacket(packet []byte)                    { f.packets++ }

func testPlayer(loc game.Location) (*game.Player, *fakeSender) {
	p := game.NewPlayer("tester", loc)
	snd := newFakeSender()
	p.Session = snd
	p.Skills().SetLevel(game.SkillHitpoints, 99)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 99)
	p.Skills().SetLevel(game.SkillPrayer, 70)
	p.Skills().SetCurrentLevels(game.SkillPrayer, 70)
	return p, snd
}

func fabricatedMap() *TunnelMap {
	m := &TunnelMap{}
	for i := 0; i < 64; i++ {
		m.Doors = append(m.Doors, TunnelObject{
			ID: 20679, X: 3530 + i%8, Y: 9680 + i/8, Type: 0, Face: 0,
			Varbit: 469 + i%16,
		})
	}
	for i, room := range corners {
		loc := roomLocation(room)
		m.Ladders = append(m.Ladders, TunnelObject{
			ID: ladderObjectID, X: loc.X, Y: loc.Y, Type: 10, Varbit: ladderVarbit})
		_ = i
	}
	chest := TunnelObject{ID: 20723, X: 3551, Y: 9694, Type: 10, Varbit: chestOpenVarbit}
	m.Chest = &chest
	return m
}

func TestDigSearchChestFlow(t *testing.T) {
	s := testState(5)
	s.tunnelMap = fabricatedMap()
	var spawned []int
	s.spawnFn = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		spawned = append(spawned, id)
		npc := &game.NPC{ID: id}
		npc.Loc = loc
		npc.SetOwner(owner)
		npc.Hitpoints = 100
		return npc
	}
	s.removeFn = func(npc *game.NPC) bool { return true }

	// Dig on Ahrim's mound -> crypt after 2 ticks.
	p, snd := testPlayer(game.Location{X: 3565, Y: 3288})
	if !s.dig(p) {
		t.Fatal("dig not handled")
	}
	s.processPlayer(p)
	if p.Location().Z != 0 {
		t.Fatal("entered crypt after 1 tick")
	}
	s.processPlayer(p)
	if p.Location() != brothers[0].crypt {
		t.Fatalf("location = %v, want crypt %v", p.Location(), brothers[0].crypt)
	}
	// Dig off-mound inside bounds.
	p2, _ := testPlayer(game.Location{X: 3560, Y: 3270})
	if !s.dig(p2) {
		t.Fatal("off-mound dig not handled")
	}
	// Dig outside bounds falls through.
	p3, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	if s.dig(p3) {
		t.Fatal("outside dig claimed")
	}

	// Search a non-tunnel sarcophagus spawns the brother;
	// searching again reports empty.
	r := s.getRun(p)
	other := (r.tunnel + 1) % 6
	s.searchCrypt(p, other)
	if len(spawned) != 1 || spawned[0] != brothers[other].npcID {
		t.Fatalf("spawned = %v", spawned)
	}
	s.searchCrypt(p, other)
	if len(spawned) != 1 {
		t.Fatal("second search spawned again")
	}

	// Chest: open spawns tunnel brother, loot pays out.
	p.SetLocation(game.Location{X: 3551, Y: 9693})
	r.killed = []int{0, 1, 2, 3, 4, 5}
	r.points = 1000
	s.saveRun(p, r)
	s.searchChest(p, 1)
	if snd.varbits[chestOpenVarbit] != 1 {
		t.Fatal("chest open varbit not sent")
	}
	s.searchChest(p, 1)
	looted := decodeRun(p.GetAttribute(attribute))
	if looted == nil || !looted.looted || looted.chests != 1 {
		t.Fatalf("looted run = %+v", looted)
	}
	if snd.jingle != lootJingle || !snd.shake {
		t.Fatal("jingle/shake not sent")
	}
	if len(snd.inventory) == 0 {
		t.Fatal("rewards inventory empty")
	}
	if p.Inventory().GetValidItems() == nil {
		t.Fatal("no rewards in inventory")
	}
	s.searchChest(p, 1) // empty now
}

func TestPrayerDrainAndHilt(t *testing.T) {
	s := testState(6)
	p, _ := testPlayer(brothers[0].crypt)
	r := s.getRun(p)
	r.killed = []int{0, 1}
	r.prayerTicks = 1
	s.saveRun(p, r)
	s.drainPrayer(p, s.getRun(p))
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 60 {
		t.Fatalf("prayer = %d, want 60 (70-8-2)", got)
	}
	// Hilt exemption.
	p.Equipment().SetItem(game.ShieldSlot, game.NewItem(25928, 1))
	r = s.getRun(p)
	r.prayerTicks = 1
	s.saveRun(p, r)
	s.drainPrayer(p, s.getRun(p))
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 60 {
		t.Fatalf("prayer with hilt = %d, want 60", got)
	}
}

func TestPuzzleAnswer(t *testing.T) {
	s := testState(7)
	s.tunnelMap = fabricatedMap()
	p, _ := testPlayer(game.Location{X: 3551, Y: 9693})
	door := TunnelObject{ID: 20679, X: 3551, Y: 9694, Face: 1, Varbit: 473}
	s.showPuzzle(p, door)
	pending := s.session(p).puzzle
	if pending == nil {
		t.Fatal("no puzzle pending")
	}
	correct := -1
	for slot, option := range pending.options {
		if option == 0 {
			correct = slot
		}
	}
	s.answerPuzzle(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (puzzleID << 16) | puzzleButtons[correct]})
	if !s.getRun(p).puzzleSolved {
		t.Fatal("puzzle not solved")
	}
	// Wrong answer reshuffles.
	s.showPuzzle(p, door)
	pending = s.session(p).puzzle
	wrong := -1
	for slot, option := range pending.options {
		if option != 0 {
			wrong = slot
		}
	}
	before := s.getRun(p).openDoors
	s.answerPuzzle(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (puzzleID << 16) | puzzleButtons[wrong]})
	if s.getRun(p).puzzleSolved {
		t.Fatal("wrong answer kept puzzleSolved")
	}
	_ = before
}

func TestLockpickCharges(t *testing.T) {
	s := testState(8)
	p, _ := testPlayer(game.Location{X: 3551, Y: 9693})
	p.Inventory().SetItem(0, game.NewItem(lockpickFullID, 1))
	if !s.consumeLockpick(p) {
		t.Fatal("consume failed")
	}
	item := p.Inventory().ItemAt(0)
	if item.ID() != lockpickID {
		t.Fatalf("lockpick id = %d", item.ID())
	}
	raw, ok := item.GetMetaValue(lockpickMeta)
	if !ok || string(raw) != "49" {
		t.Fatalf("charges meta = %q %v", raw, ok)
	}
	item.SetMetaValue(lockpickMeta, []byte("1"))
	p.Inventory().SetItem(0, item)
	if !s.consumeLockpick(p) {
		t.Fatal("last charge consume failed")
	}
	if p.Inventory().ItemAt(0).IsValid() {
		t.Fatal("lockpick did not crumble")
	}
	if s.consumeLockpick(p) {
		t.Fatal("consume with no lockpick succeeded")
	}
}

func TestDegradeAndRepairFlow(t *testing.T) {
	s := testState(9)
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(4708, 1))
	p.Equipment().SetItem(game.AmuletSlot, game.NewItem(amuletDamnedFull, 1))
	if !s.degradeEquipment(p) {
		t.Fatal("degrade reported no change")
	}
	hood := p.Equipment().ItemAt(game.HeadSlot)
	if remaining, _ := durability(hood); remaining != 999 || hood.ID() != 4856 {
		t.Fatalf("hood id=%d remaining=%d", hood.ID(), remaining)
	}
	if p.Equipment().ItemAt(game.AmuletSlot).ID() != amuletDamned {
		t.Fatal("amulet did not degrade to charged form")
	}
	// Repair: 1 point of helm damage = 60 coins.
	p.SetItemDefinitions(fixtureDefs{})
	p.Inventory().SetItem(0, game.NewItem(coinsID, 1000))
	s.repairAll(p, 1)
	if p.Equipment().ItemAt(game.HeadSlot).ID() != 4708 {
		t.Fatal("hood not repaired to pristine")
	}
	if got := p.Inventory().GetAmount(coinsID); got != 940 {
		t.Fatalf("coins = %d, want 940", got)
	}
	// Full set + damned checks.
	for slot, id := range map[int]int{
		game.HeadSlot: 4753, game.WeaponSlot: 4755,
		game.BodySlot: 4757, game.LegSlot: 4759,
	} {
		p.Equipment().SetItem(slot, game.NewItem(id, 1))
	}
	if !hasFullSet(p, "veracs") || !hasDamnedSet(p, "veracs") {
		t.Fatal("veracs damned set not detected")
	}
}

func TestDoorSidesAndRooms(t *testing.T) {
	if roomAt(roomLocation(4)) != 4 || roomAt(game.Location{X: 3200, Y: 3200}) != -1 {
		t.Fatal("roomAt wrong")
	}
	sides := doorSides(TunnelObject{X: 3551, Y: 9694, Face: 1})
	if sides[0] != (game.Location{X: 3551, Y: 9694}) || sides[1] != (game.Location{X: 3551, Y: 9695}) {
		t.Fatalf("sides = %v", sides)
	}
}

func (f *fakeSender) SendRunEnergy(units int, running bool, weightKg int, staminaTicks int) {}
func (f *fakeSender) SendDestination(x, y int)                                              {}
func (f *fakeSender) SendVarp(id, value int)                                                {}
func (f *fakeSender) FlushTick(cycle int64) error                                           { return nil }
func (f *fakeSender) Close(code int, reason string)                                         {}
func (f *fakeSender) IsOpen() bool                                                          { return true }

type fixtureDefs struct{}

func (fixtureDefs) IsStackable(id int) bool   { return id == coinsID }
func (fixtureDefs) IsNoted(int) bool          { return false }
func (fixtureDefs) WeightGrams(int) int       { return 0 }
func (fixtureDefs) EquipmentSlot(int) int     { return -1 }
func (fixtureDefs) IsDoubleHanded(int) bool   { return false }
func (fixtureDefs) Requirements(int) []int    { return nil }
func (fixtureDefs) CombatRequirement(int) int { return 0 }
func (fixtureDefs) IsTradeable(int) bool      { return true }
func (fixtureDefs) IsSellable(int) bool       { return true }
func (fixtureDefs) IsDropable(int) bool       { return true }
func (fixtureDefs) UnNote(id int) int         { return id }
func (fixtureDefs) PlaceholderID(int) int     { return -1 }
