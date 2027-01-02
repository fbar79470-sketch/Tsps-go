package smallbatch

// Phase 190 items: RingOfSuffering, Salamanders,
// SerpentineHelm, RingOfEndurance, AmuletOfBloodFury,
// GiantEggSac. See batch190.go header for named gaps.

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- RingOfSuffering ------------------------------------------------------

const (
	sufferingMaxCharges190   = 100000
	sufferingPerRecoil190    = 40
	sufferingMeta190         = "ring-of-suffering:charges"
	sufferingLegacyMeta190   = "ring-of-suffering"
	sufferingDisabledAttr190 = "ring-of-suffering:recoil-disabled"
)

// recoil ring id -> base ring id.
var sufferingBase190 = map[int]int{
	20655: 19550, // (r) -> plain
	20657: 19710, // (ri) -> (i)
	25248: 25246,
	26762: 26761,
}

var sufferingRecoil190 = func() map[int]int {
	out := map[int]int{}
	for recoil, base := range sufferingBase190 {
		out[base] = recoil
	}
	return out
}()

func sufferingCharges190(item game.Item) int {
	charges, ok := metaInt188(item, sufferingMeta190)
	if !ok {
		charges, _ = metaInt188(item, sufferingLegacyMeta190)
	}
	if charges < 0 {
		charges = 0
	}
	if charges > sufferingMaxCharges190 {
		charges = sufferingMaxCharges190
	}
	return charges
}

func sufferingSetCharges190(item *game.Item, charges int) {
	setMetaInt188(item, sufferingMeta190, charges)
	item.SetMetaValue(sufferingLegacyMeta190, nil)
}

var RingOfSufferingPlugin = plugins.Plugin{
	Name:        "RingOfSuffering",
	Description: "Handles the ring of suffering's recoil effect by reusing the shared recoil handling.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfSuffering", api)
		api.PersistAttribute(sufferingDisabledAttr190, false)
		api.OnCombatHitResolved(sufferingHit190)
		for _, name := range []string{"Ring of suffering (r)", "Ring of suffering (ri)"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Check":           sufferingCheck190,
				"Recoil settings": sufferingSettings190,
				"Recoil Settings": sufferingSettings190,
				"Discharge":       sufferingDischarge190,
			}, nil)
		}
		for _, name := range []string{
			"Ring of suffering", "Ring of suffering (i)",
			"Ring of suffering (r)", "Ring of suffering (ri)",
		} {
			api.OnItemOnItemNamed("Ring of recoil", name, sufferingCharge190, nil)
		}
	},
}

func sufferingHit190(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Target.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || hit.TotalDamage() <= 0 || p.Equipment() == nil {
		return
	}
	ring := p.Equipment().ItemAt(game.RingSlot)
	if _, ok := sufferingBase190[ring.ID()]; !ok {
		return
	}
	if disabled, _ := p.GetAttribute(sufferingDisabledAttr190).(bool); disabled {
		return
	}
	if !game.CanReceiveRecoil(event.Attacker) {
		return
	}
	recoil := hit.TotalDamage()/10 + 1
	if charges := sufferingCharges190(ring); recoil > charges {
		recoil = charges
	}
	if recoil <= 0 {
		return
	}
	dmg := game.NewHitDamage(recoil, game.HitMaskRed).
		MarkReflected().SetOrigin(game.HitDamageOriginRecoil).SetSource(&p.Mobile)
	if combat := event.Attacker.GetCombat(); combat != nil && combat.HitQueue() != nil {
		combat.HitQueue().AddPendingDamage([]*game.HitDamage{dmg})
	}
	left := sufferingCharges190(ring) - recoil
	if left > 0 {
		sufferingSetCharges190(&ring, left)
	} else {
		ring.SetID(sufferingBase190[ring.ID()])
		ring.SetMetaValue(sufferingMeta190, nil)
		ring.SetMetaValue(sufferingLegacyMeta190, nil)
		p.SendMessage("Your ring of suffering has run out of charges.")
	}
	p.Equipment().SetItem(game.RingSlot, ring)
	refresh188(p)
}

func sufferingCheck190(event *plugins.PluginItemActionEvent) bool {
	_, _, item := pendantLocate189(event.Player, event)
	state := "enabled"
	if disabled, _ := event.Player.GetAttribute(sufferingDisabledAttr190).(bool); disabled {
		state = "disabled"
	}
	event.Player.SendMessage(fmt.Sprintf(
		"Your ring currently has %s recoil charges remaining. The recoil effect is currently %s.",
		comma189(sufferingCharges190(item)), state))
	return true
}

func sufferingSettings190(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	container, slot, item := pendantLocate189(p, event)
	if container == "" {
		return false
	}
	option := game.NewOptionDialogue(0, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
			sender.SendInterfaceRemoval()
		}
		switch chosen {
		case 1:
			disabled, _ := p.GetAttribute(sufferingDisabledAttr190).(bool)
			p.SetAttribute(sufferingDisabledAttr190, !disabled)
			if disabled {
				p.SendMessage("You enable the recoil effect of your ring.")
			} else {
				p.SendMessage("You disable the recoil effect of your ring.")
			}
		case 2:
			current := item
			if base, ok := sufferingBase190[current.ID()]; ok {
				current.SetID(base)
			}
			current.SetMetaValue(sufferingMeta190, nil)
			current.SetMetaValue(sufferingLegacyMeta190, nil)
			pendantWrite189(p, container, slot, current)
			p.SendMessage("You discharge the ring of suffering; the stored rings are lost.")
		}
	}}, "Toggle recoil effect", "Discard recoil charges", "Cancel")
	option.SetTitle("Select an option")
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(option))
	}
	return true
}

func sufferingDischarge190(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	container, slot, item := pendantLocate189(p, event)
	if container == "" {
		return false
	}
	if base, ok := sufferingBase190[item.ID()]; ok {
		item.SetID(base)
	}
	item.SetMetaValue(sufferingMeta190, nil)
	item.SetMetaValue(sufferingLegacyMeta190, nil)
	pendantWrite189(p, container, slot, item)
	p.SendMessage("You discharge the ring of suffering; the stored rings are lost.")
	return true
}

func sufferingCharge190(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	// The recoil ring may be either side; the suffering
	// ring is the other.
	var ring game.Item
	var ringSlot int
	consumedID := ringOfRecoilID
	switch {
	case event.UsedItemID == ringOfRecoilID:
		ring, ringSlot = event.UsedWithItem, event.UsedWithItemSlot
	case event.UsedWithItemID == ringOfRecoilID:
		ring, ringSlot = event.UsedItem, event.UsedItemSlot
	default:
		return false
	}
	if _, ok := sufferingBase190[ring.ID()]; !ok {
		if _, ok := sufferingRecoil190[ring.ID()]; !ok {
			return false
		}
	}
	event.Handled = true
	if sufferingMaxCharges190-sufferingCharges190(ring) < sufferingPerRecoil190 {
		p.SendMessage("Your ring of suffering cannot hold any more charges.")
		return true
	}
	held := p.Inventory().GetAmount(consumedID)
	if held > 1 {
		enteredAmount188(p, "How many rings do you wish to use?", func(count int) {
			sufferingLoad190(p, ringSlot, consumedID, count)
		})
		return true
	}
	sufferingLoad190(p, ringSlot, consumedID, 1)
	return true
}

func sufferingLoad190(p *game.Player, ringSlot, consumedID, wanted int) {
	if p.Inventory() == nil {
		return
	}
	ring := p.Inventory().ItemAt(ringSlot)
	if _, ok := sufferingBase190[ring.ID()]; !ok {
		if _, ok := sufferingRecoil190[ring.ID()]; !ok {
			return
		}
	}
	held := p.Inventory().GetAmount(consumedID)
	count := min(wanted, held,
		(sufferingMaxCharges190-sufferingCharges190(ring))/sufferingPerRecoil190)
	if count < 1 {
		return
	}
	p.Inventory().DeleteNumber(consumedID, count)
	p.SetAttribute(game.RecoilDamageAttribute, 0)
	ring = p.Inventory().ItemAt(ringSlot)
	if recoil, ok := sufferingRecoil190[ring.ID()]; ok {
		ring.SetID(recoil)
	}
	sufferingSetCharges190(&ring, sufferingCharges190(ring)+count*sufferingPerRecoil190)
	p.Inventory().SetItem(ringSlot, ring)
	refresh188(p)
	word := "rings"
	if count == 1 {
		word = "ring"
	}
	p.SendMessage(fmt.Sprintf(
		"You load your ring with %s %s of recoil. It now has %s recoil charges.",
		comma189(count), word, comma189(sufferingCharges190(ring))))
}

// --- Salamanders ----------------------------------------------------------

var salamanderBonus190 = map[int]int{
	10149: 56,  // swamp lizard
	10146: 59,  // orange
	10147: 77,  // red
	10148: 92,  // black
	28834: 104, // tecu
}

var salamanderTars190 = map[int]bool{
	10142: true, 10143: true, 10144: true, 10145: true, 28837: true,
}

func salamanderBlazeMax190(magicLevel, bonus int) int {
	return int(0.5 + float64(magicLevel*(64+bonus))/640)
}

func salamanderHasTar190(p *game.Player, silent bool) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	ammo := p.Equipment().ItemAt(game.AmmunitionSlot)
	if ammo.Amount() > 0 && salamanderTars190[ammo.ID()] {
		return true
	}
	if !silent {
		p.SendMessage("Your salamander needs its matching herb tar.")
	}
	return false
}

func salamanderFlame190(attacker *game.Mobile, sound int) {
	attacker.PerformGraphicInSlot(1, 952, 104, 0)
	game.SendSound(attacker, game.NewSound(sound, 1, 0, 1))
}

func salamanderDecrement190(p *game.Player, _ game.Location, amount int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	if _, ok := salamanderBonus190[wornID(p, game.WeaponSlot)]; !ok {
		return false
	}
	tar := p.Equipment().ItemAt(game.AmmunitionSlot)
	if !salamanderTars190[tar.ID()] {
		return false
	}
	tar.DecrementAmountBy(min(tar.Amount(), amount))
	if tar.Amount() <= 0 {
		p.SendMessage("You have run out of ammunition!")
		p.Equipment().SetItem(game.AmmunitionSlot, game.NewItem(-1, 0))
	} else {
		p.Equipment().SetItem(game.AmmunitionSlot, tar)
	}
	p.Equipment().RefreshItems()
	return true
}

type salamanderScorch190 struct{ game.CombatMethod }

func (m salamanderScorch190) CanAttack(attacker, _ *game.Mobile) bool {
	return salamanderHasTar190(attacker.AsPlayer(), false)
}
func (m salamanderScorch190) CanPursue(attacker, _ *game.Mobile) bool {
	return salamanderHasTar190(attacker.AsPlayer(), true)
}
func (m salamanderScorch190) Start(attacker, target *game.Mobile) {
	attacker.PerformAnimation(attacker.GetAttackAnim(target), 0)
	salamanderFlame190(attacker, 738)
	salamanderDecrement190(attacker.AsPlayer(), target.Location(), 1)
}

type salamanderFlare190 struct{ game.CombatMethod }

func (m salamanderFlare190) Start(attacker, target *game.Mobile) {
	salamanderFlame190(attacker, 736)
	salamanderDecrement190(attacker.AsPlayer(), target.Location(), 1)
}
func (m salamanderFlare190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	return []*game.PendingHit{game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: 0})}
}

type salamanderBlazeSpell190 struct{ player *game.Player }

func (s salamanderBlazeSpell190) SpellID() int { return wornID(s.player, game.WeaponSlot) }
func (s salamanderBlazeSpell190) MaximumHit() int {
	bonus := salamanderBonus190[wornID(s.player, game.WeaponSlot)]
	level := 1
	if s.player.Skills() != nil {
		level = s.player.Skills().CurrentLevel(game.SkillMagic)
	}
	return salamanderBlazeMax190(level, bonus)
}
func (s salamanderBlazeSpell190) BaseExperience() int   { return 0 }
func (s salamanderBlazeSpell190) SplashExperience() int { return 0 }
func (s salamanderBlazeSpell190) AttackSpeed() int      { return 0 }
func (s salamanderBlazeSpell190) HitDelay() int         { return 0 }
func (s salamanderBlazeSpell190) CanCast(*game.Player, bool) bool {
	return true
}
func (s salamanderBlazeSpell190) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s salamanderBlazeSpell190) StartCast(*game.Mobile, *game.Mobile) {}
func (s salamanderBlazeSpell190) FinishCast(*game.Mobile, *game.Mobile, bool, int) {
}
func (s salamanderBlazeSpell190) SpellRadius() int { return 0 }

type salamanderBlaze190 struct{ game.CombatMethod }

func (m salamanderBlaze190) CanAttack(attacker, _ *game.Mobile) bool {
	p := attacker.AsPlayer()
	if p == nil {
		return false
	}
	if _, ok := salamanderBonus190[wornID(p, game.WeaponSlot)]; !ok ||
		!salamanderHasTar190(p, false) {
		return false
	}
	p.GetCombat().SetCastSpell(salamanderBlazeSpell190{p})
	return true
}
func (m salamanderBlaze190) CanPursue(attacker, _ *game.Mobile) bool {
	_, ok := salamanderBonus190[wornID(attacker.AsPlayer(), game.WeaponSlot)]
	return ok
}
func (m salamanderBlaze190) Start(attacker, target *game.Mobile) {
	m.CombatMethod.Start(attacker, target)
	salamanderFlame190(attacker, 740)
	salamanderDecrement190(attacker.AsPlayer(), target.Location(), 1)
}
func (m salamanderBlaze190) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	hit := game.NewPendingHitConfig(attacker, target, m,
		game.PendingHitConfig{Delay: 0})
	hit.SetSpell(salamanderBlazeSpell190{attacker.AsPlayer()})
	return []*game.PendingHit{hit}
}
func (m salamanderBlaze190) AttackDistance(*game.Mobile) int { return 1 }
func (m salamanderBlaze190) SplitsDefensiveMagicExperience() bool {
	return false
}
func (m salamanderBlaze190) Finished(attacker, _ *game.Mobile) {
	if p := attacker.AsPlayer(); p != nil && p.GetCombat() != nil {
		p.GetCombat().SetCastSpell(nil)
	}
}

var salamanderOnce190 sync.Once

var SalamandersPlugin = plugins.Plugin{
	Name:        "Salamanders",
	Description: "Adds the salamander weapons, whose Scorch, Flare and Blaze styles burn one tar per attack and give Blaze a magic maximum hit by creature.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Salamanders", api)
		salamanderOnce190.Do(func() {
			game.RegisterCombatMethodResolver(func(attacker *game.Player) game.CombatMethod {
				if attacker == nil || attacker.GetCombat() == nil {
					return nil
				}
				if _, ok := salamanderBonus190[wornID(attacker, game.WeaponSlot)]; !ok {
					return nil
				}
				switch attacker.GetCombat().FightType().BonusType {
				case game.BonusAttackSlash:
					return salamanderScorch190{game.MeleeMethod}
				case game.BonusAttackMagic:
					return salamanderBlaze190{game.MagicMethod}
				default:
					return salamanderFlare190{game.RangedMethod}
				}
			})
			game.RegisterRangedAmmoHandler(
				func(p *game.Player, _ int, silent bool) *bool {
					if _, ok := salamanderBonus190[wornID(p, game.WeaponSlot)]; !ok {
						return nil
					}
					has := salamanderHasTar190(p, silent)
					return &has
				},
				salamanderDecrement190)
		})
		api.OnPlayerDeathItemDrop(func(event *plugins.PlayerDeathItemDropEvent) {
			if event == nil || event.Kept || !event.ShouldDropItems {
				return
			}
			if _, ok := salamanderBonus190[event.Item.ID()]; ok {
				event.Handled = true
			}
		})
	},
}

// --- SerpentineHelm -------------------------------------------------------

const (
	serpentineMax190      = 11000
	serpentineCharge190   = 10
	serpentineTicks190    = 90
	serpentineMeta190     = "serpentine-helm"
	serpentineTickAttr190 = "serpentine:combat-charge-tick"
	zulrahScalesID190     = 12934
)

// charged id -> uncharged id.
var serpentineEmpty190 = map[int]int{
	12931: 12929, 15317: 12929,
	13197: 13196, 15318: 13196,
	13199: 13198, 15319: 13198,
}

var serpentineCharged190 = map[int]int{
	12929: 12931, 13196: 13197, 13198: 13199,
}

func serpentineCharges190(item game.Item) int {
	charges, _ := metaInt188(item, serpentineMeta190)
	return min(max(charges, 0), serpentineMax190)
}

func serpentineWorn190(p *game.Player) (game.Item, bool) {
	if p == nil || p.Equipment() == nil {
		return game.Item{}, false
	}
	helm := p.Equipment().ItemAt(game.HeadSlot)
	_, ok := serpentineEmpty190[helm.ID()]
	return helm, ok
}

var SerpentineHelmPlugin = plugins.Plugin{
	Name:        "SerpentineHelm",
	Description: "Charges the serpentine helm with Zulrah's scales for poison and venom immunity and a chance to envenom targets, spending scales in combat.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SerpentineHelm", api)
		api.PersistAttribute(serpentineTickAttr190, nil)
		for _, name := range []string{"Serpentine helm", "Tanzanite helm", "Magma helm"} {
			api.OnItemActionNamed(name, map[string]plugins.ItemActionHandler{
				"Check":    serpentineCheck190,
				"Uncharge": serpentineUncharge190,
			}, nil)
			api.OnItemOnItemNamed("Zulrah's scales", name, serpentineChargeHelm190, nil)
			api.OnItemOnItemNamed("Zulrah's scales", name+" (uncharged)",
				serpentineChargeHelm190, nil)
		}
		api.OnCombatHitResolved(serpentineHit190)
		api.OnCustomEvent("serpentine-helm:protection", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				p, _ := req["player"].(*game.Player)
				req["active"] = serpentineProtection217(p)
			}
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event.Player != nil && !event.Player.IsPlayerBot() {
				serpentineUpkeep190(event.Player)
			}
		})
	},
}

func serpentineUpkeep190(p *game.Player) {
	helm, worn := serpentineWorn190(p)
	if !worn {
		p.SetAttribute(serpentineTickAttr190, nil)
		return
	}
	// Phase 217: player immunity lives on the poison
	// clock, not the NPC immunity timer, and only a
	// charged helm protects.
	serpentineProtect217(p)
	inCombat := p.GetCombat() != nil &&
		(p.GetCombat().Target() != nil || p.GetCombat().Attacker() != nil)
	if !inCombat {
		p.SetAttribute(serpentineTickAttr190, nil)
		return
	}
	cycle := cycle190("SerpentineHelm")
	chargedAt := int64(attrNumber(p.GetAttribute(serpentineTickAttr190)))
	if chargedAt > 0 && cycle-chargedAt < serpentineTicks190 {
		return
	}
	left := serpentineCharges190(helm) - serpentineCharge190
	if left <= 0 {
		helm.SetID(serpentineEmpty190[helm.ID()])
		helm.SetMetaValue(serpentineMeta190, nil)
		p.Equipment().SetItem(game.HeadSlot, helm)
		refresh188(p)
		p.SendMessage("Your serpentine helm has run out of scales.")
	} else {
		setMetaInt188(&helm, serpentineMeta190, left)
		p.Equipment().SetItem(game.HeadSlot, helm)
	}
	p.SetAttribute(serpentineTickAttr190, int(cycle))
}

var serpentineGuaranteed190 = map[string]bool{
	"toxic blowpipe": true, "toxic staff of the dead": true,
	"trident of the swamp": true, "trident of the swamp (e)": true,
	"trident of the swamp (o)": true, "trident of the swamp (e) (o)": true,
}

func serpentineVenomChance190(p *game.Player, hit *game.PendingHit) float64 {
	weaponID := wornID(p, game.WeaponSlot)
	name := strings.ToLower(itemName189(p, weaponID))
	if serpentineGuaranteed190[name] {
		return 1
	}
	switch hit.CombatType() {
	case game.CombatTypeRanged:
		shotID := weaponID
		if shot := hit.FiredRangedShot(); shot != nil && shot.Projectile != nil {
			shotID = shot.Projectile.ID()
		}
		shotName := strings.ToLower(itemName189(p, shotID))
		if strings.HasSuffix(shotName, "(p)") ||
			strings.HasSuffix(shotName, "(p+)") ||
			strings.HasSuffix(shotName, "(p++)") {
			return 0.5
		}
		return 0
	case game.CombatTypeMelee:
		if name == "noxious halberd" {
			return 0.25
		}
		if name == "abyssal tentacle" || name == "abyssal tentacle (or)" ||
			strings.HasSuffix(name, "(p)") || strings.HasSuffix(name, "(p+)") ||
			strings.HasSuffix(name, "(p++)") {
			return 0.5
		}
		return 1.0 / 6
	}
	return 0
}

func serpentineHit190(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	hit, _ := event.Hit.(*game.PendingHit)
	if p == nil || hit == nil || !hit.IsAccurate() || hit.TotalDamage() <= 0 {
		return
	}
	if _, worn := serpentineWorn190(p); !worn {
		return
	}
	if event.Target.AsNPC() == nil || event.Target.IsVenomed() {
		return
	}
	if randFloat190() >= serpentineVenomChance190(p, hit) {
		return
	}
	game.PoisonEntity(event.Target, 6, 2)
}

func serpentineCheck190(event *plugins.PluginItemActionEvent) bool {
	_, _, item := pendantLocate189(event.Player, event)
	event.Player.SendMessage(fmt.Sprintf(
		"Your serpentine helm has %s scales left.",
		comma189(serpentineCharges190(item))))
	return true
}

func serpentineChargeHelm190(event *plugins.PluginItemOnItemEvent) bool {
	p := event.Player
	var helm game.Item
	var slot int
	switch {
	case event.UsedWithItemID == zulrahScalesID190:
		helm, slot = event.UsedItem, event.UsedItemSlot
	case event.UsedItemID == zulrahScalesID190:
		helm, slot = event.UsedWithItem, event.UsedWithItemSlot
	default:
		return false
	}
	if _, ok := serpentineEmpty190[helm.ID()]; !ok {
		if _, ok := serpentineCharged190[helm.ID()]; !ok {
			return false
		}
	}
	event.Handled = true
	available := p.Inventory().GetAmount(zulrahScalesID190)
	room := serpentineMax190 - serpentineCharges190(helm)
	if available <= 0 || room <= 0 {
		p.SendMessage("Your serpentine helm cannot hold any more scales.")
		return true
	}
	used := min(available, room)
	p.Inventory().DeleteNumber(zulrahScalesID190, used)
	helm = p.Inventory().ItemAt(slot)
	if charged, ok := serpentineCharged190[helm.ID()]; ok {
		helm.SetID(charged)
	}
	total := serpentineCharges190(helm) + used
	setMetaInt188(&helm, serpentineMeta190, total)
	p.Inventory().SetItem(slot, helm)
	refresh188(p)
	p.SendMessage(fmt.Sprintf("Scales: <col=007f00>%s (%.1f%%)</col>",
		comma189(total), 100*float64(total)/serpentineMax190))
	return true
}

func serpentineUncharge190(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	container, slot, item := pendantLocate189(p, event)
	left := serpentineCharges190(item)
	if left <= 0 {
		p.SendMessage("Your serpentine helm has no scales to remove.")
		return true
	}
	if p.Inventory().GetAddableAmount(game.NewItem(zulrahScalesID190, left)) < left {
		p.SendMessage("You need a free inventory slot to uncharge your serpentine helm.")
		return true
	}
	if empty, ok := serpentineEmpty190[item.ID()]; ok {
		item.SetID(empty)
	}
	item.SetMetaValue(serpentineMeta190, nil)
	pendantWrite189(p, container, slot, item)
	p.Inventory().AddItem(game.NewItem(zulrahScalesID190, left))
	refresh188(p)
	p.SendMessage(fmt.Sprintf("You remove %d scales from your serpentine helm.", left))
	return true
}

// --- RingOfEndurance ------------------------------------------------------

const (
	enduranceMax190         = 1000
	endurancePassive190     = 500
	enduranceMeta190        = "ring-of-endurance"
	enduranceDoubledAttr    = "ring-of-endurance:doubled"
	enduranceDoubledMeta    = "ring-of-endurance:doubled"
	staminaEndAttr190       = "potions:stamina:end"
	enduranceUncharged190   = 24735
	enduranceUncharged2_190 = 24844
)

var enduranceCharged190 = map[int]bool{24736: true, 24737: true}

var enduranceByPotion190 = map[int]int{
	12625: 4, 12627: 3, 12629: 2, 12631: 1,
	12633: 2, 12635: 1,
	31638: 8, 31641: 6, 31644: 4, 31647: 2,
}

var enduranceDoublings190 int

func enduranceCharges190(item game.Item) int {
	charges, _ := metaInt188(item, enduranceMeta190)
	return min(max(charges, 0), enduranceMax190)
}

func enduranceWorn190(p *game.Player) (game.Item, bool) {
	if p == nil || p.Equipment() == nil {
		return game.Item{}, false
	}
	ring := p.Equipment().ItemAt(game.RingSlot)
	return ring, enduranceCharged190[ring.ID()]
}

func enduranceStaminaActive190(p *game.Player) bool {
	endsAt := int64(attrNumber(p.GetAttribute(staminaEndAttr190)))
	return endsAt > time.Now().UnixMilli()
}

var RingOfEndurancePlugin = plugins.Plugin{
	Name:        "RingOfEndurance",
	Description: "Charges the ring of endurance with stamina potions, doubles a worn ring's stamina doses and cuts run-energy drain at 500 or more charges.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RingOfEndurance", api)
		api.PersistAttribute(enduranceDoubledAttr)
		api.OnCustomEvent("potions:stamina-effect", enduranceDouble190)
		api.OnCustomEvent("equipment:changed", func(payload any) {
			if event, ok := payload.(*game.EquipmentChangedEvent); ok && event != nil {
				enduranceHalve190(event.Player)
			}
		})
		api.RegisterRunEnergyDrainModifier(enduranceDrain190)
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event == nil || !enduranceCharged190[event.ItemID] {
				return
			}
			switch strings.ToLower(event.Option) {
			case "check":
				event.Handled = true
				_, _, item := pendantLocate189(event.Player, event)
				event.Player.SendMessage(fmt.Sprintf(
					"Your Ring of endurance is charged with %s charges.",
					comma189(enduranceCharges190(item))))
			case "uncharge":
				event.Handled = enduranceUncharge190(event)
			}
		})
		api.OnItemOnItem(enduranceCharge190, &plugins.ItemUseFilter{})
	},
}

func enduranceDrain190(p *game.Player, amount float64) float64 {
	if p == nil || enduranceStaminaActive190(p) {
		return amount
	}
	ring, worn := enduranceWorn190(p)
	if worn && enduranceCharges190(ring) >= endurancePassive190 {
		return float64(int(amount * 85 / 100))
	}
	return amount
}

func enduranceClearToken190(p *game.Player, token string) {
	if p.Inventory() != nil {
		for slot, item := range p.Inventory().Items() {
			if raw, ok := item.GetMetaValue(enduranceDoubledMeta); ok &&
				string(raw) == fmt.Sprintf("%q", token) {
				item.SetMetaValue(enduranceDoubledMeta, nil)
				p.Inventory().SetItem(slot, item)
			}
		}
	}
	if p.Equipment() != nil {
		for slot, item := range p.Equipment().Items() {
			if raw, ok := item.GetMetaValue(enduranceDoubledMeta); ok &&
				string(raw) == fmt.Sprintf("%q", token) {
				item.SetMetaValue(enduranceDoubledMeta, nil)
				p.Equipment().SetItem(slot, item)
			}
		}
	}
}

func enduranceDouble190(payload any) {
	request, ok := payload.(*consumables.PotionsStaminaEffectRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	p := request.Player
	ring, worn := enduranceWorn190(p)
	if !worn || !request.RingDoubles {
		if previous, _ := p.GetAttribute(enduranceDoubledAttr).(string); previous != "" {
			enduranceClearToken190(p, previous)
		}
		p.SetAttribute(enduranceDoubledAttr, nil)
		return
	}
	enduranceDoublings190++
	token := fmt.Sprintf("%d:%d", time.Now().UnixMilli(), enduranceDoublings190)
	if previous, _ := p.GetAttribute(enduranceDoubledAttr).(string); previous != "" {
		enduranceClearToken190(p, previous)
	}
	p.SetAttribute(enduranceDoubledAttr, token)
	raw := []byte(fmt.Sprintf("%q", token))
	ring.SetMetaValue(enduranceDoubledMeta, raw)
	request.Energy *= 2
	request.DurationMs *= 2
	p.SendMessage("Your Ring of endurance doubles the duration of your stamina potion's effect.")
	cost := request.Charges
	if cost <= 0 {
		cost = 1
	}
	left := enduranceCharges190(ring) - cost
	if left > 0 {
		setMetaInt188(&ring, enduranceMeta190, left)
	} else {
		ring.SetID(enduranceUncharged190)
		ring.SetMetaValue(enduranceMeta190, nil)
		p.SendMessage("Your ring of endurance has run out of charges.")
	}
	p.Equipment().SetItem(game.RingSlot, ring)
	refresh188(p)
}

func enduranceHalve190(p *game.Player) {
	if p == nil {
		return
	}
	token, _ := p.GetAttribute(enduranceDoubledAttr).(string)
	if token == "" {
		return
	}
	ring := p.Equipment().ItemAt(game.RingSlot)
	anyRing := enduranceCharged190[ring.ID()] ||
		ring.ID() == enduranceUncharged190 || ring.ID() == enduranceUncharged2_190
	if anyRing {
		if raw, ok := ring.GetMetaValue(enduranceDoubledMeta); ok &&
			string(raw) == fmt.Sprintf("%q", token) {
			return // the doubling ring is still worn
		}
	}
	p.SetAttribute(enduranceDoubledAttr, nil)
	enduranceClearToken190(p, token)
	endsAt := int64(attrNumber(p.GetAttribute(staminaEndAttr190)))
	now := time.Now().UnixMilli()
	if endsAt <= now {
		return
	}
	p.SetAttribute(staminaEndAttr190, int(now+(endsAt-now)/2))
}

func enduranceCharge190(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	var ring game.Item
	var slot, otherID int
	switch {
	case enduranceByPotion190[event.UsedItemID] > 0:
		ring, slot, otherID = event.UsedWithItem, event.UsedWithItemSlot, event.UsedItemID
	case enduranceByPotion190[event.UsedWithItemID] > 0:
		ring, slot, otherID = event.UsedItem, event.UsedItemSlot, event.UsedWithItemID
	default:
		return
	}
	if !enduranceCharged190[ring.ID()] &&
		ring.ID() != enduranceUncharged190 && ring.ID() != enduranceUncharged2_190 {
		return
	}
	room := enduranceMax190 - enduranceCharges190(ring)
	if room <= 0 {
		p.SendMessage("Your ring of endurance cannot hold any more charges.")
		event.Handled = true
		return
	}
	added := min(enduranceByPotion190[otherID], room)
	p.Inventory().DeleteNumber(otherID, 1)
	ring = p.Inventory().ItemAt(slot)
	if ring.ID() == enduranceUncharged190 || ring.ID() == enduranceUncharged2_190 {
		ring.SetID(24736)
	}
	total := enduranceCharges190(ring) + added
	setMetaInt188(&ring, enduranceMeta190, total)
	p.Inventory().SetItem(slot, ring)
	refresh188(p)
	word := "charges"
	if added == 1 {
		word = "charge"
	}
	p.SendMessage(fmt.Sprintf(
		"You load your Ring of endurance with %d %s. It now has %s charges.",
		added, word, comma189(total)))
	event.Handled = true
}

func enduranceUncharge190(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	container, slot, item := pendantLocate189(p, event)
	if container == "" {
		return false
	}
	item.SetID(enduranceUncharged190)
	item.SetMetaValue(enduranceMeta190, nil)
	pendantWrite189(p, container, slot, item)
	p.SendMessage("You discharge your ring of endurance; the stamina is lost.")
	p.SendMessage("Your Ring of endurance is charged with 0 charges.")
	return true
}

// --- AmuletOfBloodFury ----------------------------------------------------

const (
	bloodFuryID190      = 24780
	amuletOfFuryID190   = 6585
	bloodShardID190     = 24777
	bloodFuryMeta190    = "blood-fury"
	bloodFuryPerShard   = 10000
	bloodFuryMax190     = 30000
	bloodFuryGraphic190 = 1542
)

func bloodFuryCharges190(item game.Item) int {
	if item.ID() != bloodFuryID190 {
		return 0
	}
	charges, ok := metaInt188(item, bloodFuryMeta190)
	if !ok {
		charges = bloodFuryPerShard
	}
	return min(max(charges, 0), bloodFuryMax190)
}

func bloodFurySet190(item *game.Item, charges int) {
	charges = min(max(charges, 0), bloodFuryMax190)
	if charges > 0 {
		item.SetID(bloodFuryID190)
		setMetaCharges188(item, bloodFuryMeta190, charges, 0, false)
	} else {
		item.SetID(amuletOfFuryID190)
		item.SetMetaValue(bloodFuryMeta190, nil)
	}
}

var bloodFuryChargedHits190 sync.Map // *game.HitDamage -> bool

var AmuletOfBloodFuryPlugin = plugins.Plugin{
	Name:        "AmuletOfBloodFury",
	Description: "Amulet of blood fury: made from a Blood shard and amulet of fury, 30,000 charges, heals from damage dealt with its proc graphic, counts down every 500 hits, with Check and Revert.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AmuletOfBloodFury", api)
		api.OnItemOnItemNamed("Blood shard", "Amulet of fury",
			func(event *plugins.PluginItemOnItemEvent) bool {
				bloodFuryCreate190(event, amuletOfFuryID190)
				return true
			}, nil)
		api.OnItemOnItemNamed("Blood shard", "Amulet of blood fury",
			func(event *plugins.PluginItemOnItemEvent) bool {
				bloodFuryCreate190(event, bloodFuryID190)
				return true
			}, nil)
		api.OnItemActionNamed("Amulet of blood fury",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					_, _, item := pendantLocate189(event.Player, event)
					event.Player.SendMessage(fmt.Sprintf(
						"Your Amulet of blood fury will work for %s more hits.",
						comma189(bloodFuryCharges190(item))))
					return true
				},
				"Revert": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					container, slot, item := pendantLocate189(p, event)
					bloodFurySet190(&item, 0)
					pendantWrite189(p, container, slot, item)
					p.SendMessage("You remove the blood magic from the amulet.")
					return true
				},
			}, nil)
		api.OnCustomEvent("item:fill-charges", func(payload any) {
			if req, ok := payload.(map[string]any); ok {
				if item, _ := req["item"].(*game.Item); item != nil &&
					item.ID() == bloodFuryID190 {
					bloodFurySet190(item, bloodFuryMax190)
					req["handled"] = true
				}
			}
		})
		api.OnPlayerDealtDamage(bloodFuryQueued190)
		api.OnCombatHitResolved(bloodFuryResolved190)
	},
}

func bloodFuryConfirm190(p *game.Player, title, yes, no string,
	accept func(), warnings []string, itemID int) {
	chain := game.NewDialogueChainBuilder()
	for i, warning := range warnings {
		chain.Add(game.NewDoubleItemStatementDialogue(
			i, itemID, bloodShardID190, warning))
	}
	chain.Add(game.NewOptionDialogue(len(warnings),
		recoilOptionAction{fn: func(chosen game.DialogueOption) {
			if manager := p.GetDialogueManager(); manager != nil {
				manager.Reset()
			}
			if chosen == 1 {
				accept()
			}
		}}, yes, no).SetTitle(title))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func bloodFurySlot190(event *plugins.PluginItemOnItemEvent, amuletID int) int {
	if event.UsedItemID == amuletID {
		return event.UsedItemSlot
	}
	return event.UsedWithItemSlot
}

func bloodFuryCreate190(event *plugins.PluginItemOnItemEvent, amuletID int) {
	p := event.Player
	slot := bloodFurySlot190(event, amuletID)
	valid := func() (game.Item, bool) {
		if p.Inventory() == nil || p.Inventory().GetAmount(bloodShardID190) <= 0 {
			return game.Item{}, false
		}
		item := p.Inventory().ItemAt(slot)
		return item, item.ID() == amuletID
	}
	item, ok := valid()
	if !ok {
		return
	}
	if amuletID == amuletOfFuryID190 {
		bloodFuryConfirm190(p, "Are you sure you wish to do this?",
			"Yes, combine the Blood shard with the Amulet of fury.",
			"No, I'll keep my Blood shard.",
			func() {
				item, ok := valid()
				if !ok {
					return
				}
				p.Inventory().DeleteNumber(bloodShardID190, 1)
				item = p.Inventory().ItemAt(slot)
				bloodFurySet190(&item, bloodFuryPerShard)
				p.Inventory().SetItem(slot, item)
				refresh188(p)
				dialogueBox188(p, game.NewItemStatementDialogue(0, bloodFuryID190,
					"You have successfully created an Amulet of blood fury."))
				instance.emit("AmuletOfBloodFury", "blood-fury:created",
					map[string]any{"player": p, "itemId": bloodFuryID190})
			},
			[]string{
				"<col=7f0000>Warning!</col> The Amulet of fury will consume your Blood shard to make the Amulet of blood fury and you won't be able to get it back.",
				"The Amulet of blood fury is untradeable.",
			}, amuletOfFuryID190)
		return
	}
	charges := bloodFuryCharges190(item)
	if charges >= bloodFuryMax190 {
		p.SendMessage("Your Amulet of blood fury is already at maximum capacity.")
		return
	}
	recharge := func() {
		item, ok := valid()
		if !ok {
			return
		}
		added := min(bloodFuryPerShard, bloodFuryMax190-charges)
		p.Inventory().DeleteNumber(bloodShardID190, 1)
		item = p.Inventory().ItemAt(slot)
		bloodFurySet190(&item, charges+added)
		p.Inventory().SetItem(slot, item)
		refresh188(p)
		dialogueBox188(p, game.NewItemStatementDialogue(0, bloodFuryID190,
			fmt.Sprintf("You have successfully added %s hits to your Amulet of blood fury. It will now work for %s more hits.",
				comma189(added), comma189(charges+added))))
	}
	bloodFuryConfirm190(p, "Use the Blood shard to add charges to the amulet?",
		"Yes, recharge my Amulet of blood fury.", "No, keep my Blood shard.",
		func() {
			if charges+bloodFuryPerShard > bloodFuryMax190 {
				bloodFuryConfirm190(p, "Recharge anyway?",
					"Yes, recharge my Amulet of blood fury.",
					"No, keep my Blood shard.", recharge,
					[]string{"<col=7f0000>Warning!</col> Your Amulet of blood fury is nearly at maximum capacity and will be capped at 30,000 hits."},
					bloodFuryID190)
			} else {
				recharge()
			}
		}, nil, amuletOfFuryID190)
}

func bloodFuryQueued190(event *plugins.PlayerDealtDamageEvent) {
	if event == nil || event.Player == nil {
		return
	}
	hit, _ := event.Hit.(*game.PendingHit)
	if hit == nil || hit.CombatType() != game.CombatTypeMelee {
		return
	}
	p := event.Player
	if p.Equipment() == nil {
		return
	}
	amulet := p.Equipment().ItemAt(game.AmuletSlot)
	if amulet.ID() != bloodFuryID190 {
		return
	}
	starting := bloodFuryCharges190(amulet)
	charges := starting
	shown := false
	for _, splat := range hit.Hits() {
		if splat.Damage() <= 0 || charges <= 0 {
			continue
		}
		charges--
		bloodFuryChargedHits190.Store(splat, true)
		if charges > 0 && charges%500 == 0 {
			p.SendMessage(fmt.Sprintf(
				"Your Amulet of blood fury can perform %s more hits.",
				comma189(charges)))
		}
		if int(randFloat190()*5) != 0 {
			continue
		}
		if !shown && event.Target != nil {
			event.Target.PerformGraphic(bloodFuryGraphic190, 92, 0)
			shown = true
		}
		splat.OnApplied(func(damageTaken int) {
			if heal := damageTaken * 3 / 10; heal > 0 && p.Skills() != nil {
				p.Skills().IncreaseCurrentLevelMax(game.SkillHitpoints, heal)
			}
		})
	}
	if charges == starting {
		return
	}
	bloodFurySet190(&amulet, charges)
	p.Equipment().SetItem(game.AmuletSlot, amulet)
	refresh188(p)
	if charges <= 0 {
		p.SendMessage("Your amulet of blood fury has run out of charges.")
	}
}

func bloodFuryResolved190(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Attacker == nil {
		return
	}
	hit, _ := event.Hit.(*game.PendingHit)
	p := event.Attacker.AsPlayer()
	if hit == nil || p == nil || p.Equipment() == nil {
		return
	}
	for _, splat := range hit.Hits() {
		if _, charged := bloodFuryChargedHits190.LoadAndDelete(splat); !charged {
			continue
		}
		if splat.Damage() > 0 {
			continue
		}
		amulet := p.Equipment().ItemAt(game.AmuletSlot)
		if amulet.ID() != bloodFuryID190 && amulet.ID() != amuletOfFuryID190 {
			continue
		}
		bloodFurySet190(&amulet, bloodFuryCharges190(amulet)+1)
		p.Equipment().SetItem(game.AmuletSlot, amulet)
		refresh188(p)
	}
}

// --- GiantEggSac ----------------------------------------------------------

const (
	eggSacFullID190  = 23517
	eggSacOpenID190  = 23520
	redSpidersEgg190 = 223
	eggSacMeta190    = "giant-egg-sac:eggs"
	eggSacFull190    = 100
)

func eggSacEggs190(item game.Item) int {
	eggs, ok := metaInt188(item, eggSacMeta190)
	if !ok {
		return 0
	}
	return min(max(eggs, 0), eggSacFull190)
}

var GiantEggSacPlugin = plugins.Plugin{
	Name:        "GiantEggSac",
	Description: "Giant egg sac: cut open in a bank for 100 red spiders' eggs, Remove-eggs, Check-eggs and bank Empty.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GiantEggSac", api)
		api.OnItemActionNamed("Giant egg sac(full)",
			map[string]plugins.ItemActionHandler{
				"Cut-open": func(event *plugins.PluginItemActionEvent) bool {
					eggSacCut190(event.Player, event.Slot)
					return true
				},
				"Check-eggs": func(event *plugins.PluginItemActionEvent) bool {
					event.Player.SendMessage(
						fmt.Sprintf("There are %d eggs left.", eggSacFull190))
					return true
				},
			}, nil)
		api.OnItemActionNamed("Giant egg sac",
			map[string]plugins.ItemActionHandler{
				"Remove-eggs": eggSacRemove190,
				"Check-eggs": func(event *plugins.PluginItemActionEvent) bool {
					_, _, item := pendantLocate189(event.Player, event)
					event.Player.SendMessage(fmt.Sprintf(
						"There are %d eggs left.", eggSacEggs190(item)))
					return true
				},
			}, nil)
		api.OnItemOnItemNamed("Knife", "Giant egg sac(full)",
			func(event *plugins.PluginItemOnItemEvent) bool {
				event.Handled = true
				slot := event.UsedWithItemSlot
				if event.UsedItemID == eggSacFullID190 {
					slot = event.UsedItemSlot
				}
				eggSacCut190(event.Player, slot)
				return true
			}, nil)
		api.OnCustomEvent(game.BankInventoryOpEventName, eggSacBankEmpty190)
	},
}

func eggSacNearBank190(p *game.Player) bool {
	query := map[string]any{"player": p, "near": false}
	instance.emit("GiantEggSac", "league:near-bank", query)
	near, _ := query["near"].(bool)
	return near
}

func eggSacHasKnife190(p *game.Player) bool {
	for _, item := range p.Inventory().GetValidItems() {
		if strings.EqualFold(itemName189(p, item.ID()), "Knife") {
			return true
		}
	}
	return false
}

func eggSacAddEggs190(p *game.Player, eggs int) int {
	given := min(eggs, p.Inventory().GetFreeSlots())
	for i := 0; i < given; i++ {
		p.Inventory().Add(game.NewItem(redSpidersEgg190, 1), false)
	}
	return given
}

func eggSacSetLeft190(p *game.Player, slot, left int) {
	if left > 0 {
		sac := game.NewItem(eggSacOpenID190, 1)
		setMetaInt188(&sac, eggSacMeta190, left)
		p.Inventory().SetItem(slot, sac)
	} else {
		p.Inventory().SetItem(slot, game.NewItem(-1, 0))
	}
}

func eggSacCut190(p *game.Player, slot int) {
	if p.Inventory() == nil || p.Inventory().ItemAt(slot).ID() != eggSacFullID190 {
		return
	}
	if !eggSacHasKnife190(p) {
		p.SendMessage("You need to have a knife to cut the egg sac open.")
		return
	}
	if !eggSacNearBank190(p) {
		p.SendMessage("You can only do this whilst in a bank.")
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You do not have enough inventory space.")
		return
	}
	sac := game.NewItem(eggSacOpenID190, 1)
	setMetaInt188(&sac, eggSacMeta190, eggSacFull190)
	p.Inventory().SetItem(slot, sac)
	given := eggSacAddEggs190(p, eggSacFull190)
	eggSacSetLeft190(p, slot, eggSacFull190-given)
	p.Inventory().RefreshItems()
	p.SendMessage(fmt.Sprintf(
		"You cut open the egg sac and receive %d red spiders' eggs.", given))
}

func eggSacRemove190(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p.Inventory() == nil || p.Inventory().ItemAt(event.Slot).ID() != eggSacOpenID190 {
		return true
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You do not have enough inventory space.")
		return true
	}
	eggs := eggSacEggs190(p.Inventory().ItemAt(event.Slot))
	given := eggSacAddEggs190(p, eggs)
	eggSacSetLeft190(p, event.Slot, eggs-given)
	p.Inventory().RefreshItems()
	return true
}

func eggSacBankEmpty190(payload any) {
	event, ok := payload.(*game.BankInventoryOpEvent)
	if !ok || event == nil || event.Op != 9 || event.Item.ID() != eggSacOpenID190 {
		return
	}
	p := event.Player
	if p.Inventory() == nil || p.Inventory().ItemAt(event.Slot).ID() != eggSacOpenID190 {
		return
	}
	event.Handled = true
	eggs := eggSacEggs190(p.Inventory().ItemAt(event.Slot))
	bank := p.Bank(game.BankGetTabForItem(p, redSpidersEgg190))
	if bank == nil {
		return
	}
	moved := min(eggs, bank.GetAddableAmount(game.NewItem(redSpidersEgg190, eggs)))
	if moved <= 0 {
		return
	}
	bank.Add(game.NewItem(redSpidersEgg190, moved), false)
	eggSacSetLeft190(p, event.Slot, eggs-moved)
	p.Inventory().RefreshItems()
	bank.RefreshItems()
	p.SendMessage(fmt.Sprintf(
		"You empty %d red spiders' eggs into the bank.", moved))
}
