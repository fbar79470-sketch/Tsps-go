package plugins

import (
	"osrs-go-server/internal/game"
)

// worldplayers.go — the world-players broadcast seam
// (Phase 188 gap fix, docs/SEAMS.md known limits): content
// that must reach nearby viewers (AttackDummies' defend
// animation, upstream viewers within 15 tiles) had no way
// to list the world's players. The coordinator installs
// the source from the world player list
// (Hub.SetWorldPlayersSource, cmd/server/pluginwiring.go);
// Api.WorldPlayers snapshots it. Nil source yields nil.

// SetWorldPlayersSource installs the world player list
// source. Nil clears it. No-op on a nil Hub.
func (h *Hub) SetWorldPlayersSource(fn func() []*game.Player) {
	if h == nil {
		return
	}
	h.worldPlayersSource = fn
}

// WorldPlayers returns a snapshot of the world's players,
// or nil when no source is installed.
func (a *Api) WorldPlayers() []*game.Player {
	if a == nil || a.hub == nil || a.hub.worldPlayersSource == nil {
		return nil
	}
	return a.hub.worldPlayersSource()
}

// SetWorldNPCsSource installs the world NPC list source
// (Phase 189 gap fix: WineOfZamorak guards and
// Retribution NPC targets read only Player.LocalNPCs).
// Nil clears it. No-op on a nil Hub.
func (h *Hub) SetWorldNPCsSource(fn func() []*game.NPC) {
	if h == nil {
		return
	}
	h.worldNPCsSource = fn
}

// WorldNPCs returns a snapshot of the world's NPCs, or
// nil when no source is installed.
func (a *Api) WorldNPCs() []*game.NPC {
	if a == nil || a.hub == nil || a.hub.worldNPCsSource == nil {
		return nil
	}
	return a.hub.worldNPCsSource()
}
