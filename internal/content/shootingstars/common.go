// What the Shooting Stars units share
// (Common.ShootingStars.js): the persisted varbit state
// (bonus dust, mined, trader met), the star locators, the
// random-event denial, and the Mining queries the mining
// loop asks (level boost, best pickaxe, roll interval).
package shootingstars

import (
	"math"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// minutesToTicks converts minutes to ticks
// (Common.minutesToTicks): at least one tick.
func minutesToTicks(minutes float64) int {
	ticks := int(math.Round(minutes * TicksPerMinute))
	if ticks < 1 {
		return 1
	}
	return ticks
}

// locateStar answers "shooting-stars:current"
// (Common.locateStar): a tile beside the star that is
// down, or no answer while none is.
func (s *stars) locateStar(payload any) {
	star := s.star
	if star == nil || star.gone {
		return
	}
	tile := [3]int{star.x - 1, star.y, star.z}
	switch request := payload.(type) {
	case *CurrentRequest:
		if request != nil {
			request.Tile = &tile
		}
	case map[string]any:
		request["tile"] = []int{tile[0], tile[1], tile[2]}
	}
}

// isNextToStar reports whether the player stands beside
// the star's 2x2 footprint (Common.isNextToStar).
func isNextToStar(player *game.Player, star *starState) bool {
	if player == nil || star == nil {
		return false
	}
	at := player.Location()
	dx := at.X - star.x
	dy := at.Y - star.y
	return at.Z == star.z && dx >= -1 && dx <= 2 && dy >= -1 && dy <= 2
}

// denyRandomEvents answers "random-events:eligibility"
// (Common.denyRandomEvents): no random events near a
// landed star, on its plane only.
func (s *stars) denyRandomEvents(payload any) {
	star := s.star
	if star == nil || star.gone || star.landingTicks > 0 {
		return
	}
	player := eventPlayer(payload)
	if player == nil {
		return
	}
	at := player.Location()
	if at.Z != star.z || abs(at.X-star.x) > RandomEventRadius || abs(at.Y-star.y) > RandomEventRadius {
		return
	}
	denied := false
	switch request := payload.(type) {
	case *EligibilityRequest:
		if request != nil {
			request.Allowed = &denied
		}
	case map[string]any:
		request["allowed"] = false
	}
}

// abs is Math.abs for ints.
func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// starCentre is the star's centre tile (Common.starCentre).
func starCentre(star *starState) game.Location {
	return game.Location{X: star.x + 1, Y: star.y + 1, Z: star.z}
}

// playersNear lists the players within radius of the
// star's south-west tile on its plane (Common.playersNear).
func (s *stars) playersNear(star *starState, radius int) []*game.Player {
	if star == nil {
		return nil
	}
	var near []*game.Player
	for _, player := range s.players() {
		if player == nil {
			continue
		}
		at := player.Location()
		if at.Z == star.z && abs(at.X-star.x) <= radius && abs(at.Y-star.y) <= radius {
			near = append(near, player)
		}
	}
	return near
}

// areaSound plays one area sound at the star
// (Common.areaSound).
func areaSound(star *starState, soundID, radius int) {
	if star == nil {
		return
	}
	game.PlayAreaSound(game.PlayAreaSoundOptions{
		SoundID: soundID,
		X:       star.x,
		Y:       star.y,
		Level:   star.z,
		Radius:  radius,
	})
}

// bonusDust reads the player's discovery bonus
// (Common.bonusDust).
func bonusDust(player *game.Player) int {
	value := attributeInt(player, BonusDustAttribute)
	if value > 0 {
		return value
	}
	return 0
}

// setBonusDust writes the discovery bonus and its varbit
// (Common.setBonusDust): a spent bonus clears the
// attribute.
func (s *stars) setBonusDust(player *game.Player, value int) {
	if player == nil {
		return
	}
	if value > 0 {
		player.SetAttribute(BonusDustAttribute, value)
	} else {
		player.SetAttribute(BonusDustAttribute, nil)
	}
	if s.tablesOK() {
		sendVarbit(player, s.tables.BonusDustVarbit, max(0, value))
	}
}

// markMined records that the player has mined a star
// (Common.markMined).
func (s *stars) markMined(player *game.Player) {
	if player == nil || attributeBool(player, MinedAttribute) {
		return
	}
	player.SetAttribute(MinedAttribute, true)
	if s.tablesOK() {
		sendVarbit(player, s.tables.MinedVarbit, 1)
	}
}

// hasMined reports whether the player has mined a star
// (Common.hasMined).
func hasMined(player *game.Player) bool {
	return attributeBool(player, MinedAttribute)
}

// markTraderMet records Dusuri's met state, which turns
// her into the 2op form with Trade (Common.markTraderMet).
func (s *stars) markTraderMet(player *game.Player) {
	if player == nil {
		return
	}
	player.SetAttribute(TraderMetAttribute, true)
	if s.tablesOK() {
		sendVarbit(player, s.tables.TraderMetVarbit, 1)
	}
}

// hasMetTrader reports Dusuri's met state
// (Common.hasMetTrader).
func hasMetTrader(player *game.Player) bool {
	return attributeBool(player, TraderMetAttribute)
}

// sendTimeSinceLanded sends star_time_since_landed: the
// ticks since the star landed (Common.sendTimeSinceLanded).
func (s *stars) sendTimeSinceLanded(player *game.Player, star *starState) {
	if player == nil || star == nil || !s.tablesOK() {
		return
	}
	ticks := s.tick - star.landedTick
	if ticks < 0 {
		ticks = 0
	}
	if ticks > MaxTimeSinceLanded {
		ticks = MaxTimeSinceLanded
	}
	sendVarbit(player, s.tables.TimeSinceLandedVarbit, int(ticks))
}

// sendLastMined sends star_last_mined_size and the time
// since landed (Common.sendLastMined).
func (s *stars) sendLastMined(player *game.Player, star *starState) {
	if player == nil || star == nil || !s.tablesOK() {
		return
	}
	sendVarbit(player, s.tables.LastMinedSizeVarbit, star.size)
	s.sendTimeSinceLanded(player, star)
}

// restoreVarbits re-sends the persisted varbits on login
// (Common.restoreVarbits; varps are cleared on logout).
func (s *stars) restoreVarbits(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	player := event.Player
	if hasMined(player) {
		sendVarbit(player, s.tables.MinedVarbit, 1)
	}
	if hasMetTrader(player) {
		sendVarbit(player, s.tables.TraderMetVarbit, 1)
	}
	if bonus := bonusDust(player); bonus > 0 {
		sendVarbit(player, s.tables.BonusDustVarbit, bonus)
	}
}

// rollMiningLevel is the Mining level for success rolls:
// the visible level plus invisible boosts
// ("mining:level-boost") (Common.rollMiningLevel).
func (s *stars) rollMiningLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	request := &mining.LevelBoostRequest{Player: player}
	s.emitEvent("mining:level-boost", request)
	boost := request.Boost
	if boost < 0 {
		boost = 0
	}
	return player.Skills().CurrentLevel(game.SkillMining) + boost
}

// bestPickaxe asks the Mining plugin for the best pickaxe
// the player can use ("mining:best-pickaxe")
// (Common.bestPickaxe).
func (s *stars) bestPickaxe(player *game.Player) *mining.Pickaxe {
	if player == nil {
		return nil
	}
	request := &mining.BestPickaxeRequest{Player: player}
	s.emitEvent("mining:best-pickaxe", request)
	return request.Pickaxe
}

// rollInterval asks the Mining plugin for the ticks to
// the pickaxe's next attempt ("mining:roll-interval";
// dragon-tier pickaxes sometimes roll early), falling
// back to the pickaxe's own interval (Common.rollInterval).
func (s *stars) rollInterval(pickaxe *mining.Pickaxe) int {
	if pickaxe == nil {
		return 1
	}
	request := &mining.RollIntervalRequest{Pickaxe: pickaxe}
	s.emitEvent("mining:roll-interval", request)
	if request.Ticks != nil {
		return *request.Ticks
	}
	return pickaxe.AttemptIntervalTicks
}

// miningLevel reads the player's visible Mining level.
func miningLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillMining)
}
