package slayer

import (
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/session"
)

// ---- fake session (the prayer/fletching precedent) ----

type fakeSession struct {
	game.SessionPort
	varps      map[int]int
	varbits    map[int]int
	messages   []string
	interfaces []int
	flags      [][4]int
	removals   int
	scripts    []int
	mounts     map[int]*session.SubInterfaceMount
	chatboxID  int
	packets    int
	stackable  map[int]bool
	itemNames  map[int]string
}

func newFakeSession() *fakeSession {
	return &fakeSession{
		varps:     make(map[int]int),
		varbits:   make(map[int]int),
		mounts:    make(map[int]*session.SubInterfaceMount),
		chatboxID: -1,
		stackable: make(map[int]bool),
		itemNames: make(map[int]string),
	}
}

func (s *fakeSession) GetVarp(id int) int       { return s.varps[id] }
func (s *fakeSession) SendVarp(id, value int)   { s.varps[id] = value }
func (s *fakeSession) GetVarbit(id int) int     { return s.varbits[id] }
func (s *fakeSession) SendVarbit(id, value int) { s.varbits[id] = value }
func (s *fakeSession) SendGameMessage(message string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.messages = append(s.messages, message)
}
func (s *fakeSession) SendInterface(id int) { s.interfaces = append(s.interfaces, id) }
func (s *fakeSession) SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int) {
	s.flags = append(s.flags, [4]int{uid, fromSlot, toSlot, flags})
}
func (s *fakeSession) SendClientScript(scriptID int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, scriptID)
}
func (s *fakeSession) SendInterfaceRemoval() { s.removals++; s.chatboxID = -1 }
func (s *fakeSession) MountSubInterface(targetUID, groupID, typ int) *session.SubInterfaceMount {
	mount := &session.SubInterfaceMount{}
	s.mounts[targetUID] = mount
	return mount
}
func (s *fakeSession) GetSubInterfaceAt(targetUID int) (*session.SubInterfaceMount, bool) {
	mount, ok := s.mounts[targetUID]
	return mount, ok
}
func (s *fakeSession) CloseSubInterfaceMount(mount *session.SubInterfaceMount) bool {
	for uid, m := range s.mounts {
		if m == mount {
			delete(s.mounts, uid)
			return true
		}
	}
	return false
}
func (s *fakeSession) SendPacket(packet []byte) { s.packets++ }
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) {
	s.chatboxID = groupID
}
func (s *fakeSession) SendNpcHeadOnInterface(int, int)            {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)              {}
func (s *fakeSession) SendInterfaceAnimation(int, int)            {}
func (s *fakeSession) SendString(string, int)                     {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)         {}
func (s *fakeSession) SendInterfaceScript(int)                    {}
func (s *fakeSession) IsChatboxInterface(groupID int) bool        { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

// fakeItemDefs is a minimal ItemDefinitionSource for the
// fixtures (the admincommands precedent), with item names.
type fakeItemDefs struct {
	names     map[int]string
	stackable map[int]bool
}

func (s *fakeItemDefs) IsStackable(id int) bool      { return s.stackable[id] }
func (s *fakeItemDefs) IsNoted(id int) bool          { return false }
func (s *fakeItemDefs) WeightGrams(id int) int       { return 0 }
func (s *fakeItemDefs) EquipmentSlot(id int) int     { return -1 }
func (s *fakeItemDefs) IsDoubleHanded(id int) bool   { return false }
func (s *fakeItemDefs) Requirements(id int) []int    { return nil }
func (s *fakeItemDefs) CombatRequirement(id int) int { return 0 }
func (s *fakeItemDefs) IsTradeable(id int) bool      { return false }
func (s *fakeItemDefs) IsSellable(id int) bool       { return false }
func (s *fakeItemDefs) IsDropable(id int) bool       { return false }
func (s *fakeItemDefs) UnNote(id int) int            { return id }
func (s *fakeItemDefs) PlaceholderID(id int) int     { return -1 }
func (s *fakeItemDefs) ItemName(id int) string       { return s.names[id] }

var _ game.ItemDefinitionSource = (*fakeItemDefs)(nil)

// ---- player fixture ----

func newTestPlayer(name string) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	sess := newFakeSession()
	p.Session = sess
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillSlayer, 1)
	return p, sess
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

// ---- fixture tables ----

// fixtureTables builds a small deterministic Tables for
// logic tests (no cache involved): two masters with a few
// tasks, a boss task, one unlock and one modifier row.
func fixtureTables() *Tables {
	varps := make(map[string]int)
	for i, name := range append(append([]string{}, requiredVarps...), persistedVarps...) {
		varps[name] = 1000 + i
	}
	varbits := make(map[string]int)
	for i, name := range requiredVarbits {
		varbits[name] = 2000 + i
	}
	// Block slots for the fixture masters.
	for _, blocks := range []string{"turael", "duradel", "krystilia", "konar", "mortimer"} {
		for _, slot := range []string{"1", "2", "3", "4", "5", "6", "diary"} {
			name := "slayer_blocked_" + blocks + "_" + slot
			if _, ok := varbits[name]; !ok {
				varbits[name] = 3000 + len(varbits)
			}
		}
	}
	goblins := &TaskRow{Row: 1, ID: 1, Name: "Goblin", DisplayName: "Goblins"}
	demons := &TaskRow{Row: 2, ID: 2, Name: "Abyssal demon", DisplayName: "Abyssal demons", StatsAll: []StatReq{{Skill: game.SkillSlayer, Level: 85}}}
	bloodveld := &TaskRow{Row: 3, ID: 3, Name: "Bloodveld", DisplayName: "Bloodveld", MinCombat: 50}
	bossTask := &TaskRow{Row: 4, ID: bossTaskID, Name: "Boss", DisplayName: "Boss"}
	rex := &TaskRow{Row: 5, ID: 5, Name: "Dagannoth Rex", DisplayName: "Dagannoth Rex"}
	prime := &TaskRow{Row: 6, ID: 6, Name: "Dagannoth Prime", DisplayName: "Dagannoth Prime"}
	tasks := map[int]*TaskRow{1: goblins, 2: demons, 3: bloodveld, 98: bossTask, 5: rex, 6: prime}
	taskByID := map[int]*TaskRow{1: goblins, 2: demons, 3: bloodveld, 98: bossTask, 5: rex, 6: prime}
	duradel := &Master{
		ID: 5, Names: []string{"Duradel", "Kuradal"}, Blocks: "duradel",
		Combat: 100, Slayer: 50, Points: 15, BlockCost: 100, Bosses: []int{5, 6},
	}
	turael := &Master{
		ID: 1, Names: []string{"Turael", "Aya"}, Blocks: "turael",
		Combat: 0, Slayer: 1, Points: 0, BlockCost: 40, ReplacesTasks: true,
	}
	mortimer := &Master{
		ID: 10, Names: []string{"Mortimer"}, Blocks: "mortimer",
		Combat: 100, Slayer: 70, Points: 0, BlockCost: 120,
	}
	krystilia := &Master{
		ID: 7, Names: []string{"Krystilia"}, Blocks: "krystilia",
		Combat: 0, Slayer: 1, Points: 25, BlockCost: 100, Wilderness: true, Bosses: []int{5},
	}
	konar := &Master{
		ID: 8, Names: []string{"Konar quo Maten"}, Blocks: "konar",
		Combat: 75, Slayer: 1, Points: 18, BlockCost: 80, Locations: true,
	}
	goblinRow := &MasterTaskRow{Row: 1, MasterID: 5, Task: goblins, Weight: 10, Min: 110, Max: 170}
	demonRow := &MasterTaskRow{Row: 2, MasterID: 5, Task: demons, Weight: 5, Min: 110, Max: 170,
		Modifiers: []ModifierRange{{ID: modifierXP, Min: 5, Max: 25}, {ID: modifierQuantity, Min: 5, Max: 50}}}
	bloodveldRow := &MasterTaskRow{Row: 3, MasterID: 5, Task: bloodveld, Weight: 8, Min: 110, Max: 170}
	bossRow := &MasterTaskRow{Row: 4, MasterID: 5, Task: bossTask, Weight: 4, Min: 3, Max: 35}
	duradel.Tasks = []*MasterTaskRow{goblinRow, demonRow, bloodveldRow, bossRow}
	turael.Tasks = []*MasterTaskRow{{Row: 5, MasterID: 1, Task: goblins, Weight: 10, Min: 15, Max: 30}}
	mortimer.Tasks = []*MasterTaskRow{
		{Row: 6, MasterID: 10, Task: goblins, Weight: 10, Min: 110, Max: 170,
			Modifiers: []ModifierRange{{ID: modifierXP, Min: 5, Max: 25}}},
		{Row: 7, MasterID: 10, Task: bloodveld, Weight: 8, Min: 110, Max: 170,
			Modifiers: []ModifierRange{{ID: modifierPoints, Min: 5, Max: 25}}},
	}
	krystilia.Tasks = []*MasterTaskRow{{Row: 8, MasterID: 7, Task: goblins, Weight: 10, Min: 110, Max: 170}, bossRow}
	konar.Tasks = []*MasterTaskRow{{Row: 9, MasterID: 8, Task: goblins, Weight: 10, Min: 110, Max: 170, AreaRows: []int{9}}}
	masters := map[int]*Master{1: turael, 5: duradel, 7: krystilia, 8: konar, 10: mortimer}
	masterByName := map[string]*Master{}
	for _, m := range masters {
		for _, name := range m.Names {
			masterByName[name] = m
		}
	}
	return &Tables{
		Tasks:       tasks,
		TaskByID:    taskByID,
		MasterTasks: map[int][]*MasterTaskRow{1: turael.Tasks, 5: duradel.Tasks, 7: krystilia.Tasks, 8: konar.Tasks, 10: mortimer.Tasks},
		Bosses:      map[int]*TaskRow{5: rex, 6: prime},
		Areas:       map[int]*AreaRow{9: {Row: 9, ID: 9, Text: "in the Slayer Tower", Name: "Slayer Tower", Hint: "The Slayer Tower is north of Canifis.", Boxes: [][4]int{{3400, 3530, 3450, 3580}}}},
		AreaByID:    map[int]*AreaRow{9: {Row: 9, ID: 9, Text: "in the Slayer Tower", Name: "Slayer Tower", Hint: "The Slayer Tower is north of Canifis.", Boxes: [][4]int{{3400, 3530, 3450, 3580}}}},
		Unlocks: map[int]*UnlockRow{
			1: {Row: 1, Bit: 35, Cost: 100, Name: "Bigger and Badder", Tab: 0},
			2: {Row: 2, Bit: 0, Cost: 50, Name: "Test extend", Tab: 1},
		},
		UnlockByBit: map[int]*UnlockRow{
			35: {Row: 1, Bit: 35, Cost: 100, Name: "Bigger and Badder", Tab: 0},
			0:  {Row: 2, Bit: 0, Cost: 50, Name: "Test extend", Tab: 1},
		},
		Modifiers: map[int]*ModifierRow{
			modifierXP:       {ID: modifierXP, Name: "Slayer experience", Requirement: 15},
			modifierQuantity: {ID: modifierQuantity, Name: "Quantity", Requirement: 25},
			modifierPoints:   {ID: modifierPoints, Name: "Slayer points", Requirement: 40},
		},
		Masters:      masters,
		MasterByName: masterByName,
		VarpIDs:      varps,
		VarbitIDs:    varbits,
		// The persisted varp ids, as the real loader fills
		// them from persistedVarps (data.go LoadFromCache).
		PersistedVarpIDs: func() []int {
			var ids []int
			for _, name := range persistedVarps {
				if id, ok := varps[name]; ok {
					ids = append(ids, id)
				}
			}
			return ids
		}(),
		ComponentIDs: map[string]int{
			"slayer_task_choice:content":      (236 << 16) | 3,
			"slayer_task_choice:close_button": (236 << 16) | 4,
		},
		ObjIDs:      map[string]int{},
		NPCIDs:      map[string]int{"CAVE_HORROR": 100, "slayer_master_steve": 6798},
		EnumItems:   cache.ParamsMap{0: 1234},
		EnumAmounts: cache.ParamsMap{1234: 1},
		EnumPrices:  cache.ParamsMap{1234: 10},
		taskLevels:  map[int]int{1: 1, 2: 85, 3: 1, 98: 1, 5: 1, 6: 1},
	}
}

// newTestShared builds a shared with fixture tables and a
// deterministic random draw (the returned func's next value).
func newTestShared(t *testing.T) *shared {
	t.Helper()
	s := newShared(nil)
	s.tables = fixtureTables()
	s.rand = func() float64 { return 0.5 }
	return s
}

// setVarpDirect sets a named varp on the test player without
// a save snapshot.
func setVarpDirect(t *testing.T, s *shared, p *game.Player, name string, value int) {
	t.Helper()
	id, ok := s.tables.VarpID(name)
	if !ok {
		t.Fatalf("varp %q not in fixture tables", name)
	}
	p.Session.(*fakeSession).varps[id] = value
}

// setVarbitDirect sets a named varbit on the test player.
func setVarbitDirect(t *testing.T, s *shared, p *game.Player, name string, value int) {
	t.Helper()
	id, ok := s.tables.VarbitID(name)
	if !ok {
		t.Fatalf("varbit %q not in fixture tables", name)
	}
	p.Session.(*fakeSession).varbits[id] = value
}

// maxOutPlayer gives the test player maxed combat stats.
func maxOutPlayer(p *game.Player) {
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence, game.SkillRanged, game.SkillMagic, game.SkillPrayer} {
		setLevel(p, skill, 99)
	}
	setLevel(p, game.SkillHitpoints, 99)
	setLevel(p, game.SkillSlayer, 99)
}
