package bridge

import (
	"encoding/binary"
	"fmt"

	"osrs-go-server/internal/protocol"
)

// Client packet builders and server packet decoders for the login
// exchange, transcribed from the Kotlin gateway's TspsClientPacket
// (gateway/tsps/TspsCodec.kt) and TspsLoginResult/TspsHandshake
// (gateway/down/Login.kt) against the Go server's own shapes
// (protocol.DecodeLogin, protocol.DecodeHandshake,
// protocol.EncodeLoginResponse, protocol.EncodeHandshake). Strings
// are latin1, NUL-terminated, as everywhere in the TSPS protocol.

// encodeLogin builds the LOGIN packet: username, password, revision
// int32, flags byte, framed var-short (client opcode 204).
func encodeLogin(username, password string, revision int32, flags byte) []byte {
	payload := make([]byte, 0, len(username)+len(password)+7)
	payload = appendLatin1(payload, username)
	payload = appendLatin1(payload, password)
	var fixed [5]byte
	binary.BigEndian.PutUint32(fixed[0:4], uint32(revision))
	fixed[4] = flags
	payload = append(payload, fixed[:]...)
	return frameVarShort(protocol.ClientLogin, payload)
}

// encodeHandshake builds the native HANDSHAKE packet: username, a zero
// appearance flag (the server sends the appearance), client type 0
// (desktop), and the native-client capability bit, framed var-byte
// (client opcode 202).
func encodeHandshake(username string) []byte {
	payload := appendLatin1(nil, username)
	payload = append(payload, 0, 0, protocol.HandshakeCapabilityNativeClient)
	return frameVarByte(protocol.ClientHandshake, payload)
}

func appendLatin1(dst []byte, s string) []byte {
	for _, r := range s {
		dst = append(dst, byte(r))
	}
	return append(dst, 0)
}

func frameVarByte(opcode byte, payload []byte) []byte {
	out := make([]byte, 0, len(payload)+2)
	out = append(out, opcode, byte(len(payload)))
	return append(out, payload...)
}

func frameVarShort(opcode byte, payload []byte) []byte {
	out := make([]byte, 0, len(payload)+3)
	out = append(out, opcode, byte(len(payload)>>8), byte(len(payload)))
	return append(out, payload...)
}

// splitServerFrame splits one WebSocket message into its concatenated
// server packets using protocol.ServerPacketLength, the Go table the
// server itself frames with. An unknown opcode or an overrunning
// length is errMalformedFrame: the stream cannot be resynchronised.
func splitServerFrame(frame []byte) ([]protocol.Packet, error) {
	var packets []protocol.Packet
	offset := 0
	for offset < len(frame) {
		opcode := frame[offset]
		declared, ok := protocol.ServerPacketLength(opcode)
		if !ok {
			return nil, fmt.Errorf("%w: unknown server opcode %d", errMalformedFrame, opcode)
		}
		offset++
		var length int
		switch declared {
		case -1:
			if offset >= len(frame) {
				return nil, fmt.Errorf("%w: truncated length for opcode %d", errMalformedFrame, opcode)
			}
			length = int(frame[offset])
			offset++
		case -2:
			if offset+2 > len(frame) {
				return nil, fmt.Errorf("%w: truncated length for opcode %d", errMalformedFrame, opcode)
			}
			length = int(frame[offset])<<8 | int(frame[offset+1])
			offset += 2
		default:
			length = declared
		}
		if offset+length > len(frame) {
			return nil, fmt.Errorf("%w: opcode %d overruns its frame", errMalformedFrame, opcode)
		}
		payload := make([]byte, length)
		copy(payload, frame[offset:offset+length])
		packets = append(packets, protocol.Packet{Opcode: opcode, Payload: payload})
		offset += length
	}
	return packets, nil
}

// decodeLoginResponse decodes LOGIN_RESPONSE (opcode 3): ok byte,
// code int32, then error, display name, and token strings. The name
// and token are read only when bytes remain, as in the Kotlin decoder;
// the Go server always sends all three strings.
func decodeLoginResponse(payload []byte) (Result, error) {
	r := protocol.NewReader(payload)
	ok, err := r.Byte()
	if err != nil {
		return Result{}, err
	}
	code, err := r.Int()
	if err != nil {
		return Result{}, err
	}
	message, err := r.String()
	if err != nil {
		return Result{}, err
	}
	result := Result{OK: ok != 0, TSPSCode: code, Message: message}
	if r.Remaining() > 0 {
		if result.DisplayName, err = r.String(); err != nil {
			return Result{}, err
		}
	}
	if r.Remaining() > 0 {
		if result.LoginToken, err = r.String(); err != nil {
			return Result{}, err
		}
	}
	if result.OK {
		result.RSCode = CodeOK
	} else {
		result.RSCode = MapLoginCode(code, message)
	}
	return result, nil
}

// decodeHandshake decodes the server HANDSHAKE (opcode 2): player
// index int32, name, an appearance-present byte plus the short
// appearance form (gender, counted color bytes, counted kit and
// equipment shorts), counted chat-icon bytes, an empty string, and
// the admin and members bytes.
func decodeHandshake(payload []byte) (Handshake, error) {
	r := protocol.NewReader(payload)
	var hs Handshake
	var err error
	if hs.Index, err = r.Int(); err != nil {
		return Handshake{}, err
	}
	if hs.Name, err = r.String(); err != nil {
		return Handshake{}, err
	}
	present, err := r.Byte()
	if err != nil {
		return Handshake{}, err
	}
	if present != 0 {
		appearance := &Appearance{}
		gender, err := r.Byte()
		if err != nil {
			return Handshake{}, err
		}
		appearance.Gender = int(gender)
		if appearance.Colors, err = readCountedBytes(r); err != nil {
			return Handshake{}, err
		}
		if appearance.Kits, err = readCountedShorts(r); err != nil {
			return Handshake{}, err
		}
		if appearance.Equipment, err = readCountedShorts(r); err != nil {
			return Handshake{}, err
		}
		hs.Appearance = appearance
	}
	if hs.ChatIcons, err = readCountedBytes(r); err != nil {
		return Handshake{}, err
	}
	if _, err = r.String(); err != nil { // reserved empty string
		return Handshake{}, err
	}
	admin, err := r.Byte()
	if err != nil {
		return Handshake{}, err
	}
	hs.Admin = admin != 0
	members, err := r.Byte()
	if err != nil {
		return Handshake{}, err
	}
	hs.Members = members != 0
	return hs, nil
}

func readCountedBytes(r *protocol.Reader) ([]int, error) {
	count, err := r.Byte()
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, count)
	for i := 0; i < int(count); i++ {
		value, err := r.Byte()
		if err != nil {
			return nil, err
		}
		out = append(out, int(value))
	}
	return out, nil
}

func readCountedShorts(r *protocol.Reader) ([]int, error) {
	count, err := r.Byte()
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, count)
	for i := 0; i < int(count); i++ {
		value, err := r.SignedShort()
		if err != nil {
			return nil, err
		}
		out = append(out, int(value))
	}
	return out, nil
}
