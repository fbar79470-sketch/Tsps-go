package smallbatch

// Phase 189 (docs/phases/PHASE189_PLAN.md), twenty-four
// more entries. This file: MultiHitWeapons,
// AscensionCrossbows, TwistedBow, Keris, VoidEquipment,
// Burns, SlayersStaff, IbansStaff. batch189_items.go:
// BlightedSpellSacks, GoadingPotion, SurgePotion,
// LunarCures, Camulet, BottomlessMilkBucket,
// PendantOfAtes, MaxGear. batch189_world.go: Brutus,
// LakeMolchBoaty, LadyOfTheWaves, SilkMerchant,
// MagicMushtrees, Zahur, BankDepositBooth, Apothecary.
// Transcribed/reimplemented from tsps-main server/plugins;
// ids transcribed from upstream identifiers. No verbatim
// imports.
//
// Named gaps: Keris sun-partisan accuracy/heal ask
// toa:in-tombs (no Go answerer until Tombs of Amascut) and
// the kill heal reads the worn weapon (NpcDeathEvent has
// no lastDamagerWeaponId); BlightedSpellSacks' PvP-world
// tag term is unanswered (no world-tag seam);
// GoadingPotion goads from LocalNPCs with no
// projectile-ray check; LadyOfTheWaves' league
// destinationAllowed check is unanswered; Apothecary
// interface ids resolve through the cache (cache-less
// open refuses); BankDepositBooth examine sends the item
// name only. None live/phone-verified (server down).

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// worldNPCs189 is the world NPC list (Phase 189 gap fix),
// falling back to the player's local list when no source
// is installed.
func worldNPCs189(api *plugins.Api, p *game.Player) []*game.NPC {
	if api != nil {
		if npcs := api.WorldNPCs(); npcs != nil {
			return npcs
		}
	}
	if p == nil {
		return nil
	}
	return p.LocalNPCs()
}

// npcName189 is an NPC's definition name, cache fallback.
func npcName189(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if def, ok := npc.Definition().(interface{ Name() string }); ok && def.Name() != "" {
		return def.Name()
	}
	return npcName188(npc)
}

// npcHasAttr189 reports a monster attribute (kalphite,
// xerician) off the installed definition.
func npcHasAttr189(npc *game.NPC, attr string) bool {
	if npc == nil {
		return false
	}
	def, ok := npc.Definition().(interface{ Attributes() []string })
	if !ok {
		return false
	}
	for _, a := range def.Attributes() {
		if a == attr {
			return true
		}
	}
	return false
}

// npcStat189 is one combat stat off the installed
// definition (4 Magic level, 7 magic accuracy).
func npcStat189(npc *game.NPC, index int) int {
	if npc == nil {
		return 0
	}
	def, ok := npc.Definition().(interface{ Stats() []int })
	if !ok {
		return 0
	}
	stats := def.Stats()
	if index < 0 || index >= len(stats) {
		return 0
	}
	return stats[index]
}

// itemName189 resolves an item name through the player's
// definitions, then the cache.
func itemName189(p *game.Player, id int) string {
	if p != nil {
		if name := p.ItemName(id); name != "" {
			return name
		}
	}
	if cacheDefs != nil {
		if def := cacheDefs.GetItem(id); def != nil {
			return def.Name
		}
	}
	return ""
}

// comma189 formats with thousands separators (toLocaleString).
func comma189(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}

// --- MultiHitWeapons ------------------------------------------------------

// Twin weapons (sulphur blades, glacial temotli, tecpatls,
// Torag's hammers incl. degraded): two splats, independent
// accuracy, split maximum, ordinary (special/autocast pass
// through to their own methods).
var multiHitWeapons189 = map[int]bool{
	29084: true, 29889: true, 30957: true, 33243: true,
	4747: true, 4958: true, 4959: true, 4960: true, 4961: true,
}

type multiHitMethod189 struct{ game.CombatMethod }

func (m multiHitMethod189) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m, game.PendingHitConfig{
		HitAmount: 2, HitMaximumSplitCount: 2, Ordinary: true,
	})}
}

var multiHitOnce189 sync.Once

var MultiHitWeaponsPlugin = plugins.Plugin{
	Name:        "MultiHitWeapons",
	Description: "Twin-hit weapons such as sulphur blades, tecpatls and Torag's hammers: independent accuracy rolls and two hitsplats on the same tick.",
	Register: func(api *plugins.Api) {
		instance.remember("MultiHitWeapons", api)
		multiHitOnce189.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || !multiHitWeapons189[wornID(attacker, game.WeaponSlot)] {
					return nil
				}
				if attacker.GetCombat() != nil && attacker.GetCombat().IsSpecialActivated() {
					return nil
				}
				if game.IsActive(attacker) {
					return nil
				}
				return multiHitMethod189{game.MeleeMethod}
			})
		})
	},
}

// --- AscensionCrossbows ---------------------------------------------------

const (
	ascensionCrossbowsID   = 34681
	ascensionLastSideRight = "ascension-crossbows:last-side-right"
	ascensionFireRight     = 15115
	ascensionFireRightNPC  = 15116
)

type ascensionMethod189 struct{ game.CombatMethod }

func (m ascensionMethod189) Start(attacker, target *game.Mobile) {
	m.CombatMethod.Start(attacker, target)
	if attacker == nil {
		return
	}
	p := attacker.AsPlayer()
	if p == nil {
		return
	}
	right, _ := p.GetAttribute(ascensionLastSideRight).(bool)
	right = !right
	p.SetAttribute(ascensionLastSideRight, right)
	if right {
		anim := ascensionFireRight
		if target != nil && target.AsNPC() != nil {
			anim = ascensionFireRightNPC
		}
		p.PerformAnimation(anim, 0)
	}
}

var ascensionOnce189 sync.Once

var AscensionCrossbowsPlugin = plugins.Plugin{
	Name:        "AscensionCrossbows",
	Description: "Ascension crossbows: fires ascension bolts and alternates the left and right firing animations on every shot.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AscensionCrossbows", api)
		ascensionOnce189.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || wornID(attacker, game.WeaponSlot) != ascensionCrossbowsID {
					return nil
				}
				return ascensionMethod189{game.RangedMethod}
			})
		})
	},
}

// --- TwistedBow -----------------------------------------------------------

const twistedBowID = 20997

func twistedScale189(target *game.Mobile) int {
	if target == nil {
		return 0
	}
	cap := 250
	level, accuracy := 0, 0
	if p := target.AsPlayer(); p != nil {
		if p.Skills() != nil {
			level = p.Skills().CurrentLevel(game.SkillMagic)
		}
		if bonuses := game.ComputeBonuses(p, nil); bonuses != nil {
			accuracy = bonuses.AttackBonus(game.BonusAttackMagic)
		}
	} else if npc := target.AsNPC(); npc != nil {
		level = npcStat189(npc, 4)
		accuracy = npcStat189(npc, 7)
		if npcHasAttr189(npc, "xerician") {
			cap = 350
		}
	}
	scale := level
	if accuracy > scale {
		scale = accuracy
	}
	if scale < 0 {
		scale = 0
	}
	if scale > cap {
		scale = cap
	}
	return scale
}

func twistedDamagePercent189(scale int) int {
	x := float64(scale)
	if x < 0 {
		x = 0
	}
	d := 3*x/10 - 140
	value := 250 + (3*x-14)/100 - d*d/100
	return clampInt189(int(math.Floor(value)), 0, 250)
}

func twistedAccuracyPercent189(scale int) int {
	x := float64(scale)
	if x < 0 {
		x = 0
	}
	d := 3*x/10 - 100
	value := 140 + (3*x-10)/100 - d*d/100
	return clampInt189(int(math.Floor(value)), 0, 140)
}

func clampInt189(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func applyPercent189(base, percent int) int {
	if base < 0 {
		base = 0
	}
	if percent < 0 {
		percent = 0
	}
	return base * percent / 100
}

func twistedTarget189(attacker *game.Mobile) (*game.Player, *game.Mobile) {
	if attacker == nil {
		return nil, nil
	}
	p := attacker.AsPlayer()
	if p == nil || wornID(p, game.WeaponSlot) != twistedBowID {
		return nil, nil
	}
	var target *game.Mobile
	if attacker.GetCombat() != nil {
		target = attacker.GetCombat().Target()
	}
	return p, target
}

var twistedOnce189 sync.Once

var TwistedBowPlugin = plugins.Plugin{
	Name:        "TwistedBow",
	Description: "Gives the twisted bow its accuracy and damage scaling from the target's Magic level, with a higher cap inside Chambers of Xeric.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TwistedBow", api)
		twistedOnce189.Do(func() {
			game.RegisterRangedHitModifier(func(attacker *game.Mobile, maxHit int) int {
				if p, target := twistedTarget189(attacker); p != nil {
					return applyPercent189(maxHit, twistedDamagePercent189(twistedScale189(target)))
				}
				return maxHit
			})
			game.RegisterRangedAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				if p, target := twistedTarget189(attacker); p != nil {
					return applyPercent189(roll, twistedAccuracyPercent189(twistedScale189(target)))
				}
				return roll
			})
		})
	},
}

// --- Keris ----------------------------------------------------------------

var kerisWeapons189 = map[int]bool{
	10581: true, 10582: true, 10583: true, 10584: true,
	16723: true, 16724: true, 16725: true, 16726: true,
	25979: true, 25980: true, 25981: true, 25982: true,
	27287: true, 27288: true, 27291: true, 27292: true,
	30891: true, 30892: true, // Amascut partisans
}

var (
	kerisAmascut189   = map[int]bool{30891: true, 30892: true}
	kerisSun189       = map[int]bool{27291: true, 27292: true}
	kerisBreaching189 = map[int]bool{25981: true, 25982: true}
)

func kerisTarget189(attacker *game.Mobile) (*game.Player, *game.Mobile) {
	if attacker == nil {
		return nil, nil
	}
	p := attacker.AsPlayer()
	if p == nil {
		return nil, nil
	}
	var target *game.Mobile
	if attacker.GetCombat() != nil {
		target = attacker.GetCombat().Target()
	}
	return p, target
}

func kalphiteOrScabarite189(target *game.Mobile) bool {
	if target == nil {
		return false
	}
	npc := target.AsNPC()
	if npc == nil {
		return false
	}
	if npcHasAttr189(npc, "kalphite") {
		return true
	}
	name := strings.ToLower(npcName189(npc))
	return strings.Contains(name, "kalphite") || strings.Contains(name, "scabarite")
}

func inTombs189(p *game.Player) bool {
	query := map[string]any{"player": p, "inside": false}
	instance.emit("Keris", "toa:in-tombs", query)
	inside, _ := query["inside"].(bool)
	return inside
}

var kerisOnce189 sync.Once

var KerisPlugin = plugins.Plugin{
	Name:        "Keris",
	Description: "Gives the keris family extra damage against Kalphites and Scabarites, with a rare triple-damage hit, and Amascut's partisan its own boost, and the sun partisan's Tombs of Amascut accuracy and kill heal.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Keris", api)
		kerisOnce189.Do(func() {
			game.RegisterMeleeHitModifier(func(attacker *game.Mobile, maxHit int) int {
				p, target := kerisTarget189(attacker)
				if p == nil || !kerisWeapons189[wornID(p, game.WeaponSlot)] || !kalphiteOrScabarite189(target) {
					return maxHit
				}
				num, den := 4, 3
				if kerisAmascut189[wornID(p, game.WeaponSlot)] {
					num, den = 23, 20
				}
				crit := 1
				if int(randFloat188()*51) == 0 {
					crit = 3
				}
				return maxHit * num * crit / den
			})
			game.RegisterMeleeAccuracyModifier(func(attacker *game.Mobile, roll int) int {
				p, target := kerisTarget189(attacker)
				if p == nil {
					return roll
				}
				weapon := wornID(p, game.WeaponSlot)
				if kerisBreaching189[weapon] && kalphiteOrScabarite189(target) {
					roll = roll * 4 / 3
				}
				if kerisSun189[weapon] && target != nil {
					if npc := target.AsNPC(); npc != nil {
						max := npc.Definition().Hitpoints()
						if max > 0 && npc.CurrentHitpoints()*4 < max && inTombs189(p) {
							roll = roll * 5 / 4
						}
					}
				}
				return roll
			})
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.LastDamager == nil {
				return
			}
			p := event.LastDamager
			if !p.IsRegistered() || !kerisSun189[wornID(p, game.WeaponSlot)] || !inTombs189(p) {
				return
			}
			if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillPrayer) < 5 {
				return
			}
			hp := p.Skills().CurrentLevel(game.SkillHitpoints)
			healed := hp + 12
			if cap := p.Skills().MaxLevel(game.SkillHitpoints) + 12; healed > cap {
				healed = cap
			}
			if healed <= hp {
				return
			}
			p.Skills().SetCurrentLevels(game.SkillPrayer, p.Skills().CurrentLevel(game.SkillPrayer)-5)
			p.Skills().SetCurrentLevels(game.SkillHitpoints, healed)
		})
	},
}

// --- VoidEquipment --------------------------------------------------------

var (
	voidNormalTop189  = map[int]bool{8839: true, 24177: true, 26463: true, 27000: true}
	voidNormalRobe189 = map[int]bool{8840: true, 24179: true, 26465: true, 27001: true}
	voidEliteTop189   = map[int]bool{13072: true, 24178: true, 26469: true, 27003: true}
	voidEliteRobe189  = map[int]bool{13073: true, 24180: true, 26471: true, 27004: true}
	voidGloves189     = map[int]bool{8842: true, 24182: true, 26467: true, 27002: true}
	voidHelms189      = map[string]map[int]bool{
		"melee":  {11665: true, 24185: true, 26477: true, 27007: true},
		"ranged": {11664: true, 24184: true, 26475: true, 27006: true},
		"magic":  {11663: true, 24183: true, 26473: true, 27005: true},
	}
	voidSetTexts189 = map[string]map[string]int{
		"melee":  {"normal": 10, "elite": 10},
		"ranged": {"normal": 11, "elite": 12},
		"magic":  {"normal": 13, "elite": 14},
	}
)

// voidSet189 is upstream voidSetForStyle: "elite", "normal"
// or "".
func voidSet189(p *game.Player, style string) string {
	if p == nil || p.Equipment() == nil {
		return ""
	}
	if !voidHelms189[style][wornID(p, game.HeadSlot)] || !voidGloves189[wornID(p, game.HandsSlot)] {
		return ""
	}
	top, robe := wornID(p, game.BodySlot), wornID(p, game.LegSlot)
	eliteTop, eliteRobe := voidEliteTop189[top], voidEliteRobe189[robe]
	if !(eliteTop || voidNormalTop189[top]) || !(eliteRobe || voidNormalRobe189[robe]) {
		return ""
	}
	if eliteTop && eliteRobe {
		return "elite"
	}
	return "normal"
}

func voidStyle189(combatType game.CombatType) string {
	switch combatType {
	case game.CombatTypeMagic:
		return "magic"
	case game.CombatTypeRanged:
		return "ranged"
	default:
		return "melee"
	}
}

func voidEffectLine189(style, set string) string {
	if style == "magic" {
		if set == "elite" {
			return "Elite void (magic): +45% accuracy, +5% magic damage"
		}
		return "Void (magic): +45% magic accuracy"
	}
	label := "Void"
	if set == "elite" {
		label = "Elite void"
	}
	if style == "ranged" && set == "elite" {
		return label + " (ranged): +10% accuracy, +12.5% damage"
	}
	return fmt.Sprintf("%s (%s): +10%% %s accuracy and damage", label, style, style)
}

var voidLoadouts189 sync.Map // *game.Player -> string

func voidSignature189(p *game.Player) string {
	return fmt.Sprintf("%d,%d,%d,%d",
		wornID(p, game.HeadSlot), wornID(p, game.BodySlot),
		wornID(p, game.LegSlot), wornID(p, game.HandsSlot))
}

var voidOnce189 sync.Once

var VoidEquipmentPlugin = plugins.Plugin{
	Name:        "VoidEquipment",
	Description: "Applies the Void Knight set bonuses for melee, ranged and magic, normal or elite, and redraws the combat tab when the set changes.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("VoidEquipment", api)
		voidOnce189.Do(func() {
			game.RegisterCombatEffectiveLevelModifier(func(mobile *game.Mobile, level int, combatType game.CombatType, purpose string) int {
				if mobile == nil {
					return level
				}
				p := mobile.AsPlayer()
				set := voidSet189(p, voidStyle189(combatType))
				if set == "" {
					return level
				}
				if combatType == game.CombatTypeMagic {
					if purpose == "accuracy" {
						return level * 145 / 100
					}
					return level
				}
				if combatType == game.CombatTypeRanged && purpose == "damage" && set == "elite" {
					return level * 1125 / 1000
				}
				return level * 110 / 100
			})
			game.RegisterMagicDamageBonusModifier(func(mobile *game.Mobile, permille int) int {
				if mobile != nil && voidSet189(mobile.AsPlayer(), "magic") == "elite" {
					return permille + 50
				}
				return permille
			})
		})
		api.OnCustomEvent("equipment:effects", func(payload any) {
			req, ok := payload.(*game.EquipmentEffectsRequest)
			if !ok || req == nil || req.Player == nil {
				return
			}
			for _, style := range []string{"melee", "ranged", "magic"} {
				if set := voidSet189(req.Player, style); set != "" {
					req.Lines = append(req.Lines, voidEffectLine189(style, set))
					req.SetTexts = append(req.SetTexts, voidSetTexts189[style][set])
					return
				}
			}
		})
		api.OnCustomEvent("equipment:changed", func(payload any) {
			p := playerOf(payload)
			if p == nil {
				return
			}
			signature := voidSignature189(p)
			previous, _ := voidLoadouts189.Load(p)
			voidLoadouts189.Store(p, signature)
			if previous == signature {
				return
			}
			game.AssignWeaponInterface(p)
			p.Flags = p.Flags.Set(game.FlagAppearance)
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				voidLoadouts189.Store(event.Player, voidSignature189(event.Player))
			}
		})
	},
}

// --- Burns ----------------------------------------------------------------

const (
	burnInterval189 = 4
	burnMaxStacks   = 5
	burnSplat       = 74
	redHydraID      = 8620
)

var burnStrongImmune189 = map[string]bool{
	"tzkal-zuk": true, "slug prince": true, "gemstone crab": true,
	"mad angel": true, "eclipse moon": true, "blue moon": true, "blood moon": true,
}

// BurnEvent is the combat:burn payload (typed form; the
// map form stays for askers that ask by map). Applied
// reports whether a stack landed. Remaining/Stacks answer
// combat:burn-remaining and combat:consume-burn.
type BurnEvent struct {
	Attacker  *game.Mobile
	Target    *game.Mobile
	Severity  string
	Damage    int
	Applied   bool
	Stacks    int
	Remaining int

	writeBack map[string]any
}

// flush writes the answers back into a map payload.
func (e *BurnEvent) flush() {
	if e.writeBack == nil {
		return
	}
	e.writeBack["applied"] = e.Applied
	e.writeBack["stacks"] = e.Stacks
	e.writeBack["remaining"] = e.Remaining
}

type burnStack189 struct {
	attacker  *game.Mobile
	expiresAt int64
}

type burnState189 struct {
	stacks          []burnStack189
	nextDamageCycle int64
	task            *game.Task
}

var activeBurns189 sync.Map // *game.Mobile -> *burnState189

type burnMethod189 struct{ game.CombatMethod }

func (burnMethod189) Type() game.CombatType                     { return game.CombatTypeRanged }
func (burnMethod189) Hits(_, _ *game.Mobile) []*game.PendingHit { return nil }

func burnCycle189() int64 {
	if api := instance.apis["Burns"]; api != nil && api.Core() != nil {
		return api.Core().Cycle()
	}
	return 0
}

func burnImmune189(target *game.Mobile, severity string) bool {
	npc := target.AsNPC()
	if npc == nil || severity == "incendiary" {
		return false
	}
	name := strings.ToLower(npcName189(npc))
	if burnStrongImmune189[name] {
		return true
	}
	if severity == "normal" && (name == "cerberus" || npc.ID == redHydraID) {
		return true
	}
	query := map[string]any{"target": npc, "severity": severity, "immune": false}
	instance.emit("Burns", "combat:burn-immune", query)
	immune, _ := query["immune"].(bool)
	return immune
}

func burnDead189(target *game.Mobile) bool {
	if target == nil {
		return true
	}
	if npc := target.AsNPC(); npc != nil {
		return npc.CurrentHitpoints() <= 0 || npc.Dying
	}
	if p := target.AsPlayer(); p != nil && p.Skills() != nil {
		return p.Skills().CurrentLevel(game.SkillHitpoints) <= 0
	}
	return false
}

func clearBurn189(target *game.Mobile) {
	if target == nil {
		return
	}
	if state, ok := activeBurns189.LoadAndDelete(target); ok {
		if s := state.(*burnState189); s.task != nil {
			s.task.Stop()
		}
	}
}

func burnEvent189(payload any) *BurnEvent {
	switch event := payload.(type) {
	case *BurnEvent:
		return event
	case map[string]any:
		ev := &BurnEvent{Severity: "normal", Damage: 10}
		ev.Attacker, _ = event["attacker"].(*game.Mobile)
		if p, ok := event["attacker"].(*game.Player); ok && p != nil {
			ev.Attacker = &p.Mobile
		}
		ev.Target, _ = event["target"].(*game.Mobile)
		if npc, ok := event["target"].(*game.NPC); ok && npc != nil {
			ev.Target = &npc.Mobile
		}
		if p, ok := event["target"].(*game.Player); ok && p != nil {
			ev.Target = &p.Mobile
		}
		if s, ok := event["severity"].(string); ok && s != "" {
			ev.Severity = s
		}
		if d, ok := event["damage"].(int); ok {
			ev.Damage = d
		}
		// Write answers back on return via the caller's map:
		// stash the map on the event through Applied sync in
		// the handlers below.
		ev.writeBack = event
		return ev
	}
	return nil
}

func applyBurn189(payload any) {
	event := burnEvent189(payload)
	if event == nil {
		return
	}
	defer event.flush()
	if event.Severity == "" {
		event.Severity = "normal"
	}
	if event.Damage == 0 {
		event.Damage = 10
	}
	target, attacker := event.Target, event.Attacker
	if target == nil || attacker == nil || !target.IsRegistered() || burnDead189(target) ||
		burnImmune189(target, event.Severity) {
		return
	}
	now := burnCycle189()
	var state *burnState189
	if existing, ok := activeBurns189.Load(target); ok {
		state = existing.(*burnState189)
		kept := state.stacks[:0]
		for _, stack := range state.stacks {
			if stack.expiresAt >= now {
				kept = append(kept, stack)
			}
		}
		state.stacks = kept
		if len(state.stacks) == 0 {
			clearBurn189(target)
			state = nil
		}
	}
	if state == nil {
		state = &burnState189{nextDamageCycle: now + burnInterval189}
		activeBurns189.Store(target, state)
		state.task = game.NewTask(burnInterval189, func(int64) bool {
			return burnPulse189(target, state)
		})
		if api := instance.apis["Burns"]; api != nil && api.GetTaskManager() != nil {
			api.GetTaskManager().Schedule(state.task)
		}
	}
	if len(state.stacks) >= burnMaxStacks {
		return
	}
	damage := event.Damage
	if damage < 1 {
		damage = 1
	}
	state.stacks = append(state.stacks, burnStack189{
		attacker: attacker, expiresAt: now + int64(damage)*burnInterval189,
	})
	event.Applied = true
}

func burnPulse189(target *game.Mobile, state *burnState189) bool {
	current, ok := activeBurns189.Load(target)
	if !ok || current.(*burnState189) != state {
		return true // stop
	}
	if !target.IsRegistered() || burnDead189(target) {
		clearBurn189(target)
		return true
	}
	cycle := burnCycle189()
	kept := state.stacks[:0]
	for _, stack := range state.stacks {
		if stack.expiresAt >= cycle {
			kept = append(kept, stack)
		}
	}
	state.stacks = kept
	if len(state.stacks) > 0 {
		noXP := false
		noRoll := false
		damage := len(state.stacks)
		hit := game.NewPendingHitConfig(state.stacks[0].attacker, target,
			burnMethod189{game.RangedMethod}, game.PendingHitConfig{
				Damage: &damage, Delay: 0, RollAccuracy: &noRoll,
				Experience: &noXP, StatusDamage: true,
			})
		hits := hit.Hits()
		if target.AsNPC() != nil && game.Hooks.ManipulateHit != nil {
			if resolved := game.Hooks.ManipulateHit(target, hit); resolved != nil {
				hits = resolved.Hits()
			}
		}
		for _, dmg := range hits {
			if dmg == nil || dmg.Damage() <= 0 {
				continue
			}
			dmg.SetSplatTypes(burnSplat, burnSplat)
			credited := 0
			for _, stack := range state.stacks {
				if credited >= dmg.Damage() {
					break
				}
				credited++
				if target.GetCombat() != nil {
					target.GetCombat().AddDamage(stack.attacker, 1)
				}
			}
			if target.GetCombat() != nil && target.GetCombat().HitQueue() != nil {
				target.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{dmg})
			}
		}
	}
	state.nextDamageCycle = cycle + burnInterval189
	kept = state.stacks[:0]
	for _, stack := range state.stacks {
		if stack.expiresAt > cycle {
			kept = append(kept, stack)
		}
	}
	state.stacks = kept
	if len(state.stacks) == 0 {
		clearBurn189(target)
		return true
	}
	return false
}

func remainingBurn189(payload any) {
	event := burnEvent189(payload)
	if event == nil {
		return
	}
	defer event.flush()
	now := burnCycle189()
	if existing, ok := activeBurns189.Load(event.Target); ok {
		state := existing.(*burnState189)
		for _, stack := range state.stacks {
			if stack.expiresAt >= now {
				event.Stacks++
			}
			left := int((stack.expiresAt-state.nextDamageCycle)/burnInterval189) + 1
			if left > 0 {
				event.Remaining += left
			}
		}
	}
}

var BurnsPlugin = plugins.Plugin{
	Name:        "Burns",
	Description: "Player-inflicted burns on monsters: a 4-tick damage hitsplat that stacks up to five times, with boss immunities.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Burns", api)
		api.OnCustomEvent("combat:burn", applyBurn189)
		api.OnCustomEvent("combat:burn-remaining", remainingBurn189)
		api.OnCustomEvent("combat:consume-burn", func(payload any) {
			remainingBurn189(payload)
			if event := burnEvent189(payload); event != nil {
				clearBurn189(event.Target)
			}
		})
		api.OnCustomEvent("combat:clear-burn", func(payload any) {
			if event := burnEvent189(payload); event != nil {
				clearBurn189(event.Target)
			}
		})
		api.OnCustomEvent("rejuvenation-pool:restored", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			tier, _ := request["tier"].(int)
			if p, _ := request["player"].(*game.Player); p != nil && tier >= 4 {
				clearBurn189(&p.Mobile)
			}
		})
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event != nil && event.Victim != nil {
				clearBurn189(&event.Victim.Mobile)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				clearBurn189(&event.Player.Mobile)
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NPC != nil {
				clearBurn189(&event.NPC.Mobile)
			}
		})
	},
}

// --- SlayersStaff ---------------------------------------------------------

const (
	slayersStaffID         = 4170
	slayersStaffEnchanted  = 21255
	slayersStaffChargesKey = "slayers-staff:charges"
	slayersStaffCapacity   = 2500
	magicDartSpellID       = 12037
)

var dartStaffNames189 = []string{
	"slayer's staff", "staff of the dead", "toxic staff of the dead",
	"staff of light", "staff of balance",
}

func castsDart189(p *game.Player) bool {
	name := strings.ToLower(itemName189(p, wornID(p, game.WeaponSlot)))
	for _, staff := range dartStaffNames189 {
		if name == staff || strings.HasPrefix(name, staff+" (") {
			return true
		}
	}
	return false
}

func staffCharges189(item game.Item, key string, capacity int) int {
	if saved, ok := metaInt188(item, key); ok {
		return clampInt189(saved, 0, capacity)
	}
	return capacity
}

func setStaffCharges189(item *game.Item, key string, capacity, charges int) {
	if charges >= capacity {
		item.SetMetaValue(key, nil)
		return
	}
	setMetaInt188(item, key, charges)
}

func onSlayerTask189(p *game.Player, target *game.Mobile) bool {
	if p == nil || target == nil || target.AsNPC() == nil {
		return false
	}
	request := &slayer.SlayerTaskEvent{Player: p, NPC: target.AsNPC()}
	instance.emit("SlayersStaff", "slayer:on-task", request)
	return request.OnTask
}

var SlayersStaffPlugin = plugins.Plugin{
	Name:        "SlayersStaff",
	Description: "Adds Magic Dart for 55 Slayer with staves such as the Slayer's staff, plus the Slayer's staff (e)'s charges and Slayer's enchantment.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SlayersStaff", api)
		api.OnSpellDisabled(func(event *plugins.SpellDisabledEvent) {
			if event == nil || event.Player == nil || event.Disabled != nil || event.SpellID != magicDartSpellID {
				return
			}
			p := event.Player
			disabled := true
			if !castsDart189(p) {
				p.SendMessage("You do not have the required equipment to cast this spell.")
				event.Disabled = &disabled
			} else if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillSlayer) < 55 {
				p.SendMessage("You need a Slayer level of 55 to cast this spell.")
				event.Disabled = &disabled
			}
		})
		api.OnCustomEvent("combat:magic-base-max-hit", func(payload any) {
			request, ok := payload.(*game.MagicBaseMaxHitPayload)
			if !ok || request == nil || request.Spell == nil || request.Spell.SpellID() != magicDartSpellID {
				return
			}
			p := request.Attacker.AsPlayer()
			if p == nil || p.Skills() == nil {
				return
			}
			magic := p.Skills().CurrentLevel(game.SkillMagic)
			if wornID(p, game.WeaponSlot) == slayersStaffEnchanted && onSlayerTask189(p, request.Target) {
				request.MaxHit = 13 + magic/6
			} else {
				request.MaxHit = 10 + magic/10
			}
		})
		api.OnCustomEvent("magic:hit-effects-applied", func(payload any) {
			event, ok := payload.(*game.MagicHitEffectsPayload)
			if !ok || event == nil || event.Spell == nil || event.Spell.SpellID() != magicDartSpellID {
				return
			}
			p := event.Attacker.AsPlayer()
			if p == nil || wornID(p, game.WeaponSlot) != slayersStaffEnchanted || !onSlayerTask189(p, event.Target) {
				return
			}
			staff := p.Equipment().ItemAt(game.WeaponSlot)
			left := staffCharges189(staff, slayersStaffChargesKey, slayersStaffCapacity) - 1
			if left > 0 {
				setStaffCharges189(&staff, slayersStaffChargesKey, slayersStaffCapacity, left)
				p.Equipment().SetItem(game.WeaponSlot, staff)
			} else {
				p.Equipment().SetItem(game.WeaponSlot, game.NewItem(slayersStaffID, 1))
			}
			p.Equipment().RefreshItems()
		})
		noted := false
		api.OnItemOnItemNamed("Slayer's enchantment", "Slayer's staff",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				staffSlot, enchantmentSlot := event.UsedWithItemSlot, event.UsedItemSlot
				if event.UsedItemID == slayersStaffID {
					staffSlot, enchantmentSlot = event.UsedItemSlot, event.UsedWithItemSlot
				}
				inv := p.Inventory()
				if inv == nil || inv.ItemAt(staffSlot).ID() != slayersStaffID {
					return false
				}
				inv.DeleteAtSlot(enchantmentSlot, 1, true)
				inv.SetItem(staffSlot, game.NewItem(slayersStaffEnchanted, 1))
				inv.RefreshItems()
				return true
			}, &plugins.ItemUseFilter{Noted: &noted})
	},
}

// --- IbansStaff -----------------------------------------------------------

const (
	ibansStaffChargesKey = "ibans-staff:charges"
	ibanBlastSpellID     = 1539
	coinsID189           = 995
)

var ibansStaffIDs189 = map[int]int{ // id -> capacity
	1409: 120, 33330: 120, 12658: 2500, 33332: 2500,
}

func ibansUpgraded189(id int) bool { return ibansStaffIDs189[id] == 2500 }

// ibansStaffSlot189 finds the staff the Dark Mage would
// recharge: one not full, ordinary first; else the first.
func ibansStaffSlot189(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	var slots []int
	for slot, item := range p.Inventory().Items() {
		if _, ok := ibansStaffIDs189[item.ID()]; ok {
			slots = append(slots, slot)
		}
	}
	// Ordinary before upgraded, stable within each class.
	for pass := 0; pass < 2; pass++ {
		for _, slot := range slots {
			item := p.Inventory().ItemAt(slot)
			if ibansUpgraded189(item.ID()) != (pass == 1) {
				continue
			}
			if staffCharges189(item, ibansStaffChargesKey, ibansStaffIDs189[item.ID()]) < ibansStaffIDs189[item.ID()] {
				return slot
			}
		}
	}
	if len(slots) > 0 {
		return slots[0]
	}
	return -1
}

func ibansRechargeCost189(id int) int {
	if ibansUpgraded189(id) {
		return 250000
	}
	return 100000
}

var IbansStaffPlugin = plugins.Plugin{
	Name:        "IbansStaff",
	Description: "Charges Iban's staff (120, or 2,500 for the upgraded staff), spends charges on Iban Blast, and lets the Dark Mage recharge it for coins.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("IbansStaff", api)
		api.OnSpellDisabled(func(event *plugins.SpellDisabledEvent) {
			if event == nil || event.Player == nil || event.Disabled != nil || event.SpellID != ibanBlastSpellID {
				return
			}
			p := event.Player
			weapon := p.Equipment().ItemAt(game.WeaponSlot)
			if capacity, ok := ibansStaffIDs189[weapon.ID()]; ok &&
				staffCharges189(weapon, ibansStaffChargesKey, capacity) <= 0 {
				p.SendMessage("Your staff has no charges left.")
				disabled := true
				event.Disabled = &disabled
			}
		})
		api.OnCustomEvent("magic:cast-committed", func(payload any) {
			event, ok := payload.(*game.MagicCastCommittedPayload)
			if !ok || event == nil || event.Player == nil || event.Spell == nil {
				return
			}
			spell, ok := event.Spell.(game.CombatSpell)
			if !ok || spell.SpellID() != ibanBlastSpellID {
				return
			}
			p := event.Player
			weapon := p.Equipment().ItemAt(game.WeaponSlot)
			capacity, ok := ibansStaffIDs189[weapon.ID()]
			if !ok {
				return
			}
			cost := 1
			if p.GetCombat() != nil {
				if target := p.GetCombat().Target(); target != nil && target.AsPlayer() != nil {
					cost = 2
				}
			}
			left := staffCharges189(weapon, ibansStaffChargesKey, capacity) - cost
			if left < 0 {
				left = 0
			}
			setStaffCharges189(&weapon, ibansStaffChargesKey, capacity, left)
			p.Equipment().SetItem(game.WeaponSlot, weapon)
			p.Equipment().RefreshItems()
		})
		check := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			item := game.Item{}
			if (event.InterfaceID == game.EquipmentInventoryInterfaceID ||
				event.InterfaceID == game.EquipmentScreenInterfaceID) && p.Equipment() != nil {
				item = p.Equipment().ItemAt(event.Slot)
			} else if p.Inventory() != nil {
				item = p.Inventory().ItemAt(event.Slot)
			}
			if item.ID() != event.ItemID {
				item = game.NewItem(event.ItemID, 1)
			}
			if capacity, ok := ibansStaffIDs189[item.ID()]; ok {
				charges := staffCharges189(item, ibansStaffChargesKey, capacity)
				plural := "s"
				if charges == 1 {
					plural = ""
				}
				event.Player.SendMessage(fmt.Sprintf("Your staff has %s charge%s left.", comma189(charges), plural))
			}
			return true
		}
		for _, name := range []string{"Iban's staff", "Iban's staff (u)", "Iban's staff (o)", "Iban's staff (u) (o)"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{"Check": check}, nil)
		}
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil || (event.NpcID != 7752 && event.NpcID != 7753) {
				return nil
			}
			slot := ibansStaffSlot189(event.Player)
			if slot < 0 {
				return nil
			}
			item := event.Player.Inventory().ItemAt(slot)
			capacity := ibansStaffIDs189[item.ID()]
			var answer bool
			switch event.StepID {
			case "tD91in":
				answer = staffCharges189(item, ibansStaffChargesKey, capacity) >= capacity
			case "hReddn":
				answer = event.Player.Inventory().GetAmount(coinsID189) < ibansRechargeCost189(item.ID())
			default:
				return nil
			}
			return &answer
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil || event.Handled ||
				(event.NPCID != 7752 && event.NPCID != 7753) || event.StepID != "LfIGD_" {
				return
			}
			event.Handled = true
			p := event.Player
			slot := ibansStaffSlot189(p)
			if slot < 0 {
				return
			}
			item := p.Inventory().ItemAt(slot)
			capacity := ibansStaffIDs189[item.ID()]
			cost := ibansRechargeCost189(item.ID())
			if staffCharges189(item, ibansStaffChargesKey, capacity) >= capacity ||
				p.Inventory().GetAmount(coinsID189) < cost {
				return
			}
			p.Inventory().DeleteNumber(coinsID189, cost)
			setStaffCharges189(&item, ibansStaffChargesKey, capacity, capacity)
			p.Inventory().SetItem(slot, item)
			p.Inventory().RefreshItems()
		})
		api.OnCustomEvent("item:fill-charges", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			item, _ := request["item"].(*game.Item)
			if item == nil {
				return
			}
			if capacity, ok := ibansStaffIDs189[item.ID()]; ok {
				setStaffCharges189(item, ibansStaffChargesKey, capacity, capacity)
				request["handled"] = true
			}
		})
	},
}
