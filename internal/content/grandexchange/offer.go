package grandexchange

import (
	"strconv"

	"osrs-go-server/internal/game"
)

// offer is one Grand Exchange offer, draft or placed. The
// persisted shape is the TS object (see serialize); fields
// absent in older saves read as their zero value, exactly as
// the TS guards (offerPrice / tradedTotal) treat them.
type offer struct {
	Sell     bool
	Slot     int
	ItemID   int
	Quantity int
	Price    int // 0 = unset (pre-adjustable-price saves)
	Total    int64
	Finished bool
	Aborted  bool
	PlacedAt int64
	// CompletesAt is nil for a draft and for an offer the
	// market never meets (TS completesAt: null).
	CompletesAt     *int64
	CompletedAt     int64
	Traded          *int64
	LimitOnFill     bool
	HistoryRecorded bool
	Collected       []int
}

// historyEntry is one trade-history row (HISTORY_ATTRIBUTE).
type historyEntry struct {
	ItemID      int
	Sell        bool
	Quantity    int
	Total       int64
	Tax         int64
	CompletedAt int64
}

// limitEntry is one buy-limit window (LIMITS_ATTRIBUTE).
type limitEntry struct {
	Start  int64
	Amount int
}

// attrNum reads a number attribute value in the shapes JSON
// saves and Go emitters produce.
func attrNum(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	}
	return 0, false
}

func attrInt(v any) int {
	n, _ := attrNum(v)
	return int(n)
}

func attrInt64(v any) int64 {
	n, _ := attrNum(v)
	return int64(n)
}

func attrBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// parseOffer reads one persisted offer object; ok is false
// for a non-object value.
func parseOffer(v any) (*offer, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	o := &offer{
		Sell:            attrBool(m["sell"]),
		Slot:            attrInt(m["slot"]),
		ItemID:          attrInt(m["itemId"]),
		Quantity:        attrInt(m["quantity"]),
		Price:           attrInt(m["price"]),
		Total:           attrInt64(m["total"]),
		Finished:        attrBool(m["finished"]),
		Aborted:         attrBool(m["aborted"]),
		PlacedAt:        attrInt64(m["placedAt"]),
		CompletedAt:     attrInt64(m["completedAt"]),
		LimitOnFill:     attrBool(m["limitOnFill"]),
		HistoryRecorded: attrBool(m["historyRecorded"]),
	}
	if raw, present := m["completesAt"]; present && raw != nil {
		if n, isNum := attrNum(raw); isNum {
			at := int64(n)
			o.CompletesAt = &at
		}
	}
	if raw, present := m["traded"]; present && raw != nil {
		if n, isNum := attrNum(raw); isNum {
			traded := int64(n)
			o.Traded = &traded
		}
	}
	if parts, isList := m["collected"].([]any); isList {
		for _, part := range parts {
			o.Collected = append(o.Collected, attrInt(part))
		}
	}
	return o, true
}

// serialize renders the offer in the TS persisted shape:
// keys the TS spread writes, optional keys only when set.
func (o *offer) serialize() map[string]any {
	m := map[string]any{
		"sell":     o.Sell,
		"slot":     o.Slot,
		"itemId":   o.ItemID,
		"quantity": o.Quantity,
		"price":    o.Price,
		"total":    o.Total,
		"finished": o.Finished,
		"placedAt": o.PlacedAt,
	}
	if o.CompletesAt != nil {
		m["completesAt"] = *o.CompletesAt
	} else {
		m["completesAt"] = nil
	}
	if o.LimitOnFill {
		m["limitOnFill"] = true
	}
	if o.Aborted {
		m["aborted"] = true
	}
	if o.CompletedAt != 0 {
		m["completedAt"] = o.CompletedAt
	}
	if o.Traded != nil {
		m["traded"] = *o.Traded
	}
	if o.HistoryRecorded {
		m["historyRecorded"] = true
	}
	if len(o.Collected) > 0 {
		parts := make([]any, len(o.Collected))
		for i, part := range o.Collected {
			parts[i] = part
		}
		m["collected"] = parts
	}
	return m
}

func parseHistoryEntry(v any) (historyEntry, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return historyEntry{}, false
	}
	return historyEntry{
		ItemID:      attrInt(m["itemId"]),
		Sell:        attrBool(m["sell"]),
		Quantity:    attrInt(m["quantity"]),
		Total:       attrInt64(m["total"]),
		Tax:         attrInt64(m["tax"]),
		CompletedAt: attrInt64(m["completedAt"]),
	}, true
}

func (e historyEntry) serialize() map[string]any {
	return map[string]any{
		"itemId":      e.ItemID,
		"sell":        e.Sell,
		"quantity":    e.Quantity,
		"total":       e.Total,
		"tax":         e.Tax,
		"completedAt": e.CompletedAt,
	}
}

// completedOffers is the player's placed offers by slot,
// loaded once from the attribute and kept in memory so offer
// identity (the completion timer's slot check) holds. Every
// mutation is written back through persistOffers.
func (s *state) completedOffers(p *game.Player) map[int]*offer {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slots, ok := s.loaded[p]; ok {
		return slots
	}
	slots := map[int]*offer{}
	if raw, ok := p.GetAttribute(offersAttr).(map[string]any); ok {
		for key, value := range raw {
			slot, err := strconv.Atoi(key)
			if err != nil {
				continue
			}
			if o, parsed := parseOffer(value); parsed {
				slots[slot] = o
			}
		}
	}
	s.loaded[p] = slots
	return slots
}

// persistOffers writes the in-memory offers back into the
// attribute in TS shape and requests a save (saveOffers).
func (s *state) persistOffers(p *game.Player) {
	slots := s.completedOffers(p)
	raw := make(map[string]any, len(slots))
	for slot, o := range slots {
		raw[strconv.Itoa(slot)] = o.serialize()
	}
	p.SetAttribute(offersAttr, raw)
	s.saveOffers(p)
}

// tradeHistory reads the history attribute as entries.
func (s *state) tradeHistory(p *game.Player) []historyEntry {
	raw, _ := p.GetAttribute(historyAttr).([]any)
	entries := make([]historyEntry, 0, len(raw))
	for _, value := range raw {
		if entry, ok := parseHistoryEntry(value); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

// setTradeHistory writes history entries back to the
// attribute (the caller saves).
func (s *state) setTradeHistory(p *game.Player, entries []historyEntry) {
	raw := make([]any, len(entries))
	for i, entry := range entries {
		raw[i] = entry.serialize()
	}
	p.SetAttribute(historyAttr, raw)
}

// --- item facts --------------------------------------------

// sellValueSource is the optional guide sell-quote
// capability (ItemDefinition.getGrandExchangeSellValue).
type sellValueSource interface {
	ItemGrandExchangeSellValue(id int) int
}

// noteIDSource is the optional note-id capability
// (ItemDefinition.getNoteId).
type noteIDSource interface {
	NoteID(id int) int
}

func shopSource(p *game.Player) game.ShopItemDefinitionSource {
	if p == nil {
		return nil
	}
	src, _ := p.ItemDefinitions().(game.ShopItemDefinitionSource)
	return src
}

// unNote is ItemDefinition.forId(id).unNote().
func unNote(p *game.Player, id int) int {
	if p != nil {
		if src := p.ItemDefinitions(); src != nil {
			return src.UnNote(id)
		}
	}
	return id
}

func itemName(p *game.Player, id int) string {
	if src := shopSource(p); src != nil {
		return src.ItemName(id)
	}
	return ""
}

func examineText(p *game.Player, id int) string {
	if id <= 0 {
		return ""
	}
	if src := shopSource(p); src != nil {
		return src.ItemExamine(id)
	}
	return ""
}

// validItem is CacheDefinitions.hasItem + a real name.
func (s *state) validItem(p *game.Player, id int) bool {
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	if defs != nil {
		if !defs.HasItem(id) {
			return false
		}
		name := defs.GetItem(id).Name
		return name != "" && name != "null"
	}
	name := itemName(p, id)
	return name != "" && name != "null"
}

// exchangeable: the unnoted definition is tradeable.
func (s *state) exchangeable(p *game.Player, id int) bool {
	if !s.validItem(p, id) || p == nil || p.ItemDefinitions() == nil {
		return false
	}
	return p.ItemDefinitions().IsTradeable(unNote(p, id))
}

func isNoted(p *game.Player, id int) bool {
	return p != nil && p.ItemDefinitions() != nil && p.ItemDefinitions().IsNoted(id)
}

func isStackable(p *game.Player, id int) bool {
	return p != nil && p.ItemDefinitions() != nil && p.ItemDefinitions().IsStackable(id)
}

// noteID is getNoteId, -1 when the source cannot answer.
func noteID(p *game.Player, id int) int {
	if p != nil {
		if src, ok := p.ItemDefinitions().(noteIDSource); ok {
			return src.NoteID(id)
		}
	}
	return -1
}

// isMembersItem is CacheDefinitions.getItem(id).isMembers.
func (s *state) isMembersItem(id int) bool {
	s.mu.Lock()
	defs := s.defs
	s.mu.Unlock()
	return defs != nil && defs.GetItem(id).IsMembers
}

// guideBuyPrice is price(): the GE quote of the unnoted
// item (store-value fallback inside the definition),
// clamped 1..MAX.
func guideBuyPrice(p *game.Player, id int) int {
	value := 0
	if src := shopSource(p); src != nil {
		value = src.ItemGrandExchangeValue(unNote(p, id))
	}
	return clampPrice(value)
}

// guideSellPrice is sellPrice(): the live low, or the buy
// price where there is no split.
func guideSellPrice(p *game.Player, id int) int {
	base := unNote(p, id)
	if p != nil {
		if src, ok := p.ItemDefinitions().(sellValueSource); ok {
			return clampPrice(src.ItemGrandExchangeSellValue(base))
		}
	}
	return guideBuyPrice(p, id)
}

func clampPrice(value int) int {
	if value < 1 {
		return 1
	}
	if value > maxInt {
		return maxInt
	}
	return value
}

// restricted: preset/untradeable/unbankable copies never
// trade (Item meta flags).
func restricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}
