package session

import (
	"bytes"
	"errors"
	"testing"

	"osrs-go-server/internal/protocol"
)

func handleSocial(t *testing.T, d *DownSocial, opcode byte, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: payload})
	if err != nil {
		t.Fatalf("opcode %d: %v", opcode, err)
	}
	if !handled {
		t.Fatalf("opcode %d: not handled", opcode)
	}
	for _, msg := range msgs {
		if _, err := validate(msg); err != nil {
			t.Fatalf("opcode %d: %s fails prot validation: %v", opcode, msg.Name, err)
		}
	}
	return msgs
}

// socialSnapshot is a FRIENDS_CHAT_UPDATE with a joined channel,
// two friends (one online, one offline renamed) and two ignores
// (one renamed).
func socialSnapshot() []byte {
	return cat(
		[]byte{1}, []byte("Channel"), []byte{0}, []byte("Ann"), []byte{0, 0xff, 7}, be16(2),
		[]byte("Bob"), []byte{0}, be16(1), []byte{0},
		[]byte("Cat"), []byte{0}, be16(1), []byte{0xff},
		be16(2),
		[]byte("Bob"), []byte{0, 0}, be16(1), []byte{0, 1},
		[]byte("Carol"), []byte{0}, []byte("Caz"), []byte{0}, be16(9), []byte{3, 0},
		be16(2),
		[]byte("Dave"), []byte{0, 0},
		[]byte("Eve"), []byte{0}, []byte("Eva"), []byte{0},
	)
}

func TestDownSocialSnapshot(t *testing.T) {
	d := NewDownSocial(DownSocialOptions{})
	msgs := handleSocial(t, d, protocol.ServerFriendsChatUpdate, socialSnapshot())
	wantMsgs(t, msgs, []Message{
		{Name: "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2", Payload: cat(
			[]byte("Ann"), []byte{0}, be64(8254533549), []byte{0xff, 3},
			[]byte("Bob"), []byte{0}, be16(1), []byte{0}, []byte("tsps"), []byte{0},
			[]byte("Cat"), []byte{0}, be16(1), []byte{0xff}, []byte("tsps"), []byte{0},
		)},
		{Name: "UPDATE_FRIENDLIST", Payload: cat(
			[]byte{0}, []byte("Bob"), []byte{0, 0}, be16(1), []byte{0, 0}, []byte("tsps"), []byte{0, 0}, be32(0), []byte{0},
			[]byte{1}, []byte("Carol"), []byte{0}, []byte("Caz"), []byte{0}, be16(0), []byte{3, 0, 0},
		)},
		{Name: "UPDATE_IGNORELIST", Payload: cat(
			[]byte{0}, []byte("Dave"), []byte{0, 0, 0},
			[]byte{1}, []byte("Eve"), []byte{0}, []byte("Eva"), []byte{0, 0},
		)},
		{Name: "FRIENDLIST_LOADED"},
	})

	// The same snapshot again: the channel is unchanged and the
	// list is loaded, so only the two lists go out.
	msgs = handleSocial(t, d, protocol.ServerFriendsChatUpdate, socialSnapshot())
	if len(msgs) != 2 || msgs[0].Name != "UPDATE_FRIENDLIST" || msgs[1].Name != "UPDATE_IGNORELIST" {
		t.Fatalf("repeat snapshot sent %v, want the two lists only", msgs)
	}

	// Leaving the channel is the empty payload; leaving again
	// sends nothing for the channel.
	leave := cat([]byte{0}, be16(0), be16(0))
	msgs = handleSocial(t, d, protocol.ServerFriendsChatUpdate, leave)
	wantMsgs(t, msgs, []Message{
		{Name: "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2"},
		{Name: "UPDATE_FRIENDLIST"},
		{Name: "UPDATE_IGNORELIST"},
	})
	msgs = handleSocial(t, d, protocol.ServerFriendsChatUpdate, leave)
	if len(msgs) != 2 {
		t.Fatalf("second leave sent %v, want the two lists only", msgs)
	}
}

func TestDownSocialEmptyChannelAndViewerRank(t *testing.T) {
	d := NewDownSocial(DownSocialOptions{})
	join := func(viewerRank byte) []byte {
		return cat([]byte{1}, []byte("Channel"), []byte{0}, []byte("Ann"), []byte{0, 100, viewerRank},
			be16(0), be16(0), be16(0))
	}
	msgs := handleSocial(t, d, protocol.ServerFriendsChatUpdate, join(7))
	// An empty member list is smart1or2null(-1) = 0.
	wantMsgs(t, msgs[:1], []Message{{Name: "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2", Payload: cat(
		[]byte("Ann"), []byte{0}, be64(8254533549), []byte{100, 0})}})
	// Only the viewer's own rank changed: the channel is not resent.
	msgs = handleSocial(t, d, protocol.ServerFriendsChatUpdate, join(8))
	if len(msgs) != 2 {
		t.Fatalf("viewer-rank change sent %v, want the two lists only", msgs)
	}
}

func TestDownSocialChatFilterSettings(t *testing.T) {
	d := NewDownSocial(DownSocialOptions{})
	wantMsgs(t, handleSocial(t, d, protocol.ServerChatFilterSettings, []byte{1, 2, 3}), []Message{
		{Name: "CHAT_FILTER_SETTINGS", Payload: []byte{1, 3}},
		{Name: "CHAT_FILTER_SETTINGS_PRIVATECHAT", Payload: []byte{2}},
	})
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatMessage}); handled || err != nil {
		t.Errorf("other opcode: handled=%v err=%v, want false/nil", handled, err)
	}
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatFilterSettings, Payload: []byte{1}}); !handled || err == nil {
		t.Errorf("malformed: handled=%v err=%v, want true/error", handled, err)
	}
}

func stubHuffman(text string) ([]byte, error) {
	return append([]byte{0xaa}, text...), nil
}

// counterAt reads the p3 world message counter at offset.
func counterAt(t *testing.T, payload []byte, offset int) int {
	t.Helper()
	if offset+3 > len(payload) {
		t.Fatalf("payload % x too short for counter at %d", payload, offset)
	}
	return int(payload[offset])<<16 | int(payload[offset+1])<<8 | int(payload[offset+2])
}

func TestDownSocialChatLines(t *testing.T) {
	d := NewDownSocial(DownSocialOptions{Huffman: stubHuffman})
	relogged := NewDownSocial(DownSocialOptions{Huffman: stubHuffman})

	chat := func(s *DownSocial, c DownChatMessage) Message {
		t.Helper()
		msgs, claimed, err := s.Chat(c)
		if err != nil || !claimed || len(msgs) != 1 {
			t.Fatalf("chat %+v: msgs=%v claimed=%v err=%v", c, msgs, claimed, err)
		}
		if _, err := validate(msgs[0]); err != nil {
			t.Fatalf("%s fails prot validation: %v", msgs[0].Name, err)
		}
		return msgs[0]
	}

	// Friends chat: name, base37 channel, world, counter, crown,
	// coded body. The counter continues across sessions.
	first := chat(d, DownChatMessage{Text: "hello", Type: 9, From: "Tester", Prefix: "Channel"})
	second := chat(relogged, DownChatMessage{Text: "hello", Type: 9, From: "Tester", Prefix: "Channel"})
	for _, msg := range []Message{first, second} {
		if msg.Name != "MESSAGE_FRIENDCHANNEL" {
			t.Fatalf("got %s, want MESSAGE_FRIENDCHANNEL", msg.Name)
		}
		prefix := cat([]byte("Tester"), []byte{0}, be64(8254533549), be16(1))
		if !bytes.HasPrefix(msg.Payload, prefix) || !bytes.HasSuffix(msg.Payload, cat([]byte{0, 0xaa}, []byte("hello"))) {
			t.Errorf("payload % x, want prefix % x and crown/body suffix", msg.Payload, prefix)
		}
	}
	firstID := counterAt(t, first.Payload, len("Tester")+1+8+2)
	secondID := counterAt(t, second.Payload, len("Tester")+1+8+2)
	if secondID != (firstID+1)&0xffffff {
		t.Errorf("counters %d then %d, want consecutive across sessions", firstID, secondID)
	}

	// Private in carries the crown from the img tag, stripped from
	// the name; the counter follows on.
	private := chat(relogged, DownChatMessage{Text: "hi", Type: 3, From: "<img=1>Ann"})
	if private.Name != "MESSAGE_PRIVATE" ||
		!bytes.HasPrefix(private.Payload, cat([]byte("Ann"), []byte{0}, be16(1))) ||
		!bytes.HasSuffix(private.Payload, cat([]byte{2, 0xaa}, []byte("hi"))) {
		t.Errorf("private = %s % x", private.Name, private.Payload)
	}
	if id := counterAt(t, private.Payload, len("Ann")+1+2); id != (secondID+1)&0xffffff {
		t.Errorf("private counter %d, want %d", id, (secondID+1)&0xffffff)
	}

	// Clan lines by type: own 0, Group Ironman 1 (the "|" mark
	// stays in the text), guest -1.
	own := chat(d, DownChatMessage{Text: "hi", Type: 41, From: "<img=1>Ann", Prefix: "PWJ"})
	if own.Name != "MESSAGE_CLANCHANNEL" || own.Payload[0] != 0 ||
		!bytes.HasSuffix(own.Payload, cat([]byte{2, 0xaa}, []byte("hi"))) {
		t.Errorf("own clan = %s % x", own.Name, own.Payload)
	}
	gim := chat(d, DownChatMessage{Text: "|hello group", Type: 41, From: "Ann", Prefix: "Iron Pals"})
	if gim.Payload[0] != 1 || !bytes.HasSuffix(gim.Payload, cat([]byte{0, 0xaa}, []byte("|hello group"))) {
		t.Errorf("gim clan = %s % x", gim.Name, gim.Payload)
	}
	guest := chat(d, DownChatMessage{Text: "yo", Type: 44, From: "Bob", Prefix: "PWJ"})
	if guest.Payload[0] != 0xff {
		t.Errorf("guest clan type byte = %d, want 0xff", guest.Payload[0])
	}

	// Echo has no world, counter or crown.
	echo := chat(d, DownChatMessage{Text: "hi", Type: 6, From: "Bob"})
	wantMsgs(t, []Message{echo}, []Message{{Name: "MESSAGE_PRIVATE_ECHO",
		Payload: cat([]byte("Bob"), []byte{0, 0xaa}, []byte("hi"))}})

	// Other types are not social's.
	for _, chatType := range []int{0, 2, 7, 43, 46, 90} {
		if _, claimed, err := d.Chat(DownChatMessage{Text: "x", Type: chatType}); claimed || err != nil {
			t.Errorf("type %d: claimed=%v err=%v, want false/nil", chatType, claimed, err)
		}
	}
}

func TestDownSocialChatNoHuffmanDrops(t *testing.T) {
	var drops []byte
	d := NewDownSocial(DownSocialOptions{OnDrop: func(opcode byte) { drops = append(drops, opcode) }})
	msgs, claimed, err := d.Chat(DownChatMessage{Text: "hi", Type: 3, From: "Ann"})
	if !claimed || err != nil || len(msgs) != 0 {
		t.Errorf("no Huffman: msgs=%v claimed=%v err=%v, want dropped but claimed", msgs, claimed, err)
	}
	if len(drops) != 1 || drops[0] != protocol.ServerChatMessage {
		t.Errorf("drops = %v, want one CHAT_MESSAGE drop", drops)
	}

	failing := NewDownSocial(DownSocialOptions{
		Huffman: func(string) ([]byte, error) { return nil, errors.New("nope") },
		OnDrop:  func(opcode byte) { drops = append(drops, opcode) },
	})
	msgs, claimed, err = failing.Chat(DownChatMessage{Text: "hi", Type: 41, From: "Ann"})
	if !claimed || err != nil || len(msgs) != 0 {
		t.Errorf("Huffman error: msgs=%v claimed=%v err=%v, want dropped but claimed", msgs, claimed, err)
	}
	if len(drops) != 2 {
		t.Errorf("drops = %v, want two counted", drops)
	}
}

func TestDownSocialBase37(t *testing.T) {
	for name, want := range map[string]int64{
		"":        0,
		"a":       1,
		"A b":     1371,
		"abc123":  73283673,
		"Channel": 8254533549,
		"Tester":  1397239935,
	} {
		if got := encodeBase37(name); got != want {
			t.Errorf("base37(%q) = %d, want %d", name, got, want)
		}
	}
}

func TestDownSocialMalformedSnapshotKeepsState(t *testing.T) {
	d := NewDownSocial(DownSocialOptions{})
	truncated := socialSnapshot()[:20]
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerFriendsChatUpdate, Payload: truncated}); !handled || err == nil {
		t.Fatalf("malformed: handled=%v err=%v, want true/error", handled, err)
	}
	// The channel from the malformed snapshot was not recorded, so
	// the valid one still sends it (and the loaded marker).
	msgs := handleSocial(t, d, protocol.ServerFriendsChatUpdate, socialSnapshot())
	if len(msgs) != 4 {
		t.Fatalf("valid snapshot after malformed sent %v, want 4 messages", msgs)
	}
}
