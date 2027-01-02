// Prayer-recharge altar actions (objects/Altars.plugin.js,
// prayer half only: handlePrayerAltar / prayerAltar /
// prayAtChaosAltar / natureAltar / prayAtShrine).
//
// The spellbook-switching altars (Ancient, Lunar, Dark,
// Occult, Jaldraocht) are OUT — Magic follow-up, quest
// gated. The Jaldraocht altar (id 6552) falls through
// prayerAltar unhandled so the Magic follow-up can answer
// it, exactly as TS branches to handleJaldraochtAltar there.

package prayer

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Altar object ids (ObjectIdentifiers.ts, upstream
// commit bfd81e3).
const (
	// altarObjectID is the generic "Altar" loc id
	// (ObjectIds.ALTAR, ObjectIdentifiers.ts:265).
	altarObjectID = 409
	// jaldraochtAltarObjectID is the Jaldraocht pyramid
	// altar (JALDRAOCHT_ALTAR_ID, Altars.plugin.js:21;
	// ObjectIdentifiers ALTAR_30, :3447).
	jaldraochtAltarObjectID = 6552
	// chaosAltar3ObjectID is the Yanille Agility dungeon
	// trapdoor altar, which falls through
	// (ObjectIdentifiers.CHAOS_ALTAR_3, :268).
	chaosAltar3ObjectID = 412
	// kourendCastleAltarObjectID is the Kourend Castle
	// altar (KOUREND_CASTLE_ALTAR.id, Altars.plugin.js:25).
	kourendCastleAltarObjectID = 18258
)

// Diary altar locations (Altars.plugin.js:17-27, 256-267).
var (
	// eastArdougneChurchAltar is the East Ardougne church
	// altar tile (2617,3309,0).
	eastArdougneChurchAltar = game.Location{X: 2617, Y: 3309, Z: 0}
	// varrockPalaceAltar is the 1st-floor Varrock Palace
	// altar tile (3208,3494,1).
	varrockPalaceAltar = game.Location{X: 3208, Y: 3494, Z: 1}
	// kourendCastleAltar is the Kourend Castle altar tile
	// (1617,3672,2).
	kourendCastleAltar = game.Location{X: 1617, Y: 3672, Z: 2}
	// westernChaosAltar is the Western Chaos Altar tile
	// (2947,3820,0).
	westernChaosAltar = game.Location{X: 2947, Y: 3820, Z: 0}
)

// handlePrayerAltar recharges the player's Prayer at an
// altar (Altars.plugin.js:78-99): at full Prayer the full
// message is sent as a game message; otherwise the pray
// animation and recharge sound play, current Prayer is set
// to max, the drain accumulator is reset, and the SPAM
// recharge line is sent.
func (p *prayer) handlePrayerAltar(player *game.Player, fullMessage string) bool {
	if player == nil || player.Skills() == nil {
		return false
	}
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillPrayer)
	max := skills.MaxLevel(game.SkillPrayer)
	if current >= max {
		bump253(player, fullAltarPrays253)
		player.SendMessage(fullMessage)
		return true
	}
	bump253(player, altarPraysAttr253)
	add253(player, pointsRestored253, max-current)
	player.PerformAnimation(AltarAnimation, 0)
	game.SendSound(player, game.SoundPrayerRecharge)
	skills.SetCurrentLevels(game.SkillPrayer, max)
	skills.UpdateSkill(game.SkillPrayer)
	// Wiki: Prayer — praying at an altar resets the timer on
	// Prayer point draining effects (Altars.plugin.js:96).
	game.ResetPrayerDrain(player)
	p.sendSpam(player, RechargeMessage)
	return true
}

// prayerAltar handles Pray-at / Pray on an "Altar", Pray-at
// on an "Altar of Guthix", and Bask on a "Shrine of Ralos"
// (Altars.plugin.js:194-252). A dead player falls through
// (return false) so other hooks can answer; the Jaldraocht
// altar falls through to the Magic follow-up. When points
// were actually restored the three altar events fire; the
// Varrock Palace diary task fires while Smite is active
// whether or not points were restored.
func (p *prayer) prayerAltar(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	// Dead/dying guard (Altars.plugin.js:196): a dead or
	// dying player falls through so other hooks can answer.
	if hitpoints(player) <= 0 || player.IsDying() {
		return false
	}
	if event.ObjectID == jaldraochtAltarObjectID {
		return false
	}
	skills := player.Skills()
	if skills == nil {
		return false
	}
	prayerBefore := skills.CurrentLevel(game.SkillPrayer)
	handled := p.handlePrayerAltar(player, FullPrayerMessage)
	prayerAfter := skills.CurrentLevel(game.SkillPrayer)

	if prayerAfter > prayerBefore {
		location := event.Location
		p.emitEvent(AltarPrayedEventName, &AltarPrayedEvent{
			Player: player, ObjectID: event.ObjectID, Location: location,
		})
		p.emitEvent(AltarsPrayedEventName, &AltarsPrayedEvent{
			Player: player, Location: location, Restored: prayerAfter - prayerBefore,
		})
		p.emitEvent(PrayerRestoredAtAltarEventName, &PrayerRestoredAtAltarEvent{
			Player: player, ObjectID: event.ObjectID, Location: location,
			PrayerBefore: prayerBefore, PrayerAfter: prayerAfter,
		})
	}

	// Varrock hard: praying at the palace altar while Smite
	// is active, restoration or not (Altars.plugin.js:197-206).
	if handled && event.ObjectID == altarObjectID &&
		event.Location.Equals(varrockPalaceAltar) &&
		player.PrivateArea() == nil &&
		game.PrayerActive(&player.Mobile, game.PrayerSmite) {
		p.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{
			Player: player, Diary: "varrock",
			Task: "pray-at-the-altar-in-varrock-palace-with-smite-a",
		})
	}

	if prayerAfter > prayerBefore && player.PrivateArea() == nil {
		if event.ObjectID == altarObjectID && event.Location.Equals(eastArdougneChurchAltar) {
			p.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{
				Player: player, Diary: "ardougne",
				Task: "use-the-altar-in-east-ardougne-s-church",
			})
		}
		if event.ObjectID == kourendCastleAltarObjectID && event.Location.Equals(kourendCastleAltar) {
			p.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{
				Player: player, Diary: "kourend",
				Task: "pray-at-the-altar-in-kourend-castle",
			})
		}
	}

	return handled
}

// prayAtChaosAltar handles Pray-at on a "Chaos altar"
// (Altars.plugin.js:256-267): the same recharge; the
// Yanille dungeon trapdoor altar (id 412) falls through.
// The Western Chaos Altar diary task fires on a handled
// pray at its tile.
func (p *prayer) prayAtChaosAltar(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if hitpoints(player) <= 0 || player.IsDying() {
		return false
	}
	if event.ObjectID == chaosAltar3ObjectID {
		return false
	}
	handled := p.handlePrayerAltar(player, FullPrayerMessage)
	if handled && event.Location.Equals(westernChaosAltar) {
		p.emitEvent(DiaryTaskEventName, &DiaryTaskEvent{
			Player: player, Diary: "wilderness",
			Task: "pray-at-the-chaos-altar-in-western-wilderness",
		})
	}
	return handled
}

// natureAltar handles Pray-at on an "Altar of nature"
// (Altars.plugin.js:269-280): the Nature Spirit quest's
// own prayer answer is asked first; the altar's recharge
// runs only when the quest did not handle it. A dead
// player is answered here (true) so Nature Spirit's own
// Pray-at hook cannot restore. Restoring below max emits
// altar:nature.
func (p *prayer) natureAltar(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if hitpoints(player) <= 0 || player.IsDying() {
		return true
	}
	skills := player.Skills()
	if skills == nil {
		return false
	}
	before := skills.CurrentLevel(game.SkillPrayer)
	max := skills.MaxLevel(game.SkillPrayer)
	request := &NatureQuestPrayerRequest{Player: player, Handled: false}
	p.emitEvent(NatureQuestPrayerEventName, request)
	handled := request.Handled
	if !handled {
		handled = p.handlePrayerAltar(player, FullPrayerMessage)
	}
	if handled && before < max && skills.CurrentLevel(game.SkillPrayer) > before {
		p.emitEvent(AltarNatureEventName, &AltarNatureEvent{Player: player})
	}
	return handled
}

// prayAtShrine handles Pray-at on a "Shrine"
// (Altars.plugin.js:282-285): the same recharge with the
// shrine's full-Prayer line (capital P, as captured).
func (p *prayer) prayAtShrine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	return p.handlePrayerAltar(event.Player, FullPrayerPointsMessage)
}
