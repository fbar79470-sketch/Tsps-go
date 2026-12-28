package areas

import "osrs-go-server/internal/game"

// FossilIslandUnderwater data, transcribed from upstream
// plugins/areas/data/fossil-island-underwater.json (75 lines)
// to Go literals; no verbatim JSON import. Ids are upstream
// elvarg/util/{Object,Item,Npc}Identifiers.ts values.

// Underwater box and plane (data.underwater).
const (
	fossilUWMinX, fossilUWMaxX = 3712, 3839
	fossilUWMinY, fossilUWMaxY = 10240, 10367
	fossilUWPlane              = 1
)

// Arrival on the sea floor and the small-island surface tile
// (data.arrival / data.surface).
var (
	fossilUWArrival = game.Location{X: 3732, Y: 10281, Z: 1}
	fossilUWSurface = game.Location{X: 3769, Y: 3898, Z: 0}
)

// fossilUWDestination is one rowing destination
// (data.destinations).
type fossilUWDestination struct {
	to      game.Location
	message string
}

var fossilUWDestinations = map[string]fossilUWDestination{
	"camp":    {game.Location{X: 3724, Y: 3808, Z: 0}, "You row to the expedition camp..."},
	"north":   {game.Location{X: 3733, Y: 3893, Z: 0}, "You row to the north of the island..."},
	"sea":     {game.Location{X: 3765, Y: 3899, Z: 0}, "You row out to sea..."},
	"digsite": {game.Location{X: 3361, Y: 3446, Z: 0}, "You row to the barge and travel to the Digsite..."},
}

// fossilUWRoute is one boat-menu row: label and destination
// key ("dive" dives instead of rowing).
type fossilUWRoute struct {
	label string
	to    string
}

// Boat menus by boat (data.boats).
var fossilUWBoats = map[string][]fossilUWRoute{
	"camp": {
		{"Row to the north of the island.", "north"},
		{"Row to the barge and travel to the Digsite.", "digsite"},
		{"Row out to sea, north of the island.", "sea"},
	},
	"north": {
		{"Row to the camp.", "camp"},
		{"Row out to sea.", "sea"},
	},
	"diving": {
		{"Row to the north of the island.", "north"},
		{"Row to the camp.", "camp"},
		{"Dive into the sea.", "dive"},
	},
}

// Rowboat object ids by boat (ROWBOAT_6/11/12) and the
// anchor rope (ANCHOR_ROPE).
var fossilUWBoatIDs = map[int]string{
	30914: "camp",
	30915: "north",
	30919: "diving",
}

const fossilUWAnchorRopeID = 30948

// Oxygen (data.oxygen) and the drowning tear loss
// (data.drownTears).
const (
	fossilUWOxygenMax     = 1000
	fossilUWOxygenDrain   = 10
	fossilUWOxygenEvery   = 3
	fossilUWDrownTearsMin = 10
	fossilUWDrownTearsMax = 20
)

// Item ids: breathing gear, tears and the pufferfish.
const (
	fossilUWFishbowlHelmetID  = 7534  // FISHBOWL_HELMET
	fossilUWDivingApparatusID = 7535  // DIVING_APPARATUS
	fossilUWMedallionDeepID   = 32386 // MEDALLION_OF_THE_DEEP
	fossilUWPufferfishID      = 21655 // PUFFERFISH
	fossilUWMermaidsTearID    = 21656 // MERMAIDS_TEAR
	fossilUWGlisteningTearID  = 22207 // GLISTENING_TEAR
	fossilUWMairinID          = 7784  // MAIRIN
	fossilUWClamOpenID        = 30969 // CLAM_2
	fossilUWClamClosedID      = 30970 // CLAM_3
	fossilUWChestOpenID       = 30971 // CHEST_107
	fossilUWChestClosedID     = 30972 // CHEST_108
)

// Tears tuning (data.tears).
const (
	fossilUWTearsOpenTicks    = 100
	fossilUWTearsGapTicks     = 3
	fossilUWTearsHintTicks    = 3
	fossilUWTearsSearchLow    = 30
	fossilUWTearsSearchHigh   = 40
	fossilUWTearsBreathChance = 0.4
	fossilUWTearsBreathLoss   = 20
	fossilUWTearsXPTenths     = 45 // 4.5 XP, in tenths
	fossilUWTearsPuffOxygen   = 150
)

// fossilUWSpot is one chest/clam spot (data.tears.spots:
// kind, x, y, plane 1, face).
type fossilUWSpot struct {
	clam bool
	x, y int
	face int
}

func (spot fossilUWSpot) location() game.Location {
	return game.Location{X: spot.x, Y: spot.y, Z: fossilUWPlane}
}

func (spot fossilUWSpot) kind() string {
	if spot.clam {
		return "clam"
	}
	return "chest"
}

func (spot fossilUWSpot) ids() (open, closed int) {
	if spot.clam {
		return fossilUWClamOpenID, fossilUWClamClosedID
	}
	return fossilUWChestOpenID, fossilUWChestClosedID
}

// The sea floor's 54 chests and clams (21 clams, 33 chests).
var fossilUWSpots = []fossilUWSpot{
	{true, 3716, 10248, 3}, {true, 3720, 10247, 1}, {true, 3730, 10242, 2},
	{true, 3744, 10242, 1}, {true, 3766, 10264, 3}, {true, 3767, 10246, 1},
	{true, 3768, 10269, 2}, {true, 3777, 10242, 3}, {true, 3779, 10274, 1},
	{true, 3784, 10272, 3}, {true, 3785, 10266, 1}, {true, 3787, 10256, 3},
	{true, 3791, 10269, 3}, {true, 3794, 10297, 0}, {true, 3803, 10247, 2},
	{true, 3811, 10293, 0}, {true, 3813, 10249, 2}, {true, 3815, 10285, 2},
	{true, 3833, 10258, 1}, {true, 3833, 10268, 2}, {true, 3835, 10281, 1},
	{false, 3718, 10250, 0}, {false, 3732, 10248, 0}, {false, 3742, 10242, 3},
	{false, 3751, 10267, 3}, {false, 3752, 10269, 0}, {false, 3753, 10242, 3},
	{false, 3753, 10266, 2}, {false, 3760, 10259, 2}, {false, 3768, 10279, 0},
	{false, 3774, 10260, 1}, {false, 3777, 10279, 0}, {false, 3780, 10294, 2},
	{false, 3782, 10242, 2}, {false, 3782, 10254, 3}, {false, 3782, 10256, 3},
	{false, 3784, 10269, 0}, {false, 3787, 10254, 3}, {false, 3791, 10255, 1},
	{false, 3796, 10244, 2}, {false, 3797, 10245, 1}, {false, 3797, 10271, 0},
	{false, 3800, 10290, 0}, {false, 3804, 10265, 3}, {false, 3811, 10261, 2},
	{false, 3814, 10270, 3}, {false, 3816, 10267, 2}, {false, 3817, 10284, 0},
	{false, 3818, 10270, 1}, {false, 3819, 10295, 0}, {false, 3821, 10248, 2},
	{false, 3833, 10243, 2}, {false, 3835, 10290, 0}, {false, 3836, 10289, 1},
}

// Training rates and cap (data.training).
const (
	fossilUWTrainingAgilityRate      = 0.027
	fossilUWTrainingThievingRate     = 0.099
	fossilUWTrainingBothAgilityRate  = 0.018
	fossilUWTrainingBothThievingRate = 0.066
	fossilUWTrainingMaxTears         = 700
)
