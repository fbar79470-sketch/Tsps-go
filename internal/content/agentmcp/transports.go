package agentmcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// transports.go — loader + requirement evaluation for the
// Tyler-approved transports.json import (generated from the
// Shortest Path RuneLite plugin, BSD-2). Rows are positional
// arrays mapped by the file's columns list (upstream
// TravelRoutes.AgentMcp.js:94-108):
//
//	[from, to, menu, id, skills, items, quests, varbits, varps,
//	 ticks, info]
//
// Trailing nulls may be omitted. from/to are [x,y,z] tiles;
// menu is "<Option> <Name>"; id is a loc OR NPC id (the file
// does not distinguish — the executor resolves objects first,
// then NPCs, then by name, TS parity).

// Tile is a world tile (x, y, plane).
type Tile struct {
	X int `json:"x"`
	Y int `json:"y"`
	Z int `json:"z"`
}

func (t Tile) key() int64 {
	return int64(t.Z)*268435456 + int64(t.X)*16384 + int64(t.Y)
}

// Chebyshev returns the Chebyshev distance in x/y (plane ignored),
// the metric the TS planners use.
func (t Tile) Chebyshev(o Tile) int {
	dx := t.X - o.X
	if dx < 0 {
		dx = -dx
	}
	dy := t.Y - o.Y
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

// Transport is one directed transport row. Reverse trips are
// separate rows in the file.
type Transport struct {
	Type    string // transports, agility_shortcuts, boats, ...
	From    Tile
	To      Tile
	Menu    string // "<Option> <Name>"
	ID      int    // loc or NPC id; -1 when the row's id is null
	Skills  string // "30 Agility;50 Strength" or ""
	Items   string // requirement grammar, see unmetRequirements
	Quests  string // ";"-joined quest names or ""
	Varbits string // "538=1;9653>709" or ""
	Varps   string
	Ticks   int    // ride duration; -1 when null
	Info    string // destination label for multi-destination menus

	// MapDoor marks synthetic door edges built from the live map
	// (doorAt): always usable, requirements bypassed (TS parity).
	MapDoor bool
	// ObjectTile is the map-door's object tile (MapDoor only).
	ObjectTile Tile
}

// Key is the trip-failure identity (Travel.AgentMcp.js:41).
func (t *Transport) Key() string {
	return fmt.Sprintf("%s:%d,%d,%d>%d,%d,%d:%s",
		t.Type, t.From.X, t.From.Y, t.From.Z, t.To.X, t.To.Y, t.To.Z, t.Menu)
}

// Cost is the planner edge cost (TravelRoutes:186):
// max(1, ticks ?? chebSpan, span<=1 ? 4 : 0) — doors cost at
// least 4 so open paths are preferred; long rides cost their
// ticks.
func (t *Transport) Cost() int {
	span := t.From.Chebyshev(t.To)
	cost := span
	if t.Ticks >= 0 {
		cost = t.Ticks
	}
	if span <= 1 && cost < 4 {
		cost = 4
	}
	if cost < 1 {
		cost = 1
	}
	return cost
}

// TransportIndex is the parsed transports.json: rows indexed by
// exact origin tile, plus the item-group table the requirement
// grammar resolves against.
type TransportIndex struct {
	byOrigin   map[int64][]*Transport
	byType     map[string]int
	all        []*Transport
	ItemGroups map[string][]int
}

// Total returns the number of transport rows.
func (ix *TransportIndex) Total() int { return len(ix.all) }

// CountByType returns the row count for one transport type.
func (ix *TransportIndex) CountByType(typ string) int { return ix.byType[typ] }

// All returns every row (file order per type, types sorted for
// determinism).
func (ix *TransportIndex) All() []*Transport { return ix.all }

// At returns the transports departing exactly from tile t.
func (ix *TransportIndex) At(t Tile) []*Transport { return ix.byOrigin[t.key()] }

type transportsFile struct {
	ItemGroups map[string][]int             `json:"itemGroups"`
	Columns    []string                     `json:"columns"`
	Transports map[string][]json.RawMessage `json:"transports"`
}

// ParseTransports parses transports.json bytes into an index.
func ParseTransports(raw []byte) (*TransportIndex, error) {
	var file transportsFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("parsing transports.json: %w", err)
	}
	ix := &TransportIndex{
		byOrigin:   map[int64][]*Transport{},
		byType:     map[string]int{},
		ItemGroups: file.ItemGroups,
	}
	if ix.ItemGroups == nil {
		ix.ItemGroups = map[string][]int{}
	}
	types := make([]string, 0, len(file.Transports))
	for typ := range file.Transports {
		types = append(types, typ)
	}
	sort.Strings(types)
	for _, typ := range types {
		for i, rawRow := range file.Transports[typ] {
			tr, err := parseTransportRow(typ, rawRow)
			if err != nil {
				return nil, fmt.Errorf("transports.json %s row %d: %w", typ, i, err)
			}
			ix.all = append(ix.all, tr)
			ix.byType[typ]++
			k := tr.From.key()
			ix.byOrigin[k] = append(ix.byOrigin[k], tr)
		}
	}
	return ix, nil
}

func parseTransportRow(typ string, raw json.RawMessage) (*Transport, error) {
	var cols []json.RawMessage
	if err := json.Unmarshal(raw, &cols); err != nil {
		return nil, err
	}
	if len(cols) < 3 {
		return nil, fmt.Errorf("row has %d columns, want at least 3", len(cols))
	}
	get := func(i int) json.RawMessage {
		if i < len(cols) {
			return cols[i]
		}
		return nil
	}
	from, err := parseTile(get(0))
	if err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	to, err := parseTile(get(1))
	if err != nil {
		return nil, fmt.Errorf("to: %w", err)
	}
	tr := &Transport{Type: typ, From: from, To: to, ID: -1, Ticks: -1}
	if err := json.Unmarshal(get(2), &tr.Menu); err != nil {
		return nil, fmt.Errorf("menu: %w", err)
	}
	if v := get(3); v != nil && string(v) != "null" {
		if err := json.Unmarshal(v, &tr.ID); err != nil {
			return nil, fmt.Errorf("id: %w", err)
		}
	}
	str := func(i int, dst *string) error {
		v := get(i)
		if v == nil || string(v) == "null" {
			return nil
		}
		return json.Unmarshal(v, dst)
	}
	for _, s := range []struct {
		i   int
		dst *string
	}{{4, &tr.Skills}, {5, &tr.Items}, {6, &tr.Quests}, {7, &tr.Varbits}, {8, &tr.Varps}, {10, &tr.Info}} {
		if err := str(s.i, s.dst); err != nil {
			return nil, fmt.Errorf("column %d: %w", s.i, err)
		}
	}
	if v := get(9); v != nil && string(v) != "null" {
		if err := json.Unmarshal(v, &tr.Ticks); err != nil {
			return nil, fmt.Errorf("ticks: %w", err)
		}
	}
	return tr, nil
}

func parseTile(raw json.RawMessage) (Tile, error) {
	var parts []int
	if err := json.Unmarshal(raw, &parts); err != nil {
		return Tile{}, err
	}
	if len(parts) != 3 {
		return Tile{}, fmt.Errorf("tile has %d components, want 3", len(parts))
	}
	return Tile{X: parts[0], Y: parts[1], Z: parts[2]}, nil
}

// requirementState is the player-side view unmetRequirements
// evaluates against. Implemented by the tool context over live
// player state.
type requirementState interface {
	// SkillLevel returns the player's current (boosted) level
	// for a skill name, case-insensitive; ok=false for an
	// unknown skill name.
	SkillLevel(name string) (level int, ok bool)
	// ItemCount returns inventory+equipment count for an item id.
	ItemCount(id int) int
	// QuestComplete reports quest completion by display name.
	QuestComplete(name string) bool
	Varbit(id int) int
	Varp(id int) int
	// Unlock answers a named UNLOCK_* requirement (canoe axe,
	// Karamja elite diary). Unknown unlocks are false.
	Unlock(name string) bool
}

// unmetRequirements returns the requirement reasons a transport
// is not usable, mirroring TravelRoutes unmetRequirements
// (TR:208-242) + the executor's unlock handling (T:92-112).
// Empty means usable.
func (ix *TransportIndex) unmetRequirements(tr *Transport, st requirementState) []string {
	var reasons []string
	// Skills: ";"-joined "<level> <SkillName>".
	for _, entry := range splitReq(tr.Skills) {
		lvlStr, name, found := strings.Cut(entry, " ")
		lvl, err := strconv.Atoi(strings.TrimSpace(lvlStr))
		if !found || err != nil {
			reasons = append(reasons, "skill "+entry+" (unknown here)")
			continue
		}
		current, ok := st.SkillLevel(strings.TrimSpace(name))
		if !ok {
			reasons = append(reasons, "skill "+entry+" (unknown here)")
		} else if current < lvl {
			reasons = append(reasons, entry)
		}
	}
	// Items: "&" groups (ALL), "|" options (ANY), "NAME=qty".
	if strings.TrimSpace(tr.Items) != "" {
		cleaned := strings.ToUpper(strings.ReplaceAll(tr.Items, " ", ""))
		for _, group := range strings.Split(cleaned, "&") {
			if !ix.itemGroupMet(group, st) {
				reasons = append(reasons, "items "+group)
			}
		}
	}
	// Quests: ";"-joined names.
	for _, name := range splitReq(tr.Quests) {
		if !st.QuestComplete(name) {
			reasons = append(reasons, "quest "+name)
		}
	}
	reasons = append(reasons, varReqReasons(tr.Varbits, "varbit", st.Varbit)...)
	reasons = append(reasons, varReqReasons(tr.Varps, "varp", st.Varp)...)
	return reasons
}

func splitReq(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ";")
	out := parts[:0]
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (ix *TransportIndex) itemGroupMet(group string, st requirementState) bool {
	for _, option := range strings.Split(group, "|") {
		if option == "" {
			continue
		}
		name, qtyStr, _ := strings.Cut(option, "=")
		// UNLOCK_<NAME> options are account unlocks (stored
		// canoe axe, diary), answered by the unlock queries.
		if strings.HasPrefix(name, "UNLOCK_") {
			if st.Unlock(strings.TrimPrefix(name, "UNLOCK_")) {
				return true
			}
			continue
		}
		// TS: required = Number(quantity) || 0 — a missing or
		// zero quantity means "none held".
		qty := 0
		if q, err := strconv.Atoi(qtyStr); err == nil {
			qty = q
		}
		held := 0
		for _, id := range ix.itemIDsFor(name) {
			held += st.ItemCount(id)
		}
		if qty == 0 {
			if held == 0 {
				return true
			}
			continue
		}
		if held >= qty {
			return true
		}
	}
	return false
}

func (ix *TransportIndex) itemIDsFor(name string) []int {
	if ids, ok := ix.ItemGroups[name]; ok {
		return ids
	}
	if id, err := strconv.Atoi(name); err == nil {
		return []int{id}
	}
	return nil
}

// varReqReasons evaluates "538=1;9653>709" entries. "@"
// (cooldown) and non-matching entries are silently skipped
// (TS parity). Operators: = > < compare; & means
// (value & wanted) != 0.
func varReqReasons(spec, kind string, get func(int) int) []string {
	var reasons []string
	for _, entry := range splitReq(spec) {
		id, op, want, ok := parseVarReq(entry)
		if !ok {
			continue
		}
		value := get(id)
		met := false
		switch op {
		case '=':
			met = value == want
		case '>':
			met = value > want
		case '<':
			met = value < want
		case '&':
			met = value&want != 0
		}
		if !met {
			reasons = append(reasons, fmt.Sprintf("%s %s (is %d)", kind, entry, value))
		}
	}
	return reasons
}

func parseVarReq(entry string) (id int, op byte, want int, ok bool) {
	i := 0
	for i < len(entry) && entry[i] >= '0' && entry[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(entry) {
		return 0, 0, 0, false
	}
	op = entry[i]
	if op != '=' && op != '&' && op != '@' && op != '<' && op != '>' {
		return 0, 0, 0, false
	}
	if op == '@' {
		return 0, 0, 0, false // cooldown entries skipped
	}
	id, err1 := strconv.Atoi(entry[:i])
	want, err2 := strconv.Atoi(entry[i+1:])
	if err1 != nil || err2 != nil {
		return 0, 0, 0, false
	}
	return id, op, want, true
}
