package quests

import (
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Zooknock's greegree exchanges
// (Greegrees.MonkeyMadnessI.js, 168 lines) and Waydar's
// reinitialisation sliding puzzle
// (Puzzle.MonkeyMadnessI.js, 86 lines). Offers reserve
// exact carried items; only the hand-back commits. The
// initial exchange must be ordinary monkey bones/corpse
// and advances stage 7 -> 8; repeat exchanges need a
// confirmed request first.

var mmGreegreeProducts = map[int]int{
	3183: 4031, // monkey bones -> Karamjan
	3166: 4031, // monkey corpse -> Karamjan
	3179: 4024, // small ninja bones
	3180: 4025, // medium ninja bones
	3181: 4026, // gorilla bones
	3182: 4027, // bearded gorilla bones
	3185: 4029, // small zombie bones
	3186: 4030, // large zombie bones
	4034: 4028, // monkey skull -> ancient gorilla
}

const (
	mmExchangeAfterBoth     = "chapter-2-creating-the-monkey-gree-gree-after-using-both-items-on-zooknock"
	mmExchangeTalismanFirst = "chapter-2-creating-the-monkey-gree-gree-using-the-monkey-talisman-on-zooknock-first"
	mmExchangeRemainsFirst  = "chapter-2-creating-the-monkey-gree-gree-using-the-monkey-remains-on-zooknock-first"
	mmZooknockExchangeNPC   = 7170
)

type mmExchangeOffer struct {
	Initial        bool
	Talisman       bool
	Remains        int
	TalismanCredit bool
	RemainsCredit  bool
	Committed      bool
}

func (m *monkeyMadness) exchangeOwns(p *game.Player, npcID int) bool {
	if npcID != mmZooknockExchangeNPC || m.stage(p) < mmStageAtoll {
		return false
	}
	// Monkey Madness II ownership is unanswered (unported),
	// so MM1 owns the tunnel Zooknock.
	request := map[string]any{"player": p, "npcId": npcID, "owned": false}
	m.api.EmitCustomEvent("monkey-madness-ii:zooknock-ownership", request)
	owned, _ := request["owned"].(bool)
	return !owned
}

func mmOfferFromValue(value any) *mmExchangeOffer {
	switch v := value.(type) {
	case *mmExchangeOffer:
		return v
	case map[string]any:
		offer := &mmExchangeOffer{}
		offer.Initial, _ = v["initial"].(bool)
		offer.Talisman, _ = v["talisman"].(bool)
		offer.TalismanCredit, _ = v["talismanCredit"].(bool)
		offer.RemainsCredit, _ = v["remainsCredit"].(bool)
		offer.Committed, _ = v["committed"].(bool)
		offer.Remains = attrInt(v["remains"])
		return offer
	}
	return nil
}

func (m *monkeyMadness) exchangeState(p *game.Player) *mmExchangeOffer {
	if offer := mmOfferFromValue(p.GetAttribute(mmExchangeAttr)); offer != nil {
		return offer
	}
	// Legacy saves: consumed initial handovers become
	// credits, never guessed refunds.
	if m.stage(p) == mmStageAtoll &&
		(p81Flag(p, mmTalismanGivenAttr) || p81Flag(p, mmRemainsGivenAttr)) {
		offer := &mmExchangeOffer{
			Initial:        true,
			Talisman:       p81Flag(p, mmTalismanGivenAttr),
			TalismanCredit: p81Flag(p, mmTalismanGivenAttr),
			RemainsCredit:  p81Flag(p, mmRemainsGivenAttr),
		}
		if offer.RemainsCredit {
			offer.Remains = 3183
		}
		m.exchangeSave(p, offer)
		p81SetFlag(p, mmTalismanGivenAttr, false)
		p81SetFlag(p, mmRemainsGivenAttr, false)
		return offer
	}
	return nil
}

func (m *monkeyMadness) exchangeSave(p *game.Player, offer *mmExchangeOffer) {
	if offer == nil {
		p.SetAttribute(mmExchangeAttr, 0)
		return
	}
	p.SetAttribute(mmExchangeAttr, map[string]any{
		"initial":        offer.Initial,
		"talisman":       offer.Talisman,
		"remains":        offer.Remains,
		"talismanCredit": offer.TalismanCredit,
		"remainsCredit":  offer.RemainsCredit,
		"committed":      offer.Committed,
	})
}

func mmExchangeReady(p *game.Player, offer *mmExchangeOffer) bool {
	if offer == nil || !offer.Talisman {
		return false
	}
	if _, ok := mmGreegreeProducts[offer.Remains]; !ok {
		return false
	}
	if !offer.TalismanCredit && !p81Has(p, monkeyTalismanItemID, 1) {
		return false
	}
	if !offer.RemainsCredit && !p81Has(p, offer.Remains, 1) {
		return false
	}
	return true
}

func (m *monkeyMadness) exchangePlay(p *game.Player, npcID int, npc *game.NPC, variant string, offer *mmExchangeOffer, complete bool) {
	if !complete {
		m.rt.startTranscript(p, npcID, mmPage, variant, npc)
		return
	}
	m.rt.startTranscriptSelect(p, npcID, mmPage, variant, npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if offer != nil && offer.Initial {
				out := steps[:0]
				for _, step := range steps {
					if step.Type != "end" {
						out = append(out, step)
					}
				}
				return out
			}
			if len(steps) > 3 {
				return steps[:3]
			}
			return steps
		})
}

func (m *monkeyMadness) exchangeTalk(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !m.exchangeOwns(p, event.NpcID) {
		return false
	}
	offer := m.exchangeState(p)
	if offer != nil && (offer.Committed || mmExchangeReady(p, offer)) {
		event.Handled = true
		m.exchangePlay(p, event.NpcID, event.NPC, mmExchangeAfterBoth, offer, true)
		return true
	}
	return false
}

func (m *monkeyMadness) exchangeItem(event *plugins.PluginItemOnNpcEvent) bool {
	p, itemID := event.Player, event.ItemID
	if !m.exchangeOwns(p, event.NpcID) {
		return false
	}
	// Noted remains are refused (definition note check).
	if src := p.ItemDefinitions(); src != nil && src.IsNoted(itemID) {
		if _, ok := mmGreegreeProducts[src.UnNote(itemID)]; ok {
			event.Handled = true
			p.SendMessage("Zooknock needs unnoted monkey remains.")
			return true
		}
	}
	_, isRemains := mmGreegreeProducts[itemID]
	if !isRemains && itemID != monkeyTalismanItemID {
		return false
	}
	event.Handled = true
	offer := m.exchangeState(p)
	if offer != nil && offer.Committed {
		m.exchangePlay(p, event.NpcID, event.Target, mmExchangeAfterBoth, offer, true)
		return true
	}
	if m.stage(p) == mmStageAtoll && !p81Flag(p, mmGarkorAskedAttr) {
		p.SendMessage("Zooknock is busy working on his tunnel.")
		return true
	}
	if offer == nil && m.stage(p) >= mmStageChapters {
		p.SendMessage("Ask Zooknock to make another monkey talisman first.")
		return true
	}
	if offer == nil {
		offer = &mmExchangeOffer{Initial: true}
	}
	if offer.Initial && isRemains && mmGreegreeProducts[itemID] != karamjanGreegreeItemID {
		p.SendMessage("For your first greegree, bring ordinary monkey bones or a monkey corpse.")
		return true
	}
	if !p81Has(p, itemID, 1) {
		return true
	}
	if itemID == monkeyTalismanItemID {
		offer.Talisman = true
	} else if !offer.RemainsCredit {
		offer.Remains = itemID
	}
	m.exchangeSave(p, offer)
	if mmExchangeReady(p, offer) {
		m.exchangePlay(p, event.NpcID, event.Target, mmExchangeAfterBoth, offer, true)
	} else if itemID == monkeyTalismanItemID {
		m.exchangePlay(p, event.NpcID, event.Target, mmExchangeTalismanFirst, offer, false)
	} else {
		m.exchangePlay(p, event.NpcID, event.Target, mmExchangeRemainsFirst, offer, false)
	}
	return true
}

func (m *monkeyMadness) exchangeChoice(event *game.NpcDialogueChoiceEvent) {
	if !m.exchangeOwns(event.Player, event.NPCID) {
		return
	}
	if event.Option == "Can you make another monkey talisman?" || event.Option == "No" {
		if offer := m.exchangeState(event.Player); offer == nil || !offer.Committed {
			m.exchangeSave(event.Player, nil)
		}
	}
}

func (m *monkeyMadness) exchangeLine(event *game.NpcDialogueLineEvent) {
	p := event.Player
	if !m.exchangeOwns(p, event.NPCID) || m.stage(p) < mmStageChapters {
		return
	}
	if event.Text == "Very well. Bring me the required materials again and I will prepare for you another one." {
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if m.exchangeOwns(p, event.NPCID) {
				m.exchangeSave(p, &mmExchangeOffer{Initial: false})
			}
		}
	}
}

func (m *monkeyMadness) exchangeAction(event *game.NpcDialogueActionEvent) bool {
	switch event.StepID {
	case "RiFs2s", "uDWMj-", "-wRWky", "hOYpYN", "qNLIG9":
	default:
		return false
	}
	p := event.Player
	if !m.exchangeOwns(p, event.NPCID) {
		return false
	}
	event.Handled = true
	offer := m.exchangeState(p)
	if offer == nil {
		event.End = true
		return true
	}
	switch event.StepID {
	case "RiFs2s":
		event.Box = &game.NpcDialogueBox{Items: []int{monkeyTalismanItemID}}
		return true
	case "uDWMj-":
		event.Box = &game.NpcDialogueBox{Items: []int{offer.Remains}}
		return true
	case "hOYpYN":
		return true
	case "qNLIG9":
		if offer.Initial && offer.Committed {
			m.exchangeSave(p, nil)
			if m.stage(p) < mmStageChapters {
				m.setStage(p, mmStageChapters)
			}
		}
		return true
	}
	// -wRWky: the hand-back commits.
	product := mmGreegreeProducts[offer.Remains]
	event.Box = &game.NpcDialogueBox{Items: []int{product}}
	if offer.Committed {
		return true
	}
	if !mmExchangeReady(p, offer) {
		p.SendMessage("You need the offered monkey remains and a monkey talisman in your inventory.")
		event.End = true
		return true
	}
	freed := 0
	if !offer.TalismanCredit {
		freed++
	}
	if !offer.RemainsCredit {
		freed++
	}
	if p81FreeSlots(p)+freed < 1 {
		p.SendMessage("You need a free inventory slot for the greegree.")
		event.End = true
		return true
	}
	if !offer.TalismanCredit {
		p81Delete(p, monkeyTalismanItemID, 1)
	}
	if !offer.RemainsCredit {
		p81Delete(p, offer.Remains, 1)
	}
	p81Give(p, product, 1)
	if offer.Initial {
		offer.Committed = true
		m.exchangeSave(p, offer)
	} else {
		m.exchangeSave(p, nil)
	}
	return true
}

// ---- Waydar's sliding puzzle ----

const (
	mmPuzzleInterface    = 306
	mmPuzzleInventory    = 221
	mmPuzzleBoxInventory = 960
	mmPuzzleIf1Varp      = 261
	mmPuzzleIf1Value     = 7
	mmPuzzleCells        = 25
	mmPuzzleBlank        = 24
)

// Piece item ids reinitialisation_01..24, resolved through
// the gameval seam at first use with no transcribed
// fallback (ids come from the cache).
type mmPuzzle struct {
	m      *monkeyMadness
	boards map[*game.Player][]int
	open   map[*game.Player]bool
	pieces []int
}

func newMmPuzzle(m *monkeyMadness) *mmPuzzle {
	return &mmPuzzle{
		m:      m,
		boards: make(map[*game.Player][]int),
		open:   make(map[*game.Player]bool),
	}
}

func mmSolvedBoard() []int {
	board := make([]int, mmPuzzleCells)
	for i := range board {
		board[i] = i
	}
	return board
}

func mmBoardSolved(board []int) bool {
	for i, piece := range board {
		if piece != i {
			return false
		}
	}
	return true
}

func mmSlide(board []int, slot int) bool {
	if slot < 0 || slot >= mmPuzzleCells {
		return false
	}
	blank := -1
	for i, piece := range board {
		if piece == mmPuzzleBlank {
			blank = i
			break
		}
	}
	if blank < 0 {
		return false
	}
	dx := slot%5 - blank%5
	dy := slot/5 - blank/5
	if dx*dx+dy*dy != 1 {
		return false
	}
	board[blank], board[slot] = board[slot], board[blank]
	return true
}

func mmScramble() []int {
	board := mmSolvedBoard()
	for i := 0; i < 101; i++ {
		blank := 0
		for j, piece := range board {
			if piece == mmPuzzleBlank {
				blank = j
				break
			}
		}
		var options []int
		x, y := blank%5, blank/5
		if x > 0 {
			options = append(options, blank-1)
		}
		if x < 4 {
			options = append(options, blank+1)
		}
		if y > 0 {
			options = append(options, blank-5)
		}
		if y < 4 {
			options = append(options, blank+5)
		}
		mmSlide(board, options[p81RandInt(len(options))])
	}
	if mmBoardSolved(board) {
		mmSlide(board, mmPuzzleCells-2)
	}
	return board
}

func (pz *mmPuzzle) pieceIDs() []int {
	if pz.pieces != nil {
		return pz.pieces
	}
	pieces := make([]int, mmPuzzleCells-1)
	for i := range pieces {
		name := "reinitialisation_"
		if i+1 < 10 {
			name += "0"
		}
		name += string(rune('0'+(i+1)/10)) + string(rune('0'+(i+1)%10))
		if i+1 < 10 {
			name = "reinitialisation_0" + string(rune('0'+i+1))
		}
		pieces[i], _ = pz.m.rt.gamevalID("obj", name)
	}
	pz.pieces = pieces
	return pieces
}

func (pz *mmPuzzle) sendBoard(p *game.Player, board []int) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	pieces := pz.pieceIDs()
	slots := make([]protocol.ItemSlot, mmPuzzleCells)
	for i, piece := range board {
		if piece != mmPuzzleBlank && piece < len(pieces) && pieces[piece] > 0 {
			slots[i] = protocol.ItemSlot{Slot: i, ItemID: pieces[piece], Quantity: 1}
		}
	}
	sender.SendInventory(mmPuzzleInventory, mmPuzzleCells, slots)
}

func (pz *mmPuzzle) operate(p *game.Player) {
	board := pz.boards[p]
	if board == nil {
		board = mmScramble()
		pz.boards[p] = board
	}
	pz.m.api.EmitCustomEvent("sliding-puzzle:opened", map[string]any{
		"player": p, "source": "reinitialisation",
	})
	pz.open[p] = true
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	sender.SendPacket(protocol.EncodeInventoryStopTransmit(mmPuzzleBoxInventory))
	sender.SendVarp(mmPuzzleIf1Varp, mmPuzzleIf1Value)
	pz.sendBoard(p, board)
	sender.SendInterface(mmPuzzleInterface)
	if component, ok := pz.m.rt.gamevalID("component", "trail_slidepuzzle:pieces"); ok && component > 0 {
		sender.SendInterfaceFlagsRange(component, 0, mmPuzzleCells-1, 1<<1)
	}
}

func (pz *mmPuzzle) click(p *game.Player, slot int) {
	board := pz.boards[p]
	if board == nil || !pz.open[p] {
		return
	}
	if pz.m.stage(p) >= mmStageReinitialised {
		pz.leave(p)
		return
	}
	moved := mmSlide(board, slot)
	pz.sendBoard(p, board)
	if !moved || !mmBoardSolved(board) {
		return
	}
	delete(pz.boards, p)
	delete(pz.open, p)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	pz.m.rt.startTranscript(p, mmCrateChathead, mmPage,
		"chapter-1-the-underground-hangar-upon-solving-the-puzzle", nil)
}

func (pz *mmPuzzle) leave(p *game.Player) {
	delete(pz.boards, p)
	delete(pz.open, p)
}

func (pz *mmPuzzle) register(api *plugins.Api) {
	if component, ok := pz.m.rt.gamevalID("component", "trail_slidepuzzle:pieces"); ok && component > 0 {
		api.OnInterfaceActionButton([]int{component}, func(event *plugins.InterfaceActionClickEvent) bool {
			if event != nil && event.Player != nil {
				pz.click(event.Player, event.Action)
				return true
			}
			return false
		})
	}
	api.OnCustomEvent("sliding-puzzle:opened", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		if source, _ := m["source"].(string); source != "reinitialisation" {
			if p, ok := m["player"].(*game.Player); ok {
				delete(pz.open, p)
			}
		}
	})
}
