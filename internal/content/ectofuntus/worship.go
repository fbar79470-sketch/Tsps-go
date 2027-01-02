// Worshipping the Ectofuntus (Worship.Ectofuntus.js): a
// bucket of slime and a pot of bonemeal for four times the
// bones' burying experience and 5 ecto-tokens, held by the
// ghost disciples until claimed. One worship per click,
// the slime or bonemeal used on it too, and one worship
// per tick however many clicks queue in it.
//
// As captured upstream (rsprox recordings 375-377, 703,
// rev 229-231): ahoy_prayer with synth 2671, "You put some
// ectoplasm and bonemeal into the Ectofuntus, and worship
// it.", the bucket and pot emptied in their slots. Missing
// either, a message box. With 1000 tokens unclaimed the
// Wiki's "There isn't room to put any more in.";
// superior dragon bonemeal below 70 Prayer is passed over
// for the next pot the level can worship with.
//
// XP RESIDUAL: TS retains fractional experience in tenths
// (bat bonemeal 21.2, accumulating exactly). Go stores
// whole XP, so the grant truncates tenths/10 — bat
// bonemeal grants 21 (the prayer award precedent).
package ectofuntus

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// tokensPerWorship is the ecto-tokens one worship
	// earns (TOKENS_PER_WORSHIP).
	tokensPerWorship = 5
	// maxUnclaimedTokens caps the disciples' held tokens
	// (MAX_UNCLAIMED_TOKENS): a worship that would pass
	// it refuses.
	maxUnclaimedTokens = 1000
	// worshipSound is the worship synth (WORSHIP_SOUND).
	worshipSound = 2671
	// saveChancePerPiece is the Zealot's robes save chance
	// per worn piece (SAVE_CHANCE_PER_PIECE): one roll
	// saves both ingredients, XP and tokens still award.
	saveChancePerPiece = 0.0125
)

// registerWorship wires the worship hooks
// (Worship.Ectofuntus.js attachWorship).
func (e *ectofuntus) registerWorship(api *plugins.Api) {
	api.OnObjectInteractionNamed("Ectofuntus", map[string]plugins.ObjectInteractionHandler{
		"Worship": e.worshipClick,
	})
	noted := false
	api.OnItemOnObject(e.useOnEctofuntus, &plugins.ItemUseFilter{Noted: &noted})
}

// savesOffering rolls the Zealot's robes save (Worship
// savesOffering): worn pieces only — carried robes do not
// count — and no roll is made with none worn.
func (e *ectofuntus) savesOffering(player *game.Player) bool {
	equipment := player.Equipment()
	if equipment == nil {
		return false
	}
	worn := make(map[int]bool)
	for _, item := range equipment.Items() {
		if item.IsValid() {
			worn[item.ID()] = true
		}
	}
	pieces := 0
	for _, id := range e.tables.ZealotPieces {
		if worn[id] {
			pieces++
		}
	}
	return pieces > 0 && e.randFloat() < float64(pieces)*saveChancePerPiece
}

// worshipBonemeal picks the first bonemeal pot carried
// that the player's Prayer level can worship with
// (Worship bonemeal): the pot id and its row, or 0/nil.
func (e *ectofuntus) worshipBonemeal(player *game.Player) (int, *BonemealRow) {
	level := prayerLevel(player)
	inv := player.Inventory()
	if inv == nil {
		return 0, nil
	}
	for _, item := range inv.Items() {
		if !item.IsValid() {
			continue
		}
		row := e.tables.WorshipFor(item.ID())
		if row == nil {
			continue
		}
		need := row.Level
		if need == 0 {
			need = 1
		}
		if need <= level {
			return item.ID(), row
		}
	}
	return 0, nil
}

// worship is one worship (Worship worship): the
// one-per-tick guard, the ingredient and cap refusals as
// message boxes, then the swaps (unless the Zealot roll
// saves both), the XP, the tokens and the event. The
// guard is set only once every check has passed, so a
// refused click does not eat the tick's worship.
func (e *ectofuntus) worship(player *game.Player) bool {
	if last, ok := e.lastWorship[player]; ok && last == e.tick {
		return true
	}
	inv := player.Inventory()
	if inv == nil {
		return true
	}
	slime := inv.Contains(BucketOfSlimeID)
	potID, row := e.worshipBonemeal(player)
	if !slime && row == nil {
		e.mesbox(player, "You don't have any ectoplasm or crushed bones to put into the<br>Ectofuntus.")
		return true
	}
	if !slime {
		e.mesbox(player, "You need a bucket of ectoplasm to put into the Ectofuntus.")
		return true
	}
	if row == nil {
		e.mesbox(player, "You need a pot of crushed bones to put into the Ectofuntus.")
		return true
	}
	if e.tokens(player)+tokensPerWorship > maxUnclaimedTokens {
		e.mesbox(player, "There isn't room to put any more in.")
		return true
	}
	e.lastWorship[player] = e.tick
	if !e.savesOffering(player) {
		swap(player, BucketOfSlimeID, BucketID)
		swap(player, potID, PotID)
	}
	e.animate(player, e.tables.SeqPrayer, 0)
	e.sound(player, worshipSound, 0)
	e.spam(player, "You put some ectoplasm and bonemeal into the Ectofuntus, and worship it.")
	if player.Skills() != nil {
		// Whole XP, truncating the tenths (see the file
		// header residual).
		player.Skills().AddExperiences(game.SkillPrayer, row.XPTenths/10)
	}
	e.setTokens(player, e.tokens(player)+tokensPerWorship)
	noteWorship239(player)
	e.emitEvent(WorshippedEventName, &WorshippedEvent{Player: player, ItemID: potID})
	return true
}

// worshipClick is the Ectofuntus Worship option.
func (e *ectofuntus) worshipClick(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || e.tables == nil {
		return false
	}
	e.ensureTask()
	return e.worship(event.Player)
}

// useOnEctofuntus handles slime or bonemeal used on the
// Ectofuntus (Worship useOnEctofuntus): it worships as
// the option does.
func (e *ectofuntus) useOnEctofuntus(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || e.tables == nil {
		return
	}
	if event.ObjectID != e.tables.LocEctofuntus {
		return
	}
	if event.ItemID != BucketOfSlimeID && e.tables.WorshipFor(event.ItemID) == nil {
		return
	}
	e.ensureTask()
	event.Handled = e.worship(event.Player)
}
