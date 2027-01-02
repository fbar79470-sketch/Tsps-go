package smallbatch

// Phase 195: small playable batch 11 (24 entries,
// 550 -> 574/685) + gap fixes. This file:
// ShadesOfMortton, CorporealBeast, TzhaarFightCaves,
// DagannothKings, WildernessChests, PartyRoom,
// ThermonuclearSmokeDevil, ShellbaneGryphon. World entries
// in batch195_world.go; bosses/items in batch195_bosses.go.
// Behaviour reimplemented from upstream; ids, prices and
// table data transcribed, nothing copied verbatim.
//
// Gap fix in this file: TzhaarFightCaves emits
// fight-caves:entered (Karamja diary listened, nothing
// emitted it). BalloonTransport gap fixes are in the world
// file.
//
// Named gaps: encounter mechanics are the playable core
// (entry, kill counts, signature mechanics, rewards); full
// upstream scripts (private instances, HUDs, echo variants,
// exact attack rotations, scoreboards) have no Go seam yet
// and are named per entry. None live/phone-verified.

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat195 = rand.Float64

// killCount195 bumps a persisted boss kill counter and tells
// the player, as upstream's kill-count chat line does.
func killCount195(p *game.Player, attr, label string) int {
	if p == nil {
		return 0
	}
	kills := attrInt194(p, attr) + 1
	p.SetAttribute(attr, kills)
	p.SendMessage(fmt.Sprintf("Your %s kill count is: %d.", label, kills))
	// Phase 212: byEvent Combat Achievements monsters
	// count only from this emit (batch212.go).
	caKill212(p, label, kills)
	return kills
}

// npcID195 resolves a cache gameval npc id; 0 cache-less.
func npcID195(gameval string) int {
	if cacheDefs == nil {
		return 0
	}
	id, ok, err := cacheDefs.GetNpcId(gameval)
	if err != nil || !ok {
		return 0
	}
	return id
}

// scaleHit195 multiplies a rolled hit, keeping the pending
// hit total in step (the Killerwatt precedent).
func scaleHit195(event *plugins.CombatHitDamageEvent, factor float64) {
	damage, _ := event.Damage.(*game.HitDamage)
	if damage == nil {
		return
	}
	damage.SetDamage(int(float64(damage.Damage()) * factor))
	if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
		hit.UpdateTotalDamage()
	}
}

// --- ShadesOfMortton ------------------------------------------------------

// Shade remains by level (shades-of-mortton.json, transcribed
// gamevals resolved through the cache).
var shadeRemains195 = []string{
	"shade_bones1", "shade_bones2", "shade_bones3",
	"shade_bones4", "shade_bones5", "shade_bones6",
}

var shadeKeyMetals195 = []string{"Bronze", "Steel", "Black", "Silver", "Gold"}

// shadeLevel195 reads the level off a shade/shadow name.
func shadeLevel195(name string) int {
	lower := strings.ToLower(name)
	if !strings.Contains(lower, "shade") {
		return 0
	}
	for level := 6; level >= 1; level-- {
		if strings.Contains(lower, fmt.Sprintf("level %d", level)) ||
			strings.Contains(lower, fmt.Sprintf("(%d)", level)) {
			return level
		}
	}
	return 1
}

var ShadesOfMorttonPlugin = plugins.Plugin{
	Name:        "Shades of Mort'ton",
	Description: "Adds the Shades of Mort'ton minigame: shades and their remains, the catacombs, tomb doors and chests, and funeral pyres.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Shades of Mort'ton", api)
		// Phase 232: ::shades scoreboard + query
		// (batch232.go).
		registerShades232(api)
		api.PersistAttribute("shades-of-mortton:pyres-lit", 0)
		// A killed shade always leaves its remains (upstream
		// drops unit; the shadow rise/sink cycle is engine
		// spawn state and is a named gap).
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			level := shadeLevel195(npcName194(event.NPC))
			if level == 0 || cacheDefs == nil {
				return
			}
			id, ok, err := cacheDefs.GetObjId(shadeRemains195[level-1])
			if err == nil && ok {
				give194(event.Killer, id, 1)
			}
		})
		// Catacombs entrance and tomb doors: a metal key opens
		// its door; chests pay coins scaled by metal tier.
		api.OnObjectInteractionNamed("Wooden doors",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SetLocation(game.Location{X: 3495, Y: 9685, Z: 0})
					p.SendMessage("You enter the Shade Catacombs.")
					return true
				},
			})
		for tier, metal := range shadeKeyMetals195 {
			tier, metal := tier, metal
			api.OnObjectInteractionNamed(metal+" Chest",
				map[string]plugins.ObjectInteractionHandler{
					"Open": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						key := strings.ToLower(metal) + " key"
						if !hasNamed195(p, key) {
							p.SendMessage("You need a " + key + " to open this chest.")
							return true
						}
						takeNamed195(p, key, 1)
						coins := 500 * (tier + 1)
						// Phase 232: the scoreboard counts
						// chests opened and their coins.
						shadesChestOpened232(p, coins)
						give194(p, 995, coins)
						p.SendMessage(fmt.Sprintf("You find %d coins inside the chest.", coins))
						return true
					},
				})
		}
		// Funeral pyres: remains on a pyre with sacred oil logs
		// burn for Prayer XP scaled by shade level.
		api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			p := event.Player
			for level, gameval := range shadeRemains195 {
				id, ok, err := cacheDefs.GetObjId(gameval)
				if err != nil || !ok || event.ItemID != id {
					continue
				}
				wood := takePyreLogs214(p)
				if wood == "" && !hasNamed195(p, "sacred oil") {
					p.SendMessage("You need pyre logs treated with sacred oil to burn these remains.")
					event.Handled = true
					return
				}
				take194(p, id, 1)
				xp := 25 * (level + 1) * (level + 1)
				addXP194(p, game.SkillPrayer, xp)
				p.SetAttribute("shades-of-mortton:pyres-lit",
					attrInt194(p, "shades-of-mortton:pyres-lit")+1)
				p.SendMessage("The shade spirit thanks you and departs.")
				// The quest stages, the Morytania diary
				// task and the Treasure Trails challenge
				// listen for these (Phase 214).
				payload := map[string]any{
					"player": p, "wood": wood,
					"remains": id, "level": level + 1,
				}
				api.EmitCustomEvent(
					"shades-of-mortton:pyre-logs", payload)
				api.EmitCustomEvent(
					"shades-of-mortton:cremated", payload)
				event.Handled = true
				return
			}
		}, nil)
	},
}

// hasNamed195/takeNamed195 match inventory items by name
// (upstream matches by name pattern in several units).
func hasNamed195(p *game.Player, name string) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if strings.EqualFold(p.ItemName(item.ID()), name) && item.Amount() > 0 {
			return true
		}
	}
	return false
}

func takeNamed195(p *game.Player, name string, amount int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if strings.EqualFold(p.ItemName(item.ID()), name) &&
			item.Amount() >= amount {
			p.Inventory().DeleteNumber(item.ID(), amount)
			p.Inventory().RefreshItems()
			return true
		}
	}
	return false
}

// --- CorporealBeast -------------------------------------------------------

const (
	corpNPC195       = 319
	darkCoreNPC195   = 320
	corpKillAttr195  = "boss:corporeal-beast:kills"
	spiritShield195  = 12829
	blessedShield195 = 12831
	holyElixir195    = 12833
	hammer195        = 2347
)

var corpSigils195 = map[int]int{12827: 12825, 12823: 12821, 12819: 12817}

// corpRoom195 picks the lair copy: ironmen of combat 90+
// get the northern room, everyone else the southern (the
// ironman:mode answerer from Phase 194 decides).
func corpRoom195(p *game.Player) (dy int, ironman bool) {
	mode := "none"
	if api := instance.api("CorporealBeast"); api != nil && p != nil {
		req := map[string]any{"player": p, "mode": "none"}
		api.EmitCustomEvent("ironman:mode", req)
		mode, _ = req["mode"].(string)
	}
	combat := 0
	if p != nil && p.Skills() != nil {
		combat = p.Skills().CombatLevel()
	}
	if mode != "none" && combat >= 90 {
		return 0, true
	}
	return -128, false
}

// corpDamageFactor195: non-corporeal-bane weapons deal half
// damage to the Beast (upstream Beast unit).
func corpDamageFactor195(weaponName string) float64 {
	lower := strings.ToLower(weaponName)
	for _, bane := range []string{"spear", "warspear", "sunspear",
		"halberd", "osmumten's fang", "thunder khopesh", "king's barrage"} {
		if strings.Contains(lower, bane) {
			return 1
		}
	}
	return 0.5
}

var CorporealBeastPlugin = plugins.Plugin{
	Name:        "CorporealBeast",
	Description: "The Corporeal Beast's lair under the Wilderness, the Beast, its dark energy core and the spirit shields made from its drops.",
	Register: func(api *plugins.Api) {
		instance.remember("CorporealBeast", api)
		api.PersistAttribute(corpKillAttr195, 0)
		api.OnObjectClick([]int{678, 679, 677}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				dy, _ := corpRoom195(p)
				switch event.ObjectID {
				case 678: // Wilderness cave in
					p.SetLocation(game.Location{X: 2964, Y: 4382 + dy, Z: 2})
				case 679: // lobby exit
					p.SetLocation(game.Location{X: 3206, Y: 3681, Z: 0})
				case 677: // passage into the room
					p.SetLocation(game.Location{X: 2976, Y: 4382 + dy, Z: 2})
				}
				return true
			})
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || !event.Accurate || event.Attacker == nil {
				return
			}
			p := event.Attacker.AsPlayer()
			target := event.Target.AsNPC()
			if p == nil || target == nil || npcID194(target) != corpNPC195 {
				return
			}
			weapon := p.ItemName(wornID(p, game.WeaponSlot))
			scaleHit195(event, corpDamageFactor195(weapon))
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == corpNPC195 {
				killCount195(event.Killer, corpKillAttr195, "Corporeal Beast")
			}
		})
		// Spirit shields: bless with a holy elixir (85 Prayer),
		// attach a sigil at an anvil (90 Prayer, 85 Smithing,
		// 1,800 Smithing XP).
		api.OnItemOnItemNamed("Holy elixir", "Spirit shield",
			func(event *plugins.PluginItemOnItemEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillPrayer) < 85 {
					p.SendMessage("You need a Prayer level of 85 to bless the spirit shield.")
					return true
				}
				take194(p, holyElixir195, 1)
				take194(p, spiritShield195, 1)
				give194(p, blessedShield195, 1)
				p.SendMessage("The spirit shield glows an eerie holy glow.")
				return true
			}, nil)
		for _, sigil := range []string{"Arcane sigil", "Spectral sigil", "Elysian sigil"} {
			api.OnItemOnObjectNamed(sigil, "Anvil",
				func(event *plugins.ItemOnObjectEvent) bool {
					p := event.Player
					shield, ok := corpSigils195[event.ItemID]
					if !ok {
						return false
					}
					if held194(p, blessedShield195) < 1 {
						p.SendMessage("You need a blessed spirit shield to attach the sigil to.")
						return true
					}
					if held194(p, hammer195) < 1 {
						p.SendMessage("You need a hammer to attach the sigil.")
						return true
					}
					if skillLevel194(p, game.SkillPrayer) < 90 ||
						skillLevel194(p, game.SkillSmithing) < 85 {
						p.SendMessage("You need 90 Prayer and 85 Smithing to attach the sigil.")
						return true
					}
					take194(p, event.ItemID, 1)
					take194(p, blessedShield195, 1)
					give194(p, shield, 1)
					addXP194(p, game.SkillSmithing, 1800)
					p.SendMessage("You attach the sigil to the blessed spirit shield.")
					return true
				}, nil)
		}
	},
}

// --- TzhaarFightCaves -----------------------------------------------------

const (
	fightCaveFinalWave195 = 63
	fightCaveJadBonus195  = 4000
	tokkul195             = 6529
	fireCape195           = 6570
)

// fightCaveWave195 is upstream waveMonsters: mixed radix
// Ket-Zek 31, Yt-MejKot 15, Tok-Xil 7, Tz-Kek 3, Tz-Kih 1.
func fightCaveWave195(wave int) []int {
	if wave >= fightCaveFinalWave195 {
		return []int{3127} // TzTok-Jad
	}
	values := [][2]int{{3125, 31}, {3123, 15}, {3121, 7}, {3118, 3}, {3116, 1}}
	var monsters []int
	points := wave
	for _, pair := range values {
		for points >= pair[1] {
			monsters = append(monsters, pair[0])
			points -= pair[1]
		}
	}
	ketZeks := 0
	for i, id := range monsters {
		if id == 3125 {
			ketZeks++
			if ketZeks == 2 {
				monsters[i] = 3126 // recoloured second Ket-Zek
			}
		}
	}
	return monsters
}

var fightCaveSpawns195 = []game.Location{
	{X: 2415, Y: 5078}, {X: 2374, Y: 5066}, {X: 2398, Y: 5084},
	{X: 2378, Y: 5106}, {X: 2395, Y: 5067},
}

// fightCaveTokkul195: N(N+1) for N waves cleared, +4,000 Jad.
func fightCaveTokkul195(wavesCleared int, wonJad bool) int {
	total := wavesCleared * (wavesCleared + 1)
	if wonJad {
		total += fightCaveJadBonus195
	}
	return total
}

type fightCaveRun195 struct {
	wave  int
	alive int
}

var fightCaveRuns195 = struct {
	sync.Mutex
	byPlayer map[*game.Player]*fightCaveRun195
}{byPlayer: map[*game.Player]*fightCaveRun195{}}

func fightCaveStartWave195(p *game.Player, wave int) {
	api := instance.api("TzhaarFightCaves")
	run := &fightCaveRun195{wave: wave}
	fightCaveRuns195.Lock()
	fightCaveRuns195.byPlayer[p] = run
	fightCaveRuns195.Unlock()
	p.SetAttribute("tzhaar:fight-cave-wave", wave)
	p.SendMessage(fmt.Sprintf("<col=ef1020>Wave: %d</col>", wave))
	if api == nil {
		return
	}
	for i, id := range fightCaveWave195(wave) {
		at := fightCaveSpawns195[(wave+i)%len(fightCaveSpawns195)]
		if api.SpawnNpc(id, at, p) != nil {
			run.alive++
		}
	}
	if wave == fightCaveFinalWave195 {
		// Yt-HurKot healers arrive with Jad (named gap: the
		// heal-to-full second wave is not modelled).
		for i := 0; i < 4; i++ {
			at := fightCaveSpawns195[i%len(fightCaveSpawns195)]
			if api.SpawnNpc(3128, at, p) != nil {
				run.alive++
			}
		}
	}
}

// diaryTokkul209 asks diary:tokkul (elite Karamja doubles
// the amount; Phase 209 gap fix — nobody asked).
func diaryTokkul209(plugin string, p *game.Player, amount int) int {
	req := map[string]any{"player": p, "amount": amount}
	instance.emit(plugin, "diary:tokkul", req)
	if doubled, ok := req["amount"].(int); ok && doubled > 0 {
		return doubled
	}
	return amount
}

func fightCaveFinish195(p *game.Player, wavesCleared int, wonJad bool) {
	fightCaveRuns195.Lock()
	delete(fightCaveRuns195.byPlayer, p)
	fightCaveRuns195.Unlock()
	p.SetAttribute("tzhaar:fight-cave-wave", 0)
	p.SetLocation(game.Location{X: 2438, Y: 5168, Z: 0})
	if reward := fightCaveTokkul195(wavesCleared, wonJad); reward > 0 {
		give194(p, tokkul195, diaryTokkul209("TzhaarFightCaves", p, reward))
	}
	if wonJad {
		// Phase 213: TzTok-Jad is a byEvent CA monster;
		// count completions and tell CA (batch213.go).
		done := attrInt194(p, "tzhaar:fight-cave-completions") + 1
		p.SetAttribute("tzhaar:fight-cave-completions", done)
		caCompletion213(instance.api("TzhaarFightCaves"), p,
			"TzTok-Jad", done)
		give194(p, fireCape195, 1)
		if api := instance.api("TzhaarFightCaves"); api != nil {
			api.EmitCustomEvent("collection-log:obtain",
				map[string]any{"player": p, "itemId": fireCape195, "amount": 1})
		}
		p.SendMessage("You have defeated TzTok-Jad! Take this fire cape as a reward.")
	} else if wavesCleared > 0 {
		p.SendMessage("Well done in the cave, here take TokKul as reward.")
	}
}

var TzhaarFightCavesPlugin = plugins.Plugin{
	Name:        "TzhaarFightCaves",
	Description: "Adds the TzHaar Fight Cave: 63 waves ending with TzTok-Jad, healers, wave resume on logout and the cave's entry and exit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TzhaarFightCaves", api)
		api.PersistAttribute("tzhaar:fight-cave-wave", 0)
		api.PersistAttribute("tzhaar:fight-cave-rotation", 0)
		api.PersistAttribute("tzhaar:fight-cave-completions", 0)
		registerCAKillCount213(api)
		api.OnObjectClick([]int{11833}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				p.SetLocation(game.Location{X: 2413, Y: 5117, Z: 0})
				// Gap fix: the Karamja diary listened for this
				// and nothing emitted it.
				api.EmitCustomEvent("fight-caves:entered",
					map[string]any{"player": p})
				p.SendMessage("You're on your own now JalYt, prepare to fight for your life!")
				fightCaveStartWave195(p, 1)
				return true
			})
		api.OnObjectClick([]int{11834}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				fightCaveRuns195.Lock()
				run := fightCaveRuns195.byPlayer[p]
				fightCaveRuns195.Unlock()
				cleared := 0
				if run != nil {
					cleared = run.wave - 1
				}
				fightCaveFinish195(p, cleared, false)
				return true
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			p := event.Killer
			fightCaveRuns195.Lock()
			run := fightCaveRuns195.byPlayer[p]
			fightCaveRuns195.Unlock()
			if run == nil {
				return
			}
			// A big Tz-Kek splits into two small ones.
			if event.NpcID == 3118 && event.NPC != nil {
				at := event.NPC.Location()
				for _, dx := range []int{0, 1} {
					if api.SpawnNpc(3120,
						game.Location{X: at.X + dx, Y: at.Y, Z: at.Z}, p) != nil {
						run.alive++
					}
				}
			}
			run.alive--
			if run.alive > 0 {
				return
			}
			if run.wave >= fightCaveFinalWave195 {
				fightCaveFinish195(p, fightCaveFinalWave195, true)
				return
			}
			fightCaveStartWave195(p, run.wave+1)
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			fightCaveRuns195.Lock()
			run := fightCaveRuns195.byPlayer[event.Player]
			fightCaveRuns195.Unlock()
			if run != nil {
				fightCaveFinish195(event.Player, run.wave-1, false)
			}
		})
		api.OnShouldDropItemsOnDeath(func(event *plugins.ShouldDropItemsOnDeathEvent) {
			if event == nil || event.Player == nil {
				return
			}
			fightCaveRuns195.Lock()
			_, inRun := fightCaveRuns195.byPlayer[event.Player]
			fightCaveRuns195.Unlock()
			if inRun {
				event.ShouldDrop = plugins.BoolPtr(false)
			}
		})
	},
}

// --- DagannothKings -------------------------------------------------------

var dagannothKings195 = map[int]string{
	2265: "Dagannoth Supreme", 2266: "Dagannoth Prime", 2267: "Dagannoth Rex",
}

var DagannothKingsPlugin = plugins.Plugin{
	Name:        "DagannothKings",
	Description: "The Dagannoth Kings of Waterbirth Island Dungeon: the public and Slayer-task lairs, Prime, Supreme and Rex, and the spinolyps.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DagannothKings", api)
		for _, king := range []string{"supreme", "prime", "rex"} {
			api.PersistAttribute("boss:dagannoth-"+king+":kills", 0)
		}
		// Ladder options: public lair, task lair, private,
		// peek (private instances are a named gap: private
		// lands in the task lair).
		landings := map[int]game.Location{
			1: {X: 2900, Y: 4449, Z: 0},
			2: {X: 2900, Y: 4385, Z: 0},
			3: {X: 2900, Y: 4385, Z: 0},
		}
		for click, landing := range landings {
			click, landing := click, landing
			api.OnObjectClick([]int{3831}, click,
				func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(landing)
					return true
				})
		}
		api.OnObjectClick([]int{3831}, 4,
			func(event *plugins.ObjectInteractionEvent) bool {
				event.Player.SendMessage("You peek down into the Dagannoth Kings' lair.")
				return true
			})
		api.OnObjectClick([]int{10229}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				event.Player.SetLocation(game.Location{X: 1912, Y: 4367, Z: 0})
				return true
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil {
				return
			}
			label, ok := dagannothKings195[event.NpcID]
			if !ok {
				return
			}
			key := strings.ToLower(strings.Fields(label)[1])
			killCount195(event.Killer, "boss:dagannoth-"+key+":kills", label)
		})
		// Spinolyps underwater cannot be attacked (dive unit).
		api.OnCanAttack(func(event *plugins.CanAttackEvent) {
			if event == nil || event.Target == nil {
				return
			}
			switch npcID194(event.Target.AsNPC()) {
			case 5946, 5948, 5962:
				event.Allow = plugins.BoolPtr(false)
				if event.Attacker != nil {
					if p := event.Attacker.AsPlayer(); p != nil {
						p.SendMessage("The spinolyp is underwater.")
					}
				}
			}
		})
	},
}

// --- WildernessChests -----------------------------------------------------

const (
	muddyChest195   = 170
	roguesChest195  = 26757
	muddyKey195     = 991
	roguesLevel195  = 84
	roguesXP195     = 701.7
	hardClue195     = 2722
	prayerPot2_195  = 139
	larransKey195   = 23490
	blightedRay195  = 24589
	blightedKar195  = 24592
	blightedSack195 = 24595
	blightedAng195  = 24598
	blightedSup195  = 24601
)

// muddyRare195 rolls the members extra item (3/40, weighted
// as upstream: five blighted stacks 3/280, Larran's key
// 6/280). Returns item id and amount, 0 for none.
func muddyRare195(roll float64) (int, int) {
	if roll >= 3.0/40.0 {
		return 0, 0
	}
	slot := int(roll / (3.0 / 280.0)) // 0..6
	switch slot {
	case 0:
		return blightedRay195, 25
	case 1:
		return blightedKar195, 25
	case 2:
		return blightedSack195, 25
	case 3:
		return blightedAng195, 15
	case 4:
		return blightedSup195, 3
	default:
		return larransKey195, 1
	}
}

// roguesLoot195 is one roll of the tier table (coins stand in
// for the transcribed table's spread; named gap).
func roguesLoot195(roll float64, hardTier bool) int {
	base := 1000 + int(roll*4000)
	if hardTier {
		base *= 2
	}
	return base
}

var WildernessChestsPlugin = plugins.Plugin{
	Name:        "WildernessChests",
	Description: "Adds the Wilderness diary chests: the Muddy chest in the Lava Maze (muddy key) and the Rogues' chest in Rogues' Castle.",
	Register: func(api *plugins.Api) {
		instance.remember("WildernessChests", api)
		api.OnObjectClick([]int{muddyChest195}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if !take194(p, muddyKey195, 1) {
					p.SendMessage("You need a muddy key to open this chest.")
					return true
				}
				give194(p, 1619, 1) // uncut ruby
				give194(p, 2359, 2) // mithril bars (noted upstream)
				give194(p, 563, 5)  // law runes
				give194(p, 560, 5)  // death runes
				give194(p, 562, 15) // chaos runes
				if api.MembersWorld() {
					if id, amount := muddyRare195(randFloat195()); id != 0 {
						give194(p, id, amount)
					}
				}
				api.EmitCustomEvent("diary:task", map[string]any{
					"player": p, "diary": "wilderness",
					"task": "open-the-muddy-chest-in-the-lava-maze"})
				return true
			})
		// Rogues' chest: Open springs the trap (16-43 damage);
		// Search for traps disarms and loots (84 Thieving,
		// 701.7 XP, hard clue 1/99).
		api.OnObjectClick([]int{roguesChest195}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				p.SendMessage("You have activated a trap on the chest.")
				damage := 16 + int(randFloat195()*28)
				if p.Skills() != nil {
					hp := p.Skills().CurrentLevel(game.SkillHitpoints) - damage
					if hp < 1 {
						hp = 1
					}
					p.Skills().SetCurrentLevel(game.SkillHitpoints, hp, true)
				}
				return true
			})
		api.OnObjectClick([]int{roguesChest195}, 2,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillThieving) < roguesLevel195 {
					p.SendMessage("You need a Thieving level of 84 to loot this chest.")
					return true
				}
				if p.Inventory() != nil && p.Inventory().GetFreeSlots() < 2 {
					p.SendMessage("You don't have enough inventory space.")
					return true
				}
				hard := questAsk194("WildernessChests", p,
					"diary:is-complete", "wilderness-hard")
				give194(p, 995, roguesLoot195(randFloat195(), hard))
				if randFloat195() < 1.0/99.0 {
					if held194(p, hardClue195) > 0 {
						give194(p, prayerPot2_195, 1)
					} else {
						give194(p, hardClue195, 1)
					}
				}
				addXP194(p, game.SkillThieving, 701) // 701.7 upstream, truncated
				api.EmitCustomEvent("diary:task", map[string]any{
					"player": p, "diary": "wilderness",
					"task": "steal-from-the-rogues-chest"})
				return true
			})
	},
}

// --- PartyRoom ------------------------------------------------------------

const (
	partyChestClosed195 = 26193
	partyChestOpen195   = 2418
	partyLeverCost195   = 1000
	partyBalloons195    = 200
	partyCapacity195    = 216
)

type partyOffer195 struct {
	itemID int
	amount int
}

var partyChest195 = struct {
	sync.Mutex
	offers []partyOffer195
}{}

// partyBalloonChance195: one balloon's odds of carrying an
// item at a full chest (upstream MAX_ODDS 0.5 scaled by fill).
func partyBalloonChance195(offered int) float64 {
	if offered <= 0 {
		return 0
	}
	chance := 0.5 * float64(offered) / float64(partyCapacity195)
	if chance > 0.5 {
		chance = 0.5
	}
	return chance
}

var PartyRoomPlugin = plugins.Plugin{
	Name:        "PartyRoom",
	Description: "Adds the Falador Party Room: the party chest, its offer interface and the balloon drops.",
	Register: func(api *plugins.Api) {
		instance.remember("PartyRoom", api)
		openChest := func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			partyChest195.Lock()
			offers := len(partyChest195.offers)
			partyChest195.Unlock()
			p.SendMessage(fmt.Sprintf(
				"The party chest holds %d offered stack(s). Pull a lever for %d coins to drop the balloons.",
				offers, partyLeverCost195))
			// Offer interface is chatbox-driven (named gap):
			// offer the first tradeable stack carried.
			prompt194("PartyRoom", p, "Party chest",
				"Offer an item to the chest", func() {
					if p.Inventory() == nil {
						return
					}
					for _, item := range p.Inventory().Items() {
						if item.ID() > 0 && item.Amount() > 0 && item.ID() != 995 {
							take194(p, item.ID(), item.Amount())
							partyChest195.Lock()
							partyChest195.offers = append(partyChest195.offers,
								partyOffer195{item.ID(), item.Amount()})
							partyChest195.Unlock()
							p.SendMessage("You offer the item to the party chest.")
							return
						}
					}
					p.SendMessage("You have nothing to offer.")
				},
				"Cancel", func() {})
			return true
		}
		api.OnObjectClick([]int{partyChestClosed195}, 1, openChest)
		api.OnObjectClick([]int{partyChestOpen195}, 2, openChest)
		// party-room:fill-chest (Phase 206: the rotten
		// potato on the chest; nobody listened, so the use
		// fell through). The payload is the asker's typed
		// request ({ObjectID, Items, Handled, Result}),
		// read/written by reflection; a non-chest object
		// stays unhandled so the use falls through.
		api.OnCustomEvent("party-room:fill-chest", func(payload any) {
			v := reflect.ValueOf(payload)
			if v.Kind() == reflect.Pointer && !v.IsNil() {
				v = v.Elem()
			}
			if v.Kind() != reflect.Struct {
				return
			}
			objectID := payloadFieldInt197(payload, "ObjectID")
			if objectID != partyChestClosed195 &&
				objectID != partyChestOpen195 {
				return
			}
			var items []partyOffer195
			if f := v.FieldByName("Items"); f.IsValid() &&
				f.Kind() == reflect.Slice {
				for i := 0; i < f.Len(); i++ {
					row := f.Index(i)
					if row.Kind() != reflect.Struct {
						continue
					}
					id, amount := 0, 0
					if g := row.FieldByName("ID"); g.IsValid() {
						id = attrNumber(g.Interface())
					}
					if g := row.FieldByName("Amount"); g.IsValid() {
						amount = attrNumber(g.Interface())
					}
					if id > 0 && amount > 0 {
						items = append(items, partyOffer195{id, amount})
					}
				}
			}
			partyChest195.Lock()
			ok := len(partyChest195.offers)+len(items) <= partyCapacity195
			if ok {
				partyChest195.offers = append(partyChest195.offers, items...)
			}
			partyChest195.Unlock()
			setPayloadField197(payload, "Handled", true)
			if f := v.FieldByName("Result"); f.IsValid() && f.CanSet() &&
				f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.Struct {
				result := reflect.New(f.Type().Elem())
				if g := result.Elem().FieldByName("OK"); g.IsValid() && g.CanSet() {
					g.SetBool(ok)
				}
				if !ok {
					if g := result.Elem().FieldByName("Reason"); g.IsValid() && g.CanSet() {
						g.SetString("full")
					}
				}
				f.Set(result)
			}
		})
		api.OnObjectClick([]int{2421, 26194}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if !take194(p, 995, partyLeverCost195) {
					p.SendMessage("You need 1,000 coins to pull the lever.")
					return true
				}
				partyChest195.Lock()
				offers := partyChest195.offers
				partyChest195.offers = nil
				partyChest195.Unlock()
				// Balloons drop over the room; each offered stack
				// rides one balloon a nearby player can burst
				// (ground-item balloons are a named gap: stacks
				// go to players in the room, else back to puller).
				recipients := []*game.Player{p}
				for _, other := range api.WorldPlayers() {
					if other != p && inBounds194(other.Location(),
						3037, 3055, 3370, 3383, 0) {
						recipients = append(recipients, other)
					}
				}
				for i, offer := range offers {
					give194(recipients[i%len(recipients)], offer.itemID, offer.amount)
				}
				p.SendMessage("Balloons drop from the ceiling!")
				return true
			})
	},
}

// --- ThermonuclearSmokeDevil ----------------------------------------------

const (
	thermoBoss195     = 499
	thermoKillAttr195 = "boss:thermonuclear-smoke-devil:kills"
	thermoSlayer195   = 93
)

// thermoMask195: facemask, earmuffs, nose peg or a Slayer
// helmet protects from the smoke (upstream entrance rule).
func thermoMask195(p *game.Player) bool {
	name := strings.ToLower(p.ItemName(wornID(p, game.HeadSlot)))
	for _, mask := range []string{"facemask", "earmuffs", "nose peg",
		"slayer helmet", "black mask"} {
		if strings.Contains(name, mask) {
			return true
		}
	}
	return false
}

var ThermonuclearSmokeDevilPlugin = plugins.Plugin{
	Name:        "ThermonuclearSmokeDevil",
	Description: "The Thermonuclear smoke devil boss room by Castle Wars: crevice entrance, 93 Slayer requirement, facemask rule and its single ranged-magic attack.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ThermonuclearSmokeDevil", api)
		api.PersistAttribute(thermoKillAttr195, 0)
		api.OnObjectClick([]int{535, 536}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if event.ObjectID == 536 {
					p.SetLocation(game.Location{X: 2379, Y: 9452, Z: 0})
					return true
				}
				if skillLevel194(p, game.SkillSlayer) < thermoSlayer195 {
					p.SendMessage("You need a Slayer level of 93 to enter here.")
					return true
				}
				if !thermoMask195(p) {
					p.SendMessage("The smoke is too thick; you need protection for your face.")
					return true
				}
				p.SetLocation(game.Location{X: 2376, Y: 9452, Z: 0})
				return true
			})
		// Its attack is typeless-leaning ranged-magic: prayer
		// only partly helps (upstream Typeless unit; modelled
		// as a floor under accurate hits).
		api.OnCombatHitDamage(func(event *plugins.CombatHitDamageEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			if npcID194(event.Attacker.AsNPC()) != thermoBoss195 {
				return
			}
			damage, _ := event.Damage.(*game.HitDamage)
			if damage != nil && event.Accurate && damage.Damage() == 0 {
				damage.SetDamage(1 + int(randFloat195()*8))
				if hit, _ := event.Hit.(*game.PendingHit); hit != nil {
					hit.UpdateTotalDamage()
				}
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event != nil && event.NpcID == thermoBoss195 {
				killCount195(event.Killer, thermoKillAttr195,
					"Thermonuclear smoke devil")
			}
		})
	},
}

// --- ShellbaneGryphon -----------------------------------------------------

const shellbaneKillAttr195 = "shellbane-gryphon:kills"

// shellbaneKnockback195: the knockback special shoves
// players under 40kg worn weight (upstream Common).
func shellbaneKnockback195(wornKg float64) bool { return wornKg < 40 }

var ShellbaneGryphonPlugin = plugins.Plugin{
	Name:        "ShellbaneGryphon",
	Description: "The Shellbane gryphon: its private cave under the Great Conch, its attacks, knockback, spit and whirlwind specials, the kill, and Elder Nama.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ShellbaneGryphon", api)
		api.PersistAttribute(shellbaneKillAttr195, 0)
		api.PersistAttribute("shellbane-gryphon:met-nama", false)
		api.OnObjectInteractionNamed("Cave entrance",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !questAsk194("ShellbaneGryphon", p,
						"quest:is-complete", "troubled-tortugans") &&
						!attrBool194(p, "shellbane-gryphon:met-nama") {
						p.SendMessage("Elder Nama should know more about this cave.")
						return true
					}
					p.SetLocation(game.Location{X: 3168, Y: 8873, Z: 0})
					if boss := npcID195("gryphon_boss"); boss != 0 {
						api.SpawnNpc(boss, game.Location{X: 3178, Y: 8871, Z: 0}, p)
					}
					return true
				},
			})
		api.OnObjectInteractionNamed("Cave exit",
			map[string]plugins.ObjectInteractionHandler{
				"Exit": func(event *plugins.ObjectInteractionEvent) bool {
					event.Player.SetLocation(game.Location{X: 3176, Y: 2476, Z: 0})
					return true
				},
			})
		api.OnNpcInteraction("Elder Nama",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("shellbane-gryphon:met-nama", true)
					p.SendMessage("Elder Nama warns you about the gryphon below the Great Conch.")
					return true
				},
				"Statistics": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SendMessage(fmt.Sprintf("Shellbane Gryphon kills: %d.",
						attrInt194(p, shellbaneKillAttr195)))
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil {
				return
			}
			if boss := npcID195("gryphon_boss"); boss != 0 && event.NpcID == boss {
				killCount195(event.Killer, shellbaneKillAttr195, "Shellbane Gryphon")
			}
		})
	},
}
