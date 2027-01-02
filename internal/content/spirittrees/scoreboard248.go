package spirittrees

// Phase 248 gap fix: Spirit Trees scoreboard.
//
// Trips taken left no record — only the last destination
// was remembered, visible only in the travel menu, and
// which of the fourteen trees were actually available
// (grown patches, house tree, quest/skill gates) was
// menu-only. ::spirittree / spirit-trees:scoreboard now
// report the standing anywhere; a departure counts the
// trip and its origin into persisted lifetime totals (a
// refused departure counts nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime spirit-tree totals (Phase 248).
const (
	tripsAttr248    = "spirit-trees:trips"
	lastFromAttr248 = "spirit-trees:last-from"
)

func attr248(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	var n int
	switch v := p.GetAttribute(key).(type) {
	case int:
		n = v
	case int64:
		n = int(v)
	case float64:
		n = int(v)
	}
	if n < 0 {
		return 0
	}
	return n
}

func attrString248(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

// available248 is treeAvailable with a nil-api guard (the
// grown/house/quest checks emit through the api).
func (s *spiritTrees) available248(p *game.Player, t tree) bool {
	if s.api == nil {
		return !t.grown && !t.house && t.quest == "" &&
			t.skill < 0
	}
	return s.treeAvailable(p, t)
}

// currentTree248 is the permanent tree whose tile or
// landing the player stands within treeReach of on the
// same plane, or -1.
func currentTree248(p *game.Player) int {
	if p == nil {
		return -1
	}
	at := p.Location()
	best, bestDistance := -1, treeReach+1
	for i, t := range trees {
		if t.grown || t.house {
			continue
		}
		for _, tile := range []game.Location{t.at, t.landing} {
			if tile == (game.Location{}) || at.Z != tile.Z {
				continue
			}
			if d := at.Distance(tile); d < bestDistance {
				best, bestDistance = i, d
			}
		}
	}
	return best
}

// spiritScoreboard248 is the scoreboard snapshot: lifetime
// trips, last origin/destination, available trees of
// fourteen, grown/house availability, network gates, and
// current tree. Read-only; asking opens no menu.
func (s *spiritTrees) spiritScoreboard248(p *game.Player) map[string]any {
	board := map[string]any{
		"trips": 0, "lastFrom": "",
		"lastDestination": "", "lastDestinationIndex": -1,
		"treesTotal": len(trees), "treesAvailable": 0,
		"grownAvailable": 0, "grownTotal": 0,
		"houseTreeBuilt":          false,
		"networkUnlocked":         false,
		"strongholdLeaveUnlocked": false,
		"currentTree":             "", "atTree": false,
		"menuOpen": false,
	}
	for _, t := range trees {
		if t.grown {
			board["grownTotal"] = board["grownTotal"].(int) + 1
		}
	}
	if p == nil {
		return board
	}
	board["trips"] = attr248(p, tripsAttr248)
	board["lastFrom"] = attrString248(p, lastFromAttr248)
	if last, ok := p.GetAttribute(lastAttr).(int); ok &&
		last >= 0 && last < len(trees) {
		board["lastDestinationIndex"] = last
		board["lastDestination"] = trees[last].name
	}
	available, grownAvailable := 0, 0
	for _, t := range trees {
		if s.available248(p, t) {
			available++
			if t.grown {
				grownAvailable++
			}
			if t.house {
				board["houseTreeBuilt"] = true
			}
		}
	}
	board["treesAvailable"] = available
	board["grownAvailable"] = grownAvailable
	if s.api != nil {
		complete, _ := s.questComplete(p, tgvQuest)
		board["networkUnlocked"] = complete
		complete, _ = s.questComplete(p, grandTreeQuest)
		board["strongholdLeaveUnlocked"] = complete
	}
	if index := currentTree248(p); index >= 0 {
		board["currentTree"] = trees[index].name
		board["atTree"] = true
	}
	board["menuOpen"] = s.menus[p] != nil
	return board
}

// spiritScoreboardLine248 renders the scoreboard.
func (s *spiritTrees) spiritScoreboardLine248(p *game.Player) string {
	board := s.spiritScoreboard248(p)
	return fmt.Sprintf(
		"Spirit Trees: %d trip(s) lifetime; %d of %d "+
			"tree(s) available.",
		board["trips"], board["treesAvailable"],
		board["treesTotal"])
}

func (s *spiritTrees) registerSpiritScoreboard248(api *plugins.Api) {
	api.PersistAttribute(tripsAttr248, 0)
	api.PersistAttribute(lastFromAttr248, "")
	api.RegisterCommand("spirittree",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.spiritScoreboardLine248(event.Player))
			return true
		}, game.RightsNone, "Spirit Trees scoreboard")
	// spirit-trees:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("spirit-trees:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.spiritScoreboard248(p) {
				req[key] = value
			}
		})
}
