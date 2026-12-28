package equipmentstats

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeSender implements SessionPort + the plugin sender surface.
type fakeSender struct {
	open     bool
	varbits  [][2]int
	varbit   map[int]int
	scripts  []int
	mounts   [][3]int
	strings  map[int]string
	removals int
}

func newFakeSender() *fakeSender {
	return &fakeSender{open: true, varbit: map[int]int{}, strings: map[int]string{}}
}
func (s *fakeSender) SendPacket([]byte)                 {}
func (s *fakeSender) SendRunEnergy(int, bool, int, int) {}
func (s *fakeSender) SendDestination(int, int)          {}
func (s *fakeSender) SendVarp(int, int)                 {}
func (s *fakeSender) FlushTick(int64) error             { return nil }
func (s *fakeSender) Close(int, string)                 { s.open = false }
func (s *fakeSender) IsOpen() bool                      { return s.open }
func (s *fakeSender) GetVarbit(id int) int              { return s.varbit[id] }
func (s *fakeSender) SendInterfaceRemoval()             { s.removals++ }
func (s *fakeSender) SendString(text string, uid int)   { s.strings[uid] = text }
func (s *fakeSender) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}
func (s *fakeSender) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, [2]int{id, value})
	s.varbit[id] = value
}
func (s *fakeSender) SendSubInterface(target, group, typ int) {
	s.mounts = append(s.mounts, [3]int{target, group, typ})
}

// fixtureDefs is the item-definition source: names, bonuses,
// weights, weapon speed, examine.
type fixtureDefs struct {
	names   map[int]string
	bonuses map[int][]float64
	weights map[int]int
	speeds  map[int]int
}

func (d fixtureDefs) IsStackable(int) bool          { return false }
func (d fixtureDefs) IsNoted(int) bool              { return false }
func (d fixtureDefs) WeightGrams(id int) int        { return d.weights[id] }
func (d fixtureDefs) EquipmentSlot(int) int         { return -1 }
func (d fixtureDefs) IsDoubleHanded(int) bool       { return false }
func (d fixtureDefs) Requirements(int) []int        { return nil }
func (d fixtureDefs) CombatRequirement(int) int     { return 0 }
func (d fixtureDefs) IsTradeable(int) bool          { return true }
func (d fixtureDefs) IsSellable(int) bool           { return true }
func (d fixtureDefs) IsDropable(int) bool           { return true }
func (d fixtureDefs) UnNote(id int) int             { return id }
func (d fixtureDefs) PlaceholderID(int) int         { return -1 }
func (d fixtureDefs) DeathComponents(int) []int     { return nil }
func (d fixtureDefs) StandAnim(int) int             { return -1 }
func (d fixtureDefs) WalkAnim(int) int              { return -1 }
func (d fixtureDefs) RunAnim(int) int               { return -1 }
func (d fixtureDefs) InventoryActions(int) []string { return nil }
func (d fixtureDefs) GroundActions(int) []string    { return nil }
func (d fixtureDefs) ShiftClickIndex(int) int       { return -1 }
func (d fixtureDefs) ItemName(id int) string        { return d.names[id] }
func (d fixtureDefs) ItemExamine(id int) string     { return "Examine " + d.names[id] }
func (d fixtureDefs) ItemValue(int) int             { return 0 }
func (d fixtureDefs) ItemBloodMoneyValue(int) int   { return 0 }
func (d fixtureDefs) ItemHasGrandExchangeValue(int) bool {
	return false
}
func (d fixtureDefs) ItemGrandExchangeValue(int) int { return 0 }
func (d fixtureDefs) ItemHighAlchValue(int) int      { return 0 }
func (d fixtureDefs) ItemHasHighAlchValue(int) bool  { return false }
func (d fixtureDefs) ItemLowAlchValue(int) int       { return 0 }
func (d fixtureDefs) ItemHasLowAlchValue(int) bool   { return false }
func (d fixtureDefs) ItemBonuses(id int) []float64   { return d.bonuses[id] }
func (d fixtureDefs) WeaponAttackSpeed(id int) int   { return d.speeds[id] }
func (d fixtureDefs) WeaponAttackRange(int) int      { return 1 }
func (d fixtureDefs) WeaponInterfaceName(int) string { return "" }
func (d fixtureDefs) WeaponAttackAnim(int, string) int {
	return -1
}
func (d fixtureDefs) WeaponBlockAnim(int) int { return 424 }

const (
	testWeaponID = 9001
	testAmuletID = 10588 // Salve amulet (ei): +20% undead, melee only
	testHelmID   = 9002
)

func newTestPlayer() (*game.Player, *fakeSender) {
	p := game.NewPlayer("testplayer", game.Location{X: 3200, Y: 3200, Z: 0})
	sess := newFakeSender()
	p.Session = sess
	p.SetItemDefinitions(fixtureDefs{
		names: map[int]string{
			testWeaponID: "Test sword",
			testAmuletID: "Salve amulet (ei)",
			testHelmID:   "Slayer helmet (i)",
		},
		bonuses: map[int][]float64{
			// stab/slash/crush/magic/range atk, same def,
			// melee str, ranged str, magic dmg %, prayer.
			testWeaponID: {10, 20, -5, 0, 0, 1, 2, 3, 4, 5, 30, 0, 2.5, 4},
			testHelmID:   {0, 0, 0, 0, 0, 10, 10, 10, 10, 10, 0, 0, 0, 0},
		},
		weights: map[int]int{testWeaponID: 2500, testHelmID: 1200},
		speeds:  map[int]int{testWeaponID: 5},
	})
	p.Equipment().Set(game.WeaponSlot, game.NewItem(testWeaponID, 1))
	p.Equipment().Set(game.AmuletSlot, game.NewItem(testAmuletID, 1))
	p.Equipment().Set(game.HeadSlot, game.NewItem(testHelmID, 1))
	return p, sess
}

func TestOpenMountsAndRendersStats(t *testing.T) {
	p, sess := newTestPlayer()
	if !open(p) {
		t.Fatal("open returned false")
	}
	if p.GetInterfaceId() != interfaceID {
		t.Fatalf("interfaceId = %d, want %d", p.GetInterfaceId(), interfaceID)
	}
	if len(sess.mounts) != 1 || sess.mounts[0] != [3]int{mainModalTargetUID, interfaceID, 0} {
		t.Fatalf("mounts = %v, want tracked 84 at 161:16 type 0", sess.mounts)
	}
	if sess.varbit[busyVarbit] != 1 {
		t.Errorf("varbit 12393 = %d, want 1", sess.varbit[busyVarbit])
	}
	if len(sess.scripts) != 1 || sess.scripts[0] != sideButtonSwitchScript {
		t.Errorf("scripts = %v, want [915]", sess.scripts)
	}
	want := map[int]string{
		component(24): "Stab: +10",
		component(25): "Slash: +20",
		component(26): "Crush: -5",
		component(30): "Stab: +11", // weapon 1 + helm 10
		component(36): "Melee STR: +30",
		component(38): "Magic DMG: +2.5%",
		component(39): "Prayer: +4",
		component(41): "Undead: +20% (melee)",
		component(42): "Slayer: +16.7% melee, +15% ranged/magic, off task",
		component(50): "3 kg", // 2500g + 1200g, truncated
		component(52): "Base: 3.0s",
		component(53): "Actual: 3.0s",
	}
	for uid, text := range want {
		if sess.strings[uid] != text {
			t.Errorf("string %d = %q, want %q", uid, sess.strings[uid], text)
		}
	}
}

func TestOpenWhileBusyRemovesFirst(t *testing.T) {
	p, sess := newTestPlayer()
	p.SetInterfaceId(12) // bank open: busy
	open(p)
	if sess.removals != 1 {
		t.Fatalf("removals = %d, want 1 before mount", sess.removals)
	}
	if p.GetInterfaceId() != interfaceID {
		t.Fatalf("interfaceId = %d, want %d", p.GetInterfaceId(), interfaceID)
	}
}

func TestSlotClickUnequipsAndExamines(t *testing.T) {
	p, _ := newTestPlayer()
	open(p)
	weaponButton := (interfaceID << 16) | 13
	// Examine (action 10) keeps the item worn.
	if !handleItemAction(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: weaponButton, Action: 10}) {
		t.Fatal("examine not handled")
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() != testWeaponID {
		t.Fatal("examine unequipped the weapon")
	}
	// Unequip (action 1) moves it to the inventory.
	if !handleItemAction(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: weaponButton, Action: 1}) {
		t.Fatal("unequip not handled")
	}
	if p.Equipment().ItemAt(game.WeaponSlot).ID() > 0 {
		t.Fatal("weapon still worn after unequip click")
	}
	found := false
	for _, item := range p.Inventory().Items() {
		if item.ID() == testWeaponID {
			found = true
		}
	}
	if !found {
		t.Fatal("weapon not in inventory after unequip")
	}
	// Empty slot click is handled, unknown component is not.
	if !handleItemAction(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: weaponButton, Action: 1}) {
		t.Fatal("empty slot click not handled")
	}
	if handleItemAction(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: (interfaceID << 16) | 99, Action: 1}) {
		t.Fatal("unknown component handled")
	}
	// Closed screen: clicks fall through.
	p.SetInterfaceId(-1)
	if handleItemAction(&plugins.InterfaceActionClickEvent{Player: p, ButtonID: weaponButton, Action: 1}) {
		t.Fatal("slot click handled while screen closed")
	}
}

func TestEquipmentChangedRefreshesWhileOpen(t *testing.T) {
	p, sess := newTestPlayer()
	open(p)
	p.Equipment().Set(game.WeaponSlot, game.NewItem(-1, 0))
	onEquipmentChanged(&game.EquipmentChangedEvent{Player: p})
	if got := sess.strings[component(25)]; got != "Slash: +0" {
		t.Fatalf("slash after unequip = %q, want Slash: +0", got)
	}
	if got := sess.strings[component(52)]; got != "Base: 2.4s" {
		t.Fatalf("base speed unarmed = %q, want Base: 2.4s", got)
	}
}

func TestDataSetTextsAndFormatTargetBonus(t *testing.T) {
	p, _ := newTestPlayer()
	defs := fixtureDefs{names: map[int]string{
		9101: "Virtus mask", 9102: "Virtus robe top", 9103: "Virtus robe bottom",
	}}
	p.SetItemDefinitions(defs)
	p.Equipment().Set(game.HeadSlot, game.NewItem(9101, 1))
	p.Equipment().Set(game.BodySlot, game.NewItem(9102, 1))
	p.Equipment().Set(game.LegSlot, game.NewItem(9103, 1))
	req := &game.EquipmentEffectsRequest{Player: p, SlotWeights: map[int]float64{}}
	addDataSetTexts(req)
	if len(req.SetTexts) != 1 || req.SetTexts[0] != 29 {
		t.Fatalf("setTexts = %v, want [29] (Virtus)", req.SetTexts)
	}
	// Partial set reports nothing.
	p.Equipment().Set(game.LegSlot, game.NewItem(-1, 0))
	req = &game.EquipmentEffectsRequest{Player: p, SlotWeights: map[int]float64{}}
	addDataSetTexts(req)
	if len(req.SetTexts) != 0 {
		t.Fatalf("partial setTexts = %v, want none", req.SetTexts)
	}

	if got := formatTargetBonus(nil); got != "+0%" {
		t.Errorf("nil bonus = %q", got)
	}
	salve := salveAmulets[4081]
	if got := formatTargetBonus(&salve); got != "+16.7% (melee)" {
		t.Errorf("salve = %q", got)
	}
	if !strings.Contains(formatMagicDamage(-1.5), "-1.5%") {
		t.Errorf("negative magic damage = %q", formatMagicDamage(-1.5))
	}
}
