package agility

// Phase 246 gap fix: Agility scoreboard.
//
// Lap counts were visible only in the lap-counter message
// (and only while Grace's counter was on), marks of grace
// held were an inventory/bank count with no lifetime
// collected record, and the mark cooldown was invisible.
// ::agility / agility:scoreboard now report the standing
// anywhere; a credited course mark counts into the
// persisted lifetime total (dropped/other marks count
// nothing). Read-only otherwise.

import (
	"fmt"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// marksCollectedAttr246 is the persisted lifetime course
// marks credited (Phase 246).
const marksCollectedAttr246 = "agility:marks-collected"

// markOfGraceID246 is the Mark of Grace item id fallback
// when the tables are uninstalled (gameval "grace").
const markOfGraceID246 = 11849

// agilityScoreboard246 is the scoreboard snapshot: total
// laps and courses lapped with the best course, marks
// held/banked/collected lifetime, mark cooldown minutes
// left, and the lap-counter/pyramid-top flags. Read-only.
func (s *shared) agilityScoreboard246(p *game.Player) map[string]any {
	board := map[string]any{
		"totalLaps": 0, "coursesLapped": 0,
		"bestCourse": "", "bestCourseLaps": 0,
		"marksHeld": 0, "marksBanked": 0,
		"marksCollected":          0,
		"markCooldownMinutesLeft": 0,
		"lapCounterOff":           false,
		"pyramidTop":              false,
	}
	if p == nil {
		return board
	}
	laps := getLaps(p)
	total, courses := 0, 0
	keys := make([]string, 0, len(laps))
	for key := range laps {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	best, bestLaps := "", 0
	for _, key := range keys {
		n := laps[key]
		if n <= 0 {
			continue
		}
		total += n
		courses++
		if n > bestLaps {
			best, bestLaps = key, n
		}
	}
	board["totalLaps"] = total
	board["coursesLapped"] = courses
	board["bestCourse"] = best
	board["bestCourseLaps"] = bestLaps
	markID := markOfGraceID246
	if s != nil && s.markItemID() > 0 {
		markID = s.markItemID()
	}
	if inv := p.Inventory(); inv != nil {
		board["marksHeld"] = inv.GetAmount(markID)
	}
	banked := 0
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil {
			banked += bank.GetAmount(markID)
		}
	}
	board["marksBanked"] = banked
	collected := attrIntValue(p, marksCollectedAttr246)
	if collected < 0 {
		collected = 0
	}
	board["marksCollected"] = collected
	left := int64(attrIntValue(p, attrMarkCooldown)) - s.clockMinute()
	if left < 0 {
		left = 0
	}
	board["markCooldownMinutesLeft"] = int(left)
	board["lapCounterOff"] = attrBoolValue(p, attrLapCounterOff)
	board["pyramidTop"] = attrBoolValue(p, attrPyramidTop)
	return board
}

// agilityScoreboardLine246 renders the scoreboard.
func (s *shared) agilityScoreboardLine246(p *game.Player) string {
	board := s.agilityScoreboard246(p)
	line := fmt.Sprintf(
		"Agility: %d lap(s) over %d course(s), "+
			"%d mark(s) of grace held (%d banked, %d collected lifetime)",
		board["totalLaps"], board["coursesLapped"],
		board["marksHeld"], board["marksBanked"],
		board["marksCollected"])
	if board["bestCourse"] != "" {
		line += fmt.Sprintf("; best course %s (%d lap(s))",
			board["bestCourse"], board["bestCourseLaps"])
	}
	if left, _ := board["markCooldownMinutesLeft"].(int); left > 0 {
		line += fmt.Sprintf("; next mark in %d minute(s)", left)
	}
	return line + "."
}

func (s *shared) registerAgilityScoreboard246(api *plugins.Api) {
	api.PersistAttribute(marksCollectedAttr246, 0)
	api.RegisterCommand("agility",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.agilityScoreboardLine246(event.Player))
			return true
		}, game.RightsNone, "Agility scoreboard")
	// agility:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("agility:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.agilityScoreboard246(p) {
				req[key] = value
			}
		})
}
