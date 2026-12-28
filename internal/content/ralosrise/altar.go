// The exposed altar at the summit of Ralos' Rise
// (ExposedAltar.RalosRise.js): Bless turns every jug of
// wine or sunfire wine and every bone with a blessed form
// in the inventory into its blessed version at once, for
// no experience. It needs 30 Prayer, and superior dragon
// bones their own 70. Noted bones are left alone (their
// ids are not in the blessable map).
package ralosrise

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// blessing is one queued altar swap: the inventory slot,
// the blessed item id, and the amount the slot holds.
type blessing struct {
	slot    int
	blessed int
	amount  int
}

// blessings scans the inventory for what the altar
// blesses, by kind, and the highest level a held-back bone
// needed (ExposedAltar blessings): a blessable item above
// the player's Prayer level is held back and raises held.
func (r *ralos) blessings(player *game.Player) (wine, bones []blessing, held int) {
	if r == nil || r.tables == nil || player == nil || player.Inventory() == nil {
		return nil, nil, 0
	}
	level := prayerLevel(player)
	for slot, item := range player.Inventory().Items() {
		if !item.IsValid() || item.ID() < 0 {
			continue
		}
		row, ok := r.tables.BlessableFor(item.ID())
		if !ok {
			continue
		}
		if row.Level > level {
			if row.Level > held {
				held = row.Level
			}
			continue
		}
		entry := blessing{slot: slot, blessed: row.Blessed, amount: item.Amount()}
		if row.Wine {
			wine = append(wine, entry)
		} else {
			bones = append(bones, entry)
		}
	}
	return wine, bones, held
}

// bless is the Exposed altar's Bless action
// (ExposedAltar bless): the Prayer-30 gate precedes
// nothing-to-bless; each queued slot swaps in place with
// its amount preserved, one refresh; the animation and
// sound play; the wine line precedes the bones line. The
// interaction is always claimed.
func (r *ralos) bless(event *plugins.ObjectInteractionEvent) bool {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if prayerLevel(player) < AltarLevel {
		messageBox(player, text("altarLevel", map[string]any{"level": AltarLevel}))
		return true
	}
	wine, bones, held := r.blessings(player)
	if len(wine) == 0 && len(bones) == 0 {
		if held > 0 {
			messageBox(player, text("superiorLevel", map[string]any{"level": held}))
		} else {
			messageBox(player, text("nothingToBless", nil))
		}
		return true
	}
	inventory := player.Inventory()
	for _, entry := range append(wine, bones...) {
		inventory.SetItem(entry.slot, game.NewItem(entry.blessed, entry.amount))
	}
	inventory.RefreshItems()
	player.PerformAnimation(r.tables.SeqBless, 0)
	game.SendSound(player, game.NewSound(AltarSound, 1, 0, 0))
	count := func(entries []blessing) int {
		total := 0
		for _, entry := range entries {
			total += entry.amount
		}
		return total
	}
	if len(wine) > 0 {
		player.SendMessage(text("blessWine", map[string]any{"count": count(wine)}))
	}
	if len(bones) > 0 {
		player.SendMessage(text("blessBones", map[string]any{"count": count(bones)}))
	}
	return true
}
