package persist

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

// Browser-host password hashing: port of the
// IndexedDbPlayerPersistence PBKDF2-HMAC-SHA256 scheme
// (IndexedDbPlayerPersistence.plugin.js, Phase 200).
// WebContainer has no native bcrypt/scrypt, so browser-host
// accounts store "pbkdf2:<iterations>:<saltHex>:<hashHex>"
// with 100k iterations and a 32-byte key. The salt passed to
// PBKDF2 is the hex STRING, as upstream passes it.
const (
	pbkdf2Iterations = 100000
	pbkdf2KeyBytes   = 32
	pbkdf2SaltBytes  = 16
)

// HashPasswordPBKDF2 generates a browser-host password hash
// in the upstream stored format.
func HashPasswordPBKDF2(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("persist: generating password salt: %w", err)
	}
	saltHex := hex.EncodeToString(salt)
	key := pbkdf2.Key([]byte(password), []byte(saltHex),
		pbkdf2Iterations, pbkdf2KeyBytes, sha256.New)
	return fmt.Sprintf("pbkdf2:%d:%s:%s",
		pbkdf2Iterations, saltHex, hex.EncodeToString(key)), nil
}

// CheckPasswordPBKDF2 reports whether password matches a
// stored browser-host hash. Any malformed stored value is
// false, as upstream checkPassword returns.
func CheckPasswordPBKDF2(password, stored string) bool {
	parts := strings.Split(stored, ":")
	if len(parts) != 4 || parts[0] != "pbkdf2" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations <= 0 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) != pbkdf2KeyBytes {
		return false
	}
	candidate := pbkdf2.Key([]byte(password), []byte(parts[2]),
		iterations, pbkdf2KeyBytes, sha256.New)
	return subtle.ConstantTimeCompare(candidate, expected) == 1
}

// IndexedDbHandoffDirectory is HANDOFF_DIRECTORY
// (IndexedDbPersistenceHandoff.js): the flat directory the
// browser host syncs with IndexedDB.
const IndexedDbHandoffDirectory = "data/saves/indexeddb/characters"

// IndexedDbSaveFileName is the flat handoff file name for a
// character: the profile storage key with ":" replaced by
// "-", plus ".json" (IndexedDbPlayerPersistence
// resolveFilePath).
func IndexedDbSaveFileName(username string, profile Profile) string {
	key := ProfileStorageKey(NormalizeUsername(username), profile)
	return strings.Replace(key, ":", "-", 1) + ".json"
}
