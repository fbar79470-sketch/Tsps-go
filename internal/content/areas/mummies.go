package areas

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AncientPyramidMummies.plugin.js: Ancient Pyramid mummies
// (NpcIdentifiers MUMMY_2-5 = 720-723) set alight (MUMMY_7-10
// = 725-728) by an accurate fire spell dealing damage or a
// lit fire arrow fired from the ammo slot; a water spell
// douses them. Lighting emits the league task.
var (
	mummyBases   = []int{720, 721, 722, 723}
	mummyBurning = []int{725, 726, 727, 728}
	// FIRE_/WATER_ STRIKE|BOLT|BLAST|WAVE|SURGE spell ids
	// (CombatSpells; horrorfromthedeep elemental table).
	fireSpellIDs  = map[int]bool{1158: true, 1169: true, 1181: true, 1189: true, 21879: true}
	waterSpellIDs = map[int]bool{1154: true, 1163: true, 1175: true, 1185: true, 21877: true}
	// *_FIRE_ARROW_LIT_* item ids (ItemIdentifiers).
	litFireArrows = map[int]bool{
		942: true, 2533: true, 2535: true, 2537: true, 2539: true,
		2541: true, 11222: true, 14579: true, 14582: true, 14584: true,
		14586: true, 14588: true, 14590: true, 14592: true,
		21330: true, 21331: true,
	}
)

// mummyTransition is upstream mummyTransition: the new form
// id and whether it lit, or ok=false for no change.
func mummyTransition(id int, element string, damage int, accurate bool) (int, bool, bool) {
	if !accurate {
		return 0, false, false
	}
	if element == "fire" && damage > 0 {
		for i, base := range mummyBases {
			if base == id {
				return mummyBurning[i], true, true
			}
		}
	}
	if element == "water" {
		for i, burning := range mummyBurning {
			if burning == id {
				return mummyBases[i], false, true
			}
		}
	}
	return 0, false, false
}

func (s *state) mummyHitDamage(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	player := event.Attacker.AsPlayer()
	npc := event.Target.AsNPC()
	if player == nil || npc == nil {
		return
	}
	element := ""
	switch event.CombatType {
	case plugins.CombatTypeMagic:
		if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil && hit.Spell() != nil {
			switch {
			case fireSpellIDs[hit.Spell().SpellID()]:
				element = "fire"
			case waterSpellIDs[hit.Spell().SpellID()]:
				element = "water"
			}
		}
	case plugins.CombatTypeRanged:
		// The worn arrow counts only when the shot is the ammo
		// slot's (a bow): the captured projectile is the ammo
		// exactly then (captureFiredRangedShot), never a thrown
		// weapon or self-ammo bow.
		if hit, ok := event.Hit.(*game.PendingHit); ok && hit != nil {
			if shot := hit.FiredRangedShot(); shot != nil &&
				shot.Ammo != nil && shot.Projectile != nil &&
				shot.Projectile.ID() == shot.Ammo.ID() &&
				litFireArrows[shot.Ammo.ID()] {
				element = "fire"
			}
		}
	}
	if element == "" {
		return
	}
	damage := 0
	if hitDamage, ok := event.Damage.(*game.HitDamage); ok && hitDamage != nil {
		damage = hitDamage.Damage()
	}
	form, lit, ok := mummyTransition(npc.ID, element, damage, event.Accurate)
	if !ok {
		return
	}
	npc.SetNpcTransformationID(form)
	if lit {
		s.emitEvent("league:complete-task", map[string]any{
			"player": player, "id": "set-a-mummy-ablaze",
		})
	}
}

// AncientPyramidMummiesPlugin is the registered plugin value.
var AncientPyramidMummiesPlugin = plugins.Plugin{
	Name:        "Ancient Pyramid Mummies",
	Description: "Ancient Pyramid mummy transformations: fire spells and lit fire arrows set them alight, water spells douse them.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnCombatHitDamage(shared.mummyHitDamage)
	},
}
