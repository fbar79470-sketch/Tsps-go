package equipmentstats

// dataSets are the full sets whose Equipment effects text
// (enum 3047, by worn_items_set_text) the stats panel shows
// although no plugin applies their effect yet, transcribed
// from data/equipment-set-texts.json (19 sets; SHA-256 in
// the package comment). Each piece lists the exact cache
// item names that count for it, lowercased. A plugin that
// implements one reports the set itself through
// equipment:effects, and its entry leaves this table.
type dataSet struct {
	text   int
	pieces [][]string
}

var dataSets = []dataSet{
	{text: 21, pieces: [][]string{{"shayzien helm (1)"}, {"shayzien platebody (1)"}, {"shayzien greaves (1)"}, {"shayzien gloves (1)"}, {"shayzien boots (1)"}}}, // Shayzien armour (1)
	{text: 21, pieces: [][]string{{"shayzien helm (2)"}, {"shayzien platebody (2)"}, {"shayzien greaves (2)"}, {"shayzien gloves (2)"}, {"shayzien boots (2)"}}}, // Shayzien armour (2)
	{text: 21, pieces: [][]string{{"shayzien helm (3)"}, {"shayzien platebody (3)"}, {"shayzien greaves (3)"}, {"shayzien gloves (3)"}, {"shayzien boots (3)"}}}, // Shayzien armour (3)
	{text: 21, pieces: [][]string{{"shayzien helm (4)"}, {"shayzien platebody (4)"}, {"shayzien greaves (4)"}, {"shayzien gloves (4)"}, {"shayzien boots (4)"}}}, // Shayzien armour (4)
	{text: 21, pieces: [][]string{{"shayzien helm (5)"}, {"shayzien body (5)"}, {"shayzien greaves (5)"}, {"shayzien gloves (5)"}, {"shayzien boots (5)"}}},      // Shayzien armour (5)
	{text: 26, pieces: [][]string{{"bloodbark helm"}, {"bloodbark body"}, {"bloodbark legs"}, {"bloodbark gauntlets"}, {"bloodbark boots"}}},                     // Bloodbark armour
	{text: 29, pieces: [][]string{{"virtus mask"}, {"virtus robe top"}, {"virtus robe bottom"}}},                                                                 // Virtus robes
	{text: 31, pieces: [][]string{{"smiths tunic"}, {"smiths trousers"}, {"smiths gloves", "smiths gloves (i)"}, {"smiths boots"}}},                              // Smiths' uniform
	{text: 32, pieces: [][]string{{"statius's full helm (bh)"}, {"statius's platebody (bh)"}, {"statius's platelegs (bh)"}}},                                     // Statius's equipment
	{text: 33, pieces: [][]string{{"vesta's chainbody (bh)"}, {"vesta's plateskirt (bh)"}}},                                                                      // Vesta's equipment
	{text: 34, pieces: [][]string{{"morrigan's coif (bh)"}, {"morrigan's leather body (bh)"}, {"morrigan's leather chaps (bh)"}}},                                // Morrigan's equipment
	{text: 35, pieces: [][]string{{"zuriel's hood (bh)"}, {"zuriel's robe top (bh)"}, {"zuriel's robe bottom (bh)"}}},                                            // Zuriel's equipment
	{text: 36, pieces: [][]string{{"corrupted statius's full helm (bh)"}, {"corrupted statius's platebody (bh)"}, {"corrupted statius's platelegs (bh)"}}},       // Statius's corrupted equipment
	{text: 37, pieces: [][]string{{"corrupted vesta's chainbody (bh)"}, {"corrupted vesta's plateskirt (bh)"}}},                                                  // Vesta's corrupted equipment
	{text: 38, pieces: [][]string{{"corrupted morrigan's coif (bh)"}, {"corrupted morrigan's leather body (bh)"}, {"corrupted morrigan's leather chaps (bh)"}}},  // Morrigan's corrupted equipment
	{text: 39, pieces: [][]string{{"corrupted zuriel's hood (bh)"}, {"corrupted zuriel's robe top (bh)"}, {"corrupted zuriel's robe bottom (bh)"}}},              // Zuriel's corrupted equipment
	{text: 44, pieces: [][]string{{"kyatt hat"}, {"kyatt top"}, {"kyatt legs"}}},                                                                                 // Kyatt hunter gear
	{text: 45, pieces: [][]string{{"graahk headdress"}, {"graahk top"}, {"graahk legs"}}},                                                                        // Graahk hunter gear
	{text: 46, pieces: [][]string{{"larupia hat"}, {"larupia top"}, {"larupia legs"}}},                                                                           // Larupia hunter gear
}
