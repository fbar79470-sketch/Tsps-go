package toxicblowpipe

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The blowpipe combat method, ammo resolver/handler, bonus
// provider, and special heal/venom (ToxicBlowpipe.plugin.js
// combatMethod/spendArmedShot/maybeConsumeLoadedDart/
// maybeConsumeScale/dartSaved/rangedAmmoResolverResolve/
// rangedAmmoHandler*/bonusProviderApply/
// combatMethodResolverResolve/rememberDamage).

var (
	ordinaryMethod = &blowpipeMethod{special: false}
	specialMethod  = &blowpipeMethod{special: true}
)

// pendingSpend is the armed shot per player: the pipe's id
// and meta at Start, spent once its hit is rolled. TS holds
// the item object; Go re-resolves by id+meta (worn first,
// then inventory).
type armedShot struct {
	itemID int
	meta   string
}

var pendingSpend = map[*game.Player]armedShot{}

// uncappedDamage remembers a special hit's pre-cap damage
// for the heal (rememberDamage).
var uncappedDamage = map[*game.PendingHit]int{}

func rememberDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil {
		return
	}
	player := event.Attacker.AsPlayer()
	if player == nil || !player.GetCombat().IsSpecialActivated() {
		return
	}
	special := player.GetCombat().GetCombatSpecial()
	if special == nil || special.ID != "toxic_blowpipe" {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	damage, dok := event.Damage.(*game.HitDamage)
	if ok && dok && hit != nil && damage != nil {
		uncappedDamage[hit] = damage.Damage()
	}
}

func methodResolver(attacker *game.Player) game.CombatMethod {
	item, ok := equippedPipe(attacker)
	if !ok || !isChargedPipe(item.ID()) {
		return nil
	}
	combat := attacker.GetCombat()
	if combat.IsSpecialActivated() {
		if special := combat.GetCombatSpecial(); special != nil && special.ID == "toxic_blowpipe" {
			return specialMethod
		}
	}
	return ordinaryMethod
}

func ammoResolver(player *game.Player, weapon game.Item) *game.AmmunitionData {
	if !isChargedPipe(weapon.ID()) {
		return nil
	}
	st := readState(weapon)
	if st.DartID <= 0 {
		return nil
	}
	return game.AmmunitionDataForItem(st.DartID)
}

// isPipeWeapon reports whether the resolved ranged weapon
// is a blowpipe's (the handler gate): the worn charged pipe
// resolved to ranged data. TS compares weapon singletons;
// Go compares the worn item, which is what resolved it.
func isPipeWeapon(p *game.Player) bool {
	if p == nil || p.GetCombat().RangedWeapon() == nil {
		return false
	}
	item, ok := equippedPipe(p)
	return ok && isChargedPipe(item.ID())
}

func checkAmmoHandler(p *game.Player, amountRequired int, silent bool) *bool {
	if !isPipeWeapon(p) {
		return nil
	}
	item, _ := equippedPipe(p)
	ready := isReady(p, item, amountRequired, silent)
	return &ready
}

func decrementAmmoHandler(p *game.Player, pos game.Location, amount int) bool {
	if !isPipeWeapon(p) {
		return false
	}
	item, ok := equippedPipe(p)
	if !ok {
		p.GetCombat().Reset()
		return true
	}
	if kind := kindOf(item); kind != nil && !kind.scales {
		// Darts are its only ammunition.
		depleted := false
		for shot := 0; shot < amount && !depleted; shot++ {
			depleted = maybeConsumeLoadedDart(p)
		}
		if depleted {
			refreshState(p, -1, true)
		}
		return true
	}
	// Content may keep some shots from costing a scale;
	// extra gives scales back, capped by sanitize.
	saving := map[string]any{
		"player": p, "itemId": item.ID(), "amount": amount,
		"saved": 0, "extra": 0,
	}
	if emit != nil {
		emit("ranged:ammo-saving", saving)
	}
	saved := savingInt(saving, "saved")
	if saved > amount {
		saved = amount
	}
	if saved < 0 {
		saved = 0
	}
	scales := amount - saved
	if extra := savingInt(saving, "extra"); extra > 0 {
		updateState(&item, func(st state) state {
			st.Scales += extra
			return st
		})
		writeEquipped(p, item)
	}
	depleted := false
	for i := 0; i < scales; i++ {
		item, _ = equippedPipe(p)
		remaining := 0
		updateState(&item, func(st state) state {
			st.Scales--
			if st.Scales < 0 {
				st.Scales = 0
			}
			remaining = st.Scales
			return st
		})
		writeEquipped(p, item)
		if remaining <= 0 {
			depleted = true
			break
		}
	}
	if depleted {
		refreshState(p, -1, true)
		p.SendMessage("Your Toxic blowpipe has run out of scales!")
		p.GetCombat().Reset()
	}
	return true
}

func savingInt(saving map[string]any, key string) int {
	switch value := saving[key].(type) {
	case int:
		return value
	case float64:
		return int(value)
	}
	return 0
}

// bonusProvider: charged and ready, the pipe's ranged
// attack/strength read as kind + loaded dart, replacing the
// definition bonuses.
func bonusProvider(p *game.Player, bonuses *[14]float64, itemBonuses func(itemID int) []float64) {
	item, ok := equippedPipe(p)
	if !ok || !isChargedPipe(item.ID()) || !isCharged(item, 1) {
		return
	}
	st := readState(item)
	if !isDart(st.DartID) {
		return
	}
	kind := kindOf(item)
	def := itemBonuses(item.ID())
	defAt := func(index int) float64 {
		if index < len(def) {
			return def[index]
		}
		return 0
	}
	bonuses[4] += float64(kind.attack) - defAt(4)
	bonuses[11] += float64(kind.strength+dartStrengths[st.DartID]) - defAt(11)
}

// dartSaved asks ranged:ammo-saving whether a scaleless
// pipe's dart is saved (a league relic); restock puts darts
// back.
func dartSaved(p *game.Player) bool {
	item, ok := equippedPipe(p)
	if !ok {
		return false
	}
	if kind := kindOf(item); kind == nil || kind.scales {
		return false
	}
	dartID := readState(item).DartID
	restock := func(amount int) int {
		current, ok := equippedPipe(p)
		if !ok {
			return 0
		}
		before := readState(current).DartAmount
		updateState(&current, func(st state) state {
			st.DartID = dartID
			st.DartAmount += amount
			return st
		})
		writeEquipped(p, current)
		after, _ := equippedPipe(p)
		return readState(after).DartAmount - before
	}
	saving := map[string]any{
		"player": p, "itemId": dartID, "amount": 1,
		"saved": 0, "restock": restock,
	}
	if emit != nil {
		emit("ranged:ammo-saving", saving)
	}
	return savingInt(saving, "saved") > 0
}

// maybeConsumeLoadedDart spends one loaded dart from the
// worn pipe (Ava recovery first); reports run-out.
func maybeConsumeLoadedDart(p *game.Player) bool {
	if dartSaved(p) {
		return false
	}
	if rollRandom(99) < game.AmmoRecovery(p) {
		return false
	}
	item, ok := equippedPipe(p)
	if !ok {
		return false
	}
	remaining := 0
	updateState(&item, func(st state) state {
		st.DartAmount--
		if st.DartAmount < 0 {
			st.DartAmount = 0
		}
		if st.DartAmount == 0 {
			st.DartID = -1
		}
		remaining = st.DartAmount
		return st
	})
	writeEquipped(p, item)
	if remaining <= 0 {
		name := "Toxic blowpipe"
		if kind := kindOf(item); kind != nil {
			name = kind.name
		}
		p.SendMessage("Your " + name + " has run out of darts!")
		p.GetCombat().Reset()
		return true
	}
	return false
}

// maybeConsumeScale spends a scale on a 2/3 roll; reports
// run-out.
func maybeConsumeScale(p *game.Player) bool {
	item, ok := equippedPipe(p)
	if !ok {
		return false
	}
	if kind := kindOf(item); kind != nil && !kind.scales {
		return false
	}
	if rollRandom(2) == 0 {
		return false
	}
	remaining := 0
	updateState(&item, func(st state) state {
		st.Scales--
		if st.Scales < 0 {
			st.Scales = 0
		}
		remaining = st.Scales
		return st
	})
	writeEquipped(p, item)
	if remaining <= 0 {
		p.SendMessage("Your Toxic blowpipe has run out of scales!")
		p.GetCombat().Reset()
		return true
	}
	return false
}

// spendArmedShot spends the dart and scale Start armed,
// once. The pipe may have moved: re-resolve by id+meta,
// worn first.
func spendArmedShot(p *game.Player) {
	armed, ok := pendingSpend[p]
	if !ok {
		return
	}
	delete(pendingSpend, p)
	// The spend reads the worn pipe; if the armed pipe is no
	// longer worn, spend from where it sits.
	if item, worn := equippedPipe(p); worn && item.ID() == armed.itemID && metaFingerprint(item) == armed.meta {
		dartsDepleted := maybeConsumeLoadedDart(p)
		scalesDepleted := maybeConsumeScale(p)
		if dartsDepleted || scalesDepleted {
			refreshState(p, -1, true)
		}
		return
	}
	for slot, held := range p.Inventory().Items() {
		if held.IsValid() && held.ID() == armed.itemID && metaFingerprint(held) == armed.meta {
			spendFromInventory(p, slot)
			return
		}
	}
}

// spendFromInventory is the armed spend when the pipe was
// unequipped between Start and Hits: same rolls, no Ava
// saving event (dartSaved reads the worn pipe upstream
// too — the object identity TS holds makes the saving read
// the same pipe; Go's worn-only read is the deviation).
func spendFromInventory(p *game.Player, slot int) {
	item := slotItem(p, slot)
	kind := kindOf(item)
	depleted := false
	if rollRandom(99) >= game.AmmoRecovery(p) {
		updateState(&item, func(st state) state {
			st.DartAmount--
			if st.DartAmount < 0 {
				st.DartAmount = 0
			}
			if st.DartAmount == 0 {
				st.DartID = -1
			}
			if st.DartAmount <= 0 {
				depleted = true
			}
			return st
		})
		if depleted {
			name := "Toxic blowpipe"
			if kind != nil {
				name = kind.name
			}
			p.SendMessage("Your " + name + " has run out of darts!")
			p.GetCombat().Reset()
		}
	}
	if kind != nil && kind.scales && rollRandom(2) != 0 {
		scalesOut := false
		updateState(&item, func(st state) state {
			st.Scales--
			if st.Scales < 0 {
				st.Scales = 0
			}
			scalesOut = st.Scales <= 0
			return st
		})
		if scalesOut {
			p.SendMessage("Your Toxic blowpipe has run out of scales!")
			p.GetCombat().Reset()
			depleted = true
		}
	}
	p.Inventory().SetItem(slot, item)
	if depleted {
		refreshState(p, slot, false)
	}
}

// blowpipeMethod is ToxicBlowpipeCombatMethod.
type blowpipeMethod struct {
	game.BaseCombatMethod
	special bool
}

func (m *blowpipeMethod) Type() game.CombatType { return game.CombatTypeRanged }

func (m *blowpipeMethod) CanAttack(attacker, target *game.Mobile) bool {
	player := attacker.AsPlayer()
	if player == nil {
		return false
	}
	item, ok := equippedPipe(player)
	if !ok || !isChargedPipe(item.ID()) {
		return false
	}
	return isReady(player, item, 1, false)
}

func (m *blowpipeMethod) CanPursue(attacker, target *game.Mobile) bool {
	player := attacker.AsPlayer()
	if player == nil {
		return false
	}
	item, ok := equippedPipe(player)
	return ok && isChargedPipe(item.ID()) && isReady(player, item, 1, true)
}

func (m *blowpipeMethod) ShouldRenew(attacker, target *game.Mobile) bool {
	player := attacker.AsPlayer()
	if player == nil {
		return true
	}
	game.RefreshRangedData(player)
	if player.GetCombat().RangedWeapon() == nil {
		return false
	}
	return game.CheckAmmo(player, 1, true)
}

func (m *blowpipeMethod) AttackSpeed(attacker *game.Mobile) int {
	base := 3
	if target := attacker.GetCombat().Target(); target != nil && target.IsPlayer() {
		base = 4
	}
	if ft := attacker.GetCombat().FightType(); ft != nil && ft.Rapid {
		if base-1 < 1 {
			return 1
		}
		return base - 1
	}
	return base
}

func (m *blowpipeMethod) AttackDistance(attacker *game.Mobile) int {
	if weapon := attacker.GetCombat().RangedWeapon(); weapon != nil && weapon.AttackDistance > 0 {
		return weapon.AttackDistance
	}
	return 6
}

func (m *blowpipeMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	delay := game.RangedHitDelay(attacker, target)
	hit := game.NewPendingHit(attacker, target, m, delay)
	// The shot is rolled with the pipe as it was loaded: the
	// last dart is spent only after the roll.
	if player := attacker.AsPlayer(); player != nil {
		spendArmedShot(player)
	}
	return []*game.PendingHit{hit}
}

func (m *blowpipeMethod) Start(attacker, target *game.Mobile) {
	player := attacker.AsPlayer()
	if player == nil {
		return
	}
	item, ok := equippedPipe(player)
	if !ok {
		player.GetCombat().Reset()
		return
	}
	st := readState(item)
	ammo := game.AmmunitionDataForItem(st.DartID)
	if st.DartID <= 0 || ammo == nil {
		name := "Toxic blowpipe"
		if kind := kindOf(item); kind != nil {
			name = kind.name
		}
		player.SendMessage("You must load darts into the " + name + ".")
		player.GetCombat().Reset()
		return
	}
	if m.special {
		attacker.PerformAnimation(876, 0)
	} else if anim := attacker.GetAttackAnim(target); anim != -1 {
		attacker.PerformAnimation(anim, 0)
	}
	if m.special {
		game.FireProjectile(attacker, target, ammo.ProjectileID, 40, 60, 40, 35)
	} else {
		edge := game.EdgeDistance(attacker, target)
		game.FireProjectile(attacker, target, ammo.ProjectileID, 32, 32+5*edge, 35.5, 36.5)
	}
	game.SendSound(attacker, game.SoundThrowDart)
	if m.special {
		game.SendSound(attacker, game.SoundToxicBlowpipeSpecial)
		drain := 50
		if special := player.GetCombat().GetCombatSpecial(); special != nil {
			drain = special.DrainAmount
		}
		player.GetCombat().DrainSpecial(drain)
	}
	pendingSpend[player] = armedShot{itemID: item.ID(), meta: metaFingerprint(item)}
}

// HandleAfterHitEffects: venom 1/4 on an accurate damaging
// hit from a venom pipe; the special heals half the
// uncapped damage.
func (m *blowpipeMethod) HandleAfterHitEffects(hit *game.PendingHit) {
	if hit == nil || hit.Attacker() == nil || hit.Target() == nil {
		return
	}
	player := hit.Attacker().AsPlayer()
	if player == nil {
		return
	}
	total := hit.TotalDamage()
	if uncapped, ok := uncappedDamage[hit]; ok {
		total = uncapped
		delete(uncappedDamage, hit)
	}
	if total <= 0 || !hit.IsAccurate() {
		return
	}
	// The pipe that fired it, not the one worn when it lands.
	if fired := hit.FiredRangedShot(); fired != nil && fired.Weapon != nil {
		if pair, ok := pipeByItem[fired.Weapon.ID()]; ok && pair.kind.venom && rollRandom(3) == 0 {
			game.PoisonEntity(hit.Target(), venomDamage, 2)
		}
	}
	if !m.special {
		return
	}
	heal := total / 2
	if heal <= 0 {
		return
	}
	skills := player.Skills()
	maxHP := skills.MaxLevel(game.SkillHitpoints)
	next := skills.CurrentLevel(game.SkillHitpoints) + heal
	if next > maxHP {
		next = maxHP
	}
	skills.SetCurrentLevel(game.SkillHitpoints, next, false)
	skills.UpdateSkill(game.SkillHitpoints)
}
