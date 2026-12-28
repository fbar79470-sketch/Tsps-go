package areas

import (
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// McGruborsWood.plugin.js: the main gate (52/53 at
// 2649-2650,3470,0) stays locked — the wood is entered by the
// loose railing or fairy ring. Approaching from outside
// (y < 3470) starts the Forester's (4076) refusal dialogue.
var mcGruborGateTiles = map[game.Location]bool{
	{X: 2649, Y: 3470, Z: 0}: true,
	{X: 2650, Y: 3470, Z: 0}: true,
}

const (
	mcGruborGateA     = 52
	mcGruborGateB     = 53
	mcGruborForester  = 4076
	mcGruborEntranceY = 3470
	mcGruborVariant   = "standard-dialogue-when-attempting-to-enter-mcgrubor-s-wood"
)

func (s *state) mcGruborGuardGate(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	if request.ObjectID != mcGruborGateA && request.ObjectID != mcGruborGateB {
		return
	}
	if !mcGruborGateTiles[request.Location] {
		return
	}
	request.Handled = true
	if request.Player.Location().Y < mcGruborEntranceY {
		s.emitEvent(plugins.NpcDialogueStartEventName, &game.StartNamedRequest{
			Player:         request.Player,
			NPCID:          mcGruborForester,
			HasNPCID:       true,
			DefinitionName: "Forester",
			Variant:        mcGruborVariant,
			HasVariant:     true,
		})
	}
}

// McGruborsWoodPlugin is the registered plugin value.
var McGruborsWoodPlugin = plugins.Plugin{
	Name:        "McGruborsWood",
	Description: "Keeps McGrubor's Wood's main gate locked, so the wood is entered by the loose railing or a fairy ring.",
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnCustomEvent("door:toggle", shared.mcGruborGuardGate)
	},
}
