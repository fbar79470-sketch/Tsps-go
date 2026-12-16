package game

// Teleport types: the port of game/model/teleportation/
// TeleportType.ts (139 lines) at commit bfd81e3 — the
// start tick, start/middle/end animations and graphics,
// and the per-type options (sound, busy varbit,
// repeat-end-animation, area-sound range) for every
// teleport type. Only NORMAL, ANCIENT and LUNAR are
// reachable from the spellbooks in this phase; the rest
// are the engine's table so tablets, scrolls, levers,
// ladders and the Arceuus book (Phase 52) reuse the same
// TeleportTask instead of re-deriving the values.
//
// The TS constructor overloads resolve as follows
// (Animation.ts:14-27, Graphic.ts:14-48):
//   - new Animation(id, Priority.HIGH) is delay 0,
//     priority HIGH; delayed(id, 16, HIGH) is delay 16,
//     priority HIGH; DEFAULT_RESET_ANIMATION is id 65535
//     (ResetAnimationID), delay 0, priority LOW.
//   - new Graphic(111, 0, 92) is delay 0, height 92;
//     new Graphic(392, GraphicHeight.LOW, Priority.HIGH)
//     is delay 0, height 0 (LOW), priority HIGH.
// Graphic heights are the GraphicHeight enum values
// (LOW 0, MIDDLE 50, HIGH 100, SURGE_CAST 92 — the
// standard teleport's casting swirl, GraphicHeight.ts).

// TeleportType is one TeleportType static
// (TeleportType.ts:26-94).
type TeleportType int

const (
	// TeleportTypeNormal is TeleportType.NORMAL
	// (TeleportType.ts:41-51): the standard spellbook
	// teleport (also jewellery and the skull sceptre).
	TeleportTypeNormal TeleportType = iota
	// TeleportTypeAncient is TeleportType.ANCIENT
	// (TeleportType.ts:52).
	TeleportTypeAncient
	// TeleportTypeLunar is TeleportType.LUNAR
	// (TeleportType.ts:56).
	TeleportTypeLunar
	// TeleportTypeArceuus is TeleportType.ARCEUUS
	// (TeleportType.ts:57). Phase 52 (Arceuus spells);
	// the table row is here so the type exists.
	TeleportTypeArceuus
	// TeleportTypeLadderDown is TeleportType.LADDER_DOWN
	// (TeleportType.ts:59).
	TeleportTypeLadderDown
	// TeleportTypeLadderUp is TeleportType.LADDER_UP
	// (TeleportType.ts:60).
	TeleportTypeLadderUp
	// TeleportTypeLever is TeleportType.LEVER
	// (TeleportType.ts:61).
	TeleportTypeLever
	// TeleportTypeTeleTab is TeleportType.TELE_TAB
	// (TeleportType.ts:70-79): teleport tablets.
	TeleportTypeTeleTab
	// TeleportTypeTeleScroll is TeleportType.TELE_SCROLL
	// (TeleportType.ts:86-93): teleport scrolls.
	TeleportTypeTeleScroll
	// TeleportTypePuroPuro is TeleportType.PURO_PURO
	// (TeleportType.ts:94).
	TeleportTypePuroPuro
	// TeleportTypeZanarisShed is Lost City's custom shed
	// teleport (LostCity.Quest.js SHED_TELEPORT): start
	// tick 3, anim 3265 (delay 30 client ticks), end
	// anim 3266, graphic 569, sound 1098.
	TeleportTypeZanarisShed
)

// teleportAnim is one TeleportType animation slot: the
// animation id, its client delay, and its priority.
// Present false is TS null (no animation in the slot).
type teleportAnim struct {
	id       int
	delay    int
	priority AnimationPriority
	present  bool
}

// teleportGraphic is one TeleportType graphic slot: the
// spotanim id, its height and client delay, and its
// priority. Present false is TS null.
type teleportGraphic struct {
	id       int
	height   int
	delay    int
	priority AnimationPriority
	present  bool
}

// teleportTypeData is one TeleportType's constructor
// arguments, flattened (TeleportType.ts:96-139).
type teleportTypeData struct {
	// startTick is the TeleportTask tick the player lands
	// on (getStartTick): the task's step 0 runs on the
	// cast tick, so a start tick of 3 lands three ticks
	// after the cast.
	startTick int
	startAnim teleportAnim
	// middleAnim/middleGraphic play at
	// startTick-2 (the tablet's absorb, the lever's pull).
	middleAnim    teleportAnim
	endAnim       teleportAnim
	startGraphic  teleportGraphic
	middleGraphic teleportGraphic
	endGraphic    teleportGraphic
	// sound overrides the default teleport sound
	// (SoundTeleport, id 200); soundSet false means the
	// default. Only TELE_TAB sets one (965).
	sound    Sound
	soundSet bool
	// busy sets varbit 12393 from the cast until arrival.
	busy bool
	// repeatEndAnimation sends the end animation again
	// the tick after arrival.
	repeatEndAnimation bool
	// areaSoundRange plays the cast sound as an area
	// sound this far round the caster's tile; 0 means a
	// direct send. Only NORMAL sets one (10).
	areaSoundRange int
}

func teleAnim(id int, priority AnimationPriority) teleportAnim {
	return teleportAnim{id: id, priority: priority, present: true}
}

func teleAnimDelayed(id, delay int, priority AnimationPriority) teleportAnim {
	return teleportAnim{id: id, delay: delay, priority: priority, present: true}
}

func teleGraphic(id, height int, priority AnimationPriority) teleportGraphic {
	return teleportGraphic{id: id, height: height, priority: priority, present: true}
}

// teleportTypeTable is every TeleportType static in
// declaration order (TeleportType.ts:41-94). The end
// animation is Animation.DEFAULT_RESET_ANIMATION
// (ResetAnimationID) and the end graphic is null for
// every type. Upstream builds the reset with no
// priority argument, which defaults to LOW
// (Animation.ts:49); here it is HIGH, because Go's
// performAnimationValue rejects a LOW animation while
// a HIGH one (the middle anim) is current, and the
// reset is meant to stop what plays — the client only
// ever sees id 65535.
var teleportTypeTable = [11]teleportTypeData{
	// NORMAL (TeleportType.ts:41-51): human_castteleport
	// (714) with teleport_casting (111) at height 92 and
	// the teleport sound (area sound 200, range 10, at
	// the caster's tile), busy until landing on tick 3
	// with the animation reset, and the reset again a
	// tick later.
	{
		startTick:          3,
		startAnim:          teleAnim(714, AnimationPriorityHigh),
		endAnim:            teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic:       teleGraphic(111, graphicHeightSurgeCast, AnimationPriorityLow),
		busy:               true,
		repeatEndAnimation: true,
		areaSoundRange:     10,
	},
	// ANCIENT (TeleportType.ts:52): 1979 with 392 at LOW.
	{
		startTick:    5,
		startAnim:    teleAnim(1979, AnimationPriorityHigh),
		endAnim:      teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic: teleGraphic(392, graphicHeightLow, AnimationPriorityHigh),
	},
	// LUNAR (TeleportType.ts:56): human_teleport_other_
	// impact (1816) with lunar_teleport_spotanim (747)
	// at height 92.
	{
		startTick:    4,
		startAnim:    teleAnim(1816, AnimationPriorityHigh),
		endAnim:      teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic: teleGraphic(747, graphicHeightSurgeCast, AnimationPriorityHigh),
	},
	// ARCEUUS (TeleportType.ts:57): arceuus_necromancy_
	// anim (3865) with arceuus_teleport_spotanim (1296)
	// at ground level.
	{
		startTick:    4,
		startAnim:    teleAnim(3865, AnimationPriorityHigh),
		endAnim:      teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic: teleGraphic(1296, graphicHeightLow, AnimationPriorityHigh),
	},
	// LADDER_DOWN (TeleportType.ts:59): 827.
	{
		startTick: 1,
		startAnim: teleAnim(827, AnimationPriorityHigh),
		endAnim:   teleAnim(ResetAnimationID, AnimationPriorityHigh),
	},
	// LADDER_UP (TeleportType.ts:60): 828.
	{
		startTick: 1,
		startAnim: teleAnim(828, AnimationPriorityHigh),
		endAnim:   teleAnim(ResetAnimationID, AnimationPriorityHigh),
	},
	// LEVER (TeleportType.ts:61): pulled (2140) before
	// the standard teleport's 714 and 111.
	{
		startTick:     3,
		startAnim:     teleAnim(2140, AnimationPriorityHigh),
		middleAnim:    teleAnim(714, AnimationPriorityLow),
		endAnim:       teleAnim(ResetAnimationID, AnimationPriorityHigh),
		middleGraphic: teleGraphic(111, graphicHeightSurgeCast, AnimationPriorityLow),
	},
	// TELE_TAB (TeleportType.ts:70-79): smashed (4069,
	// delay 16, sound 965), absorbed two ticks later
	// (4071 and spotanim 678), lands on the fourth tick.
	{
		startTick:          4,
		startAnim:          teleAnimDelayed(4069, 16, AnimationPriorityHigh),
		middleAnim:         teleAnim(4071, AnimationPriorityHigh),
		endAnim:            teleAnim(ResetAnimationID, AnimationPriorityHigh),
		middleGraphic:      teleGraphic(678, graphicHeightLow, AnimationPriorityHigh),
		sound:              NewSound(965, 1, 15, 0),
		soundSet:           true,
		busy:               true,
		repeatEndAnimation: true,
	},
	// TELE_SCROLL (TeleportType.ts:86-93): opens (3864)
	// with telescroll_teleport (1039), lands on the
	// third tick.
	{
		startTick:          3,
		startAnim:          teleAnim(3864, AnimationPriorityHigh),
		endAnim:            teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic:       teleGraphic(1039, graphicHeightLow, AnimationPriorityHigh),
		busy:               true,
		repeatEndAnimation: true,
	},
	// PURO_PURO (TeleportType.ts:94): 6601 with 1118.
	{
		startTick:    9,
		startAnim:    teleAnim(6601, AnimationPriorityHigh),
		endAnim:      teleAnim(ResetAnimationID, AnimationPriorityHigh),
		startGraphic: teleGraphic(1118, graphicHeightLow, AnimationPriorityHigh),
	},
	// ZANARIS_SHED (LostCity.Quest.js SHED_TELEPORT).
	{
		startTick:    3,
		startAnim:    teleAnimDelayed(3265, 30, AnimationPriorityLow),
		endAnim:      teleAnim(3266, AnimationPriorityLow),
		startGraphic: teleGraphic(569, graphicHeightLow, AnimationPriorityLow),
		sound:        NewSound(1098, 1, 0, 1),
		soundSet:     true,
	},
}

// teleportTypeDataFor returns the table row for typ, or
// the NORMAL row for an out-of-range type (the TS
// statics are the only constructors; an unknown Go value
// reads as the standard teleport rather than panicking).
func teleportTypeDataFor(typ TeleportType) teleportTypeData {
	if typ < TeleportTypeNormal || typ > TeleportTypeZanarisShed {
		return teleportTypeTable[TeleportTypeNormal]
	}
	return teleportTypeTable[typ]
}

// TeleportTypeForSpellbook is the teleport type a
// spellbook's teleports use (SpellTeleports.ts:62,
// LunarSpells.ts:199-208): ANCIENT for the Ancient book,
// LUNAR for the Lunar book, ARCEUUS for the Arceuus
// book, NORMAL otherwise.
func TeleportTypeForSpellbook(book Spellbook) TeleportType {
	switch book {
	case SpellbookAncient:
		return TeleportTypeAncient
	case SpellbookLunar:
		return TeleportTypeLunar
	case SpellbookArceuus:
		return TeleportTypeArceuus
	default:
		return TeleportTypeNormal
	}
}

// playTeleportAnimation plays a TeleportType animation
// slot (Mobile.performAnimation, Mobile.ts:369-392):
// the slot's priority, not PerformAnimation's LOW — a
// teleport's HIGH start must interrupt whatever plays.
// An accepted animation is measured as a stall, exactly
// as PerformAnimation measures (see measureAnimation).
// A nil mobile or an absent slot is a no-op.
func playTeleportAnimation(m *Mobile, anim teleportAnim) {
	if m == nil || !anim.present {
		return
	}
	a := &Animation{ID: anim.id, Delay: anim.delay, Priority: anim.priority}
	if m.performAnimationValue(a) {
		m.measureAnimation(a)
	}
}

// playTeleportGraphic plays a TeleportType graphic slot
// (Mobile.performGraphic, Mobile.ts:394-402) at the
// slot's priority. A nil mobile or an absent slot is a
// no-op.
func playTeleportGraphic(m *Mobile, graphic teleportGraphic) {
	if m == nil || !graphic.present {
		return
	}
	m.performGraphicValue(&Graphic{ID: graphic.id, Height: graphic.height, Delay: graphic.delay, Priority: graphic.priority})
}
