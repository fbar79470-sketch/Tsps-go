package collectionlog

// Phase 242 gap fix: Collection Log scoreboard.
//
// Slots filled were visible only inside the log/overview
// interfaces (and the admin ::clog command); no player
// scoreboard reported the standing, and completed
// categories were never derived at all.
// ::collection / collection-log:scoreboard now report
// slots, completed categories, total items obtained and
// category tallies anywhere. Read-only: derived from the
// stored item/count/recent records.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard242 is the scoreboard snapshot: slots filled
// against the log total, categories fully filled against
// their total, every logged item obtained summed, the
// category tallies (kills/completions) summed, and how
// many recent items the overview holds. Read-only.
func (s *state) scoreboard242(p *game.Player) map[string]any {
	d := s.load()
	board := map[string]any{
		"slotsFilled": 0, "slotsTotal": d.itemTotal,
		"categoriesCompleted": 0, "categoriesTotal": 0,
		"totalObtained": 0, "categoryCountsTotal": 0,
		"recentItems": 0,
	}
	for _, t := range d.tabs {
		board["categoriesTotal"] =
			board["categoriesTotal"].(int) + len(t.categories)
	}
	if p == nil {
		return board
	}
	board["slotsFilled"] = s.uniqueCount(p, nil)
	items := s.items(p)
	for id, amount := range items {
		if amount > 0 && d.isLogged(id) {
			board["totalObtained"] =
				board["totalObtained"].(int) + amount
		}
	}
	for _, t := range d.tabs {
		for _, c := range t.categories {
			if len(c.items) == 0 {
				continue
			}
			complete := true
			for _, id := range c.items {
				if items[id] <= 0 {
					complete = false
					break
				}
			}
			if complete {
				board["categoriesCompleted"] =
					board["categoriesCompleted"].(int) + 1
			}
		}
	}
	for _, count := range s.counts(p) {
		if count > 0 {
			board["categoryCountsTotal"] =
				board["categoryCountsTotal"].(int) + count
		}
	}
	board["recentItems"] = len(s.recent(p))
	return board
}

// scoreboardLine242 renders the scoreboard.
func (s *state) scoreboardLine242(p *game.Player) string {
	board := s.scoreboard242(p)
	return fmt.Sprintf(
		"Collection Log: %d of %d slot(s) filled, %d of %d "+
			"categories complete; %d item(s) obtained, %d "+
			"category tally total.",
		board["slotsFilled"], board["slotsTotal"],
		board["categoriesCompleted"], board["categoriesTotal"],
		board["totalObtained"], board["categoryCountsTotal"])
}

func (s *state) registerScoreboard242(api *plugins.Api) {
	api.RegisterCommand("collection",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine242(event.Player))
			return true
		}, game.RightsNone, "Collection Log scoreboard")
	// collection-log:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("collection-log:scoreboard",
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
