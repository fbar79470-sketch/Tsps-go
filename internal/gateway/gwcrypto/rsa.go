package gwcrypto

import (
	"bufio"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

// RSAKeyBits is the size of the gateway's login key. The client is
// told the modulus (through jav_config / the RSProx target) and
// encrypts the login block to it; 1024 bits is what the Kotlin
// gateway generates and what the client expects.
const RSAKeyBits = 1024

// RSAKeyPair is the gateway's login key: the private exponent and the
// modulus, the same pair rsprot's RsaKeyPair carries. The public
// exponent is not stored; decryption needs only these two.
type RSAKeyPair struct {
	Exponent *big.Int
	Modulus  *big.Int
}

// LoadOrCreateRSAKeyPair reads the key pair at path, generating and
// persisting a fresh 1024-bit key first if the file does not exist,
// mirroring the Kotlin gateway's RsaKeys.loadOrCreate. The file
// format is two hex lines, so a key written by either gateway loads
// in the other:
//
//	exponent=<lowercase hex>
//	modulus=<lowercase hex>
//
// Parent directories are created as needed. A newly written key file
// is owner-only (0600); the Kotlin gateway leaves permissions to the
// umask.
func LoadOrCreateRSAKeyPair(path string) (*RSAKeyPair, error) {
	pair, err := loadRSAKeyPair(path)
	if err == nil {
		return pair, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, RSAKeyBits)
	if err != nil {
		return nil, fmt.Errorf("gwcrypto: generate RSA key: %w", err)
	}
	pair = &RSAKeyPair{Exponent: key.D, Modulus: key.N}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("gwcrypto: create key directory: %w", err)
		}
	}
	content := fmt.Sprintf("exponent=%s\nmodulus=%s\n",
		pair.Exponent.Text(16), pair.Modulus.Text(16))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			// Another start created the key first; use theirs.
			return loadRSAKeyPair(path)
		}
		return nil, fmt.Errorf("gwcrypto: create RSA key file: %w", err)
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return nil, fmt.Errorf("gwcrypto: write RSA key file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("gwcrypto: write RSA key file: %w", err)
	}
	return pair, nil
}

func loadRSAKeyPair(path string) (*RSAKeyPair, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]*big.Int{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		name, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		number, ok := new(big.Int).SetString(value, 16)
		if !ok {
			return nil, fmt.Errorf("gwcrypto: %s: %s is not hexadecimal", path, name)
		}
		values[name] = number
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("gwcrypto: read RSA key file: %w", err)
	}
	pair := &RSAKeyPair{Exponent: values["exponent"], Modulus: values["modulus"]}
	if pair.Exponent == nil || pair.Modulus == nil {
		return nil, fmt.Errorf("gwcrypto: %s: want exponent and modulus lines", path)
	}
	if pair.Exponent.Sign() <= 0 || pair.Modulus.Sign() <= 0 {
		return nil, fmt.Errorf("gwcrypto: %s: exponent and modulus must be positive", path)
	}
	return pair, nil
}

// Decrypt recovers a login block encrypted to this key, with rsprot's
// decipherRsa semantics: the ciphertext is read as a signed
// big-endian two's-complement integer (the client prepends a zero
// byte when the top bit is set, so the value stays positive), raised
// to the private exponent modulo the modulus, and returned as the
// minimal big-endian two's-complement encoding of the result —
// including a leading zero byte when the plaintext's top bit is set,
// which the login parser expects to skip or check.
func (k *RSAKeyPair) Decrypt(ciphertext []byte) []byte {
	base := signedBigInt(ciphertext)
	plain := new(big.Int).Exp(base, k.Exponent, k.Modulus)
	return signedBytes(plain)
}

// signedBigInt reads b as a signed big-endian two's-complement
// integer, like Java's BigInteger(byte[]). Empty input is zero
// (Java rejects it; a login block is never empty).
func signedBigInt(b []byte) *big.Int {
	if len(b) == 0 {
		return new(big.Int)
	}
	value := new(big.Int).SetBytes(b)
	if b[0]&0x80 != 0 {
		value.Sub(value, new(big.Int).Lsh(big.NewInt(1), uint(len(b))*8))
	}
	return value
}

// signedBytes encodes value as minimal big-endian two's complement,
// like Java's BigInteger.toByteArray. Decrypt's result is never
// negative, but the encoding is written for any sign.
func signedBytes(value *big.Int) []byte {
	if value.Sign() == 0 {
		return []byte{0}
	}
	if value.Sign() > 0 {
		b := value.Bytes()
		if b[0]&0x80 != 0 {
			b = append([]byte{0}, b...)
		}
		return b
	}
	// Smallest width whose two's-complement range holds the value:
	// -2^(8n-1) <= value.
	width := 1
	limit := big.NewInt(-128)
	for value.Cmp(limit) < 0 {
		width++
		limit.Lsh(limit, 8)
	}
	b := make([]byte, width)
	// value + 2^(8*width), written big-endian.
	shifted := new(big.Int).Add(value,
		new(big.Int).Lsh(big.NewInt(1), uint(width)*8))
	raw := shifted.Bytes()
	copy(b[width-len(raw):], raw)
	return b
}
