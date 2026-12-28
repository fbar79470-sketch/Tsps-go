package construction

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Menu helpers: the Go port of Menu.Construction.js (81 lines).
// The cache's generic option menu (interface "menu", script 217:
// title, "a|b|c", show numbers). A pick is a resume_pausebutton
// on menu:lj_layer1 with the option's index as sub.

// menuScript populates the generic option menu
// (Menu.Construction.js MENU_SCRIPT = 217).
const menuScript = 217

// restoreChatInputScript restores chat typing after a window
// that stopped it closes (Menu.Construction.js
// RESTORE_CHAT_INPUT_SCRIPT = 2158, chatdefault_restoreinput).
const restoreChatInputScript = 2158

// pendingMenu is one open generic menu: the option count and
// the pick callback (Menu.Construction.js pendingMenus).
type pendingMenu struct {
	count  int
	choose func(index int)
}

var pendingMenus = map[*game.Player]*pendingMenu{}

// msgBox is a refusal the live game shows in a message box
// rather than the chat (Menu.Construction.js messageBox).
type msgBox struct{ text string }

// messageBox builds a message-box refusal
// (Menu.Construction.js messageBox).
func messageBox(text string) any { return msgBox{text: text} }

// refuse sends a refusal from a check: a plain string goes to
// the chat, a messageBox opens the box
// (Menu.Construction.js refuse).
func refuse(p *game.Player, problem any) {
	if p == nil || problem == nil {
		return
	}
	switch problem := problem.(type) {
	case string:
		if problem != "" {
			p.SendMessage(problem)
		}
	case msgBox:
		sayStatement(p, problem.text)
	case *msgBox:
		if problem != nil {
			sayStatement(p, problem.text)
		}
	}
}

// sayStatement shows one statement line in a message box
// (Menu.Construction.js refuse/warn: a StatementDialogue(0,
// text) chain).
func sayStatement(p *game.Player, text string) {
	if p == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewStatementDialogue(0, text))
	builder.Add(game.NewEndDialogue(1))
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// warn shows a message box whose "Click here to continue"
// carries on with then (Menu.Construction.js warn).
func warn(p *game.Player, text string, then func()) {
	if p == nil {
		return
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewStatementDialogue(0, text))
	builder.Add(game.NewActionDialogue(1, game.DialogueActionFunc(then)))
	builder.Add(game.NewEndDialogue(2))
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// dialogueOptionActionFunc lives in gamesroom.go (shared by
// every unit in this package).

// askYesNo asks a Yes/No question in the chatbox; onYes runs on
// Yes (House.Construction.js askYesNo: an OptionDialogue(0,
// ...) titled with the question; option 1 is Yes).
func askYesNo(p *game.Player, question string, onYes func(*game.Player)) {
	if p == nil {
		return
	}
	dialogue := game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		sendInterfaceRemoval(p)
		if option == game.DialogueOptionFirst {
			onYes(p)
		}
	}), "Yes.", "No.")
	dialogue.SetTitle(question)
	builder := game.NewDialogueChainBuilder()
	builder.Add(dialogue)
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(builder)
	}
}

// openMenu shows labels under title; choose(index) runs when
// the player picks one (Menu.Construction.js openMenu).
func openMenu(p *game.Player, title string, labels []string, choose func(index int)) {
	if p == nil || len(labels) == 0 {
		return
	}
	iface := plugin.extraIDs().menuInterface
	if iface <= 0 {
		return
	}
	sendInterfaceRemoval(p)
	sendInterface(p, iface)
	sendClientScript(p, menuScript, game.ClientScriptInt(1), game.ClientScriptString(title), game.ClientScriptString(strings.Join(labels, "|")))
	sendInterfaceFlagsRange(p, (iface<<16)|3, 0, len(labels)-1, 1)
	pendingMenus[p] = &pendingMenu{count: len(labels), choose: choose}
}

// chooseOption answers a pick on the generic menu interface
// (Menu.Construction.js chooseOption).
func chooseOption(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	iface := plugin.extraIDs().menuInterface
	if iface <= 0 || event.GroupID != iface || event.ChildID != 3 {
		return
	}
	pending, ok := pendingMenus[event.Player]
	if !ok || pending == nil {
		return
	}
	event.Handled = true
	if event.Player.GetInterfaceId() != iface {
		delete(pendingMenus, event.Player)
		return
	}
	index := event.Slot
	if !event.HasSlot {
		index = event.Action
	}
	sendInterfaceRemoval(event.Player)
	if index >= 0 && index < pending.count {
		pending.choose(index)
	}
}

// restoreChatInput gives the chatbox its typing back after a
// window that stopped it closes (Menu.Construction.js
// restoreChatInput: client script 2158).
func restoreChatInput(p *game.Player) {
	if p == nil {
		return
	}
	sendClientScript(p, restoreChatInputScript)
}

// menuClosed handles "interface:closed": other content opens
// the same menu interface, so only ours restores input
// (Menu.Construction.js menuClosed).
func menuClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if ptr, ok := payload.(*game.InterfaceClosedEvent); ok && ptr != nil {
			event = *ptr
		} else {
			return
		}
	}
	if event.Player == nil {
		return
	}
	iface := plugin.extraIDs().menuInterface
	if event.InterfaceID == iface {
		if _, ok := pendingMenus[event.Player]; ok {
			delete(pendingMenus, event.Player)
			restoreChatInput(event.Player)
		}
	}
}

// closeMenu clears a pending menu on logout
// (Menu.Construction.js closeMenu).
func closeMenu(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(pendingMenus, event.Player)
}
