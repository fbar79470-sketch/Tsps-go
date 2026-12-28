package duelarena

import (
	"fmt"
	"sort"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Builds and load-outs (Loadouts.DuelArena.js): three
// builds, each with a load-out of enum-4390 indices, the
// supplies chest editor, load-out sharing, and equipping
// a build for a fight.

const (
	suppliesInterface = "pvp_arena_stagingarea_supplies"
	shareInterface    = "pvp_arena_stagingarea_shareloadout"
	unrankedInterface = "pvp_arena_unrankedduel"
	viewInventory     = 207
	popupInterface    = "popupoverlay"
	popupScript       = 4212
	seekScript        = 750
	seekEnum          = 4391
	scrollToScript    = 6319
)

type editor struct {
	canEdit func(player *game.Player, build int) bool
	changed func(player *game.Player, build int)
}

func (s *state) editors() map[string]*editor {
	return map[string]*editor{
		suppliesInterface: {canEdit: func(player *game.Player, build int) bool {
			locked, ok := s.lockedBuilds[player]
			return !ok || locked == build
		}},
		unrankedInterface: {
			canEdit: func(player *game.Player, build int) bool {
				screen := s.duelScreens[player]
				return screen != nil && screen.stage == "loadout" &&
					screen.build == build
			},
			changed: func(player *game.Player, build int) {
				s.loadoutChanged(player)
			},
		},
	}
}

func buildName(build int) string {
	if build < 0 || build >= len(builds) {
		return ""
	}
	return builds[build].name
}

func (s *state) preferredBuild(player *game.Player) int {
	build := attrNumber(player, buildAttr)
	if build >= 0 && build <= 2 {
		return build
	}
	return 0
}

func (s *state) setPreferredBuild(player *game.Player, build int) {
	player.SetAttribute(buildAttr, build)
	s.varbit(player, "pvpa_transmit_build", build)
}

func (s *state) entry(value int) int {
	if s.tables == nil {
		return 0
	}
	if value > 0 && value <= s.tables.enumEnd {
		return value
	}
	return 0
}

// copyLoadout normalizes a load-out value.
func (s *state) copyLoadout(value loadoutValue) loadoutValue {
	out := loadoutValue{worn: map[string]int{}}
	if value.spellbook >= 0 && value.spellbook < 3 {
		out.spellbook = value.spellbook
	}
	for _, slot := range wornSlots {
		if entry := s.entry(value.worn[slot.name]); entry != 0 {
			out.worn[slot.name] = entry
		}
	}
	for i := 0; i < 28; i++ {
		out.inventory[i] = s.entry(value.inventory[i])
	}
	return out
}

// savedLoadouts reads the persisted attribute shape:
// {a|b|c: {spellbook, worn:{slot:index}, inventory:[..]}}.
func savedLoadouts(player *game.Player) map[string]loadoutValue {
	out := map[string]loadoutValue{}
	raw, ok := player.GetAttribute(loadoutsAttr).(map[string]any)
	if !ok {
		return out
	}
	for letter, value := range raw {
		entry, ok := value.(map[string]any)
		if !ok {
			continue
		}
		loadout := loadoutValue{worn: map[string]int{}}
		loadout.spellbook, _ = attrInt(entry["spellbook"])
		if worn, ok := entry["worn"].(map[string]any); ok {
			for slot, index := range worn {
				loadout.worn[slot], _ = attrInt(index)
			}
		}
		if inventory, ok := entry["inventory"].([]any); ok {
			for i := 0; i < 28 && i < len(inventory); i++ {
				loadout.inventory[i], _ = attrInt(inventory[i])
			}
		}
		out[letter] = loadout
	}
	return out
}

func (s *state) loadout(player *game.Player, build int) loadoutValue {
	if saved, ok := savedLoadouts(player)[builds[build].letter]; ok {
		return s.copyLoadout(saved)
	}
	return s.copyLoadout(builds[build].def)
}

func (s *state) saveLoadout(player *game.Player, build int, value loadoutValue) {
	saved := map[string]any{}
	for letter, own := range savedLoadouts(player) {
		saved[letter] = loadoutShape(s.copyLoadout(own))
	}
	saved[builds[build].letter] = loadoutShape(s.copyLoadout(value))
	player.SetAttribute(loadoutsAttr, saved)
}

func loadoutShape(value loadoutValue) map[string]any {
	worn := map[string]any{}
	for slot, index := range value.worn {
		worn[slot] = index
	}
	inventory := make([]any, 28)
	for i, entry := range value.inventory {
		inventory[i] = entry
	}
	return map[string]any{
		"spellbook": value.spellbook,
		"worn":      worn,
		"inventory": inventory,
	}
}

func (s *state) sendLoadout(player *game.Player, build int, value loadoutValue) {
	letter := builds[build].letter
	s.varbit(player, "pvpa_loadout_"+letter+"_spellbook", value.spellbook)
	for _, slot := range wornSlots {
		s.varbit(player, "pvpa_loadout_"+letter+"_worn_"+slot.name,
			value.worn[slot.name])
	}
	for i := 0; i < 28; i++ {
		s.varbit(player,
			fmt.Sprintf("pvpa_loadout_%s_inv_%02d", letter, i),
			value.inventory[i])
	}
}

func (s *state) sendLoadouts(player *game.Player) {
	for build := 0; build < 3; build++ {
		s.sendLoadout(player, build, s.loadout(player, build))
	}
}

func (s *state) itemOf(value int) int {
	if value == 0 || s.tables == nil {
		return -1
	}
	if id, ok := s.tables.enum[value]; ok {
		return id
	}
	return -1
}

func (s *state) valueOf(itemID int) int {
	if s.tables == nil {
		return 0
	}
	best := 0
	for value, id := range s.tables.enum {
		if id == itemID && value > 0 && (best == 0 || value < best) {
			best = value
		}
	}
	return best
}

func equipSlotOf(player *game.Player, id int) int {
	defs := player.ItemDefinitions()
	if defs == nil {
		return -1
	}
	return defs.EquipmentSlot(id)
}

type loadoutItem struct {
	id, amount int
	present    bool
}

// itemsOf is the load-out as 42 items (worn then inventory).
func (s *state) itemsOf(value loadoutValue) [42]loadoutItem {
	var items [42]loadoutItem
	for _, slot := range wornSlots {
		if id := s.itemOf(value.worn[slot.name]); id > 0 {
			amount := 1
			if slot.name == "quiver" {
				amount = quiverAmount
			}
			items[slot.index] = loadoutItem{id: id, amount: amount, present: true}
		}
	}
	for slot, entry := range value.inventory {
		if id := s.itemOf(entry); id > 0 {
			items[14+slot] = loadoutItem{id: id, amount: 1, present: true}
		}
	}
	return items
}

func (s *state) sendView(viewer, owner *game.Player, build, script int) {
	value := s.loadout(owner, build)
	s.varbit(viewer, "pvpa_unrankedduel_transmit_opponentspellbook",
		value.spellbook)
	items := s.itemsOf(value)
	slots := make([]protocol.ItemSlot, len(items))
	for slot, item := range items {
		id, amount := -1, 0
		if item.present {
			id, amount = item.id, item.amount
		}
		slots[slot] = protocol.ItemSlot{Slot: slot, ItemID: id, Quantity: amount}
	}
	s.interfaceScript(viewer, script, nil, nil,
		map[int]protocol.ScriptInventorySnapshot{
			viewInventory: {Capacity: len(items), Slots: slots},
		})
}

// --- in a fight ---

func giveLevels(player *game.Player, build int) {
	skills := player.Skills()
	for skill, level := range builds[build].levels {
		skills.SetMaxLevels(skill, level, false)
		skills.SetExperiences(skill, 0, false)
		skills.SetCurrentLevel(skill, level, true)
	}
}

type buildWearer struct{ build int }

func (w buildWearer) MaxLevel(skill int) int {
	if level, ok := builds[w.build].levels[skill]; ok {
		return level
	}
	return int(^uint(0) >> 1)
}

func (w buildWearer) CombatLevel() int {
	levels := make([]int, game.SkillCount)
	for i := range levels {
		levels[i] = 1
	}
	for skill, level := range builds[w.build].levels {
		levels[skill] = level
	}
	return game.CalculateCombatLevel(levels)
}

func (s *state) supplied(player *game.Player, id, amount int) game.Item {
	item := game.NewItem(id, amount)
	s.emitEvent("item:fill-charges", map[string]any{
		"player": player, "item": &item, "handled": false,
	})
	return item
}

func (s *state) equip(player *game.Player, build int) {
	value := s.loadout(player, build)
	giveLevels(player, build)
	items := s.itemsOf(value)
	equipment := player.Equipment()
	wearer := buildWearer{build: build}
	for slot := 0; slot < 14; slot++ {
		if !items[slot].present {
			continue
		}
		item := s.supplied(player, items[slot].id, items[slot].amount)
		if unmet := game.GetUnmetRequirement(wearer,
			player.ItemDefinitions(), item.ID()); unmet != nil {
			player.SendMessage(game.RequirementMessage(*unmet,
				"your "+player.ItemName(item.ID())))
			continue
		}
		equipment.SetItem(slot, item)
	}
	equipment.RefreshItems()
	inventory := player.Inventory()
	for slot := 0; slot < 28; slot++ {
		if item := items[14+slot]; item.present {
			inventory.SetItem(slot, s.supplied(player, item.id, item.amount))
		}
	}
	inventory.RefreshItems()
	book := game.SpellbookAncient
	if value.spellbook >= 0 && value.spellbook < len(spellbookValues) {
		book = spellbookValues[value.spellbook]
	}
	player.SetSpellbook(book)
	if snd := senderOf(player); snd != nil {
		snd.SendTabInterface(magicTab, book.InterfaceID())
	}
	player.GetCombat().SetAutoCastSpell(nil)
	player.SetRunEnergy(100)
	player.GetCombat().SetSpecialPercentage(100)
	game.AssignWeaponInterface(player)
	player.Flags = player.Flags.Set(game.FlagAppearance)
	player.SendVarp(game.SpecialAttackOrbVarp, 1000)
	player.SendVarp(game.SpecialAttackStateVarp, 0)
}

// --- copying ---

func (s *state) copyFrom(player, owner *game.Player, build int) {
	value := s.copyLoadout(s.loadout(owner, build))
	s.saveLoadout(player, build, value)
	s.sendLoadout(player, build, value)
	player.SendMessage(message("copied", map[string]string{
		"build": buildName(build), "name": owner.GetDisplayName(),
	}))
}

func (s *state) askCopy(player, owner *game.Player, build int,
	popup string, onCopied func()) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	target := s.component(popup)
	snd.SendSubInterface(target, s.interfaceID(popupInterface), 1)
	snd.SendClientScript(popupScript,
		game.ClientScriptString(message("copyPopup", map[string]string{
			"name": owner.GetDisplayName(), "build": buildName(build),
		})),
		game.ClientScriptInt(target))
	player.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(answer int) {
			snd.CloseInterface(s.interfaceID(popupInterface))
			if answer != 1 {
				player.SendMessage(message("notChanged", nil))
				return
			}
			s.copyFrom(player, owner, build)
			if onCopied != nil {
				onCopied()
			}
		},
	})
}

// --- the editors ---

func (s *state) columnUID(iface string, build int, part string) int {
	return s.component(fmt.Sprintf("%s:%d%s", iface, build, part))
}

type columnPart struct {
	build int
	part  string // inventory | items_list | trash | spellbook_menu | seek | worn
	slot  string
}

func (s *state) partOf(iface string, buttonID int) (columnPart, bool) {
	for build := 0; build < 3; build++ {
		for _, part := range []string{
			"inventory", "items_list", "trash", "spellbook_menu", "seek",
		} {
			if s.columnUID(iface, build, part) == buttonID {
				return columnPart{build: build, part: part}, true
			}
		}
		for _, slot := range wornSlots {
			if s.columnUID(iface, build, fmt.Sprintf("slot%d", slot.index)) == buttonID {
				return columnPart{build: build, part: "worn", slot: slot.name}, true
			}
		}
	}
	return columnPart{}, false
}

func (s *state) sendColumnEvents(player *game.Player, iface string) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	for build := 0; build < 3; build++ {
		snd.SendInterfaceFlagsRange(s.columnUID(iface, build, "inventory"),
			0, 27, eventOp1|eventOp2|eventOp10|eventDepth2|eventDragTarget)
	}
	indices := []int{}
	for _, slot := range wornSlots {
		indices = append(indices, slot.index)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(indices)))
	for _, index := range indices {
		for build := 0; build < 3; build++ {
			snd.SendInterfaceFlagsRange(
				s.columnUID(iface, build, fmt.Sprintf("slot%d", index)),
				1, 1, eventOp1|eventOp10|eventDepth3|eventDragTarget)
		}
	}
	for build := 0; build < 3; build++ {
		snd.SendInterfaceFlagsRange(s.columnUID(iface, build, "trash"),
			-1, -1, eventDragTarget)
	}
	end := 0
	if s.tables != nil {
		end = s.tables.enumEnd
	}
	for build := 0; build < 3; build++ {
		snd.SendInterfaceFlagsRange(s.columnUID(iface, build, "items_list"),
			1, end, eventOp1|eventOp10|eventDepth3)
	}
	for build := 0; build < 3; build++ {
		snd.SendInterfaceFlagsRange(s.columnUID(iface, build, "spellbook_menu"),
			1, 3, eventOp1)
	}
}

func (s *state) editable(player *game.Player, iface string, build int) bool {
	editor := s.editors()[iface]
	return editor != nil &&
		player.GetInterfaceId() == s.interfaceID(iface) &&
		editor.canEdit(player, build)
}

func (s *state) changeLoadout(player *game.Player, iface string, build int,
	mutate func(*loadoutValue) bool) {
	value := s.copyLoadout(s.loadout(player, build))
	if !mutate(&value) {
		return
	}
	s.saveLoadout(player, build, value)
	s.sendLoadout(player, build, value)
	if editor := s.editors()[iface]; editor != nil && editor.changed != nil {
		editor.changed(player, build)
	}
}

func (s *state) discardSound(player *game.Player) {
	if snd := senderOf(player); snd != nil {
		snd.SendSound(discardSound, 100, 0)
	}
}

func (s *state) examine(player *game.Player, id int) {
	if id <= 0 {
		return
	}
	src, _ := player.ItemDefinitions().(game.ShopItemDefinitionSource)
	game.ExamineItem(player, id, 1, src)
}

func (s *state) validSlot(part string, slot int) bool {
	switch part {
	case "inventory":
		return slot >= 0 && slot < 28
	case "items_list":
		return s.entry(slot) > 0
	case "spellbook_menu":
		return slot >= 1 && slot <= 3
	}
	return true
}

func (s *state) editorClick(iface string, event *plugins.InterfaceActionClickEvent) bool {
	where, ok := s.partOf(iface, event.ButtonID)
	if !ok {
		return false
	}
	event.Handled = true
	player := event.Player
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	if !s.validSlot(where.part, slot) {
		return true
	}
	if op == 10 {
		var value int
		switch where.part {
		case "items_list":
			value = slot
		case "inventory":
			value = s.loadout(player, where.build).inventory[slot]
		default:
			value = s.loadout(player, where.build).worn[where.slot]
		}
		s.examine(player, s.itemOf(value))
		return true
	}
	if where.part == "seek" {
		s.seek(player, iface, where.build)
		return true
	}
	if !s.editable(player, iface, where.build) {
		return true
	}
	switch where.part {
	case "inventory":
		s.changeLoadout(player, iface, where.build, func(value *loadoutValue) bool {
			if value.inventory[slot] == 0 {
				return false
			}
			value.inventory[slot] = 0
			return true
		})
		s.discardSound(player)
	case "worn":
		s.changeLoadout(player, iface, where.build, func(value *loadoutValue) bool {
			if value.worn[where.slot] == 0 {
				return false
			}
			value.worn[where.slot] = 0
			return true
		})
		s.discardSound(player)
	case "items_list":
		if s.itemOf(slot) <= 0 {
			return true
		}
		s.changeLoadout(player, iface, where.build, func(value *loadoutValue) bool {
			for free := 0; free < 28; free++ {
				if value.inventory[free] == 0 {
					value.inventory[free] = slot
					return true
				}
			}
			return false
		})
	case "spellbook_menu":
		book := slot - 1
		if book < 0 || book > 2 {
			return true
		}
		s.changeLoadout(player, iface, where.build, func(value *loadoutValue) bool {
			value.spellbook = book
			return true
		})
	}
	return true
}

func (s *state) seek(player *game.Player, iface string, build int) {
	player.SetEnteredSyntaxAction(&game.EnteredSyntaxAction{
		Execute: func(input string) {
			id, err := strconv.Atoi(input)
			if err != nil || s.valueOf(id) == 0 {
				return
			}
			if snd := senderOf(player); snd != nil {
				snd.SendClientScript(scrollToScript,
					game.ClientScriptInt(build), game.ClientScriptInt(id),
					game.ClientScriptInt(s.columnUID(iface, build, "items_list")),
					game.ClientScriptInt(s.component(
						fmt.Sprintf("%s:%ditems_scrollbar", iface, build))))
			}
		},
	})
	s.interfaceScript(player, seekScript, []protocol.ScriptArg{
		protocol.ScriptArgString(message("seek", nil)),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(seekEnum),
		protocol.ScriptArgInt(1),
	}, nil, nil)
}

func (s *state) editorDrag(iface string, event *plugins.WidgetActionEvent) bool {
	drag, ok := event.Packet.(protocol.WidgetDrag)
	if !ok {
		return false
	}
	player := event.Player
	from, ok := s.partOf(iface, int(drag.SourceWidgetID))
	if !ok {
		return false
	}
	event.Handled = true
	to, ok := s.partOf(iface, int(drag.TargetWidgetID))
	if !ok || to.build != from.build || !s.editable(player, iface, from.build) {
		return true
	}
	fromSlot, toSlot := drag.SourceSlot, drag.TargetSlot
	if !s.validSlot(from.part, fromSlot) || !s.validSlot(to.part, toSlot) {
		return true
	}
	s.changeLoadout(player, iface, from.build, func(value *loadoutValue) bool {
		if to.part == "trash" {
			if from.part == "inventory" && value.inventory[fromSlot] != 0 {
				value.inventory[fromSlot] = 0
			} else if from.part == "worn" && value.worn[from.slot] != 0 {
				value.worn[from.slot] = 0
			} else {
				return false
			}
			s.discardSound(player)
			return true
		}
		switch {
		case from.part == "inventory" && to.part == "inventory":
			if fromSlot == toSlot {
				return false
			}
			value.inventory[fromSlot], value.inventory[toSlot] =
				value.inventory[toSlot], value.inventory[fromSlot]
			return true
		case from.part == "items_list" && to.part == "inventory":
			if s.itemOf(fromSlot) <= 0 || value.inventory[toSlot] != 0 {
				return false
			}
			value.inventory[toSlot] = fromSlot
			return true
		case from.part == "inventory" && to.part == "worn":
			moved := value.inventory[fromSlot]
			if moved == 0 ||
				equipSlotOf(player, s.itemOf(moved)) != wornSlotIndex(to.slot) {
				return false
			}
			value.inventory[fromSlot] = value.worn[to.slot]
			value.worn[to.slot] = moved
			return true
		case from.part == "worn" && to.part == "inventory":
			moved := value.worn[from.slot]
			there := value.inventory[toSlot]
			if moved == 0 || (there != 0 &&
				equipSlotOf(player, s.itemOf(there)) != wornSlotIndex(from.slot)) {
				return false
			}
			value.worn[from.slot] = there
			value.inventory[toSlot] = moved
			return true
		}
		return false
	})
	return true
}

func (s *state) editorComponents() []int {
	uids := []int{}
	for _, iface := range []string{suppliesInterface, unrankedInterface} {
		for build := 0; build < 3; build++ {
			for _, part := range []string{
				"inventory", "items_list", "spellbook_menu", "seek",
			} {
				uids = append(uids, s.columnUID(iface, build, part))
			}
			for _, slot := range wornSlots {
				uids = append(uids,
					s.columnUID(iface, build, fmt.Sprintf("slot%d", slot.index)))
			}
		}
	}
	valid := uids[:0]
	for _, id := range uids {
		if id >= 0 {
			valid = append(valid, id)
		}
	}
	return valid
}

// --- the supplies chest ---

func (s *state) lockBuild(player *game.Player, build *int) {
	if build == nil {
		delete(s.lockedBuilds, player)
	} else {
		s.lockedBuilds[player] = *build
	}
}

func (s *state) openChest(player *game.Player, battletype int) bool {
	snd := senderOf(player)
	locked, hasLocked := s.lockedBuilds[player]
	build := s.preferredBuild(player)
	if hasLocked {
		build = locked
	}
	s.varbit(player, "pvpa_transmit_caneditbuild", 0)
	s.varbit(player, "pvpa_transmit_battletype", battletype)
	s.varbit(player, "pvpa_transmit_build", build)
	s.sendLoadouts(player)
	s.openModal(player, suppliesInterface)
	if snd != nil {
		snd.SendInterfaceFlagsRange(
			s.component(suppliesInterface+":top"), 0, 0, eventOp1)
	}
	s.sendColumnEvents(player, suppliesInterface)
	if snd != nil {
		snd.SendInterfaceFlagsRange(
			s.component(suppliesInterface+":buildtypes"), 0, 2, eventOp1)
	}
	return true
}

func (s *state) chooseChestBuild(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	if _, locked := s.lockedBuilds[player]; locked {
		player.SendMessage(message("fixedBuild", nil))
	} else if event.HasSlot && event.Slot >= 0 && event.Slot <= 2 {
		s.setPreferredBuild(player, event.Slot)
	}
	return true
}

// --- sharing ---

func (s *state) offerShare(player, target *game.Player) {
	if !nearby(player, target) ||
		s.shareViewing[player] != nil || s.shareViewing[target] != nil {
		return
	}
	if s.shareOffers[target] == player {
		delete(s.shareOffers, target)
		delete(s.shareOffers, player)
		s.openShare(player, target)
		s.openShare(target, player)
		return
	}
	s.shareOffers[player] = target
	s.chat(player, chatTrade, message("sharing", nil), nil)
	s.chat(target, chatTradereq, message("shareOffer", nil), player)
}

func (s *state) openShare(viewer, owner *game.Player) {
	snd := senderOf(viewer)
	build := s.preferredBuild(owner)
	s.varbit(viewer, "pvpa_transmit_build", build)
	s.sendView(viewer, owner, build, -1)
	s.openModal(viewer, shareInterface)
	s.shareViewing[viewer] = owner
	if snd == nil {
		return
	}
	snd.SendString("View & Copy Load-outs: "+owner.GetDisplayName(),
		s.component(shareInterface+":title"))
	snd.SendInterfaceFlagsRange(s.component(shareInterface+":inventory"),
		0, 27, eventOp1|eventOp10)
	indices := []int{}
	for _, slot := range wornSlots {
		indices = append(indices, slot.index)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(indices)))
	for _, index := range indices {
		snd.SendInterfaceFlagsRange(
			s.component(fmt.Sprintf("%s:slot%d", shareInterface, index)),
			1, 1, eventOp10)
	}
}

func (s *state) shareTab(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	owner := s.shareViewing[player]
	build := -1
	for b := 0; b < 3; b++ {
		if s.component(fmt.Sprintf("%s:tab_equipment%d", shareInterface, b)) == event.ButtonID {
			build = b
		}
	}
	if owner == nil || build < 0 {
		return true
	}
	s.shareShown[player] = build
	s.varbit(player, "pvpa_transmit_build", build)
	s.sendView(player, owner, build, -1)
	return true
}

func (s *state) shownBuild(player *game.Player) int {
	if build, ok := s.shareShown[player]; ok {
		return build
	}
	return s.preferredBuild(s.shareViewing[player])
}

func (s *state) shareCopy(event *plugins.InterfaceActionClickEvent) bool {
	player := event.Player
	owner := s.shareViewing[player]
	if owner == nil {
		return true
	}
	s.askCopy(player, owner, s.shownBuild(player), shareInterface+":popup", nil)
	return true
}

func (s *state) shareClosed(player *game.Player, interfaceID int) {
	if interfaceID != s.interfaceID(shareInterface) {
		return
	}
	owner := s.shareViewing[player]
	if owner == nil {
		return
	}
	delete(s.shareViewing, player)
	delete(s.shareShown, player)
	if s.shareViewing[owner] == player {
		delete(s.shareViewing, owner)
		delete(s.shareShown, owner)
		owner.SendMessage(message("closedMenu",
			map[string]string{"name": player.GetDisplayName()}))
		if snd := senderOf(owner); snd != nil {
			snd.SendInterfaceRemoval()
		}
	}
}

func (s *state) shareForget(player *game.Player) {
	delete(s.shareOffers, player)
	for from, to := range s.shareOffers {
		if to == player {
			delete(s.shareOffers, from)
		}
	}
	if s.shareViewing[player] != nil {
		s.shareClosed(player, s.interfaceID(shareInterface))
	}
}
