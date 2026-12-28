package areas

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// HouseOnTheHillChest.plugin.js: the stone chest upstairs in
// Fossil Island's House on the Hill (loc fossil_dkl_chest1 =
// ObjectIdentifiers.STONE_CHEST 30720), giving the ten Fossil
// Island Notes for numulites (21555). First Search finds the
// hole (persisted); then 100 numulites a try: open / clunk /
// spike, a third each. Note ownership is inventory, worn or
// bank (upstream's own gap: no note book yet).
const (
	chestHoleAttr     = "house-on-the-hill:chest-hole-found"
	chestStoneChestID = 30720
	chestNumuliteID   = 21555
	chestPerTry       = 100
	chestInsertAnim   = 832
	chestInsertSound  = 2402
	chestClunkSound   = 2386
	chestOpenSound    = 2387
	chestHeadNeutral  = 589
	chestHeadQuiz     = 554
)

// chestNotes in hand-out order (fossil_note1-10 identifiers).
var chestNotes = []int{
	21664, 21666, 21668, 21670, 21672,
	21674, 21676, 21678, 21680, 21682,
}

func chestOwns(p *game.Player, itemID int) bool {
	if p.Inventory().Contains(itemID) {
		return true
	}
	if p.Equipment() != nil && p.Equipment().Contains(itemID) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

func chestNextNote(p *game.Player) int {
	for _, id := range chestNotes {
		if !chestOwns(p, id) {
			return id
		}
	}
	return -1
}

// chestSpikeDamage: 5 + a twentieth of current Hitpoints,
// never the last Hitpoint.
func chestSpikeDamage(hitpoints int) int {
	return max(0, min(hitpoints-1, 5+hitpoints/20))
}

// chestRollOutcome: open/clunk/spike, equal thirds.
func (s *state) chestRollOutcome() string {
	roll := s.rand() * 3
	switch {
	case roll < 1:
		return "open"
	case roll < 2:
		return "clunk"
	default:
		return "spike"
	}
}

func (s *state) chestMenu(p *game.Player, index int, title, yes, no string, onYes func()) game.Dialogue {
	return chooseEntry(index, title, []string{yes, no}, func(chosen int) {
		if chosen == 0 {
			onYes()
		} else {
			closeDialogue(p)
		}
	})
}

func (s *state) chestInsertOne(p *game.Player) {
	if !p.Inventory().Contains(chestNumuliteID) {
		closeDialogue(p)
		return
	}
	p.Inventory().Delete(chestNumuliteID, 1)
	p.SetAttribute(chestHoleAttr, true)
	p.PerformAnimation(chestInsertAnim, 0)
	if snd := senderOf(p); snd != nil {
		snd.SendSound(chestInsertSound, 1, 0)
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, chestNumuliteID,
				"You place a numulite into the hole, it rattles around and a mechanism clicks a few times and the lid opens ever so slightly.")).
			Add(game.NewItemStatementDialogue(1, chestNumuliteID,
				"You notice a scratched number 100 near the hole. Perhaps you should feed in more numulites?")).
			Add(game.NewEndDialogue(2)))
	}
}

func (s *state) chestStab(p *game.Player) {
	p.SendMessage("The numulites seem to rattle louder and a spike shoots out of the hole, stabbing you.")
	p.ForceChat("Ow!")
	damage := chestSpikeDamage(p.Skills().CurrentLevel(game.SkillHitpoints))
	if damage > 0 {
		if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
			combat.HitQueue().AddPendingDamage([]*game.HitDamage{
				game.NewHitDamage(damage, game.HitMaskRed),
			})
		}
	}
}

func (s *state) chestOpen(p *game.Player) {
	note := chestNextNote(p)
	if note < 0 {
		p.SendMessage("You don't find anything much of interest.")
		say(p, []dialogueLine{{player: true,
			text: "Hmm, maybe I have all the old notes now.", anim: chestHeadQuiz}}, nil)
		return
	}
	if p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Add(game.NewItem(note, 1), true)
	} else {
		s.dropForPlayer(p, note, p.Location())
	}
	s.emitEvent("collection-log:obtain", map[string]any{
		"player": p, "itemId": note, "amount": 1,
	})
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, note,
				"The chest pops open and you snatch a very aged piece of parchment before it slams shut again.")).
			Add(game.NewEndDialogue(1)))
	}
}

func (s *state) chestInsertHundred(p *game.Player) {
	if p.Inventory().GetAmount(chestNumuliteID) < chestPerTry {
		closeDialogue(p)
		return
	}
	p.Inventory().Delete(chestNumuliteID, chestPerTry)
	outcome := s.chestRollOutcome()
	if snd := senderOf(p); snd != nil {
		sound := chestClunkSound
		if outcome == "open" {
			sound = chestOpenSound
		}
		snd.SendSound(sound, 1, 0)
	}
	if outcome == "open" {
		s.chestOpen(p)
		return
	}
	closeDialogue(p)
	if outcome == "spike" {
		s.chestStab(p)
	} else {
		p.SendMessage("The numulites seem to clunk hollowly and nothing happens to the chest.")
	}
}

func (s *state) chestSearch(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != chestStoneChestID {
		return false
	}
	p := event.Player
	if !attrBool(p, chestHoleAttr) {
		hole := dialogueLine{text: "It looks like the hole in the front of this locked chest exactly the size of a numulite."}
		if !p.Inventory().Contains(chestNumuliteID) {
			// Statement box, then End (upstream StatementDialogue).
			if dm := p.GetDialogueManager(); dm != nil {
				dm.StartDialogues(game.NewDialogueChainBuilder().
					Add(game.NewStatementDialogue(0, hole.text)).
					Add(game.NewEndDialogue(1)))
			}
		} else if dm := p.GetDialogueManager(); dm != nil {
			dm.StartDialogues(game.NewDialogueChainBuilder().
				Add(game.NewStatementDialogue(0, hole.text)).
				Add(s.chestMenu(p, 1, "Insert a numulite into the hole?",
					"Yes, insert a numulite.", "No, keep my numulites!",
					func() { s.chestInsertOne(p) })))
		}
		return true
	}
	if p.Inventory().GetAmount(chestNumuliteID) < chestPerTry {
		say(p, []dialogueLine{{player: true,
			text: "Perhaps I should have brought some more numulites with me.",
			anim: chestHeadNeutral}}, nil)
		return true
	}
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(s.chestMenu(p, 0, "Insert 100 numulites into the hole?",
				"Yes, insert 100 numulites.", "Don't waste numulites!",
				func() { s.chestInsertHundred(p) })))
	}
	return true
}

// HouseOnTheHillChestPlugin is the registered plugin value.
var HouseOnTheHillChestPlugin = plugins.Plugin{
	Name:        "HouseOnTheHillChest",
	Description: "Fossil Island's House on the Hill stone chest: numulites for the ten Fossil Island Notes, or a clunk or a spike.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(chestHoleAttr, false)
		api.OnObjectInteractionNamed("Stone chest",
			map[string]plugins.ObjectInteractionHandler{"Search": shared.chestSearch})
	},
}
