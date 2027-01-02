package p2psaves

import (
	"errors"
	"fmt"

	"osrs-go-server/internal/persist"
)

// Store wraps an underlying SaveStore with p2p replication: Save
// writes through, then records envelope+log and gossips; Load checks
// peers for a newer envelope and imports it before returning.
type Store struct {
	Node       *Node
	Underlying persist.SaveStore
}

var _ persist.SaveStore = (*Store)(nil)

// Save writes the underlying store first (local durability is never
// hostage to peers), then records + gossips. A p2p recording failure
// is returned so operators notice, but the save is already durable.
// The one refusal that happens before the underlying write is a
// lost quorum lease: another world may own the account, so the
// save must not land anywhere on this node.
func (s *Store) Save(save *persist.PlayerSave, reason string) error {
	n := s.Node
	if err := n.CheckLease(save.DisplayName); err != nil {
		return err
	}
	if err := n.CheckSaveFresh(save); err != nil {
		return err
	}
	if err := s.Underlying.Save(save, reason); err != nil {
		return err
	}
	n.mu.Lock()
	env, err := n.recordSaveLocked(save, reason)
	var bundle *Bundle
	if err == nil {
		key := persist.StorageKey(save.DisplayName, save.EffectiveProfile())
		l := n.logs[key]
		bundle = &Bundle{Envelope: env}
		if l != nil && uint64(len(l.Events)) >= env.LogLen {
			bundle.Events = append([]Event(nil), l.Events[:env.LogLen]...)
		}
	}
	n.mu.Unlock()
	if err != nil {
		return fmt.Errorf("p2psaves: recording save: %w", err)
	}
	if len(n.cfg.Peers) > 0 {
		if n.cfg.SyncGossip {
			n.gossip(bundle)
		} else {
			go n.gossip(bundle)
		}
	}
	return nil
}

// Load returns the character save for login, never a stale one.
// Gossip advances the ledger head without writing the character,
// so the local save can predate the head (the player saved on
// another world, traded items away there, and this world's local
// copy still holds them). Load therefore compares the head seq
// against the seq last applied to the local character
// (applied.json): head ahead of applied means import the head
// envelope first — and if that import fails, fail the load
// rather than return the stale save. A newer peer envelope is
// fetched and imported the same way. Only when the head is
// applied (or there is no head) is the local save returned.
func (s *Store) Load(username string, profile persist.Profile) (*persist.PlayerSave, error) {
	local, localErr := s.Underlying.Load(username, profile)
	n := s.Node
	if len(n.cfg.Peers) > 0 && !n.cfg.DisableFetch {
		bundle, err := n.Fetch(username, profile)
		switch {
		case err != nil:
			// Peers unreachable: fall through to the local
			// head/applied check below. The quorum lease is
			// what keeps a newer save from existing elsewhere
			// while this world could not see it.
			n.logger.Printf("[p2p] fetch %s: %v", username, err)
		case bundle != nil:
			if head := n.Head(username, profile); head == nil || bundle.Envelope.Seq > head.Seq {
				imported, err := s.Import(bundle)
				if err != nil {
					n.logger.Printf("[p2p] import %s seq %d: %v", username, bundle.Envelope.Seq, err)
					// A newer envelope exists but does not
					// validate/import: returning the local
					// save would resurrect spent items.
					return nil, err
				}
				n.logger.Printf("[p2p] imported %s seq %d from world %d", username, bundle.Envelope.Seq, bundle.Envelope.WorldID)
				return imported, nil
			}
		}
	}
	if head := n.Head(username, profile); head != nil &&
		(localErr != nil || n.AppliedSeq(username, profile) < head.Seq) {
		// The head was gossiped (or imported into the ledger)
		// but never written to the local character, or there is
		// no local character yet: apply the head now.
		bundle, err := n.Export(username, profile)
		if err != nil {
			return nil, err
		}
		imported, err := s.Import(bundle)
		if err != nil {
			n.logger.Printf("[p2p] applying head %s seq %d on load: %v", username, head.Seq, err)
			return nil, err
		}
		return imported, nil
	}
	return local, localErr
}

// Exists reports whether the character exists locally or as a
// ledger head (gossip may have delivered a character this world
// has never written locally; Load imports it).
func (s *Store) Exists(username string, profile persist.Profile) bool {
	return s.Underlying.Exists(username, profile) ||
		s.Node.Head(username, profile) != nil
}

// Import accepts a player-held / fetched bundle and writes the
// character into the underlying store, preserving local credentials
// and rights. Returns the imported save as stored. The bundle is
// fully validated before the character is written, and the
// character lands before the ledger commit marker (ImportBundle),
// so a rejected bundle never overwrites the local character and a
// crash mid-import re-imports idempotently instead of leaving the
// ledger ahead of the local save.
func (s *Store) Import(bundle *Bundle) (*persist.PlayerSave, error) {
	if bundle == nil || bundle.Envelope == nil {
		return nil, errors.New("p2psaves: empty bundle")
	}
	env := bundle.Envelope
	profile := persist.Profile(env.Profile)
	local, _ := s.Underlying.Load(env.Account, profile)
	decoded, err := env.DecodeSave()
	if err != nil {
		return nil, err
	}
	merged := RestoreLocalSecrets(decoded, local)
	if merged == nil {
		return nil, errors.New("p2psaves: merging imported save failed")
	}
	merged.Profile = profile
	if err := s.Node.ImportBundle(bundle, func() error {
		return s.Underlying.Save(merged, "p2p-import")
	}); err != nil {
		return nil, err
	}
	// The character now holds this envelope; a later Load must
	// not treat it as unapplied (and a crash before this mark
	// only re-imports the same head idempotently).
	s.Node.MarkApplied(env)
	return merged, nil
}
