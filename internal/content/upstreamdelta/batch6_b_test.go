package upstreamdelta

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch6b-prefixed) ---

type batch6bGraphic struct {
	player *game.Player
	id     int
	height int
	delay  int
	loc    game.Location
}

type batch6bProjectile struct {
	from, to          game.Location
	lockon            *game.Mobile
	id, start, end    int
	startHeight, endH float64
	angle, progress   int
	source            *game.Mobile
}

type batch6bHarness struct {
	state       *batch6bState
	scheduled   []func() bool
	graphics    []batch6bGraphic
	projectiles []batch6bProjectile
	areaSnds    []game.PlayAreaSoundOptions
	emits       []string
	ground      [][2]int
	players     []*game.Player
	vines       [][2]int
	randInts    []int
	randFloat   []float64
	cycle       int64
	statusVeto  bool
}

func batch6bNewHarness() *batch6bHarness {
	h := &batch6bHarness{cycle: 100}
	h.state = newBatch6bState()
	h.state.onlinePlayers = func() []*game.Player { return h.players }
	h.state.scheduleFn = func(_ int, fn func() bool) bool {
		h.scheduled = append(h.scheduled, fn)
		return true
	}
	h.state.randIntFn = func(n int) int {
		if len(h.randInts) > 0 {
			v := h.randInts[0]
			h.randInts = h.randInts[1:]
			return v % n
		}
		return 0
	}
	h.state.randFloatFn = func() float64 {
		if len(h.randFloat) > 0 {
			v := h.randFloat[0]
			h.randFloat = h.randFloat[1:]
			return v
		}
		return 0.99
	}
	h.state.cycleFn = func() int64 { return h.cycle }
	h.state.vineTilesFn = func(*game.Player) [][2]int { return h.vines }
	h.state.graphicFn = func(p *game.Player, id, height, delay int, loc game.Location) {
		h.graphics = append(h.graphics, batch6bGraphic{p, id, height, delay, loc})
	}
	h.state.areaSoundFn = func(opts game.PlayAreaSoundOptions) {
		h.areaSnds = append(h.areaSnds, opts)
	}
	h.state.projectileFn = func(from, to game.Location, lockon *game.Mobile,
		id, start, end int, startHeight, endHeight float64, angle, progress int, source *game.Mobile) {
		h.projectiles = append(h.projectiles, batch6bProjectile{
			from, to, lockon, id, start, end, startHeight, endHeight, angle, progress, source})
	}
	h.state.groundFn = func(_ *game.Player, itemID, amount int) {
		h.ground = append(h.ground, [2]int{itemID, amount})
	}
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, name)
		if name == "combat:status-apply" && h.statusVeto {
			if status, ok := payload.(*game.StatusApplyPayload); ok {
				status.Allow = false
			}
		}
	}
	return h
}

// batch6bTick runs every scheduled task once; tasks
// added while ticking run next tick.
func (h *batch6bHarness) batch6bTick() {
	pending := h.scheduled
	h.scheduled = nil
	for _, fn := range pending {
		if !fn() {
			h.scheduled = append(h.scheduled, fn)
		}
	}
}

func batch6bPlayerAt(loc game.Location) (*game.Player, *batch4cSession) {
	p, sess := batch4cPlayer()
	p.SetLocation(loc)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, true)
	return p, sess
}

func batch6bGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch6bFill(p *game.Player, from int) {
	for slot := from; slot < 28; slot++ {
		batch6bGive(p, slot, 995, 1)
	}
}

func batch6bHydraNPC(loc game.Location) *game.NPC {
	npc := game.NewNPC(batch6bHydraID, loc)
	npc.SetRegistered(true)
	npc.Visible = true
	npc.SetHitpoints(100)
	npc.GetCombat() // bind the combatant identity (AsNPC)
	return npc
}

func TestBatch6BMetadata(t *testing.T) {
	for _, c := range []struct {
		plugin plugins.Plugin
		name   string
	}{
		{VineyardPlugin, "Vineyard"},
		{HydrasPlugin, "Hydras"},
	} {
		if c.plugin.Name != c.name || !c.plugin.Members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want %s members=true", c.plugin, c.name)
		}
	}
}

// --- Vineyard ---

func TestBatch6BBarrelConditionAndVariant(t *testing.T) {
	h := batch6bNewHarness()
	p, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	cond := func(step string) *bool {
		return h.state.batch6bBarrelCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: batch6bForemanID},
			StepID:             step, HasStepID: true,
		})
	}
	// No barrel, space, never received.
	if got := cond("RmkT70"); got == nil || !*got {
		t.Fatalf("first-time condition = %v, want true", got)
	}
	if got := cond("-pHm2N"); got == nil || *got {
		t.Fatalf("repeat condition = %v, want false", got)
	}
	if got := cond("cPUyGi"); got == nil || *got {
		t.Fatalf("no-space condition = %v, want false", got)
	}
	if got := cond("RoegjF"); got == nil || *got {
		t.Fatalf("has-barrel condition = %v, want false", got)
	}
	if got := cond("unknown"); got != nil {
		t.Fatalf("unknown step = %v, want nil", got)
	}
	// Received before, still no barrel.
	p.SetAttribute(batch6bBarrelReceivedAttr, true)
	if got := cond("RmkT70"); got == nil || *got {
		t.Fatalf("first-time after receipt = %v, want false", got)
	}
	if got := cond("-pHm2N"); got == nil || !*got {
		t.Fatalf("repeat after receipt = %v, want true", got)
	}
	// Full pack, no barrel.
	batch6bFill(p, 0)
	if got := cond("cPUyGi"); got == nil || !*got {
		t.Fatalf("no-space full pack = %v, want true", got)
	}
	if got := cond("-pHm2N"); got == nil || *got {
		t.Fatalf("repeat full pack = %v, want false", got)
	}
	// Barrel carried: only the has-barrel branch, and
	// the full variant once the barrel is full.
	batch6bGive(p, 0, batch6bBarrelID, 1)
	if got := cond("RoegjF"); got == nil || !*got {
		t.Fatalf("has-barrel = %v, want true", got)
	}
	variant := func() *plugins.NpcDialogueVariantChoice {
		return h.state.batch6bVariant(&plugins.NpcDialogueContext{
			Player: p, NpcID: batch6bForemanID})
	}
	if got := variant(); got != nil {
		t.Fatalf("variant with empty barrel = %+v, want nil", got)
	}
	p.SetAttribute(batch6bGrapesAttr, float64(4)) // JSON round-trip shape
	if got := variant(); got == nil || got.Variant != batch6bFullVariant {
		t.Fatalf("variant with full barrel = %+v", got)
	}
	// Another NPC is never answered.
	other := h.state.batch6bBarrelCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: 1},
		StepID:             "RoegjF", HasStepID: true,
	})
	if other != nil {
		t.Fatalf("other NPC condition = %v, want nil", other)
	}
}

func TestBatch6BGiveBarrel(t *testing.T) {
	h := batch6bNewHarness()
	h.vines = [][2]int{{1330, 2900}, {1331, 2900}, {1332, 2900}, {1333, 2900}, {1334, 2900}}
	p, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	// A batch already picked from: two ripe left.
	batch6bSetRipe(p, h.vines[:2])
	p.SetAttribute(batch6bGrapesAttr, 2)
	ev := &game.NpcDialogueActionEvent{
		Player: p, NPCID: batch6bForemanID, Kind: "message", StepID: "dH1XFF",
	}
	h.state.batch6bGiveBarrel(ev)
	if !batch6bHasBarrel(p) || !batch6bReceivedBefore(p) {
		t.Fatal("barrel not given / receipt not recorded")
	}
	if batch6bGrapes(p) != 0 {
		t.Fatalf("grapes = %d, want 0 for a new barrel", batch6bGrapes(p))
	}
	if ripe := batch6bRipeOf(p); len(ripe) != batch6bSets {
		t.Fatalf("picked-from batch renewed to %v, want 4 vines", ripe)
	}
	if ev.Box == nil || len(ev.Box.Items) != 1 || ev.Box.Items[0] != batch6bBarrelID {
		t.Fatalf("box = %+v, want the barrel object box", ev.Box)
	}
	// Already carrying one: no second barrel, no box.
	ev2 := &game.NpcDialogueActionEvent{
		Player: p, NPCID: batch6bForemanID, Kind: "message", StepID: "1VyjPI",
	}
	h.state.batch6bGiveBarrel(ev2)
	if ev2.Box != nil {
		t.Fatal("second handout set a box")
	}
	// Wrong step / kind / NPC never hand out.
	p2, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	for _, bad := range []*game.NpcDialogueActionEvent{
		{Player: p2, NPCID: batch6bForemanID, Kind: "message", StepID: "other"},
		{Player: p2, NPCID: batch6bForemanID, Kind: "", StepID: "dH1XFF"},
		{Player: p2, NPCID: 1, Kind: "message", StepID: "dH1XFF"},
	} {
		h.state.batch6bGiveBarrel(bad)
	}
	if batch6bHasBarrel(p2) {
		t.Fatal("barrel given on a non-handout step")
	}
	// An untouched batch stays as ripened on arrival.
	untouched := h.vines[:4]
	batch6bSetRipe(p2, untouched)
	h.state.batch6bGiveBarrel(&game.NpcDialogueActionEvent{
		Player: p2, NPCID: batch6bForemanID, Kind: "message", StepID: "1VyjPI"})
	ripe := batch6bRipeOf(p2)
	for i, tile := range untouched {
		if ripe[i] != tile {
			t.Fatalf("untouched batch changed: %v, want %v", ripe, untouched)
		}
	}
	// Full pack: nothing given.
	p3, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	batch6bFill(p3, 0)
	h.state.batch6bGiveBarrel(&game.NpcDialogueActionEvent{
		Player: p3, NPCID: batch6bForemanID, Kind: "message", StepID: "dH1XFF"})
	if batch6bReceivedBefore(p3) {
		t.Fatal("receipt recorded with a full pack")
	}
}

func TestBatch6BArrivedSparkle(t *testing.T) {
	h := batch6bNewHarness()
	h.vines = [][2]int{{1365, 2935}, {1366, 2935}, {1400, 2935}, {1367, 2935}, {1368, 2935}}
	// randFloat 0.99 draws from the end of the pool.
	p, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	h.state.batch6bArrived(p)
	ripe := batch6bRipeOf(p)
	if len(ripe) != batch6bSets {
		t.Fatalf("ripe = %v, want 4", ripe)
	}
	seen := map[[2]int]bool{}
	for _, tile := range ripe {
		if seen[tile] {
			t.Fatalf("ripe vine repeated: %v", ripe)
		}
		seen[tile] = true
	}
	// Immediate sparkle: only vines within 53 tiles.
	if len(h.graphics) != len(ripe) {
		t.Fatalf("sparkles = %d, want one per ripe vine in range", len(h.graphics))
	}
	for _, g := range h.graphics {
		if g.id != batch6bSparkleID || g.height != batch6bSparkleH || g.delay != 0 {
			t.Fatalf("sparkle = %+v", g)
		}
	}
	// Every tick while near; stops on leaving.
	h.batch6bTick()
	if len(h.graphics) != 2*len(ripe) {
		t.Fatalf("sparkles after a tick = %d", len(h.graphics))
	}
	p.SetLocation(game.Location{X: 3200, Y: 3200})
	h.batch6bTick()
	if len(h.scheduled) != 0 || h.state.sparkling[p] {
		t.Fatal("sparkle task kept running after leaving")
	}
	// Far away: no batch ripens.
	p2, _ := batch6bPlayerAt(game.Location{X: 3200, Y: 3200})
	h.state.batch6bArrived(p2)
	if batch6bRipeOf(p2) != nil {
		t.Fatal("batch ripened far from the vineyards")
	}
	// A persisted batch in JSON shape is kept, not redrawn.
	p3, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	p3.SetAttribute(batch6bRipeAttr, []any{
		[]any{float64(1365), float64(2935)}, []any{float64(1366), float64(2935)},
	})
	h.state.batch6bArrived(p3)
	if ripe := batch6bRipeOf(p3); len(ripe) != 2 || ripe[0] != [2]int{1365, 2935} {
		t.Fatalf("persisted batch = %v", ripe)
	}
}

func TestBatch6BPickAndCheck(t *testing.T) {
	h := batch6bNewHarness()
	h.state.busyVarbit = 4242
	h.state.pickSeq = 999
	h.vines = [][2]int{{1365, 2935}, {1366, 2935}, {1367, 2935}, {1368, 2935}}
	p, sess := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	batch6bSetRipe(p, h.vines)
	pick := func(x, y int) bool {
		return h.state.batch6bPick(&plugins.ObjectInteractionEvent{
			Player: p, Location: game.Location{X: x, Y: y}})
	}
	// Unripe vine.
	if !pick(1400, 2950) || !sess.has(batch6bUnripeText) {
		t.Fatalf("unripe pick messages = %v", sess.messages)
	}
	// Ripe but no barrel.
	if !pick(1365, 2935) || !sess.has(batch6bNoBarrelText) {
		t.Fatalf("no-barrel pick messages = %v", sess.messages)
	}
	// Check: empty, some, full.
	check := func() {
		h.state.batch6bCheck(&plugins.PluginItemActionEvent{Player: p})
	}
	check()
	if !sess.has(batch6bCheckEmptyText) {
		t.Fatalf("empty check messages = %v", sess.messages)
	}
	batch6bGive(p, 0, batch6bBarrelID, 1)
	// Successful pick: busy on, sound a tick on, line and
	// the picked vine two ticks on, busy off.
	pick(1365, 2935)
	if sess.varbits[4242] != 1 {
		t.Fatal("busy varbit not set on pick")
	}
	if !pick(1366, 2935) {
		t.Fatal("second pick while picking not claimed")
	}
	h.batch6bTick()
	if len(sess.sounds) != 1 || sess.sounds[0] != batch6bPickSound {
		t.Fatalf("sounds after one tick = %v", sess.sounds)
	}
	if batch6bGrapes(p) != 0 {
		t.Fatal("grapes counted before the pick landed")
	}
	h.batch6bTick()
	if batch6bGrapes(p) != 1 || len(batch6bRipeOf(p)) != 3 {
		t.Fatalf("after pick grapes=%d ripe=%v", batch6bGrapes(p), batch6bRipeOf(p))
	}
	if !sess.has("You pick some grapes and place them in your grape barrel (1/4).") {
		t.Fatalf("pick line missing: %v", sess.messages)
	}
	if sess.varbits[4242] != 0 || h.state.picking[p] {
		t.Fatal("busy/picking not cleared after the pick")
	}
	check()
	if !sess.has("The grape barrel contains 1/4 sets of grapes.") {
		t.Fatalf("some check messages = %v", sess.messages)
	}
	// The fourth pick fills the barrel.
	p.SetAttribute(batch6bGrapesAttr, 3)
	pick(1366, 2935)
	h.batch6bTick()
	h.batch6bTick()
	if batch6bGrapes(p) != 4 || !sess.has(batch6bFullText) {
		t.Fatalf("full pick grapes=%d messages=%v", batch6bGrapes(p), sess.messages)
	}
	// A ripe vine with a full barrel reads the full line.
	before := len(sess.messages)
	pick(1367, 2935)
	if len(sess.messages) != before+1 || sess.messages[before] != batch6bCheckFullText {
		t.Fatalf("full-barrel pick messages = %v", sess.messages[before:])
	}
	check()
	if sess.messages[len(sess.messages)-1] != batch6bCheckFullText {
		t.Fatalf("full check = %v", sess.messages)
	}
}

func TestBatch6BHandIn(t *testing.T) {
	h := batch6bNewHarness()
	h.vines = [][2]int{{1365, 2935}, {1366, 2935}, {1367, 2935}, {1368, 2935}, {1369, 2935}}
	p, _ := batch6bPlayerAt(game.Location{X: 1365, Y: 2935})
	batch6bGive(p, 0, batch6bBarrelID, 1)
	p.SetAttribute(batch6bGrapesAttr, 4)
	batch6bSetRipe(p, nil)
	// The payment line installs the hand-in on its tick.
	ev := &game.NpcDialogueLineEvent{
		Player: p, NPCID: batch6bForemanID, Text: batch6bPaymentLine}
	h.state.batch6bLine(ev)
	if ev.Before == nil {
		t.Fatal("payment line set no Before")
	}
	ev.Before()
	if batch6bGrapes(p) != 0 {
		t.Fatalf("grapes = %d, want emptied", batch6bGrapes(p))
	}
	if !p.Inventory().Contains(batch6bGrapesID) {
		t.Fatal("noted grapes payment not in inventory")
	}
	// The fake item definitions do not stack noted
	// grapes, so the payment may sit in several slots.
	paid := 0
	for slot := 0; slot < 28; slot++ {
		if item := p.Inventory().ItemAt(slot); item.ID() == batch6bGrapesID {
			paid += item.Amount()
		}
	}
	if paid != batch6bPayment {
		t.Fatalf("payment total = %d, want %d", paid, batch6bPayment)
	}
	if len(batch6bRipeOf(p)) != batch6bSets {
		t.Fatalf("new batch = %v, want 4 ripe", batch6bRipeOf(p))
	}
	found := false
	for _, name := range h.emits {
		if name == "vineyard:barrel-handed-in" {
			found = true
		}
	}
	if !found {
		t.Fatalf("emits = %v, want vineyard:barrel-handed-in", h.emits)
	}
	// Not full: nothing happens.
	h.state.batch6bHandIn(p)
	if len(h.ground) != 0 {
		t.Fatal("hand-in paid twice")
	}
	// Full pack: the payment lands at the player's feet.
	p.SetAttribute(batch6bGrapesAttr, 4)
	batch6bFill(p, 1)
	h.state.batch6bHandIn(p)
	if len(h.ground) != 1 || h.ground[0] != [2]int{batch6bGrapesID, batch6bPayment} {
		t.Fatalf("ground payment = %v", h.ground)
	}
	// Another line / NPC installs nothing.
	other := &game.NpcDialogueLineEvent{Player: p, NPCID: 1, Text: batch6bPaymentLine}
	h.state.batch6bLine(other)
	if other.Before != nil {
		t.Fatal("payment Before set for another NPC")
	}
}

// --- Hydras ---

func TestBatch6BNextAttackSequence(t *testing.T) {
	h := batch6bNewHarness()
	h.randFloat = []float64{0.1} // magic first
	npc := batch6bHydraNPC(game.Location{X: 3200, Y: 3200})
	want := []string{
		"magic", "magic", "magic",
		"ranged", "ranged", "ranged",
		"magic", "magic", "magic",
		"ranged", "ranged", "special",
		// The special does not count towards the three:
		// one more ranged completes the run, then magic.
		"ranged", "magic", "magic", "magic",
		"ranged", "ranged", "ranged",
		"magic", "magic", "magic",
		"ranged", "special",
	}
	for i, w := range want {
		if got := h.state.batch6bNextAttack(&npc.Mobile); got != w {
			t.Fatalf("attack %d = %s, want %s", i+1, got, w)
		}
	}
	// A fresh hydra can start ranged.
	h.randFloat = []float64{0.9}
	other := batch6bHydraNPC(game.Location{X: 3205, Y: 3200})
	if got := h.state.batch6bNextAttack(&other.Mobile); got != "ranged" {
		t.Fatalf("fresh hydra first attack = %s, want ranged", got)
	}
}

func TestBatch6BFlightAndSplatTiles(t *testing.T) {
	if got := batch6bFlightEnd(game.Location{X: 3200, Y: 3200}, game.Location{X: 3203, Y: 3201}); got != 55 {
		t.Fatalf("flight end = %d, want 55", got)
	}
	for end, want := range map[int]int{40: 1, 55: 1, 60: 2, 95: 3, 100: 3} {
		if got := batch6bLandingTicks(end); got != want {
			t.Fatalf("landing ticks(%d) = %d, want %d", end, got, want)
		}
	}
	h := batch6bNewHarness()
	h.randInts = []int{0, 0, 6, 6, 3, 3} // corner, opposite corner, centre dup
	base := game.Location{X: 3200, Y: 3200}
	tiles := h.state.batch6bSplatTiles(base)
	if len(tiles) != 3 || tiles[0] != base {
		t.Fatalf("splat tiles = %v", tiles)
	}
	for _, tile := range tiles[1:] {
		if batch6bChebyshev(base, tile) > batch6bSpecialSpread || tile == base {
			t.Fatalf("splat tile %v outside spread or duplicate", tile)
		}
	}
}

func TestBatch6BHydraMethodBasic(t *testing.T) {
	h := batch6bNewHarness()
	h.randFloat = []float64{0.1} // magic
	npc := batch6bHydraNPC(game.Location{X: 3200, Y: 3200})
	p, _ := batch6bPlayerAt(game.Location{X: 3204, Y: 3200})
	h.players = []*game.Player{p}
	method := &batch6bHydraMethod{state: h.state, delay: 2}
	if got := method.AttackDistance(&npc.Mobile); got != batch6bHydraRange {
		t.Fatalf("attack distance = %d", got)
	}
	if got := method.AttackSpeed(&npc.Mobile); got != 6 {
		t.Fatalf("attack speed without definition = %d, want 6", got)
	}
	npc.SetDefinition(batch5aFakeNPCDef{hp: 100, stats: []int{1, 1, 1, 1, 1}})
	if got := method.AttackSpeed(&npc.Mobile); got != 4 {
		t.Fatalf("attack speed from definition = %d, want 4", got)
	}
	method.Start(&npc.Mobile, &p.Mobile)
	if method.Type() != game.CombatTypeMagic {
		t.Fatalf("type = %v, want magic", method.Type())
	}
	// Flight: 40 + 5*4 = 60, landing 2 ticks on.
	if method.delay != 2 {
		t.Fatalf("hit delay = %d, want 2", method.delay)
	}
	if len(method.Hits(&npc.Mobile, &p.Mobile)) != 1 {
		t.Fatal("basic attack produced no pending hit")
	}
	if len(h.projectiles) != 1 {
		t.Fatalf("projectiles = %v", h.projectiles)
	}
	proj := h.projectiles[0]
	if proj.id != batch6bMagicProjID || proj.start != 30 || proj.end != 60 ||
		proj.startHeight != 30 || proj.endH != batch6bMagicProjEndH ||
		proj.angle != 0 || proj.progress != 64 || proj.to != p.Location() ||
		proj.lockon != &p.Mobile || proj.source != &npc.Mobile {
		t.Fatalf("magic projectile = %+v", proj)
	}
	if len(h.areaSnds) != 1 || h.areaSnds[0].SoundID != batch6bMagicSound ||
		h.areaSnds[0].Delay != 60 || h.areaSnds[0].Radius != 1 {
		t.Fatalf("area sounds = %+v", h.areaSnds)
	}
	// Ranged after three magic attacks.
	for i := 0; i < 3; i++ {
		method = &batch6bHydraMethod{state: h.state, delay: 2}
		method.Start(&npc.Mobile, &p.Mobile)
	}
	if method.Type() != game.CombatTypeRanged {
		t.Fatalf("fourth attack type = %v, want ranged", method.Type())
	}
	proj = h.projectiles[len(h.projectiles)-1]
	if proj.id != batch6bRangedProjID || proj.endH != batch6bRangedProjEndH {
		t.Fatalf("ranged projectile = %+v", proj)
	}
	if snd := h.areaSnds[len(h.areaSnds)-1]; snd.SoundID != batch6bRangedSound {
		t.Fatalf("ranged sound = %+v", snd)
	}
}

func TestBatch6BHydraSpecialAndPools(t *testing.T) {
	h := batch6bNewHarness()
	h.randFloat = []float64{0.1}
	h.randInts = []int{6, 6, 0, 6} // blob offsets +3/+3, then -3/+3
	npc := batch6bHydraNPC(game.Location{X: 3200, Y: 3200})
	p, _ := batch6bPlayerAt(game.Location{X: 3202, Y: 3200})
	h.players = []*game.Player{p}
	// Advance to the twelfth attack.
	for i := 0; i < 11; i++ {
		h.state.batch6bNextAttack(&npc.Mobile)
	}
	method := &batch6bHydraMethod{state: h.state, delay: 2}
	method.Start(&npc.Mobile, &p.Mobile)
	if method.style != "" || method.Hits(&npc.Mobile, &p.Mobile) != nil {
		t.Fatal("special attack produced a pending hit")
	}
	if len(h.projectiles) != 3 {
		t.Fatalf("special projectiles = %d, want 3 blobs", len(h.projectiles))
	}
	first := h.projectiles[0]
	if first.to != p.Location() || first.id != batch6bSpecialProjID ||
		first.lockon != nil || first.start != batch6bSpecialProjStart {
		t.Fatalf("first blob = %+v, want the player's tile", first)
	}
	// Splash graphic + sound on each tile at flight end.
	splashes := 0
	for _, g := range h.graphics {
		if g.id == batch6bSpecialSplash {
			splashes++
		}
	}
	if splashes != 3 || len(h.areaSnds) != 3 {
		t.Fatalf("splashes=%d sounds=%d, want 3 each", splashes, len(h.areaSnds))
	}
	for _, snd := range h.areaSnds {
		if snd.SoundID != batch6bSpecialSound || snd.Radius != batch6bSpecialSoundRange {
			t.Fatalf("special sound = %+v", snd)
		}
	}
	// Blobs land within a few ticks: three pools settle,
	// the splat hurts the player once for 4.
	for i := 0; i < 6 && len(h.state.pools) < 3; i++ {
		h.batch6bTick()
	}
	if len(h.state.pools) != 3 {
		t.Fatalf("pools = %d, want 3", len(h.state.pools))
	}
	if queued := p.GetCombat().HitQueue().QueuedDamage(); queued != batch6bPoolDamage {
		t.Fatalf("splat damage queued = %d, want %d once", queued, batch6bPoolDamage)
	}
}

func TestBatch6BPoolClockAndImmunity(t *testing.T) {
	h := batch6bNewHarness()
	npc := batch6bHydraNPC(game.Location{X: 3200, Y: 3200})
	p, _ := batch6bPlayerAt(game.Location{X: 3202, Y: 3200})
	far, _ := batch6bPlayerAt(game.Location{X: 3300, Y: 3200})
	h.players = []*game.Player{p, far}
	queued := func() int { return p.GetCombat().HitQueue().QueuedDamage() }

	// Land at cycle 100: splat 4 once, even overlapped.
	h.state.batch6bLand(&npc.Mobile, p.Location())
	h.state.batch6bLand(&npc.Mobile, game.Location{X: 3203, Y: 3200})
	if queued() != 4 {
		t.Fatalf("overlapping splat queued = %d, want 4", queued())
	}
	if len(h.state.pools) != 2 {
		t.Fatalf("pools = %d, want 2", len(h.state.pools))
	}
	// Pool hurts every other tick from landing, once
	// across overlapping pools; the far player is safe.
	h.cycle = 101
	h.state.batch6bTickPools()
	if queued() != 4 {
		t.Fatalf("pool hurt a tick after landing: %d", queued())
	}
	h.cycle = 102
	h.state.batch6bTickPools()
	if queued() != 8 {
		t.Fatalf("pool damage at +2 = %d, want 8 total", queued())
	}
	if far.GetCombat().HitQueue().QueuedDamage() != 0 {
		t.Fatal("far player took pool damage")
	}
	// Pools expire 13 ticks after landing.
	h.cycle = 113
	h.state.batch6bTickPools()
	if len(h.state.pools) != 0 {
		t.Fatalf("pools after expiry = %d", len(h.state.pools))
	}
	// Antipoison immunity halves to 1-2.
	p.GetCombat().PoisonClock().Start(90)
	h.randInts = []int{1} // 1 + 1 = 2
	before := queued()
	if got := h.state.batch6bPoisonDamage(p); got != 2 || queued()-before != 2 {
		t.Fatalf("immune pool damage = %d, want 2", got)
	}
	p.GetCombat().PoisonClock().Stop()
	// Content's say-so through combat:status-apply too.
	h.statusVeto = true
	h.randInts = []int{0}
	if got := h.state.batch6bPoisonDamage(p); got != 1 {
		t.Fatalf("status-veto pool damage = %d, want 1", got)
	}
	h.statusVeto = false
	if got := h.state.batch6bPoisonDamage(p); got != batch6bPoolDamage {
		t.Fatalf("unprotected pool damage = %d, want 4", got)
	}
	// A dead player standing on a pool is not hurt.
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	h.cycle = 200
	h.state.batch6bLand(&npc.Mobile, p.Location())
	if got := queued(); got != before+2+1+4 {
		t.Fatalf("dead player splat queued total = %d", got)
	}
}

func TestBatch6BBasicAttackPoison(t *testing.T) {
	h := batch6bNewHarness()
	npc := batch6bHydraNPC(game.Location{X: 3200, Y: 3200})
	ev := &game.NpcPoisonPayload{Attacker: &npc.Mobile, Severity: 30}
	h.state.batch6bBasicAttackPoison(ev)
	if !ev.Handled {
		t.Fatal("hydra basic-attack poison not handled")
	}
	other := game.NewNPC(1, game.Location{X: 3200, Y: 3200})
	other.GetCombat()
	ev2 := &game.NpcPoisonPayload{Attacker: &other.Mobile, Severity: 30}
	h.state.batch6bBasicAttackPoison(ev2)
	if ev2.Handled {
		t.Fatal("non-hydra poison handled")
	}
	mapped := map[string]any{"attacker": &npc.Mobile}
	h.state.batch6bBasicAttackPoison(mapped)
	if mapped["handled"] != true {
		t.Fatal("map-shape hydra poison not handled")
	}
}
