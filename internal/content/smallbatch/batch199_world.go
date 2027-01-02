package smallbatch

// Phase 199 minigames/modes: LastManStanding, LeagueMode,
// SoulWars, FreeToPlay, Characters, CrossFloor, VoiceChat,
// FreeMovement. Playable cores; private instances, HUDs,
// bots and the client seams CrossFloor/VoiceChat/
// FreeMovement need are named gaps. CrossFloor and
// VoiceChat are disabled by default upstream and stay so.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func disabled199() *bool { off := false; return &off }

// --- LastManStanding ----------------------------------------------------

var lmsModes199 = []struct {
	key   string
	label string
	fee   int
}{
	{"casual", "Casual", 0},
	{"competitive", "Competitive", 0},
	{"high-stakes", "High Stakes", 1000000},
}

// lmsRank199 is the points-to-rank core table.
func lmsRank199(points int) string {
	switch {
	case points >= 5000:
		return "Grandmaster"
	case points >= 2500:
		return "Master"
	case points >= 1000:
		return "Diamond"
	case points >= 500:
		return "Platinum"
	case points >= 200:
		return "Gold"
	case points >= 50:
		return "Silver"
	default:
		return "Bronze"
	}
}

var LastManStandingPlugin = plugins.Plugin{
	Name:        "LastManStanding",
	Description: "Adds Last Man Standing in Casual, Competitive and High Stakes modes, with ranks, load-outs, stashed belongings and rewards.",
	Register: func(api *plugins.Api) {
		instance.remember("LastManStanding", api)
		registerLMS227(api)
		api.PersistAttribute("last-man-standing:points", 0)
		api.PersistAttribute("last-man-standing:wins", 0)
		api.OnObjectInteractionNamed("Last Man Standing lobby",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("last-man-standing:inside", true)
					alive := lmsJoin227(p)
					p.SendMessage(fmt.Sprintf("You join the Last Man Standing lobby (%d alive). The fog will close in.", alive))
					api.EmitCustomEvent("last-man-standing:joined",
						map[string]any{"player": p})
					return true
				},
			})
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event == nil || event.Victim == nil {
				return
			}
			victim := event.Victim
			if !attrBool194(victim, "last-man-standing:inside") {
				return
			}
			victim.SetAttribute("last-man-standing:inside", false)
			victim.SendMessage("You are out of Last Man Standing.")
			// Phase 227: leaving the registry can
			// leave a lone survivor, who wins (after
			// the killer's points below).
			defer lmsDefeated227(api, victim)
			if event.Killer != nil && attrBool194(event.Killer, "last-man-standing:inside") {
				points := attrInt194(event.Killer, "last-man-standing:points") + 10
				event.Killer.SetAttribute("last-man-standing:points", points)
			}
		})
		api.RegisterCommand("lms", func(event *game.CommandEvent) bool {
			p := event.Player
			// Phase 227: ::lms score reports the alive
			// scoreboard (batch227.go).
			if lmsCommand227(p, commandTail194(event)) {
				return true
			}
			points := attrInt194(p, "last-man-standing:points")
			p.SendMessage(fmt.Sprintf("Last Man Standing: %d points (%s), %d wins.",
				points, lmsRank199(points), attrInt194(p, "last-man-standing:wins")))
			return true
		}, game.RightsNone, "Last Man Standing rank")
	},
}

// --- LeagueMode ---------------------------------------------------------

var leagueRegions199 = []string{
	"Misthalin", "Karamja", "Asgarnia", "Kandarin", "Kharidian Desert",
	"Morytania", "Tirannwn", "Fremennik", "Wilderness", "Kourend",
	"Varlamore",
}

var leagueRelics199 = []string{
	"Endless Harvest", "Production Master", "Skilling Prodigy",
	"Fairy's Flight", "Banker's Note", "Golden God",
}

// leaguePoints199 is the task-points core: tiers of tasks
// pay 10/40/80/200/400.
func leaguePoints199(tier int) int {
	points := []int{0, 10, 40, 80, 200, 400}
	if tier < 0 {
		return 0
	}
	if tier >= len(points) {
		return points[len(points)-1]
	}
	return points[tier]
}

func leagueUnlocked199(p *game.Player) []string {
	raw, _ := p.GetAttribute("league:regions").(string)
	if raw == "" {
		return []string{"Misthalin", "Karamja"}
	}
	return strings.Split(raw, ",")
}

var LeagueModePlugin = plugins.Plugin{
	Name:        "LeagueMode",
	Description: "Leagues characters, progression, tasks, relics, region unlocks, combat masteries, Demonic Pacts and rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LeagueMode", api)
		registerLeagueTasks202(api)
		registerLeagueRegion222(api)
		registerLeaguePact223(api)
		registerLeaguePacts224(api)
		registerLeaguePacts225(api)
		registerLeague226(api)
		registerLeaguePacts227(api)
		registerLeaguePacts228(api)
		registerLeaguePacts229(api)
		registerLeaguePacts230(api)
		registerLeaguePacts231(api)
		registerLeaguePacts232(api)
		registerLeaguePacts233(api)
		registerLeaguePacts234(api)
		registerLeaguePacts235(api)
		registerLeaguePacts236(api)
		registerLeaguePacts237(api)
		registerLeaguePacts238(api)
		api.PersistAttribute(leagueTypeAttr201, 0)
		api.PersistAttribute("league:points", 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if p.Profile == leagueProfileName201 &&
				attrInt194(p, leagueTypeAttr201) == 0 {
				p.SetAttribute(leagueTypeAttr201, leagueDefault201)
			}
		})
		// Gap fix (Phase 201): the Wilderness map-flags
		// varp asks world:map-flags; a league character
		// adds the league-world bit.
		api.OnCustomEvent("world:map-flags", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); leagueOf201(p) != 0 {
				req["flags"] = attrNumber(req["flags"]) | leagueMapFlag201
			}
		})
		api.PersistAttribute("league:regions", "")
		api.PersistAttribute("league:relics", "")
		// Inert off the league profile, as upstream: the
		// commands report and refuse.
		api.RegisterCommand("league", func(event *game.CommandEvent) bool {
			p := event.Player
			tail := commandTail194(event)
			verb, rest, _ := strings.Cut(tail, " ")
			rest = strings.TrimSpace(rest)
			if p.Profile != "league" && verb != "" && verb != "status" {
				p.SendMessage("League progression only applies to league characters.")
				return true
			}
			switch strings.ToLower(verb) {
			case "unlock":
				// Gap fix (Phase 222): unlocks are gated
				// on league points by unlock order
				// (batch222.go), not free.
				if refusal := leagueUnlockRegion222(p, rest); refusal != "" {
					p.SendMessage(refusal)
					return true
				}
				region := rest
				for _, name := range leagueRegions199 {
					if strings.EqualFold(name, rest) {
						region = name
					}
				}
				p.SendMessage("You unlock " + region + ".")
				api.EmitCustomEvent("league:region-unlocked",
					map[string]any{"player": p, "region": region})
				return true
			case "pact":
				// Gap fix (Phase 223): Demonic Pact
				// choice; the echo pact produces
				// league:pact-echo-hit hits.
				if refusal := leagueSetPact223(p, rest); refusal != "" {
					p.SendMessage(refusal)
					return true
				}
				if pact := leaguePact223(p); pact != "" {
					p.SendMessage("Your pact: " + pact + ".")
				} else {
					p.SendMessage("You hold no pact.")
				}
				return true
			case "travel":
				// Gap fix (Phase 224): region unlocks
				// gain a consumer; travel to a locked
				// region refuses (batch224.go).
				if refusal := leagueTravel224(api, p, rest); refusal != "" {
					p.SendMessage(refusal)
				}
				return true
			case "task":
				tier, err := strconv.Atoi(rest)
				if err != nil || tier < 1 || tier > 5 {
					p.SendMessage("Usage: ::league task <tier 1-5>")
					return true
				}
				points := attrInt194(p, "league:points") + leaguePoints199(tier)
				p.SetAttribute("league:points", points)
				p.SendMessage(fmt.Sprintf("League points: %d.", points))
				api.EmitCustomEvent("league:task-complete",
					map[string]any{"player": p, "tier": tier, "points": points})
			default:
				p.SendMessage(fmt.Sprintf("League points: %d. Regions: %s. Relics: %s.",
					attrInt194(p, "league:points"),
					strings.Join(leagueUnlocked199(p), ", "),
					strings.Join(leagueRelics199, ", ")))
			}
			return true
		}, game.RightsNone, "League status/unlock/task")
		// Gap fix (Phase 201): league:profile askers
		// (DevilsElement, the Leagues VI weapons,
		// FangOfTheHound) read the league number; unanswered
		// they stayed inert on league characters.
		api.OnCustomEvent("league:profile", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				answerLeagueProfile201(req, p)
			}
		})
		api.OnCustomEvent("league:points", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				req["points"] = attrInt194(p, "league:points")
				req["league"] = p.Profile == "league"
			}
		})
	},
}

// --- SoulWars -----------------------------------------------------------

const soulWarsZealAttr199 = "soul-wars:zeal"

// soulWarsZeal199: win 3, draw 2, loss 1 (core table).
func soulWarsZeal199(result string) int {
	switch result {
	case "win":
		return 3
	case "draw":
		return 2
	case "loss":
		return 1
	}
	return 0
}

var SoulWarsPlugin = plugins.Plugin{
	Name:        "SoulWars",
	Description: "Adds Soul Wars: the lobby and queue, the instanced arena, team avatars, graveyards, souls and fragments, and the zeal rewards.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SoulWars", api)
		registerSoulWars226(api)
		api.PersistAttribute(soulWarsZealAttr199, 0)
		api.PersistAttribute("soul-wars:wins", 0)
		for _, team := range []string{"red", "blue"} {
			team := team
			api.OnObjectInteractionNamed("Soul Wars "+team+" portal",
				map[string]plugins.ObjectInteractionHandler{
					"Enter": func(event *plugins.ObjectInteractionEvent) bool {
						p := event.Player
						p.SetAttribute("soul-wars:team", team)
						p.SetAttribute("soul-wars:inside", true)
						soulWarsJoin226(p, team)
						p.SendMessage("You join the " + team + " team. Offer souls to weaken their avatar.")
						api.EmitCustomEvent("soul-wars:joined",
							map[string]any{"player": p, "team": team})
						return true
					},
				})
		}
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil {
				return
			}
			name := strings.ToLower(npcName194(event.NPC))
			if !strings.Contains(name, "avatar") {
				return
			}
			p := event.Killer
			zeal := attrInt194(p, soulWarsZealAttr199) + soulWarsZeal199("win")
			p.SetAttribute(soulWarsZealAttr199, zeal)
			killCount195(p, "soul-wars:wins", "Soul Wars")
			p.SendMessage(fmt.Sprintf("The avatar falls. Zeal: %d.", zeal))
			api.EmitCustomEvent("soul-wars:won", map[string]any{"player": p})
		})
		api.RegisterCommand("soulwars", func(event *game.CommandEvent) bool {
			p := event.Player
			// Phase 226: ::soulwars score reports the
			// souls scoreboard (batch226.go).
			if soulWarsCommand226(p, commandTail194(event)) {
				return true
			}
			p.SendMessage(fmt.Sprintf("Soul Wars zeal: %d, wins: %d.",
				attrInt194(p, soulWarsZealAttr199), attrInt194(p, "soul-wars:wins")))
			return true
		}, game.RightsNone, "Soul Wars zeal")
	},
}

// --- FreeToPlay ---------------------------------------------------------

var FreeToPlayPlugin = plugins.Plugin{
	Name:        "FreeToPlay",
	Description: "Switches this world to free-to-play. The spawn must be inside a free-to-play area.",
	Register: func(api *plugins.Api) {
		instance.remember("FreeToPlay", api)
		// The members gate itself is engine-live (members
		// plugins/items drop on a free world); this entry
		// answers the world-type query and reports it.
		api.OnCustomEvent("free-to-play:world", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				req["freeToPlay"] = !api.MembersWorld()
			}
		})
		api.RegisterCommand("f2p", func(event *game.CommandEvent) bool {
			if api.MembersWorld() {
				event.Player.SendMessage("This is a members world.")
			} else {
				event.Player.SendMessage("This is a free-to-play world.")
			}
			return true
		}, game.RightsNone, "World type")
	},
}

// --- Characters ---------------------------------------------------------

type charactersState199 struct {
	mu    sync.Mutex
	byAcc map[string][]string
}

var characters199 = &charactersState199{byAcc: map[string][]string{}}

func (s *charactersState199) list(account string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string{}, s.byAcc[account]...)
	sort.Strings(out)
	return out
}

func (s *charactersState199) add(account, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, have := range s.byAcc[account] {
		if strings.EqualFold(have, name) {
			return false
		}
	}
	if len(s.byAcc[account]) >= 3 {
		return false
	}
	s.byAcc[account] = append(s.byAcc[account], name)
	return true
}

var CharactersPlugin = plugins.Plugin{
	Name:        "Characters",
	Description: "Lets one account hold several characters and choose between them at login. Off unless the world turns it on.",
	Register: func(api *plugins.Api) {
		instance.remember("Characters", api)
		api.PersistAttribute("characters:current", "")
		api.RegisterCommand("characters", func(event *game.CommandEvent) bool {
			p := event.Player
			tail := commandTail194(event)
			verb, rest, _ := strings.Cut(tail, " ")
			rest = strings.TrimSpace(rest)
			switch strings.ToLower(verb) {
			case "create":
				if rest == "" {
					p.SendMessage("Usage: ::characters create <name>")
					return true
				}
				if !characters199.add(p.Username, rest) {
					p.SendMessage("That character exists, or you already have three.")
					return true
				}
				p.SendMessage("Character created: " + rest + " (chosen at login).")
			default:
				names := characters199.list(p.Username)
				if len(names) == 0 {
					names = []string{p.Username}
				}
				p.SendMessage("Your characters: " + strings.Join(names, ", "))
			}
			return true
		}, game.RightsNone, "List/create characters")
	},
}

// --- CrossFloor ---------------------------------------------------------

// crossFloorCanSee199 is the upstream policy core: lower
// floors are visible from above, planes 0..3.
func crossFloorCanSee199(viewer, target int) bool {
	return viewer >= 0 && viewer < 4 && target >= 0 && target < 4 &&
		target < viewer
}

var CrossFloorPlugin = plugins.Plugin{
	Name:        "CrossFloor",
	Description: "See nearby players, NPCs, ground items and temporary objects on lower floors.",
	Enabled:     disabled199(),
	Register: func(api *plugins.Api) {
		instance.remember("CrossFloor", api)
		// No Go visibility-policy seam exists yet; the
		// policy core answers queries and names the gap.
		api.OnCustomEvent("cross-floor:can-see", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			req["visible"] = crossFloorCanSee199(
				attrNumber(req["viewerPlane"]), attrNumber(req["targetPlane"]))
		})
	},
}

// --- VoiceChat ----------------------------------------------------------

const voiceRange199 = 15

// voiceAudible199: same plane, within range (the
// signalling core; audio needs client support).
func voiceAudible199(a, b game.Location) bool {
	if a.Z != b.Z {
		return false
	}
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx <= voiceRange199 && dy <= voiceRange199
}

var VoiceChatPlugin = plugins.Plugin{
	Name:        "VoiceChat",
	Description: "Proximity voice chat: signalling between nearby players on the same plane and private area. Voice also needs client support and browser microphone permission.",
	Enabled:     disabled199(),
	Register: func(api *plugins.Api) {
		instance.remember("VoiceChat", api)
		api.PersistAttribute("voice-chat:muted", false)
		api.OnCustomEvent("voice-chat:signal", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			from, _ := req["from"].(*game.Player)
			to, _ := req["to"].(*game.Player)
			if from == nil || to == nil {
				req["delivered"] = false
				return
			}
			req["delivered"] = voiceAudible199(from.Location(), to.Location()) &&
				!attrBool194(to, "voice-chat:muted")
		})
		api.RegisterCommand("voicechat", func(event *game.CommandEvent) bool {
			p := event.Player
			muted := !attrBool194(p, "voice-chat:muted")
			p.SetAttribute("voice-chat:muted", muted)
			if muted {
				p.SendMessage("Voice chat muted.")
			} else {
				p.SendMessage("Voice chat unmuted.")
			}
			return true
		}, game.RightsNone, "Mute/unmute voice chat")
	},
}

// --- FreeMovement -------------------------------------------------------

// freeMoveSpeed199: tiles per second, walk/run core.
func freeMoveSpeed199(running bool) float64 {
	if running {
		return 3.0
	}
	return 1.5
}

// freeMoveOK199 validates a client-input step against the
// speed cap for the elapsed time.
func freeMoveOK199(dx, dy float64, seconds float64, running bool) bool {
	if seconds <= 0 {
		return false
	}
	dist := dx*dx + dy*dy
	max := freeMoveSpeed199(running) * seconds
	return dist <= max*max+0.01
}

var FreeMovementPlugin = plugins.Plugin{
	Name:        "FreeMovement",
	Description: "Continuous free movement: moves players by client input at walk and run speed with server-checked timing.",
	Register: func(api *plugins.Api) {
		instance.remember("FreeMovement", api)
		api.PersistAttribute("free-movement:enabled", false)
		api.OnCustomEvent("free-movement:step", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			if p == nil || !attrBool194(p, "free-movement:enabled") {
				req["accepted"] = false
				return
			}
			dx, _ := req["dx"].(float64)
			dy, _ := req["dy"].(float64)
			seconds, _ := req["seconds"].(float64)
			running, _ := req["running"].(bool)
			req["accepted"] = freeMoveOK199(dx, dy, seconds, running)
		})
		api.RegisterCommand("freemovement", func(event *game.CommandEvent) bool {
			p := event.Player
			on := !attrBool194(p, "free-movement:enabled")
			p.SetAttribute("free-movement:enabled", on)
			if on {
				p.SendMessage("Free movement enabled.")
			} else {
				p.SendMessage("Free movement disabled.")
			}
			return true
		}, game.RightsNone, "Toggle free movement")
	},
}
