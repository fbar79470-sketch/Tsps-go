package castlewars

// Supplies, Bandages and Cloaks (Supplies.CastleWars.js,
// Bandages.CastleWars.js, Cloaks.CastleWars.js) plus the
// slice 2 registration entry point. The brew is registered
// with the Potions plugin through its potions:register
// custom event; bandage healing reads the bracelet effect
// from bracelet.go.

import (
	"math"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func init() {
	shared.registerSupplies = shared.registerSuppliesUnit
}

// registerSuppliesUnit wires every slice 2 unit. register.go
// calls it through the state.registerSupplies hook, after
// the game/flags units.
func (s *state) registerSuppliesUnit(api *plugins.Api) {
	s.api = api
	// Supplies.
	api.OnObjectInteraction(s.takeSupply)
	api.OnObjectRoute(s.routeToTap)
	api.OnSpellRuneBypass(s.supplyRunes)
	api.OnCanGainExperience(s.noCombatExperience)
	registerCastleWarsAmmoHandler()
	api.OnCustomEvent("ranged:ammo-permission", s.restrictCastleWarsAmmoEvent)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { s.registerSupplyPotions() })
	api.OnCustomEvent("castlewars:started-player", s.onStartedPlayer)
	api.OnCustomEvent("potions:area", s.allowSupplyPotions)
	// Bandages and cloaks.
	api.OnItemActionNamed("Bandages", map[string]plugins.ItemActionHandler{
		"Heal": s.healSelfWithBandage,
	}, nil)
	api.OnItemOnPlayer(s.healTeammateWithBandage, nil)
	api.OnItemActionNamed("Saradomin cloak", map[string]plugins.ItemActionHandler{
		"Surrender": s.surrenderCloak,
	}, nil)
	api.OnItemActionNamed("Zamorak cloak", map[string]plugins.ItemActionHandler{
		"Surrender": s.surrenderCloak,
	}, nil)
	// Bracelet, reward shop, scoreboard, settings and the
	// waiting-room form register from their own files.
	s.registerBracelet(api)
	s.registerRewardShop(api)
	s.registerScoreboard(api)
	s.registerSettings(api)
	s.registerWaitingRoom(api)
}

// onStartedPlayer is the castlewars:started-player listener:
// the bracelet charge spends first (Game chargeBracelet ran
// before the emit upstream), then the starting rune pouch.
func (s *state) onStartedPlayer(payload any) {
	event, ok := payload.(*CastleWarsStartedPlayerEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	s.chargeBracelet(event.Player)
	s.giveSupply(event.Player, itemRunePouch, 1,
		"Your rune pouch supplies unlimited combat runes during Castle Wars.")
}

// giveSupply hands out a supply item (Supplies giveSupply):
// the rune pouch is one per player, everything else fills
// free inventory slots up to the amount asked for.
func (s *state) giveSupply(p *game.Player, itemID, amount int, message string) {
	if !s.requirePlaying(p) {
		return
	}
	if itemID == itemRunePouch && p.Inventory().Contains(itemID) {
		p.SendMessage("You already have a Castle Wars rune pouch.")
		return
	}
	count := amount
	if free := p.Inventory().GetFreeSlots(); count > free {
		count = free
	}
	if count <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	if itemID == itemRunePouch {
		count = 1
	}
	p.Inventory().Adds(itemID, count)
	p.SendMessage(message)
}

// takeSupply is the supply-table click (Supplies
// takeSupply): click 2 takes five, anything else one.
func (s *state) takeSupply(e *plugins.ObjectInteractionEvent) {
	if e == nil || e.Player == nil {
		return
	}
	supply, ok := supplyTables[e.ObjectID]
	if !ok || !inGameBounds(e.Location) {
		return
	}
	e.Handled = true
	if !s.requirePlaying(e.Player) {
		return
	}
	amount := 1
	if e.ClickType == supplyTakeFiveClick {
		amount = 5
	}
	s.giveSupply(e.Player, supply.itemID, amount, supply.message)
}

// supplyRunes is the rune pouch's spell-rune bypass
// (Supplies supplyRunes): every combat spell is supplied,
// plus Lunar spells the cache marks as pouch-supplied
// (params 336 == 2 and 2259 == 1 on the spell obj). The
// combat-spell half keys on the registered spell id alone;
// upstream also matched the spellbook, which the Go
// registry does not expose per spell.
func (s *state) supplyRunes(e *plugins.SpellRuneBypassEvent) {
	if e == nil || e.Player == nil || !s.isPlaying(e.Player) ||
		!e.Player.Inventory().Contains(itemRunePouch) {
		return
	}
	if game.GetCombatSpell(e.SpellID) != nil {
		e.Bypass = plugins.BoolPtr(true)
		return
	}
	if e.Spellbook != game.SpellbookLunar {
		return
	}
	defs := s.sup().defs
	if defs == nil {
		return
	}
	// Existing spells use either their cache widget id or
	// their spell-item id.
	name, ok := defs.GetSpellName(e.SpellID, e.SpellID)
	if !ok || name == "" {
		return
	}
	ref, ok := defs.GetSpellByName(name)
	if !ok {
		return
	}
	item := defs.GetItem(ref.ItemID)
	if item == nil {
		return
	}
	book, okBook := cache.ParamInt(item.Params, supplySpellbookParam)
	pouch, okPouch := cache.ParamInt(item.Params, supplyPouchSpellParam)
	if okBook && okPouch && book == supplyLunarSpellbookIdx && pouch == 1 {
		e.Bypass = plugins.BoolPtr(true)
	}
}

// noCombatExperience blocks combat XP for players who asked
// Lanthus to disable it, and Magic XP while the rune pouch
// supplies the runes (Supplies noCombatExperience).
func (s *state) noCombatExperience(e *plugins.CanGainExperienceEvent) {
	if e == nil || e.Player == nil {
		return
	}
	if s.inActiveArena(e.Player) &&
		e.Player.GetAttribute(combatXPDisabledAttr) == true &&
		isCombatSkill(e.Skill) {
		e.Allow = plugins.BoolPtr(false)
	}
	if e.Skill == game.SkillMagic && s.isPlaying(e.Player) &&
		e.Player.Inventory().Contains(itemRunePouch) {
		e.Allow = plugins.BoolPtr(false)
	}
}

func isCombatSkill(skill int) bool {
	switch skill {
	case game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic, game.SkillHitpoints:
		return true
	}
	return false
}

// registerSupplyPotions registers the Castlewars brew with
// the Potions plugin at server startup (Supplies
// registerSupplyPotions). The ammunition aliases have no Go
// form (see supplies_data.go).
func (s *state) registerSupplyPotions() {
	empty := -1 // no vial left
	s.emitEvent("potions:register", &consumables.RegisterRequest{
		Name:        "Castlewars brew",
		Chains:      [][]int{append([]int{}, brewDoses...)},
		Area:        supplyPotionArea,
		EmptyItemID: &empty,
		Effect:      func(p *game.Player) { s.applyBrew(p) },
	})
}

// allowSupplyPotions answers potions:area for the brew:
// drinkable only while playing (Supplies
// allowSupplyPotions).
func (s *state) allowSupplyPotions(payload any) {
	request, ok := payload.(*consumables.PotionsAreaRequest)
	if !ok || request == nil || request.Area != supplyPotionArea {
		return
	}
	request.Inside = s.isPlaying(request.Player)
}

// applyBrew is the Castlewars brew effect (Supplies
// applyBrew): restore every skill bar Hitpoints, boost the
// combat skills, then a stamina effect.
func (s *state) applyBrew(p *game.Player) {
	if p == nil {
		return
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill != game.SkillHitpoints {
			restoreSkillToBase(p, skill, 8, 0.25)
		}
	}
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence} {
		boostSkill(p, skill, 5, 0.15)
	}
	boostSkill(p, game.SkillRanged, 4, 0.1)
	boostSkill(p, game.SkillMagic, 1, 0.1)
	// Upstream emits { player } only; the stamina defaults
	// are energy 20, two minutes, one ring charge.
	s.emitEvent("potions:apply-stamina", &consumables.ApplyStaminaRequest{
		Player: p, Energy: 20,
	})
}

// boostSkill / restoreSkillToBase mirror ConsumableEffects
// (the consumables package keeps its copies unexported).
func boostSkill(p *game.Player, skill, flat int, percent float64) {
	skills := p.Skills()
	max := skills.MaxLevel(skill)
	boost := int(math.Floor(float64(max)*percent)) + flat
	if cap := max + boost; skills.CurrentLevel(skill) < cap {
		skills.IncreaseCurrentLevel(skill, boost, cap)
	}
}

func restoreSkillToBase(p *game.Player, skill, flat int, percent float64) {
	skills := p.Skills()
	max := skills.MaxLevel(skill)
	if skills.CurrentLevel(skill) >= max {
		return
	}
	if amount := int(math.Floor(float64(flat) + float64(max)*percent)); amount > 0 {
		skills.IncreaseCurrentLevel(skill, amount, max)
	}
}

// --- Castle Wars ammunition ---------------------------------

// castleWarsAmmoPermission is the ranged:ammo-permission
// payload (Supplies restrictCastleWarsAmmo). No Go emitter
// exists yet; the ammo handler below enforces the same
// rule on the firing path.
type castleWarsAmmoPermission struct {
	Player  *game.Player
	ItemID  int
	Silent  bool
	Allowed bool
}

func (s *state) restrictCastleWarsAmmo(permission *castleWarsAmmoPermission) {
	if permission == nil || permission.Player == nil {
		return
	}
	if _, ok := ammunitionAliases[permission.ItemID]; !ok || s.inActiveArena(permission.Player) {
		return
	}
	permission.Allowed = false
	if !permission.Silent {
		permission.Player.SendMessage("You can only fire Castle Wars ammunition during a Castle Wars game.")
	}
	permission.Player.GetCombat().Reset()
}

func (s *state) restrictCastleWarsAmmoEvent(payload any) {
	if permission, ok := payload.(*castleWarsAmmoPermission); ok {
		s.restrictCastleWarsAmmo(permission)
	}
}

// The ranged ammo handler is process-global in the game
// package, so it binds the shared state once, however many
// times the plugin registers (tests included).
var castleWarsAmmoOnce sync.Once

func registerCastleWarsAmmoHandler() {
	castleWarsAmmoOnce.Do(func() {
		game.RegisterRangedAmmoHandler(
			func(p *game.Player, _ int, silent bool) *bool {
				if p == nil {
					return nil
				}
				permission := &castleWarsAmmoPermission{
					Player:  p,
					ItemID:  p.Equipment().ItemAt(game.AmmunitionSlot).ID(),
					Silent:  silent,
					Allowed: true,
				}
				shared.restrictCastleWarsAmmo(permission)
				if permission.Allowed {
					return nil
				}
				return plugins.BoolPtr(false)
			},
			// Projectile consumption stays with the ordinary
			// ammunition path: never claim the decrement.
			func(*game.Player, game.Location, int) bool { return false },
		)
	})
}

// routeToTap routes a tap click to the cardinal tile in
// front of it rather than diagonally (Supplies routeToTap).
// The blocked-tile read has no content seam; tileBlocked
// nil means every side counts as free.
func (s *state) routeToTap(e *plugins.ObjectRouteEvent) {
	if e == nil || e.Player == nil || e.Definition == nil ||
		e.Definition.Name() != "Tap" || !inGameBounds(e.Object.Location()) {
		return
	}
	loc := e.Object.Location()
	sides := [][2]int{{-1, 0}, {0, 1}, {1, 0}, {0, -1}}
	var best *game.Location
	bestDistance := 0
	for _, side := range sides {
		tile := game.Location{X: loc.X + side[0], Y: loc.Y + side[1], Z: loc.Z}
		if blocked := s.sup().tileBlocked; blocked != nil && blocked(tile, e.Player) {
			continue
		}
		distance := abs(tile.X-e.SourceLocation.X) + abs(tile.Y-e.SourceLocation.Y)
		if best == nil || distance < bestDistance {
			candidate := tile
			best = &candidate
			bestDistance = distance
		}
	}
	if best != nil {
		e.Destination = best
	}
}

// --- Bandages ------------------------------------------------

const (
	bandageHealFraction    = 0.1
	bandageBraceletMult    = 1.5
	bandageRunRestore      = 30.0
	bandageMaxRunEnergy    = 100.0
	bandageMaxHeal         = 18
	cloakSurrenderBelowPct = 15
)

// bandageHeal applies one bandage (Bandages bandage): 10% of
// max Hitpoints (50% more under a bracelet effect, capped
// at 18), 30% run energy, poison cured. The healer's
// bandage is consumed.
func (s *state) bandageHeal(healer, patient *game.Player) {
	maxHitpoints := patient.Skills().MaxLevel(game.SkillHitpoints)
	multiplier := 1.0
	if s.hasBraceletEffect(patient) {
		multiplier = bandageBraceletMult
	}
	healer.Inventory().Delete(itemBandages, 1)
	heal := int(math.Floor(float64(maxHitpoints) * bandageHealFraction * multiplier))
	if heal > bandageMaxHeal {
		heal = bandageMaxHeal
	}
	skills := patient.Skills()
	current := skills.CurrentLevel(game.SkillHitpoints)
	if healed := current + heal; healed > current {
		if healed > maxHitpoints && current < maxHitpoints {
			healed = maxHitpoints
		}
		if healed > current {
			skills.SetCurrentLevels(game.SkillHitpoints, healed)
		}
	}
	energy := patient.GetRunEnergy() + bandageRunRestore
	if energy > bandageMaxRunEnergy {
		energy = bandageMaxRunEnergy
	}
	patient.SetRunEnergy(energy)
	patient.SetPoisonDamage(0)
}

func (s *state) healSelfWithBandage(e *plugins.PluginItemActionEvent) bool {
	if e == nil || e.Player == nil || e.ItemID != itemBandages || !s.isPlaying(e.Player) {
		return false
	}
	s.bandageHeal(e.Player, e.Player)
	return true
}

func (s *state) healTeammateWithBandage(e *plugins.PluginItemOnPlayerEvent) {
	if e == nil || e.Player == nil || e.Target == nil || e.ItemID != itemBandages ||
		!s.isPlaying(e.Player) || !s.isPlaying(e.Target) {
		return
	}
	if s.teamOf(e.Player) != s.teamOf(e.Target) {
		e.Player.SendMessage("You don't want to be healing your enemies!")
	} else {
		s.bandageHeal(e.Player, e.Target)
	}
	e.Handled = true
}

// useBandageOn is the scripted (bot) bandage use: the same
// heal as using a bandage on a teammate, silent on refusal.
func (s *state) useBandageOn(healer, target *game.Player) bool {
	if healer == nil || target == nil || healer.Inventory().GetAmount(itemBandages) <= 0 {
		return false
	}
	if !s.isPlaying(healer) || !s.isPlaying(target) {
		return false
	}
	if s.teamOf(healer) != s.teamOf(target) {
		return false
	}
	s.bandageHeal(healer, target)
	return true
}

// --- Cloaks --------------------------------------------------

// restoreAtSpawn refills Hitpoints, Prayer and run energy
// after a surrender (Cloaks restoreAtSpawn).
func (s *state) restoreAtSpawn(p *game.Player) {
	if !s.isPlaying(p) {
		return
	}
	skills := p.Skills()
	skills.SetCurrentLevels(game.SkillHitpoints, skills.MaxLevel(game.SkillHitpoints))
	skills.SetCurrentLevels(game.SkillPrayer, skills.MaxLevel(game.SkillPrayer))
	p.SetRunEnergy(100)
	if part := s.participantOf(p); part != nil {
		part.idleTicks = spawnIdleTicks
	}
}

// surrenderCloak is the team cloak's Surrender option
// (Cloaks surrender): below 15% of base Hitpoints, drop any
// carried standard and return to the start room restored.
// The move is internal, so it bypasses the teleport ban by
// moving directly (upstream teleports with the ban waived).
func (s *state) surrenderCloak(e *plugins.PluginItemActionEvent) bool {
	if e == nil || e.Player == nil {
		return true
	}
	p := e.Player
	t := s.teamOf(p)
	if !s.isPlaying(p) || p.Area() != s.gameArea || t == teamNone {
		p.SendMessage("You can only surrender during a Castle Wars game.")
		return true
	}
	if e.InterfaceID != game.EquipmentInventoryInterfaceID ||
		e.Slot != game.CapeSlot || e.ItemID != teams[t].cloakID ||
		p.Equipment().ItemAt(game.CapeSlot).ID() != e.ItemID {
		return true
	}
	hitpoints := p.Skills().CurrentLevel(game.SkillHitpoints)
	if hitpoints <= 0 || p.IsDying() || p.Teleporting() {
		return true
	}
	maximum := p.Skills().MaxLevel(game.SkillHitpoints)
	if hitpoints*100 >= maximum*cloakSurrenderBelowPct {
		p.SendMessage("You can only surrender when your Hitpoints are below 15%.")
		return true
	}
	s.dropCarriedFlag(p)
	game.MovePlayerTo(p, teams[t].startRoom)
	s.restoreAtSpawn(p)
	return true
}
