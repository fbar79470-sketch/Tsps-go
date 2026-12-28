package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type fakeItemNames struct {
	game.ItemDefinitionSource
	names map[int]string
}

func (f *fakeItemNames) ItemName(id int) string { return f.names[id] }

func TestMorytaniaTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"thin snail", game.Location{X: 3676, Y: 3467, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaCooked(map[string]any{"player": p, "itemId": 3369, "objectId": 16641})
			}, "cook-a-thin-snail-on-the-port-phasmatys-range"},
		{"mazchna", game.Location{X: 3508, Y: 3488, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaAssigned(map[string]any{"player": p, "master": 2})
			}, "get-a-slayer-task-from-the-slayer-master-in-cani"},
		{"sbott", game.Location{X: 3498, Y: 3493, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaTanned(map[string]any{"player": p, "tanner": "Sbott"})
			}, "have-sbott-in-canifis-tan-something-for-you"},
		{"bonemeal", game.Location{X: 3658, Y: 3520, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaWorshipped(map[string]any{"player": p})
			}, "offer-some-bonemeal-at-the-ectofuntus"},
		{"swamp", game.Location{X: 3440, Y: 3400, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaSwampEntered(map[string]any{"player": p})
			}, "enter-mort-myre-swamp"},
		{"scarecrow", game.Location{X: 3605, Y: 3525, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaScarecrow(map[string]any{"player": p,
					"patch": map[string]any{"id": 7850}})
			}, "place-a-scarecrow-in-the-morytania-flower-patch"},
		{"nature altar", game.Location{X: 3441, Y: 9740, Z: 1},
			func(s *state, p *game.Player) {
				s.morytaniaNatureAltar(map[string]any{"player": p})
			}, "restore-your-prayer-points-at-the-nature-altar"},
		{"swamp lizard", game.Location{X: 3530, Y: 3450, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaHunted(map[string]any{"player": p, "npcId": 2906, "method": "swamp"})
			}, "catch-a-swamp-lizard"},
		{"bark", game.Location{X: 3490, Y: 3465, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaChopped(map[string]any{"player": p, "logId": 3239, "logAmount": 1})
			}, "obtain-some-bark-from-a-hollow-tree"},
		{"cannonballs", game.Location{X: 3688, Y: 3478, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaSmithed(map[string]any{"player": p, "itemId": 2})
			}, "make-a-batch-of-steel-cannonballs-at-the-port-ph"},
		{"ectophial", game.Location{X: 3660, Y: 3522, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaEctophial(map[string]any{"player": p})
			}, "use-an-ectophial-to-return-to-port-phasmatys"},
		{"kharyrll portal", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaHousePortal(map[string]any{"player": p,
					"destination": "kharyrll teleport"})
			}, "enter-the-kharyrll-portal-in-your-poh"},
		{"spike chain", game.Location{X: 3447, Y: 3576, Z: 1},
			func(s *state, p *game.Player) {
				s.morytaniaObstacle(map[string]any{"player": p,
					"shortcut": "Spikey chain (Slayer Tower)",
					"location": game.Location{X: 3447, Y: 3576, Z: 1}})
			}, "climb-the-advanced-spike-chain-within-slayer-tow"},
		{"salve shortcut", game.Location{X: 3405, Y: 3485, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaObstacle(map[string]any{"player": p,
					"shortcut": "Rocks (Mort Myre, down)"})
			}, "use-the-shortcut-to-get-to-the-bridge-over-the-s"},
		{"watermelon", game.Location{X: 3800, Y: 2860, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaHarvested(map[string]any{"player": p, "crop": "WATERMELON",
					"patch": map[string]any{"id": 21950}})
			}, "harvest-some-watermelon-from-the-allotment-patch"},
		{"mushrooms", game.Location{X: 3485, Y: 3445, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaHarvested(map[string]any{"player": p, "crop": "MUSHROOM",
					"patch": map[string]any{"id": 8337}})
			}, "harvest-some-bittercap-mushrooms-from-the-patch"},
		{"fertile soil", game.Location{X: 3605, Y: 3525, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaFertilized(map[string]any{"player": p, "spell": "fertile soil",
					"patch": map[string]any{"id": 8153}})
			}, "fertilize-the-morytania-herb-patch-using-lunar-m"},
		{"mithril abandoned mine", game.Location{X: 3040, Y: 9725, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaMined(map[string]any{"player": p, "itemId": 447})
			}, "mine-some-mithril-ore-in-the-abandoned-mine"},
		{"black dhide bank", game.Location{X: 3510, Y: 3480, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaCrafted(map[string]any{"player": p, "itemId": 2503})
			}, "craft-a-black-dragonhide-body-in-canifis-bank"},
		{"snelm", game.Location{X: 3510, Y: 3480, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaProduced(map[string]any{"player": p,
					"skill": game.SkillCrafting, "kind": "snelms"})
			}, "craft-any-snelm-from-scratch-in-morytania"},
		{"swamp boaty", game.Location{X: 3522, Y: 3285, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaSwampBoaty(map[string]any{"player": p, "from": "hollows"})
			}, "board-the-swampy-boat-at-the-hollows"},
		{"guthix balance", game.Location{X: 3510, Y: 3480, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaMixed(map[string]any{"player": p, "itemId": 7660})
			}, "mix-a-guthix-balance-potion-while-in-morytania"},
		{"barehand shark", game.Location{X: 3500, Y: 3190, Z: 0},
			func(s *state, p *game.Player) {
				s.morytaniaFished(map[string]any{"player": p,
					"skill": game.SkillFishing, "itemId": 383, "barehand": true})
			}, "catch-a-shark-in-burgh-de-rott-with-your-bare-ha"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "morytania", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestMorytaniaKillsStagesAndBarrows(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3425, Y: 3555, Z: 0})
	for _, kill := range []struct {
		name string
		at   game.Location
		task string
	}{
		{"Banshee", game.Location{X: 3425, Y: 3555, Z: 0}, "kill-a-banshee-in-the-slayer-tower"},
		{"Ghoul", game.Location{X: 3490, Y: 3465, Z: 0}, "kill-a-ghoul"},
		{"Terror dog", game.Location{X: 3470, Y: 3440, Z: 0}, "kill-a-terror-dog"},
		{"Fever spider", game.Location{X: 2145, Y: 5100, Z: 0},
			"kill-a-fever-spider-on-braindeath-island"},
		{"Cave horror", game.Location{X: 3740, Y: 2970, Z: 0}, "kill-a-cave-horror"},
		{"Abyssal demon", game.Location{X: 3425, Y: 9955, Z: 0},
			"kill-an-abyssal-demon-in-the-slayer-tower"},
	} {
		s.morytaniaNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "morytania", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// Werewolf in human form needs Wolfbane wielded.
	s.morytaniaNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Boris", game.Location{X: 3490, Y: 3480, Z: 0})})
	if s.hasTask(p, "morytania", "kill-a-werewolf-in-its-human-form-using-the-wolf") {
		t.Fatal("werewolf task without Wolfbane")
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(2952, 1))
	s.morytaniaNpcDeath(&plugins.NpcDeathEvent{Killer: p,
		NPC: namedNPC("Boris", game.Location{X: 3490, Y: 3480, Z: 0})})
	if !s.hasTask(p, "morytania", "kill-a-werewolf-in-its-human-form-using-the-wolf") {
		t.Fatal("werewolf task not completed with Wolfbane")
	}
	// Mahogany chop then burn on Mos Le'Harmless.
	p2 := lumbridgePlayer(game.Location{X: 3700, Y: 3000, Z: 0})
	s.morytaniaBurned(map[string]any{"player": p2, "itemId": 6332})
	if s.hasTask(p2, "morytania", "chop-and-burn-some-mahogany-logs-on-mos-le-harml") {
		t.Fatal("mahogany task without chop")
	}
	s.morytaniaChopped(map[string]any{"player": p2, "logId": 6332, "logAmount": 1})
	s.morytaniaBurned(map[string]any{"player": p2, "itemId": 6332})
	if !s.hasTask(p2, "morytania", "chop-and-burn-some-mahogany-logs-on-mos-le-harml") {
		t.Fatal("mahogany task not completed")
	}
	// Barrows chest in a full set (names via the item source).
	p3 := lumbridgePlayer(game.Location{X: 3565, Y: 3290, Z: 0})
	p3.SetItemDefinitions(&fakeItemNames{names: map[int]string{
		4708: "Ahrim's hood", 4712: "Ahrim's robetop",
		4714: "Ahrim's robeskirt", 4710: "Ahrim's staff",
	}})
	p3.Equipment().Set(game.HeadSlot, game.NewItem(4708, 1))
	p3.Equipment().Set(game.BodySlot, game.NewItem(4712, 1))
	p3.Equipment().Set(game.LegSlot, game.NewItem(4714, 1))
	s.morytaniaBarrowsChest(map[string]any{"player": p3})
	if s.hasTask(p3, "morytania", "loot-the-barrows-chest-while-wearing-any-complet") {
		t.Fatal("barrows task with three pieces")
	}
	p3.Equipment().Set(game.WeaponSlot, game.NewItem(4710, 1))
	s.morytaniaBarrowsChest(map[string]any{"player": p3})
	if !s.hasTask(p3, "morytania", "loot-the-barrows-chest-while-wearing-any-complet") {
		t.Fatal("barrows task not completed in full set")
	}
	// Fail-closed listeners complete when their event fires.
	s.morytaniaTroubleBrewing(map[string]any{"player": p})
	s.morytaniaCremated(map[string]any{"player": p, "wood": "magic"})
	for _, task := range []string{
		"complete-a-game-of-trouble-brewing",
		"cremate-any-shade-remains-on-a-magic-or-redwood",
	} {
		if !s.hasTask(p, "morytania", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
}
