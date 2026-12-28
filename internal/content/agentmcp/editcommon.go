package agentmcp

// editcommon.go — the helpers the Edit* slices share:
// definition lookups, rectangle normalization, JS Number(),
// and the plane-major object scan. Bounds errors carry the TS
// message text verbatim.

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// placement is one object placement in a build batch.
type placement struct{ ID, X, Y, Z, Type, Face int }

// objDef resolves an object definition through the Store.
func objDef(id int) (*definition.ObjectDefinition, bool) {
	if rt.seams.Store == nil {
		return nil, false
	}
	return rt.seams.Store.Object(id)
}

// objName is the definition name, "" with no definition.
func objName(id int) string {
	if def, ok := objDef(id); ok && def != nil {
		return def.Name()
	}
	return ""
}

// objInteractive reports def.HasActions().
func objInteractive(id int) bool {
	if def, ok := objDef(id); ok && def != nil {
		return def.HasActions()
	}
	return false
}

// objSizeXY is the definition footprint, defaulting to 1x1.
func objSizeXY(id int) (int, int) {
	if def, ok := objDef(id); ok && def != nil {
		return def.SizeX(), def.SizeY()
	}
	return 1, 1
}

// objectCount is the cache object count (0 with no Defs seam).
func objectCount() int {
	if rt.seams.Defs == nil {
		return 0
	}
	return rt.seams.Defs.GetCounts().Objects
}

// npcCount is the cache NPC count (0 with no Defs seam).
func npcCount() int {
	if rt.seams.Defs == nil {
		return 0
	}
	return rt.seams.Defs.GetCounts().NPCs
}

// objectRegistry is the live object registry, nil-safe.
func objectRegistry() *game.ObjectRegistry {
	if rt.seams.World == nil {
		return nil
	}
	return rt.seams.World.GameObjects()
}

// normalizeRectEdit normalizes a rectangle and bounds-checks
// it in TS order (x1, x2, y1, y2 against the normalized
// corners), capping the area at 4096 tiles.
func normalizeRectEdit(x1, y1, x2, y2 int) (minX, minY, maxX, maxY int, err error) {
	minX, maxX = min(x1, x2), max(x1, x2)
	minY, maxY = min(y1, y2), max(y1, y2)
	for _, nv := range []struct {
		name  string
		value int
	}{{"x1", minX}, {"x2", maxX}, {"y1", minY}, {"y2", maxY}} {
		if nv.value < 0 || nv.value > 16383 {
			return 0, 0, 0, 0, fmt.Errorf("Tile %s=%d is outside the world (0-16383)", nv.name, nv.value)
		}
	}
	tiles := (maxX - minX + 1) * (maxY - minY + 1)
	if tiles > 4096 {
		return 0, 0, 0, 0, fmt.Errorf("Rectangle covers %d tiles; split it under 4096", tiles)
	}
	return minX, minY, maxX, maxY, nil
}

var jsDecimalRe = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// jsNumber is JS Number(s): ok=false means NaN. Trims
// whitespace, "" reads 0, 0x/0b/0o literals (unsigned, as JS
// requires), decimal with optional sign/fraction/exponent,
// and the Infinity spellings.
func jsNumber(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return 0, true
	}
	switch t {
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}
	if len(t) > 2 && t[0] == '0' {
		var base int
		switch t[1] {
		case 'x', 'X':
			base = 16
		case 'b', 'B':
			base = 2
		case 'o', 'O':
			base = 8
		}
		if base != 0 {
			n, err := strconv.ParseUint(t[2:], base, 64)
			if err != nil {
				if !errors.Is(err, strconv.ErrRange) {
					return 0, false
				}
				// Beyond uint64 JS still reads a float.
				f := 0.0
				for _, c := range t[2:] {
					d, _ := strconv.ParseUint(string(c), base, 64)
					f = f*float64(base) + float64(d)
				}
				return f, true
			}
			return float64(n), true
		}
	}
	if !jsDecimalRe.MatchString(t) {
		return 0, false
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil {
		// JS Number("1e999") is Infinity, not NaN: a range
		// error still yields the saturated value.
		if errors.Is(err, strconv.ErrRange) {
			return f, true
		}
		return 0, false
	}
	return f, true
}

// objectsIn scans a rectangle plane-major (planes in the given
// order), x then y, collecting the live objects standing
// there. Player-owned and private-area objects are skipped;
// duplicates by "<id>:<type>:<x>,<y>,<z>" keep the first. A
// nil world or registry reads empty.
func objectsIn(minX, minY, maxX, maxY int, planes []int) []*game.GameObject {
	out := []*game.GameObject{}
	reg := objectRegistry()
	if reg == nil {
		return out
	}
	seen := map[string]bool{}
	for _, plane := range planes {
		for x := minX; x <= maxX; x++ {
			for y := minY; y <= maxY; y++ {
				for _, obj := range reg.ObjectsAtTile(game.Location{X: x, Y: y, Z: plane}) {
					if obj == nil || obj.Owner() != nil || obj.PrivateArea() != nil {
						continue
					}
					loc := obj.Location()
					key := fmt.Sprintf("%d:%d:%d,%d,%d", obj.ID(), obj.Type(), loc.X, loc.Y, loc.Z)
					if seen[key] {
						continue
					}
					seen[key] = true
					out = append(out, obj)
				}
			}
		}
	}
	return out
}

// checkObjectBounds is Edit's checkBounds: id, x, y, z, type,
// face in that order, TS messages verbatim.
func checkObjectBounds(id, x, y, z, typ, face int) error {
	if id < 0 || id >= objectCount() {
		return fmt.Errorf("Unknown object id %d; search_objects finds valid ids", id)
	}
	if x < 0 || x > 16383 {
		return fmt.Errorf("Tile x=%d is outside the world (0-16383)", x)
	}
	if y < 0 || y > 16383 {
		return fmt.Errorf("Tile y=%d is outside the world (0-16383)", y)
	}
	if z < 0 || z > 3 {
		return fmt.Errorf("Plane z=%d is outside 0-3", z)
	}
	if typ < 0 || typ > 22 {
		return fmt.Errorf("Type %d is outside 0-22 (10 is a normal standing object)", typ)
	}
	if face < 0 || face > 3 {
		return fmt.Errorf("Face %d is outside 0-3", face)
	}
	return nil
}

// registerLiveObject registers one object live, stamped as
// this toolset's (TS plugin-context provenance).
func registerLiveObject(id, x, y, z, typ, face int) {
	reg := objectRegistry()
	if reg == nil {
		return
	}
	obj := game.NewGameObject(id, game.Location{X: x, Y: y, Z: z}, typ, face, nil)
	obj.SetSpawnedBy("AgentMcp")
	reg.Register(obj, true)
}

// entryInRect reports whether a spawn entry's position falls
// in the rectangle (x/y only, any plane), with TS comparison
// semantics: position.x >= minX coerces through Number(), so a
// missing coordinate (NaN) reads outside.
func entryInRect(e *spawnEntry, minX, minY, maxX, maxY int) bool {
	x := ovalNumber(e.posField("x"))
	y := ovalNumber(e.posField("y"))
	return x >= float64(minX) && x <= float64(maxX) && y >= float64(minY) && y <= float64(maxY)
}

// ovalNumber is JS Number(value) for a spawn-file value:
// missing and non-numeric read NaN.
func ovalNumber(v *oval) float64 {
	if v == nil {
		return math.NaN()
	}
	switch v.kind {
	case 'n':
		f, _ := strconv.ParseFloat(v.num, 64)
		return f
	case 's':
		f, ok := jsNumber(v.str)
		if !ok {
			return math.NaN()
		}
		return f
	case 'b':
		if v.b {
			return 1
		}
		return 0
	case '0':
		return 0
	}
	return math.NaN()
}

// entryCovered reports whether the spawn file placed this
// object: an entry with the id, the exact tile (z included,
// never defaulted), (type ?? 10), and remove !== true. Must be
// computed before any drop, which would clear the evidence.
func entryCovered(entries []*spawnEntry, id, x, y, z, typ int) bool {
	for _, e := range entries {
		if objMatches(e, id, x, y, z, typ) && !e.boolVal("remove") {
			return true
		}
	}
	return false
}
