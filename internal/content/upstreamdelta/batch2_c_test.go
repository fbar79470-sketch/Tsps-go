package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch2c-prefixed) ---

type batch2cSession struct {
	game.SessionPort
	messages   []string
	varbits    map[int]int
	scripts    []int
	scriptArgs map[int][]game.ClientScriptArg
	iface      int
	strings    map[int]string
	removed    int
	sounds     []int
	menu       *game.CreationMenu
}

func (f *batch2cSession) IsOpen() bool      { return true }
func (f *batch2cSession) SendPacket([]byte) {}
func (f *batch2cSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch2cSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch2cSession) SendInterface(id int)  { f.iface = id }
func (f *batch2cSession) SendInterfaceRemoval() { f.removed++ }
func (f *batch2cSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *batch2cSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *batch2cSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
	if f.scriptArgs == nil {
		f.scriptArgs = map[int][]game.ClientScriptArg{}
	}
	f.scriptArgs[id] = args
}
func (f *batch2cSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *batch2cSession) SendSoundEffect(id, _, _, _ int) {
	f.sounds = append(f.sounds, id)
}
func (f *batch2cSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *batch2cSession) SendCreationMenu(menu *game.CreationMenu, _ func(int) string, _ int, _ bool) {
	f.menu = menu
}
func (f *batch2cSession) CloseCreationMenu() {}
func (f *batch2cSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch2cFakeDefs struct{}

func (batch2cFakeDefs) IsStackable(id int) bool {
	return id == batch2cCoinsID || id == batch2cShardID
}
func (batch2cFakeDefs) IsNoted(int) bool          { return false }
func (batch2cFakeDefs) WeightGrams(int) int       { return 0 }
func (batch2cFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch2cFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch2cFakeDefs) Requirements(int) []int    { return nil }
func (batch2cFakeDefs) CombatRequirement(int) int { return 0 }
func (batch2cFakeDefs) IsTradeable(int) bool      { return true }
func (batch2cFakeDefs) IsSellable(int) bool       { return true }
func (batch2cFakeDefs) IsDropable(int) bool       { return true }
func (batch2cFakeDefs) UnNote(id int) int         { return id }
func (batch2cFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch2cFakeDefs) ItemName(int) string       { return "" }
func (batch2cFakeDefs) IsMembersItem(int) bool    { return false }

func batch2cPlayer() (*game.Player, *batch2cSession) {
	p := game.NewPlayer("batch2c", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.GetCombat() // bind combatant identity for AsPlayer
	p.SetItemDefinitions(batch2cFakeDefs{})
	sess := &batch2cSession{}
	p.Session = sess
	return p, sess
}

func batch2cGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func TestBatch2cPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{ShadowSpidersPlugin, "ShadowSpiders", true},
		{AmrodPlugin, "Amrod", true},
		{CommemorativePlaquesPlugin, "CommemorativePlaques", false},
		{CrystalSawPlugin, "CrystalSaw", true},
		{CandleSellerPlugin, "CandleSeller", true},
		{AlpacaPlugin, "Alpaca", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v", c.name, c.plugin.Name, c.plugin.Members)
		}
	}
}

// --- ShadowSpiders ---

func TestBatch2cPrayerDrainTable(t *testing.T) {
	for prayer, want := range map[int]int{0: 0, 1: 0, 2: 1, 3: 2, 7: 4, 13: 7, 21: 11, 99: 50} {
		if got := batch2cPrayerDrain(prayer); got != want {
			t.Errorf("drain(%d) = %d, want %d", prayer, got, want)
		}
	}
}

func TestBatch2cShadowSpiderEngagement(t *testing.T) {
	state := newBatch2cState()
	player, sess := batch2cPlayer()
	player.Skills().SetMaxLevel(game.SkillPrayer, 99)
	player.Skills().SetCurrentLevel(game.SkillPrayer, 21, false)
	spider := game.NewNPC(batch2cShadowSpiderID, game.Location{X: 3201, Y: 3200})
	spider.GetCombat()
	method := &batch2cShadowMethod{state: state}
	if method.Type() != game.CombatTypeMelee || len(method.Hits(&spider.Mobile, &player.Mobile)) != 1 {
		t.Fatal("method shape")
	}
	state.batch2cDrainOnEngage(&spider.Mobile, &player.Mobile)
	if got := player.Skills().CurrentLevel(game.SkillPrayer); got != 10 {
		t.Fatalf("prayer after drain = %d, want 10 (21-11)", got)
	}
	if !sess.has(batch2cDrainMessage) {
		t.Fatalf("no drain message: %v", sess.messages)
	}
	// Later swings at the same player don't drain.
	state.batch2cDrainOnEngage(&spider.Mobile, &player.Mobile)
	if got := player.Skills().CurrentLevel(game.SkillPrayer); got != 10 {
		t.Fatalf("second swing drained: %d", got)
	}
	// Combat ending re-arms the drain.
	method.OnCombatEnded(&spider.Mobile)
	state.batch2cDrainOnEngage(&spider.Mobile, &player.Mobile)
	if got := player.Skills().CurrentLevel(game.SkillPrayer); got != 5 {
		t.Fatalf("re-engage drain: prayer = %d, want 5 (10-5)", got)
	}
	// Never the last point, and no message when nothing drains.
	player.Skills().SetCurrentLevel(game.SkillPrayer, 1, false)
	method.OnCombatEnded(&spider.Mobile)
	before := len(sess.messages)
	state.batch2cDrainOnEngage(&spider.Mobile, &player.Mobile)
	if player.Skills().CurrentLevel(game.SkillPrayer) != 1 || len(sess.messages) != before {
		t.Fatal("drained the last point or messaged")
	}
}

func TestBatch2cSpectralShieldHalves(t *testing.T) {
	state := newBatch2cState()
	player, _ := batch2cPlayer()
	player.Equipment().Set(game.ShieldSlot, game.NewItem(12821, 1))
	if got := state.batch2cDrainModified(player, 11); got != 5 {
		t.Fatalf("spectral halving 11 -> %d, want 5", got)
	}
	state.randFloat = func() float64 { return 0.9 }
	if got := state.batch2cDrainModified(player, 1); got != 0 {
		t.Fatalf("spectral 1 (tails) -> %d, want 0", got)
	}
	state.randFloat = func() float64 { return 0.1 }
	if got := state.batch2cDrainModified(player, 1); got != 1 {
		t.Fatalf("spectral 1 (heads) -> %d, want 1", got)
	}
	player.Equipment().Set(game.ShieldSlot, game.NewItem(1201, 1))
	if got := state.batch2cDrainModified(player, 11); got != 11 {
		t.Fatalf("plain shield modified drain: %d", got)
	}
}

// --- Amrod ---

func TestBatch2cAmrodExchange(t *testing.T) {
	state := newBatch2cState()
	player, _ := batch2cPlayer()
	batch2cGive(player, 0, batch2cSeeds[0].id, 1)
	batch2cGive(player, 1, batch2cSeeds[0].id, 1)
	batch2cGive(player, 2, batch2cSeeds[4].id, 1)
	state.batch2cAmrodExchange(player, batch2cSeeds[0], 2)
	if player.Inventory().GetAmount(batch2cSeeds[0].id) != 0 ||
		player.Inventory().GetAmount(batch2cShardID) != 200 {
		t.Fatalf("exchange: seeds=%d shards=%d",
			player.Inventory().GetAmount(batch2cSeeds[0].id),
			player.Inventory().GetAmount(batch2cShardID))
	}
	// More than held: nothing moves.
	state.batch2cAmrodExchange(player, batch2cSeeds[4], 2)
	if player.Inventory().GetAmount(batch2cSeeds[4].id) != 1 ||
		player.Inventory().GetAmount(batch2cShardID) != 200 {
		t.Fatal("over-held exchange moved items")
	}
	state.batch2cAmrodExchange(player, batch2cSeeds[4], 1)
	if player.Inventory().GetAmount(batch2cShardID) != 1700 {
		t.Fatalf("enhanced weapon seed shards = %d, want 1700",
			player.Inventory().GetAmount(batch2cShardID))
	}
}

func TestBatch2cAmrodMenuAndPrompt(t *testing.T) {
	state := newBatch2cState()
	player, sess := batch2cPlayer()
	batch2cGive(player, 0, batch2cSeeds[1].id, 1)
	batch2cGive(player, 1, batch2cSeeds[1].id, 1)
	state.batch2cAmrodOpenMenu(player)
	if sess.menu == nil || sess.menu.Title() != batch2cAmrodMenuTitle ||
		len(sess.menu.Items()) != 5 || sess.menu.Options().Mode != 4 ||
		sess.menu.EffectiveMaxAmount() != 2 {
		t.Fatalf("menu: %+v", sess.menu)
	}
	var title string
	var yes plugins.PromptCallback
	state.prompt = func(_ *game.Player, promptTitle string, pairs ...any) bool {
		title = promptTitle
		yes, _ = pairs[1].(plugins.PromptCallback)
		return true
	}
	// Requested amount clamps to held.
	sess.menu.Execute(batch2cSeeds[1].id, 99)
	if title != "Trade 2 x Crystal weapon seed for 20 crystal shards?" || yes == nil {
		t.Fatalf("prompt title %q", title)
	}
	yes(player, 0, "Yes.")
	if player.Inventory().GetAmount(batch2cShardID) != 20 {
		t.Fatalf("shards after Yes = %d, want 20", player.Inventory().GetAmount(batch2cShardID))
	}
	// Selecting an unheld seed shows no prompt.
	title = ""
	state.batch2cAmrodSelect(player, batch2cSeeds[2], 1)
	if title != "" {
		t.Fatalf("unheld seed prompted: %q", title)
	}
}

func TestBatch2cAmrodDialogueAction(t *testing.T) {
	state := newBatch2cState()
	player, sess := batch2cPlayer()
	var delay int
	var scheduled func()
	state.scheduleDelay = func(d int, fn func()) { delay, scheduled = d, fn }
	event := &game.NpcDialogueActionEvent{
		Player: player, DefinitionName: "Amrod", Text: batch2cAmrodActionText,
	}
	state.batch2cAmrodDialogueAction(event)
	if !event.Handled || !event.End || delay != 1 || scheduled == nil {
		t.Fatalf("action: handled=%v end=%v delay=%d", event.Handled, event.End, delay)
	}
	scheduled()
	if sess.menu == nil {
		t.Fatal("menu did not open a tick later")
	}
	other := &game.NpcDialogueActionEvent{
		Player: player, DefinitionName: "Someone", Text: batch2cAmrodActionText,
	}
	state.batch2cAmrodDialogueAction(other)
	if other.Handled {
		t.Fatal("claimed another NPC's action step")
	}
}

// --- CommemorativePlaques ---

func TestBatch2cPlaques(t *testing.T) {
	state := newBatch2cState()
	state.plaqueLocIDs = map[int]int{111: 0, 222: 1}
	state.plaqueIface, state.plaqueTitle = 777, 888
	player, sess := batch2cPlayer()
	if !state.batch2cReadPlaque(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: 111,
	}) {
		t.Fatal("trophy Read not claimed")
	}
	if sess.iface != 777 || sess.strings[888] != "Old School Clan Cup Winners" {
		t.Fatalf("iface=%d title=%q", sess.iface, sess.strings[888])
	}
	if len(sess.scripts) != 2 || sess.scripts[0] != 2524 || sess.scripts[1] != 498 {
		t.Fatalf("scripts %v, want [2524 498]", sess.scripts)
	}
	args := sess.scriptArgs[498]
	if len(args) != 2 || !strings.Contains(args[0].StringValue(), "Ancient Fury") ||
		!strings.Contains(args[1].StringValue(), "P2P All-Out Champions 2014") {
		t.Fatalf("plaque columns: %+v", args)
	}
	// Another Noticeboard loc falls through.
	if state.batch2cReadPlaque(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: 999,
	}) {
		t.Fatal("claimed a non-plaque noticeboard")
	}
	if !batch2cClosePlaque(&plugins.InterfaceActionClickEvent{Player: player}) ||
		sess.removed != 1 {
		t.Fatal("close button did not remove the interface")
	}
	// Unresolved definitions fail closed.
	empty := newBatch2cState()
	if empty.batch2cReadPlaque(&plugins.ObjectInteractionEvent{
		Player: player, ObjectID: 111,
	}) {
		t.Fatal("claimed with unresolved definitions")
	}
}

// --- CrystalSaw ---

func TestBatch2cCrystalSaw(t *testing.T) {
	state := newBatch2cState()
	diaryDone := false
	state.emit = func(name string, payload any) {
		if name == "diary:is-complete" {
			if req, ok := payload.(*batch2cDiaryCompleteRequest); ok {
				if req.Diary != "western" || req.Tier != "medium" {
					t.Errorf("diary query %+v", req)
				}
				req.Complete = diaryDone
			}
		}
	}
	player, sess := batch2cPlayer()
	batch2cGive(player, 3, batch2cCrystalSawID, 1)
	if !state.batch2cSawCheck(&plugins.PluginItemActionEvent{
		Player: player, ItemID: batch2cCrystalSawID,
	}) || !sess.has("Your saw has 28 charges left.") {
		t.Fatalf("check: %v", sess.messages)
	}
	if state.batch2cSawCheck(&plugins.PluginItemActionEvent{
		Player: player, ItemID: 995,
	}) {
		t.Fatal("claimed another item's Check")
	}
	// Boost: +3, never lowering a bigger boost.
	boost := &ConstructionLevelBoostEvent{Player: player}
	state.batch2cSawLevelBoost(boost)
	if boost.Boost != 3 {
		t.Fatalf("boost = %d, want 3", boost.Boost)
	}
	bigger := map[string]any{"player": player, "boost": 5}
	state.batch2cSawLevelBoost(bigger)
	if bigger["boost"] != 5 {
		t.Fatalf("boost lowered: %v", bigger["boost"])
	}
	// Spending charges; diary completion raises the cap.
	player.SetAttribute(batch2cSawChargesAttr, 27)
	state.batch2cSawBoostUsed(map[string]any{"player": player})
	if player.Inventory().Contains(batch2cCrystalSawID) ||
		!player.Inventory().Contains(batch2cCrystalSeedID) ||
		player.Inventory().ItemAt(3).ID() != batch2cCrystalSeedID {
		t.Fatal("saw did not revert to seed in its slot on the last charge")
	}
	if !sess.has("reverts to a seed") {
		t.Fatalf("no revert message: %v", sess.messages)
	}
	// A fresh saw (made) starts full; diary doubles charges.
	batch2cGive(player, 3, batch2cCrystalSawID, 1)
	player.SetAttribute(batch2cSawChargesAttr, 10)
	batch2cSawMade(map[string]any{"player": player})
	if state.batch2cSawChargesLeft(player) != 28 {
		t.Fatalf("charges after made = %d, want 28", state.batch2cSawChargesLeft(player))
	}
	diaryDone = true
	if state.batch2cSawChargesLeft(player) != 56 {
		t.Fatalf("diary charges = %d, want 56", state.batch2cSawChargesLeft(player))
	}
	// No saw carried: no boost, no spend.
	player.Inventory().SetItem(3, game.NewItem(-1, 0))
	boost = &ConstructionLevelBoostEvent{Player: player}
	state.batch2cSawLevelBoost(boost)
	if boost.Boost != 0 {
		t.Fatal("boosted without the saw")
	}
}

// --- CandleSeller ---

func TestBatch2cCandleSeller(t *testing.T) {
	state := newBatch2cState()
	state.candleVarbit = 284
	var leagueID string
	state.emit = func(name string, payload any) {
		if name == "league:complete-task" {
			leagueID, _ = payload.(map[string]any)["id"].(string)
		}
	}
	player, sess := batch2cPlayer()
	condition := func(text string) *bool {
		return batch2cCandleCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: player, NpcID: batch2cCandleSellerID,
			},
			Text: text,
		})
	}
	if got := condition(batch2cCandleNoCoinsText); got == nil || !*got {
		t.Fatal("no-coins condition with empty purse")
	}
	if got := condition("unrelated"); got != nil {
		t.Fatal("answered an unrelated condition")
	}
	batch2cGive(player, 0, batch2cCoinsID, 1500)
	if got := condition(batch2cCandleHasCoinsText); got == nil || !*got {
		t.Fatal("has-coins condition with 1500")
	}
	state.batch2cSellCandle(&game.NpcDialogueConditionEvent{
		Player: player, NPCID: batch2cCandleSellerID, Text: batch2cCandleHasCoinsText,
	})
	if player.Inventory().GetAmount(batch2cCoinsID) != 500 ||
		player.Inventory().GetAmount(batch2cLitCandleID) != 1 ||
		leagueID != "buy-a-candle-in-lumbridge" {
		t.Fatalf("sale: coins=%d candles=%d league=%q",
			player.Inventory().GetAmount(batch2cCoinsID),
			player.Inventory().GetAmount(batch2cLitCandleID), leagueID)
	}
	// Conversation menu sets the attribute + varbit once,
	// and the learnt variant then plays.
	if batch2cCandleVariant(&plugins.NpcDialogueContext{
		Player: player, NpcID: batch2cCandleSellerID,
	}) != nil {
		t.Fatal("learnt variant before the conversation")
	}
	state.batch2cCandleMenu(&game.NpcDialogueMenuEvent{
		Player: player, NPCID: batch2cCandleSellerID,
		Options: []definition.DialogueOptionStep{{Text: "No way."}},
	})
	if player.GetAttribute(batch2cCandleConvAttr) != true || sess.varbits[284] != 1 {
		t.Fatalf("conversation: attr=%v varbit=%d",
			player.GetAttribute(batch2cCandleConvAttr), sess.varbits[284])
	}
	choice := batch2cCandleVariant(&plugins.NpcDialogueContext{
		Player: player, NpcID: batch2cCandleSellerID,
	})
	if choice == nil || choice.Variant != batch2cCandleLearntVar {
		t.Fatalf("variant %+v", choice)
	}
	state.batch2cSendCandleConversation(player)
	if sess.varbits[284] != 1 {
		t.Fatal("login sync dropped the varbit")
	}
}

func TestBatch2cCandleFullBackpack(t *testing.T) {
	state := newBatch2cState()
	player, _ := batch2cPlayer()
	for slot := 0; slot < 28; slot++ {
		batch2cGive(player, slot, 1000+slot, 1)
	}
	batch2cGive(player, 0, batch2cCoinsID, 1001)
	state.batch2cSellCandle(&game.NpcDialogueConditionEvent{
		Player: player, NPCID: batch2cCandleSellerID, Text: batch2cCandleHasCoinsText,
	})
	if player.Inventory().GetAmount(batch2cCoinsID) != 1001 ||
		player.Inventory().Contains(batch2cLitCandleID) {
		t.Fatal("charged despite a full backpack")
	}
	// Spending the whole stack frees its slot.
	batch2cGive(player, 0, batch2cCoinsID, 1000)
	state.batch2cSellCandle(&game.NpcDialogueConditionEvent{
		Player: player, NPCID: batch2cCandleSellerID, Text: batch2cCandleHasCoinsText,
	})
	if player.Inventory().GetAmount(batch2cCoinsID) != 0 ||
		!player.Inventory().Contains(batch2cLitCandleID) {
		t.Fatal("whole-stack sale failed in a full backpack")
	}
}

// --- Alpaca ---

func TestBatch2cAlpacaShear(t *testing.T) {
	state := newBatch2cState()
	state.alpacaSheared = map[int]int{5001: 5002}
	state.shearSeq = 999
	state.busyVarbit = 77
	var emitted string
	state.emit = func(name string, _ any) { emitted = name }
	type scheduledCall struct {
		delay int
		fn    func()
	}
	var calls []scheduledCall
	state.scheduleDelay = func(d int, fn func()) {
		calls = append(calls, scheduledCall{d, fn})
	}
	player, sess := batch2cPlayer()
	alpaca := game.NewNPC(5001, game.Location{X: 3201, Y: 3200})
	alpaca.SetRegistered(true)
	alpaca.GetCombat()
	event := &plugins.NpcInteractionEvent{Player: player, NPC: alpaca}

	// No shears.
	if !state.batch2cShearAlpaca(event) || !sess.has(batch2cNoShearsMessage) {
		t.Fatalf("no-shears: %v", sess.messages)
	}
	batch2cGive(player, 0, batch2cShearsID, 1)
	if !state.batch2cShearAlpaca(event) {
		t.Fatal("shear not claimed")
	}
	if sess.varbits[77] != 1 || len(calls) != 1 || calls[0].delay != batch2cShearTicks {
		t.Fatalf("busy=%d calls=%+v", sess.varbits[77], calls)
	}
	if len(sess.sounds) != 1 || sess.sounds[0] != batch2cShearSound {
		t.Fatalf("sounds %v", sess.sounds)
	}
	// A second shear while busy is claimed but does nothing.
	if !state.batch2cShearAlpaca(event) || len(calls) != 1 {
		t.Fatal("double shear scheduled")
	}
	calls[0].fn()
	if sess.varbits[77] != 0 || !sess.has(batch2cShearedMessage) ||
		player.Inventory().GetAmount(batch2cWoolID) != 1 ||
		emitted != "alpaca:sheared" {
		t.Fatalf("sheared: busy=%d msgs=%v wool=%d emit=%q",
			sess.varbits[77], sess.messages,
			player.Inventory().GetAmount(batch2cWoolID), emitted)
	}
	if len(calls) != 2 || calls[1].delay != batch2cRegrowTicks {
		t.Fatalf("regrow calls %+v", calls)
	}
	// Still shorn until regrowth; then shearable again.
	if !state.batch2cShearAlpaca(event) || len(calls) != 2 {
		t.Fatal("sheared before regrowth")
	}
	calls[1].fn()
	if !state.batch2cShearAlpaca(event) || len(calls) != 3 {
		t.Fatal("not shearable after regrowth")
	}
	// Unknown alpaca form falls through.
	other := game.NewNPC(9999, game.Location{X: 3201, Y: 3200})
	if state.batch2cShearAlpaca(&plugins.NpcInteractionEvent{
		Player: player, NPC: other,
	}) {
		t.Fatal("claimed an unknown NPC")
	}
}

func TestBatch2cAlpacaNoRoom(t *testing.T) {
	state := newBatch2cState()
	state.alpacaSheared = map[int]int{5001: 5002}
	player, sess := batch2cPlayer()
	for slot := 0; slot < 28; slot++ {
		batch2cGive(player, slot, 1000+slot, 1)
	}
	batch2cGive(player, 0, batch2cShearsID, 1)
	alpaca := game.NewNPC(5001, game.Location{X: 3201, Y: 3200})
	alpaca.SetRegistered(true)
	if !state.batch2cShearAlpaca(&plugins.NpcInteractionEvent{
		Player: player, NPC: alpaca,
	}) || !sess.has(batch2cNoRoomMessage) {
		t.Fatalf("no-room: %v", sess.messages)
	}
}
