package smallbatch

// Phase 189 world: Brutus, LakeMolchBoaty,
// LadyOfTheWaves, SilkMerchant, MagicMushtrees, Zahur,
// BankDepositBooth, Apothecary. See batch189.go header for
// named gaps.

import (
	"fmt"
	"strings"
	"sync"

	"osrs-go-server/internal/content/herblore"
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// fadeSender189 is the session surface the fade overlay
// mounts through (the areas precedent).
type fadeSender189 interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendSubInterface(targetUID, groupID, typ int)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	ClearItemOnInterface(uid int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceScript(scriptID int)
	SendInterface(groupID int)
	SendInterfaceRemoval()
	SendItemOnInterfaces(uid, itemID, amount int)
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendEnterAmountPrompt(title string)
	SendSound(soundID, volume, delay int)
}

func sender189(p *game.Player) fadeSender189 {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(fadeSender189)
	return s
}

// fade189 mounts overlay 174 driven by script 948.
func fade189(p *game.Player, out bool) {
	snd := sender189(p)
	if snd == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	snd.MountSubInterfaceWithOptions((161<<16)|1, 174, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{{ScriptID: 948, Args: args}},
		})
}

func closeFade189(p *game.Player) {
	if snd := sender189(p); snd != nil {
		snd.CloseSubInterface((161 << 16) | 1)
	}
}

// schedule189 runs fn after delay ticks through the task
// manager; without one it runs at once (tests).
func schedule189(from string, delay int, fn func(tick int) bool) {
	api := instance.apis[from]
	if api == nil || api.GetTaskManager() == nil {
		tick := 0
		for {
			tick++
			if fn(tick) || tick > 100 {
				return
			}
		}
	}
	tick := 0
	api.GetTaskManager().Schedule(game.NewTask(delay, func(int64) bool {
		tick++
		return fn(tick)
	}))
}

// --- Brutus ---------------------------------------------------------------

var (
	brutusIDs189  = map[int]bool{15626: true, 15627: true}
	demonicIDs189 = map[int]bool{15628: true, 15629: true}
)

var brutusPhaseTwo189 sync.Map // *game.NPC -> bool

func wearsLegendOutfit189(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	var worn []string
	for _, item := range p.Equipment().Items() {
		if item.ID() >= 0 {
			worn = append(worn, itemName189(p, item.ID()))
		}
	}
	for _, piece := range []struct {
		name   string
		prefix bool
	}{
		{"Rune boots", false}, {"Rune platebody", false},
		{"Rune plateskirt", false}, {"Klank's gauntlets", false},
		{"Dharok's helm", true}, {"Dharok's greataxe", true},
	} {
		found := false
		for _, name := range worn {
			if piece.prefix && strings.HasPrefix(name, piece.name) || !piece.prefix && name == piece.name {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

var BrutusPlugin = plugins.Plugin{
	Name:        "Brutus",
	Description: "Brutus beyond the quest fight: Slayer experience, item messages, the Cow31337Killer message and Demonic Brutus's second phase.",
	Register: func(api *plugins.Api) {
		instance.remember("Brutus", api)
		api.OnCustomEvent("slayer:task-kill", func(payload any) {
			if kill, ok := payload.(*slayer.SlayerTaskKillEvent); ok && kill != nil &&
				kill.NPC != nil && brutusIDs189[kill.NPC.ID] {
				kill.XP = 116
			}
		})
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if event == nil || event.Handled || event.Player == nil || !brutusIDs189[event.NpcID] {
				return
			}
			if event.ItemID == 33118 { // abyssal potato: the quest's
				return
			}
			event.Handled = true
			if event.ItemID == bucketID189 {
				event.Player.SendMessage("You do not want to do that.")
			} else {
				event.Player.SendMessage("Brutus doesn't want that.")
			}
		}, nil)
		api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
			if event == nil || event.Killer == nil || event.NPC == nil {
				return
			}
			id := event.NPC.ID
			if !(brutusIDs189[id] || demonicIDs189[id]) {
				return
			}
			brutusPhaseTwo189.Delete(event.NPC)
			if wearsLegendOutfit189(event.Killer) {
				event.Killer.SendMessage("You are but an imitation of a true legend.")
			}
		})
		api.OnNpcBeforeDeath(func(event *plugins.NpcBeforeDeathEvent) {
			if event == nil || event.NPC == nil || event.NPC.ID != 15628 {
				return
			}
			if _, done := brutusPhaseTwo189.Load(event.NPC); done {
				return
			}
			event.PreventDeath = true
			brutusPhaseTwo189.Store(event.NPC, true)
			event.NPC.SetHitpoints(487)
			event.NPC.ForceChat("moo moo!")
		})
	},
}

// --- LakeMolchBoaty -------------------------------------------------------

type boatyDock189 struct {
	name    string
	boat    game.Location
	landing game.Location
}

var boatyDocks189 = []boatyDock189{
	{"Molch Island", game.Location{X: 1368, Y: 3640}, game.Location{X: 1369, Y: 3639}},
	{"Molch", game.Location{X: 1343, Y: 3645}, game.Location{X: 1341, Y: 3645}},
	{"Battlefront", game.Location{X: 1383, Y: 3662}, game.Location{X: 1384, Y: 3665}},
	{"Shayzien", game.Location{X: 1405, Y: 3611}, game.Location{X: 1408, Y: 3612}},
}

var boatyTravelling189 sync.Map // *game.Player -> bool

func boatyTravel189(p *game.Player, dock boatyDock189) {
	game.SendStatementDialogue(p, fmt.Sprintf("You travel to %s.", dock.name), false)
	fade189(p, true)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	boatyTravelling189.Store(p, true)
	schedule189("LakeMolchBoaty", 1, func(tick int) bool {
		if !p.IsRegistered() {
			boatyTravelling189.Delete(p)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			return true
		}
		if tick == 3 {
			p.SetLocation(dock.landing)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(false)
			}
			fade189(p, false)
		}
		if tick >= 5 {
			if snd := sender189(p); snd != nil {
				snd.SendInterfaceRemoval()
			}
			closeFade189(p)
			boatyTravelling189.Delete(p)
			return true
		}
		return false
	})
}

var LakeMolchBoatyPlugin = plugins.Plugin{
	Name:        "LakeMolchBoaty",
	Description: "Lake Molch's Boaty: Board rows between Molch, Battlefront, Shayzien and Molch Island.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LakeMolchBoaty", api)
		api.OnObjectInteractionNamed("Boaty", map[string]plugins.ObjectInteractionHandler{
			"Board": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil || event.ObjectID != 33614 {
					return false
				}
				p := event.Player
				if _, travelling := boatyTravelling189.Load(p); travelling {
					return true
				}
				here := -1
				for i, dock := range boatyDocks189 {
					if dock.boat == event.Location {
						here = i
					}
				}
				if here < 0 {
					return false
				}
				var pairs []any
				for i, dock := range boatyDocks189 {
					if i == here {
						continue
					}
					dock := dock
					pairs = append(pairs, dock.name, func() { boatyTravel189(p, dock) })
				}
				pairs = append(pairs, "Cancel", func() {})
				api.SendMultiChatboxPrompt(p, "Where would you like to go?", pairs...)
				return true
			},
		})
	},
}

// --- LadyOfTheWaves -------------------------------------------------------

var ladyPrices189 sync.Map // *game.Player -> int

func ladyPrice189(p *game.Player) int {
	if price, ok := ladyPrices189.Load(p); ok {
		return price.(int)
	}
	price := 20 + int(randFloat188()*31)
	if price > 50 {
		price = 50
	}
	ladyPrices189.Store(p, price)
	return price
}

func questComplete189(from string, p *game.Player, key string) bool {
	request := map[string]any{"player": p, "key": key, "complete": false}
	instance.emit(from, "quest:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func ladyOsfInProgress189(p *game.Player) bool {
	if questComplete189("LadyOfTheWaves", p, "one_small_favour") {
		return false
	}
	request := map[string]any{"player": p, "key": "one_small_favour", "started": false}
	instance.emit("LadyOfTheWaves", "quest:is-started", request)
	started, _ := request["started"].(bool)
	return started
}

var LadyOfTheWavesPlugin = plugins.Plugin{
	Name:        "LadyOfTheWaves",
	Description: "Captain Shanks on the Lady of the Waves sells a ship ticket after Shilo Village and sails you to Port Khazard or Port Sarim.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("LadyOfTheWaves", api)
		isShanks := func(name string, id int) bool {
			return name == "Captain Shanks" || id == 5364
		}
		api.OnNpcDialogueVariant(func(context *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if context == nil || context.Player == nil {
				return nil
			}
			name := ""
			if context.Definition != nil {
				name = context.Definition.Name()
			}
			if !isShanks(name, context.NpcID) || ladyOsfInProgress189(context.Player) {
				return nil
			}
			p := context.Player
			ladyPrices189.Delete(p)
			if !questComplete189("LadyOfTheWaves", p, "shilo_village") {
				return plugins.DialogueVariant("before-completion-of-shilo-village")
			}
			ladyPrice189(p)
			if p.Inventory() != nil && p.Inventory().GetAmount(621) > 0 {
				return plugins.DialogueVariant("after-completion-of-shilo-village-if-the-player-has-a-ship-ticket")
			}
			return plugins.DialogueVariant("after-completion-of-shilo-village-if-the-player-does-not-have-a-ship-ticket")
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event == nil || event.Player == nil {
				return nil
			}
			name := ""
			if event.Definition != nil {
				name = event.Definition.Name()
			}
			if !isShanks(name, event.NpcID) {
				return nil
			}
			coins := 0
			if event.Player.Inventory() != nil {
				coins = event.Player.Inventory().GetAmount(coinsID189)
			}
			var answer bool
			switch event.Text {
			case "If the player does not have enough money:":
				answer = coins < ladyPrice189(event.Player)
			case "If the player has enough money:":
				answer = coins >= ladyPrice189(event.Player)
			default:
				return nil
			}
			return &answer
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event == nil || event.Player == nil || !isShanks(event.DefinitionName, event.NPCID) {
				return
			}
			p := event.Player
			event.Text = strings.ReplaceAll(event.Text, "[number]", fmt.Sprintf("%d", ladyPrice189(p)))
			if event.Text != "It's a good deal and no mistake. Here you go, me old shipmate, here's your ticket." {
				return
			}
			inv := p.Inventory()
			if inv == nil || inv.GetAmount(621) > 0 {
				return
			}
			price := ladyPrice189(p)
			coins := inv.GetAmount(coinsID189)
			if coins < price {
				return
			}
			if inv.GetFreeSlots() <= 0 && coins > price {
				p.SendMessage("You need a free inventory space for the ticket.")
				return
			}
			inv.DeleteNumber(coinsID189, price)
			inv.Adds(621, 1)
			inv.RefreshItems()
		})
		api.OnCustomEvent("npc-dialogue:menu", func(payload any) {
			event, ok := payload.(*game.NpcDialogueMenuEvent)
			if !ok || event == nil || event.Player == nil || !isShanks(event.DefinitionName, event.NPCID) {
				return
			}
			event.Prompt = strings.ReplaceAll(event.Prompt, "[number]",
				fmt.Sprintf("%d", ladyPrice189(event.Player)))
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil || event.Kind != "message" ||
				!isShanks(event.DefinitionName, event.NPCID) {
				return
			}
			var key string
			var to game.Location
			switch event.Text {
			case "You arrive safely in the quiet fishing port of Khazard.":
				key, to = "port-khazard", game.Location{X: 2680, Y: 3150}
			case "The ship arrives in busy Port Sarim.":
				key, to = "port-sarim", game.Location{X: 3050, Y: 3192}
			default:
				return
			}
			p := event.Player
			inv := p.Inventory()
			if inv == nil || !questComplete189("LadyOfTheWaves", p, "shilo_village") ||
				inv.GetAmount(621) <= 0 {
				p.SendMessage("You need a ship ticket to sail.")
				return
			}
			inv.DeleteNumber(621, 1)
			if inv.GetAmount(431) > 0 {
				inv.DeleteNumber(431, 1)
				p.SendMessage("During the trip you lose your rum to a sailor in a game of dice. Better luck next time!")
			}
			inv.RefreshItems()
			p.SetLocation(to)
			instance.emit("LadyOfTheWaves", "lady-of-the-waves:sailed",
				map[string]any{"player": p, "destination": key})
		})
	},
}

// --- SilkMerchant ---------------------------------------------------------

var silkMerchantIDs189 = map[int]bool{3211: true, 4583: true, 8728: true}

var silkAgreedOn189 = map[string]int{
	"20 coins.": 20, "Ok, 40 sounds good.": 40,
	"50, and that's my final price.": 50, "Ok, I guess 50 will do.": 50,
	"I'll give it to you for 60.": 60,
}

var silkSaleLines189 = map[string]int{
	"Ok suits me.": 20, "Ok, 40 sounds good.": 40, "Done.": 50,
	"Ok, I guess 50 will do.":                                     50,
	"You drive a hard bargain, but I guess that will have to do.": 60,
}

var silkAgreementSeq189 int64

func silkClearAgreement189(p *game.Player) {
	p.SetAttribute("silk-merchant:agreed-price", nil)
	p.SetAttribute("silk-merchant:agreement-token", nil)
}

func silkSell189(p *game.Player, price int) int {
	inv := p.Inventory()
	if inv == nil {
		return 0
	}
	silk := inv.GetAmount(950)
	if silk <= 0 {
		return 0
	}
	payout := silk * price
	addable := inv.GetAddableAmount(game.NewItem(coinsID189, payout))
	if addable < payout && (inv.GetAmount(coinsID189) > 0 ||
		inv.GetFreeSlots()+silk < 1 || payout > 2147483647) {
		return 0
	}
	inv.DeleteNumber(950, silk)
	inv.Adds(coinsID189, payout)
	silkClearAgreement189(p)
	return silk
}

var SilkMerchantPlugin = plugins.Plugin{
	Name:        "SilkMerchant",
	Description: "Silk merchant in Ardougne: haggling dialogue buys every un-noted silk in the inventory at the agreed price.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("SilkMerchant", api)
		api.OnNpcDialogueVariant(func(context *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if context == nil || context.Player == nil || !silkMerchantIDs189[context.NpcID] {
				return nil
			}
			inv := context.Player.Inventory()
			if inv == nil {
				return nil
			}
			if inv.GetAmount(950) > 0 {
				return plugins.DialogueVariant("standard-dialogue-with-silk")
			}
			if inv.GetAmount(951) > 0 {
				return plugins.DialogueVariant("standard-dialogue-with-only-noted-silk")
			}
			return nil
		})
		api.OnCustomEvent("npc-dialogue:choice", func(payload any) {
			event, ok := payload.(*game.NpcDialogueChoiceEvent)
			if !ok || event == nil || event.Player == nil || !silkMerchantIDs189[event.NPCID] {
				return
			}
			if agreed, ok := silkAgreedOn189[event.Option]; ok {
				silkAgreementSeq189++
				event.Player.SetAttribute("silk-merchant:agreed-price", agreed)
				event.Player.SetAttribute("silk-merchant:agreement-token", silkAgreementSeq189)
			} else if event.Option == "No, that is not enough." {
				silkClearAgreement189(event.Player)
			}
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if !ok || event == nil || event.Player == nil || !silkMerchantIDs189[event.NPCID] {
				return
			}
			agreed, ok := silkSaleLines189[event.Text]
			if !ok {
				return
			}
			p := event.Player
			if price, _ := p.GetAttribute("silk-merchant:agreed-price").(int); price != agreed {
				return
			}
			token := p.GetAttribute("silk-merchant:agreement-token")
			if token == nil {
				return
			}
			npc, npcID := event.NPC, event.NPCID
			used := false
			event.After = func() {
				if used {
					return
				}
				used = true
				if price, _ := p.GetAttribute("silk-merchant:agreed-price").(int); price != agreed ||
					p.GetAttribute("silk-merchant:agreement-token") != token {
					return
				}
				sold := silkSell189(p, agreed)
				if sold > 0 && agreed == 60 && npc != nil {
					loc := npc.Location()
					if loc.Z == 0 && loc.X >= 2600 && loc.X <= 2700 && loc.Y >= 3280 && loc.Y <= 3330 &&
						p.PrivateArea() == nil && npc.PrivateArea() == nil {
						instance.emit("SilkMerchant", "diary:task", map[string]any{
							"player": p, "npcId": npcID, "diary": "ardougne",
							"task": "sell-silk-to-silk-trader-in-ardougne-for-60-coin",
						})
					}
				}
			}
		})
	},
}

// --- MagicMushtrees -------------------------------------------------------

type mushtree189 struct {
	name    string
	tree    game.Location
	landing game.Location
}

var mushtrees189 = []mushtree189{
	{"House on the Hill", game.Location{X: 3764, Y: 3880, Z: 1}, game.Location{X: 3764, Y: 3879, Z: 1}},
	{"Verdant Valley", game.Location{X: 3758, Y: 3756}, game.Location{X: 3760, Y: 3758}},
	{"Sticky Swamp", game.Location{X: 3677, Y: 3755}, game.Location{X: 3676, Y: 3755}},
	{"Mushroom Meadow", game.Location{X: 3674, Y: 3871}, game.Location{X: 3676, Y: 3871}},
}

const (
	mushtreeInterface189 = 608
	mushtreeFromAttr189  = "magic-mushtrees:from"
	mushtreeFoundAttr189 = "magic-mushtrees:discovered"
	mushtreeMainModal189 = (161 << 16) | 16
)

func mushtreeAt189(loc game.Location) int {
	for i, tree := range mushtrees189 {
		if tree.tree.Z == loc.Z && abs188(tree.tree.X-loc.X) <= 3 && abs188(tree.tree.Y-loc.Y) <= 3 {
			return i
		}
	}
	return -1
}

func mushtreeDiscovered189(p *game.Player, index int) bool {
	found, _ := p.GetAttribute(mushtreeFoundAttr189).(int)
	return found&(1<<index) != 0
}

var MagicMushtreesPlugin = plugins.Plugin{
	Name:        "MagicMushtrees",
	Description: "Fossil Island's Magic Mushtrees: the four-tree travel menu, with each tree unlocked per player once used.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("MagicMushtrees", api)
		api.PersistAttribute(mushtreeFoundAttr189, 0)
		api.OnObjectInteractionNamed("Magic Mushtree", map[string]plugins.ObjectInteractionHandler{
			"Use": func(event *plugins.ObjectInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				here := mushtreeAt189(event.Location)
				if here >= 0 {
					found, _ := p.GetAttribute(mushtreeFoundAttr189).(int)
					p.SetAttribute(mushtreeFoundAttr189, found|(1<<here))
				}
				p.SetAttribute(mushtreeFromAttr189, here)
				snd := sender189(p)
				if snd == nil {
					return true
				}
				snd.SendInterfaceScript(2524)
				p.SetInterfaceId(mushtreeInterface189)
				snd.SendSubInterface(mushtreeMainModal189, mushtreeInterface189, 0)
				nameComponents := []int{5, 9, 13, 17}
				for i, tree := range mushtrees189 {
					snd.SendString(fmt.Sprintf("<col=8f8f8f>%d.</col> %s", i+1, tree.name),
						(mushtreeInterface189<<16)|nameComponents[i])
				}
				return true
			},
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil {
				return
			}
			group, child := event.ButtonID>>16, event.ButtonID&0xffff
			if event.HasGroupID {
				group = event.GroupID
			}
			if event.HasChildID {
				child = event.ChildID
			}
			if group != mushtreeInterface189 {
				return
			}
			index := -1
			for i, button := range []int{4, 8, 12, 16} {
				if button == child {
					index = i
				}
			}
			p := event.Player
			from, ok := p.GetAttribute(mushtreeFromAttr189).(int)
			if index < 0 || !ok {
				return
			}
			event.Handled = true
			if index == from {
				p.SendMessage("You are already at that Magic Mushtree.")
				return
			}
			if !mushtreeDiscovered189(p, index) {
				p.SendMessage("You haven't discovered that Magic Mushtree yet.")
				return
			}
			p.SetAttribute(mushtreeFromAttr189, nil)
			landing := mushtrees189[index].landing
			p.PerformAnimation(844, 0)
			if snd := sender189(p); snd != nil {
				snd.SendSound(2266, 1, 0)
			}
			fade189(p, true)
			if queue := p.MovementQueue(); queue != nil {
				queue.SetBlockMovement(true)
				queue.Reset(true)
			}
			schedule189("MagicMushtrees", 1, func(tick int) bool {
				if !p.IsRegistered() {
					if queue := p.MovementQueue(); queue != nil {
						queue.SetBlockMovement(false)
					}
					return true
				}
				if tick == 3 {
					p.SetLocation(landing)
				}
				if tick == 4 {
					if queue := p.MovementQueue(); queue != nil {
						queue.SetBlockMovement(false)
					}
					fade189(p, false)
				}
				if tick >= 6 {
					closeFade189(p)
					return true
				}
				return false
			})
			if snd := sender189(p); snd != nil {
				snd.CloseSubInterface(mushtreeMainModal189)
				snd.SendInterfaceScript(2158)
			}
			p.SetInterfaceId(-1)
		})
		api.OnCustomEvent("interface:closed", func(payload any) {
			var p *game.Player
			var interfaceID int
			switch event := payload.(type) {
			case game.InterfaceClosedEvent:
				p, interfaceID = event.Player, event.InterfaceID
			case *game.InterfaceClosedEvent:
				if event != nil {
					p, interfaceID = event.Player, event.InterfaceID
				}
			}
			if p == nil || interfaceID != mushtreeInterface189 {
				return
			}
			p.SetAttribute(mushtreeFromAttr189, nil)
			if snd := sender189(p); snd != nil {
				snd.SendInterfaceScript(2158)
			}
		})
	},
}

// --- Zahur ----------------------------------------------------------------

const zahurCost189 = 200

func zahurSay189(p *game.Player, npcID int, text, chathead string) {
	line := game.NewNpcDialogue(0, npcID, text)
	if chathead != "" && cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSeqId(chathead); err == nil && ok {
			line = line.WithExpression(game.DialogueExpression(id))
		}
	}
	dialogueBox188(p, line)
}

func noteID189(p *game.Player, id int) int {
	if p != nil && p.ItemDefinitions() != nil {
		if notes, ok := p.ItemDefinitions().(game.ItemNoteIDSource); ok {
			return notes.NoteID(id)
		}
	}
	return -1
}

// fitting189 is how many outputs fit after payment, on an
// inventory copy.
func fitting189(p *game.Player, payment [][2]int, output, count int) int {
	plan := game.NewInventory(p)
	plan.SetItems(p.Inventory().Items())
	for _, pay := range payment {
		plan.Deleted(pay[0], pay[1], false)
	}
	return plan.GetAddableAmount(game.NewItem(output, count))
}

func zahurCleanAll189(p *game.Player, npcID int) {
	inv := p.Inventory()
	if inv == nil {
		return
	}
	notes := diaryComplete189("Zahur", p, "desert", "hard")
	affordable := inv.GetAmount(coinsID189) / zahurCost189
	cleaned, refused := 0, false
	seen := map[int]bool{}
	for _, item := range inv.Items() {
		id := item.ID()
		if id <= 0 || affordable <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		noted := p.ItemDefinitions() != nil && p.ItemDefinitions().IsNoted(id)
		if noted && !notes {
			continue
		}
		grimy := id
		if noted {
			grimy = p.ItemDefinitions().UnNote(id)
		}
		request := &herblore.HerbloreCleanEvent{Player: p, GrimyID: grimy}
		instance.emit("Zahur", "herblore:clean", request)
		wanted := inv.GetAmount(id)
		if wanted > affordable {
			wanted = affordable
		}
		if request.Clean <= 0 || wanted <= 0 {
			continue
		}
		output := request.Clean
		if noted {
			output = noteID189(p, output)
		}
		if output < 0 {
			continue
		}
		count := fitting189(p, [][2]int{{id, wanted}, {coinsID189, wanted * zahurCost189}}, output, wanted)
		if count < wanted {
			refused = true
		}
		if count <= 0 {
			continue
		}
		inv.DeleteNumber(id, count)
		inv.DeleteNumber(coinsID189, count*zahurCost189)
		inv.Adds(output, count)
		affordable -= count
		cleaned += count
	}
	if refused {
		p.SendMessage("You don't have enough inventory space.")
	}
	if cleaned > 0 {
		zahurSay189(p, npcID, "There, all done.", "chathap1")
		instance.emit("Zahur", "diary:task", map[string]any{
			"player": p, "diary": "desert",
			"task": "have-the-nardah-herbalist-clean-a-herb-for-you",
		})
	} else if !refused {
		zahurSay189(p, npcID, "I didn't find anything that I could clean.", "chatsad1")
	}
}

var ZahurPlugin = plugins.Plugin{
	Name:        "Zahur",
	Description: "Zahur in Nardah makes unfinished potions from clean herbs and vials of water or blood for 200 coins each, after the hard Desert Diary or with a Herblore cape.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("Zahur", api)
		api.OnNpcInteraction("Zahur", map[string]plugins.NpcInteractionHandler{
			"Clean": func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				if p.Inventory() == nil || p.Inventory().GetAmount(coinsID189) < zahurCost189 {
					zahurSay189(p, event.NpcID, "I'll want 200 coins to clean each herb.", "chatneu1")
					return true
				}
				api.SendMultiChatboxPrompt(p, "Clean all your herbs at 200 coins each?",
					"Yes", func() { zahurCleanAll189(p, event.NpcID) },
					"No", func() {})
				return true
			},
			"Make unfinished potion(s)": func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				p := event.Player
				cape := &game.SkillcapePerkRequest{Player: p, Skill: "HERBLORE"}
				instance.emit("Zahur", "skillcape:has-perk", cape)
				if !cape.Result && !diaryComplete189("Zahur", p, "desert", "hard") {
					p.SendMessage("Zahur will only do that for those who have completed the hard Desert Diary.")
					return true
				}
				inv := p.Inventory()
				if inv == nil {
					return true
				}
				bases := []int{227}
				if cacheDefs != nil {
					if id, ok, err := cacheDefs.GetObjId("vial_blood"); err == nil && ok {
						bases = append(bases, id)
					}
				}
				type vialStock struct{ unnoted, noted int }
				vials := map[int]*vialStock{}
				for _, base := range bases {
					vials[base] = &vialStock{inv.GetAmount(base), inv.GetAmount(noteID189(p, base))}
				}
				type herbStock struct {
					potions        map[int]int // base -> potion
					unnoted, noted int
				}
				herbs := map[int]*herbStock{}
				var herbOrder []int
				for _, item := range inv.Items() {
					id := item.ID()
					if id <= 0 {
						continue
					}
					herbID := id
					if p.ItemDefinitions() != nil && p.ItemDefinitions().IsNoted(id) {
						herbID = p.ItemDefinitions().UnNote(id)
					}
					if _, seen := herbs[herbID]; seen {
						continue
					}
					potions := map[int]int{}
					for _, base := range bases {
						request := &herblore.HerbloreUnfinishedEvent{Player: p, HerbID: herbID, BaseID: base}
						instance.emit("Zahur", "herblore:unfinished", request)
						if request.Potion > 0 {
							potions[base] = request.Potion
						}
					}
					if len(potions) > 0 {
						herbs[herbID] = &herbStock{potions,
							inv.GetAmount(herbID), inv.GetAmount(noteID189(p, herbID))}
						herbOrder = append(herbOrder, herbID)
					}
				}
				if len(herbs) == 0 {
					zahurSay189(p, event.NpcID, "You don't have anything for me to combine.", "chatsad1")
					return true
				}
				usable := false
				for _, herb := range herbs {
					for base := range herb.potions {
						if vials[base].unnoted+vials[base].noted > 0 {
							usable = true
						}
					}
				}
				if !usable {
					zahurSay189(p, event.NpcID, "You need to bring along a base for me to make unfinished potions with.", "chatsad2")
					return true
				}
				affordable := inv.GetAmount(coinsID189) / zahurCost189
				if affordable <= 0 {
					zahurSay189(p, event.NpcID,
						"I don't offer this service for free or at a discount. You'll need at least 200 coins.", "chatsad2")
					return true
				}
				refused := false
				for _, herbID := range herbOrder {
					herb := herbs[herbID]
					for _, base := range bases {
						potion, ok := herb.potions[base]
						if !ok {
							continue
						}
						held := vials[base]
						for _, noted := range []bool{false, true} {
							herbCount, vialCount := herb.unnoted, held.unnoted
							if noted {
								herbCount, vialCount = herb.noted, held.noted
							}
							wanted := herbCount
							if vialCount < wanted {
								wanted = vialCount
							}
							if affordable < wanted {
								wanted = affordable
							}
							if wanted <= 0 {
								continue
							}
							herbItem, vialItem, output := herbID, base, potion
							if noted {
								herbItem, vialItem, output = noteID189(p, herbID), noteID189(p, base), noteID189(p, potion)
							}
							if herbItem < 0 || vialItem < 0 || output < 0 {
								continue
							}
							count := fitting189(p, [][2]int{
								{herbItem, wanted}, {vialItem, wanted}, {coinsID189, wanted * zahurCost189},
							}, output, wanted)
							if count < wanted {
								refused = true
							}
							if count <= 0 {
								continue
							}
							inv.DeleteNumber(herbItem, count)
							inv.DeleteNumber(vialItem, count)
							inv.DeleteNumber(coinsID189, count*zahurCost189)
							inv.Adds(output, count)
							if noted {
								held.noted -= count
								herb.noted -= count
							} else {
								held.unnoted -= count
								herb.unnoted -= count
							}
							affordable -= count
						}
					}
				}
				if refused {
					p.SendMessage("You don't have enough inventory space.")
				}
				return true
			},
		})
	},
}

// --- BankDepositBooth -----------------------------------------------------

const (
	depositIface189     = 192
	depositContainer189 = (192 << 16) | 24
	depositMainModal189 = (161 << 16) | 16
)

func depositQuantity189(p *game.Player) int {
	if amount, ok := p.GetAttribute("bank-deposit-box:quantity").(int); ok && amount > 0 {
		return amount
	}
	return 1
}

func depositSetQuantity189(p *game.Player, amount int) {
	mode := 3
	switch amount {
	case 1:
		mode = 0
	case 5:
		mode = 1
	case 10:
		mode = 4
	case int(^uint(0) >> 1):
		mode = 2
	}
	p.SetAttribute("bank-deposit-box:quantity", amount)
	if snd := sender189(p); snd != nil {
		if mode == 3 {
			value := amount
			if value > 0x7fffffff {
				value = 0x7fffffff
			}
			snd.SendVarp(1794, value)
		}
		snd.SendVarbit(4430, mode)
	}
}

func depositRefresh189(p *game.Player) {
	if snd := sender189(p); snd != nil {
		snd.ClearItemOnInterface(depositContainer189)
	}
	if p.Inventory() != nil {
		p.Inventory().RefreshItems()
	}
}

func depositOpen189(p *game.Player) {
	snd := sender189(p)
	if snd == nil {
		return
	}
	p.SetInterfaceId(depositIface189)
	snd.SendSubInterface(depositMainModal189, depositIface189, 0)
	snd.SendInterfaceFlagsRange(depositContainer189, 0, 27, 0x2047e)
	depositSetQuantity189(p, depositQuantity189(p))
	depositRefresh189(p)
	game.SendSound(p, game.SoundContainerOpen)
}

func deposit189(p *game.Player, slot, itemID, amount int) bool {
	if api := instance.apis["BankDepositBooth"]; api != nil {
		if can := api.EmitCanBank(p, "deposit-box"); can != nil && !*can {
			return false
		}
	}
	inv := p.Inventory()
	if inv == nil || slot < 0 || slot >= len(inv.Items()) || inv.ItemAt(slot).ID() != itemID {
		return false
	}
	before := inv.GetAmount(itemID)
	final := amount
	if final > before {
		final = before
	}
	if final <= 0 {
		return false
	}
	game.BankDeposit(p, itemID, slot, final, true)
	if inv.GetAmount(itemID) >= before {
		return false
	}
	p.PerformAnimation(834, 0)
	depositRefresh189(p)
	return true
}

func depositPrompt189(p *game.Player, callback func(int)) {
	if p.GetEnteredAmountAction() != nil {
		return
	}
	enteredAmount188(p, "How many would you like to deposit?", callback)
}

var BankDepositBoothPlugin = plugins.Plugin{
	Name:        "BankDepositBooth",
	Description: "Opens the bank deposit box from the Deposit option and handles its deposit buttons and items used on it.",
	Register: func(api *plugins.Api) {
		instance.remember("BankDepositBooth", api)
		open := func(event *plugins.ObjectInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			if can := api.EmitCanBank(event.Player, "deposit-box"); can == nil || *can {
				depositOpen189(event.Player)
			}
			return true
		}
		api.OnObjectInteractionNamed("Bank deposit box",
			map[string]plugins.ObjectInteractionHandler{"Deposit": open})
		api.OnObjectInteractionNamed("Bank Deposit Box",
			map[string]plugins.ObjectInteractionHandler{"Deposit": open})
		api.OnCustomEvent("bank:open-deposit-box", func(payload any) {
			if p := playerOf(payload); p != nil {
				if can := api.EmitCanBank(p, "deposit-box"); can == nil || *can {
					depositOpen189(p)
				}
			}
		})
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil || event.ButtonID != depositContainer189 ||
				event.Player.GetInterfaceId() != depositIface189 {
				return
			}
			p := event.Player
			if can := api.EmitCanBank(p, "deposit-box"); can != nil && !*can {
				event.Handled = true
				return
			}
			amounts := map[int]int{
				1: depositQuantity189(p), 2: 1, 3: 5, 4: 10, 6: int(^uint(0) >> 1),
			}
			if amount, ok := amounts[event.Action]; ok {
				deposit189(p, event.Slot, event.ItemID, amount)
			} else if event.Action == 5 {
				slot, itemID := event.Slot, event.ItemID
				depositPrompt189(p, func(entered int) { deposit189(p, slot, itemID, entered) })
			} else if event.Action == 10 {
				name := itemName189(p, event.ItemID)
				if name == "" {
					name = "Nothing interesting happens."
				}
				p.SendMessage(name)
			} else {
				return
			}
			event.Handled = true
		})
		buttons := []int{
			(192 << 16) | 30, (192 << 16) | 31, (192 << 16) | 38,
			(192 << 16) | 35, (192 << 16) | 36, (192 << 16) | 37, (192 << 16) | 39,
		}
		api.OnInterfaceActionButton(buttons, func(event *plugins.InterfaceActionClickEvent) bool {
			if event == nil || event.Player == nil || event.Player.GetInterfaceId() != depositIface189 {
				return false
			}
			p := event.Player
			if can := api.EmitCanBank(p, "deposit-box"); can != nil && !*can {
				return true
			}
			quantities := map[int]int{
				(192 << 16) | 35: 1, (192 << 16) | 36: 5,
				(192 << 16) | 37: 10, (192 << 16) | 39: int(^uint(0) >> 1),
			}
			if quantity, ok := quantities[event.ButtonID]; ok {
				depositSetQuantity189(p, quantity)
				return true
			}
			switch event.ButtonID {
			case (192 << 16) | 38:
				depositPrompt189(p, func(entered int) {
					if entered > 0 {
						depositSetQuantity189(p, entered)
					}
				})
				return true
			case (192 << 16) | 30, (192 << 16) | 31:
				var from game.Container
				if event.ButtonID == (192<<16)|30 {
					from = p.Equipment()
				} else {
					from = p.Inventory()
				}
				if from == nil {
					return true
				}
				before := 0
				for _, item := range from.Items() {
					if item.ID() > 0 {
						before++
					}
				}
				game.BankDepositItems(p, from, true)
				after := 0
				for _, item := range from.Items() {
					if item.ID() > 0 {
						after++
					}
				}
				if after < before {
					p.PerformAnimation(834, 0)
				}
				depositRefresh189(p)
				return true
			}
			return false
		})
		api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
			if event == nil || event.Player == nil || cacheDefs == nil {
				return
			}
			def := cacheDefs.GetObject(event.ObjectID)
			if def == nil || !strings.EqualFold(strings.TrimSpace(def.Name), "bank deposit box") {
				return
			}
			event.Handled = true
			p := event.Player
			if can := api.EmitCanBank(p, "deposit-box"); can != nil && !*can {
				return
			}
			inv := p.Inventory()
			if inv == nil {
				return
			}
			count := inv.GetAmount(event.ItemID)
			if count <= 0 {
				return
			}
			all := false
			if reader, ok := p.Session.(varbitReader); ok && reader.GetVarbit(15958) == 1 {
				all = true
			}
			if count == 1 || all {
				deposit189(p, event.ItemSlot, event.ItemID, count)
				return
			}
			slot, itemID := event.ItemSlot, event.ItemID
			choose := func(amount int) func() {
				return func() { deposit189(p, slot, itemID, amount) }
			}
			x := func() {
				depositPrompt189(p, func(amount int) { deposit189(p, slot, itemID, amount) })
			}
			var pairs []any
			if count > 10 {
				pairs = []any{"1", choose(1), "5", choose(5), "10", choose(10), "X", x, "All", choose(int(^uint(0) >> 1))}
			} else if count > 5 {
				pairs = []any{"1", choose(1), "5", choose(5), "X", x, "All", choose(int(^uint(0) >> 1))}
			} else {
				pairs = []any{"1", choose(1), "X", x, "All", choose(int(^uint(0) >> 1))}
			}
			api.SendMultiChatboxPrompt(p, "How many would you like to deposit?", pairs...)
		}, nil)
	},
}

// --- Apothecary -----------------------------------------------------------

type apothecaryPotion189 struct {
	key         string
	product     int
	title       string
	ingredients []struct {
		id     int
		amount int
		label  string
	}
}

var apothecaryPotions189 = []apothecaryPotion189{
	{"strength", 113, "Strength potion", []struct {
		id     int
		amount int
		label  string
	}{{223, 1, "Red spiders' eggs"}, {225, 1, "Limpwurt root"}, {995, 5, "5 coins"}}},
	{"energy", 3008, "Energy potion", []struct {
		id     int
		amount int
		label  string
	}{{1975, 1, "Chocolate dust"}, {225, 2, "2 limpwurt roots"}}},
	{"antipoison", 2446, "Antipoison potion", []struct {
		id     int
		amount int
		label  string
	}{{753, 1, "Cadava berry"}, {225, 1, "Limpwurt root"}, {995, 5, "5 coins"}}},
}

func apothecaryInterface189() int {
	if cacheDefs == nil {
		return -1
	}
	id, ok, err := cacheDefs.GetInterfaceId("apothecary_potions")
	if err != nil || !ok {
		return -1
	}
	return id
}

func apothecaryComponent189(name string) int {
	if cacheDefs == nil {
		return -1
	}
	id, ok, err := cacheDefs.GetComponentId("apothecary_potions:" + name)
	if err != nil || !ok {
		return -1
	}
	return id
}

func apothecaryAffordable189(p *game.Player, potion apothecaryPotion189) int {
	if p.Inventory() == nil {
		return 0
	}
	affordable := int(^uint(0) >> 1)
	for _, part := range potion.ingredients {
		if n := p.Inventory().GetAmount(part.id) / part.amount; n < affordable {
			affordable = n
		}
	}
	return affordable
}

func apothecaryOpen189(p *game.Player) {
	iface := apothecaryInterface189()
	snd := sender189(p)
	if iface < 0 || snd == nil {
		return
	}
	snd.SendClientScript(915, game.ClientScriptInt(3))
	snd.SendClientScript(2524, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	snd.SendInterface(iface)
	for _, potion := range apothecaryPotions189 {
		snd.SendString(potion.title, apothecaryComponent189(potion.key+"_title"))
		var parts []string
		for _, part := range potion.ingredients {
			if p.Inventory() != nil && p.Inventory().GetAmount(part.id) >= part.amount {
				parts = append(parts, part.label)
			} else {
				parts = append(parts, "<str>"+part.label+"</str>")
			}
		}
		snd.SendString(strings.Join(parts, "<br>"), apothecaryComponent189(potion.key+"_contents"))
		snd.SendItemOnInterfaces(apothecaryComponent189(potion.key+"_pic"), potion.product, 380)
	}
}

func apothecaryMake189(p *game.Player, potion apothecaryPotion189, wanted int) int {
	if p.GetInterfaceId() != apothecaryInterface189() || apothecaryInterface189() < 0 {
		return 0
	}
	amount := wanted
	if affordable := apothecaryAffordable189(p, potion); amount > affordable {
		amount = affordable
	}
	if amount <= 0 {
		p.SendMessage("You haven't got the required items.")
		return 0
	}
	inv := p.Inventory()
	for _, part := range potion.ingredients {
		inv.DeleteNumber(part.id, part.amount*amount)
	}
	inv.Adds(potion.product, amount)
	inv.RefreshItems()
	apothecaryOpen189(p)
	if potion.key == "strength" {
		instance.emit("Apothecary", "apothecary:strength-potion-made",
			map[string]any{"player": p, "amount": amount})
	}
	return amount
}

var ApothecaryPlugin = plugins.Plugin{
	Name:        "Apothecary",
	Description: "Gives the Varrock Apothecary's Potions interface: strength, energy and antipoison potions made from the player's own ingredients, feeding the Varrock diary.",
	Register: func(api *plugins.Api) {
		instance.remember("Apothecary", api)
		api.OnNpcInteraction("Apothecary", map[string]plugins.NpcInteractionHandler{
			"Potions": func(event *plugins.NpcInteractionEvent) bool {
				if event == nil || event.Player == nil {
					return false
				}
				apothecaryOpen189(event.Player)
				return true
			},
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event == nil || event.Player == nil || event.Handled ||
				event.Action != "open_shop" || event.Target != "Apothecary's Potions" {
				return
			}
			event.Handled = true
			event.End = true
			p := event.Player
			schedule189("Apothecary", 1, func(int) bool {
				if p.IsRegistered() &&
					(p.GetDialogueManager() == nil || !p.GetDialogueManager().IsActive()) {
					apothecaryOpen189(p)
				}
				return true
			})
		})
		// Buttons resolve through the cache at click time:
		// registration cannot read components before the
		// cache installs, so clicks route by component id.
		api.OnInterfaceActionClick(func(event *plugins.InterfaceActionClickEvent) {
			if event == nil || event.Player == nil {
				return
			}
			p := event.Player
			if p.GetInterfaceId() != apothecaryInterface189() || apothecaryInterface189() < 0 {
				return
			}
			for _, potion := range apothecaryPotions189 {
				if apothecaryComponent189(potion.key) != event.ButtonID {
					continue
				}
				event.Handled = true
				op := event.OpID
				if !event.HasOpID {
					op = event.Action
				}
				switch op {
				case 1:
					apothecaryMake189(p, potion, 1)
				case 2:
					apothecaryMake189(p, potion, 5)
				case 3:
					if apothecaryAffordable189(p, potion) <= 0 {
						p.SendMessage("You haven't got the required items.")
						return
					}
					enteredAmount188(p, "Enter amount:", func(amount int) {
						if amount < 0 {
							amount = 0
						}
						apothecaryMake189(p, potion, amount)
					})
				case 4:
					if apothecaryAffordable189(p, potion) <= 0 {
						p.SendMessage("You haven't got the required items.")
						return
					}
					apothecaryMake189(p, potion, apothecaryAffordable189(p, potion))
				}
				return
			}
		})
	},
}
