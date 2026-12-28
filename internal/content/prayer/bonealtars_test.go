// BoneAltars behaviour tests (fixtures only, no live
// server), mirroring server/tests/bone-altars.test.cjs:
// the spare boundaries, the one-per-cycle guard, the 4-tick
// repeat with the manual re-click, same-kind-only repeats,
// the burner-expiry scale drop, the level gate, the
// strictness rules, and the graphic tile (including the
// turned footprint of the real Chaos altar, dir 3). XP
// assertions carry Go's tenths truncation: Chaos bones 15,
// superior 525, gilded 11/13/15.
package prayer

import (
	"io"
	"log"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// ---- fixtures ----

// baFakeDef is a plugins.ObjectDefinition with a footprint
// and interactions.
type baFakeDef struct {
	id           int
	sizeX, sizeY int
	interactions []string
}

func (d baFakeDef) ID() int                { return d.id }
func (d baFakeDef) Name() string           { return "" }
func (d baFakeDef) SizeX() int             { return d.sizeX }
func (d baFakeDef) SizeY() int             { return d.sizeY }
func (d baFakeDef) BlockingMask() int      { return 0 }
func (d baFakeDef) Interactions() []string { return d.interactions }
func (d baFakeDef) IsClippedDecoration() bool {
	return false
}

// baHarness wires a BoneAltars instance to a Prayer
// instance over fixture tables: "prayer:bone" answers from
// the Prayer tables, "bone-altars:offering" and
// "skills:action-interval" answer through the test's
// answerers when set.
type baHarness struct {
	b              *boneAltars
	pr             *prayer
	cycle          int64
	tasks          *game.TaskManager
	offeringAnswer func(*BoneAltarsOfferingRequest)
	intervalAnswer func(*skillactions.ActionIntervalPayload)
	defs           map[int]baFakeDef
}

func newBAHarness(t *testing.T) *baHarness {
	t.Helper()
	h := &baHarness{
		pr:    newPrayer(),
		tasks: game.NewTaskManager(),
		defs:  make(map[int]baFakeDef),
	}
	h.pr.tables = loadFixtureTables(t)
	h.b = newBoneAltars()
	h.b.tables = loadBAFixtureTables(t)
	h.b.tasks = h.tasks
	h.b.cycleFunc = func() int64 { return h.cycle }
	h.b.definitionFor = func(id int, player *game.Player) plugins.ObjectDefinition {
		if def, ok := h.defs[id]; ok {
			return def
		}
		return nil
	}
	h.b.emit = func(name string, payload any) {
		switch name {
		case BoneEventName:
			h.pr.boneRequest(payload)
		case BoneAltarsOfferingEventName:
			if h.offeringAnswer != nil {
				if req, ok := payload.(*BoneAltarsOfferingRequest); ok {
					h.offeringAnswer(req)
				}
			}
		case skillactions.ActionIntervalEventName:
			if h.intervalAnswer != nil {
				if req, ok := payload.(*skillactions.ActionIntervalPayload); ok {
					h.intervalAnswer(req)
				}
			}
		}
	}
	// The Chaos altar: 2x1, Pray-at (rev-242 probe).
	h.defs[baFixtureChaosLocID] = baFakeDef{id: baFixtureChaosLocID, sizeX: 2, sizeY: 1, interactions: []string{"Pray-at"}}
	return h
}

// runTicks advances the world cycle and ticks the tasks,
// as the upstream runTicks does (cycle++ then task.tick()).
func (h *baHarness) runTicks(n int) {
	for i := 0; i < n; i++ {
		h.cycle++
		h.tasks.Process(h.cycle)
	}
}

// scriptedRand returns the values in order, repeating the
// last when exhausted.
func scriptedRand(values ...float64) func() float64 {
	i := 0
	return func() float64 {
		v := values[len(values)-1]
		if i < len(values) {
			v = values[i]
		}
		i++
		return v
	}
}

func constRand(v float64) func() float64 {
	return func() float64 { return v }
}

var chaosAltarTile = game.Location{X: 2947, Y: 3820, Z: 0}

// chaosObject is the Chaos altar loc at its tile, dir 3
// (the rev-242 placement: turned, so the 2x1 footprint
// reads 1x2).
func chaosObject() *game.GameObject {
	return game.NewGameObject(baFixtureChaosLocID, chaosAltarTile, 10, 3, nil)
}

// baPlayer is a player standing west of the Chaos altar at
// Prayer 99.
func baPlayer(name string) (*game.Player, *fakeSession) {
	p, sess := newTestPlayer(name)
	p.SetLocation(game.Location{X: 2946, Y: 3820, Z: 0})
	setLevel(p, game.SkillPrayer, 99)
	return p, sess
}

func chaosUse(p *game.Player, itemID int) *plugins.ItemOnObjectEvent {
	return &plugins.ItemOnObjectEvent{
		Player: p, Object: chaosObject(), ObjectID: baFixtureChaosLocID,
		ItemID: itemID, Location: chaosAltarTile,
	}
}

func wearZealot(p *game.Player, pieces ...string) {
	slots := map[string]int{
		"shades_prayer_helm":   game.HeadSlot,
		"shades_prayer_top":    game.BodySlot,
		"shades_prayer_bottom": game.LegSlot,
		"shades_prayer_boots":  game.FeetSlot,
	}
	for _, piece := range pieces {
		p.Equipment().Set(slots[piece], game.NewItem(baFixtureZealotID(piece), 1))
	}
}

func wearFullZealot(p *game.Player) {
	wearZealot(p, boneAltarsZealotPieces...)
}

// houseAltar is a house-style altar whose scale/message the
// test can move mid-batch (the burner-expiry shape).
type houseAltar struct {
	scale   float64
	message string
	gone    bool
}

func (h *houseAltar) altar() *BoneAltar {
	return &BoneAltar{
		Blessing: func(bone *BoneRow) *Blessing {
			if h.gone {
				return nil
			}
			return &Blessing{Scale: h.scale, Message: h.message}
		},
	}
}

func offerRequest(p *game.Player, altar *BoneAltar, itemID int) *BoneAltarsOfferRequest {
	return &BoneAltarsOfferRequest{
		Player: p, Object: chaosObject(), ObjectID: baFixtureChaosLocID,
		Location: chaosAltarTile, ItemID: itemID, Altar: altar,
	}
}

// ---- metadata ----

func TestBoneAltarsPluginMetadata(t *testing.T) {
	if BoneAltarsPlugin.Name != "BoneAltars" {
		t.Errorf("Name = %q, want BoneAltars", BoneAltarsPlugin.Name)
	}
	want := "Offering bones on altars, including the Chaos Temple altar's boosted Prayer XP and house altars, repeating while bones last."
	if BoneAltarsPlugin.Description != want {
		t.Errorf("Description = %q, want %q", BoneAltarsPlugin.Description, want)
	}
	if !BoneAltarsPlugin.Members {
		t.Error("Members = false, want true (BoneAltars.plugin.js members: true)")
	}
}

// ---- spare rolls ----

func TestSparedBoundaries(t *testing.T) {
	h := newBAHarness(t)
	p, _ := baPlayer("spare")
	altar := h.b.tables.altarAt(baFixtureChaosLocID, chaosAltarTile)

	// The altar spares half: 0.49 keeps, 0.5 does not.
	h.b.randFloat = scriptedRand(0.49)
	if got := h.b.spared(p, altar); got != "altar" {
		t.Errorf("spared(0.49) = %q, want altar", got)
	}
	h.b.randFloat = scriptedRand(0.5, 0.99)
	if got := h.b.spared(p, altar); got != "" {
		t.Errorf("spared(0.5) = %q, want none", got)
	}
	// The full Zealot's robes roll 1.25% a piece (5%):
	// 0.049 keeps, 0.05 does not.
	wearFullZealot(p)
	if got := h.b.zealotPieces(p); got != 4 {
		t.Fatalf("zealotPieces(full) = %d, want 4", got)
	}
	h.b.randFloat = scriptedRand(0.9, 0.049)
	if got := h.b.spared(p, altar); got != "robes" {
		t.Errorf("spared(robes 0.049) = %q, want robes", got)
	}
	h.b.randFloat = scriptedRand(0.9, 0.05)
	if got := h.b.spared(p, altar); got != "" {
		t.Errorf("spared(robes 0.05) = %q, want none", got)
	}
	// One piece: 1.25%.
	p2, _ := baPlayer("spare1")
	wearZealot(p2, "shades_prayer_helm")
	p2.Equipment().Set(game.WeaponSlot, game.NewItem(1511, 1))
	if got := h.b.zealotPieces(p2); got != 1 {
		t.Fatalf("zealotPieces(helm+logs) = %d, want 1", got)
	}
	h.b.randFloat = scriptedRand(0.9, 0.012)
	if got := h.b.spared(p2, altar); got != "robes" {
		t.Errorf("spared(1 piece 0.012) = %q, want robes", got)
	}
	h.b.randFloat = scriptedRand(0.9, 0.0125)
	if got := h.b.spared(p2, altar); got != "" {
		t.Errorf("spared(1 piece 0.0125) = %q, want none", got)
	}
	// The altar's spare wins over the robes (one draw).
	h.b.randFloat = scriptedRand(0.1)
	if got := h.b.spared(p, altar); got != "altar" {
		t.Errorf("spared(altar wins) = %q, want altar", got)
	}
}

// ---- graphic tile ----

func TestGraphicTile(t *testing.T) {
	h := newBAHarness(t)
	p, _ := baPlayer("tile")
	at := func(x, y int) game.Location {
		p.SetLocation(game.Location{X: x, Y: y, Z: 0})
		return h.b.graphicTile(p, chaosObject())
	}
	// Dir 3 turns the 2x1 footprint to 1x2: x clamps to
	// 2947, y spans 3820-3821.
	cases := []struct{ px, py, wantX, wantY int }{
		{2950, 3821, 2947, 3821},
		{2946, 3819, 2947, 3820},
		{2948, 3825, 2947, 3821},
		{2947, 3820, 2947, 3820},
	}
	for _, c := range cases {
		if got := at(c.px, c.py); got.X != c.wantX || got.Y != c.wantY || got.Z != 0 {
			t.Errorf("graphicTile dir3 player (%d,%d) = %v, want (%d,%d,0)", c.px, c.py, got, c.wantX, c.wantY)
		}
	}
	// Unturned (face 0, the upstream test's shape): the
	// graphic plays on the altar tile nearest the player.
	flat := game.NewGameObject(baFixtureChaosLocID, chaosAltarTile, 10, 0, nil)
	p.SetLocation(game.Location{X: 2950, Y: 3821, Z: 0})
	if got := h.b.graphicTile(p, flat); got.X != 2948 || got.Y != 3820 {
		t.Errorf("graphicTile face0 (2950,3821) = %v, want (2948,3820)", got)
	}
	p.SetLocation(game.Location{X: 2946, Y: 3819, Z: 0})
	if got := h.b.graphicTile(p, flat); got.X != 2947 || got.Y != 3820 {
		t.Errorf("graphicTile face0 (2946,3819) = %v, want (2947,3820)", got)
	}
	// Face 2 is unturned; face 1 turns like face 3.
	face2 := game.NewGameObject(baFixtureChaosLocID, chaosAltarTile, 10, 2, nil)
	p.SetLocation(game.Location{X: 2950, Y: 3821, Z: 0})
	if got := h.b.graphicTile(p, face2); got.X != 2948 || got.Y != 3820 {
		t.Errorf("graphicTile face2 (2950,3821) = %v, want (2948,3820)", got)
	}
	face1 := game.NewGameObject(baFixtureChaosLocID, chaosAltarTile, 10, 1, nil)
	if got := h.b.graphicTile(p, face1); got.X != 2947 || got.Y != 3821 {
		t.Errorf("graphicTile face1 (2950,3821) = %v, want (2947,3821)", got)
	}
	// No definition: a 1x1 footprint on the object's tile.
	h.defs = make(map[int]baFakeDef)
	p.SetLocation(game.Location{X: 2950, Y: 3821, Z: 0})
	if got := h.b.graphicTile(p, chaosObject()); got.X != 2947 || got.Y != 3820 {
		t.Errorf("graphicTile no def = %v, want (2947,3820)", got)
	}
	// Nil object: the player's tile.
	if got := h.b.graphicTile(p, nil); got.X != 2950 || got.Y != 3821 {
		t.Errorf("graphicTile nil object = %v, want the player tile", got)
	}
}

// ---- Chaos altar offering ----

func TestChaosOfferingLoop(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99) // no spares
	p, sess := baPlayer("chaos")
	bones := fixtureID("bones")
	give(p, bones, 3)

	ev := chaosUse(p, bones)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("chaos use unhandled, want handled")
	}
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after first offering = %d, want 15 (45 tenths x 3.5, truncated)", got)
	}
	if got := countItem(p, bones); got != 2 {
		t.Errorf("bones after first offering = %d, want 2", got)
	}
	if !sess.hasTyped(spamChatType, "The gods accept your offering.") {
		t.Errorf("typed = %v, want the offering line", sess.typed)
	}
	if !sess.hasSound(958) {
		t.Errorf("sounds = %v, want 958", sess.sounds)
	}
	if anim := p.Animation(); anim == nil || anim.ID != baFixtureSeqID {
		t.Errorf("animation = %v, want seq %d", anim, baFixtureSeqID)
	}
	if _, ok := h.b.sessions[p]; !ok {
		t.Fatal("no offering session after the use")
	}
	// The repeat lands every 4 ticks.
	h.runTicks(3)
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after 3 ticks = %d, want 15", got)
	}
	h.runTicks(1)
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after 4 ticks = %d, want 30", got)
	}
	h.runTicks(4)
	if got := prayerXP(p); got != 45 {
		t.Errorf("XP after 8 ticks = %d, want 45", got)
	}
	if got := countItem(p, bones); got != 0 {
		t.Errorf("bones after 3 offerings = %d, want 0", got)
	}
	// Out of bones: the loop stops.
	h.runTicks(4)
	if got := prayerXP(p); got != 45 {
		t.Errorf("XP after exhaustion = %d, want 45", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop when the bones run out")
	}
	if p.GetSkill() != nil {
		t.Error("skill slot should clear when the offering stops")
	}
}

func TestChaosOfferingXPTruncation(t *testing.T) {
	// Go truncates the tenths TS keeps (upstream: bones
	// 15.7, bat 18.5, monkey 17.5 at the Chaos altar).
	cases := []struct {
		obj  string
		want int
	}{
		{"bones", 15},
		{"bat_bones", 18},
		{"mm_normal_monkey_bones", 17},
		{"big_bones", 52}, // 150 x 3.5 = 525 tenths -> 52
	}
	for _, c := range cases {
		h := newBAHarness(t)
		h.b.randFloat = constRand(0.99)
		p, _ := baPlayer("xp")
		id := fixtureID(c.obj)
		give(p, id, 1)
		h.b.useBoneOnAltar(chaosUse(p, id))
		if got := prayerXP(p); got != c.want {
			t.Errorf("%s at Chaos altar XP = %d, want %d", c.obj, got, c.want)
		}
	}
}

func TestChaosSpareKeepsBone(t *testing.T) {
	h := newBAHarness(t)
	// First offering: the altar spares (0.49). Second: no
	// spare (0.99 altar roll, 0.99 robes roll).
	h.b.randFloat = scriptedRand(0.49, 0.99, 0.99)
	p, sess := baPlayer("spared")
	bones := fixtureID("bones")
	give(p, bones, 1)

	h.b.useBoneOnAltar(chaosUse(p, bones))
	if got := countItem(p, bones); got != 1 {
		t.Errorf("bones after spared offering = %d, want 1 (kept)", got)
	}
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after spared offering = %d, want 15 (still rewarded)", got)
	}
	if !sess.hasTyped(spamChatType, "The Dark Lord spares your sacrifice but still rewards you for your efforts.") {
		t.Errorf("typed = %v, want the spare line", sess.typed)
	}
	// The kept bone offers again on the repeat.
	h.runTicks(4)
	if got := countItem(p, bones); got != 0 {
		t.Errorf("bones after second offering = %d, want 0", got)
	}
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after second offering = %d, want 30", got)
	}
	if !sess.hasTyped(spamChatType, "The gods accept your offering.") {
		t.Errorf("typed = %v, want the normal line on the unspared offering", sess.typed)
	}
}

func TestOneOfferingPerCycle(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("onecycle")
	bones := fixtureID("bones")
	give(p, bones, 4)

	for i := 0; i < 4; i++ {
		ev := chaosUse(p, bones)
		h.b.useBoneOnAltar(ev)
		if !ev.Handled {
			t.Fatalf("use %d unhandled", i)
		}
	}
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after 4 same-cycle uses = %d, want 15 (one offering)", got)
	}
	if got := countItem(p, bones); got != 3 {
		t.Errorf("bones after 4 same-cycle uses = %d, want 3", got)
	}
	// The loop the last use registered still repeats.
	h.runTicks(4)
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after the repeat = %d, want 30", got)
	}
}

func TestManualReclickOffersAtOnce(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("reclick")
	bones := fixtureID("bones")
	give(p, bones, 3)

	h.b.useBoneOnAltar(chaosUse(p, bones))
	first := h.b.sessions[p]
	h.runTicks(1)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after re-click = %d, want 30 (immediate, not waiting for the loop)", got)
	}
	if h.b.sessions[p] == first {
		t.Error("the re-click should replace the old loop")
	}
	// The new loop repeats from the re-click.
	h.runTicks(4)
	if got := prayerXP(p); got != 45 {
		t.Errorf("XP after the new loop's repeat = %d, want 45", got)
	}
}

func TestSameKindOnlyRepeats(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("kind")
	bones, big := fixtureID("bones"), fixtureID("big_bones")
	give(p, bones, 1)
	give(p, big, 1)
	give(p, bones, 2)

	h.b.useBoneOnAltar(chaosUse(p, bones))
	h.runTicks(12)
	if got := prayerXP(p); got != 45 {
		t.Errorf("XP = %d, want 45 (three bones offerings)", got)
	}
	if got := countItem(p, big); got != 1 {
		t.Errorf("big bones = %d, want 1 (other kinds are left alone)", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop once that kind runs out")
	}
}

func TestTopLeftSlotConsumed(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("slot")
	bones := fixtureID("bones")
	give(p, 1511, 2) // logs in slots 0-1
	give(p, bones, 1)
	give(p, 1511, 1)
	give(p, bones, 1)
	if slotOf(p, bones) != 2 {
		t.Fatalf("first bones slot = %d, want 2", slotOf(p, bones))
	}
	h.b.useBoneOnAltar(chaosUse(p, bones))
	if p.Inventory().Get(2).IsValid() {
		t.Error("slot 2 should be consumed first (top-left of the kind)")
	}
	if got := p.Inventory().Get(4); !got.IsValid() || got.ID() != bones {
		t.Errorf("slot 4 = %v, want the second bones untouched", got)
	}
}

func TestChaosStrictness(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	bones := fixtureID("bones")

	// Wrong tile: the same loc elsewhere takes nothing.
	p, _ := baPlayer("strict")
	give(p, bones, 1)
	ev := chaosUse(p, bones)
	ev.Location = game.Location{X: 3239, Y: 3608, Z: 0}
	h.b.useBoneOnAltar(ev)
	if ev.Handled {
		t.Error("wrong-tile use handled, want unhandled")
	}
	if got := countItem(p, bones); got != 1 {
		t.Errorf("bones = %d, want 1 (untouched)", got)
	}
	// Wrong loc at the Chaos tile.
	ev = chaosUse(p, bones)
	ev.ObjectID = baFixtureChaosLocID + 1
	ev.Object = game.NewGameObject(baFixtureChaosLocID+1, chaosAltarTile, 10, 3, nil)
	h.b.useBoneOnAltar(ev)
	if ev.Handled {
		t.Error("wrong-loc use handled, want unhandled")
	}
	// Ground-only bones never offer (prayer:bone answers
	// nil, the offering query is unanswered).
	for _, obj := range []string{"bull_bones", "giant_bones"} {
		gp, _ := baPlayer("ground")
		id := fixtureID(obj)
		give(gp, id, 1)
		ev := chaosUse(gp, id)
		h.b.useBoneOnAltar(ev)
		if ev.Handled {
			t.Errorf("%s use handled, want unhandled (ground-only)", obj)
		}
		if got := countItem(gp, id); got != 1 {
			t.Errorf("%s count = %d, want 1", obj, got)
		}
	}
	// A non-bone on the Chaos altar falls through.
	np, _ := baPlayer("logs")
	give(np, 1511, 1)
	ev = chaosUse(np, 1511)
	h.b.useBoneOnAltar(ev)
	if ev.Handled {
		t.Error("logs use handled, want unhandled")
	}
	// A real bone on a non-data pray altar falls through
	// (real bones never take the standard-altar branch).
	sp, _ := baPlayer("pray")
	give(sp, bones, 1)
	h.defs[7002] = baFakeDef{id: 7002, sizeX: 1, sizeY: 1, interactions: []string{"Pray-at"}}
	ev = &plugins.ItemOnObjectEvent{
		Player: sp, Object: game.NewGameObject(7002, game.Location{X: 3200, Y: 3201, Z: 0}, 10, 0, nil),
		ObjectID: 7002, ItemID: bones, Location: game.Location{X: 3200, Y: 3201, Z: 0},
	}
	h.b.useBoneOnAltar(ev)
	if ev.Handled {
		t.Error("bone on a standard pray altar handled, want unhandled")
	}
}

func TestLevelGate(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	superior := fixtureID("dragon_bones_superior")

	low, sess := baPlayer("low")
	setLevel(low, game.SkillPrayer, 69)
	give(low, superior, 1)
	ev := chaosUse(low, superior)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("level-gated use unhandled, want claimed with the refusal")
	}
	if !sess.hasMessage("You need a Prayer level of 70 to offer these bones.") {
		t.Errorf("messages = %v, want the level refusal", sess.messages)
	}
	if got := countItem(low, superior); got != 1 {
		t.Errorf("superior bones = %d, want 1 (not consumed)", got)
	}
	if _, ok := h.b.sessions[low]; ok {
		t.Error("no session should start below the level gate")
	}
	// At 70 the superior bones offer at the Chaos scale:
	// 1500 tenths x 3.5 = 525.
	ready, _ := baPlayer("ready")
	setLevel(ready, game.SkillPrayer, 70)
	give(ready, superior, 1)
	h.b.useBoneOnAltar(chaosUse(ready, superior))
	if got := prayerXP(ready); got != 525 {
		t.Errorf("superior XP at 70 = %d, want 525", got)
	}
}

// ---- house altars through the offer contract ----

func TestHouseAltarScalesAndMessages(t *testing.T) {
	// Gilded altar scales by burners lit (Wiki): 2.5 / 3.0
	// / 3.5; Go XP for bones 11 / 13 / 15, superior 525.
	cases := []struct {
		scale   float64
		message string
		bonesXP int
	}{
		{2.5, "The gods accept your offering.", 11},
		{3.0, "The gods are pleased with your offering.", 13},
		{3.5, "The gods are very pleased with your offering.", 15},
	}
	for _, c := range cases {
		h := newBAHarness(t)
		h.b.randFloat = constRand(0.99)
		p, sess := baPlayer("house")
		bones := fixtureID("bones")
		give(p, bones, 1)
		house := &houseAltar{scale: c.scale, message: c.message}
		req := offerRequest(p, house.altar(), bones)
		h.b.offerOnAltar(req)
		if !req.Handled {
			t.Fatalf("scale %v: offer unhandled", c.scale)
		}
		if got := prayerXP(p); got != c.bonesXP {
			t.Errorf("scale %v bones XP = %d, want %d", c.scale, got, c.bonesXP)
		}
		if !sess.hasTyped(spamChatType, c.message) {
			t.Errorf("scale %v typed = %v, want %q", c.scale, sess.typed, c.message)
		}
	}
	// Superior dragon bones at the full gilded scale: 525.
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("housesuperior")
	superior := fixtureID("dragon_bones_superior")
	give(p, superior, 1)
	house := &houseAltar{scale: 3.5, message: "The gods are very pleased with your offering."}
	h.b.offerOnAltar(offerRequest(p, house.altar(), superior))
	if got := prayerXP(p); got != 525 {
		t.Errorf("superior at gilded+2 burners XP = %d, want 525", got)
	}
	// An oak altar is 100%, 200% with both burners: big
	// bones 15, then 30.
	for _, c := range []struct {
		scale float64
		want  int
	}{{1.0, 15}, {2.0, 30}} {
		h := newBAHarness(t)
		h.b.randFloat = constRand(0.99)
		p, _ := baPlayer("oak")
		big := fixtureID("big_bones")
		give(p, big, 1)
		house := &houseAltar{scale: c.scale, message: "The gods accept your offering."}
		h.b.offerOnAltar(offerRequest(p, house.altar(), big))
		if got := prayerXP(p); got != c.want {
			t.Errorf("oak scale %v big bones XP = %d, want %d", c.scale, got, c.want)
		}
	}
}

func TestBurnerExpiryMidBatch(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, sess := baPlayer("burners")
	bones := fixtureID("bones")
	give(p, bones, 3)
	house := &houseAltar{scale: 3.5, message: "The gods are very pleased with your offering."}
	h.b.offerOnAltar(offerRequest(p, house.altar(), bones))
	if got := prayerXP(p); got != 15 {
		t.Fatalf("XP with burners lit = %d, want 15", got)
	}
	// The burners go out mid-batch: the next offering reads
	// the blessing fresh (15.75 -> 11.25 in TS tenths).
	house.scale = 2.5
	house.message = "The gods accept your offering."
	h.runTicks(4)
	if got := prayerXP(p); got != 26 {
		t.Errorf("XP after burner expiry = %d, want 26 (15 + 11)", got)
	}
	if len(sess.typed) != 2 ||
		sess.typed[0].message != "The gods are very pleased with your offering." ||
		sess.typed[1].message != "The gods accept your offering." {
		t.Errorf("typed = %v, want the very-pleased then accept lines", sess.typed)
	}
}

func TestHouseZealotKeep(t *testing.T) {
	h := newBAHarness(t)
	// House altar (no altar spare): altar roll 0.99 fails,
	// robes roll 0.049 keeps at the full set's 5%.
	h.b.randFloat = scriptedRand(0.99, 0.049)
	p, sess := baPlayer("zealot")
	wearFullZealot(p)
	bones := fixtureID("bones")
	give(p, bones, 1)
	house := &houseAltar{scale: 2.5, message: "The gods accept your offering."}
	h.b.offerOnAltar(offerRequest(p, house.altar(), bones))
	if got := countItem(p, bones); got != 1 {
		t.Errorf("bones = %d, want 1 (kept by the robes)", got)
	}
	if got := prayerXP(p); got != 11 {
		t.Errorf("XP = %d, want 11", got)
	}
	// The robes' keep is silent: the normal message sends.
	if !sess.hasTyped(spamChatType, "The gods accept your offering.") {
		t.Errorf("typed = %v, want the normal offering line", sess.typed)
	}
}

func TestLeaveHouseStopsOffering(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("leave")
	bones := fixtureID("bones")
	give(p, bones, 2)
	house := &houseAltar{scale: 2.5, message: "The gods accept your offering."}
	h.b.offerOnAltar(offerRequest(p, house.altar(), bones))
	if got := prayerXP(p); got != 11 {
		t.Fatalf("XP = %d, want 11", got)
	}
	// Leaving the house makes the blessing null: the next
	// offering fails and the loop stops.
	house.gone = true
	h.runTicks(4)
	if got := prayerXP(p); got != 11 {
		t.Errorf("XP after leaving = %d, want 11", got)
	}
	if got := countItem(p, bones); got != 1 {
		t.Errorf("bones = %d, want 1 (the failed offering consumes nothing)", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop when the altar is gone")
	}
}

func TestOfferContractGuards(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("contract")
	house := &houseAltar{scale: 2.5, message: "The gods accept your offering."}

	// A non-bone is not handled.
	give(p, 1511, 1)
	req := offerRequest(p, house.altar(), 1511)
	h.b.offerOnAltar(req)
	if req.Handled {
		t.Error("logs offer handled, want unhandled")
	}
	// A nil altar is not handled (and does not panic).
	bones := fixtureID("bones")
	give(p, bones, 1)
	req = offerRequest(p, nil, bones)
	h.b.offerOnAltar(req)
	if req.Handled {
		t.Error("nil-altar offer handled, want unhandled")
	}
	// A wrong payload type is ignored.
	h.b.offerOnAltar("not a request")
	h.b.offerOnAltar(nil)
	// An altar gone at click time claims the use but offers
	// nothing (the loop registers, the immediate offering
	// fails, the loop stops).
	house.gone = true
	req = offerRequest(p, house.altar(), bones)
	h.b.offerOnAltar(req)
	if !req.Handled {
		t.Error("gone-altar bone offer unhandled, want claimed")
	}
	if got := countItem(p, bones); got != 1 {
		t.Errorf("bones = %d, want 1", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should not survive a gone altar")
	}
}

// ---- stops ----

func TestWalkStopsOffering(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("walk")
	bones := fixtureID("bones")
	give(p, bones, 3)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	// Walking off the offering tile ends the loop.
	p.SetLocation(game.Location{X: 2944, Y: 3820, Z: 0})
	h.runTicks(4)
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after walking = %d, want 15", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop on walk")
	}
}

func TestSkillCancelStopsOffering(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("cancel")
	bones := fixtureID("bones")
	give(p, bones, 3)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	// Another skill action stopping the skillable (burying,
	// movement) cancels the offering through the slot.
	p.Skills().StopSkillable()
	if _, ok := h.b.sessions[p]; ok {
		t.Fatal("session should stop on skill cancel")
	}
	h.runTicks(4)
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after cancel = %d, want 15", got)
	}
}

func TestDeathAndDisconnectStops(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	bones := fixtureID("bones")

	dead, _ := baPlayer("dead")
	give(dead, bones, 2)
	h.b.useBoneOnAltar(chaosUse(dead, bones))
	setLevel(dead, game.SkillHitpoints, 0)
	h.runTicks(1)
	if _, ok := h.b.sessions[dead]; ok {
		t.Error("session should stop at 0 hitpoints")
	}

	gone, _ := baPlayer("gone")
	give(gone, bones, 2)
	h.b.useBoneOnAltar(chaosUse(gone, bones))
	h.b.stopOfferingOnDisconnect(&plugins.PlayerDisconnectEvent{Player: gone})
	if _, ok := h.b.sessions[gone]; ok {
		t.Error("session should stop on disconnect")
	}
	if _, ok := h.b.lastOffering[gone]; ok {
		t.Error("last-offering stamp should drop on disconnect")
	}

	dying, _ := baPlayer("dying")
	give(dying, bones, 2)
	h.b.useBoneOnAltar(chaosUse(dying, bones))
	h.b.stopOfferingOnDeath(&plugins.PlayerDeathEvent{Player: dying})
	if _, ok := h.b.sessions[dying]; ok {
		t.Error("session should stop on death")
	}
}

func TestInteractionClearedStopsOffering(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("cleared")
	bones := fixtureID("bones")
	give(p, bones, 2)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	h.b.stopOfferingOnInteractionCleared(&InteractionClearedEvent{Player: p})
	if _, ok := h.b.sessions[p]; ok {
		t.Fatal("session should stop on interaction-cleared")
	}
	h.runTicks(4)
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP after clear = %d, want 15", got)
	}
}

func TestLevelUpPauseFreezesCadence(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("pause")
	bones := fixtureID("bones")
	give(p, bones, 3)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	h.runTicks(2) // elapsed 2 of 4

	var resume func()
	h.b.pauseOffering(&skillactions.LevelUpPopupOpenedPayload{
		Player: p, Skill: game.SkillPrayer,
		Pause: func(action any, r, c func()) { resume = r },
	})
	if resume == nil {
		t.Fatal("pause did not register a resume")
	}
	h.runTicks(8)
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP while paused = %d, want 15 (cadence frozen)", got)
	}
	resume()
	h.runTicks(1) // elapsed 3
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP one tick after resume = %d, want 15", got)
	}
	h.runTicks(1) // elapsed 4: the offering lands
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after resume = %d, want 30", got)
	}
}

func TestOfferingLevelUpPauseWithoutPopupStops(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	p, _ := baPlayer("pausestop")
	bones := fixtureID("bones")
	give(p, bones, 2)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	// No Pause on the event: no pop-up holds the action, so
	// it ends (PauseForLevelUp's contract).
	h.b.pauseOffering(&skillactions.LevelUpPopupOpenedPayload{Player: p, Skill: game.SkillPrayer})
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop when no pop-up holds it")
	}
}

func TestActionIntervalContentPace(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	h.intervalAnswer = func(req *skillactions.ActionIntervalPayload) {
		if req.Skill != game.SkillPrayer || req.Kind != "offer" || req.Ticks != 4 {
			t.Errorf("interval request = %+v, want Prayer/offer/4", req)
		}
		req.Ticks = 2
	}
	p, _ := baPlayer("pace")
	bones := fixtureID("bones")
	give(p, bones, 3)
	h.b.useBoneOnAltar(chaosUse(p, bones))
	h.runTicks(2)
	if got := prayerXP(p); got != 30 {
		t.Errorf("XP after 2 ticks at a 2-tick pace = %d, want 30", got)
	}
	h.runTicks(2)
	if got := prayerXP(p); got != 45 {
		t.Errorf("XP after 4 ticks at a 2-tick pace = %d, want 45", got)
	}
}

// ---- the standard-altar branch ("bone-altars:offering") ----

const (
	baPrayAltarID = 7002
	baCoinsID     = 995
)

func prayAltarUse(p *game.Player, itemID int) *plugins.ItemOnObjectEvent {
	loc := game.Location{X: 3200, Y: 3201, Z: 0}
	return &plugins.ItemOnObjectEvent{
		Player: p, Object: game.NewGameObject(baPrayAltarID, loc, 10, 0, nil),
		ObjectID: baPrayAltarID, ItemID: itemID, Location: loc,
	}
}

func TestStandardAltarOffering(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	h.defs[baPrayAltarID] = baFakeDef{id: baPrayAltarID, sizeX: 1, sizeY: 1, interactions: []string{"Pray-at"}}
	h.offeringAnswer = func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.Cost = 2
		req.AnyAltar = true
	}
	p, sess := baPlayer("standard")
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	give(p, baCoinsID, 3)

	ev := prayAltarUse(p, baCoinsID)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("standard-altar offering unhandled")
	}
	if got := prayerXP(p); got != 4 {
		t.Errorf("XP = %d, want 4 (bones burying XP at scale 1.0)", got)
	}
	if got := countItem(p, baCoinsID); got != 1 {
		t.Errorf("coins = %d, want 1 (cost 2 taken)", got)
	}
	if !sess.hasTyped(spamChatType, "The gods accept your offering.") {
		t.Errorf("typed = %v, want the offering line", sess.typed)
	}
	// The repeat finds too few coins and stops.
	h.runTicks(4)
	if got := prayerXP(p); got != 4 {
		t.Errorf("XP after the short repeat = %d, want 4", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("session should stop on the cost shortfall")
	}
}

func TestStandardAltarCostShortfallAtStart(t *testing.T) {
	h := newBAHarness(t)
	h.defs[baPrayAltarID] = baFakeDef{id: baPrayAltarID, sizeX: 1, sizeY: 1, interactions: []string{"Pray-at"}}
	h.offeringAnswer = func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.Cost = 2
		req.AnyAltar = true
	}
	p, sess := baPlayer("short")
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	give(p, baCoinsID, 1)
	ev := prayAltarUse(p, baCoinsID)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("shortfall use unhandled, want claimed with the refusal")
	}
	if !sess.hasMessage("You don't have enough to offer.") {
		t.Errorf("messages = %v, want the shortfall refusal", sess.messages)
	}
	if got := countItem(p, baCoinsID); got != 1 {
		t.Errorf("coins = %d, want 1 (untouched)", got)
	}
	if _, ok := h.b.sessions[p]; ok {
		t.Error("no session should start on a shortfall")
	}
}

func TestStandardAltarGuards(t *testing.T) {
	setup := func(answer func(*BoneAltarsOfferingRequest)) (*baHarness, *game.Player) {
		h := newBAHarness(t)
		h.b.randFloat = constRand(0.99)
		h.defs[baPrayAltarID] = baFakeDef{id: baPrayAltarID, sizeX: 1, sizeY: 1, interactions: []string{"Pray-at"}}
		h.offeringAnswer = answer
		p, _ := baPlayer("guard")
		p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
		give(p, baCoinsID, 3)
		return h, p
	}
	// anyAltar false: the item offers only on the data and
	// house altars.
	h, p := setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.Cost = 1
		req.AnyAltar = false
	})
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("anyAltar=false use handled, want unhandled")
	}
	// A boneItemId that is not a bone counts as nothing.
	h, p = setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = 1511
		req.AnyAltar = true
	})
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("non-bone boneItemId use handled, want unhandled")
	}
	// No answerer: fails closed.
	h, p = setup(nil)
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("unanswered offering use handled, want unhandled")
	}
	// A ground-only boneItemId resolves to no bone.
	h, p = setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bull_bones")
		req.AnyAltar = true
	})
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("ground-only boneItemId use handled, want unhandled")
	}
	// A non-pray object takes nothing.
	h, p = setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.AnyAltar = true
	})
	h.defs[baPrayAltarID] = baFakeDef{id: baPrayAltarID, sizeX: 1, sizeY: 1, interactions: []string{"Search"}}
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("non-pray altar use handled, want unhandled")
	}
	// A private area's altars are its owner's: the standard
	// branch refuses there.
	h, p = setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.AnyAltar = true
	})
	area := game.NewPrivateArea([]game.Boundary{game.NewBoundary(3190, 3210, 3190, 3210, 0)})
	area.Add(p)
	if p.PrivateArea() == nil {
		t.Fatal("player should be in the private area")
	}
	if ev := prayAltarUse(p, baCoinsID); func() bool { h.b.useBoneOnAltar(ev); return ev.Handled }() {
		t.Error("private-area use handled, want unhandled")
	}
	// Cost under 1 reads as 1.
	h, p = setup(func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.Cost = 0
		req.AnyAltar = true
	})
	ev := prayAltarUse(p, baCoinsID)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("cost-0 offering unhandled, want handled at cost 1")
	}
	if got := countItem(p, baCoinsID); got != 2 {
		t.Errorf("coins = %d, want 2 (one taken at cost 1)", got)
	}
}

func TestOfferingOnDataAltar(t *testing.T) {
	// A counted offering also works on the Chaos altar
	// (startOffering fetches it when the item is not a
	// bone), at the altar's scale.
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	h.offeringAnswer = func(req *BoneAltarsOfferingRequest) {
		req.BoneItemID = fixtureID("bones")
		req.Cost = 2
		req.AnyAltar = false
	}
	p, _ := baPlayer("dataoffering")
	give(p, baCoinsID, 2)
	ev := chaosUse(p, baCoinsID)
	h.b.useBoneOnAltar(ev)
	if !ev.Handled {
		t.Fatal("counted offering on the Chaos altar unhandled")
	}
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP = %d, want 15 (Chaos scale)", got)
	}
	if got := countItem(p, baCoinsID); got != 0 {
		t.Errorf("coins = %d, want 0 (cost 2 taken)", got)
	}
}

// ---- equipment effects ----

func TestZealotSetText(t *testing.T) {
	h := newBAHarness(t)
	p, _ := baPlayer("settext")

	req := &game.EquipmentEffectsRequest{Player: p}
	h.b.onEquipmentEffects(req)
	if len(req.SetTexts) != 0 {
		t.Errorf("SetTexts = %v, want none without the robes", req.SetTexts)
	}
	wearZealot(p, "shades_prayer_helm", "shades_prayer_top", "shades_prayer_bottom")
	req = &game.EquipmentEffectsRequest{Player: p}
	h.b.onEquipmentEffects(req)
	if len(req.SetTexts) != 0 {
		t.Errorf("SetTexts = %v, want none with three pieces", req.SetTexts)
	}
	wearZealot(p, "shades_prayer_boots")
	req = &game.EquipmentEffectsRequest{Player: p}
	h.b.onEquipmentEffects(req)
	if len(req.SetTexts) != 1 || req.SetTexts[0] != 27 {
		t.Errorf("SetTexts = %v, want [27] with the full set", req.SetTexts)
	}
	// Wrong payloads are ignored without panicking.
	h.b.onEquipmentEffects("nope")
	h.b.onEquipmentEffects(&game.EquipmentEffectsRequest{})
	h.b.onEquipmentEffects(nil)
}

// ---- nil tables ----

func TestBoneAltarsNilTablesNoPanic(t *testing.T) {
	b := newBoneAltars()
	p, _ := baPlayer("nil")
	bones := fixtureID("bones")
	give(p, bones, 1)
	ev := chaosUse(p, bones)
	b.useBoneOnAltar(ev)
	if ev.Handled {
		t.Error("nil-tables use handled, want unhandled")
	}
	req := offerRequest(p, (&houseAltar{scale: 2.5, message: "x"}).altar(), bones)
	b.offerOnAltar(req)
	if req.Handled {
		t.Error("nil-tables offer handled, want unhandled")
	}
	b.onEquipmentEffects(&game.EquipmentEffectsRequest{Player: p})
	b.processTick(1)
	b.stopOffering(p)
}

// ---- hub integration ----

func TestBoneAltarsThroughHub(t *testing.T) {
	h := newBAHarness(t)
	h.b.randFloat = constRand(0.99)
	bones := fixtureID("bones")
	notedBones := 424242
	hub := plugins.NewHub([]plugins.Plugin{h.pr.plugin(), h.b.plugin()}, plugins.HubOptions{
		Logger:       log.New(io.Discard, "", 0),
		MembersWorld: true,
	})
	hub.SetTaskManager(h.tasks)
	hub.SetCycleSource(func() int64 { return h.cycle })
	hub.SetItemResolver(func(id int) (string, bool) { return "", id == notedBones })
	hub.Load()

	p, _ := baPlayer("hub")
	give(p, bones, 2)
	ev := chaosUse(p, bones)
	if !hub.EmitItemOnObject(ev) || !ev.Handled {
		t.Fatal("hub item-on-object use unhandled")
	}
	if got := prayerXP(p); got != 15 {
		t.Errorf("XP through the hub = %d, want 15", got)
	}
	// Noted bones are filtered out by the registration.
	np, _ := baPlayer("hubnoted")
	give(np, notedBones, 1)
	ev = chaosUse(np, notedBones)
	if hub.EmitItemOnObject(ev) {
		t.Error("noted use handled through the hub, want the Noted:false filter to skip it")
	}
	// The offer contract rides the hub's custom events.
	hp, _ := baPlayer("huboffer")
	give(hp, bones, 1)
	house := &houseAltar{scale: 2.5, message: "The gods accept your offering."}
	req := offerRequest(hp, house.altar(), bones)
	hub.EmitCustomEvent(BoneAltarsOfferEventName, req)
	if !req.Handled {
		t.Fatal("hub bone-altars:offer unhandled")
	}
	if got := prayerXP(hp); got != 11 {
		t.Errorf("house XP through the hub = %d, want 11", got)
	}
	// prayer:bone answers through the hub too.
	boneReq := &BoneRequest{ItemID: fixtureID("dragon_bones")}
	hub.EmitCustomEvent(BoneEventName, boneReq)
	if boneReq.Bone == nil || boneReq.Bone.XPTenths != 720 {
		t.Errorf("prayer:bone through the hub = %+v, want dragon bones 720", boneReq.Bone)
	}
}
