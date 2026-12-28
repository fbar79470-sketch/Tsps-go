package warriorsguild

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dummies unit (Dummies.WarriorsGuild.js).
const (
	dummyAttackXP   = 15
	dummyTokens     = 2
	dummyStunTicks  = 3
	dummyFallAnim   = 4164
	dizzyGraphic    = 80
	dummyKeyIface   = 412
	catapultKeyIf   = 410
	scrollDummyObj  = 24908
	scrollCatObj    = 24909
	roomViewDist    = 15
	bonusStab       = 0
	bonusSlash      = 1
	bonusCrush      = 2
	catapultObject  = 23950
	catapultAnim    = 4157
	catapultDefXP   = 10
	catapultTokens  = 1
	stylesInterface = 411
	toplevelGroup   = 161
)

type dummyTile struct{ x, y, face int }

type dummyDef struct {
	id, hole int
	tiles    []dummyTile
	hits     func(ft *game.FightType) bool
}

func styleIs(want game.FightStyle) func(*game.FightType) bool {
	return func(ft *game.FightType) bool { return ft.Style == want }
}
func bonusIs(want int) func(*game.FightType) bool {
	return func(ft *game.FightType) bool { return ft.BonusType == want }
}

// dummies in Wiki order (accurate, slash, aggressive, controlled,
// crush, stab, defensive); controlled pops in two holes.
var dummies = []dummyDef{
	{23958, 23965, []dummyTile{{2856, 3554, 0}}, styleIs(game.FightStyleAccurate)},
	{23959, 24297, []dummyTile{{2858, 3554, 0}}, bonusIs(bonusSlash)},
	{23960, 24298, []dummyTile{{2860, 3553, 1}}, styleIs(game.FightStyleAggressive)},
	{23961, 24299, []dummyTile{{2860, 3551, 1}, {2855, 3552, 3}}, styleIs(game.FightStyleControlled)},
	{23962, 24300, []dummyTile{{2859, 3549, 2}}, bonusIs(bonusCrush)},
	{23963, 24301, []dummyTile{{2857, 3549, 2}}, bonusIs(bonusStab)},
	{23964, 24302, []dummyTile{{2855, 3550, 3}}, styleIs(game.FightStyleDefensive)},
}

func (g *guild) swapLoc(fromID, toID int, tile dummyTile) {
	objects := g.objectManager()
	if objects == nil {
		return
	}
	loc := game.Location{X: tile.x, Y: tile.y, Z: 0}
	from := objects.Get(fromID, loc)
	if from == nil {
		from = game.NewGameObject(fromID, loc, 10, tile.face, nil)
	}
	objects.Deregister(from, false)
	objects.Register(game.NewGameObject(toID, loc, 10, tile.face, nil), true)
}

func (g *guild) popDummy(d *dummyDef, up bool) {
	for _, tile := range d.tiles {
		if up {
			g.swapLoc(d.hole, d.id, tile)
		} else {
			g.swapLoc(d.id, d.hole, tile)
		}
	}
}

// tickDummies is Dummies.tick.
func (g *guild) tickDummies() {
	if g.dummyTick == 0 {
		g.dummy = &dummies[g.random(0, len(dummies)-1)]
		g.dummyTick = g.random(4, 15)
		g.hitBy = make(map[*game.Player]bool)
		g.popDummy(g.dummy, true)
	} else if g.dummyTick == 2 && g.dummy != nil {
		for _, p := range g.nearbyPlayers(2858, 3552, 0, roomViewDist) {
			if s := senderOf(p); s != nil {
				for _, tile := range g.dummy.tiles {
					s.SendObjectAnimation(g.dummy.id, tile.x, tile.y, 0, 10, tile.face, dummyFallAnim)
				}
			}
		}
	} else if g.dummyTick == 1 && g.dummy != nil {
		g.popDummy(g.dummy, false)
	}
	g.dummyTick--
}

func (g *guild) hitDummy(event *plugins.ObjectInteractionEvent) bool {
	isDummy := false
	for i := range dummies {
		if dummies[i].id == event.ObjectID {
			isDummy = true
		}
	}
	if !isDummy {
		return false
	}
	p := event.Player
	dummy := g.dummy
	if dummy == nil || dummy.id != event.ObjectID || g.dummyTick <= 1 {
		return true
	}
	if g.hitBy[p] {
		p.SendMessage("You already hit a dummy this turn.")
		return true
	}
	fightType := p.GetCombat().FightType()
	if fightType == nil || fightType.BonusType > bonusCrush {
		p.SendMessage("You can only use melee weapons in this minigame.")
		return true
	}
	g.hitBy[p] = true
	right := dummy.hits(fightType)
	p.PerformAnimation(fightType.Animation, 0)
	g.later(p, 1, func() {
		if right {
			p.Skills().AddExperiences(game.SkillAttack, dummyAttackXP)
			g.credit(p, dummyTokens)
			p.SendMessage("You whack the dummy successfully!")
			return
		}
		p.SendMessage("You whack the dummy with the wrong attack style.")
		p.PerformGraphic(dizzyGraphic, graphicHeightHi, 0)
		if q := p.MovementQueue(); q != nil {
			q.Reset(true)
		}
		p.GetTimers().Registers(game.TimerKeyStun, dummyStunTicks)
	})
	return true
}

func (g *guild) viewScroll(event *plugins.ObjectInteractionEvent) bool {
	s := senderOf(event.Player)
	if s == nil {
		return false
	}
	switch event.ObjectID {
	case scrollDummyObj:
		s.SendInterface(dummyKeyIface)
		return true
	case scrollCatObj:
		s.SendInterface(catapultKeyIf)
		return true
	}
	return false
}

// Catapult unit (Catapult.WarriorsGuild.js).

var (
	catapultTarget = game.Location{X: 2842, Y: 3545, Z: 1}
	catapultLaunch = game.Location{X: 2842, Y: 3554, Z: 1}
	catapultTile   = game.Location{X: 2840, Y: 3552, Z: 1}
)

type catShot struct {
	name                 string
	graphic, block, fall int
}

var catShots = []catShot{
	{"spiky ball", 679, 4169, 4172},
	{"flung anvil", 680, 4168, 4173},
	{"slashing blades", 681, 4171, 4174},
	{"magic missile", 682, 4170, 4175},
}

var styleButtons = []int{6, 8, 10, 12}

func styleButtonUIDs() []int {
	uids := make([]int, len(styleButtons))
	for i, child := range styleButtons {
		uids[i] = (stylesInterface << 16) | child
	}
	return uids
}

var hiddenTabs = [][2]int{{78, 629}, {81, 541}, {82, 218}, {87, 116}, {88, 216}, {89, 239}}

func onTarget(p *game.Player) bool { return p.Location() == catapultTarget }

func holdsShield(p *game.Player) bool { return wearing(p, game.ShieldSlot, defensiveShield) }

func hasShield(p *game.Player) bool {
	return holdsShield(p) || p.Inventory().Contains(defensiveShield)
}

func (g *guild) showStyles(p *game.Player) {
	if s := senderOf(p); s != nil {
		for _, tab := range hiddenTabs {
			s.CloseSubInterface((toplevelGroup << 16) | tab[0])
		}
		s.SendTabInterface(80, stylesInterface)
	}
	g.shielded[p] = true
}

func (g *guild) restoreTabs(p *game.Player) {
	if s := senderOf(p); s != nil {
		s.SendTabInterface(80, 387)
		for _, tab := range hiddenTabs {
			s.SendTabInterface(tab[0], tab[1])
		}
	}
	p.Equipment().RefreshItems()
	delete(g.shielded, p)
	delete(g.stances, p)
}

func takeShieldOff(p *game.Player) {
	if p.Inventory().GetFreeSlots() == 0 {
		return
	}
	p.Equipment().SetItem(game.ShieldSlot, game.NewItem(-1, 0))
	p.Inventory().Adds(defensiveShield, 1)
	p.Equipment().RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

// watchShield is Catapult.watchShield (per player-process).
func (g *guild) watchShield(p *game.Player) {
	if holdsShield(p) && !onTarget(p) {
		takeShieldOff(p)
	}
	showing := g.shielded[p]
	if holdsShield(p) && onTarget(p) {
		if !showing {
			g.showStyles(p)
		}
	} else if showing {
		g.restoreTabs(p)
	}
}

func (g *guild) chooseStance(event *plugins.InterfaceActionClickEvent) bool {
	child := event.ButtonID & 0xffff
	for i, button := range styleButtons {
		if button == child {
			g.stances[event.Player] = i
			return true
		}
	}
	return false
}

func (g *guild) defend(p *game.Player, shot *catShot) {
	if !holdsShield(p) {
		g.playTranscript(p, gamfredNPC, "standing-on-the-marker-without-a-shield")
		steps := [][2]int{{-1, 0}, {0, 1}, {1, 0}}
		step := steps[g.random(0, 2)]
		stepToward(p.MovementQueue(), p.Location(), step[0], step[1])
		return
	}
	stance, chosen := g.stances[p]
	shotIndex := -1
	for i := range catShots {
		if &catShots[i] == shot {
			shotIndex = i
		}
	}
	if chosen && stance == shotIndex {
		p.PerformAnimation(shot.block, 0)
		p.Skills().AddExperiences(game.SkillDefence, catapultDefXP)
		g.credit(p, catapultTokens)
		p.SendMessage("You successfully defend against the " + shot.name + ".")
	} else {
		p.PerformAnimation(shot.fall, 0)
		damage(p, g.random(1, 5))
		p.SendMessage("You fail defending against the " + shot.name + ".")
	}
}

// fireCatapult is Catapult.fire (8-tick cycle).
func (g *guild) fireCatapult() {
	tick := g.catTick % 8
	g.catTick++
	switch tick {
	case 0:
		objects := g.objectManager()
		if objects == nil {
			return
		}
		catapult := objects.Get(catapultObject, catapultTile)
		if catapult == nil {
			return
		}
		for _, p := range g.nearbyPlayers(catapultTile.X, catapultTile.Y, 1, roomViewDist) {
			if s := senderOf(p); s != nil {
				s.SendObjectAnimation(catapult.ID(), catapultTile.X, catapultTile.Y, 1, catapult.Type(), catapult.Face(), catapultAnim)
			}
		}
	case 3:
		g.catShot = &catShots[g.random(0, len(catShots)-1)]
		for _, p := range g.nearbyPlayers(catapultTile.X, catapultTile.Y, 1, roomViewDist) {
			if s := senderOf(p); s != nil {
				s.SendProjectile(catapultLaunch, catapultTarget, 0, 100, g.catShot.graphic, 60, 15, -1, 40, 5, 0, -1)
			}
		}
	case 6:
		if g.catShot != nil {
			for _, p := range g.nearbyPlayers(catapultTarget.X, catapultTarget.Y, 1, 0) {
				g.defend(p, g.catShot)
			}
			g.catShot = nil
		}
	}
}

func (g *guild) claimShield(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	ask := talkStep{player: "May I have a shield please?"}
	switch {
	case hasShield(p):
		g.talk(p, []talkStep{ask, {npc: gamfredNPC, statement: "Silly muffin, you have one already!"}})
	case p.Inventory().GetFreeSlots() == 0:
		g.talk(p, []talkStep{ask, {npc: gamfredNPC, statement: "I'd be happy ta give you a shield but you've no space for it."}})
	default:
		g.talk(p, []talkStep{ask, {npc: gamfredNPC, statement: "Of course!"}, {action: func() {
			p.SendMessage("The dwarf hands you a large shield.")
			p.Inventory().Adds(defensiveShield, 1)
		}}})
	}
	return true
}

// Chatter unit (Chatter.WarriorsGuild.js).

var shanomiLines = []string{
	"Think not dishonestly.",
	"The Way in training is.",
	"Acquainted with every art become.",
	"Ways of all professions know you.",
	"Gain and loss between you must distinguish.",
	"Judgment and understanding for everything develop you must.",
	"Those things which cannot be seen, perceive them.",
	"Trifles pay attention even to.",
	"Do nothing which is of no use.",
	"Way of the Warrior this is.",
}

var kamfreenaLines = []string{
	"Life isn't fair, that doesn't mean you can't win.",
	"Be master of your mind rather than mastered by your mind.",
	"A reflection on a pool of water does not reveal its depth.",
	"When you aim for perfection, you discover it's a moving target.",
	"He who speaks in anger makes his anger heard, but his words forgotten.",
	"Patience and persistence can bring down the tallest trees.",
}

// speaker finds a guild NPC through any tracked player's local list.
func (g *guild) speaker(npcID int) *game.NPC {
	for p := range g.players {
		if npc := g.npcNear(p, npcID); npc != nil {
			return npc
		}
	}
	return nil
}

func (g *guild) chatter() {
	g.chatterTicks++
	if g.chatterTicks%15 == 0 {
		if npc := g.speaker(shanomiNPC); npc != nil {
			npc.ForceChat(shanomiLines[g.shanomiLine%len(shanomiLines)])
		}
		g.shanomiLine++
	}
	if g.chatterTicks%50 == 0 {
		if npc := g.speaker(kamfreenaNPC); npc != nil {
			npc.ForceChat(kamfreenaLines[g.random(0, len(kamfreenaLines)-1)])
		}
	}
}
