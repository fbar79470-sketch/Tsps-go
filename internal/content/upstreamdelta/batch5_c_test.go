package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- harness (batch5c-prefixed) ---

type batch5cSub struct{ target, group, typ int }

type batch5cSession struct {
	*batch4cSession
	subs        []batch5cSub
	closedSubs  []int
	aborts      int
	prompts     []string
	cameraMoves [][3]int
	cameraLooks [][3]int
	cameraReset int
	chatClosed  int
}

func (f *batch5cSession) SendSubInterface(target, group, typ int) {
	f.subs = append(f.subs, batch5cSub{target, group, typ})
	if f.subOpen == nil {
		f.subOpen = map[int]bool{}
	}
	f.subOpen[group] = true
}
func (f *batch5cSession) CloseSubInterface(target int) {
	f.closedSubs = append(f.closedSubs, target)
}
func (f *batch5cSession) AbortInputPrompt()              { f.aborts++ }
func (f *batch5cSession) SendEnterAmountPrompt(p string) { f.prompts = append(f.prompts, p) }
func (f *batch5cSession) CloseChatboxFor(any) bool       { f.chatClosed++; return true }
func (f *batch5cSession) SendCameraMoveTo(x, y, h int, _ protocol.CameraMotion) {
	f.cameraMoves = append(f.cameraMoves, [3]int{x, y, h})
}
func (f *batch5cSession) SendCameraLookAt(x, y, h int, _ protocol.CameraMotion) {
	f.cameraLooks = append(f.cameraLooks, [3]int{x, y, h})
}
func (f *batch5cSession) SendCameraReset() { f.cameraReset++ }

func batch5cPlayer() (*game.Player, *batch5cSession) {
	p, inner := batch4cPlayer()
	sess := &batch5cSession{batch4cSession: inner}
	p.Session = sess
	return p, sess
}

func batch5cGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch5cWidget(p *game.Player, group, widget, button, slot int) *plugins.WidgetActionEvent {
	return &plugins.WidgetActionEvent{
		Player: p,
		Packet: protocol.WidgetAction{
			GroupID: group, ChildID: widget & 0xffff, WidgetID: int32(widget),
			ButtonNum: button, HasButtonNum: true, Slot: slot,
		},
	}
}

func TestBatch5CMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{TaxidermistPlugin, "Taxidermist", true},
		{VikingShoutersPlugin, "VikingShouters", true},
		{BankSettingsPlugin, "BankSettings", false},
		{BarlakPlugin, "Barlak", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want %s members=%v", c.plugin, c.name, c.members)
		}
	}
	if len(batch5cPotionTable) != 112 {
		t.Fatalf("potion table = %d entries, want 112", len(batch5cPotionTable))
	}
}

// --- Taxidermist ---

func batch5cTaxState() *batch5cState {
	state := newBatch5cState()
	state.taxidermistID = 4242
	trophy := &batch5cTrophy{
		unstuffed: 7980, stuffed: 7981,
		variant: "using-items-on-her-kurask-head", price: 6000,
	}
	state.byUnstuffed[7980] = trophy
	state.byStuffed[7981] = trophy
	state.trophiesBuilt = true
	state.transcripts = func(page string) *definition.TranscriptRecord {
		if page != "Taxidermist" {
			return nil
		}
		return &definition.TranscriptRecord{Variants: map[string][]definition.DialogueStep{
			"using-items-on-her-kurask-head": {
				{NPCText: "A kurask? Splendid!", HasNPC: true},
				{NPCText: "I can preserve that for you for 6,000 coins.", HasNPC: true},
				{Type: "jump", Reference: "above"},
			},
			"using-items-on-her-big-bass": {
				{NPCText: "That's a mighty fine sea bass.", HasNPC: true},
				{Type: "condition", Text: batch5cCondPoor},
				{Type: "condition", Text: batch5cCondRich},
			},
		}}
	}
	return state
}

func TestBatch5CTaxidermist(t *testing.T) {
	state := batch5cTaxState()
	player, _ := batch5cPlayer()
	batch5cGive(player, 3, 7980, 1)
	batch5cGive(player, 4, batch5cCoinsID, 5000)
	var start *game.StartNamedRequest
	var stuffed *TaxidermistStuffedEvent
	state.emit = func(name string, payload any) {
		switch name {
		case "npc-dialogue:start":
			start, _ = payload.(*game.StartNamedRequest)
			start.Handled = true
		case batch5cStuffedEvent:
			stuffed, _ = payload.(*TaxidermistStuffedEvent)
		}
	}
	event := &plugins.PluginItemOnNpcEvent{
		Player: player, Target: game.NewNPC(4242, game.Location{}),
		DefinitionName: "Taxidermist", NpcID: 4242, ItemID: 7980, Slot: 3,
	}
	state.batch5cUseOnTaxidermist(event)
	if !event.Handled || start == nil || start.Variant != "using-items-on-her-kurask-head" || !start.Exact {
		t.Fatalf("use handled=%v start=%+v", event.Handled, start)
	}
	steps := start.Select(nil)
	if len(steps) != 4 || steps[2].Text != batch5cCondPoor || steps[3].Text != batch5cCondRich {
		t.Fatalf("offer steps = %+v, want her lines + shared tail", steps)
	}
	condition := func(text string) *bool {
		return state.batch5cCoinCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: 4242},
			Text:               text,
		})
	}
	if got := condition(batch5cCondPoor); got == nil || !*got {
		t.Fatal("poor condition not answered true at 5000 coins")
	}
	batch5cGive(player, 4, batch5cCoinsID, 6000)
	if got := condition(batch5cCondRich); got == nil || !*got {
		t.Fatal("rich condition not answered true at 6000 coins")
	}
	line := &game.NpcDialogueLineEvent{Player: player, NPCID: 4242, Text: batch5cLineDone}
	state.batch5cStuffOnLine(line)
	if line.Before == nil {
		t.Fatal("no Before on There you go!")
	}
	line.Before()
	if player.Inventory().ItemAt(3).ID() != 7981 ||
		player.Inventory().GetAmount(batch5cCoinsID) != 0 ||
		stuffed == nil || stuffed.ItemID != 7981 {
		t.Fatalf("stuffed slot=%d coins=%d event=%+v",
			player.Inventory().ItemAt(3).ID(),
			player.Inventory().GetAmount(batch5cCoinsID), stuffed)
	}
	// Unstuff: menu names the price, Remove puts the head back.
	_, sess := batch5cPlayer()
	_ = sess
	if !state.batch5cUnstuff(&plugins.PluginItemActionEvent{
		Player: player, ItemID: 7981, Slot: 3, Option: "Unstuff",
	}) {
		t.Fatal("unstuff not claimed")
	}
	player.GetDialogueManager().HandleOption(1)
	if player.Inventory().ItemAt(3).ID() != 7980 {
		t.Fatalf("unstuffed slot = %d, want 7980", player.Inventory().ItemAt(3).ID())
	}
	// Anything else gets her remark variant.
	state.batch5cUseOnTaxidermist(&plugins.PluginItemOnNpcEvent{
		Player: player, Target: game.NewNPC(4242, game.Location{}),
		NpcID: 4242, ItemID: 995, Slot: 4,
	})
	if start.Variant != batch5cVariantOther {
		t.Fatalf("other variant = %q", start.Variant)
	}
}

// --- VikingShouters ---

func TestBatch5CVikingShouters(t *testing.T) {
	state := newBatch5cState()
	state.vikingIDs = [2]int{5101, 5102}
	state.transcripts = func(page string) *definition.TranscriptRecord {
		if page != "Guard (Jatizso watchtower)" {
			return nil
		}
		line := func(speaker, text string) definition.DialogueStep {
			return definition.DialogueStep{
				Type: "line", Speaker: speaker, HasSpeaker: true,
				Text: text, HasText: true, Presentation: "overhead",
			}
		}
		return &definition.TranscriptRecord{Variants: map[string][]definition.DialogueStep{
			"watching-the-shouting": {
				line("Guard (Jatizso tower)", "ONE!"),
				line("Guard (Neitiznot tower)", "TWO!"),
				line("Guard (Jatizso tower)", "THREE!"),
				line("Guard (Jatizso tower)", "JATIZSO!"),
				line("Guard (Neitiznot tower)", "NEITIZNOT!"),
			},
		}}
	}
	guards := [2]*game.NPC{
		game.NewNPC(5101, batch5cGuardAt[0]),
		game.NewNPC(5102, batch5cGuardAt[1]),
	}
	for _, guard := range guards {
		guard.SetRegistered(true)
	}
	state.npcs = func() []*game.NPC { return guards[:] }
	chat := func(i int) string {
		if forced := guards[i].GetForcedChat(); forced != nil {
			return *forced
		}
		return ""
	}
	state.batch5cVikingTick() // tick 1: guards found, Jatizso chants
	if chat(0) != "JATIZSO!" {
		t.Fatalf("chant = %q, want JATIZSO!", chat(0))
	}
	player, sess := batch5cPlayer()
	if !state.batch5cWatchShouting(&plugins.NpcInteractionEvent{
		Player: player, NPC: guards[0],
	}) {
		t.Fatal("watch not claimed")
	}
	if len(sess.cameraMoves) != 1 || sess.cameraMoves[0] != [3]int{2380, 3802, 1000} ||
		len(sess.cameraLooks) != 1 || sess.cameraLooks[0] != [3]int{2364, 3800, 128} {
		t.Fatalf("camera moves=%v looks=%v", sess.cameraMoves, sess.cameraLooks)
	}
	// Round starts 3 ticks after the click (tick 4).
	for tick := 0; tick < 3; tick++ {
		state.batch5cVikingTick()
	}
	if chat(0) != "ONE!" {
		t.Fatalf("round line 1 = %q", chat(0))
	}
	for tick := 0; tick < 5; tick++ {
		state.batch5cVikingTick()
	}
	if chat(1) != "TWO!" {
		t.Fatalf("round line 2 = %q", chat(1))
	}
	// Camera resets at round start +63 (tick 67).
	for state.vikingTick < 67 {
		state.batch5cVikingTick()
	}
	if sess.cameraReset != 1 || state.round != nil {
		t.Fatalf("camera resets=%d round=%v", sess.cameraReset, state.round)
	}
	// Dialogue step plays the same round for the other guard.
	action := &game.NpcDialogueActionEvent{Player: player, StepID: "iJSutJ"}
	state.batch5cDialogueWatch(action)
	if !action.Handled || len(sess.cameraMoves) != 2 ||
		sess.cameraMoves[1] != [3]int{2356, 3800, 1000} {
		t.Fatalf("dialogue watch handled=%v moves=%v", action.Handled, sess.cameraMoves)
	}
}

// --- Barlak ---

func batch5cBarlakState() *batch5cState {
	state := newBatch5cState()
	state.barlakID = 7777
	state.bones = []batch5cBone{
		{id: 10976, coins: 1000, xp: 4500},
		{id: 10977, coins: 2000, xp: 6750},
	}
	state.shells = map[string]*batch5cShell{
		"snail":    {plain: 3363, perfect: 10978, variant: batch5cVariantSnail},
		"tortoise": {plain: 3365, perfect: 10979, variant: batch5cVariantTortoise},
	}
	return state
}

func TestBatch5CBarlak(t *testing.T) {
	state := batch5cBarlakState()
	player, _ := batch5cPlayer()
	player.Skills().SetLevel(game.SkillConstruction, 30)
	batch5cGive(player, 0, 10976, 2)                  // long bones carried
	player.Bank(0).SetItem(0, game.NewItem(10976, 7)) // banked too
	batch5cGive(player, 1, 3365, 1)                   // tortoise shell
	owns := true
	state.emit = func(name string, payload any) {
		if name == "construction:owns-house" {
			payload.(map[string]any)["owns"] = owns
		}
	}
	choice := state.batch5cBarlakVariant(&plugins.NpcDialogueContext{
		Player: player, NpcID: 7777,
	})
	if choice == nil || choice.Variant != batch5cVariantBones {
		t.Fatalf("variant = %+v, want bones", choice)
	}
	line := &game.NpcDialogueLineEvent{
		Player: player, NPCID: 7777,
		Text: "I'll give you [X] gp for the bones you're carrying and for any you have in your bank.",
	}
	state.batch5cBarlakLine(line)
	if !strings.Contains(line.Text, "9000gp") {
		t.Fatalf("price line = %q, want 9000gp", line.Text)
	}
	pay := &game.NpcDialogueLineEvent{Player: player, NPCID: 7777, Text: batch5cPayBones}
	state.batch5cBarlakLine(pay)
	pay.Before()
	if player.Inventory().GetAmount(batch5cCoinsID) != 9000 ||
		player.Inventory().GetAmount(10976) != 0 ||
		player.Bank(0).GetAmount(10976) != 0 {
		t.Fatalf("coins=%d inv bones=%d bank bones=%d",
			player.Inventory().GetAmount(batch5cCoinsID),
			player.Inventory().GetAmount(10976), player.Bank(0).GetAmount(10976))
	}
	if xp := player.Skills().Experience(game.SkillConstruction); xp < 9*4500 {
		t.Fatalf("construction xp = %d, want at least %d", xp, 9*4500)
	}
	// Lecture box, then shells carried go on to the shell
	// variant (transcript seam supplies its steps).
	state.transcripts = func(page string) *definition.TranscriptRecord {
		return &definition.TranscriptRecord{Variants: map[string][]definition.DialogueStep{
			batch5cVariantTortoise: {{NPCText: "That giant shell...what is it?", HasNPC: true}},
		}}
	}
	action := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 7777,
		Text: "Barlak gives you a short lecture and you learn more about Construction.",
	}
	state.batch5cBarlakAction(action)
	if !action.Handled || len(action.Steps) != 2 || action.Steps[0].ID != batch5cLectureBoxID {
		t.Fatalf("lecture action handled=%v steps=%+v", action.Handled, action.Steps)
	}
	box := &game.NpcDialogueActionEvent{
		Player: player, NPCID: 7777, Kind: "message", StepID: batch5cLectureBoxID,
	}
	state.batch5cBarlakAction(box)
	if box.Box == nil || !box.Box.Statement {
		t.Fatal("lecture message not boxed")
	}
	// Shells: condition + pay with perfect-shell Crafting XP.
	batch5cGive(player, 2, 10979, 1) // perfect tortoise shell
	choice = state.batch5cBarlakVariant(&plugins.NpcDialogueContext{Player: player, NpcID: 7777})
	if choice == nil || choice.Variant != batch5cVariantTortoise {
		t.Fatalf("shell variant = %+v", choice)
	}
	cond := state.batch5cBarlakCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: player, NpcID: 7777},
		Text:               batch5cCondOnePerfect,
	})
	if cond == nil || !*cond {
		t.Fatal("one-perfect condition not true")
	}
	shellLine := &game.NpcDialogueLineEvent{
		Player: player, NPCID: 7777,
		Text: "Thanks. If you find any more shells like these, please bring them to me!",
	}
	state.batch5cBarlakLine(shellLine)
	shellLine.Before()
	if player.Inventory().GetAmount(batch5cCoinsID) != 9000+1200 ||
		player.Inventory().GetAmount(3365) != 0 ||
		player.Skills().Experience(game.SkillCrafting) < 500 {
		t.Fatalf("coins=%d shells=%d crafting xp=%d",
			player.Inventory().GetAmount(batch5cCoinsID),
			player.Inventory().GetAmount(3365),
			player.Skills().Experience(game.SkillCrafting))
	}
}

// --- BankSettings ---

func batch5cBankState() *batch5cState {
	state := newBatch5cState()
	toggle := batch5cBankSetting{component: 1001, varbit: 2001, attr: "bank-settings:incinerator"}
	state.bankToggles[1001] = toggle
	state.bankTabDisplay = batch5cBankSetting{component: 1002, varbit: 2002, attr: "bank-settings:tab-display"}
	state.bankFillerMode = batch5cBankSetting{component: -1, varbit: 2003, attr: "bank-settings:filler-mode"}
	state.bankSaved = []batch5cBankSetting{toggle, state.bankTabDisplay, state.bankFillerMode}
	state.bankFillerModes[1003] = 2 // Fill 10
	state.fillComp = 1004
	state.releaseComp = 1005
	state.popupComp = 1006
	state.popupOverlay = 300
	return state
}

func TestBatch5CBankSettings(t *testing.T) {
	state := batch5cBankState()
	player, sess := batch5cPlayer()
	game.BankOpen(player)
	if !game.BankIsOpen(player) {
		t.Fatal("bank not open")
	}
	click := func(widget, button, slot int) *plugins.WidgetActionEvent {
		event := batch5cWidget(player, game.BankMainInterfaceID, widget, button, slot)
		state.batch5cMenuClick(event, event.Packet.(protocol.WidgetAction))
		return event
	}
	if event := click(1001, 1, 0); !event.Handled ||
		batch5cAttrInt(player, "bank-settings:incinerator") != 1 || sess.varbits[2001] != 1 {
		t.Fatalf("toggle handled=%v attr=%d varbit=%d", event.Handled,
			batch5cAttrInt(player, "bank-settings:incinerator"), sess.varbits[2001])
	}
	click(1001, 1, 0)
	if batch5cAttrInt(player, "bank-settings:incinerator") != 0 {
		t.Fatal("toggle did not flip back")
	}
	click(1002, 1, 5) // dropdown sub 5 -> choice 2
	if batch5cAttrInt(player, "bank-settings:tab-display") != 2 {
		t.Fatal("tab display not saved")
	}
	click(1003, 1, 0) // filler mode 10
	click(1004, 1, 0) // Fill
	if got := player.Bank(0).GetAmount(batch5cFillerID); got != 10 {
		t.Fatalf("fillers = %d, want 10", got)
	}
	if !sess.has("You add 10 bank fillers to your bank.") {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Filler op 8 asks, Yes clears them all.
	op := &game.BankItemOpEvent{
		Player: player, Item: game.NewItem(batch5cFillerID, 1), Op: 8,
	}
	state.batch5cFillerOp(op)
	if !op.Handled || len(sess.subs) == 0 || sess.subs[len(sess.subs)-1].group != 300 {
		t.Fatalf("filler op handled=%v subs=%v", op.Handled, sess.subs)
	}
	player.GetEnteredAmountAction().Execute(1)
	if got := player.Bank(0).GetAmount(batch5cFillerID); got != 0 {
		t.Fatalf("fillers after clear = %d", got)
	}
	// Release all placeholders asks first.
	player.Bank(0).SetItem(0, game.NewItem(4151, 0))
	click(1005, 1, 0)
	if player.Bank(0).ItemAt(0).ID() != 4151 {
		t.Fatal("placeholder released before confirmation")
	}
	player.GetEnteredAmountAction().Execute(1)
	if player.Bank(0).ItemAt(0).ID() >= 0 {
		t.Fatal("placeholder not released after Yes")
	}
	// Login restore sends the saved varbits.
	sess.varbits = map[int]int{}
	state.batch5cRestoreSettings(player)
	if sess.varbits[2002] != 2 || sess.varbits[2003] != 2 {
		t.Fatalf("restored varbits = %v", sess.varbits)
	}
}

// --- DepositLocks ---

func TestBatch5CDepositLocks(t *testing.T) {
	state := newBatch5cState()
	state.lockHosts = [2]batch5cLockHost{
		{open: 1101, popup: 1102},
		{open: 1201, popup: 1202, depositBox: true},
	}
	state.depositBox = 192
	state.depositBoxInv = 1203
	state.lockEditor = 778
	state.lockSlots = 1301
	state.lockIgnore = 1302
	state.lockExtra = 1303
	state.lockVarbits = [3]int{2101, 2102, 2103}
	player, sess := batch5cPlayer()
	game.BankOpen(player)
	click := func(group, widget, button, slot int) *plugins.WidgetActionEvent {
		event := batch5cWidget(player, group, widget, button, slot)
		state.batch5cLockWidgetAction(event, event.Packet.(protocol.WidgetAction))
		return event
	}
	if event := click(game.BankMainInterfaceID, 1101, 1, 0); !event.Handled ||
		len(sess.subs) != 1 || sess.subs[0] != (batch5cSub{1102, 778, 0}) {
		t.Fatalf("open editor handled=%v subs=%v", event.Handled, sess.subs)
	}
	click(778, 1301, 1, 5)
	if locks := batch5cLockSettings(player).Locks; locks != 1<<5 || sess.varbits[2101] != 1<<5 {
		t.Fatalf("locks = %b varbit=%b", locks, sess.varbits[2101])
	}
	if !batch5cSlotLocked(player, 5) || batch5cSlotLocked(player, 4) {
		t.Fatal("slot lock read wrong")
	}
	click(778, 1303, 1, 0) // show lock ops on
	if !batch5cLockSettings(player).ShowLockOps {
		t.Fatal("show ops not on")
	}
	click(778, 1302, 1, 0) // locks off
	if batch5cSlotLocked(player, 5) {
		t.Fatal("ignored lock still locks")
	}
	click(778, 1301, 1, 6) // no change while off
	if locks := batch5cLockSettings(player).Locks; locks != 1<<5 {
		t.Fatalf("locks changed while off: %b", locks)
	}
	click(778, 1302, 1, 0) // locks back on
	// Done (count 0) closes the editor.
	player.GetEnteredAmountAction().Execute(0)
	if len(sess.closedSubs) != 1 || sess.closedSubs[0] != 1102 {
		t.Fatalf("closed subs = %v", sess.closedSubs)
	}
	// Lock-slot op 10 on the bank side inventory.
	side := batch5cWidget(player, game.BankSideInterfaceID,
		(game.BankSideInterfaceID<<16)|game.BankSideItemsChild, 10, 7)
	state.batch5cLockWidgetAction(side, side.Packet.(protocol.WidgetAction))
	if !side.Handled || batch5cLockSettings(player).Locks != (1<<5)|(1<<7) {
		t.Fatalf("lock op handled=%v locks=%b", side.Handled, batch5cLockSettings(player).Locks)
	}
	// Query/set events, typed and map shapes.
	query := &BankDepositLocksEvent{Player: player}
	state.batch5cAnswerLocks(query)
	if query.Settings == nil || query.Settings.Locks != (1<<5)|(1<<7) {
		t.Fatalf("query settings = %+v", query.Settings)
	}
	locks := 3
	set := &BankSetDepositLocksEvent{Player: player, Locks: &locks}
	state.batch5cSetLocks(set)
	if !set.Handled || batch5cLockSettings(player).Locks != 3 {
		t.Fatal("set locks not applied")
	}
	mapQuery := map[string]any{"player": player}
	state.batch5cAnswerLocks(mapQuery)
	if settings, ok := mapQuery["settings"].(map[string]any); !ok || settings["locks"] != 3 {
		t.Fatalf("map query = %v", mapQuery)
	}
}

// --- PotionStorage ---

func batch5cPotionState() (*batch5cState, *batch5cPotionEntry) {
	state := newBatch5cState()
	state.members = true
	entry := &batch5cPotionEntry{
		index: 0, dosesName: "potionstore_super_combat_potion",
		sizeName:  "potionstore_vile_size_super_combat_potion",
		dosesVarp: 5001, sizeVarbit: 6001,
		doseObjs:    map[int]int{1: 101, 2: 102, 3: 103, 4: 104},
		notes:       map[int]int{1: 1001, 2: 1002, 3: 1003, 4: 1004},
		favouriteID: 101,
	}
	state.potionEntries = []*batch5cPotionEntry{entry}
	for dose, obj := range entry.doseObjs {
		state.potionByObj[obj] = batch5cPotionRef{entry: entry, dose: dose}
	}
	for dose, obj := range entry.notes {
		state.potionByObj[obj] = batch5cPotionRef{entry: entry, dose: dose}
	}
	state.potionButton = 1401
	state.potionItems = 1402
	state.potionTabs = 1403
	state.potionDepositIn = 1404
	state.potionVialsVarp = 5002
	state.potionFavVarps[0] = 5010
	state.potionPrevTab = 7003
	state.potionCurTab = 7004
	state.potionUnlocked = 7001
	state.potionDeposit = 7002
	state.vialNote = 1229
	return state, entry
}

func TestBatch5CPotionStorage(t *testing.T) {
	state, entry := batch5cPotionState()
	player, sess := batch5cPlayer()
	sess.varbits = map[int]int{7001: 1}
	game.BankOpen(player)
	click := func(widget, button, slot int) *plugins.WidgetActionEvent {
		event := batch5cWidget(player, game.BankMainInterfaceID, widget, button, slot)
		state.batch5cPotionWidgetAction(event, event.Packet.(protocol.WidgetAction))
		return event
	}
	if event := click(1401, 1, 0); !event.Handled || !state.viewing[player] ||
		sess.varbits[7004] != batch5cPotionTab {
		t.Fatalf("open storage handled=%v viewing=%v varbits=%v",
			event.Handled, state.viewing[player], sess.varbits)
	}
	// Deposit a 4-dose potion (op 8 = All): doses + vial,
	// withdraw size set to 4.
	batch5cGive(player, 0, 104, 1)
	deposit := &game.BankInventoryOpEvent{
		Player: player, Item: game.NewItem(104, 1), Slot: 0, Op: 8,
	}
	state.batch5cPotionDepositOp(deposit)
	if !deposit.Handled || batch5cDosesOf(player, entry) != 4 ||
		batch5cStorageOf(player).vials != 1 || batch5cSizeOf(player, entry) != 4 ||
		player.Inventory().ItemAt(0).ID() >= 0 {
		t.Fatalf("deposit handled=%v doses=%d vials=%d size=%d slot=%d",
			deposit.Handled, batch5cDosesOf(player, entry),
			batch5cStorageOf(player).vials, batch5cSizeOf(player, entry),
			player.Inventory().ItemAt(0).ID())
	}
	// Withdraw-5 at size 4: one potion comes, short-doses line.
	click(1402, 4, 0)
	if player.Inventory().GetAmount(104) != 1 || batch5cDosesOf(player, entry) != 0 ||
		batch5cStorageOf(player).vials != 0 || !sess.has(batch5cNoDosesText) {
		t.Fatalf("withdraw held=%d doses=%d vials=%d messages=%v",
			player.Inventory().GetAmount(104), batch5cDosesOf(player, entry),
			batch5cStorageOf(player).vials, sess.messages)
	}
	// Favourite toggle on the entry's icon (sub 4).
	click(1402, 1, 4)
	if favourites := batch5cStorageOf(player).favourites; len(favourites) != 1 || favourites[0] != 101 {
		t.Fatalf("favourites = %v", favourites)
	}
	click(1402, 1, 4)
	if favourites := batch5cStorageOf(player).favourites; len(favourites) != 0 {
		t.Fatalf("favourites after off = %v", favourites)
	}
	// Dose-size op on the picture (sub 1, op 6 = 1 Dose).
	click(1402, 6, 1)
	if batch5cSizeOf(player, entry) != 1 {
		t.Fatalf("size = %d, want 1", batch5cSizeOf(player, entry))
	}
	// Deposit inventory: locked slot stays, the rest stores.
	batch5cGive(player, 0, 104, 1)
	batch5cGive(player, 1, batch5cVialID, 1)
	player.SetAttribute(batch5cLocksAttr, 1<<0)
	click(1404, 1, 0)
	if player.Inventory().ItemAt(0).ID() != 104 ||
		player.Inventory().ItemAt(1).ID() >= 0 ||
		batch5cStorageOf(player).vials != 1 {
		t.Fatalf("deposit-inventory slot0=%d slot1=%d vials=%d",
			player.Inventory().ItemAt(0).ID(), player.Inventory().ItemAt(1).ID(),
			batch5cStorageOf(player).vials)
	}
	// Vials withdraw from past the entries (sub 5+).
	click(1402, 2, 5) // op 2 = Withdraw-1
	if player.Inventory().GetAmount(batch5cVialID) != 1 ||
		batch5cStorageOf(player).vials != 0 {
		t.Fatal("vial withdraw failed")
	}
	// Tab click leaves the storage.
	click(1403, 1, 10)
	if state.viewing[player] {
		t.Fatal("still viewing after tab click")
	}
	// F2P: deposit refused while viewing, with the line.
	state.members = false
	state.viewing[player] = true
	batch5cGive(player, 2, 104, 1)
	refused := &game.BankInventoryOpEvent{
		Player: player, Item: game.NewItem(104, 1), Slot: 2, Op: 8,
	}
	state.batch5cPotionDepositOp(refused)
	if !refused.Handled || !sess.has(batch5cMembersOnlyText) ||
		player.Inventory().ItemAt(2).ID() != 104 {
		t.Fatalf("f2p deposit handled=%v messages=%v", refused.Handled, sess.messages)
	}
	// Login send: favourites varps go to everyone.
	sess.varps = map[int]int{}
	state.batch5cPotionSendAll(player)
	if sess.varps[5010] != -1 {
		t.Fatalf("favourite varp = %d, want -1", sess.varps[5010])
	}
}
