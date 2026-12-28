package farming

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Events is the Go port of the cross-content request shapes
// Farming answers and emits (Core.Farming.js register +
// Services.Farming.js + the Patches/Services event payloads).
// TS answers these through the plugin event bus with ad-hoc
// object payloads; Go needs named types, so each request is a
// small struct with a Handled/answer field the asker reads
// back. Where TS has no Go answerer at all (quests, diaries,
// the Bank PIN, the settings system) the request stays
// unanswered and the gate fails closed — see the plan §3.

// questStateRequest asks the quest runtime whether a
// quest is started or complete (Services
// questStateRequest). An unported quest is never answered:
// gates fail closed. The shared shape
// (internal/game/quests.go).
type questStateRequest = game.QuestStateRequest

// diaryCompleteRequest asks a diary system whether a diary
// tier is complete (Services diaryCompleteRequest). No Go
// diary system exists, so it is never answered: gates fail
// closed.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// canUsePatchRequest asks whether a player may use a patch
// (Patches canUsePatch): the Lletya fruit patch needs
// Mournings End Part I, the Harmony herb patch needs the
// elite Morytania diary, the Troll herb patch needs My Arm's
// Big Adventure. Answered only by quest/diary systems; with
// none registered, all three fail closed.
type canUsePatchRequest struct {
	Player *game.Player
	Patch  *Patch
	Allow  bool
}

// plantRulesRequest is the "farming:plant-rules" hook: other
// content may keep the seed (a league relic — no Go
// consumer, so the defaults stand) (Patches plant).
type plantRulesRequest struct {
	Player   *game.Player
	Crop     string
	SeedID   int
	Patch    *Patch
	KeepSeed bool
	// Answers, filled by an event listener (TS rules):
	// grow the crop at once, keep it from disease/death,
	// or say a message after the planting's own.
	Grown       bool
	DiseaseFree bool
	Undying     bool
	Message     string
}

// pickRequest is the "farming:pick" hook: other content may
// change the produce, the amount, the XP, or take some of it
// itself (`Stored`, a league fragment's banked harvests)
// (Patches harvest).
type pickRequest struct {
	Player     *game.Player
	Crop       string
	Patch      *Patch
	ItemID     int
	Amount     int
	Experience int
	Stored     int
}

// harvestsPerActionRequest is the "farming:harvests-per-action"
// hook: other content may change how many harvest actions one
// click performs (Patches harvestStep).
type harvestsPerActionRequest struct {
	Player   *game.Player
	Patch    *Patch
	Crop     string
	Harvests int
}

// levelRulesRequest is the "farming:level-rules" hook: other
// content may waive a level requirement (a league relic — no
// Go consumer, so the refusal stands) (Patches hasLevel).
type levelRulesRequest struct {
	Player   *game.Player
	Kind     string
	Required int
	Waived   bool
}

// SpiritTreePatch is one grown, checked spirit tree patch
// (SpiritTrees grownSpiritTrees answer).
type SpiritTreePatch struct {
	X, Y, Z int
}

// SpiritTreesGrownRequest asks for the player's grown,
// checked spirit tree patches (event "spirit-trees:grown").
type SpiritTreesGrownRequest struct {
	Player  *game.Player
	Patches []SpiritTreePatch
}

// AdvanceTimeRequest is the "agent:advance-time" payload:
// move one player's farming clock forward by Ms (Patches
// advanceTime). HandledBy records which content consumed
// it. Exported in Phase 70: the AgentMcp advance_time tool
// is the first production emitter (Hunter's birdhouse
// consumer reads the same fields by reflection).
type AdvanceTimeRequest struct {
	Player    *game.Player
	Ms        int64
	HandledBy []string
}

// worldInputRequest is the "player:world-input" event: any
// world input cancels WORK (Patches cancelWork).
type worldInputRequest struct {
	Player *game.Player
}

// npcAction adapts onNpcInteraction to the
// NpcInteractionHandler shape (returns whether the click was
// claimed).
func (s *shared) npcAction(event *plugins.NpcInteractionEvent) bool {
	s.onNpcInteraction(event)
	return event != nil && event.Handled
}

// onSpiritTreesGrown answers "spirit-trees:grown" with the
// player's grown, checked spirit tree patches.
func (s *shared) onSpiritTreesGrown(payload any) {
	s.grownSpiritTrees(payload)
}

// onButtonClick routes interface button clicks on Farming
// interfaces (Tools / SeedBox / Vault / Guild / Tithe
// handlers by interface id).
func (s *shared) onButtonClick(event *plugins.ButtonClickEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	// The Geomancy spell button is a spellbook button, not a
	// Farming-interface button: try it first.
	if s.spellsButton(event) {
		return
	}
	// ButtonClickEvent carries only the button id; the
	// interface is the player's open interface. Farming
	// buttons live on the farming interfaces.
	iface := event.Player.GetInterfaceId()
	switch iface {
	case ifaceFarmingView, ifaceFarmingTools, ifaceFarmingToolsSide:
		s.toolsButton(event)
	case ifaceSeedBox:
		s.seedBoxButton(event)
	case ifaceSeedVault, ifaceSeedVaultDeposit:
		s.vaultButton(event)
	case ifaceTitheShop:
		s.titheButton(event)
	case ifaceGuildContracts:
		s.guildButton(event)
	}
}

// onInterfaceActionClick routes widget action clicks on
// Farming interfaces (Vault deposit, SeedBox take, Guild
// contracts, Tithe shop).
func (s *shared) onInterfaceActionClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	switch event.GroupID {
	case ifaceFarmingView:
		s.geomancyTab(event)
	case ifaceFarmingTools, ifaceFarmingToolsSide:
		s.toolsWidgetAction(event)
	case ifaceSeedVault, ifaceSeedVaultDeposit, ifaceBankSideLocks:
		s.vaultWidgetAction(event)
	case ifaceSeedBox:
		s.seedBoxWidgetAction(event)
	case ifaceGuildContracts:
		s.guildWidgetAction(event)
	case ifaceTitheShop:
		s.titheWidgetAction(event)
	}
}

// onWidgetAction routes player:widget-action events on
// Farming interfaces (the seed box and seed vault use drags
// to reorder): the payload is a *plugins.WidgetActionEvent
// whose Packet is a protocol.WidgetDrag. Interface action
// clicks arrive separately via api.OnInterfaceActionClick,
// not through this event.
func (s *shared) onWidgetAction(payload any) {
	event, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || event == nil || event.Player == nil || !s.tablesOK() {
		return
	}
	var drag protocol.WidgetDrag
	switch packet := event.Packet.(type) {
	case protocol.WidgetDrag:
		drag = packet
	case *protocol.WidgetDrag:
		if packet == nil {
			return
		}
		drag = *packet
	default:
		return
	}
	if s.seedBoxDrag(event.Player, drag) || s.vaultDrag(event.Player, drag) {
		event.Handled = true
	}
}

// onInterfaceClosed cleans up Farming interface state when
// the player closes an interface.
func (s *shared) onInterfaceClosed(payload any) {
	event, ok := payload.(*interfaceClosedRequest)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.toolsInterfaceClosed(event.Player)
	s.vaultInterfaceClosed(event.Player)
	s.seedBoxInterfaceClosed(event.Player)
}

// onInterfaceChanged refreshes Farming interfaces when the
// open interface changes.
func (s *shared) onInterfaceChanged(payload any) {
	event, ok := payload.(*interfaceChangedRequest)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.hesporiWarningInterfaceChanged(payload)
	s.syncNearby(event.Player)
}

// interfaceClosedRequest is the "interface:closed" payload
// ({player, interfaceId} in TS, Player.ts:1143).
type interfaceClosedRequest struct {
	Player      *game.Player
	InterfaceID int
}

// interfaceChangedRequest is the "interface:changed" payload
// ({player, previousId, interfaceId} in TS, Player.ts:1147).
type interfaceChangedRequest struct {
	Player      *game.Player
	PreviousID  int
	InterfaceID int
}

// iface ids for the Farming interfaces (cache-probed; see the
// plan §1.7). The farming tools interface (125) and its side
// panel (126) are the toolbelt; the seed box (128), seed
// vault (631) and its deposit (630), the Tithe shop
// (omnishop 819) and the guild contracts panel live on the
// farming view (179).
const (
	ifaceFarmingView      = 179
	ifaceFarmingTools     = 125
	ifaceFarmingToolsSide = 126
	ifaceSeedBox          = 128
	ifaceSeedVault        = 631
	ifaceSeedVaultDeposit = 630
	ifaceTitheShop        = 819
	ifaceGuildContracts   = 241
)
