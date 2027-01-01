package smallbatch

// Phase 187 (docs/phases/PHASE187_PLAN.md), twenty-four
// more entries: SpellRuneSaving, DevilsElement,
// Killerwatt, CanifisCitizens, CapeOfSkulls and
// HarmonisedNightmareStaff in this file; VolcanicForge,
// CrystalRecolour, NeverKeptOnDeath,
// QuestRewardDeathCoins, EternalTeleportCrystal,
// AvernicDefender, Chronicle, Emblems and
// EmptyContainers in batch187_items.go; Chests, Caique,
// SwampBubbles, Tyss, RuniteGolem, Bartenders, Signposts,
// PlayerOnlineTimer and Monster Inspect in
// batch187_world.go. Transcribed/reimplemented from
// tsps-main server/plugins; ids transcribed from upstream
// ItemIdentifiers. No verbatim imports.
//
// Named gaps: DevilsElement is inert until a LeagueMode
// answers league:profile and the elemental-spells damage
// path reads the weakness `added` (both upstream-faithful
// fail-closed; the handler is live). Killerwatt's labelled
// max-hit list has no Go definition surface, so the Wiki
// fallback maxima (6/15) are used. CanifisCitizens' wolf
// max Hitpoints is not read (Go definitions do not swap on
// transform), so remaining health is preserved against the
// human maximum. HarmonisedNightmareStaff chains
// game.Hooks.OnAttackSpeed once (no plugin-API
// registration, the TwinflameStaff precedent).

import (
	"math/rand"
	"sync"

	"osrs-go-server/internal/content/upstreamdelta"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// randFloat187 is the batch's random source; tests pin it.
var randFloat187 = rand.Float64

// restricted187 reports a preset/untradeable/unbankable
// copy that must never convert into a plain item.
func restricted187(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// --- SpellRuneSaving ----------------------------------------------

const staffOfTheDeadSavedMessage = "Your Staff of the dead negated your runes for this cast."

// runeSavingWeapons is upstream SAVING_WEAPONS by item id.
var runeSavingWeapons = map[int]struct {
	chance  float64
	message string
}{
	11791: {1.0 / 7, staffOfTheDeadSavedMessage}, // STAFF_OF_THE_DEAD
	22296: {1.0 / 7, staffOfTheDeadSavedMessage}, // STAFF_OF_LIGHT
	24144: {1.0 / 7, staffOfTheDeadSavedMessage}, // STAFF_OF_BALANCE
	12904: {1.0 / 7, staffOfTheDeadSavedMessage}, // TOXIC_STAFF_OF_THE_DEAD
	21006: {0.15, ""},                            // KODAI_WAND
	23626: {0.15, ""},                            // KODAI_WAND_3
}

var SpellRuneSavingPlugin = plugins.Plugin{
	Name:        "SpellRuneSaving",
	Description: "Gives the Staff of the dead family a 1 in 7 chance, and the Kodai wand a 15% chance, to save a spell's runes.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SpellRuneSaving", api)
		api.OnCustomEvent("magic:rune-saving", saveRunes187)
	},
}

// saveRunes187 is upstream saveRunes.
func saveRunes187(payload any) {
	event, ok := payload.(*game.MagicRuneSavingPayload)
	if !ok || event == nil || event.Player == nil || !event.Offensive {
		return
	}
	saving, ok := runeSavingWeapons[wornID(event.Player, game.WeaponSlot)]
	if !ok {
		return
	}
	if randFloat187() < saving.chance {
		event.Saved = true
		event.Message = saving.message
	}
}

// --- DevilsElement --------------------------------------------------

const (
	devilsElementID       = 30371 // DEVILS_ELEMENT
	devilsElementAdded    = 30
	demonicPactsLeague    = 6
	leagueProfileEvent187 = "league:profile"
)

var DevilsElementPlugin = plugins.Plugin{
	Name:        "DevilsElement",
	Description: "The Devil's element's Demonic Pacts effect: a 30% weakness to every element on every target.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DevilsElement", api)
		api.OnCustomEvent("elemental-spells:weakness", addDevilsWeakness)
	},
}

// inDemonicPacts187 is upstream inDemonicPacts: ask
// league:profile; unanswered reads not-in-league.
func inDemonicPacts187(p *game.Player) bool {
	if p == nil {
		return false
	}
	query := map[string]any{"player": p, "league": nil}
	instance.emit("DevilsElement", leagueProfileEvent187, query)
	switch league := query["league"].(type) {
	case int:
		return league == demonicPactsLeague
	case float64:
		return int(league) == demonicPactsLeague
	}
	return false
}

// addDevilsWeakness is upstream addWeakness.
func addDevilsWeakness(payload any) {
	request, ok := payload.(*upstreamdelta.Batch4AElementalWeaknessRequest)
	if !ok || request == nil || request.Attacker == nil {
		return
	}
	p := request.Attacker.AsPlayer()
	if p == nil || wornID(p, game.ShieldSlot) != devilsElementID {
		return
	}
	if !inDemonicPacts187(p) {
		return
	}
	request.Added += devilsElementAdded
}

// --- Killerwatt -----------------------------------------------------

const (
	killerwattName           = "Killerwatt"
	insulatedBootsName       = "Insulated boots"
	killerwattInsulatedMax   = 6
	killerwattUninsulatedMax = 15
)

var KillerwattPlugin = plugins.Plugin{
	Name:        "Killerwatt",
	Description: "Makes Killerwatts hit hard unless the player wears insulated boots, rerolling their hits to max 6 with the boots on and 15 without.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Killerwatt", api)
		api.OnCombatHitDamage(scaleKillerwattHit)
	},
}

func isKillerwatt(m *game.Mobile) bool {
	if m == nil {
		return false
	}
	npc := m.AsNPC()
	if npc == nil {
		return false
	}
	named, ok := npc.Definition().(interface{ Name() string })
	return ok && named.Name() == killerwattName
}

// killerwattMaximum is upstream's maximum pick (fallback
// values; see the file header).
func killerwattMaximum(insulated bool, combatType plugins.CombatType) (int, bool) {
	if insulated && combatType != plugins.CombatTypeMelee {
		return 0, false
	}
	if insulated {
		return killerwattInsulatedMax, true
	}
	return killerwattUninsulatedMax, true
}

// scaleKillerwattHit is upstream scaleKillerwattHit.
func scaleKillerwattHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || !event.Accurate || event.Target == nil {
		return
	}
	target := event.Target.AsPlayer()
	if target == nil || !isKillerwatt(event.Attacker) {
		return
	}
	damage, _ := event.Damage.(*game.HitDamage)
	if damage == nil {
		return
	}
	insulated := target.ItemName(wornID(target, game.FeetSlot)) == insulatedBootsName
	maximum, ok := killerwattMaximum(insulated, event.CombatType)
	if !ok {
		return
	}
	damage.SetDamage(int(randFloat187() * float64(maximum+1)))
	if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
		hit.UpdateTotalDamage()
	}
}

// --- CanifisCitizens --------------------------------------------------

const (
	wolfbaneID  = 2952  // WOLFBANE
	wolfbane2ID = 16502 // WOLFBANE_2
)

var (
	canifisFormsMu sync.Mutex
	canifisForms   map[int]int
	canifisAnim    int
)

var CanifisCitizensPlugin = plugins.Plugin{
	Name:        "CanifisCitizens",
	Description: "Turns Canifis citizens into werewolves when a player attacks them without a Wolfbane, keeping their remaining health.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CanifisCitizens", api)
		api.OnServerStartup(loadCanifisForms)
		api.OnCombatHitPrepare(canifisAttacked)
	},
}

// loadCanifisForms is upstream loadForms, resolved through
// the cache gamevals; no cache leaves the entry inert
// (upstream throws at startup).
func loadCanifisForms(*plugins.ServerLifecycleEvent) {
	if cacheDefs == nil {
		return
	}
	forms := map[int]int{}
	for _, group := range []struct {
		sex   string
		count int
	}{{"man", 8}, {"woman", 12}} {
		for i := 1; i <= group.count; i++ {
			human, okH, errH := cacheDefs.GetNpcId("canafis_" + group.sex + itoa187(i))
			wolf, okW, errW := cacheDefs.GetNpcId("canafis_werewolf_" + group.sex + itoa187(i))
			if errH != nil || errW != nil || !okH || !okW {
				return
			}
			forms[human] = wolf
		}
	}
	anim, ok, err := cacheDefs.GetSeqId("werewolf_update_transform_werewolf")
	if err != nil || !ok {
		return
	}
	canifisFormsMu.Lock()
	canifisForms, canifisAnim = forms, anim
	canifisFormsMu.Unlock()
}

func itoa187(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// canifisAttacked is upstream attacked.
func canifisAttacked(event *plugins.CombatHitPrepareEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	npc := event.Target.AsNPC()
	if attacker == nil || npc == nil || npc.CurrentHitpoints() <= 0 {
		return
	}
	canifisFormsMu.Lock()
	wolf, ok := canifisForms[npc.ID]
	anim := canifisAnim
	canifisFormsMu.Unlock()
	if !ok {
		return
	}
	weapon := wornID(attacker, game.WeaponSlot)
	if weapon == wolfbaneID || weapon == wolfbane2ID {
		return
	}
	missing := npc.Definition().Hitpoints() - npc.CurrentHitpoints()
	npc.SetNpcTransformationID(wolf)
	remaining := npc.Definition().Hitpoints() - missing
	if remaining < 1 {
		remaining = 1
	}
	npc.SetHitpoints(remaining)
	npc.PerformAnimation(anim, 0)
}

// --- CapeOfSkulls -----------------------------------------------------

const capeOfSkullsID = 23351 // CAPE_OF_SKULLS

var (
	capeWornMu    sync.Mutex
	capeWorn      = map[*game.Player]bool{}
	capeConfirmed = map[*game.Player]bool{}
)

var CapeOfSkullsPlugin = plugins.Plugin{
	Name:        "CapeOfSkulls",
	Description: "Cape of skulls: warns before you wear it, then skulls the player for 20 minutes, again on re-equip or login.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CapeOfSkulls", api)
		api.OnCanEquip(warnBeforeCape)
		api.OnCustomEvent("equipment:changed", skullOnCapeWear)
		api.OnPlayerLogin(skullOnCapeLogin)
	},
}

func wearsCapeOfSkulls(p *game.Player) bool {
	return wornID(p, game.CapeSlot) == capeOfSkullsID
}

func skullCapeWearer(p *game.Player) {
	if p.IsSkulled() {
		p.ExtendSkull(game.ItemSkullSeconds)
	} else {
		p.ApplySkull(game.SkullTypeWhite, game.ItemSkullSeconds)
	}
}

// wearCapeConfirmed is upstream wearConfirmed.
func wearCapeConfirmed(p *game.Player) {
	if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
		sender.SendInterfaceRemoval()
	}
	if p.Inventory() == nil || p.Skills() == nil ||
		p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	slot := p.Inventory().GetSlotForItemID(capeOfSkullsID)
	if slot < 0 {
		return
	}
	capeWornMu.Lock()
	capeConfirmed[p] = true
	capeWornMu.Unlock()
	listeners.EquipForBank(p, capeOfSkullsID, slot)
	capeWornMu.Lock()
	delete(capeConfirmed, p)
	capeWornMu.Unlock()
}

// warnBeforeCape is upstream warnBeforeWear.
func warnBeforeCape(event *plugins.CanEquipEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.Slot != game.CapeSlot || event.Item.ID() != capeOfSkullsID {
		return
	}
	capeWornMu.Lock()
	confirmed := capeConfirmed[p]
	capeWornMu.Unlock()
	if confirmed || wearsCapeOfSkulls(p) {
		return
	}
	no := false
	event.Allow = &no
	manager := p.GetDialogueManager()
	if manager == nil {
		return
	}
	option := game.NewOptionDialogue(1, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		if int(chosen) == 1 {
			wearCapeConfirmed(p)
		} else if sender, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
			sender.SendInterfaceRemoval()
		}
	}}, "Yes.", "No.").SetTitle("Wear the cape of skulls?")
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(game.NewStatementDialogue(0, "Wearing the cape of skulls will skull you for 20 minutes.")).
		Add(option))
}

// skullOnCapeWear is upstream skullOnWear.
func skullOnCapeWear(payload any) {
	p := playerOf(payload)
	if p == nil {
		return
	}
	worn := wearsCapeOfSkulls(p)
	capeWornMu.Lock()
	previous, seen := capeWorn[p]
	capeWorn[p] = worn
	capeWornMu.Unlock()
	if seen && !previous && worn {
		skullCapeWearer(p)
	}
}

// skullOnCapeLogin is upstream skullOnLogin.
func skullOnCapeLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	worn := wearsCapeOfSkulls(p)
	capeWornMu.Lock()
	capeWorn[p] = worn
	capeWornMu.Unlock()
	if worn {
		skullCapeWearer(p)
	}
}

// --- HarmonisedNightmareStaff -----------------------------------------

const (
	harmonisedStaffID = 24423 // HARMONISED_NIGHTMARE_STAFF
	nightmareStaffID  = 24422 // NIGHTMARE_STAFF
	harmonisedOrbID   = 24511 // HARMONISED_ORB
	harmonisedSpeed   = 4
)

var harmonisedOnce sync.Once

var HarmonisedNightmareStaffPlugin = plugins.Plugin{
	Name:        "HarmonisedNightmareStaff",
	Description: "The Harmonised nightmare staff autocasts standard-spellbook combat spells in 4 ticks, and dismantles into the Nightmare staff and Harmonised orb.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("HarmonisedNightmareStaff", api)
		harmonisedOnce.Do(func() {
			previous := game.Hooks.OnAttackSpeed
			game.Hooks.OnAttackSpeed = func(event *game.AttackSpeedEvent) {
				if previous != nil {
					previous(event)
				}
				harmonisedAttackSpeed(event)
			}
		})
		api.OnItemActionNamed("Harmonised Nightmare staff",
			map[string]plugins.ItemActionHandler{"Dismantle": dismantleHarmonised}, nil)
	},
}

// harmonisedAttackSpeed is upstream attackSpeed.
func harmonisedAttackSpeed(event *game.AttackSpeedEvent) {
	if event == nil || event.CombatType != game.CombatTypeMagic || event.Attacker == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	if p == nil || wornID(p, game.WeaponSlot) != harmonisedStaffID {
		return
	}
	combat := p.GetCombat()
	if combat == nil {
		return
	}
	spell := combat.CastSpell()
	if spell == nil || spell != combat.AutoCastSpell() || !game.IsActive(p) {
		return
	}
	if p.Spellbook() != game.SpellbookNormal {
		return
	}
	if event.Speed > harmonisedSpeed {
		event.Speed = harmonisedSpeed
	}
}

// dismantleHarmonised is upstream dismantle.
func dismantleHarmonised(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	inv := p.Inventory()
	if inv == nil || event.Slot < 0 || event.Slot >= inv.Capacity() {
		return false
	}
	item := inv.ItemAt(event.Slot)
	if item.ID() != harmonisedStaffID {
		return false
	}
	if restricted187(item) {
		p.SendMessage("Preset items cannot be used for this.")
		return true
	}
	if inv.GetFreeSlots() < 1 {
		inv.Full()
		return true
	}
	inv.SetItem(event.Slot, game.NewItem(nightmareStaffID, 1))
	inv.Add(game.NewItem(harmonisedOrbID, 1), false)
	inv.RefreshItems()
	p.SendMessage("You remove the orb from the staff.")
	return true
}
