package protocol

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
)

// ContentDataset is one {key, rows} dataset of a content-data
// send (encodeContentData, ClientProtocol.ts:1070-1081).
type ContentDataset struct {
	Key  string `json:"key"`
	Rows []any  `json:"rows"`
}

// EncodeContentData encodes a GAMEMODE_DATA packet (opcode
// 210, var-short): payload byte 1, the uncompressed JSON
// length as u32 BE, then the zlib-deflated JSON
// {gamemodeId: source, datasets} (encodeContentData,
// ClientProtocol.ts:1070-1081; Node deflateSync is zlib).
// Rows marshal as JSON values; a nil Rows marshals as null,
// as an absent TS rows would not occur. It panics only if
// the framed payload exceeds the var-short limit, mirroring
// the TS encodeServerPacket throw.
func EncodeContentData(source string, datasets []ContentDataset) []byte {
	body, err := json.Marshal(struct {
		GamemodeID string           `json:"gamemodeId"`
		Datasets   []ContentDataset `json:"datasets"`
	}{source, datasets})
	if err != nil {
		panic(err)
	}
	var compressed bytes.Buffer
	writer := zlib.NewWriter(&compressed)
	if _, err := writer.Write(body); err != nil {
		panic(err)
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}
	payload := make([]byte, 5, 5+compressed.Len())
	payload[0] = 1
	binary.BigEndian.PutUint32(payload[1:], uint32(len(body)))
	payload = append(payload, compressed.Bytes()...)
	return mustEncode(ServerGamemodeData, payload)
}

// EncodePlayerOption encodes a PLAYER_OPTION packet (opcode
// 88, var-byte): slot, priority byte, NUL-terminated option
// (encodePlayerOption, ClientProtocol.ts:3789-3791).
func EncodePlayerOption(slot int, option string, priority bool) []byte {
	payload := []byte{byte(slot & 0xff), 0}
	if priority {
		payload[1] = 1
	}
	payload = append(payload, option...)
	payload = append(payload, 0)
	return mustEncode(ServerPlayerOption, payload)
}
