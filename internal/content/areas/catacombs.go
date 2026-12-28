package areas

import (
	"strings"

	"osrs-go-server/internal/content/prayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// CatacombsOfKourend (272): King Rada statue Investigate/Read,
// vine ladder, corner vines opening saved exits, Giants' Den
// arrival, Enter holes/passages, bone Prayer restore inside.

const (
	cataExitsAttr   = "catacombs-of-kourend:exits"
	cataPickupFloor = 827
	cataReadScroll  = 2171
	cataClimbLadder = 828
	cataLongscroll  = 625
	cataScrollSetup = 418
	cataMinimapVB   = 6719
)

var cataScrollText = strings.Join([]string{
	"Kourend the magnificent,", "Kourend the resplendent,", "Kourend, the most powerful", "of the nations in the world.", "",
	"Kourend is our citadel,", "Kourend is our homeland.", "We will live and die for Kourend,", "for the kingdom of our birth.", "",
	"From the rugged mountains,", "to the foaming seas,", "here we make our home in Kourend,", "all together, all in peace.", "",
	"Kourend is a monument,", "Kourend is a triumph;", "it shall stand here forever", "in the shadow of our King.",
}, "<br>")

type cataExit struct {
	varbit   string
	vine     game.Location
	top      game.Location
	entrance game.Location
	hole     bool
	bottom   game.Location
}

var cataExits = []cataExit{
	{"cata_hole3", game.Location{X: 1719, Y: 10102}, game.Location{X: 1696, Y: 3864}, game.Location{X: 1696, Y: 3865}, true, game.Location{X: 1719, Y: 10101}},
	{"cata_hole4", game.Location{X: 1617, Y: 10102}, game.Location{X: 1562, Y: 3791}, game.Location{X: 1563, Y: 3791}, true, game.Location{X: 1617, Y: 10101}},
	{"cata_hole2", game.Location{X: 1650, Y: 9986}, game.Location{X: 1469, Y: 3653}, game.Location{X: 1470, Y: 3653}, true, game.Location{X: 1650, Y: 9987}},
	{"cata_hole1", game.Location{X: 1726, Y: 9993}, game.Location{X: 1803, Y: 9968}, game.Location{X: 1804, Y: 9967}, false, game.Location{X: 1726, Y: 9994}},
}

var cataGiantsDen = cataExit{
	varbit:   "cata_hole_giants_den",
	vine:     game.Location{X: 1639, Y: 10047},
	entrance: game.Location{X: 1462, Y: 9878},
	bottom:   game.Location{X: 1639, Y: 10046},
}

func cataTravel(s *state, p *game.Player, dest game.Location, moveTick int, steps map[int][]func()) map[int][]func() {
	at := func(tick int, step func()) { steps[tick] = append(steps[tick], step) }
	at(moveTick-2, func() { fade(p, true, 255) })
	at(moveTick-1, func() { sendVarbit(p, cataMinimapVB, 2) })
	at(moveTick, func() { game.MovePlayerTo(p, dest) })
	at(moveTick+2, func() {
		sendVarbit(p, cataMinimapVB, 0)
		fade(p, false, 255)
	})
	at(moveTick+4, func() { closeFade(p) })
	return steps
}

func (s *state) cataInvestigate(event *plugins.ObjectInteractionEvent) bool {
	if event.Location.X != 1634 || event.Location.Y != 3671 {
		return false
	}
	p := event.Player
	centre := game.Location{X: 1636, Y: 3673}
	steps := map[int][]func(){
		0: {func() { p.SetPositionToFace(&centre) }},
		1: {func() {
			p.PerformAnimation(cataPickupFloor, 0)
			p.SendMessage("You investigate what looks like hinges on the plaque and find it opens.")
		}},
		2: {func() { p.SendMessage("You climb down the hole.") }},
	}
	s.runSteps(p, cataTravel(s, p, game.Location{X: 1666, Y: 10050}, 4, steps))
	return true
}

func (s *state) cataRead(event *plugins.ObjectInteractionEvent) bool {
	if event.Location.X != 1634 || event.Location.Y != 3671 {
		return false
	}
	p := event.Player
	centre := game.Location{X: 1636, Y: 3673}
	s.runSteps(p, map[int][]func(){
		0: {func() { p.SetPositionToFace(&centre) }},
		1: {func() { p.PerformAnimation(cataReadScroll, 0) }},
		2: {func() {
			if snd := richSenderOf(p); snd != nil {
				snd.SendInterface(cataLongscroll)
				snd.SendClientScript(cataScrollSetup,
					game.ClientScriptString("Kourend the Magnificent"),
					game.ClientScriptString(cataScrollText))
			}
		}},
	})
	return true
}

func (s *state) cataClimbUp(event *plugins.ObjectInteractionEvent) bool {
	if event.Location != (game.Location{X: 1666, Y: 10051}) {
		return false
	}
	p := event.Player
	steps := map[int][]func(){
		0: {func() { p.PerformAnimation(cataClimbLadder, 0) }},
	}
	s.runSteps(p, cataTravel(s, p, game.Location{X: 1639, Y: 3673}, 2, steps))
	return true
}

func (s *state) cataOpenExit(p *game.Player, exit cataExit) {
	exits := attrStringList(p, cataExitsAttr)
	found := false
	for _, name := range exits {
		if name == exit.varbit {
			found = true
		}
	}
	if !found {
		p.SetAttribute(cataExitsAttr, append(exits, exit.varbit))
	}
	sendVarbit(p, s.varbitID(exit.varbit), 1)
}

func (s *state) cataClimbVine(event *plugins.ObjectInteractionEvent) bool {
	var exit *cataExit
	for i := range cataExits {
		if event.Location == cataExits[i].vine {
			exit = &cataExits[i]
		}
	}
	if exit == nil {
		return false
	}
	p := event.Player
	vine, top := exit.vine, exit.top
	s.runSteps(p, map[int][]func(){
		0: {func() { p.SetPositionToFace(&vine) }},
		1: {func() {
			p.PerformAnimation(cataClimbLadder, 0)
			s.cataOpenExit(p, *exit)
		}},
		2: {func() { game.MovePlayerTo(p, top) }},
	})
	return true
}

func (s *state) cataEnter(event *plugins.ObjectInteractionEvent) bool {
	all := append(append([]cataExit{}, cataExits...), cataGiantsDen)
	var exit *cataExit
	for i := range all {
		if event.Location == all[i].entrance {
			exit = &all[i]
		}
	}
	if exit == nil {
		return false
	}
	p := event.Player
	opened := false
	for _, name := range attrStringList(p, cataExitsAttr) {
		if name == exit.varbit {
			opened = true
		}
	}
	if !opened {
		return false
	}
	sizeX, sizeY := 1, 1
	if event.Definition != nil {
		sizeX, sizeY = event.Definition.SizeX(), event.Definition.SizeY()
	}
	centre := game.Location{
		X: exit.entrance.X + (sizeX-1)/2,
		Y: exit.entrance.Y + (sizeY-1)/2,
	}
	bottom, hole := exit.bottom, exit.hole
	s.runSteps(p, map[int][]func(){
		0: {func() { p.SetPositionToFace(&centre) }},
		1: {func() {
			if hole {
				p.PerformAnimation(cataPickupFloor, 0)
			}
		}},
		2: {func() { game.MovePlayerTo(p, bottom) }},
	})
	return true
}

func (s *state) cataArrived(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	loc, _ := m["location"].(game.Location)
	if p != nil && loc == cataGiantsDen.vine {
		s.cataOpenExit(p, cataGiantsDen)
	}
}

func inCatacombs(loc game.Location) bool {
	return loc.X >= 1600 && loc.X <= 1791 && loc.Y >= 9984 && loc.Y <= 10111
}

var CatacombsOfKourendPlugin = plugins.Plugin{
	Name:        "CatacombsOfKourend",
	Description: "Catacombs of Kourend access: King Rada's statue, the vine ladder back up, the corner vines and the surface holes they open, and bones restoring Prayer points while buried or crushed there.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Statue", map[string]plugins.ObjectInteractionHandler{
			"Investigate": shared.cataInvestigate,
			"Read":        shared.cataRead,
		})
		api.OnObjectInteractionNamed("Vine ladder", map[string]plugins.ObjectInteractionHandler{
			"Climb-up": shared.cataClimbUp,
		})
		api.PersistAttribute(cataExitsAttr, []string{})
		api.OnObjectInteractionNamed("Vine", map[string]plugins.ObjectInteractionHandler{
			"Climb-up": shared.cataClimbVine,
		})
		api.OnObjectInteractionNamed("Hole", map[string]plugins.ObjectInteractionHandler{
			"Enter": shared.cataEnter,
		})
		api.OnObjectInteractionNamed("Strange passage", map[string]plugins.ObjectInteractionHandler{
			"Enter": shared.cataEnter,
		})
		api.OnCustomEvent("loc-teleports:arrived", shared.cataArrived)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			for _, name := range attrStringList(event.Player, cataExitsAttr) {
				sendVarbit(event.Player, shared.varbitID(name), 1)
			}
		})
		api.OnCustomEvent("prayer:bone-restore", func(payload any) {
			req, ok := payload.(*prayer.BoneRestoreRequest)
			if ok && req.Player != nil && inCatacombs(req.Player.Location()) {
				if req.Points > req.Restore {
					req.Restore = req.Points
				}
			}
		})
	},
}
