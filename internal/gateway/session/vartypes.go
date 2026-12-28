package session

import (
	"encoding/binary"
	"fmt"

	"osrs-go-server/internal/cache"
)

// Cache config-archive groups carrying the var definitions, as the
// Kotlin gateway's cache/ConfigTypes.kt VarTypes reads them.
const (
	configVarbitGroup = 14
	configVarpGroup   = 16
)

// LoadVarTypes reads the var configuration from the cache config
// index: the varp count is one past the last varp file id (the
// size of the client's varp array — TSPS uses ids past it for its
// own state, and sending one makes the real client index past
// that array and drop the connection), and each varbit file
// carries its varp/lsb/msb. Without this wired into DownHooks.Vars
// the varp mirror lets TSPS-internal varp ids (7990-7999 at login)
// through unchecked and drops every varbit update instead of
// folding it into its varp.
func LoadVarTypes(store *cache.Store) (StaticVarTypes, error) {
	idx, err := cache.NewCacheIndexFromStore(cache.IndexConfigs, store)
	if err != nil {
		return StaticVarTypes{}, fmt.Errorf("session: var types config index: %w", err)
	}
	varpFiles, ok := idx.FileIDs(configVarpGroup)
	if !ok || len(varpFiles) == 0 {
		return StaticVarTypes{}, fmt.Errorf("session: var types: no varp group %d in config index", configVarpGroup)
	}
	types := StaticVarTypes{
		Count:   varpFiles[len(varpFiles)-1] + 1,
		Varbits: make(map[int]VarbitDef),
	}
	archive, err := idx.GetArchive(configVarbitGroup, nil)
	if err != nil {
		return StaticVarTypes{}, fmt.Errorf("session: var types varbit group: %w", err)
	}
	varbitFiles, ok := idx.FileIDs(configVarbitGroup)
	if !ok {
		return StaticVarTypes{}, fmt.Errorf("session: var types: no varbit group %d in config index", configVarbitGroup)
	}
	for _, id := range varbitFiles {
		data, ok := archive.GetFile(id)
		if !ok {
			continue
		}
		if def, ok := parseVarbitDef(data); ok {
			types.Varbits[id] = def
		}
	}
	return types, nil
}

// parseVarbitDef decodes one varbit config file: opcode 1 carries
// the varp (u16), lsb and msb bytes; opcode 0 ends the file. A
// file with no opcode 1 has no varp and reports ok=false, as the
// Kotlin VarTypes drops varbits whose varp is unset.
func parseVarbitDef(data []byte) (VarbitDef, bool) {
	var def VarbitDef
	found := false
	for len(data) > 0 {
		op := data[0]
		data = data[1:]
		switch op {
		case 0:
			return def, found
		case 1:
			if len(data) < 4 {
				return VarbitDef{}, false
			}
			def = VarbitDef{
				Varp: int(binary.BigEndian.Uint16(data)),
				LSB:  int(data[2]),
				MSB:  int(data[3]),
			}
			found = true
			data = data[4:]
		default:
			return def, found
		}
	}
	return def, found
}
