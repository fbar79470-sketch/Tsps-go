package smallbatch

// Phase 198 world entries: BirthdayAnniversaryEvents,
// EasterEvents, HalloweenEvents, ChristmasDinner,
// ChampionsChallenge, Colosseum, Camdozaal, RogueTrader,
// Forestry.
//
// Gap fix in this file: RogueTrader answers
// rogue-trader:cheap-flights (magic carpets asked, nobody
// answered).
//
// Named gaps: seasonal scenes/dialogue transcripts and
// cutscenes are not reproduced — the events run off the
// EventScheduler window with progress and reward cores;
// Champions/Colosseum are encounter cores (private
// instances, HUDs, exact scripts omitted); Camdozaal's
// exchange interface is chatbox-driven; Rogue Trader's
// runedoku and shop menus are simplified to the errand
// state; Forestry events spawn from woodcutting success
// rolls, not the full event scheduler. None
// live/phone-verified.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- Seasonal events (shared core) ----------------------------------------

var seasonal198 = struct {
	sync.Mutex
	active map[string]bool
}{active: map[string]bool{}}

func seasonalActive198(key string) bool {
	seasonal198.Lock()
	defer seasonal198.Unlock()
	return seasonal198.active[key]
}

func seasonalWatch198(api *plugins.Api, key string) {
	api.OnCustomEvent("events:active", func(payload any) {
		req, ok := payload.(map[string]any)
		if !ok || req["key"] != key {
			return
		}
		active, _ := req["active"].(bool)
		seasonal198.Lock()
		seasonal198.active[key] = active
		seasonal198.Unlock()
	})
}

// seasonalGrant198 asks EventScheduler to grant the event
// reward once (it records the completion); falls back to
// direct giving when the scheduler is not running.
func seasonalGrant198(api *plugins.Api, p *game.Player, eventKey, completion string, rewards []graveItem196) bool {
	rows := []any{}
	for _, reward := range rewards {
		rows = append(rows, map[string]any{
			"itemId": reward.id, "amount": reward.amount})
	}
	req := map[string]any{"player": p, "eventKey": eventKey,
		"completion": completion, "rewards": rows, "granted": false}
	api.EmitCustomEvent("events:grant-reward", req)
	if granted, _ := req["granted"].(bool); granted {
		return true
	}
	if reason, _ := req["reason"].(string); reason == "already-complete" {
		return false
	}
	// Scheduler inactive/unanswered: give directly, once,
	// tracked by the completion attribute.
	attr := "seasonal198:done:" + completion
	if attrBool194(p, attr) {
		return false
	}
	for _, reward := range rewards {
		give194(p, reward.id, reward.amount)
	}
	p.SetAttribute(attr, true)
	return true
}

// seasonalAdvance198 moves a staged event one step when
// active; at the final stage it grants the reward.
func seasonalAdvance198(api *plugins.Api, p *game.Player, eventKey, attr string, stages int, rewards []graveItem196, lines []string) bool {
	if !seasonalActive198(eventKey) {
		p.SendMessage("That event isn't running right now.")
		return true
	}
	stage := attrInt194(p, attr)
	if stage >= stages {
		p.SendMessage("You've already completed this event. Diango can replace your rewards.")
		return true
	}
	stage++
	p.SetAttribute(attr, stage)
	if stage-1 < len(lines) {
		p.SendMessage(lines[stage-1])
	}
	if stage >= stages {
		if seasonalGrant198(api, p, eventKey, eventKey, rewards) {
			p.SendMessage("Event complete! Your rewards have been handed over.")
		}
	}
	return true
}

var BirthdayAnniversaryPlugin = plugins.Plugin{
	Name:        "BirthdayAnniversaryEvents",
	Description: "The 25th Anniversary '25 Years, 25 Mementos' event and the 13th birthday event, running in their calendar windows or forced with ::forceevent.",
	Register: func(api *plugins.Api) {
		instance.remember("BirthdayAnniversaryEvents", api)
		api.PersistAttribute("birthday-2026:progress", 0)
		api.PersistAttribute("birthday-2026:complete", false)
		api.PersistAttribute("birthday-2026:rewarded", false)
		seasonalWatch198(api, "anniversary-2026")
		// 25 mementos across 15 stops; each Gary talk
		// collects the next stop's mementos (core).
		rewards := []graveItem196{
			{objID198("25th_helmet", 33287), 1},
			{objID198("25th_tabard", 33288), 1},
			{1989, 2}, // half full wine jugs
		}
		api.OnNpcInteraction("Wizard Gary",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					done := seasonalAdvance198(api, p, "anniversary-2026",
						"birthday-2026:progress", 15, rewards,
						[]string{"Wizard Gary: Twenty-five years, twenty-five mementos! Let's collect them around Varrock."})
					if attrInt194(p, "birthday-2026:progress") >= 15 {
						p.SetAttribute("birthday-2026:complete", true)
						p.SetAttribute("birthday-2026:rewarded", true)
					} else if seasonalActive198("anniversary-2026") {
						p.SendMessage(fmt.Sprintf("Memento stops visited: %d/15.",
							attrInt194(p, "birthday-2026:progress")))
					}
					return done
				},
			})
		api.OnObjectInteractionNamed("Birthday cake",
			map[string]plugins.ObjectInteractionHandler{
				"Take": func(event *plugins.ObjectInteractionEvent) bool {
					if !seasonalActive198("anniversary-2026") {
						return false
					}
					give194(event.Player, objID198("birthday_cake", 23108), 1)
					event.Player.SendMessage("You take a slice of birthday cake.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Portal",
			map[string]plugins.ObjectInteractionHandler{
				"Exit": func(event *plugins.ObjectInteractionEvent) bool {
					if !near196(event.Player.Location(), 1856, 6210, 16) {
						return false
					}
					event.Player.SetLocation(game.Location{X: 3236, Y: 3384, Z: 1})
					return true
				},
			})
	},
}

var EasterEventsPlugin = plugins.Plugin{
	Name:        "EasterEvents",
	Description: "The 2026 Easter event 'The brave chocolate egg': hunt Archibald around Varrock using the scribbled notes and egg box, within its calendar window.",
	Register: func(api *plugins.Api) {
		instance.remember("EasterEvents", api)
		api.PersistAttribute("easter-events:2026-progress", 0)
		seasonalWatch198(api, "easter-2026")
		// Seven hunt stops, then Archibald is caught and
		// handed back for the companion reward (core).
		rewards := []graveItem196{
			{objID198("easter26_archibald", 33290), 1},
			{1961, 2}, // Easter eggs
		}
		advance := func(p *game.Player) bool {
			return seasonalAdvance198(api, p, "easter-2026",
				"easter-events:2026-progress", 8, rewards,
				[]string{"The Easter Bunny: Archibald has run off again! Follow the scribbled notes around Varrock."})
		}
		api.OnNpcInteraction("Easter Bunny",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					return advance(event.Player)
				},
			})
		api.OnNpcInteraction("Archibald",
			map[string]plugins.NpcInteractionHandler{
				"Catch": func(event *plugins.NpcInteractionEvent) bool {
					return advance(event.Player)
				},
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					return advance(event.Player)
				},
			})
		api.OnItemActionNamed("Scribbled notes",
			map[string]plugins.ItemActionHandler{
				"Read": func(event *plugins.PluginItemActionEvent) bool {
					stage := attrInt194(event.Player, "easter-events:2026-progress")
					event.Player.SendMessage(fmt.Sprintf(
						"The notes point to Archibald's next hiding place (%d/8).", stage))
					return true
				},
			}, nil)
		api.OnItemActionNamed("Egg box",
			map[string]plugins.ItemActionHandler{
				"Open": func(event *plugins.PluginItemActionEvent) bool {
					if !seasonalActive198("easter-2026") {
						event.Player.SendMessage("The egg box is empty.")
						return true
					}
					give194(event.Player, 1961, 1)
					event.Player.SendMessage("You find an Easter egg in the box.")
					return true
				},
			}, nil)
	},
}

var HalloweenEventsPlugin = plugins.Plugin{
	Name:        "HalloweenEvents",
	Description: "The 2025 Halloween Spook-a-thon Decoration Contest, with its dialogue and spooky chair items, running only in its calendar window.",
	Register: func(api *plugins.Api) {
		instance.remember("HalloweenEvents", api)
		api.PersistAttribute("halloween-2025:progress", 0)
		seasonalWatch198(api, "halloween-2025")
		// Stages: started, collecting, decorated, lantern,
		// judged, complete (upstream STAGE).
		rewards := []graveItem196{
			{objID198("hw25_chair_obj_reward", 33295), 1},
			{objID198("hw25_spooky_lantern", 33296), 1},
		}
		lines := []string{
			"The Spook-a-thon Decoration Contest has begun!",
			"You gather spooky decorations.",
			"The house looks suitably haunted.",
			"You light the spooky lantern.",
			"The judges inspect your work...",
			"You win the Spook-a-thon!",
		}
		advance := func(p *game.Player) bool {
			return seasonalAdvance198(api, p, "halloween-2025",
				"halloween-2025:progress", 6, rewards, lines)
		}
		for _, npc := range []string{"Grim Reaper", "Death", "Spook-a-thon judge"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						return advance(event.Player)
					},
				})
		}
		api.OnItemActionNamed("Spooky chair",
			map[string]plugins.ItemActionHandler{
				"Spin": func(event *plugins.PluginItemActionEvent) bool {
					event.Player.SendMessage("You spin the spooky chair. It creaks ominously.")
					return true
				},
			}, nil)
	},
}

var ChristmasDinnerPlugin = plugins.Plugin{
	Name:        "ChristmasDinner",
	Description: "The Christmas 2025 Dinner event: scene, NPC dialogue, serving platters, escort and completion cutscene and rewards, running only in its calendar window.",
	Register: func(api *plugins.Api) {
		instance.remember("ChristmasDinner", api)
		api.PersistAttribute("christmas-dinner:progress", 0)
		seasonalWatch198(api, "christmas-2025")
		rewards := []graveItem196{
			{objID198("xmas25_bib", 33300), 1},
			{objID198("xmas25_beer_belly_sweater", 33301), 1},
			{objID198("xmas25_contest_jumper", 33302), 1},
		}
		lines := []string{
			"Help serve the Christmas dinner!",
			"You take the guests' drink orders.",
			"You serve the drinks on the platter.",
			"You take the food orders.",
			"You serve the Christmas dinner.",
			"Everyone is fed and merry. Merry Christmas!",
		}
		advance := func(p *game.Player) bool {
			return seasonalAdvance198(api, p, "christmas-2025",
				"christmas-dinner:progress", 6, rewards, lines)
		}
		for _, npc := range []string{"Santa", "Cook", "Christmas guest"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						return advance(event.Player)
					},
				})
		}
		api.OnObjectInteractionNamed("Table",
			map[string]plugins.ObjectInteractionHandler{
				"Serve": func(event *plugins.ObjectInteractionEvent) bool {
					return advance(event.Player)
				},
			})
		api.OnObjectInteractionNamed("Snowball pile",
			map[string]plugins.ObjectInteractionHandler{
				"Take-from": func(event *plugins.ObjectInteractionEvent) bool {
					give194(event.Player, objID198("snowball", 10501), 1)
					event.Player.SendMessage("You scoop up a snowball.")
					return true
				},
			})
		// The serving platter can't be banked (upstream).
		api.OnCanBankItem(func(event *plugins.CanBankItemEvent) {
			if strings.EqualFold(event.Player.ItemName(event.Item.ID()),
				"Serving platter") {
				event.Allow = plugins.BoolPtr(false)
				if !event.Quiet {
					event.Player.SendMessage("You can't bank the serving platter.")
				}
			}
		})
	},
}

// --- ChampionsChallenge ---------------------------------------------------

type champion198 struct {
	key, name, rule string
	npc, scroll, xp int
}

// The ten champions plus Leon d'Cour (upstream table).
var champions198 = []champion198{
	{"ghoul", "Ghoul", "carry weapons only", 3330, 6799, 400},
	{"earthwarrior", "Earth Warrior", "no prayer", 3328, 6798, 432},
	{"giant", "Giant", "melee only", 3329, 6800, 280},
	{"goblin", "Goblin", "magic only", 3353, 6801, 128},
	{"hobgoblin", "Hobgoblin", "no melee", 3354, 6802, 232},
	{"imp", "Imp", "special attacks only", 3355, 6803, 160},
	{"jogre", "Jogre", "no ranged", 3356, 6804, 480},
	{"lesserdemon", "Lesser Demon", "no equipment carried", 3357, 6805, 592},
	{"skeleton", "Skeleton", "ranged only", 3358, 6806, 232},
	{"zombie", "Zombie", "no magic", 3359, 6807, 240},
	{"leon", "Leon d'Cour", "worn equipment only", 3360, 6808, 492},
}

func championByScroll198(scroll int) *champion198 {
	for i := range champions198 {
		if champions198[i].scroll == scroll {
			return &champions198[i]
		}
	}
	return nil
}

func championDefeated198(p *game.Player, key string) bool {
	return attrBool194(p, "champions-challenge:defeated:"+key)
}

func championsDefeatedCount198(p *game.Player) int {
	count := 0
	for _, champion := range champions198 {
		if championDefeated198(p, champion.key) {
			count++
		}
	}
	return count
}

var ChampionsChallengePlugin = plugins.Plugin{
	Name:        "ChampionsChallenge",
	Description: "Adds the Champions' Challenge: Larxus and the champions' scrolls, the ten champions in the Guild basement, Leon d'Cour and the Chest of Champions.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ChampionsChallenge", api)
		for _, champion := range champions198 {
			api.PersistAttribute("champions-challenge:defeated:"+champion.key, false)
			api.PersistAttribute("champions-challenge:lamp:"+champion.key, false)
		}
		api.OnNpcInteraction("Larxus",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"Larxus: Champions defeated: %d/11. Bring me a champion's scroll and I'll let you into the arena.",
						championsDefeatedCount198(p)))
					for _, champion := range champions198 {
						if held194(p, champion.scroll) > 0 &&
							!championDefeated198(p, champion.key) {
							champion := champion
							return prompt194("ChampionsChallenge", p,
								"Challenge the "+champion.name+"? Rule: "+champion.rule,
								"Fight", func() {
									take194(p, champion.scroll, 1)
									p.SetAttribute("champions-challenge:fighting", champion.key)
									p.SetLocation(game.Location{X: 3168, Y: 9758})
									api.SpawnNpc(champion.npc,
										game.Location{X: 3168, Y: 9758}, p)
									p.SendMessage("The Champion of " + champion.name + "s awaits!")
								},
								"Not yet", func() {})
						}
					}
					return true
				},
			})
		api.OnObjectInteractionNamed("Trapdoor",
			map[string]plugins.ObjectInteractionHandler{
				"Climb-down": func(event *plugins.ObjectInteractionEvent) bool {
					if !near196(event.Location, 3190, 3355, 6) {
						return false
					}
					event.Player.SetLocation(game.Location{X: 3189, Y: 9758})
					return true
				},
			})
		api.OnObjectInteractionNamed("Chest of Champions",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					claimed := 0
					for _, champion := range champions198 {
						if championDefeated198(p, champion.key) &&
							!attrBool194(p, "champions-challenge:lamp:"+champion.key) {
							p.SetAttribute("champions-challenge:lamp:"+champion.key, true)
							give194(p, 22320, 1) // Champion's lamp
							claimed++
						}
					}
					if championsDefeatedCount198(p) >= 11 &&
						!attrBool194(p, "champions-challenge:cape") {
						p.SetAttribute("champions-challenge:cape", true)
						give194(p, 21439, 1) // Champions cape
						p.SendMessage("You claim the Champions cape!")
					} else if claimed > 0 {
						p.SendMessage(fmt.Sprintf("You claim %d Champion's lamp(s).", claimed))
					} else {
						p.SendMessage("The chest holds nothing for you yet.")
					}
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			key, _ := p.GetAttribute("champions-challenge:fighting").(string)
			for _, champion := range champions198 {
				if champion.key == key && event.NpcID == champion.npc {
					p.SetAttribute("champions-challenge:fighting", "")
					p.SetAttribute("champions-challenge:defeated:"+champion.key, true)
					addXP194(p, game.SkillHitpoints, champion.xp)
					p.SendMessage(fmt.Sprintf(
						"You defeat the Champion of %ss! (%d/11)",
						champion.name, championsDefeatedCount198(p)))
					api.EmitCustomEvent("champions-challenge:defeated",
						map[string]any{"player": p, "champion": champion.key})
				}
			}
		})
		// Scrolls drop rarely from their monster kind; the
		// core roll is 1/5000 on a matching-name kill.
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			for _, champion := range champions198[:10] {
				if strings.Contains(name, strings.ToLower(champion.name)) &&
					!championDefeated198(event.Killer, champion.key) &&
					randFloat198() < 1.0/5000 {
					give194(event.Killer, champion.scroll, 1)
					event.Killer.SendMessage("You find a champion's scroll!")
				}
			}
		})
	},
}

// --- Colosseum ------------------------------------------------------------

var colosseumModifiers198 = []string{
	"Mantimayhem", "Re-entry", "Bees!", "Volatility",
	"Blasphemy", "Relentless", "Quartet", "Totemic",
	"Doom", "Dynamic Duo", "Solarflare", "Myopia",
	"Frailty", "Red Flag",
}

// colosseumGlory198 is a wave's Glory core: completion
// 100*wave, doubled with no damage taken, plus modifier
// Glory (upstream formula, time bonus omitted).
func colosseumGlory198(wave, modifiers int, noDamage bool) int {
	glory := 100 * wave
	if noDamage {
		glory *= 2
	}
	return glory + modifiers*50*wave
}

func colosseumTitle198(glory int) string {
	for _, row := range colosseumRanks201 {
		if glory >= row.glory {
			return row.title
		}
	}
	return "Rookie"
}

var ColosseumPlugin = plugins.Plugin{
	Name:        "Colosseum",
	Description: "Adds the Fortis Colosseum: the lobby, waves with Minimus's modifiers, Sol Heredit and the rewards chest.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Colosseum", api)
		api.PersistAttribute("colosseum:best-glory", 0)
		api.PersistAttribute("colosseum:sol-kills", 0)
		api.PersistAttribute("colosseum:introduced", false)
		// Gap fix (Phase 201): jewellery destinations and
		// respawn points ask colosseum:has-rank; answer
		// from best Glory (current run Glory counts too).
		api.OnCustomEvent("colosseum:has-rank", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			rank, _ := req["rank"].(string)
			req["reached"] = colosseumHasRank201(p, rank)
		})
		startRun := func(p *game.Player) bool {
			p.SetAttribute("colosseum:wave", 1)
			p.SetAttribute("colosseum:glory", 0)
			p.SetAttribute("colosseum:modifiers", 0)
			p.SendMessage("Minimus: Wave 1! Choose a modifier between waves. Sol Heredit waits at wave 12.")
			api.EmitCustomEvent("colosseum:run-started", map[string]any{"player": p})
			return true
		}
		api.OnNpcInteraction("Minimus",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "colosseum:introduced") {
						p.SetAttribute("colosseum:introduced", true)
						p.SendMessage("Minimus: Welcome to the Fortis Colosseum! Eleven waves, then Sol Heredit himself.")
						return true
					}
					best := attrInt194(p, "colosseum:best-glory")
					p.SendMessage(fmt.Sprintf(
						"Minimus: Your best Glory is %d (%s). Sol Heredit kills: %d.",
						best, colosseumTitle198(best),
						attrInt194(p, "colosseum:sol-kills")))
					return prompt194("Colosseum", p, "Enter the Colosseum?",
						"Enter", func() { startRun(p) },
						"Not yet", func() {})
				},
			})
		// Wave clear: NPC deaths in a run advance the wave
		// counter core (one kill per wave in this core).
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			wave := attrInt194(p, "colosseum:wave")
			if wave <= 0 {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			if wave >= 12 && strings.Contains(name, "sol heredit") {
				p.SetAttribute("colosseum:wave", 0)
				solKills := attrInt194(p, "colosseum:sol-kills") + 1
				p.SetAttribute("colosseum:sol-kills", solKills)
				// Phase 213: byEvent CA monster.
				caCompletion213(api, p, "Fortis Colosseum", solKills)
				glory := attrInt194(p, "colosseum:glory") +
					colosseumGlory198(12, attrInt194(p, "colosseum:modifiers"), false)
				if glory > attrInt194(p, "colosseum:best-glory") {
					p.SetAttribute("colosseum:best-glory", glory)
				}
				give194(p, objID198("sunfire_splinter", 28924), 1000)
				p.SendMessage(fmt.Sprintf(
					"Sol Heredit falls! Glory earned: %d. The rewards chest is yours.", glory))
				api.EmitCustomEvent("colosseum:glory",
					map[string]any{"player": p, "glory": glory})
				return
			}
			if wave < 12 {
				glory := attrInt194(p, "colosseum:glory") +
					colosseumGlory198(wave, attrInt194(p, "colosseum:modifiers"), false)
				p.SetAttribute("colosseum:glory", glory)
				p.SetAttribute("colosseum:wave", wave+1)
				give194(p, objID198("sunfire_splinter", 28924), 80+wave*25)
				p.SendMessage(fmt.Sprintf("Wave %d cleared! Glory: %d.", wave, glory))
				// Offer three modifiers (wave 1 fixed upstream).
				pairs := []any{}
				for i := 0; i < 3; i++ {
					modifier := colosseumModifiers198[(wave+i)%len(colosseumModifiers198)]
					pairs = append(pairs, modifier, func() {
						p.SetAttribute("colosseum:modifiers",
							attrInt194(p, "colosseum:modifiers")+1)
						p.SendMessage("Modifier chosen: " + modifier)
					})
				}
				prompt194("Colosseum", p, "Choose a modifier", pairs...)
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil && event.Player != nil &&
				attrInt194(event.Player, "colosseum:wave") > 0 {
				p := event.Player
				glory := attrInt194(p, "colosseum:glory")
				if glory > attrInt194(p, "colosseum:best-glory") {
					p.SetAttribute("colosseum:best-glory", glory)
				}
				p.SetAttribute("colosseum:wave", 0)
			}
		})
	},
}

// --- Camdozaal ------------------------------------------------------------

var camdozaalBuffs198 = []struct {
	name string
	cost int
}{
	{"Fishing", 2500}, {"Preparation", 2500}, {"Defence", 2500},
	{"Mining", 2500}, {"Luck", 3000}, {"Boost", 1000},
}

func camdozaalShardID198() int {
	return objID198("camdozaal_barronite_shard", 25676)
}

// camdozaalPay198 pays shards from carried then stored.
func camdozaalPay198(p *game.Player, amount int) bool {
	id := camdozaalShardID198()
	stored := attrInt194(p, "camdozaal:stored-shards")
	if held194(p, id)+stored < amount {
		return false
	}
	take := amount
	if held := held194(p, id); take > held {
		take = held
	}
	if take > 0 {
		take194(p, id, take)
	}
	p.SetAttribute("camdozaal:stored-shards", stored-(amount-take))
	return true
}

var CamdozaalPlugin = plugins.Plugin{
	Name:        "Camdozaal",
	Description: "Adds Camdozaal fishing, barronite crushing, shard storage and Exchange charms, Ramarno's item exchanges, pickaxe barrels, and the timed vault.",
	Register: func(api *plugins.Api) {
		instance.remember("Camdozaal", api)
		api.PersistAttribute("camdozaal:stored-shards", 0)
		api.PersistAttribute("camdozaal:buffs", 0)
		unlocked := func(p *game.Player) bool {
			return questAsk194("Camdozaal", p,
				"quest:is-complete", "below_ice_mountain")
		}
		api.OnNpcInteraction("Ramarno",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !unlocked(p) {
						p.SendMessage("Ramarno: The ruins of Camdozaal are no place for you yet.")
						return true
					}
					p.SendMessage(fmt.Sprintf(
						"Ramarno: You have %d barronite shards stored in the Sacred Forge.",
						attrInt194(p, "camdozaal:stored-shards")))
					pairs := []any{
						"Store all carried shards", func() {
							id := camdozaalShardID198()
							held := held194(p, id)
							if held > 0 && take194(p, id, held) {
								p.SetAttribute("camdozaal:stored-shards",
									attrInt194(p, "camdozaal:stored-shards")+held)
								p.SendMessage(fmt.Sprintf("Stored %d shards.", held))
							}
						},
						"Withdraw 1,000 shards", func() {
							stored := attrInt194(p, "camdozaal:stored-shards")
							amount := 1000
							if amount > stored {
								amount = stored
							}
							if amount > 0 {
								p.SetAttribute("camdozaal:stored-shards", stored-amount)
								give194(p, camdozaalShardID198(), amount)
							}
						},
					}
					for i, buff := range camdozaalBuffs198 {
						i, buff := i, buff
						pairs = append(pairs,
							fmt.Sprintf("Exchange charm: %s (%d shards)", buff.name, buff.cost),
							func() {
								if attrInt194(p, "camdozaal:buffs")&(1<<i) != 0 {
									p.SendMessage("You already have that charm.")
									return
								}
								if !camdozaalPay198(p, buff.cost) {
									p.SendMessage("You don't have enough barronite shards.")
									return
								}
								p.SetAttribute("camdozaal:buffs",
									attrInt194(p, "camdozaal:buffs")|(1<<i))
								p.SendMessage("The Sacred Forge grants you the " + buff.name + " charm.")
								api.EmitCustomEvent("camdozaal:charm",
									map[string]any{"player": p, "charm": buff.name})
							})
					}
					return prompt194("Camdozaal", p, "Camdozaal Exchange", pairs...)
				},
			})
		// Crushing barronite deposits into shards.
		api.OnObjectInteractionNamed("Barronite deposit",
			map[string]plugins.ObjectInteractionHandler{
				"Mine": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !unlocked(p) {
						p.SendMessage("You should speak to Ramarno first.")
						return true
					}
					if skillLevel194(p, game.SkillMining) < 14 {
						p.SendMessage("You need level 14 Mining to mine barronite.")
						return true
					}
					give194(p, objID198("camdozaal_barronite_deposit", 25680), 1)
					addXP194(p, game.SkillMining, 20)
					return true
				},
			})
		api.OnObjectInteractionNamed("Barronite crusher",
			map[string]plugins.ObjectInteractionHandler{
				"Crush": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					deposit := objID198("camdozaal_barronite_deposit", 25680)
					held := held194(p, deposit)
					if held == 0 {
						p.SendMessage("You have no barronite deposits to crush.")
						return true
					}
					take194(p, deposit, held)
					shards := held * (2 + int(randFloat198()*3))
					give194(p, camdozaalShardID198(), shards)
					p.SendMessage(fmt.Sprintf("You crush the deposits into %d barronite shards.", shards))
					return true
				},
			})
		// Pickaxe barrels: a free bronze pickaxe.
		api.OnObjectInteractionNamed("Barrel",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					if !near196(event.Location, 2970, 5800, 80) {
						return false
					}
					if owns198(event.Player, 1265) {
						event.Player.SendMessage("You already have a pickaxe.")
						return true
					}
					give194(event.Player, 1265, 1)
					event.Player.SendMessage("You take a bronze pickaxe from the barrel.")
					return true
				},
			})
	},
}

// --- RogueTrader ----------------------------------------------------------

const rogueAttr198 = "rogue-trader:errands"

// Errand bits: runes, blackjacks, clothes.
const (
	rogueRunes198      = 1
	rogueBlackjacks198 = 2
	rogueClothes198    = 4
)

func rogueErrands198(p *game.Player) int {
	return attrInt194(p, rogueAttr198)
}

func rogueCheap198(p *game.Player) bool {
	// Cheap carpets after the first errand report (914).
	return rogueErrands198(p) != 0
}

var RogueTraderPlugin = plugins.Plugin{
	Name:        "RogueTrader",
	Description: "Ali Morrisane's Rogue Trader errands after The Feud (runes, blackjacks, clothes) that unlock his stock and cheaper carpets.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("RogueTrader", api)
		api.PersistAttribute(rogueAttr198, 0)
		// Gap fix: magic carpets ask this (typed payload).
		api.OnCustomEvent("rogue-trader:cheap-flights", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil {
				return
			}
			setPayloadField197(payload, "Cheap", rogueCheap198(p))
		})
		errand := func(p *game.Player, bit int, label string) bool {
			if !questAsk194("RogueTrader", p, "quest:is-complete", "the_feud") {
				p.SendMessage("You need to complete The Feud first.")
				return true
			}
			if rogueErrands198(p)&bit != 0 {
				p.SendMessage("That errand is already done.")
				return true
			}
			p.SetAttribute(rogueAttr198, rogueErrands198(p)|bit)
			p.SendMessage("Errand complete: " + label + ". Ali's stock expands, and his carpets get cheaper.")
			if rogueErrands198(p) == rogueRunes198|rogueBlackjacks198|rogueClothes198 {
				p.SendMessage("Ali Morrisane: All three errands done! My full stock is yours.")
				api.EmitCustomEvent("rogue-trader:complete",
					map[string]any{"player": p})
			}
			return true
		}
		api.OnNpcInteraction("Ali Morrisane",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					done := rogueErrands198(p)
					p.SendMessage(fmt.Sprintf(
						"Ali Morrisane: Runes %s, blackjacks %s, clothes %s.",
						yesNo198(done&rogueRunes198 != 0),
						yesNo198(done&rogueBlackjacks198 != 0),
						yesNo198(done&rogueClothes198 != 0)))
					return prompt194("RogueTrader", p, "Rogue Trader errands",
						"Report the runes errand (Aubury)", func() {
							errand(p, rogueRunes198, "runes")
						},
						"Report the blackjacks errand", func() {
							errand(p, rogueBlackjacks198, "blackjacks")
						},
						"Report the clothes errand (Siamun)", func() {
							errand(p, rogueClothes198, "clothes")
						})
				},
			})
		api.OnNpcInteraction("Aubury",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					if rogueErrands198(event.Player)&rogueRunes198 == 0 &&
						questAsk194("RogueTrader", event.Player,
							"quest:is-complete", "the_feud") {
						event.Player.SendMessage(
							"Aubury: A business proposal from Ali Morrisane? Tell him the runes are his.")
						return errand(event.Player, rogueRunes198, "runes")
					}
					return false
				},
			})
	},
}

func yesNo198(yes bool) string {
	if yes {
		return "done"
	}
	return "to do"
}

// --- Forestry -------------------------------------------------------------

const forestryBarkID198 = 28134
const forestryKitID198 = 28136

var forestryEvents198 = []string{
	"Struggling Sapling", "Rising Roots", "Flowering Tree",
	"Beehive", "Pheasant Forester", "Poachers",
	"Ritual Circle", "Entlings", "Leprechaun",
}

// forestryBark198 is an event's bark reward core by
// woodcutting level (upstream scales with participation).
func forestryBark198(level int) int {
	return 10 + level/2
}

var ForestryPlugin = plugins.Plugin{
	Name:        "Forestry",
	Description: "Adds Forestry's free-to-play woodcutting events, such as the Struggling Sapling and Rising Roots, which pay Anima-infused bark.",
	Register: func(api *plugins.Api) {
		instance.remember("Forestry", api)
		api.PersistAttribute("forestry:events-completed", 0)
		// Chopping with a forestry kit can spawn an event;
		// completing it pays bark (core roll).
		api.OnCustomEvent("woodcutting:success", func(payload any) {
			p := payloadPlayer197(payload)
			if p == nil || !owns198(p, forestryKitID198) {
				return
			}
			if randFloat198() >= 0.02 {
				return
			}
			event := forestryEvents198[int(randFloat198()*float64(len(forestryEvents198)))]
			p.SetAttribute("forestry:active-event", event)
			p.SendMessage("A Forestry event appears nearby: " + event + "!")
			api.EmitCustomEvent("forestry:event-spawned",
				map[string]any{"player": p, "event": event})
		})
		complete := func(p *game.Player) bool {
			event, _ := p.GetAttribute("forestry:active-event").(string)
			if event == "" {
				p.SendMessage("No Forestry event is active here.")
				return true
			}
			p.SetAttribute("forestry:active-event", "")
			p.SetAttribute("forestry:events-completed",
				attrInt194(p, "forestry:events-completed")+1)
			bark := forestryBark198(skillLevel194(p, game.SkillWoodcutting))
			give194(p, forestryBarkID198, bark)
			addXP194(p, game.SkillWoodcutting, bark*4)
			p.SendMessage(fmt.Sprintf(
				"You complete the %s and receive %d anima-infused bark.", event, bark))
			api.EmitCustomEvent("forestry:event-completed",
				map[string]any{"player": p, "event": event, "bark": bark})
			return true
		}
		for _, object := range []string{
			"Struggling sapling", "Rising roots", "Flowering tree",
			"Beehive", "Ritual circle",
		} {
			api.OnObjectInteractionNamed(object,
				map[string]plugins.ObjectInteractionHandler{
					"Help": func(event *plugins.ObjectInteractionEvent) bool {
						if attrInt194(event.Player, "forestry:events-completed") < 0 {
							return false
						}
						if name, _ := event.Player.GetAttribute(
							"forestry:active-event").(string); name == "" {
							event.Player.SetAttribute("forestry:active-event", object)
						}
						return complete(event.Player)
					},
				})
		}
		api.OnNpcInteraction("Friendly Forester",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf(
						"Friendly Forester: Forestry events completed: %d. Spend anima-infused bark with me.",
						attrInt194(p, "forestry:events-completed")))
					return prompt194("Forestry", p, "Forestry shop",
						"Buy a forestry kit (500 bark)", func() {
							if !take194(p, forestryBarkID198, 500) {
								p.SendMessage("You need 500 anima-infused bark.")
								return
							}
							give194(p, forestryKitID198, 1)
						},
						"Buy a log basket (2,000 bark)", func() {
							if !take194(p, forestryBarkID198, 2000) {
								p.SendMessage("You need 2,000 anima-infused bark.")
								return
							}
							give194(p, objID198("forestry_log_basket", 28142), 1)
						})
				},
			})
		api.OnItemActionNamed("Forestry kit",
			map[string]plugins.ItemActionHandler{
				"Check": func(event *plugins.PluginItemActionEvent) bool {
					event.Player.SendMessage(fmt.Sprintf(
						"Anima-infused bark: %d. Events completed: %d.",
						held194(event.Player, forestryBarkID198),
						attrInt194(event.Player, "forestry:events-completed")))
					return true
				},
			}, nil)
	},
}
