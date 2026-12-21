package combatachievements

import (
	"os"
	"testing"

	"tsps-go/internal/cache"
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
}
