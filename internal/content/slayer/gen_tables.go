//go:build ignore

// Generator for tables.go: transcribes the five upstream
// slayer-*.json files (plugins/skills/data/ in the TSPS
// checkout) into Go literals. Run with `go generate
// ./internal/content/slayer/`; the output is checked in, so
// the package builds without the upstream checkout present.
//
// Choice (recorded per PHASE54_PLAN.md §4.2): the generator
// is checked into the package as this file with //go:generate
// (not run once and deleted), so a future JSON change can be
// re-transcribed and the round-trip test in tables_test.go can
// be re-run against the same source files. The data directory
// defaults to the TSPS worktree beside this repo
// (../../../../tsps-bfd81e3/server/plugins/skills/data);
// pass a different directory as the first argument, or set
// TSPS_DATA_DIR.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	dir := os.Getenv("TSPS_DATA_DIR")
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if dir == "" {
		dir = "../../../../tsps-bfd81e3/server/plugins/skills/data"
	}
	out, err := generate(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile("tables.go", []byte(out), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("wrote tables.go")
}

func load(dir, name string, dst any) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func q(s string) string { return strconv.Quote(s) }

func strList(xs []string) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = q(x)
	}
	return "[]string{" + strings.Join(parts, ", ") + "}"
}

func intList(xs []int) string {
	parts := make([]string, len(xs))
	for i, x := range xs {
		parts[i] = strconv.Itoa(x)
	}
	return "[]int{" + strings.Join(parts, ", ") + "}"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ai, _ := strconv.Atoi(keys[i])
		aj, _ := strconv.Atoi(keys[j])
		if ai != aj {
			return ai < aj
		}
		return keys[i] < keys[j]
	})
	return keys
}

type masterJSON struct {
	Names         []string `json:"names"`
	Blocks        string   `json:"blocks"`
	Combat        int      `json:"combat"`
	Slayer        int      `json:"slayer"`
	Points        int      `json:"points"`
	BlockCost     int      `json:"blockCost"`
	ReplacesTasks bool     `json:"replacesTasks"`
	Wilderness    bool     `json:"wilderness"`
	Locations     bool     `json:"locations"`
	Bosses        []int    `json:"bosses"`
}

type mastersJSON struct {
	Masters    map[string]masterJSON `json:"masters"`
	Bosses     map[string][]string   `json:"bosses"`
	TaskNPCs   map[string][]string   `json:"taskNpcs"`
	TaskQuests map[string]struct {
		Any     []string `json:"any"`
		Started bool     `json:"started"`
	} `json:"taskQuests"`
	StreakMultipliers [][]int `json:"streakMultipliers"`
	FreeTasks         int     `json:"freeTasks"`
	CancelCost        int     `json:"cancelCost"`
}

type areasJSON struct {
	Areas map[string]struct {
		Name  string   `json:"name"`
		Boxes [][4]int `json:"boxes"`
	} `json:"areas"`
}

type finisherJSON struct {
	Names       []string `json:"names"`
	Threshold   int      `json:"threshold"`
	UnlockBit   int      `json:"unlockBit"`
	Items       []int    `json:"items"`
	Consumed    []int    `json:"consumed"`
	Sprays      []int    `json:"sprays"`
	EmptySpray  *int     `json:"emptySpray"`
	Weapons     []int    `json:"weapons"`
	Animation   int      `json:"animation"`
	WastedEarly bool     `json:"wastedEarly"`
	Finished    string   `json:"finished"`
	TooStrong   string   `json:"tooStrong"`
	LastLegs    string   `json:"lastLegs"`
	Empty       string   `json:"empty"`
}

type finishersJSON struct {
	Finishers []finisherJSON `json:"finishers"`
	Fungicide int            `json:"fungicide"`
}

type gearMonsterJSON struct {
	Names               []string          `json:"names"`
	Protection          []string          `json:"protection"`
	Hit                 int               `json:"hit"`
	HitRange            *[2]int           `json:"hitRange"`
	HitHitpointsPercent float64           `json:"hitHitpointsPercent"`
	BypassPrayer        bool              `json:"bypassPrayer"`
	Drain               []string          `json:"drain"`
	DrainPercent        float64           `json:"drainPercent"`
	DrainTo             map[string]string `json:"drainTo"`
	DrainOfCurrent      bool              `json:"drainOfCurrent"`
	ForceChat           string            `json:"forceChat"`
}

type gearJSON struct {
	Monsters []gearMonsterJSON `json:"monsters"`
	Immune   struct {
		Names   []string `json:"names"`
		Weapons []string `json:"weapons"`
		Ammo    []string `json:"ammo"`
		Spells  []string `json:"spells"`
	} `json:"immune"`
	NeedsWorn []struct {
		Names []string `json:"names"`
		Worn  []string `json:"worn"`
	} `json:"needsWorn"`
	ThrallImmune []string `json:"thrallImmune"`
}

type superiorsJSON struct {
	Chance        int               `json:"chance"`
	UnlockBit     int               `json:"unlockBit"`
	XPPerHitpoint int               `json:"xpPerHitpoint"`
	Message       string            `json:"message"`
	Uniques       []map[string]int  `json:"uniques"`
	Superiors     map[string]string `json:"superiors"`
}

func generate(dir string) (string, error) {
	var masters mastersJSON
	if err := load(dir, "slayer-masters.json", &masters); err != nil {
		return "", err
	}
	var areas areasJSON
	if err := load(dir, "slayer-areas.json", &areas); err != nil {
		return "", err
	}
	var finishers finishersJSON
	if err := load(dir, "slayer-finishers.json", &finishers); err != nil {
		return "", err
	}
	var gear gearJSON
	if err := load(dir, "slayer-gear.json", &gear); err != nil {
		return "", err
	}
	var superiors superiorsJSON
	if err := load(dir, "slayer-superiors.json", &superiors); err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("// Code generated by gen_tables.go from the upstream slayer-*.json\n")
	b.WriteString("// files (plugins/skills/data/). DO NOT EDIT BY HAND; re-run\n")
	b.WriteString("// `go generate ./internal/content/slayer/` after changing the JSON.\n")
	b.WriteString("package slayer\n\n")

	// masters
	b.WriteString("// masterRows is slayer-masters.json: masters, keyed by master id.\n")
	b.WriteString("var masterRows = map[int]masterRow{\n")
	for _, mid := range sortedKeys(masters.Masters) {
		m := masters.Masters[mid]
		fields := []string{
			"Names: " + strList(m.Names),
			"Blocks: " + q(m.Blocks),
			"Combat: " + strconv.Itoa(m.Combat),
			"Slayer: " + strconv.Itoa(m.Slayer),
			"Points: " + strconv.Itoa(m.Points),
			"BlockCost: " + strconv.Itoa(m.BlockCost),
		}
		if m.ReplacesTasks {
			fields = append(fields, "ReplacesTasks: true")
		}
		if m.Wilderness {
			fields = append(fields, "Wilderness: true")
		}
		if m.Locations {
			fields = append(fields, "Locations: true")
		}
		if m.Bosses != nil {
			fields = append(fields, "Bosses: "+intList(m.Bosses))
		}
		fmt.Fprintf(&b, "\t%s: {%s},\n", mid, strings.Join(fields, ", "))
	}
	b.WriteString("}\n\n")

	b.WriteString("// bossNames is slayer-masters.json: bosses (boss id -> NPC names).\n")
	b.WriteString("var bossNames = map[int][]string{\n")
	for _, bid := range sortedKeys(masters.Bosses) {
		fmt.Fprintf(&b, "\t%s: %s,\n", bid, strList(masters.Bosses[bid]))
	}
	b.WriteString("}\n\n")

	b.WriteString("// namedTaskNPCs is slayer-masters.json: taskNpcs (task id -> NPC names).\n")
	b.WriteString("var namedTaskNPCs = map[int][]string{\n")
	for _, tid := range sortedKeys(masters.TaskNPCs) {
		fmt.Fprintf(&b, "\t%s: %s,\n", tid, strList(masters.TaskNPCs[tid]))
	}
	b.WriteString("}\n\n")

	b.WriteString("// taskQuests is slayer-masters.json: taskQuests (task id -> quest gate).\n")
	b.WriteString("var taskQuests = map[int]taskQuest{\n")
	for _, tid := range sortedKeys(masters.TaskQuests) {
		quest := masters.TaskQuests[tid]
		started := "false"
		if quest.Started {
			started = "true"
		}
		fmt.Fprintf(&b, "\t%s: {Any: %s, Started: %s},\n", tid, strList(quest.Any), started)
	}
	b.WriteString("}\n\n")

	b.WriteString("// streakMultipliers is slayer-masters.json: streakMultipliers,\n")
	b.WriteString("// stored descending (checked largest first).\n")
	b.WriteString("var streakMultipliers = [][2]int{\n")
	for _, pair := range masters.StreakMultipliers {
		fmt.Fprintf(&b, "\t{%d, %d},\n", pair[0], pair[1])
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "const freeTasks = %d\n", masters.FreeTasks)
	fmt.Fprintf(&b, "const jsonCancelCost = %d\n\n", masters.CancelCost)

	// areas
	b.WriteString("// areaBoxes is slayer-areas.json: areas (area id -> name + boxes).\n")
	b.WriteString("// Each box is [minX, minY, maxX, maxY] on any plane.\n")
	b.WriteString("var areaBoxes = map[int]areaBox{\n")
	for _, aid := range sortedKeys(areas.Areas) {
		a := areas.Areas[aid]
		boxes := make([]string, len(a.Boxes))
		for i, box := range a.Boxes {
			boxes[i] = fmt.Sprintf("{%d, %d, %d, %d}", box[0], box[1], box[2], box[3])
		}
		fmt.Fprintf(&b, "\t%s: {Name: %s, Boxes: [][4]int{%s}},\n", aid, q(a.Name), strings.Join(boxes, ", "))
	}
	b.WriteString("}\n\n")

	// finishers
	b.WriteString("// finisherRows is slayer-finishers.json: finishers, in file order.\n")
	b.WriteString("var finisherRows = []finisherRow{\n")
	for _, f := range finishers.Finishers {
		fields := []string{
			"Names: " + strList(f.Names),
			"Threshold: " + strconv.Itoa(f.Threshold),
			"UnlockBit: " + strconv.Itoa(f.UnlockBit),
		}
		if len(f.Items) > 0 {
			fields = append(fields, "Items: "+intList(f.Items))
		}
		if len(f.Consumed) > 0 {
			fields = append(fields, "Consumed: "+intList(f.Consumed))
		}
		if len(f.Sprays) > 0 {
			fields = append(fields, "Sprays: "+intList(f.Sprays))
		}
		if f.EmptySpray != nil {
			fields = append(fields, "EmptySpray: "+strconv.Itoa(*f.EmptySpray))
		}
		if len(f.Weapons) > 0 {
			fields = append(fields, "Weapons: "+intList(f.Weapons))
		}
		if f.Animation != 0 {
			fields = append(fields, "Animation: "+strconv.Itoa(f.Animation))
		}
		if f.WastedEarly {
			fields = append(fields, "WastedEarly: true")
		}
		fields = append(fields, "Finished: "+q(f.Finished))
		fields = append(fields, "TooStrong: "+q(f.TooStrong))
		if f.LastLegs != "" {
			fields = append(fields, "LastLegs: "+q(f.LastLegs))
		}
		if f.Empty != "" {
			fields = append(fields, "Empty: "+q(f.Empty))
		}
		fmt.Fprintf(&b, "\t{%s},\n", strings.Join(fields, ", "))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "const fungicideItemID = %d\n\n", finishers.Fungicide)

	// gear
	b.WriteString("// gearMonsters is slayer-gear.json: monsters.\n")
	b.WriteString("var gearMonsters = []gearMonster{\n")
	for _, m := range gear.Monsters {
		var sb strings.Builder
		sb.WriteString("{Names: " + strList(m.Names) + ", Protection: " + strList(m.Protection))
		if m.Hit != 0 {
			fmt.Fprintf(&sb, ", Hit: %d", m.Hit)
		}
		if m.HitRange != nil {
			fmt.Fprintf(&sb, ", HitRange: [2]int{%d, %d}, HasHitRange: true", m.HitRange[0], m.HitRange[1])
		}
		if m.HitHitpointsPercent != 0 {
			fmt.Fprintf(&sb, ", HitHitpointsPercent: %v", m.HitHitpointsPercent)
		}
		if m.BypassPrayer {
			sb.WriteString(", BypassPrayer: true")
		}
		if len(m.Drain) > 0 {
			sb.WriteString(", Drain: " + strList(m.Drain))
		}
		if m.DrainPercent != 0 {
			fmt.Fprintf(&sb, ", DrainPercent: %v", m.DrainPercent)
		}
		if len(m.DrainTo) > 0 {
			keys := make([]string, 0, len(m.DrainTo))
			for k := range m.DrainTo {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			pairs := make([]string, len(keys))
			for i, k := range keys {
				pairs[i] = q(k) + ": " + q(m.DrainTo[k])
			}
			sb.WriteString(", DrainTo: map[string]string{" + strings.Join(pairs, ", ") + "}")
		}
		if m.DrainOfCurrent {
			sb.WriteString(", DrainOfCurrent: true")
		}
		if m.ForceChat != "" {
			sb.WriteString(", ForceChat: " + q(m.ForceChat))
		}
		sb.WriteString("}")
		fmt.Fprintf(&b, "\t%s,\n", sb.String())
	}
	b.WriteString("}\n\n")

	b.WriteString("// gearImmune is slayer-gear.json: immune.\n")
	fmt.Fprintf(&b, "var gearImmune = gearImmuneRow{Names: %s, Weapons: %s, Ammo: %s, Spells: %s}\n\n",
		strList(gear.Immune.Names), strList(gear.Immune.Weapons), strList(gear.Immune.Ammo), strList(gear.Immune.Spells))

	b.WriteString("// gearNeedsWorn is slayer-gear.json: needsWorn.\n")
	b.WriteString("var gearNeedsWorn = []gearNeedsWornRow{\n")
	for _, r := range gear.NeedsWorn {
		fmt.Fprintf(&b, "\t{Names: %s, Worn: %s},\n", strList(r.Names), strList(r.Worn))
	}
	b.WriteString("}\n\n")

	b.WriteString("// gearThrallImmune is slayer-gear.json: thrallImmune.\n")
	fmt.Fprintf(&b, "var gearThrallImmune = %s\n\n", strList(gear.ThrallImmune))

	// superiors
	b.WriteString("// superiorPairs is slayer-superiors.json: superiors (normal -> superior).\n")
	b.WriteString("var superiorPairs = map[string]string{\n")
	normals := make([]string, 0, len(superiors.Superiors))
	for n := range superiors.Superiors {
		normals = append(normals, n)
	}
	sort.Strings(normals)
	for _, n := range normals {
		fmt.Fprintf(&b, "\t%s: %s,\n", q(n), q(superiors.Superiors[n]))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "const superiorChance = %d\n", superiors.Chance)
	fmt.Fprintf(&b, "const superiorUnlockBit = %d\n", superiors.UnlockBit)
	fmt.Fprintf(&b, "const superiorXPPerHitpoint = %d\n", superiors.XPPerHitpoint)
	fmt.Fprintf(&b, "const superiorMessage = %s\n\n", q(superiors.Message))

	b.WriteString("// superiorUniques is slayer-superiors.json: uniques (weights out of 16).\n")
	b.WriteString("var superiorUniques = []uniqueTable{\n")
	for _, table := range superiors.Uniques {
		names := make([]string, 0, len(table))
		for n := range table {
			names = append(names, n)
		}
		sort.Strings(names)
		entries := make([]string, len(names))
		for i, n := range names {
			entries[i] = fmt.Sprintf("{%s, %d}", q(n), table[n])
		}
		fmt.Fprintf(&b, "\t{%s},\n", strings.Join(entries, ", "))
	}
	b.WriteString("}\n")
	return b.String(), nil
}
