// Package p2psaves is Phase 183: P2P decentralized character saves
// plus a signed, hash-chained action log with replay verification.
//
// A world that enables it (off by default) wraps its persist.SaveStore:
// every save also produces a signed Envelope holding a sanitized copy
// of the character (no password hash, no Discord token, rights zeroed)
// chained to the previous envelope, appends save-diff events to the
// account's action log, and gossips envelope+log to configured peers.
// Peers accept only envelopes from trusted signers that extend the
// chain their ledger has seen, so rollback / item-dupe replay fails
// wherever a newer version is known. A quorum lease over the peer set
// prevents two worlds editing one account at once where a majority is
// reachable. See docs/phases/PHASE183_PLAN.md for the design and its
// honest limits.
package p2psaves

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Identity is one world's Ed25519 signing keypair.
type Identity struct {
	Private ed25519.PrivateKey
	Public  ed25519.PublicKey
}

// PublicHex returns the hex public key other worlds allowlist.
func (id *Identity) PublicHex() string {
	return hex.EncodeToString(id.Public)
}

// Sign signs msg.
func (id *Identity) Sign(msg []byte) []byte {
	return ed25519.Sign(id.Private, msg)
}

// GenerateIdentity creates a fresh keypair (tests, first enable).
func GenerateIdentity() (*Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("p2psaves: generating identity: %w", err)
	}
	return &Identity{Private: priv, Public: pub}, nil
}

// LoadOrCreateIdentity loads the hex private key at path, generating
// and persisting one (0600, parent 0700) when absent. The key never
// belongs in the repo; it lives beside the saves.
func LoadOrCreateIdentity(path string) (*Identity, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		raw, derr := hex.DecodeString(strings.TrimSpace(string(data)))
		if derr != nil || len(raw) != ed25519.PrivateKeySize {
			return nil, fmt.Errorf("p2psaves: identity file %s is not a hex Ed25519 private key", path)
		}
		priv := ed25519.PrivateKey(raw)
		return &Identity{Private: priv, Public: priv.Public().(ed25519.PublicKey)}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("p2psaves: reading identity %s: %w", path, err)
	}
	id, err := GenerateIdentity()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("p2psaves: creating identity dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(id.Private)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("p2psaves: writing identity %s: %w", path, err)
	}
	return id, nil
}

// ParsePublicHex parses a hex Ed25519 public key.
func ParsePublicHex(s string) (ed25519.PublicKey, error) {
	raw, err := hex.DecodeString(strings.TrimSpace(s))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("p2psaves: %q is not a hex Ed25519 public key", s)
	}
	return ed25519.PublicKey(raw), nil
}

// TrustSet is the signer allowlist: own key plus operator-configured
// peer keys. Envelopes, events and lease grants from keys outside the
// set are rejected.
type TrustSet struct {
	keys map[string]ed25519.PublicKey // hex -> key
}

// NewTrustSet builds a trust set from own identity and extra hex keys.
func NewTrustSet(own *Identity, extraHex []string) (*TrustSet, error) {
	ts := &TrustSet{keys: map[string]ed25519.PublicKey{}}
	if own != nil {
		ts.keys[own.PublicHex()] = own.Public
	}
	for _, h := range extraHex {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		pub, err := ParsePublicHex(h)
		if err != nil {
			return nil, err
		}
		ts.keys[hex.EncodeToString(pub)] = pub
	}
	return ts, nil
}

// Add trusts one more key.
func (ts *TrustSet) Add(pub ed25519.PublicKey) {
	ts.keys[hex.EncodeToString(pub)] = pub
}

// Trusted reports whether hexKey is allowlisted.
func (ts *TrustSet) Trusted(hexKey string) bool {
	_, ok := ts.keys[strings.ToLower(strings.TrimSpace(hexKey))]
	return ok
}

// Verify checks sig over msg by the allowlisted key hexKey. An
// untrusted key never verifies, even with a valid signature.
func (ts *TrustSet) Verify(hexKey string, msg, sig []byte) bool {
	pub, ok := ts.keys[strings.ToLower(strings.TrimSpace(hexKey))]
	if !ok {
		return false
	}
	return ed25519.Verify(pub, msg, sig)
}
