// Phase 141 upstream delta batch 3 (worker A): seven item
// entries transcribed from tsps-main
// server/plugins/items/*.plugin.js (plus
// items/data/lithkren-vault-notes.json): NightmareStaffOrbs,
// CombinationRunes, NoxiousHalberd, GuardianBoots,
// DragonHunterLance, RiteOfVileTransference and
// LithkrenVaultNotes. Item ids are transcribed from upstream
// ItemIdentifiers; the Lithkren loc/note/book ids, the
// Noxious/Rite sequences, the Rite spotanim and both varbits
// are cache-read from the rev-242 cache (see the cache leg in
// batch3_a_test.go). No verbatim imports. All seven are
// members entries upstream.
//
// Seam census (HEAD 8d09cf4): none of the seven had Go
// handling. Nearest neighbours do not cover them: autocasting
// lists the Nightmare staff ids as autocast-capable only,
// poison registers the noxious halberd's venom, godwars /
// farming name guardian boots and the dragon hunter lance as
// protection items, runecrafting makes combination runes but
// nothing spends them, and Arceuus Death Charge exists
// without reading the upgraded attribute. The seams this
// file uses all exist: named item-on-item / item-action /
// object hooks, the multi-chatbox prompt, double/single item
// statement dialogues, persistAttribute, onPlayerLogin, the
// task manager, and the "magic:spell-cost" event
// (game.MagicSpellCostPayload, emitted by the combat spell
// path and the lunar/arceuus/boltenchanting/craftingspells/
// sailing cast paths) with the rune-source check behind
// game.Hooks.CheckSpellRuneSource.
//
// Named gaps, fail-closed:
//   - The standard-book item spells in
//     internal/listeners (MagicOnItem: alchemy, superheat,
//     telekinetic grab, ...) do not emit "magic:spell-cost"
//     in Go, so combination/aether runes do not pay there
//     yet; every path that does emit is covered.
//   - Arceuus Death Charge (internal/content/arceuus) does
//     not read "arceuus:death-charge-upgraded", so the rite
//     records and broadcasts the upgrade but the second
//     target per cast is inert until that package reads it.
//     No Go listener for "arceuus:death-charge-upgraded"
//     exists yet either.
//   - The Harmonised staff's Dismantle is the separate
//     HarmonisedNightmareStaff entry upstream, not this
//     slice; it stays unported, as does the Lithkren book's
//     Read (ReadingBooks upstream).
package upstreamdelta

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 3; batch3a-prefixed) ---

type batch3aState struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	tasks  func() *game.TaskManager

	// Test seams; nil means the live route.
	scheduleFn   func(delay int, fn func()) bool
	runeSourceFn func(player *game.Player, items []game.Item) bool
}

var batch3a = &batch3aState{}

func (s *batch3aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *batch3aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// batch3aScheduleOnce runs fn after delay ticks through the
// task manager. False when no scheduler is available (fail
// closed: nothing is consumed on that path).
func (s *batch3aState) batch3aScheduleOnce(delay int, fn func()) bool {
	if s.scheduleFn != nil {
		return s.scheduleFn(delay, fn)
	}
	if s.tasks == nil {
		return false
	}
	manager := s.tasks()
	if manager == nil {
		return false
	}
	manager.Schedule(game.NewTask(delay, func(int64) bool {
		fn()
		return true
	}))
	return true
}

func batch3aUnnoted() *plugins.ItemUseFilter {
	noted := false
	return &plugins.ItemUseFilter{Noted: &noted}
}

// batch3aSlotHolds reports whether inventory slot holds id
// with a positive amount (the items_a precedent for
// upstream's reference-identity checks).
func batch3aSlotHolds(p *game.Player, slot, id int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	held := p.Inventory().ItemAt(slot)
	return held.ID() == id && held.Amount() > 0
}

// batch3aRestricted is upstream restricted(item): a preset,
// untradeable or unbankable copy.
func batch3aRestricted(item game.Item) bool {
	return item.IsValid() &&
		(item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable())
}

const batch3aPresetText = "Preset items cannot be used for this."

// batch3aPlainSlot is upstream plainSlot: the first slot
// holding an unrestricted copy of id, or -1.
func batch3aPlainSlot(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && item.Amount() > 0 && !batch3aRestricted(item) {
			return slot
		}
	}
	return -1
}

// batch3aItemBox opens the object box beside itemID with
// text, then End (the GuardianBoots/DragonHunterLance/
// NoxiousHalberd/LithkrenVaultNotes chain shape).
func batch3aItemBox(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)).
			Add(game.NewEndDialogue(1)))
		return
	}
	game.SendItemStatementDialogue(p, itemID, text)
}

// batch3aConfirmBox is the two-item warning box whose
// continue runs next (upstream DoubleItemStatementDialogue +
// ActionDialogue showing the multi-chatbox prompt).
func batch3aConfirmBox(p *game.Player, firstID, secondID int, text string, next func()) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewDoubleItemStatementDialogue(0, firstID, secondID, text)).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(next))))
		return
	}
	game.SendDoubleItemStatementDialogue(p, firstID, secondID, text)
}

// batch3aCloseChatbox is upstream
// player.getPacketSender().sendInterfaceRemoval().
func batch3aCloseChatbox(p *game.Player) {
	if p == nil {
		return
	}
	if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok && p.Session != nil {
		sender.SendInterfaceRemoval()
	}
}

// batch3aOptionAction adapts an option pick; the resume path
// delivers the 1-based child index (see game.DialogueOption),
// as upstream's Number(option) expects.
type batch3aOptionAction struct {
	pick func(option int)
}

func (a batch3aOptionAction) ExecuteOption(option game.DialogueOption) {
	if a.pick != nil {
		a.pick(int(option))
	}
}

func init() {
	plugins.Register(NightmareStaffOrbsPlugin)
	plugins.Register(CombinationRunesPlugin)
	plugins.Register(NoxiousHalberdPlugin)
	plugins.Register(GuardianBootsPlugin)
	plugins.Register(DragonHunterLancePlugin)
	plugins.Register(RiteOfVileTransferencePlugin)
	plugins.Register(LithkrenVaultNotesPlugin)
}

// --- NightmareStaffOrbs --------------------------------------------

const (
	batch3aNightmareStaffID   = 24422 // Nightmare staff
	batch3aHarmonisedStaffID  = 24423 // Harmonised Nightmare staff
	batch3aVolatileStaffID    = 24424 // Volatile Nightmare staff
	batch3aEldritchStaffID    = 24425 // Eldritch Nightmare staff
	batch3aHarmonisedOrbID    = 24511 // Harmonised orb
	batch3aVolatileOrbID      = 24514 // Volatile orb
	batch3aEldritchOrbID      = 24517 // Eldritch orb
	batch3aOrbAddText         = "You add the orb to the staff."
	batch3aOrbRemoveText      = "You remove the orb from the staff."
	batch3aNightmareStaffName = "Nightmare staff"
)

// batch3aOrbs is upstream orbs(): each orb and the staff it
// makes. Dismantle is registered only for the Eldritch and
// Volatile staves upstream (Harmonised is its own entry).
var batch3aOrbs = []struct {
	orbName string
	orb     int
	staff   int
}{
	{"Harmonised orb", batch3aHarmonisedOrbID, batch3aHarmonisedStaffID},
	{"Eldritch orb", batch3aEldritchOrbID, batch3aEldritchStaffID},
	{"Volatile orb", batch3aVolatileOrbID, batch3aVolatileStaffID},
}

// NightmareStaffOrbsPlugin is the NightmareStaffOrbs entry
// (members).
var NightmareStaffOrbsPlugin = plugins.Plugin{
	Name:        "NightmareStaffOrbs",
	Description: "Adds the Harmonised, Eldritch and Volatile orbs to the Nightmare staff, and dismantles the Eldritch and Volatile staves back into the staff and orb.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		for _, orb := range batch3aOrbs {
			api.OnItemOnItemNamed(batch3aNightmareStaffName, orb.orbName,
				batch3a.batch3aCombineOrb, batch3aUnnoted())
		}
		api.OnItemActionNamed("Eldritch Nightmare staff",
			map[string]plugins.ItemActionHandler{
				"Dismantle": batch3a.batch3aDismantleStaff,
			}, nil)
		api.OnItemActionNamed("Volatile Nightmare staff",
			map[string]plugins.ItemActionHandler{
				"Dismantle": batch3a.batch3aDismantleStaff,
			}, nil)
	},
}

// batch3aCombineOrb is upstream combine: the orb on the
// Nightmare staff (either way round) makes the orb's staff
// in the staff's slot, the orb's slot emptied, at once.
func (s *batch3aState) batch3aCombineOrb(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	usedIsStaff := event.UsedItemID == batch3aNightmareStaffID
	staffID, orbID := event.UsedWithItemID, event.UsedItemID
	staffSlot, orbSlot := event.UsedWithItemSlot, event.UsedItemSlot
	if usedIsStaff {
		staffID, orbID = event.UsedItemID, event.UsedWithItemID
		staffSlot, orbSlot = event.UsedItemSlot, event.UsedWithItemSlot
	}
	staff := 0
	for _, orb := range batch3aOrbs {
		if orb.orb == orbID {
			staff = orb.staff
		}
	}
	if staff == 0 || staffID != batch3aNightmareStaffID {
		return false
	}
	// Both must still be where the use said they were.
	if !batch3aSlotHolds(p, staffSlot, staffID) ||
		!batch3aSlotHolds(p, orbSlot, orbID) {
		return false
	}
	if batch3aRestricted(p.Inventory().ItemAt(staffSlot)) ||
		batch3aRestricted(p.Inventory().ItemAt(orbSlot)) {
		p.SendMessage(batch3aPresetText)
		return true
	}
	p.Inventory().DeleteAtSlot(orbSlot, 1, false)
	p.Inventory().SetItem(staffSlot, game.NewItem(staff, 1))
	p.Inventory().RefreshItems()
	p.SendMessage(batch3aOrbAddText)
	return true
}

// batch3aDismantleStaff is upstream dismantle: the staff's
// slot takes the Nightmare staff, a free slot the orb.
func (s *batch3aState) batch3aDismantleStaff(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	orb := 0
	for _, entry := range batch3aOrbs {
		if entry.staff == event.ItemID {
			orb = entry.orb
		}
	}
	if orb == 0 || !batch3aSlotHolds(p, event.Slot, event.ItemID) {
		return false
	}
	if batch3aRestricted(p.Inventory().ItemAt(event.Slot)) {
		p.SendMessage(batch3aPresetText)
		return true
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.Inventory().Full()
		return true
	}
	p.Inventory().SetItem(event.Slot, game.NewItem(batch3aNightmareStaffID, 1))
	p.Inventory().Add(game.NewItem(orb, 1), false)
	p.Inventory().RefreshItems()
	p.SendMessage(batch3aOrbRemoveText)
	return true
}

// --- CombinationRunes ----------------------------------------------

const (
	batch3aFireRuneID   = 554  // Fire rune
	batch3aWaterRuneID  = 555  // Water rune
	batch3aAirRuneID    = 556  // Air rune
	batch3aEarthRuneID  = 557  // Earth rune
	batch3aCosmicRuneID = 564  // Cosmic rune
	batch3aSoulRuneID   = 566  // Soul rune
	batch3aSteamRuneID  = 4694 // Steam rune
	batch3aMistRuneID   = 4695 // Mist rune
	batch3aDustRuneID   = 4696 // Dust rune
	batch3aSmokeRuneID  = 4697 // Smoke rune
	batch3aMudRuneID    = 4698 // Mud rune
	batch3aLavaRuneID   = 4699 // Lava rune
	batch3aAetherRuneID = 30843
)

// batch3aCombinations is upstream COMBINATIONS: each
// combination rune and the two runes it counts as, in
// upstream order (the spend order).
var batch3aCombinations = []struct{ rune, first, second int }{
	{batch3aMistRuneID, batch3aAirRuneID, batch3aWaterRuneID},
	{batch3aDustRuneID, batch3aAirRuneID, batch3aEarthRuneID},
	{batch3aMudRuneID, batch3aWaterRuneID, batch3aEarthRuneID},
	{batch3aSmokeRuneID, batch3aAirRuneID, batch3aFireRuneID},
	{batch3aSteamRuneID, batch3aWaterRuneID, batch3aFireRuneID},
	{batch3aLavaRuneID, batch3aEarthRuneID, batch3aFireRuneID},
	{batch3aAetherRuneID, batch3aCosmicRuneID, batch3aSoulRuneID},
}

// CombinationRunesPlugin is the CombinationRunes entry
// (members).
var CombinationRunesPlugin = plugins.Plugin{
	Name:        "CombinationRunes",
	Description: "Counts combination runes (mist, dust, mud, smoke, steam, lava) and aether runes as both of their runes in spell costs, spent before plain runes.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.OnCustomEvent("magic:spell-cost", batch3a.batch3aPayWithCombinationRunes)
	},
}

// batch3aRuneSource is core.PluginManager.checkSpellRuneSource
// through the game.Hooks seam (the lunar/arceuus precedent).
func (s *batch3aState) batch3aRuneSource(p *game.Player, items []game.Item) bool {
	if s.runeSourceFn != nil {
		return s.runeSourceFn(p, items)
	}
	if game.Hooks.CheckSpellRuneSource == nil {
		return false
	}
	return game.Hooks.CheckSpellRuneSource(p, items)
}

// batch3aCarried is upstream carried: how many of runeID the
// player can spend, up to cap — the inventory's, then a rune
// source's (rune pouch).
func (s *batch3aState) batch3aCarried(p *game.Player, runeID, cap int) int {
	held := 0
	if p != nil && p.Inventory() != nil {
		held = p.Inventory().GetAmount(runeID)
	}
	if held > cap {
		held = cap
	}
	if held < 0 {
		held = 0
	}
	for extra := cap - held; extra > 0; extra-- {
		if s.batch3aRuneSource(p, []game.Item{game.NewItem(runeID, extra)}) {
			return held + extra
		}
	}
	return held
}

// batch3aWithCombinationRunes is upstream
// withCombinationRunes: the cost with combination runes
// paying first — both runes where the spell needs both
// (across every combination before any pays for one), then
// either one. Nil when nothing changes.
func (s *batch3aState) batch3aWithCombinationRunes(p *game.Player, items []game.Item) []game.Item {
	need := map[int]int{}
	for _, item := range items {
		need[item.ID()] += item.Amount()
	}
	type combo struct{ rune, first, second int }
	var all []combo
	for _, c := range batch3aCombinations {
		if need[c.first] > 0 || need[c.second] > 0 {
			all = append(all, combo(c))
		}
	}
	if len(all) == 0 {
		return nil
	}
	spent := map[int]int{}
	var spentOrder []int
	left := map[int]int{}
	for _, c := range all {
		left[c.rune] = s.batch3aCarried(p, c.rune, max(need[c.first], need[c.second]))
	}
	spend := func(c combo, amount int, runes ...int) {
		if amount <= 0 {
			return
		}
		left[c.rune] -= amount
		if spent[c.rune] == 0 {
			spentOrder = append(spentOrder, c.rune)
		}
		spent[c.rune] += amount
		for _, rune := range runes {
			need[rune] -= amount
		}
	}
	for _, c := range all {
		spend(c, min(left[c.rune], need[c.first], need[c.second]), c.first, c.second)
	}
	for _, c := range all {
		for _, rune := range []int{c.first, c.second} {
			spend(c, min(left[c.rune], need[rune]), rune)
		}
	}
	if len(spent) == 0 {
		return nil
	}
	var paid []game.Item
	placed := map[int]bool{}
	for _, item := range items {
		if placed[item.ID()] {
			continue
		}
		placed[item.ID()] = true
		if amount := need[item.ID()]; amount > 0 {
			if amount == item.Amount() {
				paid = append(paid, item)
			} else {
				paid = append(paid, game.NewItem(item.ID(), amount))
			}
		}
	}
	for _, rune := range spentOrder {
		paid = append(paid, game.NewItem(rune, spent[rune]))
	}
	return paid
}

// batch3aPayWithCombinationRunes is upstream
// payWithCombinationRunes: the "magic:spell-cost" handler.
// Only the game.MagicSpellCostPayload shape every Go emitter
// sends is rewritten; anything else is left alone.
func (s *batch3aState) batch3aPayWithCombinationRunes(payload any) {
	cost, ok := payload.(*game.MagicSpellCostPayload)
	if !ok || cost == nil || cost.Player == nil || len(cost.Items) == 0 {
		return
	}
	if paid := s.batch3aWithCombinationRunes(cost.Player, cost.Items); paid != nil {
		cost.Items = paid
	}
}

// --- NoxiousHalberd ------------------------------------------------

const (
	batch3aNoxiousPointID   = 29790 // Noxious point
	batch3aNoxiousBladeID   = 29792 // Noxious blade
	batch3aNoxiousPommelID  = 29794 // Noxious pommel
	batch3aNoxiousHalberdID = 29796 // Noxious halberd
	batch3aNoxiousLevel     = 72
	batch3aNoxiousXP        = 100
	// human_fletching_noxious_halberd, cache-read.
	batch3aNoxiousSeq      = 11524
	batch3aNoxiousSound    = 6647
	batch3aNoxiousAnimTick = 1
	batch3aNoxiousDoneTick = 4
	batch3aNoxiousDoneText = "You successfully create a noxious halberd."
	batch3aNoxiousAskText  = "Do you wish to combine all three pieces to create a noxious halberd? This process is non-reversible."
)

// batch3aNoxiousPieces is upstream PIECES, in check order.
var batch3aNoxiousPieces = []struct {
	id   int
	name string
}{
	{batch3aNoxiousPointID, "point"},
	{batch3aNoxiousBladeID, "blade"},
	{batch3aNoxiousPommelID, "pommel"},
}

// NoxiousHalberdPlugin is the NoxiousHalberd entry (members).
var NoxiousHalberdPlugin = plugins.Plugin{
	Name:        "NoxiousHalberd",
	Description: "Combine the noxious point, blade, and pommel into the noxious halberd.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.OnItemOnItemNamed("Noxious point", "Noxious blade",
			batch3a.batch3aNoxiousCombine, batch3aUnnoted())
		api.OnItemOnItemNamed("Noxious point", "Noxious pommel",
			batch3a.batch3aNoxiousCombine, batch3aUnnoted())
		api.OnItemOnItemNamed("Noxious blade", "Noxious pommel",
			batch3a.batch3aNoxiousCombine, batch3aUnnoted())
	},
}

// batch3aNoxiousCanAssemble is upstream canAssemble: all
// three pieces held, then 72 Crafting and Smithing (current
// levels, as upstream).
func (s *batch3aState) batch3aNoxiousCanAssemble(p *game.Player) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, piece := range batch3aNoxiousPieces {
		if !p.Inventory().Contains(piece.id) {
			p.SendMessage(fmt.Sprintf(
				"Creating a noxious halberd requires at least one noxious %s.",
				piece.name))
			return false
		}
	}
	if p.Skills() == nil ||
		p.Skills().CurrentLevel(game.SkillCrafting) < batch3aNoxiousLevel ||
		p.Skills().CurrentLevel(game.SkillSmithing) < batch3aNoxiousLevel {
		p.SendMessage("Creating a Noxious Halberd requires level 72 crafting & smithing.")
		return false
	}
	return true
}

// batch3aNoxiousCombine is upstream combine: the two-item
// box, then the Yes/No prompt.
func (s *batch3aState) batch3aNoxiousCombine(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	isPiece := func(id int) bool {
		for _, piece := range batch3aNoxiousPieces {
			if piece.id == id {
				return true
			}
		}
		return false
	}
	if !isPiece(event.UsedItemID) || !isPiece(event.UsedWithItemID) {
		return false
	}
	p := event.Player
	if !s.batch3aNoxiousCanAssemble(p) {
		return true
	}
	batch3aConfirmBox(p, event.UsedItemID, event.UsedWithItemID,
		batch3aNoxiousAskText, func() {
			if s.prompt == nil {
				return
			}
			s.prompt(p, "Do you wish to create a noxious halberd?",
				"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
					s.batch3aNoxiousAssemble(p)
				}),
				"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
		})
	return true
}

// batch3aNoxiousAssemble is upstream assemble: the animation
// a tick after Yes, the halberd three ticks after that, if
// everything is still there. With no scheduler nothing is
// consumed (fail closed).
func (s *batch3aState) batch3aNoxiousAssemble(p *game.Player) {
	if !s.batch3aNoxiousCanAssemble(p) {
		return
	}
	if !s.batch3aScheduleOnce(batch3aNoxiousDoneTick, func() {
		s.batch3aNoxiousFinish(p)
	}) {
		return
	}
	s.batch3aScheduleOnce(batch3aNoxiousAnimTick, func() {
		p.PerformAnimation(batch3aNoxiousSeq, 0)
	})
}

// batch3aNoxiousFinish is upstream finish, rechecked: a
// piece may have been dropped or banked, or a boost run
// out, meanwhile.
func (s *batch3aState) batch3aNoxiousFinish(p *game.Player) {
	if !s.batch3aNoxiousCanAssemble(p) {
		return
	}
	for _, piece := range batch3aNoxiousPieces {
		p.Inventory().DeleteNumber(piece.id, 1)
	}
	p.Inventory().Adds(batch3aNoxiousHalberdID, 1)
	if p.Skills() != nil {
		p.Skills().AddExperiences(game.SkillCrafting, batch3aNoxiousXP)
		p.Skills().AddExperiences(game.SkillSmithing, batch3aNoxiousXP)
	}
	game.SendSoundEffect(p, batch3aNoxiousSound, 1, 0, 255)
	batch3aItemBox(p, batch3aNoxiousHalberdID, batch3aNoxiousDoneText)
}

// --- GuardianBoots -------------------------------------------------

const (
	batch3aBandosBootsID    = 11836 // Bandos boots
	batch3aTourmalineCoreID = 21730 // Black tourmaline core
	batch3aGuardianBootsID  = 21733 // Guardian boots

	batch3aGuardianConfirmText = "Do you really want to combine these items together into Guardian boots? You cannot undo this process."
	batch3aGuardianMenuTitle   = "Really combine these into guardian boots?"
	batch3aGuardianSuccessText = "The second you hold your tourmaline core by the Bandos boots, the core is absorbed rapidly. Perhaps there is some link between the metal in Bandos and tourmaline..."
)

// GuardianBootsPlugin is the GuardianBoots entry (members).
var GuardianBootsPlugin = plugins.Plugin{
	Name:        "GuardianBoots",
	Description: "Lets players use a black tourmaline core on Bandos boots to make guardian boots, after a confirmation.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.OnItemOnItemNamed("Black tourmaline core", "Bandos boots",
			batch3a.batch3aGuardianUse, batch3aUnnoted())
	},
}

// batch3aGuardianHasIngredients is upstream hasIngredients:
// an unrestricted copy of each.
func batch3aGuardianHasIngredients(p *game.Player) bool {
	return batch3aPlainSlot(p, batch3aBandosBootsID) >= 0 &&
		batch3aPlainSlot(p, batch3aTourmalineCoreID) >= 0
}

// batch3aGuardianUse is upstream useCoreOnBoots: ask first,
// nothing is consumed yet.
func (s *batch3aState) batch3aGuardianUse(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	used := []int{event.UsedItemID, event.UsedWithItemID}
	has := func(id int) bool { return used[0] == id || used[1] == id }
	// Other items that share the names (placeholders, other
	// copies) are not ingredients.
	if !has(batch3aBandosBootsID) || !has(batch3aTourmalineCoreID) {
		return false
	}
	p := event.Player
	if batch3aRestricted(event.UsedItem) || batch3aRestricted(event.UsedWithItem) {
		p.SendMessage(batch3aPresetText)
		return true
	}
	if !batch3aGuardianHasIngredients(p) {
		return true
	}
	batch3aConfirmBox(p, batch3aBandosBootsID, batch3aTourmalineCoreID,
		batch3aGuardianConfirmText, func() {
			if s.prompt == nil {
				return
			}
			s.prompt(p, batch3aGuardianMenuTitle,
				"Yes.", plugins.PromptCallback(func(*game.Player, int, string) {
					s.batch3aGuardianConfirm(p)
				}),
				"No.", plugins.PromptCallback(func(*game.Player, int, string) {
					batch3aCloseChatbox(p)
				}))
		})
	return true
}

// batch3aGuardianConfirm is upstream confirm: Yes closes the
// menu and the boots appear one tick later. With no
// scheduler nothing is consumed (fail closed).
func (s *batch3aState) batch3aGuardianConfirm(p *game.Player) {
	batch3aCloseChatbox(p)
	s.batch3aScheduleOnce(1, func() { s.batch3aGuardianCombine(p) })
}

// batch3aGuardianCombine is upstream combine, rechecked: the
// inventory may have changed since the prompt. The boots go
// to the first free slot.
func (s *batch3aState) batch3aGuardianCombine(p *game.Player) bool {
	if !batch3aGuardianHasIngredients(p) {
		return false
	}
	p.Inventory().DeleteAtSlot(batch3aPlainSlot(p, batch3aTourmalineCoreID), 1, true)
	p.Inventory().DeleteAtSlot(batch3aPlainSlot(p, batch3aBandosBootsID), 1, true)
	p.Inventory().AddItem(game.NewItem(batch3aGuardianBootsID, 1))
	batch3aItemBox(p, batch3aGuardianBootsID, batch3aGuardianSuccessText)
	return true
}

// --- DragonHunterLance ---------------------------------------------

const (
	batch3aHydrasClawID        = 22966 // Hydra's claw
	batch3aZamorakianHastaID   = 11889 // Zamorakian hasta
	batch3aDragonHunterLanceID = 22978 // Dragon hunter lance

	batch3aLanceMenuTitle   = "Select an option"
	batch3aLanceProceed     = "Proceed with the alchemical combination."
	batch3aLanceCancel      = "Cancel."
	batch3aLanceConfirmText = "Are you sure you wish to combine the Hydra claw and the Zamorakian hasta to create the Dragon hunter lance? This cannot be reversed."
	batch3aLanceSuccessText = "You successfully combine the Hydra claw and the Zamorakian hasta to create the Dragon hunter lance."
	batch3aLanceAnimation   = 4462
	batch3aLanceSpotanim    = 759
	batch3aLanceSound       = 140
)

// DragonHunterLancePlugin is the DragonHunterLance entry
// (members).
var DragonHunterLancePlugin = plugins.Plugin{
	Name:        "DragonHunterLance",
	Description: "Lets players combine a Hydra's claw with a Zamorakian hasta into a Dragon hunter lance, after a warning and a Proceed or Cancel menu.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.OnItemOnItemNamed("Hydra's claw", "Zamorakian hasta",
			batch3a.batch3aLanceAsk, batch3aUnnoted())
	},
}

// batch3aLanceAsk is upstream ask: warn first, nothing is
// consumed yet. The name match reaches other copies sharing
// the names; only unrestricted claw/hasta copies proceed.
func (s *batch3aState) batch3aLanceAsk(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if batch3aRestricted(event.UsedItem) || batch3aRestricted(event.UsedWithItem) {
		p.SendMessage(batch3aPresetText)
		return true
	}
	if batch3aPlainSlot(p, batch3aHydrasClawID) < 0 ||
		batch3aPlainSlot(p, batch3aZamorakianHastaID) < 0 {
		return false
	}
	batch3aConfirmBox(p, batch3aZamorakianHastaID, batch3aHydrasClawID,
		batch3aLanceConfirmText, func() {
			if s.prompt == nil {
				return
			}
			s.prompt(p, batch3aLanceMenuTitle,
				batch3aLanceProceed, plugins.PromptCallback(func(*game.Player, int, string) {
					s.batch3aLanceProceed(p)
				}),
				batch3aLanceCancel, plugins.PromptCallback(func(*game.Player, int, string) {
					batch3aCloseChatbox(p)
				}))
		})
	return true
}

// batch3aLanceProceed is upstream proceed: the lance lands
// one tick after Proceed. With no scheduler nothing is
// consumed (fail closed).
func (s *batch3aState) batch3aLanceProceed(p *game.Player) {
	s.batch3aScheduleOnce(1, func() { s.batch3aLanceCombine(p) })
}

// batch3aLanceCombine is upstream combine, rechecked: the
// lance takes the claw's slot and the hasta's slot empties,
// with the sequence, spotanim, sound and success box.
func (s *batch3aState) batch3aLanceCombine(p *game.Player) bool {
	clawSlot := batch3aPlainSlot(p, batch3aHydrasClawID)
	hastaSlot := batch3aPlainSlot(p, batch3aZamorakianHastaID)
	if clawSlot < 0 || hastaSlot < 0 {
		batch3aCloseChatbox(p)
		return false
	}
	p.Inventory().SetItem(hastaSlot, game.NewItem(-1, 0))
	p.Inventory().SetItem(clawSlot, game.NewItem(batch3aDragonHunterLanceID, 1))
	p.Inventory().RefreshItems()
	p.PerformAnimation(batch3aLanceAnimation, 0)
	p.PerformGraphic(batch3aLanceSpotanim, 0, 0)
	game.SendSoundEffect(p, batch3aLanceSound, 1, 0, 255)
	batch3aItemBox(p, batch3aDragonHunterLanceID, batch3aLanceSuccessText)
	return true
}

// --- RiteOfVileTransference ----------------------------------------

const (
	batch3aRiteName = "Rite of vile transference"
	// ArceuusSpells.DEATH_CHARGE_UPGRADED_ATTRIBUTE upstream.
	batch3aDeathChargeUpgradedAttr = "arceuus:death-charge-upgraded"
	// death_charge_scroll_used varbit, cache-read.
	batch3aScrollUsedVarbit = 16269
	// qip_watchtower_read_scroll_and_stop, cache-read.
	batch3aRiteReadSeq = 7403
	// death_charge_upgrade_cast_spotanim, cache-read.
	batch3aRiteSpotanim      = 3288
	batch3aRiteSound         = 5034
	batch3aRiteDelay         = 80
	batch3aRiteBoxTicks      = 6
	batch3aRiteSpell         = "<col=7f0000>Death Charge</col>"
	batch3aRiteReadIntro     = "You can make out some faded words on the ancient parchment. It appears to be a demonic learning on spell efficiency. Would you like to absorb its knowledge?"
	batch3aRiteConsumeTitle  = "This will consume the scroll."
	batch3aRiteUpgradeOption = "Upgrade " + batch3aRiteSpell
	batch3aRiteUpgraded      = "You study the scroll and upgrade an Arceuus Spell:<br>" + batch3aRiteSpell
	// Ours upstream: no second-read line is recorded.
	batch3aRiteAlready = "You can make out some faded words on the ancient parchment. It appears to be a demonic learning on spell efficiency. However there's nothing more for you to learn."
)

// Batch3ADeathChargeUpgradedEvent is the
// "arceuus:death-charge-upgraded" payload
// ({ player, itemId } upstream). No Go listener yet.
type Batch3ADeathChargeUpgradedEvent struct {
	Player *game.Player
	ItemID int
}

// RiteOfVileTransferencePlugin is the
// RiteOfVileTransference entry (members).
var RiteOfVileTransferencePlugin = plugins.Plugin{
	Name:        "RiteOfVileTransference",
	Description: "Reading the Rite of vile transference consumes it and permanently upgrades Death Charge to restore special attack energy from two kills per cast.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.PersistAttribute(batch3aDeathChargeUpgradedAttr, false)
		api.OnPlayerLogin(batch3a.batch3aRiteLogin)
		api.OnItemActionNamed(batch3aRiteName,
			map[string]plugins.ItemActionHandler{
				"Read": batch3a.batch3aReadRite,
			}, nil)
	},
}

func batch3aRiteIsUpgraded(p *game.Player) bool {
	return p != nil && p.GetAttribute(batch3aDeathChargeUpgradedAttr) == true
}

// batch3aRiteSendScrollUsed is upstream sendScrollUsed.
func batch3aRiteSendScrollUsed(p *game.Player) {
	value := 0
	if batch3aRiteIsUpgraded(p) {
		value = 1
	}
	game.SendVarbit(p, batch3aScrollUsedVarbit, value)
}

func (s *batch3aState) batch3aRiteLogin(event *plugins.PlayerLoginEvent) {
	if event != nil {
		batch3aRiteSendScrollUsed(event.Player)
	}
}

// batch3aReadRite is upstream readRite: the scroll's object
// box, then the consume menu.
func (s *batch3aState) batch3aReadRite(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, itemID, slot := event.Player, event.ItemID, event.Slot
	if p.Busy() {
		p.SendMessage("You cannot do that right now.")
		return true
	}
	if batch3aRiteIsUpgraded(p) {
		p.SendMessage(batch3aRiteAlready)
		return true
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return false
	}
	action := batch3aOptionAction{pick: func(option int) {
		manager.Reset()
		if option == 1 {
			s.batch3aRiteUpgrade(p, itemID, slot)
		}
	}}
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, itemID, batch3aRiteReadIntro)).
		Add(game.NewOptionDialogue(1, action,
			batch3aRiteUpgradeOption, "Cancel").SetTitle(batch3aRiteConsumeTitle)))
	return true
}

// batch3aRiteUpgrade is upstream upgrade: the clicked slot
// empties (a moved rite falls back to the first one), the
// upgrade is saved and sent, and the upgraded box follows
// six ticks later.
func (s *batch3aState) batch3aRiteUpgrade(p *game.Player, itemID, slot int) {
	if p == nil || p.Inventory() == nil ||
		batch3aRiteIsUpgraded(p) || !p.Inventory().Contains(itemID) {
		return
	}
	if batch3aSlotHolds(p, slot, itemID) {
		p.Inventory().DeleteAtSlot(slot, 1, true)
	} else {
		p.Inventory().DeleteNumber(itemID, 1)
	}
	p.SetAttribute(batch3aDeathChargeUpgradedAttr, true)
	batch3aRiteSendScrollUsed(p)
	p.PerformAnimation(batch3aRiteReadSeq, 0)
	p.PerformGraphic(batch3aRiteSpotanim, 0, batch3aRiteDelay)
	game.SendSoundEffect(p, batch3aRiteSound, 1, batch3aRiteDelay, 255)
	s.batch3aScheduleOnce(batch3aRiteBoxTicks, func() {
		if p.IsRegistered() {
			// The rite's box carries no End upstream.
			if manager := p.GetDialogueManager(); manager != nil {
				manager.StartDialogues(game.NewDialogueChainBuilder().
					Add(game.NewItemStatementDialogue(0, itemID, batch3aRiteUpgraded)))
			}
		}
	})
	s.emitEvent("arceuus:death-charge-upgraded",
		&Batch3ADeathChargeUpgradedEvent{Player: p, ItemID: itemID})
}

// --- LithkrenVaultNotes --------------------------------------------

const (
	batch3aLithkrenInterface    = 291
	batch3aLithkrenFirstLine    = 5
	batch3aLithkrenFindSound    = 2582
	batch3aLithkrenBookID       = 25704 // ds2_lithkren_notes_complete
	batch3aLithkrenCombinedAttr = "lithkren-vault-notes:combined"
	// ds2_lithkren_notes varbit, cache-read.
	batch3aLithkrenVarbit   = 12134
	batch3aLithkrenCombined = "You combine the notes into a makeshift book."
)

// batch3aLithkrenSource is one vault loc and its note (loc
// and note ids cache-read from their gamevals).
type batch3aLithkrenSource struct {
	locID  int
	noteID int
	place  string
	lines  [12]string
}

// batch3aLithkrenSources is upstream SOURCES with the note
// lines from items/data/lithkren-vault-notes.json
// transcribed (interface 291, twelve lines each).
var batch3aLithkrenSources = []batch3aLithkrenSource{
	{32156, 22065, "machinery", [12]string{
		"", "", "",
		"Another setback. Once again the humans are responsible.",
		"They found the island and launched an attack. As",
		"planned, the emergency protocol was enacted and the",
		"vault was sealed. Unfortunately, I was still inside it when",
		"this happened.",
		"", "", "", "",
	}},
	{32157, 22067, "machinery", [12]string{
		"", "",
		"I've lost track of how long I've been here. It's clear to",
		"me now that the humans must have bested the others.",
		"This isn't overly surprising, our kind was immune to",
		"their weapons for so long that we allowed ourselves to",
		"become reckless. A foolish mistake. We'd heard of the",
		"Necrosyrtes who had fallen on Kethsi. We should have",
		"known the humans would find those weapons, but we",
		"were arrogant. By the time we realised, it was too late.",
		"", "",
	}},
	{32158, 22069, "machinery", [12]string{
		"", "", "", "",
		"Although I may be trapped here, this could still work to",
		"my advantage. There are more than enough samples",
		"and materials in storage here. If all goes well, I should",
		"still have everything I need to finish our work.",
		"", "", "", "",
	}},
	{32159, 22071, "incubator", [12]string{
		"",
		"I am making good progress. So much so that I've",
		"started thinking about how to leave the vault once the",
		"weapon is complete. The seals on this place, both physical",
		"and magical, are not insignificant. Teleporting isn't an",
		"option, we made sure of that. The walls are reinforced",
		"by numerous enchantments, as are the doors themselves.",
		"Much of it is tied to the key. If it is placed in the doors,",
		"most of the protections will be disabled. Without it though,",
		"this could be a difficult process.",
		"", "",
	}},
	{32160, 22073, "incubator", [12]string{
		"", "", "",
		"As my work continues, I've decided to explore a couple",
		"of side projects. Inspired by the fool, Forcae, I've",
		"decided to try and infuse dragon eggs with metal. With",
		"his metal dragons, Forcae was hoping to find a solution",
		"to our infertility. I on the other hand, will use them for",
		"a different purpose. War.",
		"", "", "",
	}},
	{32161, 22075, "machinery", [12]string{
		"", "", "",
		"She came to Lithkren. Restricting her island wasn't",
		"enough apparently. She now wants us to leave this one",
		"as well. She is naive. We may be safe from the humans",
		"now, but they will find us eventually. Once they do, they",
		"will not hesitate to destroy her. My way is the only way.",
		"", "", "", "",
	}},
	{32162, 22077, "crate", [12]string{
		"", "",
		"I rarely bother myself with the costs of our trials.",
		"However, at times, even I must admit that the price we",
		"are paying is steep. We have experimented on so many,",
		"even our own kind, all for what has so far amounted to",
		"very little. Still, I know our cause is right. Once",
		"humanity is destroyed, we will be free of the disease that",
		"has nearly destroyed us.",
		"", "", "",
	}},
}

func batch3aLithkrenFound(place string) string {
	if place == "crate" {
		return "You find some notes in the crate."
	}
	return fmt.Sprintf("You find some notes next to the %s.", place)
}

func batch3aLithkrenNothing(place string) string {
	if place == "crate" {
		return "You search the crate, but find nothing of interest."
	}
	return fmt.Sprintf("You inspect the %s, but find nothing of interest.", place)
}

// LithkrenVaultNotesPlugin is the LithkrenVaultNotes entry
// (members).
var LithkrenVaultNotesPlugin = plugins.Plugin{
	Name:        "LithkrenVaultNotes",
	Description: "Lithkren Vault notes: Inspect the vault's machinery, incubators and stone crate for the seven old notes, Read them, and combine all seven into the Lithkren vault notes book.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch3a.attach(api)
		api.PersistAttribute(batch3aLithkrenCombinedAttr, 0)
		api.OnObjectInteractionNamed("Machinery",
			map[string]plugins.ObjectInteractionHandler{
				"Inspect": batch3a.batch3aLithkrenSearch,
			})
		api.OnObjectInteractionNamed("Ancient Machinery",
			map[string]plugins.ObjectInteractionHandler{
				"Inspect": batch3a.batch3aLithkrenSearch,
			})
		api.OnObjectInteractionNamed("Incubator",
			map[string]plugins.ObjectInteractionHandler{
				"Inspect": batch3a.batch3aLithkrenSearch,
			})
		api.OnObjectInteractionNamed("Stone crate",
			map[string]plugins.ObjectInteractionHandler{
				"Search": batch3a.batch3aLithkrenSearch,
			})
		api.OnItemActionNamed("Old notes",
			map[string]plugins.ItemActionHandler{
				"Read": batch3a.batch3aLithkrenRead,
			}, nil)
		api.OnItemOnItemNamed("Old notes", "Old notes",
			batch3a.batch3aLithkrenCombine, batch3aUnnoted())
		api.OnPlayerLogin(batch3a.batch3aLithkrenLogin)
	},
}

// batch3aLithkrenOwns is upstream owns: carried or banked.
func batch3aLithkrenOwns(p *game.Player, id int) bool {
	if p == nil {
		return false
	}
	if p.Inventory() != nil && p.Inventory().Contains(id) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.Contains(id) {
			return true
		}
	}
	return false
}

// batch3aLithkrenSearch is upstream searchForNote: the loc's
// note, once per player while they keep it (a banked note or
// an owned book also counts upstream).
func (s *batch3aState) batch3aLithkrenSearch(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	var source *batch3aLithkrenSource
	for i := range batch3aLithkrenSources {
		if batch3aLithkrenSources[i].locID == event.ObjectID {
			source = &batch3aLithkrenSources[i]
		}
	}
	if source == nil {
		return false
	}
	p := event.Player
	if batch3aLithkrenOwns(p, source.noteID) ||
		batch3aLithkrenOwns(p, batch3aLithkrenBookID) {
		p.SendMessage(batch3aLithkrenNothing(source.place))
		return true
	}
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() < 1 {
		if p.Inventory() != nil {
			p.Inventory().Full()
		}
		return true
	}
	p.Inventory().Add(game.NewItem(source.noteID, 1), true)
	game.SendSoundEffect(p, batch3aLithkrenFindSound, 1, 0, 255)
	batch3aItemBox(p, source.noteID, batch3aLithkrenFound(source.place))
	return true
}

// batch3aLithkrenRead is upstream readNote: interface 291
// with the note's twelve lines. Other "Old notes" items fall
// through.
func (s *batch3aState) batch3aLithkrenRead(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	var source *batch3aLithkrenSource
	for i := range batch3aLithkrenSources {
		if batch3aLithkrenSources[i].noteID == event.ItemID {
			source = &batch3aLithkrenSources[i]
		}
	}
	if source == nil {
		return false
	}
	p := event.Player
	if sender, ok := p.Session.(interface {
		SendString(string, int)
		SendInterface(int)
	}); ok && p.Session != nil {
		for index, line := range source.lines {
			sender.SendString(line,
				(batch3aLithkrenInterface<<16)|(batch3aLithkrenFirstLine+index))
		}
		sender.SendInterface(batch3aLithkrenInterface)
	}
	return true
}

// batch3aLithkrenCombine is upstream combineNotes: one note
// on another with all seven carried swaps them for the book;
// without all seven it falls through.
func (s *batch3aState) batch3aLithkrenCombine(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	isNote := func(id int) bool {
		for _, source := range batch3aLithkrenSources {
			if source.noteID == id {
				return true
			}
		}
		return false
	}
	if !isNote(event.UsedItemID) || !isNote(event.UsedWithItemID) {
		return false
	}
	p := event.Player
	if p.Inventory() == nil {
		return false
	}
	for _, source := range batch3aLithkrenSources {
		if !p.Inventory().Contains(source.noteID) {
			return false
		}
	}
	for _, source := range batch3aLithkrenSources {
		for slot, item := range p.Inventory().Items() {
			if item.ID() == source.noteID {
				p.Inventory().DeleteAtSlot(slot, 1, true)
				break
			}
		}
	}
	p.Inventory().Add(game.NewItem(batch3aLithkrenBookID, 1), true)
	p.SetAttribute(batch3aLithkrenCombinedAttr, 1)
	batch3aLithkrenSendCombined(p)
	batch3aItemBox(p, batch3aLithkrenBookID, batch3aLithkrenCombined)
	return true
}

// batch3aLithkrenCombinedFlag reads the combined attribute
// with upstream truthiness (1, or an integral float from a
// save).
func batch3aLithkrenCombinedFlag(p *game.Player) bool {
	if p == nil {
		return false
	}
	switch v := p.GetAttribute(batch3aLithkrenCombinedAttr).(type) {
	case int:
		return v != 0
	case int64:
		return v != 0
	case float64:
		return v != 0
	case bool:
		return v
	}
	return false
}

// batch3aLithkrenSendCombined is upstream sendCombined: the
// varbit goes up only once combined.
func batch3aLithkrenSendCombined(p *game.Player) {
	if batch3aLithkrenCombinedFlag(p) {
		game.SendVarbit(p, batch3aLithkrenVarbit, 1)
	}
}

func (s *batch3aState) batch3aLithkrenLogin(event *plugins.PlayerLoginEvent) {
	if event != nil {
		batch3aLithkrenSendCombined(event.Player)
	}
}
