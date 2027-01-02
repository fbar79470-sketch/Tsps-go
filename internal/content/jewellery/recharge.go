// Recharging: Recharge.Jewellery.js (Fountain of Heroes /
// Fountain of Rune / Legends' Guild totem pole) and
// RechargeDragonstone.Jewellery.js (the Lunar spell).
package jewellery

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	runeCharges   = 6
	guildCharges  = 4
	wealthCharges = 5

	// Legends' Guild totem pole variants (ObjectIdentifiers
	// TOTEM_POLE_5 / TOTEM_POLE_7); other Totem Poles are scenery.
	totemPole5 = 31878
	totemPole7 = 31879

	eternalGloryID = 19707

	// Recharge Dragonstone (level 89 Lunar).
	spellName      = "recharge dragonstone"
	spellLevel     = 89
	spellXP        = 97 // 97.5 upstream; integer XP store truncates
	spellCharges   = 4
	lunarDefence   = 40
	castAnimation  = 4413
	castGraphic    = 747
	runeWater      = 555
	runeSoul       = 566
	runeAstral     = 9075
	diaryMessage   = "You need to complete the hard Fremennik Diary to cast this spell."
	nothingMessage = "You have no dragonstone jewellery that this spell can recharge."
)

var spellRunes = [][2]int{{runeWater, 4}, {runeAstral, 1}, {runeSoul, 1}}

// rechargeEntry is one rechargeable item id's piece and charges.
type rechargeEntry struct {
	piece   *piece
	charges int
	noted   bool
}

// rechargeTable maps every rechargeable id (spent and charged)
// to its entry; ring of wealth variants ride the wealth piece.
var rechargeTable = func() map[int]*rechargeEntry {
	m := map[int]*rechargeEntry{}
	for _, p := range pieces {
		if p.recharge == nil {
			continue
		}
		if p.spent != 0 {
			m[p.spent] = &rechargeEntry{piece: p, charges: 0}
		}
		for _, c := range p.charged {
			m[c[0]] = &rechargeEntry{piece: p, charges: c[1]}
		}
	}
	// Imbued uncharged ring of wealth.
	m[12785] = &rechargeEntry{piece: pieceByKey("wealth"), charges: 0}
	return m
}()

// chargingSite names the site an item-on-object event hit, or "".
// Packets carry the morph parent, so fountains match by the
// forPlayer definition name; the totem by its variant id.
func (s *shared) chargingSite(event *plugins.ItemOnObjectEvent) string {
	if s.api == nil {
		return ""
	}
	def := s.api.ObjectDefinition(event.ObjectID, event.Player)
	if def == nil {
		return ""
	}
	switch def.Name() {
	case "Fountain of Rune":
		return "rune"
	case "Fountain of Heroes":
		return "heroes"
	}
	if def.ID() == totemPole5 || def.ID() == totemPole7 {
		return "totem"
	}
	return ""
}

// rechargeableEntry resolves an item id at a site, unnoting bank
// notes. Only skills necklaces and combat bracelets can be
// charged as banknotes at the Fountain of Rune.
func rechargeableEntry(player *game.Player, itemID int, site string) *rechargeEntry {
	if itemID <= 0 {
		return nil
	}
	noted := false
	base := itemID
	if defs := player.ItemDefinitions(); defs != nil && defs.IsNoted(itemID) {
		noted = true
		base = defs.UnNote(itemID)
	}
	entry := rechargeTable[base]
	if entry == nil {
		return nil
	}
	if noted && (site != "rune" || !entry.piece.recharge.totem) {
		return nil
	}
	return &rechargeEntry{piece: entry.piece, charges: entry.charges, noted: noted}
}

func (s *shared) rechargeFits(player *game.Player, p *piece, site string) bool {
	if p.recharge.wealth {
		return site == "rune"
	}
	if p.recharge.questKey != "" && !s.questComplete(player, p.recharge.questKey) {
		return false
	}
	switch site {
	case "rune":
		return true
	case "totem":
		return p.recharge.totem
	default: // heroes
		return p.recharge.heroes
	}
}

func (p *piece) chargedID(charges int) int {
	for _, c := range p.charged {
		if c[1] == charges {
			return c[0]
		}
	}
	return 0
}

// rechargeAtFountain is Recharge.Jewellery.js rechargeAtFountain:
// using one fitting piece on a site recharges every fitting piece
// carried or worn.
func (s *shared) rechargeAtFountain(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	site := s.chargingSite(event)
	if site == "" {
		return
	}
	player := event.Player
	used := rechargeableEntry(player, event.ItemID, site)
	if used == nil {
		if site == "totem" {
			// Any other item on the totem: the touch line now,
			// the sound two ticks later.
			event.Handled = true
			player.SendTypedMessage(105, "You touch the item against the totem pole... but nothing interesting happens.", "")
			s.later(2, func() { game.SendSoundEffect(player, 2238, 1, 0, 1) })
		}
		return
	}
	if !s.rechargeFits(player, used.piece, site) {
		event.Handled = true
		player.SendMessage("Nothing interesting happens.")
		return
	}
	event.Handled = true
	eternal, changed, totemDiary := false, false, false
	var lastKey string
	var lastID int
	for _, c := range containersOf(player) {
		for slot, item := range c.Items() {
			entry := rechargeableEntry(player, item.ID(), site)
			if entry == nil || !s.rechargeFits(player, entry.piece, site) {
				continue
			}
			target := guildCharges
			switch {
			case entry.piece.recharge.wealth:
				target = wealthCharges
			case site == "rune":
				target = runeCharges
			}
			if entry.charges >= target {
				continue
			}
			chance := 0
			if site == "rune" {
				chance = entry.piece.recharge.eternalChance
			}
			if chance > 0 && s.rand() < 1/float64(chance) {
				c.SetItem(slot, game.NewItem(eternalGloryID, 1))
				eternal = true
				bump253(player, eternalAttr253)
			} else {
				chargedID := entry.piece.chargedID(target)
				if entry.noted {
					if notes, ok := player.ItemDefinitions().(game.ItemNoteIDSource); ok {
						if noteID := notes.NoteID(chargedID); noteID > 0 {
							chargedID = noteID
						}
					}
				}
				c.SetItem(slot, game.NewItem(chargedID, item.Amount()))
			}
			changed = true
			add253(player, rechargedAttr253, item.Amount())
			lastKey = entry.piece.key
			lastID = c.Items()[slot].ID()
			if site == "totem" && (entry.piece.key == "skills" || entry.piece.key == "combat") {
				totemDiary = true
			}
		}
		c.RefreshItems()
	}
	if !changed {
		if site == "totem" {
			player.SendMessage("You don't have any jewellery that the totem can recharge.")
		} else {
			player.SendMessage("Nothing interesting happens.")
		}
		return
	}
	if totemDiary {
		s.emitEvent("diary:task", map[string]any{
			"player": player, "diary": "ardougne", "task": ardougneHardRechargeTask,
		})
	}
	switch {
	case eternal:
		player.SendMessage("The power of the fountain is transferred into an amulet of eternal glory. It will now have unlimited charges.")
	case site == "totem":
		s.totemBox(player, lastKey, lastID)
	default:
		player.SendMessage("You feel a power emanating from the fountain as it recharges your jewellery.")
	}
}

// later runs action ticks ticks from now (now, with no task
// manager in tests).
func (s *shared) later(ticks int, action func()) {
	if s.api != nil {
		if tm := s.api.GetTaskManager(); tm != nil {
			tm.Schedule(game.NewTask(ticks, func(int64) bool {
				action()
				return true
			}))
			return
		}
	}
	action()
}

var totemText = map[string]string{
	"combat": "You feel a power emanating from the totem pole as it recharges your bracelet. You can now rub the bracelet to teleport and wear it to get information while on a Slayer assignment.",
	"skills": "You feel a power emanating from the totem pole as it recharges your necklace. You can now rub the necklace to teleport and wear it to get more caskets while big net Fishing.",
}

// totemBox: on arrival the touch line and anim 827 (the
// jewellery is charged that tick); two ticks later an item
// box shows the last piece charged.
func (s *shared) totemBox(player *game.Player, lastKey string, lastID int) {
	player.SendTypedMessage(105, "You touch the jewellery against the totem pole...", "")
	player.PerformAnimation(827, 0)
	text := totemText[lastKey]
	if text == "" {
		return
	}
	s.later(2, func() {
		if manager := player.GetDialogueManager(); manager != nil {
			manager.StartDialogues(game.NewDialogueChainBuilder().
				Add(game.NewItemStatementDialogue(0, lastID, text)).
				Add(game.NewEndDialogue(1)))
		}
	})
}

// ---- Recharge Dragonstone ----

// spellRechargeable maps ids the spell recharges (below 4 charges
// or spent) to their piece.
var spellRechargeable = func() map[int]*piece {
	m := map[int]*piece{}
	for _, p := range pieces {
		if p.recharge == nil || p.recharge.wealth {
			continue
		}
		for _, c := range p.charged {
			if c[1] < spellCharges {
				m[c[0]] = p
			}
		}
		if p.spent != 0 {
			m[p.spent] = p
		}
	}
	return m
}()

type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *shared) fremennikHardComplete(player *game.Player) bool {
	request := &diaryCompleteRequest{Player: player, Diary: "fremennik", Tier: "hard"}
	s.emitEvent("diary:is-complete", request)
	return request.Complete
}

// spellItems is the inventory slots the spell would recharge:
// glories always, skills/combat only after Legends' Quest.
func (s *shared) spellItems(player *game.Player) []int {
	var slots []int
	inv := player.Inventory()
	if inv == nil {
		return slots
	}
	for slot, item := range inv.Items() {
		p := spellRechargeable[item.ID()]
		if p == nil {
			continue
		}
		if p.recharge.spellNeedsQuest && !s.questComplete(player, p.recharge.questKey) {
			continue
		}
		slots = append(slots, slot)
	}
	return slots
}

// canCastSpell is the local Spell.canCast restatement (the
// craftingspells precedent): Magic level, spellbook, runes
// (inventory or rune source); consume pays them.
func (s *shared) canCastSpell(player *game.Player, consume bool) bool {
	if player == nil || player.Skills() == nil {
		return false
	}
	if player.Skills().CurrentLevel(game.SkillMagic) < spellLevel {
		player.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", spellLevel))
		return false
	}
	if player.Spellbook() != game.SpellbookLunar {
		game.SetAutocast(player, nil)
		if combat := player.GetCombat(); combat != nil {
			combat.Reset()
		}
		return false
	}
	var shortfall []game.Item
	inv := player.Inventory()
	for _, runeCost := range spellRunes {
		have := 0
		if inv != nil {
			have = inv.GetAmount(runeCost[0])
		}
		if short := runeCost[1] - have; short > 0 {
			shortfall = append(shortfall, game.NewItem(runeCost[0], short))
		}
	}
	if len(shortfall) > 0 &&
		(game.Hooks.CheckSpellRuneSource == nil || !game.Hooks.CheckSpellRuneSource(player, shortfall)) {
		player.SendMessage(s.missingRunesMessage(player, shortfall))
		return false
	}
	if !consume {
		return true
	}
	saving := &game.MagicRuneSavingPayload{Player: player, Offensive: false}
	s.emitEvent("magic:rune-saving", saving)
	if saving.Saved {
		if saving.Message != "" {
			player.SendMessage(saving.Message)
		}
		return true
	}
	if inv != nil {
		for _, runeCost := range spellRunes {
			inv.Deletes(game.NewItem(runeCost[0], runeCost[1]))
		}
	}
	if len(shortfall) > 0 && game.Hooks.ConsumeSpellRuneSource != nil {
		game.Hooks.ConsumeSpellRuneSource(player, shortfall)
	}
	return true
}

func (s *shared) missingRunesMessage(player *game.Player, shortfall []game.Item) string {
	if len(shortfall) == 0 {
		return "You do not have the required items to cast this spell."
	}
	name := player.ItemName(shortfall[0].ID())
	if name == "" {
		return "You do not have the required items to cast this spell."
	}
	return "You do not have enough " + titleCaseWords(name) + "s to cast this spell."
}

func titleCaseWords(text string) string {
	words := strings.Fields(text)
	for i, word := range words {
		if word != "" {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(words, " ")
}

// castRechargeDragonstone is RechargeDragonstone.Jewellery.js
// castRechargeDragonstone.
func (s *shared) castRechargeDragonstone(event *plugins.SpellCastEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	if strings.ToLower(strings.TrimSpace(event.SpellName)) != spellName {
		return
	}
	if event.OpID != 0 && event.OpID != 1 {
		return
	}
	event.Handled = true
	player := event.Player
	if player.Skills() == nil || player.Skills().MaxLevel(game.SkillDefence) < lunarDefence {
		player.SendMessage("You need at least level 40 Defence to cast Lunar spells.")
		return
	}
	if !s.canCastSpell(player, false) {
		return
	}
	if !s.fremennikHardComplete(player) {
		player.SendMessage(diaryMessage)
		return
	}
	slots := s.spellItems(player)
	if len(slots) == 0 {
		player.SendMessage(nothingMessage)
		return
	}
	if !s.canCastSpell(player, true) {
		return
	}
	player.PerformAnimation(castAnimation, 0)
	player.PerformGraphic(castGraphic, 0, 0)
	inv := player.Inventory()
	for _, slot := range slots {
		item := inv.Items()[slot]
		if p := spellRechargeable[item.ID()]; p != nil {
			inv.SetItem(slot, game.NewItem(p.chargedID(spellCharges), 1))
		}
	}
	inv.RefreshItems()
	bump253(player, spellCastsAttr253)
	add253(player, rechargedAttr253, len(slots))
	player.Skills().AddExperiences(game.SkillMagic, spellXP)
}
