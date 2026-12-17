package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestEncodeContentData(t *testing.T) {
	packet := EncodeContentData("server", []ContentDataset{{Key: "hitpointsXpRate", Rows: []any{2.5}}})
	if packet[0] != ServerGamemodeData {
		t.Fatalf("opcode = %d", packet[0])
	}
	length := int(binary.BigEndian.Uint16(packet[1:3]))
	if length != len(packet)-3 {
		t.Fatalf("length prefix %d, payload %d", length, len(packet)-3)
	}
	payload := packet[3:]
	if payload[0] != 1 {
		t.Fatalf("version byte = %d", payload[0])
	}
	rawLength := binary.BigEndian.Uint32(payload[1:5])
	reader, err := zlib.NewReader(bytes.NewReader(payload[5:]))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if uint32(len(raw)) != rawLength {
		t.Fatalf("raw length %d, header %d", len(raw), rawLength)
	}
	want := `{"gamemodeId":"server","datasets":[{"key":"hitpointsXpRate","rows":[2.5]}]}`
	if string(raw) != want {
		t.Fatalf("json = %s, want %s", raw, want)
	}
}

func TestEncodePlayerOption(t *testing.T) {
	got := EncodePlayerOption(8, "Report", false)
	want := []byte{ServerPlayerOption, 9, 8, 0, 'R', 'e', 'p', 'o', 'r', 't', 0}
	if !bytes.Equal(got, want) {
		t.Fatalf("packet = %v, want %v", got, want)
	}
}
