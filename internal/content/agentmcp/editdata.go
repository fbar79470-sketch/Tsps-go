package agentmcp

// editdata.go — transcribed generator decoration sets and seed
// styles (Phase 71a Slice C). Sources, transcribed not imported
// (Phase 33 precedent; PHASE71A_PLAN §4):
//
//   - edit-sets.json (SHA-256 b2692583…): graveyard / farm /
//     house decoration ids for the generators.
//   - edit-styles.json seed (SHA-256 0d8386dd…): the six shipped
//     styles, merged under any runtime styles file (file wins
//     per name) so build_wall works out of the box.
//
// Deviation named in the plan: TS re-reads both catalogs per
// call; Go serves this embedded transcription.

type furnishSetItem struct {
	ID     int
	Place  string
	Chairs []int
}

type houseSet struct {
	Floor      int
	RoofFlag   int
	IndoorFlag int
	LadderUp   int
	LadderDown int
	Ground     []furnishSetItem
	Upstairs   []furnishSetItem
	Single     []furnishSetItem
}

type graveyardSet struct {
	Stones    []int
	Tombstone int
	Trees     []int
	Path      int
}

type farmSet struct {
	Crops     map[string]int
	CropNames []string // key order for error messages
	Scarecrow int
	Hay       []int
}

var editHouseSet = houseSet{
	Floor:      81,
	RoofFlag:   16,
	IndoorFlag: 4,
	LadderUp:   11794,
	LadderDown: 11802,
	Ground: []furnishSetItem{
		{ID: 7183, Place: "wall"},                              // Range (1x2)
		{ID: 7170, Place: "wall"},                              // Shelf
		{ID: 7169, Place: "centre", Chairs: []int{7182, 7182}}, // Table and chairs
		{ID: 5122, Place: "corner"},                            // Barrel
		{ID: 365, Place: "corner"},                             // Sacks
	},
	Upstairs: []furnishSetItem{
		{ID: 7190, Place: "wall"},   // Bed (1x2)
		{ID: 7194, Place: "wall"},   // Drawers
		{ID: 7170, Place: "wall"},   // Shelf
		{ID: 5123, Place: "corner"}, // Barrel
	},
	Single: []furnishSetItem{
		{ID: 7190, Place: "wall"}, // Bed (1x2): a one-storey house sleeps downstairs
	},
}

var editGraveyardSet = graveyardSet{
	Stones:    []int{404, 405, 400, 403},
	Tombstone: 402,
	Trees:     []int{1286, 1288},
	Path:      1,
}

var editFarmSet = farmSet{
	Crops:     map[string]int{"wheat": 313, "cabbage": 1161, "potato": 312},
	CropNames: []string{"wheat", "cabbage", "potato"},
	Scarecrow: 297,
	Hay:       []int{304, 298},
}

// seedStyles returns a fresh copy of the six shipped styles.
// Styles whose seed entry lacks roof/window keys read as nil
// here and marshal back as null (TS consumers treat absent and
// null alike).
func seedStyles() map[string]*editStyle {
	return map[string]*editStyle{
		"emir-sandstone": {
			About:    "Emir's Arena: low sandstone wall",
			Source:   styleSource{X: 3310, Y: 3240, X2: 3400, Y2: 3262, Plane: 0},
			Wall:     44884,
			Corner:   intPtr(44884),
			Post:     intPtr(3125),
			Diagonal: intPtr(44884),
			Door:     intPtr(1536),
			Floor:    intPtr(227),
			Variants: []styleVariant{
				{ID: 85, Count: 110}, {ID: 3125, Count: 49}, {ID: 44885, Count: 12},
				{ID: 44886, Count: 12}, {ID: 3152, Count: 9}, {ID: 38848, Count: 8},
				{ID: 39722, Count: 4}, {ID: 3162, Count: 2},
			},
		},
		"falador-white": {
			About:    "Falador castle: white stone",
			Source:   styleSource{X: 2955, Y: 3328, X2: 2995, Y2: 3355, Plane: 0},
			Wall:     24175,
			Corner:   intPtr(24175),
			Post:     intPtr(24175),
			Diagonal: intPtr(24175),
			Door:     intPtr(24058),
			Gate:     intPtr(53281),
			Floor:    intPtr(123),
			Roof:     intPtr(24125),
			Window:   intPtr(24174),
			Variants: []styleVariant{
				{ID: 24242, Count: 32}, {ID: 24185, Count: 27}, {ID: 24243, Count: 7},
				{ID: 24244, Count: 7}, {ID: 24032, Count: 5}, {ID: 24031, Count: 5},
				{ID: 9544, Count: 5}, {ID: 85, Count: 4},
			},
		},
		"lumbridge-castle": {
			About:    "Lumbridge castle: dark grey stone",
			Source:   styleSource{X: 3200, Y: 3205, X2: 3227, Y2: 3230, Plane: 0},
			Wall:     1911,
			Corner:   intPtr(1911),
			Post:     intPtr(1911),
			Diagonal: intPtr(1911),
			Door:     intPtr(1535),
			Floor:    intPtr(10),
			Variants: []styleVariant{
				{ID: 1545, Count: 2}, {ID: 85, Count: 2}, {ID: 1548, Count: 1},
				{ID: 3744, Count: 1}, {ID: 25637, Count: 1}, {ID: 1529, Count: 1},
				{ID: 1530, Count: 1}, {ID: 1902, Count: 1},
			},
		},
		"lumbridge-fence": {
			About:    "Lumbridge cow field: wooden fence",
			Source:   styleSource{X: 3253, Y: 3255, X2: 3266, Y2: 3299, Plane: 0},
			Wall:     980,
			Corner:   intPtr(980),
			Diagonal: intPtr(980),
			Gate:     intPtr(1558),
			Floor:    intPtr(14),
			Variants: []styleVariant{
				{ID: 1007, Count: 1}, {ID: 1008, Count: 1},
			},
		},
		"varrock-city-wall": {
			About:  "Varrock city wall: crenellated grey stone",
			Source: styleSource{X: 3200, Y: 3378, X2: 3260, Y2: 3381, Plane: 0},
			Wall:   23780,
			Corner: intPtr(23780),
			Floor:  intPtr(171),
			Variants: []styleVariant{
				{ID: 436, Count: 13}, {ID: 23824, Count: 9}, {ID: 23818, Count: 5},
				{ID: 23734, Count: 3}, {ID: 444, Count: 3}, {ID: 23806, Count: 2},
				{ID: 464, Count: 2}, {ID: 449, Count: 2},
			},
		},
		"varrock-house": {
			About:  "Varrock house: grey stone, slate roof, window frames, wooden floor",
			Source: styleSource{X: 3217, Y: 3382, X2: 3226, Y2: 3390, Plane: 0},
			Wall:   23818,
			Corner: intPtr(23818),
			Door:   intPtr(11773),
			Floor:  intPtr(81),
			Roof:   intPtr(15552),
			Window: intPtr(4501),
			Variants: []styleVariant{
				{ID: 23780, Count: 10}, {ID: 23826, Count: 4}, {ID: 23829, Count: 2},
				{ID: 23905, Count: 1}, {ID: 23904, Count: 1}, {ID: 23849, Count: 1},
			},
		},
	}
}
