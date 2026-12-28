package interfaces

import (
	"osrs-go-server/internal/game"
)

// ValueWarning.js: what an item is worth, the "Set value
// threshold" number prompt, and the item box + two options
// every warning asks with. Shared by AlchemyWarningThreshold
// and ValueWarnings.

// itemValue is ValueWarning.itemValue: the Grand Exchange
// guide price of the unnoted item times the quantity; an
// untradeable item has no worth.
func itemValue(p *game.Player, itemID, amount int) int {
	if itemID <= 0 || !tradeable(p, itemID) {
		return 0
	}
	price := 0
	if src, ok := p.ItemDefinitions().(game.ShopItemDefinitionSource); ok {
		price = src.ItemGrandExchangeValue(unnoted(p, itemID))
	}
	if price < 0 {
		price = 0
	}
	if amount < 0 {
		amount = 0
	}
	return price * amount
}

func unnoted(p *game.Player, itemID int) int {
	if src := p.ItemDefinitions(); src != nil {
		if base := src.UnNote(itemID); base > 0 {
			return base
		}
	}
	return itemID
}

// tradeable is ValueWarning.tradeable: the unnoted definition's
// isTradeable.
func tradeable(p *game.Player, itemID int) bool {
	src := p.ItemDefinitions()
	if src == nil {
		return false
	}
	return src.IsTradeable(unnoted(p, itemID))
}

// reaches is ValueWarning.reaches: worth at least the
// threshold; a threshold of 0 never warns.
func reaches(value, threshold int) bool {
	return threshold > 0 && value >= threshold
}

// promptSetting is ValueWarning.promptSetting: asks for a
// number row's value, clamped to 0..max, saved through
// settings:set.
func (s *state) promptSetting(p *game.Player, settingID int, prompt string, max int) {
	promptNumber(p, prompt, func(amount int) {
		s.emit("settings:set", map[string]any{
			"player": p, "settingId": settingID,
			"value": clampInt(amount, 0, max),
		})
	}, nil)
}

type dialogueOptionActionFunc func(option game.DialogueOption)

func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}

type chatboxCloser interface {
	CloseChatboxFor(owner any) bool
}

// confirmWarning is ValueWarning.confirm: text in an item box
// (or a statement box), then title over two options; proceed
// runs on the first option only. Only the chatbox closes.
func confirmWarning(p *game.Player, itemID int, text, title, yes, no string, proceed func()) {
	owner := &struct{}{}
	chain := game.NewDialogueChainBuilder()
	if itemID > 0 {
		chain.Add(game.NewItemStatementDialogue(0, itemID, text))
	} else {
		chain.Add(game.NewStatementDialogue(0, text))
	}
	chain.Add(game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
		if closer, ok := p.Session.(chatboxCloser); ok {
			closer.CloseChatboxFor(owner)
		}
		if int(option) == 1 && proceed != nil {
			proceed()
		}
	}), yes, no).SetTitle(title))
	p.GetDialogueManager().StartDialogues(chain, owner)
}
