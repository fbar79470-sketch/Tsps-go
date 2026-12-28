package upstreamdelta

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch4a-prefixed) ---

type batch4aSession struct {
	messages   []string
	strings    map[int]string
	iface      int
	removed    int
	varbits    map[int]int
	sounds     [][4]int
	scripts    []int
	scriptArgs [][]game.ClientScriptArg
	closed     []int
	areaSounds int
}

func (f *batch4aSession) SendPacket([]byte)                 {}
func (f *batch4aSession) SendRunEnergy(int, bool, int, int) {}
func (f *batch4aSession) SendDestination(int, int)          {}
func (f *batch4aSession) SendVarp(int, int)                 {}
func (f *batch4aSession) FlushTick(int64) error             { return nil }
func (f *batch4aSession) Close(int, string)                 {}
func (f *batch4aSession) IsOpen() bool                      { return true }
func (f *batch4aSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch4aSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch4aSession) SendChatboxInterface(int, bool)  {}
func (f *batch4aSession) SendNpcHeadOnInterface(int, int) {}
func (f *batch4aSession) SendPlayerHeadOnInterface(int)   {}
func (f *batch4aSession) SendInterfaceAnimation(int, int) {}
func (f *batch4aSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
	f.scriptArgs = append(f.scriptArgs, args)
}
func (f *batch4aSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *batch4aSession) SendItemOnInterfaces(int, int, int)         {}
func (f *batch4aSession) SendInterfaceScript(int)                    {}
func (f *batch4aSession) IsChatboxInterface(int) bool                { return false }
func (f *batch4aSession) WithChatboxOwner(_ any, present func())     { present() }
func (f *batch4aSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *batch4aSession) SendInterface(id int) { f.iface = id }
func (f *batch4aSession) SendInterfaceRemoval() {
	f.removed++
}
func (f *batch4aSession) CloseInterface(id int) {
	f.closed = append(f.closed, id)
}
func (f *batch4aSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *batch4aSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *batch4aSession) SendSoundEffect(id, loop, delay, volume int) {
	f.sounds = append(f.sounds, [4]int{id, loop, delay, volume})
}
func (f *batch4aSession) SendAreaSound(int, int, int, int, int, int, int, int) {
	f.areaSounds++
}
func (f *batch4aSession) hasString(substr string) bool {
	if f.has(substr) {
		return true
	}
	for _, s := range f.strings {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}
func (f *batch4aSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch4aFakeDefs struct{}

func (batch4aFakeDefs) IsStackable(id int) bool {
	switch id {
	case 554, 555, 556, 557, 558, 560, 562, 563, 565, 21880:
		return true
	}
	return false
}
func (batch4aFakeDefs) IsNoted(int) bool          { return false }
func (batch4aFakeDefs) WeightGrams(int) int       { return 0 }
func (batch4aFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch4aFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch4aFakeDefs) Requirements(int) []int    { return nil }
func (batch4aFakeDefs) CombatRequirement(int) int { return 0 }
func (batch4aFakeDefs) IsTradeable(int) bool      { return true }
func (batch4aFakeDefs) IsSellable(int) bool       { return true }
func (batch4aFakeDefs) IsDropable(int) bool       { return true }
func (batch4aFakeDefs) UnNote(id int) int         { return id }
func (batch4aFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch4aFakeDefs) ItemName(int) string       { return "" }
func (batch4aFakeDefs) IsMembersItem(int) bool    { return true }

func batch4aPlayer() (*game.Player, *batch4aSession) {
	p := game.NewPlayer("batch4a", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(batch4aFakeDefs{})
	sess := &batch4aSession{}
	p.Session = sess
	p.GetCombat() // bind the combatant identity (AsPlayer)
	return p, sess
}

func batch4aGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch4aGiveMeta(p *game.Player, slot, id int, meta map[string]json.RawMessage) {
	p.Inventory().SetItem(slot, game.NewItemWithMeta(id, 1, meta))
}

// batch4aHarness captures prompts, scheduled ticks and
// emits, and answers the quest/diary/weakness queries.
type batch4aHarness struct {
	state       *batch4aState
	promptTitle string
	promptPairs []any
	scheduled   []batch4aScheduled
	emits       []batch4aEmit
	quests      map[string]bool
	diary       bool
	weakElement int
	weakWall    bool
	costRewrite func(*game.MagicSpellCostPayload)
	randSeq     []int
}

type batch4aScheduled struct {
	delay int
	fn    func()
}

type batch4aEmit struct {
	name    string
	payload any
}

func batch4aNewHarness() *batch4aHarness {
	h := &batch4aHarness{quests: map[string]bool{}}
	h.state = newBatch4aState()
	h.state.prompt = func(_ *game.Player, title string, pairs ...any) bool {
		h.promptTitle = title
		h.promptPairs = pairs
		return true
	}
	h.state.scheduleFn = func(delay int, fn func()) bool {
		h.scheduled = append(h.scheduled, batch4aScheduled{delay, fn})
		return true
	}
	h.state.randIntFn = func(n int) int {
		if len(h.randSeq) > 0 {
			v := h.randSeq[0]
			h.randSeq = h.randSeq[1:]
			return v
		}
		return 0
	}
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch4aEmit{name, payload})
		switch name {
		case "quest:is-complete":
			if req, ok := payload.(*game.QuestStateRequest); ok {
				req.Complete = h.quests[req.Key]
			}
		case "diary:is-complete":
			if req, ok := payload.(*Batch4ADiaryCompleteRequest); ok {
				req.Complete = h.diary
			}
		case "twinflame:weakness":
			if req, ok := payload.(*Batch4ATwinflameWeaknessRequest); ok {
				req.Element = h.weakElement
				req.Wall = h.weakWall
			}
		case "magic:spell-cost":
			if req, ok := payload.(*game.MagicSpellCostPayload); ok &&
				h.costRewrite != nil {
				h.costRewrite(req)
			}
		}
	}
	return h
}

func (h *batch4aHarness) pickPrompt(t *testing.T, p *game.Player, label string) {
	t.Helper()
	for i := 0; i+1 < len(h.promptPairs); i += 2 {
		if h.promptPairs[i] == label {
			cb, ok := h.promptPairs[i+1].(plugins.PromptCallback)
			if !ok {
				t.Fatalf("prompt callback for %q is %T", label, h.promptPairs[i+1])
			}
			cb(p, i/2, label)
			return
		}
	}
	t.Fatalf("no prompt option %q in %v", label, h.promptPairs)
}

func (h *batch4aHarness) runScheduled(delay int) int {
	ran := 0
	var keep []batch4aScheduled
	for _, s := range h.scheduled {
		if s.delay == delay {
			s.fn()
			ran++
		} else {
			keep = append(keep, s)
		}
	}
	h.scheduled = keep
	return ran
}

func (h *batch4aHarness) emitted(name string) any {
	for _, e := range h.emits {
		if e.name == name {
			return e.payload
		}
	}
	return nil
}

func batch4aAdvance(p *game.Player) {
	p.GetDialogueManager().Advance()
}

func TestBatch4APluginMetadata(t *testing.T) {
	for _, c := range []struct {
		plugin plugins.Plugin
		name   string
	}{
		{SailorsAmuletPlugin, "SailorsAmulet"},
		{QuartzSceptresPlugin, "QuartzSceptres"},
		{FishbowlPlugin, "Fishbowl"},
		{TeleportAnchoringScrollPlugin, "TeleportAnchoringScroll"},
		{TwinflameStaffPlugin, "TwinflameStaff"},
		{BasaltTeleportsPlugin, "BasaltTeleports"},
	} {
		if c.plugin.Name != c.name || !c.plugin.Members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: name=%q members=%v", c.name, c.plugin.Name, c.plugin.Members)
		}
	}
}

// --- SailorsAmulet ---

func TestBatch4ASailorsAmuletChargeAndCheck(t *testing.T) {
	h := batch4aNewHarness()
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aSailorsAmuletInertID, 1)
	batch4aGive(p, 1, batch4aLawRuneID, 3)
	batch4aGive(p, 2, batch4aWaterRuneID, 25)
	// Law rune on the inert amulet claims and prompts:
	// most is min(capacity 10000, 3 sets, 2 sets) = 20.
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItem: p.Inventory().ItemAt(1),
		UsedItemID: batch4aLawRuneID, UsedItemSlot: 1,
		UsedWithItem:   p.Inventory().ItemAt(0),
		UsedWithItemID: batch4aSailorsAmuletInertID, UsedWithItemSlot: 0,
	}
	h.state.batch4aSailorsChargeWithRunes(ev)
	if !ev.Handled {
		t.Fatal("charge not claimed")
	}
	if len(sess.scripts) != 1 || sess.scripts[0] != 108 {
		t.Fatalf("scripts = %v", sess.scripts)
	}
	arg := sess.scriptArgs[0][0]
	if !arg.IsString() || arg.StringValue() != "How many charges would you like to add? (10 - 20)" {
		t.Fatalf("prompt arg = %#v", sess.scriptArgs[0])
	}
	// 19 rounds down to 10 charges: 1 law + 10 water.
	p.GetEnteredAmountAction().Execute(19)
	if p.Inventory().ItemAt(0).ID() != batch4aSailorsAmuletID ||
		batch4aSailorsCharges(p.Inventory().ItemAt(0)) != 10 ||
		p.Inventory().GetAmount(batch4aLawRuneID) != 2 ||
		p.Inventory().GetAmount(batch4aWaterRuneID) != 15 {
		t.Fatalf("charged: slot0=%v law=%d water=%d",
			p.Inventory().ItemAt(0),
			p.Inventory().GetAmount(batch4aLawRuneID),
			p.Inventory().GetAmount(batch4aWaterRuneID))
	}
	if !sess.hasString("You add 10 charges to your amulet.") {
		t.Fatalf("success box: %v", sess.messages)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != [4]int{30, 1, 0, 100} {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	// Check reads the charges back.
	checkEv := &plugins.PluginItemActionEvent{
		Player: p, ItemID: batch4aSailorsAmuletID, Slot: 0, Option: "Check",
	}
	h.state.batch4aSailorsItemAction(checkEv)
	if !checkEv.Handled || !sess.has("The amulet has 10 charges.") {
		t.Fatalf("check: %v", sess.messages)
	}
	// Amulet on water rune order also charges, topping up.
	ev2 := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItem: p.Inventory().ItemAt(0),
		UsedItemID: batch4aSailorsAmuletID, UsedItemSlot: 0,
		UsedWithItem:   p.Inventory().ItemAt(2),
		UsedWithItemID: batch4aWaterRuneID, UsedWithItemSlot: 2,
	}
	h.state.batch4aSailorsChargeWithRunes(ev2)
	if !ev2.Handled {
		t.Fatal("amulet-on-rune not claimed")
	}
	p.GetEnteredAmountAction().Execute(1000) // capped at 10 more
	if batch4aSailorsCharges(p.Inventory().ItemAt(0)) != 20 ||
		p.Inventory().GetAmount(batch4aLawRuneID) != 1 {
		t.Fatalf("top-up: charges=%d law=%d",
			batch4aSailorsCharges(p.Inventory().ItemAt(0)),
			p.Inventory().GetAmount(batch4aLawRuneID))
	}
	// A non-rune use falls through.
	ev3 := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 995, UsedItemSlot: 3,
		UsedWithItemID: batch4aSailorsAmuletID, UsedWithItemSlot: 0,
	}
	h.state.batch4aSailorsChargeWithRunes(ev3)
	if ev3.Handled {
		t.Fatal("coins-on-amulet claimed")
	}
}

func TestBatch4ASailorsAmuletRefusals(t *testing.T) {
	h := batch4aNewHarness()
	// Missing runes: claimed, refused, no prompt.
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aSailorsAmuletInertID, 1)
	batch4aGive(p, 1, batch4aLawRuneID, 1)
	batch4aGive(p, 2, batch4aWaterRuneID, 9)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItem: p.Inventory().ItemAt(2),
		UsedItemID: batch4aWaterRuneID, UsedItemSlot: 2,
		UsedWithItem:   p.Inventory().ItemAt(0),
		UsedWithItemID: batch4aSailorsAmuletInertID, UsedWithItemSlot: 0,
	}
	h.state.batch4aSailorsChargeWithRunes(ev)
	if !ev.Handled || !sess.has("You need at least 1 law rune and 10 water runes to charge the amulet.") ||
		len(sess.scripts) != 0 {
		t.Fatalf("missing runes: handled=%v msgs=%v", ev.Handled, sess.messages)
	}
	// Full amulet.
	p2, sess2 := batch4aPlayer()
	batch4aGiveMeta(p2, 0, batch4aSailorsAmuletID,
		map[string]json.RawMessage{batch4aSailorsChargesKey: json.RawMessage("10000")})
	batch4aGive(p2, 1, batch4aLawRuneID, 5)
	batch4aGive(p2, 2, batch4aWaterRuneID, 50)
	ev2 := &plugins.PluginItemOnItemEvent{
		Player: p2, UsedItem: p2.Inventory().ItemAt(1),
		UsedItemID: batch4aLawRuneID, UsedItemSlot: 1,
		UsedWithItem:   p2.Inventory().ItemAt(0),
		UsedWithItemID: batch4aSailorsAmuletID, UsedWithItemSlot: 0,
	}
	h.state.batch4aSailorsChargeWithRunes(ev2)
	if !ev2.Handled || !sess2.has("Your amulet can't hold any more charges.") {
		t.Fatalf("full: %v", sess2.messages)
	}
	// Other items fall through Check.
	p3, _ := batch4aPlayer()
	batch4aGive(p3, 0, batch4aSailorsAmuletInertID, 1)
	if h.state.batch4aSailorsCheckAction(&plugins.PluginItemActionEvent{
		Player: p3, ItemID: 995, Slot: 1, Option: "Check",
	}) {
		t.Fatal("check claimed for coins")
	}
}

// --- QuartzSceptres ---

func TestBatch4AQuartzSceptres(t *testing.T) {
	h := batch4aNewHarness()
	p, sess := batch4aPlayer()
	batch4aGive(p, 2, 28268, 1) // Blood quartz
	batch4aGive(p, 4, batch4aAncientSceptreID, 1)
	ask := func() bool {
		return h.state.batch4aQuartzCombine(&plugins.PluginItemOnItemEvent{
			Player: p, UsedItemID: 28268, UsedItemSlot: 2,
			UsedWithItemID: batch4aAncientSceptreID, UsedWithItemSlot: 4,
		})
	}
	// Quest incomplete: falls through.
	if ask() {
		t.Fatal("combine claimed without Desert Treasure II")
	}
	h.quests[batch4aQuartzQuestKey] = true
	if !ask() {
		t.Fatal("combine not claimed")
	}
	batch4aAdvance(p) // confirm box -> menu
	if h.promptTitle != "Combine the Blood quartz and Ancient sceptre?" {
		t.Fatalf("prompt title = %q", h.promptTitle)
	}
	h.pickPrompt(t, p, "Yes.")
	if p.Inventory().ItemAt(2).ID() != 28260 ||
		p.Inventory().ItemAt(4).Amount() != 0 ||
		!sess.has("You successfully combine the Blood quartz and Ancient sceptre to create a Blood ancient sceptre.") {
		t.Fatalf("combine: slot2=%v slot4=%v msgs=%v",
			p.Inventory().ItemAt(2), p.Inventory().ItemAt(4), sess.messages)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != [4]int{140, 1, 0, 255} {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	// Dismantle returns both, silently.
	if !h.state.batch4aQuartzDismantle(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 28260, Slot: 2,
	}) || p.Inventory().ItemAt(2).ID() != batch4aAncientSceptreID ||
		p.Inventory().GetAmount(28268) != 1 {
		t.Fatalf("dismantle: slot2=%v quartz=%d",
			p.Inventory().ItemAt(2), p.Inventory().GetAmount(28268))
	}
	// No answers the menu without combining.
	if !ask() {
		t.Fatal("second ask not claimed")
	}
	batch4aAdvance(p)
	h.pickPrompt(t, p, "No.")
	if p.Inventory().GetAmount(28268) != 1 ||
		p.Inventory().GetAmount(batch4aAncientSceptreID) != 1 ||
		p.Inventory().GetAmount(28260) != 0 {
		t.Fatal("No. combined anyway")
	}
	// A locked/other sceptre copy falls through by id.
	p2, _ := batch4aPlayer()
	batch4aGive(p2, 0, 28270, 1) // Ice quartz
	batch4aGive(p2, 1, 25489, 1) // older Ice ancient sceptre form
	if h.state.batch4aQuartzCombine(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItemID: 28270, UsedItemSlot: 0,
		UsedWithItemID: 25489, UsedWithItemSlot: 1,
	}) {
		t.Fatal("combine claimed on a non-plain sceptre")
	}
	// Dismantle with a full inventory refuses.
	p3, sess3 := batch4aPlayer()
	for slot := 0; slot < 28; slot++ {
		batch4aGive(p3, slot, 995, 1)
	}
	batch4aGive(p3, 0, 28264, 1) // Smoke ancient sceptre
	if !h.state.batch4aQuartzDismantle(&plugins.PluginItemActionEvent{
		Player: p3, ItemID: 28264, Slot: 0,
	}) || !sess3.has(batch4aQuartzNoSpace) ||
		p3.Inventory().ItemAt(0).ID() != 28264 {
		t.Fatalf("full dismantle: %v", sess3.messages)
	}
}

// --- Fishbowl ---

func TestBatch4AFishbowl(t *testing.T) {
	h := batch4aNewHarness()
	h.state.fishSeqs = map[string]int{
		"human_talk_to_pet_fish_blue":   111,
		"human_play_with_pet_fish_blue": 112,
		"human_feed_pet_fish_blue":      113,
	}
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aSeaweedID, 1)
	batch4aGive(p, 1, batch4aFishbowlWaterID, 1)
	if !h.state.batch4aSeaweedOnBowl(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch4aSeaweedID, UsedItemSlot: 0,
		UsedWithItemID: batch4aFishbowlWaterID, UsedWithItemSlot: 1,
	}) || p.Inventory().ItemAt(0).Amount() != 0 ||
		p.Inventory().ItemAt(1).ID() != batch4aFishbowlSeaweedID {
		t.Fatalf("seaweed: slot0=%v slot1=%v",
			p.Inventory().ItemAt(0), p.Inventory().ItemAt(1))
	}
	// Empty loses the seaweed.
	if !h.state.batch4aFishbowlEmpty(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch4aFishbowlSeaweedID, Slot: 1,
	}) || p.Inventory().ItemAt(1).ID() != batch4aEmptyFishbowlID {
		t.Fatal("empty failed")
	}
	// Empty on a pet bowl falls through.
	batch4aGive(p, 1, 6670, 1) // bluefish
	if h.state.batch4aFishbowlEmpty(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 6670, Slot: 1,
	}) {
		t.Fatal("empty claimed on pet bowl")
	}
	// Talk-At and Play-With dialogues.
	if !h.state.batch4aFishTalkAt(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 6670, Slot: 1,
	}) {
		t.Fatal("talk-at not claimed")
	}
	batch4aAdvance(p)
	batch4aAdvance(p)
	if !sess.hasString("Good fish. Just keep swimming") ||
		!sess.hasString("clearly an obedient fish") {
		t.Fatalf("talk dialogue: %v", sess.messages)
	}
	if !h.state.batch4aFishPlayWith(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 6670, Slot: 1,
	}) {
		t.Fatal("play-with not claimed")
	}
	batch4aAdvance(p)
	batch4aAdvance(p)
	batch4aAdvance(p)
	if !sess.hasString("bumps into the side of the fishbowl") {
		t.Fatalf("play dialogue: %v", sess.messages)
	}
	// Feed without, then with, fish food.
	if !h.state.batch4aFishFeed(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 6670, Slot: 1,
	}) || !sess.has(batch4aFishNoFoodMessage) {
		t.Fatalf("feed no food: %v", sess.messages)
	}
	batch4aGive(p, 2, batch4aFishFoodID, 1)
	if !h.state.batch4aFishFeed(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 6670, Slot: 1,
	}) || !sess.has(batch4aFishFeedMessage) ||
		p.Inventory().GetAmount(batch4aFishFoodID) != 0 {
		t.Fatalf("feed: %v", sess.messages)
	}
	// Any item on the pet bowl; the bowl on an item falls
	// through.
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 995, UsedItemSlot: 3,
		UsedWithItemID: 6670, UsedWithItemSlot: 1,
	}
	h.state.batch4aItemOnPetFish(ev)
	if !ev.Handled || !sess.has(batch4aFishUseOnMessage) {
		t.Fatalf("item on pet: %v", sess.messages)
	}
	ev2 := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: 6670, UsedItemSlot: 1,
		UsedWithItemID: 995, UsedWithItemSlot: 3,
	}
	h.state.batch4aItemOnPetFish(ev2)
	if ev2.Handled {
		t.Fatal("pet bowl on item claimed")
	}
}

// --- TeleportAnchoringScroll ---

type batch4aFakeRegion struct{ allow bool }

func (r batch4aFakeRegion) CanMoveInArea(_, _, _, _, _, _, _ int, _ *game.PrivateArea) bool {
	return r.allow
}

type batch4aFakeNPCDef struct {
	size     int
	hp       int
	weakType int
	weakPct  int
}

func (d batch4aFakeNPCDef) Size() int                       { return max(d.size, 1) }
func (d batch4aFakeNPCDef) IsAggressive() bool              { return false }
func (d batch4aFakeNPCDef) BuildsAggressionTolerance() bool { return false }
func (d batch4aFakeNPCDef) CombatFollowDistance() int       { return 7 }
func (d batch4aFakeNPCDef) AggressionRange(float64) int     { return 0 }
func (d batch4aFakeNPCDef) HuntRange() int                  { return 3 }
func (d batch4aFakeNPCDef) CombatLevel() int                { return 0 }
func (d batch4aFakeNPCDef) Respawn() int                    { return 25 }
func (d batch4aFakeNPCDef) Hitpoints() int                  { return max(d.hp, 10) }
func (d batch4aFakeNPCDef) AttackType() definition.CombatType {
	return definition.CombatTypeMelee
}
func (d batch4aFakeNPCDef) ElementalWeakness() (definition.ElementalWeakness, bool) {
	if d.weakType == 0 {
		return definition.ElementalWeakness{}, false
	}
	return definition.ElementalWeakness{Type: d.weakType, Percent: d.weakPct}, true
}

func batch4aNPC(id int, loc game.Location, def batch4aFakeNPCDef) *game.NPC {
	npc := game.NewNPC(id, loc)
	npc.SetDefinition(def)
	npc.GetCombat() // bind the combatant identity (AsNPC)
	return npc
}

func batch4aHit(attacker, target *game.Mobile, damage int) *game.PendingHit {
	hit := game.NewPendingHitConfig(attacker, target, game.MagicMethod,
		game.PendingHitConfig{StatusDamage: true, Damage: &damage})
	return hit
}

func TestBatch4AAnchoringRead(t *testing.T) {
	h := batch4aNewHarness()
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aAnchoringScrollID, 1)
	// Login syncs 0 while locked.
	h.state.batch4aAnchoringLogin(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbits[batch4aAnchoringVarbit] != 0 {
		t.Fatalf("login varbit = %v", sess.varbits)
	}
	if !h.state.batch4aAnchoringRead(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch4aAnchoringScrollID, Slot: 0,
	}) {
		t.Fatal("read not claimed")
	}
	batch4aAdvance(p)
	menu, ok := p.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if !ok || menu.GetTitle() != batch4aAnchoringTitle {
		t.Fatalf("menu = %+v", p.GetDialogueManager().GetCurrent())
	}
	menu.Execute(game.DialogueOption(1))
	if p.Inventory().GetAmount(batch4aAnchoringScrollID) != 0 ||
		!batch4aAnchoringUnlocked(p) ||
		sess.varbits[batch4aAnchoringVarbit] != 1 ||
		!sess.has("become immune to the Abyssal demon") {
		t.Fatalf("learnt: varbits=%v msgs=%v", sess.varbits, sess.messages)
	}
	if h.emitted("teleport-anchoring:learnt") == nil {
		t.Fatalf("emits = %v", h.emits)
	}
	// A second scroll reads the repeat line, unconsumed.
	batch4aGive(p, 0, batch4aAnchoringScrollID, 1)
	if !h.state.batch4aAnchoringRead(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch4aAnchoringScrollID, Slot: 0,
	}) || !sess.has("nothing more for you to learn") ||
		p.Inventory().GetAmount(batch4aAnchoringScrollID) != 1 {
		t.Fatalf("repeat: %v", sess.messages)
	}
	// Cancel consumes nothing and closes the chatbox.
	p2, sess2 := batch4aPlayer()
	batch4aGive(p2, 0, batch4aAnchoringScrollID, 1)
	h.state.batch4aAnchoringRead(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aAnchoringScrollID, Slot: 0,
	})
	batch4aAdvance(p2)
	p2.GetDialogueManager().GetCurrent().(*game.OptionDialogue).
		Execute(game.DialogueOption(2))
	if p2.Inventory().GetAmount(batch4aAnchoringScrollID) != 1 ||
		batch4aAnchoringUnlocked(p2) ||
		len(sess2.closed) != 1 || sess2.closed[0] != batch4aAnchoringChatbox {
		t.Fatalf("cancel: closed=%v", sess2.closed)
	}
}

func TestBatch4AAnchoringDemonTeleports(t *testing.T) {
	h := batch4aNewHarness()
	h.state.region = batch4aFakeRegion{allow: true}
	p, _ := batch4aPlayer()
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	demon := batch4aNPC(415, game.Location{X: 3202, Y: 3200, Z: 0},
		batch4aFakeNPCDef{size: 2, hp: 150})
	resolve := func() {
		h.state.batch4aAnchoringHitResolved(&plugins.CombatHitResolvedEvent{
			Attacker: &p.Mobile, Target: &demon.Mobile,
			Hit: batch4aHit(&p.Mobile, &demon.Mobile, 10),
		})
	}
	// Self-teleport roll 0: the demon moves beside the player.
	h.randSeq = []int{0, 0}
	resolve()
	if demon.Location() == (game.Location{X: 3202, Y: 3200, Z: 0}) {
		t.Fatal("demon did not self-teleport")
	}
	// Player roll: self fails (1), player succeeds (0).
	demon.SetLocation(game.Location{X: 3205, Y: 3200, Z: 0})
	h.randSeq = []int{1, 0, 0}
	resolve()
	if p.Location() == (game.Location{X: 3200, Y: 3200, Z: 0}) {
		t.Fatal("player was not teleported")
	}
	// Unlocked: the player roll does nothing.
	p.SetAttribute(batch4aAnchoringAttr, true)
	loc := p.Location()
	h.randSeq = []int{1, 0}
	resolve()
	if p.Location() != loc {
		t.Fatal("unlocked player teleported")
	}
	// Non-demon and inaccurate hits fall through.
	other := batch4aNPC(9999, game.Location{X: 3206, Y: 3200, Z: 0},
		batch4aFakeNPCDef{hp: 100})
	h.randSeq = []int{0, 0}
	h.state.batch4aAnchoringHitResolved(&plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &other.Mobile,
		Hit: batch4aHit(&p.Mobile, &other.Mobile, 10),
	})
	if other.Location() != (game.Location{X: 3206, Y: 3200, Z: 0}) {
		t.Fatal("non-demon teleported")
	}
	// No region wired: no landing tiles, fail closed.
	h.state.region = nil
	demon.SetLocation(game.Location{X: 3210, Y: 3200, Z: 0})
	h.randSeq = []int{0}
	resolve()
	if demon.Location() != (game.Location{X: 3210, Y: 3200, Z: 0}) {
		t.Fatal("teleported without a region")
	}
	// Druid pull block, typed and map shapes.
	druid := batch4aNPC(batch4aElderChaosDruidID,
		game.Location{X: 3201, Y: 3200, Z: 0}, batch4aFakeNPCDef{hp: 100})
	typed := &Batch4ANpcTeleportsPlayerEvent{NPC: druid, Player: p}
	h.state.batch4aAnchoringBlockDruidPull(typed)
	if !typed.Blocked {
		t.Fatal("typed druid pull not blocked")
	}
	mapped := map[string]any{"npc": druid, "player": p}
	h.state.batch4aAnchoringBlockDruidPull(mapped)
	if mapped["blocked"] != true {
		t.Fatal("map druid pull not blocked")
	}
	p2, _ := batch4aPlayer()
	locked := &Batch4ANpcTeleportsPlayerEvent{NPC: druid, Player: p2}
	h.state.batch4aAnchoringBlockDruidPull(locked)
	if locked.Blocked {
		t.Fatal("locked player blocked the pull")
	}
}

// --- TwinflameStaff ---

type batch4aFakeSpell struct{ id int }

func (s batch4aFakeSpell) SpellID() int                    { return s.id }
func (s batch4aFakeSpell) MaximumHit() int                 { return 20 }
func (s batch4aFakeSpell) BaseExperience() int             { return 0 }
func (s batch4aFakeSpell) SplashExperience() int           { return 0 }
func (s batch4aFakeSpell) AttackSpeed() int                { return 5 }
func (s batch4aFakeSpell) HitDelay() int                   { return 1 }
func (s batch4aFakeSpell) CanCast(*game.Player, bool) bool { return true }
func (s batch4aFakeSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s batch4aFakeSpell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s batch4aFakeSpell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s batch4aFakeSpell) SpellRadius() int                                 { return 0 }
func (s batch4aFakeSpell) Spellbook() game.Spellbook {
	return game.SpellbookNormal
}

// batch4aRegisterSpells installs fake spells for ids the
// registry lacks (the standard book registers at content
// load, not in this package's tests).
func batch4aRegisterSpells(t *testing.T, ids ...int) {
	t.Helper()
	for _, id := range ids {
		if game.GetCombatSpell(id) == nil {
			game.RegisterCombatSpell(id, batch4aFakeSpell{id: id})
			t.Cleanup(func() { game.UnregisterCombatSpell(id) })
		}
	}
}

func batch4aWieldTwinflame(p *game.Player) {
	p.Equipment().SetItem(game.WeaponSlot,
		game.NewItem(batch4aTwinflameStaffID, 1))
}

func TestBatch4ATwinflameSpeedAndSwap(t *testing.T) {
	h := batch4aNewHarness()
	batch4aRegisterSpells(t, 1185, 1175, 1189, 1183)
	p, _ := batch4aPlayer()
	batch4aWieldTwinflame(p)
	p.Skills().SetLevel(game.SkillMagic, 99)
	// Speed: 5 -> 6, quicker stays, melee untouched.
	for _, c := range []struct {
		ct    game.CombatType
		speed int
		want  int
	}{
		{game.CombatTypeMagic, 5, 6},
		{game.CombatTypeMagic, 1, 1},
		{game.CombatTypeMelee, 5, 5},
	} {
		ev := &game.AttackSpeedEvent{
			Attacker: &p.Mobile, CombatType: c.ct, Speed: c.speed,
		}
		h.state.batch4aTwinflameAttackSpeed(ev)
		if ev.Speed != c.want {
			t.Errorf("speed %v/%d = %d, want %d", c.ct, c.speed, ev.Speed, c.want)
		}
	}
	// Weakness swap: Fire Wave autocast, water-weak target,
	// runes carried -> Water Wave cast this attack.
	target := batch4aNPC(9998, game.Location{X: 3201, Y: 3200, Z: 0},
		batch4aFakeNPCDef{hp: 100, weakType: 2, weakPct: 50})
	batch4aGive(p, 0, 556, 10)
	batch4aGive(p, 1, 565, 2)
	batch4aGive(p, 2, 555, 10)
	combat := p.GetCombat()
	combat.SetAutoCastSpell(batch4aFakeSpell{id: 1189})
	h.state.batch4aTwinflameSwap(&p.Mobile, &target.Mobile)
	if combat.CastSpell() == nil || combat.CastSpell().SpellID() != 1185 {
		t.Fatalf("cast spell = %v, want Water Wave 1185", combat.CastSpell())
	}
	// Next attack undoes the swap; a fire-weak target keeps
	// the autocast.
	fireWeak := batch4aNPC(9997, game.Location{X: 3201, Y: 3200, Z: 0},
		batch4aFakeNPCDef{hp: 100, weakType: 4, weakPct: 50})
	h.state.batch4aTwinflameSwap(&p.Mobile, &fireWeak.Mobile)
	if combat.CastSpell() != nil {
		t.Fatalf("swap not undone: %v", combat.CastSpell())
	}
	// A hand cast is cast as chosen.
	combat.SetCastSpell(batch4aFakeSpell{id: 1183})
	h.state.batch4aTwinflameSwap(&p.Mobile, &target.Mobile)
	if combat.CastSpell().SpellID() != 1183 {
		t.Fatal("hand cast swapped")
	}
	combat.SetCastSpell(nil)
	// Without the replacement's runes there is no swap.
	p.Inventory().DeleteNumber(555, 10)
	h.state.batch4aTwinflameSwap(&p.Mobile, &target.Mobile)
	if combat.CastSpell() != nil {
		t.Fatal("swapped without runes")
	}
	// A rune bypass covers the missing runes.
	h.state.runeBypassFn = func(_ *game.Player, _, runeID int) bool {
		return runeID == 555
	}
	h.state.batch4aTwinflameSwap(&p.Mobile, &target.Mobile)
	if combat.CastSpell() == nil || combat.CastSpell().SpellID() != 1185 {
		t.Fatal("bypass did not cover the swap")
	}
	h.state.runeBypassFn = nil
	combat.SetCastSpell(nil)
	delete(h.state.swaps, p)
	// Wall: Wave autocast + death runes -> weakness Blast,
	// even of the autocast's own element.
	batch4aGive(p, 2, 555, 10)
	batch4aGive(p, 3, batch4aDeathRuneID, 1)
	h.weakElement, h.weakWall = 2, true
	h.state.batch4aTwinflameSwap(&p.Mobile, &target.Mobile)
	if combat.CastSpell() == nil || combat.CastSpell().SpellID() != 1175 {
		t.Fatalf("wall cast = %v, want Water Blast 1175", combat.CastSpell())
	}
}

func TestBatch4ATwinflameSecondSpell(t *testing.T) {
	h := batch4aNewHarness()
	p, _ := batch4aPlayer()
	batch4aWieldTwinflame(p)
	target := batch4aNPC(9996, game.Location{X: 3203, Y: 3200, Z: 0},
		batch4aFakeNPCDef{hp: 100})
	var added []*game.PendingHit
	h.state.addHitFn = func(hit *game.PendingHit) { added = append(added, hit) }
	launch := func(spellID, damage int) *game.PendingHit {
		hit := batch4aHit(&p.Mobile, &target.Mobile, damage)
		hit.SetSpell(batch4aFakeSpell{id: spellID})
		h.state.batch4aLaunchSecondSpell(&plugins.PlayerDealtDamageEvent{
			Player: p, Target: &target.Mobile, Hit: hit,
		})
		return hit
	}
	// Fire Wave for 25: second hitsplat 10 (40%).
	hit := launch(1189, 25)
	if !h.state.secondLaunched[hit] {
		t.Fatal("second spell not launched")
	}
	h.state.batch4aLandSecondSpell(&plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &target.Mobile, Hit: hit,
	})
	if len(added) != 1 || added[0].TotalDamage() != 10 ||
		added[0].HandleAfterHitEffects() || added[0].RewardsExperience() {
		t.Fatalf("second hit = %+v", added)
	}
	// The second hit itself launches nothing.
	h.state.batch4aLaunchSecondSpell(&plugins.PlayerDealtDamageEvent{
		Player: p, Target: &target.Mobile, Hit: added[0],
	})
	if h.state.secondLaunched[added[0]] {
		t.Fatal("second hit launched a third")
	}
	// Strike and Surge fire no second spell.
	for _, id := range []int{1158, 21879} {
		if h.state.secondLaunched[launch(id, 20)] {
			t.Fatalf("spell %d launched a second spell", id)
		}
	}
	// Without the staff, no launch.
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(1387, 1))
	if h.state.secondLaunched[launch(1189, 20)] {
		t.Fatal("launched without the staff")
	}
}

func TestBatch4ATwinflameCreate(t *testing.T) {
	h := batch4aNewHarness()
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aFireCrownID, 1)
	batch4aGive(p, 1, batch4aBattlestaffID, 1)
	ev := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch4aFireCrownID, UsedItemSlot: 0,
		UsedWithItemID: batch4aBattlestaffID, UsedWithItemSlot: 1,
	}
	if !h.state.batch4aTwinflameCreate(ev) ||
		!sess.has(batch4aTwinflameMissing) {
		t.Fatalf("missing crown: %v", sess.messages)
	}
	batch4aGive(p, 2, batch4aIceCrownID, 1)
	if !h.state.batch4aTwinflameCreate(ev) {
		t.Fatal("create not claimed")
	}
	if h.runScheduled(batch4aTwinflameCreateTick) != 1 {
		t.Fatal("no creation tick")
	}
	if p.Inventory().ItemAt(1).ID() != batch4aTwinflameStaffID ||
		p.Inventory().GetAmount(batch4aFireCrownID) != 0 ||
		p.Inventory().GetAmount(batch4aIceCrownID) != 0 ||
		!sess.has("create the Twinflame staff") {
		t.Fatalf("created: slot1=%v msgs=%v",
			p.Inventory().ItemAt(1), sess.messages)
	}
}

// --- BasaltTeleports ---

func TestBatch4ABasaltTeleports(t *testing.T) {
	h := batch4aNewHarness()
	h.state.basaltToggleVarID = 19649
	p, sess := batch4aPlayer()
	batch4aGive(p, 0, batch4aIcyBasaltID, 1)
	batch4aGive(p, 1, batch4aIcyBasaltID, 1)
	weiss := func() bool {
		return h.state.batch4aBasaltWeiss(&plugins.PluginItemActionEvent{
			Player: p, ItemID: batch4aIcyBasaltID, Slot: 0,
		})
	}
	// Quest locked.
	if !weiss() || !sess.has(batch4aBasaltQuestLocked) ||
		p.Inventory().GetAmount(batch4aIcyBasaltID) != 2 {
		t.Fatalf("quest locked: %v", sess.messages)
	}
	h.quests[batch4aBasaltQuestKey] = true
	// Already in the Weiss square.
	p.SetLocation(game.Location{X: 2846, Y: 3939, Z: 0})
	if !weiss() || !sess.has("You are already here") {
		t.Fatalf("already here: %v", sess.messages)
	}
	// The teleport: basalt goes on the click, landing on
	// tick 4, animation reset on tick 5.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	if !weiss() || p.Inventory().GetAmount(batch4aIcyBasaltID) != 1 {
		t.Fatalf("weiss start: icy=%d msgs=%v",
			p.Inventory().GetAmount(batch4aIcyBasaltID), sess.messages)
	}
	if h.runScheduled(batch4aBasaltLandTick) != 1 ||
		p.Location() != batch4aWeissTile {
		t.Fatalf("landed at %v, want %v", p.Location(), batch4aWeissTile)
	}
	if h.emitted("basalt:teleported") == nil ||
		h.emitted(game.TeleportLandedEventName) == nil {
		t.Fatalf("emits = %v", h.emits)
	}
	if h.runScheduled(batch4aBasaltLandTick+1) != 1 {
		t.Fatal("no reset tick")
	}
	// Roof option without the requirements refuses; the
	// left-click falls back to the entrance.
	p2, sess2 := batch4aPlayer()
	batch4aGive(p2, 0, batch4aStonyBasaltID, 1)
	batch4aGive(p2, 1, batch4aStonyBasaltID, 1)
	batch4aGive(p2, 2, batch4aStonyBasaltID, 1)
	if !h.state.batch4aBasaltRoofOption(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aStonyBasaltID, Slot: 0,
	}) || !sess2.has(batch4aBasaltRoofLocked) {
		t.Fatalf("roof locked: %v", sess2.messages)
	}
	if !h.state.batch4aBasaltStronghold(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aStonyBasaltID, Slot: 0,
	}) {
		t.Fatal("stronghold not claimed")
	}
	h.runScheduled(batch4aBasaltLandTick)
	h.runScheduled(batch4aBasaltLandTick + 1)
	if p2.Location() != batch4aEntranceTile {
		t.Fatalf("fallback landed at %v, want entrance", p2.Location())
	}
	// With 73 Agility and the hard diary the left-click
	// takes the roof; toggling flips it to the entrance.
	p2.Skills().SetLevel(game.SkillAgility, 73)
	p2.SetInterfaceId(-1)     // level-up interface, if opened
	p2.NeedsPlacement = false // placement tick after landing
	h.diary = true
	p2.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	if !h.state.batch4aBasaltStronghold(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aStonyBasaltID, Slot: 0,
	}) {
		t.Fatal("roof stronghold not claimed")
	}
	h.runScheduled(batch4aBasaltLandTick)
	h.runScheduled(batch4aBasaltLandTick + 1)
	if p2.Location() != batch4aRoofTile {
		t.Fatalf("roof landed at %v msgs=%v", p2.Location(), sess2.messages)
	}
	if !h.state.batch4aBasaltToggle(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aStonyBasaltID, Slot: 0,
	}) || !batch4aBasaltEntranceDefault(p2) ||
		sess2.varbits[19649] != 1 ||
		!sess2.has(batch4aBasaltToggledEntr) {
		t.Fatalf("toggle: varbits=%v msgs=%v", sess2.varbits, sess2.messages)
	}
	if !h.state.batch4aBasaltToggle(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch4aStonyBasaltID, Slot: 0,
	}) || batch4aBasaltEntranceDefault(p2) ||
		sess2.varbits[19649] != 0 ||
		!sess2.has(batch4aBasaltToggledRoof) {
		t.Fatalf("toggle back: varbits=%v", sess2.varbits)
	}
	// Admin destinations.
	request := &Batch2ATeleportDestinationsRequest{}
	h.state.batch4aBasaltDescribe(request)
	if len(request.List) != 3 || request.List[0].Tile != batch4aWeissTile ||
		request.List[2].Tile != batch4aRoofTile {
		t.Fatalf("destinations = %+v", request.List)
	}
}

// --- cache leg ---

// TestBatch4ACacheLeg (BATCH4_A_CACHE_DIR): the transcribed
// item ids carry the upstream names and options, the
// pet-fish sequences and the basalt toggle varbit resolve
// by gameval, and the sailors' amulet worn param carries
// Check.
func TestBatch4ACacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH4_A_CACHE_DIR")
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
	for id, want := range map[int]struct {
		name   string
		action string
	}{
		batch4aSailorsAmuletID:      {"Sailors' amulet", "Check"},
		batch4aSailorsAmuletInertID: {"Sailors' amulet (inert)", ""},
		batch4aLawRuneID:            {"Law rune", ""},
		batch4aWaterRuneID:          {"Water rune", ""},
		batch4aAncientSceptreID:     {"Ancient sceptre", ""},
		28268:                       {"Blood quartz", ""},
		28260:                       {"Blood ancient sceptre", "Dismantle"},
		28270:                       {"Ice quartz", ""},
		28262:                       {"Ice ancient sceptre", "Dismantle"},
		28274:                       {"Smoke quartz", ""},
		28264:                       {"Smoke ancient sceptre", "Dismantle"},
		28272:                       {"Shadow quartz", ""},
		28266:                       {"Shadow ancient sceptre", "Dismantle"},
		batch4aEmptyFishbowlID:      {"Empty fishbowl", ""},
		batch4aFishbowlWaterID:      {"Fishbowl", "Empty"},
		batch4aFishbowlSeaweedID:    {"Fishbowl", "Empty"},
		6670:                        {"Fishbowl", "Talk-At"},
		6671:                        {"Fishbowl", "Play-With"},
		6672:                        {"Fishbowl", "Feed"},
		batch4aSeaweedID:            {"Seaweed", ""},
		batch4aFishFoodID:           {"Fish food", ""},
		batch4aAnchoringScrollID:    {"Teleport anchoring scroll", "Read"},
		batch4aTwinflameStaffID:     {"Twinflame staff", "Wield"},
		batch4aTwinflameStaff2ID:    {"Twinflame staff", ""},
		batch4aTwinflameStaff3ID:    {"Twinflame staff", ""},
		batch4aBattlestaffID:        {"Battlestaff", ""},
		batch4aFireCrownID:          {"Fire element staff crown", ""},
		batch4aIceCrownID:           {"Ice element staff crown", ""},
		batch4aIcyBasaltID:          {"Icy basalt", "Weiss"},
		batch4aStonyBasaltID:        {"Stony basalt", "Toggle"},
	} {
		obj := defs.GetItem(id)
		if obj == nil || obj.Name != want.name {
			t.Errorf("item %d = %+v, want %q", id, obj, want.name)
			continue
		}
		if want.action != "" &&
			!strings.Contains(strings.Join(obj.InventoryActions, " "), want.action) {
			t.Errorf("item %d actions = %v, want %q", id, obj.InventoryActions, want.action)
		}
	}
	// Stony basalt carries all four options.
	if obj := defs.GetItem(batch4aStonyBasaltID); obj != nil {
		joined := strings.Join(obj.InventoryActions, "|")
		for _, option := range []string{
			"Troll Stronghold", "Troll Stronghold entrance",
			"Troll Stronghold roof", "Toggle",
		} {
			if !strings.Contains(joined, option) {
				t.Errorf("stony basalt actions = %v, want %q",
					obj.InventoryActions, option)
			}
		}
	}
	// Pet-fish sequences resolve by gameval.
	for _, action := range []string{"talk_to", "play_with", "feed"} {
		for _, fish := range []string{"blue", "green", "spine"} {
			name := "human_" + action + "_pet_fish_" + fish
			if id, ok, err := defs.GetSeqId(name); err != nil || !ok || id < 0 {
				t.Errorf("seq %s = %d ok=%v err=%v", name, id, ok, err)
			}
		}
	}
	// The basalt toggle varbit resolves by gameval.
	if id, ok, err := defs.GetVarbitId("my2arm_stronghold_tele_toggle"); err != nil || !ok || id < 0 {
		t.Errorf("basalt toggle varbit = %d ok=%v err=%v", id, ok, err)
	} else {
		t.Logf("my2arm_stronghold_tele_toggle = %d", id)
	}
	// The sailors' amulet worn-option param carries Check
	// at one of the click offsets.
	obj := defs.GetItem(batch4aSailorsAmuletID)
	found := false
	if obj != nil {
		for click := batch4aSailorsFirstWornClick; click < batch4aSailorsFirstWornClick+8; click++ {
			if value, ok := obj.Params[batch4aSailorsWornParam+
				click-batch4aSailorsFirstWornClick]; ok &&
				strings.EqualFold(strings.TrimSpace(strings.ToLower(
					strings.Trim(strings.TrimSpace(toStringBatch4a(value)), "\""))), "check") {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("sailors' amulet worn params = %v, want Check", obj)
	}
}

func toStringBatch4a(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	return ""
}
