package session

import (
	"bytes"
	"encoding/binary"
	"testing"

	"osrs-go-server/internal/protocol"
)

// TSPS payload builders mirroring the server encoders.

func tspsSlot(slot, item, quantity int) []byte {
	b := []byte{byte(slot >> 8), byte(slot), byte((item + 1) >> 8), byte(item + 1)}
	if quantity >= 255 {
		var q [4]byte
		binary.BigEndian.PutUint32(q[:], uint32(int32(quantity)))
		return append(append(b, 255), q[:]...)
	}
	return append(b, byte(quantity))
}

func tspsU16(v int) []byte { return []byte{byte(v >> 8), byte(v)} }

func tspsI32(v int) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(int32(v)))
	return b[:]
}

func joinBytes(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func checkMsgs(t *testing.T, msgs []Message, want ...Message) {
	t.Helper()
	if len(msgs) != len(want) {
		t.Fatalf("got %d messages %v, want %d", len(msgs), msgNames(msgs), len(want))
	}
	for i := range want {
		if _, err := validate(msgs[i]); err != nil {
			t.Errorf("message %d %s fails prot validation: %v", i, msgs[i].Name, err)
		}
		if msgs[i].Name != want[i].Name || !bytes.Equal(msgs[i].Payload, want[i].Payload) {
			t.Errorf("message %d = %s % x, want %s % x", i, msgs[i].Name, msgs[i].Payload, want[i].Name, want[i].Payload)
		}
	}
}

func msgNames(msgs []Message) []string {
	names := make([]string, len(msgs))
	for i, m := range msgs {
		names[i] = m.Name
	}
	return names
}

func handleItems(t *testing.T, d *DownItems, opcode byte, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: payload})
	if err != nil {
		t.Fatalf("opcode %d: %v", opcode, err)
	}
	if !handled {
		t.Fatalf("opcode %d not handled", opcode)
	}
	return msgs
}

var emptyFullSlot = []byte{0x80, 0x80, 0x00} // count 0 (+128), empty item -1+1=0 (lo+128, hi)

func repeat(b []byte, n int) []byte {
	var out []byte
	for ; n > 0; n-- {
		out = append(out, b...)
	}
	return out
}

func TestDownItemsInventorySnapshotAndWeight(t *testing.T) {
	weights := map[int]int{4151: 1500, 995: 10}
	d := NewDownItems(func(item int) int { return weights[item] })
	payload := joinBytes(tspsU16(2), tspsSlot(0, 4151, 1), tspsSlot(2, 995, 100000))
	msgs := handleItems(t, d, protocol.ServerInventorySnapshot, payload)
	full := joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0x00, 93, 0x00, 28},
		[]byte{0x81, 0xb8, 0x10},                         // slot 0: count 1, item 4151
		emptyFullSlot,                                    // slot 1
		[]byte{0x7f, 0x01, 0x00, 0xa0, 0x86, 0x64, 0x03}, // slot 2: count 255+ i32, item 995
		repeat(emptyFullSlot, 25),
	)
	// 1500g + 10g (per slot, not per coin) = 1kg.
	checkMsgs(t, msgs,
		Message{Name: "UPDATE_INV_FULL", Payload: full},
		Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0x00, 0x01}},
	)
	if got := d.Carried(995); got != 100000 {
		t.Errorf("Carried(995) = %d, want 100000", got)
	}
	if got := d.Carried(4151); got != 1 {
		t.Errorf("Carried(4151) = %d, want 1", got)
	}
}

func TestDownItemsPartial(t *testing.T) {
	weights := map[int]int{4151: 1500, 995: 10}
	d := NewDownItems(func(item int) int { return weights[item] })
	handleItems(t, d, protocol.ServerInventorySnapshot,
		joinBytes(tspsU16(2), tspsSlot(0, 4151, 1), tspsSlot(2, 995, 100000)))

	// Emptying slot 0: smart slot, p2 0; weight drops to 0kg.
	msgs := handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(0, -1, 0))
	checkMsgs(t, msgs,
		Message{Name: "UPDATE_INV_PARTIAL", Payload: []byte{0xff, 0xff, 0xff, 0xff, 0x00, 93, 0x00, 0x00, 0x00}},
		Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0x00, 0x00}},
	)
	// Count at 255+ carries the i32 form; no weight change, no resend.
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(2, 995, 300))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_PARTIAL", Payload: joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0x00, 93, 0x02, 0x03, 0xe4, 255}, tspsI32(300))})
	// Small count.
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(2, 995, 7))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_PARTIAL", Payload: []byte{
		0xff, 0xff, 0xff, 0xff, 0x00, 93, 0x02, 0x03, 0xe4, 0x07}})
}

func TestDownItemsPartialFallbacks(t *testing.T) {
	d := NewDownItems(nil)
	// Bank slot before any snapshot: full of size slot+1.
	msgs := handleItems(t, d, protocol.ServerBankSlot, joinBytes(tspsSlot(5, 4151, 1), []byte{0x03}))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_FULL", Payload: joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0x00, 95, 0x00, 0x06},
		repeat(emptyFullSlot, 5), []byte{0x81, 0xb8, 0x10})})
	// Inventory slot past the container end grows the full update.
	handleItems(t, d, protocol.ServerInventorySnapshot, tspsU16(0))
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(40, 4151, 1))
	if len(msgs) == 0 || msgs[0].Name != "UPDATE_INV_FULL" {
		t.Fatalf("past-end partial = %v, want UPDATE_INV_FULL first", msgNames(msgs))
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[6:8]); got != 41 {
		t.Errorf("grown capacity = %d, want 41", got)
	}
	// After stop-transmit the container is gone, so a partial is a
	// full again; the stop itself always sends.
	msgs = handleItems(t, d, protocol.ServerInventoryStopTransmit, tspsU16(93))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: []byte{0x00, 93}})
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(0, 4151, 1))
	if msgs[0].Name != "UPDATE_INV_FULL" {
		t.Errorf("partial after stop = %v, want UPDATE_INV_FULL first", msgNames(msgs))
	}
	// Stopping an unknown inventory still sends.
	msgs = handleItems(t, d, protocol.ServerInventoryStopTransmit, tspsU16(777))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: tspsU16(777)})
}

func TestDownItemsBankAndCollectionLog(t *testing.T) {
	d := NewDownItems(nil)
	// Capacity wins over the highest slot; flag bytes are dropped.
	payload := joinBytes(tspsU16(800), tspsU16(1), tspsSlot(0, 4151, 1), []byte{0x05})
	msgs := handleItems(t, d, protocol.ServerBankSnapshot, payload)
	if len(msgs) != 1 || msgs[0].Name != "UPDATE_INV_FULL" {
		t.Fatalf("bank snapshot = %v", msgNames(msgs))
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[4:6]); got != 95 {
		t.Errorf("bank inventory id = %d, want 95", got)
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[6:8]); got != 800 {
		t.Errorf("bank capacity = %d, want 800", got)
	}
	if want := 8 + 3*800; len(msgs[0].Payload) != want {
		t.Errorf("bank payload = %d bytes, want %d", len(msgs[0].Payload), want)
	}
	// Bank partial patches the existing container, no weight packet.
	msgs = handleItems(t, d, protocol.ServerBankSlot, joinBytes(tspsSlot(799, 995, 2), []byte{0x00}))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_PARTIAL", Payload: []byte{
		0xff, 0xff, 0xff, 0xff, 0x00, 95, 0x83, 0x1f, 0x03, 0xe4, 0x02}}) // slot 799 smart

	// Collection log: capacity is max slot + 1, item id not +1 based.
	payload = joinBytes(tspsU16(1), tspsU16(5), tspsU16(4151), tspsI32(3))
	msgs = handleItems(t, d, protocol.ServerCollectionLogSnapshot, payload)
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_FULL", Payload: joinBytes(
		[]byte{0xff, 0xff, 0xff, 0xff, 0x02, 0x6c, 0x00, 0x06},
		repeat(emptyFullSlot, 5), []byte{0x83, 0xb8, 0x10})})
	// Empty collection log: capacity 0, header only.
	msgs = handleItems(t, d, protocol.ServerCollectionLogSnapshot, tspsU16(0))
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_FULL", Payload: []byte{
		0xff, 0xff, 0xff, 0xff, 0x02, 0x6c, 0x00, 0x00}})
}

func shopOpenPayload(trailer int, withTrailer bool) []byte {
	stock := joinBytes(tspsU16(0), tspsU16(995), tspsI32(10), tspsI32(10), tspsI32(1), tspsI32(1))
	payload := joinBytes([]byte("general\x00General Store\x00"), tspsU16(995),
		[]byte{1, 0, 0}, tspsU16(1), stock)
	if withTrailer {
		payload = append(payload, tspsU16(trailer)...)
	}
	return payload
}

func TestDownItemsShop(t *testing.T) {
	d := NewDownItems(nil)
	// No trailer: shop inventory 516, size 40.
	msgs := handleItems(t, d, protocol.ServerShopOpen, shopOpenPayload(0, false))
	if len(msgs) != 1 || msgs[0].Name != "UPDATE_INV_FULL" {
		t.Fatalf("shop open = %v", msgNames(msgs))
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[4:6]); got != 516 {
		t.Errorf("shop inventory = %d, want 516", got)
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[6:8]); got != 40 {
		t.Errorf("shop capacity = %d, want 40", got)
	}
	msgs = handleItems(t, d, protocol.ServerShopClose, nil)
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: tspsU16(516)})

	// Trailer inventory, then a different one: old is stopped first.
	handleItems(t, d, protocol.ServerShopOpen, shopOpenPayload(517, true))
	msgs = handleItems(t, d, protocol.ServerShopOpen, shopOpenPayload(518, true))
	if got := msgNames(msgs); len(got) != 2 || got[0] != "UPDATE_INV_STOPTRANSMIT" || got[1] != "UPDATE_INV_FULL" {
		t.Fatalf("shop switch = %v", got)
	}
	if !bytes.Equal(msgs[0].Payload, tspsU16(517)) {
		t.Errorf("stopped % x, want 517", msgs[0].Payload)
	}
	msgs = handleItems(t, d, protocol.ServerShopClose, nil)
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: tspsU16(518)})
	// Close with nothing open stops the default shop.
	msgs = handleItems(t, d, protocol.ServerShopClose, nil)
	checkMsgs(t, msgs, Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: tspsU16(516)})
}

func TestDownItemsScriptInventoriesAndEquipment(t *testing.T) {
	d := NewDownItems(nil)
	// Equipment from appearance: worn slots 0 and 3, ring 12, ammo 13.
	app := &Appearance{Ring: 6583, Ammo: 892, AmmoQuantity: 50}
	for i := range app.Objs {
		app.Objs[i] = -1
	}
	app.Objs[0] = 4151
	app.Objs[3] = 1187
	msgs := d.SelfAppearance(app)
	if len(msgs) != 2 || msgs[0].Name != "UPDATE_INV_FULL" || msgs[1].Name != "UPDATE_RUNWEIGHT" {
		t.Fatalf("self appearance = %v", msgNames(msgs))
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[4:6]); got != 94 {
		t.Errorf("equipment id = %d, want 94", got)
	}
	if got := binary.BigEndian.Uint16(msgs[0].Payload[6:8]); got != 14 {
		t.Errorf("equipment capacity = %d, want 14", got)
	}
	slotBytes := func(i int) []byte { return msgs[0].Payload[8+3*i : 8+3*i+3] }
	if !bytes.Equal(slotBytes(0), []byte{0x81, 0xb8, 0x10}) { // 4151 x1
		t.Errorf("slot 0 = % x", slotBytes(0))
	}
	if !bytes.Equal(slotBytes(12), []byte{0x81, 0x38, 0x19}) { // 6583+1: lo+128, hi
		t.Errorf("ring slot = % x", slotBytes(12))
	}
	if slotBytes(13)[0] != byte(50+128) {
		t.Errorf("ammo count byte = % x, want 50+128", slotBytes(13))
	}
	// Ammo quantity floors at 1.
	app.AmmoQuantity = 0
	msgs = d.SelfAppearance(app)
	if msgs[0].Payload[8+3*13] != byte(1+128) {
		t.Errorf("ammo floor byte = % x", msgs[0].Payload[8+3*13])
	}

	// Script bundle carrying 94 switches equipment to server-sent.
	bundle := joinBytes([]byte{2},
		tspsU16(94), tspsU16(14), tspsU16(1), tspsSlot(0, 4151, 1),
		tspsU16(600), tspsU16(5), tspsU16(0))
	msgs, err := d.ScriptInventories(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got := msgNames(msgs); len(got) != 2 || got[0] != "UPDATE_INV_FULL" || got[1] != "UPDATE_INV_FULL" {
		t.Fatalf("script inventories = %v", got)
	}
	if got := binary.BigEndian.Uint16(msgs[1].Payload[4:6]); got != 600 {
		t.Errorf("second script inventory = %d, want 600", got)
	}
	if msgs := d.SelfAppearance(app); msgs != nil {
		t.Errorf("appearance after server equipment = %v, want nil", msgNames(msgs))
	}
	if msgs, err := d.ScriptInventories([]byte{1, 0}); err == nil || msgs != nil {
		t.Errorf("truncated bundle = %v, %v; want error", msgNames(msgs), err)
	}
}

func TestDownItemsWeightEdges(t *testing.T) {
	weights := map[int]int{1: 999, 2: 1, 3: -1500}
	d := NewDownItems(func(item int) int { return weights[item] })
	msgs := handleItems(t, d, protocol.ServerInventorySnapshot,
		joinBytes(tspsU16(1), tspsSlot(0, 1, 1)))
	checkMsgs(t, msgs[1:], Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0, 0}})
	// 999g + 1g crosses into 1kg.
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(1, 2, 1))
	checkMsgs(t, msgs[1:], Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0, 1}})
	// Negative totals truncate toward zero: -1499g and -1500g are
	// both -1kg, so the second change sends no weight packet.
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(0, 3, 1))
	checkMsgs(t, msgs[1:], Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0xff, 0xff}})
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(1, -1, 0))
	checkMsgs(t, msgs[1:])
	msgs = handleItems(t, d, protocol.ServerInventorySlot, tspsSlot(0, -1, 0))
	checkMsgs(t, msgs[1:], Message{Name: "UPDATE_RUNWEIGHT", Payload: []byte{0, 0}})
}

func TestDownItemsMalformedAndUnhandled(t *testing.T) {
	d := NewDownItems(nil)
	handleItems(t, d, protocol.ServerInventorySnapshot,
		joinBytes(tspsU16(1), tspsSlot(0, 4151, 1)))
	msgs, handled, err := d.Handle(protocol.Packet{
		Opcode:  protocol.ServerInventorySnapshot,
		Payload: joinBytes(tspsU16(2), tspsSlot(0, 995, 1)), // second slot missing
	})
	if err == nil || !handled || msgs != nil {
		t.Fatalf("truncated snapshot = %v handled=%v err=%v", msgNames(msgs), handled, err)
	}
	if got := d.Carried(4151); got != 1 {
		t.Errorf("state changed on malformed packet: Carried(4151) = %d", got)
	}
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerRunEnergy}); handled || err != nil {
		t.Errorf("RUN_ENERGY handled=%v err=%v, want unhandled", handled, err)
	}
	if _, handled, _ := d.Handle(protocol.Packet{Opcode: protocol.ServerShopSlot}); handled {
		t.Error("SHOP_SLOT handled, want unhandled (no Kotlin handler)")
	}
}

// Ground items.

func tspsGroundStack(id, item, quantity, x, z, level, privateUntil, expires, ownership int, private bool, ops int) []byte {
	priv := byte(0)
	if private {
		priv = 1
	}
	return joinBytes(tspsI32(id), tspsU16(item), tspsI32(quantity), tspsU16(x), tspsU16(z),
		[]byte{byte(level)}, tspsI32(0), tspsI32(privateUntil), tspsI32(expires), tspsI32(0),
		[]byte{priv, byte(ownership), byte(ops)})
}

func handleGround(t *testing.T, g *DownGroundItems, opcode byte, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := g.Handle(protocol.Packet{Opcode: opcode, Payload: payload})
	if err != nil {
		t.Fatalf("opcode %d: %v", opcode, err)
	}
	if !handled {
		t.Fatalf("opcode %d not handled", opcode)
	}
	return msgs
}

func TestDownGroundItemsLifecycle(t *testing.T) {
	g := NewDownGroundItems()
	g.Tick(1000)
	if msgs := g.Rebuild(400, 400); len(msgs) != 0 {
		t.Fatalf("empty rebuild = %v", msgNames(msgs))
	}
	stack := tspsGroundStack(7, 4151, 2, 3200, 3200, 0, 1100, 1500, 1, false, 0x15)
	msgs := handleGround(t, g, protocol.ServerGroundItems, joinBytes(tspsI32(1), tspsU16(1), stack))
	checkMsgs(t, msgs, Message{Name: "OBJ_ADD_SPECIFIC", Payload: []byte{
		0x80,       // never public 0, +128
		0x00, 0x64, // 100 ticks until public
		0x80, 0x0c, 0x20, 0x03, // coord grid little-endian
		0xf4, 0x01, // 500 ticks until despawn, little-endian
		127,        // ownership 1, 128-v
		0xb7, 0x10, // item 4151, lo+128 then hi
		107,                    // op flags 0x15, 128-v
		0x00, 0x00, 0x00, 0x02, // quantity
	}})
	// Identical snapshot: nothing to say.
	msgs = handleGround(t, g, protocol.ServerGroundItems, joinBytes(tspsI32(2), tspsU16(1), stack))
	if len(msgs) != 0 {
		t.Fatalf("identical snapshot = %v", msgNames(msgs))
	}
	// Quantity-only delta: OBJ_COUNT.
	msgs = handleGround(t, g, protocol.ServerGroundItemsDelta, joinBytes(tspsI32(3), tspsU16(1),
		tspsGroundStack(7, 4151, 5, 3200, 3200, 0, 1100, 1500, 1, false, 0x15), tspsU16(0)))
	checkMsgs(t, msgs, Message{Name: "OBJ_COUNT_SPECIFIC", Payload: []byte{
		0x00, 0x00, 0x05, 0x00, // new qty, byte order 2,3,0,1
		0x37, 0x10, // item little-endian
		0x00, 0x00, 0x02, 0x00, // old qty
		0x80, 0x0c, 0x20, 0x03,
	}})
	// Ops-only delta: OBJ_ENABLED_OPS.
	msgs = handleGround(t, g, protocol.ServerGroundItemsDelta, joinBytes(tspsI32(4), tspsU16(1),
		tspsGroundStack(7, 4151, 5, 3200, 3200, 0, 1100, 1500, 1, false, 0x1f), tspsU16(0)))
	checkMsgs(t, msgs, Message{Name: "OBJ_ENABLED_OPS_SPECIFIC", Payload: []byte{
		0x10, 0xb7, // item hi, lo+128
		byte(0x1f + 128),
		0x80, 0x0c, 0x20, 0x03,
	}})
	// Removal: OBJ_DEL with quantity and big-endian coord.
	msgs = handleGround(t, g, protocol.ServerGroundItemsDelta,
		joinBytes(tspsI32(5), tspsU16(0), tspsU16(1), tspsI32(7)))
	checkMsgs(t, msgs, Message{Name: "OBJ_DEL_SPECIFIC", Payload: []byte{
		0x00, 0x00, 0x00, 0x05,
		0x03, 0x20, 0x0c, 0x80,
		0x10, 0x37,
	}})
}

func TestDownGroundItemsSceneAndRebuild(t *testing.T) {
	g := NewDownGroundItems()
	g.Tick(0)
	g.Rebuild(400, 400) // scene origin 3152,3152, size 104
	near := tspsGroundStack(1, 995, 1, 3200, 3200, 0, 0, 100, 0, true, 0)
	far := tspsGroundStack(2, 995, 1, 4000, 4000, 0, 0, 100, 0, false, 0)
	msgs := handleGround(t, g, protocol.ServerGroundItems,
		joinBytes(tspsI32(1), tspsU16(2), near, far))
	if len(msgs) != 1 || msgs[0].Name != "OBJ_ADD_SPECIFIC" {
		t.Fatalf("scene filter = %v, want one add", msgNames(msgs))
	}
	if msgs[0].Payload[0] != 129 {
		t.Errorf("private never-public byte = %d, want 129", msgs[0].Payload[0])
	}
	// Rebuild over the far stack: delete the shown one, add the far.
	msgs = g.Rebuild(500, 500) // origin 3952,3952
	if got := msgNames(msgs); len(got) != 2 || got[0] != "OBJ_DEL_SPECIFIC" || got[1] != "OBJ_ADD_SPECIFIC" {
		t.Fatalf("rebuild = %v, want del then add", got)
	}
	// Rebuild in place resends the same stack.
	msgs = g.Rebuild(500, 500)
	if got := msgNames(msgs); len(got) != 2 || got[0] != "OBJ_DEL_SPECIFIC" || got[1] != "OBJ_ADD_SPECIFIC" {
		t.Fatalf("rebuild in place = %v, want del then add", got)
	}
}

func TestDownGroundItemsAmbiguousGroup(t *testing.T) {
	g := NewDownGroundItems()
	g.Rebuild(400, 400)
	a := tspsGroundStack(1, 995, 1, 3200, 3200, 0, 0, 100, 0, false, 0x01)
	b := tspsGroundStack(2, 995, 1, 3200, 3200, 0, 0, 100, 0, false, 0x02)
	msgs := handleGround(t, g, protocol.ServerGroundItems,
		joinBytes(tspsI32(1), tspsU16(2), a, b))
	if len(msgs) != 2 {
		t.Fatalf("two stacks = %v, want two adds", msgNames(msgs))
	}
	// Removing one of an identical tile/item pair rebuilds the
	// group atomically: both deleted, survivor re-added with its
	// own flags.
	msgs = handleGround(t, g, protocol.ServerGroundItemsDelta,
		joinBytes(tspsI32(2), tspsU16(0), tspsU16(1), tspsI32(1)))
	if got := msgNames(msgs); len(got) != 3 || got[0] != "OBJ_DEL_SPECIFIC" ||
		got[1] != "OBJ_DEL_SPECIFIC" || got[2] != "OBJ_ADD_SPECIFIC" {
		t.Fatalf("ambiguous removal = %v, want del del add", got)
	}
	if msgs[2].Payload[12] != byte(128-0x02) {
		t.Errorf("survivor op flags byte = %d, want %d", msgs[2].Payload[12], 128-0x02)
	}
	// Malformed delta leaves state alone.
	if _, handled, err := g.Handle(protocol.Packet{
		Opcode: protocol.ServerGroundItemsDelta, Payload: tspsI32(3)}); err == nil || !handled {
		t.Errorf("truncated delta handled=%v err=%v", handled, err)
	}
	if _, handled, _ := g.Handle(protocol.Packet{Opcode: protocol.ServerInventorySnapshot}); handled {
		t.Error("inventory opcode handled by ground items")
	}
}

func TestDownStockMarket(t *testing.T) {
	m := NewDownStockMarket()
	for varp, want := range map[int]bool{7899: false, 7900: true, 7955: true, 7956: false} {
		if got := m.IsOfferVarp(varp); got != want {
			t.Errorf("IsOfferVarp(%d) = %v, want %v", varp, got, want)
		}
	}
	if _, ok := m.SetVarp(7899, 1); ok {
		t.Error("SetVarp outside offer range ok")
	}
	// Slot 2 fields: price, quantity, traded qty, traded gold,
	// sell, status, item. Selling status 2 becomes 10.
	base := 7900 + 2*7
	var msg Message
	for field, value := range map[int]int{0: 100, 1: 10, 2: 3, 3: 300, 4: 1, 5: 2, 6: 4151} {
		var ok bool
		msg, ok = m.SetVarp(base+field, value)
		if !ok {
			t.Fatalf("SetVarp field %d not ok", field)
		}
	}
	// Map order is random; restate status last for a stable check.
	msg, _ = m.SetVarp(base+5, 2)
	checkMsgs(t, []Message{msg}, Message{Name: "UPDATE_STOCKMARKET_SLOT_V2", Payload: joinBytes(
		[]byte{2, 7, 2, 10}, tspsU16(4151),
		[]byte{0, 0, 0, 0, 0, 0, 0, 100}, // price p8
		tspsI32(10), tspsI32(3),
		[]byte{0, 0, 0, 0, 0, 0, 0x01, 0x2c}, // traded gold p8
		tspsI32(0),
	)})
	// Status 0 stays 0 even when selling; buying status passes through.
	msg, _ = m.SetVarp(base+5, 0)
	if msg.Payload[3] != 0 {
		t.Errorf("empty selling status = %d, want 0", msg.Payload[3])
	}
	m.SetVarp(base+4, 0)
	msg, _ = m.SetVarp(base+5, 5)
	if msg.Payload[3] != 5 {
		t.Errorf("bought status = %d, want 5", msg.Payload[3])
	}
}
