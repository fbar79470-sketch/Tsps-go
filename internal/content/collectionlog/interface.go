package collectionlog

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Interface.CollectionLog: the collection log (621) and its
// overview (908), as captured. Both open in the floater; every
// category shows through varp 2048 (its count), varbit 6906,
// the collection_transmit inventory (the obtained items packed
// into slots 0..n, in category order) and collection_draw
// (7797); typing in the search sends one
// collection_delayed_transmit (4100) per obtained item.
//
// Upstream sends the transmit inventory on the same packet as
// the draw script, which reads each item's count as it draws.
// Go has no combined packet: the inventory is queued
// immediately before the script in the same tick flush, so
// the client applies it before the script runs.

const (
	groupCollection    = 621
	groupOverview      = 908
	floaterUID         = (161 << 16) | 18
	overlayType        = 1
	lastTabVarbit      = 6905
	lastCategoryVarbit = 6906
	scriptDraw         = 7797
	scriptSearchItem   = 4100
	scriptRestoreInput = 2158
	flagsOp1           = 1 << 1
	childClose         = 1
	childBurger        = 73
	// Both burger menus list "View Log" (slot 10) then
	// "Overview" (slot 12); slot 11 is only its row.
	burgerViewLog            = 10
	burgerOverview           = 12
	keysFirst                = 42
	keysLast                 = 70
	searchButton             = 75
	searchToggle             = 76
	searchResults            = 84
	combatAchievementsButton = 21
	overviewBurger           = 7
	overviewClose            = 9
	collectionTransmit       = 620
	overviewLatest           = 21
	overviewSections         = 22
)

// tabComponents: per tab (cache tab index), its tab button
// and the components collection_draw is given.
type tabComponents struct {
	button, container, background, text, scrollbar int
}

var tabComponentRows = []tabComponents{
	{button: 4, container: 10, background: 11, text: 12, scrollbar: 13},
	{button: 5, container: 14, background: 15, text: 16, scrollbar: 23},
	{button: 6, container: 24, background: 32, text: 33, scrollbar: 25},
	{button: 7, container: 26, background: 27, text: 36, scrollbar: 28},
	{button: 8, container: 29, background: 34, text: 35, scrollbar: 30},
}

func uid(group, child int) int { return (group << 16) | child }

func (s *state) currentTab(p *game.Player) *tab {
	d := s.load()
	if len(d.tabs) == 0 {
		return nil
	}
	index := anyInt(p.GetAttribute(tabAttribute))
	if index < 0 || index >= len(d.tabs) {
		index = 0
	}
	return d.tabs[index]
}

func (s *state) currentCategory(p *game.Player, t *tab) *category {
	if t == nil || len(t.categories) == 0 {
		return nil
	}
	if c := s.load().categoryByKey(t, anyInt(p.GetAttribute(categoryAttr))); c != nil {
		return c
	}
	return t.categories[0]
}

// categorySlots is the category's obtained items, packed from
// slot 0 in category order (as captured), at the transmit
// inventory's full capacity.
func (s *state) categorySlots(p *game.Player, c *category) []protocol.ItemSlot {
	items := s.items(p)
	var owned []int
	for _, id := range c.items {
		if items[id] > 0 {
			owned = append(owned, id)
		}
	}
	capacity := s.load().maxCategorySize
	slots := make([]protocol.ItemSlot, capacity)
	for slot := range slots {
		slots[slot] = protocol.ItemSlot{Slot: slot, ItemID: -1}
		if slot < len(owned) {
			slots[slot].ItemID = owned[slot]
			slots[slot].Quantity = items[owned[slot]]
		}
	}
	return slots
}

// draw runs collection_draw, with the category's items sent
// first: the script reads each item's count as it draws (and
// bakes it into "Check"), so they must already be there.
func (s *state) draw(p *game.Player, t *tab, c *category) {
	send := senderOf(p)
	if send == nil || t.index < 0 || t.index >= len(tabComponentRows) {
		return
	}
	parts := tabComponentRows[t.index]
	send.SendInventory(collectionTransmit, s.load().maxCategorySize,
		s.categorySlots(p, c))
	send.SendClientScript(scriptDraw,
		game.ClientScriptInt(t.index),
		game.ClientScriptInt(uid(groupCollection, parts.container)),
		game.ClientScriptInt(uid(groupCollection, parts.background)),
		game.ClientScriptInt(uid(groupCollection, parts.text)),
		game.ClientScriptInt(uid(groupCollection, parts.scrollbar)),
		game.ClientScriptInt(t.structID),
		game.ClientScriptInt(c.key),
	)
}

func (s *state) sendTabFlags(p *game.Player, t *tab) {
	if send := senderOf(p); send != nil && t.index >= 0 && t.index < len(tabComponentRows) {
		send.SendInterfaceFlagsRange(
			uid(groupCollection, tabComponentRows[t.index].background),
			0, t.maxKey, flagsOp1)
	}
}

func (s *state) showCategory(p *game.Player, t *tab, c *category) {
	send := senderOf(p)
	if send == nil {
		return
	}
	s.sendCategoryCounts(p, c)
	send.SendVarbit(lastCategoryVarbit, c.key)
	p.SetAttribute(categoryAttr, c.key)
	s.draw(p, t, c)
}

// open opens the log, at the category of that name when one
// is given (a Combat Achievements boss page's link).
func (s *state) open(p *game.Player, categoryName string) {
	d := s.load()
	if categoryName != "" {
		for _, t := range d.tabs {
			for _, c := range t.categories {
				if c.name == categoryName {
					p.SetAttribute(tabAttribute, c.tab.index)
					p.SetAttribute(categoryAttr, c.key)
				}
			}
		}
	}
	send := senderOf(p)
	t := s.currentTab(p)
	c := s.currentCategory(p, t)
	if send == nil || t == nil || c == nil {
		return
	}
	// The floater is an overlay: replacing the main modal
	// must be explicit.
	send.SendInterfaceRemoval()
	send.SendVarbit(lastTabVarbit, t.index)
	s.sendCategoryCounts(p, c)
	send.SendVarbit(lastCategoryVarbit, c.key)
	send.SendSubInterface(floaterUID, groupCollection, overlayType)
	send.SendInterfaceFlagsRange(uid(groupCollection, childBurger),
		burgerViewLog, burgerOverview, flagsOp1)
	s.sendSearchFlags(p)
	s.sendTabFlags(p, t)
	s.draw(p, t, c)
}

// sendSearchFlags enables the A-Z, space, backspace and tab
// keys and both search buttons.
func (s *state) sendSearchFlags(p *game.Player) {
	send := senderOf(p)
	if send == nil {
		return
	}
	for key := keysFirst; key <= keysLast; key++ {
		send.SendInterfaceFlagsRange(uid(groupCollection, key), -1, -1, flagsOp1)
	}
	send.SendInterfaceFlagsRange(uid(groupCollection, searchToggle), -1, -1, flagsOp1)
	send.SendInterfaceFlagsRange(uid(groupCollection, searchButton), -1, -1, flagsOp1)
}

// selectSearchResult shows the category a search result
// points to (slot = its global category number), switching to
// its tab first when it is on another one.
func (s *state) selectSearchResult(p *game.Player, global int) {
	c := s.load().categoryByGlobal(global)
	if c == nil {
		return
	}
	t := c.tab
	current := s.currentTab(p)
	tabChanged := current == nil || t.index != current.index
	send := senderOf(p)
	if send == nil {
		return
	}
	p.SetAttribute(tabAttribute, t.index)
	p.SetAttribute(categoryAttr, c.key)
	s.sendCategoryCounts(p, c)
	send.SendVarbit(lastCategoryVarbit, c.key)
	if tabChanged {
		send.SendVarbit(lastTabVarbit, t.index)
	}
	s.sendSearchFlags(p)
	if tabChanged {
		s.sendTabFlags(p, t)
	}
	s.draw(p, t, c)
}

func (s *state) closeGroup(p *game.Player, group int) {
	send := senderOf(p)
	if send == nil {
		return
	}
	send.CloseInterface(group)
	send.SendClientScript(scriptRestoreInput)
}

func (s *state) selectTab(p *game.Player, index int) {
	d := s.load()
	if index < 0 || index >= len(d.tabs) {
		return
	}
	t := d.tabs[index]
	if len(t.categories) == 0 {
		return
	}
	c := t.categories[0]
	p.SetAttribute(tabAttribute, t.index)
	send := senderOf(p)
	if send == nil {
		return
	}
	s.sendCategoryCounts(p, c)
	send.SendVarbit(lastCategoryVarbit, c.key)
	send.SendVarbit(lastTabVarbit, t.index)
	p.SetAttribute(categoryAttr, c.key)
	s.sendTabFlags(p, t)
	s.draw(p, t, c)
}

// sendSearch is typing in the search: every obtained item,
// per category it is in, by global category order.
func (s *state) sendSearch(p *game.Player) {
	send := senderOf(p)
	if send == nil {
		return
	}
	d := s.load()
	items := s.items(p)
	send.SendInterfaceFlagsRange(uid(groupCollection, searchResults),
		0, d.categoryTotal, flagsOp1)
	for _, t := range d.tabs {
		for _, c := range t.categories {
			for _, itemID := range c.items {
				if items[itemID] > 0 {
					send.SendClientScript(scriptSearchItem,
						game.ClientScriptInt(itemID),
						game.ClientScriptInt(items[itemID]),
						game.ClientScriptInt(globalIndex(c)),
						game.ClientScriptInt(c.structID),
					)
				}
			}
		}
	}
}

func (s *state) openOverview(p *game.Player) {
	s.sendRuneday(p)
	s.closeGroup(p, groupCollection)
	send := senderOf(p)
	if send == nil {
		return
	}
	send.SendSubInterface(floaterUID, groupOverview, overlayType)
	send.SendInterfaceFlagsRange(uid(groupOverview, overviewBurger),
		burgerViewLog, burgerOverview, flagsOp1)
	send.SendInterfaceFlagsRange(uid(groupOverview, overviewSections), 0, 4, flagsOp1)
	send.SendInterfaceFlagsRange(uid(groupOverview, overviewLatest), 0, 0, flagsOp1)
}

// click is the interface click handler for both groups;
// false leaves the click unhandled.
func (s *state) click(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	group := event.ButtonID >> 16
	child := event.ButtonID & 0xffff
	if event.HasGroupID {
		group = event.GroupID
	}
	if event.HasChildID {
		child = event.ChildID
	}
	slot := event.Action
	if event.HasSlot {
		slot = event.Slot
	}
	p := event.Player
	d := s.load()
	if group == groupOverview {
		switch {
		case child == overviewSections && slot >= 0 && slot < len(d.tabs):
			p.SetAttribute(tabAttribute, slot)
			if send := senderOf(p); send != nil {
				send.SendVarbit(lastTabVarbit, slot)
			}
			s.closeGroup(p, groupOverview)
			s.open(p, "")
		case child == overviewBurger && slot == burgerViewLog:
			s.closeGroup(p, groupOverview)
			s.open(p, "")
		case child == overviewClose:
			s.closeGroup(p, groupOverview)
		default:
			return false
		}
		return true
	}
	if group != groupCollection {
		return false
	}
	tabIndex := -1
	for i, parts := range tabComponentRows {
		if parts.button == child {
			tabIndex = i
			break
		}
	}
	switch {
	case tabIndex >= 0:
		s.selectTab(p, tabIndex)
	case child == childClose:
		s.closeGroup(p, groupCollection)
	case child == childBurger && slot == burgerOverview:
		s.openOverview(p)
	case child >= keysFirst && child <= keysLast:
		s.sendSearch(p)
	case child == searchResults:
		s.selectSearchResult(p, slot)
	case child == combatAchievementsButton:
		// A boss category's "Combat Achievements" button
		// (op1 in the cache) opens its boss page there.
		c := s.currentCategory(p, s.currentTab(p))
		if c == nil {
			return false
		}
		s.closeGroup(p, groupCollection)
		s.emit("combat-achievements:open", map[string]any{
			"player": p, "collectionLogCategory": c.name,
		})
	default:
		t := s.currentTab(p)
		if t == nil || t.index < 0 || t.index >= len(tabComponentRows) ||
			child != tabComponentRows[t.index].background {
			return false
		}
		c := d.categoryByKey(t, slot)
		if c == nil {
			return false
		}
		s.showCategory(p, t, c)
	}
	return true
}

// onClose answers "collection-log:close".
func (s *state) onClose(payload any) {
	p := payloadPlayer(payload)
	send := senderOf(p)
	if p == nil || send == nil {
		return
	}
	for _, group := range []int{groupCollection, groupOverview} {
		if send.IsSubInterfaceOpen(group) {
			s.closeGroup(p, group)
		}
	}
}

// onOpen answers "collection-log:open".
func (s *state) onOpen(payload any) {
	p := payloadPlayer(payload)
	if p == nil {
		return
	}
	s.open(p, payloadString(payload, "category", "Category"))
}
