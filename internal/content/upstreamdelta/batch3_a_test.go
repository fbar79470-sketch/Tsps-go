package upstreamdelta

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch3a-prefixed) ---

type batch3aSession struct {
	messages []string
	strings  map[int]string
	iface    int
	removed  int
	varbits  map[int]int
	sounds   [][4]int
}

func (f *batch3aSession) SendPacket([]byte)                 {}
func (f *batch3aSession) SendRunEnergy(int, bool, int, int) {}
func (f *batch3aSession) SendDestination(int, int)          {}
func (f *batch3aSession) SendVarp(int, int)                 {}
func (f *batch3aSession) FlushTick(int64) error             { return nil }
func (f *batch3aSession) Close(int, string)                 {}
func (f *batch3aSession) IsOpen() bool                      { return true }
func (f *batch3aSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch3aSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch3aSession) SendChatboxInterface(int, bool)  {}
func (f *batch3aSession) SendNpcHeadOnInterface(int, int) {}
func (f *batch3aSession) SendPlayerHeadOnInterface(int)   {}
func (f *batch3aSession) SendInterfaceAnimation(int, int) {}
func (f *batch3aSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (f *batch3aSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *batch3aSession) SendItemOnInterfaces(int, int, int)         {}
func (f *batch3aSession) SendInterfaceScript(int)                    {}
func (f *batch3aSession) IsChatboxInterface(int) bool                { return false }
func (f *batch3aSession) WithChatboxOwner(_ any, present func())     { present() }
func (f *batch3aSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *batch3aSession) SendInterface(id int) { f.iface = id }
func (f *batch3aSession) SendInterfaceRemoval() {
	f.removed++
}
func (f *batch3aSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *batch3aSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *batch3aSession) SendSoundEffect(id, loop, delay, volume int) {
	f.sounds = append(f.sounds, [4]int{id, loop, delay, volume})
}
func (f *batch3aSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *batch3aSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch3aFakeDefs struct{}

func (batch3aFakeDefs) IsStackable(id int) bool {
	switch id {
	case batch3aFireRuneID, batch3aWaterRuneID, batch3aAirRuneID,
		batch3aEarthRuneID, batch3aCosmicRuneID, batch3aSoulRuneID,
		batch3aSteamRuneID, batch3aMistRuneID, batch3aDustRuneID,
		batch3aSmokeRuneID, batch3aMudRuneID, batch3aLavaRuneID,
		batch3aAetherRuneID:
		return true
	}
	return false
}
func (batch3aFakeDefs) IsNoted(int) bool          { return false }
func (batch3aFakeDefs) WeightGrams(int) int       { return 0 }
func (batch3aFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch3aFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch3aFakeDefs) Requirements(int) []int    { return nil }
func (batch3aFakeDefs) CombatRequirement(int) int { return 0 }
func (batch3aFakeDefs) IsTradeable(int) bool      { return true }
func (batch3aFakeDefs) IsSellable(int) bool       { return true }
func (batch3aFakeDefs) IsDropable(int) bool       { return true }
func (batch3aFakeDefs) UnNote(id int) int         { return id }
func (batch3aFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch3aFakeDefs) ItemName(int) string       { return "" }
func (batch3aFakeDefs) IsMembersItem(int) bool    { return false }

func batch3aPlayer() (*game.Player, *batch3aSession) {
	p := game.NewPlayer("batch3a", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(batch3aFakeDefs{})
	sess := &batch3aSession{}
	p.Session = sess
	return p, sess
}

func batch3aGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch3aGivePreset(p *game.Player, slot, id int) {
	p.Inventory().SetItem(slot, game.NewItemWithMeta(id, 1,
		map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}))
}

// batch3aHarness captures prompts, scheduled ticks and emits.
type batch3aHarness struct {
	state       *batch3aState
	promptTitle string
	promptPairs []any
	scheduled   []batch3aScheduled
	emits       []batch3aEmit
}

type batch3aScheduled struct {
	delay int
	fn    func()
}

type batch3aEmit struct {
	name    string
	payload any
}

func batch3aNewHarness() *batch3aHarness {
	h := &batch3aHarness{}
	h.state = &batch3aState{
		prompt: func(_ *game.Player, title string, pairs ...any) bool {
			h.promptTitle = title
			h.promptPairs = pairs
			return true
		},
		scheduleFn: func(delay int, fn func()) bool {
			h.scheduled = append(h.scheduled, batch3aScheduled{delay, fn})
			return true
		},
		emit: func(name string, payload any) {
			h.emits = append(h.emits, batch3aEmit{name, payload})
		},
	}
	return h
}

// pickPrompt runs the prompt callback for label.
func (h *batch3aHarness) pickPrompt(t *testing.T, p *game.Player, label string) {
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

// runScheduled runs (and drops) the scheduled actions with
// the given delay, in order.
func (h *batch3aHarness) runScheduled(delay int) int {
	ran := 0
	var keep []batch3aScheduled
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

// advance moves the dialogue chain on (the continue click).
func batch3aAdvance(p *game.Player) {
	p.GetDialogueManager().Advance()
}

func TestBatch3APluginMetadata(t *testing.T) {
	for _, c := range []struct {
		plugin plugins.Plugin
		name   string
	}{
		{NightmareStaffOrbsPlugin, "NightmareStaffOrbs"},
		{CombinationRunesPlugin, "CombinationRunes"},
		{NoxiousHalberdPlugin, "NoxiousHalberd"},
		{GuardianBootsPlugin, "GuardianBoots"},
		{DragonHunterLancePlugin, "DragonHunterLance"},
		{RiteOfVileTransferencePlugin, "RiteOfVileTransference"},
		{LithkrenVaultNotesPlugin, "LithkrenVaultNotes"},
	} {
		if c.plugin.Name != c.name || !c.plugin.Members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: name=%q members=%v", c.name, c.plugin.Name, c.plugin.Members)
		}
	}
}

// --- NightmareStaffOrbs ---

func TestBatch3ANightmareCombineAndDismantle(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	batch3aGive(p, 0, batch3aNightmareStaffID, 1)
	batch3aGive(p, 1, batch3aEldritchOrbID, 1)
	// Orb on staff.
	if !h.state.batch3aCombineOrb(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aEldritchOrbID, UsedItemSlot: 1,
		UsedWithItemID: batch3aNightmareStaffID, UsedWithItemSlot: 0,
	}) {
		t.Fatal("combine not claimed")
	}
	if p.Inventory().ItemAt(0).ID() != batch3aEldritchStaffID ||
		p.Inventory().ItemAt(1).Amount() != 0 || !sess.has(batch3aOrbAddText) {
		t.Fatalf("combine: slot0=%v slot1=%v msgs=%v",
			p.Inventory().ItemAt(0), p.Inventory().ItemAt(1), sess.messages)
	}
	// Dismantle puts the staff back and the orb in a free slot.
	if !h.state.batch3aDismantleStaff(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch3aEldritchStaffID, Slot: 0,
	}) {
		t.Fatal("dismantle not claimed")
	}
	if p.Inventory().ItemAt(0).ID() != batch3aNightmareStaffID ||
		p.Inventory().GetAmount(batch3aEldritchOrbID) != 1 ||
		!sess.has(batch3aOrbRemoveText) {
		t.Fatalf("dismantle: slot0=%v msgs=%v", p.Inventory().ItemAt(0), sess.messages)
	}
	// Staff on orb order also combines (volatile).
	batch3aGive(p, 1, batch3aVolatileOrbID, 1)
	if !h.state.batch3aCombineOrb(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aNightmareStaffID, UsedItemSlot: 0,
		UsedWithItemID: batch3aVolatileOrbID, UsedWithItemSlot: 1,
	}) || p.Inventory().ItemAt(0).ID() != batch3aVolatileStaffID {
		t.Fatal("staff-on-orb combine failed")
	}
	// A stale slot falls through.
	if h.state.batch3aCombineOrb(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aHarmonisedOrbID, UsedItemSlot: 5,
		UsedWithItemID: batch3aNightmareStaffID, UsedWithItemSlot: 0,
	}) {
		t.Fatal("stale combine claimed")
	}
}

func TestBatch3ANightmarePresetAndFull(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	batch3aGivePreset(p, 0, batch3aNightmareStaffID)
	batch3aGive(p, 1, batch3aHarmonisedOrbID, 1)
	if !h.state.batch3aCombineOrb(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aHarmonisedOrbID, UsedItemSlot: 1,
		UsedWithItemID: batch3aNightmareStaffID, UsedWithItemSlot: 0,
	}) || !sess.has(batch3aPresetText) ||
		p.Inventory().GetAmount(batch3aHarmonisedOrbID) != 1 {
		t.Fatalf("preset combine: msgs=%v", sess.messages)
	}
	// Full inventory: dismantle refuses with the full line.
	p2, sess2 := batch3aPlayer()
	batch3aGive(p2, 0, batch3aVolatileStaffID, 1)
	for slot := 1; slot < 28; slot++ {
		batch3aGive(p2, slot, 995, 1)
	}
	if !h.state.batch3aDismantleStaff(&plugins.PluginItemActionEvent{
		Player: p2, ItemID: batch3aVolatileStaffID, Slot: 0,
	}) || !sess2.has("Not enough space in your inventory.") ||
		p2.Inventory().ItemAt(0).ID() != batch3aVolatileStaffID {
		t.Fatalf("full dismantle: msgs=%v", sess2.messages)
	}
	// Preset staff dismantle refuses.
	p3, sess3 := batch3aPlayer()
	batch3aGivePreset(p3, 0, batch3aEldritchStaffID)
	if !h.state.batch3aDismantleStaff(&plugins.PluginItemActionEvent{
		Player: p3, ItemID: batch3aEldritchStaffID, Slot: 0,
	}) || !sess3.has(batch3aPresetText) {
		t.Fatalf("preset dismantle: msgs=%v", sess3.messages)
	}
}

// --- CombinationRunes ---

func batch3aCost(items ...game.Item) *game.MagicSpellCostPayload {
	return &game.MagicSpellCostPayload{Items: items}
}

func batch3aItemsEqual(got, want []game.Item) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].ID() != want[i].ID() || got[i].Amount() != want[i].Amount() {
			return false
		}
	}
	return true
}

func TestBatch3ACombinationRunesPayFirst(t *testing.T) {
	h := batch3aNewHarness()
	p, _ := batch3aPlayer()
	batch3aGive(p, 0, batch3aMistRuneID, 10)
	batch3aGive(p, 1, batch3aAirRuneID, 10)
	batch3aGive(p, 2, batch3aWaterRuneID, 10)

	// Both runes needed: mist pays for both, then for the
	// leftover single air rune too (spent before plain).
	cost := batch3aCost(game.NewItem(batch3aAirRuneID, 3),
		game.NewItem(batch3aWaterRuneID, 2))
	cost.Player = p
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{
		game.NewItem(batch3aMistRuneID, 3),
	}) {
		t.Fatalf("both: %v", cost.Items)
	}
	// One rune needed: mist still pays first.
	cost = batch3aCost(game.NewItem(batch3aWaterRuneID, 4))
	cost.Player = p
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{game.NewItem(batch3aMistRuneID, 4)}) {
		t.Fatalf("one: %v", cost.Items)
	}
	// No combination carried for the cost: unchanged.
	cost = batch3aCost(game.NewItem(batch3aFireRuneID, 5))
	cost.Player = p
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{game.NewItem(batch3aFireRuneID, 5)}) {
		t.Fatalf("none: %v", cost.Items)
	}
	// Partial mist: the rest stays plain.
	p2, _ := batch3aPlayer()
	batch3aGive(p2, 0, batch3aMistRuneID, 1)
	cost = batch3aCost(game.NewItem(batch3aAirRuneID, 3),
		game.NewItem(batch3aWaterRuneID, 3))
	cost.Player = p2
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{
		game.NewItem(batch3aAirRuneID, 2), game.NewItem(batch3aWaterRuneID, 2),
		game.NewItem(batch3aMistRuneID, 1),
	}) {
		t.Fatalf("partial: %v", cost.Items)
	}
}

func TestBatch3ACombinationRunesAetherAndPouch(t *testing.T) {
	h := batch3aNewHarness()
	p, _ := batch3aPlayer()
	batch3aGive(p, 0, batch3aAetherRuneID, 2)
	// One aether pays cosmic+soul together.
	cost := batch3aCost(game.NewItem(batch3aCosmicRuneID, 1),
		game.NewItem(batch3aSoulRuneID, 1))
	cost.Player = p
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{game.NewItem(batch3aAetherRuneID, 1)}) {
		t.Fatalf("aether both: %v", cost.Items)
	}
	// A rune source (pouch) supplies combination runes the
	// inventory lacks.
	h.state.runeSourceFn = func(_ *game.Player, items []game.Item) bool {
		return len(items) == 1 && items[0].ID() == batch3aLavaRuneID &&
			items[0].Amount() <= 3
	}
	p2, _ := batch3aPlayer()
	cost = batch3aCost(game.NewItem(batch3aEarthRuneID, 2),
		game.NewItem(batch3aFireRuneID, 5))
	cost.Player = p2
	h.state.batch3aPayWithCombinationRunes(cost)
	if !batch3aItemsEqual(cost.Items, []game.Item{
		game.NewItem(batch3aFireRuneID, 2), game.NewItem(batch3aLavaRuneID, 3),
	}) {
		t.Fatalf("pouch lava: %v", cost.Items)
	}
	// Both-runes pass runs across combinations before the
	// single-rune pass: smoke (air+fire) and steam
	// (water+fire) share the fire need.
	h.state.runeSourceFn = nil
	p3, _ := batch3aPlayer()
	batch3aGive(p3, 0, batch3aSmokeRuneID, 5)
	batch3aGive(p3, 1, batch3aSteamRuneID, 5)
	cost = batch3aCost(game.NewItem(batch3aAirRuneID, 1),
		game.NewItem(batch3aWaterRuneID, 1), game.NewItem(batch3aFireRuneID, 1))
	cost.Player = p3
	h.state.batch3aPayWithCombinationRunes(cost)
	// Smoke takes air+fire first (upstream order), steam then
	// pays water alone.
	if !batch3aItemsEqual(cost.Items, []game.Item{
		game.NewItem(batch3aSmokeRuneID, 1), game.NewItem(batch3aSteamRuneID, 1),
	}) {
		t.Fatalf("shared fire: %v", cost.Items)
	}
	// A foreign payload shape is left alone.
	h.state.batch3aPayWithCombinationRunes(map[string]any{"items": 1})
	h.state.batch3aPayWithCombinationRunes(nil)
}

// --- NoxiousHalberd ---

func batch3aNoxiousPlayer(t *testing.T, level int) (*game.Player, *batch3aSession) {
	t.Helper()
	p, sess := batch3aPlayer()
	batch3aGive(p, 0, batch3aNoxiousPointID, 1)
	batch3aGive(p, 1, batch3aNoxiousBladeID, 1)
	batch3aGive(p, 2, batch3aNoxiousPommelID, 1)
	p.Skills().SetMaxLevel(game.SkillCrafting, level)
	p.Skills().SetCurrentLevel(game.SkillCrafting, level, false)
	p.Skills().SetMaxLevel(game.SkillSmithing, level)
	p.Skills().SetCurrentLevel(game.SkillSmithing, level, false)
	return p, sess
}

func TestBatch3ANoxiousAssemble(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aNoxiousPlayer(t, 72)
	if !h.state.batch3aNoxiousCombine(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aNoxiousPointID, UsedItemSlot: 0,
		UsedWithItemID: batch3aNoxiousBladeID, UsedWithItemSlot: 1,
	}) {
		t.Fatal("combine not claimed")
	}
	batch3aAdvance(p) // continue: Yes/No prompt
	if h.promptTitle != "Do you wish to create a noxious halberd?" {
		t.Fatalf("prompt title = %q", h.promptTitle)
	}
	h.pickPrompt(t, p, "Yes.")
	if len(h.scheduled) != 2 {
		t.Fatalf("scheduled = %v, want animation + finish", h.scheduled)
	}
	if h.runScheduled(batch3aNoxiousAnimTick) != 1 {
		t.Fatal("no animation tick")
	}
	if p.Inventory().GetAmount(batch3aNoxiousHalberdID) != 0 {
		t.Fatal("halberd before the assembled tick")
	}
	craftXP := p.Skills().Experience(game.SkillCrafting)
	if h.runScheduled(batch3aNoxiousDoneTick) != 1 {
		t.Fatal("no assembled tick")
	}
	if p.Inventory().GetAmount(batch3aNoxiousHalberdID) != 1 ||
		p.Inventory().GetAmount(batch3aNoxiousPointID) != 0 ||
		p.Inventory().GetAmount(batch3aNoxiousBladeID) != 0 ||
		p.Inventory().GetAmount(batch3aNoxiousPommelID) != 0 {
		t.Fatal("pieces not swapped for the halberd")
	}
	if got := p.Skills().Experience(game.SkillCrafting) - craftXP; got != batch3aNoxiousXP {
		t.Fatalf("crafting xp +%d, want %d", got, batch3aNoxiousXP)
	}
	if len(sess.sounds) != 1 || sess.sounds[0][0] != batch3aNoxiousSound {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	if !sess.has(batch3aNoxiousDoneText) {
		t.Fatalf("no success box line: %v", sess.messages)
	}
}

func TestBatch3ANoxiousRefusals(t *testing.T) {
	h := batch3aNewHarness()
	// Missing piece names the first missing piece.
	p, sess := batch3aPlayer()
	batch3aGive(p, 0, batch3aNoxiousPointID, 1)
	batch3aGive(p, 1, batch3aNoxiousBladeID, 1)
	if !h.state.batch3aNoxiousCombine(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aNoxiousPointID, UsedItemSlot: 0,
		UsedWithItemID: batch3aNoxiousBladeID, UsedWithItemSlot: 1,
	}) || !sess.has("requires at least one noxious pommel") {
		t.Fatalf("missing pommel: %v", sess.messages)
	}
	// Levels below 72 refuse after the pieces check.
	p2, sess2 := batch3aNoxiousPlayer(t, 71)
	if !h.state.batch3aNoxiousCombine(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItemID: batch3aNoxiousBladeID, UsedItemSlot: 1,
		UsedWithItemID: batch3aNoxiousPommelID, UsedWithItemSlot: 2,
	}) || !sess2.has("requires level 72 crafting & smithing") {
		t.Fatalf("level refusal: %v", sess2.messages)
	}
	// A piece dropped during the wait stops the finish.
	p3, _ := batch3aNoxiousPlayer(t, 72)
	h.state.batch3aNoxiousAssemble(p3)
	p3.Inventory().DeleteNumber(batch3aNoxiousPommelID, 1)
	h.runScheduled(batch3aNoxiousDoneTick)
	if p3.Inventory().GetAmount(batch3aNoxiousHalberdID) != 0 ||
		p3.Inventory().GetAmount(batch3aNoxiousPointID) != 1 {
		t.Fatal("finish consumed pieces after a drop")
	}
	// No. consumes nothing.
	h2 := batch3aNewHarness()
	p4, _ := batch3aNoxiousPlayer(t, 72)
	h2.state.batch3aNoxiousCombine(&plugins.PluginItemOnItemEvent{
		Player: p4, UsedItemID: batch3aNoxiousPointID, UsedItemSlot: 0,
		UsedWithItemID: batch3aNoxiousPommelID, UsedWithItemSlot: 2,
	})
	batch3aAdvance(p4)
	h2.pickPrompt(t, p4, "No.")
	if len(h2.scheduled) != 0 || p4.Inventory().GetAmount(batch3aNoxiousPointID) != 1 {
		t.Fatal("No. scheduled or consumed")
	}
}

// --- GuardianBoots ---

func TestBatch3AGuardianBoots(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	batch3aGive(p, 3, batch3aBandosBootsID, 1)
	batch3aGive(p, 5, batch3aTourmalineCoreID, 1)
	if !h.state.batch3aGuardianUse(&plugins.PluginItemOnItemEvent{
		Player:     p,
		UsedItem:   game.NewItem(batch3aTourmalineCoreID, 1),
		UsedItemID: batch3aTourmalineCoreID, UsedItemSlot: 5,
		UsedWithItem:   game.NewItem(batch3aBandosBootsID, 1),
		UsedWithItemID: batch3aBandosBootsID, UsedWithItemSlot: 3,
	}) {
		t.Fatal("use not claimed")
	}
	batch3aAdvance(p)
	if h.promptTitle != batch3aGuardianMenuTitle {
		t.Fatalf("prompt title = %q", h.promptTitle)
	}
	h.pickPrompt(t, p, "Yes.")
	if p.Inventory().GetAmount(batch3aGuardianBootsID) != 0 {
		t.Fatal("boots before the tick")
	}
	if h.runScheduled(1) != 1 {
		t.Fatal("no combine tick")
	}
	if p.Inventory().GetAmount(batch3aGuardianBootsID) != 1 ||
		p.Inventory().GetAmount(batch3aBandosBootsID) != 0 ||
		p.Inventory().GetAmount(batch3aTourmalineCoreID) != 0 ||
		!sess.has("core is absorbed rapidly") {
		t.Fatalf("combine: msgs=%v", sess.messages)
	}
	// Preset core refuses at once.
	p2, sess2 := batch3aPlayer()
	batch3aGive(p2, 0, batch3aBandosBootsID, 1)
	batch3aGivePreset(p2, 1, batch3aTourmalineCoreID)
	preset := p2.Inventory().ItemAt(1)
	if !h.state.batch3aGuardianUse(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItem: preset, UsedItemID: batch3aTourmalineCoreID,
		UsedItemSlot: 1, UsedWithItem: game.NewItem(batch3aBandosBootsID, 1),
		UsedWithItemID: batch3aBandosBootsID, UsedWithItemSlot: 0,
	}) || !sess2.has(batch3aPresetText) {
		t.Fatalf("preset core: %v", sess2.messages)
	}
	// Ingredients gone by the tick: nothing happens.
	p3, _ := batch3aPlayer()
	batch3aGive(p3, 0, batch3aBandosBootsID, 1)
	h.state.batch3aGuardianConfirm(p3)
	h.runScheduled(1)
	if p3.Inventory().GetAmount(batch3aGuardianBootsID) != 0 ||
		p3.Inventory().GetAmount(batch3aBandosBootsID) != 1 {
		t.Fatal("combine without ingredients")
	}
}

// --- DragonHunterLance ---

func TestBatch3ADragonHunterLance(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	batch3aGive(p, 2, batch3aHydrasClawID, 1)
	batch3aGive(p, 4, batch3aZamorakianHastaID, 1)
	if !h.state.batch3aLanceAsk(&plugins.PluginItemOnItemEvent{
		Player:     p,
		UsedItem:   game.NewItem(batch3aHydrasClawID, 1),
		UsedItemID: batch3aHydrasClawID, UsedItemSlot: 2,
		UsedWithItem:   game.NewItem(batch3aZamorakianHastaID, 1),
		UsedWithItemID: batch3aZamorakianHastaID, UsedWithItemSlot: 4,
	}) {
		t.Fatal("ask not claimed")
	}
	batch3aAdvance(p)
	if h.promptTitle != batch3aLanceMenuTitle {
		t.Fatalf("prompt title = %q", h.promptTitle)
	}
	h.pickPrompt(t, p, batch3aLanceProceed)
	if h.runScheduled(1) != 1 {
		t.Fatal("no combine tick")
	}
	// The lance takes the claw's slot, the hasta's empties.
	if p.Inventory().ItemAt(2).ID() != batch3aDragonHunterLanceID ||
		p.Inventory().ItemAt(4).Amount() != 0 ||
		!sess.has(batch3aLanceSuccessText) {
		t.Fatalf("combine: slot2=%v slot4=%v msgs=%v",
			p.Inventory().ItemAt(2), p.Inventory().ItemAt(4), sess.messages)
	}
	if len(sess.sounds) != 1 || sess.sounds[0][0] != batch3aLanceSound {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	// Cancel closes and consumes nothing; a missing plain
	// copy falls through.
	p2, sess2 := batch3aPlayer()
	batch3aGivePreset(p2, 0, batch3aHydrasClawID)
	batch3aGive(p2, 1, batch3aZamorakianHastaID, 1)
	if !h.state.batch3aLanceAsk(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItem: p2.Inventory().ItemAt(0),
		UsedItemID: batch3aHydrasClawID, UsedItemSlot: 0,
		UsedWithItem:   game.NewItem(batch3aZamorakianHastaID, 1),
		UsedWithItemID: batch3aZamorakianHastaID, UsedWithItemSlot: 1,
	}) || !sess2.has(batch3aPresetText) {
		t.Fatalf("preset claw: %v", sess2.messages)
	}
	p3, _ := batch3aPlayer()
	batch3aGive(p3, 0, batch3aHydrasClawID, 1)
	if h.state.batch3aLanceAsk(&plugins.PluginItemOnItemEvent{
		Player: p3, UsedItem: game.NewItem(batch3aHydrasClawID, 1),
		UsedItemID: batch3aHydrasClawID, UsedItemSlot: 0,
		UsedWithItem:   game.NewItem(batch3aZamorakianHastaID, 1),
		UsedWithItemID: batch3aZamorakianHastaID, UsedWithItemSlot: 1,
	}) {
		t.Fatal("ask claimed without a hasta")
	}
}

// --- RiteOfVileTransference ---

func TestBatch3ARiteReadAndUpgrade(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	const riteID = 30806 // cache-read in the cache leg
	batch3aGive(p, 0, riteID, 1)
	if !h.state.batch3aReadRite(&plugins.PluginItemActionEvent{
		Player: p, ItemID: riteID, Slot: 0,
	}) {
		t.Fatal("read not claimed")
	}
	batch3aAdvance(p) // intro box -> consume menu
	current, ok := p.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if !ok || current.GetTitle() != batch3aRiteConsumeTitle ||
		len(current.GetOptions()) != 2 ||
		current.GetOptions()[0] != batch3aRiteUpgradeOption {
		t.Fatalf("menu = %+v", p.GetDialogueManager().GetCurrent())
	}
	current.Execute(game.DialogueOption(1)) // Upgrade
	if p.Inventory().GetAmount(riteID) != 0 ||
		!batch3aRiteIsUpgraded(p) ||
		sess.varbits[batch3aScrollUsedVarbit] != 1 {
		t.Fatalf("upgrade: varbits=%v", sess.varbits)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != [4]int{batch3aRiteSound, 1, batch3aRiteDelay, 255} {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	if len(h.emits) != 1 || h.emits[0].name != "arceuus:death-charge-upgraded" {
		t.Fatalf("emits = %v", h.emits)
	}
	// The upgraded box follows six ticks later.
	if h.runScheduled(batch3aRiteBoxTicks) != 1 ||
		!sess.has("upgrade an Arceuus Spell") {
		t.Fatalf("upgraded box: msgs=%v", sess.messages)
	}
	// A second rite reads the nothing-more line, unconsumed.
	batch3aGive(p, 0, riteID, 1)
	if !h.state.batch3aReadRite(&plugins.PluginItemActionEvent{
		Player: p, ItemID: riteID, Slot: 0,
	}) || !sess.has("nothing more for you to learn") ||
		p.Inventory().GetAmount(riteID) != 1 {
		t.Fatalf("second read: msgs=%v", sess.messages)
	}
	// Login sync sends the varbit both ways.
	p2, sess2 := batch3aPlayer()
	h.state.batch3aRiteLogin(&plugins.PlayerLoginEvent{Player: p2})
	if sess2.varbits[batch3aScrollUsedVarbit] != 0 {
		t.Fatalf("login varbit = %v", sess2.varbits)
	}
	p2.SetAttribute(batch3aDeathChargeUpgradedAttr, true)
	h.state.batch3aRiteLogin(&plugins.PlayerLoginEvent{Player: p2})
	if sess2.varbits[batch3aScrollUsedVarbit] != 1 {
		t.Fatalf("login varbit upgraded = %v", sess2.varbits)
	}
	// Cancel consumes nothing.
	p3, _ := batch3aPlayer()
	batch3aGive(p3, 0, riteID, 1)
	h.state.batch3aReadRite(&plugins.PluginItemActionEvent{
		Player: p3, ItemID: riteID, Slot: 0,
	})
	batch3aAdvance(p3)
	menu := p3.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	menu.Execute(game.DialogueOption(2)) // Cancel
	if p3.Inventory().GetAmount(riteID) != 1 || batch3aRiteIsUpgraded(p3) {
		t.Fatal("cancel consumed or upgraded")
	}
}

// --- LithkrenVaultNotes ---

func TestBatch3ALithkrenSearchReadCombine(t *testing.T) {
	h := batch3aNewHarness()
	p, sess := batch3aPlayer()
	// Inspect the first machinery: note 1 with sound and box.
	if !h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3aLithkrenSources[0].locID,
	}) || p.Inventory().GetAmount(batch3aLithkrenSources[0].noteID) != 1 ||
		!sess.has("You find some notes next to the machinery.") {
		t.Fatalf("search: msgs=%v", sess.messages)
	}
	if len(sess.sounds) != 1 || sess.sounds[0][0] != batch3aLithkrenFindSound {
		t.Fatalf("sounds = %v", sess.sounds)
	}
	// Again while carrying it: nothing of interest.
	if !h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3aLithkrenSources[0].locID,
	}) || !sess.has("You inspect the machinery, but find nothing of interest.") {
		t.Fatalf("re-search: msgs=%v", sess.messages)
	}
	// The crate's wording differs.
	if !h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3aLithkrenSources[6].locID,
	}) || !sess.has("You find some notes in the crate.") {
		t.Fatalf("crate: msgs=%v", sess.messages)
	}
	// An unrelated loc falls through.
	if h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 99999,
	}) {
		t.Fatal("foreign loc claimed")
	}
	// Read note 1: interface 291, twelve lines from child 5.
	if !h.state.batch3aLithkrenRead(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch3aLithkrenSources[0].noteID,
	}) || sess.iface != batch3aLithkrenInterface ||
		sess.strings[(batch3aLithkrenInterface<<16)|8] !=
			"Another setback. Once again the humans are responsible." {
		t.Fatalf("read: iface=%d strings=%v", sess.iface, sess.strings)
	}
	// Other "Old notes" fall through.
	if h.state.batch3aLithkrenRead(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 12345,
	}) {
		t.Fatal("foreign notes claimed")
	}
	// Combining without all seven falls through.
	if h.state.batch3aLithkrenCombine(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aLithkrenSources[0].noteID,
		UsedWithItemID: batch3aLithkrenSources[6].noteID,
	}) {
		t.Fatal("partial combine claimed")
	}
	// All seven carried: the book, attribute and varbit.
	for i, source := range batch3aLithkrenSources {
		batch3aGive(p, i, source.noteID, 1)
	}
	if !h.state.batch3aLithkrenCombine(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch3aLithkrenSources[0].noteID,
		UsedWithItemID: batch3aLithkrenSources[1].noteID,
	}) || p.Inventory().GetAmount(batch3aLithkrenBookID) != 1 ||
		!batch3aLithkrenCombinedFlag(p) ||
		sess.varbits[batch3aLithkrenVarbit] != 1 ||
		!sess.has(batch3aLithkrenCombined) {
		t.Fatalf("combine: varbits=%v msgs=%v", sess.varbits, sess.messages)
	}
	for _, source := range batch3aLithkrenSources {
		if p.Inventory().GetAmount(source.noteID) != 0 {
			t.Fatal("a note survived the combine")
		}
	}
	// Owning the book stops further finds; login re-sends.
	if !h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch3aLithkrenSources[3].locID,
	}) || !sess.has("You inspect the incubator, but find nothing of interest.") {
		t.Fatalf("book-owned search: msgs=%v", sess.messages)
	}
	p2, sess2 := batch3aPlayer()
	h.state.batch3aLithkrenLogin(&plugins.PlayerLoginEvent{Player: p2})
	if len(sess2.varbits) != 0 {
		t.Fatalf("login varbit before combine: %v", sess2.varbits)
	}
	p2.SetAttribute(batch3aLithkrenCombinedAttr, 1)
	h.state.batch3aLithkrenLogin(&plugins.PlayerLoginEvent{Player: p2})
	if sess2.varbits[batch3aLithkrenVarbit] != 1 {
		t.Fatalf("login varbit after combine: %v", sess2.varbits)
	}
	// A banked note also counts as owned.
	p3, sess3 := batch3aPlayer()
	p3.Bank(0).AddItem(game.NewItem(batch3aLithkrenSources[1].noteID, 1))
	if !h.state.batch3aLithkrenSearch(&plugins.ObjectInteractionEvent{
		Player: p3, ObjectID: batch3aLithkrenSources[1].locID,
	}) || !sess3.has("but find nothing of interest") ||
		p3.Inventory().GetAmount(batch3aLithkrenSources[1].noteID) != 0 {
		t.Fatalf("banked search: msgs=%v", sess3.messages)
	}
}

// TestBatch3ACacheLeg reads the real rev-242 cache
// (BATCH3_A_CACHE_DIR): the transcribed item ids carry the
// upstream names and options, and every gameval this file
// resolved by hand (Lithkren locs/notes/book, Noxious and
// Rite sequences, Rite spotanim, both varbits) resolves to
// the transcribed id.
func TestBatch3ACacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH3_A_CACHE_DIR")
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
		batch3aNightmareStaffID:    {"Nightmare staff", "Wield"},
		batch3aHarmonisedStaffID:   {"Harmonised Nightmare staff", "Dismantle"},
		batch3aVolatileStaffID:     {"Volatile Nightmare staff", "Dismantle"},
		batch3aEldritchStaffID:     {"Eldritch Nightmare staff", "Dismantle"},
		batch3aHarmonisedOrbID:     {"Harmonised orb", ""},
		batch3aVolatileOrbID:       {"Volatile orb", ""},
		batch3aEldritchOrbID:       {"Eldritch orb", ""},
		batch3aMistRuneID:          {"Mist rune", ""},
		batch3aDustRuneID:          {"Dust rune", ""},
		batch3aMudRuneID:           {"Mud rune", ""},
		batch3aSmokeRuneID:         {"Smoke rune", ""},
		batch3aSteamRuneID:         {"Steam rune", ""},
		batch3aLavaRuneID:          {"Lava rune", ""},
		batch3aAetherRuneID:        {"Aether rune", ""},
		batch3aNoxiousPointID:      {"Noxious point", ""},
		batch3aNoxiousBladeID:      {"Noxious blade", ""},
		batch3aNoxiousPommelID:     {"Noxious pommel", ""},
		batch3aNoxiousHalberdID:    {"Noxious halberd", "Wield"},
		batch3aBandosBootsID:       {"Bandos boots", "Wear"},
		batch3aTourmalineCoreID:    {"Black tourmaline core", "Inspect"},
		batch3aGuardianBootsID:     {"Guardian boots", "Wear"},
		batch3aHydrasClawID:        {"Hydra's claw", ""},
		batch3aZamorakianHastaID:   {"Zamorakian hasta", "Wield"},
		batch3aDragonHunterLanceID: {"Dragon hunter lance", "Wield"},
		30806:                      {"Rite of vile transference", "Read"},
		batch3aLithkrenBookID:      {"Lithkren vault notes", "Read"},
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
	locGamevals := []string{
		"lithkren_vault_machine_notes", "lithkren_vault_machine_notes_2",
		"lithkren_vault_machine_notes_3", "lithkren_vault_machine_notes_4",
		"lithkren_vault_machine_notes_5", "lithkren_vault_machine_notes_6",
		"lithkren_vault_crate_notes",
	}
	locNames := []string{
		"Machinery", "Machinery", "Ancient Machinery", "Incubator",
		"Incubator", "Machinery", "Stone crate",
	}
	for i, source := range batch3aLithkrenSources {
		locID, ok, err := defs.GetLocId(locGamevals[i])
		if err != nil || !ok || locID != source.locID {
			t.Errorf("loc %s = %d ok=%v err=%v, want %d",
				locGamevals[i], locID, ok, err, source.locID)
		}
		loc := defs.GetObject(source.locID)
		if loc == nil || loc.Name != locNames[i] {
			t.Errorf("loc %d = %+v, want %q", source.locID, loc, locNames[i])
		}
		noteGameval := "ds2_lithkren_notes_" + string(rune('1'+i))
		noteID, ok, err := defs.GetObjId(noteGameval)
		if err != nil || !ok || noteID != source.noteID {
			t.Errorf("obj %s = %d ok=%v err=%v, want %d",
				noteGameval, noteID, ok, err, source.noteID)
		}
		note := defs.GetItem(source.noteID)
		if note == nil || note.Name != "Old notes" ||
			!strings.Contains(strings.Join(note.InventoryActions, " "), "Read") {
			t.Errorf("note %d = %+v", source.noteID, note)
		}
	}
	if id, ok, err := defs.GetObjId("ds2_lithkren_notes_complete"); err != nil || !ok || id != batch3aLithkrenBookID {
		t.Errorf("book = %d ok=%v err=%v, want %d", id, ok, err, batch3aLithkrenBookID)
	}
	for name, want := range map[string]int{
		"human_fletching_noxious_halberd":     batch3aNoxiousSeq,
		"qip_watchtower_read_scroll_and_stop": batch3aRiteReadSeq,
	} {
		id, ok, err := defs.GetSeqId(name)
		if err != nil || !ok || id != want {
			t.Errorf("seq %s = %d ok=%v err=%v, want %d", name, id, ok, err, want)
		}
	}
	if id, ok, err := defs.GetSpotanimId("death_charge_upgrade_cast_spotanim"); err != nil || !ok || id != batch3aRiteSpotanim {
		t.Errorf("spotanim = %d ok=%v err=%v, want %d", id, ok, err, batch3aRiteSpotanim)
	}
	for name, want := range map[string]int{
		"death_charge_scroll_used": batch3aScrollUsedVarbit,
		"ds2_lithkren_notes":       batch3aLithkrenVarbit,
	} {
		id, ok, err := defs.GetVarbitId(name)
		if err != nil || !ok || id != want {
			t.Errorf("varbit %s = %d ok=%v err=%v, want %d", name, id, ok, err, want)
		}
	}
}
