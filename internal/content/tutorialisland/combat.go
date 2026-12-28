package tutorialisland

import (
	"reflect"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Combat unit: equipment steps, rat pen, Wind Strike, level cap,
// no dying. Also reflectSuccess (smithing payload reader).

func reflectSuccess(payload any) (*game.Player, int, bool) {
	v := reflect.ValueOf(payload)
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, 0, false
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil, 0, false
	}
	playerField := v.FieldByName("Player")
	itemField := v.FieldByName("ItemID")
	if !playerField.IsValid() || !itemField.IsValid() {
		return nil, 0, false
	}
	player, _ := playerField.Interface().(*game.Player)
	if player == nil {
		return nil, 0, false
	}
	return player, int(itemField.Int()), true
}

func (s *state) instructorSays(p *game.Player, text string) {
	s.showBoxes(p, []box{{item: -1, npc: idsCombat[0], text: text}}, nil)
}

func (s *state) registerCombat(api *plugins.Api) {
	api.OnInterfaceActionButton([]int{equipmentStatsBtn}, func(event *plugins.InterfaceActionClickEvent) bool {
		if event.Player != nil && s.isActive(event.Player) {
			s.advanceFrom(event.Player, stepOpenEquipmentStat, stepEquipDagger)
		}
		return false
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) {
			return
		}
		current := s.progress(p)
		if current >= stepOpenEquipment && current <= stepEquipDagger && worn(p, itemBronzeDagger) {
			s.setProgress(p, stepDaggerEquipped)
		} else if current == stepEquipSwordShield && worn(p, itemBronzeShort) && worn(p, itemWoodenShield) {
			s.setProgress(p, stepOpenCombat)
		}
	})
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) || !inTutorial(event.Location) {
			return
		}
		if event.ObjectID != objGate94 && event.ObjectID != objGate95 {
			return
		}
		if p.Location().X < event.Location.X {
			return // west of the gate is the pit: leaving allowed
		}
		current := s.progress(p)
		if current < stepEnterRatPen {
			p.SendMessage("Oi! Get away from there. Only enter the rat cage when I say so.")
			event.Handled = true
		} else if current >= stepRangeRat && current < stepCombatLadder {
			s.instructorSays(p, "No, don't enter the pit. Range the rats from outside the cage.")
			event.Handled = true
		}
	})
	api.OnCanAttack(func(event *plugins.CanAttackEvent) {
		attacker := event.Attacker.AsPlayer()
		if attacker == nil || !s.isActive(attacker) {
			return
		}
		target := event.Target.AsNPC()
		if target == nil {
			return
		}
		current := s.progress(attacker)
		deny := func() {
			allow := false
			event.Allow = &allow
		}
		switch target.ContentID() {
		case npcRat:
			ranged := worn(attacker, itemShortbow)
			if current < stepAttackRat {
				deny()
				attacker.SendMessage("Oi! Get away from there. Only enter the rat cage when I say so.")
			} else if current >= stepRatKilled && current < stepCombatLadder && !ranged {
				deny()
				s.showBoxes(attacker, []box{{item: -1, npc: -1,
					text: "You've already done that. Perhaps you should move on to learn about ranged combat."}}, nil)
			} else {
				s.pointAtRat(attacker, target)
				if !s.advanceFrom(attacker, stepAttackRat, stepFightingRat) {
					s.advanceFrom(attacker, stepRangeRat, stepRangingRat)
				}
			}
		case npcChicken:
			if current < stepCastWindStrike {
				deny()
				attacker.SendMessage("Cast the Wind Strike spell from your spellbook to fight the chicken.")
			} else if current >= stepWindStrikeCast {
				deny()
				attacker.SendMessage("You've already done that. Perhaps you should move on.")
			}
		}
	})
	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		killer := event.Killer
		if killer == nil || !s.isActive(killer) || event.NpcID != npcRat {
			return
		}
		switch s.progress(killer) {
		case stepAttackRat, stepFightingRat:
			s.setProgress(killer, stepRatKilled)
		case stepRangeRat, stepRangingRat:
			s.setProgress(killer, stepCombatLadder)
		}
	})
	api.OnCombatHitRoll(func(event *plugins.CombatHitRollEvent) {
		attacker := event.Attacker.AsPlayer()
		if attacker == nil || !s.isActive(attacker) {
			return
		}
		target := event.Target.AsNPC()
		if target == nil || target.ContentID() != npcChicken || event.CombatType != plugins.CombatTypeMagic {
			return
		}
		if !s.advanceFrom(attacker, stepCastWindStrike, stepWindStrikeCast) {
			return
		}
		s.later(1, func() { s.advanceFrom(attacker, stepWindStrikeCast, stepLeaveTalk) })
	})
	api.OnCanGainExperience(func(event *plugins.CanGainExperienceEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) {
			return
		}
		if p.Skills().CurrentLevel(event.Skill) >= trainingLevelCap {
			allow := false
			event.Allow = &allow
		}
	})
	api.OnPlayerBeforeDeath(func(event *plugins.PlayerBeforeDeathEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) {
			return
		}
		event.PreventDeath = true
		p.Skills().SetCurrentLevel(game.SkillHitpoints, 1, true)
	})
}
