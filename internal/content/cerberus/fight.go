package cerberus

// fight.go is Fight.Cerberus.js: one Cerberus fight, from
// the moment she stands until her arena empties or she
// dies (Wiki: Cerberus/Strategies).
//
//   - her attacks are counted from 1; the first and every
//     10th is the triple attack, and below 400 hitpoints
//     every 7th summons souls, below 200 every 5th spews
//     lava, in that priority; a due special has a 10%
//     chance to be an ordinary attack instead;
//   - souls: one ranged, one magic and one melee soul in
//     a random order along the row behind her, each
//     attacking once, west to east; an unprotected hit is
//     30 (22 when the Elysian spirit shield's effect
//     fires), a protected one drains 30 prayer instead,
//     20 with Ward of Arceuus, halved again by a spectral
//     spirit shield (15 or 10);
//   - lava: three single-tile pools, one under the target
//     and two near them; 10 on whoever stands on one as
//     it lands, then 15 every 2 ticks while they stay on
//     it — 12 with an anti-dragon shield (or an antifire
//     potion with Protect from Magic), 11 with a super
//     antifire; the landing hit isn't reduced;
//   - a wipe, logout or kill clears the souls and pools.
//
// Combat.Cerberus.js decides each attack; this keeps the
// count and runs the specials.

import (
	"osrs-go-server/internal/content/dragonfire"
	"osrs-go-server/internal/game"
)

// special is the attack the count says is next.
type special int

const (
	specialNone special = iota
	specialTriple
	specialSouls
	specialLava
)

type pool struct {
	tile   game.Location
	landAt int
	until  int
}

type soul struct {
	npc      *game.NPC
	kind     style
	target   *game.Player
	attackAt int
	landAt   int
	goneAt   int
	attacked bool
	landed   bool
	prayed   bool
}

// fight is one fight (Fight.Fight).
type fight struct {
	state     *state
	arena     *arena
	npc       *game.NPC
	attacks   int
	tickCount int
	stopped   bool
	souls     []*soul
	pools     []*pool
	target    *game.Player
}

// beginFight attaches her fight to the NPC for its combat
// method (Fight.begin).
func (s *state) beginFight(a *arena, npc *game.NPC) *fight {
	f := &fight{state: s, arena: a, npc: npc}
	s.fights[npc] = f
	return f
}

func (s *state) fightOf(npc *game.NPC) *fight {
	if npc == nil {
		return nil
	}
	return s.fights[npc]
}

// nextSpecial is the attack the count says is next.
func (f *fight) nextSpecial() special {
	n := f.attacks + 1
	hp := f.npc.CurrentHitpoints()
	if n == 1 || (n-1)%tripleEvery == 0 {
		return specialTriple
	}
	if hp < soulsBelow && n%soulsEvery == 0 {
		if f.state.rand() < skipChance {
			return specialNone
		}
		return specialSouls
	}
	if hp < lavaBelow && n%lavaEvery == 0 {
		if f.state.rand() < skipChance {
			return specialNone
		}
		return specialLava
	}
	return specialNone
}

func (f *fight) counted() { f.attacks++ }

// pickTarget: who she fights — the current target while
// they are in the arena, else the next player.
func (f *fight) pickTarget(players []*game.Player) *game.Player {
	for _, player := range players {
		if player == f.target {
			return f.target
		}
	}
	f.target = nil
	if len(players) > 0 {
		f.target = players[0]
	}
	return f.target
}

// forget drops a departing player and their souls.
func (f *fight) forget(player *game.Player) {
	if f.target == player {
		f.target = nil
	}
	kept := f.souls[:0]
	for _, s := range f.souls {
		if s.target == player {
			f.state.remove(s.npc)
		} else {
			kept = append(kept, s)
		}
	}
	f.souls = kept
}

func (f *fight) tick(players []*game.Player) {
	if f.stopped {
		return
	}
	// Her pools go out and her waiting souls vanish as
	// she dies (Wiki); one already attacking lands.
	if f.npc.Dying || f.npc.CurrentHitpoints() <= 0 {
		f.dying()
		return
	}
	f.tickCount++
	target := f.pickTarget(players)
	if target != nil {
		combat := f.npc.GetCombat()
		if combat.Target() != &target.Mobile {
			combat.Attack(&target.Mobile)
		}
	}
	f.tickPools(players)
	f.tickSouls()
}

// --- Lava

func (f *fight) spewLava(target *game.Player) {
	s := f.state
	tiles := []game.Location{target.Location()}
	base := target.Location()
	for attempt := 0; len(tiles) < lavaPools && attempt < 20; attempt++ {
		tile := base.Transform(s.randomInt(-lavaSpread, lavaSpread),
			s.randomInt(-lavaSpread, lavaSpread))
		if !f.arena.contains(tile) || distanceToFootprint(tile, f.npc) == 0 {
			continue
		}
		duplicate := false
		for _, other := range tiles {
			if other.X == tile.X && other.Y == tile.Y {
				duplicate = true
			}
		}
		if !duplicate {
			tiles = append(tiles, tile)
		}
	}
	for _, tile := range tiles {
		game.NewProjectile(game.CentreOf(f.npc), tile, nil,
			s.tables.SpotLavaFlight, 0, lavaLandDelay*30, 80, 0,
			f.arena.area).WithSource(f.npc).SendProjectile()
		// Specials start in her combat step, before this
		// tick's count: hence the + 1.
		landAt := f.tickCount + 1 + lavaLandDelay
		f.pools = append(f.pools, &pool{tile: tile, landAt: landAt, until: landAt + lavaLasts})
	}
}

func (f *fight) tickPools(players []*game.Player) {
	if len(f.pools) == 0 {
		return
	}
	now := f.tickCount
	for _, p := range f.pools {
		if now < p.landAt {
			continue
		}
		var on []*game.Player
		for _, player := range players {
			if player.Location() == p.tile {
				on = append(on, player)
			}
		}
		age := now - p.landAt
		if age%lavaTickEvery == 0 {
			// A map animation on the tile, for each player
			// in the arena (Common.tileGraphic).
			for _, player := range f.arena.players() {
				if sender, ok := player.Session.(game.GlobalGraphicSender); ok {
					sender.SendGraphic(f.state.tables.SpotLavaPool, 0, 0,
						p.tile.X, p.tile.Y, p.tile.Z)
				}
			}
		}
		if age == 0 {
			for _, player := range on {
				hurtPlayer(player, lavaLandDamage)
			}
		} else if age%lavaTickEvery == 0 {
			for _, player := range on {
				hurtPlayer(player, lavaTickDamageFor(player))
			}
		}
	}
	kept := f.pools[:0]
	for _, p := range f.pools {
		if now < p.until {
			kept = append(kept, p)
		}
	}
	f.pools = kept
}

// lavaTickDamageFor is standing in a pool, by fire
// protection (Wiki: Cerberus/Strategies, lava pools).
func lavaTickDamageFor(player *game.Player) int {
	tier := dragonfire.Tier(player)
	if tier >= dragonfire.TierSuperAntifire {
		return lavaSuperAnti
	}
	shield := dragonfire.HasDragonProtectionGear(player)
	magic := game.PrayerActive(&player.Mobile, game.PrayerProtectFromMagic)
	if shield || (tier >= dragonfire.TierAntifire && magic) {
		return lavaShielded
	}
	return lavaTickDamage
}

// --- Souls

func (f *fight) summonSouls(target *game.Player) {
	s := f.state
	kinds := []style{styleRanged, styleMagic, styleMelee}
	for i := len(kinds) - 1; i > 0; i-- {
		j := int(s.rand() * float64(i+1))
		kinds[i], kinds[j] = kinds[j], kinds[i]
	}
	base := f.npc.Location()
	for index, offset := range soulRow {
		kind := kinds[index]
		var id int
		switch kind {
		case styleRanged:
			id = s.tables.SoulRanged
		case styleMagic:
			id = s.tables.SoulMagic
		default:
			id = s.tables.SoulMelee
		}
		tile := base.Transform(offset[0], offset[1])
		npc := s.spawn(id, tile)
		if npc == nil {
			continue
		}
		npc.SetSkipDefaultRespawn(true)
		if queue := npc.MovementQueue(); queue != nil {
			queue.SetBlockMovement(true)
		}
		game.SetCombatFlag(&npc.Mobile, game.CombatFlagNoRetaliate, true)
		attackAt := f.tickCount + 1 + soulSpawnDelay + index*soulSpacing
		f.souls = append(f.souls, &soul{
			npc: npc, kind: kind, target: target,
			attackAt: attackAt, landAt: attackAt + 1, goneAt: attackAt + 2,
		})
	}
}

func (f *fight) tickSouls() {
	if len(f.souls) == 0 {
		return
	}
	now := f.tickCount
	for _, s := range f.souls {
		if s.target == nil || !s.target.IsRegistered() ||
			s.target.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			!f.arena.contains(s.target.Location()) {
			f.state.remove(s.npc)
			s.goneAt = now
			continue
		}
		if !s.attacked && now >= s.attackAt {
			s.attacked = true
			f.soulAttack(s)
		}
		if s.attacked && !s.landed && now >= s.landAt {
			s.landed = true
			f.soulHit(s)
		}
		if now >= s.goneAt {
			f.state.remove(s.npc)
		}
	}
	kept := f.souls[:0]
	for _, s := range f.souls {
		if now < s.goneAt {
			kept = append(kept, s)
		}
	}
	f.souls = kept
}

// soulAttack launches a soul's one attack; the prayer
// that counts is the one up as it attacks (Wiki).
func (f *fight) soulAttack(s *soul) {
	tables := f.state.tables
	var seq, projectile int
	switch s.kind {
	case styleRanged:
		seq, projectile = tables.SeqSoulRanged, tables.SpotRanged
	case styleMagic:
		seq, projectile = tables.SeqSoulMagic, tables.SpotMagic
	default:
		seq, projectile = tables.SeqSoulMelee, tables.SpotSoulMelee
	}
	s.npc.PerformAnimation(seq, 0)
	if s.target == nil || !s.target.IsRegistered() {
		return
	}
	s.prayed = game.PrayerActive(&s.target.Mobile, soulPrayer(s.kind))
	game.CreateProjectile(s.npc, s.target, projectile, 0, 30, 40, 31).SendProjectile()
}

// soulPrayer is the protection prayer for a soul's style.
func soulPrayer(kind style) int {
	switch kind {
	case styleRanged:
		return game.PrayerProtectFromMissiles
	case styleMagic:
		return game.PrayerProtectFromMagic
	default:
		return game.PrayerProtectFromMelee
	}
}

// soulHit is a soul's hit: 30, or 30 prayer drained when
// its style is prayed against.
func (f *fight) soulHit(s *soul) {
	player := s.target
	if player == nil || !player.IsRegistered() ||
		player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	if s.prayed {
		base := soulDrain
		if game.HasArceuusWard(&player.Mobile) {
			base = soulDrainWard
		}
		drain := f.state.prayerDrain(player, base)
		if drain > 0 {
			player.Skills().DecreaseCurrentLevel(game.SkillPrayer, drain, 0)
		}
		return
	}
	hurtPlayer(player, f.state.elysianCut(player, soulDamage))
}

// prayerDrain applies the spectral spirit shield's
// halving (the only applyPrayerDrainModifiers modifier
// upstream; the hook has no Go seam).
func (s *state) prayerDrain(player *game.Player, amount int) int {
	if amount <= 0 || player.Equipment() == nil {
		return amount
	}
	shield := player.Equipment().ItemAt(game.ShieldSlot)
	if !shield.IsValid() || !spectralShields[shield.ID()] {
		return amount
	}
	if amount == 1 {
		if s.rand() < 0.5 {
			return 1
		}
		return 0
	}
	return amount / 2
}

func (f *fight) dying() {
	f.pools = nil
	kept := f.souls[:0]
	for _, s := range f.souls {
		if !s.attacked {
			f.state.remove(s.npc)
		} else {
			kept = append(kept, s)
		}
	}
	f.souls = kept
	f.tickCount++
	f.tickSouls()
}

func (f *fight) stop() {
	f.stopped = true
	for _, s := range f.souls {
		f.state.remove(s.npc)
	}
	f.souls = nil
	f.pools = nil
	if f.state.fights[f.npc] == f {
		delete(f.state.fights, f.npc)
	}
}
