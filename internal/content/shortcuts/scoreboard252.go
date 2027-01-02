package shortcuts

// Phase 252 gap fix: Stronghold of Security scoreboard.
//
// Floors claimed, sceptre charges and portal standing
// were visible only inside the Stronghold (reward rooms,
// the sceptre's own Check), and entries, descents and
// portal refusals left no record. ::stronghold /
// stronghold-of-security:scoreboard now report the
// standing anywhere; an entrance climb, a descent that
// actually moves the player, a portal use or refusal and
// a first-time floor claim count lifetime. Read-only
// otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime Stronghold totals (Phase 252).
const (
	sosEntriesAttr252        = "stronghold-of-security:entries"
	sosDescentsAttr252       = "stronghold-of-security:descents"
	sosPortalUsesAttr252     = "stronghold-of-security:portal-uses"
	sosPortalRefusalsAttr252 = "stronghold-of-security:portal-refusals"
	sosClaimsAttr252         = "stronghold-of-security:claims"
)

func attr252(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		if v > 0 {
			return v
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

func bump252(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr252(p, key)+1)
	}
}

// strongholdScoreboard252 is the scoreboard snapshot:
// lifetime entries/descents/portal uses and refusals and
// claims, floors claimed of four, completion, sceptre
// and boots standing. Read-only.
func (s *shared) strongholdScoreboard252(p *game.Player) map[string]any {
	board := map[string]any{
		"entries": 0, "descents": 0, "portalUses": 0,
		"portalRefusals": 0, "claims": 0,
		"floorsClaimed": 0, "floorsTotal": len(sosFloors),
		"complete": false, "claimedFloors": []int{},
		"sceptreHeld": false, "sceptreImbued": false,
		"sceptreCharges": 0, "sceptreMax": 0,
		"bootsHeld": 0, "warningsShown": 0,
		"descentWarningOff": false,
	}
	if p == nil {
		return board
	}
	board["entries"] = attr252(p, sosEntriesAttr252)
	board["descents"] = attr252(p, sosDescentsAttr252)
	board["portalUses"] = attr252(p, sosPortalUsesAttr252)
	board["portalRefusals"] = attr252(p, sosPortalRefusalsAttr252)
	board["claims"] = attr252(p, sosClaimsAttr252)
	claimed := []int{}
	for i := range sosFloors {
		if sosClaimed(p, i) {
			claimed = append(claimed, i+1)
		}
	}
	board["floorsClaimed"] = len(claimed)
	board["claimedFloors"] = claimed
	board["complete"] = sosComplete(p)
	board["sceptreImbued"] = sceptreImbued(p)
	if s != nil {
		board["sceptreCharges"] = s.sceptreCharges(p)
		board["sceptreMax"] = s.sceptreMax(p)
	}
	boots := 0
	scan := func(items []game.Item) {
		for _, item := range items {
			if !item.IsValid() {
				continue
			}
			if item.ID() == sceptreID || item.ID() == sceptreImbuedID {
				board["sceptreHeld"] = true
			}
			for _, boot := range sosBoots {
				if item.ID() == boot.item {
					boots++
				}
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		scan(inv.Items())
	}
	if eq := p.Equipment(); eq != nil {
		scan(eq.Items())
	}
	board["bootsHeld"] = boots
	board["warningsShown"] = attr252(p, attrWarnings)
	board["descentWarningOff"] = p.GetAttribute(attrDontAsk) == true
	return board
}

// strongholdScoreboardLine252 renders the scoreboard.
func (s *shared) strongholdScoreboardLine252(p *game.Player) string {
	board := s.strongholdScoreboard252(p)
	standing := "not complete"
	if board["complete"].(bool) {
		standing = "complete"
	}
	return fmt.Sprintf(
		"Stronghold of Security: %d/%d floor(s) claimed (%s), "+
			"%d entrance(s), %d descent(s), %d portal use(s) lifetime; "+
			"skull sceptre %d/%d charge(s).",
		board["floorsClaimed"], board["floorsTotal"], standing,
		board["entries"], board["descents"], board["portalUses"],
		board["sceptreCharges"], board["sceptreMax"])
}

func (s *shared) registerStrongholdScoreboard252(api *plugins.Api) {
	for _, key := range []string{
		sosEntriesAttr252, sosDescentsAttr252,
		sosPortalUsesAttr252, sosPortalRefusalsAttr252,
		sosClaimsAttr252,
	} {
		api.PersistAttribute(key, 0)
	}
	api.RegisterCommand("stronghold",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.strongholdScoreboardLine252(event.Player))
			return true
		}, game.RightsNone, "Stronghold of Security scoreboard")
	// stronghold-of-security:scoreboard {player, ...}:
	// fills the snapshot fields into the request map.
	api.OnCustomEvent("stronghold-of-security:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.strongholdScoreboard252(p) {
				req[key] = value
			}
		})
}
