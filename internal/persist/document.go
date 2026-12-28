package persist

import (
	"errors"
	"fmt"
	"time"
)

// Remote registry documents (Phase 179, central save service).
//
// Accounts, DisplayNames and Punishment are whole-registry state:
// Phase 175 shared them between world processes as files (lock +
// reload-on-change). The save service shares the same registries as
// versioned documents over HTTP instead. A DocumentStore is the
// transport seam; internal/savesvc's client implements it, and
// EnableRemote on each registry hooks the same reload/save points
// the shared-file mode uses:
//
//   - structural writes fetch the newest document first, mutate,
//     then compare-and-swap on its version. A version conflict
//     (another world wrote in between) fails the operation with
//     ErrDocumentConflict and changes nothing remotely; the caller
//     retries and the retry starts from the newest state. Updates
//     are never silently lost or merged.
//   - reads reload at most once per remoteReloadInterval, and only
//     when the version moved (the transport answers "unchanged"
//     cheaply). A failed reload keeps the last known state, exactly
//     as shared-file mode keeps state on a failed re-read; login
//     still fails closed through the lease and character-save
//     paths, which have no cached fallback.

// DocumentStore transports versioned whole-registry documents.
// Versions start at 1 for the first stored body; version 0 means
// "no document stored yet" and is the compare-and-swap base for
// creating one.
type DocumentStore interface {
	// LoadDocument fetches name's document. When knownVersion
	// equals the stored version it may return changed=false with a
	// nil body. found=false means no document is stored (version
	// is then 0).
	LoadDocument(name string, knownVersion int64) (body []byte, version int64, found, changed bool, err error)
	// SaveDocument stores body iff the stored version still equals
	// version (0 = still absent), returning the new version. A
	// version mismatch returns ErrDocumentConflict.
	SaveDocument(name string, body []byte, version int64) (newVersion int64, err error)
}

// ErrDocumentConflict reports a compare-and-swap version mismatch:
// another writer stored a newer document first.
var ErrDocumentConflict = errors.New("persist: document version conflict (another world wrote first; retry)")

// remoteReloadInterval bounds how often registry reads check the
// save service for a newer document version.
const remoteReloadInterval = time.Second

// remoteDocument is one registry's binding to a DocumentStore.
// Guarded by the owning registry's mutex.
type remoteDocument struct {
	store     DocumentStore
	name      string
	version   int64 // last known stored version, 0 = absent
	lastCheck time.Time
	now       func() time.Time
}

func newRemoteDocument(store DocumentStore, name string) *remoteDocument {
	return &remoteDocument{store: store, name: name, now: time.Now}
}

// due reports whether a read should check for a newer version.
func (r *remoteDocument) due() bool {
	return r.now().Sub(r.lastCheck) >= remoteReloadInterval
}

// fetch loads the document when due (or always, when force).
// changed=false means the caller's state is already current (not
// due, unchanged version, or still absent). On error the version
// bookkeeping is untouched except lastCheck, so retries throttle
// the same way successful checks do.
func (r *remoteDocument) fetch(force bool) (body []byte, found, changed bool, err error) {
	if !force && !r.due() {
		return nil, r.version > 0, false, nil
	}
	r.lastCheck = r.now()
	body, version, found, changed, err := r.store.LoadDocument(r.name, r.version)
	if err != nil {
		return nil, false, false, err
	}
	if !found {
		// Absent now. If we previously held a version, the
		// document was deleted under us: that is a change to an
		// empty registry, reported with a nil body.
		changed = r.version != 0
		r.version = 0
		return nil, false, changed, nil
	}
	r.version = version
	return body, true, changed, nil
}

// save compare-and-swaps body over the last known version.
func (r *remoteDocument) save(body []byte) error {
	newVersion, err := r.store.SaveDocument(r.name, body, r.version)
	if err != nil {
		return err
	}
	r.version = newVersion
	r.lastCheck = r.now()
	return nil
}

// errRemoteAbsentLocalPresent is the fail-closed boot guard: the
// service has no document yet but this process loaded local state,
// so starting would silently shadow real saves with an empty
// registry. The import tool is the explicit way across.
func errRemoteAbsentLocalPresent(name string) error {
	return fmt.Errorf("persist: save service has no %q document yet but local %s state exists; run --import-saves first (refusing to start empty over existing saves)", name, name)
}
