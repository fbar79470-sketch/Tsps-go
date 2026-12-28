package sailing

//go:generate go run gen_tables.go

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Tables carries everything the Sailing port resolves from the
// rev-242 cache at load, plus the 16 transcribed data JSONs in
// tables_data.go (PHASE62_PLAN.md §1.3). The JSON-derived rows
// keep upstream names/ids as transcribed; LoadFromCache
// resolves the name-keyed rows (cargo categories, workbench
// recipes, schematic gamevals) against the cache the way TS
// resolves them at load (SailingContent.Sailing.js:100-128).
// A failed resolution fails the load, as TS does.
//
// No JSON is imported verbatim into the repo: the values are
// transcribed into Go source by gen_tables.go (the Phase
// 33/54/59 precedent), each file's SHA-256 verified before
// transcription.

// Tables is the loaded Sailing table set.
type Tables struct {
	defs *cache.CacheDefinitions

	// Boats are the three boat types (boats.json), in file
	// order, plus the type index.
	Boats      []BoatTypeRow
	BoatByType map[string]*BoatTypeRow
	// Ports are the 61 ports/mooring points
	// (sailing-ports.json merged with sailing-docks.json
	// extras, SailingContent.Sailing.js:107-114), plus the
	// id index.
	Ports    []PortRow
	PortByID map[string]*PortRow
	// PartsXP is sailing-parts.json (Construction XP tables).
	PartsXP PartsXPDoc
	// BoatNames is sailing-boat-names.json.
	BoatNames BoatNamesDoc
	// Cargo is sailing-cargo.json with its category item
	// names resolved to ids (Cargo.Sailing.js).
	Cargo CargoDoc
	// CargoItemCategory maps a resolved cargo item id to its
	// category key ("salvage", "cargo", "fish", "supplies",
	// "bounty", "equipment").
	CargoItemCategory map[int]string
	// Crew is sailing-crew.json.
	Crew CrewDoc
	// Schematics is lost-schematics.json with gamevals
	// resolved.
	Schematics []SchematicRow
	// Workbench is shipwrights-workbench.json with item
	// gamevals resolved.
	Workbench WorkbenchDoc
	// StaticShips is static-ships.json.
	StaticShips []StaticShipRow
	// Charting is charting.json.
	Charting ChartingDoc
	// PortTasks is port-tasks.json.
	PortTasks PortTasksDoc
	// RewardBags is port-reward-bags.json with item gamevals
	// resolved.
	RewardBags RewardBagsDoc
	// Salvage is sailing-salvage.json.
	Salvage SalvageDoc
	// SeaCombat is sea-combat.json.
	SeaCombat SeaCombatDoc
	// Trials is barracuda-trials.json.
	Trials TrialsDoc
}

// --- boats.json ---

// BoatTypeRow is one boats.json boat type: the BoatSpec base
// plus the content fields (parts, facilities, animations)
// SailingContent/BoatParts/BoatFacilities read.
type BoatTypeRow struct {
	Type                   string         `json:"type"`
	Name                   string         `json:"name"`
	ConfigID               int            `json:"configId"`
	TypeID                 int            `json:"typeId"`
	TemplateChunkX         int            `json:"templateChunkX"`
	TemplateChunkY         int            `json:"templateChunkY"`
	SizeX                  int            `json:"sizeX"`
	SizeZ                  int            `json:"sizeZ"`
	Hull                   HullRow        `json:"hull"`
	DeckCentreX            int            `json:"deckCentreX"`
	DeckCentreY            int            `json:"deckCentreY"`
	DeckLevel              int            `json:"deckLevel"`
	WalkableDeck           []TileRow      `json:"walkableDeck"`
	BoardingTile           TileRow        `json:"boardingTile"`
	HelmStand              TileRow        `json:"helmStand"`
	SidepanelBoatType      int            `json:"sidepanelBoatType"`
	SidepanelFacilitySlots int            `json:"sidepanelFacilitySlots"`
	Hotspots               map[int]int    `json:"hotspots"`
	Placeholders           []int          `json:"placeholders"`
	ShopNote               string         `json:"shopNote"`
	Stats                  BoatStatsRow   `json:"stats"`
	Anims                  BoatAnimsRow   `json:"anims"`
	SailCloths             map[string]int `json:"sailCloths"`
	Locs                   []BoatLocRow   `json:"locs"`
}

// HullRow is a boat hull rectangle (boats.json hull).
type HullRow struct {
	OffsetX int `json:"offsetX"`
	OffsetY int `json:"offsetY"`
	Width   int `json:"width"`
	Length  int `json:"length"`
}

// TileRow is an {x, y} tile (boats.json walkableDeck entries).
type TileRow struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Loc3Row is an {x, y, z} tile (sailing-ports.json).
type Loc3Row struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

// BoatStatsRow is a boat type's defence stats (boats.json
// stats; Sidepanel.Sailing.js reads them).
type BoatStatsRow struct {
	Defence               int `json:"defence"`
	StabDefence           int `json:"stabDefence"`
	SlashDefence          int `json:"slashDefence"`
	CrushDefence          int `json:"crushDefence"`
	HeavyRangedDefence    int `json:"heavyRangedDefence"`
	StandardRangedDefence int `json:"standardRangedDefence"`
	LightRangedDefence    int `json:"lightRangedDefence"`
	MagicDefence          int `json:"magicDefence"`
}

// BoatAnimsRow is a boat type's animation sets (boats.json
// anims).
type BoatAnimsRow struct {
	Helm HelmAnimsRow `json:"helm"`
	Sail SailAnimsRow `json:"sail"`
	Trim TrimAnimsRow `json:"trim"`
}

// HelmAnimsRow is the helm animation set.
type HelmAnimsRow struct {
	Sounds struct {
		Enter int `json:"enter"`
		Exit  int `json:"exit"`
	} `json:"sounds"`
	Active   int `json:"active"`
	Loop     int `json:"loop"`
	Inactive int `json:"inactive"`
	Player   struct {
		Active int `json:"active"`
		Loop   int `json:"loop"`
	} `json:"player"`
}

// SailAnimsRow is the sail animation set (mast + cloth).
type SailAnimsRow struct {
	Mast  SailStateAnimsRow `json:"mast"`
	Cloth SailStateAnimsRow `json:"cloth"`
}

// SailStateAnimsRow is one sail-state animation set.
type SailStateAnimsRow struct {
	Down       int `json:"down"`
	Half       int `json:"half"`
	Full       int `json:"full"`
	DownToHalf int `json:"down_to_half"`
	DownToFull int `json:"down_to_full"`
	HalfToDown int `json:"half_to_down"`
	HalfToFull int `json:"half_to_full"`
	FullToDown int `json:"full_to_down"`
	FullToHalf int `json:"full_to_half"`
}

// TrimAnimsRow is the trim animation set.
type TrimAnimsRow struct {
	Helm   TrimSetRow `json:"helm"`
	Player TrimSetRow `json:"player"`
	Gust   int        `json:"gust"`
	Boost  int        `json:"boost"`
}

// TrimSetRow is one trim animation triple.
type TrimSetRow struct {
	Trim int `json:"trim"`
	Loop int `json:"loop"`
	End  int `json:"end"`
}

// BoatLocRow is one deck loc in boats.json / static-ships.json
// (the BoatDeckLoc shape plus the content part markers).
type BoatLocRow struct {
	ID        int    `json:"id"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Level     int    `json:"level"`
	Shape     int    `json:"shape"`
	Rotation  int    `json:"rotation"`
	Helm      bool   `json:"helm"`
	Sail      bool   `json:"sail"`
	SailCloth bool   `json:"sailCloth"`
	Part      string `json:"part"`
	OpFlags   *int   `json:"opFlags"`
}

// --- sailing-ports.json + sailing-docks.json ---

// PortRow is one merged port/dock (sailing-ports.json with
// the sailing-docks.json extras merged by id).
type PortRow struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	TheName        string                  `json:"theName"`
	PortID         int                     `json:"portId"`
	SelectionDBRow int                     `json:"selectionDbrow"`
	Level          int                     `json:"level"`
	MooringPoint   bool                    `json:"mooringPoint"`
	Buoy           *Loc3Row                `json:"buoy"`
	Gangplank      *Loc3Row                `json:"gangplank"`
	Landing        *Loc3Row                `json:"landing"`
	Mooring        PlacementRow            `json:"mooring"`
	Moorings       map[string]PlacementRow `json:"moorings"`
	// Shipwright is the sailing-docks.json shipwright name
	// ("" when the dock has none).
	Shipwright string `json:"shipwright"`
	// ShipyardReturn is the sailing-docks.json shipyard
	// return tile (nil when the dock has no shipyard).
	ShipyardReturn *Loc3Row `json:"shipyardReturn"`
}

// PlacementRow is a boat placement (fine units + angle).
type PlacementRow struct {
	FineX int `json:"fineX"`
	FineY int `json:"fineY"`
	Level int `json:"level"`
	Angle int `json:"angle"`
}

// DockExtraRow is one sailing-docks.json extra.
type DockExtraRow struct {
	ID             string   `json:"id"`
	Shipwright     string   `json:"shipwright"`
	ShipyardReturn *Loc3Row `json:"shipyardReturn"`
}

// --- sailing-parts.json ---

// PartsXPDoc is sailing-parts.json.
type PartsXPDoc struct {
	ConstructionXP map[string]map[string][]float64 `json:"construction_xp"`
	TrimXP         []float64                       `json:"trim_xp"`
	CosmeticXP     map[string]map[string]float64   `json:"cosmetic_construction_xp"`
	FacilityXP     map[string]float64              `json:"facility_construction_xp"`
}

// --- sailing-boat-names.json ---

// BoatNamesDoc is sailing-boat-names.json: three word lists
// (the cache db rows 8545-8547 names are resolved at load
// where upstream resolves them; the JSON words are the
// fallback transcription).
type BoatNamesDoc struct {
	Words   [][]string `json:"words"`
	Unnamed string     `json:"unnamed"`
}

// --- sailing-cargo.json ---

// CargoDoc is sailing-cargo.json.
type CargoDoc struct {
	Tools      []CargoToolRow              `json:"tools"`
	Categories map[string]CargoCategoryRow `json:"categories"`
}

// CargoToolRow is one tools-compartment tool.
type CargoToolRow struct {
	Slot   int    `json:"slot"`
	Name   string `json:"name"`
	Give   []int  `json:"give"`
	Accept []int  `json:"accept"`
}

// CargoCategoryRow is one cargo category.
type CargoCategoryRow struct {
	LostOnRecovery bool     `json:"lostOnRecovery"`
	Names          []string `json:"names"`
	NamePrefixes   []string `json:"namePrefixes"`
	// ItemIDs are Names resolved against the cache at load
	// (Cargo.Sailing.js resolves by item name).
	ItemIDs []int `json:"-"`
}

// --- sailing-crew.json ---

// CrewDoc is sailing-crew.json.
type CrewDoc struct {
	Sources    []string  `json:"_sources"`
	SlotLevels []int     `json:"slotLevels"`
	Crew       []CrewRow `json:"crew"`
}

// CrewRow is one crew member.
type CrewRow struct {
	ID       int               `json:"id"`
	Key      string            `json:"key"`
	Name     string            `json:"name"`
	Level    int               `json:"level"`
	Page     string            `json:"page"`
	NPCs     CrewNPCsRow       `json:"npcs"`
	Varbits  CrewVarbitsRow    `json:"varbits"`
	Variants []CrewVariantRow  `json:"variants"`
	Markers  map[string]string `json:"markers"`
}

// CrewNPCsRow is a crew member's NPC ids by form.
type CrewNPCsRow struct {
	Recruit     int `json:"recruit"`
	Pandemonium int `json:"pandemonium"`
	World       int `json:"world"`
	Dock        int `json:"dock"`
}

// CrewVarbitsRow is a crew member's varbits.
type CrewVarbitsRow struct {
	Met        int `json:"met"`
	Unlocked   int `json:"unlocked"`
	Visibility int `json:"visibility"`
}

// CrewVariantRow is one crew dialogue/appearance variant.
// The condition fields are pointers where an explicit false
// is a real condition (before-completing-pandemonium etc.).
type CrewVariantRow struct {
	At          string `json:"at"`
	Variant     string `json:"variant"`
	Recruited   bool   `json:"recruited"`
	Met         bool   `json:"met"`
	Quests      bool   `json:"quests"`
	Pandemonium *bool  `json:"pandemonium"`
	Ghostspeak  *bool  `json:"ghostspeak"`
	Sailing40   *bool  `json:"sailing40"`
	Page        string `json:"page"`
}

// --- lost-schematics.json ---

// SchematicRow is one lost schematic.
type SchematicRow struct {
	Key       string          `json:"key"`
	Gameval   string          `json:"gameval"`
	Learned   string          `json:"learned"`
	Name      string          `json:"name"`
	Part      string          `json:"part"`
	BuildRows []string        `json:"buildRows"`
	Box       SchematicBoxRow `json:"box"`
	// ItemID is Gameval resolved at load (-1 unresolved).
	ItemID int `json:"-"`
}

// SchematicBoxRow is a schematic's buried box.
type SchematicBoxRow struct {
	Closed     string `json:"closed"`
	Open       string `json:"open"`
	Unlocked   string `json:"unlocked"`
	HintItem   string `json:"hintItem"`
	Directions string `json:"directions"`
	KeyItem    string `json:"keyItem"`
	Dig        [3]int `json:"dig"`
}

// --- shipwrights-workbench.json ---

// WorkbenchDoc is shipwrights-workbench.json.
type WorkbenchDoc struct {
	Source     string                          `json:"_source"`
	Loc        string                          `json:"loc"`
	Tools      map[string][]string             `json:"tools"`
	Animation  string                          `json:"animation"`
	Sound      int                             `json:"sound"`
	Prompt     string                          `json:"prompt"`
	Categories []string                        `json:"categories"`
	Menus      map[string]WorkbenchMenuRow     `json:"menus"`
	Messages   WorkbenchMessagesRow            `json:"messages"`
	Recipes    map[string][]WorkbenchRecipeRow `json:"recipes"`
}

// WorkbenchMenuRow is one workbench menu.
type WorkbenchMenuRow struct {
	Mode  int    `json:"mode"`
	Title string `json:"title"`
}

// WorkbenchMessagesRow is the workbench message set.
type WorkbenchMessagesRow struct {
	NoTools     string `json:"noTools"`
	NoMaterials string `json:"noMaterials"`
	Level       string `json:"level"`
	Crafted     string `json:"crafted"`
	NoRoom      string `json:"noRoom"`
}

// WorkbenchRecipeRow is one workbench recipe. Materials are
// [gameval, amount] pairs as transcribed; MaterialIDs /
// ProductID are resolved at load.
type WorkbenchRecipeRow struct {
	Item      string   `json:"item"`
	Amount    int      `json:"amount"`
	Level     int      `json:"level"`
	XP        float64  `json:"xp"`
	Ticks     int      `json:"ticks"`
	Materials [][2]any `json:"materials"`
	Need      string   `json:"need"`
	Product   string   `json:"product"`

	ProductID   int                 `json:"-"`
	MaterialIDs []WorkbenchMaterial `json:"-"`
}

// WorkbenchMaterial is one resolved recipe material.
type WorkbenchMaterial struct {
	Gameval string
	ItemID  int
	Amount  int
}

// --- static-ships.json ---

// StaticShipRow is one static ship.
type StaticShipRow struct {
	ID             string                `json:"id"`
	ConfigID       int                   `json:"configId"`
	SizeX          int                   `json:"sizeX"`
	SizeZ          int                   `json:"sizeZ"`
	TemplateChunkX int                   `json:"templateChunkX"`
	TemplateChunkY int                   `json:"templateChunkY"`
	DeckLevel      int                   `json:"deckLevel"`
	Walkable       string                `json:"walkable"`
	WalkableTiles  [][2]int              `json:"walkableTiles"`
	DeckLocs       []BoatLocRow          `json:"deckLocs"`
	DeckNPCs       []StaticDeckNPCRow    `json:"deckNpcs"`
	Hull           HullRow               `json:"hull"`
	DeckCentreX    int                   `json:"deckCentreX"`
	DeckCentreY    int                   `json:"deckCentreY"`
	BoardingTile   TileRow               `json:"boardingTile"`
	Hitpoints      float64               `json:"hitpoints"`
	Hostile        bool                  `json:"hostile"`
	Boardable      *bool                 `json:"boardable"`
	FineX          int                   `json:"fineX"`
	FineY          int                   `json:"fineY"`
	Sailing        *StaticShipSailingRow `json:"sailing"`
}

// StaticDeckNPCRow is one NPC placed on a static ship's deck.
type StaticDeckNPCRow struct {
	ID   int  `json:"id"`
	X    int  `json:"x"`
	Y    int  `json:"y"`
	Face *int `json:"face"`
}

// StaticShipSailingRow is a static ship's sailing sidepanel
// block (present on sailable static ships).
type StaticShipSailingRow struct {
	TypeID                 int          `json:"typeId"`
	SidepanelBoatType      int          `json:"sidepanelBoatType"`
	SidepanelFacilitySlots int          `json:"sidepanelFacilitySlots"`
	Anims                  BoatAnimsRow `json:"anims"`
}

// --- charting.json ---

// ChartingDoc is charting.json.
type ChartingDoc struct {
	Sources      string                  `json:"_sources"`
	XP           map[string]float64      `json:"xp"`
	SeaBonusXP   map[string]float64      `json:"seaBonusXp"`
	OceanBonusXP map[string]float64      `json:"oceanBonusXp"`
	FullBonusXP  float64                 `json:"fullBonusXp"`
	Spots        map[string]ChartSpotRow `json:"spots"`
}

// ChartSpotRow is one charting spot (the union of the spot
// shapes: generic, spyglass, current duck, drink crate,
// mermaid guide, weather troll).
type ChartSpotRow struct {
	UID       int              `json:"uid"`
	Flavour   []string         `json:"flavour"`
	Location  [2]int           `json:"location"`
	Location2 [2]int           `json:"location2"`
	Marker    bool             `json:"marker"`
	Clockwise bool             `json:"clockwise"`
	View      *ChartViewRow    `json:"view"`
	Route     [][2]int         `json:"route"`
	RouteRec  int              `json:"routeRec"`
	Drink     *ChartDrinkRow   `json:"drink"`
	Answer    string           `json:"answer"`
	Mermaid   *ChartMermaidRow `json:"mermaid"`
}

// ChartViewRow is a spyglass view. Shots are heterogeneous
// camera rows [tick, "moveto"/"lookat", x, y, z, speed,
// accel] (charting.json); the charting slice reads them
// through typed accessors.
type ChartViewRow struct {
	Shots   [][]any `json:"shots"`
	FadeOut int     `json:"fadeOut"`
	Rec     int     `json:"rec"`
}

// ChartDrinkRow is a drink-crate drink.
type ChartDrinkRow struct {
	Name   string   `json:"name"`
	Lines  []string `json:"lines"`
	Effect string   `json:"effect"`
	Rec    int      `json:"rec"`
}

// ChartMermaidRow is a mermaid-guide riddle. Answers are
// item-id alternatives: each entry is one acceptable item
// or a set of interchangeable ids (charting.json mixes
// `9444` and `[1137, 1147]`); MermaidAnswers normalizes
// both to id sets.
type ChartMermaidRow struct {
	Guide   int            `json:"guide"`
	At      [2]int         `json:"at"`
	Riddle  []string       `json:"riddle"`
	Answers MermaidAnswers `json:"answers"`
	Rec     int            `json:"rec"`
}

// MermaidAnswers is a mermaid riddle's acceptable item sets.
type MermaidAnswers [][]int

// UnmarshalJSON accepts int-or-array entries.
func (a *MermaidAnswers) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make(MermaidAnswers, 0, len(raw))
	for _, entry := range raw {
		var single int
		if err := json.Unmarshal(entry, &single); err == nil {
			out = append(out, []int{single})
			continue
		}
		var set []int
		if err := json.Unmarshal(entry, &set); err != nil {
			return err
		}
		out = append(out, set)
	}
	*a = out
	return nil
}

// --- port-tasks.json ---

// PortTasksDoc is port-tasks.json.
type PortTasksDoc struct {
	Comment       string           `json:"$comment"`
	NoTaskRow     int              `json:"noTaskRow"`
	LockedSlotRow int              `json:"lockedSlotRow"`
	CoinBags      []int            `json:"coinBags"`
	RewardBags    map[string][]int `json:"rewardBags"`
	BoardLocs     []int            `json:"boardLocs"`
	Boards        map[string][]int `json:"boards"`
	Tasks         []PortTaskRow    `json:"tasks"`
}

// PortTaskRow is one port task.
type PortTaskRow struct {
	ID          int     `json:"id"`
	Row         int     `json:"row"`
	Type        string  `json:"type"`
	Name        string  `json:"name"`
	Level       int     `json:"level"`
	Board       string  `json:"board"`
	CargoPort   string  `json:"cargoPort"`
	Destination string  `json:"destination"`
	Crate       int     `json:"crate"`
	Amount      int     `json:"amount"`
	XP          float64 `json:"xp"`
}

// --- port-reward-bags.json ---

// RewardBagsDoc is port-reward-bags.json.
type RewardBagsDoc struct {
	Source string          `json:"source"`
	Tiers  []RewardTierRow `json:"tiers"`
}

// RewardTierRow is one reward-bag tier.
type RewardTierRow struct {
	Size        string                     `json:"size"`
	TotalWeight int                        `json:"totalWeight"`
	LocalWeight int                        `json:"localWeight"`
	Shared      []RewardRollRow            `json:"shared"`
	Ports       map[string][]RewardRollRow `json:"ports"`
}

// RewardRollRow is one weighted reward roll (item is a
// gameval, resolved at load).
type RewardRollRow struct {
	Item   string `json:"item"`
	Min    int    `json:"min"`
	Max    int    `json:"max"`
	Weight int    `json:"weight"`
	// ItemID is Item resolved at load (-1 unresolved).
	ItemID int `json:"-"`
}

// --- sailing-salvage.json ---

// SalvageDoc is sailing-salvage.json.
type SalvageDoc struct {
	Comment       string                `json:"_comment"`
	SortPetChance float64               `json:"sortPetChance"`
	HookTiers     []string              `json:"hookTiers"`
	Wrecks        map[string]WreckRow   `json:"wrecks"`
	Salvage       map[string]SalvageRow `json:"salvage"`
	Sites         []SalvageSiteRow      `json:"sites"`
}

// WreckRow is one wreck type.
type WreckRow struct {
	Name           string       `json:"name"`
	Active         int          `json:"active"`
	Sunken         int          `json:"sunken"`
	Level          int          `json:"level"`
	XP             float64      `json:"xp"`
	Salvage        int          `json:"salvage"`
	DespawnSeconds int          `json:"despawnSeconds"`
	Success        [][2]int     `json:"success"`
	SalvageName    string       `json:"salvageName"`
	PetChance      float64      `json:"petChance"`
	InspectName    string       `json:"inspectName"`
	Seqs           WreckSeqsRow `json:"seqs"`
}

// WreckSeqsRow is a wreck's sequences.
type WreckSeqsRow struct {
	Idle       int `json:"idle"`
	SunkenIdle int `json:"sunkenIdle"`
	Sink       int `json:"sink"`
	Rise       int `json:"rise"`
}

// SalvageRow is one salvage item's sort table.
type SalvageRow struct {
	Name     string              `json:"name"`
	Level    int                 `json:"level"`
	XP       float64             `json:"xp"`
	Total    int                 `json:"total"`
	Clue     *SalvageClueRow     `json:"clue"`
	PreRolls []SalvagePreRollRow `json:"preRolls"`
	Table    []SalvageRollRow    `json:"table"`
}

// SalvageClueRow is a salvage clue roll.
type SalvageClueRow struct {
	Tier    string `json:"tier"`
	OneIn   int    `json:"oneIn"`
	PreRoll bool   `json:"preRoll"`
}

// SalvagePreRollRow is one salvage pre-roll.
type SalvagePreRollRow struct {
	Item          int    `json:"item"`
	Name          string `json:"name"`
	Min           int    `json:"min"`
	Max           int    `json:"max"`
	OneIn         int    `json:"oneIn"`
	CollectionLog bool   `json:"collectionLog"`
	UnlessOwned   []int  `json:"unlessOwned"`
}

// SalvageRollRow is one weighted salvage roll.
type SalvageRollRow struct {
	Item   int    `json:"item"`
	Name   string `json:"name"`
	Min    int    `json:"min"`
	Max    int    `json:"max"`
	Weight int    `json:"weight"`
}

// SalvageSiteRow is one wreck site.
type SalvageSiteRow struct {
	Type   string             `json:"type"`
	Active int                `json:"active"`
	Wrecks []SalvageSiteWreck `json:"wrecks"`
}

// SalvageSiteWreck is one wreck placement at a site.
type SalvageSiteWreck struct {
	X        int `json:"x"`
	Y        int `json:"y"`
	Z        int `json:"z"`
	Rotation int `json:"rotation"`
}

// --- sea-combat.json ---

// SeaCombatDoc is sea-combat.json.
type SeaCombatDoc struct {
	Sources     map[string]string `json:"_sources"`
	Cannonballs []CannonballRow   `json:"cannonballs"`
	Creatures   []SeaCreatureRow  `json:"creatures"`
}

// CannonballRow is one cannonball type.
type CannonballRow struct {
	Type       int    `json:"type"`
	Item       int    `json:"item"`
	Name       string `json:"name"`
	Accuracy   int    `json:"accuracy"`
	Strength   int    `json:"strength"`
	Projectile int    `json:"projectile"`
}

// SeaCreatureRow is one sea creature.
type SeaCreatureRow struct {
	NPC          int    `json:"npc"`
	Dead         int    `json:"dead"`
	Name         string `json:"name"`
	Reach        int    `json:"reach"`
	ImpactHeight int    `json:"impactHeight"`
}

// --- barracuda-trials.json ---

// TrialsDoc is barracuda-trials.json.
type TrialsDoc struct {
	Comment string     `json:"$comment"`
	Trials  []TrialRow `json:"trials"`
	Ranks   []string   `json:"ranks"`
}

// TrialRow is one Barracuda trial course.
type TrialRow struct {
	Key      string        `json:"key"`
	Intro    TrialIntroRow `json:"intro"`
	Name     string        `json:"name"`
	DBRow    int           `json:"dbrow"`
	Level    int           `json:"level"`
	Requires struct {
		StormResistance int `json:"stormResistance"`
		RapidResistance int `json:"rapidResistance"`
	} `json:"requires"`
	Master struct {
		NPC  int    `json:"npc"`
		Name string `json:"name"`
		Page string `json:"page"`
		Ship string `json:"ship"`
		Tile [2]int `json:"tile"`
	} `json:"master"`
	Ships []TrialShipRow `json:"ships"`
	Start PlacementRow   `json:"start"`
	Hint  struct {
		Ship   string `json:"ship"`
		Height int    `json:"height"`
	} `json:"hint"`
	CrateXP      int `json:"crateXp"`
	Collectables struct {
		First int `json:"first"`
		Count int `json:"count"`
	} `json:"collectables"`
	Coupon struct {
		Item   int     `json:"item"`
		Chance float64 `json:"chance"`
	} `json:"coupon"`
	Bounds struct {
		MinX int `json:"minX"`
		MaxX int `json:"maxX"`
		MinY int `json:"minY"`
		MaxY int `json:"maxY"`
	} `json:"bounds"`
	StormClouds [][2]int `json:"stormClouds"`
}

// TrialIntroRow is a trial intro cutscene.
type TrialIntroRow struct {
	Start      string           `json:"start"`
	Camera     []int            `json:"camera"`
	Objectives int              `json:"objectives"`
	Steps      []TrialIntroStep `json:"steps"`
}

// TrialIntroStep is one intro step.
type TrialIntroStep struct {
	Line   string            `json:"line"`
	Events []TrialIntroEvent `json:"events"`
}

// TrialIntroEvent is one intro camera event.
type TrialIntroEvent struct {
	At     int   `json:"at"`
	Camera []int `json:"camera"`
}

// TrialShipRow is one trial ship placement.
type TrialShipRow struct {
	ID    string            `json:"id"`
	FineX int               `json:"fineX"`
	FineY int               `json:"fineY"`
	Angle int               `json:"angle"`
	NPCs  []TrialShipNPCRow `json:"npcs"`
}

// TrialShipNPCRow is one NPC on a trial ship.
type TrialShipNPCRow struct {
	ID   int    `json:"id"`
	Tile [2]int `json:"tile"`
}

// --- pointer helpers for the generator's emitted literals ---

func intPtr(v int) *int           { return &v }
func boolPtr(v bool) *bool        { return &v }
func floatPtr(v float64) *float64 { return &v }
func stringPtr(v string) *string  { return &v }

// LoadFromCache builds the Tables from the transcribed rows,
// resolving name-keyed rows against the cache. It fails on an
// unresolvable name the way TS fails its load
// (SailingContent.Sailing.js:100-128).
// copyWorkbenchDoc copies the workbench recipes so load
// resolution never mutates the transcribed raw data.
func copyWorkbenchDoc(doc WorkbenchDoc) WorkbenchDoc {
	out := doc
	out.Recipes = map[string][]WorkbenchRecipeRow{}
	for category, recipes := range doc.Recipes {
		out.Recipes[category] = append([]WorkbenchRecipeRow(nil), recipes...)
	}
	return out
}

// copyRewardBagsDoc copies the reward-bag tiers so load
// resolution never mutates the transcribed raw data.
func copyRewardBagsDoc(doc RewardBagsDoc) RewardBagsDoc {
	out := RewardBagsDoc{Source: doc.Source}
	for _, tier := range doc.Tiers {
		copied := tier
		copied.Shared = append([]RewardRollRow(nil), tier.Shared...)
		copied.Ports = map[string][]RewardRollRow{}
		for port, rolls := range tier.Ports {
			copied.Ports[port] = append([]RewardRollRow(nil), rolls...)
		}
		out.Tiers = append(out.Tiers, copied)
	}
	return out
}

// copyCargoDoc copies the cargo doc's categories so load
// resolution never mutates the transcribed raw data.
func copyCargoDoc(doc CargoDoc) CargoDoc {
	out := CargoDoc{Tools: doc.Tools, Categories: map[string]CargoCategoryRow{}}
	for name, category := range doc.Categories {
		out.Categories[name] = category
	}
	return out
}

func LoadFromCache(defs *cache.CacheDefinitions) (*Tables, error) {
	if defs == nil {
		return nil, fmt.Errorf("sailing: LoadFromCache needs cache definitions")
	}
	t := &Tables{
		defs:              defs,
		Boats:             rawBoats,
		BoatByType:        map[string]*BoatTypeRow{},
		PartsXP:           rawPartsXP,
		BoatNames:         rawBoatNames,
		Cargo:             copyCargoDoc(rawCargo),
		CargoItemCategory: map[int]string{},
		Crew:              rawCrew,
		Schematics:        append([]SchematicRow(nil), rawSchematics...),
		Workbench:         copyWorkbenchDoc(rawWorkbench),
		StaticShips:       rawStaticShips,
		Charting:          rawCharting,
		PortTasks:         rawPortTasks,
		RewardBags:        copyRewardBagsDoc(rawRewardBags),
		Salvage:           rawSalvage,
		SeaCombat:         rawSeaCombat,
		Trials:            rawTrials,
	}
	for i := range t.Boats {
		t.BoatByType[t.Boats[i].Type] = &t.Boats[i]
	}
	// Merge ports with dock extras (SailingContent.Sailing.js:107-114).
	extras := map[string]*DockExtraRow{}
	for i := range rawDockExtras {
		extras[rawDockExtras[i].ID] = &rawDockExtras[i]
	}
	t.Ports = append([]PortRow(nil), rawPorts...)
	t.PortByID = map[string]*PortRow{}
	for i := range t.Ports {
		if extra, ok := extras[t.Ports[i].ID]; ok {
			t.Ports[i].Shipwright = extra.Shipwright
			t.Ports[i].ShipyardReturn = extra.ShipyardReturn
		}
		t.PortByID[t.Ports[i].ID] = &t.Ports[i]
	}
	if err := t.resolveCargoCategories(); err != nil {
		return nil, err
	}
	if err := t.resolveSchematics(); err != nil {
		return nil, err
	}
	if err := t.resolveWorkbench(); err != nil {
		return nil, err
	}
	if err := t.resolveRewardBags(); err != nil {
		return nil, err
	}
	return t, nil
}

// itemIDByName resolves an item display name to its id
// through the cache item definitions (Cargo.Sailing.js
// resolves category names the same way). It returns -1 when
// no item carries the name.
func (t *Tables) itemIDByName(name string) int {
	if t == nil || t.defs == nil {
		return -1
	}
	if id, ok := t.itemNameIndex()[name]; ok {
		return id
	}
	return -1
}

var itemNameIndexCache map[string]int

func (t *Tables) itemNameIndex() map[string]int {
	if itemNameIndexCache != nil {
		return itemNameIndexCache
	}
	index := map[string]int{}
	names, err := t.defs.GetObjNames()
	if err == nil {
		// Lowest id wins per display name, deterministically
		// (map iteration order is not).
		ids := make([]int, 0, len(names))
		for id := range names {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			if item := t.defs.GetItem(id); item != nil && item.Name != "" {
				if _, dup := index[item.Name]; !dup {
					index[item.Name] = id
				}
			}
		}
	}
	itemNameIndexCache = index
	return index
}

func (t *Tables) resolveCargoCategories() error {
	// TS categoryOf matches by the item's own name (Cargo
	// .Sailing.js:41-54): every item id carrying a listed
	// name — or a listed prefix — belongs to the category,
	// not one arbitrary id per name (duplicate display
	// names are common: noted variants, placeholders).
	byName := t.itemIDsByName()
	for key, cat := range t.Cargo.Categories {
		var ids []int
		for _, name := range cat.Names {
			matching := byName[name]
			if len(matching) == 0 {
				return fmt.Errorf("sailing: cargo category %q: item %q not in cache", key, name)
			}
			ids = append(ids, matching...)
		}
		for _, prefix := range cat.NamePrefixes {
			for name, matching := range byName {
				if strings.HasPrefix(name, prefix) {
					ids = append(ids, matching...)
				}
			}
		}
		sort.Ints(ids)
		for _, id := range ids {
			t.CargoItemCategory[id] = key
		}
		cat.ItemIDs = ids
		t.Cargo.Categories[key] = cat
	}
	return nil
}

// itemIDsByName indexes every cache item id by its display
// name (all ids per name).
func (t *Tables) itemIDsByName() map[string][]int {
	index := map[string][]int{}
	names, err := t.defs.GetObjNames()
	if err != nil {
		return index
	}
	for id := range names {
		if item := t.defs.GetItem(id); item != nil && item.Name != "" {
			index[item.Name] = append(index[item.Name], id)
		}
	}
	return index
}

func (t *Tables) resolveSchematics() error {
	for i := range t.Schematics {
		id, ok, err := t.defs.GetObjId(t.Schematics[i].Gameval)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("sailing: schematic %q: gameval %q not in cache", t.Schematics[i].Key, t.Schematics[i].Gameval)
		}
		t.Schematics[i].ItemID = id
	}
	return nil
}

func (t *Tables) resolveWorkbench() error {
	resolve := func(gameval string) (int, error) {
		id, ok, err := t.defs.GetObjId(gameval)
		if err != nil {
			return -1, err
		}
		if !ok {
			return -1, fmt.Errorf("sailing: workbench gameval %q not in cache", gameval)
		}
		return id, nil
	}
	for cat, recipes := range t.Workbench.Recipes {
		for i := range recipes {
			// The recipe's item is the product gameval; its
			// product field is display text ("some wooden
			// hull parts").
			product, err := resolve(recipes[i].Item)
			if err != nil {
				return err
			}
			recipes[i].ProductID = product
			mats := make([]WorkbenchMaterial, 0, len(recipes[i].Materials))
			for _, pair := range recipes[i].Materials {
				if len(pair) != 2 {
					return fmt.Errorf("sailing: workbench %s recipe %q: material pair has %d fields", cat, recipes[i].Item, len(pair))
				}
				gameval, _ := pair[0].(string)
				amount := 0
				switch n := pair[1].(type) {
				case float64:
					amount = int(n)
				case int:
					amount = n
				}
				id, err := resolve(gameval)
				if err != nil {
					return err
				}
				mats = append(mats, WorkbenchMaterial{Gameval: gameval, ItemID: id, Amount: amount})
			}
			recipes[i].MaterialIDs = mats
		}
		t.Workbench.Recipes[cat] = recipes
	}
	return nil
}

func (t *Tables) resolveRewardBags() error {
	resolveRows := func(rows []RewardRollRow) error {
		for i := range rows {
			id, ok, err := t.defs.GetObjId(rows[i].Item)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("sailing: reward bag item %q not in cache", rows[i].Item)
			}
			rows[i].ItemID = id
		}
		return nil
	}
	for ti := range t.RewardBags.Tiers {
		if err := resolveRows(t.RewardBags.Tiers[ti].Shared); err != nil {
			return err
		}
		for _, rows := range t.RewardBags.Tiers[ti].Ports {
			if err := resolveRows(rows); err != nil {
				return err
			}
		}
	}
	return nil
}

// sortedKeys returns a map's keys sorted (deterministic
// iteration for registrations and tests).
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// boatSpec builds the game.BoatSpec base for a boat type row
// (SailingContent.Sailing.js registers the boats.json row as
// the spec; the content fields ride along in BoatTypeRow).
func boatSpec(row *BoatTypeRow) game.BoatSpec {
	spec := game.BoatSpec{
		Type:           row.Type,
		ConfigID:       row.ConfigID,
		TemplateChunkX: row.TemplateChunkX,
		TemplateChunkY: row.TemplateChunkY,
		SizeX:          row.SizeX,
		SizeZ:          row.SizeZ,
		Hull: game.BoatHull{
			OffsetX: row.Hull.OffsetX,
			OffsetY: row.Hull.OffsetY,
			Width:   row.Hull.Width,
			Length:  row.Hull.Length,
		},
		DeckCentreX:  row.DeckCentreX,
		DeckCentreY:  row.DeckCentreY,
		DeckLevel:    row.DeckLevel,
		BoardingTile: game.DeckTile{X: row.BoardingTile.X, Y: row.BoardingTile.Y},
	}
	for _, tile := range row.WalkableDeck {
		spec.WalkableDeck = append(spec.WalkableDeck, game.DeckTile{X: tile.X, Y: tile.Y})
	}
	for _, loc := range row.Locs {
		spec.Locs = append(spec.Locs, deckLoc(loc))
	}
	return spec
}

// deckLoc converts a transcribed loc row to a game deck loc.
func deckLoc(row BoatLocRow) game.BoatDeckLoc {
	return game.BoatDeckLoc{
		ID:       row.ID,
		X:        row.X,
		Y:        row.Y,
		Level:    row.Level,
		Shape:    row.Shape,
		Rotation: row.Rotation,
		OpFlags:  row.OpFlags,
	}
}

// sailingDock converts a port row to the engine dock
// (SailingContent.Sailing.js:107-114).
func sailingDock(row *PortRow) game.SailingDock {
	dock := game.SailingDock{
		ID:           row.ID,
		MooringPoint: row.MooringPoint,
		Mooring: game.BoatPlacement{
			FineX: row.Mooring.FineX, FineY: row.Mooring.FineY,
			Level: row.Mooring.Level, Angle: row.Mooring.Angle,
		},
		Landing: landingLocation(row.Landing),
		TheName: row.TheName,
	}
	if row.Gangplank != nil {
		g := game.Location{X: row.Gangplank.X, Y: row.Gangplank.Y, Z: row.Gangplank.Z}
		dock.Gangplank = &g
	}
	if len(row.Moorings) > 0 {
		dock.Moorings = map[string]game.BoatPlacement{}
		for boatType, m := range row.Moorings {
			dock.Moorings[boatType] = game.BoatPlacement{
				FineX: m.FineX, FineY: m.FineY, Level: m.Level, Angle: m.Angle,
			}
		}
	}
	return dock
}

// landingLocation converts an optional landing tile.
func landingLocation(tile *Loc3Row) game.Location {
	if tile == nil {
		return game.Location{}
	}
	return game.Location{X: tile.X, Y: tile.Y, Z: tile.Z}
}

// portName is a port's display name for messages (theName
// with the id fallback, Sailing.ts board refusal).
func portName(row *PortRow) string {
	if row == nil {
		return ""
	}
	if row.TheName != "" {
		return row.TheName
	}
	if row.Name != "" {
		return row.Name
	}
	return row.ID
}

// normalizeName lower-cases and trims a display name for
// matching (the named-handler convention).
func normalizeName(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
