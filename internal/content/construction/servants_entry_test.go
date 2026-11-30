package construction

import (
	"testing"
)

// Bug 5 regression (found live 2026-11-30): EnterServantHouse
// was never called from any house-entry path, so a hired
// servant never appeared in the house — the owner entered to
// an empty house and the leg's "servant NPC (221) appears"
// check failed. Entering the house must start the servant
// runtime (which spawns the NPC when an Api is wired; in
// tests the Api is nil, so the test asserts the runtime
// itself — the wiring — plus ownerContext).
func TestEnterHouseStartsServantRuntime(t *testing.T) {
	tables := setupServantTables(t)
	def := dogsbodyDef(t, tables)
	p := servantTestPlayer(t, tables, 99)
	if !plugin.hireServant(p, def) {
		t.Fatal("hireServant: false")
	}
	if rt := servantRuntimes[p]; rt != nil {
		t.Fatalf("servant runtime exists before entering the house")
	}
	if !plugin.enterHouse(p, true, nil, "portal") {
		t.Fatal("enterHouse: false")
	}
	rt := servantRuntimes[p]
	if rt == nil {
		t.Fatal("no servant runtime after enterHouse: the entry hook never ran")
	}
	if rt.absent {
		t.Fatal("servant runtime marked absent despite two bedrooms with beds")
	}
	if plugin.ownerContext(p) == nil {
		t.Fatal("ownerContext: nil after entering the house")
	}
}
