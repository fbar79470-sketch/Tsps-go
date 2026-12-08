package agentmcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewObjectEntryCompactAndOrder(t *testing.T) {
	e := newObjectEntry(6142, 3200, 3201, 0, 10, 2, false)
	want := `{"id":6142,"position":{"x":3200,"y":3201,"z":0},"type":10,"face":2,"source":"agent-mcp"}`
	if got := e.compact(); got != want {
		t.Fatalf("compact = %s, want %s", got, want)
	}
	marker := newObjectEntry(6142, 3200, 3201, 0, 10, 2, true)
	wantMarker := `{"id":6142,"position":{"x":3200,"y":3201,"z":0},"type":10,"face":2,"remove":true,"source":"agent-mcp"}`
	if got := marker.compact(); got != wantMarker {
		t.Fatalf("marker compact = %s, want %s", got, wantMarker)
	}
	if id, ok := e.intVal("id"); !ok || id != 6142 {
		t.Fatalf("intVal id = %d,%v", id, ok)
	}
	if src, ok := e.strVal("source"); !ok || src != "agent-mcp" {
		t.Fatalf("strVal source = %q,%v", src, ok)
	}
	if !marker.boolVal("remove") || e.boolVal("remove") {
		t.Fatal("boolVal remove wrong")
	}
	x, y, z, hasZ := e.pos()
	if x != 3200 || y != 3201 || z != 0 || !hasZ {
		t.Fatalf("pos = %d,%d,%d,%v", x, y, z, hasZ)
	}
}

func TestNewNpcEntryCompact(t *testing.T) {
	e := newNpcEntry(1, "Guard", 3200, 3201, 3107, 3)
	want := `{"level":1,"name":"Guard","x":3200,"y":3201,"id":3107,"wanderRadius":3,"source":"agent-mcp"}`
	if got := e.compact(); got != want {
		t.Fatalf("compact = %s, want %s", got, want)
	}
	if !npcFind([]*spawnEntry{e}, 3107, 3200, 3201, 1) {
		t.Fatal("npcFind missed its own entry")
	}
	if npcFind([]*spawnEntry{e}, 3107, 3200, 3201, 0) {
		t.Fatal("npcFind matched the wrong level")
	}
}

func TestSpawnStoreMissingFileAndRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "object-spawns.json")
	entries, err := readSpawnEntries(file)
	if err != nil || len(entries) != 0 {
		t.Fatalf("missing file read = %v, %v", entries, err)
	}
	if err := writeSpawnEntries(file, []*spawnEntry{newObjectEntry(1, 2, 3, 0, 10, 0, false)}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := "[\n  " + `{"id":1,"position":{"x":2,"y":3,"z":0},"type":10,"face":0,"source":"agent-mcp"}` + "\n]"
	if string(data) != want {
		t.Fatalf("written = %q, want %q", data, want)
	}
	back, err := readSpawnEntries(file)
	if err != nil || len(back) != 1 {
		t.Fatalf("round trip = %v, %v", back, err)
	}
	if !objFind(back, 1, 2, 3, 0, 10, 0) {
		t.Fatal("objFind missed the round-tripped entry")
	}
}

func TestSpawnStorePreservesLinesAndCRLF(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "object-spawns.json")
	original := "[\r\n  {\"id\": 6142, \"position\": {\"x\": 3200, \"y\": 3201, \"z\": 0}, \"type\": 10, \"face\": 0},\r\n  {\"id\": 7, \"position\": {\"x\": 1, \"y\": 1, \"z\": 1}, \"type\": 10, \"face\": 3}\r\n]\r\n"
	if err := os.WriteFile(file, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := readSpawnEntries(file)
	if err != nil || len(entries) != 2 {
		t.Fatalf("read = %v, %v", entries, err)
	}
	entries = append(entries, newObjectEntry(9, 5, 5, 0, 10, 1, false))
	if err := writeSpawnEntries(file, entries); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, `{"id": 6142, "position": {"x": 3200, "y": 3201, "z": 0}, "type": 10, "face": 0}`) {
		t.Fatalf("original spacing lost:\n%q", got)
	}
	if !strings.Contains(got, "\r\n") || strings.Contains(strings.ReplaceAll(got, "\r\n", ""), "\n") {
		t.Fatalf("CRLF not preserved:\n%q", got)
	}
	if !strings.HasSuffix(got, "]\r\n") {
		t.Fatalf("trailing newline not preserved:\n%q", got)
	}
	if !strings.Contains(got, `{"id":9,"position":{"x":5,"y":5,"z":0},"type":10,"face":1,"source":"agent-mcp"}`) {
		t.Fatalf("new entry missing:\n%q", got)
	}
}

func TestSpawnStoreNonArrayError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "object-spawns.json")
	if err := os.WriteFile(file, []byte(`{"id":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := readSpawnEntries(file)
	want := "Cannot read " + file + ": " + file + ": expected a JSON array"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if err := os.WriteFile(file, []byte(`[not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSpawnEntries(file); err == nil || !strings.HasPrefix(err.Error(), "Cannot read "+file+": ") {
		t.Fatalf("parse err = %v", err)
	}
}

func TestSpawnStoreNumberNormalization(t *testing.T) {
	file := filepath.Join(t.TempDir(), "object-spawns.json")
	if err := os.WriteFile(file, []byte(`[{"id":1.0,"position":{"x":2e2,"y":3.50,"z":0},"type":10,"face":0}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := readSpawnEntries(file)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read = %v, %v", entries, err)
	}
	want := `{"id":1,"position":{"x":200,"y":3.5,"z":0},"type":10,"face":0}`
	if got := entries[0].compact(); got != want {
		t.Fatalf("compact = %s, want %s", got, want)
	}
}

func TestObjectStoreOps(t *testing.T) {
	placement := newObjectEntry(10, 100, 200, 0, 10, 1, false)
	otherFace := newObjectEntry(10, 100, 200, 0, 10, 3, false)
	otherID := newObjectEntry(11, 100, 200, 0, 10, 1, false)
	otherTile := newObjectEntry(10, 101, 200, 0, 10, 1, false)
	marker := newObjectEntry(10, 100, 200, 0, 10, 1, true)
	entries := []*spawnEntry{placement, otherFace, otherID, otherTile, marker}

	if !objFind(entries, 10, 100, 200, 0, 10, 1) {
		t.Fatal("objFind missed exact placement")
	}
	if !objFind(entries, 10, 100, 200, 0, 10, -1) {
		t.Fatal("objFind any-face missed")
	}
	if objFind(entries, 10, 100, 200, 0, 10, 2) {
		t.Fatal("objFind matched a face nobody placed")
	}
	if objFind(entries, 10, 100, 200, 1, 10, 1) {
		t.Fatal("objFind matched the wrong plane")
	}

	// dropReplaced keeps the exact id+face and the marker.
	after, dropped := objDropReplaced(append([]*spawnEntry(nil), entries...), 10, 100, 200, 0, 10, 1)
	if dropped != 2 || len(after) != 3 {
		t.Fatalf("dropReplaced dropped %d, left %d", dropped, len(after))
	}
	// dropPlacement removes placements (both faces), keeps the marker.
	after, changed := objDropPlacement(append([]*spawnEntry(nil), entries...), 10, 100, 200, 0, 10)
	if !changed || len(after) != 3 {
		t.Fatalf("dropPlacement changed=%v left %d", changed, len(after))
	}
	if objFind(after, 10, 100, 200, 0, 10, -1) {
		t.Fatal("placement survived dropPlacement")
	}
	// dropRemoval removes only the marker.
	after, changed = objDropRemoval(append([]*spawnEntry(nil), entries...), 10, 100, 200, 0, 10)
	if !changed || len(after) != 4 {
		t.Fatalf("dropRemoval changed=%v left %d", changed, len(after))
	}
}

func TestObjectStoreZLessEntryNeverMatches(t *testing.T) {
	file := filepath.Join(t.TempDir(), "object-spawns.json")
	if err := os.WriteFile(file, []byte(`[{"id":10,"position":{"x":100,"y":200},"type":10,"face":0}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := readSpawnEntries(file)
	if err != nil || len(entries) != 1 {
		t.Fatalf("read = %v, %v", entries, err)
	}
	if _, _, _, hasZ := entries[0].pos(); hasZ {
		t.Fatal("z-less entry reported hasZ")
	}
	if objFind(entries, 10, 100, 200, 0, 10, 0) {
		t.Fatal("z-less entry matched a z=0 query")
	}
	// A missing type defaults to 10.
	if err := os.WriteFile(file, []byte(`[{"id":10,"position":{"x":100,"y":200,"z":0}}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err = readSpawnEntries(file)
	if err != nil {
		t.Fatal(err)
	}
	if !objFind(entries, 10, 100, 200, 0, 10, 0) {
		t.Fatal("type-less entry did not default to type 10 / face 0")
	}
}

func TestSpawnFileEnvPaths(t *testing.T) {
	t.Setenv("AGENT_MCP_SPAWNS_FILE", "/tmp/custom-objects.json")
	if got := objectSpawnsFile(); got != "/tmp/custom-objects.json" {
		t.Fatalf("objectSpawnsFile = %q", got)
	}
	t.Setenv("AGENT_MCP_SPAWNS_FILE", "")
	if got := objectSpawnsFile(); got != "data/definitions/object-spawns.json" {
		t.Fatalf("default objectSpawnsFile = %q", got)
	}
	if got := npcSpawnsFile(); got != "data/definitions/npc-spawns.json" {
		t.Fatalf("default npcSpawnsFile = %q", got)
	}
	if got := regionsDir(); got != "data/regions" {
		t.Fatalf("regionsDir = %q", got)
	}
	if got := stylesFile(); got != "data/agentmcp/edit-styles.json" {
		t.Fatalf("stylesFile = %q", got)
	}
	if got := templatesDir(); got != "data/agentmcp/templates" {
		t.Fatalf("templatesDir = %q", got)
	}
}
