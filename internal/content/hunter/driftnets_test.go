package hunter

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- DriftNets ----

func TestDriftNetLevels(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("drift")
	setHunterLevel(p, 43)
	p.Skills().SetMaxLevel(game.SkillFishing, 47)
	if s.driftNetLevels(p) {
		t.Error("driftNetLevels passed at Hunter 43")
	}
	setHunterLevel(p, 44)
	p.Skills().SetCurrentLevel(game.SkillFishing, 47, true)
	p.Skills().SetMaxLevel(game.SkillFishing, 47)
	if !s.driftNetLevels(p) {
		t.Error("driftNetLevels failed at Hunter 44 / Fishing 47")
	}
}

func TestDriftNetEnterFailClosed(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("drift2")
	setHunterLevel(p, 99)
	p.Skills().SetCurrentLevel(game.SkillFishing, 99, true)
	p.Skills().SetMaxLevel(game.SkillFishing, 99)
	// Bone Voyage is not complete on a test player: the gate
	// refuses entry.
	s.driftNetEnter(p)
	s.ensureDriftNetState()
	if len(s.driftNetState.sessions) != 0 {
		t.Error("driftNetEnter created a session without access")
	}
	// Even with the quest done and access granted, entry fails
	// closed: the underwater area plugin is not in this tree.
	p.SetAttribute("quest.bone_voyage.stage", 2)
	attrMap(p, driftNetAttribute)["until"] = int64(-1)
	s.driftNetEnter(p)
	if len(s.driftNetState.sessions) != 0 {
		t.Error("driftNetEnter created a session despite the missing cavern")
	}
}

func TestDriftNetBaseScan(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	s.ensureDriftNetBases()
	if len(s.driftNetState.bases) == 0 {
		t.Fatal("no drift-net bases found")
	}
	anchorsID := s.resolveLocIDD("DRIFT_NET_ANCHORS")
	for id := range s.driftNetState.bases {
		def := defs.GetObject(id)
		if def == nil || len(def.Transforms) == 0 || def.Transforms[0] != anchorsID {
			t.Errorf("drift base %d first transform is not DRIFT_NET_ANCHORS", id)
		}
	}
}

func TestDriftNetSetupRejectsNonAnchor(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("drift3")
	ev := &plugins.ObjectInteractionEvent{Player: p, ObjectID: 0}
	if got := s.driftNetSetup(ev); got {
		t.Error("driftNetSetup accepted a non-anchor object")
	}
}

// ---- Annette (covered here; dialogue-thin) ----

func TestAnnetteNetIDs(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	net, note := s.annetteNetIDs()
	if net <= 0 {
		t.Fatal("drift net did not resolve")
	}
	if def := defs.GetItem(net); def == nil || def.Name != "Drift net" {
		t.Errorf("drift net id %d is not a Drift net", net)
	}
	if note <= 0 {
		t.Error("drift net has no noted id")
	}
	if def := defs.GetVarbit(annetteStoredVarbit); def == nil {
		t.Errorf("annette stored-nets varbit %d missing from cache", annetteStoredVarbit)
	}
}

func TestAnnetteCapacity(t *testing.T) {
	if annetteCapacity != 2000 {
		t.Errorf("annette capacity %d, want 2000 (Annette.Hunter.js)", annetteCapacity)
	}
}

// TestAnnetteDepositWithdraw covers the storage exchange the
// live leg cannot reach while the cavern entry fails closed
// (plan §1.6): deposit clamps to inventory and to the 2,000
// capacity, withdraw returns unnoted/noted nets, and a closed
// interface refuses both directions.
func TestAnnetteDepositWithdraw(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("annette")
	net, note := s.annetteNetIDs()
	if net <= 0 || note <= 0 {
		t.Fatalf("net ids did not resolve: net=%d note=%d", net, note)
	}
	obj := game.NewGameObject(31843, p.Location(), 10, 0, nil)
	s.ensureAnnetteState()
	s.annetteState.openedAt[p] = obj
	p.SetInterfaceId(annetteStoreInterface)
	stored := func() int { return attrInt(s.driftNetAttr(p)["stored"]) }

	p.Inventory().Adds(net, 3)
	s.annetteStore(p, net, 2)
	if stored() != 2 || p.Inventory().GetAmount(net) != 1 {
		t.Errorf("deposit 2: stored=%d inv=%d, want 2/1", stored(), p.Inventory().GetAmount(net))
	}
	s.annetteStore(p, net, 5000)
	if stored() != 3 || p.Inventory().GetAmount(net) != 0 {
		t.Errorf("deposit clamp to inventory: stored=%d inv=%d, want 3/0", stored(), p.Inventory().GetAmount(net))
	}
	// Capacity clamp: 1,999 stored + 3 offered stores 1.
	s.driftNetAttr(p)["stored"] = annetteCapacity - 1
	p.Inventory().Adds(net, 3)
	s.annetteStore(p, net, 3)
	if stored() != annetteCapacity || p.Inventory().GetAmount(net) != 2 {
		t.Errorf("deposit clamp to capacity: stored=%d inv=%d, want %d/2", stored(), p.Inventory().GetAmount(net), annetteCapacity)
	}
	s.driftNetAttr(p)["stored"] = 3
	s.annetteWithdraw(p, 2, false)
	if stored() != 1 || p.Inventory().GetAmount(net) != 4 {
		t.Errorf("withdraw 2: stored=%d inv=%d, want 1/4", stored(), p.Inventory().GetAmount(net))
	}
	s.annetteWithdraw(p, 1, true)
	if stored() != 0 || p.Inventory().GetAmount(note) != 1 {
		t.Errorf("withdraw noted: stored=%d noted=%d, want 0/1", stored(), p.Inventory().GetAmount(note))
	}
	// Interface closed: both directions refuse.
	p.SetInterfaceId(0)
	s.annetteStore(p, net, 1)
	s.annetteWithdraw(p, 1, false)
	if stored() != 0 || p.Inventory().GetAmount(net) != 4 {
		t.Errorf("closed interface moved nets: stored=%d inv=%d, want 0/4", stored(), p.Inventory().GetAmount(net))
	}
}

// TestDriftNetLoginEjects: a cavern login lands outside —
// without access silently, and with access after the
// fail-closed enter (the underwater area is NOT STARTED).
func TestDriftNetLoginEjects(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("driftlogin")
	p.SetLocation(game.Location{X: 3737, Y: 10300, Z: 1})
	s.driftNetLogin(p)
	if p.Location() != driftNetOutsideTile {
		t.Errorf("login without access: loc=%v, want %v", p.Location(), driftNetOutsideTile)
	}
	setHunterLevel(p, 99)
	p.Skills().SetCurrentLevel(game.SkillFishing, 99, true)
	p.Skills().SetMaxLevel(game.SkillFishing, 99)
	p.SetAttribute("quest.bone_voyage.stage", 2)
	attrMap(p, driftNetAttribute)["until"] = int64(-1)
	p.SetLocation(game.Location{X: 3737, Y: 10300, Z: 1})
	s.driftNetLogin(p)
	if p.Location() != driftNetOutsideTile {
		t.Errorf("login with access: loc=%v, want %v (enter fails closed)", p.Location(), driftNetOutsideTile)
	}
	// Outside the cavern, login leaves the player alone.
	p.SetLocation(driftNetOutsideTile)
	s.driftNetLogin(p)
	if p.Location() != driftNetOutsideTile {
		t.Errorf("login outside: loc=%v, want %v", p.Location(), driftNetOutsideTile)
	}
}

// ---- Ceto (covered here; dialogue-thin) ----

func TestCetoConditions(t *testing.T) {
	tables, defs := loadRealTables(t)
	s := newShared(tables)
	s.tables.defs = defs
	p := newTestPlayer("ceto")
	cetoID := s.resolveNPCIDD("CETO")
	if cetoID <= 0 {
		t.Fatal("Ceto did not resolve")
	}
	if !s.cetoIsCeto(cetoID) || s.cetoIsCeto(0) {
		t.Error("cetoIsCeto mis-identifies Ceto")
	}
	// A fresh player has no levels and no numulites.
	conds := s.cetoConditions(p)
	if !conds["if does not have the level requirements to drift net fish:"] {
		t.Error("ceto condition: fresh player should fail the level gate")
	}
	if conds["if the player has 200 numulites:"] {
		t.Error("ceto condition: fresh player should not have 200 numulites")
	}
	// With levels and 200 numulites, the pay condition holds.
	setHunterLevel(p, 99)
	p.Skills().SetCurrentLevel(game.SkillFishing, 99, true)
	p.Skills().SetMaxLevel(game.SkillFishing, 99)
	numulite := s.resolveItemIDD("NUMULITE")
	// The test player's fake defs mark everything
	// unstackable, so 200 numulites would need 200 slots;
	// give this player stackable numulites instead.
	p.SetItemDefinitions(&fakeItemDefs{
		names:     map[int]string{numulite: "Numulite"},
		stackable: map[int]bool{numulite: true},
	})
	p.Inventory().Adds(numulite, 200)
	conds = s.cetoConditions(p)
	if !conds["if the player has the level requirements to drift net fish, and has enough numulites:"] {
		t.Error("ceto condition: levelled player with 200 numulites should pass the pay gate")
	}
	// The dialogue condition handler answers by lower-cased prose.
	ev := &plugins.NpcDialogueConditionEvent{}
	ev.NpcID = cetoID
	ev.Player = p
	ev.Text = "If the player has 200 numulites:"
	if got := s.cetoCondition(ev); got == nil || !*got {
		t.Error("cetoCondition did not answer the numulites prose")
	}
}
