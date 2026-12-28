package quests

import (
	"osrs-go-server/internal/game"
)

// Phase 83 batch 1 shared helpers (Priest in Peril,
// Waterfall Quest, The Dig Site): attribute reads,
// inventory shorthand, statement/item dialogue boxes and
// plain tile moves, in the shapes the three upstream
// quest files use throughout.

func p83AttrBool(p *game.Player, key string) bool {
	return p != nil && p.GetAttribute(key) == true
}

func p83AttrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	return attrInt(p.GetAttribute(key))
}

func p83Held(p *game.Player, itemID, amount int) bool {
	return p != nil && p.Inventory().GetAmount(itemID) >= amount
}

// p83InBank reports an item in any bank tab.
func p83InBank(p *game.Player, itemID int) bool {
	if p == nil {
		return false
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.Contains(itemID) {
			return true
		}
	}
	return false
}

// p83Owned is held or banked (bank tabs only; the
// search tab repeats them and placeholders hold 0, so a
// positive amount is the test, as upstream).
func p83Owned(p *game.Player, itemID int) bool {
	if p83Held(p, itemID, 1) {
		return true
	}
	if p == nil {
		return false
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

func p83Statement(p *game.Player, text string) {
	if p == nil {
		return
	}
	game.SendStatementDialogue(p, text, true)
}

func p83ItemStatement(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(
			game.NewItemStatementDialogue(0, itemID, text)))
}

func p83SwapStatement(p *game.Player, givenID, takenID int, text string) {
	if p == nil {
		return
	}
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(
			game.NewDoubleItemStatementDialogue(0, givenID, takenID, text)))
}

func p83PlayerLine(p *game.Player, text string, expression int) {
	if p == nil {
		return
	}
	line := game.NewPlayerDialogue(0, text)
	if expression > 0 {
		line.WithExpression(game.DialogueExpression(expression))
	}
	p.GetDialogueManager().StartDialogues(
		game.NewDialogueChainBuilder().Add(line))
}

// p83MoveTo is the plain moveTo the quest files use for
// door/barrier/tomb landings: queue reset, set tile,
// region change.
func p83MoveTo(p *game.Player, tile game.Location) {
	if p == nil {
		return
	}
	p.MovementQueue().Reset(true)
	p.SetLocation(tile)
	p.MovementQueue().HandleRegionChange()
}

// p83Sender is the session surface batch 1 sends
// through beyond questSender (varp/varbit).
type p83Sender interface {
	questSender
	SendInterface(id int)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendGraphic(id, height, delay, x, y, level int)
	SendSoundEffect(soundID, loopType, delay, volume int)
}

func p83SenderOf(p *game.Player) p83Sender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(p83Sender)
	return sender
}

func p83Sound(p *game.Player, soundID, delay int) {
	game.SendSound(p, game.NewSound(soundID, 1, delay, 0))
}
