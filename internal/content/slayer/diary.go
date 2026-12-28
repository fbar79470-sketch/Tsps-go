package slayer

// MorytaniaDiary (MorytaniaDiary.Slayer.js): the Morytania
// Diary's Slayer reward (Wiki, Morytania Diary rewards):
// 2.5% / 5% / 7.5% / 10% more Slayer experience "in the
// Slayer Tower while on a Slayer task", for the easy /
// medium / hard / elite diary. It is a diary reward of its
// own, listed apart from the legs, so wearing the legs does
// not matter. The tier being complete is what counts, as the
// Elite Karamja Diary's Tokkul does (diary:is-complete).
// Tasks asks for the boost of a kill it has already counted
// as on task.
//
// "In the Slayer Tower" is the floors (Slayer area 9's first
// box, slayer-areas.json), the basement (SlayerTower's
// bounds) and the Grotesque Guardians' roof (Dusk's 1,350 XP
// also gets the diary's bonus, Wiki: Grotesque Guardians).
// Which of these the Wiki's "in the Slayer Tower" means for
// the basement is inferred.
//
// Bounds (transcribed with citations):
//   - Slayer Tower basement [3392, 3455, 9920, 9983, 3]:
//     ~/workspace/tsps-bfd81e3/server/plugins/areas/SlayerTower.plugin.js:23
//     (BASEMENT).
//   - Grotesque Guardians roof [1680, 1710, 4560, 4590]:
//     ~/workspace/tsps-bfd81e3/server/plugins/bosses/data/grotesque-guardians.json:62
//     (roof bounds; the floor is [1689, 1704, 4567, 4582]).
//     Both are [minX, maxX, minY, maxY] in file order.
//   - Slayer Tower floors: Slayer area 9's first box from
//     slayer-areas.json ([3400, 3530, 3450, 3580] in
//     [minX, minY, maxX, maxY] order).
//
// diary:is-complete has no Go producer yet, so the boost is 1
// until diaries exist (see gap 37).

import (
	"osrs-go-server/internal/game"
)

const (
	// slayerTowerArea is the Slayer Tower's area id (9).
	slayerTowerArea = 9
	// morytaniaDiary is the diary key for diary:is-complete.
	morytaniaDiary = "morytania"
)

// slayerTowerBasement is SlayerTower.plugin.js' BASEMENT
// bounds, [minX, maxX, minY, maxY, z].
var slayerTowerBasement = [5]int{3392, 3455, 9920, 9983, 3}

// grotesqueGuardiansRoof is grotesque-guardians.json's roof
// bounds, [minX, maxX, minY, maxY].
var grotesqueGuardiansRoof = [4]int{1680, 1710, 4560, 4590}

// diaryTiers are the diary tiers from the highest down, and
// the multiplier of each.
var diaryTiers = []struct {
	Tier       string
	Multiplier float64
}{
	{"elite", 1.1},
	{"hard", 1.075},
	{"medium", 1.05},
	{"easy", 1.025},
}

// DiaryCompleteEvent is the payload for diary:is-complete
// { player, diary, tier, complete }: whether the player
// completed a diary tier. No Go producer exists yet;
// unanswered stays incomplete.
type DiaryCompleteEvent struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// inSlayerTower reports whether a location is in the Slayer
// Tower (floors, basement, Guardians roof).
func (s *shared) inSlayerTower(loc game.Location) bool {
	if s.tables != nil {
		if area := s.tables.AreaByID[slayerTowerArea]; area != nil && len(area.Boxes) > 0 {
			box := area.Boxes[0]
			if loc.X >= box[0] && loc.X <= box[2] && loc.Y >= box[1] && loc.Y <= box[3] {
				return true
			}
		}
	}
	b := slayerTowerBasement
	if loc.X >= b[0] && loc.X <= b[1] && loc.Y >= b[2] && loc.Y <= b[3] && loc.Z == b[4] {
		return true
	}
	r := grotesqueGuardiansRoof
	return loc.X >= r[0] && loc.X <= r[1] && loc.Y >= r[2] && loc.Y <= r[3]
}

// diaryTierBoost is the multiplier of the highest Morytania
// Diary tier the player has completed (1 when none).
func (s *shared) diaryTierBoost(p *game.Player) float64 {
	for _, tier := range diaryTiers {
		req := &DiaryCompleteEvent{Player: p, Diary: morytaniaDiary, Tier: tier.Tier}
		s.ask("diary:is-complete", req)
		if req.Complete {
			return tier.Multiplier
		}
	}
	return 1
}

// diaryBoost is the Slayer XP multiplier for a counted
// on-task kill of npc by player.
func (s *shared) diaryBoost(p *game.Player, npc *game.NPC) float64 {
	if npc == nil || !s.inSlayerTower(npc.Location()) {
		return 1
	}
	return s.diaryTierBoost(p)
}

// registerDiary wires MorytaniaDiary (no handlers: the boost
// is pulled by Tasks).
func (s *shared) registerDiary() {}
