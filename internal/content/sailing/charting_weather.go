package sailing

// Weather trolls (Weather.Charting.js): Meaty Aura
// Logist, one on each weather task's island, hands out a
// portable weather station (Collect-data, from the deck).
// Take-reading tells which way the wind blows; the winds
// circle the task's spot, and a reading at the spot fills
// the station. Handing the filled station back to the
// same troll charts the task (250 XP).

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	npcWeatherTroll  = 15154
	itemStationEmpty = 31809
	itemStationFull  = 31810
	seqTroll         = 13303 // human_sailing_charting_troll01
	weatherLevel     = 57
	weatherTrollName = "Meaty Aura Logist"

	weatherDeckReach  = 12
	weatherSpotRange  = 5
	weatherTrollRange = 4
	// The winds circle the spot and bend in towards it
	// (the captured readings fit a tangent turned 20-30
	// degrees inwards best).
	weatherInwardDegrees = 25
)

var weatherDirections = []string{"east", "north east", "north", "north west", "west", "south west", "south", "south east"}

// weatherCounterclockwise are the weather tasks whose
// winds circle anticlockwise (charting.json clockwise:
// false; the tables' ChartSpotRow bool cannot tell an
// absent field — clockwise, the TS default — from an
// explicit false, so the explicit set is transcribed
// here).
var weatherCounterclockwise = map[string]bool{
	"weather_troll_strait_of_khazard":  true,
	"weather_troll_barracuda_belt":     true,
	"weather_troll_storm_tempor":       true,
	"weather_troll_great_conch":        true,
	"weather_troll_porth_neigwl":       true,
	"weather_troll_porth_gwenith":      true,
	"weather_troll_pilgrims_passage":   true,
	"weather_troll_idestia_strait":     true,
	"weather_troll_stoneheart_sea":     true,
	"weather_troll_shiverwake_expanse": true,
	"weather_troll_aureum_coast":       true,
	"weather_troll_southern_expanse":   true,
	"weather_troll_dusks_maw":          true,
}

const (
	weatherHandedText     = "The troll hands you a portable weather station."
	weatherTakeItText     = "You take my number getter! Find where windy no do the blowing, and it get numbers. Bring numbers back to me! I try myself, but I just follow wind round in circles. Make sure you no do that!"
	weatherHaveOneText    = "You already have number getter. Go find where windys stop!"
	weatherTooLowText     = "You no good sail her. Windys topple you."
	weatherWrongTrollText = "Number getter not for here. Dis one go over there."
	weatherFoundText      = "You find a spot where the winds have dropped. You fill the station's log and your charts with interesting data. You should now return to Meaty Aura Logist where she gave you the weather station."
	weatherHandedBackText = "You hand over the troll's weather station and she promptly consumes the log book full of data."
	weatherTastyText      = "Numbers so tasty. Weather here must be really good!"
)

func (s *shared) registerChartWeather() {
	s.api.OnNpcRoute(s.weatherWidenRange)
	s.api.OnNpcInteraction(weatherTrollName, map[string]plugins.NpcInteractionHandler{
		"Collect-data": s.weatherCollectData,
	})
	s.api.OnItemActionNamed("Portable weather station", map[string]plugins.ItemActionHandler{
		"Take-reading": func(event *plugins.PluginItemActionEvent) bool {
			s.weatherTakeReading(event.Player, event.Slot)
			return true
		},
	}, nil)
}

// weatherTaskAt is the weather task whose troll stands at
// (x, y) (Weather taskAt).
func (s *shared) weatherTaskAt(x, y int) *chartSpot {
	for _, spot := range s.spotsOfType("weather_troll") {
		sx, sy, ok := spotLocation(spot)
		if ok && chebyshev(sx, sy, x, y) <= weatherTrollRange {
			return spot
		}
	}
	return nil
}

// weatherStationTask is the task a held station belongs
// to (persisted): the troll it came from.
func (s *shared) weatherStationTask(p *game.Player) *chartSpot {
	key, _ := p.GetAttribute(attrWeatherStation).(string)
	if key == "" {
		return nil
	}
	return s.spotByKey(key)
}

type weatherStep struct {
	item int // 0 = an NPC line
	text string
}

func weatherChain(p *game.Player, steps []weatherStep) {
	builder := game.NewDialogueChainBuilder()
	for i, step := range steps {
		if step.item != 0 {
			builder.Add(game.NewItemStatementDialogue(i, step.item, step.text))
		} else {
			builder.Add(game.NewNpcDialogue(i, npcWeatherTroll, step.text).WithSpeakerName(weatherTrollName))
		}
	}
	p.GetDialogueManager().StartDialogues(builder)
}

func (s *shared) weatherCollectData(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	here := event.NPC.Location()
	spot := s.weatherTaskAt(here.X, here.Y)
	if spot == nil {
		return false
	}
	if sailingLevel(p) < weatherLevel {
		weatherChain(p, []weatherStep{{text: weatherTooLowText}})
		return true
	}
	own := s.weatherStationTask(p)
	inventory := p.Inventory()
	if inventory.Contains(itemStationFull) && own == spot {
		s.weatherHandIn(p, spot)
		return true
	}
	if inventory.Contains(itemStationFull) || (inventory.Contains(itemStationEmpty) && own != nil && own != spot) {
		text := weatherHaveOneText
		if own != nil && own != spot {
			text = weatherWrongTrollText
		}
		weatherChain(p, []weatherStep{{text: text}})
		return true
	}
	if inventory.Contains(itemStationEmpty) {
		weatherChain(p, []weatherStep{{text: weatherHaveOneText}})
		return true
	}
	// A full inventory isn't captured; the troll keeps
	// her station, as the other charting rewards do.
	if inventory.GetAddableAmount(game.NewItem(itemStationEmpty, 1)) < 1 {
		p.SendMessage(chartNoRoomText)
		return true
	}
	s.leaveHelm(p)
	inventory.Add(game.NewItem(itemStationEmpty, 1), true)
	p.SetAttribute(attrWeatherStation, spot.key)
	weatherChain(p, []weatherStep{{item: itemStationEmpty, text: weatherHandedText}, {text: weatherTakeItText}})
	return true
}

func (s *shared) weatherHandIn(p *game.Player, spot *chartSpot) {
	s.leaveHelm(p)
	p.Inventory().Delete(itemStationFull, 1)
	p.SetAttribute(attrWeatherStation, nil)
	s.completeChart(p, spot, []string{})
	weatherChain(p, []weatherStep{{item: itemStationFull, text: weatherHandedBackText}, {text: weatherTastyText}})
}

// weatherWindAt is which way the wind blows at (x, y):
// round the spot, bent in towards it, as one of 8
// directions (Weather windAt).
func weatherWindAt(spot *chartSpot, x, y int) string {
	sx, sy, _ := spotLocation2(spot)
	dx := x - sx
	dy := y - sy
	clockwise := !weatherCounterclockwise[spot.key]
	tx, ty := -dy, dx
	if clockwise {
		tx, ty = dy, -dx
	}
	degrees := math.Atan2(float64(ty), float64(tx))*180/math.Pi - weatherInwardDegrees
	if !clockwise {
		degrees = math.Atan2(float64(ty), float64(tx))*180/math.Pi + weatherInwardDegrees
	}
	index := int(math.Round(degrees/45)) % 8
	if index < 0 {
		index += 8
	}
	return weatherDirections[index]
}

func (s *shared) weatherTakeReading(p *game.Player, slot int) {
	here := s.boatRootLocation(p)
	spot := s.weatherStationTask(p)
	if spot == nil {
		spot = s.weatherNearestTask(here)
	}
	sx, sy, ok := spotLocation2(spot)
	if !ok {
		return
	}
	distance := chebyshev(sx, sy, here.X, here.Y)
	if distance > weatherSpotRange {
		p.SendMessage("The weather station reads that the wind is blowing toward the <col=3366ff>" + weatherWindAt(spot, here.X, here.Y) + "</col>.")
		return
	}
	s.leaveHelm(p)
	inventory := p.Inventory()
	at := slot
	if at < 0 || inventory.ItemAt(at).ID() != itemStationEmpty {
		at = inventory.GetSlotForItemID(itemStationEmpty)
	}
	if at < 0 {
		return
	}
	inventory.SetItem(at, game.NewItem(itemStationFull, 1))
	inventory.RefreshItems()
	p.SetAttribute(attrWeatherStation, spot.key)
	s.chartLater(1, func() {
		p.PerformAnimation(seqTroll, 0)
		weatherChain(p, []weatherStep{{item: itemStationFull, text: weatherFoundText}})
	})
}

// weatherNearestTask: a station with no troll of its own
// (one kept from before): the nearest task's.
func (s *shared) weatherNearestTask(here game.Location) *chartSpot {
	var best *chartSpot
	bestDistance := 1 << 30
	for _, spot := range s.spotsOfType("weather_troll") {
		sx, sy, ok := spotLocation2(spot)
		if !ok {
			continue
		}
		distance := chebyshev(sx, sy, here.X, here.Y)
		if distance < bestDistance {
			best = spot
			bestDistance = distance
		}
	}
	return best
}

// weatherWidenRange: the trolls stand ashore: from a
// deck they're used across the water.
func (s *shared) weatherWidenRange(event *plugins.NpcRouteEvent) {
	if event.NpcID != npcWeatherTroll {
		return
	}
	if manager := s.boatManager(); manager == nil || manager.GetBoatAboard(&event.Player.Mobile) == nil {
		return
	}
	event.Range = weatherDeckReach
}
