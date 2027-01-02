package tearsofguthix

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Inside the Tears of Guthix cave. Juna hands over a stone
// bowl that needs both hands and lets the player past her;
// they have one tick per quest point. Collecting from a
// weeping wall goes on every tick until the player moves: a
// blue stream adds a tear, a green one takes one away, and it
// carries on through the stream changing colour. When time
// runs out (or they ask Juna to leave) they walk out past her
// and drink: per tear, min(60, 10 + floor(XP / 27) / 10) XP
// in their lowest skill, 10% more with the hard Lumbridge &
// Draynor Diary. Leaving any other way (death, logout) drinks
// nothing and leaves the week's visit unused.
//
// A quest-goal run (Options.Goal, Death to the Dorgeshuun):
// no time limit, nothing drunk, and the week's visit is not
// used. Reaching the goal walks the player out and calls
// OnGoal; leaving early drinks nothing and keeps nothing.

var bowlAnimations = []int{2040, 823, 2041, 2041, 2041, 2041, 2042} // tog_ready/walk/run_bowl

const (
	leanForwardAnim = 2043 // tog_lean_forward_bowl
	leanBackAnim    = 2044 // tog_lean_back_bowl
	drinkAnim       = 2045 // tog_drink_bowl
	junaOpenAnim    = 2055 // tog_snake_openclose

	soundBlue  = 1794
	soundGreen = 1793
	soundJuna  = 1797
	soundDrink = 1796

	cavePlane = 2

	// Ticks the walk out may take before the player is put
	// outside anyway.
	walkOutTicks = 12
	drinkTicks   = 2

	diaryTask       = "collect-at-least-100-tears-of-guthix-in-one-visi"
	diaryTears      = 100
	diaryBonusMsg   = "<col=dc143c>You are awarded an additional 10% experience for completing the hard Lumbridge achievement diary.</col>"
	toplevelGroup   = 161
	tearsPanelGroup = 276 // tog_sidepanel
	equipmentTab    = 80
	equipmentGroup  = 387
	equipmentTabIdx = 4
	switchTabScript = 915
	combatTabSlot   = 76
	magicTabSlot    = 82
)

var (
	junaTile    = game.Location{X: 3252, Y: 9516, Z: cavePlane}
	outsideTile = game.Location{X: 3251, Y: 9516, Z: cavePlane}
	insideTile  = game.Location{X: 3253, Y: 9517, Z: cavePlane}
	centreTile  = game.Location{X: 3257, Y: 9517, Z: cavePlane}
	// caveBounds is the cave proper; the visit's area boundary
	// also covers the outside tile the player walks out to.
	caveMinX, caveMaxX = 3253, 3261
	caveMinY, caveMaxY = 9514, 9520
)

// hiddenTabs are the toplevel side tabs hidden while
// collecting: {slot, group}. The equipment tab shows the
// tears panel instead.
var hiddenTabs = [][2]int{
	{77, 320}, {78, 629}, {79, 149}, {81, 541}, {83, 707},
	{84, 109}, {86, 182}, {87, 116}, {88, 216}, {89, 239},
}

type visit struct {
	area        *game.PrivateArea
	tears       int
	ticksLeft   int // quest points at entry; unused on a goal run
	leaving     bool
	wall        int // collecting wall index, -1 when not collecting
	collectTile game.Location
	entryQP     int
	entryXP     int
	goal        int
	onGoal      func(player *game.Player)
	reached     bool
}

func inCave(p *game.Player) bool {
	at := p.Location()
	return at.Z == cavePlane && at.X >= caveMinX && at.X <= caveMaxX &&
		at.Y >= caveMinY && at.Y <= caveMaxY
}

func (s *state) isPlaying(p *game.Player) bool {
	_, ok := s.games[p]
	return ok
}

// isQuestRun: collecting for a quest goal rather than the
// weekly minigame.
func (s *state) isQuestRun(p *game.Player) bool {
	g := s.games[p]
	return g != nil && g.goal > 0
}

// --- Rewards

// xpPerTear: min(60, 10 + floor(xp / 27) / 10) (Wiki).
func xpPerTear(xp int) float64 {
	return math.Min(60, 10+float64(xp/27)/10)
}

type skillInfo struct {
	id      int
	message string
}

// skillOrder: if skills share the least XP, the first here
// wins (Wiki, from November 2025).
var skillOrder = []skillInfo{
	{game.SkillAttack, "You feel a brief surge of aggression!"},
	{game.SkillStrength, "Your muscles bulge!"},
	{game.SkillRanged, "Your aim improves."},
	{game.SkillMagic, "You feel magical power coursing through your body."},
	{game.SkillDefence, "You feel very defensive!"},
	{game.SkillHitpoints, "You feel more healthy."},
	{game.SkillPrayer, "You suddenly feel very close to the gods."},
	{game.SkillAgility, "You feel very nimble."},
	{game.SkillHerblore, "You gain a deep understanding of all kinds of strange plants."},
	{game.SkillThieving, "You feel your respect for others' property slipping away."},
	{game.SkillCrafting, "Your fingers feel nimble and suited to delicate work."},
	{game.SkillRunecrafting, "You gain a deep understanding of runes."},
	{game.SkillMining, "You gain a deep understanding of the stones of the earth."},
	{game.SkillSmithing, "You gain a deep understanding of metal."},
	{game.SkillFishing, "You gain a deep understanding of the creatures of the sea."},
	{game.SkillCooking, "You have a brief urge to cook some food."},
	{game.SkillFiremaking, "You have a brief urge to set light to something!"},
	{game.SkillWoodcutting, "You gain a deep understanding of the trees in the forest."},
	{game.SkillFletching, "You gain a deep understanding of wooden sticks."},
	{game.SkillSlayer, "You gain a deep understanding of many strange creatures."},
	{game.SkillFarming, "You gain a deep understanding of the cycles of nature."},
	{game.SkillConstruction, "You feel homesick."},
	{game.SkillHunter, "You briefly experience the joy of the hunt."},
	{game.SkillSailing, "You gain a deep understanding of navigating the sea."},
}

// Skills the tears skip until the player can train them.
var skillUnlocks = map[int]struct {
	quest string
	stage int
}{
	game.SkillRunecrafting: {quest: "rune_mysteries", stage: 6},
	game.SkillHerblore:     {quest: "druidic_ritual", stage: 4},
	// Wiki: Sailing requires completing the Pandemonium quest.
	game.SkillSailing: {quest: "pandemonium", stage: 50},
}

func (s *state) canTrain(p *game.Player, skill int) bool {
	if unlock, ok := skillUnlocks[skill]; ok {
		return questStage(p, unlock.quest) >= unlock.stage
	}
	if skill != game.SkillConstruction {
		return true
	}
	request := map[string]any{"player": p, "owns": false}
	s.emitEvent("construction:owns-house", request)
	owns, _ := request["owns"].(bool)
	return owns
}

// lowestSkill is the trainable skill with the least XP, ties
// broken by skillOrder.
func (s *state) lowestSkill(p *game.Player) (skillInfo, int, bool) {
	var lowest skillInfo
	lowestXP := math.MaxInt
	found := false
	for _, info := range skillOrder {
		if !s.canTrain(p, info.id) {
			continue
		}
		xp := p.Skills().Experience(info.id)
		if xp < lowestXP {
			lowest, lowestXP, found = info, xp, true
		}
	}
	return lowest, lowestXP, found
}

func (s *state) hasDiaryBonus(p *game.Player) bool {
	request := map[string]any{
		"player": p, "diary": "lumbridge", "tier": "hard", "complete": false,
	}
	s.emitEvent("diary:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (s *state) drink(p *game.Player, g *visit) {
	p.PerformAnimation(drinkAnim, 0)
	game.SendSoundEffect(p, soundDrink, 1, 0, 1)
	s.later(drinkTicks, func() {
		if s.games[p] != g {
			return
		}
		if lowest, xp, ok := s.lowestSkill(p); ok && g.tears > 0 {
			bonus := s.hasDiaryBonus(p)
			multiplier := 1.0
			if bonus {
				multiplier = 1.1
			}
			amount := math.Round(xpPerTear(xp)*float64(g.tears)*multiplier*10) / 10
			p.Skills().AddExperiences(lowest.id, int(amount))
			p.SendMessage(lowest.message)
			if bonus {
				p.SendMessage(diaryBonusMsg)
			}
		}
		if g.tears >= diaryTears {
			s.emitEvent("diary:task", map[string]any{
				"player": p, "diary": "lumbridge", "task": diaryTask,
			})
		}
		noteDrink238(p, g.tears)
		best := max(g.tears, attrNumber(p, personalBestAttribute))
		p.SetAttribute(personalBestAttribute, best)
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(personalBestVarbit, best)
		}
		p.SetAttribute(lastVisitAttribute, map[string]any{
			"day": s.today(), "questPoints": g.entryQP, "totalXp": g.entryXP,
		})
		s.cleanUp(p)
	})
}

// --- The panel and the bowl

func showPanel(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.CloseSubInterface((toplevelGroup << 16) | combatTabSlot)
	snd.CloseSubInterface((toplevelGroup << 16) | magicTabSlot)
	for _, tab := range hiddenTabs {
		snd.CloseSubInterface((toplevelGroup << 16) | tab[0])
	}
	snd.SendTabInterface(equipmentTab, tearsPanelGroup)
	snd.SendInterfaceScriptArgs(switchTabScript, []int{equipmentTabIdx})
}

func (s *state) restoreTabs(p *game.Player) {
	snd := senderOf(p)
	if snd != nil {
		snd.SendTabInterface(0, 593)
		snd.SendTabInterface(6, p.Spellbook().InterfaceID())
		snd.SendTabInterface(equipmentTab, equipmentGroup)
		for _, tab := range hiddenTabs {
			snd.SendTabInterface(tab[0], tab[1])
			snd.SendGameframeTabSetup(tab[1])
			s.emitEvent("gameframe:tab-mounted", map[string]any{"player": p, "group": tab[1]})
		}
	}
	if p.Inventory() != nil {
		p.Inventory().RefreshItems()
	}
	if p.Equipment() != nil {
		p.Equipment().RefreshItems()
	}
}

func holdBowl(p *game.Player, held bool) {
	equipment := p.Equipment()
	if equipment == nil {
		return
	}
	if held {
		equipment.SetItem(game.WeaponSlot, game.NewItem(stoneBowlID, 1))
	} else if equipment.ItemAt(game.WeaponSlot).ID() == stoneBowlID {
		equipment.SetItem(game.WeaponSlot, game.NewItem(-1, 0))
	}
	if held {
		p.SetRenderAnimations(bowlAnimations)
	} else {
		p.SetRenderAnimations(nil)
	}
	equipment.RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

func (s *state) cleanUp(p *game.Player) {
	g := s.games[p]
	delete(s.games, p)
	if g != nil && g.area.HasMember(p) {
		g.area.Leave(p, false)
	}
	if q := p.MovementQueue(); q != nil {
		q.SetIgnoreClipping(false)
	}
	holdBowl(p, false)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(tearsVarbit, 0)
		snd.SendVarbit(collectingVarbit, 0)
		snd.SendVarbit(countdownVarbit, 0)
	}
	s.restoreTabs(p)
}

// --- Walking in and out past Juna

func (s *state) openJuna(p *game.Player) {
	if mgr := s.objectManager(); mgr != nil {
		if juna := mgr.Get(junaLocID, junaTile); juna != nil {
			if snd := senderOf(p); snd != nil {
				loc := juna.Location()
				snd.SendObjectAnimation(juna.ID(), loc.X, loc.Y, loc.Z,
					juna.Type(), juna.Face(), junaOpenAnim)
			}
		}
	}
	game.SendSoundEffect(p, soundJuna, 1, 0, 1)
}

// walkPast queues straight steps through Juna's tile, which
// the map blocks.
func walkPast(p *game.Player, tiles ...game.Location) {
	movement := p.MovementQueue()
	if movement == nil {
		return
	}
	movement.SetIgnoreClipping(true)
	movement.Reset(true)
	for _, step := range tiles {
		movement.AddSteps(step)
	}
}

// enter: Juna lets the player in.
func (s *state) enter(p *game.Player, options Options) {
	if p == nil || s.isPlaying(p) {
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	if s.streams == nil {
		s.startStreams()
	}
	goal := max(0, options.Goal)
	g := &visit{
		tears:     0,
		ticksLeft: questPoints(p),
		wall:      -1,
		entryQP:   questPoints(p),
		entryXP:   totalXP(p),
		goal:      goal,
		onGoal:    options.OnGoal,
	}
	g.area = s.createCave(g)
	s.games[p] = g
	g.area.Enter(p)
	for i := range walls {
		s.drawWall(i, s.streams.colourAt(i), g.area)
	}
	holdBowl(p, true)
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(tearsVarbit, 0)
		snd.SendVarbit(collectingVarbit, 1)
		countdown := questPoints(p)
		if goal > 0 {
			countdown = 0
		}
		snd.SendVarbit(countdownVarbit, countdown)
	}
	showPanel(p)
	s.openJuna(p)
	walkPast(p, outsideTile, insideTile, centreTile)
}

// finish: time is up, or the player asked Juna to let them
// out: walk out and drink.
func (s *state) finish(p *game.Player) {
	g := s.games[p]
	if g == nil || g.leaving {
		return
	}
	g.leaving = true
	stopCollecting(p, g)
	if snd := senderOf(p); snd != nil {
		snd.SendInterfaceRemoval()
	}
	s.openJuna(p)
	walkPast(p, insideTile, outsideTile)
	s.later(walkOutTicks, func() {
		if s.games[p] == g && inCave(p) {
			game.MovePlayerTo(p, outsideTile)
		}
	})
}

// --- Collecting

func stopCollecting(p *game.Player, g *visit) {
	if g.wall < 0 {
		return
	}
	g.wall = -1
	p.PerformAnimation(leanBackAnim, 0)
}

// collectFrom: collect-from on a weeping wall keeps
// collecting each tick until the player moves.
func (s *state) collectFrom(e *plugins.ObjectInteractionEvent) bool {
	p := e.Player
	g := s.games[p]
	if g == nil || g.leaving || !inCave(p) {
		return true
	}
	g.wall = wallAt(e.Location.X, e.Location.Y)
	g.collectTile = p.Location()
	face := game.Location{X: e.Location.X, Y: e.Location.Y, Z: cavePlane}
	p.SetPositionToFace(&face)
	return true
}

func (s *state) collectTick(p *game.Player, g *visit) {
	moved := (p.MovementQueue() != nil && p.MovementQueue().Size() > 0) ||
		!p.Location().Equals(g.collectTile)
	if moved {
		stopCollecting(p, g)
		return
	}
	c := s.streams.colourAt(g.wall)
	switch c {
	case blue:
		g.tears++
	case green:
		g.tears = max(0, g.tears-1)
	}
	if c != none {
		sound := soundGreen
		if c == blue {
			sound = soundBlue
		}
		game.SendSoundEffect(p, sound, 1, 0, 1)
	}
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(tearsVarbit, g.tears)
	}
	p.PerformAnimation(leanForwardAnim, 0)
}

// --- The cave as an Area

func (s *state) createCave(g *visit) *game.PrivateArea {
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(outsideTile.X, caveMaxX, caveMinY, caveMaxY, cavePlane),
	})
	area.Area.ProcessHook = func(actor game.AreaActor) {
		player := actor.AsPlayer()
		if player == nil || s.games[player] != g {
			return
		}
		if g.leaving {
			if player.Location().Equals(outsideTile) {
				area.Leave(player, false)
			}
			return
		}
		if inCave(player) && player.MovementQueue() != nil {
			player.MovementQueue().SetIgnoreClipping(false)
		}
		if g.wall >= 0 {
			s.collectTick(player, g)
		}
		if g.goal > 0 {
			if g.tears >= g.goal {
				g.reached = true
				s.finish(player)
			}
			return
		}
		g.ticksLeft--
		if snd := senderOf(player); snd != nil {
			snd.SendVarbit(countdownVarbit, max(0, g.ticksLeft))
		}
		if g.ticksLeft <= 0 {
			s.finish(player)
		}
	}
	area.Area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		player := actor.AsPlayer()
		var g *visit
		if player != nil {
			g = s.games[player]
		}
		// PrivateArea.postLeave: remove, destroy when empty.
		area.Remove(actor)
		if len(area.Area.GetPlayers()) == 0 {
			area.Destroy()
		}
		if player == nil || g == nil {
			return
		}
		walkedOut := g.leaving && !logout &&
			player.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
			player.Location().Equals(outsideTile)
		if g.goal > 0 {
			// A quest run drinks nothing and leaves the weekly
			// visit untouched.
			s.cleanUp(player)
			if walkedOut && g.reached && g.onGoal != nil {
				g.onGoal(player)
			}
		} else if walkedOut {
			s.drink(player, g)
		} else {
			s.cleanUp(player)
		}
	}
	no := false
	area.Area.CanTeleportHook = func(*game.Player, int, any) *bool { return &no }
	return area
}

// logout: logging out mid-game drinks nothing; the player
// starts outside next time.
func (s *state) logout(p *game.Player) {
	if p == nil {
		return
	}
	if s.isPlaying(p) {
		s.cleanUp(p)
	}
	if inCave(p) {
		p.SetLocation(outsideTile)
	}
}

func (s *state) caveLogin(p *game.Player) {
	if p == nil {
		return
	}
	if inCave(p) {
		game.MovePlayerTo(p, outsideTile)
	}
	if p.Equipment() != nil && p.Equipment().ItemAt(game.WeaponSlot).ID() == stoneBowlID {
		holdBowl(p, false)
	}
	if best := attrNumber(p, personalBestAttribute); best > 0 {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(personalBestVarbit, best)
		}
	}
}

func (s *state) death(p *game.Player) {
	if p != nil && s.isPlaying(p) {
		s.cleanUp(p)
	}
}

func (s *state) shutdown() {
	for p := range s.games {
		s.logout(p)
	}
}
