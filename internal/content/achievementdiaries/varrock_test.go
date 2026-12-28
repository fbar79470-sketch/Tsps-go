package achievementdiaries

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestVarrockTriggers(t *testing.T) {
	cases := []struct {
		name string
		at   game.Location
		fire func(s *state, p *game.Player)
		task string
	}{
		{"iron", game.Location{X: 3285, Y: 3370, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockMined(map[string]any{"player": p, "success": true,
					"oreId": 440, "rock": "Iron rocks"})
			}, "mine-some-iron-in-the-south-east-mining-patch-ne"},
		{"dying tree", game.Location{X: 3300, Y: 3500, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockChopped(map[string]any{"player": p, "success": true,
					"objectName": "Dying tree"})
			}, "chop-down-a-dying-tree-in-the-lumber-yard"},
		{"fence", game.Location{X: 3240, Y: 3335, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockAgility(map[string]any{"player": p, "shortcut": "Fence (Varrock)"})
			}, "jump-over-the-fence-south-of-varrock"},
		{"pipe", game.Location{X: 3152, Y: 9906, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockAgility(map[string]any{"player": p, "objectId": 16511,
					"location": game.Location{X: 3152, Y: 9906, Z: 0}})
			}, "squeeze-through-an-obstacle-pipe-in-edgeville-du"},
		{"trout", game.Location{X: 3105, Y: 3430, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockFished(map[string]any{"player": p, "itemId": 335})
			}, "catch-some-trout-in-the-river-lum-at-barbarian-v"},
		{"earth runes", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockRunesCrafted(map[string]any{"player": p, "runeId": 557,
					"rolls": 1, "amountPerEssence": 1})
			}, "craft-some-earth-runes-from-essence"},
		{"earth runes 100", game.Location{X: 3222, Y: 3218, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockRunesCrafted(map[string]any{"player": p, "runeId": 557,
					"rolls": 28, "amountPerEssence": 4})
			}, "craft-100-or-more-earth-runes-simultaneously-fro"},
		{"thessalia", game.Location{X: 3205, Y: 3415, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockDialogueAction(map[string]any{"player": p,
					"action": "open_shop", "target": "Thessalia's Fine Clothes."})
			}, "browse-thessalia-s-store"},
		{"varrock teleport", game.Location{X: 3213, Y: 3424, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockTeleported(map[string]any{"player": p, "name": "Varrock Teleport"})
			}, "cast-the-teleport-to-varrock-spell"},
		{"paddewwa", game.Location{X: 3098, Y: 9880, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockTeleported(map[string]any{"player": p, "name": "Paddewwa Teleport"})
			}, "teleport-to-paddewwa"},
		{"spirit tree", game.Location{X: 3184, Y: 3509, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockSpiritTree(map[string]any{"player": p, "tree": "Grand Exchange"})
			}, "use-the-spirit-tree-north-of-varrock"},
		{"super combat", game.Location{X: 3185, Y: 3438, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockPotionMade(map[string]any{"player": p, "itemId": 12695})
			}, "create-a-super-combat-potion-in-varrock-west-ban"},
		{"summer pie", game.Location{X: 3145, Y: 3453, Z: 1},
			func(s *state, p *game.Player) {
				s.varrockCooked(map[string]any{"player": p, "itemId": 7218})
			}, "bake-a-summer-pie-in-the-cooking-guild"},
		{"vannaka", game.Location{X: 3145, Y: 9913, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockSlayerAssigned(map[string]any{"player": p, "master": 3})
			}, "get-a-slayer-task-from-vannaka"},
		{"yew roots", game.Location{X: 3228, Y: 3458, Z: 0},
			func(s *state, p *game.Player) {
				s.varrockRootsCollected(map[string]any{"player": p, "crop": "YEW",
					"itemId": 6049, "amount": 2,
					"patch": map[string]any{"id": 8390, "x": 3228, "y": 3458, "z": 0}})
			}, "collect-at-least-2-yew-roots-from-the-tree-patch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testState(t)
			wireEmit(s)
			p := lumbridgePlayer(tc.at)
			tc.fire(s, p)
			if !s.hasTask(p, "varrock", tc.task) {
				t.Fatalf("task %s not completed", tc.task)
			}
		})
	}
}

func TestVarrockStages(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Bowl: spin then fire, both at Barbarian Village pottery.
	p := lumbridgePlayer(game.Location{X: 3085, Y: 3408, Z: 0})
	s.varrockPotteryMade(map[string]any{"player": p, "kind": "pottery", "itemId": 1923})
	if s.hasTask(p, "varrock", "spin-a-bowl-on-the-pottery-wheel-and-fire-it-in") {
		t.Fatal("bowl task without spin")
	}
	s.varrockPotteryMade(map[string]any{"player": p, "kind": "pottery", "itemId": 1791})
	s.varrockPotteryMade(map[string]any{"player": p, "kind": "pottery", "itemId": 1923})
	if !s.hasTask(p, "varrock", "spin-a-bowl-on-the-pottery-wheel-and-fire-it-in") {
		t.Fatal("bowl task not completed after spin+fire")
	}
	// Stronghold emotes: all four slots.
	for _, slot := range []int{28, 29, 30} {
		s.varrockEmote(map[string]any{"player": p, "slot": slot})
	}
	if s.hasTask(p, "varrock", "perform-the-4-emotes-from-the-stronghold-of-secu") {
		t.Fatal("emote task after only three emotes")
	}
	s.varrockEmote(map[string]any{"player": p, "slot": 31})
	if !s.hasTask(p, "varrock", "perform-the-4-emotes-from-the-stronghold-of-secu") {
		t.Fatal("emote task not completed after four emotes")
	}
	// Rune darts: ten tips and ten darts inside Varrock.
	p2 := lumbridgePlayer(game.Location{X: 3213, Y: 3424, Z: 0})
	s.varrockDartTips(map[string]any{"player": p2, "kind": "smith", "itemId": 824, "amount": 10})
	if s.hasTask(p2, "varrock", "smith-and-fletch-ten-rune-darts-within-varrock") {
		t.Fatal("dart task with tips only")
	}
	s.varrockDartsFletched(map[string]any{"player": p2, "itemId": 811, "amount": 10})
	if !s.hasTask(p2, "varrock", "smith-and-fletch-ten-rune-darts-within-varrock") {
		t.Fatal("dart task not completed")
	}
	// Lunar planks: 20 at the lumber yard; a batch end resets.
	p3 := lumbridgePlayer(game.Location{X: 3300, Y: 3500, Z: 0})
	for i := 0; i < 19; i++ {
		s.varrockLunarPlank(map[string]any{"player": p3, "plankId": 8782})
	}
	s.varrockLunarPlankBatchEnded(map[string]any{"player": p3})
	s.varrockLunarPlank(map[string]any{"player": p3, "plankId": 8782})
	if s.hasTask(p3, "varrock", "use-lunar-magic-to-make-20-mahogany-planks-at-th") {
		t.Fatal("lunar plank task after batch reset")
	}
	for i := 0; i < 19; i++ {
		s.varrockLunarPlank(map[string]any{"player": p3, "plankId": 8782})
	}
	if !s.hasTask(p3, "varrock", "use-lunar-magic-to-make-20-mahogany-planks-at-th") {
		t.Fatal("lunar plank task not completed at 20")
	}
}

func TestVarrockYewAndNewspaper(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	// Yew: chop in the city, burn on the church top.
	p := lumbridgePlayer(game.Location{X: 3213, Y: 3424, Z: 0})
	s.varrockBurned(map[string]any{"player": p, "itemId": 1515})
	s.varrockChopped(map[string]any{"player": p, "success": true, "objectName": "Yew tree"})
	// Another task completing resets the chop (Wiki).
	s.resetYewOnOtherTask(map[string]any{"player": p, "diary": "varrock",
		"task": "browse-thessalia-s-store"})
	p.SetLocation(game.Location{X: 3255, Y: 3480, Z: 3})
	s.varrockBurned(map[string]any{"player": p, "itemId": 1515})
	if s.hasTask(p, "varrock", "chop-some-yew-logs-in-varrock-and-burn-them-at-t") {
		t.Fatal("yew task completed after reset")
	}
	p.SetLocation(game.Location{X: 3213, Y: 3424, Z: 0})
	s.varrockChopped(map[string]any{"player": p, "success": true, "objectName": "Yew tree"})
	p.SetLocation(game.Location{X: 3255, Y: 3480, Z: 3})
	s.varrockBurned(map[string]any{"player": p, "itemId": 1515})
	if !s.hasTask(p, "varrock", "chop-some-yew-logs-in-varrock-and-burn-them-at-t") {
		t.Fatal("yew task not completed after chop+burn")
	}
	// Newspaper: Benny takes 50 coins and hands one over.
	p2 := lumbridgePlayer(game.Location{X: 3213, Y: 3424, Z: 0})
	event := map[string]any{"player": p2, "action": "receive", "npcId": 5216,
		"text": "Sure, here you go, a newspaper."}
	s.varrockDialogueAction(event)
	if event["handled"] != true || event["end"] != true {
		t.Fatalf("newspaper without coins: %v", event)
	}
	if s.hasTask(p2, "varrock", "buy-a-newspaper") {
		t.Fatal("newspaper task without coins")
	}
	p2.SetItemDefinitions(coinDefs{})
	p2.Inventory().Adds(995, 50)
	s.varrockDialogueAction(map[string]any{"player": p2, "action": "receive",
		"npcId": 5216, "text": "Sure, here you go, a newspaper."})
	if !s.hasTask(p2, "varrock", "buy-a-newspaper") {
		t.Fatal("newspaper task not completed")
	}
	if p2.Inventory().GetAmount(995) != 0 || p2.Inventory().GetAmount(11169) != 1 {
		t.Fatal("newspaper purchase did not move coins/item")
	}
	// Benny's coin guard answers both branches.
	cond := &plugins.NpcDialogueConditionEvent{Text: "If the player has at least 50 coins:"}
	cond.Player = p2
	cond.NpcID = 5216
	if answer := s.varrockDialogueCondition(cond); answer == nil || *answer {
		t.Fatal("coin guard should answer false with no coins")
	}
}

func TestVarrockFailClosed(t *testing.T) {
	s := testState(t)
	wireEmit(s)
	p := lumbridgePlayer(game.Location{X: 3222, Y: 3218, Z: 0})
	// Trout outside Barbarian Village, iron outside the SE mine.
	s.varrockFished(map[string]any{"player": p, "itemId": 335})
	s.varrockMined(map[string]any{"player": p, "success": true, "oreId": 440,
		"rock": "Iron rocks"})
	// Haig/Orlando: museum:get-kudos is unanswered, kudos 0.
	s.varrockSpoken(map[string]any{"player": p, "npcId": 5214})
	s.varrockSpoken(map[string]any{"player": p, "npcId": 6001})
	for _, task := range []string{
		"catch-some-trout-in-the-river-lum-at-barbarian-v",
		"mine-some-iron-in-the-south-east-mining-patch-ne",
		"speak-to-haig-halen-after-obtaining-at-least-50",
		"speak-to-orlando-smith-when-you-have-achieved-15",
	} {
		if s.hasTask(p, "varrock", task) {
			t.Fatalf("task %s completed fail-closed", task)
		}
	}
	// The Finish listeners complete when their event fires;
	// only the producers are missing.
	s.varrockApothecary(map[string]any{"player": p})
	if !s.hasTask(p, "varrock", "have-the-apothecary-in-varrock-make-you-a-streng") {
		t.Fatal("apothecary listener not wired")
	}
	// Spottier cape needs the trade first, then the equip act.
	p.Equipment().Set(game.CapeSlot, game.NewItem(10071, 1))
	s.varrockEquippedSpottierCape(map[string]any{"player": p, "equipped": true, "itemId": 10071})
	if s.hasTask(p, "varrock", "trade-furs-with-the-fancy-dress-seller-for-a-spo") {
		t.Fatal("spottier cape without trade")
	}
	s.varrockSpottierCapeTraded(map[string]any{"player": p})
	s.varrockEquippedSpottierCape(map[string]any{"player": p, "equipped": true, "itemId": 10071})
	if !s.hasTask(p, "varrock", "trade-furs-with-the-fancy-dress-seller-for-a-spo") {
		t.Fatal("spottier cape task not completed after trade+equip")
	}
}

// coinDefs makes coins stackable (the test player carries no
// item definitions, so coins would fill the inventory singly).
type coinDefs struct{}

func (coinDefs) IsStackable(id int) bool      { return id == 995 }
func (coinDefs) IsNoted(id int) bool          { return false }
func (coinDefs) WeightGrams(id int) int       { return 0 }
func (coinDefs) EquipmentSlot(id int) int     { return -1 }
func (coinDefs) IsDoubleHanded(id int) bool   { return false }
func (coinDefs) Requirements(id int) []int    { return nil }
func (coinDefs) CombatRequirement(id int) int { return 0 }
func (coinDefs) IsTradeable(id int) bool      { return true }
func (coinDefs) IsSellable(id int) bool       { return true }
func (coinDefs) IsDropable(id int) bool       { return true }
func (coinDefs) UnNote(id int) int            { return id }
func (coinDefs) PlaceholderID(id int) int     { return -1 }
