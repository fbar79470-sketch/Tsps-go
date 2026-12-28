package session

import (
	"bytes"
	"strings"
	"testing"

	"osrs-go-server/internal/gateway/gwcrypto"
	"osrs-go-server/internal/protocol"
)

// The bytes TSPS gets, against what the Kotlin gateway sends for the
// same action (Upstream.kt, UpstreamClanTest.kt).

type upChatTestRig struct {
	chat    *UpChat
	codec   *gwcrypto.Huffman
	packets [][]byte
	drops   []string
}

func newUpChatTestRig(t *testing.T) *upChatTestRig {
	t.Helper()
	// Every printable ASCII symbol at 7 bits: a valid prefix code
	// (Kraft sum 95/128) that encodes any test text.
	table := make([]byte, 256)
	for c := 32; c < 127; c++ {
		table[c] = 7
	}
	codec, err := gwcrypto.NewHuffman(table)
	if err != nil {
		t.Fatal(err)
	}
	rig := &upChatTestRig{codec: codec}
	rig.chat = NewUpChat(UpChatOptions{
		SendTsps: func(packet []byte) { rig.packets = append(rig.packets, packet) },
		Huffman:  codec.DecodePrefix,
		OnDrop:   func(name string) { rig.drops = append(rig.drops, name) },
	})
	return rig
}

// huffman is text in the client's Huffman-coded form.
func (rig *upChatTestRig) huffman(t *testing.T, text string) []byte {
	t.Helper()
	encoded, err := rig.codec.Encode(text)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

// public builds a MESSAGE_PUBLIC payload; clanType is the trailing
// byte clan chat (type 3) carries, ignored for other types.
func (rig *upChatTestRig) public(t *testing.T, chatType, colour, effect int, pattern []byte, text string, clanType int) []byte {
	t.Helper()
	payload := []byte{byte(chatType), byte(colour), byte(effect)}
	payload = append(payload, pattern...)
	payload = append(payload, rig.huffman(t, text)...)
	if chatType == 3 {
		payload = append(payload, byte(clanType))
	}
	return payload
}

func upChatTestStr(s string) []byte { return append([]byte(s), 0) }

// upChatTestVarByte is one framed TSPS var-byte packet.
func upChatTestVarByte(opcode byte, body ...[]byte) []byte {
	joined := joinBytes(body...)
	return append([]byte{opcode, byte(len(joined))}, joined...)
}

func (rig *upChatTestRig) handle(t *testing.T, name string, payload []byte) {
	t.Helper()
	handled, err := rig.chat.Handle(name, payload)
	if !handled || err != nil {
		t.Fatalf("Handle(%s): handled=%v err=%v", name, handled, err)
	}
}

// want checks the queued packets and drops, then clears both.
func (rig *upChatTestRig) want(t *testing.T, drops []string, packets ...[]byte) {
	t.Helper()
	if len(rig.packets) != len(packets) {
		t.Fatalf("sent %d packets %x, want %d %x", len(rig.packets), rig.packets, len(packets), packets)
	}
	for i, want := range packets {
		if !bytes.Equal(rig.packets[i], want) {
			t.Errorf("packet %d = %x, want %x", i, rig.packets[i], want)
		}
	}
	if strings.Join(rig.drops, ",") != strings.Join(drops, ",") {
		t.Errorf("drops = %v, want %v", rig.drops, drops)
	}
	rig.packets, rig.drops = nil, nil
}

func TestUpChatPublicKinds(t *testing.T) {
	rig := newUpChatTestRig(t)
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 0, 0, nil, "hello", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 1, 0, 0, nil, "hello", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 2, 0, 0, nil, "hello", -1))
	rig.want(t, nil,
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("hello")),
		upChatTestVarByte(protocol.ClientChat, []byte{3}, upChatTestStr("hello")),
		upChatTestVarByte(protocol.ClientChat, []byte{2}, upChatTestStr("hello")),
	)
}

func TestUpChatPublicStyle(t *testing.T) {
	rig := newUpChatTestRig(t)
	// Colour alone, effect alone, and a pattern colour (13 carries
	// one pattern byte, 20 carries eight).
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 5, 0, nil, "hello", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 0, 2, nil, "hello", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 13, 1, []byte{7}, "hello", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 20, 0,
		[]byte{1, 2, 3, 4, 5, 6, 7, 8}, "hello", -1))
	rig.want(t, nil,
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("hello"), []byte{5, 0}),
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("hello"), []byte{0, 2}),
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("hello"), []byte{13, 1, 7}),
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("hello"),
			[]byte{20, 0, 1, 2, 3, 4, 5, 6, 7, 8}),
	)
}

func TestUpChatClanChat(t *testing.T) {
	rig := newUpChatTestRig(t)
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 3, 0, 0, nil, "hello", 0))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 4, 0, 0, nil, "hello", -1))
	// TSPS's clan chat has no colour or effect, so they don't go.
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 3, 5, 2, nil, "hello", 0))
	rig.want(t, nil,
		upChatTestVarByte(protocol.ClientChat, []byte{4, 0}, upChatTestStr("hello")),
		upChatTestVarByte(protocol.ClientChat, []byte{4, 0xff}, upChatTestStr("hello")),
		upChatTestVarByte(protocol.ClientChat, []byte{4, 0}, upChatTestStr("hello")),
	)
}

func TestUpChatDroppedChatTypes(t *testing.T) {
	rig := newUpChatTestRig(t)
	// A clan TSPS has no chat for, and a chat type it has no kind for.
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 3, 0, 0, nil, "hello", 1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 5, 0, 0, nil, "hello", -1))
	rig.want(t, []string{"MESSAGE_PUBLIC", "MESSAGE_PUBLIC"})
}

func TestUpChatFriendsChatSlash(t *testing.T) {
	rig := newUpChatTestRig(t)
	// The cache friends chat prefix is removed exactly once.
	for _, text := range []string{"/hello", "/ hello", "//literal"} {
		rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 2, 0, 0, nil, text, -1))
		rig.want(t, nil, upChatTestVarByte(protocol.ClientChat,
			[]byte{2}, upChatTestStr(strings.TrimPrefix(text, "/"))))
	}
	// Public and clan text retain literal slashes.
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 0, 0, 0, nil, "/literal", -1))
	rig.handle(t, "MESSAGE_PUBLIC", rig.public(t, 3, 0, 0, nil, "/literal", 0))
	rig.want(t, nil,
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("/literal")),
		upChatTestVarByte(protocol.ClientChat, []byte{4, 0}, upChatTestStr("/literal")),
	)
}

func TestUpChatClientCheat(t *testing.T) {
	rig := newUpChatTestRig(t)
	rig.handle(t, "CLIENT_CHEAT", joinBytes(upChatTestStr("item 995 100"), []byte{0}))
	// Autocomplete is dropped, not sent.
	rig.handle(t, "CLIENT_CHEAT", joinBytes(upChatTestStr("it"), []byte{1}))
	rig.want(t, []string{"CLIENT_CHEAT"},
		upChatTestVarByte(protocol.ClientChat, []byte{0}, upChatTestStr("::item 995 100")),
	)
}

func TestUpChatPrivateMessage(t *testing.T) {
	rig := newUpChatTestRig(t)
	rig.handle(t, "MESSAGE_PRIVATE",
		joinBytes(upChatTestStr("Bob"), rig.huffman(t, "hello there")))
	rig.want(t, nil,
		upChatTestVarByte(protocol.ClientPrivateMessage,
			upChatTestStr("Bob"), upChatTestStr("hello there")),
	)
}

func TestUpChatSocialActions(t *testing.T) {
	rig := newUpChatTestRig(t)
	for _, name := range []string{
		"FRIENDLIST_ADD", "FRIENDLIST_DEL", "IGNORELIST_ADD",
		"IGNORELIST_DEL", "FRIENDCHAT_KICK",
	} {
		rig.handle(t, name, upChatTestStr("Bob"))
	}
	rig.handle(t, "FRIENDCHAT_JOIN_LEAVE", upChatTestStr("Bob"))
	rig.handle(t, "FRIENDCHAT_JOIN_LEAVE", nil)
	// Rank 7 arrives negated; unranked (-1) arrives as 1 and goes
	// on as 0xFF.
	rig.handle(t, "FRIENDCHAT_SETRANK", joinBytes(upChatTestStr("Bob"), []byte{0xf9}))
	rig.handle(t, "FRIENDCHAT_SETRANK", joinBytes(upChatTestStr("Bob"), []byte{1}))
	social := func(action int, name string, rank byte) []byte {
		return upChatTestVarByte(protocol.ClientFriendsChatAction,
			[]byte{byte(action)}, upChatTestStr(name), []byte{rank})
	}
	rig.want(t, nil,
		social(3, "Bob", 0), social(4, "Bob", 0), social(6, "Bob", 0),
		social(7, "Bob", 0), social(2, "Bob", 0),
		social(0, "Bob", 0), social(1, "", 0),
		social(5, "Bob", 7), social(5, "Bob", 0xff),
	)
}

func TestUpChatClanChannelActions(t *testing.T) {
	rig := newUpChatTestRig(t)
	// Clan id, slot, then the name; the mute form's byte sits
	// between the slot and the name.
	rig.handle(t, "CLANCHANNEL_KICKUSER",
		joinBytes([]byte{0, 0, 3}, upChatTestStr("Bob")))
	rig.handle(t, "AFFINEDCLANSETTINGS_ADDBANNED_FROMCHANNEL",
		joinBytes([]byte{0, 0, 4}, upChatTestStr("Bob")))
	rig.handle(t, "AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL",
		joinBytes([]byte{0, 0, 5, 1}, upChatTestStr("Bob")))
	rig.handle(t, "AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL",
		joinBytes([]byte{0, 0, 5, 0}, upChatTestStr("Bob")))
	action := func(action, value int) []byte {
		return upChatTestVarByte(protocol.ClientClanChannelAction,
			[]byte{byte(action), byte(value)}, upChatTestStr("Bob"))
	}
	rig.want(t, nil, action(0, 0), action(1, 0), action(2, 1), action(2, 0))
}

func TestUpChatClanChannelOtherClanDropped(t *testing.T) {
	rig := newUpChatTestRig(t)
	// TSPS's op only means the player's own channel.
	rig.handle(t, "CLANCHANNEL_KICKUSER",
		joinBytes([]byte{255, 0, 3}, upChatTestStr("Bob")))
	rig.handle(t, "AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL",
		joinBytes([]byte{1, 0, 5, 1}, upChatTestStr("Bob")))
	rig.want(t, []string{
		"CLANCHANNEL_KICKUSER", "AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL"})
}

func TestUpChatChatFilterAndReport(t *testing.T) {
	rig := newUpChatTestRig(t)
	rig.handle(t, "SET_CHATFILTERSETTINGS", []byte{1, 2, 0})
	rig.handle(t, "SEND_SNAPSHOT", joinBytes(upChatTestStr("Bob"), []byte{9, 1}))
	rig.handle(t, "SEND_SNAPSHOT", joinBytes(upChatTestStr("Bob"), []byte{9, 0}))
	rig.want(t, nil,
		[]byte{protocol.ClientChatFilter, 1, 2, 0},
		upChatTestVarByte(protocol.ClientReportAbuse, upChatTestStr("Bob"), []byte{9, 1}),
		upChatTestVarByte(protocol.ClientReportAbuse, upChatTestStr("Bob"), []byte{9, 0}),
	)
}

func TestUpChatHandleUnclaimed(t *testing.T) {
	rig := newUpChatTestRig(t)
	// Resume dialogs are the interface slice's; the clan
	// full-update requests are DownClans' resync.
	for _, name := range []string{
		"RESUME_P_COUNTDIALOG", "CLANCHANNEL_FULL_REQUEST",
		"CLANSETTINGS_FULL_REQUEST", "MOVE_GAMECLICK",
	} {
		handled, err := rig.chat.Handle(name, []byte{0})
		if handled || err != nil {
			t.Errorf("Handle(%s): handled=%v err=%v, want unclaimed", name, handled, err)
		}
	}
	rig.want(t, nil)
}

func TestUpChatMalformed(t *testing.T) {
	rig := newUpChatTestRig(t)
	cases := []struct {
		name    string
		payload []byte
	}{
		{"MESSAGE_PUBLIC", []byte{0, 0}},
		{"MESSAGE_PUBLIC", []byte{0, 13, 0}}, // pattern byte missing
		{"MESSAGE_PUBLIC", []byte{3, 0, 0}},  // no text or clan byte
		{"MESSAGE_PUBLIC", joinBytes(rig.public(t, 0, 0, 0, nil, "hello", -1), []byte{0})},
		{"MESSAGE_PRIVATE", []byte("Bob")}, // unterminated name
		{"MESSAGE_PRIVATE", upChatTestStr("Bob")},
		{"CLIENT_CHEAT", upChatTestStr("item")}, // no autocomplete byte
		{"FRIENDLIST_ADD", joinBytes(upChatTestStr("Bob"), []byte{0})},
		{"FRIENDCHAT_SETRANK", upChatTestStr("Bob")},
		{"CLANCHANNEL_KICKUSER", []byte{0, 0}},
		{"AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL", []byte{0, 0, 5}},
		{"SET_CHATFILTERSETTINGS", []byte{1, 2}},
		{"SEND_SNAPSHOT", joinBytes(upChatTestStr("Bob"), []byte{9})},
	}
	for _, tc := range cases {
		handled, err := rig.chat.Handle(tc.name, tc.payload)
		if !handled || err == nil {
			t.Errorf("Handle(%s, %x): handled=%v err=%v, want error",
				tc.name, tc.payload, handled, err)
		}
	}
	rig.want(t, nil)
}

func TestUpChatNilSeamsDrop(t *testing.T) {
	var drops []string
	chat := NewUpChat(UpChatOptions{
		OnDrop: func(name string) { drops = append(drops, name) },
	})
	// No Huffman: chat and PMs drop before anything is sent.
	for _, name := range []string{"MESSAGE_PUBLIC", "MESSAGE_PRIVATE"} {
		if handled, err := chat.Handle(name, []byte{0, 0, 0, 0}); !handled || err != nil {
			t.Errorf("Handle(%s): handled=%v err=%v", name, handled, err)
		}
	}
	// No sender: a decodable packet drops at send time.
	if handled, err := chat.Handle("FRIENDLIST_ADD", upChatTestStr("Bob")); !handled || err != nil {
		t.Errorf("Handle(FRIENDLIST_ADD): handled=%v err=%v", handled, err)
	}
	want := "MESSAGE_PUBLIC,MESSAGE_PRIVATE,FRIENDLIST_ADD"
	if strings.Join(drops, ",") != want {
		t.Errorf("drops = %v, want %s", drops, want)
	}
}

func TestUpChatFrame(t *testing.T) {
	// Var-byte, var-short and fixed forms per the length table.
	packet, err := upChatFrame(protocol.ClientChat, []byte{0, 'x', 0})
	if err != nil || !bytes.Equal(packet, []byte{protocol.ClientChat, 3, 0, 'x', 0}) {
		t.Errorf("var-byte frame = %x, err %v", packet, err)
	}
	packet, err = upChatFrame(protocol.ClientDebug, []byte{1, 2, 3})
	if err != nil || !bytes.Equal(packet, []byte{protocol.ClientDebug, 0, 3, 1, 2, 3}) {
		t.Errorf("var-short frame = %x, err %v", packet, err)
	}
	packet, err = upChatFrame(protocol.ClientChatFilter, []byte{1, 2, 3})
	if err != nil || !bytes.Equal(packet, []byte{protocol.ClientChatFilter, 1, 2, 3}) {
		t.Errorf("fixed frame = %x, err %v", packet, err)
	}
	if _, err := upChatFrame(protocol.ClientChat, make([]byte, 256)); err == nil {
		t.Error("oversize var-byte body: want error")
	}
	if _, err := upChatFrame(protocol.ClientChatFilter, []byte{1}); err == nil {
		t.Error("short fixed body: want error")
	}
	if _, err := upChatFrame(0x7f, nil); err == nil {
		t.Error("unknown opcode: want error")
	}
}

func TestUpChatOversizeBodyErrors(t *testing.T) {
	rig := newUpChatTestRig(t)
	// A command whose CHAT body passes the var-byte limit errors,
	// as Kotlin's TspsWriter.varByte requires, and sends nothing.
	payload := joinBytes(upChatTestStr(strings.Repeat("a", 300)), []byte{0})
	if handled, err := rig.chat.Handle("CLIENT_CHEAT", payload); !handled || err == nil {
		t.Errorf("Handle(CLIENT_CHEAT): handled=%v err=%v, want error", handled, err)
	}
	rig.want(t, nil)
}
