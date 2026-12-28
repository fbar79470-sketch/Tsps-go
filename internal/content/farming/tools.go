package farming

import (
	"encoding/json"
	"sort"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Tools is the Go port of Tools.Farming.js (170 lines):
// the leprechaun tool storage (farming_tools 125 over
// farming_tools_side 126): twelve rows, quantity modes,
// withdraw noted on op 9, examine on op 10. The Bank PIN
// guard is a no-op (no Bank PIN in Go — plan §1.6).

// toolsSession is one open tool storage (Tools SESSIONS):
// the leprechaun, the selected quantity mode (0-3) and
// the entered X amount.
type toolsSession struct {
	npc      *game.NPC
	selected int
	amount   int
}

// toolRow is one Tools ROWS row: the storage key, the item
// names it holds, the varbit split [low, high, shift] (or
// empty) and whether it is a single-item row.
type toolRow struct {
	key    string
	names  []string
	split  []string
	single bool
}

// toolRows are the tool storage rows (Tools ROWS).
var toolRows = []toolRow{
	{key: "rake", names: []string{"Rake"}, split: []string{"rake", "extrarakes", "1"}},
	{key: "dibber", names: []string{"Seed dibber"}, split: []string{"dibber", "extradibbers", "1"}},
	{key: "spade", names: []string{"Spade"}, split: []string{"spade", "extraspades", "1"}},
	{key: "secateurs", names: []string{"Secateurs", "Magic secateurs"}, split: []string{"secateurs", "extrasecateurs", "1"}},
	{key: "wateringcan", names: []string{"Gricoller's can"}, single: true},
	{key: "trowel", names: []string{"Gardening trowel"}, split: []string{"trowel", "extratrowels", "1"}},
	{key: "plantcure", names: []string{"Plant cure"}},
	{key: "bottomless_bucket", names: []string{"Bottomless compost bucket"}, single: true},
	{key: "bucket", names: []string{"Bucket"}},
	{key: "compost", names: []string{"Compost"}, split: []string{"compost", "extracompost", "8"}},
	{key: "supercompost", names: []string{"Supercompost"}, split: []string{"supercompost", "extrasupercompost", "8"}},
	{key: "ultracompost", names: []string{"Ultracompost"}},
}

// toolModes maps (selected quantity, op 1-4) to the amount
// mode (Tools click): 0 = 1, 1 = 5, 2 = all, 3 = X.
var toolModes = [4][4]int{
	{0, 1, 3, 2},
	{1, 0, 3, 2},
	{2, 0, 1, 3},
	{3, 0, 1, 2},
}

// toolModeAmounts are the amounts for modes 0-3 (Tools
// click): 1, 5, all, the entered X amount.
var toolModeAmounts = []int{1, 5, 2147483647, 0}

// toolRowFor returns the storage row an item id belongs to
// (Tools rowFor): noted items resolve to their unnoted
// form; plain watering cans match the watering-can row.
func (s *shared) toolRowFor(id int) *toolRow {
	def := s.tables.defs.GetItem(id)
	if def == nil {
		return nil
	}
	plain := id
	if def.NoteTemplate >= 0 && def.Note >= 0 {
		plain = def.Note
	}
	name := s.itemName(plain)
	for i := range toolRows {
		row := &toolRows[i]
		for _, rowName := range row.names {
			if rowName == name {
				return row
			}
		}
		if row.key == "wateringcan" && wateringCanRe.MatchString(name) {
			return row
		}
	}
	return nil
}

// toolEntries returns the stored [id, count] pairs for a
// row (Tools entries).
func (s *shared) toolEntries(p *game.Player, row *toolRow) [][2]int {
	if p == nil || row == nil {
		return nil
	}
	tools := farmTools(s.farmFor(p))
	out := make([][2]int, 0)
	for key, value := range tools {
		count := numInt(value)
		if count <= 0 {
			continue
		}
		id, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		if s.toolRowFor(id) == row {
			out = append(out, [2]int{id, count})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// toolDisplayedItem returns the item id a row shows (Tools
// displayedItem): the first stored entry on the main
// interface; on the side, magic secateurs, the last
// carried watering-can variant (enum 136 scanned high to
// low), else the first carried match, else the default.
func (s *shared) toolDisplayedItem(p *game.Player, row *toolRow, main bool) int {
	if row == nil {
		return -1
	}
	if main {
		if entries := s.toolEntries(p, row); len(entries) > 0 {
			return entries[0][0]
		}
		return s.tables.ItemID(row.names[0])
	}
	if row.key == "secateurs" && p.Inventory().Contains(s.tables.ItemID("Magic secateurs")) {
		return s.tables.ItemID("Magic secateurs")
	}
	if row.key == "wateringcan" {
		if enum, err := s.tables.defs.GetEnumValues(136); err == nil {
			keys := make([]int, 0, len(enum))
			for key := range enum {
				keys = append(keys, key)
			}
			sort.Sort(sort.Reverse(sort.IntSlice(keys)))
			for _, key := range keys {
				if id, ok := enum[key].(int); ok && p.Inventory().Contains(id) {
					return id
				}
			}
		}
	}
	for _, item := range p.Inventory().GetValidItems() {
		if s.toolRowFor(item.ID()) == row {
			def := s.tables.defs.GetItem(item.ID())
			if def != nil && def.NoteTemplate >= 0 && def.Note >= 0 {
				return def.Note
			}
			return item.ID()
		}
	}
	return s.tables.ItemID(row.names[0])
}

// toolsSync writes the tool storage varbits (Tools sync).
func (s *shared) toolsSync(p *game.Player) {
	if p == nil {
		return
	}
	put := func(name string, value int) {
		if id := s.tables.VarbitID("farming_tools_" + name); id >= 0 {
			sendVarbit(p, id, value)
		}
	}
	for i := range toolRows {
		row := &toolRows[i]
		entries := s.toolEntries(p, row)
		count := 0
		for _, entry := range entries {
			count += entry[1]
		}
		if len(row.split) == 3 {
			shift, _ := strconv.Atoi(row.split[2])
			put(row.split[0], count&((1<<shift)-1))
			put(row.split[1], count>>shift)
			if row.key == "secateurs" {
				magic := 0
				for _, entry := range entries {
					if s.itemName(entry[0]) == "Magic secateurs" {
						magic = 1
					}
				}
				put("fairysecateurs", magic)
			}
			continue
		}
		switch row.key {
		case "bucket":
			put("buckets", count&31)
			put("extrabuckets", count>>5&7)
			put("extra2buckets", count>>8)
		case "wateringcan":
			id := -1
			if len(entries) > 0 {
				id = entries[0][0]
			}
			variant := 0
			if enum, err := s.tables.defs.GetEnumValues(136); err == nil {
				for key, value := range enum {
					if itemID, ok := value.(int); ok && itemID == id {
						variant = key
					}
				}
			}
			put("wateringcan", variant)
		case "bottomless_bucket":
			charges := 0
			tier := 0
			if len(entries) > 0 {
				if meta := s.toolMetaFor(s.farmFor(p), entries[0][0]); meta != nil {
					charges = numInt(meta["farming:charges"])
					tier = numInt(meta["farming:tier"])
				}
			}
			kind := 0
			if count > 0 {
				if charges > 0 {
					kind = tier + 1
				} else {
					kind = 1
				}
			}
			put("bottomless_bucket_type", kind)
			put("bottomless_bucket_quantity", charges)
		default:
			put(row.key, count)
		}
	}
}

// toolsNear reports whether the player may use the tool
// storage at a leprechaun (Tools near).
func toolsNear(p *game.Player, npc *game.NPC) bool {
	if p == nil || npc == nil {
		return false
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
		p.Status() == game.PlayerStatusNone &&
		!p.NeedsPlacement &&
		!p.Teleporting() &&
		p.ForceMovement() == nil &&
		p.Location().IsWithinDistance(npc.Location(), 5)
}

// toolsCurrent returns the player's live tool session
// (Tools current).
func (s *shared) toolsCurrent(p *game.Player) *toolsSession {
	if p == nil {
		return nil
	}
	session := s.toolSessions[p]
	if session == nil || !toolsNear(p, session.npc) || p.GetInterfaceId() != ifaceFarmingTools {
		return nil
	}
	sender, ok := p.Session.(interfaceSender)
	if !ok || !sender.IsSubInterfaceOpen(ifaceFarmingTools) || !sender.IsSubInterfaceOpen(ifaceFarmingToolsSide) {
		return nil
	}
	return session
}

// openTools opens the tool storage at a leprechaun (Tools
// open).
func (s *shared) openTools(p *game.Player, npc *game.NPC) {
	if p == nil || npc == nil {
		return
	}
	if !toolsNear(p, npc) || (playerBusy(p) && s.toolsCurrent(p) == nil) {
		return
	}
	session := &toolsSession{npc: npc}
	s.toolSessions[p] = session
	s.toolsSync(p)
	if id := s.tables.VarbitID("farming_tools_selectedquantity"); id >= 0 {
		sendVarbit(p, id, 0)
	}
	p.SetInterfaceId(ifaceFarmingTools)
	sender, ok := p.Session.(interfaceSender)
	if !ok {
		return
	}
	sender.SendInterface(ifaceFarmingTools)
	sideModal := s.tables.ComponentID("toplevel_osrs_stretch:sidemodal")
	if sideModal >= 0 {
		sender.SendSubInterface(sideModal, ifaceFarmingToolsSide, 0)
	}
	for _, name := range []string{"quantity_1", "quantity_5", "quantity_all", "quantity_x"} {
		if uid := s.tables.ComponentID("farming_tools:" + name); uid >= 0 {
			sender.SendInterfaceFlagsRange(uid, -1, -1, 1<<1)
		}
	}
	sender.SendInterfaceScriptWithArgs(917, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
}

// toolsWithdraw takes tools out of storage (Tools
// withdraw): noted withdrawals skip items with meta or
// without a note form.
func (s *shared) toolsWithdraw(p *game.Player, row *toolRow, requested int, noted bool) {
	if p == nil || row == nil {
		return
	}
	farm := s.farmFor(p)
	tools := farmTools(farm)
	remaining := requested
	for _, entry := range s.toolEntries(p, row) {
		if remaining <= 0 {
			break
		}
		id, count := entry[0], entry[1]
		def := s.tables.defs.GetItem(id)
		if def == nil {
			continue
		}
		meta := s.toolMetaFor(farm, id)
		if noted && (meta != nil || def.Note < 0) {
			continue
		}
		takeID := id
		if noted {
			takeID = def.Note
		}
		item := game.NewItem(takeID, minInt(count, remaining))
		if meta != nil {
			for key, value := range meta {
				if raw, err := json.Marshal(value); err == nil {
					item.SetMetaValue(key, raw)
				}
			}
		}
		amount := minInt(item.Amount(), p.Inventory().GetAddableAmount(item))
		if amount <= 0 {
			p.SendMessage("Your inventory is full.")
			break
		}
		item = game.NewItem(takeID, amount)
		if meta != nil {
			for key, value := range meta {
				if raw, err := json.Marshal(value); err == nil {
					item.SetMetaValue(key, raw)
				}
			}
		}
		p.Inventory().AddItem(item)
		tools[strconv.Itoa(id)] = count - amount
		if count-amount <= 0 {
			delete(tools, strconv.Itoa(id))
			s.clearToolMeta(farm, id)
		}
		remaining -= amount
	}
	p.Inventory().RefreshItems()
	s.toolsSync(p)
}

// toolMetaFor returns a stored tool's meta map, or nil.
func (s *shared) toolMetaFor(farm map[string]any, id int) map[string]any {
	if farm == nil {
		return nil
	}
	meta, _ := farm["toolMeta"].(map[string]any)
	if meta == nil {
		return nil
	}
	stored, _ := meta[strconv.Itoa(id)].(map[string]any)
	return stored
}

// clearToolMeta drops a stored tool's meta.
func (s *shared) clearToolMeta(farm map[string]any, id int) {
	if farm == nil {
		return
	}
	if meta, ok := farm["toolMeta"].(map[string]any); ok {
		delete(meta, strconv.Itoa(id))
	}
}

// toolsDeposit stores inventory tools (Tools deposit):
// every matching slot up to the requested amount.
func (s *shared) toolsDeposit(p *game.Player, row *toolRow, requested int) {
	if p == nil {
		return
	}
	remaining := requested
	for slot := 0; slot < p.Inventory().Capacity() && remaining > 0; slot++ {
		item := p.Inventory().ForSlot(slot)
		if item.ID() < 0 || item.Amount() <= 0 {
			continue
		}
		if row != nil && s.toolRowFor(item.ID()) != row {
			continue
		}
		before := p.Inventory().GetAmount(item.ID())
		s.storeTool(p, slot, remaining)
		remaining -= before - p.Inventory().GetAmount(item.ID())
	}
	s.toolsSync(p)
}

// toolsPrompt prompts for a transfer amount (Tools prompt).
func (s *shared) toolsPrompt(p *game.Player, session *toolsSession, done func(int)) {
	if p == nil || session == nil || done == nil {
		return
	}
	var action *game.EnteredAmountAction
	action = &game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			if s.toolsCurrent(p) != session || p.GetEnteredAmountAction() != action {
				return
			}
			p.SetEnteredAmountAction(nil)
			if amount <= 0 {
				return
			}
			done(minInt(2147483647, amount))
		},
	}
	p.SetEnteredAmountAction(action)
	if sender, ok := p.Session.(packetSender); ok {
		sender.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{protocol.ScriptArgString("How many would you like to transfer?")}))
	}
}

// toolsButton handles the quantity buttons and Deposit
// all (Tools click, main interface simple clicks): op is
// always 1 for a simple click.
func (s *shared) toolsButton(event *plugins.ButtonClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	session := s.toolsCurrent(p)
	if session == nil {
		return
	}
	modes := []string{"quantity_1", "quantity_5", "quantity_all", "quantity_x"}
	for selected, name := range modes {
		if event.ButtonID == s.tables.ComponentID("farming_tools:"+name) {
			session.selected = selected
			if id := s.tables.VarbitID("farming_tools_selectedquantity"); id >= 0 {
				sendVarbit(p, id, selected)
			}
			if selected == 3 {
				s.toolsPrompt(p, session, func(amount int) { session.amount = amount })
			}
			return
		}
	}
	if event.ButtonID == s.tables.ComponentID("farming_tools:deposit_all") {
		s.toolsDeposit(p, nil, 2147483647)
	}
}

// toolsWidgetAction handles tool-row clicks (Tools click,
// widget actions): ops 1-4 withdraw/deposit by the
// quantity mode, op 9 withdraws noted on the main
// interface, op 10 examines.
func (s *shared) toolsWidgetAction(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	session := s.toolsCurrent(p)
	if session == nil {
		return
	}
	main := event.GroupID == ifaceFarmingTools
	op := event.OpID
	if !event.HasOpID {
		op = event.Action
	}
	if op < 1 || op > 10 {
		return
	}
	var row *toolRow
	prefix := "farming_tools_side:"
	if main {
		prefix = "farming_tools:"
	}
	for i := range toolRows {
		if event.ButtonID == s.tables.ComponentID(prefix+toolRows[i].key) {
			row = &toolRows[i]
			break
		}
	}
	if row == nil {
		return
	}
	if row.single && op != 1 && op != 10 {
		return
	}
	if op == 10 {
		id := s.toolDisplayedItem(p, row, main)
		if def := s.tables.defs.GetItem(id); def != nil && def.Examine != nil {
			p.SendMessage(*def.Examine)
		} else {
			p.SendMessage("Farming equipment.")
		}
		return
	}
	if op > 4 && !(main && op == 9) {
		return
	}
	mode := 0
	switch {
	case main && op == 9:
		mode = session.selected
	case row.single:
		mode = 0
	default:
		mode = toolModes[session.selected][op-1]
	}
	transfer := func(amount int) {
		if main {
			s.toolsWithdraw(p, row, amount, op == 9)
		} else {
			s.toolsDeposit(p, row, amount)
		}
	}
	if mode == 3 && session.amount == 0 {
		s.toolsPrompt(p, session, transfer)
		return
	}
	amount := toolModeAmounts[mode]
	if mode == 3 {
		amount = session.amount
	}
	transfer(amount)
}

// toolsInterfaceClosed clears the tool session on close
// (Tools logout path for a closed interface).
func (s *shared) toolsInterfaceClosed(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.toolSessions, p)
}

// toolsLogout clears the tool session on logout (Tools
// logout).
func (s *shared) toolsLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.toolSessions, p)
}
