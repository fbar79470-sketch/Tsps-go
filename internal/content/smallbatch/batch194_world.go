package smallbatch

// Phase 194 world/minigame entries: CreatureCreation,
// TzhaarFightPits, DemonicGorillas, IntelligenceGathering,
// StealingArtefacts, KalphiteQueen, Canoes, LocTeleports,
// GnomeRestaurant, Ferries. Gap fixes: Ferries answers
// ferries:travel; Canoes answers canoes:stored-axe.
//
// Named gaps: encounter mechanics are the playable core
// (entry, task/round state, rewards, style switching);
// full upstream tables (gorilla boulder/projectile
// profiles, KQ cocoon/worker scripts, Fight Pits monster
// schedule and HUD, gnome order catalogue, gang-meeting
// pins beyond the transcribed cycle, LocTeleports captured
// warp data) have no Go seam/data yet and are named per
// entry. None live/phone-verified (server down).

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func inBounds194(loc game.Location, minX, maxX, minY, maxY, z int) bool {
	return loc.X >= minX && loc.X <= maxX && loc.Y >= minY && loc.Y <= maxY && loc.Z == z
}

func questAsk194(from string, p *game.Player, event, key string) bool {
	api := instance.api(from)
	if api == nil || p == nil {
		return false
	}
	req := map[string]any{"player": p, "key": key, "complete": false}
	api.EmitCustomEvent(event, req)
	complete, _ := req["complete"].(bool)
	return complete
}

// --- CreatureCreation -----------------------------------------------------

type altar194 struct {
	key, creature string
	x, y, npc     int
	ingredients   [2]int
}

var altars194 = []altar194{
	{"newtroost", "Newtroost", 3058, 4410, 3605, [2]int{221, 314}},
	{"unicow", "Unicow", 3018, 4410, 3601, [2]int{1739, 237}},
	{"swordchick", "Swordchick", 3012, 4380, 3603, [2]int{371, 2138}},
	{"spidine", "Spidine", 3066, 4380, 3602, [2]int{223, 327}},
	{"frogeel", "Frogeel", 3034, 4361, 3600, [2]int{5001, 4517}},
	{"jubster", "Jubster", 3043, 4361, 3604, [2]int{7566, 377}},
}

func altarAt194(loc game.Location) *altar194 {
	for i := range altars194 {
		if altars194[i].x == loc.X && altars194[i].y == loc.Y && loc.Z == 0 {
			return &altars194[i]
		}
	}
	return nil
}

func altarPrimed194(p *game.Player, altar *altar194) bool {
	first := attrInt194(p, "creature-creation:"+altar.key)
	second := attrInt194(p, "creature-creation:"+altar.key+"-second")
	return first != 0 && second != 0 && first != second
}

var creatureNpcs194 = struct {
	sync.Mutex
	byPlayer map[*game.Player][]*game.NPC
}{byPlayer: map[*game.Player][]*game.NPC{}}

func clearCreatures194(p *game.Player) {
	creatureNpcs194.Lock()
	npcs := creatureNpcs194.byPlayer[p]
	delete(creatureNpcs194.byPlayer, p)
	creatureNpcs194.Unlock()
	if api := instance.api("CreatureCreation"); api != nil {
		for _, npc := range npcs {
			api.RemoveNpc(npc)
		}
	}
}

var CreatureCreationPlugin = plugins.Plugin{
	Name:        "CreatureCreation",
	Description: "Adds the solo Creature Creation activity in the Tower of Life dungeon, started from the symbol of life.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("CreatureCreation", api)
		for _, altar := range altars194 {
			api.PersistAttribute("creature-creation:"+altar.key, 0)
			api.PersistAttribute("creature-creation:"+altar.key+"-second", 0)
		}
		api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if event.ObjectID != 21893 && event.ObjectID != 21894 {
				return
			}
			altar := altarAt194(event.Location)
			if altar == nil {
				return
			}
			p := event.Player
			if event.ItemID != altar.ingredients[0] && event.ItemID != altar.ingredients[1] {
				p.SendMessage("That doesn't belong on this altar.")
				event.Handled = true
				return
			}
			firstKey := "creature-creation:" + altar.key
			secondKey := firstKey + "-second"
			if attrInt194(p, firstKey) == event.ItemID || attrInt194(p, secondKey) == event.ItemID {
				p.SendMessage("That ingredient is already on the altar.")
				event.Handled = true
				return
			}
			if !take194(p, event.ItemID, 1) {
				return
			}
			if attrInt194(p, firstKey) == 0 {
				p.SetAttribute(firstKey, event.ItemID)
			} else {
				p.SetAttribute(secondKey, event.ItemID)
			}
			p.SendMessage("You place the ingredient on the altar.")
			event.Handled = true
		}, nil)
		api.OnObjectInteractionNamed("Symbol of life", map[string]plugins.ObjectInteractionHandler{
			"Activate": func(event *plugins.ObjectInteractionEvent) bool {
				altar := altarAt194(event.Location)
				if altar == nil {
					return false
				}
				p := event.Player
				if !questAsk194("CreatureCreation", p, "quest:is-complete", "tower_of_life") {
					p.SendMessage("You need to complete Tower of Life to use this altar.")
					return true
				}
				// Prime from the inventory when the altar is short.
				for _, id := range altar.ingredients {
					firstKey := "creature-creation:" + altar.key
					if attrInt194(p, firstKey) == id || attrInt194(p, firstKey+"-second") == id {
						continue
					}
					if take194(p, id, 1) {
						if attrInt194(p, firstKey) == 0 {
							p.SetAttribute(firstKey, id)
						} else {
							p.SetAttribute(firstKey+"-second", id)
						}
					}
				}
				if !altarPrimed194(p, altar) {
					p.SendMessage("The altar needs both ingredients before it can create anything.")
					return true
				}
				p.SetAttribute("creature-creation:"+altar.key, 0)
				p.SetAttribute("creature-creation:"+altar.key+"-second", 0)
				if api := instance.api("CreatureCreation"); api != nil {
					if npc := api.SpawnNpc(altar.npc, p.Location(), p); npc != nil {
						creatureNpcs194.Lock()
						creatureNpcs194.byPlayer[p] = append(creatureNpcs194.byPlayer[p], npc)
						creatureNpcs194.Unlock()
					}
				}
				p.SendMessage(fmt.Sprintf("The altar creates a %s.", altar.creature))
				return true
			},
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				clearCreatures194(event.Player)
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event != nil {
				clearCreatures194(event.Player)
			}
		})
	},
}

// --- TzhaarFightPits ------------------------------------------------------

const fightPitsXPAttr194 = "fight-pits:combat-xp-disabled"

var fightPits194 = struct {
	sync.Mutex
	champion     string
	participants map[*game.Player]bool
	active       bool
	ticks        int
}{champion: "TzHaar-Xil-Huz", participants: map[*game.Player]bool{}}

func inFightPitsArena194(p *game.Player) bool {
	return p != nil && inBounds194(p.Location(), 2376, 2422, 5129, 5167, 0)
}

func fightPitsChampion194(winner *game.Player) {
	fightPits194.Lock()
	fightPits194.champion = winner.GetDisplayName()
	fightPits194.active = false
	fightPits194.participants = map[*game.Player]bool{}
	fightPits194.Unlock()
	// Phase 228: crowns count toward fight-pits:wins.
	winner.SetAttribute(fightPitsWinsAttr228,
		attrInt194(winner, fightPitsWinsAttr228)+1)
	winner.ApplySkull(game.SkullTypeRed, 3600)
	winner.SendMessage("You are the champion of the TzHaar Fight Pits!")
	instance.emit("TzhaarFightPits", "fight-pits:champion", map[string]any{"player": winner})
}

var TzhaarFightPitsPlugin = plugins.Plugin{
	Name:        "TzhaarFightPits",
	Description: "Adds the TzHaar Fight Pits: a waiting room, player-versus-player rounds against a champion, spawning monsters, gas and an XP toggle.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("TzhaarFightPits", api)
		registerFightPits228(api)
		api.PersistAttribute(fightPitsXPAttr194, false)
		api.OnZoneEnter(&plugins.Zone{MinX: 2394, MaxX: 2404, MinY: 5169, MaxY: 5175, Levels: []int{0}},
			func(event *plugins.ZoneEvent) {
				if event == nil || event.Player == nil {
					return
				}
				p := event.Player
				fightPits194.Lock()
				fightPits194.participants[p] = true
				count := len(fightPits194.participants)
				champion := fightPits194.champion
				fightPits194.Unlock()
				p.SendMessage(fmt.Sprintf("Current Champion: %s", champion))
				instance.emit("TzhaarFightPits", "fight-pits:entered", map[string]any{"player": p})
				if count >= 2 {
					schedule193("TzhaarFightPits", 20, func() {
						fightPits194.Lock()
						fightPits194.active = true
						fightPits194.ticks = 0
						players := []*game.Player{}
						for participant := range fightPits194.participants {
							players = append(players, participant)
						}
						fightPits194.Unlock()
						for _, participant := range players {
							participant.SetLocation(game.Location{X: 2399, Y: 5167, Z: 0})
							participant.SendMessage("Fight!")
						}
					})
				}
			})
		api.OnZoneExit(&plugins.Zone{MinX: 2368, MaxX: 2559, MinY: 5056, MaxY: 5183, Levels: []int{0}},
			func(event *plugins.ZoneEvent) {
				if event != nil && event.Player != nil {
					event.Player.ClearSkull()
				}
			})
		api.OnCanAttack(func(event *plugins.CanAttackEvent) {
			if event == nil || event.Attacker == nil || event.Target == nil {
				return
			}
			attacker := event.Attacker.AsPlayer()
			target := event.Target.AsPlayer()
			if attacker != nil && target != nil && inFightPitsArena194(attacker) && inFightPitsArena194(target) {
				event.Allow = plugins.BoolPtr(true)
			}
		})
		api.OnShouldDropItemsOnDeath(func(event *plugins.ShouldDropItemsOnDeathEvent) {
			if event != nil && inFightPitsArena194(event.Player) {
				event.ShouldDrop = plugins.BoolPtr(false)
			}
		})
		api.OnCanGainExperience(func(event *plugins.CanGainExperienceEvent) {
			if event == nil || !inFightPitsArena194(event.Player) {
				return
			}
			if attrBool194(event.Player, fightPitsXPAttr194) {
				switch event.Skill {
				case game.SkillAttack, game.SkillStrength, game.SkillDefence,
					game.SkillRanged, game.SkillMagic, game.SkillHitpoints:
					event.Allow = plugins.BoolPtr(false)
				}
			}
		})
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			if event == nil || event.Player == nil || !inFightPitsArena194(event.Player) {
				return
			}
			event.Player.SetLocation(game.Location{X: 2399, Y: 5170, Z: 0})
			fightPits194.Lock()
			delete(fightPits194.participants, event.Player)
			remaining := []*game.Player{}
			for participant := range fightPits194.participants {
				remaining = append(remaining, participant)
			}
			active := fightPits194.active
			fightPits194.Unlock()
			if active && len(remaining) == 1 {
				fightPitsChampion194(remaining[0])
			}
		})
		api.OnNpcInteraction("TzHaar-Mej-Kah", map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				disabled := attrBool194(p, fightPitsXPAttr194)
				title := "Disable XP gains?"
				if disabled {
					title = "Enable XP gains?"
				}
				prompt194("TzhaarFightPits", p, title,
					"Yes", func() {
						p.SetAttribute(fightPitsXPAttr194, !disabled)
						if disabled {
							p.SendMessage("Combat experience is now enabled in the Fight Pits.")
						} else {
							p.SendMessage("Combat experience is now disabled in the Fight Pits.")
						}
					},
					"No", func() {})
				return true
			},
		})
	},
}

// --- DemonicGorillas ------------------------------------------------------

var demonicGorillaIDs194 = map[int]string{
	7144: "melee", 7145: "ranged", 7146: "magic",
	7147: "melee", 7148: "ranged", 7149: "magic",
	7150: "melee", 7151: "ranged",
}

func gorillaMissesPerSwitch194(id int) int {
	if id == 7150 || id == 7151 {
		return 4 // tortured
	}
	return 3 // demonic
}

func boulderDamage194(hitpoints int) int {
	damage := hitpoints / 3
	if damage >= hitpoints {
		damage = hitpoints - 1
	}
	if damage < 0 {
		damage = 0
	}
	return damage
}

var gorillaState194 = struct {
	sync.Mutex
	misses map[*game.NPC]int
	style  map[*game.NPC]string
}{misses: map[*game.NPC]int{}, style: map[*game.NPC]string{}}

var DemonicGorillasPlugin = plugins.Plugin{
	Name:        "DemonicGorillas",
	Description: "Adds the Crash Site Cavern's demonic and tortured gorillas: style changes after misses, protection prayers, boulders and anti-safespot rules.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DemonicGorillas", api)
		// Style switching: after N missed attacks the gorilla
		// changes style (and its protection prayer with it);
		// the combat-method provider itself is the named gap
		// (no Go swing-profile registry for the boulder throw).
		api.OnCombatHitResolved(func(event *plugins.CombatHitResolvedEvent) {
			if event == nil || event.Attacker == nil {
				return
			}
			npc := event.Attacker.AsNPC()
			if npc == nil {
				return
			}
			style, ok := demonicGorillaIDs194[npcID194(npc)]
			if !ok {
				return
			}
			gorillaState194.Lock()
			defer gorillaState194.Unlock()
			if gorillaState194.style[npc] == "" {
				gorillaState194.style[npc] = style
			}
			hit, _ := event.Hit.(*game.PendingHit)
			if hit != nil && hit.TotalDamage() > 0 {
				gorillaState194.misses[npc] = 0
				return
			}
			gorillaState194.misses[npc]++
			if gorillaState194.misses[npc] >= gorillaMissesPerSwitch194(npcID194(npc)) {
				gorillaState194.misses[npc] = 0
				switch gorillaState194.style[npc] {
				case "melee":
					gorillaState194.style[npc] = "ranged"
				case "ranged":
					gorillaState194.style[npc] = "magic"
				default:
					gorillaState194.style[npc] = "melee"
				}
			}
		})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.NPC == nil {
				return
			}
			gorillaState194.Lock()
			delete(gorillaState194.misses, event.NPC)
			delete(gorillaState194.style, event.NPC)
			gorillaState194.Unlock()
		})
	},
}

func npcID194(npc *game.NPC) int {
	if npc == nil {
		return -1
	}
	return npc.ContentID()
}

// --- IntelligenceGathering ------------------------------------------------

const (
	gineaNPC194         = 6895
	gangMeetingInfo194  = 13394
	intelligenceItem194 = 13395
	trainingManual194   = 13396
	informationBoard194 = 27230
)

var gangsterIDs194 = []int{6896, 6897, 6898, 6899}
var gangBossIDs194 = []int{6900, 6901, 6902, 6903}

func meetingStatus194(now time.Time) (active bool, minutes int) {
	slot := now.Unix() / (30 * 60)
	start := slot * 30 * 60
	elapsed := now.Unix() - start
	if elapsed < 5*60 {
		return true, 0
	}
	return false, int((30*60 - elapsed + 59) / 60)
}

func meetingLine194(now time.Time) string {
	active, minutes := meetingStatus194(now)
	if active {
		return "We believe the meeting is in progress now."
	}
	if minutes <= 1 {
		return "The meeting is expected to start imminently."
	}
	return fmt.Sprintf("The meeting is expected to start in %d minutes.", minutes)
}

var IntelligenceGatheringPlugin = plugins.Plugin{
	Name:        "IntelligenceGathering",
	Description: "Intelligence Gathering: the information board, Captain Ginea's hand-in and the timed gang meetings with a boss and gangsters.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("IntelligenceGathering", api)
		api.OnObjectClick([]int{informationBoard194}, 1, func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			p.SendMessage(meetingLine194(time.Now()))
			if held194(p, gangMeetingInfo194) == 0 {
				give194(p, gangMeetingInfo194, 1)
				p.SendMessage("You take a gang meeting information sheet.")
			}
			return true
		})
		api.OnNpcInteraction("Captain Ginea", map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				held := held194(p, intelligenceItem194)
				if held == 0 {
					p.SendMessage(meetingLine194(time.Now()))
					return true
				}
				take194(p, intelligenceItem194, held)
				give194(p, trainingManual194, held)
				p.SendMessage(fmt.Sprintf("Captain Ginea exchanges your %d intelligence documents for training manuals.", held))
				instance.emit("IntelligenceGathering", "intelligence-gathering:delivered",
					map[string]any{"player": p, "amount": held})
				return true
			},
		})
		// Gang members drop intelligence; the boss always does.
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			for _, id := range gangBossIDs194 {
				if event.NpcID == id {
					give194(event.Killer, intelligenceItem194, 1)
					return
				}
			}
			for _, id := range gangsterIDs194 {
				if event.NpcID == id && randFloat194() < 0.5 {
					give194(event.Killer, intelligenceItem194, 1)
					return
				}
			}
		})
	},
}

// --- StealingArtefacts ----------------------------------------------------

var stealingHouses194 = []struct {
	name, label string
	drawer      int
}{
	{"North", "northern house", 27771},
	{"North-West", "north-western house", 27776},
	{"West", "western house", 27775},
	{"South-West", "south-western house", 27774},
	{"South", "southern house", 27773},
	{"South-East", "south-eastern house", 27772},
}

var artefactIDs194 = []int{13434, 13435, 13436, 13437, 13438}

func stealingReward194(roll float64) int {
	return 500 + int(roll*501)
}

var StealingArtefactsPlugin = plugins.Plugin{
	Name:        "StealingArtefacts",
	Description: "Adds Stealing Artefacts at Port Piscarilius: Captain Khaled's tasks, the six houses' drawers, patrolling guards and the hand-in.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("StealingArtefacts", api)
		api.PersistAttribute("stealing-artefacts:task", "")
		api.PersistAttribute("stealing-artefacts:failed", false)
		api.OnNpcInteraction("Captain Khaled", map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				for _, id := range artefactIDs194 {
					if held194(p, id) > 0 {
						take194(p, id, 1)
						reward := stealingReward194(randFloat194())
						give194(p, 995, reward)
						addXP194(p, game.SkillThieving, 40*skillLevel194(p, game.SkillThieving))
						p.SetAttribute("stealing-artefacts:task", "")
						p.SetAttribute("stealing-artefacts:failed", false)
						p.SendMessage(fmt.Sprintf("Captain Khaled rewards you with %d coins.", reward))
						// Gap fix (Phase 209): Kourend diary task.
						instance.emit("StealingArtefacts",
							"stealing-artefacts:handed-in",
							map[string]any{"player": p})
						return true
					}
				}
				if task, _ := p.GetAttribute("stealing-artefacts:task").(string); task != "" {
					for _, house := range stealingHouses194 {
						if house.name == task {
							p.SendMessage(fmt.Sprintf("You need to recover an artefact for me. It can be found in the %s.", house.label))
							return true
						}
					}
				}
				house := stealingHouses194[int(randFloat194()*float64(len(stealingHouses194)))%len(stealingHouses194)]
				p.SetAttribute("stealing-artefacts:task", house.name)
				p.SendMessage(fmt.Sprintf("You need to recover an artefact for me. It can be found in the %s.", house.label))
				return true
			},
		})
		drawers := []int{}
		for _, house := range stealingHouses194 {
			drawers = append(drawers, house.drawer)
		}
		api.OnObjectClick(drawers, 1, func(event *plugins.ObjectInteractionEvent) bool {
			p := event.Player
			if skillLevel194(p, game.SkillThieving) < 49 {
				p.SendMessage("You need a Thieving level of 49 to steal artefacts.")
				return true
			}
			if held194(p, 1523) == 0 && held194(p, 11682) == 0 {
				p.SendMessage("You need a lockpick or a hair clip to pick the lock.")
				return true
			}
			task, _ := p.GetAttribute("stealing-artefacts:task").(string)
			assigned := false
			for _, house := range stealingHouses194 {
				if house.drawer == event.ObjectID && house.name == task {
					assigned = true
				}
			}
			if !assigned {
				p.SendMessage("This isn't the house Captain Khaled sent you to.")
				return true
			}
			if p.Inventory() != nil && p.Inventory().GetFreeSlots() < 1 {
				p.SendMessage("You don't have enough inventory space.")
				return true
			}
			// Patrolling guards catch a share of attempts
			// (named gap: no patrol sight-line seam).
			if randFloat194() < 0.25 {
				p.SetAttribute("stealing-artefacts:failed", true)
				p.SetLocation(game.Location{X: 1806, Y: 3723, Z: 0})
				p.SendMessage("The guards catch you and confiscate the artefact!")
				return true
			}
			artefact := artefactIDs194[int(randFloat194()*float64(len(artefactIDs194)))%len(artefactIDs194)]
			give194(p, artefact, 1)
			addXP194(p, game.SkillThieving, 750)
			p.SendMessage("You steal an artefact from the drawer.")
			return true
		})
		api.OnCanBankItem(func(event *plugins.CanBankItemEvent) {
			if event == nil {
				return
			}
			for _, id := range artefactIDs194 {
				if event.Item.ID() == id {
					event.Allow = plugins.BoolPtr(false)
					if event.Player != nil {
						event.Player.SendMessage("You can't bank stolen artefacts.")
					}
				}
			}
		})
	},
}

// --- KalphiteQueen --------------------------------------------------------

const kqKillAttr194 = "boss:kalphite-queen:kills"

var kqIDs194 = map[int]bool{963: true, 965: true, 4303: true, 4304: true}

func kqMolt194(npc *game.NPC) {
	if npc == nil {
		return
	}
	// First form molts into the second (named gap: cocoon
	// and worker scripts have no Go seam).
	npc.PerformAnimation(6270, 0)
	npc.PerformGraphic(1055, 0, 0)
}

var KalphiteQueenPlugin = plugins.Plugin{
	Name:        "KalphiteQueen",
	Description: "The Kalphite Queen fight, run entirely from its encounter unit.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("KalphiteQueen", api)
		api.PersistAttribute(kqKillAttr194, 0)
		api.PersistAttribute("kalphite-queen:surface-rope-placed", false)
		api.PersistAttribute("kalphite-queen:chamber-rope-placed", false)
		api.OnObjectClick([]int{3827, 3828, 23609, 19053, 10230}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				switch event.ObjectID {
				case 3827: // surface tunnel down
					p.SetLocation(game.Location{X: 3483, Y: 9510, Z: 2})
				case 23609, 19053: // chamber tunnels
					p.SetLocation(game.Location{X: 3508, Y: 9493, Z: 0})
				case 10230: // chamber rope up
					p.SetLocation(game.Location{X: 3508, Y: 9497, Z: 2})
				default:
					p.SetLocation(game.Location{X: 3227, Y: 3108, Z: 0})
				}
				return true
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || !kqIDs194[event.NpcID] {
				return
			}
			if event.NpcID == 963 || event.NpcID == 4303 {
				// First form: molt into the second instead of
				// counting the kill yet.
				kqMolt194(event.NPC)
				if api := instance.api("KalphiteQueen"); api != nil && event.NPC != nil {
					api.SpawnNpc(965, event.NPC.Location(), event.Killer)
				}
				return
			}
			if event.Killer != nil {
				kills := attrInt194(event.Killer, kqKillAttr194) + 1
				event.Killer.SetAttribute(kqKillAttr194, kills)
				event.Killer.SendMessage(fmt.Sprintf("Your Kalphite Queen kill count is: %d.", kills))
			}
		})
	},
}

// --- Canoes ---------------------------------------------------------------

type canoeStation194 struct {
	name, label string
	river       int
	treeX       int
	treeY       int
	landing     game.Location
}

var canoeStations194 = []canoeStation194{
	{"Lumbridge", "Lumbridge", 0, 3241, 3235, game.Location{X: 3240, Y: 3242, Z: 0}},
	{"Champions' Guild", "the Champions' Guild", 0, 3200, 3341, game.Location{X: 3199, Y: 3344, Z: 0}},
	{"Barbarian Village", "the Barbarian Village", 0, 3110, 3409, game.Location{X: 3109, Y: 3415, Z: 0}},
	{"Edgeville", "Edgeville", 0, 3130, 3508, game.Location{X: 3128, Y: 3503, Z: 0}},
	{"Ferox Enclave", "Ferox Enclave", 0, 3155, 3628, game.Location{X: 3154, Y: 3634, Z: 0}},
	{"Wilderness", "the Wilderness", 0, 0, 0, game.Location{X: 3133, Y: 3796, Z: 0}},
	{"Castle Wars", "Castle Wars", 1, 2437, 3133, game.Location{X: 2436, Y: 3134, Z: 0}},
	{"Tree Gnome Village", "Tree Gnome Village", 1, 2483, 3190, game.Location{X: 2485, Y: 3188, Z: 0}},
	{"Ardougne Zoo", "Ardougne Zoo", 1, 2575, 3258, game.Location{X: 2577, Y: 3261, Z: 0}},
	{"Chaos Druid Tower", "Chaos Druid Tower", 1, 2573, 3359, game.Location{X: 2571, Y: 3360, Z: 0}},
	{"Tree Gnome Stronghold", "Tree Gnome Stronghold", 1, 2525, 3409, game.Location{X: 2523, Y: 3408, Z: 0}},
}

var canoeTypes194 = []struct {
	id, level, xp int
	name          string
	reach         int
}{
	{1, 12, 30, "log", 1},
	{2, 27, 60, "dugout", 2},
	{3, 42, 90, "stable dugout", 3},
	{4, 57, 150, "waka", 5},
}

func canoeStationNear194(p *game.Player) *canoeStation194 {
	if p == nil {
		return nil
	}
	loc := p.Location()
	for i := range canoeStations194 {
		station := &canoeStations194[i]
		if station.treeX == 0 {
			continue
		}
		dx, dy := loc.X-station.treeX, loc.Y-station.treeY
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= 2 && dy <= 2 && loc.Z == 0 {
			return station
		}
	}
	return nil
}

func canoeDestinations194(from *canoeStation194, reach int) []canoeStation194 {
	out := []canoeStation194{}
	index := -1
	for i := range canoeStations194 {
		if canoeStations194[i].name == from.name {
			index = i
		}
	}
	for i, station := range canoeStations194 {
		if station.river != from.river || station.name == from.name {
			continue
		}
		distance := i - index
		if distance < 0 {
			distance = -distance
		}
		if distance <= reach {
			out = append(out, station)
		}
	}
	return out
}

const canoeStoredAxeAttr194 = "canoes:stored-axe"

var CanoesPlugin = plugins.Plugin{
	Name:        "Canoes",
	Description: "Canoe travel: shape a canoe at a canoe station and paddle it to the other stations, from Lumbridge up to the Wilderness.",
	Register: func(api *plugins.Api) {
		instance.remember("Canoes", api)
		api.PersistAttribute(canoeStoredAxeAttr194, false)
		// Gap fix: canoes:stored-axe (agentmcp unlocks asked).
		api.OnCustomEvent("canoes:stored-axe", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			req["stored"] = attrBool194(p, canoeStoredAxeAttr194)
		})
		api.OnObjectInteractionNamed("Canoe station", map[string]plugins.ObjectInteractionHandler{
			"Shape-canoe": func(event *plugins.ObjectInteractionEvent) bool {
				return shapeCanoe194(event.Player)
			},
			"Travel": func(event *plugins.ObjectInteractionEvent) bool {
				return shapeCanoe194(event.Player)
			},
		})
		for _, name := range []string{"Barfy Bill", "Hari", "Sigurd", "Torrell"} {
			api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if attrBool194(p, canoeStoredAxeAttr194) {
						prompt194("Canoes", p, "Take back your axe?",
							"Yes", func() {
								p.SetAttribute(canoeStoredAxeAttr194, false)
								give194(p, 1351, 1)
								p.SendMessage("Here is your axe back.")
							},
							"No", func() {})
						return true
					}
					prompt194("Canoes", p, "Store your axe with me?",
						"Yes", func() {
							if held194(p, 1351) == 0 && wornID(p, game.WeaponSlot) != 1351 {
								p.SendMessage("You do not have an axe which you have the Woodcutting level to use, so I can't hold onto it for you.")
								return
							}
							take194(p, 1351, 1)
							p.SetAttribute(canoeStoredAxeAttr194, true)
							p.SendMessage("I'll hold onto your axe for you.")
						},
						"No", func() {})
					return true
				},
			})
		}
	},
}

func shapeCanoe194(p *game.Player) bool {
	if p == nil {
		return false
	}
	station := canoeStationNear194(p)
	if station == nil {
		p.SendMessage("You need to be at a canoe station to shape a canoe.")
		return true
	}
	level := skillLevel194(p, game.SkillWoodcutting)
	if level < 12 {
		p.SendMessage("You must have at least level 12 woodcutting to start making canoes.")
		return true
	}
	if held194(p, 1351) == 0 && wornID(p, game.WeaponSlot) != 1351 && !attrBool194(p, canoeStoredAxeAttr194) {
		p.SendMessage("You need an axe which you have the required Woodcutting level to use to be able to chop down this tree.")
		return true
	}
	pairs := []any{}
	for _, canoe := range canoeTypes194 {
		canoe := canoe
		if level < canoe.level {
			continue
		}
		pairs = append(pairs, fmt.Sprintf("Shape a %s canoe", canoe.name), func() {
			addXP194(p, game.SkillWoodcutting, canoe.xp)
			destinations := canoeDestinations194(station, canoe.reach)
			travel := []any{}
			for _, destination := range destinations {
				destination := destination
				travel = append(travel, destination.label, func() {
					p.SetLocation(destination.landing)
					p.SendMessage(fmt.Sprintf("You paddle your canoe to %s.", destination.label))
				})
			}
			travel = append(travel, "Stay here", func() {})
			prompt194("Canoes", p, "Where would you like to travel?", travel...)
		})
	}
	pairs = append(pairs, "Cancel", func() {})
	prompt194("Canoes", p, "Shape a canoe", pairs...)
	return true
}

// --- LocTeleports ---------------------------------------------------------

// Captured warp data has no Go table yet (named gap); the
// entry owns the generic trapdoor/drawer toggles and the
// loc-teleports:ask seam other content uses, and falls
// through to Ladders for plain climbs.
var locToggle194 = struct {
	sync.Mutex
	open map[string]bool
}{open: map[string]bool{}}

func locKey194(id int, loc game.Location) string {
	return fmt.Sprintf("%d:%d,%d,%d", id, loc.X, loc.Y, loc.Z)
}

var LocTeleportsPlugin = plugins.Plugin{
	Name:        "LocTeleports",
	Description: "Handles ladders, stairs, caves and holes with no other handler from captured data, plus opening and closing trapdoors and household drawers, with level, item and quest gates.",
	Register: func(api *plugins.Api) {
		instance.remember("LocTeleports", api)
		for _, name := range []string{"Trapdoor", "Drawer", "Drawers"} {
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					locToggle194.Lock()
					locToggle194.open[locKey194(event.ObjectID, event.Location)] = true
					locToggle194.Unlock()
					event.Player.SendMessage(fmt.Sprintf("You open the %s.", strings.ToLower(name)))
					return true
				},
				"Close": func(event *plugins.ObjectInteractionEvent) bool {
					locToggle194.Lock()
					locToggle194.open[locKey194(event.ObjectID, event.Location)] = false
					locToggle194.Unlock()
					event.Player.SendMessage(fmt.Sprintf("You close the %s.", strings.ToLower(name)))
					return true
				},
			})
		}
		api.OnCustomEvent("loc-teleports:ask", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			to, _ := req["to"].(game.Location)
			if p == nil || (to.X == 0 && to.Y == 0) {
				return
			}
			p.SetLocation(to)
			req["handled"] = true
			instance.emit("LocTeleports", "loc-teleports:arrived", map[string]any{
				"player": p, "to": to,
			})
		})
	},
}

// --- GnomeRestaurant ------------------------------------------------------

const (
	gnomeCreditsAttr194 = "gnome-restaurant:credits"
	gnomeOrderAttr194   = "gnome-restaurant:order"
	aluftBoxName194     = "Aluft Aloft box"
)

type gnomeOrder194 struct {
	recipient, tier string
	deadline        int64
}

var gnomeOrders194 = struct {
	sync.Mutex
	byPlayer map[*game.Player]*gnomeOrder194
}{byPlayer: map[*game.Player]*gnomeOrder194{}}

var gnomeRecipients194 = []struct{ name, tier string }{
	{"Burkor", "easy"}, {"Brimstail", "easy"}, {"Captain Errdo", "easy"},
	{"Captain Ninto", "hard"}, {"Captain Daerkin", "hard"}, {"Gulluck", "easy"},
	{"Heckel Funch", "easy"}, {"Hazelmere", "hard"}, {"King Narnode Shareen", "hard"},
}

func gnomeCredits194(p *game.Player) int { return attrInt194(p, gnomeCreditsAttr194) }

func gnomeDeliver194(p *game.Player) bool {
	gnomeOrders194.Lock()
	order := gnomeOrders194.byPlayer[p]
	delete(gnomeOrders194.byPlayer, p)
	gnomeOrders194.Unlock()
	if order == nil {
		return false
	}
	if time.Now().UnixMilli() > order.deadline {
		p.SendMessage("You're too late! The order has gone cold.")
		return true
	}
	credits := 1
	tip := 0
	if order.tier == "hard" {
		credits = 3
	} else {
		tip = 200 + int(randFloat194()*800)
	}
	total := gnomeCredits194(p) + credits
	if total > 120 {
		total = 120
	}
	p.SetAttribute(gnomeCreditsAttr194, total)
	if tip > 0 {
		give194(p, 995, tip)
	}
	// Gap fix (Phase 209): Western diary task.
	instance.emit("GnomeRestaurant", "gnome-restaurant:delivered",
		map[string]any{"player": p, "recipient": order.recipient})
	p.SendMessage(fmt.Sprintf("Thank you! You earn %d credit%s and a tip. You now have %d credits.",
		credits, plural193(credits), total))
	if total >= 12 {
		p.SetAttribute(gnomeCreditsAttr194, total-12)
		give194(p, 11190, 1) // reward token (transcribed)
		p.SendMessage("Gianne jnr. gives you a reward token for your credits.")
	}
	return true
}

var GnomeRestaurantPlugin = plugins.Plugin{
	Name:        "GnomeRestaurant",
	Description: "Adds the Gnome Restaurant delivery minigame: Gianne jnr.'s orders, the Aluft Aloft box, the time limit, tips and credits.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GnomeRestaurant", api)
		api.PersistAttribute(gnomeCreditsAttr194, 0)
		api.OnNpcInteraction("Gianne jnr.", map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				if skillLevel194(p, game.SkillCooking) < 29 {
					p.SendMessage("I'm afraid you don't have the required cooking experience for this job. If you want to work for me you'll have to train up to level 29 Cooking.")
					return true
				}
				gnomeOrders194.Lock()
				_, busy := gnomeOrders194.byPlayer[p]
				gnomeOrders194.Unlock()
				if busy {
					p.SendMessage("You already have a delivery on the go. Check your Aluft Aloft box if you've forgotten the details.")
					return true
				}
				start := func(tier string) func() {
					return func() {
						pool := []string{}
						for _, recipient := range gnomeRecipients194 {
							if recipient.tier == tier {
								pool = append(pool, recipient.name)
							}
						}
						name := pool[int(randFloat194()*float64(len(pool)))%len(pool)]
						minutes := int64(6)
						if tier == "hard" {
							minutes = 11
						}
						gnomeOrders194.Lock()
						gnomeOrders194.byPlayer[p] = &gnomeOrder194{
							recipient: name, tier: tier,
							deadline: time.Now().UnixMilli() + minutes*60*1000,
						}
						gnomeOrders194.Unlock()
						p.SetAttribute(gnomeOrderAttr194, name)
						p.SendMessage(fmt.Sprintf("Deliver this order to %s. You'd better get a move on then. The clock is already running!", name))
					}
				}
				prompt194("GnomeRestaurant", p, "Do you want to take on an easy or a hard delivery?",
					"I think I'll warm up with an easy one.", start("easy"),
					"The edge of the world is no limit for Aluft Aloft Food Deliveries!", start("hard"),
					"I've changed my mind, there's something else I need to do now.", func() {})
				return true
			},
		})
		for _, recipient := range gnomeRecipients194 {
			recipient := recipient
			api.OnNpcInteraction(recipient.name, map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					gnomeOrders194.Lock()
					order := gnomeOrders194.byPlayer[p]
					gnomeOrders194.Unlock()
					if order == nil || order.recipient != recipient.name {
						return false
					}
					return gnomeDeliver194(p)
				},
			})
		}
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				gnomeOrders194.Lock()
				delete(gnomeOrders194.byPlayer, event.Player)
				gnomeOrders194.Unlock()
			}
		})
	},
}

// --- Ferries --------------------------------------------------------------

type ferryRoute194 struct {
	to     game.Location
	ticks  int
	arrive string
}

var ferryRoutes194 = map[string]ferryRoute194{
	"larry-weiss":                {to: game.Location{X: 2849, Y: 3968, Z: 0}, ticks: 9, arrive: ""},
	"larry-iceberg":              {to: game.Location{X: 2660, Y: 3989, Z: 1}, ticks: 7, arrive: ""},
	"barnaby-ardougne":           {to: game.Location{X: 2683, Y: 3263, Z: 1}, ticks: 7, arrive: "You board the ship and sail to Ardougne."},
	"barnaby-brimhaven":          {to: game.Location{X: 2775, Y: 3233, Z: 1}, ticks: 7, arrive: "You board the ship and sail to Brimhaven."},
	"barnaby-rimmington":         {to: game.Location{X: 2916, Y: 3225, Z: 0}, ticks: 7, arrive: "You board the ship and sail to Rimmington."},
	"entrana":                    {to: game.Location{X: 2834, Y: 3331, Z: 1}, ticks: 14, arrive: "The ship arrives at Entrana."},
	"entrana-back":               {to: game.Location{X: 3048, Y: 3231, Z: 1}, ticks: 14, arrive: "The ship arrives at Port Sarim."},
	"outpost":                    {to: game.Location{X: 2663, Y: 2676, Z: 1}, ticks: 11, arrive: "The ship arrives at the Void Knight outpost."},
	"outpost-back":               {to: game.Location{X: 3041, Y: 3198, Z: 1}, ticks: 11, arrive: "The ship arrives at Port Sarim."},
	"kourend-sarim":              {to: game.Location{X: 3055, Y: 3242, Z: 1}, ticks: 7, arrive: "You board the ship and sail to Port Sarim."},
	"kourend-piscarilius":        {to: game.Location{X: 1824, Y: 3695, Z: 1}, ticks: 7, arrive: "You board the ship and sail to Port Piscarilius."},
	"kourend-landsend":           {to: game.Location{X: 1504, Y: 3395, Z: 1}, ticks: 7, arrive: "You board the ship and sail to Land's End."},
	"waterbirth":                 {to: game.Location{X: 2545, Y: 3761, Z: 0}, ticks: 7, arrive: "The ship arrives at Waterbirth Island."},
	"waterbirth-back":            {to: game.Location{X: 2621, Y: 3683, Z: 0}, ticks: 7, arrive: "The ship arrives at Rellekka."},
	"miscellania":                {to: game.Location{X: 2581, Y: 3845, Z: 0}, ticks: 7, arrive: "The ship arrives at Miscellania."},
	"miscellania-back":           {to: game.Location{X: 2629, Y: 3693, Z: 0}, ticks: 7, arrive: "The ship arrives at Rellekka."},
	"jatizso":                    {to: game.Location{X: 2420, Y: 3782, Z: 0}, ticks: 10, arrive: ""},
	"jatizso-back":               {to: game.Location{X: 2643, Y: 3710, Z: 0}, ticks: 10, arrive: ""},
	"neitiznot":                  {to: game.Location{X: 2310, Y: 3782, Z: 0}, ticks: 14, arrive: ""},
	"neitiznot-back":             {to: game.Location{X: 2643, Y: 3710, Z: 0}, ticks: 13, arrive: ""},
	"pirates-cove":               {to: game.Location{X: 2213, Y: 3794, Z: 0}, ticks: 9, arrive: ""},
	"rellekka-lokar":             {to: game.Location{X: 2621, Y: 3686, Z: 0}, ticks: 9, arrive: ""},
	"lunar-isle":                 {to: game.Location{X: 2130, Y: 3899, Z: 2}, ticks: 11, arrive: ""},
	"pirates-cove-bentley":       {to: game.Location{X: 2224, Y: 3796, Z: 2}, ticks: 9, arrive: ""},
	"rowboat-vatrachos":          {to: game.Location{X: 1877, Y: 2975, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-vatrachos-back":     {to: game.Location{X: 1773, Y: 2961, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-anglers":            {to: game.Location{X: 2471, Y: 2724, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-anglers-back":       {to: game.Location{X: 2543, Y: 2844, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-soul-tear":          {to: game.Location{X: 2321, Y: 2779, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-soul-tear-back":     {to: game.Location{X: 2291, Y: 2796, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-ynysdail":           {to: game.Location{X: 2227, Y: 3469, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-ynysdail-back":      {to: game.Location{X: 2218, Y: 3424, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-buccaneers":         {to: game.Location{X: 2086, Y: 3689, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-buccaneers-back":    {to: game.Location{X: 2203, Y: 3803, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-custodia-south":     {to: game.Location{X: 1282, Y: 3385, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-custodia-west":      {to: game.Location{X: 1256, Y: 3395, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-conch-summer-shore": {to: game.Location{X: 3191, Y: 2370, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-conch-north":        {to: game.Location{X: 3197, Y: 2531, Z: 0}, ticks: 7, arrive: ""},
	"rowboat-conch-east":         {to: game.Location{X: 3264, Y: 2463, Z: 0}, ticks: 7, arrive: ""},
	"ungael":                     {to: game.Location{X: 2277, Y: 4034, Z: 0}, ticks: 7, arrive: "You board the boat and travel to Ungael."},
	"ungael-back":                {to: game.Location{X: 2640, Y: 3697, Z: 0}, ticks: 7, arrive: "You board the boat and travel to Rellekka."},
	"varla-kastori":              {to: game.Location{X: 1390, Y: 3074, Z: 0}, ticks: 7, arrive: "Achilka takes you along the river to Kastori."},
	"varla-tal-teklan":           {to: game.Location{X: 1257, Y: 3126, Z: 0}, ticks: 7, arrive: "Achilka takes you along the river to Tal Teklan."},
	"varla-gloomthorn":           {to: game.Location{X: 1400, Y: 3246, Z: 0}, ticks: 7, arrive: "Achilka takes you along the river to the Gloomthorn Trail."},
	"slepe":                      {to: game.Location{X: 3661, Y: 3277, Z: 0}, ticks: 6, arrive: ""},
	"slepe-back":                 {to: game.Location{X: 3671, Y: 3542, Z: 0}, ticks: 6, arrive: ""},
	"lithkren":                   {to: game.Location{X: 3583, Y: 3973, Z: 0}, ticks: 7, arrive: "You board the boat and travel to Lithkren."},
	"lithkren-back":              {to: game.Location{X: 3660, Y: 3849, Z: 0}, ticks: 7, arrive: "You board the boat and travel to Fossil Island."},
	"fossil-island":              {to: game.Location{X: 3724, Y: 3808, Z: 0}, ticks: 5, arrive: "You row to the expedition camp..."},
	"fossil-barge-board":         {to: game.Location{X: 3362, Y: 3452, Z: 1}, ticks: 5, arrive: "The barge guard helps you board the ship."},
	"fossil-barge-disembark":     {to: game.Location{X: 3362, Y: 3445, Z: 0}, ticks: 5, arrive: "The barge guard helps you off the ship."},
	"fossil-barge-island":        {to: game.Location{X: 3723, Y: 3784, Z: 1}, ticks: 10, arrive: ""},
	"fossil-barge-digsite":       {to: game.Location{X: 3360, Y: 3453, Z: 1}, ticks: 10, arrive: ""},
	"fishing-platform":           {to: game.Location{X: 2782, Y: 3273, Z: 0}, ticks: 7, arrive: "You arrive at the fishing platform."},
	"witchaven":                  {to: game.Location{X: 2719, Y: 3303, Z: 0}, ticks: 7, arrive: "The boat arrives at Witchaven."},
	"sea-slug-platform":          {to: game.Location{X: 2782, Y: 3273, Z: 0}, ticks: 7, arrive: "You arrive at the fishing platform."},
	"sea-slug-island":            {to: game.Location{X: 2800, Y: 3320, Z: 0}, ticks: 7, arrive: "You arrive on a small island."},
	"sea-slug-island-return":     {to: game.Location{X: 2782, Y: 3273, Z: 0}, ticks: 7, arrive: "You arrive at the fishing platform."},
	"sea-slug-witchaven":         {to: game.Location{X: 2722, Y: 3305, Z: 0}, ticks: 7, arrive: "The boat arrives at Witchaven."},
	"piscatoris":                 {to: game.Location{X: 2357, Y: 3641, Z: 0}, ticks: 7, arrive: ""},
	"piscatoris-back":            {to: game.Location{X: 2368, Y: 3486, Z: 0}, ticks: 7, arrive: ""},
	"morytania-burgh":            {to: game.Location{X: 3525, Y: 3170, Z: 0}, ticks: 14, arrive: "You board the boat and sail to Burgh de Rott."},
	"morytania-meiyerditch":      {to: game.Location{X: 3605, Y: 3161, Z: 1}, ticks: 14, arrive: "You board the boat and sail to Meiyerditch."},
	"morytania-icyene":           {to: game.Location{X: 3684, Y: 3176, Z: 0}, ticks: 14, arrive: "You board the boat and sail to the Icyene Graveyard."},
	"morytania-slepe":            {to: game.Location{X: 3663, Y: 3277, Z: 0}, ticks: 14, arrive: "You board the boat and sail to Slepe."},
}

var ferryTravelling194 = struct {
	sync.Mutex
	byPlayer map[*game.Player]string
}{byPlayer: map[*game.Player]string{}}

func ferryTravel194(p *game.Player, route string) bool {
	entry, ok := ferryRoutes194[route]
	if !ok || p == nil {
		return false
	}
	ferryTravelling194.Lock()
	if ferryTravelling194.byPlayer[p] != "" {
		ferryTravelling194.Unlock()
		return false
	}
	ferryTravelling194.byPlayer[p] = route
	ferryTravelling194.Unlock()
	// Gap fix (Phase 209): Karamja diary listens for the
	// departure; only arrival was emitted.
	instance.emit("Ferries", "ferries:departed", map[string]any{
		"player": p, "route": route, "from": p.Location(),
	})
	land := func() {
		ferryTravelling194.Lock()
		delete(ferryTravelling194.byPlayer, p)
		ferryTravelling194.Unlock()
		p.SetLocation(entry.to)
		if entry.arrive != "" {
			p.SendMessage(entry.arrive)
		}
		instance.emit("Ferries", "ferries:arrived", map[string]any{
			"player": p, "route": route,
		})
		if route == "entrana" {
			instance.emit("Ferries", "entrana:boarded", map[string]any{
				"player": p, "route": route,
			})
		}
	}
	if !schedule193("Ferries", entry.ticks, land) {
		land()
	}
	return true
}

// ferryTyped194 claims typed ferries:travel payloads
// (quests.FerriesTravelEvent) without importing quests
// (which would reorder plugin registration).
func ferryTyped194(payload any) {
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return
	}
	elem := value.Elem()
	if elem.Kind() != reflect.Struct {
		return
	}
	playerField := elem.FieldByName("Player")
	routeField := elem.FieldByName("Route")
	handledField := elem.FieldByName("Handled")
	if !playerField.IsValid() || !routeField.IsValid() || !handledField.IsValid() || !handledField.CanSet() {
		return
	}
	p, _ := playerField.Interface().(*game.Player)
	route, _ := routeField.Interface().(string)
	if ferryTravel194(p, route) {
		handledField.SetBool(true)
	}
}

var FerriesPlugin = plugins.Plugin{
	Name:        "Ferries",
	Description: "NPC ferries without another home: Entrana monks, Void Knight squires, Veos, Rellekka boats, Captain Bentley, Jeb, Achilka's riverboat, Andras's Slepe boat, Kathy Corkat's Piscatoris boat, the Morytania boats after Sins of the Father and others.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Ferries", api)
		// Gap fix: ferries:travel askers (quest crossings)
		// now get the transcribed route claimed and sailed.
		api.OnCustomEvent("ferries:travel", func(payload any) {
			switch request := payload.(type) {
			case map[string]any:
				p, _ := request["player"].(*game.Player)
				route, _ := request["route"].(string)
				if ferryTravel194(p, route) {
					request["handled"] = true
				}
			default:
				// Typed payloads (quests.FerriesTravelEvent)
				// arrive through reflection-free field access
				// in the quests package; smallbatch cannot
				// import it, so typed claims are handled by
				// the map path and the Barnaby route below.
				ferryTyped194(payload)
			}
		})
		// Barnaby's ports now sail through Ferries too.
		api.OnCustomEvent("ferries:barnaby", func(payload any) {
			req, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := req["player"].(*game.Player)
			route, _ := req["route"].(string)
			if ferryTravel194(p, route) {
				req["handled"] = true
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				ferryTravelling194.Lock()
				delete(ferryTravelling194.byPlayer, event.Player)
				ferryTravelling194.Unlock()
			}
		})
	},
}
