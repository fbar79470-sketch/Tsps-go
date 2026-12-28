package quests

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tick-owned Chompy bait/birds
// (Hunt.BigChompyBirdHunting.js). Mechanics: OSRS Wiki
// Bloated toad / Chompy bird.
//
// Named gaps: the landing/leaving sequence lengths and
// the toad-burst graphic resolve by cache gameval name
// through the runtime seam; with no seam (or no frame
// lengths behind it) the animations still play by id
// when resolved and the lifetimes fall back to one tick
// for the sequence, as upstream's Math.max(1, ...)
// floor. The landing-tile search reads the runtime
// clipping seam (nil reads every tile open, the
// unloaded-region rule) and the live NPC list for
// occupancy; the projectile-bounds check has no Go
// surface in content, so a landing tile needs only to
// be unblocked and unoccupied.

const (
	bcRollInterval       = 25
	bcBaitLifetime       = 100
	bcBirdLifetime       = 100
	bcCarcassLifetime    = 200
	bcMinLandingDistance = 3
	bcMaxLandingDistance = 10
	bcBloatedToadNPCID   = 1474
)

type bcBait struct {
	npc       *game.NPC
	at        game.Location
	area      *game.PrivateArea
	player    *game.Player
	age       int
	attracted bool
}

type bcBird struct {
	npc    *game.NPC
	player *game.Player
	area   *game.PrivateArea
	bait   *bcBait
	age    int
}

type bcCarcass struct {
	npc    *game.NPC
	player *game.Player
	area   *game.PrivateArea
	age    int
}

type bcDeparture struct {
	npc    *game.NPC
	player *game.Player
	area   *game.PrivateArea
	age    int
}

// bcDiaryClaimed is the "diary:is-reward-claimed" query.
type bcDiaryClaimed struct {
	Player  *game.Player
	Diary   string
	Tier    string
	Claimed bool
}

type bcHunt struct {
	quest *bigChompy
	api   *plugins.Api

	mu         sync.Mutex
	baits      map[*game.NPC]*bcBait
	birds      map[*game.NPC]*bcBird
	carcasses  map[*game.NPC]*bcCarcass
	departures map[*game.NPC]*bcDeparture
	leaving    map[*game.NPC]bool
	running    bool
}

func newBCHunt(b *bigChompy, api *plugins.Api) *bcHunt {
	return &bcHunt{
		quest: b, api: api,
		baits:      map[*game.NPC]*bcBait{},
		birds:      map[*game.NPC]*bcBird{},
		carcasses:  map[*game.NPC]*bcCarcass{},
		departures: map[*game.NPC]*bcDeparture{},
		leaving:    map[*game.NPC]bool{},
	}
}

// sequence resolves a cache sequence name to its id and
// tick length. Upstream throws on a missing sequence;
// here an unresolved name reads id 0 / one tick so the
// hunt still runs in fixtures without the cache seam.
func (h *bcHunt) sequence(name string) (id, ticks int) {
	id, ok := h.quest.rt.gamevalID("seq", name)
	if !ok {
		return 0, 1
	}
	return id, 1
}

func (h *bcHunt) landingSeq() (int, int) {
	return h.sequence("chompy_update_fly_down")
}

func (h *bcHunt) leavingSeq() (int, int) {
	return h.sequence("chompy_update_fly_up")
}

func (h *bcHunt) burstGraphic() int {
	id, _ := h.quest.rt.gamevalID("spotanim", "chompy_toad_exploding")
	return id
}

func (h *bcHunt) spawn(id int, at game.Location, p *game.Player, area *game.PrivateArea) *game.NPC {
	if area != nil && area.Destroyed() {
		return nil
	}
	// Owned (only the owner can attack or pluck) but
	// world-visible: other hunters see them on live.
	npc := h.api.SpawnNpc(id, at, p)
	if npc == nil || !npc.IsRegistered() {
		if npc != nil {
			h.api.RemoveNpc(npc)
		}
		return nil
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	// spawnNpc does not inherit the owner's instance.
	// Never use the owner's later location/area.
	if area != nil {
		area.Add(npc)
	}
	return npc
}

func (h *bcHunt) removeActor(npc *game.NPC) {
	if area := npc.PrivateArea(); area != nil {
		area.Detach(npc)
	}
	h.api.RemoveNpc(npc)
}

func (h *bcHunt) occupied(at game.Location, area *game.PrivateArea) bool {
	near := func(loc game.Location, size int) bool {
		return loc.Z == at.Z &&
			at.X >= loc.X && at.X < loc.X+size &&
			at.Y >= loc.Y && at.Y < loc.Y+size
	}
	if h.quest.rt.npcsFunc != nil {
		for _, npc := range h.quest.rt.npcsFunc() {
			if npc != nil && npc.IsRegistered() &&
				npc.PrivateArea() == area && near(npc.Location(), npc.Size()) {
				return true
			}
		}
	}
	return false
}

func (h *bcHunt) landingTile(bait *bcBait) (game.Location, bool) {
	var possible []game.Location
	for dx := -bcMaxLandingDistance; dx <= bcMaxLandingDistance; dx++ {
		for dy := -bcMaxLandingDistance; dy <= bcMaxLandingDistance; dy++ {
			if maxInt(absInt(dx), absInt(dy)) < bcMinLandingDistance {
				continue
			}
			at := game.Location{X: bait.at.X + dx, Y: bait.at.Y + dy, Z: bait.at.Z}
			if h.quest.rt.clipping != nil &&
				h.quest.rt.clipping(at.X, at.Y, at.Z)&game.BlockedMask != 0 {
				continue
			}
			if h.occupied(at, bait.area) {
				continue
			}
			possible = append(possible, at)
		}
	}
	if len(possible) == 0 {
		return game.Location{}, false
	}
	return possible[p81RandInt(len(possible))], true
}

func (h *bcHunt) doubleChance(p *game.Player) float64 {
	for _, tier := range []struct {
		name   string
		chance float64
	}{{"elite", 1}, {"medium", 0.5}, {"easy", 0.25}} {
		request := &bcDiaryClaimed{Player: p, Diary: "western", Tier: tier.name}
		h.api.EmitCustomEvent("diary:is-reward-claimed", request)
		if request.Claimed {
			return tier.chance
		}
	}
	return 0
}

func (h *bcHunt) attract(bait *bcBait) bool {
	at, ok := h.landingTile(bait)
	if !ok {
		return false
	}
	npc := h.spawn(bcChompyNPCID, at, bait.player, bait.area)
	if npc == nil {
		return false
	}
	arrived := []*game.NPC{npc}
	h.mu.Lock()
	h.birds[npc] = &bcBird{npc: npc, player: bait.player, area: bait.area, bait: bait}
	h.mu.Unlock()
	if id, _ := h.landingSeq(); id != 0 {
		npc.PerformAnimation(id, 0)
	}
	bait.attracted = true
	chance := h.doubleChance(bait.player)
	if chance == 1 || (chance > 0 && float64(p81RandInt(1000))/1000 < chance) {
		if secondTile, ok := h.landingTile(bait); ok {
			if second := h.spawn(bcChompyNPCID, secondTile, bait.player, bait.area); second != nil {
				h.mu.Lock()
				h.birds[second] = &bcBird{npc: second, player: bait.player, area: bait.area, bait: bait}
				h.mu.Unlock()
				if id, _ := h.landingSeq(); id != 0 {
					second.PerformAnimation(id, 0)
				}
				arrived = append(arrived, second)
			}
		}
	}
	for _, bird := range arrived {
		h.quest.handleAttracted(bait.player, bird)
	}
	return true
}

func (h *bcHunt) removeBait(bait *bcBait, burst bool) {
	h.mu.Lock()
	if _, exists := h.baits[bait.npc]; !exists {
		h.mu.Unlock()
		return
	}
	delete(h.baits, bait.npc)
	remaining := 0
	for _, other := range h.baits {
		if other.player == bait.player {
			remaining++
		}
	}
	h.mu.Unlock()
	h.removeActor(bait.npc)
	if burst {
		p := bait.player
		if p.IsRegistered() && p.PrivateArea() == bait.area &&
			p.Location().IsWithinDistance(bait.at, 16) {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendGraphic(h.burstGraphic(), 0, 0,
					bait.at.X, bait.at.Y, bait.at.Z)
			}
			// The burst cannot kill: damage is clamped to
			// leave the owner at 1 HP, and skipped at 1 HP.
			damage := 0
			if p.Location().IsWithinDistance(bait.at, 1) {
				damage = 1 + p81RandInt(2)
				if maxDamage := p.Skills().CurrentLevel(game.SkillHitpoints) - 1; damage > maxDamage {
					damage = maxDamage
				}
			}
			if damage >= 1 && p.GetCombat() != nil {
				p.GetCombat().HitQueue().AddPendingDamage(
					[]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
			}
		}
	}
	h.quest.handleBaitExpired(bait.player, remaining)
}

func (h *bcHunt) ownsBird(p *game.Player, npc *game.NPC) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	bird := h.birds[npc]
	return bird != nil && bird.player == p
}

func (h *bcHunt) removeBird(npc *game.NPC) {
	h.mu.Lock()
	delete(h.birds, npc)
	h.mu.Unlock()
}

func (h *bcHunt) ownsCarcass(p *game.Player, npc *game.NPC) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	carcass := h.carcasses[npc]
	return carcass != nil && carcass.player == p
}

func (h *bcHunt) hasCarcass(p *game.Player) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, carcass := range h.carcasses {
		if carcass.player == p && carcass.npc.IsRegistered() {
			return true
		}
	}
	return false
}

func (h *bcHunt) forgetCarcass(npc *game.NPC) {
	h.mu.Lock()
	delete(h.carcasses, npc)
	h.mu.Unlock()
}

func (h *bcHunt) trackCarcass(npc *game.NPC, p *game.Player) {
	h.mu.Lock()
	h.carcasses[npc] = &bcCarcass{npc: npc, player: p, area: npc.PrivateArea()}
	h.mu.Unlock()
	h.ensureTask()
}

func (h *bcHunt) isLeaving(npc *game.NPC) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.leaving[npc]
}

func (h *bcHunt) leave(bird *bcBird) {
	h.mu.Lock()
	delete(h.birds, bird.npc)
	h.leaving[bird.npc] = true
	h.departures[bird.npc] = &bcDeparture{
		npc: bird.npc, player: bird.player, area: bird.area,
	}
	h.mu.Unlock()
	if queue := bird.npc.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	if combat := bird.npc.GetCombat(); combat != nil {
		combat.Reset()
	}
	if id, _ := h.leavingSeq(); id != 0 {
		bird.npc.PerformAnimation(id, 0)
	}
}

func (h *bcHunt) tick() {
	_, leavingTicks := h.leavingSeq()
	_, landingTicks := h.landingSeq()

	h.mu.Lock()
	departures := make([]*bcDeparture, 0, len(h.departures))
	for _, departure := range h.departures {
		departures = append(departures, departure)
	}
	carcasses := make([]*bcCarcass, 0, len(h.carcasses))
	for _, carcass := range h.carcasses {
		carcasses = append(carcasses, carcass)
	}
	birds := make([]*bcBird, 0, len(h.birds))
	for _, bird := range h.birds {
		birds = append(birds, bird)
	}
	baits := make([]*bcBait, 0, len(h.baits))
	for _, bait := range h.baits {
		baits = append(baits, bait)
	}
	h.mu.Unlock()

	for _, departure := range departures {
		departure.age++
		if !departure.player.IsRegistered() ||
			(departure.area != nil && departure.area.Destroyed()) ||
			departure.age >= leavingTicks {
			h.mu.Lock()
			delete(h.departures, departure.npc)
			delete(h.leaving, departure.npc)
			h.mu.Unlock()
			h.removeActor(departure.npc)
		}
	}
	for _, carcass := range carcasses {
		carcass.age++
		if !carcass.player.IsRegistered() ||
			(carcass.area != nil && carcass.area.Destroyed()) ||
			!carcass.npc.IsRegistered() || carcass.age >= bcCarcassLifetime {
			h.mu.Lock()
			delete(h.carcasses, carcass.npc)
			h.mu.Unlock()
			h.removeActor(carcass.npc)
		}
	}
	// Existing birds first: a bird born on this tick
	// starts at age zero.
	for _, bird := range birds {
		h.mu.Lock()
		_, tracked := h.birds[bird.npc]
		h.mu.Unlock()
		if !tracked {
			continue
		}
		switch {
		case !bird.player.IsRegistered() ||
			(bird.area != nil && bird.area.Destroyed()) ||
			!bird.npc.IsRegistered():
			h.mu.Lock()
			delete(h.birds, bird.npc)
			h.mu.Unlock()
			h.removeActor(bird.npc)
		case bird.npc.CurrentHitpoints() <= 0:
			// Retain identity until the actual death hook
			// transfers ownership.
		default:
			bird.age++
			if bird.age >= bcBirdLifetime {
				h.leave(bird)
			} else if bird.age >= landingTicks {
				h.mu.Lock()
				_, baitAlive := h.baits[bird.bait.npc]
				h.mu.Unlock()
				attacker := bird.npc.GetCombat() != nil &&
					bird.npc.GetCombat().Attacker() != nil
				if baitAlive && !attacker {
					if bird.npc.Location().IsWithinDistance(bird.bait.at, 1) {
						h.removeBait(bird.bait, false)
					} else if queue := bird.npc.MovementQueue(); queue != nil {
						if _, hasDestination := queue.GetDestination(); !hasDestination {
							queue.WalkToTile(bird.bait.at, nil, nil, false, 0)
						}
					}
				}
			}
		}
	}
	for _, bait := range baits {
		h.mu.Lock()
		_, tracked := h.baits[bait.npc]
		h.mu.Unlock()
		if !tracked {
			continue
		}
		if !bait.player.IsRegistered() ||
			(bait.area != nil && bait.area.Destroyed()) ||
			!bait.npc.IsRegistered() {
			h.removeBait(bait, false)
			continue
		}
		bait.age++
		// Fourth attempt precedes the age-100 burst, even
		// if it succeeds.
		if !bait.attracted && bait.age%bcRollInterval == 0 &&
			p81RandInt(5) == 0 {
			h.attract(bait)
		}
		if bait.age >= bcBaitLifetime {
			h.removeBait(bait, true)
		}
	}
	h.mu.Lock()
	empty := len(h.baits)+len(h.birds)+len(h.carcasses)+len(h.departures) == 0
	if empty {
		h.running = false
	}
	h.mu.Unlock()
}

func (h *bcHunt) ensureTask() {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return
	}
	h.running = true
	h.mu.Unlock()
	h.quest.rt.p81Every(h, func() bool {
		h.tick()
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.running
	})
}

func (h *bcHunt) place(p *game.Player) bool {
	at := p.Location()
	area := p.PrivateArea()
	h.mu.Lock()
	for _, bait := range h.baits {
		if bait.npc.ContentID() == bcBloatedToadNPCID &&
			bait.at == at && bait.area == area {
			h.mu.Unlock()
			p.SendMessage("There is a bloated toad already placed at this location.")
			return false
		}
	}
	h.mu.Unlock()
	npc := h.spawn(bcBloatedToadNPCID, at, p, area)
	if npc == nil {
		return false
	}
	h.mu.Lock()
	h.baits[npc] = &bcBait{npc: npc, at: at, area: area, player: p}
	h.mu.Unlock()
	h.ensureTask()
	return true
}

func (h *bcHunt) cleanup(p *game.Player) {
	h.mu.Lock()
	var actors []*game.NPC
	for npc, bait := range h.baits {
		if bait.player == p {
			delete(h.baits, npc)
			actors = append(actors, npc)
		}
	}
	for npc, bird := range h.birds {
		if bird.player == p {
			delete(h.birds, npc)
			actors = append(actors, npc)
		}
	}
	for npc, carcass := range h.carcasses {
		if carcass.player == p {
			delete(h.carcasses, npc)
			actors = append(actors, npc)
		}
	}
	for npc, departure := range h.departures {
		if departure.player == p {
			delete(h.departures, npc)
			delete(h.leaving, npc)
			actors = append(actors, npc)
		}
	}
	h.mu.Unlock()
	for _, npc := range actors {
		h.removeActor(npc)
	}
}

func (h *bcHunt) shutdown() {
	h.mu.Lock()
	var actors []*game.NPC
	for npc := range h.baits {
		actors = append(actors, npc)
	}
	for npc := range h.birds {
		actors = append(actors, npc)
	}
	for npc := range h.carcasses {
		actors = append(actors, npc)
	}
	for npc := range h.departures {
		actors = append(actors, npc)
	}
	h.baits = map[*game.NPC]*bcBait{}
	h.birds = map[*game.NPC]*bcBird{}
	h.carcasses = map[*game.NPC]*bcCarcass{}
	h.departures = map[*game.NPC]*bcDeparture{}
	h.leaving = map[*game.NPC]bool{}
	h.running = false
	h.mu.Unlock()
	for _, npc := range actors {
		h.removeActor(npc)
	}
}
