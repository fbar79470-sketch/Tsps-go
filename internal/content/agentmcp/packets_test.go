package agentmcp

import (
	"bytes"
	"encoding/json"
	"testing"

	"osrs-go-server/internal/protocol"
)

// packets_test.go — round-trip tests: every builder's output is
// fed to the matching internal/protocol decoder and the decoded
// fields must match the builder inputs.

func TestPacketLoginHandshakeRoundTrip(t *testing.T) {
	p := buildLoginPacket("agentone", "secretpw", 242, 0)
	user, pass, rev, flags, hasFlags, err := protocol.DecodeLogin(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if user != "agentone" || pass != "secretpw" || rev != 242 || flags != 0 || !hasFlags {
		t.Fatalf("login round trip: %q %q %d %d %v", user, pass, rev, flags, hasFlags)
	}
	h := buildHandshakePacket("agentone", 0, 0)
	name, clientType, caps, err := protocol.DecodeHandshake(h.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if name != "agentone" || clientType != 0 || caps != 0 {
		t.Fatalf("handshake round trip: %q %d %d", name, clientType, caps)
	}
}

func TestPacketMoveRoundTrip(t *testing.T) {
	p := buildMovePacket(3222, 3218, true, 0)
	x, y, run, mods, err := protocol.DecodeWalkFull(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if x != 3222 || y != 3218 || !run || mods != 0 {
		t.Fatalf("move round trip: %d %d %v %d", x, y, run, mods)
	}
}

func TestPacketNpcOptionsRoundTrip(t *testing.T) {
	for clickType := 1; clickType <= 5; clickType++ {
		p, err := buildNpcOptionPacket(1234, clickType, 0)
		if err != nil {
			t.Fatal(err)
		}
		got, err := protocol.DecodeNpcOption(p.Opcode, p.Payload)
		if err != nil {
			t.Fatalf("clickType %d: %v", clickType, err)
		}
		if got.Index != 1234 || got.ClickType != clickType {
			t.Fatalf("clickType %d round trip: %+v", clickType, got)
		}
	}
	if _, err := buildNpcOptionPacket(1, 6, 0); err == nil {
		t.Fatal("clickType 6 should error")
	}
}

func TestPacketPlayerOptionsRoundTrip(t *testing.T) {
	for option := 1; option <= 8; option++ {
		p, err := buildPlayerOptionPacket(77, option, 0)
		if err != nil {
			t.Fatal(err)
		}
		got, err := protocol.DecodePlayerOption(p.Opcode, p.Payload)
		if err != nil {
			t.Fatalf("option %d: %v", option, err)
		}
		if got.Index != 77 || got.Option != option {
			t.Fatalf("option %d round trip: %+v", option, got)
		}
	}
}

func TestPacketObjectAndGroundRoundTrip(t *testing.T) {
	p := buildObjectOptionPacket(3093, 3222, 3218, "Open", 0)
	got, err := protocol.DecodeLocInteract(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 3093 || got.X != 3222 || got.Y != 3218 || got.Action != "Open" {
		t.Fatalf("loc interact round trip: %+v", got)
	}

	g := buildGroundItemPacket(42, 3222, 3218, 995, "Take", 3)
	gg, err := protocol.DecodeGroundItemActionHigh(g.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if gg.ItemID != 995 || gg.X != 3222 || gg.Y != 3218 || gg.Option != "Take" || gg.StackID != 42 || gg.OptionIndex != 3 {
		t.Fatalf("ground high round trip: %+v", gg)
	}

	for idx := 1; idx <= 5; idx++ {
		n, err := buildGroundItemNativePacket(995, 3222, 3218, idx, 0, false)
		if err != nil {
			t.Fatal(err)
		}
		ng, err := protocol.DecodeGroundItemAction(n.Opcode, n.Payload)
		if err != nil {
			t.Fatalf("native ground %d: %v", idx, err)
		}
		if ng.ItemID != 995 || ng.X != 3222 || ng.Y != 3218 || ng.OptionIndex != idx {
			t.Fatalf("native ground %d round trip: %+v", idx, ng)
		}
	}
}

func TestPacketInventoryRoundTrip(t *testing.T) {
	p := buildInventoryActionPacket(5, 995, "Drop")
	got, err := protocol.DecodeInventoryUse(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if got.Slot != 5 || got.ItemID != 995 || got.Option != "Drop" || got.WidgetID != 3214 {
		t.Fatalf("inventory action round trip: %+v", got)
	}

	u := buildInventoryUseOnPacket(5, 995, useOnTarget{Kind: protocol.UseOnTargetNpc, ID: 77, HasTile: true, X: 3222, Y: 3218, Level: 0})
	ug, err := protocol.DecodeInventoryUseOn(u.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ug.Slot != 5 || ug.ItemID != 995 || ug.Target.Kind != protocol.UseOnTargetNpc || ug.Target.ID != 77 || ug.Target.X != 3222 || ug.Target.Y != 3218 {
		t.Fatalf("use-on npc round trip: %+v", ug)
	}

	ui := buildInventoryUseOnPacket(5, 995, useOnTarget{Kind: protocol.UseOnTargetInventory, ID: 995, Slot: 9, ItemID: 996})
	uig, err := protocol.DecodeInventoryUseOn(ui.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if uig.Target.Kind != protocol.UseOnTargetInventory || uig.Target.Slot != 9 || uig.Target.ItemID != 996 {
		t.Fatalf("use-on inventory round trip: %+v", uig)
	}

	mv := buildInventoryMovePacket(3, 7)
	mvg, err := protocol.DecodeInventoryMove(mv.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if mvg.From != 3 || mvg.To != 7 {
		t.Fatalf("inventory move round trip: %+v", mvg)
	}
}

func TestPacketWidgetRoundTrip(t *testing.T) {
	p := buildWidgetActionPacket(widgetActionInput{
		WidgetID: (12 << 16) | 12, Option: "Withdraw-All", ButtonNum: 1, Slot: 4, ItemID: 995,
	})
	got, err := protocol.DecodeWidgetActionHigh(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if got.GroupID != 12 || got.ChildID != 12 || got.Option != "Withdraw-All" || got.ButtonNum != 1 || got.Slot != 4 || got.ItemID != 995 {
		t.Fatalf("widget high round trip: %+v", got)
	}

	s := buildWidgetActionSubPacket(149<<16, 2, 995, 2, 3)
	sg, err := protocol.DecodeWidgetAction(s.Opcode, s.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if sg.Slot != 2 || sg.ItemID != 995 || sg.ButtonNum != 2 || sg.SubOpID != 3 {
		t.Fatalf("widget sub round trip: %+v", sg)
	}

	tt := buildWidgetTargetPacket(widgetTargetInput{
		TargetWidgetID: (149 << 16) | 0, TargetSlot: 3, TargetItemID: 995,
		SourceWidgetID: 149 << 16, SourceSlot: 5, SourceItemID: 996,
	})
	tg, err := protocol.DecodeWidgetTarget(tt.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if tg.TargetSlot != 3 || tg.TargetItemID != 995 || tg.SourceSlot != 5 || tg.SourceItemID != 996 {
		t.Fatalf("widget target round trip: %+v", tg)
	}

	d := buildWidgetDragPacket(widgetDragInput{
		TargetItemID: 995, TargetWidgetID: 149 << 16, TargetSlot: 3,
		SourceItemID: 996, SourceWidgetID: 149 << 16, SourceSlot: 5,
	})
	dg, err := protocol.DecodeWidgetDrag(d.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if dg.TargetItemID != 995 || dg.TargetSlot != 3 || dg.SourceItemID != 996 || dg.SourceSlot != 5 {
		t.Fatalf("widget drag round trip: %+v", dg)
	}

	w := buildWidgetPacket(true, 12, true)
	wg, err := protocol.DecodeWidget(w.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if wg.Action != "open" || wg.GroupID != 12 || !wg.Modal {
		t.Fatalf("widget round trip: %+v", wg)
	}
}

func TestPacketChatDialogueRoundTrip(t *testing.T) {
	c := buildChatPacket("::item 995 1000", "public", 0)
	cg, err := protocol.DecodeChat(c.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if cg.Text != "::item 995 1000" || cg.Kind != 0 {
		t.Fatalf("chat round trip: %+v", cg)
	}
	cl := buildChatPacket("hello clan", "clan", -1)
	clg, err := protocol.DecodeChat(cl.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if !clg.Clan || clg.ClanType != -1 || clg.Text != "hello clan" {
		t.Fatalf("clan chat round trip: %+v", clg)
	}

	d := buildDialogueContinuePacket((219<<16)|1, 2)
	dg, err := protocol.DecodeDialogueContinue(d.Opcode, d.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if dg.WidgetID != (219<<16)|1 || dg.ChildIndex != 2 {
		t.Fatalf("dialogue continue round trip: %+v", dg)
	}

	a := buildDialogueAmountPacket(12345)
	ag, err := protocol.DecodeDialogueAmount(a.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ag.Amount != 12345 {
		t.Fatalf("dialogue amount round trip: %+v", ag)
	}

	i := buildDialogueInputPacket("Varrock")
	ig, err := protocol.DecodeDialogueInput(i.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ig.Value != "Varrock" {
		t.Fatalf("dialogue input round trip: %+v", ig)
	}
}

func TestPacketSocialRoundTrip(t *testing.T) {
	f, err := buildFriendsChatActionPacket("set_friend_rank", "agenttwo", 3)
	if err != nil {
		t.Fatal(err)
	}
	fg, err := protocol.DecodeFriendsChatAction(f.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if fg.Action != "set_friend_rank" || fg.Name != "agenttwo" || fg.Rank != 3 {
		t.Fatalf("friends action round trip: %+v", fg)
	}

	pm := buildPrivateMessagePacket("agenttwo", "meet at bank")
	pmg, err := protocol.DecodePrivateMessage(pm.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if pmg.Recipient != "agenttwo" || pmg.Text != "meet at bank" {
		t.Fatalf("pm round trip: %+v", pmg)
	}

	cc, err := buildClanChannelActionPacket("kick", 1, "agenttwo")
	if err != nil {
		t.Fatal(err)
	}
	ccg, err := protocol.DecodeClanChannelAction(cc.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ccg.Action != "kick" || ccg.Value != 1 || ccg.Name != "agenttwo" {
		t.Fatalf("clan channel round trip: %+v", ccg)
	}

	cf := buildChatFilterPacket(1, 2, 3)
	cfg, err := protocol.DecodeChatFilter(cf.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PublicMode != 1 || cfg.PrivateMode != 2 || cfg.TradeMode != 3 {
		t.Fatalf("chat filter round trip: %+v", cfg)
	}

	ra := buildReportAbusePacket("agenttwo", 5, true)
	rag, err := protocol.DecodeReportAbuse(ra.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if rag.Name != "agenttwo" || rag.RuleID != 5 || !rag.Mute {
		t.Fatalf("report abuse round trip: %+v", rag)
	}
}

func TestPacketItemOnSpellOnRoundTrip(t *testing.T) {
	p := buildItemOnPlayerPacket(77, 995, 5, 3214, 0)
	pg, err := protocol.DecodeItemOnPlayer(p.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if pg.TargetIndex != 77 || pg.ItemID != 995 || pg.Slot != 5 || pg.WidgetID != 3214 {
		t.Fatalf("item on player round trip: %+v", pg)
	}

	n := buildItemOnNpcPacket(77, 995, 5, 3214, 0)
	ng, err := protocol.DecodeItemOnNpc(n.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ng.TargetIndex != 77 || ng.ItemID != 995 || ng.Slot != 5 {
		t.Fatalf("item on npc round trip: %+v", ng)
	}

	o := buildItemOnObjectPacket(3093, 3222, 3218, 995, 5, 3214, 0)
	og, err := protocol.DecodeItemOnObject(o.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if og.ObjectID != 3093 || og.X != 3222 || og.Y != 3218 || og.ItemID != 995 || og.Slot != 5 {
		t.Fatalf("item on object round trip: %+v", og)
	}

	g := buildItemOnGroundPacket(995, 3222, 3218, 996, 5, 3214, 0)
	gg, err := protocol.DecodeItemOnGround(g.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if gg.GroundItemID != 995 || gg.X != 3222 || gg.Y != 3218 || gg.ItemID != 996 || gg.Slot != 5 {
		t.Fatalf("item on ground round trip: %+v", gg)
	}

	sp := buildSpellOnPlayerPacket(77, (218<<16)|21, 21, 1234, 0)
	spg, err := protocol.DecodeSpellOnPlayer(sp.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if spg.TargetIndex != 77 || spg.SpellWidget != (218<<16)|21 || spg.SpellChild != 21 || spg.SpellItemID != 1234 {
		t.Fatalf("spell on player round trip: %+v", spg)
	}

	sn := buildSpellOnNpcPacket(77, (218<<16)|21, 21, 1234, 0)
	sng, err := protocol.DecodeSpellOnNpc(sn.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if sng.TargetIndex != 77 || sng.SpellWidget != (218<<16)|21 || sng.SpellChild != 21 || sng.SpellItemID != 1234 {
		t.Fatalf("spell on npc round trip: %+v", sng)
	}

	so := buildSpellOnObjectPacket(3093, 3222, 3218, (218<<16)|21, 21, 1234, 0)
	sog, err := protocol.DecodeSpellOnObject(so.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if sog.ObjectID != 3093 || sog.X != 3222 || sog.Y != 3218 || sog.SpellItemID != 1234 {
		t.Fatalf("spell on object round trip: %+v", sog)
	}

	sg := buildSpellOnGroundPacket(995, 3222, 3218, (218<<16)|21, 21, 1234, 0)
	sgg, err := protocol.DecodeSpellOnGround(sg.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if sgg.GroundItemID != 995 || sgg.X != 3222 || sgg.Y != 3218 || sgg.SpellItemID != 1234 {
		t.Fatalf("spell on ground round trip: %+v", sgg)
	}
}

func TestPacketBankTradeMiscRoundTrip(t *testing.T) {
	tab := 3
	bm := buildBankMovePacket(2, 9, 1, &tab)
	bmg, err := protocol.DecodeBankMove(bm.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if bmg.From != 2 || bmg.To != 9 || !bmg.Insert || !bmg.HasTab || bmg.Tab != 3 {
		t.Fatalf("bank move round trip: %+v", bmg)
	}

	ta, err := buildTradeActionPacket("offer", 4, 100, 995)
	if err != nil {
		t.Fatal(err)
	}
	tag, err := protocol.DecodeTradeAction(ta.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if tag.Slot != 4 || tag.Quantity != 100 || tag.ItemID != 995 || !tag.HasItemID {
		t.Fatalf("trade action round trip: %+v", tag)
	}

	vt := buildVarpTransmitPacket(173, 1)
	vtg, err := protocol.DecodeVarpTransmit(vt.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if vtg.VarpID != 173 || vtg.Value != 1 {
		t.Fatalf("varp transmit round trip: %+v", vtg)
	}

	en := buildExamineNpcPacket(3036)
	eng, err := protocol.DecodeExamineNpc(en.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if eng.ID != 3036 {
		t.Fatalf("examine npc round trip: %+v", eng)
	}
	eo := buildExamineObjectPacket(3093)
	eog, err := protocol.DecodeExamineLoc(eo.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if eog.ID != 3093 {
		t.Fatalf("examine object round trip: %+v", eog)
	}

	ap := buildAppearancePacket(1, []int{10, -1, 20, 30, 40, 50, 60}, []int{1, 2, 3, 4, 5})
	apg, err := protocol.DecodeAppearance(ap.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if apg.Gender != 1 || apg.Kits[0] != 10 || apg.Kits[1] != -1 || apg.Colors[4] != 5 {
		t.Fatalf("appearance round trip: %+v", apg)
	}

	lt := buildLocalTriggerPacket(99, (149 << 16), -2, 995, []byte{1, 2, 3})
	ltg, err := protocol.DecodeLocalTrigger(lt.Payload)
	if err != nil {
		t.Fatal(err)
	}
	if ltg.OpcodeParam != 99 || ltg.WidgetID != 149<<16 || ltg.ChildIndex != -2 || ltg.ItemID != 995 || !bytes.Equal(ltg.ArgsData, []byte{1, 2, 3}) {
		t.Fatalf("local trigger round trip: %+v", ltg)
	}
}

func TestBuildMessageTranslation(t *testing.T) {
	decode := func(raw string) map[string]any {
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	p, err := buildMessage(decode(`{"type":"move","worldX":3222,"worldY":3218,"run":true}`))
	if err != nil {
		t.Fatal(err)
	}
	x, y, run, _, err := protocol.DecodeWalkFull(p.Payload)
	if err != nil || x != 3222 || y != 3218 || !run {
		t.Fatalf("move message: %d %d %v %v", x, y, run, err)
	}

	p, err = buildMessage(decode(`{"type":"widget_action","widgetId":9764864,"slot":2,"itemId":995,"buttonNum":2,"subOpId":1}`))
	if err != nil {
		t.Fatal(err)
	}
	wg, err := protocol.DecodeWidgetAction(p.Opcode, p.Payload)
	if err != nil || wg.SubOpID != 1 || wg.Slot != 2 {
		t.Fatalf("widget sub message: %+v %v", wg, err)
	}

	p, err = buildMessage(decode(`{"type":"ground_item_action","itemId":995,"x":3222,"y":3218,"option":"Take"}`))
	if err != nil {
		t.Fatal(err)
	}
	gg, err := protocol.DecodeGroundItemAction(p.Opcode, p.Payload)
	if err != nil || gg.OptionIndex != 3 {
		t.Fatalf("ground take message: %+v %v", gg, err)
	}

	p, err = buildMessage(decode(`{"type":"friends_chat_action","action":{"action":"add_friend","name":"agenttwo"}}`))
	if err != nil {
		t.Fatal(err)
	}
	fg, err := protocol.DecodeFriendsChatAction(p.Payload)
	if err != nil || fg.Action != "add_friend" || fg.Name != "agenttwo" {
		t.Fatalf("friends message: %+v %v", fg, err)
	}

	p, err = buildMessage(decode(`{"type":"raw","opcode":210,"payload":[12,142,12,138,1]}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Opcode != 210 || !bytes.Equal(p.Payload, []byte{12, 142, 12, 138, 1}) {
		t.Fatalf("raw message: %+v", p)
	}

	if _, err := buildMessage(decode(`{"type":"nope"}`)); err == nil {
		t.Fatal("unknown message type should error")
	}
	if _, err := buildMessage(decode(`{"type":"ground_item_action","itemId":995,"x":1,"y":2,"option":"Search"}`)); err == nil {
		t.Fatal("ground action without stack/optionIndex should error")
	}
}
