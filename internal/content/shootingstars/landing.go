// When and where stars land (Landing.ShootingStars.js):
// one star per world, a new one every 90 +/- 15 minutes
// (the ShootingStars:intervalMinutes config changes the
// 90), the first 20-50 minutes after the server starts. A
// new star replaces one still standing. Its size is 6-9
// by the crash chances. Rolls exclude Darkmeyer; repeating
// the previous site sends the star there instead. The
// ShootingStars:announce config (off by default) adds a
// game message to everyone when one lands. ::star (owner)
// shows the current star, or forces one down.
package shootingstars

import (
	"fmt"
	"math"
	"strconv"

	"osrs-go-server/internal/game"
)

// randomBetween draws uniformly in [min, max)
// (Landing.randomBetween).
func randomBetween(min, max float64, rand func() float64) float64 {
	return min + rand()*(max-min)
}

// nextInterval is the ticks until the next landing
// (Landing.nextInterval).
func (s *stars) nextInterval() int {
	jitter := float64(IntervalJitterMinutes)
	return minutesToTicks(s.intervalMinutes() + randomBetween(-jitter, jitter, s.roll))
}

// rollSize rolls a crashing size by the crash chances
// (Landing.rollSize).
func rollSize(rand func() float64) int {
	total := 0
	for _, row := range sizeRows {
		if row.CrashChance > 0 {
			total += row.CrashChance
		}
	}
	pick := rand() * float64(total)
	last := 0
	for _, row := range sizeRows {
		if row.CrashChance <= 0 {
			continue
		}
		last = row.Size
		pick -= float64(row.CrashChance)
		if pick < 0 {
			return row.Size
		}
	}
	return last
}

// rollSite rolls the next landing site (Landing.rollSite):
// regular rolls exclude Darkmeyer, and a repeated roll
// redirects there.
func rollSite(rand func() float64, lastSiteIndex int) int {
	index := int(math.Floor(rand() * float64(len(siteRows)-1)))
	if index >= darkmeyerSiteIndex {
		index++
	}
	if index == lastSiteIndex {
		return darkmeyerSiteIndex
	}
	return index
}

// announce tells everyone online where the star landed,
// when the announce config is on (Landing.announce).
func (s *stars) announce(star *starState) {
	if !s.announceEnabled() {
		return
	}
	message := fmt.Sprintf("A shooting star has landed in %s.", star.site.Region)
	for _, player := range s.players() {
		if player != nil && !player.IsPlayerBot() {
			player.SendMessage(message)
		}
	}
}

// landNow lands a star at the upcoming site at a rolled
// size, then schedules the next (Landing.landNow).
func (s *stars) landNow() *starState {
	siteIndex := s.upcomingSite()
	return s.landNowAt(siteIndex, rollSize(s.roll), &s.tables.Sites[siteIndex])
}

// landNowAt lands a star at site/size and schedules the
// next landing (Landing.landNow with explicit arguments).
func (s *stars) landNowAt(siteIndex, size int, site *Site) *starState {
	star := s.land(site, size, siteIndex)
	if star != nil {
		s.announce(star)
	}
	s.ticksToLanding = s.nextInterval()
	s.nextSiteIndex = rollSite(s.roll, s.lastSiteIndex)
	return star
}

// upcomingSite is the next star's site, rolled when the
// one before lands so a telescope can see it coming
// (Landing.upcomingSite).
func (s *stars) upcomingSite() int {
	if s.nextSiteIndex < 0 || s.nextSiteIndex >= len(s.tables.Sites) {
		s.nextSiteIndex = rollSite(s.roll, s.lastSiteIndex)
	}
	return s.nextSiteIndex
}

// forecast answers "shooting-stars:forecast"
// (Landing.forecast): the next landing's region and the
// minutes until it lands — what a player-owned house's
// telescope sees.
func (s *stars) forecast(payload any) {
	if !s.tablesOK() {
		return
	}
	site := s.tables.Sites[s.upcomingSite()]
	minutes := float64(s.ticksToLanding) / TicksPerMinute
	switch request := payload.(type) {
	case *ForecastRequest:
		if request != nil {
			request.Region = site.Region
			request.Minutes = minutes
		}
	case map[string]any:
		request["region"] = site.Region
		request["minutes"] = minutes
	}
}

// describe renders the ::star report (Landing.describe).
func (s *stars) describe(star *starState) string {
	if star == nil {
		return fmt.Sprintf("No star has landed. The next lands in %d minutes.",
			int(math.Ceil(float64(s.ticksToLanding)/TicksPerMinute)))
	}
	state := ""
	if star.landingTicks > 0 {
		state = "landing"
	} else {
		state = fmt.Sprintf("size %d, %d%% mined", star.size, star.percent)
	}
	foundBy := "nobody yet"
	if star.discovered {
		foundBy = star.discoveredBy
	}
	return fmt.Sprintf("Star at %s, %s (%d, %d, %d): %s, found by %s.",
		star.site.Name, star.site.Region, star.x, star.y, star.z, state, foundBy)
}

// starCommand is ::star | ::star spawn [size] [here |
// site number] (Landing.starCommand), OWNER only.
func (s *stars) starCommand(event *game.CommandEvent) bool {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return false
	}
	s.ensureTask()
	player := event.Player
	args := event.Parts
	if len(args) > 0 {
		args = args[1:]
	}
	if len(args) == 0 || args[0] != "spawn" {
		player.SendMessage(s.describe(s.star))
		return true
	}
	size, sizeOK := 0, false
	if len(args) > 1 {
		size, sizeOK = parseIntPrefix(args[1])
	}
	sized := size
	if !sizeOK || sizeEntry(sized) == nil {
		sized = rollSize(s.roll)
	}
	var star *starState
	if len(args) > 2 && args[2] == "here" {
		at := player.Location()
		site := Site{Region: "the owner's tile", Name: "::star spawn here", X: at.X + 1, Y: at.Y, Z: at.Z}
		star = s.landNowAt(-1, sized, &site)
	} else {
		siteNumber, siteOK := -1, false
		if len(args) > 2 {
			siteNumber, siteOK = parseIntPrefix(args[2])
		}
		if !siteOK || siteNumber < 0 || siteNumber >= len(s.tables.Sites) {
			siteNumber = rollSite(s.roll, s.lastSiteIndex)
		}
		star = s.landNowAt(siteNumber, sized, &s.tables.Sites[siteNumber])
	}
	player.SendMessage(s.describe(star))
	return true
}

// parseIntPrefix is Number.parseInt(text, 10): the
// leading integer, or not-ok when there is none.
func parseIntPrefix(text string) (int, bool) {
	end := 0
	if end < len(text) && (text[end] == '+' || text[end] == '-') {
		end++
	}
	start := end
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == start {
		return 0, false
	}
	value, err := strconv.Atoi(text[:end])
	return value, err == nil
}

// startScheduler starts the landing schedule
// (Landing.startScheduler): the first star lands 20-50
// minutes after startup, then the global task runs
// everything.
func (s *stars) startScheduler() {
	if s.schedulerStarted {
		return
	}
	s.schedulerStarted = true
	s.ticksToLanding = minutesToTicks(randomBetween(FirstLandingMinMinutes, FirstLandingMaxMinutes, s.roll))
	s.ensureTask()
}
