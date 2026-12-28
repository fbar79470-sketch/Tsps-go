package skillcapes

// Tests for Passive, MetalAttraction and WornVariants, plus the
// shared fixtures the MaxCape and MacIsland tests use. Behaviour
// mirrors upstream tests/skillcapes.test.cjs where it covers these
// units (metal gathering, worn swap); the rest follows the unit
// sources.

import (
	"testing"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Resolved rev-242 ids the tests use directly (gamevals in
// comments; the cape tables themselves come from common.go).
const (
	testRangingCape   = 9756  // skillcape_ranging
	testAgilityCape   = 9771  // skillcape_agility
	testAgilityWorn   = 13340 // skillcape_agility_worn
	testAgilityTrim   = 9772  // skillcape_agility_trimmed
	testAgilityTrimW  = 13341 // skillcape_agility_trimmed_worn
	testInfernalCape  = 21295 // infernal_cape
	testInfernalMax   = 21285 // skillcape_max_infernalcape
	testInfernalHood  = 21282 // skillcape_max_hood_infernalcape
	testInfernalLock  = 24224 // infernal_cape_trouver
	testInfernalMaxLk = 24133 // skillcape_max_infernalcape_trouver
	testNotBlessed    = 28951 // dizanas_quiver_charged
)

// capeFixtureDefs is a minimal game.ItemDefinitionSource: coins and
// the metal-table stackables stack, everything else does not.
type capeFixtureDefs struct{}

func (capeFixtureDefs) IsStackable(id int) bool {
	switch id {
	case game.CoinsItemID, 886, 808, 865, 440, 1539, 687, 41, 888, 809, 866, 447, 4822, 890, 42:
		return true
	}
	return false
}
func (capeFixtureDefs) IsNoted(int) bool          { return false }
func (capeFixtureDefs) WeightGrams(int) int       { return 0 }
func (capeFixtureDefs) EquipmentSlot(int) int     { return -1 }
func (capeFixtureDefs) IsDoubleHanded(int) bool   { return false }
func (capeFixtureDefs) Requirements(int) []int    { return nil }
func (capeFixtureDefs) CombatRequirement(int) int { return 0 }
func (capeFixtureDefs) IsTradeable(int) bool      { return true }
func (capeFixtureDefs) IsSellable(int) bool       { return true }
func (capeFixtureDefs) IsDropable(int) bool       { return true }
func (capeFixtureDefs) UnNote(id int) int         { return id }
func (capeFixtureDefs) PlaceholderID(int) int     { return -1 }
func (capeFixtureDefs) ItemName(id int) string    { return testItemNames[id] }

var testItemNames = map[int]string{
	13280: "Max cape",
	13342: "Max cape",
	13281: "Max hood",
	21295: "Infernal cape",
	21285: "Infernal max cape",
	21282: "Infernal max hood",
	24224: "Infernal cape (l)",
	24133: "Infernal max cape (l)",
	28951: "Dizana's quiver",
	9756:  "Ranging cape",
}

func newCapeTestPlayer() *game.Player {
	p := game.NewPlayer("capes", game.Location{X: 3000, Y: 3000, Z: 0})
	p.SetItemDefinitions(capeFixtureDefs{})
	return p
}

func giveItem(p *game.Player, id, amount int) {
	p.Inventory().Adds(id, amount)
}

func equipCape(p *game.Player, id int) {
	p.Equipment().SetItem(game.CapeSlot, game.NewItem(id, 1))
}

func heldIDs(p *game.Player) []int {
	var ids []int
	for _, item := range p.Inventory().Items() {
		if item.ID() > 0 && item.Amount() > 0 {
			ids = append(ids, item.ID())
		}
	}
	return ids
}

// promptCapture records multi-chatbox prompts and picks options by
// label, as upstream's test api does.
type promptCapture struct {
	title   string
	options []string
	pairs   []any
	calls   int
}

func (c *promptCapture) prompt(p *game.Player, title string, pairs ...any) bool {
	c.title = title
	c.pairs = pairs
	c.options = c.options[:0]
	for i := 0; i+1 < len(pairs); i += 2 {
		if label, ok := pairs[i].(string); ok {
			c.options = append(c.options, label)
		}
	}
	c.calls++
	return true
}

func (c *promptCapture) pick(t *testing.T, label string) {
	t.Helper()
	for i := 0; i+1 < len(c.pairs); i += 2 {
		if c.pairs[i] == label {
			if cb, ok := c.pairs[i+1].(plugins.PromptCallback); ok {
				cb(nil, i/2, label)
				return
			}
			t.Fatalf("prompt option %q callback is %T, want plugins.PromptCallback", label, c.pairs[i+1])
		}
	}
	t.Fatalf("prompt %q has no option %q (options %v)", c.title, label, c.options)
}

// ensureMaxTables asserts common.go's literal max/combined tables
// carry the rows these tests use (they are package vars populated
// at init, so no Register pass is needed).
func ensureMaxTables(t *testing.T) {
	t.Helper()
	if maxCapeID == 0 || combinedForCape(testInfernalMax) == nil ||
		combinedForItem(testInfernalLock) == nil {
		t.Fatal("common.go max/combined tables not populated")
	}
}

// --- Passive ---------------------------------------------------------------------

func TestPassiveExtraOre(t *testing.T) {
	p := newCapeTestPlayer()
	u := newPassiveUnit(nil)
	u.perk = func(_ *game.Player, skill string) bool { return skill == "MINING" }
	u.rand = func() float64 { return 0.01 } // inside the 5%

	req := &mining.ExtraOreRequest{Player: p, RockLevel: 70}
	u.extraOre(req)
	if len(req.Bonuses) != 1 || req.Bonuses[0].Message != passiveExtraOreMessage {
		t.Fatalf("adamantite bonuses = %+v, want one cape bonus", req.Bonuses)
	}

	// Runite (85) is past the cap.
	req = &mining.ExtraOreRequest{Player: p, RockLevel: 85}
	u.extraOre(req)
	if len(req.Bonuses) != 0 {
		t.Fatalf("runite bonuses = %+v, want none", req.Bonuses)
	}

	// A failed roll grants nothing.
	u.rand = func() float64 { return 0.5 }
	req = &mining.ExtraOreRequest{Player: p, RockLevel: 1}
	u.extraOre(req)
	if len(req.Bonuses) != 0 {
		t.Fatalf("failed-roll bonuses = %+v, want none", req.Bonuses)
	}

	// No Mining perk, no bonus even on a winning roll.
	u.rand = func() float64 { return 0 }
	u.perk = func(*game.Player, string) bool { return false }
	req = &mining.ExtraOreRequest{Player: p, RockLevel: 1}
	u.extraOre(req)
	if len(req.Bonuses) != 0 {
		t.Fatalf("no-perk bonuses = %+v, want none", req.Bonuses)
	}
}

func TestPassiveHitpointsRegen(t *testing.T) {
	p := newCapeTestPlayer()
	u := newPassiveUnit(nil)
	u.perk = func(_ *game.Player, skill string) bool { return skill == "HITPOINTS" }
	req := &game.HitpointsRegenRequest{Player: p}
	u.hitpointsRegen(req)
	if !req.Fast {
		t.Fatal("Hitpoints cape did not make regen fast")
	}
	u.perk = func(*game.Player, string) bool { return false }
	req = &game.HitpointsRegenRequest{Player: p}
	u.hitpointsRegen(req)
	if req.Fast {
		t.Fatal("regen fast without the Hitpoints cape")
	}
}

// --- MetalAttraction ---------------------------------------------------------------

func TestMetalRoll(t *testing.T) {
	// Draw 0 lands in the first (1975-weight) entry.
	if got := metalRoll(metalSteelTable, func() float64 { return 0 }); got != 886 {
		t.Fatalf("roll(0) = %d, want steel arrow 886", got)
	}
	// A draw just past the arrows (1976/2000) lands in the darts.
	if got := metalRoll(metalSteelTable, func() float64 { return 1976.0 / 2000 }); got != 808 {
		t.Fatalf("roll(1976) = %d, want steel dart 808", got)
	}
	// The last weight unit is the steel bar; exactly 1.0 falls off
	// the end onto the last entry too.
	if got := metalRoll(metalSteelTable, func() float64 { return 1999.5 / 2000 }); got != 2353 {
		t.Fatalf("roll(1999.5) = %d, want steel bar 2353", got)
	}
	if got := metalRoll(metalMithrilTable, func() float64 { return 1 }); got != 2359 {
		t.Fatalf("roll(1.0) = %d, want mithril bar 2359", got)
	}
	// Tables sum to the roll total.
	for name, table := range map[string][]metalEntry{"steel": metalSteelTable, "mithril": metalMithrilTable} {
		sum := 0
		for _, e := range table {
			sum += e.weight
		}
		if sum != metalRollTotal {
			t.Fatalf("%s table weights sum to %d, want %d", name, sum, metalRollTotal)
		}
	}
}

// TestMetalAttraction mirrors upstream's gathering test: no
// movement no gathering, steel while worn and moving, nothing
// without the cape, mithril after Vorkath's head.
func TestMetalAttraction(t *testing.T) {
	p := newCapeTestPlayer()
	equipCape(p, testRangingCape)
	u := newMetalUnit(nil)
	u.perk = func(*game.Player) bool { return true }
	u.rand = func() float64 { return 0 } // always the arrow

	for tick := 0; tick < metalIntervalTicks; tick++ {
		u.process(p)
	}
	if got := heldIDs(p); len(got) != 0 {
		t.Fatalf("held %v without moving, want nothing", got)
	}

	p.SetLocation(game.Location{X: 3003, Y: 3000, Z: 0})
	u.process(p)
	if got := heldIDs(p); len(got) != 1 || got[0] != 886 {
		t.Fatalf("held %v, want one steel arrow (886)", got)
	}

	// Cape off: the timer resets and nothing gathers.
	u.perk = func(*game.Player) bool { return false }
	p.SetLocation(game.Location{X: 3010, Y: 3000, Z: 0})
	for tick := 0; tick < metalIntervalTicks*2; tick++ {
		u.process(p)
	}
	if got := heldIDs(p); len(got) != 1 {
		t.Fatalf("held %v without the cape, want still one item", got)
	}

	// Cape back on, Vorkath upgrade set: mithril after the interval
	// and a move. The timer restarts from the re-equip tile, so the
	// move must come after a tick with the cape on.
	u.perk = func(*game.Player) bool { return true }
	p.SetAttribute(vorkathAttr, true)
	u.process(p) // first tick back on: anchor tile is here
	p.SetLocation(game.Location{X: 3013, Y: 3000, Z: 0})
	for tick := 0; tick < metalIntervalTicks; tick++ {
		u.process(p)
	}
	got := heldIDs(p)
	if len(got) != 2 || got[1] != 888 {
		t.Fatalf("held %v, want steel then mithril arrow (888)", got)
	}
}

func TestMetalAttractionJunkOffAndFull(t *testing.T) {
	p := newCapeTestPlayer()
	u := newMetalUnit(nil)
	u.perk = func(*game.Player) bool { return true }
	u.rand = func() float64 { return 0 }

	// Commune off: no gathering however long and far.
	p.SetAttribute(junkOffAttr, true)
	for tick := 0; tick < metalIntervalTicks*2; tick++ {
		p.SetLocation(game.Location{X: 3000 + tick, Y: 3000, Z: 0})
		u.process(p)
	}
	if got := heldIDs(p); len(got) != 0 {
		t.Fatalf("held %v with junk off, want nothing", got)
	}

	// Junk back on but inventory full at the interval: nothing is
	// granted and the timer keeps running, so freeing a slot and
	// ticking once more (still moved) gathers immediately.
	p.SetAttribute(junkOffAttr, false)
	p.SetLocation(game.Location{X: 4000, Y: 3000, Z: 0})
	u.process(p) // anchor
	for i := 0; i < 28; i++ {
		giveItem(p, 1000+i, 1)
	}
	p.SetLocation(game.Location{X: 4003, Y: 3000, Z: 0})
	for tick := 0; tick < metalIntervalTicks+5; tick++ {
		u.process(p)
	}
	if p.Inventory().Contains(886) {
		t.Fatal("gathered into a full inventory")
	}
	p.Inventory().DeleteNumber(1000, 1)
	u.process(p)
	if !p.Inventory().Contains(886) {
		t.Fatal("did not gather on the first tick with room after the interval")
	}
}

// --- WornVariants ------------------------------------------------------------------

// TestWornVariantSwap mirrors upstream's swap test, extended to
// the trimmed Agility pair and the login bank pass.
func TestWornVariantSwap(t *testing.T) {
	ensureMaxTables(t)
	u := newWornUnitFromPairs(nil, [][2]int{
		{maxCapeID, maxWornID},
		{testAgilityCape, testAgilityWorn},
		{testAgilityTrim, testAgilityTrimW},
	})
	p := newCapeTestPlayer()
	equipCape(p, maxCapeID)
	giveItem(p, testAgilityWorn, 1)
	giveItem(p, testAgilityTrimW, 1)
	u.normalise(p)
	if got := p.Equipment().ItemAt(game.CapeSlot).ID(); got != maxWornID {
		t.Fatalf("cape slot = %d, want worn max %d", got, maxWornID)
	}
	if !p.Inventory().Contains(testAgilityCape) || !p.Inventory().Contains(testAgilityTrim) {
		t.Fatalf("inventory = %v, want plain agility capes back", heldIDs(p))
	}
	// Idempotent: a second pass (the equipment:changed re-entry)
	// changes nothing.
	u.normalise(p)
	if got := p.Equipment().ItemAt(game.CapeSlot).ID(); got != maxWornID {
		t.Fatalf("cape slot after second pass = %d, want %d", got, maxWornID)
	}

	// Unequipping gives the plain cape back: worn id in inventory
	// normalises to the item id, plain agility in the slot becomes
	// its worn id.
	equipCape(p, testAgilityCape)
	giveItem(p, maxWornID, 1)
	u.normalise(p)
	if got := p.Equipment().ItemAt(game.CapeSlot).ID(); got != testAgilityWorn {
		t.Fatalf("cape slot = %d, want worn agility %d", got, testAgilityWorn)
	}
	if !p.Inventory().Contains(maxCapeID) {
		t.Fatalf("inventory = %v, want plain max cape back", heldIDs(p))
	}

	// Login also cleans the banks.
	p.Bank(0).Adds(testAgilityWorn, 1)
	p.Bank(1).Adds(maxWornID, 1)
	u.normaliseOnLogin(p)
	if !p.Bank(0).Contains(testAgilityCape) || !p.Bank(1).Contains(maxCapeID) {
		t.Fatal("bank worn ids not normalised on login")
	}
}
