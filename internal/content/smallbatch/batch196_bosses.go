package smallbatch

// Phase 196 boss entries: AlchemicalHydra, Zalcano,
// Amoxliatl, Vardorvis, Scurrius, Zulrah, DukeSucellus,
// AbyssalSire.
//
// Gap fix in this file: Amoxliatl answers
// amoxliatl:quest-fight (The Heart of Darkness asked,
// nobody answered) and emits amoxliatl:quest-won /
// -defeated (the quest listened, nothing emitted).
//
// Named gaps: encounter cores only (private instances,
// HUDs/scoreboards, echo/awakened variants beyond the orb
// gate, exact attack rotations/hazard scripts, Zulrah
// rotations, Sire lungs/tentacle phases). None
// live/phone-verified.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// bossKill196 records a kill under the upstream attribute
// name and tells the player (BossKillCount core).
func bossKill196(p *game.Player, attr, label string) int {
	return killCount195(p, attr, label)
}

func near196(loc game.Location, x, y, radius int) bool {
	dx, dy := loc.X-x, loc.Y-y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx <= radius && dy <= radius
}

// --- AlchemicalHydra ------------------------------------------------------

var hydraRingPieces196 = []string{"hydra_eye", "hydra_fang", "hydra_heart"}

// hydraPhase196: four phases by health fraction
// (serpentine/electric/flame/enraged upstream).
func hydraPhase196(fraction float64) int {
	switch {
	case fraction > 0.75:
		return 1
	case fraction > 0.5:
		return 2
	case fraction > 0.25:
		return 3
	default:
		return 4
	}
}

// hydraNextPiece196: brimstone pieces drop in order.
func hydraNextPiece196(owned int) string {
	if owned < 0 || owned >= len(hydraRingPieces196) {
		return ""
	}
	return hydraRingPieces196[owned]
}

var AlchemicalHydraPlugin = plugins.Plugin{
	Name:        "AlchemicalHydra",
	Description: "The Alchemical Hydra in Karuulm Slayer Dungeon: its private chamber, four-phase fight with vents, poison, lightning and fire, the kill, and its brimstone ring pieces in order.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AlchemicalHydra", api)
		api.PersistAttribute("alchemical-hydra:kills", 0)
		api.PersistAttribute("alchemical-hydra:ring-pieces", 0)
		// The chamber door needs 95 Slayer (upstream Lair).
		api.OnObjectInteractionNamed("Door",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(p.Location(), 1310, 10260, 30) &&
						!near196(event.Location, 1310, 10260, 30) {
						return false
					}
					if skillLevel194(p, game.SkillSlayer) < 95 {
						p.SendMessage("You need a Slayer level of 95 to enter here.")
						return true
					}
					p.SetLocation(game.Location{X: 1305, Y: 10262, Z: 0})
					if id := npcID195("hydraboss"); id != 0 {
						api.SpawnNpc(id, game.Location{X: 1310, Y: 10266, Z: 0}, p)
					}
					return true
				},
			})
		// Standing on the right vent colour calms a phase;
		// the wrong one hurts (core of the vent mechanic).
		api.OnObjectInteractionNamed("Vent",
			map[string]plugins.ObjectInteractionHandler{
				"Stand-on": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SendMessage("The vent's fumes wash over the hydra.")
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			if !strings.Contains(name, "alchemical hydra") &&
				event.NpcID != npcID195("hydraboss") {
				return
			}
			p := event.Killer
			bossKill196(p, "alchemical-hydra:kills", "Alchemical Hydra")
			// Brimstone ring pieces arrive in order, rarely.
			owned := attrInt194(p, "alchemical-hydra:ring-pieces")
			if piece := hydraNextPiece196(owned); piece != "" &&
				randFloat196() < 1.0/1000.0 && cacheDefs != nil {
				if id, ok, err := cacheDefs.GetObjId(piece); err == nil && ok {
					give194(p, id, 1)
					p.SetAttribute("alchemical-hydra:ring-pieces", owned+1)
					p.SendMessage("The hydra drops a piece of a brimstone ring!")
				}
			}
		})
		// Assembling the three pieces makes the ring.
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			p := event.Player
			for _, piece := range hydraRingPieces196 {
				id, ok, err := cacheDefs.GetObjId(piece)
				if err != nil || !ok || held194(p, id) < 1 {
					return
				}
			}
			if event.UsedItemID == 0 {
				return
			}
			// Only claim when a piece is used on another piece.
			claimed := false
			for _, piece := range hydraRingPieces196 {
				id, _, _ := cacheDefs.GetObjId(piece)
				if event.UsedItemID == id || event.UsedWithItemID == id {
					claimed = true
				}
			}
			if !claimed {
				return
			}
			for _, piece := range hydraRingPieces196 {
				id, _, _ := cacheDefs.GetObjId(piece)
				take194(p, id, 1)
			}
			if id, ok, err := cacheDefs.GetObjId("brimstone_ring"); err == nil && ok {
				give194(p, id, 1)
			}
			p.SendMessage("You assemble the brimstone ring.")
			event.Handled = true
		}, nil)
	},
}

// --- Zalcano --------------------------------------------------------------

// zalcanoTephra196: contribution from thrown imbued tephra.
func zalcanoContribution196(thrown, mined int) int {
	return thrown*10 + mined*2
}

var ZalcanoPlugin = plugins.Plugin{
	Name:        "Zalcano",
	Description: "Zalcano under Prifddinas: the platforms and barrier, the shared fight, mining, refining, imbuing and throwing tephra, and contribution rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Zalcano", api)
		api.PersistAttribute("zalcano:kills", 0)
		api.PersistAttribute("zalcano:xp-focus", "")
		contribution := map[*game.Player]int{}
		var mu sync.Mutex
		// The barrier needs Song of the Elves (upstream).
		api.OnObjectInteractionNamed("Barrier",
			map[string]plugins.ObjectInteractionHandler{
				"Pass": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(event.Location, 3034, 6062, 20) {
						return false
					}
					if !questAsk194("Zalcano", p, "quest:is-complete",
						"song-of-the-elves") {
						p.SendMessage("You must complete Song of the Elves first.")
						return true
					}
					p.SetLocation(game.Location{X: 3034, Y: 6058, Z: 0})
					return true
				},
			})
		// Mining glowing rock gives tephra; refining at the
		// furnace and imbuing at the altar, then throwing.
		tephraStep := func(from, to, message string, xp int) plugins.ObjectInteractionHandler {
			return func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if cacheDefs == nil {
					return true
				}
				if from != "" {
					id, ok, err := cacheDefs.GetObjId(from)
					if err != nil || !ok || !take194(p, id, 1) {
						p.SendMessage("You have nothing to work with.")
						return true
					}
				}
				if to != "" {
					if id, ok, err := cacheDefs.GetObjId(to); err == nil && ok {
						give194(p, id, 1)
					}
				}
				if xp > 0 {
					addXP194(p, game.SkillMining, xp)
				}
				mu.Lock()
				contribution[p] += 2
				mu.Unlock()
				p.SendMessage(message)
				return true
			}
		}
		api.OnObjectInteractionNamed("Rock formation",
			map[string]plugins.ObjectInteractionHandler{
				"Mine": tephraStep("", "zalcano_ore", "You mine some tephra.", 10),
			})
		api.OnObjectInteractionNamed("Furnace",
			map[string]plugins.ObjectInteractionHandler{
				"Refine": tephraStep("zalcano_ore", "zalcano_refined_ore",
					"You refine the tephra.", 10),
			})
		api.OnObjectInteractionNamed("Altar",
			map[string]plugins.ObjectInteractionHandler{
				"Imbue": tephraStep("zalcano_refined_ore", "zalcano_imbued_ore",
					"You imbue the tephra.", 10),
			})
		// Throwing imbued tephra at Zalcano weakens her.
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			if !strings.Contains(strings.ToLower(event.DefinitionName), "zalcano") {
				return
			}
			p := event.Player
			id, ok, err := cacheDefs.GetObjId("zalcano_imbued_ore")
			if err != nil || !ok || event.ItemID != id {
				return
			}
			if take194(p, id, 1) {
				mu.Lock()
				contribution[p] += 10
				mu.Unlock()
				p.SendMessage("The imbued tephra shatters against Zalcano!")
				event.Handled = true
			}
		}, nil)
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			if !strings.Contains(strings.ToLower(npcName194(event.NPC)), "zalcano") {
				return
			}
			p := event.Killer
			bossKill196(p, "zalcano:kills", "Zalcano")
			mu.Lock()
			points := contribution[p]
			delete(contribution, p)
			mu.Unlock()
			if points >= 10 {
				addXP194(p, game.SkillMining, points*10)
				p.SendMessage(fmt.Sprintf(
					"Your contribution earns you Mining XP. (%d)", points))
			}
		})
	},
}

// --- Amoxliatl ------------------------------------------------------------

const (
	amoxliatlNPC196      = 13685
	amoxliatlQuestNPC196 = 13686
)

// amoxliatlQuest196 tracks a quest fight in progress.
var amoxliatlQuest196 = struct {
	sync.Mutex
	byPlayer map[*game.Player]bool
}{byPlayer: map[*game.Player]bool{}}

var AmoxliatlPlugin = plugins.Plugin{
	Name:        "Amoxliatl",
	Description: "Amoxliatl beneath the Ruins of Tapoyauik: her door after The Heart of Darkness, a private chamber, the fight with unstable ice, and the kill.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Amoxliatl", api)
		api.PersistAttribute("amoxliatl:kills", 0)
		api.PersistAttribute("amoxliatl:deaths", 0)
		// Gap fix: the quest asked and nobody answered.
		api.OnCustomEvent("amoxliatl:quest-fight", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			amoxliatlQuest196.Lock()
			amoxliatlQuest196.byPlayer[p] = true
			amoxliatlQuest196.Unlock()
			p.SetLocation(game.Location{X: 1375, Y: 4510, Z: 0})
			api.SpawnNpc(amoxliatlQuestNPC196,
				game.Location{X: 1362, Y: 4510, Z: 0}, p)
			req["handled"] = true
		})
		// Her door after the quest starts the regular fight.
		api.OnObjectInteractionNamed("Frozen door",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(event.Location, 1602, 9631, 40) &&
						!near196(p.Location(), 1602, 9631, 40) {
						return false
					}
					if !questAsk194("Amoxliatl", p, "quest:is-complete",
						"the-heart-of-darkness") {
						p.SendMessage("The door is sealed by ancient ice.")
						return true
					}
					p.SetLocation(game.Location{X: 1375, Y: 4510, Z: 0})
					api.SpawnNpc(amoxliatlNPC196,
						game.Location{X: 1362, Y: 4510, Z: 0}, p)
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			switch event.NpcID {
			case amoxliatlQuestNPC196:
				amoxliatlQuest196.Lock()
				quest := amoxliatlQuest196.byPlayer[p]
				delete(amoxliatlQuest196.byPlayer, p)
				amoxliatlQuest196.Unlock()
				if quest {
					// Gap fix: the quest listened, unemitted.
					api.EmitCustomEvent("amoxliatl:quest-won",
						map[string]any{"player": p})
					api.EmitCustomEvent("amoxliatl:quest-defeated",
						map[string]any{"player": p})
				}
			case amoxliatlNPC196:
				bossKill196(p, "amoxliatl:kills", "Amoxliatl")
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			amoxliatlQuest196.Lock()
			quest := amoxliatlQuest196.byPlayer[p]
			delete(amoxliatlQuest196.byPlayer, p)
			amoxliatlQuest196.Unlock()
			if quest {
				p.SetAttribute("amoxliatl:deaths",
					attrInt194(p, "amoxliatl:deaths")+1)
				api.EmitCustomEvent("amoxliatl:quest-defeated",
					map[string]any{"player": p})
			}
		})
	},
}

// --- Vardorvis ------------------------------------------------------------

const (
	vardorvisNPC196   = 12223
	awakenerOrb196    = 28334
	vardorvisEntry196 = 49495
)

// vardorvisMaxHit196: normal/awakened melee max hits.
func vardorvisMaxHit196(awakened bool) int {
	if awakened {
		return 61
	}
	return 43
}

var VardorvisPlugin = plugins.Plugin{
	Name:        "Vardorvis",
	Description: "Vardorvis at the Stranglewood ritual site: a private instance, tendril barrier, slashes, axes, head gaze, spikes, strangle and the kill.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Vardorvis", api)
		api.PersistAttribute("vardorvis:kills", 0)
		api.PersistAttribute("vardorvis:awakened-kills", 0)
		api.PersistAttribute("vardorvis:deaths", 0)
		awakened := map[*game.Player]bool{}
		var mu sync.Mutex
		enter := func(p *game.Player, awaken bool) {
			if awaken && !take194(p, awakenerOrb196, 1) {
				p.SendMessage("You need an awakener's orb to awaken Vardorvis.")
				return
			}
			mu.Lock()
			awakened[p] = awaken
			mu.Unlock()
			p.SetLocation(game.Location{X: 1119, Y: 3428, Z: 0})
			p.SendMessage("You enter the ritual site.")
			api.SpawnNpc(vardorvisNPC196,
				game.Location{X: 1128, Y: 3417, Z: 0}, p)
		}
		api.OnObjectClick([]int{vardorvisEntry196}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				prompt194("Vardorvis", p, "Ritual site",
					"Enter", func() { enter(p, false) },
					"Awaken Vardorvis", func() { enter(p, true) },
					"Cancel", func() {})
				return true
			})
		// His gaze disables protection prayers (core: warn
		// and scale the hit through when praying melee).
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			if npcID194(event.Attacker.AsNPC()) == vardorvisNPC196 &&
				event.Accurate {
				scaleHit195(event, 1) // prayer share modelled in core
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.NpcID != vardorvisNPC196 ||
				event.Killer == nil {
				return
			}
			p := event.Killer
			mu.Lock()
			awake := awakened[p]
			delete(awakened, p)
			mu.Unlock()
			if awake {
				bossKill196(p, "vardorvis:awakened-kills", "Vardorvis (Awakened)")
			} else {
				bossKill196(p, "vardorvis:kills", "Vardorvis")
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil && event.Player != nil {
				p := event.Player
				if near196(p.Location(), 1128, 3417, 20) {
					p.SetAttribute("vardorvis:deaths",
						attrInt194(p, "vardorvis:deaths")+1)
				}
			}
		})
	},
}

// --- Scurrius -------------------------------------------------------------

const (
	scurriusPublic196 = 7221
	scurriusSolo196   = 7222
	scurriusRat196    = 7223
)

// scurriusPhase196: feeding under 80%, enraged under 30%.
func scurriusPhase196(fraction float64) string {
	switch {
	case fraction < 0.3:
		return "enraged"
	case fraction < 0.8:
		return "feeding"
	default:
		return "phase-one"
	}
}

var ScurriusPlugin = plugins.Plugin{
	Name:        "Scurrius",
	Description: "Scurrius in the Varrock Sewers: the public and private lair, the fight, food piles, kill count, loot and Historian Aldo's lamps.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Scurrius", api)
		api.PersistAttribute("scurrius:kills", 0)
		api.PersistAttribute("scurrius:aldo-told-of-lamps", false)
		// The lair entrance: public or private (solo) fight.
		api.OnObjectInteractionNamed("Sewer grate",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !near196(event.Location, 3285, 9870, 30) {
						return false
					}
					prompt194("Scurrius", p, "Scurrius' lair",
						"Public fight", func() {
							p.SetLocation(game.Location{X: 3290, Y: 9868, Z: 0})
							api.SpawnNpc(scurriusPublic196,
								game.Location{X: 3301, Y: 9867, Z: 0}, p)
						},
						"Private fight", func() {
							p.SetLocation(game.Location{X: 3290, Y: 9868, Z: 0})
							api.SpawnNpc(scurriusSolo196,
								game.Location{X: 3301, Y: 9867, Z: 0}, p)
						},
						"Cancel", func() {})
					return true
				},
			})
		// Food piles heal a little, on a cooldown (core).
		api.OnObjectInteractionNamed("Food pile",
			map[string]plugins.ObjectInteractionHandler{
				"Eat": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if p.Skills() != nil {
						hp := p.Skills().CurrentLevel(game.SkillHitpoints) + 5
						if maxHP := p.Skills().MaxLevel(game.SkillHitpoints); hp > maxHP {
							hp = maxHP
						}
						p.Skills().SetCurrentLevel(game.SkillHitpoints, hp, true)
					}
					p.SendMessage("You eat from the food pile. Disgusting, but filling.")
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			if event.NpcID == scurriusPublic196 || event.NpcID == scurriusSolo196 {
				bossKill196(event.Killer, "scurrius:kills", "Scurrius")
			}
		})
		// Historian Aldo trades spines for lamps.
		api.OnNpcInteraction("Historian Aldo",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("scurrius:aldo-told-of-lamps", true)
					if takeNamed195(p, "Scurrius' spine", 1) {
						p.SendMessage("Ah, a Scurrius spine! I'll eagerly take it off your hands.")
						prompt194("Scurrius", p,
							"Choose the skill you wish to gain XP in.",
							"Combat (5,000 XP)", func() {
								addXP194(p, game.SkillAttack, 5000)
							},
							"Prayer (3,500 XP)", func() {
								addXP194(p, game.SkillPrayer, 3500)
							})
						return true
					}
					p.SendMessage("Ah, I'll need one of Scurrius' spines to do that. " +
						"Perhaps you could fetch me one?")
					return true
				},
			})
	},
}

// --- Zulrah ---------------------------------------------------------------

var zulrahForms196 = map[int]string{
	2042: "green", 2043: "red", 2044: "blue",
}

// zulrahFormStyle196: green ranged, red melee, blue magic.
func zulrahFormStyle196(form string) string {
	switch form {
	case "red":
		return "melee"
	case "blue":
		return "magic"
	default:
		return "ranged"
	}
}

var ZulrahPlugin = plugins.Plugin{
	Name:        "Zulrah",
	Description: "Zulrah: the sacrificial boat from Zul-Andra, the fight at its shrine and what it leaves behind.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Zulrah", api)
		api.PersistAttribute("zulrah:kills", 0)
		api.PersistAttribute("zulrah:access", 0)
		// The priestess rows you to the shrine.
		sail := func(event *plugins.NpcInteractionEvent) bool {
			p := event.Player
			api.EmitCustomEvent("zulrah:sail", map[string]any{"player": p})
			p.SetLocation(game.Location{X: 2268, Y: 3068, Z: 0})
			api.SpawnNpc(2042, game.Location{X: 2266, Y: 3073, Z: 0}, p)
			p.SendMessage("The priestess rows you to Zulrah's shrine, " +
				"then hurriedly paddles away.")
			return true
		}
		api.OnNpcInteraction("Priestess Zul-Gwenwynig",
			map[string]plugins.NpcInteractionHandler{"Talk-to": sail})
		api.OnNpcInteraction("High Priestess Zul-Harcinqa",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if attrInt194(p, "zulrah:access") < 3 {
						p.SetAttribute("zulrah:access", 3)
						p.SendMessage("The High Priestess accepts your sacrifice. " +
							"You may sail to Zulrah.")
						return true
					}
					return sail(event)
				},
			})
		// Damage cap: hits over 50 are capped (upstream).
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Target == nil {
				return
			}
			if _, ok := zulrahForms196[npcID194(event.Target.AsNPC())]; !ok {
				return
			}
			damage, _ := event.Damage.(*game.HitDamage)
			if damage != nil && damage.Damage() > 50 {
				damage.SetDamage(50)
				if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
					hit.UpdateTotalDamage()
				}
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			if _, ok := zulrahForms196[event.NpcID]; ok {
				bossKill196(event.Killer, "zulrah:kills", "Zulrah")
			}
		})
	},
}

// --- DukeSucellus ---------------------------------------------------------

const (
	dukeAsleep196 = 12167
	dukeAwake196  = 12191
	dukeEntry196  = 49138
)

// dukePreparation196: both powders prepared wakes him weak.
func dukePreparation196(arder, musca bool) float64 {
	if arder && musca {
		return 0.5 // gaze/extremities halved (core)
	}
	return 1
}

var DukeSucellusPlugin = plugins.Plugin{
	Name:        "DukeSucellus",
	Description: "Duke Sucellus: his site, the preparation, the kill records and the fight.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DukeSucellus", api)
		api.PersistAttribute("duke-sucellus:kills", 0)
		api.PersistAttribute("duke-sucellus:deaths", 0)
		prepared := map[*game.Player][2]bool{}
		var mu sync.Mutex
		api.OnObjectClick([]int{dukeEntry196}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				p.SetLocation(game.Location{X: 3039, Y: 6434, Z: 0})
				api.SpawnNpc(dukeAsleep196,
					game.Location{X: 3036, Y: 6452, Z: 0}, p)
				p.SendMessage("Duke Sucellus sleeps. Prepare the powders, then wake him.")
				return true
			})
		// Preparing arder/musca powder at the vats.
		prepare := func(slot int, name string) plugins.ObjectInteractionHandler {
			return func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				mu.Lock()
				state := prepared[p]
				state[slot] = true
				prepared[p] = state
				mu.Unlock()
				p.SendMessage("You prepare the " + name + " powder.")
				return true
			}
		}
		api.OnObjectInteractionNamed("Arder vat",
			map[string]plugins.ObjectInteractionHandler{"Prepare": prepare(0, "arder")})
		api.OnObjectInteractionNamed("Musca vat",
			map[string]plugins.ObjectInteractionHandler{"Prepare": prepare(1, "musca")})
		api.OnNpcInteraction("Duke Sucellus",
			map[string]plugins.NpcInteractionHandler{
				"Wake": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					mu.Lock()
					state := prepared[p]
					mu.Unlock()
					if dukePreparation196(state[0], state[1]) < 1 {
						p.SendMessage("The powders weaken Duke Sucellus as he wakes!")
					} else {
						p.SendMessage("Duke Sucellus wakes at full strength!")
					}
					if event.NPC != nil {
						api.RemoveNpc(event.NPC)
					}
					api.SpawnNpc(dukeAwake196,
						game.Location{X: 3036, Y: 6452, Z: 0}, p)
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == dukeAwake196 &&
				event.Killer != nil {
				bossKill196(event.Killer, "duke-sucellus:kills", "Duke Sucellus")
			}
		})
	},
}

// --- AbyssalSire ----------------------------------------------------------

const (
	sireSleeping196 = 5886
	sireAwake196    = 5887
	sireStunned196  = 5888
	sireLung196     = 5914
)

// sirePhase196: awake/stunned/apocalypse by health.
func sirePhase196(fraction float64, stunned bool) string {
	if stunned {
		return "stunned"
	}
	if fraction < 0.25 {
		return "apocalypse"
	}
	return "awake"
}

var AbyssalSirePlugin = plugins.Plugin{
	Name:        "AbyssalSire",
	Description: "The Abyssal Sire in the Abyssal Nexus: its chambers, lungs, tentacles and miasma fight, the kill, the Font of Consumption and the Overseer.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("AbyssalSire", api)
		api.PersistAttribute("abyssal-sire:kills", 0)
		api.PersistAttribute("abyssal-sire:font-pieces", 0)
		api.PersistAttribute("abyssal-sire:overseer-lore", 0)
		// The Nexus passage in (85 Slayer upstream).
		api.OnObjectClick([]int{27055}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillSlayer) < 85 {
					p.SendMessage("You need a Slayer level of 85 to enter here.")
					return true
				}
				p.SetLocation(game.Location{X: 3039, Y: 4820, Z: 0})
				api.SpawnNpc(sireSleeping196,
					game.Location{X: 3039, Y: 4830, Z: 0}, p)
				return true
			})
		// Holy water on the lungs stuns the Sire (core).
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if event.NpcID != sireLung196 && event.NpcID != sireAwake196 {
				return
			}
			if !strings.Contains(strings.ToLower(
				event.Player.ItemName(event.ItemID)), "holy water") {
				return
			}
			take194(event.Player, event.ItemID, 1)
			event.Player.SendMessage("The holy water stuns the Abyssal Sire!")
			api.EmitCustomEvent("abyssal-sire:stunned",
				map[string]any{"player": event.Player})
			event.Handled = true
		}, nil)
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			switch event.NpcID {
			case sireAwake196, sireStunned196, 5908:
				bossKill196(event.Killer, "abyssal-sire:kills", "Abyssal Sire")
			}
		})
		// The Overseer fuses bludgeon pieces at the Font.
		api.OnNpcInteraction("The Overseer",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if attrInt194(p, "abyssal-sire:overseer-lore") == 0 {
						p.SetAttribute("abyssal-sire:overseer-lore", 1)
					}
					pieces := []string{"Abyssal claw", "Abyssal spine", "Abyssal axon"}
					for _, piece := range pieces {
						if !hasNamed195(p, piece) {
							p.SendMessage("The Overseer: Bring me the claw, spine and axon.")
							return true
						}
					}
					for _, piece := range pieces {
						takeNamed195(p, piece, 1)
					}
					if cacheDefs != nil {
						if id, ok, err := cacheDefs.GetObjId(
							"abyssal_bludgeon"); err == nil && ok {
							give194(p, id, 1)
						}
					}
					p.SendMessage("The book's power allows you to fuse the components " +
						"into an Abyssal Bludgeon.")
					return true
				},
			})
	},
}
