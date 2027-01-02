package smallbatch

// Phase 189 items: BlightedSpellSacks, GoadingPotion,
// SurgePotion, LunarCures, Camulet, BottomlessMilkBucket,
// PendantOfAtes, MaxGear. See batch189.go header for named
// gaps.

import (
	"encoding/json"
	"fmt"
	"strings"

	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// varbitByName189 resolves a varbit gameval through the
// cache, -1 without one.
func varbitByName189(name string) int {
	if cacheDefs == nil {
		return -1
	}
	id, ok, err := cacheDefs.GetVarbitId(name)
	if err != nil || !ok {
		return -1
	}
	return id
}

// sendVarbit189 sends a varbit when it changes (force
// always sends).
func sendVarbit189(p *game.Player, id, value int, force bool) {
	if p == nil || p.Session == nil || id < 0 {
		return
	}
	if reader, ok := p.Session.(varbitReader); ok && !force && reader.GetVarbit(id) == value {
		return
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, value)
	}
}

func cycle189(from string) int64 {
	if api := instance.apis[from]; api != nil && api.Core() != nil {
		return api.Core().Cycle()
	}
	return 0
}

// diaryComplete189 asks diary:is-complete.
func diaryComplete189(from string, p *game.Player, diary, tier string) bool {
	query := map[string]any{"player": p, "diary": diary, "tier": tier, "complete": false}
	instance.emit(from, "diary:is-complete", query)
	complete, _ := query["complete"].(bool)
	return complete
}

// --- BlightedSpellSacks ---------------------------------------------------

const blightedVarbit189 = 11028

var blightedSacks189 = map[int]int{ // spell id -> sack id
	12861: 24607, 12881: 24607, 12871: 24607, 12891: 24607, // ice
	1572: 24613, 1582: 24613, 1592: 24613, // entangle
	12445: 24615,                                        // teleblock
	1183:  26705, 1185: 26705, 1188: 26705, 1189: 26705, // waves
	21876: 26705, 21877: 26705, 21878: 26705, 21879: 26705, // surges
	9136: 24621, 9135: 24621, // vengeance
}

const blightedTeleportSack189 = 24615

var blightedAreas189 = map[string]bool{
	"Castle Wars": true, "Clan Wars": true, "Soul Wars": true,
	"BountyHunterLobby": true, "BountyHunterArena": true,
}

func areaName189(p *game.Player) string {
	if p == nil || p.Area() == nil {
		return ""
	}
	return p.Area().GetName()
}

// allowsBlighted189 is upstream allowsBlightedItems,
// including the PvP-world tag term (Phase 203 gap fix:
// game.HasGlobalWorldTag, fed at boot from the world
// definition's unbounded zones).
func allowsBlighted189(p *game.Player) bool {
	if p == nil {
		return false
	}
	if game.HasGlobalWorldTag("pvp") {
		return true
	}
	loc := p.Location()
	if (&game.Wilderness{}).LevelAt(loc.X, loc.Y) > 0 {
		return true
	}
	if ((loc.X>>6)<<8)|(loc.Y>>6) == 10057 { // Mage Arena bank
		return true
	}
	return blightedAreas189[areaName189(p)]
}

func allowsTeleportSack189(p *game.Player) bool {
	loc := p.Location()
	if (&game.Wilderness{}).LevelAt(loc.X, loc.Y) > 0 {
		return true
	}
	area := areaName189(p)
	return area == "BountyHunterLobby" || area == "BountyHunterArena"
}

func syncBlighted189(p *game.Player, force bool) {
	value := 0
	if allowsBlighted189(p) {
		value = 1
	}
	sendVarbit189(p, blightedVarbit189, value, force)
}

var BlightedSpellSacksPlugin = plugins.Plugin{
	Name:        "BlightedSpellSacks",
	Description: "Blighted spell sacks (ice, entangle, teleblock, surge, vengeance): each supplies a spell's entire rune cost where blighted items are allowed.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BlightedSpellSacks", api)
		api.OnCustomEvent("magic:spell-cost", func(payload any) {
			event, ok := payload.(*game.MagicSpellCostPayload)
			if !ok || event == nil || event.Player == nil || len(event.Items) == 0 {
				return
			}
			spell, ok := event.Spell.(interface{ SpellID() int })
			if !ok || !allowsBlighted189(event.Player) {
				return
			}
			sackID, ok := blightedSacks189[spell.SpellID()]
			if !ok {
				// Teleport to Target resolves through the cache.
				if cacheDefs != nil {
					if ref, found := cacheDefs.GetSpellByName("Teleport to Target"); found &&
						ref.WidgetID == spell.SpellID() {
						sackID, ok = blightedTeleportSack189, true
					}
				}
			}
			if !ok {
				return
			}
			if sackID == blightedTeleportSack189 && !allowsTeleportSack189(event.Player) {
				return
			}
			if event.Player.Inventory() != nil && event.Player.Inventory().GetAmount(sackID) > 0 {
				event.Items = []game.Item{game.NewItem(sackID, 1)}
			}
		})
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if p := playerOf(payload); p != nil {
				syncBlighted189(p, true)
			}
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event != nil {
				syncBlighted189(event.Player, false)
			}
		})
	},
}

// --- GoadingPotion --------------------------------------------------------

var goadingDoses189 = []int{30137, 30140, 30143, 30146}

const goadingDrunkAt189 = "goading-potion:drunk-at"

func goadingStop189(p *game.Player, message bool) {
	if p == nil || p.GetAttribute(goadingDrunkAt189) == nil {
		return
	}
	p.SetAttribute(goadingDrunkAt189, nil)
	sendVarbit189(p, varbitByName189("goading_potion_timer"), 0, false)
	if message {
		p.SendMessage("<col=ff3045>The effects of your Goading potion have worn off.")
	}
}

func goads189(p *game.Player, npc *game.NPC) bool {
	if npc == nil || npc.CurrentHitpoints() <= 0 || npc.Dying {
		return false
	}
	if def := npc.Definition(); def.CombatLevel() <= 0 {
		return false
	}
	if attackable, ok := npc.Definition().(interface{ IsAttackable() bool }); ok && !attackable.IsAttackable() {
		return false
	}
	if npc.PrivateArea() != p.PrivateArea() {
		return false
	}
	if npc.IsOwnerOnly() && npc.Owner() != p {
		return false
	}
	if game.InCombat(&npc.Mobile) {
		return false
	}
	if slayerLevel, ok := npc.Definition().(interface{ SlayerLevel() int }); ok &&
		p.Skills() != nil && p.Skills().CurrentLevel(game.SkillSlayer) < slayerLevel.SlayerLevel() {
		return false
	}
	here, there := p.Location(), npc.Location()
	if here.Z != there.Z || abs188(here.X-there.X) > 4 || abs188(here.Y-there.Y) > 4 {
		return false
	}
	return true
}

var GoadingPotionPlugin = plugins.Plugin{
	Name:        "GoadingPotion",
	Description: "Drinking a goading potion starts a six-minute timer during which nearby monsters within four tiles turn on the player, with the worn-off warnings.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GoadingPotion", api)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			instance.emit("GoadingPotion", "potions:register", &consumables.RegisterRequest{
				Name:   "Goading potion",
				Chains: [][]int{goadingDoses189},
				Effect: func(p *game.Player) {
					p.SetAttribute(goadingDrunkAt189, cycle189("GoadingPotion"))
					sendVarbit189(p, varbitByName189("goading_potion_timer"), 100, false)
				},
				DrinkMessages: func(itemID int) []consumables.DrinkLine {
					left := 0
					for i, dose := range goadingDoses189 {
						if dose == itemID {
							left = len(goadingDoses189) - 1 - i
						}
					}
					remaining := "You have finished your potion."
					if left > 0 {
						dose := "doses"
						if left == 1 {
							dose = "dose"
						}
						remaining = fmt.Sprintf("You have %d %s of potion left.", left, dose)
					}
					return []consumables.DrinkLine{
						{Text: "You drink some of your goading potion."},
						{Text: remaining},
					}
				},
			})
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			start, ok := p.GetAttribute(goadingDrunkAt189).(int64)
			if !ok {
				return
			}
			elapsed := cycle189("GoadingPotion") - start
			value := 100 - int(elapsed/6)
			if value <= 0 {
				goadingStop189(p, true)
				return
			}
			sendVarbit189(p, varbitByName189("goading_potion_timer"), value, false)
			if elapsed%6 == 0 && value == 3 {
				p.SendMessage("<col=ff3045>Your Goading potion has almost run out!")
			}
			if elapsed%6 == 1 {
				for _, npc := range p.LocalNPCs() {
					if !goads189(p, npc) {
						continue
					}
					if game.CanAttackByPolicy(&npc.Mobile, &p.Mobile, nil) != game.CanAttackOK {
						continue
					}
					npc.GetCombat().Attack(&p.Mobile)
					if !game.MultiCombatBetween(&npc.Mobile, &p.Mobile) {
						return
					}
				}
			}
		})
		api.OnCustomEvent("teleport:landed", func(payload any) {
			if event, ok := payload.(*game.TeleportLandedPayload); ok && event != nil {
				goadingStop189(event.Player, true)
			}
		})
		api.OnCustomEvent("food:eaten", func(payload any) {
			if event, ok := payload.(*consumables.FoodEatenEvent); ok && event != nil &&
				itemName189(event.Player, event.ItemID) == "Cup of tea" {
				goadingStop189(event.Player, true)
			}
		})
		api.OnCustomEvent("player:died", func(payload any) {
			if event, ok := payload.(*game.PlayerDiedEvent); ok && event != nil {
				goadingStop189(event.Player, false)
			}
		})
	},
}

// --- SurgePotion ----------------------------------------------------------

var surgeDoses189 = []int{30875, 30878, 30881, 30884}

const (
	surgeTicksLeft189 = "surge-potion:ticks-left"
	surgeCountedAt189 = "surge-potion:counted-at"
)

func surgeLeft189(p *game.Player) int {
	if p == nil {
		return 0
	}
	if left, ok := p.GetAttribute(surgeTicksLeft189).(int); ok && left > 0 {
		return left
	}
	return 0
}

func surgeTimerValue189(left int) int { return (left + 9) / 10 }

func surgeSetLeft189(p *game.Player, left int) {
	p.SetAttribute(surgeTicksLeft189, left)
	p.SetAttribute(surgeCountedAt189, cycle189("SurgePotion"))
	sendVarbit189(p, varbitByName189("surge_potion_timer"), surgeTimerValue189(left), false)
}

func surgeWaitText189(value int) string {
	if value*6 < 30 {
		return fmt.Sprintf("%d seconds", value*6)
	}
	minutes := (value + 5) / 10
	if minutes == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}

func surgeReset189(p *game.Player) {
	if p != nil && surgeLeft189(p) > 1 {
		surgeSetLeft189(p, 1)
	}
}

var SurgePotionPlugin = plugins.Plugin{
	Name:        "SurgePotion",
	Description: "Surge potions restore 25% special attack energy a dose, with a five-minute wait between doses that a house pool, the free-for-all portal or a death ends.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SurgePotion", api)
		api.PersistAttribute(surgeTicksLeft189, 0)
		api.OnServerStartup(func(*plugins.ServerLifecycleEvent) {
			instance.emit("SurgePotion", "potions:register", &consumables.RegisterRequest{
				Name:   "Surge potion",
				Chains: [][]int{surgeDoses189},
				Effect: func(p *game.Player) {
					if p.GetCombat() != nil {
						p.GetCombat().SetSpecialPercentage(p.GetCombat().SpecialPercentage() + 25)
					}
					if cacheDefs != nil {
						if id, ok, err := cacheDefs.GetSpotanimId("vfx_surge_potion_01"); err == nil && ok {
							p.PerformGraphic(id, 100, 0)
						}
					}
					game.SendSoundEffect(p, 6182, 1, 0, 255)
					surgeSetLeft189(p, 500)
				},
				CanUse: func(p *game.Player) bool {
					return surgeLeft189(p) == 0 &&
						(p.GetCombat() == nil || p.GetCombat().SpecialPercentage() < 100)
				},
				CanUseMessageFunc: func(p *game.Player) string {
					if left := surgeLeft189(p); left > 0 {
						return fmt.Sprintf("You are still full of adrenaline. You'll be able to drink in %s.",
							surgeWaitText189(surgeTimerValue189(left)))
					}
					return "Drinking this would have no effect."
				},
			})
		})
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			left := surgeLeft189(p)
			if left == 0 {
				return
			}
			if counted, _ := p.GetAttribute(surgeCountedAt189).(int64); counted == cycle189("SurgePotion") {
				return
			}
			surgeSetLeft189(p, left-1)
			if left-1 == 0 {
				p.SendMessage("<col=ff3045>You now feel capable of drinking another dose of surge potion</col>.")
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil && event.Player != nil {
				sendVarbit189(event.Player, varbitByName189("surge_potion_timer"),
					surgeTimerValue189(surgeLeft189(event.Player)), false)
			}
		})
		reset := func(payload any) {
			if request, ok := payload.(map[string]any); ok {
				if p, _ := request["player"].(*game.Player); p != nil {
					surgeReset189(p)
				}
			}
		}
		api.OnCustomEvent("rejuvenation-pool:restored", reset)
		api.OnCustomEvent("free-for-all-portal:used", reset)
		api.OnCustomEvent("player:died", func(payload any) {
			event, ok := payload.(*game.PlayerDiedEvent)
			if !ok || event == nil || event.Player == nil {
				return
			}
			switch areaName189(event.Player) {
			case "Chambers of Xeric", "Theatre of Blood", "Tombs of Amascut":
				return
			}
			surgeReset189(event.Player)
		})
	},
}

// --- LunarCures -----------------------------------------------------------

type cureSpell189 struct {
	level int
	xp    int
	runes [][2]int
}

var cureSpells189 = map[string]cureSpell189{
	"cure me":    {71, 69, [][2]int{{9075, 2}, {564, 2}, {563, 1}}},
	"cure other": {68, 65, [][2]int{{9075, 1}, {557, 10}, {563, 1}}},
	"cure group": {74, 74, [][2]int{{9075, 2}, {564, 2}, {563, 2}}},
}

func cure189(p *game.Player) {
	if p == nil {
		return
	}
	lastHit := p.PoisonDamage()
	if last := p.LastVenomDamage(); last != nil {
		lastHit = *last
	}
	severity := 0
	if p.IsVenomed() {
		severity = lastHit*5 - 4
		if severity < 0 {
			severity = 0
		}
	}
	p.SetVenomed(false)
	p.SetPoisonDamage(severity)
}

func curePoisoned189(p *game.Player) bool { return p != nil && p.PoisonDamage() > 0 }

func cureAcceptsAid189(p *game.Player) bool {
	return p != nil && p.GetAttribute("accept-aid") != false
}

func cureInDuel189(p *game.Player) bool {
	return p != nil && p.Dueling() != nil && p.Dueling().InDuel()
}

var cureMeCycle189 = map[*game.Player]int64{}

// castCure189 pays and casts one cure spell; ready runs
// after the checks and before payment.
func castCure189(p *game.Player, name string, effect func(), ready func() bool) {
	spell, ok := cureSpells189[name]
	if !ok || p == nil || p.Skills() == nil {
		return
	}
	cycle := cycle189("LunarCures")
	if name == "cure me" {
		if last, seen := cureMeCycle189[p]; seen && last == cycle {
			return
		}
	}
	if p.Skills().MaxLevel(game.SkillDefence) < 40 {
		p.SendMessage("You need at least level 40 Defence to cast Lunar spells.")
		return
	}
	spellID := 0
	if cacheDefs != nil {
		if ref, found := cacheDefs.GetSpellByName(name); found {
			spellID = ref.WidgetID
		}
	}
	check := func() bool {
		if p.Skills().CurrentLevel(game.SkillMagic) < spell.level {
			p.SendMessage(fmt.Sprintf("You need a Magic level of %d to cast this spell.", spell.level))
			return false
		}
		if game.Hooks.SpellDisabled != nil && game.Hooks.SpellDisabled(p, game.SpellbookLunar, spellID, nil) {
			return false
		}
		if p.Spellbook() != game.SpellbookLunar {
			game.SetAutocast(p, nil)
			if p.GetCombat() != nil {
				p.GetCombat().Reset()
			}
			return false
		}
		items := cureCost189(p, spell, spellID)
		if shortfall := cureShortfall189(p, items); len(shortfall) > 0 &&
			!(game.Hooks.CheckSpellRuneSource != nil && game.Hooks.CheckSpellRuneSource(p, shortfall)) {
			p.SendMessage("You do not have the required items to cast this spell.")
			return false
		}
		return true
	}
	if !check() || (ready != nil && !ready()) || !check() {
		return
	}
	// Pay: rune-saving may negate the cost.
	items := cureCost189(p, spell, spellID)
	saving := &game.MagicRuneSavingPayload{Player: p, Offensive: false}
	instance.emit("LunarCures", "magic:rune-saving", saving)
	if saving.Saved {
		if saving.Message != "" {
			p.SendMessage(saving.Message)
		}
	} else {
		shortfall := cureShortfall189(p, items)
		if p.Inventory() != nil {
			for _, item := range items {
				p.Inventory().Deletes(item)
			}
		}
		if len(shortfall) > 0 && game.Hooks.ConsumeSpellRuneSource != nil {
			game.Hooks.ConsumeSpellRuneSource(p, shortfall)
		}
	}
	if p.GetAttribute("lunar:spellbook-swap") != nil {
		p.SetAttribute("lunar:spellbook-swap", nil)
		game.ChangeSpellbook(p, game.SpellbookLunar, true, nil)
	}
	instance.emit("LunarCures", "magic:cast-committed", &game.MagicCastCommittedPayload{
		Player: p, Spell: cureSpellRef189{id: spellID},
		Context:    &game.SpellCastContext{Spell: cureSpellRef189{id: spellID}, Tick: cycle, Data: map[string]any{}},
		RunesSaved: saving.Saved,
	})
	if name == "cure me" {
		cureMeCycle189[p] = cycle
		p.PerformAnimation(4411, 0)
		p.PerformGraphic(742, 92, 0)
		game.SendSoundEffect(p, 2884, 1, 0, 255)
	} else {
		p.PerformAnimation(4413, 0)
		p.PerformGraphic(747, 92, 0)
	}
	effect()
	p.Skills().AddExperiences(game.SkillMagic, spell.xp)
}

type cureSpellRef189 struct{ id int }

func (s cureSpellRef189) SpellID() int { return s.id }

func cureCost189(p *game.Player, spell cureSpell189, spellID int) []game.Item {
	if game.Hooks.SpellRuneBypass != nil && game.Hooks.SpellRuneBypass(p, game.SpellbookLunar, spellID, 0) {
		return nil
	}
	var paid, covered []game.Item
	for _, runeCost := range spell.runes {
		item := game.NewItem(runeCost[0], runeCost[1])
		if game.Hooks.SpellRuneBypass != nil && game.Hooks.SpellRuneBypass(p, game.SpellbookLunar, spellID, runeCost[0]) {
			covered = append(covered, item)
		} else {
			paid = append(paid, item)
		}
	}
	cost := &game.MagicSpellCostPayload{Player: p, Spell: cureSpellRef189{id: spellID}, Items: paid, Covered: covered}
	instance.emit("LunarCures", "magic:spell-cost", cost)
	return cost.Items
}

func cureShortfall189(p *game.Player, items []game.Item) []game.Item {
	required := map[int]int{}
	var order []int
	for _, item := range items {
		if !item.IsValid() {
			continue
		}
		if _, seen := required[item.ID()]; !seen {
			order = append(order, item.ID())
		}
		required[item.ID()] += item.Amount()
	}
	var missing []game.Item
	for _, id := range order {
		have := 0
		if p.Inventory() != nil {
			have = p.Inventory().GetAmount(id)
		}
		if short := required[id] - have; short > 0 {
			missing = append(missing, game.NewItem(id, short))
		}
	}
	return missing
}

var LunarCuresPlugin = plugins.Plugin{
	Name:        "LunarCures",
	Description: "The Lunar spells Cure Me, Cure Other and Cure Group, which remove poison and weaken venom.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LunarCures", api)
		api.OnSpellCast(func(event *plugins.SpellCastEvent) {
			if event == nil || event.Player == nil || event.Handled {
				return
			}
			name := strings.ToLower(strings.TrimSpace(event.SpellName))
			if name != "cure me" && name != "cure group" {
				return
			}
			if event.OpID != 0 && event.OpID != 1 {
				return
			}
			event.Handled = true
			p := event.Player
			if name == "cure me" {
				castCure189(p, name, func() {
					wasPoison := curePoisoned189(p) && !p.IsVenomed()
					cure189(p)
					if wasPoison {
						p.SendMessage("Your poison has been cured.")
					}
				}, nil)
				return
			}
			var around []*game.Player
			for _, target := range api.WorldPlayers() {
				if target == nil || target.Skills() == nil ||
					target.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
					continue
				}
				if target.PrivateArea() != p.PrivateArea() {
					continue
				}
				if target != p && cureInDuel189(target) {
					continue
				}
				if abs188(target.Location().X-p.Location().X) <= 1 &&
					abs188(target.Location().Y-p.Location().Y) <= 1 &&
					target.Location().Z == p.Location().Z {
					around = append(around, target)
				}
			}
			var targets []*game.Player
			for _, target := range around {
				if cureAcceptsAid189(target) {
					targets = append(targets, target)
				}
			}
			castCure189(p, name, func() {
				for _, target := range targets {
					cure189(target)
				}
			}, func() bool {
				for _, target := range targets {
					if curePoisoned189(target) {
						return true
					}
				}
				for _, target := range around {
					if target != p && !cureAcceptsAid189(target) {
						p.SendMessage(fmt.Sprintf(
							"That spell cannot be cast on %s as they are not accepting aid.",
							target.DisplayName))
					}
				}
				p.SendMessage("No-one around you with Accept Aid on needs their poison healing.")
				return false
			})
		})
		api.OnCustomEvent("magic:spell-on-player", func(payload any) {
			event, ok := payload.(*listeners.SpellOnPlayerEvent)
			if !ok || event == nil || event.Handled ||
				strings.ToLower(strings.TrimSpace(event.SpellName)) != "cure other" {
				return
			}
			event.Handled = true
			p, target := event.Player, event.Target
			if p == nil || target == nil || target == p || !cureAcceptsAid189(target) ||
				cureInDuel189(p) || cureInDuel189(target) ||
				target.PrivateArea() != p.PrivateArea() ||
				target.Skills() == nil || target.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
				abs188(target.Location().X-p.Location().X) > 10 ||
				abs188(target.Location().Y-p.Location().Y) > 10 ||
				target.Location().Z != p.Location().Z {
				return
			}
			castCure189(p, "cure other", func() { cure189(target) }, nil)
		})
	},
}

// --- Camulet --------------------------------------------------------------

const (
	camuletChargesAttr189   = "camulet:charges"
	camuletUnlimitedAttr189 = "quest.enakhras_lament.camulet-unlimited"
	camuletID189            = 6707
	camulet2ID189           = 18812
	ugthankiDungID189       = 4601
	bucketID189             = 1925
)

var (
	camuletTemple189   = game.Location{X: 3105, Y: 9315, Z: 0}
	camuletEntrance189 = game.Location{X: 3191, Y: 2924, Z: 0}
)

func camuletCharges189(p *game.Player) int {
	if charges, ok := p.GetAttribute(camuletChargesAttr189).(int); ok {
		return charges
	}
	return 4
}

func camuletUnlimited189(p *game.Player) bool {
	switch value := p.GetAttribute(camuletUnlimitedAttr189).(type) {
	case int:
		return value > 0
	case int64:
		return value > 0
	case float64:
		return value > 0
	case bool:
		return value
	}
	return false
}

func camuletTeleport189(p *game.Player, destination game.Location) {
	if !camuletUnlimited189(p) && camuletCharges189(p) <= 0 {
		dialogueBox188(p, game.NewItemStatementDialogue(0, camuletID189,
			"Your Camulet has run out of teleport charges.<br>You can renew them by applying camel dung."))
		return
	}
	if !game.CheckTeleportReqs(p, destination, 0, "") {
		return
	}
	game.ConfirmTeleport(p, destination, func(*game.Item) {
		game.Teleport(p, destination, game.TeleportTypeNormal, func() {
			if !camuletUnlimited189(p) {
				charges := camuletCharges189(p) - 1
				if charges < 0 {
					charges = 0
				}
				p.SetAttribute(camuletChargesAttr189, charges)
			}
			which := "temple"
			if destination == camuletEntrance189 {
				which = "entrance"
			}
			instance.emit("Camulet", "camulet:teleported",
				map[string]any{"player": p, "destination": which})
			if destination == camuletTemple189 {
				instance.emit("Camulet", "diary:task", map[string]any{
					"player": p, "diary": "desert",
					"task": "teleport-to-enakhra-s-temple-with-the-camulet",
				})
			}
		}, nil)
	}, 0, game.TeleportConfirmOptions{Item: camuletID189})
}

func camuletRub189(p *game.Player, subOption string) {
	p.SendTypedMessage(105, "You rub the amulet...", "")
	switch subOption {
	case "Enakhra's Temple":
		camuletTeleport189(p, camuletTemple189)
		return
	case "Enakhra's Temple Entrance":
		if diaryComplete189("Camulet", p, "desert", "hard") {
			camuletTeleport189(p, camuletEntrance189)
		} else {
			camuletTeleport189(p, camuletTemple189)
		}
		return
	}
	if !diaryComplete189("Camulet", p, "desert", "hard") {
		camuletTeleport189(p, camuletTemple189)
		return
	}
	if api := instance.apis["Camulet"]; api != nil {
		api.SendMultiChatboxPrompt(p, "Where would you like to teleport to?",
			"Enakhra's Temple.", func() { camuletTeleport189(p, camuletTemple189) },
			"Enakhra's Temple Entrance.", func() { camuletTeleport189(p, camuletEntrance189) },
			"Nowhere.", func() {
				if remover, ok := p.Session.(interface{ SendInterfaceRemoval() }); ok {
					remover.SendInterfaceRemoval()
				}
			})
	}
}

var CamuletPlugin = plugins.Plugin{
	Name:        "Camulet",
	Description: "Camulet: teleports to Enakhra's Temple or the quarry entrance using charges, recharged with ugthanki dung.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Camulet", api)
		api.PersistAttribute(camuletChargesAttr189, 4)
		api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
			if event == nil || event.Player == nil ||
				(event.ItemID != camuletID189 && event.ItemID != camulet2ID189) {
				return
			}
			p := event.Player
			equipped := event.InterfaceID == game.EquipmentInventoryInterfaceID ||
				event.InterfaceID == game.EquipmentScreenInterfaceID
			option := strings.ToLower(strings.TrimSpace(event.Option))
			if option == "check-charge" || (equipped && option == "check") {
				if !camuletUnlimited189(p) && camuletCharges189(p) <= 0 {
					p.SendMessage("Your Camulet has no charges left.<br>You can recharge it by applying camel dung.")
					event.Handled = true
				}
				return
			}
			if option != "rub" && option != "teleport" {
				return
			}
			event.Handled = true
			camuletRub189(p, event.SubOption)
		})
		api.OnCustomEvent("adminpanel:teleport-destinations", func(payload any) {
			describeTeleports189(payload, [][4]any{
				{"Items", "Camulet", "temple", camuletTemple189},
				{"Items", "Camulet", "entrance", camuletEntrance189},
			}, map[string]string{
				"temple": "Enakhra's Temple", "entrance": "Enakhra's Temple Entrance",
			})
		})
		noted := false
		api.OnItemOnItemNamed("Ugthanki dung", "Camulet",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				dungSlot := event.UsedWithItemSlot
				if event.UsedItemID == ugthankiDungID189 {
					dungSlot = event.UsedItemSlot
				}
				if camuletUnlimited189(p) || camuletCharges189(p) >= 4 {
					return true
				}
				p.SetAttribute(camuletChargesAttr189, 4)
				if p.Inventory() != nil {
					p.Inventory().SetItem(dungSlot, game.NewItem(bucketID189, 1))
					p.Inventory().RefreshItems()
				}
				return true
			}, &plugins.ItemUseFilter{Noted: &noted})
	},
}

// describeTeleports189 answers adminpanel:teleport-destinations
// in the map form other entries use.
func describeTeleports189(payload any, rows [][4]any, names map[string]string) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	list, _ := request["list"].([]any)
	for _, row := range rows {
		tile := row[3].(game.Location)
		list = append(list, map[string]any{
			"path": []string{row[0].(string), row[1].(string)},
			"key":  row[2].(string),
			"name": names[row[2].(string)],
			"tile": []int{tile.X, tile.Y, tile.Z},
		})
	}
	request["list"] = list
}

// --- BottomlessMilkBucket -------------------------------------------------

const (
	bottomlessFilledID189 = 33089
	bottomlessEmptyID189  = 33091
	bottomlessMeta189     = "bottomless-milk"
	bottomlessMax189      = 10000
	chocolateDustID189    = 1975
	chocolateyMilkID189   = 1977
)

var milkTypes189 = []struct {
	id   int
	name string
}{
	{1927, "regular milk"},
	{1977, "chocolatey milk"},
	{7471, "creamy milk"},
	{1504, "hangover cure"},
}

func milkTypeName189(id int) (string, bool) {
	for _, milk := range milkTypes189 {
		if milk.id == id {
			return milk.name, true
		}
	}
	return "", false
}

type bottomlessContents189 struct {
	Uses int `json:"uses"`
	Type int `json:"type"`
}

func bottomlessContentsOf189(item game.Item) (uses, milkType int) {
	if item.ID() != bottomlessFilledID189 {
		return 0, 0
	}
	raw, ok := item.GetMetaValue(bottomlessMeta189)
	if !ok {
		return 0, 0
	}
	var contents bottomlessContents189
	if json.Unmarshal(raw, &contents) != nil {
		return 0, 0
	}
	uses = clampInt189(contents.Uses, 0, bottomlessMax189)
	if uses == 0 {
		return 0, 0
	}
	if _, ok := milkTypeName189(contents.Type); !ok {
		return uses, 0
	}
	return uses, contents.Type
}

func bottomlessSet189(item *game.Item, uses, milkType int) {
	held := clampInt189(uses, 0, bottomlessMax189)
	if held > 0 {
		item.SetID(bottomlessFilledID189)
		raw, _ := json.Marshal(bottomlessContents189{Uses: held, Type: milkType})
		item.SetMetaValue(bottomlessMeta189, raw)
	} else {
		item.SetID(bottomlessEmptyID189)
		item.SetMetaValue(bottomlessMeta189, nil)
	}
}

// bottomlessSlot189 finds a bucket slot matching id+meta
// (the DairyCow bucket value), or -1.
func bottomlessSlot189(p *game.Player, bucket game.Item) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	wantUses, wantType := bottomlessContentsOf189(bucket)
	for slot, item := range p.Inventory().Items() {
		if item.ID() != bucket.ID() {
			continue
		}
		if uses, milkType := bottomlessContentsOf189(item); uses == wantUses && milkType == wantType {
			return slot
		}
	}
	return -1
}

func bottomlessConfirm189(p *game.Player, warning, title, yes, no string, accept func()) {
	option := game.NewOptionDialogue(1, recoilOptionAction{fn: func(chosen game.DialogueOption) {
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		if chosen == 1 {
			accept()
		}
	}}, yes, no)
	option.SetTitle(title)
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, bottomlessFilledID189, warning)).
			Add(option))
	}
}

func bottomlessCheck189(p *game.Player, slot int) {
	item := p.Inventory().ItemAt(slot)
	uses, milkType := bottomlessContentsOf189(item)
	if milkType == 0 {
		dialogueBox188(p, game.NewItemStatementDialogue(0, bottomlessEmptyID189,
			"Your milk bucket is currently empty."))
		return
	}
	name, _ := milkTypeName189(milkType)
	dialogueBox188(p, game.NewItemStatementDialogue(0, bottomlessFilledID189,
		fmt.Sprintf("Your bottomless milk bucket is currently holding %s of %s.",
			plural189(uses, "use"), name)))
}

func plural189(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%s %s", comma189(n), noun)
	}
	return fmt.Sprintf("%s %ss", comma189(n), noun)
}

func bottomlessPour189(p *game.Player, slot, milkType, wanted int) {
	inv := p.Inventory()
	if inv == nil || slot < 0 || slot >= len(inv.Items()) {
		return
	}
	bucket := inv.ItemAt(slot)
	if bucket.ID() != bottomlessFilledID189 && bucket.ID() != bottomlessEmptyID189 {
		return
	}
	uses, own := bottomlessContentsOf189(bucket)
	if own != 0 && own != milkType {
		return
	}
	count := wanted
	if carried := inv.GetAmount(milkType); count > carried {
		count = carried
	}
	if room := bottomlessMax189 - uses; count > room {
		count = room
	}
	if count < 1 {
		return
	}
	inv.DeleteNumber(milkType, count)
	inv.Adds(bucketID189, count)
	bottomlessSet189(&bucket, uses+count, milkType)
	inv.SetItem(slot, bucket)
	inv.RefreshItems()
	name, _ := milkTypeName189(milkType)
	poured := fmt.Sprintf("%s buckets", comma189(count))
	if count == 1 {
		poured = "a single bucket"
	}
	dialogueBox188(p, game.NewItemStatementDialogue(0, bottomlessFilledID189,
		fmt.Sprintf("You fill your bottomless milk bucket with %s of %s. Your bottomless milk bucket now contains a total of %s.",
			poured, name, plural189(uses+count, "use"))))
}

func bottomlessFill189(p *game.Player, slot, offered int) {
	inv := p.Inventory()
	if inv == nil || slot < 0 || slot >= len(inv.Items()) {
		return
	}
	bucket := inv.ItemAt(slot)
	if bucket.ID() != bottomlessFilledID189 && bucket.ID() != bottomlessEmptyID189 {
		return
	}
	uses, own := bottomlessContentsOf189(bucket)
	var carried []int
	for _, milk := range milkTypes189 {
		if offered != 0 && milk.id != offered {
			continue
		}
		if inv.GetAmount(milk.id) > 0 {
			carried = append(carried, milk.id)
		}
	}
	if len(carried) == 0 {
		p.SendMessage("You don't have any milk to fill your bottomless milk bucket with.")
		return
	}
	milkType := carried[0]
	if own != 0 {
		found := false
		for _, id := range carried {
			if id == own {
				found = true
			}
		}
		if !found {
			p.SendMessage("You don't have any more of this type of milk to fill it with.")
			return
		}
		milkType = own
	}
	if uses >= bottomlessMax189 {
		p.SendMessage("Your bottomless milk bucket is... full.")
		return
	}
	ask := func() {
		if p.Inventory().GetAmount(milkType) > 1 {
			enteredAmount188(p, "How much milk would you like to fill the bucket with?",
				func(count int) { bottomlessPour189(p, slot, milkType, count) })
			return
		}
		bottomlessPour189(p, slot, milkType, 1)
	}
	if own == 0 {
		bottomlessConfirm189(p,
			"If this bucket is emptied later, <col=7f0000>ALL</col> remaining milk inside it will be <col=7f0000>LOST</col>.",
			"Do you wish to proceed?", "Yes.", "No.", ask)
		return
	}
	ask()
}

var BottomlessMilkBucketPlugin = plugins.Plugin{
	Name:        "BottomlessMilkBucket",
	Description: "Bottomless milk bucket: holds up to 10,000 uses of one kind of milk, with Check, Fill and Empty; quests and dairy cows use it a use at a time.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BottomlessMilkBucket", api)
		action := func(option string) plugins.ItemActionHandler {
			return func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				slot := event.Slot
				if p.Inventory() == nil || slot < 0 || slot >= len(p.Inventory().Items()) ||
					p.Inventory().ItemAt(slot).ID() != event.ItemID {
					slot = -1
					if p.Inventory() != nil {
						for i, item := range p.Inventory().Items() {
							if item.ID() == event.ItemID {
								slot = i
								break
							}
						}
					}
				}
				if slot < 0 {
					return true
				}
				switch option {
				case "Check":
					bottomlessCheck189(p, slot)
				case "Fill":
					bottomlessFill189(p, slot, 0)
				case "Empty":
					if p.Inventory().ItemAt(slot).ID() != bottomlessFilledID189 {
						return true
					}
					bottomlessConfirm189(p,
						"If you empty the bucket, you will <col=7f0000>DISCARD</col> all of the milk inside it. <col=7f0000>You will NOT reobtain this milk.</col>",
						"Proceed to discard the contents?",
						"Yes - I acknowledge I'll lose all milk within the bucket.",
						"No - don't proceed.", func() {
							inv := p.Inventory()
							if inv == nil || slot >= len(inv.Items()) ||
								inv.ItemAt(slot).ID() != bottomlessFilledID189 {
								return
							}
							bucket := inv.ItemAt(slot)
							bottomlessSet189(&bucket, 0, 0)
							inv.SetItem(slot, bucket)
							inv.RefreshItems()
							dialogueBox188(p, game.NewItemStatementDialogue(0, bottomlessEmptyID189,
								"You discard the contents of your bottomless milk bucket."))
						})
				}
				return true
			}
		}
		api.OnItemActionNamed("Bottomless milk bucket", map[string]plugins.ItemActionHandler{
			"Check": action("Check"), "Fill": action("Fill"), "Empty": action("Empty"),
		}, nil)
		api.OnItemActionNamed("Bottomless milk bucket (empty)", map[string]plugins.ItemActionHandler{
			"Check": action("Check"), "Fill": action("Fill"),
		}, nil)
		noted := false
		milkOnBucket := func(event *plugins.PluginItemOnItemEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			bucketSlot, milkID := event.UsedWithItemSlot, event.UsedItemID
			if event.UsedItemID == bottomlessFilledID189 || event.UsedItemID == bottomlessEmptyID189 {
				bucketSlot, milkID = event.UsedItemSlot, event.UsedWithItemID
			}
			if _, ok := milkTypeName189(milkID); !ok {
				return false
			}
			bottomlessFill189(event.Player, bucketSlot, milkID)
			return true
		}
		for _, milkName := range []string{"Bucket of milk", "Chocolatey milk", "Milky mixture", "Hangover cure"} {
			api.OnItemOnItemNamed(milkName, "Bottomless milk bucket", milkOnBucket, &plugins.ItemUseFilter{Noted: &noted})
			api.OnItemOnItemNamed(milkName, "Bottomless milk bucket (empty)", milkOnBucket, &plugins.ItemUseFilter{Noted: &noted})
		}
		api.OnItemOnItemNamed("Chocolate dust", "Bottomless milk bucket",
			func(event *plugins.PluginItemOnItemEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				bucketSlot := event.UsedWithItemSlot
				if event.UsedItemID == bottomlessFilledID189 {
					bucketSlot = event.UsedItemSlot
				}
				inv := p.Inventory()
				if inv == nil {
					return false
				}
				bucket := inv.ItemAt(bucketSlot)
				uses, milkType := bottomlessContentsOf189(bucket)
				if bucket.ID() != bottomlessFilledID189 || milkType != 1927 {
					return false
				}
				inv.DeleteNumber(chocolateDustID189, 1)
				bottomlessSet189(&bucket, uses-1, 1927)
				inv.SetItem(bucketSlot, bucket)
				inv.Adds(chocolateyMilkID189, 1)
				inv.RefreshItems()
				dialogueBox188(p, game.NewItemStatementDialogue(0, chocolateyMilkID189,
					"You mix the chocolate into the bucket."))
				return true
			}, &plugins.ItemUseFilter{Noted: &noted})
		api.OnCustomEvent("bottomless-milk:holds", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := request["player"].(*game.Player)
			milkType, _ := request["type"].(int)
			if p == nil || p.Inventory() == nil {
				return
			}
			for _, item := range p.Inventory().Items() {
				if _, held := bottomlessContentsOf189(item); held == milkType && milkType != 0 {
					request["holds"] = true
					return
				}
			}
		})
		api.OnCustomEvent("bottomless-milk:spend", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			if spent, _ := request["spent"].(bool); spent {
				return
			}
			p, _ := request["player"].(*game.Player)
			milkType, _ := request["type"].(int)
			if p == nil || p.Inventory() == nil {
				return
			}
			slot := -1
			if item, ok := request["item"].(game.Item); ok {
				if _, held := bottomlessContentsOf189(item); held == milkType {
					slot = bottomlessSlot189(p, item)
				}
			}
			if slot < 0 {
				for i, item := range p.Inventory().Items() {
					if _, held := bottomlessContentsOf189(item); held == milkType && milkType != 0 {
						slot = i
						break
					}
				}
			}
			if slot < 0 {
				return
			}
			bucket := p.Inventory().ItemAt(slot)
			uses, _ := bottomlessContentsOf189(bucket)
			bottomlessSet189(&bucket, uses-1, milkType)
			p.Inventory().SetItem(slot, bucket)
			p.Inventory().RefreshItems()
			request["spent"] = true
		})
		api.OnCustomEvent("bottomless-milk:fillable", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := request["player"].(*game.Player)
			if p == nil || p.Inventory() == nil {
				return
			}
			for _, item := range p.Inventory().Items() {
				if item.ID() != bottomlessFilledID189 && item.ID() != bottomlessEmptyID189 {
					continue
				}
				uses, milkType := bottomlessContentsOf189(item)
				if milkType != 0 && milkType != 1927 {
					continue
				}
				if uses < bottomlessMax189 {
					request["bucket"] = item
					request["full"] = false
					return
				}
				request["full"] = true
			}
		})
		api.OnCustomEvent("bottomless-milk:add-milk", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := request["player"].(*game.Player)
			bucket, _ := request["bucket"].(game.Item)
			if p == nil || p.Inventory() == nil {
				return
			}
			slot := bottomlessSlot189(p, bucket)
			if slot < 0 {
				return
			}
			current := p.Inventory().ItemAt(slot)
			uses, milkType := bottomlessContentsOf189(current)
			if (milkType != 0 && milkType != 1927) || uses >= bottomlessMax189 {
				return
			}
			bottomlessSet189(&current, uses+1, 1927)
			p.Inventory().SetItem(slot, current)
			p.Inventory().RefreshItems()
			request["added"] = true
			request["full"] = uses+1 >= bottomlessMax189
		})
	},
}

// --- PendantOfAtes --------------------------------------------------------

const (
	pendantChargedID189 = 29893
	pendantInertID189   = 29892
	frozenTearID189     = 29895
	pendantChargesKey   = "pendant-of-ates:charges"
	pendantStatuesAttr  = "pendant-of-ates:statues"
	pendantMaxCharges   = 1000
)

type pendantDestination189 struct {
	label  string
	varbit int
	statue int
	tile   game.Location
	quest  bool
}

var pendantDestinations189 = []pendantDestination189{
	{"Darkfrost", 11175, 54544, game.Location{X: 1491, Y: 3283}, false},
	{"Twilight Temple", 11176, 54547, game.Location{X: 1668, Y: 3222}, false},
	{"Ralos' Rise", 11177, 54550, game.Location{X: 1459, Y: 3138}, false},
	{"North Aldarin", 11178, 54553, game.Location{X: 1426, Y: 2995}, true},
	{"Kastori", 16752, 56918, game.Location{X: 1366, Y: 3086}, false},
	{"Nemus Retreat", 16757, 56921, game.Location{X: 1364, Y: 3277}, false},
}

func pendantCharges189(item game.Item) int {
	if saved, ok := metaInt188(item, pendantChargesKey); ok {
		return clampInt189(saved, 0, pendantMaxCharges)
	}
	return 0
}

func pendantSetCharges189(item *game.Item, charges int) {
	if charges > 0 {
		item.SetID(pendantChargedID189)
		setMetaInt188(item, pendantChargesKey, charges)
	} else {
		item.SetID(pendantInertID189)
		item.SetMetaValue(pendantChargesKey, nil)
	}
}

// pendantLocate189 finds the pendant copy the click named:
// inventory slot, else equipment slot. Returns container
// ("inv"/"eq"), slot, item.
func pendantLocate189(p *game.Player, event *plugins.PluginItemActionEvent) (string, int, game.Item) {
	if event.InterfaceID == game.EquipmentInventoryInterfaceID ||
		event.InterfaceID == game.EquipmentScreenInterfaceID {
		if p.Equipment() != nil {
			if item := p.Equipment().ItemAt(event.Slot); item.ID() == event.ItemID {
				return "eq", event.Slot, item
			}
		}
	}
	if p.Inventory() != nil {
		if item := p.Inventory().ItemAt(event.Slot); item.ID() == event.ItemID {
			return "inv", event.Slot, item
		}
		for slot, item := range p.Inventory().Items() {
			if item.ID() == event.ItemID {
				return "inv", slot, item
			}
		}
	}
	if p.Equipment() != nil {
		for slot, item := range p.Equipment().Items() {
			if item.ID() == event.ItemID {
				return "eq", slot, item
			}
		}
	}
	return "", -1, game.Item{}
}

func pendantWrite189(p *game.Player, container string, slot int, item game.Item) {
	if container == "eq" && p.Equipment() != nil {
		p.Equipment().SetItem(slot, item)
	} else if p.Inventory() != nil {
		p.Inventory().SetItem(slot, item)
	}
	refresh188(p)
}

func pendantTeleport189(p *game.Player, container string, slot int, destination pendantDestination189) {
	item := game.Item{}
	if container == "eq" && p.Equipment() != nil {
		item = p.Equipment().ItemAt(slot)
	} else if p.Inventory() != nil {
		item = p.Inventory().ItemAt(slot)
	}
	if pendantCharges189(item) <= 0 {
		p.SendMessage("Your Pendant of Ates has no charges left.")
		return
	}
	activated := false
	if reader, ok := p.Session.(varbitReader); ok && reader.GetVarbit(destination.varbit) == 1 {
		activated = true
	}
	if !activated {
		p.SendMessage(fmt.Sprintf("You have not activated the statue at %s yet.", destination.label))
		return
	}
	if !game.CheckTeleportReqs(p, destination.tile, 20, "") {
		return
	}
	game.ConfirmTeleport(p, destination.tile, func(carried *game.Item) {
		// Pay from the located copy before the animation.
		current := game.Item{}
		if container == "eq" && p.Equipment() != nil {
			current = p.Equipment().ItemAt(slot)
		} else if p.Inventory() != nil {
			current = p.Inventory().ItemAt(slot)
		}
		if pendantCharges189(current) <= 0 {
			return
		}
		left := pendantCharges189(current) - 1
		pendantSetCharges189(&current, left)
		pendantWrite189(p, container, slot, current)
		if left == 0 {
			p.SendMessage("Your Pendant of Ates has run out of charges.")
		}
		game.Teleport(p, destination.tile, game.TeleportTypeNormal, nil, nil)
	}, 20, game.TeleportConfirmOptions{Item: item.ID()})
}

var PendantOfAtesPlugin = plugins.Plugin{
	Name:        "PendantOfAtes",
	Description: "Charges the Pendant of Ates with frozen tears and teleports to the Ates statues the player has activated, one charge each.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("PendantOfAtes", api)
		api.PersistAttribute(pendantStatuesAttr, 0)
		api.OnCustomEvent("adminpanel:teleport-destinations", func(payload any) {
			request, ok := payload.(map[string]any)
			if !ok {
				return
			}
			list, _ := request["list"].([]any)
			for _, destination := range pendantDestinations189 {
				list = append(list, map[string]any{
					"path": []string{"Jewellery", "Pendant of Ates"},
					"key":  destination.label,
					"name": destination.label,
					"tile": []int{destination.tile.X, destination.tile.Y, destination.tile.Z},
				})
			}
			request["list"] = list
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			saved, _ := p.GetAttribute(pendantStatuesAttr).(int)
			for i, destination := range pendantDestinations189 {
				if !destination.quest && saved&(1<<i) != 0 {
					sendVarbit189(p, destination.varbit, 1, true)
				}
			}
		})
		api.OnObjectInteractionNamed("Statue", map[string]plugins.ObjectInteractionHandler{
			"Activate": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				for i, destination := range pendantDestinations189 {
					if destination.statue == event.ObjectID && !destination.quest {
						p := event.Player
						saved, _ := p.GetAttribute(pendantStatuesAttr).(int)
						p.SetAttribute(pendantStatuesAttr, saved|(1<<i))
						sendVarbit189(p, destination.varbit, 1, true)
						p.SendMessage("You activate the statue. You can now teleport here with a Pendant of Ates.")
						return true
					}
				}
				return false
			},
		})
		charge := func(event *plugins.PluginItemOnItemEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			pendantSlot := event.UsedWithItemSlot
			if event.UsedItemID != frozenTearID189 {
				pendantSlot = event.UsedItemSlot
			}
			inv := p.Inventory()
			if inv == nil {
				return false
			}
			pendant := inv.ItemAt(pendantSlot)
			have := pendantCharges189(pendant)
			if have >= pendantMaxCharges {
				p.SendMessage("Your Pendant of Ates cannot hold any more charges.")
				return true
			}
			added := inv.GetAmount(frozenTearID189)
			if room := pendantMaxCharges - have; added > room {
				added = room
			}
			if added <= 0 {
				return true
			}
			inv.DeleteNumber(frozenTearID189, added)
			pendantSetCharges189(&pendant, have+added)
			inv.SetItem(pendantSlot, pendant)
			refresh188(p)
			p.SendMessage(fmt.Sprintf("You charge your Pendant of Ates with %s. It now has %s.",
				plural189(added, "frozen tear"), plural189(have+added, "charge")))
			return true
		}
		api.OnItemOnItemNamed("Frozen tear", "Pendant of Ates (inert)", charge, nil)
		api.OnItemOnItemNamed("Frozen tear", "Pendant of Ates", charge, nil)
		check := func(event *plugins.PluginItemActionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			_, _, item := pendantLocate189(event.Player, event)
			count := pendantCharges189(item)
			if count > 0 {
				event.Player.SendMessage(fmt.Sprintf("Your Pendant of Ates has %s left.", plural189(count, "charge")))
			} else {
				event.Player.SendMessage("Your Pendant of Ates has no charges.")
			}
			return true
		}
		api.OnItemActionNamed("Pendant of Ates (inert)", map[string]plugins.ItemActionHandler{
			"Check": check,
			"Dismantle": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				inv := p.Inventory()
				if inv == nil || inv.ItemAt(event.Slot).ID() != pendantInertID189 {
					return true
				}
				inv.DeleteAtSlot(event.Slot, 1, true)
				inv.Adds(frozenTearID189, 100)
				p.SendMessage(fmt.Sprintf("You dismantle the pendant and get %s.", plural189(100, "frozen tear")))
				return true
			},
		}, nil)
		handlers := map[string]plugins.ItemActionHandler{
			"Check": check,
			"Rub": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				index := event.SubOpID - 1
				if index < 0 || index >= len(pendantDestinations189) {
					return false
				}
				container, slot, _ := pendantLocate189(event.Player, event)
				if slot < 0 {
					return true
				}
				pendantTeleport189(event.Player, container, slot, pendantDestinations189[index])
				return true
			},
			"Uncharge": func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				container, slot, item := pendantLocate189(p, event)
				count := pendantCharges189(item)
				if count <= 0 || slot < 0 {
					return true
				}
				inv := p.Inventory()
				if inv == nil || (inv.GetAmount(frozenTearID189) == 0 && inv.GetFreeSlots() <= 0) {
					p.SendMessage("You don't have enough inventory space to uncharge the pendant.")
					return true
				}
				pendantSetCharges189(&item, 0)
				pendantWrite189(p, container, slot, item)
				inv.Adds(frozenTearID189, count)
				p.SendMessage(fmt.Sprintf("You uncharge your Pendant of Ates and get back %s.",
					plural189(count, "frozen tear")))
				return true
			},
		}
		for _, destination := range pendantDestinations189 {
			destination := destination
			handlers[destination.label] = func(event *plugins.PluginItemActionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				container, slot, _ := pendantLocate189(event.Player, event)
				if slot < 0 {
					return true
				}
				pendantTeleport189(event.Player, container, slot, destination)
				return true
			}
		}
		api.OnItemActionNamed("Pendant of Ates", handlers, nil)
	},
}

// --- MaxGear --------------------------------------------------------------

type maxGearEntry189 struct {
	slot   int
	id     int
	amount int
	meta   map[string]int
}

var maxGearSets189 = map[string][]maxGearEntry189{
	"melee": {
		{game.HeadSlot, 26382, 1, nil}, {game.CapeSlot, 21295, 1, nil},
		{game.AmuletSlot, 19553, 1, nil}, {game.WeaponSlot, 22324, 1, nil},
		{game.BodySlot, 26384, 1, nil}, {game.ShieldSlot, 22322, 1, nil},
		{game.LegSlot, 26386, 1, nil}, {game.HandsSlot, 22981, 1, nil},
		{game.FeetSlot, 13239, 1, nil}, {game.RingSlot, 25485, 1, nil},
	},
	"range": {
		{game.HeadSlot, 27235, 1, nil}, {game.CapeSlot, 28951, 1, nil},
		{game.AmuletSlot, 19547, 1, nil}, {game.WeaponSlot, 20997, 1, nil},
		{game.BodySlot, 27238, 1, nil}, {game.LegSlot, 27241, 1, nil},
		{game.HandsSlot, 26235, 1, nil}, {game.FeetSlot, 13237, 1, nil},
		{game.RingSlot, 25487, 1, nil}, {game.AmmunitionSlot, 11212, 5000, nil},
	},
	"mage": {
		{game.HeadSlot, 21018, 1, nil}, {game.CapeSlot, 21791, 1, nil},
		{game.AmuletSlot, 12002, 1, nil},
		{game.WeaponSlot, 27275, 1, map[string]int{"tumekens-shadow-charges": 20000}},
		{game.BodySlot, 21021, 1, nil}, {game.LegSlot, 21024, 1, nil},
		{game.HandsSlot, 19544, 1, nil}, {game.FeetSlot, 13235, 1, nil},
		{game.RingSlot, 25486, 1, nil},
	},
}

var maxGearVoidHelms189 = map[string]int{"melee": 11665, "range": 11664, "mage": 11663}

var MaxGearPlugin = plugins.Plugin{
	Name:        "MaxGear",
	Description: "Developer ::maxgear command that banks worn gear and equips best-in-slot melee, ranged or magic sets for boss testing.",
	Register: func(api *plugins.Api) {
		instance.remember("MaxGear", api)
		api.RegisterCommand("maxgear", func(event *game.CommandEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			p := event.Player
			style := ""
			if len(event.Parts) > 1 {
				switch strings.ToLower(event.Parts[1]) {
				case "melee":
					style = "melee"
				case "range", "ranged":
					style = "range"
				case "mage", "magic":
					style = "mage"
				}
			}
			flag := ""
			if len(event.Parts) > 2 {
				flag = strings.ToLower(event.Parts[2])
			}
			if style == "" || (flag != "" && flag != "void") {
				p.SendMessage("Use ::maxgear <melee|range|mage> [void].")
				return true
			}
			withVoid := flag == "void"
			equipment := p.Equipment()
			if equipment != nil {
				for _, item := range equipment.Items() {
					if item.ID() > 0 && item.Amount() > 0 {
						if bank := p.Bank(0); bank != nil {
							bank.Add(item, false)
						}
					}
				}
				equipment.ResetItems()
				for _, entry := range maxGearSets189[style] {
					item := game.NewItem(entry.id, entry.amount)
					for key, value := range entry.meta {
						setMetaInt188(&item, key, value)
					}
					equipment.SetItem(entry.slot, item)
				}
				if withVoid {
					equipment.SetItem(game.HeadSlot, game.NewItem(maxGearVoidHelms189[style], 1))
					equipment.SetItem(game.BodySlot, game.NewItem(13072, 1))
					equipment.SetItem(game.LegSlot, game.NewItem(13073, 1))
					equipment.SetItem(game.HandsSlot, game.NewItem(8842, 1))
				}
				equipment.RefreshItems()
			}
			if p.GetCombat() != nil {
				p.GetCombat().SetSpecialActivated(false)
			}
			game.SetAutocast(p, nil)
			game.AssignWeaponInterface(p)
			p.Flags = p.Flags.Set(game.FlagAppearance)
			message := fmt.Sprintf("You put on max %s gear", style)
			if withVoid {
				message += " with elite void"
			}
			p.SendMessage(message + ". Your worn items went to your bank.")
			if p.Skills() != nil {
				for _, skill := range []int{
					game.SkillAttack, game.SkillStrength, game.SkillDefence,
					game.SkillRanged, game.SkillMagic, game.SkillPrayer, game.SkillHitpoints,
				} {
					if p.Skills().MaxLevel(skill) < 99 {
						p.SendMessage("Some combat levels are below 99: ::master sets them all.")
						break
					}
				}
			}
			return true
		}, game.RightsDeveloper, "Wear best-in-slot gear (worn items go to the bank)")
	},
}
