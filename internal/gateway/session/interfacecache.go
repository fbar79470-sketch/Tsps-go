package session

import (
	"encoding/binary"
	"fmt"
	"strings"

	"osrs-go-server/internal/cache"
)

// Cache groups carrying the interface component list and the enum
// definitions, as the Kotlin gateway's cache/InterfaceComponents.kt
// and cache/ConfigTypes.kt EnumTypes read them.
const (
	configEnumGroup = 8
)

// InterfaceComponents is which interface components the client has:
// each interface is a group of the interfaces archive, one file per
// component. TSPS still sends some 317-style flat widget ids (5857,
// 52029 ...), which read as interface 0 with a component it does
// not have, and the official client throws on those — dropping the
// connection once the scene loads and the buffered login packets
// process. Without this wired into DownHooks.Exists, component
// updates pass through unchecked (the login burst carries an
// IF_SETTEXT to flat uid 5857).
type InterfaceComponents struct {
	components map[int]bool // uid (interface<<16 | component)
	Interfaces int
}

// Exists reports whether the client has component uid.
func (c *InterfaceComponents) Exists(uid int) bool {
	return c != nil && c.components[uid]
}

// LoadInterfaceComponents reads the interfaces archive index: every
// group is an interface, every file in it a component.
func LoadInterfaceComponents(store *cache.Store) (*InterfaceComponents, error) {
	idx, err := cache.NewCacheIndexFromStore(cache.IndexInterfaces, store)
	if err != nil {
		return nil, fmt.Errorf("session: interface components index: %w", err)
	}
	out := &InterfaceComponents{components: make(map[int]bool)}
	for _, group := range idx.ArchiveIDs() {
		files, ok := idx.FileIDs(group)
		if !ok {
			continue
		}
		out.Interfaces++
		for _, file := range files {
			out.components[group<<16|file] = true
		}
	}
	if out.Interfaces == 0 {
		return nil, fmt.Errorf("session: interface components: no interfaces in index %d", cache.IndexInterfaces)
	}
	return out, nil
}

// EnumTypes is the cache enum definitions' int values, decoded
// lazily per enum as Kotlin's EnumTypes does. The interface tree
// uses the per-root redirect enums (1129/1131/1132/1745) to move
// gameframe mounts addressed on root 161 to the active root;
// without them mounts reach a fixed/modern root unredirected.
type EnumTypes struct {
	files   map[int][]byte
	decoded map[int]map[int]int
}

// Lookup returns enum enumID's int value for key.
func (e *EnumTypes) Lookup(enumID, key int) (int, bool) {
	if e == nil {
		return 0, false
	}
	values, ok := e.decoded[enumID]
	if !ok {
		values = decodeEnumIntValues(e.files[enumID])
		e.decoded[enumID] = values
	}
	value, ok := values[key]
	return value, ok
}

// LoadEnumTypes reads every enum file from the config archive.
func LoadEnumTypes(store *cache.Store) (*EnumTypes, error) {
	idx, err := cache.NewCacheIndexFromStore(cache.IndexConfigs, store)
	if err != nil {
		return nil, fmt.Errorf("session: enum types config index: %w", err)
	}
	archive, err := idx.GetArchive(configEnumGroup, nil)
	if err != nil {
		return nil, fmt.Errorf("session: enum types group: %w", err)
	}
	files, ok := idx.FileIDs(configEnumGroup)
	if !ok || len(files) == 0 {
		return nil, fmt.Errorf("session: enum types: no enum group %d in config index", configEnumGroup)
	}
	out := &EnumTypes{files: make(map[int][]byte, len(files)), decoded: make(map[int]map[int]int)}
	for _, id := range files {
		if data, ok := archive.GetFile(id); ok {
			out.files[id] = data
		}
	}
	return out, nil
}

// decodeEnumIntValues walks one enum file collecting its int
// values (opcode 6), keyed by key, as Kotlin's EnumTypes.decode.
// A malformed file decodes to what was read before the damage.
func decodeEnumIntValues(data []byte) map[int]int {
	values := make(map[int]int)
	r := &enumReader{data: data}
	for {
		op, ok := r.u8()
		if !ok || op == 0 {
			return values
		}
		switch op {
		case 1, 2:
			if _, ok := r.u8(); !ok {
				return values
			}
		case 3:
			if _, ok := r.jstr(); !ok {
				return values
			}
		case 4:
			if _, ok := r.i32(); !ok {
				return values
			}
		case 5:
			count, ok := r.u16()
			if !ok {
				return values
			}
			for i := 0; i < count; i++ {
				if _, ok := r.i32(); !ok {
					return values
				}
				if _, ok := r.jstr(); !ok {
					return values
				}
			}
		case 6:
			count, ok := r.u16()
			if !ok {
				return values
			}
			for i := 0; i < count; i++ {
				key, ok := r.i32()
				if !ok {
					return values
				}
				value, ok := r.i32()
				if !ok {
					return values
				}
				values[key] = value
			}
		default:
			return values
		}
	}
}

type enumReader struct {
	data []byte
}

func (r *enumReader) u8() (int, bool) {
	if len(r.data) < 1 {
		return 0, false
	}
	v := int(r.data[0])
	r.data = r.data[1:]
	return v, true
}

func (r *enumReader) u16() (int, bool) {
	if len(r.data) < 2 {
		return 0, false
	}
	v := int(binary.BigEndian.Uint16(r.data))
	r.data = r.data[2:]
	return v, true
}

func (r *enumReader) i32() (int, bool) {
	if len(r.data) < 4 {
		return 0, false
	}
	v := int(int32(binary.BigEndian.Uint32(r.data)))
	r.data = r.data[4:]
	return v, true
}

func (r *enumReader) jstr() (string, bool) {
	end := strings.IndexByte(string(r.data), 0)
	if end < 0 {
		return "", false
	}
	s := string(r.data[:end])
	r.data = r.data[end+1:]
	return s, true
}
