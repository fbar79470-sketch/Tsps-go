package godwars

// chambers.go is Chambers.GodWars.js: the boss doors (40
// essence or an ecumenical key), Peek, private instances for
// 150,000 coins, and the altars.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const prayerRechargeSound = 2674 // Sound.PRAYER_RECHARGE

// chamberInstance is one player's private chamber.
type chamberInstance struct {
	state   *state
	owner   *game.Player
	faction *faction
	tia     *game.TemplatedInstanceArea
	serial  int
	npcs    []*game.NPC
	ended   bool
}

// chamberMark marks a private-instance NPC for respawn.
type chamberMark struct {
	instance *chamberInstance
	row      ChamberSpawn
	slot     int
}

// inChamber is Chambers.inChamber: the faction whose chamber
// (shared or private) the player stands in, else nil.
func (s *state) inChamber(p *game.Player) *faction {
	if inst := s.instances[p]; inst != nil && !inst.ended &&
		inst.tia != nil && inst.tia.HasMember(p) {
		return inst.faction
	}
	if p.PrivateArea() == nil {
		return factionForRoom(p.Location())
	}
	return nil
}

// payEntry is Chambers.payEntry: essence first, else the key.
func (s *state) payEntry(p *game.Player, f *faction) bool {
	hasKey := p.Inventory() != nil && p.Inventory().Contains(ecumenicalKeyItem)
	result := canOpenBossDoor(getEssence(p, f), hasKey, essenceRequired)
	if !result.ok {
		p.SendMessage(fmt.Sprintf("This door is locked by the power of %s! You will need to collect the essence of at least %d of his followers before the door will open.", f.name, essenceRequired))
		return false
	}
	if result.spendsEssence > 0 {
		setEssence(p, f, getEssence(p, f)-result.spendsEssence)
		p.SendMessage(fmt.Sprintf("The door devours the life-force of %d followers of %s that you have slain.", result.spendsEssence, f.name))
	}
	if result.consumesKey {
		p.Inventory().Delete(ecumenicalKeyItem, 1)
		p.SendTypedMessage(spamChatType, "Your ecumenical key melts into the door.", "")
	}
	return true
}

// ironmanMode queries "ironman:mode" (unanswered until
// Ironman lands: "none", so the occupied refusal never fires).
func (s *state) ironmanMode(p *game.Player) string {
	payload := map[string]any{"player": p, "mode": "none"}
	s.emitEvent("ironman:mode", payload)
	if mode, ok := payload["mode"].(string); ok {
		return mode
	}
	return "none"
}

// leaveChamber is Chambers.leaveChamber.
func (s *state) leaveChamber(p *game.Player, f *faction) {
	if inst := s.instances[p]; inst != nil && !inst.ended {
		inst.end(false)
		game.MovePlayerTo(p, f.door.outside)
		return
	}
	s.swingDoor(f)
	s.later(p, 1, func() {
		if p.IsRegistered() {
			game.MovePlayerTo(p, f.door.outside)
		}
	})
}

// openDoor is the boss door's first click.
func (s *state) openDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	f := factionForDoor(event.ObjectID)
	if f == nil {
		return false
	}
	if inside := s.inChamber(player); inside != nil {
		s.leaveChamber(player, inside)
		return true
	}
	if s.ironmanMode(player) != "none" && s.chamberOccupants(f) > 0 {
		player.SendMessage("There appears to be someone fighting in there already. As an Ironman, you'd do better with your own room.")
		return true
	}
	if !s.payEntry(player, f) {
		return true
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	s.swingDoor(f)
	s.later(player, 1, func() {
		if player.IsRegistered() {
			game.MovePlayerTo(player, f.door.inside)
		}
	})
	return true
}

// peekDoor is the boss door's third click.
func (s *state) peekDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	f := factionForDoor(event.ObjectID)
	if f == nil {
		return false
	}
	switch count := s.chamberOccupants(f); {
	case count == 0:
		player.SendMessage("There are no adventurers in there.")
	case count == 1:
		player.SendMessage("There is 1 adventurer in there.")
	default:
		player.SendMessage(fmt.Sprintf("There are %d adventurers in there.", count))
	}
	return true
}

// privateDoor is the boss door's second click: a private
// instance for 150,000 coins, then the usual entry payment.
func (s *state) privateDoor(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	f := factionForDoor(event.ObjectID)
	if f == nil {
		return false
	}
	if inside := s.inChamber(player); inside != nil {
		s.leaveChamber(player, inside)
		return true
	}
	if player.Inventory() == nil || player.Inventory().GetAmount(coinsItem) < instanceCost {
		player.SendMessage("You need 150,000 coins to start your own instance.")
		return true
	}
	if !s.payEntry(player, f) {
		return true
	}
	player.Inventory().Delete(coinsItem, instanceCost)
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	if sender := senderOf(player); sender != nil {
		sender.SendClientScript(overlayFaderScript,
			game.ClientScriptInt(1), game.ClientScriptInt(0), game.ClientScriptInt(1),
			game.ClientScriptInt((overlayGroup<<16)|overlayFader))
	}
	s.later(player, 1, func() {
		if player.IsRegistered() {
			s.startInstance(player, f)
		}
	})
	return true
}

// localTile maps a real chamber tile into the instance copy.
func (inst *chamberInstance) localTile(loc game.Location) game.Location {
	f := inst.faction
	return inst.tia.Tile(loc.X-f.instance.chunkX*8, loc.Y-f.instance.chunkY*8, loc.Z)
}

// startInstance is Chambers.startInstance.
func (s *state) startInstance(p *game.Player, f *faction) {
	if old := s.instances[p]; old != nil && !old.ended {
		old.end(false)
	}
	s.serial++
	inst := &chamberInstance{state: s, owner: p, faction: f, serial: s.serial}
	defer func() {
		// No instance slot free: fail closed, stay outside.
		_ = recover()
	}()
	inst.tia = game.NewTemplatedInstanceArea(f.instance.width, f.instance.height)
	area := inst.tia.Area
	area.IsMultiHook = func() bool { return true }
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return s.deniesMelee(attacker, target, method)
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.IsPlayer() {
			s.engage(actor.AsPlayer(), f, inst.npcs)
		}
	}
	prevEnter := area.PostEnterHook
	area.PostEnterHook = func(actor game.AreaActor) {
		if prevEnter != nil {
			prevEnter(actor)
		}
		if actor != nil && actor.IsPlayer() && actor.AsPlayer() == p {
			p.SetAttribute(chamberAttribute, f.key)
			s.openOverlay(p)
			sendVarbit(p, instanceVarbit, 1)
		}
	}
	prevLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.IsPlayer() && actor.AsPlayer() == p {
			inst.ownerLeft(logout)
		}
		if prevLeave != nil {
			prevLeave(actor, logout)
		}
	}
	for plane := 0; plane < 4; plane++ {
		for x := 0; x < f.instance.width; x++ {
			for y := 0; y < f.instance.height; y++ {
				inst.tia.SetChunk(plane, x, y, &game.TemplateChunk{
					SourceChunkX: f.instance.chunkX + x,
					SourceChunkY: f.instance.chunkY + y,
					SourcePlane:  plane,
					Rotation:     0,
				})
			}
		}
	}
	s.instances[p] = inst
	for slot, row := range s.spawns[f.key] {
		inst.spawn(row, slot)
	}
	inst.tia.Enter(p)
	game.MovePlayerTo(p, inst.localTile(f.door.inside))
}

// spawn is Chambers.spawnChamberNpc (unique keys upstream
// cannot pass through Api.SpawnNpc; named in plan).
func (inst *chamberInstance) spawn(row ChamberSpawn, slot int) *game.NPC {
	s := inst.state
	if s.api == nil || inst.ended {
		return nil
	}
	loc := inst.localTile(game.Location{X: row.X, Y: row.Y, Z: row.Z})
	npc := s.api.SpawnNpc(row.ID, loc, nil)
	if npc == nil {
		return nil
	}
	npc.SetSkipDefaultRespawn(true)
	inst.tia.Add(npc)
	inst.npcs = append(inst.npcs, npc)
	s.chamberNPCs[npc] = &chamberMark{instance: inst, row: row, slot: slot}
	return npc
}

// ownerLeft is the instance PostLeave for its owner.
func (inst *chamberInstance) ownerLeft(logout bool) {
	s, p, f := inst.state, inst.owner, inst.faction
	p.SetAttribute(chamberAttribute, nil)
	if logout {
		p.SetLocation(f.door.outside)
	}
	sendVarbit(p, instanceVarbit, 0)
	if !logout {
		s.later(p, 1, func() {
			if p.IsRegistered() && !s.inGodWars(p) {
				s.closeOverlay(p)
			}
		})
	}
	inst.destroy()
}

// end leaves and destroys the instance (door/altar exit).
func (inst *chamberInstance) end(logout bool) {
	if inst.ended {
		return
	}
	if inst.tia != nil && inst.tia.HasMember(inst.owner) {
		inst.tia.Leave(inst.owner, logout)
	} else {
		inst.destroy()
	}
}

// destroy removes the instance NPCs and frees the slot.
func (inst *chamberInstance) destroy() {
	if inst.ended {
		return
	}
	inst.ended = true
	s := inst.state
	if s.instances[inst.owner] == inst {
		delete(s.instances, inst.owner)
	}
	for _, npc := range inst.npcs {
		delete(s.chamberNPCs, npc)
		if s.api != nil {
			s.api.RemoveNpc(npc)
		}
	}
	inst.npcs = nil
	if inst.tia != nil && !inst.tia.Destroyed() {
		inst.tia.Destroy()
	}
}

// chamberNpcDied respawns a private general/bodyguard after
// 150 ticks while its instance lives.
func (s *state) chamberNpcDied(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	mark := s.chamberNPCs[event.NPC]
	if mark == nil {
		return
	}
	event.NPC.SetSkipDefaultRespawn(true)
	delete(s.chamberNPCs, event.NPC)
	inst := mark.instance
	for i, npc := range inst.npcs {
		if npc == event.NPC {
			inst.npcs = append(inst.npcs[:i], inst.npcs[i+1:]...)
			break
		}
	}
	s.later(nil, respawnTicks, func() {
		if !inst.ended {
			inst.spawn(mark.row, mark.slot)
		}
	})
}

// The altars' recorded lines (Common.ALTAR_TEXTS): the
// recharge and in-combat lines are spam, the cooldown
// line a game message. One cooldown for every altar.
const (
	altarRechargedText  = "You recharge your Prayer."
	altarInCombatText   = "You cannot pray at the altar while in combat."
	altarTeleportedText = "You are teleported to a place of relative safety."
	// The altar Teleport's cast, land and done ticks.
	altarTeleportLandTick = 5
	altarTeleportDoneTick = 6
	altarTeleportAnim     = 714 // human_castteleport
	altarTeleportGraphic  = 111 // teleport_casting, height 92
	altarTeleportSound    = 200
)

// prayAltar is the altar's first click: Prayer restored,
// plus one point per item of the god worn. Refused in
// combat or while the shared cooldown runs.
func (s *state) prayAltar(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	f := factionForAltar(event.ObjectID)
	if f == nil {
		return false
	}
	if game.InCombat(&player.Mobile) {
		player.SendTypedMessage(spamChatType, altarInCombatText, "")
		return true
	}
	now := s.nowMs()
	last := int64(attrNumber(player.GetAttribute(altarAttribute)))
	if remaining := altarCooldownMs - (now - last); last > 0 && remaining > 0 {
		minutes := (remaining + 59999) / 60000
		if minutes == 1 {
			player.SendMessage("The gods blessed you recently. They will ignore your prayers for another minute.")
		} else {
			player.SendMessage(fmt.Sprintf("The gods blessed you recently. They will ignore your prayers for another %d minutes.", minutes))
		}
		return true
	}
	player.PerformAnimation(altarPrayAnim, 0)
	areaSound(&player.Mobile, prayerRechargeSound)
	if skills := player.Skills(); skills != nil {
		skills.SetCurrentLevels(game.SkillPrayer,
			skills.MaxLevel(game.SkillPrayer)+godItemCount(player, f))
		skills.UpdateSkill(game.SkillPrayer)
	}
	game.ResetPrayerDrain(player)
	player.SetAttribute(altarAttribute, now)
	player.SendTypedMessage(spamChatType, altarRechargedText, "")
	return true
}

// teleportAltar is the altar's second click: out past the
// chamber's door (one tile beyond its outer tile), even
// in combat, a private chamber ended behind them, on the
// recorded ticks — cast animation/graphic/sound now, the
// landing at tick 5, the message at tick 6. The fade
// overlay/minimap steps have no seam here and are not
// sent (named deviation). A second click mid-cast
// changes nothing.
func (s *state) teleportAltar(event *plugins.ObjectInteractionEvent) bool {
	player := event.Player
	f := factionForAltar(event.ObjectID)
	if f == nil {
		return false
	}
	if s.altarTeleporting == nil {
		s.altarTeleporting = map[*game.Player]bool{}
	}
	if s.altarTeleporting[player] {
		return true
	}
	s.altarTeleporting[player] = true
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	player.SetTeleporting(true)
	if combat := player.GetCombat(); combat != nil {
		combat.Reset()
	}
	player.PerformAnimation(altarTeleportAnim, 0)
	player.PerformGraphic(altarTeleportGraphic, 92, 0)
	areaSound(&player.Mobile, altarTeleportSound)
	landing := f.door.landing
	alive := func() bool {
		return player.IsRegistered() && skillLevel(player, game.SkillHitpoints) > 0
	}
	landed := false
	s.later(player, altarTeleportLandTick, func() {
		if !alive() {
			return
		}
		if inst := s.instances[player]; inst != nil && !inst.ended {
			inst.end(false)
		}
		game.MovePlayerTo(player, landing)
		landed = true
		player.PerformAnimation(game.ResetAnimationID, 0)
	})
	s.later(player, altarTeleportDoneTick, func() {
		delete(s.altarTeleporting, player)
		player.SetTeleporting(false)
		// A player who died mid-cast stays locked by the
		// death; the respawn unblocks them.
		if skillLevel(player, game.SkillHitpoints) > 0 {
			if queue := player.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
		}
		if landed && player.IsRegistered() {
			player.SendMessage(altarTeleportedText)
		}
	})
	return true
}

// recoverChamber is Chambers login recovery: a chamber
// attribute with no live instance puts the player outside.
func (s *state) recoverChamber(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	key, _ := player.GetAttribute(chamberAttribute).(string)
	if key == "" {
		return
	}
	if inst := s.instances[player]; inst != nil && !inst.ended {
		return
	}
	player.SetAttribute(chamberAttribute, nil)
	if f := factionByKey(key); f != nil && f.door.id != 0 {
		game.MovePlayerTo(player, f.door.outside)
	}
}

func (s *state) attachChambers(api *plugins.Api) {
	api.PersistAttribute(altarAttribute, 0)
	api.PersistAttribute(chamberAttribute)
	doorIDs := make([]int, 0, len(factions))
	altarIDs := make([]int, 0, len(factions))
	for _, f := range factions {
		doorIDs = append(doorIDs, f.door.id)
		altarIDs = append(altarIDs, f.altar)
	}
	api.OnObjectFirstClick(doorIDs, s.openDoor)
	api.OnObjectSecondClick(doorIDs, s.privateDoor)
	api.OnObjectThirdClick(doorIDs, s.peekDoor)
	api.OnObjectFirstClick(altarIDs, s.prayAltar)
	api.OnObjectSecondClick(altarIDs, s.teleportAltar)
	api.OnNpcDeath(s.chamberNpcDied)
	api.OnPlayerLogin(s.recoverChamber)
}
