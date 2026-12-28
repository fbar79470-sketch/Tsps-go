package hunter

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Runtime.Hunter.js, ported. The hook table lives in
// Hunter.plugin.js:27-127; the dispatch wiring below follows it
// and Runtime's exports. Behaviour lives in the slice files;
// the dispatch methods here only fan out.

// birdhouseSyncTicks is Runtime.Hunter.js
// BIRDHOUSE_SYNC_TICKS: bird house status only changes when a
// full house finishes, so a slow sweep is enough.
const birdhouseSyncTicks = 50

// registerRuntime wires the runtime dispatch hooks
// (Hunter.plugin.js:27-127). Object clicks are wired
// per-name by the slice registrars (OnObjectInteractionNamed),
// exactly as the entry does — there is no generic
// onObjectInteraction handler in TS.
func (s *shared) registerRuntime(api *plugins.Api) {
	api.OnServerStartup(s.onServerStartup)
	api.OnServerShutdown(s.onServerShutdown)
	api.OnPlayerLogin(s.onPlayerLogin)
	api.OnPlayerLogout(s.onPlayerLogout)
	api.OnPlayerDisconnect(s.onPlayerDisconnect)
	api.OnPlayerDeath(s.onPlayerDeath)
	api.OnNpcRoute(s.npcRoute)
	api.OnItemOnObject(s.onItemOnObject, nil)
	api.OnItemOnItem(s.onItemOnItem, nil)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Catch":    s.catchNpc,
		"Tease":    s.pitfallTease,
		"Retrieve": s.catchingRetrieve,
	})
	api.OnItemOnNpc(s.onItemOnNpc, nil)
	api.OnCustomEvent(game.EquipmentEffectsEventName, s.onEquipmentEffects)
}

// onServerStartup starts the per-tick Hunter task
// (Runtime.Hunter.js start, :17-24).
func (s *shared) onServerStartup(event *plugins.ServerLifecycleEvent) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		s.hunterTick()
		return false
	})
	task.Name = "HunterTick"
	tm.Schedule(task)
	s.task = task
}

// onServerShutdown stops the task and cleans up
// (Runtime.Hunter.js shutdown, :38-42).
func (s *shared) onServerShutdown(event *plugins.ServerLifecycleEvent) {
	if s.task != nil {
		s.task.Stop()
		s.task = nil
	}
	s.shutdownRabbits()
	s.shutdownPitfalls()
	s.clearOverworld()
	for p := range s.players {
		s.cleanup(p)
	}
	for npc := range s.hidden {
		s.reveal(npc)
	}
}

// hunterTick is Runtime.Hunter.js tick (:26-33): H.tick++, then the
// process fan-out in TS order, then the birdhouse sync every
// 50 ticks for logged-in non-bot players.
func (s *shared) hunterTick() {
	s.tick++
	s.processActions()
	s.processTraps()
	s.processHidden()
	s.processCatching()
	s.processAerial()
	s.processTracking()
	s.processPitfalls()
	s.processRabbits()
	s.processHerbiboar()
	s.processCrabs()
	s.processDriftNets()
	s.processDungeon()
	s.processBroavs()
	s.processOverworld()
	if s.tick%birdhouseSyncTicks == 0 {
		for p := range s.players {
			if p.IsPlayerBot() {
				continue
			}
			s.syncBirdhouses(p)
		}
	}
}

// cleanup is Runtime.Hunter.js cleanup (:35-37): cancel the
// action and every unit's state, then drop the player from
// the tracked set. It runs on logout, disconnect and death.
func (s *shared) cleanup(p *game.Player) {
	if p == nil {
		return
	}
	s.cancel(p)
	s.cleanupTraps(p)
	s.cleanupCatching(p)
	s.clearTracking(p)
	s.clearPitfalls(p)
	s.cleanupAerial(p)
	s.clearHerbiboar(p)
	s.cleanupCrabs(p)
	s.cleanupDriftNets(p)
	s.cleanupDungeon(p)
	s.cleanupBroavs(p)
	delete(s.players, p)
}

func (s *shared) onPlayerLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil {
		s.cleanup(event.Player)
	}
}

func (s *shared) onPlayerDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event != nil {
		s.cleanup(event.Player)
	}
}

func (s *shared) onPlayerDeath(event *plugins.PlayerDeathEvent) {
	if event != nil {
		s.cleanup(event.Player)
	}
}

// onPlayerLogin is Runtime.Hunter.js login (:72): track the
// player, then the slice logins.
func (s *shared) onPlayerLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	s.players[event.Player] = true
	s.birdhouseLogin(event.Player)
	s.crabLogin(event.Player)
	s.driftNetLogin(event.Player)
	s.catchingLogin(event.Player)
}

// catchNpc is Runtime.Hunter.js catchNpc (:44): aerial
// fishing first, then the dungeon bat, then the general
// catch.
func (s *shared) catchNpc(event *plugins.NpcInteractionEvent) bool {
	if event == nil {
		return false
	}
	return s.aerialFish(event) || s.dungeonCatchBat(event) || s.catchingCatchNpc(event)
}

// npcRoute is Runtime.Hunter.js npcRoute (:45-49): only when
// the clicked action is "Catch" — range 9 for fishing spot
// 12, range 8 for falconry prey. The action comes from the
// NPC definition's menu list at the click index (the Go
// NpcRouteEvent carries no actions list).
func (s *shared) npcRoute(event *plugins.NpcRouteEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	if !s.tablesOK() {
		return
	}
	def := s.tables.defs.GetNpc(event.NpcID)
	if def == nil || event.ClickType < 1 || event.ClickType > len(def.Actions) {
		return
	}
	if def.Actions[event.ClickType-1] != "Catch" {
		return
	}
	if event.NpcID == s.tables.AerialFishingSpot {
		event.Range = 9
	} else if s.tables.FalconryByNPC[event.NpcID] != nil {
		event.Range = 8
	}
}

// objectUse is Runtime.Hunter.js objectUse (:51-53): the
// item-on-object chain (Hunter.plugin.js wires it as
// onItemOnObject).
func (s *shared) objectUse(event *plugins.ItemOnObjectEvent) bool {
	return s.birdhouseUse(event) || s.rabbitUse(event) || s.crabUse(event) ||
		s.driftNetUse(event) || s.dungeonUse(event) || s.broavUse(event) || s.trapBait(event)
}

// onItemOnObject is the item-on-object dispatch
// (Runtime.Hunter.js objectUse, :51-53).
func (s *shared) onItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil {
		return
	}
	if s.objectUse(event) {
		event.Handled = true
	}
}

// onItemOnItem is the item-on-item dispatch
// (Runtime.Hunter.js itemUse, :54-56).
func (s *shared) onItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil {
		return
	}
	if s.itemUse(event) {
		event.Handled = true
	}
}

// itemUse is Runtime.Hunter.js itemUse (:54-56).
func (s *shared) itemUse(event *plugins.PluginItemOnItemEvent) bool {
	return s.birdhouseCraft(event) || s.aerialCut(event) || s.crabCut(event) || s.magicBoxUse(event)
}

// inspect is Runtime.Hunter.js inspect (:57).
func (s *shared) inspect(event *plugins.ObjectInteractionEvent) bool {
	return s.herbiboarInspect(event) || s.trackingInspect(event)
}

// npcUse is Runtime.Hunter.js npcUse (:58): the cormorant
// feed first, then broav training.
func (s *shared) onItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil {
		return
	}
	if s.aerialTench(event) {
		event.Handled = true
		return
	}
	if s.broavTrain(event) {
		event.Handled = true
	}
}

// pitBuild is Runtime.Hunter.js pitBuild (:60).
func (s *shared) pitBuild(event *plugins.ObjectInteractionEvent) bool {
	return s.broavBuild(event) || s.pitfallBuild(event)
}

// dismantle is Runtime.Hunter.js dismantle (:61).
func (s *shared) dismantle(event *plugins.ObjectInteractionEvent) bool {
	return s.broavDismantle(event) || s.trapDismantle(event)
}

// attack is Runtime.Hunter.js attack (:62): the "Attack"
// action on tracking objects (Hunter.plugin.js wires
// Inspect/Search/Attack on the Burrow/Bush/... names to
// inspect/attack) — an OBJECT handler, not an NPC one.
func (s *shared) attack(event *plugins.ObjectInteractionEvent) bool {
	if event == nil {
		return false
	}
	return s.herbiboarAttack(event) || s.trackingCatchPrey(event)
}

// onEquipmentEffects is the equipment:effects custom event
// (Context.Hunter.js addOutfitSetText, wired by
// Hunter.plugin.js as onCustomEvent("equipment:effects")).
// The falcon/cormorant equip gates are NOT here: they are
// onCanEquip/onCanUnequip handlers, registered by the
// catching/aerial slices.
func (s *shared) onEquipmentEffects(payload any) {
	req, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || req == nil {
		return
	}
	s.addOutfitSetText(req)
}

// releaseLine is Runtime.Hunter.js releaseLine (:75-84): the
// spam line for letting a caught creature go. Ours: red,
// black and adult tecu salamanders take the salamander line.
// Resolved ids live in tables.ReleaseLines (built at load);
// unknown items have no line.
func (s *shared) releaseLine(itemID int) (string, bool) {
	if !s.tablesOK() {
		return "", false
	}
	line, ok := s.tables.ReleaseLines[itemID]
	return line, ok
}

// release is Runtime.Hunter.js release (:86-91): the line
// fires only when the item leaves the inventory.
func (s *shared) release(p *game.Player, itemID int) bool {
	line, ok := s.releaseLine(itemID)
	if !ok {
		return false
	}
	if !s.exchange(p, []itemAmount{{ID: itemID, Amount: 1}}, nil, true) {
		return false
	}
	p.SendTypedMessage(protocol.ChatTypeSpam, line, "")
	return true
}
