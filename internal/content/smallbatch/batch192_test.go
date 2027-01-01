package smallbatch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
)

func pinRand192(t *testing.T, value float64) {
	t.Helper()
	previous := randFloat192
	randFloat192 = func() float64 { return value }
	t.Cleanup(func() { randFloat192 = previous })
}

func TestAltarsSpellbookLocks192(t *testing.T) {
	p, _ := testPlayer()
	if refusal := spellbookRefusal192(p, game.SpellbookAncient); refusal == "" {
		t.Fatal("ancient unlocked without Desert Treasure")
	}
	if refusal := spellbookRefusal192(p, game.SpellbookLunar); refusal == "" {
		t.Fatal("lunar unlocked without Lunar Diplomacy")
	}
	// Arceuus asks arceuus:is-spellbook-unlocked; no answerer
	// registered in this package test, so it stays locked.
	if refusal := spellbookRefusal192(p, game.SpellbookArceuus); refusal == "" {
		t.Fatal("arceuus unlocked without Tyss answer")
	}
	if refusal := spellbookRefusal192(p, game.SpellbookNormal); refusal != "" {
		t.Fatalf("standard refused: %q", refusal)
	}
}

func TestEventScheduler192(t *testing.T) {
	if len(eventDefs192) == 0 {
		t.Fatal("no event windows")
	}
	for key, def := range eventDefs192 {
		for _, window := range def.windows {
			if key == "" || window.end.Before(window.start) {
				t.Fatalf("bad window %s %+v", key, window)
			}
		}
	}
	p, _ := testPlayer()
	if completions := completions192(p); len(completions) != 0 {
		t.Fatalf("completions = %v", completions)
	}
}

func TestSeasonalRares192(t *testing.T) {
	if len(rareRows192) != 14 {
		t.Fatalf("rare rows = %d, want 14", len(rareRows192))
	}
	p, _ := testPlayer()
	previous := rares192.storeFile
	rares192.storeFile = filepath.Join(t.TempDir(), "rares.json")
	t.Cleanup(func() { rares192.storeFile = previous })
	loadRares192()
	if _, err := os.Stat(rares192.storeFile); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if remaining := rareRemaining192(p, rareRows192[0]); remaining < 0 {
		t.Fatalf("remaining = %d", remaining)
	}
}

func TestDormantNpcs192(t *testing.T) {
	family, awake := dormantFamilyOf192(101)
	if family == nil || awake != 100 {
		t.Fatalf("rock crab family = %+v awake %d", family, awake)
	}
	if family, _ := dormantFamilyOf192(999999); family != nil {
		t.Fatal("unknown dormant family")
	}
}

func TestTindelOutcomes192(t *testing.T) {
	pinRand192(t, 0)
	if id, coins, nothing := tindelOutcome192("sword", 0); id != 1279 || coins != 0 || nothing {
		t.Fatalf("sword roll 0 = %d/%d/%v", id, coins, nothing)
	}
	if _, coins, nothing := tindelOutcome192("sword", 98); coins != 1500 || nothing {
		t.Fatalf("sword roll 98 coins = %d nothing %v", coins, nothing)
	}
	if _, _, nothing := tindelOutcome192("scimitar", 99); !nothing {
		t.Fatal("scimitar roll 99 should be nothing")
	}
	p, _ := testPlayer()
	p.Inventory().Adds(686, 1)
	p.Inventory().Adds(995, 100)
	ok, _ := identifyTindel192(p, 686)
	if !ok || p.Inventory().Contains(686) || !p.Inventory().Contains(1279) {
		t.Fatalf("identify failed ok=%v inv=%v", ok, p.Inventory().GetValidItems())
	}
}

func TestOpenableAndOrnamentData192(t *testing.T) {
	if len(openablePacks192) == 0 || len(openableLoot192) == 0 {
		t.Fatal("openable tables empty")
	}
	if len(ornamentRows192) < 200 {
		t.Fatalf("ornament rows = %d", len(ornamentRows192))
	}
	for _, row := range ornamentRows192 {
		if row.base <= 0 || row.result <= 0 {
			t.Fatalf("bad ornament row %+v", row)
		}
	}
}

func TestSteelKeyRing192(t *testing.T) {
	if len(steelKeys192) != 13 {
		t.Fatalf("steel keys = %d, want 13", len(steelKeys192))
	}
}

func TestMasterScrollBook192(t *testing.T) {
	if len(scrollKeys192) != 20 {
		t.Fatalf("scroll keys = %d", len(scrollKeys192))
	}
	p, _ := testPlayer()
	setScrollCount192(p, "nardah", 5)
	if got := scrollCount192(p, "nardah"); got != 5 {
		t.Fatalf("nardah count = %d", got)
	}
	setScrollCount192(p, "nardah", 5000)
	if got := scrollCount192(p, "nardah"); got != 1000 {
		t.Fatalf("nardah capped = %d", got)
	}
	setScrollDefault192(p, 3)
	if got := scrollDefault192(p); got != 3 {
		t.Fatalf("default = %d", got)
	}
}

func TestTransformationRings192(t *testing.T) {
	if len(transformRings192["Ring of 3rd Age"].choices) != 24 {
		t.Fatal("3rd age choices wrong")
	}
	if len(transformRings192["Easter ring"].npcs) != 5 {
		t.Fatal("easter colours wrong")
	}
}

func TestRingOfShadows192(t *testing.T) {
	p, _ := testPlayer()
	if !shadowUnlocked192(p, 0) {
		t.Fatal("ancient vault locked")
	}
	if shadowUnlocked192(p, 1) {
		t.Fatal("ghorrock unlocked without tablet")
	}
	p.SetAttribute("ring-of-shadows:unlocked", 1<<1)
	if !shadowUnlocked192(p, 1) {
		t.Fatal("ghorrock still locked")
	}
	item := game.NewItem(ringOfShadowsID192, 1)
	setMetaInt188(&item, ringOfShadowsMeta192, 7)
	if got := shadowCharges192(item); got != 7 {
		t.Fatalf("charges = %d", got)
	}
}

func TestAncientRingCrafting192(t *testing.T) {
	if len(ancientRings192) != 4 {
		t.Fatal("ancient ring recipes wrong")
	}
	if name := itemNameKey192(28295); name != "Berserker icon" {
		t.Fatalf("icon name = %q", name)
	}
}

func TestCircletProtect192(t *testing.T) {
	p, _ := testPlayer()
	item := game.NewItem(circletCharged192, 1)
	setMetaInt188(&item, circletMeta192, 2)
	p.Equipment().Set(game.HeadSlot, item)
	type request struct {
		Player    *game.Player
		Protected bool
	}
	req := &request{Player: p}
	player, setProtected := protectFields192(req)
	if player != p {
		t.Fatal("protectFields player wrong")
	}
	setProtected()
	if !req.Protected {
		t.Fatal("protectFields did not set Protected")
	}
	if got := circletCharges192(p.Equipment().ItemAt(game.HeadSlot)); got != 2 {
		t.Fatalf("circlet charges = %d", got)
	}
}

func TestElementalTomes192(t *testing.T) {
	p, _ := testPlayer()
	tome, ok := tomeFor192(20714)
	if !ok || tome.element != "fire" {
		t.Fatalf("fire tome = %+v %v", tome, ok)
	}
	p.Inventory().Adds(20716, 1)
	p.Inventory().Adds(20718, 3)
	slot := p.Inventory().GetSlotForItemID(20716)
	state := tomeState192{Charges: 40, PageID: 20718}
	setTomeState192(p, slot, false, tome, state)
	if got := tomeStateOf192(p.Inventory().ItemAt(slot)); got.Charges != 40 {
		t.Fatalf("tome state = %+v", got)
	}
	if p.Inventory().ItemAt(slot).ID() != 20714 {
		t.Fatal("tome not charged form")
	}
}

func TestBoltPouch192(t *testing.T) {
	p, _ := testPlayer()
	slots := [4]*boltSlot192{{ID: 9144, Amount: 10}, nil, nil, nil}
	setBoltSlots192(p, slots)
	got := boltSlots192(p)
	if got[0] == nil || got[0].Amount != 10 || got[1] != nil {
		t.Fatalf("bolt slots = %+v", got)
	}
	if boltCap192(9419) != 1 || boltCap192(9144) != 10000 {
		t.Fatal("bolt caps wrong")
	}
}

func TestChargeWeapons192(t *testing.T) {
	p, _ := testPlayer()
	// Venator charge/uncharge round trip.
	p.Inventory().Adds(27612, 1)
	p.Inventory().Adds(27616, 10)
	slot := p.Inventory().GetSlotForItemID(27612)
	venator192.chargeAll(p, slot)
	if got := venator192.charges(p.Inventory().ItemAt(slot)); got != 10 {
		t.Fatalf("venator charges = %d", got)
	}
	if p.Inventory().ItemAt(slot).ID() != 27610 {
		t.Fatal("venator not charged form")
	}
	venator192.uncharge(p, slot)
	if p.Inventory().GetAmount(27616) != 10 {
		t.Fatal("venator refund wrong")
	}
	// Powered staff max hits.
	p.Skills().SetCurrentLevels(game.SkillMagic, 99)
	if got := sanguinestiMaxHit192(p); got != 33 {
		t.Fatalf("sanguinesti max = %d", got)
	}
	if got := warpedMaxHit192(p); got != (8*99+96)/37 {
		t.Fatalf("warped max = %d", got)
	}
	if !strings.Contains(zoryas192.display, "Zorya") {
		t.Fatal("zorya display wrong")
	}
}

func TestBounceDistance192(t *testing.T) {
	p, _ := testPlayer()
	other, _ := testPlayer()
	other.Location()
	// Same tile distance 0 via locations: move other player.
	other.SetLocation(game.Location{X: 3202, Y: 3200})
	if got := bounceDistance192(&p.Mobile, &other.Mobile); got != 2 {
		t.Fatalf("bounce distance = %d, want 2", got)
	}
}
