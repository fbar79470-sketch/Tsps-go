package sailing

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestKegFillAndGlass(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("kegger")
	boat, owned, hotspot := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, kegEmpty))
	loc := specLoc(t, s, boat, kegEmpty)
	tile := deckTileOf(boat, loc)
	inv := p.Inventory()
	inv.Add(game.NewItem(31812, 25), true) // noted whirlpool surprise
	event := &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: kegEmpty, ItemID: 31812, ItemSlot: 0, Location: tile,
	}
	s.useOnKeg(event)
	if !event.Handled {
		t.Fatal("pour not handled")
	}
	if owned.HotspotData[hotspot] != 3 {
		t.Fatalf("hotspot data = %v", owned.HotspotData)
	}
	specLoc(t, s, boat, 59694) // filled loc
	if session.varbits[varbitWhirlpool] != 1 {
		t.Fatal("whirlpool varbit not set")
	}
	if inv.GetAmount(31812) != 0 {
		t.Fatal("noted ale not consumed")
	}
	// Fill a beer glass from the keg.
	inv.Add(game.NewItem(beerGlass, 1), true)
	slot := -1
	for i, item := range inv.Items() {
		if item.ID() == beerGlass {
			slot = i
			break
		}
	}
	if slot < 0 {
		t.Fatal("beer glass not in inventory")
	}
	event = &plugins.ItemOnObjectEvent{
		Player: p, ObjectID: 59694, ItemID: beerGlass, ItemSlot: slot, Location: tile,
	}
	s.useOnKeg(event)
	if !event.Handled {
		t.Fatal("glass fill not handled")
	}
	if inv.Items()[slot].ID() != 31811 {
		t.Fatalf("slot item = %d, want whirlpool surprise glass", inv.Items()[slot].ID())
	}
	if !hasMessage(session, filledGlassText) {
		t.Fatalf("messages = %v", session.messages)
	}
}

func TestKegCheckAndEmpty(t *testing.T) {
	s, core, hub := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("checker")
	boat, owned, hotspot := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, kegEmpty))
	loc := specLoc(t, s, boat, kegEmpty)
	tile := deckTileOf(boat, loc)
	s.kegClick(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: kegEmpty, ClickType: 1, Location: tile,
	})
	if !p.GetDialogueManager().IsActive() {
		t.Fatal("Check did not open the keg box")
	}
	inv := p.Inventory()
	inv.Add(game.NewItem(31815, 25), true) // noted kraken ink stout
	s.useOnKeg(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: kegEmpty, ItemID: 31815, ItemSlot: 0, Location: tile,
	})
	if owned.HotspotData[hotspot] != 4 {
		t.Fatalf("hotspot data = %v", owned.HotspotData)
	}
	s.kegClick(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 59695, ClickType: 2, Location: tile,
	})
	prompts := hub.MultiChatboxPrompt()
	if _, _, ok := prompts.GetPending(p); !ok {
		t.Fatal("empty-keg prompt not pending")
	}
	if !prompts.HandleInterfaceActionClick(p, game.OptionsWidgetID, 1, 219) {
		t.Fatal("empty-keg prompt did not consume Yes")
	}
	if owned.HotspotData[hotspot] != 0 {
		t.Fatal("keg not emptied")
	}
	specLoc(t, s, boat, kegEmpty)
	if session.varbits[varbitWhirlpool] != 0 {
		t.Fatal("whirlpool varbit set for kraken ink stout")
	}
}

func TestKegFillFromInventoryAndTooFew(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, session := newSailingTestPlayer("inventoryfill")
	boat, owned, hotspot := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, kegEmpty))
	loc := specLoc(t, s, boat, kegEmpty)
	tile := deckTileOf(boat, loc)
	inv := p.Inventory()
	for i := range inv.Items() { // clear the starter kit
		inv.SetItem(i, game.NewItem(-1, 0))
	}
	inv.RefreshItems()
	inv.Add(game.NewItem(31824, 10), true) // noted horizon's lure, too few
	s.useOnKeg(&plugins.ItemOnObjectEvent{
		Player: p, ObjectID: kegEmpty, ItemID: 31824, ItemSlot: 0, Location: tile,
	})
	if !hasMessage(session, tooFewText) {
		t.Fatalf("messages = %v", session.messages)
	}
	if len(owned.HotspotData) > hotspot && owned.HotspotData[hotspot] != 0 {
		t.Fatal("keg filled with too few ale")
	}
	for i := range inv.Items() { // make room for 25 glasses
		inv.SetItem(i, game.NewItem(-1, 0))
	}
	inv.RefreshItems()
	inv.Add(game.NewItem(31823, 25), true) // unnoted horizon's lure
	s.kegClick(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: kegEmpty, ClickType: 2, Location: tile,
	})
	if len(owned.HotspotData) <= hotspot || owned.HotspotData[hotspot] != 7 {
		t.Fatalf("hotspot data = %v, want horizon's lure", owned.HotspotData)
	}
}

func TestHorizonsLureXP(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	p, _ := newSailingTestPlayer("lured")
	boat, owned, hotspot := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, kegEmpty))
	loc := specLoc(t, s, boat, kegEmpty)
	lure, _ := aleByData(7)
	s.setKegContents(p, boat, owned, hotspot, loc, &lure)
	event := &plugins.CanGainExperienceEvent{Player: p, Skill: game.SkillSailing, Multiplier: 1}
	s.horizonsLure(event)
	if event.Multiplier != horizonsLureXP {
		t.Fatalf("multiplier = %v", event.Multiplier)
	}
	other := &plugins.CanGainExperienceEvent{Player: p, Skill: game.SkillMagic, Multiplier: 1}
	s.horizonsLure(other)
	if other.Multiplier != 1 {
		t.Fatal("lure boosted a non-Sailing gain")
	}
	ashore, _ := newSailingTestPlayer("ashore")
	event = &plugins.CanGainExperienceEvent{Player: ashore, Skill: game.SkillSailing, Multiplier: 1}
	s.horizonsLure(event)
	if event.Multiplier != 1 {
		t.Fatal("lure boosted an ashore player")
	}
}

func TestKegCrewStatAndCannonBonus(t *testing.T) {
	s, core, _ := newSailingTestWorld(t)
	owned := &game.OwnedBoat{HotspotData: []int{3}}
	if got := s.kegCrewStat(owned, 1, 1); got != 2 {
		t.Fatalf("deckhandiness = %d", got)
	}
	if got := s.kegCrewStat(owned, 1, 2); got != 1 {
		t.Fatalf("untouched stat = %d", got)
	}
	if got := s.kegCrewStat(owned, 3, 3); got != 3 {
		t.Fatalf("helmsmanship = %d", got)
	}
	p, _ := newSailingTestPlayer("gunner")
	boat, kegged, hotspot := buildFacilityBoat(t, s, core, p, facilityRowByLoc(t, s, kegEmpty))
	if got := s.cannonMaxHitBonus(p); got != 0 {
		t.Fatalf("cannon bonus with empty keg = %d", got)
	}
	loc := specLoc(t, s, boat, kegEmpty)
	bitter, _ := aleByData(5)
	s.setKegContents(p, boat, kegged, hotspot, loc, &bitter)
	if got := s.cannonMaxHitBonus(p); got != 1 {
		t.Fatalf("cannon bonus with perildance bitter = %d", got)
	}
}
