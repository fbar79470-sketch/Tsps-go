// Package upstreamdelta holds Phase 139 upstream-delta
// ports. This file (worker C, batch 1) ports seven small
// upstream plugins:
//
//   - combat/RecoilImmunity (members) + its recoil-immune
//     NPC data (25 names + 1 id, transcribed to Go literals;
//     no verbatim JSON import)
//   - combat/FlatArmour (not members) + its flat-armour
//     data (56 monster rows / 149 NPC gamevals, transcribed)
//   - objects/FarmingShed + farming-shed/Tools.FarmingShed
//   - interface/SpellbookSublist
//   - objects/StreakInfo
//   - objects/BeautifulScenery (members)
//   - areas/KourendWoodland (members)
//
// Seam census (Go, HEAD 55167ab) and how each plugin lands:
//
//   - RecoilImmunity: core CanReceiveRecoil reads only the
//     combat:recoil-immune attribute; the upstream
//     combat:recoil-target custom event is explicitly not
//     emitted ("no hook field", combat_factory.go). So this
//     port answers that emit (struct and map payloads) for
//     when core gains it, AND stamps the attribute on an
//     immune NPC at combat-hit-prepare / can-attack time,
//     which is before any recoil/vengeance rebound reads
//     it. Hespori already stamps its own attribute in the
//     farming package, as upstream notes.
//   - FlatArmour: core likewise never emits
//     combat:hit-finalize. The live seam is
//     OnCombatHitDamage, which fires per rolled splat
//     immediately before the same HP cap upstream's
//     finalize precedes (single- and multi-hit paths), and
//     the PendingHit carries the protection (damage) type
//     upstream reads, so a magic-damage melee special (the
//     Voidwaker case) is still excluded. This port also
//     answers combat:hit-finalize, deduped per HitDamage
//     so a future core emit cannot double-apply. Gap: the
//     claw first-successful-ranges path caps its splats
//     with no hit-damage emit in Go, so flat armour does
//     not adjust those splats until core emits finalize
//     (or hit-damage) there.
//   - FarmingShed / StreakInfo / BeautifulScenery /
//     KourendWoodland: named object interactions, the
//     multi-chatbox prompt, dialogue chains, the task
//     manager and typed spam messages all exist. Cache ids
//     (farming_shed_tools loc, target_streaks interface +
//     hunter/rogue components, emote_sit_loop seq, flat
//     armour NPC gamevals) resolve through
//     SetDefinitionsC; unresolved ids fail closed (the
//     handler is inert), where upstream throws at load.
//   - SpellbookSublist: OnInterfaceActionButton + session
//     varbit read/write exist; the varbit is sent only on
//     change, as captured upstream.
//
// Emits kept fail-closed (no Go listener yet, as upstream
// listeners are unported): scenery:admired (league task)
// and kharedst:memorial-inspected (Book of the Dead
// recharge in KourendTravelItems). BeautifulScenery's
// ent-admire energy variant is upstream's own omission.
package upstreamdelta

import (
	"reflect"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- shared state (worker C; prefixed to avoid collisions
// with sibling batch files in this package) ---

type miscCState struct {
	api    *plugins.Api
	emit   func(name string, payload any)
	prompt func(player *game.Player, title string, pairs ...any) bool
	tasks  func() *game.TaskManager
	defs   *cache.CacheDefinitions

	flatByID      map[int]int
	shedToolsID   int
	streakIface   int
	streakHunter  int
	streakRogue   int
	sitSeq        int
	appliedFlat   map[*game.HitDamage]bool
	scheduleDelay func(delay int, fn func()) // test seam; nil = task manager
}

func newMiscCState() *miscCState {
	return &miscCState{
		flatByID:     map[int]int{},
		shedToolsID:  -1,
		streakIface:  -1,
		streakHunter: -1,
		streakRogue:  -1,
		sitSeq:       -1,
		appliedFlat:  map[*game.HitDamage]bool{},
	}
}

var miscC = newMiscCState()

func (s *miscCState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.prompt = api.SendMultiChatboxPrompt
	s.tasks = api.GetTaskManager
}

func (s *miscCState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsC installs the cache definitions and
// resolves every gameval this file needs. The coordinator
// wiring must call it before hub load (the eagletransport
// precedent); entries that do not resolve stay inert.
func SetDefinitionsC(defs *cache.CacheDefinitions) {
	miscC.defs = defs
	miscC.resolveIDs()
}

func (s *miscCState) resolveIDs() {
	s.flatByID = map[int]int{}
	s.shedToolsID, s.streakIface = -1, -1
	s.streakHunter, s.streakRogue, s.sitSeq = -1, -1, -1
	if s.defs == nil {
		return
	}
	for _, row := range flatArmourRows {
		for _, gameval := range row.gamevals {
			if id, ok, err := s.defs.GetNpcId(gameval); err == nil && ok {
				s.flatByID[id] = row.armour
			}
		}
	}
	if id, ok, err := s.defs.GetLocId("farming_shed_tools"); err == nil && ok {
		s.shedToolsID = id
	}
	if id, ok, err := s.defs.GetInterfaceId("target_streaks"); err == nil && ok {
		s.streakIface = id
	}
	if id, ok, err := s.defs.GetComponentId("target_streaks:hunter"); err == nil && ok {
		s.streakHunter = id
	}
	if id, ok, err := s.defs.GetComponentId("target_streaks:rogue"); err == nil && ok {
		s.streakRogue = id
	}
	if id, ok, err := s.defs.GetSeqId("emote_sit_loop"); err == nil && ok {
		s.sitSeq = id
	}
}

// --- RecoilImmunity ---

// RecoilTargetEvent is the "combat:recoil-target" payload
// ({ target, allow } upstream): set Allow false to exempt
// the target from recoil/vengeance rebound.
type RecoilTargetEvent struct {
	Target *game.Mobile
	Allow  bool
}

// recoilImmuneNames is the Wiki's monsters-immune-to-recoil
// list as transcribed upstream, matched by NPC display
// name. Names shared with non-immune monsters are left
// out upstream and stay out here.
var recoilImmuneNames = map[string]bool{
	"Artio": true, "Callisto": true, "Calvar'ion": true,
	"Champion of Scabaras": true, "Fragment of Seren": true,
	"Galvek": true, "King Roald": true,
	"Lowerniel Drakan": true, "Menaphite Akh": true,
	"Menaphite Shadow": true, "Nex": true,
	"Phosani's Nightmare": true, "Ranis Drakan": true,
	"Skotizo": true, "Slug Prince": true, "Spindel": true,
	"Spindel's Spiderling": true, "The Nightmare": true,
	"Vanstrom Klause": true, "Venenatis": true,
	"Venenatis' Spiderling": true, "Vet'ion": true,
	"Vorkath": true, "Wighted Leech": true, "Xamphur": true,
}

// recoilImmuneIDs are immune by NPC id where the name is
// shared: the Judge of Yama in A Kingdom Divided (10938)
// only, not the Yama fight's (14180).
var recoilImmuneIDs = map[int]bool{10938: true}

func npcDisplayNameC(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if def := npc.Definition(); def != nil {
		if named, ok := def.(interface{ Name() string }); ok {
			return named.Name()
		}
	}
	return ""
}

func recoilImmuneNPC(npc *game.NPC) bool {
	if npc == nil {
		return false
	}
	return recoilImmuneIDs[npc.ContentID()] ||
		recoilImmuneNames[npcDisplayNameC(npc)]
}

// stampRecoilImmune sets the attribute core actually
// reads, on either combatant that is an immune NPC.
func stampRecoilImmune(mobiles ...*game.Mobile) {
	for _, m := range mobiles {
		if npc := m.AsNPC(); recoilImmuneNPC(npc) {
			m.SetAttribute(game.RecoilImmuneAttribute, true)
		}
	}
}

// answerRecoilTarget answers combat:recoil-target for the
// struct payload above, a map payload, or any struct with
// Target/Allow fields (a future core carrier).
func answerRecoilTarget(payload any) {
	switch p := payload.(type) {
	case *RecoilTargetEvent:
		if p != nil && recoilImmuneNPC(p.Target.AsNPC()) {
			p.Allow = false
		}
		return
	case map[string]any:
		target, _ := p["target"].(*game.Mobile)
		if recoilImmuneNPC(target.AsNPC()) {
			p["allow"] = false
		}
		return
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		elem := value.Elem()
		targetField := elem.FieldByName("Target")
		allowField := elem.FieldByName("Allow")
		if targetField.IsValid() && allowField.IsValid() &&
			allowField.Kind() == reflect.Bool && allowField.CanSet() {
			if target, _ := targetField.Interface().(*game.Mobile); target != nil &&
				recoilImmuneNPC(target.AsNPC()) {
				allowField.SetBool(false)
			}
		}
	}
}

// RecoilImmunityPlugin is the registered RecoilImmunity
// plugin (members, as upstream).
var RecoilImmunityPlugin = plugins.Plugin{
	Name:        "RecoilImmunity",
	Description: "Exempts the Wiki's list of monsters immune to recoil from ring of recoil, ring of suffering and vengeance rebound damage.",
	Members:     true,
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnCustomEvent("combat:recoil-target", answerRecoilTarget)
		api.OnCombatHitPrepare(func(event *plugins.CombatHitPrepareEvent) {
			stampRecoilImmune(event.Attacker, event.Target)
		})
		api.OnCanAttack(func(event *plugins.CanAttackEvent) {
			stampRecoilImmune(event.Attacker, event.Target)
		})
	},
}

// --- FlatArmour ---

// HitFinalizeEvent is the "combat:hit-finalize" payload
// ({ attacker, target, hit, damage } upstream).
type HitFinalizeEvent struct {
	Attacker *game.Mobile
	Target   *game.Mobile
	Hit      *game.PendingHit
	Damage   *game.HitDamage
}

type flatArmourRow struct {
	armour   int
	gamevals []string
}

// flatArmourRows transcribes combat/data/
// npc-flat-armour.json (Wiki flat armour list; Eclipse
// Moon, the Smorks and the Veiled kraken left out
// upstream stay out).
var flatArmourRows = []flatArmourRow{
	{armour: -2, gamevals: []string{"amoxliatl", "amoxliatl_quest"}}, // Amoxliatl
	{armour: 1, gamevals: []string{"dov_armoured_zombie_varrock_melee_1", "dov_armoured_zombie_varrock_melee_1_huntplayer", "dov_armoured_zombie_varrock_melee_2", "dov_armoured_zombie_varrock_melee_3", "dov_armoured_zombie_varrock_melee_3_huntplayer", "dov_armoured_zombie_varrock_melee_4", "dov_armoured_zombie_varrock_melee_4_huntplayer", "dov_armoured_zombie_varrock_melee_5", "dov_armoured_zombie_varrock_ranged_1", "dov_armoured_zombie_varrock_ranged_2", "dov_armoured_zombie_varrock_ranged_2_huntplayer", "dov_armoured_zombie_varrock_ranged_4", "dov_armoured_zombie_varrock_ranged_4_huntplayer", "dov_armoured_zombie_varrock_ranged_5", "dov_armoured_zombie_varrock_ranged_5_huntplayer"}}, // Armoured zombie (Defender of Varrock)
	{armour: 1, gamevals: []string{"dov_armoured_zombie_melee_1", "dov_armoured_zombie_melee_2", "dov_armoured_zombie_melee_3", "dov_armoured_zombie_melee_4", "dov_armoured_zombie_melee_5", "dov_armoured_zombie_ranged_1", "dov_armoured_zombie_ranged_2", "dov_armoured_zombie_ranged_3", "dov_armoured_zombie_ranged_4", "dov_armoured_zombie_ranged_5"}},                                                                                                                                                                                                                                                                                                                                                        // Armoured zombie (Zemouregal's Base)
	{armour: 2, gamevals: []string{"coa_armoured_zombie_melee_1", "coa_armoured_zombie_melee_2", "coa_armoured_zombie_melee_3", "coa_armoured_zombie_melee_4", "coa_armoured_zombie_melee_5", "coa_armoured_zombie_ranged_1", "coa_armoured_zombie_ranged_2", "coa_armoured_zombie_ranged_3", "coa_armoured_zombie_ranged_4", "coa_armoured_zombie_ranged_5"}},                                                                                                                                                                                                                                                                                                                                                        // Armoured zombie (Zemouregal's Fort)
	{armour: -3, gamevals: []string{"shade_level4", "shadeshadow_level4"}},                 // Asyn Shade
	{armour: -2, gamevals: []string{"pmoon_boss_blood_moon", "pmoon_boss_blood_moon_vis"}}, // Blood Moon
	{armour: -5, gamevals: []string{"pmoon_boss_blue_moon", "pmoon_boss_blue_moon_vis"}},   // Blue Moon
	{armour: 2, gamevals: []string{"camdozaal_golem_body", "camdozaal_golem_body_rock"}},   // Body Golem
	{armour: 3, gamevals: []string{"camdozaal_golem_chaos", "camdozaal_golem_chaos_rock"}}, // Chaos Golem
	{armour: -2, gamevals: []string{"nex_bloodmage"}},                                      // Cruor
	{armour: 2, gamevals: []string{"drake", "drake_death"}},                                // Drake
	{armour: -1, gamevals: []string{"gargboss_dusk_phase1_defensive", "gargboss_dusk_phase1_flytransition", "gargboss_dusk_phase1_transition", "gargboss_dusk_phase2_attacking", "gargboss_dusk_phase3_defensive", "gargboss_dusk_phase3_transition"}}, // Dusk
	{armour: -4, gamevals: []string{"earth_nagua", "earth_nagua_reinforced"}},                                                                         // Earthen Nagua
	{armour: 7, gamevals: []string{"elite_black_knight_1", "elite_black_knight_1_cutscene", "elite_black_knight_2", "elite_black_knight_2_cutscene"}}, // Elite Black Knight
	{armour: -3, gamevals: []string{"shade_level5", "shadeshadow_level5"}},                                                                            // Fiyr Shade
	{armour: 1, gamevals: []string{"camdozaal_golem_flawed", "camdozaal_golem_flawed_rock"}},                                                          // Flawed Golem
	{armour: -2, gamevals: []string{"tol_frogeel"}},                                                                                                   // Frogeel
	{armour: -4, gamevals: []string{"frost_nagua", "frost_nagua_cutscene", "vmq3_ruins_frost_nagua"}},                                                 // Frost Nagua
	{armour: -2, gamevals: []string{"nex_smokemage"}},                                                                                                 // Fumus
	{armour: -2, gamevals: []string{"slayer_cave_gargoyle", "slayer_gargoyle_1", "slayer_gargoyle_dead"}},                                             // Gargoyle
	{armour: 2, gamevals: []string{"superior_rockslug"}},                                                                                              // Giant rockslug
	{armour: -2, gamevals: []string{"nex_icemage"}},                                                                                                   // Glacies
	{armour: -2, gamevals: []string{"fairytale2_gorak", "godwars_gorak"}},                                                                             // Gorak
	{armour: -2, gamevals: []string{"crypt_of_tonali_grimy_lizard", "grimy_lizard"}},                                                                  // Grimy Lizard
	{armour: 3, gamevals: []string{"superior_drake"}},                                                                                                 // Guardian Drake
	{armour: -4, gamevals: []string{"tfa_guardian_battery_active", "tfa_guardian_battery_inactive"}},                                                  // Inert Guardian (Wall)
	{armour: -2, gamevals: []string{"jungle_spider", "tbwcu_jungle_spider", "tbwcu_spider_appear"}},                                                   // Jungle spider
	{armour: -2, gamevals: []string{"mm_jungle_spider"}},                                                                                              // Jungle spider (Ape Atoll)
	{armour: -2, gamevals: []string{"barrows_karil"}},                                                                                                 // Karil the Tainted
	{armour: -2, gamevals: []string{"akd_egg_lizardman", "molch_lizardbrute_1", "zeah_lizardman_3_vn", "zeah_lizardman_3_vp"}},                        // Lizardman brute
	{armour: -3, gamevals: []string{"shade_level1", "shadeshadow_level1"}},                                                                            // Loar Shade
	{armour: -2, gamevals: []string{"contact_locust_bow", "contact_locust_bow_b", "contact_locust_lance", "contact_locust_lance_b"}},                  // Locust rider
	{armour: 1, gamevals: []string{"camdozaal_golem_mind", "camdozaal_golem_mind_rock"}},                                                              // Mind Golem
	{armour: -2, gamevals: []string{"superior_warped_terrorbird"}},                                                                                    // Mutated Terrorbird
	{armour: 1, gamevals: []string{"superior_warped_tortoise"}},                                                                                       // Mutated Tortoise
	{armour: -2, gamevals: []string{"otherworldly_being"}},                                                                                            // Otherworldly being
	{armour: -3, gamevals: []string{"shade_level2", "shadeshadow_level2"}},                                                                            // Phrin Shade
	{armour: -2, gamevals: []string{"pest_portal_1_active", "pest_portal_1_active_bt1", "pest_portal_2_active", "pest_portal_2_active_bt1", "pest_portal_3_active", "pest_portal_3_active_bt1", "pest_portal_4_active", "pest_portal_4_active_bt1", "pest_portal_shield_1_active", "pest_portal_shield_1_active_bt1", "pest_portal_shield_2_active", "pest_portal_shield_2_active_bt1", "pest_portal_shield_3_active", "pest_portal_shield_3_active_bt1", "pest_portal_shield_4_active", "pest_portal_shield_4_active_bt1"}}, // Portal (Pest Control)
	{armour: -3, gamevals: []string{"shade_level3", "shadeshadow_level3"}},                                                                  // Riyl Shade
	{armour: 1, gamevals: []string{"fairy2_golemguardian_1", "fairy2_golemguardian_2", "fairy2_golemguardian_3", "fairy2_golemguardian_4"}}, // Rock Golem (monster)
	{armour: 2, gamevals: []string{"fairy2_golemguardian_5", "fairy2_golemguardian_6"}},                                                     // Rock Golem (monster)
	{armour: 4, gamevals: []string{"wilderness_rune_golem"}},                                                                                // Runite Golem
	{armour: -3, gamevals: []string{"kourend_shade", "macro_shade"}},                                                                        // Shade
	{armour: -3, gamevals: []string{"templetrek_shade_3"}},                                                                                  // Shade (Temple Trekking)
	{armour: 2, gamevals: []string{"superior_wyrm_dark", "superior_wyrm_light"}},                                                            // Shadow Wyrm
	{armour: 1, gamevals: []string{"brut_skeleton5"}},                                                                                       // Skeleton heavy
	{armour: 1, gamevals: []string{"brut_skeleton1"}},                                                                                       // Skeleton hero
	{armour: 1, gamevals: []string{"brut_skeleton6"}},                                                                                       // Skeleton thug
	{armour: -1, gamevals: []string{"sulphur_lizard"}},                                                                                      // Sulphur Lizard
	{armour: -1, gamevals: []string{"deadman_breach_sulphur_lizard"}},                                                                       // Sulphur Lizard (Deadman)
	{armour: -4, gamevals: []string{"pmoon_sulphur_nagua"}},                                                                                 // Sulphur Nagua
	{armour: -4, gamevals: []string{"pmoon_quest_nagua", "pmoon_quest_nagua_vis"}},                                                          // Sulphur Nagua (Perilous Moons)
	{armour: -2, gamevals: []string{"nex_shadowmage"}},                                                                                      // Umbra
	{armour: -3, gamevals: []string{"shade_level6", "shadeshadow_level6"}},                                                                  // Urium Shade
	{armour: 1, gamevals: []string{"wyrm_dark", "wyrm_light"}},                                                                              // Wyrm
	{armour: -3, gamevals: []string{"deadman_breach_shade_minion"}},                                                                         // Zemouregal Summon
}

// FlatArmourOf returns an NPC id's flat armour, 0 when it
// has none (or definitions are not installed).
func FlatArmourOf(id int) int { return miscC.flatByID[id] }

// applyFlatArmour is the shared adjustment: a player's
// landed melee/ranged splat on a listed NPC loses its
// flat armour (gains it when negative), floored at 0, and
// the rolled maximum moves with it. Misses (0) stay 0.
// damageType is the hit's protection/damage type, not the
// method type.
func (s *miscCState) applyFlatArmour(attacker, target *game.Mobile, damageType game.CombatType, damage *game.HitDamage) {
	npc := target.AsNPC()
	if npc == nil || damage == nil {
		return
	}
	armour := s.flatByID[npc.ContentID()]
	if armour == 0 {
		return
	}
	if attacker.AsPlayer() == nil {
		return
	}
	if damageType != game.CombatTypeMelee && damageType != game.CombatTypeRanged {
		return
	}
	if s.appliedFlat[damage] {
		return
	}
	s.appliedFlat[damage] = true
	if len(s.appliedFlat) > 4096 {
		// Splats are short-lived; bound the dedupe set.
		s.appliedFlat = map[*game.HitDamage]bool{damage: true}
	}
	damage.OnApplied(func(int) { delete(s.appliedFlat, damage) })
	if rolled := damage.Damage(); rolled > 0 {
		damage.SetDamage(max(0, rolled-armour))
	}
	if maximum := damage.RolledMaximum(); maximum > 0 {
		damage.SetRolledMaximum(max(0, maximum-armour))
	}
}

func (s *miscCState) flatArmourHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	// The damage type, not the method: a melee swing that
	// deals magic damage is excluded.
	damageType := game.CombatType(event.CombatType)
	if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil {
		damageType = hit.ProtectionType()
	}
	s.applyFlatArmour(event.Attacker, event.Target, damageType, damage)
}

func (s *miscCState) answerHitFinalize(payload any) {
	switch p := payload.(type) {
	case *HitFinalizeEvent:
		if p != nil {
			damageType := game.CombatTypeMelee
			if p.Hit != nil {
				damageType = p.Hit.ProtectionType()
			}
			s.applyFlatArmour(p.Attacker, p.Target, damageType, p.Damage)
		}
	case map[string]any:
		attacker, _ := p["attacker"].(*game.Mobile)
		target, _ := p["target"].(*game.Mobile)
		hit, _ := p["hit"].(*game.PendingHit)
		damage, _ := p["damage"].(*game.HitDamage)
		damageType := game.CombatTypeMelee
		if hit != nil {
			damageType = hit.ProtectionType()
		}
		s.applyFlatArmour(attacker, target, damageType, damage)
	}
}

// FlatArmourPlugin is the registered FlatArmour plugin
// (members: false upstream, so it loads everywhere).
var FlatArmourPlugin = plugins.Plugin{
	Name:        "FlatArmour",
	Description: "NPC flat armour from the Wiki: each landed melee or ranged hitsplat a player deals to a listed monster loses its flat armour (to no less than 0), or gains it when the value is negative; magic, thralls and recoil are unaffected.",
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnCombatHitDamage(miscC.flatArmourHitDamage)
		api.OnCustomEvent("combat:hit-finalize", miscC.answerHitFinalize)
	},
}

// --- FarmingShed ---

const (
	rakeItemID  = 5341 // ItemIdentifiers.RAKE
	spadeItemID = 952  // ItemIdentifiers.SPADE
)

type shedTool struct {
	name string
	id   int
}

var shedTools = map[string]shedTool{
	"rake":  {name: "rake", id: rakeItemID},
	"spade": {name: "spade", id: spadeItemID},
}

// giveShedTools gives each named tool the player lacks;
// the whole selection needs room up front.
func (s *miscCState) giveShedTools(player *game.Player, names []string) {
	inventory := player.Inventory()
	if inventory == nil {
		return
	}
	var missing []shedTool
	for _, name := range names {
		if tool, ok := shedTools[name]; ok && !inventory.Contains(tool.id) {
			missing = append(missing, tool)
		}
	}
	if len(missing) == 0 {
		return
	}
	if inventory.GetFreeSlots() < len(missing) {
		player.SendMessage("You don't have enough inventory space.")
		return
	}
	for _, tool := range missing {
		inventory.Adds(tool.id, 1)
		player.SendTypedMessage(protocol.ChatTypeSpam,
			"You 'borrow' a "+tool.name+".", "")
	}
}

func (s *miscCState) takeShedTools(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		s.shedToolsID < 0 || event.ObjectID != s.shedToolsID {
		return false
	}
	player := event.Player
	inventory := player.Inventory()
	if inventory == nil {
		return false
	}
	rake := inventory.Contains(rakeItemID)
	spade := inventory.Contains(spadeItemID)
	switch {
	case rake && spade:
		player.SendMessage("You've already got a spade and a rake.")
	case rake:
		s.giveShedTools(player, []string{"spade"})
	case spade:
		s.giveShedTools(player, []string{"rake"})
	default:
		if s.prompt != nil {
			s.prompt(player, "Which would you like to take?",
				"Rake", plugins.PromptCallback(func(*game.Player, int, string) {
					s.giveShedTools(player, []string{"rake"})
				}),
				"Spade", plugins.PromptCallback(func(*game.Player, int, string) {
					s.giveShedTools(player, []string{"spade"})
				}),
				"Both", plugins.PromptCallback(func(*game.Player, int, string) {
					s.giveShedTools(player, []string{"rake", "spade"})
				}))
		}
	}
	return true
}

// FarmingShedPlugin is the registered FarmingShed plugin
// (no members flag upstream).
var FarmingShedPlugin = plugins.Plugin{
	Name:        "FarmingShed",
	Description: "Borrow a rake and spade from the Lumbridge Swamp shed.",
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnObjectInteractionNamed("Tools",
			map[string]plugins.ObjectInteractionHandler{
				"Take": miscC.takeShedTools,
			})
	},
}

// --- SpellbookSublist ---

const (
	enchantJewelleryViewButton = (218 << 16) | 15 // magic_spellbook:enchant_jewellery "View"
	spellbookBackButton        = (218 << 16) | 4  // magic_spellbook:back_button "Back"
	spellbookSublistVarbit     = 9730
	jewelleryEnchantmentsList  = 1
)

var spellbookSublists = map[int]int{
	enchantJewelleryViewButton: jewelleryEnchantmentsList,
	spellbookBackButton:        0,
}

func showSpellbookSublist(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	sublist, ok := spellbookSublists[event.ButtonID]
	if !ok {
		return false
	}
	// The varbit is only sent when it changes.
	if reader, ok := event.Player.Session.(interface{ GetVarbit(int) int }); ok &&
		reader.GetVarbit(spellbookSublistVarbit) == sublist {
		return true
	}
	game.SendVarbit(event.Player, spellbookSublistVarbit, sublist)
	return true
}

// SpellbookSublistPlugin is the registered
// SpellbookSublist plugin (no members flag upstream).
var SpellbookSublistPlugin = plugins.Plugin{
	Name:        "SpellbookSublist",
	Description: "The spellbook's Jewellery Enchantments View and Back buttons, which show the Enchant spells in the Magic tab.",
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnInterfaceActionButton(
			[]int{enchantJewelleryViewButton, spellbookBackButton},
			showSpellbookSublist)
	},
}

// --- StreakInfo ---

const (
	streakMainModalScript = 2524 // toplevel_mainmodal_open
	// Current streak (orange), then the best streak. No
	// Target Worlds ever ran here, so both read 0.
	streakText = "<col=ffb83f>0</col><br>0"
)

func (s *miscCState) readStreakInfo(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || s.streakIface < 0 ||
		s.streakHunter < 0 || s.streakRogue < 0 {
		return false
	}
	session := event.Player.Session
	if session == nil {
		return false
	}
	if sender, ok := session.(interface {
		SendClientScript(int, ...game.ClientScriptArg)
	}); ok {
		sender.SendClientScript(streakMainModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	if sender, ok := session.(interface{ SendInterface(int) }); ok {
		sender.SendInterface(s.streakIface)
	}
	if sender, ok := session.(interface{ SendString(string, int) }); ok {
		sender.SendString(streakText, s.streakHunter)
		sender.SendString(streakText, s.streakRogue)
	}
	return true
}

// StreakInfoPlugin is the registered StreakInfo plugin
// (no members flag upstream).
var StreakInfoPlugin = plugins.Plugin{
	Name:        "StreakInfo",
	Description: "Reading Edgeville's Streak info noticeboard opens the Target World streaks board, with no hunter or rogue streak as there are no Target Worlds.",
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnObjectInteractionNamed("Streak info",
			map[string]plugins.ObjectInteractionHandler{
				"Read": miscC.readStreakInfo,
			})
	},
}

// --- BeautifulScenery ---

// SceneryAdmiredEvent is the "scenery:admired" payload
// ({ player, object } upstream).
type SceneryAdmiredEvent struct {
	Player *game.Player
	Object plugins.GameObject
}

const (
	sceneryMessage  = "You stop and admire the scenery."
	scenerySitTicks = 1
)

var sceneryNames = []string{
	"Beautiful tree stump", "Beautiful log", "Beautiful rock",
}

func (s *miscCState) scheduleC(delay int, fn func()) {
	if s.scheduleDelay != nil {
		s.scheduleDelay(delay, fn)
		return
	}
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(game.NewTask(delay, func(int64) bool {
				fn()
				return true
			}))
		}
	}
}

func (s *miscCState) admireScenery(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if event.Object != nil {
		location := event.Object.Location()
		player.SetPositionToFace(&location)
	}
	from := player.Location()
	object := event.Object
	s.scheduleC(scenerySitTicks, func() {
		if !player.IsRegistered() || player.Location() != from {
			return
		}
		player.SendTypedMessage(protocol.ChatTypeSpam, sceneryMessage, "")
		if s.sitSeq >= 0 {
			player.PerformAnimation(s.sitSeq, 0)
		}
		s.emitEvent("scenery:admired",
			&SceneryAdmiredEvent{Player: player, Object: object})
	})
	return true
}

// BeautifulSceneryPlugin is the registered
// BeautifulScenery plugin (members, as upstream).
var BeautifulSceneryPlugin = plugins.Plugin{
	Name:        "BeautifulScenery",
	Description: "Lets players admire the Auburn Valley's beautiful scenery (sitting down to it).",
	Members:     true,
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		for _, name := range sceneryNames {
			api.OnObjectInteractionNamed(name,
				map[string]plugins.ObjectInteractionHandler{
					"Admire": miscC.admireScenery,
				})
		}
	},
}

// --- KourendWoodland ---

// MemorialInspectedEvent is the
// "kharedst:memorial-inspected" payload ({ player,
// object } upstream); the Book of the Dead recharge
// listener is not ported yet, so the emit is fail-closed.
type MemorialInspectedEvent struct {
	Player *game.Player
	Object plugins.GameObject
}

const memorialInscription = "'Obey the <col=800080>Laws<col=000000> of your " +
	"<col=800080>Body<col=000000>, <col=800080>Mind<col=000000> and " +
	"<col=800080>Soul<col=000000>.' - King Kharedst IV"

func (s *miscCState) inspectMemorial(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	manager := player.GetDialogueManager()
	if manager == nil {
		return false
	}
	object := event.Object
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, memorialInscription)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			manager.Reset()
			if sender, ok := player.Session.(interface{ SendInterfaceRemoval() }); ok {
				sender.SendInterfaceRemoval()
			}
			s.emitEvent("kharedst:memorial-inspected",
				&MemorialInspectedEvent{Player: player, Object: object})
		}))))
	return true
}

// KourendWoodlandPlugin is the registered
// KourendWoodland plugin (members, as upstream).
var KourendWoodlandPlugin = plugins.Plugin{
	Name:        "KourendWoodland",
	Description: "The Old Memorial in the Kourend Woodland: Inspect shows King Kharedst IV's inscription, then offers book recharging.",
	Members:     true,
	Register: func(api *plugins.Api) {
		miscC.attach(api)
		api.OnObjectInteractionNamed("Old Memorial",
			map[string]plugins.ObjectInteractionHandler{
				"Inspect": miscC.inspectMemorial,
			})
	},
}

func init() {
	plugins.Register(RecoilImmunityPlugin)
	plugins.Register(FlatArmourPlugin)
	plugins.Register(FarmingShedPlugin)
	plugins.Register(SpellbookSublistPlugin)
	plugins.Register(StreakInfoPlugin)
	plugins.Register(BeautifulSceneryPlugin)
	plugins.Register(KourendWoodlandPlugin)
}
