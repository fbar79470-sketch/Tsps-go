package runecrafting

// Pouch, combination and Dark Mage constants
// (Pouches.Runecrafting.js, Combination.Runecrafting.js).

const (
	// BANK_FILL_OP (Pouches.Runecrafting.js:44): the bank
	// side's cache param-595 action, Fill.
	bankFillOp = 9
	// SOUND_INVENTORY_FULL (Pouches.Runecrafting.js:43).
	inventoryFullSound = 2277
	// GUARDIAN_ESSENCE_TYPE (Pouches.Runecrafting.js:42).
	guardianEssenceType = 4
	// STITCH_CRAFTING / STITCH_RUNECRAFT / STITCH_XP
	// (Pouches.Runecrafting.js:398-400).
	stitchCraftingLevel  = 56
	stitchRunecraftLevel = 25
	stitchCraftingXP     = 1000
)

// stitchPouchKeys is STITCHED
// (Pouches.Runecrafting.js:397).
var stitchPouchKeys = []string{"small", "medium", "large", "giant"}

const (
	// DARK_MAGE_REPAIR_VARIANT (Pouches.Runecrafting.js:345).
	darkMageRepairVariant = "standard-dialogue-when-using-the-right-click-repair-option"
	// DARK_MAGE steps (Pouches.Runecrafting.js:346).
	darkMageHasDecayedStep  = "LQdAzp"
	darkMageNoneDecayedStep = "zxR0BW"
	darkMageRepairStep      = "ulwHnr"
)

const (
	// NECKLACE_ATTRIBUTE / NECKLACE_USES
	// (Combination.Runecrafting.js:19-20).
	bindingNecklaceAttr = "runecrafting:binding-necklace"
	bindingNecklaceUses = 16
	// IMBUE_ATTRIBUTE (Combination.Runecrafting.js:21).
	magicImbueUntilAttr = "lunar:magic-imbue-until"
	// SUCCESS_CHANCE (Combination.Runecrafting.js:22).
	combinationSuccessChance = 0.5
	// MEMBERS_MESSAGE (Combination.Runecrafting.js:127).
	membersOnlyMessage = "To use this item please login to a members' world."
)
