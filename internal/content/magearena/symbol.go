package magearena

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// symbol.go is Symbol.MageArena.js: the Enchanted symbol, Mage
// Arena II's locator. Activate reads how near the chosen god's
// follower is, and hurts. Locations rotate on
// ma2_timer_remaining (6062), 250 steps of 18 ticks spent in
// the Wilderness (about 45 minutes); once it runs out the next
// use only says the creatures have moved, then asks again. At
// "visibly shaking" the follower appears at its spawn tile.

const (
	timerVarbit     = 6062
	timerStart      = 250
	timerStepTicks  = 18
	symbolMinDamage = 8
	symbolMaxDamage = 16
	timerAttribute  = "mage-arena-ii:location-timer"
	locationsAttr   = "mage-arena-ii:locations"
	symbolNotHere   = "The symbol doesn't seem to work here, I should try using it in the Wilderness."
	symbolMoved     = "It appears the creatures have moved locations, the symbol glows slightly as it locates their new positions."
	symbolHurts     = "The power of the enchanted symbol hurts you in the process."
	symbolCancel    = "Cancel"
)

// spawnPoints are the Wiki map's 17 god-follower spawn points;
// each follower draws its own point from all of them.
var spawnPoints = [][2]int{
	{3172, 3898}, {3304, 3942}, {3296, 3876}, {3260, 3886}, {3233, 3909}, {3215, 3883},
	{3231, 3873}, {3276, 3842}, {3248, 3831}, {3261, 3800}, {3168, 3796}, {3158, 3842},
	{3022, 3831}, {3150, 3878}, {3334, 3903}, {3172, 3866}, {3282, 3821},
}

// temperatureBands: [below this many tiles, the temperature],
// hottest first; ice cold beyond.
var temperatureBands = []struct {
	below int
	name  string
}{
	{15, "visibly shaking and burns to the touch"},
	{30, "incredibly hot"},
	{70, "very hot"},
	{100, "hot"},
	{150, "warm"},
	{200, "cold"},
	{500, "very cold"},
}

func temperature(distance int) string {
	for _, band := range temperatureBands {
		if distance < band.below {
			return band.name
		}
	}
	return "ice cold"
}

// trackable: not yet with Kolodion during the miniquest, and
// never one whose remains are carried.
func (s *shared) trackable(p *game.Player) []*follower {
	stage := s.stageII(p)
	if stage != stageIIHunting && stage != stageIIComplete {
		return nil
	}
	var out []*follower
	for i := range followers {
		f := &followers[i]
		if !carriesRemains(p, f) && (stage == stageIIComplete || !holdsRemains(p, f)) {
			out = append(out, f)
		}
	}
	return out
}

func timerOf(p *game.Player) int {
	if p == nil {
		return 0
	}
	if n := attrInt(p.GetAttribute(timerAttribute)); n > 0 {
		return n
	}
	return 0
}

func (s *shared) setTimer(p *game.Player, value int) {
	p.SetAttribute(timerAttribute, value)
	sendVarbit(p, timerVarbit, value)
}

// followerLocation is one follower's chosen spawn point+tile.
type followerLocation struct {
	point int
	tile  [2]int
}

// locationsOf reads the saved locations attribute, normalising
// the JSON round-trip shape (map[string]any of maps).
func locationsOf(p *game.Player) map[string]followerLocation {
	if p == nil {
		return nil
	}
	switch saved := p.GetAttribute(locationsAttr).(type) {
	case map[string]followerLocation:
		return saved
	case map[string]any:
		out := map[string]followerLocation{}
		for key, raw := range saved {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			tile, ok := entry["tile"].([]any)
			if !ok || len(tile) != 2 {
				continue
			}
			out[key] = followerLocation{
				point: attrInt(entry["point"]),
				tile:  [2]int{attrInt(tile[0]), attrInt(tile[1])},
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	}
	return nil
}

func locationOf(p *game.Player, f *follower) (followerLocation, bool) {
	loc, ok := locationsOf(p)[f.god.key]
	return loc, ok
}

// rotate picks a fresh distinct point for each follower and
// its spawn tile there.
func (s *shared) rotate(p *game.Player) {
	indices := make([]int, len(spawnPoints))
	for i := range indices {
		indices[i] = i
	}
	chosen := map[string]followerLocation{}
	for i := range followers {
		f := &followers[i]
		pick := s.rand(len(indices))
		index := indices[pick]
		indices = append(indices[:pick], indices[pick+1:]...)
		tile := s.spawnTile(spawnPoints[index])
		xy := spawnPoints[index]
		if tile != nil {
			xy = [2]int{tile.X, tile.Y}
		}
		chosen[f.god.key] = followerLocation{point: index, tile: xy}
	}
	// Persist in the JSON-shaped form so a save round-trip
	// reads back identically.
	saved := map[string]any{}
	for key, loc := range chosen {
		saved[key] = map[string]any{
			"point": loc.point,
			"tile":  []any{loc.tile[0], loc.tile[1]},
		}
	}
	p.SetAttribute(locationsAttr, saved)
	// A follower still up at its old place goes.
	s.dismissFor(p)
	s.mu.Lock()
	delete(s.lastReadings, p)
	s.mu.Unlock()
	s.setTimer(p, timerStart)
	s.startTimer(p)
}

// startTimer counts the location timer down by one every 18
// ticks the player spends in the Wilderness.
func (s *shared) startTimer(p *game.Player) {
	s.mu.Lock()
	if s.ticking[p] || timerOf(p) <= 0 {
		s.mu.Unlock()
		return
	}
	s.ticking[p] = true
	s.mu.Unlock()
	s.every(timerStepTicks, func() bool {
		if !p.IsRegistered() || timerOf(p) <= 0 {
			s.mu.Lock()
			delete(s.ticking, p)
			s.mu.Unlock()
			return false
		}
		if s.inWilderness(p) {
			s.setTimer(p, timerOf(p)-1)
		}
		return true
	})
}

// readingFor measures the Chebyshev distance to the follower's
// spawn tile and words the temperature change.
func (s *shared) readingFor(p *game.Player, f *follower) (int, string) {
	loc, _ := locationOf(p, f)
	at := p.Location()
	current := max(abs(at.X-loc.tile[0]), abs(at.Y-loc.tile[1]))
	s.mu.Lock()
	readings := s.lastReadings[p]
	if readings == nil {
		readings = map[string]int{}
		s.lastReadings[p] = readings
	}
	previous, seen := readings[f.god.key]
	readings[f.god.key] = current
	s.mu.Unlock()
	change := ""
	if seen {
		switch {
		case current < previous:
			change = ", and warmer than last time"
		case current > previous:
			change = ", but colder than last time"
		default:
			change = ", and the same temperature as last time"
		}
	}
	return current, fmt.Sprintf("The enchanted symbol is %s%s.", temperature(current), change)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// locate gives one reading: the temperature, the blood
// sacrifice, and the follower at the spot.
func (s *shared) locate(p *game.Player, f *follower) {
	current, text := s.readingFor(p, f)
	p.SendMessage(text)
	p.SendMessage(symbolHurts)
	damage := symbolMinDamage + s.rand(symbolMaxDamage-symbolMinDamage+1)
	p.GetCombat().HitQueue().AddPendingDamage(
		[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	if current < temperatureBands[0].below {
		loc, _ := locationOf(p, f)
		s.summon(p, f, loc.point, loc.tile)
	}
}

type symbolChoice struct {
	shared  *shared
	player  *game.Player
	options []*follower
}

func (c symbolChoice) ExecuteOption(option game.DialogueOption) {
	sendInterfaceRemoval(c.player)
	index := int(option) - 1
	if index >= 0 && index < len(c.options) {
		c.shared.locate(c.player, c.options[index])
	}
}

func (s *shared) askOrLocate(p *game.Player) {
	options := s.trackable(p)
	if len(options) == 1 {
		s.locate(p, options[0])
		return
	}
	labels := make([]string, 0, len(options)+1)
	for _, f := range options {
		labels = append(labels, f.god.name)
	}
	labels = append(labels, symbolCancel)
	menu := game.NewOptionDialogue(0,
		symbolChoice{shared: s, player: p, options: options}, labels...).
		SetTitle("Select an option")
	chain := game.NewDialogueChainBuilder().Add(menu)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (s *shared) moved(p *game.Player) {
	p.SendMessage(symbolMoved)
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, symbolMoved)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.askOrLocate(p)
		})))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (s *shared) activateSymbol(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != enchantedSymbol {
		return false
	}
	p := event.Player
	if !s.inWilderness(p) {
		p.SendMessage(symbolNotHere)
		return true
	}
	if len(s.trackable(p)) == 0 {
		return true
	}
	allLocated := true
	for i := range followers {
		if _, ok := locationOf(p, &followers[i]); !ok {
			allLocated = false
		}
	}
	if !allLocated {
		s.rotate(p)
	} else if timerOf(p) <= 0 {
		s.rotate(p)
		s.moved(p)
		return true
	}
	s.askOrLocate(p)
	return true
}

// symbolDestroyPrompt words the destroy warning.
func (s *shared) symbolDestroyPrompt(payload any) {
	prompt, ok := payload.(map[string]any)
	if !ok {
		return
	}
	if id, _ := prompt["itemId"].(int); id == enchantedSymbol {
		prompt["warning"] = "Kolodion will offer you a replacement at the Mage Arena bank."
	}
}

func (s *shared) resumeTimer(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	sendVarbit(event.Player, timerVarbit, timerOf(event.Player))
	s.startTimer(event.Player)
}

func (s *shared) registerSymbol(api *plugins.Api) {
	api.PersistAttribute(timerAttribute, 0)
	api.PersistAttribute(locationsAttr)
	api.OnItemActionNamed("Enchanted symbol", map[string]plugins.ItemActionHandler{
		"Activate": s.activateSymbol,
	}, nil)
	api.OnCustomEvent("destroy-item:prompt", s.symbolDestroyPrompt)
	api.OnPlayerLogin(s.resumeTimer)
}
