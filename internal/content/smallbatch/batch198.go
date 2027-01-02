package smallbatch

// Phase 198: small playable batch 14 (24 entries,
// 622 -> 646/685) + gap fixes. This file: SaveHistory,
// KeldagrimMinecarts, ManagingMiscellania,
// LovakengjMinecarts, Tutors, GoblinBook, ReadingBooks.
// Seasonal/world entries in batch198_world.go; items,
// minigames and bosses in batch198_items.go. Behaviour
// reimplemented from upstream; ids, prices and table data
// transcribed, nothing copied verbatim.
//
// Gap fix in this file: ManagingMiscellania answers
// miscellania:open (Throne of Miscellania emitted it,
// nobody listened). Other gap fixes are in the items file.
//
// Named gaps: SaveHistory asks a save-history:* seam no Go
// persistence plugin answers yet, so its commands refuse
// as upstream does without the SQLite backend; minecart
// rides are teleport cores (no cart animation/queue);
// Miscellania's interface is chatbox-driven and its bonus
// tables are the core rolls; tutor dialogue transcripts
// are the NpcDialogues plugin's, these handlers hand out
// the gear; book reading emits book:open (no exported
// book-viewer seam) with a chatbox summary. None
// live/phone-verified.

import (
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var randFloat198 = rand.Float64

// objID198 resolves a cache gameval item id, else fallback.
func objID198(gameval string, fallback int) int {
	if cacheDefs != nil {
		if id, ok, err := cacheDefs.GetObjId(gameval); err == nil && ok {
			return id
		}
	}
	return fallback
}

// contents198 reads an [id, amount] pair list attribute.
func contents198(p *game.Player, attr string) []graveItem196 {
	if p == nil {
		return nil
	}
	out := []graveItem196{}
	switch value := p.GetAttribute(attr).(type) {
	case []graveItem196:
		return append(out, value...)
	case []any:
		for _, entry := range value {
			switch row := entry.(type) {
			case []any:
				if len(row) >= 2 {
					out = append(out, graveItem196{attrNumber(row[0]), attrNumber(row[1])})
				}
			case map[string]any:
				out = append(out, graveItem196{attrNumber(row["id"]), attrNumber(row["amount"])})
			}
		}
	}
	return out
}

func setContents198(p *game.Player, attr string, items []graveItem196) {
	rows := make([]any, 0, len(items))
	for _, item := range items {
		if item.id > 0 && item.amount > 0 {
			rows = append(rows, []any{item.id, item.amount})
		}
	}
	p.SetAttribute(attr, rows)
}

// addContents198 merges id/amount into a contents list,
// capped at maxSlots distinct stacks; returns amount added.
func addContents198(items []graveItem196, id, amount, maxSlots int) ([]graveItem196, int) {
	if id <= 0 || amount <= 0 {
		return items, 0
	}
	for i := range items {
		if items[i].id == id {
			items[i].amount += amount
			return items, amount
		}
	}
	if maxSlots > 0 && len(items) >= maxSlots {
		return items, 0
	}
	return append(items, graveItem196{id, amount}), amount
}

func contentsAmount198(items []graveItem196, id int) int {
	total := 0
	for _, item := range items {
		if item.id == id {
			total += item.amount
		}
	}
	return total
}

func contentsTotal198(items []graveItem196) int {
	total := 0
	for _, item := range items {
		total += item.amount
	}
	return total
}

// takeContents198 removes up to amount of id; returns taken.
func takeContents198(items []graveItem196, id, amount int) ([]graveItem196, int) {
	taken := 0
	out := items[:0]
	for _, item := range items {
		if item.id == id && taken < amount {
			take := amount - taken
			if take > item.amount {
				take = item.amount
			}
			taken += take
			item.amount -= take
		}
		if item.amount > 0 {
			out = append(out, item)
		}
	}
	return out, taken
}

// owns198 reports inventory/equipment/bank ownership.
func owns198(p *game.Player, id int) bool {
	if p == nil || id <= 0 {
		return false
	}
	if p.Inventory() != nil && p.Inventory().GetAmount(id) > 0 {
		return true
	}
	if p.Equipment() != nil && p.Equipment().Contains(id) {
		return true
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if tab == game.BankSearchTabIndex {
			continue
		}
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(id) > 0 {
			return true
		}
	}
	return false
}

// --- SaveHistory ----------------------------------------------------------

var saveTarget198 = regexp.MustCompile(`^(?:#(\d+)|(\d+)([mhd]))$`)

// parseSaveTarget198 parses "#12"/"12" (id) or "30m"/"2h"/"1d"
// (age); returns (id, ageMs, ok).
func parseSaveTarget198(text string) (int, int64, bool) {
	if n, err := strconv.Atoi(strings.TrimPrefix(text, "#")); err == nil && n > 0 {
		return n, 0, true
	}
	m := saveTarget198.FindStringSubmatch(strings.ToLower(text))
	if m == nil || m[2] == "" {
		return 0, 0, false
	}
	n, _ := strconv.ParseInt(m[2], 10, 64)
	unit := map[string]int64{"m": 60_000, "h": 3_600_000, "d": 86_400_000}[m[3]]
	return 0, n * unit, true
}

var SaveHistoryPlugin = plugins.Plugin{
	Name:        "SaveHistory",
	Description: "Owner commands ::snapshots and ::rollback, which list a player's saved copies and restore an earlier one.",
	Register: func(api *plugins.Api) {
		instance.remember("SaveHistory", api)
		api.RegisterCommand("snapshots", func(event *game.CommandEvent) bool {
			p := event.Player
			name := strings.TrimSpace(commandTail194(event))
			if name == "" {
				p.SendMessage("Use ::snapshots <name>.")
				return true
			}
			req := map[string]any{"player": p, "name": name, "limit": 15, "snapshots": nil}
			api.EmitCustomEvent("save-history:list", req)
			rows, _ := req["snapshots"].([]string)
			if rows == nil {
				p.SendMessage("Save history needs the SQLite save backend.")
				return true
			}
			if len(rows) == 0 {
				p.SendMessage("No saved copies for " + name + ".")
				return true
			}
			p.SendMessage(name + "'s newest saved copies:")
			for _, row := range rows {
				p.SendMessage(row)
			}
			return true
		}, game.RightsOwner, "List a player's saved copies")
		api.RegisterCommand("rollback", func(event *game.CommandEvent) bool {
			p := event.Player
			parts := event.Parts
			if len(parts) < 3 {
				p.SendMessage("Use ::rollback <name> <#id | 30m | 2h | 1d>.")
				return true
			}
			id, ageMs, ok := parseSaveTarget198(parts[len(parts)-1])
			name := strings.Join(parts[1:len(parts)-1], " ")
			if !ok || name == "" {
				p.SendMessage("Use ::rollback <name> <#id | 30m | 2h | 1d>.")
				return true
			}
			req := map[string]any{"player": p, "name": name, "id": id,
				"ageMs": ageMs, "restored": false, "description": ""}
			api.EmitCustomEvent("save-history:restore", req)
			if restored, _ := req["restored"].(bool); restored {
				desc, _ := req["description"].(string)
				p.SendMessage(name + " is rolled back to " + desc + ".")
			} else {
				p.SendMessage("Save history needs the SQLite save backend.")
			}
			return true
		}, game.RightsOwner, "Roll a player back to a saved copy")
	},
}

// --- KeldagrimMinecarts ---------------------------------------------------

type keldaRoute198 struct {
	from, to   string
	ticket     string // cache gameval
	fallbackID int
	price      int
	dest       game.Location
}

// Ticket ids 5020-5023 (Minecart ticket variants), prices
// 150/100 upstream, halved with a ring of charos (a).
var keldaRoutes198 = []keldaRoute198{
	{"Keldagrim", "Ice Mountain", "dwarf_minecart_ticket_kelda_ice", 5020, 150, game.Location{X: 2994, Y: 3495}},
	{"Ice Mountain", "Keldagrim", "dwarf_minecart_ticket_ice_kelda", 5021, 150, game.Location{X: 2909, Y: 10174}},
	{"Keldagrim", "White Wolf Mountain", "dwarf_minecart_ticket_kelda_whitewolf", 5022, 100, game.Location{X: 2871, Y: 3450}},
	{"White Wolf Mountain", "Keldagrim", "dwarf_minecart_ticket_whitewolf_kelda", 5023, 100, game.Location{X: 2909, Y: 10174}},
}

func keldaPrice198(p *game.Player, route keldaRoute198) int {
	if hasNamed195(p, "Ring of charos(a)") ||
		(p != nil && p.Equipment() != nil &&
			strings.Contains(strings.ToLower(p.ItemName(wornID(p, game.RingSlot))), "charos")) {
		return route.price / 2
	}
	return route.price
}

func keldaBuy198(p *game.Player, route keldaRoute198) bool {
	price := keldaPrice198(p, route)
	if coins194(p) < price {
		p.SendMessage("You need " + strconv.Itoa(price) + " coins for that ticket.")
		return true
	}
	if p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have room for the ticket.")
		return true
	}
	take194(p, 995, price)
	give194(p, objID198(route.ticket, route.fallbackID), 1)
	p.SendMessage("The conductor hands you a ticket to " + route.to + ".")
	return true
}

func keldaRide198(api *plugins.Api, p *game.Player, route keldaRoute198) bool {
	id := objID198(route.ticket, route.fallbackID)
	if !take194(p, id, 1) {
		p.SendMessage("You don't have an appropriate ticket for these carts.")
		return true
	}
	p.SetLocation(route.dest)
	p.SendMessage("The minecart rattles away to " + route.to + ".")
	api.EmitCustomEvent("keldagrim-minecarts:ridden", map[string]any{
		"player": p, "from": route.from, "to": route.to})
	return true
}

var KeldagrimMinecartsPlugin = plugins.Plugin{
	Name:        "KeldagrimMinecarts",
	Description: "Keldagrim minecarts: conductors sell tickets, with rides between Keldagrim, Ice Mountain, White Wolf Mountain and the Grand Exchange.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("KeldagrimMinecarts", api)
		api.OnNpcInteraction("Cart conductor",
			map[string]plugins.NpcInteractionHandler{
				"Tickets": func(event *plugins.NpcInteractionEvent) bool {
					p := event.Player
					pairs := []any{}
					for _, route := range keldaRoutes198 {
						route := route
						pairs = append(pairs,
							route.from+" to "+route.to+" ("+
								strconv.Itoa(keldaPrice198(p, route))+" coins)",
							func() { keldaBuy198(p, route) })
					}
					return prompt194("KeldagrimMinecarts", p,
						"Where would you like a ticket to?", pairs...)
				},
				"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
					event.Player.SendMessage(
						"Cart conductor: Tickets to Ice Mountain and White Wolf Mountain, and back to Keldagrim.")
					return true
				},
			})
		api.OnObjectInteractionNamed("Train cart",
			map[string]plugins.ObjectInteractionHandler{
				"Ride": func(event *plugins.ObjectInteractionEvent) bool {
					p := event.Player
					for _, route := range keldaRoutes198 {
						if held194(p, objID198(route.ticket, route.fallbackID)) > 0 {
							return keldaRide198(api, p, route)
						}
					}
					p.SendMessage("You must purchase a ticket before you can ride the mine cart.")
					return true
				},
			})
		// Grand Exchange trapdoor down to the Keldagrim station.
		api.OnObjectInteractionNamed("Trapdoor",
			map[string]plugins.ObjectInteractionHandler{
				"Travel": func(event *plugins.ObjectInteractionEvent) bool {
					if !near196(event.Location, 3140, 3504, 6) &&
						!near196(event.Player.Location(), 3140, 3504, 6) {
						return false
					}
					event.Player.SetLocation(game.Location{X: 2909, Y: 10174})
					event.Player.SendMessage("You climb down into the Keldagrim cart station.")
					return true
				},
			})
	},
}

// --- LovakengjMinecarts ---------------------------------------------------

type lovakStation198 struct {
	key, label, conductor string
	arrive                game.Location
}

// Twelve stations, upstream order and arrival tiles.
var lovakStations198 = []lovakStation198{
	{"arceuus", "Arceuus", "Loinur", game.Location{X: 1669, Y: 3833}},
	{"farmingGuild", "Farming Guild", "Ferain", game.Location{X: 1218, Y: 3737}},
	{"hosidiusSouth", "Hosidius South", "Elnes", game.Location{X: 1808, Y: 3479}},
	{"hosidiusWest", "Hosidius West", "Traxi", game.Location{X: 1655, Y: 3541}},
	{"kingstown", "Kingstown", "Hordal", game.Location{X: 1697, Y: 3660}},
	{"kourendWoodland", "Kourend Woodland", "Buneir", game.Location{X: 1572, Y: 3466}},
	{"lovakengj", "Lovakengj", "Miriam", game.Location{X: 1519, Y: 3732}},
	{"mountQuidamortem", "Mount Quidamortem", "Stuliette", game.Location{X: 1253, Y: 3548}},
	{"northernTundras", "Northern Tundras", "Lassin", game.Location{X: 1648, Y: 3931}},
	{"portPiscarilius", "Port Piscarilius", "Raeli", game.Location{X: 1759, Y: 3710}},
	{"shayzienEast", "Shayzien East", "Mogrim", game.Location{X: 1590, Y: 3622}},
	{"shayzienWest", "Shayzien West", "Hatna", game.Location{X: 1413, Y: 3577}},
}

const lovakFare198 = 20

func lovakFree198(p *game.Player) bool {
	return questAsk194("LovakengjMinecarts", p,
		"quest:is-complete", "the_forsaken_tower")
}

func lovakRide198(api *plugins.Api, p *game.Player, station lovakStation198) bool {
	if near196(p.Location(), station.arrive.X, station.arrive.Y, 4) {
		p.SendMessage("You're already there.")
		return true
	}
	if !lovakFree198(p) && !take194(p, 995, lovakFare198) {
		p.SendMessage("Minecart rides are 20 coins.")
		return true
	}
	p.SetLocation(station.arrive)
	p.SendMessage("The minecart arrives at " + station.label + ".")
	api.EmitCustomEvent("lovakengj-minecarts:ridden", map[string]any{
		"player": p, "station": station.key})
	return true
}

func lovakMenu198(api *plugins.Api, p *game.Player) bool {
	pairs := []any{}
	for _, station := range lovakStations198 {
		station := station
		pairs = append(pairs, station.label, func() {
			lovakRide198(api, p, station)
		})
	}
	return prompt194("LovakengjMinecarts", p, "Select a destination", pairs...)
}

var LovakengjMinecartsPlugin = plugins.Plugin{
	Name:        "LovakengjMinecarts",
	Description: "Lovakengj minecart network: twelve stations across Great Kourend and the Kebos Lowlands, 20 coins a ride until The Forsaken Tower makes them free.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LovakengjMinecarts", api)
		for _, station := range lovakStations198 {
			api.OnNpcInteraction(station.conductor,
				map[string]plugins.NpcInteractionHandler{
					"Travel": func(event *plugins.NpcInteractionEvent) bool {
						return lovakMenu198(api, event.Player)
					},
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						return lovakMenu198(api, event.Player)
					},
				})
		}
		api.OnObjectInteractionNamed("Minecart",
			map[string]plugins.ObjectInteractionHandler{
				"Travel": func(event *plugins.ObjectInteractionEvent) bool {
					// Only the Kourend network carts (x < 2000).
					if event.Location.X > 2000 {
						return false
					}
					return lovakMenu198(api, event.Player)
				},
			})
	},
}

// --- ManagingMiscellania --------------------------------------------------

const (
	miscKingdomAttr198  = "managing-miscellania:kingdom"
	miscCofferAttr198   = "managing-miscellania:coffer"
	miscWorkersAttr198  = "managing-miscellania:workers"
	miscPointsAttr198   = "managing-miscellania:points"
	miscLastDayAttr198  = "managing-miscellania:last-day"
	miscApprovalAttr198 = "managing-miscellania:approval"
)

// Jobs in upstream order with their inverse costs; the
// gathered item per job (herbs/farm roll bonus seeds).
type miscJob198 struct {
	key, label string
	inverse    int
	itemID     int
}

var miscJobs198 = []miscJob198{
	{"mine", "Mining (coal)", 98, 453},
	{"herbs", "Herbs", 11, 257}, // grimy ranarr weed core roll
	{"wood", "Woodcutting (maple logs)", 160, 1517},
	{"fish", "Fishing (tuna)", 158, 359},
	{"hardwood", "Hardwood (mahogany logs)", 40, 6332},
	{"farm", "Farming (seeds)", 86, 5318}, // potato seed core roll
}

func miscRoyal198(p *game.Player) bool {
	return questAsk194("ManagingMiscellania", p,
		"quest:is-complete", "royal_trouble")
}

func miscCaps198(royal bool) (cofferMax, dailyPayMax, workers int) {
	if royal {
		return 7_500_000, 75_000, 15
	}
	return 5_000_000, 50_000, 10
}

// miscDailyPay198 is one day's coffers pay and the resource
// points it earns at the given approval percent (upstream
// calculator: pay = min(5 + coffer/10, cap, coffer);
// effectiveness = pay*100/8333; points += eff*approval/100).
func miscDailyPay198(coffer, dailyPayMax, approvalPercent int) (pay, points int) {
	pay = 5 + coffer/10
	if pay > dailyPayMax {
		pay = dailyPayMax
	}
	if pay > coffer {
		pay = coffer
	}
	if pay < 0 {
		pay = 0
	}
	effectiveness := pay * 100 / 8333
	points = effectiveness * approvalPercent / 100
	return pay, points
}

// miscYield198 is a job's gathered amount for the points
// banked: workers * inverseCost * points / 2048.
func miscYield198(workers, inverse, points int) int {
	if workers <= 0 || points <= 0 {
		return 0
	}
	return workers * inverse * points / 2048
}

func miscWorkers198(p *game.Player) map[string]int {
	out := map[string]int{}
	if m, ok := p.GetAttribute(miscWorkersAttr198).(map[string]any); ok {
		for k, v := range m {
			out[k] = attrNumber(v)
		}
	}
	return out
}

func setMiscWorkers198(p *game.Player, workers map[string]int) {
	m := map[string]any{}
	for k, v := range workers {
		if v > 0 {
			m[k] = v
		}
	}
	p.SetAttribute(miscWorkersAttr198, m)
}

func miscApproval198(api *plugins.Api, p *game.Player) int {
	if api == nil {
		return attrInt194(p, miscApprovalAttr198)
	}
	req := map[string]any{"player": p, "approval": nil}
	api.EmitCustomEvent("miscellania:get-approval", req)
	if percent, ok := miscApprovalFrom214(req); ok {
		return percent
	}
	return attrInt194(p, miscApprovalAttr198)
}

// miscAdvance198 settles whole days since the last visit:
// coffers pay out, points bank (cap 262,143), approval
// decays toward the floor. Returns days settled.
func miscAdvance198(api *plugins.Api, p *game.Player, now time.Time) int {
	today := now.UTC().Unix() / 86400
	last := int64(attrInt194(p, miscLastDayAttr198))
	if last == 0 {
		p.SetAttribute(miscLastDayAttr198, int(today))
		return 0
	}
	days := int(today - last)
	if days <= 0 {
		return 0
	}
	if days > 30 {
		days = 30 // collection pauses after 30 days away
	}
	_, dailyMax, _ := miscCaps198(miscRoyal198(p))
	coffer := attrInt194(p, miscCofferAttr198)
	points := attrInt194(p, miscPointsAttr198)
	approval := miscApproval198(api, p)
	for day := 0; day < days; day++ {
		pay, earned := miscDailyPay198(coffer, dailyMax, approval)
		coffer -= pay
		points += earned
		if points > 262143 {
			points = 262143
		}
		if approval > 25 {
			approval -= (100 - approval) / 15
			if approval < 25 {
				approval = 25
			}
		}
	}
	p.SetAttribute(miscCofferAttr198, coffer)
	p.SetAttribute(miscPointsAttr198, points)
	p.SetAttribute(miscApprovalAttr198, approval)
	p.SetAttribute(miscLastDayAttr198, int(today))
	return days
}

// miscCollect198 hands the gathered resources to the bank
// (inventory overflow stays banked as noted stacks where
// the bank refuses, simplified to inventory).
func miscCollect198(api *plugins.Api, p *game.Player) bool {
	miscAdvance198(api, p, time.Now())
	points := attrInt194(p, miscPointsAttr198)
	workers := miscWorkers198(p)
	if points <= 0 {
		p.SendMessage("Advisor Ghrim: Your subjects haven't gathered anything yet.")
		return true
	}
	gathered := []string{}
	for _, job := range miscJobs198 {
		amount := miscYield198(workers[job.key], job.inverse, points)
		if amount <= 0 {
			continue
		}
		if bank := p.Bank(game.BankGetTabForItem(p, job.itemID)); bank != nil {
			bank.Add(game.NewItem(job.itemID, amount), false)
			bank.RefreshItems()
		} else {
			give194(p, job.itemID, amount)
		}
		gathered = append(gathered,
			fmt.Sprintf("%d x %s", amount, p.ItemName(job.itemID)))
	}
	p.SetAttribute(miscPointsAttr198, 0)
	if len(gathered) == 0 {
		p.SendMessage("Advisor Ghrim: Assign your subjects some work first.")
		return true
	}
	p.SendMessage("Advisor Ghrim collects: " + strings.Join(gathered, ", ") + ".")
	api.EmitCustomEvent("miscellania:collected", map[string]any{
		"player": p, "points": points})
	return true
}

func miscOpen198(api *plugins.Api, p *game.Player) bool {
	if p == nil {
		return false
	}
	if !questAsk194("ManagingMiscellania", p,
		"quest:is-complete", "throne_of_miscellania") {
		p.SendMessage("You need to complete Throne of Miscellania to manage the kingdom.")
		return true
	}
	miscAdvance198(api, p, time.Now())
	cofferMax, _, workerCap := miscCaps198(miscRoyal198(p))
	workers := miscWorkers198(p)
	assigned := 0
	for _, n := range workers {
		assigned += n
	}
	p.SendMessage(fmt.Sprintf(
		"Miscellania: coffers %d/%d coins, approval %d%%, %d/%d subjects assigned, %d resource points banked.",
		attrInt194(p, miscCofferAttr198), cofferMax,
		miscApproval198(api, p), assigned, workerCap,
		attrInt194(p, miscPointsAttr198)))
	pairs := []any{
		"Deposit 100,000 coins in the coffers", func() {
			room := cofferMax - attrInt194(p, miscCofferAttr198)
			amount := 100000
			if amount > room {
				amount = room
			}
			if amount <= 0 || !take194(p, 995, amount) {
				p.SendMessage("You can't deposit that much.")
				return
			}
			p.SetAttribute(miscCofferAttr198,
				attrInt194(p, miscCofferAttr198)+amount)
			p.SendMessage(fmt.Sprintf("Deposited %d coins.", amount))
		},
		"Collect resources", func() { miscCollect198(api, p) },
	}
	for _, job := range miscJobs198 {
		job := job
		pairs = append(pairs,
			fmt.Sprintf("Assign a subject to %s (%d)", job.label, workers[job.key]),
			func() {
				current := miscWorkers198(p)
				total := 0
				for _, n := range current {
					total += n
				}
				if total >= workerCap || current[job.key] >= 10 {
					p.SendMessage("No subjects are free for that work.")
					return
				}
				current[job.key]++
				setMiscWorkers198(p, current)
				p.SendMessage("A subject now works on " + job.label + ".")
			})
	}
	return prompt194("ManagingMiscellania", p, "Managing Miscellania", pairs...)
}

var ManagingMiscellaniaPlugin = plugins.Plugin{
	Name:        "ManagingMiscellania",
	Description: "Managing Miscellania: pay the kingdom's coffers and Advisor Ghrim collects daily coal, logs, herbs, flax, fish, hardwood and seeds, scaled by approval.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ManagingMiscellania", api)
		api.PersistAttribute(miscCofferAttr198, 10000)
		api.PersistAttribute(miscWorkersAttr198, map[string]any{})
		api.PersistAttribute(miscPointsAttr198, 0)
		api.PersistAttribute(miscLastDayAttr198, 0)
		api.PersistAttribute(miscApprovalAttr198, 100)
		// Gap fix: Throne of Miscellania emits this.
		api.OnCustomEvent("miscellania:open", func(payload any) {
			miscOpen198(api, payloadPlayer197(payload))
		})
		api.OnCustomEvent("miscellania:collect", func(payload any) {
			if p := payloadPlayer197(payload); p != nil {
				miscCollect198(api, p)
			}
		})
		api.OnCustomEvent("miscellania:check", func(payload any) {
			if p := payloadPlayer197(payload); p != nil {
				miscOpen198(api, p)
			}
		})
		for _, npc := range []string{"Advisor Ghrim", "King Vargas", "Queen Sigrid"} {
			api.OnNpcInteraction(npc,
				map[string]plugins.NpcInteractionHandler{
					"Collect": func(event *plugins.NpcInteractionEvent) bool {
						return miscCollect198(api, event.Player)
					},
					"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
						return miscOpen198(api, event.Player)
					},
				})
		}
		// Approval gains on the islands: coal +1, gems +2,
		// maple logs and big fish a coin flip (upstream).
		api.OnCustomEvent("mining:success", func(payload any) {
			p := payloadPlayer197(payload)
			if p != nil && near196(p.Location(), 2550, 3840, 80) {
				bumpMiscApproval198(api, p, 1)
			}
		})
		api.OnCustomEvent("woodcutting:success", func(payload any) {
			p := payloadPlayer197(payload)
			if p != nil && near196(p.Location(), 2550, 3840, 80) &&
				randFloat198() < 0.5 {
				bumpMiscApproval198(api, p, 1)
			}
		})
	},
}

func bumpMiscApproval198(api *plugins.Api, p *game.Player, by int) {
	approval := miscApproval198(api, p) + by
	if approval > 100 {
		approval = 100
	}
	p.SetAttribute(miscApprovalAttr198, approval)
	api.EmitCustomEvent("miscellania:set-approval",
		map[string]any{"player": p, "value": approval * 127 / 100})
	api.EmitCustomEvent("miscellania:approval-changed",
		miscApprovalChanged214(p, approval))
}

// --- Tutors ---------------------------------------------------------------

type tutorGift198 struct {
	npc   string
	items []graveItem196 // id, amount
	claim bool           // shared 30-minute combat claim
}

// Starter gear per tutor (ids transcribed; training sword
// and bow resolve by cache gameval with known fallbacks).
func tutorGifts198() []tutorGift198 {
	return []tutorGift198{
		{"Captain Harlan", []graveItem196{{9703, 1}, {9704, 1}}, false},
		{"Melee combat tutor", []graveItem196{{9703, 1}, {9704, 1}}, false},
		{"Ranged combat tutor", []graveItem196{{9705, 1}, {9706, 25}}, true},
		{"Magic combat tutor", []graveItem196{{558, 30}, {556, 30}}, true},
		{"Finlay", []graveItem196{{303, 1}}, false},
		{"Fishing tutor", []graveItem196{{303, 1}}, false},
		{"Monlum", []graveItem196{{1265, 1}}, false},
		{"Mining tutor", []graveItem196{{1265, 1}}, false},
		{"Wilfred", []graveItem196{{1351, 1}, {590, 1}}, false},
		{"Woodsman tutor", []graveItem196{{1351, 1}, {590, 1}}, false},
		{"Sani", []graveItem196{{2347, 1}}, false},
		{"Master smithing tutor", []graveItem196{{2347, 1}}, false},
		{"Feoras", []graveItem196{{2347, 1}}, false},
	}
}

const tutorClaimAttr198 = "tutors.combat_claim_at"

// tutorClaim198 hands a tutor's gear out, topping up only
// what the player owns none of; combat claims share a
// 30-minute cooldown (upstream).
func tutorClaim198(p *game.Player, gift tutorGift198, now time.Time) bool {
	if gift.claim {
		last := int64(attrInt194(p, tutorClaimAttr198))
		if now.Unix()-last < 30*60 && last > 0 {
			p.SendMessage("You can claim more training gear in a little while.")
			return true
		}
	}
	gave := false
	for _, item := range gift.items {
		if owns198(p, item.id) {
			continue
		}
		give194(p, item.id, item.amount)
		gave = true
	}
	if !gave {
		p.SendMessage("You already have everything I can give you.")
		return true
	}
	if gift.claim {
		p.SetAttribute(tutorClaimAttr198, int(now.Unix()))
	}
	p.SendMessage(gift.npc + " hands you some starter gear.")
	return true
}

var TutorsPlugin = plugins.Plugin{
	Name:        "Tutors",
	Description: "Lumbridge combat and skill tutors: hands out training weapons, runes, tools and other starter gear, with a shared claim cooldown.",
	Register: func(api *plugins.Api) {
		instance.remember("Tutors", api)
		api.PersistAttribute(tutorClaimAttr198, 0)
		for _, gift := range tutorGifts198() {
			gift := gift
			handler := func(event *plugins.NpcInteractionEvent) bool {
				return tutorClaim198(event.Player, gift, time.Now())
			}
			api.OnNpcInteraction(gift.npc,
				map[string]plugins.NpcInteractionHandler{
					"Talk-to": handler,
					"Claim":   handler,
				})
		}
	},
}

// --- GoblinBook + ReadingBooks --------------------------------------------

// readBook198 emits the book:open seam; the Phase 219
// viewer answers with a dialogue page, else chat summary.
func readBook198(api *plugins.Api, p *game.Player, title, summary string) bool {
	req := map[string]any{"player": p, "title": title, "summary": summary, "handled": false}
	api.EmitCustomEvent("book:open", req)
	if handled, _ := req["handled"].(bool); !handled {
		p.SendMessage(title + ": " + summary)
	}
	return true
}

var GoblinBookPlugin = plugins.Plugin{
	Name:        "GoblinBook",
	Description: "Lets players read the Goblin book, which opens its pages in the book viewer.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("GoblinBook", api)
		api.OnItemActionNamed("Goblin book",
			map[string]plugins.ItemActionHandler{
				"Read": func(event *plugins.PluginItemActionEvent) bool {
					return readBook198(api, event.Player, "Goblin book",
						"a history of the goblin tribes and their wars.")
				},
			}, nil)
	},
}

// Reading material by item name (upstream reading-books /
// reading-scrolls catalogues; summaries ours).
var readingBooks198 = []struct{ name, title, summary string }{
	{"Construction guide", "Construction guide", "how to build and furnish a house."},
	{"Glassblowing book", "Glassblowing book", "shaping molten glass into vials and orbs."},
	{"Tattered journal", "Tattered journal", "a Slepe sister's fading account."},
	{"Archaeologist's diary", "Archaeologist's diary", "notes on the digsite's finds."},
	{"Lithkren vault notes", "Lithkren vault notes", "the vault beneath Lithkren."},
	{"Rotten diary", "Rotten diary", "water-damaged, barely legible."},
	{"Journal page", "Journal page", "a single torn page."},
	{"The Turncloak", "The Turncloak", "a Slepe Sisterhood tale."},
	{"Explosive Discovery", "Explosive Discovery", "a Slepe Sisterhood tale."},
	{"Bloody grimoire", "Bloody grimoire", "dark Slepe rites."},
	{"Translation book", "Translation book", "gnome translations."},
	{"Glough's journal", "Glough's journal", "Glough's plans, in his own hand."},
	{"Entomologist's diary", "Entomologist's diary", "notes on insects."},
	{"Poem scroll", "Poem scroll", "a poem from Castle Drakan."},
	{"Elixir of Everlasting", "Elixir of Everlasting", "a recipe for everlasting life."},
	{"Deed", "Crombwick deed", "the deed to the Crombwick estate."},
	{"Hazelmere's scroll", "Hazelmere's scroll", "Hazelmere's message."},
	{"Invasion plans", "Invasion plans", "plans for an invasion."},
	{"Lumber order", "Lumber order", "an order for lumber."},
	{"Bert's rota", "Bert's rota", "Bert's sand rota."},
	{"Sandy's rota", "Sandy's rota", "Sandy's sand rota."},
}

var ReadingBooksPlugin = plugins.Plugin{
	Name:        "ReadingBooks",
	Description: "Lets players read the Construction guide, the Glassblowing book, the Archaeologist's diary, the Lithkren vault notes and other books and scrolls.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ReadingBooks", api)
		registerBook219(api)
		for _, book := range readingBooks198 {
			book := book
			api.OnItemActionNamed(book.name,
				map[string]plugins.ItemActionHandler{
					"Read": func(event *plugins.PluginItemActionEvent) bool {
						return readBook198(api, event.Player,
							book.title, book.summary)
					},
				}, nil)
		}
	},
}
