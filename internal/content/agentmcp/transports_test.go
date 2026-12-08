package agentmcp

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// Phase 70: the transports.json verbatim import (Tyler approved
// 2026-12-07). Generated from the Shortest Path RuneLite plugin
// (BSD-2-Clause, license embedded in the file header);
// regenerate, don't edit. These tests pin the exact approved
// bytes and the loader's row accounting.

const transportsSHA256 = "30a0c94ca6493b4d7536c200d8f04bc9ee825c8284fc3d5a85ff7dc51ef2e557"

func TestTransportsImportHash(t *testing.T) {
	raw, err := os.ReadFile("../../../data/definitions/transports.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != transportsSHA256 {
		t.Fatalf("transports.json SHA-256 = %s, want approved %s", got, transportsSHA256)
	}
	if len(raw) != 657704 {
		t.Fatalf("transports.json size = %d, want 657704", len(raw))
	}
}

func loadRealTransports(t *testing.T) *TransportIndex {
	t.Helper()
	raw, err := os.ReadFile("../../../data/definitions/transports.json")
	if err != nil {
		t.Fatal(err)
	}
	index, err := ParseTransports(raw)
	if err != nil {
		t.Fatal(err)
	}
	return index
}

func TestTransportsParseCounts(t *testing.T) {
	index := loadRealTransports(t)
	if got := index.Total(); got != 7300 {
		t.Fatalf("transport rows = %d, want 7300", got)
	}
	wantByType := map[string]int{
		"transports":            5763,
		"agility_shortcuts":     708,
		"boats":                 141,
		"canoes":                45,
		"charter_ships":         404,
		"magic_carpets":         13,
		"minecarts":             14,
		"ships":                 36,
		"teleportation_boxes":   40,
		"teleportation_levers":  7,
		"teleportation_portals": 129,
	}
	for typ, want := range wantByType {
		if got := index.CountByType(typ); got != want {
			t.Fatalf("type %s rows = %d, want %d", typ, got, want)
		}
	}
	if got := len(index.ItemGroups); got != 60 {
		t.Fatalf("item groups = %d, want 60", got)
	}
}

func TestTransportsIndexByOrigin(t *testing.T) {
	index := loadRealTransports(t)
	// Every indexed row must be reachable from its exact origin
	// tile, and origins must cover the row set.
	seen := 0
	for _, tr := range index.All() {
		found := false
		for _, cand := range index.At(tr.From) {
			if cand == tr {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("transport %s not indexed at its origin %v", tr.Key(), tr.From)
		}
		seen++
	}
	if seen != 7300 {
		t.Fatalf("indexed rows = %d, want 7300", seen)
	}
}

func TestTransportsParseRejectsMalformed(t *testing.T) {
	if _, err := ParseTransports([]byte(`{"transports":`)); err == nil {
		t.Fatal("malformed JSON must error")
	}
	if _, err := ParseTransports([]byte(`{"transports":{"transports":[[[1,2]]]]}}`)); err == nil {
		t.Fatal("short tile must error")
	}
}
