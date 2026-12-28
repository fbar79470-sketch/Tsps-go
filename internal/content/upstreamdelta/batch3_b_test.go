package upstreamdelta

import (
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch3b-prefixed: sibling files share this
// package; player/session/object fakes are batch2b's) ---

type batch3bScheduled struct {
	delay     int
	fn        func()
	cancelled bool
}

type batch3bHarness struct {
	scheduled []*batch3bScheduled
	emits     []batch3bEmit
}

type batch3bEmit struct {
	name    string
	payload any
}

func batch3bReset() *batch3bHarness {
	batch3b = newBatch3bState()
	h := &batch3bHarness{}
	batch3b.scheduleDelay = func(delay int, fn func()) func() {
		entry := &batch3bScheduled{delay: delay, fn: fn}
		h.scheduled = append(h.scheduled, entry)
		return func() { entry.cancelled = true }
	}
	batch3b.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch3bEmit{name, payload})
	}
	return h
}

func (h *batch3bHarness) runNext(t *testing.T, wantDelay int) {
	t.Helper()
	if len(h.scheduled) == 0 {
		t.Fatal("no scheduled action to run")
	}
	next := h.scheduled[0]
	h.scheduled = h.scheduled[1:]
	if next.delay != wantDelay {
		t.Fatalf("scheduled delay = %d, want %d", next.delay, wantDelay)
	}
	if !next.cancelled {
		next.fn()
	}
}

func (h *batch3bHarness) emitNamed(name string) []any {
	var out []any
	for _, e := range h.emits {
		if e.name == name {
			out = append(out, e.payload)
		}
	}
	return out
}

type batch3bFakeObjects struct {
	plugins.ObjectManagerAPI // unused methods stay nil
	registered               []plugins.GameObject
	deregistered             []plugins.GameObject
}

func (f *batch3bFakeObjects) Register(obj plugins.GameObject, _ bool) {
	f.registered = append(f.registered, obj)
}
func (f *batch3bFakeObjects) Deregister(obj plugins.GameObject, _ bool) {
	f.deregistered = append(f.deregistered, obj)
}
func (f *batch3bFakeObjects) ReplaceInPlace(plugins.GameObject, plugins.GameObject) {}

func TestBatch3bPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{KaruulmSlayerDungeonPlugin, "KaruulmSlayerDungeon", true},
		{MessageScrollsPlugin, "MessageScrolls", false},
		{LockedDoorsPlugin, "LockedDoors", false},
		{KillerwattPlanePlugin, "KillerwattPlane", true},
		{PineapplePlantPlugin, "PineapplePlant", true},
		{BirdBathPlugin, "BirdBath", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v register=%v",
				c.name, c.plugin.Name, c.plugin.Members, c.plugin.Register != nil)
		}
	}
	// Hub smoke: all six load together on a members world.
	batch3bReset()
	hub := plugins.NewHub([]plugins.Plugin{
		KaruulmSlayerDungeonPlugin, MessageScrollsPlugin, LockedDoorsPlugin,
		KillerwattPlanePlugin, PineapplePlantPlugin, BirdBathPlugin,
	}, plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
}

func TestBatch3bKaruulmHeat(t *testing.T) {
	h := batch3bReset()
	area := batch3b.batch3bKaruulmArea()
	if area.GetName() != "Karuulm Slayer Dungeon" {
		t.Fatalf("area name = %q", area.GetName())
	}
	burn := func(p *game.Player) int {
		before := p.GetCombat().HitQueue().QueuedDamage()
		area.ProcessHook(p)
		return p.GetCombat().HitQueue().QueuedDamage() - before
	}

	// Entrance chamber: cool. Beyond it: 4 a tick.
	p, _ := batch2bTestPlayer(game.Location{X: 1311, Y: 10188, Z: 0})
	if got := burn(p); got != 0 {
		t.Errorf("entrance burn = %d, want 0", got)
	}
	p.SetLocation(game.Location{X: 1322, Y: 10205, Z: 0})
	if got := burn(p); got != 4 {
		t.Errorf("heat burn = %d, want 4", got)
	}
	// Levels 1 and 2 burn too (no entrance chamber there).
	p.SetLocation(game.Location{X: 1311, Y: 10188, Z: 1})
	if got := burn(p); got != 4 {
		t.Errorf("level 1 burn = %d, want 4", got)
	}

	// Each protective boot stops it; other footwear does not.
	for _, boots := range []int{batch3bBootsOfStoneID, batch3bBootsOfBrimstone, batch3bGraniteBootsID} {
		p.Equipment().SetItem(game.FeetSlot, game.NewItem(boots, 1))
		if got := burn(p); got != 0 {
			t.Errorf("boots %d burn = %d, want 0", boots, got)
		}
	}
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(7159, 1)) // insulated: no help here
	diaryClaimed := false
	batch3b.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch3bEmit{name, payload})
		if req, ok := payload.(*batch3bDiaryClaimed); ok {
			if req.Diary != "kourend" || req.Tier != "elite" {
				t.Errorf("diary query = %q/%q, want kourend/elite", req.Diary, req.Tier)
			}
			req.Claimed = diaryClaimed
		}
	}
	if got := burn(p); got != 4 {
		t.Errorf("unclaimed diary burn = %d, want 4", got)
	}
	diaryClaimed = true
	if got := burn(p); got != 0 {
		t.Errorf("elite diary burn = %d, want 0", got)
	}

	// Dead / unregistered players do not burn.
	diaryClaimed = false
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 0, true)
	if got := burn(p); got != 0 {
		t.Errorf("dead burn = %d, want 0", got)
	}
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 10, true)
	p.SetRegistered(false)
	if got := burn(p); got != 0 {
		t.Errorf("unregistered burn = %d, want 0", got)
	}
}

func TestBatch3bMessageScrolls(t *testing.T) {
	batch3bReset()
	game.SetCombatClippingSource(nil)
	p, fs := batch2bTestPlayer(game.Location{X: 3012, Y: 3357, Z: 0})

	// Notice board read: 15 lines, script, interface, busy varbit.
	if !batch3b.batch3bScrollRead(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3bNoticeBoardID,
	}) {
		t.Fatal("notice board read not handled")
	}
	if len(fs.strings) != 15 {
		t.Errorf("scroll strings = %d, want 15", len(fs.strings))
	}
	if got := fs.strings[(220<<16)|13]; got != "But remember, KEEP YOUR PIN SECRET!" {
		t.Errorf("line 13 = %q", got)
	}
	if !fs.opened(220) || fs.varbits[batch3bScrollBusyVarbit] != 1 {
		t.Errorf("opened=%v busy=%d, want interface 220 and busy 1",
			fs.ifaces, fs.varbits[batch3bScrollBusyVarbit])
	}
	// Closing clears busy once; a second close is inert.
	batch3b.batch3bScrollClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 220})
	if fs.varbits[batch3bScrollBusyVarbit] != 0 {
		t.Errorf("busy after close = %d, want 0", fs.varbits[batch3bScrollBusyVarbit])
	}
	fs.varbits[batch3bScrollBusyVarbit] = 7
	batch3b.batch3bScrollClosed(&game.InterfaceClosedEvent{Player: p, InterfaceID: 220})
	if fs.varbits[batch3bScrollBusyVarbit] != 7 {
		t.Errorf("second close touched busy = %d", fs.varbits[batch3bScrollBusyVarbit])
	}

	// Combat Scroll lines; unknown loc falls through.
	if !batch3b.batch3bScrollRead(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3bCombatScrollID,
	}) {
		t.Fatal("combat scroll read not handled")
	}
	if got := fs.strings[(220<<16)|5]; got != "A Beginner's Guide to Killing Things" {
		t.Errorf("combat line 5 = %q", got)
	}
	if batch3b.batch3bScrollRead(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 12345,
	}) {
		t.Error("unknown loc claimed")
	}

	// Route: within 5 tiles reads in place; further, or a
	// non-Read click, or the combat scroll, does not.
	board := batch2bObject{id: batch3bNoticeBoard2ID, loc: game.Location{X: 3017, Y: 3358, Z: 0}}
	route := &plugins.ObjectRouteEvent{Player: p, Object: board, ObjectID: board.id, ClickType: 1}
	batch3b.batch3bScrollRoute(route)
	if route.Destination == nil || *route.Destination != p.Location() {
		t.Errorf("far-read destination = %v, want player tile", route.Destination)
	}
	p.SetLocation(game.Location{X: 3000, Y: 3357, Z: 0})
	route = &plugins.ObjectRouteEvent{Player: p, Object: board, ObjectID: board.id, ClickType: 1}
	batch3b.batch3bScrollRoute(route)
	if route.Destination != nil {
		t.Errorf("out-of-range destination = %v, want nil (approachRange gap)", route.Destination)
	}
	p.SetLocation(game.Location{X: 3012, Y: 3357, Z: 0})
	route = &plugins.ObjectRouteEvent{Player: p, Object: board, ObjectID: board.id, ClickType: 2}
	batch3b.batch3bScrollRoute(route)
	if route.Destination != nil {
		t.Errorf("op2 destination = %v, want nil", route.Destination)
	}
}

func TestBatch3bLockedDoors(t *testing.T) {
	h := batch3bReset()
	p, fs := batch2bTestPlayer(game.Location{X: 3012, Y: 3188, Z: 0})

	// Jail cell: claimed, chat line + sound, at once.
	event := &doors.DoorToggleEvent{Player: p, ObjectID: batch3bPrisonBarsDoorID}
	batch3b.batch3bRefuseLockedDoor(event)
	if !event.Handled || !fs.hasMessage("The door is securely locked.") {
		t.Errorf("jail handled=%v messages=%v", event.Handled, fs.messages)
	}
	if len(fs.sounds) != 1 || fs.sounds[0] != 2402 {
		t.Errorf("jail sounds = %v, want [2402]", fs.sounds)
	}

	// Neitiznot: chat line, silent. Fortis: message box.
	fs.messages, fs.sounds = nil, nil
	batch3b.batch3bRefuseLockedDoor(&doors.DoorToggleEvent{Player: p, ObjectID: batch3bFrisbDoorID})
	if !fs.hasMessage("The door is locked.") || len(fs.sounds) != 0 {
		t.Errorf("frisb messages=%v sounds=%v", fs.messages, fs.sounds)
	}
	batch3b.batch3bRefuseLockedDoor(&doors.DoorToggleEvent{Player: p, ObjectID: batch3bFortisDoorID})
	if !fs.hasString("The door is locked.") {
		t.Errorf("fortis box strings = %v", fs.strings)
	}

	// Ordinary doors and already-handled toggles pass by.
	plain := &doors.DoorToggleEvent{Player: p, ObjectID: 1530}
	batch3b.batch3bRefuseLockedDoor(plain)
	if plain.Handled {
		t.Error("ordinary door claimed")
	}
	claimed := &doors.DoorToggleEvent{Player: p, ObjectID: batch3bPrisonBarsDoorID, Handled: true}
	fs.messages = nil
	batch3b.batch3bRefuseLockedDoor(claimed)
	if len(fs.messages) != 0 {
		t.Errorf("already-handled answered: %v", fs.messages)
	}

	// Outhouse: answer a tick later; a second click in
	// that tick replaces the first (one line, not two).
	batch3b.batch3bRefuseLockedDoor(&doors.DoorToggleEvent{Player: p, ObjectID: batch3bOuthouseDoorID})
	batch3b.batch3bRefuseLockedDoor(&doors.DoorToggleEvent{Player: p, ObjectID: batch3bOuthouseDoorID})
	h.runNext(t, 1) // superseded token: inert
	h.runNext(t, 1)
	if !fs.hasString("Occupied!") {
		t.Errorf("outhouse strings = %v, want Occupied! chathead", fs.strings)
	}
	// Moved off the tile before the tick: no line.
	fs.strings = map[int]string{}
	batch3b.batch3bRefuseLockedDoor(&doors.DoorToggleEvent{Player: p, ObjectID: batch3bOuthouseDoorID})
	p.SetLocation(game.Location{X: 3013, Y: 3188, Z: 0})
	h.runNext(t, 1)
	if fs.hasString("Occupied!") {
		t.Error("outhouse answered after moving away")
	}

	// Route: locked doors lose Doors' 0x5 face-only reach.
	route := &plugins.ObjectRouteEvent{Player: p, ObjectID: batch3bPrisonBarsDoorID, BlockAccessFlags: 0x5}
	batch3b.batch3bRouteLockedDoor(route)
	if route.BlockAccessFlags != 0 {
		t.Errorf("locked route flags = %#x, want 0", route.BlockAccessFlags)
	}
	route = &plugins.ObjectRouteEvent{Player: p, ObjectID: 1530, BlockAccessFlags: 0x5}
	batch3b.batch3bRouteLockedDoor(route)
	if route.BlockAccessFlags != 0x5 {
		t.Errorf("plain route flags = %#x, want 0x5", route.BlockAccessFlags)
	}
}

func TestBatch3bKillerwattPlane(t *testing.T) {
	h := batch3bReset()
	p, fs := batch2bTestPlayer(game.Location{X: 3110, Y: 3363, Z: 2})
	ernestDone := false
	batch3b.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch3bEmit{name, payload})
		if req, ok := payload.(*game.QuestStateRequest); ok {
			if req.Key != "ernest_the_chicken" {
				t.Errorf("quest query key = %q", req.Key)
			}
			req.Complete = ernestDone
		}
	}

	// Login syncs the portal varbit from the quest.
	batch3b.batch3bPortalLogin(&plugins.PlayerLoginEvent{Player: p})
	if fs.varbits[batch3bPortalVarbit] != 0 {
		t.Errorf("portal varbit before quest = %d, want 0", fs.varbits[batch3bPortalVarbit])
	}
	ernestDone = true
	batch3b.batch3bPortalStageChanged(&game.QuestStageChangedEvent{
		Player: p, Key: "ernest_the_chicken", Stage: 9,
	})
	if fs.varbits[batch3bPortalVarbit] != 1 {
		t.Errorf("portal varbit after quest = %d, want 1", fs.varbits[batch3bPortalVarbit])
	}
	// Another quest's stage change does not resync.
	fs.varbits[batch3bPortalVarbit] = 0
	batch3b.batch3bPortalStageChanged(&game.QuestStageChangedEvent{
		Player: p, Key: "dorics_quest", Stage: 1,
	})
	if fs.varbits[batch3bPortalVarbit] != 0 {
		t.Error("unrelated stage change resynced portal")
	}
	fs.varbits[batch3bPortalVarbit] = 1

	// Without insulated boots: the warning transcript.
	p.SetItemDefinitions(batch2aFakeDefs{names: map[int]string{7159: "Insulated boots"}})
	if !batch3b.batch3bEnterRift(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("rift enter not handled")
	}
	if p.Location() == batch3bPlaneLanding {
		t.Fatal("crossed without boots or warning answer")
	}
	starts := h.emitNamed("npc-dialogue:start")
	if len(starts) != 1 {
		t.Fatalf("warning starts = %d, want 1", len(starts))
	}
	req := starts[0].(*game.StartNamedRequest)
	if req.NPCID != batch3bOddensteinID || req.Variant != batch3bPortalWarning || !req.Exact {
		t.Errorf("warning request = %+v", req)
	}

	// The go-through action crosses while the portal is
	// open; with it closed (quest reset) it does not.
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: batch3bOddensteinID, Text: batch3bGoThroughAction,
	}
	batch3b.batch3bGoThroughAfterWarning(action)
	if !action.Handled || !action.End || p.Location() != batch3bPlaneLanding {
		t.Errorf("go-through handled=%v end=%v loc=%v", action.Handled, action.End, p.Location())
	}
	// Portal Home returns to the room.
	if !batch3b.batch3bEnterPortalHome(&plugins.ObjectInteractionEvent{Player: p}) ||
		p.Location() != batch3bRoomLanding {
		t.Errorf("portal home loc = %v", p.Location())
	}
	fs.varbits[batch3bPortalVarbit] = 0
	batch3b.batch3bGoThroughAfterWarning(&game.NpcDialogueActionEvent{
		Player: p, NPCID: batch3bOddensteinID, Text: batch3bGoThroughAction,
	})
	if p.Location() != batch3bRoomLanding {
		t.Error("crossed with portal closed")
	}

	// Insulated boots worn: straight through, no warning.
	h.emits = nil
	p.Equipment().SetItem(game.FeetSlot, game.NewItem(7159, 1))
	batch3b.batch3bEnterRift(&plugins.ObjectInteractionEvent{Player: p})
	if p.Location() != batch3bPlaneLanding || len(h.emitNamed("npc-dialogue:start")) != 0 {
		t.Errorf("boots crossing loc=%v starts=%v", p.Location(), h.emits)
	}
}

func TestBatch3bPineapplePlant(t *testing.T) {
	h := batch3bReset()
	objects := &batch3bFakeObjects{}
	batch3b.objects = objects
	p, fs := batch2bTestPlayer(game.Location{X: 2760, Y: 3156, Z: 0})
	plant := game.NewGameObject(1408, game.Location{X: 2760, Y: 3157, Z: 0}, 10, 0, nil)

	// Pick: a tick later pineapple, spam line, sound,
	// world:picked, plant one stage down (1409).
	if !batch3b.batch3bPickPineapple(&plugins.ObjectInteractionEvent{
		Player: p, Object: plant, ObjectID: 1408,
	}) {
		t.Fatal("pick not handled")
	}
	h.runNext(t, 1)
	if p.Inventory().GetAmount(batch3bPineappleID) != 1 {
		t.Errorf("pineapples = %d, want 1", p.Inventory().GetAmount(batch3bPineappleID))
	}
	if len(fs.typed) != 1 || fs.typed[0] != batch3bPineapplePicked {
		t.Errorf("typed = %v", fs.typed)
	}
	if len(fs.sounds) != 1 || fs.sounds[0] != batch3bPineappleSound {
		t.Errorf("sounds = %v", fs.sounds)
	}
	picked := h.emitNamed("world:picked")
	if len(picked) != 1 {
		t.Fatalf("world:picked emits = %d", len(picked))
	}
	if m := picked[0].(map[string]any); m["itemId"] != batch3bPineappleID || m["plant"] != "Pineapple Plant" {
		t.Errorf("world:picked = %v", m)
	}
	entry := batch3b.plants[batch3bPlantKey(plant.Location())]
	if entry == nil || entry.stage != 1 || entry.object.ID() != 1409 {
		t.Fatalf("entry after pick = %+v", entry)
	}

	// Regrow after 100 ticks restores the full base plant.
	h.runNext(t, batch3bPineappleRegrow)
	if len(batch3b.plants) != 0 {
		t.Errorf("plants after regrow = %v, want empty", batch3b.plants)
	}
	last := objects.registered[len(objects.registered)-1]
	if last != plugins.GameObject(plant) {
		t.Errorf("regrow registered %v, want base plant", last)
	}

	// Pick down to bare, then bare comes back full.
	current := plugins.GameObject(plant)
	for stage := 0; stage < len(batch3bPineappleStages); stage++ {
		batch3b.batch3bPickPineapple(&plugins.ObjectInteractionEvent{
			Player: p, Object: current, ObjectID: current.ID(),
		})
		h.runNext(t, 1)
		entry = batch3b.plants[batch3bPlantKey(plant.Location())]
		if entry == nil {
			t.Fatalf("stage %d: plant untracked", stage)
		}
		// Cancel the pending regrow capture so the next
		// pick's arrival is the next scheduled action.
		h.scheduled = h.scheduled[:len(h.scheduled)-1]
		current = entry.object
	}
	if current.ID() != batch3bPineappleBare {
		t.Fatalf("after last pick id = %d, want bare %d", current.ID(), batch3bPineappleBare)
	}
	// Bare Pick falls through (no recorded answer).
	if batch3b.batch3bPickPineapple(&plugins.ObjectInteractionEvent{
		Player: p, Object: current, ObjectID: batch3bPineappleBare,
	}) {
		t.Error("bare plant pick claimed")
	}
	batch3b.batch3bRegrowPlant(batch3bPlantKey(plant.Location()), entry)
	h.runNext(t, batch3bPineappleRegrow)
	if len(batch3b.plants) != 0 {
		t.Error("bare plant did not come back full")
	}

	// Full pack: Pickable's line, no pick scheduled.
	for slot := 0; slot < 28; slot++ {
		p.Inventory().SetItem(slot, game.NewItem(995, 1))
	}
	fs.messages = nil
	if !batch3b.batch3bPickPineapple(&plugins.ObjectInteractionEvent{
		Player: p, Object: plant, ObjectID: 1408,
	}) {
		t.Fatal("full-pack pick not handled")
	}
	if !fs.hasMessage(batch3bInventoryFull) || len(h.scheduled) != 0 {
		t.Errorf("full-pack messages=%v scheduled=%d", fs.messages, len(h.scheduled))
	}
}

func TestBatch3bBirdBath(t *testing.T) {
	h := batch3bReset()
	p, fs := batch2bTestPlayer(game.Location{X: 1500, Y: 3200, Z: 0})

	// Vessel on bath refuses; other items fall through.
	if !batch3b.batch3bVesselOnBirdBath(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: batch3bBucketID,
	}) || !fs.hasMessage(batch3bBirdBathNoWater) {
		t.Errorf("bucket on bath messages=%v", fs.messages)
	}
	if batch3b.batch3bVesselOnBirdBath(&plugins.ItemOnObjectEvent{
		Player: p, ItemID: 995,
	}) {
		t.Error("coins on bath claimed")
	}

	// Drink-from asks two ticks later; moving voids it.
	batch3b.batch3bDrinkFromBirdBath(&plugins.ObjectInteractionEvent{Player: p})
	p.SetLocation(game.Location{X: 1501, Y: 3200, Z: 0})
	h.runNext(t, 2)
	if p.GetDialogueManager() != nil && p.GetDialogueManager().IsActive() {
		t.Error("question opened after moving away")
	}
	p.SetLocation(game.Location{X: 1500, Y: 3200, Z: 0})
	batch3b.batch3bDrinkFromBirdBath(&plugins.ObjectInteractionEvent{Player: p})
	h.runNext(t, 2)
	if p.GetDialogueManager() == nil || !p.GetDialogueManager().IsActive() {
		t.Fatal("question did not open")
	}

	// Yes (resume option 1) drinks: outcome 3 (Defence +2)
	// two ticks later, with emit and the player's line.
	batch3b.rand = func() float64 { return 0.6 } // index 2
	defenceBefore := p.Skills().CurrentLevel(game.SkillDefence)
	current := p.GetDialogueManager().GetCurrent()
	option, ok := current.(*game.OptionDialogue)
	if !ok {
		t.Fatalf("current dialogue = %T, want OptionDialogue", current)
	}
	if option.GetTitle() != batch3bBirdBathQuestion {
		t.Errorf("question title = %q", option.GetTitle())
	}
	option.Execute(1)
	h.runNext(t, 2)
	if got := p.Skills().CurrentLevel(game.SkillDefence); got != defenceBefore+2 {
		t.Errorf("defence = %d, want %d", got, defenceBefore+2)
	}
	drank := h.emitNamed("bird-bath:drank")
	if len(drank) != 1 || drank[0].(*BirdBathDrankEvent).Outcome != 3 {
		t.Errorf("bird-bath:drank = %v, want outcome 3", drank)
	}
	if !fs.hasString(batch3bBirdBathOutcomes[2].line) {
		t.Errorf("outcome line strings = %v", fs.strings)
	}
	if len(fs.sounds) == 0 || fs.sounds[len(fs.sounds)-1] != batch3bBirdBathSound {
		t.Errorf("drink sounds = %v", fs.sounds)
	}

	// Damage outcome queues 1; poison outcome poisons.
	batch3b.rand = func() float64 { return 0.3 } // index 1
	queued := p.GetCombat().HitQueue().QueuedDamage()
	batch3b.batch3bDrinkBirdBath(p)
	batch3b.batch3bDrinkBirdBath(p) // second drink: no second outcome
	h.runNext(t, 2)
	if got := p.GetCombat().HitQueue().QueuedDamage() - queued; got != 1 {
		t.Errorf("damage outcome queued = %d, want 1", got)
	}
	if len(h.scheduled) != 0 {
		t.Errorf("second drink scheduled %d actions", len(h.scheduled))
	}
	batch3b.rand = func() float64 { return 0.99 } // index 3
	batch3b.batch3bDrinkBirdBath(p)
	h.runNext(t, 2)
	if !p.Mobile.IsPoisoned() {
		t.Error("poison outcome did not poison")
	}
}
