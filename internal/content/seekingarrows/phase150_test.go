package seekingarrows

import (
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Every seeking arrow (bronze to amethyst, broad) floors a
// successful bow hit at 3 when it is the ammo fired; a
// seeking arrow merely worn with other ammunition does not.
func TestSeekingAllArrowsFloor(t *testing.T) {
	for seekingID, canonical := range seekingArrows {
		p := newTestPlayer()
		p.Equipment().Set(game.AmmunitionSlot, game.NewItem(seekingID, 10))
		p.GetCombat().SetAmmunition(&game.AmmunitionData{ItemID: canonical})
		ev := &plugins.CombatHitDamageEvent{
			Attacker: &p.Mobile, Target: newTestTarget(),
			CombatType: plugins.CombatTypeRanged,
			Damage:     game.NewHitDamage(1, game.HitMaskRed), Accurate: true,
		}
		seekingMinimum(ev)
		if got := damageOf(t, ev); got != 3 {
			t.Errorf("seeking %d (ammo %d): damage = %d, want 3", seekingID, canonical, got)
		}
	}
	// Worn seeking rune, firing rune bolts: no floor.
	p := newTestPlayer()
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(33583, 10))
	p.GetCombat().SetAmmunition(&game.AmmunitionData{ItemID: 9144})
	ev := &plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: newTestTarget(),
		CombatType: plugins.CombatTypeRanged,
		Damage:     game.NewHitDamage(1, game.HitMaskRed), Accurate: true,
	}
	seekingMinimum(ev)
	if got := damageOf(t, ev); got != 1 {
		t.Errorf("merely worn seeking: damage = %d, want 1", got)
	}
}
