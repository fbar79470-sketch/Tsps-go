// Lunar self-casts (LunarSpells.ts handleSelf + the cast*
// implementations, LunarSpells.ts:274-303, 337-560).
package lunar

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// handleSpellCast is the onSpellCast hook for Lunar self-casts
// (NetworkBuilder.ts:1060, 1804-1812; the emit runs after the
// autocast branch and before the self-cast route in
// routeWidgetAction). It carries the clicked op id, which the
// HandleSelfSpell route cannot (Spellbook Swap's quick books
// are ops 2-4). A claimed click is consumed; anything else
// falls through.
func (l *lunar) handleSpellCast(event *plugins.SpellCastEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if l.handleSelf(event.Player, event.SpellName, event.OpID) {
		event.Handled = true
	}
}

// handleSelfCast is the game.HandleSelfSpell route
// (CombatSpells.handleSelf, CombatSpells.ts:395-397): the
// Lunar self-cast with op id 1 ("Cast"). True when the name
// is a Lunar self-cast spell (a cast attempt, refusals
// included); false for any other name, so the caller tries
// the next route.
func (l *lunar) handleSelfCast(player *game.Player, name string) bool {
	return l.handleSelf(player, name, 1)
}

// handleSelf is LunarSpells.handleSelf (LunarSpells.ts:274-303)
// for the non-teleport self-cast spells: the name (with the
// "npc contact" alias), the Dream Mentor gate, the interrupt
// of any running Lunar loop, then the per-spell cast. The
// teleports are NOT here — Worker T owns them, and a teleport
// name returns false so the teleport route can claim it.
// True when the name is a Lunar self-cast spell.
func (l *lunar) handleSelf(player *game.Player, name string, option int) bool {
	if player == nil {
		return false
	}
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "npc contact" {
		key = "astral contact"
	}
	spell := spellFor(key)
	if spell == nil || !spell.self() {
		return false
	}
	if l.refuseBeforeDreamMentor(player, key) {
		return true
	}
	// A new cast ends the caster's repeating spell or Dream,
	// as any other action does (LunarSpells.interrupt).
	l.stopSession(player)
	switch key {
	case "vengeance":
		return l.castVengeance(player)
	case "dream":
		return l.castDream(player, spell)
	case "heal group":
		return l.castHealGroup(player, spell)
	case "spellbook swap":
		return l.castSpellbookSwap(player, spell, option)
	case "bake pie":
		return l.castBakePie(player, spell)
	case "humidify":
		return l.castHumidify(player, spell)
	case "hunter kit":
		return l.castHunterKit(player, spell)
	case "magic imbue":
		return l.castMagicImbue(player, spell)
	case "astral contact":
		return l.castAstralContact(player, spell)
	case "string jewellery":
		return l.castStringJewellery(player, spell)
	}
	return false
}

// ---- Vengeance (EffectSpells.ts:99-127) ----

// castVengeance is EffectSpells.handleSpell's VENGEANCE case:
// the 40-Defence gate, the duel and already-armed refusals,
// the shared 30-second cooldown, then the pay. The rune
// check runs FIRST (canCast(false)), exactly as TS orders it,
// so a rune-less cast reports the runes, not the duel. The
// cast arms vengeance, starts the cooldown, plays anim 8316
// + graphic 726 (HIGH) + the Vengeance area sound (radius
// 10), and grants 112 Magic XP. No chat message on a
// successful cast (rsprox captures).
func (l *lunar) castVengeance(player *game.Player) bool {
	caster := vengeanceCaster()
	if caster == nil {
		return true
	}
	if !caster.CanCast(player, false) {
		return true
	}
	if inDuel(player) {
		player.SendMessage("You cannot cast Vengeance during a duel!")
		return true
	}
	if skills := player.Skills(); skills == nil || skills.MaxLevel(game.SkillDefence) < 40 {
		player.SendMessage("You need at least level 40 Defence to cast this spell.")
		return true
	}
	if combat := player.GetCombat(); combat != nil && combat.HasVengeance() {
		player.SendMessage("You already have Vengeance's effect.")
		return true
	}
	if l.vengeanceOnCooldown(player) {
		return true
	}
	if !caster.CanCast(player, true) {
		return true
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetVengeance(true)
	}
	l.startVengeanceCooldown(player)
	player.PerformAnimation(8316, 0)
	game.PlayAreaSoundAt(player, game.SoundVengeance, 10)
	player.PerformGraphic(726, 100, 0)
	addMagicXP(player, 112)
	return true
}

// ---- Dream (LunarSpells.ts:337-355) ----

// castDream sleeps until full Hitpoints, healing 1 every 20 s
// (33 ticks) on its own timer; any action wakes the caster,
// and so does poison damage (Wiki: Dream). A full-Hitpoints
// caster is refused before paying.
func (l *lunar) castDream(player *game.Player, spell *lunarSpell) bool {
	if hitpointsOf(player) >= maxHitpointsOf(player) {
		player.SendMessage("You have no need to cast this spell since your hitpoints are already full.")
		return true
	}
	if !l.pay(player, spell) {
		return true
	}
	l.startSession(player, &lunarSession{
		kind:          sessionDream,
		spell:         spell,
		startLocation: player.Location(),
		poisonDamage:  player.PoisonDamage(),
		onStop: func() {
			// The wake animation reset (LunarSpells.ts
			// castDream's onStop: performAnimation(-1)).
			player.PerformAnimation(-1, 0)
		},
	})
	return true
}

// ---- Heal Group (LunarSpells.ts:360-386) ----

// castHealGroup gives 75% of the caster's Hitpoints, plus 5,
// split evenly among up to five injured players within a tile
// who accept aid. It needs 11% Hitpoints and has a 90-second
// cooldown (Wiki: Heal Group).
func (l *lunar) castHealGroup(player *game.Player, spell *lunarSpell) bool {
	now := l.now()
	if attrCycle(player, healGroupReadyAtAttribute) > now {
		player.SendMessage("You can't cast Heal Group again yet.")
		return true
	}
	if !l.hasHealingHitpoints(player) {
		return true
	}
	var injured []*game.Player
	for _, target := range l.nearbyPlayers(player) {
		if len(injured) >= 5 {
			break
		}
		if target == nil || target == player || !acceptsAid(target) || inDuel(target) ||
			hitpointsOf(target) <= 0 || !sameInstance(player, target) ||
			!player.Location().IsWithinDistance(target.Location(), 1) {
			continue
		}
		if hitpointsOf(target) < maxHitpointsOf(target) {
			injured = append(injured, target)
		}
	}
	if len(injured) == 0 {
		player.SendMessage("There is nobody nearby who needs healing.")
		return true
	}
	if !l.pay(player, spell) {
		return true
	}
	transferred := int(math.Floor(float64(hitpointsOf(player)) * 0.75))
	setHitpoints(player, hitpointsOf(player)-transferred)
	share := (transferred + 5) / len(injured)
	for _, target := range injured {
		heal(target, share)
	}
	player.SetAttribute(healGroupReadyAtAttribute, now+healGroupCooldownTicks)
	addMagicXP(player, spell.xp)
	return true
}

// hasHealingHitpoints is LunarSpells.hasHealingHitpoints:
// Heal Other and Heal Group won't cast below 11% of the
// caster's Hitpoints (Wiki).
func (l *lunar) hasHealingHitpoints(player *game.Player) bool {
	max := maxHitpointsOf(player)
	if hitpointsOf(player) >= int(math.Ceil(float64(max)*0.11)) {
		return true
	}
	player.SendMessage("You need more hitpoints to cast this spell.")
	return false
}

// ---- Spellbook Swap (LunarSpells.ts:389-430, 534-560) ----

// swapBooks are the quick-pick books for ops 2-4
// (LunarSpells.ts castSpellbookSwap): Standard, Ancient,
// Arceuus.
var swapBooks = []game.Spellbook{game.SpellbookNormal, game.SpellbookAncient, game.SpellbookArceuus}

// castSpellbookSwap: op 1 asks which book; ops 2-4 are the
// Standard, Ancient and Arceuus quick picks. Only an unlocked
// book is swapped to (Wiki): a locked quick pick is refused
// before the cast, and the menu lists only open books.
func (l *lunar) castSpellbookSwap(player *game.Player, spell *lunarSpell, option int) bool {
	if option >= 2 && option <= 4 {
		book := swapBooks[option-2]
		if l.refuseLockedBook(player, book) {
			return true
		}
		return l.castSwapTo(player, spell, book)
	}
	// Wiki (Spellbook Swap): the runes are spent when a book
	// is selected, so the menu only checks them.
	if l.castable(player, spell) {
		l.openSpellbookSwap(player, spell)
	}
	return true
}

// castSwapTo pays for the swap and moves to book
// (LunarSpells.ts castSwapTo): Spellbook Swap ends Magic
// Imbue's effect (not its 21-tick cooldown), then swapTo
// sets the 200-tick expiry, changes the book, and sends the
// 2-minute line.
func (l *lunar) castSwapTo(player *game.Player, spell *lunarSpell, book game.Spellbook) bool {
	if !l.pay(player, spell) {
		return true
	}
	player.SetAttribute(magicImbueUntilAttribute, nil)
	l.swapTo(player, book)
	addMagicXP(player, spell.xp)
	return true
}

// swapTo is LunarSpells.swapTo: two minutes on the chosen
// book for one spell, then back to Lunar (Wiki: Spellbook
// Swap). The expiry is both the "lunar:spellbook-swap"
// attribute (which the game's endSpellbookSwap reads on any
// paid cast) and a session the 1-tick task expires.
func (l *lunar) swapTo(player *game.Player, book game.Spellbook) {
	expiresAt := l.now() + spellbookSwapTicks
	player.SetAttribute(spellbookSwapAttribute, expiresAt)
	game.ChangeSpellbook(player, book, true, nil)
	player.SendMessage("You have 2 minutes before your spellbook changes back!")
	l.startSession(player, &lunarSession{
		kind:      sessionSwap,
		expiresAt: expiresAt,
	})
}

// lockingQuest is SpellbookLocks.lockingQuest for the books
// Spellbook Swap can pick: Desert Treasure I for the
// Ancients, Lunar Diplomacy for the Lunars
// (SpellbookLocks.ts SPELLBOOK_QUESTS). Standard and Arceuus
// have no entry, so they are always open. The query fails
// closed (residual (a)); the config switch lifts it.
func (l *lunar) lockingQuest(player *game.Player, book game.Spellbook) (key, name string, locked bool) {
	if l.questRequirementsOff() {
		return "", "", false
	}
	switch book {
	case game.SpellbookAncient:
		key, name = "desert_treasure_i", "Desert Treasure I"
	case game.SpellbookLunar:
		key, name = "lunar_diplomacy", "Lunar Diplomacy"
	default:
		return "", "", false
	}
	query := &QuestStateRequest{Player: player, Key: key}
	l.emitEvent("quest:is-complete", query)
	return key, name, !query.Complete
}

// refuseLockedBook is LunarSpells.refuseLockedBook: a book
// the player hasn't unlocked is refused with the captured
// message box, and true. The book name is Ancient Magicks
// for the Ancients, "that spellbook" otherwise.
func (l *lunar) refuseLockedBook(player *game.Player, book game.Spellbook) bool {
	_, questName, locked := l.lockingQuest(player, book)
	if !locked {
		return false
	}
	bookName := "that spellbook"
	if book == game.SpellbookAncient {
		bookName = "Ancient Magicks"
	}
	// Captured with its colours (rsprox_transcripts/227/
	// 00086.txt, a league recording): "You need to have
	// completed <col=800000>Desert Treasure I<col=000000> in
	// order to use <col=000000>Ancient Magicks."
	text := "You need to have completed <col=800000>" + questName +
		"<col=000000> in order to use <col=000000>" + bookName + "."
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewStatementDialogue(0, text)))
	}
	return true
}

// openSpellbookSwap opens the book menu (LunarSpells.ts
// openSpellbookSwap): the menu offers only the spellbooks
// the player has access to. The cast is paid when a book is
// selected, so a menu left open while the book changed
// elsewhere casts nothing.
func (l *lunar) openSpellbookSwap(player *game.Player, spell *lunarSpell) {
	type bookChoice struct {
		book  game.Spellbook
		label string
	}
	var books []bookChoice
	for _, choice := range []bookChoice{
		{game.SpellbookNormal, "Standard"},
		{game.SpellbookAncient, "Ancient"},
		{game.SpellbookArceuus, "Arceuus"},
	} {
		if _, _, locked := l.lockingQuest(player, choice.book); !locked {
			books = append(books, choice)
		}
	}
	if len(books) == 0 {
		return
	}
	labels := make([]string, len(books))
	for i, choice := range books {
		labels[i] = choice.label
	}
	dm := player.GetDialogueManager()
	if dm == nil {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
			if dm := player.GetDialogueManager(); dm != nil {
				dm.Advance()
			}
			// The option values are the one-based child
			// indices (the fletching emptySpoolAction
			// comment): 1 is the first option.
			index := int(option) - 1
			if index < 0 || index >= len(books) {
				return
			}
			book := books[index].book
			if player.Spellbook() != game.SpellbookLunar {
				return
			}
			if l.refuseLockedBook(player, book) {
				return
			}
			l.castSwapTo(player, spell, book)
		}), labels...)))
}

// dialogueOptionActionFunc adapts a plain function to
// game.DialogueOptionAction (the fletching
// dialogueOptionActionFunc shape).
type dialogueOptionActionFunc func(game.DialogueOption)

// ExecuteOption implements game.DialogueOptionAction.
func (f dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) { f(option) }

// ---- Bake Pie (LunarSpells.ts:432-467) ----

// castBakePie bakes every uncooked pie one after another, a
// cast (runes and XP) per pie (Wiki: Bake Pie).
func (l *lunar) castBakePie(player *game.Player, spell *lunarSpell) bool {
	if l.nextPie(player) < 0 {
		if raw := l.anyPie(player); raw >= 0 {
			player.SendMessage(fmt.Sprintf("You need a Cooking level of %d to bake this pie.", pies[raw].cookLvl))
		} else {
			player.SendMessage("You do not have any uncooked pies to bake.")
		}
		return true
	}
	bake := l.bakePieStep(player, spell)
	if bake() {
		l.startSession(player, &lunarSession{
			kind:          sessionRepeat,
			spell:         spell,
			nextCastAt:    l.now() + bakeTicks,
			startLocation: player.Location(),
			step:          bake,
		})
	}
	return true
}

// nextPie is the next bakeable pie's slot: the first
// inventory item whose pie exists and whose Cooking level the
// player meets, or -1.
func (l *lunar) nextPie(player *game.Player) int {
	inv := player.Inventory()
	if inv == nil || player.Skills() == nil {
		return -1
	}
	cooking := player.Skills().CurrentLevel(game.SkillCooking)
	for slot, item := range inv.Items() {
		if !item.IsValid() {
			continue
		}
		if pie, ok := pies[item.ID()]; ok && cooking >= pie.cookLvl {
			return slot
		}
	}
	return -1
}

// anyPie is the id of any uncooked pie in the inventory,
// bakeable or not, or -1.
func (l *lunar) anyPie(player *game.Player) int {
	inv := player.Inventory()
	if inv == nil {
		return -1
	}
	for _, item := range inv.Items() {
		if item.IsValid() {
			if _, ok := pies[item.ID()]; ok {
				return item.ID()
			}
		}
	}
	return -1
}

// bakePieStep is one Bake Pie cast: the next pie, paid for,
// becomes its baked form, with Magic XP and Cooking XP, and
// the "cooking:success" emit. False when there is nothing
// left to bake (or the cast cannot be paid).
func (l *lunar) bakePieStep(player *game.Player, spell *lunarSpell) func() bool {
	return func() bool {
		slot := l.nextPie(player)
		if slot < 0 || !l.pay(player, spell) {
			return false
		}
		inv := player.Inventory()
		raw := inv.ItemAt(slot)
		pie := pies[raw.ID()]
		inv.SetItem(slot, game.NewItem(pie.baked, raw.Amount()))
		inv.RefreshItems()
		addMagicXP(player, spell.xp)
		if skills := player.Skills(); skills != nil {
			skills.AddExperiences(game.SkillCooking, pie.cookXP)
		}
		l.emitEvent("cooking:success", &CookingSuccessEvent{
			Player: player, Skill: game.SkillCooking,
			RawID: raw.ID(), ItemID: pie.baked, Amount: 1,
			Location: player.Location(),
		})
		return l.nextPie(player) >= 0
	}
}

// ---- Humidify (LunarSpells.ts:469-484) ----

// castHumidify fills every empty vessel in one cast; Farming
// adds seedlings and watering cans through
// "magic:water-containers" (Wiki: Humidify).
func (l *lunar) castHumidify(player *game.Player, spell *lunarSpell) bool {
	containers := make(map[int]int, len(waterContainers))
	for k, v := range waterContainers {
		containers[k] = v
	}
	l.emitEvent("magic:water-containers", &WaterContainersRequest{Player: player, Containers: containers})
	inv := player.Inventory()
	if inv == nil {
		return true
	}
	has := false
	for _, item := range inv.Items() {
		if item.IsValid() {
			if _, ok := containers[item.ID()]; ok {
				has = true
				break
			}
		}
	}
	if !has {
		player.SendMessage("You do not have any containers that can be filled with water.")
		return true
	}
	if !l.pay(player, spell) {
		return true
	}
	for slot, item := range inv.Items() {
		if item.IsValid() {
			if filled, ok := containers[item.ID()]; ok {
				inv.SetItem(slot, game.NewItem(filled, item.Amount()))
			}
		}
	}
	inv.RefreshItems()
	l.emitEvent("magic:humidified", &HumidifiedEvent{Player: player})
	addMagicXP(player, spell.xp)
	return true
}

// ---- Hunter Kit (LunarSpells.ts:486-497) ----

// castHunterKit makes one hunter kit, which opens into the
// Hunter gear (Wiki: Hunter Kit).
func (l *lunar) castHunterKit(player *game.Player, spell *lunarSpell) bool {
	inv := player.Inventory()
	if inv == nil {
		return true
	}
	if inv.Contains(hunterKitID) || l.hasAllHunterKit(inv) {
		player.SendMessage("Why do you want to create a kit? You already have all the Hunter equipment it contains.")
		return true
	}
	if inv.GetFreeSlots() < 1 {
		player.SendMessage("You don't have enough inventory space.")
		return true
	}
	if !l.pay(player, spell) {
		return true
	}
	inv.Adds(hunterKitID, 1)
	inv.RefreshItems()
	addMagicXP(player, spell.xp)
	return true
}

// hasAllHunterKit reports whether the inventory holds every
// Hunter Kit content item.
func (l *lunar) hasAllHunterKit(inv *game.Inventory) bool {
	for _, id := range hunterKitContents {
		if !inv.Contains(id) {
			return false
		}
	}
	return true
}

// ---- Magic Imbue (LunarSpells.ts:499-512) ----

// castMagicImbue lets combination runes be crafted without
// the talisman for 21 ticks (Wiki: Magic Imbue). The
// cooldown is its own clock, so Spellbook Swap ending the
// effect keeps the cooldown.
func (l *lunar) castMagicImbue(player *game.Player, spell *lunarSpell) bool {
	now := l.now()
	if attrCycle(player, magicImbueReadyAtAttribute) > now {
		player.SendMessage("You can't use that spell yet.")
		return true
	}
	if !l.pay(player, spell) {
		return true
	}
	player.SetAttribute(magicImbueUntilAttribute, now+magicImbueTicks)
	player.SetAttribute(magicImbueReadyAtAttribute, now+magicImbueTicks)
	player.SendMessage("You are charged to combine runes!")
	addMagicXP(player, spell.xp)
	return true
}

// ---- Astral Contact (LunarSpells.ts:544-572) ----

// castAstralContact pays, then opens the NPC Contact menu
// (LunarSpells.ts openNpcContact): the slayer masters, four
// to a page, with the "magic:npc-contact-selected" event
// claiming a pick.
func (l *lunar) castAstralContact(player *game.Player, spell *lunarSpell) bool {
	if !l.pay(player, spell) {
		return true
	}
	addMagicXP(player, spell.xp)
	l.openNpcContact(player, 0)
	return true
}

// openNpcContact opens one page of the NPC Contact menu.
func (l *lunar) openNpcContact(player *game.Player, offset int) {
	contacts := []string{"Nieve", "Duradel", "Konar quo Maten", "Mazchna"}
	l.emitEvent("magic:npc-contact", &NPCContactRequest{Player: player, Contacts: contacts})
	dm := player.GetDialogueManager()
	if dm == nil {
		return
	}
	page := contacts
	more := false
	if offset+4 < len(contacts) {
		page = contacts[offset : offset+4]
		more = true
	} else if offset < len(contacts) {
		page = contacts[offset:]
	} else {
		page = nil
	}
	options := append([]string{}, page...)
	if more {
		options = append(options, "More contacts...")
	}
	if len(options) == 0 {
		return
	}
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(
		game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
			if dm := player.GetDialogueManager(); dm != nil {
				dm.Advance()
			}
			index := int(option) - 1
			if more && index == len(page) {
				l.openNpcContact(player, offset+4)
				return
			}
			if index < 0 || index >= len(page) {
				return
			}
			contact := page[index]
			selected := &NPCContactSelectedEvent{Player: player, Name: contact}
			l.emitEvent("magic:npc-contact-selected", selected)
			if !selected.Handled {
				player.SendMessage("You contact " + contact + ".")
			}
		}), options...)))
}

// ---- String Jewellery (LunarSpells.ts:514-533) ----

// castStringJewellery strings each unstrung amulet, one every
// 3 ticks, a cast (runes and XP) per amulet (Wiki: String
// Jewellery).
func (l *lunar) castStringJewellery(player *game.Player, spell *lunarSpell) bool {
	if l.nextUnstrung(player) < 0 {
		player.SendMessage("You do not have any unstrung amulets to string.")
		return true
	}
	stringOne := l.stringStep(player, spell)
	if stringOne() {
		l.startSession(player, &lunarSession{
			kind:          sessionRepeat,
			spell:         spell,
			nextCastAt:    l.now() + stringTicks,
			startLocation: player.Location(),
			step:          stringOne,
		})
	}
	return true
}

// nextUnstrung is the slot of the first unstrung amulet, or
// -1.
func (l *lunar) nextUnstrung(player *game.Player) int {
	inv := player.Inventory()
	if inv == nil {
		return -1
	}
	for slot, item := range inv.Items() {
		if item.IsValid() {
			if _, ok := unstrung[item.ID()]; ok {
				return slot
			}
		}
	}
	return -1
}

// stringStep is one String Jewellery cast: the next amulet,
// paid for, becomes its strung form, with Magic XP and 4
// Crafting XP. False when there is nothing left to string
// (or the cast cannot be paid).
func (l *lunar) stringStep(player *game.Player, spell *lunarSpell) func() bool {
	return func() bool {
		slot := l.nextUnstrung(player)
		if slot < 0 || !l.pay(player, spell) {
			return false
		}
		inv := player.Inventory()
		raw := inv.ItemAt(slot)
		inv.SetItem(slot, game.NewItem(unstrung[raw.ID()], raw.Amount()))
		inv.RefreshItems()
		addMagicXP(player, spell.xp)
		if skills := player.Skills(); skills != nil {
			skills.AddExperiences(game.SkillCrafting, stringCraftingXP)
		}
		return l.nextUnstrung(player) >= 0
	}
}
