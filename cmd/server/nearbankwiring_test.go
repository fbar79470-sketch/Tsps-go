package main

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestNearBankQuery191(t *testing.T) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200})
	query := map[string]any{"player": p, "near": false}
	player, distance, chests, setNear := nearBankQuery(query)
	if player != p || distance != 8 || !chests || setNear == nil {
		t.Fatal("map query parsed wrong")
	}
	setNear(true)
	if query["near"] != true {
		t.Fatal("map near not set")
	}
	query = map[string]any{
		"player": p, "distance": 3, "chests": false,
	}
	_, distance, chests, _ = nearBankQuery(query)
	if distance != 3 || chests {
		t.Fatal("map options parsed wrong")
	}
	typed := &struct {
		Player   *game.Player
		Distance int
		Near     bool
	}{Player: p, Distance: 5}
	player, distance, _, setNear = nearBankQuery(typed)
	if player != p || distance != 5 || setNear == nil {
		t.Fatal("typed query parsed wrong")
	}
	setNear(true)
	if !typed.Near {
		t.Fatal("typed near not set")
	}
	if _, _, _, setNear := nearBankQuery(&struct{}{}); setNear != nil {
		t.Fatal("unknown shape answered")
	}
}

func TestNearBankBanksAt191(t *testing.T) {
	if !nearBankBanksAt("Bank booth", []string{"Bank"}, true) {
		t.Fatal("booth should bank")
	}
	if nearBankBanksAt("Bank booth", []string{"Use"}, true) {
		t.Fatal("booth without Bank option should not bank")
	}
	if !nearBankBanksAt("Bank chest", []string{"Use"}, true) {
		t.Fatal("chest should bank")
	}
	if nearBankBanksAt("Bank chest", []string{"Use"}, false) {
		t.Fatal("chest excluded should not bank")
	}
	if nearBankBanksAt("Bank chest", nil, true) {
		t.Fatal("chest without options should not bank")
	}
}
