package agility

import (
	"encoding/json"
	"os"
	"testing"

	"osrs-go-server/internal/game"
)

// shortcuts_test.go — the round-trip test for the transcribed
// shortcut table (PHASE58_PLAN.md §4.2, the Phase 33/54
// precedent): every field of all 322 entries re-parsed against
// agility-shortcuts.json, scalars from shortcutDefinitions and
// templates from shortcutTemplates.

const shortcutsJSONPath = "/home/hatch/tsps-bfd81e3/server/plugins/skills/data/agility-shortcuts.json"

func loadShortcutsJSON(t *testing.T) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(shortcutsJSONPath)
	if err != nil {
		t.Fatalf("read %s: %v", shortcutsJSONPath, err)
	}
	var data struct {
		Shortcuts []map[string]any `json:"shortcuts"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse %s: %v", shortcutsJSONPath, err)
	}
	return data.Shortcuts
}

func jsonNum(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func jsonTile(v any) game.Location {
	list, ok := v.([]any)
	if !ok {
		return game.Location{}
	}
	loc := game.Location{X: jsonNum(list[0]), Y: jsonNum(list[1]), Z: -1}
	if len(list) > 2 {
		loc.Z = jsonNum(list[2])
	}
	return loc
}

func jsonIDs(v any) []int {
	switch ids := v.(type) {
	case float64:
		return []int{int(ids)}
	case []any:
		out := []int{}
		for _, id := range ids {
			out = append(out, jsonNum(id))
		}
		return out
	}
	return nil
}

func canon(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %v: %v", v, err)
	}
	return string(b)
}

func animIDFor(t *testing.T, name string) int {
	t.Helper()
	if id, ok := Anim[name]; ok {
		return id
	}
	if id, ok := ShortcutAnim[name]; ok {
		return id
	}
	t.Fatalf("unknown animation %q in test", name)
	return 0
}

func msgText(v any) string {
	switch m := v.(type) {
	case string:
		return m
	case map[string]any:
		if s, ok := m["spam"].(string); ok {
			return s
		}
		if s, ok := m["mesbox"].(string); ok {
			return s
		}
		if box, ok := m["itembox"].(map[string]any); ok {
			if s, ok := box["text"].(string); ok {
				return s
			}
		}
	}
	return ""
}

func capSkill(name string) string {
	switch name {
	case "agility":
		return "Agility"
	case "strength":
		return "Strength"
	case "ranged":
		return "Ranged"
	case "firemaking":
		return "Firemaking"
	case "defence":
		return "Defence"
	}
	return name
}

func isLitTile(v any) bool {
	list, ok := v.([]any)
	if !ok || (len(list) != 2 && len(list) != 3) {
		return false
	}
	for _, n := range list {
		if _, ok := n.(float64); !ok {
			return false
		}
	}
	return true
}

func TestShortcutTableRoundTrip(t *testing.T) {
	entries := loadShortcutsJSON(t)
	if len(entries) != 322 {
		t.Fatalf("JSON entries = %d, want 322", len(entries))
	}
	if len(shortcutDefinitions) != 322 {
		t.Fatalf("shortcutDefinitions = %d, want 322", len(shortcutDefinitions))
	}
	if len(shortcutTemplates) != 322 {
		t.Fatalf("shortcutTemplates = %d, want 322", len(shortcutTemplates))
	}

	kinds := map[string]int{}
	for i, e := range entries {
		name, _ := e["name"].(string)
		got := shortcutDefinitions[i]
		raw := shortcutTemplates[i]
		where := name
		if got.Name != name {
			t.Errorf("[%d] Name = %q, want %q", i, got.Name, name)
		}
		if canon(t, got.ObjectIDs) != canon(t, jsonIDs(e["object"])) {
			t.Errorf("%s: ObjectIDs = %v, want %v", where, got.ObjectIDs, jsonIDs(e["object"]))
		}
		// at: one row per JSON entry; At is the first tile and
		// AtTiles is the full list (TS flatMaps multi-at lists
		// to 413 rows; see the generator header).
		switch at := e["at"].(type) {
		case nil:
			if got.At != nil {
				t.Errorf("%s: At = %v, want nil", where, *got.At)
			}
			if len(got.AtTiles) != 0 {
				t.Errorf("%s: AtTiles = %v, want empty", where, got.AtTiles)
			}
		case []any:
			if len(at) > 0 {
				var wantTiles []game.Location
				if _, ok := at[0].([]any); ok {
					for _, tile := range at {
						wantTiles = append(wantTiles, jsonTile(tile.([]any)))
					}
				} else {
					wantTiles = []game.Location{jsonTile(at)}
				}
				if got.At == nil || *got.At != wantTiles[0] {
					t.Errorf("%s: At = %v, want %v (first of %d)", where, got.At, wantTiles[0], len(at))
				}
				if len(got.AtTiles) != len(wantTiles) {
					t.Errorf("%s: AtTiles len = %d, want %d", where, len(got.AtTiles), len(wantTiles))
				} else {
					for j, want := range wantTiles {
						if got.AtTiles[j] != want {
							t.Errorf("%s: AtTiles[%d] = %v, want %v", where, j, got.AtTiles[j], want)
						}
					}
				}
			}
		}
		if level, ok := e["level"]; ok {
			if got.Level != jsonNum(level) {
				t.Errorf("%s: Level = %d, want %v", where, got.Level, level)
			}
		} else if got.Level != 0 {
			t.Errorf("%s: Level = %d, want 0 (no level in JSON)", where, got.Level)
		}
		if xp, ok := e["xp"]; ok {
			if got.XPtenths != int(xp.(float64)*10+1e-9) {
				t.Errorf("%s: XPtenths = %d, want %v tenths", where, got.XPtenths, xp)
			}
		} else if got.XPtenths != 0 {
			t.Errorf("%s: XPtenths = %d, want 0 (no xp in JSON)", where, got.XPtenths)
		}
		if opt, ok := e["option"].(string); ok {
			if got.Option != opt {
				t.Errorf("%s: Option = %q, want %q", where, got.Option, opt)
			}
		}
		if render, ok := e["render"].(string); ok {
			if got.RenderID == nil || *got.RenderID != animIDFor(t, render) {
				t.Errorf("%s: RenderID = %v, want %d (%s)", where, got.RenderID, animIDFor(t, render), render)
			}
		} else if got.RenderID != nil {
			t.Errorf("%s: RenderID = %v, want nil", where, *got.RenderID)
		}
		// route: literal tile in the entry, template in the raw table.
		if route, ok := e["route"]; ok {
			if list, ok := route.([]any); ok && len(list) > 0 {
				allNum := true
				for _, n := range list {
					if _, ok := n.(float64); !ok {
						allNum = false
					}
				}
				if allNum {
					want := jsonTile(list)
					if len(got.Route) != 1 || got.Route[0] != want {
						t.Errorf("%s: Route = %v, want [%v]", where, got.Route, want)
					}
				} else {
					if got.Route != nil {
						t.Errorf("%s: Route = %v, want nil (template route)", where, got.Route)
					}
					if raw == nil || canon(t, raw.RouteTmpl) != canon(t, route) {
						t.Errorf("%s: RouteTmpl mismatch: %v vs %v", where, raw, route)
					}
				}
			} else {
				if raw == nil || canon(t, raw.RouteTmpl) != canon(t, route) {
					t.Errorf("%s: RouteTmpl mismatch", where)
				}
			}
		}
		if refuse, ok := e["refuse"]; ok {
			if got.Refuse != msgText(refuse) {
				t.Errorf("%s: Refuse = %q, want %q", where, got.Refuse, msgText(refuse))
			}
			if raw == nil || canon(t, raw.RefuseMsg) != canon(t, refuse) {
				t.Errorf("%s: RefuseMsg template mismatch", where)
			}
		}
		if keep, ok := e["keepAnimation"].(bool); ok && keep != got.KeepAnimation {
			t.Errorf("%s: KeepAnimation = %v, want %v", where, got.KeepAnimation, keep)
		}
		if _, ok := e["levelMessage"]; ok {
			if got.LevelMessage != msgText(e["levelMessage"]) {
				t.Errorf("%s: LevelMessage = %q, want %q", where, got.LevelMessage, msgText(e["levelMessage"]))
			}
			if raw == nil || canon(t, raw.LevelMsg) != canon(t, e["levelMessage"]) {
				t.Errorf("%s: LevelMsg template mismatch", where)
			}
		}
		if _, ok := e["start"]; ok {
			if raw == nil || canon(t, raw.StartMsg) != canon(t, e["start"]) {
				t.Errorf("%s: StartMsg template mismatch", where)
			}
		}
		if _, ok := e["end"]; ok {
			if raw == nil || canon(t, raw.EndMsg) != canon(t, e["end"]) {
				t.Errorf("%s: EndMsg template mismatch", where)
			}
		}
		if _, ok := e["note"]; ok {
			if got.Note != e["note"] {
				t.Errorf("%s: Note mismatch", where)
			}
		}
		if _, ok := e["unverified"]; ok {
			if !got.Unverified {
				t.Errorf("%s: Unverified = false, want true", where)
			}
		} else if got.Unverified {
			t.Errorf("%s: Unverified = true, want false", where)
		}
		// Kind counts.
		for _, k := range []string{"steps", "between", "stile", "script", "refuse"} {
			if _, ok := e[k]; ok {
				kinds[k]++
			}
		}
		// Steps template.
		if steps, ok := e["steps"]; ok {
			if raw == nil || canon(t, raw.Steps) != canon(t, steps) {
				t.Errorf("%s: Steps template mismatch", where)
			}
		} else if raw != nil && raw.Steps != nil {
			t.Errorf("%s: Steps template set with no JSON steps", where)
		}
		// Between.
		if between, ok := e["between"].(map[string]any); ok {
			if got.Between == nil {
				t.Errorf("%s: Between = nil", where)
			} else {
				ends, _ := between["ends"].([]any)
				if len(ends) == 2 && isLitTile(ends[0]) && isLitTile(ends[1]) {
					if got.Between.Ends[0] != jsonTile(ends[0]) || got.Between.Ends[1] != jsonTile(ends[1]) {
						t.Errorf("%s: Between.Ends = %v, want %v %v", where, got.Between.Ends, jsonTile(ends[0]), jsonTile(ends[1]))
					}
					if raw != nil && raw.EndsTmpl != nil {
						t.Errorf("%s: EndsTmpl set for literal ends", where)
					}
				} else {
					if raw == nil || canon(t, raw.EndsTmpl) != canon(t, between["ends"]) {
						t.Errorf("%s: EndsTmpl mismatch", where)
					}
				}
				if via, ok := between["via"]; ok {
					if raw == nil || canon(t, raw.ViaTmpl) != canon(t, via) {
						t.Errorf("%s: ViaTmpl mismatch", where)
					}
				}
				if _, isDir := between["cross"].(map[string]any); isDir != got.Between.HasDirectionalCross {
					t.Errorf("%s: HasDirectionalCross = %v", where, got.Between.HasDirectionalCross)
				}
				if raw == nil || canon(t, raw.Cross) != canon(t, between["cross"]) {
					t.Errorf("%s: Cross template mismatch", where)
				}
			}
		} else if got.Between != nil {
			t.Errorf("%s: Between set with no JSON between", where)
		}
		// Stile.
		if stile, ok := e["stile"].(map[string]any); ok {
			if got.Stile == nil {
				t.Errorf("%s: Stile = nil", where)
			} else {
				axis, _ := stile["axis"].(string)
				before := -1
				if v, ok := stile["before"]; ok {
					before = jsonNum(v)
				}
				after := 2
				if v, ok := stile["after"]; ok {
					after = jsonNum(v)
				}
				anim := "CLIMB_OVER"
				if v, ok := stile["anim"].(string); ok {
					anim = v
				}
				if got.Stile.Axis != axis || got.Stile.Before.X != before || got.Stile.After.X != after || got.Stile.AnimID != animIDFor(t, anim) {
					t.Errorf("%s: Stile = %+v, want axis %q before %d after %d anim %s", where, *got.Stile, axis, before, after, anim)
				}
			}
		}
		// Script.
		if script, ok := e["script"].(string); ok {
			if got.Script != script {
				t.Errorf("%s: Script = %q, want %q", where, got.Script, script)
			}
			if params, ok := e["params"]; ok && params != nil {
				if raw == nil || canon(t, raw.ScriptParams) != canon(t, params) {
					t.Errorf("%s: ScriptParams template mismatch", where)
				}
			}
		}
		// Fail.
		if fail, ok := e["fail"].(map[string]any); ok {
			checkFail(t, where, got.Fail, fail, raw)
		} else if got.Fail != nil {
			t.Errorf("%s: Fail set with no JSON fail", where)
		}
		// Requires.
		if reqs, ok := e["requires"].([]any); ok {
			checkRequires(t, where, got.Requires, reqs, raw)
		} else if len(got.Requires) != 0 {
			t.Errorf("%s: Requires set with no JSON requires", where)
		}
	}
	if kinds["between"] != 191 {
		t.Errorf("between kind count = %d, want 191", kinds["between"])
	}
	if kinds["steps"] != 80 {
		t.Errorf("steps kind count = %d, want 80 (79 steps-only + 1 steps+script)", kinds["steps"])
	}
	if kinds["script"] != 44 {
		t.Errorf("script kind count = %d, want 44", kinds["script"])
	}
	if kinds["stile"] != 4 {
		t.Errorf("stile kind count = %d, want 4", kinds["stile"])
	}
	if kinds["refuse"] != 4 {
		t.Errorf("refuse kind count = %d, want 4", kinds["refuse"])
	}
}

func checkFail(t *testing.T, where string, got *failBranch, fail map[string]any, raw *shortcutRaw) {
	t.Helper()
	if got == nil {
		t.Errorf("%s: Fail = nil", where)
		return
	}
	if v, ok := fail["low"]; ok && got.Low != jsonNum(v) {
		t.Errorf("%s: Fail.Low = %d, want %v", where, got.Low, v)
	}
	if v, ok := fail["high"]; ok && got.High != jsonNum(v) {
		t.Errorf("%s: Fail.High = %d, want %v", where, got.High, v)
	}
	if v, ok := fail["baseChance"]; ok && got.BaseChance != v.(float64) {
		t.Errorf("%s: Fail.BaseChance = %v, want %v", where, got.BaseChance, v)
	}
	if v, ok := fail["neverFailLevel"]; ok && got.NeverFailLevel != jsonNum(v) {
		t.Errorf("%s: Fail.NeverFailLevel = %d", where, got.NeverFailLevel)
	}
	if v, ok := fail["fromLevel"]; ok && got.FromLevel != jsonNum(v) {
		t.Errorf("%s: Fail.FromLevel = %d", where, got.FromLevel)
	}
	if v, ok := fail["xp"]; ok && got.XPTenths != int(v.(float64)*10) {
		t.Errorf("%s: Fail.XPTenths = %d, want %v tenths", where, got.XPTenths, v)
	}
	if cross, ok := fail["cross"].(bool); ok && cross != got.Cross {
		t.Errorf("%s: Fail.Cross = %v, want %v", where, got.Cross, cross)
	}
	if hit, ok := fail["hit"]; ok {
		switch h := hit.(type) {
		case float64:
			if got.HitKind != hitFlat || got.HitFlat != int(h) {
				t.Errorf("%s: Fail hit flat = %v, want %v", where, got.HitFlat, h)
			}
		case []any:
			if got.HitKind != hitRange || got.HitMin != jsonNum(h[0]) || got.HitMax != jsonNum(h[1]) {
				t.Errorf("%s: Fail hit range = %d-%d, want %v", where, got.HitMin, got.HitMax, h)
			}
		case map[string]any:
			if got.HitKind != hitPercent || got.HitPercent != jsonNum(h["percent"]) {
				t.Errorf("%s: Fail hit percent = %d, want %v", where, got.HitPercent, h["percent"])
			}
			if plus, ok := h["plus"]; ok && got.HitPlus != jsonNum(plus) {
				t.Errorf("%s: Fail hit plus = %d, want %v", where, got.HitPlus, plus)
			}
			if max, ok := h["max"]; ok && got.HitCap != jsonNum(max) {
				t.Errorf("%s: Fail hit cap = %d, want %v", where, got.HitCap, max)
			}
		}
	}
	if steps, ok := fail["steps"]; ok {
		if raw == nil || canon(t, raw.FailSteps) != canon(t, steps) {
			t.Errorf("%s: FailSteps template mismatch", where)
		}
	}
	if render, ok := fail["render"].(string); ok {
		if raw == nil || raw.FailRender != render {
			t.Errorf("%s: FailRender = %q, want %q", where, raw.FailRender, render)
		}
	}
	if end, ok := fail["end"].(string); ok {
		if raw == nil || raw.FailEnd != end {
			t.Errorf("%s: FailEnd = %q, want %q", where, raw.FailEnd, end)
		}
	}
	if hits, ok := fail["hits"]; ok {
		if raw == nil || raw.FailHits != jsonNum(hits) {
			t.Errorf("%s: FailHits = %d, want %v", where, raw.FailHits, hits)
		}
	}
}

func checkRequires(t *testing.T, where string, got []requireAlt, reqs []any, raw *shortcutRaw) {
	t.Helper()
	if len(got) != len(reqs) {
		t.Errorf("%s: Requires len = %d, want %d", where, len(got), len(reqs))
		return
	}
	for i, r := range reqs {
		alt, _ := r.(map[string]any)
		g := got[i]
		if method, ok := alt["method"].(string); ok && g.Method != method {
			t.Errorf("%s: Requires[%d].Method = %q, want %q", where, i, g.Method, method)
		}
		if skills, ok := alt["skills"].(map[string]any); ok {
			if len(g.Skills) != len(skills) {
				t.Errorf("%s: Requires[%d].Skills len = %d, want %d", where, i, len(g.Skills), len(skills))
			}
			for _, sk := range g.Skills {
				want := -1
				for k, v := range skills {
					if capSkill(k) == sk.Skill {
						want = jsonNum(v)
					}
				}
				if want < 0 || sk.Level != want {
					t.Errorf("%s: Requires[%d].Skills %s = %d, want %d", where, i, sk.Skill, sk.Level, want)
				}
			}
		}
		if eqList, ok := alt["equipped"].([]any); ok {
			if len(g.Equipped) != len(eqList) {
				t.Errorf("%s: Requires[%d].Equipped len = %d, want %d", where, i, len(g.Equipped), len(eqList))
			} else {
				for j, x := range eqList {
					m, _ := x.(map[string]any)
					c := g.Equipped[j]
					if slot, _ := m["slot"].(string); c.Slot != slot {
						t.Errorf("%s: Requires[%d].Equipped[%d].Slot = %q, want %q", where, i, j, c.Slot, slot)
					}
					if canon(t, c.ItemIDs) != canon(t, jsonIDs(m["ids"])) && !(len(c.ItemIDs) == 0 && len(jsonIDs(m["ids"])) == 0) {
						t.Errorf("%s: Requires[%d].Equipped[%d].ItemIDs = %v, want %v", where, i, j, c.ItemIDs, jsonIDs(m["ids"]))
					}
					if name, _ := m["name"].(string); c.NameContains != name {
						t.Errorf("%s: Requires[%d].Equipped[%d].NameContains = %q, want %q", where, i, j, c.NameContains, name)
					}
					if msg, _ := m["message"].(string); c.Message != msg {
						t.Errorf("%s: Requires[%d].Equipped[%d].Message = %q, want %q", where, i, j, c.Message, msg)
					}
				}
			}
		} else if len(g.Equipped) != 0 {
			t.Errorf("%s: Requires[%d].Equipped = %v, want none", where, i, g.Equipped)
		}
		if quest, ok := alt["quest"]; ok {
			var wantQuests []map[string]any
			switch q := quest.(type) {
			case map[string]any:
				wantQuests = []map[string]any{q}
			case []any:
				for _, entry := range q {
					if m, ok := entry.(map[string]any); ok {
						wantQuests = append(wantQuests, m)
					}
				}
			}
			if len(g.Quests) != len(wantQuests) {
				t.Errorf("%s: Requires[%d].Quests len = %d, want %d", where, i, len(g.Quests), len(wantQuests))
			} else {
				for j, want := range wantQuests {
					if g.Quests[j].Key != want["key"] {
						t.Errorf("%s: Requires[%d].Quests[%d].Key = %q, want %q", where, i, j, g.Quests[j].Key, want["key"])
					}
					started := false
					if s, _ := want["stage"].(string); s == "started" {
						started = true
					}
					if g.Quests[j].Started != started {
						t.Errorf("%s: Requires[%d].Quests[%d].Started = %v, want %v", where, i, j, g.Quests[j].Started, started)
					}
					if msg, _ := want["message"].(string); g.Quests[j].Message != msg {
						t.Errorf("%s: Requires[%d].Quests[%d].Message = %q, want %q", where, i, j, g.Quests[j].Message, msg)
					}
				}
			}
		} else if len(g.Quests) != 0 {
			t.Errorf("%s: Requires[%d].Quests = %v, want none", where, i, g.Quests)
		}
		if diary, ok := alt["diary"].(map[string]any); ok {
			if g.Diary == nil {
				t.Errorf("%s: Requires[%d].Diary = nil, want %+v", where, i, diary)
			} else {
				if g.Diary.Key != diary["key"] || g.Diary.Tier != diary["tier"] {
					t.Errorf("%s: Requires[%d].Diary = %v:%v, want %v:%v", where, i, g.Diary.Key, g.Diary.Tier, diary["key"], diary["tier"])
				}
				enforce, _ := diary["enforce"].(bool)
				if g.Diary.Enforce != enforce {
					t.Errorf("%s: Requires[%d].Diary.Enforce = %v, want %v", where, i, g.Diary.Enforce, enforce)
				}
				if msg, _ := diary["message"].(string); g.Diary.Message != msg {
					t.Errorf("%s: Requires[%d].Diary.Message = %q, want %q", where, i, g.Diary.Message, msg)
				}
			}
		} else if g.Diary != nil {
			t.Errorf("%s: Requires[%d].Diary = %+v, want nil", where, i, g.Diary)
		}
		if slayer, ok := alt["slayerTask"].(bool); ok && g.SlayerTask != slayer {
			t.Errorf("%s: Requires[%d].SlayerTask = %v, want %v", where, i, g.SlayerTask, slayer)
		}
		if msg, ok := alt["slayerTaskMessage"].(string); ok && g.SlayerTaskMessage != msg {
			t.Errorf("%s: Requires[%d].SlayerTaskMessage = %q, want %q", where, i, g.SlayerTaskMessage, msg)
		}
		if cross, ok := alt["cross"].(bool); ok && g.Cross != cross {
			t.Errorf("%s: Requires[%d].Cross = %v, want %v", where, i, g.Cross, cross)
		}
		if steps, ok := alt["steps"]; ok {
			if raw == nil || i >= len(raw.RequireSteps) || canon(t, raw.RequireSteps[i]) != canon(t, steps) {
				t.Errorf("%s: Requires[%d] steps template mismatch", where, i)
			}
		}
		// `cross` in a requires alternative is a step list (the
		// alternative's own crossing of the same two ends),
		// never a bool; it lives in the raw template table.
		if c, ok := alt["cross"].([]any); ok {
			if raw == nil || i >= len(raw.RequireCross) || canon(t, raw.RequireCross[i]) != canon(t, c) {
				t.Errorf("%s: Requires[%d] cross template mismatch", where, i)
			}
		} else if _, ok := alt["cross"]; ok {
			t.Errorf("%s: Requires[%d] cross is not a list: %T", where, i, alt["cross"])
		}
		if params, ok := alt["params"]; ok {
			if raw == nil || i >= len(raw.RequireParams) || canon(t, raw.RequireParams[i]) != canon(t, params) {
				t.Errorf("%s: Requires[%d] params template mismatch", where, i)
			}
		}
	}
}
