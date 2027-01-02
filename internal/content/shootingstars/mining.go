// Mining a crashed star (Mining.ShootingStars.js). The
// player turns to the star, and a tick later swings; each
// attempt replays the swing, the first one interval after
// it. A successful attempt gives stardust. The first
// player to mine a newly landed star discovers it: a
// message box, the jingle, and a 300-dust bonus doubling
// later successes until it counts down. The layer needs
// Mining level size x 10; each attempt first rolls the
// uncut gem table, otherwise stardust at 29% (level 1) to
// 46% (level 99), 32 Mining XP per success (16 on
// free-to-play worlds), any star size.
package shootingstars

import (
	"fmt"
	"math"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	bonusUsedUpMessage = "<col=ff3045>Your star discovery bonus has been used up."
	swingMessage       = "You swing your pick at the star."
)

// mineSession is one player's star-mining session
// (Mining.ShootingStars.js sessions values).
type mineSession struct {
	star            *starState
	pickaxe         *mining.Pickaxe
	swingTick       int64
	hasSwingTick    bool
	nextAttemptTick int64
}

// discoveryMessage is the first finder's message box
// (Mining.discoveryMessage).
func discoveryMessage(bonus int) string {
	return fmt.Sprintf("Congratulations! You were the first person to find this star! Your star dust gain will be doubled for the next %d dust you mine!", bonus)
}

// bonusLeftMessage is the bonus countdown line
// (Mining.bonusLeftMessage).
func bonusLeftMessage(left int) string {
	return fmt.Sprintf("Your star discovery bonus will grant you another %d star dust before it runs out.", left)
}

// swingAnimation is the star's swing sequence
// (Mining.swingAnimation): the pickaxe's
// human_mining_<key>_pickaxe_noreachforward, else its own
// swing.
func (s *stars) swingAnimation(pickaxe *mining.Pickaxe) int {
	if pickaxe == nil {
		return -1
	}
	if pickaxe.Key == "" {
		return pickaxe.Animation
	}
	sequence := "human_mining_" + pickaxe.Key + "_pickaxe_noreachforward"
	if id, ok := s.swingSeqs[sequence]; ok {
		if id < 0 {
			return pickaxe.Animation
		}
		return id
	}
	id, ok := s.tables.SeqID(sequence)
	if !ok {
		s.swingSeqs[sequence] = -1
		return pickaxe.Animation
	}
	s.swingSeqs[sequence] = id
	return id
}

// levelRequired is the Mining level a layer needs
// (Mining.levelRequired).
func levelRequired(star *starState) int {
	return star.size * 10
}

// dustChance is the stardust chance in percent at level:
// 29% at level 1 to 46% at level 99, the same for every
// size (Mining.dustChance).
func dustChance(level int) float64 {
	clamped := level
	if clamped < 1 {
		clamped = 1
	}
	if clamped > 99 {
		clamped = 99
	}
	return ChanceAtLevel1 + (ChanceAtLevel99-ChanceAtLevel1)*float64(clamped-1)/98
}

// stopMining ends a player's session (Mining.stop),
// resetting the animation unless told not to.
func (s *stars) stopMining(player *game.Player, resetAnimation bool) {
	if player == nil {
		return
	}
	if _, ok := s.sessions[player]; !ok {
		return
	}
	delete(s.sessions, player)
	if resetAnimation {
		player.PerformAnimation(game.ResetAnimationID, 0)
	}
}

// stopAllMiners stops everyone mining star
// (Mining.stopAll).
func (s *stars) stopAllMiners(star *starState, resetAnimation bool) {
	for player, session := range s.sessions {
		if session != nil && session.star == star {
			s.stopMining(player, resetAnimation)
		}
	}
}

// playersOf lists the players mining star
// (Mining.playersOf).
func (s *stars) playersOf(star *starState) []*game.Player {
	var players []*game.Player
	for player, session := range s.sessions {
		if session != nil && session.star == star {
			players = append(players, player)
		}
	}
	return players
}

// isMined reports whether anyone is mining star
// (Mining.isMined).
func (s *stars) isMined(star *starState) bool {
	for _, session := range s.sessions {
		if session != nil && session.star == star {
			return true
		}
	}
	return false
}

// discover is the first Mine on a newly landed star
// (Mining.discover): the discovery, before any mining.
func (s *stars) discover(player *game.Player, star *starState) {
	star.discoveredBy = player.GetDisplayName()
	star.discovered = true
	s.sendLastMined(player, star)
	s.markMined(player)
	s.setBonusDust(player, BonusDust)
	sendJingle(player, DiscoveryJingle, 0)
	mesbox(player, discoveryMessage(BonusDust))
	s.boardDiscovered(player, star)
}

// startMining starts a mining session (Mining.startMining).
func (s *stars) startMining(player *game.Player, star *starState) {
	pickaxe := s.bestPickaxe(player)
	if pickaxe == nil {
		player.SendMessage("You don't have a pickaxe which you can use.")
		return
	}
	required := levelRequired(star)
	if miningLevel(player) < required {
		player.SendMessage(fmt.Sprintf("You need a Mining level of at least %d to mine this layer.", required))
		return
	}
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	if inventory.IsFull() && inventory.GetAmount(s.tables.StardustID) <= 0 {
		inventory.Full()
		return
	}
	s.markMined(player)
	centre := starCentre(star)
	player.SetPositionToFace(&centre)
	s.sessions[player] = &mineSession{
		star:            star,
		pickaxe:         pickaxe,
		swingTick:       s.tick + 1,
		hasSwingTick:    true,
		nextAttemptTick: math.MaxInt64,
	}
	s.ensureTask()
}

// swing plays the first swing the tick after the click
// (Mining.swing): the swing line and animation, then the
// first attempt one interval on.
func (s *stars) swing(player *game.Player, session *mineSession) {
	session.hasSwingTick = false
	spam(player, swingMessage)
	player.PerformAnimation(s.swingAnimation(session.pickaxe), 0)
	s.sendTimeSinceLanded(player, session.star)
	session.nextAttemptTick = s.tick + int64(s.rollInterval(session.pickaxe))
}

// mine is the Crashed Star Mine option
// (Mining.mine).
func (s *stars) mine(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	player := event.Player
	star := s.star
	if !isLanded(star) || event.Location.X != star.x || event.Location.Y != star.y {
		return false
	}
	s.stopMining(player, false)
	if !star.discovered {
		s.discover(player, star)
		return true
	}
	// The layer timer counts this tick even if the level
	// check below fails (the Wiki, via Star.tick's poke).
	star.pokedTick = s.tick
	s.sendLastMined(player, star)
	s.startMining(player, star)
	return true
}

// countDownBonus spends one discovery-bonus dust
// (Mining.countDownBonus).
func (s *stars) countDownBonus(player *game.Player) {
	left := bonusDust(player) - 1
	s.setBonusDust(player, left)
	if left <= 0 {
		player.SendMessage(bonusUsedUpMessage)
	} else if left%BonusMessageEvery == 0 {
		player.SendMessage(bonusLeftMessage(left))
	}
}

// giveDust awards one successful attempt's stardust
// (Mining.giveDust): the minigame points, the dust, the
// ore count, the XP (raised by the prospector outfit),
// the bonus countdown and the success event the clue
// geodes and golem roll from.
func (s *stars) giveDust(player *game.Player, session *mineSession) {
	bonus := bonusDust(player) > 0
	points := 1
	if bonus {
		points = 2
	}
	award := map[string]any{"player": player, "minigame": "shooting-stars", "points": points}
	s.emitEvent("minigame:points", award)
	if awarded, ok := award["points"].(int); ok {
		points = awarded
	}
	player.Inventory().Adds(s.tables.StardustID, points)
	noteDust240(player, points)
	// Each stardust counts in tracking_ore_mined, which
	// Mining owns.
	s.emitEvent("mining:count-ore", &mining.CountOreRequest{Player: player, Amount: points})
	sendSound(player, DustSound)
	base := MiningXP
	if !s.isMembersWorld() {
		base = FreeToPlayXP
	}
	xp := &mining.XpMultiplierRequest{Player: player, Multiplier: 1}
	s.emitEvent("mining:xp-multiplier", xp)
	player.Skills().AddExperiences(game.SkillMining, int(float64(base)*xp.Multiplier))
	if bonus {
		s.countDownBonus(player)
	}
	success := &mining.SuccessEvent{
		Player:   player,
		Skill:    game.SkillMining,
		PetBase:  PetBase,
		ItemID:   s.tables.StardustID,
		Location: game.Location{X: session.star.x, Y: session.star.y, Z: session.star.z},
	}
	if session.pickaxe != nil {
		success.PickaxeID = session.pickaxe.ID
	}
	if session.star.object != nil {
		success.ObjectID = session.star.object.ID()
	}
	s.emitEvent("mining:success", success)
}

// attempt rolls one mining attempt (Mining.attempt): the
// gem table first, then the stardust roll.
func (s *stars) attempt(player *game.Player, session *mineSession) {
	player.PerformAnimation(s.swingAnimation(session.pickaxe), 0)
	if s.rollGemTable(player) {
		return
	}
	if s.roll()*100 < dustChance(s.rollMiningLevel(player)) {
		s.giveDust(player, session)
	}
}

// stillMining reports whether a session may continue
// (Mining.stillMining): registered, alive, the same star
// still landed, standing still beside it, still able to
// mine this layer. The movement check also reads
// IsMoving: global tasks precede player turns, so the
// last step may have drained the route (the Go mining
// stillMining shape).
func (s *stars) stillMining(player *game.Player, session *mineSession) bool {
	if player == nil || session == nil || player.Skills() == nil {
		return false
	}
	star := session.star
	if !player.IsRegistered() || player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return false
	}
	if s.star != star || !isLanded(star) {
		return false
	}
	if movement := player.MovementQueue(); movement != nil && (movement.Size() > 0 || movement.IsMoving()) {
		return false
	}
	if player.ForceMovement() != nil {
		return false
	}
	if !isNextToStar(player, star) {
		return false
	}
	pickaxe := s.bestPickaxe(player)
	if pickaxe == nil || miningLevel(player) < levelRequired(star) {
		return false
	}
	session.pickaxe = pickaxe
	return true
}

// miningTick runs one tick for everyone mining the star
// (Mining.tick).
func (s *stars) miningTick() {
	for player, session := range s.sessions {
		if !s.stillMining(player, session) {
			s.stopMining(player, true)
			continue
		}
		inventory := player.Inventory()
		if inventory == nil {
			s.stopMining(player, true)
			continue
		}
		if inventory.IsFull() && inventory.GetAmount(s.tables.StardustID) <= 0 {
			inventory.Full()
			s.stopMining(player, true)
			continue
		}
		if session.hasSwingTick {
			if s.tick >= session.swingTick {
				s.swing(player, session)
			}
			continue
		}
		if s.tick < session.nextAttemptTick {
			continue
		}
		session.nextAttemptTick = s.tick + int64(s.rollInterval(session.pickaxe))
		s.attempt(player, session)
	}
}

// forget drops a player's session (Mining.forget, on
// disconnect; logout and death take the same path).
func (s *stars) forget(player *game.Player) {
	s.stopMining(player, false)
	delete(s.pendingSings, player)
}

// prospect is the Crashed Star Prospect option
// (Prospect.prospect): the sound, the time varbit and
// the message box.
func (s *stars) prospect(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	player := event.Player
	star := s.star
	if !isLanded(star) || event.Location.X != star.x || event.Location.Y != star.y {
		return false
	}
	centre := starCentre(star)
	player.SetPositionToFace(&centre)
	sendSound(player, ProspectSound)
	s.sendTimeSinceLanded(player, star)
	mesbox(player, prospectText(star))
	return true
}

// prospectText is the Prospect message box text
// (Prospect.prospectText).
func prospectText(star *starState) string {
	goal := "the next layer"
	if star.size <= 1 {
		goal = "the core"
	}
	return fmt.Sprintf("This is a size-%d star. A Mining level of at least %d is required to mine this layer. It has been mined %d%% of the way to %s.",
		star.size, star.size*10, star.percent, goal)
}
