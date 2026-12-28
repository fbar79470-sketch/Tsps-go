// The Ectofuntus custom events (Ectofuntus.plugin.js
// units' emitCustomEvent payloads, in the Go typed-payload
// shape of the prayer events precedent).
package ectofuntus

import "osrs-go-server/internal/game"

// WorshippedEventName is the "ectofuntus:worshipped"
// custom event (Worship.Ectofuntus.js worship: { player,
// itemId } — a worship made, with that bonemeal). No Go
// consumer yet; emitted anyway, as TS emits it.
const WorshippedEventName = "ectofuntus:worshipped"

// WorshippedEvent is the ectofuntus:worshipped payload.
type WorshippedEvent struct {
	Player *game.Player
	// ItemID is the bonemeal pot item id worshipped with.
	ItemID int
}

// EctophialArrivedEventName is the "ectophial:arrived"
// custom event (Ectophial.Ectofuntus.js pour: { player } —
// the pour landed the player by the Ectofuntus). No Go
// consumer yet; emitted anyway, as TS emits it.
const EctophialArrivedEventName = "ectophial:arrived"

// EctophialArrivedEvent is the ectophial:arrived payload.
type EctophialArrivedEvent struct {
	Player *game.Player
}

// DiaryCompleteEventName is the "diary:is-complete" query
// (Disciples.Ectofuntus.js hardDiaryDone: { player, diary,
// tier, complete: false }). No Go producer yet, so the
// query is unanswered and the bonecrusher variant is
// unreachable in production (fail-closed, as TS's
// complete:false default); SetDiaryIsComplete is the test
// seam (the herblore precedent).
const DiaryCompleteEventName = "diary:is-complete"

// DiaryCompleteRequest is the diary:is-complete payload: a
// producer answers by setting Answered and Complete.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
	Answered bool
}
