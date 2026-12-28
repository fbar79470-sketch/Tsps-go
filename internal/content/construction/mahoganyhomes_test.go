package construction

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Mahogany Homes tests: the homes built from the cache,
// the contract flow, the hotspot repair/remove/build
// branches, the reward, the shop, and the supply crate.

// setupMahoganyTables installs the real tables and builds
// the homes for one test.
func setupMahoganyTables(t *testing.T) *Tables {
	t.Helper()
	tables, _ := loadRealTables(t)
	old := plugin.tables
	plugin.tables = tables
	plugin.buildMahoganyHomes()
	plugin.resolveMahoganyIDs()
	t.Cleanup(func() { plugin.tables = old })
	return tables
}

// mahoganyTestPlayer builds a player who owns a house at
// Construction 99 and has discussed Mahogany Homes.
func mahoganyTestPlayer(t *testing.T, tables *Tables) *game.Player {
	t.Helper()
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetItemDefinitions(testItemDefs{})
	p.Skills().SetMaxLevels(game.SkillConstruction, 99, false)
	p.Inventory().Adds(tables.CoinsID, 100000)
	houseSaveFor(p)["owned"] = true
	p.SetAttribute(mahoganyDiscussedAttribute, true)
	t.Cleanup(func() {
		delete(mahoganyInside, p)
		delete(mahoganyFinished, p)
		delete(mahoganyShopOpen, p)
	})
	return p
}

// deterministicRand pins mahoganyRandIntn to 0 for one test.
func deterministicRand(t *testing.T) {
	t.Helper()
	old := mahoganyRandIntn
	mahoganyRandIntn = func(n int) int { return 0 }
	t.Cleanup(func() { mahoganyRandIntn = old })
}

func TestBuildMahoganyHomes(t *testing.T) {
	setupMahoganyTables(t)
	if len(mahoganyHomes) != 12 {
		t.Fatalf("homes: got %d, want 12", len(mahoganyHomes))
	}
	total := 0
	for _, home := range mahoganyHomes {
		if home.client <= 0 {
			t.Errorf("home %s: client 0", home.key)
		}
		if !home.hasArea {
			t.Errorf("home %s: no area", home.key)
		}
		total += len(home.hotspots)
		if home.hotspots[0].index != 1 {
			t.Errorf("home %s: first hotspot index %d, want 1", home.key, home.hotspots[0].index)
		}
	}
	if total != 88 {
		t.Errorf("hotspots total: got %d, want 88", total)
	}
	// Varrock north belongs to Bob (con_contract_client_1).
	home := mahoganyHomeByKey["varrock_north"]
	if home == nil {
		t.Fatal("varrock_north missing")
	}
	if got := mahoganyClientName(home); got != "Bob" {
		t.Errorf("varrock_north client: got %q, want Bob", got)
	}
	if got := mahoganyDoc.Pronouns["Bob"]; got != "him" {
		t.Errorf("Bob pronoun: got %q, want him", got)
	}
	// Tier planks, steel bar, shop and crate resolve.
	if mahoganyTiers[0].PlankID != 960 || mahoganyTiers[1].PlankID != 8778 ||
		mahoganyTiers[2].PlankID != 8780 || mahoganyTiers[3].PlankID != 8782 {
		t.Errorf("tier planks: got %d/%d/%d/%d, want 960/8778/8780/8782",
			mahoganyTiers[0].PlankID, mahoganyTiers[1].PlankID,
			mahoganyTiers[2].PlankID, mahoganyTiers[3].PlankID)
	}
	if mahoganySteelBarID != 2353 {
		t.Errorf("steel bar: got %d, want 2353", mahoganySteelBarID)
	}
	if mahoganyShopInterfaceID != 673 {
		t.Errorf("shop interface: got %d, want 673", mahoganyShopInterfaceID)
	}
	for _, entry := range mahoganyCrate {
		if entry.itemID <= 0 {
			t.Errorf("crate entry %s: unresolved", entry.gameval)
		}
	}
	for i, reward := range mahoganyRewards {
		if reward.itemID <= 0 {
			t.Errorf("reward %d (%s): unresolved", i, reward.gameval)
		}
	}
}

func TestMahoganyContractRoundTrip(t *testing.T) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	if got := contractOf(p); got != nil {
		t.Fatalf("contractOf fresh: got %+v, want nil", got)
	}
	contract := &mahoganyContract{home: "varrock_north", tier: 1, states: map[int]int{1: 3, 3: 1}}
	plugin.setContract(p, contract)
	got := contractOf(p)
	if got == nil || got.home != "varrock_north" || got.tier != 1 {
		t.Fatalf("contractOf after set: got %+v", got)
	}
	if got.states[1] != 3 || got.states[3] != 1 {
		t.Errorf("states after set: got %+v, want {1:3, 3:1}", got.states)
	}
	plugin.setContract(p, nil)
	if got := contractOf(p); got != nil {
		t.Errorf("contractOf after clear: got %+v, want nil", got)
	}
}

func TestMahoganyRemaining(t *testing.T) {
	contract := &mahoganyContract{states: map[int]int{1: 1, 2: 2, 3: 3, 4: 4, 5: 5}}
	if got := mahoganyRemaining(contract); got != 3 {
		t.Errorf("remaining: got %d, want 3 (BROKEN/OLD/EMPTY only)", got)
	}
	if got := mahoganyRemaining(nil); got != 0 {
		t.Errorf("remaining(nil): got %d, want 0", got)
	}
}

func TestGrantMahoganyXPTruncates(t *testing.T) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	before := p.Skills().Experience(game.SkillConstruction)
	grantMahoganyXP(p, 22.5)
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 22 {
		t.Errorf("grant 22.5 XP: got %d, want 22 (truncated)", got)
	}
	grantMahoganyXP(p, 0.5)
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 22 {
		t.Errorf("grant 0.5 XP: got %d, want 22 (no fractional grant)", got)
	}
}

func TestFormatCommas(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		{0, "0"}, {500, "500"}, {1000, "1,000"}, {30000, "30,000"},
	}
	for _, tc := range cases {
		if got := formatCommas(tc.n); got != tc.want {
			t.Errorf("formatCommas(%d): got %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestAssignContract(t *testing.T) {
	tables := setupMahoganyTables(t)
	deterministicRand(t)
	p := mahoganyTestPlayer(t, tables)
	plugin.assign(p, 6439, 0)
	contract := contractOf(p)
	if contract == nil {
		t.Fatal("assign: no contract")
	}
	// Deterministic picks: first home (ardy_north, sorted by
	// key) and its first tier-0 layout.
	if contract.home != "ardy_north" {
		t.Errorf("assigned home: got %q, want ardy_north", contract.home)
	}
	if contract.tier != 0 {
		t.Errorf("assigned tier: got %d, want 0", contract.tier)
	}
	home := mahoganyHomeByKey["ardy_north"]
	layouts := layoutsData[mahoganyClientName(home)][0]
	layout := layouts[0]
	want := map[int]int{}
	for _, hotspot := range home.hotspots {
		if hotspot.index-1 < len(layout) {
			if state := int(layout[hotspot.index-1] - '0'); state != 0 {
				want[hotspot.index] = state
			}
		}
	}
	if len(contract.states) != len(want) {
		t.Fatalf("states: got %+v, want %+v", contract.states, want)
	}
	for index, state := range want {
		if contract.states[index] != state {
			t.Errorf("state[%d]: got %d, want %d", index, contract.states[index], state)
		}
	}
	if got := numInt(p.GetAttribute(mahoganyLastTierAttribute)); got != 0 {
		t.Errorf("last tier: got %d, want 0", got)
	}
	// A second assign never replaces a saved contract.
	plugin.assign(p, 6439, 3)
	if got := contractOf(p); got == nil || got.tier != 0 {
		t.Errorf("second assign replaced the contract: got %+v", got)
	}
}

func TestAssignRefusesWithoutHouse(t *testing.T) {
	setupMahoganyTables(t)
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.Skills().SetMaxLevels(game.SkillConstruction, 99, false)
	p.SetAttribute(mahoganyDiscussedAttribute, true)
	plugin.assign(p, 6439, 0)
	if got := contractOf(p); got != nil {
		t.Errorf("assign without a house: got %+v, want nil", got)
	}
}

func TestHotspotOptionWithoutContract(t *testing.T) {
	setupMahoganyTables(t)
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	loc := 0
	for id := range mahoganyHotspotByLoc {
		loc = id
		break
	}
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: loc}
	if !plugin.hotspotOption(event) {
		t.Error("hotspot click with no contract: got false, want true (refusal handled)")
	}
	if got := contractOf(p); got != nil {
		t.Errorf("contract after refused click: got %+v, want nil", got)
	}
	// A non-hotspot object is not handled.
	event.ObjectID = 123456789
	if plugin.hotspotOption(event) {
		t.Error("non-hotspot click: got true, want false")
	}
}

// hotspotTestContract gives the player a crafted contract
// on a home and enters its area.
func hotspotTestContract(t *testing.T, tables *Tables, homeKey string, states map[int]int) (*game.Player, *mahoganyHome) {
	t.Helper()
	p := mahoganyTestPlayer(t, tables)
	home := mahoganyHomeByKey[homeKey]
	if home == nil {
		t.Fatalf("home %s missing", homeKey)
	}
	contract := &mahoganyContract{home: homeKey, tier: 0, states: states}
	plugin.setContract(p, contract)
	for zone, candidate := range mahoganyZoneHome {
		if candidate == home {
			plugin.mahoganyEnterHome(&plugins.ZoneEvent{Player: p, Zone: zone})
			break
		}
	}
	// Hammer and saw for the tool gate.
	p.Inventory().Adds(tables.HammerID, 1)
	p.Inventory().Adds(tables.SawID, 1)
	return p, home
}

func TestHotspotRepair(t *testing.T) {
	tables := setupMahoganyTables(t)
	home := mahoganyHomeByKey["varrock_north"]
	var target *mahoganyHotspot
	for _, hotspot := range home.hotspots {
		if hotspot.repair == "plank" {
			target = hotspot
			break
		}
	}
	if target == nil {
		t.Fatal("no plank-repair hotspot in varrock_north")
	}
	p, _ := hotspotTestContract(t, tables, "varrock_north", map[int]int{target.index: mahoganyBroken})
	p.Inventory().Adds(mahoganyTiers[0].PlankID, 1)
	before := p.Skills().Experience(game.SkillConstruction)
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: target.loc}
	if !plugin.hotspotOption(event) {
		t.Fatal("repair click: false")
	}
	if got := contractOf(p).states[target.index]; got != mahoganyRepaired {
		t.Errorf("state after repair: got %d, want %d", got, mahoganyRepaired)
	}
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 127 {
		t.Errorf("XP after repair: got %d, want 127 (127.5 truncated)", got)
	}
	if got := p.Inventory().GetAmount(mahoganyTiers[0].PlankID); got != 0 {
		t.Errorf("planks after repair: got %d, want 0", got)
	}
}

func TestHotspotSteelRepair(t *testing.T) {
	tables := setupMahoganyTables(t)
	var home *mahoganyHome
	var target *mahoganyHotspot
	for _, candidate := range mahoganyHomes {
		for _, hotspot := range candidate.hotspots {
			if hotspot.repair == "steel bar" {
				home, target = candidate, hotspot
				break
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		t.Fatal("no steel-repair hotspot in any home")
	}
	p, _ := hotspotTestContract(t, tables, home.key, map[int]int{target.index: mahoganyBroken})
	p.Inventory().Adds(mahoganySteelBarID, 1)
	before := p.Skills().Experience(game.SkillConstruction)
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: target.loc}
	if !plugin.hotspotOption(event) {
		t.Fatal("steel repair click: false")
	}
	if got := contractOf(p).states[target.index]; got != mahoganyRepaired {
		t.Errorf("state after steel repair: got %d, want %d", got, mahoganyRepaired)
	}
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 120 {
		t.Errorf("XP after steel repair: got %d, want 120", got)
	}
}

func TestHotspotRemove(t *testing.T) {
	tables := setupMahoganyTables(t)
	home := mahoganyHomeByKey["varrock_north"]
	target := home.hotspots[0]
	p, _ := hotspotTestContract(t, tables, "varrock_north", map[int]int{target.index: mahoganyOld})
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: target.loc}
	if !plugin.hotspotOption(event) {
		t.Fatal("remove click: false")
	}
	if got := contractOf(p).states[target.index]; got != mahoganyEmpty {
		t.Errorf("state after remove: got %d, want %d (EMPTY)", got, mahoganyEmpty)
	}
}

func TestHotspotBuild(t *testing.T) {
	tables := setupMahoganyTables(t)
	home := mahoganyHomeByKey["varrock_north"]
	var target *mahoganyHotspot
	for _, hotspot := range home.hotspots {
		if hotspot.buildable {
			target = hotspot
			break
		}
	}
	if target == nil {
		t.Fatal("no buildable hotspot in varrock_north")
	}
	p, _ := hotspotTestContract(t, tables, "varrock_north", map[int]int{target.index: mahoganyEmpty})
	p.Inventory().Adds(mahoganyTiers[0].PlankID, target.planks)
	before := p.Skills().Experience(game.SkillConstruction)
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: target.loc}
	if !plugin.hotspotOption(event) {
		t.Fatal("build click: false")
	}
	if got := contractOf(p).states[target.index]; got != mahoganyBuilt {
		t.Errorf("state after build: got %d, want %d (BUILT+tier 0)", got, mahoganyBuilt)
	}
	wantXP := int(float64(target.planks) * 22.5)
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != wantXP {
		t.Errorf("XP after build: got %d, want %d", got, wantXP)
	}
	// Building without the planks fails closed.
	p2, _ := hotspotTestContract(t, tables, "varrock_north", map[int]int{target.index: mahoganyEmpty})
	event2 := &plugins.ObjectInteractionEvent{Player: p2, ObjectID: target.loc}
	if !plugin.hotspotOption(event2) {
		t.Fatal("build click without planks: false (refusal handled)")
	}
	if got := contractOf(p2).states[target.index]; got != mahoganyEmpty {
		t.Errorf("state after failed build: got %d, want %d (EMPTY)", got, mahoganyEmpty)
	}
}

func TestRewardContract(t *testing.T) {
	tables := setupMahoganyTables(t)
	p := mahoganyTestPlayer(t, tables)
	contract := &mahoganyContract{home: "varrock_north", tier: 0, states: map[int]int{1: mahoganyRepaired, 2: mahoganyBuilt}}
	plugin.setContract(p, contract)
	before := p.Skills().Experience(game.SkillConstruction)
	plugin.reward(p, contract)
	if got := contractOf(p); got != nil {
		t.Errorf("contract after reward: got %+v, want nil", got)
	}
	if got := numInt(p.GetAttribute(mahoganyPointsAttribute)); got != 2 {
		t.Errorf("points after Beginner reward: got %d, want 2", got)
	}
	if got := numInt(p.GetAttribute(mahoganyCompletedAttribute)); got != 1 {
		t.Errorf("completed after reward: got %d, want 1", got)
	}
	if got := mahoganyFinished[p]; got == nil || got.home != "varrock_north" {
		t.Errorf("finished after reward: got %+v, want varrock_north", got)
	}
	if got := p.Skills().Experience(game.SkillConstruction) - before; got != 500 {
		t.Errorf("XP after reward: got %d, want 500", got)
	}
	// Rewarding a contract that is not the active one is a no-op.
	plugin.reward(p, contract)
	if got := numInt(p.GetAttribute(mahoganyCompletedAttribute)); got != 1 {
		t.Errorf("completed after double reward: got %d, want 1", got)
	}
}

func TestTalkToClient(t *testing.T) {
	tables := setupMahoganyTables(t)
	p := mahoganyTestPlayer(t, tables)
	home := mahoganyHomeByKey["varrock_north"]
	event := &plugins.NpcInteractionEvent{Player: p, NpcID: home.client}
	if !plugin.talkToClient(event) {
		t.Error("talkToClient with no contract: got false, want true")
	}
	plugin.setContract(p, &mahoganyContract{home: "varrock_north", tier: 0, states: map[int]int{1: mahoganyBroken}})
	if !plugin.talkToClient(event) {
		t.Error("talkToClient with work left: got false, want true")
	}
	// A client that is not a Mahogany Homes client.
	event.NpcID = 1
	if plugin.talkToClient(event) {
		t.Error("talkToClient unknown NPC: got true, want false")
	}
}

func TestShopClick(t *testing.T) {
	tables := setupMahoganyTables(t)
	p := mahoganyTestPlayer(t, tables)
	hatID := mahoganyRewards[0].itemID
	if hatID <= 0 {
		t.Fatal("construction hat unresolved")
	}
	p.SetAttribute(mahoganyPointsAttribute, 1000)
	mahoganyShopOpen[p] = true
	event := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: mahoganyShopInterfaceID,
		ChildID: mahoganyShopConfirm, Slot: 0,
	}
	plugin.shopClick(event)
	if !event.Handled {
		t.Error("shopClick: event not handled")
	}
	if got := numInt(p.GetAttribute(mahoganyPointsAttribute)); got != 600 {
		t.Errorf("points after buying the hat: got %d, want 600", got)
	}
	if got := p.Inventory().GetAmount(hatID); got != 1 {
		t.Errorf("hat in inventory: got %d, want 1", got)
	}
	// Too few points: no sale.
	p.SetAttribute(mahoganyPointsAttribute, 100)
	event2 := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: mahoganyShopInterfaceID,
		ChildID: mahoganyShopConfirm, Slot: 1,
	}
	plugin.shopClick(event2)
	if got := numInt(p.GetAttribute(mahoganyPointsAttribute)); got != 100 {
		t.Errorf("points after failed buy: got %d, want 100", got)
	}
	if got := p.Inventory().GetAmount(mahoganyRewards[1].itemID); got != 0 {
		t.Errorf("shirt bought without points: got %d, want 0", got)
	}
	// A click on another interface is ignored.
	event3 := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: 999, ChildID: mahoganyShopConfirm, Slot: 0,
	}
	plugin.shopClick(event3)
	if event3.Handled {
		t.Error("shopClick on another interface: handled")
	}
}

func TestOpenCrate(t *testing.T) {
	tables := setupMahoganyTables(t)
	deterministicRand(t)
	p := mahoganyTestPlayer(t, tables)
	crateID := mahoganyCrateSupplyCrateID
	if crateID <= 0 {
		t.Fatal("supply crate unresolved")
	}
	p.Inventory().Adds(crateID, 1)
	event := &plugins.PluginItemActionEvent{Player: p, ItemID: crateID}
	if !plugin.openCrate(event) {
		t.Fatal("openCrate: false")
	}
	if got := p.Inventory().GetAmount(crateID); got != 0 {
		t.Errorf("crate after open: got %d, want 0", got)
	}
	// Deterministic roll 0 lands on the first entry: cloth x9.
	clothID := mahoganyCrate[0].itemID
	if got := p.Inventory().GetAmount(clothID); got != 9 {
		t.Errorf("cloth after crate: got %d, want 9", got)
	}
}

func TestMahoganyCrateRoll(t *testing.T) {
	setupMahoganyTables(t)
	total := 0
	for _, entry := range mahoganyCrate {
		total += entry.weight
	}
	// Roll 0 takes the first entry; roll total-1 the last.
	old := mahoganyRandIntn
	defer func() { mahoganyRandIntn = old }()
	mahoganyRandIntn = func(n int) int { return 0 }
	if got := mahoganyCrateRoll(); got.gameval != "cloth" || got.amount != 9 {
		t.Errorf("crate roll 0: got %+v, want cloth x9", got)
	}
	mahoganyRandIntn = func(n int) int { return total - 1 }
	if got := mahoganyCrateRoll(); got.gameval != "plank_teak" || got.amount != 16 {
		t.Errorf("crate roll total-1: got %+v, want plank_teak x16", got)
	}
}

func TestDrinkTea(t *testing.T) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRunEnergy(50)
	plugin.drinkTea(p)
	if got := p.GetRunEnergy(); got != 100 {
		t.Errorf("run energy after tea: got %v, want 100", got)
	}
}
