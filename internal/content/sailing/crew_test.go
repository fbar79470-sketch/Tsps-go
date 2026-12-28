package sailing

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// crewTestWorld is a fresh crew state over the real tables.
func crewTestWorld(t *testing.T) (*shared, *game.Sailing, *plugins.Hub) {
	t.Helper()
	s, core, hub := newSailingTestWorld(t)
	s.crewState = &crewState{}
	s.crewState.init()
	return s, core, hub
}

func crewTestVariant(t *testing.T, s *shared, p *game.Player, npcID int) string {
	t.Helper()
	choice := s.crewDialogueVariant(&plugins.NpcDialogueContext{Player: p, NpcID: npcID})
	if choice == nil {
		return ""
	}
	return choice.Variant
}

func crewTestCondition(t *testing.T, s *shared, p *game.Player, npcID int, text string) *bool {
	t.Helper()
	return s.crewDialogueCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: npcID},
		Text:               text,
	})
}

func TestCrewDialogueVariants(t *testing.T) {
	s, _, _ := crewTestWorld(t)
	p, _ := newSailingTestPlayer("recruiter")

	// Jim at Port Sarim (world form 15253): the standard
	// dialogue, then the subsequent one once met.
	if got := crewTestVariant(t, s, p, 15253); got != "standard-dialogue-at-port-sarim" {
		t.Fatalf("Jim variant = %q, want standard-dialogue-at-port-sarim", got)
	}
	s.crewSetMet(p, 1)
	if got := crewTestVariant(t, s, p, 15253); got != "standard-dialogue-at-port-sarim-subsequent-dialogue-at-port-sarim" {
		t.Fatalf("Jim met variant = %q, want the subsequent dialogue", got)
	}

	// The registrar before Pandemonium (fail closed).
	if got := crewTestVariant(t, s, p, 15245); got != "before-completing-pandemonium" {
		t.Fatalf("registrar variant = %q, want before-completing-pandemonium", got)
	}

	// Jenkins (world 15341) hears only with Ghostspeak.
	if got := crewTestVariant(t, s, p, 15341); got != "initial-dialogue-without-ghostspeak" {
		t.Fatalf("Jenkins variant = %q, want initial-dialogue-without-ghostspeak", got)
	}
	p.Equipment().Set(game.AmuletSlot, game.NewItem(552, 1))
	if got := crewTestVariant(t, s, p, 15341); got != "initial-dialogue-with-ghostspeak" {
		t.Fatalf("Jenkins ghostspeak variant = %q, want initial-dialogue-with-ghostspeak", got)
	}

	// The 40 Sailing condition follows the player's level.
	p.Skills().SetCurrentLevel(game.SkillSailing, 50, true)
	p.Skills().SetMaxLevel(game.SkillSailing, 50)
	if answer := crewTestCondition(t, s, p, 15253, "If the player has 40 Sailing:"); answer == nil || !*answer {
		t.Fatalf("40 Sailing at 50 = %v, want true", answer)
	}
	p.Skills().SetCurrentLevel(game.SkillSailing, 30, true)
	p.Skills().SetMaxLevel(game.SkillSailing, 30)
	if answer := crewTestCondition(t, s, p, 15253, "If the player has 40 Sailing:"); answer == nil || *answer {
		t.Fatalf("40 Sailing at 30 = %v, want false", answer)
	}
	// The ghostspeak condition follows the amulet.
	if answer := crewTestCondition(t, s, p, 15341, "If wearing a ghostspeak amulet:"); answer == nil || !*answer {
		t.Fatalf("ghostspeak condition = %v, want true", answer)
	}
}

// crewTestAboard boards a skiff with Jim aboard as a member.
func crewTestAboard(t *testing.T, s *shared, core *game.Sailing, p *game.Player) (*game.Boat, *game.OwnedBoat, *crewMember) {
	t.Helper()
	p.Skills().SetCurrentLevel(game.SkillSailing, 99, true)
	p.Skills().SetMaxLevel(game.SkillSailing, 99)
	if _, ok := core.GiveBoat(p, "skiff", "the_pandemonium", s.randomBoatName()); !ok {
		t.Fatal("GiveBoat refused")
	}
	if refusal := core.Board(p, "the_pandemonium", nil); refusal != "" {
		t.Fatalf("Board refused: %s", refusal)
	}
	boat := core.InstanceAboard(p)
	owned := core.ActiveBoat(p)
	if boat == nil || owned == nil {
		t.Fatal("not aboard after Board")
	}
	jim := s.crewByID(1)
	if jim == nil {
		t.Fatal("Jim missing from tables")
	}
	if slot := s.crewRecruit(p, jim, true); slot != 0 {
		t.Fatalf("crewRecruit slot = %d, want 0", slot)
	}
	npc := game.NewNPC(s.crewShipNPC(jim), game.Location{X: boat.DeckBaseX() + 2, Y: boat.DeckBaseY() + 2, Z: 0})
	member := &crewMember{slot: 0, crew: jim, npc: npc}
	s.crewSetAboard(boat, []*crewMember{member})
	return boat, owned, member
}

func TestCrewAssignmentViaPanelClicks(t *testing.T) {
	s, core, _ := crewTestWorld(t)
	p, session := newSailingTestPlayer("captain")
	boat, owned, member := crewTestAboard(t, s, core, p)

	// The helm row's crew button opens the picker.
	s.crewOpenPicker(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: sidepanelGroup, ChildID: sidepanelFacilitiesChild,
		Slot: crewRowHelm*crewRowButtons + crewRowCrewButton, HasSlot: true,
	})
	if session.varbits[varbitCrewAssignation] != 1 || session.varbits[varbitCrewAssignationFac] != crewRowHelm {
		t.Fatalf("picker varbits = %d/%d, want 1/%d",
			session.varbits[varbitCrewAssignation], session.varbits[varbitCrewAssignationFac], crewRowHelm)
	}

	// Picking slot 1 orders Jim to the helm: claimed at once.
	s.crewPickCrewmate(&plugins.InterfaceActionClickEvent{
		Player: p, GroupID: sidepanelGroup, ChildID: crewPickerChild, Slot: 1, HasSlot: true,
	})
	want := s.crewHelmJob(owned).position
	if member.position != want {
		t.Fatalf("member position = %d, want helm position %d", member.position, want)
	}
	if boat.HelmCrew != &member.npc.Mobile {
		t.Fatal("boat.HelmCrew is not Jim after the helm order")
	}
	if saved := s.crewStateOf(p); saved.positions[0] != want {
		t.Fatalf("saved position = %d, want %d", saved.positions[0], want)
	}
	if session.varbits[varbitCrewAssignation] != 0 {
		t.Fatal("picker stayed open after the pick")
	}

	// A stat the crewmate lacks refuses the order.
	before := len(session.messages)
	s.crewOrder(p, boat, owned, member, crewJobSpec{
		position:    crewPositionHotspot0,
		requirement: crewRequirement{stat: crewStatHelmsmanship, level: 99, ok: true},
	})
	found := false
	for _, message := range session.messages[before:] {
		if strings.Contains(message, "requires 99 Helmsmanship") {
			found = true
		}
	}
	if !found {
		t.Fatalf("stat refusal missing from %v", session.messages[before:])
	}
	if member.position != want {
		t.Fatal("refused order moved the crewmate")
	}
}

func TestCrewJobXPTick(t *testing.T) {
	s, core, _ := crewTestWorld(t)
	p, _ := newSailingTestPlayer("trimmer")
	_, owned, member := crewTestAboard(t, s, core, p)

	// A trim pays the helmsman their share of the XP.
	stat := s.crewStatOf(owned, member.crew, crewStatHelmsmanship)
	if stat < 1 || stat >= len(crewTrimXPShare) {
		t.Fatalf("Jim's Helmsmanship = %d, want a sharing stat", stat)
	}
	before := p.Skills().Experience(game.SkillSailing)
	s.crewTrimmed(crewTrimEvent{Player: p, NPC: member.npc, XP: 100})
	gained := p.Skills().Experience(game.SkillSailing) - before
	want := int(math.Floor(100*crewTrimXPShare[stat] + 1e-6))
	if gained != want {
		t.Fatalf("trim XP gained = %d, want %d (share %v)", gained, want, crewTrimXPShare[stat])
	}

	// The salvage success chance interpolates low..high
	// over levels 1..99 (Salvaging.Sailing.js).
	if got := crewSuccessChance(10, 200, 1); got != float64(11)/256 {
		t.Fatalf("chance at 1 = %v, want 11/256", got)
	}
	if got := crewSuccessChance(10, 200, 99); got != float64(201)/256 {
		t.Fatalf("chance at 99 = %v, want 201/256", got)
	}
}

func TestCrewBankCargoQuietGate(t *testing.T) {
	tables, _ := loadRealTables(t)
	plugin.tables = tables
	plugin.members = true
	plugin.crewState = &crewState{}
	plugin.crewState.init()
	var quietSeen []bool
	gate := plugins.Plugin{
		Name: "crew-test-bank-gate",
		Register: func(api *plugins.Api) {
			api.OnCanBankItem(func(event *plugins.CanBankItemEvent) {
				quietSeen = append(quietSeen, event.Quiet)
				if event.Item.ID() == 995 {
					event.Allow = plugins.BoolPtr(false)
				}
			})
		},
	}
	hub := plugins.NewHub([]plugins.Plugin{Plugin, gate}, plugins.HubOptions{MembersWorld: true})
	manager := game.NewBoatManager(nil)
	core := game.NewSailing(manager, game.Location{X: 3070, Y: 2987, Z: 0})
	core.SetEmit(hub.EmitCustomEvent)
	hub.SetSailing(core)
	RegisterContent(core)
	hub.Load()
	plugin.tasks = game.NewTaskManager()
	s := plugin

	p, _ := newSailingTestPlayer("banker")
	boat := &game.OwnedBoat{Cargo: []*game.CargoSlot{
		{ID: 995, Amount: 100}, // refused by the gate
		{ID: 1931, Amount: 5},  // allowed
	}}
	fitted, kept := s.crewMoveToBank(p, boat)
	if kept != 1 {
		t.Fatalf("kept = %d, want 1 (the refused slot)", kept)
	}
	if !fitted {
		t.Fatal("fitted = false, want true (everything bankable fit)")
	}
	if boat.Cargo[0] == nil || boat.Cargo[0].Amount != 100 {
		t.Fatalf("refused cargo moved: %+v", boat.Cargo[0])
	}
	if boat.Cargo[1] != nil {
		t.Fatalf("allowed cargo stayed: %+v", boat.Cargo[1])
	}
	found := false
	for tab := 0; tab < 10; tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(1931) == 5 {
			found = true
		}
	}
	if !found {
		t.Fatal("allowed cargo did not reach the bank")
	}
	for _, quiet := range quietSeen {
		if !quiet {
			t.Fatal("bank-cargo queried the gate without the quiet flag")
		}
	}
	if len(quietSeen) == 0 {
		t.Fatal("bank-cargo never queried the gate")
	}
}

func TestCrewPersistenceRoundTrip(t *testing.T) {
	s, _, _ := crewTestWorld(t)
	p, _ := newSailingTestPlayer("saver")
	p.Skills().SetCurrentLevel(game.SkillSailing, 99, true)
	p.Skills().SetMaxLevel(game.SkillSailing, 99)

	s.crewSetMet(p, 1)
	s.crewSetMet(p, 10)
	jim := s.crewByID(1)
	if slot := s.crewRecruit(p, jim, true); slot != 0 {
		t.Fatalf("crewRecruit slot = %d, want 0", slot)
	}
	s.crewUpdate(p, true, func(saved *crewSaved) {
		saved.positions[0] = crewPositionHelmAndSails
		saved.onDock = true
	})
	want := s.crewStateOf(p)

	// Through JSON, as a save file would carry it.
	raw, err := json.Marshal(p.GetAttribute(crewAttribute))
	if err != nil {
		t.Fatalf("marshal crew attribute: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal crew attribute: %v", err)
	}
	other, _ := newSailingTestPlayer("loader")
	other.SetAttribute(crewAttribute, decoded)
	got := s.crewStateOf(other)

	if len(got.met) != len(want.met) || len(got.recruited) != len(want.recruited) {
		t.Fatalf("met/recruited = %v/%v, want %v/%v", got.met, got.recruited, want.met, want.recruited)
	}
	for i := range want.met {
		if got.met[i] != want.met[i] {
			t.Fatalf("met[%d] = %d, want %d", i, got.met[i], want.met[i])
		}
	}
	if got.slots != want.slots || got.positions != want.positions || got.onDock != want.onDock {
		t.Fatalf("slots/positions/onDock = %v/%v/%v, want %v/%v/%v",
			got.slots, got.positions, got.onDock, want.slots, want.positions, want.onDock)
	}
}
