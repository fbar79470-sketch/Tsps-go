package toxicblowpipe

// Phase 252 gap fix: toxic blowpipe scoreboard.
//
// Scales and darts loaded were visible only in the Check
// line on the pipe itself, and loads, checks and dismantles
// left no record. ::blowpipe / toxic-blowpipe:scoreboard
// now report the standing anywhere; scales/darts actually
// loaded, a Check action and a dismantle count lifetime.
// Read-only otherwise (state is read the same way Check
// reads it).

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Lifetime blowpipe totals (Phase 252).
const (
	scalesLoadedAttr252 = "toxic-blowpipe:scales-loaded"
	dartsLoadedAttr252  = "toxic-blowpipe:darts-loaded"
	checksAttr252       = "toxic-blowpipe:checks"
	dismantlesAttr252   = "toxic-blowpipe:dismantles"
	lastDartAttr252     = "toxic-blowpipe:last-dart-id"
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

func add252(p *game.Player, key string, amount int) {
	if p != nil && amount > 0 {
		p.SetAttribute(key, attr252(p, key)+amount)
	}
}

func bump252(p *game.Player, key string) { add252(p, key, 1) }

// recordDartsLoaded252 counts darts actually loaded and
// remembers the dart id.
func recordDartsLoaded252(p *game.Player, dartID, amount int) {
	add252(p, dartsLoadedAttr252, amount)
	if p != nil && amount > 0 {
		p.SetAttribute(lastDartAttr252, dartID)
	}
}

// blowpipeScoreboard252 is the scoreboard snapshot:
// lifetime loads/checks/dismantles, pipes carried and
// worn, and the worn (else first carried) pipe's live
// scales/darts/readiness. Read-only.
func blowpipeScoreboard252(p *game.Player) map[string]any {
	board := map[string]any{
		"scalesLoaded": 0, "dartsLoaded": 0, "checks": 0,
		"dismantles": 0, "lastDartID": -1,
		"pipesHeld": 0, "pipeWorn": false, "pipeID": -1,
		"pipeName": "", "scales": 0, "scalesMax": maxScales,
		"dartID": -1, "dartAmount": 0, "dartsMax": maxDarts,
		"ready": false, "totalScales": 0, "totalDarts": 0,
	}
	if p == nil {
		return board
	}
	board["scalesLoaded"] = attr252(p, scalesLoadedAttr252)
	board["dartsLoaded"] = attr252(p, dartsLoadedAttr252)
	board["checks"] = attr252(p, checksAttr252)
	board["dismantles"] = attr252(p, dismantlesAttr252)
	if last := attr252(p, lastDartAttr252); last > 0 {
		board["lastDartID"] = last
	}
	var focus *game.Item
	held, totalScales, totalDarts := 0, 0, 0
	scan := func(items []game.Item) {
		for i := range items {
			item := items[i]
			if !item.IsValid() || !isPipe(item.ID()) {
				continue
			}
			held++
			st := readState(item)
			totalScales += st.Scales
			totalDarts += st.DartAmount
			if focus == nil {
				copy := item
				focus = &copy
			}
		}
	}
	if inv := p.Inventory(); inv != nil {
		scan(inv.Items())
	}
	if eq := p.Equipment(); eq != nil {
		scan(eq.Items())
	}
	board["pipesHeld"] = held
	board["totalScales"] = totalScales
	board["totalDarts"] = totalDarts
	if worn, ok := equippedPipe(p); ok {
		board["pipeWorn"] = true
		focus = &worn
	}
	if focus != nil {
		st := readState(*focus)
		board["pipeID"] = focus.ID()
		if kind := kindOf(*focus); kind != nil {
			board["pipeName"] = kind.name
		}
		board["scales"] = st.Scales
		board["dartID"] = st.DartID
		board["dartAmount"] = st.DartAmount
		board["ready"] = isCharged(*focus, 1)
	}
	return board
}

// blowpipeScoreboardLine252 renders the scoreboard.
func blowpipeScoreboardLine252(p *game.Player) string {
	board := blowpipeScoreboard252(p)
	standing := "no blowpipe carried or worn"
	if board["pipesHeld"].(int) > 0 {
		standing = fmt.Sprintf(
			"%s holds %s scales and %s darts (%s)",
			board["pipeName"], formatAmount(board["scales"].(int)),
			formatAmount(board["dartAmount"].(int)),
			map[bool]string{true: "ready", false: "not ready"}[board["ready"].(bool)])
	}
	return fmt.Sprintf(
		"Blowpipe: %s scales and %s darts loaded, "+
			"%d check(s), %d dismantle(s) lifetime; %s.",
		formatAmount(board["scalesLoaded"].(int)),
		formatAmount(board["dartsLoaded"].(int)),
		board["checks"], board["dismantles"], standing)
}

func registerBlowpipeScoreboard252(api *plugins.Api) {
	for _, key := range []string{
		scalesLoadedAttr252, dartsLoadedAttr252,
		checksAttr252, dismantlesAttr252, lastDartAttr252,
	} {
		api.PersistAttribute(key, 0)
	}
	api.RegisterCommand("blowpipe",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				blowpipeScoreboardLine252(event.Player))
			return true
		}, game.RightsNone, "Toxic blowpipe scoreboard")
	// toxic-blowpipe:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("toxic-blowpipe:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range blowpipeScoreboard252(p) {
				req[key] = value
			}
		})
}
