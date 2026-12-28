// Ectofuntus behaviour tests (fixtures only, no live
// server).
package ectofuntus

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- fixtures ----

type typedMessage struct {
	chatType int
	message  string
}

type soundEffect struct {
	id    int
	delay int
}

type varbitSend struct {
	id    int
	value int
}

// fakeSession is a minimal session recording messages,
// typed messages, sounds, varbits and statement strings
// (the prayer fakeSession precedent, extended).
type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	typed     []typedMessage
	sounds    []soundEffect
	varbits   []varbitSend
	strings   []string
}

func (s *fakeSession) SendGameMessage(message string) { s.messages = append(s.messages, message) }
func (s *fakeSession) SendTypedGameMessage(chatType int, message, from string) {
	s.typed = append(s.typed, typedMessage{chatType: chatType, message: message})
}
func (s *fakeSession) SendSoundEffect(soundID, loopType, delay, volume int) {
	s.sounds = append(s.sounds, soundEffect{id: soundID, delay: delay})
}
func (s *fakeSession) SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int) {
}
func (s *fakeSession) SendVarbit(id, value int) {
	s.varbits = append(s.varbits, varbitSend{id: id, value: value})
}
func (s *fakeSession) SendDestination(x, y int)                       {}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(text string, uid int)                { s.strings = append(s.strings, text) }
func (s *fakeSession) SendClientScript(int, ...game.ClientScriptArg)  {}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int)     {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)             {}
func (s *fakeSession) SendInterfaceScript(int)                        {}
func (s *fakeSession) SendInterfaceRemoval()                          { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool            { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func())     { present() }

func (s *fakeSession) hasMessage(want string) bool {
	for _, m := range s.messages {
		if strings.Contains(m, want) {
			return true
		}
	}
	return false
}

func (s *fakeSession) typedCount(chatType int, want string) int {
	n := 0
	for _, m := range s.typed {
		if m.chatType == chatType && m.message == want {
			n++
		}
	}
	return n
}

func (s *fakeSession) hasTyped(chatType int, want string) bool {
	return s.typedCount(chatType, want) > 0
}

func (s *fakeSession) soundCount(id int) int {
	n := 0
	for _, got := range s.sounds {
		if got.id == id {
			n++
		}
	}
	return n
}

func (s *fakeSession) lastVarbit(id int) (int, bool) {
	for i := len(s.varbits) - 1; i >= 0; i-- {
		if s.varbits[i].id == id {
			return s.varbits[i].value, true
		}
	}
	return 0, false
}

func (s *fakeSession) hasStatement(want string) bool {
	for _, text := range s.strings {
		if text == want {
			return true
		}
	}
	return false
}

// fakeItemDefs is a minimal ItemDefinitionSource with the
// name capability (the herblore fakeItemDefs precedent):
// ecto-tokens stack, everything else does not.
type fakeItemDefs struct{ names map[int]string }

func (s *fakeItemDefs) IsStackable(id int) bool      { return id == EctoTokenID }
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

// fixtureResolver maps every transcribed gameval to a
// deterministic fake id, with a separate range per kind
// (the prayer fixture precedent).
type fixtureResolver struct {
	objs      map[string]int
	seqs      map[string]int
	spotanims map[string]int
	varbits   map[string]int
	locs      map[string]int
}

func (r fixtureResolver) ObjID(name string) (int, bool, error) {
	id, ok := r.objs[name]
	return id, ok, nil
}
func (r fixtureResolver) SeqID(name string) (int, bool, error) {
	id, ok := r.seqs[name]
	return id, ok, nil
}
func (r fixtureResolver) SpotanimID(name string) (int, bool, error) {
	id, ok := r.spotanims[name]
	return id, ok, nil
}
func (r fixtureResolver) VarbitID(name string) (int, bool, error) {
	id, ok := r.varbits[name]
	return id, ok, nil
}
func (r fixtureResolver) LocID(name string) (int, bool, error) {
	id, ok := r.locs[name]
	return id, ok, nil
}

func newFixtureResolver() fixtureResolver {
	r := fixtureResolver{
		objs:      make(map[string]int),
		seqs:      make(map[string]int),
		spotanims: make(map[string]int),
		varbits:   make(map[string]int),
		locs:      make(map[string]int),
	}
	for i, row := range bonemealRows {
		r.objs[row.Obj] = 3000 + i
	}
	for i, link := range boneLinks {
		r.objs[link.Obj] = 4000 + i
	}
	// The ground-only bones resolve as items but carry no
	// link (the TS test's ground-only case).
	r.objs["bull_bones"] = 4100
	r.objs["giant_bones"] = 4101
	for i, name := range zealotPieceGamevals {
		r.objs[name] = 5000 + i
	}
	for i, name := range []string{
		"ahoy_bone_dump", "ahoy_bone_grind", "ahoy_fillbucket_bonedust",
		"ahoy_prayer", "ahoy_ecto_teleport", "quest_ahoy_human_filling_bucket",
		"human_pickupfloor",
	} {
		r.seqs[name] = 6000 + i
	}
	r.spotanims["ectophial_pour_spotanim"] = 6100
	for i, name := range []string{
		"ahoy_ectotokens_base", "ahoy_ectotokens_more", "ahoy_grinder_status", "busy",
	} {
		r.varbits[name] = 6200 + i
	}
	for i, name := range []string{
		"ahoy_ectofuntus", "ahoy_grinder_loader", "ahoy_grinder_handle", "ahoy_grinder_chute",
	} {
		r.locs[name] = 6300 + i
	}
	return r
}

// fixtureID returns the fixture obj id for a gameval.
func fixtureID(obj string) int {
	return newFixtureResolver().objs[obj]
}

// loadFixtureTables loads the tables over the fixture
// resolver.
func loadFixtureTables(t *testing.T) *Tables {
	t.Helper()
	tables, err := Load(newFixtureResolver())
	if err != nil {
		t.Fatalf("Load(fixture) = %v", err)
	}
	return tables
}

type emittedEvent struct {
	name    string
	payload any
}

type emittedList []emittedEvent

func (e *emittedList) find(name string) []any {
	var out []any
	for _, ev := range *e {
		if ev.name == name {
			out = append(out, ev.payload)
		}
	}
	return out
}

// newTestEctofuntus builds an instance over fixture tables
// with a capturing emit func and a TaskManager (the task
// itself is driven by hand through tickTo).
func newTestEctofuntus(t *testing.T) (*ectofuntus, *emittedList) {
	t.Helper()
	var emitted emittedList
	e := newEctofuntus()
	e.tables = loadFixtureTables(t)
	e.tasks = game.NewTaskManager()
	e.emit = func(name string, payload any) {
		emitted = append(emitted, emittedEvent{name: name, payload: payload})
	}
	return e, &emitted
}

// tickTo advances the instance's task cycle to cycle,
// one processTick per cycle.
func tickTo(e *ectofuntus, cycle int64) {
	for e.tick < cycle {
		e.processTick(e.tick + 1)
	}
}

func setLevel(p *game.Player, skill, level int) {
	p.Skills().SetCurrentLevel(skill, level, true)
	p.Skills().SetMaxLevel(skill, level)
}

func newTestPlayer(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1}
	p.Session = session
	p.SetItemDefinitions(&fakeItemDefs{names: map[int]string{
		fixtureID("big_bones"):        "Big bones",
		fixtureID("bones"):            "Bones",
		fixtureID("dragon_bones"):     "Dragon bones",
		fixtureID("bat_bones"):        "Bat bones",
		fixtureID("zogre_bones"):      "Zogre bones",
		fixtureID("wyrm_bones"):       "Wyrm bones",
		fixtureID("babydragon_bones"): "Babydragon bones",
	}})
	setLevel(p, game.SkillHitpoints, 10)
	setLevel(p, game.SkillPrayer, 1)
	return p, session
}

func give(p *game.Player, id, amount int) {
	for i := 0; i < amount; i++ {
		p.Inventory().Add(game.NewItem(id, 1), true)
	}
}

func slotOf(p *game.Player, id int) int {
	for i, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			return i
		}
	}
	return -1
}

func countItem(p *game.Player, id int) int {
	n := 0
	for _, item := range p.Inventory().Items() {
		if item.IsValid() && item.ID() == id {
			n += item.Amount()
		}
	}
	return n
}

func prayerXP(p *game.Player) int { return p.Skills().Experience(game.SkillPrayer) }

// fakeObjectDef is a plugins.ObjectDefinition naming one
// object (the prayer test precedent).
type fakeObjectDef struct {
	id           int
	name         string
	interactions []string
}

func (d fakeObjectDef) ID() int                { return d.id }
func (d fakeObjectDef) Name() string           { return d.name }
func (d fakeObjectDef) SizeX() int             { return 1 }
func (d fakeObjectDef) SizeY() int             { return 1 }
func (d fakeObjectDef) BlockingMask() int      { return 0 }
func (d fakeObjectDef) Interactions() []string { return d.interactions }
func (d fakeObjectDef) IsClippedDecoration() bool {
	return false
}

func objectEvent(p *game.Player, name string, interactions []string, objectID, clickType int, loc game.Location) *plugins.ObjectInteractionEvent {
	return &plugins.ObjectInteractionEvent{
		Player:     p,
		Object:     game.NewGameObject(objectID, loc, 10, 0, nil),
		Definition: fakeObjectDef{id: objectID, name: name, interactions: interactions},
		ObjectID:   objectID,
		ClickType:  clickType,
		Location:   loc,
	}
}

// fakeNpcDef is a plugins.NpcDefinition naming one NPC.
type fakeNpcDef struct {
	id   int
	name string
}

func (d fakeNpcDef) ID() int            { return d.id }
func (d fakeNpcDef) Name() string       { return d.name }
func (d fakeNpcDef) Actions() []string  { return []string{"Talk-to"} }
func (d fakeNpcDef) Size() int          { return 1 }
func (d fakeNpcDef) IsAttackable() bool { return false }

func TestPluginMetadata(t *testing.T) {
	if Plugin.Name != "Ectofuntus" {
		t.Errorf("Plugin.Name = %q, want %q", Plugin.Name, "Ectofuntus")
	}
	want := "The Ectofuntus in Port Phasmatys: slime, bonemeal, worship, ghost disciple tokens, the ectophial teleport and bonecrusher."
	if Plugin.Description != want {
		t.Errorf("Plugin.Description = %q, want %q", Plugin.Description, want)
	}
	if !Plugin.Members {
		t.Errorf("Plugin.Members = false, want true")
	}
}

// TestLoginRestoreVarbits: the login restore re-sends the
// token varbits (base/more split, shown capped at 255) and
// the grinder status from the saved attributes.
func TestLoginRestoreVarbits(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, sess := newTestPlayer("alice", game.Location{X: 3659, Y: 3522, Z: 0})
	p.SetAttribute(TokensAttribute, 200)
	p.SetAttribute(GrinderStatusAttribute, GrinderBin)
	p.SetAttribute(GrinderBoneAttribute, fixtureID("big_bones"))

	e.restore(&plugins.PlayerLoginEvent{Player: p, Username: "alice"})

	if got, ok := sess.lastVarbit(e.tables.VarbitTokensBase); !ok || got != 200&63 {
		t.Errorf("tokens base varbit = %d/%v, want %d", got, ok, 200&63)
	}
	if got, ok := sess.lastVarbit(e.tables.VarbitTokensMore); !ok || got != 200>>6 {
		t.Errorf("tokens more varbit = %d/%v, want %d", got, ok, 200>>6)
	}
	if got, ok := sess.lastVarbit(e.tables.VarbitGrinderStatus); !ok || got != GrinderBin {
		t.Errorf("grinder varbit = %d/%v, want %d", got, ok, GrinderBin)
	}

	// 300 tokens show as 255: base 63, more 3.
	e.setTokens(p, 300)
	if got, _ := sess.lastVarbit(e.tables.VarbitTokensBase); got != 63 {
		t.Errorf("tokens base at 300 = %d, want 63", got)
	}
	if got, _ := sess.lastVarbit(e.tables.VarbitTokensMore); got != 3 {
		t.Errorf("tokens more at 300 = %d, want 3", got)
	}
}

// TestSetGrinderClearsBone: the empty status clears the
// saved bone (Common.setGrinder).
func TestSetGrinderClearsBone(t *testing.T) {
	e, _ := newTestEctofuntus(t)
	p, _ := newTestPlayer("bob", game.Location{X: 3660, Y: 3524, Z: 1})
	e.setGrinder(p, GrinderHopper, fixtureID("big_bones"))
	if e.grinderBone(p) != fixtureID("big_bones") {
		t.Fatalf("grinderBone = %d, want big bones", e.grinderBone(p))
	}
	e.setGrinder(p, GrinderEmpty, fixtureID("big_bones"))
	if e.grinderBone(p) != 0 {
		t.Errorf("grinderBone after empty = %d, want 0", e.grinderBone(p))
	}
}

// TestNilTablesFallThrough: with no tables installed
// (NoCache), the handlers claim nothing.
func TestNilTablesFallThrough(t *testing.T) {
	e := newEctofuntus()
	p, _ := newTestPlayer("carol", game.Location{X: 3659, Y: 3522, Z: 0})
	if e.worshipClick(objectEvent(p, "Ectofuntus", []string{"Worship"}, 16648, 1, game.Location{X: 3658, Y: 3518, Z: 0})) {
		t.Errorf("worshipClick with nil tables claimed, want fall-through")
	}
	ev := &plugins.ItemOnObjectEvent{Player: p, ObjectID: 16654, ItemID: fixtureID("big_bones")}
	e.useOnLoader(ev)
	if ev.Handled {
		t.Errorf("useOnLoader with nil tables claimed, want fall-through")
	}
}
