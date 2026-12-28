package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- harness (batch3c-prefixed) ---

type batch3cSession struct {
	game.SessionPort
	messages []string
	varbits  map[int]int
	scripts  []int
	subs     [][3]int
	closed   []int
	flags    []batch3cFlagEvent
	sounds   []int
}

func (f *batch3cSession) IsOpen() bool      { return true }
func (f *batch3cSession) SendPacket([]byte) {}
func (f *batch3cSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch3cSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch3cSession) SendVarbit(id, v int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = v
}
func (f *batch3cSession) GetVarbit(id int) int { return f.varbits[id] }
func (f *batch3cSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *batch3cSession) SendInterfaceScriptWithArgs(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *batch3cSession) SendSubInterface(target, group, typ int) {
	f.subs = append(f.subs, [3]int{target, group, typ})
}
func (f *batch3cSession) CloseSubInterface(target int) {
	f.closed = append(f.closed, target)
}
func (f *batch3cSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, batch3cFlagEvent{uid, from, to, flags})
}
func (f *batch3cSession) SendSoundEffect(id, _, _, _ int) {
	f.sounds = append(f.sounds, id)
}
func (f *batch3cSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *batch3cSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch3cFakeDefs struct{}

func (batch3cFakeDefs) IsStackable(int) bool      { return false }
func (batch3cFakeDefs) IsNoted(int) bool          { return false }
func (batch3cFakeDefs) WeightGrams(int) int       { return 0 }
func (batch3cFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch3cFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch3cFakeDefs) Requirements(int) []int    { return nil }
func (batch3cFakeDefs) CombatRequirement(int) int { return 0 }
func (batch3cFakeDefs) IsTradeable(int) bool      { return true }
func (batch3cFakeDefs) IsSellable(int) bool       { return true }
func (batch3cFakeDefs) IsDropable(int) bool       { return true }
func (batch3cFakeDefs) UnNote(id int) int         { return id }
func (batch3cFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch3cFakeDefs) ItemName(int) string       { return "" }
func (batch3cFakeDefs) IsMembersItem(int) bool    { return false }

func batch3cPlayer() (*game.Player, *batch3cSession) {
	p := game.NewPlayer("batch3c", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.GetCombat() // bind combatant identity for AsPlayer
	p.SetItemDefinitions(batch3cFakeDefs{})
	sess := &batch3cSession{}
	p.Session = sess
	return p, sess
}

func batch3cGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func TestBatch3cPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{MonkeySpeakPlugin, "MonkeySpeak", false},
		{AliLeafletDropperPlugin, "AliLeafletDropper", false},
		{PopoutPanelPlugin, "PopoutPanel", false},
		{BankTutorialPlugin, "BankTutorial", false},
		{CatableponPlugin, "Catablepon", false},
		{PeterPlugin, "Peter", true},
		{DrakesPlugin, "Drakes", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want name %s members %v", c.plugin, c.name, c.members)
		}
	}
}

// --- MonkeySpeak ---

func TestBatch3cMonkeySpeakVariant(t *testing.T) {
	state := newBatch3cState()
	questDone := false
	state.emit = func(name string, payload any) {
		if name != "quest:is-complete" {
			t.Errorf("emit %s", name)
			return
		}
		req := payload.(*game.QuestStateRequest)
		if req.Key != "monkey_madness_ii" {
			t.Errorf("quest key %q", req.Key)
		}
		req.Answered, req.Complete = true, questDone
	}
	player, _ := batch3cPlayer()
	ctx := &plugins.NpcDialogueContext{
		Player: player,
		Pages: []plugins.NpcDialoguePage{{
			Page: "Monkey (monster)",
			Variants: []string{
				"standard-dialogue-without-an-m-speak-amulet",
				"standard-dialogue-with-an-m-speak-amulet",
				"other-with-an-m-speak-amulet",
			},
		}},
	}
	choice := state.batch3cMonkeyVariant(ctx)
	if choice == nil || !choice.HasPage ||
		choice.Variant != "standard-dialogue-without-an-m-speak-amulet" {
		t.Fatalf("bare choice %+v", choice)
	}
	player.Equipment().Set(game.AmuletSlot, game.NewItem(batch3cMspeakAmuletID, 1))
	if choice = state.batch3cMonkeyVariant(ctx); choice == nil ||
		choice.Variant != "standard-dialogue-with-an-m-speak-amulet" {
		t.Fatalf("amulet choice %+v", choice)
	}
	player.Equipment().Set(game.AmuletSlot, game.NewItem(1731, 1))
	questDone = true
	if choice = state.batch3cMonkeyVariant(ctx); choice == nil ||
		choice.Variant != "standard-dialogue-with-an-m-speak-amulet" {
		t.Fatalf("quest choice %+v", choice)
	}
	// Whilst-wearing wording, and a page with only one side.
	ctx.Pages[0].Variants = []string{
		"standard-without-wearing-a-m-speak-amulet",
		"standard-whilst-wearing-a-m-speak-amulet",
	}
	if choice = state.batch3cMonkeyVariant(ctx); choice == nil ||
		choice.Variant != "standard-whilst-wearing-a-m-speak-amulet" {
		t.Fatalf("whilst choice %+v", choice)
	}
	ctx.Pages[0].Variants = []string{"standard-dialogue"}
	if choice = state.batch3cMonkeyVariant(ctx); choice != nil {
		t.Fatalf("one-sided page answered %+v", choice)
	}
}

func TestBatch3cMonkeySpeakConditionsAndState(t *testing.T) {
	player, _ := batch3cPlayer()
	cond := func(page, text string) *bool {
		return batch3cMonkeyCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: player,
				Pages:  []plugins.NpcDialoguePage{{Page: page}},
			},
			Text: text,
		})
	}
	if got := cond(batch3cCarpetPage, "If the player doesn't have a banana in their inventory:"); got == nil || !*got {
		t.Fatalf("no banana: %v", got)
	}
	batch3cGive(player, 0, batch3cBananaID, 1)
	if got := cond(batch3cCarpetPage, "If the player has a banana in their inventory:"); got == nil || !*got {
		t.Fatalf("has banana: %v", got)
	}
	if got := cond("Monkey", "If the player has a banana in their inventory:"); got != nil {
		t.Fatalf("other page answered %v", *got)
	}
	// Blue monkey: neither, then taunted by the line.
	if got := cond(batch3cBlueMonkeyPage, "If the player has not taunted or cautioned the monkey:"); got == nil || !*got {
		t.Fatalf("neither: %v", got)
	}
	batch3cTrackBlueMonkey(&game.NpcDialogueLineEvent{
		Player: player,
		Text:   "Hey monkey, your mother was an inedible seaweed sandwich!",
		Pages:  []game.TranscriptPageRef{{Page: batch3cBlueMonkeyPage}},
	})
	if got := cond(batch3cBlueMonkeyPage, "If the player has taunted the monkey:"); got == nil || !*got {
		t.Fatalf("taunted: %v", got)
	}
	if got := cond(batch3cBlueMonkeyPage, "If the player has not cautioned the monkey:"); got == nil || !*got {
		t.Fatalf("not cautioned: %v", got)
	}
	batch3cTrackBlueMonkey(&game.NpcDialogueLineEvent{
		Player: player,
		Text:   "I'm sorry for insulting you. Is there anything I can do to make it up to you?",
		Pages:  []game.TranscriptPageRef{{Page: batch3cBlueMonkeyPage}},
	})
	if got := cond(batch3cBlueMonkeyPage, "If the player has not taunted the monkey:"); got == nil || !*got {
		t.Fatalf("calmed: %v", got)
	}
	// The hand-over step takes the banana and claims.
	action := &game.NpcDialogueActionEvent{
		Player: player, StepID: batch3cGiveBananaStep,
		Pages: []game.TranscriptPageRef{{Page: batch3cCarpetPage}},
	}
	batch3cGiveBanana(action)
	if !action.Handled || player.Inventory().Contains(batch3cBananaID) {
		t.Fatalf("give banana: handled=%v held=%v", action.Handled,
			player.Inventory().Contains(batch3cBananaID))
	}
	other := &game.NpcDialogueActionEvent{Player: player, StepID: "nope"}
	batch3cGiveBanana(other)
	if other.Handled {
		t.Fatal("claimed another action step")
	}
}

// --- AliLeafletDropper ---

func TestBatch3cAliLeafletDropper(t *testing.T) {
	player, _ := batch3cPlayer()
	cond := func(text string) *bool {
		return batch3cFlyerCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: player, NpcID: batch3cAliID,
				Pages: []plugins.NpcDialoguePage{{Page: batch3cAliPage}},
			},
			Text: text,
		})
	}
	if got := cond(batch3cFlyerGiveCond); got == nil || !*got {
		t.Fatalf("give cond: %v", got)
	}
	// Receive hands one over.
	action := &game.NpcDialogueActionEvent{
		Player: player, NPCID: batch3cAliID, Action: "receive",
		StepID: batch3cReceiveStep,
		Pages:  []game.TranscriptPageRef{{Page: batch3cAliPage}},
	}
	batch3cReceiveFlyer(action)
	if !action.Handled || !batch3cHasFlyer(player) {
		t.Fatalf("receive: handled=%v held=%v", action.Handled, batch3cHasFlyer(player))
	}
	if got := cond(batch3cFlyerHasCond); got == nil || !*got {
		t.Fatalf("has cond: %v", got)
	}
	if got := cond(batch3cFlyerGiveCond); got == nil || *got {
		t.Fatalf("give cond while held: %v", got)
	}
	// A second receive plays the has-line instead.
	action2 := &game.NpcDialogueActionEvent{
		Player: player, NPCID: batch3cAliID, Action: "receive",
		StepID: batch3cReceiveStep,
		Pages:  []game.TranscriptPageRef{{Page: batch3cAliPage}},
	}
	batch3cReceiveFlyer(action2)
	if len(action2.Steps) != 2 || action2.Steps[0].NPCText != batch3cFlyerHasLine ||
		action2.Steps[1].Type != "end" {
		t.Fatalf("second receive steps %+v", action2.Steps)
	}
	// Take-flyer while held gives no second flyer; after
	// dropping it, Take-flyer hands one over with dialogue.
	ali := game.NewNPC(batch3cAliID, game.Location{X: 3201, Y: 3200})
	if !batch3cTakeFlyer(&plugins.NpcInteractionEvent{Player: player, NPC: ali}) {
		t.Fatal("take-flyer not claimed")
	}
	if player.Inventory().GetAmount(batch3cFlyerID) != 1 {
		t.Fatal("second flyer handed over")
	}
	player.Inventory().DeleteNumber(batch3cFlyerID, 1)
	if !batch3cTakeFlyer(&plugins.NpcInteractionEvent{Player: player, NPC: ali}) ||
		!batch3cHasFlyer(player) || !player.GetDialogueManager().IsActive() {
		t.Fatal("take-flyer did not hand over / start dialogue")
	}
	// Read claims only the flyer.
	if !batch3cReadFlyer(&plugins.PluginItemActionEvent{Player: player, ItemID: batch3cFlyerID}) {
		t.Fatal("read not claimed")
	}
	if batch3cReadFlyer(&plugins.PluginItemActionEvent{Player: player, ItemID: 995}) {
		t.Fatal("read claimed coins")
	}
	// Full backpack condition.
	full, _ := batch3cPlayer()
	for slot := 0; slot < 28; slot++ {
		batch3cGive(full, slot, 995+slot, 1)
	}
	got := batch3cFlyerCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: full, NpcID: batch3cAliID,
			Pages: []plugins.NpcDialoguePage{{Page: batch3cAliPage}},
		},
		Text: batch3cFlyerFullCond,
	})
	if got == nil || !*got {
		t.Fatalf("full cond: %v", got)
	}
}

// --- PopoutPanel ---

func batch3cPopoutState() *batch3cState {
	state := newBatch3cState()
	state.popoutGroup = 728
	state.popoutButtons = (728 << 16) | 10
	state.popoutOsm = (728 << 16) | 20
	state.popoutContainer = (728 << 16) | 30
	state.popoutVarbit = 12345
	state.popoutPanels = [3]int{900, 901, 902}
	state.popoutFlags[0] = []batch3cFlagEvent{{(900 << 16) | 1, 0, 24, 1 << 6}}
	state.popoutFlags[1] = []batch3cFlagEvent{
		{(901 << 16) | 1, 0, 0, 1 << 1},
		{(901 << 16) | 2, 9, 9, 1 << 21},
	}
	return state
}

func TestBatch3cPopoutPanel(t *testing.T) {
	state := batch3cPopoutState()
	player, sess := batch3cPlayer()
	click := func(button, slot int) *plugins.InterfaceActionClickEvent {
		e := &plugins.InterfaceActionClickEvent{
			Player: player, ButtonID: button,
			GroupID: 728, HasGroupID: true, Slot: slot, HasSlot: true,
		}
		state.batch3cPopoutClick(e)
		return e
	}
	// Open XP tracker (desktop slot 0).
	if e := click(state.popoutButtons, 0); !e.Handled {
		t.Fatal("xp click not handled")
	}
	if sess.varbits[state.popoutVarbit] != 1 || len(sess.subs) != 1 ||
		sess.subs[0] != [3]int{state.popoutContainer, 900, 1} ||
		len(sess.flags) != 1 || sess.flags[0].flags != 1<<6 ||
		len(sess.scripts) != 1 || sess.scripts[0] != batch3cPopoutSetupScript {
		t.Fatalf("xp open: varbits=%v subs=%v flags=%v scripts=%v",
			sess.varbits, sess.subs, sess.flags, sess.scripts)
	}
	// Same button closes it.
	click(state.popoutButtons, 0)
	if sess.varbits[state.popoutVarbit] != 0 || len(sess.closed) != 1 ||
		sess.closed[0] != state.popoutContainer {
		t.Fatalf("xp close: varbits=%v closed=%v", sess.varbits, sess.closed)
	}
	// Mobile loot tools: even child 2 is panel 1.
	click(state.popoutOsm, 2)
	if sess.varbits[state.popoutVarbit] != 2 || len(sess.flags) != 3 {
		t.Fatalf("loot open: varbits=%v flags=%v", sess.varbits, sess.flags)
	}
	// Odd mobile child (the icon) and out-of-range slots
	// fall through; another group too.
	for _, e := range []*plugins.InterfaceActionClickEvent{
		click(state.popoutOsm, 3),
		click(state.popoutButtons, 3),
	} {
		if e.Handled {
			t.Fatal("claimed a non-button click")
		}
	}
	other := &plugins.InterfaceActionClickEvent{
		Player: player, ButtonID: state.popoutButtons,
		GroupID: 999, HasGroupID: true, Slot: 0, HasSlot: true,
	}
	state.batch3cPopoutClick(other)
	if other.Handled {
		t.Fatal("claimed another group's click")
	}
	// Unresolved definitions fail closed.
	empty := newBatch3cState()
	e := &plugins.InterfaceActionClickEvent{
		Player: player, ButtonID: state.popoutButtons,
		GroupID: 728, HasGroupID: true, Slot: 0, HasSlot: true,
	}
	empty.batch3cPopoutClick(e)
	if e.Handled {
		t.Fatal("claimed with unresolved definitions")
	}
}

// --- BankTutorial ---

func batch3cBankState() *batch3cState {
	state := newBatch3cState()
	state.bankButton = (12 << 16) | 40
	state.bankHost = (12 << 16) | 41
	state.bankNoclick = (15 << 16) | 42
	return state
}

func batch3cOpenBank(player *game.Player) {
	player.SetStatus(game.PlayerStatusBanking)
	player.SetInterfaceId(game.BankMainInterfaceID)
}

func TestBatch3cBankTutorial(t *testing.T) {
	state := batch3cBankState()
	var shown *interfaces.HighlightRequest
	state.emit = func(name string, payload any) {
		if name == "screen-highlight:show" {
			shown, _ = payload.(*interfaces.HighlightRequest)
		}
	}
	player, sess := batch3cPlayer()
	game.BankSetInsertMode(player, true)
	// Bank closed: the click falls through, mode untouched.
	e := &plugins.WidgetActionEvent{
		Player: player,
		Packet: protocol.WidgetAction{WidgetID: int32(state.bankButton)},
	}
	state.batch3cStartBankTutorial(e)
	if e.Handled || !game.BankInsertMode(player) {
		t.Fatal("started with the bank closed")
	}
	batch3cOpenBank(player)
	state.batch3cStartBankTutorial(e)
	if !e.Handled || game.BankInsertMode(player) ||
		sess.varbits[batch3cInsertModeVarbit] != 0 {
		t.Fatalf("start: handled=%v insert=%v varbits=%v",
			e.Handled, game.BankInsertMode(player), sess.varbits)
	}
	if shown == nil || shown.Key != batch3cBankTutorialKey ||
		shown.Host != state.bankHost || shown.Colour != -1 ||
		len(shown.Steps) != 16 || !shown.Steps[15].Final ||
		shown.Steps[0].FocusScript != 3409 || shown.Steps[0].TextScript != 3413 {
		t.Fatalf("highlight request %+v", shown)
	}
	// Reopen sequence + noclick script went out.
	if len(sess.closed) != 2 || sess.closed[0] != batch3cBankMainTarget ||
		sess.closed[1] != batch3cBankSideTarget {
		t.Fatalf("closed %v", sess.closed)
	}
	foundNoclick := false
	for _, script := range sess.scripts {
		if script == batch3cNoclickScript {
			foundNoclick = true
		}
	}
	if !foundNoclick {
		t.Fatalf("scripts %v, want noclick %d", sess.scripts, batch3cNoclickScript)
	}
	// Finish puts insert mode back.
	state.batch3cBankTutorialEnded(map[string]any{
		"player": player, "key": batch3cBankTutorialKey,
	})
	if !game.BankInsertMode(player) {
		t.Fatal("insert mode not restored on finish")
	}
	// Start again (swap player this time), then the bank
	// closing mid-walkthrough restores without reopening.
	game.BankSetInsertMode(player, true)
	e2 := &plugins.WidgetActionEvent{
		Player: player,
		Packet: protocol.WidgetAction{WidgetID: int32(state.bankButton)},
	}
	state.batch3cStartBankTutorial(e2)
	if game.BankInsertMode(player) {
		t.Fatal("restart did not switch to swap")
	}
	closedBefore := len(sess.closed)
	state.batch3cBankClosed(game.InterfaceClosedEvent{
		Player: player, InterfaceID: game.BankMainInterfaceID,
	})
	if !game.BankInsertMode(player) || len(sess.closed) != closedBefore {
		t.Fatal("bank close did not just restore the mode")
	}
	// Logout and shutdown restore too.
	state.savedInsertMode[player] = true
	game.BankSetInsertMode(player, false)
	state.batch3cRestoreInsertMode(player)
	if !game.BankInsertMode(player) {
		t.Fatal("logout restore failed")
	}
	// Unresolved definitions fail closed.
	empty := newBatch3cState()
	e3 := &plugins.WidgetActionEvent{
		Player: player,
		Packet: protocol.WidgetAction{WidgetID: int32(state.bankButton)},
	}
	empty.batch3cStartBankTutorial(e3)
	if e3.Handled {
		t.Fatal("claimed with unresolved definitions")
	}
}

// --- Catablepon ---

func TestBatch3cCatablepon(t *testing.T) {
	if batch3cDrainLimit(99) != 10 || batch3cDrainLimit(40) != 6 {
		t.Fatalf("drain limits %d %d", batch3cDrainLimit(99), batch3cDrainLimit(40))
	}
	for current, want := range map[int]int{90: 5, 104: 6, 40: 3, 37: 2, 3: 1} {
		if got := batch3cGlareDrain(current); got != want {
			t.Fatalf("glare drain %d = %d, want %d", current, got, want)
		}
	}
	player, sess := batch3cPlayer()
	player.Skills().SetLevel(game.SkillStrength, 40)
	player.Skills().SetCurrentLevel(game.SkillStrength, 40, false)
	if !batch3cGlares(&player.Mobile) {
		t.Fatal("full-strength player not glared at")
	}
	// At the limit (drained 6 of 40) the glare stops.
	player.Skills().SetCurrentLevel(game.SkillStrength, 34, false)
	if batch3cGlares(&player.Mobile) {
		t.Fatal("player at the drain limit still glared at")
	}
	player.Skills().SetCurrentLevel(game.SkillStrength, 40, false)

	catablepon := game.NewNPC(2474, game.Location{X: 3201, Y: 3200})
	catablepon.GetCombat().SetTarget(&player.Mobile)
	method := batch3cCatableponMethod(catablepon)
	glare, ok := method.(*batch3cGlareMethod)
	if !ok || glare.Type() != game.CombatTypeMagic ||
		glare.AttackDistance(&catablepon.Mobile) != 10 {
		t.Fatalf("provider method %T", method)
	}
	glare.Start(&catablepon.Mobile, &player.Mobile)
	if catablepon.GetCombat().CastSpell() == nil ||
		catablepon.GetCombat().CastSpell().SpellID() != batch3cWeakenSpellID {
		t.Fatal("glare spell not set as cast spell")
	}
	hits := glare.Hits(&catablepon.Mobile, &player.Mobile)
	if len(hits) != 1 || hits[0].Delay() != 0 || hits[0].Spell() == nil {
		t.Fatalf("glare hits %+v", hits)
	}
	glare.Finished(&catablepon.Mobile, &player.Mobile)
	if catablepon.GetCombat().CastSpell() != nil ||
		catablepon.GetCombat().PreviousCast() == nil {
		t.Fatal("finished did not move the glare to previous cast")
	}
	// A landed glare drains stacking and says so; a splash
	// drains nothing.
	spell := &batch3cGlareSpell{}
	spell.FinishCast(&catablepon.Mobile, &player.Mobile, true, 0)
	if got := player.Skills().CurrentLevel(game.SkillStrength); got != 37 {
		t.Fatalf("strength after glare %d, want 37", got)
	}
	if !sess.has(batch3cWeakenedLine) {
		t.Fatalf("messages %v, want %q", sess.messages, batch3cWeakenedLine)
	}
	spell.FinishCast(&catablepon.Mobile, &player.Mobile, true, 0)
	if got := player.Skills().CurrentLevel(game.SkillStrength); got != 35 {
		t.Fatalf("strength after second glare %d, want 35", got)
	}
	spell.FinishCast(&catablepon.Mobile, &player.Mobile, false, 0)
	if got := player.Skills().CurrentLevel(game.SkillStrength); got != 35 {
		t.Fatalf("splash drained to %d", got)
	}
	// Past the limit the provider answers nil (own method).
	player.Skills().SetCurrentLevel(game.SkillStrength, 34, false)
	if batch3cCatableponMethod(catablepon) != nil {
		t.Fatal("provider answered past the drain limit")
	}
	// A non-player target is never glared at.
	other := game.NewNPC(9999, game.Location{X: 3202, Y: 3200})
	catablepon.GetCombat().SetTarget(&other.Mobile)
	if batch3cCatableponMethod(catablepon) != nil {
		t.Fatal("provider answered for an NPC target")
	}
}

// --- Peter ---

func TestBatch3cPeter(t *testing.T) {
	state := newBatch3cState()
	state.fossilRareVar, state.fossilNormalVar = 1111, 2222
	player, sess := batch3cPlayer()
	cond := func(step string) *bool {
		return batch3cPeterCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: player, NpcID: batch3cPeterID,
			},
			StepID: step, HasStepID: true,
		})
	}
	if got := cond("h7oPQC"); got == nil || !*got {
		t.Fatalf("rare unblocked cond: %v", got)
	}
	if got := cond("PxbFTf"); got == nil || *got {
		t.Fatalf("rare blocked cond: %v", got)
	}
	if got := cond("unknown"); got != nil {
		t.Fatalf("unknown step answered %v", *got)
	}
	// The confirming line flips the flag when reached.
	line := &game.NpcDialogueLineEvent{
		Player: player, NPCID: batch3cPeterID,
		Step: definition.DialogueStep{
			NPCText: "So be it, I'll spread the word, rare fossils won't drop for you anymore. Come back to me if you change your mind.",
			HasNPC:  true,
		},
	}
	state.batch3cPeterConfirmLine(line)
	if line.Before == nil || batch3cFossilBlocked(player, true) {
		t.Fatal("confirm line flipped before it was reached")
	}
	line.Before()
	if !batch3cFossilBlocked(player, true) || sess.varbits[1111] != 1 {
		t.Fatalf("rare blocked=%v varbits=%v", batch3cFossilBlocked(player, true), sess.varbits)
	}
	if got := cond("PxbFTf"); got == nil || !*got {
		t.Fatalf("rare blocked cond after: %v", got)
	}
	// Fossil-drop query: rare blocked, normal not, and an
	// already-blocked drop stays blocked.
	rare := &FossilDropEvent{Player: player, ItemID: batch3cRareFossilID}
	batch3cFossilDrop(rare)
	if !rare.Blocked {
		t.Fatal("rare fossil not blocked")
	}
	for _, id := range []int{batch3cSmallFossilID, batch3cMediumFossilID, batch3cLargeFossilID} {
		drop := &FossilDropEvent{Player: player, ItemID: id}
		batch3cFossilDrop(drop)
		if drop.Blocked {
			t.Fatalf("normal fossil %d blocked by the rare toggle", id)
		}
	}
	m := map[string]any{"player": player, "itemId": batch3cRareFossilID, "blocked": false}
	batch3cFossilDrop(m)
	if m["blocked"] != true {
		t.Fatalf("map fossil drop %v", m)
	}
	// Toggle Fossils emits the exact-variant start request.
	var request *game.StartNamedRequest
	state.emit = func(name string, payload any) {
		if name == "npc-dialogue:start" {
			request, _ = payload.(*game.StartNamedRequest)
			request.Handled = true
		}
	}
	peter := game.NewNPC(batch3cPeterID, game.Location{X: 3201, Y: 3200})
	if !state.batch3cToggleFossils(&plugins.NpcInteractionEvent{
		Player: player, NPC: peter, NpcID: batch3cPeterID,
	}) {
		t.Fatal("toggle not handled")
	}
	if request == nil || request.Variant != batch3cPeterToggleVar ||
		request.VariantPage != batch3cPeterPage || !request.Exact ||
		request.NPCID != batch3cPeterID {
		t.Fatalf("toggle request %+v", request)
	}
	// Login sync sends both varbits.
	state.batch3cSendFossilFlag(player, true)
	state.batch3cSendFossilFlag(player, false)
	if sess.varbits[1111] != 1 || sess.varbits[2222] != 0 {
		t.Fatalf("login varbits %v", sess.varbits)
	}
}

// --- Drakes ---

func TestBatch3cDrakes(t *testing.T) {
	drake := game.NewNPC(batch3cDrakeID, game.Location{X: 1308, Y: 10235})
	player, _ := batch3cPlayer()
	player.SetLocation(game.Location{X: 1312, Y: 10231})
	if batch3cDrakeAdjacent(&drake.Mobile, &player.Mobile) {
		t.Fatal("distant player counted adjacent")
	}
	// Diagonal counts.
	player.SetLocation(game.Location{X: 1309, Y: 10236})
	if !batch3cDrakeAdjacent(&drake.Mobile, &player.Mobile) {
		t.Fatal("diagonal player not adjacent")
	}
	player.SetLocation(game.Location{X: 1309, Y: 10236, Z: 1})
	if batch3cDrakeAdjacent(&drake.Mobile, &player.Mobile) {
		t.Fatal("other-floor player counted adjacent")
	}
	player.SetLocation(game.Location{X: 1310, Y: 10235})
	if batch3cDrakeAdjacent(&drake.Mobile, &player.Mobile) {
		t.Fatal("two tiles away counted adjacent")
	}
	// Launch tile one step toward the target; landing cycle
	// 57 + 3 a tile (captured: 63 at 2, 75 at 6, 78 at 7).
	player.SetLocation(game.Location{X: 1311, Y: 10232})
	if got := batch3cDrakeLaunchTile(&drake.Mobile, &player.Mobile); got.X != 1309 || got.Y != 10234 {
		t.Fatalf("launch tile %+v", got)
	}
	for tiles, want := range map[int]int{2: 63, 6: 75, 7: 78} {
		from := game.Location{X: 0, Y: 0}
		to := game.Location{X: tiles, Y: 0}
		if got := batch3cDrakeLandingCycle(from, to); got != want {
			t.Fatalf("landing at %d tiles = %d, want %d", tiles, got, want)
		}
	}
	// Beside the player: the coin picks swing or shot.
	state := newBatch3cState()
	player.SetLocation(game.Location{X: 1309, Y: 10235})
	state.randFloat = func() float64 { return 0.25 }
	method := &batch3cDrakeMethod{state: state}
	method.Start(&drake.Mobile, &player.Mobile)
	if !method.melee || method.Type() != game.CombatTypeMelee {
		t.Fatal("adjacent low roll did not swing")
	}
	if hits := method.Hits(&drake.Mobile, &player.Mobile); len(hits) != 1 || hits[0].Delay() != 0 {
		t.Fatalf("melee hits %+v", hits)
	}
	if defence := method.AccuracyDefenceType(game.CombatTypeMelee); defence == nil ||
		*defence != game.CombatTypeRanged {
		t.Fatalf("swing defence type %v", defence)
	}
	state.randFloat = func() float64 { return 0.75 }
	method2 := &batch3cDrakeMethod{state: state}
	method2.Start(&drake.Mobile, &player.Mobile)
	if method2.melee || method2.Type() != game.CombatTypeRanged {
		t.Fatal("adjacent high roll did not shoot")
	}
	if hits := method2.Hits(&drake.Mobile, &player.Mobile); len(hits) != 1 || hits[0].Delay() != 2 {
		t.Fatalf("ranged hits %+v", hits)
	}
	// From range always the shot, reach 6.
	player.SetLocation(game.Location{X: 1314, Y: 10235})
	state.randFloat = func() float64 { return 0 }
	method3 := &batch3cDrakeMethod{state: state}
	method3.Start(&drake.Mobile, &player.Mobile)
	if method3.melee {
		t.Fatal("distant drake swung")
	}
	if method3.AttackDistance(&drake.Mobile) != 6 {
		t.Fatal("drake reach not 6")
	}
}
