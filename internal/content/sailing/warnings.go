// The boat warnings (DropWarning.Sailing.js +
// TeleportWarning.Sailing.js): dropping an item on a deck
// asks first, and teleporting off your boat at sea asks
// first.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// dialogueOptionActionFunc adapts a function to
// game.DialogueOptionAction.
type dialogueOptionActionFunc func(option game.DialogueOption)

// ExecuteOption runs the function.
func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}

// chatboxCloser is the session's owner-scoped chatbox close.
type chatboxCloser interface {
	CloseChatboxFor(owner any) bool
}

func closeChatboxFor(p *game.Player, owner any) {
	if closer, ok := p.Session.(chatboxCloser); ok {
		closer.CloseChatboxFor(owner)
	}
}

// --- DropWarning (DropWarning.Sailing.js) ---

const (
	dropWarningSetting    = 465
	dropWarningDontAsk    = 18143
	dropWarningSession    = 19114
	dropWarningSessionKey = "sailing:drop-warning-off"
	dropWarningName       = "boat"

	dropWarningTextBox = "Are you sure you want to put that down? If you leave the boat, you<br>may not be able to retrieve it."
	dropWarningTitle   = "Select an option"
)

var dropWarningOptions = []string{
	"Put it down.",
	"Put it down, and don't ask again.",
	"Put it down, and don't ask again this session.",
	"Don't drop it.",
}

// dropWarningAsks reports whether the boat drop warning
// applies (DropWarning.Sailing.js asks).
func (s *shared) dropWarningAsks(p *game.Player) bool {
	manager := s.boatManager()
	if manager == nil || manager.GetBoatAboard(&p.Mobile) == nil {
		return false
	}
	if getVarbit(p, dropWarningDontAsk) != 0 {
		return false
	}
	off, _ := p.GetAttribute(dropWarningSessionKey).(bool)
	return !off
}

// dropWarning is the item:drop-warning handler
// (DropWarning.Sailing.js dropWarning).
func (s *shared) dropWarning(payload any) {
	request, ok := payload.(*game.DropWarningRequest)
	if !ok || request == nil || request.Player == nil || request.Warned {
		return
	}
	for _, answered := range request.Answered {
		if answered == dropWarningName {
			return
		}
	}
	p := request.Player
	if !s.dropWarningAsks(p) {
		return
	}
	request.Warned = true
	owner := &struct{}{}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, dropWarningTextBox)).
		Add(game.NewOptionDialogue(1, dialogueOptionActionFunc(func(option game.DialogueOption) {
			closeChatboxFor(p, owner)
			choice := int(option)
			if choice == 2 {
				s.emitEvent("settings:set", map[string]any{"player": p, "settingId": dropWarningSetting, "value": 1})
			}
			if choice == 3 {
				p.SetAttribute(dropWarningSessionKey, true)
				sendVarbit(p, dropWarningSession, 1)
			}
			if choice >= 1 && choice <= 3 && request.Proceed != nil {
				request.Proceed(dropWarningName)
			}
		}), dropWarningOptions...).SetTitle(dropWarningTitle))
	p.GetDialogueManager().StartDialogues(chain, owner)
}

// --- TeleportWarning (TeleportWarning.Sailing.js) ---

const (
	teleportWarningVarbit  = 16620
	teleportWarningSetting = 471
	teleportWarningTextBox = "Leaving your boat while out at sea will result in it being <col=7f0000>lost</col>. If this<br>" +
		"happens, retrieving it will <col=7f0000>incur a gold fee</col> and any <col=7f0000>fish, salvage,<br>" +
		"<col=7f0000>crates or bounty parts</col> on board will be <col=7f0000>lost</col>."
	teleportWarningQuestion = "Accept that your boat will be lost at sea?"
	teleportWarningYes      = "Yes, teleport away from it."
	teleportWarningYesNever = "Yes, teleport away and don't ask this again."
	teleportWarningNo       = "No, stay on the boat."
)

// teleportWarns reports whether the teleport warning row
// is ticked (TeleportWarning.Sailing.js warns).
func teleportWarns(p *game.Player) bool {
	return getVarbit(p, teleportWarningVarbit) != 1
}

// askTeleportWarning shows the message box; its continue
// asks the question (TeleportWarning.Sailing.js ask).
func (s *shared) askTeleportWarning(p *game.Player, answer []any) {
	chain := game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, teleportWarningTextBox)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.api.SendMultiChatboxPrompt(p, teleportWarningQuestion, answer...)
		})))
	p.GetDialogueManager().StartDialogues(chain)
}

// confirmTeleport wraps a teleport request's proceed so
// the boat warning comes after any other plugin's question
// (TeleportWarning.Sailing.js confirmTeleport).
func (s *shared) confirmTeleport(p *game.Player, proceed func(), recheck func() bool, refused func(), wrap func(func())) {
	core := s.sailingCore()
	if core == nil || !teleportWarns(p) || core.InstanceAboard(p) == nil {
		return
	}
	if recheck == nil {
		recheck = func() bool { return true }
	}
	goNow := func() {
		if recheck() {
			proceed()
		} else if refused != nil {
			refused()
		}
	}
	wrap(func() {
		// Asked again at the answer: the player may have
		// left the boat meanwhile.
		if core.InstanceAboard(p) == nil {
			proceed()
			return
		}
		s.askTeleportWarning(p, []any{
			teleportWarningYes, plugins.PromptCallback(func(*game.Player, int, string) { goNow() }),
			teleportWarningYesNever, plugins.PromptCallback(func(*game.Player, int, string) {
				s.emitEvent("settings:set", map[string]any{"player": p, "settingId": teleportWarningSetting, "value": 1})
				goNow()
			}),
			teleportWarningNo, plugins.PromptCallback(func(*game.Player, int, string) {
				if refused != nil {
					refused()
				}
			}),
		})
	})
}

// confirmItemTeleport is the teleport:confirm handler.
func (s *shared) confirmItemTeleport(payload any) {
	request, ok := payload.(*game.TeleportConfirmRequest)
	if !ok || request == nil || request.Player == nil || request.Proceed == nil {
		return
	}
	proceed := request.Proceed
	s.confirmTeleport(request.Player, proceed, request.Recheck, request.Refused, func(wrapped func()) {
		request.Proceed = wrapped
	})
}

// confirmSpellTeleport is the spell:teleport-confirm
// handler.
func (s *shared) confirmSpellTeleport(payload any) {
	request, ok := payload.(*game.SpellTeleportConfirmRequest)
	if !ok || request == nil || request.Player == nil || request.Proceed == nil {
		return
	}
	proceed := request.Proceed
	s.confirmTeleport(request.Player, func() { proceed() }, nil, nil, func(wrapped func()) {
		request.Proceed = func() *game.Task {
			wrapped()
			return nil
		}
	})
}

// registerWarnings wires the warnings
// (DropWarning.Sailing.js + TeleportWarning.Sailing.js
// register).
func (s *shared) registerWarnings() {
	s.api.OnCustomEvent(game.DropWarningEventName, s.dropWarning)
	s.api.OnCustomEvent(game.SpellTeleportConfirmEventName, s.confirmSpellTeleport)
	s.api.OnCustomEvent(game.TeleportConfirmEventName, s.confirmItemTeleport)
}
