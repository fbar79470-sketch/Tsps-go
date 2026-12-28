// The libation bowl at the Teomat (LibationBowl.RalosRise.js):
//
//   - Fill (the empty bowl): a jug of blessed wine, or
//     blessed sunfire wine, gives the bowl 400 charges
//     (varbit varlamore_prayer_winequant) and its kind
//     (varlamore_prayer_winetype 0 or 1), leaving an empty
//     jug; the bowl then sacrifices on its own, first
//     sacrifice 4 ticks later.
//   - Sacrifice (the filled bowl): up to 100 shards an
//     action, one charge each, for 5 Prayer experience a
//     shard (6 with sunfire wine) and 2 Prayer points an
//     action. It repeats every 4 ticks; each click
//     sacrifices at once, at most once a tick. The
//     Zealot's robes save each shard on its own roll, not
//     the charges. When the bowl runs dry a blessed jug
//     carried refills it on the same tick.
//   - Check: the charges left.
//   - Soul shards: up to 100 an action at 5.5 experience
//     each (truncated to whole XP, residual (b)), with no
//     Prayer points, charges or Zealot's robes. Sacrifice
//     takes them when there are no blessed bone shards to
//     burn the wine on, Fill does when there is no blessed
//     jug, as does using them on the bowl. One kind of
//     shard an action loop.
//
// The bowl is a multiloc on the charge varbit: empty
// (Fill) at 0, full (Sacrifice, Check) above; option
// routing rides the definition Store's ObjectForPlayer in
// production, and the charge/kind are persisted attributes
// resent at login.
package ralosrise

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// The bowl's persisted attributes (LibationBowl
// CHARGE_ATTRIBUTE / WINE_TYPE_ATTRIBUTE).
const (
	ChargeAttribute   = "libation-bowl:charge"
	WineTypeAttribute = "libation-bowl:wine-type"
)

// fillBoxOwner is the objectbox Fill opens, which the next
// sacrifice closes (TS FILL_BOX): a package-level token
// compared by identity.
var fillBoxOwner = &struct{}{}

// offerKind is the shard kind one bowl loop offers: one
// kind per loop (TS keepSacrificing's offer).
type offerKind int

const (
	offerBlessed offerKind = iota
	offerSoul
)

// bowlSession is one player's active sacrificing loop (the
// TS keepSacrificing Task, retained in the sessions
// WeakMap): the offer kind, the elapsed-tick counter and
// interval, the tile the loop started on, and the
// level-up pause flag. It is the player's current skill
// action: Cancel stops it, so a walk or click stops the
// loop.
type bowlSession struct {
	owner         *ralos
	kind          offerKind
	interval      int
	elapsed       int
	startLocation game.Location
	levelUpPaused bool
}

// SetLevelUpPaused implements skillactions.Session.
func (s *bowlSession) SetLevelUpPaused(paused bool) { s.levelUpPaused = paused }

// Cancel stops the sacrificing for player.
func (s *bowlSession) Cancel(player *game.Player) {
	if s == nil || s.owner == nil {
		return
	}
	s.owner.stopSacrificing(player)
}

// charge reads the bowl's charges (TS charge).
func charge(player *game.Player) int { return attributeInt(player, ChargeAttribute) }

// wineType reads the bowl's wine kind (TS wineType).
func wineType(player *game.Player) int { return attributeInt(player, WineTypeAttribute) }

// setBowl writes the bowl's charges and kind and sends
// both varbits (TS setBowl).
func (r *ralos) setBowl(player *game.Player, amount, kind int) {
	if r == nil || r.tables == nil || player == nil {
		return
	}
	player.SetAttribute(ChargeAttribute, amount)
	player.SetAttribute(WineTypeAttribute, kind)
	game.SendVarbit(player, r.tables.ChargeVarbit, amount)
	game.SendVarbit(player, r.tables.WineTypeVarbit, kind)
}

// blessedJug finds the first blessed jug carried, in slot
// order (TS blessedJug): its slot and wine, or nil.
func (r *ralos) blessedJug(player *game.Player) (slot int, wine *BowlWine, found bool) {
	if r == nil || r.tables == nil || player == nil || player.Inventory() == nil {
		return 0, nil, false
	}
	for slot, item := range player.Inventory().Items() {
		if !item.IsValid() {
			continue
		}
		for i := range r.tables.BowlWines {
			if r.tables.BowlWines[i].ID == item.ID() {
				return slot, &r.tables.BowlWines[i], true
			}
		}
	}
	return 0, nil, false
}

// pour pours the jug in slot into the bowl, leaving the
// empty jug there and setting 400 charges of its kind
// absolutely (TS pour).
func (r *ralos) pour(player *game.Player, slot int, wine *BowlWine) {
	inventory := player.Inventory()
	inventory.SetItem(slot, game.NewItem(r.tables.EmptyJugID, 1))
	inventory.RefreshItems()
	r.setBowl(player, ChargePerJug, wine.Type)
}

// refusal reports why the bowl can't take an offering now
// (TS refusal): the message key, or false when it can. The
// shards check precedes the Prayer-points check; the
// continuing form names the continue line.
func (r *ralos) refusal(player *game.Player, continuing bool) (string, bool) {
	if player.Inventory().GetAmount(r.tables.ShardID) <= 0 {
		return "noShards", true
	}
	if prayerPoints(player) < PrayerPerAction {
		if continuing {
			return "noPrayerToContinue", true
		}
		return "noPrayer", true
	}
	return "", false
}

// savedShards counts the shards of count the Zealot's
// robes keep: each rolls on its own (TS savedShards). No
// robes, no rolls.
func (r *ralos) savedShards(player *game.Player, count int) int {
	chance := float64(r.zealotPieces(player)) * ZealotChancePerPiece
	if chance <= 0 {
		return 0
	}
	saved := 0
	for i := 0; i < count; i++ {
		if r.roll() < chance {
			saved++
		}
	}
	return saved
}

// offered shows what every offering shows (TS offered):
// the fill's box closes, the experience lands first (a
// level-up pop-up resets the animation, and this one still
// plays over it), then the animation and sound.
func (r *ralos) offered(player *game.Player, experience int) {
	closeChatboxFor(player, fillBoxOwner)
	if player.Skills() != nil {
		player.Skills().AddExperiences(game.SkillPrayer, experience)
	}
	player.PerformAnimation(r.tables.SeqSacrifice, 0)
	game.SendSound(player, game.NewSound(SacrificeSound, 1, 0, 0))
}

// sacrifice makes one blessed-shard offering (TS
// sacrifice). It returns whether the bowl can go on:
// false once the shards, the Prayer points or the wine
// have run out (with their message box), or the bowl is
// empty (silently, before the refusals).
func (r *ralos) sacrifice(player *game.Player) bool {
	left := charge(player)
	if left <= 0 {
		return false
	}
	if key, refused := r.refusal(player, false); refused {
		messageBox(player, text(key, nil))
		return false
	}
	r.lastSacrifice[player] = r.currentCycle()
	inventory := player.Inventory()
	count := min(ShardsPerAction, inventory.GetAmount(r.tables.ShardID), left)
	used := count - r.savedShards(player, count)
	if used > 0 {
		inventory.DeleteNumber(r.tables.ShardID, used)
	}
	r.setBowl(player, left-count, wineType(player))
	wine := r.tables.WineForType(wineType(player))
	if player.Skills() != nil {
		player.Skills().DecreaseCurrentLevel(game.SkillPrayer, PrayerPerAction, 0)
	}
	r.offered(player, count*wine.XPPerShard)
	return r.afterSacrifice(player)
}

// afterSacrifice is what follows an offering (TS
// afterSacrifice): the Prayer and shards checks first,
// then a refill from a carried jug when the bowl ran dry,
// on the same tick.
func (r *ralos) afterSacrifice(player *game.Player) bool {
	if key, refused := r.refusal(player, true); refused {
		messageBox(player, text(key, nil))
		return false
	}
	if charge(player) > 0 {
		return true
	}
	slot, wine, found := r.blessedJug(player)
	if !found {
		messageBox(player, text("outOfWine", nil))
		return false
	}
	r.pour(player, slot, wine)
	spam(player, text("refill", nil))
	game.SendSound(player, game.NewSound(RefillSound, 1, 0, 0))
	return true
}

// sacrificeSoulShards makes one soul-shard offering (TS
// sacrificeSoulShards): up to 100 at 5.5 XP each, no
// Prayer points, charges or robes. False once they have
// run out, with its message box.
func (r *ralos) sacrificeSoulShards(player *game.Player) bool {
	inventory := player.Inventory()
	held := inventory.GetAmount(r.tables.SoulShardID)
	if held <= 0 {
		messageBox(player, text("noSoulShards", nil))
		return false
	}
	r.lastSacrifice[player] = r.currentCycle()
	count := min(ShardsPerAction, held)
	inventory.DeleteNumber(r.tables.SoulShardID, count)
	r.offered(player, count*SoulXPPerShardTenths/10)
	if inventory.GetAmount(r.tables.SoulShardID) > 0 {
		return true
	}
	messageBox(player, text("noSoulShards", nil))
	return false
}

// offeringKind picks what Sacrifice offers (TS offering):
// the blessed bone shards while the bowl has wine for
// them, else the soul shards.
func (r *ralos) offeringKind(player *game.Player) offerKind {
	inventory := player.Inventory()
	blessed := charge(player) > 0 && inventory.GetAmount(r.tables.ShardID) > 0
	if !blessed && inventory.GetAmount(r.tables.SoulShardID) > 0 {
		return offerSoul
	}
	return offerBlessed
}

// offer makes one offering of kind (the loop's offer).
func (r *ralos) offer(player *game.Player, kind offerKind) bool {
	if kind == offerSoul {
		return r.sacrificeSoulShards(player)
	}
	return r.sacrifice(player)
}

// stopSacrificing ends a player's bowl loop (TS
// stopSacrificing). A session owning the skill slot
// clears it and resets the animation.
func (r *ralos) stopSacrificing(player *game.Player) {
	if r == nil || player == nil {
		return
	}
	sess, ok := r.bowlSessions[player]
	if !ok {
		return
	}
	delete(r.bowlSessions, player)
	if player.GetSkill() == sess {
		player.SetSkill(nil)
		if player.IsRegistered() {
			player.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
}

// keepSacrificing registers the bowl loop for kind (TS
// keepSacrificing): the interval is read once through
// "skills:action-interval" (Prayer, "libation"), the
// session becomes the player's skill action, and the
// global task offers every interval ticks.
func (r *ralos) keepSacrificing(player *game.Player, kind offerKind) {
	r.stopSacrificing(player)
	if player.Skills() != nil {
		player.Skills().StopSkillable()
	}
	interval := skillactions.ActionInterval(r.emitEvent, player, game.SkillPrayer, "libation", BowlIntervalTicks, 0)
	sess := &bowlSession{
		owner:         r,
		kind:          kind,
		interval:      interval,
		startLocation: player.Location(),
	}
	r.bowlSessions[player] = sess
	player.SetSkill(sess)
	r.ensureTask()
}

// startSacrificing starts kind now — at most once a tick —
// and every few ticks after (TS startSacrificing). The
// loop registers before the offering, so its first
// level-up can pause it too.
func (r *ralos) startSacrificing(player *game.Player, kind offerKind) {
	r.stopSacrificing(player)
	r.keepSacrificing(player, kind)
	if last, seen := r.lastSacrifice[player]; seen && last == r.currentCycle() {
		return
	}
	if !r.offer(player, kind) {
		r.stopSacrificing(player)
	}
}

// levelTooLow gates the bowl on Prayer 30 (TS levelTooLow):
// the chat line, no box. Check is ungated.
func (r *ralos) levelTooLow(player *game.Player) bool {
	if prayerLevel(player) >= BowlLevel {
		return false
	}
	player.SendMessage(text("bowlLevel", map[string]any{"level": BowlLevel}))
	return true
}

// sacrificeOption is the bowl's Sacrifice action (TS
// sacrificeOption).
func (r *ralos) sacrificeOption(event *plugins.ObjectInteractionEvent) bool {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if r.levelTooLow(player) {
		return true
	}
	r.startSacrificing(player, r.offeringKind(player))
	return true
}

// useOnBowl is soul shards used on the bowl, full or empty
// (TS useOnBowl): other items and objects pass through;
// the use is handled even when the level gate refuses.
func (r *ralos) useOnBowl(event *plugins.ItemOnObjectEvent) {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return
	}
	if event.Handled || event.ItemID != r.tables.SoulShardID || !r.tables.BowlLocs[event.ObjectID] {
		return
	}
	event.Handled = true
	if !r.levelTooLow(event.Player) {
		r.startSacrificing(event.Player, offerSoul)
	}
}

// fill is the bowl's Fill action (TS fill): pour the first
// blessed jug, show its box, and start sacrificing 4
// ticks later — unless a refusal applies now, in which
// case the bowl just stays filled silently. With no
// blessed jug but soul shards carried, Fill sacrifices
// them instead.
func (r *ralos) fill(event *plugins.ObjectInteractionEvent) bool {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if r.levelTooLow(player) {
		return true
	}
	slot, wine, found := r.blessedJug(player)
	if !found && player.Inventory().GetAmount(r.tables.SoulShardID) > 0 {
		r.startSacrificing(player, offerSoul)
		return true
	}
	if !found {
		messageBox(player, text("noWineToFill", nil))
		return true
	}
	r.pour(player, slot, wine)
	player.PerformAnimation(r.tables.SeqFill, 0)
	game.SendSound(player, game.NewSound(FillSound, 1, 0, 0))
	itemBox(player, wine.ID, wine.Fill, fillBoxOwner)
	r.stopSacrificing(player)
	if _, refused := r.refusal(player, false); !refused {
		r.keepSacrificing(player, offerBlessed)
	}
	return true
}

// check is the bowl's Check action (TS check): the charges
// left, in the bowl wine's name. Ungated.
func (r *ralos) check(event *plugins.ObjectInteractionEvent) bool {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	wine := r.tables.WineForType(wineType(player))
	player.SendMessage(text("check", map[string]any{"wine": wine.Name, "count": charge(player)}))
	return true
}

// login resends the bowl varbits (TS login): they are the
// client's only record of the bowl. An empty, never-filled
// bowl sends nothing.
func (r *ralos) login(event *plugins.PlayerLoginEvent) {
	if r == nil || r.tables == nil || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if charge(player) > 0 || wineType(player) > 0 {
		r.setBowl(player, charge(player), wineType(player))
	}
}

// pauseSacrificing holds the bowl loop through a level-up
// pop-up (TS pauseSacrificing, via SkillActions
// pauseForLevelUp). No emitter exists in Go yet
// (residual (a)); registered anyway, exactly as TS does.
func (r *ralos) pauseSacrificing(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil {
		return
	}
	sessions := make(map[*game.Player]skillactions.Session, len(r.bowlSessions))
	for player, sess := range r.bowlSessions {
		sessions[player] = sess
	}
	skillactions.PauseForLevelUp(event, sessions, func(player *game.Player) {
		r.stopSacrificing(player)
	}, nil)
}
