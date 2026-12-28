package upstreamdelta

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// --- harness (batch4b-prefixed: sibling files share this
// package; the base fake session is batch2b's) ---

type batch4bScheduled struct {
	delay     int
	fn        func()
	cancelled bool
}

type batch4bHarness struct {
	scheduled []*batch4bScheduled
	emits     []batch4bEmit
	questDone map[string]bool
}

type batch4bEmit struct {
	name    string
	payload any
}

func batch4bReset() *batch4bHarness {
	batch4b = newBatch4bState()
	h := &batch4bHarness{questDone: map[string]bool{}}
	batch4b.scheduleDelay = func(delay int, fn func()) func() {
		entry := &batch4bScheduled{delay: delay, fn: fn}
		h.scheduled = append(h.scheduled, entry)
		return func() { entry.cancelled = true }
	}
	batch4b.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch4bEmit{name, payload})
		if request, ok := payload.(*game.QuestStateRequest); ok {
			request.Complete = h.questDone[request.Key]
			request.Answered = true
		}
	}
	return h
}

// runTicks runs every scheduled action whose delay has
// elapsed, tick by tick, including ones scheduled while
// running.
func (h *batch4bHarness) runTicks(ticks int) {
	for tick := 0; tick < ticks; tick++ {
		var due []*batch4bScheduled
		var pending []*batch4bScheduled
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

func (h *batch4bHarness) emitNamed(name string) []any {
	var out []any
	for _, e := range h.emits {
		if e.name == name {
			out = append(out, e.payload)
		}
	}
	return out
}

type batch4bFakeSession struct {
	*batch2bFakeSession
	cameraResets int
	cameraMoves  int
	cameraLooks  int
	subIfaces    []int
	closedSubs   []int
	mounts       []int
	tabs         []int
	packets      int
	contentData  []protocol.ContentDataset
	soundDelays  []int
}

func newBatch4bFakeSession() *batch4bFakeSession {
	return &batch4bFakeSession{batch2bFakeSession: newBatch2bFakeSession()}
}

func (f *batch4bFakeSession) SendCameraShake(int, int, int, int) {}
func (f *batch4bFakeSession) SendCameraReset()                   { f.cameraResets++ }
func (f *batch4bFakeSession) SendCameraMoveTo(int, int, int, protocol.CameraMotion) {
	f.cameraMoves++
}
func (f *batch4bFakeSession) SendCameraLookAt(int, int, int, protocol.CameraMotion) {
	f.cameraLooks++
}
func (f *batch4bFakeSession) SendSubInterface(_, groupID, _ int) {
	f.subIfaces = append(f.subIfaces, groupID)
}
func (f *batch4bFakeSession) CloseSubInterface(targetUID int) {
	f.closedSubs = append(f.closedSubs, targetUID)
}
func (f *batch4bFakeSession) MountSubInterfaceWithOptions(_, groupID, _ int, _ protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	f.mounts = append(f.mounts, groupID)
	return nil
}
func (f *batch4bFakeSession) SendTabInterface(_, interfaceID int) {
	f.tabs = append(f.tabs, interfaceID)
}
func (f *batch4bFakeSession) SendGameframeTabSetup(int) {}
func (f *batch4bFakeSession) SendPacket([]byte)         { f.packets++ }
func (f *batch4bFakeSession) SendContentData(_ string, datasets []protocol.ContentDataset) {
	f.contentData = append(f.contentData, datasets...)
}
func (f *batch4bFakeSession) SendSoundEffect(id, _, delay, _ int) {
	f.sounds = append(f.sounds, id)
	f.soundDelays = append(f.soundDelays, delay)
}

func batch4bTestPlayer(loc game.Location) (*game.Player, *batch4bFakeSession) {
	p := game.NewPlayer("batch4b", loc)
	p.SetRegistered(true)
	p.GetCombat()
	fs := newBatch4bFakeSession()
	p.Session = fs
	return p, fs
}

type batch4bObject struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o batch4bObject) ID() int                 { return o.id }
func (o batch4bObject) Location() game.Location { return o.loc }
func (o batch4bObject) Type() int               { return o.typ }
func (o batch4bObject) Face() int               { return o.face }

func TestBatch4BPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{FireOfEternalLightPlugin, "FireOfEternalLight", true},
		{BabaYagasHousePlugin, "BabaYagasHouse", true},
		{MuseumCampPlugin, "MuseumCamp", true},
		{CharredIslandPlugin, "CharredIsland", true},
		{CustomAnimationsPlugin, "CustomAnimations", false},
		{BellshroomPlugin, "Bellshroom", true},
		{DorgeshKaanTrainPlugin, "DorgeshKaanTrain", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v register=%v",
				c.name, c.plugin.Name, c.plugin.Members, c.plugin.Register != nil)
		}
	}
	// Hub smoke: all seven load together on a members
	// world. CustomAnimations reads the (absent) asset
	// document under a temp root: the empty set.
	batch4bReset()
	batch4b.assetsRoot = t.TempDir()
	hub := plugins.NewHub([]plugins.Plugin{
		FireOfEternalLightPlugin, BabaYagasHousePlugin, MuseumCampPlugin,
		CharredIslandPlugin, CustomAnimationsPlugin, BellshroomPlugin,
		DorgeshKaanTrainPlugin,
	}, plugins.HubOptions{MembersWorld: true})
	hub.SetTaskManager(game.NewTaskManager())
	hub.Load()
	if len(batch4b.customRows) != 0 {
		t.Errorf("custom rows = %v, want empty", batch4b.customRows)
	}
}

// batch4bFakeDefs makes the salts stack, as the cache
// does; without definitions every unit takes a slot.
type batch4bFakeDefs struct{}

func (batch4bFakeDefs) IsStackable(id int) bool {
	return id == batch4bTeSaltID || id == batch4bEfhSaltID || id == batch4bUrtSaltID
}
func (batch4bFakeDefs) IsNoted(int) bool          { return false }
func (batch4bFakeDefs) WeightGrams(int) int       { return 0 }
func (batch4bFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch4bFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch4bFakeDefs) Requirements(int) []int    { return nil }
func (batch4bFakeDefs) CombatRequirement(int) int { return 0 }
func (batch4bFakeDefs) IsTradeable(int) bool      { return true }
func (batch4bFakeDefs) IsSellable(int) bool       { return true }
func (batch4bFakeDefs) IsDropable(int) bool       { return true }
func (batch4bFakeDefs) UnNote(id int) int         { return id }
func (batch4bFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch4bFakeDefs) ItemName(int) string       { return "" }
func (batch4bFakeDefs) IsMembersItem(int) bool    { return false }

func TestBatch4BFireOfEternalLight(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 1748, Y: 5237, Z: 0})
	p.SetItemDefinitions(batch4bFakeDefs{})
	build := func(objectID int) bool {
		return batch4b.batch4bBuildFire(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: objectID,
			Object: batch4bObject{id: objectID, loc: p.Location()},
		})
	}
	// A pit that is not one of the three falls through.
	if build(99999) {
		t.Fatal("unknown pit claimed")
	}
	// Quest incomplete: the Wiki line, nothing else.
	if !build(33336) || !fs.hasMessage(batch4bFireQuestMessage) {
		t.Fatalf("quest refusal messages=%v", fs.messages)
	}
	h.questDone[batch4bFireQuestKey] = true
	// Levels/tools missing: silent refusal.
	fs.messages = nil
	if !build(33336) || len(fs.messages) != 0 {
		t.Fatalf("level refusal messages=%v, want silent", fs.messages)
	}
	p.Skills().SetLevel(game.SkillConstruction, 35)
	p.Skills().SetLevel(game.SkillFiremaking, 66)
	p.Inventory().Adds(batch4bHammerID, 1)
	p.Equipment().Set(game.WeaponSlot, game.NewItem(batch4bAmysSawOffhandID, 1))
	p.Inventory().Adds(batch4bTinderboxID, 1)
	// Short of materials: the recorded line.
	if !build(33336) || !fs.hasMessage(batch4bFireMaterialsMsg) {
		t.Fatalf("materials refusal messages=%v", fs.messages)
	}
	for _, material := range batch4bFireMaterials {
		p.Inventory().Adds(material[0], material[1])
	}
	fmXP := p.Skills().Experience(game.SkillFiremaking)
	constrXP := p.Skills().Experience(game.SkillConstruction)
	if !build(33336) {
		t.Fatal("build refused with everything carried")
	}
	if p.GetAttribute("fire-of-eternal-light:mole-hole") != true {
		t.Error("built attribute not set")
	}
	if fs.varbits[6532] != 1 {
		t.Errorf("fire varbit = %d, want 1", fs.varbits[6532])
	}
	for _, material := range batch4bFireMaterials {
		if got := p.Inventory().GetAmount(material[0]); got != 0 {
			t.Errorf("material %d left = %d, want 0", material[0], got)
		}
	}
	if got := p.Skills().Experience(game.SkillFiremaking) - fmXP; got != 300 {
		t.Errorf("firemaking xp = %d, want 300", got)
	}
	if got := p.Skills().Experience(game.SkillConstruction) - constrXP; got != 350 {
		t.Errorf("construction xp = %d, want 350", got)
	}
	if len(fs.sounds) != 2 || fs.sounds[0] != 938 || fs.sounds[1] != 2596 || fs.soundDelays[1] != 30 {
		t.Errorf("sounds = %v delays %v", fs.sounds, fs.soundDelays)
	}
	// Already built: claimed, no second charge.
	if !build(33336) || fs.varbits[6532] != 1 {
		t.Error("rebuild not a quiet claim")
	}
	// Login restores the built fire's varbit only.
	fs.varbits = map[int]int{}
	batch4b.batch4bRestoreFires(&plugins.PlayerLoginEvent{Player: p})
	if fs.varbits[6532] != 1 || len(fs.varbits) != 1 {
		t.Errorf("login varbits = %v", fs.varbits)
	}
}

func TestBatch4BBabaYagasHouse(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 2085, Y: 3932, Z: 0})
	// Another NPC named House declines by id.
	if batch4b.batch4bGoInside(&plugins.NpcInteractionEvent{Player: p, NpcID: 1234}) {
		t.Fatal("wrong npc claimed")
	}
	if !batch4b.batch4bGoInside(&plugins.NpcInteractionEvent{Player: p, NpcID: batch4bHouseNPCID}) {
		t.Fatal("go-inside refused")
	}
	h.runTicks(1)
	if p.Location() != batch4bBabaInside {
		t.Fatalf("inside location = %v", p.Location())
	}
	h.runTicks(1)
	if p.GetAttribute(batch4bBabaShaking) != true || len(fs.sounds) != 1 || fs.sounds[0] != 1692 {
		t.Errorf("shake attr=%v sounds=%v", p.GetAttribute(batch4bBabaShaking), fs.sounds)
	}
	// The door out: claimed from the door system, beside
	// the house (at spawn, first offset with rand 0).
	batch4b.rand = func() float64 { return 0 }
	door := &doors.DoorToggleEvent{
		Player: p, ObjectID: batch4bHouseDoorID,
		Object: batch4bObject{id: batch4bHouseDoorID, loc: game.Location{X: 2451, Y: 4644, Z: 0}},
	}
	batch4b.batch4bOpenHouseDoor(door)
	if !door.Handled {
		t.Fatal("door not claimed")
	}
	h.runTicks(1)
	want := game.Location{X: 2083, Y: 3928, Z: 0}
	if p.Location() != want {
		t.Errorf("exit location = %v, want %v", p.Location(), want)
	}
	if p.GetAttribute(batch4bBabaShaking) != nil || fs.cameraResets != 1 {
		t.Errorf("shake after exit attr=%v resets=%d", p.GetAttribute(batch4bBabaShaking), fs.cameraResets)
	}
	// Leaving the interior another way ends the shake
	// once; a logout leave does not.
	area := batch4b.batch4bBabaInteriorArea()
	p.SetLocation(batch4bBabaInside)
	area.Enter(p)
	p.SetAttribute(batch4bBabaShaking, true)
	area.Leave(p, false)
	if fs.cameraResets != 2 || p.GetAttribute(batch4bBabaShaking) != nil {
		t.Errorf("area leave resets=%d attr=%v", fs.cameraResets, p.GetAttribute(batch4bBabaShaking))
	}
	// Exit tile skips a blocked offset; the house is
	// found where it walked to.
	house := game.NewNPC(batch4bHouseNPCID, game.Location{X: 2100, Y: 3940, Z: 0})
	house.SetRegistered(true)
	batch4b.npcs = func() []*game.NPC { return []*game.NPC{house} }
	batch4b.region = batch4bFakeRegion{blocked: map[game.Location]bool{
		{X: 2101, Y: 3939, Z: 0}: true,
	}}
	if got := batch4b.batch4bBabaExitTile(); got != (game.Location{X: 2099, Y: 3941, Z: 0}) {
		t.Errorf("exit tile = %v, want the second offset", got)
	}
}

type batch4bFakeRegion struct {
	blocked map[game.Location]bool
}

func (r batch4bFakeRegion) BlockedInArea(pos game.Location, _ *game.PrivateArea) bool {
	return r.blocked[pos]
}

func TestBatch4BMuseumCamp(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 3750, Y: 3800, Z: 0})
	chest := batch4bMuseumBuildNamed("Chest pieces")
	build := batch4b.batch4bMuseumBuildImprovement(chest)
	event := func() *plugins.ObjectInteractionEvent {
		return &plugins.ObjectInteractionEvent{
			Player: p, ObjectID: chest.loc,
			Object: batch4bObject{id: chest.loc, loc: p.Location()},
		}
	}
	// Level refusal: message and box.
	if !build(event()) || !fs.hasMessage("You need at least level 21 Construction to build that.") {
		t.Fatalf("level refusal messages=%v", fs.messages)
	}
	p.Skills().SetLevel(game.SkillConstruction, 29)
	// Hammer refusal.
	fs.messages = nil
	if !build(event()) || !fs.hasMessage("You need a hammer to build that.") {
		t.Fatalf("hammer refusal messages=%v", fs.messages)
	}
	p.Inventory().Adds(batch4bImcandoHammerID, 1)
	// Missing list in recorded order, nails last.
	fs.messages = nil
	if !build(event()) ||
		!fs.hasMessage("You need 2 x Oak plank, 1 x Iron bar, 5 x Nails to build that.") {
		t.Fatalf("missing refusal messages=%v", fs.messages)
	}
	p.Inventory().Adds(8778, 2)
	p.Inventory().Adds(2351, 1)
	p.Inventory().Adds(4820, 5) // iron nails
	xp := p.Skills().Experience(game.SkillConstruction)
	if !build(event()) {
		t.Fatal("build refused")
	}
	// A second click while building is a quiet claim.
	if !build(event()) {
		t.Fatal("second click not claimed")
	}
	h.runTicks(1)
	if !batch4bMuseumIsBuilt(p, chest) || fs.varbits[5800] != 1 ||
		!fs.hasMessage("You build the bank chest.") {
		t.Errorf("built=%v varbit=%d messages=%v",
			batch4bMuseumIsBuilt(p, chest), fs.varbits[5800], fs.messages)
	}
	if got := p.Skills().Experience(game.SkillConstruction) - xp; got != 250 {
		t.Errorf("xp = %d, want 250", got)
	}
	if p.Inventory().GetAmount(8778) != 0 || p.Inventory().GetAmount(4820) != 0 {
		t.Error("materials/nails not consumed")
	}
	// Cooking pot wants its tinderbox first.
	pot := batch4bMuseumBuildNamed("Fire pit")
	fs.messages = nil
	batch4b.batch4bMuseumBuildImprovement(pot)(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: pot.loc, Object: batch4bObject{id: pot.loc, loc: p.Location()},
	})
	if !fs.hasMessage("You need a tinderbox to build the cooking pot.") {
		t.Errorf("tinderbox refusal messages=%v", fs.messages)
	}
	// The dog: Pet animates, lines now and two ticks on;
	// another dog declines.
	if batch4b.batch4bPetDog(&plugins.NpcInteractionEvent{Player: p, NpcID: 9999}) {
		t.Fatal("other dog claimed")
	}
	fs.messages = nil
	if !batch4b.batch4bPetDog(&plugins.NpcInteractionEvent{Player: p, NpcID: batch4bDogNPCID}) {
		t.Fatal("pet refused")
	}
	if !fs.hasMessage("You pet the dog...") {
		t.Errorf("pet messages=%v", fs.messages)
	}
	h.runTicks(2)
	if !fs.hasMessage("He stretches out even further on the warm ground.") {
		t.Errorf("pet reply messages=%v", fs.messages)
	}
	// Login re-sends built varbits.
	fs.varbits = map[int]int{}
	batch4b.batch4bMuseumLogin(&plugins.PlayerLoginEvent{Player: p})
	if fs.varbits[5800] != 1 || len(fs.varbits) != 1 {
		t.Errorf("login varbits = %v", fs.varbits)
	}
}

func TestBatch4BCharredIsland(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 2637, Y: 2414, Z: 0})
	climb := func() bool {
		return batch4b.batch4bCharredClimbDown(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: batch4bCharredHoleID,
			Object: batch4bObject{id: batch4bCharredHoleID, loc: game.Location{X: 2636, Y: 2415, Z: 0}},
		})
	}
	// No rope: the sheer-drop box.
	if !climb() || !fs.hasString(batch4bCharredNeedsRope) {
		t.Fatalf("needs-rope strings=%v", fs.strings)
	}
	// The dungeon rope claim climbs back up.
	claim := &ladders.ClimbClaimEvent{Player: p, ObjectID: batch4bCharredRopeLocID}
	batch4b.batch4bCharredClaimRope(claim)
	if !claim.Handled || len(h.emitNamed("ladders:climbUp")) != 1 {
		t.Fatalf("rope claim handled=%v emits=%v", claim.Handled, h.emits)
	}
	up := h.emitNamed("ladders:climbUp")[0].(*ladders.ClimbEvent)
	if up.Destination == nil || *up.Destination != batch4bCharredIslandLanding {
		t.Errorf("climb-up destination = %v", up.Destination)
	}
	// Tie the rope (the prompt's Yes leg).
	p.Inventory().Adds(batch4bRopeID, 1)
	batch4b.batch4bCharredTie(p)
	if !batch4bCharredRoped(p) || fs.varbits[batch4bCharredRopedVarbit] != 1 ||
		p.Inventory().GetAmount(batch4bRopeID) != 0 {
		t.Errorf("roped=%v varbit=%d ropes=%d",
			batch4bCharredRoped(p), fs.varbits[batch4bCharredRopedVarbit],
			p.Inventory().GetAmount(batch4bRopeID))
	}
	// Roped: climb down to the dungeon landing.
	if !climb() || len(h.emitNamed("ladders:climbDown")) != 1 {
		t.Fatalf("climb-down emits=%v", h.emits)
	}
	down := h.emitNamed("ladders:climbDown")[0].(*ladders.ClimbEvent)
	if down.Destination == nil || *down.Destination != batch4bCharredDungeonLanding {
		t.Errorf("climb-down destination = %v", down.Destination)
	}
	// The chest: locked, then the key breaks and paint
	// comes, then paint without end.
	open := func() bool {
		return batch4b.batch4bCharredOpenChest(&plugins.ObjectInteractionEvent{
			Player: p, ObjectID: batch4bCharredChestID,
			Object: batch4bObject{id: batch4bCharredChestID, loc: p.Location()},
		})
	}
	if !open() || !fs.hasMessage(batch4bCharredLocked) {
		t.Fatalf("locked messages=%v", fs.messages)
	}
	answer := &CharredChestUnlockedEvent{Player: p}
	batch4b.batch4bCharredAnswerUnlocked(answer)
	if answer.Unlocked {
		t.Error("unlocked answered true before the key")
	}
	p.Inventory().Adds(batch4bCharredKeyID, 1)
	if !batch4b.batch4bCharredUseKey(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: batch4bCharredChestID, ItemID: batch4bCharredKeyID,
		Object: batch4bObject{id: batch4bCharredChestID, loc: p.Location()},
	}) {
		t.Fatal("key use refused")
	}
	if !batch4bCharredUnlocked(p) || p.Inventory().GetAmount(batch4bCharredKeyID) != 0 ||
		p.Inventory().GetAmount(batch4bPaintID) != 1 {
		t.Errorf("unlocked=%v key=%d paint=%d", batch4bCharredUnlocked(p),
			p.Inventory().GetAmount(batch4bCharredKeyID), p.Inventory().GetAmount(batch4bPaintID))
	}
	if len(h.emitNamed("collection-log:obtain")) != 1 {
		t.Errorf("collection-log emits=%v", h.emits)
	}
	if !open() || p.Inventory().GetAmount(batch4bPaintID) != 2 ||
		!fs.hasMessage(batch4bCharredTakePaint) {
		t.Errorf("second paint=%d messages=%v", p.Inventory().GetAmount(batch4bPaintID), fs.messages)
	}
	batch4b.batch4bCharredAnswerUnlocked(answer)
	if !answer.Unlocked {
		t.Error("unlocked answered false after the key")
	}
}

func TestBatch4BBellshroom(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 3670, Y: 3740, Z: 0})
	shroom := batch4bObject{id: batch4bBellshroomID, loc: game.Location{X: 3669, Y: 3740, Z: 0}, typ: 10}
	if !batch4b.batch4bBellInvestigate(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch4bBellshroomID, Object: shroom,
	}) || !fs.hasString(batch4bBellHungry) {
		t.Fatalf("investigate strings=%v", fs.strings)
	}
	// Search Charles: diary once, then the owned line.
	search := func() bool {
		return batch4b.batch4bSearchCharles(&plugins.NpcInteractionEvent{
			Player: p, NpcID: batch4bCharlesNPCID,
		})
	}
	if !search() || p.Inventory().GetAmount(batch4bDiaryID) != 1 ||
		!fs.hasMessage(batch4bBellDiaryTaken) {
		t.Fatalf("search diary=%d messages=%v", p.Inventory().GetAmount(batch4bDiaryID), fs.messages)
	}
	if !search() || p.Inventory().GetAmount(batch4bDiaryID) != 1 ||
		!fs.hasString(batch4bBellAlreadyOwned) {
		t.Errorf("repeat search diary=%d strings=%v", p.Inventory().GetAmount(batch4bDiaryID), fs.strings)
	}
	// Feed breadcrumbs: the swallow on the recorded
	// ticks.
	p.Inventory().Adds(7515, 1)
	if !batch4b.batch4bBellFeed(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: batch4bBellshroomID, ItemID: 7515, Object: shroom,
	}) {
		t.Fatal("feed refused")
	}
	// A second feed while swallowing is ignored.
	if !batch4b.batch4bBellFeed(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: batch4bBellshroomID, ItemID: 7515, Object: shroom,
	}) {
		t.Fatal("second feed not claimed")
	}
	h.runTicks(1) // eat
	if p.Inventory().GetAmount(7515) != 0 {
		t.Error("breadcrumbs not eaten at tick 1")
	}
	h.runTicks(2) // swallow anim/sound
	if len(fs.objectAnims) != 1 || fs.objectAnims[0] != batch4bBellSwallowSeq {
		t.Errorf("object anims = %v", fs.objectAnims)
	}
	h.runTicks(1) // fade out
	if len(fs.mounts) != 1 || fs.mounts[0] != batch4bFadeInterfaceID {
		t.Errorf("fade mounts = %v", fs.mounts)
	}
	h.runTicks(1) // move
	if p.Location() != batch4bBellClearing {
		t.Fatalf("clearing location = %v", p.Location())
	}
	h.runTicks(1) // say + fade in
	if text, _, ok := p.LastForceChat(); !ok || text != batch4bBellSay {
		t.Errorf("force chat = %q ok=%v", text, ok)
	}
	h.runTicks(2) // close
	if len(fs.closedSubs) != 1 || batch4b.swallowing[p] {
		t.Errorf("closed=%v swallowing=%v", fs.closedSubs, batch4b.swallowing[p])
	}
	if p.MovementQueue().IsMovementBlocked() {
		t.Error("movement still blocked after the swallow")
	}
}

func TestBatch4BDorgeshKaanTrain(t *testing.T) {
	h := batch4bReset()
	p, fs := batch4bTestPlayer(game.Location{X: 2479, Y: 5538, Z: 0})
	dorgesh := batch4bTrainStations["dorgesh"].zone
	// Quest incomplete: stepping in does nothing.
	batch4b.batch4bTrainBoard(p, dorgesh)
	if len(fs.messages) != 0 || batch4b.waiting[p] != nil {
		t.Fatalf("boarded without the quest: %v", fs.messages)
	}
	h.questDone[batch4bTrainQuestKey] = true
	batch4b.batch4bTrainBoard(p, dorgesh)
	if !fs.hasMessage("The train will leave for Keldagrim shortly.") {
		t.Fatalf("board messages=%v", fs.messages)
	}
	// Stepping out cancels the departure.
	batch4b.batch4bTrainAlight(p, dorgesh)
	h.runTicks(batch4bTrainDepartTicks)
	if batch4b.riding[p] != nil {
		t.Fatal("departed after stepping out")
	}
	// Board again and ride.
	batch4b.batch4bTrainBoard(p, dorgesh)
	h.runTicks(batch4bTrainDepartTicks)
	if batch4b.riding[p] == nil || !fs.hasMessage("The train takes you to Keldagrim.") {
		t.Fatalf("depart messages=%v", fs.messages)
	}
	h.runTicks(batch4bTrainSceneTick)
	if p.Location() != batch4bTrainSceneAt || fs.varbits[batch4bFovClampVarbit] != 1 {
		t.Errorf("scene location=%v fov=%d", p.Location(), fs.varbits[batch4bFovClampVarbit])
	}
	h.runTicks(1) // fade in + camera
	if fs.cameraMoves != 1 || fs.cameraLooks != 1 {
		t.Errorf("camera moves=%d looks=%d", fs.cameraMoves, fs.cameraLooks)
	}
	h.runTicks(batch4bTrainArriveTick - batch4bTrainFadeInTick)
	want := game.Location{X: 2444, Y: 5533, Z: 0} // mirror of 2479,5538
	if p.Location() != want {
		t.Fatalf("arrival = %v, want %v", p.Location(), want)
	}
	h.runTicks(1) // restore + re-board
	if batch4b.riding[p] != nil || batch4b.waiting[p] == nil {
		t.Errorf("after arrival riding=%v waiting=%v", batch4b.riding[p], batch4b.waiting[p])
	}
	if !fs.hasMessage("The train will leave for Dorgesh-Kaan shortly.") {
		t.Errorf("re-board messages=%v", fs.messages)
	}
	if len(h.emitNamed("diary:task")) != 1 {
		t.Errorf("diary emits=%v", h.emits)
	}
	if fs.varbits[batch4bFovClampVarbit] != 0 {
		t.Errorf("fov after ride = %d", fs.varbits[batch4bFovClampVarbit])
	}
	// Logout mid-ride saves at the arrival tile.
	h.runTicks(batch4bTrainDepartTicks) // depart back
	h.runTicks(batch4bTrainSceneTick)   // into the scene
	batch4b.batch4bTrainLogout(&plugins.PlayerLogoutEvent{Player: p})
	wantBack := game.Location{X: 2479, Y: 5538, Z: 0}
	if p.Location() != wantBack || batch4b.riding[p] != nil {
		t.Errorf("logout location=%v riding=%v", p.Location(), batch4b.riding[p])
	}
}

func TestBatch4BCustomAnimations(t *testing.T) {
	batch4bReset()
	root := t.TempDir()
	batch4b.assetsRoot = root
	// One animation with a custom frame map, one graphic
	// pointing at a model asset and the animation.
	animDir := filepath.Join(root, "data", "assets", "animation", "0123abcd")
	if err := os.MkdirAll(filepath.Join(animDir, "frames"), 0o755); err != nil {
		t.Fatal(err)
	}
	// seq.dat: op1, 1 frame, length 5, frame id 7<<16|3.
	seq := []byte{1, 0, 1, 0, 5, 0, 3, 0, 7, 0}
	if err := os.WriteFile(filepath.Join(animDir, "seq.dat"), seq, 0o644); err != nil {
		t.Fatal(err)
	}
	// Frame: custom frame map 30000, 1 slot, flag 1
	// (x), one smart value 10.
	frame := []byte{0x75, 0x30, 1, 1, 10}
	if err := os.WriteFile(filepath.Join(animDir, "frames", "7-3.dat"), frame, 0o644); err != nil {
		t.Fatal(err)
	}
	// Frame map 30000: 1 slot, type 0, 0 labels.
	if err := os.WriteFile(filepath.Join(animDir, "framemap-30000.dat"), []byte{1, 0, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	graphicDir := filepath.Join(root, "data", "assets", "graphic", "4567efab")
	if err := os.MkdirAll(graphicDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// spotanim.dat: op1 model (u16, replaced), op2 seq.
	spotanim := []byte{1, 0, 9, 2, 0, 9, 0}
	if err := os.WriteFile(filepath.Join(graphicDir, "spotanim.dat"), spotanim, 0o644); err != nil {
		t.Fatal(err)
	}
	document := map[string]any{
		"version": 1,
		"rows":    []any{},
		"assets": []any{
			map[string]any{"kind": "model", "id": 1000000, "name": "test_model", "file": "model/aaaa.dat"},
			map[string]any{"kind": "animation", "id": 50000, "name": "test_anim", "file": "animation/0123abcd"},
			map[string]any{"kind": "graphic", "id": 50001, "name": "test_graphic", "file": "graphic/4567efab", "model": 1000000, "animation": 50000},
		},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "data", "definitions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "definitions", "custom-definitions.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := batch4b.batch4bLoadCustomAnimations(); err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(batch4b.customRows) != 2 {
		t.Fatalf("rows = %v", batch4b.customRows)
	}
	animRow := batch4b.customRows[0]
	if animRow["kind"] != "seq" || animRow["group"] != batch4bFirstFrameGroup {
		t.Errorf("anim row = %v", animRow)
	}
	// The seq now names frame group 30000, file 0.
	data, err := base64.StdEncoding.DecodeString(animRow["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	lengths, ids := batch4bFrameList(data[1 : len(data)-1])
	if len(lengths) != 1 || lengths[0] != 5 || ids[0] != batch4bFirstFrameGroup*65536 {
		t.Errorf("renumbered frames lengths=%v ids=%v", lengths, ids)
	}
	if _, ok := animRow["framemaps"].(map[string]any)["30000"]; !ok {
		t.Errorf("framemaps = %v", animRow["framemaps"])
	}
	graphicRow := batch4b.customRows[1]
	gdata, err := base64.StdEncoding.DecodeString(graphicRow["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	// op3 u32 model, op2 u16 animation, terminator.
	want := []byte{3, 0, 0x0f, 0x42, 0x40, 2, 0xc3, 0x50, 0}
	if string(gdata) != string(want) {
		t.Errorf("graphic data = %v, want %v", gdata, want)
	}
	if id, ok := Batch4BCustomSeqID("test_anim"); !ok || id != 50000 {
		t.Errorf("seq id = %d ok=%v", id, ok)
	}
	if id, ok := Batch4BCustomSpotanimID("test_graphic"); !ok || id != 50001 {
		t.Errorf("spotanim id = %d ok=%v", id, ok)
	}
	resource := batch4b.batch4bCustomAnimationsResource()
	if len(resource) != 2 || resource[0]["kind"] != "animation" ||
		resource[0]["frameGroup"] != batch4bFirstFrameGroup ||
		resource[1]["kind"] != "graphic" || resource[1]["model"] != 1000000 {
		t.Errorf("resource = %v", resource)
	}
	// Login sends one packet: reset + both rows.
	p, fs := batch4bTestPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	batch4b.batch4bSendCustomAnimations(&plugins.PlayerLoginEvent{Player: p})
	if len(fs.contentData) != 1 || fs.contentData[0].Key != batch4bCustomDataset ||
		len(fs.contentData[0].Rows) != 3 {
		t.Errorf("content data = %v", fs.contentData)
	}
	// A duplicate name fails the load.
	document["assets"] = append(document["assets"].([]any),
		map[string]any{"kind": "animation", "id": 50002, "name": "test_anim", "file": "animation/0123abcd"})
	raw, _ = json.Marshal(document)
	if err := os.WriteFile(filepath.Join(root, "data", "definitions", "custom-definitions.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := batch4b.batch4bLoadCustomAnimations(); err == nil ||
		!strings.Contains(err.Error(), "listed twice") {
		t.Errorf("duplicate load err = %v", err)
	}
}
