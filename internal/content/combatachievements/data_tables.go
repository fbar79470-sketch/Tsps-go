package combatachievements

// Transcribed plugin data (upstream combatachievements/data/):
// bosses.json sha256 cf422058aa208de9bcfb607b2a10c52986cfe8e6ed7ba8afe00d1d53b591612a
// monsters.json sha256 f3cc8315a3a38d6e42f9dd973c58dc14de59e79853da23c70103f5ef22ae8744
// legacy-monster-keys.json sha256 1a52fe63d5dd14d62b7fa3b130431e8349d21bf8e716d5da813697571bb98267

// bossData pairs a monster key with its kill-count varps and
// finished-tasks varbit (bosses.json; tasksVarbit -1 = none).
type bossData struct {
	key         int
	killVarps   []int
	tasksVarbit int
}

var bossesData = []bossData{
	{key: 1, killVarps: []int{1526}, tasksVarbit: 12917},                                      // Abyssal Sire
	{key: 2, killVarps: []int{2074}, tasksVarbit: 12926},                                      // Alchemical Hydra
	{key: 3, killVarps: []int{4403}, tasksVarbit: 11291},                                      // Amoxliatl
	{key: 4, killVarps: []int{4260}, tasksVarbit: 11010},                                      // Araxxor
	{key: 5, killVarps: []int{1502}, tasksVarbit: 12893},                                      // Barrows
	{key: 6, killVarps: []int{5407}, tasksVarbit: 20083},                                      // Brutus
	{key: 7, killVarps: []int{1733}, tasksVarbit: 12925},                                      // Bryophyta
	{key: 8, killVarps: []int{1510}, tasksVarbit: 12901},                                      // Callisto
	{key: 9, killVarps: []int{1525}, tasksVarbit: 12916},                                      // Cerberus
	{key: 10, killVarps: []int{1513}, tasksVarbit: 12904},                                     // Chaos Elemental
	{key: 11, killVarps: []int{1519}, tasksVarbit: 12910},                                     // Chaos Fanatic
	{key: 12, killVarps: []int{1521}, tasksVarbit: 12912},                                     // Crazy Archaeologist
	{key: 13, killVarps: []int{1532}, tasksVarbit: 12891},                                     // Chambers of Xeric
	{key: 14, killVarps: []int{1735}, tasksVarbit: 12892},                                     // CM: Chambers of Xeric
	{key: 15, killVarps: []int{1517}, tasksVarbit: 12908},                                     // Corporeal Beast
	{key: 16, killVarps: []int{1505}, tasksVarbit: 12896},                                     // Commander Zilyana
	{key: 17, killVarps: []int{2353}, tasksVarbit: 12931},                                     // Crystalline Hunllef
	{key: 18, killVarps: []int{2354}, tasksVarbit: 12932},                                     // Corrupted Hunllef
	{key: 19, killVarps: []int{1507}, tasksVarbit: 12898},                                     // DK: Prime
	{key: 20, killVarps: []int{1508}, tasksVarbit: 12899},                                     // DK: Rex
	{key: 21, killVarps: []int{1509}, tasksVarbit: 12900},                                     // DK: Supreme
	{key: 22, killVarps: []int{1661}, tasksVarbit: 12922},                                     // Deranged Archaeologist
	{key: 23, killVarps: []int{4807}, tasksVarbit: 3209},                                      // Doom of Mokhaiotl
	{key: 24, killVarps: []int{3967}, tasksVarbit: 15024},                                     // Duke Sucellus
	{key: 25, killVarps: []int{4187}, tasksVarbit: 9778},                                      // Fortis Colosseum
	{key: 26, killVarps: []int{5894}, tasksVarbit: 16321},                                     // Fractured Archive, The
	{key: 27, killVarps: []int{1504}, tasksVarbit: 12895},                                     // General Graardor
	{key: 28, killVarps: []int{1515}, tasksVarbit: 12906},                                     // Giant Mole
	{key: 29, killVarps: []int{1669}, tasksVarbit: 12923},                                     // Grotesque Guardians
	{key: 30, killVarps: []int{2075}, tasksVarbit: 12927},                                     // Hespori
	{key: 31, killVarps: []int{4404}, tasksVarbit: 11290},                                     // Hueycoatl, The
	{key: 32, killVarps: []int{1516}, tasksVarbit: 12907},                                     // Kalphite Queen
	{key: 33, killVarps: []int{1514}, tasksVarbit: 12905},                                     // King Black Dragon
	{key: 34, killVarps: []int{1523}, tasksVarbit: 12914},                                     // Kraken
	{key: 35, killVarps: []int{1503}, tasksVarbit: 12894},                                     // Kree'arra
	{key: 36, killVarps: []int{1506}, tasksVarbit: 12897},                                     // K'ril Tsutsaroth
	{key: 37, killVarps: []int{3968}, tasksVarbit: 15026},                                     // Leviathan, The
	{key: 38, killVarps: []int{5712}, tasksVarbit: 15718},                                     // Mad Angel, The
	{key: 39, killVarps: []int{5614}, tasksVarbit: 15401},                                     // Maggot King
	{key: 40, killVarps: []int{2221}, tasksVarbit: 12928},                                     // Mimic, The
	{key: 41, killVarps: []int{4186}, tasksVarbit: 9777},                                      // Moons of Peril
	{key: 42, killVarps: []int{3269}, tasksVarbit: 13171},                                     // Nex
	{key: 43, killVarps: []int{2664}, tasksVarbit: 12934},                                     // Nightmare, The
	{key: 44, killVarps: []int{2671}, tasksVarbit: 13002},                                     // Phosani's Nightmare
	{key: 45, killVarps: []int{1529}, tasksVarbit: 12920},                                     // Obor
	{key: 46, killVarps: []int{3752}, tasksVarbit: 14712},                                     // Phantom Muspah
	{key: 47, killVarps: []int{4648}, tasksVarbit: 16088},                                     // Royal Titans
	{key: 48, killVarps: []int{4079}, tasksVarbit: 9580},                                      // Scurrius
	{key: 49, killVarps: []int{2233}, tasksVarbit: 12929},                                     // Sarachnis
	{key: 50, killVarps: []int{1520}, tasksVarbit: 12911},                                     // Scorpia
	{key: 51, killVarps: []int{4945}, tasksVarbit: 18145},                                     // Shellbane Gryphon
	{key: 52, killVarps: []int{1527}, tasksVarbit: 12918},                                     // Skotizo
	{key: 53, killVarps: []int{2934}, tasksVarbit: 12936},                                     // Tempoross
	{key: 54, killVarps: []int{3058}, tasksVarbit: 12939},                                     // EM: Theatre of Blood
	{key: 55, killVarps: []int{1748}, tasksVarbit: 12935},                                     // Theatre of Blood
	{key: 56, killVarps: []int{3057}, tasksVarbit: 12938},                                     // HM: Theatre of Blood
	{key: 57, killVarps: []int{1524}, tasksVarbit: 12915},                                     // Thermonuclear Smoke Devil
	{key: 58, killVarps: []int{3645}, tasksVarbit: 14297},                                     // EM: Tombs of Amascut
	{key: 59, killVarps: []int{3646}, tasksVarbit: 14298},                                     // Tombs of Amascut
	{key: 60, killVarps: []int{3647}, tasksVarbit: 14299},                                     // XM: Tombs of Amascut
	{key: 61, killVarps: []int{2905, 2906, 2907, 2908, 2909, 2910, 4061}, tasksVarbit: 12937}, // TzHaar-Ket-Rak
	{key: 62, killVarps: []int{1585}, tasksVarbit: 12921},                                     // TzKal-Zuk
	{key: 63, killVarps: []int{1522}, tasksVarbit: 12913},                                     // TzTok-Jad
	{key: 64, killVarps: []int{3970}, tasksVarbit: 15025},                                     // Vardorvis
	{key: 65, killVarps: []int{1511}, tasksVarbit: 12902},                                     // Venenatis
	{key: 66, killVarps: []int{1512}, tasksVarbit: 12903},                                     // Vet'ion
	{key: 67, killVarps: []int{1691}, tasksVarbit: 12924},                                     // Vorkath
	{key: 68, killVarps: []int{3969}, tasksVarbit: 15027},                                     // Whisperer, The
	{key: 69, killVarps: []int{1528}, tasksVarbit: 12919},                                     // Wintertodt
	{key: 70, killVarps: []int{4701}, tasksVarbit: 16255},                                     // Yama
	{key: 71, killVarps: []int{2352}, tasksVarbit: 12930},                                     // Zalcano
	{key: 72, killVarps: []int{1518}, tasksVarbit: 12909},                                     // Zulrah
	{key: 73, killVarps: []int{}, tasksVarbit: -1},                                            // Fragment of Seren
	{key: 74, killVarps: []int{}, tasksVarbit: -1},                                            // Glough
	{key: 75, killVarps: []int{}, tasksVarbit: -1},                                            // Galvek
	{key: 76, killVarps: []int{}, tasksVarbit: -1},                                            // Other
	{key: 77, killVarps: []int{}, tasksVarbit: -1},                                            // Greater Demons
	{key: 78, killVarps: []int{}, tasksVarbit: -1},                                            // Lizardman Shamans
	{key: 79, killVarps: []int{}, tasksVarbit: -1},                                            // Wyrms
	{key: 80, killVarps: []int{}, tasksVarbit: -1},                                            // Black Dragons
	{key: 81, killVarps: []int{}, tasksVarbit: -1},                                            // Fire Giants
	{key: 82, killVarps: []int{}, tasksVarbit: -1},                                            // Hellhounds
	{key: 83, killVarps: []int{}, tasksVarbit: -1},                                            // Bloodvelds
	{key: 84, killVarps: []int{}, tasksVarbit: -1},                                            // Aberrant Spectres
	{key: 85, killVarps: []int{}, tasksVarbit: -1},                                            // Demonic Gorillas
	{key: 86, killVarps: []int{}, tasksVarbit: -1},                                            // Basilisk Knights
	{key: 87, killVarps: []int{}, tasksVarbit: -1},                                            // Gargoyles
	{key: 88, killVarps: []int{}, tasksVarbit: -1},                                            // Skeletal Wyverns
	{key: 89, killVarps: []int{}, tasksVarbit: -1},                                            // Kurasks
	{key: 90, killVarps: []int{}, tasksVarbit: -1},                                            // Brutal Black Dragons
	{key: 91, killVarps: []int{}, tasksVarbit: -1},                                            // Giants
	{key: 92, killVarps: []int{}, tasksVarbit: -1},                                            // Tormented Demons
}

// countedByEvent: monsters counted by their own plugins.
var countedByEvent = []string{
	"Barrows",
	"Bryophyta",
	"Obor",
	"Wintertodt",
	"Tempoross",
	"TzTok-Jad",
	"TzKal-Zuk",
	"TzHaar-Ket-Rak",
	"Crystalline Hunllef",
	"Corrupted Hunllef",
	"Fortis Colosseum",
	"Doom of Mokhaiotl",
	"Araxxor",
	"Scurrius",
	"Skotizo",
	"Callisto",
	"Venenatis",
	"Vet'ion",
	"Vardorvis",
	"Nex",
	"Amoxliatl",
	"Brutus",
	"Abyssal Sire",
	"Cerberus",
	"Zulrah",
	"Moons of Peril",
	"Royal Titans",
	"Chambers of Xeric",
	"CM: Chambers of Xeric",
	"Theatre of Blood",
	"EM: Theatre of Blood",
	"HM: Theatre of Blood",
	"Tombs of Amascut",
	"EM: Tombs of Amascut",
	"XM: Tombs of Amascut",
	"Giants",
	"Other",
}

// npcNameOverrides: NPC names counting for a monster.
var npcNameOverrides = map[string][]string{
	"Grotesque Guardians": {"Dusk"},
}

// collectionLogNames: boss name -> collection log category.
var collectionLogNames = map[string]string{
	"Barrows":                           "Barrows Chests",
	"Dagannoth Prime":                   "Dagannoth Kings",
	"Dagannoth Rex":                     "Dagannoth Kings",
	"Dagannoth Supreme":                 "Dagannoth Kings",
	"Callisto":                          "Callisto and Artio",
	"Venenatis":                         "Venenatis and Spindel",
	"Vet'ion":                           "Vet'ion and Calvar'ion",
	"TzTok-Jad":                         "The Fight Caves",
	"TzKal-Zuk":                         "The Inferno",
	"Crystalline Hunllef":               "The Gauntlet",
	"Corrupted Hunllef":                 "The Gauntlet",
	"Phosanis Nightmare":                "The Nightmare",
	"Chambers of Xeric: Challenge Mode": "Chambers of Xeric",
	"Theatre of Blood: Entry Mode":      "Theatre of Blood",
	"Theatre of Blood: Hard Mode":       "Theatre of Blood",
	"Tombs of Amascut: Entry Mode":      "Tombs of Amascut",
	"Tombs of Amascut: Expert Mode":     "Tombs of Amascut",
	"The Royal Titans":                  "Royal Titans",
}

// ownRules: monsters with their own fight rules (slice 2).
var ownRules = []string{
	"Zulrah",
	"Grotesque Guardians",
	"Royal Titans",
	"Nightmare, The",
	"Phosani's Nightmare",
	"Vorkath",
}

// legacyMonsterKeys: pre-name-keyed saves, cache osrs-241.
var legacyMonsterKeys = map[int]string{
	1:  "Abyssal Sire",
	2:  "Alchemical Hydra",
	3:  "Amoxliatl",
	4:  "Araxxor",
	5:  "Barrows",
	6:  "Brutus",
	7:  "Bryophyta",
	8:  "Callisto",
	9:  "Cerberus",
	10: "Chaos Elemental",
	11: "Chaos Fanatic",
	12: "Crazy Archaeologist",
	13: "Chambers of Xeric",
	14: "CM: Chambers of Xeric",
	15: "Corporeal Beast",
	16: "Commander Zilyana",
	17: "Crystalline Hunllef",
	18: "Corrupted Hunllef",
	19: "DK: Prime",
	20: "DK: Rex",
	21: "DK: Supreme",
	22: "Deranged Archaeologist",
	23: "Doom of Mokhaiotl",
	24: "Duke Sucellus",
	25: "Fortis Colosseum",
	26: "General Graardor",
	27: "Giant Mole",
	28: "Grotesque Guardians",
	29: "Hespori",
	30: "Hueycoatl, The",
	31: "Kalphite Queen",
	32: "King Black Dragon",
	33: "Kraken",
	34: "Kree'arra",
	35: "K'ril Tsutsaroth",
	36: "Leviathan, The",
	37: "Mad Angel, The",
	38: "Maggot King",
	39: "Mimic, The",
	40: "Moons of Peril",
	41: "Nex",
	42: "Nightmare, The",
	43: "Phosani's Nightmare",
	44: "Obor",
	45: "Phantom Muspah",
	46: "Royal Titans",
	47: "Scurrius",
	48: "Sarachnis",
	49: "Scorpia",
	50: "Shellbane Gryphon",
	51: "Skotizo",
	52: "Tempoross",
	53: "EM: Theatre of Blood",
	54: "Theatre of Blood",
	55: "HM: Theatre of Blood",
	56: "Thermonuclear Smoke Devil",
	57: "EM: Tombs of Amascut",
	58: "Tombs of Amascut",
	59: "XM: Tombs of Amascut",
	60: "TzHaar-Ket-Rak",
	61: "TzKal-Zuk",
	62: "TzTok-Jad",
	63: "Vardorvis",
	64: "Venenatis",
	65: "Vet'ion",
	66: "Vorkath",
	67: "Whisperer, The",
	68: "Wintertodt",
	69: "Yama",
	70: "Zalcano",
	71: "Zulrah",
	72: "Fragment of Seren",
	73: "Glough",
	74: "Galvek",
	75: "Other",
	76: "Greater Demons",
	77: "Lizardman Shamans",
	78: "Wyrms",
	79: "Black Dragons",
	80: "Fire Giants",
	81: "Hellhounds",
	82: "Bloodvelds",
	83: "Aberrant Spectres",
	84: "Demonic Gorillas",
	85: "Basilisk Knights",
	86: "Gargoyles",
	87: "Skeletal Wyverns",
	88: "Kurasks",
	89: "Brutal Black Dragons",
	90: "Giants",
	91: "Tormented Demons",
}
