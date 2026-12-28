package castlewars

// Lanthus' reward shop (RewardShop.CastleWars.js): the cache
// owns the ticket gear, plaudit crate, prices and refunds;
// this unit owns the saved plaudits wallet and answers the
// Omnishop currency/can-buy queries for cw_shop_data. Match
// awards arrive as castlewars:reward-plaudits from the game
// unit (one plaudit per ticket on members worlds).

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// castleWarsRewardPlauditsEvent is the
// castlewars:reward-plaudits payload: the game unit asks
// before delivering tickets (Allow), then commits the
// delivered count.
type castleWarsRewardPlauditsEvent struct {
	Player *game.Player
	Amount int
	Allow  bool
	Commit func(delivered int)
}

func (s *state) registerRewardShop(api *plugins.Api) {
	api.PersistAttribute(plauditsAttributeKey, 0)
	api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
		if e != nil {
			s.syncPlaudits(e.Player)
		}
	})
	api.OnCustomEvent("omnishop:currency", s.plauditsCurrency)
	api.OnCustomEvent("castlewars:reward-plaudits", s.preparePlauditsReward)
	api.OnCustomEvent("omnishop:can-buy", s.plauditsCanBuy)
}

// openRewardShop is Lanthus' Trade option.
func (s *state) openRewardShop(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return true
	}
	s.syncPlaudits(e.Player)
	s.emitEvent("omnishop:open", &game.OmnishopOpenRequest{
		Player: e.Player, Shop: plauditsShopName,
	})
	return true
}

// plauditsBalance reads the wallet, tolerating a corrupt
// saved value as zero (RewardShop balance).
func plauditsBalance(p *game.Player) int {
	if p == nil {
		return 0
	}
	value, ok := attrInt(p.GetAttribute(plauditsAttributeKey))
	if !ok || value < 0 || value > plauditsMax {
		return 0
	}
	return value
}

// setPlauditsBalance writes the wallet and its client varp.
func (s *state) setPlauditsBalance(p *game.Player, value int) {
	if p == nil {
		return
	}
	if value < 0 || value > plauditsMax {
		value = 0
	}
	p.SetAttribute(plauditsAttributeKey, value)
	if defs := s.sup().defs; defs != nil {
		if varp, ok, err := defs.GetVarpId(plauditsVarpName); err == nil && ok {
			p.SendVarp(varp, value)
		}
	}
}

func (s *state) syncPlaudits(p *game.Player) {
	s.setPlauditsBalance(p, plauditsBalance(p))
}

// plauditsCurrency answers omnishop:currency for the
// plaudits currency row of cw_shop_data.
func (s *state) plauditsCurrency(payload any) {
	request, ok := payload.(*game.OmnishopCurrencyRequest)
	if !ok || request == nil || request.Shop != plauditsShopName || request.Player == nil {
		return
	}
	defs := s.sup().defs
	if defs == nil {
		return
	}
	name, ok, err := defs.GetDbRowName(request.Currency)
	if err != nil || !ok || name != plauditsCurrencyName {
		return
	}
	request.Balance = plauditsBalance(request.Player)
	player := request.Player
	request.Set = func(value int) { s.setPlauditsBalance(player, value) }
}

// preparePlauditsReward answers castlewars:reward-plaudits:
// ordinary members games earn one plaudit per ticket, and
// the award refuses whole when the wallet cannot hold it.
func (s *state) preparePlauditsReward(payload any) {
	request, ok := payload.(*castleWarsRewardPlauditsEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if !s.sup().membersWorld {
		return
	}
	current := plauditsBalance(request.Player)
	request.Allow = request.Amount > 0 && request.Amount <= plauditsMax-current
	if request.Allow {
		player := request.Player
		request.Commit = func(delivered int) {
			s.setPlauditsBalance(player, current+delivered)
		}
	}
}

// plauditsCanBuy refuses members items on a free-to-play
// world (RewardShop canBuy). The plugin itself is
// members-only, so this only bites if that gate loosens.
func (s *state) plauditsCanBuy(payload any) {
	request, ok := payload.(*game.OmnishopCanBuyRequest)
	if !ok || request == nil || request.Shop != plauditsShopName || s.sup().membersWorld {
		return
	}
	defs := s.sup().defs
	if defs == nil {
		return
	}
	item := defs.GetItem(request.ItemID)
	if item == nil || !item.IsMembers {
		return
	}
	request.Cancel = true
	if request.Player != nil {
		request.Player.SendMessage("You need to be on a members' world to buy this item.")
	}
}
