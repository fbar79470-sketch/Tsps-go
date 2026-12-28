package godwars

// generals.go is Bandos/Armadyl/Saradomin/Zamorak.GodWars.js:
// the four generals' and twelve bodyguards' captured attacks.

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func (s *state) registerMethod(api *plugins.Api, id, reach int,
	choose func(s *state, npc *game.NPC, target *game.Player) attackSpec,
	onHit func(s *state, hit *game.PendingHit, spec attackSpec)) {
	api.RegisterNpcCombatMethodProvider([]int{id}, func(npc *game.NPC) any {
		return &godWarsMethod{state: s, reach: reach, choose: choose, onHit: onHit}
	}, false)
}

func single(spec attackSpec) func(*state, *game.NPC, *game.Player) attackSpec {
	return func(*state, *game.NPC, *game.Player) attackSpec { return spec }
}

// --- Bandos ---

func (s *state) attachBandos(api *plugins.Api) {
	slam := attackSpec{
		style: game.CombatTypeRanged, anim: 7021, room: true, minHit: 15, maxHit: 35,
		npcGfx:     &gfxSpec{id: 1203, height: 30},
		projectile: &projectileSpec{id: 1202, start: 31, base: 60, perTile: 5, angle: 9, progress: 200},
	}
	smash := attackSpec{style: game.CombatTypeMelee, anim: 7018, sound: 3871, maxHit: 60}
	s.registerMethod(api, 2215, 1, func(s *state, npc *game.NPC, target *game.Player) attackSpec {
		if s.randInt(0, 2) == 0 {
			return slam
		}
		return smash
	}, nil)
	s.registerMethod(api, 2216, 1, single(attackSpec{
		style: game.CombatTypeMelee, anim: 6154, sound: 469,
	}), nil)
	s.registerMethod(api, 2217, 8, single(attackSpec{
		style: game.CombatTypeMagic, anim: 7071, sound: 3868,
		npcGfx:     &gfxSpec{id: 1216, height: 30},
		projectile: &projectileSpec{id: 1217, start: 30, base: 46, perTile: 10, angle: 16, progress: 64, startHeight: 90, endHeight: 124},
	}), nil)
	s.registerMethod(api, 2218, 8, single(attackSpec{
		style: game.CombatTypeRanged, anim: 7073, sound: 3841,
		npcGfx:     &gfxSpec{id: 1219, height: 0},
		projectile: &projectileSpec{id: 1220, start: 30, base: 46, perTile: 5, angle: 15, progress: 11, startHeight: 120, endHeight: 146},
	}), nil)
}

// --- Armadyl ---

func (s *state) attachArmadyl(api *plugins.Api) {
	wind := func(id int) *projectileSpec {
		return &projectileSpec{id: id, start: 51, base: 60, perTile: 8, angle: 15, progress: 64, startHeight: 172, endHeight: 124}
	}
	tornado := attackSpec{
		style: game.CombatTypeRanged, anim: 6980, sound: 3870, room: true, maxHit: 69,
		projectile: wind(1199),
	}
	blast := attackSpec{
		style: game.CombatTypeMagic, anim: 6980, sound: 3870, room: true, maxHit: 21,
		projectile: wind(1200), accuracyAs: stylePtr(game.CombatTypeRanged),
	}
	s.registerMethod(api, 3162, 8, func(s *state, npc *game.NPC, target *game.Player) attackSpec {
		if s.randInt(0, 1) == 0 {
			return tornado
		}
		return blast
	}, nil)
	s.registerMethod(api, 3163, 8, single(attackSpec{
		style: game.CombatTypeMagic, anim: 6955, sound: 3851,
		npcGfx:     &gfxSpec{id: 1194, height: 0},
		projectile: &projectileSpec{id: 1201, start: 31, base: 46, perTile: 10, angle: 16, progress: 64, startHeight: 400, endHeight: 124},
		targetGfx:  &gfxSpec{id: 1195, impact: true},
	}), nil)
	s.registerMethod(api, 3164, 8, single(attackSpec{
		style: game.CombatTypeRanged, anim: 6956, sound: 2699,
		projectile: &projectileSpec{id: 1192, start: 41, base: 46, perTile: 5, angle: 15, progress: 11, startHeight: 250, endHeight: 146},
	}), nil)
	s.registerMethod(api, 3165, 1, single(attackSpec{
		style: game.CombatTypeMelee, anim: 6957,
	}), nil)
}

// --- Saradomin ---

func (s *state) attachSaradomin(api *plugins.Api) {
	strike := attackSpec{style: game.CombatTypeMelee, anim: 6967, sound: 2503, maxHit: 27}
	light := attackSpec{
		style: game.CombatTypeMagic, anim: 6970, sound: 3856, minHit: 10, maxHit: 20,
		targetGfx: &gfxSpec{id: 1221, delay: 30}, hitDelay: 1,
	}
	s.registerMethod(api, 2205, 1, func(s *state, npc *game.NPC, target *game.Player) attackSpec {
		if s.randInt(0, 1) == 0 {
			return strike
		}
		return light
	}, nil)
	s.registerMethod(api, 2206, 1, single(attackSpec{
		style: game.CombatTypeMelee, anim: 6376, sound: 3888,
	}), nil)
	s.registerMethod(api, 2207, 8, single(attackSpec{
		style: game.CombatTypeMagic, anim: 7037, sound: 3890,
		npcGfx:     &gfxSpec{id: 1182, height: 30},
		projectile: &projectileSpec{id: 1183, start: 35, base: 26, perTile: 10, angle: 5, progress: 100, startHeight: 50, endHeight: 70},
	}), nil)
	s.registerMethod(api, 2208, 8, single(attackSpec{
		style: game.CombatTypeRanged, anim: 7026, sound: 2693,
		npcGfx:     &gfxSpec{id: 1185, height: 0},
		projectile: &projectileSpec{id: 1190, start: 30, base: 46, perTile: 5, angle: 15, progress: 150, startHeight: 240, endHeight: 146},
	}), nil)
}

// --- Zamorak ---

// krilDrain is Zamorak's special onHit: half the target's
// current Prayer drained (applyPrayerDrainModifiers has no Go
// seam yet, so the drain is unmodified).
func krilDrain(s *state, hit *game.PendingHit, spec attackSpec) {
	if !spec.special || hit == nil {
		return
	}
	player := hit.Target().AsPlayer()
	if player == nil || player.Skills() == nil {
		return
	}
	current := player.Skills().CurrentLevel(game.SkillPrayer)
	player.Skills().SetCurrentLevels(game.SkillPrayer, current-current/2)
	player.Skills().UpdateSkill(game.SkillPrayer)
	player.SendMessage("K'ril Tsutsaroth slams through your protection prayer, leaving you feeling drained.")
}

func (s *state) attachZamorak(api *plugins.Api) {
	swipe := attackSpec{style: game.CombatTypeMelee, anim: 6948, sound: 3866, maxHit: 46}
	special := attackSpec{
		style: game.CombatTypeMelee, anim: 6948, sound: 3866, say: "YARRRRRRR!",
		minHit: 35, maxHit: 49, throughPrayer: true, alwaysHits: true, special: true,
	}
	flames := attackSpec{
		style: game.CombatTypeMagic, anim: 6950, sound: 3861, minHit: 10, maxHit: 30,
		npcGfx:     &gfxSpec{id: 1224, height: 30},
		projectile: &projectileSpec{id: 1225, start: 50, base: 56, perTile: 0, angle: 16, progress: 155},
	}
	s.registerMethod(api, 3129, 1, func(s *state, npc *game.NPC, target *game.Player) attackSpec {
		if s.randInt(0, 2) == 0 {
			return flames
		}
		if target != nil && game.PrayerActive(&target.Mobile, game.PrayerProtectFromMelee) &&
			s.randInt(0, 8) == 0 {
			return special
		}
		return swipe
	}, krilDrain)
	s.registerMethod(api, 3130, 1, single(attackSpec{
		style: game.CombatTypeMelee, anim: 64, sound: 397,
	}), nil)
	s.registerMethod(api, 3131, 8, single(attackSpec{
		style: game.CombatTypeRanged, anim: 7077, sound: 3861,
		npcGfx:     &gfxSpec{id: 1222, height: 0},
		projectile: &projectileSpec{id: 1223, start: 30, base: 46, perTile: 5, angle: 15, progress: 11, startHeight: 120, endHeight: 146},
	}), nil)
	s.registerMethod(api, 3132, 8, single(attackSpec{
		style: game.CombatTypeMagic, anim: 4630, sound: 3861,
		npcGfx:     &gfxSpec{id: 1226, height: 30},
		projectile: &projectileSpec{id: 1227, start: 30, base: 26, perTile: 10, angle: 16, progress: 64, startHeight: 90, endHeight: 124},
	}), nil)
}
