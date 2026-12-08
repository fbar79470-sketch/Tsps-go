package agentmcp

// spawnstore.go — the ordered-JSON spawn-file store (TS
// EditSpawnStore.AgentMcp.js parity). The definition files are
// large and hand-maintained, so a write must not reformat
// untouched entries: every entry stays on its own line, exactly
// as the file already had it, and the file keeps its line
// endings. Entries preserve key order end to end (parse ->
// compact key -> line lookup), numbers normalize the way
// JSON.stringify would print them.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// ---------- ordered JSON values ----------

// oval is one ordered JSON value: objects keep their key order,
// numbers keep their literal (normalized only when printed).
type oval struct {
	kind byte // 'o' object, 'a' array, 's' string, 'n' number, 'b' bool, '0' null
	obj  []opair
	arr  []*oval
	str  string
	num  string
	b    bool
}

type opair struct {
	k string
	v *oval
}

func ovalInt(n int) *oval       { return &oval{kind: 'n', num: strconv.Itoa(n)} }
func ovalString(s string) *oval { return &oval{kind: 's', str: s} }
func ovalBool(b bool) *oval     { return &oval{kind: 'b', b: b} }

// compact renders the value as JSON.stringify would: keys in
// order, no spaces, JS number formatting.
func (v *oval) compact() string {
	var sb strings.Builder
	v.writeCompact(&sb)
	return sb.String()
}

func (v *oval) writeCompact(sb *strings.Builder) {
	switch v.kind {
	case 'o':
		sb.WriteByte('{')
		for i, p := range v.obj {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(jsQuote(p.k))
			sb.WriteByte(':')
			p.v.writeCompact(sb)
		}
		sb.WriteByte('}')
	case 'a':
		sb.WriteByte('[')
		for i, e := range v.arr {
			if i > 0 {
				sb.WriteByte(',')
			}
			e.writeCompact(sb)
		}
		sb.WriteByte(']')
	case 's':
		sb.WriteString(jsQuote(v.str))
	case 'n':
		sb.WriteString(jsNumberString(v.num))
	case 'b':
		if v.b {
			sb.WriteString("true")
		} else {
			sb.WriteString("false")
		}
	default:
		sb.WriteString("null")
	}
}

// jsQuote is JSON.stringify's string quoting (no HTML escaping).
func jsQuote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(buf.String(), "\n")
}

// jsNumberString normalizes a JSON number literal the way
// JSON.stringify(Number(literal)) prints it.
func jsNumberString(lit string) string {
	f, err := strconv.ParseFloat(lit, 64)
	if err != nil {
		return lit
	}
	return jsFormatNumber(f)
}

// jsFormatNumber prints a float64 the way JS String(n) does for
// the magnitudes JSON files carry.
func jsFormatNumber(f float64) string {
	if f == 0 {
		return "0" // String(-0) is "0"
	}
	if f == math.Trunc(f) && math.Abs(f) < 1e21 {
		return strconv.FormatInt(int64(f), 10)
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	// Go pads exponents to two digits (1e-07); JS does not (1e-7).
	if i := strings.IndexByte(s, 'e'); i >= 0 {
		mant, exp := s[:i], s[i+1:]
		sign := ""
		if strings.HasPrefix(exp, "+") || strings.HasPrefix(exp, "-") {
			sign, exp = exp[:1], exp[1:]
		}
		exp = strings.TrimLeft(exp, "0")
		if exp == "" {
			exp = "0"
		}
		s = mant + "e" + sign + exp
	}
	return s
}

// parseOval reads one JSON value from dec, preserving object
// key order and number literals.
func parseOval(dec *json.Decoder) (*oval, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			v := &oval{kind: 'o'}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := kt.(string)
				val, err := parseOval(dec)
				if err != nil {
					return nil, err
				}
				// JSON.parse: a duplicate key keeps its first
				// position and its last value.
				replaced := false
				for i := range v.obj {
					if v.obj[i].k == key {
						v.obj[i].v = val
						replaced = true
						break
					}
				}
				if !replaced {
					v.obj = append(v.obj, opair{k: key, v: val})
				}
			}
			if _, err := dec.Token(); err != nil { // closing '}'
				return nil, err
			}
			return v, nil
		case '[':
			v := &oval{kind: 'a'}
			for dec.More() {
				val, err := parseOval(dec)
				if err != nil {
					return nil, err
				}
				v.arr = append(v.arr, val)
			}
			if _, err := dec.Token(); err != nil { // closing ']'
				return nil, err
			}
			return v, nil
		}
		return nil, fmt.Errorf("unexpected delimiter %q", string(t))
	case string:
		return &oval{kind: 's', str: t}, nil
	case json.Number:
		return &oval{kind: 'n', num: string(t)}, nil
	case float64:
		return &oval{kind: 'n', num: jsFormatNumber(t)}, nil
	case bool:
		return &oval{kind: 'b', b: t}, nil
	case nil:
		return &oval{kind: '0'}, nil
	}
	return nil, fmt.Errorf("unexpected token %T", tok)
}

// parseOvalText parses a complete JSON document.
func parseOvalText(data []byte) (*oval, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := parseOval(dec)
	if err != nil {
		return nil, err
	}
	// JSON.parse rejects trailing content.
	if tok, err := dec.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("unexpected trailing token %v", tok)
		}
		return nil, err
	}
	return v, nil
}

// intOf reads an oval as a JS integer-valued number: 1.0 counts,
// "1" does not (strict === parity).
func (v *oval) intOf() (int, bool) {
	if v == nil || v.kind != 'n' {
		return 0, false
	}
	f, err := strconv.ParseFloat(v.num, 64)
	if err != nil || f != math.Trunc(f) || f > math.MaxInt32*4 || f < -math.MaxInt32*4 {
		return 0, false
	}
	return int(f), true
}

// jsString renders the value the way a JS template literal
// would (`${value}`): missing reads "undefined".
func (v *oval) jsString() string {
	if v == nil {
		return "undefined"
	}
	switch v.kind {
	case 's':
		return v.str
	case 'n':
		return jsNumberString(v.num)
	case 'b':
		if v.b {
			return "true"
		}
		return "false"
	case '0':
		return "null"
	case 'a':
		parts := make([]string, len(v.arr))
		for i, e := range v.arr {
			if e.kind == '0' {
				parts[i] = ""
			} else {
				parts[i] = e.jsString()
			}
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// ---------- spawn entries ----------

// spawnEntry is one entry of a spawn file: a JSON object with
// its key order intact.
type spawnEntry struct {
	v *oval
}

func (e *spawnEntry) get(key string) *oval {
	if e == nil || e.v == nil || e.v.kind != 'o' {
		return nil
	}
	for _, p := range e.v.obj {
		if p.k == key {
			return p.v
		}
	}
	return nil
}

// intVal reads an integer field (strict-number parity).
func (e *spawnEntry) intVal(key string) (int, bool) {
	return e.get(key).intOf()
}

// strVal reads a string field.
func (e *spawnEntry) strVal(key string) (string, bool) {
	v := e.get(key)
	if v == nil || v.kind != 's' {
		return "", false
	}
	return v.str, true
}

// boolVal reports whether the field is exactly JSON true.
func (e *spawnEntry) boolVal(key string) bool {
	v := e.get(key)
	return v != nil && v.kind == 'b' && v.b
}

// raw is the entry as an ordered JSON value for result
// embedding: its compact form, marshaled verbatim.
func (e *spawnEntry) raw() any {
	return json.RawMessage(e.compact())
}

func (e *spawnEntry) compact() string {
	if e == nil || e.v == nil {
		return "null"
	}
	return e.v.compact()
}

// posField reads one field of the position object, nil when
// the entry has no usable position or field.
func (e *spawnEntry) posField(key string) *oval {
	p := e.get("position")
	if p == nil || p.kind != 'o' {
		return nil
	}
	for _, pr := range p.obj {
		if pr.k == key {
			return pr.v
		}
	}
	return nil
}

// orphanKey is clear_area's standing-set key for an entry:
// `${id}:${type ?? 10}:${x},${y},${z ?? 0}` — z defaults here
// (unlike the store's tile key), and fields render as JS
// template values.
func (e *spawnEntry) orphanKey() string {
	typ := e.get("type")
	typeText := "10"
	if typ != nil && typ.kind != '0' {
		typeText = typ.jsString()
	}
	zText := "0"
	if z := e.posField("z"); z != nil && z.kind != '0' {
		zText = z.jsString()
	}
	return e.get("id").jsString() + ":" + typeText + ":" +
		e.posField("x").jsString() + "," + e.posField("y").jsString() + "," + zText
}

// pos reads position{x,y,z}; hasZ reports a usable z. Missing
// coordinates read 0.
func (e *spawnEntry) pos() (x, y, z int, hasZ bool) {
	p := e.get("position")
	if p == nil || p.kind != 'o' {
		return 0, 0, 0, false
	}
	get := func(k string) *oval {
		for _, pr := range p.obj {
			if pr.k == k {
				return pr.v
			}
		}
		return nil
	}
	x, _ = get("x").intOf()
	y, _ = get("y").intOf()
	z, hasZ = get("z").intOf()
	return x, y, z, hasZ
}

// tileKey is the TS store key `${position.x},${position.y},
// ${position.z}`: z is NOT defaulted, so a z-less entry keys
// "x,y,undefined" and never matches a z query.
func (e *spawnEntry) tileKey() string {
	p := e.get("position")
	get := func(k string) *oval {
		if p == nil || p.kind != 'o' {
			return nil
		}
		for _, pr := range p.obj {
			if pr.k == k {
				return pr.v
			}
		}
		return nil
	}
	return get("x").jsString() + "," + get("y").jsString() + "," + get("z").jsString()
}

// typeOr is (entry.type ?? 10) with strict equality: a
// non-number type never equals a queried type.
func (e *spawnEntry) typeOr() int {
	v := e.get("type")
	if v == nil || v.kind == '0' {
		return 10
	}
	if n, ok := v.intOf(); ok {
		return n
	}
	return -1 << 30
}

// faceOr is (entry.face ?? 0), same strictness.
func (e *spawnEntry) faceOr() int {
	v := e.get("face")
	if v == nil || v.kind == '0' {
		return 0
	}
	if n, ok := v.intOf(); ok {
		return n
	}
	return -1 << 30
}

// levelOr is (entry.level ?? 0), same strictness.
func (e *spawnEntry) levelOr() int {
	v := e.get("level")
	if v == nil || v.kind == '0' {
		return 0
	}
	if n, ok := v.intOf(); ok {
		return n
	}
	return -1 << 30
}

// newObjectEntry builds {id, position:{x,y,z}, type, face,
// [remove:true,] source:"agent-mcp"} in that key order.
func newObjectEntry(id, x, y, z, typ, face int, remove bool) *spawnEntry {
	pos := &oval{kind: 'o', obj: []opair{
		{k: "x", v: ovalInt(x)},
		{k: "y", v: ovalInt(y)},
		{k: "z", v: ovalInt(z)},
	}}
	pairs := []opair{
		{k: "id", v: ovalInt(id)},
		{k: "position", v: pos},
		{k: "type", v: ovalInt(typ)},
		{k: "face", v: ovalInt(face)},
	}
	if remove {
		pairs = append(pairs, opair{k: "remove", v: ovalBool(true)})
	}
	pairs = append(pairs, opair{k: "source", v: ovalString("agent-mcp")})
	return &spawnEntry{v: &oval{kind: 'o', obj: pairs}}
}

// newNpcEntry builds {level, name, x, y, id, wanderRadius,
// source:"agent-mcp"} in that key order.
func newNpcEntry(level int, name string, x, y, id, wander int) *spawnEntry {
	return &spawnEntry{v: &oval{kind: 'o', obj: []opair{
		{k: "level", v: ovalInt(level)},
		{k: "name", v: ovalString(name)},
		{k: "x", v: ovalInt(x)},
		{k: "y", v: ovalInt(y)},
		{k: "id", v: ovalInt(id)},
		{k: "wanderRadius", v: ovalInt(wander)},
		{k: "source", v: ovalString("agent-mcp")},
	}}}
}

// ---------- file paths ----------

func objectSpawnsFile() string {
	if v := os.Getenv("AGENT_MCP_SPAWNS_FILE"); v != "" {
		return v
	}
	return "data/definitions/object-spawns.json"
}

func npcSpawnsFile() string {
	if v := os.Getenv("AGENT_MCP_NPC_SPAWNS_FILE"); v != "" {
		return v
	}
	return "data/definitions/npc-spawns.json"
}

func regionsDir() string {
	if v := os.Getenv("AGENT_MCP_REGIONS_DIR"); v != "" {
		return v
	}
	return "data/regions"
}

func stylesFile() string {
	if v := os.Getenv("AGENT_MCP_STYLES_FILE"); v != "" {
		return v
	}
	return "data/agentmcp/edit-styles.json"
}

func templatesDir() string {
	if v := os.Getenv("AGENT_MCP_TEMPLATES_DIR"); v != "" {
		return v
	}
	return "data/agentmcp/templates"
}

// ---------- read / write ----------

// readSpawnEntries is TS readEntries: a missing file reads as
// empty; a non-array document and any other failure are errors
// wrapped as `Cannot read <file>: ...`.
func readSpawnEntries(file string) ([]*spawnEntry, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []*spawnEntry{}, nil
		}
		return nil, fmt.Errorf("Cannot read %s: %v", file, err)
	}
	parsed, err := parseOvalText(data)
	if err != nil {
		return nil, fmt.Errorf("Cannot read %s: %v", file, err)
	}
	if parsed.kind != 'a' {
		return nil, fmt.Errorf("Cannot read %s: %s: expected a JSON array", file, file)
	}
	entries := make([]*spawnEntry, 0, len(parsed.arr))
	for _, el := range parsed.arr {
		entries = append(entries, &spawnEntry{v: el})
	}
	return entries, nil
}

// originalLines maps each one-line entry's compact JSON to the
// file's own line for it (first wins), so untouched entries
// keep their spacing.
func originalLines(original string) map[string]string {
	lines := map[string]string{}
	for _, line := range strings.Split(original, "\n") {
		line = strings.TrimSuffix(line, "\r")
		text := strings.TrimSpace(line)
		text = strings.TrimSuffix(text, ",")
		if !strings.HasPrefix(text, "{") {
			continue
		}
		parsed, err := parseOvalText([]byte(text))
		if err != nil {
			continue // a multi-line entry: written compact
		}
		key := parsed.compact()
		if _, seen := lines[key]; !seen {
			lines[key] = trimTrailingComma(line)
		}
	}
	return lines
}

// trimTrailingComma is line.replace(/,\s*$/, ""): the comma
// and any whitespace after it go; other trailing whitespace
// stays.
func trimTrailingComma(line string) string {
	i := len(line)
	for i > 0 && (line[i-1] == ' ' || line[i-1] == '\t' || line[i-1] == '\r' || line[i-1] == '\f' || line[i-1] == '\v') {
		i--
	}
	if i > 0 && line[i-1] == ',' {
		return line[:i-1]
	}
	return line
}

// writeSpawnEntries is TS writeEntries: line-preserving, with
// the file's own newline style and trailing-newline habit.
func writeSpawnEntries(file string, entries []*spawnEntry) error {
	newline := "\n"
	trailing := false
	lines := map[string]string{}
	if original, err := os.ReadFile(file); err == nil {
		text := string(original)
		if strings.Contains(text, "\r\n") {
			newline = "\r\n"
		}
		trailing = strings.HasSuffix(text, "\n")
		lines = originalLines(text)
	}
	lineFor := func(e *spawnEntry) string {
		key := e.compact()
		if line, ok := lines[key]; ok {
			return line
		}
		return "  " + key
	}
	var body string
	if len(entries) == 0 {
		body = "[]"
	} else {
		parts := make([]string, len(entries))
		for i, e := range entries {
			parts[i] = lineFor(e)
		}
		body = "[" + newline + strings.Join(parts, ","+newline) + newline + "]"
	}
	if trailing {
		body += newline
	}
	return os.WriteFile(file, []byte(body), 0o644)
}

func readObjectSpawns() ([]*spawnEntry, error) { return readSpawnEntries(objectSpawnsFile()) }
func writeObjectSpawns(entries []*spawnEntry) error {
	return writeSpawnEntries(objectSpawnsFile(), entries)
}
func readNpcSpawns() ([]*spawnEntry, error) { return readSpawnEntries(npcSpawnsFile()) }
func writeNpcSpawns(entries []*spawnEntry) error {
	return writeSpawnEntries(npcSpawnsFile(), entries)
}

// ---------- object-store operations ----------

// objMatches is the store's matches(): id, tile key, and
// (type ?? 10) all equal.
func objMatches(e *spawnEntry, id, x, y, z, typ int) bool {
	eid, ok := e.intVal("id")
	return ok && eid == id &&
		e.tileKey() == fmt.Sprintf("%d,%d,%d", x, y, z) &&
		e.typeOr() == typ
}

// objFind reports whether a placement entry for this object
// stands in the file (removal markers do not count). face < 0
// matches any face.
func objFind(entries []*spawnEntry, id, x, y, z, typ, face int) bool {
	for _, e := range entries {
		if objMatches(e, id, x, y, z, typ) && !e.boolVal("remove") &&
			(face < 0 || e.faceOr() == face) {
			return true
		}
	}
	return false
}

// objDropPlacement removes every placement entry for this
// object on this tile; reports whether anything changed.
func objDropPlacement(entries []*spawnEntry, id, x, y, z, typ int) ([]*spawnEntry, bool) {
	out := entries[:0]
	changed := false
	for _, e := range entries {
		if objMatches(e, id, x, y, z, typ) && !e.boolVal("remove") {
			changed = true
			continue
		}
		out = append(out, e)
	}
	return out, changed
}

// objDropReplaced removes placement entries for other objects
// (or this one at another face) in the tile's slot; returns
// how many went.
func objDropReplaced(entries []*spawnEntry, id, x, y, z, typ, face int) ([]*spawnEntry, int) {
	tile := fmt.Sprintf("%d,%d,%d", x, y, z)
	out := entries[:0]
	dropped := 0
	for _, e := range entries {
		eid, _ := e.intVal("id")
		if e.boolVal("remove") || e.tileKey() != tile || e.typeOr() != typ ||
			(eid == id && e.faceOr() == face) {
			out = append(out, e)
			continue
		}
		dropped++
	}
	return out, dropped
}

// objDropRemoval removes removal markers for this object on
// this tile; reports whether anything changed.
func objDropRemoval(entries []*spawnEntry, id, x, y, z, typ int) ([]*spawnEntry, bool) {
	out := entries[:0]
	changed := false
	for _, e := range entries {
		if objMatches(e, id, x, y, z, typ) && e.boolVal("remove") {
			changed = true
			continue
		}
		out = append(out, e)
	}
	return out, changed
}

// npcFind reports whether an NPC spawn entry stands at this
// tile ((level ?? 0) === z).
func npcFind(entries []*spawnEntry, id, x, y, z int) bool {
	for _, e := range entries {
		eid, okID := e.intVal("id")
		ex, okX := e.intVal("x")
		ey, okY := e.intVal("y")
		if okID && okX && okY && eid == id && ex == x && ey == y && e.levelOr() == z {
			return true
		}
	}
	return false
}
