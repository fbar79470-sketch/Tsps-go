package main

import (
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// Ground-item-listener wiring: the cmd/server adapter between
// the ground-item listeners (internal/listeners), the plugin
// hub (internal/plugins), and the game ground-item type. The
// listeners never import the plugins package; the hub never
// imports listener types; this package imports both, as the
// item-action-listener adapter does.
//
// The coordinator wires it in AddPlayer's Deps block, next to
// InstallItemActionListeners:
// InstallGroundItemListeners(&deps, a.plugins).
//
// A nil hub degrades each adapter to its documented no-op: the
// listener emits run their no-hooks defaults.

// GroundItemHooks adapts the hub's ground-item emits to
// listeners.GroundItemHooks. A nil hub yields the zero value:
// every emit degrades to its no-hooks default. The listener
// event struct and the hub event struct share the same fields,
// so the translation is a field copy; the Handled claim is
// written back onto the listener event.
func GroundItemHooks(hub *plugins.Hub) listeners.GroundItemHooks {
	if hub == nil {
		return listeners.GroundItemHooks{}
	}
	return listeners.GroundItemHooks{
		EmitGroundItemPickup: func(ev *listeners.GroundItemPickupEvent) bool {
			hubEv := &plugins.GroundItemPickupEvent{
				Player:       ev.Player,
				GroundItem:   ev.GroundItem,
				GroundItemID: ev.GroundItemID,
				ClickType:    ev.ClickType,
				Location:     ev.Location,
				Handled:      ev.Handled,
			}
			handled := hub.EmitGroundItemPickup(hubEv)
			ev.Handled = hubEv.Handled
			return handled
		},
		EmitGroundItemClick: func(ev *listeners.GroundItemClickEvent) bool {
			hubEv := &plugins.GroundItemClickEvent{
				Player:       ev.Player,
				GroundItem:   ev.GroundItem,
				GroundItemID: ev.GroundItemID,
				ClickType:    ev.ClickType,
				Location:     ev.Location,
				Handled:      ev.Handled,
			}
			handled := hub.EmitGroundItemClick(hubEv)
			ev.Handled = hubEv.Handled
			return handled
		},
	}
}

// InstallGroundItemListeners fills the ground-item seams on
// deps: the hub hook adapters. A nil deps is a no-op; a nil hub
// yields the zero (no-hooks) hook set. The coordinator calls it
// once per entering player, in AddPlayer's Deps block.
func InstallGroundItemListeners(deps *listeners.Deps, hub *plugins.Hub) {
	if deps == nil {
		return
	}
	deps.GroundItemHooks = GroundItemHooks(hub)
}
