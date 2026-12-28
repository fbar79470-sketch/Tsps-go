package castlewars

// Waiting-room god-form transformation
// (WaitingRoom.CastleWars.js): wearing an opposing god's
// equipment through a portal turns the player into that
// portal's animal (Saradomin rabbit, Zamorak imp, Guthix
// sheep) until the wait ends, with the gameframe tabs that
// would let them act hidden and activity refused.
//
// Slice 1's lobby joins directly, so prepare runs from the
// before-object-interaction hook on the lobby portals and
// apply/clear from the per-player process hook (waiting ->
// apply, no longer waiting -> clear), rather than from
// lobby.go's join/area hooks. The form therefore lands a
// tick after arrival instead of on entry.

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// waitingFormHiddenTabs are the cache gameframe mounts
// hidden while transformed: chat, music, settings and
// logout remain available. [toplevel child, group]
var waitingFormHiddenTabs = [][2]int{
	{76, 593}, {77, 320}, {78, 629}, {79, 149}, {80, 387},
	{81, 541}, {82, 218}, {83, 707}, {84, 109}, {88, 216},
}

var waitingFormHiddenGroups = func() map[int]bool {
	groups := map[int]bool{77: true}
	for _, tab := range waitingFormHiddenTabs {
		groups[tab[1]] = true
	}
	return groups
}()

// waitingFormBlockedOrbs are the orb components refused
// while transformed, resolved by cache component name.
var waitingFormBlockedOrbs = []string{
	"orbs:specbutton", "orbs_nomap:specbutton", "orbs_osm:specbutton",
	"orbs_osm_nomap:specbutton", "orbs:prayerbutton", "orbs_osm:prayerbutton",
	"orbs:worldmap", "orbs_nomap:worldmap", "orbs_osm:worldmap",
}

// waitingFormCombatVarps are the native combat style,
// auto-retaliate and special-attack varps.
var waitingFormCombatVarps = map[int]bool{43: true, 172: true, 301: true}

const waitingFormToplevel = 161

func (s *state) registerWaitingRoom(api *plugins.Api) {
	api.OnBeforeObjectInteraction(s.prepareFormAtPortal)
	api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) {
		if e != nil {
			s.processWaitingForm(e.Player)
		}
	})
	api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) {
		if e != nil {
			s.clearWaitingForm(e.Player)
		}
	})
	api.OnCanEquip(func(e *plugins.CanEquipEvent) {
		s.refuseTransformedActivity(e.Player, "", &e.Allow)
	})
	api.OnCanUnequip(func(e *plugins.CanUnequipEvent) {
		s.refuseTransformedActivity(e.Player, "", &e.Allow)
	})
	api.OnCanUseItem(func(e *plugins.CanUseItemEvent) {
		s.refuseTransformedActivity(e.Player, e.Action, &e.Allow)
	})
	api.OnCanEat(func(e *plugins.CanEatEvent) {
		s.refuseTransformedActivity(e.Player, "", &e.Allow)
	})
	api.OnCanDrink(func(e *plugins.CanDrinkEvent) {
		s.refuseTransformedActivity(e.Player, "", &e.Allow)
	})
	api.OnSpellDisabled(func(e *plugins.SpellDisabledEvent) {
		if e != nil && s.isWaitingTransformed(e.Player) {
			e.Disabled = plugins.BoolPtr(true)
			e.Player.SendMessage(waitingFormMessage)
		}
	})
	api.OnBeforeObjectInteraction(s.refuseTransformedObject)
	api.OnBeforeNpcInteraction(func(e *plugins.NpcInteractionEvent) {
		if e != nil && s.isWaitingTransformed(e.Player) {
			e.Handled = true
			e.Player.SendMessage(waitingFormMessage)
		}
	})
	api.OnButtonClick(func(e *plugins.ButtonClickEvent) {
		if e != nil {
			s.refuseTransformedButton(e.Player, e.ButtonID, &e.Handled)
		}
	})
	api.OnInterfaceActionClick(func(e *plugins.InterfaceActionClickEvent) {
		if e != nil {
			s.refuseTransformedButton(e.Player, e.ButtonID, &e.Handled)
		}
	})
	api.OnCustomEvent("player:widget-action", s.refuseTransformedWidgetAction)
	api.OnCustomEvent("player:varp-transmit", s.refuseTransformedVarp)
	api.OnCanAttack(func(e *plugins.CanAttackEvent) {
		if e == nil || e.Attacker == nil {
			return
		}
		if attacker := e.Attacker.AsPlayer(); attacker != nil && s.isWaitingTransformed(attacker) {
			e.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanTeleport(func(e *plugins.CanTeleportEvent) {
		if e != nil && s.isWaitingTransformed(e.Player) {
			e.Allow = plugins.BoolPtr(false)
		}
	})
	api.OnCanTrade(func(e *plugins.CanTradeEvent) {
		if e == nil {
			return
		}
		if s.isWaitingTransformed(e.Player) || s.isWaitingTransformed(e.Target) {
			e.Player.SendMessage("You can't trade while transformed in the Castle Wars waiting room.")
			e.Allow = plugins.BoolPtr(false)
		}
	})
}

// prepareFormAtPortal records the portal god before the
// lobby portal join runs; a refused join leaves the pending
// form to be overwritten by the next portal click.
func (s *state) prepareFormAtPortal(e *plugins.ObjectInteractionEvent) {
	if e == nil || e.Player == nil || e.Handled || !inLobbyBounds(e.Location) {
		return
	}
	if requested, ok := lobbyPortals[e.ObjectID]; ok {
		s.prepareWaitingForm(e.Player, godKeyForTeam(requested))
	}
}

// prepareWaitingForm checks worn equipment for an opposing
// god's item (cache params 40/41/42) and records the form
// to apply on waiting-room entry.
func (s *state) prepareWaitingForm(p *game.Player, portalGod string) {
	if p == nil {
		return
	}
	sup := s.sup()
	sup.mu.Lock()
	delete(sup.pendingForm, p)
	sup.mu.Unlock()
	if _, ok := godFormByKey(portalGod); !ok {
		return
	}
	defs := sup.defs
	if defs == nil {
		return
	}
	for slot, item := range p.Equipment().Items() {
		if item.ID() <= 0 || item.Amount() <= 0 {
			continue
		}
		cached := defs.GetItem(item.ID())
		if cached == nil || cached.WearPos != slot ||
			cached.NoteTemplate >= 0 || cached.PlaceholderTemplate >= 0 {
			continue
		}
		for _, form := range godForms {
			if form.key == portalGod {
				continue
			}
			if value, ok := cache.ParamInt(cached.Params, form.param); ok && value == 1 {
				sup.mu.Lock()
				sup.pendingForm[p] = portalGod
				sup.mu.Unlock()
				return
			}
		}
	}
}

// processWaitingForm applies the pending form once the
// player is queued and clears it once they are not.
func (s *state) processWaitingForm(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	_, waiting := s.waiting[p]
	s.mu.Unlock()
	if waiting {
		s.applyWaitingForm(p)
	} else if s.isWaitingTransformed(p) {
		s.clearWaitingForm(p)
	}
}

// applyWaitingForm transforms the player into the portal
// god's animal and hides the action tabs.
func (s *state) applyWaitingForm(p *game.Player) {
	sup := s.sup()
	sup.mu.Lock()
	god, pending := sup.pendingForm[p]
	delete(sup.pendingForm, p)
	sup.mu.Unlock()
	if !pending {
		return
	}
	form, ok := godFormByKey(god)
	if !ok || sup.defs == nil {
		return
	}
	npcID, ok, err := sup.defs.GetNpcId(form.gameval)
	if err != nil || !ok {
		return
	}
	sup.mu.Lock()
	sup.transformed[p] = true
	sup.mu.Unlock()
	p.SetNpcTransformationID(npcID)
	if snd := suppliesSenderOf(p); snd != nil {
		for _, tab := range waitingFormHiddenTabs {
			snd.CloseSubInterface((waitingFormToplevel << 16) | tab[0])
		}
	}
	article := "a"
	if form.name == "imp" {
		article = "an"
	}
	p.SendMessage("You have been turned into " + article + " " + form.name +
		" for wearing an item of another god.")
}

// clearWaitingForm restores the player and their tabs.
func (s *state) clearWaitingForm(p *game.Player) {
	if p == nil {
		return
	}
	sup := s.sup()
	sup.mu.Lock()
	delete(sup.pendingForm, p)
	wasTransformed := sup.transformed[p]
	delete(sup.transformed, p)
	sup.mu.Unlock()
	if !wasTransformed {
		return
	}
	p.SetNpcTransformationID(-1)
	snd := suppliesSenderOf(p)
	for _, tab := range waitingFormHiddenTabs {
		child, group := tab[0], tab[1]
		switch child {
		case 76:
			game.AssignWeaponInterface(p)
		case 81:
			// Quick-prayer setup "done" (group 77, child 5).
			game.HandleQuickPrayerWidgetAction(p, 77, 5, 1, 0, false)
		case 82:
			if snd != nil {
				snd.SendTabInterface(6, p.Spellbook().InterfaceID())
			}
		default:
			if snd != nil {
				snd.SendTabInterface(child, group)
				snd.SendGameframeTabSetup(group)
			}
			s.emitEvent("gameframe:tab-mounted", map[string]any{
				"player": p, "group": group,
			})
		}
	}
	p.Equipment().RefreshItems()
	p.Inventory().RefreshItems()
}

func (s *state) isWaitingTransformed(p *game.Player) bool {
	if p == nil {
		return false
	}
	sup := s.sup()
	sup.mu.Lock()
	defer sup.mu.Unlock()
	return sup.transformed[p]
}

// refuseTransformedActivity is the equip/unequip/use/eat/
// drink refusal; the "bonus" use action stays allowed.
func (s *state) refuseTransformedActivity(p *game.Player, action string, allow **bool) {
	if action == "bonus" || !s.isWaitingTransformed(p) {
		return
	}
	*allow = plugins.BoolPtr(false)
	p.SendMessage(waitingFormMessage)
}

// refuseTransformedObject refuses object clicks while
// transformed, except the waiting-room exit portals.
func (s *state) refuseTransformedObject(e *plugins.ObjectInteractionEvent) {
	if e == nil || !s.isWaitingTransformed(e.Player) {
		return
	}
	if waitingExitIDs[e.ObjectID] {
		return
	}
	e.Handled = true
	e.Player.SendMessage(waitingFormMessage)
}

func (s *state) refuseTransformedButton(p *game.Player, buttonID int, handled *bool) {
	if !s.isWaitingTransformed(p) || !waitingFormHiddenGroups[buttonID>>16] {
		return
	}
	*handled = true
	p.SendMessage(waitingFormMessage)
}

// refuseTransformedWidgetAction covers the native prayer,
// combat and orb actions that run before the interface
// hooks (player:widget-action).
func (s *state) refuseTransformedWidgetAction(payload any) {
	event, ok := payload.(*plugins.WidgetActionEvent)
	if !ok || event == nil || !s.isWaitingTransformed(event.Player) {
		return
	}
	packet, ok := event.Packet.(protocol.WidgetAction)
	if !ok {
		if pointer, isPointer := event.Packet.(*protocol.WidgetAction); isPointer && pointer != nil {
			packet, ok = *pointer, true
		}
	}
	if !ok {
		return
	}
	if waitingFormHiddenGroups[packet.GroupID] || s.isBlockedOrb(int(packet.WidgetID)) {
		event.Handled = true
		event.Player.SendMessage(waitingFormMessage)
	}
}

func (s *state) isBlockedOrb(widgetID int) bool {
	defs := s.sup().defs
	if defs == nil {
		return false
	}
	for _, name := range waitingFormBlockedOrbs {
		if uid, ok, err := defs.GetComponentId(name); err == nil && ok && uid == widgetID {
			return true
		}
	}
	return false
}

// refuseTransformedVarp refuses the native combat varps
// (player:varp-transmit carries a map payload).
func (s *state) refuseTransformedVarp(payload any) {
	transmission, ok := payload.(map[string]any)
	if !ok {
		return
	}
	player, _ := transmission["player"].(*game.Player)
	varpID, _ := attrInt(transmission["varpId"])
	if !s.isWaitingTransformed(player) || !waitingFormCombatVarps[varpID] {
		return
	}
	transmission["handled"] = true
	player.SendMessage(waitingFormMessage)
}
