package login

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"

	"osrs-go-server/internal/gateway/gwcrypto"
)

// Revision is the client revision this package accepts by default:
// the rev-242 cache the Go server and the Kotlin gateway run on.
const Revision = 242

// Client type ids from the login header (rsprot's LoginClientType).
// Only ClientDesktop is supported, matching GatewayNetwork's
// supportedClientTypes; the rest are named so callers can log what
// was turned away.
const (
	ClientDesktop         = 1
	ClientAndroid         = 2
	ClientIOS             = 3
	ClientEnhancedWindows = 4
	ClientEnhancedMac     = 5
	ClientEnhancedAndroid = 7
	ClientEnhancedIOS     = 8
	ClientEnhancedLinux   = 10
)

// Header is the plaintext prefix of a login block.
type Header struct {
	Version                   int32
	SubVersion                int32
	ServerVersion             int32
	ClientType                byte
	PlatformType              byte
	ExternalAuthenticatorType byte
}

// headerSize is the wire size of Header: three int32s and three bytes.
const headerSize = 15

// ErrInvalidVersion marks a login header whose revision is not the
// server's. The login channel answers it with code 6
// (CLIENT_OUT_OF_DATE) rather than closing silently.
var ErrInvalidVersion = errors.New("login: client revision mismatch")

// ErrUnsupportedClient marks a login header naming a client type
// other than desktop. rsprot throws UnsupportedClientException,
// which the Kotlin gateway's exception handler turns into a silent
// close.
var ErrUnsupportedClient = errors.New("login: unsupported client type")

// OTPKind is the authenticator flavour in the RSA block, rsprot's
// OtpAuthenticationType as GameLoginDecoder's OTP_* constants number
// them.
type OTPKind byte

const (
	// OTPTrustedComputer carries a trusted-computer identifier int32.
	OTPTrustedComputer OTPKind = 0
	// OTPTrustedAuthenticator carries a 24-bit code and a padding byte.
	OTPTrustedAuthenticator OTPKind = 1
	// OTPNone is no multi-factor authentication; 4 padding bytes follow.
	OTPNone OTPKind = 2
	// OTPUntrusted carries a 24-bit code and a padding byte, from a
	// computer the account does not trust yet.
	OTPUntrusted OTPKind = 3
)

// OTP is the decoded authenticator block. Value is the identifier
// for OTPTrustedComputer and the code for the authenticator kinds;
// it is 0 for OTPNone.
type OTP struct {
	Kind  OTPKind
	Value int32
}

// AuthKind distinguishes the credential in a GAMELOGIN block.
type AuthKind byte

const (
	// AuthPassword is a username/password login (wire types 0 and 5;
	// 5 is the mobile password form, decoded identically).
	AuthPassword AuthKind = 0
	// AuthToken is a remembered-login token (wire type 2). The Kotlin
	// gateway redeems it through its LoginBroker; the bridge behind
	// Handler decides what a token means here.
	AuthToken AuthKind = 2
)

// Authentication is the credential half of a GAMELOGIN block. Exactly
// one of Password and Token is set, per Kind. JXSessionID is the
// optional Jagex session id string, empty when the client sent none.
type Authentication struct {
	Kind        AuthKind
	Password    string
	Token       string
	OTP         OTP
	JXSessionID string
}

// HostPlatformStats is the client's self-reported machine description
// from the XTEA block. Nothing in the gateway acts on it; it is
// parsed so the block layout is fully accounted for and available
// for logging.
type HostPlatformStats struct {
	Version          byte
	OSType           byte
	OS64Bit          bool
	OSVersion        uint16
	JavaVendor       byte
	JavaVersionMajor byte
	JavaVersionMinor byte
	JavaVersionPatch byte
	Applet           bool
	JavaMaxMemoryMB  uint16
	JavaProcessors   byte
	SystemMemory     int32
	SystemSpeed      uint16
	GPUDxName        string
	GPUGlName        string
	GPUDxVersion     string
	GPUGlVersion     string
	GPUDriverMonth   byte
	GPUDriverYear    uint16
	CPUManufacturer  string
	CPUBrand         string
	CPUCount1        byte
	CPUCount2        byte
	CPUFeatures      [3]int32
	CPUSignature     int32
	ClientName       string
	DeviceName       string
}

// Block is one decoded login or reconnect block: rsprot's LoginBlock
// with the authentication payload typed. For a reconnect, Auth is
// the zero value and ReconnectKey holds the previous session's XTEA
// key; for a login, ReconnectKey is nil.
type Block struct {
	Header    Header
	Seed      [4]int32
	SessionID int64
	Username  string

	LowDetail bool
	Resizable bool
	Width     int
	Height    int
	UUID      [24]byte

	SiteSettings string
	Affiliate    int32
	DeepLinks    []int32

	HostPlatformStats      HostPlatformStats
	DeprecatedClientType   byte
	ReflectionCheckerConst int32
	CRCs                   [23]int32
	Auth                   Authentication
	ReconnectKey           *gwcrypto.XTEAKey
}

// parseHeader reads and validates the plaintext header at the front
// of a GAMELOGIN/GAMERECONNECT payload, returning it and the rest of
// the payload. Revision and client-type checks happen here, before
// proof of work and RSA, as in rsprot's decodeHeader.
func parseHeader(payload []byte, revision int32) (Header, []byte, error) {
	if len(payload) < headerSize {
		return Header{}, nil, fmt.Errorf("login: payload is %d bytes, want at least %d for the header", len(payload), headerSize)
	}
	h := Header{
		Version:                   int32(binary.BigEndian.Uint32(payload[0:4])),
		SubVersion:                int32(binary.BigEndian.Uint32(payload[4:8])),
		ServerVersion:             int32(binary.BigEndian.Uint32(payload[8:12])),
		ClientType:                payload[12],
		PlatformType:              payload[13],
		ExternalAuthenticatorType: payload[14],
	}
	if h.Version != revision {
		return h, nil, fmt.Errorf("%w: client %d, server %d", ErrInvalidVersion, h.Version, revision)
	}
	if h.ClientType != ClientDesktop {
		return h, nil, fmt.Errorf("%w: %d", ErrUnsupportedClient, h.ClientType)
	}
	return h, payload[headerSize:], nil
}

// decodeBlock decrypts and parses the part of a login payload after
// the header: uint16 RSA length, RSA ciphertext, XTEA remainder.
// reconnect selects the authentication form inside the RSA block.
func decodeBlock(header Header, rest []byte, key *gwcrypto.RSAKeyPair, reconnect bool) (*Block, error) {
	if key == nil {
		return nil, errors.New("login: no RSA key configured")
	}
	if len(rest) < 2 {
		return nil, fmt.Errorf("login: payload after header is %d bytes, want at least 2 for the RSA length", len(rest))
	}
	rsaLen := int(binary.BigEndian.Uint16(rest))
	rest = rest[2:]
	if rsaLen > len(rest) {
		return nil, fmt.Errorf("login: RSA block is %d bytes but only %d remain", rsaLen, len(rest))
	}
	ciphertext, xteaPart := rest[:rsaLen], rest[rsaLen:]

	plain := key.Decrypt(ciphertext)
	r := &reader{data: plain}
	marker, err := r.u8()
	if err != nil {
		return nil, fmt.Errorf("login: RSA block: %w", err)
	}
	if marker != 1 {
		return nil, fmt.Errorf("login: RSA block starts with %d, want 1", marker)
	}
	block := &Block{Header: header}
	for i := range block.Seed {
		if block.Seed[i], err = r.i32(); err != nil {
			return nil, fmt.Errorf("login: RSA block seed: %w", err)
		}
	}
	if block.SessionID, err = r.i64(); err != nil {
		return nil, fmt.Errorf("login: RSA block session id: %w", err)
	}
	if reconnect {
		var reconnectKey gwcrypto.XTEAKey
		for i := range reconnectKey {
			if reconnectKey[i], err = r.i32(); err != nil {
				return nil, fmt.Errorf("login: RSA block reconnect key: %w", err)
			}
		}
		block.ReconnectKey = &reconnectKey
	} else {
		if block.Auth, err = decodeAuthentication(r); err != nil {
			return nil, err
		}
	}
	// Any RSA plaintext past the authentication is ignored, as
	// rsprot ignores it.

	decrypted := make([]byte, len(xteaPart))
	gwcrypto.XTEAKey(block.Seed).Decrypt(decrypted, xteaPart)
	if err := block.decodeXTEAPart(decrypted); err != nil {
		return nil, err
	}
	return block, nil
}

// decodeAuthentication reads the OTP block and credential from the
// RSA plaintext, mirroring GameLoginDecoder.decodeAuthentication and
// decodeOtpAuthentication.
func decodeAuthentication(r *reader) (Authentication, error) {
	var auth Authentication
	otpType, err := r.u8()
	if err != nil {
		return auth, fmt.Errorf("login: OTP type: %w", err)
	}
	auth.OTP.Kind = OTPKind(otpType)
	switch auth.OTP.Kind {
	case OTPTrustedComputer:
		if auth.OTP.Value, err = r.i32(); err != nil {
			return auth, fmt.Errorf("login: OTP identifier: %w", err)
		}
	case OTPTrustedAuthenticator, OTPUntrusted:
		if auth.OTP.Value, err = r.i24(); err != nil {
			return auth, fmt.Errorf("login: OTP code: %w", err)
		}
		if err := r.skip(1); err != nil {
			return auth, fmt.Errorf("login: OTP padding: %w", err)
		}
	case OTPNone:
		if err := r.skip(4); err != nil {
			return auth, fmt.Errorf("login: OTP padding: %w", err)
		}
	default:
		return auth, fmt.Errorf("login: unknown OTP type %d", otpType)
	}

	authType, err := r.u8()
	if err != nil {
		return auth, fmt.Errorf("login: authentication type: %w", err)
	}
	switch authType {
	case 0, 5: // password, mobile password
		auth.Kind = AuthPassword
		if auth.Password, err = r.jstr(); err != nil {
			return auth, fmt.Errorf("login: password: %w", err)
		}
	case 2: // token
		auth.Kind = AuthToken
		if auth.Token, err = r.jstr(); err != nil {
			return auth, fmt.Errorf("login: token: %w", err)
		}
	default:
		return auth, fmt.Errorf("login: unknown authentication type %d", authType)
	}
	hasJXSession, err := r.u8()
	if err != nil {
		return auth, fmt.Errorf("login: Jagex session flag: %w", err)
	}
	if hasJXSession == 1 {
		if auth.JXSessionID, err = r.jstr(); err != nil {
			return auth, fmt.Errorf("login: Jagex session id: %w", err)
		}
	}
	return auth, nil
}

// decodeXTEAPart parses the XTEA-decrypted remainder of the block
// into block. Trailing bytes after the CRCs are ignored, as rsprot
// ignores them.
func (block *Block) decodeXTEAPart(data []byte) error {
	r := &reader{data: data}
	var err error
	if block.Username, err = r.jstr(); err != nil {
		return fmt.Errorf("login: username: %w", err)
	}
	flags, err := r.u8()
	if err != nil {
		return fmt.Errorf("login: display flags: %w", err)
	}
	block.LowDetail = flags&1 != 0
	block.Resizable = flags&2 != 0
	width, err := r.u16()
	if err != nil {
		return fmt.Errorf("login: width: %w", err)
	}
	height, err := r.u16()
	if err != nil {
		return fmt.Errorf("login: height: %w", err)
	}
	block.Width, block.Height = int(width), int(height)
	if err := r.bytes(block.UUID[:]); err != nil {
		return fmt.Errorf("login: UUID: %w", err)
	}
	if block.SiteSettings, err = r.jstr(); err != nil {
		return fmt.Errorf("login: site settings: %w", err)
	}
	if block.Affiliate, err = r.i32(); err != nil {
		return fmt.Errorf("login: affiliate: %w", err)
	}
	deepLinkCount, err := r.u8()
	if err != nil {
		return fmt.Errorf("login: deep link count: %w", err)
	}
	if deepLinkCount > 0 {
		block.DeepLinks = make([]int32, deepLinkCount)
		for i := range block.DeepLinks {
			if block.DeepLinks[i], err = r.i32(); err != nil {
				return fmt.Errorf("login: deep link %d: %w", i, err)
			}
		}
	}
	if block.HostPlatformStats, err = decodeHostPlatformStats(r); err != nil {
		return err
	}
	if block.DeprecatedClientType, err = r.u8(); err != nil {
		return fmt.Errorf("login: deprecated client type: %w", err)
	}
	if block.ReflectionCheckerConst, err = r.i32(); err != nil {
		return fmt.Errorf("login: reflection checker: %w", err)
	}
	for _, entry := range crcOrder {
		value, err := r.i32Alt(entry.alt)
		if err != nil {
			return fmt.Errorf("login: archive CRCs: %w", err)
		}
		block.CRCs[entry.index] = value
	}
	return nil
}

// crcOrder is the desktop live CRC layout: the 23 archive CRCs
// arrive in this index order, each word's bytes permuted by its
// transform (rsprot's DesktopLoginCrcDecoder.decodeLive). alt selects
// the byte order; see reader.i32Alt.
var crcOrder = []struct {
	index int
	alt   int
}{
	{2, 3}, {15, 2}, {8, 3}, {12, 2}, {22, 1}, {19, 3}, {1, 1},
	{7, 1}, {17, 0}, {14, 3}, {5, 0}, {13, 1}, {11, 2}, {20, 2},
	{3, 3}, {6, 1}, {18, 1}, {21, 3}, {10, 1}, {4, 0}, {16, 1},
	{0, 3}, {9, 1},
}

func decodeHostPlatformStats(r *reader) (HostPlatformStats, error) {
	var s HostPlatformStats
	var err error
	fail := func(what string) (HostPlatformStats, error) {
		return s, fmt.Errorf("login: host platform stats %s: %w", what, err)
	}
	if s.Version, err = r.u8(); err != nil {
		return fail("version")
	}
	if s.OSType, err = r.u8(); err != nil {
		return fail("os type")
	}
	os64, err := r.u8()
	if err != nil {
		return fail("os 64-bit")
	}
	s.OS64Bit = os64 == 1
	if s.OSVersion, err = r.u16(); err != nil {
		return fail("os version")
	}
	if s.JavaVendor, err = r.u8(); err != nil {
		return fail("java vendor")
	}
	if s.JavaVersionMajor, err = r.u8(); err != nil {
		return fail("java version major")
	}
	if s.JavaVersionMinor, err = r.u8(); err != nil {
		return fail("java version minor")
	}
	if s.JavaVersionPatch, err = r.u8(); err != nil {
		return fail("java version patch")
	}
	applet, err := r.u8()
	if err != nil {
		return fail("applet")
	}
	s.Applet = applet != 0
	if s.JavaMaxMemoryMB, err = r.u16(); err != nil {
		return fail("java max memory")
	}
	if s.JavaProcessors, err = r.u8(); err != nil {
		return fail("java processors")
	}
	if s.SystemMemory, err = r.i24(); err != nil {
		return fail("system memory")
	}
	if s.SystemSpeed, err = r.u16(); err != nil {
		return fail("system speed")
	}
	if s.GPUDxName, err = r.jstr2(); err != nil {
		return fail("gpu dx name")
	}
	if s.GPUGlName, err = r.jstr2(); err != nil {
		return fail("gpu gl name")
	}
	if s.GPUDxVersion, err = r.jstr2(); err != nil {
		return fail("gpu dx version")
	}
	if s.GPUGlVersion, err = r.jstr2(); err != nil {
		return fail("gpu gl version")
	}
	if s.GPUDriverMonth, err = r.u8(); err != nil {
		return fail("gpu driver month")
	}
	if s.GPUDriverYear, err = r.u16(); err != nil {
		return fail("gpu driver year")
	}
	if s.CPUManufacturer, err = r.jstr2(); err != nil {
		return fail("cpu manufacturer")
	}
	if s.CPUBrand, err = r.jstr2(); err != nil {
		return fail("cpu brand")
	}
	if s.CPUCount1, err = r.u8(); err != nil {
		return fail("cpu count 1")
	}
	if s.CPUCount2, err = r.u8(); err != nil {
		return fail("cpu count 2")
	}
	for i := range s.CPUFeatures {
		if s.CPUFeatures[i], err = r.i32(); err != nil {
			return fail("cpu features")
		}
	}
	if s.CPUSignature, err = r.i32(); err != nil {
		return fail("cpu signature")
	}
	if s.ClientName, err = r.jstr2(); err != nil {
		return fail("client name")
	}
	if s.DeviceName, err = r.jstr2(); err != nil {
		return fail("device name")
	}
	return s, nil
}

// reader is a bounds-checked cursor over a decrypted block. Every
// read that runs off the end is an error; rsprot throws
// IndexOutOfBounds in the same places, which its channel handler
// turns into a silent close.
type reader struct {
	data []byte
	pos  int
}

var errTruncated = errors.New("truncated")

func (r *reader) remaining() int { return len(r.data) - r.pos }

func (r *reader) bytes(dst []byte) error {
	if r.remaining() < len(dst) {
		return errTruncated
	}
	copy(dst, r.data[r.pos:r.pos+len(dst)])
	r.pos += len(dst)
	return nil
}

func (r *reader) skip(n int) error {
	if r.remaining() < n {
		return errTruncated
	}
	r.pos += n
	return nil
}

func (r *reader) u8() (byte, error) {
	if r.remaining() < 1 {
		return 0, errTruncated
	}
	v := r.data[r.pos]
	r.pos++
	return v, nil
}

func (r *reader) u16() (uint16, error) {
	if r.remaining() < 2 {
		return 0, errTruncated
	}
	v := binary.BigEndian.Uint16(r.data[r.pos:])
	r.pos += 2
	return v, nil
}

func (r *reader) i24() (int32, error) {
	if r.remaining() < 3 {
		return 0, errTruncated
	}
	v := int32(r.data[r.pos])<<16 | int32(r.data[r.pos+1])<<8 | int32(r.data[r.pos+2])
	r.pos += 3
	return v, nil
}

func (r *reader) i32() (int32, error) {
	if r.remaining() < 4 {
		return 0, errTruncated
	}
	v := int32(binary.BigEndian.Uint32(r.data[r.pos:]))
	r.pos += 4
	return v, nil
}

// i32Alt reads an int32 whose bytes are permuted, rsprot's
// g4Alt1/2/3: alt 0 is plain big-endian, alt 1 little-endian, alt 2
// puts the bytes at shifts 8,0,24,16 and alt 3 at 16,24,0,8.
func (r *reader) i32Alt(alt int) (int32, error) {
	if r.remaining() < 4 {
		return 0, errTruncated
	}
	b := r.data[r.pos : r.pos+4]
	r.pos += 4
	var shifts [4]uint
	switch alt {
	case 1:
		shifts = [4]uint{0, 8, 16, 24}
	case 2:
		shifts = [4]uint{8, 0, 24, 16}
	case 3:
		shifts = [4]uint{16, 24, 0, 8}
	default:
		shifts = [4]uint{24, 16, 8, 0}
	}
	var v uint32
	for i, shift := range shifts {
		v |= uint32(b[i]) << shift
	}
	return int32(v), nil
}

func (r *reader) i64() (int64, error) {
	if r.remaining() < 8 {
		return 0, errTruncated
	}
	v := int64(binary.BigEndian.Uint64(r.data[r.pos:]))
	r.pos += 8
	return v, nil
}

// jstr reads a NUL-terminated Cp1252 string (rsprot's gjstr).
func (r *reader) jstr() (string, error) {
	start := r.pos
	for r.pos < len(r.data) && r.data[r.pos] != 0 {
		r.pos++
	}
	if r.pos >= len(r.data) {
		return "", errTruncated
	}
	raw := r.data[start:r.pos]
	r.pos++ // the NUL
	return decodeCp1252(raw), nil
}

// jstr2 reads rsprot's gjstr2: a zero byte, then a jstr.
func (r *reader) jstr2() (string, error) {
	marker, err := r.u8()
	if err != nil {
		return "", err
	}
	if marker != 0 {
		return "", fmt.Errorf("string prefix byte is %d, want 0", marker)
	}
	return r.jstr()
}

// cp1252High maps bytes 0x80-0x9F to Unicode; zero entries are
// undefined in Cp1252 and decode to U+FFFD, matching rsprot's
// charset. (gwcrypto has the same table for Huffman text; it is
// unexported there.)
var cp1252High = [32]rune{
	0x20ac, 0, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021,
	0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0, 0x017d, 0,
	0, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014,
	0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0, 0x017e, 0x0178,
}

func decodeCp1252(raw []byte) string {
	runes := make([]rune, len(raw))
	for i, b := range raw {
		switch {
		case b >= 0x80 && b < 0xa0:
			if mapped := cp1252High[b-0x80]; mapped != 0 {
				runes[i] = mapped
			} else {
				runes[i] = utf8.RuneError
			}
		default:
			runes[i] = rune(b)
		}
	}
	return string(runes)
}

// encodeCp1252 converts text to Cp1252 bytes for the wire,
// unmappable runes becoming '?', as rsprot's charset does.
func encodeCp1252(text string) []byte {
	raw := make([]byte, 0, len(text))
	for _, r := range text {
		raw = append(raw, encodeCp1252Rune(r))
	}
	return raw
}

func encodeCp1252Rune(r rune) byte {
	switch {
	case r > 0 && r < 0x80, r >= 0xa0 && r <= 0xff:
		return byte(r)
	default:
		for i, mapped := range cp1252High {
			if mapped != 0 && mapped == r {
				return byte(0x80 + i)
			}
		}
		return '?'
	}
}
