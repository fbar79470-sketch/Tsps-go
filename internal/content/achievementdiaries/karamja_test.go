package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestKaramjaTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"gold north-west", game.Location{X: 2730, Y: 3220, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaMined(map[string]any{"player": p, "itemId": 444})
			}, "mine-some-gold-from-the-rocks-on-the-north-west"},
		{"red topaz", game.Location{X: 2730, Y: 3220, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaMined(map[string]any{"player": p, "itemId": 1629})
			}, "mine-a-red-topaz-from-a-gem-rock"},
		{"karambwan catch", game.Location{X: 2900, Y: 3115, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaCaught(map[string]any{"player": p, "itemId": 3142})
			}, "catch-a-karambwan"},
		{"banana fishing spots", game.Location{X: 2925, Y: 3180, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaCaught(map[string]any{"player": p, "itemId": 317})
			}, "use-the-fishing-spots-north-of-the-banana-planta"},
		{"spider on stick", game.Location{X: 2925, Y: 2925, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaCooked(map[string]any{"player": p, "itemId": 6297})
			}, "cook-a-spider-on-a-stick"},
		{"karambwan cook", game.Location{X: 2900, Y: 3115, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaCooked(map[string]any{"player": p, "itemId": 3144})
			}, "cook-a-karambwan-thoroughly"},
		{"teak log", game.Location{X: 2925, Y: 2925, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaChopped(map[string]any{"player": p, "logId": 6333})
			}, "cut-a-log-from-a-teak-tree"},
		{"mahogany log", game.Location{X: 2925, Y: 2925, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaChopped(map[string]any{"player": p, "logId": 6332})
			}, "cut-a-log-from-a-mahogany-tree"},
		{"nature runes 56", game.Location{X: 2865, Y: 3020, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaRunecrafted(map[string]any{"player": p, "runeId": 561,
					"rolls": 28, "amountPerEssence": 2})
			}, "craft-56-nature-runes-simultaneously-from-essenc"},
		{"antivenom in mine", game.Location{X: 2730, Y: 3220, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaMixed(map[string]any{"player": p, "itemId": 12905})
			}, "create-an-antivenom-potion-whilst-standing-in-th"},
		{"oomlie wrap", game.Location{X: 2925, Y: 2925, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaEaten(map[string]any{"player": p, "itemId": 2343})
			}, "eat-an-oomlie-wrap"},
		{"graahk", game.Location{X: 2780, Y: 3005, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaTrapped(map[string]any{"player": p, "npcId": 2909})
			}, "trap-a-horned-graahk"},
		{"shilo slayer master", game.Location{X: 2865, Y: 2970, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaSlayerAssigned(map[string]any{"player": p, "master": 5})
			}, "be-assigned-a-slayer-task-by-the-slayer-master-i"},
		{"cairn isle", game.Location{X: 2792, Y: 2978, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaObstacle(map[string]any{"player": p,
					"shortcut": "Rock slide (Cairn Isle, heading east)"})
			}, "explore-cairn-island-to-the-west-of-karamja"},
		{"rope swing", game.Location{X: 2709, Y: 3209, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaObstacle(map[string]any{"player": p,
					"shortcut": "Ropeswing (Moss Giant Island, to the island)"})
			}, "use-the-rope-swing-to-travel-to-the-small-island"},
		{"crossbow shortcut", game.Location{X: 2873, Y: 3134, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaObstacle(map[string]any{"player": p,
					"shortcut": "Strong Tree (Karamja)", "method": "grapple"})
			}, "use-the-crossbow-shortcut-south-of-the-volcano"},
		{"stepping stones", game.Location{X: 2649, Y: 9561, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaObstacle(map[string]any{"player": p,
					"shortcut": "Stepping stones (Western Brimhaven Dungeon)"})
			}, "cross-the-lava-using-the-stepping-stones-within"},
		{"musa ferry", game.Location{X: 3029, Y: 3217, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaFerriedArrived(map[string]any{"player": p,
					"route": "musa-point-port-sarim"})
			}, "travel-to-port-sarim-via-the-dock-east-of-musa-p"},
		{"pandemonium ferry", game.Location{X: 3029, Y: 3217, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaFerriedArrived(map[string]any{"player": p,
					"route": "pandemonium-port-sarim"})
			}, "travel-to-port-sarim-via-the-dock-east-of-musa-p"},
		{"glider", game.Location{X: 2971, Y: 2968, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaGlided(map[string]any{"player": p, "destination": 1})
			}, "use-the-gnome-glider-to-travel-to-karamja"},
		{"vines", game.Location{X: 2690, Y: 9564, Z: 0},
			func(s *state, p *game.Player) {
				s.karamjaVinesCut(map[string]any{"player": p,
					"vine": "karam_dungeon_vineblocking1", "inward": true})
			}, "chop-the-vines-to-gain-deeper-access-to-brimhave"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "karamja", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestKaramjaCountersKillsAndFarming(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Seaweed: five pickups on Karamja.
	p := lumbridgePlayer(game.Location{X: 2925, Y: 3180, Z: 0})
	for i := 0; i < 5; i++ {
		s.karamjaSeaweedTaken(map[string]any{"player": p, "source": "pickup",
			"itemId": 401, "amount": 1,
			"groundItem": &game.ItemOnGround{Position: game.Location{X: 2925, Y: 3180, Z: 0}}})
	}
	if !s.hasTask(p, "karamja", "collect-5-seaweed-from-anywhere-on-karamja") {
		t.Fatal("seaweed task not completed")
	}
	// Fire cape in Mor Ul Rek.
	p2 := lumbridgePlayer(game.Location{X: 2480, Y: 5175, Z: 0})
	p2.Equipment().Set(game.CapeSlot, game.NewItem(6570, 1))
	s.karamjaEquipmentChanged(map[string]any{"player": p2})
	if !s.hasTask(p2, "karamja", "equip-a-fire-cape-or-infernal-cape-in-mor-ul-rek") {
		t.Fatal("fire cape task not completed")
	}
	// Kills by name+zone.
	for _, kill := range []struct {
		name string
		at   game.Location
		task string
	}{
		{"Jogre", game.Location{X: 2830, Y: 9510, Z: 0}, "kill-a-jogre-in-the-pothole-dungeon"},
		{"Death wing", game.Location{X: 2800, Y: 9300, Z: 0},
			"kill-a-deathwing-in-the-dungeon-under-the-kharaz"},
		{"Steel dragon", game.Location{X: 2650, Y: 9430, Z: 0},
			"kill-a-metal-dragon-in-brimhaven-dungeon"},
	} {
		s.karamjaNpcDeath(&plugins.NpcDeathEvent{Killer: p, NPC: namedNPC(kill.name, kill.at)})
		if !s.hasTask(p, "karamja", kill.task) {
			t.Fatalf("kill task %s not completed", kill.task)
		}
	}
	// Farming health checks.
	s.karamjaHealthChecked(map[string]any{"player": p, "crop": "PALM",
		"type": "FRUIT_TREE", "patch": map[string]any{"id": 7964, "x": 2764, "y": 3212}})
	s.karamjaHealthChecked(map[string]any{"player": p, "crop": "CALQUAT",
		"type": "CALQUAT", "patch": map[string]any{"id": 7807, "x": 2795, "y": 3100}})
	for _, task := range []string{
		"grow-a-healthy-fruit-tree-in-the-patch-near-brim",
		"check-the-health-of-a-palm-tree-in-brimhaven",
		"check-the-health-of-your-calquat-tree-patch",
	} {
		if !s.hasTask(p, "karamja", task) {
			t.Fatalf("farming task %s not completed", task)
		}
	}
	// Fail-closed listeners complete when their event fires.
	s.karamjaWallDiscovered(map[string]any{"player": p})
	s.karamjaCrandorVisited(map[string]any{"player": p})
	s.karamjaCartArrived(map[string]any{"player": p})
	s.karamjaLadySailed(map[string]any{"player": p, "destination": "port-khazard"})
	s.karamjaFightEntered(map[string]any{"player": p})
	s.karamjaFightChampion(map[string]any{"player": p})
	s.karamjaTaiBwoFavour(map[string]any{"player": p, "percentage": 100})
	s.karamjaStairsArrived(map[string]any{"player": p, "objectId": 21725})
	s.karamjaChartered(map[string]any{"player": p, "from": "shipyard"})
	s.karamjaFerriedDeparted(map[string]any{"player": p, "route": "barnaby-ardougne",
		"from": game.Location{X: 2773, Y: 3229, Z: 0}})
	for i := 0; i < 5; i++ {
		s.karamjaPalmTaken(map[string]any{"player": p, "itemId": 2339})
	}
	for _, task := range []string{
		"discover-hidden-wall-in-the-dungeon-below-the-vo",
		"visit-the-isle-of-crandor-via-the-dungeon-below",
		"use-vigroy-and-hajedy-s-cart-service",
		"charter-the-lady-of-the-waves-from-cairn-isle-to",
		"attempt-the-tzhaar-fight-pits-or-fight-cave",
		"become-the-champion-of-the-fight-pits",
		"earn-100-favour-in-the-village-of-tai-bwo-wannai",
		"climb-the-stairs-within-brimhaven-dungeon",
		"charter-a-ship-from-the-shipyard-in-the-far-east",
		"travel-to-ardougne-via-the-port-near-brimhaven",
		"collect-5-palm-leaves",
	} {
		if !s.hasTask(p, "karamja", task) {
			t.Fatalf("listener for %s not wired", task)
		}
	}
}
