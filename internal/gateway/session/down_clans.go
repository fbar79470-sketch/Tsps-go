package session

// Down translator for clan settings, channels and clan vars,
// transcribed from the Kotlin gateway's down/Clans.kt (wire behaviour
// only). TSPS's wire formats are its own, but its updates are the
// ones live sends, so each maps to the OSRS packet of the same name,
// in the display-name form live uses (no hashes, no version): the
// full updates carry flags 2, and the hash slots the encoders still
// write are the constants live sends there (owner 0, the 255 and
// trailing fields of the delta events).
//
// Live numbers a delta with the update count it applies on top of: a
// full update's number comes back on the first delta. TSPS numbers a
// delta with the count after it, and the browser ignores it. So the
// count is kept here, from the last full update, and TSPS's is not
// passed on. A delta with no full update before it (or, for a
// channel, one whose key does not match) is dropped: Handle reports
// handled=false for it, as the Kotlin translator returns false, so
// the coordinator drop-counts it.
//
// A client whose count is behind a delta's (one it missed) throws
// the delta away and asks for the full update again, and TSPS has no
// handler for that. So each clan's state is kept here too, with
// every delta applied as the client applies it, and ResyncChannel /
// ResyncSettings answer a request with it.
//
// No cache definitions are needed here.

import "osrs-go-server/internal/protocol"

const (
	// What live sends for loot and coin share, which TSPS doesn't
	// have.
	clanNoShareRank = 0
	// The rank the client gives the first member of an empty clan.
	clanOwnerRank = 126
)

// clanChannelUser is one user in a clan channel.
type clanChannelUser struct {
	name  string
	rank  int
	world int
}

// clanChannelState is a clan channel as the deltas have left it.
type clanChannelState struct {
	key       int64
	updateNum int64
	name      string
	kickRank  int
	talkRank  int
	users     []clanChannelUser
}

// clanSettingsMember is one affined member in clan settings.
type clanSettingsMember struct {
	name      string
	rank      int
	extraInfo int32
	joinDay   int
	muted     bool
}

// clanSettingValue is one int clan setting, kept in first-seen
// order as the client's settings list is.
type clanSettingValue struct {
	id    int
	value int32
}

// clanSettingsState is a clan's settings as the deltas have left
// them.
type clanSettingsState struct {
	updateNum    int32
	creationTime int32
	name         string
	allowGuests  bool
	talkRank     int
	kickRank     int
	members      []clanSettingsMember
	banned       []string
	values       []clanSettingValue
}

func (s *clanSettingsState) setValue(id int, value int32) {
	for i := range s.values {
		if s.values[i].id == id {
			s.values[i].value = value
			return
		}
	}
	s.values = append(s.values, clanSettingValue{id: id, value: value})
}

// DownClans translates the clan packet family. Not safe for
// concurrent use; one session goroutine owns it, as in Kotlin.
type DownClans struct {
	channels    map[int]*clanChannelState
	settings    map[int]*clanSettingsState
	varsEnabled bool
}

// NewDownClans builds the translator.
func NewDownClans() *DownClans {
	return &DownClans{
		channels: make(map[int]*clanChannelState),
		settings: make(map[int]*clanSettingsState),
	}
}

// Handle translates one TSPS server packet. handled=false means this
// family does not own the opcode, or a delta arrived with no full
// update to apply it to. A malformed packet of a handled family
// returns an error and no messages.
func (d *DownClans) Handle(packet protocol.Packet) ([]Message, bool, error) {
	r := &byteReader{data: packet.Payload}
	switch packet.Opcode {
	case protocol.ServerClanSettingsFull:
		return d.settingsFull(r)
	case protocol.ServerClanSettingsDelta:
		return d.settingsDelta(r)
	case protocol.ServerClanChannelFull:
		return d.channelFull(r)
	case protocol.ServerClanChannelDelta:
		return d.channelDelta(r)
	case protocol.ServerClanVar:
		return d.clanVar(r)
	}
	return nil, false, nil
}

// ResyncChannel answers the client's request for a clan channel's
// full update with the channel as the deltas left it; nil when the
// gateway has nothing for that clan type.
func (d *DownClans) ResyncChannel(clanType int) []Message {
	channel, ok := d.channels[clanType]
	if !ok {
		return nil
	}
	return []Message{encodeClanChannelFull(clanType, channel)}
}

// ResyncSettings answers the client's request for a clan's full
// settings update likewise.
func (d *DownClans) ResyncSettings(clanType int) []Message {
	settings, ok := d.settings[clanType]
	if !ok {
		return nil
	}
	return []Message{encodeClanSettingsFull(clanType, settings)}
}

// clanReader helpers: the signed byte byteReader lacks.
func clanS8(r *byteReader) (int, error) {
	v, err := r.u8()
	return int(int8(v)), err
}

func (d *DownClans) settingsFull(r *byteReader) ([]Message, bool, error) {
	clanType, err := clanS8(r)
	if err != nil {
		return nil, true, err
	}
	joined, err := r.u8()
	if err != nil {
		return nil, true, err
	}
	if joined == 0 {
		delete(d.settings, clanType)
		return []Message{encodeClanLeave("CLANSETTINGS_FULL", clanType)}, true, nil
	}
	state := &clanSettingsState{}
	updateNum, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	state.updateNum = int32(updateNum)
	creationTime, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	state.creationTime = int32(creationTime)
	if state.name, err = r.str(); err != nil {
		return nil, true, err
	}
	allowGuests, err := r.u8()
	if err != nil {
		return nil, true, err
	}
	state.allowGuests = allowGuests != 0
	if state.talkRank, err = clanS8(r); err != nil {
		return nil, true, err
	}
	if state.kickRank, err = clanS8(r); err != nil {
		return nil, true, err
	}
	// The owner and replacement slots: live's update has neither.
	if _, err := r.u16(); err != nil {
		return nil, true, err
	}
	if _, err := r.u16(); err != nil {
		return nil, true, err
	}
	memberCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	for i := 0; i < memberCount; i++ {
		var member clanSettingsMember
		if member.name, err = r.str(); err != nil {
			return nil, true, err
		}
		if member.rank, err = clanS8(r); err != nil {
			return nil, true, err
		}
		muted, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		member.muted = muted != 0
		extraInfo, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		member.extraInfo = int32(extraInfo)
		if member.joinDay, err = r.u16(); err != nil {
			return nil, true, err
		}
		state.members = append(state.members, member)
	}
	bannedCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	for i := 0; i < bannedCount; i++ {
		name, err := r.str()
		if err != nil {
			return nil, true, err
		}
		state.banned = append(state.banned, name)
	}
	valueCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	for i := 0; i < valueCount; i++ {
		id, err := r.u16()
		if err != nil {
			return nil, true, err
		}
		value, err := r.i32()
		if err != nil {
			return nil, true, err
		}
		state.setValue(id, int32(value))
	}
	d.settings[clanType] = state
	return []Message{encodeClanSettingsFull(clanType, state)}, true, nil
}

// encodeClanSettingsFull is CLANSETTINGS_FULL in display-name form:
// clan type, version 6, flags 2, update number, creation time,
// member and banned counts, name, a zero int, allow-unaffined, talk,
// kick, lootshare and coinshare ranks, the members, the banned
// names, and the int settings. A leave is the clan type alone
// (encodeClanLeave).
func encodeClanSettingsFull(clanType int, s *clanSettingsState) Message {
	w := &downWriter{}
	w.p1(clanType)
	w.p1(6)
	w.p1(2)
	w.p4(s.updateNum)
	w.p4(s.creationTime)
	w.p2(len(s.members))
	w.p1(len(s.banned))
	w.pjstr(s.name)
	w.p4(0)
	if s.allowGuests {
		w.p1(1)
	} else {
		w.p1(0)
	}
	w.p1(s.talkRank)
	w.p1(s.kickRank)
	w.p1(clanNoShareRank)
	w.p1(clanNoShareRank)
	for _, member := range s.members {
		w.pjstr(member.name)
		w.p1(member.rank)
		w.p4(member.extraInfo)
		w.p2(member.joinDay)
		if member.muted {
			w.p1(1)
		} else {
			w.p1(0)
		}
	}
	for _, name := range s.banned {
		w.pjstr(name)
	}
	w.p2(len(s.values))
	for _, setting := range s.values {
		w.p4(int32(setting.id))
		w.p4(setting.value)
	}
	return Message{Name: "CLANSETTINGS_FULL", Payload: w.buf}
}

// clanSettingsUpdate is one decoded settings delta update.
type clanSettingsUpdate struct {
	kind     int // the TSPS kind byte; anything but 1-5 is an int setting
	name     string
	index    int
	rank     int
	muted    bool
	joinDay  int
	value    int32
	startBit int
	endBit   int
	setting  int
}

func (d *DownClans) settingsDelta(r *byteReader) ([]Message, bool, error) {
	clanType, err := clanS8(r)
	if err != nil {
		return nil, true, err
	}
	if _, err := r.i32(); err != nil { // TSPS's count, not passed on
		return nil, true, err
	}
	count, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	updates := make([]clanSettingsUpdate, 0, count)
	for i := 0; i < count; i++ {
		var update clanSettingsUpdate
		if update.kind, err = r.u8(); err != nil {
			return nil, true, err
		}
		switch update.kind {
		case 1:
			if update.name, err = r.str(); err != nil {
				return nil, true, err
			}
			if update.joinDay, err = r.u16(); err != nil {
				return nil, true, err
			}
		case 2:
			if update.index, err = r.u16(); err != nil {
				return nil, true, err
			}
		case 3:
			if update.index, err = r.u16(); err != nil {
				return nil, true, err
			}
			if update.rank, err = clanS8(r); err != nil {
				return nil, true, err
			}
		case 4:
			if update.index, err = r.u16(); err != nil {
				return nil, true, err
			}
			muted, err := r.u8()
			if err != nil {
				return nil, true, err
			}
			update.muted = muted != 0
		case 5:
			if update.index, err = r.u16(); err != nil {
				return nil, true, err
			}
			value, err := r.i32()
			if err != nil {
				return nil, true, err
			}
			update.value = int32(value)
			if update.startBit, err = r.u8(); err != nil {
				return nil, true, err
			}
			if update.endBit, err = r.u8(); err != nil {
				return nil, true, err
			}
		default:
			if update.setting, err = r.u16(); err != nil {
				return nil, true, err
			}
			value, err := r.i32()
			if err != nil {
				return nil, true, err
			}
			update.value = int32(value)
		}
		updates = append(updates, update)
	}
	state, ok := d.settings[clanType]
	if !ok {
		return nil, false, nil
	}
	msg := encodeClanSettingsDelta(clanType, state.updateNum, updates)
	state.updateNum++
	for _, update := range updates {
		state.applyDelta(update)
	}
	return []Message{msg}, true, nil
}

// encodeClanSettingsDelta is CLANSETTINGS_DELTA: clan type, the
// owner hash live sends for display-name members (0), the update
// number the delta applies on top of, the updates, and a zero
// terminator.
func encodeClanSettingsDelta(clanType int, updateNum int32, updates []clanSettingsUpdate) Message {
	w := &downWriter{}
	w.p1(clanType)
	w.p8(0)
	w.p4(updateNum)
	for _, update := range updates {
		switch update.kind {
		case 1: // add member: hash -1 and a 255 byte precede the name
			w.p1(13)
			w.p8(-1)
			w.p1(255)
			w.pjstr(update.name)
			w.p2(update.joinDay)
		case 2: // delete member
			w.p1(5)
			w.p2(update.index)
		case 3: // set member rank
			w.p1(2)
			w.p2(update.index)
			w.p1(update.rank)
		case 4: // set member muted
			w.p1(14)
			w.p2(update.index)
			if update.muted {
				w.p1(1)
			} else {
				w.p1(0)
			}
		case 5: // set member extra info bits
			w.p1(7)
			w.p2(update.index)
			w.p4(update.value)
			w.p1(update.startBit)
			w.p1(update.endBit)
		default: // set int setting
			w.p1(8)
			w.p4(int32(update.setting))
			w.p4(update.value)
		}
	}
	w.p1(0)
	return Message{Name: "CLANSETTINGS_DELTA", Payload: w.buf}
}

// applyDelta applies one update to the kept members and settings, as
// the client applies it.
func (s *clanSettingsState) applyDelta(update clanSettingsUpdate) {
	edit := func(change func(*clanSettingsMember)) {
		if update.index >= 0 && update.index < len(s.members) {
			change(&s.members[update.index])
		}
	}
	switch update.kind {
	case 1:
		// The client makes the first member of an empty clan its
		// owner (rank 126).
		rank := 0
		if len(s.members) == 0 {
			rank = clanOwnerRank
		}
		s.members = append(s.members, clanSettingsMember{name: update.name, rank: rank, joinDay: update.joinDay})
	case 2:
		if update.index >= 0 && update.index < len(s.members) {
			s.members = append(s.members[:update.index], s.members[update.index+1:]...)
		}
	case 3:
		edit(func(m *clanSettingsMember) { m.rank = update.rank })
	case 4:
		edit(func(m *clanSettingsMember) { m.muted = update.muted })
	case 5:
		edit(func(m *clanSettingsMember) {
			// Shift counts mask to 5 bits, as the JVM shifts in
			// the Kotlin original do.
			low := int32(1<<uint(update.startBit&31)) - 1
			high := int32(-1)
			if update.endBit != 31 {
				high = int32(1<<uint((update.endBit+1)&31)) - 1
			}
			mask := high ^ low
			m.extraInfo = (m.extraInfo &^ mask) | ((update.value << uint(update.startBit&31)) & mask)
		})
	default:
		s.setValue(update.setting, update.value)
	}
}

func (d *DownClans) channelFull(r *byteReader) ([]Message, bool, error) {
	clanType, err := clanS8(r)
	if err != nil {
		return nil, true, err
	}
	joined, err := r.u8()
	if err != nil {
		return nil, true, err
	}
	if joined == 0 {
		delete(d.channels, clanType)
		return []Message{encodeClanLeave("CLANCHANNEL_FULL", clanType)}, true, nil
	}
	state := &clanChannelState{}
	key, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	state.key = int64(key)
	updateNum, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	state.updateNum = int64(updateNum)
	if state.name, err = r.str(); err != nil {
		return nil, true, err
	}
	if state.talkRank, err = clanS8(r); err != nil {
		return nil, true, err
	}
	if state.kickRank, err = clanS8(r); err != nil {
		return nil, true, err
	}
	userCount, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	for i := 0; i < userCount; i++ {
		var user clanChannelUser
		if user.name, err = r.str(); err != nil {
			return nil, true, err
		}
		if user.rank, err = clanS8(r); err != nil {
			return nil, true, err
		}
		if user.world, err = r.u16(); err != nil {
			return nil, true, err
		}
		state.users = append(state.users, user)
	}
	d.channels[clanType] = state
	return []Message{encodeClanChannelFull(clanType, state)}, true, nil
}

// encodeClanChannelFull is CLANCHANNEL_FULL in display-name form:
// clan type, flags 2, key, update number, name, the boolean live
// always sends true, kick and talk ranks, the user count and the
// users. A leave is the clan type alone (encodeClanLeave).
func encodeClanChannelFull(clanType int, c *clanChannelState) Message {
	w := &downWriter{}
	w.p1(clanType)
	w.p1(2)
	w.p8(c.key)
	w.p8(c.updateNum)
	w.pjstr(c.name)
	w.p1(1)
	w.p1(c.kickRank)
	w.p1(c.talkRank)
	w.p2(len(c.users))
	for _, user := range c.users {
		w.pjstr(user.name)
		w.p1(user.rank)
		w.p2(user.world)
	}
	return Message{Name: "CLANCHANNEL_FULL", Payload: w.buf}
}

// encodeClanLeave is a full update's leave form: the clan type
// alone.
func encodeClanLeave(name string, clanType int) Message {
	return Message{Name: name, Payload: []byte{byte(clanType)}}
}

// clanChannelEvent is one decoded channel delta event.
type clanChannelEvent struct {
	add   bool
	name  string
	rank  int
	world int
	index int
}

func (d *DownClans) channelDelta(r *byteReader) ([]Message, bool, error) {
	clanType, err := clanS8(r)
	if err != nil {
		return nil, true, err
	}
	key, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	if _, err := r.i32(); err != nil { // TSPS's count, not passed on
		return nil, true, err
	}
	count, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	events := make([]clanChannelEvent, 0, count)
	for i := 0; i < count; i++ {
		kind, err := r.u8()
		if err != nil {
			return nil, true, err
		}
		var event clanChannelEvent
		if kind == 1 {
			event.add = true
			if event.name, err = r.str(); err != nil {
				return nil, true, err
			}
			if event.rank, err = clanS8(r); err != nil {
				return nil, true, err
			}
			if event.world, err = r.u16(); err != nil {
				return nil, true, err
			}
		} else {
			if event.index, err = r.u16(); err != nil {
				return nil, true, err
			}
		}
		events = append(events, event)
	}
	channel, ok := d.channels[clanType]
	if !ok || channel.key != int64(key) {
		return nil, false, nil
	}
	msg := encodeClanChannelDelta(clanType, channel.key, channel.updateNum, events)
	channel.updateNum++
	for _, event := range events {
		if event.add {
			channel.users = append(channel.users, clanChannelUser{name: event.name, rank: event.rank, world: event.world})
		} else if event.index >= 0 && event.index < len(channel.users) {
			channel.users = append(channel.users[:event.index], channel.users[event.index+1:]...)
		}
	}
	return []Message{msg}, true, nil
}

// encodeClanChannelDelta is CLANCHANNEL_DELTA: clan type, key, the
// update number the delta applies on top of, then the events. An
// add carries a 255 byte before the name and a zero long after the
// rank; a delete carries 0 and 255 after the index, as live sends.
func encodeClanChannelDelta(clanType int, key, updateNum int64, events []clanChannelEvent) Message {
	w := &downWriter{}
	w.p1(clanType)
	w.p8(key)
	w.p8(updateNum)
	for _, event := range events {
		if event.add {
			w.p1(1)
			w.p1(255)
			w.pjstr(event.name)
			w.p2(event.world)
			w.p1(event.rank)
			w.p8(0)
		} else {
			w.p1(3)
			w.p2(event.index)
			w.p1(0)
			w.p1(255)
		}
	}
	return Message{Name: "CLANCHANNEL_DELTA", Payload: w.buf}
}

func (d *DownClans) clanVar(r *byteReader) ([]Message, bool, error) {
	id, err := r.u16()
	if err != nil {
		return nil, true, err
	}
	value, err := r.i32()
	if err != nil {
		return nil, true, err
	}
	var msgs []Message
	// The recordings have VARCLAN_ENABLE and never a VARCLAN, so
	// that this must come first is from memory of the client,
	// unconfirmed (as the Kotlin original notes).
	if !d.varsEnabled {
		d.varsEnabled = true
		msgs = append(msgs, Message{Name: "VARCLAN_ENABLE"})
	}
	w := &downWriter{}
	w.p2(id)
	w.p4(int32(value))
	msgs = append(msgs, Message{Name: "VARCLAN", Payload: w.buf})
	return msgs, true, nil
}
