package construction

import (
	"encoding/json"
	"fmt"

	"osrs-go-server/internal/game"
)

// Construction types: the runtime shapes slices B/C/D build on
// (PHASE60_PLAN.md §4.1) plus the raw transcribed rows the
// generator emits into tables_data.go. The raw rows mirror the
// upstream JSONs field for field (with encoding/json tags), so
// the round-trip tests in tables_test.go can decode the upstream
// files into these same types and compare with reflect.DeepEqual.
//
// The house save itself is a map[string]any, never a Go struct:
// the persist layer rejects structs
// (persist/attributes.go: validateAttributeValue) and decodes
// loaded saves as map[string]any with float64 numbers — the
// farming precedent (internal/content/farming/farming.go). House
// and RoomSave below are runtime wrappers over that map.

// intPtr returns a pointer to its argument, for generated
// literals of optional JSON numbers.
func intPtr(v int) *int { return &v }

// boolPtr returns a pointer to its argument, for generated
// literals of optional JSON booleans.
func boolPtr(v bool) *bool { return &v }

// numInt converts a JSON number (float64 from a loaded save,
// int/int64 in memory) or a cache param (int32) to int — the
// farming numInt precedent.
func numInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

// numInt64 converts a JSON number or a cache param (int32) to
// int64 — the farming numInt64 precedent.
func numInt64(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int32:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

// ---------------------------------------------------------------------------
// Raw transcribed rows (one per upstream JSON file)
// ---------------------------------------------------------------------------

// FurnitureMaterial is one furniture.json materials entry
// (data/furniture.json): an item, an amount, and/or a source
// (a non-item source such as "NAILS" or an upgrade source such
// as "HEAD_DISPLAY_TEAK").
type FurnitureMaterial struct {
	ItemID *int   `json:"itemId"`
	Amount int    `json:"amount"`
	Source string `json:"source"`
}

// FurnitureRow is one furniture.json row
// (data/furniture.json, 482 rows): the hand data — key,
// experience, cache menu row, build animation, built locs,
// materials — with the level/menu item only for the rows the
// cache has no menu row for (the storage units).
type FurnitureRow struct {
	Key                   string              `json:"key"`
	Experience            int                 `json:"experience"`
	MenuRowID             *int                `json:"menuRowId"`
	BuildAnimationID      int                 `json:"buildAnimationId"`
	BuildSound            *bool               `json:"buildSound"`
	ObjectIDs             []int               `json:"objectIds"`
	Materials             []FurnitureMaterial `json:"materials"`
	Level                 *int                `json:"level"`
	MenuItemID            *int                `json:"menuItemId"`
	SavesAs               string              `json:"savesAs"`
	SecondSkillExperience *int                `json:"secondSkillExperience"`
	FarmingExperience     *int                `json:"farmingExperience"`
	Tool                  string              `json:"tool"`
}

// HotspotRow is one hotspots.json row (data/hotspots.json, 146
// rows): a hotspot space, its loc variants, and the buildable
// keys it offers.
type HotspotRow struct {
	Key        string   `json:"key"`
	ObjectIDs  []int    `json:"objectIds"`
	Buildables []string `json:"buildables"`
}

// RoomRow is one rooms.json row (data/rooms.json, 28 rows): a
// room type, its cache room id, its template chunk, and its
// hotspot keys.
type RoomRow struct {
	Key          string   `json:"key"`
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	SourceChunkX int      `json:"sourceChunkX"`
	SourceChunkY int      `json:"sourceChunkY"`
	Outdoors     bool     `json:"outdoors"`
	Basement     bool     `json:"basement"`
	Hotspots     []string `json:"hotspots"`
}

// HouseStyleRow is one house-styles.json row
// (data/house-styles.json, 13 rows): a house style's cost,
// level, wall/window locs, door hotspot locs, door locs
// (unmirrored/mirrored, closed then open —
// Estate.Construction.js), loading jingle, and optional
// blueprint item name / holiday.
type HouseStyleRow struct {
	Name          string `json:"name"`
	Level         int    `json:"level"`
	Cost          int    `json:"cost"`
	Wall          int    `json:"wall"`
	Window        int    `json:"window"`
	DoorHotspots  []int  `json:"doorHotspots"`
	Doors         []int  `json:"doors"`
	Holiday       string `json:"holiday"`
	Blueprint     string `json:"blueprint"`
	LoadingJingle *int   `json:"loadingJingle"`
}

// HouseLocationRow is one house-locations.json row
// (data/house-locations.json, 9 rows): a house location — id,
// name, level, cost, portal loc, advert-board loc, exit tile.
type HouseLocationRow struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Level  int    `json:"level"`
	Cost   int    `json:"cost"`
	Portal int    `json:"portal"`
	Board  int    `json:"board"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
}

// ServantLine is one [text, chathead] dialogue line from
// servants.json.
type ServantLine struct {
	Text     string
	Chathead string
}

// ServantLines is one situation's lines in servants.json: either
// a single [text, chathead] pair or a list of them.
type ServantLines []ServantLine

// UnmarshalJSON decodes a single pair or a list of pairs.
func (l *ServantLines) UnmarshalJSON(data []byte) error {
	var single []string
	if err := json.Unmarshal(data, &single); err == nil {
		if len(single) != 2 {
			return fmt.Errorf("construction: servant line wants [text, chathead], got %d strings", len(single))
		}
		*l = ServantLines{{Text: single[0], Chathead: single[1]}}
		return nil
	}
	var multi [][]string
	if err := json.Unmarshal(data, &multi); err != nil {
		return err
	}
	out := make(ServantLines, 0, len(multi))
	for _, pair := range multi {
		if len(pair) != 2 {
			return fmt.Errorf("construction: servant line wants [text, chathead], got %d strings", len(pair))
		}
		out = append(out, ServantLine{Text: pair[0], Chathead: pair[1]})
	}
	*l = out
	return nil
}

// ServantSpeaker is one speaker's lines in servants.json
// ("player", a poh_servant_* NPC, or "chief"): situation ->
// lines, plus the _wiki list naming the situations whose words
// come from Wiki transcripts.
type ServantSpeaker struct {
	Lines map[string]ServantLines
	Wiki  []string
}

// UnmarshalJSON splits the _wiki list out of the situation map.
func (s *ServantSpeaker) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	s.Lines = make(map[string]ServantLines, len(raw))
	for key, value := range raw {
		if key == "_wiki" {
			if err := json.Unmarshal(value, &s.Wiki); err != nil {
				return err
			}
			continue
		}
		var lines ServantLines
		if err := json.Unmarshal(value, &lines); err != nil {
			return fmt.Errorf("construction: servant speaker %q: %w", key, err)
		}
		s.Lines[key] = lines
	}
	return nil
}

// ServantsDoc is servants.json: the speakers (player, the five
// servant NPCs by gameval name, chief) and the plain-string
// messages map.
type ServantsDoc struct {
	Speakers map[string]ServantSpeaker
	Messages map[string]string
}

// UnmarshalJSON splits the speakers from the messages map
// (skipping the _comment provenance string and the messages
// _wiki list).
func (d *ServantsDoc) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	d.Speakers = make(map[string]ServantSpeaker, len(raw))
	d.Messages = make(map[string]string)
	for key, value := range raw {
		switch key {
		case "_comment":
			continue
		case "messages":
			var msgs map[string]json.RawMessage
			if err := json.Unmarshal(value, &msgs); err != nil {
				return err
			}
			for mkey, mvalue := range msgs {
				if mkey == "_wiki" {
					continue
				}
				var str string
				if err := json.Unmarshal(mvalue, &str); err != nil {
					return fmt.Errorf("construction: servants messages %q: %w", mkey, err)
				}
				d.Messages[mkey] = str
			}
		default:
			var speaker ServantSpeaker
			if err := json.Unmarshal(value, &speaker); err != nil {
				return fmt.Errorf("construction: servants speaker %q: %w", key, err)
			}
			d.Speakers[key] = speaker
		}
	}
	return nil
}

// FlatpackPair is one [buildable key, flatpack item id] pair in
// workbench.json categories.
type FlatpackPair struct {
	Buildable string
	ItemID    int
}

// UnmarshalJSON decodes a [key, item id] pair.
func (p *FlatpackPair) UnmarshalJSON(data []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &p.Buildable); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &p.ItemID)
}

// WorkbenchCategory is one workbench.json category: a name and
// its furniture in build-menu order with flatpack item ids.
type WorkbenchCategory struct {
	Name      string         `json:"name"`
	Flatpacks []FlatpackPair `json:"flatpacks"`
}

// WorkbenchData is workbench.json: benches (buildable key ->
// max furniture level) and categories.
type WorkbenchData struct {
	Benches    map[string]int      `json:"benches"`
	Categories []WorkbenchCategory `json:"categories"`
}

// ClockMaterial is one [item, amount] clockmaker material in
// workshop.json: the item is an item id or an item-name string
// (e.g. "FUR").
type ClockMaterial struct {
	ItemID   int
	ItemName string
	Amount   int
}

// UnmarshalJSON decodes an [item-or-name, amount] pair.
func (m *ClockMaterial) UnmarshalJSON(data []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	var id int
	if err := json.Unmarshal(pair[0], &id); err == nil {
		m.ItemID = id
	} else {
		var name string
		if err := json.Unmarshal(pair[0], &name); err != nil {
			return err
		}
		m.ItemName = name
	}
	return json.Unmarshal(pair[1], &m.Amount)
}

// ClockmakerProduct is one workshop.json clockmaker product:
// the made item, the Crafting level, its materials, and the
// missing-materials message.
type ClockmakerProduct struct {
	Item      int             `json:"item"`
	Level     int             `json:"level"`
	Materials []ClockMaterial `json:"materials"`
	Missing   string          `json:"missing"`
}

// ClockmakerData is workshop.json's clockmaker section: the
// Crafting XP per product, the bench menus (bench loc id ->
// options), the "More..." options, the toy/horsey names, and
// the products.
type ClockmakerData struct {
	Experience int                          `json:"experience"`
	Menus      map[int][]string             `json:"menus"`
	More       []string                     `json:"more"`
	Toys       []string                     `json:"toys"`
	Horseys    []string                     `json:"horseys"`
	Products   map[string]ClockmakerProduct `json:"products"`
}

// WorkshopData is workshop.json: tool stores (rack loc id ->
// tool item names in menu order) and the clockmaker's bench.
type WorkshopData struct {
	ToolStores map[int][]string `json:"toolStores"`
	Clockmaker ClockmakerData   `json:"clockmaker"`
}

// MahoganyData is mahogany-homes.json: planks per furniture
// piece, the steel-bar repair pieces, client pronouns, client
// NPC gameval names, client descriptions, and client home
// areas [minX, minY, maxX, maxY].
type MahoganyData struct {
	Planks       map[string]int    `json:"planks"`
	SteelRepairs []string          `json:"steelRepairs"`
	Pronouns     map[string]string `json:"pronouns"`
	Clients      map[string]string `json:"clients"`
	Descriptions map[string]string `json:"descriptions"`
	Areas        map[string][4]int `json:"areas"`
}

// WorldLectern is one lectern.json worldLecterns row (world
// lectern loc id -> the enum it lists, the spellbook it serves,
// and its material item name).
type WorldLectern struct {
	EnumID    int    `json:"enumId"`
	Spellbook string `json:"spellbook"`
	Material  string `json:"material"`
}

// RuneCost is one [rune item name, amount] pair in a lectern
// tablet's runes.
type RuneCost struct {
	Rune   string
	Amount int
}

// UnmarshalJSON decodes a [rune, amount] pair.
func (r *RuneCost) UnmarshalJSON(data []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &r.Rune); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &r.Amount)
}

// LecternTablet is one lectern.json tablets row (tablet item id
// -> Magic level, Magic XP, and runes; every tablet also takes
// one soft clay — Lectern.Construction.js). Experience is
// fractional for the teleport-other tablets (e.g. 55.5).
type LecternTablet struct {
	Level      int        `json:"level"`
	Experience float64    `json:"experience"`
	Runes      []RuneCost `json:"runes"`
}

// LecternData is lectern.json: world lecterns, house lecterns
// (buildable key -> lectern loc id), and tablets.
type LecternData struct {
	WorldLecterns map[int]WorldLectern  `json:"worldLecterns"`
	Lecterns      map[string]int        `json:"lecterns"`
	Tablets       map[int]LecternTablet `json:"tablets"`
}

// KitchenItem is one [name, item id] larder/shelf entry in
// kitchen.json.
type KitchenItem struct {
	Name   string
	ItemID int
}

// UnmarshalJSON decodes a [name, item id] pair.
func (k *KitchenItem) UnmarshalJSON(data []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &k.Name); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &k.ItemID)
}

// KitchenBarrel is one kitchen.json barrels row: the barrel
// item id, the drink name, and the fill sound id.
type KitchenBarrel struct {
	ItemID  int
	Name    string
	SoundID int
}

// UnmarshalJSON decodes an [item id, name, sound id] triple.
func (b *KitchenBarrel) UnmarshalJSON(data []byte) error {
	var triple [3]json.RawMessage
	if err := json.Unmarshal(data, &triple); err != nil {
		return err
	}
	if err := json.Unmarshal(triple[0], &b.ItemID); err != nil {
		return err
	}
	if err := json.Unmarshal(triple[1], &b.Name); err != nil {
		return err
	}
	return json.Unmarshal(triple[2], &b.SoundID)
}

// KitchenData is kitchen.json: larders and shelves (buildable
// key -> unlimited items) and barrels (buildable key -> drink).
type KitchenData struct {
	Larders map[string][]KitchenItem `json:"larders"`
	Shelves map[string][]KitchenItem `json:"shelves"`
	Barrels map[string]KitchenBarrel `json:"barrels"`
}

// JewelleryBox is one jewellery-box.json boxes row: the box
// tier and its teleport slots.
type JewelleryBox struct {
	Tier  int `json:"tier"`
	Slots int `json:"slots"`
}

// JewelleryDestination is one jewellery-box.json destinations
// row: the jewellery kind and its label, in the box's own
// client-script order.
type JewelleryDestination struct {
	Jewellery string `json:"jewellery"`
	Label     string `json:"label"`
}

// JewelleryData is jewellery-box.json: boxes by display name
// and destinations.
type JewelleryData struct {
	Boxes        map[string]JewelleryBox `json:"boxes"`
	Destinations []JewelleryDestination  `json:"destinations"`
}

// TrophyXP is one trophy-experience.json row: the XP mounting
// the head pays, by skill (CONSTRUCTION, SLAYER, FISHING, or
// combat skills under "combat"). The alchemical hydra head has
// no row (an empty object in the JSON).
type TrophyXP struct {
	Construction *int           `json:"CONSTRUCTION"`
	Slayer       *int           `json:"SLAYER"`
	Fishing      *int           `json:"FISHING"`
	Combat       map[string]int `json:"combat"`
}

// HolidayDecoration is one holiday-decorations.json decorations
// row: a plantable decoration — its item/loc gameval names, the
// plant/dig sequences and ticks, whether it rotates, and its
// messages.
type HolidayDecoration struct {
	Key        string            `json:"key"`
	Item       string            `json:"item"`
	Loc        string            `json:"loc"`
	PlantSeq   string            `json:"plantSeq"`
	DigSeq     string            `json:"digSeq"`
	PlantTicks int               `json:"plantTicks"`
	DigTicks   int               `json:"digTicks"`
	Rotatable  bool              `json:"rotatable"`
	Messages   map[string]string `json:"messages"`
	Source     string            `json:"source"`
}

// HolidayData is holiday-decorations.json: the decorations.
type HolidayData struct {
	Decorations []HolidayDecoration `json:"decorations"`
}

// ChunkCoord is one template-chunks.json chunk: a template
// chunk coordinate (tile-chunk coordinates, not map-square
// coordinates — Data.Construction.js).
type ChunkCoord struct {
	SourceChunkX int `json:"sourceChunkX"`
	SourceChunkY int `json:"sourceChunkY"`
}

// TemplateChunksData is template-chunks.json: the blank/roof/
// floor chunks used when no saved room occupies a grid square.
type TemplateChunksData struct {
	GroundFloor   ChunkCoord `json:"groundFloor"`
	BasementFloor ChunkCoord `json:"basementFloor"`
	Blank         ChunkCoord `json:"blank"`
	RoofStraight  ChunkCoord `json:"roofStraight"`
	RoofThreeWay  ChunkCoord `json:"roofThreeWay"`
	RoofFourWay   ChunkCoord `json:"roofFourWay"`
}

// LayoutsData is data/Layouts.Construction.js: Mahogany Homes
// hotspot layouts — client -> tier (Beginner, Novice, Adept,
// Expert) -> layout strings. Each digit identifies the work at
// the corresponding con_contract_hotspot_<1..8>_display index:
// 0 untouched, 1 repair, 3 remove and rebuild.
type LayoutsData map[string][][]string

// WorklistData is data/Worklist.Construction.js: the Mahogany
// Homes work vocabulary — wood tiers, furniture singular/
// plural names, and repair names.
type WorklistData struct {
	Woods     []string
	Furniture map[string][2]string
	Repairs   map[string]string
}

// ---------------------------------------------------------------------------
// Resolved runtime types (cache overlay applied in tables.go)
// ---------------------------------------------------------------------------

// Material is one resolved build material: an item id and
// amount, and/or a non-item source ("NAILS" for any nails —
// Data.Construction.js:19-27 — or an upgrade source such as
// "HEAD_DISPLAY_TEAK", kept from the hand data).
type Material struct {
	ItemID int
	Amount int
	Source string
}

// LevelPair is one cache client-stat/level pair
// (Data.Construction.js cacheLevels:28-44).
type LevelPair struct {
	StatID int
	Level  int
}

// Buildable is one resolved furniture piece: the hand data
// with the cache's fields on top (Data.Construction.js:46-60)
// — name, level, menu item, materials and hidden flag from DB
// table furniture (110); experience, built locs, build
// animation, tools and upgrade source from furniture.json.
type Buildable struct {
	Key              string
	Name             string
	Level            int
	SecondaryLevels  []LevelPair
	InvalidLevels    bool
	Experience       int
	MenuRowID        int
	MenuItemID       int
	BuildAnimationID int
	// BuildSound is false only when the hand data says so
	// (buildSound: false — pieces prayed into place play no
	// hammer sound, House.Construction.js:1357); nil in the
	// hand data means the sound plays.
	NoBuildSound bool
	ObjectIDs    []int
	Materials    []Material
	// Level is the hand level when the cache has no menu row
	// for the piece (the storage units, furniture.json).
	HandLevel *int
	SavesAs   string
	// SecondSkillExperience is the second skill's XP for the
	// armour stands / rune cases (furniture.json).
	SecondSkillExperience int
	FarmingExperience     int
	Tool                  string
	Hidden                bool
}

// Hotspot is one resolved hotspot space: its key, its loc
// variants, and the buildable keys it offers.
type Hotspot struct {
	Key        string
	ObjectIDs  []int
	Buildables []string
}

// Room is one resolved room type: the hand data (key, cache
// room id, name, template chunk, flags, hotspot keys) with
// level and cost from DB table poh_room (111)
// (Data.Construction.js:70-78).
type Room struct {
	Key          string
	ID           int
	Name         string
	Level        int
	Cost         int
	SourceChunkX int
	SourceChunkY int
	Outdoors     bool
	Basement     bool
	Hotspots     []string
}

// HouseStyle is one resolved house style (house-styles.json):
// cost, level, wall/window locs, door hotspot locs, door locs,
// loading jingle, and the blueprint item id (0 when the style
// has no blueprint).
type HouseStyle struct {
	Name            string
	Level           int
	Cost            int
	Wall            int
	Window          int
	DoorHotspots    []int
	Doors           []int
	Holiday         string
	Blueprint       string
	BlueprintItemID int
	LoadingJingle   int
}

// HouseLocation is one house location (house-locations.json):
// id, name, level, cost, portal loc, advert-board loc, and
// the exit tile (houseExit is the location's (x, y, 0) —
// Estate.Construction.js).
type HouseLocation struct {
	ID     int
	Name   string
	Level  int
	Cost   int
	Portal int
	Board  int
	X      int
	Y      int
}

// ServantDef is one servant type (Servants.Construction.js:20-25):
// the NPC gameval key, its resolved NPC id, the varbit type,
// the Construction level to hire, the wage, the bank-trip
// capacity, the task ticks, and the food item (resolved id +
// display name).
type ServantDef struct {
	Key      string
	NPCID    int
	Type     int
	Level    int
	Wage     int
	Capacity int
	Ticks    int
	FoodID   int
	FoodName string
}

// House is the runtime house: the save map plus the live
// fields Slice B fills in on enter (owner, building mode).
// The save map is the persisted value under HOUSE_ATTRIBUTE;
// House never copies it into a struct.
type House struct {
	Save         map[string]any
	Owner        *game.Player
	BuildingMode bool
}

// RoomSave is a map-backed accessor for one room cell of the
// house save's rooms grid (StorageState.Construction.js):
// {roomKey, rotation, furniture: {hotspotKey: buildableKey}}.
type RoomSave struct {
	m map[string]any
}

// Key returns the room's key ("" when the cell is empty).
func (r *RoomSave) Key() string {
	if r == nil || r.m == nil {
		return ""
	}
	key, _ := r.m["roomKey"].(string)
	return key
}

// Rotation returns the room's rotation (0 when unset).
func (r *RoomSave) Rotation() int {
	if r == nil || r.m == nil {
		return 0
	}
	return numInt(r.m["rotation"])
}

// Furniture returns the buildable key built on a hotspot
// ("" when nothing is built there).
func (r *RoomSave) Furniture(hotspotKey string) string {
	if r == nil || r.m == nil {
		return ""
	}
	furniture, _ := r.m["furniture"].(map[string]any)
	if furniture == nil {
		return ""
	}
	key, _ := furniture[hotspotKey].(string)
	return key
}

// SetFurniture records the buildable key built on a hotspot
// ("" removes it).
func (r *RoomSave) SetFurniture(hotspotKey, buildableKey string) {
	if r == nil || r.m == nil {
		return
	}
	furniture, _ := r.m["furniture"].(map[string]any)
	if furniture == nil {
		furniture = map[string]any{}
		r.m["furniture"] = furniture
	}
	if buildableKey == "" {
		delete(furniture, hotspotKey)
		return
	}
	furniture[hotspotKey] = buildableKey
}

// FurnitureMap returns the room's hotspot -> buildable map.
func (r *RoomSave) FurnitureMap() map[string]string {
	out := map[string]string{}
	if r == nil || r.m == nil {
		return out
	}
	furniture, _ := r.m["furniture"].(map[string]any)
	for key, value := range furniture {
		if str, ok := value.(string); ok {
			out[key] = str
		}
	}
	return out
}

// Raw returns the underlying save map for the room cell.
func (r *RoomSave) Raw() map[string]any {
	if r == nil {
		return nil
	}
	return r.m
}
