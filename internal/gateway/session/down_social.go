package session

// Down translator for friends, ignores, the friends chat and the
// social chat lines, transcribed from the Kotlin gateway's
// down/Social.kt (wire behaviour only). TSPS sends friends, ignores
// and the friends chat as one full snapshot on every change
// (FRIENDS_CHAT_UPDATE, 121); OSRS has a packet for each, and the
// friends chat only needs sending when it changed. Chat filter
// settings (122) split into the public/trade and private packets.
//
// An entry's first byte (rsprot's `added`) is the rename flag: with
// it set, the client finds the entry under its previous name and
// renames it instead of adding a second one beside it. TSPS sends a
// previous name only while a renamed player's old display name is
// still held for them, so the flag is set exactly when there is one.
//
// The private, friends-chat and clan message bodies are
// Huffman-coded with the cache table, so they need
// DownSocialOptions.Huffman (gwcrypto.Huffman.Encode satisfies it).
// With no Huffman wired those lines are dropped fail-closed, counted
// through OnDrop, rather than sent uncoded; the snapshot and filter
// packets need no cache definitions and still go out. The
// friends-chat and clan message packets are VarByte-framed, so a
// long line can pass the 255-byte payload limit and be rejected by
// Channel.validate at send time, as in the Kotlin gateway.

import (
	"math/rand/v2"
	"strings"
	"sync/atomic"

	"osrs-go-server/internal/protocol"
)

const (
	downSocialWorld     = 1
	downSocialWorldName = "tsps"
)

// The client keys private, friends-chat and clan lines by world and
// a 24-bit counter, and drops a line whose key it has seen recently.
// It keeps those keys across logouts, so the counter is shared by
// every session (a relog would otherwise reuse the ids of the last
// session) and starts at a random value (so a restarted gateway does
// not replay them either).
var downSocialMessageCounter atomic.Int32

func init() {
	downSocialMessageCounter.Store(int32(rand.IntN(0x1000000)))
}

func nextDownSocialMessageID() int {
	return int(downSocialMessageCounter.Add(1) & 0xffffff)
}

// DownSocialOptions are DownSocial's cache and diagnostics hooks.
// Every field may be nil; a nil Huffman drops the coded chat lines.
type DownSocialOptions struct {
	// Huffman encodes a chat line with the cache Huffman table.
	Huffman func(text string) ([]byte, error)
	// OnDrop counts a dropped chat line by TSPS opcode (Kotlin's
	// DropCounter.down).
	OnDrop func(opcode byte)
}

// friendChatMember is one member of the friends chat snapshot.
type friendChatMember struct {
	name  string
	world int
	rank  int
}

// friendChatChannel is the joined channel of the last snapshot, kept
// so an unchanged channel is not resent. The viewer's own rank is
// not part of it: the client finds it in the member list.
type friendChatChannel struct {
	owner    string
	name     string
	kickRank int
	members  []friendChatMember
}

func (c *friendChatChannel) equal(other *friendChatChannel) bool {
	if c == nil || other == nil {
		return c == other
	}
	if c.owner != other.owner || c.name != other.name || c.kickRank != other.kickRank ||
		len(c.members) != len(other.members) {
		return false
	}
	for i := range c.members {
		if c.members[i] != other.members[i] {
			return false
		}
	}
	return true
}

// DownSocial translates the social packet family. Not safe for
// concurrent use; one session goroutine owns it, as in Kotlin. The
// message counter above is the one shared piece.
type DownSocial struct {
	opts    DownSocialOptions
	loaded  bool
	channel *friendChatChannel
}

// NewDownSocial builds the translator over opts.
func NewDownSocial(opts DownSocialOptions) *DownSocial { return &DownSocial{opts: opts} }

// Handle translates one TSPS server packet. handled=false means this
// family does not own the opcode. A malformed packet of a handled
// family returns an error and no messages, with state unchanged.
func (d *DownSocial) Handle(packet protocol.Packet) ([]Message, bool, error) {
	switch packet.Opcode {
	case protocol.ServerFriendsChatUpdate:
		return d.snapshot(packet.Payload)
	case protocol.ServerChatFilterSettings:
		r := &byteReader{data: packet.Payload}
		public, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		private, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		trade, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		w := &downWriter{}
		w.p1(public)
		w.p1(trade)
		return []Message{
			{Name: "CHAT_FILTER_SETTINGS", Payload: w.buf},
			{Name: "CHAT_FILTER_SETTINGS_PRIVATECHAT", Payload: []byte{byte(private)}},
		}, true, nil
	}
	return nil, false, nil
}

// downFriend is one friend entry of the snapshot.
type downFriend struct {
	name     string
	previous string
	world    int
	rank     int
	online   bool
}

// downIgnore is one ignore entry of the snapshot.
type downIgnore struct {
	name     string
	previous string
}

func (d *DownSocial) snapshot(payload []byte) ([]Message, bool, error) {
	r := &byteReader{data: payload}
	joined, err := r.u8()
	if err != nil {
		return nil, true, err
	}
	var channel *friendChatChannel
	if joined != 0 {
		channel = &friendChatChannel{}
		if channel.name, err = r.str(); err != nil {
			return nil, true, err
		}
		if channel.owner, err = r.str(); err != nil {
			return nil, true, err
		}
		kickRank, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		channel.kickRank = int(int8(kickRank))
		if _, err := r.u8(); err != nil { // the viewer's own rank
			return nil, true, err
		}
		count, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		for i := 0; i < count; i++ {
			var member friendChatMember
			if member.name, err = r.str(); err != nil {
				return nil, true, err
			}
			if member.world, err = r.u16(); err != nil {
				return nil, true, err
			}
			rank, err := r.u8()
			if err != nil {
				return nil, true, err
			}
			member.rank = int(int8(rank))
			channel.members = append(channel.members, member)
		}
	}
	friendCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	friends := make([]downFriend, 0, friendCount)
	for i := 0; i < friendCount; i++ {
		var friend downFriend
		if friend.name, err = r.str(); err != nil {
			return nil, true, err
		}
		if friend.previous, err = r.str(); err != nil {
			return nil, true, err
		}
		if friend.world, err = r.u16(); err != nil {
			return nil, true, err
		}
		if friend.rank, err = r.u8(); err != nil {
			return nil, true, err
		}
		online, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		friend.online = online != 0
		friends = append(friends, friend)
	}
	ignoreCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	ignores := make([]downIgnore, 0, ignoreCount)
	for i := 0; i < ignoreCount; i++ {
		var ignore downIgnore
		if ignore.name, err = r.str(); err != nil {
			return nil, true, err
		}
		if ignore.previous, err = r.str(); err != nil {
			return nil, true, err
		}
		ignores = append(ignores, ignore)
	}

	var msgs []Message
	if !channel.equal(d.channel) {
		d.channel = channel
		msgs = append(msgs, encodeFriendChatChannel(channel))
	}
	msgs = append(msgs, encodeUpdateFriendList(friends), encodeUpdateIgnoreList(ignores))
	if !d.loaded {
		d.loaded = true
		msgs = append(msgs, Message{Name: "FRIENDLIST_LOADED"})
	}
	return msgs, true, nil
}

// encodeFriendChatChannel is UPDATE_FRIENDCHAT_CHANNEL_FULL_V2: a
// leave is the empty payload; a join is the owner, the channel name
// in base37, the kick rank, the member count as smart1or2null (-1
// when empty) and the members with the world name.
func encodeFriendChatChannel(channel *friendChatChannel) Message {
	if channel == nil {
		return Message{Name: "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2"}
	}
	w := &downWriter{}
	w.pjstr(channel.owner)
	w.p8(encodeBase37(channel.name))
	w.p1(channel.kickRank)
	if len(channel.members) == 0 {
		w.smart1or2null(-1)
	} else {
		w.smart1or2null(len(channel.members))
	}
	for _, member := range channel.members {
		w.pjstr(member.name)
		w.p2(member.world)
		w.p1(member.rank)
		w.pjstr(downSocialWorldName)
	}
	return Message{Name: "UPDATE_FRIENDCHAT_CHANNEL_FULL_V2", Payload: w.buf}
}

// encodeUpdateFriendList is UPDATE_FRIENDLIST: per friend the rename
// flag, name, previous name (empty for none), world (0 offline),
// rank and properties (0); online friends add the world name,
// platform (0) and world flags (0); every entry ends with the notes
// (empty).
func encodeUpdateFriendList(friends []downFriend) Message {
	w := &downWriter{}
	for _, friend := range friends {
		if friend.previous != "" {
			w.p1(1)
		} else {
			w.p1(0)
		}
		w.pjstr(friend.name)
		w.pjstr(friend.previous)
		if friend.online {
			w.p2(friend.world)
		} else {
			w.p2(0)
		}
		w.p1(friend.rank)
		w.p1(0)
		if friend.online {
			w.pjstr(downSocialWorldName)
			w.p1(0)
			w.p4(0)
		}
		w.pjstr("")
	}
	return Message{Name: "UPDATE_FRIENDLIST", Payload: w.buf}
}

// encodeUpdateIgnoreList is UPDATE_IGNORELIST: per entry the rename
// flag, name, previous name (empty for none) and the note (empty).
func encodeUpdateIgnoreList(ignores []downIgnore) Message {
	w := &downWriter{}
	for _, ignore := range ignores {
		if ignore.previous != "" {
			w.p1(1)
		} else {
			w.p1(0)
		}
		w.pjstr(ignore.name)
		w.pjstr(ignore.previous)
		w.pjstr("")
	}
	return Message{Name: "UPDATE_IGNORELIST", Payload: w.buf}
}

// Chat claims the private, friends-chat and clan lines of a
// CHAT_MESSAGE; claimed=false when the line is none of them. A Group
// Ironman group's line is clan chat whose text starts with "|": it
// goes on clan type 1, the group's, so the client files it under
// the Group tab. A claimed line with no Huffman wired (or one the
// Huffman hook rejects) is dropped fail-closed: no messages, still
// claimed, counted through OnDrop.
func (d *DownSocial) Chat(chat DownChatMessage) (msgs []Message, claimed bool, err error) {
	switch chat.Type {
	case 3, 6, 9, 41, 44:
	default:
		return nil, false, nil
	}
	if d.opts.Huffman == nil {
		d.drop()
		return nil, true, nil
	}
	body, err := d.opts.Huffman(chat.Text)
	if err != nil {
		d.drop()
		return nil, true, nil
	}
	name := stripChatIcons(chat.From)
	w := &downWriter{}
	var packetName string
	switch chat.Type {
	case 3: // private in
		packetName = "MESSAGE_PRIVATE"
		w.pjstr(name)
		w.p2(downSocialWorld)
		w.p3(nextDownSocialMessageID())
		w.p1(chat.ModIcon())
	case 6: // private out, echoed to the sender
		packetName = "MESSAGE_PRIVATE_ECHO"
		w.pjstr(name)
	case 9: // friends chat; the prefix is the channel name
		packetName = "MESSAGE_FRIENDCHANNEL"
		w.pjstr(name)
		w.p8(encodeBase37(chat.Prefix))
		w.p2(downSocialWorld)
		w.p3(nextDownSocialMessageID())
		w.p1(chat.ModIcon())
	case 41, 44: // clan chat, guest clan chat
		packetName = "MESSAGE_CLANCHANNEL"
		clanType := 0
		if chat.Type == 44 {
			clanType = -1
		} else if strings.HasPrefix(chat.Text, "|") {
			clanType = 1
		}
		w.p1(clanType)
		w.pjstr(name)
		w.p2(downSocialWorld)
		w.p3(nextDownSocialMessageID())
		w.p1(chat.ModIcon())
	}
	w.buf = append(w.buf, body...)
	return []Message{{Name: packetName, Payload: w.buf}}, true, nil
}

func (d *DownSocial) drop() {
	if d.opts.OnDrop != nil {
		d.opts.OnDrop(protocol.ServerChatMessage)
	}
}

// encodeBase37 is the base37 name packing the client uses for
// friends-chat channel names: letters 1-26, digits 27-36, anything
// else 0, accumulated until the value reaches the 12-character
// ceiling, with trailing zero digits stripped.
func encodeBase37(name string) int64 {
	var value int64
	for _, c := range name {
		value *= 37
		switch {
		case c >= 'A' && c <= 'Z':
			value += int64(c-'A') + 1
		case c >= 'a' && c <= 'z':
			value += int64(c-'a') + 1
		case c >= '0' && c <= '9':
			value += int64(c-'0') + 27
		}
		if value >= 177917621779460413 {
			break
		}
	}
	for value != 0 && value%37 == 0 {
		value /= 37
	}
	return value
}
