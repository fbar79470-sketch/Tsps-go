// Agility dispenser table tests: the transcribed rows
// round-trip through Load, resolve against the real
// rev-242 cache, and the redeem/tier lookups answer as
// TS's do.
package agilitydispenser

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
)

const seedCachePath = "/home/hatch/smoke27/seed-root/caches/osrs-242_2026-11-03"

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id (the ralosrise fixture
// precedent), plus the noted forms the tier rows resolve
// (unnoted id + 50000).
type fixtureResolver struct {
	objs    map[string]int
	locs    map[string]int
	varbits map[string]int
	notes   map[int]int
}

func newFixtureResolver() fixtureResolver {
	r := fixtureResolver{
		objs: map[string]int{ticketGameval: 29460},
		locs: map[string]int{lapStartGameval: 23104},
		varbits: map[string]int{
			depositVarbitGameval:        8001,
			rewardVarbitGameval:         8002,
			ticketVarbitGameval:         8003,
			paymentWarningVarbitGameval: 8004,
			streakVarbitGameval:         8005,
		},
		notes: make(map[int]int),
	}
	for _, tier := range tierRows {
		for _, resource := range tier.Resources {
			r.notes[resource.ID] = resource.ID + 50000
		}
		for _, armour := range tier.Armour {
			r.notes[armour.ID] = armour.ID + 50000
		}
	}
	return r
}

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}

func (r fixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.locs[name]
	return id, ok, nil
}

func (r fixtureResolver) VarbitID(name string) (int, bool, error) {
	id, ok := r.varbits[name]
	return id, ok, nil
}

func (r fixtureResolver) NoteID(id int) (int, bool) {
	noteID, ok := r.notes[id]
	if !ok {
		return -1, false
	}
	return noteID, true
}

// loadFixtureTables loads the tables over the fixture
// resolver.
func loadFixtureTables(t *testing.T) *Tables {
	t.Helper()
	tables, err := Load(newFixtureResolver())
	if err != nil {
		t.Fatalf("Load(fixture) = %v", err)
	}
	return tables
}

// TestTablesRoundTrip: the transcribed rows survive Load
// intact — ids, redeem rows, tiers with noted forms, and
// the extra weights (the TS test's extra/tiers weight
// assertions).
func TestTablesRoundTrip(t *testing.T) {
	tables := loadFixtureTables(t)
	if tables.TicketID != 29460 || tables.LapStartID != 23104 {
		t.Errorf("ticket/lapStart = %d/%d, want 29460/23104", tables.TicketID, tables.LapStartID)
	}
	if tables.DepositVarbit != 8001 || tables.RewardVarbit != 8002 || tables.TicketVarbit != 8003 ||
		tables.PaymentWarningVarbit != 8004 || tables.StreakVarbit != 8005 {
		t.Errorf("varbits = %d/%d/%d/%d/%d, want 8001..8005",
			tables.DepositVarbit, tables.RewardVarbit, tables.TicketVarbit, tables.PaymentWarningVarbit, tables.StreakVarbit)
	}
	if len(tables.Redeem) != 4 {
		t.Fatalf("redeem rows = %d, want 4", len(tables.Redeem))
	}
	for i, want := range redeemRows {
		if tables.Redeem[i] != want {
			t.Errorf("redeem[%d] = %+v, want %+v", i, tables.Redeem[i], want)
		}
	}
	if len(tables.Tiers) != 4 {
		t.Fatalf("tiers = %d, want 4", len(tables.Tiers))
	}
	wantFrom := []int{1, 16, 31, 61}
	for i, tier := range tables.Tiers {
		if tier.From != wantFrom[i] {
			t.Errorf("tier[%d].From = %d, want %d", i, tier.From, wantFrom[i])
		}
		row := tierRows[i]
		if len(tier.Resources) != len(row.Resources) || len(tier.Armour) != len(row.Armour) {
			t.Errorf("tier[%d] rows = %d/%d, want %d/%d", i, len(tier.Resources), len(tier.Armour), len(row.Resources), len(row.Armour))
			continue
		}
		for j, resource := range tier.Resources {
			want := row.Resources[j]
			if resource.NotedID != want.ID+50000 || resource.Low != want.Low || resource.High != want.High || resource.Weight != want.Weight {
				t.Errorf("tier[%d].resources[%d] = %+v, want noted %d [%d,%d] w%d", i, j, resource, want.ID+50000, want.Low, want.High, want.Weight)
			}
		}
		for j, armour := range tier.Armour {
			want := row.Armour[j]
			if armour.NotedID != want.ID+50000 || armour.Weight != want.Weight {
				t.Errorf("tier[%d].armour[%d] = %+v, want noted %d w%d", i, j, armour, want.ID+50000, want.Weight)
			}
		}
	}
	// The TS weights assertions: extra 5/5/5/1, tier-1
	// resources 8/8/8/7.
	weights := make([]int, len(tables.Extra))
	for i, extra := range tables.Extra {
		weights[i] = extra.Weight
	}
	if len(weights) != 4 || weights[0] != 5 || weights[1] != 5 || weights[2] != 5 || weights[3] != 1 {
		t.Errorf("extra weights = %v, want [5 5 5 1]", weights)
	}
	for i, want := range []int{8, 8, 8, 7} {
		if got := tables.Tiers[0].Resources[i].Weight; got != want {
			t.Errorf("tier1 resource[%d] weight = %d, want %d", i, got, want)
		}
	}
	// Constants (agility-dispenser.json scalars).
	if Fee != 150000 || CoinsID != 995 || ClueID != 2801 || ClueChance != 40 || LogoutStreakLoss != 10 || RedeemSound != 2655 {
		t.Errorf("constants = fee %d coins %d clue %d/%d loss %d sound %d", Fee, CoinsID, ClueID, ClueChance, LogoutStreakLoss, RedeemSound)
	}
	if len(LootingBagIDs) != 2 || LootingBagIDs[0] != 11941 || LootingBagIDs[1] != 22586 {
		t.Errorf("looting bags = %v, want [11941 22586]", LootingBagIDs)
	}
	if CourseMinX != 2988 || CourseMaxX != 3009 || CourseMinY != 3931 || CourseMaxY != 3966 {
		t.Errorf("course = x %d..%d y %d..%d", CourseMinX, CourseMaxX, CourseMinY, CourseMaxY)
	}
}

// TestMessagesRoundTrip: all 19 messages are transcribed
// and their placeholders fill.
func TestMessagesRoundTrip(t *testing.T) {
	if len(messages) != 19 {
		t.Errorf("messages = %d, want 19 (agility-dispenser.json:51-71)", len(messages))
	}
	checks := []struct {
		key    string
		values map[string]any
		want   string
	}{
		{"streak", map[string]any{"streak": 7}, "Your Wilderness Agility reward streak is: <col=ff0000>7</col>"},
		{"needLap", nil, "You need to complete one full lap to receive a ticket and pay 150,000 coins to receive a reward after each lap."},
		{"ticket", nil, "You received <col=ef1020>a Wilderness agility ticket</col> from the Agility dispenser."},
		{"noBag", nil, "You must have an open looting bag in your inventory before trying to claim loot."},
		{"bagFull", nil, "You must have free space in your looting bag before trying to claim loot."},
		{"awarded", map[string]any{"a": 4, "first": "Blighted anglerfish", "b": 1, "second": "Steel platebody"}, "You have been awarded <col=ef1020>4 x Blighted anglerfish</col> and <col=ef1020>1 x Steel platebody</col> from the Agility dispenser."},
		{"awardedExtra", map[string]any{"a": 4, "first": "Blighted anglerfish", "b": 1, "second": "Steel platebody", "extra": "Blighted karambwan"}, "You have been awarded <col=ef1020>4 x Blighted anglerfish</col> and <col=ef1020>1 x Steel platebody</col>, and an extra <col=ef1020>Blighted karambwan</col> from the Agility dispenser."},
		{"payPrompt", nil, "Do you want to pay 150,000 coins to receive a reward after each lap?<br>You'll lose your payment if you leave the course."},
		{"yes", nil, "Yes."},
		{"yesNoAsk", nil, "Yes, and don't ask again."},
		{"no", nil, "No."},
		{"paid", nil, "You have paid 150,000 coins to receive a reward after each lap."},
		{"alreadyPaid", nil, "You have already paid 150,000 coins to receive a reward after each lap."},
		{"poor", nil, "You need 150,000 coins to pay to receive additional rewards."},
		{"noSlot", nil, "You need at least 1 free inventory slot before depositing coins."},
		{"bagGiven", nil, "You received <col=ef1020>a Looting bag</col> from the Agility dispenser."},
		{"noTickets", nil, "You do not have any Wilderness agility tickets to redeem."},
		{"redeemOne", map[string]any{"xp": "200"}, "You redeem 1 Wilderness agility ticket and have been awarded 200 Agility XP!"},
		{"redeemMany", map[string]any{"count": 101, "xp": "23,230"}, "You redeem 101 Wilderness agility tickets and have been awarded 23,230 Agility XP!"},
	}
	for _, check := range checks {
		if got := message(check.key, check.values); got != check.want {
			t.Errorf("message(%q) = %q, want %q", check.key, got, check.want)
		}
	}
}

// TestRedeemXP: 200 a ticket to 10, then 210, 220, 230
// (the TS redeemXp assertions).
func TestRedeemXP(t *testing.T) {
	tables := loadFixtureTables(t)
	for count, want := range map[int]int{1: 200, 10: 2000, 11: 2310, 50: 10500, 51: 11220, 100: 22000, 101: 23230, 0: 0} {
		if got := tables.RedeemXP(count); got != want {
			t.Errorf("RedeemXP(%d) = %d, want %d", count, got, want)
		}
	}
}

// TestTierFor: the last tier the streak reaches, else
// the first.
func TestTierFor(t *testing.T) {
	tables := loadFixtureTables(t)
	for streak, want := range map[int]int{0: 1, 1: 1, 15: 1, 16: 16, 30: 16, 31: 31, 60: 31, 61: 61, 500: 61} {
		if got := tables.TierFor(streak); got == nil || got.From != want {
			t.Errorf("TierFor(%d) = %v, want from %d", streak, got, want)
		}
	}
}

// TestLoadFailsClosed: an unknown gameval or a missing
// noted form fails Load with the name listed.
func TestLoadFailsClosed(t *testing.T) {
	r := newFixtureResolver()
	delete(r.objs, ticketGameval)
	if _, err := Load(r); err == nil || !strings.Contains(err.Error(), ticketGameval) {
		t.Errorf("Load(missing ticket) = %v, want failure naming it", err)
	}
	r = newFixtureResolver()
	delete(r.varbits, streakVarbitGameval)
	if _, err := Load(r); err == nil || !strings.Contains(err.Error(), streakVarbitGameval) {
		t.Errorf("Load(missing streak varbit) = %v, want failure naming it", err)
	}
	r = newFixtureResolver()
	delete(r.notes, 1113)
	if _, err := Load(r); err == nil || !strings.Contains(err.Error(), "1113") {
		t.Errorf("Load(missing note for 1113) = %v, want failure naming it", err)
	}
}

// loadRealDefs loads the real rev-242 cache definitions,
// skipping when the seed cache is absent.
func loadRealDefs(t *testing.T) *cache.CacheDefinitions {
	t.Helper()
	store, err := cache.OpenStore(seedCachePath)
	if err != nil {
		t.Skipf("seed cache absent (%v)", err)
	}
	t.Cleanup(func() { store.Close() })
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{
		Name: "osrs-242_2026-11-03", Game: cache.GameOldschool,
		Environment: "live", Revision: 242, Timestamp: "2026-11-03",
	}, store)
	if err != nil {
		t.Fatalf("NewCacheDefinitionsFromStore: %v", err)
	}
	return defs
}

// TestLoadFromCacheReal: every gameval resolves in rev
// 242, the ticket lands on the TS test's 29460, and each
// noted form pairs back to its unnoted item.
func TestLoadFromCacheReal(t *testing.T) {
	defs := loadRealDefs(t)
	tables, err := LoadFromCache(defs)
	if err != nil {
		t.Fatalf("LoadFromCache: %v", err)
	}
	if tables.TicketID != 29460 {
		t.Errorf("ticket = %d, want 29460 (TS test TICKET)", tables.TicketID)
	}
	if tables.LapStartID <= 0 {
		t.Errorf("lapStart loc = %d, want a real loc id", tables.LapStartID)
	}
	varbits := []int{tables.DepositVarbit, tables.RewardVarbit, tables.TicketVarbit, tables.PaymentWarningVarbit, tables.StreakVarbit}
	seen := make(map[int]bool)
	for _, id := range varbits {
		if id <= 0 || seen[id] {
			t.Errorf("varbit ids = %v, want five distinct positive ids", varbits)
			break
		}
		seen[id] = true
	}
	for i, tier := range tables.Tiers {
		for j, resource := range tier.Resources {
			note := defs.GetItem(resource.NotedID)
			if note == nil || note.NoteTemplate == -1 || note.Note != tierRows[i].Resources[j].ID {
				t.Errorf("tier %d resource %d: noted %d does not pair back to %d", i, j, resource.NotedID, tierRows[i].Resources[j].ID)
			}
		}
		for j, armour := range tier.Armour {
			note := defs.GetItem(armour.NotedID)
			if note == nil || note.NoteTemplate == -1 || note.Note != tierRows[i].Armour[j].ID {
				t.Errorf("tier %d armour %d: noted %d does not pair back to %d", i, j, armour.NotedID, tierRows[i].Armour[j].ID)
			}
		}
	}
	// The dispenser loc resolves under its display name:
	// the object hooks register by name, so the cache loc
	// must carry it.
	dispenserLoc, ok, err := defs.GetLocId("wildy_agility_pillar")
	if err != nil || !ok {
		t.Fatalf("GetLocId(wildy_agility_pillar) = %d, %v, %v", dispenserLoc, ok, err)
	}
	if loc := defs.GetObject(dispenserLoc); loc == nil || loc.Name != "Agility dispenser" {
		t.Errorf("dispenser loc name = %v, want Agility dispenser", loc)
	}
}
