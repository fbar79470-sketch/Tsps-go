package magiccarpets

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

type fakeSession struct {
	messages []string
	varbits  map[int]int
	sounds   []int
	jingles  []int
	closed   []int
	tabs     [][2]int
	scripts  []int
	cameras  int
}

func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(int, int)                 {}
func (f *fakeSession) FlushTick(int64) error             { return nil }
func (f *fakeSession) Close(int, string)                 {}
func (f *fakeSession) IsOpen() bool                      { return true }
func (f *fakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *fakeSession) SendInterfaceRemoval()   {}
func (f *fakeSession) CloseSubInterface(u int) { f.closed = append(f.closed, u) }
func (f *fakeSession) SendTabInterface(t, g int) {
	f.tabs = append(f.tabs, [2]int{t, g})
}
func (f *fakeSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *fakeSession) SendSound(id, _, _ int) { f.sounds = append(f.sounds, id) }
func (f *fakeSession) SendJingle(id, _ int)   { f.jingles = append(f.jingles, id) }
func (f *fakeSession) SendCameraReset()       { f.cameras++ }
func (f *fakeSession) SendCameraMoveTo(int, int, int, protocol.CameraMotion) {
	f.cameras++
}
func (f *fakeSession) SendCameraLookAt(int, int, int, protocol.CameraMotion) {
	f.cameras++
}

type harness struct {
	s       *state
	p       *game.Player
	sess    *fakeSession
	quests  map[string]bool
	diary   bool
	cheap   bool
	diaryEv []*DiaryTaskEvent
}

func newHarness() *harness {
	h := &harness{quests: map[string]bool{}}
	h.s = &state{rides: map[*game.Player]*ride{}}
	h.s.tasks = game.NewTaskManager()
	h.s.emit = func(name string, payload any) {
		switch name {
		case "quest:is-complete":
			req := payload.(*game.QuestStateRequest)
			req.Complete = h.quests[req.Key]
			req.Answered = true
		case "diary:is-complete":
			payload.(*DiaryCompleteRequest).Complete = h.diary
		case "rogue-trader:cheap-flights":
			payload.(*CheapFlightsRequest).Cheap = h.cheap
		case "diary:task":
			h.diaryEv = append(h.diaryEv, payload.(*DiaryTaskEvent))
		}
	}
	h.p = game.NewPlayer("rider", game.Location{X: 3308, Y: 3110, Z: 0})
	h.p.SetItemDefinitions(fakeDefs{})
	h.sess = &fakeSession{}
	h.p.Session = h.sess
	return h
}

func (h *harness) giveCoins(n int) {
	h.p.Inventory().SetItem(0, game.NewItem(coinsID, n))
}

func TestDataShape(t *testing.T) {
	if len(stations) != 8 || len(routes) != 12 {
		t.Fatalf("stations/routes = %d/%d, want 8/12", len(stations), len(routes))
	}
	for _, rt := range routes {
		if stationByKey(rt.from) == nil || stationByKey(rt.to) == nil {
			t.Errorf("route %s>%s unknown station", rt.from, rt.to)
		}
		if len(rt.steps) == 0 || rt.land <= 0 {
			t.Errorf("route %s>%s empty", rt.from, rt.to)
		}
	}
}

func TestFare(t *testing.T) {
	h := newHarness()
	if got := h.s.fareFor(h.p); got != 200 {
		t.Errorf("fare = %d, want 200", got)
	}
	h.p.Equipment().Set(game.RingSlot, game.NewItem(charosAID, 1))
	if got := h.s.fareFor(h.p); got != 100 {
		t.Errorf("charos fare = %d, want 100", got)
	}
	h.cheap = true
	if got := h.s.fareFor(h.p); got != 75 {
		t.Errorf("cheap charos fare = %d, want 75", got)
	}
	h.p.Equipment().Set(game.RingSlot, game.NewItem(-1, 0))
	if got := h.s.fareFor(h.p); got != 100 {
		t.Errorf("cheap fare = %d, want 100", got)
	}
	h.diary = true
	if got := h.s.fareFor(h.p); got != 0 {
		t.Errorf("diary fare = %d, want 0", got)
	}
}

func TestDestinationsQuestGate(t *testing.T) {
	h := newHarness()
	shantay := stationByKey("shantay-pass")
	if got := len(h.s.destinations(h.p, shantay)); got != 2 {
		t.Errorf("destinations without Golem = %d, want 2 (Uzer hidden)", got)
	}
	h.quests["the_golem"] = true
	if got := len(h.s.destinations(h.p, shantay)); got != 3 {
		t.Errorf("destinations with Golem = %d, want 3", got)
	}
}

func TestDepartInsufficientCoins(t *testing.T) {
	h := newHarness()
	h.giveCoins(50)
	h.s.depart(h.p, stationByKey("shantay-pass"), "pollnivneach-north")
	if h.s.riding(h.p) != nil {
		t.Fatal("ride started without fare")
	}
	if len(h.sess.messages) != 1 || h.sess.messages[0] != "You need 200 coins to travel on a magic carpet." {
		t.Errorf("messages = %v", h.sess.messages)
	}
	if got := h.p.Inventory().GetAmount(coinsID); got != 50 {
		t.Errorf("coins = %d, want 50 kept", got)
	}
}

func TestFullRideShantayToPollnivneach(t *testing.T) {
	h := newHarness()
	h.giveCoins(500)
	h.s.depart(h.p, stationByKey("shantay-pass"), "pollnivneach-north")
	r := h.s.riding(h.p)
	if r == nil {
		t.Fatal("no ride")
	}
	if got := h.p.Inventory().GetAmount(coinsID); got != 300 {
		t.Errorf("coins after fare = %d, want 300", got)
	}
	sawFlying := false
	for i := 0; i < 200 && !r.finished; i++ {
		h.s.execute(r)
		if len(h.p.RenderAnimations()) == 7 {
			sawFlying = true
			if h.p.DisplayedEquipment()[game.WeaponSlot] != carpetItemID {
				t.Errorf("displayed weapon = %v, want carpet", h.p.DisplayedEquipment())
			}
		}
	}
	if !r.finished {
		t.Fatal("ride never finished")
	}
	if !sawFlying {
		t.Error("never flying")
	}
	if at := h.p.Location(); at.X != 3350 || at.Y != 3003 {
		t.Errorf("landed at %v, want walk-off 3350,3003", at)
	}
	if h.p.RenderAnimations() != nil || h.p.DisplayedEquipment() != nil {
		t.Error("flying appearance not cleared")
	}
	if h.sess.varbits[hideVarbit] != 0 {
		t.Errorf("hide varbit = %d, want 0", h.sess.varbits[hideVarbit])
	}
	if len(h.diaryEv) != 1 || h.diaryEv[0].Task != "travel-from-the-shantay-pass-to-pollnivneach-by" {
		t.Errorf("diary events = %v", h.diaryEv)
	}
	if len(h.sess.jingles) != 1 || h.sess.jingles[0] != carpetJingle {
		t.Errorf("jingles = %v", h.sess.jingles)
	}
}

func TestLogoutFastForwardAndTeleportBlock(t *testing.T) {
	h := newHarness()
	h.diary = true
	h.s.depart(h.p, stationByKey("nardah"), "pollnivneach-south")
	r := h.s.riding(h.p)
	if r == nil {
		t.Fatal("no ride")
	}
	h.s.fastForward(r)
	if at := h.p.Location(); at.X != 3352 || at.Y != 2941 {
		t.Errorf("fast-forward at %v, want 3352,2941", at)
	}
	if h.s.riding(h.p) != nil {
		t.Error("ride still registered")
	}
}

type fakeDef struct{ name string }

func (d fakeDef) ID() int            { return 1 }
func (d fakeDef) Name() string       { return d.name }
func (d fakeDef) Actions() []string  { return nil }
func (d fakeDef) Size() int          { return 1 }
func (d fakeDef) IsAttackable() bool { return false }

func TestConditionsAndTravelLine(t *testing.T) {
	h := newHarness()
	npc := game.NewNPC(1, game.Location{X: 3308, Y: 3112, Z: 0})
	ev := func(text string) *plugins.NpcDialogueConditionEvent {
		return &plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: h.p, NPC: npc, Definition: fakeDef{rugMerchant},
			},
			Text: text,
		}
	}
	if got := h.s.answerCondition(ev("At the Shantay Pass:")); got == nil || !*got {
		t.Error("at-station condition not true")
	}
	if got := h.s.answerCondition(ev("At Uzer:")); got == nil || *got {
		t.Error("other-station condition not false")
	}
	if got := h.s.answerCondition(ev(feudIncomplete)); got == nil || !*got {
		t.Error("feud incomplete should be true")
	}
	h.p.Inventory().SetItem(1, game.NewItem(mspeakAmulet, 1))
	if got := h.s.answerCondition(ev(mspeakInvCond)); got == nil || !*got {
		t.Error("mspeak inventory condition not true")
	}
	if got := h.s.answerCondition(ev("unrelated")); got != nil {
		t.Error("unrelated condition answered")
	}

	h.diary = true
	line := &game.NpcDialogueLineEvent{
		Player: h.p, NPC: npc, DefinitionName: rugMerchant,
		Text: "I want to travel to Pollnivneach.",
	}
	h.s.travelLine(line)
	if line.After == nil {
		t.Fatal("travel line set no After")
	}
	line.After()
	if h.s.riding(h.p) == nil {
		t.Error("travel line did not depart")
	}
}

type fakeDefs struct{}

func (fakeDefs) IsStackable(id int) bool   { return id == coinsID }
func (fakeDefs) IsNoted(int) bool          { return false }
func (fakeDefs) WeightGrams(int) int       { return 0 }
func (fakeDefs) EquipmentSlot(int) int     { return -1 }
func (fakeDefs) IsDoubleHanded(int) bool   { return false }
func (fakeDefs) Requirements(int) []int    { return nil }
func (fakeDefs) CombatRequirement(int) int { return 0 }
func (fakeDefs) UnNote(id int) int         { return id }
func (fakeDefs) ItemName(int) string       { return "" }
func (fakeDefs) IsTradeable(int) bool      { return true }
func (fakeDefs) IsSellable(int) bool       { return true }
func (fakeDefs) IsDropable(int) bool       { return true }
func (fakeDefs) PlaceholderID(int) int     { return -1 }
