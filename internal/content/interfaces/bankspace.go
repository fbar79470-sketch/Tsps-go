package interfaces

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// BankSpace (BankSpace.plugin.js, 344 lines + data/
// bank-space.json transcribed below): bank capacity (900
// members / 400 free-to-play, +20 Bank PIN, +40 Jagex
// Account, +50 per bought block) answered on bank:capacity,
// the capacity text/tooltip on bank:opened, the full-bank
// PIN hint on bank:full, and buying blocks from a Banker
// through the menu_new list (947) and transcript hooks.

const (
	bankSpaceBlocksVarbit = 13119
	bankSpaceBlocksAttr   = "bank-space:blocks"
	bankSpaceTarget       = "Bank space purchase"
	bankSpaceUltimateCond = "If the player is an Ultimate Ironman:"

	bankSpaceMainModal   = (161 << 16) | 16
	bankSpaceChatbox     = (162 << 16) | 568
	bankSpaceMenuGroup   = 947
	bankSpaceMenuText    = 9
	bankSpaceMenuScript  = 9142
	bankSpaceMenuLast    = 512
	bankSpaceMainOpen    = 2524
	bankSpaceRestore     = 2158
	bankSpaceCapacityLay = (12 << 16) | 7
	bankSpaceCapacityTxt = (12 << 16) | 8
	bankSpaceTooltipUID  = (12 << 16) | 111
	bankSpaceTooltipScr  = 1495
	bankSpaceCoinsID     = 995
)

// bank-space.json, transcribed.
var bankSpaceData = struct {
	members, freeToPlay, pin, jagexAccount int
	slotsPerBlock                          int
	blockCosts                             []int
	purchaseSound                          int
	fullWithoutPin                         string
	tooltip                                map[string]string
	bankerAfter                            []string
	bankerChoice                           string
	bankerUltimate                         string
	bankerUltimateReply                    string
	bankerOffer                            string
	dialogue                               map[string]string
	expressions                            map[string]int
}{
	members: 900, freeToPlay: 400, pin: 20, jagexAccount: 40,
	slotsPerBlock:  50,
	blockCosts:     []int{1000000, 2000000, 5000000, 10000000, 20000000, 50000000, 100000000, 200000000, 500000000},
	purchaseSound:  2114,
	fullWithoutPin: "Set a Bank PIN to unlock more bank space.",
	tooltip: map[string]string{
		"members":      "Members' capacity: [slots]",
		"freeToPlay":   "Free-to-play capacity: [slots]",
		"purchased":    "+[slots] that you've purchased.",
		"forSale":      "A banker can sell you up to [slots] more.",
		"pinMissing":   "Set a PIN for [slots] more.",
		"pinSet":       "+[slots] for having a Bank PIN.",
		"jagexAccount": "+[slots] as a Jagex Account.",
	},
	bankerAfter: []string{
		"I'd like to access my bank account, please.",
		"I'd like to check my PIN settings.",
		"I'd like to collect items.",
	},
	bankerChoice:        "I'd like to buy more bank slots.",
	bankerUltimate:      "Why? You don't use the bank.",
	bankerUltimateReply: "Oh yeah... Never mind then.",
	bankerOffer:         "I can sell you up to [number] additional bank slots in sets of 50. How many are you interested in buying?",
	dialogue: map[string]string{
		"offerLine":    "I can sell you up to [number] additional bank slots",
		"offer":        "I can sell you up to [slots] additional bank slots in sets of 50. How many are you interested in buying?",
		"menuTitle":    "How many do you wish to purchase?",
		"option":       "[slots] slots ([coins] coins)",
		"otherOptions": "Do I have any other options for extra bank space?",
		"cancel":       "(Cancel)",
		"choose":       "[slots] slots please.",
		"cost":         "Buying [slots] additional bank slots will cost [coins] coins. Be warned, this purchase is not reversible. Are you happy to proceed?",
		"tooPoor":      "Oh... I don't seem to have enough money for that. Never mind.",
		"confirmTitle": "Buy [slots] bank slots for [coins] coins?",
		"yes":          "Yes.",
		"no":           "No.",
		"accept":       "Yes, I'm happy with that.",
		"changedMind":  "Actually, I've changed my mind.",
		"added":        "Your additional bank slots have been added.",
		"allFree":      "I'm afraid not! You've already got as much bank space as you can obtain without purchase.",
		"pinHint":      "I'm not supposed to tell you this, but you can obtain more bank space by setting up a PIN.",
	},
	expressions: map[string]int{
		"offer": 568, "choose": 567, "cost": 569, "tooPoor": 576,
		"accept": 567, "added": 567, "otherOptions": 554,
		"pinHint": 593, "changedMind": 575,
	},
}

var bankSpaceFillPattern = regexp.MustCompile(`\[(\w+)\]`)

func bankSpaceFill(text string, values map[string]string) string {
	return bankSpaceFillPattern.ReplaceAllStringFunc(text, func(whole string) string {
		key := bankSpaceFillPattern.FindStringSubmatch(whole)[1]
		if value, ok := values[key]; ok {
			return value
		}
		return whole
	})
}

// bankSpaceCoins is toLocaleString("en-US").
func bankSpaceCoins(amount int) string { return formatCoins64(int64(amount)) }

func formatCoins64(amount int64) string {
	text := strconv.FormatInt(amount, 10)
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	var out []byte
	for i, digit := range []byte(text) {
		if i > 0 && (len(text)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digit)
	}
	if negative {
		return "-" + string(out)
	}
	return string(out)
}

func bankSpaceBlocks(p *game.Player) int {
	bought, _ := attrInt(p.GetAttribute(bankSpaceBlocksAttr))
	return clampInt(bought, 0, len(bankSpaceData.blockCosts))
}

func (s *state) bankSpaceHasPin(p *game.Player) bool {
	query := map[string]any{"player": p, "set": false}
	s.emit("bank-pin:status", query)
	return query["set"] == true
}

func (s *state) bankSpaceBase() int {
	if s.isMembersWorld() {
		return bankSpaceData.members
	}
	return bankSpaceData.freeToPlay
}

func (s *state) bankSpaceCapacityOf(p *game.Player) int {
	capacity := s.bankSpaceBase() + bankSpaceBlocks(p)*bankSpaceData.slotsPerBlock +
		bankSpaceData.jagexAccount
	if s.bankSpaceHasPin(p) {
		capacity += bankSpaceData.pin
	}
	return capacity
}

func bankSpaceCostOf(p *game.Player, count int) int {
	next := bankSpaceBlocks(p)
	cost := 0
	for i := next; i < next+count && i < len(bankSpaceData.blockCosts); i++ {
		cost += bankSpaceData.blockCosts[i]
	}
	return cost
}

func bankSpaceForSale(p *game.Player) int {
	return (len(bankSpaceData.blockCosts) - bankSpaceBlocks(p)) * bankSpaceData.slotsPerBlock
}

func (s *state) bankSpaceTooltip(p *game.Player) string {
	lines := bankSpaceData.tooltip
	base := lines["freeToPlay"]
	if s.isMembersWorld() {
		base = lines["members"]
	}
	parts := []string{bankSpaceFill(base, map[string]string{"slots": strconv.Itoa(s.bankSpaceBase())})}
	if bought := bankSpaceBlocks(p) * bankSpaceData.slotsPerBlock; bought > 0 {
		parts = append(parts, bankSpaceFill(lines["purchased"], map[string]string{"slots": strconv.Itoa(bought)}))
	}
	if forSale := bankSpaceForSale(p); forSale > 0 {
		parts = append(parts, bankSpaceFill(lines["forSale"], map[string]string{"slots": strconv.Itoa(forSale)}))
	}
	pinLine := lines["pinMissing"]
	if s.bankSpaceHasPin(p) {
		pinLine = lines["pinSet"]
	}
	parts = append(parts, bankSpaceFill(pinLine, map[string]string{"slots": strconv.Itoa(bankSpaceData.pin)}))
	parts = append(parts, bankSpaceFill(lines["jagexAccount"], map[string]string{"slots": strconv.Itoa(bankSpaceData.jagexAccount)}))
	return strings.Join(parts, "<br>")
}

func (s *state) bankSpaceOpened(p *game.Player) {
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sender.SendString(strconv.Itoa(game.BankCapacity(p)), bankSpaceCapacityTxt)
	sender.SendClientScript(bankSpaceTooltipScr,
		game.ClientScriptString(s.bankSpaceTooltip(p)),
		game.ClientScriptInt(bankSpaceCapacityLay),
		game.ClientScriptInt(bankSpaceTooltipUID))
}

// bankSpaceChoice is the Banker transcript's bank-slots
// choice, as a menu option node.
func bankSpaceChoice() definition.DialogueOptionStep {
	return definition.DialogueOptionStep{
		Text: bankSpaceData.bankerChoice,
		Steps: []definition.DialogueStep{
			{PlayerText: bankSpaceData.bankerChoice, HasPlayer: true},
			{Type: "condition", Text: bankSpaceUltimateCond, HasText: true, HasSteps: true, Steps: []definition.DialogueStep{
				{NPCText: bankSpaceData.bankerUltimate, HasNPC: true},
				{PlayerText: bankSpaceData.bankerUltimateReply, HasPlayer: true},
				{Type: "end"},
			}},
			{NPCText: bankSpaceData.bankerOffer, HasNPC: true},
			{Type: "action", Action: "open_interface", Target: bankSpaceTarget},
		},
	}
}

// bankSpaceBankerMenu inserts the choice into a banker's
// menu that lacks it, after the collect line.
func bankSpaceBankerMenu(notice *game.NpcDialogueMenuEvent) {
	options := notice.Options
	if len(options) >= 5 {
		return
	}
	texts := make([]string, len(options))
	for i, option := range options {
		texts[i] = option.Text
		if option.Text == bankSpaceData.bankerChoice {
			return
		}
	}
	start := -1
	for i, text := range texts {
		if text == bankSpaceData.bankerAfter[0] {
			start = i
			break
		}
	}
	if start < 0 {
		return
	}
	for offset, want := range bankSpaceData.bankerAfter {
		if start+offset >= len(texts) || texts[start+offset] != want {
			return
		}
	}
	at := start + len(bankSpaceData.bankerAfter)
	merged := append([]definition.DialogueOptionStep{}, options[:at]...)
	merged = append(merged, bankSpaceChoice())
	merged = append(merged, options[at:]...)
	notice.Options = merged
}

type bankSpaceNpc struct {
	id   int
	name string
}

func (s *state) bankSpaceOpenMenu(p *game.Player, npc bankSpaceNpc) {
	dialogue := bankSpaceData.dialogue
	type line struct {
		text string
		act  func()
	}
	lines := []line{}
	remaining := len(bankSpaceData.blockCosts) - bankSpaceBlocks(p)
	for count := 1; count <= remaining; count++ {
		slots := count * bankSpaceData.slotsPerBlock
		cost := bankSpaceCostOf(p, count)
		lines = append(lines, line{
			bankSpaceFill(dialogue["option"], map[string]string{
				"slots": strconv.Itoa(slots), "coins": bankSpaceCoins(cost)}),
			func() { s.bankSpaceChoose(p, npc, slots, cost) },
		})
	}
	if len(lines) > 0 {
		lines = append(lines, line{"", nil})
	}
	lines = append(lines, line{dialogue["otherOptions"], func() { s.bankSpaceOtherOptions(p, npc) }})
	lines = append(lines, line{dialogue["cancel"], func() {
		s.bankSpaceSay(p, npc, []bankSpaceLine{{true, dialogue["changedMind"], bankSpaceData.expressions["changedMind"]}})
	}})
	// Live numbers the spacer too, so its "other options"
	// and "(Cancel)" answer each other's pick: the action
	// list is the non-blank lines in order.
	actions := []func(){}
	texts := []string{}
	for _, entry := range lines {
		texts = append(texts, entry.text)
		if entry.text != "" {
			actions = append(actions, entry.act)
		}
	}
	s.mu.Lock()
	s.bankSpaceMenus[p] = actions
	s.mu.Unlock()
	p.SetInterfaceId(bankSpaceMenuGroup)
	sender := senderOf(p)
	if sender == nil {
		return
	}
	sendWidgetInts(p, bankSpaceMainOpen, -1, -1)
	sender.SendSubInterface(bankSpaceMainModal, bankSpaceMenuGroup, 0)
	sender.SendClientScript(bankSpaceMenuScript,
		game.ClientScriptString(dialogue["menuTitle"]),
		game.ClientScriptString(strings.Join(texts, "|")),
		game.ClientScriptInt(0), game.ClientScriptInt(-1),
		game.ClientScriptInt(0), game.ClientScriptInt(0))
	sender.SendInterfaceFlagsRange((bankSpaceMenuGroup<<16)|bankSpaceMenuText, 0, bankSpaceMenuLast, 1)
	sender.CloseSubInterface(bankSpaceChatbox)
}

func (s *state) bankSpacePick(event *plugins.InterfaceActionClickEvent) {
	p := event.Player
	if !event.HasGroupID || event.GroupID != bankSpaceMenuGroup ||
		!event.HasChildID || event.ChildID != bankSpaceMenuText {
		return
	}
	s.mu.Lock()
	actions, ok := s.bankSpaceMenus[p]
	s.mu.Unlock()
	if !ok {
		return
	}
	event.Handled = true
	if event.Action < 0 || event.Action >= len(actions) || actions[event.Action] == nil {
		return
	}
	act := actions[event.Action]
	s.mu.Lock()
	delete(s.bankSpaceMenus, p)
	s.mu.Unlock()
	sendWidgetInts(p, bankSpaceRestore)
	act()
	if sender := senderOf(p); sender != nil {
		sender.CloseSubInterface(bankSpaceMainModal)
	}
	if p.GetInterfaceId() == bankSpaceMenuGroup {
		p.SetInterfaceId(-1)
	}
}

// bankSpaceLine is one spoken line: the player or the npc.
type bankSpaceLine struct {
	player     bool
	text       string
	expression int
}

type bankSpaceActionFunc func()

func (fn bankSpaceActionFunc) Execute() { fn() }

func (s *state) bankSpaceSay(p *game.Player, npc bankSpaceNpc, lines []bankSpaceLine) {
	s.bankSpaceChain(p, npc, lines, nil)
}

func (s *state) bankSpaceChain(p *game.Player, npc bankSpaceNpc, lines []bankSpaceLine, then func()) {
	builder := game.NewDialogueChainBuilder()
	for index, line := range lines {
		if line.player {
			builder.Add(game.NewPlayerDialogue(index, line.text).
				WithExpression(game.DialogueExpression(line.expression)))
		} else {
			dialogue := game.NewNpcDialogue(index, npc.id, line.text).
				WithExpression(game.DialogueExpression(line.expression))
			if npc.name != "" {
				dialogue.WithSpeakerName(npc.name)
			}
			builder.Add(dialogue)
		}
	}
	if then != nil {
		builder.Add(game.NewActionDialogue(len(lines), bankSpaceActionFunc(then)))
	} else {
		builder.Add(game.NewEndDialogue(len(lines)))
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(builder)
	}
}

// bankSpaceTabs is every bank tab but the search tab.
func bankSpaceTabs(p *game.Player) []*game.Bank {
	tabs := []*game.Bank{}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if tab != game.BankSearchTabIndex {
			if bank := p.Bank(tab); bank != nil {
				tabs = append(tabs, bank)
			}
		}
	}
	return tabs
}

// bankSpaceAvailableCoins: the inventory's and the bank's.
func bankSpaceAvailableCoins(p *game.Player) int {
	total := p.Inventory().GetAmount(bankSpaceCoinsID)
	for _, bank := range bankSpaceTabs(p) {
		total += bank.GetAmount(bankSpaceCoinsID)
	}
	return total
}

func (s *state) bankSpaceChoose(p *game.Player, npc bankSpaceNpc, slots, cost int) {
	dialogue, expressions := bankSpaceData.dialogue, bankSpaceData.expressions
	values := map[string]string{"slots": strconv.Itoa(slots), "coins": bankSpaceCoins(cost)}
	s.bankSpaceChain(p, npc, []bankSpaceLine{
		{true, bankSpaceFill(dialogue["choose"], values), expressions["choose"]},
		{false, bankSpaceFill(dialogue["cost"], values), expressions["cost"]},
	}, func() {
		if bankSpaceAvailableCoins(p) < cost {
			s.bankSpaceSay(p, npc, []bankSpaceLine{{true, dialogue["tooPoor"], expressions["tooPoor"]}})
			return
		}
		builder := game.NewDialogueChainBuilder()
		builder.Add(game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
			if int(option) == 1 {
				s.bankSpaceAccept(p, npc, slots, cost)
			} else {
				s.bankSpaceSay(p, npc, []bankSpaceLine{{true, dialogue["changedMind"], expressions["changedMind"]}})
			}
		}), dialogue["yes"], dialogue["no"]).SetTitle(bankSpaceFill(dialogue["confirmTitle"], values)))
		if manager := p.GetDialogueManager(); manager != nil {
			manager.StartDialogues(builder)
		}
	})
}

func (s *state) bankSpaceAccept(p *game.Player, npc bankSpaceNpc, slots, cost int) {
	dialogue, expressions := bankSpaceData.dialogue, bankSpaceData.expressions
	s.bankSpaceChain(p, npc, []bankSpaceLine{
		{true, dialogue["accept"], expressions["accept"]},
	}, func() {
		// The coins are checked again: the purchase happens
		// on continuing past the answer.
		if bankSpaceAvailableCoins(p) < cost ||
			bankSpaceCostOf(p, slots/bankSpaceData.slotsPerBlock) != cost {
			s.bankSpaceSay(p, npc, []bankSpaceLine{{true, dialogue["tooPoor"], expressions["tooPoor"]}})
			return
		}
		s.bankSpacePurchase(p, slots/bankSpaceData.slotsPerBlock, cost)
		s.bankSpaceSay(p, npc, []bankSpaceLine{{false, dialogue["added"], expressions["added"]}})
	})
}

func (s *state) bankSpacePurchase(p *game.Player, count, cost int) {
	fromInventory := cost
	if held := p.Inventory().GetAmount(bankSpaceCoinsID); held < fromInventory {
		fromInventory = held
	}
	if fromInventory > 0 {
		p.Inventory().DeleteNumber(bankSpaceCoinsID, fromInventory)
	}
	p.Inventory().RefreshItems()
	fromBank := cost - fromInventory
	if fromBank > 0 {
		for _, bank := range bankSpaceTabs(p) {
			take := bank.GetAmount(bankSpaceCoinsID)
			if take > fromBank {
				take = fromBank
			}
			if take > 0 {
				bank.DeleteNumber(bankSpaceCoinsID, take)
			}
			fromBank -= take
		}
		if game.BankIsOpen(p) {
			if bank := p.Bank(game.BankCurrentTab(p)); bank != nil {
				bank.RefreshItems()
			}
		}
	}
	bought := bankSpaceBlocks(p) + count
	p.SetAttribute(bankSpaceBlocksAttr, bought)
	sendVarbit(p, bankSpaceBlocksVarbit, bought)
	if sender := senderOf(p); sender != nil {
		sender.SendSound(bankSpaceData.purchaseSound, 0, 0)
	}
	s.mu.Lock()
	save := s.saveRequester
	s.mu.Unlock()
	if save != nil {
		save(p, "bank-space-purchase")
	}
}

func (s *state) bankSpaceOtherOptions(p *game.Player, npc bankSpaceNpc) {
	dialogue, expressions := bankSpaceData.dialogue, bankSpaceData.expressions
	answer := bankSpaceLine{false, dialogue["pinHint"], expressions["pinHint"]}
	if s.bankSpaceHasPin(p) {
		answer = bankSpaceLine{false, dialogue["allFree"], 0}
	}
	s.bankSpaceChain(p, npc, []bankSpaceLine{
		{true, dialogue["otherOptions"], expressions["otherOptions"]},
		answer,
		{false, bankSpaceFill(dialogue["offer"], map[string]string{
			"slots": strconv.Itoa(bankSpaceForSale(p))}), expressions["offer"]},
	}, func() { s.bankSpaceOpenMenu(p, npc) })
}

// BankSpacePlugin is the BankSpace entry.
var BankSpacePlugin = plugins.Plugin{
	Name:        "BankSpace",
	Description: "Bank capacity: 900 slots for members, bonuses from a PIN, and extra slots bought from a Banker with coins.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(bankSpaceBlocksAttr, 0)
		api.OnCustomEvent("bank:capacity", func(payload any) {
			if event, ok := payload.(*game.BankCapacityEvent); ok && event.Player != nil {
				event.Capacity = shared.bankSpaceCapacityOf(event.Player)
			}
		})
		api.OnCustomEvent("bank:full", func(payload any) {
			if event, ok := payload.(*game.BankFullEvent); ok && event.Player != nil {
				if !shared.bankSpaceHasPin(event.Player) {
					event.Message = bankSpaceData.fullWithoutPin
				}
			}
		})
		api.OnCustomEvent("bank:opened", func(payload any) {
			switch event := payload.(type) {
			case game.BankOpenedEvent:
				if event.Player != nil {
					shared.bankSpaceOpened(event.Player)
				}
			case *game.BankOpenedEvent:
				if event != nil && event.Player != nil {
					shared.bankSpaceOpened(event.Player)
				}
			}
		})
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) {
			sendVarbit(e.Player, bankSpaceBlocksVarbit, bankSpaceBlocks(e.Player))
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event.Text != bankSpaceUltimateCond {
				return nil
			}
			query := map[string]any{"player": event.Player, "mode": "none"}
			shared.emit("ironman:mode", query)
			ultimate := query["mode"] == "ultimate"
			return &ultimate
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event.Player == nil {
				return
			}
			if !strings.HasPrefix(event.Text, bankSpaceData.dialogue["offerLine"]) {
				return
			}
			event.Text = bankSpaceFill(bankSpaceData.dialogue["offer"], map[string]string{
				"slots": strconv.Itoa(bankSpaceForSale(event.Player))})
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event.Player == nil {
				return
			}
			if event.Action != "open_interface" || event.Target != bankSpaceTarget {
				return
			}
			event.Handled = true
			// A new current dialogue (none) tells transcript
			// playback to stop here.
			if manager := event.Player.GetDialogueManager(); manager != nil {
				manager.Reset()
			}
			shared.bankSpaceOpenMenu(event.Player, bankSpaceNpc{id: event.NPCID, name: event.DefinitionName})
		})
		api.OnCustomEvent("npc-dialogue:menu", func(payload any) {
			if notice, ok := payload.(*game.NpcDialogueMenuEvent); ok && notice != nil {
				bankSpaceBankerMenu(notice)
			}
		})
		api.OnInterfaceActionClick(shared.bankSpacePick)
		api.OnCustomEvent("interface:closed", func(payload any) {
			event, ok := payload.(game.InterfaceClosedEvent)
			if !ok || event.Player == nil || event.InterfaceID != bankSpaceMenuGroup {
				return
			}
			shared.mu.Lock()
			delete(shared.bankSpaceMenus, event.Player)
			shared.mu.Unlock()
		})
	},
}
