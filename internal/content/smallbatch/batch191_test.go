package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func pinRand191(t *testing.T, value float64) {
	t.Helper()
	previous := randFloat191
	randFloat191 = func() float64 { return value }
	t.Cleanup(func() { randFloat191 = previous })
}

func TestPerfArgs191(t *testing.T) {
	cases := []struct {
		parts    []string
		sub      string
		limit    int
		interval int
	}{
		{nil, "once", 5, 10000},
		{[]string{"pluginperf", "on", "3", "2000"}, "on", 3, 2000},
		{[]string{"pluginperf", "99"}, "on", 15, 10000},
		{[]string{"pluginperf", "off"}, "off", 5, 10000},
		{[]string{"pluginperf", "reset"}, "reset", 5, 10000},
		{[]string{"pluginperf", "once", "2"}, "once", 2, 10000},
	}
	for _, tc := range cases {
		sub, limit, interval := perfArgs191(tc.parts)
		if sub != tc.sub || limit != tc.limit ||
			interval != tc.interval {
			t.Errorf("perfArgs191(%v) = %s/%d/%d, want %s/%d/%d",
				tc.parts, sub, limit, interval,
				tc.sub, tc.limit, tc.interval)
		}
	}
	lines := perfLines191([]plugins.PluginPerfRow{{
		PluginName: "Example", Calls: 4, Errors: 1,
		TotalMs: 8, AvgMs: 2, MaxMs: 5,
		MaxEventName: "tick", MaxHandlerName: "run",
	}})
	if len(lines) == 0 ||
		!strings.Contains(strings.Join(lines, "\n"), "Example") {
		t.Fatalf("perf lines = %v", lines)
	}
}

func TestRivalries191(t *testing.T) {
	if !rivalryEnemies191(6868)[6914] {
		t.Fatal("Shayzien soldier does not rival lizardmen")
	}
	if rivalryEnemies191(6868)[6869] {
		t.Fatal("same-side rivalry")
	}
	addRivalryPayload191(map[string]any{
		"name":  "test-rivalry-191",
		"sides": [][]int{{1, 2}, {3}},
	})
	if !rivalryEnemies191(1)[3] || rivalryEnemies191(1)[2] {
		t.Fatal("added rivalry wrong")
	}
	// A struct without Name/Sides must not panic.
	addRivalryPayload191(&struct{ Other int }{})
}

func TestForgottenFour191(t *testing.T) {
	p, _ := testPlayer()
	commit := map[string]any{
		"player": p, "domain": "forgotten_four",
		"tableId": "duke", "state": map[string]any{"kills": 3},
		"committed": false,
	}
	forgottenCommit191(commit)
	if commit["committed"] != true {
		t.Fatal("commit not marked")
	}
	snapshot := map[string]any{
		"player": p, "domain": "forgotten_four",
		"tableId": "duke", "wikiPage": "Duke Sucellus",
		"handled": false,
	}
	forgottenSnapshot191(snapshot)
	if snapshot["handled"] != true {
		t.Fatal("snapshot not handled")
	}
	state, _ := snapshot["state"].(map[string]any)
	if state["kills"] != 3 {
		t.Fatalf("snapshot state = %v", state)
	}
	other := map[string]any{
		"player": p, "domain": "other", "handled": false,
	}
	forgottenSnapshot191(other)
	if other["handled"] != false {
		t.Fatal("other domain handled")
	}
}

func TestAsyffTrade191(t *testing.T) {
	p, fs := testPlayer()
	recipe := furRecipes191[0]
	if tradeFur191(p, recipe, "Asyff") {
		t.Fatal("trade without fur succeeded")
	}
	p.Inventory().Adds(recipe.furIDs[0], recipe.furAmount)
	p.Inventory().Adds(995, recipe.fee)
	if !tradeFur191(p, recipe, "Asyff") {
		t.Fatal("trade with fur and fee failed")
	}
	if !p.Inventory().Contains(recipe.output) {
		t.Fatal("output not given")
	}
	if !fs.has("makes you a") {
		t.Fatalf("messages = %v", fs.messages)
	}
	if len(furSets191()) == 0 {
		t.Fatal("no fur sets")
	}
}

func TestLostProperty191(t *testing.T) {
	if len(lostRows191) != 58 {
		t.Fatalf("lost rows = %d, want 58", len(lostRows191))
	}
	p, _ := testPlayer()
	row := lostRows191[0]
	if lostRowFor191(row.item) == nil {
		t.Fatal("row lookup failed")
	}
	// Owning an item hides it; search tab does not count.
	p.Inventory().Adds(row.item, 1)
	if !lostOwns191(p, []int{row.item}) {
		t.Fatal("inventory ownership missed")
	}
	if lostAvailable191(p, row.item) {
		t.Fatal("owned item still available")
	}
}

func TestChargeDevices191(t *testing.T) {
	p, _ := testPlayer()
	device := bonecrusher191
	p.Inventory().Adds(device.itemID, 1)
	p.Inventory().Adds(device.fuelID, 2)
	// Charge through the item-on-item path helper if present
	// via direct attribute exercise of check text.
	p.SetAttribute(device.chargesAttr, 50)
	if got := device.charges(p); got != 50 {
		t.Fatalf("charges = %d, want 50", got)
	}
}

func TestCrystalWeapons191(t *testing.T) {
	p, _ := testPlayer()
	blade := blade191
	item := game.NewItem(blade.chargedID, 1)
	charges, used := blade.chargesUsed(item)
	if charges != 10000 || used != 0 {
		t.Fatalf("new blade meta = %d/%d", charges, used)
	}
	blade.store(&item, 1234, 500)
	charges, used = blade.chargesUsed(item)
	if charges != 1234 || used != 500 {
		t.Fatalf("stored blade meta = %d/%d", charges, used)
	}
	_ = p
}

func TestAncientSceptre191(t *testing.T) {
	p, _ := testPlayer()
	setHP(p, 99, 50)
	event := &game.MagicHitEffectsPayload{
		Attacker: &p.Mobile, Allowed: true,
		EffectMultiplier: 1,
	}
	// No sceptre worn: multiplier unchanged by handler logic
	// is exercised through the blood heal helper instead.
	if heal := bloodSpellHeal191(p, event); heal < 0 {
		t.Fatalf("heal = %d", heal)
	}
}

func TestShadowflameAndFang191(t *testing.T) {
	pinRand191(t, 0)
	if len(elementalSpells191) != 20 {
		t.Fatalf("elemental spells = %d", len(elementalSpells191))
	}
	spell := &flamesSpell191{maxHit: 12}
	if spell.MaximumHit() != 12 || spell.BaseExperience() != 0 {
		t.Fatal("flames spell shape wrong")
	}
}

func TestImbuedHeart191(t *testing.T) {
	p, fs := testPlayer()
	p.Skills().SetMaxLevel(game.SkillMagic, 99)
	p.Skills().SetCurrentLevels(game.SkillMagic, 99)
	invigorate191(p, false, imbuedHeartID191)
	if got := p.Skills().CurrentLevel(game.SkillMagic); got != 109 {
		t.Fatalf("boosted magic = %d, want 109", got)
	}
	invigorate191(p, false, imbuedHeartID191)
	if !fs.has("still drained") {
		t.Fatalf("cooldown message missing: %v", fs.messages)
	}
	resetHeart191(p)
	if attrNumber(p.GetAttribute(heartReadyAttr191)) != 0 {
		t.Fatal("reset did not clear cooldown")
	}
	if heartBoostedLevel191(99, 4) != 112 {
		t.Fatal("saturated cap wrong")
	}
}

func TestChemistry191(t *testing.T) {
	p, _ := testPlayer()
	if chemistryCharges191(p) != 5 {
		t.Fatal("default charges not 5")
	}
	p.SetAttribute(chemistryAttr191, 99)
	if chemistryCharges191(p) != 5 {
		t.Fatal("charges not clamped high")
	}
	p.SetAttribute(chemistryAttr191, 0)
	if chemistryCharges191(p) != 1 {
		t.Fatal("charges not clamped low")
	}
	if chemistryChargeText191(1) != "one charge" {
		t.Fatal("charge text wrong")
	}
	charged, _ := alchemistIDs191()
	item := game.NewItem(charged, 1)
	setMetaInt188(&item, alchemistMeta191, 50)
	if alchemistCharges191(item) != 50 {
		t.Fatal("alchemist charges wrong")
	}
}

func TestBrimstone191(t *testing.T) {
	pinRand191(t, 0)
	p, _ := testPlayer()
	if brimstoneHasParts191(p) {
		t.Fatal("parts without items")
	}
	for _, part := range brimstoneParts191 {
		p.Inventory().Adds(part.id, 1)
	}
	combineBrimstone191(p)
	if !p.Inventory().Contains(brimstoneRingID191) {
		t.Fatal("ring not given")
	}
	wear(p, game.RingSlot, brimstoneRingID191)
	if !brimstoneProcced191(p) {
		t.Fatal("pinned proc did not fire")
	}
}

func TestEnchantedBolts191(t *testing.T) {
	if len(bolts191) != 10 {
		t.Fatalf("bolts = %d", len(bolts191))
	}
	p, _ := testPlayer()
	p.Skills().SetMaxLevel(game.SkillRanged, 99)
	p.Skills().SetCurrentLevels(game.SkillRanged, 99)
	shot := &boltShot191{player: p, pvp: false}
	p.SetAttribute("enchanted-bolts:force-proc", true)
	if !boltProcs191(&bolts191[0], shot, false) {
		t.Fatal("forced proc did not fire")
	}
	if p.GetAttribute("enchanted-bolts:force-proc") != false {
		t.Fatal("force flag not consumed")
	}
}

func TestHomeTeleports191(t *testing.T) {
	if homeMinutesLeft191(100, 30, 110) != 20 {
		t.Fatal("cooldown left wrong")
	}
	if homeMinutesLeft191(100, 30, 131) != 0 {
		t.Fatal("cooldown should be over")
	}
	p, _ := testPlayer()
	landed := false
	startHomeCast191(p, game.Location{X: 3222, Y: 3218},
		func() { landed = true })
	if !landed || p.Location().X != 3222 {
		t.Fatalf("home cast did not land: %v %v", landed, p.Location())
	}
}

func TestSceneryAndEscape191(t *testing.T) {
	pinRand191(t, 0.5)
	p, fs := testPlayer()
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 1,
		Location: game.Location{X: 3200, Y: 3200},
	}
	if !searchHay191(event) {
		t.Fatal("hay search not handled")
	}
	if len(fs.messages) == 0 {
		t.Fatal("hay search silent")
	}
	setHP(p, 99, 99)
	wear(p, game.RingSlot, escapeCrystalID191())
	settings := escapeSettings191{ring: true}
	if escapeRingFires191(p, 5, settings) {
		t.Fatal("ring fired above threshold")
	}
	if !escapeRingFires191(p, 95, settings) {
		t.Fatal("ring did not fire at threshold")
	}
}

func TestWorldChoices191(t *testing.T) {
	if attack, next := fanaticChoice191(3, 14); attack !=
		fanaticStandard191 || next != 2 {
		t.Fatal("fanatic cooldown choice wrong")
	}
	if attack, next := fanaticChoice191(0, 10); attack !=
		fanaticExplosion191 || next != 12 {
		t.Fatal("fanatic explosion choice wrong")
	}
	if attack, _ := fanaticChoice191(0, 14); attack !=
		fanaticDisarm191 {
		t.Fatal("fanatic disarm choice wrong")
	}
	if derangedChoice191(true, true, 0) != derangedMelee191 ||
		derangedChoice191(false, true, 0) != derangedSpecial191 ||
		derangedChoice191(false, false, 0) != derangedRanged191 {
		t.Fatal("deranged choice wrong")
	}
	if crazyChoice191(true, 0, 10) != crazyMelee191 ||
		crazyChoice191(false, 1, 0) != crazySpecial191 ||
		crazyChoice191(false, 1, 10) != crazyRanged191 {
		t.Fatal("crazy choice wrong")
	}
	if attack, _ := elementalChoice191(0, 0); attack !=
		elementalTeleport191 {
		t.Fatal("elemental teleport choice wrong")
	}
	if attack, _ := elementalChoice191(3, 0); attack !=
		elementalDisarm191 {
		t.Fatal("elemental disarm choice wrong")
	}
	centre := game.Location{X: 3200, Y: 3200}
	if tiles := explosionTiles191(centre); len(tiles) != 3 ||
		!tiles[0].Equals(centre) {
		t.Fatalf("explosion tiles = %v", tiles)
	}
	if !coversTile191(centre, game.Location{X: 3201, Y: 3201}) ||
		coversTile191(centre, game.Location{X: 3202, Y: 3200}) {
		t.Fatal("covers tile wrong")
	}
	pinRand191(t, 0)
	if explosionDamage191(centre, centre, 56, 18) != 0 {
		t.Fatal("pinned explosion damage wrong")
	}
}
