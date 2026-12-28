//go:build ignore

// Generator for tables_data.go: transcribes the 15 upstream
// Construction JSONs (plugins/skills/construction/data/ in the
// TSPS checkout) into Go literals. Run with `go generate
// ./internal/content/construction/`; the output is checked in,
// so the package builds without the upstream checkout present.
//
// Choice (recorded per PHASE60_PLAN.md §1.2): the generator is
// checked into the package as this file with //go:generate
// (not run once and deleted), so a future JSON change can be
// re-transcribed and the round-trip tests in tables_test.go can
// be re-run against the same source files. The data directory
// defaults to the TSPS worktree beside this repo
// (../../../../tsps-bfd81e3/server/plugins/skills/construction/data);
// pass a different directory as the first argument, or set
// TSPS_DATA_DIR.
//
// Neither JSON is imported verbatim into the repo: the values
// are transcribed into Go source (the Phase 33/54/59
// precedent). The generated file carries each JSON's SHA-256 in
// its header comment.
//
// tables_data.go has a hand-transcribed tail (the Layouts /
// Worklist JS modules, the servant definitions, the furniture
// groups — data that lives in .js, not .json) after the marker
// "// ---- hand-transcribed literals ----". This generator
// preserves that tail verbatim when it rewrites the file.
//
// Note: this generator imports the construction package, so
// tables_data.go must compile before it can run. It is checked
// in, so a normal re-run works; if it is ever deleted or left
// uncompilable, restore it from git first and then re-run.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/construction"
)

const handMarker = "// ---- hand-transcribed literals ----\n"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	if len(os.Args) > 1 {
		return os.Args[1]
	}
	return "../../../../tsps-bfd81e3/server/plugins/skills/construction/data"
}

func load(dir, name string, dst any) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return raw, nil
}

func sha(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// typeName renders a reflect type as Go source in package
// construction (no package qualifier). Named types keep their
// name (e.g. ServantLines, not []ServantLine).
func typeName(t reflect.Type) string {
	if t.Name() != "" {
		return t.Name()
	}
	switch t.Kind() {
	case reflect.Slice:
		return "[]" + typeName(t.Elem())
	case reflect.Array:
		return "[" + strconv.Itoa(t.Len()) + "]" + typeName(t.Elem())
	case reflect.Map:
		return "map[" + typeName(t.Key()) + "]" + typeName(t.Elem())
	case reflect.Ptr:
		return "*" + typeName(t.Elem())
	default:
		return t.String()
	}
}

// emit renders a decoded value as a Go literal.
func emit(v reflect.Value) (string, error) {
	if !v.IsValid() {
		return "nil", nil
	}
	switch v.Kind() {
	case reflect.String:
		return strconv.Quote(v.String()), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'g', -1, 64), nil
	case reflect.Bool:
		return strconv.FormatBool(v.Bool()), nil
	case reflect.Ptr:
		if v.IsNil() {
			return "nil", nil
		}
		inner, err := emit(v.Elem())
		if err != nil {
			return "", err
		}
		switch v.Elem().Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return "intPtr(" + inner + ")", nil
		case reflect.Bool:
			return "boolPtr(" + inner + ")", nil
		default:
			return "", fmt.Errorf("no pointer helper for %s", v.Type())
		}
	case reflect.Slice:
		if v.IsNil() {
			return "nil", nil
		}
		parts := make([]string, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			part, err := emit(v.Index(i))
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		return typeName(v.Type()) + "{" + strings.Join(parts, ", ") + "}", nil
	case reflect.Array:
		parts := make([]string, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			part, err := emit(v.Index(i))
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		return typeName(v.Type()) + "{" + strings.Join(parts, ", ") + "}", nil
	case reflect.Map:
		if v.IsNil() {
			return "nil", nil
		}
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool {
			ki, kj := keys[i], keys[j]
			if ki.Kind() == reflect.String {
				return ki.String() < kj.String()
			}
			return ki.Int() < kj.Int()
		})
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			k, err := emit(key)
			if err != nil {
				return "", err
			}
			val, err := emit(v.MapIndex(key))
			if err != nil {
				return "", err
			}
			parts = append(parts, k+": "+val)
		}
		return typeName(v.Type()) + "{" + strings.Join(parts, ", ") + "}", nil
	case reflect.Struct:
		t := v.Type()
		parts := make([]string, 0, t.NumField())
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			if !field.IsExported() {
				continue
			}
			val, err := emit(v.Field(i))
			if err != nil {
				return "", err
			}
			parts = append(parts, field.Name+": "+val)
		}
		return typeName(t) + "{" + strings.Join(parts, ", ") + "}", nil
	default:
		return "", fmt.Errorf("cannot emit %s", v.Kind())
	}
}

func varDecl(name string, value any) (string, error) {
	lit, err := emit(reflect.ValueOf(value))
	if err != nil {
		return "", err
	}
	return "var " + name + " = " + lit + "\n", nil
}

func main() {
	dir := dataDir()
	type file struct {
		name    string
		varName string
		decode  func() (any, error)
	}
	files := []file{
		{"furniture.json", "furnitureRows", func() (any, error) {
			var v []construction.FurnitureRow
			_, err := load(dir, "furniture.json", &v)
			return v, err
		}},
		{"hotspots.json", "hotspotsRows", func() (any, error) {
			var v []construction.HotspotRow
			_, err := load(dir, "hotspots.json", &v)
			return v, err
		}},
		{"rooms.json", "roomsRows", func() (any, error) {
			var v []construction.RoomRow
			_, err := load(dir, "rooms.json", &v)
			return v, err
		}},
		{"house-styles.json", "houseStylesRows", func() (any, error) {
			var v []construction.HouseStyleRow
			_, err := load(dir, "house-styles.json", &v)
			return v, err
		}},
		{"house-locations.json", "houseLocationsRows", func() (any, error) {
			var v []construction.HouseLocationRow
			_, err := load(dir, "house-locations.json", &v)
			return v, err
		}},
		{"servants.json", "servantsData", func() (any, error) {
			var v construction.ServantsDoc
			_, err := load(dir, "servants.json", &v)
			return v, err
		}},
		{"workbench.json", "workbenchDoc", func() (any, error) {
			var v construction.WorkbenchData
			_, err := load(dir, "workbench.json", &v)
			return v, err
		}},
		{"workshop.json", "workshopDoc", func() (any, error) {
			var v construction.WorkshopData
			_, err := load(dir, "workshop.json", &v)
			return v, err
		}},
		{"mahogany-homes.json", "mahoganyDoc", func() (any, error) {
			var v construction.MahoganyData
			_, err := load(dir, "mahogany-homes.json", &v)
			return v, err
		}},
		{"lectern.json", "lecternDoc", func() (any, error) {
			var v construction.LecternData
			_, err := load(dir, "lectern.json", &v)
			return v, err
		}},
		{"kitchen.json", "kitchenDoc", func() (any, error) {
			var v construction.KitchenData
			_, err := load(dir, "kitchen.json", &v)
			return v, err
		}},
		{"jewellery-box.json", "jewelleryDoc", func() (any, error) {
			var v construction.JewelleryData
			_, err := load(dir, "jewellery-box.json", &v)
			return v, err
		}},
		{"trophy-experience.json", "trophyExperience", func() (any, error) {
			var v map[string]construction.TrophyXP
			_, err := load(dir, "trophy-experience.json", &v)
			return v, err
		}},
		{"holiday-decorations.json", "holidayDoc", func() (any, error) {
			var v construction.HolidayData
			_, err := load(dir, "holiday-decorations.json", &v)
			return v, err
		}},
		{"template-chunks.json", "templateChunksDoc", func() (any, error) {
			var v construction.TemplateChunksData
			_, err := load(dir, "template-chunks.json", &v)
			return v, err
		}},
	}
	var b strings.Builder
	b.WriteString("package construction\n\n")
	b.WriteString("// Code generated by gen_tables.go from the upstream\n")
	b.WriteString("// Construction JSONs. DO NOT EDIT BY HAND: re-run\n")
	b.WriteString("// `go generate ./internal/content/construction/`\n")
	b.WriteString("// (see gen_tables.go). The JSON files themselves are\n")
	b.WriteString("// NEVER copied into the repo as assets.\n//\n")
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(dir, f.name))
		if err != nil {
			fatal(err)
		}
		value, err := f.decode()
		if err != nil {
			fatal(err)
		}
		decl, err := varDecl(f.varName, value)
		if err != nil {
			fatal(fmt.Errorf("%s: %w", f.name, err))
		}
		fmt.Fprintf(&b, "// %s: SHA-256 %s.\n", f.name, sha(raw))
		b.WriteString(decl)
		b.WriteString("\n")
	}
	out := b.String()

	// Preserve the hand-transcribed tail, if the file already
	// has one.
	tail := handMarker + "\n// (Hand-transcribed literals live below this marker;\n// gen_tables.go preserves them when it rewrites this file.)\n"
	if existing, err := os.ReadFile("tables_data.go"); err == nil {
		if idx := strings.Index(string(existing), handMarker); idx >= 0 {
			tail = string(existing[idx:])
		}
	}
	if err := os.WriteFile("tables_data.go", []byte(out+tail), 0644); err != nil {
		fatal(err)
	}
	fmt.Println("wrote tables_data.go")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gen_tables:", err)
	os.Exit(1)
}
