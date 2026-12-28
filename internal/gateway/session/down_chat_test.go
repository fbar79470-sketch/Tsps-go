package session

import (
	"testing"

	"osrs-go-server/internal/protocol"
)

// chatPayload builds a CHAT_MESSAGE payload; index -1 writes the
// no-player marker, and trailer is the optional style bytes.
func chatPayload(text string, chatType int, from, prefix string, index int, trailer ...byte) []byte {
	payload := cat([]byte(text), []byte{0, byte(chatType)}, []byte(from), []byte{0}, []byte(prefix), []byte{0})
	if index >= 0 {
		payload = cat(payload, be16(index))
	} else {
		payload = cat(payload, be16(0xffff))
	}
	return cat(payload, trailer)
}

func handleChat(t *testing.T, d *DownChat, payload []byte) []Message {
	t.Helper()
	msgs, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatMessage, Payload: payload})
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if !handled {
		t.Fatal("chat: not handled")
	}
	for _, msg := range msgs {
		if _, err := validate(msg); err != nil {
			t.Fatalf("chat: %s fails prot validation: %v", msg.Name, err)
		}
	}
	return msgs
}

func TestDownChatDecodeAndClassify(t *testing.T) {
	chat, err := DecodeDownChatMessage(chatPayload("hi", 2, "<img=1>Admin", "", 7, 14, 5, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	if chat.Text != "hi" || chat.Type != 2 || chat.From != "<img=1>Admin" || chat.PlayerIndex != 7 {
		t.Fatalf("decoded %+v", chat)
	}
	if chat.ModIcon() != 2 {
		t.Errorf("mod icon = %d, want 2", chat.ModIcon())
	}
	if chat.Style == nil || chat.Style.Colour != 14 || chat.Style.Effect != 5 ||
		len(chat.Style.Pattern) != 2 || chat.Style.Pattern[0] != 1 || chat.Style.Pattern[1] != 2 {
		t.Errorf("style = %+v, want colour 14 effect 5 pattern [1 2]", chat.Style)
	}
	if got := chat.Style.AppendTo(nil); len(got) != 4 || got[0] != 14 || got[1] != 5 || got[2] != 1 || got[3] != 2 {
		t.Errorf("style trailer = %v, want [14 5 1 2]", got)
	}

	// Trailing bytes that aren't a style aren't taken for one.
	for _, trailer := range [][]byte{{200, 0, 0}, {1, 6}, {14, 5, 1}, {5}} {
		chat, err := DecodeDownChatMessage(chatPayload("hi", 2, "Player", "", 7, trailer...))
		if err != nil {
			t.Fatal(err)
		}
		if chat.Style != nil {
			t.Errorf("trailer %v: style = %+v, want nil", trailer, chat.Style)
		}
		if chat.ModIcon() != 0 {
			t.Errorf("mod icon = %d, want 0", chat.ModIcon())
		}
	}

	// No index tail at all, and the no-player marker.
	chat, err = DecodeDownChatMessage(cat([]byte("hi"), []byte{0, 0, 0, 0}))
	if err != nil {
		t.Fatal(err)
	}
	if chat.PlayerIndex != -1 {
		t.Errorf("player index = %d, want -1", chat.PlayerIndex)
	}

	for chatType, want := range map[int][3]bool{
		// type: public, autotyper, game
		0:   {false, false, true},
		2:   {true, false, false},
		3:   {false, false, false},
		6:   {false, false, false},
		7:   {false, false, false},
		9:   {false, false, false},
		14:  {false, false, true},
		41:  {false, false, false},
		43:  {false, false, true},
		44:  {false, false, false},
		46:  {false, false, true},
		90:  {true, true, false},
		91:  {true, true, false},
		101: {false, false, true},
		105: {false, false, true},
	} {
		chat := DownChatMessage{Type: chatType}
		if got := [3]bool{chat.IsPublic(), chat.IsAutotyper(), chat.IsGameMessage()}; got != want {
			t.Errorf("type %d: public/autotyper/game = %v, want %v", chatType, got, want)
		}
	}
}

func TestDownChatPublicQueues(t *testing.T) {
	var queuedIndex int
	var queued PublicChat
	d := NewDownChat(DownChatOptions{QueueChat: func(index int, chat PublicChat) {
		queuedIndex, queued = index, chat
	}})
	msgs := handleChat(t, d, chatPayload("hello", 90, "<img=0>Ann", "", 42, 14, 1, 4, 5))
	if len(msgs) != 0 {
		t.Fatalf("public chat sent %v, want no packet of its own", msgs)
	}
	if queuedIndex != 42 || queued.Text != "hello" || queued.ModIcon != 1 || !queued.Autotyper ||
		!queued.HasStyle || queued.Colour != 14 || queued.Effect != 1 ||
		len(queued.Pattern) != 2 || queued.Pattern[0] != 4 || queued.Pattern[1] != 5 {
		t.Errorf("queued %d %+v", queuedIndex, queued)
	}
}

func TestDownChatGameMessage(t *testing.T) {
	d := NewDownChat(DownChatOptions{})
	// No sender: smart type, name flag 0, text.
	wantMsgs(t, handleChat(t, d, chatPayload("Welcome.", 0, "", "", -1)),
		[]Message{{Name: "MESSAGE_GAME", Payload: cat([]byte{0, 0}, []byte("Welcome."), []byte{0})}})
	// With a sender, and a type past the one-byte smart form.
	wantMsgs(t, handleChat(t, d, chatPayload("trade?", 101, "Bob", "", -1)),
		[]Message{{Name: "MESSAGE_GAME", Payload: cat([]byte{101, 1}, []byte("Bob"), []byte{0}, []byte("trade?"), []byte{0})}})
	wantMsgs(t, handleChat(t, d, chatPayload("x", 200, "", "", -1)),
		[]Message{{Name: "MESSAGE_GAME", Payload: []byte{0x80, 200, 0, 'x', 0}}})
	// Clan channel notices stay game messages.
	wantMsgs(t, handleChat(t, d, chatPayload("Attempting to join...", 43, "", "", -1)),
		[]Message{{Name: "MESSAGE_GAME", Payload: cat([]byte{43, 0}, []byte("Attempting to join..."), []byte{0})}})
}

func TestDownChatDrops(t *testing.T) {
	var drops []byte
	d := NewDownChat(DownChatOptions{OnDrop: func(opcode byte) { drops = append(drops, opcode) }})
	// Public chat with no speaker, mod-private, and a social line
	// with no Social wired all drop fail-closed.
	for _, payload := range [][]byte{
		chatPayload("hi", 2, "Ann", "", -1),
		chatPayload("hi", 7, "Ann", "", 3),
		chatPayload("hi", 3, "Ann", "", 3),
	} {
		if msgs := handleChat(t, d, payload); len(msgs) != 0 {
			t.Errorf("dropped chat sent %v", msgs)
		}
	}
	if len(drops) != 3 {
		t.Errorf("drops = %v, want 3 counted", drops)
	}

	// Public chat with no QueueChat wired drops instead of going
	// out as a game message.
	if msgs := handleChat(t, d, chatPayload("hi", 2, "Ann", "", 3)); len(msgs) != 0 {
		t.Errorf("unqueued public chat sent %v", msgs)
	}
	if len(drops) != 4 {
		t.Errorf("drops = %v, want 4 counted", drops)
	}
}

func TestDownChatSocialDelegation(t *testing.T) {
	social := NewDownSocial(DownSocialOptions{Huffman: func(text string) ([]byte, error) {
		return append([]byte{0xaa}, text...), nil
	}})
	d := NewDownChat(DownChatOptions{Social: social})
	msgs := handleChat(t, d, chatPayload("hi", 6, "Bob", "", -1))
	wantMsgs(t, msgs, []Message{{Name: "MESSAGE_PRIVATE_ECHO",
		Payload: cat([]byte("Bob"), []byte{0, 0xaa}, []byte("hi"))}})
}

func TestDownChatUnhandledAndMalformed(t *testing.T) {
	d := NewDownChat(DownChatOptions{})
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerFriendsChatUpdate}); handled || err != nil {
		t.Errorf("other opcode: handled=%v err=%v, want false/nil", handled, err)
	}
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatMessage, Payload: []byte("unterminated")}); !handled || err == nil {
		t.Errorf("malformed: handled=%v err=%v, want true/error", handled, err)
	}
}
