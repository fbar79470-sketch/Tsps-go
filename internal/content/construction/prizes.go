package construction

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Prizes — the games-room prize chests
// (Prizes.Construction.js, 135 lines).
//
// Open tells everyone else "You must have a prize key or be
// in building mode to take the prize. Prize amount: <n>." and
// which game the prize is on. Whoever starts a game while the
// chest holds a prize is asked "Offer the prize for this
// game?"; the winner hears synth 933 and "A little key
// appears in your pack!" (a prize key), which opens the chest.
// The owner fills the chest with coins, up to the Wiki's
// maximum per chest (Prizes.Construction.js:1-14).
//
// The prize lives in the house save under "prize"
// (Prizes.Construction.js prizeOf:40-42: house.save.prize).

// prizeChestLimits is the Wiki maximum per chest
// (Prizes.Construction.js:11).
var prizeChestLimits = map[string]int{
	"OAK_PRIZE_CHEST":      20000,
	"TEAK_PRIZE_CHEST":     50000,
	"MAHOGANY_PRIZE_CHEST": 100000,
}

// prizeGameNames names the game a prize is offered on
// (Prizes.Construction.js:12-21).
var prizeGameNames = map[string]string{
	"darts":    "the winner of the darts game",
	"hoop":     "the winner of the stick-and-hoop game",
	"archery":  "the winner of the archery game",
	"hangman":  "the winner of the hangman game",
	"mime":     "the winner of the mime game",
	"balance":  "whoever balances the elemental balance",
	"stone":    "whoever destroys the attack stone",
	"treasure": "whoever finds the treasure fairy",
}

// prizeKeySound is the key-appears synth
// (Prizes.Construction.js:10, KEY_SOUND = 933).
const prizeKeySound = 933

// prizeOffer is the game a house's prize is offered on, and
// — for a kind a house can have twice (a dartboard in each
// games room) — which board (Prizes.Construction.js:23-25).
type prizeOffer struct {
	game  string
	board any
}

var (
	prizeMu       sync.Mutex
	prizesOffered = map[*House]*prizeOffer{}
)

// prizeOf reads the house save's prize coins
// (Prizes.Construction.js:40-42).
func prizeOf(h *House) int {
	if h == nil || h.Save == nil {
		return 0
	}
	return numInt(h.Save["prize"])
}

// setPrizeOf writes the house save's prize coins.
func setPrizeOf(h *House, coins int) {
	if h == nil || h.Save == nil {
		return
	}
	h.Save["prize"] = coins
}

// prizeChestIn returns the best prize chest built in the house
// save, or "" (Prizes.Construction.js chestIn:36-38 — the
// save grid is the chest index until Slice B lands).
func prizeChestIn(h *House) string {
	if h == nil {
		return ""
	}
	best := ""
	bestLimit := 0
	for key, limit := range prizeChestLimits {
		if houseHasFurniture(h.Save, func(k string) bool { return k == key }) && limit > bestLimit {
			best, bestLimit = key, limit
		}
	}
	return best
}

// prizeChestLimit returns the chest limit for a buildable key.
func prizeChestLimit(key string) (int, bool) {
	limit, ok := prizeChestLimits[key]
	return limit, ok
}

// offerPrize is Prizes.offer (Prizes.Construction.js:92-100):
// a game is starting, and when its starter is the owner and
// the chest holds an unclaimed prize, the owner is asked
// "Offer the prize for this game?" first. start runs either
// way. valid re-checks the start is still good; board names
// the board for kinds a house can have twice.
func offerPrize(p *game.Player, h *House, gameName string, start func(), valid func() bool, board any) {
	canStart := func() bool { return valid == nil || valid() }
	if h == nil || p == nil {
		return
	}
	prizeMu.Lock()
	offered := prizesOffered[h] != nil
	prizeMu.Unlock()
	if h.Owner != p || prizeOf(h) <= 0 || offered || prizeChestIn(h) == "" {
		if canStart() {
			start()
		}
		return
	}
	if plugin == nil || plugin.api == nil {
		if canStart() {
			start()
		}
		return
	}
	plugin.api.SendMultiChatboxPrompt(p, "Offer the prize for this game?",
		"Yes", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
			if !canStart() {
				return
			}
			prizeMu.Lock()
			free := prizesOffered[h] == nil
			prizeMu.Unlock()
			if valid == nil || (free && prizeOf(h) > 0 && prizeChestIn(h) != "") {
				prizeMu.Lock()
				prizesOffered[h] = &prizeOffer{game: gameName, board: board}
				prizeMu.Unlock()
			}
			start()
		}),
		"No", plugins.PromptCallback(func(player *game.Player, _ int, _ string) {
			if canStart() {
				start()
			}
		}))
}

// awardPrize is Prizes.award (Prizes.Construction.js:103-109):
// the game is over and its winner gets the key when the prize
// was on it (and on its board, when one is named).
func awardPrize(h *House, gameName string, winner *game.Player, board any) {
	if h == nil || winner == nil {
		return
	}
	prizeMu.Lock()
	offered := prizesOffered[h]
	if offered == nil || offered.game != gameName || offered.board != board {
		prizeMu.Unlock()
		return
	}
	delete(prizesOffered, h)
	prizeMu.Unlock()
	ids := c2ids()
	if ids == nil || ids.prizeKey < 0 {
		return
	}
	sendC2SoundEffect(winner, prizeKeySound)
	winner.Inventory().Adds(ids.prizeKey, 1)
	winner.Inventory().RefreshItems()
	winner.SendMessage("A little key appears in your pack!")
}

// withdrawPrize is Prizes.withdraw
// (Prizes.Construction.js:112-114): the game ended without a
// winner, so the prize goes back to waiting.
func withdrawPrize(h *House, gameName string, board any) {
	if h == nil {
		return
	}
	prizeMu.Lock()
	defer prizeMu.Unlock()
	if offered := prizesOffered[h]; offered != nil && offered.game == gameName && offered.board == board {
		delete(prizesOffered, h)
	}
}

// prizeOfferedGame names the game the house's prize is
// currently offered on, or "".
func prizeOfferedGame(h *House) string {
	prizeMu.Lock()
	defer prizeMu.Unlock()
	if offered := prizesOffered[h]; offered != nil {
		return offered.game
	}
	return ""
}

// openPrizeChest is Prizes.open (Prizes.Construction.js:44-78).
func openPrizeChest(ev *plugins.ObjectInteractionEvent) bool {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return false
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	limit, ok := prizeChestLimit(key)
	if !ok {
		return false
	}
	_ = limit
	prize := prizeOf(h)
	owner := h.Owner == p && h.BuildingMode
	ids := c2ids()
	keyed := false
	if ids != nil && ids.prizeKey >= 0 {
		keyed = !owner && p.Inventory().Contains(ids.prizeKey)
	}
	if !owner && !keyed {
		status := "No game is currently being played for the prize."
		if g := prizeOfferedGame(h); g != "" {
			status = "The prize will be awarded to " + prizeGameNames[g] + "."
		}
		sayC2(p, "You must have a prize key or be in building mode to take the prize. Prize amount: <col=ff0000>"+itoa(prize)+"</col>. "+status)
		return true
	}
	if prize <= 0 {
		sayC2(p, "The chest is empty.")
		return true
	}
	// The whole prize or none, a key spent per take: the key
	// is spent first, so a last key frees its slot for the
	// coins (Prizes.Construction.js:71-77). Coins stack, so
	// the take fits whenever the player already holds coins
	// or has a free slot.
	coinsID := 0
	if t := c2Tables(); t != nil {
		coinsID = t.CoinsID
	}
	if coinsID <= 0 {
		return true
	}
	inv := p.Inventory()
	// The key is spent first, so a last key frees its slot
	// for the coins — but only when the key stack empties.
	free := inv.GetFreeSlots()
	if keyed && inv.GetAmount(ids.prizeKey) == 1 {
		free++
	}
	if !inv.Contains(coinsID) && free == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	if keyed {
		inv.Delete(ids.prizeKey, 1)
	}
	setPrizeOf(h, 0)
	prizeMu.Lock()
	delete(prizesOffered, h)
	prizeMu.Unlock()
	inv.Adds(coinsID, prize)
	inv.RefreshItems()
	p.SendMessage("You take " + itoa(prize) + " coins from the chest.")
	return true
}

// depositPrize is Prizes.deposit (Prizes.Construction.js:80-90):
// coins used on a prize chest go in, owner only, up to the
// chest's limit.
func depositPrize(ev *plugins.ItemOnObjectEvent) {
	p := ev.Player
	h := houseFor(p)
	if h == nil {
		return
	}
	key := buildableKeyForObjectID(ev.ObjectID)
	limit, ok := prizeChestLimit(key)
	if !ok {
		return
	}
	coinsID := 0
	if t := c2Tables(); t != nil {
		coinsID = t.CoinsID
	}
	if ev.ItemID != coinsID || coinsID <= 0 {
		return
	}
	ev.Handled = true
	if h.Owner != p {
		p.SendMessage("Only the owner of the house can put a prize in the chest.")
		return
	}
	room := limit - prizeOf(h)
	if room <= 0 {
		p.SendMessage("The chest can't hold a prize of more than " + itoa(limit) + " coins.")
		return
	}
	amount := room
	if held := p.Inventory().GetAmount(coinsID); held < amount {
		amount = held
	}
	if amount <= 0 {
		return
	}
	p.Inventory().Delete(coinsID, amount)
	p.Inventory().RefreshItems()
	setPrizeOf(h, prizeOf(h)+amount)
	p.SendMessage("You put " + itoa(amount) + " coins into the prize chest.")
}

// registerPrizes wires the prize chests
// (Prizes.Construction.js attachPrizes:117-120).
func (s *shared) registerPrizes(api *plugins.Api) {
	api.OnObjectInteractionNamed("Oak prize chest", map[string]plugins.ObjectInteractionHandler{"Open": openPrizeChest})
	api.OnObjectInteractionNamed("Teak prize chest", map[string]plugins.ObjectInteractionHandler{"Open": openPrizeChest})
	api.OnObjectInteractionNamed("Mahogany prize chest", map[string]plugins.ObjectInteractionHandler{"Open": openPrizeChest})
	api.OnItemOnObject(func(ev *plugins.ItemOnObjectEvent) { depositPrize(ev) }, &plugins.ItemUseFilter{Noted: boolPtr(false)})
}
