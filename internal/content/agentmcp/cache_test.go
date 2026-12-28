package agentmcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"osrs-go-server/internal/cache"
)

func TestKindOf(t *testing.T) {
	entry, err := kindOf("loc")
	if err != nil || entry.label != "Loc (object)" || !entry.decoded {
		t.Fatalf("kindOf(loc) = %+v, %v", entry, err)
	}
	_, err = kindOf("bogus")
	want := `Unknown cache kind "bogus"; known: loc, npc, item, varbit, varp, seq, spotanim, struct, enum, dbro, dbtable, idk, inv, bas, model, sprite, sound, param`
	if err == nil || err.Error() != want {
		t.Fatalf("kindOf(bogus) error = %v, want %q", err, want)
	}
}

func TestFieldTableCounts(t *testing.T) {
	want := map[string]int{
		"loc": 47, "npc": 57, "item": 31, "spotanim": 13, "seq": 13,
		"varbit": 3, "struct": 1, "enum": 1, "dbro": 2, "dbtable": 2,
	}
	for kind, count := range want {
		if got := len(fieldsOf(kind)); got != count {
			t.Fatalf("fieldsOf(%s) = %d fields, want %d", kind, got, count)
		}
	}
}

// Every table field must have a reader: a zero definition
// answers present for all but the pointer/map fields that are
// genuinely undefined until set.
func TestReadFieldCoverage(t *testing.T) {
	defsByKind := map[string]any{
		"loc":      &cache.LocType{},
		"npc":      &cache.NpcType{},
		"item":     &cache.ObjType{},
		"spotanim": &cache.SpotAnimType{},
		"seq":      &cache.SeqType{},
		"struct":   &structDef{params: cache.ParamsMap{}},
		"enum":     &enumDef{values: cache.ParamsMap{}},
		"dbro":     cache.NewDbRowType(1),
		"dbtable":  &dbTableDef{columns: []string{}},
	}
	absent := map[string]bool{"desc": true, "examine": true, "params": true}
	for kind, def := range defsByKind {
		for _, field := range fieldsOf(kind) {
			_, present := readField(kind, def, field.name)
			// A struct's params map always exists (empty), so
			// only loc/npc params are absent until set.
			if absent[field.name] && kind != "struct" {
				if present {
					t.Fatalf("readField(%s,%s) present on zero def, want absent", kind, field.name)
				}
				continue
			}
			if !present {
				t.Fatalf("readField(%s,%s) absent, want a reader", kind, field.name)
			}
		}
	}
	// An undefined varbit (no opcode 1) reads as absent.
	for _, field := range fieldsOf("varbit") {
		if _, present := readField("varbit", &cache.VarBitType{}, field.name); present {
			t.Fatalf("readField(varbit,%s) present on undefined varbit", field.name)
		}
	}
}

func TestReadFieldSeqAliases(t *testing.T) {
	def := &cache.SeqType{FrameLengths: []int{3, 4}, Masks: []int{9}}
	if v, ok := readField("seq", def, "frameDelays"); !ok || len(v.([]int)) != 2 {
		t.Fatalf("frameDelays = %v,%v", v, ok)
	}
	if v, ok := readField("seq", def, "interleaveLeave"); !ok || len(v.([]int)) != 1 {
		t.Fatalf("interleaveLeave = %v,%v", v, ok)
	}
}

func TestIsUnsetValue(t *testing.T) {
	unset := []any{-1, "", []int{}, [][]int{}, []string{}, cache.ParamsMap{}}
	for _, v := range unset {
		if !isUnsetValue(v) {
			t.Fatalf("isUnsetValue(%#v) = false", v)
		}
	}
	set := []any{0, false, "x", []int{0}, cache.ParamsMap{1: 2}}
	for _, v := range set {
		if isUnsetValue(v) {
			t.Fatalf("isUnsetValue(%#v) = true", v)
		}
	}
}

func TestLinkTargets(t *testing.T) {
	got := linkTargets(cache.ParamsMap{9: "a", 3: 1, 7: 2})
	if len(got) != 3 || got[0] != 3 || got[1] != 7 || got[2] != 9 {
		t.Fatalf("param targets = %v, want sorted keys", got)
	}
	got = linkTargets([][]int{{5, -1}, {2}})
	if len(got) != 2 || got[0] != 5 || got[1] != 2 {
		t.Fatalf("model targets = %v", got)
	}
	if got := indexTargets(cache.ParamsMap{1: 2}); got != nil {
		t.Fatalf("indexTargets(params) = %v, want nil (map quirk)", got)
	}
	if got := indexTargets([]any{float64(4), float64(-2), "x"}); len(got) != 1 || got[0] != 4 {
		t.Fatalf("indexTargets(json) = %v", got)
	}
}

func TestReferencedKinds(t *testing.T) {
	loc := strings.Join(referencedKinds("loc"), ",")
	for _, want := range []string{"model", "seq", "sprite", "sound", "param", "varbit", "varp", "loc"} {
		if !strings.Contains(loc, want) {
			t.Fatalf("loc referenced kinds %q missing %s", loc, want)
		}
	}
	if got := referencedKinds("item"); len(got) != 2 {
		t.Fatalf("item referenced kinds = %v", got)
	}
}

// drainTicks runs the marshal queue while fn executes, so
// valueOnTick handlers complete in tests.
func drainTicks(fn func()) {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				rt.queue.drain()
				time.Sleep(time.Millisecond)
			}
		}
	}()
	fn()
	close(stop)
	<-done
}

func TestCacheHandlersNilDefs(t *testing.T) {
	saved := rt.seams
	rt.seams = Seams{}
	defer func() { rt.seams = saved }()

	s := NewServer()
	registerCacheTools(s)
	for _, name := range []string{"cache_kinds", "cache_inspect", "cache_search", "cache_used_by"} {
		tool := s.tools[name]
		if tool == nil {
			t.Fatalf("tool %s not registered", name)
		}
		args := map[string]string{
			"cache_kinds":   `{}`,
			"cache_inspect": `{"kind":"loc","id":1}`,
			"cache_search":  `{"text":"x"}`,
			"cache_used_by": `{"kind":"loc","id":1}`,
		}[name]
		var err error
		drainTicks(func() {
			_, err = tool.Handler(json.RawMessage(args))
		})
		if err == nil || !strings.Contains(err.Error(), "cache definitions are not available") {
			t.Fatalf("%s error = %v, want definitions-unavailable", name, err)
		}
	}
}

func TestTerrainHandlersNilSeams(t *testing.T) {
	saved := rt.seams
	rt.seams = Seams{}
	defer func() { rt.seams = saved }()

	s := NewServer()
	registerTerrainTools(s)
	var result any
	var err error
	drainTicks(func() {
		result, err = s.tools["list_region_packs"].Handler(json.RawMessage(`{}`))
	})
	if err != nil {
		t.Fatal(err)
	}
	out := result.(map[string]any)
	if out["count"] != 0 {
		t.Fatalf("list_region_packs = %v, want count 0", out)
	}
	drainTicks(func() {
		_, err = s.tools["describe_tile"].Handler(json.RawMessage(`{"x":3200,"y":3200}`))
	})
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("describe_tile error = %v, want unavailable guard", err)
	}
	drainTicks(func() {
		_, err = s.tools["paint_ground"].Handler(json.RawMessage(`{"x1":0,"y1":0,"x2":1,"y2":1}`))
	})
	if err == nil || !strings.Contains(err.Error(), "Give overlay and/or underlay, or clear:true") {
		t.Fatalf("paint_ground error = %v, want give-overlay first", err)
	}
}
