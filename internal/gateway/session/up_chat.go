package session

// Up translators for chat, commands, private messages, the friend
// and ignore lists, the friends chat, clan chat and channel ops,
// chat filters and abuse reports, transcribed from the Kotlin
// gateway's up/Upstream.kt (wire behaviour only). Each takes one
// client payload (opcode and length prefix already removed by the
// reader) and queues the TSPS packet the browser would send for the
// same action through Options.SendTsps, framed per the TSPS client
// length table. TSPS closes a session on an opcode it doesn't know,
// so anything without a translation is dropped and counted through
// Options.OnDrop, never passed on.
//
// OSRS payload layouts are the rev-242 rsprot decoder layouts,
// recovered from the decoder classes in the local Gradle cache the
// same way down_trade.go recovered its encoder forms:
//
//	MESSAGE_PUBLIC   type, colour, effect, pattern (colour-12 bytes
//	                 when colour is 13-20), Huffman text, and for
//	                 clan chat (type 3) a trailing clan-type byte
//	                 the Huffman slice excludes
//	MESSAGE_PRIVATE  name pjstr, Huffman text
//	CLIENT_CHEAT     command pjstr, autocomplete byte (1 = asking
//	                 for suggestions, which TSPS has none of)
//	FRIENDLIST_ADD/DEL, IGNORELIST_ADD/DEL, FRIENDCHAT_KICK
//	                 name pjstr
//	FRIENDCHAT_JOIN_LEAVE
//	                 empty payload leaves, else the channel name
//	FRIENDCHAT_SETRANK
//	                 name pjstr, rank p1Alt2 (negated byte)
//	CLANCHANNEL_KICKUSER, AFFINEDCLANSETTINGS_ADDBANNED_FROMCHANNEL
//	                 clan id, slot u16, name pjstr
//	AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL
//	                 clan id, slot u16, muted byte (1 = mute),
//	                 name pjstr
//	SET_CHATFILTERSETTINGS
//	                 public, private and trade filter bytes
//	SEND_SNAPSHOT    name pjstr, rule byte, mute byte (1 = mute)
//
// The clan slot is not passed on: it can shift under an open menu,
// so TSPS's CLAN_CHANNEL_ACTION names the user. Only clan id 0 is
// translated there, and only clan type 0 for clan chat: TSPS's
// packets mean the player's own clan, so another clan's op is
// dropped rather than acting on the wrong one. Guest clan chat
// (type 4) is its own TSPS clan type, -1.
//
// Commands go out as public chat with a "::" prefix, as Kotlin's
// TspsClientPacket.command sends them; TSPS reads commands from
// public chat, not from ClientDebug. Resume dialogs are the
// interface slice's, and the clan full-update requests belong to
// DownClans.ResyncChannel/ResyncSettings, so Handle claims neither.
//
// A malformed payload (truncated, unterminated, trailing bytes, bad
// Huffman) is an error, as the rsprot decoder throwing is; a
// well-formed packet with no TSPS translation is a counted drop.
// Bodies are var-byte framed where the length table says so, so a
// body past 255 bytes is an error rather than a truncated packet,
// as Kotlin's TspsWriter.varByte requires.

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/protocol"
)

// TSPS FRIENDS_CHAT_ACTION action bytes: one packet for the friend,
// ignore and friends-chat actions.
const (
	upChatActionJoin         = 0
	upChatActionLeave        = 1
	upChatActionKick         = 2
	upChatActionAddFriend    = 3
	upChatActionRemoveFriend = 4
	upChatActionSetRank      = 5
	upChatActionAddIgnore    = 6
	upChatActionRemoveIgnore = 7
)

// TSPS CLAN_CHANNEL_ACTION action bytes.
const (
	upChatClanKick = 0
	upChatClanBan  = 1
	upChatClanMute = 2
)

// OSRS MESSAGE_PUBLIC types.
const (
	upChatTypePublic      = 0
	upChatTypeAutotyper   = 1
	upChatTypeFriendsChat = 2
	upChatTypeClanChat    = 3
	upChatTypeGuestClan   = 4
)

// TSPS CHAT kinds.
const (
	upChatKindPublic      = 0
	upChatKindFriendsChat = 2
	upChatKindAutochat    = 3
	upChatKindClan        = 4
)

// The clan types TSPS chat carries: the player's own clan and the
// guest clan.
const (
	upChatOwnClan   = 0
	upChatGuestClan = -1
)

// UpChatOptions supplies the session seams the translators need.
// Every field may be nil, and nil fails closed as noted per field.
type UpChatOptions struct {
	// SendTsps queues one framed TSPS client packet towards the
	// server, as DownTradeOptions.SendTsps. Nil drops every
	// translation, counted through OnDrop.
	SendTsps func(packet []byte)
	// Huffman decodes one Huffman-coded string from the front of
	// data and reports the bytes it occupied
	// (gwcrypto.Huffman.DecodePrefix satisfies this). Nil drops
	// public chat and private messages, counted through OnDrop,
	// rather than sending them uncoded.
	Huffman func(data []byte) (string, int, error)
	// OnDrop counts a dropped client packet by its GameClientProt
	// name (Kotlin's DropCounter.up).
	OnDrop func(name string)
}

// UpChat is the chat/social/clan up translator. Not safe for
// concurrent use; one session goroutine owns it, as in Kotlin.
type UpChat struct {
	opts UpChatOptions
}

// NewUpChat builds the translator over opts.
func NewUpChat(opts UpChatOptions) *UpChat { return &UpChat{opts: opts} }

// Handle translates one client packet by its GameClientProt name.
// handled is false for names this family does not own. A dropped
// packet is handled with no error and counted through OnDrop.
func (u *UpChat) Handle(name string, payload []byte) (handled bool, err error) {
	switch name {
	case "MESSAGE_PUBLIC":
		_, err = u.MessagePublic(payload)
	case "CLIENT_CHEAT":
		_, err = u.ClientCheat(payload)
	case "MESSAGE_PRIVATE":
		_, err = u.MessagePrivate(payload)
	case "FRIENDLIST_ADD":
		_, err = u.socialName(name, upChatActionAddFriend, payload)
	case "FRIENDLIST_DEL":
		_, err = u.socialName(name, upChatActionRemoveFriend, payload)
	case "IGNORELIST_ADD":
		_, err = u.socialName(name, upChatActionAddIgnore, payload)
	case "IGNORELIST_DEL":
		_, err = u.socialName(name, upChatActionRemoveIgnore, payload)
	case "FRIENDCHAT_JOIN_LEAVE":
		_, err = u.FriendChatJoinLeave(payload)
	case "FRIENDCHAT_KICK":
		_, err = u.socialName(name, upChatActionKick, payload)
	case "FRIENDCHAT_SETRANK":
		_, err = u.FriendChatSetRank(payload)
	case "CLANCHANNEL_KICKUSER":
		_, err = u.clanChannelAction(name, upChatClanKick, payload, false)
	case "AFFINEDCLANSETTINGS_ADDBANNED_FROMCHANNEL":
		_, err = u.clanChannelAction(name, upChatClanBan, payload, false)
	case "AFFINEDCLANSETTINGS_SETMUTED_FROMCHANNEL":
		_, err = u.clanChannelAction(name, upChatClanMute, payload, true)
	case "SET_CHATFILTERSETTINGS":
		_, err = u.SetChatFilterSettings(payload)
	case "SEND_SNAPSHOT":
		_, err = u.SendSnapshot(payload)
	default:
		return false, nil
	}
	return true, err
}

// MessagePublic is MESSAGE_PUBLIC: public, autotyper and friends
// chat become TSPS CHAT of the matching kind with the colour and
// effect trailer when either is set (TSPS's clan chat has no
// colour or effect, so clan lines go without). Native chat_send
// prepends a routing slash only for friends chat, so exactly one
// leading slash comes off there and nowhere else. A chat type or
// clan type TSPS has no chat for is dropped.
func (u *UpChat) MessagePublic(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	chatType, err := r.u8()
	if err != nil {
		return false, err
	}
	colour, err := r.u8()
	if err != nil {
		return false, err
	}
	effect, err := r.u8()
	if err != nil {
		return false, err
	}
	var pattern []byte
	if colour >= 13 && colour < 21 {
		if pattern, err = r.bytes(colour - 12); err != nil {
			return false, err
		}
	}
	rest := payload[r.offset:]
	clanType := upChatGuestClan
	if chatType == upChatTypeClanChat {
		if len(rest) < 1 {
			return false, errShort
		}
		clanType = int(rest[len(rest)-1])
		rest = rest[:len(rest)-1]
	}
	text, dropped, err := u.huffmanText("MESSAGE_PUBLIC", rest)
	if err != nil || dropped {
		return dropped, err
	}
	switch chatType {
	case upChatTypeClanChat:
		if clanType != upChatOwnClan {
			return u.drop("MESSAGE_PUBLIC"), nil
		}
		return u.send("MESSAGE_PUBLIC", protocol.ClientChat,
			upChatClanBody(upChatOwnClan, text))
	case upChatTypeGuestClan:
		return u.send("MESSAGE_PUBLIC", protocol.ClientChat,
			upChatClanBody(upChatGuestClan, text))
	}
	var kind int
	switch chatType {
	case upChatTypePublic:
		kind = upChatKindPublic
	case upChatTypeAutotyper:
		kind = upChatKindAutochat
	case upChatTypeFriendsChat:
		kind = upChatKindFriendsChat
		text = strings.TrimPrefix(text, "/")
	default:
		return u.drop("MESSAGE_PUBLIC"), nil
	}
	w := &downWriter{}
	w.p1(kind)
	w.pjstr(text)
	if colour != 0 || effect != 0 {
		style := &DownChatStyle{Colour: colour, Effect: effect, Pattern: pattern}
		w.buf = style.AppendTo(w.buf)
	}
	return u.send("MESSAGE_PUBLIC", protocol.ClientChat, w.buf)
}

// upChatClanBody is a clan CHAT body: kind 4, the clan type, then
// the text.
func upChatClanBody(clanType int, text string) []byte {
	w := &downWriter{}
	w.p1(upChatKindClan)
	w.p1(clanType)
	w.pjstr(text)
	return w.buf
}

// ClientCheat is CLIENT_CHEAT, a "::" command typed in the chatbox:
// TSPS reads commands from public chat. An autocomplete request is
// the client asking for suggestions as you type; TSPS has none, so
// it is dropped.
func (u *UpChat) ClientCheat(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	command, err := r.str()
	if err != nil {
		return false, err
	}
	autocomplete, err := r.u8()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	if autocomplete == 1 {
		return u.drop("CLIENT_CHEAT"), nil
	}
	w := &downWriter{}
	w.p1(upChatKindPublic)
	w.pjstr("::" + command)
	return u.send("CLIENT_CHEAT", protocol.ClientChat, w.buf)
}

// MessagePrivate is MESSAGE_PRIVATE: the recipient's name and the
// Huffman-coded text become TSPS's private message packet.
func (u *UpChat) MessagePrivate(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	name, err := r.str()
	if err != nil {
		return false, err
	}
	text, dropped, err := u.huffmanText("MESSAGE_PRIVATE", payload[r.offset:])
	if err != nil || dropped {
		return dropped, err
	}
	w := &downWriter{}
	w.pjstr(name)
	w.pjstr(text)
	return u.send("MESSAGE_PRIVATE", protocol.ClientPrivateMessage, w.buf)
}

// FriendChatJoinLeave is FRIENDCHAT_JOIN_LEAVE: an empty payload
// leaves the channel, a name joins that player's channel.
func (u *UpChat) FriendChatJoinLeave(payload []byte) (dropped bool, err error) {
	if len(payload) == 0 {
		return u.social("FRIENDCHAT_JOIN_LEAVE", upChatActionLeave, "", 0)
	}
	r := &byteReader{data: payload}
	name, err := r.str()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	return u.social("FRIENDCHAT_JOIN_LEAVE", upChatActionJoin, name, 0)
}

// FriendChatSetRank is FRIENDCHAT_SETRANK: a channel user's rank,
// by name. The rank byte is negated on the wire, so an unranked
// user (-1) arrives as 1 and goes on as 0xFF, as Kotlin's u8(rank)
// writes it.
func (u *UpChat) FriendChatSetRank(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	name, err := r.str()
	if err != nil {
		return false, err
	}
	rankByte, err := r.u8()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	return u.social("FRIENDCHAT_SETRANK", upChatActionSetRank, name, -int(int8(rankByte)))
}

// socialName is the name-only social packets: the friend and ignore
// list edits and the friends-chat kick.
func (u *UpChat) socialName(name string, action int, payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	target, err := r.str()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	return u.social(name, action, target, 0)
}

// social queues one FRIENDS_CHAT_ACTION: the action, the name and
// the rank byte (0 except for a rank change).
func (u *UpChat) social(name string, action int, target string, rank int) (dropped bool, err error) {
	w := &downWriter{}
	w.p1(action)
	w.pjstr(target)
	w.p1(rank)
	return u.send(name, protocol.ClientFriendsChatAction, w.buf)
}

// clanChannelAction is CLANCHANNEL_KICKUSER and the affined clan
// settings ban/mute: a channel user's op, by name, for the player's
// own clan only. The mute form carries its muted byte before the
// name; kick and ban send value 0.
func (u *UpChat) clanChannelAction(name string, action int, payload []byte, mutedForm bool) (dropped bool, err error) {
	r := &byteReader{data: payload}
	clanID, err := r.u8()
	if err != nil {
		return false, err
	}
	if _, err := r.u16(); err != nil { // slot: can shift, not passed on
		return false, err
	}
	value := 0
	if mutedForm {
		muted, err := r.u8()
		if err != nil {
			return false, err
		}
		if muted == 1 {
			value = 1
		}
	}
	target, err := r.str()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	if clanID != upChatOwnClan {
		return u.drop(name), nil
	}
	w := &downWriter{}
	w.p1(action)
	w.p1(value)
	w.pjstr(target)
	return u.send(name, protocol.ClientClanChannelAction, w.buf)
}

// SetChatFilterSettings is SET_CHATFILTERSETTINGS: the public,
// private and trade filter bytes, as TSPS's chat filter packet.
func (u *UpChat) SetChatFilterSettings(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	body := make([]byte, 0, 3)
	for range 3 {
		v, err := r.u8()
		if err != nil {
			return false, err
		}
		body = append(body, byte(v))
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	return u.send("SET_CHATFILTERSETTINGS", protocol.ClientChatFilter, body)
}

// SendSnapshot is SEND_SNAPSHOT, the abuse report: the reported
// name, the rule and whether to mute them.
func (u *UpChat) SendSnapshot(payload []byte) (dropped bool, err error) {
	r := &byteReader{data: payload}
	name, err := r.str()
	if err != nil {
		return false, err
	}
	rule, err := r.u8()
	if err != nil {
		return false, err
	}
	mute, err := r.u8()
	if err != nil {
		return false, err
	}
	if err := upChatExact(r); err != nil {
		return false, err
	}
	w := &downWriter{}
	w.pjstr(name)
	w.p1(rule)
	if mute == 1 {
		w.p1(1)
	} else {
		w.p1(0)
	}
	return u.send("SEND_SNAPSHOT", protocol.ClientReportAbuse, w.buf)
}

// huffmanText decodes the Huffman-coded text occupying all of data.
// With no Huffman wired the packet is dropped fail-closed.
func (u *UpChat) huffmanText(name string, data []byte) (text string, dropped bool, err error) {
	if u.opts.Huffman == nil {
		return "", u.drop(name), nil
	}
	text, consumed, err := u.opts.Huffman(data)
	if err != nil {
		return "", false, err
	}
	if consumed != len(data) {
		return "", false, fmt.Errorf("session: %s has %d trailing bytes after Huffman text",
			name, len(data)-consumed)
	}
	return text, false, nil
}

// send frames body as the TSPS client packet opcode and queues it.
// With no sender wired the packet is dropped fail-closed.
func (u *UpChat) send(name string, opcode byte, body []byte) (dropped bool, err error) {
	if u.opts.SendTsps == nil {
		return u.drop(name), nil
	}
	packet, err := upChatFrame(opcode, body)
	if err != nil {
		return false, err
	}
	u.opts.SendTsps(packet)
	return false, nil
}

// drop counts one dropped packet and reports it dropped.
func (u *UpChat) drop(name string) bool {
	if u.opts.OnDrop != nil {
		u.opts.OnDrop(name)
	}
	return true
}

// upChatExact requires the reader to have consumed its whole
// payload, as the reader's framing promises.
func upChatExact(r *byteReader) error {
	if r.remaining() != 0 {
		return fmt.Errorf("session: %d trailing bytes in chat packet", r.remaining())
	}
	return nil
}

// upChatFrame frames one TSPS client packet per the client length
// table: a var-byte or var-short length prefix, or none for a fixed
// length, which the body must match exactly.
func upChatFrame(opcode byte, body []byte) ([]byte, error) {
	length, ok := protocol.ClientPacketLength(opcode)
	if !ok {
		return nil, fmt.Errorf("session: unknown TSPS client opcode %d", opcode)
	}
	switch length {
	case -1:
		if len(body) > 0xff {
			return nil, fmt.Errorf("session: TSPS client packet %d body is %d bytes, want at most 255",
				opcode, len(body))
		}
		return append([]byte{opcode, byte(len(body))}, body...), nil
	case -2:
		if len(body) > 0xffff {
			return nil, fmt.Errorf("session: TSPS client packet %d body is %d bytes, want at most 65535",
				opcode, len(body))
		}
		return append([]byte{opcode, byte(len(body) >> 8), byte(len(body))}, body...), nil
	default:
		if len(body) != length {
			return nil, fmt.Errorf("session: TSPS client packet %d body is %d bytes, want %d",
				opcode, len(body), length)
		}
		return append([]byte{opcode}, body...), nil
	}
}
