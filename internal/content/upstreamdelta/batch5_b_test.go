package upstreamdelta

import (
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- harness (batch5b-prefixed: sibling files share
// this package; the base fake session is batch2b's) ---

type batch5bScheduled struct {
	delay     int
	fn        func()
	cancelled bool
}

type batch5bEmit struct {
	name    string
	payload any
}

type batch5bHarness struct {
	scheduled   []*batch5bScheduled
	emits       []batch5bEmit
	questDone   map[string]bool
	rankReached map[string]bool
	axe         *woodcutting.Axe
	spawned     []*game.NPC
	removed     []*game.NPC
	now         int64
	promptTitle string
	promptPairs []any
	areaSounds  []game.PlayAreaSoundOptions
	forceMoves  []*game.ForceMovement
}

func batch5bReset() *batch5bHarness {
	batch5b = newBatch5bState()
	h := &batch5bHarness{
		questDone:   map[string]bool{},
		rankReached: map[string]bool{},
		now:         1000000,
	}
	batch5b.scheduleDelay = func(delay int, fn func()) func() {
		entry := &batch5bScheduled{delay: delay, fn: fn}
		h.scheduled = append(h.scheduled, entry)
		return func() { entry.cancelled = true }
	}
	batch5b.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch5bEmit{name, payload})
		switch request := payload.(type) {
		case *game.QuestStateRequest:
			request.Complete = h.questDone[request.Key]
			request.Answered = true
		case *woodcutting.AxeRequest:
			request.Axe = h.axe
		case map[string]any:
			if name == "colosseum:has-rank" {
				rank, _ := request["rank"].(string)
				request["reached"] = h.rankReached[rank]
			}
		}
	}
	batch5b.rand = func() float64 { return 0 }
	batch5b.nowMillis = func() int64 { return h.now }
	batch5b.spawnNpc = func(id int, loc game.Location, owner *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.Visible = true
		npc.SetRegistered(true)
		if owner != nil {
			npc.SetOwner(owner)
		}
		h.spawned = append(h.spawned, npc)
		return npc
	}
	batch5b.removeNpc = func(npc *game.NPC) bool {
		if npc == nil {
			return false
		}
		npc.SetRegistered(false)
		h.removed = append(h.removed, npc)
		return true
	}
	batch5b.prompt = func(_ *game.Player, title string, pairs ...any) bool {
		h.promptTitle = title
		h.promptPairs = pairs
		return true
	}
	batch5b.areaSound = func(opts game.PlayAreaSoundOptions) {
		h.areaSounds = append(h.areaSounds, opts)
	}
	batch5b.forceMove = func(player *game.Player, fm *game.ForceMovement) {
		h.forceMoves = append(h.forceMoves, fm)
		batch5b.batch5bSchedule(1, func() {
			game.MovePlayerTo(player, game.Location{
				X: fm.Start.X + fm.Delta.X,
				Y: fm.Start.Y + fm.Delta.Y,
				Z: fm.Start.Z,
			})
		})
	}
	return h
}

// runTicks runs every scheduled action whose delay
// has elapsed, tick by tick, including ones scheduled
// while running.
func (h *batch5bHarness) runTicks(ticks int) {
	for tick := 0; tick < ticks; tick++ {
		var due, pending []*batch5bScheduled
		for _, entry := range h.scheduled {
			entry.delay--
			if entry.delay <= 0 {
				due = append(due, entry)
			} else {
				pending = append(pending, entry)
			}
		}
		h.scheduled = pending
		for _, entry := range due {
			if !entry.cancelled {
				entry.fn()
			}
		}
	}
}

// choosePrompt picks a captured prompt option by text.
func (h *batch5bHarness) choosePrompt(t *testing.T, player *game.Player, option string) {
	t.Helper()
	for i := 0; i+1 < len(h.promptPairs); i += 2 {
		if text, _ := h.promptPairs[i].(string); text == option {
			if callback, ok := h.promptPairs[i+1].(plugins.PromptCallback); ok {
				callback(player, i/2, option)
				return
			}
		}
	}
	t.Fatalf("prompt %q has no option %q (pairs %v)", h.promptTitle, option, h.promptPairs)
}

type batch5bFakeSession struct {
	*batch2bFakeSession
	packets     []map[string]any
	soundDelays []int
}

func newBatch5bFakeSession() *batch5bFakeSession {
	return &batch5bFakeSession{batch2bFakeSession: newBatch2bFakeSession()}
}

func (f *batch5bFakeSession) SendPacket(packet []byte) {
	if len(packet) < 3 {
		return
	}
	_, data, err := protocol.DecodePluginMessagePayload(packet[3:])
	if err == nil {
		f.packets = append(f.packets, data)
	}
}

func (f *batch5bFakeSession) SendSoundEffect(id, _, delay, _ int) {
	f.sounds = append(f.sounds, id)
	f.soundDelays = append(f.soundDelays, delay)
}

// batch5bFakeDefs makes coins stack, as the cache
// does; without definitions every unit takes a slot.
type batch5bFakeDefs struct{}

func (batch5bFakeDefs) IsStackable(id int) bool   { return id == batch5bCoinsID }
func (batch5bFakeDefs) IsNoted(int) bool          { return false }
func (batch5bFakeDefs) WeightGrams(int) int       { return 0 }
func (batch5bFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch5bFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch5bFakeDefs) Requirements(int) []int    { return nil }
func (batch5bFakeDefs) CombatRequirement(int) int { return 0 }
func (batch5bFakeDefs) IsTradeable(int) bool      { return true }
func (batch5bFakeDefs) IsSellable(int) bool       { return true }
func (batch5bFakeDefs) IsDropable(int) bool       { return true }
func (batch5bFakeDefs) UnNote(id int) int         { return id }
func (batch5bFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch5bFakeDefs) ItemName(int) string       { return "" }
func (batch5bFakeDefs) IsMembersItem(int) bool    { return false }

func batch5bTestPlayer(loc game.Location) (*game.Player, *batch5bFakeSession) {
	p := game.NewPlayer("batch5b", loc)
	p.SetRegistered(true)
	p.GetCombat()
	p.SetItemDefinitions(batch5bFakeDefs{})
	fs := newBatch5bFakeSession()
	p.Session = fs
	return p, fs
}

type batch5bObject struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o batch5bObject) ID() int                 { return o.id }
func (o batch5bObject) Location() game.Location { return o.loc }
func (o batch5bObject) Type() int               { return o.typ }
func (o batch5bObject) Face() int               { return o.face }

func TestBatch5BPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{EnchantedValleyPlugin, "EnchantedValley", true},
		{DistantWorldPlugin, "DistantWorld", false},
		{RespawnPointsPlugin, "RespawnPoints", false},
		{TarSwampMushroomPlugin, "TarSwampMushroom", true},
		{WaterbirthPressureDoorsPlugin, "WaterbirthPressureDoors", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v register=%v",
				c.name, c.plugin.Name, c.plugin.Members, c.plugin.Register != nil)
		}
	}
	// Hub smoke: all five load together on a members
	// world, and the two unflagged ones on a free one.
	batch5bReset()
	hub := plugins.NewHub([]plugins.Plugin{
		EnchantedValleyPlugin, DistantWorldPlugin, RespawnPointsPlugin,
		TarSwampMushroomPlugin, WaterbirthPressureDoorsPlugin,
	}, plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	batch5bReset()
	freeHub := plugins.NewHub([]plugins.Plugin{
		DistantWorldPlugin, RespawnPointsPlugin,
	}, plugins.HubOptions{MembersWorld: false})
	freeHub.SetTaskManager(game.NewTaskManager())
	freeHub.Load()
}

// --- EnchantedValley ---

func TestBatch5BSpiritIDBands(t *testing.T) {
	for level, want := range map[int]int{
		3: 1861, 10: 1861, 11: 1862, 20: 1862, 21: 1863, 40: 1863,
		41: 1864, 60: 1864, 61: 1865, 90: 1865, 91: 1866, 126: 1866,
	} {
		if got := batch5bSpiritID(level); got != want {
			t.Errorf("spiritId(%d) = %d, want %d", level, got, want)
		}
	}
}

type batch5bRegion struct {
	blocked map[game.Location]bool
}

func (r batch5bRegion) BlockedInArea(pos game.Location, _ *game.PrivateArea) bool {
	return r.blocked[pos]
}

func TestBatch5BEnchantedValley(t *testing.T) {
	h := batch5bReset()
	tree := game.Location{X: 3040, Y: 4490, Z: 0}
	p, fs := batch5bTestPlayer(game.Location{X: 3040, Y: 4489, Z: 0})
	chop := func() bool {
		return batch5b.batch5bChopValleyTree(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: batch5bValleyTreeID,
			Object:   batch5bObject{id: batch5bValleyTreeID, loc: tree},
			Location: tree,
		})
	}
	// No axe: the Woodcutting refusal, nothing wakes.
	if !chop() || !fs.hasMessage("You need an axe to chop down this tree.") {
		t.Fatalf("no-axe messages=%v", fs.messages)
	}
	h.runTicks(2)
	if len(h.spawned) != 0 {
		t.Fatalf("spirit spawned without an axe: %v", h.spawned)
	}
	// With an axe: swing line now, spirit a tick later
	// beside the player (rand 0 = first free tile east).
	h.axe = &woodcutting.Axe{ID: 1351, AnimationID: 879}
	if !chop() {
		t.Fatal("chop not claimed")
	}
	if len(fs.typed) != 1 || fs.typed[0] != batch5bSwingMessage {
		t.Fatalf("typed=%v, want the swing line", fs.typed)
	}
	if len(h.spawned) != 0 {
		t.Fatal("spirit spawned on the chop tick, want next tick")
	}
	// A second chop while waking does nothing more.
	if !chop() {
		t.Fatal("waking chop not claimed")
	}
	h.runTicks(1)
	if len(h.spawned) != 1 {
		t.Fatalf("spawned=%d, want one spirit", len(h.spawned))
	}
	spirit := h.spawned[0]
	if spirit.ID != 1861 {
		t.Errorf("spirit id=%d, want 1861 for a fresh account", spirit.ID)
	}
	if spirit.Location() != (game.Location{X: 3041, Y: 4489, Z: 0}) {
		t.Errorf("spirit at %v, want beside the player", spirit.Location())
	}
	if spirit.Owner() != p {
		t.Error("spirit not owned by the chopper")
	}
	if spirit.MovementCoordinator().GetRadius() != 0 {
		t.Error("spirit wander radius not 0")
	}
	if line, _, ok := spirit.LastForceChat(); !ok || line != batch5bSpiritSpawnLine {
		t.Errorf("force chat=%q ok=%v", line, ok)
	}
	if target := spirit.GetCombat().Target(); target != &p.Mobile {
		t.Errorf("spirit target=%v, want the player", target)
	}
	// Chopping again while it is out: the warning, no
	// second spirit.
	fs.messages = nil
	if !chop() || !fs.hasMessage(batch5bSpiritAlreadyOut) {
		t.Fatalf("already-out messages=%v", fs.messages)
	}
	h.runTicks(2)
	if len(h.spawned) != 1 {
		t.Fatalf("spawned=%d, want still one", len(h.spawned))
	}
	// Walking more than three tiles away despawns it.
	p.SetLocation(game.Location{X: 3050, Y: 4489, Z: 0})
	h.runTicks(1)
	if len(h.removed) != 1 || h.removed[0] != spirit {
		t.Fatalf("removed=%v, want the spirit", h.removed)
	}
	if len(batch5b.guardedTrees) != 0 {
		t.Fatalf("guardedTrees=%v, want empty", batch5b.guardedTrees)
	}
}

func TestBatch5BEnchantedValleyDeathAndLogout(t *testing.T) {
	h := batch5bReset()
	h.axe = &woodcutting.Axe{ID: 1351, AnimationID: 879}
	tree := game.Location{X: 3040, Y: 4490, Z: 0}
	p, _ := batch5bTestPlayer(game.Location{X: 3040, Y: 4489, Z: 0})
	chop := func() {
		batch5b.batch5bChopValleyTree(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: batch5bValleyTreeID,
			Object:   batch5bObject{id: batch5bValleyTreeID, loc: tree},
			Location: tree,
		})
		h.runTicks(1)
	}
	chop()
	if len(h.spawned) != 1 {
		t.Fatalf("spawned=%d", len(h.spawned))
	}
	// Death clears the guard without a removal (the
	// death task owns the corpse).
	batch5b.batch5bSpiritDied(&plugins.NpcDeathEvent{Killer: p, NPC: h.spawned[0]})
	if len(batch5b.guardedTrees) != 0 || len(h.removed) != 0 {
		t.Fatalf("after death guarded=%v removed=%v", batch5b.guardedTrees, h.removed)
	}
	// A fresh spirit, then logout removes it.
	h.spawned[0].SetRegistered(false)
	chop()
	if len(h.spawned) != 2 {
		t.Fatalf("spawned=%d, want a second spirit", len(h.spawned))
	}
	batch5b.batch5bSpiritPlayerGone(p)
	if len(h.removed) != 1 || h.removed[0] != h.spawned[1] {
		t.Fatalf("removed=%v, want the second spirit", h.removed)
	}
	// Moving off the chop tile before the wake tick
	// cancels the wake.
	chopAt := func() {
		batch5b.batch5bChopValleyTree(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: batch5bValleyTreeID,
			Object:   batch5bObject{id: batch5bValleyTreeID, loc: tree},
			Location: tree,
		})
	}
	chopAt()
	p.SetLocation(game.Location{X: 3042, Y: 4489, Z: 0})
	h.runTicks(1)
	if len(h.spawned) != 2 {
		t.Fatalf("spawned=%d, want no wake after moving", len(h.spawned))
	}
	if len(batch5b.waking) != 0 {
		t.Fatalf("waking=%v, want cleared", batch5b.waking)
	}
}

func TestBatch5BSpiritSpawnTileBlocked(t *testing.T) {
	batch5bReset()
	p, _ := batch5bTestPlayer(game.Location{X: 100, Y: 100, Z: 0})
	tree := game.Location{X: 100, Y: 101, Z: 0}
	// Everything around the player blocked except the
	// tree tile itself is never the player's tile, so
	// the fallback ring around the tree is used.
	blocked := map[game.Location]bool{}
	for _, offset := range batch5bAround {
		blocked[game.Location{X: 100 + offset[0], Y: 100 + offset[1], Z: 0}] = true
	}
	delete(blocked, tree)
	blocked[tree] = true
	batch5b.region = batch5bRegion{blocked: blocked}
	tile, ok := batch5b.batch5bSpiritSpawnTile(tree, p)
	if !ok {
		t.Fatal("no spawn tile beside the tree")
	}
	if tile == p.Location() || blocked[tile] {
		t.Fatalf("spawn tile %v blocked or the player's", tile)
	}
	// Everything blocked: no tile, no spirit.
	for _, offset := range batch5bAround {
		blocked[game.Location{X: tree.X + offset[0], Y: tree.Y + offset[1], Z: 0}] = true
	}
	if _, ok := batch5b.batch5bSpiritSpawnTile(tree, p); ok {
		t.Fatal("spawn tile found with everything blocked")
	}
}

// --- DistantWorld ---

func batch5bDistantSend(p *game.Player, data map[string]any) map[string]any {
	event := map[string]any{
		"player": p, "channel": batch5bDistantChannel,
		"data": data, "handled": false,
	}
	batch5b.batch5bDistantReceive(event)
	return event
}

func batch5bDistantTypes() {
	types := map[int]*batch5bDistantType{
		1: {id: 1, name: "Goblin", models: []int{10}, hasModels: true},
		2: {id: 2, name: "<col=ff0000>Guard</col>", models: []int{11}, hasModels: true},
		3: {id: 3, name: "null", models: []int{12}, hasModels: true},
		4: {id: 4, name: "Invisible", models: []int{}, hasModels: true},
		5: {id: 5, name: "Morph", models: []int{13}, hasModels: true, transform: true},
	}
	batch5b.npcType = func(id int) *batch5bDistantType { return types[id] }
	batch5b.resolveType = func(id int, _ *game.Player) *batch5bDistantType {
		return &batch5bDistantType{id: 6, name: "Morphed", models: []int{14}, hasModels: true}
	}
}

func TestBatch5BDistantWorldCatalog(t *testing.T) {
	h := batch5bReset()
	batch5bDistantTypes()
	SetBatch5BNpcSpawns([]definition.NpcSpawn{
		{ID: 1, X: 3234, Y: 3232, Z: 0, Facing: 6, WanderRadius: 3},  // Goblin, south
		{ID: 2, X: 3242, Y: 3232, Z: 0, Facing: 1, WanderRadius: 99}, // Guard, north, radius clamps
		{ID: 3, X: 3233, Y: 3232, Z: 0, Facing: 6, WanderRadius: 5},  // null name: skipped
		{ID: 4, X: 3233, Y: 3233, Z: 0, Facing: 6, WanderRadius: 5},  // no models: skipped
		{ID: 5, X: 3235, Y: 3232, Z: 0, Facing: 4, WanderRadius: 5},  // Morph -> Morphed, east
		{ID: 1, X: 3234, Y: 3232, Z: 0, Facing: 6, WanderRadius: 3},  // duplicate key: deduped
		{ID: 1, X: 3234, Y: 3232, Z: 1, Facing: 6, WanderRadius: 3},  // other plane
		{ID: 1, X: 4000, Y: 3232, Z: 0, Facing: 6, WanderRadius: 3},  // out of radius
		{ID: -1, X: 3232, Y: 3232, Z: 0},                             // invalid id
	})
	// At the region square's centre, so distance order
	// is nearest-first.
	p, fs := batch5bTestPlayer(game.Location{X: 3232, Y: 3232, Z: 0})
	event := batch5bDistantSend(p, map[string]any{
		"type": "catalog", "request": float64(7), "radius": float64(64),
	})
	if event["handled"] != true {
		t.Fatal("catalog not handled")
	}
	if len(fs.packets) != 1 {
		t.Fatalf("packets=%d, want one catalog page", len(fs.packets))
	}
	page := fs.packets[0]
	if page["type"] != "catalog" || page["supported"] != true ||
		page["request"] != float64(7) || page["part"] != float64(0) ||
		page["parts"] != float64(1) || page["truncated"] != false {
		t.Fatalf("page=%v", page)
	}
	spawns, _ := page["spawns"].([]any)
	if len(spawns) != 3 {
		t.Fatalf("spawns=%v, want Goblin/Morphed/Guard", spawns)
	}
	names := []string{}
	for _, entry := range spawns {
		spawn, _ := entry.(map[string]any)
		names = append(names, spawn["name"].(string))
	}
	// Nearest first from the region square's centre.
	if strings.Join(names, ",") != "Goblin,Morphed,Guard" {
		t.Fatalf("spawn order=%v", names)
	}
	goblin := spawns[0].(map[string]any)
	if goblin["key"] != "1:3234:3232:0" || goblin["typeId"] != float64(1) ||
		goblin["radius"] != float64(3) || goblin["rotation"] != float64(0) ||
		goblin["plane"] != float64(0) {
		t.Fatalf("goblin=%v", goblin)
	}
	morphed := spawns[1].(map[string]any)
	if morphed["typeId"] != float64(6) || morphed["rotation"] != float64(1536) {
		t.Fatalf("morphed=%v, want resolved type 6 facing east", morphed)
	}
	guard := spawns[2].(map[string]any)
	if guard["radius"] != float64(32) || guard["rotation"] != float64(1024) {
		t.Fatalf("guard=%v, want radius clamped, facing north", guard)
	}
	revision := page["revision"].(float64)

	// Rate limited: an immediate second catalog is silent.
	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(8)})
	if len(fs.packets) != 1 {
		t.Fatalf("packets=%d after rate-limited catalog", len(fs.packets))
	}
	// After the catalog interval, a client holding the
	// revision gets links only.
	h.now += batch5bDistantCatalogInterval
	batch5bDistantSend(p, map[string]any{
		"type": "catalog", "request": float64(9), "revision": revision,
	})
	if len(fs.packets) != 2 || fs.packets[1]["type"] != "links" {
		t.Fatalf("packets=%v, want a links reply", fs.packets)
	}
	// Past the full interval (from the first full
	// send) the catalog resends whole.
	h.now += batch5bDistantCatalogInterval
	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(10)})
	if len(fs.packets) != 3 || fs.packets[2]["type"] != "catalog" {
		t.Fatalf("packets=%v, want a full catalog", fs.packets)
	}
	// A client without the revision inside the full
	// interval gets nothing (it may retry later).
	h.now += batch5bDistantCatalogInterval
	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(11)})
	if len(fs.packets) != 3 {
		t.Fatalf("packets=%d, want no full resend inside the cap", len(fs.packets))
	}
}

func TestBatch5BDistantWorldResolveAndLinks(t *testing.T) {
	h := batch5bReset()
	batch5bDistantTypes()
	SetBatch5BNpcSpawns([]definition.NpcSpawn{
		{ID: 1, X: 3202, Y: 3200, Z: 0, Facing: 6, WanderRadius: 3},
		{ID: 2, X: 3204, Y: 3200, Z: 0, Facing: 6, WanderRadius: 3},
	})
	// A real world so the goblin is in the player's
	// local NPCs and the world list.
	world := game.NewWorld(game.Location{X: 3200, Y: 3200, Z: 0})
	p, fs := batch5bTestPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(false)
	goblin := game.NewNPC(1, game.Location{X: 3202, Y: 3200, Z: 0})
	goblin.Visible = true
	world.QueueAddPlayer(p)
	world.QueueAddNPC(goblin)
	world.Process()
	world.Process()
	world.RebuildUpdateBuckets()
	world.UpdateLocalNPCs(p, world.NearbyNPCsForUpdate(p))
	if len(p.LocalNPCs()) == 0 {
		t.Fatal("goblin not in local NPCs")
	}
	batch5b.npcs = world.NPCs().All

	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(1)})
	if len(fs.packets) != 1 {
		t.Fatalf("packets=%v", fs.packets)
	}
	links, _ := fs.packets[0]["links"].([]any)
	if len(links) != 1 {
		t.Fatalf("links=%v, want the goblin linked", links)
	}
	link := links[0].(map[string]any)
	if link["key"] != "1:3202:3200:0" || link["index"] != float64(goblin.Index) {
		t.Fatalf("link=%v, goblin index %d", link, goblin.Index)
	}
	// Resolve the linked key, an unlinked catalog key,
	// and a key outside the catalog.
	batch5bDistantSend(p, map[string]any{
		"type": "resolve", "request": float64(2), "key": "1:3202:3200:0",
	})
	if len(fs.packets) != 2 || fs.packets[1]["type"] != "resolved" ||
		fs.packets[1]["index"] != float64(goblin.Index) ||
		fs.packets[1]["typeId"] != float64(1) {
		t.Fatalf("packets=%v, want resolved goblin", fs.packets)
	}
	h.now += batch5bDistantResolveInterval
	batch5bDistantSend(p, map[string]any{
		"type": "resolve", "request": float64(3), "key": "2:3204:3200:0",
	})
	if len(fs.packets) != 3 || fs.packets[2]["index"] != float64(-1) ||
		fs.packets[2]["typeId"] != float64(-1) {
		t.Fatalf("packets=%v, want unresolved guard", fs.packets)
	}
	h.now += batch5bDistantResolveInterval
	batch5bDistantSend(p, map[string]any{
		"type": "resolve", "request": float64(4), "key": "9:1:1:0",
	})
	if len(fs.packets) != 3 {
		t.Fatalf("packets=%d, want silence for a key outside the catalog", len(fs.packets))
	}
	// Logout forgets the request state.
	batch5b.batch5bDistantForget(p)
	if len(batch5b.distantRequests) != 0 {
		t.Fatalf("distantRequests=%v, want forgotten", batch5b.distantRequests)
	}
}

func TestBatch5BDistantWorldValidationAndGates(t *testing.T) {
	batch5bReset()
	batch5bDistantTypes()
	p, fs := batch5bTestPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	// Spawns unwired: catalog answers supported:false.
	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(1)})
	if len(fs.packets) != 1 || fs.packets[0]["supported"] != false {
		t.Fatalf("packets=%v, want supported:false unwired", fs.packets)
	}
	SetBatch5BNpcSpawns([]definition.NpcSpawn{
		{ID: 1, X: 3202, Y: 3200, Z: 0, Facing: 6, WanderRadius: 3},
	})
	// Malformed requests are handled and silent.
	for _, data := range []map[string]any{
		{"type": "catalog"},                          // no request
		{"type": "catalog", "request": float64(-1)},  // negative
		{"type": "catalog", "request": float64(1.5)}, // not an integer
		{"type": "other", "request": float64(1)},     // unknown type
		{"type": "catalog", "request": float64(1), "revision": float64(0)},
		{"type": "catalog", "request": float64(1), "maps": []any{float64(70000)}},
		{"type": "catalog", "request": float64(1), "maps": "nope"},
	} {
		before := len(fs.packets)
		event := batch5bDistantSend(p, data)
		if event["handled"] != true || len(fs.packets) != before {
			t.Fatalf("data %v: handled=%v packets=%d", data, event["handled"], len(fs.packets))
		}
	}
	// Another channel / pre-handled: untouched.
	other := map[string]any{"player": p, "channel": "elsewhere",
		"data": map[string]any{}, "handled": false}
	batch5b.batch5bDistantReceive(other)
	if other["handled"] != false {
		t.Fatal("other channel claimed")
	}
	// Aboard a boat: not public, supported:false, and
	// the snapshot is dropped.
	batch5b.boatAboard = func(*game.Player) bool { return true }
	batch5bDistantSend(p, map[string]any{"type": "catalog", "request": float64(2)})
	last := fs.packets[len(fs.packets)-1]
	if last["supported"] != false {
		t.Fatalf("aboard packet=%v, want supported:false", last)
	}
	if state := batch5b.distantRequests[p]; state == nil || state.snapshot != nil {
		t.Fatalf("state=%+v, want snapshot dropped", state)
	}
}

func TestBatch5BDistantWorldTruncationAndPreferred(t *testing.T) {
	h := batch5bReset()
	batch5bDistantTypes()
	spawns := make([]definition.NpcSpawn, 0, 1030)
	for i := 0; i < 1030; i++ {
		spawns = append(spawns, definition.NpcSpawn{
			ID: 1, X: 3200 + i%32, Y: 3200 + i/32, Z: 0, Facing: 6, WanderRadius: 1,
		})
	}
	SetBatch5BNpcSpawns(spawns)
	p, fs := batch5bTestPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	batch5bDistantSend(p, map[string]any{
		"type": "catalog", "request": float64(1), "radius": float64(1024),
	})
	// 1024 spawns over 32-spawn pages, truncated.
	if len(fs.packets) != 32 {
		t.Fatalf("packets=%d, want 32 pages", len(fs.packets))
	}
	total := 0
	for _, page := range fs.packets {
		if page["truncated"] != true || page["parts"] != float64(32) {
			t.Fatalf("page truncated=%v parts=%v", page["truncated"], page["parts"])
		}
		total += len(page["spawns"].([]any))
	}
	if total != batch5bDistantMaxSpawns {
		t.Fatalf("total spawns=%d, want %d", total, batch5bDistantMaxSpawns)
	}
	_ = h
}

// --- RespawnPoints ---

type batch5bDialogueDef struct{ name string }

func (d batch5bDialogueDef) ID() int            { return 1 }
func (d batch5bDialogueDef) Name() string       { return d.name }
func (d batch5bDialogueDef) Actions() []string  { return nil }
func (d batch5bDialogueDef) Size() int          { return 1 }
func (d batch5bDialogueDef) IsAttackable() bool { return false }

func batch5bCondition(p *game.Player, npc, text string) *bool {
	return batch5b.batch5bRespawnAnswerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, Definition: batch5bDialogueDef{name: npc},
		},
		Text: text,
	})
}

func TestBatch5BRespawnPoints(t *testing.T) {
	h := batch5bReset()
	batch5b.membersWorld = true
	p, _ := batch5bTestPlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	if got := batch5b.batch5bRespawnPointOf(p); got != "lumbridge" {
		t.Fatalf("default point=%q", got)
	}
	if got := batch5b.batch5bRespawnLocationOf(p); got != game.DefaultRespawnLocation {
		t.Fatalf("lumbridge location=%v, want world spawn", got)
	}
	// Falador needs Recruitment Drive.
	if batch5b.batch5bSetRespawnPoint(p, "falador") {
		t.Fatal("falador set without the quest")
	}
	h.questDone["recruitment_drive"] = true
	if !batch5b.batch5bSetRespawnPoint(p, "falador") {
		t.Fatal("falador refused after the quest")
	}
	if got := batch5b.batch5bRespawnLocationOf(p); got != (game.Location{X: 2970, Y: 3342, Z: 0}) {
		t.Fatalf("falador location=%v", got)
	}
	// A members point on a free world reads Lumbridge.
	batch5b.membersWorld = false
	if got := batch5b.batch5bRespawnPointOf(p); got != "lumbridge" {
		t.Fatalf("free-world point=%q, want lumbridge", got)
	}
	batch5b.membersWorld = true
	// Unknown points never set; Lumbridge always does.
	if batch5b.batch5bSetRespawnPoint(p, "nowhere") {
		t.Fatal("unknown point set")
	}
	if !batch5b.batch5bSetRespawnPoint(p, "lumbridge") ||
		p.GetAttribute(batch5bRespawnPointAttr) != nil {
		t.Fatal("lumbridge reset failed")
	}
	// Fortis needs Challenger rank.
	if batch5b.batch5bSetRespawnPoint(p, "fortis") {
		t.Fatal("fortis set without rank")
	}
	h.rankReached["Challenger"] = true
	if !batch5b.batch5bSetRespawnPoint(p, "fortis") {
		t.Fatal("fortis refused at Challenger")
	}
	// Grant unlocks and optionally sets (Camelot).
	grant := &RespawnPointGrantEvent{Player: p, Key: "camelot", Set: true}
	batch5b.batch5bRespawnGrant(grant)
	if !grant.Granted || batch5b.batch5bRespawnPointOf(p) != "camelot" {
		t.Fatalf("grant=%+v point=%q", grant, batch5b.batch5bRespawnPointOf(p))
	}
	if got := batch5b.batch5bRespawnLocationOf(p); got != (game.Location{X: 2757, Y: 3478, Z: 0}) {
		t.Fatalf("camelot location=%v", got)
	}
	bad := map[string]any{"player": p, "key": "nowhere", "set": true}
	batch5b.batch5bRespawnGrant(bad)
	if bad["granted"] != false {
		t.Fatalf("bad grant=%v", bad)
	}
	// Location answers, typed and map, only when unset.
	locEvent := &RespawnPointLocationEvent{Player: p}
	batch5b.batch5bRespawnLocation(locEvent)
	if locEvent.Location == nil || *locEvent.Location != (game.Location{X: 2757, Y: 3478, Z: 0}) {
		t.Fatalf("location event=%+v", locEvent)
	}
	preset := game.Location{X: 1, Y: 2, Z: 0}
	locEvent2 := &RespawnPointLocationEvent{Player: p, Location: &preset}
	batch5b.batch5bRespawnLocation(locEvent2)
	if *locEvent2.Location != preset {
		t.Fatal("preset location overwritten")
	}
	locMap := map[string]any{"player": p}
	batch5b.batch5bRespawnLocation(locMap)
	if locMap["location"] != (game.Location{X: 2757, Y: 3478, Z: 0}) {
		t.Fatalf("location map=%v", locMap)
	}
}

func TestBatch5BRespawnDialogue(t *testing.T) {
	h := batch5bReset()
	batch5b.membersWorld = true
	p, _ := batch5bTestPlayer(game.Location{X: 3094, Y: 3469, Z: 0})
	// Conditions: only setter NPCs, exact places.
	if got := batch5bCondition(p, "Krystilia",
		"If the player's respawn point is not Edgeville:"); got == nil || !*got {
		t.Fatalf("not-edgeville=%v", got)
	}
	if got := batch5bCondition(p, "Krystilia",
		"If the player's respawn point is in Edgeville:"); got == nil || *got {
		t.Fatalf("in-edgeville=%v", got)
	}
	if got := batch5bCondition(p, "Somebody Else",
		"If the player's respawn point is not Edgeville:"); got != nil {
		t.Fatalf("non-setter answered %v", *got)
	}
	if got := batch5bCondition(p, "Krystilia",
		"If the player's respawn point is not Atlantis:"); got != nil {
		t.Fatalf("unknown place answered %v", *got)
	}
	if got := batch5bCondition(p, "Krystilia",
		"If the player has not unlocked the Edgeville spawn:"); got == nil || !*got {
		t.Fatalf("locked=%v", got)
	}
	if got := batch5bCondition(p, "Krystilia",
		"If player does not have 5 million coins:"); got == nil || !*got {
		t.Fatalf("no-coins=%v", got)
	}
	if got := batch5bCondition(p, "Krystilia",
		"If the player is on a Shattered Relics League world:"); got == nil || *got {
		t.Fatalf("league=%v", got)
	}
	// Krystilia's pay action without the coins ends the
	// conversation and sets nothing.
	action := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: "Krystilia",
		Text: "Player pays 5 million coins and their respawn point is set to Edgeville.",
	}
	batch5b.batch5bRespawnDialogueAction(action)
	if !action.Handled || !action.End {
		t.Fatalf("pay action handled=%v end=%v", action.Handled, action.End)
	}
	if batch5b.batch5bRespawnPointOf(p) != "lumbridge" {
		t.Fatal("point set without paying")
	}
	// With the coins: fee taken, unlocked, point set.
	p.Inventory().Adds(batch5bCoinsID, batch5bRespawnUnlockFee+5)
	action = &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: "Krystilia",
		Text: "Player pays 5 million coins and their respawn point is set to Edgeville.",
	}
	batch5b.batch5bRespawnDialogueAction(action)
	if !action.Handled || action.End {
		t.Fatalf("paid action handled=%v end=%v", action.Handled, action.End)
	}
	if got := p.Inventory().GetAmount(batch5bCoinsID); got != 5 {
		t.Fatalf("coins=%d, want 5 left", got)
	}
	if batch5b.batch5bRespawnPointOf(p) != "edgeville" ||
		!batch5bRespawnUnlocked(p, "edgeville") {
		t.Fatal("edgeville not set/unlocked after paying")
	}
	if got := batch5bCondition(p, "Krystilia",
		"If the player has unlocked the Edgeville spawn:"); got == nil || !*got {
		t.Fatalf("unlocked=%v", got)
	}
	// Back to Lumbridge by action, then Edgeville again
	// free (already unlocked).
	for _, text := range []string{
		"Player's respawn point is set to Lumbridge.",
		"Player's respawn point is set to Edgeville.",
	} {
		act := &game.NpcDialogueActionEvent{
			Player: p, DefinitionName: "Krystilia", Text: text,
		}
		batch5b.batch5bRespawnDialogueAction(act)
		if !act.Handled {
			t.Fatalf("action %q not handled", text)
		}
	}
	if batch5b.batch5bRespawnPointOf(p) != "edgeville" {
		t.Fatal("edgeville not re-set")
	}
	// Sir Tiffy's line sets as it shows (Before), gated
	// on the quest.
	line := &game.NpcDialogueLineEvent{
		Player: p, DefinitionName: "Sir Tiffy Cashien",
		Text: "Yes, I want to respawn in Falador.",
	}
	batch5b.batch5bRespawnDialogueLine(line)
	if line.Before == nil {
		t.Fatal("line setter set no Before")
	}
	line.Before()
	if batch5b.batch5bRespawnPointOf(p) == "falador" {
		t.Fatal("falador set without Recruitment Drive")
	}
	h.questDone["recruitment_drive"] = true
	line.Before()
	if batch5b.batch5bRespawnPointOf(p) != "falador" {
		t.Fatal("falador not set by the line")
	}
	// Gloria: Yes sets Fortis at Challenger; the
	// Lumbridge Yes (point already Fortis) does not,
	// her Thanks line returns to Lumbridge.
	h.rankReached["Challenger"] = true
	batch5b.batch5bRespawnDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, DefinitionName: "Gloria", Option: "Yes.",
	})
	if batch5b.batch5bRespawnPointOf(p) != "fortis" {
		t.Fatalf("point=%q, want fortis", batch5b.batch5bRespawnPointOf(p))
	}
	batch5b.batch5bRespawnDialogueChoice(&game.NpcDialogueChoiceEvent{
		Player: p, DefinitionName: "Gloria", Option: "Yes.",
	})
	if batch5b.batch5bRespawnPointOf(p) != "fortis" {
		t.Fatal("second Yes moved the point off fortis")
	}
	thanks := &game.NpcDialogueLineEvent{
		Player: p, DefinitionName: "Gloria", Text: "Thanks.",
	}
	batch5b.batch5bRespawnDialogueLine(thanks)
	if thanks.Before == nil {
		t.Fatal("Thanks line set no Before")
	}
	thanks.Before()
	if batch5b.batch5bRespawnPointOf(p) != "lumbridge" {
		t.Fatal("Thanks did not return to lumbridge")
	}
	// A map choice carries its prompt exactly.
	batch5b.batch5bRespawnDialogueChoice(map[string]any{
		"player": p, "definitionName": "Gloria", "option": "Yes.",
		"prompt": "Respawn in Lumbridge?",
	})
	if batch5b.batch5bRespawnPointOf(p) != "lumbridge" {
		t.Fatal("lumbridge-prompt Yes set fortis")
	}
	// Asteros' change-direction condition.
	if got := batch5bCondition(p, "Asteros Arceuus",
		"If the respawn point changes to Kourend Castle:"); got == nil || !*got {
		t.Fatalf("changes-to-kourend=%v", got)
	}
	if got := batch5bCondition(p, "Asteros Arceuus",
		"If the respawn point changes to Lumbridge:"); got == nil || *got {
		t.Fatalf("changes-to-lumbridge=%v", got)
	}
	// Ferox variants follow the unlock.
	variant := batch5b.batch5bRespawnDialogueVariant(&plugins.NpcDialogueContext{
		Player: p, Definition: batch5bDialogueDef{name: "Ferox"},
	})
	if variant == nil || variant.Variant != batch5bFeroxUnpaidVariant {
		t.Fatalf("ferox variant=%+v", variant)
	}
	p.Inventory().Adds(batch5bCoinsID, batch5bRespawnUnlockFee)
	feroxPay := &game.NpcDialogueActionEvent{
		Player: p, DefinitionName: "Ferox", Text: "5 million coins", Action: "give",
	}
	batch5b.batch5bRespawnDialogueAction(feroxPay)
	if batch5b.batch5bRespawnPointOf(p) != "ferox" {
		t.Fatal("ferox point not set after paying")
	}
	variant = batch5b.batch5bRespawnDialogueVariant(&plugins.NpcDialogueContext{
		Player: p, Definition: batch5bDialogueDef{name: "Ferox"},
	})
	if variant == nil || variant.Variant != batch5bFeroxPaidVariant {
		t.Fatalf("ferox paid variant=%+v", variant)
	}
	if got := batch5b.batch5bRespawnDialogueVariant(&plugins.NpcDialogueContext{
		Player: p, Definition: batch5bDialogueDef{name: "Gloria"},
	}); got != nil {
		t.Fatalf("gloria variant=%+v, want nil", got)
	}
}

func TestBatch5BRespawnDeath(t *testing.T) {
	batch5bReset()
	batch5b.membersWorld = true
	p, _ := batch5bTestPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	// Lumbridge falls through to the core teleport.
	event := &game.PlayerRespawnEvent{Player: p}
	batch5b.batch5bRespawnDeath(event)
	if event.Handled {
		t.Fatal("lumbridge respawn claimed")
	}
	// Edgeville (unlocked by grant) places the death.
	batch5b.batch5bGrantRespawnPoint(p, "edgeville", true)
	event = &game.PlayerRespawnEvent{Player: p}
	batch5b.batch5bRespawnDeath(event)
	if !event.Handled || p.Location() != (game.Location{X: 3094, Y: 3469, Z: 0}) {
		t.Fatalf("handled=%v at %v", event.Handled, p.Location())
	}
	// Already handled / bots keep their own respawn.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	event = &game.PlayerRespawnEvent{Player: p, Handled: true}
	batch5b.batch5bRespawnDeath(event)
	if p.Location().X != 3200 {
		t.Fatal("pre-handled respawn moved the player")
	}
	p.IsBot = true
	event = &game.PlayerRespawnEvent{Player: p}
	batch5b.batch5bRespawnDeath(event)
	if event.Handled || p.Location().X != 3200 {
		t.Fatal("bot respawn claimed")
	}
}

// --- TarSwampMushroom ---

func TestBatch5BTarSwampFillAndSoftJump(t *testing.T) {
	h := batch5bReset()
	batch5b.tarBedVarbit = 111 // test ids, not cache ids
	batch5b.tarFilledVarbit = 222
	p, fs := batch5bTestPlayer(game.Location{X: 3664, Y: 3809, Z: 0})
	fill := func() bool {
		return batch5b.batch5bTarFillPit(&plugins.ObjectInteractionEvent{Player: p})
	}
	if !fill() || !fs.hasMessage(batch5bTarNeedMushrooms) {
		t.Fatalf("fill refusal messages=%v", fs.messages)
	}
	p.Inventory().Adds(batch5bMushroomID, batch5bTarMushroomsNeeded)
	if !fill() {
		t.Fatal("fill not claimed")
	}
	if p.Inventory().GetAmount(batch5bMushroomID) != 0 {
		t.Fatal("mushrooms not consumed")
	}
	if !batch5bTarBedMade(p) || p.GetAttribute(batch5bTarFilledAttr) != true {
		t.Fatal("bed/filled attributes not set")
	}
	if fs.varbits[111] != 1 || fs.varbits[222] != 1 {
		t.Fatalf("varbits=%v, want bed+filled 1", fs.varbits)
	}
	if len(fs.sounds) == 0 || fs.sounds[len(fs.sounds)-1] != batch5bTarFillSound {
		t.Fatalf("sounds=%v, want fill sound", fs.sounds)
	}
	if p.GetDialogueManager() == nil || p.GetDialogueManager().GetCurrent() == nil {
		t.Fatal("fill box not shown")
	}
	// Login restores both varbits.
	p2, fs2 := batch5bTestPlayer(game.Location{X: 3664, Y: 3809, Z: 0})
	p2.SetAttribute(batch5bTarBedAttr, 1)
	p2.SetAttribute(batch5bTarFilledAttr, true)
	batch5b.batch5bTarRestoreVarbits(&plugins.PlayerLoginEvent{Player: p2})
	if fs2.varbits[111] != 1 || fs2.varbits[222] != 1 {
		t.Fatalf("restored varbits=%v", fs2.varbits)
	}
	// Jump with the bed made: no prompt, the captured
	// stages, bed consumed on landing, no damage.
	if !batch5b.batch5bTarJumpOn(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("jump not claimed")
	}
	if h.promptTitle != "" {
		t.Fatalf("prompt shown with bed made: %q", h.promptTitle)
	}
	if !p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement not blocked mid-jump")
	}
	h.runTicks(1)
	if p.Location() != (game.Location{X: 3664, Y: 3809, Z: 1}) {
		t.Fatalf("lift at %v", p.Location())
	}
	h.runTicks(1)
	if p.Location() != batch5bTarOnMushroom {
		t.Fatalf("on mushroom at %v", p.Location())
	}
	h.runTicks(7) // bounce +5, throw +9
	if p.Location() != batch5bTarLanding {
		t.Fatalf("landing at %v", p.Location())
	}
	h.runTicks(2) // land +11: bed consumed
	if batch5bTarBedMade(p) || fs.varbits[111] != 0 {
		t.Fatal("bed not consumed on landing")
	}
	h.runTicks(9) // step off +20
	if p.Location() != batch5bTarStepOff {
		t.Fatalf("step off at %v", p.Location())
	}
	h.runTicks(3) // ground +23
	if p.Location() != batch5bTarGround {
		t.Fatalf("ground at %v", p.Location())
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Fatal("movement still blocked after landing")
	}
	if queued := p.GetCombat().HitQueue().QueuedDamage(); queued != 0 {
		t.Fatalf("queued damage=%d on the bed", queued)
	}
	if len(batch5b.jumping) != 0 {
		t.Fatalf("jumping=%v, want empty", batch5b.jumping)
	}
}

func TestBatch5BTarSwampHardJumpAndLogout(t *testing.T) {
	h := batch5bReset()
	batch5b.rand = func() float64 { return 0.5 } // damage 45
	p, fs := batch5bTestPlayer(game.Location{X: 3664, Y: 3809, Z: 0})
	// No bed: the warning prompt first.
	if !batch5b.batch5bTarJumpOn(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("jump not claimed")
	}
	if h.promptTitle != batch5bTarWarning {
		t.Fatalf("prompt=%q", h.promptTitle)
	}
	h.choosePrompt(t, p, batch5bTarDecline)
	if len(batch5b.jumping) != 0 {
		t.Fatal("declined jump started")
	}
	batch5b.batch5bTarJumpOn(&plugins.ObjectInteractionEvent{Player: p})
	h.choosePrompt(t, p, batch5bTarTakeRisk)
	h.runTicks(batch5bTarGroundTick)
	if p.Location() != batch5bTarGround {
		t.Fatalf("ground at %v", p.Location())
	}
	if line, _, ok := p.LastForceChat(); !ok || line != batch5bTarHurtLine {
		t.Fatalf("force chat=%q ok=%v", line, ok)
	}
	if queued := p.GetCombat().HitQueue().QueuedDamage(); queued != 45 {
		t.Fatalf("queued damage=%d, want 45", queued)
	}
	foundHurt := false
	for i, id := range fs.sounds {
		if id == batch5bTarHurtSound && fs.soundDelays[i] == batch5bTarHurtSoundDelay {
			foundHurt = true
		}
	}
	if !foundHurt {
		t.Fatalf("sounds=%v delays=%v, want hurt sound delayed", fs.sounds, fs.soundDelays)
	}
	// Logout mid-jump lands on the ground with the
	// damage taken off hitpoints (at least 1 left).
	p2, _ := batch5bTestPlayer(game.Location{X: 3664, Y: 3809, Z: 0})
	p2.Skills().SetLevel(game.SkillHitpoints, 99)
	p2.Skills().SetCurrentLevel(game.SkillHitpoints, 30, false)
	batch5b.batch5bTarJump(p2)
	h.runTicks(5)
	batch5b.batch5bTarLandOnLogout(&plugins.PlayerLogoutEvent{Player: p2})
	if p2.Location() != batch5bTarGround {
		t.Fatalf("logout landing at %v", p2.Location())
	}
	if hp := p2.Skills().CurrentLevel(game.SkillHitpoints); hp != 1 {
		t.Fatalf("hp=%d, want 1 (30-45 floored)", hp)
	}
	if len(batch5b.jumping) != 0 {
		t.Fatalf("jumping=%v after logout landing", batch5b.jumping)
	}
	// The scheduled jump ticks no longer move them.
	h.runTicks(30)
	if p2.Location() != batch5bTarGround {
		t.Fatalf("post-logout ticks moved player to %v", p2.Location())
	}
}

// --- WaterbirthPressureDoors ---

type batch5bFakeObjects struct {
	standing     map[string]plugins.GameObject
	registered   []plugins.GameObject
	deregistered []plugins.GameObject
	replacements [][2]plugins.GameObject
}

func newBatch5bFakeObjects() *batch5bFakeObjects {
	return &batch5bFakeObjects{standing: map[string]plugins.GameObject{}}
}

func batch5bObjectKey(obj plugins.GameObject) string {
	loc := obj.Location()
	return batch5bTileKey(loc) + ":" + strings.Repeat("x", 0) + itoa(obj.ID())
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	digits := ""
	for v > 0 {
		digits = string(rune('0'+v%10)) + digits
		v /= 10
	}
	return digits
}

func (f *batch5bFakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.standing[batch5bObjectKey(obj)] = obj
	f.registered = append(f.registered, obj)
}

func (f *batch5bFakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	delete(f.standing, batch5bObjectKey(obj))
	f.deregistered = append(f.deregistered, obj)
}

func (f *batch5bFakeObjects) ReplaceInPlace(outgoing, incoming plugins.GameObject) {
	delete(f.standing, batch5bObjectKey(outgoing))
	f.standing[batch5bObjectKey(incoming)] = incoming
	f.replacements = append(f.replacements, [2]plugins.GameObject{outgoing, incoming})
}

func (f *batch5bFakeObjects) ObjectsAt(loc game.Location) []plugins.GameObject {
	var out []plugins.GameObject
	for _, obj := range f.standing {
		if obj.Location() == loc {
			out = append(out, obj)
		}
	}
	return out
}

func (f *batch5bFakeObjects) MapObjectsAt(loc game.Location) []plugins.GameObject {
	return f.ObjectsAt(loc)
}

func (f *batch5bFakeObjects) ObjectsInRegion(int, int) []plugins.GameObject { return nil }
func (f *batch5bFakeObjects) Exists(_ int, loc game.Location) bool {
	return len(f.ObjectsAt(loc)) > 0
}

func (f *batch5bFakeObjects) Get(id int, loc game.Location) plugins.GameObject {
	return f.standing[batch5bTileKey(loc)+":"+itoa(id)]
}

func (f *batch5bFakeObjects) Find(_ *game.Player, id int, loc game.Location) plugins.GameObject {
	return f.Get(id, loc)
}

func (f *batch5bFakeObjects) StillStands(_ *game.Player, id int, loc game.Location, _ plugins.GameObject) bool {
	return f.Get(id, loc) != nil
}

func (f *batch5bFakeObjects) ExistsObject(obj plugins.GameObject) bool {
	return obj != nil && f.Get(obj.ID(), obj.Location()) == obj
}

func (f *batch5bFakeObjects) Definition(int, *game.Player) plugins.ObjectDefinition { return nil }
func (f *batch5bFakeObjects) RemovePluginObjects() int                              { return 0 }
func (f *batch5bFakeObjects) RemovedObjects() []plugins.GameObject                  { return nil }

func batch5bDoorEvent(p *game.Player, doorID, row int) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: doorID,
		Location: game.Location{X: batch5bDoorX, Y: row, Z: 0},
	}
}

func TestBatch5BWaterbirthWestDoor(t *testing.T) {
	h := batch5bReset()
	objects := newBatch5bFakeObjects()
	batch5b.objects = objects
	door := game.NewGameObject(8960, game.Location{X: batch5bDoorX, Y: 10130, Z: 0}, 10, 1, nil)
	objects.standing[batch5bObjectKey(door)] = door
	opener, _ := batch5bTestPlayer(game.Location{X: batch5bPadX, Y: 10130, Z: 0})
	// One pad held: nothing happens.
	batch5b.players = func() []*game.Player { return []*game.Player{opener} }
	if !batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(opener, 8960, 10130)) {
		t.Fatal("door click not claimed")
	}
	if len(objects.replacements) != 0 {
		t.Fatalf("door opened on one pad: %v", objects.replacements)
	}
	// Both pads held: opens, area sound, shuts 49 ticks
	// later whether or not the pads stay held.
	helper, _ := batch5bTestPlayer(game.Location{X: batch5bPadX, Y: 10132, Z: 0})
	batch5b.players = func() []*game.Player { return []*game.Player{opener, helper} }
	if !batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(opener, 8960, 10130)) {
		t.Fatal("door click not claimed")
	}
	if len(objects.replacements) != 1 ||
		objects.replacements[0][1].ID() != batch5bOpenDoorID {
		t.Fatalf("replacements=%v, want open door", objects.replacements)
	}
	if len(h.areaSounds) != 1 || h.areaSounds[0].SoundID != batch5bDoorOpenSound ||
		h.areaSounds[0].Radius != batch5bDoorOpenSoundRng {
		t.Fatalf("area sounds=%v", h.areaSounds)
	}
	// Clicking the open door does nothing.
	batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(opener, 8960, 10130))
	if len(objects.replacements) != 1 {
		t.Fatal("open door re-opened")
	}
	helper.SetLocation(game.Location{X: 2400, Y: 10132, Z: 0})
	h.runTicks(batch5bPadOpenTicks - 1)
	if len(objects.replacements) != 1 {
		t.Fatal("door shut early")
	}
	h.runTicks(1)
	if len(objects.replacements) != 2 ||
		objects.replacements[1][1].ID() != 8960 {
		t.Fatalf("replacements=%v, want shut door", objects.replacements)
	}
	// A door id at the wrong tile falls through.
	if batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(opener, 8960, 10146)) {
		t.Fatal("mismatched door claimed")
	}
	if batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(opener, 12345, 10130)) {
		t.Fatal("unknown door claimed")
	}
}

func TestBatch5BWaterbirthPetRock(t *testing.T) {
	h := batch5bReset()
	objects := newBatch5bFakeObjects()
	batch5b.objects = objects
	door := game.NewGameObject(8959, game.Location{X: batch5bDoorX, Y: 10146, Z: 0}, 10, 1, nil)
	objects.standing[batch5bObjectKey(door)] = door
	owner, fs := batch5bTestPlayer(game.Location{X: batch5bPadX, Y: 10146, Z: 0})
	owner.Inventory().Adds(batch5bPetRockItemID, 1)
	slot := -1
	for i := 0; i < owner.Inventory().Capacity(); i++ {
		if owner.Inventory().ItemAt(i).ID() == batch5bPetRockItemID {
			slot = i
		}
	}
	drop := &plugins.ItemDropEvent{
		Player: owner, ItemID: batch5bPetRockItemID, Slot: slot, DropToGround: true,
	}
	batch5b.batch5bDropPetRock(drop)
	if !drop.Handled || drop.DropToGround {
		t.Fatalf("drop handled=%v toGround=%v", drop.Handled, drop.DropToGround)
	}
	if owner.Inventory().GetAmount(batch5bPetRockItemID) != 0 {
		t.Fatal("rock still in inventory")
	}
	if len(h.spawned) != 1 || h.spawned[0].ID != batch5bPetRockNPCID {
		t.Fatalf("spawned=%v, want the pet rock NPC", h.spawned)
	}
	rock := h.spawned[0]
	if rock.Location() != owner.Location() {
		t.Fatalf("rock at %v, want the pad", rock.Location())
	}
	// The rock holds its pad: owner on the other pad
	// opens the door alone.
	owner.SetLocation(game.Location{X: batch5bPadX, Y: 10148, Z: 0})
	batch5b.players = func() []*game.Player { return []*game.Player{owner} }
	if !batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(owner, 8959, 10146)) {
		t.Fatal("door click not claimed")
	}
	if len(objects.replacements) != 1 {
		t.Fatalf("replacements=%v, want rock-held door open", objects.replacements)
	}
	h.runTicks(batch5bPadOpenTicks)
	// Only the owner can Take it.
	stranger, _ := batch5bTestPlayer(game.Location{X: batch5bPadX, Y: 10147, Z: 0})
	take := &plugins.NpcInteractionEvent{Player: stranger, NPC: rock, NpcID: batch5bPetRockNPCID}
	if !batch5b.batch5bTakePetRock(take) {
		t.Fatal("stranger take not claimed")
	}
	if stranger.Inventory().GetAmount(batch5bPetRockItemID) != 0 || len(batch5b.rocks) != 1 {
		t.Fatal("stranger took the rock")
	}
	// Full inventory: the refusal, rock stays.
	for filler := 2000; owner.Inventory().GetFreeSlots() > 0; filler++ {
		owner.Inventory().Adds(filler, 1)
	}
	ownerTake := &plugins.NpcInteractionEvent{Player: owner, NPC: rock, NpcID: batch5bPetRockNPCID}
	if !batch5b.batch5bTakePetRock(ownerTake) {
		t.Fatal("owner take not claimed")
	}
	if !fs.hasMessage("Not enough space in your inventory.") || len(batch5b.rocks) != 1 {
		t.Fatalf("full take messages=%v rocks=%v", fs.messages, batch5b.rocks)
	}
	// Logout returns it to the bank when full.
	batch5b.batch5bReturnRocks(&plugins.PlayerLogoutEvent{Player: owner})
	if len(batch5b.rocks) != 0 || len(h.removed) != 1 {
		t.Fatalf("rocks=%v removed=%v", batch5b.rocks, h.removed)
	}
	banked := 0
	for tab := 0; tab < owner.BankCount(); tab++ {
		banked += owner.Bank(tab).GetAmount(batch5bPetRockItemID)
	}
	if banked != 1 {
		t.Fatalf("banked rocks=%d, want 1", banked)
	}
	// Dropping off a pad is not claimed.
	owner2, _ := batch5bTestPlayer(game.Location{X: 2400, Y: 10146, Z: 0})
	owner2.Inventory().Adds(batch5bPetRockItemID, 1)
	offPad := &plugins.ItemDropEvent{
		Player: owner2, ItemID: batch5bPetRockItemID, Slot: 0, DropToGround: true,
	}
	batch5b.batch5bDropPetRock(offPad)
	if offPad.Handled {
		t.Fatal("off-pad drop claimed")
	}
}

func TestBatch5BWaterbirthEastExit(t *testing.T) {
	h := batch5bReset()
	objects := newBatch5bFakeObjects()
	batch5b.objects = objects
	door := game.NewGameObject(8958, game.Location{X: batch5bDoorX, Y: 10162, Z: 0}, 10, 1, nil)
	objects.standing[batch5bObjectKey(door)] = door
	p, _ := batch5bTestPlayer(game.Location{X: batch5bDoorX + 1, Y: 10162, Z: 0})
	if !batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(p, 8958, 10162)) {
		t.Fatal("east door click not claimed")
	}
	// +2: lined up on the middle row.
	h.runTicks(batch5bExitStepTicks)
	if p.Location() != (game.Location{X: batch5bDoorX + 1, Y: 10163, Z: 0}) {
		t.Fatalf("middle row at %v", p.Location())
	}
	if len(objects.replacements) != 0 {
		t.Fatal("door opened before the walk tick")
	}
	// +3: door opens with inviswalls, glide west.
	h.runTicks(1)
	if len(objects.replacements) != 1 ||
		objects.replacements[0][1].ID() != batch5bOpenDoorID {
		t.Fatalf("replacements=%v", objects.replacements)
	}
	if len(objects.registered) != 3 {
		t.Fatalf("inviswalls=%v, want three", objects.registered)
	}
	for _, wall := range objects.registered {
		if wall.ID() != batch5bInviswallID {
			t.Fatalf("registered %d, want inviswall", wall.ID())
		}
	}
	if len(h.forceMoves) != 1 {
		t.Fatalf("forceMoves=%v", h.forceMoves)
	}
	fm := h.forceMoves[0]
	if fm.Delta != (game.Location{X: -2, Y: 0, Z: 0}) ||
		fm.ReverseSpeed != 30 || fm.Direction != 3 ||
		fm.Animation != batch5bDoorWalkAnimation {
		t.Fatalf("force movement=%+v", fm)
	}
	h.runTicks(1) // glide lands
	if p.Location() != (game.Location{X: batch5bDoorX - 1, Y: 10163, Z: 0}) {
		t.Fatalf("west of door at %v", p.Location())
	}
	// Door and inviswalls go back 4 ticks after opening.
	h.runTicks(batch5bExitShutTicks - 1)
	if len(objects.replacements) != 2 ||
		objects.replacements[1][1].ID() != 8958 {
		t.Fatalf("replacements=%v, want shut", objects.replacements)
	}
	if len(objects.deregistered) != 3 {
		t.Fatalf("deregistered=%v, want the inviswalls", objects.deregistered)
	}
	// Walking away during the exit cancels it.
	p.SetLocation(game.Location{X: batch5bDoorX + 1, Y: 10163, Z: 0})
	batch5b.batch5bOpenPressureDoor(batch5bDoorEvent(p, 8958, 10162))
	p.SetLocation(game.Location{X: batch5bDoorX + 5, Y: 10163, Z: 0})
	h.runTicks(5)
	if len(objects.replacements) != 2 || len(h.forceMoves) != 1 {
		t.Fatalf("cancelled exit still ran: replacements=%v moves=%v",
			objects.replacements, h.forceMoves)
	}
	if len(batch5b.openDoors) != 0 {
		t.Fatalf("openDoors=%v, want cleared", batch5b.openDoors)
	}
}

// --- cache leg ---

// TestBatch5BCacheLeg reads the real rev-242 cache
// (BATCH5_B_CACHE_DIR): the transcribed ids carry the
// upstream names, and the Tar Swamp varbit gamevals
// resolve.
func TestBatch5BCacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH5_B_CACHE_DIR")
	if dir == "" {
		t.Skip("no cache dir")
	}
	store, err := cache.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{}, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{1861, 1862, 1863, 1864, 1865, 1866} {
		npc := defs.GetNpc(id)
		if npc == nil || npc.Name != "Tree spirit" {
			t.Errorf("npc %d = %+v, want Tree spirit", id, npc)
		}
	}
	if npc := defs.GetNpc(batch5bPetRockNPCID); npc == nil ||
		!strings.Contains(npc.Name, "Pet rock") {
		t.Errorf("pet rock npc = %+v", npc)
	}
	for _, id := range []int{8958, 8959, 8960, 8963, batch5bValleyTreeID} {
		loc := defs.GetObject(id)
		want := "Door"
		if id == batch5bValleyTreeID {
			want = "Tree"
		}
		if loc == nil || loc.Name != want {
			t.Errorf("loc %d = %+v, want %q", id, loc, want)
		}
	}
	for id, want := range map[int]string{
		batch5bMushroomID:    "Mushroom",
		batch5bPetRockItemID: "Pet rock",
		batch5bCoinsID:       "Coins",
	} {
		item := defs.GetItem(id)
		if item == nil || item.Name != want {
			t.Errorf("item %d = %+v, want %q", id, item, want)
		}
	}
	batch5bReset()
	SetDefinitionsBatch5B(defs)
	if batch5b.tarBedVarbit < 0 || batch5b.tarFilledVarbit < 0 {
		t.Fatalf("tar varbits bed=%d filled=%d, want resolved",
			batch5b.tarBedVarbit, batch5b.tarFilledVarbit)
	}
	t.Logf("fossil_mushroom_bed=%d fossil_activity_mushroombed=%d",
		batch5b.tarBedVarbit, batch5b.tarFilledVarbit)
}
