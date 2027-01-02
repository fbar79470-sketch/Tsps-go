package duelarena

// Phase 241 gap fix: Duel Arena scoreboard.
//
// The legacy record lived only on the hospital scoreboard
// object, ranked/unranked losses were never derived from
// participation, and Arena Reward Points were spent in the
// reward shop with no lifetime record. ::duel /
// duel-arena:scoreboard now report the standing anywhere,
// and ranked-match point grants count their capped amount
// into a persisted lifetime total shop spending cannot
// erase (shop currency credits/refunds count nothing).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const rewardPointsEarnedAttr241 = "pvp-arena:reward-points-earned"

// noteRewardPointsEarned241 records ranked-match points
// actually granted (already capped by the caller).
func noteRewardPointsEarned241(p *game.Player, granted int) {
	if p == nil || granted <= 0 {
		return
	}
	attrAdd(p, rewardPointsEarnedAttr241, granted)
}

// grantMatchPoints241 grants ranked-match points and counts
// the capped delta lifetime.
func (s *state) grantMatchPoints241(p *game.Player, amount int) {
	before := s.pointsOf(p)
	noteRewardPointsEarned241(p, s.addPoints(p, amount)-before)
}

// scoreboard241 is the scoreboard snapshot: legacy,
// unranked and ranked records (losses derived from
// participation), rank and title, reward points carried
// and earned lifetime, and the win streak. Read-only.
func (s *state) scoreboard241(p *game.Player) map[string]any {
	board := map[string]any{
		"legacyWins": 0, "legacyLosses": 0, "legacyDuels": 0,
		"unrankedWins": 0, "unrankedParticipation": 0,
		"unrankedLosses": 0,
		"rankedWins":     0, "rankedParticipation": 0,
		"rankedLosses": 0,
		"rank":         0, "rankTitle": "",
		"rewardPoints": 0, "rewardPointsCap": rankedData.pointsCap,
		"rewardPointsEarned": 0, "winStreak": 0,
	}
	if p == nil {
		return board
	}
	legacyWins := attrNumber(p, legacyWinsAttr)
	legacyLosses := attrNumber(p, legacyLossesAttr)
	board["legacyWins"] = legacyWins
	board["legacyLosses"] = legacyLosses
	board["legacyDuels"] = legacyWins + legacyLosses
	unrankedWins := attrNumber(p, winsAttr)
	unrankedPlayed := attrNumber(p, participationAttr)
	board["unrankedWins"] = unrankedWins
	board["unrankedParticipation"] = unrankedPlayed
	board["unrankedLosses"] = max(0, unrankedPlayed-unrankedWins)
	rankedWins := attrNumber(p, rankedWinsAttr)
	rankedPlayed := attrNumber(p, rankedParticipationAttr)
	board["rankedWins"] = rankedWins
	board["rankedParticipation"] = rankedPlayed
	board["rankedLosses"] = max(0, rankedPlayed-rankedWins)
	rank := s.rankOf(p)
	board["rank"] = rank
	board["rankTitle"] = rankTitle(rank)
	board["rewardPoints"] = s.pointsOf(p)
	board["rewardPointsEarned"] = max(0,
		attrNumber(p, rewardPointsEarnedAttr241))
	board["winStreak"] = attrNumber(p, winStreakAttr)
	return board
}

// scoreboardLine241 renders the scoreboard.
func (s *state) scoreboardLine241(p *game.Player) string {
	board := s.scoreboard241(p)
	return fmt.Sprintf(
		"Duel Arena: legacy %d win(s)/%d loss(es), "+
			"unranked %d/%d, ranked %d/%d (%s, rank %d, "+
			"streak %d); %d reward point(s) of %d, %d earned lifetime.",
		board["legacyWins"], board["legacyLosses"],
		board["unrankedWins"], board["unrankedLosses"],
		board["rankedWins"], board["rankedLosses"],
		board["rankTitle"], board["rank"], board["winStreak"],
		board["rewardPoints"], board["rewardPointsCap"],
		board["rewardPointsEarned"])
}

func (s *state) registerScoreboard241(api *plugins.Api) {
	api.PersistAttribute(rewardPointsEarnedAttr241, 0)
	api.RegisterCommand("duel",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine241(event.Player))
			return true
		}, game.RightsNone, "Duel Arena scoreboard")
	// duel-arena:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("duel-arena:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard241(p) {
				req[key] = value
			}
		})
}
