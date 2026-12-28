package smalls

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tanning (npcs/Tanning.plugin.js + data/tanning.json
// transcribed). Interface 324; a tan closes it.

type hideRow struct {
	raw, product, price int
	name, hide          string
}

var hides = []hideRow{
	{raw: 1739, product: 1741, price: 1, name: "Soft leather", hide: "cowhide"},
	{raw: 1739, product: 1743, price: 3, name: "Hard leather", hide: "cowhide"},
	{raw: 6287, product: 6289, price: 15, name: "Snakeskin"},
	{raw: 7801, product: 6289, price: 20, name: "Snakeskin"},
	{raw: 1753, product: 1745, price: 20, name: "Green d'hide", hide: "green dragonhide"},
	{raw: 1751, product: 2505, price: 20, name: "Blue d'hide", hide: "blue dragonhide"},
	{raw: 1749, product: 2507, price: 20, name: "Red d'hide", hide: "red dragonhide"},
	{raw: 1747, product: 2509, price: 20, name: "Black d'hide", hide: "black dragonhide"},
}

// sbottPrices: tanning.json prices.Sbott.
var sbottPrices = []int{2, 5, 25, 45, 45, 45, 45, 45}

const tanningGroup = 324

// tanningCloseButton is the IF1 close component; 91 is
// its hover layer (upstream Tanning.plugin.js).
const tanningCloseButton = (tanningGroup << 16) | 90

type tanContext struct {
	npc    *game.NPC
	tanner string
	origin game.Location
	prices []int // nil = default
}

func (c *tanContext) priceOf(index int) int {
	if c.prices != nil && index < len(c.prices) {
		return c.prices[index]
	}
	return hides[index].price
}

func (s *shared) eodanPrices(p *game.Player) []int {
	multiplier := 10
	for _, tier := range []struct {
		name  string
		value int
	}{{"elite", 2}, {"hard", 4}, {"medium", 6}, {"easy", 8}} {
		req := map[string]any{"player": p, "diary": "kourend", "tier": tier.name, "complete": false}
		s.emitEvent("diary:is-complete", req)
		if req["complete"] == true {
			multiplier = tier.value
			break
		}
	}
	prices := make([]int, len(hides))
	for i, h := range hides {
		prices[i] = h.price * multiplier
	}
	return prices
}

func (s *shared) openTanning(p *game.Player, npc *game.NPC, prices []int) {
	if p == nil {
		return
	}
	ctx := &tanContext{npc: npc, origin: p.Location(), prices: prices}
	s.tanning[p] = ctx
	if snd := send(p); snd != nil {
		snd.SendInterface(tanningGroup)
		for i, h := range hides {
			price := ctx.priceOf(i)
			snd.SendItemOnInterfaces((tanningGroup<<16)|(100+i), h.product, 250)
			snd.SendString(h.name, (tanningGroup<<16)|(108+i))
			coins := " coins"
			if price == 1 {
				coins = " coin"
			}
			snd.SendString(itoa(price)+coins, (tanningGroup<<16)|(116+i))
		}
	}
}

func (s *shared) tradeWithTanner(e *plugins.NpcInteractionEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	var prices []int
	switch e.DefinitionName {
	case "Eodan":
		prices = s.eodanPrices(e.Player)
	case "Sbott":
		prices = sbottPrices
	}
	s.openTanning(e.Player, e.NPC, prices)
	if ctx := s.tanning[e.Player]; ctx != nil {
		ctx.tanner = e.DefinitionName
	}
	return true
}

func (s *shared) tan(p *game.Player, index, requested int, ctx *tanContext) int {
	if p == nil || ctx == nil || s.tanning[p] != ctx || requested < 1 || index < 0 || index >= len(hides) {
		return 0
	}
	at := p.Location()
	dx, dy := at.X-ctx.origin.X, at.Y-ctx.origin.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if at.Z != ctx.origin.Z || max(dx, dy) > 8 || (ctx.npc != nil && !ctx.npc.IsRegistered()) {
		return 0
	}
	hide := hides[index]
	price := ctx.priceOf(index)
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	held := inv.GetAmount(hide.raw)
	if held == 0 {
		p.SendMessage("You don't have any suitable hides to tan.")
		return 0
	}
	count := min(requested, held)
	if price > 0 {
		count = min(count, inv.GetAmount(coinsID)/price)
	}
	if count == 0 {
		p.SendMessage("You don't have enough coins to pay for tanning.")
		return 0
	}
	inv.DeleteNumber(coinsID, count*price)
	inv.DeleteNumber(hide.raw, count)
	inv.Adds(hide.product, count)
	if hide.hide != "" {
		if count == 1 {
			p.SendMessage("The tanner tans your " + hide.hide + ".")
		} else {
			p.SendMessage("The tanner tans " + itoa(count) + " " + hide.hide + "s for you.")
		}
	}
	delete(s.tanning, p)
	sendInterfaceRemoval(p)
	s.emitEvent("tanning:done", map[string]any{"player": p, "tanner": ctx.tanner, "count": count})
	return count
}

func (s *shared) tanningClick(e *plugins.InterfaceActionClickEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	p := e.Player
	ctx := s.tanning[p]
	if ctx == nil {
		return false
	}
	if e.ButtonID == tanningCloseButton {
		delete(s.tanning, p)
		sendInterfaceRemoval(p)
		return true
	}
	index := (e.ButtonID & 0xffff) - 124
	if e.ButtonID>>16 != tanningGroup || index < 0 || index >= 32 {
		return false
	}
	row, option := index%8, index/8
	if option == 1 {
		p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
			s.tan(p, row, amount, ctx)
		}})
		if snd, ok := p.Session.(interface{ SendEnterAmountPrompt(string) }); ok && p.Session != nil {
			snd.SendEnterAmountPrompt("How many would you like to tan?")
		}
	} else {
		requested := 1
		switch option {
		case 0:
			requested = 0x7fffffff
		case 2:
			requested = 5
		}
		s.tan(p, row, requested, ctx)
	}
	return true
}

var TanningPlugin = plugins.Plugin{
	Name:        "Tanning",
	Description: "Opens the tanning interface from Ellis, Tanner, Sbott and Eodan, with per-tanner price overrides.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnCustomEvent("tanning:open", func(payload any) {
			m, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := m["player"].(*game.Player)
			npc, _ := m["npc"].(*game.NPC)
			prices, _ := m["prices"].([]int)
			if p != nil && m["handled"] != true {
				m["handled"] = true
				instance.openTanning(p, npc, prices)
			}
		})
		api.OnNpcsInteraction([]string{"Ellis", "Tanner", "Sbott"},
			map[string]plugins.NpcInteractionHandler{"Trade": instance.tradeWithTanner})
		api.OnNpcInteraction("Eodan",
			map[string]plugins.NpcInteractionHandler{"Tan-hides": instance.tradeWithTanner})
		buttons := []int{tanningCloseButton}
		for i := 0; i < 32; i++ {
			buttons = append(buttons, (tanningGroup<<16)|(124+i))
		}
		api.OnInterfaceActionButton(buttons, instance.tanningClick)
		api.OnCustomEvent("interface:closed", func(payload any) {
			if ev, ok := payload.(*game.InterfaceClosedEvent); ok && ev.InterfaceID == tanningGroup {
				delete(instance.tanning, ev.Player)
			}
		})
		api.OnPlayerLogout(func(e *plugins.PlayerLogoutEvent) { delete(instance.tanning, e.Player) })
	},
}
