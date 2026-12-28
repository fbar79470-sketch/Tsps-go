package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

// upReaderTestDecoder is a fake ISAAC decoder: every opcode is
// masked with the same byte, as login.Session masks with the low
// byte of each decoder word.
type upReaderTestDecoder struct{ mask byte }

func (d upReaderTestDecoder) DecodeOpcode(wire byte) byte { return wire - d.mask }

type upReaderTestPacket struct {
	name    string
	payload []byte
}

func upReaderTestCollect() (*[]upReaderTestPacket, UpHandler) {
	var got []upReaderTestPacket
	return &got, func(name string, payload []byte) error {
		got = append(got, upReaderTestPacket{name, append([]byte(nil), payload...)})
		return nil
	}
}

func TestUpReaderFraming(t *testing.T) {
	// SET_HEADING (opcode 90, fixed 1), MOVE_GAMECLICK (55,
	// var-byte), IF_SCRIPT_TRIGGER (14, var-short), CLOSE_MODAL
	// (103, fixed 0), all masked with 0x40. Length prefixes and
	// payloads are plain.
	const mask = 0x40
	wire := []byte{
		90 + mask, 0x03,
		55 + mask, 5, 0xff, 0x0c, 0x12, 0x0d, 0x2c,
		14 + mask, 0x00, 0x03, 0xaa, 0xbb, 0xcc,
		103 + mask,
	}
	got, handler := upReaderTestCollect()
	r := NewUpReader(bytes.NewReader(wire), upReaderTestDecoder{mask}, handler)
	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := []upReaderTestPacket{
		{"SET_HEADING", []byte{0x03}},
		{"MOVE_GAMECLICK", []byte{0xff, 0x0c, 0x12, 0x0d, 0x2c}},
		{"IF_SCRIPT_TRIGGER", []byte{0xaa, 0xbb, 0xcc}},
		{"CLOSE_MODAL", []byte{}},
	}
	if len(*got) != len(want) {
		t.Fatalf("got %d packets %v, want %d", len(*got), *got, len(want))
	}
	for i := range want {
		if (*got)[i].name != want[i].name || !bytes.Equal((*got)[i].payload, want[i].payload) {
			t.Errorf("packet %d = %s % x, want %s % x", i, (*got)[i].name, (*got)[i].payload, want[i].name, want[i].payload)
		}
	}
	if r.Read() != len(want) {
		t.Errorf("Read = %d, want %d", r.Read(), len(want))
	}
	if len(r.Dropped()) != 0 {
		t.Errorf("Dropped = %v, want empty", r.Dropped())
	}
}

func TestUpReaderUnknownOpcodeCountedAndErrors(t *testing.T) {
	// Opcode 200 has no GameClientProt row (rows run 0-109 with
	// gaps); 5 is also unused. The stream cannot be reframed, so
	// the packet is counted and the read fails.
	got, handler := upReaderTestCollect()
	r := NewUpReader(bytes.NewReader([]byte{200, 1, 2, 3}), nil, handler)
	err := r.ReadOne()
	if !errors.Is(err, ErrUpUnknownOpcode) {
		t.Fatalf("ReadOne error = %v, want ErrUpUnknownOpcode", err)
	}
	if len(*got) != 0 {
		t.Errorf("handler got %v, want nothing", *got)
	}
	if dropped := r.Dropped(); dropped[200] != 1 || len(dropped) != 1 {
		t.Errorf("Dropped = %v, want {200:1}", dropped)
	}
	// Run surfaces the same error instead of treating it as EOF.
	r = NewUpReader(bytes.NewReader([]byte{5}), nil, handler)
	if err := r.Run(context.Background()); !errors.Is(err, ErrUpUnknownOpcode) {
		t.Errorf("Run error = %v, want ErrUpUnknownOpcode", err)
	}
}

func TestUpReaderTruncated(t *testing.T) {
	_, handler := upReaderTestCollect()
	cases := map[string][]byte{
		"fixed payload short":     {90},          // SET_HEADING wants 1 payload byte
		"var-byte length short":   {55},          // MOVE_GAMECLICK, no length byte
		"var-byte payload short":  {55, 5, 1, 2}, // declares 5, sends 2
		"var-short length short":  {14, 0x01},    // IF_SCRIPT_TRIGGER, half a length
		"var-short payload short": {14, 0x00, 0x03, 1},
	}
	for name, wire := range cases {
		r := NewUpReader(bytes.NewReader(wire), nil, handler)
		if err := r.ReadOne(); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("%s: error = %v, want ErrUnexpectedEOF", name, err)
		}
	}
	// A clean end between packets is io.EOF from ReadOne and nil
	// from Run.
	r := NewUpReader(bytes.NewReader(nil), nil, handler)
	if err := r.ReadOne(); !errors.Is(err, io.EOF) {
		t.Errorf("empty ReadOne error = %v, want io.EOF", err)
	}
	r = NewUpReader(bytes.NewReader(nil), nil, handler)
	if err := r.Run(context.Background()); err != nil {
		t.Errorf("empty Run error = %v, want nil", err)
	}
}

func TestUpReaderHandlerErrorAndContext(t *testing.T) {
	boom := errors.New("boom")
	r := NewUpReader(bytes.NewReader([]byte{90, 1, 90, 2}), nil,
		func(string, []byte) error { return boom })
	if err := r.Run(context.Background()); !errors.Is(err, boom) {
		t.Errorf("Run error = %v, want handler error", err)
	}
	if r.Read() != 1 {
		t.Errorf("Read = %d, want 1 (the rejected packet)", r.Read())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r = NewUpReader(bytes.NewReader([]byte{90, 1}), nil, nil)
	if err := r.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Run error = %v, want context.Canceled", err)
	}
	// Nil decoder and nil handler: packets frame and drop.
	r = NewUpReader(bytes.NewReader([]byte{90, 1}), nil, nil)
	if err := r.Run(context.Background()); err != nil {
		t.Errorf("nil handler Run error = %v, want nil", err)
	}
	if r.Read() != 1 {
		t.Errorf("Read = %d, want 1", r.Read())
	}
}

func TestFrameTsps(t *testing.T) {
	cases := []struct {
		opcode  byte
		payload []byte
		want    []byte
	}{
		{16, []byte{1, 2, 3, 4, 5, 6, 7}, []byte{16, 1, 2, 3, 4, 5, 6, 7}}, // native fixed
		{214, []byte{3}, []byte{214, 3}},                                   // native fixed 1
		{203, nil, []byte{203}},                                            // high-level fixed 0 (LOGOUT)
		{190, []byte{0, 'h', 'i', 0}, []byte{190, 4, 0, 'h', 'i', 0}},      // high-level var-byte (CHAT)
		{30, []byte{1, 2, 3}, []byte{30, 0, 3, 1, 2, 3}},                   // native var-short
		{204, []byte{1}, []byte{204, 0, 1, 1}},                             // high-level var-short (LOGIN)
	}
	for _, tc := range cases {
		got, err := frameTsps(tc.opcode, tc.payload)
		if err != nil {
			t.Errorf("frameTsps(%d): %v", tc.opcode, err)
		} else if !bytes.Equal(got, tc.want) {
			t.Errorf("frameTsps(%d, % x) = % x, want % x", tc.opcode, tc.payload, got, tc.want)
		}
	}
	bad := []struct {
		opcode  byte
		payload []byte
	}{
		{99, nil},                 // unknown opcode
		{16, []byte{1, 2, 3}},     // fixed size mismatch
		{190, make([]byte, 256)},  // var-byte overflow
		{30, make([]byte, 65536)}, // var-short overflow
	}
	for _, tc := range bad {
		if _, err := frameTsps(tc.opcode, tc.payload); err == nil {
			t.Errorf("frameTsps(%d, %d bytes) succeeded, want error", tc.opcode, len(tc.payload))
		}
	}
}

// End to end: a masked MOVE_GAMECLICK and SET_HEADING off the
// wire become framed TSPS packets through UpClicks.
func TestUpReaderIntoClicks(t *testing.T) {
	const mask = 0x40
	wire := []byte{
		55 + mask, 5, 0xff, 0x0c, 0x12, 0x0d, 0x2c, // move x=3090 z=3500 ctrl
		90 + mask, 3, // heading 3
	}
	var packets [][]byte
	clicks := NewUpClicks(UpClickOptions{
		SendTsps: func(p []byte) { packets = append(packets, p) },
	})
	r := NewUpReader(bytes.NewReader(wire), upReaderTestDecoder{mask},
		func(name string, payload []byte) error {
			_, err := clicks.Handle(name, payload)
			return err
		})
	if err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := [][]byte{
		{16, 0x0d, 0x2c, 0xff, 0x0c, 0x92, 0x80, 0x00},
		{214, 3},
	}
	if len(packets) != len(want) {
		t.Fatalf("packets % x, want % x", packets, want)
	}
	for i := range want {
		if !bytes.Equal(packets[i], want[i]) {
			t.Errorf("packet %d = % x, want % x", i, packets[i], want[i])
		}
	}
}
