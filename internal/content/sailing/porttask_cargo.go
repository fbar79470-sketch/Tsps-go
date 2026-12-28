// Hand cargo (porttasks/Cargo.PortTasks.js): the crate in
// the player's hands — the out-of-port grace watch,
// teleport confiscation, and the equip/bank/destroy gates
// that keep it in their hands.
package sailing

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	portCargoGraceTicks   = 22 // GRACE_TICKS (Cargo.PortTasks.js:6)
	portCargoLeaving      = "You're leaving port with some cargo. If you do not return it, it will be confiscated by the shipwright wizard's autonomous tracking unit."
	portCargoConfiscated  = "Your cargo has been confiscated by the S.W.A.T. team."
	portCargoHandsFull    = "You can't do that while you're holding cargo in your hands."
	portCargoCannotRemove = "You can't remove the cargo. You'll need to find a safe place to put it down first."
)

// portCargoWatch is one player's out-of-port grace watch:
// outside counts ticks spent outside port (-1 in port).
type portCargoWatch struct {
	crate   int
	outside int
	task    *game.Task
}

// attachPortCargo wires the hand-cargo unit
// (Cargo.PortTasks.js:135-150).
func (s *shared) attachPortCargo() {
	s.api.PersistAttribute(attrPortCarriedSlot, -1)
	s.api.OnCustomEvent("port-tasks:cargo-carried", s.portCargoCarried)
	s.api.OnCustomEvent("port-tasks:cargo-released", s.portCargoReleased)
	s.api.OnCustomEvent(game.TeleportLandedEventName, s.portCargoLanded)
	s.api.OnCustomEvent("sailing:can-use-hands", s.portCanUseHands)
	s.api.OnCustomEvent("sailing:can-destroy-boat", s.portCanDestroyBoat)
	s.api.OnCanEquip(s.portCanEquip)
	s.api.OnCanUnequip(s.portCanUnequip)
	s.api.OnCanBankItem(s.portCanBankCargo)
	s.api.OnPlayerLogin(s.portCargoLogin)
	s.api.OnPlayerLogout(s.portCargoLogout)
	s.api.OnPlayerDeath(s.portCargoDied)
}

// portCarriedSlotOf resolves which task slot owns the
// carried crate (Cargo.PortTasks.js:14-21): the saved slot
// when it owns the crate, else the unique owner, else -1.
func (s *shared) portCarriedSlotOf(p *game.Player, crate int) int {
	slots := s.portSlots(p)
	owns := func(slot *portTaskSlot) bool {
		if slot == nil {
			return false
		}
		task := s.portTaskByID(slot.ID)
		return task != nil && task.Crate == crate && slot.Taken > slot.Delivered
	}
	saved := portAttrIntOr(p, attrPortCarriedSlot, -1)
	if saved >= 0 && saved < len(slots) && owns(slots[saved]) {
		return saved
	}
	match := -1
	for i, slot := range slots {
		if owns(slot) {
			if match >= 0 {
				return -1
			}
			match = i
		}
	}
	return match
}

// portCargoForget stops the player's watch
// (Cargo.PortTasks.js:23-28).
func (s *shared) portCargoForget(p *game.Player) {
	if watch := s.portTaskState.watches[p]; watch != nil {
		if watch.task != nil {
			watch.task.Stop()
		}
		delete(s.portTaskState.watches, p)
	}
}

// portConfiscate returns the hand crate to collection
// (Cargo.PortTasks.js:31-41).
func (s *shared) portConfiscate(p *game.Player) {
	crate, ok := s.portHeldCrate(p)
	if !ok {
		return
	}
	if index := s.portCarriedSlotOf(p, crate); index >= 0 {
		slots := s.portSlots(p)
		slots[index].Taken = max(slots[index].Delivered, slots[index].Taken-1)
		s.portSetSlots(p, slots)
	}
	s.portPutDownCrate(p)
	p.SendMessage(portCargoConfiscated)
}

// portInPort reports whether the player is in port: aboard
// their boat, or on the surface within a dock's envelope
// (Cargo.PortTasks.js:43-49).
func (s *shared) portInPort(p *game.Player) bool {
	if core := s.sailingCore(); core != nil && core.InstanceAboard(p) != nil {
		return true
	}
	here := p.Location()
	return here.Z == 0 && s.portDockAt(here.X, here.Y) != nil
}

// portCargoStart starts the grace watch for a carried
// crate (Cargo.PortTasks.js:51-76).
func (s *shared) portCargoStart(p *game.Player, crate int) {
	s.portCargoForget(p)
	if crate <= 0 {
		return
	}
	watch := &portCargoWatch{crate: crate, outside: -1}
	watch.task = game.NewTask(1, func(cycle int64) bool {
		if s.portTaskState.watches[p] != watch {
			return true
		}
		if held, ok := s.portHeldCrate(p); !ok || held != crate {
			return true
		}
		if s.portInPort(p) {
			watch.outside = -1
		} else if watch.outside < 0 {
			watch.outside = 0
			p.SendMessage(portCargoLeaving)
		} else {
			watch.outside++
			if watch.outside >= portCargoGraceTicks {
				s.portConfiscate(p)
			}
		}
		return false
	})
	s.portTaskState.watches[p] = watch
	if tm := s.taskManager(); tm != nil {
		tm.Schedule(watch.task)
	}
}

// portCargoCarried starts the watch on carry
// (Cargo.PortTasks.js:51-76 via cargo-carried).
func (s *shared) portCargoCarried(payload any) {
	event, ok := payload.(*portTasksCargoCarriedEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.portCargoStart(event.Player, event.Crate)
}

// portCargoReleased stops the watch on release
// (Cargo.PortTasks.js:23-28 via cargo-released).
func (s *shared) portCargoReleased(payload any) {
	if p := portEventPlayer(payload); p != nil {
		s.portCargoForget(p)
	}
}

// portCargoLogin restores the carried crate's bookkeeping
// and watch (Cargo.PortTasks.js:78-85).
func (s *shared) portCargoLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	crate, held := s.portHeldCrate(p)
	slot := -1
	if held {
		slot = s.portCarriedSlotOf(p, crate)
	}
	p.SetAttribute(attrPortCarriedSlot, slot)
	sendVarbit(p, varbitPortCarryingCargo, map[bool]int{true: 1, false: 0}[held])
	sendVarbit(p, varbitPortLastCargoTaken, slot+1)
	s.portCargoStart(p, crate)
}

// portCargoLogout stops the watch (Cargo.PortTasks.js:
// 149).
func (s *shared) portCargoLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		s.portCargoForget(event.Player)
	}
}

// portCargoLanded confiscates on teleport landing
// (Cargo.PortTasks.js:87-89).
func (s *shared) portCargoLanded(payload any) {
	switch event := payload.(type) {
	case game.TeleportLandedPayload:
		s.portConfiscate(event.Player)
	case *game.TeleportLandedPayload:
		if event != nil {
			s.portConfiscate(event.Player)
		}
	}
}

// portCargoDied clears carrying bookkeeping when death
// took the crate (Cargo.PortTasks.js:92-97).
func (s *shared) portCargoDied(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if _, held := s.portHeldCrate(p); held {
		return
	}
	if s.portTaskState.watches[p] == nil && portAttrIntOr(p, attrPortCarriedSlot, -1) < 0 {
		return
	}
	s.portClearCarrying(p)
}

// portCanUseHands refuses hand use while carrying
// (Cargo.PortTasks.js:99-103).
func (s *shared) portCanUseHands(payload any) {
	var p *game.Player
	deny := func() {}
	switch event := payload.(type) {
	case *canUseHandsEvent:
		if event == nil {
			return
		}
		p = event.Player
		deny = func() { event.Allow = false }
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		deny = func() { event["allow"] = false }
	}
	if p == nil {
		return
	}
	if _, held := s.portHeldCrate(p); held {
		deny()
		p.SendMessage(portCargoHandsFull)
	}
}

// portCanEquip refuses weapon/shield equips while carrying
// (Cargo.PortTasks.js:105-108).
func (s *shared) portCanEquip(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.Slot != game.WeaponSlot && event.Slot != game.ShieldSlot {
		return
	}
	if _, held := s.portHeldCrate(event.Player); held {
		event.Allow = plugins.BoolPtr(false)
		event.Player.SendMessage(portCargoHandsFull)
	}
}

// portCanUnequip refuses removing the carried crate
// (Cargo.PortTasks.js:110-115).
func (s *shared) portCanUnequip(event *plugins.CanUnequipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !s.portIsCrate(event.Item.ID()) {
		return
	}
	if _, held := s.portHeldCrate(event.Player); held {
		event.Allow = plugins.BoolPtr(false)
		event.Player.SendMessage(portCargoCannotRemove)
	}
}

// portCanBankCargo refuses banking a crate
// (Cargo.PortTasks.js:117-122).
func (s *shared) portCanBankCargo(event *plugins.CanBankItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !s.portIsCrate(event.Item.ID()) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	if !event.Quiet {
		event.Player.SendMessage(portCargoCannotRemove)
	}
}

// portCanDestroyBoat refuses destroying a boat holding a
// required task's crate (Cargo.PortTasks.js:124-133).
func (s *shared) portCanDestroyBoat(payload any) {
	var p *game.Player
	var owned *game.OwnedBoat
	deny := func() {}
	switch event := payload.(type) {
	case *canDestroyBoatEvent:
		if event == nil {
			return
		}
		p, owned = event.Player, event.Owned
		deny = func() { event.Allow = false }
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		owned, _ = event["owned"].(*game.OwnedBoat)
		deny = func() { event["allow"] = false }
	}
	if p == nil || owned == nil {
		return
	}
	for _, slot := range s.portSlots(p) {
		if slot == nil {
			continue
		}
		task := s.portTaskByID(slot.ID)
		if task == nil || portTaskCancellable(task) || slot.Taken <= slot.Delivered {
			continue
		}
		if countIn(owned, task.Crate) > 0 {
			deny()
			p.SendMessage("Return your required port task cargo before destroying this boat.")
			return
		}
	}
}
