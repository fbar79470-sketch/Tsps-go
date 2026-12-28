package interfaces

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// CustomShops (CustomShops.plugin.js, 211 lines): the
// ::shops interface (30009) browsing custom-shops.json
// shops beside the shop interface, with a buy-noted toggle
// answered on shop:delivery. The shop list and opener are
// injected (SetCustomShopSource); unwired, no shops are
// available. The shipped custom-shops.json is empty, so
// ::shops reports none until shops are added there.

const (
	customShopsGroup        = 30009
	customShopsOverlayHost  = (161 << 16) | 34
	customShopsRows         = 32
	customShopsRowHeight    = 28
	customShopsBuyNotedAttr = "custom-shops:buy-noted"
	customShopsShopMain     = 300 // ShopManager.MAIN_INTERFACE_ID
)

const (
	csRoot            = 0
	csLeftPanel       = 1
	csShopContainer   = 2
	csLeftTitle       = 3
	csLeftView        = 4
	csLeftScrollbar   = 5
	csNotedToggle     = 6
	csBackgroundStart = 20
	csIconStart       = 60
	csLabelStart      = 100
)

func csUID(component int) int { return (customShopsGroup << 16) | component }

func buildCustomShopsInterface() map[string]any {
	group := createWidgetGroup(customShopsGroup)
	root := group.add(csRoot, -1, map[string]any{
		"rawWidth": 680, "rawHeight": 320, "width": 680, "height": 320,
		"xPositionMode": 1, "yPositionMode": 1, "fitToViewport": true,
	})
	group.add(csLeftPanel, root, map[string]any{
		"type": typeRectangle, "rawY": 20, "rawWidth": 164, "rawHeight": 300,
		"width": 164, "height": 300, "filled": true,
		"color": 0x211b16, "mouseOverColor": 0x211b16, "opacity": 16,
	})
	group.add(csShopContainer, root, map[string]any{
		"rawX": 168, "rawWidth": 488, "rawHeight": 320, "width": 488, "height": 320,
	})
	group.add(csLeftTitle, root, map[string]any{
		"type": typeText, "rawX": 4, "rawY": 26, "rawWidth": 140, "rawHeight": 18,
		"width": 140, "height": 18, "text": "<col=ffd27f>Custom shops</col>",
		"fontId": 496, "textColor": 0xffd27f, "textShadowed": true,
		"xTextAlignment": 1, "yTextAlignment": 1,
	})
	listHeight := customShopsRows * customShopsRowHeight
	list := group.add(csLeftView, root, map[string]any{
		"rawX": 4, "rawY": 48, "rawWidth": 140, "rawHeight": 240,
		"width": 140, "height": 240, "scrollWidth": 140, "scrollHeight": listHeight,
	})
	group.add(csLeftScrollbar, root, map[string]any{
		"rawX": 146, "rawY": 48, "rawWidth": 16, "rawHeight": 240,
		"width": 16, "height": 240, "noClickThrough": true,
	})
	group.add(csNotedToggle, root, map[string]any{
		"type": typeText, "rawX": 4, "rawY": 292, "rawWidth": 156, "rawHeight": 24,
		"width": 156, "height": 24, "text": "Buy noted: Off",
		"fontId": 494, "textColor": 0xe8ded0, "textShadowed": true,
		"xTextAlignment": 1, "yTextAlignment": 1,
		"actions": []any{"Toggle"}, "flags": flagOp1,
	})
	for row := 0; row < customShopsRows; row++ {
		y := row * customShopsRowHeight
		group.add(csBackgroundStart+row, list, map[string]any{
			"type": typeRectangle, "rawY": y, "rawWidth": 140, "rawHeight": 26,
			"width": 140, "height": 26, "filled": true,
			"color": 0x211b16, "mouseOverColor": 0x3a3125, "opacity": 32,
		})
		group.add(csIconStart+row, list, map[string]any{
			"type": typeGraphic, "rawX": 4, "rawY": y + 2,
			"rawWidth": 24, "rawHeight": 22, "width": 24, "height": 22,
			"itemQuantityMode": 0,
		})
		group.add(csLabelStart+row, list, map[string]any{
			"type": typeText, "rawX": 32, "rawY": y,
			"rawWidth": 104, "rawHeight": 26, "width": 104, "height": 26,
			"text": "", "fontId": 494, "textColor": 0xe8ded0,
			"textShadowed": true, "yTextAlignment": 1,
			"actions": []any{"Select"}, "flags": flagOp1,
		})
	}
	definition := group.definition()
	definition["scroll"] = []any{map[string]any{
		"viewComponent": csLeftView, "scrollbarComponent": csLeftScrollbar,
		"contentHeight": listHeight,
	}}
	return definition
}

func (s *state) customShopSelected(p *game.Player, shops []CustomShopEntry) *CustomShopEntry {
	s.mu.Lock()
	selectedID, has := s.customShopSelect[p]
	s.mu.Unlock()
	if has {
		for i := range shops {
			if shops[i].ID == selectedID {
				return &shops[i]
			}
		}
	}
	if len(shops) == 0 {
		return nil
	}
	s.mu.Lock()
	s.customShopSelect[p] = shops[0].ID
	s.mu.Unlock()
	return &shops[0]
}

func (s *state) customShopsCanUse(p *game.Player) bool {
	s.mu.Lock()
	wilderness := s.wilderness
	s.mu.Unlock()
	if wilderness != nil && wilderness(p.Location()) {
		p.SendMessage("You cannot open shops in the Wilderness.")
		return false
	}
	if game.InCombat(&p.Mobile) {
		p.SendMessage("You cannot open shops while in combat.")
		return false
	}
	if p.Busy() && p.GetInterfaceId() != customShopsShopMain {
		p.SendMessage("You cannot open shops while busy.")
		return false
	}
	return true
}

func (s *state) customShopsRenderNoted(p *game.Player) {
	noted := p.GetAttribute(customShopsBuyNotedAttr) == true
	colour, word := "ff9040", "Off"
	if noted {
		colour, word = "00ff00", "On"
	}
	if sender := senderOf(p); sender != nil {
		sender.SendString("Buy noted: <col="+colour+">"+word+"</col>", csUID(csNotedToggle))
	}
}

func (s *state) customShopsRender(p *game.Player, shops []CustomShopEntry) {
	shop := s.customShopSelected(p, shops)
	sender := senderOf(p)
	if sender == nil {
		return
	}
	s.customShopsRenderNoted(p)
	for row := 0; row < customShopsRows; row++ {
		var entry *CustomShopEntry
		if row < len(shops) {
			entry = &shops[row]
		}
		hidden := entry == nil
		label := ""
		if entry != nil {
			label = entry.Name
			if shop != nil && entry.ID == shop.ID {
				label = "<col=ffffff>" + entry.Name + "</col>"
			}
		}
		sender.SendString(label, csUID(csLabelStart+row))
		sender.SendInterfaceDisplayState(csUID(csBackgroundStart+row), hidden)
		sender.SendInterfaceDisplayState(csUID(csIconStart+row), hidden)
		sender.SendInterfaceDisplayState(csUID(csLabelStart+row), hidden)
		if entry != nil {
			sender.SendItemOnInterfaces(csUID(csIconStart+row), entry.IconItemID, 1)
		}
	}
}

func (s *state) customShopsOpen(p *game.Player, shop *CustomShopEntry) {
	if shop == nil {
		p.SendMessage("No custom shops are available.")
		return
	}
	s.mu.Lock()
	s.customShopSelect[p] = shop.ID
	open := s.customShopOpen
	s.mu.Unlock()
	if sender := senderOf(p); sender != nil {
		sender.SendSubInterface(customShopsOverlayHost, customShopsGroup, 0)
	}
	if open != nil && open(p, shop.ID, csUID(csShopContainer)) {
		s.customShopsRender(p, s.customShops())
	}
}

// customShopsDeliverNoted is the shop:delivery leg: a
// buy-noted purchase from the selected custom shop delivers
// the note form.
func (s *state) customShopsDeliverNoted(payload any) {
	event, ok := payload.(*game.ShopDeliveryEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if p.GetAttribute(customShopsBuyNotedAttr) != true {
		return
	}
	s.mu.Lock()
	selectedID, has := s.customShopSelect[p]
	s.mu.Unlock()
	if !has || selectedID != event.ShopID || event.DeliverID != event.ItemID {
		return
	}
	source := p.ItemDefinitions()
	if source == nil || source.IsStackable(event.DeliverID) {
		return
	}
	notes, ok := source.(interface{ NoteID(id int) int })
	if !ok {
		return
	}
	noteID := notes.NoteID(event.DeliverID)
	if noteID <= 0 {
		return
	}
	if source.IsNoted(noteID) && source.UnNote(noteID) == event.DeliverID {
		event.DeliverID = noteID
	}
}

// CustomShopsPlugin is the CustomShops entry.
var CustomShopsPlugin = plugins.Plugin{
	Name:        "CustomShops",
	Description: "A ::shops interface for browsing this server's custom shops, loaded from custom-shops.json.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(customShopsBuyNotedAttr, false)
		api.RegisterCustomInterface(buildCustomShopsInterface())
		api.RegisterCommand("shops", func(event *game.CommandEvent) bool {
			p := event.Player
			if shared.customShopsCanUse(p) {
				shared.customShopsOpen(p, shared.customShopSelected(p, shared.customShops()))
			}
			return true
		}, 0, "Browse custom shops")
		rowUIDs := make([]int, customShopsRows)
		for row := range rowUIDs {
			rowUIDs[row] = csUID(csLabelStart + row)
		}
		api.OnInterfaceActionButton(rowUIDs, func(event *plugins.InterfaceActionClickEvent) bool {
			p := event.Player
			if p.GetInterfaceId() != customShopsShopMain || !shared.customShopsCanUse(p) {
				return true
			}
			row := (event.ButtonID & 0xffff) - csLabelStart
			shops := shared.customShops()
			if row >= 0 && row < len(shops) {
				shared.customShopsOpen(p, &shops[row])
			}
			return true
		})
		api.OnInterfaceActionButton([]int{csUID(csNotedToggle)},
			func(event *plugins.InterfaceActionClickEvent) bool {
				p := event.Player
				shared.mu.Lock()
				_, selected := shared.customShopSelect[p]
				shared.mu.Unlock()
				if p.GetInterfaceId() != customShopsShopMain || !selected ||
					!shared.customShopsCanUse(p) {
					return true
				}
				p.SetAttribute(customShopsBuyNotedAttr,
					p.GetAttribute(customShopsBuyNotedAttr) != true)
				shared.customShopsRenderNoted(p)
				return true
			})
		api.OnCustomEvent("shop:delivery", shared.customShopsDeliverNoted)
	},
}
