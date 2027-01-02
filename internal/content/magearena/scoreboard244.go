package magearena

// Phase 244 gap fix: Mage Arena scoreboard.
//
// God-spell charging progress (casts inside the arena
// toward the 100 each spell needs), cape receipt and
// Mage Arena II remains held were visible only through
// the refusal message, the statues and Kolodion; no
// player scoreboard reported the standing, and spells
// unlocked against the total were never derived.
// ::magearena / mage-arena:scoreboard now report it
// anywhere. Read-only: derived from the persisted
// charge counters, cape flag and components bits.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// scoreboard244 is the scoreboard snapshot: per-god
// charges and unlock state, spells unlocked against
// the total, cape receipt, and remains Kolodion holds
// against the follower total. Read-only.
func (s *shared) scoreboard244(p *game.Player) map[string]any {
	board := map[string]any{
		"castsRequired":  castsRequired,
		"spellsUnlocked": 0, "spellsTotal": len(gods),
		"capeReceived": false,
		"remainsHeld":  0, "remainsTotal": len(followers),
	}
	for i := range gods {
		board[gods[i].key+"Charges"] = 0
		board[gods[i].key+"Unlocked"] = false
	}
	if p == nil {
		return board
	}
	unlocked := 0
	for i := range gods {
		charges := chargeOf(p, &gods[i])
		board[gods[i].key+"Charges"] = charges
		if charges >= castsRequired {
			board[gods[i].key+"Unlocked"] = true
			unlocked++
		}
	}
	board["spellsUnlocked"] = unlocked
	board["capeReceived"] = p.GetAttribute(capeReceivedAttribute) == true
	held := 0
	for i := range followers {
		if holdsRemains(p, &followers[i]) {
			held++
		}
	}
	board["remainsHeld"] = held
	return board
}

// scoreboardLine244 renders the scoreboard.
func (s *shared) scoreboardLine244(p *game.Player) string {
	board := s.scoreboard244(p)
	parts := make([]string, 0, len(gods))
	for i := range gods {
		part := fmt.Sprintf("%s %d/%d", gods[i].spellName,
			board[gods[i].key+"Charges"], castsRequired)
		if board[gods[i].key+"Unlocked"] == true {
			part += " (unlocked)"
		}
		parts = append(parts, part)
	}
	line := "Mage Arena: " + strings.Join(parts, ", ") +
		fmt.Sprintf("; %d of %d god spell(s) unlocked",
			board["spellsUnlocked"], board["spellsTotal"])
	if board["capeReceived"] == true {
		line += ", cape received"
	}
	line += fmt.Sprintf("; Kolodion holds %d of %d remains.",
		board["remainsHeld"], board["remainsTotal"])
	return line
}

func (s *shared) registerScoreboard244(api *plugins.Api) {
	api.RegisterCommand("magearena",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.scoreboardLine244(event.Player))
			return true
		}, game.RightsNone, "Mage Arena scoreboard")
	// mage-arena:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("mage-arena:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.scoreboard244(p) {
				req[key] = value
			}
		})
}
