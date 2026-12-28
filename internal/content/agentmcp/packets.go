package agentmcp

import (
	"encoding/json"
	"fmt"

	"osrs-go-server/internal/protocol"
)

// packets.go — wire-packet builders for the client messages the
// AgentMcp tools inject. Each builder inverts the matching
// internal/protocol decoder (the round-trip tests in
// packets_test.go pin the layouts). Tools dispatch the built
// packets through the same turn queue real client packets take,
// so injected input is indistinguishable from client input.
//
// Where Go has a high-level opcode for a message (231 loc
// interact, 232 ground item, 240/241 inventory, 251 widget
// action, 252 dialogue continue) the builder uses it; NPC and
// player options and the spell/item-on family only exist as
// native opcodes and are built natively.

type packetWriter struct {
	b []byte
}

func (w *packetWriter) byte(v int) { w.b = append(w.b, byte(v)) }

func (w *packetWriter) bytes(v []byte) { w.b = append(w.b, v...) }

// short: big-endian u16.
func (w *packetWriter) short(v int) {
	w.b = append(w.b, byte(v>>8), byte(v))
}

// shortLE: little-endian u16.
func (w *packetWriter) shortLE(v int) {
	w.b = append(w.b, byte(v), byte(v>>8))
}

// shortAdd inverts Reader.ShortAdd (low byte first, -128).
func (w *packetWriter) shortAdd(v int) {
	w.b = append(w.b, byte(v)+128, byte(v>>8))
}

// shortAddLE inverts Reader.ShortAddLE (high byte first, low -128).
func (w *packetWriter) shortAddLE(v int) {
	w.b = append(w.b, byte(v>>8), byte(v)+128)
}

func (w *packetWriter) byteAdd(v int) { w.b = append(w.b, byte(v)+128) }
func (w *packetWriter) byteSub(v int) { w.b = append(w.b, byte(128-v)) }
func (w *packetWriter) byteNeg(v int) { w.b = append(w.b, byte(-v)) }

// int: big-endian i32.
func (w *packetWriter) int(v int32) {
	u := uint32(v)
	w.b = append(w.b, byte(u>>24), byte(u>>16), byte(u>>8), byte(u))
}

func (w *packetWriter) intLE(v int32) {
	u := uint32(v)
	w.b = append(w.b, byte(u), byte(u>>8), byte(u>>16), byte(u>>24))
}

// intME inverts Reader.IntME: value = (b2<<24)|(b3<<16)|(b0<<8)|b1.
func (w *packetWriter) intME(v int32) {
	u := uint32(v)
	w.b = append(w.b, byte(u>>8), byte(u), byte(u>>24), byte(u>>16))
}

// intIME inverts Reader.IntIME: value = (b1<<24)|(b0<<16)|(b3<<8)|b2.
func (w *packetWriter) intIME(v int32) {
	u := uint32(v)
	w.b = append(w.b, byte(u>>16), byte(u>>24), byte(u), byte(u>>8))
}

// str writes a NUL-terminated latin1 string (Reader.String).
func (w *packetWriter) str(s string) {
	for _, r := range s {
		if r < 256 {
			w.b = append(w.b, byte(r))
		} else {
			w.b = append(w.b, '?')
		}
	}
	w.b = append(w.b, 0)
}

func (w *packetWriter) packet(opcode byte) protocol.Packet {
	payload := make([]byte, len(w.b))
	copy(payload, w.b)
	return protocol.Packet{Opcode: opcode, Payload: payload}
}

func emptyPacket(opcode byte) protocol.Packet {
	return protocol.Packet{Opcode: opcode, Payload: []byte{}}
}

// --- session packets -------------------------------------------------

func buildLoginPacket(username, password string, revision int32, flags int) protocol.Packet {
	w := &packetWriter{}
	w.str(username)
	w.str(password)
	w.int(revision)
	w.byte(flags)
	return w.packet(protocol.ClientLogin)
}

func buildHandshakePacket(name string, clientType, capabilities int) protocol.Packet {
	w := &packetWriter{}
	w.str(name)
	w.byte(0) // no appearance block
	w.byte(clientType)
	w.byte(capabilities)
	return w.packet(protocol.ClientHandshake)
}

func buildLogoutPacket() protocol.Packet { return emptyPacket(protocol.ClientLogout) }

// --- movement / interaction ------------------------------------------

func buildMovePacket(x, y int, run bool, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.short(x)
	w.short(y)
	flags := modifierFlags << 1
	if run {
		flags |= 1
	}
	w.byte(flags)
	return w.packet(protocol.ClientWalk)
}

func buildNpcOptionPacket(index, clickType, modifierFlags int) (protocol.Packet, error) {
	w := &packetWriter{}
	switch clickType {
	case 1:
		w.byte(modifierFlags)
		w.shortAddLE(index)
		return w.packet(protocol.NativeOpNpc1Alt), nil
	case 2:
		w.shortAddLE(index)
		w.byte(modifierFlags)
		return w.packet(protocol.NativeOpNpc2), nil
	case 3:
		w.shortAdd(index)
		w.byteNeg(modifierFlags)
		return w.packet(protocol.NativeOpNpc3), nil
	case 4:
		w.byteNeg(modifierFlags)
		w.shortLE(index)
		return w.packet(protocol.NativeOpNpc4), nil
	case 5:
		w.byteAdd(modifierFlags)
		w.shortLE(index)
		return w.packet(protocol.NativeOpNpc1), nil
	}
	return protocol.Packet{}, fmt.Errorf("npc_option clickType must be 1-5, got %d", clickType)
}

func buildPlayerOptionPacket(index, option, modifierFlags int) (protocol.Packet, error) {
	w := &packetWriter{}
	switch option {
	case 1:
		w.byteSub(modifierFlags)
		w.short(index)
		return w.packet(protocol.NativeOpPlayer1), nil
	case 2:
		w.byte(modifierFlags)
		w.short(index)
		return w.packet(protocol.NativeOpPlayer2), nil
	case 3:
		w.byteSub(modifierFlags)
		w.short(index)
		return w.packet(protocol.NativeOpPlayer3), nil
	case 4:
		w.short(index)
		w.byteNeg(modifierFlags)
		return w.packet(protocol.NativeOpPlayer4), nil
	case 5:
		w.shortAddLE(index)
		w.byteSub(modifierFlags)
		return w.packet(protocol.NativeOpPlayer5), nil
	case 6:
		w.short(index)
		w.byteNeg(modifierFlags)
		return w.packet(protocol.NativeOpPlayer6), nil
	case 7:
		w.shortAdd(index)
		w.byteSub(modifierFlags)
		return w.packet(protocol.NativeOpPlayer7), nil
	case 8:
		w.byte(modifierFlags)
		w.shortAdd(index)
		return w.packet(protocol.NativeOpPlayer8), nil
	}
	return protocol.Packet{}, fmt.Errorf("player_option option must be 1-8, got %d", option)
}

func buildObjectOptionPacket(id, x, y int, action string, clickType int) protocol.Packet {
	w := &packetWriter{}
	w.short(id)
	w.short(x)
	w.short(y)
	w.byte(0)
	w.str(action)
	w.byte(clickType)
	return w.packet(protocol.ClientLocInteract)
}

func buildGroundItemPacket(stackID int32, x, y, itemID int, option string, optionIndex int) protocol.Packet {
	w := &packetWriter{}
	w.int(stackID)
	w.short(x)
	w.short(y)
	w.byte(0)
	w.short(itemID)
	w.int(0)
	w.str(option)
	w.byte(optionIndex)
	return w.packet(protocol.ClientGroundItemAction)
}

// buildGroundItemNativePacket builds a native OPOBJ packet (or
// EXAMINE_OBJ when optionIndex is 0 and examine is set) for
// send_packet messages that carry no stack id.
func buildGroundItemNativePacket(itemID, x, y, optionIndex, modifierFlags int, examine bool) (protocol.Packet, error) {
	w := &packetWriter{}
	if examine {
		w.short(itemID)
		w.shortLE(y)
		w.shortLE(x)
		return w.packet(protocol.NativeExamineObj), nil
	}
	switch optionIndex {
	case 1:
		w.byteSub(modifierFlags)
		w.shortLE(y)
		w.shortAdd(itemID)
		w.shortAdd(x)
		return w.packet(protocol.NativeOpObj1), nil
	case 2:
		w.shortAdd(x)
		w.shortLE(y)
		w.short(itemID)
		w.byte(modifierFlags)
		return w.packet(protocol.NativeOpObj2), nil
	case 3:
		w.shortLE(itemID)
		w.shortAdd(x)
		w.shortAddLE(y)
		w.byteSub(modifierFlags)
		return w.packet(protocol.NativeOpObj3), nil
	case 4:
		w.shortAddLE(itemID)
		w.shortAddLE(y)
		w.byteNeg(modifierFlags)
		w.shortAdd(x)
		return w.packet(protocol.NativeOpObj4), nil
	case 5:
		w.shortAdd(itemID)
		w.shortLE(x)
		w.shortLE(y)
		w.byteSub(modifierFlags)
		return w.packet(protocol.NativeOpObj5), nil
	}
	return protocol.Packet{}, fmt.Errorf("ground_item_action optionIndex must be 1-5, got %d", optionIndex)
}

// --- inventory --------------------------------------------------------

func buildInventoryActionPacket(slot, itemID int, option string) protocol.Packet {
	w := &packetWriter{}
	w.short(slot)
	w.short(itemID)
	w.int(0)
	w.str(option)
	return w.packet(protocol.ClientInventoryUse)
}

type useOnTarget struct {
	Kind    string // npc | loc | ground | player | inventory
	ID      int
	HasTile bool
	X, Y    int
	Level   int
	Slot    int // inventory targets
	ItemID  int // inventory targets
}

func useOnKindByte(kind string) int {
	switch kind {
	case protocol.UseOnTargetLoc:
		return 1
	case protocol.UseOnTargetGround:
		return 2
	case protocol.UseOnTargetPlayer:
		return 3
	case protocol.UseOnTargetInventory:
		return 4
	}
	return 0
}

func buildInventoryUseOnPacket(slot, itemID int, target useOnTarget) protocol.Packet {
	w := &packetWriter{}
	w.short(slot)
	w.short(itemID)
	kind := useOnKindByte(target.Kind)
	w.byte(kind)
	w.short(target.ID)
	if target.HasTile {
		w.byte(1)
		w.short(target.X)
		w.short(target.Y)
	} else {
		w.byte(0)
	}
	w.byte(target.Level)
	if kind == 4 {
		w.short(target.Slot)
		w.short(target.ItemID)
	}
	return w.packet(protocol.ClientInventoryUseOn)
}

func buildInventoryMovePacket(from, to int) protocol.Packet {
	w := &packetWriter{}
	w.short(from)
	w.short(to)
	return w.packet(protocol.ClientInventoryMove)
}

// --- widget actions ---------------------------------------------------

type widgetActionInput struct {
	WidgetID  int
	GroupID   int
	ChildID   int
	Option    string
	Target    string
	OpID      int
	ButtonNum int
	Slot      int // -1 = absent
	ItemID    int // -1 = absent
}

func buildWidgetActionPacket(in widgetActionInput) protocol.Packet {
	groupID, childID := in.GroupID, in.ChildID
	if groupID == 0 && childID == 0 && in.WidgetID != 0 {
		groupID = in.WidgetID >> 16
		childID = in.WidgetID & 0xffff
	}
	w := &packetWriter{}
	w.int(int32(in.WidgetID))
	w.short(groupID)
	w.short(childID)
	w.str(in.Option)
	w.str(in.Target)
	w.byte(in.OpID)
	w.byte(in.ButtonNum)
	w.short(0)
	w.short(0)
	w.byte(0)
	if in.Slot < 0 {
		w.short(0xffff)
	} else {
		w.short(in.Slot)
	}
	if in.ItemID < 0 {
		w.short(0xffff)
	} else {
		w.short(in.ItemID)
	}
	return w.packet(protocol.ClientWidgetAction)
}

// buildWidgetActionSubPacket builds the native IF_BUTTON_SUB
// packet carrying a submenu (sub-op) click.
func buildWidgetActionSubPacket(widgetID, slot, itemID, buttonNum, subOpID int) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(widgetID))
	w.short(slot)
	if itemID < 0 {
		w.short(0xffff)
	} else {
		w.short(itemID)
	}
	w.byte(buttonNum)
	sub := subOpID - 1
	if sub < 0 {
		sub = 0
	}
	w.byte(sub)
	return w.packet(protocol.NativeIfButtonSub)
}

func buildWidgetSimplePacket(widgetID int) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(widgetID))
	return w.packet(protocol.NativeIfButton)
}

type widgetTargetInput struct {
	TargetWidgetID, TargetSlot, TargetItemID int
	SourceWidgetID, SourceSlot, SourceItemID int
}

func buildWidgetTargetPacket(in widgetTargetInput) protocol.Packet {
	w := &packetWriter{}
	w.intIME(int32(in.TargetWidgetID))
	w.shortAddLE(in.TargetSlot)
	w.intLE(int32(in.SourceWidgetID))
	w.shortLE(in.SourceSlot)
	if in.SourceItemID < 0 {
		w.short(0xffff)
	} else {
		w.short(in.SourceItemID)
	}
	w.shortAddLE(in.TargetItemID)
	return w.packet(protocol.NativeIfButtont)
}

type widgetDragInput struct {
	TargetItemID, TargetWidgetID, TargetSlot int
	SourceItemID, SourceWidgetID, SourceSlot int
}

func buildWidgetDragPacket(in widgetDragInput) protocol.Packet {
	w := &packetWriter{}
	w.shortLE(in.TargetItemID)
	w.intLE(int32(in.TargetWidgetID))
	w.short(in.SourceItemID)
	w.shortAddLE(in.SourceSlot)
	w.intME(int32(in.SourceWidgetID))
	w.shortLE(in.TargetSlot)
	return w.packet(protocol.ClientIfButtond)
}

func buildWidgetPacket(open bool, groupID int, modal bool) protocol.Packet {
	w := &packetWriter{}
	if open {
		w.byte(0)
	} else {
		w.byte(1)
	}
	w.short(groupID)
	if modal {
		w.byte(1)
	} else {
		w.byte(0)
	}
	return w.packet(protocol.ClientWidget)
}

func buildInterfaceClosePacket() protocol.Packet { return emptyPacket(protocol.NativeIfClose) }

// --- chat / dialogue --------------------------------------------------

func chatKindByte(messageType string) int {
	switch messageType {
	case "game":
		return 1
	case "friends_chat":
		return 2
	case "autochat":
		return 3
	case "clan", "clan_chat":
		return 4
	}
	return 0
}

func buildChatPacket(text, messageType string, clanType int) protocol.Packet {
	w := &packetWriter{}
	kind := chatKindByte(messageType)
	w.byte(kind)
	if kind == 4 {
		w.byte(clanType)
	}
	w.str(text)
	return w.packet(protocol.ClientChat)
}

func buildDialogueContinuePacket(widgetID, childIndex int) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(widgetID))
	w.short(childIndex)
	return w.packet(protocol.ClientResumePausebutton)
}

func buildDialogueAmountPacket(amount int) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(amount))
	return w.packet(protocol.ClientResumeCountdialog)
}

func buildDialogueInputPacket(value string) protocol.Packet {
	w := &packetWriter{}
	w.str(value)
	return w.packet(protocol.ClientResumeNamedialog)
}

// --- social -----------------------------------------------------------

var friendsChatActionCodes = map[string]int{
	"join": 0, "leave": 1, "kick": 2, "add_friend": 3,
	"remove_friend": 4, "set_friend_rank": 5, "add_ignore": 6,
	"remove_ignore": 7,
}

func buildFriendsChatActionPacket(action, name string, rank int) (protocol.Packet, error) {
	code, ok := friendsChatActionCodes[action]
	if !ok {
		return protocol.Packet{}, fmt.Errorf("unknown friends_chat_action action %q", action)
	}
	w := &packetWriter{}
	w.byte(code)
	w.str(name)
	w.byte(rank)
	return w.packet(protocol.ClientFriendsChatAction), nil
}

func buildPrivateMessagePacket(recipient, text string) protocol.Packet {
	w := &packetWriter{}
	w.str(recipient)
	w.str(text)
	return w.packet(protocol.ClientPrivateMessage)
}

var clanChannelActionCodes = map[string]int{"kick": 0, "ban": 1, "mute": 2}

func buildClanChannelActionPacket(action string, value int, name string) (protocol.Packet, error) {
	code, ok := clanChannelActionCodes[action]
	if !ok {
		return protocol.Packet{}, fmt.Errorf("unknown clan_channel_action action %q", action)
	}
	w := &packetWriter{}
	w.byte(code)
	w.byte(value)
	w.str(name)
	return w.packet(protocol.ClientClanChannelAction), nil
}

func buildChatFilterPacket(publicMode, privateMode, tradeMode int) protocol.Packet {
	w := &packetWriter{}
	w.byte(publicMode)
	w.byte(privateMode)
	w.byte(tradeMode)
	return w.packet(protocol.ClientChatFilter)
}

func buildReportAbusePacket(name string, ruleID int, mute bool) protocol.Packet {
	w := &packetWriter{}
	w.str(name)
	w.byte(ruleID)
	if mute {
		w.byte(1)
	} else {
		w.byte(0)
	}
	return w.packet(protocol.ClientReportAbuse)
}

// --- bank / trade / misc ----------------------------------------------

func buildBankDepositInventoryPacket() protocol.Packet {
	return emptyPacket(protocol.ClientBankDepositInventory)
}

func buildBankDepositEquipmentPacket() protocol.Packet {
	return emptyPacket(protocol.ClientBankDepositEquipment)
}

func buildBankMovePacket(from, to, mode int, tab *int) protocol.Packet {
	w := &packetWriter{}
	w.short(from)
	w.short(to)
	w.byte(mode)
	if tab != nil {
		w.byte(*tab)
	}
	return w.packet(protocol.ClientBankMove)
}

var tradeActionCodes = map[string]int{
	"offer": 0, "remove": 1, "accept": 2, "decline": 3,
	"confirm_accept": 4, "confirm_decline": 5,
}

func buildTradeActionPacket(action string, slot, quantity, itemID int) (protocol.Packet, error) {
	code, ok := tradeActionCodes[action]
	if !ok {
		return protocol.Packet{}, fmt.Errorf("unknown trade_action action %q", action)
	}
	w := &packetWriter{}
	w.byte(code)
	w.short(slot)
	w.int(int32(quantity))
	if itemID < 0 {
		w.short(0xffff)
	} else {
		w.short(itemID)
	}
	return w.packet(protocol.ClientTradeAction), nil
}

func buildVarpTransmitPacket(varpID, value int) protocol.Packet {
	w := &packetWriter{}
	w.short(varpID)
	w.int(int32(value))
	return w.packet(protocol.ClientVarpTransmit)
}

func buildExamineNpcPacket(id int) protocol.Packet {
	w := &packetWriter{}
	w.shortAdd(id)
	return w.packet(protocol.NativeExamineNpc)
}

func buildExamineObjectPacket(id int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(id)
	return w.packet(protocol.NativeExamineLoc)
}

// --- item-on / spell-on ------------------------------------------------

func buildItemOnPlayerPacket(targetIndex, itemID, slot, widgetID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(targetIndex)
	w.shortAddLE(itemID)
	w.shortAdd(slot)
	w.int(int32(widgetID))
	w.byteAdd(modifierFlags)
	return w.packet(protocol.NativeOpPlayerU)
}

func buildItemOnNpcPacket(targetIndex, itemID, slot, widgetID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(slot)
	w.byte(modifierFlags)
	w.intME(int32(widgetID))
	w.shortLE(itemID)
	w.shortAddLE(targetIndex)
	return w.packet(protocol.NativeOpNpcU)
}

func buildItemOnObjectPacket(objectID, x, y, itemID, slot, widgetID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(slot)
	w.shortAdd(objectID)
	w.intLE(int32(widgetID))
	w.byteSub(modifierFlags)
	w.shortLE(x)
	w.short(y)
	w.shortAddLE(itemID)
	return w.packet(protocol.NativeOpLocU)
}

func buildItemOnGroundPacket(groundItemID, x, y, itemID, slot, widgetID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(groundItemID)
	w.shortAdd(y)
	w.intME(int32(widgetID))
	w.shortAdd(x)
	w.shortAddLE(slot)
	w.byteSub(modifierFlags)
	w.shortLE(itemID)
	return w.packet(protocol.NativeOpObjU)
}

func buildSpellOnPlayerPacket(targetIndex, spellWidget, spellChild, spellItemID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.byteNeg(modifierFlags)
	w.shortLE(spellItemID)
	w.shortLE(spellChild)
	w.intIME(int32(spellWidget))
	w.shortLE(targetIndex)
	return w.packet(protocol.NativeOpPlayerT)
}

func buildSpellOnNpcPacket(targetIndex, spellWidget, spellChild, spellItemID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.short(targetIndex)
	w.intLE(int32(spellWidget))
	w.short(spellChild)
	w.shortAdd(spellItemID)
	w.byteAdd(modifierFlags)
	return w.packet(protocol.NativeOpNpcT)
}

func buildSpellOnObjectPacket(objectID, x, y, spellWidget, spellChild, spellItemID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.shortAddLE(y)
	w.shortAdd(objectID)
	w.shortAdd(spellChild)
	w.intLE(int32(spellWidget))
	w.short(x)
	w.shortLE(spellItemID)
	w.byteNeg(modifierFlags)
	return w.packet(protocol.NativeOpLocT)
}

func buildSpellOnGroundPacket(groundItemID, x, y, spellWidget, spellChild, spellItemID, modifierFlags int) protocol.Packet {
	w := &packetWriter{}
	w.intLE(int32(spellWidget))
	w.shortAdd(spellChild)
	w.shortAdd(groundItemID)
	w.shortAddLE(x)
	w.short(y)
	w.byte(modifierFlags)
	w.shortAddLE(spellItemID)
	return w.packet(protocol.NativeOpLocTAlt)
}

// --- remaining message types (send_packet surface) ---------------------

func buildTeleportPacket(x, y, level int) protocol.Packet {
	w := &packetWriter{}
	w.short(x)
	w.short(y)
	w.byte(level)
	return w.packet(protocol.ClientTeleport)
}

func buildFacePacket(rotation *int, x, y *int) protocol.Packet {
	w := &packetWriter{}
	if rotation != nil {
		w.byte(1)
		w.short(*rotation)
	} else {
		w.byte(0)
	}
	if x != nil && y != nil {
		w.byte(1)
		w.short(*x)
		w.short(*y)
	} else {
		w.byte(0)
	}
	return w.packet(protocol.ClientFace)
}

func buildEmotePacket(index int, loop bool) protocol.Packet {
	w := &packetWriter{}
	w.short(index)
	if loop {
		w.byte(1)
	} else {
		w.byte(0)
	}
	return w.packet(protocol.ClientEmote)
}

func buildWorldMapClickPacket(x, y, level int) protocol.Packet {
	packed := int32((level&0xf)<<28 | (x&0x3fff)<<14 | (y & 0x3fff))
	w := &packetWriter{}
	w.intIME(packed)
	return w.packet(protocol.NativeWorldMapClick)
}

func buildPathfindPacket(id, fromX, fromY, level, toX, toY, size int) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(id))
	w.short(fromX)
	w.short(fromY)
	w.byte(level)
	w.short(toX)
	w.short(toY)
	w.byte(size)
	return w.packet(protocol.ClientPathfind)
}

func buildItemSpawnerSearchPacket(query string) protocol.Packet {
	w := &packetWriter{}
	w.str(query)
	return w.packet(protocol.ClientItemSpawnerSearch)
}

func buildInteractionStopPacket() protocol.Packet { return emptyPacket(protocol.ClientInteractStop) }

func buildSetHeadingPacket(heading int) protocol.Packet {
	w := &packetWriter{}
	w.byte(heading & 15)
	return w.packet(protocol.NativeSetHeading)
}

func buildWorldEntityOptionPacket(index, clickType, modifierFlags int) (protocol.Packet, error) {
	w := &packetWriter{}
	switch clickType {
	case 1:
		w.shortLE(index)
		w.byteSub(modifierFlags)
		return w.packet(protocol.NativeOpWorldEntity1), nil
	case 2:
		w.shortAdd(index)
		w.byteAdd(modifierFlags)
		return w.packet(protocol.NativeOpWorldEntity2), nil
	case 3:
		w.short(index)
		w.byteNeg(modifierFlags)
		return w.packet(protocol.NativeOpWorldEntity3), nil
	case 4:
		w.byteSub(modifierFlags)
		w.short(index)
		return w.packet(protocol.NativeOpWorldEntity4), nil
	case 5:
		w.byteAdd(modifierFlags)
		w.shortLE(index)
		return w.packet(protocol.NativeOpWorldEntity5), nil
	case 6:
		w.shortAddLE(index)
		return w.packet(protocol.NativeOpWorldEntity6), nil
	}
	return protocol.Packet{}, fmt.Errorf("world_entity_option clickType must be 1-6, got %d", clickType)
}

func buildAppearancePacket(gender int, kits, colors []int) protocol.Packet {
	w := &packetWriter{}
	w.byte(gender)
	for i := 0; i < 7; i++ {
		v := -1
		if i < len(kits) {
			v = kits[i]
		}
		w.short(v)
	}
	for i := 0; i < 5; i++ {
		v := 0
		if i < len(colors) {
			v = colors[i]
		}
		w.byte(v)
	}
	return w.packet(protocol.NativeAppearanceSet)
}

func buildPluginMessagePacket(channel string, data map[string]any) (protocol.Packet, error) {
	raw, err := json.Marshal(map[string]any{"channel": channel, "data": data})
	if err != nil {
		return protocol.Packet{}, err
	}
	return protocol.Packet{Opcode: protocol.ClientPluginMessage, Payload: raw}, nil
}

func buildMovementInputPacket(seq, dx, dy, rotation, duration int, active, running bool) protocol.Packet {
	w := &packetWriter{}
	w.int(int32(seq))
	w.short(dx)
	w.short(dy)
	w.short(rotation)
	w.byte(duration)
	flags := 0
	if active {
		flags |= 1
	}
	if running {
		flags |= 2
	}
	w.byte(flags)
	return w.packet(protocol.ClientMovementInput)
}

func buildHelloPacket() protocol.Packet {
	w := &packetWriter{}
	w.str("")
	w.str("")
	return w.packet(protocol.ClientHello)
}

func buildPingPacket(value int32) protocol.Packet {
	w := &packetWriter{}
	w.int(value)
	return w.packet(protocol.ClientPing)
}

func buildLoginForgetPacket(username, token string) protocol.Packet {
	w := &packetWriter{}
	w.str(username)
	w.str(token)
	return w.packet(protocol.ClientLoginForget)
}

func buildCharacterNamePacket(opcode byte, name string) protocol.Packet {
	w := &packetWriter{}
	w.str(name)
	return w.packet(opcode)
}

func buildCharacterDeletePacket(name, confirmName string) protocol.Packet {
	w := &packetWriter{}
	w.str(name)
	w.str(confirmName)
	return w.packet(protocol.ClientCharacterDelete)
}

func buildLocalTriggerPacket(opcodeParam, widgetID, childIndex, itemID int, argsData []byte) protocol.Packet {
	w := &packetWriter{}
	w.short(12 + len(argsData))
	w.intLE(int32(opcodeParam))
	w.shortLE(childIndex)
	w.intLE(int32(widgetID))
	if itemID < 0 {
		w.shortLE(0xffff)
	} else {
		w.shortLE(itemID)
	}
	w.bytes(argsData)
	return w.packet(protocol.NativeIfTriggeroplocal)
}

// --- send_packet translation -------------------------------------------

func msgInt(m map[string]any, key string, def int) int {
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	case int:
		return n
	}
	return def
}

func msgIntPtr(m map[string]any, key string) *int {
	if _, ok := m[key]; !ok || m[key] == nil {
		return nil
	}
	v := msgInt(m, key, 0)
	return &v
}

func msgString(m map[string]any, key, def string) string {
	if s, ok := m[key].(string); ok {
		return s
	}
	return def
}

func msgBool(m map[string]any, key string, def bool) bool {
	if b, ok := m[key].(bool); ok {
		return b
	}
	return def
}

func msgMap(m map[string]any, key string) map[string]any {
	if sub, ok := m[key].(map[string]any); ok {
		return sub
	}
	return nil
}

// msgBytes decodes a JSON byte payload: an array of numbers, or
// a Node Buffer JSON object ({type:"Buffer",data:[...]}).
func msgBytes(v any) ([]byte, error) {
	switch t := v.(type) {
	case []any:
		out := make([]byte, 0, len(t))
		for _, e := range t {
			f, ok := e.(float64)
			if !ok {
				return nil, fmt.Errorf("byte payload entries must be numbers")
			}
			out = append(out, byte(int(f)))
		}
		return out, nil
	case map[string]any:
		if data, ok := t["data"]; ok {
			return msgBytes(data)
		}
	}
	return nil, fmt.Errorf("byte payload must be an array of numbers")
}

func msgIntList(v any) []int {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(arr))
	for _, e := range arr {
		if f, ok := e.(float64); ok {
			out = append(out, int(f))
		}
	}
	return out
}

// buildMessage translates one TS ClientMessage JSON object (the
// send_packet tool's input) into a wire packet.
func buildMessage(m map[string]any) (protocol.Packet, error) {
	typ := msgString(m, "type", "")
	switch typ {
	case "login":
		return buildLoginPacket(msgString(m, "username", ""), msgString(m, "password", ""), int32(msgInt(m, "revision", 0)), msgInt(m, "flags", 0)), nil
	case "handshake":
		return buildHandshakePacket(msgString(m, "name", ""), msgInt(m, "clientType", 0), msgInt(m, "capabilities", 0)), nil
	case "logout":
		return buildLogoutPacket(), nil
	case "move":
		return buildMovePacket(msgInt(m, "worldX", 0), msgInt(m, "worldY", 0), msgBool(m, "run", false), msgInt(m, "modifierFlags", 0)), nil
	case "npc_option":
		return buildNpcOptionPacket(msgInt(m, "index", 0), msgInt(m, "clickType", 0), msgInt(m, "modifierFlags", 0))
	case "player_option":
		return buildPlayerOptionPacket(msgInt(m, "index", 0), msgInt(m, "option", 0), msgInt(m, "modifierFlags", 0))
	case "object_option":
		return buildObjectOptionPacket(msgInt(m, "id", 0), msgInt(m, "x", 0), msgInt(m, "y", 0), msgString(m, "action", ""), msgInt(m, "clickType", 0)), nil
	case "ground_item_action":
		itemID, x, y := msgInt(m, "itemId", 0), msgInt(m, "x", 0), msgInt(m, "y", 0)
		option := msgString(m, "option", "")
		if _, hasStack := m["stackId"]; hasStack {
			return buildGroundItemPacket(int32(msgInt(m, "stackId", 0)), x, y, itemID, option, msgInt(m, "optionIndex", 0)), nil
		}
		if option == "Examine" {
			return buildGroundItemNativePacket(itemID, x, y, 0, msgInt(m, "modifierFlags", 0), true)
		}
		idx := msgInt(m, "optionIndex", 0)
		if idx == 0 && option == "Take" {
			idx = 3
		}
		if idx == 0 {
			return protocol.Packet{}, fmt.Errorf("ground_item_action needs stackId or optionIndex in Go (the high-level packet names a stack)")
		}
		return buildGroundItemNativePacket(itemID, x, y, idx, msgInt(m, "modifierFlags", 0), false)
	case "inventory_action":
		return buildInventoryActionPacket(msgInt(m, "slot", 0), msgInt(m, "itemId", 0), msgString(m, "option", "")), nil
	case "inventory_use_on":
		target := useOnTarget{Kind: protocol.UseOnTargetNpc, Level: 0}
		if t := msgMap(m, "target"); t != nil {
			target.Kind = msgString(t, "kind", protocol.UseOnTargetNpc)
			target.ID = msgInt(t, "id", 0)
			target.Level = msgInt(t, "level", 0)
			target.Slot = msgInt(t, "slot", 0)
			target.ItemID = msgInt(t, "itemId", 0)
			if xp, yp := msgIntPtr(t, "x"), msgIntPtr(t, "y"); xp != nil && yp != nil {
				target.HasTile = true
				target.X, target.Y = *xp, *yp
			}
		}
		return buildInventoryUseOnPacket(msgInt(m, "slot", 0), msgInt(m, "itemId", 0), target), nil
	case "inventory_move":
		return buildInventoryMovePacket(msgInt(m, "from", 0), msgInt(m, "to", 0)), nil
	case "widget_action":
		widgetID := msgInt(m, "widgetId", 0)
		if msgBool(m, "simple", false) {
			return buildWidgetSimplePacket(widgetID), nil
		}
		if sub := msgInt(m, "subOpId", 0); sub > 0 {
			return buildWidgetActionSubPacket(widgetID, msgInt(m, "slot", 0), msgInt(m, "itemId", -1), msgInt(m, "buttonNum", 0), sub), nil
		}
		return buildWidgetActionPacket(widgetActionInput{
			WidgetID: widgetID, GroupID: msgInt(m, "groupId", 0), ChildID: msgInt(m, "childId", 0),
			Option: msgString(m, "option", ""), Target: msgString(m, "target", ""),
			OpID: msgInt(m, "opId", 0), ButtonNum: msgInt(m, "buttonNum", 0),
			Slot: msgInt(m, "slot", -1), ItemID: msgInt(m, "itemId", -1),
		}), nil
	case "widget_target":
		return buildWidgetTargetPacket(widgetTargetInput{
			TargetWidgetID: msgInt(m, "targetWidgetId", 0), TargetSlot: msgInt(m, "targetSlot", 0), TargetItemID: msgInt(m, "targetItemId", 0),
			SourceWidgetID: msgInt(m, "sourceWidgetId", 0), SourceSlot: msgInt(m, "sourceSlot", 0), SourceItemID: msgInt(m, "sourceItemId", -1),
		}), nil
	case "widget_drag":
		return buildWidgetDragPacket(widgetDragInput{
			TargetItemID: msgInt(m, "targetItemId", 0), TargetWidgetID: msgInt(m, "targetWidgetId", 0), TargetSlot: msgInt(m, "targetSlot", 0),
			SourceItemID: msgInt(m, "sourceItemId", 0), SourceWidgetID: msgInt(m, "sourceWidgetId", 0), SourceSlot: msgInt(m, "sourceSlot", 0),
		}), nil
	case "widget":
		return buildWidgetPacket(msgString(m, "action", "open") == "open", msgInt(m, "groupId", 0), msgBool(m, "modal", false)), nil
	case "interface_close":
		return buildInterfaceClosePacket(), nil
	case "chat":
		return buildChatPacket(msgString(m, "text", ""), msgString(m, "messageType", "public"), msgInt(m, "clanType", 0)), nil
	case "clan_chat":
		return buildChatPacket(msgString(m, "text", ""), "clan", msgInt(m, "clanType", 0)), nil
	case "dialogue_continue":
		return buildDialogueContinuePacket(msgInt(m, "widgetId", 0), msgInt(m, "childIndex", 0)), nil
	case "dialogue_amount":
		return buildDialogueAmountPacket(msgInt(m, "amount", 0)), nil
	case "dialogue_input":
		return buildDialogueInputPacket(msgString(m, "value", "")), nil
	case "friends_chat_action":
		action := m
		if sub := msgMap(m, "action"); sub != nil {
			action = sub
		}
		return buildFriendsChatActionPacket(msgString(action, "action", ""), msgString(action, "name", ""), msgInt(action, "rank", 0))
	case "private_message":
		return buildPrivateMessagePacket(msgString(m, "recipient", ""), msgString(m, "text", "")), nil
	case "clan_channel_action":
		return buildClanChannelActionPacket(msgString(m, "action", ""), msgInt(m, "value", 0), msgString(m, "name", ""))
	case "chat_filter":
		public := msgInt(m, "publicMode", msgInt(m, "public", 0))
		private := msgInt(m, "privateMode", msgInt(m, "private", 0))
		trade := msgInt(m, "tradeMode", msgInt(m, "trade", 0))
		return buildChatFilterPacket(public, private, trade), nil
	case "report_abuse":
		return buildReportAbusePacket(msgString(m, "name", ""), msgInt(m, "ruleId", 0), msgBool(m, "mute", false)), nil
	case "trade_action":
		return buildTradeActionPacket(msgString(m, "action", ""), msgInt(m, "slot", 0), msgInt(m, "quantity", 0), msgInt(m, "itemId", -1))
	case "varp_transmit":
		return buildVarpTransmitPacket(msgInt(m, "varpId", 0), msgInt(m, "value", 0)), nil
	case "bank_deposit_inventory":
		return buildBankDepositInventoryPacket(), nil
	case "bank_deposit_equipment":
		return buildBankDepositEquipmentPacket(), nil
	case "bank_move":
		mode := msgInt(m, "mode", 0)
		if msgBool(m, "insert", false) {
			mode = 1
		}
		return buildBankMovePacket(msgInt(m, "from", 0), msgInt(m, "to", 0), mode, msgIntPtr(m, "tab")), nil
	case "examine_npc":
		return buildExamineNpcPacket(msgInt(m, "id", 0)), nil
	case "examine_object":
		return buildExamineObjectPacket(msgInt(m, "id", 0)), nil
	case "item_on_player":
		return buildItemOnPlayerPacket(msgInt(m, "targetIndex", 0), msgInt(m, "itemId", 0), msgInt(m, "slot", 0), msgInt(m, "widgetId", 3214), msgInt(m, "modifierFlags", 0)), nil
	case "item_on_npc":
		return buildItemOnNpcPacket(msgInt(m, "targetIndex", 0), msgInt(m, "itemId", 0), msgInt(m, "slot", 0), msgInt(m, "widgetId", 3214), msgInt(m, "modifierFlags", 0)), nil
	case "item_on_object":
		return buildItemOnObjectPacket(msgInt(m, "objectId", 0), msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "itemId", 0), msgInt(m, "slot", 0), msgInt(m, "widgetId", 3214), msgInt(m, "modifierFlags", 0)), nil
	case "item_on_ground":
		return buildItemOnGroundPacket(msgInt(m, "groundItemId", 0), msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "itemId", 0), msgInt(m, "slot", 0), msgInt(m, "widgetId", 3214), msgInt(m, "modifierFlags", 0)), nil
	case "spell_on_player":
		return buildSpellOnPlayerPacket(msgInt(m, "targetIndex", 0), msgInt(m, "spellWidget", 0), msgInt(m, "spellChild", 0), msgInt(m, "spellItemId", 0), msgInt(m, "modifierFlags", 0)), nil
	case "spell_on_npc":
		return buildSpellOnNpcPacket(msgInt(m, "targetIndex", 0), msgInt(m, "spellWidget", 0), msgInt(m, "spellChild", 0), msgInt(m, "spellItemId", 0), msgInt(m, "modifierFlags", 0)), nil
	case "spell_on_object":
		return buildSpellOnObjectPacket(msgInt(m, "objectId", 0), msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "spellWidget", 0), msgInt(m, "spellChild", 0), msgInt(m, "spellItemId", 0), msgInt(m, "modifierFlags", 0)), nil
	case "spell_on_ground":
		return buildSpellOnGroundPacket(msgInt(m, "groundItemId", 0), msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "spellWidget", 0), msgInt(m, "spellChild", 0), msgInt(m, "spellItemId", 0), msgInt(m, "modifierFlags", 0)), nil
	case "teleport":
		return buildTeleportPacket(msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "level", 0)), nil
	case "face":
		return buildFacePacket(msgIntPtr(m, "rotation"), msgIntPtr(m, "x"), msgIntPtr(m, "y")), nil
	case "emote":
		return buildEmotePacket(msgInt(m, "index", 0), msgBool(m, "loop", false)), nil
	case "world_map_click":
		return buildWorldMapClickPacket(msgInt(m, "x", 0), msgInt(m, "y", 0), msgInt(m, "level", 0)), nil
	case "pathfind":
		return buildPathfindPacket(msgInt(m, "id", 0), msgInt(m, "fromX", 0), msgInt(m, "fromY", 0), msgInt(m, "level", 0), msgInt(m, "toX", 0), msgInt(m, "toY", 0), msgInt(m, "size", 1)), nil
	case "item_spawner_search":
		return buildItemSpawnerSearchPacket(msgString(m, "query", "")), nil
	case "interaction_stop":
		return buildInteractionStopPacket(), nil
	case "set_heading":
		return buildSetHeadingPacket(msgInt(m, "heading", 0)), nil
	case "world_entity_option":
		return buildWorldEntityOptionPacket(msgInt(m, "index", 0), msgInt(m, "clickType", 0), msgInt(m, "modifierFlags", 0))
	case "appearance":
		return buildAppearancePacket(msgInt(m, "gender", 0), msgIntList(m["kits"]), msgIntList(m["colors"])), nil
	case "plugin_message":
		data := msgMap(m, "data")
		if data == nil {
			data = map[string]any{}
		}
		return buildPluginMessagePacket(msgString(m, "channel", ""), data)
	case "movement_input":
		return buildMovementInputPacket(msgInt(m, "seq", 0), msgInt(m, "dx", 0), msgInt(m, "dy", 0), msgInt(m, "rotation", 0), msgInt(m, "duration", 0), msgBool(m, "active", false), msgBool(m, "running", false)), nil
	case "hello":
		return buildHelloPacket(), nil
	case "ping":
		return buildPingPacket(int32(msgInt(m, "value", 0))), nil
	case "login_forget":
		return buildLoginForgetPacket(msgString(m, "username", ""), msgString(m, "token", "")), nil
	case "character_select":
		return buildCharacterNamePacket(protocol.ClientCharacterSelect, msgString(m, "name", "")), nil
	case "character_create":
		return buildCharacterNamePacket(protocol.ClientCharacterCreate, msgString(m, "name", "")), nil
	case "character_delete":
		return buildCharacterDeletePacket(msgString(m, "name", ""), msgString(m, "confirmName", "")), nil
	case "local_trigger":
		args, err := msgBytes(m["argsData"])
		if err != nil {
			return protocol.Packet{}, fmt.Errorf("local_trigger argsData: %v", err)
		}
		return buildLocalTriggerPacket(msgInt(m, "opcodeParam", 0), msgInt(m, "widgetId", 0), msgInt(m, "childIndex", 0), msgInt(m, "itemId", -1), args), nil
	case "raw":
		payload, err := msgBytes(m["payload"])
		if err != nil {
			return protocol.Packet{}, fmt.Errorf("raw payload: %v", err)
		}
		return protocol.Packet{Opcode: byte(msgInt(m, "opcode", 0)), Payload: payload}, nil
	}
	return protocol.Packet{}, fmt.Errorf("unsupported message type %q", typ)
}
