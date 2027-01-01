package smallbatch

// Phase 188 items: PegasianBoots, AvernicTreads,
// WeaponPoison, OrnateMaulHandle, GiantsoulAmulet,
// CrystalHalberd, Arclight, SoulreaperAxe. See
// batch188.go header for named gaps. SoulreaperAxe is
// the component Inspect/assembly entry only; the Behead
// special is a separate upstream unit not in this batch.

import (
	"encoding/json"
	"fmt"
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared item helpers ---------------------------------------------

func metaInt188(item game.Item, key string) (int, bool) {
	raw, ok := item.GetMetaValue(key)
	if !ok || len(raw) == 0 {
		return 0, false
	}
	var value int
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, true
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err == nil {
		if charges, ok := obj["charges"]; ok {
			return attrNumber(charges), true
		}
	}
	return 0, false
}

func setMetaInt188(item *game.Item, key string, value int) {
	raw, _ := json.Marshal(value)
	item.SetMetaValue(key, raw)
}

func setMetaCharges188(item *game.Item, key string, charges, infusion int, withInfusion bool) {
	obj := map[string]any{"charges": charges}
	if withInfusion {
		obj["infusion"] = infusion
	}
	raw, _ := json.Marshal(obj)
	item.SetMetaValue(key, raw)
}

func refresh188(p *game.Player) {
	if p.Inventory() != nil {
		p.Inventory().RefreshItems()
	}
	if p.Equipment() != nil {
		p.Equipment().RefreshItems()
	}
}

func dialogueBox188(p *game.Player, entry game.Dialogue) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(entry).Add(game.NewEndDialogue(1)))
	}
}

func enteredAmount188(p *game.Player, prompt string, execute func(int)) {
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: execute})
	if sender, ok := p.Session.(interface{ SendEnterAmountPrompt(string) }); ok {
		sender.SendEnterAmountPrompt(prompt)
	}
}

// consumeChargeAsk188 asks combat:melee-charge /
// combat:consume-charge whether content spares a charge.
func consumeChargeAsk188(from string, p *game.Player, itemID int) (skip bool, extra int) {
	query := map[string]any{"player": p, "itemId": itemID, "skip": false, "extra": 0}
	instance.emit(from, "combat:melee-charge", query)
	instance.emit(from, "combat:consume-charge", query)
	skip, _ = query["skip"].(bool)
	return skip, attrNumber(query["extra"])
}

// --- PegasianBoots ------------------------------------------------------

const (
	pegasianMagicLevel     = 60
	pegasianRunecraftLevel = 60
	pegasianExperience     = 200
	pegasianAnimation      = 4462
	pegasianSpotanim       = 759
	presetText188          = "Preset items cannot be used for this."
)

type pegasianRecipe struct {
	crystalName, baseName, resultName string
	crystal, base, result             int
}

var pegasianRecipes = []pegasianRecipe{
	{"Pegasian crystal", "Ranger boots", "Pegasian boots", 13229, 2577, 13237},
	{"Primordial crystal", "Dragon boots", "Primordial boots", 13231, 11840, 13239},
	{"Eternal crystal", "Infinity boots", "Eternal boots", 13227, 6920, 13235},
}

var PegasianBootsPlugin = plugins.Plugin{
	Name:        "PegasianBoots",
	Description: "Lets players infuse a Cerberus crystal onto boots to make Pegasian, Primordial or Eternal boots, at 60 Magic and Runecraft for 200 experience each.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PegasianBoots", api)
		noted := false
		for _, recipe := range pegasianRecipes {
			recipe := recipe
			api.OnItemOnItemNamed(recipe.crystalName, recipe.baseName,
				func(event *plugins.PluginItemOnItemEvent) bool {
					return askInfuse188(recipe, event)
				}, &plugins.ItemUseFilter{Noted: &noted})
		}
	},
}

func pegasianMeetsLevels(p *game.Player) bool {
	if p.Skills().MaxLevel(game.SkillMagic) >= pegasianMagicLevel &&
		p.Skills().MaxLevel(game.SkillRunecrafting) >= pegasianRunecraftLevel {
		return true
	}
	p.SendMessage("You need level 60 Magic and Runecrafting to do this.")
	return false
}

func pegasianHasIngredients(p *game.Player, recipe pegasianRecipe) bool {
	return plainSlot187(p, recipe.crystal) >= 0 && plainSlot187(p, recipe.base) >= 0
}

func askInfuse188(recipe pegasianRecipe, event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if restricted187(event.UsedItem) || restricted187(event.UsedWithItem) {
		p.SendMessage(presetText188)
		return true
	}
	if !pegasianMeetsLevels(p) || !pegasianHasIngredients(p, recipe) {
		return true
	}
	api := instance.apis["PegasianBoots"]
	text := fmt.Sprintf("Are you sure you wish to infuse the %s and %s to create %s? This can not be reversed.",
		recipe.baseName, recipe.crystalName, recipe.resultName)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewDoubleItemStatementDialogue(0, recipe.base, recipe.crystal, text)).
			Add(game.NewActionDialogue(1, dialogueAction188{fn: func() {
				if api != nil {
					api.SendMultiChatboxPrompt(p, "Select an option",
						"Proceed with the infusion.", func() { proceedInfuse188(p, recipe) },
						"Cancel.", func() { sendInterfaceRemoval188(p) })
				}
			}})))
	}
	return true
}

type dialogueAction188 struct{ fn func() }

func (a dialogueAction188) Execute() {
	if a.fn != nil {
		a.fn()
	}
}

func sendInterfaceRemoval188(p *game.Player) {
	if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
		sender.SendInterfaceRemoval()
	}
}

func proceedInfuse188(p *game.Player, recipe pegasianRecipe) {
	sendInterfaceRemoval188(p)
	api := instance.apis["PegasianBoots"]
	if api != nil && api.GetTaskManager() != nil {
		api.GetTaskManager().Schedule(game.NewTask(1, func(int64) bool {
			infuse188(p, recipe)
			return true
		}))
		return
	}
	infuse188(p, recipe)
}

func infuse188(p *game.Player, recipe pegasianRecipe) bool {
	if !pegasianMeetsLevels(p) || !pegasianHasIngredients(p, recipe) {
		return false
	}
	inv := p.Inventory()
	inv.DeleteAtSlot(plainSlot187(p, recipe.crystal), 1, true)
	inv.DeleteAtSlot(plainSlot187(p, recipe.base), 1, true)
	inv.Adds(recipe.result, 1)
	p.Skills().AddExperiences(game.SkillMagic, pegasianExperience)
	p.Skills().AddExperiences(game.SkillRunecrafting, pegasianExperience)
	p.PerformAnimation(pegasianAnimation, 0)
	p.PerformGraphic(pegasianSpotanim, 0, 0)
	dialogueBox188(p, game.NewItemStatementDialogue(0, recipe.result,
		fmt.Sprintf("You successfully infuse the %s and %s to create %s.",
			recipe.baseName, recipe.crystalName, recipe.resultName)))
	return true
}

// --- AvernicTreads ------------------------------------------------------

const (
	avernicMagicLevel     = 80
	avernicRunecraftLevel = 60
	avernicTearsPerPair   = 4000
	avernicExperience     = 200
	demonTearID           = 31111 // DEMON_TEAR
	avernicPrimordialBit  = 1
	avernicPegasianBit    = 2
	avernicEternalBit     = 4
)

type avernicPair struct {
	bit   int
	boots string
	id    int
}

var avernicPairs = []avernicPair{
	{avernicPrimordialBit, "Primordial boots", 13239},
	{avernicPegasianBit, "Pegasian boots", 13237},
	{avernicEternalBit, "Eternal boots", 13235},
}

type avernicState struct {
	mask int
	name string
	id   int
}

var avernicStates = []avernicState{
	{0, "Avernic treads", 31088},
	{avernicPrimordialBit, "Avernic treads (pr)", 31091},
	{avernicPegasianBit, "Avernic treads (pe)", 31092},
	{avernicEternalBit, "Avernic treads (et)", 31093},
	{avernicPrimordialBit | avernicPegasianBit, "Avernic treads (pr)(pe)", 31094},
	{avernicPrimordialBit | avernicEternalBit, "Avernic treads (pr)(et)", 31095},
	{avernicPegasianBit | avernicEternalBit, "Avernic treads (pe)(et)", 31096},
	{avernicPrimordialBit | avernicPegasianBit | avernicEternalBit, "Avernic treads (max)", 31097},
}

var AvernicTreadsPlugin = plugins.Plugin{
	Name:        "AvernicTreads",
	Description: "Avernic treads: add primordial, pegasian and eternal boots for demon tears, gaining Magic and Runecraft XP, and dismantle them back.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AvernicTreads", api)
		noted := false
		for _, pair := range avernicPairs {
			pair := pair
			for _, state := range avernicStates {
				if state.mask&pair.bit == 0 {
					api.OnItemOnItemNamed(pair.boots, state.name,
						func(event *plugins.PluginItemOnItemEvent) bool {
							return addAvernicPair188(pair, event)
						}, &plugins.ItemUseFilter{Noted: &noted})
				}
			}
		}
		for _, state := range avernicStates {
			if state.mask != 0 {
				api.OnItemActionNamed(state.name,
					map[string]plugins.ItemActionHandler{"Dismantle": dismantleAvernic188}, nil)
			}
		}
	},
}

func avernicStateOf(itemID int) (avernicState, bool) {
	for _, state := range avernicStates {
		if state.id == itemID {
			return state, true
		}
	}
	return avernicState{}, false
}

func avernicStateForMask(mask int) (avernicState, bool) {
	for _, state := range avernicStates {
		if state.mask == mask {
			return state, true
		}
	}
	return avernicState{}, false
}

func avernicMeetsLevels(p *game.Player) bool {
	if p.Skills().CurrentLevel(game.SkillMagic) >= avernicMagicLevel &&
		p.Skills().CurrentLevel(game.SkillRunecrafting) >= avernicRunecraftLevel {
		return true
	}
	p.SendMessage("You need level 80 Magic and 60 Runecrafting to do this.")
	return false
}

func addAvernicPair188(pair avernicPair, event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	boots, treads := event.UsedItem, event.UsedWithItem
	if boots.ID() != pair.id {
		boots, treads = treads, boots
	}
	state, ok := avernicStateOf(treads.ID())
	if !ok || state.mask&pair.bit != 0 {
		return false
	}
	if restricted187(boots) || restricted187(treads) {
		p.SendMessage(presetText188)
		return true
	}
	if !avernicMeetsLevels(p) {
		return true
	}
	inv := p.Inventory()
	tears := 0
	type stack struct{ slot, amount int }
	var stacks []stack
	for slot, item := range inv.Items() {
		if item.ID() == demonTearID && !restricted187(item) {
			stacks = append(stacks, stack{slot, item.Amount()})
			tears += item.Amount()
		}
	}
	if tears < avernicTearsPerPair {
		p.SendMessage(fmt.Sprintf("You need %d demon tears to add the %s.",
			avernicTearsPerPair, lower188(pair.boots)))
		return true
	}
	bootsSlot := plainSlot187(p, pair.id)
	treadsSlot := plainSlot187(p, treads.ID())
	if bootsSlot < 0 || treadsSlot < 0 {
		return true
	}
	owed := avernicTearsPerPair
	for _, s := range stacks {
		take := owed
		if take > s.amount {
			take = s.amount
		}
		inv.DeleteAtSlot(s.slot, take, true)
		owed -= take
		if owed == 0 {
			break
		}
	}
	inv.DeleteAtSlot(bootsSlot, 1, true)
	inv.DeleteAtSlot(treadsSlot, 1, true)
	next, _ := avernicStateForMask(state.mask | pair.bit)
	inv.Adds(next.id, 1)
	p.Skills().AddExperiences(game.SkillMagic, avernicExperience)
	p.Skills().AddExperiences(game.SkillRunecrafting, avernicExperience)
	return true
}

func lower188(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]+32) + s[1:]
}

func dismantleAvernic188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	item := p.Inventory().ItemAt(event.Slot)
	if restricted187(item) {
		p.SendMessage(presetText188)
		return true
	}
	state, ok := avernicStateOf(event.ItemID)
	if !ok || state.mask == 0 {
		return true
	}
	api := instance.apis["AvernicTreads"]
	if api == nil {
		return false
	}
	api.SendMultiChatboxPrompt(p,
		fmt.Sprintf("Are you sure you wish to dismantle your %s?", lower188(state.name)),
		"Yes.", func() { confirmDismantleAvernic188(p, state) },
		"No.", func() {})
	return true
}

func confirmDismantleAvernic188(p *game.Player, state avernicState) {
	inv := p.Inventory()
	slot := plainSlot187(p, state.id)
	if slot < 0 {
		return
	}
	base, _ := avernicStateForMask(0)
	returned := []int{base.id}
	for _, pair := range avernicPairs {
		if state.mask&pair.bit != 0 {
			returned = append(returned, pair.id)
		}
	}
	if inv.GetFreeSlots()+1 < len(returned) {
		p.SendMessage("You don't have enough inventory space to do that.")
		return
	}
	inv.DeleteAtSlot(slot, 1, true)
	for _, id := range returned {
		inv.Adds(id, 1)
	}
}

// --- WeaponPoison ---------------------------------------------------------

const (
	weaponPoisonID      = 187  // WEAPON_POISON
	weaponPoisonPlusID  = 5937 // WEAPON_POISON_PLUS_
	weaponPoisonPlus2ID = 5940 // WEAPON_POISON_PLUS_PLUS_
	cleaningClothID     = 3188 // CLEANING_CLOTH
	vialID188           = 229  // VIAL
)

// weaponPoisonFamilies is data/weapon-poison.json
// transcribed: clean, (p), (p+), (p++) per family.
var weaponPoisonFamilies = [][4]int{
	{806, 812, 5628, 5635},       // Bronze dart
	{807, 813, 5629, 5636},       // Iron dart
	{808, 814, 5630, 5637},       // Steel dart
	{809, 815, 5632, 5639},       // Mithril dart
	{810, 816, 5633, 5640},       // Adamant dart
	{811, 817, 5634, 5641},       // Rune dart
	{825, 831, 5642, 5648},       // Bronze javelin
	{826, 832, 5643, 5649},       // Iron javelin
	{827, 833, 5644, 5650},       // Steel javelin
	{828, 834, 5645, 5651},       // Mithril javelin
	{829, 835, 5646, 5652},       // Adamant javelin
	{830, 836, 5647, 5653},       // Rune javelin
	{864, 870, 5654, 5661},       // Bronze knife
	{863, 871, 5655, 5662},       // Iron knife
	{865, 872, 5656, 5663},       // Steel knife
	{866, 873, 5657, 5664},       // Mithril knife
	{869, 874, 5658, 5665},       // Black knife
	{867, 875, 5659, 5666},       // Adamant knife
	{868, 876, 5660, 5667},       // Rune knife
	{877, 878, 6061, 6062},       // Bronze bolts
	{882, 883, 5616, 5622},       // Bronze arrow
	{884, 885, 5617, 5623},       // Iron arrow
	{886, 887, 5618, 5624},       // Steel arrow
	{888, 889, 5619, 5625},       // Mithril arrow
	{890, 891, 5620, 5626},       // Adamant arrow
	{892, 893, 5621, 5627},       // Rune arrow
	{1203, 1219, 5668, 5686},     // Iron dagger
	{1205, 1221, 5670, 5688},     // Bronze dagger
	{1207, 1223, 5672, 5690},     // Steel dagger
	{1209, 1225, 5674, 5692},     // Mithril dagger
	{1211, 1227, 5676, 5694},     // Adamant dagger
	{1213, 1229, 5678, 5696},     // Rune dagger
	{1215, 1231, 5680, 5698},     // Dragon dagger
	{1217, 1233, 5682, 5700},     // Black dagger
	{1237, 1251, 5704, 5718},     // Bronze spear
	{1239, 1253, 5706, 5720},     // Iron spear
	{1241, 1255, 5708, 5722},     // Steel spear
	{1243, 1257, 5710, 5724},     // Mithril spear
	{1245, 1259, 5712, 5726},     // Adamant spear
	{1247, 1261, 5714, 5728},     // Rune spear
	{1249, 1263, 5716, 5730},     // Dragon spear
	{3093, 3094, 5631, 5638},     // Black dart
	{4580, 4582, 5734, 5736},     // Black spear
	{6591, 6593, 6595, 6597},     // White dagger
	{8872, 8874, 8876, 8878},     // Bone dagger
	{9139, 9286, 9293, 9300},     // Blurite bolts
	{9140, 9287, 9294, 9301},     // Iron bolts
	{9141, 9288, 9295, 9302},     // Steel bolts
	{9142, 9289, 9296, 9303},     // Mithril bolts
	{9143, 9290, 9297, 9304},     // Adamant bolts
	{9144, 9291, 9298, 9305},     // Runite bolts
	{9145, 9292, 9299, 9306},     // Silver bolts
	{10581, 10582, 10583, 10584}, // Keris
	{11212, 11227, 11228, 11229}, // Dragon arrow
	{11230, 11231, 11233, 11234}, // Dragon dart
	{11367, 11379, 11382, 11384}, // Bronze hasta
	{11369, 11386, 11389, 11391}, // Iron hasta
	{11371, 11393, 11396, 11398}, // Steel hasta
	{11373, 11400, 11403, 11405}, // Mithril hasta
	{11375, 11407, 11410, 11412}, // Adamant hasta
	{11377, 11414, 11417, 11419}, // Rune hasta
	{13265, 13267, 13269, 13271}, // Abyssal dagger
	{19484, 19486, 19488, 19490}, // Dragon javelin
	{21318, 21320, 21322, 21324}, // Amethyst javelin
	{21326, 21332, 21334, 21336}, // Amethyst arrow
	{21905, 21924, 21926, 21928}, // Dragon bolts
	{25849, 25851, 25855, 25857}, // Amethyst dart
}

var WeaponPoisonPlugin = plugins.Plugin{
	Name:        "WeaponPoison",
	Description: "Lets weapon poison coat melee weapons, darts and arrows, and a cleaning cloth strip the poison off again.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("WeaponPoison", api)
		noted := false
		api.OnItemOnItem(useCoating188, &plugins.ItemUseFilter{Noted: &noted})
	},
}

func coatingResult188(reagentID, weaponID int) (result int, clean bool, ok bool) {
	if reagentID == cleaningClothID {
		for _, family := range weaponPoisonFamilies {
			for _, id := range family[1:] {
				if id == weaponID {
					return family[0], true, true
				}
			}
		}
		return 0, true, false
	}
	tier := -1
	for i, id := range []int{weaponPoisonID, weaponPoisonPlusID, weaponPoisonPlus2ID} {
		if id == reagentID {
			tier = i
		}
	}
	if tier < 0 {
		return 0, false, false
	}
	for _, family := range weaponPoisonFamilies {
		if family[0] == weaponID {
			return family[tier+1], false, true
		}
	}
	return 0, false, false
}

func useCoating188(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	left := event.UsedItemID == weaponPoisonID || event.UsedItemID == weaponPoisonPlusID ||
		event.UsedItemID == weaponPoisonPlus2ID || event.UsedItemID == cleaningClothID
	reagent, weapon := event.UsedWithItem, event.UsedItem
	reagentSlot, weaponSlot := event.UsedWithItemSlot, event.UsedItemSlot
	if left {
		reagent, weapon = event.UsedItem, event.UsedWithItem
		reagentSlot, weaponSlot = event.UsedItemSlot, event.UsedWithItemSlot
	}
	result, clean, ok := coatingResult188(reagent.ID(), weapon.ID())
	if !ok {
		return
	}
	inv := p.Inventory()
	if inv == nil || reagentSlot == weaponSlot || reagent.Amount() != 1 || weapon.Amount() < 1 {
		return
	}
	if inv.ItemAt(reagentSlot).ID() != reagent.ID() || inv.ItemAt(weaponSlot).ID() != weapon.ID() {
		return
	}
	defs := p.ItemDefinitions()
	stackable := defs != nil && defs.IsStackable(weapon.ID())
	if !stackable && weapon.Amount() != 1 {
		return
	}
	event.Handled = true
	if !clean && restricted187(reagent) {
		p.SendMessage("You cannot use restricted poison to coat equipment.")
		return
	}
	amount := weapon.Amount()
	if !clean && stackable && amount > 5 {
		amount = 5
	}
	if !clean && !stackable {
		amount = 1
	}
	output := game.NewItemWithMeta(result, amount, weapon.Meta())
	matching := false
	if stackable {
		for _, item := range inv.Items() {
			if item.ID() == result {
				matching = true
			}
		}
	}
	if (amount < weapon.Amount() || matching) && inv.GetAddableAmount(output) < amount {
		p.SendMessage("You don't have enough inventory space to do that.")
		return
	}
	if amount == weapon.Amount() && !matching {
		changed := inv.ItemAt(weaponSlot)
		changed.SetID(result)
		inv.SetItem(weaponSlot, changed)
	} else {
		inv.DeleteAtSlot(weaponSlot, amount, false)
		inv.Add(output, false)
	}
	if !clean {
		emptied := inv.ItemAt(reagentSlot)
		emptied.SetID(vialID188)
		inv.SetItem(reagentSlot, emptied)
	}
	inv.RefreshItems()
	if clean {
		p.SendMessage("You wipe the poison off your weapon.")
	} else {
		p.SendMessage("You apply poison to your weapon.")
	}
}

// --- OrnateMaulHandle -----------------------------------------------------

const (
	ornateHandleID        = 24229
	ornateSkipWarningAttr = "ornate-maul-handle:skip-attach-warning"
	ornateAttachWarning   = "Are you sure you wish to attach this ornate maul handle to your granite maul?<br>Removing the handle later destroys it."
	ornateAttached        = "You attach the ornate maul handle to your granite maul."
	ornateReverted        = "You remove the ornate maul handle from your granite maul."
)

var ornateForms188 = map[int]int{4153: 24225, 12848: 24227}
var ornateReverts188 = map[int]int{24225: 4153, 24227: 12848}

var OrnateMaulHandlePlugin = plugins.Plugin{
	Name:        "OrnateMaulHandle",
	Description: "Lets the ornate maul handle be attached to a granite maul, with a warning, for the cheaper Quick Smash special, and removed again.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("OrnateMaulHandle", api)
		api.PersistAttribute(ornateSkipWarningAttr, false)
		noted := false
		api.OnItemOnItem(attachHandle188, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemActionNamed("Granite maul",
			map[string]plugins.ItemActionHandler{"Revert": revertHandle188}, nil)
	},
}

type ornateAttach struct {
	player               *game.Player
	handleSlot, maulSlot int
	maulID, formID       int
}

func attachFor188(event *plugins.PluginItemOnItemEvent) (ornateAttach, bool) {
	usedIsHandle := event.UsedItemID == ornateHandleID
	if !usedIsHandle && event.UsedWithItemID != ornateHandleID {
		return ornateAttach{}, false
	}
	maulID, handleSlot, maulSlot := event.UsedWithItemID, event.UsedItemSlot, event.UsedWithItemSlot
	if !usedIsHandle {
		maulID, handleSlot, maulSlot = event.UsedItemID, event.UsedWithItemSlot, event.UsedItemSlot
	}
	formID, ok := ornateForms188[maulID]
	if !ok {
		return ornateAttach{}, false
	}
	return ornateAttach{event.Player, handleSlot, maulSlot, maulID, formID}, true
}

func attachNow188(attach ornateAttach) {
	inv := attach.player.Inventory()
	if inv.ItemAt(attach.handleSlot).ID() != ornateHandleID ||
		inv.ItemAt(attach.maulSlot).ID() != attach.maulID {
		return
	}
	inv.DeleteNumber(ornateHandleID, 1)
	maul := inv.ItemAt(attach.maulSlot)
	maul.SetID(attach.formID)
	inv.SetItem(attach.maulSlot, maul)
	inv.RefreshItems()
	attach.player.SendMessage(ornateAttached)
}

func attachHandle188(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	attach, ok := attachFor188(event)
	if !ok {
		return
	}
	event.Handled = true
	if event.Player.GetAttribute(ornateSkipWarningAttr) == true {
		attachNow188(attach)
		return
	}
	api := instance.apis["OrnateMaulHandle"]
	if api == nil {
		return
	}
	api.SendMultiChatboxPrompt(event.Player, ornateAttachWarning,
		"Yes, attach it.", func() { attachNow188(attach) },
		"Yes, and don't ask again.", func() {
			event.Player.SetAttribute(ornateSkipWarningAttr, true)
			attachNow188(attach)
		},
		"No.", func() {})
}

func revertHandle188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	maulID, ok := ornateReverts188[event.ItemID]
	if !ok {
		return false
	}
	inv := event.Player.Inventory()
	item := inv.ItemAt(event.Slot)
	item.SetID(maulID)
	inv.SetItem(event.Slot, item)
	inv.RefreshItems()
	event.Player.SendMessage(ornateReverted)
	return true
}

// --- GiantsoulAmulet ------------------------------------------------------

const (
	giantsoulChargedID   = 30638 // GIANTSOUL_AMULET
	giantsoulUnchargedID = 30637 // GIANTSOUL_AMULET_UNCHARGED_
	bigBonesID           = 532
	bigBonesNotedID      = 533
	lawRuneID188         = 563
	giantsoulMaxCharges  = 16000
	giantsoulChargesMeta = "giantsoul-amulet:charges"
	giantsoulWilderness  = 20
)

type giantsoulLair struct {
	label, wornOption string
	tile              game.Location
}

var giantsoulLairs = []giantsoulLair{
	{"Bryophyta's lair", "bryophyta", game.Location{X: 3174, Y: 9900}},
	{"Obor's lair", "obor", game.Location{X: 3095, Y: 9833}},
	{"Branda and Eldric's lair", "branda and eldric", game.Location{X: 2950, Y: 9574}},
}

var GiantsoulAmuletPlugin = plugins.Plugin{
	Name:        "GiantsoulAmulet",
	Description: "Charges the giantsoul amulet with big bones and law runes and teleports to Bryophyta's, Obor's or the Royal Titans' lairs, one charge each.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GiantsoulAmulet", api)
		api.OnItemAction(giantsoulItemAction188)
		api.OnCustomEvent("adminpanel:teleport-destinations", describeGiantsoulTeleports188)
		noted := false
		api.OnItemOnItem(giantsoulChargeWithItems188, &plugins.ItemUseFilter{Noted: &noted})
	},
}

// giantsoulSlot finds the amulet in inventory or
// equipment: (inEquipment, slot, item).
func giantsoulSlot(p *game.Player, itemID int) (bool, int, game.Item) {
	if inv := p.Inventory(); inv != nil {
		for slot, item := range inv.Items() {
			if item.ID() == itemID {
				return false, slot, item
			}
		}
	}
	if eq := p.Equipment(); eq != nil {
		for slot, item := range eq.Items() {
			if item.ID() == itemID {
				return true, slot, item
			}
		}
	}
	return false, -1, game.Item{}
}

func giantsoulCharges(item game.Item) int {
	if item.ID() != giantsoulChargedID {
		return 0
	}
	value, ok := metaInt188(item, giantsoulChargesMeta)
	if !ok {
		return 0
	}
	if value < 0 {
		return 0
	}
	if value > giantsoulMaxCharges {
		return giantsoulMaxCharges
	}
	return value
}

func giantsoulPlural(count int) string {
	word := "charges"
	if count == 1 {
		word = "charge"
	}
	return format187(count) + " " + word
}

func giantsoulChargeable(p *game.Player, amulet game.Item) int {
	inv := p.Inventory()
	bones := inv.GetAmount(bigBonesID) + inv.GetAmount(bigBonesNotedID)
	laws := inv.GetAmount(lawRuneID188)
	room := giantsoulMaxCharges - giantsoulCharges(amulet)
	most := bones
	if laws < most {
		most = laws
	}
	if room < most {
		most = room
	}
	if most < 0 {
		return 0
	}
	return most
}

func giantsoulWrite(p *game.Player, inEquipment bool, slot int, item game.Item) {
	if inEquipment {
		p.Equipment().SetItem(slot, item)
	} else {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
}

func giantsoulAddCharges(p *game.Player, inEquipment bool, slot int, requested int) {
	_, _, amulet := giantsoulSlot(p, giantsoulChargedID)
	if amulet.ID() == 0 {
		_, _, amulet = giantsoulSlot(p, giantsoulUnchargedID)
	}
	amount := requested
	if most := giantsoulChargeable(p, amulet); amount > most {
		amount = most
	}
	if amount <= 0 {
		return
	}
	inv := p.Inventory()
	unnoted := amount
	if held := inv.GetAmount(bigBonesID); unnoted > held {
		unnoted = held
	}
	if unnoted > 0 {
		inv.DeleteNumber(bigBonesID, unnoted)
	}
	if amount > unnoted {
		inv.DeleteNumber(bigBonesNotedID, amount-unnoted)
	}
	inv.DeleteNumber(lawRuneID188, amount)
	total := giantsoulCharges(amulet) + amount
	amulet.SetID(giantsoulChargedID)
	setMetaInt188(&amulet, giantsoulChargesMeta, total)
	giantsoulWrite(p, inEquipment, slot, amulet)
	p.SendMessage(fmt.Sprintf("You add %s to your Giantsoul amulet, giving it a total of %s.",
		giantsoulPlural(amount), giantsoulPlural(total)))
}

func giantsoulCharge(p *game.Player, inEquipment bool, slot int, amulet game.Item) {
	if giantsoulCharges(amulet) >= giantsoulMaxCharges {
		p.SendMessage("Your Giantsoul amulet can't hold any more charges.")
		return
	}
	most := giantsoulChargeable(p, amulet)
	if most <= 0 {
		dialogueBox188(p, game.NewItemStatementDialogue(0, giantsoulChargedID,
			"You need 1 law rune and 1 big bone to charge the<br>Giantsoul amulet."))
		return
	}
	if most == 1 {
		giantsoulAddCharges(p, inEquipment, slot, 1)
		return
	}
	enteredAmount188(p, fmt.Sprintf("How many charges would you like to add? (0 - %s)", format187(most)),
		func(amount int) { giantsoulAddCharges(p, inEquipment, slot, amount) })
}

func giantsoulUseCharge(p *game.Player, inEquipment bool, slot int, amulet game.Item) {
	left := giantsoulCharges(amulet) - 1
	if left > 0 {
		setMetaInt188(&amulet, giantsoulChargesMeta, left)
		giantsoulWrite(p, inEquipment, slot, amulet)
		return
	}
	amulet.SetID(giantsoulUnchargedID)
	amulet.SetMetaValue(giantsoulChargesMeta, nil)
	giantsoulWrite(p, inEquipment, slot, amulet)
	p.SendMessage("You have no remaining charges in your Giantsoul amulet.")
}

func giantsoulTeleport(p *game.Player, inEquipment bool, slot int, amulet game.Item, lair giantsoulLair) {
	if giantsoulCharges(amulet) <= 0 {
		p.SendMessage("You have no remaining charges in your Giantsoul amulet.")
		return
	}
	if !game.CheckTeleportReqs(p, lair.tile, giantsoulWilderness, "") {
		return
	}
	game.ConfirmTeleport(p, lair.tile, func(*game.Item) {
		eq, at, current := giantsoulSlot(p, giantsoulChargedID)
		if giantsoulCharges(current) <= 0 {
			return
		}
		giantsoulUseCharge(p, eq, at, current)
		game.Teleport(p, lair.tile, game.TeleportTypeNormal, func() {
			instance.emit("GiantsoulAmulet", "giantsoul-amulet:teleported",
				map[string]any{"player": p, "lair": lair.wornOption})
		}, nil)
	}, giantsoulWilderness, game.TeleportConfirmOptions{Item: amulet.ID()})
	_ = inEquipment
	_ = slot
}

func giantsoulItemAction188(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID != giantsoulChargedID && event.ItemID != giantsoulUnchargedID {
		return
	}
	p := event.Player
	inEquipment := event.InterfaceID == game.EquipmentInventoryInterfaceID ||
		event.InterfaceID == game.EquipmentScreenInterfaceID
	slot := event.Slot
	amulet := game.Item{}
	if inEquipment && p.Equipment() != nil {
		amulet = p.Equipment().ItemAt(slot)
	} else if p.Inventory() != nil {
		amulet = p.Inventory().ItemAt(slot)
	}
	if amulet.ID() != event.ItemID {
		inEquipment, slot, amulet = giantsoulSlot(p, event.ItemID)
		if slot < 0 {
			return
		}
	}
	option := lower188(event.Option)
	for _, lair := range giantsoulLairs {
		if lair.wornOption == option {
			event.Handled = true
			giantsoulTeleport(p, inEquipment, slot, amulet, lair)
			return
		}
	}
	switch option {
	case "charge":
		event.Handled = true
		giantsoulCharge(p, inEquipment, slot, amulet)
	case "check":
		event.Handled = true
		p.SendMessage(fmt.Sprintf("Your Giantsoul amulet has %s left powering it.",
			giantsoulPlural(giantsoulCharges(amulet))))
	case "rub":
		event.Handled = true
		api := instance.apis["GiantsoulAmulet"]
		if api == nil {
			return
		}
		args := []any{}
		for _, lair := range giantsoulLairs {
			lair := lair
			args = append(args, lair.label, func() {
				eq, at, current := giantsoulSlot(p, giantsoulChargedID)
				if at < 0 {
					eq, at, current = giantsoulSlot(p, giantsoulUnchargedID)
				}
				giantsoulTeleport(p, eq, at, current, lair)
			})
		}
		args = append(args, "Nowhere", func() { sendInterfaceRemoval188(p) })
		api.SendMultiChatboxPrompt(p, "Where would you like to teleport to?", args...)
	}
}

func giantsoulChargeWithItems188(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	isAmulet := func(id int) bool { return id == giantsoulChargedID || id == giantsoulUnchargedID }
	isCharge := func(id int) bool {
		return id == bigBonesID || id == bigBonesNotedID || id == lawRuneID188
	}
	var amulet game.Item
	var otherID int
	switch {
	case isAmulet(event.UsedItemID) && isCharge(event.UsedWithItemID):
		amulet, otherID = event.UsedItem, event.UsedWithItemID
	case isAmulet(event.UsedWithItemID) && isCharge(event.UsedItemID):
		amulet, otherID = event.UsedWithItem, event.UsedItemID
	default:
		return
	}
	_ = otherID
	event.Handled = true
	inEquipment, slot, current := giantsoulSlot(event.Player, amulet.ID())
	giantsoulCharge(event.Player, inEquipment, slot, current)
}

func describeGiantsoulTeleports188(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	for _, lair := range giantsoulLairs {
		list = append(list, map[string]any{
			"path": []string{"Jewellery", "Giantsoul amulet"},
			"key":  lair.label, "name": lair.label,
			"tile": [3]int{lair.tile.X, lair.tile.Y, lair.tile.Z},
		})
	}
	request["list"] = list
}

// --- CrystalHalberd -------------------------------------------------------

const (
	crystalHalberdID         = 23987 // CRYSTAL_HALBERD
	crystalHalberd3ID        = 24125 // CRYSTAL_HALBERD_3
	crystalHalberdInactiveID = 23989 // CRYSTAL_HALBERD_INACTIVE_
	crystalShardID           = 23962 // CRYSTAL_SHARD
	crystalHalberdStart      = 2500
	crystalHalberdMax        = 20000
	crystalShardCharges      = 100
	crystalHalberdMeta       = "crystal-halberd"
	crystalHalberdCycleAttr  = "crystal-halberd:last-charge-cycle"
)

var CrystalHalberdPlugin = plugins.Plugin{
	Name:        "CrystalHalberd",
	Description: "Crystal halberd: starts with 2,500 charges, loses one per hit, takes crystal shards up to 20,000 and goes inactive at zero.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CrystalHalberd", api)
		api.OnItemActionNamed("Crystal halberd",
			map[string]plugins.ItemActionHandler{"Check": checkCrystalHalberd188}, nil)
		api.OnItemActionNamed("Crystal halberd (inactive)",
			map[string]plugins.ItemActionHandler{"Check": checkCrystalHalberd188}, nil)
		noted := false
		api.OnItemOnItem(addCrystalShards188, &plugins.ItemUseFilter{Noted: &noted})
		api.OnCombatHitResolved(crystalHalberdHit188)
	},
}

func crystalHalberdCharges(item game.Item) int {
	if value, ok := metaInt188(item, crystalHalberdMeta); ok {
		if value < 0 {
			return 0
		}
		if value > crystalHalberdMax {
			return crystalHalberdMax
		}
		return value
	}
	if item.ID() == crystalHalberdID || item.ID() == crystalHalberd3ID {
		return crystalHalberdStart
	}
	return 0
}

func checkCrystalHalberd188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	item := event.Player.Inventory().ItemAt(event.Slot)
	left := crystalHalberdCharges(item)
	word := "charges"
	if left == 1 {
		word = "charge"
	}
	event.Player.SendMessage(fmt.Sprintf("Your crystal halberd has %s %s left.", format187(left), word))
	return true
}

func addCrystalShards188(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	halberd, other, slot := event.UsedItem, event.UsedWithItem, event.UsedItemSlot
	isHalberd := func(id int) bool {
		return id == crystalHalberdID || id == crystalHalberd3ID || id == crystalHalberdInactiveID
	}
	if !isHalberd(halberd.ID()) {
		halberd, other, slot = event.UsedWithItem, event.UsedItem, event.UsedWithItemSlot
	}
	if !isHalberd(halberd.ID()) || other.ID() != crystalShardID {
		return
	}
	inv := p.Inventory()
	shardCount := inv.GetAmount(crystalShardID)
	if shardCount <= 0 {
		return
	}
	left := crystalHalberdCharges(halberd)
	event.Handled = true
	if left >= crystalHalberdMax {
		p.SendMessage("Your crystal halberd cannot hold any more charges.")
		return
	}
	shards := (crystalHalberdMax - left + crystalShardCharges - 1) / crystalShardCharges
	if shards > shardCount {
		shards = shardCount
	}
	inv.DeleteNumber(crystalShardID, shards)
	current := inv.ItemAt(slot)
	if current.ID() == crystalHalberdInactiveID {
		current.SetID(crystalHalberdID)
	}
	total := left + shards*crystalShardCharges
	if total > crystalHalberdMax {
		total = crystalHalberdMax
	}
	setMetaCharges188(&current, crystalHalberdMeta, total, 0, false)
	inv.SetItem(slot, current)
	refresh188(p)
	word := "shards"
	if shards == 1 {
		word = "shard"
	}
	p.SendMessage(fmt.Sprintf("You add %d crystal %s to the halberd.", shards, word))
}

func crystalHalberdHit188(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	hit, _ := event.Hit.(*game.PendingHit)
	if hit == nil || !hit.IsAccurate() || hit.TotalDamage() <= 0 {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot)
	if weapon.ID() != crystalHalberdID && weapon.ID() != crystalHalberd3ID {
		return
	}
	if api := instance.apis["CrystalHalberd"]; api != nil && api.Core() != nil {
		cycle := api.Core().Cycle()
		if attrNumber(p.GetAttribute(crystalHalberdCycleAttr)) == int(cycle) && cycle != 0 {
			return
		}
		p.SetAttribute(crystalHalberdCycleAttr, int(cycle))
	}
	current := crystalHalberdCharges(weapon)
	if current <= 0 {
		return
	}
	skip, extra := consumeChargeAsk188("CrystalHalberd", p, weapon.ID())
	if skip {
		if extra > 0 {
			total := current + extra
			if total > crystalHalberdMax {
				total = crystalHalberdMax
			}
			setMetaCharges188(&weapon, crystalHalberdMeta, total, 0, false)
			p.Equipment().SetItem(game.WeaponSlot, weapon)
		}
		return
	}
	left := current - 1
	if left > 0 {
		setMetaCharges188(&weapon, crystalHalberdMeta, left, 0, false)
		p.Equipment().SetItem(game.WeaponSlot, weapon)
		return
	}
	weapon.SetID(crystalHalberdInactiveID)
	weapon.SetMetaValue(crystalHalberdMeta, nil)
	p.Equipment().SetItem(game.WeaponSlot, weapon)
	refresh188(p)
	p.SendMessage("Your crystal halberd has run out of charges.")
}

// --- Arclight -------------------------------------------------------------

const (
	arclightID         = 19675 // ARCLIGHT
	arclightInactiveID = 30305 // ARCLIGHT_INACTIVE_
	darklightID        = 6746  // DARKLIGHT
	ancientShardID     = 19677 // ANCIENT_SHARD
	arclightAltarID    = 28900 // ALTAR_52
	arclightMaxCharges = 10000
	arclightMeta       = "arclight"
)

var ArclightPlugin = plugins.Plugin{
	Name:        "Arclight",
	Description: "Arclight: made at an altar from the Darklight, charged with ancient shards, and infused per sword for extra damage against demons.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Arclight", api)
		noted := false
		api.OnItemOnObjectNamed("Darklight", "Altar", enhanceArclight188,
			&plugins.ItemUseFilter{Noted: &noted})
		api.OnItemOnItem(chargeArclight188, &plugins.ItemUseFilter{Noted: &noted})
		api.OnItemActionNamed("Arclight",
			map[string]plugins.ItemActionHandler{"Check": checkArclight188}, nil)
		api.OnItemActionNamed("Arclight (inactive)",
			map[string]plugins.ItemActionHandler{"Check": checkArclight188}, nil)
		api.OnCombatHitResolved(arclightHit188)
	},
}

func arclightState(item game.Item) (charges, infusion int) {
	charges = 0
	if item.ID() == arclightID {
		charges = 1000
	}
	if raw, ok := item.GetMetaValue(arclightMeta); ok && len(raw) > 0 {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err == nil {
			charges = attrNumber(obj["charges"])
			infusion = attrNumber(obj["infusion"])
		}
	}
	if charges < 0 {
		charges = 0
	}
	if charges > arclightMaxCharges {
		charges = arclightMaxCharges
	}
	if infusion < 0 {
		infusion = 0
	}
	if infusion > arclightMaxCharges {
		infusion = arclightMaxCharges
	}
	return charges, infusion
}

func enhanceArclight188(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != arclightAltarID {
		return false
	}
	p := event.Player
	if p.Inventory().GetAmount(ancientShardID) < 3 {
		p.SendMessage("You need three ancient shards to enhance Darklight.")
		return true
	}
	api := instance.apis["Arclight"]
	if api == nil {
		return false
	}
	slot := event.ItemSlot
	api.SendMultiChatboxPrompt(p, "Combine Darklight with three ancient shards?",
		"Yes.", func() { combineArclight188(p, slot) },
		"No.", func() {})
	return true
}

func combineArclight188(p *game.Player, slot int) {
	inv := p.Inventory()
	item := inv.ItemAt(slot)
	if item.ID() != darklightID || inv.GetAmount(ancientShardID) < 3 {
		return
	}
	inv.DeleteNumber(ancientShardID, 3)
	item = inv.ItemAt(slot)
	item.SetID(arclightID)
	setMetaCharges188(&item, arclightMeta, 1000, 0, true)
	inv.SetItem(slot, item)
	refresh188(p)
	dialogueBox188(p, game.NewItemStatementDialogue(0, arclightID,
		"You combine Darklight with the shards and it seems to glow in your hands creating Arclight. Your Arclight has 1000 charges."))
}

func chargeArclight188(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return ids[0] == id || ids[1] == id }
	if !has(ancientShardID) {
		return
	}
	p := event.Player
	if has(darklightID) {
		event.Handled = true
		dialogueBox188(p, game.NewDoubleItemStatementDialogue(0, ancientShardID, darklightID,
			"You require additional power from the catacombs altar to create Arclight."))
		return
	}
	sword, slot := event.UsedItem, event.UsedItemSlot
	if sword.ID() != arclightID && sword.ID() != arclightInactiveID {
		sword, slot = event.UsedWithItem, event.UsedWithItemSlot
	}
	if sword.ID() != arclightID && sword.ID() != arclightInactiveID {
		return
	}
	event.Handled = true
	charges, infusion := arclightState(sword)
	inv := p.Inventory()
	if charges >= arclightMaxCharges {
		p.SendMessage("Your Arclight is already fully charged.")
		return
	}
	shards := (arclightMaxCharges - charges + 999) / 1000 * 3
	if held := inv.GetAmount(ancientShardID); shards > held {
		shards = held
	}
	if shards <= 0 {
		return
	}
	inv.DeleteNumber(ancientShardID, shards)
	charges += shards/3*1000 + (shards%3)*333
	if charges > arclightMaxCharges {
		charges = arclightMaxCharges
	}
	current := inv.ItemAt(slot)
	current.SetID(arclightID)
	setMetaCharges188(&current, arclightMeta, charges, infusion, true)
	inv.SetItem(slot, current)
	refresh188(p)
}

func checkArclight188(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	item := event.Player.Inventory().ItemAt(event.Slot)
	charges, infusion := arclightState(item)
	event.Player.SendMessage(fmt.Sprintf("Your Arclight has %d charges and %d%% infusion.",
		charges, infusion/100))
	return true
}

func arclightHit188(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil {
		return
	}
	hit, _ := event.Hit.(*game.PendingHit)
	if hit == nil || !hit.IsAccurate() || hit.TotalDamage() <= 0 ||
		hit.CombatType() != game.CombatTypeMelee {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil {
		return
	}
	// The Arclight special's own hit spends no charge;
	// Go has no special-id read on the hit, so an armed
	// special swing is skipped by the activated flag.
	if p.GetCombat() != nil && p.GetCombat().IsSpecialActivated() {
		return
	}
	sword := p.Equipment().ItemAt(game.WeaponSlot)
	if sword.ID() != arclightID {
		return
	}
	skip, extra := consumeChargeAsk188("Arclight", p, sword.ID())
	charges, infusion := arclightState(sword)
	if skip {
		if extra > 0 {
			charges += extra
			if charges > arclightMaxCharges {
				charges = arclightMaxCharges
			}
			setMetaCharges188(&sword, arclightMeta, charges, infusion, true)
			p.Equipment().SetItem(game.WeaponSlot, sword)
			refresh188(p)
		}
		return
	}
	charges--
	if charges < 0 {
		charges = 0
	}
	infusion++
	if infusion > arclightMaxCharges {
		infusion = arclightMaxCharges
	}
	setMetaCharges188(&sword, arclightMeta, charges, infusion, true)
	if charges == 0 {
		sword.SetID(arclightInactiveID)
		p.Equipment().SetItem(game.WeaponSlot, sword)
		refresh188(p)
		p.SendMessage("Your Arclight has run out of charges. Its infusion is preserved.")
		return
	}
	p.Equipment().SetItem(game.WeaponSlot, sword)
}

// --- SoulreaperAxe ----------------------------------------------------------

const (
	soulreaperAxeID      = 25484 // SOULREAPER_AXE
	soulreaperBloodRunes = 2000
	soulreaperMagicLevel = 75
	soulreaperMagicXP    = 400
	bloodRuneID188       = 565 // BLOOD_RUNE
)

type soulreaperComponent struct {
	gameval, name, text string
}

var soulreaperComponents = []soulreaperComponent{
	{"soulreaper_axe_head", "Executioner's axe head", "It's the head of Vardorvis' axe. You might be able to combine it with something else."},
	{"soulreaper_axe_eye", "Eye of the Duke", "It's one of Duke Sucellus' many eyes. You might be able to combine it with something else."},
	{"soulreaper_axe_staff", "Siren's staff", "It's a staff taken from the Whisperer. You might be able to combine it with something else."},
	{"soulreaper_axe_lure", "Leviathan's lure", "It's the lure of the Leviathan. You might be able to combine it with something else."},
}

var SoulreaperAxePlugin = plugins.Plugin{
	Name:        "SoulreaperAxe",
	Description: "Soulreaper axe components: Inspect each, and assemble the four with 2,000 blood runes into the axe.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SoulreaperAxe", api)
		noted := false
		for _, component := range soulreaperComponents {
			component := component
			api.OnItemActionNamed(component.name,
				map[string]plugins.ItemActionHandler{
					"Inspect": func(event *plugins.PluginItemActionEvent) bool {
						return inspectSoulreaper188(component, event)
					}}, nil)
		}
		for a := 0; a < len(soulreaperComponents); a++ {
			for b := a + 1; b < len(soulreaperComponents); b++ {
				api.OnItemOnItemNamed(soulreaperComponents[a].name, soulreaperComponents[b].name,
					combineSoulreaper188, &plugins.ItemUseFilter{Noted: &noted})
			}
		}
	},
}

func soulreaperComponentID(component soulreaperComponent) (int, bool) {
	if cacheDefs == nil {
		return 0, false
	}
	id, ok, err := cacheDefs.GetObjId(component.gameval)
	return id, ok && err == nil
}

func inspectSoulreaper188(component soulreaperComponent, event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	id, ok := soulreaperComponentID(component)
	if !ok || id != event.ItemID {
		// Without cache definitions the name match alone
		// identifies the component.
		if cacheDefs != nil {
			return false
		}
		id = event.ItemID
	}
	dialogueBox188(event.Player, game.NewItemStatementDialogue(0, id, component.text))
	return true
}

func soulreaperHasComponents(p *game.Player) bool {
	for _, component := range soulreaperComponents {
		id, ok := soulreaperComponentID(component)
		if !ok || p.Inventory().GetAmount(id) < 1 {
			return false
		}
	}
	return true
}

func combineSoulreaper188(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if cacheDefs == nil {
		return false
	}
	if !soulreaperHasComponents(p) {
		dialogueBox188(p, game.NewStatementDialogue(0,
			"You don't have enough components to make anything useful. It looks like you'll need four separate components."))
		return true
	}
	if p.Inventory().GetAmount(bloodRuneID188) < soulreaperBloodRunes {
		dialogueBox188(p, game.NewStatementDialogue(0,
			"Assembling those items will require the power of 2,000 blood runes."))
		return true
	}
	if p.Skills().MaxLevel(game.SkillMagic) < soulreaperMagicLevel {
		dialogueBox188(p, game.NewStatementDialogue(0,
			"You need a Magic level of "+strconv.Itoa(soulreaperMagicLevel)+" to assemble the Soulreaper axe."))
		return true
	}
	api := instance.apis["SoulreaperAxe"]
	if api == nil {
		return false
	}
	api.SendMultiChatboxPrompt(p, "Create a Soulreaper axe?",
		"Yes.", func() { assembleSoulreaper188(p) },
		"No.", func() {})
	return true
}

func assembleSoulreaper188(p *game.Player) {
	if !soulreaperHasComponents(p) ||
		p.Inventory().GetAmount(bloodRuneID188) < soulreaperBloodRunes {
		return
	}
	inv := p.Inventory()
	for _, component := range soulreaperComponents {
		id, _ := soulreaperComponentID(component)
		inv.DeleteNumber(id, 1)
	}
	inv.DeleteNumber(bloodRuneID188, soulreaperBloodRunes)
	inv.Adds(soulreaperAxeID, 1)
	if cacheDefs != nil {
		if seq, ok, err := cacheDefs.GetSeqId("human_xbow_enchant_arrowtip_walkmerge"); err == nil && ok {
			p.PerformAnimation(seq, 0)
		}
		if spot, ok, err := cacheDefs.GetSpotanimId("xbows_enchanting_tips_spot"); err == nil && ok {
			p.PerformGraphic(spot, 0, 0)
		}
	}
	game.SendSoundEffect(p, 140, 1, 0, 255)
	game.SendSoundEffect(p, 1613, 1, 0, 255)
	p.Skills().AddExperiences(game.SkillMagic, soulreaperMagicXP)
	dialogueBox188(p, game.NewItemStatementDialogue(0, soulreaperAxeID,
		"You successfully assemble the four components into a Soulreaper axe."))
}
