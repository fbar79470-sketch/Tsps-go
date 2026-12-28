package warriorsguild

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Cyclopes unit (Cyclopes.WarriorsGuild.js).
const (
	entryTokens   = 100
	tokensPerMin  = 10
	minuteTicks   = 100
	defenderOdds  = 50
	dragonOdds    = 100
	dragonTier    = 7
	topDoorX      = 2847
	basementDoorX = 2911
	basementDoorY = 9968
)

var defenderMetals = []string{"bronze", "iron", "steel", "black", "mithril", "adamant", "rune"}

// defenderItems by tier bronze..rune.
var defenderItems = []int{8844, 8845, 8846, 8847, 8848, 8849, 8850}

// defenderTiers maps every defender form to its tier.
var defenderTiers = map[int]int{
	8844: 0, 8845: 1, 8846: 2, 8847: 3, 8848: 4, 8849: 5, 8850: 6,
	23230: 6,                     // rune defender (t)
	12954: 7, 19722: 7, 22322: 7, // dragon, dragon (t), avernic
}

func isTopCyclops(id int) bool      { return id >= 2463 && id <= 2468 }
func isBasementCyclops(id int) bool { return id >= 2137 && id <= 2142 }

func ownedTier(p *game.Player) int {
	best := -1
	for id, tier := range defenderTiers {
		if tier <= best {
			continue
		}
		if p.Inventory().GetAmount(id) > 0 || p.Equipment().GetAmount(id) > 0 {
			best = tier
			continue
		}
		for tab := 0; tab < p.BankCount(); tab++ {
			if bank := p.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
				best = tier
				break
			}
		}
	}
	return best
}

func carriedTier(p *game.Player) int {
	best := -1
	for id, tier := range defenderTiers {
		if tier > best && (p.Inventory().Contains(id) || p.Equipment().Contains(id)) {
			best = tier
		}
	}
	return best
}

func earnedTier(p *game.Player) int {
	if v, ok := p.GetAttribute(defenderAttr).(int); ok {
		return v
	}
	if _, present := p.GetAttribute(defenderAttr).(float64); present {
		return attrInt(p, defenderAttr)
	}
	return -1
}

func remember(p *game.Player, tier int) {
	if tier > earnedTier(p) {
		p.SetAttribute(defenderAttr, tier)
	}
}

func inTopRoom(loc game.Location) bool {
	return loc.Z == 2 && loc.X >= 2838 && loc.X <= 2877 && loc.Y >= 3534 && loc.Y <= 3557 &&
		!(loc.X <= 2846 && loc.Y <= 3542)
}

func inBasementRoom(loc game.Location) bool {
	if loc.Z != 0 {
		return false
	}
	return (loc.X >= 2905 && loc.X <= 2941 && loc.Y >= 9957 && loc.Y <= 9965) ||
		(loc.X >= 2912 && loc.X <= 2941 && loc.Y >= 9966 && loc.Y <= 9974)
}

func tokensCarried(p *game.Player) int { return p.Inventory().GetAmount(tokenItem) }

type roomState struct {
	room       string
	tier       int
	ticks      int
	graceTicks int
	free       bool
	arriving   int
}

func writeRoom(p *game.Player, state *roomState) {
	p.SetAttribute(roomAttr, map[string]any{
		"room": state.room, "tier": state.tier,
		"ticks": state.ticks, "graceTicks": state.graceTicks,
	})
}

func (g *guild) clearRoom(p *game.Player) {
	delete(g.inside, p)
	p.SetAttribute(roomAttr, map[string]any{})
}

func (g *guild) enterRoom(p *game.Player, room string, to game.Location, tier int) {
	free := g.wearsAttackCape(p)
	if !free {
		p.Inventory().DeleteNumber(tokenItem, tokensPerMin)
	}
	state := &roomState{room: room, tier: tier, graceTicks: -1, free: free, arriving: 3}
	g.inside[p] = state
	writeRoom(p, state)
	g.crossDoor(p, to)
}

func kamfreenaWelcome(p *game.Player, owned int) string {
	switch {
	case owned == -1 && earnedTier(p) == -1:
		return "first-time-entering-the-door"
	case owned == -1:
		return "entering-the-door-after-losing-every-defender"
	case owned == dragonTier:
		return "showing-kamfreena-defenders-when-opening-the-door-to-the-cyclopes-with-a-dragon-defender"
	case owned == 6:
		return "showing-kamfreena-defenders-when-opening-the-door-to-the-cyclopes-with-a-rune-defender"
	default:
		return "attempting-to-enter-the-room-while-owning-a-defender"
	}
}

func (g *guild) useTopDoor(event *plugins.ObjectInteractionEvent) bool {
	loc := event.Location
	if loc.Z != 2 || loc.X != topDoorX || (loc.Y != 3540 && loc.Y != 3541) {
		return false
	}
	p := event.Player
	if p.Location().X >= topDoorX {
		g.crossDoor(p, game.Location{X: topDoorX - 1, Y: p.Location().Y, Z: 2})
		return true
	}
	if !g.wearsAttackCape(p) && tokensCarried(p) < entryTokens {
		g.npcSays(p, kamfreenaNPC,
			"You don't have enough Warrior Guild Tokens to enter the cyclopes enclosure yet, collect at least 100 then come back.")
		return true
	}
	owned := ownedTier(p)
	g.playTranscript(p, kamfreenaNPC, kamfreenaWelcome(p, owned))
	remember(p, owned)
	tier := owned + 1
	if tier > 6 {
		tier = 6
	}
	g.enterRoom(p, "top", game.Location{X: topDoorX, Y: p.Location().Y, Z: 2}, tier)
	return true
}

func (g *guild) climbLadder(event *plugins.ObjectInteractionEvent) bool {
	loc := event.Location
	var to game.Location
	var anim int
	switch {
	case loc.X == 2833 && loc.Y == 3542 && loc.Z == 0:
		to, anim = game.Location{X: 2907, Y: 9968, Z: 0}, 827
	case loc.X == 2906 && loc.Y == 9968 && loc.Z == 0:
		to, anim = game.Location{X: 2834, Y: 3542, Z: 0}, 828
	default:
		return false
	}
	p := event.Player
	p.PerformAnimation(anim, 0)
	g.later(p, 1, func() { game.MovePlayerTo(p, to) })
	return true
}

func basementUnlocked(p *game.Player) bool { return p.GetAttribute(basementAttr) == true }
func unlockBasement(p *game.Player)        { p.SetAttribute(basementAttr, true) }
func hasRuneDefender(p *game.Player) bool  { return carriedTier(p) >= 6 }

func (g *guild) useBasementDoor(event *plugins.ObjectInteractionEvent) bool {
	loc := event.Location
	if loc.X != basementDoorX || loc.Y != basementDoorY || loc.Z != 0 {
		return false
	}
	p := event.Player
	if p.Location().X > basementDoorX {
		g.crossDoor(p, game.Location{X: basementDoorX, Y: basementDoorY, Z: 0})
		return true
	}
	if !basementUnlocked(p) {
		if !hasRuneDefender(p) {
			g.npcSays(p, lorelaiNPC,
				"You need to prove your worth to me before I let you pass through those doors.",
				"Until you show me a rune defender, you can't pass.")
			return true
		}
		unlockBasement(p)
		g.playTranscript(p, lorelaiNPC,
			"standard-dialogue-attempting-to-open-the-basement-door-to-the-cyclopes-room-before-first-talking-to-lorelai-but-with-the-player-having-a-rune-defender-in-inventory")
	}
	if !g.wearsAttackCape(p) && tokensCarried(p) < entryTokens {
		g.npcSays(p, lorelaiNPC,
			"You don't have enough Warrior Guild Tokens to enter the cyclopes enclosure yet, collect at least 100 then come back.")
		return true
	}
	g.enterRoom(p, "basement", game.Location{X: basementDoorX + 1, Y: basementDoorY, Z: 0}, dragonTier)
	return true
}

// showDefender is showKamfreena + showLorelai (item-on-NPC).
func (g *guild) showDefender(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	tier, isDefender := defenderTiers[event.ItemID]
	switch event.NpcID {
	case kamfreenaNPC:
		event.Handled = true
		if !isDefender {
			g.playTranscript(p, kamfreenaNPC, "using-any-other-on-her")
			return
		}
		remember(p, tier)
		variant := "showing-kamfreena-defenders-showing-kamfreena-a-dragon-defender"
		if tier < dragonTier {
			variant = "showing-kamfreena-defenders-showing-kamfreena-a-" + defenderMetals[tier] + "-defender"
		}
		g.playTranscript(p, kamfreenaNPC, variant)
	case lorelaiNPC:
		if !isDefender || tier < 6 {
			return
		}
		event.Handled = true
		variant := "standard-dialogue-using-a-dragon-defender-on-lorelai"
		if tier == 6 {
			if basementUnlocked(p) {
				variant = "standard-dialogue-using-a-rune-defender-on-lorelai-after-already-unlocking-the-room"
			} else {
				variant = "standard-dialogue-using-a-rune-defender-on-lorelai-before-unlocking-the-room"
			}
			unlockBasement(p)
		}
		g.playTranscript(p, lorelaiNPC, variant)
	}
}

func roomHost(room string) int {
	if room == "top" {
		return kamfreenaNPC
	}
	return lorelaiNPC
}

func exitTile(room string) game.Location {
	if room == "top" {
		return game.Location{X: topDoorX - 1, Y: 3540, Z: 2}
	}
	return game.Location{X: basementDoorX, Y: basementDoorY, Z: 0}
}

// arrivedUnannounced: teleported-in players join the clock, no fee.
func (g *guild) arrivedUnannounced(p *game.Player) *roomState {
	loc := p.Location()
	room := ""
	if inTopRoom(loc) {
		room = "top"
	} else if inBasementRoom(loc) {
		room = "basement"
	}
	if room == "" {
		return nil
	}
	tier := dragonTier
	if room == "top" {
		tier = ownedTier(p) + 1
		if tier > 6 {
			tier = 6
		}
	}
	state := &roomState{room: room, tier: tier, graceTicks: -1, free: g.wearsAttackCape(p)}
	g.inside[p] = state
	writeRoom(p, state)
	return state
}

// spendTime is Cyclopes.spendTime (per player-process).
func (g *guild) spendTime(p *game.Player) {
	state := g.inside[p]
	if state == nil {
		state = g.arrivedUnannounced(p)
	}
	if state == nil {
		return
	}
	if state.arriving > 0 {
		state.arriving--
		return
	}
	loc := p.Location()
	inside := inBasementRoom(loc)
	if state.room == "top" {
		inside = inTopRoom(loc)
	}
	if !inside {
		g.clearRoom(p)
		return
	}
	if state.free {
		return
	}
	if state.graceTicks >= 0 {
		state.graceTicks--
		if state.graceTicks < 0 {
			room := state.room
			g.clearRoom(p)
			game.MovePlayerTo(p, exitTile(room))
			g.playTranscript(p, roomHost(room),
				"after-running-out-of-tokens-in-the-room-if-the-player-does-not-leave-the-room-after-100-ticks")
		} else {
			writeRoom(p, state)
		}
		return
	}
	state.ticks++
	writeRoom(p, state)
	if state.ticks%minuteTicks != 0 {
		return
	}
	if tokensCarried(p) >= tokensPerMin {
		p.Inventory().DeleteNumber(tokenItem, tokensPerMin)
		p.SendMessage("10 of your tokens crumble away.")
	}
	if tokensCarried(p) < tokensPerMin {
		state.graceTicks = minuteTicks
		writeRoom(p, state)
		g.playTranscript(p, roomHost(state.room), "after-running-out-of-tokens-in-the-room")
	}
}

func (g *guild) leaveRooms(p *game.Player) {
	state := g.inside[p]
	delete(g.inside, p)
	if state != nil {
		writeRoom(p, state)
	} else {
		p.SetAttribute(roomAttr, map[string]any{})
	}
}

// savedRoom parses the persisted room attribute (map forms).
func savedRoom(p *game.Player) (room string, tier, ticks, grace int, ok bool) {
	m, isMap := p.GetAttribute(roomAttr).(map[string]any)
	if !isMap {
		return "", 0, 0, 0, false
	}
	room, _ = m["room"].(string)
	num := func(key string) (int, bool) {
		switch v := m[key].(type) {
		case int:
			return v, true
		case int64:
			return int(v), true
		case float64:
			return int(v), true
		}
		return 0, false
	}
	var okT, okTicks, okGrace bool
	tier, okT = num("tier")
	ticks, okTicks = num("ticks")
	grace, okGrace = num("graceTicks")
	ok = okT && okTicks && okGrace && tier >= 0 && tier <= dragonTier && ticks >= 0 && grace >= -1
	return room, tier, ticks, grace, ok
}

// resumeRoom is Cyclopes.resumeRoom (onPlayerLogin).
func (g *guild) resumeRoom(p *game.Player) {
	room, tier, ticks, grace, valid := savedRoom(p)
	p.SetAttribute(roomAttr, map[string]any{})
	loc := p.Location()
	here := ""
	if inTopRoom(loc) {
		here = "top"
	} else if inBasementRoom(loc) {
		here = "basement"
	}
	if here == "" {
		return
	}
	if !valid || room != here {
		game.MovePlayerTo(p, exitTile(here))
		return
	}
	state := &roomState{room: room, tier: tier, ticks: ticks, graceTicks: grace, free: g.wearsAttackCape(p)}
	g.inside[p] = state
	writeRoom(p, state)
}

// dropDefenders is Cyclopes.dropDefenders (npc-drops:roll).
func (g *guild) dropDefenders(event *npcdrops.RollEvent) {
	top := isTopCyclops(event.NpcID)
	if !top && !isBasementCyclops(event.NpcID) {
		return
	}
	kept := event.Drops[:0]
	for _, drop := range event.Drops {
		if _, isDefender := defenderTiers[drop.ItemID]; !isDefender {
			kept = append(kept, drop)
		}
	}
	event.Drops = kept
	p := event.Killer
	if p == nil || event.NPC == nil {
		return
	}
	state := g.inside[p]
	wantRoom := "basement"
	if top {
		wantRoom = "top"
	}
	if state == nil || state.room != wantRoom || event.NPC.Location().Z != p.Location().Z {
		return
	}
	if top && g.random(1, defenderOdds) == 1 {
		event.Drops = append(event.Drops, npcdrops.Drop{ItemID: defenderItems[state.tier], Amount: 1})
	}
	if !top && g.random(1, dragonOdds) == 1 {
		event.Drops = append(event.Drops, npcdrops.Drop{ItemID: dragonDefenderItem, Amount: 1})
	}
}

// meleeOnly: ranged/magic do nothing to cyclopes/animated armour
// (upstream onNpcHitModify, unfired in Go; onCombatHitDamage is
// the live seam carrying the combat type).
func (g *guild) meleeOnly(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	if event.CombatType != plugins.CombatTypeRanged && event.CombatType != plugins.CombatTypeMagic {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	id := npc.ContentID()
	if !isTopCyclops(id) && !isBasementCyclops(id) && !isAnimatedArmour(id) {
		return
	}
	if hit, ok := event.Damage.(*game.HitDamage); ok && hit != nil {
		hit.SetDamage(0)
	}
}
