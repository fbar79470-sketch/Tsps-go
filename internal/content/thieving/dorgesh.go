package thieving

import (
	"math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DorgeshKaanRichChest (DorgeshKaanRichChest.Thieving.js, 222
// lines): the 8 rich chests of Dorgesh-Kaan (loc
// dorgesh_rich_chest_closed, first and second floors),
// "Pick-lock".
//
// Deviations (plan §1.5/§6):
// - The chest objects the place() swap builds take the
//   player's private area; TS takes the current object's
//   area — the same tile in practice (the player stands
//   beside the chest).
// - The swap uses ReplaceInPlace (one loc_add_change) where
//   TS deregisters then registers; the visible effect is the
//   same.
// - `diary:is-complete` has no Go answerer, so the elite
//   Lumbridge diary reads incomplete and the wire always
//   comes as 1.
// - The refusal lines (level, lockpick, full inventory) are
//   the file's own ("Ours (nothing captured)") — the level
//   is the unboostable one, the chest stays full when the
//   inventory fills before the loot tick.

const (
	// dorgeshLevel is the Thieving level (LEVEL, unboostable).
	dorgeshLevel = 78
	// dorgeshXPTenths is the XP per loot, in tenths (650).
	dorgeshXPTenths = 6500
	// dorgeshRespawnTicks is the refill delay (RESPAWN_TICKS):
	// 499 ticks, the Wiki's 300 seconds.
	dorgeshRespawnTicks = 499
	// dorgeshAttemptSound is the pick-lock sound (ATTEMPT).
	dorgeshAttemptSound = 2419
	// dorgeshOpenSound is the open sound (OPEN).
	dorgeshOpenSound = 52
	// dorgeshBusyTick / dorgeshOpenTick / dorgeshLootTick /
	// dorgeshEmptyTick are the attempt ticks (TICK).
	dorgeshBusyTick  = 1
	dorgeshOpenTick  = 2
	dorgeshLootTick  = 4
	dorgeshEmptyTick = 7
)

// dorgeshState is one chest's emptied state, by tile
// (emptied, DorgeshKaanRichChest.Thieving.js: the set of
// chests looted and not yet refilled).
type dorgeshState struct {
	empty bool
}

// dorgeshAttempt is one player's running pick-lock attempt
// (attempts, DorgeshKaanRichChest.Thieving.js): the ended
// flag makes the end idempotent across the task's own stop
// and the engine's cancelTasks on a walk or another click.
type dorgeshAttempt struct {
	ended bool
}

// dorgeshHasLockpick answers whether the player carries a
// lockpick or a hair clip (hasLockpick,
// DorgeshKaanRichChest.Thieving.js:78-82).
func (s *shared) dorgeshHasLockpick(player *game.Player) bool {
	if player == nil || s == nil || s.tables == nil {
		return false
	}
	inv := player.Inventory()
	return inv.Contains(s.tables.LockpickID) || inv.Contains(s.tables.HairClipID)
}

// dorgeshEliteDone answers whether the elite Lumbridge &
// Draynor diary is complete (eliteDone,
// DorgeshKaanRichChest.Thieving.js:84-88): the
// "diary:is-complete" query, default false — no Go answerer
// exists, so the wire always comes as 1.
func (s *shared) dorgeshEliteDone(player *game.Player) bool {
	if player == nil {
		return false
	}
	req := &DiaryCompleteRequest{Player: player, Diary: "lumbridge", Tier: "elite"}
	if s.emit != nil {
		s.emit("diary:is-complete", req)
	}
	return req.Complete
}

// dorgeshRollLoot rolls one row of the 15-row table, each
// 1/15 (rollLoot, DorgeshKaanRichChest.Thieving.js:90-94):
// the cave goblin wire comes as 2 with the elite diary.
func (s *shared) dorgeshRollLoot(player *game.Player) (int, int) {
	if s == nil || s.tables == nil || len(s.tables.DorgeshLoot) == 0 {
		return 0, 0
	}
	row := s.tables.DorgeshLoot[rand.IntN(len(s.tables.DorgeshLoot))]
	amount := row.Amount
	if row.Key == "CAVE_GOBLIN_WIRE" && s.dorgeshEliteDone(player) {
		amount = 2
	}
	return row.ID, amount
}

// dorgeshPlace swaps the chest object at its tile for one
// with a new id (place, DorgeshKaanRichChest.Thieving.js:97-102).
func (s *shared) dorgeshPlace(current plugins.GameObject, id int, area *game.PrivateArea) plugins.GameObject {
	if s == nil || s.api == nil || current == nil {
		return nil
	}
	manager := s.api.GetObjectManager()
	if manager == nil {
		return nil
	}
	next := game.NewGameObject(id, current.Location(), current.Type(), current.Face(), area)
	manager.ReplaceInPlace(current, next)
	return next
}

// dorgeshEmptyChest opens the chest, empties it 3 ticks on,
// and refills it 499 ticks after that (emptyChest,
// DorgeshKaanRichChest.Thieving.js:105-113). Each chest
// empties and refills for everyone on its own.
func (s *shared) dorgeshEmptyChest(chest plugins.GameObject, area *game.PrivateArea) {
	if s == nil || s.tables == nil || chest == nil {
		return
	}
	key := chest.Location()
	state, ok := s.dorgesh[key]
	if !ok {
		state = &dorgeshState{}
		s.dorgesh[key] = state
	}
	state.empty = true
	open := s.dorgeshPlace(chest, s.tables.DorgeshOpenID, area)
	if open == nil {
		return
	}
	chestID := chest.ID()
	s.later(dorgeshEmptyTick-dorgeshLootTick, func() {
		empty := s.dorgeshPlace(open, s.tables.DorgeshEmptyID, area)
		if empty == nil {
			return
		}
		s.later(dorgeshRespawnTicks, func() {
			delete(s.dorgesh, key)
			s.dorgeshPlace(empty, chestID, area)
		})
	})
}

// dorgeshGive hands the loot over (give,
// DorgeshKaanRichChest.Thieving.js:120-127): what fits goes
// in the backpack, the rest lands under the player (the
// shared forceAdd helper: the elite pair of wire is two
// unstackable items, so with one free slot the second lands
// on the ground instead of being lost).
func (s *shared) dorgeshGive(player *game.Player, itemID, amount int) {
	if player == nil || itemID <= 0 || amount <= 0 {
		return
	}
	forceAdd(player, itemID, amount)
}

// dorgeshLoot resolves the loot tick (loot,
// DorgeshKaanRichChest.Thieving.js:129-136): the chest
// opens, the locked-chest animation, the line, the loot,
// the XP, and the diary task emit.
func (s *shared) dorgeshLoot(player *game.Player, chest plugins.GameObject, area *game.PrivateArea) {
	if player == nil || chest == nil || s == nil || s.tables == nil {
		return
	}
	s.dorgeshEmptyChest(chest, area)
	animate(player, s.tables.LockedChestSeqID, 0)
	spam(player, "You find treasure inside!")
	itemID, amount := s.dorgeshRollLoot(player)
	s.dorgeshGive(player, itemID, amount)
	grantXp(player, dorgeshXPTenths, 1)
	if s.emit != nil {
		s.emit("diary:task", &DiaryTaskRequest{Player: player, Diary: "lumbridge", Task: "steal-from-a-dorgesh-kaan-rich-chest"})
	}
}

// dorgeshEndAttempt frees a player mid-attempt (the task's
// stop override, DorgeshKaanRichChest.Thieving.js:165-171):
// the attempts entry drops and the busy varbit clears. The
// ended flag makes it idempotent — the engine's cancelTasks
// on a walk or another click and the task's own finish both
// end here.
func (s *shared) dorgeshEndAttempt(player *game.Player) {
	if player == nil || s == nil {
		return
	}
	attempt, ok := s.dorgeshAttempts[player]
	if !ok || attempt.ended {
		return
	}
	attempt.ended = true
	delete(s.dorgeshAttempts, player)
	if s.tables != nil {
		s.setVarbit(player, s.tables.BusyVarbitID, 0)
	}
}

// dorgeshStillThere answers whether the attempt may continue
// (stillThere, DorgeshKaanRichChest.Thieving.js:138-141):
// registered, alive, on the origin tile, in the same
// private area.
func dorgeshStillThere(player *game.Player, origin game.Location, area *game.PrivateArea) bool {
	if player == nil || !player.IsRegistered() {
		return false
	}
	if player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || player.IsDying() {
		return false
	}
	return player.Location() == origin && player.PrivateArea() == area
}

// dorgeshPickLock is the Pick-lock handler (pickLock,
// DorgeshKaanRichChest.Thieving.js:143-196): a wrong id or
// an emptied chest falls through (false); a second attempt
// while one runs is swallowed; then the level (max level),
// lockpick, and full-inventory refusals; then the 7-tick
// attempt keyed to the player index.
func (s *shared) dorgeshPickLock(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil || s == nil || s.tables == nil {
		return false
	}
	player := event.Player
	chest := event.Object
	if event.ObjectID != s.tables.DorgeshChestID {
		return false
	}
	if state, ok := s.dorgesh[chest.Location()]; ok && state.empty {
		return false
	}
	if _, running := s.dorgeshAttempts[player]; running {
		return true
	}
	if thievingMaxLevel(player) < dorgeshLevel {
		message(player, "You need a Thieving level of at least 78 to do this.")
		return true
	}
	if !s.dorgeshHasLockpick(player) {
		message(player, "You need a lockpick to pick this lock.")
		return true
	}
	if player.Inventory().IsFull() {
		player.Inventory().Full()
		return true
	}

	attempt := &dorgeshAttempt{}
	s.dorgeshAttempts[player] = attempt
	loc := chest.Location()
	player.SetPositionToFace(&loc)
	game.SendSound(player, game.NewSound(dorgeshAttemptSound, 1, 0, 0))
	spam(player, "You attempt to pick the lock.")
	spam(player, "You manage to pick the lock.")
	origin := player.Location()
	area := player.PrivateArea()
	elapsed := 0
	looted := false
	task := game.NewTask(1, func(cycle int64) bool {
		elapsed++
		emptied := false
		if state, ok := s.dorgesh[chest.Location()]; ok && state.empty {
			emptied = true
		}
		if !looted && (!dorgeshStillThere(player, origin, area) || emptied) {
			s.dorgeshEndAttempt(player)
			return true
		}
		switch elapsed {
		case dorgeshBusyTick:
			s.setVarbit(player, s.tables.BusyVarbitID, 1)
		case dorgeshOpenTick:
			spam(player, "You open the chest.")
			game.SendSound(player, game.NewSound(dorgeshOpenSound, 1, 0, 0))
		case dorgeshLootTick:
			if player.Inventory().IsFull() {
				player.Inventory().Full()
				s.dorgeshEndAttempt(player)
				return true
			}
			looted = true
			s.dorgeshLoot(player, chest, area)
		}
		if elapsed >= dorgeshEmptyTick {
			s.dorgeshEndAttempt(player)
			return true
		}
		return false
	})
	task.Key = player.Index
	task.OnStop = func() { s.dorgeshEndAttempt(player) }
	s.schedule(task)
	return true
}
