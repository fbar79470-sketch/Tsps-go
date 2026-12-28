package hunter

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Broavs.Hunter.js — broav pit trapping (While Guthix
// Sleeps): wild capture, train, release/pick-up. Citations
// are line numbers in Broavs.Hunter.js.

// Broav constants (Broavs.Hunter.js:7-12).
const (
	broavSetSound       = 2639
	broavBaitSound      = 2739
	broavBaitSoundDelay = 20
	broavDismantleSound = 2649
)

const broavRefusal = "You need some logs and a knife to set a pitfall trap."

// broavTrap is one player's broav pit (Broavs.Hunter.js
// build, :29-47).
type broavTrap struct {
	base    *game.GameObject
	object  *game.GameObject
	player  *game.Player
	state   string // "empty", "baited", "caught"
	due     int64
	capture int64
	npc     *game.NPC
}

// ensureBroavState allocates the broav state maps.
func (s *shared) ensureBroavState() {
	if s.broavState == nil {
		s.broavState = &broavState{}
	}
	if s.broavState.traps == nil {
		s.broavState.traps = map[*game.Player]*broavTrap{}
	}
	if s.broavState.released == nil {
		s.broavState.released = map[*game.NPC]*game.Player{}
	}
}

// registerBroavs wires the Broavs hooks
// (Hunter.plugin.js:69-71): the "Pit trap" Bait +
// Dismantle, the "Broav" Pick-up, and the Drop / Release
// item actions on both broav items. The fungus-on-pit use
// and the train-on-expert use ride the object-use /
// item-on-NPC dispatches (broavUse / broavTrain).
func (s *shared) registerBroavs(api *plugins.Api) {
	s.ensureBroavState()
	api.OnObjectInteractionNamed("Pit trap", map[string]plugins.ObjectInteractionHandler{
		"Bait":      s.broavBait,
		"Dismantle": s.broavDismantle,
	})
	api.OnNpcInteraction("Broav", map[string]plugins.NpcInteractionHandler{
		"Pick-up": s.broavPickup,
	})
	for _, name := range []string{"Broav", "Unconscious broav"} {
		api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
			"Drop":    s.broavRelease,
			"Release": s.broavRelease,
		}, nil)
	}
}

// broavOwns is Broavs.owns (Broavs.Hunter.js:14-19):
// a broav item carried, banked, or released in the world.
func (s *shared) broavOwns(p *game.Player) bool {
	broav, unconscious := s.hunterItemID("BROAV"), s.hunterItemID("UNCONSCIOUS_BROAV")
	if s.hasTool(p, broav) || s.hasTool(p, unconscious) {
		return true
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil && (bank.Contains(broav) || bank.Contains(unconscious)) {
			return true
		}
	}
	if s.broavState != nil {
		for _, owner := range s.broavState.released {
			if owner == p {
				return true
			}
		}
	}
	return false
}

// broavPermitted is Broavs.permitted
// (Broavs.Hunter.js:21-27).
func (s *shared) broavPermitted(p *game.Player) bool {
	if !requireLevel(p, 62, game.SkillHunter) {
		return false
	}
	if !s.questComplete(p, "while_guthix_sleeps") && s.questStage(p, "while_guthix_sleeps") == 0 {
		p.SendMessage("Start While Guthix Sleeps before catching a broav.")
		return false
	}
	if s.broavOwns(p) {
		p.SendMessage("You already have a broav.")
		return false
	}
	return true
}

// broavBase reports whether the object is a broav pit base
// (Broavs.Hunter.js base, :29-30).
func (s *shared) broavBase(object *game.GameObject) bool {
	if object == nil || !s.tablesOK() || s.tables.defs == nil {
		return false
	}
	def := s.tables.defs.GetObject(object.ID())
	return def != nil && len(def.Transforms) > 0 && def.Transforms[0] == s.hunterLocID("PIT_5")
}

// broavBuild is Broavs.build (Broavs.Hunter.js:32-49), the
// broav step of the pit-build dispatch.
func (s *shared) broavBuild(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if !s.broavBase(object) {
		return false
	}
	if !s.nearbyObject(p, object, 2) || !s.broavPermitted(p) {
		return true
	}
	s.ensureBroavState()
	for _, t := range s.broavState.traps {
		if t.base.Location() == object.Location() && t.base.PrivateArea() == object.PrivateArea() {
			return true
		}
	}
	logs := s.trapMaterials(&TrapRow{Logs: true}, p)
	if !s.hasTool(p, s.tables.KnifeIDs[0]) || !s.exchange(p, logs, nil, false) {
		p.SendMessage(broavRefusal)
		return true
	}
	s.begin(p, 1, animSmall, func() {
		for _, t := range s.broavState.traps {
			if t.base.Location() == object.Location() && t.base.PrivateArea() == object.PrivateArea() {
				return
			}
		}
		if _, ok := s.broavState.traps[p]; ok {
			return
		}
		if !s.broavPermitted(p) || !s.hasTool(p, s.tables.KnifeIDs[0]) || !s.exchange(p, logs, nil, true) {
			return
		}
		hunterSound(p, broavSetSound, 0)
		trap := &broavTrap{base: object, player: p, state: "empty", due: s.tick + 100}
		s.broavState.traps[p] = trap
		s.players[p] = true
		if s.deregisterObject != nil {
			s.deregisterObject(object, true)
		}
		s.broavTransform(trap, s.hunterLocID("PIT_TRAP"))
	}, nil)
	return true
}

// broavTransform swaps a broav trap's loc
// (Broavs.Hunter.js transform, :51-55).
func (s *shared) broavTransform(trap *broavTrap, id int) {
	if trap.object != nil {
		s.removeObject(trap.object)
	}
	trap.object = game.NewGameObject(id, trap.base.Location(), trap.base.Type(), trap.base.Face(), trap.base.PrivateArea())
	if s.addObject != nil {
		s.addObject(trap.object, true)
	}
}

// broavBait is Broavs.bait (Broavs.Hunter.js:57-73).
func (s *shared) broavBait(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	if object.ID() != s.hunterLocID("PIT_TRAP") {
		return false
	}
	s.ensureBroavState()
	trap := s.broavState.traps[p]
	if trap == nil || trap.object != object || trap.state != "empty" || !s.nearbyObject(p, object, 2) || !s.broavPermitted(p) {
		return true
	}
	started := s.begin(p, 1, animPickup, func() {
		if s.broavState.traps[p] != trap || !s.broavPermitted(p) ||
			!s.exchange(p, []itemAmount{{ID: s.hunterItemID("MORT_MYRE_FUNGUS"), Amount: 1}}, nil, true) {
			return
		}
		p.SendMessage("You bait the pit trap.")
		trap.state = "baited"
		trap.capture = s.tick + int64(roll(8, 20))
		trap.due = s.tick + 100
		s.broavTransform(trap, s.hunterLocID("BAITED_PIT_TRAP"))
		loc := trap.base.Location()
		if s.api != nil {
			trap.npc = s.api.SpawnNpc(s.hunterNPCID("WILD_BROAV"),
				game.Location{X: loc.X - 5, Y: loc.Y - 3, Z: loc.Z}, p)
		}
		if trap.npc != nil && trap.npc.MovementCoordinator() != nil {
			trap.npc.MovementCoordinator().SetRadius(3)
		}
	}, nil)
	if !started {
		return true
	}
	hunterSound(p, broavBaitSound, broavBaitSoundDelay)
	return true
}

// broavDismantle is Broavs.dismantle
// (Broavs.Hunter.js:75-93), the broav step of the dismantle
// dispatch and the "Pit trap" Dismantle action.
func (s *shared) broavDismantle(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	p := event.Player
	object := gameObjectOf(event.Object)
	if object == nil {
		return false
	}
	collapsed := s.hunterLocID("COLLAPSED_TRAP_10")
	if object.ID() != collapsed && object.ID() != s.hunterLocID("PIT_TRAP") {
		return false
	}
	s.ensureBroavState()
	trap := s.broavState.traps[p]
	if trap == nil || trap.object != object || !s.nearbyObject(p, object, 2) {
		return true
	}
	started := s.begin(p, 1, animSmall, func() {
		if s.broavState.traps[p] != trap {
			return
		}
		hunterSound(p, broavDismantleSound, 0)
		if trap.state == "caught" {
			if !requireLevel(p, 62, game.SkillHunter) || s.broavOwns(p) ||
				!s.exchange(p, nil, []itemAmount{{ID: s.hunterItemID("UNCONSCIOUS_BROAV"), Amount: 1}}, true) {
				return
			}
			// Wiki (Wild broav): 19.2 Hunter XP.
			s.xp(p, 19.2, "broav", s.hunterNPCID("WILD_BROAV"), nil)
			if dm := p.GetDialogueManager(); dm != nil {
				dm.StartDialogues(game.NewDialogueChainBuilder().Add(
					game.NewItemStatementDialogue(0, s.hunterItemID("UNCONSCIOUS_BROAV"), "You find an unconscious broav in the trap.")))
			}
		}
		s.cleanupBroavs(p)
	}, nil)
	if !started {
		return true
	}
	p.SendMessage("You dismantle the trap.")
	return true
}

// broavUse is Broavs.use (Broavs.Hunter.js:95-98), the
// fungus-on-pit step of the object-use dispatch.
func (s *shared) broavUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	if event.ItemID != s.hunterItemID("MORT_MYRE_FUNGUS") || event.ObjectID != s.hunterLocID("PIT_TRAP") {
		return false
	}
	s.broavBait(&plugins.ObjectInteractionEvent{Player: event.Player, Object: event.Object, ObjectID: event.ObjectID})
	return true
}

// broavTrain is Broavs.train (Broavs.Hunter.js:100-105),
// the item-on-NPC step of the item-on-NPC dispatch.
func (s *shared) broavTrain(event *plugins.PluginItemOnNpcEvent) bool {
	if event == nil || event.Player == nil || event.Target == nil {
		return false
	}
	if event.ItemID != s.hunterItemID("UNCONSCIOUS_BROAV") || event.DefinitionName != "Hunting expert" {
		return false
	}
	p := event.Player
	if s.nearbyNPC(p, event.Target, 2) && s.exchange(p, []itemAmount{{ID: event.ItemID, Amount: 1}},
		[]itemAmount{{ID: s.hunterItemID("BROAV"), Amount: 1}}, true) {
		p.SendMessage("The hunting expert trains your broav to track scents.")
	}
	return true
}

// broavRelease is Broavs.release (Broavs.Hunter.js:107-119),
// the Drop / Release item action on both broav items.
func (s *shared) broavRelease(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	broav, unconscious := s.hunterItemID("BROAV"), s.hunterItemID("UNCONSCIOUS_BROAV")
	if event.ItemID != broav && event.ItemID != unconscious {
		return false
	}
	if !p.Inventory().Contains(event.ItemID) {
		return true
	}
	loc := p.Location()
	npcID := s.hunterNPCID("WILD_BROAV")
	if event.ItemID == broav {
		npcID = s.hunterNPCID("BROAV")
	}
	var npc *game.NPC
	if s.api != nil {
		npc = s.api.SpawnNpc(npcID, loc, p)
	}
	if npc == nil {
		return true
	}
	if event.ItemID == broav {
		npc.SetOwnerOnly(true)
	}
	s.exchange(p, []itemAmount{{ID: event.ItemID, Amount: 1}}, nil, true)
	s.ensureBroavState()
	s.broavState.released[npc] = p
	s.players[p] = true
	return true
}

// broavPickup is Broavs.pickup (Broavs.Hunter.js:121-128).
func (s *shared) broavPickup(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	p, npc := event.Player, event.NPC
	if npc.ContentID() != s.hunterNPCID("BROAV") {
		return false
	}
	s.ensureBroavState()
	if s.broavState.released[npc] == p && s.nearbyNPC(p, npc, 2) &&
		s.exchange(p, nil, []itemAmount{{ID: s.hunterItemID("BROAV"), Amount: 1}}, true) {
		delete(s.broavState.released, npc)
		if s.removeNPC != nil {
			s.removeNPC(npc)
		}
	}
	return true
}

// cleanupBroavs is Broavs.cleanup (Broavs.Hunter.js:130-143).
func (s *shared) cleanupBroavs(p *game.Player) {
	if s.broavState == nil {
		return
	}
	if trap := s.broavState.traps[p]; trap != nil {
		delete(s.broavState.traps, p)
		if trap.object != nil {
			s.removeObject(trap.object)
		}
		if trap.base != nil && s.addObject != nil {
			s.addObject(trap.base, true)
		}
		s.broavRemoveNPC(trap.npc)
	}
	for npc, owner := range s.broavState.released {
		if owner != p {
			continue
		}
		delete(s.broavState.released, npc)
		s.broavRemoveNPC(npc)
		if npc.ContentID() == s.hunterNPCID("BROAV") &&
			!s.exchange(p, nil, []itemAmount{{ID: s.hunterItemID("BROAV"), Amount: 1}}, true) {
			s.drop(p, []itemAmount{{ID: s.hunterItemID("BROAV"), Amount: 1}}, p.Location(), p.PrivateArea())
		}
	}
}

// broavRemoveNPC removes a broav NPC through the spawn seam.
func (s *shared) broavRemoveNPC(npc *game.NPC) {
	if npc == nil {
		return
	}
	if s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

// processBroavs is Broavs.process (Broavs.Hunter.js:145-155).
func (s *shared) processBroavs() {
	if s.broavState == nil {
		return
	}
	for p, trap := range s.broavState.traps {
		if !active(p) || !s.nearbyObject(p, trap.base, 32) || s.tick >= trap.due {
			s.cleanupBroavs(p)
			continue
		}
		if trap.state != "baited" {
			continue
		}
		if s.tick >= trap.capture-3 && trap.npc != nil {
			// The broav walks to the trap base one tile
			// per tick (the drift-net step-towards
			// precedent): RequestWalk is player-only.
			trap.npc.SetLocation(driftStepTowards(trap.npc.Location(), trap.base.Location()))
		}
		if s.tick >= trap.capture && level(p, game.SkillHunter) >= 62 {
			trap.state = "caught"
			s.broavTransform(trap, s.hunterLocID("COLLAPSED_TRAP_10"))
			s.broavRemoveNPC(trap.npc)
			trap.npc = nil
		}
	}
}
