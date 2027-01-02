package smallbatch

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 215 gap fixes: quest seams whose owner core had
// landed without emitting or asking.
//
//   - Moons of Peril credited moon kills and opened the
//     lunar chest without asking moons-of-peril:can-enter
//     or emitting moons-of-peril:killed, which Perilous
//     Moons answers and counts.
//   - Giants' Foundry started swords without the
//     giants-foundry:mould-access ask Sleeping Giants
//     answers, and the preform could be worked at any
//     tool in any order (or handed in unworked) without
//     the giants-foundry:tool-check Kovac interrupts on.

// moonSlug215 is the moon name Perilous Moons reads on
// moons-of-peril:killed ("blood"/"blue"/"eclipse"), ""
// for anything else.
func moonSlug215(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "blood moon", "blood":
		return "blood"
	case "blue moon", "blue":
		return "blue"
	case "eclipse moon", "eclipse":
		return "eclipse"
	}
	return ""
}

// moonsKilled215 is the moons-of-peril:killed payload.
func moonsKilled215(p *game.Player, moon string) map[string]any {
	return map[string]any{
		"player": p,
		"moon":   moonSlug215(moon),
	}
}

// moonsCanEnter215 asks moons-of-peril:can-enter.
// Unanswered (no quest plugin) stays allowed, matching
// the core's previous behaviour; an explicit false
// refuses.
func moonsCanEnter215(api *plugins.Api, p *game.Player) bool {
	if api == nil || p == nil {
		return true
	}
	req := map[string]any{"player": p, "canEnter": true}
	api.EmitCustomEvent("moons-of-peril:can-enter", req)
	allowed, ok := req["canEnter"].(bool)
	return !ok || allowed
}

// Foundry tool order: trip hammer, grindstone, polishing
// wheel (the tool-check payload's tool indices).
var foundryTools215 = []string{
	"Trip hammer", "Grindstone", "Polishing wheel",
}

// foundryToolIndex215 is a tool's order index, -1 for
// anything else.
func foundryToolIndex215(tool string) int {
	for i, name := range foundryTools215 {
		if strings.EqualFold(name, tool) {
			return i
		}
	}
	return -1
}

// foundryTempOK215 is the working temperature band the
// quality score already rewards.
func foundryTempOK215(temperature int) bool {
	return temperature >= 40 && temperature <= 60
}

// foundryToolCheck215 is the giants-foundry:tool-check
// payload for working the preform at tool while stage
// (0 hammer, 1 grind, 2 polish) is required. Sleeping
// Giants sets stop during the tutorial.
func foundryToolCheck215(p *game.Player, tool, stage,
	temperature int) map[string]any {
	return map[string]any{
		"player":           p,
		"rightTool":        tool == stage,
		"rightTemperature": foundryTempOK215(temperature),
		"requiredTool":     stage,
		"tool":             tool,
		"temperature":      temperature,
		"minimum":          40,
		"stop":             false,
	}
}

// foundryMouldAccess215 asks giants-foundry:mould-access.
// Unanswered stays allowed; Sleeping Giants sets access
// false mid-quest before the mould briefing.
func foundryMouldAccess215(api *plugins.Api,
	p *game.Player) bool {
	if api == nil || p == nil {
		return true
	}
	req := map[string]any{
		"player": p, "access": true, "allowed": true,
	}
	api.EmitCustomEvent("giants-foundry:mould-access", req)
	allowed, ok := req["access"].(bool)
	return !ok || allowed
}
