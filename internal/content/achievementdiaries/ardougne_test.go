package achievementdiaries

import (
	"testing"
	"time"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// wireArdougneEmit routes s.emit like the hub would: diary
// tasks complete (and their completed/progressed emits reach
// the elite stage store), quest queries answer from quests,
// and door:open reports handled.
func wireArdougneEmit(s *state, quests map[string]bool) {
	s.api = nil
	s.emitHook = func(name string, payload any) {
		switch name {
		case "diary:task":
			s.onDiaryTask(payload)
		case "diary:task-completed":
			s.ardougneTaskCompleted(payload)
		case "diary:task-progressed":
			s.ardougneTaskProgressed(payload)
		case "quest:is-complete":
			if m, ok := payload.(map[string]any); ok {
				if key, _ := m["key"].(string); quests[key] {
					m["complete"] = true
				}
			}
		case "quest:is-started":
			if m, ok := payload.(map[string]any); ok {
				if key, _ := m["key"].(string); quests[key] {
					m["started"] = true
				}
			}
		case "door:open":
			if request, ok := payload.(*doors.DoorOpenEvent); ok {
				request.Handled = true
			}
		}
	}
}

// ardougneItemDefs makes coins stack, as the real definitions do.
type ardougneItemDefs struct{}

func (ardougneItemDefs) IsStackable(id int) bool      { return id == ardougneCoinsID }
func (ardougneItemDefs) IsNoted(id int) bool          { return false }
func (ardougneItemDefs) WeightGrams(id int) int       { return 0 }
func (ardougneItemDefs) EquipmentSlot(id int) int     { return -1 }
func (ardougneItemDefs) IsDoubleHanded(id int) bool   { return false }
func (ardougneItemDefs) Requirements(id int) []int    { return nil }
func (ardougneItemDefs) CombatRequirement(id int) int { return 0 }
func (ardougneItemDefs) IsTradeable(id int) bool      { return true }
func (ardougneItemDefs) IsSellable(id int) bool       { return true }
func (ardougneItemDefs) IsDropable(id int) bool       { return true }
func (ardougneItemDefs) UnNote(id int) int            { return id }
func (ardougneItemDefs) PlaceholderID(id int) int     { return -1 }

func ardougneNPC(id int, name string, at game.Location) *game.NPC {
	npc := game.NewNPC(id, at)
	npc.SetDefinition(&namedNPCDef{name: name})
	npc.SetRegistered(true)
	npc.SetHitpoints(10)
	return npc
}

func TestArdougneTriggers(t *testing.T) {
	quests := map[string]bool{
		"sea_slug": true, "plague_city": true,
		"mournings_end_part_ii": true, "watchtower": true,
	}
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"aleck shop", game.Location{X: 2568, Y: 3082, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneShopOpened(map[string]any{"player": p, "shopId": 1007})
			}, "view-aleck-s-hunter-emporium-in-yanille"},
		{"balloon", game.Location{X: 2459, Y: 3110, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneBalloonArrived(map[string]any{
					"player": p, "station": "castle",
					"origin": map[string]any{
						"station": "varrock", "isPublic": true}})
			}, "travel-to-castlewars-by-hot-air-balloon"},
		{"death runes", game.Location{X: 2865, Y: 3020, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneRunecrafted(map[string]any{
					"player": p, "source": "altar", "altarId": 34770,
					"runeId": 560, "rolls": 1})
			}, "craft-some-death-runes-from-essence"},
		{"fishing platform", game.Location{X: 2790, Y: 3273, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneFished(map[string]any{
					"player": p, "skill": game.SkillFishing, "itemId": 317})
			}, "catch-any-fish-on-the-fishing-platform"},
		{"hero", game.Location{X: 2660, Y: 3300, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneThieved(map[string]any{
					"player": p, "kind": "pickpocket", "succeeded": true,
					"npc": ardougneNPC(5734, "Hero", p.Location())})
			}, "pickpocket-a-hero"},
		{"master farmer", game.Location{X: 2636, Y: 3364, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneThieved(map[string]any{
					"player": p, "kind": "pickpocket", "succeeded": true,
					"npc": ardougneNPC(5730, "Master Farmer", p.Location())})
			}, "pickpocket-the-master-farmer-north-of-ardougne"},
		{"nightshade", game.Location{X: 2528, Y: 9415, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneGroundTaken(map[string]any{
					"player": p, "source": "pickup", "itemId": 2398,
					"amount": 1,
					"groundItem": &game.ItemOnGround{
						Position: p.Location(), ItemID: 2398,
						Amount: 1, StaticSpawn: true}})
			}, "collect-some-nightshade-from-the-skavid-caves"},
		{"palm health", game.Location{X: 2489, Y: 3179, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneHealthChecked(map[string]any{
					"player": p, "crop": "PALM", "type": "FRUIT_TREE",
					"patch": map[string]any{"id": 7963, "type": "FRUIT_TREE",
						"x": 2489, "y": 3179, "z": 0}})
			}, "check-the-health-of-a-palm-tree-near-tree-gnome"},
		{"poison ivy", game.Location{X: 2617, Y: 3225, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneHarvested(map[string]any{
					"player": p, "crop": "POISON_IVY",
					"patch": map[string]any{"id": 7580, "type": "BUSH",
						"x": 2617, "y": 3225, "z": 0}})
			}, "pick-some-poison-ivy-berries-from-the-patch-sout"},
		{"strawberries", game.Location{X: 2665, Y: 3375, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneHarvested(map[string]any{
					"player": p, "crop": "STRAWBERRY",
					"patch": map[string]any{"id": 8554, "type": "ALLOTMENT",
						"x": 2665, "y": 3375, "z": 0}})
			}, "harvest-some-strawberries-from-the-ardougne-farm"},
		{"torstol", game.Location{X: 2670, Y: 3374, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneHarvested(map[string]any{
					"player": p, "crop": "TORSTOL",
					"patch": map[string]any{"id": 8152, "type": "HERB",
						"x": 2670, "y": 3374, "z": 0}})
			}, "pick-some-torstol-from-the-patch-north-of-ardoug"},
		{"red salamander", game.Location{X: 2450, Y: 3225, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneHunted(map[string]any{
					"player": p, "method": "red", "npcId": 2904})
			}, "catch-a-red-salamander"},
		{"ardougne teleport", game.Location{X: 2661, Y: 3302, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneTeleportArrival(map[string]any{
					"player": p, "name": "Ardougne Teleport"})
			}, "cast-the-ardougne-teleport-spell"},
		{"watchtower teleport", game.Location{X: 2933, Y: 4712, Z: 2},
			func(s *state, p *game.Player) {
				s.ardougneTeleportArrival(map[string]any{
					"player": p, "name": "watchtower teleport"})
			}, "teleport-to-the-watchtower"},
		{"unicorn pen", game.Location{X: 2633, Y: 3266, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneTeleportLanded(map[string]any{
					"player": p, "source": "fairy-ring", "code": "BIS",
					"from": game.Location{X: 2412, Y: 4434, Z: 0},
					"to":   p.Location()})
			}, "enter-the-unicorn-pen-in-ardougne-zoo-using-fair"},
		{"necromancer island", game.Location{X: 2700, Y: 3247, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneTeleportLanded(map[string]any{
					"player": p, "source": "fairy-ring", "code": "AIR",
					"from": game.Location{X: 2412, Y: 4434, Z: 0},
					"to":   p.Location()})
			}, "visit-the-island-east-of-the-necromancer-s-tower"},
		{"yanille grapple", game.Location{X: 2556, Y: 3073, Z: 1},
			func(s *state, p *game.Player) {
				s.ardougneYanilleGrapple(map[string]any{
					"player": p, "objectId": 17047, "method": "grapple",
					"location": game.Location{X: 2556, Y: 3074, Z: 0},
					"start":    game.Location{X: 2556, Y: 3075, Z: 0}})
			}, "grapple-over-yanille-s-south-wall"},
		{"mithril platebody", game.Location{X: 2651, Y: 3164, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneSmithed(map[string]any{
					"player": p, "skill": game.SkillSmithing, "itemId": 1121,
					"amount": 1, "source": "anvil", "stationObjectId": 2097,
					"location": game.Location{X: 2650, Y: 3164, Z: 0}})
			}, "smith-a-mithril-platebody-near-ardougne"},
		{"dragon sq shield", game.Location{X: 2500, Y: 3332, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneSmithed(map[string]any{
					"player": p, "skill": game.SkillSmithing, "itemId": 1187,
					"amount": 1, "source": "anvil", "stationObjectId": 2097,
					"location": game.Location{X: 2499, Y: 3332, Z: 0}})
			}, "smith-a-dragon-sq-shield-in-west-ardougne"},
		{"salve imbue", game.Location{X: 2660, Y: 3300, Z: 0},
			func(s *state, p *game.Player) {
				s.ardougneSalveImbued(map[string]any{
					"player": p, "baseItemId": 4081, "imbuedItemId": 12017})
			}, "imbue-a-salve-amulet-at-nightmare-zone-or-equip"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireArdougneEmit(s, quests)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, ardougneDiary, tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
	// Quest gates fail closed unanswered.
	s := testState(t)
	wireArdougneEmit(s, nil)
	p := lumbridgePlayer(game.Location{X: 2661, Y: 3302, Z: 0})
	s.ardougneTeleportArrival(map[string]any{
		"player": p, "name": "ardougne teleport"})
	if s.hasTask(p, ardougneDiary, "cast-the-ardougne-teleport-spell") {
		t.Fatal("ardougne teleport credited without Plague City")
	}
}

func TestArdougneBertAndIban(t *testing.T) {
	s := testState(t)
	wireArdougneEmit(s, map[string]bool{"underground_pass": true})

	// Bert: quest stage attribute gates the daily delivery.
	p := lumbridgePlayer(game.Location{X: 2545, Y: 3105, Z: 0})
	if s.ardougneBertSandOption(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ardougneBert2NPCID}) {
		t.Fatal("bert sand option claimed before Hand in the Sand")
	}
	p.SetAttribute(ardougneBertQuestStage, 160)
	if !s.ardougneBertSandOption(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ardougneBert2NPCID}) {
		t.Fatal("bert sand option not claimed after quest")
	}
	if got := p.Bank(0).GetAmount(ardougneBucketOfSandID); got != 84 {
		t.Fatalf("bank sand = %d, want 84", got)
	}
	if !s.hasTask(p, ardougneDiary,
		"claim-buckets-of-sand-from-bert-in-yanille") {
		t.Fatal("bert task not completed")
	}
	// Second claim the same day pays nothing.
	s.ardougneBertSandOption(&plugins.NpcInteractionEvent{
		Player: p, NpcID: ardougneBert2NPCID})
	if got := p.Bank(0).GetAmount(ardougneBucketOfSandID); got != 84 {
		t.Fatalf("bank sand after second claim = %d, want 84", got)
	}
	// Ultimate ironman sandpit path.
	uim := lumbridgePlayer(game.Location{X: 2542, Y: 3103, Z: 0})
	uim.SetAttribute("ironman:mode", "ultimate")
	s.ardougneSandPitFilled(map[string]any{
		"player": uim, "objectId": 10814,
		"location": game.Location{X: 2542, Y: 3103, Z: 0}})
	if !s.hasTask(uim, ardougneDiary,
		"claim-buckets-of-sand-from-bert-in-yanille") {
		t.Fatal("sandpit task not completed for UIM")
	}

	// Iban upgrade: staff + 200k coins at the Dark Mage.
	p2 := lumbridgePlayer(game.Location{X: 2450, Y: 3230, Z: 0})
	p2.SetItemDefinitions(ardougneItemDefs{})
	p2.Inventory().Adds(ardougneIbansStaffID, 1)
	p2.Inventory().Adds(ardougneCoinsID, 200000)
	s.ardougneIbanUpgrade(map[string]any{
		"player": p2, "npcId": ardougneDarkMageNPCID, "stepId": "ALBm9G"})
	if !p2.Inventory().Contains(ardougneIbansStaffUID) ||
		p2.Inventory().Contains(ardougneCoinsID) {
		t.Fatal("iban upgrade did not swap staff and coins")
	}
	if !s.hasTask(p2, ardougneDiary,
		"equip-iban-s-upgraded-staff-or-upgrade-an-iban-s") {
		t.Fatal("iban task not completed on upgrade")
	}
	// Equip path alone (no quest answer needed upstream).
	s2 := testState(t)
	wireArdougneEmit(s2, nil)
	p3 := lumbridgePlayer(game.Location{X: 2660, Y: 3300, Z: 0})
	p3.Equipment().Set(game.WeaponSlot, game.NewItem(ardougneIbansStaffUID, 1))
	p3.Equipment().Set(game.AmuletSlot, game.NewItem(ardougneSalveEIID, 1))
	s2.ardougneEquipmentChanged(map[string]any{"player": p3})
	if !s2.hasTask(p3, ardougneDiary,
		"equip-iban-s-upgraded-staff-or-upgrade-an-iban-s") {
		t.Fatal("iban task not completed on equip")
	}
	if !s2.hasTask(p3, ardougneDiary,
		"imbue-a-salve-amulet-at-nightmare-zone-or-equip") {
		t.Fatal("salve task not completed on equip")
	}
}

type ardougneFakeObject struct {
	id   int
	at   game.Location
	face int
}

func (o *ardougneFakeObject) ID() int                 { return o.id }
func (o *ardougneFakeObject) Location() game.Location { return o.at }
func (o *ardougneFakeObject) Type() int               { return 0 }
func (o *ardougneFakeObject) Face() int               { return o.face }

func TestArdougneCastleChestAndYanilleDoor(t *testing.T) {
	s := testState(t)
	wireArdougneEmit(s, nil)
	ardougneChestMu.Lock()
	ardougneChestNextAt = map[game.Location]time.Time{}
	ardougneChestMu.Unlock()

	p := lumbridgePlayer(game.Location{X: 2588, Y: 3290, Z: 1})
	p.SetItemDefinitions(ardougneItemDefs{})
	p.Skills().SetCurrentLevels(game.SkillThieving, 72)
	event := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: ardougneCastleChestID,
		Location:  game.Location{X: 2588, Y: 3291, Z: 1},
		Option:    "search for traps",
		HasOption: true,
	}
	s.ardougneCastleChest(event)
	if !event.Handled {
		t.Fatal("castle chest click not claimed")
	}
	if !s.hasTask(p, ardougneDiary, "steal-from-a-chest-in-ardougne-castle") {
		t.Fatal("castle chest task not completed")
	}
	if p.Inventory().GetAmount(ardougneCoinsID) != 1000 ||
		!p.Inventory().Contains(rawSharkID) {
		t.Fatal("castle chest loot missing")
	}
	if p.Location() != (game.Location{X: 2697, Y: 3283, Z: 0}) {
		t.Fatalf("player at %v, want Witchaven dungeon entrance", p.Location())
	}
	// Cooldown: a second player gets nothing.
	p2 := lumbridgePlayer(game.Location{X: 2588, Y: 3290, Z: 1})
	p2.Skills().SetCurrentLevels(game.SkillThieving, 99)
	s.ardougneCastleChest(&plugins.ObjectInteractionEvent{
		Player: p2, ObjectID: ardougneCastleChestID,
		Location:  game.Location{X: 2588, Y: 3291, Z: 1},
		Option:    "search for traps",
		HasOption: true,
	})
	if s.hasTask(p2, ardougneDiary, "steal-from-a-chest-in-ardougne-castle") {
		t.Fatal("castle chest credited during cooldown")
	}

	// Yanille door: pick-lock until the roll succeeds.
	p3 := lumbridgePlayer(game.Location{X: 2601, Y: 9481, Z: 0})
	p3.Skills().SetCurrentLevels(game.SkillThieving, 99)
	p3.Inventory().Adds(ardougneLockpickID, 1)
	door := &ardougneFakeObject{
		id: ardougneYanilleDoorID,
		at: game.Location{X: 2601, Y: 9482, Z: 0}, face: 3}
	for attempt := 0; attempt < 500; attempt++ {
		if !s.ardougneYanillePickLock(&plugins.ObjectInteractionEvent{
			Player: p3, Object: door, ObjectID: ardougneYanilleDoorID,
			Location: door.at}) {
			t.Fatal("yanille pick-lock not claimed")
		}
		if s.hasTask(p3, ardougneDiary,
			"picklock-the-door-to-the-basement-of-yanille-agi") {
			break
		}
	}
	if !s.hasTask(p3, ardougneDiary,
		"picklock-the-door-to-the-basement-of-yanille-agi") {
		t.Fatal("yanille door task never completed in 500 attempts")
	}
	// Open from outside is blocked by door:toggle.
	payload := map[string]any{
		"player": p3, "objectId": ardougneYanilleDoorID,
		"location": door.at, "option": "open", "handled": false}
	s.ardougneDoorToggle(payload)
	if handled, _ := payload["handled"].(bool); !handled {
		t.Fatal("yanille door open from outside not blocked")
	}
}

func TestArdougneCampAndGuildEntry(t *testing.T) {
	ardougneCycleHook = func() int64 { return -2 }
	defer func() { ardougneCycleHook = nil }()
	s := testState(t)
	wireArdougneEmit(s, map[string]bool{"biohazard": true})

	// Camp: walk north through the gate line.
	p := lumbridgePlayer(game.Location{X: 2517, Y: 3357, Z: 0})
	ardougneRemember(ardougneCampPrevious, &ardougneCampMu, p)
	p.SetLocation(game.Location{X: 2517, Y: 3356, Z: 0})
	ardougneRemember(ardougneCampPrevious, &ardougneCampMu, p)
	p.SetLocation(game.Location{X: 2517, Y: 3357, Z: 0})
	p.WalkingDirection = game.DirNorth
	s.ardougneEnteredCamp(p)
	if !s.hasTask(p, ardougneDiary,
		"enter-the-combat-training-camp-north-of-w-ardoug") {
		t.Fatal("camp task not completed on gate crossing")
	}

	// Guild: walk east through the west door with Magic 66.
	p2 := lumbridgePlayer(game.Location{X: 2584, Y: 3087, Z: 0})
	p2.Skills().SetCurrentLevels(game.SkillMagic, 66)
	ardougneRemember(ardougneGuildPrev, &ardougneGuildMu, p2)
	p2.SetLocation(game.Location{X: 2585, Y: 3087, Z: 0})
	p2.WalkingDirection = game.DirEast
	s.ardougneEnteredGuild(p2)
	if !s.hasTask(p2, ardougneDiary, "enter-the-magic-guild") {
		t.Fatal("magic guild task not completed on door crossing")
	}
	// Below 66: no credit.
	p3 := lumbridgePlayer(game.Location{X: 2584, Y: 3087, Z: 0})
	p3.Skills().SetCurrentLevels(game.SkillMagic, 65)
	ardougneRemember(ardougneGuildPrev, &ardougneGuildMu, p3)
	p3.SetLocation(game.Location{X: 2585, Y: 3087, Z: 0})
	p3.WalkingDirection = game.DirEast
	s.ardougneEnteredGuild(p3)
	if s.hasTask(p3, ardougneDiary, "enter-the-magic-guild") {
		t.Fatal("magic guild credited below Magic 66")
	}
}

func TestArdougneEliteSequences(t *testing.T) {
	s := testState(t)
	wireArdougneEmit(s, nil)

	// Manta: trawler catch, then cook in Port Khazard.
	p := lumbridgePlayer(game.Location{X: 2660, Y: 3162, Z: 0})
	s.ardougneMantaCooked(map[string]any{
		"player": p, "rawId": 389, "itemId": 391, "amount": 1,
		"location": p.Location()})
	if s.hasTask(p, ardougneDiary, ardougneMantaTask) {
		t.Fatal("manta credited without trawler catch")
	}
	s.ardougneMantaCaught(map[string]any{
		"player": p,
		"fish":   []map[string]any{{"itemId": 389, "amount": 1}}})
	s.ardougneMantaCooked(map[string]any{
		"player": p, "rawId": 389, "itemId": 391, "amount": 1,
		"location": p.Location()})
	if !s.hasTask(p, ardougneDiary, ardougneMantaTask) {
		t.Fatal("manta task not completed")
	}

	// Rune crossbow from scratch in Yanille/Witchaven.
	p2 := lumbridgePlayer(game.Location{X: 2565, Y: 3090, Z: 0})
	inputs := func(ids ...int) []map[string]any {
		out := []map[string]any{}
		for _, id := range ids {
			out = append(out, map[string]any{"itemId": id, "amount": 1})
		}
		return out
	}
	s.ardougneFletchingMade(map[string]any{
		"player": p2, "itemId": 9452, "amount": 1,
		"location": p2.Location(), "inputs": inputs(1515)})
	s.ardougneSmithed(map[string]any{
		"player": p2, "skill": game.SkillSmithing, "itemId": 9431,
		"amount": 1, "source": "anvil", "stationObjectId": 2097,
		"barId":    2363,
		"location": game.Location{X: 2613, Y: 3078, Z: 0}})
	p2.SetLocation(game.Location{X: 2730, Y: 3278, Z: 0})
	s.ardougneSpun(map[string]any{
		"player": p2, "itemId": 9438, "amount": 1})
	p2.SetLocation(game.Location{X: 2565, Y: 3090, Z: 0})
	s.ardougneFletchingMade(map[string]any{
		"player": p2, "itemId": 9465, "amount": 1,
		"location": p2.Location(), "inputs": inputs(9452, 9431)})
	s.ardougneFletchingMade(map[string]any{
		"player": p2, "itemId": 9185, "amount": 1,
		"location": p2.Location(), "inputs": inputs(9465, 9438)})
	if !s.hasTask(p2, ardougneDiary, ardougneCrossbowTask) {
		t.Fatal("rune crossbow task not completed")
	}
	// A bought stock does not count: assembling without the
	// stock flag fails.
	p3 := lumbridgePlayer(game.Location{X: 2565, Y: 3090, Z: 0})
	s.ardougneFletchingMade(map[string]any{
		"player": p3, "itemId": 9465, "amount": 1,
		"location": p3.Location(), "inputs": inputs(9452, 9431)})
	s.ardougneFletchingMade(map[string]any{
		"player": p3, "itemId": 9185, "amount": 1,
		"location": p3.Location(), "inputs": inputs(9465, 9438)})
	if s.hasTask(p3, ardougneDiary, ardougneCrossbowTask) {
		t.Fatal("crossbow credited without from-scratch flags")
	}
}

func TestArdougneIceBarrageNeedsCastleWars(t *testing.T) {
	s := testState(t)
	wireArdougneEmit(s, nil)
	p := lumbridgePlayer(game.Location{X: 2440, Y: 3090, Z: 0})
	foe := lumbridgePlayer(game.Location{X: 2441, Y: 3090, Z: 0})
	s.ardougneHitResolved(&plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &foe.Mobile,
		Hit: accurateSpellHit(p, foe, iceBarrageSpellID)})
	if s.hasTask(p, ardougneDiary,
		"cast-ice-barrage-on-another-player-within-castle") {
		t.Fatal("ice barrage credited outside a Castle Wars area")
	}
}
