package smallbatch

import (
	"reflect"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 205 gap fixes: dead actions whose owner core had
// landed without wiring the seam.
//
//   - Ironman answers ironman:open-setup (Tutorial
//     Island's Ironman dialogue option and skip-tutorial
//     offer) and ironman:mode in the typed shape
//     (Tutorial Island's query read mode "" forever, so
//     the skip offer never appeared).
//   - Pets answers pets:wily-cat-status /
//     -train-wily-cat / -naming-candidate (Ratcatchers).
//   - GiantsFoundry listens giants-foundry:
//     start-commission / -discard-preform (Sleeping
//     Giants' tutorial commission and Kovac's discard).

// --- Ironman --------------------------------------------------------------

// registerIronman205 wires the Phase 205 Ironman seams.
func registerIronman205(api *plugins.Api) {
	// Typed ironman:mode (map shape answered in batch194):
	// fill Mode and Label by reflection so the row type
	// stays the asker's.
	api.OnCustomEvent("ironman:mode", func(payload any) {
		if _, ok := payload.(map[string]any); ok {
			return
		}
		p := payloadPlayer197(payload)
		if p == nil {
			return
		}
		mode := ironmanMode194(p)
		setPayloadField197(payload, "Mode", mode)
		setPayloadField197(payload, "Label", ironmanModes194[mode].label)
	})
	// ironman:open-setup: the mode-choice prompt. Handled
	// is set only when the prompt actually opens; OnClosed
	// fires exactly once, on choose or decline, so the
	// tutorial can finish leaving.
	api.OnCustomEvent("ironman:open-setup", func(payload any) {
		p := payloadPlayer197(payload)
		if p == nil {
			return
		}
		if ironmanMode194(p) != "none" {
			// Already chosen: nothing to set up, but the
			// caller still waits on OnClosed.
			setPayloadField197(payload, "Handled", true)
			callOnClosed205(payload)
			return
		}
		closed := false
		finish := func() {
			if !closed {
				closed = true
				callOnClosed205(payload)
			}
		}
		pairs := []any{}
		for _, mode := range []string{"ironman", "ultimate", "hardcore",
			"group", "group-hardcore", "group-unranked"} {
			mode := mode
			pairs = append(pairs, ironmanModes194[mode].label, func() {
				setIronmanMode194(p, mode)
				p.SendMessage("Your account type is now: " +
					ironmanModes194[mode].label + ".")
				finish()
			})
		}
		pairs = append(pairs, "Not now", finish)
		if prompt194("Ironman", p, "Choose your account type", pairs...) {
			setPayloadField197(payload, "Handled", true)
			if m, ok := payload.(map[string]any); ok {
				m["handled"] = true
			}
		}
	})
}

// callOnClosed205 invokes the payload's OnClosed func
// field when it carries one.
func callOnClosed205(payload any) {
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	if f := v.FieldByName("OnClosed"); f.IsValid() &&
		f.Kind() == reflect.Func && !f.IsNil() {
		f.Call(nil)
	}
}

// --- Pets: wily cats ------------------------------------------------------

// Cat item ids (data/definitions/item-gameplay.json):
// kittens 1555-1560, cats 1561-1566, overgrown cats
// 1567-1572, wily cats 6555-6560 (same colour order),
// hellcat 7582, overgrown hellcat 7581, wily hellcat
// 7585.
var (
	overgrownCat205 = map[int]int{
		1567: 6555, 1568: 6556, 1569: 6557,
		1570: 6558, 1571: 6559, 1572: 6560, 7581: 7585,
	}
	wilyCat205 = map[int]bool{
		6555: true, 6556: true, 6557: true, 6558: true,
		6559: true, 6560: true, 7585: true,
	}
	heldCat205 = func() map[int]bool {
		cats := map[int]bool{7582: true, 7583: true}
		for id := 1555; id <= 1572; id++ {
			cats[id] = true
		}
		for id := range wilyCat205 {
			cats[id] = true
		}
		return cats
	}()
)

const wilyTrainedAttr205 = "pets:wily-trained"

// registerPets205 wires the Phase 205 Pets seams.
func registerPets205(api *plugins.Api) {
	api.PersistAttribute(wilyTrainedAttr205, false)
	// pets:wily-cat-status {player, overgrown, wily}:
	// Ratcatchers' Felkrash dialogue reads it.
	api.OnCustomEvent("pets:wily-cat-status", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		if p == nil {
			return
		}
		overgrown, wily := false, attrBool194(p, wilyTrainedAttr205)
		for id := range overgrownCat205 {
			if held194(p, id) > 0 {
				overgrown = true
			}
		}
		for id := range wilyCat205 {
			if held194(p, id) > 0 {
				wily = true
			}
		}
		m["overgrown"] = overgrown
		m["wily"] = wily
	})
	// pets:train-wily-cat {player, trained}: Felkrash
	// trains a held overgrown cat into its wily form.
	api.OnCustomEvent("pets:train-wily-cat", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		if p == nil {
			return
		}
		for overgrown, wily := range overgrownCat205 {
			if held194(p, overgrown) > 0 && take194(p, overgrown, 1) {
				give194(p, wily, 1)
				p.SetAttribute(wilyTrainedAttr205, true)
				m["trained"] = true
				return
			}
		}
		// A follower overgrown cat is not item-backed
		// here; the trained flag still records it.
		if npc, ok := p.GetAttribute("pets:current").(*game.NPC); ok &&
			npc != nil && npc.IsRegistered() {
			p.SetAttribute(wilyTrainedAttr205, true)
			m["trained"] = true
		}
	})
	// pets:naming-candidate {player, candidate}: a held
	// cat or a follower counts for Felkrash's naming.
	api.OnCustomEvent("pets:naming-candidate", func(payload any) {
		m, ok := payload.(map[string]any)
		if !ok {
			return
		}
		p, _ := m["player"].(*game.Player)
		if p == nil {
			return
		}
		for id := range heldCat205 {
			if held194(p, id) > 0 {
				m["candidate"] = id
				return
			}
		}
		if npc, ok := p.GetAttribute("pets:current").(*game.NPC); ok &&
			npc != nil && npc.IsRegistered() {
			m["candidate"] = npc.ID
		}
	})
}

// --- Giants' Foundry ------------------------------------------------------

// registerFoundry205 wires the Phase 205 foundry seams:
// Sleeping Giants' tutorial commission and discard.
func registerFoundry205(api *plugins.Api) {
	// giants-foundry:start-commission (typed quest
	// payload or map): seat a preform to work.
	api.OnCustomEvent("giants-foundry:start-commission", func(payload any) {
		p := payloadPlayer197(payload)
		if p == nil {
			return
		}
		p.SetAttribute("giants-foundry:commission", true)
		if attrInt194(p, "giants-foundry:preform-tier") == 0 {
			p.SetAttribute("giants-foundry:preform-tier", 1)
			p.SetAttribute("giants-foundry:temperature", 50)
			p.SetAttribute("giants-foundry:tool-stage", 0)
		}
		p.SendMessage("Kovac: Melt metal in the crucible, set a mould, " +
			"and work the preform at the tools.")
	})
	// giants-foundry:discard-preform: Kovac takes the
	// preform away.
	api.OnCustomEvent("giants-foundry:discard-preform", func(payload any) {
		p := payloadPlayer197(payload)
		if p == nil {
			return
		}
		p.SetAttribute("giants-foundry:preform-tier", 0)
		p.SetAttribute("giants-foundry:tool-stage", 0)
		p.SetAttribute("giants-foundry:commission", nil)
	})
}
