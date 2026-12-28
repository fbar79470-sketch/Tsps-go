package session

import (
	"bytes"
	"testing"

	"osrs-go-server/internal/gateway/prot"
	"osrs-go-server/internal/protocol"
)

// TSPS payload builder for the world tests, mirroring the Kotlin
// test's TspsWriter.
type downWorldTestWriter struct{ buf []byte }

func (w *downWorldTestWriter) u8(v int) *downWorldTestWriter {
	w.buf = append(w.buf, byte(v))
	return w
}

func (w *downWorldTestWriter) u16(v int) *downWorldTestWriter {
	return w.u8(v >> 8).u8(v)
}

func (w *downWorldTestWriter) i32(v int) *downWorldTestWriter {
	return w.u16(v >> 16).u16(v)
}

func (w *downWorldTestWriter) str(s string) *downWorldTestWriter {
	w.buf = append(append(w.buf, s...), 0)
	return w
}

const (
	downWorldTestZoneX = 3222 >> 3 // Lumbridge
	downWorldTestZoneZ = 3218 >> 3
)

func downWorldTestNew(opts DownWorldOptions) *DownWorld {
	d := NewDownWorld(opts)
	d.Rebuild(downWorldTestZoneX, downWorldTestZoneZ, false)
	return d
}

func downWorldTestHandle(t *testing.T, d *DownWorld, opcode byte, w *downWorldTestWriter) []Message {
	t.Helper()
	msgs, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: w.buf})
	if err != nil {
		t.Fatalf("opcode %d: %v", opcode, err)
	}
	if !handled {
		t.Fatalf("opcode %d not handled", opcode)
	}
	downWorldTestCheckSizes(t, msgs)
	return msgs
}

func downWorldTestCheckSizes(t *testing.T, msgs []Message) {
	t.Helper()
	for _, msg := range msgs {
		row, ok := prot.GameServerProt.ByName(msg.Name)
		if !ok {
			t.Fatalf("message %s not in GameServerProt", msg.Name)
		}
		if row.Size >= 0 && len(msg.Payload) != row.Size {
			t.Fatalf("%s payload %d bytes, prot size %d", msg.Name, len(msg.Payload), row.Size)
		}
	}
}

func downWorldTestWant(t *testing.T, msgs []Message, want []Message) {
	t.Helper()
	downWorldTestCheckSizes(t, msgs)
	if len(msgs) != len(want) {
		t.Fatalf("got %d messages %v, want %d %v", len(msgs), msgs, len(want), want)
	}
	for i := range want {
		if msgs[i].Name != want[i].Name || !bytes.Equal(msgs[i].Payload, want[i].Payload) {
			t.Fatalf("message %d = %s %v, want %s %v", i, msgs[i].Name, msgs[i].Payload, want[i].Name, want[i].Payload)
		}
	}
}

func TestDownWorldLocZoneEnclosed(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	// Loc change waits for the end of the tick.
	msgs := downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(0).u8(1))
	if len(msgs) != 0 {
		t.Fatalf("loc change sent immediately: %v", msgs)
	}
	downWorldTestWant(t, d.FlushZones(), []Message{
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{208, 208, 128, 15, 6, 7, 30, 255, 0, 97}},
	})
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("second flush sent %v", msgs)
	}

	// Explicit op flags ride along; a loc del in another zone is
	// its own enclosed packet, in first-seen order.
	downWorldTestHandle(t, d, protocol.ServerLocDel,
		new(downWorldTestWriter).u16(3230).u16(3218).u8(0).u8(40))
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(0).u8(1).u8(0x15))
	downWorldTestWant(t, d.FlushZones(), []Message{
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{208, 200, 128, 9, 30, 216}},
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{208, 208, 128, 15, 6, 7, 30, 255, 0, 107}},
	})

	// Out of scene: queued nowhere, nothing to flush.
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(1000).u16(1000).u8(0).u8(0))
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("out-of-scene loc flushed: %v", msgs)
	}
}

func TestDownWorldReplayedRebuildResetsChangedZones(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(1).u8(40))
	downWorldTestHandle(t, d, protocol.ServerLocDel,
		new(downWorldTestWriter).u16(3230).u16(3218).u8(0).u8(40))
	d.FlushZones()

	downWorldTestWant(t, d.Rebuild(downWorldTestZoneX, downWorldTestZoneZ, true), []Message{
		{Name: "UPDATE_ZONE_FULL_FOLLOWS", Payload: []byte{80, 255, 176}},
		{Name: "UPDATE_ZONE_FULL_FOLLOWS", Payload: []byte{72, 0, 176}},
	})
	// Reset once: the next replay only resets what was sent since.
	if msgs := d.Rebuild(downWorldTestZoneX, downWorldTestZoneZ, true); len(msgs) != 0 {
		t.Fatalf("second replay reset %v", msgs)
	}

	// A plain rebuild resets nothing, and zones the new scene
	// drops are forgotten.
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(0).u8(40))
	d.FlushZones()
	if msgs := d.Rebuild(downWorldTestZoneX+1, downWorldTestZoneZ, false); len(msgs) != 0 {
		t.Fatalf("plain rebuild sent %v", msgs)
	}
	d.Rebuild(downWorldTestZoneX+40, downWorldTestZoneZ, false)
	if msgs := d.Rebuild(downWorldTestZoneX, downWorldTestZoneZ, true); len(msgs) != 0 {
		t.Fatalf("dropped zone reset on return: %v", msgs)
	}

	// Loc changes a rebuild dropped before they went out need no
	// reset.
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(1).u8(40))
	d.Rebuild(downWorldTestZoneX, downWorldTestZoneZ, true)
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("dropped pending flushed: %v", msgs)
	}
}

func TestDownWorldDeckZones(t *testing.T) {
	deck := DownWorldDeck{WorldID: 1, BaseX: 1200 << 3, BaseZ: 1200 << 3}
	d := downWorldTestNew(DownWorldOptions{
		DeckAt: func(x, z int) (DownWorldDeck, bool) {
			if x >= deck.BaseX && x < deck.BaseX+8 && z >= deck.BaseZ && z < deck.BaseZ+8 {
				return deck, true
			}
			return DownWorldDeck{}, false
		},
	})
	downWorldTestHandle(t, d, protocol.ServerLocAddChange,
		new(downWorldTestWriter).u16(1543).u16(deck.BaseX+3).u16(deck.BaseZ+5).u8(1).u8(40))
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("deck loc in main zones: %v", msgs)
	}
	downWorldTestWant(t, d.FlushDeck(1), []Message{
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{0, 0, 127, 15, 6, 7, 75, 216, 0, 97}},
	})

	// A deck loc's animation goes to the boat's world enclosed; a
	// root one straight out as LOC_ANIM_SPECIFIC.
	downWorldTestHandle(t, d, protocol.ServerLocAnim,
		new(downWorldTestWriter).u16(1543).u16(deck.BaseX+3).u16(deck.BaseZ+5).u8(1).u8(40).u16(9105))
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("deck loc anim in main zones: %v", msgs)
	}
	downWorldTestWant(t, d.FlushDeck(1), []Message{
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{0, 0, 127, 3, 181, 88, 35, 145}},
	})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerLocAnim,
			new(downWorldTestWriter).u16(1543).u16(3222).u16(3218).u8(0).u8(0).u16(9105)),
		[]Message{{Name: "LOC_ANIM_SPECIFIC", Payload: []byte{35, 17, 128, 48, 48, 98}}})

	// DropDeck discards what is queued.
	downWorldTestHandle(t, d, protocol.ServerLocDel,
		new(downWorldTestWriter).u16(deck.BaseX+3).u16(deck.BaseZ+5).u8(1).u8(40))
	d.DropDeck(1)
	if msgs := d.FlushDeck(1); len(msgs) != 0 {
		t.Fatalf("dropped deck flushed: %v", msgs)
	}
}

func TestDownWorldSpotAnimAndDrops(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerSpotAnim,
			new(downWorldTestWriter).u16(100).u8(2).u16(3222).u16(3218).u8(0).u8(10).u16(20)),
		[]Message{{Name: "MAP_ANIM_SPECIFIC", Payload: []byte{0, 100, 118, 0, 20, 98, 48, 48}}})
	// Non-tile target and LOC_MERGE are counted drops.
	if msgs := downWorldTestHandle(t, d, protocol.ServerSpotAnim,
		new(downWorldTestWriter).u16(100).u8(1)); len(msgs) != 0 {
		t.Fatalf("non-tile spot anim sent %v", msgs)
	}
	if msgs := downWorldTestHandle(t, d, protocol.ServerLocMerge,
		new(downWorldTestWriter).i32(0).i32(0).i32(0).i32(0).u16(0)); len(msgs) != 0 {
		t.Fatalf("loc merge sent %v", msgs)
	}
	stats := d.Stats()
	if stats.Dropped[protocol.ServerSpotAnim] != 1 || stats.Dropped[protocol.ServerLocMerge] != 1 {
		t.Fatalf("drops = %v", stats.Dropped)
	}
}

func TestDownWorldSoundsAndMusic(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	// Positioned: enclosed SOUND_AREA at flush. Unpositioned:
	// immediate SYNTH_SOUND.
	downWorldTestHandle(t, d, protocol.ServerSound,
		new(downWorldTestWriter).u16(2739).u8(1).u16(3222).u16(3218).u8(0).u8(1).u16(300).u8(5).u8(0))
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerSound,
			new(downWorldTestWriter).u16(2739).u8(0).u8(1).u16(0).u8(0).u8(0)),
		[]Message{{Name: "SYNTH_SOUND", Payload: []byte{10, 179, 1, 0, 0}}})
	// Delay is capped at 255 in the area form: 128-255 wraps to 129.
	downWorldTestWant(t, d.FlushZones(), []Message{
		{Name: "UPDATE_ZONE_PARTIAL_ENCLOSED", Payload: []byte{208, 208, 128, 0, 133, 98, 129, 128, 129, 179, 10}},
	})

	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerPlayJingle, new(downWorldTestWriter).u16(123).u8(0).u16(0)),
		[]Message{{Name: "MIDI_JINGLE", Payload: []byte{0, 123, 0, 0, 0}}})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerPlaySong,
			new(downWorldTestWriter).u16(1).u16(2).u16(3).u16(4).u16(5)),
		[]Message{{Name: "MIDI_SONG_V2", Payload: []byte{0, 133, 130, 0, 0, 129, 0, 131, 4, 0}}})
}

func TestDownWorldProjectiles(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	w := new(downWorldTestWriter).u16(1).
		u16(91).u16(3222).u16(3218).u8(0).u16(172).
		u16(3225).u16(3218).u8(0).u16(124).
		u8(16).u16(64).u16(51).u16(75).u8(1).u16(7).u8(2).u16(42)
	downWorldTestWant(t, downWorldTestHandle(t, d, protocol.ServerProjectiles, w), []Message{
		{Name: "PROJANIM_SPECIFIC_V4", Payload: []byte{
			0, 203, 248, 255, 255, 91, 0, 0, 124, 43, 0, 0, 0, 51, 172, 0,
			3, 38, 76, 146, 0, 64, 112, 3, 37, 140, 146,
		}},
	})
	// No actor lock either end.
	w = new(downWorldTestWriter).u16(1).
		u16(91).u16(3222).u16(3218).u8(0).u16(172).
		u16(3225).u16(3218).u8(0).u16(124).
		u8(16).u16(64).u16(51).u16(75).u8(0).u16(0).u8(0).u16(0)
	msgs := downWorldTestHandle(t, d, protocol.ServerProjectiles, w)
	if !bytes.Equal(msgs[0].Payload[2:5], []byte{0, 0, 0}) || !bytes.Equal(msgs[0].Payload[9:12], []byte{0, 0, 0}) {
		t.Fatalf("unlocked actors encoded %v", msgs[0].Payload)
	}
}

func TestDownWorldHintArrow(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{
		BoatWorld: func(index int) (int, bool) {
			if index == 3000 {
				return 1, true
			}
			return 0, false
		},
	})
	cases := []struct {
		w    *downWorldTestWriter
		want []byte
	}{
		{new(downWorldTestWriter).u8(1).u16(42).u16(0).u8(0).u8(0), []byte{1, 0, 42, 0, 0, 0}},
		{new(downWorldTestWriter).u8(2).u16(3222).u16(3218).u8(100).u8(3 << 2), []byte{3, 12, 150, 12, 146, 100}},
		{new(downWorldTestWriter).u8(3).u16(7).u16(0).u8(0).u8(0), []byte{10, 0, 7, 0, 0, 0}},
		{new(downWorldTestWriter).u8(4).u16(3000).u16(0).u8(50).u8(0), []byte{11, 0, 1, 0, 0, 50}},
		{new(downWorldTestWriter).u8(4).u16(3999).u16(0).u8(50).u8(0), make([]byte, 6)},
		{new(downWorldTestWriter).u8(0).u16(0).u16(0).u8(0).u8(0), make([]byte, 6)},
	}
	for i, tc := range cases {
		msgs := downWorldTestHandle(t, d, protocol.ServerHintArrow, tc.w)
		if len(msgs) != 1 || msgs[0].Name != "HINT_ARROW" || !bytes.Equal(msgs[0].Payload, tc.want) {
			t.Fatalf("case %d = %v, want HINT_ARROW %v", i, msgs, tc.want)
		}
	}
}

func TestDownWorldInteractionModesAndMisc(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{
		BoatWorld: func(index int) (int, bool) {
			if index == 3000 {
				return 1, true
			}
			return 0, false
		},
	})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerSetInteractionMode, new(downWorldTestWriter).u16(3000).u8(1).u8(1)),
		[]Message{{Name: "SET_INTERACTION_MODE", Payload: []byte{0, 1, 1, 1}}})
	// -2 is the client's own world, passed through.
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerSetInteractionMode, new(downWorldTestWriter).u16(0xfffe).u8(2).u8(1)),
		[]Message{{Name: "SET_INTERACTION_MODE", Payload: []byte{255, 254, 2, 1}}})
	// An unknown boat is dropped, both ways.
	if msgs := downWorldTestHandle(t, d, protocol.ServerSetInteractionMode,
		new(downWorldTestWriter).u16(3999).u8(1).u8(1)); len(msgs) != 0 {
		t.Fatalf("unknown boat interaction sent %v", msgs)
	}
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerResetInteractionMode, new(downWorldTestWriter).u16(3000)),
		[]Message{{Name: "RESET_INTERACTION_MODE", Payload: []byte{0, 1}}})
	if msgs := downWorldTestHandle(t, d, protocol.ServerResetInteractionMode,
		new(downWorldTestWriter).u16(3999)); len(msgs) != 0 {
		t.Fatalf("unknown boat reset sent %v", msgs)
	}
	if got := d.Stats().Dropped; got[protocol.ServerSetInteractionMode] != 1 || got[protocol.ServerResetInteractionMode] != 1 {
		t.Fatalf("drops = %v", got)
	}

	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerHideNpcOps, new(downWorldTestWriter).u8(1)),
		[]Message{{Name: "HIDENPCOPS", Payload: []byte{1}}})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerHideObjOps, new(downWorldTestWriter).u8(0)),
		[]Message{{Name: "HIDEOBJOPS", Payload: []byte{0}}})
	// 360000 centis = 6000 ticks.
	downWorldTestWant(t,
		downWorldTestHandle(t, d, protocol.ServerSystemUpdate, new(downWorldTestWriter).i32(360000)),
		[]Message{{Name: "UPDATE_REBOOT_TIMER_V2", Payload: []byte{0, 23, 112}}})
	downWorldTestWant(t,
		downWorldTestHandle(t, d, downWorldOpcodeURLOpen, new(downWorldTestWriter).str("https://rsps.app")),
		[]Message{{Name: "URL_OPEN", Payload: append([]byte("https://rsps.app"), 0)}})
}

func TestDownWorldCamera(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{
		BoatWorld: func(index int) (int, bool) {
			if index == 3000 {
				return 1, true
			}
			return 0, false
		},
	})
	cases := []struct {
		w    *downWorldTestWriter
		want Message
	}{
		{new(downWorldTestWriter).u8(0), Message{Name: "CAM_RESET"}},
		// Plain animated move: gentle rates 2/10.
		{new(downWorldTestWriter).u8(1).u16(3222).u16(3218).u16(400).u8(1),
			Message{Name: "CAM_MOVETO_V3", Payload: []byte{144, 1, 146, 12, 246, 128, 22, 12, 126}}},
		// Instant look-at: rates 100/100.
		{new(downWorldTestWriter).u8(2).u16(3222).u16(3218).u16(400).u8(0),
			Message{Name: "CAM_LOOKAT_V3", Payload: []byte{12, 146, 228, 1, 16, 0, 22, 12, 28}}},
		// Captured move with explicit rates and relative height.
		{new(downWorldTestWriter).u8(4).u16(3222).u16(3218).u16(400).u8(3).u8(4).u8(1),
			Message{Name: "CAM_MOVETO_V3", Payload: []byte{144, 1, 146, 12, 252, 129, 22, 12, 125}}},
		// Timed move, easing index 2 = ease out cubic (id 8).
		{new(downWorldTestWriter).u8(8).u16(3222).u16(3218).u16(400).u16(60).u8(2).u8(0),
			Message{Name: "CAM_MOVETO_CYCLES_V3", Payload: []byte{0, 248, 128, 22, 12, 1, 144, 188, 0, 12, 146}}},
		// Timed look-at, relative, easing index 0 = linear.
		{new(downWorldTestWriter).u8(9).u16(3222).u16(3218).u16(400).u16(60).u8(0).u8(1),
			Message{Name: "CAM_LOOKAT_CYCLES", Payload: []byte{1, 1, 144, 60, 0, 12, 22, 12, 146, 128}}},
		{new(downWorldTestWriter).u8(3).u8(1).u16(300).u16(2).u16(3),
			Message{Name: "CAM_SHAKE", Payload: []byte{1, 255, 2, 3}}},
		{new(downWorldTestWriter).u8(6).u8(1),
			Message{Name: "CAM_UNLOCK", Payload: []byte{129}}},
		{new(downWorldTestWriter).u8(14).i32(61359),
			Message{Name: "CAM_SKYBOX", Payload: []byte{0, 0, 175, 239}}},
		{new(downWorldTestWriter).u8(14).i32(-1),
			Message{Name: "CAM_SKYBOX", Payload: []byte{255, 255, 255, 255}}},
		// Rotate by pitch/yaw: yaw goes on the wire first.
		{new(downWorldTestWriter).u8(10).u16(100).u16(200).u16(50).u8(0),
			Message{Name: "CAM_ROTATEBY", Payload: []byte{0, 200, 0, 100, 0, 50, 0}}},
		// Coordinate rotation, easing index 3 = ease out sine (id 2).
		{new(downWorldTestWriter).u8(13).u16(3356).u16(2208).u16(1023).u16(150).u8(3).u8(0),
			Message{Name: "CAM_ROTATETO_COORDINATE_V3", Payload: []byte{156, 13, 126, 160, 8, 0, 255, 3, 22, 0, 0}}},
		{new(downWorldTestWriter).u8(11).u16(3200).u16(3200).u16(3222).u16(3218).u16(400).u16(60).u8(0).u8(2),
			Message{Name: "CAM_MOVETO_ARC_V3", Payload: []byte{12, 0, 188, 0, 144, 1, 12, 22, 128, 1, 146, 12, 12, 128, 0}}},
		{new(downWorldTestWriter).u8(12).u8(0).u16(3222).u16(3218).u8(1),
			Message{Name: "CAM_TARGET_V4", Payload: []byte{19, 37, 140, 146, 131}}},
		{new(downWorldTestWriter).u8(12).u8(1).u16(7),
			Message{Name: "CAM_TARGET_V4", Payload: []byte{0, 0, 0, 7, 128}}},
		{new(downWorldTestWriter).u8(12).u8(2).u16(42),
			Message{Name: "CAM_TARGET_V4", Payload: []byte{0, 0, 0, 42, 129}}},
		{new(downWorldTestWriter).u8(12).u8(3).u16(3000),
			Message{Name: "CAM_TARGET_V4", Payload: []byte{0, 0, 0, 1, 130}}},
	}
	for i, tc := range cases {
		msgs := downWorldTestHandle(t, d, protocol.ServerCameraControl, tc.w)
		if len(msgs) != 1 || msgs[0].Name != tc.want.Name || !bytes.Equal(msgs[0].Payload, tc.want.Payload) {
			t.Fatalf("case %d = %v, want %s %v", i, msgs, tc.want.Name, tc.want.Payload)
		}
	}
	// Unknown boat target and unknown sub-type are counted drops.
	if msgs := downWorldTestHandle(t, d, protocol.ServerCameraControl,
		new(downWorldTestWriter).u8(12).u8(3).u16(3999)); len(msgs) != 0 {
		t.Fatalf("unknown boat camera target sent %v", msgs)
	}
	if msgs := downWorldTestHandle(t, d, protocol.ServerCameraControl,
		new(downWorldTestWriter).u8(99)); len(msgs) != 0 {
		t.Fatalf("unknown camera sub-type sent %v", msgs)
	}
	if got := d.Stats().Dropped[protocol.ServerCameraControl]; got != 2 {
		t.Fatalf("camera drops = %d, want 2", got)
	}
}

func TestDownWorldMalformedAndUnhandled(t *testing.T) {
	d := downWorldTestNew(DownWorldOptions{})
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerChatMessage}); handled || err != nil {
		t.Fatalf("chat: handled=%v err=%v", handled, err)
	}
	// Truncated owned packets error and queue nothing.
	for _, opcode := range []byte{
		protocol.ServerLocAddChange, protocol.ServerLocDel, protocol.ServerLocAnim,
		protocol.ServerSpotAnim, protocol.ServerSound, protocol.ServerPlaySong,
		protocol.ServerHintArrow, protocol.ServerCameraControl, protocol.ServerProjectiles,
		downWorldOpcodeURLOpen,
	} {
		if _, handled, err := d.Handle(protocol.Packet{Opcode: opcode, Payload: []byte{1}}); !handled || err == nil {
			t.Fatalf("opcode %d truncated: handled=%v err=%v", opcode, handled, err)
		}
	}
	if msgs := d.FlushZones(); len(msgs) != 0 {
		t.Fatalf("malformed packets queued %v", msgs)
	}
	// Out-of-range easing index errors instead of panicking.
	w := new(downWorldTestWriter).u8(8).u16(3222).u16(3218).u16(400).u16(60).u8(9).u8(0)
	if _, handled, err := d.Handle(protocol.Packet{Opcode: protocol.ServerCameraControl, Payload: w.buf}); !handled || err == nil {
		t.Fatalf("bad easing: handled=%v err=%v", handled, err)
	}
	// Nil hooks fail closed: a boat hint resets, a boat
	// interaction mode drops.
	bare := downWorldTestNew(DownWorldOptions{})
	downWorldTestWant(t,
		downWorldTestHandle(t, bare, protocol.ServerHintArrow,
			new(downWorldTestWriter).u8(4).u16(3000).u16(0).u8(0).u8(0)),
		[]Message{{Name: "HINT_ARROW", Payload: make([]byte, 6)}})
	if msgs := downWorldTestHandle(t, bare, protocol.ServerSetInteractionMode,
		new(downWorldTestWriter).u16(3000).u8(1).u8(1)); len(msgs) != 0 {
		t.Fatalf("nil-hook boat interaction sent %v", msgs)
	}
}
