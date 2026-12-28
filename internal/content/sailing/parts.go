package sailing

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
)

// Boat parts: a boat's core parts (hull, keel, sails, helm),
// its cosmetic ones (trim, flag, eternal brazier) and what
// they make of it, read from the cache's sailing tables: each
// boat type's row (table 166) lists its part options by tier,
// and each option row gives the part's loc, Sailing and
// Construction levels, materials and stats row (table 164).
// Construction XP isn't in the cache; it comes from the OSRS
// Wiki (sailing-parts.json, transcribed in tables_data.go).
// Port of BoatParts.Sailing.js.

type partColumns struct {
	list         int
	sailing      int
	construction int
	materials    int
	stats        int
	loc          [2]int
	hasLoc       bool
}

// Where each part's option list and fields are, per part
// table. The lists are table 166's keel_option (24),
// hull_option (25), sail_option (26) and steering_option
// (28; rev 241 added sail_pattern_option at 27).
var partColumnsByPart = map[string]partColumns{
	"hull": {list: 25, sailing: 7, construction: 8, materials: 12, stats: 13},
	"keel": {list: 24, sailing: 6, construction: 7, materials: 11, stats: 12, loc: [2]int{3, 1}, hasLoc: true},
	// Table 179 lost its three interact_* columns in rev 241: loc 15 -> 12, facility_stats 16 -> 13.
	"sails": {list: 26, sailing: 6, construction: 7, materials: 11, stats: 13, loc: [2]int{12, 0}, hasLoc: true},
	"helm":  {list: 28, sailing: 9, construction: 10, materials: 14, stats: 15, loc: [2]int{6, 1}, hasLoc: true},
}

// Parts are the core parts, in upstream order.
var coreParts = []string{"hull", "keel", "sails", "helm"}

type cosmeticColumns struct {
	list         int
	sailing      int
	construction int
	materials    int
	loc          int
	value        int
	stats        int
}

// The parts built once rather than by tier: table 166's
// flag_option (29), trim_option (30) and brazier_option
// (31), and their rows' fields (tables 184, 186, 185). Loc
// is the [coord, id, rotation, shape] tuple's column. A
// trim's value is its position in the list (the first seven
// are "No trim", one per hull tier); a flag's is its row's
// column 13; the brazier's 1.
var cosmeticColumnsByPart = map[string]cosmeticColumns{
	"trim":    {list: 30, sailing: 5, construction: 6, materials: 10, loc: 2},
	"flag":    {list: 29, sailing: 6, construction: 7, materials: 11, loc: 5, value: 13},
	"brazier": {list: 31, sailing: 7, construction: 8, materials: 12, loc: 6, stats: 13},
}

var cosmeticParts = []string{"trim", "flag", "brazier"}

// unpaintedTrims: "No trim" rows, one per hull tier, come
// first in a trim list.
const unpaintedTrims = 7

// keptMaterials are the flags' fabric rolls, needed to build
// one and kept (Wiki: Flags).
var keptMaterials = map[int]bool{31734: true, 31746: true, 31758: true}

// typeRecoveryFee is the boat type row column: the recovery
// fee.
const typeRecoveryFee = 18

// Stats row (table 164) columns.
const (
	statHitpoints            = 0
	statArmour               = 10
	statStormResistance      = 21
	statRapidResistance      = 22
	statBaseSpeed            = 24
	statSpeedCap             = 25
	statExtraAcceleration    = 26
	statSpeedBoostDuration   = 27
	statCrystalFleckedResist = 30
	statIcySeasResistance    = 32
)

// baseAcceleration is acceleration without camphor-or-better
// sails (0.5 tiles).
const baseAcceleration = 64

// dbRow reads one cache db row, nil when missing.
func (t *Tables) dbRow(id int) *cache.DbRowType {
	if t == nil || t.defs == nil || id < 0 {
		return nil
	}
	row, err := t.defs.GetDbRow(id)
	if err != nil {
		return nil
	}
	return row
}

// colInts reads a db column as ints (non-numeric entries
// dropped, as TS reads them as non-numbers).
func colInts(row *cache.DbRowType, column int) []int {
	if row == nil {
		return nil
	}
	var out []int
	for _, value := range row.Column(column) {
		switch v := value.(type) {
		case int32:
			out = append(out, int(v))
		case int:
			out = append(out, v)
		}
	}
	return out
}

func colIntAt(row *cache.DbRowType, column, index int) (int, bool) {
	values := colInts(row, column)
	if index < 0 || index >= len(values) {
		return 0, false
	}
	return values[index], true
}

func (t *Tables) typeRow(boatType string) *cache.DbRowType {
	row, ok := t.BoatByType[boatType]
	if !ok {
		return nil
	}
	return t.dbRow(row.SidepanelBoatType)
}

// partOptions returns a boat type's options for a part, by
// tier (empty when it has none, like a raft's keel).
func (t *Tables) partOptions(boatType, part string) []int {
	columns, ok := partColumnsByPart[part]
	if !ok {
		return nil
	}
	return colInts(t.typeRow(boatType), columns.list)
}

func tierOf(boat *game.OwnedBoat, part string) int {
	if boat == nil {
		return 0
	}
	switch part {
	case "hull":
		return boat.Parts.Hull
	case "keel":
		return boat.Parts.Keel
	case "sails":
		return boat.Parts.Sails
	case "helm":
		return boat.Parts.Helm
	}
	return 0
}

// builtPart returns the option row a boat has built for a
// part, or nil.
func (t *Tables) builtPart(boat *game.OwnedBoat, part string) *cache.DbRowType {
	options := t.partOptions(boat.Type, part)
	tier := tierOf(boat, part)
	if tier < 0 || tier >= len(options) {
		return nil
	}
	return t.dbRow(options[tier])
}

func (t *Tables) partStats(boat *game.OwnedBoat, part string) *cache.DbRowType {
	row := t.builtPart(boat, part)
	if row == nil {
		return nil
	}
	stats := row.Int(partColumnsByPart[part].stats, -1)
	if stats < 0 {
		return nil
	}
	return t.dbRow(stats)
}

// brazierStats returns the built eternal brazier's stats
// row, if the boat has one.
func (t *Tables) brazierStats(boat *game.OwnedBoat) *cache.DbRowType {
	row := t.builtCosmetic(boat, "brazier")
	if row == nil {
		return nil
	}
	stats := row.Int(cosmeticColumnsByPart["brazier"].stats, -1)
	if stats < 0 {
		return nil
	}
	return t.dbRow(stats)
}

// BoatStats is a boat's stats from its parts.
type BoatStats struct {
	Hitpoints                int
	Armour                   int
	BaseSpeed                int
	SpeedCap                 int
	Acceleration             int
	SpeedBoostDuration       int
	StormResistance          int
	RapidResistance          int
	CrystalFleckedResistance int
	IcySeasResistance        int
}

func statValue(row *cache.DbRowType, column int) int {
	if row == nil {
		return 0
	}
	return row.Int(column)
}

// statsFromParts combines the part stats rows: HP is the
// hull's plus the keel's, and so on.
func statsFromParts(hull, keel, sails, helm, brazier *cache.DbRowType) BoatStats {
	return BoatStats{
		Hitpoints:                statValue(hull, statHitpoints) + statValue(keel, statHitpoints),
		Armour:                   statValue(keel, statArmour),
		BaseSpeed:                statValue(hull, statBaseSpeed),
		SpeedCap:                 statValue(hull, statSpeedCap),
		Acceleration:             baseAcceleration + statValue(sails, statExtraAcceleration),
		SpeedBoostDuration:       statValue(sails, statSpeedBoostDuration),
		StormResistance:          statValue(sails, statStormResistance),
		RapidResistance:          statValue(helm, statRapidResistance),
		CrystalFleckedResistance: statValue(keel, statCrystalFleckedResist),
		IcySeasResistance:        statValue(brazier, statIcySeasResistance),
	}
}

// boatStats returns the boat's stats from its parts.
func (t *Tables) boatStats(boat *game.OwnedBoat) BoatStats {
	return statsFromParts(
		t.partStats(boat, "hull"),
		t.partStats(boat, "keel"),
		t.partStats(boat, "sails"),
		t.partStats(boat, "helm"),
		t.brazierStats(boat),
	)
}

// boatStatsForRow returns a temporary boat's stats from its
// authored type row's parts, without any owned boat slot or
// tiers.
func (t *Tables) boatStatsForRow(typeRowID int) (BoatStats, bool) {
	row := t.dbRow(typeRowID)
	if row == nil {
		return BoatStats{}, false
	}
	parts := make([]*cache.DbRowType, 0, 4)
	for _, part := range coreParts {
		columns := partColumnsByPart[part]
		options := colInts(row, columns.list)
		if len(options) == 0 {
			return BoatStats{}, false
		}
		option := t.dbRow(options[0])
		if option == nil {
			return BoatStats{}, false
		}
		statsID := option.Int(columns.stats, -1)
		// Like partStats, an existing option can have no stats reference.
		if statsID < 0 {
			parts = append(parts, nil)
			continue
		}
		stats := t.dbRow(statsID)
		if stats == nil {
			return BoatStats{}, false
		}
		parts = append(parts, stats)
	}
	return statsFromParts(parts[0], parts[1], parts[2], parts[3], nil), true
}

// partTiers is the sidepanel's and login's part values; an
// unpainted trim follows the hull, as captured.
type partTierValues struct {
	Hull, Keel, Sail, Steering, Trim, Flag, Brazier int
}

func partTiers(boat *game.OwnedBoat) partTierValues {
	values := partTierValues{
		Hull:     tierOf(boat, "hull"),
		Keel:     tierOf(boat, "keel"),
		Sail:     tierOf(boat, "sails"),
		Steering: tierOf(boat, "helm"),
		Trim:     trimOf(boat),
	}
	if boat.Parts.Flag != nil {
		values.Flag = *boat.Parts.Flag
	}
	if boat.Parts.Brazier != nil {
		values.Brazier = *boat.Parts.Brazier
	}
	return values
}

// trimOf returns the trim's position in the type's trim
// list: the paint applied, or the hull's own "No trim".
func trimOf(boat *game.OwnedBoat) int {
	if boat.Parts.Trim != nil {
		return *boat.Parts.Trim
	}
	return tierOf(boat, "hull")
}

// cosmeticOptions returns a cosmetic part's option list for
// a boat type (empty when it has none, like a raft's trims).
func (t *Tables) cosmeticOptions(boatType, part string) []int {
	columns, ok := cosmeticColumnsByPart[part]
	if !ok {
		return nil
	}
	return colInts(t.typeRow(boatType), columns.list)
}

// cosmeticValue returns what an option sets its part to: a
// trim's list position, a flag's number, the brazier's 1.
func (t *Tables) cosmeticValue(part string, optionRow int, options []int) int {
	switch part {
	case "trim":
		for i, row := range options {
			if row == optionRow {
				return i
			}
		}
		return -1
	case "flag":
		row := t.dbRow(optionRow)
		if row == nil {
			return 0
		}
		return row.Int(cosmeticColumnsByPart["flag"].value, 0)
	default:
		return 1
	}
}

// builtCosmetic returns the row of the cosmetic part a boat
// has built, or nil.
func (t *Tables) builtCosmetic(boat *game.OwnedBoat, part string) *cache.DbRowType {
	options := t.cosmeticOptions(boat.Type, part)
	var option *int
	if part == "trim" {
		value := trimOf(boat)
		if value >= 0 && value < len(options) {
			option = &options[value]
		}
	} else {
		var value int
		switch part {
		case "flag":
			if boat.Parts.Flag != nil {
				value = *boat.Parts.Flag
			}
		case "brazier":
			if boat.Parts.Brazier != nil {
				value = *boat.Parts.Brazier
			}
		}
		if value > 0 {
			for _, row := range options {
				if t.cosmeticValue(part, row, options) == value {
					found := row
					option = &found
					break
				}
			}
		}
	}
	if option == nil {
		return nil
	}
	return t.dbRow(*option)
}

// cosmeticLoc returns a cosmetic part's loc on the deck,
// from its row's [coord, id, rotation, shape]: the coord is
// a tile of the type's base template, so the deck tile is
// it less the template's corner.
func cosmeticLoc(base *BoatTypeRow, part string, row *cache.DbRowType) (game.BoatDeckLoc, bool) {
	values := colInts(row, cosmeticColumnsByPart[part].loc)
	if len(values) < 4 {
		return game.BoatDeckLoc{}, false
	}
	coord, id, rotation, shape := values[0], values[1], values[2], values[3]
	return game.BoatDeckLoc{
		ID:       id,
		X:        ((coord >> 14) & 0x3fff) - base.TemplateChunkX*8,
		Y:        (coord & 0x3fff) - base.TemplateChunkY*8,
		Level:    coord >> 28,
		Shape:    shape,
		Rotation: rotation,
	}, true
}

// isCapsized reports whether a lost boat went down at 0
// hitpoints (capsized) rather than being left at sea by a
// teleport, Escape or death: its port shows "capsized" and
// its recovery costs more.
func (t *Tables) isCapsized(boat *game.OwnedBoat) bool {
	return boat != nil && boat.Location.Kind == game.BoatLocationSunk && boat.Damage > 0 &&
		float64(t.boatStats(boat).Hitpoints)-boat.Damage <= 0
}

// recoveryFee returns a shipwright's fee for recovering the
// boat (OSRS Wiki, Shipwright): the type's base fee (a
// quarter of its price) plus 5% of it per hull tier above
// wooden, and half of it again when the boat capsized,
// rounded down.
func (t *Tables) recoveryFee(boat *game.OwnedBoat) int {
	base := 0
	if row := t.typeRow(boat.Type); row != nil {
		base = row.Int(typeRecoveryFee)
	}
	twentieths := 20 + tierOf(boat, "hull")
	if t.isCapsized(boat) {
		twentieths += 10
	}
	return (base * twentieths) / 20
}

var sailMaterialPattern = regexp.MustCompile(`(?i)and (\w+) sails`)

// sailClothFor returns the sail cloth that goes with the
// built sails: the option's name says its material ("Teak
// mast and canvas sails"), and boats.json sailCloths has
// that material's cloth loc for the boat's size.
func (t *Tables) sailClothFor(boat *game.OwnedBoat, base *BoatTypeRow) (int, bool) {
	row := t.builtPart(boat, "sails")
	if row == nil {
		return 0, false
	}
	match := sailMaterialPattern.FindStringSubmatch(row.String(0))
	if match == nil {
		return 0, false
	}
	cloth, ok := base.SailCloths[strings.ToLower(match[1])]
	return cloth, ok
}

// specFor builds a boat's spec from its parts: the deck
// template's column is the hull tier (8 tiles a tier), each
// part loc is its option's, and the trim's model follows
// the hull. It is the game.SpecResolver this package
// installs.
func (t *Tables) specFor(boat game.OwnedBoat, base game.BoatSpec) game.BoatSpec {
	row, ok := t.BoatByType[boat.Type]
	if !ok {
		return base
	}
	hull := tierOf(&boat, "hull")
	var paint *cache.DbRowType
	if boat.Parts.Trim != nil {
		paint = t.builtCosmetic(&boat, "trim")
	}
	locs := make([]game.BoatDeckLoc, 0, len(row.Locs)+2)
	for _, loc := range row.Locs {
		out := deckLoc(loc)
		switch {
		case loc.Part == "trim":
			id := loc.ID + hull
			if paint != nil {
				if painted, ok := colIntAt(paint, cosmeticColumnsByPart["trim"].loc, 1); ok {
					id = painted
				}
			}
			out.ID = id
		case loc.Part == "sailCloth":
			if cloth, ok := t.sailClothFor(&boat, row); ok {
				out.ID = cloth
			}
		default:
			columns, known := partColumnsByPart[loc.Part]
			if known && columns.hasLoc {
				if partRow := t.builtPart(&boat, loc.Part); partRow != nil {
					if id, ok := colIntAt(partRow, columns.loc[0], columns.loc[1]); ok {
						out.ID = id
					}
				}
			}
		}
		locs = append(locs, out)
	}
	for _, part := range []string{"flag", "brazier"} {
		partRow := t.builtCosmetic(&boat, part)
		if partRow == nil {
			continue
		}
		if loc, ok := cosmeticLoc(row, part, partRow); ok {
			locs = append(locs, loc)
		}
	}
	stats := t.boatStats(&boat)
	spec := base
	spec.TemplateChunkX = row.TemplateChunkX + hull
	spec.Locs = locs
	if spec.Stats == nil {
		spec.Stats = &game.BoatSpecStats{}
	}
	if stats.BaseSpeed != 0 {
		spec.Stats.BaseSpeed = intPtr(stats.BaseSpeed)
	} else {
		spec.Stats.BaseSpeed = nil
	}
	if stats.SpeedCap != 0 {
		spec.Stats.SpeedCap = intPtr(stats.SpeedCap)
	} else {
		spec.Stats.SpeedCap = nil
	}
	if stats.SpeedBoostDuration != 0 {
		spec.Stats.SpeedBoostDuration = intPtr(stats.SpeedBoostDuration)
	} else {
		spec.Stats.SpeedBoostDuration = nil
	}
	spec.Stats.Acceleration = intPtr(stats.Acceleration)
	return spec
}

// boatOption is the part and tier (a cosmetic part's value)
// a customisation option row is for. A "No trim" option has
// no tier: building it takes the paint off (Tier nil).
type boatOption struct {
	Part string
	Tier *int
}

// optionFor resolves a customisation option row (the Build
// trigger's argument).
func (t *Tables) optionFor(boat *game.OwnedBoat, optionRow int) (boatOption, bool) {
	for _, part := range coreParts {
		for tier, row := range t.partOptions(boat.Type, part) {
			if row == optionRow {
				return boatOption{Part: part, Tier: intPtr(tier)}, true
			}
		}
	}
	for _, part := range cosmeticParts {
		options := t.cosmeticOptions(boat.Type, part)
		found := false
		for _, row := range options {
			if row == optionRow {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		tier := t.cosmeticValue(part, optionRow, options)
		if part == "trim" && tier < unpaintedTrims {
			return boatOption{Part: part}, true
		}
		return boatOption{Part: part, Tier: intPtr(tier)}, true
	}
	return boatOption{}, false
}

// hasBuilt reports whether the boat already has that option
// built.
func hasBuilt(boat *game.OwnedBoat, option boatOption) bool {
	if option.Part == "trim" {
		if option.Tier == nil {
			return boat.Parts.Trim == nil
		}
		return boat.Parts.Trim != nil && *boat.Parts.Trim == *option.Tier
	}
	if option.Tier == nil {
		return false
	}
	switch option.Part {
	case "flag":
		return boat.Parts.Flag != nil && *boat.Parts.Flag == *option.Tier
	case "brazier":
		return boat.Parts.Brazier != nil && *boat.Parts.Brazier == *option.Tier
	default:
		return tierOf(boat, option.Part) == *option.Tier
	}
}

// withOption returns the boat's parts once an option is
// built.
func withOption(boat *game.OwnedBoat, option boatOption) game.BoatParts {
	parts := boat.Parts
	switch option.Part {
	case "hull":
		parts.Hull = *option.Tier
	case "keel":
		parts.Keel = *option.Tier
	case "sails":
		parts.Sails = *option.Tier
	case "helm":
		parts.Helm = *option.Tier
	case "trim":
		parts.Trim = option.Tier
	case "flag":
		parts.Flag = option.Tier
	case "brazier":
		parts.Brazier = option.Tier
	}
	return parts
}

// buildRequirements is what building an option needs:
// levels and materials as [item, count] pairs.
type buildRequirements struct {
	Name         string
	Sailing      int
	Construction int
	Materials    [][2]int
}

func requirementsFromRow(row *cache.DbRowType, sailingCol, constructionCol, materialsCol int) buildRequirements {
	req := buildRequirements{Sailing: 1, Construction: 1}
	if row == nil {
		return req
	}
	req.Name = row.String(0)
	req.Sailing = row.Int(sailingCol, 1)
	req.Construction = row.Int(constructionCol, 1)
	flat := colInts(row, materialsCol)
	for i := 0; i+1 < len(flat); i += 2 {
		req.Materials = append(req.Materials, [2]int{flat[i], flat[i+1]})
	}
	return req
}

// requirementsOf returns what building a part option needs.
func (t *Tables) requirementsOf(part string, optionRow int) buildRequirements {
	row := t.dbRow(optionRow)
	if columns, ok := partColumnsByPart[part]; ok {
		return requirementsFromRow(row, columns.sailing, columns.construction, columns.materials)
	}
	columns := cosmeticColumnsByPart[part]
	return requirementsFromRow(row, columns.sailing, columns.construction, columns.materials)
}

// constructionXp returns a build's Construction XP (Wiki);
// taking a trim's paint off gives none (ours).
func (t *Tables) constructionXp(boatType, part string, tier *int) float64 {
	if _, cosmetic := cosmeticColumnsByPart[part]; cosmetic {
		if tier == nil {
			return 0
		}
		return t.PartsXP.CosmeticXP[boatType][part]
	}
	if tier == nil {
		return 0
	}
	tiers := t.PartsXP.ConstructionXP[boatType][part]
	if *tier < 0 || *tier >= len(tiers) {
		return 0
	}
	return tiers[*tier]
}
