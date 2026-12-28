package consumables

// ConsumableEffects.js (90 lines): the shared canonical
// effects for potions and restorative food, plus
// BlightedItems.js (37 lines): the blighted name predicate
// and the allowed-places rule the food/potion refusals
// call. Line citations are to the TS files at commit
// bfd81e3.

import (
	"math"

	"osrs-go-server/internal/game"
)

// restoreRunEnergy adds run energy (a percent) and sends
// the run-energy packet (ConsumableEffects.js:4-12): the
// units form (round(amount*100)) with the stamina status
// the registry reports.
func restoreRunEnergy(player *game.Player, amount float64) {
	if player == nil || math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return
	}
	player.AddRunEnergyUnits(int(math.Round(amount * 100)))
	player.SendRunEnergy(player.GetRunEnergyUnits(), player.IsRunning(), player.GetWeightKg(), player.StaminaTicks())
}

// curePoisonAndVenom clears poison and venom outright
// (ConsumableEffects.js:14-18). game.CurePoison also stops
// the poison effect and syncs the orb, which is the same
// observable state TS reaches through setPoisonDamage(0)
// + setVenomed(false) (the effect's next tick finds
// nothing to resume).
func curePoisonAndVenom(player *game.Player) {
	if player == nil {
		return
	}
	game.CurePoison(&player.Mobile)
}

// curePoison cures/reduces poison without immunity; venom
// is only converted to poison (ConsumableEffects.js:
// 20-34). damageReduction is in hits (Infinity for a full
// conversion): ordinary poison stores severity (its hit is
// floor((severity+4)/5)); a conversion turns the LAST
// venom hit dealt into poison at the lowest severity
// giving it, 5*hit-4, without also reducing it. The last
// venom hit is read before SetVenomed clears it.
func curePoison(player *game.Player, damageReduction float64) {
	if player == nil {
		return
	}
	stored := player.PoisonDamage()
	current := stored
	if current < 0 {
		current = 0
	}
	var severity int
	if player.IsVenomed() {
		last := current
		if lastVenom := player.LastVenomDamage(); lastVenom != nil {
			last = *lastVenom
		}
		severity = last*5 - 4
		if severity < 0 {
			severity = 0
		}
	} else {
		severity = current - int(damageReduction*5)
		if math.IsInf(damageReduction, 1) || severity < 0 {
			severity = 0
		}
	}
	player.SetPoisonDamage(severity)
	player.SetVenomed(false)
	if severity == 0 {
		// The affliction is gone: stop the effect and sync
		// the orb, as game.CurePoison does for a full cure.
		game.StopPoisonEffect(&player.Mobile)
		game.SyncPoisonOrb(&player.Mobile)
	} else {
		// A conversion leaves poison running; resume the
		// effect so its ticks continue (TS's setPoisonDamage
		// keeps the CombatPoisonEffect task alive).
		game.ResumePoisonEffect(&player.Mobile)
		game.SyncPoisonOrb(&player.Mobile)
	}
}

// boostSkill adds a boost of flat + percent of base to the
// current level, never past base + that boost
// (ConsumableEffects.js:41-49). A drained stat gains the
// boost from where it stands.
func boostSkill(player *game.Player, skill, flat int, percent float64) {
	skills := player.Skills()
	max := skills.MaxLevel(skill)
	current := skills.CurrentLevel(skill)
	boost := int(math.Floor(float64(max)*percent)) + flat
	cap := max + boost
	if current < cap {
		skills.IncreaseCurrentLevel(skill, boost, cap)
	}
}

// lowerSkillByCurrent lowers a skill by flat + percent of
// its current level, floored at minimum
// (ConsumableEffects.js:51-57).
func lowerSkillByCurrent(player *game.Player, skill, flat int, percent float64, minimum int) {
	skills := player.Skills()
	amount := int(math.Floor(float64(skills.CurrentLevel(skill))*percent)) + flat
	if amount > 0 {
		skills.DecreaseCurrentLevel(skill, amount, minimum)
	}
}

// lowerSkillByMax lowers a skill by flat + percent of its
// base level, floored at minimum (ConsumableEffects.js:
// 59-65).
func lowerSkillByMax(player *game.Player, skill, flat int, percent float64, minimum int) {
	skills := player.Skills()
	amount := int(math.Floor(float64(skills.MaxLevel(skill))*percent)) + flat
	if amount > 0 {
		skills.DecreaseCurrentLevel(skill, amount, minimum)
	}
}

// restoreSkillToBase restores a skill toward its base
// level by floor(flat + base*percent), never above it
// (restoreSkillToBaseWithFormula, ConsumableEffects.js:
// 67-77).
func restoreSkillToBase(player *game.Player, skill, flat int, percent float64) {
	skills := player.Skills()
	max := skills.MaxLevel(skill)
	if skills.CurrentLevel(skill) >= max {
		return
	}
	amount := int(math.Floor(float64(flat) + float64(max)*percent))
	if amount > 0 {
		skills.IncreaseCurrentLevel(skill, amount, max)
	}
}

// heal raises Hitpoints by amount, capped at base +
// extraCap (and never below the current level: an
// overhealed player keeps the excess)
// (Potions.plugin.js heal).
func heal(player *game.Player, amount, extraCap int) {
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	baseMax := skills.MaxLevel(game.SkillHitpoints)
	cap := baseMax + extraCap
	if extraCap < 0 {
		cap = baseMax
	}
	if current > cap {
		cap = current
	}
	skills.SetCurrentLevels(game.SkillHitpoints, clampInt(current+amount, 0, cap))
}

// damageButKeepAlive lowers Hitpoints by amount, never
// below 1 (Potions.plugin.js damageButKeepAlive).
func damageButKeepAlive(player *game.Player, amount int) {
	skills := player.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	if amount < 0 {
		amount = 0
	}
	next := current - amount
	if next < 1 {
		next = 1
	}
	skills.SetCurrentLevels(game.SkillHitpoints, next)
}

// ---- BlightedItems.js ----

// mageArenaBankRegion is MAGE_ARENA_BANK_REGION (10057):
// the cave reached by magearena_lever_to_cellar.
const mageArenaBankRegion = 10057

// blightedMinigames is BLIGHTED_MINIGAMES: the areas where
// blighted supplies work besides the Wilderness, PvP
// worlds and the Mage Arena bank (Ferox Enclave sits
// inside the levelled Wilderness strip, so the level
// check covers it).
var blightedMinigames = map[string]bool{
	"Castle Wars":       true,
	"Clan Wars":         true,
	"Soul Wars":         true,
	"BountyHunterLobby": true,
	"BountyHunterArena": true,
}

// isBlightedItemName is isBlightedItemName: blighted
// supplies are every item the cache names "Blighted ...".
func isBlightedItemName(name string) bool {
	return len(name) >= len("Blighted ") && name[:len("Blighted ")] == "Blighted "
}

// isBlightedItem is isBlightedItem: the item's cache name
// is blighted.
func (s *state) isBlightedItem(player *game.Player, itemID int) bool {
	return isBlightedItemName(s.itemName(player, itemID))
}

// allowsBlightedItems is allowsBlightedItems: a PvP world,
// the levelled Wilderness, the Mage Arena bank region, or
// a blighted minigame area. A missing Wilderness fails
// closed (the level reads 0).
func (s *state) allowsBlightedItems(player *game.Player) bool {
	if player == nil {
		return false
	}
	if s.tables != nil && s.tables.pvpWorld {
		return true
	}
	location := player.Location()
	if wilderness := s.wilderness(); wilderness != nil && wilderness.LevelAt(location.X, location.Y) > 0 {
		return true
	}
	if ((location.X>>6)<<8)|(location.Y>>6) == mageArenaBankRegion {
		return true
	}
	if area := player.Area(); area != nil && blightedMinigames[area.GetName()] {
		return true
	}
	return false
}
