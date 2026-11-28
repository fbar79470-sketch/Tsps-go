// Custom events: the prayer:* family from Prayer.plugin.js
// and the altar/diary events from objects/Altars.plugin.js.
// Payload types are exported so later content (BoneAltars,
// the Catacombs, diary content) can construct and answer
// them; the prayer:bone-restore and prayer:buried shapes
// are the ones those consumers read.

package prayer

import "tsps-go/internal/game"

// Event names (Prayer.plugin.js register + Altars.plugin.js
// emit sites).
const (
	// BuryEventName is "prayer:bury" (Prayer.plugin.js:126):
	// a bone buried without the spade (the bonecrusher) or
	// ashes scattered (a league fragment).
	BuryEventName = "prayer:bury"
	// BoneEventName is "prayer:bone" (Prayer.plugin.js:137):
	// the bone's row for an item id, for content that gives
	// its own experience (altars).
	BoneEventName = "prayer:bone"
	// BoneRestoreEventName is "prayer:bone-restore"
	// (Prayer.plugin.js:98): asked after every burial; a
	// subscriber sets Restore once so two sources never stack.
	BoneRestoreEventName = "prayer:bone-restore"
	// BuriedEventName is "prayer:buried"
	// (Prayer.plugin.js:262): emitted on every hand burial.
	BuriedEventName = "prayer:buried"
	// DiaryTaskEventName is "diary:task" (Altars.plugin.js):
	// a diary task completed by praying at an altar. No Go
	// consumer exists yet; the events are emitted, not
	// answered, following the NpcDrops npc-drops:* precedent.
	DiaryTaskEventName = "diary:task"
	// AltarPrayedEventName is "altar:prayed"
	// (Altars.plugin.js:176).
	AltarPrayedEventName = "altar:prayed"
	// AltarsPrayedEventName is "altars:prayed"
	// (Altars.plugin.js:179).
	AltarsPrayedEventName = "altars:prayed"
	// PrayerRestoredAtAltarEventName is
	// "prayer:restored-at-altar" (Altars.plugin.js:183).
	PrayerRestoredAtAltarEventName = "prayer:restored-at-altar"
	// AltarNatureEventName is "altar:nature"
	// (Altars.plugin.js:278): Prayer restored below max at
	// the Nature Grotto altar.
	AltarNatureEventName = "altar:nature"
	// NatureQuestPrayerEventName is
	// "altar:nature-quest-prayer" (Altars.plugin.js:274): the
	// Nature Spirit quest's own prayer answer, asked before
	// the altar's own recharge.
	NatureQuestPrayerEventName = "altar:nature-quest-prayer"
	// GroundItemsTakeEventName is "ground-items:take" (TS
	// transferPrepared, ItemOnGroundManager.ts:325-330).
	GroundItemsTakeEventName = "ground-items:take"
	// TelegrabCheckEventName is "magic:can-telekinetic-grab"
	// (MagicOnItemPacketListener.ts:225-231).
	TelegrabCheckEventName = "magic:can-telekinetic-grab"
)

// BuryRequest is the "prayer:bury" payload
// (Prayer.plugin.js:126-134): a bone buried without the
// spade, or ashes scattered. Ashes takes only ashes;
// Crushed (the bonecrusher) skips crush:false bones and all
// ashes; Scale multiplies the XP (0 means the default 1 —
// Go has no null, so the zero value is the default); the
// handler sets Handled when the item is a bone or ashes.
type BuryRequest struct {
	Player  *game.Player
	ItemID  int
	Scale   float64
	Ashes   bool
	Crushed bool
	Handled bool
}

// BoneRequest is the "prayer:bone" payload
// (Prayer.plugin.js:137-139): the handler sets Bone to the
// bone's row when the item is a bone. Inventory bones only —
// ground-only rows answer nil.
type BoneRequest struct {
	ItemID int
	Bone   *BoneRow
}

// BoneRestoreRequest is the "prayer:bone-restore" payload
// (Prayer.plugin.js:98-109): emitted after every burial
// with Points the bone's restore and Restore 0; a
// subscriber sets Restore once (the Catacombs of Kourend,
// a dragonbone necklace) and Prayer gives back Restore.
// With no subscriber Restore stays 0 and nothing is
// restored.
type BoneRestoreRequest struct {
	Player  *game.Player
	ItemID  int
	Points  int
	Restore int
}

// BuriedEvent is the "prayer:buried" payload
// (Prayer.plugin.js:262-268): a bone buried by hand.
type BuriedEvent struct {
	Player *game.Player
	ItemID int
}

// DiaryTaskEvent is the "diary:task" payload
// (Altars.plugin.js:182-187, 200-206, 217-222, 262-266):
// the player, the diary area, and the task id.
type DiaryTaskEvent struct {
	Player *game.Player
	Diary  string
	Task   string
}

// AltarPrayedEvent is the "altar:prayed" payload
// (Altars.plugin.js:176): the player, the altar's object
// id, and its location.
type AltarPrayedEvent struct {
	Player   *game.Player
	ObjectID int
	Location game.Location
}

// AltarsPrayedEvent is the "altars:prayed" payload
// (Altars.plugin.js:179-182): the player, the altar's
// location, and the Prayer points restored. Content that
// credits praying by place reads the gain.
type AltarsPrayedEvent struct {
	Player   *game.Player
	Location game.Location
	Restored int
}

// PrayerRestoredAtAltarEvent is the
// "prayer:restored-at-altar" payload (Altars.plugin.js:183-188).
type PrayerRestoredAtAltarEvent struct {
	Player       *game.Player
	ObjectID     int
	Location     game.Location
	PrayerBefore int
	PrayerAfter  int
}

// AltarNatureEvent is the "altar:nature" payload
// (Altars.plugin.js:278): Prayer restored below max at the
// Nature Grotto altar.
type AltarNatureEvent struct {
	Player *game.Player
}

// NatureQuestPrayerRequest is the "altar:nature-quest-prayer"
// payload (Altars.plugin.js:273-275): the Nature Spirit
// quest answers by setting Handled; the altar then skips its
// own recharge.
type NatureQuestPrayerRequest struct {
	Player  *game.Player
	Handled bool
}
