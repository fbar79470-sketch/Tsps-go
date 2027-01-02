package ectofuntus

// Phase 239 gap fix: Ectofuntus scoreboard.
//
// Unclaimed ecto-tokens were zeroed when a ghost disciple
// handed them over, with no scoreboard and no lifetime
// record of tokens earned or worships performed.
// ::ecto / ectofuntus:scoreboard now report the standing,
// and every worship counts its tokens and itself into
// persisted lifetime totals claiming cannot erase.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	tokensEarnedAttr239 = "ectofuntus:tokens-earned"
	worshipsAttr239     = "ectofuntus:worships"
)

// noteWorship239 records one worship: its tokens join the
// lifetime earned total and the worship count rises. No
// such counters existed before.
func noteWorship239(p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(tokensEarnedAttr239,
		attrNumber(p, tokensEarnedAttr239)+tokensPerWorship)
	p.SetAttribute(worshipsAttr239,
		attrNumber(p, worshipsAttr239)+1)
}

// scoreboard239 is the scoreboard snapshot: unclaimed
// tokens and their cap, lifetime tokens earned, worships,
// and the grinder's status and bone. Read-only.
func (e *ectofuntus) scoreboard239(p *game.Player) map[string]any {
	board := map[string]any{
		"tokens": 0, "tokensCap": maxUnclaimedTokens,
		"tokensEarned": 0, "worships": 0,
		"grinderStatus": GrinderEmpty, "grinderBone": 0,
	}
	if p == nil {
		return board
	}
	board["tokens"] = e.tokens(p)
	board["tokensEarned"] = attrNumber(p, tokensEarnedAttr239)
	board["worships"] = attrNumber(p, worshipsAttr239)
	board["grinderStatus"] = e.grinderStatus(p)
	board["grinderBone"] = e.grinderBone(p)
	return board
}

// scoreboardLine239 renders the scoreboard.
func (e *ectofuntus) scoreboardLine239(p *game.Player) string {
	board := e.scoreboard239(p)
	line := fmt.Sprintf(
		"Ectofuntus: %d unclaimed ecto-token(s) of %d, "+
			"%d earned lifetime over %d worship(s).",
		board["tokens"], board["tokensCap"],
		board["tokensEarned"], board["worships"])
	switch board["grinderStatus"] {
	case GrinderHopper:
		line += " The grinder hopper holds bones."
	case GrinderBin:
		line += " Crushed bones wait in the grinder bin."
	}
	return line
}

func (e *ectofuntus) registerScoreboard239(api *plugins.Api) {
	api.PersistAttribute(tokensEarnedAttr239, 0)
	api.PersistAttribute(worshipsAttr239, 0)
	api.RegisterCommand("ecto",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				e.scoreboardLine239(event.Player))
			return true
		}, game.RightsNone, "Ectofuntus scoreboard")
	// ectofuntus:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("ectofuntus:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range e.scoreboard239(p) {
				req[key] = value
			}
		})
}
