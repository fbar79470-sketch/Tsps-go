package thieving

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// CoinPouch (CoinPouch.Thieving.js, 71 lines): left-click
// opens the whole stack, right-click opens one. Each kind
// holds the coins its target's pouch is listed with in
// pickpocketing.json.

const (
	// openSound is the Open-all sound (OPEN_SOUND).
	openSound = 2115
	// noSpace is the refusal when the coins would not fit
	// (NO_SPACE).
	noSpace = "You don't have enough inventory space."
)

// pouchOpen is the coins opening count pouches pays, or -1
// when the stack must not be opened (pouchOpen,
// CoinPouch.Thieving.js:18-31): a right-click Open sends 0
// when the last pouch just left (not the no-space refusal),
// and the coins must fit — into the coin stack or a free
// slot, or the slot the pouches free when the whole stack is
// opened (one pouch left in its stack frees nothing).
func pouchOpen(s *shared, player *game.Player, pouchID, count int) (int, bool) {
	if s == nil || s.tables == nil || player == nil {
		return 0, false
	}
	if _, ok := s.tables.PouchCoins[pouchID]; !ok || count <= 0 {
		return 0, false
	}
	coins := 0
	for i := 0; i < count; i++ {
		coins += pouchCoins(s, pouchID)
	}
	// The coins must fit, or they'd vanish.
	freesSlot := player.Inventory().GetAmount(pouchID) <= count && player.Inventory().GetAmount(s.tables.CoinsID) == 0
	if !freesSlot && player.Inventory().GetAddableAmount(game.NewItem(s.tables.CoinsID, coins)) < coins {
		return 0, false
	}
	return coins, true
}

// openPouchStack opens count pouches of a kind (open,
// CoinPouch.Thieving.js:34-55): the pouches leave, the coins
// are paid, the coin-pouch:opened emit runs (no Go
// consumers), and the line goes out — the plain line for one
// pouch, the spam line + sound for Open-all. A refusal leaves
// the stack and credits nothing. Returns whether the pouches
// opened (the handler claims the click only then).
func (s *shared) openPouchStack(player *game.Player, pouchID, count int, all bool) bool {
	if s == nil || s.tables == nil || player == nil {
		return false
	}
	coins, ok := pouchOpen(s, player, pouchID, count)
	if !ok {
		if count > 0 {
			if _, known := s.tables.PouchCoins[pouchID]; known {
				message(player, noSpace)
			}
		}
		return false
	}
	player.Inventory().Delete(pouchID, count)
	player.Inventory().Adds(s.tables.CoinsID, coins)
	if s.emit != nil {
		s.emit("coin-pouch:opened", &CoinPouchOpenedEvent{Player: player, Coins: coins, All: all, Pouches: count})
	}
	if !all {
		message(player, fmt.Sprintf("You open the pouch and find %d coins.", coins))
		return true
	}
	spam(player, fmt.Sprintf("You open all of the pouches and receive a total of %s coins.", formatCoins(coins)))
	sound(player, openSound)
	return true
}

// formatCoins formats a coin total with thousands separators
// (toLocaleString("en-US") in the Open-all line).
func formatCoins(n int) string {
	s := itoa(n)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	var out []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, byte(c))
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// openAllPouches is the left-click Open-all handler
// (openAll, CoinPouch.Thieving.js:57-59): handled only when
// the pouches really opened.
func (s *shared) openAllPouches(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	return s.openPouchStack(event.Player, event.ItemID, event.Player.Inventory().GetAmount(event.ItemID), true)
}

// openOnePouch is the right-click Open handler (openOne,
// CoinPouch.Thieving.js:61-63).
func (s *shared) openOnePouch(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || s == nil || s.tables == nil {
		return false
	}
	return s.openPouchStack(event.Player, event.ItemID, 1, false)
}
