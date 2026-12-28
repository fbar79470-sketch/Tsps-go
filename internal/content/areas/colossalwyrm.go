package areas

import (
	"fmt"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ColossalWyrmAgility (272): termite marker spawn/scoop and
// Worm Tongue's Wares omnishop with graceful kit makeover.

const (
	wyrmMarkerAttr = "colossal-wyrm-agility:termite-marker"
	wyrmMarkerVB   = "varlamore_wyrm_agility_termite_obstacle"
	wyrmShop       = "wyrm_agility_rewards_shop"
	wyrmShopName   = "Worm Tongue's Wares"
	wyrmKitStock   = "wyrm_agility_rewards_shop_stock_3"
	termitesID     = 30038
	boneShardsID   = 29381
)

type wyrmMarker struct {
	tile     game.Location
	min, max int
}

var wyrmMarkers = map[int]wyrmMarker{
	1:  {game.Location{X: 1655, Y: 2918, Z: 1}, 11, 14},
	2:  {game.Location{X: 1649, Y: 2910, Z: 1}, 11, 14},
	3:  {game.Location{X: 1635, Y: 2910, Z: 1}, 11, 14},
	4:  {game.Location{X: 1627, Y: 2914, Z: 1}, 11, 14},
	5:  {game.Location{X: 1627, Y: 2931, Z: 1}, 11, 14},
	8:  {game.Location{X: 1635, Y: 2907, Z: 2}, 16, 21},
	9:  {game.Location{X: 1625, Y: 2916, Z: 2}, 16, 21},
	10: {game.Location{X: 1624, Y: 2931, Z: 2}, 16, 21},
}

var wyrmCourseMarkers = map[string][]int{
	"wyrm-basic":    {1, 2, 3, 4, 5},
	"wyrm-advanced": {1, 2, 8, 9, 10},
}

// Trigger loc ids from ColossalWyrmSteps.Agility.js Loc.
var wyrmObstacleMarkers = map[int][]int{
	55180: {1, 2},
	55184: {3},
	55186: {4, 5},
	55192: {8},
	55194: {9, 10},
}

// 5.6 average termites / advanced average scoop 16.1.
var wyrmSpawnChance = func() float64 {
	sum := 0.0
	for _, marker := range wyrmCourseMarkers["wyrm-advanced"] {
		spot := wyrmMarkers[marker]
		sum += float64(spot.min+spot.max) / 2
	}
	return 5.6 / (sum / float64(len(wyrmCourseMarkers["wyrm-advanced"])))
}()

var wyrmDescriptions = map[string]string{
	"wyrm_agility_rewards_shop_stock_1": "A pack containing 100 crystals of amylase.",
	"wyrm_agility_rewards_shop_stock_2": "A teleport to the Colossal Wyrm Remains in the Avium Savannah.",
	wyrmKitStock:                        "Gives your graceful kit a Varlamore-themed makeover.",
	"wyrm_agility_rewards_shop_stock_4": "A brittle looking acorn. Perhaps a squirrel would be interested in this?",
}

// Varlamore graceful pieces (plain pieces are omnishop
// currencies): hood, cape, top, legs, gloves, boots.
var wyrmVarlamoreGraceful = []int{30045, 30048, 30051, 30054, 30057, 30060}

func (s *state) wyrmMarkerOf(p *game.Player) int {
	marker := attrInt(p, wyrmMarkerAttr)
	if _, ok := wyrmMarkers[marker]; ok {
		return marker
	}
	return 0
}

func (s *state) wyrmSetMarker(p *game.Player, marker int) {
	p.SetAttribute(wyrmMarkerAttr, marker)
	sendVarbit(p, s.varbitID(wyrmMarkerVB), marker)
}

func (s *state) wyrmSpawn(payload any) {
	event, ok := payload.(*agility.LapEvent)
	if !ok || event.Player == nil {
		return
	}
	markers := wyrmCourseMarkers[event.Course]
	if len(markers) == 0 || s.rand() >= wyrmSpawnChance {
		return
	}
	s.wyrmSetMarker(event.Player, markers[s.pickIndex(len(markers))])
}

// wyrmGive is agility:course-item then inventory, floor overflow.
func (s *state) wyrmGive(p *game.Player, course string, itemID, rolled int) int {
	req := &agility.CourseItemRequest{Player: p, Course: course, ItemID: itemID, Amount: rolled}
	s.emitEvent("agility:course-item", req)
	amount := max(0, req.Amount)
	if amount <= 0 {
		return 0
	}
	inventory := p.Inventory()
	added := min(amount, inventory.GetAddableAmount(game.NewItem(itemID, amount)))
	if added > 0 {
		inventory.Adds(itemID, added)
	}
	if amount > added {
		if manager := s.groundManager(); manager != nil {
			manager.Register(game.NewItemOnGround(
				game.GroundItemSeenByPlayer, p.Username, p.Location(),
				itemID, amount-added, nil, true, -1, false, nil))
		}
	}
	return amount
}

func (s *state) wyrmScoop(payload any) {
	event, ok := payload.(*agility.ObstacleEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	marker := s.wyrmMarkerOf(p)
	if marker == 0 {
		return
	}
	ends := false
	for _, candidate := range wyrmObstacleMarkers[event.ObjectID] {
		if candidate == marker {
			ends = true
		}
	}
	if !ends {
		return
	}
	course := "wyrm-advanced"
	for _, candidate := range wyrmCourseMarkers["wyrm-basic"] {
		if candidate == marker {
			course = "wyrm-basic"
		}
	}
	spot := wyrmMarkers[marker]
	termites := s.wyrmGive(p, course, termitesID, s.rollRange(spot.min, spot.max))
	if termites > 0 {
		p.SendMessage(fmt.Sprintf("You managed to scoop up <col=ff3045>%d termites</col>!", termites))
	}
	s.wyrmSetMarker(p, 0)
	if s.rand() < 0.8 {
		shards := s.wyrmGive(p, course, boneShardsID, s.rollRange(22, 38))
		if shards > 0 {
			p.SendMessage(fmt.Sprintf("You also find <col=ff3045>%d piles of bone shards</col> they chipped off!", shards))
		}
	}
	p.Inventory().RefreshItems()
	p.PerformAnimation(827, 0)
	if snd := richSenderOf(p); snd != nil {
		at := p.Location()
		snd.SendAreaSound(9703, at.X, at.Y, at.Z, 1, 0, 5, 0)
		snd.SendSoundEffect(2581, 1, 0, 255)
		snd.SendGraphic(2967, 0, 0, spot.tile.X, spot.tile.Y, spot.tile.Z)
	}
	if termites > 0 {
		s.emitEvent("agility:course-find-taken", &agility.CourseFindTakenEvent{Player: p, Course: course})
	}
}

func (s *state) wyrmOpenShop(p *game.Player) bool {
	req := &game.OmnishopOpenRequest{Player: p, Shop: wyrmShop}
	s.emitEvent("omnishop:open", req)
	return req.Handled
}

var ColossalWyrmAgilityPlugin = plugins.Plugin{
	Name:        "ColossalWyrmAgility",
	Description: "Colossal Wyrm Agility Course rewards: termites spawning on the course and scooped up, and Worm Tongue's Wares.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(wyrmMarkerAttr, 0)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			sendVarbit(event.Player, shared.varbitID(wyrmMarkerVB), shared.wyrmMarkerOf(event.Player))
		})
		api.OnCustomEvent("agility:lap", shared.wyrmSpawn)
		api.OnCustomEvent("agility:obstacle", shared.wyrmScoop)
		api.OnNpcInteraction("Worm Tongue", map[string]plugins.NpcInteractionHandler{
			"Shop": func(event *plugins.NpcInteractionEvent) bool {
				return shared.wyrmOpenShop(event.Player)
			},
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			req, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || req.Action != "open_shop" || req.Target != wyrmShopName {
				return
			}
			req.Handled = true
			req.End = true
			p := req.Player
			shared.after(1, func() { shared.wyrmOpenShop(p) })
		})
		api.OnCustomEvent("omnishop:describe", func(payload any) {
			req, ok := payload.(*game.OmnishopDescribeRequest)
			if !ok || req.Shop != wyrmShop {
				return
			}
			if text, ok := wyrmDescriptions[req.Stock]; ok {
				req.Description = text
			}
		})
		api.OnCustomEvent("omnishop:purchase", func(payload any) {
			req, ok := payload.(*game.OmnishopPurchaseRequest)
			if !ok || req.Shop != wyrmShop || req.Stock != wyrmKitStock {
				return
			}
			req.Handled = true
			for _, itemID := range wyrmVarlamoreGraceful {
				req.Player.Inventory().Adds(itemID, 1)
				shared.emitEvent("collection-log:obtain",
					&agility.CollectionLogObtainEvent{Player: req.Player, ItemID: itemID, Amount: 1})
			}
			req.Player.Inventory().RefreshItems()
		})
	},
}
