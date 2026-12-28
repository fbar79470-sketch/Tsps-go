// Package upstreamdelta ports upstream plugins that landed
// after the Go port's content census. This file is Phase 139
// batch 1 (items): SalveAmulet, MagicShortbowScroll,
// Ectoplasmator, NecklaceOfFaith, MagicFang,
// ScalyBlueDragonhide and DyeMixing, transcribed from
// tsps-main server/plugins/items/*.plugin.js. Item ids are
// transcribed from upstream ItemIdentifiers; no verbatim
// imports.
//
// Seam census (HEAD 55167ab): none of the seven had Go
// handling. The nearest neighbours do not cover them: the
// smalls imbue-scroll handler converts only black masks /
// slayer helmets, equipmentstats prices the salve bonus for
// the base and Nightmare Zone ids (4081, 10588, 12017,
// 12018) but not the scroll-imbued ids made here (26763,
// 26782), and Goblin Diplomacy mixes red+yellow into orange
// dye as a stopgap (upstream leaves mixing to DyeMixing).
// Because item-on-item hooks skip once handled, that stopgap
// cannot double-consume; whichever registers first claims
// the orange mix, so the coordinator should drop the goblin
// stopgap (or register this package first) for the upstream
// message and animation to show.
package upstreamdelta

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// itemsAState is batch 1's shared state: the two plugin APIs
// whose registrations the handlers call back through (the
// salve uncharge prompt, the scaly near-bank query), plus an
// emit override for tests.
type itemsAState struct {
	salveAPI  *plugins.Api
	scalyAPI  *plugins.Api
	emitEvent func(name string, payload any)
}

var itemsA = &itemsAState{}

func init() {
	plugins.Register(SalveAmuletPlugin)
	plugins.Register(MagicShortbowScrollPlugin)
	plugins.Register(EctoplasmatorPlugin)
	plugins.Register(NecklaceOfFaithPlugin)
	plugins.Register(MagicFangPlugin)
	plugins.Register(ScalyBlueDragonhidePlugin)
	plugins.Register(DyeMixingPlugin)
}

// itemsAUnnoted is the { noted: false } item-use filter every
// batch-1 item-on-item hook registers with.
func itemsAUnnoted() *plugins.ItemUseFilter {
	noted := false
	return &plugins.ItemUseFilter{Noted: &noted}
}

// itemsASlotHolds reports whether inventory slot holds id with
// a positive amount: the Go form of upstream's reference
// identity check (inventory.getItems().includes(item)), since
// Go events carry item copies, not references.
func itemsASlotHolds(p *game.Player, slot, id int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	held := p.Inventory().ItemAt(slot)
	return held.ID() == id && held.Amount() > 0
}

// itemsASetSlotID rewrites the id of the stack in slot,
// keeping its amount and meta (upstream item.setId on the
// live stack).
func itemsASetSlotID(p *game.Player, slot, id int) {
	held := p.Inventory().ItemAt(slot)
	held.SetID(id)
	p.Inventory().SetItem(slot, held)
}

// itemsARestricted is PoweredStaff's restricted(item): a
// preset, untradeable or unbankable stack.
func itemsARestricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

const itemsAPresetText = "Preset items cannot be used for this."

// --- SalveAmulet -------------------------------------------------

const (
	salveAmuletID    = 4081  // Salve amulet
	salveAmuletEID   = 10588 // Salve amulet (e)
	salveAmuletIID   = 26763 // Salve amulet(i), scroll-imbued
	salveAmuletEIID  = 26782 // Salve amulet(ei), scroll-imbued
	scrollOfImbuing  = 26706 // Scroll of Imbuing
	scrollOfImbuing2 = 27091 // Scroll of Imbuing (second id)
)

// salveConversions is upstream conversions(): base -> imbued.
// The Nightmare Zone and Soul Wars forms keep their own ids
// and refunds upstream, so they are deliberately absent.
var salveConversions = map[int]int{
	salveAmuletID:  salveAmuletIID,
	salveAmuletEID: salveAmuletEIID,
}

// SalveAmuletPlugin is the SalveAmulet entry (members).
var SalveAmuletPlugin = plugins.Plugin{
	Name:        "SalveAmulet",
	Description: "Salve amulet scroll imbuing and returning the scroll on uncharge.",
	Members:     true,
	Register: func(api *plugins.Api) {
		itemsA.salveAPI = api
		api.OnItemOnItem(itemsA.salveImbue, itemsAUnnoted())
		api.OnItemActionNamed("Salve amulet(i)",
			map[string]plugins.ItemActionHandler{"Uncharge": itemsA.salveUncharge}, nil)
		api.OnItemActionNamed("Salve amulet(ei)",
			map[string]plugins.ItemActionHandler{"Uncharge": itemsA.salveUncharge}, nil)
	},
}

// salveImbue is upstream imbue: a scroll of imbuing used on a
// plain or (e) salve amulet, either way round, consumes the
// scroll and imbues the amulet in place.
func (s *itemsAState) salveImbue(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	isScroll := func(id int) bool {
		return id == scrollOfImbuing || id == scrollOfImbuing2
	}
	first, second := isScroll(event.UsedItemID), isScroll(event.UsedWithItemID)
	if first == second {
		return
	}
	amuletID, amuletSlot := event.UsedWithItemID, event.UsedWithItemSlot
	scrollID, scrollSlot := event.UsedItemID, event.UsedItemSlot
	if !first {
		amuletID, amuletSlot = event.UsedItemID, event.UsedItemSlot
		scrollID, scrollSlot = event.UsedWithItemID, event.UsedWithItemSlot
	}
	imbued, ok := salveConversions[amuletID]
	if !ok {
		return
	}
	p := event.Player
	if !itemsASlotHolds(p, amuletSlot, amuletID) ||
		!itemsASlotHolds(p, scrollSlot, scrollID) {
		return
	}
	p.Inventory().DeleteNumber(scrollID, 1)
	itemsASetSlotID(p, amuletSlot, imbued)
	p.Inventory().RefreshItems()
	event.Handled = true
	p.SendMessage("You imbue the salve amulet with the scroll.")
}

// salveUncharge is upstream uncharge: the Uncharge option on
// a scroll-imbued salve amulet asks before returning the
// scroll. The name match also reaches the Nightmare Zone ids
// (12017, 12018); those are not in salveConversions and fall
// through unhandled, as upstream.
func (s *itemsAState) salveUncharge(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	base, ok := salveBaseFor(event.ItemID)
	if !ok {
		return false
	}
	p, slot, imbued := event.Player, event.Slot, event.ItemID
	if !itemsASlotHolds(p, slot, imbued) {
		return false
	}
	if s.salveAPI != nil {
		s.salveAPI.SendMultiChatboxPrompt(p, "Remove the imbue?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
				s.salveRemoveImbue(p, slot, imbued, base)
			}),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
	}
	return true
}

// salveBaseFor returns the un-imbued id for a scroll-imbued
// salve amulet id.
func salveBaseFor(imbued int) (int, bool) {
	for base, id := range salveConversions {
		if id == imbued {
			return base, true
		}
	}
	return 0, false
}

// salveRemoveImbue is upstream removeImbue: the scroll goes
// back into the pack (refusing, inventory-full, when it does
// not fit) and the amulet reverts in its slot.
func (s *itemsAState) salveRemoveImbue(p *game.Player, slot, imbued, base int) {
	if !itemsASlotHolds(p, slot, imbued) {
		return
	}
	scroll := game.NewItem(scrollOfImbuing, 1)
	if p.Inventory().GetAddableAmount(scroll) < 1 {
		p.Inventory().Full()
		return
	}
	p.Inventory().Add(scroll, false)
	itemsASetSlotID(p, slot, base)
	p.Inventory().RefreshItems()
}

// --- MagicShortbowScroll -----------------------------------------

const (
	magicShortbowID       = 861   // Magic shortbow
	magicShortbowScrollID = 12786 // Magic shortbow scroll
	magicShortbowIID      = 12788 // Magic shortbow (i)
)

// MagicShortbowScrollPlugin is the MagicShortbowScroll entry
// (members).
var MagicShortbowScrollPlugin = plugins.Plugin{
	Name:        "MagicShortbowScroll",
	Description: "Imbue a magic shortbow by using a magic shortbow scroll on it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnItemOnItemNamed("Magic shortbow scroll", "Magic shortbow",
			itemsA.magicShortbowImbue, itemsAUnnoted())
	},
}

// magicShortbowImbue is upstream imbue: the scroll is consumed
// and the bow becomes a magic shortbow (i) in its slot.
// Restricted stacks are refused with a message.
func (s *itemsAState) magicShortbowImbue(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	scrollFirst := event.UsedItemID == magicShortbowScrollID
	scrollSlot, bowSlot := event.UsedWithItemSlot, event.UsedItemSlot
	if scrollFirst {
		scrollSlot, bowSlot = event.UsedItemSlot, event.UsedWithItemSlot
	}
	p := event.Player
	if !itemsASlotHolds(p, scrollSlot, magicShortbowScrollID) ||
		!itemsASlotHolds(p, bowSlot, magicShortbowID) ||
		p.Inventory().ItemAt(bowSlot).Amount() != 1 {
		return false
	}
	if itemsARestricted(p.Inventory().ItemAt(scrollSlot)) ||
		itemsARestricted(p.Inventory().ItemAt(bowSlot)) {
		p.SendMessage("You cannot use restricted items to imbue a magic shortbow.")
		return true
	}
	p.Inventory().DeleteAtSlot(scrollSlot, 1, false)
	itemsASetSlotID(p, bowSlot, magicShortbowIID)
	p.Inventory().RefreshItems()
	p.SendMessage("You imbue your magic shortbow.")
	return true
}

// --- Ectoplasmator -----------------------------------------------

const ectoplasmatorID = 25340 // Ectoplasmator

// EctoplasmatorPlugin is the Ectoplasmator entry (members).
var EctoplasmatorPlugin = plugins.Plugin{
	Name:        "Ectoplasmator",
	Description: "Ectoplasmator: carried in the inventory, killing a spectral creature gives Prayer XP equal to 20% of its max health.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnNpcDeath(itemsA.ectoplasmatorHarvest)
	},
}

// ectoplasmatorXP is upstream experienceFor: floor(20% of max
// hitpoints) for a spectral NPC, else 0. The definition is
// read through the HasAttribute seam the concrete definition
// carries; a definition without it (the DEFAULT shape) is
// never spectral. Upstream reads getCurrentDefinition(killer)
// so a transformed form counts; Go's NPC.Definition is the
// spawned form, so a transformed spectral kill is a named gap.
func ectoplasmatorXP(npc *game.NPC) int {
	if npc == nil {
		return 0
	}
	def := npc.Definition()
	attrs, ok := def.(interface{ HasAttribute(string) bool })
	if !ok || !attrs.HasAttribute("spectral") {
		return 0
	}
	if hp := def.Hitpoints(); hp > 0 {
		return hp * 20 / 100
	}
	return 0
}

// ectoplasmatorHarvest is upstream harvest: the credited
// killer carrying an ectoplasmator gains the Prayer XP. No
// message or sound, as upstream.
func (s *itemsAState) ectoplasmatorHarvest(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	p := event.Killer
	if p.Inventory() == nil || !p.Inventory().Contains(ectoplasmatorID) {
		return
	}
	if xp := ectoplasmatorXP(event.NPC); xp > 0 && p.Skills() != nil {
		p.Skills().AddExperiences(game.SkillPrayer, xp)
	}
}

// --- NecklaceOfFaith ---------------------------------------------

const necklaceOfFaithID = 21157 // Necklace of faith

// NecklaceOfFaithPlugin is the NecklaceOfFaith entry
// (members).
var NecklaceOfFaithPlugin = plugins.Plugin{
	Name:        "NecklaceOfFaith",
	Description: "Makes a worn Necklace of faith restore 25% of Prayer and crumble when a hit leaves the wearer below 20% Hitpoints.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnCustomEvent("combat:damage-applied", itemsA.necklaceOfFaithDamage)
	},
}

// necklaceOfFaithLow is upstream isLowEnough: alive and below
// 20% of maximum Hitpoints (19 of 99 activates, 20 does not).
func necklaceOfFaithLow(hitpoints, maxHitpoints int) bool {
	return hitpoints > 0 && hitpoints*100 < maxHitpoints*20
}

// necklaceOfFaithDamage is upstream onDamageApplied: as the
// damage lands, a worn necklace of faith restores 25% of the
// Prayer level (floored, capped at the level) and crumbles.
// A hit straight to 0 does nothing. Running on
// combat:damage-applied keeps it ahead of the Redemption
// check, as upstream.
func (s *itemsAState) necklaceOfFaithDamage(payload any) {
	event, ok := payload.(*game.CombatDamageAppliedEvent)
	if !ok || event == nil || event.Target == nil {
		return
	}
	p := event.Target.AsPlayer()
	if p == nil || p.Equipment() == nil || p.Skills() == nil {
		return
	}
	if p.Equipment().ItemAt(game.AmuletSlot).ID() != necklaceOfFaithID {
		return
	}
	skills := p.Skills()
	if !necklaceOfFaithLow(skills.CurrentLevel(game.SkillHitpoints),
		skills.MaxLevel(game.SkillHitpoints)) {
		return
	}
	p.Equipment().DeleteNumber(necklaceOfFaithID, 1)
	p.Equipment().RefreshItems()
	prayerLevel := skills.MaxLevel(game.SkillPrayer)
	skills.IncreaseCurrentLevel(game.SkillPrayer, prayerLevel*25/100, prayerLevel)
	p.SendMessage("Your necklace of faith restores some prayer, but is destroyed in the process.")
}

// --- MagicFang ----------------------------------------------------

const (
	magicFangID          = 12932 // Magic fang
	staffOfTheDeadID     = 11791 // Staff of the Dead
	toxicStaffUncharged  = 12902 // Toxic staff (uncharged)
	unchargedTridentID   = 11908 // Uncharged trident
	unchargedToxicTrid   = 12900 // Uncharged toxic trident
	unchargedTridentEID  = 22290 // Uncharged trident (e)
	unchargedToxicTridE  = 22294 // Uncharged toxic trident (e)
	chiselID             = 1755  // Chisel
	jewellersChiselID    = 34024 // Jeweller's chisel
	magicFangCraftingLvl = 59
)

// magicFangProducts maps each attachable weapon to its toxic
// form.
var magicFangProducts = map[int]int{
	staffOfTheDeadID:    toxicStaffUncharged,
	unchargedTridentID:  unchargedToxicTrid,
	unchargedTridentEID: unchargedToxicTridE,
}

// MagicFangPlugin is the MagicFang entry (members).
var MagicFangPlugin = plugins.Plugin{
	Name:        "MagicFang",
	Description: "Attaches a magic fang to a staff of the dead or an uncharged trident with 59 Crafting and a chisel.",
	Members:     true,
	Register: func(api *plugins.Api) {
		api.OnItemOnItemNamed("Magic fang", "Staff of the Dead",
			itemsA.magicFangAttach, itemsAUnnoted())
		api.OnItemOnItemNamed("Magic fang", "Uncharged trident",
			itemsA.magicFangAttach, itemsAUnnoted())
		api.OnItemOnItemNamed("Magic fang", "Uncharged trident (e)",
			itemsA.magicFangAttach, itemsAUnnoted())
	},
}

// magicFangAttach is upstream attach: 59 Crafting and a chisel
// (either kind) attach the fang for no XP; the fang is
// consumed and the weapon converts in its slot.
func (s *itemsAState) magicFangAttach(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	fangSlot, weaponSlot := event.UsedWithItemSlot, event.UsedItemSlot
	weaponID := event.UsedItemID
	if event.UsedItemID == magicFangID {
		fangSlot, weaponSlot = event.UsedItemSlot, event.UsedWithItemSlot
		weaponID = event.UsedWithItemID
	}
	product, ok := magicFangProducts[weaponID]
	if !ok {
		return false
	}
	p := event.Player
	if !itemsASlotHolds(p, fangSlot, magicFangID) ||
		!itemsASlotHolds(p, weaponSlot, weaponID) {
		return false
	}
	if itemsARestricted(p.Inventory().ItemAt(fangSlot)) ||
		itemsARestricted(p.Inventory().ItemAt(weaponSlot)) {
		p.SendMessage(itemsAPresetText)
		return true
	}
	if p.Skills() == nil ||
		p.Skills().CurrentLevel(game.SkillCrafting) < magicFangCraftingLvl {
		p.SendMessage(fmt.Sprintf("You need level %d Crafting to attach the magic fang.",
			magicFangCraftingLvl))
		return true
	}
	if !p.Inventory().Contains(chiselID) &&
		!p.Inventory().Contains(jewellersChiselID) {
		p.SendMessage("You need a chisel to attach the magic fang.")
		return true
	}
	p.Inventory().DeleteAtSlot(fangSlot, 1, false)
	itemsASetSlotID(p, weaponSlot, product)
	p.Inventory().RefreshItems()
	p.SendMessage("You attach the magic fang to the weapon.")
	return true
}

// --- ScalyBlueDragonhide ------------------------------------------

const (
	scalyBlueDragonhideID = 27897 // Scaly blue dragonhide
	knifeID               = 946   // Knife
	blueDragonScaleID     = 243   // Blue dragon scale
	blueDragonScaleNoteID = 244   // Blue dragon scale (noted)
	scalyScales           = 50
)

// ScalyBlueDragonhidePlugin is the ScalyBlueDragonhide entry
// (members).
var ScalyBlueDragonhidePlugin = plugins.Plugin{
	Name:        "ScalyBlueDragonhide",
	Description: "Scaly blue dragonhide: a knife on it in a bank scrapes 50 noted blue dragon scales.",
	Members:     true,
	Register: func(api *plugins.Api) {
		itemsA.scalyAPI = api
		api.OnItemOnItemNamed("Knife", "Scaly blue dragonhide",
			itemsA.scalyKnifeOnHide, itemsAUnnoted())
	},
}

// scalyNearBank is upstream nearBank: the league:near-bank
// query (a bank booth or banker in reach, no bank chest).
// The payload keeps the upstream map shape. No Go plugin
// answers the query yet (the hunter pouches ask it the same
// way and always refuse), so scraping refuses until the
// league near-bank answer lands; the query is emitted
// regardless so that landing needs no change here.
func (s *itemsAState) scalyNearBank(p *game.Player) bool {
	query := map[string]any{"player": p, "near": false, "chests": false}
	s.emit("league:near-bank", query)
	return query["near"] == true
}

// emit sends a custom event through the test override or the
// scaly plugin's API.
func (s *itemsAState) emit(name string, payload any) {
	if s.emitEvent != nil {
		s.emitEvent(name, payload)
	} else if s.scalyAPI != nil {
		s.scalyAPI.EmitCustomEvent(name, payload)
	}
}

// scalyKnifeOnHide is upstream knifeOnHide: in a bank, the
// first hide in the pack scrapes into 50 noted blue dragon
// scales joining any carried stack, else the first free slot.
// Instant, no animation, sound or XP.
func (s *itemsAState) scalyKnifeOnHide(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	hideSlot := event.UsedWithItemSlot
	if event.UsedItemID == scalyBlueDragonhideID {
		hideSlot = event.UsedItemSlot
	}
	p := event.Player
	if !itemsASlotHolds(p, hideSlot, scalyBlueDragonhideID) {
		return true // claimed, as upstream sets handled first
	}
	if !s.scalyNearBank(p) {
		p.SendMessage("You can only do this whilst in a bank.")
		return true
	}
	p.Inventory().Deleted(scalyBlueDragonhideID, 1, false)
	p.Inventory().Add(game.NewItem(blueDragonScaleNoteID, scalyScales), false)
	p.Inventory().RefreshItems()
	p.SendMessage("You scrape the scales off of the dragonhide.")
	s.emit("scaly-dragonhide:scraped", map[string]any{"player": p})
	return true
}

// --- DyeMixing -----------------------------------------------------

const (
	redDyeID    = 1763 // Red dye
	yellowDyeID = 1765 // Yellow dye
	blueDyeID   = 1767 // Blue dye
	orangeDyeID = 1769 // Orange dye
	greenDyeID  = 1771 // Green dye
	purpleDyeID = 1773 // Purple dye

	// Mixing sequence ids, resolved from the rev-242 cache
	// gamevals mixing_dyes_red+yellow, mixing_dyes_blue+yellow
	// and mixing_dyes_red+blue (see the cache leg in the test).
	dyeMixSeqRedYellow  = 4349
	dyeMixSeqBlueYellow = 4350
	dyeMixSeqRedBlue    = 4348

	dyeSpamChatType = 105 // ChatType.SPAM
)

// dyeMix is one primary pair and its secondary result.
type dyeMix struct {
	result int
	seq    int
	colour string // "an orange", "a green", "a purple"
}

var (
	dyeMixOrange = dyeMix{orangeDyeID, dyeMixSeqRedYellow, "an orange"}
	dyeMixGreen  = dyeMix{greenDyeID, dyeMixSeqBlueYellow, "a green"}
	dyeMixPurple = dyeMix{purpleDyeID, dyeMixSeqRedBlue, "a purple"}
)

// DyeMixingPlugin is the DyeMixing entry. Upstream exports no
// members flag, so it loads on both world types.
var DyeMixingPlugin = plugins.Plugin{
	Name:        "DyeMixing",
	Description: "Mixes red, yellow and blue dyes into orange, green and purple dye.",
	Register: func(api *plugins.Api) {
		api.OnItemOnItemNamed("Red dye", "Yellow dye",
			func(e *plugins.PluginItemOnItemEvent) bool {
				return itemsA.dyeMixing(dyeMixOrange, e)
			}, itemsAUnnoted())
		api.OnItemOnItemNamed("Blue dye", "Yellow dye",
			func(e *plugins.PluginItemOnItemEvent) bool {
				return itemsA.dyeMixing(dyeMixGreen, e)
			}, itemsAUnnoted())
		api.OnItemOnItemNamed("Red dye", "Blue dye",
			func(e *plugins.PluginItemOnItemEvent) bool {
				return itemsA.dyeMixing(dyeMixPurple, e)
			}, itemsAUnnoted())
	},
}

// dyeFirstSlot is upstream firstSlot: the first slot holding
// id with a positive amount, or -1.
func dyeFirstSlot(p *game.Player, id int) int {
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && item.Amount() > 0 {
			return slot
		}
	}
	return -1
}

// dyeMixing is upstream mix: the first dye of each colour (by
// id, not the clicked slot) is used up and the new dye takes
// the first free slot, with the spam-channel line and the
// mixing animation on the same tick.
func (s *itemsAState) dyeMixing(mix dyeMix, event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	used := dyeFirstSlot(p, event.UsedItemID)
	target := dyeFirstSlot(p, event.UsedWithItemID)
	if used < 0 || target < 0 || used == target {
		return true
	}
	p.Inventory().DeleteAtSlot(used, 1, false)
	p.Inventory().DeleteAtSlot(target, 1, false)
	p.Inventory().SetItem(p.Inventory().GetEmptySlot(), game.NewItem(mix.result, 1))
	p.Inventory().RefreshItems()
	p.SendTypedMessage(dyeSpamChatType,
		"You mix the two dyes and make "+mix.colour+" one.", "")
	if mix.seq > 0 {
		p.PerformAnimation(mix.seq, 0)
	}
	return true
}
