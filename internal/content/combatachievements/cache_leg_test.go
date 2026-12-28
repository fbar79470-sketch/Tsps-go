package combatachievements

import (
	"os"
	"testing"

	"osrs-go-server/internal/cache"
)

func TestCacheLeg(t *testing.T) {
	dir := os.Getenv("CA_CACHE_DIR")
	if dir == "" {
		t.Skip("no cache dir")
	}
	store, err := cache.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{}, store)
	if err != nil {
		t.Fatal(err)
	}
	s := &state{defs: defs}
	d := s.load()
	t.Logf("tasks=%d monsters=%d bosses=%d totalPoints=%d", len(d.tasks), len(d.monsters), len(d.bossList), d.totalPoints)
	for _, tr := range d.tiers {
		t.Logf("tier %s tasks=%d threshold=%d lamp=%d hilt=%d", tr.name, len(tr.tasks), tr.threshold, tr.lamp, tr.hilt)
	}
	kc := 0
	for _, task := range d.tasks {
		if task.killCount >= 0 {
			kc++
		}
	}
	t.Logf("plain kill-count tasks=%d", kc)
	if len(d.tasks) < 600 {
		t.Fatalf("tasks = %d", len(d.tasks))
	}
	// Slice 2: derived rules census, task-unit names resolve,
	// tier lamps are the Antique lamps the Rub action keys on.
	derived := s.derive()
	derivedTasks := map[int]bool{}
	for _, rule := range derived {
		derivedTasks[rule.task.id] = true
	}
	t.Logf("derived rules=%d over %d tasks", len(derived), len(derivedTasks))
	if len(derivedTasks) == 0 {
		t.Fatal("no derived rules")
	}
	s.registerTaskUnits()
	s.ensureRules()
	if len(s.pendingRules) != 0 {
		t.Fatalf("unresolved task-unit rules: %+v", s.pendingRules)
	}
	unitRules := 0
	for _, list := range s.rules {
		unitRules += len(list)
	}
	t.Logf("total fight rules=%d", unitRules)
	for _, tr := range d.tiers {
		if name := s.itemNameOf(tr.lamp); name != antiqueLampName {
			t.Fatalf("tier %s lamp %d named %q, want %q", tr.name, tr.lamp, name, antiqueLampName)
		}
	}
}
