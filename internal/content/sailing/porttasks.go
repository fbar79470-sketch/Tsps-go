// Port tasks (PortTasks.Sailing.js): courier and bounty
// tasks from notice boards, delivered at ledger tables,
// with port masters, reward bags and the Captain's log.
// The units live in porttask_*.go, one per upstream
// porttasks/* file.
package sailing

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// portTaskState is slice D's port-task state: open boards
// and logs, cargo watches, and the task indexes.
type portTaskState struct {
	openBoards       map[*game.Player]string
	logOpen          map[*game.Player]bool
	logSelections    map[*game.Player]*portLogSelection
	watches          map[*game.Player]*portCargoWatch
	taskByID         map[int]*PortTaskRow
	taskByRow        map[int]*PortTaskRow
	crates           map[int]bool
	boardLocs        map[int]bool
	bountyColumns    map[string]int
	bountyPartsCache map[int]map[int]bool
	indexedTables    *Tables
}

// Cross-slice custom-event payloads. Emitters pass these
// by pointer; answerers mutate the answer fields.

// portTasksSlotsChangedEvent is "port-tasks:slots-changed"
// (Common.PortTasks.js:89).
type portTasksSlotsChangedEvent struct {
	Player *game.Player
}

// portTasksCargoCarriedEvent is "port-tasks:cargo-carried"
// (Common.PortTasks.js:167).
type portTasksCargoCarriedEvent struct {
	Player *game.Player
	Crate  int
	Slot   int
}

// portTasksCargoReleasedEvent is
// "port-tasks:cargo-released" (Common.PortTasks.js:182).
type portTasksCargoReleasedEvent struct {
	Player *game.Player
}

// portTasksBountyAcceptedEvent is
// "port-tasks:bounty-accepted" (Board.PortTasks.js:123).
type portTasksBountyAcceptedEvent struct {
	Player *game.Player
	Index  int
	Task   *PortTaskRow
}

// portTasksCancelledEvent is "port-tasks:cancelled"
// (PortMaster.PortTasks.js:52).
type portTasksCancelledEvent struct {
	Player *game.Player
	Index  int
	Task   *PortTaskRow
}

// portTasksCargoTakenEvent is "port-tasks:cargo-taken"
// (Ledger.PortTasks.js:137): the crew slice sets Helped
// when crewmates carry the crates still to collect.
type portTasksCargoTakenEvent struct {
	Player *game.Player
	Index  int
	Task   *PortTaskRow
	Dock   *PortRow
	Left   int
	Helped int
}

// portTasksCrewDeliveredEvent is
// "port-tasks:crew-delivered" (Ledger.PortTasks.js:
// 277-280): the crew slice lowers Taken to the crates it
// actually took out of the hold.
type portTasksCrewDeliveredEvent struct {
	Player   *game.Player
	Index    int
	Crate    int
	Amount   int
	BoatSlot *int
	Taken    int
}

// hasPortTaskSlotRequest is "sailing:has-port-task-slot"
// (PortTasks.Sailing.js:15-19).
type hasPortTaskSlotRequest struct {
	Player    *game.Player
	Available bool
}

// canUseHandsEvent is "sailing:can-use-hands"
// (Cargo.PortTasks.js:99-103): answerers set Allow false.
type canUseHandsEvent struct {
	Player *game.Player
	Allow  bool
}

// canDestroyBoatEvent is "sailing:can-destroy-boat"
// (Cargo.PortTasks.js:124-133): answerers set Allow false.
type canDestroyBoatEvent struct {
	Player *game.Player
	Owned  *game.OwnedBoat
	Allow  bool
}

// seaHarvestDrop is one drop of a sea-combat harvest
// (seacombat/Loot.SeaCombat.js:182).
type seaHarvestDrop struct {
	ItemID int
	Amount int
}

// seaHarvestClaim is a harvest part counted only if it
// survives the loot's rules (Loot.SeaCombat.js:183-188).
type seaHarvestClaim struct {
	ItemID int
	Commit func()
}

// seaHarvestEvent is "sea-combat:harvest"
// (Loot.SeaCombat.js:181-182): the sea-combat slice emits
// it with the rolled drops; listeners strip bounty parts
// from Drops and add theirs to Extra (with Claims).
type seaHarvestEvent struct {
	Player       *game.Player
	NPC          *game.NPC
	CreatureNPC  int
	CreatureName string
	Drops        *[]seaHarvestDrop
	Extra        *[]seaHarvestDrop
	Claims       *[]seaHarvestClaim
}

// seaRewardContextEvent is "sea-combat:reward-context"
// (Loot.SeaCombat.js:92-97): the sea-combat slice answers
// with the harvested creature and the player's damage
// share.
type seaRewardContextEvent struct {
	Player       *game.Player
	NPC          *game.NPC
	CreatureNPC  int
	CreatureName string
	DamageShare  float64
	Found        bool
}

// npcDropsChanceEvent is "npc-drops:chance"
// (Bounty.PortTasks.js:50-55): answerers append chance
// rules for the kill's rolls. The payload type is the
// roller's (npcdrops.KillChanceEvent).
type npcDropsChanceEvent = npcdrops.KillChanceEvent

// npcDropsContextEvent is "npc-drops:context"
// (Bounty.PortTasks.js:57-61): answerers fill the kill
// context (BountyTask for quantity alternatives).
type npcDropsContextEvent = npcdrops.KillContextEvent

// holdWarningPrompt is "port-tasks:hold-warning"
// (HoldWarning.PortTasks.js:47-50): a quest may reword the
// title and narrow the options.
type holdWarningPrompt struct {
	Player  *game.Player
	Boat    *game.OwnedBoat
	DockID  string
	Title   string
	Options []string
}

// registerPortTasks wires the port-task units in the entry
// plugin's order (PortTasks.Sailing.js:22-31).
func (s *shared) registerPortTasks() {
	state := s.portTaskState
	state.openBoards = map[*game.Player]string{}
	state.logOpen = map[*game.Player]bool{}
	state.logSelections = map[*game.Player]*portLogSelection{}
	state.watches = map[*game.Player]*portCargoWatch{}

	s.api.PersistAttribute(attrPortSlots)
	s.api.OnCustomEvent("sailing:has-port-task-slot", s.portAnswerOpenSlot)
	s.api.OnPlayerLogin(s.portSendState)
	s.attachPortCargo()
	s.attachPortBoard()
	s.attachPortLedger()
	s.attachPortMaster()
	s.attachPortLog()
	s.attachPortBags()
	s.attachPortBounty()
}

// portSendState sends the task state on login
// (PortTasks.Sailing.js:8-13).
func (s *shared) portSendState(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.portSendSlots(event.Player)
	if completed, ok := s.portCompletedOf(event.Player); ok {
		sendVarp(event.Player, varpPortTasksCompleted, completed.Total)
	}
}

// portAnswerOpenSlot answers "sailing:has-port-task-slot"
// (PortTasks.Sailing.js:15-19).
func (s *shared) portAnswerOpenSlot(payload any) {
	switch request := payload.(type) {
	case *hasPortTaskSlotRequest:
		if request == nil || request.Player == nil {
			return
		}
		request.Available = s.portHasOpenSlot(request.Player)
	case map[string]any:
		player, _ := request["player"].(*game.Player)
		if player != nil {
			request["available"] = s.portHasOpenSlot(player)
		}
	}
}

// portHasOpenSlot reports whether an unlocked task slot is
// free.
func (s *shared) portHasOpenSlot(p *game.Player) bool {
	slots := s.portSlots(p)
	for i := 0; i < portSlotLimit(p) && i < len(slots); i++ {
		if slots[i] == nil {
			return true
		}
	}
	return false
}
