package areas

// Phase 245 gap fix: Motherlode Mine scoreboard.
//
// Golden nuggets held, ore in the sack, pay-dirt
// washing and Percy's three unlocks were visible only
// at the sack, the machine HUD and Percy's dialogue;
// no player scoreboard reported the standing, the
// distance to the next unlock was never derived, and
// lifetime nuggets collected were never counted
// (spending them on unlocks erased the record).
// ::motherlode / motherlode:scoreboard now report it
// anywhere; searching the sack counts the nuggets
// actually collected into the persisted lifetime
// total. Read-only otherwise: derived from the
// persisted motherlode state without allocating it.

import (
	"fmt"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// mlNuggetsCollectedAttribute is the persisted lifetime
// golden nuggets collected from the sack (Phase 245).
// Kept outside the motherlode state map so mlSave
// cannot drop it.
const mlNuggetsCollectedAttribute = "motherlode:nuggets-collected"

// mlUnlocks245 are Percy's unlocks in price order, for
// the next-unlock derivation.
var mlUnlocks245 = []struct {
	key  string
	name string
}{
	{"upperHopper", "upper hopper"},
	{"upperLevel", "upper level"},
	{"biggerSack", "bigger sack"},
}

// motherlodeScoreboard245 is the scoreboard snapshot:
// nuggets held and collected lifetime, sack ore
// against capacity (space counting what is washing),
// pay-dirt held and washing, the three unlocks owned
// against the total, and the cheapest unowned unlock
// with the nuggets still needed for it. Read-only.
func motherlodeScoreboard245(p *game.Player) map[string]any {
	board := map[string]any{
		"nuggets": 0, "nuggetsCollected": 0,
		"sackTotal": 0, "sackCapacity": mlSackCapacity,
		"sackSpace": mlSackCapacity, "nuggetsInSack": 0,
		"payDirtHeld": 0, "payDirtWashing": 0,
		"upperLevel": false, "biggerSack": false,
		"upperHopper":         false,
		"unlocksOwned":        0,
		"unlocksTotal":        len(mlUnlocks245),
		"nextUnlock":          "",
		"nextUnlockCost":      0,
		"nuggetsToNextUnlock": 0,
		"inMine":              false,
	}
	if p == nil {
		return board
	}
	if p.Inventory() != nil {
		board["nuggets"] = mlNuggets(p)
	}
	collected := mlAttrNumber(
		p.GetAttribute(mlNuggetsCollectedAttribute))
	if collected < 0 {
		collected = 0
	}
	board["nuggetsCollected"] = collected
	st := mlStateOf(p)
	board["sackTotal"] = st.sackTotal()
	board["sackCapacity"] = st.capacity()
	space := st.space()
	if space < 0 {
		space = 0
	}
	board["sackSpace"] = space
	board["nuggetsInSack"] = st.sack["nugget"]
	board["payDirtHeld"] = len(st.held)
	board["payDirtWashing"] = len(st.machine)
	board["upperLevel"] = st.upperLevel
	board["biggerSack"] = st.biggerSack
	board["upperHopper"] = st.upperHopper
	owned := map[string]bool{
		"upperLevel": st.upperLevel, "biggerSack": st.biggerSack,
		"upperHopper": st.upperHopper,
	}
	ownedCount := 0
	for _, unlock := range mlUnlocks245 {
		if owned[unlock.key] {
			ownedCount++
			continue
		}
		if board["nextUnlock"] == "" {
			cost := mlPrices[unlock.key]
			board["nextUnlock"] = unlock.name
			board["nextUnlockCost"] = cost
			need := cost - board["nuggets"].(int)
			if need < 0 {
				need = 0
			}
			board["nuggetsToNextUnlock"] = need
		}
	}
	board["unlocksOwned"] = ownedCount
	at := p.Location()
	board["inMine"] = at.Z == 0 &&
		at.X >= mlMineZone.MinX && at.X <= mlMineZone.MaxX &&
		at.Y >= mlMineZone.MinY && at.Y <= mlMineZone.MaxY
	return board
}

// motherlodeScoreboardLine245 renders the scoreboard.
func motherlodeScoreboardLine245(p *game.Player) string {
	board := motherlodeScoreboard245(p)
	line := fmt.Sprintf(
		"Motherlode Mine: %d golden nugget(s) held "+
			"(%d collected lifetime), sack %d of %d ore, "+
			"%d pay-dirt held, %d washing; %d of %d "+
			"unlock(s) owned",
		board["nuggets"], board["nuggetsCollected"],
		board["sackTotal"], board["sackCapacity"],
		board["payDirtHeld"], board["payDirtWashing"],
		board["unlocksOwned"], board["unlocksTotal"])
	if next, _ := board["nextUnlock"].(string); next != "" {
		line += fmt.Sprintf(
			"; next unlock %s (%d nuggets, %d to go)",
			next, board["nextUnlockCost"],
			board["nuggetsToNextUnlock"])
	}
	return line + "."
}

func registerMotherlodeScoreboard245(api *plugins.Api) {
	api.PersistAttribute(mlNuggetsCollectedAttribute, 0)
	api.RegisterCommand("motherlode",
		func(event *game.CommandEvent) bool {
			event.Player.SendMessage(
				motherlodeScoreboardLine245(event.Player))
			return true
		}, game.RightsNone, "Motherlode Mine scoreboard")
	// motherlode:scoreboard {player, ...}: fills the
	// snapshot fields into the request map.
	api.OnCustomEvent("motherlode:scoreboard",
		func(payload any) {
			req, _ := payload.(map[string]any)
			if req == nil {
				return
			}
			p, _ := req["player"].(*game.Player)
			for key, value := range motherlodeScoreboard245(p) {
				req[key] = value
			}
		})
}
