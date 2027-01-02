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

// Load returns the local save, importing a newer peer envelope first
// when one exists and validates.
func (s *Store) Load(username string, profile persist.Profile) (*persist.PlayerSave, error) {
	local, localErr := s.Underlying.Load(username, profile)
	n := s.Node
	if len(n.cfg.Peers) == 0 || n.cfg.DisableFetch {
		if localErr != nil && n.Head(username, profile) != nil {
			if bundle, err := n.Export(username, profile); err == nil {
				return s.Import(bundle)
			}
		}
		return local, localErr
	}
	bundle, err := n.Fetch(username, profile)
	if err != nil {
		n.logger.Printf("[p2p] fetch %s: %v", username, err)
		return local, localErr
	}
	if bundle == nil {
		return local, localErr
	}
	head := n.Head(username, profile)
	if head != nil && bundle.Envelope.Seq <= head.Seq {
		if localErr == nil {
			return local, nil
		}
		// Gossip delivered the envelope but this world has no local
		// character yet: import the head we already hold.
		localBundle, err := n.Export(username, profile)
		if err != nil {
			return local, localErr
		}
		return s.Import(localBundle)
	}
	imported, err := s.Import(bundle)
	if err != nil {
		n.logger.Printf("[p2p] import %s seq %d: %v", username, bundle.Envelope.Seq, err)
		return local, localErr
	}
	n.logger.Printf("[p2p] imported %s seq %d from world %d", username, bundle.Envelope.Seq, bundle.Envelope.WorldID)
	return imported, nil
}

// Exists reports underlying existence.
func (s *Store) Exists(username string, profile persist.Profile) bool {
	return s.Underlying.Exists(username, profile)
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
	return merged, nil
}
