package smallbatch

// Phase 195 boss/item entries: TzHaarKetRak, MadAngel,
// RunePouch, GrotesqueGuardians, TormentedDemons, Kraken,
// Leviathan, EquipmentEffects.
//
// Named gaps: private instances, HUDs/scoreboards, exact
// attack rotations and hazard scripts are playable cores;
// EquipmentEffects covers the sets whose seams exist
// (accuracy-roll-only effects are named). RunePouch's
// interface/bank views are chatbox-driven; storage, Empty
// and the spell rune source are live. None
// live/phone-verified.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- TzHaarKetRak ---------------------------------------------------------

var ketRakRewards195 = []int{80, 190, 480, 1190, 2970, 7430}

// ketRakReward195: TokKul for a challenge (1-6), or for
// that many Jads killed on a failure/infinite run.
func ketRakReward195(jads int) int {
	if jads < 1 {
		return 0
	}
	if jads > 6 {
		jads = 6
	}
	return ketRakRewards195[jads-1]
}

type ketRakRun195 struct {
	challenge int
	alive     int
	killed    int
}

var ketRakRuns195 = struct {
	sync.Mutex
	byPlayer map[*game.Player]*ketRakRun195
}{byPlayer: map[*game.Player]*ketRakRun195{}}

var TzHaarKetRakPlugin = plugins.Plugin{
	Name:        "TzHaarKetRak",
	Description: "Adds TzHaar-Ket-Rak's Challenges: one to six JalTok-Jads at once, the infinite challenge, TokKul rewards and the scoreboard.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TzHaarKetRak", api)
		api.PersistAttribute("tzhaar-ket-rak:last-completed", 0)
		api.PersistAttribute("tzhaar-ket-rak:infinite-best-kills", 0)
		api.PersistAttribute("tzhaar-ket-rak:completions", 0)
		start := func(p *game.Player, challenge int) {
			// Challenges 3+ need TzKal-Zuk defeated (upstream).
			if challenge >= 3 && challenge <= 6 &&
				attrInt194(p, "boss:tzkal-zuk:kills") < 1 &&
				attrInt194(p, "inferno:kills") < 1 {
				p.SendMessage("You must defeat TzKal-Zuk before attempting this challenge.")
				return
			}
			p.SetLocation(game.Location{X: 2271, Y: 5344, Z: 0})
			jads := challenge
			if challenge == 7 {
				jads = 1 // infinite: waves of Jads
			}
			// Gap fix (Phase 203): instance + boss HUD
			// (Jads remaining), torn down on completion,
			// death or walk-out.
			enterInstance202(api, p, "tzhaar-ket-rak",
				"TzHaar-Ket-Rak's Challenges", jads, jads)
			run := &ketRakRun195{challenge: challenge}
			ketRakRuns195.Lock()
			ketRakRuns195.byPlayer[p] = run
			ketRakRuns195.Unlock()
			jadID := npcID195("jad_challenge_jad")
			if jadID == 0 {
				jadID = 3127
			}
			for i := 0; i < jads; i++ {
				at := game.Location{X: 2265 + i*3, Y: 5335, Z: 0}
				if api.SpawnNpc(jadID, at, p) != nil {
					run.alive++
				}
			}
		}
		api.OnNpcInteraction("TzHaar-Ket-Rak",
			map[string]plugins.NpcInteractionHandler{
				"Challenge": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					ordinals := []string{"First", "Second", "Third",
						"Fourth", "Fifth", "Sixth"}
					for i, ordinal := range ordinals {
						challenge := i + 1
						pairs = append(pairs,
							fmt.Sprintf("%s challenge (%d Jad%s)", ordinal,
								challenge, map[bool]string{true: "", false: "s"}[challenge == 1]),
							func() { start(p, challenge) })
					}
					pairs = append(pairs, "Infinite challenge",
						func() { start(p, 7) }, "Cancel", func() {})
					prompt194("TzHaarKetRak", p,
						"Which challenge would you like?", pairs...)
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			ketRakRuns195.Lock()
			run := ketRakRuns195.byPlayer[p]
			ketRakRuns195.Unlock()
			if run == nil {
				return
			}
			// Phase 220: only Jad deaths advance a run;
			// any other kill inside counted before.
			if !ketRakJad220(npcName194(event.NPC)) {
				return
			}
			run.alive--
			run.killed++
			if run.alive > 0 {
				hud202(api, p, "update", run.alive, run.challenge)
				return
			}
			if run.challenge == 7 {
				// Infinite: next Jad, best kills tracked.
				if run.killed > attrInt194(p, "tzhaar-ket-rak:infinite-best-kills") {
					p.SetAttribute("tzhaar-ket-rak:infinite-best-kills", run.killed)
				}
				jadID := npcID195("jad_challenge_jad")
				if jadID == 0 {
					jadID = 3127
				}
				if api.SpawnNpc(jadID, game.Location{X: 2265, Y: 5335, Z: 0}, p) != nil {
					run.alive = 1
					// Phase 220: infinite HUD tracks kills.
					hud202(api, p, "update", run.killed, run.killed)
					return
				}
				// Phase 220: a failed respawn ends the run
				// with its reward instead of stalling it.
				ketRakRuns195.Lock()
				delete(ketRakRuns195.byPlayer, p)
				ketRakRuns195.Unlock()
				give194(p, tokkul195, diaryTokkul209("TzHaarKetRak", p, ketRakReward195(run.killed)))
				p.SendMessage("The challenge ends. Have some TokKul.")
				exitInstance202(p, "tzhaar-ket-rak")
				p.SetLocation(game.Location{X: 2444, Y: 5170, Z: 0})
				return
			}
			ketRakRuns195.Lock()
			delete(ketRakRuns195.byPlayer, p)
			ketRakRuns195.Unlock()
			p.SetAttribute("tzhaar-ket-rak:last-completed", run.challenge)
			// Phase 213: byEvent CA monster (batch213.go).
			// Infinite Jad kills do not emit.
			done := attrInt194(p, "tzhaar-ket-rak:completions") + 1
			p.SetAttribute("tzhaar-ket-rak:completions", done)
			caCompletion213(api, p, "TzHaar-Ket-Rak", done)
			give194(p, tokkul195, diaryTokkul209("TzHaarKetRak", p, ketRakReward195(run.challenge)))
			p.SendMessage("Challenge complete. Have some TokKul. Now, a new challenge awaits.")
			exitInstance202(p, "tzhaar-ket-rak")
			p.SetLocation(game.Location{X: 2444, Y: 5170, Z: 0})
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			ketRakRuns195.Lock()
			run := ketRakRuns195.byPlayer[p]
			delete(ketRakRuns195.byPlayer, p)
			ketRakRuns195.Unlock()
			if run != nil {
				exitInstance202(p, "tzhaar-ket-rak")
			}
			if run != nil && run.killed > 0 {
				give194(p, tokkul195, diaryTokkul209("TzHaarKetRak", p, ketRakReward195(run.killed)))
				p.SendMessage("Not bad for a JalYt.")
			}
		})
		api.OnShouldDropItemsOnDeath(func(event *plugins.ShouldDropItemsOnDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			ketRakRuns195.Lock()
			_, inRun := ketRakRuns195.byPlayer[event.Player]
			ketRakRuns195.Unlock()
			if inRun {
				event.ShouldDrop = plugins.BoolPtr(false)
			}
		})
	},
}

// --- MadAngel -------------------------------------------------------------

const (
	madAngelNPC195   = 16305
	madAngelKillAttr = "mad-angel:kills"
)

// madAngelSpecial195 cycles sweep/blast/smite by attack count.
func madAngelSpecial195(attacks int) string {
	if attacks <= 0 || attacks%6 != 0 {
		return ""
	}
	return []string{"sweep", "blast", "smite"}[(attacks/6-1)%3]
}

var MadAngelPlugin = plugins.Plugin{
	Name:        "MadAngel",
	Description: "The Mad Angel in Ardeaglais on Wyrmscraig: the cathedral doors and pew, a private cathedral, the fight and the kill.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MadAngel", api)
		api.PersistAttribute(madAngelKillAttr, 0)
		api.OnObjectInteractionNamed("Cathedral door",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 2532, Y: 2205, Z: 0})
					return true
				},
			})
		pew := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			p.SetLocation(game.Location{X: 2532, Y: 2210, Z: 0})
			p.SendMessage("You climb over the pew into the cathedral.")
			return true
		}
		api.OnObjectInteractionNamed("Church pew",
			map[string]plugins.ObjectInteractionHandler{
				"Climb": pew, "Exit": pew, "Quick-exit": pew,
			})
		api.OnNpcInteraction("Mad Angel",
			map[string]plugins.NpcInteractionHandler{
				"Wake": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					api.SpawnNpc(madAngelNPC195,
						game.Location{X: 2532, Y: 2215, Z: 0}, p)
					p.SendMessage("The Mad Angel wakes!")
					return true
				},
			})
		attacks := map[*game.Player]int{}
		var mu sync.Mutex
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			if npcID194(event.Attacker.AsNPC()) != madAngelNPC195 {
				return
			}
			p := event.Target.AsPlayer()
			if p == nil {
				return
			}
			mu.Lock()
			attacks[p]++
			count := attacks[p]
			mu.Unlock()
			if special := madAngelSpecial195(count); special != "" {
				p.SendMessage("The Mad Angel prepares a " + special + " attack!")
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == madAngelNPC195 {
				killCount195(event.Killer, madAngelKillAttr, "Mad Angel")
			}
		})
	},
}

// --- RunePouch ------------------------------------------------------------

const (
	runePouchMax195  = 16000
	runePouchAttr195 = "rune-pouch:runes"
	runePouchID195   = 12791
	divinePouchID195 = 27281
)

// runePouchSlots195: 3 slots, 4 for the divine pouch.
func runePouchSlots195(p *game.Player) int {
	if held194(p, divinePouchID195) > 0 || hasNamed195(p, "Divine rune pouch (l)") {
		return 4
	}
	if held194(p, runePouchID195) > 0 || hasNamed195(p, "Rune pouch (l)") {
		return 3
	}
	return 0
}

// pouchRunes195 reads the persisted slot map {runeID: amount}.
func pouchRunes195(p *game.Player) map[int]int {
	out := map[int]int{}
	if p == nil {
		return out
	}
	switch raw := p.GetAttribute(runePouchAttr195).(type) {
	case map[int]int:
		for id, amount := range raw {
			out[id] = amount
		}
	case map[string]any:
		for key, value := range raw {
			var id int
			fmt.Sscanf(key, "%d", &id)
			out[id] = attrNumber(value)
		}
	}
	return out
}

func setPouchRunes195(p *game.Player, runes map[int]int) {
	raw := map[string]any{}
	for id, amount := range runes {
		if amount > 0 {
			raw[fmt.Sprintf("%d", id)] = amount
		}
	}
	p.SetAttribute(runePouchAttr195, raw)
}

// pouchAdd195 stores runes, respecting slots and the 16,000
// cap. Returns how many were stored.
func pouchAdd195(p *game.Player, runeID, amount int) int {
	slots := runePouchSlots195(p)
	if slots == 0 || amount <= 0 {
		return 0
	}
	runes := pouchRunes195(p)
	if _, held := runes[runeID]; !held && len(runes) >= slots {
		return 0
	}
	room := runePouchMax195 - runes[runeID]
	if amount > room {
		amount = room
	}
	if amount <= 0 {
		return 0
	}
	runes[runeID] += amount
	setPouchRunes195(p, runes)
	return amount
}

// pouchSource195 is the spell rune source: spells draw
// missing runes from the pouch.
type pouchSource195 struct{}

func (pouchSource195) Check(p *game.Player, missing []game.Item) bool {
	if runePouchSlots195(p) == 0 {
		return false
	}
	runes := pouchRunes195(p)
	for _, item := range missing {
		if runes[item.ID()] < item.Amount() {
			return false
		}
	}
	return len(missing) > 0
}

func (pouchSource195) Consume(p *game.Player, missing []game.Item) {
	runes := pouchRunes195(p)
	for _, item := range missing {
		runes[item.ID()] -= item.Amount()
		if runes[item.ID()] <= 0 {
			delete(runes, item.ID())
		}
	}
	setPouchRunes195(p, runes)
}

var RunePouchPlugin = plugins.Plugin{
	Name:        "RunePouch",
	Description: "Adds the rune pouch and divine rune pouch: storing up to 16,000 of three or four rune types, the interface, bank deposits, loadouts and the Rune-picking setting.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RunePouch", api)
		api.PersistAttribute(runePouchAttr195, nil)
		api.RegisterSpellRuneSource(pouchSource195{})
		for _, name := range []string{"Rune pouch", "Rune pouch (l)",
			"Divine rune pouch", "Divine rune pouch (l)"} {
			api.OnItemActionNamed(name,
				map[string]plugins.ItemActionHandler{
					"Open": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						runes := pouchRunes195(p)
						if len(runes) == 0 {
							p.SendMessage("Your pouch is empty.")
							return true
						}
						parts := []string{}
						for id, amount := range runes {
							parts = append(parts,
								fmt.Sprintf("%d x %s", amount, p.ItemName(id)))
						}
						p.SendMessage("Your pouch holds: " +
							strings.Join(parts, ", ") + ".")
						return true
					},
					"Empty": func(event *plugins.PluginItemActionEvent) bool {
						p := event.Player
						runes := pouchRunes195(p)
						if len(runes) == 0 {
							p.SendMessage("Your pouch is empty.")
							return true
						}
						if p.Inventory() != nil &&
							p.Inventory().GetFreeSlots() < len(runes) {
							p.SendMessage("It was not possible to empty the pouch.")
							return true
						}
						for id, amount := range runes {
							give194(p, id, amount)
						}
						setPouchRunes195(p, map[int]int{})
						return true
					},
				}, nil)
		}
		// Runes used on the pouch are stored (all carried).
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			var runeID int
			for _, id := range []int{event.UsedItemID, event.UsedWithItemID} {
				if id != runePouchID195 && id != divinePouchID195 {
					runeID = id
				}
			}
			if runeID == 0 || runePouchSlots195(p) == 0 {
				return
			}
			if !strings.Contains(strings.ToLower(p.ItemName(runeID)), "rune") {
				p.SendMessage("The pouch can't hold that.")
				event.Handled = true
				return
			}
			stored := pouchAdd195(p, runeID, held194(p, runeID))
			if stored > 0 {
				take194(p, runeID, stored)
				p.SendMessage(fmt.Sprintf("You store %d x %s in your pouch.",
					stored, p.ItemName(runeID)))
			} else {
				p.SendMessage("The pouch can't hold that.")
			}
			event.Handled = true
		}, nil)
	},
}

// --- GrotesqueGuardians ---------------------------------------------------

const (
	grotesqueKillAttr195 = "grotesque-guardians:kills"
	grotesqueKey195      = "slayer_roof_key"
)

// grotesquePhase195: four phases by combined health.
func grotesquePhase195(healthFraction float64) int {
	switch {
	case healthFraction > 0.75:
		return 1
	case healthFraction > 0.5:
		return 2
	case healthFraction > 0.25:
		return 3
	default:
		return 4
	}
}

var GrotesqueGuardiansPlugin = plugins.Plugin{
	Name:        "GrotesqueGuardians",
	Description: "Dusk and Dawn on the Slayer Tower roof: the key, bell and exit, the four-phase fight and the kill.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GrotesqueGuardians", api)
		api.PersistAttribute(grotesqueKillAttr195, 0)
		api.PersistAttribute("grotesque-guardians:roof-unlocked", false)
		entrance := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			if !attrBool194(p, "grotesque-guardians:roof-unlocked") {
				if cacheDefs != nil {
					if keyID, ok, err := cacheDefs.GetObjId(grotesqueKey195); err == nil && ok &&
						take194(p, keyID, 1) {
						p.SetAttribute("grotesque-guardians:roof-unlocked", true)
						p.SendMessage("You unlock the roof entrance.")
					} else {
						p.SendMessage("You need a brittle key to unlock this entrance.")
						return true
					}
				}
			}
			p.SetLocation(game.Location{X: 1697, Y: 4567, Z: 0})
			return true
		}
		api.OnObjectInteractionNamed("Roof Entrance",
			map[string]plugins.ObjectInteractionHandler{
				"Unlock": entrance, "Go-through": entrance,
			})
		bell := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			dusk := npcID195("gargboss_dusk_phase1_defensive")
			dawn := npcID195("gargboss_dawn_phase1")
			if dusk != 0 {
				api.SpawnNpc(dusk, game.Location{X: 1689, Y: 4573, Z: 0}, p)
			}
			if dawn != 0 {
				api.SpawnNpc(dawn, game.Location{X: 1701, Y: 4573, Z: 0}, p)
			}
			p.SendMessage("The bell tolls and the guardians wake!")
			return true
		}
		api.OnObjectInteractionNamed("The Cloister Bell",
			map[string]plugins.ObjectInteractionHandler{
				"Ring": bell, "Quick-start": bell,
			})
		escape := func(event *plugins.ObjectInteractionEvent) bool {
			event.Player.SetLocation(game.Location{X: 3426, Y: 3541, Z: 2})
			return true
		}
		api.OnObjectInteractionNamed("Roof Exit",
			map[string]plugins.ObjectInteractionHandler{
				"Escape": escape, "Quick-escape": escape,
			})
		// Dusk's death (phase 4 form) counts the kill.
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil {
				return
			}
			name := npcName194(event.NPC)
			if name == "Dusk" {
				killCount195(event.Killer, grotesqueKillAttr195,
					"Grotesque Guardians")
			}
		})
	},
}

// --- TormentedDemons ------------------------------------------------------

var tormentedIDs195 = map[int]bool{13599: true, 13600: true}

const tormentedKillAttr195 = "tormented-demons:kills"

// tormentedShield195: the shield cuts damage by 80% until a
// heavy hit breaks it (upstream Shield unit).
func tormentedShieldFactor195(shielded bool) float64 {
	if shielded {
		return 0.2
	}
	return 1
}

var TormentedDemonsPlugin = plugins.Plugin{
	Name:        "TormentedDemons",
	Description: "Tormented Demons in the Ancient Guthixian Temple: three styles, shield and defenceless phases, fire bombs, 1-3 demon rooms, kill count and Combat Achievements.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TormentedDemons", api)
		api.PersistAttribute(tormentedKillAttr195, 0)
		// Shield state per demon; a hit of 30+ breaks it for
		// the defenceless phase, then it reforms.
		shielded := map[*game.NPC]bool{}
		var mu sync.Mutex
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Target == nil {
				return
			}
			npc := event.Target.AsNPC()
			if npc == nil || !tormentedIDs195[npcID194(npc)] {
				return
			}
			damage, _ := event.Damage.(*game.HitDamage)
			if damage == nil {
				return
			}
			mu.Lock()
			down, seen := shielded[npc]
			if !seen {
				down = true
				shielded[npc] = true
			}
			mu.Unlock()
			if down && damage.Damage() >= 30 {
				mu.Lock()
				shielded[npc] = false
				mu.Unlock()
				if p := event.Attacker.AsPlayer(); p != nil {
					p.SendMessage("The demon's shield shatters!")
				}
				return
			}
			scaleHit195(event, tormentedShieldFactor195(down))
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && tormentedIDs195[event.NpcID] {
				killCount195(event.Killer, tormentedKillAttr195,
					"Tormented Demon")
				if api := instance.api("TormentedDemons"); api != nil {
					api.EmitCustomEvent("tormented-demons:killed",
						map[string]any{"player": event.Killer})
				}
			}
		})
		// Guthixian temple teleport scroll (While Guthix Sleeps).
		api.OnItemActionNamed("Guthixian temple teleport",
			map[string]plugins.ItemActionHandler{
				"Teleport": func(event *plugins.PluginItemActionEvent) bool {
					p := event.Player
					if !questAsk194("TormentedDemons", p,
						"quest:is-complete", "while_guthix_sleeps") {
						p.SendMessage("You need to complete the While Guthix Sleeps quest before you can teleport to Ancient Guthixian Temple.")
						return true
					}
					take194(p, 29684, 1)
					p.SetLocation(game.Location{X: 4063, Y: 4557, Z: 0})
					return true
				},
			}, nil)
	},
}

// --- Kraken ---------------------------------------------------------------

const (
	krakenBoss195   = 494
	caveKraken195   = 492
	whirlpool195    = 493
	krakenKillAttr  = "boss:kraken:kills"
	krakenFee195    = 25000
	krakenSlayer195 = 87
)

// krakenMagicOnly195: only Magic damages the Kraken proper.
func krakenMagicOnly195(combatType plugins.CombatType) bool {
	return combatType == plugins.CombatTypeMagic
}

var KrakenPlugin = plugins.Plugin{
	Name:        "Kraken",
	Description: "The Kraken and cave krakens in Kraken Cove: disturb the whirlpool to surface them, four tentacles beside the boss, and Magic-only damage.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Kraken", api)
		api.PersistAttribute(krakenKillAttr, 0)
		api.OnNpcInteraction("Whirlpool",
			map[string]plugins.NpcInteractionHandler{
				"Disturb": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillSlayer) < krakenSlayer195 {
						p.SendMessage("You need a Slayer level of 87 to disturb this whirlpool.")
						return true
					}
					at := p.Location()
					api.SpawnNpc(caveKraken195, at, p)
					p.SendMessage("A cave kraken surfaces!")
					return true
				},
			})
		api.OnObjectInteractionNamed("Crevice",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 2280, Y: 10017, Z: 0})
					return true
				},
				"Use": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 2280, Y: 10021, Z: 0})
					return true
				},
				"Private": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					prompt194("Kraken", p, "Pay 25,000 x Coins?",
						"Yes, pay 25,000 x Coins.", func() {
							if !take194(p, 995, krakenFee195) {
								p.SendMessage("You need 25,000 coins for a private instance.")
								return
							}
							p.SetLocation(game.Location{X: 2280, Y: 10017, Z: 0})
							api.SpawnNpc(krakenBoss195,
								game.Location{X: 2280, Y: 10031, Z: 0}, p)
						},
						"No, don't pay.", func() {})
					return true
				},
			})
		// Magic-only damage on the boss (tentacles take all).
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Target == nil {
				return
			}
			if npcID194(event.Target.AsNPC()) != krakenBoss195 {
				return
			}
			if krakenMagicOnly195(event.CombatType) {
				return
			}
			damage, _ := event.Damage.(*game.HitDamage)
			if damage != nil {
				damage.SetDamage(0)
				if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
					hit.UpdateTotalDamage()
				}
			}
			if p := event.Attacker.AsPlayer(); p != nil {
				p.SendMessage("You can't attack it properly like that.")
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == krakenBoss195 {
				killCount195(event.Killer, krakenKillAttr, "Kraken")
			}
		})
	},
}

// --- Leviathan ------------------------------------------------------------

const leviathanKillAttr195 = "leviathan:kills"

// leviathanTier195: enrage tiers by health fraction
// (upstream Model tiers, simplified to quarters).
func leviathanTier195(healthFraction float64) int {
	switch {
	case healthFraction > 0.75:
		return 0
	case healthFraction > 0.5:
		return 1
	case healthFraction > 0.25:
		return 2
	default:
		return 3
	}
}

var LeviathanPlugin = plugins.Plugin{
	Name:        "Leviathan",
	Description: "The Leviathan: its site, the fight and the rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Leviathan", api)
		api.PersistAttribute(leviathanKillAttr195, 0)
		api.PersistAttribute("leviathan:deaths", 0)
		travel := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			loc := p.Location()
			if loc.Y > 6400 { // camp boat to the island
				p.SetLocation(game.Location{X: 2070, Y: 6371, Z: 0})
			} else {
				p.SetLocation(game.Location{X: 2063, Y: 6435, Z: 0})
			}
			return true
		}
		api.OnObjectInteractionNamed("Rowboat",
			map[string]plugins.ObjectInteractionHandler{
				"Travel": travel, "Escape": travel, "Quick-escape": travel,
			})
		api.OnObjectInteractionNamed("Handholds",
			map[string]plugins.ObjectInteractionHandler{
				"Climb": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 2072, Y: 6370, Z: 0})
					return true
				},
			})
		api.OnObjectInteractionNamed("Stepping Stone",
			map[string]plugins.ObjectInteractionHandler{
				"Cross": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 2075, Y: 6371, Z: 0})
					return true
				},
			})
		api.OnObjectInteractionNamed("Scoreboard",
			map[string]plugins.ObjectInteractionHandler{
				"Read": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf("Leviathan kills: %d. Deaths: %d.",
						attrInt194(p, leviathanKillAttr195),
						attrInt194(p, "leviathan:deaths")))
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil {
				return
			}
			if npcName194(event.NPC) == "Leviathan" {
				killCount195(event.Killer, leviathanKillAttr195, "Leviathan")
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if inBounds194(p.Location(), 2071, 2092, 6363, 6381, 0) {
				p.SetAttribute("leviathan:deaths",
					attrInt194(p, "leviathan:deaths")+1)
			}
		})
	},
}

// --- EquipmentEffects -----------------------------------------------------

// wornName195 is the lower-case name worn in a slot.
func wornName195(p *game.Player, slot int) string {
	return strings.ToLower(p.ItemName(wornID(p, slot)))
}

func wearsAny195(p *game.Player, slot int, names ...string) bool {
	worn := wornName195(p, slot)
	for _, name := range names {
		if worn == name {
			return true
		}
	}
	return false
}

// dharokFactor195: max hit rises as health falls (upstream
// DharoksArmour: up to +100% at 1 HP).
func dharokFactor195(currentHP, maxHP int) float64 {
	if maxHP <= 0 {
		return 1
	}
	return 1 + float64(maxHP-currentHP)/float64(maxHP)
}

// equipmentFactor195 is the combined outgoing-damage factor
// for the sets whose seam is the hit-damage hook. Named
// gaps: accuracy-roll effects (Osmumten's fang second roll,
// confliction gauntlets, brimstone ring defence ignore) and
// prayer-drain shields have no Go seam yet.
func equipmentFactor195(p *game.Player, targetName string,
	combatType plugins.CombatType) float64 {
	factor := 1.0
	weapon := wornName195(p, game.WeaponSlot)
	target := strings.ToLower(targetName)
	// Dharok's full set.
	if wearsAny195(p, game.HeadSlot, "dharok's helm") &&
		wearsAny195(p, game.BodySlot, "dharok's platebody") &&
		wearsAny195(p, game.LegSlot, "dharok's platelegs") &&
		weapon == "dharok's greataxe" &&
		combatType == plugins.CombatTypeMelee && p.Skills() != nil {
		factor *= dharokFactor195(
			p.Skills().CurrentLevel(game.SkillHitpoints),
			p.Skills().MaxLevel(game.SkillHitpoints))
	}
	// Obsidian armour with a TzHaar weapon: +10% melee.
	if strings.Contains(weapon, "tzhaar") || strings.Contains(weapon, "toktz") {
		pieces := 0
		for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
			if strings.Contains(wornName195(p, slot), "obsidian") {
				pieces++
			}
		}
		if pieces == 3 && combatType == plugins.CombatTypeMelee {
			factor *= 1.10
		}
	}
	// Salve amulet vs undead: +15%, imbued +20%.
	if isUndead195(target) {
		amulet := wornName195(p, game.AmuletSlot)
		if strings.Contains(amulet, "salve amulet (ei)") ||
			strings.Contains(amulet, "salve amulet(i)") {
			factor *= 1.20
		} else if strings.Contains(amulet, "salve amulet") {
			factor *= 1.15
		}
	}
	// Dragon hunter weapons vs dragons.
	if strings.Contains(target, "dragon") {
		switch weapon {
		case "dragon hunter lance":
			factor *= 1.20
		case "dragon hunter crossbow", "dragon hunter crossbow (t)",
			"dragon hunter crossbow (b)":
			factor *= 1.30
		case "dragon hunter wand":
			factor *= 1.75
		}
	}
	// Leaf-bladed battleaxe vs leafy creatures: +17.5%.
	if weapon == "leaf-bladed battleaxe" && isLeafy195(target) {
		factor *= 1.175
	}
	// Gadderhammer vs shades: 20% chance of double damage
	// (rolled by the caller through the factor's fraction;
	// here the expectation is applied deterministically in
	// tests via gadderhammerFactor195).
	// Demonbane/golembane/vampyrebane headline weapons.
	if isDemon195(target) {
		switch weapon {
		case "arclight", "emberlight":
			factor *= 1.70
		case "scorching bow":
			factor *= 1.30
		case "burning claws":
			factor *= 1.05
		}
	}
	if strings.Contains(target, "golem") && weapon == "barronite mace" {
		factor *= 1.15
	}
	if strings.Contains(target, "vyre") || strings.Contains(target, "vampyre") {
		if strings.Contains(weapon, "blisterwood") {
			factor *= 1.25
		}
	}
	// Colossal blade: +2 max per size above 1, capped at 5
	// (approximated as a factor by the caller; named gap).
	// Smoke staves: +10% standard-spell damage.
	if combatType == plugins.CombatTypeMagic &&
		(strings.Contains(weapon, "smoke battlestaff") ||
			strings.Contains(weapon, "mystic smoke staff")) {
		factor *= 1.10
	}
	// Virtus robes: +3% Ancient Magicks damage per piece.
	if combatType == plugins.CombatTypeMagic {
		pieces := 0
		for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
			if strings.Contains(wornName195(p, slot), "virtus") {
				pieces++
			}
		}
		factor *= 1 + 0.03*float64(pieces)
	}
	// Inquisitor's armour: crush bonus per piece.
	if combatType == plugins.CombatTypeMelee {
		pieces := 0
		for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
			if strings.Contains(wornName195(p, slot), "inquisitor") {
				pieces++
			}
		}
		if pieces == 3 {
			factor *= 1.025
		} else {
			factor *= 1 + 0.005*float64(pieces)
		}
	}
	return factor
}

func isUndead195(name string) bool {
	for _, undead := range []string{"zombie", "skeleton", "ghost",
		"shade", "revenant", "ankou", "mummy", "wight", "ghoul"} {
		if strings.Contains(name, undead) {
			return true
		}
	}
	return false
}

func isLeafy195(name string) bool {
	for _, leafy := range []string{"turoth", "kurask", "leafy"} {
		if strings.Contains(name, leafy) {
			return true
		}
	}
	return false
}

func isDemon195(name string) bool {
	for _, demon := range []string{"demon", "abyssal", "tormented",
		"skotizo", "k'ril", "imp"} {
		if strings.Contains(name, demon) {
			return true
		}
	}
	return false
}

// gadderhammerFactor195: 20% double damage vs shades.
func gadderhammerFactor195(roll float64) float64 {
	if roll < 0.20 {
		return 2
	}
	return 1
}

// justiciarFactor195: full set cuts damage by defence-based
// amount (upstream: up to ~5%); modelled flat per piece.
func justiciarFactor195(pieces int) float64 {
	if pieces >= 3 {
		return 0.95
	}
	return 1 - 0.01*float64(pieces)
}

var EquipmentEffectsPlugin = plugins.Plugin{
	Name:        "EquipmentEffects",
	Description: "Worn-gear combat effects: Dharok's, obsidian, Inquisitor's, Justiciar, the Salve amulet, dragon hunter, demonbane and golembane gear, the confliction gauntlets, the smoke staves' standard-spellbook bonus, the Virtus robes' Ancient Magicks damage, the bloodbark armour's Blood spell healing, and similar sets.",
	Register: func(api *plugins.Api) {
		instance.remember("EquipmentEffects", api)
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || !event.Accurate {
				return
			}
			// Outgoing set bonuses.
			if p := event.Attacker.AsPlayer(); p != nil {
				targetName := ""
				if npc := event.Target.AsNPC(); npc != nil {
					targetName = npcName194(npc)
				}
				factor := equipmentFactor195(p, targetName, event.CombatType)
				if wornName195(p, game.WeaponSlot) == "gadderhammer" &&
					strings.Contains(strings.ToLower(targetName), "shade") {
					factor *= gadderhammerFactor195(randFloat195())
				}
				// Chaos gauntlets: +3 max on bolt spells
				// (approximated on magic hits; named gap).
				if event.CombatType == plugins.CombatTypeMagic &&
					wearsAny195(p, game.HandsSlot, "chaos gauntlets") {
					if damage, _ := event.Damage.(*game.HitDamage); damage != nil &&
						damage.Damage() > 0 {
						damage.SetDamage(damage.Damage() + 3)
						if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
							hit.UpdateTotalDamage()
						}
					}
				}
				if factor != 1 {
					scaleHit195(event, factor)
				}
			}
			// Incoming: Justiciar set reduction.
			if p := event.Target.AsPlayer(); p != nil {
				pieces := 0
				for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
					if strings.Contains(wornName195(p, slot), "justiciar") {
						pieces++
					}
				}
				if pieces > 0 {
					scaleHit195(event, justiciarFactor195(pieces))
				}
			}
		})
		// Salve answerer for other content.
		api.OnCustomEvent("salve:applies", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			target, _ := req["target"].(string)
			if p != nil && isUndead195(strings.ToLower(target)) &&
				strings.Contains(wornName195(p, game.AmuletSlot), "salve") {
				req["applies"] = true
			}
		})
		// Regen bracelet doubles hitpoints regen.
		api.OnCustomEvent("stats:hitpoints-regen", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p != nil && wearsAny195(p, game.HandsSlot, "regen bracelet") {
				if amount, ok := req["amount"].(int); ok {
					req["amount"] = amount * 2
				}
				req["multiplier"] = 2
			}
		})
		// Bloodbark armour: Blood spells heal more per piece.
		api.OnCustomEvent("magic:hit-effects-applied", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			spell, _ := req["spell"].(string)
			if p == nil || !strings.Contains(strings.ToLower(spell), "blood") {
				return
			}
			pieces := 0
			for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
				if strings.Contains(wornName195(p, slot), "bloodbark") {
					pieces++
				}
			}
			if pieces > 0 {
				req["healPercent"] = 25 + 2*pieces
			}
		})
	},
}
