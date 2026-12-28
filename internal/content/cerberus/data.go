package cerberus

// data.go is plugins/bosses/data/cerberus.json transcribed
// to Go literals (Phase 138; no verbatim import). The
// gameval names stay names: LoadFromCache resolves them
// against the cache, as Common.Cerberus.js does.

import "osrs-go-server/internal/game"

// arenaDef is one arena row: its Iron Winch tile, where
// the portcullis puts a player leaving (beside the winch
// on its one open side), the entry tile inside, and the
// bounds. The world spawns place a sitting Cerberus in
// each arena (npc-spawns.json).
type arenaDef struct {
	name    string
	winch   game.Location
	outside game.Location
	entry   game.Location
	flames  []game.Location
	bounds  game.Boundary
}

func loc(x, y int) game.Location { return game.Location{X: x, Y: y, Z: 0} }

var arenaDefs = []arenaDef{
	{
		name: "west", winch: loc(1291, 1254), outside: loc(1292, 1253),
		entry:  loc(1240, 1226),
		flames: []game.Location{loc(1239, 1242), loc(1240, 1242), loc(1241, 1242)},
		bounds: game.NewBoundary(1224, 1256, 1225, 1270, 0),
	},
	{
		name: "north", winch: loc(1307, 1269), outside: loc(1309, 1269),
		entry:  loc(1304, 1290),
		flames: []game.Location{loc(1303, 1306), loc(1304, 1306), loc(1305, 1306)},
		bounds: game.NewBoundary(1288, 1320, 1289, 1334, 0),
	},
	{
		name: "east", winch: loc(1328, 1254), outside: loc(1328, 1253),
		entry:  loc(1368, 1226),
		flames: []game.Location{loc(1367, 1242), loc(1368, 1242), loc(1369, 1242)},
		bounds: game.NewBoundary(1352, 1384, 1225, 1270, 0),
	},
}

// caveExit is where the hall's cave puts a player back in
// Taverley Dungeon, by the hellhounds.
var caveExit = loc(2873, 9847)

// Combat numbers (cerberus.json "combat"; Wiki: Cerberus,
// Cerberus/Strategies). Attacks are counted from 1: the
// first and every 10th is the triple attack, below 400
// hitpoints every 7th summons souls, below 200 every 5th
// spews lava, in that priority; a due special has a 10%
// chance to be an ordinary attack instead.
const (
	maxHit         = 23
	attackSpeed    = 6
	attackDistance = 10
	tripleEvery    = 10
	tripleSpacing  = 2
	skipChance     = 0.1

	soulsBelow      = 400
	soulsEvery      = 7
	soulDamage      = 30
	soulDrain       = 30
	soulDrainWard   = 20
	soulSpawnDelay  = 3
	soulSpacing     = 2
	lavaBelow       = 200
	lavaEvery       = 5
	lavaPools       = 3
	lavaSpread      = 3
	lavaLandDelay   = 2
	lavaLandDamage  = 10
	lavaTickDamage  = 15
	lavaTickEvery   = 2
	lavaLasts       = 10
	lavaShielded    = 12 // anti-dragon shield, or antifire + Protect from Magic
	lavaSuperAnti   = 11 // super antifire
	elysianGraphic  = 321
	killCountVarp   = 1525 // total_cerberus_kills
	slayerXP        = 690
	killsAttribute  = "cerberus:kills"
	monsterName     = "Cerberus"
	noTaskMessage   = "You need a hellhound or Cerberus Slayer task to fight Cerberus."
	peekEmptyMsg    = "No adventurers are inside the cave."
	peekOneMsg      = "1 adventurer is inside the cave."
	soulsChat       = "Aaarrrooooooo"
	lavaChat        = "Grrrrrrrrrrrrrr"
	keyMasterOnTask = "2429x7" // transcript step: has a hellhound/Cerberus task
	keyMasterNoTask = "eLHU2R" // transcript step: does not
)

// soulRow is where the souls appear behind her, as
// offsets from her south-west tile, west to east
// (unsourced upstream).
var soulRow = [][2]int{{1, 6}, {2, 6}, {3, 6}}

// spectralShields halve a prayed soul's prayer drain
// (SpiritShields.EquipmentEffects.js: the only
// applyPrayerDrainModifiers modifier upstream, and that
// hook has no Go seam, so the halving lives here).
var spectralShields = map[int]bool{12821: true, 12822: true, 15333: true}
