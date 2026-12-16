package protocol

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// Plugin messages (decodePluginMessagePayload / encodePluginMessage,
// ClientProtocol.ts:1035-1051): a JSON {"channel","data"} object,
// channel matching ^[a-z][a-z0-9:-]{0,63}$, data a non-array object,
// at most 16384 bytes.
const MaxPluginMessageBytes = 16384

var pluginChannelPattern = regexp.MustCompile(`^[a-z][a-z0-9:-]{0,63}$`)

// DecodePluginMessagePayload ports decodePluginMessagePayload.
func DecodePluginMessagePayload(payload []byte) (string, map[string]any, error) {
	if len(payload) > MaxPluginMessageBytes {
		return "", nil, fmt.Errorf("protocol: plugin message is too large")
	}
	var value struct {
		Channel string         `json:"channel"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return "", nil, err
	}
	if !pluginChannelPattern.MatchString(value.Channel) || value.Data == nil {
		return "", nil, fmt.Errorf("protocol: invalid plugin message")
	}
	return value.Channel, value.Data, nil
}

// EncodePluginMessage ports encodePluginMessage.
func EncodePluginMessage(channel string, data map[string]any) ([]byte, error) {
	payload, err := json.Marshal(map[string]any{"channel": channel, "data": data})
	if err != nil {
		return nil, err
	}
	if _, _, err := DecodePluginMessagePayload(payload); err != nil {
		return nil, err
	}
	return EncodePacket(ServerPluginMessage, payload)
}
