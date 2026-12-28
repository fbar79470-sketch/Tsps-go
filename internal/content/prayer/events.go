// Custom events: the prayer:* family from Prayer.plugin.js,
// the altar/diary events from objects/Altars.plugin.js, and
// the bone-altars:* offer contracts from
// BoneAltars.plugin.js. Payload types are exported so later
// content (the Catacombs, diary content, Construction's
// house altars) can construct and answer them; the
// prayer:bone-restore and prayer:buried shapes are the ones
// those consumers read.

package prayer

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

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
	// BoneAltarsOfferEventName is "bone-altars:offer"
	// (BoneAltars.plugin.js:9-14): another plugin's altar
	// (Construction's house altars) offers bones through
	// BoneAltars' loop.
	BoneAltarsOfferEventName = "bone-altars:offer"
	// BoneAltarsOfferingEventName is "bone-altars:offering"
	// (BoneAltars.plugin.js:16-19): content may let a
	// non-bone be offered as a bone. No Go answerer exists
	// yet (the Golden God league relic is unported), so the
	// query fails closed.
	BoneAltarsOfferingEventName = "bone-altars:offering"
	// InteractionClearedEventName is
	// "player:interaction-cleared" (BoneAltars.plugin.js
	// register): a walk or click clears the player's
	// interaction and stops the repeating offering. No Go
	// producer exists yet; the handler is registered anyway
	// (the mining precedent), and the offering's walk-stop
	// does not depend on it.
	InteractionClearedEventName = "player:interaction-cleared"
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

// Blessing is one offering's reward from an altar
// (BoneAltars.plugin.js:10-11: altar.blessing(bone) gives
// { experience, message } per offering). TS carries the
// experience as a float (bone.xp times the altar's scale);
// Go carries the Scale of the bone's burying XP instead, so
// the offering's XP is the bone's tenths times Scale,
// truncated to whole XP (the Phase 32 XP-integer-truncation
// precedent: the Chaos altar's 350% of bones' 4.5 grants 15,
// not TS's 15.7). A nil *Blessing means the altar is gone
// (the player left the house, the altar was removed) and
// the offering stops.
type Blessing struct {
	// Scale multiplies the bone's burying XP (the data
	// altar's xpScale, a house altar's bonus plus lit
	// burners, 1.0 at a standard pray altar).
	Scale float64
	// Message is the spam line sent with the offering
	// (unless the altar spares the bone, which sends the
	// altar's SpareMessage instead).
	Message string
}

// BoneAltar is an altar bones can be offered on
// (BoneAltars.plugin.js:10-13: { blessing, spareChance,
// spareMessage }). Blessing is asked again for every bone,
// so a house's incense burners going out mid-batch count at
// once; it returns nil once the altar is gone.
type BoneAltar struct {
	// Blessing gives the offering's reward for one bone,
	// or nil when the altar is gone.
	Blessing func(bone *BoneRow) *Blessing
	// SpareChance is the chance an offering keeps its bone
	// (the Chaos altar's 0.5; 0 elsewhere). The Zealot's
	// robes roll only when this spare fails.
	SpareChance float64
	// SpareMessage is the spam line sent when the altar
	// spares the bone (the robes' keep is silent and sends
	// the blessing's Message).
	SpareMessage string
}

// BoneAltarsOfferRequest is the "bone-altars:offer" payload
// (BoneAltars.plugin.js:9-14, offerOnAltar :218-222): offer
// ItemID on the producer's altar with BoneAltars' loop. The
// handler sets Handled when the offering starts (the item
// is a bone, or content counts it as one through
// "bone-altars:offering"), including the claimed refusals
// (too few to offer, Prayer level too low). Object is the
// clicked altar loc and Location its tile; the offering's
// graphic plays on the footprint tile nearest the player.
type BoneAltarsOfferRequest struct {
	Player   *game.Player
	Object   plugins.GameObject
	ObjectID int
	Location game.Location
	ItemID   int
	Altar    *BoneAltar
	Handled  bool
}

// BoneAltarsOfferingRequest is the "bone-altars:offering"
// payload (BoneAltars.plugin.js:16-19, offeringFor :62-68):
// content may let an item that is not a bone be offered as
// one. An answerer sets BoneItemID to the bone the item
// counts as (0 = none; it must resolve through
// "prayer:bone" to a non-nil bone or the offer is refused),
// Cost to how many of the item one offering takes (a value
// under 1 reads as 1), and AnyAltar to let the item be
// offered on any altar one can pray at, at the bone's
// burying experience. With no answerer the item is not
// offerable.
type BoneAltarsOfferingRequest struct {
	Player     *game.Player
	ItemID     int
	BoneItemID int
	Cost       int
	AnyAltar   bool
}

// InteractionClearedEvent is the "player:interaction-cleared"
// payload (BoneAltars.plugin.js stopOffering): the player
// whose interaction cleared. No Go producer exists yet.
type InteractionClearedEvent struct {
	Player *game.Player
}
