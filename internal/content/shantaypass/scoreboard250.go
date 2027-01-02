package shantaypass

// Phase 250 gap fix: Shantay Pass scoreboard.
//
// Gate crossings, passes bought/taken, jailings and lock
// picks left no record — whether the player may enter the
// desert, how many warnings they had seen and whether
// they were jailed, escaped or a Port Sarim prisoner was
// visible only at the gate or in the cell. ::shantay /
// shantay-pass:scoreboard now report the standing
// anywhere; a completed crossing, purchase, fine,
// jailing, transfer, escape and pick attempt count
// lifetime (a refused crossing or purchase counts
// nothing). Read-only otherwise.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime Shantay Pass totals (Phase 250).
const (
	crossingsAttr250 = "shantay-pass:crossings"
	entriesAttr250   = "shantay-pass:desert-entries"
	exitsAttr250     = "shantay-pass:desert-exits"
	passesBought250  = "shantay-pass:passes-bought"
	passesTaken250   = "shantay-pass:passes-taken"
	finesPaid250     = "shantay-pass:fines-paid"
	jailings250      = "shantay-pass:jailings"
	transfers250     = "shantay-pass:port-sarim-transfers"
	escapes250       = "shantay-pass:escapes"
	pickAttempts250  = "shantay-pass:pick-attempts"
	locksPicked250   = "shantay-pass:locks-picked"
	lastCrossing250  = "shantay-pass:last-crossing"
)

func attr250(p *game.Player, key string) int {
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

func bump250(p *game.Player, key string) {
	if p != nil {
		p.SetAttribute(key, attr250(p, key)+1)
	}
}

// recordCrossing250 counts one completed gate crossing.
func recordCrossing250(p *game.Player, c *crossing, passTaken bool) {
	if p == nil || c == nil {
		return
	}
	bump250(p, crossingsAttr250)
	if c.desert {
		bump250(p, entriesAttr250)
		p.SetAttribute(lastCrossing250, "desert")
	} else {
		bump250(p, exitsAttr250)
		p.SetAttribute(lastCrossing250, "north")
	}
	if passTaken {
		bump250(p, passesTaken250)
	}
}

// shantayScoreboard250 is the scoreboard snapshot:
// lifetime crossings/passes/jail record, gates, and
// where the player stands. Read-only.
func (s *state) shantayScoreboard250(p *game.Player) map[string]any {
	board := map[string]any{
		"crossings": 0, "desertEntries": 0, "desertExits": 0,
		"passesBought": 0, "passesTaken": 0, "finesPaid": 0,
		"jailings": 0, "portSarimTransfers": 0, "escapes": 0,
		"pickAttempts": 0, "locksPicked": 0, "lastCrossing": "",
		"met": false, "jailed": false, "escaped": false,
		"portSarimPrisoner": false, "warningsShown": 0,
		"warningOff": false, "passesHeld": 0, "coinsHeld": 0,
		"bankedCoins": 0, "canEnterDesert": false,
		"eliteDiary": false, "wearsDesertRobes": false,
		"inShantayCell": false, "inPortSarimCell": false,
		"atGate": false, "membersWorld": s.isMembersWorld(),
		"passPrice": fine,
	}
	if p == nil {
		return board
	}
	board["crossings"] = attr250(p, crossingsAttr250)
	board["desertEntries"] = attr250(p, entriesAttr250)
	board["desertExits"] = attr250(p, exitsAttr250)
	board["passesBought"] = attr250(p, passesBought250)
	board["passesTaken"] = attr250(p, passesTaken250)
	board["finesPaid"] = attr250(p, finesPaid250)
	board["jailings"] = attr250(p, jailings250)
	board["portSarimTransfers"] = attr250(p, transfers250)
	board["escapes"] = attr250(p, escapes250)
	board["pickAttempts"] = attr250(p, pickAttempts250)
	board["locksPicked"] = attr250(p, locksPicked250)
	if last, ok := p.GetAttribute(lastCrossing250).(string); ok {
		board["lastCrossing"] = last
	}
	board["met"] = boolAttr(p, metAttribute)
	board["jailed"] = boolAttr(p, jailedAttribute)
	board["escaped"] = boolAttr(p, escapedAttribute)
	board["portSarimPrisoner"] = boolAttr(p, prisonerAttribute)
	shown := warningsShown(p)
	board["warningsShown"] = shown
	board["warningOff"] = shown >= warningOff
	if p.Inventory() != nil {
		board["passesHeld"] = p.Inventory().GetAmount(passID)
		board["coinsHeld"] = coins(p)
		board["canEnterDesert"] = s.mayEnterDesert(p)
	}
	board["bankedCoins"] = bankedCoins(p)
	board["eliteDiary"] = s.diaryComplete(p, "elite")
	if p.Equipment() != nil {
		board["wearsDesertRobes"] = wearsDesertRobes(p)
	}
	board["inShantayCell"] = inside(shantayCell, p.Location())
	board["inPortSarimCell"] = inside(portSarimCell, p.Location())
	board["atGate"] = crossingFor(p.Location()) != nil
	return board
}

// shantayScoreboardLine250 renders the scoreboard.
func (s *state) shantayScoreboardLine250(p *game.Player) string {
	board := s.shantayScoreboard250(p)
	return fmt.Sprintf(
		"Shantay Pass: %d crossing(s) lifetime "+
			"(%d into the desert, %d back); %d pass(es) held.",
		board["crossings"], board["desertEntries"],
		board["desertExits"], board["passesHeld"])
}

func (s *state) registerShantayScoreboard250(api *plugins.Api) {
	for _, key := range []string{
		crossingsAttr250, entriesAttr250, exitsAttr250,
		passesBought250, passesTaken250, finesPaid250,
		jailings250, transfers250, escapes250,
		pickAttempts250, locksPicked250,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastCrossing250, "")
	api.RegisterCommand("shantay",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				s.shantayScoreboardLine250(event.Player))
			return true
		}, game.RightsNone, "Shantay Pass scoreboard")
	// shantay-pass:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("shantay-pass:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range s.shantayScoreboard250(p) {
				req[key] = value
			}
		})
}
