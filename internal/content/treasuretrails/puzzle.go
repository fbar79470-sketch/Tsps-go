package treasuretrails

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// trails/Puzzle.TreasureTrails.js + Light.TreasureTrails.js.

const (
	puzzleSolved        = "Well done, hand this back!"
	puzzleAlreadySolved = "You've already solved this challenge! Go hand it back."
	puzzleSize          = 5
	puzzleCells         = 25
	scrambleSlides      = 101
	piecesByImageEnum   = 1864
	lightCount          = 25
	lightSwitches       = 8
	lightAll            = (1 << lightCount) - 1
	maskDensity         = 0.35
)

type boardSession struct {
	token     string
	completed int
	row       int
	board     []int
}

func solvedBoard() []int {
	board := make([]int, puzzleCells)
	for i := 0; i < puzzleCells-1; i++ {
		board[i] = i
	}
	board[puzzleCells-1] = -1
	return board
}

func isSolvedBoard(board []int) bool {
	for slot, piece := range board {
		want := slot
		if slot == puzzleCells-1 {
			want = -1
		}
		if piece != want {
			return false
		}
	}
	return true
}

func boardNeighbours(slot int) []int {
	x, y := slot%puzzleSize, slot/puzzleSize
	var out []int
	for _, d := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		nx, ny := x+d[0], y+d[1]
		if nx >= 0 && nx < puzzleSize && ny >= 0 && ny < puzzleSize {
			out = append(out, ny*puzzleSize+nx)
		}
	}
	return out
}

func slideBoard(board []int, slot int) bool {
	blank := -1
	for i, piece := range board {
		if piece == -1 {
			blank = i
		}
	}
	for _, neighbour := range boardNeighbours(blank) {
		if neighbour == slot {
			board[blank] = board[slot]
			board[slot] = -1
			return true
		}
	}
	return false
}

func (s *state) scrambleBoard() []int {
	board := solvedBoard()
	for i := 0; i < scrambleSlides; i++ {
		blank := 0
		for j, piece := range board {
			if piece == -1 {
				blank = j
			}
		}
		options := boardNeighbours(blank)
		slideBoard(board, options[s.pickIndex(len(options))])
	}
	if isSolvedBoard(board) {
		// Degenerate random source guard: one slide from solved.
		slideBoard(board, 23)
	}
	return board
}

func (s *state) puzzlePieces(image int) []int {
	pieces := make([]int, puzzleCells-1)
	if s.defs == nil {
		return pieces
	}
	outer, err := s.defs.GetEnumValues(piecesByImageEnum)
	if err != nil {
		return pieces
	}
	innerID, ok := anyInt(outer[image])
	if !ok {
		return pieces
	}
	inner, err := s.defs.GetEnumValues(innerID)
	if err != nil {
		return pieces
	}
	for i := 0; i < puzzleCells-1; i++ {
		pieces[i], _ = anyInt(inner[i])
	}
	return pieces
}

// boxTrail finds the trail whose puzzle/light box is carried
// (at slot when given), returning trail + box meta.
func (s *state) boxTrail(p *game.Player, slot int, light bool) (*trail, int, trailState) {
	for _, tr := range s.trails(p) {
		kind := "puzzle"
		if light {
			kind = "light"
		}
		boxSlot := s.auxiliarySlot(p, tr, kind)
		if boxSlot < 0 || (slot >= 0 && boxSlot != slot) {
			continue
		}
		meta, _ := parseTrailState(p.Inventory().Items()[boxSlot], metaKey(tr.tier))
		return tr, boxSlot, meta
	}
	return nil, -1, trailState{}
}

func (s *state) boardFor(p *game.Player, tr *trail, meta trailState) []int {
	s.mu.Lock()
	session := s.boards[p]
	s.mu.Unlock()
	if session != nil && session.token == meta.Token && session.completed == meta.Completed && session.row == meta.Row {
		return session.board
	}
	board := s.scrambleBoard()
	if meta.Solved {
		board = solvedBoard()
	}
	s.mu.Lock()
	s.boards[p] = &boardSession{token: meta.Token, completed: meta.Completed, row: meta.Row, board: board}
	s.mu.Unlock()
	return board
}

func (s *state) sendBoard(p *game.Player, image int, board []int) {
	snd := senderOf(p)
	if snd == nil || s.defs == nil {
		return
	}
	inventoryID, ok, err := s.defs.GetInventoryId("trail_puzzleinv")
	if err != nil || !ok {
		return
	}
	ids := s.puzzlePieces(image)
	var slots []protocol.ItemSlot
	for slot, piece := range board {
		if piece != -1 {
			slots = append(slots, protocol.ItemSlot{Slot: slot, ItemID: ids[piece], Quantity: 1})
		}
	}
	snd.SendInventory(inventoryID, puzzleCells, slots)
}

func (s *state) openPuzzle(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	tr, _, meta := s.boxTrail(p, e.Slot, false)
	if tr == nil {
		return false
	}
	if meta.Solved {
		mesbox(p, puzzleAlreadySolved)
		return true
	}
	s.emitEvent("sliding-puzzle:opened", map[string]any{"player": p, "source": "box"})
	s.mu.Lock()
	s.shown[p] = true
	s.mu.Unlock()
	snd := senderOf(p)
	if snd == nil || s.defs == nil {
		return true
	}
	image := 0
	if meta.Image != nil {
		image = *meta.Image
	} else if len(tr.tier.puzzleImages) > 0 {
		image = tr.tier.puzzleImages[0]
	}
	if varp, ok, err := s.defs.GetVarpId("if1"); err == nil && ok {
		snd.SendVarp(varp, image)
	}
	s.sendBoard(p, image, s.boardFor(p, tr, meta))
	if iface, ok, err := s.defs.GetInterfaceId("trail_slidepuzzle"); err == nil && ok {
		snd.SendInterface(iface)
	}
	if component, ok, err := s.defs.GetComponentId("trail_slidepuzzle:pieces"); err == nil && ok {
		snd.SendInterfaceFlagsRange(component, 0, puzzleCells-1, 1<<1)
	}
	return true
}

func (s *state) puzzleClick(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	s.mu.Lock()
	shown := s.shown[p]
	session := s.boards[p]
	s.mu.Unlock()
	if !shown || session == nil {
		return false
	}
	tr, boxSlot, meta := s.boxTrail(p, -1, false)
	if tr == nil || session.token != meta.Token || session.completed != meta.Completed || session.row != meta.Row {
		return false
	}
	slot := e.Slot
	if !meta.Solved && slideBoard(session.board, slot) && isSolvedBoard(session.board) {
		meta.Solved = true
		item := p.Inventory().Items()[boxSlot]
		item.SetMetaValue(metaKey(tr.tier), meta.metaJSON())
		p.Inventory().SetItem(boxSlot, item)
		p.Inventory().RefreshItems()
		mesbox(p, puzzleSolved)
	}
	image := 0
	if meta.Image != nil {
		image = *meta.Image
	} else if len(tr.tier.puzzleImages) > 0 {
		image = tr.tier.puzzleImages[0]
	}
	s.sendBoard(p, image, session.board)
	return true
}

func (s *state) slidingPuzzleOpened(payload any) {
	p := payloadPlayer(payload)
	source, _ := payloadString(payload, "source", "Source")
	if p != nil && source != "box" {
		s.mu.Lock()
		delete(s.shown, p)
		s.mu.Unlock()
	}
}

// ---- Light boxes ----

func (s *state) newLightBox() ([]int, int) {
	var masks []int
	for attempts := 0; len(masks) < lightSwitches && attempts < 1000; attempts++ {
		mask := 0
		for light := 0; light < lightCount; light++ {
			if s.rand() < maskDensity {
				mask |= 1 << light
			}
		}
		if mask == 0 {
			mask = 1 << s.pickIndex(lightCount)
		}
		duplicate := false
		for _, existing := range masks {
			if existing == mask {
				duplicate = true
			}
		}
		if !duplicate {
			masks = append(masks, mask)
		}
	}
	for len(masks) < lightSwitches {
		mask := (1 << len(masks)) | (1 << (lightCount - 1 - len(masks)))
		duplicate := false
		for _, existing := range masks {
			if existing == mask {
				duplicate = true
			}
		}
		if !duplicate {
			masks = append(masks, mask)
		} else {
			masks = append(masks, mask|1)
		}
	}
	unlit := 0
	for attempts := 0; unlit == 0 && attempts < 100; attempts++ {
		for _, mask := range masks {
			if s.rand() < 0.5 {
				unlit ^= mask
			}
		}
	}
	if unlit == 0 {
		unlit = masks[0]
	}
	return masks, unlit
}

func (s *state) lightButtonIDs() []int {
	var out []int
	if s.defs == nil {
		return out
	}
	for i := 1; i <= lightSwitches; i++ {
		if id, ok, err := s.defs.GetComponentId("light_puzzle:button" + itoa(i)); err == nil && ok {
			out = append(out, id)
		} else {
			out = append(out, -1)
		}
	}
	return out
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func (s *state) openLight(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	tr, boxSlot, meta := s.boxTrail(p, e.Slot, true)
	if tr == nil {
		return false
	}
	if meta.Solved {
		mesbox(p, puzzleAlreadySolved)
		return true
	}
	if len(meta.Masks) == 0 {
		masks, unlit := s.newLightBox()
		meta.Masks = masks
		meta.Unlit = &unlit
		item := p.Inventory().Items()[boxSlot]
		item.SetMetaValue(metaKey(tr.tier), meta.metaJSON())
		p.Inventory().SetItem(boxSlot, item)
	}
	snd := senderOf(p)
	p.SendMessage("You open the light box's control panel.")
	if snd == nil || s.defs == nil {
		return true
	}
	if varp, ok, err := s.defs.GetVarpId("trail_lights"); err == nil && ok && meta.Unlit != nil {
		snd.SendVarp(varp, *meta.Unlit)
	}
	if iface, ok, err := s.defs.GetInterfaceId("light_puzzle"); err == nil && ok {
		snd.SendInterface(iface)
	}
	for _, button := range s.lightButtonIDs() {
		if button >= 0 {
			snd.SendInterfaceFlagsRange(button, 0, 0, 1<<1)
		}
	}
	return true
}

func (s *state) lightClick(e *plugins.InterfaceActionClickEvent) bool {
	p := e.Player
	index := -1
	for i, button := range s.lightButtonIDs() {
		if button == e.ButtonID {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	tr, boxSlot, meta := s.boxTrail(p, -1, true)
	if tr == nil || len(meta.Masks) == 0 || meta.Solved || meta.Unlit == nil {
		return false
	}
	unlit := (*meta.Unlit ^ meta.Masks[index]) & lightAll
	meta.Unlit = &unlit
	meta.Solved = unlit == 0
	item := p.Inventory().Items()[boxSlot]
	item.SetMetaValue(metaKey(tr.tier), meta.metaJSON())
	p.Inventory().SetItem(boxSlot, item)
	p.Inventory().RefreshItems()
	if snd := senderOf(p); snd != nil && s.defs != nil {
		if varp, ok, err := s.defs.GetVarpId("trail_lights"); err == nil && ok {
			snd.SendVarp(varp, unlit)
		}
	}
	if unlit == 0 {
		mesbox(p, puzzleSolved)
	}
	return true
}
