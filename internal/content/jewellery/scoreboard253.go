package jewellery

// Phase 253 gap fix: charged jewellery scoreboard.
//
// Charges were visible only in the Check line on the piece
// itself, and teleports, spent charges and recharges left
// no record. ::jewellery / jewellery:scoreboard now report
// the standing anywhere; a teleport that arrives, a finite
// charge spent, a crumble, a Check and a piece actually
// recharged count lifetime. Read-only otherwise.

import (
	"fmt"
	"sort"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime jewellery totals (Phase 253).
const (
	teleportsAttr253   = "jewellery:teleports"
	chargesUsedAttr253 = "jewellery:charges-used"
	crumblesAttr253    = "jewellery:crumbles"
	checksAttr253      = "jewellery:checks"
	rechargedAttr253   = "jewellery:pieces-recharged"
	eternalAttr253     = "jewellery:eternal-created"
	spellCastsAttr253  = "jewellery:recharge-spell-casts"
	lastPieceAttr253   = "jewellery:last-piece"
	lastDestAttr253    = "jewellery:last-destination"
)

func attr253(p *game.Player, key string) int {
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

func add253(p *game.Player, key string, amount int) {
	if p != nil && amount > 0 {
		p.SetAttribute(key, attr253(p, key)+amount)
	}
}

func bump253(p *game.Player, key string) { add253(p, key, 1) }

func strAttr253(p *game.Player, key string) string {
	if p == nil {
		return ""
	}
	s, _ := p.GetAttribute(key).(string)
	return s
}

// recordTeleport253 counts an arrived jewellery teleport.
func recordTeleport253(p *game.Player, key, label string) {
	bump253(p, teleportsAttr253)
	if p != nil {
		p.SetAttribute(lastPieceAttr253, key)
		p.SetAttribute(lastDestAttr253, label)
	}
}

// jewelleryScoreboard253 is the scoreboard snapshot:
// lifetime teleports/charges/recharges, pieces carried and
// worn by charge standing, and the last trip. Read-only.
func jewelleryScoreboard253(p *game.Player) map[string]any {
	board := map[string]any{
		"teleports": 0, "chargesUsed": 0, "crumbles": 0,
		"checks": 0, "piecesRecharged": 0,
		"eternalCreated": 0, "rechargeSpellCasts": 0,
		"lastPiece": "", "lastDestination": "",
		"piecesHeld": 0, "piecesWorn": 0, "chargedPieces": 0,
		"spentPieces": 0, "eternalPieces": 0,
		"totalCharges": 0, "kindsHeld": 0, "kinds": []string{},
		"wealthWorn": false, "wealthAutoCollect": true,
	}
	if p == nil {
		return board
	}
	board["teleports"] = attr253(p, teleportsAttr253)
	board["chargesUsed"] = attr253(p, chargesUsedAttr253)
	board["crumbles"] = attr253(p, crumblesAttr253)
	board["checks"] = attr253(p, checksAttr253)
	board["piecesRecharged"] = attr253(p, rechargedAttr253)
	board["eternalCreated"] = attr253(p, eternalAttr253)
	board["rechargeSpellCasts"] = attr253(p, spellCastsAttr253)
	board["lastPiece"] = strAttr253(p, lastPieceAttr253)
	board["lastDestination"] = strAttr253(p, lastDestAttr253)
	board["wealthWorn"] = IsWearingRingOfWealth(p)
	board["wealthAutoCollect"] = AutoCollectCurrencies(p)
	kinds := map[string]bool{}
	scan := func(items []game.Item, worn bool) {
		for _, item := range items {
			if !item.IsValid() {
				continue
			}
			e := byItem[item.ID()]
			if e == nil {
				continue
			}
			amount := item.Amount()
			if amount < 1 {
				amount = 1
			}
			board["piecesHeld"] = board["piecesHeld"].(int) + amount
			if worn {
				board["piecesWorn"] = board["piecesWorn"].(int) + amount
			}
			kinds[e.piece.key] = true
			switch {
			case e.charges < 0:
				board["eternalPieces"] = board["eternalPieces"].(int) + amount
			case e.charges == 0:
				board["spentPieces"] = board["spentPieces"].(int) + amount
			default:
				board["chargedPieces"] = board["chargedPieces"].(int) + amount
				board["totalCharges"] = board["totalCharges"].(int) + e.charges*amount
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		scan(inv.Items(), false)
	}
	if eq := p.Equipment(); eq != nil {
		scan(eq.Items(), true)
	}
	names := make([]string, 0, len(kinds))
	for kind := range kinds {
		names = append(names, kind)
	}
	sort.Strings(names)
	board["kinds"] = names
	board["kindsHeld"] = len(names)
	return board
}

// jewelleryScoreboardLine253 renders the scoreboard.
func jewelleryScoreboardLine253(p *game.Player) string {
	board := jewelleryScoreboard253(p)
	return fmt.Sprintf(
		"Jewellery: %d teleport(s), %d charge(s) used, "+
			"%d piece(s) recharged lifetime; %d piece(s) held "+
			"(%d charged, %d spent, %d eternal) with %d charge(s) total.",
		board["teleports"], board["chargesUsed"],
		board["piecesRecharged"], board["piecesHeld"],
		board["chargedPieces"], board["spentPieces"],
		board["eternalPieces"], board["totalCharges"])
}

func registerJewelleryScoreboard253(api *plugins.Api) {
	for _, key := range []string{
		teleportsAttr253, chargesUsedAttr253, crumblesAttr253,
		checksAttr253, rechargedAttr253, eternalAttr253,
		spellCastsAttr253,
	} {
		api.PersistAttribute(key, 0)
	}
	api.PersistAttribute(lastPieceAttr253, "")
	api.PersistAttribute(lastDestAttr253, "")
	api.RegisterCommand("jewellery",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				jewelleryScoreboardLine253(event.Player))
			return true
		}, game.RightsNone, "Charged jewellery scoreboard")
	// jewellery:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("jewellery:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range jewelleryScoreboard253(p) {
				req[key] = value
			}
		})
}
