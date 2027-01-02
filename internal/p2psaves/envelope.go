package p2psaves

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"osrs-go-server/internal/persist"
)

// EnvelopeVersion is the envelope format version.
const EnvelopeVersion = 1

// Envelope is a signed, sanitized, player-held character save. It is
// safe to hand to the player or gossip to peers: credentials and
// tokens are stripped and rights zeroed before signing (see
// SanitizeSave). Seq is per-account monotonic and PrevHash chains to
// the previous envelope, so forks and rollbacks are detectable
// against a ledger that has seen a newer head.
type Envelope struct {
	Version   int             `json:"version"`
	Account   string          `json:"account"`   // normalized username
	AccountID string          `json:"accountId"` // UUID minted at first envelope, carried after
	Profile   string          `json:"profile"`
	Seq       uint64          `json:"seq"`
	PrevHash  string          `json:"prevHash"` // hex hash of previous envelope, "" at genesis
	SaveHash  string          `json:"saveHash"` // hex SHA-256 of Save
	Save      json.RawMessage `json:"save"`     // sanitized PlayerSave JSON
	WorldID   int             `json:"worldId"`
	Signer    string          `json:"signer"`   // hex Ed25519 public key of issuing world
	IssuedAt  int64           `json:"issuedAt"` // epoch ms
	LogHead   string          `json:"logHead"`  // action-log head hash at issue, "" if none
	LogLen    uint64          `json:"logLen"`
	// PlayerKey is the optional player public key (hex). When set and
	// PlayerSignature present, the player countersigned this exact
	// envelope; verification requires it to check out. No client signs
	// yet — the slot is verified when present, never required.
	PlayerKey       string `json:"playerKey,omitempty"`
	PlayerSignature string `json:"playerSignature,omitempty"` // hex
	Signature       string `json:"signature"`                 // hex, world signer
}

// signingBytes is the canonical byte string the world (and player)
// sign: the envelope JSON with both signatures blanked. Struct field
// order is fixed, so encoding/json output is deterministic.
func (e *Envelope) signingBytes() ([]byte, error) {
	clone := *e
	clone.Signature = ""
	clone.PlayerSignature = ""
	return json.Marshal(&clone)
}

// Hash is the envelope's chain identity: SHA-256 of its canonical
// signed form (signatures included, so a re-signed copy differs).
func (e *Envelope) Hash() (string, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// SanitizeSave returns a copy of save safe to leave the machine:
// password hash and Discord token stripped, rights and donator rights
// zeroed. Everything else (character progress) is preserved.
func SanitizeSave(save *persist.PlayerSave) *persist.PlayerSave {
	if save == nil {
		return nil
	}
	data, err := json.Marshal(save)
	if err != nil {
		return nil
	}
	var clone persist.PlayerSave
	if err := json.Unmarshal(data, &clone); err != nil {
		return nil
	}
	clone.PasswordHashWithSalt = ""
	clone.CachedDiscordAccessToken = ""
	clone.IsDiscordLogin = false
	clone.Rights = persist.Rights{}
	clone.DonatorRights = persist.DonatorRights{}
	clone.Profile = save.Profile
	return &clone
}

// RestoreLocalSecrets merges an imported sanitized save with local
// credentials/rights: progress comes from imported, password hash,
// Discord fields and rights come from local (nil local = fresh import,
// empty password hash, which login treats as set-on-first-login).
func RestoreLocalSecrets(imported, local *persist.PlayerSave) *persist.PlayerSave {
	if imported == nil {
		return nil
	}
	out := SanitizeSave(imported)
	if out == nil {
		return nil
	}
	out.Profile = imported.Profile
	if local != nil {
		out.PasswordHashWithSalt = local.PasswordHashWithSalt
		out.CachedDiscordAccessToken = local.CachedDiscordAccessToken
		out.IsDiscordLogin = local.IsDiscordLogin
		out.Rights = local.Rights
		out.DonatorRights = local.DonatorRights
	}
	return out
}

// NewAccountID mints a random UUID-shaped account id.
func NewAccountID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

// IssueEnvelope builds and signs an envelope for save. prev may be nil
// (genesis, seq 1). The save is sanitized before embedding.
func IssueEnvelope(id *Identity, worldID int, save *persist.PlayerSave, accountID string, prev *Envelope, logHead string, logLen uint64, now time.Time) (*Envelope, error) {
	if id == nil || save == nil {
		return nil, errors.New("p2psaves: IssueEnvelope needs identity and save")
	}
	sanitized := SanitizeSave(save)
	if sanitized == nil {
		return nil, errors.New("p2psaves: sanitizing save failed")
	}
	saveJSON, err := json.Marshal(sanitized)
	if err != nil {
		return nil, fmt.Errorf("p2psaves: encoding save: %w", err)
	}
	return IssueEnvelopeRaw(id, worldID, persist.NormalizeUsername(save.DisplayName),
		save.EffectiveProfile(), accountID, prev, saveJSON, logHead, logLen, now)
}

// IssueEnvelopeRaw signs an envelope around already-sanitized save
// JSON (the node uses it so the checkpoint event can bind the exact
// save hash before the envelope exists).
func IssueEnvelopeRaw(id *Identity, worldID int, account string, profile persist.Profile, accountID string, prev *Envelope, saveJSON []byte, logHead string, logLen uint64, now time.Time) (*Envelope, error) {
	sum := sha256.Sum256(saveJSON)
	env := &Envelope{
		Version:   EnvelopeVersion,
		Account:   account,
		AccountID: accountID,
		Profile:   string(profile),
		Seq:       1,
		SaveHash:  hex.EncodeToString(sum[:]),
		Save:      saveJSON,
		WorldID:   worldID,
		Signer:    id.PublicHex(),
		IssuedAt:  now.UnixMilli(),
		LogHead:   logHead,
		LogLen:    logLen,
	}
	if prev != nil {
		prevHash, err := prev.Hash()
		if err != nil {
			return nil, err
		}
		env.Seq = prev.Seq + 1
		env.PrevHash = prevHash
		if env.AccountID == "" {
			env.AccountID = prev.AccountID
		}
	}
	if env.AccountID == "" {
		aid, err := NewAccountID()
		if err != nil {
			return nil, err
		}
		env.AccountID = aid
	}
	msg, err := env.signingBytes()
	if err != nil {
		return nil, err
	}
	env.Signature = hex.EncodeToString(id.Sign(msg))
	return env, nil
}

// Countersign adds the player's countersignature over the envelope.
func (e *Envelope) Countersign(player ed25519.PrivateKey) error {
	msg, err := e.signingBytes()
	if err != nil {
		return err
	}
	pub := player.Public().(ed25519.PublicKey)
	e.PlayerKey = hex.EncodeToString(pub)
	e.PlayerSignature = hex.EncodeToString(ed25519.Sign(player, msg))
	return nil
}

var (
	ErrUntrustedSigner = errors.New("p2psaves: signer not in trust set")
	ErrBadSignature    = errors.New("p2psaves: signature does not verify")
	ErrSaveHash        = errors.New("p2psaves: save hash mismatch")
	ErrStaleEnvelope   = errors.New("p2psaves: envelope does not extend known head (stale or fork)")
	ErrAccountMismatch = errors.New("p2psaves: account id mismatch for known account")
)

// Verify checks structure, save hash, world signature against the
// trust set, and the player countersignature when present. It does
// not check chain position; see Ledger.Check.
func (e *Envelope) Verify(trust *TrustSet) error {
	if e == nil {
		return errors.New("p2psaves: nil envelope")
	}
	if e.Version != EnvelopeVersion {
		return fmt.Errorf("p2psaves: envelope version %d, want %d", e.Version, EnvelopeVersion)
	}
	if e.Account == "" || e.Seq == 0 || len(e.Save) == 0 {
		return errors.New("p2psaves: envelope missing account/seq/save")
	}
	if !persist.Profile(e.Profile).Valid() {
		return fmt.Errorf("p2psaves: envelope profile %q invalid", e.Profile)
	}
	sum := sha256.Sum256(e.Save)
	if hex.EncodeToString(sum[:]) != e.SaveHash {
		return ErrSaveHash
	}
	if trust == nil || !trust.Trusted(e.Signer) {
		return ErrUntrustedSigner
	}
	msg, err := e.signingBytes()
	if err != nil {
		return err
	}
	sig, err := hex.DecodeString(e.Signature)
	if err != nil || !trust.Verify(e.Signer, msg, sig) {
		return ErrBadSignature
	}
	if e.PlayerSignature != "" {
		pub, err := ParsePublicHex(e.PlayerKey)
		if err != nil {
			return err
		}
		psig, err := hex.DecodeString(e.PlayerSignature)
		if err != nil || !ed25519.Verify(pub, msg, psig) {
			return ErrBadSignature
		}
	}
	// The embedded save must actually be sanitized and belong to the
	// named account: a trusted-but-buggy peer must not smuggle
	// credentials or another character inside a valid envelope.
	save, err := e.DecodeSave()
	if err != nil {
		return err
	}
	if save.PasswordHashWithSalt != "" || save.CachedDiscordAccessToken != "" ||
		save.Rights.ID != 0 || save.DonatorRights.ID != 0 {
		return errors.New("p2psaves: envelope save is not sanitized")
	}
	if persist.NormalizeUsername(save.DisplayName) != e.Account {
		return errors.New("p2psaves: envelope save account mismatch")
	}
	return nil
}

// DecodeSave parses the embedded sanitized save.
func (e *Envelope) DecodeSave() (*persist.PlayerSave, error) {
	var save persist.PlayerSave
	dec := json.NewDecoder(bytes.NewReader(e.Save))
	if err := dec.Decode(&save); err != nil {
		return nil, fmt.Errorf("p2psaves: decoding envelope save: %w", err)
	}
	save.Profile = persist.Profile(e.Profile)
	return &save, nil
}

// LedgerEntry is the highest envelope head seen for one character.
type LedgerEntry struct {
	Account   string `json:"account"`
	Profile   string `json:"profile"`
	AccountID string `json:"accountId"`
	Seq       uint64 `json:"seq"`
	Hash      string `json:"hash"`
	Signer    string `json:"signer"`
}

// Ledger tracks known heads; it is what makes rollback/fork replay
// fail on any node that has seen a newer version.
type Ledger struct {
	Entries map[string]LedgerEntry `json:"entries"` // storage key -> entry
}

func ledgerKey(account, profile string) string {
	return persist.ProfileStorageKey(account, persist.Profile(profile))
}

// Check reports whether env extends the known head (or is the known
// head itself, idempotent re-gossip). A different account id for a
// known account is a username collision and is rejected.
func (l *Ledger) Check(env *Envelope) error {
	if l == nil || l.Entries == nil {
		return nil
	}
	entry, ok := l.Entries[ledgerKey(env.Account, env.Profile)]
	if !ok {
		return nil
	}
	if entry.AccountID != "" && env.AccountID != "" && entry.AccountID != env.AccountID {
		return ErrAccountMismatch
	}
	hash, err := env.Hash()
	if err != nil {
		return err
	}
	if env.Seq == entry.Seq && hash == entry.Hash {
		return nil // same head re-gossiped
	}
	if env.Seq == entry.Seq+1 && env.PrevHash == entry.Hash {
		return nil // extends head
	}
	// A node that missed intermediate envelopes may accept a jump
	// forward only if it can verify the chain through the log /
	// intermediate envelopes; without them, a higher seq with an
	// unknown prev is indistinguishable from a fork. Reject.
	return ErrStaleEnvelope
}

// Record advances the ledger to env if it is newer.
func (l *Ledger) Record(env *Envelope) error {
	if l.Entries == nil {
		l.Entries = map[string]LedgerEntry{}
	}
	hash, err := env.Hash()
	if err != nil {
		return err
	}
	key := ledgerKey(env.Account, env.Profile)
	if entry, ok := l.Entries[key]; ok && entry.Seq >= env.Seq {
		return nil
	}
	l.Entries[key] = LedgerEntry{
		Account: env.Account, Profile: env.Profile, AccountID: env.AccountID,
		Seq: env.Seq, Hash: hash, Signer: env.Signer,
	}
	return nil
}

// clone deep-copies the ledger so a bundle chain can be simulated
// (and rejected) without touching committed state.
func (l *Ledger) clone() *Ledger {
	out := &Ledger{Entries: map[string]LedgerEntry{}}
	if l != nil {
		for k, v := range l.Entries {
			out.Entries[k] = v
		}
	}
	return out
}

// Head returns the known entry for a character.
func (l *Ledger) Head(account string, profile persist.Profile) (LedgerEntry, bool) {
	if l == nil || l.Entries == nil {
		return LedgerEntry{}, false
	}
	e, ok := l.Entries[ledgerKey(persist.NormalizeUsername(account), string(profile))]
	return e, ok
}
