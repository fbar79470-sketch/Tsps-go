package godwars

import (
	"fmt"
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

var testNames = map[int]string{
	954: "Rope", 2347: "Hammer", 995: "Coins", 11942: "Ecumenical key",
	9419: "Mithril grapple", 9185: "Rune crossbow", 3204: "Dragon halberd",
	4151: "Abyssal whip", 11832: "Bandos chestplate", 11834: "Bandos tassets",
	11802: "Armadyl godsword (or)", 23332: "Saradomin item",
}

type testDefs struct{}

func (testDefs) IsStackable(id int) bool   { return id == 995 }
func (testDefs) IsNoted(int) bool          { return false }
func (testDefs) WeightGrams(int) int       { return 0 }
func (testDefs) EquipmentSlot(int) int     { return -1 }
func (testDefs) IsDoubleHanded(int) bool   { return false }
func (testDefs) Requirements(int) []int    { return nil }
func (testDefs) CombatRequirement(int) int { return 0 }
func (testDefs) IsTradeable(int) bool      { return true }
func (testDefs) IsSellable(int) bool       { return true }
func (testDefs) IsDropable(int) bool       { return true }
func (testDefs) PlaceholderID(int) int     { return -1 }
func (testDefs) UnNote(id int) int         { return id }
func (testDefs) NoteID(int) int            { return -1 }
func (testDefs) ItemName(id int) string {
	if name, ok := testNames[id]; ok {
		return name
	}
	return fmt.Sprintf("Item %d", id)
}
func (testDefs) ItemExamine(id int) string          { return "" }
func (testDefs) ItemValue(int) int                  { return 0 }
func (testDefs) ItemBloodMoneyValue(int) int        { return 0 }
func (testDefs) ItemHasGrandExchangeValue(int) bool { return false }
func (testDefs) ItemGrandExchangeValue(int) int     { return 0 }
func (testDefs) ItemGrandExchangeSellValue(int) int { return 0 }
func (testDefs) ItemHighAlchValue(int) int          { return 0 }
func (testDefs) ItemHasHighAlchValue(int) bool      { return false }
func (testDefs) ItemLowAlchValue(int) int           { return 0 }
func (testDefs) ItemHasLowAlchValue(int) bool       { return false }

type fakeSession struct {
	messages []string
	varbits  map[int]int
	varps    map[int]int
	calls    []string
}

func (f *fakeSession) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}
func (f *fakeSession) SendVarbit(id, value int) {
	if f.varbits == nil {
		f.varbits = map[int]int{}
	}
	f.varbits[id] = value
	f.record("varbit %d=%d", id, value)
}
func (f *fakeSession) SendSubInterface(uid, group, typ int) {
	f.record("sub %d %d %d", uid, group, typ)
}
func (f *fakeSession) CloseSubInterface(uid int)       { f.record("close %d", uid) }
func (f *fakeSession) SendString(text string, uid int) { f.record("string %d %q", uid, text) }
func (f *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.record("script %d %d args", id, len(args))
}
func (f *fakeSession) MountSubInterfaceWithOptions(uid, group, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	f.record("mount %d %d", uid, group)
	return nil
}
func (f *fakeSession) SendSoundEffect(id, loop, delay, volume int) { f.record("sound %d", id) }
func (f *fakeSession) SendPacket([]byte)                           {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int)           {}
func (f *fakeSession) SendDestination(int, int)                    {}
func (f *fakeSession) SendVarp(id, value int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = value
}
func (f *fakeSession) FlushTick(int64) error    { return nil }
func (f *fakeSession) Close(int, string)        {}
func (f *fakeSession) IsOpen() bool             { return true }
func (f *fakeSession) SendGameMessage(m string) { f.messages = append(f.messages, m) }
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) hasMessage(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

func newPlayer(name string, loc game.Location) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, loc)
	p.SetItemDefinitions(testDefs{})
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func testState() *state {
	s := newState()
	s.tasks = game.NewTaskManager()
	return s
}

func TestRules(t *testing.T) {
	if r := canMoveBoulder(19, 99, 99); r.ok {
		t.Fatal("boulder without quest stage")
	}
	if r := canMoveBoulder(20, 59, 59); r.ok {
		t.Fatal("boulder without 60")
	}
	if r := canMoveBoulder(20, 60, 1); !r.ok {
		t.Fatal("boulder at 60 strength")
	}
	if r := canClimbEntrance(20, false, false); r.ok {
		t.Fatal("hole without rope")
	}
	if r := canClimbEntrance(20, true, false); !r.ok || !r.tiesRope {
		t.Fatal("hole first rope")
	}
	if r := canOpenBossDoor(40, true, 40); !r.ok || r.spendsEssence != 40 || r.consumesKey {
		t.Fatalf("essence before key: %+v", r)
	}
	if r := canOpenBossDoor(39, true, 40); !r.ok || !r.consumesKey {
		t.Fatalf("key fallback: %+v", r)
	}
	if r := canOpenBossDoor(39, false, 40); r.ok {
		t.Fatal("door locked")
	}
}

func TestDataShape(t *testing.T) {
	if len(factions) != 4 || len(essenceGods) != 5 {
		t.Fatalf("factions %d essenceGods %d", len(factions), len(essenceGods))
	}
	wantVarbits := map[string]int{"saradomin": 3972, "armadyl": 3973, "bandos": 3975, "zamorak": 3976, "ancient": 13080}
	for _, f := range essenceGods {
		if f.essenceVarbit != wantVarbits[f.key] {
			t.Fatalf("%s varbit %d", f.key, f.essenceVarbit)
		}
		if len(f.protectionNames) == 0 {
			t.Fatalf("%s no protection names", f.key)
		}
	}
	if ancientGod.name != "Zaros" {
		t.Fatal("ancient is Zaros")
	}
}

func TestEssenceAndKills(t *testing.T) {
	s := testState()
	p, sess := newPlayer("killer", game.Location{X: 2872, Y: 5358, Z: 2})
	var kills []*KillEvent
	s.emit = func(name string, payload any) {
		if event, ok := payload.(*KillEvent); ok {
			kills = append(kills, event)
		}
	}
	bandos := factionByKey("bandos")
	setEssence(p, bandos, 3999)
	follower := game.NewNPC(2233, p.Location())
	s.creditKill(&plugins.NpcDeathEvent{Killer: p, NPC: follower})
	s.creditKill(&plugins.NpcDeathEvent{Killer: p, NPC: follower})
	if got := getEssence(p, bandos); got != 4000 {
		t.Fatalf("essence cap %d", got)
	}
	if sess.varbits[3975] != 4000 {
		t.Fatalf("essence varbit %d", sess.varbits[3975])
	}
	general := game.NewNPC(2215, p.Location())
	s.creditKill(&plugins.NpcDeathEvent{Killer: p, NPC: general})
	if attrNumber(p.GetAttribute(killsAttribute("bandos"))) != 1 || sess.varps[1504] != 1 {
		t.Fatal("general kill count")
	}
	if len(kills) != 3 || kills[2].Faction != "bandos" {
		t.Fatalf("kill emits %+v", kills)
	}
	// Outside the dungeon: no credit.
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	setEssence(p, bandos, 0)
	s.creditKill(&plugins.NpcDeathEvent{Killer: p, NPC: follower})
	if getEssence(p, bandos) != 0 {
		t.Fatal("credit outside dungeon")
	}
	resetEssence(p)
}

func TestGodItems(t *testing.T) {
	p, _ := newPlayer("wearer", game.Location{X: 2872, Y: 5358, Z: 2})
	p.Equipment().Set(game.BodySlot, game.NewItem(11832, 1))
	p.Equipment().Set(game.LegSlot, game.NewItem(11834, 1))
	p.Equipment().Set(game.WeaponSlot, game.NewItem(11802, 1))
	if got := godItemCount(p, factionByKey("bandos")); got != 2 {
		t.Fatalf("bandos items %d", got)
	}
	if got := godItemCount(p, factionByKey("armadyl")); got != 1 {
		t.Fatalf("armadyl variant item %d", got)
	}
	if !isGodItem(factionByKey("saradomin"), 23332, "whatever") {
		t.Fatal("protection id")
	}
	s := testState()
	request := &GodItemsRequest{Player: p, God: "bandos"}
	s.godItemsQuery(request)
	if request.Count != 2 {
		t.Fatalf("god-items query %d", request.Count)
	}
}

func TestDoorPayment(t *testing.T) {
	s := testState()
	bandos := factionByKey("bandos")
	p, sess := newPlayer("door", bandos.door.outside)
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: bandos.door.id}
	s.openDoor(event)
	if !sess.hasMessage("locked by the power of Bandos") {
		t.Fatalf("refusal: %v", sess.messages)
	}
	p.Inventory().Adds(ecumenicalKeyItem, 1)
	s.openDoor(event)
	if p.Inventory().Contains(ecumenicalKeyItem) {
		t.Fatal("key not consumed")
	}
	if !sess.hasMessage("ecumenical key melts") {
		t.Fatalf("key message: %v", sess.messages)
	}
	setEssence(p, bandos, 100)
	p.Inventory().Adds(ecumenicalKeyItem, 1)
	s.openDoor(event)
	if getEssence(p, bandos) != 60 || !p.Inventory().Contains(ecumenicalKeyItem) {
		t.Fatal("essence spent before key")
	}
	s.peekDoor(event)
	if !sess.hasMessage("no adventurers") {
		t.Fatalf("peek: %v", sess.messages)
	}
}

func TestCrossingsGates(t *testing.T) {
	s := testState()
	p, sess := newPlayer("cross", bandosDoorEast)
	p.Skills().SetLevel(game.SkillStrength, 69)
	s.bangDoor(&plugins.ObjectInteractionEvent{Player: p, ObjectID: bandosDoorID})
	if !sess.hasMessage("Strength level of 70") {
		t.Fatalf("gong strength: %v", sess.messages)
	}
	p.Skills().SetLevel(game.SkillStrength, 70)
	s.bangDoor(&plugins.ObjectInteractionEvent{Player: p, ObjectID: bandosDoorID})
	if !sess.hasMessage("need a hammer") {
		t.Fatalf("gong hammer: %v", sess.messages)
	}

	p2, sess2 := newPlayer("grapple", armadylPillarSouth)
	s.grapple(&plugins.ObjectInteractionEvent{Player: p2, ObjectID: armadylPillarID})
	if !sess2.hasMessage("mithril grapple and a crossbow") {
		t.Fatalf("grapple gear: %v", sess2.messages)
	}
	p2.Equipment().Set(game.AmmunitionSlot, game.NewItem(armadylGrapple, 1))
	p2.Equipment().Set(game.WeaponSlot, game.NewItem(9185, 1))
	p2.Skills().SetLevel(game.SkillRanged, 69)
	s.grapple(&plugins.ObjectInteractionEvent{Player: p2, ObjectID: armadylPillarID})
	if !sess2.hasMessage("Ranged level of 70") {
		t.Fatalf("grapple ranged: %v", sess2.messages)
	}

	p3, sess3 := newPlayer("swim", zamorakBridgeSouth)
	p3.Skills().SetLevel(game.SkillHitpoints, 69)
	s.swim(&plugins.ObjectInteractionEvent{Player: p3, ObjectID: zamorakBridgeID})
	if !sess3.hasMessage("Hitpoints level of 70") {
		t.Fatalf("swim hp: %v", sess3.messages)
	}

	p4, sess4 := newPlayer("rope", game.Location{X: 2914, Y: 5300, Z: 2})
	p4.Skills().SetLevel(game.SkillAgility, 69)
	s.tieRope(&plugins.ObjectInteractionEvent{Player: p4, ObjectID: 26561})
	if !sess4.hasMessage("Agility level of 70") {
		t.Fatalf("rope agility: %v", sess4.messages)
	}
	p4.Skills().SetLevel(game.SkillAgility, 70)
	s.tieRope(&plugins.ObjectInteractionEvent{Player: p4, ObjectID: 26561})
	if !sess4.hasMessage("need a rope") {
		t.Fatalf("rope item: %v", sess4.messages)
	}
	p4.Inventory().Adds(ropeItem, 1)
	s.tieRope(&plugins.ObjectInteractionEvent{Player: p4, ObjectID: 26561})
	if p4.GetAttribute(ropeAttribute(3967)) != true || sess4.varbits[3967] != 1 {
		t.Fatal("rope tied")
	}
}

func TestEntrance(t *testing.T) {
	s := testState()
	p, sess := newPlayer("enter", game.Location{X: 2900, Y: 3713, Z: 0})
	s.crawlThroughCrack(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceCrack,
		Location: game.Location{X: 2900, Y: 3713, Z: 0}})
	if !sess.hasMessage("Troll Stronghold") {
		t.Fatalf("crack gate: %v", sess.messages)
	}
	p.SetAttribute(trollStrongholdStageAttribute, 20)
	p.Skills().SetLevel(game.SkillAgility, 59)
	s.crawlThroughCrack(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceCrack,
		Location: game.Location{X: 2900, Y: 3713, Z: 0}})
	if !sess.hasMessage("Agility level of 60") {
		t.Fatalf("crack agility: %v", sess.messages)
	}
	s.climbDown(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceHole})
	if !sess.hasMessage("need a rope") {
		t.Fatalf("hole rope: %v", sess.messages)
	}
	p.Inventory().Adds(ropeItem, 1)
	s.climbDown(&plugins.ObjectInteractionEvent{Player: p, ObjectID: entranceHole})
	if p.GetAttribute(entranceRopeAttribute) != true || sess.varbits[3966] != 1 {
		t.Fatal("entrance rope tied")
	}
	if p.Location().Y > 4000 {
		t.Fatal("first click must not descend")
	}
}

func TestWildernessBoulder(t *testing.T) {
	s := testState()
	cycle := int64(10)
	s.cycleFn = func() int64 { return cycle }
	p, sess := newPlayer("boulder", game.Location{X: 3055, Y: 10165, Z: 3})
	p.Skills().SetLevel(game.SkillStrength, 59)
	s.moveWildernessBoulder(&plugins.NpcInteractionEvent{Player: p})
	if !sess.hasMessage("Strength level of 60") {
		t.Fatalf("boulder gate: %v", sess.messages)
	}
	p.Skills().SetLevel(game.SkillStrength, 60)
	before := p.Skills().Experience(game.SkillStrength)
	s.moveWildernessBoulder(&plugins.NpcInteractionEvent{Player: p})
	if p.Location().X != 3052 {
		t.Fatalf("hallway side %v", p.Location())
	}
	if p.Skills().Experience(game.SkillStrength) <= before {
		t.Fatal("XP going in")
	}
	// One move a tick.
	s.moveWildernessBoulder(&plugins.NpcInteractionEvent{Player: p})
	if p.Location().X != 3052 {
		t.Fatal("second move same tick")
	}
	cycle++
	s.moveWildernessBoulder(&plugins.NpcInteractionEvent{Player: p})
	if p.Location().X != 3055 {
		t.Fatalf("cavern side %v", p.Location())
	}
}

func TestAltar(t *testing.T) {
	s := testState()
	now := int64(1_000_000)
	s.nowMs = func() int64 { return now }
	bandos := factionByKey("bandos")
	p, sess := newPlayer("altar", game.Location{X: 2872, Y: 5358, Z: 2})
	p.Skills().SetLevel(game.SkillPrayer, 70)
	p.Skills().SetCurrentLevels(game.SkillPrayer, 10)
	p.Equipment().Set(game.BodySlot, game.NewItem(11832, 1))
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: bandos.altar}
	s.prayAltar(event)
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 71 {
		t.Fatalf("prayer restored +god item: %d", got)
	}
	if !sess.hasMessage("recharge your Prayer") {
		t.Fatalf("altar message: %v", sess.messages)
	}
	now += 60_000
	s.prayAltar(event)
	if !sess.hasMessage("ignore your prayers for another 9 minutes") {
		t.Fatalf("cooldown: %v", sess.messages)
	}
	now += 9 * 60_000
	s.prayAltar(event)
	if !sess.hasMessage("recharge your Prayer") {
		t.Fatal("cooldown over")
	}
	// Teleport: lands one tile beyond the door's outer
	// tile at tick 5, message at tick 6; a second click
	// mid-cast changes nothing.
	p.SetRegistered(true)
	s.teleportAltar(event)
	s.teleportAltar(event)
	for i := 0; i < altarTeleportLandTick; i++ {
		s.tasks.Process(int64(i + 1))
	}
	if p.Location() != bandos.door.landing {
		t.Fatalf("teleport landing %v, want %v", p.Location(), bandos.door.landing)
	}
	s.tasks.Process(altarTeleportDoneTick)
	if !sess.hasMessage("place of relative safety") {
		t.Fatalf("teleport message: %v", sess.messages)
	}
}

func TestKeys(t *testing.T) {
	s := testState()
	s.randInt = func(min, max int) int { return 0 }
	p, sess := newPlayer("keys", game.Location{X: 3030, Y: 10140, Z: 0})
	npc := game.NewNPC(2215, game.Location{X: 3030, Y: 10140, Z: 0})
	event := &npcdrops.AddEvent{Killer: p, NPC: npc}
	s.maybeDropKey(event)
	if len(event.Drops) != 1 || event.Drops[0].ItemID != ecumenicalKeyItem {
		t.Fatalf("key drop %+v", event.Drops)
	}
	if !sess.hasMessage("Untradeable drop: Ecumenical key") {
		t.Fatalf("key message: %v", sess.messages)
	}
	// At limit: inventory + bank.
	p.Inventory().Adds(ecumenicalKeyItem, 2)
	p.Bank(0).Adds(ecumenicalKeyItem, 1)
	event2 := &npcdrops.AddEvent{Killer: p, NPC: npc}
	s.maybeDropKey(event2)
	if len(event2.Drops) != 0 || !sess.hasMessage("already have enough") {
		t.Fatalf("key limit: %+v %v", event2.Drops, sess.messages)
	}
	// Outside the box / lost roll.
	far := game.NewNPC(2215, game.Location{X: 3200, Y: 3200, Z: 0})
	event3 := &npcdrops.AddEvent{Killer: p, NPC: far}
	s.maybeDropKey(event3)
	if len(event3.Drops) != 0 {
		t.Fatal("key outside box")
	}
	s.randInt = func(min, max int) int { return max }
	p.Inventory().Delete(ecumenicalKeyItem, 2)
	event4 := &npcdrops.AddEvent{Killer: p, NPC: npc}
	s.maybeDropKey(event4)
	if len(event4.Drops) != 0 {
		t.Fatal("key lost roll")
	}
}

func TestCombatChoose(t *testing.T) {
	if flightCycles(&projectileSpec{start: 50, base: 56}, 3) != 56 {
		t.Fatal("flight base")
	}
	if got := flightCycles(&projectileSpec{start: 51, base: 10, perTile: 1}, 2); got != 51+5+20 {
		t.Fatalf("flight fallback %d", got)
	}
	// Room attack: every living player in the chamber is hit,
	// damage inside the captured 15-35 band.
	s := testState()
	npc := game.NewNPC(2215, game.Location{X: 2872, Y: 5358, Z: 2})
	_ = npc.GetCombat()
	p1, _ := newPlayer("one", game.Location{X: 2873, Y: 5358, Z: 2})
	p2, _ := newPlayer("two", game.Location{X: 2870, Y: 5360, Z: 2})
	outside, _ := newPlayer("out", game.Location{X: 2850, Y: 5333, Z: 2})
	for _, p := range []*game.Player{p1, p2, outside} {
		_ = p.GetCombat()
		p.Skills().SetLevel(game.SkillHitpoints, 99)
	}
	s.playersFn = func() []*game.Player { return []*game.Player{p1, p2, outside} }
	slam := attackSpec{style: game.CombatTypeRanged, anim: 7021, room: true, minHit: 15, maxHit: 35,
		projectile: &projectileSpec{id: 1202, start: 31, base: 60, perTile: 5, angle: 9, progress: 200}}
	method := &godWarsMethod{state: s, reach: 1, choose: single(slam)}
	method.Start(&npc.Mobile, &p1.Mobile)
	if method.Type() != game.CombatTypeRanged {
		t.Fatal("chosen style")
	}
	hits := method.Hits(&npc.Mobile, &p1.Mobile)
	if len(hits) != 2 {
		t.Fatalf("room victims %d", len(hits))
	}
	for _, hit := range hits {
		if hit.IsAccurate() && (hit.TotalDamage() < 15 || hit.TotalDamage() > 35) {
			t.Fatalf("slam damage %d outside 15-35", hit.TotalDamage())
		}
	}
}

func TestGeneralsSpecs(t *testing.T) {
	// Capture registered methods through a fake Api is heavy;
	// assert spec constants through chooser construction by
	// registering on a real hub-free Api is not available, so
	// verify the drain + denial helpers directly.
	s := testState()
	p, sess := newPlayer("drain", game.Location{X: 2925, Y: 5322, Z: 2})
	p.Skills().SetLevel(game.SkillPrayer, 70)
	p.Skills().SetCurrentLevels(game.SkillPrayer, 61)
	npc := game.NewNPC(3129, game.Location{X: 2924, Y: 5322, Z: 2})
	method := &godWarsMethod{state: s, reach: 1}
	_ = p.GetCombat()
	_ = npc.GetCombat()
	hit := game.NewPendingHit(&npc.Mobile, &p.Mobile, method, 0)
	krilDrain(s, hit, attackSpec{special: true})
	if got := p.Skills().CurrentLevel(game.SkillPrayer); got != 31 {
		t.Fatalf("half drain: %d", got)
	}
	if !sess.hasMessage("slams through your protection prayer") {
		t.Fatalf("drain message: %v", sess.messages)
	}

	// Armadyl melee denial.
	armadylNpc := game.NewNPC(3162, game.Location{X: 2832, Y: 5302, Z: 2})
	melee := &godWarsMethod{state: s, reach: 1, chosen: attackSpec{style: game.CombatTypeMelee}, hasChosen: true}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(4151, 1))
	if denied := s.deniesMelee(p, armadylNpc, melee); denied == nil || *denied {
		t.Fatal("melee denied vs Armadyl")
	}
	p.Equipment().Set(game.WeaponSlot, game.NewItem(3204, 1))
	if denied := s.deniesMelee(p, armadylNpc, melee); denied != nil {
		t.Fatal("halberd allowed vs Armadyl")
	}
}

func TestEssenceCommandAndLogin(t *testing.T) {
	s := testState()
	p, sess := newPlayer("admin", game.Location{X: 2872, Y: 5358, Z: 2})
	s.essenceCommand(&game.CommandEvent{Player: p, Parts: []string{"essence", "50", "bandos"}})
	if getEssence(p, factionByKey("bandos")) != 50 {
		t.Fatal("essence command god")
	}
	s.essenceCommand(&game.CommandEvent{Player: p, Parts: []string{"essence", "99999"}})
	if getEssence(p, factionByKey("ancient")) != 4000 {
		t.Fatal("essence command clamp all")
	}
	s.essenceCommand(&game.CommandEvent{Player: p, Parts: []string{"essence", "x"}})
	if !sess.hasMessage("Usage: ::essence") {
		t.Fatalf("usage: %v", sess.messages)
	}
	p.SetAttribute(entranceRopeAttribute, true)
	p.SetAttribute(killsAttribute("bandos"), 3)
	s.syncOnLogin(&plugins.PlayerLoginEvent{Player: p})
	if sess.varbits[11708] != 1 || sess.varbits[3966] != 1 || sess.varps[1504] != 3 {
		t.Fatalf("login sync varbits %v varps %v", sess.varbits, sess.varps)
	}
}

func TestPrivateInstanceGate(t *testing.T) {
	s := testState()
	bandos := factionByKey("bandos")
	p, sess := newPlayer("private", bandos.door.outside)
	event := &plugins.ObjectInteractionEvent{Player: p, ObjectID: bandos.door.id}
	s.privateDoor(event)
	if !sess.hasMessage("150,000 coins") {
		t.Fatalf("coin gate: %v", sess.messages)
	}
	p.Inventory().Adds(coinsItem, instanceCost)
	s.privateDoor(event)
	if !sess.hasMessage("locked by the power of Bandos") {
		t.Fatalf("essence gate after coins: %v", sess.messages)
	}
	if p.Inventory().GetAmount(coinsItem) != instanceCost {
		t.Fatal("coins kept when entry refused")
	}
	// Login recovery with no live instance.
	p.SetAttribute(chamberAttribute, "bandos")
	p.SetLocation(game.Location{X: 3200, Y: 3200, Z: 0})
	s.recoverChamber(&plugins.PlayerLoginEvent{Player: p})
	if p.Location() != bandos.door.outside || p.GetAttribute(chamberAttribute) != nil {
		t.Fatal("login recovery")
	}
}
