package smallbatch

// Phase 211 gap fixes: storage:contents typed answers.
//
// Entrana asks storage:contents with a typed
// ContentsRequest{Player, Item, Contents []game.Item,
// Handled} and refuses the container when Handled stays
// false. LootingBag answered Contents with []graveItem196
// through reflection (a type mismatch) and never set
// Handled; StorageItems only answered the map shape's
// amount key. Every looting bag and tackle box was
// therefore refused at the Entrana ferry, empty or not.

import (
	"strings"

	"osrs-go-server/internal/game"
)

// gameItems211 converts stored rows to the []game.Item
// shape typed storage:contents askers carry.
func gameItems211(rows []graveItem196) []game.Item {
	out := make([]game.Item, 0, len(rows))
	for _, row := range rows {
		if row.id > 0 && row.amount > 0 {
			out = append(out, game.NewItem(row.id, row.amount))
		}
	}
	return out
}

// payloadItem211 reads the payload's Item field (typed
// game.Item, or a map's item entry).
func payloadItem211(payload any) (game.Item, bool) {
	raw := payloadField197(payload, "Item")
	item, ok := raw.(game.Item)
	return item, ok
}

// storageContents211 answers storage:contents for the
// StorageItems containers: when the payload Item names
// one of them, Contents and Handled are written back
// (typed and map shapes alike). The map amount answer
// the gathering skills read is kept by the caller.
func storageContents211(payload any) {
	p := payloadPlayer197(payload)
	if p == nil {
		return
	}
	item, ok := payloadItem211(payload)
	if !ok || item.ID() <= 0 {
		return
	}
	name := p.ItemName(item.ID())
	for _, container := range storageContainers197 {
		if strings.EqualFold(name, container.name) {
			setPayloadField197(payload, "Contents",
				gameItems211(storageContents197(p, container.name)))
			setPayloadField197(payload, "Handled", true)
			return
		}
	}
}

// lootingContents211 answers storage:contents for the
// looting bag: the payload Item must be the bag when it
// names one (a tackle-box ask must not be answered with
// bag contents); an unnamed ask keeps the old owned
// check.
func lootingContents211(payload any) {
	p := payloadPlayer197(payload)
	if p == nil || !lootingBagOwned198(p) {
		return
	}
	if item, ok := payloadItem211(payload); ok && item.ID() > 0 &&
		item.ID() != lootingBagClosed198 &&
		item.ID() != lootingBagOpen198 {
		return
	}
	setPayloadField197(payload, "Contents",
		gameItems211(lootingBagContents198(p)))
	setPayloadField197(payload, "Handled", true)
}
