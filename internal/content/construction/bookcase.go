package construction

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Slice C1 — Bookcase.Construction.js (86 lines): the study
// bookcases. Search opens poh_bookcase, which lists the books
// in enum 5210 and shows book i as found when bit i of varps
// 805, 261-266, 1037 is set. A click takes a copy. A book
// counts as found once the player has carried or banked it
// when they search a bookcase.

const bookcaseFoundAttribute = "construction:books-found"
const bookcaseEnum = 5210
const bookcaseBooksComponent = 5

// bookcaseFoundVarps are the varps the bookcase's script
// reads the found books from, in its order
// (Bookcase.Construction.js:17).
var bookcaseFoundVarps = []string{
	"macro_bee_pos_1", "if1", "if2", "if3", "if4", "if5", "if6", "pattern_varp",
}

// bookcaseBooks caches the enum's slot -> item id list.
var bookcaseBooks struct {
	sync.Mutex
	loaded bool
	books  [][2]int // [slot, itemID], sorted by slot
}

// bookList returns the bookcase's books from the cache
// (Bookcase.Construction.js:24-27).
func (s *shared) bookList() [][2]int {
	bookcaseBooks.Lock()
	defer bookcaseBooks.Unlock()
	if bookcaseBooks.loaded {
		return bookcaseBooks.books
	}
	bookcaseBooks.loaded = true
	defs := s.defs()
	if defs == nil {
		return nil
	}
	values, err := defs.GetEnumValues(bookcaseEnum)
	if err != nil {
		return nil
	}
	keys := make([]int, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		if v, ok := values[k].(int32); ok {
			bookcaseBooks.books = append(bookcaseBooks.books, [2]int{k, int(v)})
		} else if v, ok := values[k].(int); ok {
			bookcaseBooks.books = append(bookcaseBooks.books, [2]int{k, v})
		}
	}
	return bookcaseBooks.books
}

// foundBooks returns the player's found-book slots
// (Bookcase.Construction.js:29-31).
func foundBooks(p *game.Player) map[int]bool {
	out := map[int]bool{}
	raw, _ := p.GetAttribute(bookcaseFoundAttribute).([]any)
	for _, v := range raw {
		out[numInt(v)] = true
	}
	return out
}

// recordFound marks the books the player carries or banks as
// found (Bookcase.Construction.js:39-44).
func (s *shared) recordFound(p *game.Player) map[int]bool {
	found := foundBooks(p)
	for _, book := range s.bookList() {
		slot, itemID := book[0], book[1]
		if found[slot] {
			continue
		}
		if p.Inventory().Contains(itemID) || s.inBank(p, itemID) {
			found[slot] = true
		}
	}
	slots := make([]any, 0, len(found))
	for slot := range found {
		slots = append(slots, slot)
	}
	p.SetAttribute(bookcaseFoundAttribute, slots)
	return found
}

// inBank reports whether any of the player's banks holds the
// item.
func (s *shared) inBank(p *game.Player, itemID int) bool {
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

// sendFound sends the found-book varps
// (Bookcase.Construction.js:46-52).
func (s *shared) sendFound(p *game.Player, found map[int]bool) {
	for i, name := range bookcaseFoundVarps {
		value := 0
		for bit := 0; bit < 32; bit++ {
			if found[i*32+bit] {
				value |= 1 << bit
			}
		}
		sendVarp(p, s.varpID(name), value)
	}
}

// searchBookcase searches a bookcase
// (Bookcase.Construction.js:54-61). Only furniture whose
// buildable key ends in _BOOKCASE counts.
func (s *shared) searchBookcase(ev *plugins.ObjectInteractionEvent) bool {
	if ev == nil || ev.Player == nil || !s.tablesOK() {
		return false
	}
	_, _, _, b, _ := s.findFurniture(ev.Player, ev.ObjectID)
	if b == nil || !strings.HasSuffix(b.Key, "_BOOKCASE") {
		return false
	}
	p := ev.Player
	s.sendFound(p, s.recordFound(p))
	p.SendInterface(s.ifaceID("poh_bookcase"))
	return true
}

// bookcaseInterfaceClick takes a book from the interface
// (Bookcase.Construction.js:63-78).
func (s *shared) bookcaseInterfaceClick(ev *plugins.InterfaceActionClickEvent) {
	iface := s.ifaceID("poh_bookcase")
	if ev == nil || ev.Player == nil || !ev.HasGroupID || ev.GroupID != iface || !ev.HasChildID || ev.ChildID != bookcaseBooksComponent {
		return
	}
	ev.Handled = true
	p := ev.Player
	if houseFor(p) == nil {
		return
	}
	var book [2]int
	found := false
	slot := ev.Slot
	if !ev.HasSlot {
		slot = ev.Action
	}
	for _, b := range s.bookList() {
		if b[0] == slot {
			book, found = b, true
			break
		}
	}
	if !found {
		return
	}
	slot, itemID := book[0], book[1]
	op := ev.OpID
	if !ev.HasOpID {
		op = ev.Action
	}
	if op == 0 {
		op = 1
	}
	if op > 1 {
		// TS sends the book's examine text; Go has no
		// examine seam here, so the fallback line is used.
		p.SendMessage("It's a book.")
		return
	}
	if !foundBooks(p)[slot] {
		p.SendMessage("You have not found that book yet.")
		return
	}
	if p.Inventory().Contains(itemID) {
		p.SendMessage("You're already carrying a copy of that book.")
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	p.Inventory().Adds(itemID, 1)
	p.Inventory().RefreshItems()
	p.PerformAnimation(s.seqID("poh_larder_examine"), 0)
	p.SendMessage(fmt.Sprintf("You take: <col=ef1020>%s</col>", s.itemName(itemID)))
}

// registerBookcase wires the bookcases
// (Bookcase.Construction.js attachBookcase:80-84).
func (s *shared) registerBookcase(api *plugins.Api) {
	api.PersistAttribute(bookcaseFoundAttribute, []any{})
	api.OnObjectInteractionNamed("Bookcase", map[string]plugins.ObjectInteractionHandler{
		"Search": func(ev *plugins.ObjectInteractionEvent) bool { return s.searchBookcase(ev) },
	})
	api.OnInterfaceActionClick(func(ev *plugins.InterfaceActionClickEvent) {
		s.bookcaseInterfaceClick(ev)
	})
}
