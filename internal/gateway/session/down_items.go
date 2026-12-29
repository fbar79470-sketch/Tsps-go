package session

import (
	"encoding/binary"
	"fmt"
	"sort"

	"osrs-go-server/internal/protocol"
)

// Down translators for inventories, ground items and the Grand
// Exchange, transcribed from the Kotlin gateway's down/Items.kt
// (Items, GroundItems, StockMarket) and COVERAGE.md rows 50-56,
// 150/152, 190, equipment 94 and GE varps 7900-7955.
//
// TSPS has its own packets for the main inventory, bank, shop and
// collection log, and sends other inventories by their OSRS ids on
// WIDGET_RUN_SCRIPT; all become UPDATE_INV packets. Worn equipment
// never has its own packet: it comes from the local player's
// appearance unless TSPS sends inventory 94 itself. Ground items
// arrive as absolute-tile stacks keyed by TSPS stack id and become
// OBJ_*_SPECIFIC for the stacks inside the client's scene. GE
// offers live in varps past the cache's count and become
// UPDATE_STOCKMARKET_SLOT_V2.
//
// The OSRS payload layouts are the rev-242 rsprot encoder layouts
// (UpdateInvFull/Partial/StopTransmit, UpdateRunWeight,
// Obj{Add,Del,Count,EnabledOps}Specific, UpdateStockMarketSlotV2),
// recovered from the encoder classes in the local Gradle cache the
// same way prot/tables_gen.go was: field order plus the
// JagexByteBufExtensions transforms (Alt1 = +128, Alt3 = 128-v for
// bytes; p2Alt1 little-endian, p2Alt2 hi then lo+128, p2Alt3 lo+128
// then hi; p4Alt1 little-endian, p4Alt3 byte order 2,3,0,1;
// pSmart1or2 one byte below 128, else a short with 0x8000 set).
// Fixed-size payloads sum to their prot Size (17/10/14/7/2/34).
//
// Not here, by design: RUN_ENERGY (81) is GatewaySession's own
// handling in Kotlin, not Items.kt — only the weight half lives
// here, computed from cache obj weights because TSPS never sends
// it. SHOP_SLOT (151) and SHOP_MODE (153) have no Kotlin handler
// either; stock changes arrive as a fresh SHOP_OPEN.

// OSRS inventory ids the translators emit.
const (
	InvIDInventory     = 93
	InvIDEquipment     = 94
	InvIDBank          = 95
	InvIDShop          = 516
	InvIDCollectionLog = 620
)

const (
	downItemsInventorySize = 28
	downItemsEquipmentSize = 14
	downItemsShopSize      = 40
	downItemsRingSlot      = 12
	downItemsAmmoSlot      = 13
)

// ItemWeightFunc returns an item's weight in grams from the cache
// obj definition (Kotlin ObjTypes[id].weight). A nil func weighs
// everything at zero, which still emits the initial
// UPDATE_RUNWEIGHT; the wiring should supply real cache weights.
type ItemWeightFunc func(item int) int

// downItemSlot is one decoded TSPS item slot; Item is -1 for empty.
type downItemSlot struct {
	slot     int
	item     int
	quantity int
}

// downItemsReader is a bounds-checked big-endian cursor over a TSPS
// payload, the analogue of Kotlin's TspsReader. Reads past the end
// latch an error instead of panicking; callers check err once.
type downItemsReader struct {
	data []byte
	off  int
	err  error
}

func (r *downItemsReader) remaining() int { return len(r.data) - r.off }

func (r *downItemsReader) take(n int) []byte {
	if r.err != nil {
		return make([]byte, n)
	}
	if r.remaining() < n {
		r.err = fmt.Errorf("session: truncated items payload at %d, want %d more bytes", r.off, n-r.remaining())
		return make([]byte, n)
	}
	b := r.data[r.off : r.off+n]
	r.off += n
	return b
}

func (r *downItemsReader) u8() int  { return int(r.take(1)[0]) }
func (r *downItemsReader) u16() int { return int(binary.BigEndian.Uint16(r.take(2))) }
func (r *downItemsReader) i32() int { return int(int32(binary.BigEndian.Uint32(r.take(4)))) }

// str reads a NUL-terminated latin1 string (TspsReader.string).
func (r *downItemsReader) str() string {
	if r.err != nil {
		return ""
	}
	start := r.off
	for r.off < len(r.data) && r.data[r.off] != 0 {
		r.off++
	}
	if r.off >= len(r.data) {
		r.err = fmt.Errorf("session: unterminated string in items payload at %d", start)
		return ""
	}
	s := string(r.data[start:r.off])
	r.off++
	return s
}

// slot reads TSPS's item slot: u16 slot, u16 item+1, u8 count
// (255: an i32 count follows).
func (r *downItemsReader) slot() downItemSlot {
	s := downItemSlot{slot: r.u16(), item: r.u16() - 1}
	if small := r.u8(); small == 255 {
		s.quantity = r.i32()
	} else {
		s.quantity = small
	}
	return s
}

// DownItems is the Items translator: container state for every
// inventory it has sent, the last run weight, and the shop's
// current inventory id. Not safe for concurrent use; the session
// serialises packet handling.
type DownItems struct {
	weightOf            ItemWeightFunc
	inventories         map[int][]*downItemSlot
	weightKg            int
	weightSent          bool
	shopInventory       int
	shopOpen            bool
	equipmentFromServer bool
}

// NewDownItems builds an Items translator. weightOf supplies cache
// obj weights in grams for UPDATE_RUNWEIGHT; nil weighs zero.
func NewDownItems(weightOf ItemWeightFunc) *DownItems {
	return &DownItems{weightOf: weightOf, inventories: make(map[int][]*downItemSlot)}
}

// Handle translates one TSPS server packet. handled is false for
// opcodes this translator does not own. A malformed owned packet
// returns an error and leaves the container state untouched:
// parsing completes before any state changes or messages are built.
func (d *DownItems) Handle(packet protocol.Packet) (msgs []Message, handled bool, err error) {
	r := &downItemsReader{data: packet.Payload}
	switch packet.Opcode {
	case protocol.ServerInventorySnapshot:
		slots := make([]downItemSlot, 0)
		for n := r.u16(); n > 0; n-- {
			slots = append(slots, r.slot())
		}
		if r.err != nil {
			return nil, true, r.err
		}
		return d.full(InvIDInventory, downItemsInventorySize, slots), true, nil
	case protocol.ServerInventorySlot:
		slot := r.slot()
		if r.err != nil {
			return nil, true, r.err
		}
		return d.partial(InvIDInventory, slot), true, nil
	case protocol.ServerBankSnapshot:
		capacity := r.u16()
		slots := make([]downItemSlot, 0)
		for n := r.u16(); n > 0; n-- {
			slots = append(slots, r.slot())
			r.u8() // tab/placeholder flags: tabs are varbits, placeholders their own obj ids
		}
		if r.err != nil {
			return nil, true, r.err
		}
		return d.full(InvIDBank, capacity, slots), true, nil
	case protocol.ServerBankSlot:
		slot := r.slot()
		r.u8() // tab/placeholder flags, as above
		if r.err != nil {
			return nil, true, r.err
		}
		return d.partial(InvIDBank, slot), true, nil
	case protocol.ServerCollectionLogSnapshot:
		slots := make([]downItemSlot, 0)
		for n := r.u16(); n > 0; n-- {
			slots = append(slots, downItemSlot{slot: r.u16(), item: r.u16(), quantity: r.i32()})
		}
		if r.err != nil {
			return nil, true, r.err
		}
		capacity := 0
		for _, s := range slots {
			if s.slot+1 > capacity {
				capacity = s.slot + 1
			}
		}
		return d.full(InvIDCollectionLog, capacity, slots), true, nil
	case protocol.ServerShopOpen:
		r.str() // shop key
		r.str() // name: the interface shows it from TSPS's own IF_SETTEXT
		r.u16() // currency
		r.u8()  // general store
		r.u8()  // buy mode
		r.u8()  // sell mode
		slots := make([]downItemSlot, 0)
		for n := r.u16(); n > 0; n-- {
			s := downItemSlot{slot: r.u16(), item: r.u16(), quantity: r.i32()}
			r.i32() // default stock; the client works prices out itself
			r.i32() // buy price
			r.i32() // sell price
			slots = append(slots, s)
		}
		// shop_main_init watches this native inventory; older
		// servers omit the trailer and the shop is 516.
		inventory := InvIDShop
		if r.remaining() >= 2 {
			inventory = r.u16()
		}
		if r.err != nil {
			return nil, true, r.err
		}
		if d.shopOpen && d.shopInventory != inventory {
			msgs = append(msgs, d.stop(d.shopInventory))
		}
		d.shopInventory, d.shopOpen = inventory, true
		return append(msgs, d.full(inventory, downItemsShopSize, slots)...), true, nil
	case protocol.ServerInventoryStopTransmit:
		inventory := r.u16()
		if r.err != nil {
			return nil, true, r.err
		}
		return []Message{d.stop(inventory)}, true, nil
	case protocol.ServerShopClose:
		inventory := InvIDShop
		if d.shopOpen {
			inventory = d.shopInventory
		}
		d.shopOpen = false
		return []Message{d.stop(inventory)}, true, nil
	default:
		return nil, false, nil
	}
}

// ScriptInventories translates the inventories section of a
// WIDGET_RUN_SCRIPT bundle: u8 count, then per inventory u16 inv,
// u16 capacity, u16 n, n item slots. payload must start at the
// count byte; the Interfaces translator owns the rest of the
// bundle and hands this section over. Seeing inventory 94 marks
// equipment as server-sent, so SelfAppearance stops deriving it.
func (d *DownItems) ScriptInventories(payload []byte) ([]Message, error) {
	r := &downItemsReader{data: payload}
	type bundle struct {
		inventory, capacity int
		slots               []downItemSlot
	}
	var bundles []bundle
	for n := r.u8(); n > 0; n-- {
		b := bundle{inventory: r.u16(), capacity: r.u16()}
		for m := r.u16(); m > 0; m-- {
			b.slots = append(b.slots, r.slot())
		}
		bundles = append(bundles, b)
	}
	if r.err != nil {
		return nil, r.err
	}
	var msgs []Message
	for _, b := range bundles {
		if b.inventory == InvIDEquipment {
			d.equipmentFromServer = true
		}
		msgs = append(msgs, d.full(b.inventory, b.capacity, b.slots)...)
	}
	return msgs, nil
}

// SelfAppearance derives worn equipment (inventory 94) from the
// local player's appearance block, quantities only for ammo,
// unless TSPS sends 94 itself. A nil appearance sends nothing.
// The mirror calls this on every self appearance change.
func (d *DownItems) SelfAppearance(app *Appearance) []Message {
	if d.equipmentFromServer || app == nil {
		return nil
	}
	var slots []downItemSlot
	for slot, obj := range app.Objs {
		if obj >= 0 {
			slots = append(slots, downItemSlot{slot: slot, item: obj, quantity: 1})
		}
	}
	if app.Ring >= 0 {
		slots = append(slots, downItemSlot{slot: downItemsRingSlot, item: app.Ring, quantity: 1})
	}
	if app.Ammo >= 0 {
		qty := app.AmmoQuantity
		if qty < 1 {
			qty = 1
		}
		slots = append(slots, downItemSlot{slot: downItemsAmmoSlot, item: app.Ammo, quantity: qty})
	}
	return d.full(InvIDEquipment, downItemsEquipmentSize, slots)
}

// Carried reports how many of item the main inventory holds
// (the Trade translator's offer clamping reads this).
func (d *DownItems) Carried(item int) int {
	total := 0
	for _, s := range d.inventories[InvIDInventory] {
		if s != nil && s.item == item {
			total += s.quantity
		}
	}
	return total
}

// stop discards the mirror for inventory and tells the client to
// stop transmitting it; a later full/partial recreates it.
func (d *DownItems) stop(inventory int) Message {
	delete(d.inventories, inventory)
	payload := make([]byte, 2)
	binary.BigEndian.PutUint16(payload, uint16(inventory))
	return Message{Name: "UPDATE_INV_STOPTRANSMIT", Payload: payload}
}

// full replaces a container and emits UPDATE_INV_FULL: p4 combined
// id -1, p2 inventory, p2 capacity, then per slot p1Alt1 count
// (capped at 255, an i32 p4Alt3 count follows at 255+) and
// p2Alt3 item+1. An empty slot is rsprot's InventoryObject.NULL
// (id -1, count 0), so it encodes count 0, item+1 = 0 — the
// Kotlin capture's 80 80 00, not item 0's 80 81 00.
func (d *DownItems) full(inventory, capacity int, slots []downItemSlot) []Message {
	size := capacity
	for _, s := range slots {
		if s.slot+1 > size {
			size = s.slot + 1
		}
	}
	contents := make([]*downItemSlot, size)
	for i := range slots {
		if slots[i].item >= 0 {
			s := slots[i]
			contents[s.slot] = &s
		}
	}
	d.inventories[inventory] = contents
	payload := make([]byte, 0, 8+3*size)
	payload = appendDownP4(payload, -1)
	payload = appendDownP2(payload, inventory)
	payload = appendDownP2(payload, size)
	for _, s := range contents {
		item, count := -1, 0
		if s != nil {
			item, count = s.item, s.quantity
		}
		payload = append(payload, byte(min(count, 255)+128))
		if count >= 255 {
			payload = appendDownP4Alt3(payload, count)
		}
		payload = appendDownP2Alt3(payload, item+1)
	}
	msgs := []Message{{Name: "UPDATE_INV_FULL", Payload: payload}}
	if inventory == InvIDInventory || inventory == InvIDEquipment {
		msgs = append(msgs, d.updateWeight()...)
	}
	return msgs
}

// partial updates one slot and emits UPDATE_INV_PARTIAL: p4
// combined id -1, p2 inventory, then pSmart1or2 slot and either
// p2 0 for an emptied slot or p2 item+1, p1 count (capped at 255,
// an i32 p4 count follows at 255+). With no container to patch —
// never sent, stopped, or the slot is past its end — it falls
// back to a full update, as Kotlin does.
func (d *DownItems) partial(inventory int, slot downItemSlot) []Message {
	contents, ok := d.inventories[inventory]
	if !ok || slot.slot >= len(contents) {
		capacity := slot.slot + 1
		if inventory == InvIDInventory {
			capacity = downItemsInventorySize
		}
		return d.full(inventory, capacity, []downItemSlot{slot})
	}
	if slot.item >= 0 {
		s := slot
		contents[slot.slot] = &s
	} else {
		contents[slot.slot] = nil
	}
	payload := make([]byte, 0, 12)
	payload = appendDownP4(payload, -1)
	payload = appendDownP2(payload, inventory)
	payload = appendDownSmart1or2(payload, slot.slot)
	if slot.item < 0 {
		payload = appendDownP2(payload, 0)
	} else {
		payload = appendDownP2(payload, slot.item+1)
		payload = append(payload, byte(min(slot.quantity, 255)))
		if slot.quantity >= 255 {
			payload = appendDownP4(payload, slot.quantity)
		}
	}
	msgs := []Message{{Name: "UPDATE_INV_PARTIAL", Payload: payload}}
	if inventory == InvIDInventory {
		msgs = append(msgs, d.updateWeight()...)
	}
	return msgs
}

// updateWeight emits UPDATE_RUNWEIGHT when the carried weight in
// whole kilograms changes. OSRS shows kilograms; TSPS never sends
// weight, so it is summed from cache obj weights over inventory
// and worn items, once per occupied slot (not per unit), with
// Kotlin's truncating division.
func (d *DownItems) updateWeight() []Message {
	grams := 0
	if d.weightOf != nil {
		for _, inventory := range []int{InvIDInventory, InvIDEquipment} {
			for _, s := range d.inventories[inventory] {
				if s != nil {
					grams += d.weightOf(s.item)
				}
			}
		}
	}
	kg := grams / 1000
	if d.weightSent && kg == d.weightKg {
		return nil
	}
	d.weightKg, d.weightSent = kg, true
	return []Message{{Name: "UPDATE_RUNWEIGHT", Payload: appendDownP2(nil, kg)}}
}

// downGroundStack is one TSPS ground-item stack.
type downGroundStack struct {
	item         int
	quantity     int
	x, z, level  int
	privateUntil int
	expires      int
	ownership    int
	private      bool
	enabledOps   int
}

type downGroundKey struct{ item, level, x, z int }

func (s downGroundStack) key() downGroundKey {
	return downGroundKey{item: s.item, level: s.level, x: s.x, z: s.z}
}

const (
	downGroundSceneRadiusZones = 6
	downGroundSceneSize        = 104
)

// DownGroundItems is the GroundItems translator. TSPS sends every
// stack the player can see, keyed by its own stack id, with
// absolute tiles and tick timers; the client gets
// OBJ_ADD/DEL/COUNT/ENABLED_OPS_SPECIFIC for the ones in its
// scene, replacing any retained stacks when the scene rebuilds.
// Emission order is sorted by stack id where Kotlin iterates a
// HashMap; the set of packets is the same.
type DownGroundItems struct {
	stacks map[int]downGroundStack
	shown  map[int]bool
	tick   int
	sceneX int
	sceneZ int
}

// NewDownGroundItems builds an empty ground-items translator. The
// scene origin starts at 0,0 as in Kotlin until the first
// Rebuild; stacks outside it are held, not shown.
func NewDownGroundItems() *DownGroundItems {
	return &DownGroundItems{
		stacks: make(map[int]downGroundStack),
		shown:  make(map[int]bool),
	}
}

// Tick records the server tick the private/despawn timers are
// measured against (TSPS TICK packet).
func (g *DownGroundItems) Tick(tick int) { g.tick = tick }

// Rebuild moves the scene to the zone and re-sends its stacks:
// the client retains objs in overlapping tiles, so shown stacks
// are deleted before the scene is resent.
func (g *DownGroundItems) Rebuild(zoneX, zoneZ int) []Message {
	var msgs []Message
	for _, id := range sortedDownGroundIDs(g.shown) {
		msgs = append(msgs, downObjDelMessage(g.stacks[id]))
	}
	g.sceneX = (zoneX - downGroundSceneRadiusZones) << 3
	g.sceneZ = (zoneZ - downGroundSceneRadiusZones) << 3
	g.shown = make(map[int]bool)
	for _, id := range sortedDownGroundStackIDs(g.stacks) {
		msgs = append(msgs, g.show(id, g.stacks[id])...)
	}
	return msgs
}

// Handle translates GROUND_ITEMS (full snapshot) and
// GROUND_ITEMS_DELTA (upserts plus removals by stack id).
func (g *DownGroundItems) Handle(packet protocol.Packet) ([]Message, bool, error) {
	r := &downItemsReader{data: packet.Payload}
	switch packet.Opcode {
	case protocol.ServerGroundItems:
		r.i32() // serial
		next := make(map[int]downGroundStack)
		for n := r.u16(); n > 0; n-- {
			id, stack := r.groundStack()
			next[id] = stack
		}
		if r.err != nil {
			return nil, true, r.err
		}
		return g.reconcile(next), true, nil
	case protocol.ServerGroundItemsDelta:
		r.i32() // serial
		next := make(map[int]downGroundStack, len(g.stacks))
		for id, stack := range g.stacks {
			next[id] = stack
		}
		for n := r.u16(); n > 0; n-- {
			id, stack := r.groundStack()
			next[id] = stack
		}
		for n := r.u16(); n > 0; n-- {
			delete(next, r.i32())
		}
		if r.err != nil {
			return nil, true, r.err
		}
		return g.reconcile(next), true, nil
	default:
		return nil, false, nil
	}
}

// groundStack reads one encodeGroundItem row: i32 id, u16 item,
// i32 qty, u16 x, u16 z, u8 level, i32 created, private until,
// expires, owner, u8 private, u8 ownership, u8 enabled ops.
func (r *downItemsReader) groundStack() (int, downGroundStack) {
	id := r.i32()
	s := downGroundStack{item: r.u16(), quantity: r.i32(), x: r.u16(), z: r.u16(), level: r.u8()}
	r.i32() // created tick
	s.privateUntil = r.i32()
	s.expires = r.i32()
	r.i32() // owner
	s.private = r.u8() != 0
	s.ownership = r.u8()
	s.enabledOps = r.u8() & 0x1f
	return id, s
}

func (g *DownGroundItems) inScene(s downGroundStack) bool {
	dx, dz := s.x-g.sceneX, s.z-g.sceneZ
	return dx >= 0 && dx < downGroundSceneSize && dz >= 0 && dz < downGroundSceneSize
}

// reconcile diffs the shown stacks against next, grouped by tile
// and item: native flag updates match the first item id on a tile
// and deletes/counts also use quantity, never TSPS's stack id, so
// ambiguous groups are rebuilt atomically — an identical
// neighbouring stack cannot inherit the changed stack's flags,
// including after removing one of them. A lone unchanged-id stack
// gets the cheap OBJ_COUNT / OBJ_ENABLED_OPS updates instead.
func (g *DownGroundItems) reconcile(next map[int]downGroundStack) []Message {
	type entry struct {
		id    int
		stack downGroundStack
	}
	group := func(stacks map[int]downGroundStack, keep func(int, downGroundStack) bool) map[downGroundKey][]entry {
		groups := make(map[downGroundKey][]entry)
		for id, stack := range stacks {
			if keep(id, stack) {
				k := stack.key()
				groups[k] = append(groups[k], entry{id, stack})
			}
		}
		for k := range groups {
			sort.Slice(groups[k], func(i, j int) bool { return groups[k][i].id < groups[k][j].id })
		}
		return groups
	}
	before := group(g.stacks, func(id int, _ downGroundStack) bool { return g.shown[id] })
	after := group(next, func(_ int, s downGroundStack) bool { return g.inScene(s) })
	keys := make(map[downGroundKey]bool)
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	sortedKeys := make([]downGroundKey, 0, len(keys))
	for k := range keys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Slice(sortedKeys, func(i, j int) bool {
		a, b := sortedKeys[i], sortedKeys[j]
		if a.x != b.x {
			return a.x < b.x
		}
		if a.z != b.z {
			return a.z < b.z
		}
		if a.level != b.level {
			return a.level < b.level
		}
		return a.item < b.item
	})
	var msgs []Message
	for _, k := range sortedKeys {
		old, current := before[k], after[k]
		same := len(old) == len(current)
		if same {
			for i := range old {
				if old[i] != current[i] {
					same = false
					break
				}
			}
		}
		if same {
			continue
		}
		if len(old) == 1 && len(current) == 1 && old[0].id == current[0].id {
			prev, stack := old[0].stack, current[0].stack
			if prev.quantity != stack.quantity {
				msgs = append(msgs, downObjCountMessage(prev, stack))
			}
			if prev.enabledOps != stack.enabledOps {
				msgs = append(msgs, downObjEnabledOpsMessage(stack))
			}
			continue
		}
		for _, e := range old {
			msgs = append(msgs, downObjDelMessage(e.stack))
			delete(g.shown, e.id)
		}
		for _, e := range current {
			msgs = append(msgs, g.show(e.id, e.stack)...)
		}
	}
	g.stacks = next
	// A stack id may move between groups in this batch; derive the
	// final visible set after all groups so removing its old tile
	// cannot erase its newly shown tile.
	g.shown = make(map[int]bool)
	for id, stack := range next {
		if g.inScene(stack) {
			g.shown[id] = true
		}
	}
	return msgs
}

// show emits OBJ_ADD_SPECIFIC for a stack inside the scene, with
// the tick timers converted to ticks until public/despawn.
func (g *DownGroundItems) show(id int, s downGroundStack) []Message {
	if !g.inScene(s) {
		return nil
	}
	g.shown[id] = true
	neverPublic := 0
	if s.private {
		neverPublic = 1
	}
	payload := make([]byte, 0, 17)
	payload = append(payload, byte(neverPublic+128))               // p1Alt1
	payload = appendDownP2(payload, max(s.privateUntil-g.tick, 0)) // time until public
	payload = appendDownP4Alt1(payload, downCoordGrid(s))          // coord grid, little-endian
	payload = appendDownP2Alt1(payload, max(s.expires-g.tick, 0))  // time until despawn
	payload = append(payload, byte(128-s.ownership))               // p1Alt3
	payload = appendDownP2Alt3(payload, s.item)                    // id
	payload = append(payload, byte(128-s.enabledOps))              // p1Alt3 op flags
	payload = appendDownP4(payload, s.quantity)                    //
	return []Message{{Name: "OBJ_ADD_SPECIFIC", Payload: payload}}
}

// downCoordGrid packs level/x/z as rsprot's CoordGrid:
// level<<28 | x<<14 | z.
func downCoordGrid(s downGroundStack) int {
	return s.level<<28 | s.x<<14 | s.z
}

func downObjDelMessage(s downGroundStack) Message {
	payload := make([]byte, 0, 10)
	payload = appendDownP4(payload, s.quantity)
	payload = appendDownP4(payload, downCoordGrid(s))
	payload = appendDownP2(payload, s.item)
	return Message{Name: "OBJ_DEL_SPECIFIC", Payload: payload}
}

func downObjCountMessage(prev, s downGroundStack) Message {
	payload := make([]byte, 0, 14)
	payload = appendDownP4Alt3(payload, s.quantity)    // new quantity
	payload = appendDownP2Alt1(payload, s.item)        // id, little-endian
	payload = appendDownP4Alt3(payload, prev.quantity) // old quantity
	payload = appendDownP4Alt1(payload, downCoordGrid(s))
	return Message{Name: "OBJ_COUNT_SPECIFIC", Payload: payload}
}

func downObjEnabledOpsMessage(s downGroundStack) Message {
	payload := make([]byte, 0, 7)
	payload = appendDownP2Alt2(payload, s.item)
	payload = append(payload, byte(s.enabledOps+128)) // p1Alt1 op flags
	payload = appendDownP4Alt1(payload, downCoordGrid(s))
	return Message{Name: "OBJ_ENABLED_OPS_SPECIFIC", Payload: payload}
}

func sortedDownGroundIDs(set map[int]bool) []int {
	ids := make([]int, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

func sortedDownGroundStackIDs(stacks map[int]downGroundStack) []int {
	ids := make([]int, 0, len(stacks))
	for id := range stacks {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// DownStockMarket is the StockMarket translator. TSPS keeps GE
// offers in varps past the cache's count (7900 + slot*7: price,
// quantity, traded quantity, traded gold, sell flag, status,
// item), which the browser reads as stock-market state; the
// official client gets UPDATE_STOCKMARKET_SLOT_V2. The varp
// translator routes offer varps here via IsOfferVarp/SetVarp
// instead of sending them as VARP packets.
type DownStockMarket struct {
	fields [downStockSlots][downStockFields]int
}

const (
	downStockFirstVarp = 7900
	downStockSlots     = 8
	downStockFields    = 7

	downStockPrice          = 0
	downStockQuantity       = 1
	downStockTradedQuantity = 2
	downStockTradedGold     = 3
	downStockSell           = 4
	downStockStatus         = 5
	downStockItem           = 6

	// OSRS offer states: 2 buying, 5 bought; selling ones are the
	// same plus 8.
	downStockSellStatusOffset = 8
)

// NewDownStockMarket builds an empty stock-market translator.
func NewDownStockMarket() *DownStockMarket { return &DownStockMarket{} }

// IsOfferVarp reports whether varp carries GE offer state.
func (m *DownStockMarket) IsOfferVarp(varp int) bool {
	return varp >= downStockFirstVarp && varp < downStockFirstVarp+downStockSlots*downStockFields
}

// SetVarp records one offer field and returns the
// UPDATE_STOCKMARKET_SLOT_V2 restating the whole slot: p1 slot,
// p1 7, p1 2, p1 status, p2 obj, p8 price, p4 count, p4
// completed count, p8 completed gold, p4 0. ok is false (and
// nothing is recorded) for a varp outside the offer range.
func (m *DownStockMarket) SetVarp(varp, value int) (msg Message, ok bool) {
	if !m.IsOfferVarp(varp) {
		return Message{}, false
	}
	slot := (varp - downStockFirstVarp) / downStockFields
	offer := &m.fields[slot]
	offer[(varp-downStockFirstVarp)%downStockFields] = value
	status := offer[downStockStatus]
	if status != 0 && offer[downStockSell] != 0 {
		status += downStockSellStatusOffset
	}
	payload := make([]byte, 0, 34)
	payload = append(payload, byte(slot), 7, 2, byte(status))
	payload = appendDownP2(payload, offer[downStockItem])
	payload = appendDownP8(payload, int64(offer[downStockPrice]))
	payload = appendDownP4(payload, offer[downStockQuantity])
	payload = appendDownP4(payload, offer[downStockTradedQuantity])
	payload = appendDownP8(payload, int64(offer[downStockTradedGold]))
	payload = appendDownP4(payload, 0)
	return Message{Name: "UPDATE_STOCKMARKET_SLOT_V2", Payload: payload}, true
}

// rsprot byte transforms, as appenders. Values wrap to the field
// width exactly as the Kotlin encoders' writeByte/writeShort do.

func appendDownP2(b []byte, v int) []byte {
	return append(b, byte(v>>8), byte(v))
}

// appendDownP2Alt1 is little-endian.
func appendDownP2Alt1(b []byte, v int) []byte {
	return append(b, byte(v), byte(v>>8))
}

// appendDownP2Alt2 is hi byte, then lo+128.
func appendDownP2Alt2(b []byte, v int) []byte {
	return append(b, byte(v>>8), byte(v+128))
}

// appendDownP2Alt3 is lo+128, then hi byte.
func appendDownP2Alt3(b []byte, v int) []byte {
	return append(b, byte(v+128), byte(v>>8))
}

func appendDownP4(b []byte, v int) []byte {
	return append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

// appendDownP4Alt1 is little-endian.
func appendDownP4Alt1(b []byte, v int) []byte {
	return append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
}

// appendDownP4Alt3 is byte order 2,3,0,1.
func appendDownP4Alt3(b []byte, v int) []byte {
	return append(b, byte(v>>16), byte(v>>24), byte(v), byte(v>>8))
}

func appendDownP8(b []byte, v int64) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(v))
	return append(b, buf[:]...)
}

// appendDownSmart1or2 is one byte below 128, else a big-endian
// short with 0x8000 set. rsprot throws at 32768+; slot indexes
// from TSPS are u16 and a partial that large has no container to
// patch in practice, but wrap rather than fail the packet.
func appendDownSmart1or2(b []byte, v int) []byte {
	if v < 128 {
		return append(b, byte(v))
	}
	return appendDownP2(b, v|0x8000)
}
