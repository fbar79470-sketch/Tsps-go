package consumables

// The food table types: the Go form of
// plugins/items/data/food.json (248 foods), transcribed by
// gen_food.go into fooddata.go (//go:generate, SHA-256
// verified, round-trip tested). The JSON forms are the
// format docs/food.md documents and Food.plugin.js reads:
//
//   - heal: a number, {min,max} (a roll), {flat,percent}
//     (percent of the Hitpoints level), or {lowestOf,round}
//     (the Neypotzli foods).
//   - bites: the bite names in order, or a count when the
//     bites share one name (ids lowest-first are the bites).
//   - eatDelay: one delay, or one per bite.
//   - boost/restore values: a number (flat) or
//     {flat,percent} (percent a fraction of the base level).
//   - healMessage: absent (the default line), a string, or
//     null (no line).
//
// The UnmarshalJSON methods exist for the generator and the
// round-trip test, which decode the upstream JSON into
// these types; the runtime reads only the generated table.

import (
	"encoding/json"
	"fmt"
	"sort"
)

// healKind discriminates the heal forms.
type healKind int

const (
	healNone healKind = iota
	healNumber
	healRange
	healFlatPercent
	healLowestOf
)

// lowestOfEntry is one {skill: divisor} pair of a
// lowestOf heal.
type lowestOfEntry struct {
	Skill   string
	Divisor int
}

// healSpec is one food heal form.
type healSpec struct {
	Kind         healKind
	Flat         int // healNumber value; healFlatPercent flat part
	Min          int // healRange
	Max          int // healRange
	Percent      int // healFlatPercent: percent of Hitpoints level
	LowestOf     []lowestOfEntry
	RoundNearest bool
}

// UnmarshalJSON decodes the four heal forms.
func (h *healSpec) UnmarshalJSON(raw []byte) error {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		*h = healSpec{Kind: healNumber, Flat: number}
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
		return fmt.Errorf("consumables: heal: %w", err)
	}
	switch {
	case object.Min != nil:
		max := 0
		if object.Max != nil {
			max = *object.Max
		}
		*h = healSpec{Kind: healRange, Min: *object.Min, Max: max}
	case object.LowestOf != nil:
		entries := make([]lowestOfEntry, 0, len(object.LowestOf))
		for skill, divisor := range object.LowestOf {
			entries = append(entries, lowestOfEntry{Skill: skill, Divisor: divisor})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Skill < entries[j].Skill })
		*h = healSpec{Kind: healLowestOf, LowestOf: entries, RoundNearest: object.Round == "nearest"}
	default:
		flat, percent := 0, 0
		if object.Flat != nil {
			flat = *object.Flat
		}
		if object.Percent != nil {
			percent = *object.Percent
		}
		*h = healSpec{Kind: healFlatPercent, Flat: flat, Percent: percent}
	}
	return nil
}

// skillAmount is one boost/drain/restore entry: a flat
// amount plus a percent (a fraction) of the base level.
type skillAmount struct {
	Skill   string
	Flat    int
	Percent float64
}

// skillAmounts is a skill-name-keyed amount map decoded in
// sorted skill order (the generator and the round-trip
// test agree on the order; the effects on distinct skills
// commute).
type skillAmounts []skillAmount

// UnmarshalJSON decodes {skill: number | {flat,percent}}.
func (s *skillAmounts) UnmarshalJSON(raw []byte) error {
	var bySkill map[string]json.RawMessage
	if err := json.Unmarshal(raw, &bySkill); err != nil {
		return fmt.Errorf("consumables: skill amounts: %w", err)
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
				return fmt.Errorf("consumables: skill amount %q: %w", skill, err)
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

// energySpec is a run-energy restore: a flat percent, or a
// {min,max} percent roll (White tree fruit).
type energySpec struct {
	Flat  int
	Min   int
	Max   int
	Roll  bool
	IsSet bool
}

// UnmarshalJSON decodes a number or {min,max}.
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
		return fmt.Errorf("consumables: runEnergy: %w", err)
	}
	*e = energySpec{Min: object.Min, Max: object.Max, Roll: true, IsSet: true}
	return nil
}

// foodEffect is the stat-effect half of a food, an outcome,
// or a delayed second heal (Food.plugin.js applyStats):
// boosts, drains, restores, run energy, the stamina emit,
// and the poison cures.
type foodEffect struct {
	Boost      skillAmounts `json:"boost"`
	Drain      skillAmounts `json:"drain"`
	Restore    skillAmounts `json:"restore"`
	RunEnergy  energySpec   `json:"runEnergy"`
	Stamina    bool         `json:"stamina"`
	CureVenom  bool         `json:"cureVenom"`
	CurePoison bool         `json:"curePoison"`
}

// overhealSpec is a food's overheal allowance ({percent,
// max}: a share of the level, rounded down, at most max).
type overhealSpec struct {
	Percent int `json:"percent"`
	Max     int `json:"max"`
}

// thenSpec is a hunter meat's delayed second heal.
type thenSpec struct {
	Ticks int `json:"ticks"`
	Heal  int `json:"heal"`
	foodEffect
}

// foodOutcome is one weighted outcome of a food with an
// effect table (the kebabs).
type foodOutcome struct {
	Weight       int       `json:"weight"`
	Heal         *healSpec `json:"heal"`
	DrainRandom  int       `json:"drainRandom"`
	Message      string    `json:"message"`
	DrainMessage string    `json:"drainMessage"`
	foodEffect
}

// refusalEntry is one refusedIn area refusal.
type refusalEntry struct {
	Area    string
	Message string
}

// refusals decodes the refusedIn map in sorted area order.
type refusals []refusalEntry

// UnmarshalJSON decodes {area: message}.
func (r *refusals) UnmarshalJSON(raw []byte) error {
	var byArea map[string]string
	if err := json.Unmarshal(raw, &byArea); err != nil {
		return fmt.Errorf("consumables: refusedIn: %w", err)
	}
	out := make(refusals, 0, len(byArea))
	for area, message := range byArea {
		out = append(out, refusalEntry{Area: area, Message: message})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Area < out[j].Area })
	*r = out
	return nil
}

// optString is a healMessage: Set false is absent (the
// default line), Set with "" is JSON null (no line), Set
// with text is that line.
type optString struct {
	Set   bool
	Value string
}

// UnmarshalJSON decodes null or a string.
func (o *optString) UnmarshalJSON(raw []byte) error {
	if string(raw) == "null" {
		*o = optString{Set: true}
		return nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return fmt.Errorf("consumables: healMessage: %w", err)
	}
	*o = optString{Set: true, Value: value}
	return nil
}

var (
	countsEatenTrue  = true
	countsEatenFalse = false
)

// foodRow is one food.json entry.
type foodRow struct {
	Name         string        `json:"name"`
	ItemID       int           `json:"itemId"` // 0 = name-keyed
	Bites        []string      `json:"-"`
	BiteCount    int           `json:"-"` // numeric bites; 0 = not numeric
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

// UnmarshalJSON decodes a food row, splitting the
// polymorphic bites/eatDelay fields.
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
				return fmt.Errorf("consumables: bites: %w", err)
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
				return fmt.Errorf("consumables: eatDelay: %w", err)
			}
			f.EatDelays = []int{delay}
		}
	}
	return nil
}

// foodDoc is the food.json document.
type foodDoc struct {
	Foods []foodRow `json:"foods"`
}

// skillIndexByName maps the data's skill names ("farming")
// to skill indices (Food.plugin.js skill(): Skill[name]
// uppercased). The names are the Skill enum's.
var skillIndexByName = map[string]int{
	"attack": 0, "defence": 1, "strength": 2, "hitpoints": 3,
	"ranged": 4, "prayer": 5, "magic": 6, "cooking": 7,
	"woodcutting": 8, "fletching": 9, "fishing": 10,
	"firemaking": 11, "crafting": 12, "smithing": 13,
	"mining": 14, "herblore": 15, "agility": 16,
	"thieving": 17, "slayer": 18, "farming": 19,
	"runecrafting": 20, "construction": 21, "hunter": 22,
	"sailing": 23,
}
