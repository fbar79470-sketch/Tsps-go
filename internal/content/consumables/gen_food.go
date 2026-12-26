//go:build ignore

// Generator for fooddata.go: transcribes the upstream
// food.json (plugins/items/data/food.json in the TSPS
// checkout) into Go literals. Run with `go generate
// ./internal/content/consumables/`; the output is checked
// in, so the package builds without the upstream checkout
// present.
//
// No JSON is imported verbatim into the repo: the values
// are transcribed into Go source (the Phase 62 sailing
// precedent). The file's SHA-256 is verified before
// transcription; a mismatch fails the run. The data
// directory defaults to the TSPS worktree beside this repo
// (../../../../tsps-bfd81e3/server/plugins/items/data);
// pass a different directory as the first argument, or set
// TSPS_DATA_DIR.
//
// The mirror types below duplicate the package's food
// types (foodtypes.go) so the generator stays a standalone
// main package; the round-trip test in food_test.go
// re-decodes the upstream JSON through the package types
// and deep-compares, which catches any drift between the
// two decoders.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const foodSHA256 = "1125eb1a4eeccd7f9552a24731f6afd68eddb4e0a1c92d457f9b97cab3202caf"

func dataDir() string {
	if dir := os.Getenv("TSPS_DATA_DIR"); dir != "" {
		return dir
	}
	if len(os.Args) > 1 {
		return os.Args[1]
	}
	return "../../../../tsps-bfd81e3/server/plugins/items/data"
}

type healSpec struct {
	Kind         int // 1 number, 2 range, 3 flatPercent, 4 lowestOf
	Flat         int
	Min          int
	Max          int
	Percent      int
	LowestOf     []lowestOfEntry
	RoundNearest bool
}

type lowestOfEntry struct {
	Skill   string
	Divisor int
}

func (h *healSpec) UnmarshalJSON(raw []byte) error {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		*h = healSpec{Kind: 1, Flat: number}
		return nil
	}
	var object struct {
		Min      *int           `json:"min"`
		Max      *int           `json:"max"`
		Flat     *int           `json:"flat"`
		Percent  *int           `json:"percent"`
		LowestOf map[string]int `json:"lowestOf"`
		Round    string         `json:"round"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	switch {
	case object.Min != nil:
		max := 0
		if object.Max != nil {
			max = *object.Max
		}
		*h = healSpec{Kind: 2, Min: *object.Min, Max: max}
	case object.LowestOf != nil:
		entries := make([]lowestOfEntry, 0, len(object.LowestOf))
		for skill, divisor := range object.LowestOf {
			entries = append(entries, lowestOfEntry{Skill: skill, Divisor: divisor})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Skill < entries[j].Skill })
		*h = healSpec{Kind: 4, LowestOf: entries, RoundNearest: object.Round == "nearest"}
	default:
		flat, percent := 0, 0
		if object.Flat != nil {
			flat = *object.Flat
		}
		if object.Percent != nil {
			percent = *object.Percent
		}
		*h = healSpec{Kind: 3, Flat: flat, Percent: percent}
	}
	return nil
}

type skillAmount struct {
	Skill   string
	Flat    int
	Percent float64
}

type skillAmounts []skillAmount

func (s *skillAmounts) UnmarshalJSON(raw []byte) error {
	var bySkill map[string]json.RawMessage
	if err := json.Unmarshal(raw, &bySkill); err != nil {
		return err
	}
	out := make(skillAmounts, 0, len(bySkill))
	for skill, value := range bySkill {
		amount := skillAmount{Skill: skill}
		var flat int
		if err := json.Unmarshal(value, &flat); err == nil {
			amount.Flat = flat
		} else {
			var object struct {
				Flat    int     `json:"flat"`
				Percent float64 `json:"percent"`
			}
			if err := json.Unmarshal(value, &object); err != nil {
				return err
			}
			amount.Flat = object.Flat
			amount.Percent = object.Percent
		}
		out = append(out, amount)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Skill < out[j].Skill })
	*s = out
	return nil
}

type energySpec struct {
	Flat  int
	Min   int
	Max   int
	Roll  bool
	IsSet bool
}

func (e *energySpec) UnmarshalJSON(raw []byte) error {
	var flat int
	if err := json.Unmarshal(raw, &flat); err == nil {
		*e = energySpec{Flat: flat, IsSet: true}
		return nil
	}
	var object struct {
		Min int `json:"min"`
		Max int `json:"max"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	*e = energySpec{Min: object.Min, Max: object.Max, Roll: true, IsSet: true}
	return nil
}

type foodEffect struct {
	Boost      skillAmounts `json:"boost"`
	Drain      skillAmounts `json:"drain"`
	Restore    skillAmounts `json:"restore"`
	RunEnergy  energySpec   `json:"runEnergy"`
	Stamina    bool         `json:"stamina"`
	CureVenom  bool         `json:"cureVenom"`
	CurePoison bool         `json:"curePoison"`
}

type overhealSpec struct {
	Percent int `json:"percent"`
	Max     int `json:"max"`
}

type thenSpec struct {
	Ticks int `json:"ticks"`
	Heal  int `json:"heal"`
	foodEffect
}

type foodOutcome struct {
	Weight       int       `json:"weight"`
	Heal         *healSpec `json:"heal"`
	DrainRandom  int       `json:"drainRandom"`
	Message      string    `json:"message"`
	DrainMessage string    `json:"drainMessage"`
	foodEffect
}

type refusalEntry struct {
	Area    string
	Message string
}

type refusals []refusalEntry

func (r *refusals) UnmarshalJSON(raw []byte) error {
	var byArea map[string]string
	if err := json.Unmarshal(raw, &byArea); err != nil {
		return err
	}
	out := make(refusals, 0, len(byArea))
	for area, message := range byArea {
		out = append(out, refusalEntry{Area: area, Message: message})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area < out[j].Area })
	*r = out
	return nil
}

type optString struct {
	Set   bool
	Value string
}

func (o *optString) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*o = optString{Set: true}
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*o = optString{Set: true, Value: value}
	return nil
}

type foodRow struct {
	Name         string        `json:"name"`
	ItemID       int           `json:"itemId"`
	Bites        []string      `json:"-"`
	BiteCount    int           `json:"-"`
	Heal         *healSpec     `json:"heal"`
	Special      string        `json:"special"`
	Overheal     *overhealSpec `json:"overheal"`
	EatDelays    []int         `json:"-"`
	EatPerBite   bool          `json:"-"`
	Combo        bool          `json:"combo"`
	Option       string        `json:"option"`
	Leaves       string        `json:"leaves"`
	Message      string        `json:"message"`
	Messages     []string      `json:"messages"`
	HealMessage  optString     `json:"healMessage"`
	AfterMessage string        `json:"afterMessage"`
	// MessageType "game" keeps eat/after lines as game
	// messages; otherwise they are spam (filterable).
	MessageType       string `json:"messageType"`
	FullHealthMessage string `json:"fullHealthMessage"`
	LeavesInFreeSlot  bool   `json:"leavesInFreeSlot"`
	CountsEaten       *bool  `json:"countsEaten"`
	Say               string `json:"say"`
	Refuse            string `json:"refuse"`
	foodEffect
	PoisonImmunity int           `json:"poisonImmunity"`
	PoisonDose     int           `json:"poisonDose"`
	VenomDamage    int           `json:"venomDamage"`
	Then           *thenSpec     `json:"then"`
	Outcomes       []foodOutcome `json:"outcomes"`
	Area           string        `json:"area"`
	RefusedIn      refusals      `json:"refusedIn"`
}

func (f *foodRow) UnmarshalJSON(raw []byte) error {
	type alias foodRow
	var decoded alias
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	*f = foodRow(decoded)
	var poly struct {
		Bites    json.RawMessage `json:"bites"`
		EatDelay json.RawMessage `json:"eatDelay"`
	}
	if err := json.Unmarshal(raw, &poly); err != nil {
		return err
	}
	if poly.Bites != nil {
		var names []string
		if err := json.Unmarshal(poly.Bites, &names); err == nil {
			f.Bites = names
		} else {
			var count int
			if err := json.Unmarshal(poly.Bites, &count); err != nil {
				return err
			}
			f.BiteCount = count
		}
	}
	if poly.EatDelay != nil {
		var delays []int
		if err := json.Unmarshal(poly.EatDelay, &delays); err == nil {
			f.EatDelays = delays
			f.EatPerBite = true
		} else {
			var delay int
			if err := json.Unmarshal(poly.EatDelay, &delay); err != nil {
				return err
			}
			f.EatDelays = []int{delay}
		}
	}
	return nil
}

type foodDoc struct {
	Foods []foodRow `json:"foods"`
}

func main() {
	dir := dataDir()
	raw, err := os.ReadFile(filepath.Join(dir, "food.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != foodSHA256 {
		fmt.Fprintf(os.Stderr, "food.json SHA-256 mismatch: got %s, want %s\n", got, foodSHA256)
		os.Exit(1)
	}
	var doc foodDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var b strings.Builder
	b.WriteString("// Code generated by gen_food.go from plugins/items/data/food.json\n")
	b.WriteString("// (TSPS commit bfd81e3, SHA-256 " + foodSHA256 + "). DO NOT EDIT.\n")
	b.WriteString("// Regenerate with `go generate ./internal/content/consumables/`.\n\n")
	b.WriteString("package consumables\n\n")
	b.WriteString("// foodRows is the transcribed food table (248 foods),\n")
	b.WriteString("// in food.json order. The round-trip test in\n")
	b.WriteString("// food_test.go re-decodes the upstream JSON and\n")
	b.WriteString("// deep-compares it against this table.\n")
	b.WriteString("var foodRows = []foodRow{\n")
	for _, food := range doc.Foods {
		b.WriteString("\t" + foodLiteral(food) + ",\n")
	}
	b.WriteString("}\n")
	if err := writeFormatted("fooddata.go", b.String()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote fooddata.go (%d foods)\n", len(doc.Foods))
}

func q(s string) string { return strconv.Quote(s) }

var healKindNames = map[int]string{1: "healNumber", 2: "healRange", 3: "healFlatPercent", 4: "healLowestOf"}

func healLiteral(h *healSpec) string {
	if h == nil {
		return "nil"
	}
	fields := []string{"Kind: " + healKindNames[h.Kind]}
	if h.Flat != 0 {
		fields = append(fields, fmt.Sprintf("Flat: %d", h.Flat))
	}
	if h.Min != 0 {
		fields = append(fields, fmt.Sprintf("Min: %d", h.Min))
	}
	if h.Max != 0 {
		fields = append(fields, fmt.Sprintf("Max: %d", h.Max))
	}
	if h.Percent != 0 {
		fields = append(fields, fmt.Sprintf("Percent: %d", h.Percent))
	}
	if len(h.LowestOf) > 0 {
		parts := make([]string, len(h.LowestOf))
		for i, e := range h.LowestOf {
			parts[i] = fmt.Sprintf("{Skill: %s, Divisor: %d}", q(e.Skill), e.Divisor)
		}
		fields = append(fields, "LowestOf: []lowestOfEntry{"+strings.Join(parts, ", ")+"}")
	}
	if h.RoundNearest {
		fields = append(fields, "RoundNearest: true")
	}
	return "&healSpec{" + strings.Join(fields, ", ") + "}"
}

func amountsLiteral(amounts skillAmounts) string {
	if len(amounts) == 0 {
		return "nil"
	}
	parts := make([]string, len(amounts))
	for i, a := range amounts {
		parts[i] = fmt.Sprintf("{Skill: %s, Flat: %d, Percent: %s}", q(a.Skill), a.Flat, strconv.FormatFloat(a.Percent, 'g', -1, 64))
	}
	return "skillAmounts{" + strings.Join(parts, ", ") + "}"
}

func effectLiteral(e foodEffect) string {
	var fields []string
	if len(e.Boost) > 0 {
		fields = append(fields, "Boost: "+amountsLiteral(e.Boost))
	}
	if len(e.Drain) > 0 {
		fields = append(fields, "Drain: "+amountsLiteral(e.Drain))
	}
	if len(e.Restore) > 0 {
		fields = append(fields, "Restore: "+amountsLiteral(e.Restore))
	}
	if e.RunEnergy.IsSet {
		fields = append(fields, fmt.Sprintf("RunEnergy: energySpec{Flat: %d, Min: %d, Max: %d, Roll: %v, IsSet: true}", e.RunEnergy.Flat, e.RunEnergy.Min, e.RunEnergy.Max, e.RunEnergy.Roll))
	}
	if e.Stamina {
		fields = append(fields, "Stamina: true")
	}
	if e.CureVenom {
		fields = append(fields, "CureVenom: true")
	}
	if e.CurePoison {
		fields = append(fields, "CurePoison: true")
	}
	return "foodEffect{" + strings.Join(fields, ", ") + "}"
}

func foodLiteral(f foodRow) string {
	var fields []string
	fields = append(fields, "Name: "+q(f.Name))
	if f.ItemID != 0 {
		fields = append(fields, fmt.Sprintf("ItemID: %d", f.ItemID))
	}
	if len(f.Bites) > 0 {
		parts := make([]string, len(f.Bites))
		for i, name := range f.Bites {
			parts[i] = q(name)
		}
		fields = append(fields, "Bites: []string{"+strings.Join(parts, ", ")+"}")
	}
	if f.BiteCount != 0 {
		fields = append(fields, fmt.Sprintf("BiteCount: %d", f.BiteCount))
	}
	if f.Heal != nil {
		fields = append(fields, "Heal: "+healLiteral(f.Heal))
	}
	if f.Special != "" {
		fields = append(fields, "Special: "+q(f.Special))
	}
	if f.Overheal != nil {
		fields = append(fields, fmt.Sprintf("Overheal: &overhealSpec{Percent: %d, Max: %d}", f.Overheal.Percent, f.Overheal.Max))
	}
	if len(f.EatDelays) > 0 {
		parts := make([]string, len(f.EatDelays))
		for i, d := range f.EatDelays {
			parts[i] = strconv.Itoa(d)
		}
		fields = append(fields, "EatDelays: []int{"+strings.Join(parts, ", ")+"}")
		if f.EatPerBite {
			fields = append(fields, "EatPerBite: true")
		}
	}
	if f.Combo {
		fields = append(fields, "Combo: true")
	}
	if f.Option != "" {
		fields = append(fields, "Option: "+q(f.Option))
	}
	if f.Leaves != "" {
		fields = append(fields, "Leaves: "+q(f.Leaves))
	}
	if f.Message != "" {
		fields = append(fields, "Message: "+q(f.Message))
	}
	if len(f.Messages) > 0 {
		parts := make([]string, len(f.Messages))
		for i, m := range f.Messages {
			parts[i] = q(m)
		}
		fields = append(fields, "Messages: []string{"+strings.Join(parts, ", ")+"}")
	}
	if f.HealMessage.Set {
		fields = append(fields, "HealMessage: optString{Set: true, Value: "+q(f.HealMessage.Value)+"}")
	}
	if f.AfterMessage != "" {
		fields = append(fields, "AfterMessage: "+q(f.AfterMessage))
	}
	if f.MessageType != "" {
		fields = append(fields, "MessageType: "+q(f.MessageType))
	}
	if f.FullHealthMessage != "" {
		fields = append(fields, "FullHealthMessage: "+q(f.FullHealthMessage))
	}
	if f.LeavesInFreeSlot {
		fields = append(fields, "LeavesInFreeSlot: true")
	}
	if f.CountsEaten != nil {
		if *f.CountsEaten {
			fields = append(fields, "CountsEaten: &countsEatenTrue")
		} else {
			fields = append(fields, "CountsEaten: &countsEatenFalse")
		}
	}
	if f.Say != "" {
		fields = append(fields, "Say: "+q(f.Say))
	}
	if f.Refuse != "" {
		fields = append(fields, "Refuse: "+q(f.Refuse))
	}
	if effect := effectLiteral(f.foodEffect); effect != "foodEffect{}" {
		fields = append(fields, "foodEffect: "+effect)
	}
	if f.PoisonImmunity != 0 {
		fields = append(fields, fmt.Sprintf("PoisonImmunity: %d", f.PoisonImmunity))
	}
	if f.PoisonDose != 0 {
		fields = append(fields, fmt.Sprintf("PoisonDose: %d", f.PoisonDose))
	}
	if f.VenomDamage != 0 {
		fields = append(fields, fmt.Sprintf("VenomDamage: %d", f.VenomDamage))
	}
	if f.Then != nil {
		then := fmt.Sprintf("&thenSpec{Ticks: %d, Heal: %d", f.Then.Ticks, f.Then.Heal)
		if effect := effectLiteral(f.Then.foodEffect); effect != "foodEffect{}" {
			then += ", foodEffect: " + effect
		}
		then += "}"
		fields = append(fields, "Then: "+then)
	}
	if len(f.Outcomes) > 0 {
		parts := make([]string, len(f.Outcomes))
		for i, o := range f.Outcomes {
			var ofields []string
			ofields = append(ofields, fmt.Sprintf("Weight: %d", o.Weight))
			if o.Heal != nil {
				ofields = append(ofields, "Heal: "+healLiteral(o.Heal))
			}
			if o.DrainRandom != 0 {
				ofields = append(ofields, fmt.Sprintf("DrainRandom: %d", o.DrainRandom))
			}
			if o.Message != "" {
				ofields = append(ofields, "Message: "+q(o.Message))
			}
			if o.DrainMessage != "" {
				ofields = append(ofields, "DrainMessage: "+q(o.DrainMessage))
			}
			if effect := effectLiteral(o.foodEffect); effect != "foodEffect{}" {
				ofields = append(ofields, "foodEffect: "+effect)
			}
			parts[i] = "{" + strings.Join(ofields, ", ") + "}"
		}
		fields = append(fields, "Outcomes: []foodOutcome{"+strings.Join(parts, ", ")+"}")
	}
	if f.Area != "" {
		fields = append(fields, "Area: "+q(f.Area))
	}
	if len(f.RefusedIn) > 0 {
		parts := make([]string, len(f.RefusedIn))
		for i, r := range f.RefusedIn {
			parts[i] = fmt.Sprintf("{Area: %s, Message: %s}", q(r.Area), q(r.Message))
		}
		fields = append(fields, "RefusedIn: refusals{"+strings.Join(parts, ", ")+"}")
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// writeFormatted gofmt-formats the generated source and
// writes it, so regeneration stays gofmt-clean.
func writeFormatted(name, source string) error {
	formatted, err := format.Source([]byte(source))
	if err != nil {
		return err
	}
	return os.WriteFile(name, formatted, 0o644)
}
