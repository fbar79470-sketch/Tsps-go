package slayer

// Finishers (Finishers.Slayer.js): finishing items
// (data/slayer-finishers.json).
//
// Gargoyles (and the Grotesque Guardians), rockslugs, desert
// lizards and zygomites stay alive at 0 hitpoints until an
// item finishes them (used on them at or below the
// threshold). With the matching unlock (Gargoyle Smasher,
// Slug Salter, Reptile Freezer, 'Shroom Sprayer) and the item
// in the inventory, the killing hit does it on its own; a
// brine sabre kills rockslugs outright. Fungicide refills a
// spray.
//
// Deviation: TS finish() ends the monster with
// npc.setHitpoints(0). Go's death sequence starts only from
// the hit pipeline (applyHit -> beginDeath), so a direct HP
// write would leave a 0-HP monster standing. The Go finish
// instead queues a fixed-damage PendingHit (the monster's
// remaining HP, accuracy not rolled, no combat XP, protection
// prayer bypassed) from the player; the before-death hook
// sees the slayer:finished attribute and lets the death go
// ahead. The death — and its drops and Slayer credit — then
// run through the ordinary path. At 0 HP the hit is first
// raised to 1 (lethalHit): AddPendingHit drops hits on 0-HP
// targets, so the queued 1 damage is what carries it over.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	finishedAttribute = "slayer:finished"
	lastLegsAttribute = "slayer:last-legs"
)

// finisherByName maps a monster name to its finisher row.
func (s *shared) finisherByName(name string) *finisherRow {
	for i := range finisherRows {
		for _, n := range finisherRows[i].Names {
			if n == name {
				return &finisherRows[i]
			}
		}
	}
	return nil
}

// finisherFor returns the finisher row for a live NPC, or nil.
func (s *shared) finisherFor(npc *game.NPC) *finisherRow {
	if npc == nil {
		return nil
	}
	return s.finisherByName(s.npcName(npc))
}

// finisherItemIDs returns every item id that works on a
// finisher (tools + consumed + sprays + empty spray).
func finisherItemIDs(f *finisherRow) []int {
	var out []int
	out = append(out, f.Items...)
	out = append(out, f.Consumed...)
	out = append(out, f.Sprays...)
	if f.EmptySpray != 0 {
		out = append(out, f.EmptySpray)
	}
	return out
}

// carriedItem returns the item in the inventory that finishes
// this monster: { id, kind }, or nil. Tools first, then
// consumed, then sprays.
func (s *shared) carriedItem(p *game.Player, f *finisherRow) (int, string, bool) {
	if p == nil || p.Inventory() == nil {
		return 0, "", false
	}
	for _, id := range f.Items {
		if p.Inventory().Contains(id) {
			return id, "tool", true
		}
	}
	for _, id := range f.Consumed {
		if p.Inventory().Contains(id) {
			return id, "consumed", true
		}
	}
	for _, id := range f.Sprays {
		if p.Inventory().Contains(id) {
			return id, "spray", true
		}
	}
	return 0, "", false
}

// spendFinisherItem uses up what the finish costs: a consumed
// item, or a spray's charge (stepping to the next charge, then
// the empty spray).
func (s *shared) spendFinisherItem(p *game.Player, f *finisherRow, itemID int, kind string) {
	if p == nil || p.Inventory() == nil {
		return
	}
	switch kind {
	case "consumed":
		p.Inventory().DeleteNumber(itemID, 1)
	case "spray":
		slot := p.Inventory().GetSlotForItemID(itemID)
		if slot < 0 {
			return
		}
		next := f.EmptySpray
		for i, id := range f.Sprays {
			if id == itemID && i+1 < len(f.Sprays) {
				next = f.Sprays[i+1]
				break
			}
		}
		p.Inventory().SetItem(slot, game.NewItem(next, 1))
		p.Inventory().RefreshItems()
	}
}

// finishItemKind classifies a used item id for a finisher.
func finishItemKind(f *finisherRow, itemID int) string {
	for _, id := range f.Sprays {
		if id == itemID {
			return "spray"
		}
	}
	for _, id := range f.Consumed {
		if id == itemID {
			return "consumed"
		}
	}
	return "tool"
}

// finish finishes the monster with an item: spends the item,
// plays the animation, sends the message, marks it finished,
// and queues the lethal hit (see the file header).
func (s *shared) finish(p *game.Player, npc *game.NPC, f *finisherRow, itemID int, kind string) {
	s.spendFinisherItem(p, f, itemID, kind)
	if f.Animation != 0 && p != nil {
		p.PerformAnimation(f.Animation, 0)
	}
	s.message(p, f.Finished)
	npc.SetAttribute(finishedAttribute, true)
	s.lethalHit(p, npc)
}

// lethalHit queues a fixed-damage hit for the monster's
// remaining HP (see the file header). No accuracy roll, no
// combat XP, protection prayer bypassed, no hitsplat.
//
// A monster at 0 HP (kept alive by PreventDeath) cannot
// take a queued hit: AddPendingHit drops hits on 0-HP
// targets. So the hit first raises it to 1 HP and then
// lands 1 damage — the death runs through the normal path
// (beginDeath -> finisherBeforeDeath sees the finished
// attribute and lets it die -> drops, task count). The
// 1-HP window is one tick; nothing else can hit it there
// in practice, and the alternative (a direct kill) has no
// seam: beginDeath is unexported.
func (s *shared) lethalHit(p *game.Player, npc *game.NPC) {
	if p == nil || npc == nil {
		return
	}
	damage := npc.Hitpoints
	if damage <= 0 {
		// At 0 HP: raise to 1 so the queued hit is
		// accepted, then land exactly 1.
		npc.SetHitpoints(1)
		damage = 1
	}
	noAccuracy := false
	noXP := false
	hit := game.NewPendingHitConfig(&p.Mobile, &npc.Mobile, game.MeleeMethod, game.PendingHitConfig{
		Damage:                 &damage,
		RollAccuracy:           &noAccuracy,
		Experience:             &noXP,
		BypassProtectionPrayer: true,
		WithoutHitsplat:        true,
	})
	game.AddPendingHit(hit)
}

// finisherBeforeDeath is the OnNpcBeforeDeath handler: at 0
// hitpoints a finisher monster is finished by an item, the
// autokill unlock, a brine sabre, or kept alive.
func (s *shared) finisherBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	f := s.finisherFor(npc)
	if f == nil {
		return
	}
	if finished, _ := npc.GetAttribute(finishedAttribute).(bool); finished {
		return
	}
	var player *game.Player
	if combat := npc.GetCombat(); combat != nil {
		player = combat.GetKiller(false)
	}
	if player != nil {
		for _, id := range f.Weapons {
			if player.Equipment() != nil && player.Equipment().ItemAt(game.WeaponSlot).ID() == id {
				return
			}
		}
	}
	if player != nil && s.unlockBit(player, f.UnlockBit) {
		if itemID, kind, ok := s.carriedItem(player, f); ok {
			s.spendFinisherItem(player, f, itemID, kind)
			s.message(player, f.Finished)
			return
		}
	}
	event.PreventDeath = true
	if player != nil && f.LastLegs != "" {
		if lastLegs, _ := npc.GetAttribute(lastLegsAttribute).(bool); !lastLegs {
			npc.SetAttribute(lastLegsAttribute, true)
			s.message(player, f.LastLegs)
		}
	}
}

// finisherItemOnNpc handles using a finishing item on its
// monster.
func (s *shared) finisherItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Target == nil || event.Player == nil {
		return
	}
	f := s.finisherFor(event.Target)
	if f == nil {
		return
	}
	applies := false
	for _, id := range finisherItemIDs(f) {
		if id == event.ItemID {
			applies = true
			break
		}
	}
	if !applies {
		return
	}
	event.Handled = true
	player, target := event.Player, event.Target
	if event.ItemID == f.EmptySpray {
		s.message(player, f.Empty)
		return
	}
	kind := finishItemKind(f, event.ItemID)
	if target.Hitpoints > f.Threshold {
		// A bag of salt or ice cooler used too early is
		// consumed with no effect.
		if f.WastedEarly && kind == "consumed" {
			s.spendFinisherItem(player, f, event.ItemID, kind)
		}
		s.message(player, f.TooStrong)
		return
	}
	s.finish(player, target, f, event.ItemID, kind)
}

// fungicideRefill handles fungicide on a spray: a full spray
// (Finishers.Slayer.js: refill).
func (s *shared) fungicideRefill(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	hasFungicide := false
	for _, id := range ids {
		if id == fungicideItemID {
			hasFungicide = true
		}
	}
	if !hasFungicide {
		return
	}
	var zygomite *finisherRow
	for i := range finisherRows {
		if len(finisherRows[i].Sprays) > 0 {
			zygomite = &finisherRows[i]
			break
		}
	}
	if zygomite == nil {
		return
	}
	spray := 0
	for _, id := range ids {
		if id == zygomite.EmptySpray {
			spray = id
			break
		}
		for _, sprayID := range zygomite.Sprays {
			if id == sprayID {
				spray = id
				break
			}
		}
		if spray != 0 {
			break
		}
	}
	if spray == 0 || spray == zygomite.Sprays[0] {
		return
	}
	event.Handled = true
	inventory := event.Player.Inventory()
	if inventory == nil {
		return
	}
	inventory.DeleteNumber(fungicideItemID, 1)
	slot := inventory.GetSlotForItemID(spray)
	if slot >= 0 {
		inventory.SetItem(slot, game.NewItem(zygomite.Sprays[0], 1))
		inventory.RefreshItems()
	}
}

// registerFinishers wires Finishers.
func (s *shared) registerFinishers() {
	s.api.OnNpcBeforeDeath(s.finisherBeforeDeath)
	s.api.OnItemOnNpc(s.finisherItemOnNpc, nil)
	s.api.OnItemOnItem(s.fungicideRefill, nil)
}
