package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- fakes / harness (batch2b-prefixed: sibling files
// share this package) ---

type batch2bFakeSession struct {
	messages      []string
	typed         []string
	varbits       map[int]int
	scripts       []int
	ifaces        []int
	displayStates map[int]bool
	strings       map[int]string
	removals      int
	sounds        []int
	objectAnims   []int
	chatboxID     int
}

func newBatch2bFakeSession() *batch2bFakeSession {
	return &batch2bFakeSession{
		varbits:       map[int]int{},
		displayStates: map[int]bool{},
		strings:       map[int]string{},
		chatboxID:     -1,
	}
}

func (f *batch2bFakeSession) SendChatboxInterface(groupID int, _ bool) { f.chatboxID = groupID }
func (f *batch2bFakeSession) SendNpcHeadOnInterface(int, int)          {}
func (f *batch2bFakeSession) SendPlayerHeadOnInterface(int)            {}
func (f *batch2bFakeSession) SendInterfaceAnimation(int, int)          {}
func (f *batch2bFakeSession) SendString(text string, uid int)          { f.strings[uid] = text }
func (f *batch2bFakeSession) SendClientScript(id int, _ ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *batch2bFakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *batch2bFakeSession) SendItemOnInterfaces(int, int, int)         {}
func (f *batch2bFakeSession) SendInterfaceScript(int)                    {}
func (f *batch2bFakeSession) SendInterface(id int)                       { f.ifaces = append(f.ifaces, id) }
func (f *batch2bFakeSession) SendInterfaceRemoval()                      { f.removals++; f.chatboxID = -1 }
func (f *batch2bFakeSession) SendInterfaceDisplayState(uid int, hide bool) {
	f.displayStates[uid] = hide
}
func (f *batch2bFakeSession) IsChatboxInterface(groupID int) bool { return groupID == f.chatboxID }
func (f *batch2bFakeSession) WithChatboxOwner(_ any, present func()) {
	present()
}
func (f *batch2bFakeSession) SendPacket([]byte)                 {}
func (f *batch2bFakeSession) SendVarbit(id, v int)              { f.varbits[id] = v }
func (f *batch2bFakeSession) GetVarbit(id int) int              { return f.varbits[id] }
func (f *batch2bFakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *batch2bFakeSession) SendDestination(int, int)          {}
func (f *batch2bFakeSession) SendVarp(int, int)                 {}
func (f *batch2bFakeSession) FlushTick(int64) error             { return nil }
func (f *batch2bFakeSession) Close(int, string)                 {}
func (f *batch2bFakeSession) IsOpen() bool                      { return true }
func (f *batch2bFakeSession) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *batch2bFakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.typed = append(f.typed, m)
}
func (f *batch2bFakeSession) SendSoundEffect(id, _, _, _ int) { f.sounds = append(f.sounds, id) }
func (f *batch2bFakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {
}
func (f *batch2bFakeSession) SendObjectAnimation(_, _, _, _, _, _, anim int) {
	f.objectAnims = append(f.objectAnims, anim)
}

func (f *batch2bFakeSession) hasMessage(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

func (f *batch2bFakeSession) hasString(substr string) bool {
	for _, s := range f.strings {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

func (f *batch2bFakeSession) opened(id int) bool {
	for _, iface := range f.ifaces {
		if iface == id {
			return true
		}
	}
	return false
}

func batch2bTestPlayer(loc game.Location) (*game.Player, *batch2bFakeSession) {
	p := game.NewPlayer("batch2b", loc)
	p.SetRegistered(true)
	p.GetCombat() // binds the player identity, as the pipeline does
	fs := newBatch2bFakeSession()
	p.Session = fs
	return p, fs
}

type batch2bObject struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o batch2bObject) ID() int                 { return o.id }
func (o batch2bObject) Location() game.Location { return o.loc }
func (o batch2bObject) Type() int               { return o.typ }
func (o batch2bObject) Face() int               { return o.face }

// batch2bResetState replaces the shared state before a hub
// load binds handlers to it.
func batch2bResetState() {
	batch2b = newBatch2bState()
}

// batch2bHub loads answerers plus the plugins under test
// on a members hub with a task manager and prompt registry
// installed, and returns the captured Api (for emits).
func batch2bHub(t *testing.T, answerers []plugins.Plugin, list ...plugins.Plugin) (*plugins.Hub, *plugins.Api, *game.TaskManager, *game.MultiChatboxPrompt) {
	t.Helper()
	batch2bResetState()
	var captured *plugins.Api
	capture := plugins.Plugin{
		Name: "Batch2bCapture",
		Register: func(api *plugins.Api) {
			captured = api
		},
	}
	all := append([]plugins.Plugin{capture}, answerers...)
	all = append(all, list...)
	hub := plugins.NewHub(all, plugins.HubOptions{MembersWorld: true})
	tasks := game.NewTaskManager()
	hub.SetTaskManager(tasks)
	prompts := game.NewMultiChatboxPrompt(nil)
	hub.SetMultiChatboxPrompt(prompts)
	hub.Load()
	if captured == nil {
		t.Fatal("capture plugin did not register")
	}
	return hub, captured, tasks, prompts
}

type batch2bScheduled struct {
	delay int
	fn    func()
}

// batch2bCaptureSchedule records delayed actions instead
// of running them on the task manager.
func batch2bCaptureSchedule() *[]batch2bScheduled {
	scheduled := &[]batch2bScheduled{}
	batch2b.scheduleDelay = func(delay int, fn func()) {
		*scheduled = append(*scheduled, batch2bScheduled{delay, fn})
	}
	return scheduled
}

func batch2bRunScheduled(t *testing.T, scheduled *[]batch2bScheduled, wantDelay int) {
	t.Helper()
	if len(*scheduled) == 0 {
		t.Fatal("no scheduled action to run")
	}
	next := (*scheduled)[0]
	*scheduled = (*scheduled)[1:]
	if next.delay != wantDelay {
		t.Fatalf("scheduled delay = %d, want %d", next.delay, wantDelay)
	}
	next.fn()
}

func TestBatch2bPluginMetadata(t *testing.T) {
	cases := []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{WarningScreensPlugin, "WarningScreens", false},
		{AldarinCauldronPlugin, "AldarinCauldron", true},
		{DairyBuffaloPlugin, "DairyBuffalo", true},
		{MuseumEntrancePlugin, "MuseumEntrance", false},
		{ZanarisMarketPlugin, "ZanarisMarket", true},
		{FossilBoneMachinePlugin, "FossilBoneMachine", true},
		{DarkmeyerWallPlugin, "DarkmeyerWall", true},
	}
	for _, c := range cases {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Errorf("%s: got name=%q members=%v register=%v",
				c.name, c.plugin.Name, c.plugin.Members, c.plugin.Register != nil)
		}
	}
}

func TestBatch2bWarningTable(t *testing.T) {
	if len(batch2bWarnings) != 26 {
		t.Fatalf("warnings = %d, want 26", len(batch2bWarnings))
	}
	seen := map[string]map[int]bool{
		"warning": {}, "interface": {}, "varbit": {}, "row": {},
	}
	for i, entry := range batch2bWarnings {
		if entry.warning != i+1 {
			t.Errorf("entry %d warning = %d", i, entry.warning)
		}
		for kind, value := range map[string]int{
			"warning": entry.warning, "interface": entry.interfaceID,
			"varbit": entry.varbit, "row": entry.doomsayerRow,
		} {
			if value < 0 {
				continue
			}
			if seen[kind][value] {
				t.Errorf("duplicate %s %d", kind, value)
			}
			seen[kind][value] = true
		}
	}
	// 7 and 26 have no cws interface; 21 and 22 cannot toggle.
	for _, warning := range []int{7, 26} {
		if batch2bWarningByNumber(warning).interfaceID != -1 {
			t.Errorf("warning %d should have no interface", warning)
		}
	}
	for _, warning := range []int{21, 22} {
		entry := batch2bWarningByNumber(warning)
		if entry.varbit != -1 || entry.doomsayerRow != -1 {
			t.Errorf("warning %d should be untoggleable: %+v", warning, entry)
		}
	}
	for _, warning := range []int{11, 24} {
		if !batch2bWarningByNumber(warning).notice {
			t.Errorf("warning %d should be a notice", warning)
		}
	}
}

// --- WarningScreens ---

func batch2bClick(p *game.Player, group, child int) *plugins.InterfaceActionClickEvent {
	return &plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: (group << 16) | child,
		GroupID: group, HasGroupID: true, ChildID: child, HasChildID: true,
	}
}

func TestBatch2bWarningShowCountAndAnswer(t *testing.T) {
	_, api, _, _ := batch2bHub(t, nil, WarningScreensPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})

	proceeded, stayed := 0, 0
	show := func() *WarningScreenShowEvent {
		e := &WarningScreenShowEvent{
			Player: p, Warning: 10,
			Proceed: func() { proceeded++ },
			StayOut: func() { stayed++ },
			Texts:   map[int]string{14: "rewritten"},
		}
		api.EmitCustomEvent("warning-screen:show", e)
		return e
	}

	// First showing: handled, counted to 1, varbit sent,
	// screen opened after the mainmodal script, text set.
	if e := show(); !e.Handled {
		t.Fatal("show not handled")
	}
	if got := batch2bWarningState(p, 10); got != 1 {
		t.Errorf("state = %d, want 1", got)
	}
	if fs.varbits[3860] != 1 || !fs.opened(565) {
		t.Errorf("varbit=%d ifaces=%v, want 3860=1 and 565 open", fs.varbits[3860], fs.ifaces)
	}
	if len(fs.scripts) == 0 || fs.scripts[0] != batch2bMainModalScript {
		t.Errorf("scripts = %v, want mainmodal first", fs.scripts)
	}
	if fs.strings[(565<<16)|14] != "rewritten" {
		t.Errorf("rewritten text = %q", fs.strings[(565<<16)|14])
	}
	if proceeded != 0 || stayed != 0 {
		t.Fatalf("answered early: proceed=%d stay=%d", proceeded, stayed)
	}

	// Yes proceeds and closes.
	click := batch2bClick(p, 565, batch2bWarningYes)
	batch2b.batch2bWarningClick(click)
	if !click.Handled || proceeded != 1 || stayed != 0 || fs.removals != 1 {
		t.Errorf("yes: handled=%v proceed=%d stay=%d removals=%d",
			click.Handled, proceeded, stayed, fs.removals)
	}

	// No stays out; the count keeps rising per showing.
	show()
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bWarningNo))
	if proceeded != 1 || stayed != 1 || batch2bWarningState(p, 10) != 2 {
		t.Errorf("no: proceed=%d stay=%d state=%d", proceeded, stayed, batch2bWarningState(p, 10))
	}

	// Closing any other way stays out.
	show()
	batch2b.batch2bWarningClosed(game.InterfaceClosedEvent{Player: p, InterfaceID: 565})
	if stayed != 2 {
		t.Errorf("closed: stay=%d, want 2", stayed)
	}

	// Close button stays out.
	show()
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bWarningClose))
	if stayed != 3 || batch2bWarningState(p, 10) != 4 {
		t.Errorf("close: stay=%d state=%d", stayed, batch2bWarningState(p, 10))
	}

	// Unknown warning / interface-less warning: unhandled.
	for _, warning := range []int{99, 7, 26} {
		e := &WarningScreenShowEvent{Player: p, Warning: warning}
		api.EmitCustomEvent("warning-screen:show", e)
		if e.Handled {
			t.Errorf("warning %d handled, want unhandled", warning)
		}
	}

	// is-on, struct and map shapes.
	on := &WarningScreenIsOnEvent{Player: p, Warning: 10}
	api.EmitCustomEvent("warning-screen:is-on", on)
	if !on.On {
		t.Error("is-on = false at state 4")
	}
	p.SetAttribute(batch2bWarningStateAttr(10), batch2bWarningOff)
	on = &WarningScreenIsOnEvent{Player: p, Warning: 10}
	api.EmitCustomEvent("warning-screen:is-on", on)
	if on.On {
		t.Error("is-on = true at state 7")
	}

	// Toggled off: proceed at once, no screen.
	before := len(fs.ifaces)
	if e := show(); !e.Handled || proceeded != 2 || len(fs.ifaces) != before {
		t.Errorf("off show: handled=%v proceed=%d ifaces %d->%d",
			e.Handled, proceeded, before, len(fs.ifaces))
	}

	// Map payload shape.
	p.SetAttribute(batch2bWarningStateAttr(10), 0)
	mapEvent := map[string]any{
		"player": p, "warning": 10,
		"proceed": func() { proceeded++ },
		"texts":   map[string]any{"14": "map text"},
	}
	api.EmitCustomEvent("warning-screen:show", mapEvent)
	if mapEvent["handled"] != true || fs.strings[(565<<16)|14] != "map text" {
		t.Errorf("map show: handled=%v text=%q", mapEvent["handled"], fs.strings[(565<<16)|14])
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bWarningYes))
	if proceeded != 3 {
		t.Errorf("map yes: proceed=%d, want 3", proceeded)
	}
}

func TestBatch2bWarningToggleCheckboxAndNotice(t *testing.T) {
	_, api, _, _ := batch2bHub(t, nil, WarningScreensPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})

	// Shown often enough: the toggle layer is shown, the
	// count does not rise, and the checkbox flips off/on.
	p.SetAttribute(batch2bWarningStateAttr(10), batch2bWarningShownEnough)
	proceeded := 0
	api.EmitCustomEvent("warning-screen:show", &WarningScreenShowEvent{
		Player: p, Warning: 10, Proceed: func() { proceeded++ },
	})
	if hide, ok := fs.displayStates[(565<<16)|batch2bQuestionToggleLayer]; !ok || hide {
		t.Errorf("toggle layer display = %v/%v, want shown", hide, ok)
	}
	if batch2bWarningState(p, 10) != batch2bWarningShownEnough {
		t.Errorf("state rose past shown-enough: %d", batch2bWarningState(p, 10))
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bQuestionToggle))
	if batch2bWarningState(p, 10) != batch2bWarningOff || !fs.hasMessage("speak to the Doomsayer") {
		t.Errorf("checkbox off: state=%d messages=%v", batch2bWarningState(p, 10), fs.messages)
	}
	// Legacy key mirrors the off state for the Go Shantay handler.
	if got := batch2bAttrInt(p, "shantay-pass:warnings"); got != batch2bWarningOff {
		t.Errorf("legacy shantay = %d, want 7", got)
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bQuestionToggle))
	if batch2bWarningState(p, 10) != batch2bWarningShownEnough ||
		!fs.hasMessage("continue to see this warning screen") {
		t.Errorf("checkbox on: state=%d messages=%v", batch2bWarningState(p, 10), fs.messages)
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bWarningYes))
	if proceeded != 1 {
		t.Errorf("proceed=%d, want 1", proceeded)
	}

	// Below shown-enough the checkbox does nothing.
	p.SetAttribute(batch2bWarningStateAttr(10), 3)
	batch2b.batch2bWarningClick(batch2bClick(p, 565, batch2bQuestionToggle))
	if batch2bWarningState(p, 10) != 3 {
		t.Errorf("early checkbox changed state to %d", batch2bWarningState(p, 10))
	}

	// A notice opens and proceeds at once; its toggle is
	// child 18 and Close still just closes.
	proceeded = 0
	p.SetAttribute(batch2bWarningStateAttr(24), batch2bWarningShownEnough)
	api.EmitCustomEvent("warning-screen:show", &WarningScreenShowEvent{
		Player: p, Warning: 24, Proceed: func() { proceeded++ },
	})
	if proceeded != 1 || !fs.opened(581) {
		t.Errorf("notice: proceed=%d ifaces=%v", proceeded, fs.ifaces)
	}
	if hide, ok := fs.displayStates[(581<<16)|batch2bNoticeToggleLayer]; !ok || hide {
		t.Errorf("notice toggle layer = %v/%v, want shown", hide, ok)
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 581, batch2bNoticeToggle))
	if batch2bWarningState(p, 24) != batch2bWarningOff {
		t.Errorf("notice checkbox: state=%d, want 7", batch2bWarningState(p, 24))
	}

	// Untoggleable warning 21: no count, no checkbox, but
	// Yes/No still answer.
	proceeded = 0
	api.EmitCustomEvent("warning-screen:show", &WarningScreenShowEvent{
		Player: p, Warning: 21, Proceed: func() { proceeded++ },
	})
	if !fs.opened(561) || batch2bWarningState(p, 21) != 0 {
		t.Errorf("warning 21: ifaces=%v state=%d", fs.ifaces, batch2bWarningState(p, 21))
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 561, batch2bQuestionToggle))
	if batch2bWarningState(p, 21) != 0 {
		t.Errorf("warning 21 toggled to %d", batch2bWarningState(p, 21))
	}
	batch2b.batch2bWarningClick(batch2bClick(p, 561, batch2bWarningYes))
	if proceeded != 1 {
		t.Errorf("warning 21 yes: proceed=%d", proceeded)
	}
}

func TestBatch2bWarningLoginMigration(t *testing.T) {
	batch2bHub(t, nil, WarningScreensPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})

	// Legacy counts: Shantay off (7), Stronghold counted
	// to 15 with dont-ask, Observatory 3, Lost Tribe 9
	// (capped at 6). Intro already heard.
	p.SetAttribute("shantay-pass:warnings", 7)
	p.SetAttribute("sos.descent-warnings", 15)
	p.SetAttribute(batch2bLegacyStrongholdOf, true)
	p.SetAttribute("observatory-quest:dungeon-warnings", 3)
	p.SetAttribute("lost-tribe:dark-warnings", 9)
	p.SetAttribute(batch2bDoomsayerIntroAttr, true)
	// A newer shared state wins over a lower legacy count.
	p.SetAttribute(batch2bWarningStateAttr(9), 5)

	batch2b.batch2bWarningLogin(&plugins.PlayerLoginEvent{Player: p, Username: "batch2b"})

	want := map[int]int{10: 7, 4: 7, 9: 5, 16: 6}
	for warning, state := range want {
		if got := batch2bWarningState(p, warning); got != state {
			t.Errorf("warning %d state = %d, want %d", warning, got, state)
		}
	}
	// Varbits synced for nonzero states, intro included.
	if fs.varbits[3860] != 7 || fs.varbits[3854] != 7 || fs.varbits[3859] != 5 ||
		fs.varbits[3866] != 6 || fs.varbits[batch2bDoomsayerIntroBit] != 1 {
		t.Errorf("login varbits = %v", fs.varbits)
	}
	// Legacy keys mirrored, not zeroed (Go handlers still
	// read them); the Stronghold count is not lowered.
	if batch2bAttrInt(p, "shantay-pass:warnings") != 7 ||
		batch2bAttrInt(p, "sos.descent-warnings") != 15 ||
		p.GetAttribute(batch2bLegacyStrongholdOf) != true ||
		batch2bAttrInt(p, "observatory-quest:dungeon-warnings") != 5 {
		t.Errorf("legacy after login: shantay=%d sos=%d dontask=%v obs=%d",
			batch2bAttrInt(p, "shantay-pass:warnings"),
			batch2bAttrInt(p, "sos.descent-warnings"),
			p.GetAttribute(batch2bLegacyStrongholdOf),
			batch2bAttrInt(p, "observatory-quest:dungeon-warnings"))
	}
}

func TestBatch2bDoomsayerListClick(t *testing.T) {
	batch2bHub(t, nil, WarningScreensPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})

	// Row 55 is Shantay Pass. Below shown-enough: refused.
	click := batch2bClick(p, batch2bDoomsayerListID, 55)
	batch2b.batch2bDoomsayerListClick(click)
	if !click.Handled || !fs.hasMessage("cannot toggle") {
		t.Errorf("early toggle: handled=%v messages=%v", click.Handled, fs.messages)
	}

	// On (6) -> off (7) -> on (6), with messages + varbit.
	p.SetAttribute(batch2bWarningStateAttr(10), batch2bWarningShownEnough)
	batch2b.batch2bDoomsayerListClick(batch2bClick(p, batch2bDoomsayerListID, 55))
	if batch2bWarningState(p, 10) != batch2bWarningOff || fs.varbits[3860] != 7 ||
		!fs.hasMessage("no longer see this warning screen") {
		t.Errorf("toggle off: state=%d varbit=%d messages=%v",
			batch2bWarningState(p, 10), fs.varbits[3860], fs.messages)
	}
	batch2b.batch2bDoomsayerListClick(batch2bClick(p, batch2bDoomsayerListID, 55))
	if batch2bWarningState(p, 10) != batch2bWarningShownEnough ||
		!fs.hasMessage("see this interface again") {
		t.Errorf("toggle on: state=%d messages=%v", batch2bWarningState(p, 10), fs.messages)
	}

	// A row with no warning is not claimed.
	click = batch2bClick(p, batch2bDoomsayerListID, 41)
	batch2b.batch2bDoomsayerListClick(click)
	if click.Handled {
		t.Error("empty row claimed")
	}
}

func TestBatch2bDoomsayerTalkTo(t *testing.T) {
	_, _, _, prompts := batch2bHub(t, nil, WarningScreensPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})
	talk := func() {
		if !batch2b.batch2bDoomsayerTalkTo(&plugins.NpcInteractionEvent{Player: p}) {
			t.Fatal("talk-to not claimed")
		}
	}
	advance := func(n int) {
		for i := 0; i < n; i++ {
			p.GetDialogueManager().Advance()
		}
	}

	// First time: intro lines, intro heard at the action
	// step, then the choice prompt.
	talk()
	if !fs.hasString("Dooooom!") {
		t.Fatalf("first line missing: %v", fs.strings)
	}
	advance(5) // Where? / All around us / anything / Doomsayer / action
	if p.GetAttribute(batch2bDoomsayerIntroAttr) != true ||
		fs.varbits[batch2bDoomsayerIntroBit] != 1 {
		t.Errorf("intro not heard: attr=%v varbit=%d",
			p.GetAttribute(batch2bDoomsayerIntroAttr), fs.varbits[batch2bDoomsayerIntroBit])
	}
	advance(1) // warning signs line -> choice action
	title, options, ok := prompts.GetPending(p)
	if !ok || title != "Select an option" || len(options) != 2 ||
		options[0] != batch2bRidOfSigns || options[1] != batch2bThanksLine {
		t.Fatalf("prompt = %q %v %v", title, options, ok)
	}
	// Pick "get rid of signs": player line, sad reply,
	// then the list opens.
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("prompt pick not consumed")
	}
	advance(2)
	if !fs.opened(batch2bDoomsayerListID) {
		t.Errorf("doomsayer list not opened: %v", fs.ifaces)
	}

	// After the intro: Dooooom, then rid-of-signs / be off.
	talk()
	advance(1)
	_, options, ok = prompts.GetPending(p)
	if !ok || len(options) != 2 || options[1] != batch2bBeOffLine {
		t.Fatalf("second prompt options = %v ok=%v", options, ok)
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 2, 219) {
		t.Fatal("be-off pick not consumed")
	}
	if !fs.hasString(batch2bBeOffLine) {
		t.Errorf("be-off line missing: %v", fs.strings)
	}

	// Toggle-warnings opens the list directly.
	fs.ifaces = nil
	if !batch2b.batch2bDoomsayerToggleWarnings(&plugins.NpcInteractionEvent{Player: p}) ||
		!fs.opened(batch2bDoomsayerListID) {
		t.Errorf("toggle-warnings: ifaces=%v", fs.ifaces)
	}
}

func TestBatch2bDeathPlateauArea(t *testing.T) {
	batch2bHub(t, nil, WarningScreensPlugin)
	scheduled := batch2bCaptureSchedule()
	p, fs := batch2bTestPlayer(game.Location{X: 2835, Y: 3595, Z: 0})

	area := batch2b.batch2bDeathPlateauArea()
	p.SetArea(area)
	area.PostEnter(p)
	batch2bRunScheduled(t, scheduled, 1)
	if !fs.opened(581) || batch2bWarningState(p, 24) != 1 {
		t.Errorf("death plateau notice: ifaces=%v state=%d", fs.ifaces, batch2bWarningState(p, 24))
	}

	// Walked straight back out: nothing opens.
	p2, fs2 := batch2bTestPlayer(game.Location{X: 2835, Y: 3595, Z: 0})
	p2.SetArea(area)
	area.PostEnter(p2)
	p2.SetArea(nil)
	batch2bRunScheduled(t, scheduled, 1)
	if fs2.opened(581) {
		t.Errorf("notice opened after leaving: %v", fs2.ifaces)
	}
}

// --- AldarinCauldron / DairyBuffalo ---

func TestBatch2bAldarinCauldron(t *testing.T) {
	batch2bHub(t, nil, AldarinCauldronPlugin)
	scheduled := batch2bCaptureSchedule()
	p, fs := batch2bTestPlayer(game.Location{X: 1384, Y: 2915, Z: 0})

	// Another cauldron (Witch's Potion's) falls through.
	if batch2b.batch2bCauldronDrinkFrom(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 2024,
		Object: batch2bObject{id: 2024, loc: game.Location{X: 1384, Y: 2916}},
	}) {
		t.Fatal("foreign cauldron claimed")
	}

	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch2bCauldronID,
		Object: batch2bObject{id: batch2bCauldronID, loc: game.Location{X: 1384, Y: 2916}},
	}
	if !batch2b.batch2bCauldronDrinkFrom(event) {
		t.Fatal("aldarin cauldron not claimed")
	}
	batch2bRunScheduled(t, scheduled, 1)
	if !fs.hasString("give it a miss") {
		t.Errorf("cauldron line missing: %v", fs.strings)
	}

	// Moved meanwhile: no line.
	p2, fs2 := batch2bTestPlayer(game.Location{X: 1384, Y: 2915, Z: 0})
	batch2b.batch2bCauldronDrinkFrom(&plugins.ObjectInteractionEvent{
		Player: p2, ObjectID: batch2bCauldronID,
		Object: batch2bObject{id: batch2bCauldronID, loc: game.Location{X: 1384, Y: 2916}},
	})
	p2.SetLocation(game.Location{X: 1385, Y: 2915, Z: 0})
	batch2bRunScheduled(t, scheduled, 1)
	if fs2.hasString("give it a miss") {
		t.Errorf("line after moving: %v", fs2.strings)
	}
}

func TestBatch2bDairyBuffalo(t *testing.T) {
	var milked []*DairyBuffaloMilkedEvent
	answerer := plugins.Plugin{
		Name: "Batch2bMilkedCapture",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("dairy-buffalo:milked", func(payload any) {
				if e, ok := payload.(*DairyBuffaloMilkedEvent); ok {
					milked = append(milked, e)
				}
			})
		},
	}
	batch2bHub(t, []plugins.Plugin{answerer}, DairyBuffaloPlugin)
	scheduled := batch2bCaptureSchedule()
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})
	milk := func() bool {
		return batch2b.batch2bMilkBuffalo(&plugins.ObjectInteractionEvent{Player: p})
	}

	// No bucket: the dairy cow's line, claimed.
	if !milk() || !fs.hasMessage(batch2bNoBucketLine) {
		t.Fatalf("no-bucket: messages=%v", fs.messages)
	}

	// With a bucket: two ticks later it is milk, with
	// sound, spam line and the emit.
	p.Inventory().Adds(batch2bBucketID, 1)
	if !milk() {
		t.Fatal("milk not claimed")
	}
	batch2bRunScheduled(t, scheduled, batch2bMilkTicks)
	if p.Inventory().GetAmount(batch2bBucketID) != 0 ||
		p.Inventory().GetAmount(batch2bBucketOfMilkID) != 1 {
		t.Errorf("inventory: bucket=%d milk=%d",
			p.Inventory().GetAmount(batch2bBucketID),
			p.Inventory().GetAmount(batch2bBucketOfMilkID))
	}
	if len(fs.sounds) != 1 || fs.sounds[0] != batch2bMilkSound {
		t.Errorf("sounds = %v", fs.sounds)
	}
	if len(fs.typed) != 1 || fs.typed[0] != batch2bMilkedLine {
		t.Errorf("typed = %v", fs.typed)
	}
	if len(milked) != 1 || milked[0].Player != p {
		t.Errorf("milked emits = %v", milked)
	}

	// Moved meanwhile: bucket kept, no second emit. A
	// second click supersedes the first token.
	p.Inventory().Adds(batch2bBucketID, 1)
	milk()
	milk()
	p.SetLocation(game.Location{X: 3201, Y: 3200, Z: 0})
	batch2bRunScheduled(t, scheduled, batch2bMilkTicks)
	batch2bRunScheduled(t, scheduled, batch2bMilkTicks)
	if p.Inventory().GetAmount(batch2bBucketID) != 1 || len(milked) != 1 {
		t.Errorf("moved: bucket=%d milked=%d",
			p.Inventory().GetAmount(batch2bBucketID), len(milked))
	}
}

// --- MuseumEntrance ---

type batch2bMuseumHarness struct {
	complete    bool
	doorHandled bool
	doorOpens   int
	transcripts []*game.StartNamedRequest
}

func (h *batch2bMuseumHarness) answerer() plugins.Plugin {
	return plugins.Plugin{
		Name: "Batch2bMuseumAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("quest:is-complete", func(payload any) {
				if e, ok := payload.(*game.QuestStateRequest); ok {
					if e.Key != "the_dig_site" {
						panic("unexpected quest key " + e.Key)
					}
					e.Complete = h.complete
					e.Answered = true
				}
			})
			api.OnCustomEvent("door:open", func(payload any) {
				if e, ok := payload.(*doors.DoorOpenEvent); ok {
					h.doorOpens++
					e.Handled = h.doorHandled
				}
			})
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if e, ok := payload.(*game.StartNamedRequest); ok {
					h.transcripts = append(h.transcripts, e)
					e.Handled = true
				}
			})
		},
	}
}

func (h *batch2bMuseumHarness) lastVariant() string {
	if len(h.transcripts) == 0 {
		return ""
	}
	return h.transcripts[len(h.transcripts)-1].Variant
}

func batch2bMuseumToggle(p *game.Player, gateY int) *doors.DoorToggleEvent {
	return &doors.DoorToggleEvent{
		Player:   p,
		ObjectID: batch2bMuseumGateID,
		Object: batch2bObject{
			id: batch2bMuseumGateID, typ: 0,
			loc: game.Location{X: batch2bMuseumGateX, Y: gateY, Z: 0},
		},
	}
}

func TestBatch2bMuseumEntrance(t *testing.T) {
	h := &batch2bMuseumHarness{doorHandled: true}
	batch2bHub(t, []plugins.Plugin{h.answerer()}, MuseumEntrancePlugin)
	scheduled := batch2bCaptureSchedule()
	outside := game.Location{X: batch2bMuseumGateX, Y: batch2bMuseumOutsideY, Z: 0}
	p, _ := batch2bTestPlayer(outside)

	// Leaving is free: not claimed.
	p.SetLocation(game.Location{X: batch2bMuseumGateX, Y: batch2bMuseumInsideY, Z: 0})
	if e := batch2bMuseumToggle(p, batch2bMuseumInsideY); true {
		batch2b.batch2bMuseumUseGate(e)
		if e.Handled {
			t.Fatal("leaving claimed")
		}
	}
	p.SetLocation(outside)

	// Free world: the free-to-play dialogue, gate shut.
	e := batch2bMuseumToggle(p, batch2bMuseumOutsideY)
	batch2b.batch2bMuseumUseGate(e)
	if !e.Handled || h.lastVariant() != "standard-free-to-play-dialogue" || h.doorOpens != 0 {
		t.Errorf("f2p: handled=%v variant=%q opens=%d", e.Handled, h.lastVariant(), h.doorOpens)
	}

	// Members world, Dig Site incomplete.
	SetBatch2BMembersWorld(true)
	e = batch2bMuseumToggle(p, batch2bMuseumOutsideY)
	batch2b.batch2bMuseumUseGate(e)
	if h.lastVariant() != "museum-gate-dialogue-before-completing-the-dig-site" || h.doorOpens != 0 {
		t.Errorf("incomplete: variant=%q opens=%d", h.lastVariant(), h.doorOpens)
	}

	// Complete: first admission prompt; accepting opens
	// the gate and admits for this login once inside.
	h.complete = true
	e = batch2bMuseumToggle(p, batch2bMuseumOutsideY)
	batch2b.batch2bMuseumUseGate(e)
	if h.lastVariant() != "museum-gate-first-dialogue-after-login-with-the-dig-site-completed" {
		t.Fatalf("first admission variant = %q", h.lastVariant())
	}
	accept := &game.NpcDialogueActionEvent{
		Player: p, NPCID: batch2bMuseumGuardID, StepID: batch2bMuseumEnterStep,
	}
	batch2b.batch2bMuseumAccept(accept)
	if !accept.Handled || h.doorOpens != 1 {
		t.Fatalf("accept: handled=%v opens=%d", accept.Handled, h.doorOpens)
	}
	p.SetLocation(game.Location{X: batch2bMuseumGateX, Y: batch2bMuseumInsideY, Z: 0})
	batch2bRunScheduled(t, scheduled, 2)
	if !batch2b.museumAdmitted[p] {
		t.Fatal("not admitted after crossing")
	}

	// Admitted: straight through, no prompt.
	p.SetLocation(outside)
	transcripts := len(h.transcripts)
	e = batch2bMuseumToggle(p, batch2bMuseumOutsideY)
	batch2b.batch2bMuseumUseGate(e)
	if h.doorOpens != 2 || len(h.transcripts) != transcripts {
		t.Errorf("admitted entry: opens=%d transcripts %d->%d",
			h.doorOpens, transcripts, len(h.transcripts))
	}
	batch2bRunScheduled(t, scheduled, 2) // still outside: admission kept from before

	// Logout clears admission and pending.
	batch2b.batch2bMuseumLogout(&plugins.PlayerLogoutEvent{Player: p, Username: "batch2b"})
	if batch2b.museumAdmitted[p] {
		t.Error("admission survived logout")
	}

	// A gate elsewhere is not ours.
	e = batch2bMuseumToggle(p, batch2bMuseumOutsideY)
	e.Object = batch2bObject{id: batch2bMuseumGateID, loc: game.Location{X: 3200, Y: 3200}}
	batch2b.batch2bMuseumUseGate(e)
	if e.Handled {
		t.Error("foreign gate claimed")
	}
}

// --- ZanarisMarket ---

func TestBatch2bZanarisMarket(t *testing.T) {
	var transcripts []*game.StartNamedRequest
	doorHandled := true
	doorOpens := 0
	answerer := plugins.Plugin{
		Name: "Batch2bZanarisAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("npc-dialogue:start", func(payload any) {
				if e, ok := payload.(*game.StartNamedRequest); ok {
					transcripts = append(transcripts, e)
					e.Handled = true
				}
			})
			api.OnCustomEvent("door:open", func(payload any) {
				if e, ok := payload.(*doors.DoorOpenEvent); ok {
					doorOpens++
					e.Handled = doorHandled
				}
			})
		},
	}
	batch2bHub(t, []plugins.Plugin{answerer}, ZanarisMarketPlugin)

	// Door at (100,100) facing east: from its tile the
	// crossing heads east into the market; from (101,100)
	// it heads back west out.
	door := batch2bObject{id: batch2bMagicDoor2ID, typ: 0, face: 2,
		loc: game.Location{X: 100, Y: 100, Z: 0}}
	p, _ := batch2bTestPlayer(game.Location{X: 100, Y: 100, Z: 0})
	toggle := func(id int, object plugins.GameObject) *doors.DoorToggleEvent {
		e := &doors.DoorToggleEvent{Player: p, ObjectID: id, Object: object}
		batch2b.batch2bZanarisCheckFee(e)
		return e
	}

	// Open leaves are claimed outright.
	if e := toggle(batch2bMagicDoor3ID, door); !e.Handled {
		t.Error("open leaf not claimed")
	}
	// Leaving is free.
	p.SetLocation(game.Location{X: 101, Y: 100, Z: 0})
	if e := toggle(batch2bMagicDoor2ID, door); e.Handled {
		t.Error("leaving claimed")
	}
	p.SetLocation(game.Location{X: 100, Y: 100, Z: 0})

	// Entering: claimed, toll transcript with the sack
	// step filtered out.
	if e := toggle(batch2bMagicDoor2ID, door); !e.Handled {
		t.Fatal("entering not claimed")
	}
	if len(transcripts) != 1 || transcripts[0].Variant != batch2bZanarisDoorDialogue ||
		transcripts[0].NPCID != batch2bGatekeeperID {
		t.Fatalf("transcripts = %+v", transcripts)
	}
	kept := transcripts[0].Select([]definition.DialogueStep{
		{ID: batch2bZanarisSackStep}, {ID: "other"},
	})
	if len(kept) != 1 || kept[0].ID != "other" {
		t.Errorf("sack filter kept %v", kept)
	}

	// Conditions follow the diamond.
	condition := func(step string) *bool {
		return batch2b.batch2bZanarisFeeCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: batch2bGatekeeperID,
			},
			StepID: step,
		})
	}
	if got := condition(batch2bZanarisHasDiamond); got == nil || *got {
		t.Errorf("has-diamond without diamond = %v", got)
	}
	if got := condition(batch2bZanarisNoDiamond); got == nil || !*got {
		t.Errorf("no-diamond without diamond = %v", got)
	}
	p.Inventory().Adds(batch2bDiamondID, 1)
	if got := condition(batch2bZanarisHasDiamond); got == nil || !*got {
		t.Errorf("has-diamond with diamond = %v", got)
	}

	// Pay: door opens, one diamond charged.
	pay := &game.NpcDialogueActionEvent{
		Player: p, NPCID: batch2bGatekeeperID, StepID: batch2bZanarisPayStep,
	}
	batch2b.batch2bZanarisPayAndEnter(pay)
	if !pay.Handled || doorOpens != 1 || p.Inventory().GetAmount(batch2bDiamondID) != 0 {
		t.Errorf("pay: handled=%v opens=%d diamonds=%d",
			pay.Handled, doorOpens, p.Inventory().GetAmount(batch2bDiamondID))
	}

	// Door refuses: diamond kept.
	doorHandled = false
	p.Inventory().Adds(batch2bDiamondID, 1)
	toggle(batch2bMagicDoor2ID, door)
	batch2b.batch2bZanarisPayAndEnter(&game.NpcDialogueActionEvent{
		Player: p, NPCID: batch2bGatekeeperID, StepID: batch2bZanarisPayStep,
	})
	if p.Inventory().GetAmount(batch2bDiamondID) != 1 {
		t.Errorf("diamond charged on refused open: %d",
			p.Inventory().GetAmount(batch2bDiamondID))
	}

	// Walked off the approach: no open, no charge.
	doorHandled = true
	toggle(batch2bMagicDoor2ID, door)
	p.SetLocation(game.Location{X: 99, Y: 100, Z: 0})
	opens := doorOpens
	batch2b.batch2bZanarisPayAndEnter(&game.NpcDialogueActionEvent{
		Player: p, NPCID: batch2bGatekeeperID, StepID: batch2bZanarisPayStep,
	})
	if doorOpens != opens || p.Inventory().GetAmount(batch2bDiamondID) != 1 {
		t.Errorf("pay from wrong tile: opens %d->%d diamonds=%d",
			opens, doorOpens, p.Inventory().GetAmount(batch2bDiamondID))
	}
}

// --- FossilBoneMachine ---

func TestBatch2bFossilBoneMachine(t *testing.T) {
	_, _, tasks, _ := batch2bHub(t, nil, FossilBoneMachinePlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3200, Y: 3200})
	machine := batch2bObject{id: batch2bBoneGrinderID, typ: 10,
		loc: game.Location{X: 3201, Y: 3200, Z: 0}}
	use := func(itemID, slot int) bool {
		return batch2b.batch2bUseBoneOnMachine(&plugins.ItemOnObjectEvent{
			Player: p, Object: machine, ObjectID: batch2bBoneGrinderID,
			ItemID: itemID, ItemSlot: slot,
		})
	}

	// Wrong item / wrong machine fall through.
	if use(995, 0) {
		t.Error("coins on machine claimed")
	}
	if batch2b.batch2bUseBoneOnMachine(&plugins.ItemOnObjectEvent{
		Player: p, Object: machine, ObjectID: 12345, ItemID: 21547, ItemSlot: 0,
	}) {
		t.Error("bone on foreign object claimed")
	}

	// Two small bones and a medium: only the clicked size
	// feeds, one every two ticks, 500 XP each.
	p.Inventory().Adds(21547, 1)
	p.Inventory().Adds(21547, 1)
	p.Inventory().Adds(21549, 1)
	if !use(21547, 0) {
		t.Fatal("bone use not claimed")
	}
	if p.GetSkill() == nil {
		t.Fatal("skill slot not taken")
	}
	tick := func(n int) {
		for i := 0; i < n; i++ {
			tasks.Process(int64(i + 1))
		}
	}
	tick(1) // feed
	if !fs.hasMessage("You feed the bone into the machine.") {
		t.Errorf("feed message missing: %v", fs.messages)
	}
	if len(fs.objectAnims) == 0 || fs.objectAnims[0] != batch2bMachineActiveSeq {
		t.Errorf("machine anims = %v", fs.objectAnims)
	}
	tick(1) // first bone ground
	if got := p.Skills().Experience(game.SkillPrayer); got != 500 {
		t.Errorf("prayer xp = %d, want 500", got)
	}
	tick(2) // second bone fed and ground
	if got := p.Skills().Experience(game.SkillPrayer); got != 1000 {
		t.Errorf("prayer xp = %d, want 1000", got)
	}
	tick(2) // batch ends: medium untouched, slot cleared
	if p.Inventory().GetAmount(21547) != 0 || p.Inventory().GetAmount(21549) != 1 {
		t.Errorf("bones left: small=%d medium=%d",
			p.Inventory().GetAmount(21547), p.Inventory().GetAmount(21549))
	}
	if p.GetSkill() != nil {
		t.Error("skill slot not cleared at batch end")
	}
	if last := fs.objectAnims[len(fs.objectAnims)-1]; last != batch2bMachineIdleSeq {
		t.Errorf("last machine anim = %d, want idle %d", last, batch2bMachineIdleSeq)
	}

	// Slot mismatch: claimed, nothing feeds.
	if !use(21549, 0) {
		t.Error("slot-mismatch use not claimed")
	}
	tick(2)
	if got := p.Skills().Experience(game.SkillPrayer); got != 1000 {
		t.Errorf("xp after slot mismatch = %d", got)
	}

	// Cancelling mid-batch stops the machine.
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == 21549 {
			slot = i
		}
	}
	if !use(21549, slot) {
		t.Fatal("medium bone use not claimed")
	}
	tick(1)
	p.Skills().StopSkillable()
	tick(2)
	if got := p.Skills().Experience(game.SkillPrayer); got != 1000 {
		t.Errorf("xp after cancel = %d, want 1000", got)
	}
	if p.Inventory().GetAmount(21549) != 1 {
		t.Error("medium bone consumed after cancel")
	}
}

// --- DarkmeyerWall ---

func TestBatch2bDarkmeyerWall(t *testing.T) {
	var attached []*DarkmeyerRopeAttachedEvent
	answerer := plugins.Plugin{
		Name: "Batch2bRopeCapture",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("darkmeyer-wall:rope-attached", func(payload any) {
				if e, ok := payload.(*DarkmeyerRopeAttachedEvent); ok {
					attached = append(attached, e)
				}
			})
		},
	}
	batch2bHub(t, []plugins.Plugin{answerer}, DarkmeyerWallPlugin)
	p, fs := batch2bTestPlayer(game.Location{X: 3667, Y: 3375, Z: 0})
	const longRopeID = 24790
	attach := func(objectID, slot int) bool {
		return batch2b.batch2bAttachRope(&plugins.ItemOnObjectEvent{
			Player: p, ObjectID: objectID, ItemID: longRopeID, ItemSlot: slot,
			Object: batch2bObject{id: objectID, loc: p.Location()},
		})
	}

	// A wall that is not Darkmeyer's falls through.
	p.Inventory().Adds(longRopeID, 1)
	if attach(12345, 0) {
		t.Error("foreign wall claimed")
	}

	// Inner wall: rope consumed, bit set, varbit sent,
	// event emitted, statement shown.
	if !attach(39542, 0) {
		t.Fatal("inner attach not claimed")
	}
	if p.Inventory().GetAmount(longRopeID) != 0 || batch2bRopes(p) != 1 ||
		fs.varbits[10449] != 1 {
		t.Errorf("inner: ropes left=%d attr=%d varbit=%d",
			p.Inventory().GetAmount(longRopeID), batch2bRopes(p), fs.varbits[10449])
	}
	if len(attached) != 1 || attached[0].Wall != "inner" || attached[0].Player != p {
		t.Errorf("attached emits = %+v", attached)
	}
	if !fs.hasString(batch2bRopeAttached) {
		t.Errorf("attach statement missing: %v", fs.strings)
	}

	// Already roped: falls through, second rope kept.
	p.Inventory().Adds(longRopeID, 1)
	if attach(39542, 0) {
		t.Error("roped wall claimed")
	}
	if p.Inventory().GetAmount(longRopeID) != 1 {
		t.Error("rope consumed on roped wall")
	}

	// Outer wall takes the second bit.
	if !attach(39541, 0) {
		t.Fatal("outer attach not claimed")
	}
	if batch2bRopes(p) != 3 || fs.varbits[10450] != 1 ||
		len(attached) != 2 || attached[1].Wall != "outer" {
		t.Errorf("outer: attr=%d varbit=%d emits=%+v",
			batch2bRopes(p), fs.varbits[10450], attached)
	}

	// Login restores both varbits.
	fs.varbits = map[int]int{}
	batch2b.batch2bRestoreWalls(&plugins.PlayerLoginEvent{Player: p, Username: "batch2b"})
	if fs.varbits[10449] != 1 || fs.varbits[10450] != 1 {
		t.Errorf("restored varbits = %v", fs.varbits)
	}

	// Rope no longer in the used slot: claimed, kept.
	p2, _ := batch2bTestPlayer(game.Location{X: 3667, Y: 3375, Z: 0})
	p2.Inventory().Adds(longRopeID, 1)
	claimed := batch2b.batch2bAttachRope(&plugins.ItemOnObjectEvent{
		Player: p2, ObjectID: 39542, ItemID: longRopeID, ItemSlot: 5,
		Object: batch2bObject{id: 39542, loc: p2.Location()},
	})
	if !claimed || p2.Inventory().GetAmount(longRopeID) != 1 || batch2bRopes(p2) != 0 {
		t.Errorf("slot mismatch: claimed=%v ropes=%d attr=%d",
			claimed, p2.Inventory().GetAmount(longRopeID), batch2bRopes(p2))
	}
}
