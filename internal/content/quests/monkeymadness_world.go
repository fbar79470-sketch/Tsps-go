package quests

import (
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Monkey Madness I world side: shipyard gate, crates,
// bamboo gate and jail, Awowogei's throne, the six quest
// climbs, sigil equip gate, zoo capture, jungle demon
// death, Zooknock's greegree exchanges and Waydar's
// sliding puzzle.

var (
	mmShipyardGateIDs   = mmIDSet(2438, 2439)
	mmBananaCrateIDs    = mmIDSet(4722, 4723)
	mmBananaTreeIDs     = mmIDSet(4749, 4750, 4751, 4752, 4753, 4754)
	mmWallOfFlameIDs    = mmIDSet(4765, 4766)
	mmBambooGateIDs     = mmIDSet(4787, 4788)
	mmJailDoorIDs       = mmIDSet(4799, 4800)
	mmTempleTrapdoorIDs = mmIDSet(4879, 4880)
	mmTeleportDeviceIDs = mmIDSet(4868, 4869, 4870)

	mmTempleTrapdoorTile = game.Location{X: 2807, Y: 2785, Z: 0}
	mmDentureDoorwayTile = game.Location{X: 2764, Y: 2764, Z: 0}
	mmTempleRopeTile     = game.Location{X: 2808, Y: 9201, Z: 0}
	mmMouldRopeTile      = game.Location{X: 2764, Y: 9165, Z: 0}
	mmWatchtowerTile     = game.Location{X: 2729, Y: 2766, Z: 2}
	mmBridgeBottomTile   = game.Location{X: 2803, Y: 2734, Z: 0}
	mmBridgeTopTile      = game.Location{X: 2803, Y: 2734, Z: 2}
)

const (
	mmSpareControlsCrate = 4746
	mmHoleCrate          = 4714
	mmDenturesCrate      = 4715
	mmMouldCrate         = 4724
	mmPanelObject        = 4871
	mmDentureDoorway     = 4710
	mmTempleRope         = 4881
	mmMouldRope          = 4889
	mmWatchtowerLadder   = 4776
	mmBridgeLadderBottom = 4743
	mmBridgeLadderTop    = 4744
	mmEndOfBridge        = 4745
)

func mmStepThrough(p *game.Player, at game.Location) {
	current := p.Location()
	dx, dy := current.X-at.X, current.Y-at.Y
	sign := func(v int) int {
		if v >= 0 {
			return 1
		}
		return -1
	}
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	var dest game.Location
	if abs(dx) >= abs(dy) {
		dest = game.Location{X: at.X - sign(dx), Y: at.Y, Z: current.Z}
	} else {
		dest = game.Location{X: at.X, Y: at.Y - sign(dy), Z: current.Z}
	}
	p81Move(p, dest)
}

func (m *monkeyMadness) enterShipyard(p *game.Player, at game.Location) {
	m.rt.startTranscript(p, 1430, mmPage, "chapter-1-trying-to-enter-the-ship-yard", nil)
	if p81Has(p, gnomeRoyalSealItemID, 1) {
		mmStepThrough(p, at)
	}
}

func (m *monkeyMadness) talkAwowogei(p *game.Player) {
	if m.stage(p) < mmStageChapters {
		return
	}
	switch {
	case !p81Flag(p, mmAwowogeiMetAttr):
		p81SetFlag(p, mmAwowogeiMetAttr, true)
		m.rt.startTranscript(p, mmAwowogeiChathead, mmPage, "chapter-3-talking-to-awowogei", nil)
	case p81Flag(p, mmMonkeyDeliveredAttr):
		m.rt.startTranscript(p, mmAwowogeiChathead, mmPage, "chapter-3-talking-to-awowogei-again", nil)
	case p81Has(p, monkeyItemID, 1):
		p81SetFlag(p, mmMonkeyDeliveredAttr, true)
		m.sendWireStage(p)
		p81Delete(p, monkeyItemID, 1)
		m.rt.startTranscript(p, mmAwowogeiChathead, mmPage, "chapter-3-bringing-awowogei-a-monkey", nil)
	default:
		m.rt.startTranscript(p, mmAwowogeiChathead, mmPage,
			"chapter-3-talking-to-awowogei-again-before-freeing-a-monkey", nil)
	}
}

func (m *monkeyMadness) climbTo(p *game.Player, object plugins.GameObject, event string, dest game.Location) {
	m.api.EmitCustomEvent(event, &ladders.ClimbEvent{
		Player: p, Object: object, Destination: &dest,
	})
}

func (m *monkeyMadness) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p, objectID := event.Player, event.ObjectID
	option := ""
	if event.Definition != nil {
		actions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(actions) {
			option = actions[event.ClickType-1]
		}
	}
	if option == "" && event.HasOption {
		option = event.Option
	}
	at := event.Location
	if event.Object != nil {
		at = event.Object.Location()
	}
	switch {
	case objectID == mmAwowogeiObject && option == "Talk-to":
		event.Handled = true
		if m.questComplete(p, "monkey_madness_ii") {
			m.rt.startTranscript(p, mmAwowogeiMM2Head, "Awowogei",
				"after-completing-monkey-madness-ii", nil)
			return
		}
		m.talkAwowogei(p)
	case mmJailDoorIDs[objectID] && option == "Pick-lock":
		event.Handled = true
		if p81Attr(p, mmJailStateAttr) == 1 {
			p.SetAttribute(mmJailStateAttr, 2)
			p81Move(p, mmJailExit)
			p.SendMessage("You pick the lock and slip out of the cell.")
		} else {
			p.SendMessage("You can't reach the lock from here.")
		}
	case objectID == mmPanelObject && option == "Operate":
		event.Handled = true
		if m.stage(p) < mmStageDaero {
			return
		}
		if m.daeroState(p) < 5 {
			m.rt.startTranscript(p, mmCrateChathead, mmPage,
				"chapter-1-the-underground-hangar-interacting-with-the-panel-before-being-tasked-with-aligning-it", nil)
			return
		}
		if m.stage(p) >= mmStageReinitialised {
			p.SendMessage("The reinitialisation has already been completed.")
			return
		}
		m.puzzle.operate(p)
	case objectID == mmSpareControlsCrate && option == "Search":
		event.Handled = true
		m.rt.startTranscript(p, mmCrateChathead, mmPage,
			"chapter-1-the-underground-hangar-searching-the-crate-of-spare-controls", nil)
	case objectID == mmDenturesCrate && option == "Search":
		event.Handled = true
		m.rt.startTranscript(p, mmDungeonChathead, mmPage,
			"chapter-2-monkey-amulet-searching-the-denture-crate", nil)
	case objectID == mmHoleCrate && option == "Search":
		event.Handled = true
		m.rt.startTranscript(p, mmDungeonChathead, mmPage,
			"chapter-2-monkey-amulet-searching-the-crate-leading-to-the-area-with-the-mould", nil)
	case objectID == mmMouldCrate && option == "Search":
		event.Handled = true
		m.rt.startTranscript(p, mmDungeonChathead, mmPage,
			"chapter-2-monkey-amulet-searching-the-mould-crate", nil)
	case mmBananaCrateIDs[objectID] && option == "Search":
		event.Handled = true
		p81Give(p, bananaItemID, 1)
		p.SendMessage("You take a banana from the crate.")
	case mmBananaTreeIDs[objectID] && option == "Search":
		event.Handled = true
		p81Give(p, bananaItemID, 1)
		p.SendMessage("You pick a banana.")
	case mmShipyardGateIDs[objectID] && option == "Open":
		event.Handled = true
		m.enterShipyard(p, at)
	case mmBambooGateIDs[objectID] && option == "Open":
		event.Handled = true
		if m.guardedFrom(p) {
			m.sendToJail(p)
			return
		}
		if p.Location().Y >= mmBambooNorth.Y {
			p81Move(p, mmBambooSouth)
		} else {
			p81Move(p, mmBambooNorth)
		}
	case objectID == mmEndOfBridge && option == "Jump off":
		event.Handled = true
		p81Move(p, mmBridgeJumpLanding)
	case mmTeleportDeviceIDs[objectID] && option == "Operate":
		event.Handled = true
		p81Move(p, mmHangarExit)
	case mmTempleTrapdoorIDs[objectID] && (option == "Open" || option == "Climb-down"):
		event.Handled = true
		m.climbTo(p, event.Object, "ladders:climbDown", mmTempleDungeon)
	case objectID == mmTempleRope && option == "Climb":
		event.Handled = true
		m.climbTo(p, event.Object, "ladders:climbUp", mmTempleSurface)
	}
}

// claimQuestClimb owns the six quest climbs. Ladders only
// asks on climb options, and each quest object climbs one
// way from its own tile, so the claim scopes to object +
// tile (upstream also reads the clicked option's direction
// from the cache definition, which the Go claim event does
// not carry).
func (m *monkeyMadness) claimQuestClimb(payload any) {
	event, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.Object == nil {
		return
	}
	p, at := event.Player, event.Object.Location()
	claim := func(climbEvent string, dest game.Location) {
		event.Handled = true
		m.climbTo(p, event.Object, climbEvent, dest)
	}
	switch {
	case mmTempleTrapdoorIDs[event.ObjectID] && at == mmTempleTrapdoorTile:
		claim("ladders:climbDown", mmTempleDungeon)
	case event.ObjectID == mmTempleRope && at == mmTempleRopeTile:
		claim("ladders:climbUp", mmTempleSurface)
	case event.ObjectID == mmMouldRope && at == mmMouldRopeTile:
		claim("ladders:climbUp", mmDentureHouse)
	case event.ObjectID == mmWatchtowerLadder && at == mmWatchtowerTile:
		claim("ladders:climbDown", mmWatchtowerLanding)
	case event.ObjectID == mmBridgeLadderBottom && at == mmBridgeBottomTile:
		claim("ladders:climbUp", mmBridgeTopLanding)
	case event.ObjectID == mmBridgeLadderTop && at == mmBridgeTopTile:
		claim("ladders:climbDown", mmBridgeBottomLanding)
	}
}

func (m *monkeyMadness) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled || event.Player == nil {
		return
	}
	p := event.Player
	at := event.Location
	if event.Object != nil {
		at = event.Object.Location()
	}
	switch {
	case mmTempleTrapdoorIDs[event.ObjectID] && at == mmTempleTrapdoorTile:
		event.Handled = true
		m.climbTo(p, event.Object, "ladders:climbDown", mmTempleDungeon)
	case event.ObjectID == mmDentureDoorway && at == mmDentureDoorwayTile:
		event.Handled = true
		mmStepThrough(p, at)
	case mmShipyardGateIDs[event.ObjectID]:
		m.enterShipyard(p, at)
		event.Handled = true
	}
}

func (m *monkeyMadness) guardedFrom(p *game.Player) bool {
	stage := m.stage(p)
	return stage >= mmStageAtoll && stage < mmStageComplete && !mmMonkeyForm(p)
}

func (m *monkeyMadness) sendToJail(p *game.Player) {
	before := p81Attr(p, mmJailCountAttr)
	if before == 0 && p81Attr(p, mmJailStateAttr) > 0 {
		before = 1
	}
	caught := before + 1
	p.SetAttribute(mmJailCountAttr, caught)
	p.SetAttribute(mmJailStateAttr, 1)
	p81Move(p, mmJailCell)
	if caught == 1 {
		m.rt.startTranscript(p, 7160, mmPage, "chapter-2-approaching-the-bamboo-gate", nil)
		return
	}
	p.SendMessage(mmKnockedOut)
	countStep := mmJailCountLines[caught]
	m.rt.startTranscriptSelect(p, 7160, mmPage, "chapter-2-getting-sent-back-to-jail", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			var out []definition.DialogueStep
			for _, step := range steps {
				if countStep != "" {
					if step.ID == countStep {
						out = append(out, step)
					}
				} else if step.Type == "random" {
					out = append(out, step)
				}
			}
			return out
		})
}

func (m *monkeyMadness) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	if !m.exchangeOwns(event.Player, event.NpcID) {
		return
	}
	if m.exchangeItem(event) {
		return
	}
	if !p81Flag(event.Player, mmGarkorAskedAttr) {
		return
	}
	variants := map[int]string{
		mamuletMouldItemID:   "chapter-2-monkey-amulet-using-the-monkey-amulet-mould-on-zooknock",
		monkeyDenturesItemID: "chapter-2-monkey-amulet-using-the-monkey-dentures-on-zooknock",
		goldBarItemID:        "chapter-2-monkey-amulet-using-the-gold-bar-on-zooknock",
	}
	if variant, ok := variants[event.ItemID]; ok {
		event.Handled = true
		m.rt.startTranscript(event.Player, event.NpcID, mmPage, variant, event.Target)
	}
}

func (m *monkeyMadness) handleItemOnObject(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil ||
		event.ItemID != enchantedBarItemID || !mmWallOfFlameIDs[event.ObjectID] {
		return false
	}
	p := event.Player
	if p81Has(p, enchantedBarItemID, 1) {
		p81Delete(p, enchantedBarItemID, 1)
		p81Give(p, mspeakUnstrungItemID, 1)
		p.SendMessage("You hold the enchanted bar to the wall of flame. It softens and takes the shape of the mould.")
	}
	return true
}

func (m *monkeyMadness) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	wool := (event.UsedItemID == ballOfWoolItemID && event.UsedWithItemID == mspeakUnstrungItemID) ||
		(event.UsedWithItemID == ballOfWoolItemID && event.UsedItemID == mspeakUnstrungItemID)
	if !wool {
		return
	}
	event.Handled = true
	p := event.Player
	if !p81Has(p, ballOfWoolItemID, 1) || !p81Has(p, mspeakUnstrungItemID, 1) {
		return
	}
	p81Delete(p, ballOfWoolItemID, 1)
	p81Delete(p, mspeakUnstrungItemID, 1)
	p81Give(p, mspeakAmuletItemID, 1)
	m.rt.startTranscript(p, mmAwowogeiChathead, mmPage,
		"chapter-2-monkey-amulet-stringing-the-monkeyspeak-amulet", nil)
}

func (m *monkeyMadness) useSigil(p *game.Player) {
	if m.stage(p) < mmStageChapters {
		p.SendMessage("You are not ready to use the sigil.")
		return
	}
	m.rt.startTranscript(p, mmGarkorChathead, mmPage, "chapter-4-equipping-the-sigil", nil)
}

func (m *monkeyMadness) handleCanEquip(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil || event.Item.ID() != squadSigilItemID {
		return
	}
	if p81Flag(event.Player, mmDemonKilledAttr) {
		return
	}
	allow := false
	event.Allow = &allow
	m.useSigil(event.Player)
}

func (m *monkeyMadness) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != squadSigilItemID || event.Option != "Wear" {
		return
	}
	event.Handled = true
	m.useSigil(event.Player)
}

// handleNpcInteraction owns Travel on Daero/Waydar/Lumdo,
// the lost-orders Narnode talk, Zooknock exchange talk and
// the zoo minder capture/escape.
func (m *monkeyMadness) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p, npcID := event.Player, event.NpcID
	option := p81NpcOptionOf(event)
	if option == "Travel" &&
		(mmDaeroIDs[npcID] || mmWaydarIDs[npcID] || mmLumdoIDs[npcID]) {
		event.Handled = true
		variant := ""
		if mmDaeroIDs[npcID] && mmInHangar(p) {
			variant = "chapter-1-the-underground-hangar-selecting-travel-at-daero-when-in-the-hangar"
		} else if choice := m.selectVariant(&plugins.NpcDialogueContext{
			Player: p, NPC: event.NPC, NpcID: npcID,
		}); choice != nil {
			variant = choice.Variant
		}
		if variant != "" {
			m.rt.startTranscript(p, npcID, mmPage, variant, event.NPC)
		}
		return true
	}
	if option != "Talk-to" {
		return false
	}
	if m.exchangeTalk(event) {
		return true
	}
	if narnodeIDs[npcID] && m.stage(p) == mmStageOrders {
		event.Handled = true
		m.rt.startTranscriptSelect(p, npcID, mmPage,
			"chapter-1-talking-to-king-narnode-again", event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				out := steps[:0]
				for _, step := range steps {
					if step.Type != "end" {
						out = append(out, step)
					}
				}
				return out
			})
		return true
	}
	if mmMinderIDs[npcID] {
		inZoo := mmInZone(p.Location(), mmZooZone.MinX, mmZooZone.MaxX, mmZooZone.MinY, mmZooZone.MaxY)
		if mmMonkeyForm(p) && m.stage(p) >= mmStageChapters &&
			!p81Flag(p, mmMonkeyCapturedAttr) && inZoo {
			event.Handled = true
			p81SetFlag(p, mmMonkeyCapturedAttr, true)
			from := p.Location()
			m.rt.startTranscript(p, npcID, mmPage, "chapter-3-getting-captured-by-the-monkey-minder", event.NPC)
			p81Move(p, mmZooPen)
			if p.Location() == mmZooPen && from != mmZooPen {
				m.api.EmitCustomEvent("diary:task", map[string]any{
					"player": p,
					"diary":  "ardougne",
					"task":   "have-a-zookeeper-put-you-in-ardougne-zoo-s-monke",
				})
			}
			return true
		}
		if !mmMonkeyForm(p) && p81Flag(p, mmMonkeyCapturedAttr) && inZoo {
			event.Handled = true
			p81SetFlag(p, mmMonkeyCapturedAttr, false)
			m.rt.startTranscript(p, npcID, mmPage, "chapter-3-escaping-the-cage", event.NPC)
			p81Move(p, mmZooOutside)
			return true
		}
	}
	return false
}

func (m *monkeyMadness) routeMinderTalk(event *plugins.NpcRouteEvent) {
	if event == nil || event.Player == nil || !mmMinderIDs[event.NpcID] {
		return
	}
	p := event.Player
	if !p81Flag(p, mmMonkeyCapturedAttr) {
		return
	}
	if !mmInZone(p.Location(), mmZooZone.MinX, mmZooZone.MaxX, mmZooZone.MinY, mmZooZone.MaxY) {
		return
	}
	if event.Range < mmMinderRange {
		event.Range = mmMinderRange
	}
	event.IgnoreProjectileClip = true
}

func (m *monkeyMadness) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NpcID != mmJungleDemonNPC || event.NPC == nil {
		return
	}
	killer := event.Killer
	if killer == nil && len(event.Damagers) > 0 {
		killer = event.Damagers[0]
	}
	if killer == nil {
		return
	}
	if owner := event.NPC.Owner(); owner != nil && owner != killer {
		return
	}
	p81SetFlag(killer, mmDemonKilledAttr, true)
	m.sendWireStage(killer)
	killer.SendMessage("You have defeated the Jungle Demon!")
}

func (m *monkeyMadness) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	m.syncGnomeVarps(p)
	loc := p.Location()
	if m.stage(p) == mmStageChapters && p81Flag(p, mmSigilUsedAttr) &&
		(loc.Z == 0 || loc.Z == 1) &&
		mmInZone(loc, mmDemonRoom.minX, mmDemonRoom.maxX, mmDemonRoom.minY, mmDemonRoom.maxY) {
		m.spawnArena(p)
	}
}

func (m *monkeyMadness) registerWorld(api *plugins.Api) {
	api.OnNpcDialogueVariant(m.selectVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", m.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", m.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	api.OnCustomEvent("door:toggle", m.handleDoorToggle)
	api.OnCustomEvent("ladders:climb", m.claimQuestClimb)
	api.OnItemOnNpc(m.handleItemOnNpc, nil)
	api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
		if m.handleItemOnObject(event) {
			event.Handled = true
		}
	}, nil)
	api.OnItemOnItem(m.handleItemOnItem, nil)
	api.OnItemAction(m.handleItemAction)
	api.OnCanEquip(m.handleCanEquip)
	api.OnObjectInteraction(m.handleObjectInteraction)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.handleNpcInteraction,
		"Travel":  m.handleNpcInteraction,
	})
	api.OnNpcRoute(m.routeMinderTalk)
	api.OnNpcDeath(m.handleNpcDeath)
	zone := mmWestValley
	api.OnZoneEnter(&zone, func(event *plugins.ZoneEvent) {
		if event != nil && event.Player != nil && m.guardedFrom(event.Player) {
			m.sendToJail(event.Player)
		}
	})
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			m.clearArena(event.Player)
			m.puzzle.leave(event.Player)
		}
	})
	api.OnPlayerDisconnect(func(event *plugins.PlayerDisconnectEvent) {
		if event != nil && event.Player != nil {
			m.puzzle.leave(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			m.syncGnomeVarps(p)
		}
	})
	m.puzzle.register(api)
}
