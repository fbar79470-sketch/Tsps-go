package warriorsguild

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Animator unit (Animator.WarriorsGuild.js).
const (
	magicalAnimatorObject = 23955
	placeAnimation        = 827
	riseAnimation         = 4166
	placeTicks            = 3
	spawnTicks            = 6
	attackTicks           = 8
	armourLifetimeTicks   = 500
	shanomiWrongItem      = "using-any-item-that-isn-t-a-standard-metal-full-helm-platebody-or-platelegs-on-the-animator"
)

// armourSet is [helm, platebody, platelegs, animated NPC], bronze..rune.
type armourSet struct {
	helm, body, legs, npc int
}

var armourSets = []armourSet{
	{1155, 1117, 1075, 2450}, // bronze
	{1153, 1115, 1067, 2451}, // iron
	{1157, 1119, 1069, 2452}, // steel
	{1165, 1125, 1077, 2453}, // black
	{1159, 1121, 1071, 2454}, // mithril
	{1161, 1123, 1073, 2455}, // adamant
	{1163, 1127, 1079, 2456}, // rune
}

func (s armourSet) pieces() [3]int { return [3]int{s.helm, s.body, s.legs} }

func isAnimatedArmour(npcID int) bool {
	for _, set := range armourSets {
		if set.npc == npcID {
			return true
		}
	}
	return false
}

type animState struct {
	npc        *game.NPC
	set        armourSet
	ticks      int
	killer     *game.Player
	deathCycle int64
	hasDeath   bool
}

func restricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// plainSet returns slots of one plain copy of each piece, or nil.
func plainSet(p *game.Player, set armourSet) []int {
	items := p.Inventory().Items()
	slots := make([]int, 3)
	for i, id := range set.pieces() {
		slots[i] = -1
		for slot, item := range items {
			if item.ID() == id && item.Amount() > 0 && !restricted(item) {
				slots[i] = slot
				break
			}
		}
		if slots[i] < 0 {
			return nil
		}
	}
	return slots
}

func hasSet(p *game.Player, set armourSet) bool { return plainSet(p, set) != nil }

func onlyPresetSet(p *game.Player, set armourSet) bool {
	if hasSet(p, set) {
		return false
	}
	for _, id := range set.pieces() {
		if !p.Inventory().Contains(id) {
			return false
		}
	}
	return true
}

func (g *guild) spawnFor(p *game.Player, npcID int, loc game.Location) *game.NPC {
	var npc *game.NPC
	if g.spawnNPC != nil {
		npc = g.spawnNPC(npcID, loc, p)
	} else if g.api != nil {
		npc = g.api.SpawnNpc(npcID, loc, p)
	}
	if npc != nil {
		npc.SetOwner(p)
		npc.SetOwnerOnly(true)
	}
	return npc
}

func (g *guild) despawn(npc *game.NPC) {
	if npc == nil {
		return
	}
	if npc.GetCombat() != nil {
		npc.GetCombat().Reset()
	}
	if g.removeNPC != nil {
		g.removeNPC(npc)
	} else if g.api != nil {
		g.api.RemoveNpc(npc)
	}
}

func stepToward(q *game.MovementQueue, loc game.Location, dx, dy int) {
	// Guild walkStep: one queued step (AddCheckpoint form).
	if q != nil {
		q.AddCheckpoint(game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z})
	}
}

func (g *guild) animate(p *game.Player, set armourSet, animator game.Location) {
	if g.animated[p] != nil {
		p.SendMessage("You've already summoned an animated armour.")
		return
	}
	slots := plainSet(p, set)
	if slots == nil {
		return
	}
	for _, slot := range slots {
		p.Inventory().DeleteAtSlot(slot, 1, true)
	}
	state := &animState{set: set}
	g.animated[p] = state
	if q := p.MovementQueue(); q != nil {
		q.Reset(true)
	}
	p.PerformAnimation(placeAnimation, 0)
	g.talk(p, []talkStep{{statement: "You place your armour on the platform where it disappears... The animator hums; something appears to be working..."}})
	g.later(p, placeTicks, func() { stepToward(p.MovementQueue(), p.Location(), 0, 2) })
	g.later(p, spawnTicks, func() {
		if g.animated[p] != state {
			return
		}
		npc := g.spawnFor(p, set.npc, animator)
		state.npc = npc
		if npc == nil {
			return
		}
		npc.PerformAnimation(riseAnimation, 0)
		npc.ForceChat("I'm ALIVE!")
		if s := senderOf(p); s != nil {
			s.SendInterfaceRemoval()
		}
		// Entity hint: no session seam (package doc residual).
		g.later(p, attackTicks-spawnTicks-1, func() { stepToward(npc.MovementQueue(), npc.Location(), 0, 1) })
	})
	g.later(p, attackTicks, func() {
		if g.animated[p] == state && state.npc != nil && state.npc.IsRegistered() {
			state.npc.GetCombat().Attack(&p.Mobile)
		}
	})
}

func (g *guild) useAnimator(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	var found *armourSet
	for i := range armourSets {
		if hasSet(p, armourSets[i]) {
			found = &armourSets[i]
			break
		}
	}
	if found == nil {
		for _, set := range armourSets {
			if onlyPresetSet(p, set) {
				p.SendMessage(presetText)
				return true
			}
		}
		g.talk(p, []talkStep{{statement: needSetStatement}})
		return true
	}
	g.animate(p, *found, event.Location)
	return true
}

func (g *guild) useItemOnAnimator(event *plugins.ItemOnObjectEvent) {
	if event.ObjectID != magicalAnimatorObject {
		return
	}
	event.Handled = true
	p := event.Player
	var found *armourSet
	for i := range armourSets {
		for _, id := range armourSets[i].pieces() {
			if id == event.ItemID {
				found = &armourSets[i]
			}
		}
	}
	if found == nil {
		g.playTranscript(p, shanomiNPC, shanomiWrongItem)
		return
	}
	if onlyPresetSet(p, *found) {
		p.SendMessage(presetText)
		return
	}
	if !hasSet(p, *found) {
		g.talk(p, []talkStep{{statement: needSetStatement}})
		return
	}
	g.animate(p, *found, event.Location)
}

// lostSets reads warriors-guild:lost-armour (list of piece triples),
// tolerating the JSON-restored []any form.
func lostSets(p *game.Player) [][]int {
	if p == nil {
		return nil
	}
	var out [][]int
	switch v := p.GetAttribute(lostArmourAttr).(type) {
	case [][]int:
		return v
	case []any:
		for _, entry := range v {
			var set []int
			switch pieces := entry.(type) {
			case []int:
				set = pieces
			case []any:
				for _, piece := range pieces {
					switch n := piece.(type) {
					case int:
						set = append(set, n)
					case float64:
						set = append(set, int(n))
					case int64:
						set = append(set, int(n))
					}
				}
			}
			if len(set) > 0 {
				out = append(out, set)
			}
		}
	}
	return out
}

func setLostSets(p *game.Player, sets [][]int) {
	raw := make([]any, len(sets))
	for i, set := range sets {
		pieces := make([]any, len(set))
		for j, id := range set {
			pieces[j] = id
		}
		raw[i] = pieces
	}
	p.SetAttribute(lostArmourAttr, raw)
}

// abandon is Animator.abandon: Shanomi keeps the set unless the
// death drop is certain (see upstream comment; PHASE80_PLAN.md).
func (g *guild) abandon(p *game.Player, leaving bool) {
	state := g.animated[p]
	if state == nil {
		return
	}
	delete(g.animated, p)
	var killer *game.Player
	if state.npc != nil && state.npc.Dying {
		killer = state.killer
	}
	ownerLeftFirst := leaving && killer == p && state.hasDeath && state.deathCycle == g.cycle()
	killerCounts := (leaving && killer == p) || (killer != nil && killer.IsRegistered())
	dropCertain := killer != nil && killerCounts && !ownerLeftFirst
	if state.npc != nil {
		g.despawn(state.npc)
	}
	if !dropCertain {
		pieces := state.set.pieces()
		setLostSets(p, append(lostSets(p), []int{pieces[0], pieces[1], pieces[2]}))
	}
}

// armourDying is Animator.armourDying (onNpcBeforeDeath).
func (g *guild) armourDying(event *plugins.NpcBeforeDeathEvent) {
	npc := event.NPC
	if npc == nil {
		return
	}
	owner := npc.Owner()
	if owner == nil {
		return
	}
	state := g.animated[owner]
	if state == nil || state.npc != npc {
		return
	}
	if npc.GetCombat() != nil {
		state.killer = npc.GetCombat().GetKiller(false)
	}
	state.deathCycle = g.cycle()
	state.hasDeath = true
	if state.killer == nil {
		g.abandon(owner, false)
	}
}

func (g *guild) tickArmour(p *game.Player) {
	state := g.animated[p]
	if state != nil && state.npc != nil {
		state.ticks++
		if state.ticks >= armourLifetimeTicks {
			g.abandon(p, false)
		}
	}
}

func (g *guild) armourKilled(event *plugins.NpcDeathEvent) {
	npc := event.NPC
	if npc == nil {
		return
	}
	owner := npc.Owner()
	if owner == nil {
		return
	}
	if state := g.animated[owner]; state != nil && state.npc == npc {
		delete(g.animated, owner)
	}
}

// bonusArmourTokens: only the owner's own armour gets the CA bonus.
func (g *guild) bonusArmourTokens(event *npcdrops.RollEvent) {
	if event.Killer == nil || event.NPC == nil || event.NPC.Owner() != event.Killer || !isAnimatedArmour(event.NpcID) {
		return
	}
	multiplier := g.tokenMultiplier(event.Killer)
	if multiplier == 1 {
		return
	}
	for i := range event.Drops {
		if event.Drops[i].ItemID == tokenItem {
			event.Drops[i].Amount *= multiplier
		}
	}
}
