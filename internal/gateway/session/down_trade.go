package session

import (
	"encoding/binary"

	"osrs-go-server/internal/protocol"
)

// Down translator for TSPS trading, transcribed from the Kotlin
// gateway's down/Trade.kt (wire behaviour only). TSPS opens the real
// trade interfaces (335 offer, 334 confirm, 336 inventory) and
// writes their text itself, but sends the two offers in its own
// TRADE_OPEN/TRADE_UPDATE packet; the offers become UPDATE_INV_FULL
// for inventory 90 and for 90|0x8000 (the other player's, the
// "invother" form), 28 slots each. TRADE_CLOSE forgets the offer
// state and shows its reason, if any, as a game message.
// TRADE_REQUEST is claimed and dropped: TSPS also sends the request
// as a game message, which is the form OSRS uses.
//
// The upstream half lives here too, as in Kotlin: Button turns a
// trade interface button into a TSPS TRADE_ACTION packet (client
// opcode 180) handed to Options.SendTsps, and Count delivers an
// Offer-X/Remove-X amount typed into the count dialog Button asked
// the client to open (RUNCLIENTSCRIPT 108, "Enter amount:").
//
// OSRS payload layouts are the rev-242 rsprot encoder layouts
// (UpdateInvFull, MessageGame), recovered from the encoder classes
// in the local Gradle cache the same way down_items.go recovered
// its forms. One difference from down_items.go's full(): an empty
// slot here is p1Alt1(0) then p2Alt3(0), the encoder's explicit
// InventoryObject.NULL branch, not p2Alt3(item+1) with item 0.

// TradeQuantityVarbit is varbit 7792, the offer grid's default
// quantity (cache script 3620): 0 one, 1 five, 2 all, 3 X. The
// coordinator wires Options.OfferQuantityMode to the varp mirror's
// value of this varbit.
const TradeQuantityVarbit = 7792

const (
	downTradeOfferInventory = 90
	downTradeInvOther       = 0x8000
	downTradeOfferSize      = 28
	downTradeCountScript    = 108
)

// TSPS TRADE_ACTION action bytes.
const (
	downTradeActionOffer         = 0
	downTradeActionRemove        = 1
	downTradeActionAccept        = 2
	downTradeActionDecline       = 3
	downTradeActionConfirmAccept = 4
)

// Trade interface components the upstream half claims, as combined
// ids (interface<<16 | component).
const (
	downTradeOfferAccept    = 335<<16 | 10
	downTradeOfferDecline   = 335<<16 | 13
	downTradeOwnOffer       = 335<<16 | 25
	downTradeConfirmAccept  = 334<<16 | 13
	downTradeConfirmDecline = 334<<16 | 14
	downTradeConfirmClose   = 334<<16 | 32
	downTradeInventorySide  = 336 << 16
)

// DownTradeOptions supplies the session facts the translator cannot
// derive from the trade packets. Every field may be nil, and nil
// fails closed as noted per field.
type DownTradeOptions struct {
	// SendTsps queues one framed TSPS client packet (opcode byte,
	// var-byte length, body) towards the server: the TRADE_ACTION
	// moves Button and Count produce. Nil drops every move; the
	// buttons still report handled, so trade clicks do nothing
	// until the coordinator wires this.
	SendTsps func(packet []byte)
	// Carried is how many of an item the player carries, for
	// Offer-All (the session inventory mirror in Kotlin). Nil
	// carries nothing, so Offer-All sends no move.
	Carried func(item int) int
	// OfferQuantityMode is TradeQuantityVarbit's current value:
	// what the offer grid's op 1 (a left click) offers. Nil is
	// mode 0, offer one.
	OfferQuantityMode func() int
}

// downTradeOffer is one decoded offer slot.
type downTradeOffer struct {
	slot     int
	item     int
	quantity int
}

// DownTrade is the Trade translator. Not safe for concurrent use;
// one session goroutine owns it, as in Kotlin.
type DownTrade struct {
	opts DownTradeOptions

	ownOffer      []downTradeOffer
	pendingX      func(amount int)
	awaitingCount bool
}

// NewDownTrade builds a Trade translator over opts.
func NewDownTrade(opts DownTradeOptions) *DownTrade {
	return &DownTrade{opts: opts}
}

// Handle translates one TSPS server packet. handled is false for
// opcodes this translator does not own. A malformed owned packet
// returns an error and leaves the offer state untouched: parsing
// completes before any state changes.
func (d *DownTrade) Handle(packet protocol.Packet) ([]Message, bool, error) {
	r := &downItemsReader{data: packet.Payload}
	switch packet.Opcode {
	case protocol.ServerTradeOpen, protocol.ServerTradeUpdate:
		r.str() // session
		r.u8()  // stage: the interfaces TSPS opens say which
		r.str() // info
		own := downTradeParty(r)
		theirs := downTradeParty(r)
		if r.err != nil {
			return nil, true, r.err
		}
		d.ownOffer = own
		return []Message{
			downTradeInvFull(downTradeOfferInventory, own),
			downTradeInvFull(downTradeOfferInventory|downTradeInvOther, theirs),
		}, true, nil
	case protocol.ServerTradeClose:
		reason := r.str()
		if r.err != nil {
			return nil, true, r.err
		}
		d.ownOffer = nil
		// An Offer-X/Remove-X amount never given mustn't take the
		// next count dialog's.
		d.awaitingCount = false
		d.pendingX = nil
		if reason == "" {
			return nil, true, nil
		}
		return []Message{downTradeGameMessage(reason)}, true, nil
	case protocol.ServerTradeRequest:
		// TSPS also sends the request as a game message (type
		// 101), which OSRS uses; this packet itself is dropped.
		return nil, true, nil
	default:
		return nil, false, nil
	}
}

// downTradeParty decodes one encodeTradeParty party: s16 player,
// name, u8 accepted, u8 confirm accepted, u8 n, then n offers of
// (u16 slot, u16 item, i32 quantity). Only the offers are kept.
func downTradeParty(r *downItemsReader) []downTradeOffer {
	r.u16() // player index (s16 on the wire)
	r.str() // name
	r.u8()  // accepted
	r.u8()  // confirm accepted
	n := r.u8()
	offers := make([]downTradeOffer, 0, n)
	for i := 0; i < n; i++ {
		offers = append(offers, downTradeOffer{slot: r.u16(), item: r.u16(), quantity: r.i32()})
	}
	return offers
}

// downTradeInvFull is UPDATE_INV_FULL for one offer side: p4
// combined id -1, p2 inventory, p2 capacity, then per slot the
// count as p1Alt1 capped at 255 (an i32 p4Alt3 count follows at
// 255+) and p2Alt3 item+1. An empty slot is p1Alt1(0), p2Alt3(0).
// The first offer naming a slot wins, as in Kotlin; offers past
// the 28 slots are not shown.
func downTradeInvFull(inventory int, offers []downTradeOffer) Message {
	w := &downWriter{}
	w.p4(-1)
	w.p2(inventory)
	w.p2(downTradeOfferSize)
	for slot := 0; slot < downTradeOfferSize; slot++ {
		var offer *downTradeOffer
		for i := range offers {
			if offers[i].slot == slot {
				offer = &offers[i]
				break
			}
		}
		if offer == nil {
			w.p1Alt1(0)
			w.p2Alt3(0)
			continue
		}
		w.p1Alt1(min(offer.quantity, 255))
		if offer.quantity >= 255 {
			w.p4Alt3(int32(offer.quantity))
		}
		w.p2Alt3(offer.item + 1)
	}
	return Message{Name: "UPDATE_INV_FULL", Payload: w.buf}
}

// downTradeGameMessage is MESSAGE_GAME type 0 with no name:
// pSmart1or2 type, p1 0 for the absent name, then the message as a
// NUL-terminated string.
func downTradeGameMessage(text string) Message {
	w := &downWriter{}
	w.buf = appendDownSmart1or2(w.buf, 0)
	w.p1(0)
	w.pjstr(text)
	return Message{Name: "MESSAGE_GAME", Payload: w.buf}
}

// Button handles one trade interface button: combinedID is the
// component, sub the slot, obj the item, op the 1-based option.
// handled is false when it isn't a trade button. The returned
// messages (at most the count dialog script) go to the client; the
// move itself goes upstream through Options.SendTsps, immediately
// or, for Offer-X/Remove-X, when Count delivers the amount.
func (d *DownTrade) Button(combinedID, sub, obj, op int) (msgs []Message, handled bool) {
	switch combinedID {
	case downTradeOfferAccept:
		d.action(downTradeActionAccept)
	case downTradeOfferDecline, downTradeConfirmDecline, downTradeConfirmClose:
		d.action(downTradeActionDecline)
	case downTradeConfirmAccept:
		d.action(downTradeActionConfirmAccept)
	case downTradeInventorySide:
		return d.offer(sub, obj, op), true
	case downTradeOwnOffer:
		return d.remove(sub, obj, op), true
	default:
		return nil, false
	}
	return nil, true
}

// Count delivers an Offer-X/Remove-X amount from the count dialog.
// It reports false when no amount was asked for, so the reply
// belongs to some other dialog.
func (d *DownTrade) Count(amount int) bool {
	if !d.awaitingCount {
		return false
	}
	d.awaitingCount = false
	pending := d.pendingX
	d.pendingX = nil
	if pending != nil {
		pending(amount)
	}
	return true
}

// offer is the inventory side (336:0), the cache's offer grid built
// by script 3620: op 1 is the player's default quantity and the
// rest fill 2-5 in order, skipping the default's own slot. There
// is no Offer-10 on this side; the own offer below has one. An op
// the grid has no label for offers nothing.
func (d *DownTrade) offer(slot, item, op int) []Message {
	switch op {
	case 1:
		switch d.offerQuantityMode() {
		case 1:
			d.trade(downTradeActionOffer, slot, item, 5)
		case 2:
			d.trade(downTradeActionOffer, slot, item, d.carried(item))
		case 3:
			return d.askAmount(downTradeActionOffer, slot, item)
		default:
			d.trade(downTradeActionOffer, slot, item, 1)
		}
	case 2:
		d.trade(downTradeActionOffer, slot, item, 1)
	case 3:
		d.trade(downTradeActionOffer, slot, item, 5)
	case 4:
		return d.askAmount(downTradeActionOffer, slot, item)
	case 5:
		d.trade(downTradeActionOffer, slot, item, d.carried(item))
	}
	return nil
}

// remove is the own offer (335:25), from script 763: 1, 5, 10, All,
// X at ops 1-5. Remove-All sums the item over every offer slot.
func (d *DownTrade) remove(slot, item, op int) []Message {
	switch op {
	case 1:
		d.trade(downTradeActionRemove, slot, item, 1)
	case 2:
		d.trade(downTradeActionRemove, slot, item, 5)
	case 3:
		d.trade(downTradeActionRemove, slot, item, 10)
	case 4:
		offered := 0
		for _, offer := range d.ownOffer {
			if offer.item == item {
				offered += offer.quantity
			}
		}
		d.trade(downTradeActionRemove, slot, item, offered)
	case 5:
		return d.askAmount(downTradeActionRemove, slot, item)
	}
	return nil
}

// askAmount opens the client's count dialog; the browser client
// asks for the amount itself, OSRS has the server open the dialog.
// The typed amount arrives through Count.
func (d *DownTrade) askAmount(action, slot, item int) []Message {
	d.awaitingCount = true
	d.pendingX = func(amount int) { d.trade(action, slot, item, amount) }
	return []Message{encodeRunClientScript(downTradeCountScript,
		[]scriptArg{{kind: 's', str: "Enter amount:"}})}
}

func (d *DownTrade) carried(item int) int {
	if d.opts.Carried == nil {
		return 0
	}
	return d.opts.Carried(item)
}

func (d *DownTrade) offerQuantityMode() int {
	if d.opts.OfferQuantityMode == nil {
		return 0
	}
	return d.opts.OfferQuantityMode()
}

// trade queues one TRADE_ACTION move upstream. A quantity of zero
// or less sends nothing (Offer-All of an item not carried,
// Remove-All of an item not offered, a typed 0).
func (d *DownTrade) trade(action, slot, item, quantity int) {
	if quantity <= 0 {
		return
	}
	d.sendAction(action, slot, quantity, item)
}

// action queues a whole-trade TRADE_ACTION (accept/decline/confirm)
// with the empty slot/quantity/item form Kotlin sends.
func (d *DownTrade) action(action int) {
	d.sendAction(action, 0, 0, 0xffff)
}

// sendAction frames TRADE_ACTION: u8 action, u16 slot, i32
// quantity, u16 item, behind the client opcode and a var-byte
// length.
func (d *DownTrade) sendAction(action, slot, quantity, item int) {
	if d.opts.SendTsps == nil {
		return
	}
	packet := make([]byte, 0, 11)
	packet = append(packet, protocol.ClientTradeAction, 9, byte(action))
	packet = binary.BigEndian.AppendUint16(packet, uint16(slot))
	packet = binary.BigEndian.AppendUint32(packet, uint32(int32(quantity)))
	packet = binary.BigEndian.AppendUint16(packet, uint16(item))
	d.opts.SendTsps(packet)
}
