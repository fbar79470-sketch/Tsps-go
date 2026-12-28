package smalls

import (
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// fakeBrokenIDs seeds idsByName so forms resolve without cache.
func fakeBrokenIDs(s *shared) {
	s.idsByName = map[string]int{
		"Fire cape": 6570, "Fire cape (broken)": 30001, "Fire cape (l)": 30002,
		"Infernal cape": 21295, "Infernal cape (l)": 30003,
		"Infernal cape (broken)": 30004, "Infernal cape (l) (broken)": 30005,
		"Infernal cape (l) (mangled)": 30006,
		"Trouver parchment":           30007, "Ancient staff": 4675,
		"Ancient sceptre": 30008, "Ancient sceptre (l)": 30009,
		"Ancient sceptre (broken)": 30010, "Ancient sceptre (l) (broken)": 30011,
		"Ancient sceptre (l) (mangled)": 30012,
	}
	s.brokenForms = nil
}

func TestBrokenFormsAndFees(t *testing.T) {
	s := &shared{rand: func() float64 { return 0 }}
	fakeBrokenIDs(s)
	if f := s.brokenLookup(6570); f == nil || f.form.kind != "unlocked" || f.form.brokenID != 30001 {
		t.Fatalf("fire cape form %+v", f)
	}
	if f := s.brokenLookup(30002); f == nil || f.form.kind != "unlocked" {
		t.Fatalf("legacy locked fire cape %+v", f)
	}
	if f := s.brokenLookup(30003); f == nil || f.form.kind != "locked" || f.form.mangledID != 30006 {
		t.Fatalf("infernal locked %+v", f)
	}
	if got := s.repairFee(30001); got != 150000 {
		t.Fatalf("fee %d", got)
	}
	if got := s.repairFee(30006); got != 500000 {
		t.Fatalf("mangled fee %d", got)
	}
	SetGEPriceOf(func(id int) int { return 1000 })
	defer SetGEPriceOf(nil)
	if got := s.repairFee(30010); got != 201000 {
		t.Fatalf("sceptre fee %d", got)
	}
	if formatCoins(150000) != "150,000" {
		t.Fatal("formatCoins")
	}
}

func TestPerduRepairLockUnlock(t *testing.T) {
	s := &shared{rand: func() float64 { return 0 }, emit: func(string, any) {}}
	fakeBrokenIDs(s)
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	give(p, 30001, 1)
	give(p, coinsID, 200000)
	if !s.repairSlot(p, slotID{findSlot(p, 30001), 30001}) {
		t.Fatal("repair failed")
	}
	if p.Inventory().GetAmount(6570) != 1 || p.Inventory().GetAmount(coinsID) != 50000 {
		t.Fatalf("after repair inv fire=%d coins=%d", p.Inventory().GetAmount(6570), p.Inventory().GetAmount(coinsID))
	}
	// lock infernal: need parchment + 500k (bank pays)
	give(p, 21295, 1)
	give(p, 30007, 1)
	bank := game.NewBank(p)
	bank.Adds(coinsID, 600000)
	p.SetBank(0, bank)
	if !s.lockSlot(p, slotID{findSlot(p, 21295), 21295}) {
		t.Fatal("lock failed")
	}
	if p.Inventory().GetAmount(30003) != 1 || bank.GetAmount(coinsID) != 100000 {
		t.Fatalf("locked=%d bank=%d", p.Inventory().GetAmount(30003), bank.GetAmount(coinsID))
	}
	s.unlockItem(p, findSlot(p, 30003), 30003)
	if p.Inventory().GetAmount(21295) != 1 || p.Inventory().GetAmount(30007) != 1 ||
		p.Inventory().GetAmount(coinsID) != 50000+475000 {
		t.Fatalf("unlock inv infernal=%d parchment=%d coins=%d",
			p.Inventory().GetAmount(21295), p.Inventory().GetAmount(30007), p.Inventory().GetAmount(coinsID))
	}
}

func TestEquippedLightIDs(t *testing.T) {
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	if instance.hasLightSource(p, -1) {
		t.Fatal("no light expected")
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(13139, 1))
	if !instance.hasLightSource(p, -1) {
		t.Fatal("Kandarin headgear should light")
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(-1, 0))
	p.Equipment().SetItem(game.WeaponSlot, game.NewItem(26824, 1))
	if !instance.hasLightSource(p, -1) {
		t.Fatal("abyssal lantern should light")
	}
}

func TestStoryStepsSlice(t *testing.T) {
	steps := []definition.DialogueStep{
		{Text: storyOption, HasSteps: true, Steps: []definition.DialogueStep{
			{Type: "line", Text: "before"},
			{Type: "message", Text: showText},
			{Type: "action", Text: storyAction},
		}},
	}
	got := storySteps(steps)
	if len(got) != 2 || got[0].Text != showText {
		t.Fatalf("storySteps %+v", got)
	}
}

func TestBoostMath(t *testing.T) {
	s := &shared{emit: func(name string, payload any) {
		// answer on-task true via typed event handled below
	}}
	p, _ := testPlayer(game.Location{X: 3200, Y: 3200})
	// no headwear, no target: no boost
	if got := s.boost("melee")(&p.Mobile, 60); got != 60 {
		t.Fatalf("unboosted %d", got)
	}
	_ = plugins.Plugin{}
}
