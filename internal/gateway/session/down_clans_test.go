package session

import (
	"testing"

	"osrs-go-server/internal/protocol"
)

const clanTestKey = 1422

func handleClans(t *testing.T, d *DownClans, opcode byte, payload []byte) []Message {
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

// clanChannelFullPayload is TSPS's encodeClanChannelFull with users
// Ann (rank 126) and Bob (-1, a guest) on world 1, talk rank -1,
// kick rank 100.
func clanChannelFullPayload(clanType byte, updateNum int32) []byte {
	return cat(
		[]byte{clanType, 1}, be32(clanTestKey), be32(updateNum),
		[]byte("PWJ"), []byte{0, 0xff, 100}, be16(2),
		[]byte("Ann"), []byte{0, 126}, be16(1),
		[]byte("Bob"), []byte{0, 0xff}, be16(1),
	)
}

func clanChannelFullWant(clanType byte, updateNum int64, users ...[]byte) Message {
	payload := cat([]byte{clanType, 2}, be64(clanTestKey), be64(updateNum),
		[]byte("PWJ"), []byte{0, 1, 100, 0xff}, be16(len(users)))
	for _, user := range users {
		payload = cat(payload, user)
	}
	return Message{Name: "CLANCHANNEL_FULL", Payload: payload}
}

func clanUser(name string, rank byte, world int) []byte {
	return cat([]byte(name), []byte{0, rank}, be16(world))
}

func TestDownClansChannelFullAndLeave(t *testing.T) {
	d := NewDownClans()
	wantMsgs(t, handleClans(t, d, protocol.ServerClanChannelFull, clanChannelFullPayload(0, 5)),
		[]Message{clanChannelFullWant(0, 5, clanUser("Ann", 126, 1), clanUser("Bob", 0xff, 1))})

	// Leaving a channel of either type is the clan type alone.
	handleClans(t, d, protocol.ServerClanChannelFull, clanChannelFullPayload(0xff, 5))
	wantMsgs(t, handleClans(t, d, protocol.ServerClanChannelFull, []byte{0xff, 0}),
		[]Message{{Name: "CLANCHANNEL_FULL", Payload: []byte{0xff}}})
	if msgs := d.ResyncChannel(-1); msgs != nil {
		t.Errorf("resync after leave = %v, want nil", msgs)
	}
}

func TestDownClansChannelDeltasCountFromFull(t *testing.T) {
	d := NewDownClans()
	handleClans(t, d, protocol.ServerClanChannelFull, clanChannelFullPayload(0, 5))

	// TSPS numbers these 6 and 7; live sends the 5 from the full
	// update, then 6.
	add := cat([]byte{0}, be32(clanTestKey), be32(6), be16(1),
		[]byte{1}, []byte("Cat"), []byte{0, 0xff}, be16(1))
	wantMsgs(t, handleClans(t, d, protocol.ServerClanChannelDelta, add),
		[]Message{{Name: "CLANCHANNEL_DELTA", Payload: cat(
			[]byte{0}, be64(clanTestKey), be64(5),
			[]byte{1, 255}, []byte("Cat"), []byte{0}, be16(1), []byte{0xff}, be64(0))}})

	del := cat([]byte{0}, be32(clanTestKey), be32(7), be16(1), []byte{2}, be16(1))
	wantMsgs(t, handleClans(t, d, protocol.ServerClanChannelDelta, del),
		[]Message{{Name: "CLANCHANNEL_DELTA", Payload: cat(
			[]byte{0}, be64(clanTestKey), be64(6), []byte{3}, be16(1), []byte{0, 255})}})

	// A resync gets the channel as the deltas left it: Ann and Cat,
	// count 7, and the next delta follows on from it.
	wantMsgs(t, d.ResyncChannel(0),
		[]Message{clanChannelFullWant(0, 7, clanUser("Ann", 126, 1), clanUser("Cat", 0xff, 1))})
	del0 := cat([]byte{0}, be32(clanTestKey), be32(8), be16(1), []byte{2}, be16(0))
	msgs := handleClans(t, d, protocol.ServerClanChannelDelta, del0)
	wantMsgs(t, msgs, []Message{{Name: "CLANCHANNEL_DELTA", Payload: cat(
		[]byte{0}, be64(clanTestKey), be64(7), []byte{3}, be16(0), []byte{0, 255})}})

	// A fresh full update takes the count over.
	handleClans(t, d, protocol.ServerClanChannelFull, clanChannelFullPayload(0, 20))
	msgs = handleClans(t, d, protocol.ServerClanChannelDelta,
		cat([]byte{0}, be32(clanTestKey), be32(21), be16(1), []byte{2}, be16(0)))
	wantMsgs(t, msgs, []Message{{Name: "CLANCHANNEL_DELTA", Payload: cat(
		[]byte{0}, be64(clanTestKey), be64(20), []byte{3}, be16(0), []byte{0, 255})}})
}

func TestDownClansChannelDeltaDropped(t *testing.T) {
	d := NewDownClans()
	del := func(key int32) []byte {
		return cat([]byte{0}, be32(key), be32(1), be16(1), []byte{2}, be16(0))
	}
	// No channel yet, then a delta for a different key: both drop
	// as unhandled so the coordinator counts them.
	if msgs, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerClanChannelDelta, Payload: del(clanTestKey)}); handled || err != nil || len(msgs) != 0 {
		t.Errorf("delta before full: msgs=%v handled=%v err=%v", msgs, handled, err)
	}
	handleClans(t, d, protocol.ServerClanChannelFull, clanChannelFullPayload(0, 5))
	if msgs, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerClanChannelDelta, Payload: del(clanTestKey + 1)}); handled || err != nil || len(msgs) != 0 {
		t.Errorf("delta with wrong key: msgs=%v handled=%v err=%v", msgs, handled, err)
	}
	if msgs := d.ResyncChannel(-1); msgs != nil {
		t.Errorf("resync for unknown clan = %v, want nil", msgs)
	}
}

// clanSettingsFullPayload is TSPS's encodeClanSettingsFull: Ann
// (rank 126, muted, extra info 1599, joined rune day 7028), Eve
// banned, setting 8 = 8715.
func clanSettingsFullPayload(updateNum int32) []byte {
	return cat(
		[]byte{0, 1}, be32(updateNum), be32(27033842),
		[]byte("PWJ"), []byte{0, 1, 0xff, 100}, be16(0), be16(0xffff),
		be16(1), []byte("Ann"), []byte{0, 126, 1}, be32(1599), be16(7028),
		be16(1), []byte("Eve"), []byte{0},
		be16(1), be16(8), be32(8715),
	)
}

func clanSettingsFullWant(updateNum int32, members, values []byte, memberCount, valueCount int) Message {
	return Message{Name: "CLANSETTINGS_FULL", Payload: cat(
		[]byte{0, 6, 2}, be32(updateNum), be32(27033842), be16(memberCount), []byte{1},
		[]byte("PWJ"), []byte{0}, be32(0), []byte{1, 0xff, 100, 0, 0},
		members,
		[]byte("Eve"), []byte{0},
		be16(valueCount), values,
	)}
}

func clanMember(name string, rank byte, extraInfo int32, joinDay int, muted byte) []byte {
	return cat([]byte(name), []byte{0, rank}, be32(extraInfo), be16(joinDay), []byte{muted})
}

func TestDownClansSettingsFullAndLeave(t *testing.T) {
	d := NewDownClans()
	wantMsgs(t, handleClans(t, d, protocol.ServerClanSettingsFull, clanSettingsFullPayload(7868)),
		[]Message{clanSettingsFullWant(7868,
			clanMember("Ann", 126, 1599, 7028, 1),
			cat(be32(8), be32(8715)), 1, 1)})

	wantMsgs(t, handleClans(t, d, protocol.ServerClanSettingsFull, []byte{0, 0}),
		[]Message{{Name: "CLANSETTINGS_FULL", Payload: []byte{0}}})
	if msgs := d.ResyncSettings(0); msgs != nil {
		t.Errorf("resync after leave = %v, want nil", msgs)
	}
}

func TestDownClansSettingsDeltaAllKinds(t *testing.T) {
	d := NewDownClans()
	// A delta before any full update is dropped as unhandled.
	early := cat([]byte{0}, be32(1), be16(1), []byte{2}, be16(0))
	if msgs, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerClanSettingsDelta, Payload: early}); handled || err != nil || len(msgs) != 0 {
		t.Errorf("delta before full: msgs=%v handled=%v err=%v", msgs, handled, err)
	}

	handleClans(t, d, protocol.ServerClanSettingsFull, clanSettingsFullPayload(7868))
	// All six update kinds in one delta, as TSPS writes them.
	delta := cat([]byte{0}, be32(7869), be16(6),
		[]byte{1}, []byte("Cat"), []byte{0}, be16(8433),
		[]byte{2}, be16(3),
		[]byte{3}, be16(1), []byte{0xff},
		[]byte{4}, be16(1), []byte{1},
		[]byte{5}, be16(1), be32(1835), []byte{0, 12},
		[]byte{6}, be16(8), be32(8715),
	)
	wantMsgs(t, handleClans(t, d, protocol.ServerClanSettingsDelta, delta),
		[]Message{{Name: "CLANSETTINGS_DELTA", Payload: cat(
			[]byte{0}, be64(0), be32(7868),
			[]byte{13}, be64(-1), []byte{255}, []byte("Cat"), []byte{0}, be16(8433),
			[]byte{5}, be16(3),
			[]byte{2}, be16(1), []byte{0xff},
			[]byte{14}, be16(1), []byte{1},
			[]byte{7}, be16(1), be32(1835), []byte{0, 12},
			[]byte{8}, be32(8), be32(8715),
			[]byte{0},
		)}})

	// The next delta counts on from 7869.
	next := cat([]byte{0}, be32(7870), be16(1), []byte{2}, be16(0))
	wantMsgs(t, handleClans(t, d, protocol.ServerClanSettingsDelta, next),
		[]Message{{Name: "CLANSETTINGS_DELTA", Payload: cat(
			[]byte{0}, be64(0), be32(7869), []byte{5}, be16(0), []byte{0})}})

	// The kept state applied every update: Ann deleted, Cat left
	// with rank -1, muted, extra info bits 0-12 set to 1835.
	wantMsgs(t, d.ResyncSettings(0),
		[]Message{clanSettingsFullWant(7870,
			clanMember("Cat", 0xff, 1835, 8433, 1),
			cat(be32(8), be32(8715)), 1, 1)})
}

func TestDownClansSettingsResync(t *testing.T) {
	d := NewDownClans()
	handleClans(t, d, protocol.ServerClanSettingsFull, clanSettingsFullPayload(7868))
	delta := cat([]byte{0}, be32(7869), be16(4),
		[]byte{1}, []byte("Cat"), []byte{0}, be16(8433),
		[]byte{3}, be16(1), []byte{10},
		[]byte{5}, be16(0), be32(3), []byte{0, 1},
		[]byte{6}, be16(8), be32(9000),
	)
	handleClans(t, d, protocol.ServerClanSettingsDelta, delta)
	handleClans(t, d, protocol.ServerClanSettingsDelta,
		cat([]byte{0}, be32(7870), be16(1), []byte{4}, be16(1), []byte{1}))

	// Ann's extra info 1599 with bits 0-1 set to 3 is unchanged;
	// Cat has rank 10 and the mute from the second delta.
	wantMsgs(t, d.ResyncSettings(0),
		[]Message{clanSettingsFullWant(7870,
			cat(clanMember("Ann", 126, 1599, 7028, 1), clanMember("Cat", 10, 0, 8433, 1)),
			cat(be32(8), be32(9000)), 2, 1)})
	if msgs := d.ResyncSettings(-1); msgs != nil {
		t.Errorf("resync for unknown clan = %v, want nil", msgs)
	}
}

func TestDownClansSettingsAddToEmptyClanIsOwner(t *testing.T) {
	d := NewDownClans()
	empty := cat([]byte{0, 1}, be32(1), be32(100), []byte("PWJ"), []byte{0, 0, 0xff, 100},
		be16(0), be16(0xffff), be16(0), be16(0), be16(0))
	handleClans(t, d, protocol.ServerClanSettingsFull, empty)
	handleClans(t, d, protocol.ServerClanSettingsDelta,
		cat([]byte{0}, be32(2), be16(1), []byte{1}, []byte("Ann"), []byte{0}, be16(7028)))
	msgs := d.ResyncSettings(0)
	if len(msgs) != 1 {
		t.Fatalf("resync = %v, want one message", msgs)
	}
	// The member record sits after the fixed header; Ann's rank
	// byte follows her name.
	payload := msgs[0].Payload
	nameAt := len(payload) - len(cat([]byte("Ann"), []byte{0, 126}, be32(0), be16(7028), []byte{0}, be16(0)))
	if got := payload[nameAt+4]; got != 126 {
		t.Errorf("first member rank = %d, want 126 (owner)", got)
	}
}

func TestDownClansVarEnableOnce(t *testing.T) {
	d := NewDownClans()
	wantMsgs(t, handleClans(t, d, protocol.ServerClanVar, cat(be16(5), be32(1000))), []Message{
		{Name: "VARCLAN_ENABLE"},
		{Name: "VARCLAN", Payload: cat(be16(5), be32(1000))},
	})
	wantMsgs(t, handleClans(t, d, protocol.ServerClanVar, cat(be16(5), be32(2000))), []Message{
		{Name: "VARCLAN", Payload: cat(be16(5), be32(2000))},
	})
}

func TestDownClansUnhandledAndMalformed(t *testing.T) {
	d := NewDownClans()
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatMessage}); handled || err != nil {
		t.Errorf("other opcode: handled=%v err=%v, want false/nil", handled, err)
	}
	for _, opcode := range []byte{
		protocol.ServerClanSettingsFull, protocol.ServerClanSettingsDelta,
		protocol.ServerClanChannelFull, protocol.ServerClanChannelDelta, protocol.ServerClanVar,
	} {
		if _, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: []byte{0}}); !handled || err == nil {
			t.Errorf("opcode %d malformed: handled=%v err=%v, want true/error", opcode, handled, err)
		}
	}
}
