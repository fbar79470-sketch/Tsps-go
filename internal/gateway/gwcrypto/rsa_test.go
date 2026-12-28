package gwcrypto

import (
	"bytes"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRSADecryptVectors(t *testing.T) {
	// Textbook key: p=61, q=53, n=3233, e=17, d=2753. 65^17 mod
	// 3233 = 2790 (0x0ae6); rsprot's decipherRsa returns 0x41.
	pair := &RSAKeyPair{Exponent: big.NewInt(2753), Modulus: big.NewInt(3233)}
	if got := pair.Decrypt([]byte{0x0a, 0xe6}); !bytes.Equal(got, []byte{0x41}) {
		t.Errorf("Decrypt = %x, want 41", got)
	}
	// A plaintext with the top bit set (200) keeps its sign byte:
	// 200^17 mod 3233 = 2616 (0x0a38), deciphered as 00c8.
	if got := pair.Decrypt([]byte{0x0a, 0x38}); !bytes.Equal(got, []byte{0x00, 0xc8}) {
		t.Errorf("Decrypt = %x, want 00c8", got)
	}
}

func TestLoadOrCreateRSAKeyPair(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "rsa.txt")
	pair, err := LoadOrCreateRSAKeyPair(path)
	if err != nil {
		t.Fatal(err)
	}
	if bits := pair.Modulus.BitLen(); bits != RSAKeyBits {
		t.Errorf("modulus is %d bits, want %d", bits, RSAKeyBits)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	if len(lines) != 2 ||
		lines[0] != "exponent="+pair.Exponent.Text(16) ||
		lines[1] != "modulus="+pair.Modulus.Text(16) {
		t.Errorf("key file = %q, want exponent/modulus hex lines", content)
	}
	if info, err := os.Stat(path); err != nil {
		t.Fatal(err)
	} else if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("key file permissions = %o, want 600", perm)
	}

	// A second load returns the same key rather than regenerating.
	again, err := LoadOrCreateRSAKeyPair(path)
	if err != nil {
		t.Fatal(err)
	}
	if again.Exponent.Cmp(pair.Exponent) != 0 || again.Modulus.Cmp(pair.Modulus) != 0 {
		t.Error("second load returned a different key")
	}

	// Login-block round trip: encrypt a block starting with the
	// customary 1 byte under the public exponent 65537 (the
	// exponent both key generators use), with a sign byte prepended
	// the way the client writes the ciphertext, then decrypt.
	plain := append([]byte{1}, []byte("login block payload")...)
	ciphertext := new(big.Int).Exp(
		new(big.Int).SetBytes(plain), big.NewInt(65537), pair.Modulus)
	encoded := ciphertext.Bytes()
	if encoded[0]&0x80 != 0 {
		encoded = append([]byte{0}, encoded...)
	}
	if got := pair.Decrypt(encoded); !bytes.Equal(got, plain) {
		t.Errorf("round trip = %x, want %x", got, plain)
	}
}

func TestLoadRSAKeyPairExistingFile(t *testing.T) {
	// The Kotlin format, including uppercase hex, which Java's
	// BigInteger(String, 16) also accepts.
	path := filepath.Join(t.TempDir(), "rsa.txt")
	if err := os.WriteFile(path, []byte("exponent=AC1\nmodulus=CA1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pair, err := LoadOrCreateRSAKeyPair(path)
	if err != nil {
		t.Fatal(err)
	}
	if pair.Exponent.Int64() != 2753 || pair.Modulus.Int64() != 3233 {
		t.Errorf("loaded %v/%v, want 2753/3233", pair.Exponent, pair.Modulus)
	}
}

func TestLoadRSAKeyPairRejectsMalformed(t *testing.T) {
	for name, content := range map[string]string{
		"missing modulus":  "exponent=ac1\n",
		"missing exponent": "modulus=ca1\n",
		"not hex":          "exponent=zz\nmodulus=ca1\n",
		"zero exponent":    "exponent=0\nmodulus=ca1\n",
		"empty":            "",
	} {
		path := filepath.Join(t.TempDir(), "rsa.txt")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateRSAKeyPair(path); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
