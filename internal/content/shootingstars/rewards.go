// Extra rewards from crashed stars
// (Rewards.ShootingStars.js). Clue geodes and the rock
// golem come from the "mining:success" event the mining
// loop emits. The uncut gem table is rolled before the
// stardust roll on every attempt: 1/256, or 1/64.2 with a
// charged amulet of glory (or the eternal one) worn. A
// hit gives a gem or nothing, never stardust and never
// experience.
package shootingstars

import (
	"regexp"

	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/game"
)

// chargedGloryPattern matches a charged glory: "Amulet of
// glory(1)".."(6)", their (t) versions, or the eternal
// glory (Rewards.CHARGED_GLORY).
var chargedGloryPattern = regexp.MustCompile(`^Amulet of (eternal glory|glory ?\(t?\d\))$`)

// wearsChargedGlory reports whether the player wears a
// charged glory (Rewards.wearsChargedGlory).
func (s *stars) wearsChargedGlory(player *game.Player) bool {
	if player == nil || player.Equipment() == nil || !s.tablesOK() {
		return false
	}
	amulet := player.Equipment().ItemAt(game.AmuletSlot)
	if amulet.ID() <= 0 || !amulet.IsValid() {
		return false
	}
	name, ok := s.tables.ItemName(amulet.ID())
	return ok && chargedGloryPattern.MatchString(name)
}

// pickGem picks one gem roll (Rewards.pickGem): the gem
// item id, or 0 for the nothing row.
func (s *stars) pickGem() int {
	total := 0
	for _, roll := range s.tables.GemRolls {
		total += roll.Weight
	}
	pick := s.roll() * float64(total)
	for _, roll := range s.tables.GemRolls {
		pick -= float64(roll.Weight)
		if pick < 0 {
			return roll.ItemID
		}
	}
	return 0
}

// rollGemTable rolls the gem table (Rewards.rollGemTable):
// true when the table took this attempt (a gem was given,
// or nothing).
func (s *stars) rollGemTable(player *game.Player) bool {
	chance := GemChance
	if s.wearsChargedGlory(player) {
		chance = GloryGemChance
	}
	if s.roll()*chance >= 1 {
		return false
	}
	gemID := s.pickGem()
	if gemID == 0 {
		return true
	}
	// An open gem bag takes it first ("storage:gather"),
	// then a free slot; with neither, the floor (TS's
	// forceAdd fallback; stardust stacks so mining goes
	// on with a full inventory). No gem-bag answerer
	// exists in Go yet (residual (c)).
	request := &woodcutting.StorageGatherRequest{
		Player: player,
		ItemID: gemID,
		Amount: 1,
		Skill:  game.SkillMining,
	}
	s.emitEvent("storage:gather", request)
	if request.Stored == 0 {
		forceAddItem(player, gemID, 1)
	}
	return true
}

// forceAddItem gives an item to the player, dropping the
// overflow on the ground (TS inventory.forceAdd; the
// mining deliverOre shape).
func forceAddItem(player *game.Player, itemID, amount int) {
	if player == nil || player.Inventory() == nil || amount <= 0 {
		return
	}
	item := game.NewItem(itemID, amount)
	accepted := player.Inventory().GetAddableAmount(item)
	if accepted > amount {
		accepted = amount
	}
	if accepted > 0 {
		kept := item
		kept.SetAmount(accepted)
		player.Inventory().Add(kept, true)
	}
	if accepted < amount {
		rest := item
		rest.SetAmount(amount - accepted)
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(rest, player.Location(), player)
		}
	}
}
