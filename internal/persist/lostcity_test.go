package persist

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"
)

// buildLostCitySave writes a version-7 .sav fixture the way
// LostCity's Player.save() does.
func buildLostCitySave(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	u8 := func(v int) { buf.WriteByte(byte(v)) }
	u16 := func(v int) { _ = binary.Write(&buf, binary.BigEndian, uint16(v)) }
	i32 := func(v int) { _ = binary.Write(&buf, binary.BigEndian, int32(v)) }
	varint := func(v int) {
		// Packet.pvarint shape: 7-bit groups, high bit continues.
		if v == 0 {
			u8(0)
			return
		}
		var groups []byte
		for v > 0 {
			groups = append([]byte{byte(v & 0x7f)}, groups...)
			v >>= 7
		}
		for i := 0; i < len(groups)-1; i++ {
			groups[i] |= 0x80
		}
		buf.Write(groups)
	}

	u16(0x2004) // magic
	u16(7)      // version
	u16(3222)   // x (Lumbridge-ish)
	u16(3218)   // z
	u8(0)       // plane
	for _, kit := range []int{1, 255, 18, 26, 33, 36, 42} {
		u8(kit) // hair, beard(-1), body, arms, gloves, legs, boots
	}
	for _, colour := range []int{1, 2, 3, 4, 5} {
		u8(colour)
	}
	u8(1)     // gender
	u16(7500) // run energy 75%
	i32(12345)
	// 21 stats: attack 99 (13,034,431 xp), hitpoints 10, runecraft
	// level 50 xp, placeholders carry junk that must be dropped.
	for stat := 0; stat < 21; stat++ {
		switch stat {
		case 0:
			i32(13034431)
			u8(90) // current below max (drained)
		case 3:
			i32(1184)
			u8(10)
		case 18, 19:
			i32(999999)
			u8(99)
		case 20:
			i32(101333) // level 50
			u8(50)
		default:
			i32(0)
			u8(1)
		}
	}
	// varps (v7 id+varint)
	u16(2)
	u16(101)
	varint(300)
	u16(29)
	varint(7)
	// inventories: inv(93,28), worn(94,14), bank(95,200), quest(500,5)
	u8(4)
	u16(93)
	u16(28)
	for slot := 0; slot < 28; slot++ {
		switch slot {
		case 0:
			u16(995 + 1)
			u8(255)
			i32(1_000_000)
		case 1:
			u16(4151 + 1)
			u8(1)
		default:
			u16(0)
		}
	}
	u16(94)
	u16(14)
	for slot := 0; slot < 14; slot++ {
		if slot == 3 {
			u16(4151 + 1)
			u8(1)
		} else {
			u16(0)
		}
	}
	u16(95)
	u16(200)
	for slot := 0; slot < 200; slot++ {
		if slot == 0 {
			u16(554 + 1)
			u8(100)
		} else {
			u16(0)
		}
	}
	u16(500)
	u16(5)
	for slot := 0; slot < 5; slot++ {
		u16(0)
	}
	// afk zones, chat modes, last login
	u8(1)
	i32(42)
	u16(0)
	u8(0b010101)
	_ = binary.Write(&buf, binary.BigEndian, int64(1700000000000))

	body := buf.Bytes()
	out := append([]byte{}, body...)
	var crc [4]byte
	binary.BigEndian.PutUint32(crc[:], crc32.ChecksumIEEE(body))
	return append(out, crc[:]...)
}

func TestConvertLostCitySave(t *testing.T) {
	imp, err := ConvertLostCitySave(buildLostCitySave(t), "Tyler", "fresh-password")
	if err != nil {
		t.Fatal(err)
	}
	save := imp.Save
	if save.DisplayName != "Tyler" || save.Rights.ID != 0 || save.DonatorRights.ID != 0 {
		t.Errorf("identity/rights = %q/%d/%d", save.DisplayName, save.Rights.ID, save.DonatorRights.ID)
	}
	if save.PasswordHashWithSalt == "fresh-password" || !CheckPassword("fresh-password", save.PasswordHashWithSalt) {
		t.Errorf("password not hashed/verified")
	}
	if save.Position.X != 3222 || save.Position.Y != 3218 || save.Position.Z != 0 {
		t.Errorf("position = %+v", save.Position)
	}
	if save.RunEnergy != 75 {
		t.Errorf("runEnergy = %v", save.RunEnergy)
	}
	if save.Skills.MaxLevel[0] != 99 || save.Skills.Level[0] != 90 || save.Skills.Experience[0] != 13034431 {
		t.Errorf("attack = %+v", save.Skills)
	}
	if save.Skills.MaxLevel[20] != 50 {
		t.Errorf("runecrafting max = %d", save.Skills.MaxLevel[20])
	}
	if save.Skills.Experience[18] != 0 || save.Skills.Experience[19] != 0 {
		t.Errorf("placeholder stats leaked into slayer/farming: %+v", save.Skills.Experience)
	}
	if len(save.Inventory) != 28 || save.Inventory[0].ID != 995 || save.Inventory[0].Amount != 1_000_000 {
		t.Errorf("inventory = %+v", save.Inventory[:2])
	}
	if len(save.Equipment) != 14 || save.Equipment[3].ID != 4151 {
		t.Errorf("equipment = %+v", save.Equipment)
	}
	if len(save.Banks[0]) != 1 || save.Banks[0][0].ID != 554 || save.Banks[0][0].Amount != 100 {
		t.Errorf("bank = %+v", save.Banks)
	}
	wantLook := []int{1, 1, 18, 26, 33, 36, 42, -1, 1, 2, 3, 4, 5}
	for i, want := range wantLook {
		if save.Appearance[i] != want {
			t.Errorf("appearance[%d] = %d, want %d", i, save.Appearance[i], want)
		}
	}
	if _, ok := save.Attributes["lostcity:varps"]; !ok {
		t.Errorf("varps attribute missing")
	}
	dropped := false
	for _, warning := range imp.Warnings {
		if strings.Contains(warning, "dropped container type 500") {
			dropped = true
		}
	}
	if !dropped {
		t.Errorf("warnings = %v", imp.Warnings)
	}
	// The converted save must pass the JSON store's write validation
	// and round-trip through a store.
	store := NewJSONFileStore(t.TempDir())
	if err := store.Save(save, "lostcity-import"); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load("Tyler", ProfileMain)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Skills.MaxLevel[0] != 99 || loaded.Banks[0][0].ID != 554 {
		t.Errorf("round-trip lost data: %+v", loaded.Skills.MaxLevel)
	}
}

func TestConvertLostCitySaveRejects(t *testing.T) {
	good := buildLostCitySave(t)
	cases := map[string][]byte{
		"empty":     {},
		"truncated": good[:len(good)-10],
		"bad crc":   append(append([]byte{}, good[:len(good)-1]...), good[len(good)-1]^0xff),
	}
	// Bad magic with a fixed CRC.
	badMagic := append([]byte{}, good...)
	badMagic[1] = 0x05
	binary.BigEndian.PutUint32(badMagic[len(badMagic)-4:], crc32.ChecksumIEEE(badMagic[:len(badMagic)-4]))
	cases["bad magic"] = badMagic
	// Unsupported version with a fixed CRC.
	badVersion := append([]byte{}, good...)
	badVersion[3] = 8
	binary.BigEndian.PutUint32(badVersion[len(badVersion)-4:], crc32.ChecksumIEEE(badVersion[:len(badVersion)-4]))
	cases["bad version"] = badVersion

	for name, data := range cases {
		if _, err := ConvertLostCitySave(data, "Tyler", "pw"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ConvertLostCitySave(good, "", "pw"); err == nil {
		t.Errorf("empty username accepted")
	}
	if _, err := ConvertLostCitySave(good, "Tyler", ""); err == nil {
		t.Errorf("empty password accepted")
	}
}

func TestLevelForXP(t *testing.T) {
	for xp, want := range map[int]int{0: 1, 83: 2, 1184: 10, 101333: 50, 13034431: 99, 200000000: 99} {
		if got := levelForXP(xp); got != want {
			t.Errorf("levelForXP(%d) = %d, want %d", xp, got, want)
		}
	}
}
