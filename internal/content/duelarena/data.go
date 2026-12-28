package duelarena

import "osrs-go-server/internal/game"

// Transcribed data: plugins/minigames/data/pvp-arena.json
// (13,523 bytes, SHA-256
// 4aa67bf30bf49dab1936ee256af31538f554fb45a018c4ab7c6d0055312dc8f6)
// as Go literals; no verbatim JSON import (Phase 115).

const (
	itemEnumID      = 4390
	quiverAmount    = 5000
	unrankedBattle  = 1005
	rankedBattle    = 1006
	inviteTicks     = 100
	fightCountFrom  = 10
	fightCountEvery = 2
	fightTimeLimit  = 2000
	fightTimerEvery = 2
	discardSound    = 2381
	silenceSong     = 147
	winJingle       = 98
)

// wornSlots is data.wornSlots in a stable order: the
// load-out's named worn slots and their equipment index.
var wornSlots = []struct {
	name  string
	index int
}{
	{"hat", 0}, {"back", 1}, {"front", 2}, {"rhand", 3},
	{"torso", 4}, {"lhand", 5}, {"legs", 7}, {"hands", 9},
	{"feet", 10}, {"ring", 12}, {"quiver", 13},
}

func wornSlotIndex(name string) int {
	for _, slot := range wornSlots {
		if slot.name == name {
			return slot.index
		}
	}
	return -1
}

// loadoutValue is one build load-out: spellbook value
// (enum 4389: 0 Ancient, 1 Standard, 2 Lunar), worn
// item indices by slot name, 28 inventory item indices
// (indices into enum 4390; 0 = empty).
type loadoutValue struct {
	spellbook int
	worn      map[string]int
	inventory [28]int
}

type buildData struct {
	name   string
	letter string
	levels map[int]int // skill index -> level
	def    loadoutValue
}

var builds = []buildData{
	{
		name: "Max/Med", letter: "a",
		levels: map[int]int{
			game.SkillAttack: 99, game.SkillStrength: 99,
			game.SkillDefence: 99, game.SkillRanged: 99,
			game.SkillMagic: 99, game.SkillHitpoints: 99,
			game.SkillPrayer: 99,
		},
		def: loadoutValue{
			spellbook: 0,
			worn: map[string]int{
				"hat": 419, "back": 197, "front": 155,
				"rhand": 294, "torso": 420, "lhand": 421,
				"legs": 422, "hands": 179, "feet": 423,
				"ring": 424, "quiver": 360,
			},
			inventory: [28]int{4, 20, 264, 264, 39, 39, 18, 264, 39, 39, 18, 39, 403, 425, 18, 39, 426, 427, 18, 39, 428, 429, 18, 39, 430, 39, 39, 375},
		},
	},
	{
		name: "Zerker", letter: "b",
		levels: map[int]int{
			game.SkillAttack: 75, game.SkillStrength: 99,
			game.SkillDefence: 50, game.SkillRanged: 99,
			game.SkillMagic: 99, game.SkillHitpoints: 99,
			game.SkillPrayer: 63,
		},
		def: loadoutValue{
			spellbook: 0,
			worn: map[string]int{
				"hat": 410, "back": 197, "front": 155,
				"rhand": 414, "torso": 408, "legs": 409,
				"hands": 179, "feet": 418, "ring": 222,
				"quiver": 417,
			},
			inventory: [28]int{4, 20, 264, 264, 39, 39, 18, 264, 39, 39, 18, 39, 416, 405, 18, 39, 406, 407, 18, 39, 335, 39, 18, 39, 39, 39, 39, 375},
		},
	},
	{
		name: "1 Def Pure", letter: "c",
		levels: map[int]int{
			game.SkillAttack: 60, game.SkillStrength: 99,
			game.SkillDefence: 1, game.SkillRanged: 99,
			game.SkillMagic: 99, game.SkillHitpoints: 99,
			game.SkillPrayer: 63,
		},
		def: loadoutValue{
			spellbook: 0,
			worn: map[string]int{
				"hat": 102, "back": 197, "front": 155,
				"rhand": 192, "torso": 151, "lhand": 202,
				"legs": 149, "hands": 187, "feet": 418,
				"ring": 222, "quiver": 360,
			},
			inventory: [28]int{4, 20, 264, 264, 39, 39, 18, 264, 39, 39, 18, 39, 403, 132, 18, 39, 295, 39, 18, 39, 123, 39, 18, 39, 39, 39, 39, 375},
		},
	},
}

// spellbookValues is data.spellbooks.values: load-out
// value -> book.
var spellbookValues = []game.Spellbook{
	game.SpellbookAncient, game.SpellbookNormal, game.SpellbookLunar,
}

// arenaSide is one side of the battle arena template.
type arenaSide struct {
	spawn    [2]int
	trapdoor [2]int
	portal   [2]int
	dead     [2]int
	exits    [][2]int
}

var (
	arenaChunk  = [2]int{417, 578}
	arenaSize   = [2]int{6, 5}
	arenaPlanes = 4
	arenaSides  = []arenaSide{
		{
			spawn: [2]int{3356, 4646}, trapdoor: [2]int{3351, 4645},
			portal: [2]int{3347, 4646}, dead: [2]int{3350, 4647},
			exits: [][2]int{{3358, 3273}, {3359, 3272}},
		},
		{
			spawn: [2]int{3367, 4646}, trapdoor: [2]int{3372, 4645},
			portal: [2]int{3376, 4646}, dead: [2]int{3373, 4647},
			exits: [][2]int{{3376, 3274}, {3376, 3272}, {3375, 3276}},
		},
	}
)

// characterAttributes is data.characterAttributes: the
// per-character attributes a fight starts afresh.
var characterAttributes = []struct {
	key   string
	value any
}{
	{"ring-of-recoil:damage", 0},
	{"imbued-heart:ready-at", 0},
	{"potions:divine:state", nil},
}

// rankedData is data.ranked.
var rankedData = struct {
	startRank, maxRank, k, upfront      int
	inviteTicks, stagingTicks           int
	timerEvery, remindEvery, popupEvery int
	pairEvery                           int
	winPoints, streakBonusCap           int
	lossPoints, pointsCap               int
	world                               int
}{
	startRank: 2500, maxRank: 15000, k: 50, upfront: 15,
	inviteTicks: 566, stagingTicks: 299,
	timerEvery: 2, remindEvery: 10, popupEvery: 20,
	pairEvery: 5,
	winPoints: 16, streakBonusCap: 10,
	lossPoints: 12, pointsCap: 15000,
	world: 1,
}

var (
	rotationFrom   = "2026-11-04T00:00:00Z"
	rotationBuilds = []int{1, 2, 0}

	stagingChunk    = [2]int{419, 408}
	stagingSize     = [2]int{4, 3}
	stagingPlanes   = 4
	stagingLandings = map[string][3]int{
		"pvpa_stagingarea_entry":   {3361, 3279, 1},
		"pvpa_stagingarea_entry02": {3373, 3279, 1},
	}
	stagingOut = [3]int{3364, 3276, 0}
)

type rankTier struct {
	title string
	from  int
	icon  string
}

var rankTiers = []rankTier{
	{"Bronze", 0, "bronze_scimitar"},
	{"Iron", 1000, "iron_scimitar"},
	{"Steel", 2000, "steel_scimitar"},
	{"Mithril", 3000, "mithril_scimitar"},
	{"Adamant", 4000, "adamant_scimitar"},
	{"Rune", 5000, "rune_scimitar"},
	{"Dragon", 6000, "dragon_scimitar"},
	{"Dragon Elite", 7000, "dragon_scimitar"},
	{"Dragon Master", 8000, "dragon_scimitar"},
	{"Dragon Grandmaster", 9000, "dragon_scimitar"},
}

const numeralTiersBelow = 6000

var groupData = struct {
	name, owner string
	key         int
	typeSetting int
	created     string
	seeking     string
	requesting  string
}{
	name: "1v1Duels", owner: "PvPA Duels", key: 122090,
	typeSetting: 33, created: "2022-06-22T20:20:00Z",
	seeking: "Seeking group...", requesting: "Requesting...",
}

// messages is data.messages.
var messages = map[string]string{
	"unofficial":         "<col=ef1020>As this is an unofficial duel, you will not receive rank or reward points for participating.</col>",
	"challenging":        "Challenging {name}...",
	"invited":            "{name} is inviting you to an unranked duel.",
	"cancelling":         "Cancelling challenge.",
	"cancelled":          "{name} has cancelled the challenge.",
	"participation":      "{label} Duel participation: <col=ef1020>{count}</col>",
	"notBegun":           "The fight has not yet begun.",
	"begun":              "<col=ef1020>Combat has begun!</col>",
	"won":                "<col=ef1020>{name} has won!</col>",
	"wins":               "{label} Duel wins: <col=ef1020>{wins}</col> / {count}",
	"over":               "The fight is over.",
	"cantReach":          "I can't reach that!",
	"quitTitle":          "Are you sure you wish to quit this Duel?",
	"sharing":            "Sending load-out sharing offer...",
	"shareOffer":         "wishes to share load-outs with you.",
	"closedMenu":         "{name} has closed the menu.",
	"copied":             "You've copied the {build} load-out of {name}, <col=ef1020>including</col> its rune pouch contents.",
	"notChanged":         "Your load-out has not been changed.",
	"copyPopup":          "Copy load-out from {name}?|Are you sure you want to copy this player's load-out?<br><br>If you do, it will overwrite your current {build} build.|<col=ff0000>No</col>|<col=0dc10d>Yes</col>",
	"seek":               "Attempt to scroll to item:",
	"duelType":           "Which kind of duel?",
	"rankedInvited":      "A <col=ef1020>Duel</col> awaits you! Come to the <col=ef1020>staging area</col>, upstairs in the Arena hospital.",
	"rankedWaiting":      "Your <col=ef1020>Duel</col> is still waiting. Come to the <col=ef1020>staging area</col>, upstairs in the Arena hospital.",
	"rankedInvitedPopup": "A <col=ef1020>Duel</col> awaits you!",
	"rankedWaitingPopup": "Your <col=ef1020>Duel</col> is still waiting.",
	"popupTitle":         "PvP Arena",
	"noInvitation":       "You do not currently appear to have a fight invitation.",
	"readyHint":          "<col=ef1020>When you are ready, please use the option in the supply chest to indicate that you are ready to fight.</col>",
	"noRecruiting":       "This isn't a very suitable place for recruitment.",
	"fixedBuild":         "You cannot alter the build for this ranked fight.",
	"rankedWon":          "Congratulations! Your victory has <col=ff0000>increased your ranking</col> by <col=ff0000>{rank}</col>, and has earned you <col=ff0000>{points} Arena Reward Points</col>.",
	"rankedLost":         "Your defeat has <col=ff0000>decreased your ranking</col> by <col=ff0000>{rank}</col>, but has earned you <col=ff0000>{points} Arena Reward Points</col>.",
	"rankedAbandoned":    "Your defeat has <col=ff0000>decreased your ranking</col> by <col=ff0000>{rank}</col>. You were not awarded any Arena Reward Points.",
	"opponentLate":       "The Duel has been cancelled because the opponent took too long to arrive.",
	"opponentLeft":       "The Duel has been cancelled because the opponent left.",
	"abandonTitle":       "Select an option",
	"rankLine":           "You have a ranking of {rank}<br><br>This gives you the rank of {title}.",
	"findTitle":          "Select an option",
	"groupDuels":         "Official 1v1 Duels group",
	"groupTournaments":   "Official 1v1 Tournaments group",
	"groupUnofficial":    "Join an unofficial tournament",
	"noTournaments":      "Tournaments aren't available here.",
	"leftArena":          "This isn't a suitable place for PvP Arena recruitment, so you will be removed from the recruitment group.",
}
