package smalls

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// AbyssalTentacle (items/AbyssalTentacle.plugin.js) and the
// Saradomin sword special (combat/specials/
// SaradominSword.SpecialAttack.js, part of SpecialAttacks).

const (
	abyssalWhipID     = 4151
	krakenTentacleID  = 12004
	abyssalTentacleID = 12006
	tentacleOrID      = 26484
	ornamentKitID     = 26421
	tentacleMetaKey   = "abyssal-tentacle"
	tentacleMaxCharge = 10000
)

func tentacleCharges(item game.Item) int {
	raw, ok := item.GetMetaValue(tentacleMetaKey)
	if !ok {
		return tentacleMaxCharge
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err != nil {
		return tentacleMaxCharge
	}
	if n < 0 {
		return 0
	}
	if n > tentacleMaxCharge {
		return tentacleMaxCharge
	}
	return int(n)
}

func setTentacleCharges(item *game.Item, n int) {
	if n >= tentacleMaxCharge {
		item.SetMetaValue(tentacleMetaKey, nil)
		return
	}
	item.SetMetaValue(tentacleMetaKey, json.RawMessage(strconv.Itoa(n)))
}

func wieldedTentacle(p *game.Player) (game.Item, bool) {
	if p == nil || p.Equipment() == nil {
		return game.Item{}, false
	}
	weapon := p.Equipment().ItemAt(game.WeaponSlot)
	if weapon.ID() == abyssalTentacleID || weapon.ID() == tentacleOrID {
		return weapon, true
	}
	return game.Item{}, false
}

func (s *shared) combineTentacle(e *plugins.PluginItemOnItemEvent) {
	if e == nil || e.Player == nil || e.Handled {
		return
	}
	whipFirst := e.UsedItemID == abyssalWhipID
	whipSlot, tentSlot := e.UsedWithItemSlot, e.UsedItemSlot
	otherID := e.UsedItemID
	if whipFirst {
		whipSlot, tentSlot, otherID = e.UsedItemSlot, e.UsedWithItemSlot, e.UsedWithItemID
	}
	if otherID != krakenTentacleID {
		return
	}
	e.Handled = true
	p := e.Player
	warning := "<col=7f0000>Warning!</col><br>The tentacle will gradually consume your whip and destroy it. You<br>" +
		"won't be able to get the whip out again.<br>The combined item is not tradeable."
	if dm := p.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, warning)).
			Add(game.NewActionDialogue(1, actionFunc(func() {
				if s.api == nil {
					return
				}
				s.api.SendMultiChatboxPrompt(p, "Are you sure you wish to do this?",
					"Yes, let the tentacle consume the whip.",
					plugins.PromptCallback(func(*game.Player, int, string) {
						inv := p.Inventory()
						if inv == nil || whipSlot >= len(inv.Items()) || tentSlot >= len(inv.Items()) ||
							inv.Items()[whipSlot].ID() != abyssalWhipID ||
							inv.Items()[tentSlot].ID() != krakenTentacleID {
							return
						}
						inv.DeleteAtSlot(tentSlot, 1, false)
						setSlotID(p, whipSlot, abyssalTentacleID)
						p.PerformAnimation(713, 0)
						game.SendSoundEffect(p, 2320, 1, 0, 255)
					}),
					"No, I'll keep my whip.",
					plugins.PromptCallback(func(*game.Player, int, string) {}))
			}))))
	}
}

func (s *shared) dissolveTentacle(e *plugins.PluginItemActionEvent) bool {
	if e.ItemID != abyssalTentacleID {
		return false
	}
	// Upstream refuses the equipment-tab click.
	if e.InterfaceID == game.EquipmentInventoryInterfaceID {
		return false
	}
	p, slot := e.Player, e.Slot
	if s.api == nil {
		return true
	}
	s.api.SendMultiChatboxPrompt(p, "This will dissolve your whip immediately. The whip will be permanently lost.",
		"Yes, dissolve the whip.",
		plugins.PromptCallback(func(*game.Player, int, string) {
			if inv := p.Inventory(); inv != nil && slot < len(inv.Items()) &&
				inv.Items()[slot].ID() == abyssalTentacleID {
				setSlotID(p, slot, krakenTentacleID)
			}
		}),
		"No, keep it.",
		plugins.PromptCallback(func(*game.Player, int, string) {}))
	return true
}

func checkTentacle(e *plugins.PluginItemActionEvent) bool {
	p := e.Player
	charges := tentacleMaxCharge
	if inv := p.Inventory(); inv != nil && e.Slot >= 0 && e.Slot < len(inv.Items()) &&
		inv.Items()[e.Slot].ID() == e.ItemID {
		charges = tentacleCharges(inv.Items()[e.Slot])
	} else if weapon, ok := wieldedTentacle(p); ok {
		charges = tentacleCharges(weapon)
	}
	p.SendMessage("Your abyssal tentacle can perform " + commaNumber(charges) + " more attacks.")
	return true
}

func commaNumber(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	return s + "," + strings.Join(parts, ",")
}

// tentacleHitDamage spends a charge per melee swing
// (attack-started has no Go producer; hit construction is
// the nearest seam — deviation named in plan).
func (s *shared) tentacleHitDamage(e *plugins.CombatHitDamageEvent) {
	if e == nil || e.Attacker == nil || e.CombatType != plugins.CombatTypeMelee {
		return
	}
	p := e.Attacker.AsPlayer()
	if p == nil {
		return
	}
	weapon, ok := wieldedTentacle(p)
	if !ok {
		return
	}
	consume := map[string]any{"player": p, "itemId": weapon.ID(), "skip": false}
	s.emitEvent("combat:melee-charge", consume)
	s.emitEvent("combat:consume-charge", consume)
	if consume["skip"] == true {
		return
	}
	left := tentacleCharges(weapon) - 1
	if left < 0 {
		left = 0
	}
	weapon2 := weapon
	setTentacleCharges(&weapon2, left)
	p.Equipment().SetItem(game.WeaponSlot, weapon2)
	if left == 0 {
		s.spent[p] = true
	}
}

func (s *shared) tentacleHitResolved(e *plugins.CombatHitResolvedEvent) {
	if e == nil || e.Attacker == nil || e.Target == nil {
		return
	}
	p := e.Attacker.AsPlayer()
	if p == nil {
		return
	}
	hit, _ := e.Hit.(*game.PendingHit)
	// Degrade after the last-charge swing resolves.
	if s.spent[p] {
		delete(s.spent, p)
		if weapon, ok := wieldedTentacle(p); ok && tentacleCharges(weapon) == 0 {
			ornamented := weapon.ID() == tentacleOrID
			weapon.SetID(krakenTentacleID)
			weapon.SetMetaValue(tentacleMetaKey, nil)
			p.Equipment().SetItem(game.WeaponSlot, weapon)
			p.Equipment().RefreshItems()
			if ornamented && p.Inventory() != nil {
				p.Inventory().Adds(ornamentKitID, 1)
			}
			s.emitEvent("equipment:changed", map[string]any{"player": p})
		}
	}
	if hit == nil || hit.CombatType() != game.CombatTypeMelee || !hit.IsAccurate() ||
		hit.TotalDamage() <= 0 {
		return
	}
	if _, ok := wieldedTentacle(p); !ok {
		return
	}
	if s.rand() < 0.25 {
		game.PoisonEntity(e.Target, 20, 1)
	}
}

var AbyssalTentaclePlugin = plugins.Plugin{
	Name:        "AbyssalTentacle",
	Description: "Abyssal tentacle: 25% chance to poison on hit, 10,000 charges, one used per attack, plus Check, Dissolve and whip-plus-tentacle combining.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnItemOnItem(instance.combineTentacle, unnoted())
		api.OnItemActionNamed("Abyssal tentacle", map[string]plugins.ItemActionHandler{
			"Check": checkTentacle, "Dissolve": instance.dissolveTentacle}, nil)
		api.OnItemActionNamed("Abyssal tentacle (or)", map[string]plugins.ItemActionHandler{
			"Check": checkTentacle}, nil)
		api.OnCombatHitDamage(instance.tentacleHitDamage)
		api.OnCombatHitResolved(instance.tentacleHitResolved)
	},
}

// ---- Saradomin sword special ----

const saradominSwordID = 11838

var saraOnce sync.Once

func (s *shared) saraHitResolved(e *plugins.CombatHitResolvedEvent) {
	if e == nil || e.Attacker == nil || e.Target == nil {
		return
	}
	p := e.Attacker.AsPlayer()
	if p == nil || p.Equipment() == nil ||
		p.Equipment().ItemAt(game.WeaponSlot).ID() != saradominSwordID {
		return
	}
	hit, _ := e.Hit.(*game.PendingHit)
	if hit == nil || !hit.IsAccurate() || !hit.HandleAfterHitEffects() {
		return
	}
	// Only on the special swing: the special is active while
	// its traits apply; approximate via combat special state.
	if combat := p.GetCombat(); combat == nil || combat.GetCombatSpecial() == nil ||
		combat.GetCombatSpecial().ID != "saradomin_sword" {
		return
	}
	e.Target.PerformGraphic(1195, 0, 0)
	damage := 1 + int(s.rand()*16)
	if e.Target.AsPlayer() != nil && game.PrayerActive(e.Target, game.PrayerProtectFromMagic) {
		damage = 0
	}
	second := game.NewPendingHitConfig(e.Attacker, e.Target, game.MagicMethod,
		game.PendingHitConfig{Delay: 1, RollAccuracy: boolPtr(false),
			HandleAfterHitEffects: boolPtr(false), Damage: &damage})
	game.AddPendingHit(second)
	if damage > 0 && p.Skills() != nil {
		p.Skills().AddExperience(game.SkillMagic, damage*2)
		p.Skills().AddExperience(game.SkillHitpoints, damage*4/3)
	}
}

func boolPtr(b bool) *bool { return &b }

var SaradominSwordPlugin = plugins.Plugin{
	Name:        "SaradominSword",
	Description: "Saradomin's Lightning special attack (part of upstream SpecialAttacks; census in PHASE113_PLAN.md).",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerAll(api)
		saraOnce.Do(func() {
			strength, accuracy := 1.1, 1.0
			slash := 1
			hitCount := 1
			roll := game.CombatTypeMelee
			damageMult := 1.1
			game.RegisterCombatSpecial(&game.CombatSpecial{
				ID:                 "saradomin_sword",
				ItemIDs:            []int{saradominSwordID},
				DrainAmount:        100,
				StrengthMultiplier: &strength,
				AccuracyMultiplier: &accuracy,
				Traits: &game.WeaponSpecialTraits{
					HitCount:               &hitCount,
					AccuracyMultiplier:     &accuracy,
					DamageMultiplier:       &damageMult,
					RollAttackType:         &roll,
					MeleeDefenceBonusIndex: &slash,
				},
			})
		})
		api.OnCombatHitResolved(instance.saraHitResolved)
	},
}
