package thieving

import (
	"math/rand/v2"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// SoulChest (SoulChest.Thieving.js, 278 lines): the thieving
// chest in the Isle of Souls Dungeon (loc
// sw_dungeon_thieving_chest_closed, open variant
// sw_dungeon_thieving_chest_open), "Picklock". It runs on
// the minimal step-runner seam in steprunner.go, not the
// 474-line ObstacleRunner (PHASE56_PLAN.md §1.6).
//
// Deviations (plan §1.5/§6):
// - `treasure-trails:can-receive` and
//   `treasure-trails:clue-item` have no Go answerers, so a
//   medium clue is always receivable and always pays the
//   scroll (never the box).
// - The level refusal line is the file's own ("Ours: no
//   level refusal is captured, so the stalls' ... is used").
// - The trap's area sound plays at the player's tile via
//   PlayAreaSoundAt: movement is blocked for the run, so
//   the player is still on the tile the step was built at.

const (
	// soulLevel is the Thieving level (LEVEL, current level).
	soulLevel = 28
	// soulXPTenths is the XP per loot, in tenths (150).
	soulXPTenths = 1500
	// soulChanceLow / soulChanceHigh are the unlock chart
	// (CHANCE: -23/153 out of 256, Mod Ash); a lockpick
	// adds soulChanceLockpick to both.
	soulChanceLow      = -23
	soulChanceHigh     = 153
	soulChanceLockpick = 26
	// soulTrapChance is the trap chance on a failed roll
	// (TRAP_CHANCE: 1/6).
	soulTrapChance = 1.0 / 6.0
	// soulOpenTicks is the ticks an opened chest stays open
	// after the latest loot (OPEN_TICKS).
	soulOpenTicks = 2
	// soulTrapMinX / soulTrapMaxX / soulTrapMinY / soulTrapMaxY
	// are the trap's landing square (TRAP_AREA), north-east
	// of the dungeon entrance (2308, 2918).
	soulTrapMinX = 2321
	soulTrapMaxX = 2327
	soulTrapMinY = 2930
	soulTrapMaxY = 2936
	// soulAttemptSound / soulFailSound / soulUnlockSound /
	// soulLootSound / soulTrapSound are the step sounds
	// (SOUND).
	soulAttemptSound = 1243
	soulFailSound    = 2402
	soulUnlockSound  = 52
	soulLootSound    = 51
	soulTrapSound    = 200
	// soulTrapSoundRadius is the trap sound's radius
	// (TRAP_SOUND_RADIUS).
	soulTrapSoundRadius = 10
	// soulTrapGfxHeight is the teleport gfx height (92).
	soulTrapGfxHeight = 92
)

// soulState is one chest's open state, by tile (opened,
// SoulChest.Thieving.js: the open chests by tile: { closed,
// opened, token }).
type soulState struct {
	closed plugins.GameObject
	open   plugins.GameObject
	token  int
}

// soulSuccessChance is the unlock roll (successChance,
// SoulChest.Thieving.js:72-77): the skilling chart,
// low/high interpolated by level, out of 256, a lockpick
// adding 26 to both.
func soulSuccessChance(level int, lockpick bool) float64 {
	low, high := soulChanceLow, soulChanceHigh
	if lockpick {
		low += soulChanceLockpick
		high += soulChanceLockpick
	}
	value := 1 + int(float64(low)*float64(99-level)/98.0+float64(high)*float64(level-1)/98.0+0.5)
	if value < 0 {
		value = 0
	}
	if value > 256 {
		value = 256
	}
	return float64(value) / 256.0
}

// soulOutcome rolls the attempt's outcome (outcomeFor,
// SoulChest.Thieving.js:215-219): unlock on the chart,
// else a trap 1 time in 6, else a fail.
func (s *shared) soulOutcome(player *game.Player) string {
	if player == nil {
		return "fail"
	}
	lockpick := false
	if s != nil && s.tables != nil {
		lockpick = player.Inventory().Contains(s.tables.LockpickID)
	}
	if rand.Float64() < soulSuccessChance(thievingLevel(player), lockpick) {
		return "unlock"
	}
	if rand.Float64() < soulTrapChance {
		return "trap"
	}
	return "fail"
}

// soulClue resolves a rolled medium clue (clue,
// SoulChest.Thieving.js:96-108): one per tier, a scroll
// box after X Marks the Spot. No Go answerers exist, so a
// clue is always receivable and always pays the scroll.
func (s *shared) soulClue(player *game.Player, scrollID int) (int, bool) {
	if player == nil {
		return 0, false
	}
	canReceive := &TreasureTrailsCanReceiveRequest{Player: player, Tier: "medium"}
	if s.emit != nil {
		s.emit("treasure-trails:can-receive", canReceive)
	}
	if canReceive.Refused {
		if s.emit != nil {
			s.emit("treasure-trails:missed-clue", &TreasureTrailsMissedClueRequest{Player: player, Tier: "medium"})
		}
		return 0, false
	}
	award := &TreasureTrailsClueItemRequest{Player: player, ItemID: scrollID, Box: false}
	if s.emit != nil {
		s.emit("treasure-trails:clue-item", award)
	}
	return award.ItemID, true
}

// soulRollLoot rolls one row of the 20-row table, out of 200
// (rollLoot, SoulChest.Thieving.js:80-93): the amount is
// uniform in [min, max]; a medium clue goes through the
// treasure-trails services and is no loot when refused.
func (s *shared) soulRollLoot(player *game.Player) (int, int, bool) {
	if s == nil || s.tables == nil || len(s.tables.SoulLoot) == 0 || s.tables.SoulLootTotal <= 0 {
		return 0, 0, false
	}
	roll := rand.IntN(s.tables.SoulLootTotal)
	row := s.tables.SoulLoot[len(s.tables.SoulLoot)-1]
	for _, entry := range s.tables.SoulLoot {
		roll -= entry.Weight
		if roll < 0 {
			row = entry
			break
		}
	}
	amount := row.Min
	if row.Max > row.Min {
		amount += rand.IntN(row.Max - row.Min + 1)
	}
	if row.Key == "CLUE_SCROLL_MEDIUM_" {
		id, ok := s.soulClue(player, row.ID)
		if !ok {
			return 0, 0, false
		}
		return id, 1, true
	}
	return row.ID, amount, true
}

// soulFits answers whether the whole loot fits (fits,
// SoulChest.Thieving.js:111-113): a stack it joins, or a
// free slot per unstackable item.
func soulFits(player *game.Player, itemID, amount int) bool {
	if player == nil || itemID <= 0 || amount <= 0 {
		return false
	}
	return player.Inventory().GetAddableAmount(game.NewItem(itemID, amount)) >= amount
}

// soulGiveLoot hands the loot over (giveLoot,
// SoulChest.Thieving.js:115-122): the loot lands only when
// the whole item fits (the Wiki's "nothing whenever the
// player only has one free inventory slot, when two
// unstackable items would be awarded", applied to any loot
// that does not fit); the XP pays either way.
func (s *shared) soulGiveLoot(player *game.Player) {
	if player == nil {
		return
	}
	if itemID, amount, ok := s.soulRollLoot(player); ok && soulFits(player, itemID, amount) {
		player.Inventory().Add(game.NewItem(itemID, amount), false)
		player.Inventory().RefreshItems()
	}
	grantXp(player, soulXPTenths, 1)
	if s.emit != nil && s.tables != nil {
		s.emit("chest:opened", &ChestOpenedEvent{Player: player, ObjectID: s.tables.SoulChestID})
	}
}

// soulOpenChest shows the chest open for everyone until 2
// ticks after the latest loot (openChest,
// SoulChest.Thieving.js:124-141): the first open swaps the
// loc; each loot bumps the token, and the close task only
// closes when its token is still the latest.
func (s *shared) soulOpenChest(object plugins.GameObject, area *game.PrivateArea) {
	if s == nil || s.api == nil || object == nil || s.tables == nil {
		return
	}
	key := object.Location()
	state, ok := s.soul[key]
	if !ok {
		manager := s.api.GetObjectManager()
		if manager == nil {
			return
		}
		open := game.NewGameObject(s.tables.SoulChestOpenID, object.Location(), object.Type(), object.Face(), area)
		manager.ReplaceInPlace(object, open)
		state = &soulState{closed: object, open: open}
		s.soul[key] = state
	}
	state.token++
	token := state.token
	s.later(soulOpenTicks, func() {
		if state.token != token || s.soul[key] != state {
			return
		}
		delete(s.soul, key)
		if manager := s.api.GetObjectManager(); manager != nil {
			manager.ReplaceInPlace(state.open, state.closed)
		}
	})
}

// soulTrapTiles is the trap square's walkable tiles
// (trapTiles, SoulChest.Thieving.js:144-152): (2321,2930)
// and (2321,2931) hold a solid object — no landing in the
// captures is there. Without a region manager every tile
// reads walkable.
func (s *shared) soulTrapTiles() []game.Location {
	var tiles []game.Location
	for x := soulTrapMinX; x <= soulTrapMaxX; x++ {
		for y := soulTrapMinY; y <= soulTrapMaxY; y++ {
			loc := game.Location{X: x, Y: y, Z: 0}
			if s == nil || s.regionManager == nil || !s.regionManager.Blocked(loc) {
				tiles = append(tiles, loc)
			}
		}
	}
	return tiles
}

// soulTrapTile picks the trap landing (trapTile,
// SoulChest.Thieving.js:154-158): a random walkable tile
// of the square, or its far corner when there is none.
func (s *shared) soulTrapTile() game.Location {
	tiles := s.soulTrapTiles()
	if len(tiles) == 0 {
		return game.Location{X: soulTrapMaxX, Y: soulTrapMaxY, Z: 0}
	}
	return tiles[rand.IntN(len(tiles))]
}

// soulSteps builds the step list for an outcome (steps,
// SoulChest.Thieving.js:161-212): the shared start (the
// locked-chest animation, the attempt sound and line, the
// busy varbit a tick on), then the outcome's tail.
func (s *shared) soulSteps(player *game.Player, object plugins.GameObject, outcome string) []step {
	if s == nil || s.tables == nil {
		return nil
	}
	start := []step{
		{kind: stepAnim, animID: s.tables.LockedChestSeqID},
		{kind: stepSound, soundID: soulAttemptSound},
		{kind: stepMsg, msg: "You attempt to picklock the chest."},
		{kind: stepWait, wait: 1},
		{kind: stepVarbit, varbitID: s.tables.BusyVarbitID, varbitValue: 1},
		{kind: stepWait, wait: 1},
	}
	switch outcome {
	case "unlock":
		return append(start,
			step{kind: stepAnim, animID: s.tables.OpenChestSeqID, animDelay: 10},
			step{kind: stepSound, soundID: soulUnlockSound, soundDelay: 10},
			step{kind: stepMsg, msg: "You manage to unlock the chest."},
			step{kind: stepWait, wait: 1},
			step{kind: stepMsg, msg: "You steal some loot from the chest."},
			step{kind: stepRunFn, run: func(ctx *stepContext) {
				s.soulGiveLoot(ctx.Player)
				s.soulOpenChest(ctx.Object, ctx.Player.PrivateArea())
			}},
			step{kind: stepWait, wait: 1},
			step{kind: stepSound, soundID: soulLootSound, soundDelay: 15},
			step{kind: stepWait, wait: 1},
			step{kind: stepVarbit, varbitID: s.tables.BusyVarbitID, varbitValue: 0},
		)
	case "trap":
		at := player.Location()
		failed := []step{
			{kind: stepSound, soundID: soulFailSound},
			{kind: stepMsg, msg: "You fail to picklock the chest."},
		}
		tail := append([]step{
			{kind: stepAnim, animID: s.tables.CastTeleportSeq},
			{kind: stepGfx, gfxID: s.tables.TeleportGfxID, gfxHeight: soulTrapGfxHeight},
			{kind: stepAreaSound, areaSoundID: soulTrapSound, areaSoundAt: at, areaSoundRadius: soulTrapSoundRadius},
		}, failed...)
		return append(start, append(tail,
			step{kind: stepWait, wait: 2},
			step{kind: stepMsg, msg: "You have activated a trap on the chest."},
			step{kind: stepWait, wait: 1},
			step{kind: stepVarbit, varbitID: s.tables.BusyVarbitID, varbitValue: 0},
			step{kind: stepAnim, animID: -1},
			step{kind: stepTele, tele: s.soulTrapTile()},
		)...)
	default: // "fail"
		return append(start,
			step{kind: stepSound, soundID: soulFailSound},
			step{kind: stepMsg, msg: "You fail to picklock the chest."},
			step{kind: stepVarbit, varbitID: s.tables.BusyVarbitID, varbitValue: 0},
		)
	}
}

// soulPicklock is the Picklock handler (picklock,
// SoulChest.Thieving.js:221-245): a wrong id falls through
// (false); a player already mid-attempt — or mid-run — is
// swallowed; then the level refusal (current level); then
// the run, whose onFinish clears the busy varbit when the
// attempt is cut short (death, logout).
func (s *shared) soulPicklock(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil || s == nil || s.tables == nil {
		return false
	}
	if event.ObjectID != s.tables.SoulChestID {
		return false
	}
	player := event.Player
	if s.isStepBusy(player) {
		return true
	}
	if thievingLevel(player) < soulLevel {
		message(player, "You need a Thieving level of at least 28 to do this.")
		return true
	}
	loc := event.Object.Location()
	player.SetPositionToFace(&loc)
	outcome := s.soulOutcome(player)
	steps := s.soulSteps(player, event.Object, outcome)
	s.runSteps(player, event.Object, steps, func(completed bool) {
		if !completed {
			s.setVarbit(player, s.tables.BusyVarbitID, 0)
		}
	})
	return true
}
