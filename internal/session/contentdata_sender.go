package session

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
)

// Content-data and misc PacketSender sends (Phase 88 batch
// 2/3): sendContentData, sendTab, sendPlayerOption,
// clearItemOnInterface, and the enter-amount/input prompts.

// SendContentData sends datasets to the client
// (PacketSender.sendContentData, PacketSender.ts:1665-1668).
func (s *Session) SendContentData(source string, datasets []protocol.ContentDataset) {
	s.SendPacket(protocol.EncodeContentData(source, datasets))
}

// GetWorldMapPosition returns the last packed world-map
// marker sent, or -1 before any
// (PacketSender.getWorldMapPosition).
func (s *Session) GetWorldMapPosition() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.worldMapSent {
		return -1
	}
	return s.worldMapPacked
}

// tabSwitchScript is toplevel_sidebutton_switch
// (PacketSender.ts TAB_SWITCH_SCRIPT).
const tabSwitchScript = 915

// SendTab switches the sidebar to id
// (PacketSender.sendTab, PacketSender.ts:594-596).
func (s *Session) SendTab(id int) {
	s.SendClientScript(tabSwitchScript, game.ClientScriptInt(id))
}

// SendPlayerOption sets a player right-click option slot
// (PacketSender.sendPlayerOption, PacketSender.ts:653-658);
// slots outside 1..8 send nothing, as in TS.
func (s *Session) SendPlayerOption(slot int, option string, priority bool) {
	if slot < 1 || slot > 8 {
		return
	}
	s.SendPacket(protocol.EncodePlayerOption(slot, option, priority))
}

// ClearItemOnInterface clears a component's item
// (PacketSender.clearItemOnInterface).
func (s *Session) ClearItemOnInterface(uid int) {
	s.SendPacket(protocol.EncodeWidgetSetItem(uid, -1, 0))
}

// SendEnterAmountPrompt opens the numeric prompt
// (PacketSender.sendEnterAmountPrompt: script 108).
func (s *Session) SendEnterAmountPrompt(title string) {
	s.SendClientScript(108, game.ClientScriptString(title))
}

// SendEnterInputPrompt opens the free-text prompt
// (PacketSender.sendEnterInputPrompt: script 110, mode 0).
func (s *Session) SendEnterInputPrompt(title string) {
	s.SendClientScript(110, game.ClientScriptString(title), game.ClientScriptInt(0))
}
