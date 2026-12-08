package game

// The quest query payloads (Phase 68). Upstream, the three
// quest queries are plain event objects the quest runtime
// mutates (QuestRuntime.js registerQuestWidgets):
//
//   - "quest:is-complete" { player, key, complete }
//   - "quest:is-started"  { player, key, started }
//   - "quest:get-stage"   { player, key, stage }
//
// with `key` naming the quest (or, when absent, a fuzzy
// quest name). An unknown or unregistered quest leaves the
// event untouched, so each reader applies its own
// unanswered reading: plain-bool readers fail closed,
// tri-state readers (PrayerUnlocks' King's Ransom gate,
// Slayer's task gates, Agility's shortcut bars) read
// Answered and impose no requirement.
//
// Before Phase 68 every content area declared its own
// struct for these events; the shapes are merged here so
// the quest runtime answers one type per event. Content
// packages alias these types under their historical names.
// Construction's map payload (the literal TS shape) is
// answered by the runtime too.

// QuestStateRequest is the "quest:is-complete" /
// "quest:is-started" query. The runtime sets Answered and
// the matching boolean for a registered quest; an
// unregistered quest stays unanswered.
type QuestStateRequest struct {
	Player *Player
	// Key is the quest key ("dorics_quest") or, when the
	// emitter has no key, a quest name the runtime matches
	// fuzzily (questNamed). Emitters in Go always send a
	// key; the fuzzy path serves map payloads and future
	// name-based queries.
	Key string
	// Started answers "quest:is-started".
	Started bool
	// Complete answers "quest:is-complete".
	Complete bool
	// Answered reports whether a producer answered.
	Answered bool
}

// QuestStageRequest is the "quest:get-stage" query. The
// runtime sets Answered and Stage for a registered quest;
// an unregistered quest stays unanswered (Stage 0).
type QuestStageRequest struct {
	Player   *Player
	Key      string
	Stage    int
	Answered bool
}

// QuestStageChangedEvent is the "quest:stage-changed"
// payload (QuestRuntime.js setStage: { player, key,
// stage }).
type QuestStageChangedEvent struct {
	Player *Player
	Key    string
	Stage  int
}

// QuestCompletedEvent is the "quest:completed" payload
// (QuestRuntime.js complete: { player, key, quest }). The
// quest handle itself stays in the quests package; Key
// identifies it.
type QuestCompletedEvent struct {
	Player *Player
	Key    string
}
