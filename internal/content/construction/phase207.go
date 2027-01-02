package construction

import (
	"osrs-go-server/internal/game"
)

// Phase 207 gap fix: construction:costume-retrieve had
// no answerer, so Diango's HolidayRewards reclaim did
// not see a holiday item stored in the costume room and
// handed out a free duplicate. Construction answers
// from the costume-room storage that already landed:
// inspect counts the item family across hotspots;
// retrieve removes one stored family item and gives the
// output item instead.

// costumeRetrieve207 answers
// "construction:costume-retrieve" {player, itemIds,
// outputId, mode, count, taken}.
func (s *shared) costumeRetrieve207(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := req["player"].(*game.Player)
	if p == nil {
		return
	}
	family := costumeFamily207(req["itemIds"])
	if len(family) == 0 {
		return
	}
	count := 0
	for _, hotspot := range costumeHotspots {
		stored := costumeStored(p, hotspot)
		for _, id := range family {
			count += stored[id]
		}
	}
	req["count"] = count
	mode, _ := req["mode"].(string)
	if mode != "retrieve" || count == 0 {
		return
	}
	outputID := numInt(req["outputId"])
	if outputID <= 0 {
		outputID = family[0]
	}
	if p.Inventory().GetAddableAmount(game.NewItem(outputID, 1)) != 1 {
		return
	}
	for _, hotspot := range costumeHotspots {
		stored := costumeStored(p, hotspot)
		for _, id := range family {
			if stored[id] <= 0 {
				continue
			}
			stored[id]--
			if stored[id] == 0 {
				delete(stored, id)
			}
			setCostumeStored(p, hotspot, stored)
			p.Inventory().Adds(outputID, 1)
			p.Inventory().RefreshItems()
			req["count"] = count - 1
			req["taken"] = true
			return
		}
	}
}

// costumeFamily207 reads an item-id family in the shapes
// askers send ([]int, []any of numbers).
func costumeFamily207(value any) []int {
	switch ids := value.(type) {
	case []int:
		return ids
	case []any:
		out := make([]int, 0, len(ids))
		for _, id := range ids {
			if n := numInt(id); n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}
