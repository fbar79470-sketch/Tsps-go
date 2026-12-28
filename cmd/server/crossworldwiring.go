package main

import (
	"log"

	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/socialbus"
)

// Phase 180 cross-world social wiring: when this world shares
// central saves (save service or shared directory), install the
// matching social bus so presence/PM/friends-chat cross worlds,
// plus the ::worlds/::hop legs. Single-world (no central
// backend) installs nothing and behavior is unchanged.
func installCrossWorldWiring(mw *multiworldConfig, adapter *worldAdapter, logger *log.Logger) {
	if mw == nil || adapter == nil {
		return
	}
	worldID := mw.self.ID
	if worldID <= 0 {
		worldID = 1
	}
	var bus socialbus.Bus
	switch {
	case mw.saveClient != nil:
		bus = mw.saveClient.SocialBus(worldID)
	case mw.sharedDir != "":
		bus = socialbus.NewFileBus(mw.sharedDir, worldID)
	default:
		return
	}
	worlds := func() []interfaces.HopWorld {
		if mw.worlds == nil {
			return nil
		}
		statuses := mw.statuses()
		out := make([]interfaces.HopWorld, 0, len(statuses))
		for _, status := range statuses {
			out = append(out, interfaces.HopWorld{
				ID:          status.World.ID,
				Name:        status.World.Name,
				Host:        status.World.Host,
				GamePort:    status.World.GamePort,
				GatewayPort: status.World.GatewayPort,
				Players:     status.Players,
				Online:      status.Online,
			})
		}
		return out
	}
	hop := func(p *game.Player, world interfaces.HopWorld) bool {
		if p == nil {
			return false
		}
		// Clean logout: disconnect save + lease release run on
		// the normal removal path, so the player can log
		// straight into the target world. Combat logout delay
		// is the world's QueueLogout semantics, as with the
		// logout button.
		adapter.QueueLogout(p.Index)
		return true
	}
	interfaces.SetCrossWorld(bus, worldID, worlds, hop)
	if logger != nil {
		logger.Printf("[multiworld] cross-world social on (world %d)", worldID)
	}
}
