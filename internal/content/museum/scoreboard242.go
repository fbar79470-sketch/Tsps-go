package museum

// Phase 242 gap fix: Varrock Museum scoreboard.
//
// Kudos were visible only on the museum HUD / Check
// Kudos object inside the museum; no player scoreboard
// reported the standing or which of the four Kudos
// sources (artefacts, Minas reports, quiz, salvaging
// relics) still had Kudos left.
// ::kudos / museum:scoreboard now report Kudos against
// the 166 maximum and each source's progress anywhere.
// Read-only: derived from the stored ledger and records.

import (
	"fmt"
	"math/bits"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// kudosMax242 is every Kudos source summed: artefacts
// 50, Minas reports 80, quiz 28, salvaging relics 8.
const kudosMax242 = 166

// scoreboard242 is the scoreboard snapshot: Kudos and
// the remainder to the maximum, artefacts displayed,
// Minas reports given, quiz cases finished (and whether
// the quiz reward was claimed), and salvaging relics
// claimed, each against its total. Read-only.
func (s *state) scoreboard242(p *game.Player) map[string]any {
	board := map[string]any{
		"kudos": 0, "kudosMax": kudosMax242,
		"kudosRemaining":     kudosMax242,
		"artefactsDisplayed": 0,
		"artefactsTotal":     len(displayArtefacts),
		"reportsCompleted":   0,
		"reportsTotal":       len(reportDisplayVarbits),
		"quizCasesCompleted": 0,
		"quizCasesTotal":     len(quizCases),
		"quizRewarded":       false,
		"relicsClaimed":      0,
		"relicsTotal":        len(relicNames),
	}
	if p == nil {
		return board
	}
	kudos := s.kudos(p)
	board["kudos"] = kudos
	if remaining := kudosMax242 - kudos; remaining > 0 {
		board["kudosRemaining"] = remaining
	} else {
		board["kudosRemaining"] = 0
	}
	st := s.readState(p)
	for i := range displayArtefacts {
		if containsInt(st.Displayed, displayArtefacts[i].itemID) {
			board["artefactsDisplayed"] =
				board["artefactsDisplayed"].(int) + 1
		}
	}
	for key := range reportDisplayVarbits {
		if containsString(st.Minas, key) {
			board["reportsCompleted"] =
				board["reportsCompleted"].(int) + 1
		}
	}
	board["quizCasesCompleted"] = s.quizCasesDone(p)
	board["quizRewarded"] = s.readQuizState(p).Rewarded
	board["relicsClaimed"] = bits.OnesCount(uint(s.claimedOf(p)))
	return board
}

// scoreboardLine242 renders the scoreboard.
func (s *state) scoreboardLine242(p *game.Player) string {
	board := s.scoreboard242(p)
	return fmt.Sprintf(
		"Varrock Museum: %d of %d Kudos (%d remaining); "+
			"%d of %d artefact(s) displayed, %d of %d "+
			"report(s) given, %d of %d quiz case(s) done, "+
			"%d of %d relic(s) claimed.",
		board["kudos"], board["kudosMax"],
		board["kudosRemaining"],
		board["artefactsDisplayed"], board["artefactsTotal"],
		board["reportsCompleted"], board["reportsTotal"],
		board["quizCasesCompleted"], board["quizCasesTotal"],
		board["relicsClaimed"], board["relicsTotal"])
}

func (s *state) registerScoreboard242(api *plugins.Api) {
	api.RegisterCommand("kudos",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine242(event.Player))
			return true
		}, game.RightsNone, "Varrock Museum scoreboard")
	// museum:scoreboard {player, ...}: fills the snapshot
	// fields into the request map.
	api.OnCustomEvent("museum:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard242(p) {
				req[key] = value
			}
		})
}
