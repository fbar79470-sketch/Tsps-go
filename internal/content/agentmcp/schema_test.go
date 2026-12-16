package agentmcp

import (
	"encoding/json"
	"testing"
)

func TestAmountParsing(t *testing.T) {
	var a amount
	if err := json.Unmarshal([]byte(`"all"`), &a); err != nil || !a.All {
		t.Fatalf(`"all" -> %+v, %v`, a, err)
	}
	if err := json.Unmarshal([]byte(`5`), &a); err != nil || a.All || a.N != 5 {
		t.Fatalf("5 -> %+v, %v", a, err)
	}
	for _, bad := range []string{`0`, `-1`, `"some"`, `1.5`} {
		if err := json.Unmarshal([]byte(bad), &a); err == nil {
			t.Fatalf("%s parsed without error", bad)
		}
	}
	if got := (amount{All: true}).count(7); got != 7 {
		t.Fatalf("all.count(7) = %d", got)
	}
	if got := (amount{N: 10}).count(7); got != 7 {
		t.Fatalf("10.count(7) = %d, want clamp 7", got)
	}
	if got := (amount{N: 3}).count(7); got != 3 {
		t.Fatalf("3.count(7) = %d", got)
	}
}

func TestTicksOrClamps(t *testing.T) {
	if ticksOr(nil, 3) != 3 {
		t.Fatal("nil ticks should default")
	}
	if ticksOr(intPtr(99), 3) != 50 || ticksOr(intPtr(-2), 3) != 0 {
		t.Fatal("ticks should clamp to 0..50")
	}
}

func TestSchemaObjectShape(t *testing.T) {
	raw := schemaObject(map[string]any{"player": playerSchema()}, "player")
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["type"] != "object" {
		t.Fatalf("schema type = %v", m["type"])
	}
	req := m["required"].([]any)
	if len(req) != 1 || req[0] != "player" {
		t.Fatalf("required = %v", req)
	}
}
