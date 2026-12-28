package areas

import (
	"fmt"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// deathsTestSession records the office's sender surface on top
// of the package fakeSession.
type deathsTestSession struct {
	*fakeSession
	varps       map[int]int
	open        map[int]bool
	mounts      [][3]int
	inventories []deathsSentInventory
	itemOn      map[int][2]int
	anims       map[int]int
	closed      []int
	chatbox     []int
}

type deathsSentInventory struct {
	id       int
	capacity int
	slots    []protocol.ItemSlot
}

func deathsSessionOf(sess *fakeSession) *deathsTestSession {
	return &deathsTestSession{
		fakeSession: sess,
		varps:       map[int]int{},
		open:        map[int]bool{},
		itemOn:      map[int][2]int{},
		anims:       map[int]int{},
	}
}

func (s *deathsTestSession) SendVarp(id, value int) { s.varps[id] = value }
func (s *deathsTestSession) GetVarp(id int) int     { return s.varps[id] }
func (s *deathsTestSession) IsSubInterfaceOpen(groupID int) bool {
	return s.open[groupID]
}
func (s *deathsTestSession) CloseInterface(groupID int) {
	delete(s.open, groupID)
	s.closed = append(s.closed, groupID)
}
func (s *deathsTestSession) MountSubInterface(target, group, typ int) *session.SubInterfaceMount {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
	s.open[group] = true
	return nil
}
func (s *deathsTestSession) MountSubInterfaceWithOptions(
	target, group, typ int, _ protocol.WidgetOpenSubOptions,
) *session.SubInterfaceMount {
	return s.MountSubInterface(target, group, typ)
}
func (s *deathsTestSession) SendInventory(id, capacity int, slots []protocol.ItemSlot) {
	s.inventories = append(s.inventories, deathsSentInventory{id, capacity, slots})
}
func (s *deathsTestSession) SendItemOnInterfaces(uid, itemID, amount int) {
	s.itemOn[uid] = [2]int{itemID, amount}
}
func (s *deathsTestSession) SendInterfaceAnimation(uid, anim int) {
	s.anims[uid] = anim
}
func (s *deathsTestSession) SendChatboxInterface(groupID int, _ bool) {
	s.chatbox = append(s.chatbox, groupID)
}

func deathsPlayerAt(loc game.Location) (*game.Player, *deathsTestSession) {
	p, sess := newPlayer(loc)
	wrapped := deathsSessionOf(sess)
	p.Session = wrapped
	return p, wrapped
}

// deathsFakeGravestones answers the gravestones:* contract the
// way a Gravestones port would.
type deathsFakeGravestones struct {
	answered      bool
	grave         bool
	officeFee     int64
	office        []any
	coffer        int64
	style         int
	inTutorial    bool
	ironman       string
	paid          []int64
	expired       bool
	metDeath      bool
	tutorialEnded bool
	leftTo        []game.Location
	removedNPCs   []*game.NPC
	events        []string
}

func (f *deathsFakeGravestones) emit(name string, payload any) {
	f.events = append(f.events, name)
	request, _ := payload.(map[string]any)
	if request == nil {
		return
	}
	switch name {
	case "gravestones:state":
		request["answered"] = f.answered
		if f.grave {
			request["grave"] = map[string]any{"officeFee": f.officeFee}
		}
		request["office"] = f.office
		request["coffer"] = f.coffer
		request["style"] = f.style
		request["inTutorial"] = f.inTutorial
		request["ironman"] = f.ironman
	case "gravestones:pay-fee":
		if f.answered {
			amount, _ := deathsPayloadInt(request["amount"])
			f.paid = append(f.paid, amount)
			request["source"] = "bank"
			request["message"] = fmt.Sprintf(
				"Payment has been taken from your bank: %s coins",
				deathsFormatCoins(amount))
		}
	case "gravestones:coffer-adjust":
		amount, _ := deathsPayloadInt(request["amount"])
		if f.answered && f.coffer+amount >= 0 {
			f.coffer += amount
			request["ok"] = true
		}
	case "gravestones:office-take":
		slot, _ := deathsPayloadInt(request["slot"])
		count, _ := deathsPayloadInt(request["count"])
		p, _ := request["player"].(*game.Player)
		if int(slot) < 0 || int(slot) >= len(f.office) {
			return
		}
		entry, _ := f.office[slot].(map[string]any)
		if entry == nil {
			return
		}
		id, _ := deathsPayloadInt(entry["id"])
		amount, _ := deathsPayloadInt(entry["amount"])
		taken := min(int(count), int(amount))
		if p != nil && taken > 0 {
			p.Inventory().Adds(int(id), taken)
		}
		if taken >= int(amount) {
			f.office[slot] = nil
		} else {
			entry["amount"] = int(amount) - taken
		}
		request["taken"] = taken
	case "gravestones:set-style":
		style, _ := deathsPayloadInt(request["style"])
		f.style = int(style)
	case "gravestones:expire":
		f.expired = true
		f.grave = false
	case "gravestones:met-death":
		f.metDeath = true
	case "gravestones:tutorial-end":
		f.tutorialEnded = true
		f.inTutorial = false
	case "deaths-office:left":
		if dest, ok := request["destination"].(game.Location); ok {
			f.leftTo = append(f.leftTo, dest)
		}
	}
}

func deathsTestCtx() (*deathsOfficeCtx, *batch4aPromptCapture, *deathsFakeGravestones) {
	s := testState()
	s.tasks = game.NewTaskManager()
	capture := &batch4aPromptCapture{}
	capture.install(s)
	storage := &deathsFakeGravestones{answered: true}
	s.emit = storage.emit
	s.spawnNPC = func(id int, loc game.Location, _ *game.Player) *game.NPC {
		npc := game.NewNPC(id, loc)
		npc.SetRegistered(true)
		return npc
	}
	s.removeNPC = func(npc *game.NPC) bool {
		storage.removedNPCs = append(storage.removedNPCs, npc)
		return true
	}
	c := newDeathsOfficeCtx(s)
	c.idOverrides = map[string]int{
		"npc:death_office_death":            9001,
		"loc:death_office_exitportal":       9200,
		"loc:death_coffer_access":           9201,
		"obj:sirens_tome":                   9300,
		"obj:osb7_comb":                     9301,
		"obj:osrs_bond":                     9302,
		"obj:osrs_bond_untradeable":         9303,
		"seq:poh_portal_shrinkunshrinkloop": 9400,
		"seq:poh_portal_loop":               9401,
		"varp:if1":                          5001,
		"varp:if2":                          5002,
		"varp:if3":                          5003,
		"varp:if4":                          5004,
	}
	for i, row := range deathsEntrances {
		c.idOverrides["loc:"+row.loc] = 9100 + i
	}
	components := map[string]int{
		"death_office:items":                       (669 << 16) | 1,
		"death_office:1":                           (669 << 16) | 2,
		"death_office:5":                           (669 << 16) | 3,
		"death_office:x":                           (669 << 16) | 4,
		"death_office:all":                         (669 << 16) | 5,
		"death_office:takeall":                     (669 << 16) | 6,
		"overlay_portal:background":                (700 << 16) | 1,
		"overlay_portal:foreground":                (700 << 16) | 2,
		"toplevel_osrs_stretch:overlay_atmosphere": (161 << 16) | 20,
		"toplevel_osrs_stretch:mainmodal":          (161 << 16) | 16,
		"toplevel_osrs_stretch:sidemodal":          (161 << 16) | 17,
		"death_coffer:display":                     (701 << 16) | 1,
		"death_coffer:portal":                      (701 << 16) | 2,
		"death_coffer:1":                           (701 << 16) | 3,
		"death_coffer:5":                           (701 << 16) | 4,
		"death_coffer:x":                           (701 << 16) | 5,
		"death_coffer:all":                         (701 << 16) | 6,
		"death_coffer:confirm":                     (701 << 16) | 7,
		"death_coffer_side:items":                  (702 << 16) | 1,
	}
	for name, id := range components {
		c.idOverrides["component:"+name] = id
	}
	c.itemOverride = func(id int) (int, bool, int, bool) {
		switch id {
		case 1001:
			return 20000, true, id, true
		case 1002:
			return 5000, true, id, true
		case 1003:
			return 30000, false, id, true
		case 9302:
			return 10000000, true, id, true
		}
		return 0, true, id, true
	}
	c.loadEntrances()
	return c, capture, storage
}

func deathsAdvance(p *game.Player, lines int) {
	for i := 0; i < lines; i++ {
		p.GetDialogueManager().Advance()
	}
}

func deathsHasSound(sess *deathsTestSession, id int) bool {
	for _, sound := range sess.sounds {
		if sound == id {
			return true
		}
	}
	return false
}

func deathsOfficeEntryMap(id, amount int, fee int64) map[string]any {
	return map[string]any{"id": id, "amount": amount, "fee": fee}
}

func TestDeathsOfficeEntranceInstanceAndExit(t *testing.T) {
	c, _, storage := deathsTestCtx()
	p, sess := deathsPlayerAt(game.Location{X: 3238, Y: 3195})

	// Lumbridge entrance (first row): kneel, portal, then in.
	if !c.enterOffice(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 9100,
	}) {
		t.Fatal("entrance refused")
	}
	if !deathsHasSound(sess, deathsPortalSound) {
		t.Fatalf("portal sound missing, sounds=%v", sess.sounds)
	}
	if c.inOffice(p) {
		t.Fatal("in office before the portal ticks")
	}
	batch4aAdvanceTasks(c.state, deathsPortalTicks)
	s := c.sessionOf(p)
	if s == nil {
		t.Fatal("no session after portal")
	}
	if !attrBool(p, deathsInsideAttr) {
		t.Fatal("inside attribute not set")
	}
	wantArrival := s.tile(deathsArrival)
	if p.Location() != wantArrival {
		t.Fatalf("arrival = %v, want %v", p.Location(), wantArrival)
	}
	if s.death == nil || s.death.Location() != s.tile(deathsTile) {
		t.Fatalf("Death not spawned at his tile: %+v", s.death)
	}
	// The copy's tiles map back to the office's own.
	if got := s.tile(deathsDesk); got.X-s.area.GetBaseX() != 16 ||
		got.Y-s.area.GetBaseY() != 6 {
		t.Fatalf("desk offset = %v", got)
	}

	// Exit portal: back outside the Lumbridge entrance.
	if !c.useExitPortal(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("exit portal refused")
	}
	batch4aAdvanceTasks(c.state, deathsPortalTicks)
	if c.inOffice(p) {
		t.Fatal("still in office after exit")
	}
	if p.Location() != deathsEntrances[0].exit {
		t.Fatalf("exit = %v, want %v", p.Location(), deathsEntrances[0].exit)
	}
	if attrBool(p, deathsInsideAttr) {
		t.Fatal("inside attribute not cleared")
	}
	if len(storage.leftTo) != 1 || storage.leftTo[0] != deathsEntrances[0].exit {
		t.Fatalf("left events = %v", storage.leftTo)
	}
	if len(storage.removedNPCs) != 1 {
		t.Fatalf("Death not removed with the copy: %v", storage.removedNPCs)
	}
	if !s.area.Destroyed() {
		t.Fatal("copy not destroyed")
	}

	// An unknown loc is not an entrance.
	if c.enterOffice(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 424242,
	}) {
		t.Fatal("unknown loc claimed as entrance")
	}
}

func TestDeathsOfficeLoginInside(t *testing.T) {
	c, _, _ := deathsTestCtx()
	p, _ := deathsPlayerAt(deathsLoginArrival)
	p.SetAttribute(deathsInsideAttr, true)
	c.loginInside(p)
	s := c.sessionOf(p)
	if s == nil {
		t.Fatal("login inside built no copy")
	}
	if p.Location() != s.tile(deathsLoginArrival) {
		t.Fatalf("login arrival = %v, want %v", p.Location(), s.tile(deathsLoginArrival))
	}
	// A second login hook does not rebuild the copy.
	c.loginInside(p)
	if c.sessionOf(p) != s {
		t.Fatal("login inside rebuilt the copy")
	}
}

func TestDeathsOfficeGreetAndRetrieval(t *testing.T) {
	c, capture, storage := deathsTestCtx()
	storage.office = []any{
		deathsOfficeEntryMap(2001, 3, 0),
		deathsOfficeEntryMap(2002, 2, 500),
	}
	p, sess := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	c.enter(p, deathsDesk)

	c.greet(p, map[string]any{"talk": true})
	deathsAdvance(p, 1) // greeting -> main options
	if len(capture.labels) != 4 || capture.labels[2] != "Yes, have you got anything for me?" {
		t.Fatalf("main options = %v", capture.labels)
	}
	capture.choose(t, p, 2)
	deathsAdvance(p, 1) // player line -> retrieval opens
	if !c.retrievalOpen(p) {
		t.Fatal("retrieval not open")
	}
	if len(sess.inventories) == 0 ||
		sess.inventories[len(sess.inventories)-1].id != deathsOfficeInv ||
		sess.inventories[len(sess.inventories)-1].capacity != deathsOfficeSlots {
		t.Fatalf("office inventory sends = %+v", sess.inventories)
	}

	// Free item: taken whole at once.
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: c.componentOf("officeItems"),
		Slot: 0, HasSlot: true, Action: 1,
	})
	if p.Inventory().GetAmount(2001) != 3 {
		t.Fatalf("free item not taken, inv=%d", p.Inventory().GetAmount(2001))
	}
	if storage.office[0] != nil {
		t.Fatal("free slot not emptied")
	}

	// Paid item: click selects, Take-1 charges the fee.
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: c.componentOf("officeItems"),
		Slot: 1, HasSlot: true, Action: 1,
	})
	if sess.varps[5002] != 1 || sess.varps[5003] != 500 {
		t.Fatalf("selection varps = %v", sess.varps)
	}
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: c.componentOf("officeTake1"), Action: 1,
	})
	if len(storage.paid) != 1 || storage.paid[0] != 500 {
		t.Fatalf("fees paid = %v", storage.paid)
	}
	if p.Inventory().GetAmount(2002) != 1 {
		t.Fatalf("paid item not taken, inv=%d", p.Inventory().GetAmount(2002))
	}
	if !batch4aHasMessage(sess.fakeSession, "Payment has been taken from your bank: 500 coins") {
		t.Fatalf("payment message missing: %v", sess.messages)
	}
	if !deathsHasSound(sess, deathsPaymentSound) {
		t.Fatal("payment sound missing")
	}

	// Take-All with one paid item left: quote, pay, reopen.
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: c.componentOf("officeTakeEvery"), Action: 1,
	})
	if len(capture.titles) == 0 ||
		capture.titles[len(capture.titles)-1] != "Death will charge 500 coins." {
		t.Fatalf("take-all quote = %v", capture.titles)
	}
	if c.retrievalOpen(p) {
		t.Fatal("office not closed for the quote")
	}
	capture.choose(t, p, 0) // Pay Death's fee.
	if p.Inventory().GetAmount(2002) != 2 {
		t.Fatalf("take-all did not take, inv=%d", p.Inventory().GetAmount(2002))
	}
	if !c.retrievalOpen(p) {
		t.Fatal("office not reopened after paying")
	}

	// Take-All empty.
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: c.componentOf("officeTakeEvery"), Action: 1,
	})
	if !batch4aHasMessage(sess.fakeSession, deathsMessages.empty) {
		t.Fatalf("empty message missing: %v", sess.messages)
	}
}

func TestDeathsOfficeRetrievalUnansweredFailsClosed(t *testing.T) {
	c, _, storage := deathsTestCtx()
	storage.answered = false
	storage.office = []any{deathsOfficeEntryMap(2002, 1, 500)}
	p, sess := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	c.openRetrieval(p)
	c.clickOfficeItem(p, 0, 1) // select
	c.takeSelected(p, 1)
	if p.Inventory().GetAmount(2002) != 0 {
		t.Fatal("item taken without a fee payer")
	}
	if !batch4aHasMessage(sess.fakeSession, deathsMessages.cannotPay) {
		t.Fatalf("cannot-pay message missing: %v", sess.messages)
	}
}

func TestDeathsOfficeGraveGreetingCollectEarly(t *testing.T) {
	c, capture, storage := deathsTestCtx()
	storage.grave = true
	storage.officeFee = 12345
	p, _ := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	c.enter(p, deathsDesk)

	c.greet(p, map[string]any{"arrived": true})
	deathsAdvance(p, 1)
	if len(capture.labels) != 2 ||
		capture.labels[0] != "Can I collect the items from that gravestone now?" {
		t.Fatalf("grave options = %v", capture.labels)
	}
	capture.choose(t, p, 0)
	deathsAdvance(p, 2) // ask + fee quote -> options
	capture.choose(t, p, 0)
	deathsAdvance(p, 1) // player line -> expire + retrieval
	if !storage.expired {
		t.Fatal("gravestones:expire not emitted")
	}
	if !c.retrievalOpen(p) {
		t.Fatal("retrieval not opened after early collection")
	}
}

func TestDeathsOfficeCoffer(t *testing.T) {
	c, _, storage := deathsTestCtx()
	p, sess := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	p.Inventory().Adds(1001, 2) // 20,000 each -> 21,000 credit
	p.Inventory().Adds(1002, 1) // 5,000 -> too cheap
	p.Inventory().Adds(9302, 1) // bond -> refused

	if !c.openCoffer(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("coffer refused")
	}
	if !c.cofferOpen(p) {
		t.Fatal("coffer not open")
	}
	slotOf := func(id int) int {
		for slot, item := range p.Inventory().Items() {
			if item.ID() == id {
				return slot
			}
		}
		return -1
	}

	// Cheap item: selection shows, confirm refuses.
	c.selectCofferItem(p, slotOf(1002), 1)
	if sess.varps[5004] != 5250 {
		t.Fatalf("cheap credit varp = %d", sess.varps[5004])
	}
	c.confirmCoffer(p)
	if !batch4aHasMessage(sess.fakeSession, "less than 10,000 coins") {
		t.Fatalf("cheap refusal missing: %v", sess.messages)
	}
	if p.Inventory().GetAmount(1002) != 1 || storage.coffer != 0 {
		t.Fatal("cheap item sacrificed")
	}

	// Bond: refused as untradeable to Death.
	c.selectCofferItem(p, slotOf(9302), 1)
	c.confirmCoffer(p)
	if !batch4aHasMessage(sess.fakeSession, deathsMessages.untradeable) {
		t.Fatalf("bond refusal missing: %v", sess.messages)
	}
	if p.Inventory().GetAmount(9302) != 1 {
		t.Fatal("bond sacrificed")
	}

	// Sacrifice both 20k items: 2 x 21,000 credited.
	c.selectCofferItem(p, slotOf(1001), 1)
	if sess.varps[5004] != 21000 || sess.varps[5003] != 1 {
		t.Fatalf("selection varps = %v", sess.varps)
	}
	c.setCofferCount(p, deathsMaxCoffer) // All
	c.confirmCoffer(p)
	if storage.coffer != 42000 {
		t.Fatalf("coffer = %d, want 42000", storage.coffer)
	}
	if p.Inventory().GetAmount(1001) != 0 {
		t.Fatal("sacrificed items still held")
	}
	if sess.varps[5001] != 42000 {
		t.Fatalf("balance varp = %d", sess.varps[5001])
	}
	if !deathsHasSound(sess, deathsSacrificeSound) ||
		!deathsHasSound(sess, deathsPaymentSound) {
		t.Fatalf("sacrifice sounds missing: %v", sess.sounds)
	}
	if sess.anims[c.componentOf("cofferPortal")] != 9400 {
		t.Fatalf("portal shrink anim = %v", sess.anims)
	}
	batch4aAdvanceTasks(c.state, deathsPortalLoopWait)
	if sess.anims[c.componentOf("cofferPortal")] != 9401 {
		t.Fatalf("portal loop anim = %v", sess.anims)
	}
}

func TestDeathsOfficeCofferUltimateAndCreditCap(t *testing.T) {
	c, _, storage := deathsTestCtx()
	storage.ironman = "ultimate"
	p, sess := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	if !c.openCoffer(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("coffer click not claimed")
	}
	if c.cofferOpen(p) {
		t.Fatal("coffer opened for an ultimate ironman")
	}
	if !batch4aHasMessage(sess.fakeSession, "Ultimate Iron Men do not use gravestones") {
		t.Fatalf("ultimate message missing: %v", sess.messages)
	}
	if got := c.credit(9302); got != 10500000 {
		t.Fatalf("bond credit = %d", got)
	}
	c.itemOverride = func(id int) (int, bool, int, bool) {
		return 3000000000, true, id, true
	}
	if got := c.credit(1); got != deathsMaxCredit {
		t.Fatalf("credit cap = %d, want %d", got, deathsMaxCredit)
	}
}

func TestDeathsOfficeStylePickerAngel(t *testing.T) {
	c, capture, storage := deathsTestCtx()
	p, sess := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	p.Inventory().Adds(deathsCoins, deathsAngelPrice)

	c.openStylePicker(p)
	if len(sess.chatbox) == 0 || sess.chatbox[len(sess.chatbox)-1] != deathsStylePickerGroup {
		t.Fatalf("picker chatbox = %v", sess.chatbox)
	}
	if !strings.Contains(sess.strings[deathsPickerUID(deathsStylePickerTitle)],
		"Death's Coffer: 0 coins") {
		t.Fatalf("picker title = %q", sess.strings[deathsPickerUID(deathsStylePickerTitle)])
	}
	c.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: deathsPickerUID(deathsStylePickerAngel), Action: 1,
	})
	deathsAdvance(p, 1) // warning -> options
	capture.choose(t, p, 0)
	deathsAdvance(p, 1) // player line -> buy
	if p.Inventory().GetAmount(deathsCoins) != 0 {
		t.Fatalf("angel not paid for, coins=%d", p.Inventory().GetAmount(deathsCoins))
	}
	if storage.style != deathsStyleAngel {
		t.Fatalf("style = %d, want angel", storage.style)
	}

	// Unanswered storage: coins are never taken.
	c2, capture2, storage2 := deathsTestCtx()
	storage2.answered = false
	p2, _ := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	p2.Inventory().Adds(deathsCoins, deathsAngelPrice)
	c2.openStylePicker(p2)
	c2.interfaceClick(&plugins.InterfaceActionClickEvent{
		Player: p2, ButtonID: deathsPickerUID(deathsStylePickerAngel), Action: 1,
	})
	deathsAdvance(p2, 1)
	capture2.choose(t, p2, 0)
	deathsAdvance(p2, 1)
	if p2.Inventory().GetAmount(deathsCoins) != deathsAngelPrice {
		t.Fatal("coins taken with no Gravestones plugin to record the style")
	}
}

func TestDeathsOfficeTutorial(t *testing.T) {
	c, capture, storage := deathsTestCtx()
	storage.inTutorial = true
	p, _ := deathsPlayerAt(game.Location{X: 3222, Y: 3218})

	request := map[string]any{"player": p}
	c.firstGrave(request)
	if !deathsPayloadBool(request["accepted"]) {
		t.Fatal("first grave not accepted")
	}
	event := &plugins.PlayerDeathEvent{Player: p}
	c.arriveAtDeath(event)
	if !event.Handled {
		t.Fatal("death respawn not claimed")
	}
	if !storage.metDeath || !c.inOffice(p) {
		t.Fatal("tutorial arrival did not enter the office")
	}
	batch4aAdvanceTasks(c.state, deathsSpeakDelay)
	deathsAdvance(p, 8) // introduction (2 + 6 explain) -> menu
	if len(capture.labels) != 5 {
		t.Fatalf("tutorial menu = %v", capture.labels)
	}
	if !strings.HasPrefix(capture.labels[0], "<str>") {
		t.Fatalf("heard topic not struck through: %q", capture.labels[0])
	}
	if deathsHeard(p)&deathsTopicGravestones == 0 {
		t.Fatal("gravestones topic not heard")
	}

	// The portal waits until every topic is heard.
	if !c.useExitPortal(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("exit portal click not claimed")
	}
	if !c.inOffice(p) {
		t.Fatal("left during the tutorial")
	}
	deathsAdvance(p, 1) // keep-in-office line

	// Hear the rest, then leave to the respawn point; the
	// tutorial ends and the grave timer starts.
	p.SetAttribute(deathsHeardAttr, deathsIntroduced|deathsAllTopics)
	if !c.useExitPortal(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("exit portal refused after tutorial")
	}
	batch4aAdvanceTasks(c.state, deathsPortalTicks)
	if c.inOffice(p) {
		t.Fatal("still in office after tutorial exit")
	}
	if p.Location() != game.DefaultRespawnLocation {
		t.Fatalf("tutorial exit = %v, want respawn %v",
			p.Location(), game.DefaultRespawnLocation)
	}
	if !storage.tutorialEnded {
		t.Fatal("gravestones:tutorial-end not emitted")
	}
}

func TestDeathsOfficeDropConfirm(t *testing.T) {
	c, capture, _ := deathsTestCtx()
	c.state.ground = game.NewGroundItemManager(game.GroundItemManagerConfig{})
	p, _ := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	c.enter(p, deathsDesk)
	p.Inventory().Adds(2001, 1)
	slot := -1
	for i, item := range p.Inventory().Items() {
		if item.ID() == 2001 {
			slot = i
		}
	}

	event := &plugins.ItemDropEvent{Player: p, Slot: slot, ItemID: 2001}
	c.dropItem(event)
	if !event.Handled {
		t.Fatal("first drop not intercepted")
	}
	deathsAdvance(p, 1) // statement -> options
	if len(capture.labels) != 2 || capture.labels[0] != "Put it down." {
		t.Fatalf("drop options = %v", capture.labels)
	}
	capture.choose(t, p, 1) // Don't put it down.
	if p.Inventory().GetAmount(2001) != 1 {
		t.Fatal("item dropped despite refusing")
	}

	event = &plugins.ItemDropEvent{Player: p, Slot: slot, ItemID: 2001}
	c.dropItem(event)
	deathsAdvance(p, 1)
	capture.choose(t, p, 0) // Put it down.
	if p.Inventory().GetAmount(2001) != 0 {
		t.Fatal("item not put down")
	}

	// Later drops in the visit don't ask.
	p.Inventory().Adds(2002, 1)
	event = &plugins.ItemDropEvent{Player: p, Slot: slot, ItemID: 2002}
	c.dropItem(event)
	if event.Handled {
		t.Fatal("second drop asked again")
	}
}

func TestDeathsOfficeTalkCollectAndDeskRange(t *testing.T) {
	c, _, _ := deathsTestCtx()
	p, _ := deathsPlayerAt(game.Location{X: 3176, Y: 5726})
	s := c.enter(p, deathsDesk)

	route := &plugins.NpcRouteEvent{Player: p, NPC: s.death, NpcID: 9001, Range: 1}
	c.reachAcrossDesk(route)
	if route.Range != deathsDeskRange {
		t.Fatalf("desk range = %d", route.Range)
	}
	other := &plugins.NpcRouteEvent{
		Player: p, NPC: game.NewNPC(9001, p.Location()), NpcID: 9001, Range: 1,
	}
	c.reachAcrossDesk(other)
	if other.Range != 1 {
		t.Fatal("range raised for a Death that is not the player's")
	}

	if !c.collect(&plugins.NpcInteractionEvent{Player: p, NPC: s.death}) {
		t.Fatal("collect refused")
	}
	if !c.retrievalOpen(p) {
		t.Fatal("collect did not open retrieval")
	}
	if c.talkTo(&plugins.NpcInteractionEvent{
		Player: p, NPC: game.NewNPC(9001, p.Location()),
	}) {
		t.Fatal("talk-to claimed for a foreign Death")
	}
}

func TestDeathsOfficeMoodAnimAndPlugin(t *testing.T) {
	if got := deathsMoodAnim("bored", "Hello mortal."); got != 562 {
		t.Fatalf("one-line bored = %d", got)
	}
	long := strings.Repeat("word ", 60)
	if got := deathsMoodAnim("bored", long); got != 565 {
		t.Fatalf("four-line bored = %d", got)
	}
	if DeathsOfficePlugin.Name != "DeathsOffice" || DeathsOfficePlugin.Members {
		t.Fatalf("plugin = %+v", DeathsOfficePlugin)
	}
}
