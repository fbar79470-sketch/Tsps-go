package worldadmin

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"

	"osrs-go-server/internal/config"
	"osrs-go-server/internal/plugins"
)

// World config layers + plan + write: port of WorldConfigStore.ts
// over the Go config package's merge/normalize/validate seams.
// Apply writes data/definitions/world.local.json only, never
// world.json. Numbers decode as json.Number so a plan round-trips
// the file's own spellings.

type layers struct {
	Shipped     map[string]any
	Local       map[string]any
	LocalExists bool
	// LocalHash is the sha256 of world.local.json raw bytes, ""
	// when absent.
	LocalHash string
	// LocalError is set (and Local left empty) when the local file
	// does not parse: the page goes read-only.
	LocalError string
}

func decodeObject(raw []byte, label string) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing JSON value")
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an object", label)
	}
	return obj, nil
}

// readLayers reads both layers from dir. A bad local file is
// reported in LocalError, never an error return; a bad shipped file
// is an error (the server booted from it, so this is corruption).
func readLayers(dir string) (layers, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "world.json"))
	if err != nil {
		return layers{}, err
	}
	shippedFile, err := decodeObject(raw, "world.json")
	if err != nil {
		return layers{}, fmt.Errorf("world.json: %w", err)
	}
	shipped, err := config.NormalizeWorldLayer(shippedFile)
	if err != nil {
		return layers{}, err
	}
	out := layers{Shipped: shipped, Local: map[string]any{}}
	localRaw, err := os.ReadFile(filepath.Join(dir, "world.local.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return layers{}, err
	}
	out.LocalExists = true
	sum := sha256.Sum256(localRaw)
	out.LocalHash = hex.EncodeToString(sum[:])
	parsed, err := decodeObject(localRaw, "world.local.json")
	if err != nil {
		out.LocalError = err.Error()
		return out, nil
	}
	local, err := config.NormalizeWorldLayer(parsed)
	if err != nil {
		out.LocalError = err.Error()
		return out, nil
	}
	out.Local = local
	return out, nil
}

// writeLocal atomically replaces world.local.json, refusing a stale
// hash or an unparseable current file (WorldConfigStore.write).
func writeLocal(dir string, nextLocal map[string]any, expectedHash string) error {
	file := filepath.Join(dir, "world.local.json")
	current, err := os.ReadFile(file)
	currentHash := ""
	if err == nil {
		sum := sha256.Sum256(current)
		currentHash = hex.EncodeToString(sum[:])
	} else if !os.IsNotExist(err) {
		return err
	}
	if currentHash != expectedHash {
		return fmt.Errorf("world.local.json changed since loaded; reload the page and try again")
	}
	if current != nil {
		if _, err := decodeObject(current, "world.local.json"); err != nil {
			return fmt.Errorf("world.local.json does not parse (%v); fix it by hand first", err)
		}
	}
	data, err := json.MarshalIndent(nextLocal, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(dir, ".world.local.json.*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, file)
}

// --- Declarations (WorldSettingDeclarations.ts) ---

func f64(v float64) *float64 { return &v }
func boolean(v bool) *bool   { return &v }

// worldSettingDeclarations mirrors WORLD_SETTING_DECLARATIONS: the
// scalar top-level world.json settings the page may edit.
var worldSettingDeclarations = map[string]plugins.ConfigDeclaration{
	"name": {
		Type: "string", Label: "World name", Default: "Old School RuneScape", HasDefault: true,
		Help: "Shown on the world list. Plain text, 1 to 64 characters.",
	},
	"description": {
		Type: "string", Label: "Description", Default: "", HasDefault: true,
		Help: "Short blurb shown with the world, at most 120 characters.",
	},
	"experienceMultiplier": {
		Type: "number", Label: "Experience rate", Default: 1, HasDefault: true,
		Min: f64(0), ExclusiveMin: boolean(true),
		Help: "Global experience rate for all skills. 1 is the normal rate; 5 gives five times the experience.",
	},
	"spawn": {
		Type: "json", Label: "Spawn point", DefaultText: "Required: set in world.json", HasDefaultText: true,
		Help: `Where new and stranded players appear, as { "x": 3222, "y": 3218, "z": 0 }.`,
	},
	"gameframe": {
		Type: "enum", Label: "Game frame", DefaultText: "Client default", HasDefaultText: true,
		Values: []plugins.ConfigEnumValue{
			{Value: "modern-resizable", Label: "modern-resizable"},
			{Value: "modern-fixed", Label: "modern-fixed"},
			{Value: "317-resizable", Label: "317-resizable"},
			{Value: "317-fixed", Label: "317-fixed"},
		},
		Help: "Interface layout the web client uses for this world.",
	},
}

var worldSettingOrder = []string{"name", "description", "experienceMultiplier", "spawn", "gameframe"}

// declJSON is the wire shape of a ConfigDeclaration
// (ConfigOptionDeclaration): only set fields appear.
func declJSON(decl plugins.ConfigDeclaration) map[string]any {
	out := map[string]any{"type": decl.Type, "label": decl.Label, "help": decl.Help}
	if decl.HasDefault {
		out["default"] = decl.Default
	}
	if decl.HasDefaultText {
		out["defaultText"] = decl.DefaultText
	}
	if decl.Values != nil {
		values := make([]any, len(decl.Values))
		for i, v := range decl.Values {
			values[i] = map[string]any{"value": v.Value, "label": v.Label}
		}
		out["values"] = values
	}
	if decl.Min != nil {
		out["min"] = *decl.Min
	}
	if decl.Max != nil {
		out["max"] = *decl.Max
	}
	if decl.Integer != nil {
		out["integer"] = *decl.Integer
	}
	if decl.ExclusiveMin != nil {
		out["exclusiveMin"] = *decl.ExclusiveMin
	}
	if decl.Members {
		out["members"] = true
	}
	return out
}

// --- Plan ---

type planDiff struct {
	Path   string `json:"path"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

type configPlan struct {
	NextLocal map[string]any `json:"nextLocal"`
	Diff      []planDiff     `json:"diff"`
	Warnings  []string       `json:"warnings"`
	Errors    []string       `json:"errors"`
}

func deepEqual(a, b any) bool {
	aj, aerr := json.Marshal(a)
	bj, berr := json.Marshal(b)
	return aerr == nil && berr == nil && bytes.Equal(aj, bj)
}

func cloneValue(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return v
	}
	return out
}

func plainObject(v any) map[string]any {
	if obj, ok := v.(map[string]any); ok {
		return obj
	}
	return map[string]any{}
}

// catalogEntry is one plugin in the page catalog (compiled-in or
// imported), the input plan validation reasons about.
type catalogEntry struct {
	Name           string
	ID             string
	Description    string
	Area           string
	File           string
	Members        bool
	DependsOn      []string
	DefaultEnabled bool
	Loaded         bool
	AwaitingLoad   bool
	PackageID      string
	Config         map[string]plugins.ConfigDeclaration
}

// optionDecls resolves pluginConfig option ownership: the first
// loaded declarer owns a key, else the first unloaded one
// (WorldConfigCatalog.compute; the Go core declares none).
func optionDecls(entries []catalogEntry) map[string]struct {
	owner string
	decl  plugins.ConfigDeclaration
} {
	owners := map[string]string{}
	for _, e := range entries {
		if !e.Loaded {
			continue
		}
		for key := range e.Config {
			if _, ok := owners[key]; !ok {
				owners[key] = e.Name
			}
		}
	}
	out := map[string]struct {
		owner string
		decl  plugins.ConfigDeclaration
	}{}
	for _, e := range entries {
		for key, decl := range e.Config {
			if _, ok := owners[key]; !ok {
				owners[key] = e.Name
			}
			if owners[key] != e.Name {
				continue
			}
			out[key] = struct {
				owner string
				decl  plugins.ConfigDeclaration
			}{e.Name, decl}
		}
	}
	return out
}

// switchesOf extracts normalized plugin switches from a merged
// config's plugins section.
func switchesOf(merged map[string]any) map[string]bool {
	switches := map[string]bool{}
	for name, value := range plainObject(merged["plugins"]) {
		if b, ok := value.(bool); ok {
			switches[plugins.NormalizeName(name)] = b
		}
	}
	return switches
}

func enabledSet(entries []catalogEntry, merged map[string]any) map[string]bool {
	switches := switchesOf(merged)
	out := make(map[string]bool, len(entries))
	for _, e := range entries {
		def := e.DefaultEnabled
		out[e.Name] = plugins.ResolveEnabled(switches, nil, e.Name, e.ID, &def)
	}
	return out
}

func membersWorldOf(merged map[string]any) bool {
	for name, value := range plainObject(merged["plugins"]) {
		if plugins.NormalizeName(name) != "freetoplay" {
			continue
		}
		if b, ok := value.(bool); ok && b {
			return false
		}
	}
	return true
}

// planChanges ports WorldConfigStore.plan: apply changes to the
// local layer, diff, and validate the merged result. Never touches
// disk. changes is the validated {world,plugins,pluginConfig} map.
func planChanges(l layers, changes map[string]any, entries []catalogEntry) configPlan {
	nextLocal := plainObject(cloneValue(l.Local))
	shippedPlugins := plainObject(l.Shipped["plugins"])
	shippedConfig := plainObject(l.Shipped["pluginConfig"])

	// Legacy disabledPlugins becomes explicit plugins entries.
	// Deviation: without upstream's enabled-set-identical refinement.
	if legacy, ok := nextLocal["disabledPlugins"].([]any); ok {
		pluginSwitches := map[string]any{}
		for k, v := range plainObject(nextLocal["plugins"]) {
			pluginSwitches[k] = v
		}
		for _, name := range legacy {
			if s, ok := name.(string); ok && s != "" {
				pluginSwitches[s] = false
			}
		}
		delete(nextLocal, "disabledPlugins")
		nextLocal["plugins"] = pluginSwitches
	}

	plan := configPlan{NextLocal: nextLocal, Diff: []planDiff{}, Warnings: []string{}, Errors: []string{}}

	for key, value := range plainObject(changes["world"]) {
		if _, ok := worldSettingDeclarations[key]; !ok {
			plan.Errors = append(plan.Errors, fmt.Sprintf("world.%s is not a world setting", key))
			continue
		}
		if value == nil || deepEqual(value, l.Shipped[key]) {
			delete(nextLocal, key)
		} else {
			nextLocal[key] = value
		}
	}
	applySection := func(section string, shipped map[string]any) {
		edits, ok := changes[section].(map[string]any)
		if !ok {
			return
		}
		target := map[string]any{}
		for k, v := range plainObject(nextLocal[section]) {
			target[k] = v
		}
		for key, value := range edits {
			if section == "plugins" && value != nil {
				if _, isBool := value.(bool); !isBool {
					plan.Errors = append(plan.Errors, fmt.Sprintf("plugins.%s must be true, false or null", key))
					continue
				}
			}
			if value == nil || deepEqual(value, shipped[key]) {
				delete(target, key)
			} else {
				target[key] = value
			}
		}
		if len(target) == 0 {
			delete(nextLocal, section)
		} else {
			nextLocal[section] = target
		}
	}
	applySection("plugins", shippedPlugins)
	applySection("pluginConfig", shippedConfig)

	// Diff over the local layer.
	keys := map[string]bool{}
	for k := range l.Local {
		keys[k] = true
	}
	for k := range nextLocal {
		keys[k] = true
	}
	for _, key := range sortedKeys(keys) {
		if key == "plugins" || key == "pluginConfig" {
			before := plainObject(l.Local[key])
			after := plainObject(nextLocal[key])
			sub := map[string]bool{}
			for k := range before {
				sub[k] = true
			}
			for k := range after {
				sub[k] = true
			}
			for _, k := range sortedKeys(sub) {
				if !deepEqual(before[k], after[k]) {
					plan.Diff = append(plan.Diff, planDiff{Path: key + "." + k, Before: before[k], After: after[k]})
				}
			}
		} else if !deepEqual(l.Local[key], nextLocal[key]) {
			plan.Diff = append(plan.Diff, planDiff{Path: key, Before: l.Local[key], After: nextLocal[key]})
		}
	}

	merged, err := config.MergeWorldLayers(l.Shipped, nextLocal)
	if err != nil {
		plan.Errors = append(plan.Errors, err.Error())
		return plan
	}
	if err := config.ValidateMergedWorld(merged); err != nil {
		plan.Errors = append(plan.Errors, err.Error())
	}
	for _, key := range worldSettingOrder {
		value, ok := merged[key]
		if !ok {
			continue
		}
		if msg := plugins.CheckConfigValue(worldSettingDeclarations[key], value); msg != "" {
			plan.Errors = append(plan.Errors, fmt.Sprintf("%s: %s", key, msg))
		}
	}
	declared := optionDecls(entries)
	mergedConfig := plainObject(merged["pluginConfig"])
	localConfig := plainObject(nextLocal["pluginConfig"])
	membersWorld := membersWorldOf(merged)
	for _, key := range sortedKeys(boolKeys(mergedConfig)) {
		value := mergedConfig[key]
		option, ok := declared[key]
		if !ok {
			if _, inLocal := localConfig[key]; inLocal {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("pluginConfig %q is not declared by any plugin; it is kept as written.", key))
			}
			continue
		}
		if msg := plugins.CheckConfigValue(option.decl, value); msg != "" {
			plan.Errors = append(plan.Errors, fmt.Sprintf("%s: %s", key, msg))
		} else if !membersWorld && option.decl.Members {
			if _, inLocal := localConfig[key]; inLocal {
				plan.Warnings = append(plan.Warnings, fmt.Sprintf("%s is a members option but this is not a members world.", key))
			}
		}
	}

	// Dependency cut-off + members-plugin warnings.
	beforeMerged, _ := config.MergeWorldLayers(l.Shipped, l.Local)
	wasEnabled := enabledSet(entries, beforeMerged)
	nowEnabled := enabledSet(entries, merged)
	var newlyOff []string
	for _, e := range entries {
		if wasEnabled[e.Name] && !nowEnabled[e.Name] {
			newlyOff = append(newlyOff, e.Name)
		}
	}
	if len(newlyOff) > 0 {
		byName := map[string]catalogEntry{}
		for _, e := range entries {
			byName[e.Name] = e
		}
		var cutOff func(e catalogEntry, seen map[string]bool) bool
		cutOff = func(e catalogEntry, seen map[string]bool) bool {
			for _, dep := range e.DependsOn {
				if depEntry, ok := byName[dep]; ok {
					if !nowEnabled[dep] {
						return true
					}
					if !seen[dep] {
						seen[dep] = true
						if cutOff(depEntry, seen) {
							return true
						}
					}
				}
			}
			return false
		}
		var affected []string
		for _, e := range entries {
			if nowEnabled[e.Name] && cutOff(e, map[string]bool{}) {
				affected = append(affected, e.Name)
			}
		}
		if len(affected) > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(
				"Turning off %s also stops plugins that depend on it: %s.",
				joinComma(newlyOff), joinComma(affected)))
		}
	}
	if !membersWorld {
		var members []string
		for _, e := range entries {
			if e.Members && nowEnabled[e.Name] {
				members = append(members, e.Name)
			}
		}
		if len(members) > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf(
				"Members plugins are switched on but this is not a members world, so they will not load: %s.",
				joinComma(members)))
		}
	}
	sort.Strings(plan.Errors)
	return plan
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func boolKeys(m map[string]any) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func joinComma(items []string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += ", "
		}
		out += item
	}
	return out
}

// mergedExperienceMultiplier reads the effective XP rate from a
// merged config (default 1).
func mergedExperienceMultiplier(merged map[string]any) float64 {
	switch v := merged["experienceMultiplier"].(type) {
	case json.Number:
		if f, err := v.Float64(); err == nil && f > 0 && !math.IsInf(f, 0) {
			return f
		}
	case float64:
		if v > 0 {
			return v
		}
	}
	return 1
}
