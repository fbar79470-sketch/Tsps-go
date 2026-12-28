package tutorialisland

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Skills unit: the pond, tree, fire and range; gating mining,
// smelting and smithing. Tutorial products (logs 2511, raw
// shrimps 2514, pot of flour 2516), always succeed, item boxes.

const (
	objTree46     = 9730
	objTree47     = 9731
	objTree49     = 9733
	objOakTree9   = 9734
	objRange5     = 9736
	objCopperRock = 10079
	objTinRock    = 10080
	objFurnace7   = 10082
	objAnvil2     = 2097
	objGate94     = 9719
	objGate95     = 9720
	fireObject    = 26185
)

type actionSpec struct {
	animation int
	ticks     int
	xp        int
	product   int
	message   string
	sound     int // -1 = none
}

var (
	actionFishing     = actionSpec{animation: 621, ticks: 6, xp: 10, product: 2514, message: "You manage to catch some shrimp.", sound: -1}
	actionWoodcutting = actionSpec{animation: 879, ticks: 5, xp: 25, product: 2511, message: "You manage to cut some logs.", sound: -1}
	actionFiremaking  = actionSpec{animation: 733, ticks: 8, xp: 40, sound: 2596}
	actionCooking     = actionSpec{animation: 897, ticks: 3, xp: 30, product: 315, message: "You manage to cook some shrimp.", sound: 2577}
	actionBaking      = actionSpec{animation: 896, ticks: 5, xp: 40, product: 2309, message: "You manage to bake some bread.", sound: 2580}
	actionSmelting    = actionSpec{animation: 899, ticks: 3, xp: 6, product: 2349, sound: 2725} // xp 6.2 upstream; AddExperiences is int
	actionMining      = actionSpec{animation: 625, ticks: 5, xp: 17, sound: 3600}               // xp 17.5 upstream
)

const fireTicks = 200

func (s *state) setLocked(p *game.Player, locked bool) {
	queue := p.MovementQueue()
	if queue == nil {
		return
	}
	if locked {
		queue.Reset(true)
	}
	queue.SetBlockMovement(locked)
}

// begin runs a locked tutorial action; false when one is running.
func (s *state) begin(p *game.Player, key string, ticks int, spec *actionSpec, showText bool, onDone func()) bool {
	s.mu.Lock()
	if _, running := s.busy[p]; running {
		s.mu.Unlock()
		return false
	}
	token := &struct{}{}
	s.busy[p] = token
	s.mu.Unlock()
	s.setLocked(p, true)
	if spec != nil && spec.animation != 0 {
		p.PerformAnimation(spec.animation, 0)
	}
	if spec != nil && spec.sound >= 0 && key != "cooking" && key != "baking" && key != "smelting" {
		// Sounds the begin() call carries (upstream passes sound
		// only for cooking/baking/smelting begins; fire/mining
		// sounds play on completion).
	}
	if spec != nil && (key == "cooking" || key == "baking" || key == "smelting") && spec.sound >= 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendSound(spec.sound, 1, 0)
		}
	}
	if showText {
		s.showActionText(p, key)
	}
	s.later(ticks, func() {
		s.mu.Lock()
		if s.busy[p] != any(token) {
			s.mu.Unlock()
			return
		}
		delete(s.busy, p)
		s.mu.Unlock()
		s.setLocked(p, false)
		onDone()
	})
	return true
}

func xp(p *game.Player, skill, amount int) {
	p.Skills().AddExperiences(skill, amount)
}

func (s *state) restoreText(p *game.Player) {
	s.render(p, s.progress(p))
}

func (s *state) fish(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if p == nil || !s.isActive(p) || !atTutorial(p) {
		return false
	}
	event.Handled = true
	if s.progress(p) < stepFish {
		p.SendMessage("You cannot fish here yet. You must progress further in the tutorial.")
		return true
	}
	if !hasItem(p, itemSmallFishingNet) {
		p.SendMessage("You need a net to catch these fish.")
		return true
	}
	if p.Inventory().GetFreeSlots() <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	spec := actionFishing
	s.begin(p, "fishing", spec.ticks, &spec, s.progress(p) == stepFish, func() {
		p.Inventory().Adds(spec.product, 1)
		xp(p, game.SkillFishing, spec.xp)
		p.PerformAnimation(-1, 0)
		if !s.advanceFrom(p, stepFish, stepOpenSkills) {
			s.restoreText(p)
		}
		s.showBoxes(p, []box{{item: spec.product, npc: -1, text: spec.message}}, nil)
	})
	return true
}

func (s *state) chop(p *game.Player, event *plugins.ObjectInteractionEvent) {
	current := s.progress(p)
	event.Handled = true
	if current < stepChopTree {
		p.SendMessage("You cannot cut down this tree yet. You must progress further in the tutorial.")
		return
	}
	if current > stepSurvivalGate {
		p.SendMessage("Perhaps you've done enough woodcutting now.")
		return
	}
	if !hasItem(p, itemBronzeAxe) {
		p.SendMessage("You do not have an axe which you have the woodcutting level to use.")
		return
	}
	if p.Inventory().GetFreeSlots() <= 0 {
		p.SendMessage("Your inventory is too full to hold any more logs.")
		return
	}
	spec := actionWoodcutting
	s.begin(p, "woodcutting", spec.ticks, &spec, current == stepChopTree, func() {
		p.Inventory().Adds(spec.product, 1)
		xp(p, game.SkillWoodcutting, spec.xp)
		p.PerformAnimation(-1, 0)
		if !s.advanceFrom(p, stepChopTree, stepLightFire) {
			s.restoreText(p)
		}
		s.showBoxes(p, []box{{item: spec.product, npc: -1, text: spec.message}}, nil)
	})
}

// stepOffFire steps west off the fire (east, south, north when blocked).
func stepOffFire(p *game.Player) {
	queue := p.MovementQueue()
	if queue == nil {
		return
	}
	loc := p.Location()
	for _, step := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		next := loc.Add(step[0], step[1])
		if queue.CanWalkTo(next, loc) {
			queue.RequestWalk(next, nil)
			return
		}
	}
}

func (s *state) lightFire(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	if p == nil || !s.isActive(p) || !atTutorial(p) {
		return false
	}
	if event.UsedItemID != itemLogs3 && event.UsedWithItemID != itemLogs3 {
		return false
	}
	if s.progress(p) < stepLightFire {
		return true
	}
	at := p.Location()
	if objects := s.objectManager(); objects != nil && objects.Exists(0, at) {
		p.SendMessage("You can't light a fire here.")
		return true
	}
	s.mu.Lock()
	_, running := s.busy[p]
	s.mu.Unlock()
	if running {
		return true
	}
	p.Inventory().DeleteNumber(itemLogs3, 1)
	spec := actionFiremaking
	s.begin(p, "firemaking", spec.ticks, &spec, s.progress(p) == stepLightFire, func() {
		if objects := s.objectManager(); objects != nil {
			fire := game.NewGameObject(fireObject, at, 10, 0, p.PrivateArea())
			objects.Register(fire, true)
			s.later(fireTicks, func() { objects.Deregister(fire, true) })
		}
		if snd := senderOf(p); snd != nil {
			snd.SendSound(spec.sound, 1, 0)
		}
		xp(p, game.SkillFiremaking, spec.xp)
		p.PerformAnimation(-1, 0)
		stepOffFire(p)
		if !s.advanceFrom(p, stepLightFire, stepCookShrimp) {
			s.restoreText(p)
		}
	})
	return true
}

func (s *state) objectManager() plugins.ObjectManagerAPI {
	if s.api == nil {
		return nil
	}
	return s.api.GetObjectManager()
}

func (s *state) cookShrimp(event *plugins.ItemOnObjectEvent) bool {
	p := event.Player
	if p == nil || !s.isActive(p) || !atTutorial(p) {
		return false
	}
	if event.ItemID != itemRawShrimps3 {
		return false
	}
	if s.progress(p) < stepCookShrimp {
		return true
	}
	spec := actionCooking
	s.begin(p, "cooking", spec.ticks, &spec, s.progress(p) == stepCookShrimp, func() {
		if p.Inventory().GetAmount(itemRawShrimps3) <= 0 {
			return
		}
		p.Inventory().DeleteNumber(itemRawShrimps3, 1)
		p.Inventory().Adds(spec.product, 1)
		xp(p, game.SkillCooking, spec.xp)
		if !s.advanceFrom(p, stepCookShrimp, stepSurvivalGate) {
			s.restoreText(p)
		}
		s.showBoxes(p, []box{{item: spec.product, npc: -1, text: spec.message}}, nil)
	})
	return true
}

func (s *state) makeDough(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	if p == nil || !s.isActive(p) || !atTutorial(p) {
		return false
	}
	if event.UsedItemID != itemPotOfFlour3 && event.UsedWithItemID != itemPotOfFlour3 {
		return false
	}
	if s.progress(p) < stepMakeDough {
		return false
	}
	inv := p.Inventory()
	if inv.GetAmount(itemBucketOfWater) <= 0 {
		return false
	}
	inv.DeleteNumber(itemPotOfFlour3, 1)
	inv.DeleteNumber(itemBucketOfWater, 1)
	inv.Adds(itemBreadDough, 1)
	inv.Adds(itemPot, 1)
	inv.Adds(itemBucket, 1)
	s.advanceFrom(p, stepMakeDough, stepBakeBread)
	s.showBoxes(p, []box{{item: itemBreadDough, npc: -1, text: "You make some dough."}}, nil)
	return true
}

func (s *state) bake(p *game.Player, event *plugins.ObjectInteractionEvent) bool {
	event.Handled = true
	if s.progress(p) < stepBakeBread || p.Inventory().GetAmount(itemBreadDough) <= 0 {
		p.SendMessage("You haven't got anything suitable for cooking! The master chef can help you out with that.")
		return true
	}
	spec := actionBaking
	s.begin(p, "baking", spec.ticks, &spec, s.progress(p) == stepBakeBread, func() {
		if p.Inventory().GetAmount(itemBreadDough) <= 0 {
			return
		}
		p.Inventory().DeleteNumber(itemBreadDough, 1)
		p.Inventory().Adds(spec.product, 1)
		xp(p, game.SkillCooking, spec.xp)
		if !s.advanceFrom(p, stepBakeBread, stepChefExit) {
			s.restoreText(p)
		}
		s.showBoxes(p, []box{{item: spec.product, npc: -1, text: spec.message}}, nil)
	})
	return true
}

func (s *state) mine(p *game.Player, event *plugins.ObjectInteractionEvent) {
	current := s.progress(p)
	event.Handled = true
	if current < stepMineTin || !hasItem(p, itemBronzePickaxe) {
		p.SendMessage("You are not ready to mine yet. Please follow the tutorial and you'll be mining in no time.")
		return
	}
	if p.Inventory().GetFreeSlots() <= 0 {
		p.SendMessage("Your inventory is too full to hold any more ore.")
		return
	}
	spec := actionMining
	tin := event.ObjectID == objTinRock
	ore := itemCopperOre
	if tin {
		ore = itemTinOre
	}
	s.begin(p, "mining", spec.ticks, &spec, current == stepMineTin || current == stepMineCopper, func() {
		p.Inventory().Adds(ore, 1)
		xp(p, game.SkillMining, spec.xp)
		p.PerformAnimation(-1, 0)
		if snd := senderOf(p); snd != nil {
			snd.SendSound(spec.sound, 1, 0)
		}
		s.onMined(p, tin)
	})
}

func (s *state) onMined(p *game.Player, tin bool) {
	current := s.progress(p)
	inv := p.Inventory()
	if current == stepMineTin || current == stepMineCopper {
		haveTin := inv.GetAmount(itemTinOre) > 0
		haveCopper := inv.GetAmount(itemCopperOre) > 0
		next := stepMineTin
		switch {
		case haveTin && haveCopper:
			next = stepSmelt
		case haveTin:
			next = stepMineCopper
		}
		if next != current {
			s.setProgress(p, next)
		} else {
			s.render(p, current)
		}
	}
	ore, name := itemCopperOre, "copper"
	if tin {
		ore, name = itemTinOre, "tin"
	}
	s.showBoxes(p, []box{{item: ore, npc: -1, text: "You manage to mine some " + name + "."}}, nil)
}

// smelt: the furnace smelts the bronze bar straight away.
func (s *state) smelt(p *game.Player, event *plugins.ObjectInteractionEvent) {
	if s.progress(p) < stepSmelt {
		p.SendMessage("This is a furnace for smelting metal. You'll learn how to use it soon.")
		event.Handled = true
		return
	}
	inv := p.Inventory()
	if inv.GetAmount(itemTinOre) <= 0 || inv.GetAmount(itemCopperOre) <= 0 {
		return
	}
	event.Handled = true
	spec := actionSmelting
	s.begin(p, "smelting", spec.ticks, &spec, false, func() {
		if inv.GetAmount(itemTinOre) <= 0 || inv.GetAmount(itemCopperOre) <= 0 {
			return
		}
		p.PerformAnimation(spec.animation, 0)
		inv.DeleteNumber(itemTinOre, 1)
		inv.DeleteNumber(itemCopperOre, 1)
		inv.Adds(spec.product, 1)
		xp(p, game.SkillSmithing, spec.xp)
		s.advance(p, stepBarSmelted)
	})
}

func (s *state) smith(p *game.Player, event *plugins.ObjectInteractionEvent) {
	current := s.progress(p)
	if current < stepUseAnvil || !hasItem(p, itemHammer) {
		if current < stepBarSmelted {
			p.SendMessage("This is an anvil used for smithing. You'll learn how to use it soon.")
		} else {
			p.SendMessage("You need a hammer to work the metal with. Talk to the mining instructor to get one.")
		}
		event.Handled = true
		return
	}
	if s.advanceFrom(p, stepUseAnvil, stepSmithDagger) || current == stepSmithDagger {
		s.later(1, func() { s.showComponentHighlight(p, stepByValue[stepSmithDagger]) })
	}
}

func (s *state) onSkillsObject(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	if p == nil || !s.isActive(p) || !inTutorial(event.Location) {
		return
	}
	switch event.ObjectID {
	case objTree46, objTree47, objTree49:
		s.chop(p, event)
	case objOakTree9:
		p.SendMessage("You won't be able to chop oak trees until you have a Woodcutting level of 15.")
		event.Handled = true
	case objRange5:
		s.bake(p, event)
	case objCopperRock, objTinRock:
		s.mine(p, event)
	case objFurnace7:
		s.smelt(p, event)
	case objAnvil2:
		s.smith(p, event)
	}
}

// successEvent reads smithing:success / smelting:success by shape.
type successEvent struct {
	Player *game.Player
	ItemID int
}

func readSuccess(payload any) (*game.Player, int, bool) {
	switch ev := payload.(type) {
	case *struct {
		Player *game.Player
		ItemID int
	}:
		return ev.Player, ev.ItemID, true
	}
	// The smithing payloads are unexported structs with exported
	// Player/ItemID fields; read them by reflection.
	return reflectSuccess(payload)
}

func (s *state) registerSkills(api *plugins.Api) {
	api.OnObjectInteraction(s.onSkillsObject)
	api.OnNpcClick([]int{npcFishingSpot}, 1, s.fish)
	api.OnNpcClick([]int{npcFishingSpot}, 2, s.fish)
	api.OnItemOnItemNamed("Tinderbox", "Logs", s.lightFire, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItemNamed("Pot of flour", "Bucket of water", s.makeDough, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnObjectNamed("Raw shrimps", "Fire", s.cookShrimp, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnObjectNamed("Bread dough", "Range", func(event *plugins.ItemOnObjectEvent) bool {
		p := event.Player
		if p == nil || !s.isActive(p) || !atTutorial(p) {
			return false
		}
		return s.bake(p, &plugins.ObjectInteractionEvent{Player: p, ObjectID: event.ObjectID, Location: event.Location})
	}, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnCustomEvent("smelting:success", func(payload any) {
		if p, itemID, ok := readSuccess(payload); ok && itemID == itemBronzeBar && s.isActive(p) {
			s.advance(p, stepBarSmelted)
		}
	})
	api.OnCustomEvent("smithing:success", func(payload any) {
		if p, itemID, ok := readSuccess(payload); ok && itemID == itemBronzeDagger && s.isActive(p) && s.progress(p) >= stepUseAnvil {
			s.advance(p, stepMiningGate)
		}
	})
}
