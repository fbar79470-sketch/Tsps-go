package pestcontrol

import (
	"fmt"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type testDefs struct{}

func (testDefs) IsStackable(id int) bool            { return id == 995 || id > 10000 }
func (testDefs) IsNoted(int) bool                   { return false }
func (testDefs) WeightGrams(int) int                { return 0 }
func (testDefs) EquipmentSlot(int) int              { return -1 }
func (testDefs) IsDoubleHanded(int) bool            { return false }
func (testDefs) Requirements(int) []int             { return nil }
func (testDefs) CombatRequirement(int) int          { return 0 }
func (testDefs) IsTradeable(int) bool               { return true }
func (testDefs) IsSellable(int) bool                { return true }
func (testDefs) IsDropable(int) bool                { return true }
func (testDefs) PlaceholderID(int) int              { return -1 }
func (testDefs) UnNote(id int) int                  { return id }
func (testDefs) NoteID(id int) int                  { return id + 1 }
func (testDefs) ItemName(id int) string             { return fmt.Sprintf("Item %d", id) }
func (testDefs) ItemExamine(int) string             { return "" }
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
	calls    []string
	varps    map[int]int
}

func (f *fakeSession) record(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}
func (f *fakeSession) SendSubInterface(uid, group, typ int) {
	f.record("sub %d %d %d", uid, group, typ)
}
func (f *fakeSession) CloseSubInterface(uid int)       { f.record("close %d", uid) }
func (f *fakeSession) SendString(text string, uid int) { f.record("string %d %q", uid, text) }
func (f *fakeSession) SendVarbit(id, value int)        { f.record("varbit %d=%d", id, value) }
func (f *fakeSession) SendInterface(id int)            { f.record("interface %d", id) }
func (f *fakeSession) SendInterfaceFlagsRange(uid, from, to, flags int) {
	f.record("flags %d %d-%d %d", uid, from, to, flags)
}
func (f *fakeSession) SendInterfaceDisplayState(uid int, hide bool) {
	f.record("display %d %v", uid, hide)
}
func (f *fakeSession) SendPacket([]byte)                 {}
func (f *fakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *fakeSession) SendDestination(int, int)          {}
func (f *fakeSession) SendVarp(id, value int) {
	if f.varps == nil {
		f.varps = map[int]int{}
	}
	f.varps[id] = value
}
func (f *fakeSession) FlushTick(int64) error { return nil }
func (f *fakeSession) Close(int, string)     {}
func (f *fakeSession) IsOpen() bool          { return true }
func (f *fakeSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *fakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}
func (f *fakeSession) called(substr string) bool {
	for _, c := range f.calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

func testState() *state {
	s := newState()
	s.randFloat = func() float64 { return 0 }
	s.randInt = func(min, max int) int { return min }
	s.tasks = game.NewTaskManager()
	s.spawnOverride = func(id int, loc game.Location) *game.NPC { return game.NewNPC(id, loc) }
	s.emit = func(string, any) {}
	for _, b := range boats {
		bs := &boatState{boat: b, countdown: landerWaitTicks, lastCycle: -1}
		area := game.NewArea(b.name+" Pest Control lander", []game.Boundary{b.waitingBounds})
		bs.area = area
		area.PostEnterHook = func(actor game.AreaActor) {
			if p := actor.AsPlayer(); p != nil {
				s.landerEnter(bs, p)
			}
		}
		area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
			if p := actor.AsPlayer(); p != nil {
				s.landerLeave(bs, p)
			}
		}
		s.boats[b.key] = bs
	}
	return s
}

func testPlayer(name string, combatStat int) (*game.Player, *fakeSession) {
	p := game.NewPlayer(name, game.Location{X: 2657, Y: 2639})
	p.SetItemDefinitions(testDefs{})
	for _, skill := range []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillHitpoints, game.SkillRanged, game.SkillMagic} {
		p.Skills().SetLevel(skill, combatStat)
	}
	p.Skills().SetLevel(game.SkillPrayer, 70)
	sess := &fakeSession{}
	p.Session = sess
	return p, sess
}

func testMatch(s *state, players ...*game.Player) *match {
	m := newMatch(s, boats[0], players)
	s.matches[m] = true
	return m
}

func TestLanderGatesAndBotFill(t *testing.T) {
	s := testState()
	low, lowSess := testPlayer("low", 10)
	s.joinBoat(low, boats[0])
	if !lowSess.has("You need a combat level of 40 to board this lander.") {
		t.Fatalf("level gate message missing: %v", lowSess.messages)
	}
	p, sess := testPlayer("p", 60)
	p.SetAttribute(currentPetAttr, "cat")
	s.joinBoat(p, boats[0])
	if !sess.has("You cannot bring a follower onto the lander.") {
		t.Fatalf("pet gate missing: %v", sess.messages)
	}
	p.SetAttribute(currentPetAttr, nil)
	spawned := 0
	s.botFactory = func(username string, loc game.Location, boatKey string, level int) *game.Player {
		spawned++
		bot := game.NewPlayer(username, loc)
		bot.IsBot = true
		return bot
	}
	s.joinBoat(p, boats[0])
	if spawned != 24 {
		t.Fatalf("bot fill = %d, want 24", spawned)
	}
	if !sess.has("You have joined the novice Pest Control lander.") {
		t.Fatalf("join message missing: %v", sess.messages)
	}
	if !sess.called("sub") {
		t.Fatalf("lander overlay not sent: %v", sess.calls)
	}
}

func TestLanderLeaveAndCountdownLaunch(t *testing.T) {
	s := testState()
	var players []*game.Player
	for i := 0; i < 5; i++ {
		p, _ := testPlayer(fmt.Sprintf("p%d", i), 60)
		players = append(players, p)
		s.joinBoat(p, boats[0])
	}
	bs := s.boats["novice"]
	if len(bs.queue) != 5 {
		t.Fatalf("queue = %d", len(bs.queue))
	}
	// Ladder leave for one, then rejoin.
	e := &plugins.ObjectInteractionEvent{Player: players[0], ObjectID: boats[0].exitID}
	s.onObject(e)
	if !e.Handled || players[0].Location() != boats[0].returnLoc {
		t.Fatalf("ladder leave failed handled=%v loc=%v", e.Handled, players[0].Location())
	}
	s.joinBoat(players[0], boats[0])
	cycle := int64(0)
	s.cycleFn = func() int64 { cycle++; return cycle }
	bs.countdown = 2
	bs.processOnce(s)
	if len(s.matches) != 0 {
		t.Fatal("launched early")
	}
	bs.processOnce(s)
	if len(s.matches) != 1 {
		t.Fatalf("matches = %d, want launch at countdown 0", len(s.matches))
	}
	for m := range s.matches {
		if len(m.players) != 5 {
			t.Fatalf("match players = %d", len(m.players))
		}
	}
}

func TestBoardingPartyGroups(t *testing.T) {
	s := testState()
	var queue []*game.Player
	for i := 0; i < 30; i++ {
		p, _ := testPlayer(fmt.Sprintf("p%d", i), 60)
		queue = append(queue, p)
	}
	// Group = last 6 (indices 24..29): first of them is seat 25,
	// group does not fit whole, so seats go to... queue order:
	// 24 singles board (0..23), group of 6 skipped, nobody left.
	group := map[*game.Player]bool{}
	for _, p := range queue[24:] {
		group[p] = true
	}
	s.emit = func(name string, payload any) {
		if req, ok := payload.(*GroupingMembersEvent); ok && group[req.Player] {
			req.GroupID = 7
		}
	}
	party := s.boardingParty(queue)
	if len(party) != 24 {
		t.Fatalf("party = %d, want 24 (group waits whole)", len(party))
	}
	for _, p := range party {
		if group[p] {
			t.Fatal("group member boarded split")
		}
	}
}

func TestMatchStartShieldsAndWin(t *testing.T) {
	s := testState()
	p, sess := testPlayer("p", 60)
	m := testMatch(s, p)
	if m.knight == nil || m.squire == nil || len(m.portals) != 4 {
		t.Fatal("match NPCs missing")
	}
	for _, portal := range m.portals {
		if !portal.shielded || portal.npc.CurrentHitpoints() != 200 {
			t.Fatalf("portal %s shielded=%v hp=%d", portal.key, portal.shielded, portal.npc.CurrentHitpoints())
		}
	}
	if !sess.has("You must defend the Void Knight") {
		t.Fatalf("start message missing: %v", sess.messages)
	}
	cycle := int64(0)
	s.cycleFn = func() int64 { cycle++; return cycle }
	for i := 0; i < 25; i++ {
		m.processOnce()
	}
	first := m.portals[m.shieldOrder[0]]
	if first.shielded {
		t.Fatal("first shield did not drop at tick 25")
	}
	if !sess.has("portal shield has dropped!") {
		t.Fatalf("shield message missing: %v", sess.messages)
	}
	// Kill all portals -> win next tick.
	for _, portal := range m.portals {
		m.handleNpcDeath(portal.npc)
	}
	m.processOnce()
	if !m.ended {
		t.Fatal("match did not end on portal win")
	}
	if getPoints(p) != 3 {
		t.Fatalf("points = %d, want 3", getPoints(p))
	}
	if p.Inventory().GetAmount(coinsItem) != p.Skills().CombatLevel()*10 {
		t.Fatalf("coins = %d", p.Inventory().GetAmount(coinsItem))
	}
	if p.Location() != boats[0].returnLoc {
		t.Fatalf("return loc = %v", p.Location())
	}
}

func TestMatchLoseTimeoutAndActivityGate(t *testing.T) {
	s := testState()
	p, sess := testPlayer("p", 60)
	m := testMatch(s, p)
	m.knight.SetHitpoints(0)
	cycle := int64(0)
	s.cycleFn = func() int64 { cycle++; return cycle }
	m.processOnce()
	if !m.ended || !sess.has("The Void Knight was killed") {
		t.Fatalf("lose failed ended=%v msgs=%v", m.ended, sess.messages)
	}
	if getPoints(p) != 0 {
		t.Fatal("points awarded on loss")
	}

	p2, sess2 := testPlayer("p2", 60)
	m2 := testMatch(s, p2)
	m2.players[p2].activity = 0
	m2.elapsed = gameTicks - 1
	m2.processOnce()
	if !m2.ended || !sess2.has("lack of activity") {
		t.Fatalf("timeout/activity failed ended=%v msgs=%v", m2.ended, sess2.messages)
	}
	if getPoints(p2) != 0 {
		t.Fatal("points awarded without activity")
	}
}

func TestPestsWaveSpinnerSplatterRavager(t *testing.T) {
	s := testState()
	s.structureBases = []structureBase{
		{kind: "barricade", fullID: barricadeBase, loc: game.Location{X: 2640, Y: 2592}, typ: 10, face: 0},
		{kind: "gate", fullID: gateBase, loc: game.Location{X: 2643, Y: 2592}, typ: 0, face: 0, group: "west"},
	}
	s.structuresScan = true
	p, _ := testPlayer("p", 60)
	m := testMatch(s, p)
	m.spawnWave()
	if m.livePests() != 4 {
		t.Fatalf("wave pests = %d, want 4 (one per portal)", m.livePests())
	}
	// Spinner heals its portal.
	portal := m.portals["purple"]
	portal.npc.SetHitpoints(100)
	spinner := m.spawnNPC(1709, game.Location{X: portal.x + 1, Y: portal.y}, "spinner", "purple")
	m.elapsed = 10
	m.processPest(spinner)
	if portal.npc.CurrentHitpoints() != 110 {
		t.Fatalf("spinner heal hp = %d, want 110", portal.npc.CurrentHitpoints())
	}
	// Portal death bursts its spinners with poison.
	p.SetLocation(game.Location{X: portal.x + 2, Y: portal.y})
	m.handleNpcDeath(portal.npc)
	if spinner.CurrentHitpoints() != 0 || p.PoisonDamage() != 1 {
		t.Fatalf("burst hp=%d poison=%d", spinner.CurrentHitpoints(), p.PoisonDamage())
	}
	// Ravager damages nearest structure; splatter explodes on it.
	var barricade *structure
	for _, st := range m.structures {
		if st.kind == "barricade" {
			barricade = st
		}
	}
	ravager := m.spawnNPC(1704, game.Location{X: 2641, Y: 2592}, "ravager", "purple")
	m.elapsed = 20
	m.processPest(ravager)
	if barricade.damage != 1 {
		t.Fatalf("ravager damage = %d", barricade.damage)
	}
	splatter := m.spawnNPC(1689, game.Location{X: 2641, Y: 2592}, "splatter", "purple")
	m.processPest(splatter)
	if barricade.damage != 2 || splatter.CurrentHitpoints() != 0 {
		t.Fatalf("splatter damage=%d hp=%d", barricade.damage, splatter.CurrentHitpoints())
	}
}

func TestStructuresGateAndRepair(t *testing.T) {
	s := testState()
	s.structureBases = []structureBase{
		{kind: "gate", fullID: gateBase, loc: game.Location{X: 2643, Y: 2592}, typ: 0, face: 0, group: "west"},
		{kind: "gate", fullID: gateBase + 2, loc: game.Location{X: 2643, Y: 2593}, typ: 0, face: 0, group: "west"},
	}
	s.structuresScan = true
	p, sess := testPlayer("p", 60)
	m := testMatch(s, p)
	var gate *structure
	for _, st := range m.structures {
		gate = st
	}
	if !m.handleObject(p, gate.object, 1) || !gate.open {
		t.Fatal("gate did not open")
	}
	for _, st := range m.structures {
		if !st.open {
			t.Fatal("gate group did not open together")
		}
	}
	gate.damage = 1
	m.players[p].activity = 50
	if !m.handleObject(p, gate.object, 3) || !sess.has("You'll need a hammer to make any repairs!") {
		t.Fatalf("repair hammer gate: %v", sess.messages)
	}
	p.Inventory().Adds(hammerItem, 1)
	if !m.handleObject(p, gate.object, 3) || !sess.has("You'll need some logs to make any repairs!") {
		t.Fatalf("repair logs gate: %v", sess.messages)
	}
	p.Inventory().Adds(logsItem, 1)
	if !m.handleObject(p, gate.object, 3) || gate.damage != 0 {
		t.Fatal("repair failed")
	}
	if m.players[p].activity != 58 {
		t.Fatalf("repair activity = %d, want 58 (+8)", m.players[p].activity)
	}
}

func TestMatchGuardsAndDamageActivity(t *testing.T) {
	s := testState()
	p, sess := testPlayer("p", 60)
	m := testMatch(s, p)
	e := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &m.knight.Mobile}
	s.onCanAttack(e)
	if e.Allow == nil || *e.Allow || !sess.has("You cannot attack the Void Knights.") {
		t.Fatal("knight guard failed")
	}
	portal := m.portals["blue"]
	e2 := &plugins.CanAttackEvent{Attacker: &p.Mobile, Target: &portal.npc.Mobile}
	s.onCanAttack(e2)
	if e2.Allow == nil || *e2.Allow || !sess.has("protected by a magical shield") {
		t.Fatal("shield guard failed")
	}
	te := &plugins.CanTeleportEvent{Player: p}
	s.onCanTeleport(te)
	if te.Allow == nil || *te.Allow {
		t.Fatal("teleport guard failed")
	}
	m.players[p].activity = 10
	m.handleDamage(p, portal.npc, 5)
	if m.players[p].activity != 20 || m.players[p].damage != 5 {
		t.Fatalf("portal damage activity=%d damage=%d", m.players[p].activity, m.players[p].damage)
	}
}

func TestRewardsXPAndVoidAndPacks(t *testing.T) {
	s := testState()
	p, sess := testPlayer("p", 60)
	setPoints(p, 500)
	if getPoints(p) != 500 || sess.varps[pointsVarp] != 500 {
		t.Fatalf("points/varp = %d/%d", getPoints(p), sess.varps[pointsVarp])
	}
	// Attack 10-point row is option 1: xpPerPoint(0,60)=210, x10x1.01.
	before := p.Skills().Experience(game.SkillAttack)
	if !s.claimReward(p, 1) {
		t.Fatalf("xp claim refused: %v", sess.messages)
	}
	if getPoints(p) != 490 {
		t.Fatalf("points after xp = %d", getPoints(p))
	}
	if gained := p.Skills().Experience(game.SkillAttack) - before; gained != 2121 {
		t.Fatalf("xp gained = %d, want 2121", gained)
	}
	// Void top option 25 (21 xp + 3 packs + mace 24, top 25).
	if !s.claimReward(p, 25) || p.Inventory().GetAmount(8839) != 1 || getPoints(p) != 240 {
		t.Fatalf("void claim points=%d msgs=%v", getPoints(p), sess.messages)
	}
	p.Skills().SetLevel(game.SkillHerblore, 30)
	// Herb pack option 21: noted ids (+1 in testDefs).
	if !s.claimReward(p, 21) || p.Inventory().GetAmount(206) == 0 {
		t.Fatalf("herb pack msgs=%v", sess.messages)
	}
	// Confirm only while interface open.
	setPoints(p, 100)
	s.confirmReward(p, 0)
	if getPoints(p) != 100 {
		t.Fatal("confirm acted with interface closed")
	}
	p.SetInterfaceId(rewardInterface)
	s.confirmReward(p, 0)
	if getPoints(p) != 99 {
		t.Fatalf("confirm points = %d", getPoints(p))
	}
}

func TestRewardRefusals(t *testing.T) {
	s := testState()
	p, sess := testPlayer("p", 30)
	setPoints(p, 10)
	if s.claimReward(p, 25) || !sess.has("level 42") {
		t.Fatalf("void gate: %v", sess.messages)
	}
	if s.claimReward(p, 2) || !sess.has("You need 100 points") {
		t.Fatalf("points gate: %v", sess.messages)
	}
	p.Skills().SetLevel(game.SkillAttack, 20)
	if s.claimReward(p, 0) || !sess.has("level under 25") {
		t.Fatalf("xp level gate: %v", sess.messages)
	}
	p.Skills().SetLevel(game.SkillAttack, 60)
	p.SetAttribute(xpLockedAttr, true)
	if s.claimReward(p, 0) || !sess.has("::lockxp") {
		t.Fatalf("xp lock gate: %v", sess.messages)
	}
	if getPoints(p) != 10 {
		t.Fatal("points spent on refusals")
	}
	setPoints(p, 99999)
	if getPoints(p) != maxCommendations {
		t.Fatalf("points cap = %d", getPoints(p))
	}
}

func TestBotRolesAndTargeting(t *testing.T) {
	if roles := assignRoles(1); len(roles) != 1 || roles[0].role != roleAttacker {
		t.Fatalf("lone bot roles = %+v", roles)
	}
	roles := assignRoles(25)
	counts := map[string]int{}
	for _, r := range roles {
		counts[r.role]++
	}
	if counts[roleDefender] != 4 || counts[roleRepairer] != 2 || counts[roleAttacker] != 19 {
		t.Fatalf("25-bot roles = %v", counts)
	}
	roles = assignRoles(5)
	counts = map[string]int{}
	for _, r := range roles {
		counts[r.role]++
	}
	if counts[roleDefender] != 1 || counts[roleAttacker] != 4 {
		t.Fatalf("5-bot roles = %v", counts)
	}

	s := testState()
	p, _ := testPlayer("p", 60)
	m := testMatch(s, p)
	portal := m.portals["purple"]
	spinner := m.spawnNPC(1709, game.Location{X: 2630, Y: 2592}, "spinner", "purple")
	botP, _ := testPlayer("bot", 60)
	botP.SetLocation(game.Location{X: 2632, Y: 2592})
	if target := m.chooseAttackTarget(botP, portal, attackerEngage); target != spinner {
		t.Fatal("attacker did not pick spinner first")
	}
	spinner.SetHitpoints(0)
	portal.shielded = false
	if target := m.chooseAttackTarget(botP, portal, attackerEngage); target != portal.npc {
		t.Fatal("attacker did not pick unshielded portal")
	}
	if gateFor("purple", 0) != "west" || gateFor("blue", 1) != "west" {
		t.Fatal("gate rotation wrong")
	}
	if squadPortal(m, 0) != m.portals[m.shieldOrder[0]] {
		t.Fatal("squad portal not shield order")
	}
	// Repairer equipment.
	rep, _ := testPlayer("rep", 60)
	if logs := equipRepairer(rep); logs != 12 || !rep.Inventory().Contains(hammerItem) {
		t.Fatalf("repairer logs=%d", logs)
	}
}

func TestSquireLeaveAndSafeDeath(t *testing.T) {
	s := testState()
	p, _ := testPlayer("p", 60)
	m := testMatch(s, p)
	if s.leaveMatch(p, m.knight) {
		t.Fatal("leave via knight accepted")
	}
	if !s.leaveMatch(p, m.squire) {
		t.Fatal("squire leave refused")
	}
	s.tasks.Process(1)
	s.tasks.Process(2)
	if p.Location() != boats[0].returnLoc || s.matchOf(p) != nil {
		t.Fatalf("leave loc=%v match=%v", p.Location(), s.matchOf(p))
	}

	p2, _ := testPlayer("p2", 60)
	m2 := testMatch(s, p2)
	death := &plugins.PlayerDeathEvent{Player: p2}
	s.onPlayerDeath(death)
	if !death.Handled || p2.Location() != gameStart {
		t.Fatalf("safe death handled=%v loc=%v", death.Handled, p2.Location())
	}
	_ = m2
}

func TestPestMethodDistances(t *testing.T) {
	defiler := &pestMethod{ranged: true}
	torcher := &pestMethod{}
	if defiler.AttackDistance(nil) != 6 || torcher.AttackDistance(nil) != 10 {
		t.Fatal("attack distances wrong")
	}
	if defiler.Type() != game.CombatTypeRanged || torcher.Type() != game.CombatTypeMagic {
		t.Fatal("method types wrong")
	}
}
