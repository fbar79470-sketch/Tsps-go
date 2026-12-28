package farming

import (
	"encoding/json"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Hespori is the Go port of Hespori.Farming.js (383 lines):
// the Hespori boss in the Farming Guild cave, its flower
// shields, the vine entangle, the deathbank (Arno's item
// retrieval) and the quest Hespori (Hesperi in the wild,
// HESPORI_2). NPC ids are NpcIdentifiers values, cache-probed
// in the plan §1.7: HESPORI 8583, FLOWER 8584, HESPORI_2
// 11192, FLOWER_2 11193.

// hesporiFight is one Hespori fight (Hespori FIGHTS): the
// player, the patch, the cave area, the boss and its
// flowers, the phase/attack counters, the vine-entangle
// deadline and the death-capture flag.
type hesporiFight struct {
	player        *game.Player
	patch         *Patch
	patchLoc      game.Location
	area          *game.PrivateArea
	quest         bool
	boss          *game.NPC
	flowers       []*game.NPC
	phase         int
	attacks       int
	vinesUntil    int64
	escapeClicks  int
	maxHitpoints  int
	deathCaptured bool
}

// hesporiEntry is a pending harvest entry (Hespori ENTRIES):
// the tile and area the player stood on when the harvest
// was clicked; the deferred fight start only fires while
// both still match.
type hesporiEntry struct {
	position game.Location
	area     *game.Area
}

const (
	hesporiNPCID       = 8583
	hesporiFlowerNPCID = 8584
	questHesporiNPCID  = 11192
	questFlowerNPCID   = 11193

	hesporiAnimSpawn   = 8221
	hesporiAnimSpecial = 8223
	hesporiAnimRanged  = 8224

	hesporiProjRange    = 1639
	hesporiProjMagic    = 1640
	hesporiProjVines    = 1642
	hesporiGraphicVines = 1643

	hesporiHarvestSound  = 4059
	hesporiBossHitpoints = 300

	hesporiDeathbankCost = 25000
)

// hesporiExit / hesporiEntryLoc / hesporiHarvestTile are the
// cave Exit, cave Entry and harvest tile (Hespori EXIT,
// ENTRY, HARVEST_TILE).
var (
	hesporiExit        = game.Location{X: 1230, Y: 3730, Z: 0}
	hesporiEntryLoc    = game.Location{X: 1242, Y: 10082, Z: 0}
	hesporiHarvestTile = game.Location{X: 1246, Y: 10085, Z: 0}
)

// hesporiBoundary is the cave boundary (HesporiArea).
var hesporiBoundary = game.NewBoundary(1216, 1279, 10048, 10111, 0)

// newHesporiArea builds a Hespori cave area (HesporiArea):
// multi-combat, per-tick process, post-leave logout, and
// the can-attack gate.
func (s *shared) newHesporiArea() *game.PrivateArea {
	area := game.NewPrivateArea([]game.Boundary{hesporiBoundary})
	area.ProcessHook = func(actor game.AreaActor) {
		if actor == nil {
			return
		}
		s.hesporiProcess(actor)
	}
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor == nil {
			return
		}
		if p := actor.AsPlayer(); p != nil {
			s.hesporiLogout(p)
		}
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		return s.hesporiCanAttackCheck(attacker, target)
	}
	s.hesporiAreas[area.Area] = area
	return area
}

// hesporiSpawn spawns a fight NPC owned by the fight's
// player (Hespori spawn): no wander, no movement, no
// default respawn, entered into the cave area.
func (s *shared) hesporiSpawn(fight *hesporiFight, id, x, y int) *game.NPC {
	npc := game.NewNPC(id, game.Location{X: x, Y: y, Z: 0})
	if npc == nil {
		return nil
	}
	// NPC.Visible defaults to false in Go (npc.go) — the world
	// spawns set it (spawns.go:129), and a dynamically spawned
	// NPC must too, or no sync pass will ever include it in a
	// player's local list and the client never sees it (found
	// live in Phase 57: the boss spawned but never rendered).
	npc.Visible = true
	if npc.MovementQueue() != nil {
		npc.MovementQueue().SetBlockMovement(true)
	}
	if fight.area != nil {
		fight.area.Enter(npc)
	}
	s.npcFights[npc] = fight
	if s.addNPC != nil {
		s.addNPC(npc)
	}
	return npc
}

// hesporiRemove removes a fight NPC (the TS
// World.getRemoveNPCQueue push).
func (s *shared) hesporiRemove(npc *game.NPC) {
	if npc == nil {
		return
	}
	delete(s.npcFights, npc)
	if s.removeNPC != nil {
		s.removeNPC(npc)
	}
}

// hesporiFlowers respawns the fight's flower shields
// (Hespori flowers): four flowers around the patch, one
// per corner, and the phase advances.
func (s *shared) hesporiFlowers(fight *hesporiFight) {
	if fight == nil {
		return
	}
	for _, flower := range fight.flowers {
		s.hesporiRemove(flower)
	}
	flowerID := hesporiFlowerNPCID
	if fight.quest {
		flowerID = questFlowerNPCID
	}
	fight.flowers = nil
	for _, offset := range [][2]int{{-3, -3}, {-3, 5}, {5, -3}, {5, 5}} {
		flower := s.hesporiSpawn(fight, flowerID, fight.patchLoc.X+offset[0], fight.patchLoc.Y+offset[1])
		if flower != nil {
			fight.flowers = append(fight.flowers, flower)
		}
	}
	fight.phase++
}

// hesporiStartFight starts a Hespori fight (Hespori
// startFight): the deathbank warning first (a choose
// dialogue in Go — the TS Arno variant dialogue has no Go
// mechanism; see hesporiReentryAction), then the cave
// area, the message, the sound, the harvest tile, the
// boss and its flowers.
func (s *shared) hesporiStartFight(p *game.Player, patch *Patch, acceptedWarning bool) {
	if p == nil || patch == nil {
		return
	}
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if _, fighting := s.hespori[p]; fighting {
		return
	}
	if stString(state, "status") != "grown" {
		return
	}
	farm := s.farmFor(p)
	if deathbank, ok := farm["deathbank"].([]any); ok && len(deathbank) > 0 && !acceptedWarning {
		s.choose(p, []choiceEntry{
			{"Leave the cave", func() {
				if current := p.Area(); current != nil {
					current.Leave(p, false)
				}
				game.MovePlayerTo(p, hesporiExit)
			}},
			{"Fight the Hespori anyway", func() {
				s.hesporiStartFight(p, patch, true)
			}},
		}, "Arno is holding items you lost in the cave.")
		return
	}
	var area *game.PrivateArea
	if current := p.Area(); current != nil {
		area = s.hesporiAreas[current]
	}
	if area == nil {
		area = s.newHesporiArea()
	}
	if p.Area() != area.Area {
		if current := p.Area(); current != nil {
			current.Leave(p, false)
		}
		area.Enter(p)
	}
	p.SendMessage("The Hespori doesn't take kindly to your attempt to harvest it.")
	sound(p, hesporiHarvestSound)
	game.MovePlayerTo(p, hesporiHarvestTile)
	fight := &hesporiFight{player: p, patch: patch, patchLoc: game.Location{X: patch.X, Y: patch.Y, Z: patch.Z}, area: area}
	s.hespori[p] = fight
	fight.boss = s.hesporiSpawn(fight, hesporiNPCID, patch.X, patch.Y)
	if fight.boss != nil {
		fight.boss.SetAttribute(game.RecoilImmuneAttribute, true)
		fight.boss.SetHitpoints(hesporiBossHitpoints)
		fight.maxHitpoints = hesporiBossHitpoints
		fight.boss.PerformAnimation(hesporiAnimSpawn, 0)
	}
	s.hesporiFlowers(fight)
	if fight.boss != nil {
		fight.boss.GetCombat().Attack(&p.Mobile)
	}
	state["hesporiFight"] = true
	s.syncPatch(p, patch)
}

// ---------------------------------------------------------------------------
// Combat method (HesporiCombat)
// ---------------------------------------------------------------------------

// hesporiMethod is the Hespori boss combat method
// (HesporiCombat): ranged/magic alternating attacks, every
// 9th a vine entangle special. The style/special are set
// in Start for the attack being launched; Type reads the
// current style (the initial attack is ranged).
type hesporiMethod struct {
	game.BaseCombatMethod
	s       *shared
	special bool
	style   game.CombatType
}

// Type is the current attack style (HesporiCombat type):
// the constructor starts it at ranged.
func (m *hesporiMethod) Type() game.CombatType { return m.style }

// AttackSpeed is 6 ticks (HesporiCombat attackSpeed).
func (m *hesporiMethod) AttackSpeed(attacker *game.Mobile) int { return 6 }

// AttackDistance is 16 tiles (HesporiCombat attackDistance).
func (m *hesporiMethod) AttackDistance(attacker *game.Mobile) int { return 16 }

// CanAttack answers whether the NPC may attack the target
// (HesporiCombat canAttack): only its own fight's player.
func (m *hesporiMethod) CanAttack(attacker, target *game.Mobile) bool {
	if m == nil || m.s == nil || attacker == nil || target == nil {
		return false
	}
	fight := m.s.npcFights[attacker.AsNPC()]
	if fight == nil || fight.player == nil {
		return false
	}
	return target.AsPlayer() == fight.player
}

// Start launches one attack (HesporiCombat start): the
// 9th attack is the vine special (a 30-40 second entangle
// window in TS, approximated by the 10-tick vinesUntil
// deadline); otherwise a ranged or magic projectile.
func (m *hesporiMethod) Start(attacker, target *game.Mobile) {
	if m == nil || m.s == nil || attacker == nil || target == nil {
		return
	}
	fight := m.s.npcFights[attacker.AsNPC()]
	if fight == nil {
		return
	}
	m.special = (fight.attacks+1)%9 == 0
	fight.attacks++
	if mathRandFloat64() < 0.5 {
		m.style = game.CombatTypeRanged
	} else {
		m.style = game.CombatTypeMagic
	}
	anim := hesporiAnimSpecial
	if m.style == game.CombatTypeRanged && !m.special {
		anim = hesporiAnimRanged
	}
	attacker.PerformAnimation(anim, 0)
	projectile := hesporiProjVines
	if !m.special {
		if m.style == game.CombatTypeRanged {
			projectile = hesporiProjRange
		} else {
			projectile = hesporiProjMagic
		}
	}
	if source := attacker.AsNPC(); source != nil {
		if victim := target.AsPlayer(); victim != nil {
			game.CreateProjectile(source, victim, projectile, 40, 65, 31, 43).SendProjectile()
		}
	}
	if !m.special {
		return
	}
	fight.vinesUntil = m.s.cycle() + 10
	fight.escapeClicks = 0
	if player := target.AsPlayer(); player != nil && player.MovementQueue() != nil {
		player.MovementQueue().SetBlockMovement(true)
		player.MovementQueue().Reset(true)
	}
	target.GetCombat().Reset()
	target.PerformGraphic(hesporiGraphicVines, 0, 0)
	if player := target.AsPlayer(); player != nil {
		player.SendMessage("Hespori entangles you in some vines!")
	}
}

// Hits rolls the attack's hits (HesporiCombat hits): the
// special has none; ranged is two spore hits (0-8 each),
// magic one wave (0-14). Protect from Missiles caps each
// spore at 2 and Protect from Magic caps the wave at 3 —
// a cap, not a quarter of the roll. The boss's attacks
// bypass protection-prayer reduction (hesporiHitRoll), so
// the cap is applied here and the engine still rolls
// accuracy (0 on a miss) and caps to remaining HP.
func (m *hesporiMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m == nil || m.special || attacker == nil || target == nil {
		return nil
	}
	ranged := m.style == game.CombatTypeRanged
	count := 1
	maxDamage := 14
	prayer := game.PrayerProtectFromMagic
	cap := 3
	if ranged {
		count = 2
		maxDamage = 8
		prayer = game.PrayerProtectFromMissiles
		cap = 2
	}
	out := make([]*game.PendingHit, 0, count)
	for i := 0; i < count; i++ {
		damage := int(mathRandFloat64() * float64(maxDamage+1))
		if game.PrayerActive(target, prayer) && damage > cap {
			damage = cap
		}
		hit := game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
			Delay:  2 + i,
			Damage: &damage,
		})
		out = append(out, hit)
	}
	return out
}

// HandleAfterHitEffects poisons the target (HesporiCombat
// handleAfterHitEffects): 1/8 on a damaging hit, severity
// 4 (the proc probability is a TS-documented estimate).
func (m *hesporiMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil || hit.TotalDamage() <= 0 || mathRandFloat64() >= 0.125 {
		return
	}
	game.PoisonEntity(hit.Target(), 4, 0)
}

// registerHesporiCombat registers the Hespori combat
// method for the boss and the quest boss (Hespori
// registerNpcCombatMethodProvider): non-singleton, since
// the method holds per-attack state.
func (s *shared) registerHesporiCombat() {
	if s == nil || s.api == nil {
		return
	}
	s.api.RegisterNpcCombatMethodProvider([]int{hesporiNPCID, questHesporiNPCID}, func(npc *game.NPC) any {
		return &hesporiMethod{s: s, style: game.CombatTypeRanged}
	}, false)
}

// ---------------------------------------------------------------------------
// Combat hooks (Hespori hesporiHitRoll / hesporiDamage /
// hesporiHit)
// ---------------------------------------------------------------------------

// hesporiHitRoll answers combat hit rolls (Hespori
// hesporiHitRoll): the boss bypasses protection prayer
// (its prayer cap is applied in Hits instead); a flower
// is always accurately hit.
func (s *shared) hesporiHitRoll(event *plugins.CombatHitRollEvent) {
	if event == nil {
		return
	}
	if fight := s.npcFights[event.Attacker.AsNPC()]; fight != nil && fight.boss != nil && event.Attacker.AsNPC() == fight.boss {
		event.BypassProtectionPrayer = true
	}
	if fight := s.npcFights[event.Target.AsNPC()]; fight != nil {
		for _, flower := range fight.flowers {
			if event.Target.AsNPC() == flower {
				event.ForceAccurate = true
				return
			}
		}
	}
}

// hesporiDamage answers combat hit damage (Hespori
// hesporiDamage): a flower takes full damage — one hit
// kills it.
func (s *shared) hesporiDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil {
		return
	}
	target := event.Target.AsNPC()
	if target == nil {
		return
	}
	fight := s.npcFights[target]
	if fight == nil || fight.quest {
		return
	}
	for _, flower := range fight.flowers {
		if target == flower {
			if hit, ok := event.Damage.(*game.HitDamage); ok && hit != nil {
				hit.SetDamage(target.Hitpoints)
			}
			return
		}
	}
}

// hesporiHit answers resolved combat hits (Hespori
// hesporiHit): a flower dies outright; damaging the boss
// past a third of its HP respawns the flowers.
func (s *shared) hesporiHit(event *plugins.CombatHitResolvedEvent) {
	if event == nil {
		return
	}
	target := event.Target.AsNPC()
	if target == nil {
		return
	}
	fight := s.npcFights[target]
	if fight == nil {
		return
	}
	for _, flower := range fight.flowers {
		if target == flower {
			if !fight.quest {
				target.SetHitpoints(0)
			}
			return
		}
	}
	if target != fight.boss || fight.phase >= 3 || fight.boss == nil {
		return
	}
	remaining := fight.boss.Hitpoints - fight.boss.GetCombat().HitQueue().QueuedDamage()
	if remaining <= 0 {
		return
	}
	threshold := float64(fight.maxHitpoints) * (1 - float64(fight.phase)/3)
	if float64(remaining) <= threshold {
		s.hesporiFlowers(fight)
	}
}

// ---------------------------------------------------------------------------
// Area process / can-attack / input (Hespori hesporiProcess /
// hesporiCanAttack / hesporiInput)
// ---------------------------------------------------------------------------

// hesporiProcess runs once per tick for a cave member
// (Hespori hesporiProcess): leaving the area ends the
// fight; an expired vine entangle releases and hits for
// 40-50. The quest keep-alive (getLastAttack) has no Go
// equivalent and is dropped (see the plan §3).
func (s *shared) hesporiProcess(payload any) {
	var p *game.Player
	switch v := payload.(type) {
	case *game.Player:
		p = v
	case game.AreaActor:
		if v != nil {
			p = v.AsPlayer()
		}
	case map[string]any:
		p, _ = v["player"].(*game.Player)
	}
	if p == nil {
		return
	}
	fight := s.hespori[p]
	if fight == nil {
		return
	}
	if fight.area == nil || p.Area() != fight.area.Area {
		s.hesporiLogout(p)
		return
	}
	if fight.vinesUntil != 0 && s.cycle() >= fight.vinesUntil {
		s.hesporiReleaseVines(fight)
		damage := 40 + int(mathRandFloat64()*11)
		p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(damage, game.HitMaskRed)})
	}
}

// hesporiCanAttackCheck answers the cave can-attack gate
// (Hespori hesporiCanAttack): flowers cannot attack; the
// fight's player is the only attacker, never while
// vine-bound, and never the boss while a flower lives.
// Nil means no opinion.
func (s *shared) hesporiCanAttackCheck(attacker, target game.AreaActor) *bool {
	deny := false
	if attacker != nil {
		if fight := s.npcFights[attacker.AsNPC()]; fight != nil {
			for _, flower := range fight.flowers {
				if attacker.AsNPC() == flower {
					return &deny
				}
			}
		}
	}
	if target == nil {
		return nil
	}
	fight := s.npcFights[target.AsNPC()]
	if fight == nil {
		return nil
	}
	attackerPlayer := attacker.AsPlayer()
	if attackerPlayer == nil || attackerPlayer != fight.player || fight.vinesUntil != 0 {
		return &deny
	}
	if target.AsNPC() == fight.boss {
		for _, flower := range fight.flowers {
			if flower != nil && flower.Hitpoints > 0 {
				return &deny
			}
		}
	}
	return nil
}

// hesporiCanAttack answers "hespori:quest-can-attack"
// (Hespori hesporiCanAttack): a map {attacker, target,
// allow *bool}.
func (s *shared) hesporiCanAttack(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	attacker, _ := event["attacker"].(game.AreaActor)
	target, _ := event["target"].(game.AreaActor)
	allow, _ := event["allow"].(*bool)
	if allow == nil {
		return
	}
	if result := s.hesporiCanAttackCheck(attacker, target); result != nil {
		*allow = *result
	}
}

// hesporiInput answers world input while vine-bound
// (Hespori hesporiInput): six escape attempts break the
// vines. The Go world-input event carries no packet type,
// so any world input counts as an escape attempt (the TS
// move/npc_option/spell_on_npc filter has no Go form).
func (s *shared) hesporiInput(req *worldInputRequest) {
	if req == nil || req.Player == nil {
		return
	}
	fight := s.hespori[req.Player]
	if fight == nil || fight.vinesUntil == 0 {
		return
	}
	fight.escapeClicks++
	if fight.escapeClicks < 6 {
		req.Player.SendMessage("You feel the vines loosen slightly as you try to move.")
		return
	}
	s.hesporiReleaseVines(fight)
	req.Player.SendMessage("You break free of the vines.")
}

// hesporiReleaseVines ends a vine entangle (Hespori
// releaseVines).
func (s *shared) hesporiReleaseVines(fight *hesporiFight) {
	if fight == nil {
		return
	}
	fight.vinesUntil = 0
	if fight.player != nil && fight.player.MovementQueue() != nil {
		fight.player.MovementQueue().SetBlockMovement(false)
	}
}

// ---------------------------------------------------------------------------
// Logout / death (Hespori hesporiLogout / hesporiDeathDrop /
// hesporiPlayerDeath)
// ---------------------------------------------------------------------------

// hesporiLogout ends a fight on logout or area leave
// (Hespori hesporiLogout): the patch's hesporiFight flag
// clears (a quest fight leaves it set), the vines release
// and the NPCs are removed.
func (s *shared) hesporiLogout(p *game.Player) {
	if p == nil {
		return
	}
	delete(s.hesporiEntries, p)
	fight := s.hespori[p]
	if fight == nil {
		return
	}
	if !fight.quest && fight.patch != nil {
		if state := s.stateFor(p, fight.patch); state != nil {
			state["hesporiFight"] = false
		}
	}
	s.hesporiReleaseVines(fight)
	for _, npc := range append([]*game.NPC{fight.boss}, fight.flowers...) {
		s.hesporiRemove(npc)
	}
	delete(s.hespori, p)
}

// hesporiLogoutPayload answers "hespori:quest-leave"
// (Hespori hesporiLogout): a map {player}.
func (s *shared) hesporiLogoutPayload(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p != nil {
		s.hesporiLogout(p)
	}
}

// hesporiDeathDrop captures a death's items into the
// farm's deathbank (Hespori hesporiDeathDrop): the default
// drop is suppressed and Arno holds the items. The meta is
// round-tripped through JSON into plain values so the farm
// map stays JSON-safe.
func (s *shared) hesporiDeathDrop(event *plugins.PlayerDeathItemDropEvent) {
	if event == nil || event.Player == nil {
		return
	}
	fight := s.hespori[event.Player]
	if fight == nil || fight.quest || !event.DropEligible {
		return
	}
	farm := s.farmFor(event.Player)
	if !fight.deathCaptured {
		farm["deathbank"] = []any{}
		farm["deathbankPaid"] = false
		fight.deathCaptured = true
	}
	meta := map[string]any{}
	if raw, err := json.Marshal(event.Item.Meta()); err == nil {
		_ = json.Unmarshal(raw, &meta)
	}
	bank, _ := farm["deathbank"].([]any)
	bank = append(bank, map[string]any{
		"id":     event.Item.ID(),
		"amount": event.Item.Amount(),
		"meta":   meta,
	})
	farm["deathbank"] = bank
	event.SuppressDefaultDrop = true
	event.Handled = true
}

// hesporiPlayerDeath handles a death in the cave (Hespori
// hesporiPlayerDeath): an unsafe death without captured
// items still destroys the previous retrieval. There is
// no Go should-drop-items query; dropping is assumed.
func (s *shared) hesporiPlayerDeath(event *plugins.PlayerDeathEvent) {
	if event == nil || event.Player == nil {
		return
	}
	fight := s.hespori[event.Player]
	if fight == nil || fight.deathCaptured {
		return
	}
	farm := s.farmFor(event.Player)
	farm["deathbank"] = []any{}
	farm["deathbankPaid"] = false
}

// ---------------------------------------------------------------------------
// Loot / quest (Hespori hesporiLoot / finishQuestHespori /
// questHesporiDeath / challengeHespori)
// ---------------------------------------------------------------------------

// hesporiLoot handles the Hespori drop roll (Hespori
// hesporiLoot): the drop table's main roll supplies the
// loot, minus the anima seeds and the Tangleroot; one
// anima seed (1-2) is guaranteed. The loot waits in the
// patch state until the patch is dug clear.
func (s *shared) hesporiLoot(payload any) {
	event, ok := payload.(*npcdrops.GeneratedEvent)
	if !ok || event == nil || event.NPC == nil {
		return
	}
	fight := s.npcFights[event.NPC]
	if fight == nil || fight.boss != event.NPC {
		return
	}
	event.Handled = true
	if fight.quest {
		s.finishQuestHespori(fight)
		return
	}
	anima := []int{
		s.tables.ItemID("Attas seed"),
		s.tables.ItemID("Iasor seed"),
		s.tables.ItemID("Kronos seed"),
	}
	tangleroot := s.tables.ItemID("Tangleroot")
	loot := make([]npcdrops.Drop, 0, len(event.Drops)+1)
	for _, drop := range event.Drops {
		skip := drop.ItemID == tangleroot
		for _, seed := range anima {
			if drop.ItemID == seed {
				skip = true
			}
		}
		if !skip {
			loot = append(loot, drop)
		}
	}
	loot = append(loot, npcdrops.Drop{
		ItemID: anima[int(mathRandFloat64()*float64(len(anima)))],
		Amount: 1 + int(mathRandFloat64()*2),
	})
	stored := make([]any, 0, len(loot))
	for _, drop := range loot {
		id := drop.ItemID
		if drop.Noted {
			if def := s.tables.defs.GetItem(id); def != nil && def.Note >= 0 {
				id = def.Note
			}
		}
		stored = append(stored, map[string]any{"itemId": id, "amount": drop.Amount})
	}
	if state := s.stateFor(fight.player, fight.patch); state != nil {
		state["hesporiLoot"] = stored
		state["hesporiFight"] = false
	}
	s.hesporiReleaseVines(fight)
	for _, flower := range fight.flowers {
		s.hesporiRemove(flower)
	}
	fight.flowers = nil
	delete(s.hespori, fight.player)
	if fight.player != nil && fight.patch != nil {
		s.syncPatch(fight.player, fight.patch)
		fight.player.SendMessage("The Hespori is defeated. Clear the patch to collect your harvest.")
	}
}

// finishQuestHespori ends a quest Hespori fight (Hespori
// finishQuestHespori): the flowers are removed and the
// quest is told the boss is defeated.
func (s *shared) finishQuestHespori(fight *hesporiFight) {
	if fight == nil {
		return
	}
	if _, ok := s.hespori[fight.player]; !ok {
		return
	}
	s.hesporiReleaseVines(fight)
	for _, flower := range fight.flowers {
		s.hesporiRemove(flower)
	}
	fight.flowers = nil
	delete(s.hespori, fight.player)
	s.ask("hespori:quest-defeated", map[string]any{"player": fight.player})
}

// questHesporiDeath handles a quest Hespori death (Hespori
// questHesporiDeath).
func (s *shared) questHesporiDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	fight := s.npcFights[event.NPC]
	if fight != nil && fight.quest && fight.boss == event.NPC {
		s.finishQuestHespori(fight)
	}
}

// challengeHespori starts a quest Hespori fight (Hespori
// challengeHespori): the wild quest Hespori shares the
// farming boss's attacks and flower shields. The payload
// is a map {player, location (*Patch or Location), area
// (*PrivateArea), handled *bool}.
func (s *shared) challengeHespori(payload any) {
	event, ok := payload.(map[string]any)
	if !ok || event == nil {
		return
	}
	p, _ := event["player"].(*game.Player)
	if p == nil {
		return
	}
	if _, fighting := s.hespori[p]; fighting {
		if handled, ok := event["handled"].(*bool); ok && handled != nil {
			*handled = true
		}
		return
	}
	var patchLoc game.Location
	var patch *Patch
	switch loc := event["location"].(type) {
	case *Patch:
		patch = loc
		if loc != nil {
			patchLoc = game.Location{X: loc.X, Y: loc.Y, Z: loc.Z}
		}
	case game.Location:
		patchLoc = loc
	}
	area, _ := event["area"].(*game.PrivateArea)
	if area == nil {
		area = s.newHesporiArea()
		if p.Area() != area.Area {
			if current := p.Area(); current != nil {
				current.Leave(p, false)
			}
			area.Enter(p)
		}
	}
	fight := &hesporiFight{player: p, patch: patch, patchLoc: patchLoc, area: area, quest: true}
	s.hespori[p] = fight
	fight.boss = s.hesporiSpawn(fight, questHesporiNPCID, patchLoc.X, patchLoc.Y)
	if fight.boss != nil && fight.boss.Definition() != nil {
		fight.maxHitpoints = fight.boss.Definition().Hitpoints()
	}
	s.hesporiFlowers(fight)
	if fight.boss != nil {
		fight.boss.GetCombat().Attack(&p.Mobile)
	}
	if handled, ok := event["handled"].(*bool); ok && handled != nil {
		*handled = true
	}
}

// ---------------------------------------------------------------------------
// NPC / cave / harvest (Hespori hesporiNpc / hesporiCave /
// harvestHespori)
// ---------------------------------------------------------------------------

// hesporiNpc handles Arno's Collect action (Hespori
// hesporiNpc): 25,000 coins retrieves the deathbank, or
// the items are collected free once paid.
func (s *shared) hesporiNpc(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil {
		return
	}
	if event.DefinitionName != "Arno" {
		return
	}
	action := ""
	if event.ClickType >= 1 && event.ClickType-1 < len(event.Actions) {
		action = strings.ToLower(event.Actions[event.ClickType-1])
	}
	if action != "collect" {
		return
	}
	event.Handled = true
	p := event.Player
	farm := s.farmFor(p)
	bank, _ := farm["deathbank"].([]any)
	if len(bank) == 0 {
		p.SendMessage("Arno has no items for you.")
		return
	}
	paid := stBool(farm, "deathbankPaid")
	label := "Collect your items"
	if !paid {
		label = "Retrieve items (25,000 coins)"
	}
	npc := event.NPC
	s.choose(p, []choiceEntry{{label, func() {
		if !p.Location().IsWithinDistance(npc.Location(), 5) {
			return
		}
		farm := s.farmFor(p)
		if !stBool(farm, "deathbankPaid") {
			if p.Inventory().GetAmount(game.CoinsItemID) < hesporiDeathbankCost {
				p.SendMessage("You need 25,000 coins.")
				return
			}
			p.Inventory().DeleteNumber(game.CoinsItemID, hesporiDeathbankCost)
			farm["deathbankPaid"] = true
		}
		bank, _ := farm["deathbank"].([]any)
		for index := 0; index < len(bank); {
			saved, _ := bank[index].(map[string]any)
			if saved == nil {
				index++
				continue
			}
			item := game.NewItem(stInt(saved, "id"), stInt(saved, "amount"))
			if meta, ok := saved["meta"].(map[string]any); ok {
				for key, value := range meta {
					if raw, err := json.Marshal(value); err == nil {
						item.SetMetaValue(key, raw)
					}
				}
			}
			amount := p.Inventory().GetAddableAmount(item)
			if amount <= 0 {
				index++
				continue
			}
			item = game.NewItem(item.ID(), amount)
			if meta, ok := saved["meta"].(map[string]any); ok {
				for key, value := range meta {
					if raw, err := json.Marshal(value); err == nil {
						item.SetMetaValue(key, raw)
					}
				}
			}
			p.Inventory().AddItem(item)
			saved["amount"] = stInt(saved, "amount") - amount
			if stInt(saved, "amount") <= 0 {
				bank = append(bank[:index], bank[index+1:]...)
			} else {
				index++
			}
		}
		farm["deathbank"] = bank
	}}}, "")
}

// hesporiCave handles the Hespori cave entrance/exit
// (Hespori hesporiCave): the exit leaves the cave, the
// entrance enters it. The league echo-orb prompt
// ("echo-boss:entry") has no Go consumer, so entering
// always proceeds directly.
func (s *shared) hesporiCave(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	name := ""
	if event.Definition != nil {
		name = strings.ToLower(event.Definition.Name())
	}
	if !strings.Contains(name, "cave") {
		return
	}
	loc := event.Location
	if loc.X < 1216 || loc.X > 1279 {
		return
	}
	action := strings.ToLower(event.Option)
	if !event.HasOption && event.Definition != nil {
		actions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType-1 < len(actions) {
			action = strings.ToLower(actions[event.ClickType-1])
		}
	}
	p := event.Player
	if loc.Y > 10048 && loc.Y < 10112 && (action == "exit" || action == "quick-exit") {
		event.Handled = true
		s.hesporiLogout(p)
		if current := p.Area(); current != nil {
			current.Leave(p, false)
		}
		game.MovePlayerTo(p, hesporiExit)
		return
	}
	if loc.Y > 3700 && loc.Y < 3730 && action == "enter" {
		event.Handled = true
		s.enterHesporiCave(p)
	}
}

// enterHesporiCave moves a player into a fresh Hespori
// cave area (Hespori enterCave).
func (s *shared) enterHesporiCave(p *game.Player) {
	if p == nil {
		return
	}
	area := s.newHesporiArea()
	if current := p.Area(); current != nil {
		current.Leave(p, false)
	}
	area.Enter(p)
	game.MovePlayerTo(p, hesporiEntryLoc)
}

// harvestHespori handles harvesting a grown Hespori patch
// (Hespori harvestHespori): a defeated Hespori's patch is
// dug clear with the loot; otherwise the fight starts on
// the next tick, the player moved in front of the patch
// (the harvest is refused as the fight begins).
func (s *shared) harvestHespori(p *game.Player, patch *Patch) {
	if p == nil || patch == nil {
		return
	}
	state := s.stateFor(p, patch)
	if state == nil {
		return
	}
	if loot, ok := state["hesporiLoot"].([]any); ok && len(loot) > 0 {
		if !s.requireTool(p, "Spade", "You need a spade to clear a farming patch.") {
			return
		}
		if p.Inventory().GetFreeSlots() < 2 {
			p.GetDialogueManager().StartDialogues(game.NewDialogueChainBuilder().Add(
				game.NewStatementDialogue(0, "You need at least two free spaces in your inventory to clear this patch."),
			))
			return
		}
		s.startClear(p, patch, "You start digging the farming patch...", func() {
			current := s.stateFor(p, patch)
			if current == nil || current["hesporiLoot"] == nil {
				return
			}
			remaining, _ := current["hesporiLoot"].([]any)
			for len(remaining) > 0 {
				drop, _ := remaining[0].(map[string]any)
				if drop == nil {
					remaining = remaining[1:]
					current["hesporiLoot"] = remaining
					continue
				}
				if !s.give(p, stInt(drop, "itemId"), stInt(drop, "amount")) {
					return
				}
				remaining = remaining[1:]
				current["hesporiLoot"] = remaining
			}
			spam(p, "You have successfully cleared this patch for new crops.")
			if crop := s.tables.Crops["HESPORI"]; crop != nil {
				s.award(p, crop.HarvestXP, crop)
				s.awardPendingPlantExperience(p, patch, current)
				s.cropRewards(p, crop)
			}
			s.clearPatch(p, patch)
		})
		return
	}
	if _, fighting := s.hespori[p]; fighting {
		return
	}
	if stString(state, "status") != "grown" {
		return
	}
	entry := &hesporiEntry{position: p.Location(), area: p.Area()}
	s.hesporiEntries[p] = entry
	s.after(p, 1, func() {
		if s.hesporiEntries[p] != entry {
			return
		}
		delete(s.hesporiEntries, p)
		if !p.IsRegistered() || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || playerBusy(p) {
			return
		}
		if p.Area() != entry.area || p.Location() != entry.position {
			return
		}
		if current := s.stateFor(p, patch); current == nil || stString(current, "status") != "grown" {
			return
		}
		s.hesporiStartFight(p, patch, false)
	})
}

// hesporiReentryAction answers "npc-dialogue:action" for
// the Arno re-entry warning (Hespori reentryAction): a
// no-op in Go. The TS warning is a dialogue-variant flow
// (npc-dialogue:start with a variant page and step
// sessions); Go has no variant-dialogue mechanism, so the
// warning is a plain choose dialogue in hesporiStartFight
// instead.
func (s *shared) hesporiReentryAction(payload any) {}

// hesporiWarningInterfaceChanged cancels a pending
// re-entry warning when the interface changes (Hespori
// warningInterfaceChanged): a no-op in Go — the warning
// is a modal choose dialogue, not an interface, so there
// is nothing to cancel.
func (s *shared) hesporiWarningInterfaceChanged(payload any) {}
