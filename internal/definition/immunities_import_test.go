package definition

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// Phase 67: the npc-status-immunities.json verbatim import
// (Tyler approved 2026-12-07). The loader machinery
// predates the import (the optional read + name-guarded
// status overlay in npc.go, mirroring applyStatusImmunities,
// NpcDefinitionLoader.ts:280-290); these tests pin the real
// file against the real rev-242 seed cache: the approved
// hash, the application counts, and the three consumers the
// import unblocks (poison immunity, venom immunity with
// its poison conversion, freeze resistance — read by
// PoisonEntity, FreezeTicks, and Lunar targeting).

const immunitiesSHA256 = "a648aad7da1a64715ee0cbaedf14cc74b1e3f45c4cafd3ed4cffb395f1e66553"

// TestImmunitiesImportHash pins the imported asset to the
// exact bytes Tyler approved. A future re-import needs a
// new approval and a new hash here.
func TestImmunitiesImportHash(t *testing.T) {
	raw, err := os.ReadFile("../../data/definitions/npc-status-immunities.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != immunitiesSHA256 {
		t.Fatalf("npc-status-immunities.json SHA-256 = %s, want approved %s", got, immunitiesSHA256)
	}
	if len(raw) != 544182 {
		t.Fatalf("npc-status-immunities.json size = %d, want 544182", len(raw))
	}
}

// TestImmunitiesAppliedRealCache: every one of the file's
// 3,947 entries name-matches the rev-242 cache, so the
// overlay applies all of them and drops none (Phase 67
// boot counters).
func TestImmunitiesAppliedRealCache(t *testing.T) {
	_, logs := loadRealDefinitions(t)
	if !logs.contains("status immunities applied=3947, mismatched=0, unmatched=0") {
		t.Fatalf("want status immunities applied=3947, mismatched=0, unmatched=0; logs:\n%s", logs.joined())
	}
	if logs.contains("npc-status-immunities.json missing") {
		t.Fatal("the imported file must not read as missing")
	}
}

// TestImmunitiesConsumerDefs: the immunity fields reach
// production definitions with the file's exact values —
// the both-immune, venom-only, and poison-only shapes the
// PoisonEntity conversion distinguishes, the freeze
// extremes FreezeTicks reads, and the goblin control.
func TestImmunitiesConsumerDefs(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	cases := []struct {
		id     int
		poison bool
		venom  bool
		freeze int
	}{
		{410, true, true, 0},    // Kurask: both immune
		{498, true, true, 0},    // Smoke devil: both immune
		{5779, false, true, 0},  // Giant Mole: venom-only (venom converts to poison)
		{1267, true, false, 0},  // Vulture: poison-only
		{9452, true, true, 100}, // Parasite: fully freeze-immune
		{7221, false, true, 50}, // Scurrius: half freeze resistance
		{16666, false, false, 20},
		{3036, false, false, 0}, // goblin control
	}
	for _, tc := range cases {
		def := store.NPC(tc.id)
		if def.IsPoisonImmune() != tc.poison || def.IsVenomImmune() != tc.venom || def.FreezeResistance() != tc.freeze {
			t.Fatalf("NPC(%d) %q: poison=%v venom=%v freeze=%d, want %v/%v/%d",
				tc.id, def.Name(), def.IsPoisonImmune(), def.IsVenomImmune(), def.FreezeResistance(),
				tc.poison, tc.venom, tc.freeze)
		}
	}
}

// TestImmunitiesCounts: the applied definitions reproduce
// the file's census exactly — 986 poison-immune, 1,098
// venom-immune, 126 fully freeze-immune, 17 partial —
// counted over the file's own ids (every entry applied,
// per TestImmunitiesAppliedRealCache).
func TestImmunitiesCounts(t *testing.T) {
	store, _ := loadRealDefinitions(t)
	poison, venom, freezeFull, freezePartial := 0, 0, 0, 0
	for id := range immunityEntries(t) {
		def := store.NPC(id)
		if def.IsPoisonImmune() {
			poison++
		}
		if def.IsVenomImmune() {
			venom++
		}
		switch {
		case def.FreezeResistance() >= 100:
			freezeFull++
		case def.FreezeResistance() > 0:
			freezePartial++
		}
	}
	if poison != 986 || venom != 1098 || freezeFull != 126 || freezePartial != 17 {
		t.Fatalf("poison=%d venom=%d freeze100=%d partial=%d, want 986/1098/126/17",
			poison, venom, freezeFull, freezePartial)
	}
}

type immunityEntry struct {
	Name             string `json:"name"`
	ImmunePoison     bool   `json:"immune_poison"`
	ImmuneVenom      bool   `json:"immune_venom"`
	FreezeResistance *int   `json:"freeze_resistance"`
}

func immunityEntries(t *testing.T) map[int]immunityEntry {
	t.Helper()
	raw, err := os.ReadFile("../../data/definitions/npc-status-immunities.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		SchemaVersion int                      `json:"schema_version"`
		NPCs          map[string]immunityEntry `json:"npcs"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if file.SchemaVersion != 1 {
		t.Fatalf("schema_version = %d, want 1", file.SchemaVersion)
	}
	out := make(map[int]immunityEntry, len(file.NPCs))
	for key, entry := range file.NPCs {
		var id int
		if _, err := fmt.Sscanf(key, "%d", &id); err != nil {
			t.Fatalf("immunity key %q: %v", key, err)
		}
		out[id] = entry
	}
	if len(out) != 3947 {
		t.Fatalf("immunity entries = %d, want 3947", len(out))
	}
	return out
}
