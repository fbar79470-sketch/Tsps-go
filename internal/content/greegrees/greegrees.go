// Package greegrees is the Go port of the Greegrees
// plugin (server/plugins/items/Greegrees.plugin.js, 272
// lines): wielding a monkey greegree on Ape Atoll (or in
// Ardougne Zoo) transforms the player into that monkey
// form — appearance, graphic and sound, spellbook tab
// closed — and leaving the island wrenches it from your
// hand. Transformed players cannot attack and are not
// aggressed; zombie forms are walk-only. The form answers
// the "greegree:form" query and "greegree:wrench-off"
// forces the wrench.
//
// Named gaps: the transformed form's NPC stand/walk/run
// sequences are not yet read by player sync (the weapon
// fallback plays), and the worn-inventory-94 send for
// transformed players is not handled; both are engine
// seams named in PORT_STATUS.md.
package greegrees

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	formAttr          = "greegrees:form"
	transformGraphic  = 160
	transformHeight   = 124
	runVarp           = 173
	spellbookUID      = (161 << 16) | 82
	spellbookStoneUID = (161 << 16) | 65
	inventoryTab      = 3
	tabScript         = 915
	wrenchMessage     = "The Monkey Greegree wrenches itself from your hand as its power begins to fade..."
)

// FormEvent is the "greegree:form" query: Form answers
// the form key ("" = human).
type FormEvent struct {
	Player *game.Player
	Form   string
}

// WrenchEvent is the "greegree:wrench-off" request.
type WrenchEvent struct {
	Player *game.Player
}

type form struct {
	key      string
	npcID    int
	into     int
	out      int
	walkOnly bool
}

var forms = map[int]form{
	4031:  {key: "karamjan-monkey", npcID: 1469, into: 1677, out: 1681},
	4024:  {key: "small-ninja-monkey", npcID: 1462, into: 1671, out: 1683},
	4025:  {key: "medium-ninja-monkey", npcID: 1463, into: 1671, out: 1683},
	4026:  {key: "gorilla", npcID: 1464, into: 1676, out: 1674},
	4027:  {key: "bearded-gorilla", npcID: 1465, into: 1676, out: 1674},
	4028:  {key: "ancient-monkey", npcID: 1466, into: 1676, out: 1674},
	4029:  {key: "small-zombie-monkey", npcID: 1467, into: 1680, out: 1690, walkOnly: true},
	4030:  {key: "large-zombie-monkey", npcID: 1468, into: 1680, out: 1690, walkOnly: true},
	19525: {key: "kruk", npcID: 6804, into: 1676, out: 1674},
}

var formByKey = func() map[string]form {
	out := make(map[string]form, len(forms))
	for _, f := range forms {
		out[f.key] = f
	}
	return out
}()

// transformZones: Ape Atoll, its dungeons (all planes), the
// Ape Atoll course hole's Recipe for Disaster room and its
// hot-coal room (plane 0), Ardougne Zoo (plane 0). Go
// boundaries are per-plane, so the all-plane boxes expand
// over planes 0-3.
var transformZones = func() []game.Boundary {
	var zones []game.Boundary
	for plane := 0; plane <= 3; plane++ {
		zones = append(zones,
			game.NewBoundary(2688, 2815, 2688, 2815, plane),
			game.NewBoundary(2688, 2815, 9088, 9215, plane))
	}
	return append(zones,
		game.NewBoundary(3018, 3027, 5454, 5460, 0),
		game.NewBoundary(3054, 3069, 5478, 5491, 0),
		game.NewBoundary(2594, 2612, 3272, 3286, 0))
}()

// humanAggressiveNatives are the Ape Atoll natives aggressive
// to a human form (spider, scorpion, snake, jungle spider,
// monkey guards), by npc id.
var humanAggressiveNatives = map[int]bool{
	5238: true, 5242: true, 5243: true, 5244: true, 5275: true, 5276: true,
}

// inApeAtoll is the island and its dungeons (all planes), by
// the NPC's own location, so the zoo is unaffected.
func inApeAtoll(loc game.Location) bool {
	return loc.X >= 2688 && loc.X <= 2815 &&
		((loc.Y >= 2688 && loc.Y <= 2815) || (loc.Y >= 9088 && loc.Y <= 9215))
}

func (g *greegrees) questComplete(p *game.Player, key string) bool {
	if g.api == nil {
		return false
	}
	query := &game.QuestStateRequest{Player: p, Key: key}
	g.api.EmitCustomEvent("quest:is-complete", query)
	return query.Complete
}

func inTransformZone(loc game.Location) bool {
	for _, zone := range transformZones {
		if zone.Inside(loc) {
			return true
		}
	}
	return false
}

type sender interface {
	SendGraphic(id, height, delay, x, y, level int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendVarp(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendTabInterface(tabID, interfaceID int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type greegrees struct {
	api          *plugins.Api
	bootstrapped map[*game.Player]bool
}

var shared = &greegrees{bootstrapped: make(map[*game.Player]bool)}

func (g *greegrees) currentForm(p *game.Player) (form, bool) {
	key, _ := p.GetAttribute(formAttr).(string)
	f, ok := formByKey[key]
	return f, ok && key != ""
}

func (g *greegrees) wornGreegree(p *game.Player) (int, form, bool) {
	if p == nil || p.Equipment() == nil {
		return 0, form{}, false
	}
	weapon := p.Equipment().GetWeapon()
	f, ok := forms[weapon.ID()]
	return weapon.ID(), f, ok && weapon.Amount() > 0
}

// transform applies a form (or reverts with the zero
// form): appearance, graphic, sound, spellbook tab.
func (g *greegrees) transform(p *game.Player, f form, silent bool) {
	s := senderOf(p)
	at := p.Location()
	if f.key == "" {
		previous, _ := g.currentForm(p)
		if !silent {
			recordTransform250(p, previous, f)
		}
		p.SetAttribute(formAttr, "")
		p.SetNpcTransformationID(-1)
		if !silent && s != nil {
			s.SendGraphic(transformGraphic, transformHeight, 0, at.X, at.Y, at.Z)
			if previous.out != 0 {
				s.SendSoundEffect(previous.out, 1, 0, 255)
			}
			// Restore the spellbook tab interface.
			s.SendTabInterface(6, p.Spellbook().InterfaceID())
		}
		return
	}
	if !silent {
		previous, _ := g.currentForm(p)
		recordTransform250(p, previous, f)
	}
	p.SetAttribute(formAttr, f.key)
	p.SetNpcTransformationID(f.npcID)
	if silent || s == nil {
		return
	}
	s.SendGraphic(transformGraphic, transformHeight, 0, at.X, at.Y, at.Z)
	s.SendSoundEffect(f.into, 1, 0, 255)
	s.CloseSubInterface(spellbookUID)
	s.SendInterfaceFlagsRange(spellbookStoneUID, -1, -1, 0)
	s.SendClientScript(tabScript, game.ClientScriptInt(inventoryTab))
}

// sync reconciles the form with the worn greegree (the
// equipment:changed handler, after bootstrap).
func (g *greegrees) sync(p *game.Player) {
	if !g.bootstrapped[p] {
		return
	}
	_, worn, hasWorn := g.wornGreegree(p)
	current, hasCurrent := g.currentForm(p)
	switch {
	case hasWorn && inTransformZone(p.Location()):
		if !hasCurrent || current.key != worn.key {
			g.transform(p, worn, false)
		}
	case hasCurrent:
		g.transform(p, form{}, false)
	}
}

// wrenchOff unequips the greegree (inventory, else the
// floor) with the statement dialogue.
func (g *greegrees) wrenchOff(p *game.Player) {
	itemID, _, hasWorn := g.wornGreegree(p)
	if !hasWorn {
		if _, hasCurrent := g.currentForm(p); hasCurrent {
			g.transform(p, form{}, false)
		}
		return
	}
	bump250(p, wrenchesAttr250)
	p.Equipment().Set(game.WeaponSlot, game.Item{})
	if p.Inventory() != nil && !p.Inventory().IsFull() {
		p.Inventory().Adds(itemID, 1)
	} else if game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItem(itemID, 1), p.Location(), p)
	}
	g.transform(p, form{}, false)
	game.SendStatementDialogue(p, wrenchMessage, true)
}

func (g *greegrees) canEquip(event *plugins.CanEquipEvent) {
	f, ok := forms[event.Item.ID()]
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	deny := func(message string) {
		bump250(p, refusalsAttr250)
		allow := false
		event.Allow = &allow
		p.SendMessage(message)
	}
	if game.InCombat(&p.Mobile) {
		deny("You cannot use this whilst in combat.")
		return
	}
	if !inTransformZone(p.Location()) {
		deny(wrenchMessage)
		return
	}
	_ = f
}

func (g *greegrees) bootstrap(p *game.Player) {
	g.bootstrapped[p] = true
	_, worn, hasWorn := g.wornGreegree(p)
	switch {
	case hasWorn && !inTransformZone(p.Location()):
		g.wrenchOff(p)
	case hasWorn:
		g.transform(p, worn, true)
	default:
		if _, hasCurrent := g.currentForm(p); hasCurrent {
			g.transform(p, form{}, true)
		}
	}
}

func (g *greegrees) areaHooks() *game.Area {
	area := game.NewArea("GreegreeArea", transformZones)
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		p, ok := actor.(*game.Player)
		if !ok || logout || p == nil {
			return
		}
		if inTransformZone(p.Location()) {
			return
		}
		if _, _, hasWorn := g.wornGreegree(p); hasWorn {
			g.wrenchOff(p)
		} else if _, hasCurrent := g.currentForm(p); hasCurrent {
			g.transform(p, form{}, false)
		}
	}
	area.ProcessHook = func(actor game.AreaActor) {
		p, ok := actor.(*game.Player)
		if !ok || p == nil {
			return
		}
		if f, has := g.currentForm(p); has && f.walkOnly {
			p.SetRunning(false)
			if s := senderOf(p); s != nil {
				s.SendVarp(runVarp, 0)
			}
		}
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		p, ok := attacker.(*game.Player)
		if !ok || p == nil {
			return nil
		}
		if _, has := g.currentForm(p); has {
			p.SendMessage("You can't attack while you're a monkey.")
			allow := false
			return &allow
		}
		return nil
	}
	area.NpcAggressionHook = func(p *game.Player, npc *game.NPC) *bool {
		if _, has := g.currentForm(p); has {
			allow := false
			return &allow
		}
		// Human form on Ape Atoll: the natives the Wiki makes
		// aggressive towards a human (the data has most of
		// them passive) aggress until Monkey Madness II is
		// complete. The tolerance timer and range still apply.
		if npc != nil && humanAggressiveNatives[npc.ID] &&
			inApeAtoll(npc.Location()) && !g.questComplete(p, "monkey_madness_ii") {
			allow := true
			return &allow
		}
		return nil
	}
	return area
}

// Plugin is the registered Greegrees plugin.
var Plugin = plugins.Plugin{
	Name:        "Greegrees",
	Description: "Monkey greegrees: wield one on Ape Atoll to take monkey form; leaving wrenches it off.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(formAttr, "")
		shared.registerGreegreeScoreboard250(api)
		api.RegisterArea(shared.areaHooks())
		api.OnCanEquip(shared.canEquip)
		api.OnCustomEvent("equipment:changed", func(payload any) {
			switch event := payload.(type) {
			case *game.EquipmentChangedEvent:
				if event != nil && event.Player != nil {
					shared.sync(event.Player)
				}
			case map[string]any:
				if p, ok := event["player"].(*game.Player); ok {
					shared.sync(p)
				}
			}
		})
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			switch event := payload.(type) {
			case *game.Player:
				shared.bootstrap(event)
			case map[string]any:
				if p, ok := event["player"].(*game.Player); ok {
					shared.bootstrap(p)
				}
			}
		})
		api.OnCustomEvent("greegree:form", func(payload any) {
			if event, ok := payload.(*FormEvent); ok && event != nil &&
				event.Player != nil {
				if f, has := shared.currentForm(event.Player); has {
					event.Form = f.key
				}
			}
		})
		api.OnCustomEvent("greegree:wrench-off", func(payload any) {
			if event, ok := payload.(*WrenchEvent); ok && event != nil &&
				event.Player != nil {
				shared.wrenchOff(event.Player)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(shared.bootstrapped, event.Player)
			}
		})
	},
}

func init() { plugins.Register(Plugin) }
