package smallbatch

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

func TestElementalFamilyAndFragments200(t *testing.T) {
	if familyMaximum200("STRIKE", 1) != 2 {
		t.Fatal("strike at level 1")
	}
	if familyMaximum200("STRIKE", 13) != 8 {
		t.Fatal("strike family scales to fire strike at 13")
	}
	if familyMaximum200("SURGE", 81) != 21 {
		t.Fatal("surge at 81")
	}
	if familyMaximum200("SURGE", 99) != 24 {
		t.Fatal("surge at 99")
	}
	p, _ := testPlayer()
	p.Inventory().Adds(999001, 1)
	if !breakFragment200(p, 999001, 4) {
		t.Fatal("fragment break failed")
	}
	if fragmentBonusOf200(p, 4) != 2 || fragmentBonusOf200(p, 1) != 0 {
		t.Fatal("fragment bonus wrong")
	}
	p.Inventory().Adds(999001, 1)
	breakFragment200(p, 999001, 4)
	if p.Inventory().Contains(999001) != true {
		t.Fatal("second fragment consumed despite already absorbed")
	}
	if len(elementalSpells200) != 20 {
		t.Fatal("elemental table size")
	}
}

func TestPersistenceStatusAndSaveHistory200(t *testing.T) {
	SetPersistenceStatus(PersistenceStatus200{
		Backend: "sqlite", AutosaveInterval: 1000, AutosaveMin: 500,
	})
	defer SetPersistenceStatus(PersistenceStatus200{})
	req := map[string]any{}
	answerPersistenceStatus200("sqlite")(req)
	if req["active"] != true || req["backend"] != "sqlite" {
		t.Fatalf("status = %v", req)
	}
	SetSaveHistoryProvider(
		func(name string, limit int) ([]string, bool) {
			return []string{"#1 row"}, name == "bob"
		},
		func(name string, id int64, ageMs int64) (string, bool) {
			return "#1 from then", id == 1
		},
	)
	defer SetSaveHistoryProvider(nil, nil)
	// The plugin handlers are exercised through the provider
	// seam directly here; hub wiring is covered by
	// cmd/server pluginwiring.
	persistenceMu200.RLock()
	list, restore := saveHistoryList200, saveHistoryRestore200
	persistenceMu200.RUnlock()
	if rows, ok := list("bob", 15); !ok || len(rows) != 1 {
		t.Fatal("list provider")
	}
	if _, ok := restore("bob", 1, 0); !ok {
		t.Fatal("restore provider")
	}
}

func TestAuthoringGuards200(t *testing.T) {
	handler := authoringHandler200()
	// Foreign origin refused.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest("GET", "/definitions", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("no-origin status = %d", rec.Code)
	}
	// Local origin snapshot.
	req := httptest.NewRequest("GET", "/definitions", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "customItems") {
		t.Fatalf("snapshot = %d %s", rec.Code, rec.Body.String())
	}
	// Save validation + env-gated write.
	if _, status := authoringSave200(map[string]any{}); status != 400 {
		t.Fatal("invalid save accepted")
	}
	payload := map[string]any{"definitions": []any{
		map[string]any{"kind": "obj", "id": float64(50000)},
	}}
	os.Unsetenv("CACHE_EDITOR_OVERLAY_FILE")
	if _, status := authoringSave200(payload); status != 501 {
		t.Fatal("save without overlay file not refused")
	}
	path := filepath.Join(t.TempDir(), "overlay.json")
	t.Setenv("CACHE_EDITOR_OVERLAY_FILE", path)
	result, status := authoringSave200(payload)
	if status != 200 || result["saved"] != 1 {
		t.Fatalf("save = %v %d", result, status)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("overlay file not written")
	}
	if authoringAllowedOrigin200("http://evil.example:3000") {
		t.Fatal("foreign origin allowed")
	}
}

func TestEditModeAndCatalog200(t *testing.T) {
	SetEditModeProvider(func() map[string]any {
		return map[string]any{"name": "test-world"}
	}, t.TempDir())
	defer SetEditModeProvider(nil, "")
	if got := editModeResource200(nil, nil); got.(map[string]any)["name"] != "test-world" {
		t.Fatal("world resource")
	}
	if got := editModeResource200(nil, []string{"npc-spawns-custom"}); got == nil {
		t.Fatal("custom spawns should read empty, not nil")
	}
	if got := editModeResource200(nil, []string{"landscapes"}); got != nil {
		t.Fatal("unported resource should 404")
	}
	if len(catalogKinds200()) != 6 || len(catalogFields200("obj")) != 3 {
		t.Fatal("catalog tables")
	}
}

func TestProceduralGenerator200(t *testing.T) {
	a := generateTown200(50, 50, 42)
	b := generateTown200(50, 50, 42)
	if len(a.Buildings) == 0 || len(a.Buildings) != len(b.Buildings) ||
		a.Objects != b.Objects {
		t.Fatal("town not deterministic")
	}
	for _, building := range a.Buildings {
		if building.X+building.Width > 64 || building.Y+building.Height > 64 {
			t.Fatal("building outside region")
		}
	}
	house := generateHouse200("varrock", 7)
	if len(house.Buildings) != 1 || house.Objects <= 0 {
		t.Fatal("house plan")
	}
	seedA, seedB := procSeed200("abc"), procSeed200("abc")
	if procSeed200("42") != 42 || seedA != seedB || seedA == 0 {
		t.Fatal("seed parsing")
	}
	p, _ := testPlayer()
	procReport200(nil, p, a, "town")
	procMu200.Lock()
	stored := procPlans200[strings.ToLower(p.Username)]
	procMu200.Unlock()
	if stored != a {
		t.Fatal("plan not stored")
	}
	var _ = game.SkillMagic
}
