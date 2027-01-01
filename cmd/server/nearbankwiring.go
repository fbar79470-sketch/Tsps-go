package main

// Phase 191 gap fix: league:near-bank answerer
// (NearBank.LeagueMode.js). Five Go askers (hunter pouches,
// GiantEggSac, ScalyBlueDragonhide, EtchedFangs,
// ChuggingBarrel) emitted the query with no answerer, so
// every near-bank gate refused. The answer: a loc with a
// Bank option (booths, counters, tables), or a bank chest
// with any option unless chests:false, or an NPC with a
// Bank option, within distance (default 8, the league
// data's bank.distance) on the player's plane.
//
// Payload shapes in Go: map[string]any {player, near,
// distance?, chests?} (most askers) and a typed struct
// pointer with Player/Near fields (hunter pouches). Both
// are answered; an unknown shape is left alone.

import (
	"reflect"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const nearBankDefaultDistance = 8

var nearBankChests = map[string]bool{"Bank chest": true, "Bank Chest": true}

func installNearBank(hub *plugins.Hub) {
	if hub == nil {
		return
	}
	hub.SubscribeCustomEvent("league:near-bank", func(payload any) {
		player, distance, chests, setNear := nearBankQuery(payload)
		if player == nil || setNear == nil {
			return
		}
		setNear(nearBank(hub, player, distance, chests))
	})
}

// nearBankQuery reads either payload shape.
func nearBankQuery(payload any) (player *game.Player, distance int, chests bool, setNear func(bool)) {
	distance = nearBankDefaultDistance
	chests = true
	if query, ok := payload.(map[string]any); ok {
		player, _ = query["player"].(*game.Player)
		switch d := query["distance"].(type) {
		case int:
			distance = d
		case float64:
			distance = int(d)
		}
		if c, ok := query["chests"].(bool); ok {
			chests = c
		}
		return player, distance, chests, func(near bool) { query["near"] = near }
	}
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() ||
		value.Elem().Kind() != reflect.Struct {
		return nil, distance, chests, nil
	}
	elem := value.Elem()
	if field := elem.FieldByName("Player"); field.IsValid() {
		player, _ = field.Interface().(*game.Player)
	}
	if field := elem.FieldByName("Distance"); field.IsValid() &&
		field.Kind() == reflect.Int && field.Int() > 0 {
		distance = int(field.Int())
	}
	nearField := elem.FieldByName("Near")
	if !nearField.IsValid() || nearField.Kind() != reflect.Bool ||
		!nearField.CanSet() {
		return nil, distance, chests, nil
	}
	return player, distance, chests, func(near bool) { nearField.SetBool(near) }
}

// nearBankBanksAt reports whether a loc definition banks:
// a Bank option, or a bank chest with any option (unless
// chests are excluded).
func nearBankBanksAt(name string, actions []string, chests bool) bool {
	if nearBankChests[name] {
		if !chests {
			return false
		}
		for _, action := range actions {
			if action != "" {
				return true
			}
		}
		return false
	}
	for _, action := range actions {
		if action == "Bank" {
			return true
		}
	}
	return false
}

func nearBank(hub *plugins.Hub, player *game.Player, distance int, chests bool) bool {
	if player == nil {
		return false
	}
	if distance < 0 {
		distance = 0
	}
	here := player.Location()
	if manager := hub.ObjectManager(); manager != nil {
		for dx := -distance; dx <= distance; dx++ {
			for dy := -distance; dy <= distance; dy++ {
				loc := game.Location{X: here.X + dx, Y: here.Y + dy, Z: here.Z}
				for _, obj := range manager.MapObjectsAt(loc) {
					def := manager.Definition(obj.ID(), player)
					if def == nil {
						continue
					}
					if nearBankBanksAt(def.Name(), def.Interactions(), chests) {
						return true
					}
				}
			}
		}
	}
	for _, npc := range player.LocalNPCs() {
		if npc == nil || npc.Location().Z != here.Z {
			continue
		}
		if here.Distance(npc.Location()) > distance {
			continue
		}
		def := npc.Definition()
		if def == nil {
			continue
		}
		if actions, ok := def.(interface{ Actions() []string }); ok {
			for _, action := range actions.Actions() {
				if action == "Bank" {
					return true
				}
			}
		}
	}
	return false
}
