package agility

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// marks.go — marks of grace: the lap-end roll, the credit on
// pickup, and the logout/login aging pause, ported from
// Agility.plugin.js:402-521. The mark item id comes from the
// loaded tables (MarkOfGraceItem, resolved from gameval
// "grace" = 11849); the spawn is owner-only with a 1000-tick
// despawn, which is also how a course mark is recognized on
// pickup.

// clockMinute is the whole clock minute of the wall clock
// (Agility.plugin.js clockMinute).
func (s *shared) clockMinute() int64 {
	return s.now() / 60000
}

// rollMarkOfGrace rolls a lap's mark of grace
// (Agility.plugin.js:402-432): no marks or tiles, or the
// cooldown not yet expired, means none. The chance is the
// course's, else 2/6, cut to a fifth when the player's max
// Agility is 20 over the course level (unless the course
// waives the penalty, as Canifis does — a game bug the Wiki
// records). Content may set the chance through
// agility:mark-chance; a failed roll can still succeed on a
// completed diary tier's reroll chance, and another tier can
// shorten the cooldown to 2 minutes. The mark spawns on a
// random course tile with minigame:points and agility:mark
// (content may add to what spawns). Returns what spawned
// (the loot tracker's items for the lap).
func (s *shared) rollMarkOfGrace(player *game.Player, course *course) [][2]int {
	if s == nil || player == nil || course == nil || course.Marks == nil {
		return nil
	}
	marks := course.Marks
	if len(marks.Tiles) == 0 {
		return nil
	}
	minute := s.clockMinute()
	if minute < int64(attrIntValue(player, attrMarkCooldown)) {
		return nil
	}
	chance := markLapChance
	if marks.ChanceDen > 0 {
		chance = float64(marks.ChanceNum) / float64(marks.ChanceDen)
	}
	if marks.OverlevelPenalty && player.Skills() != nil {
		// marks.level is the course level in every transcribed
		// table (Al Kharid 20, Ape 48, Ardougne 90, Canifis
		// 40, Draynor 1, Falador 50, Pollnivneach 70, Rellekka
		// 80, Seers 60), so the course level is the threshold.
		if player.Skills().MaxLevel(game.SkillAgility) >= course.Level+markOverlevelThreshold {
			chance *= markOverlevelMultiplier
		}
	}
	req := &MarkChanceRequest{Player: player, Course: course.Key, Chance: chance}
	s.emitEvent(MarkChanceEventName, req)
	if !math.IsNaN(req.Chance) && !math.IsInf(req.Chance, 0) {
		chance = req.Chance
	}
	if mathRandFloat64() >= chance && mathRandFloat64() >= s.diaryBonusChance(player, marks.Rerolls) {
		return nil
	}
	short := mathRandFloat64() < s.diaryBonusChance(player, marks.ShortCooldown)
	cooldown := markCooldownMinutes
	if short {
		cooldown = markShortCooldownMinutes
	}
	player.SetAttribute(attrMarkCooldown, minute+int64(cooldown))
	tile := marks.Tiles[randIntn(len(marks.Tiles))]
	s.emitEvent(MinigamePointsEventName, &MinigamePointsRequest{Player: player, Minigame: "rooftop-agility", Points: 1})
	spawn := &MarkSpawnRequest{
		Player: player, Location: tile,
		Items: [][2]int{{s.markItemID(), 1}},
	}
	s.emitEvent(MarkEventName, spawn)
	if registerGroundItem != nil {
		for _, item := range spawn.Items {
			if item[1] <= 0 {
				continue
			}
			stack := game.NewItemOnGround(
				game.GroundItemSeenByPlayer, player.Username, tile,
				item[0], item[1], nil, false, -1, false, nil)
			stack.SetDespawnDelay(markDespawnTicks)
			registerGroundItem(stack)
			if item[0] == s.markItemID() {
				s.marks[player] = append(s.marks[player], stack)
			}
		}
	}
	return spawn.Items
}

// markItemID is the Mark of Grace item id from the loaded
// tables (0 when uninstalled: no mark spawns).
func (s *shared) markItemID() int {
	if s == nil || s.tables == nil {
		return 0
	}
	return s.tables.MarkOfGraceItem
}

// isCourseMark is whether a ground stack is a course mark
// (Agility.plugin.js:439-442): a Mark of Grace, owner-only,
// with the 1000-tick mark despawn. Dropped marks go public
// and age as usual, so they no longer count.
func (s *shared) isCourseMark(groundItem *game.ItemOnGround) bool {
	if groundItem == nil {
		return false
	}
	return groundItem.ItemID == s.markItemID() &&
		!groundItem.GoesGlobal &&
		groundItem.EffectiveDespawnDelay() == markDespawnTicks
}

// courseOfMark is the course whose mark tiles hold a location
// (Agility.plugin.js:444-447).
func (s *shared) courseOfMark(loc game.Location) *course {
	if s == nil || s.tables == nil {
		return nil
	}
	for _, c := range s.tables.Courses {
		if c == nil || c.Marks == nil {
			continue
		}
		for _, tile := range c.Marks.Tiles {
			if tile == loc {
				return c
			}
		}
	}
	return nil
}

// creditMarkTaken handles a taken ground item
// (Agility.plugin.js creditMarkTaken, via the
// ground-items:taken custom event): a credited course mark
// logs in the collection log, and a pickup (not a telegrab)
// may finish the lap. A mark whose pickup then failed leaves
// the mark down to be clicked again — the credit is what
// counts, and the transfer only emits after crediting.
func (s *shared) creditMarkTaken(payload any) {
	if s == nil {
		return
	}
	event, ok := payload.(*listeners.GroundItemsTakenEvent)
	if !ok || event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if event.ItemID != s.markItemID() || event.Amount <= 0 {
		return
	}
	if !s.isCourseMark(event.GroundItem) {
		return
	}
	course := s.courseOfMark(event.GroundItem.Position)
	if course == nil {
		return
	}
	// Phase 246: credited course marks count lifetime.
	event.Player.SetAttribute(marksCollectedAttr246,
		attrIntValue(event.Player, marksCollectedAttr246)+event.Amount)
	s.emitEvent(CollectionLogObtainEventName, &CollectionLogObtainEvent{
		Player: event.Player, ItemID: event.ItemID, Amount: event.Amount,
	})
	if event.Source != "pickup" {
		return
	}
	s.finishLapOnFind(event.Player, course)
}

// courseFindTaken handles a course find that isn't a mark
// (Agility.plugin.js courseFindTaken, via the
// agility:course-find-taken custom event): the Colossal Wyrm
// courses' termites finish the lap as a mark does.
func (s *shared) courseFindTaken(payload any) {
	if s == nil {
		return
	}
	event, ok := payload.(*CourseFindTakenEvent)
	if !ok || event == nil || event.Player == nil || s.tables == nil {
		return
	}
	for _, c := range s.tables.Courses {
		if c != nil && c.Key == event.Course {
			s.finishLapOnFind(event.Player, c)
			return
		}
	}
}

// finishLapOnFind pays a find that finishes the lap
// (Agility.plugin.js finishLapOnFind): content may make the
// find finish the lap through agility:mark-taken; the lap is
// then recorded and paid as the last obstacle would, and the
// request's items go to the inventory (the floor when it has
// no room).
func (s *shared) finishLapOnFind(player *game.Player, course *course) {
	if s == nil || player == nil || course == nil {
		return
	}
	req := &MarkTakenRequest{Player: player, Course: course.Key}
	s.emitEvent(MarkTakenEventName, req)
	if !req.CompletesLap {
		return
	}
	clearProgress(player)
	s.completeLap(player, course)
	inv := player.Inventory()
	for _, item := range req.Items {
		if item[1] <= 0 {
			continue
		}
		added := 0
		if inv != nil {
			added = inv.GetAddableAmount(game.NewItem(item[0], item[1]))
			if added > item[1] {
				added = item[1]
			}
			if added > 0 {
				inv.Adds(item[0], added)
			}
		}
		if item[1] > added && registerGroundItem != nil {
			registerGroundItem(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, player.Username, player.Location(),
				item[0], item[1]-added, nil, true, -1, false, nil))
		}
	}
}

// pauseMarksOnLogout freezes the player's course marks on
// logout (Agility.plugin.js:515-517): while paused they
// neither age nor go public.
func (s *shared) pauseMarksOnLogout(event *plugins.PlayerLogoutEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	for _, stack := range s.marks[event.Player] {
		if stack != nil {
			stack.AgingPaused = true
		}
	}
}

// resumeMarksOnLogin unfreezes the player's course marks on
// login (Agility.plugin.js:519-521).
func (s *shared) resumeMarksOnLogin(event *plugins.PlayerLoginEvent) {
	if s == nil || event == nil || event.Player == nil {
		return
	}
	for _, stack := range s.marks[event.Player] {
		if stack != nil {
			stack.AgingPaused = false
		}
	}
}
