package duelarena

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Legacy Duel (DuelArena.plugin.js): the Emir's Arena
// duel challenges, rules screens, optional stakes, the
// arena fight, and settlement.

const (
	cacheOptionsGroup = 755
	cacheAcceptChild  = 86
	cacheDeclineChild = 87
	confirmGroup      = 756
	optionsGroup      = 30011
	coinsID           = 995
	pvpLayoutScript   = 386
	varbitBattlearea  = 14017
	varbitChallenge   = 14022
	mainModalUID      = (161 << 16) | 16
	opponentInventory = 2000
	duelOption        = 1
	loadoutsOption    = 4
	forfeitOption     = 6
	requestDelayTicks = 4
)

var (
	arenaBoundary = game.NewBoundary(3326, 3383, 3197, 3295, 0)
	arenaExit     = game.Location{X: 3366, Y: 3266, Z: 0}
	cacheHidden   = func() []int {
		uids := []int{}
		for _, child := range []int{2, 3, 5, 29, 42, 70, 82, 83, 84, 88, 98} {
			uids = append(uids, uid(cacheOptionsGroup, child))
		}
		return uids
	}()
)

func uid(group, child int) int { return (group << 16) | child }

// obstaclesRule is new DuelRule(10, -1): bit 10 has no
// named var in game/duelling.go.
var obstaclesRule = struct{ bit int }{10}

type ruleRow struct {
	component int
	bit       int
	text      string
	x, y      int
}

var ruleRows = []ruleRow{
	{30, game.DuelRuleNoRanged.ButtonID(), "No Ranged", 15, 164},
	{31, game.DuelRuleNoMelee.ButtonID(), "No Melee", 15, 186},
	{32, game.DuelRuleNoMagic.ButtonID(), "No Magic", 15, 208},
	{33, game.DuelRuleNoSpecialAttacks.ButtonID(), "No Sp. Atk", 15, 230},
	{34, game.DuelRuleFunWeapons.ButtonID(), "Fun Weapons", 15, 252},
	{35, game.DuelRuleNoForfeit.ButtonID(), "No Forfeit", 15, 274},
	{36, game.DuelRuleNoPotions.ButtonID(), "No Drinks", 364, 171},
	{37, game.DuelRuleNoFood.ButtonID(), "No Food", 364, 193},
	{38, game.DuelRuleNoPrayer.ButtonID(), "No Prayer", 364, 215},
	{39, game.DuelRuleNoMovement.ButtonID(), "No Movement", 364, 237},
	{40, obstaclesRule.bit, "Obstacles", 364, 259},
}

var optionRuleButtons = func() map[int]int {
	buttons := map[int]int{}
	for i, row := range ruleRows {
		buttons[row.component] = row.bit
		buttons[220+i] = row.bit
		buttons[240+i] = row.bit
		buttons[260+i] = row.bit
	}
	return buttons
}()

var cacheRuleButtons = map[int]game.DuelRule{
	30: game.DuelRuleNoRanged, 31: game.DuelRuleNoMelee,
	32: game.DuelRuleNoMagic, 33: game.DuelRuleNoSpecialAttacks,
	34: game.DuelRuleFunWeapons, 35: game.DuelRuleNoForfeit,
	36: game.DuelRuleNoPrayer, 37: game.DuelRuleNoPotions,
	38: game.DuelRuleNoFood, 39: game.DuelRuleNoMovement,
	40: game.DuelRuleLockWeapon, 41: game.DuelRuleShowInventories,
	48: game.DuelRuleNoHelm, 49: game.DuelRuleNoCape,
	50: game.DuelRuleNoAmulet, 51: game.DuelRuleNoWeapon,
	52: game.DuelRuleNoBody, 53: game.DuelRuleNoShield,
	54: game.DuelRuleNoLegs, 55: game.DuelRuleNoGloves,
	56: game.DuelRuleNoBoots, 57: game.DuelRuleNoRing,
	58: game.DuelRuleNoAmmunition,
}

var equipmentRules = []game.DuelRule{
	game.DuelRuleNoHelm, game.DuelRuleNoCape,
	game.DuelRuleNoAmulet, game.DuelRuleNoWeapon,
	game.DuelRuleNoBody, game.DuelRuleNoShield,
	game.DuelRuleNoLegs, game.DuelRuleNoGloves,
	game.DuelRuleNoBoots, game.DuelRuleNoRing,
	game.DuelRuleNoAmmunition,
}

// LegacySession is one Legacy Duel session.
type LegacySession struct {
	players   [2]*game.Player
	mask      int
	accepted  map[*game.Player]bool
	offers    map[*game.Player]map[int]game.Item
	stage     string // options | confirm | fight
	snapshots [2]string
	revision  int
	task      *game.Task
}

func (sess *LegacySession) other(p *game.Player) *game.Player {
	if sess.players[0] == p {
		return sess.players[1]
	}
	return sess.players[0]
}

// Custom-event payloads (the DuelArena emits).
type CanStakeRequest struct {
	Player  *game.Player
	Session *LegacySession
	Allow   bool
	Message string
}

type DuelWonEvent struct{ Winner, Loser *game.Player }

type SettleWinningsEvent struct {
	Player  *game.Player
	Session *LegacySession
	Owners  []*game.Player
	Handled bool
}

type ValidateWinningsEvent struct {
	Player   *game.Player
	Session  *LegacySession
	Winnings []game.Item
	Handled  bool
}

type DuelRequestEvent struct {
	Player     *game.Player
	Challenger *game.Player
	Accept     bool
}

type DuelAcceptEvent struct {
	Player  *game.Player
	Session *LegacySession
	Accept  bool
}

type PhoenixEligibleEvent struct {
	Player  *game.Player
	Blocked bool
}

type CountStatsEvent struct {
	Killer, Victim *game.Player
	Allow          bool
}

// --- staking interface (buildDuelInterface) ---

const (
	uiRoot                = 0
	uiTitle               = 6
	uiYourStakeLabel      = 10
	uiOpponentStakeLabel  = 11
	uiYourItems           = 12
	uiYourScrollbar       = 13
	uiOpponentItems       = 14
	uiOpponentScrollbar   = 15
	equipBackgroundStart  = 100
	equipPlaceholderStart = 120
	equipItemStart        = 140
	ruleIconStart         = 220
	ruleCheckStart        = 240
	ruleLabelStart        = 260
)

// equipmentLayout is PresetsWidget.PvpMode's
// EQUIPMENT_LAYOUT + placeholder sprites (enum 904);
// only addEquipmentWidgets is transcribed.
var equipmentLayout = []struct{ slot, column, row int }{
	{0, 1, 0}, {1, 0, 1}, {2, 1, 1}, {13, 2, 1},
	{3, 0, 2}, {4, 1, 2}, {5, 2, 2}, {7, 1, 3},
	{9, 0, 4}, {10, 1, 4}, {12, 2, 4},
}

var equipmentSlots = func() []int {
	slots := []int{}
	for _, entry := range equipmentLayout {
		slots = append(slots, entry.slot)
	}
	return slots
}()

var equipmentPlaceholderSprites = map[int]int{
	0: 156, 1: 157, 2: 158, 3: 159, 4: 161, 5: 162,
	7: 163, 9: 164, 10: 165, 12: 160, 13: 166,
}

type widgetGroup struct {
	groupID int
	widgets []map[string]any
}

func (g *widgetGroup) add(component, parent int, overrides map[string]any) int {
	id := uid(g.groupID, component)
	widget := map[string]any{
		"uid": id, "id": id, "childIndex": -1, "parentUid": parent,
		"groupId": g.groupID, "fileId": component, "isIf3": true,
		"type": 0, "contentType": 0,
		"rawX": 0, "rawY": 0, "rawWidth": 0, "rawHeight": 0,
		"widthMode": 0, "heightMode": 0,
		"xPositionMode": 0, "yPositionMode": 0,
		"x": 0, "y": 0, "width": 0, "height": 0,
		"scrollX": 0, "scrollY": 0, "scrollWidth": 0, "scrollHeight": 0,
		"isHidden": false, "hidden": false, "cachedHidden": false,
		"rootIndex": -1, "cycle": -1, "modelFrame": 0,
		"modelFrameCycle": 0, "aspectWidth": 1, "aspectHeight": 1,
		"itemId": -1, "itemQuantity": 0,
	}
	for key, value := range overrides {
		widget[key] = value
	}
	g.widgets = append(g.widgets, widget)
	return id
}

func buildDuelInterface() map[string]any {
	group := &widgetGroup{groupID: optionsGroup}
	root := group.add(uiRoot, -1, map[string]any{
		"rawWidth": 0, "rawHeight": 0, "widthMode": 1, "heightMode": 1,
		"width": 508, "height": 330, "xPositionMode": 1, "yPositionMode": 1,
	})
	text := func(component, x, y, width int, value string, overrides map[string]any) {
		widget := map[string]any{
			"type": 4, "rawX": x, "rawY": y, "rawWidth": width,
			"rawHeight": 16, "width": width, "height": 16,
			"text": value, "fontId": 494, "textColor": 0xffff00,
			"textShadowed": true, "yTextAlignment": 1,
		}
		for key, v := range overrides {
			widget[key] = v
		}
		group.add(component, root, widget)
	}
	text(uiTitle, 9, 8, 440, "Dueling with:",
		map[string]any{"textColor": 0xffb83f})
	panel := func(label int, title string, view, scrollbar, x, width int) {
		text(label, x+4, 35, width-8, title, nil)
		viewWidth := width - 22
		group.add(view, root, map[string]any{
			"rawX": x + 2, "rawY": 54, "rawWidth": viewWidth,
			"rawHeight": 102, "width": viewWidth, "height": 102,
			"scrollWidth": viewWidth, "scrollHeight": 252,
		})
		group.add(scrollbar, root, map[string]any{
			"rawX": x + width - 18, "rawY": 36, "rawWidth": 16,
			"rawHeight": 122, "width": 16, "height": 122,
			"noClickThrough": true,
		})
	}
	panel(uiYourStakeLabel, "Your Stake:", uiYourItems, uiYourScrollbar, 5, 158)
	panel(uiOpponentStakeLabel, "Opponents Stake:", uiOpponentItems, uiOpponentScrollbar, 334, 152)

	for _, entry := range equipmentLayout {
		slotX := 178 + entry.column*56
		slotY := 35 + entry.row*40
		group.add(equipBackgroundStart+entry.slot, root, map[string]any{
			"type": 5, "rawX": slotX, "rawY": slotY, "rawWidth": 36,
			"rawHeight": 36, "width": 36, "height": 36, "spriteId": 170,
		})
		group.add(equipPlaceholderStart+entry.slot, root, map[string]any{
			"type": 5, "rawX": slotX, "rawY": slotY + 2, "rawWidth": 32,
			"rawHeight": 32, "width": 32, "height": 32,
			"spriteId": equipmentPlaceholderSprites[entry.slot],
		})
		group.add(equipItemStart+entry.slot, root, map[string]any{
			"type": 5, "rawX": slotX, "rawY": slotY + 2, "rawWidth": 36,
			"rawHeight": 32, "width": 36, "height": 32,
			"itemQuantityMode": 2, "borderType": 1,
			"graphicShadow": 0x333333, "shadowColor": 0x333333, "text": "",
		})
	}
	for _, widget := range group.widgets {
		switch widget["fileId"] {
		case 113, 133, 153:
			widget["rawX"] = widget["rawX"].(int) - 16
		}
	}
	for i, row := range ruleRows {
		group.add(ruleIconStart+i, root, map[string]any{
			"type": 5, "rawX": row.x + 4, "rawY": row.y + 1,
			"rawWidth": 16, "rawHeight": 16, "width": 16, "height": 16,
			"spriteId": 697, "actions": []string{"Toggle"}, "flags": 1 << 1,
		})
		group.add(ruleCheckStart+i, root, map[string]any{
			"type": 5, "rawX": row.x + 4, "rawY": row.y + 1,
			"rawWidth": 16, "rawHeight": 16, "width": 16, "height": 16,
			"spriteId": 699, "isHidden": true, "hidden": true,
			"actions": []string{"Toggle"}, "flags": 1 << 1,
		})
		text(ruleLabelStart+i, row.x+24, row.y+2, 112, row.text,
			map[string]any{"actions": []string{"Toggle"}, "flags": 1 << 1})
	}
	widgets := make([]any, len(group.widgets))
	for i, widget := range group.widgets {
		widgets[i] = widget
	}
	return map[string]any{
		"groupId": optionsGroup,
		"widgets": widgets,
		"scroll": []any{
			map[string]any{"viewComponent": uiYourItems,
				"scrollbarComponent": uiYourScrollbar, "contentHeight": 252},
			map[string]any{"viewComponent": uiOpponentItems,
				"scrollbarComponent": uiOpponentScrollbar, "contentHeight": 252},
		},
	}
}

// --- helpers ---

func (s *state) inZone(player *game.Player) bool {
	if player == nil {
		return false
	}
	for _, boundary := range s.duelZone {
		if boundary.Inside(player.Location()) {
			return true
		}
	}
	return false
}

func hasRule(player *game.Player, rule game.DuelRule) bool {
	return player.Dueling().RuleSet(rule)
}

func resetCombat(player *game.Player) {
	combat := player.GetCombat()
	combat.Reset()
	combat.HitQueue().Clear()
	combat.SetUnderAttack(nil)
	combat.GetKiller(true)
}

func inCombat(player *game.Player) bool {
	return game.InCombat(&player.Mobile) ||
		player.GetCombat().HitQueue().HasPendingWork()
}

func (s *state) resetState(player *game.Player) {
	dueling := player.Dueling()
	for _, set := range dueling.Rules() {
		if set {
			player.SendVarp(286, 0)
			break
		}
	}
	dueling.SetState(game.DuelStateNone)
	dueling.SetInteract(nil)
	rules := dueling.Rules()
	for i := range rules {
		rules[i] = false
	}
	dueling.ButtonDelay().Stop()
	delete(s.requests, player)
	delete(s.requestDelay, player)
}

func snapshotOf(player *game.Player) string {
	parts := make([]string, 0, 2)
	for _, container := range []game.Container{player.Inventory(), player.Equipment()} {
		items := []string{}
		for _, item := range container.Items() {
			meta := "null"
			if m := item.Meta(); m != nil {
				if raw, err := json.Marshal(m); err == nil {
					meta = string(raw)
				}
			}
			items = append(items, fmt.Sprintf("%d:%d:%s", item.ID(), item.Amount(), meta))
		}
		parts = append(parts, strings.Join(items, ","))
	}
	return strings.Join(parts, ";")
}

func inventorySnapshot(container game.Container) protocol.ScriptInventorySnapshot {
	items := container.Items()
	slots := make([]protocol.ItemSlot, len(items))
	for slot, item := range items {
		slots[slot] = protocol.ItemSlot{
			Slot: slot, ItemID: item.ID(), Quantity: item.Amount(),
		}
	}
	return protocol.ScriptInventorySnapshot{
		Capacity: container.Capacity(), Slots: slots,
	}
}

func sortedOfferSlots(offer map[int]game.Item) []int {
	slots := make([]int, 0, len(offer))
	for slot := range offer {
		slots = append(slots, slot)
	}
	sort.Ints(slots)
	return slots
}

func (s *state) stakeText(player *game.Player) string {
	sess := s.sessions[player]
	if sess == nil {
		return "Nothing"
	}
	parts := []string{}
	for _, slot := range sortedOfferSlots(sess.offers[player]) {
		item := sess.offers[player][slot]
		parts = append(parts, fmt.Sprintf("%s x %s",
			player.ItemName(item.ID()), groupThousands(item.Amount())))
	}
	if len(parts) == 0 {
		return "Nothing"
	}
	return strings.Join(parts, ", ")
}

func groupThousands(n int) string {
	text := itoa(n)
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return sign + text
}

func (s *state) renderAccept(player *game.Player, accepted bool) {
	text := "<col=00ff00>Accept</col>"
	if accepted {
		text = "<col=9f9f9f>Accepted</col>"
	}
	s.interfaceScript(player, 2425, []protocol.ScriptArg{
		protocol.ScriptArgString(text),
		protocol.ScriptArgInt(uid(cacheOptionsGroup, cacheAcceptChild)),
		protocol.ScriptArgInt(495), protocol.ScriptArgInt(0),
	}, nil, nil)
}

func (s *state) renderStakes(player *game.Player, sess *LegacySession) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	for _, view := range []struct {
		component, inventoryID int
		owner                  *game.Player
	}{
		{uiYourItems, 2001, player},
		{uiOpponentItems, 2002, sess.other(player)},
	} {
		own := view.owner == player
		slots := []protocol.ItemSlot{}
		for slot, invSlot := range sortedOfferSlots(sess.offers[view.owner]) {
			item := sess.offers[view.owner][invSlot]
			slots = append(slots, protocol.ItemSlot{
				Slot: slot, ItemID: item.ID(), Quantity: item.Amount(),
			})
		}
		args := []protocol.ScriptArg{
			protocol.ScriptArgInt(uid(optionsGroup, view.component)),
			protocol.ScriptArgInt(view.inventoryID),
			protocol.ScriptArgInt(4), protocol.ScriptArgInt(7),
			protocol.ScriptArgInt(1), protocol.ScriptArgInt(-1),
		}
		for _, action := range []string{
			"Remove-1", "Remove-5", "Remove-10", "Remove-All", "Remove-X",
		} {
			if !own {
				action = ""
			}
			args = append(args, protocol.ScriptArgString(action))
		}
		s.interfaceScript(player, 149, args, nil,
			map[int]protocol.ScriptInventorySnapshot{
				view.inventoryID: {Capacity: 28, Slots: slots},
			})
		flags := 0
		if own {
			flags = 1180734
		}
		snd.SendInterfaceFlagsRange(uid(optionsGroup, view.component), 0, 27, flags)
	}
}

func (s *state) allowStake(player *game.Player, sess *LegacySession) bool {
	request := &CanStakeRequest{Player: player, Session: sess, Allow: true}
	s.emitEvent("duelarena:can-stake", request)
	if request.Allow {
		return true
	}
	if request.Message != "" {
		player.SendMessage(request.Message)
	}
	return false
}

func (s *state) handleStake(event *plugins.InterfaceActionClickEvent) {
	event.Handled = true
	player := event.Player
	sess := s.sessions[player]
	if sess == nil || sess.stage != "options" ||
		player.GetInterfaceId() != optionsGroup {
		return
	}
	for i, p := range sess.players {
		if snapshotOf(p) != sess.snapshots[i] {
			s.showOptions(sess, "Items changed. Please review the duel again.")
			return
		}
	}
	slot := event.Slot
	if !event.HasSlot || slot < 0 || slot >= 28 {
		return
	}
	removing := event.ButtonID == uid(optionsGroup, uiYourItems)
	if !removing && !s.allowStake(player, sess) {
		return
	}
	offer := sess.offers[player]
	inventorySlot := slot
	var item game.Item
	if removing {
		slots := sortedOfferSlots(offer)
		if slot >= len(slots) {
			return
		}
		inventorySlot = slots[slot]
		item = offer[inventorySlot]
	} else {
		item = player.Inventory().ItemAt(slot)
	}
	if !item.IsValid() || (event.HasItemID && item.ID() != event.ItemID) {
		return
	}
	if item.ID() != coinsID && !item.IsTradeable(player.ItemDefinitions()) {
		player.SendMessage("You cannot stake that item.")
		return
	}
	action := event.Action
	if event.HasOpID {
		action = event.OpID
	}
	if action < 1 || action > 5 {
		return
	}
	var snapshots [2]string
	for i, p := range sess.players {
		snapshots[i] = snapshotOf(p)
	}
	revision := sess.revision
	change := func(amount int) {
		if s.sessions[player] != sess || sess.revision != revision ||
			sess.stage != "options" ||
			player.GetInterfaceId() != optionsGroup ||
			sess.offers[player] == nil {
			return
		}
		for i, p := range sess.players {
			if snapshotOf(p) != snapshots[i] {
				return
			}
		}
		if amount <= 0 {
			return
		}
		previous := 0
		if existing, ok := offer[inventorySlot]; ok {
			previous = existing.Amount()
		}
		var quantity int
		if removing {
			quantity = previous - amount
			if quantity < 0 {
				quantity = 0
			}
		} else {
			quantity = previous + amount
			if quantity > item.Amount() {
				quantity = item.Amount()
			}
			if quantity > 2147483647 {
				quantity = 2147483647
			}
		}
		if quantity == previous {
			return
		}
		if quantity > 0 {
			clone := item.Clone()
			clone.SetAmount(quantity)
			offer[inventorySlot] = clone
		} else {
			delete(offer, inventorySlot)
		}
		s.setRules(sess, sess.mask, false)
		for i, p := range sess.players {
			sess.snapshots[i] = snapshotOf(p)
		}
		for _, viewer := range sess.players {
			s.renderStakes(viewer, sess)
		}
		s.acceptBots(sess, "duelarena:rules-changed")
	}
	if action == 5 {
		player.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: change})
		if snd := senderOf(player); snd != nil {
			if removing {
				snd.SendEnterAmountPrompt("Remove how many?")
			} else {
				snd.SendEnterAmountPrompt("Stake how many?")
			}
		}
		return
	}
	change([]int{0, 1, 5, 10, 2147483647}[action])
}

func (s *state) renderEquipment(player *game.Player) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	items := player.Equipment().Items()
	for _, slot := range equipmentSlots {
		item := items[slot]
		valid := item.IsValid()
		itemID, amount := -1, 1
		if valid {
			itemID, amount = item.ID(), item.Amount()
		}
		snd.SendItemOnInterfaces(uid(optionsGroup, equipItemStart+slot), itemID, amount)
		snd.SendInterfaceDisplayState(uid(optionsGroup, equipPlaceholderStart+slot), valid)
	}
}

func (s *state) renderRules(player *game.Player, mask int) {
	snd := senderOf(player)
	if snd == nil {
		return
	}
	for i, row := range ruleRows {
		checked := mask&(1<<uint(row.bit)) != 0
		snd.SendInterfaceDisplayState(uid(optionsGroup, ruleCheckStart+i), !checked)
	}
}

func (s *state) acceptBots(sess *LegacySession, eventName string) {
	for _, player := range sess.players {
		if !player.IsPlayerBot() || sess.accepted[player] {
			continue
		}
		event := &DuelAcceptEvent{Player: player, Session: sess}
		s.emitEvent(eventName, event)
		if event.Accept {
			s.accept(player, sess, "duelarena:accept")
		}
	}
}

func (s *state) setRules(sess *LegacySession, mask int, notifyBots bool) {
	sess.revision++
	sess.mask = mask
	sess.accepted = map[*game.Player]bool{}
	for _, player := range sess.players {
		dueling := player.Dueling()
		rules := dueling.Rules()
		for bit := 0; bit < 28; bit++ {
			rules[bit] = mask&(1<<uint(bit)) != 0
		}
		dueling.SetState(game.DuelStateDuelScreen)
		player.SendVarp(286, mask)
		player.SendVarp(3465, 0)
		if player.GetInterfaceId() == optionsGroup {
			s.renderRules(player, mask)
			s.renderAccept(player, false)
		}
	}
	if notifyBots {
		s.acceptBots(sess, "duelarena:rules-changed")
	}
}

func (s *state) updateMenu(player *game.Player) {
	if s.fightOf[player] != nil {
		return
	}
	active := player.Dueling().InDuel()
	mode := "none"
	if active {
		mode = "fight"
	} else if s.inZone(player) {
		mode = "offer"
	}
	if s.menuState[player] == mode {
		return
	}
	s.menuState[player] = mode
	snd := senderOf(player)
	if snd == nil {
		return
	}
	option1 := ""
	if active {
		option1 = "Attack"
	} else if mode == "offer" {
		option1 = "Challenge"
	}
	snd.SendPlayerOption(duelOption, option1, active)
	option4 := ""
	if mode == "offer" {
		option4 = "Load-outs"
	}
	snd.SendPlayerOption(loadoutsOption, option4, false)
	option6 := ""
	if active && !hasRule(player, game.DuelRuleNoForfeit) {
		option6 = "Forfeit"
	}
	snd.SendPlayerOption(forfeitOption, option6, false)
}

func (s *state) refreshMenu(player *game.Player) {
	delete(s.menuState, player)
	s.updateMenu(player)
}

func (s *state) offersChallenge(player *game.Player) bool {
	return s.menuState[player] == "offer" &&
		s.fightOf[player] == nil && s.inZone(player)
}

func (s *state) routeChallenge(payload any) {
	route, ok := payload.(*plugins.PlayerOptionRouteEvent)
	if !ok || route.Option != duelOption || !s.offersChallenge(route.Player) {
		return
	}
	route.Handled = true
	player, target := route.Player, route.Target
	if queue := player.MovementQueue(); queue != nil {
		queue.WalkToEntity(game.PlayerTarget(target), func() {
			s.challenge(player, target)
		})
	} else {
		s.challenge(player, target)
	}
}

func (s *state) legacyPending(player, target *game.Player) bool {
	return s.requests[target] == player
}

func (s *state) syncDuelIcon(player *game.Player) {
	if player.IsPlayerBot() {
		return
	}
	visible := s.inZone(player)
	if current, ok := s.duelIcon[player]; ok && current == visible {
		return
	}
	snd := senderOf(player)
	if snd == nil {
		return
	}
	if visible {
		snd.SendVarbit(varbitBattlearea, 0)
		snd.SendVarbit(varbitChallenge, 1)
	} else {
		snd.SendVarbit(varbitChallenge, 0)
	}
	snd.SendClientScript(pvpLayoutScript)
	s.duelIcon[player] = visible
}

// end is end(session, loser); loser nil declines.
func (s *state) end(sess *LegacySession, loser *game.Player) {
	if s.sessions[sess.players[0]] != sess {
		return
	}
	if sess.task != nil {
		sess.task.Stop()
	}
	fought := sess.stage == "fight"
	for _, player := range sess.players {
		delete(s.sessions, player)
	}
	var winner *game.Player
	if fought && loser != nil {
		winner = sess.other(loser)
	}
	if winner != nil {
		s.emitEvent("duelarena:duel-won", &DuelWonEvent{Winner: winner, Loser: loser})
	}
	for _, player := range sess.players {
		if fought && hitpoints(player) <= 0 {
			s.pendingSafe[player] = true
		}
		s.resetState(player)
		if fought {
			resetCombat(player)
		} else {
			player.GetCombat().Reset()
		}
		if snd := senderOf(player); snd != nil {
			snd.SendInterfaceRemoval()
			snd.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		}
		if fought {
			resetAttributes(player)
			game.MovePlayerTo(player, arenaExit)
		}
		if fought && (loser == nil || player != loser) {
			owners := []*game.Player{player}
			if loser != nil {
				owners = []*game.Player{sess.players[0], sess.players[1]}
			}
			anyStake := false
			for _, owner := range owners {
				if len(sess.offers[owner]) > 0 {
					anyStake = true
				}
			}
			if anyStake {
				winnings := &SettleWinningsEvent{
					Player: player, Session: sess, Owners: owners,
				}
				s.emitEvent("duelarena:settle-winnings", winnings)
				if !winnings.Handled {
					for _, owner := range owners {
						for _, slot := range sortedOfferSlots(sess.offers[owner]) {
							s.settleItem(player, sess.offers[owner][slot])
						}
					}
					player.Inventory().RefreshItems()
				}
			}
		}
		player.SetStatus(game.PlayerStatusNone)
		switch {
		case loser == nil:
			player.SendMessage("Duel declined.")
		case player == loser:
			player.SendMessage("You lost the duel!")
		default:
			player.SendMessage("You won the duel!")
		}
		delete(s.menuState, player)
		s.updateMenu(player)
		s.emitEvent("persistence:save", map[string]any{
			"player": player, "reason": "duel-settlement",
		})
	}
}

func (s *state) settleItem(player *game.Player, item game.Item) {
	inventory := player.Inventory()
	defs := player.ItemDefinitions()
	var fits bool
	if defs != nil && defs.IsStackable(item.ID()) {
		sameMeta := false
		for _, existing := range inventory.Items() {
			if existing.ID() == item.ID() &&
				metaEqual(existing, item) {
				sameMeta = true
			}
		}
		fits = (inventory.GetFreeSlots() > 0 || sameMeta) &&
			inventory.GetAmount(item.ID())+item.Amount() <= 2147483647
	} else {
		fits = inventory.GetFreeSlots() >= item.Amount()
	}
	if fits {
		inventory.Add(item.Clone(), false)
		return
	}
	s.dropStake(player, item)
	player.SendMessage("Your inventory is full. Your duel stake is on the ground beneath you.")
}

func metaEqual(a, b game.Item) bool {
	am, bm := a.Meta(), b.Meta()
	if len(am) != len(bm) {
		return false
	}
	for key, value := range am {
		other, ok := bm[key]
		if !ok || string(value) != string(other) {
			return false
		}
	}
	return true
}

func (s *state) dropStake(player *game.Player, item game.Item) {
	if s.groundAdd != nil && s.groundAdd(player, item) {
		return
	}
	if s.api != nil {
		if manager := s.api.GetItemOnGroundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, player.Username,
				player.Location(), item.ID(), item.Amount(),
				nil, false, -1, false, nil))
			return
		}
	}
	if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(item.Clone(), player.Location(), player)
	}
}

func (s *state) showOptions(sess *LegacySession, info string) {
	if sess.snapshots != [2]string{} {
		for i, p := range sess.players {
			if snapshotOf(p) != sess.snapshots[i] {
				for _, player := range sess.players {
					sess.offers[player] = map[int]game.Item{}
				}
				break
			}
		}
	}
	sess.stage = "options"
	s.setRules(sess, sess.mask, false)
	for i, p := range sess.players {
		sess.snapshots[i] = snapshotOf(p)
	}
	if !s.staking {
		for _, player := range sess.players {
			other := sess.other(player)
			snd := senderOf(player)
			if snd != nil {
				snd.SendConfiguredInterface("duel-offer")
			}
			player.SetStatus(game.PlayerStatusDueling)
			if snd != nil {
				snd.SendString(other.GetDisplayName(), uid(cacheOptionsGroup, 6))
				snd.SendString(fmt.Sprintf("Combat level: %d",
					other.Skills().CombatLevel()), uid(cacheOptionsGroup, 7))
				snd.SendString(info, uid(cacheOptionsGroup, 83))
				for i, skill := range []int{
					game.SkillAttack, game.SkillStrength,
					game.SkillDefence, game.SkillHitpoints,
					game.SkillRanged, game.SkillPrayer, game.SkillMagic,
				} {
					snd.SendString(itoa(other.Skills().MaxLevel(skill)),
						uid(cacheOptionsGroup, 10+i*3))
				}
				for child := range cacheRuleButtons {
					snd.SendPacket(protocol.EncodeWidgetSetFlags(
						uid(cacheOptionsGroup, child), 2))
				}
				for _, child := range []int{86, 87, 89, 90, 92, 94, 96} {
					snd.SendPacket(protocol.EncodeWidgetSetFlags(
						uid(cacheOptionsGroup, child), 2))
				}
			}
			s.updateMenu(player)
		}
		s.acceptBots(sess, "duelarena:accept")
		return
	}
	for _, player := range sess.players {
		player.SetInterfaceId(optionsGroup)
		snd := senderOf(player)
		if !player.IsPlayerBot() && snd != nil {
			s.mountWithOptions(player, mainModalUID, cacheOptionsGroup, 0,
				protocol.WidgetOpenSubOptions{
					HiddenUIDs: cacheHidden,
					PostScripts: []protocol.WidgetScript{{
						ScriptID: 227,
						Args: []protocol.ScriptArg{
							protocol.ScriptArgInt(uid(cacheOptionsGroup, 1)),
							protocol.ScriptArgString(""),
						},
					}},
				})
			snd.SendSubInterface(uid(cacheOptionsGroup, 0), optionsGroup, 1)
		}
		if snd != nil {
			snd.SendString("Dueling with: "+sess.other(player).GetDisplayName(),
				uid(optionsGroup, uiTitle))
		}
		player.SetStatus(game.PlayerStatusDueling)
		if info != "" {
			player.SendMessage(info)
		}
		s.renderStakes(player, sess)
		s.renderEquipment(player)
		s.renderRules(player, sess.mask)
		s.updateMenu(player)
	}
	s.acceptBots(sess, "duelarena:accept")
}

func (s *state) request(player, target *game.Player) {
	if target == nil || player == target || !s.inZone(player) ||
		!s.inZone(target) || !nearby(player, target) ||
		player.PrivateArea() != nil {
		return
	}
	if s.sessions[player] != nil || s.sessions[target] != nil ||
		player.Busy() || target.Busy() ||
		player.Teleporting() || target.Teleporting() ||
		hitpoints(player) <= 0 || hitpoints(target) <= 0 ||
		inCombat(player) || inCombat(target) {
		player.SendMessage("That player is currently busy.")
		return
	}
	reciprocal := s.requests[target] == player
	if !reciprocal && s.cycle() < s.requestDelay[player] {
		return
	}
	s.requestDelay[player] = s.cycle() + requestDelayTicks
	s.requests[player] = target
	player.Dueling().SetState(game.DuelStateRequestedDuel)
	if reciprocal {
		sess := &LegacySession{
			players:  [2]*game.Player{player, target},
			accepted: map[*game.Player]bool{},
			offers: map[*game.Player]map[int]game.Item{
				player: {}, target: {},
			},
			stage: "options",
		}
		for _, p := range sess.players {
			s.sessions[p] = sess
			delete(s.requests, p)
			if queue := p.MovementQueue(); queue != nil {
				queue.Reset(true)
			}
			resetCombat(p)
			p.Dueling().SetInteract(sess.other(p))
		}
		s.showOptions(sess, "")
		return
	}
	player.SendMessage(fmt.Sprintf("You've sent a duel challenge to %s.",
		target.GetDisplayName()))
	target.SendMessage(fmt.Sprintf(
		"%s challenges you to a duel. Right-click them and choose Challenge to accept.",
		player.GetDisplayName()))
	if !target.IsPlayerBot() {
		return
	}
	event := &DuelRequestEvent{Player: target, Challenger: player}
	s.emitEvent("duelarena:request", event)
	if event.Accept {
		s.request(target, player)
	}
}

func equipmentToRemove(player *game.Player) []int {
	slotSet := map[int]bool{}
	for _, rule := range equipmentRules {
		if hasRule(player, rule) {
			slotSet[rule.EquipmentSlot()] = true
		}
	}
	weapon := player.Equipment().ItemAt(game.WeaponSlot)
	defs := player.ItemDefinitions()
	if hasRule(player, game.DuelRuleNoShield) && weapon.IsValid() &&
		defs != nil && defs.IsDoubleHanded(weapon.ID()) {
		slotSet[game.WeaponSlot] = true
	}
	slots := []int{}
	for slot := range slotSet {
		if player.Equipment().ItemAt(slot).IsValid() {
			slots = append(slots, slot)
		}
	}
	sort.Ints(slots)
	return slots
}

func isFunWeapon(player *game.Player, item game.Item) bool {
	if !item.IsValid() {
		return false
	}
	source, ok := player.ItemDefinitions().(game.ItemBonusSource)
	if !ok || source == nil {
		return false
	}
	bonuses := source.ItemBonuses(item.ID())
	if len(bonuses) < 3 {
		return false
	}
	return bonuses[0] < 0 && bonuses[1] < 0 && bonuses[2] < 0
}

func (s *state) reportBlocked(player *game.Player, text, botText string) {
	if !player.IsPlayerBot() {
		player.SendMessage(text)
		return
	}
	player.ForceChat(botText)
	if sess := s.sessions[player]; sess != nil {
		for _, opponent := range sess.players {
			if opponent.IsPlayerBot() {
				continue
			}
			if snd := senderOf(opponent); snd != nil {
				snd.SendPacket(protocol.EncodeChatMessage(
					protocol.OutgoingChatMessage{
						Kind: protocol.ChatKindPublic, Text: botText,
						From:     player.GetDisplayName(),
						PlayerID: player.GetIndex(),
					}))
			}
		}
	}
}

func (s *state) canStart(sess *LegacySession) bool {
	for _, player := range sess.players {
		other := sess.other(player)
		winnings := []game.Item{}
		for _, slot := range sortedOfferSlots(sess.offers[other]) {
			winnings = append(winnings, sess.offers[other][slot])
		}
		if len(winnings) > 0 || len(sess.offers[player]) > 0 {
			capacity := &ValidateWinningsEvent{
				Player: player, Session: sess, Winnings: winnings,
			}
			s.emitEvent("duelarena:validate-winnings", capacity)
			if !capacity.Handled {
				defs := player.ItemDefinitions()
				required := len(player.Equipment().GetValidItems())
				for _, item := range winnings {
					if defs != nil && defs.IsStackable(item.ID()) {
						required++
					} else {
						required += item.Amount()
					}
				}
				if player.Inventory().GetFreeSlots() < required {
					s.reportBlocked(player,
						fmt.Sprintf("Leave %d inventory slots free for winnings and equipment.", required),
						"I need more inventory space for the winnings.")
					return false
				}
				for _, item := range winnings {
					total := player.Inventory().GetAmount(item.ID()) +
						player.Equipment().GetAmount(item.ID())
					for _, w := range winnings {
						if w.ID() == item.ID() {
							total += w.Amount()
						}
					}
					if total > 2147483647 {
						s.reportBlocked(player,
							"Your winnings would exceed the item stack limit.",
							"I can't hold that stake.")
						return false
					}
				}
			}
		}
		slots := equipmentToRemove(player)
		if player.Inventory().GetFreeSlots() < len(slots) {
			plural := "s"
			if len(slots) == 1 {
				plural = ""
			}
			s.reportBlocked(player,
				fmt.Sprintf("You need %d free inventory slots for the disabled equipment.", len(slots)),
				fmt.Sprintf("I can't accept: I need %d free inventory slot%s to remove my equipment.", len(slots), plural))
			return false
		}
		defs := player.ItemDefinitions()
		for _, slot := range slots {
			item := player.Equipment().ItemAt(slot)
			if defs != nil && defs.IsStackable(item.ID()) &&
				player.Inventory().GetAmount(item.ID())+item.Amount() > 2147483647 {
				s.reportBlocked(player,
					"Your inventory cannot hold the removed equipment stack.",
					"I can't accept: my inventory can't hold the removed equipment stack.")
				return false
			}
		}
		if hasRule(player, game.DuelRuleNoMelee) &&
			hasRule(player, game.DuelRuleNoRanged) &&
			hasRule(player, game.DuelRuleNoMagic) {
			s.reportBlocked(player, "Enable at least one combat style.",
				"I can't accept: enable at least one combat style.")
			return false
		}
		if hasRule(player, game.DuelRuleFunWeapons) {
			weaponSlotRemoved := false
			for _, slot := range slots {
				if slot == game.WeaponSlot {
					weaponSlotRemoved = true
				}
			}
			if weaponSlotRemoved ||
				!isFunWeapon(player, player.Equipment().ItemAt(game.WeaponSlot)) {
				s.reportBlocked(player,
					"Equip a fun weapon and allow the weapon slot, or disable Fun Weapons.",
					"I can't accept: I need a fun weapon and an allowed weapon slot, or disable Fun Weapons.")
				return false
			}
		}
	}
	return true
}

func (s *state) showConfirm(sess *LegacySession) {
	sess.stage = "confirm"
	sess.accepted = map[*game.Player]bool{}
	for _, player := range sess.players {
		player.Dueling().SetState(game.DuelStateConfirmScreen)
		player.SendVarp(3465, 0)
		snd := senderOf(player)
		if snd != nil {
			snd.SendConfiguredInterface("duel-confirm")
		}
		player.SetStatus(game.PlayerStatusDueling)
		other := sess.other(player)
		if snd != nil {
			for _, child := range []int{50, 51} {
				snd.SendPacket(protocol.EncodeWidgetSetFlags(
					uid(confirmGroup, child), 2))
			}
		}
		s.interfaceScript(player, 6177, scriptInts(
			uid(confirmGroup, 0), uid(confirmGroup, 11),
			uid(confirmGroup, 12), uid(confirmGroup, 13),
			uid(confirmGroup, 14), uid(confirmGroup, 31),
			uid(confirmGroup, 51), uid(confirmGroup, 50),
			uid(confirmGroup, 56)),
			map[int]int{286: sess.mask},
			map[int]protocol.ScriptInventorySnapshot{
				94: inventorySnapshot(player.Equipment()),
			})
		if hasRule(player, game.DuelRuleShowInventories) {
			if snd != nil {
				args := []game.ClientScriptArg{}
				for _, item := range other.Equipment().Items() {
					args = append(args, game.ClientScriptInt(item.ID()))
				}
				snd.SendClientScript(6190, args...)
			}
			args := []protocol.ScriptArg{
				protocol.ScriptArgInt(uid(confirmGroup, 13)),
				protocol.ScriptArgInt(opponentInventory),
				protocol.ScriptArgInt(4), protocol.ScriptArgInt(7),
				protocol.ScriptArgInt(0), protocol.ScriptArgInt(-1),
			}
			for i := 0; i < 5; i++ {
				args = append(args, protocol.ScriptArgString(""))
			}
			s.interfaceScript(player, 149, args, nil,
				map[int]protocol.ScriptInventorySnapshot{
					opponentInventory: inventorySnapshot(other.Inventory()),
				})
		}
		s.confirmText(player, other, "")
	}
}

func (s *state) confirmText(player, other *game.Player, status string) {
	sess := s.sessions[player]
	mask := 0
	if sess != nil {
		mask = sess.mask
	}
	preset, hasPreset := s.presets[player]
	if !hasPreset {
		preset = -1
	}
	last, hasLast := s.lastRules[player]
	if !hasLast {
		last = -1
	}
	text := fmt.Sprintf("%s<br>Your stake: %s<br>Opponent stake: %s",
		other.GetDisplayName(), s.stakeText(player), s.stakeText(other))
	if status != "" {
		text += "<br>" + status
	}
	text += "<br>Hitpoints and boosted stats will be restored."
	s.interfaceScript(player, 6193, []protocol.ScriptArg{
		protocol.ScriptArgInt(mask), protocol.ScriptArgInt(preset),
		protocol.ScriptArgInt(last), protocol.ScriptArgString(text),
	}, nil, nil)
}

func (s *state) arenaSpawns() ([2]game.Location, bool) {
	available := []game.Location{}
	for x := 3335; x <= 3346; x++ {
		for y := 3246; y <= 3252; y++ {
			if s.regions != nil &&
				(!s.regions.CanMove(x, y, x-1, y, 0, 1, 1) ||
					!s.regions.CanMove(x-1, y, x, y, 0, 1, 1)) {
				continue
			}
			available = append(available, game.Location{X: x, Y: y, Z: 0})
		}
	}
	if len(available) == 0 {
		return [2]game.Location{}, false
	}
	first := available[s.randInt(len(available))]
	return [2]game.Location{first, {X: first.X - 1, Y: first.Y, Z: 0}}, true
}

func (s *state) start(sess *LegacySession) {
	spawns, ok := s.arenaSpawns()
	if !ok {
		s.showOptions(sess, "No space is currently available in the arena.")
		return
	}
	for _, player := range sess.players {
		for slot, item := range sess.offers[player] {
			player.Inventory().DeleteAtSlot(slot, item.Amount(), false)
		}
		player.Inventory().RefreshItems()
	}
	sess.stage = "fight"
	for i, player := range sess.players {
		s.lastRules[player] = sess.mask
		player.Dueling().SetState(game.DuelStateStartingDuel)
		if snd := senderOf(player); snd != nil {
			snd.SendInterfaceRemoval()
		}
		for _, slot := range equipmentToRemove(player) {
			item := player.Equipment().ItemAt(slot).Clone()
			player.Equipment().SwitchItems(player.Inventory(), &item, false, false)
		}
		resetAttributes(player)
		if hasRule(player, game.DuelRuleNoPotions) {
			dragonfire.ClearProtection(player)
		}
		game.MovePlayerTo(player, spawns[i])
		player.SetStatus(game.PlayerStatusNone)
		if snd := senderOf(player); snd != nil {
			snd.SendPacket(protocol.EncodeHintArrow(
				1, player.Dueling().Interact().GetIndex(), 0, 0, 0))
		}
		s.updateMenu(player)
	}
	ticks := 0
	task := game.NewTask(1, func(int64) bool {
		if s.sessions[sess.players[0]] != sess {
			return true
		}
		for _, player := range sess.players {
			if !arenaBoundary.Inside(player.Location()) {
				s.end(sess, player)
				return true
			}
		}
		if ticks%2 == 0 {
			left := 3 - ticks/2
			for _, player := range sess.players {
				if left > 0 {
					player.ForceChat(fmt.Sprintf("%d..", left))
				} else {
					player.ForceChat("FIGHT!!")
					player.Dueling().SetState(game.DuelStateInDuel)
				}
			}
			if left == 0 {
				return true
			}
		}
		ticks++
		return false
	})
	task.Name = "duel-arena:countdown"
	sess.task = task
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

func (s *state) accept(player *game.Player, sess *LegacySession, botEvent string) {
	if !s.inZone(sess.players[0]) || !s.inZone(sess.players[1]) ||
		!nearby(sess.players[0], sess.players[1]) ||
		hitpoints(sess.players[0]) <= 0 || hitpoints(sess.players[1]) <= 0 ||
		inCombat(sess.players[0]) || inCombat(sess.players[1]) {
		s.end(sess, nil)
		return
	}
	for i, p := range sess.players {
		if snapshotOf(p) != sess.snapshots[i] {
			s.showOptions(sess, "Items changed. Please review the duel again.")
			return
		}
	}
	anyStake := len(sess.offers[sess.players[0]]) > 0 ||
		len(sess.offers[sess.players[1]]) > 0
	if anyStake {
		allowed := true
		for _, p := range sess.players {
			if !s.allowStake(p, sess) {
				allowed = false
			}
		}
		if !allowed {
			return
		}
	}
	if !s.canStart(sess) {
		return
	}
	if sess.accepted[player] {
		s.acceptBots(sess, botEvent)
		return
	}
	sess.accepted[player] = true
	confirm := sess.stage == "confirm"
	if confirm {
		player.Dueling().SetState(game.DuelStateAcceptedConfirmScreen)
		if snd := senderOf(player); snd != nil {
			snd.SendVarbit(14030, 1)
		}
	} else {
		player.Dueling().SetState(game.DuelStateAcceptedDuelScreen)
		if snd := senderOf(player); snd != nil {
			snd.SendVarbit(14027, 1)
		}
	}
	other := sess.other(player)
	if confirm {
		s.confirmText(other, player, "Your opponent has accepted.")
	} else {
		s.renderAccept(player, true)
		other.SendMessage(player.GetDisplayName() + " has accepted.")
	}
	if len(sess.accepted) == 2 {
		if confirm {
			s.start(sess)
		} else {
			s.showConfirm(sess)
		}
	} else {
		s.acceptBots(sess, botEvent)
	}
}

func (s *state) handleInterface(event *plugins.InterfaceActionClickEvent) {
	player := event.Player
	group := event.ButtonID >> 16
	child := event.ButtonID & 0xffff
	if s.staking && ((event.ButtonID == (85<<16) && s.sessions[player] != nil) ||
		(group == optionsGroup && child == uiYourItems)) {
		s.handleStake(event)
		return
	}
	if group != cacheOptionsGroup && group != confirmGroup &&
		(group != optionsGroup || !s.staking) {
		return
	}
	event.Handled = true
	if event.HasOpID && event.OpID != 1 {
		return
	}
	sess := s.sessions[player]
	if sess == nil || sess.stage == "fight" {
		return
	}
	expected := confirmGroup
	if sess.stage == "options" {
		if s.staking {
			expected = optionsGroup
		} else {
			expected = cacheOptionsGroup
		}
	}
	if player.GetInterfaceId() != expected {
		return
	}
	optionsGroupID := cacheOptionsGroup
	if s.staking {
		optionsGroupID = optionsGroup
	}
	if sess.stage == "options" && group != optionsGroupID &&
		group != cacheOptionsGroup {
		return
	}
	if sess.stage == "confirm" && group != confirmGroup {
		return
	}
	declineChild := -1
	acceptChild := -1
	switch group {
	case cacheOptionsGroup:
		declineChild, acceptChild = cacheDeclineChild, cacheAcceptChild
	case confirmGroup:
		declineChild, acceptChild = 50, 51
	}
	if child == declineChild || child == 1 {
		s.end(sess, nil)
		return
	}
	if child == acceptChild {
		s.accept(player, sess, "duelarena:accept-clicked")
		return
	}
	if group != optionsGroupID {
		return
	}
	if s.staking {
		if bit, ok := optionRuleButtons[child]; ok {
			s.setRules(sess, sess.mask^(1<<uint(bit)), true)
		}
		return
	}
	if rule, ok := cacheRuleButtons[child]; ok {
		s.setRules(sess, sess.mask^rule.ConfigID(), true)
		return
	}
	if group != cacheOptionsGroup {
		return
	}
	switch child {
	case 89:
		s.presets[player] = sess.mask
	case 90, 92:
		mask := 0
		if child == 90 {
			mask = s.presets[player]
		} else {
			mask = s.lastRules[player]
		}
		s.setRules(sess, mask, true)
	case 94, 96:
		rules := []game.DuelRule{
			game.DuelRuleNoRanged, game.DuelRuleNoMagic,
			game.DuelRuleNoSpecialAttacks, game.DuelRuleNoPrayer,
			game.DuelRuleNoPotions, game.DuelRuleNoFood,
		}
		for _, rule := range equipmentRules {
			if child == 96 || rule != game.DuelRuleNoWeapon {
				rules = append(rules, rule)
			}
		}
		if child == 94 {
			rules = append(rules, game.DuelRuleLockWeapon)
		}
		mask := 0
		for _, rule := range rules {
			mask |= rule.ConfigID()
		}
		s.setRules(sess, mask, true)
	}
}

func (s *state) legacyChallenge(player, target *game.Player) {
	if sess := s.sessions[player]; sess != nil && sess.stage != "fight" {
		expected := confirmGroup
		if sess.stage == "options" {
			if s.staking {
				expected = optionsGroup
			} else {
				expected = cacheOptionsGroup
			}
		}
		stale := false
		for _, p := range sess.players {
			if !p.IsPlayerBot() &&
				(p.GetInterfaceId() != expected ||
					p.Status() != game.PlayerStatusDueling) {
				stale = true
			}
		}
		if stale {
			s.end(sess, nil)
		}
	}
	if s.sessions[player] != nil {
		return
	}
	if s.inZone(player) && s.inZone(target) && nearby(player, target) {
		s.request(player, target)
	}
}

func (s *state) handleOption(event *plugins.PlayerOptionEvent) {
	if event.Option != forfeitOption {
		return
	}
	sess := s.sessions[event.Player]
	if sess != nil && sess.stage == "fight" &&
		event.Player.Dueling().Interact() == event.Target {
		event.Handled = true
		if !hasRule(event.Player, game.DuelRuleNoForfeit) {
			s.end(sess, event.Player)
		}
	}
}

func (s *state) processPlayer(player *game.Player) {
	s.syncDuelIcon(player)
	if sess := s.sessions[player]; sess != nil {
		expected := confirmGroup
		if sess.stage == "options" {
			if s.staking {
				expected = optionsGroup
			} else {
				expected = cacheOptionsGroup
			}
		}
		var outside *game.Player
		for _, p := range sess.players {
			if sess.stage == "fight" {
				if !arenaBoundary.Inside(p.Location()) {
					outside = p
					break
				}
			} else if !s.inZone(p) {
				outside = p
				break
			}
		}
		if outside != nil {
			if sess.stage == "fight" {
				s.end(sess, outside)
			} else {
				s.end(sess, nil)
			}
		} else if sess.stage != "fight" {
			stale := false
			for _, p := range sess.players {
				if !p.IsPlayerBot() &&
					(p.GetInterfaceId() != expected ||
						p.Status() != game.PlayerStatusDueling) {
					stale = true
				}
			}
			if stale {
				s.end(sess, nil)
			}
		}
	}
	if !s.inZone(player) && s.sessions[player] == nil {
		s.resetState(player)
	}
	s.updateMenu(player)
}

func (s *state) legacyDisconnect(player *game.Player) {
	if sess := s.sessions[player]; sess != nil {
		if sess.stage == "fight" {
			s.end(sess, player)
		} else {
			s.end(sess, nil)
		}
	}
	s.resetState(player)
	delete(s.menuState, player)
}

func (s *state) legacyDeath(event *plugins.PlayerDeathEvent) {
	if s.pendingSafe[event.Player] {
		delete(s.pendingSafe, event.Player)
		event.Handled = true
		return
	}
	sess := s.sessions[event.Player]
	if sess == nil || sess.stage != "fight" {
		return
	}
	event.Handled = true
	s.end(sess, event.Player)
	delete(s.pendingSafe, event.Player)
}
