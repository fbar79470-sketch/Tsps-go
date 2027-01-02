// Sellers.SkillCapes.js (278 lines): buying skillcapes from
// the skill masters (Wiki: Cape of Accomplishment).
//
// Most masters sell through their Wiki transcripts: they play
// their "with 99" variant to a player with 99 in the skill,
// and the transcripts' shared conditions ("If the player has
// at least 99,000 coins and enough inventory space:") and
// hand-outs ("an Attack cape and hood") are answered here. A
// cape costs 99,000 coins with its hood free, and is trimmed
// for a player with more than one 99. Hoods are reissued free.
//
// Masters who sell from their shop (Hickton, Aubury, Wizard
// Sinina, Martin Thwait, the Ranging Guild armour salesman)
// open a copy of it with the cape added for a player with 99,
// and a second copy with the trimmed cape for one with more
// than one 99. Buying the cape there needs two free slots, as
// the hood comes with it (rsprox captures).
//
// Upstream registers the shop copies through
// api.registerDefinitionSource("shops", ...), which has no Go
// plugin seam; the copy rows (1600-1609, base stock + cape at
// 99,000, npcInteractions emptied) live in
// data/definitions/shops.json instead.
package skillcapes

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	// sailingPurchasedAttr is SAILING_PURCHASED_ATTRIBUTE.
	sailingPurchasedAttr = "skillcapes:sailing-purchased"
	// sailingPurchasedVarbit is the skillcape_sailing_purchased
	// varbit id, resolved from the rev-242 cache.
	sailingPurchasedVarbit = 19570
	// hoodSlotsMessage is HOOD_SLOTS_MESSAGE.
	hoodSlotsMessage = "Skillcapes come with a free hood, so you need 2 empty inventory slots for each one that you want to buy."
	// blessingStepID is Brother Jered's blessing step.
	blessingStepID = "4VbQ5b"
	// hoodRepeatTicks is HOOD_REPEAT_TICKS: some transcripts
	// both list the hood hand-out and narrate it; one hood
	// per request.
	hoodRepeatTicks = 5
	// skillcapeShopFirstID is DATA.skillcapeShopIds.first.
	skillcapeShopFirstID = 1600
	// unblessedSymbol / holySymbol are ItemIdentifiers
	// UNBLESSED_SYMBOL / HOLY_SYMBOL.
	unblessedSymbol = 1716
	holySymbol      = 1718
)

// sellerMaster is one master name's cape and sale terms
// (MASTERS: master name -> { cape, ...master }).
type sellerMaster struct {
	cape   *cape
	master master
}

// shopMaster is one shop master's copies (SHOP_MASTERS: base
// shop id -> { cape, untrimmed, trimmed } copy ids).
type shopMaster struct {
	cape      *cape
	untrimmed int
	trimmed   int
}

// shopCape is one copy shop's cape (SHOP_CAPES: copy id ->
// { cape, capeId }).
type shopCape struct {
	cape   *cape
	capeID int
}

var (
	sellerMasters = map[string]sellerMaster{}
	shopMasters   = map[int]shopMaster{}
	shopCapes     = map[int]shopCape{}
)

// baseShopIDs are the shop masters' base shops by name, from
// data/definitions/shops.json (upstream reads the same file's
// rows by name in shopCopies).
var baseShopIDs = map[string]int{
	"Aaron's Archery Appendages.":      1000,
	"Aubury's Rune Shop.":              1028,
	"Hickton's Archery Emporium.":      1166,
	"Magic Guild Store (Mystic Robes)": 1226,
	"Martin Thwait's Lost and Found.":  1228,
}

func init() { buildSellers() }

// buildSellers is buildMasters + the shopCopies mapping: the
// skillcape copies of each shop master's shop, [untrimmed,
// trimmed] per base shop, ids from skillcapeShopFirstID in
// cape order. A master whose base shop is unknown is skipped
// without consuming copy ids, as upstream.
func buildSellers() {
	sellerMasters = map[string]sellerMaster{}
	shopMasters = map[int]shopMaster{}
	shopCapes = map[int]shopCape{}
	copyID := skillcapeShopFirstID
	for i := range capes {
		c := &capes[i]
		for name, m := range c.Masters {
			sellerMasters[name] = sellerMaster{cape: c, master: m}
		}
		// Masters iterate in data order upstream; each cape
		// has at most one shop master, so map order cannot
		// change the copy ids.
		for _, m := range c.Masters {
			if m.Shop == "" {
				continue
			}
			baseID, ok := baseShopIDs[m.Shop]
			if !ok {
				continue
			}
			ids := []int{}
			for _, capeID := range []int{c.Cape, c.Trimmed} {
				shopCapes[copyID] = shopCape{cape: c, capeID: capeID}
				ids = append(ids, copyID)
				copyID++
			}
			shopMasters[baseID] = shopMaster{cape: c, untrimmed: ids[0], trimmed: ids[1]}
		}
	}
}

func coins(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(game.CoinsItemID)
}

// hasRoom: the cape and hood need two slots, one of which the
// coins free if they are all spent.
func hasRoom(p *game.Player) bool {
	free := p.Inventory().GetFreeSlots()
	if coins(p) == price {
		free++
	}
	return free >= 2
}

// mastered reports 99 in the cape's skill.
func mastered(p *game.Player, c *cape) bool {
	return baseLevel(p, c.SkillKey) >= maxLevel
}

// capeFor is the cape this player is sold: trimmed once they
// have more than one 99.
func capeFor(p *game.Player, c *cape) int {
	if count99s(p) > 1 {
		return c.Trimmed
	}
	return c.Cape
}

// owns reports any of ids carried, worn or banked.
func owns(p *game.Player, ids ...int) bool {
	containers := []game.Container{p.Inventory(), p.Equipment()}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil {
			containers = append(containers, bank)
		}
	}
	for _, container := range containers {
		if container == nil {
			continue
		}
		for _, id := range ids {
			if id > 0 && container.ContainsNumber(id) {
				return true
			}
		}
	}
	return false
}

func ownsCape(p *game.Player, c *cape) bool {
	return owns(p, c.Cape, c.Trimmed, c.Worn, c.TrimmedWorn)
}

// masterFor finds the seller by NPC definition name.
func masterFor(name string) (sellerMaster, bool) {
	m, ok := sellerMasters[name]
	return m, ok
}

// sellerVariant is Sellers.sellerVariant: which transcript
// variant a master plays.
func (s *state) sellerVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.Definition == nil {
		return nil
	}
	m, ok := masterFor(ctx.Definition.Name())
	if !ok {
		return nil
	}
	if !mastered(ctx.Player, m.cape) {
		return plugins.DialogueVariant(m.master.Without99)
	}
	if m.master.Bought != "" &&
		ctx.Player.GetAttribute(sailingPurchasedAttr) == true {
		return plugins.DialogueVariant(m.master.Bought)
	}
	return plugins.DialogueVariant(m.master.With99)
}

// carriesUnblessed: Brother Jered also blesses an unblessed
// symbol into a holy symbol. The transcript marks the blessing
// itself "unavailable" and says no Prayer level for it, so a
// player carrying one is offered it instead of the plain
// Prayer branch.
func carriesUnblessed(p *game.Player, c *cape) bool {
	return c.SkillKey == "PRAYER" && p.Inventory().ContainsNumber(unblessedSymbol)
}

func bless(p *game.Player) {
	inventory := p.Inventory()
	if !inventory.ContainsNumber(unblessedSymbol) {
		return
	}
	inventory.DeleteNumber(unblessedSymbol, 1)
	inventory.Adds(holySymbol, 1)
}

// sellerConditions are the transcripts' shared conditions,
// most specific first (CONDITIONS): each pattern's answer
// gets the player and cape.
var sellerConditions = []struct {
	pattern *regexp.Regexp
	answer  func(p *game.Player, c *cape) bool
}{
	{regexp.MustCompile(`(?i)pvp arena world|pvp world|deadman world`),
		func(*game.Player, *cape) bool { return false }},
	{regexp.MustCompile(`(?i)has 99 \w+, an? .*cape, but no hood`),
		func(p *game.Player, c *cape) bool {
			return mastered(p, c) && ownsCape(p, c) && !owns(p, c.Hood)
		}},
	{regexp.MustCompile(`(?i)(?:at least 99,000 coins|the money) but (?:not enough inventory space|does?e?s not have two free)|at least 99,000 coins without two free`),
		func(p *game.Player, c *cape) bool { return coins(p) >= price && !hasRoom(p) }},
	{regexp.MustCompile(`(?i)(?:at least 99,000 coins|enough money) and (?:enough inventory space|two free inventory spaces)`),
		func(p *game.Player, c *cape) bool { return coins(p) >= price && hasRoom(p) }},
	{regexp.MustCompile(`(?i)does not have at least 99,000 coins|doesn't have 99,000 coins|does not have enough money|doesn't have enough (?:coins|gold)`),
		func(p *game.Player, c *cape) bool { return coins(p) < price }},
	{regexp.MustCompile(`(?i)does not have two free inventory spaces|does not have enough inventory space`),
		func(p *game.Player, c *cape) bool { return !hasRoom(p) }},
	{regexp.MustCompile(`(?i)has no (?:free )?inventory spaces?|does not have a free inventory space`),
		func(p *game.Player, c *cape) bool { return p.Inventory().GetFreeSlots() == 0 }},
	{regexp.MustCompile(`(?i)has at least (?:one|1) free inventory space`),
		func(p *game.Player, c *cape) bool { return p.Inventory().GetFreeSlots() > 0 }},
	{regexp.MustCompile(`(?i)carrying an unblessed symbol`), carriesUnblessed},
	{regexp.MustCompile(`(?i)(?:does not|doesn't) have 99 \w+`),
		func(p *game.Player, c *cape) bool {
			return !mastered(p, c) && !carriesUnblessed(p, c)
		}},
	{regexp.MustCompile(`(?i)has 99 \w+`),
		func(p *game.Player, c *cape) bool { return mastered(p, c) }},
	{regexp.MustCompile(`(?i)(?:does not|doesn't) have an? (?:skillcape|\w+ cape)|does not have a skillcape of`),
		func(p *game.Player, c *cape) bool { return !ownsCape(p, c) }},
	{regexp.MustCompile(`(?i)has an? (?:skillcape|\w+ cape)|has a skillcape of|already bought a skillcape before`),
		func(p *game.Player, c *cape) bool { return ownsCape(p, c) }},
}

// sellerCondition is Sellers.sellerCondition.
func (s *state) sellerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.Definition == nil {
		return nil
	}
	m, ok := masterFor(event.Definition.Name())
	if !ok {
		return nil
	}
	for _, condition := range sellerConditions {
		if condition.pattern.MatchString(event.Text) {
			return plugins.BoolPtr(condition.answer(event.Player, m.cape))
		}
	}
	return nil
}

// sell sells the cape and its free hood, if the player still
// can pay and carry them.
func (s *state) sell(p *game.Player, c *cape) bool {
	inventory := p.Inventory()
	if coins(p) < price || !hasRoom(p) {
		return false
	}
	inventory.DeleteNumber(game.CoinsItemID, price)
	inventory.Adds(capeFor(p, c), 1)
	inventory.Adds(c.Hood, 1)
	if c.SkillKey == "SAILING" {
		p.SetAttribute(sailingPurchasedAttr, true)
		s.syncSailingVarbit(p)
	}
	return true
}

// giveHood reissues the hood free, once per request window.
func (s *state) giveHood(p *game.Player, c *cape) {
	now := s.cycle()
	s.mu.Lock()
	if s.lastHood == nil {
		s.lastHood = make(map[*game.Player]int64)
	}
	last, seen := s.lastHood[p]
	if seen && now-last < hoodRepeatTicks {
		s.mu.Unlock()
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		s.mu.Unlock()
		return
	}
	s.lastHood[p] = now
	s.mu.Unlock()
	p.Inventory().Adds(c.Hood, 1)
}

var (
	capeAndHoodRe = regexp.MustCompile(`(?i)cape and (?:\w+ )?hood|buy a \w+ skillcape from`)
	hoodRe        = regexp.MustCompile(`(?i)hands you another hood|\bhood\.?$`)
	capeWordRe    = regexp.MustCompile(`(?i)cape`)
	skillcapeRe   = regexp.MustCompile(`(?i)skillcape`)
	coinsLineRe   = regexp.MustCompile(`(?i)^99,000 coins$`)
)

// sellerAction is Sellers.sellerAction: the transcripts'
// hand-outs ("an Attack cape and hood", "a Cooking hood",
// "... hands you another hood").
func (s *state) sellerAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	m, found := masterFor(event.DefinitionName)
	if found && event.StepID == blessingStepID && m.cape.SkillKey == "PRAYER" {
		bless(event.Player)
		event.Handled = true
		return
	}
	if !found {
		return
	}
	text := event.Text
	// A narrated message still shows; only actions are marked
	// handled so the branch carries on.
	handled := event.Kind != "message"
	switch {
	case capeAndHoodRe.MatchString(text):
		sold := s.sell(event.Player, m.cape)
		// Brass Hand Harry's transcript narrates the sale
		// without checking coins or space.
		if !sold && event.Kind == "message" {
			if coins(event.Player) < price {
				event.Player.SendMessage("You don't have enough coins.")
			} else {
				event.Player.SendMessage("You don't have enough inventory space.")
			}
			event.Handled = true
			return
		}
		event.Handled = handled
	case hoodRe.MatchString(text) &&
		!capeWordRe.MatchString(skillcapeRe.ReplaceAllString(text, "")):
		s.giveHood(event.Player, m.cape)
		event.Handled = handled
	case coinsLineRe.MatchString(strings.TrimSpace(text)):
		// Ignatius Vulcan's transcript lists the payment on
		// its own; the hand-out takes it.
		event.Handled = true
	}
}

// sellerLine is Sellers.sellerLine: a few transcripts (Master
// Crafter) narrate the sale and the hood with no hand-out
// step, so the master's saleLine / hoodLine stand in for it.
func (s *state) sellerLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	m, found := masterFor(event.DefinitionName)
	if !found {
		return
	}
	if m.master.SaleLine != "" && event.Text == m.master.SaleLine {
		s.sell(event.Player, m.cape)
	} else if m.master.HoodLine != "" && event.Text == m.master.HoodLine &&
		ownsCape(event.Player, m.cape) {
		s.giveHood(event.Player, m.cape)
	}
}

// syncSailingVarbit sends the sailing-purchased varbit.
func (s *state) syncSailingVarbit(p *game.Player) {
	id := sailingPurchasedVarbit
	if s != nil && s.defs != nil {
		if resolved, ok, err := s.defs.GetVarbitId("skillcape_sailing_purchased"); err == nil && ok {
			id = resolved
		}
	}
	value := 0
	if p.GetAttribute(sailingPurchasedAttr) == true {
		value = 1
	}
	sendVarbit(p, id, value)
}

// --- Shop masters -------------------------------------------------

// openSkillcapeShop is Sellers.openSkillcapeShop: a shop
// master's own shop opens its skillcape copy for a player
// with 99, vetoing the original. When the copy cannot open
// (its definition is not supplied yet — see the file header)
// the original opens as usual.
func (s *state) openSkillcapeShop(event *plugins.CanShopEvent) {
	if event == nil || event.Player == nil || !event.HasShopID {
		return
	}
	master, ok := shopMasters[event.ShopID]
	if !ok || !mastered(event.Player, master.cape) {
		return
	}
	copyID := master.untrimmed
	if count99s(event.Player) > 1 {
		copyID = master.trimmed
	}
	if s.openShop(event.Player, copyID) {
		event.Allow = plugins.BoolPtr(false)
	}
}

// openShop opens a shop through the test seam or the installed
// ShopManager.
func (s *state) openShop(p *game.Player, shopID int) bool {
	if s.openShopFn != nil {
		return s.openShopFn(p, shopID)
	}
	if s.api == nil || s.api.Core() == nil {
		return false
	}
	manager := s.api.Core().ShopManager()
	if manager == nil {
		return false
	}
	return manager.Open(p, shopID, true)
}

// limitCapePurchase is Sellers.limitCapePurchase: the hood
// comes free with the cape, so each cape bought needs two
// free slots.
func (s *state) limitCapePurchase(payload any) {
	limit, ok := payload.(*game.ShopBuyLimitEvent)
	if !ok || limit == nil || limit.Player == nil {
		return
	}
	shop, found := shopCapes[limit.ShopID]
	if !found || limit.ItemID != shop.capeID {
		return
	}
	affordable := limit.Player.Inventory().GetFreeSlots() / 2
	if affordable < limit.Limit {
		limit.Limit = affordable
		limit.Message = hoodSlotsMessage
	}
}

// hoodWithCape is Sellers.hoodWithCape: the free hood lands
// with each cape bought from a copy shop.
func (s *state) hoodWithCape(payload any) {
	event, ok := payload.(*game.ShopPurchaseEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	shop, found := shopCapes[event.ShopID]
	if !found || event.ItemID != shop.capeID {
		return
	}
	event.Player.Inventory().Adds(shop.cape.Hood, event.Amount)
}

// attachSellers wires the Sellers unit (attachSellers). The
// definition-source registration for the shop copies has no
// Go seam yet (file header).
func attachSellers(s *state) {
	if s == nil || s.api == nil {
		return
	}
	api := s.api
	api.PersistAttribute(sailingPurchasedAttr, false)
	api.OnNpcDialogueVariant(s.sellerVariant)
	api.OnNpcDialogueCondition(s.sellerCondition)
	api.OnCustomEvent(plugins.NpcDialogueActionEventName, s.sellerAction)
	api.OnCustomEvent(plugins.NpcDialogueLineEventName, s.sellerLine)
	api.OnCanShop(s.openSkillcapeShop)
	api.OnCustomEvent(plugins.ShopBuyLimitEventName, s.limitCapePurchase)
	api.OnCustomEvent(plugins.ShopPurchaseEventName, s.hoodWithCape)
	// Quest dialogue sellers (Mudfoot's Defence cape) ask
	// by skill key instead of playing a master transcript.
	api.OnCustomEvent("skillcapes:buy", s.buyEvent)
	api.OnCustomEvent("skillcapes:hood", s.hoodEvent)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			s.syncSailingVarbit(event.Player)
		}
	})
}

// buyEvent answers skillcapes:buy ({player, skill}): the
// same 99 / 99,000-coin / room sale as a master's, with
// the refusal surfaced (no transcript conditions here).
func (s *state) buyEvent(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	key, _ := m["skill"].(string)
	c := capeBySkill[strings.ToUpper(key)]
	if p == nil || c == nil || p.Inventory() == nil {
		return
	}
	switch {
	case !mastered(p, c):
		p.SendMessage("You need level 99 in that skill to buy its cape.")
	case coins(p) < price:
		p.SendMessage("You don't have enough coins.")
	case !hasRoom(p):
		p.SendMessage("You don't have enough inventory space.")
	default:
		m["handled"] = s.sell(p, c)
	}
}

// hoodEvent answers skillcapes:hood ({player, skill}):
// a free replacement hood for a cape owner.
func (s *state) hoodEvent(payload any) {
	m, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := m["player"].(*game.Player)
	key, _ := m["skill"].(string)
	c := capeBySkill[strings.ToUpper(key)]
	if p == nil || c == nil || p.Inventory() == nil {
		return
	}
	if !ownsCape(p, c) {
		p.SendMessage("You need the cape before you can have another hood.")
		return
	}
	if p.Inventory().GetFreeSlots() == 0 {
		p.SendMessage("You don't have enough inventory space.")
		return
	}
	s.giveHood(p, c)
	m["handled"] = true
}
