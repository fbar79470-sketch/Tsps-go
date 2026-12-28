package login

import (
	"encoding/binary"
	"fmt"

	"osrs-go-server/internal/gateway/gwcrypto"
	"osrs-go-server/internal/gateway/prot"
)

// Response codes on the login channel: the opcode byte of a login
// response, from rsprot's LoginServerProt table (internal/gateway/
// prot). The names here are the ones the gateway actually sends or
// maps to; the full table is in prot.LoginServerProt.
const (
	CodeSuccessful         = 0  // SUCCESSFUL: init reply, session id follows
	CodeOK                 = 2  // OK: login accepted, payload follows
	CodeInvalidCredentials = 3  // INVALID_USERNAME_OR_PASSWORD
	CodeBanned             = 4  // BANNED
	CodeDuplicate          = 5  // DUPLICATE: already logged in
	CodeClientOutOfDate    = 6  // CLIENT_OUT_OF_DATE: revision mismatch
	CodeServerFull         = 7  // SERVER_FULL
	CodeLoginServerOffline = 8  // LOGINSERVER_OFFLINE
	CodeIPLimit            = 9  // IP_LIMIT
	CodeReconnectOK        = 15 // RECONNECT_OK: var-short content follows
	CodeTooManyAttempts    = 16 // TOO_MANY_ATTEMPTS: init refused by IP validator
	CodeInvalidLoginPacket = 22 // INVALID_LOGIN_PACKET: session id mismatch
	CodeUnknownReply       = 25 // UNKNOWN_REPLY_FROM_LOGINSERVER
	CodeIPBlocked          = 26 // IP_BLOCKED
	CodeDisallowedByScript = 29 // DISALLOWED_BY_SCRIPT: three message lines follow
	CodeConnectFail        = 50 // CONNECT_FAIL: reconnect refused
	CodeLoginFail1         = 65 // LOGIN_FAIL_1: proof-of-work verification failed
	CodeLoginFail2         = 67 // LOGIN_FAIL_2: reconnect block failed to decode
	CodeProofOfWork        = 69 // PROOF_OF_WORK: challenge follows
)

// Failure is a refused login: a response code, plus the three
// message lines for CodeDisallowedByScript (ignored for other
// codes). The zero Failure is code 0, which is not a refusal; use
// the constructors or set Code.
type Failure struct {
	Code  byte
	Lines [3]string
}

// Disallowed builds the CodeDisallowedByScript failure carrying a
// message on its first line, as the Kotlin gateway's
// TspsLoginResult.toLoginResponse does with the TSPS error text.
func Disallowed(message string) Failure {
	return Failure{Code: CodeDisallowedByScript, Lines: [3]string{message}}
}

// MapTSPSCode maps a TSPS login result code (internal/session's
// LoginCode* values, as the WS bridge receives them) to the login
// channel Failure, mirroring down/Login.kt's toLoginResponse: TSPS
// codes follow OSRS except world-full (TSPS 2, OSRS 7) and IP ban
// (TSPS 27, OSRS 26); anything else carries its error text as a
// disallowed-by-script message, or CodeUnknownReply when there is
// no text.
func MapTSPSCode(code int32, errorText string) Failure {
	switch code {
	case 3:
		return Failure{Code: CodeInvalidCredentials}
	case 4:
		return Failure{Code: CodeBanned}
	case 5:
		return Failure{Code: CodeDuplicate}
	case 6:
		return Failure{Code: CodeClientOutOfDate}
	case 2:
		return Failure{Code: CodeServerFull}
	case 27:
		return Failure{Code: CodeIPBlocked}
	case 8:
		return Failure{Code: CodeLoginServerOffline}
	default:
		if errorText != "" {
			return Disallowed(errorText)
		}
		return Failure{Code: CodeUnknownReply}
	}
}

// encodeFailure frames a Failure for the wire: the code byte alone
// for the empty responses, code plus var-short length plus three
// Cp1252 strings for CodeDisallowedByScript. Codes whose prot row
// has another shape (OK, SUCCESSFUL, RECONNECT_OK, PROOF_OF_WORK)
// are not failures and are rejected.
func encodeFailure(f Failure) ([]byte, error) {
	row, ok := prot.LoginServerProt.ByOpcode(int(f.Code))
	if !ok {
		return nil, fmt.Errorf("login: response code %d is not in the login server protocol", f.Code)
	}
	switch {
	case f.Code == CodeDisallowedByScript:
		var payload []byte
		for _, line := range f.Lines {
			payload = append(payload, encodeCp1252(line)...)
			payload = append(payload, 0)
		}
		if len(payload) > 0xffff {
			return nil, fmt.Errorf("login: disallowed message is %d bytes, want at most %d", len(payload), 0xffff-3)
		}
		frame := []byte{f.Code, byte(len(payload) >> 8), byte(len(payload))}
		return append(frame, payload...), nil
	case row.Size == 0 && f.Code != CodeSuccessful:
		return []byte{f.Code}, nil
	default:
		return nil, fmt.Errorf("login: response code %d (%s) is not an empty failure response", f.Code, row.Name)
	}
}

// Ok is a successful login response: rsprot's LoginResponse.Ok as
// the Kotlin gateway fills it in GatewaySession.enterGame
// (NoAuthenticator, staff level 2 for admins else 0, player index,
// members flag, account hashes zero, user id the index).
type Ok struct {
	// AuthenticatorCode, when non-nil, is written masked by the
	// encoder ISAAC stream instead of the no-authenticator form.
	// The Kotlin gateway always sends the no-authenticator form.
	AuthenticatorCode *int32
	StaffModLevel     byte
	PlayerMod         bool
	Index             int
	Member            bool
	AccountHash       int64
	UserID            int64
	UserHash          int64
}

// okSizeByte is the fixed size byte after the OK opcode. The
// payload is 34 bytes; rsprot writes 37 regardless (its
// writeSuccessfulResponse hardcodes it), and the client reads the
// fields it knows.
const okSizeByte = 37

// encodeOk frames an Ok response: opcode 2, the 37 size byte, then
// the 34-byte payload. An authenticator code consumes four words
// of the encoder cipher (one per code byte, XORed), exactly as
// rsprot's OkLoginResponseEncoder does, so the returned Session's
// encoder continues from there; the no-authenticator form consumes
// none.
func encodeOk(ok Ok, encoder *gwcrypto.Isaac) []byte {
	frame := make([]byte, 0, 36)
	frame = append(frame, CodeOK, okSizeByte)
	if ok.AuthenticatorCode != nil {
		code := *ok.AuthenticatorCode
		frame = append(frame, 1)
		for _, shift := range []uint{24, 16, 8, 0} {
			frame = append(frame, byte(code>>shift)^byte(encoder.NextInt()))
		}
	} else {
		frame = append(frame, 0, 0, 0, 0, 0)
	}
	frame = append(frame, ok.StaffModLevel)
	frame = append(frame, boolByte(ok.PlayerMod))
	frame = append(frame, byte(ok.Index>>8), byte(ok.Index))
	frame = append(frame, boolByte(ok.Member))
	frame = binary.BigEndian.AppendUint64(frame, uint64(ok.AccountHash))
	frame = binary.BigEndian.AppendUint64(frame, uint64(ok.UserID))
	frame = binary.BigEndian.AppendUint64(frame, uint64(ok.UserHash))
	return frame
}

// encodeReconnectOk frames a successful reconnect: opcode 15, a
// var-short length, and the caller-supplied content (rsprot's
// ReconnectOk carries an opaque buffer the session layer fills).
func encodeReconnectOk(content []byte) ([]byte, error) {
	if len(content) > 0xffff {
		return nil, fmt.Errorf("login: reconnect content is %d bytes, want at most %d", len(content), 0xffff)
	}
	frame := []byte{CodeReconnectOK, byte(len(content) >> 8), byte(len(content))}
	return append(frame, content...), nil
}

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}
