package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// wireKandarin routes diary:task to the answerer and
// diary:task-completed to the sequence reset, as production
// registration does.
func wireKandarin(s *state) {
	s.api = nil
	s.emitHook = func(name string, payload any) {
		switch name {
		case "diary:task":
			s.onDiaryTask(payload)
		case "diary:task-completed":
			s.kandarinDiaryProgress(payload)
		}
	}
}

func kandarinPlayer(at game.Location) *game.Player {
	return lumbridgePlayer(at)
}

func TestKandarinTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"mackerel", game.Location{X: 2850, Y: 3430, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinFished(map[string]any{"player": p, "itemId": 353})
			}, "catch-a-mackerel-at-catherby"},
		{"sturgeon", game.Location{X: 2500, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinFished(map[string]any{"player": p, "itemId": 11332})
			}, "catch-a-leaping-sturgeon"},
		{"jute", game.Location{X: 2666, Y: 3525, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinPlanted(map[string]any{"player": p, "crop": "JUTE",
					"patch": map[string]any{"x": 2666, "y": 3525, "z": 0}})
			}, "plant-some-jute-seeds-in-the-patch-north-of-mcgr"},
		{"limpwurt", game.Location{X: 2809, Y: 3463, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinHarvested(map[string]any{"player": p, "crop": "LIMPWURT",
					"patch": map[string]any{"x": 2809, "y": 3463, "z": 0}})
			}, "pick-some-limpwurt-root-from-the-farming-patch-i"},
		{"dwarf weed", game.Location{X: 2813, Y: 3463, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinHarvested(map[string]any{"player": p, "crop": "DWARF_WEED",
					"patch": map[string]any{"x": 2813, "y": 3463, "z": 0}})
			}, "pick-some-dwarf-weed-from-the-herb-patch-at-cath"},
		{"coal trucks", game.Location{X: 2590, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinMined(map[string]any{"player": p, "itemId": 453})
			}, "mine-some-coal-near-the-coal-trucks"},
		{"adamant spear", game.Location{X: 2500, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinSmithed(map[string]any{"player": p, "itemId": 1245})
			}, "smith-an-adamant-spear-at-otto-s-grotto"},
		{"rune hasta", game.Location{X: 2500, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinSmithed(map[string]any{"player": p, "itemId": 11377})
			}, "smith-a-rune-hasta-at-otto-s-grotto"},
		{"water orb", game.Location{X: 2850, Y: 3430, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinCrafted(map[string]any{"player": p, "itemId": 571})
			}, "charge-a-water-orb"},
		{"ba wave", game.Location{X: 2580, Y: 3570, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinBAWave(map[string]any{"player": p})
			}, "complete-a-wave-of-barbarian-assault"},
		{"coal truck log", game.Location{X: 2600, Y: 3477, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinObstacle(map[string]any{"player": p,
					"shortcut": "Log balance (Coal Trucks)"})
			}, "cross-the-coal-truck-log-shortcut"},
		{"water obelisk grapple", game.Location{X: 2840, Y: 3434, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinObstacle(map[string]any{"player": p,
					"shortcut": "Crossbow Tree", "method": "grapple"})
			}, "use-the-grapple-shortcut-to-get-from-the-water-o"},
		{"fairy ring ALS", game.Location{X: 2640, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinFairyRing(map[string]any{"player": p, "code": "ALS"})
			}, "travel-to-mcgrubor-s-wood-by-fairy-ring"},
		{"camelot teleport", game.Location{X: 2757, Y: 3477, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinTeleported(map[string]any{"player": p, "name": "Camelot Teleport"})
			}, "teleport-to-camelot"},
		{"catherby teleport", game.Location{X: 2801, Y: 3449, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinTeleported(map[string]any{"player": p, "name": "tele group catherby"})
			}, "teleport-to-catherby"},
		{"organ", game.Location{X: 2692, Y: 3461, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinPlayOrgan(&plugins.ObjectInteractionEvent{
					Player: p, Location: game.Location{X: 2692, Y: 3461, Z: 0}})
			}, "play-the-organ-in-seers-church"},
		{"sherlock", game.Location{X: 2730, Y: 3510, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinTalkSherlock(&plugins.NpcInteractionEvent{Player: p})
			}, "speak-to-sherlock"},
		{"bow firemaking", game.Location{X: 2725, Y: 3480, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinBurned(map[string]any{"player": p, "itemId": 1517, "bow": true})
			}, "burn-some-maple-logs-with-a-bow-in-seers-village"},
		{"stamina mix roof", game.Location{X: 2726, Y: 3490, Z: 3},
			func(s *state, p *game.Player) {
				s.kandarinMixed(map[string]any{"player": p, "itemId": 12633})
			}, "mix-a-stamina-mix-on-top-of-the-seers-village-ba"},
		{"pyre ship", game.Location{X: 2500, Y: 3490, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinPyreBuilt(map[string]any{"player": p,
					"logsId": 1513, "bonesId": 11338})
			}, "construct-a-pyre-ship-from-magic-logs-col-800000"},
		{"estate agent", game.Location{X: 2737, Y: 3502, Z: 0},
			func(s *state, p *game.Player) {
				s.kandarinHouseRedecorated(map[string]any{"player": p,
					"style":    "Fancy stone",
					"location": game.Location{X: 2737, Y: 3502, Z: 0}})
			}, "have-the-seers-estate-agent-decorate-your-house"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireKandarin(s)
			p := kandarinPlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "kandarin", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestKandarinKillsAndCounters(t *testing.T) {
	s := testState(t)
	wireKandarin(s)
	p := kandarinPlayer(game.Location{X: 2725, Y: 3480, Z: 0})
	for _, kill := range []struct {
		name string
		at   game.Location
		task string
	}{
		{"Fire giant", game.Location{X: 2570, Y: 9885, Z: 0},
			"kill-a-fire-giant-inside-baxtorian-waterfall"},
		{"Shadow Hound", game.Location{X: 2720, Y: 5080, Z: 0},
			"kill-a-shadow-hound-in-the-shadow-dungeon"},
		{"Mithril dragon", game.Location{X: 2725, Y: 3480, Z: 0},
			"kill-a-mithril-dragon"},
	} {
		s.kandarinNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "kandarin", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// Elementals: all four in the workshop; the earth elemental
	// must be the workshop id (1366), not the quest spawn (1367).
	workshop := game.Location{X: 2710, Y: 9890, Z: 0}
	earth := game.NewNPC(1367, workshop)
	earth.SetDefinition(&namedNPCDef{name: "Earth elemental"})
	s.kandarinNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: earth})
	if got := attributeInt(p, kandarinElementalsAttribute); got != 0 {
		t.Fatalf("quest earth elemental credited, mask %d", got)
	}
	earth.ID = 1366
	s.kandarinNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: earth})
	for _, name := range []string{"Water elemental", "Air elemental"} {
		s.kandarinNpcDeath(&plugins.NpcDeathEvent{
			Killer: p, NPC: namedNPC(name, workshop)})
	}
	if s.hasTask(p, "kandarin", "defeat-one-of-each-elemental-in-the-workshop") {
		t.Fatal("elementals task at three of four")
	}
	s.kandarinNpcDeath(&plugins.NpcDeathEvent{
		Killer: p, NPC: namedNPC("Fire elemental", workshop)})
	if !s.hasTask(p, "kandarin", "defeat-one-of-each-elemental-in-the-workshop") {
		t.Fatal("elementals task not completed at four")
	}
	// Flax: five picks in the Seers' field.
	p2 := kandarinPlayer(game.Location{X: 2743, Y: 3445, Z: 0})
	for i := 0; i < 4; i++ {
		s.kandarinPicked(map[string]any{"player": p2, "itemId": 1779, "plant": "Flax"})
	}
	if s.hasTask(p2, "kandarin", "collect-five-flax-from-the-seers-flax-fields") {
		t.Fatal("flax task at four")
	}
	s.kandarinPicked(map[string]any{"player": p2, "itemId": 1779, "plant": "Flax"})
	if !s.hasTask(p2, "kandarin", "collect-five-flax-from-the-seers-flax-fields") {
		t.Fatal("flax task not completed at five")
	}
}

func TestKandarinOrderedSequences(t *testing.T) {
	s := testState(t)
	wireKandarin(s)
	// Bass: cook only counts after the catch, both in Catherby.
	p := kandarinPlayer(game.Location{X: 2850, Y: 3430, Z: 0})
	s.kandarinCooked(map[string]any{"player": p, "itemId": 365})
	if s.hasTask(p, "kandarin", "catch-and-cook-a-bass-in-catherby") {
		t.Fatal("bass task without the catch")
	}
	s.kandarinFished(map[string]any{"player": p, "itemId": 363})
	s.kandarinCooked(map[string]any{"player": p, "itemId": 365})
	if !s.hasTask(p, "kandarin", "catch-and-cook-a-bass-in-catherby") {
		t.Fatal("bass task not completed")
	}
	// Sharks: five caught, five cooked wearing cooking gauntlets.
	p2 := kandarinPlayer(game.Location{X: 2850, Y: 3430, Z: 0})
	p2.Equipment().Set(game.HandsSlot, game.NewItem(775, 1))
	for i := 0; i < 5; i++ {
		s.kandarinFished(map[string]any{"player": p2, "itemId": 383})
	}
	for i := 0; i < 4; i++ {
		s.kandarinCooked(map[string]any{"player": p2, "itemId": 385})
	}
	if s.hasTask(p2, "kandarin", "fish-and-cook-5-sharks-in-catherby-using-the-coo") {
		t.Fatal("sharks task at four cooks")
	}
	s.kandarinCooked(map[string]any{"player": p2, "itemId": 385})
	if !s.hasTask(p2, "kandarin", "fish-and-cook-5-sharks-in-catherby-using-the-coo") {
		t.Fatal("sharks task not completed")
	}
	// Yew longbow: chop, fletch (u), string, all around Seers'.
	p3 := kandarinPlayer(game.Location{X: 2725, Y: 3480, Z: 0})
	s.kandarinFletched(map[string]any{"player": p3, "itemId": 855})
	if s.hasTask(p3, "kandarin", "create-a-yew-longbow-from-scratch-around-seers-v") {
		t.Fatal("yew longbow without the sequence")
	}
	s.kandarinChopped(map[string]any{"player": p3, "logId": 1515})
	s.kandarinFletched(map[string]any{"player": p3, "itemId": 66})
	s.kandarinFletched(map[string]any{"player": p3, "itemId": 855})
	if !s.hasTask(p3, "kandarin", "create-a-yew-longbow-from-scratch-around-seers-v") {
		t.Fatal("yew longbow task not completed")
	}
	// Superantipoison: unfinished first, in Seers'/Catherby.
	p4 := kandarinPlayer(game.Location{X: 2850, Y: 3430, Z: 0})
	s.kandarinMixed(map[string]any{"player": p4, "itemId": 181})
	if s.hasTask(p4, "kandarin", "create-a-super-antipoison-potion-from-scratch-in") {
		t.Fatal("superantipoison without the unfinished potion")
	}
	s.kandarinMixed(map[string]any{"player": p4, "itemId": 101})
	s.kandarinMixed(map[string]any{"player": p4, "itemId": 181})
	if !s.hasTask(p4, "kandarin", "create-a-super-antipoison-potion-from-scratch-in") {
		t.Fatal("superantipoison task not completed")
	}
	// Granite body: purchase event, then equip.
	p5 := kandarinPlayer(game.Location{X: 2580, Y: 3570, Z: 0})
	p5.Equipment().Set(game.BodySlot, game.NewItem(10564, 1))
	s.kandarinEquipmentChanged(map[string]any{"player": p5})
	if s.hasTask(p5, "kandarin", "purchase-and-equip-a-granite-body-from-barbarian") {
		t.Fatal("granite body without the purchase")
	}
	s.kandarinGraniteBodyBought(map[string]any{"player": p5})
	s.kandarinEquipmentChanged(map[string]any{"player": p5})
	if !s.hasTask(p5, "kandarin", "purchase-and-equip-a-granite-body-from-barbarian") {
		t.Fatal("granite body task not completed")
	}
	// A newly completed other task resets a pending sequence.
	p6 := kandarinPlayer(game.Location{X: 2850, Y: 3430, Z: 0})
	s.kandarinFished(map[string]any{"player": p6, "itemId": 363})
	s.kandarinFished(map[string]any{"player": p6, "itemId": 353}) // mackerel completes
	s.kandarinCooked(map[string]any{"player": p6, "itemId": 365})
	if s.hasTask(p6, "kandarin", "catch-and-cook-a-bass-in-catherby") {
		t.Fatal("bass sequence survived another task completing")
	}
}

func TestKandarinDialogueAndObjects(t *testing.T) {
	s := testState(t)
	wireKandarin(s)
	// Harry: buy the tiny net through the dialogue step.
	p := kandarinPlayer(game.Location{X: 2840, Y: 3440, Z: 0})
	p.Inventory().Adds(995, 10)
	harry := map[string]any{"player": p, "action": "receive", "stepId": "2WT853",
		"pages": []map[string]any{{"page": "Harry"}}}
	s.kandarinHarryDialogue(harry)
	if !p.Inventory().Contains(6674) || p.Inventory().GetAmount(995) != 0 {
		t.Fatal("tiny net not bought from Harry")
	}
	// Aquarium fish-in.
	p.Skills().SetCurrentLevels(game.SkillFishing, 10)
	p.Inventory().Adds(6669, 1)
	if !s.kandarinFishPet(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 10091, Location: game.Location{X: 2840, Y: 3440, Z: 0}}) {
		t.Fatal("aquarium fish-in not claimed")
	}
	if !s.hasTask(p, "kandarin", "get-a-pet-fish-from-harry-in-catherby") {
		t.Fatal("pet fish task not completed")
	}
	// Forester's Arms stew: give coins, receive stew.
	p2 := kandarinPlayer(game.Location{X: 2725, Y: 3495, Z: 0})
	p2.Inventory().Adds(995, 20)
	page := []map[string]any{{"page": "Bartender (Forester's Arms)"}}
	s.kandarinForesterArms(map[string]any{"player": p2, "action": "give",
		"stepId": "vK7RXN", "pages": page})
	if p2.Inventory().GetAmount(995) != 0 {
		t.Fatal("stew coins not taken")
	}
	s.kandarinForesterArms(map[string]any{"player": p2, "action": "receive",
		"stepId": "EKnotq", "pages": page})
	if !p2.Inventory().Contains(2003) ||
		!s.hasTask(p2, "kandarin", "buy-a-stew-from-the-seers-pub") {
		t.Fatal("stew task not completed")
	}
	// Hemenster chest: loot once, then the relock refuses.
	p3 := kandarinPlayer(game.Location{X: 2639, Y: 3425, Z: 0})
	p3.Username = "kandarin-chest-test"
	p3.Skills().SetCurrentLevels(game.SkillThieving, 47)
	p3.Inventory().Adds(1523, 1)
	chest := &plugins.ObjectInteractionEvent{Player: p3, ObjectID: 11742,
		Location: game.Location{X: 2639, Y: 3424, Z: 0}}
	if !s.kandarinHemensterChest(chest) {
		t.Fatal("hemenster chest not claimed")
	}
	if p3.Inventory().GetAmount(41) != 5 || p3.Inventory().GetAmount(995) != 20 ||
		!s.hasTask(p3, "kandarin", "steal-from-the-chest-in-hemenster") {
		t.Fatal("hemenster chest loot/task missing")
	}
	s.kandarinHemensterChest(chest)
	if p3.Inventory().GetAmount(41) != 5 {
		t.Fatal("hemenster chest looted twice inside the relock")
	}
	// BA blackboard: refuses below level 5 in every role,
	// credits at 5.
	p4 := kandarinPlayer(game.Location{X: 2580, Y: 3570, Z: 0})
	board := &plugins.ObjectInteractionEvent{Player: p4, ObjectID: 20134}
	s.kandarinBlackboard(board)
	if s.hasTask(p4, "kandarin", "read-the-blackboard-at-barbarian-assault-after-r") {
		t.Fatal("blackboard credited without BA levels")
	}
	for _, role := range []string{"attacker", "collector", "defender", "healer"} {
		p4.SetAttribute("barbarian-assault:level-"+role, 5)
	}
	s.kandarinBlackboard(board)
	if !s.hasTask(p4, "kandarin", "read-the-blackboard-at-barbarian-assault-after-r") {
		t.Fatal("blackboard task not completed at level 5 roles")
	}
	// Courthouse: only with Piety on.
	p5 := kandarinPlayer(game.Location{X: 2735, Y: 3468, Z: 0})
	s.kandarinCourthouseEntered(&plugins.ZoneEvent{Player: p5})
	if s.hasTask(p5, "kandarin", "enter-the-seers-village-courthouse-with-piety-tu") {
		t.Fatal("courthouse credited without Piety")
	}
	p5.Skills().SetCurrentLevels(game.SkillPrayer, 99)
	p5.Skills().SetCurrentLevels(game.SkillDefence, 99)
	if !game.ActivatePrayer(p5, game.PrayerPiety) {
		t.Fatal("ActivatePrayer(Piety) failed")
	}
	s.kandarinCourthouseEntered(&plugins.ZoneEvent{Player: p5})
	if !s.hasTask(p5, "kandarin", "enter-the-seers-village-courthouse-with-piety-tu") {
		t.Fatal("courthouse task not completed with Piety")
	}
}

func TestKandarinFailClosed(t *testing.T) {
	s := testState(t)
	wireKandarin(s)
	p := kandarinPlayer(game.Location{X: 3200, Y: 3200, Z: 0})
	// Right actions, wrong places.
	s.kandarinFished(map[string]any{"player": p, "itemId": 353})
	s.kandarinMined(map[string]any{"player": p, "itemId": 453})
	s.kandarinSmithed(map[string]any{"player": p, "itemId": 1245})
	s.kandarinPicked(map[string]any{"player": p, "itemId": 1779, "plant": "Flax"})
	s.kandarinBurned(map[string]any{"player": p, "itemId": 1517, "bow": false})
	s.kandarinObstacle(map[string]any{"player": p, "shortcut": "Crossbow Tree",
		"method": "barehanded"})
	s.kandarinFairyRing(map[string]any{"player": p, "code": "DJR"})
	s.kandarinNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Fire giant", game.Location{X: 3200, Y: 3200, Z: 0})})
	for _, task := range []string{
		"catch-a-mackerel-at-catherby", "mine-some-coal-near-the-coal-trucks",
		"smith-an-adamant-spear-at-otto-s-grotto",
		"collect-five-flax-from-the-seers-flax-fields",
		"burn-some-maple-logs-with-a-bow-in-seers-village",
		"use-the-grapple-shortcut-to-get-from-the-water-o",
		"travel-to-mcgrubor-s-wood-by-fairy-ring",
		"kill-a-fire-giant-inside-baxtorian-waterfall",
	} {
		if s.hasTask(p, "kandarin", task) {
			t.Fatalf("task %s completed fail-open", task)
		}
	}
	// Candle purchase with no shop registry installed.
	s.kandarinCandlePurchased(map[string]any{"player": p, "shopId": 1495, "itemId": 36})
	if s.hasTask(p, "kandarin", "buy-a-candle-from-the-chandler-in-catherby") {
		t.Fatal("candle credited without a resolved shop")
	}
	// Every wired key exists in the catalogue, and the diary
	// holds 43 tasks in total.
	diary := s.tables.ByKey["kandarin"]
	if diary == nil {
		t.Fatal("kandarin diary missing from catalogue")
	}
	total := 0
	for _, tier := range diary.Tiers {
		total += len(tier.Tasks)
	}
	if total != 43 {
		t.Fatalf("kandarin catalogue tasks = %d, want 43", total)
	}
	for _, task := range kandarinWiredTasks {
		if diary.tierOfTask(task) == "" {
			t.Fatalf("wired task %q not in catalogue", task)
		}
	}
	if len(kandarinWiredTasks) != 37 {
		t.Fatalf("wired tasks = %d, want 37", len(kandarinWiredTasks))
	}
}

// kandarinWiredTasks lists every task this file credits (the
// other six: five credited elsewhere, Mind helmet unwired).
var kandarinWiredTasks = []string{
	"catch-a-mackerel-at-catherby", "buy-a-candle-from-the-chandler-in-catherby",
	"collect-five-flax-from-the-seers-flax-fields", "play-the-organ-in-seers-church",
	"plant-some-jute-seeds-in-the-patch-north-of-mcgr",
	"defeat-one-of-each-elemental-in-the-workshop",
	"get-a-pet-fish-from-harry-in-catherby", "buy-a-stew-from-the-seers-pub",
	"speak-to-sherlock", "cross-the-coal-truck-log-shortcut",
	"create-a-super-antipoison-potion-from-scratch-in",
	"use-the-grapple-shortcut-to-get-from-the-water-o",
	"catch-and-cook-a-bass-in-catherby", "teleport-to-camelot",
	"pick-some-limpwurt-root-from-the-farming-patch-i",
	"kill-a-fire-giant-inside-baxtorian-waterfall",
	"complete-a-wave-of-barbarian-assault", "steal-from-the-chest-in-hemenster",
	"travel-to-mcgrubor-s-wood-by-fairy-ring", "mine-some-coal-near-the-coal-trucks",
	"catch-a-leaping-sturgeon",
	"create-a-yew-longbow-from-scratch-around-seers-v",
	"enter-the-seers-village-courthouse-with-piety-tu", "charge-a-water-orb",
	"burn-some-maple-logs-with-a-bow-in-seers-village",
	"kill-a-shadow-hound-in-the-shadow-dungeon", "kill-a-mithril-dragon",
	"purchase-and-equip-a-granite-body-from-barbarian",
	"have-the-seers-estate-agent-decorate-your-house",
	"smith-an-adamant-spear-at-otto-s-grotto",
	"read-the-blackboard-at-barbarian-assault-after-r",
	"pick-some-dwarf-weed-from-the-herb-patch-at-cath",
	"fish-and-cook-5-sharks-in-catherby-using-the-coo",
	"mix-a-stamina-mix-on-top-of-the-seers-village-ba",
	"smith-a-rune-hasta-at-otto-s-grotto",
	"construct-a-pyre-ship-from-magic-logs-col-800000", "teleport-to-catherby",
}
