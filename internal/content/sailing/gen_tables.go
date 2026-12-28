//go:build ignore

// Generator for tables_data.go: transcribes the 16 upstream
// Sailing JSONs (plugins/skills/sailing/data/ in the TSPS
// checkout) into Go literals. Run with `go generate
// ./internal/content/sailing/`; the output is checked in, so
// the package builds without the upstream checkout present.
//
// Choice (recorded per PHASE62_PLAN.md §1.3): the generator is
// checked into the package as this file with //go:generate
// (not run once and deleted), so a future JSON change can be
// re-transcribed and the round-trip tests in tables_test.go
// can be re-run against the same source files. The data
// directory defaults to the TSPS worktree beside this repo
// (../../../../tsps-bfd81e3/server/plugins/skills/sailing/data);
// pass a different directory as the first argument, or set
// TSPS_DATA_DIR.
//
// No JSON is imported verbatim into the repo: the values are
// transcribed into Go source (the Phase 33/54/59 precedent).
// Each file's SHA-256 is verified before transcription; a
// mismatch fails the run. SHA-256s from PHASE62_PLAN.md §1.3.
//
// Note: this generator imports the sailing package, so
// tables_data.go must compile before it can run. It is
// checked in, so a normal re-run works; if it is ever
// deleted or left uncompilable, restore it from git first
// and then re-run.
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

	"osrs-go-server/internal/content/sailing"
)

var fileSHAs = map[string]string{
	"barracuda-trials.json":      "7d7396defa32fd795a742068e1e8a4fc8ca4e3159afd5cfa474eeee25739eacb",
	"boats.json":                 "8102a3ee7b56f34fa2dcfb2e05b34b3e7a6777bdfaef391b9f3f8d50601f0906",
	"charting.json":              "b393d609c429c9c89b8f1e6dd7e06baa0fcffff9e8e81452d7ed4e445811516a",
	"lost-schematics.json":       "efd9d4557cec5783ea5ac7156b0b5261d7f41d1e3be87cdc1da834f22309cf04",
	"port-reward-bags.json":      "ea02f54c962915483ed0bc22a8fb1223b56e33d3d01e83f1ea1c958ca1b7baba",
	"port-tasks.json":            "94d0283f12fbecd2a1a1d0457c405515d1f1eb40a263963407334f4e69751f0b",
	"sailing-boat-names.json":    "28a488ec071b130909cb52f2b500aae870e16db132097078f856c0b07d5f026b",
	"sailing-cargo.json":         "9333446aafe59f8951a06741c0797ec1a7255d3424260d1c6d63fac7ea2d3e94",
	"sailing-crew.json":          "d993eed9a8daf119944ed24070004d7b46255498096d4f135bce1cf976f0907a",
	"sailing-docks.json":         "d4a27daedc2cfd50ff015b355521a68436ff9e243e1496ccebd6da17d1ae61fa",
	"sailing-parts.json":         "17021e882e2eedd91daa21b5d7af1709cf47fd9f872540c6458eb95f15a072dc",
	"sailing-ports.json":         "8d9062d0bb752ca9788bfe8f994e39fc046e5d80d4631f74394442a650fa5df5",
	"sailing-salvage.json":       "0a51c3647f3b3637653c26ecf876a3570c1229cf1dead2a1327c2e10bc204dbc",
	"sea-combat.json":            "852bcafd7a7ec3da5cd8b58de2dae2a25455d191f90c7aed19ff07667ff3d596",
	"shipwrights-workbench.json": "1fe1a4eaa29930f2b421cab6cf2bbe89f47c3c72485f502c1d74d87287de49c7",
	"static-ships.json":          "dca8b1b2baef109cb4465c5ed58fa352ef48ee92ad56c3d0531f0b3ddfd17317",
}

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	if len(os.Args) > 1 {
		return os.Args[1]
	}
	return "../../../../tsps-bfd81e3/server/plugins/skills/sailing/data"
}

func load(dir, name string, dst any) error {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != fileSHAs[name] {
		return fmt.Errorf("%s: SHA-256 %s, want %s", name, got, fileSHAs[name])
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// typeName renders a reflect type as Go source in package
// sailing (no package qualifier). Named types keep their
// name.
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
	case reflect.Interface:
		return "any"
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
	case reflect.Interface:
		if v.IsNil() {
			return "nil", nil
		}
		return emit(v.Elem())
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
		case reflect.Float32, reflect.Float64:
			return "floatPtr(" + inner + ")", nil
		case reflect.String:
			return "stringPtr(" + inner + ")", nil
		case reflect.Struct:
			return "&" + inner, nil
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
			if field.Tag.Get("json") == "-" {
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
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return "var " + name + " = " + lit + "\n", nil
}

func main() {
	dir := dataDir()
	var boats []sailing.BoatTypeRow
	var ports []sailing.PortRow
	var dockExtras []sailing.DockExtraRow
	var partsXP sailing.PartsXPDoc
	var boatNames sailing.BoatNamesDoc
	var cargo sailing.CargoDoc
	var crew sailing.CrewDoc
	var schematics []sailing.SchematicRow
	var workbench sailing.WorkbenchDoc
	var staticShips []sailing.StaticShipRow
	var charting sailing.ChartingDoc
	var portTasks sailing.PortTasksDoc
	var rewardBags sailing.RewardBagsDoc
	var salvage sailing.SalvageDoc
	var seaCombat sailing.SeaCombatDoc
	var trials sailing.TrialsDoc
	for _, step := range []struct {
		name string
		dst  any
	}{
		{"boats.json", &boats},
		{"sailing-ports.json", &ports},
		{"sailing-docks.json", &dockExtras},
		{"sailing-parts.json", &partsXP},
		{"sailing-boat-names.json", &boatNames},
		{"sailing-cargo.json", &cargo},
		{"sailing-crew.json", &crew},
		{"lost-schematics.json", &schematics},
		{"shipwrights-workbench.json", &workbench},
		{"static-ships.json", &staticShips},
		{"charting.json", &charting},
		{"port-tasks.json", &portTasks},
		{"port-reward-bags.json", &rewardBags},
		{"sailing-salvage.json", &salvage},
		{"sea-combat.json", &seaCombat},
		{"barracuda-trials.json", &trials},
	} {
		if err := load(dir, step.name, step.dst); err != nil {
			fatal(err)
		}
	}

	var b strings.Builder
	b.WriteString("package sailing\n\n")
	b.WriteString("// Code generated by gen_tables.go from the 16 upstream Sailing data\n")
	b.WriteString("// JSONs (PHASE62_PLAN.md §1.3). DO NOT EDIT BY HAND; re-run\n")
	b.WriteString("// `go generate ./internal/content/sailing/` after a JSON change.\n")
	b.WriteString("// No JSON is imported verbatim: the values below are transcribed\n")
	b.WriteString("// into Go source (the Phase 33/54/59 precedent). Each file's\n")
	b.WriteString("// SHA-256 is verified by the generator before transcription.\n\n")
	for _, decl := range []struct {
		name  string
		value any
	}{
		{"rawBoats", boats},
		{"rawPorts", ports},
		{"rawDockExtras", dockExtras},
		{"rawPartsXP", partsXP},
		{"rawBoatNames", boatNames},
		{"rawCargo", cargo},
		{"rawCrew", crew},
		{"rawSchematics", schematics},
		{"rawWorkbench", workbench},
		{"rawStaticShips", staticShips},
		{"rawCharting", charting},
		{"rawPortTasks", portTasks},
		{"rawRewardBags", rewardBags},
		{"rawSalvage", salvage},
		{"rawSeaCombat", seaCombat},
		{"rawTrials", trials},
	} {
		text, err := varDecl(decl.name, decl.value)
		if err != nil {
			fatal(err)
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	if err := os.WriteFile("tables_data.go", []byte(b.String()), 0o644); err != nil {
		fatal(err)
	}
}
