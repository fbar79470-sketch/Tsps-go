package smallbatch

import (
	"strings"

	"osrs-go-server/internal/content/duelarena"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- RockCake -----------------------------------------------------

const (
	rockCakeHotID  = 7509 // DWARVEN_ROCK_CAKE (hot, Rohak's)
	rockCakeCoolID = 7510 // DWARVEN_ROCK_CAKE_2 (cooled)
	rockCakeAnim   = 829  // human_eat
	rockCakeSound  = 1018
)

var (
	coolEatMessages    = []string{"Ow! You nearly broke a tooth!", "The rock cake resists all attempts to eat it."}
	coolGuzzleMessages = []string{"You bite hard into the rock cake to guzzle it down.", "OW! A terrible shock jars through your skull."}
	hotEatMessages     = []string{"Ow! Ow! That's hot!", "You burn your mouth on the hot rock cake."}
	hotGuzzleMessages  = []string{"You bite hard into the hot rock cake to guzzle it down.", "OW! A terrible shock jars through your skull, and you burn your mouth too."}
)

var RockCakePlugin = plugins.Plugin{
	Name:        "RockCake",
	Description: "Adds the Dwarven rock cake, which is never used up: Eat costs 1 Hitpoint and Guzzle costs 10% of current Hitpoints plus 1.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RockCake", api)
		api.OnItemActionNamed("Dwarven rock cake", map[string]plugins.ItemActionHandler{
			"Eat":    eatRockCake,
			"Guzzle": guzzleRockCake,
		}, nil)
	},
}

func rockCakeSpam(p *game.Player, messages []string) {
	for _, text := range messages {
		p.SendTypedMessage(105, text, "") // ChatType.SPAM
	}
}

// hurtRockCake plays the eating animation and queues the
// self-hit; it can only bring a player down to 1 Hitpoint
// because callers cap the damage (upstream hurt).
func hurtRockCake(p *game.Player, damage int) {
	p.PerformAnimation(rockCakeAnim, 0)
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(damage, game.HitMaskRed),
		})
	}
}

// rockCakeHitpoints is upstream
// getHitpointsAfterPendingDamage: queued damage counts, so
// clicking every tick still cannot take the last Hitpoint.
func rockCakeHitpoints(p *game.Player) int {
	if p == nil {
		return 0
	}
	return p.HitpointsAfterPendingDamage()
}

// eatRockCake is upstream eatRockCake: 1 Hitpoint above 2;
// at 2 or less only the sound (cooled) and messages.
func eatRockCake(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, hot := event.Player, event.ItemID == rockCakeHotID
	if !hot {
		game.SendSoundEffect(p, rockCakeSound, 1, 0, 1)
	}
	if rockCakeHitpoints(p) > 2 {
		hurtRockCake(p, 1)
	}
	if hot {
		rockCakeSpam(p, hotEatMessages)
	} else {
		rockCakeSpam(p, coolEatMessages)
	}
	return true
}

// guzzleRockCake is upstream guzzleRockCake: 10% of current
// Hitpoints plus 1, never the last one.
func guzzleRockCake(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, hot := event.Player, event.ItemID == rockCakeHotID
	hp := rockCakeHitpoints(p)
	game.SendSoundEffect(p, rockCakeSound, 1, 0, 1)
	damage := hp*10/100 + 1
	if max := hp - 1; damage > max {
		damage = max
	}
	if damage < 0 {
		damage = 0
	}
	hurtRockCake(p, damage)
	if hot {
		rockCakeSpam(p, hotGuzzleMessages)
	} else {
		rockCakeSpam(p, coolGuzzleMessages)
	}
	return true
}

// --- AvasAccumulator ----------------------------------------------

var (
	avaAttractors   = map[int]bool{10498: true, 17108: true}
	avaAccumulators = map[int]bool{10499: true, 17109: true, 23609: true, 23610: true, 13337: true, 14291: true}
	avaAssemblers   = map[int]bool{
		22109: true, 22110: true, 24222: true, // Ava's assembler (+l)
		27374: true, 27375: true, 27376: true, // Masori assembler (+l)
		21898: true, 21899: true, // Assembler max cape
		27363: true, 27364: true, 27365: true, // Masori assembler max cape (+l)
	}
)

// interferingTorsoGamevals is upstream
// data/avas-metallic-interference.json's gameval list,
// transcribed: torso armour that stops recovery (Wiki
// Metallic interference table, "Interferes" rows).
var interferingTorsoGamevals = []string{
	"adamant_chainbody", "adamant_platebody", "adamant_platebody_gold",
	"adamant_platebody_trim",
	"barrows_ahrim_body", "barrows_ahrim_body_100", "barrows_ahrim_body_75",
	"barrows_ahrim_body_50", "barrows_ahrim_body_25",
	"black_chainbody", "black_platebody", "black_platebody_gold",
	"black_platebody_trim",
	"castlewars_armour_body_3", "castlewars_armour_body_3_trouver",
	"castlewars_armour_body", "castlewars_armour_body_2",
	"barrows_dharok_body", "barrows_dharok_body_100", "barrows_dharok_body_75",
	"barrows_dharok_body_50", "barrows_dharok_body_25",
	"dragon_chainbody", "dragon_platebody", "elite_black_platebody",
	"rune_platebody_goldplate",
	"barrows_guthan_body", "barrows_guthan_body_100", "barrows_guthan_body_75",
	"barrows_guthan_body_50", "barrows_guthan_body_25",
	"rune_platebody_guthix", "iron_chainbody", "iron_platebody",
	"justiciar_chestguard", "mithril_chainbody", "mithril_platebody",
	"rune_chainbody", "rune_platebody", "rune_platebody_gold",
	"rune_platebody_trim", "rune_platebody_saradomin",
	"bh_statius_platebody", "steel_platebody",
	"barrows_torag_body", "barrows_torag_body_100", "barrows_torag_body_75",
	"barrows_torag_body_50", "barrows_torag_body_25",
	"barrows_verac_body", "barrows_verac_body_100", "barrows_verac_body_75",
	"barrows_verac_body_50", "barrows_verac_body_25",
	"rune_platebody_zamorak",
}

var interferingTorsoIDs map[int]bool

func interferingTorso(p *game.Player) bool {
	id := wornID(p, game.BodySlot)
	if id <= 0 {
		return false
	}
	if cacheDefs != nil {
		if interferingTorsoIDs == nil {
			interferingTorsoIDs = map[int]bool{}
			for _, name := range interferingTorsoGamevals {
				if objID, ok, err := cacheDefs.GetObjId(name); err == nil && ok {
					interferingTorsoIDs[objID] = true
				}
			}
		}
		return interferingTorsoIDs[id]
	}
	// No cache: fall back to the item name shape of the same
	// table (metal chain/plate bodies and the named pieces).
	name := strings.ToLower(p.ItemName(id))
	for _, word := range []string{
		"chainbody", "platebody", "justiciar chestguard",
		"ahrim's robetop", "guthan's platebody", "verac's brassard",
		"decorative platebody", "statius's platebody",
	} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return false
}

var AvasAccumulatorPlugin = plugins.Plugin{
	Name:        "AvasAccumulator",
	Description: "Ava's attractor, accumulator and assembler: recover 60% to 80% of fired ammunition, blocked by metal body armour.",
	Register: func(api *plugins.Api) {
		instance.remember("AvasAccumulator", api)
		// The engine seam (CombatFactory.decrementAmmo): this
		// plugin is its first assigner.
		game.Hooks.AmmoRecoveryPercent = avaRecovery
		// Gap fix (Phase 223): spare thrown ammo and
		// ranged weapon charges at the recovery rate.
		registerAvaSaving223(api)
	},
}

// avaRecovery is upstream recoveryFor: the worn device's
// share (60/72/80), else the Ranging/max cape answer on
// skillcape:ammo-recovery, zeroed by a metal torso. -1
// upstream-null becomes 0 (the Go hook's unset value).
func avaRecovery(p *game.Player) int {
	if p == nil {
		return 0
	}
	cape := wornID(p, game.CapeSlot)
	recovery := 0
	switch {
	case avaAttractors[cape]:
		recovery = 60
	case avaAccumulators[cape]:
		recovery = 72
	case avaAssemblers[cape]:
		recovery = 80
	default:
		request := map[string]any{"player": p, "recovery": nil}
		instance.emit("AvasAccumulator", "skillcape:ammo-recovery", request)
		if value, ok := request["recovery"].(int); ok {
			recovery = value
		}
	}
	if recovery == 0 {
		return 0
	}
	if interferingTorso(p) {
		return 0
	}
	return recovery
}

// --- PhoenixNecklace ----------------------------------------------

var phoenixNecklaceIDs = map[int]bool{11090: true, 11091: true, 16261: true}

var PhoenixNecklacePlugin = plugins.Plugin{
	Name:        "PhoenixNecklace",
	Description: "Makes a worn Phoenix necklace heal 30% of Hitpoints and break when a hit leaves the wearer at 20% or less, except where food is banned.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PhoenixNecklace", api)
		api.OnCustomEvent("combat:damage-applied", phoenixDamage)
		api.OnCustomEvent("phoenix-necklace:will-trigger", phoenixWillTrigger)
	},
}

// phoenixLow is upstream isLowEnough: alive at 20% of
// maximum Hitpoints or below (19 of 99 activates, 20 does not).
func phoenixLow(hitpoints, maxHitpoints int) bool {
	return hitpoints > 0 && hitpoints*100 <= maxHitpoints*20
}

func phoenixUsable(p *game.Player) bool {
	event := &duelarena.PhoenixEligibleEvent{Player: p}
	instance.emit("PhoenixNecklace", "phoenix-necklace:eligible", event)
	return !event.Blocked
}

// phoenixDamage is upstream onDamageApplied: heal 30% of
// base Hitpoints, destroy the necklace, clear incoming
// attacks; the can-eat gate (No Food duels etc.) can refuse.
func phoenixDamage(payload any) {
	event, ok := payload.(*game.CombatDamageAppliedEvent)
	if !ok || event == nil || event.Target == nil {
		return
	}
	p := event.Target.AsPlayer()
	if p == nil || p.Equipment() == nil || p.Skills() == nil {
		return
	}
	necklaceID := wornID(p, game.AmuletSlot)
	if !phoenixNecklaceIDs[necklaceID] {
		return
	}
	skills := p.Skills()
	max := skills.MaxLevel(game.SkillHitpoints)
	if !phoenixLow(skills.CurrentLevel(game.SkillHitpoints), max) || !phoenixUsable(p) {
		return
	}
	if api := instance.apis["PhoenixNecklace"]; api != nil {
		if answer := api.EmitCanEat(p, necklaceID); answer != nil && !*answer {
			return
		}
	}
	p.Equipment().DeleteNumber(necklaceID, 1)
	p.Equipment().RefreshItems()
	if combat := p.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().ClearIncoming()
	}
	skills.IncreaseCurrentLevel(game.SkillHitpoints, max*30/100, max)
	p.SendMessage("Your phoenix necklace heals you, but is destroyed in the process.")
}

// phoenixWillTrigger is upstream onWillTrigger: the ring of
// life asks first ({player, remaining, active}).
func phoenixWillTrigger(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || p.Skills() == nil || !phoenixNecklaceIDs[wornID(p, game.AmuletSlot)] {
		return
	}
	remaining, _ := request["remaining"].(int)
	if phoenixLow(remaining, p.Skills().MaxLevel(game.SkillHitpoints)) && phoenixUsable(p) {
		request["active"] = true
	}
}
