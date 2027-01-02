package smallbatch

// Phase 196: small playable batch 12 (24 entries,
// 574 -> 598/685) + gap fixes. This file: GnomeBall,
// Gravestones, StrangePlant, DrJekyll, SorceresssGarden,
// FishingTrawler, NpcDialogues, PvpMode. World entries in
// batch196_world.go; bosses in batch196_bosses.go.
// Behaviour reimplemented from upstream; ids, prices and
// table data transcribed, nothing copied verbatim.
//
// Gap fix in this file: Gravestones answers
// gravestones:state/-pay-fee/-coffer-adjust/-office-take/
// -makes-grave/-fee (DeathsOffice and ItemsKeptOnDeath
// asked, nobody answered). Amoxliatl and Tai Bwo Wannai
// gap fixes are in the boss/world files.
//
// Named gaps: minigame cores only (ball physics/wingers,
// grave interface/HUD, elemental patrols, trawler sea
// simulation, preset interface); random-event entries
// register definitions/interactions but the RandomEvents
// scheduler is not ported, so they do not spawn alone.
// None live/phone-verified.

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat196 = rand.Float64

// payloadPlayer196/payloadInt196 read map payloads (the
// cross-plugin custom-event shape used across smallbatch).
func payloadPlayer196(payload any) *game.Player {
	switch event := payload.(type) {
	case map[string]any:
		p, _ := event["player"].(*game.Player)
		return p
	case *game.Player:
		return event
	}
	return nil
}

func payloadInt196(v any) int {
	return attrNumber(v)
}

// --- GnomeBall ------------------------------------------------------------

const (
	gnomeballID196      = 751
	gnomeballGoals196   = 5
	gnomeballMaxShot196 = 11
)

var gnomeballGoalXP196 = []int{4, 5, 6, 7, 30}

// gnomeballGoalXPAt196: Agility XP for the nth goal of a game.
func gnomeballGoalXPAt196(goal int) int {
	if goal < 1 {
		return 0
	}
	if goal > len(gnomeballGoalXP196) {
		goal = len(gnomeballGoalXP196)
	}
	return gnomeballGoalXP196[goal-1]
}

// gnomeballShot196: a shot from distance tiles scores with
// odds falling to the 11-tile cap (upstream pitch core).
func gnomeballShot196(distance int, roll float64) bool {
	if distance < 0 || distance > gnomeballMaxShot196 {
		return false
	}
	return roll < 1-float64(distance)/float64(gnomeballMaxShot196+4)
}

func inGnomeballPitch196(loc game.Location) bool {
	return inBounds194(loc, 2383, 2408, 3481, 3496, 0)
}

var GnomeBallPlugin = plugins.Plugin{
	Name:        "GnomeBall",
	Description: "Adds Gnome Ball at the Tree Gnome Stronghold pitch: sessions, ball mechanics, the referee's hand-outs and the pitch gate.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GnomeBall", api)
		api.PersistAttribute("gnomeball:met-referee", false)
		api.PersistAttribute("gnomeball:owed-ball", false)
		api.PersistAttribute("gnomeball:goals", 0)
		api.OnNpcInteraction("Gnome referee",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("gnomeball:met-referee", true)
					if held194(p, gnomeballID196) > 0 ||
						wornID(p, game.WeaponSlot) == gnomeballID196 {
						p.SendMessage("You already have a ball. Score five goals!")
						return true
					}
					give194(p, gnomeballID196, 1)
					p.SetAttribute("gnomeball:owed-ball", false)
					p.SendMessage("Have a new ball!")
					return true
				},
			})
		// Throwing the ball at the goal scores (or misses);
		// five goals finish the game for the big XP award.
		api.OnNpcInteraction("Gnome goal",
			map[string]plugins.NpcInteractionHandler{
				"Throw-at": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					if !inGnomeballPitch196(p.Location()) {
						p.SendMessage("You need to be on the pitch to play.")
						return true
					}
					if held194(p, gnomeballID196) < 1 &&
						wornID(p, game.WeaponSlot) != gnomeballID196 {
						p.SendMessage("You need a ball in your hand to throw.")
						return true
					}
					p.SendMessage("You throw the ball at the goal...")
					distance := 5
					if event.NPC != nil {
						at := event.NPC.Location()
						dx, dy := at.X-p.Location().X, at.Y-p.Location().Y
						if dx < 0 {
							dx = -dx
						}
						if dy < 0 {
							dy = -dy
						}
						distance = dx + dy
					}
					if !gnomeballShot196(distance, randFloat196()) {
						p.SendMessage("... and miss.")
						return true
					}
					goals := attrInt194(p, "gnomeball:goals") + 1
					addXP194(p, game.SkillAgility, gnomeballGoalXPAt196(goals))
					api.EmitCustomEvent("gnomeball:goal",
						map[string]any{"player": p, "goals": goals})
					api.EmitCustomEvent("diary:task", map[string]any{
						"player": p, "diary": "western",
						"task": "score-a-goal-in-a-gnomeball-match"})
					if goals >= gnomeballGoals196 {
						p.SetAttribute("gnomeball:goals", 0)
						p.SendMessage("Goal! That's five — game over, well played!")
					} else {
						p.SetAttribute("gnomeball:goals", goals)
						p.SendMessage(fmt.Sprintf("Goal! That's %d of %d.", goals, gnomeballGoals196))
					}
					return true
				},
			})
		// The ball returns to the referee if put down.
		api.OnItemDropPolicy(func(event *plugins.ItemDropEvent) {
			if event != nil && event.ItemID == gnomeballID196 {
				event.Handled = true
				if event.Player != nil {
					event.Player.SetAttribute("gnomeball:owed-ball", true)
					event.Player.SendMessage(
						"The ball magically returns to the ref as you put it down.")
				}
			}
		})
		api.OnObjectInteractionNamed("Gate",
			map[string]plugins.ObjectInteractionHandler{
				"Open": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					loc := p.Location()
					if loc.X >= 2395 {
						loc.X--
					} else {
						loc.X++
					}
					p.SetLocation(loc)
					return true
				},
			})
	},
}

// --- Gravestones ----------------------------------------------------------

const (
	graveDuration196  = 15 * 60 // seconds a grave stands
	graveFreeUnder196 = 100000
	graveFeeCap196    = 500000
)

// graveFeeForValue196 is one item's grave fee band
// (upstream Fees unit): free under 100k, then 1k/10k/100k.
func graveFeeForValue196(value int64) int64 {
	switch {
	case value >= 10000000:
		return 100000
	case value >= 1000000:
		return 10000
	case value >= graveFreeUnder196:
		return 1000
	}
	return 0
}

// officeFeeForValue196: Death's Office takes 5% of items
// worth 100k or more; ironmen pay half of either fee.
func officeFeeForValue196(value int64, iron bool) int64 {
	if value < graveFreeUnder196 {
		return 0
	}
	fee := value * 5 / 100
	if iron {
		fee /= 2
	}
	return fee
}

type graveItem196 struct {
	id     int
	amount int
}

func graveItems196(p *game.Player, attr string) []graveItem196 {
	var out []graveItem196
	rows, _ := p.GetAttribute(attr).([]any)
	for _, row := range rows {
		m, _ := row.(map[string]any)
		if m == nil {
			continue
		}
		id, amount := payloadInt196(m["id"]), payloadInt196(m["amount"])
		if id > 0 && amount > 0 {
			out = append(out, graveItem196{id, amount})
		}
	}
	return out
}

func setGraveItems196(p *game.Player, attr string, items []graveItem196) {
	rows := []any{}
	for _, item := range items {
		if item.id > 0 && item.amount > 0 {
			rows = append(rows, map[string]any{
				"id": item.id, "amount": item.amount})
		}
	}
	p.SetAttribute(attr, rows)
}

func graveValue196(p *game.Player, id int) int64 {
	if p == nil {
		return 0
	}
	return int64(game.KeepValueFor(p, game.NewItem(id, 1)))
}

func graveIron196(p *game.Player) (mode string, iron bool) {
	mode = "none"
	if api := instance.api("Gravestones"); api != nil && p != nil {
		req := map[string]any{"player": p, "mode": "none"}
		api.EmitCustomEvent("ironman:mode", req)
		mode, _ = req["mode"].(string)
	}
	return mode, mode != "" && mode != "none"
}

// graveMakes196: a PvM death makes a grave; PvP deaths,
// bots and Ultimate Ironmen do not (upstream Death unit).
func graveMakes196(p, killer *game.Player) bool {
	if p == nil || p.IsPlayerBot() {
		return false
	}
	if killer != nil && killer != p {
		return false
	}
	mode, _ := graveIron196(p)
	return mode != "ultimate"
}

// graveExpire196 moves an expired grave to Death's Office.
func graveExpire196(p *game.Player) {
	grave := graveItems196(p, "gravestones:grave")
	if len(grave) == 0 {
		return
	}
	office := append(graveItems196(p, "gravestones:office"), grave...)
	setGraveItems196(p, "gravestones:office", office)
	setGraveItems196(p, "gravestones:grave", nil)
	p.SetAttribute("gravestones:grave-until", 0)
}

var GravestonesPlugin = plugins.Plugin{
	Name:        "Gravestones",
	Description: "A PvM death leaves a gravestone only you can see for 15 minutes, then items go to Death's Office. Can be turned off for the older drop behaviour.",
	Register: func(api *plugins.Api) {
		instance.remember("Gravestones", api)
		api.PersistAttribute("gravestones:grave", []any{})
		api.PersistAttribute("gravestones:office", []any{})
		api.PersistAttribute("gravestones:coffer", 0)
		api.PersistAttribute("gravestones:style", 0)
		api.PersistAttribute("gravestones:met-death", false)
		api.PersistAttribute("gravestones:tutorial", false)
		api.PersistAttribute("gravestones:grave-until", 0)
		// A PvM death's lost items wait in the grave.
		api.OnPlayerDeathDrops(func(event *plugins.PlayerDeathDropsEvent) {
			if event == nil || !graveMakes196(event.Player, event.Killer) {
				return
			}
			p := event.Player
			graveExpire196(p) // an old grave moves to the office
			var grave []graveItem196
			for _, item := range append(
				append([]game.Item{}, event.Items...), event.Untradeables...) {
				if item.ID() > 0 && item.Amount() > 0 {
					grave = append(grave, graveItem196{item.ID(), item.Amount()})
				}
			}
			event.Items = nil
			event.Untradeables = nil
			if len(grave) == 0 {
				return
			}
			setGraveItems196(p, "gravestones:grave", grave)
			p.SetAttribute("gravestones:grave-until",
				int(time.Now().Unix())+graveDuration196)
			p.SendMessage("Your items are in a gravestone where you died. " +
				"It will stand for 15 minutes.")
			req := map[string]any{"player": p, "accepted": false}
			api.EmitCustomEvent("gravestones:first-grave", req)
		})
		// Gap fix: DeathsOffice asked and nobody answered.
		api.OnCustomEvent("gravestones:state", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			if until := attrInt194(p, "gravestones:grave-until"); until > 0 &&
				int(time.Now().Unix()) > until {
				graveExpire196(p)
			}
			mode, iron := graveIron196(p)
			req["answered"] = true
			req["coffer"] = int64(attrInt194(p, "gravestones:coffer"))
			req["style"] = attrInt194(p, "gravestones:style")
			req["metDeath"] = attrBool194(p, "gravestones:met-death")
			req["inTutorial"] = attrBool194(p, "gravestones:tutorial")
			req["ironman"] = mode
			grave := graveItems196(p, "gravestones:grave")
			if len(grave) > 0 {
				var fee int64
				for _, item := range grave {
					fee += officeFeeForValue196(
						graveValue196(p, item.id), iron) * int64(item.amount)
				}
				req["grave"] = map[string]any{"officeFee": fee}
			} else {
				req["grave"] = nil
			}
			office := []any{}
			for _, item := range graveItems196(p, "gravestones:office") {
				office = append(office, map[string]any{
					"id": item.id, "amount": item.amount,
					"fee": officeFeeForValue196(graveValue196(p, item.id), iron),
				})
			}
			req["office"] = office
		})
		// Paying a fee: Coffer first, then carried coins.
		api.OnCustomEvent("gravestones:pay-fee", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			amount := int64(payloadInt196(req["amount"]))
			if amount <= 0 {
				req["source"] = "coffer"
				req["message"] = ""
				return
			}
			if coffer := int64(attrInt194(p, "gravestones:coffer")); coffer >= amount {
				p.SetAttribute("gravestones:coffer", int(coffer-amount))
				req["source"] = "coffer"
				req["message"] = "The fee is taken from Death's Coffer."
				return
			}
			if int64(coins194(p)) >= amount && take194(p, 995, int(amount)) {
				req["source"] = "inventory"
				req["message"] = "The fee is taken from your inventory."
			}
		})
		api.OnCustomEvent("gravestones:coffer-adjust", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			amount := payloadInt196(req["amount"])
			coffer := attrInt194(p, "gravestones:coffer")
			switch {
			case amount > 0 && take194(p, 995, amount):
				p.SetAttribute("gravestones:coffer", coffer+amount)
				req["ok"] = true
			case amount < 0 && coffer >= -amount:
				p.SetAttribute("gravestones:coffer", coffer+amount)
				give194(p, 995, -amount)
				req["ok"] = true
			}
		})
		api.OnCustomEvent("gravestones:office-take", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			slot, count := payloadInt196(req["slot"]), payloadInt196(req["count"])
			office := graveItems196(p, "gravestones:office")
			if slot < 0 || slot >= len(office) || count <= 0 {
				return
			}
			if count > office[slot].amount {
				count = office[slot].amount
			}
			give194(p, office[slot].id, count)
			office[slot].amount -= count
			setGraveItems196(p, "gravestones:office", office)
			req["taken"] = count
		})
		// item-retrieval:items (Phase 206: Hunter rumours
		// and Treasure Trails capacity ask what death
		// storage holds; nobody answered, so both read
		// empty forever). Grave + office rows.
		api.OnCustomEvent("item-retrieval:items", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			items := []any{}
			for _, attr := range []string{
				"gravestones:grave", "gravestones:office",
			} {
				for _, item := range graveItems196(p, attr) {
					items = append(items, map[string]any{
						"itemId": item.id, "amount": item.amount,
					})
				}
			}
			req["items"] = items
		})
		api.OnCustomEvent("gravestones:expire", func(payload any) {
			if p := payloadPlayer196(payload); p != nil {
				graveExpire196(p)
			}
		})
		api.OnCustomEvent("gravestones:set-style", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				if p := payloadPlayer196(payload); p != nil {
					p.SetAttribute("gravestones:style", payloadInt196(req["style"]))
				}
			}
		})
		api.OnCustomEvent("gravestones:met-death", func(payload any) {
			if p := payloadPlayer196(payload); p != nil {
				p.SetAttribute("gravestones:met-death", true)
			}
		})
		api.OnCustomEvent("gravestones:tutorial-end", func(payload any) {
			if p := payloadPlayer196(payload); p != nil {
				p.SetAttribute("gravestones:tutorial", false)
			}
		})
		// Gap fix: ItemsKeptOnDeath asked makes-grave/fee.
		api.OnCustomEvent("gravestones:makes-grave", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			playerKill, _ := req["playerKill"].(bool)
			req["makesGrave"] = !playerKill && graveMakes196(p, nil)
		})
		api.OnCustomEvent("gravestones:fee", func(payload any) {
			req, _ := payload.(map[string]any)
			p := payloadPlayer196(payload)
			if req == nil || p == nil {
				return
			}
			_, iron := graveIron196(p)
			var total int64
			if rows, ok := req["items"].([]map[string]any); ok {
				for _, row := range rows {
					fee := graveFeeForValue196(graveValue196(p, payloadInt196(row["id"])))
					if iron {
						fee /= 2
					}
					total += fee * int64(max(1, payloadInt196(row["amount"])))
				}
			}
			capFee := int64(graveFeeCap196)
			if iron {
				capFee /= 2
			}
			if total > capFee {
				total = capFee
			}
			req["fee"] = int(total)
		})
		// Collecting at the grave itself (chatbox core).
		api.OnObjectInteractionNamed("Gravestone",
			map[string]plugins.ObjectInteractionHandler{
				"Collect": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					grave := graveItems196(p, "gravestones:grave")
					if len(grave) == 0 {
						p.SendMessage("This gravestone holds nothing of yours.")
						return true
					}
					for _, item := range grave {
						give194(p, item.id, item.amount)
					}
					setGraveItems196(p, "gravestones:grave", nil)
					p.SetAttribute("gravestones:grave-until", 0)
					p.SendMessage("You collect your items from the gravestone.")
					return true
				},
			})
	},
}

// --- StrangePlant / DrJekyll (random events) ------------------------------

// randomEventReward196 grants the shared random-event
// reward core: a mystery box chance plus completion emit.
func randomEventReward196(from string, p *game.Player, kind string) {
	if p == nil {
		return
	}
	done := attrInt194(p, "random-events:completed") + 1
	p.SetAttribute("random-events:completed", done)
	// Gap fix (Phase 223): per-event coin table beside
	// the shared mystery-box core.
	coins := randomReward223(p, kind)
	if api := instance.api(from); api != nil {
		api.EmitCustomEvent("random-events:completed",
			map[string]any{"player": p, "kind": kind,
				"count": done, "coins": coins})
	}
	if randFloat196() < 0.25 {
		give194(p, 6199, 1) // mystery box
		p.SendMessage("You receive a mystery box.")
	}
}

var StrangePlantPlugin = plugins.Plugin{
	Name:        "StrangePlant",
	Description: "Handles the Strange plant random event, with Pick and Dismiss options.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("StrangePlant", api)
		api.PersistAttribute("random-events:completed", 0)
		// The scheduler (RandomEvents, unported) collects
		// definitions through this event.
		api.OnCustomEvent("random-events:definitions", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				list, _ := req["definitions"].([]any)
				req["definitions"] = append(list, map[string]any{
					"kind": "plant", "name": "Strange plant"})
			}
		})
		api.OnNpcInteraction("Strange plant",
			map[string]plugins.NpcInteractionHandler{
				"Pick": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					give194(p, 11640, 1) // strange fruit
					p.SendMessage("You pick the strange plant's fruit.")
					randomEventReward196("StrangePlant", p, "plant")
					if event.NPC != nil {
						api.RemoveNpc(event.NPC)
					}
					return true
				},
				"Dismiss": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage("You dismiss the strange plant.")
					if event.NPC != nil {
						api.RemoveNpc(event.NPC)
					}
					return true
				},
			})
	},
}

var DrJekyllPlugin = plugins.Plugin{
	Name:        "DrJekyll",
	Description: "Adds Dr Jekyll, the random-event NPC, with Talk-to and Dismiss options.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DrJekyll", api)
		api.OnCustomEvent("random-events:definitions", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				list, _ := req["definitions"].([]any)
				req["definitions"] = append(list, map[string]any{
					"kind": "jekyll", "name": "Dr Jekyll"})
			}
		})
		api.OnNpcInteraction("Dr Jekyll",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					// He wants a herb; any grimy herb trades for
					// his potion (upstream herb list core).
					for _, item := range p.Inventory().Items() {
						name := strings.ToLower(p.ItemName(item.ID()))
						if strings.HasPrefix(name, "grimy ") {
							take194(p, item.ID(), 1)
							give194(p, 275, 1) // strength potion (4)
							p.SendMessage("Thank you so much! Here, take this potion in return.")
							api.EmitCustomEvent("random-events:jekyll-traded",
								map[string]any{"player": p})
							randomEventReward196("DrJekyll", p, "jekyll")
							if event.NPC != nil {
								api.RemoveNpc(event.NPC)
							}
							return true
						}
					}
					p.SendMessage("Dr Jekyll is looking for a herb to complete his potion.")
					return true
				},
				"Dismiss": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage("You dismiss Dr Jekyll.")
					if event.NPC != nil {
						api.RemoveNpc(event.NPC)
					}
					return true
				},
			})
	},
}

// --- SorceresssGarden -----------------------------------------------------

type sorceressSeason196 struct {
	name        string
	level       int
	treeID      int
	gateID      int
	fruitID     int
	juiceID     int
	thievingXP  int
	farmingXP   int
	handInThief int
	handInFarm  int
}

// Seasons transcribed (winter/spring/autumn/summer levels
// 1/25/45/65; sq'irk hand-in XP scales with the season).
var sorceressSeasons196 = []sorceressSeason196{
	{"winter", 1, 13407, 12617, 10847, 10851, 40, 30, 350, 250},
	{"spring", 25, 13405, 12719, 10844, 10848, 70, 50, 1350, 1000},
	{"autumn", 45, 13406, 12639, 10846, 10850, 100, 70, 2350, 1800},
	{"summer", 65, 12943, 11987, 10845, 10849, 130, 90, 3000, 2350},
}

func sorceressSeasonByTree196(treeID int) *sorceressSeason196 {
	for i := range sorceressSeasons196 {
		if sorceressSeasons196[i].treeID == treeID {
			return &sorceressSeasons196[i]
		}
	}
	return nil
}

var SorceresssGardenPlugin = plugins.Plugin{
	Name:        "Sorceress's Garden",
	Description: "Adds Sorceress's Garden in Al Kharid: the four seasonal mazes with elementals and sq'irk trees, searching the house shelves for beer glasses, and brewing and handing in sq'irkjuice.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Sorceress's Garden", api)
		api.PersistAttribute("sorceress-s-garden:teleported", false)
		api.PersistAttribute("sorceress-garden:juice-handed-in", 0)
		api.PersistAttribute("sorceress-s-garden:osman-helped", false)
		// Osman help (Prince Ali Rescue / Contact ask,
		// minigame teleports gate on it): status answered
		// in both payload shapes, helped records it.
		api.OnCustomEvent("sorceress-s-garden:osman-help-status",
			func(payload any) {
				p := payloadPlayer196(payload)
				if p == nil {
					if value := reflect.ValueOf(payload); value.Kind() == reflect.Pointer && !value.IsNil() {
						if field := value.Elem().FieldByName("Player"); field.IsValid() {
							p, _ = field.Interface().(*game.Player)
						}
					}
				}
				helped := attrBool194(p, "sorceress-s-garden:osman-helped")
				if m, ok := payload.(map[string]any); ok {
					m["unlocked"] = helped
					m["asked"] = helped
					return
				}
				if value := reflect.ValueOf(payload); value.Kind() == reflect.Pointer && !value.IsNil() {
					if field := value.Elem().FieldByName("Asked"); field.IsValid() && field.CanSet() {
						field.SetBool(helped)
					}
				}
			})
		api.OnCustomEvent("sorceress-s-garden:osman-helped",
			func(payload any) {
				p := payloadPlayer196(payload)
				if p == nil {
					if value := reflect.ValueOf(payload); value.Kind() == reflect.Pointer && !value.IsNil() {
						if field := value.Elem().FieldByName("Player"); field.IsValid() {
							p, _ = field.Interface().(*game.Player)
						}
					}
				}
				if p != nil {
					p.SetAttribute("sorceress-s-garden:osman-helped", true)
				}
			})
		// The Apprentice teleports you in (Prince Ali Rescue
		// starts the favour; upstream Apprentice unit).
		api.OnNpcInteraction("Apprentice",
			map[string]plugins.NpcInteractionHandler{
				"Teleport": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					p.SetAttribute("sorceress-s-garden:teleported", true)
					p.SetLocation(game.Location{X: 2912, Y: 5474, Z: 0})
					p.SendMessage("Senventior Disthinte Molesko!")
					return true
				},
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"The Apprentice can teleport you to the Sorceress's Garden.")
					return true
				},
			})
		// Seasonal gates check Thieving; trees pick sq'irk.
		for _, season := range sorceressSeasons196 {
			season := season
			api.OnObjectClick([]int{season.gateID}, 1,
				func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillThieving) < season.level {
						p.SendMessage(fmt.Sprintf(
							"You need a Thieving level of %d to enter this garden.",
							season.level))
						return true
					}
					loc := p.Location()
					loc.Y++
					p.SetLocation(loc)
					return true
				})
			api.OnObjectClick([]int{season.treeID}, 1,
				func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if skillLevel194(p, game.SkillThieving) < season.level {
						p.SendMessage(fmt.Sprintf(
							"You need a Thieving level of %d to pick fruit from this garden.",
							season.level))
						return true
					}
					give194(p, season.fruitID, 1)
					addXP194(p, game.SkillThieving, season.thievingXP)
					addXP194(p, game.SkillFarming, season.farmingXP)
					api.EmitCustomEvent("sorceress-garden:picked",
						map[string]any{"player": p, "season": season.name})
					return true
				})
		}
		// The fountain returns you to Al Kharid.
		api.OnObjectClick([]int{12941}, 1,
			func(event *plugins.ObjectInteractionEvent) bool {
				event.Player.SetLocation(game.Location{X: 3321, Y: 3141, Z: 0})
				event.Player.SendMessage("You drink from the fountain and return.")
				return true
			})
		// House shelves hide beer glasses.
		api.OnObjectInteractionNamed("Shelves",
			map[string]plugins.ObjectInteractionHandler{
				"Search": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if p.Inventory() != nil && p.Inventory().GetFreeSlots() < 1 {
						p.SendMessage("You don't have enough inventory space.")
						return true
					}
					give194(p, 1919, 1) // beer glass
					p.SendMessage("... and among the strange paraphernalia, " +
						"you find an empty beer glass.")
					return true
				},
			})
		// Brewing: fruit + pestle and mortar + beer glass,
		// two fruit per glass of juice (upstream Juice unit).
		api.OnItemOnItem(func(event *plugins.PluginItemOnItemEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			for _, season := range sorceressSeasons196 {
				if event.UsedItemID != season.fruitID && event.UsedWithItemID != season.fruitID {
					continue
				}
				if held194(p, season.fruitID) < 2 {
					p.SendMessage("I think I should wait until I have enough " +
						"fruit to make a full glass.")
					event.Handled = true
					return
				}
				if held194(p, 1919) < 1 || held194(p, 233) < 1 {
					p.SendMessage("You need a beer glass and a pestle and mortar.")
					event.Handled = true
					return
				}
				take194(p, season.fruitID, 2)
				take194(p, 1919, 1)
				give194(p, season.juiceID, 1)
				addXP194(p, game.SkillCooking, 5)
				event.Handled = true
				return
			}
		}, nil)
		// Osman/Selim buy the juice for Thieving/Farming XP.
		handIn := func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			for _, season := range sorceressSeasons196 {
				if event.ItemID != season.juiceID {
					continue
				}
				take194(p, season.juiceID, 1)
				addXP194(p, game.SkillThieving, season.handInThief)
				addXP194(p, game.SkillFarming, season.handInFarm)
				p.SetAttribute("sorceress-garden:juice-handed-in",
					attrInt194(p, "sorceress-garden:juice-handed-in")+1)
				api.EmitCustomEvent("sorceress-garden:juice-handed-in",
					map[string]any{"player": p, "season": season.name})
				event.Handled = true
				return
			}
		}
		api.OnItemOnNpc(handIn, nil)
	},
}

// --- FishingTrawler -------------------------------------------------------

// trawlerPoints196: contribution points per action
// (upstream points table), capped at 255.
var trawlerPoints196 = map[string]int{
	"bail": 2, "patch": 5, "net": 7, "chop": 10, "rail": 10,
}

func trawlerAddPoints196(p *game.Player, action string) int {
	points := attrInt194(p, "fishing-trawler:points") + trawlerPoints196[action]
	if points > 255 {
		points = 255
	}
	p.SetAttribute("fishing-trawler:points", points)
	return points
}

// trawlerCatch196 picks a fish tier for a Fishing level
// (upstream fish table, highest catchable first).
func trawlerCatch196(level int, roll float64) (gameval string, xp int) {
	tiers := []struct {
		gameval string
		level   int
		xp      int
	}{
		{"raw_mantaray", 81, 69}, {"raw_seaturtle", 79, 57},
		{"raw_shark", 76, 66}, {"raw_swordfish", 50, 60},
		{"raw_lobster", 40, 54}, {"raw_tuna", 35, 48},
		{"raw_sardine", 15, 0}, {"raw_shrimp", 15, 0},
	}
	for _, tier := range tiers {
		if level >= tier.level && roll < 0.66 {
			return tier.gameval, tier.xp
		}
		roll = roll*1.7 - 0.4 // fall through to the next tier
		if roll < 0 {
			roll = -roll
		}
	}
	return "raw_shrimp", 0
}

var FishingTrawlerPlugin = plugins.Plugin{
	Name:        "FishingTrawler",
	Description: "Adds Fishing Trawler: the boat from Port Khazard, leaks, net and Kraken at sea, the wreck and the catch in the dock's net.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("FishingTrawler", api)
		// Phase 232: ::trawler scoreboard + query, and
		// logout ends the voyage (batch232.go).
		registerFishingTrawler232(api)
		api.PersistAttribute("fishing-trawler:reward", 0)
		api.PersistAttribute("fishing-trawler:points", 0)
		api.PersistAttribute("fishing-trawler:at-sea", false)
		// Murphy sails the trawler; the gangplank boards.
		api.OnNpcInteraction("Murphy",
			map[string]plugins.NpcInteractionHandler{
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					prompt194("FishingTrawler", p, "Murphy",
						"Sail on the Fishing Trawler", func() {
							p.SetAttribute("fishing-trawler:at-sea", true)
							p.SetAttribute("fishing-trawler:points", 0)
							p.SetLocation(game.Location{X: 1887, Y: 4825, Z: 1})
							p.SendMessage("The trawler sets sail. Patch leaks, bail water, mind the net!")
						},
						"Stay ashore", func() {})
					return true
				},
			})
		// Sea actions earn contribution points (core loop).
		seaAction := func(action, message string) plugins.ObjectInteractionHandler {
			return func(event *plugins.ObjectInteractionEvent) bool {
				p := event.Player
				if !attrBool194(p, "fishing-trawler:at-sea") {
					return false
				}
				points := trawlerAddPoints196(p, action)
				p.SendMessage(fmt.Sprintf("%s (contribution: %d)", message, points))
				return true
			}
		}
		api.OnObjectInteractionNamed("Leak", map[string]plugins.ObjectInteractionHandler{
			"Patch": seaAction("patch", "You patch the leak with swamp paste."),
		})
		api.OnObjectInteractionNamed("Fishing net", map[string]plugins.ObjectInteractionHandler{
			"Repair": seaAction("net", "You repair the fishing net."),
		})
		api.OnObjectInteractionNamed("Kraken tentacle", map[string]plugins.ObjectInteractionHandler{
			"Chop": seaAction("chop", "You chop at the Kraken's tentacle."),
		})
		api.OnObjectInteractionNamed("Ship rail", map[string]plugins.ObjectInteractionHandler{
			"Repair": seaAction("rail", "You repair the ship rail."),
		})
		// Returning to port banks the reward if the crew
		// contributed enough (50+ points, upstream minimum).
		api.OnObjectInteractionNamed("Gangplank",
			map[string]plugins.ObjectInteractionHandler{
				"Cross": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					if attrBool194(p, "fishing-trawler:at-sea") {
						points := attrInt194(p, "fishing-trawler:points")
						p.SetAttribute("fishing-trawler:at-sea", false)
						if points >= 50 {
							p.SetAttribute("fishing-trawler:reward", points)
							p.SendMessage("Your catch waits in the net on the dock.")
						} else {
							p.SendMessage("You didn't contribute enough for a share of the catch.")
						}
						p.SetLocation(game.Location{X: 2675, Y: 3170, Z: 0})
						return true
					}
					p.SetLocation(game.Location{X: 2665, Y: 3170, Z: 1})
					return true
				},
			})
		// The dock net pays the catch out.
		api.OnObjectInteractionNamed("Net",
			map[string]plugins.ObjectInteractionHandler{
				"Inspect": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					reward := attrInt194(p, "fishing-trawler:reward")
					if reward <= 0 {
						p.SendMessage("The net is empty.")
						return true
					}
					p.SetAttribute("fishing-trawler:reward", 0)
					level := skillLevel194(p, game.SkillFishing)
					fish := 5 + reward/25
					// Phase 212: aggregate the award; the
					// Ardougne diary reads the whole catch
					// as fish: [{itemId, amount}] once.
					caught := map[int]int{}
					for i := 0; i < fish; i++ {
						gameval, xp := trawlerCatch196(level, randFloat196())
						if cacheDefs != nil {
							if id, ok, err := cacheDefs.GetObjId(gameval); err == nil && ok {
								give194(p, id, 1)
								caught[id]++
							}
						}
						if xp > 0 {
							addXP194(p, game.SkillFishing, xp)
						}
					}
					trawlerAward212(api, p, caught)
					// Angler outfit piece chance (1/12 upstream).
					if randFloat196() < 1.0/12.0 && cacheDefs != nil {
						pieces := []string{"trawler_reward_hat", "trawler_reward_top",
							"trawler_reward_legs", "trawler_reward_boots"}
						piece := pieces[int(randFloat196()*4)%4]
						if id, ok, err := cacheDefs.GetObjId(piece); err == nil && ok {
							give194(p, id, 1)
							api.EmitCustomEvent("collection-log:obtain",
								map[string]any{"player": p, "itemId": id})
						}
					}
					api.EmitCustomEvent("fishing-trawler:completed",
						map[string]any{"player": p, "points": reward})
					p.SendMessage("You collect your catch from the net.")
					return true
				},
			})
	},
}

// --- NpcDialogues ---------------------------------------------------------

var NpcDialoguesPlugin = plugins.Plugin{
	Name:        "NpcDialogues",
	Description: "Plays Talk-to dialogue transcripts for NPCs from the generated dialogue data, with hooks so quests can alter lines, choices and conditions.",
	Register: func(api *plugins.Api) {
		instance.remember("NpcDialogues", api)
		// The any-NPC list runs last (specific Talk-to hooks
		// win first): play the NPC's transcript through the
		// dialogue playback seam, else the placeholder line.
		api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				p := event.Player
				if p == nil {
					return false
				}
				req := &game.StartNamedRequest{
					Player: p, NPC: event.NPC, NPCID: event.NpcID,
					HasNPCID: true, DefinitionName: event.DefinitionName,
					DefinitionID: event.NpcID,
				}
				api.EmitCustomEvent("npc-dialogue:start", req)
				if !req.Handled {
					p.SendMessage("Sorry, i've nothing interesting to talk about yet")
				}
				return true
			},
		})
	},
}

// --- PvpMode --------------------------------------------------------------

// presetNames196 are the built-in preset rows (chatbox core
// of the presets interface; custom presets persist by name).
var presetNames196 = []string{
	"Max melee", "Max ranged", "Max magic", "Pure", "Zerker",
	"Tank", "Void", "Brid", "NH", "Tribrid",
}

var pvpPresetsMu196 sync.Mutex

func openPresets196(p *game.Player) bool {
	if p == nil {
		return false
	}
	pairs := []any{}
	for _, name := range presetNames196 {
		name := name
		pairs = append(pairs, name, func() {
			p.SetAttribute("pvp:current-preset", name)
			p.SendMessage("Preset loaded: " + name + ".")
		})
	}
	pairs = append(pairs, "Cancel", func() {})
	return prompt194("PvpMode", p, "Presets", pairs...)
}

var PvpModePlugin = plugins.Plugin{
	Name:        "PvpMode",
	Description: "Adds the ::presets and ::kits commands, opens presets after a PvP death, and lets accounts that may use presets have their prayers without the unlock quests.",
	Register: func(api *plugins.Api) {
		instance.remember("PvpMode", api)
		api.PersistAttribute("pvp:current-preset", "")
		api.PersistAttribute("pvp:open-presets-on-death", true)
		api.PersistAttribute("pvp:custom-presets", []any{})
		open := func(event *game.CommandEvent) bool {
			if event == nil {
				return false
			}
			return openPresets196(event.Player)
		}
		api.RegisterCommand("presets", open, 0, "Open the presets interface")
		api.RegisterCommand("kits", open, 0, "Open the presets interface")
		api.OnCustomEvent("presets:open", func(payload any) {
			openPresets196(payloadPlayer196(payload))
		})
		// Presets assume unlocked prayers (upstream bypass).
		api.OnCustomEvent("prayer:unlocks-bypass", func(payload any) {
			if req, _ := payload.(map[string]any); req != nil {
				if p := payloadPlayer196(payload); p != nil && !p.IsPlayerBot() {
					req["bypass"] = true
				}
			}
		})
		// Reopen presets after a PvP death at respawn.
		api.OnPlayerDefeated(func(event *plugins.PlayerDefeatedEvent) {
			if event == nil || event.Victim == nil || event.Killer == nil {
				return
			}
			p := event.Victim
			if attrBool194(p, "pvp:open-presets-on-death") {
				p.SendMessage("Type ::presets to reload your kit.")
			}
		})
	},
}
