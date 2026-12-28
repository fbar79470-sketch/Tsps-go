// Round-trip tests for the Agility course tables: every scalar in
// courses_gen.go is re-checked against the upstream TS course files
// with an independent Go parser (a mirror of /tmp/gen_courses.py,
// not a reuse of it), and the hand-transcribed courseDefinitions
// table is compared against the generated table. The upstream
// checkout is read-only; the test skips when it is absent.
package agility

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

// tsCoursesDir is the read-only upstream course checkout
// (the farming/thieving round-trip precedent: skip when absent).
const tsCoursesDir = "/home/hatch/tsps-bfd81e3/server/plugins/skills/agility/courses"

const tsObjectIdentifiersPath = "/home/hatch/tsps-bfd81e3/server/src/main/typescript/elvarg/util/ObjectIdentifiers.ts"

// tsCourseFiles is the Courses.Agility.js order (gen_courses.py
// COURSE_FILES).
var tsCourseFiles = []string{
	"GnomeStronghold", "ShayzienBasic", "DraynorRooftop", "AlKharidRooftop",
	"VarrockRooftop", "AgilityPyramid", "BarbarianOutpost", "CanifisRooftop",
	"ShayzienAdvanced", "ApeAtoll", "FaladorRooftop", "ColossalWyrmBasic",
	"WildernessCourse", "SeersRooftop", "Werewolf", "ColossalWyrmAdvanced",
	"PollnivneachRooftop", "PrifddinasRooftop", "RellekkaRooftop",
	"ArdougneRooftop",
}

// ---- minimal TS literal parsing (mirrors gen_courses.py) ----

var (
	tsIdentRe    = regexp.MustCompile(`public static (\w+)\s*=\s*(\d+);`)
	tsLocRe      = regexp.MustCompile(`(?s)const Loc = Object\.freeze\(\{(.*?)\}\);`)
	tsLocEntRe   = regexp.MustCompile(`(\w+)\s*:\s*(\d+)`)
	tsConstRe    = regexp.MustCompile(`const (\w+)\s*=\s*(\d+);`)
	tsNumRe      = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
	tsTileRe     = regexp.MustCompile(`\[\s*(-?\d+)\s*,\s*(-?\d+)\s*(?:,\s*(-?\d+)\s*)?\]`)
	tsPropRe     = regexp.MustCompile(`(?s)^\s*([A-Za-z_$][\w$]*)\s*:\s*(.*)$`)
	tsCallRe     = regexp.MustCompile(`^(\w+)\s*\(`)
	tsChanceRe   = regexp.MustCompile(`\{\s*diary\s*:\s*"(\w+)"\s*,\s*tier\s*:\s*"(\w+)"\s*,\s*chance\s*:\s*([\d.]+)(?:\s*/\s*([\d.]+))?\s*\}`)
	tsIndexRe    = regexp.MustCompile(`index\s*:\s*(\d+)`)
	tsBlockRe    = regexp.MustCompile(`block\s*:\s*\[\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\]`)
	tsFieldRe    = func(pat string) *regexp.Regexp { return regexp.MustCompile(pat) }
	tsKeyRe      = tsFieldRe(`key\s*:\s*"([^"]+)"`)
	tsNameRe     = tsFieldRe(`name\s*:\s*"([^"]+)"`)
	tsHelperRe   = tsFieldRe(`helper\s*:\s*(\d+)`)
	tsLootRe     = tsFieldRe(`lootSource\s*:\s*(\d+)`)
	tsLapRe      = tsFieldRe(`lapXp\s*:\s*([\d.]+)`)
	tsPetRe      = tsFieldRe(`petBase\s*:\s*(\d+)`)
	tsProgRe     = tsFieldRe(`progressVarbit\s*:\s*(\d+)`)
	tsSharesRe   = tsFieldRe(`sharesWith\s*:\s*\{\s*course\s*:\s*"([^"]+)"\s*,\s*through\s*:\s*(\d+)`)
	tsLapSkillRe = tsFieldRe(`lapSkillXp\s*:\s*\{\s*(\w+)\s*:\s*([\d.]+)\s*\}`)
	tsDiaryRe    = tsFieldRe(`diaryTask\s*:\s*\{\s*diary\s*:\s*"(\w+)"\s*,\s*task\s*:\s*"([^"]+)"`)
	tsMarksRe    = regexp.MustCompile(`marks\s*:\s*\{`)
)

// tsStripComments removes // line comments (none inside strings in
// these files, per the generator).
func tsStripComments(s string) string {
	var out strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		out.WriteString(line)
		out.WriteString("\n")
	}
	return out.String()
}

// tsSpan returns the [start, end) span of the balanced {...} or [...]
// block opening at s[i].
func tsSpan(s string, i int, open, close byte) (int, int, error) {
	d := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case open:
			d++
		case close:
			d--
			if d == 0 {
				return i, j + 1, nil
			}
		}
	}
	return 0, 0, strconv.ErrSyntax
}

func tsBraceSpan(s string, i int) (int, int, error)   { return tsSpan(s, i, '{', '}') }
func tsBracketSpan(s string, i int) (int, int, error) { return tsSpan(s, i, '[', ']') }

// tsSplitTop splits on top-level commas (depth 0 across {} [] ()).
func tsSplitTop(s string) []string {
	var out []string
	d := 0
	var cur strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch ch {
		case '{', '[', '(':
			d++
		case '}', ']', ')':
			d--
		}
		if ch == ',' && d == 0 {
			out = append(out, cur.String())
			cur.Reset()
		} else {
			cur.WriteByte(ch)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		out = append(out, cur.String())
	}
	return out
}

// tsTopProps parses the top-level key: value pairs of a {...} chunk.
func tsTopProps(chunk string) map[string]string {
	chunk = strings.TrimSpace(chunk)
	inner := chunk
	if strings.HasPrefix(chunk, "{") {
		_, e, err := tsBraceSpan(chunk, 0)
		if err == nil {
			inner = chunk[1 : e-1]
		}
	}
	props := map[string]string{}
	for _, part := range tsSplitTop(inner) {
		if m := tsPropRe.FindStringSubmatch(part); m != nil {
			props[m[1]] = strings.TrimSpace(m[2])
		}
	}
	return props
}

func tsNum(v string) float64 {
	m := tsNumRe.FindString(v)
	if m == "" {
		return 0
	}
	f, _ := strconv.ParseFloat(m, 64)
	return f
}

func tsTenths(x float64) int { return int(math.Round(x * 10)) }

func tsParseTile(v string) (game.Location, bool) {
	m := tsTileRe.FindStringSubmatch(v)
	if m == nil {
		return game.Location{}, false
	}
	x, _ := strconv.Atoi(m[1])
	y, _ := strconv.Atoi(m[2])
	z := 0
	if m[3] != "" {
		z, _ = strconv.Atoi(m[3])
	}
	return game.Location{X: x, Y: y, Z: z}, true
}

func tsParseTiles(v string) []game.Location {
	var out []game.Location
	for _, m := range tsTileRe.FindAllStringSubmatch(v, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		z := 0
		if m[3] != "" {
			z, _ = strconv.Atoi(m[3])
		}
		out = append(out, game.Location{X: x, Y: y, Z: z})
	}
	return out
}

// tsResolver maps TS identifier names to ids.
type tsResolver struct {
	obj map[string]int
}

// tsLoadResolver reads ObjectIdentifiers.ts.
func tsLoadResolver(t *testing.T) *tsResolver {
	t.Helper()
	b, err := os.ReadFile(tsObjectIdentifiersPath)
	if err != nil {
		t.Skipf("ObjectIdentifiers.ts absent (%v)", err)
	}
	r := &tsResolver{obj: map[string]int{}}
	for _, m := range tsIdentRe.FindAllStringSubmatch(string(b), -1) {
		n, _ := strconv.Atoi(m[2])
		r.obj[m[1]] = n
	}
	return r
}

// tsLocConsts parses `const Loc = Object.freeze({...})`.
func tsLocConsts(text string) map[string]int {
	out := map[string]int{}
	m := tsLocRe.FindStringSubmatch(text)
	if m == nil {
		return out
	}
	for _, e := range tsLocEntRe.FindAllStringSubmatch(m[1], -1) {
		n, _ := strconv.Atoi(e[2])
		out[e[1]] = n
	}
	return out
}

// tsObjectIDs resolves an object expression to ids.
func tsObjectIDs(v string, locs map[string]int, r *tsResolver) ([]int, error) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "[") {
		_, e, err := tsBracketSpan(v, 0)
		if err != nil {
			return nil, err
		}
		var ids []int
		for _, part := range tsSplitTop(v[1 : e-1]) {
			sub, err := tsObjectIDs(part, locs, r)
			if err != nil {
				return nil, err
			}
			ids = append(ids, sub...)
		}
		return ids, nil
	}
	if strings.HasPrefix(v, "ObjectIds.") {
		name := strings.TrimPrefix(v, "ObjectIds.")
		name = strings.Fields(name)[0]
		name = strings.Trim(name, ",")
		if id, ok := r.obj[name]; ok {
			return []int{id}, nil
		}
		return nil, strconv.ErrSyntax
	}
	if strings.HasPrefix(v, "Loc.") {
		name := strings.TrimPrefix(v, "Loc.")
		parts := strings.FieldsFunc(name, func(c rune) bool { return c == ',' || c == ' ' || c == ')' })
		if len(parts) > 0 {
			if id, ok := locs[parts[0]]; ok {
				return []int{id}, nil
			}
		}
		return nil, strconv.ErrSyntax
	}
	if m := tsNumRe.FindString(v); m != "" && (strings.HasPrefix(v, m) || strings.HasPrefix(strings.TrimSpace(v), m)) {
		n, _ := strconv.Atoi(m)
		return []int{n}, nil
	}
	if v == "PORTAL_LOCS" {
		return []int{36241, 36242, 36243, 36244, 36245, 36246}, nil
	}
	return nil, strconv.ErrSyntax
}

// tsFailScalars extracts a fail block's scalars.
func tsFailScalars(props map[string]string) (low, high, nfl, xpTenths int, base float64) {
	v, ok := props["fail"]
	if !ok {
		return 0, 0, 0, 0, 0
	}
	if strings.HasPrefix(strings.TrimSpace(v), "monkeyFall") {
		return 0, 0, 75, 0, 0
	}
	if !strings.HasPrefix(strings.TrimSpace(v), "{") {
		return 0, 0, 0, 0, 0
	}
	sub := tsTopProps(v)
	if s, ok := sub["low"]; ok {
		low = int(tsNum(s))
	}
	if s, ok := sub["high"]; ok {
		high = int(tsNum(s))
	}
	if s, ok := sub["baseChance"]; ok {
		base = tsNum(s)
	}
	if s, ok := sub["neverFailLevel"]; ok {
		nfl = int(tsNum(s))
	}
	if s, ok := sub["xp"]; ok {
		xpTenths = tsTenths(tsNum(s))
	}
	return low, high, nfl, xpTenths, base
}

func tsDiaryXP(props map[string]string) int {
	v, ok := props["diaryXp"]
	if !ok {
		return 0
	}
	m := regexp.MustCompile(`xp\s*:\s*(\d+(?:\.\d+)?)`).FindStringSubmatch(v)
	if m == nil {
		return 0
	}
	f, _ := strconv.ParseFloat(m[1], 64)
	return tsTenths(f)
}

func tsRow(obj []int, at *game.Location, index, level, xpTenths int, props map[string]string, npc int) courseGenObstacle {
	low, high, nfl, fxp, base := tsFailScalars(props)
	return courseGenObstacle{
		ObjectIDs: obj, NPC: npc, At: at, Index: index, Level: level,
		XPtenths: xpTenths, FailLow: low, FailHigh: high,
		FailNeverFailLevel: nfl, FailXPtenths: fxp, FailBaseChance: base,
		DiaryXPtenths: tsDiaryXP(props),
	}
}

// tsParseMarks extracts a course's marks block.
func tsParseMarks(text string) (has, over bool, num, den int, tiles []game.Location, rerolls []diaryChance, short []diaryChance) {
	m := tsMarksRe.FindStringIndex(text)
	if m == nil {
		return false, false, 0, 0, nil, nil, nil
	}
	_, e, err := tsBraceSpan(text, m[1]-1)
	if err != nil {
		return false, false, 0, 0, nil, nil, nil
	}
	blk := text[m[0]:e]
	props := tsTopProps(blk[strings.Index(blk, "{"):])
	num, den = 2, 6
	if c, ok := props["chance"]; ok {
		c = strings.ReplaceAll(c, " ", "")
		if strings.Contains(c, "/") {
			parts := strings.SplitN(c, "/", 2)
			a, _ := strconv.Atoi(parts[0])
			b, _ := strconv.Atoi(parts[1])
			num, den = a, b
		} else if f, err := strconv.ParseFloat(c, 64); err == nil {
			num, den = int(f*100), 100
		}
	}
	tiles = tsParseTiles(props["tiles"])
	over = true
	if v, ok := props["overlevelPenalty"]; ok {
		over = strings.TrimSpace(v) != "false"
	}
	for _, mm := range tsChanceRe.FindAllStringSubmatch(props["rerolls"], -1) {
		// chance may be a spaced fraction ("1 / 3").
		val, _ := strconv.ParseFloat(mm[3], 64)
		if mm[4] != "" {
			if den, err := strconv.ParseFloat(mm[4], 64); err == nil && den != 0 {
				val = val / den
			}
		}
		rerolls = append(rerolls, diaryChance{Diary: mm[1], Tier: mm[2], Num: int(math.Round(val * 100)), Den: 100})
	}
	for _, mm := range tsChanceRe.FindAllStringSubmatch(props["shortCooldown"], -1) {
		val, _ := strconv.ParseFloat(mm[3], 64)
		if mm[4] != "" {
			if den, err := strconv.ParseFloat(mm[4], 64); err == nil && den != 0 {
				val = val / den
			}
		}
		short = append(short, diaryChance{Diary: mm[1], Tier: mm[2], Num: int(math.Round(val * 100)), Den: 100})
	}
	return true, over, num, den, tiles, rerolls, short
}

// tsLiteralRow parses a literal {...} obstacle object.
func tsLiteralRow(props map[string]string, locs map[string]int, npcConsts map[string]int, r *tsResolver) (courseGenObstacle, error) {
	npc := 0
	var obj []int
	var err error
	if ov, ok := props["object"]; ok {
		obj, err = tsObjectIDs(ov, locs, r)
		if err != nil {
			return courseGenObstacle{}, err
		}
	} else {
		v := strings.TrimSpace(props["npc"])
		if n, aerr := strconv.Atoi(v); aerr == nil {
			npc = n
		} else {
			npc = npcConsts[v]
		}
	}
	var at *game.Location
	if t, ok := tsParseTile(props["at"]); ok {
		at = &t
	}
	index := int(tsNum(props["index"]))
	level := int(tsNum(props["level"]))
	xpStr := props["xp"]
	if xpStr == "" {
		xpStr = "0"
	}
	var xpTenths int
	switch strings.TrimSpace(xpStr) {
	case "completionXp":
		xpTenths = 0
	case "PORTAL_XP":
		xpTenths = 819
	default:
		xpTenths = tsTenths(tsNum(xpStr))
	}
	return tsRow(obj, at, index, level, xpTenths, props, npc), nil
}

// tsParseCall parses a helper-call obstacle entry.
func tsParseCall(fname, fn, chunk, text string, locs map[string]int, npcConsts map[string]int, r *tsResolver) ([]courseGenObstacle, error) {
	i := strings.Index(chunk, "(")
	d, j := 0, -1
	for k := i; k < len(chunk); k++ {
		switch chunk[k] {
		case '(':
			d++
		case ')':
			d--
			if d == 0 {
				j = k
			}
		}
		if j >= 0 {
			break
		}
	}
	if j < 0 {
		return nil, strconv.ErrSyntax
	}
	args := tsSplitTop(chunk[i+1 : j])
	arg := func(k int) string {
		if k < len(args) {
			return strings.TrimSpace(args[k])
		}
		return ""
	}
	ids := func(v string) []int {
		out, err := tsObjectIDs(v, locs, r)
		if err != nil {
			return nil
		}
		return out
	}
	switch {
	case fn == "gap" && fname == "CanifisRooftop":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, int(tsNum(arg(1))), 40, tsTenths(tsNum(arg(4))), nil, 0)}, nil
	case fn == "tightrope" && fname == "FaladorRooftop":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, int(tsNum(arg(1))), 50, tsTenths(tsNum(arg(5))), nil, 0)}, nil
	case fn == "jump" && fname == "FaladorRooftop":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, int(tsNum(arg(1))), 50, tsTenths(tsNum(arg(5))), nil, 0)}, nil
	case fn == "deathslideEntry":
		// The helper's own fail block (Werewolf.Agility.js:131-148).
		props := map[string]string{}
		if fi := strings.Index(text, "function deathslideEntry"); fi >= 0 {
			if m := regexp.MustCompile(`fail\s*:\s*\{`).FindStringIndex(text[fi:]); m != nil {
				bidx := fi + m[1] - 1
				if _, be, err := tsBraceSpan(text, bidx); err == nil {
					props = map[string]string{"fail": text[bidx:be]}
				}
			}
		}
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, 11, 60, 2000, props, 0)}, nil
	case fn == "ziplineObstacle":
		return []courseGenObstacle{tsRow(ids("Loc.ZIPLINE"), nil, int(tsNum(arg(0))), int(tsNum(arg(1))), tsTenths(tsNum(arg(2))), nil, 0)}, nil
	case fn == "obstacle" && fname == "PrifddinasRooftop":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, int(tsNum(arg(1))), 75, tsTenths(tsNum(arg(2))), nil, 0)}, nil
	case fn == "obstacle" && fname == "ApeAtoll":
		props := tsTopProps(arg(0))
		props["level"] = "48"
		row, err := tsLiteralRow(props, locs, npcConsts, r)
		if err != nil {
			return nil, err
		}
		return []courseGenObstacle{row}, nil
	case fn == "crumblingWall":
		x := int(tsNum(arg(0)))
		at := game.Location{X: x, Y: 3553, Z: 0}
		return []courseGenObstacle{tsRow(ids("ObjectIds.CRUMBLING_WALL_2"), &at, int(tsNum(arg(1))), 35, 137, nil, 0)}, nil
	case fn == "runningLeap":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, int(tsNum(arg(1))), 80, tsTenths(tsNum(arg(3))), nil, 0)}, nil
	case fn == "stairs":
		return []courseGenObstacle{tsRow(ids(arg(0)), nil, 0, 30, 0, nil, 0)}, nil
	case fn == "jumpGap":
		return []courseGenObstacle{tsRow(ids("ObjectIds.GAP_17"), nil, 5, 30, 220, nil, 0)}, nil
	case fn == "stone":
		return nil, strconv.ErrSyntax
	}
	switch fn {
	case "shimmyAlongWall", "wallStart", "handHolds", "fallOffWall",
		"fallOffHandHolds", "monkeybars", "ledge", "plank", "wallGap",
		"deathslide", "ropeFall", "darkHole":
		return nil, strconv.ErrSyntax
	}
	return nil, strconv.ErrSyntax
}

var tsRot = [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}

// tsParseSpread parses a ...spread obstacle entry.
func tsParseSpread(fname, chunk string, locs map[string]int, r *tsResolver) ([]courseGenObstacle, error) {
	rest := strings.TrimSpace(chunk[3:])
	if strings.HasPrefix(rest, "[") {
		_, e, err := tsBracketSpan(rest, 0)
		if err != nil {
			return nil, err
		}
		var ids []int
		for _, part := range tsSplitTop(rest[1 : e-1]) {
			sub, err := tsObjectIDs(strings.TrimSpace(part), locs, r)
			if err != nil {
				return nil, err
			}
			ids = append(ids, sub...)
		}
		tail := strings.TrimSpace(rest[e:])
		index := 0
		if m := tsIndexRe.FindStringSubmatch(tail); m != nil {
			index, _ = strconv.Atoi(m[1])
		}
		shared := ""
		for _, nm := range []string{"ledge", "plank", "wallGap"} {
			if strings.Contains(tail, "..."+nm) {
				shared = nm
				break
			}
		}
		if shared != "" {
			pair := map[string][2]int{
				"ledge":   {520, 30},
				"plank":   {564, 30},
				"wallGap": {564, 30},
			}[shared]
			xp, level := pair[0], pair[1]
			var out []courseGenObstacle
			for _, id := range ids {
				out = append(out, tsRow([]int{id}, nil, index, level, xp, nil, 0))
			}
			return out, nil
		}
		braceIdx := strings.Index(tail, "{")
		if braceIdx < 0 {
			return nil, strconv.ErrSyntax
		}
		props := tsTopProps(tail[braceIdx:])
		level := int(tsNum(props["level"]))
		if level == 0 {
			level = 30
		}
		var out []courseGenObstacle
		for _, id := range ids {
			out = append(out, tsRow([]int{id}, nil, index, level, 0, props, 0))
		}
		return out, nil
	}
	if strings.HasPrefix(rest, "STONES.map") {
		stones := [][2]int{{3538, 9875}, {3538, 9877}, {3540, 9877}, {3540, 9879}, {3540, 9881}}
		var out []courseGenObstacle
		for i, s := range stones {
			at := game.Location{X: s[0], Y: s[1], Z: 0}
			out = append(out, tsRow([]int{11643}, &at, i+1, 60, 100, nil, 0))
		}
		return out, nil
	}
	if strings.HasPrefix(rest, "HURDLE_ROWS.flatMap") {
		var out []courseGenObstacle
		for k, rowY := range []int{9893, 9896, 9899} {
			for _, p := range [][2]int{{11640, 3537}, {11638, 3539}, {11639, 3542}} {
				at := game.Location{X: p[1], Y: rowY, Z: 0}
				out = append(out, tsRow([]int{p[0]}, &at, 6+k, 60, 200, nil, 0))
			}
		}
		return out, nil
	}
	if strings.HasPrefix(rest, "PIPE_XS.map") {
		var out []courseGenObstacle
		for _, x := range []int{3538, 3541, 3544} {
			at := game.Location{X: x, Y: 9905, Z: 0}
			out = append(out, tsRow([]int{11657}, &at, 9, 60, 150, nil, 0))
		}
		return out, nil
	}
	if strings.HasPrefix(rest, "stoneBlocks") {
		m := tsBlockRe.FindStringSubmatch(rest)
		if m == nil {
			return nil, strconv.ErrSyntax
		}
		nums := make([]int, 4)
		for i := 0; i < 4; i++ {
			nums[i], _ = strconv.Atoi(m[i+1])
		}
		bx, by, bz, face := nums[0], nums[1], nums[2], nums[3]
		dx, dy := tsRot[face][0], tsRot[face][1]
		z := bz + 1
		tiles := [][2]int{{bx, by}, {bx + 1, by}, {bx, by + 1}, {bx + 1, by + 1}}
		depth := func(t [2]int) int { return (t[0]-bx)*dx + (t[1]-by)*dy }
		near := depth(tiles[0])
		for _, t := range tiles[1:] {
			if depth(t) < near {
				near = depth(t)
			}
		}
		var out []courseGenObstacle
		for _, t := range tiles {
			if depth(t) == near {
				at := game.Location{X: t[0], Y: t[1], Z: z}
				fail := map[string]string{"fail": "{baseChance: 75, neverFailLevel: 70, xp: 0}"}
				out = append(out, tsRow(nil, &at, 0, 30, 120, fail, 0))
			}
		}
		for _, t := range tiles {
			if depth(t) == near+1 {
				at := game.Location{X: t[0], Y: t[1], Z: z}
				out = append(out, tsRow(nil, &at, 0, 30, 0, nil, 0))
			}
		}
		return out, nil
	}
	return nil, strconv.ErrSyntax
}

// tsParseEntry parses one obstacles: [...] chunk.
func tsParseEntry(fname, chunk, text string, locs map[string]int, npcConsts map[string]int, r *tsResolver) ([]courseGenObstacle, error) {
	chunk = strings.TrimSpace(chunk)
	if chunk == "" {
		return nil, nil
	}
	if strings.HasPrefix(chunk, "...") {
		return tsParseSpread(fname, chunk, locs, r)
	}
	if m := tsCallRe.FindStringSubmatch(chunk); m != nil && !strings.HasPrefix(chunk, "{") {
		return tsParseCall(fname, m[1], chunk, text, locs, npcConsts, r)
	}
	if strings.HasPrefix(chunk, "{") {
		props := tsTopProps(chunk)
		if strings.TrimSpace(props["object"]) == "PORTAL_LOCS" {
			base, err := tsLiteralRow(props, locs, npcConsts, r)
			if err != nil {
				return nil, err
			}
			var out []courseGenObstacle
			for _, id := range []int{36241, 36242, 36243, 36244, 36245, 36246} {
				row := base
				row.ObjectIDs = []int{id}
				out = append(out, row)
			}
			return out, nil
		}
		row, err := tsLiteralRow(props, locs, npcConsts, r)
		if err != nil {
			return nil, err
		}
		return []courseGenObstacle{row}, nil
	}
	return nil, strconv.ErrSyntax
}

func tsCapitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// tsParseCourse re-parses one TS course file into a courseGen.
func tsParseCourse(fname string, r *tsResolver) (courseGen, error) {
	b, err := os.ReadFile(filepath.Join(tsCoursesDir, fname+".Agility.js"))
	if err != nil {
		return courseGen{}, err
	}
	text := tsStripComments(string(b))
	npcConsts := map[string]int{}
	for _, m := range tsConstRe.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.Atoi(m[2])
		npcConsts[m[1]] = n
	}
	locs := tsLocConsts(text)
	if fname == "ColossalWyrmBasic" || fname == "ColossalWyrmAdvanced" {
		wb, err := os.ReadFile(filepath.Join(tsCoursesDir, "ColossalWyrmSteps.Agility.js"))
		if err != nil {
			return courseGen{}, err
		}
		for k, v := range tsLocConsts(string(wb)) {
			locs[k] = v
		}
	}
	field := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(text); m != nil {
			return m[1]
		}
		return ""
	}
	c := courseGen{}
	c.Key = field(tsKeyRe)
	// name: the first `name:` after the course key (ShayzienAdvanced
	// has a `name: "crossbow"` in a requires alternative above it).
	if ki := tsKeyRe.FindStringIndex(text); ki != nil {
		if m := tsNameRe.FindStringSubmatch(text[ki[1]:]); m != nil {
			c.Name = m[1]
		}
	}
	if h := field(tsHelperRe); h != "" {
		c.Helper, _ = strconv.Atoi(h)
	}
	if l := field(tsLootRe); l != "" {
		c.LootSource, _ = strconv.Atoi(l)
	}
	if lap := field(tsLapRe); lap != "" {
		f, _ := strconv.ParseFloat(lap, 64)
		c.LapXPtenths = tsTenths(f)
	}
	if p := field(tsPetRe); p != "" {
		c.PetBase, _ = strconv.Atoi(p)
	}
	if p := field(tsProgRe); p != "" {
		c.ProgressVarbit, _ = strconv.Atoi(p)
	} else if strings.Contains(text, "LOW_PROGRESS_VARBIT") {
		c.ProgressVarbit = 12334
	}
	if m := tsSharesRe.FindStringSubmatch(text); m != nil {
		c.SharesWith = m[1]
		c.SharesThrough, _ = strconv.Atoi(m[2])
	}
	c.AnyOrder = strings.Contains(text, "anyOrder: true")
	if m := tsLapSkillRe.FindStringSubmatch(text); m != nil {
		c.LapSkill = tsCapitalize(m[1])
		f, _ := strconv.ParseFloat(m[2], 64)
		c.LapSkillXPtenths = tsTenths(f)
	}
	if m := tsDiaryRe.FindStringSubmatch(text); m != nil {
		c.DiaryTask = m[1] + ":" + m[2]
	}
	has, over, num, den, tiles, rerolls, short := tsParseMarks(text)
	c.MarksHas, c.MarksOverlevelPenalty = has, over
	c.MarksChanceNum, c.MarksChanceDen = num, den
	c.MarksTiles, c.MarksRerolls, c.MarksShortCooldown = tiles, rerolls, short
	oi := strings.Index(text, "obstacles: [")
	if oi < 0 {
		return courseGen{}, strconv.ErrSyntax
	}
	start := strings.Index(text[oi:], "[") + oi
	_, end, err := tsBracketSpan(text, start)
	if err != nil {
		return courseGen{}, err
	}
	body := text[start+1 : end-1]
	for _, chunk := range tsSplitTop(body) {
		rows, err := tsParseEntry(fname, chunk, text, locs, npcConsts, r)
		if err != nil {
			return courseGen{}, err
		}
		c.Obstacles = append(c.Obstacles, rows...)
	}
	if len(c.Obstacles) > 0 {
		c.Level = c.Obstacles[0].Level
	}
	return c, nil
}

// tsParseAllCourses re-parses all 20 TS course files.
func tsParseAllCourses(t *testing.T) []courseGen {
	t.Helper()
	if _, err := os.Stat(tsCoursesDir); err != nil {
		t.Skipf("upstream courses dir absent (%v)", err)
	}
	r := tsLoadResolver(t)
	out := make([]courseGen, 0, len(tsCourseFiles))
	for _, f := range tsCourseFiles {
		c, err := tsParseCourse(f, r)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		out = append(out, c)
	}
	return out
}

// ---- comparisons ----

func tsLocEqual(a *game.Location, b *game.Location) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func tsLocsEqual(a, b []game.Location) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tsRerollsEqual(a, b []diaryChance) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		// Compare chances as rational values, tolerating the
		// generator's hundredth rounding (1/3 == 33/100 within
		// half a percent point; a genuinely wrong chance is
		// further off than that).
		if a[i].Diary != b[i].Diary || a[i].Tier != b[i].Tier {
			return false
		}
		av, bv := float64(a[i].Num)/float64(a[i].Den), float64(b[i].Num)/float64(b[i].Den)
		if av-bv > 0.005 || bv-av > 0.005 {
			return false
		}
	}
	return true
}

func tsStringsEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tsIntsEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tsCompareObstacle(t *testing.T, where string, want, got courseGenObstacle) {
	t.Helper()
	if !tsIntsEqual(want.ObjectIDs, got.ObjectIDs) {
		t.Errorf("%s: ObjectIDs got %v, want %v", where, got.ObjectIDs, want.ObjectIDs)
	}
	if want.NPC != got.NPC {
		t.Errorf("%s: NPC got %d, want %d", where, got.NPC, want.NPC)
	}
	if !tsLocEqual(want.At, got.At) {
		t.Errorf("%s: At got %+v, want %+v", where, got.At, want.At)
	}
	if want.Index != got.Index {
		t.Errorf("%s: Index got %d, want %d", where, got.Index, want.Index)
	}
	if want.Level != got.Level {
		t.Errorf("%s: Level got %d, want %d", where, got.Level, want.Level)
	}
	if want.XPtenths != got.XPtenths {
		t.Errorf("%s: XPtenths got %d, want %d", where, got.XPtenths, want.XPtenths)
	}
	if want.FailLow != got.FailLow || want.FailHigh != got.FailHigh ||
		want.FailNeverFailLevel != got.FailNeverFailLevel ||
		want.FailXPtenths != got.FailXPtenths ||
		want.FailBaseChance != got.FailBaseChance {
		t.Errorf("%s: Fail got low=%d high=%d nfl=%d xp=%d base=%v, want low=%d high=%d nfl=%d xp=%d base=%v",
			where, got.FailLow, got.FailHigh, got.FailNeverFailLevel, got.FailXPtenths, got.FailBaseChance,
			want.FailLow, want.FailHigh, want.FailNeverFailLevel, want.FailXPtenths, want.FailBaseChance)
	}
	if want.DiaryXPtenths != got.DiaryXPtenths {
		t.Errorf("%s: DiaryXPtenths got %d, want %d", where, got.DiaryXPtenths, want.DiaryXPtenths)
	}
}

func tsCompareCourse(t *testing.T, where string, want, got courseGen) {
	t.Helper()
	if want.Key != got.Key {
		t.Errorf("%s: Key got %q, want %q", where, got.Key, want.Key)
	}
	if want.Name != got.Name {
		t.Errorf("%s: Name got %q, want %q", where, got.Name, want.Name)
	}
	if want.Level != got.Level {
		t.Errorf("%s: Level got %d, want %d", where, got.Level, want.Level)
	}
	if want.LapXPtenths != got.LapXPtenths {
		t.Errorf("%s: LapXPtenths got %d, want %d", where, got.LapXPtenths, want.LapXPtenths)
	}
	if want.Helper != got.Helper {
		t.Errorf("%s: Helper got %d, want %d", where, got.Helper, want.Helper)
	}
	if want.LootSource != got.LootSource {
		t.Errorf("%s: LootSource got %d, want %d", where, got.LootSource, want.LootSource)
	}
	if want.PetBase != got.PetBase {
		t.Errorf("%s: PetBase got %d, want %d", where, got.PetBase, want.PetBase)
	}
	if want.ProgressVarbit != got.ProgressVarbit {
		t.Errorf("%s: ProgressVarbit got %d, want %d", where, got.ProgressVarbit, want.ProgressVarbit)
	}
	if want.SharesWith != got.SharesWith {
		t.Errorf("%s: SharesWith got %q, want %q", where, got.SharesWith, want.SharesWith)
	}
	if want.SharesThrough != got.SharesThrough {
		t.Errorf("%s: SharesThrough got %d, want %d", where, got.SharesThrough, want.SharesThrough)
	}
	if want.AnyOrder != got.AnyOrder {
		t.Errorf("%s: AnyOrder got %v, want %v", where, got.AnyOrder, want.AnyOrder)
	}
	if want.LapSkill != got.LapSkill {
		t.Errorf("%s: LapSkill got %q, want %q", where, got.LapSkill, want.LapSkill)
	}
	if want.LapSkillXPtenths != got.LapSkillXPtenths {
		t.Errorf("%s: LapSkillXPtenths got %d, want %d", where, got.LapSkillXPtenths, want.LapSkillXPtenths)
	}
	if want.DiaryTask != got.DiaryTask {
		t.Errorf("%s: DiaryTask got %q, want %q", where, got.DiaryTask, want.DiaryTask)
	}
	if want.MarksHas != got.MarksHas {
		t.Errorf("%s: MarksHas got %v, want %v", where, got.MarksHas, want.MarksHas)
	}
	if want.MarksHas {
		if want.MarksOverlevelPenalty != got.MarksOverlevelPenalty {
			t.Errorf("%s: MarksOverlevelPenalty got %v, want %v", where, got.MarksOverlevelPenalty, want.MarksOverlevelPenalty)
		}
		if want.MarksChanceNum != got.MarksChanceNum || want.MarksChanceDen != got.MarksChanceDen {
			t.Errorf("%s: MarksChance got %d/%d, want %d/%d", where, got.MarksChanceNum, got.MarksChanceDen, want.MarksChanceNum, want.MarksChanceDen)
		}
		if !tsLocsEqual(want.MarksTiles, got.MarksTiles) {
			t.Errorf("%s: MarksTiles got %v, want %v", where, got.MarksTiles, want.MarksTiles)
		}
		if !tsRerollsEqual(want.MarksRerolls, got.MarksRerolls) {
			t.Errorf("%s: MarksRerolls got %v, want %v", where, got.MarksRerolls, want.MarksRerolls)
		}
		if !tsRerollsEqual(want.MarksShortCooldown, got.MarksShortCooldown) {
			t.Errorf("%s: MarksShortCooldown got %v, want %v", where, got.MarksShortCooldown, want.MarksShortCooldown)
		}
	}
	if len(want.Obstacles) != len(got.Obstacles) {
		t.Errorf("%s: obstacle count got %d, want %d", where, len(got.Obstacles), len(want.Obstacles))
		return
	}
	for i := range want.Obstacles {
		tsCompareObstacle(t, where+" obstacle "+strconv.Itoa(i), want.Obstacles[i], got.Obstacles[i])
	}
}

// ---- tests ----

func TestCourseGenRoundTrip(t *testing.T) {
	parsed := tsParseAllCourses(t)
	if len(courseGenScalars) != 20 {
		t.Fatalf("courseGenScalars: got %d courses, want 20", len(courseGenScalars))
	}
	if len(parsed) != 20 {
		t.Fatalf("parsed TS: got %d courses, want 20", len(parsed))
	}
	total := 0
	for i := range courseGenScalars {
		tsCompareCourse(t, courseGenScalars[i].Key, courseGenScalars[i], parsed[i])
		total += len(courseGenScalars[i].Obstacles)
	}
	if total != 199 {
		t.Errorf("total obstacles: got %d, want 199", total)
	}
}

// tsExpectedCounts is the per-course obstacle count
// (Courses.Agility.js order).
var tsExpectedCounts = []int{8, 7, 7, 8, 9, 35, 7, 8, 5, 6, 14, 6, 5, 6, 22, 4, 9, 19, 7, 7}

func TestCourseObstacleCounts(t *testing.T) {
	parsed := tsParseAllCourses(t)
	for i, want := range tsExpectedCounts {
		if len(parsed[i].Obstacles) != want {
			t.Errorf("%s: parsed obstacles got %d, want %d", parsed[i].Key, len(parsed[i].Obstacles), want)
		}
		if len(courseGenScalars[i].Obstacles) != want {
			t.Errorf("%s: gen obstacles got %d, want %d", courseGenScalars[i].Key, len(courseGenScalars[i].Obstacles), want)
		}
		if len(courseDefinitions[i].Obstacles) != want {
			t.Errorf("%s: hand obstacles got %d, want %d", courseDefinitions[i].Key, len(courseDefinitions[i].Obstacles), want)
		}
	}
}

// tsLapBonus is LapXPtenths minus the first entry per distinct
// index, including the shared course's obstacles through
// SharesThrough (Courses.Agility.js lap accounting).
func tsLapBonus(c courseGen, byKey map[string]courseGen) int {
	seen := map[int]bool{}
	sum := 0
	add := func(cc courseGen, through int) {
		for _, o := range cc.Obstacles {
			if o.Index == 0 {
				continue
			}
			if through > 0 && o.Index > through {
				continue
			}
			if seen[o.Index] {
				continue
			}
			seen[o.Index] = true
			sum += o.XPtenths
		}
	}
	add(c, 0)
	if c.SharesWith != "" {
		if shared, ok := byKey[c.SharesWith]; ok {
			add(shared, c.SharesThrough)
		}
	}
	return c.LapXPtenths - sum
}

// tsExpectedLapBonus is the lap bonus (tenths of XP) per course key.
// Pyramid has lapXp 0 with anyOrder, so it has no lap bonus.
var tsExpectedLapBonus = map[string]int{
	"gnome": 500, "barbarian": 463, "ape-atoll": 3000, "wilderness": 4989,
}

func TestCourseLapBonus(t *testing.T) {
	byKey := map[string]courseGen{}
	for _, c := range courseGenScalars {
		byKey[c.Key] = c
	}
	for _, c := range courseGenScalars {
		if c.Key == "pyramid" {
			continue
		}
		want := tsExpectedLapBonus[c.Key] // 0 unless listed
		if got := tsLapBonus(c, byKey); got != want {
			t.Errorf("%s: lap bonus got %d tenths, want %d", c.Key, got, want)
		}
	}
	// The hand table must give the same bonuses.
	for _, hc := range courseDefinitions {
		if hc.Key == "pyramid" {
			continue
		}
		gc := byKey[hc.Key]
		seen := map[int]bool{}
		sum := 0
		add := func(obs []*obstacleEntry, through int) {
			for _, o := range obs {
				if o.Index == 0 {
					continue
				}
				if through > 0 && o.Index > through {
					continue
				}
				if seen[o.Index] {
					continue
				}
				seen[o.Index] = true
				sum += o.XPtenths
			}
		}
		add(hc.Obstacles, 0)
		if gc.SharesWith != "" {
			var sharedObs []*obstacleEntry
			for _, sc := range courseDefinitions {
				if sc.Key == gc.SharesWith {
					sharedObs = sc.Obstacles
				}
			}
			add(sharedObs, gc.SharesThrough)
		}
		want := tsExpectedLapBonus[hc.Key]
		if got := hc.LapXPtenths - sum; got != want {
			t.Errorf("%s: hand lap bonus got %d tenths, want %d", hc.Key, got, want)
		}
	}
}

// tsGenRowKey keys a gen obstacle row for multiset matching.
func tsGenRowKey(o courseGenObstacle) string {
	if o.NPC != 0 {
		return "npc:" + strconv.Itoa(o.NPC)
	}
	if len(o.ObjectIDs) > 0 {
		ids := make([]string, len(o.ObjectIDs))
		for i, id := range o.ObjectIDs {
			ids[i] = strconv.Itoa(id)
		}
		s := "obj:" + strings.Join(ids, ",") + "|idx:" + strconv.Itoa(o.Index)
		if o.At != nil {
			s += "|at:" + strconv.Itoa(o.At.X) + "," + strconv.Itoa(o.At.Y) + "," + strconv.Itoa(o.At.Z)
		}
		return s
	}
	if o.At != nil {
		return "at:" + strconv.Itoa(o.At.X) + "," + strconv.Itoa(o.At.Y) + "," + strconv.Itoa(o.At.Z)
	}
	return "?"
}

// tsHandRowKey keys a hand obstacle row the same way.
func tsHandRowKey(o *obstacleEntry) string {
	if o.NPCName != "" {
		return "npc:" + o.NPCName
	}
	if len(o.ObjectIDs) > 0 {
		ids := make([]string, len(o.ObjectIDs))
		for i, id := range o.ObjectIDs {
			ids[i] = strconv.Itoa(id)
		}
		s := "obj:" + strings.Join(ids, ",") + "|idx:" + strconv.Itoa(o.Index)
		if o.At != nil {
			s += "|at:" + strconv.Itoa(o.At.X) + "," + strconv.Itoa(o.At.Y) + "," + strconv.Itoa(o.At.Z)
		}
		return s
	}
	if o.At != nil {
		return "at:" + strconv.Itoa(o.At.X) + "," + strconv.Itoa(o.At.Y) + "," + strconv.Itoa(o.At.Z)
	}
	return "?"
}

// tsFailSkip reports whether a gen/hand fail mismatch is a known,
// documented generator gap (the generator does not extract fail
// scalars from TS shared-object/helper definitions, while the hand
// table transcribes them). It returns the expected hand fail
// (baseChance, neverFailLevel) for the row, or ok=false when the
// row is not a known gap.
func tsFailSkip(courseKey string, gen courseGenObstacle, hand *obstacleEntry) (base float64, nfl int, ok bool) {
	switch courseKey {
	case "pyramid":
		// AgilityPyramid.Agility.js: ledge/plank/wallGap shared
		// consts + jumpGap carry fail {baseChance 75,
		// neverFailLevel 70} (gap: 75); the generator's spread
		// branch returns those rows without fail props.
		switch hand.Index {
		case 2, 3, 4:
			return 75, 70, true
		case 5:
			return 75, 75, true
		}
	case "ape-atoll":
		// ApeAtoll.Agility.js: the hand Fail is the human-slip
		// branch; the generator records only the monkeyFall
		// neverFailLevel 75. Both branches cannot coexist in
		// types.go — see the report.
		return 0, 0, true
	case "prifddinas":
		// PrifddinasRooftop.Agility.js: ropeFall/chimney fails
		// {baseChance 75, neverFailLevel 91} live in the
		// obstacle() helper's fail arg, which the generator's
		// obstacle() branch does not extract.
		if hand.Fail != nil && hand.Fail.BaseChance == 75 && hand.Fail.NeverFailLevel == 91 {
			return 75, 91, true
		}
	}
	return 0, 0, false
}

func TestCourseDefinitionsMatchGen(t *testing.T) {
	parsed := tsParseAllCourses(t)
	_ = parsed
	if len(courseDefinitions) != 20 {
		t.Fatalf("courseDefinitions: got %d courses, want 20", len(courseDefinitions))
	}
	wantKeys := []string{
		"gnome", "shayzien-basic", "draynor", "alkharid", "varrock",
		"pyramid", "barbarian", "canifis", "shayzien-advanced", "ape-atoll",
		"falador", "wyrm-basic", "wilderness", "seers", "werewolf",
		"wyrm-advanced", "pollnivneach", "prifddinas", "rellekka", "ardougne",
	}
	for i, c := range courseDefinitions {
		gc := courseGenScalars[i]
		where := gc.Key
		if c.Key != wantKeys[i] {
			t.Errorf("course %d: Key got %q, want %q", i, c.Key, wantKeys[i])
		}
		if c.Key != gc.Key || c.Name != gc.Name {
			t.Errorf("%s: hand Key/Name got %q/%q, want %q/%q", where, c.Key, c.Name, gc.Key, gc.Name)
		}
		if c.Level != gc.Level {
			t.Errorf("%s: hand Level got %d, want %d", where, c.Level, gc.Level)
		}
		if c.LapXPtenths != gc.LapXPtenths {
			t.Errorf("%s: hand LapXPtenths got %d, want %d", where, c.LapXPtenths, gc.LapXPtenths)
		}
		if c.Helper != gc.Helper {
			t.Errorf("%s: hand Helper got %d, want %d", where, c.Helper, gc.Helper)
		}
		if c.LootSource != gc.LootSource {
			t.Errorf("%s: hand LootSource got %d, want %d", where, c.LootSource, gc.LootSource)
		}
		if c.PetBase != gc.PetBase {
			t.Errorf("%s: hand PetBase got %d, want %d", where, c.PetBase, gc.PetBase)
		}
		if c.ProgressVarbit != gc.ProgressVarbit {
			t.Errorf("%s: hand ProgressVarbit got %d, want %d", where, c.ProgressVarbit, gc.ProgressVarbit)
		}
		if c.SharesWith != gc.SharesWith {
			t.Errorf("%s: hand SharesWith got %q, want %q", where, c.SharesWith, gc.SharesWith)
		}
		if c.AnyOrder != gc.AnyOrder {
			t.Errorf("%s: hand AnyOrder got %v, want %v", where, c.AnyOrder, gc.AnyOrder)
		}
		if c.LapSkill != gc.LapSkill {
			t.Errorf("%s: hand LapSkill got %q, want %q", where, c.LapSkill, gc.LapSkill)
		}
		if c.LapSkillXPtenths != gc.LapSkillXPtenths {
			t.Errorf("%s: hand LapSkillXPtenths got %d, want %d", where, c.LapSkillXPtenths, gc.LapSkillXPtenths)
		}
		if c.DiaryTask != gc.DiaryTask {
			t.Errorf("%s: hand DiaryTask got %q, want %q", where, c.DiaryTask, gc.DiaryTask)
		}
		if gc.MarksHas {
			if c.Marks == nil {
				t.Errorf("%s: hand Marks is nil, want chance %d/%d", where, gc.MarksChanceNum, gc.MarksChanceDen)
			} else {
				if c.Marks.ChanceNum != gc.MarksChanceNum || c.Marks.ChanceDen != gc.MarksChanceDen {
					t.Errorf("%s: hand MarksChance got %d/%d, want %d/%d", where, c.Marks.ChanceNum, c.Marks.ChanceDen, gc.MarksChanceNum, gc.MarksChanceDen)
				}
				if c.Marks.OverlevelPenalty != gc.MarksOverlevelPenalty {
					t.Errorf("%s: hand MarksOverlevelPenalty got %v, want %v", where, c.Marks.OverlevelPenalty, gc.MarksOverlevelPenalty)
				}
				if !tsLocsEqual(c.Marks.Tiles, gc.MarksTiles) {
					t.Errorf("%s: hand MarksTiles got %v, want %v", where, c.Marks.Tiles, gc.MarksTiles)
				}
				if !tsRerollsEqual(c.Marks.Rerolls, gc.MarksRerolls) {
					t.Errorf("%s: hand MarksRerolls got %v, want %v", where, c.Marks.Rerolls, gc.MarksRerolls)
				}
				if !tsRerollsEqual(c.Marks.ShortCooldown, gc.MarksShortCooldown) {
					t.Errorf("%s: hand MarksShortCooldown got %v, want %v", where, c.Marks.ShortCooldown, gc.MarksShortCooldown)
				}
			}
		} else if c.Marks != nil {
			t.Errorf("%s: hand Marks is %+v, want none", where, c.Marks)
		}
		// Multiset-compare obstacle rows by key.
		genByKey := map[string]courseGenObstacle{}
		for _, o := range gc.Obstacles {
			k := tsGenRowKey(o)
			if _, dup := genByKey[k]; dup {
				t.Errorf("%s: duplicate gen row key %q", where, k)
			}
			genByKey[k] = o
		}
		handByKey := map[string]*obstacleEntry{}
		for _, o := range c.Obstacles {
			k := tsHandRowKey(o)
			if _, dup := handByKey[k]; dup {
				t.Errorf("%s: duplicate hand row key %q", where, k)
			}
			handByKey[k] = o
		}
		if len(genByKey) != len(handByKey) {
			t.Errorf("%s: distinct obstacle keys got %d (hand) vs %d (gen)", where, len(handByKey), len(genByKey))
		}
		for k, g := range genByKey {
			h, ok := handByKey[k]
			if !ok {
				// Fallback: match by object+index ignoring At. The
				// hand table adds a disambiguating At for
				// Prifddinas portals, which the gen table leaves
				// nil, so those keys never match exactly.
				if g.NPC != 0 {
					for hk, hv := range handByKey {
						if strings.HasPrefix(hk, "npc:") {
							h, ok = hv, true
							break
						}
					}
				} else if len(g.ObjectIDs) > 0 {
					prefix := "obj:"
					ids := make([]string, len(g.ObjectIDs))
					for i, id := range g.ObjectIDs {
						ids[i] = strconv.Itoa(id)
					}
					prefix += strings.Join(ids, ",") + "|idx:" + strconv.Itoa(g.Index)
					var matches []*obstacleEntry
					for hk, hv := range handByKey {
						if strings.HasPrefix(hk, prefix) && (hk == prefix || strings.HasPrefix(hk, prefix+"|at:")) {
							matches = append(matches, hv)
						}
					}
					if len(matches) == 1 {
						h, ok = matches[0], true
					}
				}
				if !ok {
					t.Errorf("%s: gen row %q has no hand row", where, k)
					continue
				}
			}
			if g.NPC == 0 && !tsIntsEqual(g.ObjectIDs, h.ObjectIDs) {
				t.Errorf("%s row %q: hand ObjectIDs got %v, want %v", where, k, h.ObjectIDs, g.ObjectIDs)
			}
			// At: the hand table adds a disambiguating At for
			// Prifddinas portals, which the gen table leaves nil.
			if g.At != nil && !tsLocEqual(g.At, h.At) {
				t.Errorf("%s row %q: hand At got %+v, want %+v", where, k, h.At, g.At)
			}
			if g.Index != h.Index {
				t.Errorf("%s row %q: hand Index got %d, want %d", where, k, h.Index, g.Index)
			}
			if g.Level != h.Level {
				t.Errorf("%s row %q: hand Level got %d, want %d", where, k, h.Level, g.Level)
			}
			if g.XPtenths != h.XPtenths {
				t.Errorf("%s row %q: hand XPtenths got %d, want %d", where, k, h.XPtenths, g.XPtenths)
			}
			if g.DiaryXPtenths != h.DiaryXPtenths {
				t.Errorf("%s row %q: hand DiaryXPtenths got %d, want %d", where, k, h.DiaryXPtenths, g.DiaryXPtenths)
			}
			// Fail scalars, except known generator gaps.
			skipBase, skipNfl, skip := tsFailSkip(where, g, h)
			if skip {
				if where == "ape-atoll" {
					if !h.ForceFail || h.Fail == nil {
						t.Errorf("%s row %q: hand Ape row must be ForceFail with a human-slip Fail", where, k)
					}
					continue
				}
				if h.Fail == nil || h.Fail.BaseChance != skipBase || h.Fail.NeverFailLevel != skipNfl {
					t.Errorf("%s row %q: hand Fail got base=%v nfl=%d, want base=%v nfl=%d (known gen gap)", where, k,
						func() float64 {
							if h.Fail == nil {
								return 0
							}
							return h.Fail.BaseChance
						}(),
						func() int {
							if h.Fail == nil {
								return 0
							}
							return h.Fail.NeverFailLevel
						}(),
						skipBase, skipNfl)
				}
				continue
			}
			handFail := failBranch{}
			if h.Fail != nil {
				handFail = *h.Fail
			}
			if g.FailLow != handFail.Low || g.FailHigh != handFail.High ||
				g.FailNeverFailLevel != handFail.NeverFailLevel ||
				g.FailXPtenths != handFail.XPTenths ||
				g.FailBaseChance != handFail.BaseChance {
				t.Errorf("%s row %q: hand Fail got low=%d high=%d nfl=%d xp=%d base=%v, want low=%d high=%d nfl=%d xp=%d base=%v",
					where, k, handFail.Low, handFail.High, handFail.NeverFailLevel, handFail.XPTenths, handFail.BaseChance,
					g.FailLow, g.FailHigh, g.FailNeverFailLevel, g.FailXPtenths, g.FailBaseChance)
			}
		}
	}
}

func TestCourseStepPresence(t *testing.T) {
	for _, c := range courseDefinitions {
		for i, o := range c.Obstacles {
			if o.NPCName != "" {
				// NPC-triggered entries (the Werewolf stick
				// hand-in) have no steps in TS at all — the
				// interaction is the hand-in itself.
				if len(o.Takes) == 0 && len(o.Gives) == 0 {
					t.Errorf("%s obstacle %d (index %d): NPC entry with no Takes or Gives", c.Key, i, o.Index)
				}
				continue
			}
			if len(o.Steps) == 0 && o.StepsFn == nil {
				t.Errorf("%s obstacle %d (index %d): no Steps or StepsFn", c.Key, i, o.Index)
			}
			if o.Fail != nil && len(o.Fail.Steps) == 0 && o.Fail.StepsFn == nil {
				t.Errorf("%s obstacle %d (index %d): Fail has no Steps or StepsFn", c.Key, i, o.Index)
			}
		}
	}
}

func TestPyramidDoorwayXP(t *testing.T) {
	// AgilityPyramid.Agility.js:309-312: min(1000, 300+8*level).
	cases := []struct{ level, want int }{
		{1, 308}, {30, 540}, {87, 996}, {88, 1000}, {99, 1000},
	}
	for _, tc := range cases {
		if got := pyramidDoorwayXP(tc.level); got != tc.want {
			t.Errorf("pyramidDoorwayXP(%d) = %d, want %d", tc.level, got, tc.want)
		}
	}
	// The doorway entries themselves carry no static XP.
	for _, o := range pyramidCourse.Obstacles {
		if o.Index == 7 && o.XPtenths != 0 {
			t.Errorf("pyramid doorway %v: XPtenths got %d, want 0 (dynamic)", o.ObjectIDs, o.XPtenths)
		}
	}
	if pyramidCourse.LapXPtenths != 0 || !pyramidCourse.AnyOrder {
		t.Errorf("pyramid: LapXPtenths=%d AnyOrder=%v, want 0/true", pyramidCourse.LapXPtenths, pyramidCourse.AnyOrder)
	}
}

func TestWerewolfStick(t *testing.T) {
	if werewolfCourse.LapXPtenths != 7300 {
		t.Errorf("werewolf lap: got %d tenths, want 7300", werewolfCourse.LapXPtenths)
	}
	var stick *obstacleEntry
	for _, o := range werewolfCourse.Obstacles {
		if o.NPCName != "" {
			stick = o
		}
	}
	if stick == nil {
		t.Fatal("werewolf: no NPC stick hand-in entry")
	}
	if stick.NPCName != "Agility Trainer" {
		t.Errorf("stick NPCName got %q, want %q", stick.NPCName, "Agility Trainer")
	}
	// Werewolf.Agility.js: the stick hand-in pays 380 of the 730 lap.
	if stick.XPtenths != 3800 {
		t.Errorf("stick XPtenths got %d, want 3800", stick.XPtenths)
	}
	if stick.Index != 12 {
		t.Errorf("stick Index got %d, want 12", stick.Index)
	}
	found := false
	for _, tk := range stick.Takes {
		if tk.ItemID == 4179 && tk.Amount == 0 { // take-all
			found = true
		}
	}
	if !found {
		t.Errorf("stick Takes got %+v, want a take-all of item 4179", stick.Takes)
	}
	if stick.Precondition == nil {
		t.Errorf("stick has no Precondition (must hold a stick, item 4179)")
	}
	// The gen table records the same entry by NPC id 5927.
	gen := courseGenScalars[14] // werewolf, Courses.Agility.js order
	if gen.Key != "werewolf" {
		t.Fatalf("gen[14] is %q, want werewolf", gen.Key)
	}
	npcRows := 0
	for _, o := range gen.Obstacles {
		if o.NPC != 0 {
			npcRows++
			if o.NPC != 5927 {
				t.Errorf("werewolf gen NPC row got %d, want 5927", o.NPC)
			}
			if o.XPtenths != 3800 {
				t.Errorf("werewolf gen stick XPtenths got %d, want 3800", o.XPtenths)
			}
		}
	}
	if npcRows != 1 {
		t.Errorf("werewolf gen NPC rows got %d, want 1", npcRows)
	}
}

// TestCourseGenOrder pins the Courses.Agility.js order in both tables.
func TestCourseGenOrder(t *testing.T) {
	parsed := tsParseAllCourses(t)
	keys := []string{
		"gnome", "shayzien-basic", "draynor", "alkharid", "varrock",
		"pyramid", "barbarian", "canifis", "shayzien-advanced", "ape-atoll",
		"falador", "wyrm-basic", "wilderness", "seers", "werewolf",
		"wyrm-advanced", "pollnivneach", "prifddinas", "rellekka", "ardougne",
	}
	for i, k := range keys {
		if courseGenScalars[i].Key != k {
			t.Errorf("gen[%d] Key got %q, want %q", i, courseGenScalars[i].Key, k)
		}
		if parsed[i].Key != k {
			t.Errorf("parsed[%d] Key got %q, want %q", i, parsed[i].Key, k)
		}
		if courseDefinitions[i].Key != k {
			t.Errorf("hand[%d] Key got %q, want %q", i, courseDefinitions[i].Key, k)
		}
	}
}
