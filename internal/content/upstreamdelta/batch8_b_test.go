package upstreamdelta

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// --- harness (batch8b-prefixed) ---

type batch8bFakeSender struct {
	messages    []string
	varps       [][2]int
	varbits     [][2]int
	inventories []struct {
		id, capacity int
		slots        []protocol.ItemSlot
	}
	scripts       []int
	clientScripts []struct {
		id   int
		args []game.ClientScriptArg
	}
	mounts []struct {
		target, group, typ int
		options            protocol.WidgetOpenSubOptions
	}
	flags    [][4]int
	removals int
	prompts  []string
	open     map[int]bool
}

func (f *batch8bFakeSender) SendPacket([]byte)                 {}
func (f *batch8bFakeSender) SendRunEnergy(int, bool, int, int) {}
func (f *batch8bFakeSender) SendDestination(int, int)          {}
func (f *batch8bFakeSender) FlushTick(int64) error             { return nil }
func (f *batch8bFakeSender) Close(int, string)                 {}
func (f *batch8bFakeSender) IsOpen() bool                      { return true }
func (f *batch8bFakeSender) SendGameMessage(m string)          { f.messages = append(f.messages, m) }
func (f *batch8bFakeSender) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch8bFakeSender) SendVarp(id, value int) {
	f.varps = append(f.varps, [2]int{id, value})
}
func (f *batch8bFakeSender) SendVarbit(id, value int) {
	f.varbits = append(f.varbits, [2]int{id, value})
}
func (f *batch8bFakeSender) SendInventory(id, capacity int, slots []protocol.ItemSlot) {
	f.inventories = append(f.inventories, struct {
		id, capacity int
		slots        []protocol.ItemSlot
	}{id, capacity, slots})
}
func (f *batch8bFakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.clientScripts = append(f.clientScripts, struct {
		id   int
		args []game.ClientScriptArg
	}{id, args})
}
func (f *batch8bFakeSender) SendInterfaceScriptArgs(id int, _ []int) {
	f.scripts = append(f.scripts, id)
}
func (f *batch8bFakeSender) MountSubInterfaceWithOptions(target, group, typ int,
	options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	f.mounts = append(f.mounts, struct {
		target, group, typ int
		options            protocol.WidgetOpenSubOptions
	}{target, group, typ, options})
	if f.open == nil {
		f.open = map[int]bool{}
	}
	f.open[group] = true
	return nil
}
func (f *batch8bFakeSender) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.flags = append(f.flags, [4]int{uid, from, to, flags})
}
func (f *batch8bFakeSender) SendInterfaceRemoval() { f.removals++ }
func (f *batch8bFakeSender) IsSubInterfaceOpen(group int) bool {
	return f.open[group]
}
func (f *batch8bFakeSender) SendEnterAmountPrompt(title string) {
	f.prompts = append(f.prompts, title)
}
func (f *batch8bFakeSender) lastVarp(id int) (int, bool) {
	for i := len(f.varps) - 1; i >= 0; i-- {
		if f.varps[i][0] == id {
			return f.varps[i][1], true
		}
	}
	return 0, false
}
func (f *batch8bFakeSender) lastVarbit(id int) (int, bool) {
	for i := len(f.varbits) - 1; i >= 0; i-- {
		if f.varbits[i][0] == id {
			return f.varbits[i][1], true
		}
	}
	return 0, false
}
func (f *batch8bFakeSender) said(text string) bool {
	for _, m := range f.messages {
		if m == text {
			return true
		}
	}
	return false
}

type batch8bFakeItem struct {
	name      string
	tradeable bool
	stackable bool
	noted     bool
	noteID    int
	unNote    int
}

type batch8bFakeDefs struct{ items map[int]batch8bFakeItem }

func (d *batch8bFakeDefs) item(id int) batch8bFakeItem {
	if item, ok := d.items[id]; ok {
		return item
	}
	return batch8bFakeItem{noteID: -1, unNote: id}
}
func (d *batch8bFakeDefs) IsStackable(id int) bool            { return d.item(id).stackable }
func (d *batch8bFakeDefs) IsNoted(id int) bool                { return d.item(id).noted }
func (d *batch8bFakeDefs) WeightGrams(int) int                { return 0 }
func (d *batch8bFakeDefs) EquipmentSlot(int) int              { return -1 }
func (d *batch8bFakeDefs) IsDoubleHanded(int) bool            { return false }
func (d *batch8bFakeDefs) Requirements(int) []int             { return nil }
func (d *batch8bFakeDefs) CombatRequirement(int) int          { return 0 }
func (d *batch8bFakeDefs) IsTradeable(id int) bool            { return d.item(id).tradeable }
func (d *batch8bFakeDefs) IsSellable(id int) bool             { return d.item(id).tradeable }
func (d *batch8bFakeDefs) IsDropable(int) bool                { return true }
func (d *batch8bFakeDefs) UnNote(id int) int                  { return d.item(id).unNote }
func (d *batch8bFakeDefs) PlaceholderID(int) int              { return -1 }
func (d *batch8bFakeDefs) NoteID(id int) int                  { return d.item(id).noteID }
func (d *batch8bFakeDefs) ItemName(id int) string             { return d.item(id).name }
func (d *batch8bFakeDefs) ItemExamine(id int) string          { return "Examine " + d.item(id).name }
func (d *batch8bFakeDefs) ItemValue(int) int                  { return 100 }
func (d *batch8bFakeDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (d *batch8bFakeDefs) ItemHasGrandExchangeValue(int) bool { return false }
func (d *batch8bFakeDefs) ItemGrandExchangeValue(int) int     { return 0 }
func (d *batch8bFakeDefs) ItemHighAlchValue(int) int          { return 0 }
func (d *batch8bFakeDefs) ItemHasHighAlchValue(int) bool      { return false }
func (d *batch8bFakeDefs) ItemLowAlchValue(int) int           { return 0 }
func (d *batch8bFakeDefs) ItemHasLowAlchValue(int) bool       { return false }

const (
	batch8bCoins      = 995
	batch8bSword      = 100
	batch8bNote       = 101
	batch8bJunk       = 200 // untradeable
	batch8bMemberItem = 300 // members item (via seam)
)

type batch8bEmit struct {
	name    string
	payload any
}

type batch8bHarness struct {
	state  *batch8bState
	emits  []batch8bEmit
	modes  map[*game.Player]string
	groups map[*game.Player]map[string]any
	member map[*game.Player]map[string]any

	capacity   *int
	limit      *int
	denyReason string
	deny       bool
	unlocks    bool
	file       string
}

func batch8bNewHarness(t *testing.T) *batch8bHarness {
	t.Helper()
	h := &batch8bHarness{
		modes:  map[*game.Player]string{},
		groups: map[*game.Player]map[string]any{},
		member: map[*game.Player]map[string]any{},
		file:   filepath.Join(t.TempDir(), "group-storage.json"),
	}
	h.state = newBatch8bState()
	h.state.membersWorld = true
	h.state.fileFn = func() string { return h.file }
	h.state.nowFn = func() int64 { return 123456 }
	h.state.logFn = func(string, ...any) {}
	ids := &h.state.ids
	ids.mainModal = (161 << 16) | 16
	ids.sideModal = (161 << 16) | 79
	ids.sideItems = (725 << 16) | 1
	ids.universe = (724 << 16) | 2
	ids.popup = (724 << 16) | 3
	ids.bankStorageButton = (12 << 16) | 40
	ids.bankPopupButton = (12 << 16) | 41
	ids.if2, ids.if3, ids.if4 = 9002, 9003, 9004
	ids.groupInv, ids.playerInv = 901, 902
	for i, name := range batch8bButtons {
		ids.components[name] = (724 << 16) | (10 + i)
	}
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch8bEmit{name, payload})
		m, _ := payload.(map[string]any)
		if m == nil {
			return
		}
		p, _ := m["player"].(*game.Player)
		switch name {
		case "ironman:mode":
			if mode, ok := h.modes[p]; ok {
				m["mode"] = mode
			}
		case "grouping:get":
			if group, ok := h.groups[p]; ok {
				m["group"] = group
			}
			if member, ok := h.member[p]; ok {
				m["member"] = member
			}
		case "group-storage:capacity":
			if h.capacity != nil {
				m["capacity"] = *h.capacity
			}
		case "group-storage:limit":
			if h.limit != nil {
				m["remaining"] = *h.limit
			}
		case "group-storage:can-withdraw":
			if h.deny {
				m["allowed"] = false
				m["reason"] = h.denyReason
			}
		case "group-storage:unlocks":
			if h.unlocks {
				m["handled"] = true
			}
		}
	}
	return h
}

func (h *batch8bHarness) player(name string) (*game.Player, *batch8bFakeSender) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200})
	sender := &batch8bFakeSender{}
	p.Session = sender
	p.SetItemDefinitions(&batch8bFakeDefs{items: map[int]batch8bFakeItem{
		batch8bCoins:      {name: "Coins", tradeable: true, stackable: true, noteID: -1, unNote: batch8bCoins},
		batch8bSword:      {name: "Sword", tradeable: true, noteID: batch8bNote, unNote: batch8bSword},
		batch8bNote:       {name: "Sword", tradeable: true, stackable: true, noted: true, noteID: batch8bSword, unNote: batch8bSword},
		batch8bJunk:       {name: "Junk", noteID: -1, unNote: batch8bJunk},
		batch8bMemberItem: {name: "Members thing", tradeable: true, noteID: -1, unNote: batch8bMemberItem},
	}})
	h.modes[p] = "group"
	return p, sender
}

// group gives p an ironman group snapshot with the named
// members (leaving flags parallel).
func (h *batch8bHarness) group(p *game.Player, id int, names []string, leaving []bool) map[string]any {
	members := []map[string]any{}
	for i, name := range names {
		members = append(members, map[string]any{
			"name": name, "leaving": i < len(leaving) && leaving[i],
		})
	}
	group := map[string]any{"id": id, "ironman": true, "members": members}
	h.groups[p] = group
	return group
}

func (h *batch8bHarness) open(p *game.Player, group map[string]any) map[string]any {
	request := map[string]any{"player": p, "group": group, "handled": false}
	h.state.batch8bOpenEvent(request)
	return request
}

func (h *batch8bHarness) emitted(name string) []any {
	out := []any{}
	for _, emit := range h.emits {
		if emit.name == name {
			out = append(out, emit.payload)
		}
	}
	return out
}

func (h *batch8bHarness) click(p *game.Player, component string, slot, action int) {
	h.state.batch8bClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: h.state.ids.components[component],
		Slot: slot, HasSlot: true, Action: action,
	})
}

func (h *batch8bHarness) sideClick(p *game.Player, slot, action int) {
	h.state.batch8bClick(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: h.state.ids.sideItems,
		Slot: slot, HasSlot: true, Action: action,
	})
}

func batch8bGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch8bHeld(p *game.Player, slot int) (int, int) {
	item := p.Inventory().ItemAt(slot)
	return item.ID(), item.Amount()
}

// --- Store ---

func TestBatch8BStoreRoundTrip(t *testing.T) {
	h := batch8bNewHarness(t)
	slots := batch8bEmptySlots(80)
	slots[0] = &GroupStorageItem{ID: batch8bCoins, Amount: 500}
	slots[79] = &GroupStorageItem{ID: batch8bSword, Amount: 2}
	if err := h.state.batch8bCommit(7, slots); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(h.file)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Storages []struct {
			GroupID int      `json:"groupId"`
			Items   [][3]int `json:"items"`
			Ended   int64    `json:"ended"`
		} `json:"storages"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Storages) != 1 || saved.Storages[0].GroupID != 7 ||
		len(saved.Storages[0].Items) != 2 ||
		saved.Storages[0].Items[0] != [3]int{0, batch8bCoins, 500} ||
		saved.Storages[0].Items[1] != [3]int{79, batch8bSword, 2} {
		t.Fatalf("saved = %s", raw)
	}
	// A restart reads it back; slotsOf never hides items
	// past the asked size.
	h.state.batch8bResetForTest()
	got, err := h.state.batch8bSlotsOf(7, 80)
	if err != nil || len(got) != 80 || got[79] == nil || got[79].Amount != 2 {
		t.Fatalf("slotsOf = %v, %v", got, err)
	}
	if empty, _ := h.state.batch8bIsEmpty(7); empty {
		t.Fatal("group 7 reads empty")
	}
	// Ending keeps items, marked ended; an empty group
	// drops out of the file.
	h.state.batch8bEndStore(7)
	if h.state.batch8bEndedAt(7) != 123456 {
		t.Fatalf("endedAt = %d", h.state.batch8bEndedAt(7))
	}
	if err := h.state.batch8bCommit(8, batch8bEmptySlots(80)); err != nil {
		t.Fatal(err)
	}
	h.state.batch8bEndStore(8)
	raw, _ = os.ReadFile(h.file)
	if strings.Contains(string(raw), `"groupId": 8`) ||
		!strings.Contains(string(raw), `"ended": 123456`) {
		t.Fatalf("after end = %s", raw)
	}
}

func TestBatch8BStoreCorruptFailsClosed(t *testing.T) {
	h := batch8bNewHarness(t)
	if err := os.WriteFile(h.file, []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := h.state.batch8bSlotsOf(1, 80); err == nil {
		t.Fatal("corrupt store read clean")
	}
	if err := h.state.batch8bCommit(1, batch8bEmptySlots(80)); err == nil {
		t.Fatal("corrupt store committed over")
	}
	raw, _ := os.ReadFile(h.file)
	if string(raw) != "{nope" {
		t.Fatalf("corrupt file replaced: %s", raw)
	}
	if h.state.batch8bCanEnd(1) {
		t.Fatal("can-end allowed over a corrupt store")
	}
}

// --- Access gates ---

func TestBatch8BOpenGates(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice", "Bob"}, nil)

	h.modes[p] = "ironman"
	if req := h.open(p, group); req["handled"] != true ||
		!sender.said(batch8bMsgNotIronman) || h.state.batch8bCurrent(p) != nil {
		t.Fatalf("non-group-ironman opened: %v %v", req, sender.messages)
	}
	h.modes[p] = "group-hardcore"
	plain := map[string]any{"id": 7, "members": []map[string]any{{"name": "Alice"}}}
	h.open(p, plain)
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("non-ironman group opened")
	}
	leaving := h.group(p, 7, []string{"Alice", "Bob"}, []bool{true, true})
	h.open(p, leaving)
	if !sender.said(batch8bMsgAllLeaving) || h.state.batch8bCurrent(p) != nil {
		t.Fatalf("all-leaving opened: %v", sender.messages)
	}

	// A clean open: full access, 80 slots, mounts and
	// flags sent, interface id set.
	group = h.group(p, 7, []string{"Alice", "Bob"}, nil)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	if sess == nil || sess.access != batch8bAccessFull || len(sess.storage) != 80 {
		t.Fatalf("session = %+v", sess)
	}
	if p.GetInterfaceId() != 724 || len(sender.mounts) != 2 ||
		sender.mounts[0].group != 724 || sender.mounts[1].group != 725 ||
		sender.mounts[1].typ != 3 {
		t.Fatalf("mounts = %+v interface %d", sender.mounts, p.GetInterfaceId())
	}
	if value, _ := sender.lastVarp(h.state.ids.if3); value != 80 {
		t.Fatalf("if3 = %d", value)
	}
	if value, _ := sender.lastVarp(h.state.ids.if1); value != -1 {
		t.Fatalf("if1 = %d, want -1 (no limit)", value)
	}
	if len(sender.flags) != 2 ||
		sender.flags[0][3] != batch8bStorageSlotFlags ||
		sender.flags[1][3] != batch8bSideSlotFlags {
		t.Fatalf("flags = %v", sender.flags)
	}

	// One member at a time.
	bob, bobSender := h.player("Bob")
	bobGroup := h.group(bob, 7, []string{"Alice", "Bob"}, nil)
	h.open(bob, bobGroup)
	if !bobSender.said("Alice is using the group storage.") ||
		h.state.batch8bCurrent(bob) != nil {
		t.Fatalf("second member opened: %v", bobSender.messages)
	}
	// The holder re-opening replaces their own session.
	h.open(p, group)
	if h.state.batch8bCurrent(p) == nil {
		t.Fatal("holder re-open lost the session")
	}
}

func TestBatch8BDepositOnlyAndCapacityLimit(t *testing.T) {
	h := batch8bNewHarness(t)
	capacity, limit := 500, 250000
	h.capacity, h.limit = &capacity, &limit
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice", "Bob"}, []bool{true, false})
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	if sess == nil || sess.access != batch8bAccessDepositOnly {
		t.Fatalf("access = %+v", sess)
	}
	if len(sess.storage) != 200 {
		t.Fatalf("capacity clamp = %d slots, want 200", len(sess.storage))
	}
	if value, _ := sender.lastVarp(h.state.ids.if1); value != 250000 {
		t.Fatalf("if1 limit = %d", value)
	}
	if value, _ := sender.lastVarp(h.state.ids.if2); value != 1 {
		t.Fatalf("if2 access = %d", value)
	}
	// Withdrawals are refused while leaving.
	sess.storage[0] = &GroupStorageItem{ID: batch8bCoins, Amount: 10}
	h.click(p, "items", 0, 7)
	if !sender.said(batch8bMsgDepositOnly) || sess.storage[0].Amount != 10 {
		t.Fatalf("leaver withdrew: %v", sender.messages)
	}
}

// --- Moving items and Save ---

func TestBatch8BDepositWithdrawSave(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	batch8bGive(p, 0, batch8bCoins, 1000)
	batch8bGive(p, 1, batch8bSword, 1)
	batch8bGive(p, 2, batch8bSword, 1)
	batch8bGive(p, 3, batch8bNote, 3)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)

	// Deposit All: notes store unnoted and stack.
	h.click(p, "depositinv", -1, 1)
	if !sess.edited || sess.storage[0] == nil ||
		sess.storage[0].ID != batch8bCoins || sess.storage[0].Amount != 1000 ||
		sess.storage[1] == nil || sess.storage[1].ID != batch8bSword ||
		sess.storage[1].Amount != 5 {
		t.Fatalf("storage after deposit all = %v %v", sess.storage[0], sess.storage[1])
	}
	if value, _ := sender.lastVarbit(h.state.ids.editedVarbit); value != 1 {
		t.Fatalf("hasedited = %d", value)
	}
	// Nothing has moved for real until Save.
	if id, amount := batch8bHeld(p, 0); id != batch8bCoins || amount != 1000 {
		t.Fatalf("backpack moved before save: %d x%d", id, amount)
	}
	h.click(p, "save_button", -1, 1)
	if id, _ := batch8bHeld(p, 0); id > 0 {
		t.Fatalf("backpack after save slot0 = %d", id)
	}
	if empty, _ := h.state.batch8bIsEmpty(7); empty {
		t.Fatal("store empty after save")
	}
	if len(h.emitted("persistence:save")) != 1 {
		t.Fatalf("persistence emits = %v", h.emitted("persistence:save"))
	}
	if sess.edited {
		t.Fatal("session still edited after save")
	}

	// Withdraw 5 swords noted, All-but-1 coins, then
	// Save and Close.
	game.BankSetNoteWithdrawal(p, true)
	h.click(p, "items", 1, 3) // five
	if sess.inventory[0] == nil || sess.inventory[0].ID() != batch8bNote ||
		sess.inventory[0].Amount() != 5 || sess.storage[1] != nil {
		t.Fatalf("noted withdraw = %+v storage %v", sess.inventory[0], sess.storage[1])
	}
	h.click(p, "items", 0, 8) // all but 1
	if sess.storage[0].Amount != 1 || sess.inventory[1] == nil ||
		sess.inventory[1].Amount() != 999 {
		t.Fatalf("all-but-1 = storage %v held %+v", sess.storage[0], sess.inventory[1])
	}
	h.click(p, "close", -1, 1)
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("session survived Save and Close")
	}
	withdrawn := h.emitted("group-storage:withdrawn")
	if len(withdrawn) != 1 {
		t.Fatalf("withdrawn emits = %v", withdrawn)
	}
	items := withdrawn[0].(map[string]any)["items"].([]GroupStorageItem)
	if len(items) != 2 || items[0] != (GroupStorageItem{batch8bCoins, 999}) ||
		items[1] != (GroupStorageItem{batch8bSword, 5}) {
		t.Fatalf("withdrawn items = %v", items)
	}
	stored, _ := h.state.batch8bSlotsOf(7, 80)
	if stored[0] == nil || stored[0].Amount != 1 || stored[1] != nil {
		t.Fatalf("stored after close = %v %v", stored[0], stored[1])
	}
	if id, amount := batch8bHeld(p, 1); id != batch8bCoins || amount != 999 {
		t.Fatalf("backpack coins = %d x%d", id, amount)
	}
}

func TestBatch8BRefusals(t *testing.T) {
	h := batch8bNewHarness(t)
	h.state.membersWorld = false
	h.state.membersItemFn = func(id int) bool { return id == batch8bMemberItem }
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	batch8bGive(p, 0, batch8bJunk, 1)
	batch8bGive(p, 1, batch8bMemberItem, 1)
	meta := game.NewItem(batch8bSword, 1)
	meta.SetMetaValue("charges", json.RawMessage("3"))
	p.Inventory().SetItem(2, meta)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	h.sideClick(p, 0, 7)
	h.sideClick(p, 1, 7)
	h.sideClick(p, 2, 7)
	if !sender.said(batch8bMsgNotStorable) || !sender.said(batch8bMsgMembers) {
		t.Fatalf("refusal messages = %v", sender.messages)
	}
	if sess.edited {
		t.Fatal("refused deposits edited the session")
	}
	// A members item already stored can't come out on a
	// free-to-play world either.
	sess.storage[0] = &GroupStorageItem{ID: batch8bMemberItem, Amount: 1}
	h.click(p, "items", 0, 2)
	if sess.storage[0] == nil {
		t.Fatal("members item withdrawn on F2P")
	}
	// Examine still answers.
	h.click(p, "items", 0, 10)
	if !sender.said("Examine Members thing") {
		t.Fatalf("examine = %v", sender.messages)
	}
}

func TestBatch8BFullAndInventoryFull(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	for slot := 0; slot < 28; slot++ {
		batch8bGive(p, slot, batch8bSword, 1)
	}
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	for i := range sess.storage {
		sess.storage[i] = &GroupStorageItem{ID: batch8bCoins, Amount: 1}
	}
	h.sideClick(p, 0, 2)
	if !sender.said(batch8bMsgFull) {
		t.Fatalf("full message = %v", sender.messages)
	}
	// Withdraw into a full backpack.
	h.click(p, "items", 0, 2)
	if !sender.said(batch8bMsgInventoryFull) {
		t.Fatalf("inventory-full message = %v", sender.messages)
	}
	// Partial withdraw: one free slot, five swords.
	sess.inventory[0] = nil
	sess.storage[0] = &GroupStorageItem{ID: batch8bSword, Amount: 5}
	h.click(p, "items", 0, 3)
	if sess.storage[0].Amount != 4 || sess.inventory[0] == nil {
		t.Fatalf("partial withdraw storage = %v held %+v",
			sess.storage[0], sess.inventory[0])
	}
}

// --- Save guards and session ends ---

func TestBatch8BSaveGuards(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice", "Bob"}, nil)
	batch8bGive(p, 0, batch8bCoins, 100)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	h.sideClick(p, 0, 7)

	// The backpack changed behind the session: nothing
	// saves, copies refill.
	batch8bGive(p, 1, batch8bSword, 1)
	h.click(p, "save_button", -1, 1)
	if !sender.said(batch8bMsgChanged) || sess.edited {
		t.Fatalf("changed save = %v edited %v", sender.messages, sess.edited)
	}
	if empty, _ := h.state.batch8bIsEmpty(7); !empty {
		t.Fatal("changed save wrote the store")
	}

	// can-withdraw denial: reason said, copies refill.
	// (Asked only when a Save takes something out.)
	slots := batch8bEmptySlots(80)
	slots[0] = &GroupStorageItem{ID: batch8bSword, Amount: 1}
	if err := h.state.batch8bCommit(7, slots); err != nil {
		t.Fatal(err)
	}
	h.state.batch8bEndSession(p)
	h.open(p, group)
	sess = h.state.batch8bCurrent(p)
	h.click(p, "items", 0, 2)
	h.deny, h.denyReason = true, "Too much wealth."
	h.click(p, "save_button", -1, 1)
	if !sender.said("Too much wealth.") || sess.edited {
		t.Fatalf("denied save = %v edited %v", sender.messages, sess.edited)
	}
	h.deny = false

	// Closing without Save drops the copies.
	h.sideClick(p, 0, 7)
	h.state.batch8bInterfaceClosedEvent(game.InterfaceClosedEvent{
		Player: p, InterfaceID: 724,
	})
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("session survived interface close")
	}
	stored, _ := h.state.batch8bSlotsOf(7, 80)
	if stored[0] == nil || stored[0].ID != batch8bSword || stored[1] != nil {
		t.Fatalf("unsaved deposit reached the store: %v %v", stored[0], stored[1])
	}
	if id, amount := batch8bHeld(p, 0); id != batch8bCoins || amount != 100 {
		t.Fatalf("backpack after discard = %d x%d", id, amount)
	}
}

func TestBatch8BDepositOnlySaveGuard(t *testing.T) {
	h := batch8bNewHarness(t)
	slots := batch8bEmptySlots(80)
	slots[0] = &GroupStorageItem{ID: batch8bCoins, Amount: 50}
	if err := h.state.batch8bCommit(7, slots); err != nil {
		t.Fatal(err)
	}
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice", "Bob"}, nil)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	// Started leaving with it open: live() downgrades
	// access and tells the client.
	h.group(p, 7, []string{"Alice", "Bob"}, []bool{true, false})
	h.click(p, "compress", -1, 1)
	if sess.access != batch8bAccessDepositOnly {
		t.Fatalf("access after leaving = %d", sess.access)
	}
	if value, _ := sender.lastVarp(h.state.ids.if2); value != 1 {
		t.Fatalf("if2 after leaving = %d", value)
	}
	// Even a hand-moved withdrawal won't save.
	sess.storage[0].Amount = 40
	sess.edited = true
	h.click(p, "save_button", -1, 1)
	if !sender.said(batch8bMsgDepositOnly) {
		t.Fatalf("deposit-only save = %v", sender.messages)
	}
	stored, _ := h.state.batch8bSlotsOf(7, 80)
	if stored[0].Amount != 50 {
		t.Fatalf("stored = %v", stored[0])
	}
}

func TestBatch8BGroupChangedAndCanEnd(t *testing.T) {
	h := batch8bNewHarness(t)
	slots := batch8bEmptySlots(80)
	slots[0] = &GroupStorageItem{ID: batch8bCoins, Amount: 50}
	if err := h.state.batch8bCommit(7, slots); err != nil {
		t.Fatal(err)
	}
	canEnd := map[string]any{"groupId": 7, "allowed": true}
	h.state.batch8bCanEndEvent(canEnd)
	if canEnd["allowed"] != false || canEnd["reason"] != batch8bMsgNotEmpty {
		t.Fatalf("can-end = %v", canEnd)
	}
	typed := &GroupStorageCanEndEvent{GroupID: 9, Allowed: true}
	h.state.batch8bCanEndEvent(typed)
	if !typed.Allowed {
		t.Fatal("empty group can't end")
	}

	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	h.open(p, group)
	// Amount counts the saved storage.
	amount := map[string]any{"player": p, "itemId": batch8bCoins, "amount": 5}
	h.state.batch8bAnswerAmountEvent(amount)
	if amount["amount"] != 55 {
		t.Fatalf("amount = %v", amount)
	}
	// Popup closed re-sends the scratch varps.
	before := len(sender.varps)
	h.state.batch8bPopupClosedEvent(map[string]any{"player": p})
	if len(sender.varps) != before+4 {
		t.Fatalf("popup-closed varps = %v", sender.varps[before:])
	}
	// Disbanded: session shut out, record kept ended.
	h.state.batch8bGroupChangedEvent(map[string]any{
		"type": "disbanded", "groupId": 7,
	})
	if h.state.batch8bCurrent(p) != nil || !sender.said(batch8bMsgNoAccess) {
		t.Fatalf("disband left session: %v", sender.messages)
	}
	if h.state.batch8bEndedAt(7) != 123456 {
		t.Fatalf("endedAt = %d", h.state.batch8bEndedAt(7))
	}
	// Logout ends a session.
	h.open(p, group)
	h.state.batch8bEndSession(p)
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("logout left session")
	}
}

// --- Buttons, drags, bank door ---

func TestBatch8BSettingsAndAskAmount(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	batch8bGive(p, 0, batch8bCoins, 100)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)

	h.click(p, "note", -1, 1)
	h.click(p, "swap_insert", -1, 1)
	if !game.BankWithdrawAsNote(p) || !game.BankInsertMode(p) {
		t.Fatal("note/insert settings not set")
	}
	h.click(p, "quantity10", -1, 1)
	if game.BankQuantityMode(p) != 2 {
		t.Fatalf("quantity mode = %d", game.BankQuantityMode(p))
	}
	// Default op uses the preset (10).
	h.sideClick(p, 0, 1)
	if sess.storage[0] == nil || sess.storage[0].Amount != 10 {
		t.Fatalf("preset deposit = %v", sess.storage[0])
	}
	// "-X" asks, remembers, then moves.
	h.sideClick(p, 0, 6)
	if len(sender.prompts) != 1 || sender.prompts[0] != batch8bAmountPrompt {
		t.Fatalf("prompts = %v", sender.prompts)
	}
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("no amount action armed")
	}
	action.Execute(25)
	if game.BankCustomQuantity(p) != 25 || sess.storage[0].Amount != 35 {
		t.Fatalf("X deposit = custom %d storage %v",
			game.BankCustomQuantity(p), sess.storage[0])
	}
	// Quantity-X button with a remembered X just selects
	// the mode; op 2 asks without moving.
	h.click(p, "quantityx", -1, 2)
	if action := p.GetEnteredAmountAction(); action != nil {
		action.Execute(40)
	}
	if game.BankCustomQuantity(p) != 40 || sess.storage[0].Amount != 35 {
		t.Fatalf("quantityx ask moved items: custom %d storage %v",
			game.BankCustomQuantity(p), sess.storage[0])
	}
	// Unlocks unavailable without content, handled with.
	h.click(p, "storage_unlocks", -1, 1)
	if !sender.said(batch8bMsgUnlocks) {
		t.Fatalf("unlocks = %v", sender.messages)
	}
	h.unlocks = true
	before := len(sender.messages)
	h.click(p, "storage_unlocks", -1, 1)
	if len(sender.messages) != before {
		t.Fatalf("handled unlocks said %v", sender.messages[before:])
	}
}

func TestBatch8BDragAndCompress(t *testing.T) {
	h := batch8bNewHarness(t)
	p, _ := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	batch8bGive(p, 0, batch8bCoins, 5)
	batch8bGive(p, 2, batch8bSword, 1)
	h.open(p, group)
	sess := h.state.batch8bCurrent(p)
	sess.storage[0] = &GroupStorageItem{ID: batch8bCoins, Amount: 5}
	sess.storage[2] = &GroupStorageItem{ID: batch8bSword, Amount: 1}
	sess.storage[3] = &GroupStorageItem{ID: batch8bNote, Amount: 1}

	drag := func(widget int, from, to int) *plugins.WidgetActionEvent {
		ev := &plugins.WidgetActionEvent{Player: p, Packet: protocol.WidgetDrag{
			SourceWidgetID: int32(widget), TargetWidgetID: int32(widget),
			SourceSlot: from, TargetSlot: to,
		}}
		h.state.batch8bWidgetActionEvent(ev)
		return ev
	}
	// Swap drag in storage.
	if ev := drag(h.state.ids.components["items"], 0, 2); !ev.Handled ||
		sess.storage[0].ID != batch8bSword || sess.storage[2].ID != batch8bCoins {
		t.Fatalf("swap drag = %v %v handled %v", sess.storage[0], sess.storage[2], ev.Handled)
	}
	// Insert drag shifts the rest.
	game.BankSetInsertMode(p, true)
	drag(h.state.ids.components["items"], 3, 0)
	if sess.storage[0].ID != batch8bNote || sess.storage[1].ID != batch8bSword ||
		sess.storage[2] != nil || sess.storage[3].ID != batch8bCoins {
		t.Fatalf("insert drag = %v %v %v", sess.storage[0], sess.storage[1], sess.storage[3])
	}
	// Side-panel drag swaps held items.
	drag(h.state.ids.sideItems, 0, 2)
	if sess.inventory[0] == nil || sess.inventory[0].ID() != batch8bSword ||
		sess.inventory[2] == nil || sess.inventory[2].ID() != batch8bCoins {
		t.Fatalf("held drag = %+v %+v", sess.inventory[0], sess.inventory[2])
	}
	// Compress closes the gaps, in order.
	h.click(p, "compress", -1, 1)
	if sess.storage[0].ID != batch8bNote || sess.storage[1].ID != batch8bSword ||
		sess.storage[2].ID != batch8bCoins || sess.storage[3] != nil || !sess.edited {
		t.Fatalf("compress = %v %v %v", sess.storage[0], sess.storage[1], sess.storage[2])
	}
}

func TestBatch8BBankDoorAndBack(t *testing.T) {
	h := batch8bNewHarness(t)
	p, sender := h.player("Alice")
	h.group(p, 7, []string{"Alice"}, nil)
	batch8bGive(p, 0, batch8bCoins, 10)
	p.SetInterfaceId(12) // bank open
	ev := &plugins.WidgetActionEvent{Player: p, Packet: protocol.WidgetAction{
		WidgetID: int32(h.state.ids.bankStorageButton), ButtonNum: 1,
	}}
	h.state.batch8bWidgetActionEvent(ev)
	sess := h.state.batch8bCurrent(p)
	if !ev.Handled || sess == nil || !sess.fromBank {
		t.Fatalf("bank door = handled %v sess %+v", ev.Handled, sess)
	}
	if value, _ := sender.lastVarp(h.state.ids.if4); value != 1 {
		t.Fatalf("if4 back-to-bank = %d", value)
	}
	h.sideClick(p, 0, 7)
	h.click(p, "main_bank", -1, 1)
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("session survived Back to bank")
	}
	if empty, _ := h.state.batch8bIsEmpty(7); empty {
		t.Fatal("Back to bank didn't save")
	}
	if p.GetInterfaceId() != game.BankMainInterfaceID {
		t.Fatalf("interface after back = %d, want bank %d",
			p.GetInterfaceId(), game.BankMainInterfaceID)
	}
	// A non-Group-Ironman's bank click is the bank's.
	h.modes[p] = "none"
	ev = &plugins.WidgetActionEvent{Player: p, Packet: protocol.WidgetAction{
		WidgetID: int32(h.state.ids.bankStorageButton), ButtonNum: 1,
	}}
	h.state.batch8bWidgetActionEvent(ev)
	if ev.Handled {
		t.Fatal("bank button claimed for non-group-ironman")
	}
	// Open-from-bank with no group says so.
	delete(h.groups, p)
	h.modes[p] = "group"
	h.state.batch8bOpenFromBank(p)
	if !sender.said(batch8bMsgNotMember) {
		t.Fatalf("no-group bank door = %v", sender.messages)
	}
}

func TestBatch8BUnresolvedIDsFailClosed(t *testing.T) {
	h := batch8bNewHarness(t)
	h.state.ids.mainModal = -1
	p, _ := h.player("Alice")
	group := h.group(p, 7, []string{"Alice"}, nil)
	h.open(p, group)
	if h.state.batch8bCurrent(p) != nil {
		t.Fatal("session locked behind an unopened interface")
	}
}

// TestBatch8BCacheLeg reads the real rev-242 cache
// (BATCH8_B_CACHE_DIR): every gameval this entry
// resolves exists, and the transcribed fallbacks match.
func TestBatch8BCacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH8_B_CACHE_DIR")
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
	state := newBatch8bState()
	saved := batch8b
	batch8b = state
	defer func() { batch8b = saved }()
	SetDefinitionsBatch8B(defs)
	ids := state.ids
	t.Logf("ids: main=%d side=%d mainModal=%d sideModal=%d sideItems=%d universe=%d popup=%d bankBtn=%d bankPopup=%d if=%d,%d,%d,%d varbits note=%d insert=%d qty=%d req=%d edited=%d inv=%d,%d components=%v",
		ids.main, ids.side, ids.mainModal, ids.sideModal, ids.sideItems,
		ids.universe, ids.popup, ids.bankStorageButton, ids.bankPopupButton,
		ids.if1, ids.if2, ids.if3, ids.if4, ids.noteVarbit, ids.insertVarbit,
		ids.quantityVarbit, ids.requestedVarbit, ids.editedVarbit,
		ids.groupInv, ids.playerInv, ids.components)
	if ids.main != 724 || ids.side != 725 || ids.if1 != 261 ||
		ids.editedVarbit != 4602 {
		t.Fatalf("transcribed fallbacks drifted: %+v", ids)
	}
	if ids.mainModal < 0 || ids.sideModal < 0 || ids.sideItems < 0 ||
		ids.universe < 0 || ids.popup < 0 || ids.bankStorageButton < 0 ||
		ids.bankPopupButton < 0 || ids.if2 < 0 || ids.if3 < 0 || ids.if4 < 0 ||
		ids.groupInv < 0 || ids.playerInv < 0 {
		t.Fatalf("unresolved ids: %+v", ids)
	}
	for _, name := range batch8bButtons {
		uid, ok := ids.components[name]
		if !ok || uid>>16 != ids.main {
			t.Fatalf("component %s = %d, %v", name, uid, ok)
		}
	}
	if ids.sideItems>>16 != ids.side {
		t.Fatalf("sideItems = %d", ids.sideItems)
	}
	// A members item exists in cache and reads as one.
	found := false
	for id := 0; id < defs.GetCounts().Items && !found; id++ {
		if item := defs.GetItem(id); item != nil && item.IsMembers {
			found = state.batch8bIsMembersItem(id)
		}
	}
	if !found {
		t.Fatal("no members item read through the cache")
	}
}
