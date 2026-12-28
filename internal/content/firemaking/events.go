package firemaking

import "osrs-go-server/internal/game"

// Custom-event payloads for the firemaking events this
// plugin emits and answers (Logs.Firemaking.js). The
// firemaking:log-xp / firemaking:xp-multiplier request types
// live in woodcutting (the querier owns them, the cooking /
// fishing precedent: the answerer type-asserts to the
// querier's types); the payloads below are the ones this
// plugin itself defines.

// CanLightRequest is the "firemaking:can-light" request
// (Logs.Firemaking.js:275-283): a place where fires can't
// be lit. No Go producer exists; Allowed starts true and
// the attempt proceeds.
type CanLightRequest struct {
	Player   *game.Player
	Location game.Location
	Allowed  bool
	Message  string
}

// LogsPerActionRequest is the "firemaking:logs-per-action"
// request (Logs.Firemaking.js:524-531): content may burn
// several logs in the one action. No Go producer exists;
// Amount starts 1.
type LogsPerActionRequest struct {
	Player *game.Player
	LogID  int
	Amount int
}

// LightRollRequest is the "firemaking:light-roll" request
// (Logs.Firemaking.js:695-697): content may make the roll
// succeed. No Go producer exists; Success starts as the
// computed roll (coloured logs always succeed).
type LightRollRequest struct {
	Player  *game.Player
	Success bool
}

// FiremakingSuccessPayload is the "firemaking:success" emit
// (Logs.Firemaking.js:160-165, 796-802): a log burned (or a
// mining helmet lit). ResultID / Activity are set only for
// the mining-helmet emit.
type FiremakingSuccessPayload struct {
	Player   *game.Player
	Skill    int
	ItemID   int
	Bow      bool
	ResultID int
	Activity string
}

// interactionClearedEvent is the "player:interaction-cleared"
// payload (the mining precedent: a local type carrying the
// player whose interaction cleared).
type interactionClearedEvent struct {
	Player *game.Player
}

// BarbarianPyreBuiltEventName is the custom-event name for
// a chewed-bones magic-log pyre boat built
// (BarbarianPyres.plugin.js:211). The Kandarin diary task
// consumes it upstream; no Go diary package answers yet,
// so the emit is inert until diaries land (the plan §1.2
// emit-anyway decision).
const BarbarianPyreBuiltEventName = "barbarian-pyre:built"

// BarbarianPyreBuiltPayload is the "barbarian-pyre:built"
// emit (BarbarianPyres.plugin.js:210-212): chewed bones
// placed on a magic-log pyre boat. LogsID is the magic
// logs id and BonesID the chewed bones id — the emit
// fires for that pair only.
type BarbarianPyreBuiltPayload struct {
	Player  *game.Player
	LogsID  int
	BonesID int
}
