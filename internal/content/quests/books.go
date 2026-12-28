package quests

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The book reader (QuestRuntime.js book half; phase 78
// seam S4): the cache's two-page book (392) and the
// indexed book (680, the contents-page book). Opening a
// 392 book sets busy and plays the reading animation;
// closing clears both. onClose runs once when the reader
// closes the book (X, close button, or the interface
// being removed), so quests can advance only after it
// has been read. Shield of Arrav and The Ides of Milk
// are the F2P consumers; their page data arrives with
// their batches, not here.

const (
	bookGroup    = 392
	bookClose    = (bookGroup << 16) | 7
	bookPrevious = (bookGroup << 16) | 75
	bookNext     = (bookGroup << 16) | 77
	// bookPageVarp is pagepos: the left page of the open
	// spread, 0, 2, 4 ...
	bookPageVarp = 334
	// human_readbook_turnright/left with
	// readbook_spotanim_turnright/left at height 92.
	bookTurnRightAnimation = 3140
	bookTurnRightGraphic   = 548
	bookTurnLeftAnimation  = 3141
	bookTurnLeftGraphic    = 549
	bookTurnGraphicHeight  = 92
	// bookReadAnimation is human_readbook: the reader
	// holds the book open while it is up.
	bookReadAnimation = 1350
	// busyVarbit is set while the book is open, cleared
	// when it closes.
	busyVarbit = 12393

	indexedBookGroup = 680
	indexedBookLines = 15
)

var readingAnimations = map[int]bool{
	bookReadAnimation: true, bookTurnRightAnimation: true, bookTurnLeftAnimation: true,
}

// Indexed book children (INDEXED_BOOK).
const (
	indexedTitle     = 6
	indexedLeftNum   = 10
	indexedRightNum  = 11
	indexedIndexJump = 9
	indexedPrevious  = 108
	indexedNext      = 110
	indexedLeftModel = 13
	indexedLeftText  = 45
	indexedLeftIndex = 77
	indexedRightMod  = 29
	indexedRightText = 61
	indexedRightIdx  = 93
)

func indexedUID(child int) int { return (indexedBookGroup << 16) | child }

func indexedBookButtons() []int {
	buttons := []int{indexedUID(indexedPrevious), indexedUID(indexedNext), indexedUID(indexedIndexJump)}
	for line := 0; line < indexedBookLines; line++ {
		buttons = append(buttons, indexedUID(indexedLeftIndex+line))
	}
	for line := 0; line < indexedBookLines; line++ {
		buttons = append(buttons, indexedUID(indexedRightIdx+line))
	}
	return buttons
}

// BookPicture is an item picture on a book line.
type BookPicture struct {
	Item int
	Zoom int
}

// BookLine is one spread line: its text, or a picture,
// or (indexed books) a contents entry naming the index
// key spreadOf resolves.
type BookLine struct {
	Text    string
	Picture *BookPicture
	Index   string
}

// BookPage is one 392 spread: text components (44-58
// left, 60-74 right) mapped to their lines, and picture
// components (12-26 left, 28-42 right) to their
// pictures. Build with bookPagesFromSpreads, or directly
// from transcribed page data.
type BookPage struct {
	Lines    map[int]string
	Pictures map[int]BookPicture
}

// BookSpread is a [left, right] pair of up to 15 lines a
// side.
type BookSpread [2][]BookLine

// bookPagesFromSpreads converts spreads to 392 pages.
func bookPagesFromSpreads(spreads []BookSpread) []BookPage {
	pages := make([]BookPage, 0, len(spreads))
	for _, sides := range spreads {
		page := BookPage{Lines: map[int]string{}, Pictures: map[int]BookPicture{}}
		for side, lines := range sides {
			for index, line := range lines {
				if line.Picture != nil {
					model := 12 + index
					if side == 1 {
						model = 28 + index
					}
					page.Pictures[model] = *line.Picture
				} else {
					text := 44 + index
					if side == 1 {
						text = 60 + index
					}
					page.Lines[text] = line.Text
				}
			}
		}
		pages = append(pages, page)
	}
	return pages
}

// openBookState is one player's open book.
type openBookState struct {
	indexed  bool
	title    string
	pages    []BookPage
	spreads  []BookSpread
	spreadOf func(index string) int
	page     int
	onClose  func()
}

// bookSender is the session surface books send through.
type bookSender interface {
	questSender
	SendInterfaceDisplayState(uid int, hide bool)
}

func bookSenderOf(p *game.Player) bookSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(bookSender)
	return sender
}

// registerBooks wires the book buttons and the
// interface:closed close (registerQuestWidgets' book
// half). Called from registerWidgets, first, as upstream.
func (rt *runtime) registerBooks(api *plugins.Api) {
	api.OnInterfaceActionButton([]int{bookClose, bookPrevious, bookNext}, rt.turnBookPage)
	api.OnInterfaceActionButton(indexedBookButtons(), rt.turnIndexedBookPage)
	api.OnCustomEvent(game.InterfaceClosedEventName, func(payload any) {
		event, ok := payload.(game.InterfaceClosedEvent)
		if !ok {
			if pointer, isPointer := payload.(*game.InterfaceClosedEvent); isPointer && pointer != nil {
				event, ok = *pointer, true
			}
		}
		if ok && (event.InterfaceID == bookGroup || event.InterfaceID == indexedBookGroup) {
			rt.closeBook(event.Player)
		}
	})
}

// openBook opens the 392 book at its first spread.
func (rt *runtime) openBook(player *game.Player, title string, pages []BookPage, onClose func()) {
	if player == nil || len(pages) == 0 {
		return
	}
	rt.mu.Lock()
	if rt.openBooks == nil {
		rt.openBooks = make(map[*game.Player]*openBookState)
	}
	rt.openBooks[player] = &openBookState{title: title, pages: pages, onClose: onClose}
	rt.mu.Unlock()
	if sender := bookSenderOf(player); sender != nil {
		sender.SendVarbit(busyVarbit, 1)
	}
	player.PerformAnimation(bookReadAnimation, 0)
	rt.showBookPage(player)
}

// openIndexedBook opens the 680 book: spreads are
// [left, right] line lists; an Index line is a contents
// entry that opens spreadOf(index) when clicked. The
// index-jump button (shown past the first spread)
// returns to the contents.
func (rt *runtime) openIndexedBook(player *game.Player, title string, spreads []BookSpread, spreadOf func(index string) int, onClose func()) {
	if player == nil || len(spreads) == 0 {
		return
	}
	rt.mu.Lock()
	if rt.openBooks == nil {
		rt.openBooks = make(map[*game.Player]*openBookState)
	}
	rt.openBooks[player] = &openBookState{
		indexed: true, title: title, spreads: spreads, spreadOf: spreadOf, onClose: onClose,
	}
	rt.mu.Unlock()
	rt.showIndexedBookPage(player)
}

func (rt *runtime) bookOf(player *game.Player) *openBookState {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.openBooks[player]
}

// closeBook closes an open book and runs its reader
// callback, if it has one, exactly once.
func (rt *runtime) closeBook(player *game.Player) {
	if player == nil {
		return
	}
	rt.mu.Lock()
	book := rt.openBooks[player]
	delete(rt.openBooks, player)
	rt.mu.Unlock()
	if book == nil {
		return
	}
	if !book.indexed {
		if sender := bookSenderOf(player); sender != nil {
			sender.SendVarbit(busyVarbit, 0)
		}
		// The reset stops the reading pose, not an
		// animation the closing action has just started.
		// TS reads the current animation; Go's
		// LastAnimation is the last stamped one, so a
		// stale reading stamp after another animation
		// finished would still reset — named
		// approximation.
		if id, _, ok := player.LastAnimation(); !ok || readingAnimations[id] {
			player.PerformAnimation(-1, 0)
		}
	}
	if book.onClose != nil {
		book.onClose()
	}
}

func (rt *runtime) showBookPage(player *game.Player) {
	book := rt.bookOf(player)
	sender := bookSenderOf(player)
	if book == nil || sender == nil {
		return
	}
	sender.SendString(book.title, (bookGroup<<16)|6)
	sender.SendString(strconv.Itoa(book.page*2+1), (bookGroup<<16)|9)
	sender.SendString(strconv.Itoa(book.page*2+2), (bookGroup<<16)|10)
	page := book.pages[book.page]
	for line := 0; line < 15; line++ {
		for _, pair := range [][2]int{{44 + line, 12 + line}, {60 + line, 28 + line}} {
			text, model := pair[0], pair[1]
			picture, hasPicture := page.Pictures[model]
			sender.SendString(page.Lines[text], (bookGroup<<16)|text)
			sender.SendInterfaceDisplayState((bookGroup<<16)|model, !hasPicture)
			if hasPicture {
				// TS sendItemOnInterface(uid, item, 0,
				// zoom); the Go sender's amount slot is
				// the zoom, as dialogue's item heads pass
				// it.
				sender.SendItemOnInterfaces((bookGroup<<16)|model, picture.Item, picture.Zoom)
			}
		}
	}
	sender.SendInterfaceDisplayState(bookNext, book.page == len(book.pages)-1)
	sender.SendInterfaceDisplayState(bookPrevious, book.page == 0)
	sender.SendInterfaceScriptWithArgs(scriptMainModal, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	// Live re-opens the book after every spread, its
	// content first, and tracks the left page in varp
	// pagepos; without it the client never sends the
	// previous-page click.
	sender.SendVarp(bookPageVarp, book.page*2)
	sender.SendInterface(bookGroup)
}

func (rt *runtime) showIndexedBookPage(player *game.Player) {
	book := rt.bookOf(player)
	sender := bookSenderOf(player)
	if book == nil || sender == nil {
		return
	}
	sender.SendString(book.title, indexedUID(indexedTitle))
	sender.SendString(strconv.Itoa(book.page*2+1), indexedUID(indexedLeftNum))
	sender.SendString(strconv.Itoa(book.page*2+2), indexedUID(indexedRightNum))
	sides := []struct {
		model, text, index int
		lines              []BookLine
	}{
		{indexedLeftModel, indexedLeftText, indexedLeftIndex, book.spreads[book.page][0]},
		{indexedRightMod, indexedRightText, indexedRightIdx, book.spreads[book.page][1]},
	}
	for _, side := range sides {
		for line := 0; line < indexedBookLines; line++ {
			var entry BookLine
			if line < len(side.lines) {
				entry = side.lines[line]
			}
			sender.SendInterfaceDisplayState(indexedUID(side.model+line), true)
			sender.SendInterfaceDisplayState(indexedUID(side.index+line), entry.Index == "")
			text := entry.Text
			if entry.Index != "" {
				text = ""
			}
			sender.SendString(text, indexedUID(side.text+line))
			if entry.Index != "" {
				sender.SendString(entry.Index, indexedUID(side.index+line))
			}
		}
	}
	sender.SendInterfaceDisplayState(indexedUID(indexedNext), book.page == len(book.spreads)-1)
	sender.SendInterfaceDisplayState(indexedUID(indexedPrevious), book.page == 0)
	sender.SendInterfaceDisplayState(indexedUID(indexedIndexJump), book.page == 0)
	sender.SendInterfaceScriptWithArgs(scriptMainModal, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendVarp(bookPageVarp, book.page*2)
	sender.SendInterface(indexedBookGroup)
}

// turnAnimation plays the reader's page-turn animation
// and spot effect, both books.
func turnBookAnimation(player *game.Player, forward bool) {
	animation, graphic := bookTurnLeftAnimation, bookTurnLeftGraphic
	if forward {
		animation, graphic = bookTurnRightAnimation, bookTurnRightGraphic
	}
	player.PerformAnimation(animation, 0)
	player.PerformGraphic(graphic, bookTurnGraphicHeight, 0)
}

func (rt *runtime) turnBookPage(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	book := rt.bookOf(player)
	if book == nil || book.indexed {
		return false
	}
	if event.ButtonID == bookClose {
		// Close the book first, then run its reader
		// callback: the callback may open an item box,
		// which the removal packet must not wipe.
		if sender := bookSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		rt.closeBook(player)
		return true
	}
	forward := event.ButtonID == bookNext
	page := book.page - 1
	if forward {
		page = book.page + 1
	}
	if page < 0 || page >= len(book.pages) {
		return true
	}
	book.page = page
	turnBookAnimation(player, forward)
	rt.showBookPage(player)
	return true
}

func (rt *runtime) turnIndexedBookPage(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	book := rt.bookOf(player)
	if book == nil || !book.indexed {
		return false
	}
	child := event.ButtonID & 0xffff
	page := book.page
	switch {
	case child == indexedNext:
		page++
	case child == indexedPrevious:
		page--
	case child == indexedIndexJump:
		page = 0
	default:
		side := 0
		base := indexedLeftIndex
		if child >= indexedRightIdx {
			side = 1
			base = indexedRightIdx
		}
		lines := book.spreads[book.page][side]
		line := child - base
		if line < 0 || line >= len(lines) || lines[line].Index == "" || book.spreadOf == nil {
			return true
		}
		page = book.spreadOf(lines[line].Index)
	}
	if page < 0 || page >= len(book.spreads) || page == book.page {
		return true
	}
	forward := page > book.page
	book.page = page
	turnBookAnimation(player, forward)
	rt.showIndexedBookPage(player)
	return true
}
