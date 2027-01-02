package smallbatch

// Phase 199: small playable batch 15 (24 entries,
// 646 -> 670/685) + gap fixes. This file:
// BarbarianTraining, BountyHunter, ClanWars, Clans,
// ForestryMembers, OfflineQuestHelper, RandomEvents,
// SpecialAttacks. Raids/bosses in batch199_raids.go;
// minigames/modes in batch199_world.go. Behaviour
// reimplemented from upstream; ids, prices and table data
// transcribed, nothing copied verbatim.
//
// Gap fixes in this file: RandomEvents answers
// random-events:list/-start (the rotten-potato chooser
// asked, nobody answered) and collects the
// random-events:definitions StrangePlant/DrJekyll offer;
// BarbarianTraining sets the unlock attributes smithing
// and herblore already read; ForestryMembers listens for
// forestry:event-spawned/-completed. Other gap fixes are
// in the raids file (tob:*, lumbridge-guide:amulet-status).
//
// Named gaps: encounter/minigame cores only (private
// instances, HUDs/scoreboards, exact scripts, bots);
// clan interfaces chatbox-driven (no clan-tab packet
// seam); SpecialAttacks is the catalogue over the engine
// special-attack system, which is already live. None
// live/phone-verified.

import (
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat199 = rand.Float64

// encounter199 is the shared raid/minigame/boss core: an
// entry point, a room/boss progression list, a persisted
// completion counter and a reward roll.
type encounter199 struct {
	plugin   string
	label    string
	attr     string // completions counter attribute
	rooms    []string
	uniqueID int // rare unique, 0 = none
	uniqueAt float64
	coins    int
	emitDone string
}

func (e encounter199) start(api *plugins.Api, p *game.Player) {
	if p == nil {
		return
	}
	p.SetAttribute(e.attr+":inside", true)
	p.SetAttribute(e.attr+":room", 0)
	// Gap fix (Phase 202): a real instance + boss HUD,
	// not chat only (batch202.go).
	enterInstance202(api, p, e.attr, e.label, len(e.rooms), len(e.rooms))
	p.SendMessage(fmt.Sprintf("You enter %s. First: %s.", e.label, e.rooms[0]))
	if api != nil {
		api.EmitCustomEvent(e.attr+":started", map[string]any{"player": p})
	}
}

// advance moves the player one room on; the last room
// completes the encounter and rolls the reward.
func (e encounter199) advance(api *plugins.Api, p *game.Player) bool {
	if p == nil || !attrBool194(p, e.attr+":inside") {
		if p != nil {
			p.SendMessage("You are not inside " + e.label + ".")
		}
		return false
	}
	room := attrInt194(p, e.attr+":room") + 1
	if room < len(e.rooms) {
		p.SetAttribute(e.attr+":room", room)
		hud202(api, p, "update", len(e.rooms)-room, len(e.rooms))
		p.SendMessage(fmt.Sprintf("%s cleared. Next: %s.", e.rooms[room-1], e.rooms[room]))
		return true
	}
	p.SetAttribute(e.attr+":inside", false)
	p.SetAttribute(e.attr+":room", 0)
	exitInstance202(p, e.attr)
	done := killCount195(p, e.attr, e.label)
	// Gap fix (Phase 222): the run mode scales the reward
	// (entry half, challenge/hard 3/2, expert double);
	// read it before completion clears it.
	runMode := raidRunMode221(e, p)
	if e.uniqueID > 0 &&
		randFloat199() < raidScaledUnique222(e.uniqueAt, runMode) {
		give194(p, e.uniqueID, 1)
		p.SendMessage("You receive a rare drop from " + e.label + "!")
	} else if e.coins > 0 {
		give194(p, 995, raidScaledCoins222(e.coins, runMode))
	}
	// Gap fix (Phase 221): a mode run records its mode
	// tally + CA kill; the completed payload carries it.
	mode := raidCompleteMode221(api, e, p)
	if api != nil && e.emitDone != "" {
		num, den := raidRewardScale222(mode)
		api.EmitCustomEvent(e.emitDone, map[string]any{
			"player": p, "count": done, "mode": mode,
			"rewardScale": float64(num) / float64(den)})
	}
	return true
}

func (e encounter199) register(api *plugins.Api, entryObject, entryAction string) {
	instance.remember(e.plugin, api)
	api.PersistAttribute(e.attr, 0)
	persistRaidModes221(api, e)
	if entryObject != "" {
		api.OnObjectInteractionNamed(entryObject,
			map[string]plugins.ObjectInteractionHandler{
				entryAction: func(event *plugins.ObjectInteractionEvent) bool {
					clearRunMode221(e, event.Player)
					e.start(api, event.Player)
					return true
				},
			})
	}
}

// command199 registers a status/advance command pair core:
// "::x" reports, "::x next" advances, "::x start" enters.
func (e encounter199) command(api *plugins.Api, name string) {
	api.RegisterCommand(name, func(event *game.CommandEvent) bool {
		if event == nil || event.Player == nil {
			return false
		}
		p := event.Player
		tail := strings.ToLower(commandTail194(event))
		// Gap fix (Phase 221): a mode tail (cm/em/hm/xm
		// or the mode name) starts a run in that mode.
		if mode, ok := raidModeFor221(e, tail); ok {
			e.startMode221(api, p, mode)
			return true
		}
		switch tail {
		case "start", "enter":
			clearRunMode221(e, p)
			e.start(api, p)
		case "next", "advance":
			e.advance(api, p)
		case "leave", "exit":
			p.SetAttribute(e.attr+":room", 0)
			clearRunMode221(e, p)
			exitInstance202(p, e.attr)
			p.SendMessage("You leave " + e.label + ".")
		default:
			p.SendMessage(fmt.Sprintf("%s completions: %d. Rooms: %s.%s",
				e.label, attrInt194(p, e.attr),
				strings.Join(e.rooms, ", "),
				raidModeStatus221(e, p)))
		}
		return true
	}, game.RightsNone, e.label+" status/start/next/leave")
}

// npcDeath199 completes the encounter when its final boss
// dies (matched by name fragment).
func (e encounter199) npcDeath(api *plugins.Api, fragments ...string) {
	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		if event == nil || event.Killer == nil {
			return
		}
		name := strings.ToLower(npcName194(event.NPC))
		for _, fragment := range fragments {
			if strings.Contains(name, fragment) {
				p := event.Killer
				if !attrBool194(p, e.attr+":inside") {
					p.SetAttribute(e.attr+":inside", true)
					p.SetAttribute(e.attr+":room", len(e.rooms)-1)
				}
				e.advance(api, p)
				return
			}
		}
	})
}

// --- BarbarianTraining --------------------------------------------

type barbLesson199 struct {
	key   string
	label string
	attr  string
	skill int
	level int
	xp    int
}

var barbLessons199 = []barbLesson199{
	{"fishing", "bare-handed fishing", "barbarian-training:fishing", game.SkillFishing, 48, 100},
	{"firemaking", "bow firemaking", "barbarian-training:firemaking", game.SkillFiremaking, 35, 100},
	{"herblore-start", "barbarian Herblore (started)", "barbarian_herblore:started", game.SkillHerblore, 3, 100},
	{"herblore", "barbarian Herblore", "barbarian_herblore", game.SkillHerblore, 3, 100},
	{"smithing", "spear and hasta smithing", "barbarian-training:smithing", game.SkillSmithing, 5, 100},
}

func barbLessonByKey199(key string) (barbLesson199, bool) {
	for _, lesson := range barbLessons199 {
		if lesson.key == key {
			return lesson, true
		}
	}
	return barbLesson199{}, false
}

// barbTeach199 is one Otto lesson: level gate, unlock
// attribute (the gap fix: smithing/herblore read these),
// lesson XP once.
func barbTeach199(p *game.Player, lesson barbLesson199) bool {
	if p == nil {
		return false
	}
	if attrBool194(p, lesson.attr) {
		p.SendMessage("Otto has already taught you " + lesson.label + ".")
		return false
	}
	if skillLevel194(p, lesson.skill) < lesson.level {
		p.SendMessage(fmt.Sprintf("Otto says you need level %d before he can teach you %s.",
			lesson.level, lesson.label))
		return false
	}
	if lesson.key == "herblore" && !attrBool194(p, "barbarian_herblore:started") {
		p.SendMessage("Otto wants you to start the Herblore lesson first.")
		return false
	}
	p.SetAttribute(lesson.attr, true)
	addXP194(p, lesson.skill, lesson.xp)
	p.SendMessage("Otto teaches you " + lesson.label + ".")
	return true
}

var BarbarianTrainingPlugin = plugins.Plugin{
	Name:        "BarbarianTraining",
	Description: "Otto's Barbarian Training lessons and progression for fishing, firemaking, Herblore and spear/hasta smithing.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BarbarianTraining", api)
		for _, lesson := range barbLessons199 {
			api.PersistAttribute(lesson.attr, false)
		}
		api.OnNpcInteraction("Otto Godblessed",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					for _, lesson := range barbLessons199 {
						lesson := lesson
						label := lesson.label
						if attrBool194(p, lesson.attr) {
							label += " (learned)"
						}
						pairs = append(pairs, label, func() { barbTeach199(p, lesson) })
					}
					if !prompt194("BarbarianTraining", p, "Otto's lessons", pairs...) {
						// Chatbox seam unavailable: teach the
						// first unlearned lesson.
						for _, lesson := range barbLessons199 {
							if !attrBool194(p, lesson.attr) {
								barbTeach199(p, lesson)
								break
							}
						}
					}
					return true
				},
			})
		registerBarbarian216(api)
		api.OnCustomEvent("barbarian-training:learned", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			key, _ := req["lesson"].(string)
			lesson, ok := barbLessonByKey199(key)
			req["learned"] = ok && p != nil && attrBool194(p, lesson.attr)
		})
	},
}

// --- BountyHunter ---------------------------------------------------

const (
	bhPointsAttr199  = "bounty-hunter:points"
	bhTargetAttr199  = "bounty-hunter:target"
	bhEmblemAttr199  = "bounty-hunter:emblem-tier"
	bhInsideAttr199  = "bounty-hunter:inside"
	bhTeleportUnlock = "bounty-hunter:target-teleport-unlocked"
)

// bhEmblemValue199 is the emblem tier value table (tier
// 1..10), transcribed core.
func bhEmblemValue199(tier int) int {
	values := []int{0, 100000, 200000, 400000, 800000, 1200000,
		1600000, 2000000, 2500000, 3000000, 4000000}
	if tier < 0 {
		return 0
	}
	if tier >= len(values) {
		return values[len(values)-1]
	}
	return values[tier]
}

// bhKill199 is a crater kill: target kills pay points and
// upgrade the emblem; rogue kills pay less.
func bhKill199(api *plugins.Api, p *game.Player, victim string) int {
	if p == nil {
		return 0
	}
	target, _ := p.GetAttribute(bhTargetAttr199).(string)
	// Phase 229: kill counters beside the points.
	p.SetAttribute(bhKillsAttr229,
		attrInt194(p, bhKillsAttr229)+1)
	points := 1
	if victim != "" && strings.EqualFold(victim, target) {
		points = 5
		p.SetAttribute(bhTargetKillsAttr229,
			attrInt194(p, bhTargetKillsAttr229)+1)
		tier := attrInt194(p, bhEmblemAttr199)
		if tier < 10 {
			p.SetAttribute(bhEmblemAttr199, tier+1)
		}
		p.SetAttribute(bhTargetAttr199, "")
		p.SendMessage("You have defeated your target!")
	} else {
		p.SendMessage("You have defeated a rogue.")
	}
	total := attrInt194(p, bhPointsAttr199) + points
	p.SetAttribute(bhPointsAttr199, total)
	if api != nil {
		api.EmitCustomEvent("bounty-hunter:kill",
			map[string]any{"player": p, "victim": victim, "points": total})
	}
	return points
}

var BountyHunterPlugin = plugins.Plugin{
	Name:        "BountyHunter",
	Description: "Bounty Hunter in Daimon's Crater: targets, rogue skulls, emblems, points and the emblem trader.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BountyHunter", api)
		registerBountyHunter229(api)
		api.PersistAttribute(bhPointsAttr199, 0)
		api.PersistAttribute(bhEmblemAttr199, 0)
		api.PersistAttribute(bhTeleportUnlock, false)
		api.OnObjectInteractionNamed("Cave entrance",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					p.SetAttribute(bhInsideAttr199, true)
					p.SendMessage("You enter Daimon's Crater. A target will be assigned shortly.")
					api.EmitCustomEvent("bounty-hunter:entered", map[string]any{"player": p})
					return true
				},
			})
		api.OnNpcInteraction("Emblem Trader",
			map[string]plugins.NpcInteractionHandler{
				"Trade": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					tier := attrInt194(p, bhEmblemAttr199)
					if tier <= 0 {
						p.SendMessage("You have no emblem to trade in.")
						return true
					}
					value := bhEmblemValue199(tier)
					p.SetAttribute(bhEmblemAttr199, 0)
					give194(p, 995, value)
					p.SendMessage(fmt.Sprintf("The trader buys your tier %d emblem for %d coins.", tier, value))
					return true
				},
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					// Target teleport unlock: 30 points.
					if attrBool194(p, bhTeleportUnlock) {
						p.SendMessage("Your target teleport is already unlocked.")
						return true
					}
					if attrInt194(p, bhPointsAttr199) < 30 {
						p.SendMessage("Unlocking the target teleport costs 30 Bounty Hunter points.")
						return true
					}
					p.SetAttribute(bhPointsAttr199, attrInt194(p, bhPointsAttr199)-30)
					p.SetAttribute(bhTeleportUnlock, true)
					p.SendMessage("You unlock the Bounty Hunter target teleport.")
					return true
				},
			})
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event == nil || event.Victim == nil || event.Killer == nil {
				return
			}
			if !attrBool194(event.Killer, bhInsideAttr199) {
				return
			}
			bhKill199(api, event.Killer, event.Victim.Username)
		})
		api.RegisterCommand("bountyhunter", func(event *game.CommandEvent) bool {
			p := event.Player
			// Phase 229: ::bountyhunter score reports
			// the scoreboard (batch229.go).
			if bhCommand229(p, commandTail194(event)) {
				return true
			}
			p.SendMessage(fmt.Sprintf("Bounty Hunter points: %d. Emblem tier: %d.",
				attrInt194(p, bhPointsAttr199), attrInt194(p, bhEmblemAttr199)))
			return true
		}, game.RightsNone, "Bounty Hunter points")
	},
}

// --- ClanWars -------------------------------------------------------

var clanWarsModes199 = []string{"Last Team Standing", "Kill Target", "Timed"}

type clanWarsState199 struct {
	mu      sync.Mutex
	members map[string]map[string]bool // clan -> usernames in battle
	wins    map[string]int
}

var clanWars199 = &clanWarsState199{
	members: map[string]map[string]bool{}, wins: map[string]int{},
}

func (s *clanWarsState199) join(clan, user string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.members[clan] == nil {
		s.members[clan] = map[string]bool{}
	}
	s.members[clan][user] = true
	return len(s.members[clan])
}

func (s *clanWarsState199) leave(clan, user string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.members[clan], user)
	return len(s.members[clan])
}

var ClanWarsPlugin = plugins.Plugin{
	Name:        "ClanWars",
	Description: "Clan Wars: chat-channel Last Team Standing, kill-target and timed battles with independent arenas.",
	Register: func(api *plugins.Api) {
		instance.remember("ClanWars", api)
		registerClanWars227(api)
		api.PersistAttribute("clan-wars:wins", 0)
		api.OnObjectInteractionNamed("Clan Wars portal",
			map[string]plugins.ObjectInteractionHandler{
				"Enter": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					clan, _ := p.GetAttribute("clans:own").(string)
					if clan == "" {
						p.SendMessage("You need to be in a clan to fight in Clan Wars.")
						return true
					}
					p.SetAttribute("clan-wars:inside", true)
					n := clanWars199.join(clan, p.Username)
					p.SendMessage(fmt.Sprintf("You join %s in the arena (%d fighting).", clan, n))
					api.EmitCustomEvent("clan-wars:joined",
						map[string]any{"player": p, "clan": clan})
					return true
				},
			})
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event == nil || event.Victim == nil {
				return
			}
			victim := event.Victim
			if !attrBool194(victim, "clan-wars:inside") {
				return
			}
			victim.SetAttribute("clan-wars:inside", false)
			clan, _ := victim.GetAttribute("clans:own").(string)
			remaining := clanWars199.leave(clan, victim.Username)
			victim.SendMessage("You are out of the battle.")
			if remaining == 0 && event.Killer != nil {
				winnerClan, _ := event.Killer.GetAttribute("clans:own").(string)
				if winnerClan != "" && winnerClan != clan {
					clanWars199.mu.Lock()
					clanWars199.wins[winnerClan]++
					clanWars199.mu.Unlock()
					killCount195(event.Killer, "clan-wars:wins", "Clan Wars")
					api.EmitCustomEvent("clan-wars:won",
						map[string]any{"player": event.Killer, "clan": winnerClan})
				}
			}
		})
		api.RegisterCommand("clanwars", func(event *game.CommandEvent) bool {
			p := event.Player
			// Phase 227: ::clanwars score reports the
			// battle scoreboard (batch227.go).
			if clanWarsCommand227(p, commandTail194(event)) {
				return true
			}
			p.SendMessage(fmt.Sprintf("Clan Wars modes: %s. Your wins: %d.",
				strings.Join(clanWarsModes199, ", "), attrInt194(p, "clan-wars:wins")))
			return true
		}, game.RightsNone, "Clan Wars status")
	},
}

// --- Clans ----------------------------------------------------------

type clan199 struct {
	name    string
	owner   string
	members map[string]string // username -> rank
}

type clansState199 struct {
	mu    sync.Mutex
	clans map[string]*clan199 // lower-cased name
}

var clans199 = &clansState199{clans: map[string]*clan199{}}

func (s *clansState199) create(name, owner string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(name)
	if name == "" || s.clans[key] != nil {
		return false
	}
	s.clans[key] = &clan199{name: name, owner: owner,
		members: map[string]string{owner: "Owner"}}
	return true
}

func (s *clansState199) join(name, user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	clan := s.clans[strings.ToLower(name)]
	if clan == nil {
		return false
	}
	if _, ok := clan.members[user]; !ok {
		clan.members[user] = "Recruit"
	}
	return true
}

func (s *clansState199) leave(name, user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if clan := s.clans[strings.ToLower(name)]; clan != nil {
		delete(clan.members, user)
	}
}

func (s *clansState199) roster(name string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	clan := s.clans[strings.ToLower(name)]
	if clan == nil {
		return nil
	}
	out := make([]string, 0, len(clan.members))
	for user, rank := range clan.members {
		out = append(out, user+" ("+rank+")")
	}
	sort.Strings(out)
	return out
}

var ClansPlugin = plugins.Plugin{
	Name:        "Clans",
	Description: "Clans: the Clan Hub, the player's own clan, clan chat and the Your Clan tab.",
	Register: func(api *plugins.Api) {
		instance.remember("Clans", api)
		api.PersistAttribute("clans:own", "")
		registerClans207(api)
		api.RegisterCommand("clans", func(event *game.CommandEvent) bool {
			p := event.Player
			tail := commandTail194(event)
			verb, rest, _ := strings.Cut(tail, " ")
			rest = strings.TrimSpace(rest)
			switch strings.ToLower(verb) {
			case "create":
				if rest == "" || len(rest) > 20 {
					p.SendMessage("Usage: ::clans create <name> (20 characters max).")
					return true
				}
				if !clans199.create(rest, p.Username) {
					p.SendMessage("A clan with that name already exists.")
					return true
				}
				p.SetAttribute("clans:own", rest)
				p.SendMessage("You found the clan " + rest + ".")
				api.EmitCustomEvent("clans:created", map[string]any{"player": p, "clan": rest})
			case "join":
				if !clans199.join(rest, p.Username) {
					p.SendMessage("No clan by that name.")
					return true
				}
				p.SetAttribute("clans:own", rest)
				p.SendMessage("You join " + rest + ". Talk with /// or /g.")
			case "leave":
				own, _ := p.GetAttribute("clans:own").(string)
				clans199.leave(own, p.Username)
				p.SetAttribute("clans:own", "")
				p.SendMessage("You leave your clan.")
			case "guest":
				clansGuestCommand207(p, rest)
			default:
				own, _ := p.GetAttribute("clans:own").(string)
				if own == "" {
					p.SendMessage("You are not in a clan. ::clans create/join <name>.")
					return true
				}
				p.SendMessage(own + ": " + strings.Join(clans199.roster(own), ", "))
			}
			return true
		}, game.RightsNone, "Clan create/join/leave/roster")
		api.OnCustomEvent("clans:own", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				req["clan"], _ = p.GetAttribute("clans:own").(string)
			}
		})
	},
}

// --- ForestryMembers --------------------------------------------------

var forestryMembersEvents199 = []string{
	"Pheasant Control", "Frightened Fox", "Enchantment Ritual",
	"Poachers", "Rising Roots", "Struggling Sapling",
}

var ForestryMembersPlugin = plugins.Plugin{
	Name:        "ForestryMembers",
	Description: "Forestry's members-only events on members worlds: Pheasant Control, the frightened fox, the Enchantment Ritual and more.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ForestryMembers", api)
		api.PersistAttribute("forestry-members:completed", 0)
		// Gap fix: Forestry emits these; nobody listened.
		api.OnCustomEvent("forestry:event-spawned", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				p.SendMessage("A members Forestry event stirs nearby: " +
					forestryMembersEvents199[rand.Intn(len(forestryMembersEvents199))] + ".")
			}
		})
		api.OnCustomEvent("forestry:event-completed", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				done := attrInt194(p, "forestry-members:completed") + 1
				p.SetAttribute("forestry-members:completed", done)
				// Anima-infused bark core reward.
				give194(p, objID198("anima_infused_bark", 28112), 5)
			}
		})
		api.OnCustomEvent("forestry-members:events", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				req["events"] = append([]string{}, forestryMembersEvents199...)
			}
		})
	},
}

// --- OfflineQuestHelper (QuestHelper entry) ---------------------------

var OfflineQuestHelperPlugin = plugins.Plugin{
	Name:        "OfflineQuestHelper",
	Description: "Runs the offline Quest Helper, answering the client's quest-helper plugin messages from the player's varps and the cache.",
	Register: func(api *plugins.Api) {
		instance.remember("OfflineQuestHelper", api)
		api.PersistAttribute("quest-helper:enabled", true)
		// The bridge process itself has no Go seam; the
		// plugin-message core answers eligibility/state
		// queries in-process and names the gap.
		api.OnCustomEvent("network:plugin-message", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil || req["channel"] != "quest-helper" {
				return
			}
			req["handled"] = true
			p, _ := req["player"].(*game.Player)
			if p == nil {
				return
			}
			if !attrBool194(p, "quest-helper:enabled") &&
				p.GetAttribute("quest-helper:enabled") != nil {
				return
			}
			api.EmitCustomEvent("quest-helper:state",
				map[string]any{"player": p, "data": req["data"]})
		})
		api.RegisterCommand("questhelper", func(event *game.CommandEvent) bool {
			p := event.Player
			on := p.GetAttribute("quest-helper:enabled") != false
			p.SetAttribute("quest-helper:enabled", !on)
			if on {
				p.SendMessage("Quest Helper disabled.")
			} else {
				p.SendMessage("Quest Helper enabled.")
			}
			return true
		}, game.RightsNone, "Toggle Quest Helper")
	},
}

// --- RandomEvents -----------------------------------------------------

type randomEvent199 struct {
	kind string
	name string
	npc  string // spawn name, "" = message-only core
}

var randomEvents199 = []randomEvent199{
	{"genie", "Genie", "Genie"},
	{"drill-demon", "Drill Demon", "Sergeant Damien"},
	{"mime", "Mime", "Mime"},
	{"maze", "Maze", ""},
	{"pillory", "Pillory", ""},
	{"plant", "Strange plant", "Strange plant"},
	{"jekyll", "Dr Jekyll", "Dr Jekyll"},
	{"rick-turpentine", "Rick Turpentine", "Rick Turpentine"},
	{"mysterious-old-man", "Mysterious Old Man", "Mysterious Old Man"},
	{"evil-bob", "Evil Bob", "Evil Bob"},
	// Phase 218: Leo the gravedigger (appended so the
	// existing chooser indices do not shift).
	{"gravedigger", "Gravedigger", "Leo"},
}

// randomEventDefinitions199 collects the definitions other
// plugins offer (StrangePlant/DrJekyll) plus the built-ins.
func randomEventDefinitions199(api *plugins.Api) []randomEvent199 {
	out := append([]randomEvent199{}, randomEvents199...)
	if api == nil {
		return out
	}
	req := map[string]any{"definitions": []any{}}
	api.EmitCustomEvent("random-events:definitions", req)
	seen := map[string]bool{}
	for _, event := range out {
		seen[event.kind] = true
	}
	if list, _ := req["definitions"].([]any); list != nil {
		for _, entry := range list {
			row, _ := entry.(map[string]any)
			kind, _ := row["kind"].(string)
			name, _ := row["name"].(string)
			if kind != "" && !seen[kind] {
				out = append(out, randomEvent199{kind, name, name})
				seen[kind] = true
			}
		}
	}
	return out
}

// randomEventStart199 spawns one event for a player;
// returns the upstream result word.
func randomEventStart199(api *plugins.Api, p *game.Player, index int) string {
	if p == nil {
		return "invalid"
	}
	definitions := randomEventDefinitions199(api)
	if index < 0 || index >= len(definitions) {
		return "invalid"
	}
	if attrBool194(p, "random-events:active") {
		return "busy"
	}
	// Eligibility: other content may deny (shooting stars,
	// areas already answer random-events:eligibility).
	if api != nil {
		req := map[string]any{"player": p, "eligible": true}
		api.EmitCustomEvent("random-events:eligibility", req)
		if eligible, ok := req["eligible"].(bool); ok && !eligible {
			return "blocked"
		}
	}
	event := definitions[index]
	p.SetAttribute("random-events:active", true)
	p.SetAttribute("random-events:active-kind", event.kind)
	p.SetAttribute("random-events:active-since", time.Now().Unix())
	startRandomScene219(p, event.kind)
	p.SendMessage("A random event appears: " + event.name + "!")
	if api != nil && event.npc != "" {
		if id := npcID195(strings.ToLower(strings.ReplaceAll(event.npc, " ", "_"))); id != 0 {
			at := p.Location()
			api.SpawnNpc(id, game.Location{X: at.X + 1, Y: at.Y, Z: at.Z}, p)
		}
	}
	if api != nil {
		api.EmitCustomEvent("random-events:started",
			map[string]any{"player": p, "kind": event.kind})
	}
	return "started"
}

var RandomEventsPlugin = plugins.Plugin{
	Name:        "RandomEvents",
	Description: "Random events: Genie, Drill Demon, Mime, Maze, Pillory and others, plus the Lamp and Book of Knowledge.",
	Register: func(api *plugins.Api) {
		instance.remember("RandomEvents", api)
		api.PersistAttribute("random-events:completed", 0)
		// Gap fix: the rotten-potato chooser asks these with
		// typed payloads (upstreamdelta Batch2A shapes);
		// answer by reflection so no import cycle is needed.
		api.OnCustomEvent("random-events:list", func(payload any) {
			definitions := randomEventDefinitions199(api)
			// Typed request: append to its Events slice.
			if handled := appendRandomList199(payload, definitions); handled {
				return
			}
			if req, _ := payload.(map[string]any); req != nil {
				events := []any{}
				for i, event := range definitions {
					events = append(events, map[string]any{
						"index": i, "name": event.name, "kind": event.kind})
				}
				req["events"] = events
			}
		})
		api.OnCustomEvent("random-events:start", func(payload any) {
			if p, index, ok := randomStartFields199(payload); ok {
				setRandomResult199(payload, randomEventStart199(api, p, index))
				return
			}
			if req, _ := payload.(map[string]any); req != nil {
				p, _ := req["player"].(*game.Player)
				req["result"] = randomEventStart199(api, p, attrNumber(req["index"]))
			}
		})
		registerRandom216(api)
		registerRandom219(api)
		api.OnCustomEvent("random-events:completed", func(payload any) {
			// Completion clears the active event (the reward
			// core lives with StrangePlant/DrJekyll and here).
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if p, _ := req["player"].(*game.Player); p != nil {
				p.SetAttribute("random-events:active", false)
			}
		})
		// Scheduler core: a slow per-player roll on process.
		api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if attrBool194(p, "random-events:active") {
				// Abandoned events expire after 10 minutes.
				if time.Now().Unix()-int64(attrInt194(p, "random-events:active-since")) > 600 {
					p.SetAttribute("random-events:active", false)
				}
				return
			}
			if randFloat199() < 1.0/6000 { // ~hourly core rate
				definitions := randomEventDefinitions199(api)
				randomEventStart199(api, p, rand.Intn(len(definitions)))
			}
		})
		api.RegisterCommand("randomevent", func(event *game.CommandEvent) bool {
			p := event.Player
			definitions := randomEventDefinitions199(api)
			tail := commandTail194(event)
			if tail == "" {
				names := make([]string, len(definitions))
				for i, definition := range definitions {
					names[i] = fmt.Sprintf("%d:%s", i, definition.name)
				}
				p.SendMessage("Random events: " + strings.Join(names, ", "))
				return true
			}
			index, err := strconv.Atoi(tail)
			if err != nil {
				p.SendMessage("Usage: ::randomevent [index]")
				return true
			}
			p.SendMessage("Random event: " + randomEventStart199(api, p, index))
			return true
		}, game.RightsAdministrator, "List/start a random event")
	},
}

// --- SpecialAttacks ---------------------------------------------------

type specialAttack199 struct {
	weapon string
	name   string
	drain  int // percent
}

var specialAttacks199 = []specialAttack199{
	{"Dragon dagger", "Puncture", 25},
	{"Dragon claws", "Slice and Dice", 50},
	{"Abyssal whip", "Energy Drain", 50},
	{"Armadyl godsword", "The Judgement", 50},
	{"Bandos godsword", "Warstrike", 50},
	{"Saradomin godsword", "Healing Blade", 50},
	{"Zamorak godsword", "Ice Cleave", 50},
	{"Dragon warhammer", "Smash", 50},
	{"Elder maul", "Pulverise", 50},
	{"Voidwaker", "Disrupt", 50},
	{"Osmumten's fang", "Eviscerate", 25},
	{"Toxic blowpipe", "Toxic Siphon", 50},
	{"Magic shortbow", "Snap-shot", 55},
	{"Dark bow", "Descent of Dragons", 55},
	{"Dragon halberd", "Sweep", 30},
	{"Granite maul", "Quick Smash", 50},
	{"Excalibur", "Sanctuary", 100},
	{"Dragon battleaxe", "Rampage", 100},
	{"Abyssal dagger", "Abyssal Puncture", 50},
	{"Arclight", "Weaken", 50},
}

func specialAttackFor199(weapon string) (specialAttack199, bool) {
	for _, special := range specialAttacks199 {
		if strings.EqualFold(special.weapon, weapon) {
			return special, true
		}
	}
	return specialAttack199{}, false
}

var SpecialAttacksPlugin = plugins.Plugin{
	Name:        "SpecialAttacks",
	Description: "Weapon special attacks, one handler per weapon from the dragon dagger to the Osmumten's fang, each with its own combat method and drain.",
	Register: func(api *plugins.Api) {
		instance.remember("SpecialAttacks", api)
		// The combat methods themselves are engine-live
		// (combat specials); this entry owns the catalogue
		// query seam other content can ask.
		api.OnCustomEvent("special-attacks:catalogue", func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			if weapon, _ := req["weapon"].(string); weapon != "" {
				if special, ok := specialAttackFor199(weapon); ok {
					req["name"] = special.name
					req["drain"] = special.drain
					req["found"] = true
				}
				return
			}
			rows := make([]any, 0, len(specialAttacks199))
			for _, special := range specialAttacks199 {
				rows = append(rows, map[string]any{
					"weapon": special.weapon, "name": special.name,
					"drain": special.drain})
			}
			req["specials"] = rows
		})
		api.RegisterCommand("specials", func(event *game.CommandEvent) bool {
			p := event.Player
			tail := commandTail194(event)
			if tail == "" {
				p.SendMessage(fmt.Sprintf("%d special attacks catalogued; ::specials <weapon>.",
					len(specialAttacks199)))
				return true
			}
			if special, ok := specialAttackFor199(tail); ok {
				p.SendMessage(fmt.Sprintf("%s: %s (%d%% drain).",
					special.weapon, special.name, special.drain))
			} else {
				p.SendMessage("No special attack catalogued for " + tail + ".")
			}
			return true
		}, game.RightsNone, "Special attack catalogue")
	},
}
