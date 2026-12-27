package persist

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"strconv"
	"time"
)

// LostCity save import (Phase 146, Tyler ordered): converts a
// LostCity (2004 RS2, LostCityRS/Engine-TS PlayerLoading /
// Player.save) binary .sav player file into a Go PlayerSave.
//
// Format (big-endian; see PHASE146_PLAN.md for the full layout):
// u16 magic 0x2004, u16 version (<= 7), position, body kits,
// colours, gender, run energy, playtime, 21 stats (XP + current
// level), varps, inventories, then version-gated afk zones / chat
// modes / last login, and a CRC32-IEEE trailer. The file carries
// NO username, password, or rights: the filename is the username
// and credentials live in LostCity's login server. Import
// therefore always sets a fresh local password and resets rights.
//
// Conversion is fail-closed: bad magic/version/CRC, truncation,
// trailing bytes, or out-of-range values reject the whole file.
// Inventories older than v5 carry no size (it came from cache
// config), so they are rejected rather than guessed.

const (
	lostCityMagic      = 0x2004
	lostCityMaxVersion = 7
	// lostCityStatCount is the 21 saved stats: Attack..Thieving
	// (0-17), two placeholders (18/19), Runecraft (20).
	lostCityStatCount = 21
	// Inventory type ids (inv config lineage shared with the worn
	// inventory 94 this server already sends): 93 inventory,
	// 94 worn, 95 bank. A size fallback covers forks whose inv
	// config order differs.
	lostCityInvInventory = 93
	lostCityInvWorn      = 94
	lostCityInvBank      = 95

	lostCityMaxXP       = 200_000_000
	lostCityMaxInvSize  = 10_000
	lostCityMaxVarps    = 10_000
	lostCityMaxItemID   = 200_000
	lostCityMaxItemCnt  = 2_147_483_647
	lostCityMaxCoord    = 16_384
	lostCityMaxSaveSize = 4 * 1024 * 1024
)

// LostCityImport is the converted save plus a human summary of
// what landed and what was dropped, for the WorldAdmin panel.
type LostCityImport struct {
	Save     *PlayerSave
	Version  int
	Warnings []string
	Summary  map[string]any
}

type lostCityReader struct {
	data []byte
	pos  int
}

func (r *lostCityReader) take(n int) ([]byte, error) {
	if n < 0 || r.pos+n > len(r.data) {
		return nil, fmt.Errorf("lostcity: truncated save file")
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}

func (r *lostCityReader) u8() (int, error) {
	b, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return int(b[0]), nil
}

func (r *lostCityReader) u16() (int, error) {
	b, err := r.take(2)
	if err != nil {
		return 0, err
	}
	return int(binary.BigEndian.Uint16(b)), nil
}

func (r *lostCityReader) i32() (int, error) {
	b, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return int(int32(binary.BigEndian.Uint32(b))), nil
}

func (r *lostCityReader) i64() (int64, error) {
	b, err := r.take(8)
	if err != nil {
		return 0, err
	}
	return int64(binary.BigEndian.Uint64(b)), nil
}

// varint is Packet.gvarint: 7 bits per byte, high bit continues,
// most-significant group first.
func (r *lostCityReader) varint() (int, error) {
	result := 0
	for i := 0; ; i++ {
		if i > 5 {
			return 0, fmt.Errorf("lostcity: varint too long")
		}
		b, err := r.u8()
		if err != nil {
			return 0, err
		}
		if b&0x80 == 0 {
			return int(int32(result | b)), nil
		}
		result = (result | (b & 0x7f)) << 7
		if result > math.MaxUint32 {
			return 0, fmt.Errorf("lostcity: varint out of range")
		}
	}
}

// levelForXP is the standard RS experience table (LostCity
// getLevelByExp): level 1 at 0 XP, 99 at 13,034,431.
func levelForXP(xp int) int {
	level := 1
	points := 0
	for l := 1; l < 99; l++ {
		points += int(math.Floor(float64(l) + 300*math.Pow(2, float64(l)/7)))
		if xp >= points/4 {
			level = l + 1
		} else {
			break
		}
	}
	return level
}

type lostCityInventory struct {
	typeID int
	items  []Item // slot-ordered, EmptyItem for gaps
	filled int
}

// ConvertLostCitySave parses data as a LostCity .sav and builds a
// PlayerSave for username with a fresh local password. Rights and
// donator rights reset to none; nothing credential-shaped is read
// from the file (it has none).
func ConvertLostCitySave(data []byte, username, password string) (*LostCityImport, error) {
	if len(data) == 0 || len(data) > lostCityMaxSaveSize {
		return nil, fmt.Errorf("lostcity: save file size %d out of range", len(data))
	}
	if username == "" {
		return nil, fmt.Errorf("lostcity: username is required (the save file does not carry one)")
	}
	if password == "" {
		return nil, fmt.Errorf("lostcity: a fresh local password is required")
	}
	if len(data) < 8 {
		return nil, fmt.Errorf("lostcity: truncated save file")
	}
	body := data[:len(data)-4]
	storedCRC := binary.BigEndian.Uint32(data[len(data)-4:])
	if crc32.ChecksumIEEE(body) != storedCRC {
		return nil, fmt.Errorf("lostcity: incorrect save checksum")
	}

	r := &lostCityReader{data: body}
	magic, err := r.u16()
	if err != nil {
		return nil, err
	}
	if magic != lostCityMagic {
		return nil, fmt.Errorf("lostcity: invalid save file (bad magic)")
	}
	version, err := r.u16()
	if err != nil {
		return nil, err
	}
	if version > lostCityMaxVersion {
		return nil, fmt.Errorf("lostcity: unsupported save version %d", version)
	}

	x, err := r.u16()
	if err != nil {
		return nil, err
	}
	z, err := r.u16()
	if err != nil {
		return nil, err
	}
	plane, err := r.u8()
	if err != nil {
		return nil, err
	}
	if x > lostCityMaxCoord || z > lostCityMaxCoord || plane > 3 {
		return nil, fmt.Errorf("lostcity: position %d,%d,%d out of range", x, z, plane)
	}
	bodyKits := make([]int, 7)
	for i := range bodyKits {
		v, err := r.u8()
		if err != nil {
			return nil, err
		}
		if v == 255 {
			v = -1
		}
		bodyKits[i] = v
	}
	colours := make([]int, 5)
	for i := range colours {
		if colours[i], err = r.u8(); err != nil {
			return nil, err
		}
	}
	gender, err := r.u8()
	if err != nil {
		return nil, err
	}
	if gender > 1 {
		return nil, fmt.Errorf("lostcity: gender %d out of range", gender)
	}
	runEnergy, err := r.u16()
	if err != nil {
		return nil, err
	}
	if runEnergy > 10000 {
		return nil, fmt.Errorf("lostcity: run energy %d out of range", runEnergy)
	}
	var playtime int
	if version >= 2 {
		if playtime, err = r.i32(); err != nil {
			return nil, err
		}
	} else if playtime, err = r.u16(); err != nil {
		return nil, err
	}

	skills := DefaultSkills()
	totalLevel := 0
	for stat := 0; stat < lostCityStatCount; stat++ {
		xp, err := r.i32()
		if err != nil {
			return nil, err
		}
		current, err := r.u8()
		if err != nil {
			return nil, err
		}
		if xp < 0 || xp > lostCityMaxXP {
			return nil, fmt.Errorf("lostcity: stat %d xp %d out of range", stat, xp)
		}
		if current > 99 {
			return nil, fmt.Errorf("lostcity: stat %d level %d out of range", stat, current)
		}
		// Identity map 0-17; 18/19 are placeholders (Slayer and
		// Farming did not exist in 2004) and are dropped;
		// Runecraft 20 maps to Runecrafting 20.
		if stat == 18 || stat == 19 {
			continue
		}
		maxLevel := levelForXP(xp)
		skills.Experience[stat] = xp
		skills.MaxLevel[stat] = maxLevel
		skills.Level[stat] = current
		totalLevel += maxLevel
	}

	varpCount, err := r.u16()
	if err != nil {
		return nil, err
	}
	if varpCount > lostCityMaxVarps {
		return nil, fmt.Errorf("lostcity: varp count %d out of range", varpCount)
	}
	varps := map[string]int{}
	for i := 0; i < varpCount; i++ {
		if version >= 7 {
			id, err := r.u16()
			if err != nil {
				return nil, err
			}
			value, err := r.varint()
			if err != nil {
				return nil, err
			}
			varps[strconv.Itoa(id)] = value
		} else {
			value, err := r.i32()
			if err != nil {
				return nil, err
			}
			if value != 0 {
				varps[strconv.Itoa(i)] = value
			}
		}
	}

	invCount, err := r.u8()
	if err != nil {
		return nil, err
	}
	var inventories []lostCityInventory
	for i := 0; i < invCount; i++ {
		typeID, err := r.u16()
		if err != nil {
			return nil, err
		}
		if version < 5 {
			return nil, fmt.Errorf("lostcity: save version %d inventories carry no size; re-save on a current LostCity server first", version)
		}
		size, err := r.u16()
		if err != nil {
			return nil, err
		}
		if size > lostCityMaxInvSize {
			return nil, fmt.Errorf("lostcity: inventory %d size %d out of range", typeID, size)
		}
		inv := lostCityInventory{typeID: typeID, items: make([]Item, size)}
		for slot := 0; slot < size; slot++ {
			rawID, err := r.u16()
			if err != nil {
				return nil, err
			}
			if rawID == 0 {
				inv.items[slot] = EmptyItem()
				continue
			}
			id := rawID - 1
			count, err := r.u8()
			if err != nil {
				return nil, err
			}
			if count == 255 {
				if count, err = r.i32(); err != nil {
					return nil, err
				}
			}
			if id > lostCityMaxItemID || count <= 0 || count > lostCityMaxItemCnt {
				return nil, fmt.Errorf("lostcity: inventory %d slot %d item %d x%d out of range", typeID, slot, id, count)
			}
			inv.items[slot] = Item{ID: id, Amount: count}
			inv.filled++
		}
		inventories = append(inventories, inv)
	}

	var afkZones []int
	lastAfkZone := 0
	if version >= 3 {
		count, err := r.u8()
		if err != nil {
			return nil, err
		}
		for i := 0; i < count; i++ {
			v, err := r.i32()
			if err != nil {
				return nil, err
			}
			afkZones = append(afkZones, v)
		}
		if lastAfkZone, err = r.u16(); err != nil {
			return nil, err
		}
	}
	chatModes := -1
	if version >= 4 {
		if chatModes, err = r.u8(); err != nil {
			return nil, err
		}
	}
	var lastLogin int64
	if version >= 6 {
		if lastLogin, err = r.i64(); err != nil {
			return nil, err
		}
	}
	if r.pos != len(body) {
		return nil, fmt.Errorf("lostcity: %d trailing bytes after save data", len(body)-r.pos)
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	save := &PlayerSave{
		DisplayName:          username,
		CreationDate:         time.Now().UnixMilli(),
		PasswordHashWithSalt: hash,
		Rights:               RightsByID(0),
		DonatorRights:        donatorRightsByID(0),
		Position:             &Location{X: x, Y: z, Z: plane},
		SpellBook:            SpellBook{InterfaceID: SpellbookNormalInterfaceID},
		AutocastSpellId:      -1,
		AutoRetaliate:        true,
		AudioSettings:        map[int]int{},
		SpecPercentage:       100,
		Running:              runEnergy > 0,
		RunEnergy:            float64(runEnergy) / 100,
		Inventory:            fitItems(nil, InventorySize),
		Equipment:            fitItems(nil, EquipmentSize),
		// gender, head, chest, arms, hands, legs, feet, beard,
		// then the 5 colours. LostCity body order is hair, beard,
		// body, arms, gloves, legs, boots.
		Appearance: []int{
			gender, bodyKits[0], bodyKits[2], bodyKits[3],
			bodyKits[4], bodyKits[5], bodyKits[6], bodyKits[1],
			colours[0], colours[1], colours[2], colours[3], colours[4],
		},
		Skills:               skills,
		QuickPrayers:         []*QuickPrayer{},
		Friends:              []string{},
		Ignores:              []string{},
		FriendRanks:          map[string]int{},
		FriendsChatEntryRank: -1,
		FriendsChatTalkRank:  -1,
		FriendsChatKickRank:  2,
		Banks:                Banks{},
		Flags:                []string{},
		Attributes:           map[string]json.RawMessage{},
	}

	warnings := []string{
		"quest progress (varps) preserved raw under lostcity:varps, not mapped to quests",
		"item ids carried as-is from 2004; any later renumbering is not translated",
	}
	summary := map[string]any{
		"username": username, "version": version,
		"position":   map[string]any{"x": x, "y": z, "z": plane},
		"totalLevel": totalLevel, "varps": len(varps),
	}
	placed := map[string]bool{}
	for _, inv := range inventories {
		kind := ""
		switch {
		case inv.typeID == lostCityInvInventory:
			kind = "inventory"
		case inv.typeID == lostCityInvWorn:
			kind = "equipment"
		case inv.typeID == lostCityInvBank:
			kind = "bank"
		case len(inv.items) == InventorySize && !placed["inventory"]:
			kind = "inventory"
		case len(inv.items) == EquipmentSize && !placed["equipment"]:
			kind = "equipment"
		case len(inv.items) >= 100:
			kind = "bank"
		}
		if kind == "" || placed[kind] {
			warnings = append(warnings, fmt.Sprintf(
				"dropped container type %d (%d items): no matching inventory/equipment/bank slot", inv.typeID, inv.filled))
			continue
		}
		placed[kind] = true
		switch kind {
		case "inventory":
			save.Inventory = fitItems(inv.items, InventorySize)
		case "equipment":
			save.Equipment = fitItems(inv.items, EquipmentSize)
		case "bank":
			items := inv.items
			for len(items) > 0 && items[len(items)-1].ID == -1 {
				items = items[:len(items)-1]
			}
			save.Banks[0] = items
		}
		summary[kind+"Items"] = inv.filled
	}
	for _, kind := range []string{"inventory", "equipment", "bank"} {
		if !placed[kind] {
			summary[kind+"Items"] = 0
		}
	}

	setAttr := func(key string, value any) {
		if raw, err := json.Marshal(value); err == nil {
			save.Attributes[key] = raw
		}
	}
	if len(varps) > 0 {
		setAttr("lostcity:varps", varps)
	}
	setAttr("lostcity:import", map[string]any{
		"version": version, "playtime": playtime, "chatModes": chatModes,
		"afkZones": afkZones, "lastAfkZone": lastAfkZone, "lastLogin": lastLogin,
		"importedAt": time.Now().UnixMilli(),
	})

	return &LostCityImport{Save: save, Version: version, Warnings: warnings, Summary: summary}, nil
}
