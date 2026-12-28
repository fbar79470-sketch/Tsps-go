package farming

import (
	"strconv"
	"testing"

	"osrs-go-server/internal/game"
)

// Farming tests: shared-level behaviour on the real tables —
// growth, compost bins, seedlings, the Tithe reward shop,
// guild contracts and the seed vault. Live legs (client
// visible) are in PHASE57_PLAN.md §7.

func newTestPlayer(name string) *game.Player {
	return game.NewPlayer(name, game.Location{X: 3093, Y: 3243, Z: 0})
}

func stubRandom(t *testing.T, value float64) {
	t.Helper()
	old := mathRandFloat64
	mathRandFloat64 = func() float64 { return value }
	t.Cleanup(func() { mathRandFloat64 = old })
}

func setFarmingLevel(p *game.Player, level int) {
	p.Skills().SetCurrentLevel(game.SkillFarming, level, true)
	p.Skills().SetMaxLevel(game.SkillFarming, level)
}

// TestRealTablesGrowth plants a potato on the real tables and
// advances it to grown: one stage per 10-minute cycle, 3 lives
// (compostable yield), no disease with a never-low roll.
func TestRealTablesGrowth(t *testing.T) {
	tables, _ := loadRealTables(t)
	var patch *Patch
	for _, p := range tables.Patches {
		if p.Type == "ALLOTMENT" {
			patch = p
			break
		}
	}
	if patch == nil {
		t.Fatalf("no allotment patch in tables")
	}
	plantedAt := epochMillis + 60*minuteMillis
	farm := map[string]any{"offset": int64(0), "patches": map[string]any{}}
	state := plantedState(plantedAt)
	farmPatches(farm)[patch.Key()] = state
	never := func() float64 { return 1.0 }
	for step := 1; step <= 4; step++ {
		advanceFarm(tables, farm, plantedAt+int64(step)*10*minuteMillis, never, nil)
	}
	if got := stString(state, "status"); got != "grown" {
		t.Errorf("status: got %q, want grown", got)
	}
	if got := stInt(state, "lives"); got != 3 {
		t.Errorf("lives: got %d, want 3", got)
	}
}

// TestCompostBinLifecycle fills a bin, closes it, lets it rot
// and opens it: the render value moves FILLING -> GROWING ->
// HARVESTABLE.
func TestCompostBinLifecycle(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	var patch *Patch
	for _, p := range tables.Patches {
		if p.Type == "COMPOST" {
			patch = p
			break
		}
	}
	if patch == nil {
		t.Skip("no compost patch in tables")
	}
	state := map[string]any{}
	bin := binFor(state)
	if _, ok := s.binValue(patch, state); ok {
		t.Errorf("empty bin has a render value")
	}
	bin["count"] = 5
	value, ok := s.binValue(patch, state)
	if !ok {
		t.Fatalf("filled bin has no render value")
	}
	filling := tables.StateValues("COMPOST", "COMPOST", "FILLING")
	if len(filling) < 5 || value != filling[4] {
		t.Errorf("filling value: got %d, want FILLING[4] = %d", value, filling[4])
	}
	// Close 61 minutes ago: tier 1 rots in 60.
	bin["closedAt"] = s.now() - 61*minuteMillis
	value, ok = s.binValue(patch, state)
	if !ok {
		t.Fatalf("rotting bin has no render value")
	}
	growing := tables.StateValues("COMPOST", "COMPOST", "GROWING")
	if len(growing) < 3 || value != growing[2] {
		t.Errorf("rotting value: got %d, want GROWING[2] = %d", value, growing[2])
	}
	bin["closedAt"] = int64(0)
	bin["open"] = true
	value, ok = s.binValue(patch, state)
	if !ok {
		t.Fatalf("open bin has no render value")
	}
	harvestable := tables.StateValues("COMPOST", "COMPOST", "HARVESTABLE")
	if len(harvestable) < 5 || value != harvestable[4] {
		t.Errorf("open value: got %d, want HARVESTABLE[4] = %d", value, harvestable[4])
	}
	if got := binCapacity(patch); got != 15 {
		t.Errorf("compost bin capacity: got %d, want 15", got)
	}
}

// TestGrowSeedlings watered oak seedling grows into a sapling
// after its due time; an unwatered seedling is untouched by
// growSeedlings.
func TestGrowSeedlings(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	oak := tables.Crops["OAK"]
	if oak == nil || oak.WateredSeedling <= 0 || oak.Sapling <= 0 || oak.Seedling <= 0 {
		t.Fatal("OAK seedling chain unresolved")
	}
	p := newTestPlayer("seedling")
	p.Inventory().AddItem(game.NewItem(oak.WateredSeedling, 1))
	p.Inventory().AddItem(game.NewItem(oak.Seedling, 1))
	now := epochMillis + 60*minuteMillis
	due := s.growSeedlings(p, now)
	if due == 0 || due == 1<<63-1 {
		t.Fatalf("growSeedlings: next due %d, want a real time", due)
	}
	if got := p.Inventory().GetAmount(oak.WateredSeedling); got != 1 {
		t.Fatalf("watered seedling converted too early: %d left", got)
	}
	if got := p.Inventory().GetAmount(oak.Seedling); got != 1 {
		t.Errorf("unwatered seedling changed: got %d, want 1", got)
	}
	if got := s.growSeedlings(p, due); got != 1<<63-1 {
		t.Errorf("after due: next %d, want MaxInt64", got)
	}
	if got := p.Inventory().GetAmount(oak.Sapling); got != 1 {
		t.Errorf("sapling: got %d, want 1", got)
	}
	if got := p.Inventory().GetAmount(oak.WateredSeedling); got != 0 {
		t.Errorf("watered seedling: got %d, want 0", got)
	}
}

// TestRewardsOwnedFamily checks the outfit-ownership scan
// over inventory + equipment + banks.
func TestRewardsOwnedFamily(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	p := newTestPlayer("rewards")
	hat := tables.ItemID("Farmer's strawhat")
	if hat <= 0 {
		t.Fatal("Farmer's strawhat unresolved")
	}
	if s.rewardsOwnedFamily(p, []string{"Farmer's strawhat"}) {
		t.Errorf("owned family true with an empty player")
	}
	p.Inventory().AddItem(game.NewItem(hat, 1))
	if !s.rewardsOwnedFamily(p, []string{"Farmer's strawhat"}) {
		t.Errorf("owned family false with the hat in inventory")
	}
	if s.rewardsOwnedFamily(p, []string{"Farmer's jacket"}) {
		t.Errorf("owned family true for an unowned part")
	}
}

// TestRewardsOutfitRefund checks the 80%-of-cost refund rows.
func TestRewardsOutfitRefund(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	hat := tables.ItemID("Farmer's strawhat")
	row, ok := tables.TitheShop["tithe_shop_farmers_hat"]
	if !ok {
		t.Fatal("tithe_shop_farmers_hat row missing")
	}
	if row.Cost <= 0 {
		t.Fatalf("farmer's hat cost: got %d, want > 0", row.Cost)
	}
	refund := s.rewardsOutfitRefund(hat)
	if refund == nil {
		t.Fatal("no refund for the farmer's hat")
	}
	if refund.cost != row.Cost {
		t.Errorf("refund cost: got %d, want %d", refund.cost, row.Cost)
	}
	if s.rewardsOutfitRefund(tables.ItemID("Potato")) != nil {
		t.Errorf("refund for a potato, want nil")
	}
}

// TestGuildAssign assigns a tier-0 contract at level 45: a
// crop from the tier-0 rows, reward tier 1..3, and no repeat
// of the previous crop.
func TestGuildAssign(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stubRandom(t, 0.0)
	p := newTestPlayer("guild")
	setFarmingLevel(p, 45)
	s.guildAssign(p, 0)
	contract, ok := s.farmFor(p)["contract"].(map[string]any)
	if !ok || contract == nil {
		t.Fatal("no contract assigned at level 45")
	}
	crop := stString(contract, "crop")
	found := false
	for _, row := range tables.Contracts[0] {
		for _, key := range row.Crops {
			if key == crop {
				found = true
				if tier := stInt(contract, "tier"); tier != row.Count {
					t.Errorf("contract tier: got %d, want row tier %d", tier, row.Count)
				}
			}
		}
	}
	if !found {
		t.Errorf("contract crop %q not in tier-0 rows", crop)
	}
	// Too low a level assigns nothing.
	low := newTestPlayer("guild-low")
	setFarmingLevel(low, 44)
	s.guildAssign(low, 0)
	if _, ok := s.farmFor(low)["contract"].(map[string]any); ok {
		t.Errorf("contract assigned at level 44, want none")
	}
}

// TestSeedPackRolls checks the weighted roll and the
// tier+5 contents shape.
func TestSeedPackRolls(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	stubRandom(t, 0.0)
	first := s.rollSeedPack(tables.SeedPackLow)
	if first.ID != tables.SeedPackLow[0].ItemID || first.Count != tables.SeedPackLow[0].Min {
		t.Errorf("roll at 0: got %+v, want first row %+v", first, tables.SeedPackLow[0])
	}
	contents := s.seedPackContents(1, false)
	if len(contents) != 6 {
		t.Fatalf("tier-1 pack: got %d rewards, want 6", len(contents))
	}
	for _, reward := range contents {
		if reward.ID <= 0 || reward.Count <= 0 {
			t.Errorf("bad pack reward: %+v", reward)
		}
	}
	// A Tithe pack can roll the white lily seed (1/90): with
	// a 0.0 roll the lily is the first medium pick.
	lily := tables.ItemID("White lily seed")
	seen := false
	for _, reward := range s.seedPackContents(1, true) {
		if reward.ID == lily {
			seen = true
		}
	}
	if !seen {
		t.Errorf("tithe tier-1 pack at 0.0 has no white lily seed")
	}
}

// TestVaultEligibleAndPrepare checks seed-vault eligibility
// and the order fill: stored kinds take the first slots.
func TestVaultEligibleAndPrepare(t *testing.T) {
	tables, _ := loadRealTables(t)
	s := newShared(tables)
	seed := tables.ItemID("Potato seed")
	if seed <= 0 {
		t.Fatal("Potato seed unresolved")
	}
	if !s.vaultEligible(seed) {
		t.Errorf("potato seed not vault-eligible")
	}
	if s.vaultEligible(tables.ItemID("Potato")) {
		t.Errorf("potato (produce) vault-eligible, want false")
	}
	if def := tables.defs.GetItem(seed); def != nil && def.Note > 0 && s.vaultEligible(def.Note) {
		t.Errorf("noted potato seed vault-eligible, want false")
	}
	farm := map[string]any{}
	farmVault(farm)["5"] = 0 // an ineligible id with no balance
	farmVault(farm)[strconv.Itoa(seed)] = 5
	s.vaultPrepare(farm)
	if got := vaultHeld(farm, seed); got != 5 {
		t.Errorf("held: got %d, want 5", got)
	}
	order := vaultOrder(farm)
	if numInt(order[0]) != seed {
		t.Errorf("order[0]: got %v, want %d", order[0], seed)
	}
	if got := vaultHeld(farm, 5); got != 0 {
		t.Errorf("held for ineligible id: got %d, want 0", got)
	}
}

// TestFarmOffset checks the per-player growth offset range.
func TestFarmOffset(t *testing.T) {
	p := newTestPlayer("offset")
	s := newShared(nil)
	farm := s.farmFor(p)
	offset := farmOffset(farm)
	if offset < 0 || offset > 30*minuteMillis {
		t.Errorf("farm offset: got %d, want 0..30min", offset)
	}
	if offset%minuteMillis != 0 {
		t.Errorf("farm offset: got %d, want whole minutes", offset)
	}
}
