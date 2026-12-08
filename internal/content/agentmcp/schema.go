package agentmcp

import (
	"encoding/json"
	"fmt"
)

// schema.go — JSON Schema builders for tool input schemas and
// the shared argument shapes (TS Context shared schemas:
// player = username string; amount = int >= 1 or "all",
// default 1; ticks = int 0..50, default 3).

func schemaObject(props map[string]any, required ...string) json.RawMessage {
	m := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		m["required"] = required
	}
	raw, _ := json.Marshal(m)
	return raw
}

func schemaString(desc string) map[string]any {
	m := map[string]any{"type": "string"}
	if desc != "" {
		m["description"] = desc
	}
	return m
}

func schemaInt(desc string, min, max *int) map[string]any {
	m := map[string]any{"type": "integer"}
	if desc != "" {
		m["description"] = desc
	}
	if min != nil {
		m["minimum"] = *min
	}
	if max != nil {
		m["maximum"] = *max
	}
	return m
}

func schemaBool(desc string) map[string]any {
	m := map[string]any{"type": "boolean"}
	if desc != "" {
		m["description"] = desc
	}
	return m
}

func schemaNumber(desc string, min, max *float64) map[string]any {
	m := map[string]any{"type": "number"}
	if desc != "" {
		m["description"] = desc
	}
	if min != nil {
		m["minimum"] = *min
	}
	if max != nil {
		m["maximum"] = *max
	}
	return m
}

func floatPtr(v float64) *float64 { return &v }

func schemaEnum(desc string, values ...string) map[string]any {
	m := map[string]any{"type": "string", "enum": values}
	if desc != "" {
		m["description"] = desc
	}
	return m
}

func intPtr(v int) *int { return &v }

// playerSchema is the shared `player` argument (a username).
func playerSchema() map[string]any {
	return schemaString("Username of the online player to drive.")
}

// amountSchema: int >= 1 or "all" (default 1).
func amountSchema() map[string]any {
	return map[string]any{
		"description": "How many: a positive integer, or \"all\". Defaults to 1.",
		"anyOf": []any{
			map[string]any{"type": "integer", "minimum": 1},
			map[string]any{"type": "string", "enum": []string{"all"}},
		},
	}
}

// ticksSchema: int 0..50, default 3.
func ticksSchema(desc string) map[string]any {
	if desc == "" {
		desc = "Ticks to wait/settle (0-50, default 3)."
	}
	return schemaInt(desc, intPtr(0), intPtr(50))
}

// amount is the parsed amount argument: All, or N (>= 1).
type amount struct {
	All bool
	N   int
}

// count resolves the amount against an available count.
func (a amount) count(available int) int {
	if a.All {
		return available
	}
	if a.N > available {
		return available
	}
	return a.N
}

func (a *amount) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s == "all" {
			*a = amount{All: true}
			return nil
		}
		return fmt.Errorf("amount must be a positive integer or \"all\", got %q", s)
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return fmt.Errorf("amount must be a positive integer or \"all\"")
	}
	if n < 1 {
		return fmt.Errorf("amount must be at least 1, got %d", n)
	}
	*a = amount{N: n}
	return nil
}

// parseArgs unmarshals tool arguments, wrapping failures as
// agent-correctable errors.
func parseArgs(raw json.RawMessage, dst any) error {
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

// ticksOr returns the ticks argument or its default, clamped to
// the schema range.
func ticksOr(v *int, def int) int {
	if v == nil {
		return def
	}
	if *v < 0 {
		return 0
	}
	if *v > 50 {
		return 50
	}
	return *v
}

func boolOr(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func intOr(v *int, def int) int {
	if v == nil {
		return def
	}
	return *v
}
