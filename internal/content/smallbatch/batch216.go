package smallbatch

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 216 gap fixes: owner cores that landed without
// answering, completing or processing.
//
//   - BarbarianTraining taught bare-handed fishing and bow
//     firemaking, but Fishing's fishing:barehand-unlocked
//     query had no answerer (barehand harpoon fishing stayed
//     locked) and Firemaking let anyone light logs with a
//     bow. The answerer lives here; the bow gate reads the
//     same lesson attribute Smithing/Herblore already read.
//   - RandomEvents spawned Genie, Sergeant Damien, Mime,
//     Rick Turpentine, the Mysterious Old Man and Evil Bob
//     with no Talk-to/Dismiss handlers: the active event
//     could only expire after ten minutes, never complete
//     or pay the shared reward core StrangePlant/DrJekyll
//     use. Maze/Pillory stay message-only cores.
//   - Sleeping Giants emits giants-foundry:process every
//     tick in the workshop and giants-foundry:leave on the
//     way out, but GiantsFoundry listened to neither: the
//     preform temperature was set to 50 at the crucible and
//     never moved, so the quality band and the tool-check
//     temperature term were always satisfied. The preform
//     now cools while worked, the lava pool heats it and
//     the waterfall cools it (post-quest; the quest's own
//     inspect clicks keep the tutorial), and working at
//     the right tool at the wrong temperature raises the
//     same tool-check as the wrong tool.

// barehandAnswer216 answers fishing:barehand-unlocked
// (typed BarehandUnlockedRequest or map): allowed once
// Otto's fishing lesson is learned.
func barehandAnswer216(payload any) {
	p := payloadPlayer197(payload)
	if p == nil {
		return
	}
	allowed := attrBool194(p, "barbarian-training:fishing")
	setPayloadField197(payload, "Allowed", allowed)
	if m, ok := payload.(map[string]any); ok {
		m["allowed"] = allowed
	}
}

func registerBarbarian216(api *plugins.Api) {
	api.OnCustomEvent("fishing:barehand-unlocked",
		barehandAnswer216)
}

// randomEventKind216 is the active-event kind a spawned
// random-event NPC completes, "" for NPCs with their own
// handlers (Strange plant, Dr Jekyll) or none.
func randomEventKind216(npc string) string {
	if npc == "" {
		return ""
	}
	for _, event := range randomEvents199 {
		if event.npc == npc && event.kind != "plant" &&
			event.kind != "jekyll" {
			return event.kind
		}
	}
	return ""
}

// completeRandom216 finishes the player's active random
// event of kind through the shared reward core (which
// emits random-events:completed, clearing the active
// flag). False when that kind is not the active event, so
// a stray NPC of the same name pays nothing.
func completeRandom216(p *game.Player, kind string) bool {
	if p == nil || kind == "" ||
		!attrBool194(p, "random-events:active") ||
		p.GetAttribute("random-events:active-kind") != kind {
		return false
	}
	randomEventReward196("RandomEvents", p, kind)
	// Phase 217: Mime/Drill Demon completions unlock
	// their emotes (emotes:unlock had no producer).
	unlockRandomEmote217(p, kind)
	return true
}

// dismissRandom216 clears the active event of kind with
// no reward.
func dismissRandom216(p *game.Player, kind string) bool {
	if p == nil || kind == "" ||
		!attrBool194(p, "random-events:active") ||
		p.GetAttribute("random-events:active-kind") != kind {
		return false
	}
	p.SetAttribute("random-events:active", false)
	return true
}

func registerRandom216(api *plugins.Api) {
	for _, event := range randomEvents199 {
		kind := randomEventKind216(event.npc)
		if kind == "" {
			continue
		}
		kind, name := kind, event.name
		api.OnNpcInteraction(event.npc,
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(ev *plugins.NpcInteractionEvent) bool {
					p := ev.Player
					if !completeRandom216(p, kind) {
						p.SendMessage(name +
							" has nothing for you right now.")
						return true
					}
					p.SendMessage("You complete the " +
						name + " random event.")
					if ev.NPC != nil {
						api.RemoveNpc(ev.NPC)
					}
					return true
				},
				"Dismiss": func(ev *plugins.NpcInteractionEvent) bool {
					if dismissRandom216(ev.Player, kind) {
						ev.Player.SendMessage(
							"You dismiss " + name + ".")
						if ev.NPC != nil {
							api.RemoveNpc(ev.NPC)
						}
					}
					return true
				},
			})
	}
}

// Foundry temperature: starts at 50 (in the 40-60 quality
// band), cools one point per ten workshop ticks, the lava
// pool and waterfall move it thirty points either way.
const (
	foundryTempAttr216  = "giants-foundry:temperature"
	foundryTicksAttr216 = "giants-foundry:process-ticks"
	foundryLava216      = 44631 // Sleeping Giants' lava pool
	foundryWaterfall216 = 44632 // Sleeping Giants' waterfall
)

// foundryProcess216 is one giants-foundry:process tick:
// a live preform cools slowly. Returns the temperature.
func foundryProcess216(p *game.Player) int {
	if p == nil {
		return 0
	}
	temp := attrInt194(p, foundryTempAttr216)
	if attrInt194(p, "giants-foundry:preform-tier") == 0 {
		return temp
	}
	ticks := attrInt194(p, foundryTicksAttr216) + 1
	if ticks >= 10 {
		ticks = 0
		if temp > 0 {
			temp--
			p.SetAttribute(foundryTempAttr216, temp)
		}
	}
	p.SetAttribute(foundryTicksAttr216, ticks)
	return temp
}

// foundryLeave216 is giants-foundry:leave: the cooling
// counter resets; the preform itself is kept.
func foundryLeave216(p *game.Player) {
	if p != nil {
		p.SetAttribute(foundryTicksAttr216, 0)
	}
}

// foundryHeat216 moves a live preform's temperature by
// delta, clamped to 0-100. False with no preform.
func foundryHeat216(p *game.Player, delta int) bool {
	if p == nil ||
		attrInt194(p, "giants-foundry:preform-tier") == 0 {
		return false
	}
	temp := attrInt194(p, foundryTempAttr216) + delta
	if temp < 0 {
		temp = 0
	}
	if temp > 100 {
		temp = 100
	}
	p.SetAttribute(foundryTempAttr216, temp)
	return true
}

func registerFoundry216(api *plugins.Api) {
	api.OnCustomEvent("giants-foundry:process",
		func(payload any) {
			foundryProcess216(payloadPlayer197(payload))
		})
	api.OnCustomEvent("giants-foundry:leave",
		func(payload any) {
			foundryLeave216(payloadPlayer197(payload))
		})
	// Lava heats, waterfall cools. Post-quest only: during
	// Sleeping Giants these clicks are the quest's inspect
	// dialogue, and the tutorial preform stays at 50.
	adjust := func(delta int, line string) plugins.ObjectInteractionHandler {
		return func(ev *plugins.ObjectInteractionEvent) bool {
			p := ev.Player
			if p == nil || !questAsk194("GiantsFoundry", p,
				"quest:is-complete", "sleeping_giants") {
				return false
			}
			if !foundryHeat216(p, delta) {
				p.SendMessage("You have no preform to work.")
				return true
			}
			p.SendMessage(line)
			return true
		}
	}
	api.OnObjectFirstClick([]int{foundryLava216},
		adjust(30, "You heat the preform in the lava pool."))
	api.OnObjectFirstClick([]int{foundryWaterfall216},
		adjust(-30, "You cool the preform under the waterfall."))
}
