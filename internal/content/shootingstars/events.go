// Cross-plugin custom-event payloads this plugin owns:
// "shooting-stars:current" (Common.locateStar),
// "shooting-stars:forecast" (Landing.forecast),
// "random-events:eligibility" (Common.denyRandomEvents)
// and "shooting-stars:landed" (Star.land). TS emits plain
// objects that listeners mutate in place; the Go forms are
// pointers to structs so a listener can answer by writing
// the field. The forecast and current/eligibility
// answerers also accept the map[string]any form other Go
// content emits (Construction's telescope emits the
// forecast as a map — study.go), answering by writing the
// map keys (the farming guild listener tolerance).
package shootingstars

import (
	"osrs-go-server/internal/game"
)

// CurrentRequest is the "shooting-stars:current" payload
// (Common.locateStar): the answerer sets Tile to a tile
// beside the landed star ([x-1, y, z]; the star's x,y is
// the south-west of its 2x2 footprint), or leaves it nil
// while no star is down.
type CurrentRequest struct {
	Player *game.Player
	Tile   *[3]int
}

// ForecastRequest is the "shooting-stars:forecast"
// payload (Landing.forecast): the answerer sets Region to
// the next landing's region and Minutes to the minutes
// until it lands.
type ForecastRequest struct {
	Player  *game.Player
	Region  string
	Minutes float64
}

// EligibilityRequest is the "random-events:eligibility"
// payload (Common.denyRandomEvents): the answerer sets
// Allowed false for a player standing near a landed star.
// Kind/Following ride along unanswered (TS's random-event
// request shape); no random-event system exists in Go to
// emit it yet, so the denial registers ahead of its
// consumer, exactly as TS registers it ahead of random
// events' own checks.
type EligibilityRequest struct {
	Player    *game.Player
	Kind      string
	Following bool
	Allowed   *bool
}

// landedEvent is the "shooting-stars:landed" payload
// (Star.land: { star }): the noticeboard's landed
// listener is its only consumer, so the payload stays
// package-private.
type landedEvent struct {
	star *starState
}

// eventPlayer reads the player out of a custom-event
// payload: this package's request structs, or a map
// carrying a "player" entry (the cross-slice tolerance).
func eventPlayer(payload any) *game.Player {
	switch request := payload.(type) {
	case *CurrentRequest:
		if request != nil {
			return request.Player
		}
	case *ForecastRequest:
		if request != nil {
			return request.Player
		}
	case *EligibilityRequest:
		if request != nil {
			return request.Player
		}
	case map[string]any:
		player, _ := request["player"].(*game.Player)
		return player
	}
	return nil
}
