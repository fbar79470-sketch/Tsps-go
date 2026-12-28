package areas

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// FossilStorage (330 + data): crate interface with 30 fossil
// types cap 510, bench build, fossil cleaning with kit.
// Interface clicks filter by cache-resolved component ids at
// click time (registration may precede definitions).

var fossilNames = []string{
	"fossil_small_1", "fossil_small_2", "fossil_small_3", "fossil_small_4", "fossil_small_5",
	"fossil_medium_1", "fossil_medium_2", "fossil_medium_3", "fossil_medium_4", "fossil_medium_5",
	"fossil_large_1", "fossil_large_2", "fossil_large_3", "fossil_large_4", "fossil_large_5",
	"fossil_plant_1", "fossil_plant_2", "fossil_plant_3", "fossil_plant_4", "fossil_plant_5",
	"fossil_rare_1", "fossil_rare_2", "fossil_rare_3", "fossil_rare_4", "fossil_rare_5", "fossil_rare_6",
	"fossil_small_unid", "fossil_medium_unid", "fossil_large_unid", "fossil_rare_unid",
}

var fossilCleaningSets = map[string][][]string{
	"fossil_small_unid":  {{"fossil_small_1", "fossil_small_2", "fossil_small_3", "fossil_small_4", "fossil_small_5"}},
	"fossil_medium_unid": {{"fossil_medium_1", "fossil_medium_2", "fossil_medium_3", "fossil_medium_4", "fossil_medium_5"}},
	"fossil_large_unid": {
		{"fossil_large_1", "fossil_large_2", "fossil_large_3", "fossil_large_4", "fossil_large_5"},
		{"fossil_plant_1", "fossil_plant_2", "fossil_plant_3", "fossil_plant_4", "fossil_plant_5"},
	},
	"fossil_rare_unid": {{"fossil_rare_1", "fossil_rare_2", "fossil_rare_3", "fossil_rare_4", "fossil_rare_5", "fossil_rare_6"}},
}

type fossilTool struct {
	message string
	anim    string
	graphic string
	sound   int
}

var fossilTools = []fossilTool{
	{"You clean the fossil with your brush.", "vm_player_use_specimen_brush", "vm_specimen_brush_dust_spotanim", 3594},
	{"You clean the fossil with your rock pick.", "vm_player_use_rockpick", "vm_rockpick_dust_spotanim", 3593},
}

const fossilBenchAttr = "fossil-storage:bench-built"

func fossilAttr(name string) string {
	return "fossil-storage:" + strings.ReplaceAll(strings.TrimPrefix(name, "fossil_"), "_", "-")
}

func (s *state) fossilNameByID(id int) string {
	for _, name := range fossilNames {
		if s.objID(name) == id && id >= 0 {
			return name
		}
	}
	return ""
}

func fossilStored(p *game.Player, name string) int {
	return attrInt(p, fossilAttr(name))
}

func (s *state) fossilSetStored(p *game.Player, name string, amount int) {
	p.SetAttribute(fossilAttr(name), amount)
	sendVarbit(p, s.varbitID("fossil_storage_"+strings.TrimPrefix(name, "fossil_")), amount)
}

func (s *state) fossilIsOpen(p *game.Player) bool {
	id := s.interfaceID("fossil_storage")
	return id >= 0 && p.GetInterfaceId() == id
}

func (s *state) fossilPinLocked(p *game.Player, resume func()) bool {
	req := map[string]any{
		"player": p, "feature": "fossil-storage", "resume": resume,
	}
	s.emitEvent("bank-pin:guard", req)
	locked, _ := req["locked"].(bool)
	return locked
}

func (s *state) fossilOpen(p *game.Player) bool {
	if s.fossilPinLocked(p, func() { s.fossilOpen(p) }) {
		return true
	}
	snd := richSenderOf(p)
	if snd == nil {
		return true
	}
	sideInv := s.componentID("fossil_storage_inv:inv")
	snd.SendInterfaceRemoval()
	for _, name := range fossilNames {
		sendVarbit(p, s.varbitID("fossil_storage_"+strings.TrimPrefix(name, "fossil_")),
			fossilStored(p, name))
	}
	snd.SendInterfaceScriptWithArgs(917, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	if id := s.interfaceID("fossil_storage"); id >= 0 {
		snd.SendInterface(id)
	}
	if modal := s.componentID("toplevel_osrs_stretch:sidemodal"); modal >= 0 {
		if side := s.interfaceID("fossil_storage_inv"); side >= 0 {
			snd.MountSubInterface(modal, side, 0)
		}
	}
	snd.SendInterfaceScriptWithArgs(149,
		game.ClientScriptInt(sideInv),
		game.ClientScriptInt(s.inventoryID("inv")),
		game.ClientScriptInt(4), game.ClientScriptInt(7),
		game.ClientScriptInt(0), game.ClientScriptInt(-1),
		game.ClientScriptString("Deposit 1"), game.ClientScriptString("Deposit 5"),
		game.ClientScriptString("Deposit 10"), game.ClientScriptString("Deposit All"),
		game.ClientScriptString("Deposit X"))
	flags := (1 << 1) | (1 << 2) | (1 << 3) | (1 << 4) | (1 << 5) | (1 << 10)
	snd.SendInterfaceFlagsRange(sideInv, 0, 27, flags)
	snd.SendInterfaceFlagsRange(s.componentID("fossil_storage:list"), 0, len(fossilNames)-1, flags)
	p.Inventory().RefreshItems()
	return true
}

func (s *state) fossilStore(p *game.Player, id, wanted int) int {
	name := s.fossilNameByID(id)
	if name == "" {
		return 0
	}
	amount := min(wanted, p.Inventory().GetAmount(id), 510-fossilStored(p, name))
	if amount <= 0 {
		return 0
	}
	p.Inventory().DeleteNumber(id, amount)
	s.fossilSetStored(p, name, fossilStored(p, name)+amount)
	return amount
}

func (s *state) fossilTake(p *game.Player, name string, wanted int) int {
	id := s.objID(name)
	asked := min(wanted, fossilStored(p, name))
	amount := 0
	if asked > 0 && id >= 0 {
		amount = p.Inventory().GetAddableAmount(game.NewItem(id, asked))
	}
	if amount <= 0 {
		return 0
	}
	s.fossilSetStored(p, name, fossilStored(p, name)-amount)
	p.Inventory().Adds(id, amount)
	return amount
}

func (s *state) fossilItemName(id int) string {
	if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil {
			return def.Name
		}
	}
	return ""
}

func (s *state) fossilExamine(p *game.Player, id int) {
	text := ""
	if s.defs != nil {
		if def := s.defs.GetItem(id); def != nil && def.Examine != nil {
			text = *def.Examine
		}
	}
	p.SendMessage(text)
}

func fossilAskAmount(p *game.Player, then func(int)) {
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { then(max(0, amount)) },
	})
	if snd := senderOf(p); snd != nil {
		snd.SendEnterAmountPrompt("Enter amount:")
	}
}

func fossilAmountFor(op int) int {
	switch op {
	case 4:
		return 1 << 30
	case 2:
		return 5
	case 3:
		return 10
	default:
		return 1
	}
}

func (s *state) fossilDepositOne(p *game.Player, id, wanted int) {
	name := s.fossilNameByID(id)
	if name == "" {
		return
	}
	amount := s.fossilStore(p, id, wanted)
	p.Inventory().RefreshItems()
	if amount > 0 {
		p.SendMessage(fmt.Sprintf("You store %s x %d.", s.fossilItemName(id), amount))
	} else if fossilStored(p, name) >= 510 {
		p.SendMessage("Your fossil storage can't hold any more of those.")
	}
}

func (s *state) fossilWithdrawOne(p *game.Player, name string, wanted int) {
	if s.fossilPinLocked(p, func() { s.fossilOpen(p) }) {
		return
	}
	amount := s.fossilTake(p, name, wanted)
	p.Inventory().RefreshItems()
	if amount > 0 {
		p.SendMessage(fmt.Sprintf("You withdraw %s x %d.", s.fossilItemName(s.objID(name)), amount))
	} else if fossilStored(p, name) > 0 && wanted > 0 {
		p.SendMessage("You don't have enough inventory space.")
	}
}

func (s *state) fossilInterfaceClick(event *plugins.InterfaceActionClickEvent) {
	p := event.Player
	if p == nil || !s.fossilIsOpen(p) {
		return
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	switch event.ButtonID {
	case s.componentID("fossil_storage_inv:inv"):
		event.Handled = true
		items := p.Inventory().Items()
		if event.Slot < 0 || event.Slot >= len(items) || items[event.Slot].ID() <= 0 {
			return
		}
		id := items[event.Slot].ID()
		switch op {
		case 10:
			s.fossilExamine(p, id)
		case 5:
			fossilAskAmount(p, func(amount int) { s.fossilDepositOne(p, id, amount) })
		default:
			s.fossilDepositOne(p, id, fossilAmountFor(op))
		}
	case s.componentID("fossil_storage:list"):
		event.Handled = true
		if s.fossilPinLocked(p, func() { s.fossilOpen(p) }) {
			return
		}
		if event.Slot < 0 || event.Slot >= len(fossilNames) {
			return
		}
		name := fossilNames[event.Slot]
		if fossilStored(p, name) <= 0 {
			return
		}
		switch op {
		case 10:
			s.fossilExamine(p, s.objID(name))
		case 5:
			fossilAskAmount(p, func(amount int) { s.fossilWithdrawOne(p, name, amount) })
		default:
			s.fossilWithdrawOne(p, name, fossilAmountFor(op))
		}
	case s.componentID("fossil_storage:inv2chest"):
		event.Handled = true
		for _, name := range fossilNames {
			if id := s.objID(name); id >= 0 {
				s.fossilStore(p, id, 1<<30)
			}
		}
		p.Inventory().RefreshItems()
	case s.componentID("fossil_storage:chest2inv"):
		event.Handled = true
		if s.fossilPinLocked(p, func() { s.fossilOpen(p) }) {
			return
		}
		for _, name := range fossilNames {
			s.fossilTake(p, name, 1<<30)
		}
		p.Inventory().RefreshItems()
	}
}

func (s *state) fossilBenchBuilt(p *game.Player) bool {
	return attrInt(p, fossilBenchAttr) == 1
}

func (s *state) fossilSendBench(p *game.Player) {
	value := 0
	if s.fossilBenchBuilt(p) {
		value = 1
	}
	sendVarbit(p, s.varbitID("fossil_bench"), value)
}

func (s *state) fossilBuildBench(event *plugins.ObjectInteractionEvent) bool {
	if benchID := s.locID("fossil_cleaning_bench"); benchID < 0 || event.ObjectID != benchID {
		return false
	}
	p := event.Player
	if p.Skills().CurrentLevel(game.SkillConstruction) < 5 {
		p.SendMessage("You need a Construction level of 5 to build the cleaning bench.")
		return true
	}
	nailID := -1
	for _, name := range []string{
		"nails_bronze", "nails_iron", "nails", "nails_black",
		"nails_mithril", "nails_adamant", "nails_rune",
	} {
		if id := s.objID(name); id >= 0 && p.Inventory().GetAmount(id) >= 5 {
			nailID = id
			break
		}
	}
	plankID, hammerID := s.objID("woodplank"), s.objID("hammer")
	if plankID < 0 || p.Inventory().GetAmount(plankID) < 5 ||
		nailID < 0 || hammerID < 0 || p.Inventory().GetAmount(hammerID) <= 0 {
		p.SendMessage("You need 5 planks, 5 nails and a hammer to build the cleaning bench.")
		return true
	}
	p.Inventory().DeleteNumber(plankID, 5)
	p.Inventory().DeleteNumber(nailID, 5)
	p.Inventory().RefreshItems()
	p.Skills().AddExperiences(game.SkillConstruction, 100)
	p.SetAttribute(fossilBenchAttr, 1)
	s.fossilSendBench(p)
	p.SendMessage("You build the cleaning bench.")
	return true
}

type fossilKitRequest struct {
	Player *game.Player
	HasKit *bool
}

func (s *state) fossilHasKit(p *game.Player) bool {
	req := &fossilKitRequest{Player: p}
	s.emitEvent("archaeology:has-kit", req)
	return req.HasKit != nil && *req.HasKit
}

func (s *state) fossilCleanOne(p *game.Player) bool {
	items := p.Inventory().Items()
	slot := -1
	var sets [][]string
	for i, item := range items {
		if candidate, ok := fossilCleaningSets[s.fossilNameByID(item.ID())]; ok {
			slot, sets = i, candidate
			break
		}
	}
	if slot < 0 {
		return false
	}
	set := sets[s.pickIndex(len(sets))]
	result := s.objID(set[s.pickIndex(len(set))])
	tool := fossilTools[s.pickIndex(len(fossilTools))]
	p.Inventory().SetItem(slot, game.NewItem(result, 1))
	p.Inventory().RefreshItems()
	if seq := s.seqID(tool.anim); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	if graphic := s.spotanimID(tool.graphic); graphic >= 0 {
		p.PerformGraphic(graphic, 0, 0)
	}
	if snd := richSenderOf(p); snd != nil {
		snd.SendSoundEffect(tool.sound, 1, 0, 1)
	}
	p.SendMessage(tool.message)
	return true
}

func (s *state) fossilCleanAll(p *game.Player, bench game.Location) {
	s.mu.Lock()
	if s.fossilCleaning == nil {
		s.fossilCleaning = map[*game.Player]int{}
	}
	s.fossilCleaning[p]++
	run := s.fossilCleaning[p]
	s.mu.Unlock()
	wait := 1
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(int64) bool {
		s.mu.Lock()
		current := s.fossilCleaning[p] == run
		s.mu.Unlock()
		if !current || !p.IsRegistered() {
			return true
		}
		wait--
		if wait > 0 {
			return false
		}
		at := p.Location()
		near := at.Z == bench.Z &&
			max(abs(at.X-bench.X), abs(at.Y-bench.Y)) <= 2
		if !near || !s.fossilHasKit(p) || !s.fossilCleanOne(p) {
			return true
		}
		wait = 6
		return false
	})
	tm.Schedule(task)
}

func (s *state) fossilItemOnLoc(event *plugins.ItemOnObjectEvent) {
	if event.Handled {
		return
	}
	p := event.Player
	for _, crate := range []string{"fossil_storage_crate1", "fossil_storage_crate2"} {
		if crateID := s.locID(crate); crateID >= 0 && event.ObjectID == crateID && s.fossilNameByID(event.ItemID) != "" {
			event.Handled = true
			s.fossilDepositOne(p, event.ItemID, 1<<30)
			return
		}
	}
	if benchID := s.locID("fossil_cleaning_bench"); benchID < 0 || event.ObjectID != benchID || !s.fossilBenchBuilt(p) {
		return
	}
	event.Handled = true
	if _, ok := fossilCleaningSets[s.fossilNameByID(event.ItemID)]; !ok {
		p.SendMessage("Nothing interesting happens.")
		return
	}
	if !s.fossilHasKit(p) {
		statementDialogue(p, "You will need a full archaeology kit to clean your finds. Wear leather gloves and boots and have a rock pick, trowel and specimen brush. You can find them in the tool crate.")
		return
	}
	s.fossilCleanAll(p, event.Location)
}

var FossilStoragePlugin = plugins.Plugin{
	Name:        "FossilStorage",
	Description: "Fossil Island Museum Camp's fossil storage crates and the cleaning bench that cleans unidentified fossils.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		for _, name := range fossilNames {
			api.PersistAttribute(fossilAttr(name), 0)
		}
		api.PersistAttribute(fossilBenchAttr, 0)
		api.OnObjectInteractionNamed("Fossil Storage", map[string]plugins.ObjectInteractionHandler{
			"Open": func(event *plugins.ObjectInteractionEvent) bool {
				return shared.fossilOpen(event.Player)
			},
		})
		api.OnObjectInteractionNamed("Table parts", map[string]plugins.ObjectInteractionHandler{
			"Build": shared.fossilBuildBench,
		})
		api.OnObjectInteractionNamed("Fossil cleaning bench", map[string]plugins.ObjectInteractionHandler{
			"Use": func(event *plugins.ObjectInteractionEvent) bool {
				event.Player.SendMessage("Use your fossil on the bench to clean it.")
				return true
			},
		})
		api.OnItemOnObject(shared.fossilItemOnLoc, nil)
		api.OnInterfaceActionClick(shared.fossilInterfaceClick)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			p := event.Player
			for _, name := range fossilNames {
				if amount := fossilStored(p, name); amount > 0 {
					sendVarbit(p, shared.varbitID("fossil_storage_"+strings.TrimPrefix(name, "fossil_")), amount)
				}
			}
			if shared.fossilBenchBuilt(p) {
				shared.fossilSendBench(p)
			}
		})
	},
}
