package warriorsguild

import (
	"strconv"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ShotPut unit (ShotPut.WarriorsGuild.js).
const (
	heavyDoorNorth   = 15658
	heavyDoorSouth   = 15659
	doorStrength     = 50
	doorPushAnim     = 4188
	pickUpAnim       = 827
	shotGraphic      = 690
	grindAnim        = 364
	minRunEnergy     = 5
	dustedBonus      = 5
	kegPickUpAnim    = 4180
	kegPickUpTicks   = 2
	maxKegs          = 5
	kegFallBase      = 689
	kegDrainEvery    = 10
	kegDrain         = 9
	oneBarrel        = oneBarrelItem
	shotPile18Object = 15664
	shotPile22Object = 15665
)

var distanceThresholds = []int{58, 71, 84, 97, 110, 124, 137, 150, 163, 176, 190, 203, 216}

type throwStyle struct {
	name, message string
	bonus, anim   int
	delay         int
}

var throwStyles = []throwStyle{
	{"Standing throw", "You throw the shot as hard as you can.", 30, 4181, 100},
	{"Step and throw", "You take a step and throw the shot as hard as you can.", 20, 4182, 50},
	{"Spin and throw", "You spin around and release the shot.", 10, 4183, 100},
}

var landMessages = []string{
	"The shot is perfectly thrown and gently drops to the floor.",
	"The shot drops to the floor.",
	"The shot falls from the air like a brick, landing with a sickening thud.",
}

type shotLane struct {
	pile, weight, shot, tokens, ref int
	at                              game.Location
}

var shotLanes = []shotLane{
	{shotPile18Object, 18, shot18Item, 1, refNorthNPC, game.Location{X: 2861, Y: 3553, Z: 1}},
	{shotPile22Object, 22, shot22Item, 3, refSouthNPC, game.Location{X: 2861, Y: 3547, Z: 1}},
}

func laneFor(objectID int) *shotLane {
	for i := range shotLanes {
		if shotLanes[i].pile == objectID {
			return &shotLanes[i]
		}
	}
	return nil
}

// throwPower / throwDistance are ShotPut's Wiki formula.
func throwPower(strength int, energy float64, style throwStyle, dusted bool, weight int) float64 {
	power := float64(strength) + energy + float64(style.bonus) - float64(weight)
	if dusted {
		power += dustedBonus
	}
	return power
}

func throwDistance(power float64) int {
	distance := 1
	for _, threshold := range distanceThresholds {
		if power >= float64(threshold) {
			distance++
		}
	}
	if distance > 14 {
		distance = 14
	}
	return distance
}

func (g *guild) pushHeavyDoor(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != heavyDoorNorth && event.ObjectID != heavyDoorSouth {
		return false
	}
	p := event.Player
	if baseLevel(p, game.SkillStrength) < doorStrength {
		p.SendMessage("You need a Strength level of 50 to open this door.")
		return true
	}
	p.PerformAnimation(doorPushAnim, 0)
	p.SendMessage("The doors creak slowly open - you rush through before they close behind you.")
	roll := g.roll()
	xp := 0
	if event.ObjectID == heavyDoorNorth {
		switch {
		case roll < 0.25:
			xp = 0
		case roll < 0.5:
			xp = 1
		default:
			xp = g.random(2, 11)
		}
	} else if roll < 0.57 {
		xp = 1
	}
	if xp > 0 {
		p.Skills().AddExperiences(game.SkillStrength, xp)
	}
	loc := event.Location
	east := p.Location().X <= loc.X
	dest := game.Location{X: loc.X, Y: loc.Y, Z: loc.Z}
	if east {
		dest.X++
	}
	g.later(p, 1, func() { g.crossDoor(p, dest) })
	return true
}

func (g *guild) routeToLane(event *plugins.ObjectRouteEvent) {
	if lane := laneFor(event.ObjectID); lane != nil {
		dest := lane.at
		event.Destination = &dest
	}
}

func faceLane(p *game.Player, lane *shotLane) {
	target := game.Location{X: lane.at.X + 3, Y: lane.at.Y, Z: lane.at.Z}
	p.SetPositionToFace(&target)
}

func handsBusy(p *game.Player) bool {
	for _, slot := range []int{game.WeaponSlot, game.ShieldSlot, game.HandsSlot} {
		if p.Equipment().ItemAt(slot).ID() > 0 {
			return true
		}
	}
	return false
}

func (g *guild) takeShot(event *plugins.ObjectInteractionEvent) bool {
	lane := laneFor(event.ObjectID)
	if lane == nil {
		return false
	}
	p := event.Player
	if handsBusy(p) {
		p.SendMessage("You must have both your hands completely free to throw a shot.")
		return true
	}
	if p.Location() != lane.at {
		return true
	}
	if p.GetRunEnergy() < minRunEnergy {
		p.SendMessage("You're too tired to throw the shot.")
		return true
	}
	p.PerformAnimation(pickUpAnim, 0)
	faceLane(p, lane)
	g.later(p, 1, func() {
		var pairs []any
		for _, style := range throwStyles {
			style := style
			pairs = append(pairs, style.name, func() { g.throwShot(p, lane, style) })
		}
		if g.prompt != nil {
			g.prompt(p, "Choose your style", pairs...)
		} else if g.api != nil {
			g.api.SendMultiChatboxPrompt(p, "Choose your style", pairs...)
		}
	})
	return true
}

func (g *guild) throwShot(p *game.Player, lane *shotLane, style throwStyle) {
	if p.Location() != lane.at {
		return
	}
	if s := senderOf(p); s != nil {
		s.SendInterfaceRemoval()
	}
	dusted := p.GetAttribute(dustedAttr) == true
	p.SetAttribute(dustedAttr, false)
	energy := p.GetRunEnergy()
	power := throwPower(baseLevel(p, game.SkillStrength), energy, style, dusted, lane.weight)
	faceLane(p, lane)
	p.SendMessage("You take a deep breath and prepare yourself.")
	g.later(p, 1, func() {
		p.SendMessage(style.message)
		p.PerformAnimation(style.anim, 0)
	})
	g.later(p, 2, func() {
		p.SetRunEnergy(energy - power*0.1)
		if g.roll() >= power/250 {
			p.SendMessage("You fumble and drop the shot onto your toe. Ow!")
			damage(p, 1)
			return
		}
		distance := throwDistance(power)
		landing := game.Location{X: lane.at.X + distance, Y: lane.at.Y, Z: lane.at.Z}
		flight := style.delay + distance*10
		if s := senderOf(p); s != nil {
			s.SendProjectile(p.Location(), landing, 0, flight, shotGraphic, 30, 0, -1, style.delay, 15, 0, -1)
		}
		g.later(p, (flight+29)/30, func() { g.landShot(p, lane, distance, power, landing) })
	})
}

func (g *guild) landShot(p *game.Player, lane *shotLane, distance int, power float64, landing game.Location) {
	if roll := g.random(0, 15); roll < len(landMessages) {
		p.SendMessage(landMessages[roll])
	}
	if registerGroundItem != nil {
		registerGroundItem(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, landing,
			lane.shot, 1, nil, false, -1, false, nil))
	}
	p.Skills().AddExperiences(game.SkillStrength, int(power*0.7))
	g.credit(p, lane.tokens+distance)
	g.npcSays(p, lane.ref, "Well done. You threw the shot "+strconv.Itoa(distance)+" yard"+plural(distance)+"!")
}

func (g *guild) keepShotsInRoom(event *plugins.GroundItemPickupEvent) {
	for i := range shotLanes {
		if shotLanes[i].shot == event.GroundItemID {
			g.npcSays(event.Player, shotLanes[i].ref, "Hey! You can't take that, it's guild property. Take one from the pile.")
			event.Handled = true
			return
		}
	}
}

func (g *guild) grindAshes(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	p.PerformAnimation(grindAnim, 0)
	p.Inventory().DeleteNumber(ashesItem, 1)
	p.Inventory().Adds(groundAshesItem, 1)
	return true
}

func (g *guild) dustHands(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	p.Inventory().DeleteNumber(groundAshesItem, 1)
	p.SetAttribute(dustedAttr, true)
	p.SendMessage("You dust your hands with the finely ground ash.")
	return true
}

// Kegs unit (Kegs.WarriorsGuild.js).

// kegVarbits maps keg loc id -> hide varbit.
var kegVarbits = map[int]int{15669: 2253, 15670: 2254, 15671: 2255, 15672: 2256, 15673: 2252}

func kegObjectIDs() []int { return []int{15669, 15670, 15671, 15672, 15673} }

type kegState struct {
	kegs, ticks int
	taken       map[int]bool
}

func inKegRoom(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 1 && loc.X >= 2861 && loc.X <= 2878 && loc.Y >= 3535 && loc.Y <= 3543
}

func setHead(p *game.Player, itemID int) {
	amount := 0
	if itemID > 0 {
		amount = 1
	}
	p.Equipment().SetItem(game.HeadSlot, game.NewItem(itemID, amount))
	p.Equipment().RefreshItems()
	p.Flags = p.Flags.Set(game.FlagAppearance)
}

func (g *guild) wearingInTheWay(p *game.Player) bool {
	slots := []int{game.WeaponSlot, game.ShieldSlot, game.HandsSlot}
	if g.balancing[p] == nil {
		slots = append(slots, game.HeadSlot)
	}
	for _, slot := range slots {
		if p.Equipment().ItemAt(slot).ID() > 0 {
			return true
		}
	}
	return false
}

func refuseWorn(p *game.Player) {
	p.SendMessage("You must have both your hands as well as your head completely free to balance kegs.")
}

func (g *guild) pickUpKeg(event *plugins.ObjectInteractionEvent) bool {
	varbit, ok := kegVarbits[event.ObjectID]
	if !ok {
		return false
	}
	p := event.Player
	if g.wearingInTheWay(p) {
		refuseWorn(p)
		return true
	}
	if state := g.balancing[p]; state != nil && state.taken[event.ObjectID] {
		return true
	}
	p.PerformAnimation(kegPickUpAnim, 0)
	objectID := event.ObjectID
	g.later(p, kegPickUpTicks, func() {
		if !inKegRoom(p) {
			return
		}
		if g.wearingInTheWay(p) {
			refuseWorn(p)
			return
		}
		state := g.balancing[p]
		if state == nil {
			state = &kegState{taken: make(map[int]bool)}
		}
		if state.taken[objectID] || state.kegs >= maxKegs {
			return
		}
		state.kegs++
		state.taken[objectID] = true
		g.balancing[p] = state
		if s := senderOf(p); s != nil {
			s.SendVarbit(varbit, 1)
		}
		setHead(p, oneBarrel+state.kegs-1)
		// Balance render animations: no Go state (package doc).
		if jimmy := g.npcNear(p, jimmyNPC); jimmy != nil {
			if state.kegs <= 3 {
				jimmy.ForceChat("Ya got no chance o' beatin' me " + p.GetDisplayName() + "!")
			} else {
				jimmy.ForceChat("No one's stronger than me, 'speshly not " + p.GetDisplayName() + "!")
			}
		}
	})
	return true
}

func (g *guild) clearKegs(p *game.Player, state *kegState) {
	delete(g.balancing, p)
	if s := senderOf(p); s != nil {
		for objectID := range state.taken {
			s.SendVarbit(kegVarbits[objectID], 0)
		}
	}
	setHead(p, -1)
}

func (g *guild) loseBalance(p *game.Player, state *kegState) {
	g.clearKegs(p, state)
	p.PerformGraphic(kegFallBase-state.kegs, 0, 0)
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	damage(p, g.random(2, 4))
	p.SendMessage("You lose balance and the kegs fall onto your head.")
	p.ForceChat("Ouch!")
	if state.kegs > 1 {
		p.Skills().AddExperiences(game.SkillStrength, 10*state.kegs)
		p.SetAttribute(kegLedgerAttr, attrInt(p, kegLedgerAttr)+10*state.kegs+state.ticks/2)
	}
	if state.kegs >= 5 {
		if jimmy := g.npcNear(p, jimmyNPC); jimmy != nil {
			jimmy.ForceChat("Wow! That'sh bery impr....imp...impresh.... good " + p.GetDisplayName() + "! Equalsh my record!")
		}
	}
}

// balance is Kegs.balance (per player-process).
func (g *guild) balance(p *game.Player) {
	state := g.balancing[p]
	if state == nil {
		return
	}
	if !inKegRoom(p) {
		g.clearKegs(p, state)
		return
	}
	if state.ticks%kegDrainEvery == 0 {
		p.SetRunEnergy(p.GetRunEnergy() - kegDrain)
	}
	state.ticks++
	running := p.MovementQueue() != nil && p.MovementQueue().IsMoving() && p.IsRunning()
	if running || p.GetRunEnergy()*g.roll() <= float64(g.random(0, 15)) {
		g.loseBalance(p, state)
	}
}

// canEquip: defensive shield gates + keg stack drop.
func (g *guild) canEquip(event *plugins.CanEquipEvent) {
	p := event.Player
	if event.Item.ID() == defensiveShield {
		if !onTarget(p) {
			p.SendMessage("You can only wield this shield while standing on the target.")
			event.Allow = boolPtr(false)
			return
		}
		if p.Equipment().ItemAt(game.WeaponSlot).ID() > 0 {
			p.SendMessage("You need both hands free to wield this shield.")
			event.Allow = boolPtr(false)
			return
		}
	}
	if state := g.balancing[p]; state != nil {
		switch event.Slot {
		case game.HeadSlot, game.WeaponSlot, game.ShieldSlot, game.HandsSlot:
			g.loseBalance(p, state)
		}
	}
}

// canUnequip: keg head block + cyclopes cape block.
func (g *guild) canUnequip(event *plugins.CanUnequipEvent) {
	p := event.Player
	if event.Slot == game.HeadSlot && g.balancing[p] != nil {
		event.Allow = boolPtr(false)
		return
	}
	if state := g.inside[p]; state != nil && state.free && event.Slot == game.CapeSlot {
		event.Allow = boolPtr(false)
		host := kamfreenaNPC
		if state.room == "basement" {
			host = lorelaiNPC
		}
		g.playTranscript(p, host, "attempting-to-take-off-the-attack-cape-or-max-cape-while-in-the-room")
	}
}
