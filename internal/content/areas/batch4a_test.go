package areas

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// batch4aPromptCapture records multi-chatbox prompts and
// answers them by option index.
type batch4aPromptCapture struct {
	titles    []string
	labels    []string
	callbacks []plugins.PromptCallback
}

func (capture *batch4aPromptCapture) install(s *state) {
	s.prompt = func(_ *game.Player, title string, pairs ...any) bool {
		capture.titles = append(capture.titles, title)
		capture.labels = nil
		capture.callbacks = nil
		for i := 0; i+1 < len(pairs); i += 2 {
			capture.labels = append(capture.labels, pairs[i].(string))
			capture.callbacks = append(capture.callbacks, pairs[i+1].(plugins.PromptCallback))
		}
		return true
	}
}

func (capture *batch4aPromptCapture) choose(t *testing.T, p *game.Player, index int) {
	t.Helper()
	if index < 0 || index >= len(capture.callbacks) {
		t.Fatalf("prompt option %d of %v", index, capture.labels)
	}
	capture.callbacks[index](p, index, capture.labels[index])
}

func batch4aTestCtx() (*batch4aCtx, *batch4aPromptCapture) {
	s := testState()
	s.tasks = game.NewTaskManager()
	capture := &batch4aPromptCapture{}
	capture.install(s)
	return newBatch4aCtx(s), capture
}

func batch4aAdvanceTasks(s *state, ticks int) {
	for cycle := int64(1); cycle <= int64(ticks); cycle++ {
		s.tasks.Process(cycle)
	}
}

func batch4aHasMessage(sess *fakeSession, want string) bool {
	for _, message := range sess.messages {
		if strings.Contains(message, want) {
			return true
		}
	}
	return false
}

func batch4aLastVarbit(sess *fakeSession, id int) (int, bool) {
	for i := len(sess.varbits) - 1; i >= 0; i-- {
		if sess.varbits[i][0] == id {
			return sess.varbits[i][1], true
		}
	}
	return 0, false
}

func TestRevenantCavesFeePromptEnterAndExit(t *testing.T) {
	c, capture := batch4aTestCtx()
	p, sess := newPlayer(game.Location{X: 3073, Y: 3653})
	p.Inventory().Adds(coinsID, 60_000)
	p.Bank(0).Adds(coinsID, 50_000)

	enter := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 3073, Y: 3654}}
	if !c.revEnter(enter) {
		t.Fatal("cavern enter refused")
	}
	p.GetDialogueManager().Advance() // item box -> fee prompt
	if len(capture.titles) != 1 || capture.titles[0] != "Pay 100,000 coins Entry Fee?" {
		t.Fatalf("prompt titles = %v", capture.titles)
	}
	capture.choose(t, p, 1) // Yes, don't ask again.
	if p.Location() != (game.Location{X: 3197, Y: 10056}) {
		t.Fatalf("entered to %v", p.Location())
	}
	if !revFeePaid(p) || !attrBool(p, revFeeAutoAttr) {
		t.Fatal("fee/auto attributes not set")
	}
	if p.Inventory().GetAmount(coinsID) != 0 || p.Bank(0).GetAmount(coinsID) != 10_000 {
		t.Fatalf("coins inv=%d bank=%d", p.Inventory().GetAmount(coinsID),
			p.Bank(0).GetAmount(coinsID))
	}
	if !batch4aHasMessage(sess, "taken from your inventory and bank") ||
		!batch4aHasMessage(sess, revEnterMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Southern stairs exit, a tick later.
	exit := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 3218, Y: 10058}}
	if !c.revExit(exit) {
		t.Fatal("stairs exit refused")
	}
	batch4aAdvanceTasks(c.state, 1)
	if p.Location() != (game.Location{X: 3102, Y: 3655}) ||
		!batch4aHasMessage(sess, revExitMessage) {
		t.Fatalf("exited to %v, messages %v", p.Location(), sess.messages)
	}

	// Already paid: message, then in a tick later, no charge.
	if !c.revEnter(enter) {
		t.Fatal("paid re-enter refused")
	}
	if !batch4aHasMessage(sess, "already paid the Revenant Entry Fee") {
		t.Fatalf("messages = %v", sess.messages)
	}
	batch4aAdvanceTasks(c.state, 1)
	if p.Location() != (game.Location{X: 3197, Y: 10056}) {
		t.Fatalf("paid re-enter to %v", p.Location())
	}

	// Auto-pay without the coins refuses in place; a foreign
	// cavern tile falls through.
	broke, brokeSess := newPlayer(game.Location{X: 3073, Y: 3653})
	broke.SetAttribute(revFeeAutoAttr, true)
	broke.Inventory().Adds(coinsID, 10)
	if !c.revEnter(&plugins.ObjectInteractionEvent{
		Player: broke, Location: game.Location{X: 3073, Y: 3654}}) {
		t.Fatal("broke enter not claimed")
	}
	if broke.Location().Y != 3653 ||
		!batch4aHasMessage(brokeSess, "don't have enough coins") {
		t.Fatalf("broke at %v, messages %v", broke.Location(), brokeSess.messages)
	}
	if c.revEnter(&plugins.ObjectInteractionEvent{
		Player: broke, Location: game.Location{X: 3200, Y: 3200}}) {
		t.Fatal("foreign cavern claimed")
	}
}

func TestRevenantCavesCreviceWarning(t *testing.T) {
	c, capture := batch4aTestCtx()
	p, sess := newPlayer(game.Location{X: 3067, Y: 3741})
	crevice := &plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 3067, Y: 3740}}
	if !c.revEnter(crevice) {
		t.Fatal("crevice enter refused")
	}
	if len(sess.interfaces) != 1 || sess.interfaces[0] != revCreviceWarning {
		t.Fatalf("interfaces = %v", sess.interfaces)
	}
	if value, _ := batch4aLastVarbit(sess, batch4aBusyVarbit); value != 1 {
		t.Fatalf("busy varbit = %d", value)
	}

	click := func(child int) *plugins.InterfaceActionClickEvent {
		event := &plugins.InterfaceActionClickEvent{
			Player: p, GroupID: revCreviceWarning, HasGroupID: true,
			ChildID: child, HasChildID: true,
		}
		c.revCreviceWarningClick(event)
		return event
	}
	// Don't-ask toggles the warned flag and its varbit.
	if event := click(revWarningDontAsk); !event.Handled ||
		!attrBool(p, revCreviceWarnedAttr) {
		t.Fatal("dont-ask did not set warned")
	}
	if value, _ := batch4aLastVarbit(sess, revCreviceWarnedVB); value != 1 {
		t.Fatalf("warned varbit = %d", value)
	}
	click(revWarningDontAsk)
	if attrBool(p, revCreviceWarnedAttr) {
		t.Fatal("dont-ask did not toggle warned off")
	}
	// Jump: warned, warning closed, fee prompt; No stays out.
	click(revWarningJump)
	if !attrBool(p, revCreviceWarnedAttr) || sess.closed == 0 {
		t.Fatal("jump did not warn/close")
	}
	p.GetDialogueManager().Advance()
	capture.choose(t, p, 2) // No.
	if p.Location().Y != 3741 {
		t.Fatalf("jumped without paying to %v", p.Location())
	}
	if value, _ := batch4aLastVarbit(sess, batch4aBusyVarbit); value != 0 {
		t.Fatalf("busy after No = %d", value)
	}
	// Warned now: the crevice goes straight to the fee box.
	if !c.revEnter(crevice) || len(sess.interfaces) != 1 {
		t.Fatalf("warned crevice interfaces = %v", sess.interfaces)
	}

	// Stay closes; the closed event clears busy.
	other, otherSess := newPlayer(game.Location{X: 3067, Y: 3741})
	c.revEnter(&plugins.ObjectInteractionEvent{
		Player: other, Location: game.Location{X: 3067, Y: 3740}})
	c.revCreviceWarningClick(&plugins.InterfaceActionClickEvent{
		Player: other, GroupID: revCreviceWarning, HasGroupID: true,
		ChildID: revWarningStay, HasChildID: true,
	})
	if otherSess.closed == 0 {
		t.Fatal("stay did not close the warning")
	}
	c.revWarningClosed(game.InterfaceClosedEvent{
		Player: other, InterfaceID: revCreviceWarning})
	if value, _ := batch4aLastVarbit(otherSess, batch4aBusyVarbit); value != 0 {
		t.Fatalf("busy after close = %d", value)
	}

	// Singles-plus varbit on area enter/leave.
	if !revInCaves(game.Location{X: 3200, Y: 10100}) ||
		revInCaves(game.Location{X: 3200, Y: 3200}) {
		t.Fatal("caves bounds wrong")
	}
	area := c.revCavesArea()
	area.PostEnter(p)
	if value, _ := batch4aLastVarbit(sess, revSinglesPlusVB); value != 1 {
		t.Fatalf("singles-plus on enter = %d", value)
	}
	area.PostLeave(p, false)
	if value, _ := batch4aLastVarbit(sess, revSinglesPlusVB); value != 0 {
		t.Fatalf("singles-plus on leave = %d", value)
	}
}

func TestRevenantCavesScrollConfigAndLevelBlock(t *testing.T) {
	c, capture := batch4aTestCtx()
	p, sess := newPlayer(game.Location{X: 3222, Y: 3218})
	p.Inventory().Adds(revScrollID, 1)

	// Config: middle entrance, saved + varbit + item box.
	if !c.revScrollConfig(&plugins.PluginItemActionEvent{Player: p, Slot: 0}) {
		t.Fatal("config refused")
	}
	if capture.titles[len(capture.titles)-1] != "Select a teleport location" {
		t.Fatalf("config prompt = %v", capture.titles)
	}
	capture.choose(t, p, 1)
	if attrInt(p, revScrollLocationAtt) != 1 {
		t.Fatalf("scroll location = %v", p.GetAttribute(revScrollLocationAtt))
	}
	if value, _ := batch4aLastVarbit(sess, revScrollLocationVB); value != 1 {
		t.Fatalf("scroll location varbit = %d", value)
	}
	p.GetDialogueManager().Advance() // item box -> busy cleared
	if value, _ := batch4aLastVarbit(sess, batch4aBusyVarbit); value != 0 {
		t.Fatalf("busy after config = %d", value)
	}
	// Login re-sends the saved state.
	sess.varbits = nil
	p.SetAttribute(revCreviceWarnedAttr, true)
	c.revLogin(&plugins.PlayerLoginEvent{Player: p})
	if value, _ := batch4aLastVarbit(sess, revScrollLocationVB); value != 1 {
		t.Fatalf("login scroll varbit = %d", value)
	}
	if value, _ := batch4aLastVarbit(sess, revCreviceWarnedVB); value != 1 {
		t.Fatalf("login warned varbit = %d", value)
	}

	// Left-click asks about the configured (middle) entrance.
	c.revScrollTeleport(&plugins.PluginItemActionEvent{Player: p, Slot: 0})
	if capture.titles[len(capture.titles)-1] != "Teleport to deep Wilderness?" {
		t.Fatalf("teleport prompt = %v", capture.titles)
	}
	capture.choose(t, p, 1) // No, I want to stay here.
	if p.Inventory().GetAmount(revScrollID) != 1 {
		t.Fatal("scroll spent on No")
	}

	// Deep Wilderness: the level block refuses, scroll kept.
	p.SetLocation(game.Location{X: 3128, Y: 3832})
	c.revScrollTeleport(&plugins.PluginItemActionEvent{Player: p, Slot: 0})
	capture.choose(t, p, 0) // Yes, teleport me now.
	if !batch4aHasMessage(sess, "mysterious force blocks your teleport") ||
		!batch4aHasMessage(sess, "can't use this teleport after level 20") {
		t.Fatalf("level-block messages = %v", sess.messages)
	}
	if p.Inventory().GetAmount(revScrollID) != 1 ||
		p.Location() != (game.Location{X: 3128, Y: 3832}) {
		t.Fatal("level block moved or spent")
	}
	if value, _ := batch4aLastVarbit(sess, batch4aBusyVarbit); value != 0 {
		t.Fatalf("busy after level block = %d", value)
	}

	// Southern sub-option from safety: spends and lands.
	p.SetLocation(game.Location{X: 3222, Y: 3218})
	game.SetTeleportTaskSubmit(c.tasks.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })
	c.revScrollTeleport(&plugins.PluginItemActionEvent{
		Player: p, Slot: 0, SubOpID: 3})
	if capture.titles[len(capture.titles)-1] != "Teleport to the Wilderness?" {
		t.Fatalf("southern prompt = %v", capture.titles)
	}
	capture.choose(t, p, 0)
	if p.Inventory().GetAmount(revScrollID) != 0 {
		t.Fatal("scroll not spent")
	}
	batch4aAdvanceTasks(c.state, 3)
	if p.Location() != (game.Location{X: 3080, Y: 3655}) {
		t.Fatalf("landed at %v", p.Location())
	}
}

func TestRevenantCavesDeathFeeLoss(t *testing.T) {
	c, _ := batch4aTestCtx()
	c.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	killer, _ := newPlayer(game.Location{X: 3200, Y: 10100})
	killer.Username = "killer"

	// Killed by a player in the caves: fee lost to the killer.
	victim, sess := newPlayer(game.Location{X: 3200, Y: 10100})
	victim.SetAttribute(revFeePaidAttr, true)
	c.revOnDeath(&plugins.PlayerDeathEvent{Player: victim, Killer: killer})
	if revFeePaid(victim) {
		t.Fatal("fee kept after caves PvP death")
	}
	if !batch4aHasMessage(sess, "lost your entry fee") {
		t.Fatalf("messages = %v", sess.messages)
	}
	items := c.ground.Items()
	if len(items) != 1 || items[0].ItemID != coinsID ||
		items[0].Amount != revFee || items[0].Owner != "killer" {
		t.Fatalf("fee drop = %+v", items)
	}

	// Dying in the caves without a player killer still loses it.
	solo, _ := newPlayer(game.Location{X: 3200, Y: 10100})
	solo.SetAttribute(revFeePaidAttr, true)
	c.revOnDeath(&plugins.PlayerDeathEvent{Player: solo})
	if revFeePaid(solo) || len(c.ground.Items()) != 1 {
		t.Fatal("solo caves death kept the fee or dropped coins")
	}

	// Killed by a player in the Wilderness proper: lost too.
	wild, _ := newPlayer(game.Location{X: 3150, Y: 3650})
	wild.SetAttribute(revFeePaidAttr, true)
	c.revOnDeath(&plugins.PlayerDeathEvent{Player: wild, Killer: killer})
	if revFeePaid(wild) || len(c.ground.Items()) != 2 {
		t.Fatal("wilderness PvP death kept the fee")
	}

	// Death outside the Wilderness keeps the fee.
	safe, _ := newPlayer(game.Location{X: 3222, Y: 3218})
	safe.SetAttribute(revFeePaidAttr, true)
	c.revOnDeath(&plugins.PlayerDeathEvent{Player: safe, Killer: killer})
	if !revFeePaid(safe) {
		t.Fatal("fee lost outside the Wilderness")
	}
}

func TestWildernessObeliskActivatePadTeleportAndTeleblock(t *testing.T) {
	c, _ := batch4aTestCtx()
	c.rand = func() float64 { return 0.99 } // destination: level 50, last pad tile
	objects := newFakeObjects()
	c.objects = objects

	activator, sess := newPlayer(game.Location{X: 3156, Y: 3620})
	traveller, _ := newPlayer(game.Location{X: 3155, Y: 3619})
	blocked, blockedSess := newPlayer(game.Location{X: 3157, Y: 3621})
	game.TeleBlockApply(blocked, "caster")
	bystander, _ := newPlayer(game.Location{X: 3160, Y: 3620})
	c.players = func() []*game.Player {
		return []*game.Player{activator, traveller, blocked, bystander}
	}

	event := &plugins.ObjectInteractionEvent{
		Player: activator, ObjectID: obelisks[0].id,
		Location: obelisks[0].corner,
	}
	if !c.obeliskActivateOption(event) {
		t.Fatal("activate refused")
	}
	if len(objects.registered) != 4 {
		t.Fatalf("glowing stones registered = %d", len(objects.registered))
	}
	for _, stone := range objects.registered {
		if stone.ID() != obeliskGlowingID {
			t.Fatalf("stone id = %d, want glowing", stone.ID())
		}
	}
	glow := 0
	for _, sound := range sess.sounds {
		if sound == obeliskGlowSound {
			glow++
		}
	}
	if glow != obeliskGlowSounds {
		t.Fatalf("glow sounds = %d", glow)
	}
	// Already going: a second activation is refused.
	if c.obeliskActivate(activator, 0, 1, false) {
		t.Fatal("second activation accepted")
	}

	batch4aAdvanceTasks(c.state, obeliskTeleportAt)
	landing := game.Location{X: 3308, Y: 3917}
	if activator.Location() != landing || traveller.Location() != landing {
		t.Fatalf("landed activator %v traveller %v, want %v",
			activator.Location(), traveller.Location(), landing)
	}
	if blocked.Location() != (game.Location{X: 3157, Y: 3621}) ||
		!batch4aHasMessage(blockedSess, "teleport block has been cast on you") {
		t.Fatalf("blocked at %v, messages %v", blocked.Location(), blockedSess.messages)
	}
	if bystander.Location() != (game.Location{X: 3160, Y: 3620}) {
		t.Fatalf("bystander moved to %v", bystander.Location())
	}
	if !batch4aHasMessage(sess, obeliskRandomMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}
	reverted := 0
	for _, stone := range objects.registered {
		if stone.ID() == obelisks[0].id {
			reverted++
		}
	}
	if reverted != 4 || len(c.active) != 0 {
		t.Fatalf("reverted stones = %d, active = %v", reverted, c.active)
	}

	// Shutdown reset: stones back, activation ended, no travel.
	activator.SetLocation(game.Location{X: 3156, Y: 3620})
	if !c.obeliskActivate(activator, 0, 1, false) {
		t.Fatal("re-activate refused")
	}
	c.obeliskResetActive()
	if len(c.active) != 0 {
		t.Fatal("reset left an activation going")
	}
	batch4aAdvanceTasks(c.state, obeliskTeleportAt)
	if activator.Location() != (game.Location{X: 3156, Y: 3620}) {
		t.Fatalf("reset activation teleported to %v", activator.Location())
	}
}

func TestWildernessObeliskSetDestinationDiaryGateAndMenuChoice(t *testing.T) {
	c, _ := batch4aTestCtx()
	diaryOK := false
	c.emit = func(name string, payload any) {
		if name == game.TeleportLandedEventName {
			return
		}
		if name != "diary:is-reward-claimed" {
			t.Errorf("emitted %q", name)
			return
		}
		req := payload.(*diaryRewardClaimedRequest)
		if req.Diary != "wilderness" || req.Tier != "hard" {
			t.Errorf("diary query = %+v", req)
		}
		req.Claimed = diaryOK
	}
	p, sess := newPlayer(game.Location{X: 3156, Y: 3620})
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: obelisks[0].id, Location: obelisks[0].corner,
	}

	// Without the hard diary both options refuse with the line.
	if !c.obeliskSetDestination(event) ||
		!batch4aHasMessage(sess, obeliskNeedsDiary) ||
		attrBool(p, obeliskMenuAttr) || p.GetInterfaceId() != -1 {
		t.Fatalf("diary gate: menu=%v iface=%d messages=%v",
			p.GetAttribute(obeliskMenuAttr), p.GetInterfaceId(), sess.messages)
	}
	if !c.obeliskTeleportToDestination(event) {
		t.Fatal("teleport-to-destination not claimed")
	}

	// With it, Set Destination opens menu 187.
	diaryOK = true
	if !c.obeliskSetDestination(event) {
		t.Fatal("set destination refused")
	}
	if !attrBool(p, obeliskMenuAttr) || p.GetInterfaceId() != obeliskMenuInterface {
		t.Fatalf("menu attr=%v iface=%d", p.GetAttribute(obeliskMenuAttr),
			p.GetInterfaceId())
	}
	// Menu choice sub 2 saves choice 3 and closes the menu.
	choice := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: obeliskMenuInterface, HasGroupID: true,
		ChildID: obeliskMenuChoices, HasChildID: true, Action: 2,
	}
	c.obeliskChooseDestination(choice)
	if !choice.Handled || obeliskSavedChoice(p) != 3 {
		t.Fatalf("choice handled=%v saved=%d", choice.Handled, obeliskSavedChoice(p))
	}
	if attrBool(p, obeliskMenuAttr) || p.GetInterfaceId() != -1 {
		t.Fatal("menu not closed after choice")
	}

	// Teleport to Destination goes to the set (level 27) pad.
	if !c.obeliskTeleportToDestination(event) {
		t.Fatal("teleport to destination refused")
	}
	batch4aAdvanceTasks(c.state, obeliskTeleportAt)
	if p.Location() != (game.Location{X: 3034, Y: 3731}) {
		t.Fatalf("landed at %v", p.Location())
	}
	if !batch4aHasMessage(sess, obeliskChosenMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}

	// Diary done but nothing set; a stray stone falls through.
	unset, unsetSess := newPlayer(game.Location{X: 3156, Y: 3620})
	unsetEvent := &plugins.ObjectInteractionEvent{
		Player: unset, ObjectID: obelisks[0].id, Location: obelisks[0].corner,
	}
	if !c.obeliskTeleportToDestination(unsetEvent) ||
		!batch4aHasMessage(unsetSess, obeliskNoDestination) {
		t.Fatalf("unset messages = %v", unsetSess.messages)
	}
	if c.obeliskSetDestination(&plugins.ObjectInteractionEvent{
		Player: unset, ObjectID: obelisks[0].id,
		Location: game.Location{X: 3200, Y: 3200}}) {
		t.Fatal("stray obelisk stone claimed")
	}
}

// batch4aSession adds the close/display sender extensions
// the fake session lacks.
type batch4aSession struct {
	*fakeSession
	closedSubs []int
	displays   []int
}

func (s *batch4aSession) CloseSubInterface(uid int) {
	s.closedSubs = append(s.closedSubs, uid)
}

func (s *batch4aSession) SendInterfaceDisplayState(uid int, _ bool) {
	s.displays = append(s.displays, uid)
}

func TestWildernessObeliskHouseWarningEnter(t *testing.T) {
	c, _ := batch4aTestCtx()
	c.house = obeliskHouseIDs{loc: 31554, warning: 475, warningVarbit: 9999, seq: 8888}
	c.houseDone = true
	c.emit = func(name string, payload any) {
		switch req := payload.(type) {
		case *diaryRewardClaimedRequest:
			req.Claimed = true
		}
	}
	p, fake := newPlayer(game.Location{X: 2600, Y: 2600})
	sess := &batch4aSession{fakeSession: fake}
	p.Session = sess
	p.SetAttribute(obeliskDestinationAttr, 1)
	houseEvent := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 31554, Location: game.Location{X: 2601, Y: 2600},
	}

	// Activate asks on the warning screen first.
	if !c.obeliskActivateOption(houseEvent) {
		t.Fatal("house activate refused")
	}
	if p.GetInterfaceId() != 475 {
		t.Fatalf("warning interface = %d", p.GetInterfaceId())
	}
	if value, _ := batch4aLastVarbit(fake, 9999); value != obeliskHouseWarningValue {
		t.Fatalf("warning varbit = %d", value)
	}
	if fake.strings[(475<<16)|obeliskHouseMessage] != obeliskHouseWarningText {
		t.Fatalf("warning text = %q", fake.strings[(475<<16)|obeliskHouseMessage])
	}
	if len(sess.displays) != 1 {
		t.Fatalf("toggle display sends = %v", sess.displays)
	}
	// "Don't go" (sub 0) closes and stays in the house.
	dontGo := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: 475, HasGroupID: true,
		ChildID: obeliskHouseButtons, HasChildID: true, Action: 0,
	}
	c.obeliskChooseDestination(dontGo)
	if !dontGo.Handled || p.GetInterfaceId() != -1 ||
		p.Location() != (game.Location{X: 2600, Y: 2600}) ||
		len(sess.closedSubs) != 1 {
		t.Fatalf("dont-go: handled=%v iface=%d at=%v closed=%v",
			dontGo.Handled, p.GetInterfaceId(), p.Location(), sess.closedSubs)
	}

	// Teleport to destination warns again; Enter lands on
	// the set level-13 pad two ticks later.
	if !c.obeliskTeleportToDestination(houseEvent) ||
		p.GetInterfaceId() != 475 {
		t.Fatal("house teleport-to-destination did not warn")
	}
	enter := &plugins.InterfaceActionClickEvent{
		Player: p, GroupID: 475, HasGroupID: true,
		ChildID: obeliskHouseButtons, HasChildID: true,
		Action: obeliskHouseEnter,
	}
	c.obeliskChooseDestination(enter)
	if !enter.Handled || p.GetInterfaceId() != -1 {
		t.Fatal("enter-wilderness not claimed/closed")
	}
	batch4aAdvanceTasks(c.state, obeliskHouseTeleportAt)
	if p.Location() != (game.Location{X: 3155, Y: 3619}) {
		t.Fatalf("house landing = %v", p.Location())
	}
	if !batch4aHasMessage(fake, obeliskChosenMessage) {
		t.Fatalf("messages = %v", fake.messages)
	}

	// The house Set destination opens the same menu.
	if !c.obeliskSetDestination(houseEvent) ||
		p.GetInterfaceId() != obeliskMenuInterface {
		t.Fatal("house set destination did not open the menu")
	}
	c.obeliskChooseDestination(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: obeliskMenuInterface, HasGroupID: true,
		ChildID: obeliskMenuChoices, HasChildID: true, Action: 5,
	})
	if obeliskSavedChoice(p) != 6 {
		t.Fatalf("house menu choice = %d", obeliskSavedChoice(p))
	}

	// Without cache ids the house obelisk fails closed.
	bare, _ := batch4aTestCtx()
	if bare.obeliskActivateOption(houseEvent) {
		t.Fatal("house obelisk claimed without resolved ids")
	}
}
