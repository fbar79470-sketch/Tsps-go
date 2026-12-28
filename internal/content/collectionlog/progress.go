package collectionlog

import (
	"fmt"
	"strconv"
	"time"

	"osrs-go-server/internal/game"
)

// Progress.CollectionLog: what a player has obtained (and how
// many), each category's count and the overview's recent
// items, kept in persisted attributes and shown through the
// varps the cache's collection scripts read.
//
// As captured, obtaining a new log item: on the tick, the
// unsynced count, the chat message, sound 2304 and the
// "Collection Log" notification popup (closed by the server 13
// ticks later, by the notifications plugin); 5 ticks on, the
// total, highscore and tab counts and the recent-items list.
// The message and the popup follow the player's
// option_collection_new_item (varbit 11959: 1 chat, 2 popup).

const (
	varpCount       = 2943
	varpCountMax    = 2944
	varpHighscores  = 4612
	varpUnsynced    = 4848
	varpRecentItem  = 4623
	notifyVarbit    = 11959
	notifyVarp      = 2856
	notifyDefault   = 3
	notifyChat      = 1
	notifyPopup     = 2
	recentSize      = 12
	emptyRecent     = -1
	countsDelay     = 5
	newItemSoundID  = 2304
	runedayVarbit   = 9535
	itemsAttribute  = "clog.items"
	countsAttribute = "clog.counts"
	recentAttribute = "clog.recent"
	notifyAttribute = "collection-log:notifications"
	tabAttribute    = "clog.tab"
	categoryAttr    = "clog.category"
)

var (
	varpTabCount       = []int{4613, 4615, 4617, 4619, 4621}
	varpTabMax         = []int{4614, 4616, 4618, 4620, 4622}
	varpCategoryCounts = []int{2048, 2941, 2942}
	// All Settings rows that toggle one bit of varbit 11959
	// (cache script 6716): row -> bit.
	notifySettings = map[int]int{85: 0, 171: 1}
)

// dayZero is OSRS's day number epoch: days since 27 February
// 2002 (8986 on 2026-10-05, as captured).
var dayZero = time.Date(2002, time.February, 27, 0, 0, 0, 0, time.UTC)

func today() int {
	return int(time.Since(dayZero) / (24 * time.Hour))
}

// sendRuneday sends today's day number when the client
// doesn't have it yet; the overview's Check-obtained counts
// back from it (current_runeday).
func (s *state) sendRuneday(p *game.Player) {
	send := senderOf(p)
	if send == nil {
		return
	}
	if day := today(); send.GetVarbit(runedayVarbit) != day {
		send.SendVarbit(runedayVarbit, day)
	}
}

// attrMap reads an int-keyed count attribute across save
// shapes (map[string]int in memory, map[string]any of float64
// after a JSON reload; keys are the item/category-struct ids
// as strings, as upstream's object keys).
func attrMap(p *game.Player, key string) map[int]int {
	out := map[int]int{}
	switch v := p.GetAttribute(key).(type) {
	case map[string]int:
		for k, n := range v {
			if id, err := strconv.Atoi(k); err == nil {
				out[id] = n
			}
		}
	case map[string]any:
		for k, n := range v {
			if id, err := strconv.Atoi(k); err == nil {
				out[id] = anyInt(n)
			}
		}
	case map[int]int:
		for id, n := range v {
			out[id] = n
		}
	}
	return out
}

func storeAttrMap(p *game.Player, key string, values map[int]int) {
	out := make(map[string]int, len(values))
	for id, n := range values {
		out[strconv.Itoa(id)] = n
	}
	p.SetAttribute(key, out)
}

func (s *state) items(p *game.Player) map[int]int {
	return attrMap(p, itemsAttribute)
}

func (s *state) counts(p *game.Player) map[int]int {
	return attrMap(p, countsAttribute)
}

// recent reads the overview's latest items ([item, day]
// pairs, newest first) across save shapes ([][2]int in
// memory, []any of []any after a JSON reload).
func (s *state) recent(p *game.Player) [][2]int {
	var out [][2]int
	switch v := p.GetAttribute(recentAttribute).(type) {
	case [][2]int:
		out = append(out, v...)
	case []any:
		for _, entry := range v {
			if pair, ok := entry.([]any); ok && len(pair) >= 2 {
				out = append(out, [2]int{anyInt(pair[0]), anyInt(pair[1])})
			}
		}
	}
	return out
}

func (s *state) obtained(p *game.Player, itemID int) int {
	return s.items(p)[itemID]
}

// uniqueCount counts filled slots: everywhere, or in one tab
// (whose counted items exclude earlier tabs').
func (s *state) uniqueCount(p *game.Player, inTab *tab) int {
	d := s.load()
	n := 0
	for id, amount := range s.items(p) {
		if amount <= 0 {
			continue
		}
		if inTab != nil {
			if inTab.items[id] {
				n++
			}
		} else if d.isLogged(id) {
			n++
		}
	}
	return n
}

// categoryCounts is a category's count: a plugin that keeps
// one answers "collection-log:category-count", otherwise the
// log's own tally. Up to three mode counters (cache script
// 2735); the extras clear when unanswered.
func (s *state) categoryCounts(p *game.Player, c *category) [3]int {
	request := map[string]any{
		"player": p, "category": c.name, "struct": c.structID,
		"count": nil,
	}
	s.emit("collection-log:category-count", request)
	out := [3]int{}
	if count, ok := request["count"].(int); ok {
		out[0] = count
	} else if request["count"] != nil {
		out[0] = anyInt(request["count"])
	} else {
		out[0] = s.counts(p)[c.structID]
	}
	switch extra := request["extraCounts"].(type) {
	case []int:
		for i := 0; i < 2 && i < len(extra); i++ {
			out[i+1] = extra[i]
		}
	case []any:
		for i := 0; i < 2 && i < len(extra); i++ {
			out[i+1] = anyInt(extra[i])
		}
	case [2]int:
		out[1], out[2] = extra[0], extra[1]
	}
	return out
}

func (s *state) sendCategoryCounts(p *game.Player, c *category) {
	values := s.categoryCounts(p, c)
	for i, varp := range varpCategoryCounts {
		p.SendVarp(varp, values[i])
	}
}

func (s *state) addCategoryCount(p *game.Player, c *category, amount int) {
	all := s.counts(p)
	all[c.structID] += amount
	storeAttrMap(p, countsAttribute, all)
}

func (s *state) setCategoryCount(p *game.Player, c *category, value int) {
	all := s.counts(p)
	all[c.structID] = value
	storeAttrMap(p, countsAttribute, all)
}

// sendCounts is Progress.sendCounts; onlySet (login) skips
// zero counts but always sends the maximums.
func (s *state) sendCounts(p *game.Player, onlySet bool) {
	d := s.load()
	send := func(varp, value int) {
		if !onlySet || value != 0 {
			p.SendVarp(varp, value)
		}
	}
	total := s.uniqueCount(p, nil)
	send(varpCount, total)
	p.SendVarp(varpCountMax, d.itemTotal)
	send(varpHighscores, total)
	for i, t := range d.tabs {
		if i >= len(varpTabCount) {
			break
		}
		send(varpTabCount[i], s.uniqueCount(p, t))
		p.SendVarp(varpTabMax[i], len(t.items))
	}
}

// sendRecent is the overview's latest items; an empty slot is
// -1 (script 7809 skips it; 0 would be Dwarf remains).
func (s *state) sendRecent(p *game.Player) {
	list := s.recent(p)
	for i := 0; i < recentSize; i++ {
		item, day := emptyRecent, 0
		if i < len(list) {
			item, day = list[i][0], list[i][1]
		}
		p.SendVarp(varpRecentItem+i*2, item)
		p.SendVarp(varpRecentItem+i*2+1, day)
	}
}

// restore is the login send, as captured.
func (s *state) restore(p *game.Player) {
	s.sendCounts(p, true)
	s.sendRecent(p)
	if unsynced := s.uniqueCount(p, nil); unsynced != 0 {
		p.SendVarp(varpUnsynced, unsynced)
	}
	if send := senderOf(p); send != nil {
		send.SendVarbit(notifyVarbit, s.notifySetting(p))
	}
}

func (s *state) notifySetting(p *game.Player) int {
	stored, ok := 0, false
	switch v := p.GetAttribute(notifyAttribute).(type) {
	case int:
		stored, ok = v, true
	case float64:
		stored, ok = int(v), true
	}
	if ok && stored >= 0 && stored <= 7 {
		return stored
	}
	return notifyDefault
}

func (s *state) setNotifySetting(p *game.Player, value int) int {
	setting := value
	if setting < 0 {
		setting = 0
	}
	if setting > 7 {
		setting = 7
	}
	p.SetAttribute(notifyAttribute, setting)
	if send := senderOf(p); send != nil {
		send.SendVarbit(notifyVarbit, setting)
	}
	return setting
}

// notifyVarpBits is the notify varbit's window in its shared
// varp, read from the cache.
func (s *state) notifyVarpBits() (startBit, mask int, ok bool) {
	if s.notifyBits[1] != 0 {
		return s.notifyBits[0], s.notifyBits[1], true
	}
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs == nil {
		return 0, 0, false
	}
	vb := defs.GetVarbit(notifyVarbit)
	if vb == nil || !vb.Defined() {
		return 0, 0, false
	}
	return vb.StartBit, (1 << (vb.EndBit - vb.StartBit + 1)) - 1, true
}

func (s *state) cycle() int64 {
	if s.cycleFunc != nil {
		return s.cycleFunc()
	}
	if s.api != nil && s.api.Core() != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

// rememberTransmission/takeTransmission are SettingVarpTransmit:
// one click on an All Settings row changes the varbit locally
// and transmits the whole shared varp, then sends the row
// click. Remember the transmission so the click handler does
// not toggle the same change a second time; the client's
// transmitted value is authoritative. An entry is only
// consumed within one tick.
func (s *state) rememberTransmission(p *game.Player, varpID, value int) {
	if p == nil {
		return
	}
	s.transmitMu.Lock()
	if s.transmissions == nil {
		s.transmissions = map[*game.Player]transmission{}
	}
	s.transmissions[p] = transmission{varpID: varpID, value: value, tick: s.cycle()}
	s.transmitMu.Unlock()
}

func (s *state) takeTransmission(p *game.Player, varpID int) (int, bool) {
	s.transmitMu.Lock()
	defer s.transmitMu.Unlock()
	entry, ok := s.transmissions[p]
	if !ok || entry.varpID != varpID {
		return 0, false
	}
	delete(s.transmissions, p)
	if s.cycle()-entry.tick > 1 {
		return 0, false
	}
	return entry.value, true
}

// handleSettingClicked answers "settings:setting-clicked"
// for rows 85 (chat) and 171 (popup), each owning one bit of
// the shared varbit.
func (s *state) handleSettingClicked(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	bit, isNotify := notifySettings[anyInt(m["settingId"])]
	p, _ := m["player"].(*game.Player)
	if !isNotify || p == nil {
		return
	}
	// The same click already changed the varbit locally and
	// transmitted the whole shared varp. That value is
	// authoritative; toggling it again here would cancel the
	// player's choice.
	if _, transmitted := s.takeTransmission(p, notifyVarp); transmitted {
		m["handled"] = true
		return
	}
	s.setNotifySetting(p, s.notifySetting(p)^(1<<bit))
	m["handled"] = true
}

// handleVarpTransmit answers "player:varp-transmit": the
// client transmits the whole shared varp; keep the whole
// value and the notification bits.
func (s *state) handleVarpTransmit(payload any) {
	m, ok := payload.(map[string]any)
	if !ok || anyInt(m["varpId"]) != notifyVarp {
		return
	}
	p, _ := m["player"].(*game.Player)
	if p == nil {
		return
	}
	value := anyInt(m["value"])
	s.rememberTransmission(p, notifyVarp, value)
	if startBit, mask, ok := s.notifyVarpBits(); ok {
		p.SetAttribute(notifyAttribute, (value>>startBit)&mask)
	}
	p.SendVarp(notifyVarp, value)
	m["handled"] = true
}

// later runs action after ticks, not keyed to the player (a
// click must not cancel it). With no task manager installed
// (tests, NoCache) it runs at once.
func (s *state) later(ticks int, action func()) {
	if s.laterFunc != nil {
		s.laterFunc(ticks, action)
		return
	}
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			tm.Schedule(game.NewTask(ticks, func(int64) bool {
				action()
				return true
			}))
			return
		}
	}
	action()
}

func (s *state) announce(p *game.Player, itemID int) {
	setting := s.notifySetting(p)
	name := s.itemName(itemID)
	if name == "" {
		name = "item"
	}
	if setting&notifyChat != 0 {
		p.SendMessage(fmt.Sprintf(
			"New item added to your collection log: <col=ff0000>%s</col>", name))
	}
	if setting&notifyPopup == 0 {
		return
	}
	game.SendSound(p, game.NewSound(newItemSoundID, 1, 0, 0))
	// The popup queues behind any other
	// (plugins/interface/Notifications.plugin.js).
	s.emit("notification:show", map[string]any{
		"player": p, "title": "Collection Log",
		"text":   fmt.Sprintf("New item:<br><br><col=ffffff>%s</col>", name),
		"colour": -1,
	})
}

// obtain records amount of an item. ensure only makes sure it
// is logged (pets re-synced on login); silent skips the
// message and popup. True when the item was new to the log.
func (s *state) obtain(p *game.Player, itemID, amount int, ensure, silent bool) bool {
	if p == nil || !s.load().isLogged(itemID) || amount <= 0 {
		return false
	}
	all := s.items(p)
	before := all[itemID]
	if ensure && before > 0 {
		return false
	}
	if ensure {
		if before < 1 {
			all[itemID] = 1
		}
	} else {
		all[itemID] = before + amount
	}
	storeAttrMap(p, itemsAttribute, all)
	if before > 0 {
		return false
	}
	// Any slot filled, silent and ensured ones too (a
	// league's "Fill 15 slots...").
	s.emit("collection-log:slot-filled", map[string]any{
		"player": p, "itemId": itemID,
	})
	p.SendVarp(varpUnsynced, s.uniqueCount(p, nil))
	if !silent {
		s.announce(p, itemID)
	}
	// A newly earned item the player is told about (a clan
	// broadcast).
	if !silent && !ensure {
		s.emit("collection-log:new-item", map[string]any{
			"player": p, "itemId": itemID,
		})
	}
	list := append([][2]int{{itemID, today()}}, s.recent(p)...)
	if len(list) > recentSize {
		list = list[:recentSize]
	}
	p.SetAttribute(recentAttribute, list)
	s.emit("persistence:save", map[string]any{
		"player": p, "reason": "collection-log-unlock",
	})
	s.later(countsDelay, func() {
		if !p.IsRegistered() {
			return
		}
		s.sendCounts(p, false)
		s.sendRecent(p)
	})
	return true
}

func (s *state) reset(p *game.Player) {
	storeAttrMap(p, itemsAttribute, map[int]int{})
	storeAttrMap(p, countsAttribute, map[int]int{})
	p.SetAttribute(recentAttribute, [][2]int{})
	p.SendVarp(varpUnsynced, 0)
	s.sendCounts(p, false)
	s.sendRecent(p)
}
