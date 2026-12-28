package session

// Down translator for TSPS CHAT_MESSAGE (120), transcribed from the
// Kotlin gateway's down/Chat.kt plus GatewaySession.onChat's routing
// (wire behaviour only). Public chat (type 2, autotyper 90/91) with a
// speaker index goes overhead through PLAYER_INFO, so it is queued
// through DownChatOptions.QueueChat (DownSync.QueueChat satisfies it;
// that is also where the cache Huffman table is needed, and where a
// nil Huffman already drops the chat block fail-closed). Private,
// friends-chat and clan lines belong to DownSocial.Chat. Everything
// else the Kotlin gateway sends as MESSAGE_GAME, except the types it
// drops: public chat with no speaker, and mod-private (7), which is
// in Chat.kt's social set but has no Social.chat case.
//
// No cache definitions are needed here. A nil QueueChat or Social
// drops that family fail-closed (counted through OnDrop) rather than
// misrouting it as a game message.
//
// MESSAGE_GAME is VarByte-framed in the prot table, so a game line
// whose payload passes 255 bytes is rejected by Channel.validate at
// send time; the Kotlin gateway has the same framing limit and does
// not truncate either.

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/protocol"
)

// DownChatStyle is a public message's colour (0-20) and effect
// (0-5); pattern colours 13-20 carry colour-12 pattern indices.
type DownChatStyle struct {
	Colour  int
	Effect  int
	Pattern []byte
}

// AppendTo appends the style trailer TSPS appends to CHAT and
// CHAT_MESSAGE (ChatStyle.write in the Kotlin gateway, for the
// upstream translator).
func (s *DownChatStyle) AppendTo(dst []byte) []byte {
	dst = append(dst, byte(s.Colour), byte(s.Effect))
	return append(dst, s.Pattern...)
}

// DownChatMessage is one decoded CHAT_MESSAGE: text, chat type,
// sender name (mod icon as an <img=N> tag), prefix (the friends-chat
// channel or clan name), speaker player index (-1 for none), and the
// public-chat style trailer when present.
type DownChatMessage struct {
	Text        string
	Type        int
	From        string
	Prefix      string
	PlayerIndex int
	Style       *DownChatStyle
}

// IsAutotyper reports the autochat types OSRS marks in the chat
// block (90, 91).
func (c DownChatMessage) IsAutotyper() bool { return c.Type == 90 || c.Type == 91 }

// IsPublic reports the public chat types: 2 and the autotyper's.
func (c DownChatMessage) IsPublic() bool { return c.Type == 2 || c.IsAutotyper() }

// IsGameMessage reports the types OSRS sends as MESSAGE_GAME: game
// (0), broadcast (14), filtered (105), trade and challenge requests
// (101, 103), the clan channel notices (43, 46) and the other system
// types. Private, friends-chat and clan chat have their own packets.
func (c DownChatMessage) IsGameMessage() bool {
	if c.IsPublic() {
		return false
	}
	switch c.Type {
	case 3, 6, 7, 9, 41, 44: // private in/out, mod private, friends chat, clan, guest clan
		return false
	}
	return true
}

var downChatIconPattern = regexp.MustCompile(`<img=(\d+)>`)

// ModIcon is the chat crown TSPS puts in front of the name as
// <img=N>, as N+1, or 0 when there is no tag.
func (c DownChatMessage) ModIcon() int {
	match := downChatIconPattern.FindStringSubmatch(c.From)
	if match == nil {
		return 0
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return n + 1
}

// DecodeDownChatMessage decodes a CHAT_MESSAGE payload. The player
// index and style trailer are optional tails; a style outside TSPS's
// ranges is not a style and is left unread, as in ChatStyle.read.
func DecodeDownChatMessage(payload []byte) (DownChatMessage, error) {
	r := &byteReader{data: payload}
	var chat DownChatMessage
	var err error
	if chat.Text, err = r.str(); err != nil {
		return DownChatMessage{}, err
	}
	if chat.Type, err = r.u8(); err != nil {
		return DownChatMessage{}, err
	}
	if chat.From, err = r.str(); err != nil {
		return DownChatMessage{}, err
	}
	if chat.Prefix, err = r.str(); err != nil {
		return DownChatMessage{}, err
	}
	chat.PlayerIndex = -1
	if r.remaining() >= 2 {
		index, err := r.u16()
		if err != nil {
			return DownChatMessage{}, err
		}
		if index != 0xffff {
			chat.PlayerIndex = index
		}
	}
	chat.Style = readDownChatStyle(r)
	return chat, nil
}

func readDownChatStyle(r *byteReader) *DownChatStyle {
	if r.remaining() < 2 {
		return nil
	}
	colour, _ := r.u8()
	effect, _ := r.u8()
	if colour > 20 || effect > 5 {
		return nil
	}
	length := 0
	if colour >= 13 {
		length = colour - 13 + 1
	}
	if r.remaining() < length {
		return nil
	}
	style := &DownChatStyle{Colour: colour, Effect: effect}
	if length > 0 {
		style.Pattern, _ = r.bytes(length)
	}
	return style
}

// DownChatOptions are DownChat's sibling-translator hooks. Every
// field may be nil; a nil hook drops its family fail-closed.
type DownChatOptions struct {
	// QueueChat queues a public line for the speaker's next
	// PLAYER_INFO chat block (DownSync.QueueChat).
	QueueChat func(index int, chat PublicChat)
	// Social claims the private, friends-chat and clan lines.
	Social *DownSocial
	// OnDrop counts a dropped CHAT_MESSAGE (Kotlin's
	// DropCounter.down).
	OnDrop func(opcode byte)
}

// DownChat translates CHAT_MESSAGE. Not safe for concurrent use; one
// session goroutine owns it, as in Kotlin.
type DownChat struct {
	opts DownChatOptions
}

// NewDownChat builds the translator over opts.
func NewDownChat(opts DownChatOptions) *DownChat { return &DownChat{opts: opts} }

// Handle translates one TSPS server packet. handled=false means this
// family does not own the opcode.
func (d *DownChat) Handle(packet protocol.Packet) ([]Message, bool, error) {
	if packet.Opcode != protocol.ServerChatMessage {
		return nil, false, nil
	}
	chat, err := DecodeDownChatMessage(packet.Payload)
	if err != nil {
		return nil, true, err
	}
	switch {
	case chat.IsPublic() && chat.PlayerIndex >= 0:
		// Public chat goes overhead and to the chatbox through
		// PLAYER_INFO; there is no packet of its own.
		if d.opts.QueueChat == nil {
			d.drop()
			return nil, true, nil
		}
		queued := PublicChat{Text: chat.Text, ModIcon: chat.ModIcon(), Autotyper: chat.IsAutotyper()}
		if chat.Style != nil {
			queued.HasStyle = true
			queued.Colour = chat.Style.Colour
			queued.Effect = chat.Style.Effect
			queued.Pattern = append([]byte(nil), chat.Style.Pattern...)
		}
		d.opts.QueueChat(chat.PlayerIndex, queued)
		return nil, true, nil
	case d.opts.Social != nil:
		if msgs, claimed, err := d.opts.Social.Chat(chat); claimed || err != nil {
			return msgs, true, err
		}
	}
	if chat.IsGameMessage() {
		return []Message{encodeMessageGame(chat)}, true, nil
	}
	d.drop()
	return nil, true, nil
}

func (d *DownChat) drop() {
	if d.opts.OnDrop != nil {
		d.opts.OnDrop(protocol.ServerChatMessage)
	}
}

// encodeMessageGame is MESSAGE_GAME: pSmart1or2(type), a name flag
// byte, the name when TSPS sent one, then the text, both
// NUL-terminated.
func encodeMessageGame(chat DownChatMessage) Message {
	w := &downWriter{}
	w.smart1or2(chat.Type)
	if chat.From != "" {
		w.p1(1)
		w.pjstr(chat.From)
	} else {
		w.p1(0)
	}
	w.pjstr(chat.Text)
	return Message{Name: "MESSAGE_GAME", Payload: w.buf}
}

// stripChatIcons removes every <img=N> tag from a sender name, as
// Social.chat does before the name goes in a social packet (the icon
// travels separately as the chat crown).
func stripChatIcons(name string) string {
	if !strings.Contains(name, "<img=") {
		return name
	}
	return downChatIconPattern.ReplaceAllString(name, "")
}

// Extra downWriter forms the chat/social/clan encoders need
// (down_interfaces.go has the rest).

// p3 is a three-byte big-endian value (the world message counter).
func (w *downWriter) p3(v int) {
	w.p1(v >> 16)
	w.p1(v >> 8)
	w.p1(v)
}

// smart1or2 is one byte below 128, else a big-endian short with
// 0x8000 set.
func (w *downWriter) smart1or2(v int) {
	if v < 128 {
		w.p1(v)
	} else {
		w.p2(v | 0x8000)
	}
}

// smart1or2null is smart1or2 of v+1, so -1 (an empty list) is 0.
func (w *downWriter) smart1or2null(v int) {
	if v < 127 {
		w.p1(v + 1)
	} else {
		w.p2((v + 1) | 0x8000)
	}
}
