package js5

import (
	"encoding/binary"

	"osrs-go-server/internal/cache"
)

// CacheProvider is a Provider over the on-disk cache, mirroring the
// Kotlin gateway's Cache/CacheJs5Provider pair without its patches:
// groups are served exactly as stored, and group 255:255 is the
// master index built from the stored archive indexes.
//
// The Kotlin provider first refreshes a patched cache
// (ClientCachePatches plus the league content in ServedCache) on every
// master-index request. That layer is out of scope here: this provider
// always serves the raw store, so a client gets the unpatched cache.
type CacheProvider struct {
	store cache.RawStore
}

// NewCacheProvider returns a Provider reading groups from store
// (a *cache.Store in production).
func NewCacheProvider(store cache.RawStore) *CacheProvider {
	return &CacheProvider{store: store}
}

// Provide returns the container JS5 sends for archive:group: the
// stored bytes with the disk store's 2-byte version trailer removed
// (Cache.container in the Kotlin gateway, Container.stripVersion).
// Group 255:255 is the master index (see MasterIndex); group
// 255:archive is that archive's stored index container. A group the
// store does not have reports false.
//
// cache.Store.Read reports absence with an error (unknown index,
// out-of-range archive) or, for an in-range but empty index entry,
// with empty bytes; the Kotlin DiskStore returns null for both. Both
// are treated as absent here, as is a stored container too short for
// its own declared length (the Kotlin stripVersion would zero-pad
// that instead).
func (p *CacheProvider) Provide(archive, group int) ([]byte, bool) {
	if archive == masterArchive && group == masterArchive {
		return p.MasterIndex()
	}
	raw, err := p.store.Read(archive, group)
	if err != nil {
		return nil, false
	}
	return stripVersion(raw)
}

// MasterIndex builds group 255:255: for every archive, the CRC32 and
// reference-table version of that archive's index container
// (255:archive, version trailer stripped), eight bytes each in archive
// order, wrapped in an uncompressed container. Archives without an
// index contribute eight zero bytes. This mirrors Cache.masterIndex
// in the Kotlin gateway.
//
// The Kotlin version takes the archive count from the idx255 file
// length (DiskStore.groupCount), which cache.Store does not expose.
// Probing Read(255, archive) reproduces it: in-range entries read back
// (empty when the archive has no index) and out-of-range ones error,
// so the count is one past the highest archive that reads without
// error. The index is rebuilt on every call rather than cached, so it
// always reflects the store; the Kotlin provider caches its prepared
// buffer per refreshed cache instead.
//
// It reports false only when the store has no meta index at all. An
// index container that fails to decode still contributes its CRC, with
// version 0 (the Kotlin table() would throw instead).
func (p *CacheProvider) MasterIndex() ([]byte, bool) {
	// containers[archive] is that archive's index container, or nil
	// when it has none.
	containers := make([][]byte, masterArchive) // archives 0..254
	count := 0
	for archive := 0; archive < masterArchive; archive++ {
		raw, err := p.store.Read(masterArchive, archive)
		if err != nil {
			continue
		}
		count = archive + 1
		if container, ok := stripVersion(raw); ok {
			containers[archive] = container
		}
	}
	if count == 0 {
		return nil, false
	}

	payload := make([]byte, 0, count*8)
	var word [4]byte
	for archive := 0; archive < count; archive++ {
		container := containers[archive]
		if container == nil {
			payload = append(payload, make([]byte, 8)...)
			continue
		}
		binary.BigEndian.PutUint32(word[:], cache.CRC32(container))
		payload = append(payload, word[:]...)
		binary.BigEndian.PutUint32(word[:], uint32(indexVersion(container)))
		payload = append(payload, word[:]...)
	}

	master := make([]byte, 0, 5+len(payload))
	master = append(master, byte(cache.CompressionNone))
	binary.BigEndian.PutUint32(word[:], uint32(len(payload)))
	master = append(master, word[:]...)
	return append(master, payload...), true
}

// indexVersion is the reference-table version of one archive's index
// container, or 0 when the container does not decode.
func indexVersion(container []byte) int32 {
	payload, err := cache.DecodeContainer(container, nil)
	if err != nil {
		return 0
	}
	table, err := cache.DecodeReferenceTable(payload)
	if err != nil {
		return 0
	}
	return table.Revision
}

// stripVersion removes a stored container's version trailer: the
// container is 5 header bytes plus its declared length, plus 4 more
// header bytes when compressed (Container.length/stripVersion in the
// Kotlin gateway). It reports false for bytes too short to be a
// container or shorter than their declared length. The result shares
// the input's backing array; Store.Read returns fresh bytes per call,
// so nothing else observes it.
func stripVersion(raw []byte) ([]byte, bool) {
	if len(raw) < 5 {
		return nil, false
	}
	length := int32(binary.BigEndian.Uint32(raw[1:5]))
	if length < 0 {
		return nil, false
	}
	total := 5 + int64(length)
	if raw[0] != byte(cache.CompressionNone) {
		total += 4
	}
	if total > int64(len(raw)) {
		return nil, false
	}
	return raw[:total], true
}
