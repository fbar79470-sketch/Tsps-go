package godwars

// keys.go is Keys.GodWars.js: ecumenical keys from the
// Wilderness God Wars Dungeon, 1/60 (better with Combat
// Achievements), held to a diary-raised limit.

import (
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

var wildernessGodWars = box{minX: 3010, maxX: 3065, minY: 10110, maxY: 10170, z: 0}

const baseKeyRate = 60

// combatAchievementRates: claimed tier -> key rate.
var combatAchievementRates = []struct {
	tier string
	rate int
}{
	{"grandmaster", 40},
	{"master", 45},
	{"elite", 50},
	{"hard", 55},
}

// CombatAchievementTierRequest is the
// "combat-achievements:tier" query (unanswered until Combat
// Achievements lands: rate stays 1/60).
type CombatAchievementTierRequest struct {
	Player              *game.Player
	Tier                string
	Claimed             bool
	CurrentThresholdMet bool
}

// DiaryCompleteRequest is the "diary:is-complete" query.
type DiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *state) keyRate(p *game.Player) int {
	for _, row := range combatAchievementRates {
		request := &CombatAchievementTierRequest{Player: p, Tier: row.tier}
		s.emitEvent("combat-achievements:tier", request)
		if request.Claimed {
			return row.rate
		}
	}
	return baseKeyRate
}

func (s *state) diaryComplete(p *game.Player, tier string) bool {
	request := &DiaryCompleteRequest{Player: p, Diary: "wilderness", Tier: tier}
	s.emitEvent("diary:is-complete", request)
	return request.Complete
}

// keyLimit is Keys.keyLimit: 3, 4 with Wilderness medium, 5
// with hard.
func (s *state) keyLimit(p *game.Player) int {
	if s.diaryComplete(p, "hard") {
		return 5
	}
	if s.diaryComplete(p, "medium") {
		return 4
	}
	return 3
}

// heldKeys counts ecumenical keys in inventory and bank.
func heldKeys(p *game.Player) int {
	count := 0
	if p.Inventory() != nil {
		count += p.Inventory().GetAmount(ecumenicalKeyItem)
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			count += bank.GetAmount(ecumenicalKeyItem)
		}
	}
	return count
}

// maybeDropKey is Keys.maybeDropKey on "npc-drops:add".
func (s *state) maybeDropKey(payload any) {
	event, ok := payload.(*npcdrops.AddEvent)
	if !ok || event == nil || event.Killer == nil || event.NPC == nil {
		return
	}
	if !wildernessGodWars.contains(event.NPC.Location()) {
		return
	}
	rate := s.keyRate(event.Killer)
	if s.randInt(0, rate-1) != 0 {
		return
	}
	if heldKeys(event.Killer) >= s.keyLimit(event.Killer) {
		event.Killer.SendMessage("You already have enough of these")
		return
	}
	event.Drops = append(event.Drops, npcdrops.Drop{ItemID: ecumenicalKeyItem, Amount: 1})
	event.Killer.SendMessage("<col=ef1020>Untradeable drop: Ecumenical key</col>")
}

func (s *state) attachKeys(api *plugins.Api) {
	api.OnCustomEvent("npc-drops:add", s.maybeDropKey)
}
