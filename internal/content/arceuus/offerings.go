// The Arceuus offerings (ArceuusOfferings.ts): Sinister
// Offering offers bones, Demonic Offering offers ashes —
// each up to three items, at 300% of the burying/scattering
// XP, restoring Prayer points per item.
package arceuus

import (
	"osrs-go-server/internal/game"
)

// Item ids for the offering tables, resolved from the TS
// ItemIds enum (elvarg/util/IdEnums.ts re-exports
// ItemIdentifiers): the line citations are ItemIdentifiers.ts.
// They cross-check against the Prayer package's gameval
// rows (bones, wolf_bones, ..., dragon_bones_superior;
// fiendish_ashes ... infernal_ashes), whose cache-resolved
// ids are the same numbers.
const (
	itemBones               = 526   // BONES, ItemIdentifiers.ts:525
	itemWolfBones           = 2859  // WOLF_BONES, :2737
	itemMonkeyBones         = 3183  // MONKEY_BONES, :3026
	itemBatBones            = 530   // BAT_BONES, :529
	itemBigBones            = 532   // BIG_BONES, :531
	itemJogreBones          = 3125  // JOGRE_BONES, :2968
	itemWyrmlingBones       = 28899 // WYRMLING_BONES, :26784
	itemZogreBones          = 4812  // ZOGRE_BONES, :4313
	itemShaikahanBones      = 3123  // SHAIKAHAN_BONES, :2966
	itemBabydragonBones     = 534   // BABYDRAGON_BONES, :533
	itemWyrmBones           = 22780 // WYRM_BONES, :21027
	itemStrykewyrmBones     = 31726 // STRYKEWYRM_BONES, :29402
	itemDragonBones         = 536   // DRAGON_BONES, :535
	itemWyvernBones         = 6812  // WYVERN_BONES, :6045 (the bones, not their note)
	itemDrakeBones          = 22783 // DRAKE_BONES, :21030
	itemFayrgBones          = 4830  // FAYRG_BONES, :4331
	itemLavaDragonBones     = 11943 // LAVA_DRAGON_BONES, :10408
	itemRaurgBones          = 4832  // RAURG_BONES, :4333
	itemFrostDragonBones    = 31729 // FROST_DRAGON_BONES, :29405
	itemHydraBones          = 22786 // HYDRA_BONES, :21033
	itemDagannothBones      = 6729  // DAGANNOTH_BONES, :5964
	itemOurgBones           = 4834  // OURG_BONES, :4335
	itemSuperiorDragonBones = 22124 // SUPERIOR_DRAGON_BONES, :20406
	itemFiendishAshes       = 25766 // FIENDISH_ASHES, :23779
	itemVileAshes           = 25769 // VILE_ASHES, :23782
	itemMaliciousAshes      = 25772 // MALICIOUS_ASHES, :23785
	itemAbyssalAshes        = 25775 // ABYSSAL_ASHES, :23788
	itemInfernalAshes       = 25778 // INFERNAL_ASHES, :23791
)

// boneXP is BONE_XP (ArceuusOfferings.ts:9-18): Sinister
// Offering's bones and their burying XP, in tenths (Wiki:
// Sinister Offering's table, 300% a bone at the cast). Long
// and curved bones were removed in 2023; wyvern bones are
// 6812, not their note.
var boneXP = map[int]int{
	itemBones: 45, itemWolfBones: 45, itemMonkeyBones: 50, itemBatBones: 53, // :10
	itemBigBones: 150, itemJogreBones: 150, itemWyrmlingBones: 210, itemZogreBones: 225, // :11
	itemShaikahanBones: 250, itemBabydragonBones: 300, itemWyrmBones: 500, // :12
	itemStrykewyrmBones: 600, itemDragonBones: 720, itemWyvernBones: 720, itemDrakeBones: 800, // :13
	itemFayrgBones: 840, itemLavaDragonBones: 850, itemRaurgBones: 960, // :14
	itemFrostDragonBones: 1000, itemHydraBones: 1100, itemDagannothBones: 1250, // :15
	itemOurgBones: 1400, itemSuperiorDragonBones: 1500, // :16
}

// ashXP is ASH_XP (ArceuusOfferings.ts:28-31): Demonic
// Offering's ashes and their scattering XP, in tenths
// (Wiki: Demonic Offering's table, 300% an ash at the
// cast). Eldritch ashes are Akkha's remains from the Tombs
// of Amascut, not on the table.
var ashXP = map[int]int{
	itemFiendishAshes: 100, itemVileAshes: 250, itemMaliciousAshes: 650, // :29
	itemAbyssalAshes: 850, itemInfernalAshes: 1100, // :30
}

// twoPointBones is TWO_POINT_BONES (ArceuusOfferings.ts:
// 20-22): two Prayer points for these, one for every other
// set (Wiki: Sinister Offering).
var twoPointBones = map[int]bool{
	itemOurgBones: true, itemDagannothBones: true,
	itemHydraBones: true, itemSuperiorDragonBones: true,
}

// superiorDragonPrayerLevel is the Prayer level superior
// dragon bones need to be offered (ArceuusOfferings.ts:43:
// 70 Prayer is needed to offer them, not to cast).
const superiorDragonPrayerLevel = 70

// offeringMaxItems and offeringMultiplier are the offer()
// call shape (ArceuusOfferings.ts:54,58: 3 items, 300%).
const (
	offeringMaxItems   = 3
	offeringMultiplier = 3
)

// hasDemonicRemains is ArceuusOfferings.hasDemonicRemains:
// any ash in the inventory.
func hasDemonicRemains(player *game.Player) bool {
	return hasAnyOf(player, ashXP)
}

// hasBones is ArceuusOfferings.hasBones: any bone in the
// inventory.
func hasBones(player *game.Player) bool {
	return hasAnyOf(player, boneXP)
}

func hasAnyOf(player *game.Player, table map[int]int) bool {
	if player == nil || player.Inventory() == nil {
		return false
	}
	for _, item := range player.Inventory().GetValidItems() {
		if _, ok := table[item.ID()]; ok {
			return true
		}
	}
	return false
}

// sinisterRefusal is ArceuusOfferings.sinisterRefusal: the
// refusal before any runes are spent — below 70 Prayer with
// only superior dragon bones to offer. "" when the cast may
// proceed (TS null).
func sinisterRefusal(player *game.Player) string {
	if player == nil || player.Inventory() == nil || player.Skills() == nil {
		return ""
	}
	lowPrayer := player.Skills().MaxLevel(game.SkillPrayer) < superiorDragonPrayerLevel
	if !lowPrayer {
		return ""
	}
	others := false
	hasSuperior := false
	for _, item := range player.Inventory().GetValidItems() {
		if item.ID() == itemSuperiorDragonBones {
			hasSuperior = true
		} else if _, ok := boneXP[item.ID()]; ok {
			others = true
		}
	}
	if !others && hasSuperior {
		return "You require a Prayer level of 70 to do that."
	}
	return ""
}

// sinisterOffering is ArceuusOfferings.sinister: superior
// dragon bones are excluded below 70 Prayer; the rest offer
// at 300% with the two-point bones restoring 2.
func sinisterOffering(player *game.Player) {
	lowPrayer := player != nil && player.Skills() != nil &&
		player.Skills().MaxLevel(game.SkillPrayer) < superiorDragonPrayerLevel
	offer(player, func(id int) int {
		if id == itemSuperiorDragonBones && lowPrayer {
			return 0
		}
		return boneXP[id]
	}, func(id int) int {
		if twoPointBones[id] {
			return 2
		}
		return 1
	})
}

// demonicOffering is ArceuusOfferings.demonic: the ashes
// offer at 300%; infernal ashes restore 2, the rest 1.
func demonicOffering(player *game.Player) {
	offer(player, func(id int) int { return ashXP[id] }, func(id int) int {
		if id == itemInfernalAshes {
			return 2
		}
		return 1
	})
}

// offer is ArceuusOfferings.offer: up to three items (the
// first three valid inventory entries the table prices,
// one each), the Prayer XP at 300%, and the Prayer points
// restored, capped at the max Prayer level. The XP grant
// sums tenths before one truncated whole-XP grant
// (residual (b)). False (with the remains message) when
// nothing offers — unreachable behind the handleSpell
// pre-check, kept as TS keeps it.
func offer(player *game.Player, xpOf func(id int) int, restoreOf func(id int) int) bool {
	if player == nil || player.Inventory() == nil || player.Skills() == nil {
		return false
	}
	inv := player.Inventory()
	var items []game.Item
	for _, item := range inv.GetValidItems() {
		if xpOf(item.ID()) > 0 {
			items = append(items, item)
			if len(items) >= offeringMaxItems {
				break
			}
		}
	}
	if len(items) == 0 {
		player.SendMessage(noRemainsMessage)
		return false
	}
	prayerTenths := 0
	prayerPoints := 0
	for _, item := range items {
		// The id before the delete: deleting a slot's last
		// one empties it (id -1), which paid nothing (TS
		// comment, ArceuusOfferings.ts:68).
		id := item.ID()
		inv.DeleteNumber(id, 1)
		prayerTenths += xpOf(id) * offeringMultiplier
		prayerPoints += restoreOf(id)
	}
	skills := player.Skills()
	skills.AddExperiences(game.SkillPrayer, prayerTenths/10)
	skills.IncreaseCurrentLevel(game.SkillPrayer, prayerPoints, skills.MaxLevel(game.SkillPrayer))
	return true
}
