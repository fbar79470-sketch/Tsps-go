package plugins

import (
	"osrs-go-server/internal/game"
)

// aggression.go — the onNpcAggressionTolerance hub family
// (Phase 188 gap fix): TS emitNpcAggressionTolerance is a
// first-answer gate (PluginManager.ts:1878-1899; gates.go)
// asking whether an NPC stays aggressive towards a player
// despite the ten-minute tolerance. The emit site is the
// aggression pass (game/npc_aggression.go) through the
// game-side Hooks.OnNpcAggressionTolerance seam, wired in
// cmd/server/combatwiring.go. Before this phase the seam
// stayed nil ("onNpcAggressionTolerance has no hub surface
// yet", game/player.go), so AggressionToggle could not
// land.

// NpcAggressionToleranceEvent is the payload of the
// onNpcAggressionTolerance hooks: the player, the NPC, and
// the override answer. Override is a *bool: nil is TS null
// (undecided), true keeps the NPC aggressive, false lets
// tolerance apply. A hook sets it through BoolPtr.
type NpcAggressionToleranceEvent struct {
	Player   *game.Player
	NPC      *game.NPC
	Override *bool
}

// OnNpcAggressionTolerance registers a tolerance hook,
// mirroring onNpcAggressionTolerance. Hooks run in
// registration order through the first-answer gate
// (EmitNpcAggressionTolerance): the first non-null answer
// wins and later hooks never run. A nil handler is
// ignored; an event without a player never reaches the
// handler.
func (a *Api) OnNpcAggressionTolerance(handler func(*NpcAggressionToleranceEvent)) {
	if handler == nil {
		return
	}
	if !a.canRegister("onNpcAggressionTolerance") {
		return
	}
	a.hub.hooks.addNpcAggressionTolerance(hookEntry[*NpcAggressionToleranceEvent]{pluginName: a.name, handler: func(event *NpcAggressionToleranceEvent) {
		if event == nil || event.Player == nil {
			return
		}
		handler(event)
	}})
}

// EmitNpcAggressionTolerance runs the hooks in
// registration order through the first-answer gate and
// returns the first non-null answer: true keeps the NPC
// aggressive, false lets tolerance apply, nil is no
// opinion. A nil Hub or registry returns nil.
func (h *Hub) EmitNpcAggressionTolerance(player *game.Player, npc *game.NPC) *bool {
	if h == nil || h.hooks == nil {
		return nil
	}
	event := &NpcAggressionToleranceEvent{Player: player, NPC: npc}
	return runFirstAnswerGate(h.Logger(), "npc_aggression_tolerance", h.hooks.snapshotNpcAggressionTolerance(), event,
		func(e *NpcAggressionToleranceEvent) *bool { return e.Override })
}

func (r *hookRegistry) addNpcAggressionTolerance(e hookEntry[*NpcAggressionToleranceEvent]) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.npcAggressionTolerance = append(r.npcAggressionTolerance, e)
}

func (r *hookRegistry) snapshotNpcAggressionTolerance() []hookEntry[*NpcAggressionToleranceEvent] {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]hookEntry[*NpcAggressionToleranceEvent](nil), r.npcAggressionTolerance...)
}
