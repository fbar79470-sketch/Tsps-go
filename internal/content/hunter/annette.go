package hunter

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Annette.Hunter.js — Annette's drift-net storage (2,000),
// nets interface, dialogue. Citations are line numbers in
// Annette.Hunter.js.
//
// Interface ids are TS's own constants (Annette.Hunter.js
// :14-19, from `yarn dump:widget 309` / `307`): the cache
// scripts draw the stored nets from fossil_driftnet_store
// (varbit 243). There is no cache-id resolution for widget
// ids in Go — the numbers are the interface ids themselves —
// so they are constants here, as in TS.

// annetteStoreInterface / annetteSideInterface are
// STORE_INTERFACE / SIDE_INTERFACE (:14-15).
const (
	annetteStoreInterface = 309 // fossil_driftnet_store
	annetteSideInterface  = 307 // fossil_driftnet_sidestore
)

// annetteStoredNetsUID / annetteSideItemsUID are
// STORED_NETS_UID / SIDE_ITEMS_UID (:16-17).
const (
	annetteStoredNetsUID = (annetteStoreInterface << 16) | 5
	annetteSideItemsUID  = annetteSideInterface << 16
)

// annetteStoredVarbit is STORED_VARBIT (:18):
// fossil_driftnet_store.
const annetteStoredVarbit = 243

// annetteCapacity is CAPACITY (:19): 2,000 nets.
const annetteCapacity = 2000

// annetteOps are the op slots as the cache scripts set them
// (OP, :24).
const (
	annetteOpOne      = 1
	annetteOpFive     = 2
	annetteOpX        = 3
	annetteOpAll      = 4
	annetteOpBanknote = 9
	annetteOpExamine  = 10
)

// annetteOpFlags is OPS_1_TO_10 (:20).
const annetteOpFlags = 0x7fe

// annetteNetsInterface is NETS_INTERFACE (:21).
const annetteNetsInterface = "Annette's Nets"

// ensureAnnetteState allocates the Annette slice state.
func (s *shared) ensureAnnetteState() {
	if s.annetteState == nil {
		s.annetteState = &annetteState{}
	}
	if s.annetteState.openedAt == nil {
		s.annetteState.openedAt = map[*game.Player]*game.GameObject{}
	}
}

// annetteNetIDs is Annette.Hunter.js netIds (:26-29): the
// drift net and its noted form.
func (s *shared) annetteNetIDs() (net, note int) {
	net = s.resolveItemIDD("DRIFT_NET")
	note = -1
	if s.tablesOK() && s.tables.defs != nil && net > 0 {
		if def := s.tables.defs.GetItem(net); def != nil && def.Note > 0 {
			note = def.Note
		}
	}
	return net, note
}

// annetteSendStored is Annette.Hunter.js sendStored (:31-33).
func (s *shared) annetteSendStored(p *game.Player) {
	hunterSendVarbit(p, annetteStoredVarbit, attrInt(s.driftNetAttr(p)["stored"]))
}

// annetteOpen is Annette.Hunter.js open (:35-43).
func (s *shared) annetteOpen(p *game.Player, annette *game.GameObject) {
	if p == nil {
		return
	}
	s.ensureAnnetteState()
	s.annetteState.openedAt[p] = annette
	s.annetteSendStored(p)
	if p.Session == nil {
		return
	}
	if w, ok := p.Session.(interface {
		SendInterfaceSet(interfaceID, sidebarInterfaceID int)
		SendInterfaceFlagsRange(uid, from, to, setting int)
	}); ok {
		w.SendInterfaceSet(annetteStoreInterface, annetteSideInterface)
		w.SendInterfaceFlagsRange(annetteStoredNetsUID, 0, 0, annetteOpFlags)
		w.SendInterfaceFlagsRange(annetteSideItemsUID, 0, 27, annetteOpFlags)
	}
	p.SetInterfaceId(annetteStoreInterface)
	p.Inventory().RefreshItems()
}

// annetteTalk is Annette.Hunter.js talk (:45-52): Talk-to
// plays her standard dialogue when the transcript answers,
// else opens her interface directly.
func (s *shared) annetteTalk(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	req := &game.StartNamedRequest{
		Player: p, NPCID: s.resolveNPCIDD("ANNETTE"), HasNPCID: true,
		DefinitionName: "Annette", Variant: "standard-dialogue", HasVariant: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	if req.Handled {
		s.ensureAnnetteState()
		s.annetteState.openedAt[p] = obj
	} else {
		s.annetteOpen(p, obj)
	}
	return true
}

// annetteNets is Annette.Hunter.js nets (:54-57).
func (s *shared) annetteNets(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	if obj != nil && s.nearbyObject(p, obj) {
		s.annetteOpen(p, obj)
	}
	return true
}

// annetteAction is Annette.Hunter.js action (:60-66): her
// transcript's "opens Annette's Nets" step.
func (s *shared) annetteAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil {
		return
	}
	if event.NPCID != s.resolveNPCIDD("ANNETTE") || !strings.HasPrefix(event.Target, annetteNetsInterface) {
		return
	}
	s.ensureAnnetteState()
	annette := s.annetteState.openedAt[event.Player]
	event.Handled = true
	event.End = true
	if annette != nil && s.nearbyObject(event.Player, annette) {
		s.annetteOpen(event.Player, annette)
	}
}

// annetteUsing is Annette.Hunter.js using (:69-72): her
// interface is open and she is still in reach.
func (s *shared) annetteUsing(p *game.Player) bool {
	if p == nil || s.annetteState == nil {
		return false
	}
	annette := s.annetteState.openedAt[p]
	return annette != nil && p.GetInterfaceId() == annetteStoreInterface && s.nearbyObject(p, annette)
}

// annetteStore is Annette.Hunter.js store (:74-76).
func (s *shared) annetteStore(p *game.Player, id, wanted int) {
	if s.annetteUsing(p) {
		s.annetteDeposit(p, id, wanted)
	}
}

// annetteDeposit is Annette.Hunter.js deposit (:78-84).
func (s *shared) annetteDeposit(p *game.Player, id, wanted int) {
	attr := s.driftNetAttr(p)
	amount := minInt(wanted, p.Inventory().GetAmount(id))
	amount = minInt(amount, annetteCapacity-attrInt(attr["stored"]))
	if amount <= 0 || !s.exchange(p, []itemAmount{{ID: id, Amount: amount}}, nil, true) {
		return
	}
	attr["stored"] = attrInt(attr["stored"]) + amount
	s.annetteSendStored(p)
}

// annetteWithdraw is Annette.Hunter.js withdraw (:86-95).
func (s *shared) annetteWithdraw(p *game.Player, wanted int, noted bool) {
	if !s.annetteUsing(p) {
		return
	}
	attr := s.driftNetAttr(p)
	net, note := s.annetteNetIDs()
	stored := attrInt(attr["stored"])
	amount := minInt(wanted, stored)
	if !noted {
		amount = minInt(amount, p.Inventory().GetFreeSlots())
	}
	if amount <= 0 {
		if stored > 0 {
			p.Inventory().Full()
		}
		return
	}
	give := net
	if noted {
		give = note
	}
	if give <= 0 || !s.exchange(p, nil, []itemAmount{{ID: give, Amount: amount}}, true) {
		p.Inventory().Full()
		return
	}
	attr["stored"] = stored - amount
	s.annetteSendStored(p)
}

// annetteAskAmount is Annette.Hunter.js askAmount (:97-100):
// the slayer offer precedent — SetEnteredAmountAction plus
// the run-client-script 108 prompt packet.
func annetteAskAmount(p *game.Player, action func(amount int)) {
	if p == nil {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) {
			if amount < 0 {
				amount = 0
			}
			action(amount)
		},
	})
	if p.Session != nil {
		p.Session.SendPacket(protocol.EncodeRunClientScript(108, []protocol.ScriptArg{
			protocol.ScriptArgString("Enter amount:"),
		}))
	}
}

// annetteExamine is Annette.Hunter.js examine (:102-104).
func (s *shared) annetteExamine(p *game.Player) {
	if p == nil {
		return
	}
	net, _ := s.annetteNetIDs()
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetItem(net); def != nil && def.Examine != nil {
			p.SendMessage(*def.Examine)
		}
	}
}

// annetteStoredClick is Annette.Hunter.js storedClick
// (:106-114).
func (s *shared) annetteStoredClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !s.annetteUsing(event.Player) {
		return true
	}
	p := event.Player
	op := event.OpID
	if !event.HasOpID {
		op = event.Action
	}
	switch op {
	case annetteOpExamine:
		s.annetteExamine(p)
	case annetteOpX:
		annetteAskAmount(p, func(amount int) { s.annetteWithdraw(p, amount, false) })
	case annetteOpBanknote:
		s.annetteWithdraw(p, annetteCapacity, true)
	default:
		amount := annetteCapacity
		if op == annetteOpOne {
			amount = 1
		} else if op == annetteOpFive {
			amount = 5
		}
		s.annetteWithdraw(p, amount, false)
	}
	return true
}

// annetteSideClick is Annette.Hunter.js sideClick (:116-124).
func (s *shared) annetteSideClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if !s.annetteUsing(event.Player) {
		return true
	}
	p := event.Player
	op := event.OpID
	if !event.HasOpID {
		op = event.Action
	}
	slot := event.Slot
	if slot < 0 || slot >= len(p.Inventory().Items()) {
		return true
	}
	item := p.Inventory().Items()[slot]
	net, note := s.annetteNetIDs()
	if item.ID() != net && item.ID() != note {
		return true
	}
	switch op {
	case annetteOpExamine:
		s.annetteExamine(p)
	case annetteOpX:
		id := item.ID()
		annetteAskAmount(p, func(amount int) { s.annetteStore(p, id, amount) })
	default:
		amount := annetteCapacity
		if op == annetteOpOne {
			amount = 1
		} else if op == annetteOpFive {
			amount = 5
		}
		s.annetteStore(p, item.ID(), amount)
	}
	return true
}

// annetteUse is Annette.Hunter.js use (:127-132): drift nets
// used on her are stored, noted or not.
func (s *shared) annetteUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	net, note := s.annetteNetIDs()
	if event.ItemID != net && event.ItemID != note {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	if obj != nil && s.nearbyObject(p, obj) {
		s.annetteDeposit(p, event.ItemID, annetteCapacity)
	}
	return true
}

// registerAnnette wires the Annette hooks
// (Hunter.plugin.js:115-117): Talk-to/Nets on the yellow
// Annette object, the two interface button UIDs, the
// drift-net item-on-object use (noted), and the
// npc-dialogue:action step that opens her interface.
func (s *shared) registerAnnette(api *plugins.Api) {
	s.ensureAnnetteState()
	api.OnObjectInteractionNamed("<col=ffff00>Annette</col>", map[string]plugins.ObjectInteractionHandler{
		"Talk-to": s.annetteTalk,
		"Nets":    s.annetteNets,
	})
	api.OnInterfaceActionButton([]int{annetteStoredNetsUID, annetteSideItemsUID}, s.annetteButtonClick)
	api.OnItemOnObjectNamed("Drift net", "<col=ffff00>Annette</col>", s.annetteUse, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(true)})
	api.OnCustomEvent("npc-dialogue:action", s.annetteAction)
}

// annetteButtonClick dispatches the two interface button UIDs
// to their click handlers.
func (s *shared) annetteButtonClick(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil {
		return false
	}
	if event.ButtonID == annetteStoredNetsUID {
		return s.annetteStoredClick(event)
	}
	return s.annetteSideClick(event)
}
