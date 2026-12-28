package interfaces

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// ItemsKeptOnDeath (ItemsKeptOnDeath.plugin.js).

type keptPreview struct {
	skullActive       bool
	protectItemPrayer bool
	playerKill        bool
	wildernessLevel   int
}

var keptPreviews = map[*game.Player]*keptPreview{}

func keptSettings(p *game.Player) *keptPreview {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	settings := keptPreviews[p]
	if settings == nil {
		settings = &keptPreview{
			skullActive:       p.SkullTimer() > 0,
			protectItemPrayer: game.PrayerActive(&p.Mobile, game.PrayerProtectItem),
		}
		keptPreviews[p] = settings
	}
	return settings
}

func keptAmountToKeep(p *game.Player, settings *keptPreview) int {
	if settings.skullActive && p.SkullType() == game.SkullTypeRed {
		return 0
	}
	amount := 0
	if !settings.skullActive {
		amount = 3
	}
	if settings.protectItemPrayer {
		amount++
	}
	return amount
}

func localeNumber(value int64) string {
	text := strconv.FormatInt(value, 10)
	negative := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	parts := []string{}
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	if negative {
		return "-" + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",")
}

func itemNameOf(itemID int) string {
	shared.mu.Lock()
	defs := shared.defs
	shared.mu.Unlock()
	if defs != nil {
		if definition := defs.GetItem(itemID); definition != nil {
			return definition.Name
		}
	}
	return ""
}

func openItemsKept(p *game.Player, settings *keptPreview) {
	cosmetics := !settings.playerKill && settings.wildernessLevel == 0 &&
		game.ProtectsCosmetics(p, nil)
	ranked, always, cosmetic := game.GetKeptItems(p, keptAmountToKeep(p, settings), cosmetics)
	toKeep := append(append([]game.Item{}, ranked...), always...)
	// Kept matching by value multiset: Go items are values,
	// so identical stacks consume one kept entry each (the
	// TS object-identity set, approximated exactly for
	// equal stacks).
	keptCounts := map[string]int{}
	keyOf := func(item game.Item) string {
		return fmt.Sprintf("%d:%d:%v", item.ID(), item.Amount(), item.Meta())
	}
	for _, item := range toKeep {
		keptCounts[keyOf(item)]++
	}
	cosmeticCounts := map[string]int{}
	for _, item := range cosmetic {
		cosmeticCounts[keyOf(item)]++
	}
	grave := map[string]any{"player": p, "playerKill": settings.playerKill, "makesGrave": false}
	shared.emit("gravestones:makes-grave", grave)
	makesGrave := grave["makesGrave"] == true

	items := []protocol.ItemSlot{}
	states := []protocol.ItemSlot{}
	var risk int64
	containers := [][]game.Item{}
	if inventory := p.Inventory(); inventory != nil {
		containers = append(containers, inventory.Items())
	}
	if equipment := p.Equipment(); equipment != nil {
		containers = append(containers, equipment.Items())
	}
	for _, container := range containers {
		for _, item := range container {
			if item.ID() <= 0 || item.Amount() <= 0 {
				continue
			}
			if keptCounts[keyOf(item)] > 0 {
				keptCounts[keyOf(item)]--
				continue
			}
			protected := cosmeticCounts[keyOf(item)] > 0
			if protected {
				cosmeticCounts[keyOf(item)]--
			}
			tradeable := item.IsTradeable(p.ItemDefinitions())
			lostOnDeath := !protected && (tradeable || item.IsLostOnDeath() || makesGrave)
			items = append(items, protocol.ItemSlot{
				Slot: len(items), ItemID: item.ID(), Quantity: item.Amount(),
			})
			state := protocol.ItemSlot{Slot: len(states), Quantity: 1}
			neverKept := map[string]any{"item": item, "neverKept": false}
			shared.emit("items:never-kept-on-death", neverKept)
			switch {
			case itemNameOf(item.ID()) == "Looting bag" || neverKept["neverKept"] == true:
				state.ItemID = 368
			case !lostOnDeath:
				state.ItemID = 323
			case makesGrave:
				feeQuery := map[string]any{
					"player": p,
					"items":  []map[string]any{{"id": item.ID(), "amount": 1}},
					"fee":    0,
				}
				shared.emit("gravestones:fee", feeQuery)
				fee, _ := attrInt(feeQuery["fee"])
				if fee < 0 {
					fee = 0
				}
				state.ItemID = 367
				state.Quantity = 1 + fee
			default:
				state.ItemID = 1991
			}
			states = append(states, state)
			if tradeable && lostOnDeath {
				value := int64(game.KeepValueFor(p, item))
				if value < 0 {
					value = 0
				}
				risk += value * int64(item.Amount())
				if risk > 9007199254740991 {
					risk = 9007199254740991
				}
			}
		}
	}
	keptIDs := []int{}
	for _, item := range toKeep {
		keptIDs = append(keptIDs, item.ID())
	}
	for len(keptIDs) < 4 {
		keptIDs = append(keptIDs, -1)
	}
	p.SetInterfaceId(4)
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendSubInterface(mainModalUID, 4, 0)
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(boolInt(settings.skullActive)),
		protocol.ScriptArgInt(boolInt(settings.protectItemPrayer)),
		protocol.ScriptArgInt(settings.wildernessLevel),
		protocol.ScriptArgInt(boolInt(settings.playerKill)),
		protocol.ScriptArgString(""),
		protocol.ScriptArgInt(len(toKeep)),
	}
	for _, id := range keptIDs {
		args = append(args, protocol.ScriptArgInt(id))
	}
	s.SendPacket(protocol.EncodeWidgetRunScript(972, args, nil, nil,
		map[int]protocol.ScriptInventorySnapshot{
			584: {Capacity: 50, Slots: items},
			468: {Capacity: 50, Slots: states},
		}))
	s.SendInterfaceFlagsRange((4<<16)|12, 0, 3, 1)
	s.SendString("Guide risk value:<br><col=ffffff>"+localeNumber(risk)+"</col>", (4<<16)|18)
}

// ItemsKeptOnDeathPlugin is ItemsKeptOnDeath.plugin.js.
var ItemsKeptOnDeathPlugin = plugins.Plugin{
	Name:        "ItemsKeptOnDeath",
	Description: "Items Kept on Death screen showing what you would keep or lose, with skull, Protect Item, PvP and Wilderness level toggles.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.OnInterfaceActionButton([]int{(387 << 16) | 5},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				if p.Busy() {
					if s := senderOf(p); s != nil {
						s.SendInterfaceRemoval()
					}
				}
				shared.mu.Lock()
				delete(keptPreviews, p)
				shared.mu.Unlock()
				openItemsKept(p, keptSettings(p))
				return true
			})
		api.OnInterfaceActionButton([]int{(4 << 16) | 12},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				if p.GetInterfaceId() != 4 {
					return false
				}
				settings := keptSettings(p)
				switch event.Action {
				case 0:
					settings.protectItemPrayer = !settings.protectItemPrayer
				case 1:
					settings.skullActive = !settings.skullActive
				case 2:
					settings.playerKill = !settings.playerKill
				case 3:
					if settings.wildernessLevel == 0 {
						settings.wildernessLevel = 21
					} else {
						settings.wildernessLevel = 0
					}
				default:
					return false
				}
				openItemsKept(p, settings)
				return true
			})
	},
}
