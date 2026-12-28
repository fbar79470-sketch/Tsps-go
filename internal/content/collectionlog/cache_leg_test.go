package collectionlog

import (
	"os"
	"testing"

	"osrs-go-server/internal/cache"
)

// TestCacheLeg reads the real rev-242 cache (CLOG_CACHE_DIR):
// five tabs, every category named with items, tab maximums
// adding up to the item total, and the notify varbit window.
func TestCacheLeg(t *testing.T) {
	dir := os.Getenv("CLOG_CACHE_DIR")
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
	t.Logf("tabs=%d categories=%d items=%d maxCategory=%d",
		len(d.tabs), d.categoryTotal, d.itemTotal, d.maxCategorySize)
	if len(d.tabs) != 5 {
		t.Fatalf("tabs = %d", len(d.tabs))
	}
	tabMaxSum := 0
	for _, tab := range d.tabs {
		t.Logf("tab %d %q categories=%d maxKey=%d offset=%d items=%d",
			tab.index, tab.name, len(tab.categories), tab.maxKey,
			tab.offset, len(tab.items))
		if tab.name == "" || len(tab.categories) == 0 {
			t.Fatalf("tab %+v incomplete", tab)
		}
		tabMaxSum += len(tab.items)
		for _, c := range tab.categories {
			if c.name == "" || len(c.items) == 0 {
				t.Fatalf("category %+v incomplete", c)
			}
			if got := d.categoryByGlobal(globalIndex(c)); got != c {
				t.Fatalf("global round-trip %q -> %v", c.name, got)
			}
		}
	}
	if tabMaxSum != d.itemTotal {
		t.Fatalf("tab maximums %d != item total %d", tabMaxSum, d.itemTotal)
	}
	if d.itemTotal < 1000 {
		t.Fatalf("items = %d", d.itemTotal)
	}
	// Known categories resolve, and a kill alias lands.
	for _, name := range []string{"Zulrah", "Dagannoth Kings",
		"Callisto and Artio", "Hard Treasure Trails", "Slayer"} {
		if len(d.categoriesNamed(name)) == 0 {
			t.Errorf("no category %q", name)
		}
	}
	if got := s.categoriesForNPC("Dagannoth Rex"); len(got) == 0 ||
		got[0].name != "Dagannoth Kings" {
		t.Errorf("Dagannoth Rex categories = %v", got)
	}
	// The notify varbit's window in varp 2856.
	startBit, mask, ok := s.notifyVarpBits()
	t.Logf("notify varbit %d startBit=%d mask=%d", notifyVarbit, startBit, mask)
	if !ok || mask != 7 {
		t.Fatalf("notify bits = %d %d %v", startBit, mask, ok)
	}
	if vb := defs.GetVarbit(notifyVarbit); vb == nil || vb.BaseVar != notifyVarp {
		t.Fatalf("notify base varp = %+v", vb)
	}
}
