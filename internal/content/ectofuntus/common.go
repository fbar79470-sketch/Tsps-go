// What the Ectofuntus units share: the saved state with
// the varbits that show it (Common.Ectofuntus.js).
package ectofuntus

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Persisted attribute keys (Common.Ectofuntus.js
// TOKENS_ATTRIBUTE / GRINDER_STATUS_ATTRIBUTE /
// GRINDER_BONE_ATTRIBUTE), each starting at 0 for a new
// player.
const (
	TokensAttribute        = "ectofuntus:tokens"
	GrinderStatusAttribute = "ectofuntus:grinder-status"
	GrinderBoneAttribute   = "ectofuntus:grinder-bone"
)

// Grinder statuses (ahoy_grinder_status): 0 empty, 1 bones
// in the hopper, 2 crushed bones in the bin.
const (
	GrinderEmpty  = 0
	GrinderHopper = 1
	GrinderBin    = 2
)

// attrNumber reads a numeric player attribute (Common
// number: Number(player.getAttribute(key)) || 0). A loaded
// value is float64 (the save JSON decoded to any); an
// in-memory value is int (the slayer attrInt precedent).
func attrNumber(player *game.Player, key string) int {
	if player == nil {
		return 0
	}
	switch v := player.GetAttribute(key).(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}

// tokens is the player's unclaimed ecto-token count.
func (e *ectofuntus) tokens(player *game.Player) int {
	return attrNumber(player, TokensAttribute)
}

// grinderStatus is the player's grinder status.
func (e *ectofuntus) grinderStatus(player *game.Player) int {
	return attrNumber(player, GrinderStatusAttribute)
}

// grinderBone is the bone item id in the player's grinder
// (0 when empty).
func (e *ectofuntus) grinderBone(player *game.Player) int {
	return attrNumber(player, GrinderBoneAttribute)
}

// sendTokens shows the unclaimed tokens in
// ahoy_ectotokens_base (6 bits) and ahoy_ectotokens_more
// (2 bits): they show up to 255 of the 1000 cap
// (Common.sendTokens).
func (e *ectofuntus) sendTokens(player *game.Player) {
	if player == nil || e.tables == nil {
		return
	}
	shown := min(e.tokens(player), 255)
	game.SendVarbit(player, e.tables.VarbitTokensBase, shown&63)
	game.SendVarbit(player, e.tables.VarbitTokensMore, shown>>6)
}

// setTokens stores the unclaimed token count and shows it.
func (e *ectofuntus) setTokens(player *game.Player, count int) {
	if player == nil {
		return
	}
	player.SetAttribute(TokensAttribute, count)
	e.sendTokens(player)
}

// sendGrinder shows the grinder status varbit.
func (e *ectofuntus) sendGrinder(player *game.Player) {
	if player == nil || e.tables == nil {
		return
	}
	game.SendVarbit(player, e.tables.VarbitGrinderStatus, e.grinderStatus(player))
}

// setGrinder stores the grinder status and its bone (the
// bone clears with the empty status) and shows the status.
func (e *ectofuntus) setGrinder(player *game.Player, status, boneID int) {
	if player == nil {
		return
	}
	player.SetAttribute(GrinderStatusAttribute, status)
	if status == GrinderEmpty {
		boneID = 0
	}
	player.SetAttribute(GrinderBoneAttribute, boneID)
	e.sendGrinder(player)
}

// restore is the login restore (Common.restore): the
// token and grinder varbits re-send from the saved state.
func (e *ectofuntus) restore(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	e.sendTokens(event.Player)
	e.sendGrinder(event.Player)
}
