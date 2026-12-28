package agility

import (
	"osrs-go-server/internal/game"
)

// events.go — the custom-event payloads the Agility entry plugin
// emits and answers (Agility.plugin.js register + emit sites).
// Every emit is a no-op with no listeners (Hub.EmitCustomEvent
// with no subscribers is a silent no-op); every answer defaults
// to the TS no-answer value, so unknown quests/diaries are no
// bar and unknown greegree forms read as human.

const (
	// LapRewardEventName is "agility:lap-reward"
	// (Agility.plugin.js:313): content may change what a lap
	// counts for and pays. Count and XP are mutable.
	LapRewardEventName = "agility:lap-reward"
	// LapEventName is "agility:lap" (Agility.plugin.js:341).
	LapEventName = "agility:lap"
	// SuccessEventName is "agility:success"
	// (Agility.plugin.js:343): the giant squirrel rolls once
	// per completed course.
	SuccessEventName = "agility:success"
	// MarkChanceEventName is "agility:mark-chance"
	// (Agility.plugin.js:414): content may set the lap's mark
	// chance. Chance is mutable.
	MarkChanceEventName = "agility:mark-chance"
	// MarkEventName is "agility:mark" (Agility.plugin.js:425):
	// content may add to what spawns with the mark. Items is
	// mutable.
	MarkEventName = "agility:mark"
	// MinigamePointsEventName is "minigame:points"
	// (Agility.plugin.js:422).
	MinigamePointsEventName = "minigame:points"
	// MarkTakenEventName is "agility:mark-taken"
	// (Agility.plugin.js:450): content may make the find finish
	// the lap, paid as the last obstacle would, with Items.
	MarkTakenEventName = "agility:mark-taken"
	// CourseFindTakenEventName is "agility:course-find-taken"
	// (Agility.plugin.js:468): the Colossal Wyrm courses'
	// termites.
	CourseFindTakenEventName = "agility:course-find-taken"
	// CourseItemEventName is "agility:course-item"
	// (Agility.plugin.js:493): content may change the amount
	// first. Amount is mutable.
	CourseItemEventName = "agility:course-item"
	// ObstacleStartEventName is "agility:obstacle-start"
	// (Agility.plugin.js:671).
	ObstacleStartEventName = "agility:obstacle-start"
	// ObstacleEventName is "agility:obstacle"
	// (Agility.plugin.js:685).
	ObstacleEventName = "agility:obstacle"
	// YanilleGrappleEventName is "agility:yanille-grapple"
	// (Agility.plugin.js:704).
	YanilleGrappleEventName = "agility:yanille-grapple"
	// RollEventName is "agility:roll" (Agility.plugin.js:652):
	// content may make the roll succeed; a forced failure
	// stays one (no emit). Success is mutable.
	RollEventName = "agility:roll"
	// LootTrackerAddEventName is "loot-tracker:add"
	// (Agility.plugin.js:338).
	LootTrackerAddEventName = "loot-tracker:add"
	// DiaryTaskEventName is "diary:task"
	// (Agility.plugin.js:327).
	DiaryTaskEventName = "diary:task"
	// DiaryCompleteEventName is "diary:is-complete"
	// (Agility.plugin.js:401): the handler sets Complete true
	// when the tier is done.
	DiaryCompleteEventName = "diary:is-complete"
	// QuestCompleteEventName is "quest:is-complete" and
	// QuestStartedEventName is "quest:is-started"
	// (Agility.plugin.js:626-629): the handler sets the
	// matching pointer; nil means unknown (no bar).
	QuestCompleteEventName = "quest:is-complete"
	QuestStartedEventName  = "quest:is-started"
	// SlayerTaskEventName is "slayer:current-task"
	// (Agility.plugin.js:640): the handler sets Task to the
	// current task's name; nil means none.
	SlayerTaskEventName = "slayer:current-task"
	// CollectionLogObtainEventName is "collection-log:obtain"
	// (Agility.plugin.js:465).
	CollectionLogObtainEventName = "collection-log:obtain"
	// GroundItemsTakenEventName is "ground-items:taken"
	// (ItemOnGroundManager.ts:369-374): fired after a transfer
	// credits the inventory.
	GroundItemsTakenEventName = "ground-items:taken"
	// LaddersClimbEventName is "ladders:climb"
	// (Agility.plugin.js:829).
	LaddersClimbEventName = "ladders:climb"
)

// LapRewardRequest is the "agility:lap-reward" payload
// (Agility.plugin.js:312): Count laps and XP tenths paid for
// the lap; both mutable by listeners.
type LapRewardRequest struct {
	Player *game.Player
	Course string
	Count  int
	XP     int // tenths
}

// LapEvent is the "agility:lap" payload
// (Agility.plugin.js:341).
type LapEvent struct {
	Player *game.Player
	Course string
	Laps   int
	Count  int
}

// SuccessEvent is the "agility:success" payload
// (Agility.plugin.js:343): the pet roll for a completed lap.
type SuccessEvent struct {
	Player  *game.Player
	Skill   int // game.SkillAgility
	PetBase int
}

// MarkChanceRequest is the "agility:mark-chance" payload
// (Agility.plugin.js:413): the lap's mark chance, mutable.
type MarkChanceRequest struct {
	Player *game.Player
	Course string
	Chance float64
}

// MarkSpawnRequest is the "agility:mark" payload
// (Agility.plugin.js:424): what spawns with the mark, mutable.
// Items are [itemID, amount] pairs.
type MarkSpawnRequest struct {
	Player   *game.Player
	Location game.Location
	Items    [][2]int
}

// MinigamePointsRequest is the "minigame:points" payload
// (Agility.plugin.js:421).
type MinigamePointsRequest struct {
	Player   *game.Player
	Minigame string
	Points   int
}

// MarkTakenRequest is the "agility:mark-taken" payload
// (Agility.plugin.js:478): content sets CompletesLap and the
// items the find pays with.
type MarkTakenRequest struct {
	Player       *game.Player
	Course       string
	CompletesLap bool
	Items        [][2]int
}

// CourseFindTakenEvent is the "agility:course-find-taken"
// payload (Agility.plugin.js:470).
type CourseFindTakenEvent struct {
	Player *game.Player
	Course string
}

// CourseItemRequest is the "agility:course-item" payload
// (Agility.plugin.js:494): the amount is mutable.
type CourseItemRequest struct {
	Player *game.Player
	Course string // "" when no course
	ItemID int
	Amount int
}

// ObstacleStartEvent is the "agility:obstacle-start" payload
// (Agility.plugin.js:671). Location is the object (or tile)
// the attempt started on.
type ObstacleStartEvent struct {
	Player   *game.Player
	ObjectID int
	Location game.Location
	Success  bool
}

// ObstacleEvent is the "agility:obstacle" payload
// (Agility.plugin.js:685): a completed successful obstacle.
// Shortcut is the shortcut's name ("" for a course obstacle);
// Method is set only when the chosen alternative has one.
type ObstacleEvent struct {
	Player   *game.Player
	ObjectID int
	Location game.Location
	Shortcut string
	Method   string
}

// YanilleGrappleEvent is the "agility:yanille-grapple" payload
// (Agility.plugin.js:704). Start is the player's tile at
// attempt start.
type YanilleGrappleEvent struct {
	Player   *game.Player
	ObjectID int
	Location game.Location
	Method   string
	Start    game.Location
}

// RollRequest is the "agility:roll" payload
// (Agility.plugin.js:651): content may make the roll succeed.
// Success is mutable; the emit is skipped for forced failures.
type RollRequest struct {
	Player   *game.Player
	ObjectID int
	Success  bool
}

// LootTrackerAddEvent is the "loot-tracker:add" payload
// (Agility.plugin.js:338): Source is the course's numeric
// loot source, Category is 5 for Agility.
type LootTrackerAddEvent struct {
	Player   *game.Player
	Source   int
	Category int
	Items    [][2]int
}

// DiaryTaskEvent is the "diary:task" payload
// (Agility.plugin.js:327): Diary and Task come from the
// course's "diary:task-id" string.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// DiaryCompleteRequest is the "diary:is-complete" payload
// (Agility.plugin.js:400): the handler sets Complete true
// when the tier is done; it starts false.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// QuestRequest is the "quest:is-complete" /
// "quest:is-started" payload (Agility.plugin.js:627): the
// quest runtime answers with Answered + the matching
// bool; unanswered means the quest is unknown, which is
// no bar (only an explicit false blocks). The shared
// shape (internal/game/quests.go).
type QuestRequest = game.QuestStateRequest

// SlayerTaskRequest is the "slayer:current-task" payload
// (Agility.plugin.js:641): the handler sets Task to the
// current task's name; nil means no task.
type SlayerTaskRequest struct {
	Player *game.Player
	Task   *string
}

// CollectionLogObtainEvent is the "collection-log:obtain"
// payload (Agility.plugin.js:465).
type CollectionLogObtainEvent struct {
	Player *game.Player
	ItemID int
	Amount int
}
