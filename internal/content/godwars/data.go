package godwars

// data.go is the transcription of godwars/data/godwars.json
// (SHA-256 93535230727fbaf110dc58a2e05c4b678f856de9f77e667033dc20b8b69117c9)
// into Go tables: tiles, ids, varbits and the protection item
// name lists. The JSON file itself is not imported.

import "osrs-go-server/internal/game"

// box is an inclusive tile box; z -1 means any plane.
type box struct{ minX, maxX, minY, maxY, z int }

func (b box) contains(loc game.Location) bool {
	return loc.X >= b.minX && loc.X <= b.maxX && loc.Y >= b.minY && loc.Y <= b.maxY &&
		(b.z < 0 || b.z == loc.Z)
}

// doorData is one faction's chamber door.
type doorData struct {
	id       int
	tile     game.Location
	outside  game.Location
	landing  game.Location // altar Teleport landing, one tile beyond outside
	inside   game.Location
	openID   int
	openType int
	openFace int
	wallID   int
	wallType int
	wallFace int
}

// instanceData is the chamber's template chunk origin + size.
type instanceData struct{ chunkX, chunkY, width, height int }

// faction is one god's row (Common factions / essenceGods).
// The ancient (Zaros) row has no general, door, altar or room.
type faction struct {
	key             string
	name            string
	general         int
	bodyguards      []int
	followers       [][2]int
	protectionNames []string
	protectionIDs   []int
	essenceVarbit   int
	killsVarp       int
	door            doorData
	altar           int
	room            box
	instance        instanceData
}

const (
	dungeonMinX, dungeonMaxX = 2816, 2943
	dungeonMinY, dungeonMaxY = 5248, 5375

	entranceHole       = 26419
	entranceBoulder    = 26415
	entranceCrack      = 26382
	crackAgility       = 60
	crawlAnim          = 7041
	entranceRope       = 26370
	entranceRopeVarbit = 3966
	climbAnim          = 828
	overlayGroup       = 406
	overlayFader       = 19
	overlayFaderScript = 343
	instanceVarbit     = 11709
	privateDoorVarbit  = 11708
	essenceRequired    = 40
	essenceMax         = 4000
	instanceCost       = 150000
	respawnTicks       = 150
	altarCooldownMs    = 600000
	altarPrayAnim      = 645
	ropeAgility        = 70
	ropeTieSound       = 2548
)

var (
	dungeonPlanes   = []int{0, 1, 2}
	entranceLanding = game.Location{X: 2882, Y: 5311, Z: 2}
	entranceSurface = game.Location{X: 2916, Y: 3745, Z: 0}
	crackRoutes     = []crackRoute{
		{crack: game.Location{X: 2900, Y: 3713, Z: 0}, to: game.Location{X: 2904, Y: 3720, Z: 0}},
		{crack: game.Location{X: 2904, Y: 3719, Z: 0}, to: game.Location{X: 2899, Y: 3713, Z: 0}},
	}
)

// crackRoute is one Little crack crossing.
type crackRoute struct{ crack, to game.Location }

// Crossings data (data.crossings).
var (
	bandosDoorID       = 26461
	bandosDoorEast     = game.Location{X: 2851, Y: 5333, Z: 2}
	bandosDoorWest     = game.Location{X: 2850, Y: 5333, Z: 2}
	bandosDoorStrength = 70
	bandosDoorAnim     = 7214
	bandosDoorSound    = 71

	armadylPillarID      = 26380
	armadylPillarNorth   = game.Location{X: 2872, Y: 5279, Z: 2}
	armadylPillarMiddle  = game.Location{X: 2872, Y: 5274, Z: 2}
	armadylPillarSouth   = game.Location{X: 2872, Y: 5269, Z: 2}
	armadylPillarRanged  = 70
	armadylGrapple       = 9419
	armadylPillarAnim    = 6067
	armadylPillarGfx     = 1036
	armadylPillarGfxH    = 82
	armadylPillarObjAnim = 6072
	armadylPillarSounds  = [][2]int{{2928, 0}, {3503, 6}}
	armadylLandSound     = 2455

	saradominRopes = []saradominRope{
		{id: 26561, varbit: 3967, down: game.Location{X: 2914, Y: 5300, Z: 1}},
		{id: 26562, varbit: 3968, down: game.Location{X: 2920, Y: 5274, Z: 0}},
	}

	zamorakBridgeID        = 26518
	zamorakBridgeSouth     = game.Location{X: 2885, Y: 5333, Z: 2}
	zamorakBridgeSouthW    = game.Location{X: 2885, Y: 5334, Z: 2}
	zamorakBridgeNorth     = game.Location{X: 2885, Y: 5345, Z: 2}
	zamorakBridgeNorthW    = game.Location{X: 2885, Y: 5344, Z: 2}
	zamorakBridgeHitpoints = 70
	zamorakBridgeAnim      = 6993
	zamorakBridgeSound     = 3862
)

// saradominRope is one Saradomin rock rope.
type saradominRope struct {
	id     int
	varbit int
	down   game.Location
}

// factions are the four chamber gods, in data order.
var factions = []*faction{
	{
		key: "bandos", name: "Bandos", general: 2215, bodyguards: []int{2216, 2217, 2218},
		followers:       [][2]int{{2215, 2218}, {2233, 2249}},
		protectionNames: []string{"Ancient mace", "Bandos godsword", "Bandos crozier", "Book of War", "Bandos kiteshield", "Bandos d'hide shield", "Bandos full helm", "Bandos coif", "Bandos mitre", "Bandos halo", "Bandos cloak", "Bandos chestplate", "Bandos platebody", "Bandos d'hide body", "Bandos robe top", "Bandos tassets", "Bandos platelegs", "Bandos chaps", "Bandos plateskirt", "Bandos robe legs", "Bandos bracers", "Bandos d'hide boots", "Bandos boots", "Guardian boots", "Echo boots", "War blessing", "Bandos stole"},
		protectionIDs:   nil,
		essenceVarbit:   3975, killsVarp: 1504,
		door:     doorData{id: 26503, tile: game.Location{X: 2863, Y: 5354, Z: 2}, outside: game.Location{X: 2862, Y: 5354, Z: 2}, landing: game.Location{X: 2861, Y: 5354, Z: 2}, inside: game.Location{X: 2864, Y: 5354, Z: 2}, openID: 26506, openType: 10, openFace: 0, wallID: 26507, wallType: 0, wallFace: 1},
		altar:    26366,
		room:     box{minX: 2864, maxX: 2877, minY: 5351, maxY: 5373, z: 2},
		instance: instanceData{chunkX: 352, chunkY: 663, width: 13, height: 9},
	},
	{
		key: "armadyl", name: "Armadyl", general: 3162, bodyguards: []int{3163, 3164, 3165},
		followers:       [][2]int{{3162, 3183}},
		protectionNames: []string{"Armadyl godsword", "Armadyl crossbow", "Armadyl crozier", "Craw's bow", "Webweaver bow", "Book of Law", "Armadyl kiteshield", "Armadyl d'hide shield", "Armadyl helmet", "Armadyl coif", "Armadyl full helm", "Armadyl mitre", "Armadyl halo", "Armadyl cloak", "Armadyl chestplate", "Armadyl platebody", "Armadyl d'hide body", "Armadyl robe top", "Armadyl chainskirt", "Armadyl platelegs", "Armadyl chaps", "Armadyl plateskirt", "Armadyl robe legs", "Armadyl bracers", "Armadyl d'hide boots", "Honourable blessing", "Armadyl pendant", "Armadyl stole"},
		protectionIDs:   nil,
		essenceVarbit:   3973, killsVarp: 1503,
		door:     doorData{id: 26502, tile: game.Location{X: 2839, Y: 5295, Z: 2}, outside: game.Location{X: 2839, Y: 5294, Z: 2}, landing: game.Location{X: 2839, Y: 5293, Z: 2}, inside: game.Location{X: 2839, Y: 5296, Z: 2}, openID: 26506, openType: 10, openFace: 3, wallID: 26507, wallType: 0, wallFace: 0},
		altar:    26365,
		room:     box{minX: 2821, maxX: 2843, minY: 5296, maxY: 5309, z: 2},
		instance: instanceData{chunkX: 348, chunkY: 658, width: 13, height: 9},
	},
	{
		key: "saradomin", name: "Saradomin", general: 2205, bodyguards: []int{2206, 2207, 2208},
		followers:       [][2]int{{2205, 2214}},
		protectionNames: []string{"Saradomin godsword", "Saradomin sword", "Staff of Light", "Saradomin's blessed sword", "Saradomin staff", "Saradomin crozier", "Saradomin mjolnir", "Hallowed hammer", "Holy Scythe of Vitur", "Holy ghrazi rapier", "Holy sanguinesti staff", "Sunspear", "Holy book", "Saradomin kiteshield", "Saradomin d'hide shield", "Hallowed focus", "Rondache", "Saradomin coif", "Saradomin mitre", "Saradomin full helm", "Saradomin halo", "Saradomin max hood", "Imbued Saradomin max hood", "Justiciar faceguard", "Saradomin cape", "Saradomin cloak", "Saradomin max cape", "Imbued Saradomin cape", "Imbued Saradomin max cape", "Saradomin robe top", "Saradomin d'hide body", "Monk's robe top", "Saradomin platebody", "Justiciar chestguard", "Saradomin robe legs", "Saradomin chaps", "Monk's robe", "Saradomin platelegs", "Saradomin plateskirt", "Justiciar legguards", "Holy wraps", "Saradomin bracers", "Saradomin d'hide boots", "Holy sandals", "Holy moleys", "Devout boots", "Holy blessing", "Hallowed grapple", "Holy symbol", "Saradomin stole", "Hallowed symbol", "Hallowed ring", "Ring of endurance"},
		protectionIDs:   []int{23332, 8488, 8738},
		essenceVarbit:   3972, killsVarp: 1505,
		door:     doorData{id: 26504, tile: game.Location{X: 2908, Y: 5265, Z: 0}, outside: game.Location{X: 2909, Y: 5265, Z: 0}, landing: game.Location{X: 2910, Y: 5265, Z: 0}, inside: game.Location{X: 2907, Y: 5265, Z: 0}, openID: 26506, openType: 10, openFace: 2, wallID: 26507, wallType: 0, wallFace: 3},
		altar:    26364,
		room:     box{minX: 2885, maxX: 2907, minY: 5256, maxY: 5277, z: 0},
		instance: instanceData{chunkX: 356, chunkY: 655, width: 13, height: 9},
	},
	{
		key: "zamorak", name: "Zamorak", general: 3129, bodyguards: []int{3130, 3131, 3132},
		followers:       [][2]int{{3129, 3141}, {3159, 3161}},
		protectionNames: []string{"Zamorak godsword", "Zamorakian spear", "Zamorakian hasta", "Zamorak staff", "Zamorak crozier", "Zamorak mjolnir", "Staff of the Dead", "Staff of Light", "Staff of Balance", "Toxic Staff of the Dead", "Dragon hunter lance", "Thammaron's sceptre (a)", "Thammaron's sceptre", "Accursed sceptre (a)", "Accursed sceptre", "Viggora's chainmace", "Ursine chainmace", "Inquisitor's mace", "Unholy book", "Zamorak kiteshield", "Zamorak d'hide shield", "Zamorak coif", "Zamorak mitre", "Elder chaos hood", "Zamorak full helm", "Zamorak halo", "Zamorak max hood", "Imbued Zamorak max hood", "Inquisitor's great helm", "Oathplate helm", "Dagon'hai hat", "Elite black full helm", "Dark squall hood", "Zamorak cape", "Zamorak cloak", "Zamorak max cape", "Imbued Zamorak cape", "Imbued Zamorak max cape", "Zamorak robe top", "Zamorak monk top", "Elder chaos top", "Zamorak d'hide body", "Zamorak platebody", "Inquisitor's hauberk", "Oathplate chest", "Dagon'hai robe top", "Elite black platebody", "Dark squall robe top", "Zamorak robe legs", "Zamorak monk bottom", "Elder chaos robe", "Zamorak chaps", "Zamorak platelegs", "Zamorak plateskirt", "Inquisitor's plateskirt", "Oathplate legs", "Dagon'hai robe bottom", "Elite black platelegs", "Dark squall robe bottom", "Zamorak bracers", "Zamorak d'hide boots", "Unholy blessing", "Unholy symbol", "Zamorak stole"},
		protectionIDs:   []int{23334, 8494, 8744},
		essenceVarbit:   3976, killsVarp: 1506,
		door:     doorData{id: 26505, tile: game.Location{X: 2925, Y: 5332, Z: 2}, outside: game.Location{X: 2925, Y: 5333, Z: 2}, landing: game.Location{X: 2925, Y: 5334, Z: 2}, inside: game.Location{X: 2925, Y: 5331, Z: 2}, openID: 26506, openType: 10, openFace: 1, wallID: 26507, wallType: 0, wallFace: 2},
		altar:    26363,
		room:     box{minX: 2916, maxX: 2941, minY: 5317, maxY: 5331, z: 2},
		instance: instanceData{chunkX: 360, chunkY: 661, width: 13, height: 9},
	},
}

// ancientGod is Zaros's essence row (no chamber here).
var ancientGod = &faction{

	key: "ancient", name: "Zaros", general: 0, bodyguards: nil,
	followers:       [][2]int{{11290, 11293}},
	protectionNames: []string{"Ancient godsword", "Ancient staff", "Ancient sceptre", "Ancient crozier", "Venator bow", "Zaryte crossbow", "Book of Darkness", "Ancient kiteshield", "Ancient d'hide shield", "Ancient coif", "Ancient full helm", "Ancient mitre", "Ancient halo", "Ancient ceremonial mask", "Imbued ancient max hood", "Torva full helm", "Virtus mask", "Hood of darkness", "Ancient cloak", "Imbued ancient cape", "Imbued ancient max cape", "Ancient platebody", "Ancient d'hide body", "Ancient robe top", "Torva platebody", "Virtus robe top", "Ancient ceremonial top", "Robe top of darkness", "Ancient platelegs", "Ancient chaps", "Ancient plateskirt", "Ancient robe legs", "Torva platelegs", "Virtus robe bottom", "Ancient ceremonial legs", "Robe bottom of darkness", "Ancient bracers", "Zaryte vambraces", "Ancient ceremonial gloves", "Gloves of darkness", "Ancient d'hide boots", "Ancient ceremonial boots", "Boots of darkness", "Ancient blessing", "Ancient stole"},
	protectionIDs:   nil,
	essenceVarbit:   13080, killsVarp: 0,
}
