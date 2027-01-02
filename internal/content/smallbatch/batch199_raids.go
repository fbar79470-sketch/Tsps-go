package smallbatch

// Phase 199 raids/bosses: ChambersOfXeric,
// FracturedArchive, GuardiansOfTheRift, TheatreOfBlood,
// TombsOfAmascut, MaggotKing, MoonsOfPeril, Wintertodt.
// Playable cores (entry, room progression, completions,
// rewards); private instances, HUDs and exact boss scripts
// are named gaps. Gap fixes: TheatreOfBlood answers
// tob:has-completion, listens tob:bmr-start, emits
// tob:completed; GuardiansOfTheRift answers
// lumbridge-guide:amulet-status.

import (
	"fmt"
	"reflect"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- ChambersOfXeric --------------------------------------------------

var cox199 = encounter199{
	plugin: "ChambersOfXeric", label: "Chambers of Xeric",
	attr: "chambers-of-xeric:completions",
	rooms: []string{"Tekton", "Ice demon", "Lizardman shamans",
		"Vespula", "Vasa Nistirio", "Skeletal mystics",
		"Muttadiles", "Vanguards", "Great Olm"},
	uniqueID: 21015, // Dinh's bulwark core unique
	uniqueAt: 1.0 / 34, coins: 50000,
	emitDone: "chambers-of-xeric:completed",
}

var ChambersOfXericPlugin = plugins.Plugin{
	Name:        "ChambersOfXeric",
	Description: "Adds the Chambers of Xeric raid: the Mount Quidamortem party board, random or Challenge Mode chamber layouts and the rooms.",
	Members:     true,
	Register: func(api *plugins.Api) {
		cox199.register(api, "Recruiting board", "Read")
		cox199.command(api, "cox")
		cox199.npcDeath(api, "great olm")
		api.OnCustomEvent("bestiary:encounters", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if ids, _ := req["npcIds"].(map[int]bool); ids != nil {
				if id := npcID195("great_olm"); id != 0 {
					ids[id] = true
				}
			}
		})
	},
}

// --- FracturedArchive ---------------------------------------------------

var fractured199 = encounter199{
	plugin: "FracturedArchive", label: "Fractured Archive",
	attr: "fractured-archive:completions",
	rooms: []string{"Archive Guardian", "Ascension rocks",
		"Sealed stacks", "The Archivist"},
	coins: 40000, emitDone: "fractured-archive:completed",
}

var FracturedArchivePlugin = plugins.Plugin{
	Name:        "FracturedArchive",
	Description: "Adds the Fractured Archive raid: the lobby, parties and Ascension rocks, then its rooms from the Archive Guardian on.",
	Members:     true,
	Register: func(api *plugins.Api) {
		fractured199.register(api, "Archive entrance", "Enter")
		fractured199.command(api, "fracturedarchive")
		fractured199.npcDeath(api, "archivist")
	},
}

// --- GuardiansOfTheRift -------------------------------------------------

const (
	gotrPointsAttr199   = "guardians-of-the-rift:points"
	gotrSettingsAttr199 = "guardians-of-the-rift:settings"
	gotrColourAttr199   = "guardians-of-the-rift:amulet-colour"
)

// Amulet of the Eye variants (transcribed ids).
var gotrAmulets199 = []int{26878, 26880, 26882, 26884}

func gotrOwnsAmulet199(p *game.Player) bool {
	for _, id := range gotrAmulets199 {
		if owns198(p, id) {
			return true
		}
	}
	return false
}

// gotrCanReclaim199 is the Lumbridge Guide gap fix:
// obtained setting + Temple of the Eye complete + owns no
// amulet variant.
func gotrCanReclaim199(api *plugins.Api, p *game.Player) bool {
	if p == nil {
		return false
	}
	settings, _ := p.GetAttribute(gotrSettingsAttr199).(map[string]any)
	obtained := false
	if settings != nil {
		obtained = attrNumber(settings["gotr_amulet_of_the_eye_obtained"]) == 1
	}
	if !obtained {
		obtained = attrBool194(p, "guardians-of-the-rift:amulet-obtained")
	}
	if !obtained || gotrOwnsAmulet199(p) {
		return false
	}
	if api == nil {
		return false
	}
	request := &game.QuestStateRequest{Player: p, Key: "temple_of_the_eye"}
	api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

// gotrReward199 spends points on the reward core: 100
// points a search, amulet at 350 total earned.
func gotrSearch199(api *plugins.Api, p *game.Player) bool {
	if p == nil || attrInt194(p, gotrPointsAttr199) < 100 {
		if p != nil {
			p.SendMessage("Searching the rift rewards costs 100 points.")
		}
		return false
	}
	p.SetAttribute(gotrPointsAttr199, attrInt194(p, gotrPointsAttr199)-100)
	if randFloat199() < 1.0/40 {
		give194(p, objID198("abyssal_pearls", 26904), 1)
		p.SendMessage("You find abyssal pearls in the rift.")
	} else {
		give194(p, 995, 10000)
	}
	if api != nil {
		api.EmitCustomEvent("guardians-of-the-rift:searched",
			map[string]any{"player": p})
	}
	return true
}

var GuardiansOfTheRiftPlugin = plugins.Plugin{
	Name:        "GuardiansOfTheRift",
	Description: "Adds Guardians of the Rift, the Runecraft minigame in the Temple of the Eye, with one world-wide game at a time.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GuardiansOfTheRift", api)
		api.PersistAttribute(gotrPointsAttr199, 0)
		api.PersistAttribute("guardians-of-the-rift:games", 0)
		// Gap fix: typed request from the Lumbridge Guide.
		api.OnCustomEvent(game.LumbridgeGuideAmuletStatusEventName, func(payload any) {
			if request, ok := payload.(*game.LumbridgeGuideAmuletStatusRequest); ok && request != nil {
				request.Reclaim = gotrCanReclaim199(api, request.Player)
				return
			}
			if req, _ := payload.(map[string]any); req != nil {
				p, _ := req["player"].(*game.Player)
				req["reclaim"] = gotrCanReclaim199(api, p)
			}
		})
		api.OnObjectInteractionNamed("Portal",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("guardians-of-the-rift:inside", true)
					p.SendMessage("You enter the Temple of the Eye. The Great Guardian stirs.")
					api.EmitCustomEvent("guardians-of-the-rift:entered",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			if !strings.Contains(name, "abyssal") {
				return
			}
			p := event.Killer
			if !attrBool194(p, "guardians-of-the-rift:inside") {
				return
			}
			points := attrInt194(p, gotrPointsAttr199) + 10
			p.SetAttribute(gotrPointsAttr199, points)
			p.SendMessage(fmt.Sprintf("Guardians of the Rift points: %d.", points))
		})
		api.RegisterCommand("gotr", func(event *game.CommandEvent) bool {
			p := event.Player
			if strings.EqualFold(commandTail194(event), "search") {
				gotrSearch199(api, p)
				return true
			}
			p.SendMessage(fmt.Sprintf("Guardians of the Rift points: %d. ::gotr search spends 100.",
				attrInt194(p, gotrPointsAttr199)))
			return true
		}, game.RightsNone, "Guardians of the Rift points/search")
	},
}

// --- TheatreOfBlood -----------------------------------------------------

var tob199 = encounter199{
	plugin: "TheatreOfBlood", label: "Theatre of Blood",
	attr: "theatre-of-blood:completions",
	rooms: []string{"Maiden of Sugadinti", "Pestilent Bloat",
		"Nylocas Vasilias", "Sotetseg", "Xarpus", "Verzik Vitur"},
	uniqueID: 22486, // Scythe of vitur (uncharged) core unique
	uniqueAt: 1.0 / 19, coins: 75000,
	emitDone: "tob:completed",
}

var TheatreOfBloodPlugin = plugins.Plugin{
	Name:        "TheatreOfBlood",
	Description: "Adds the Theatre of Blood raid: parties at Ver Sinhaza, the rooms in a private copy of the theatre, and the retrieval chest.",
	Members:     true,
	Register: func(api *plugins.Api) {
		tob199.register(api, "Theatre of Blood", "Enter")
		tob199.command(api, "tob")
		tob199.npcDeath(api, "verzik")
		// Gap fixes: A Night at the Theatre asks, The Blood
		// Moon Rises emits; nobody answered/listened.
		api.OnCustomEvent("tob:has-completion", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				req["complete"] = attrInt194(p, tob199.attr) > 0
			}
		})
		api.OnCustomEvent("tob:bmr-start", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				clearRunMode221(tob199, p)
				tob199.start(api, p)
			}
		})
	},
}

// --- TombsOfAmascut -----------------------------------------------------

var toa199 = encounter199{
	plugin: "TombsOfAmascut", label: "Tombs of Amascut",
	attr: "tombs-of-amascut:completions",
	rooms: []string{"Path of Het (Akkha)", "Path of Crondis (Zebak)",
		"Path of Scabaras (Kephri)", "Path of Apmeken (Ba-Ba)",
		"Wardens"},
	uniqueID: 27277, // Tumeken's shadow (uncharged) core unique
	uniqueAt: 1.0 / 24, coins: 60000,
	emitDone: "tombs-of-amascut:completed",
}

// toaRaidLevel199 is the invocation raid-level core: each
// invocation adds its level; loot scales with it.
func toaRaidLevel199(invocations []int) int {
	total := 0
	for _, level := range invocations {
		if level > 0 {
			total += level
		}
	}
	if total > 600 {
		return 600
	}
	return total
}

var TombsOfAmascutPlugin = plugins.Plugin{
	Name:        "TombsOfAmascut",
	Description: "Adds the Tombs of Amascut raid: the Jaltevas lobby and party board, the Nexus, four paths with their puzzles and the Wardens.",
	Members:     true,
	Register: func(api *plugins.Api) {
		toa199.register(api, "Tombs of Amascut", "Enter")
		toa199.command(api, "toa")
		toa199.npcDeath(api, "warden")
		// Gap fix (Phase 201): Keris and Tumeken's shadow
		// ask toa:in-tombs (keys "inside" / "inTombs");
		// answer from the raid core's inside flag.
		api.OnCustomEvent("toa:in-tombs", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			inside := false
			if p, _ := req["player"].(*game.Player); p != nil {
				inside = attrBool194(p, toa199.attr+":inside")
			}
			req["inside"] = inside
			req["inTombs"] = inside
		})
	},
}

// --- MaggotKing ---------------------------------------------------------

var maggot199 = encounter199{
	plugin: "MaggotKing", label: "Maggot King",
	attr:     "maggot-king:kills",
	rooms:    []string{"Maggot King"},
	coins:    25000,
	emitDone: "maggot-king:killed",
}

var MaggotKingPlugin = plugins.Plugin{
	Name:        "MaggotKing",
	Description: "The solo Maggot King lair, entered through Vampyrium's darkwood trees after The Blood Moon Rises.",
	Members:     true,
	Register: func(api *plugins.Api) {
		maggot199.register(api, "Darkwood tree", "Enter")
		maggot199.command(api, "maggotking")
		maggot199.npcDeath(api, "maggot king")
	},
}

// --- MoonsOfPeril -------------------------------------------------------

var moons199 = []string{"Blood Moon", "Blue Moon", "Eclipse Moon"}

// moonsReward199: all three moons down opens the chest.
func moonsChestReady199(p *game.Player) bool {
	for _, moon := range moons199 {
		if !attrBool194(p, "moons-of-peril:down:"+moon) {
			return false
		}
	}
	return true
}

var MoonsOfPerilPlugin = plugins.Plugin{
	Name:        "MoonsOfPeril",
	Description: "The Moons of Peril: the Blood, Blue and Eclipse Moons under Cam Torum, Neypotzli's camps and fishing, and the lunar chest.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MoonsOfPeril", api)
		api.PersistAttribute("moons-of-peril:chests", 0)
		api.PersistAttribute(moonsSuppliesAttr222, 0)
		api.OnObjectInteractionNamed("Lunar chest",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !moonsCanEnter215(api, p) {
						p.SendMessage("The moons bar your way. Finish the ritual first.")
						return true
					}
					if !moonsChestReady199(p) {
						p.SendMessage("The chest stays sealed until all three moons fall.")
						return true
					}
					for _, moon := range moons199 {
						p.SetAttribute("moons-of-peril:down:"+moon, false)
					}
					killCount195(p, "moons-of-peril:chests", "Moons of Peril chest")
					if randFloat199() < 1.0/56 {
						give194(p, objID198("dual_macuahuitl", 29877), 1)
						p.SendMessage("You receive a dual macuahuitl!")
					} else {
						give194(p, 995, 30000)
					}
					api.EmitCustomEvent("moons-of-peril:chest",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := npcName194(event.NPC)
			for _, moon := range moons199 {
				if strings.EqualFold(name, moon) {
					p := event.Killer
					if !moonsCanEnter215(api, p) {
						return
					}
					p.SetAttribute("moons-of-peril:down:"+moon, true)
					p.SendMessage("The " + moon + " falls.")
					api.EmitCustomEvent("moons-of-peril:killed",
						moonsKilled215(p, moon))
					if moonsChestReady199(p) {
						p.SendMessage("All three moons are down: the lunar chest can be opened.")
					}
					return
				}
			}
		})
		api.RegisterCommand("moons", func(event *game.CommandEvent) bool {
			p := event.Player
			// Phase 220: ::moons camp rests at an open
			// Neypotzli camp (camps-open ask, batch220.go).
			if strings.EqualFold(commandTail194(event), "camp") {
				if !inNeypotzli220(p) {
					p.SendMessage("You need to be in Neypotzli to use its camps.")
					return true
				}
				moonsCamp220(api, p)
				return true
			}
			// Phase 222: ::moons supplies takes the camp
			// supplies (batch222.go).
			if strings.EqualFold(commandTail194(event), "supplies") {
				if !inNeypotzli220(p) {
					p.SendMessage("You need to be in Neypotzli to use its camps.")
					return true
				}
				moonsSupplies222(api, p)
				return true
			}
			down := []string{}
			for _, moon := range moons199 {
				if attrBool194(p, "moons-of-peril:down:"+moon) {
					down = append(down, moon)
				}
			}
			p.SendMessage(fmt.Sprintf("Moons down: %s. Chests opened: %d.",
				strings.Join(down, ", "), attrInt194(p, "moons-of-peril:chests")))
			return true
		}, game.RightsNone, "Moons of Peril status")
	},
}

// --- Wintertodt ---------------------------------------------------------

const wintertodtPointsAttr199 = "wintertodt:points"

// wintertodtReward199: 500 points earns a supply crate;
// crates scale with points past that.
func wintertodtCrates199(points int) int {
	if points < 500 {
		return 0
	}
	return 1 + (points-500)/500
}

var WintertodtPlugin = plugins.Plugin{
	Name:        "Wintertodt",
	Description: "Adds Wintertodt: the world-wide round behind the Doors of Dinh, the camp outside and its reward cart.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Wintertodt", api)
		registerWintertodt217(api)
		api.PersistAttribute(wintertodtPointsAttr199, 0)
		api.PersistAttribute("wintertodt:kills", 0)
		api.OnObjectInteractionNamed("Doors of Dinh",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillFiremaking) < 50 {
						p.SendMessage("You need 50 Firemaking to face the Wintertodt.")
						return true
					}
					p.SetAttribute("wintertodt:inside", true)
					p.SetAttribute(wintertodtWarmthAttr217,
						wintertodtMaxWarmth217)
					p.SetAttribute(wintertodtTicksAttr217, 0)
					p.SendMessage("The cold bites. Feed the braziers to subdue the Wintertodt.")
					api.EmitCustomEvent("wintertodt:entered", map[string]any{"player": p})
					return true
				},
			})
		api.OnObjectInteractionNamed("Brazier",
			map[string]plugins.ObjectInteractionHandler{
				"Light": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if !attrBool194(p, "wintertodt:inside") {
						return true
					}
					points := attrInt194(p, wintertodtPointsAttr199) + 25
					p.SetAttribute(wintertodtPointsAttr199, points)
					wintertodtWarm217(p, wintertodtBrazier217)
					addXP194(p, game.SkillFiremaking, 100)
					p.SendMessage(fmt.Sprintf("Wintertodt points: %d.", points))
					return true
				},
			})
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			if !strings.Contains(strings.ToLower(npcName194(event.NPC)), "wintertodt") {
				return
			}
			p := event.Killer
			killCount195(p, "wintertodt:kills", "Wintertodt")
			crates := wintertodtCrates199(attrInt194(p, wintertodtPointsAttr199))
			if crates > 0 {
				give194(p, objID198("supply_crate", 20703), crates)
				p.SendMessage(fmt.Sprintf("You receive %d supply crate(s).", crates))
			}
			p.SetAttribute(wintertodtPointsAttr199, 0)
			p.SetAttribute("wintertodt:inside", false)
			api.EmitCustomEvent("wintertodt:subdued", map[string]any{"player": p})
		})
		api.RegisterCommand("wintertodt", func(event *game.CommandEvent) bool {
			p := event.Player
			p.SendMessage(fmt.Sprintf("Wintertodt points: %d, kills: %d.",
				attrInt194(p, wintertodtPointsAttr199), attrInt194(p, "wintertodt:kills")))
			return true
		}, game.RightsNone, "Wintertodt status")
	},
}

// --- random-events typed payload helpers --------------------------------

// appendRandomList199 fills a typed list request (Events
// slice of {Index, Name} structs) by reflection.
func appendRandomList199(payload any, definitions []randomEvent199) bool {
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return false
	}
	field := v.Elem().FieldByName("Events")
	if !field.IsValid() || field.Kind() != reflect.Slice || !field.CanSet() {
		return false
	}
	elem := field.Type().Elem()
	out := reflect.MakeSlice(field.Type(), 0, len(definitions))
	for i, definition := range definitions {
		row := reflect.New(elem).Elem()
		if f := row.FieldByName("Index"); f.IsValid() && f.CanSet() {
			f.SetInt(int64(i))
		}
		if f := row.FieldByName("Name"); f.IsValid() && f.CanSet() {
			f.SetString(definition.name)
		}
		out = reflect.Append(out, row)
	}
	field.Set(out)
	return true
}

func randomStartFields199(payload any) (*game.Player, int, bool) {
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return nil, 0, false
	}
	playerField := v.Elem().FieldByName("Player")
	indexField := v.Elem().FieldByName("Index")
	if !playerField.IsValid() || !indexField.IsValid() {
		return nil, 0, false
	}
	p, _ := playerField.Interface().(*game.Player)
	return p, int(indexField.Int()), true
}

func setRandomResult199(payload any, result string) {
	v := reflect.ValueOf(payload)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return
	}
	if f := v.Elem().FieldByName("Result"); f.IsValid() && f.CanSet() {
		f.SetString(result)
	}
}
