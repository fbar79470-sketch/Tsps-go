package areas

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

type fossilUWSession struct {
	*fakeSession
	subs       [][3]int
	closedSubs []int
	varps      [][2]int
	objects    [][6]int
	objAnims   [][7]int
	packets    [][]byte
}

func (f *fossilUWSession) SendSubInterface(targetUID, groupID, typ int) {
	f.subs = append(f.subs, [3]int{targetUID, groupID, typ})
}
func (f *fossilUWSession) MountSubInterfaceWithOptions(targetUID, groupID, typ int, _ protocol.WidgetOpenSubOptions) *session.SubInterfaceMount {
	f.subs = append(f.subs, [3]int{targetUID, groupID, typ})
	return nil
}
func (f *fossilUWSession) CloseSubInterface(targetUID int) {
	f.closedSubs = append(f.closedSubs, targetUID)
}
func (f *fossilUWSession) SendVarp(id, value int) { f.varps = append(f.varps, [2]int{id, value}) }
func (f *fossilUWSession) SendObject(id, x, y, z, typ, face int) {
	f.objects = append(f.objects, [6]int{id, x, y, z, typ, face})
}
func (f *fossilUWSession) SendObjectRemoval(_, _, _, _, _ int) {}
func (f *fossilUWSession) SendObjectAnimation(objID, x, y, z, objType, objFace, animID int) {
	f.objAnims = append(f.objAnims, [7]int{objID, x, y, z, objType, objFace, animID})
}
func (f *fossilUWSession) SendPacket(data []byte) { f.packets = append(f.packets, data) }

func newFossilUWPlayer(loc game.Location) (*game.Player, *fossilUWSession) {
	p, sess := newPlayer(loc)
	uw := &fossilUWSession{fakeSession: sess}
	p.Session = uw
	return p, uw
}

type fossilUWTest struct {
	c       *fossilUWCtx
	capture *batch4aPromptCapture
	objects *fakeObjects
	cycle   int64
	rand    float64
	queue   []float64
}

func newFossilUWTest() *fossilUWTest {
	tt := &fossilUWTest{objects: newFakeObjects()}
	s := testState()
	s.tasks = game.NewTaskManager()
	s.objects = tt.objects
	s.rand = func() float64 {
		if len(tt.queue) > 0 {
			v := tt.queue[0]
			tt.queue = tt.queue[1:]
			return v
		}
		return tt.rand
	}
	tt.capture = &batch4aPromptCapture{}
	tt.capture.install(s)
	tt.c = newFossilUWCtx(s)
	return tt
}

func (tt *fossilUWTest) advance(ticks int) {
	for i := 0; i < ticks; i++ {
		tt.cycle++
		tt.c.tasks.Process(tt.cycle)
	}
}

func fossilUWHasMessage(sess *fossilUWSession, want string) bool {
	for _, message := range sess.messages {
		if strings.Contains(message, want) {
			return true
		}
	}
	return false
}

func TestFossilUWPluginMetadataAndData(t *testing.T) {
	if FossilIslandUnderwaterPlugin.Name != "FossilIslandUnderwater" ||
		!FossilIslandUnderwaterPlugin.Members ||
		FossilIslandUnderwaterPlugin.Description == "" {
		t.Fatalf("plugin = %+v", FossilIslandUnderwaterPlugin)
	}
	if len(fossilUWSpots) != 54 {
		t.Fatalf("spots = %d, want 54", len(fossilUWSpots))
	}
	clams := 0
	for _, spot := range fossilUWSpots {
		if spot.clam {
			clams++
		}
		if !fossilUWIsUnderwater(spot.location()) {
			t.Fatalf("spot %+v outside the underwater box", spot)
		}
	}
	if clams != 21 {
		t.Fatalf("clams = %d, want 21", clams)
	}
	if fossilUWIsUnderwater(game.Location{X: 3732, Y: 10281, Z: 0}) ||
		!fossilUWIsUnderwater(fossilUWArrival) {
		t.Fatal("underwater box plane check wrong")
	}
}

func TestFossilUWBoatMenuSeaGateAndRow(t *testing.T) {
	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(game.Location{X: 3724, Y: 3808})

	// Unknown rowboat falls through.
	if tt.c.boatMenu(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 12345}) {
		t.Fatal("unknown rowboat claimed")
	}
	// Camp boat: no sea route until discovered.
	if !tt.c.boatMenu(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 30914}) {
		t.Fatal("camp boat menu not claimed")
	}
	for _, label := range tt.capture.labels {
		if strings.Contains(label, "out to sea") {
			t.Fatalf("camp menu offered sea before discovery: %v", tt.capture.labels)
		}
	}
	tt.capture.choose(t, p, 0) // Row to the north of the island.
	if !fossilUWHasMessage(sess, "You row to the north of the island...") {
		t.Fatalf("messages = %v", sess.messages)
	}
	tt.advance(2)
	if p.Location() != fossilUWDestinations["north"].to {
		t.Fatalf("location = %v, want north shore", p.Location())
	}

	// North boat rows out to sea and discovers it.
	tt.c.boatMenu(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 30915})
	tt.capture.choose(t, p, 1) // Row out to sea.
	if !attrBool(p, fossilUWSeaFoundAttr) ||
		!fossilUWHasMessage(sess, fossilUWSeaFoundMsg) {
		t.Fatalf("sea discovery missing: messages = %v", sess.messages)
	}
	tt.advance(2)
	if p.Location() != fossilUWDestinations["sea"].to {
		t.Fatalf("location = %v, want small island", p.Location())
	}

	// Now the camp menu offers the sea route.
	tt.c.boatMenu(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 30914})
	found := false
	for _, label := range tt.capture.labels {
		if label == "Row out to sea, north of the island." {
			found = true
		}
	}
	if !found {
		t.Fatalf("camp menu after discovery = %v", tt.capture.labels)
	}
}

func TestFossilUWDiveWarningAndGear(t *testing.T) {
	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(fossilUWSurface)

	// Dive is only the diving boat's.
	if tt.c.boatDive(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 30914}) {
		t.Fatal("camp boat dive claimed")
	}
	// No gear: player line, then the warning prompt.
	if !tt.c.boatDive(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 30919}) {
		t.Fatal("diving boat dive not claimed")
	}
	p.GetDialogueManager().Advance()
	if len(tt.capture.titles) == 0 ||
		tt.capture.titles[len(tt.capture.titles)-1] != "Dive without diving gear?" ||
		len(tt.capture.callbacks) != 3 {
		t.Fatalf("prompt titles = %v labels = %v", tt.capture.titles, tt.capture.labels)
	}
	tt.capture.choose(t, p, 1) // dive anyway, don't ask again
	if !attrBool(p, fossilUWNoDiveWarningAttr) ||
		!fossilUWHasMessage(sess, fossilUWNoWarningMsg) {
		t.Fatalf("no-warning not recorded: %v", sess.messages)
	}
	tt.advance(2)
	if p.Location() != fossilUWArrival {
		t.Fatalf("location = %v, want arrival", p.Location())
	}
	diver := tt.c.diver(p)
	if diver == nil || diver.oxygen != fossilUWOxygenMax {
		t.Fatalf("diver = %+v", diver)
	}
	if got := p.RenderAnimations(); len(got) != len(fossilUWSwimAnimations) || got[0] != 3418 {
		t.Fatalf("swim animations = %v", got)
	}
	overlay := false
	for _, sub := range sess.subs {
		if sub == [3]int{fossilUWOverlayUID, fossilUWUnderwaterGroup, 1} {
			overlay = true
		}
	}
	if !overlay || !hasVarbit(sess.fakeSession, fossilUWOxygenVarbit, 1000) {
		t.Fatalf("subs = %v varbits = %v", sess.subs, sess.varbits)
	}
	if diver.tears.object == nil || len(tt.objects.registered) != 1 {
		t.Fatalf("tears object = %v registered = %v", diver.tears.object, tt.objects.registered)
	}

	// Breathing gear dives with no warning dialogue.
	p2, _ := newFossilUWPlayer(fossilUWSurface)
	p2.Equipment().Set(0, game.NewItem(fossilUWFishbowlHelmetID, 1))
	if fossilUWBreathingGear(p2) {
		t.Fatal("fishbowl alone counted as breathing gear")
	}
	p2.Equipment().Set(1, game.NewItem(fossilUWDivingApparatusID, 1))
	if !fossilUWBreathingGear(p2) {
		t.Fatal("fishbowl + apparatus not breathing gear")
	}
	tt.c.dive(p2)
	tt.advance(2)
	if p2.Location() != fossilUWArrival || tt.c.diver(p2) == nil {
		t.Fatalf("geared dive location = %v diver = %v", p2.Location(), tt.c.diver(p2))
	}
	p3, _ := newFossilUWPlayer(fossilUWSurface)
	p3.Equipment().Set(2, game.NewItem(fossilUWMedallionDeepID, 1))
	if !fossilUWBreathingGear(p3) {
		t.Fatal("medallion not breathing gear")
	}
}

func TestFossilUWOxygenDrainRefillAndDrown(t *testing.T) {
	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(fossilUWArrival)
	tt.c.followWater(p)
	diver := tt.c.diver(p)
	if diver == nil {
		t.Fatal("followWater did not enter")
	}
	// 1% every 3 ticks.
	tt.c.underwaterTick()
	tt.c.underwaterTick()
	if diver.oxygen != 1000 {
		t.Fatalf("oxygen after 2 ticks = %d", diver.oxygen)
	}
	tt.c.underwaterTick()
	if diver.oxygen != 990 {
		t.Fatalf("oxygen after 3 ticks = %d", diver.oxygen)
	}
	// Gear refills to full and holds.
	p.Equipment().Set(2, game.NewItem(fossilUWMedallionDeepID, 1))
	tt.c.underwaterTick()
	if diver.oxygen != 1000 {
		t.Fatalf("oxygen with gear = %d", diver.oxygen)
	}
	// Out of air mid-obstacle: no drown until free.
	p.Equipment().Set(2, game.NewItem(0, 0))
	diver.oxygen = 0
	tt.c.busy = func(*game.Player) bool { return true }
	tt.c.underwaterTick()
	if tt.c.diver(p) == nil {
		t.Fatal("drowned mid-obstacle")
	}
	tt.c.busy = func(*game.Player) bool { return false }
	p.Inventory().Adds(fossilUWMermaidsTearID, 25)
	tt.rand = 0 // lose the minimum 10
	tt.c.underwaterTick()
	if tt.c.diver(p) != nil || p.Location() != fossilUWSurface {
		t.Fatalf("after drown diver = %v location = %v", tt.c.diver(p), p.Location())
	}
	if got := p.Inventory().GetAmount(fossilUWMermaidsTearID); got != 15 {
		t.Fatalf("tears after drown = %d, want 15", got)
	}
	if !fossilUWHasMessage(sess, fossilUWDrownMsg) {
		t.Fatalf("messages = %v", sess.messages)
	}
	if len(p.RenderAnimations()) != 0 {
		t.Fatalf("swim animations after drown = %v", p.RenderAnimations())
	}
}

func TestFossilUWRopeAndLogout(t *testing.T) {
	tt := newFossilUWTest()
	p, _ := newFossilUWPlayer(fossilUWArrival)
	tt.c.followWater(p)

	other := &ladders.ClimbClaimEvent{Player: p, ObjectID: 12345}
	tt.c.climbRope(other)
	if other.Handled {
		t.Fatal("non-rope climb claimed")
	}
	req := &ladders.ClimbClaimEvent{Player: p, ObjectID: fossilUWAnchorRopeID}
	tt.c.climbRope(req)
	if !req.Handled {
		t.Fatal("anchor rope not claimed")
	}
	tt.advance(2)
	if p.Location() != fossilUWSurface || tt.c.diver(p) != nil {
		t.Fatalf("after rope location = %v diver = %v", p.Location(), tt.c.diver(p))
	}

	// Logout underwater clears the diver and its tears object.
	game.MovePlayerTo(p, fossilUWArrival)
	tt.c.followWater(p)
	if tt.c.diver(p) == nil {
		t.Fatal("re-entry failed")
	}
	tt.c.logout(p)
	if tt.c.diver(p) != nil || len(tt.objects.removed) == 0 {
		t.Fatalf("after logout diver = %v removed = %v", tt.c.diver(p), tt.objects.removed)
	}
}

func TestFossilUWTearsCycle(t *testing.T) {
	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(fossilUWArrival)
	p.Equipment().Set(2, game.NewItem(fossilUWMedallionDeepID, 1))
	tt.c.followWater(p)
	diver := tt.c.diver(p)
	// rand 0 picks the first spot: clam at 3716,10248.
	if diver.tears.spot == nil || !diver.tears.spot.clam ||
		diver.tears.spot.x != 3716 || diver.tears.spot.y != 10248 {
		t.Fatalf("spot = %+v", diver.tears.spot)
	}
	if diver.tears.object.ID() != fossilUWClamOpenID ||
		diver.tears.object.Owner() != p {
		t.Fatalf("open object = %v owner = %v", diver.tears.object.ID(), diver.tears.object.Owner())
	}
	if !hasVarbit(sess.fakeSession, fossilUWHintVarbit, fossilUWHintOn) ||
		len(sess.packets) < 2 {
		t.Fatalf("hint varbits = %v packets = %d", sess.varbits, len(sess.packets))
	}
	// Open 100 ticks; shut animation the tick before closing.
	for i := 0; i < 99; i++ {
		tt.c.underwaterTick()
	}
	if len(sess.objAnims) != 1 || sess.objAnims[0][6] != fossilUWClamShutAnim {
		t.Fatalf("objAnims = %v", sess.objAnims)
	}
	tt.c.underwaterTick() // tick 100: closes
	if diver.tears.object != nil || len(tt.objects.removed) != 1 {
		t.Fatalf("after close object = %v removed = %v", diver.tears.object, tt.objects.removed)
	}
	closedSent := false
	for _, object := range sess.objects {
		if object[0] == fossilUWClamClosedID {
			closedSent = true
		}
	}
	if !closedSent {
		t.Fatalf("closed loc not sent: %v", sess.objects)
	}
	// 3 ticks later another opens.
	tt.c.underwaterTick()
	tt.c.underwaterTick()
	if diver.tears.object != nil {
		t.Fatal("reopened before the 3-tick gap")
	}
	tt.c.underwaterTick()
	if diver.tears.object == nil {
		t.Fatal("did not reopen after the gap")
	}
}

func TestFossilUWTearsSearchAndPuff(t *testing.T) {
	if got := fossilUWSearchChance(30, 40, 1); got < 0.12 || got > 0.122 {
		t.Fatalf("chance at 1 = %v", got)
	}
	if got := fossilUWSearchChance(30, 40, 99); got < 0.16 || got > 0.161 {
		t.Fatalf("chance at 99 = %v", got)
	}

	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(fossilUWArrival)
	p.Skills().SetLevel(game.SkillThieving, 99)
	p.Skills().SetLevel(game.SkillAgility, 99)
	tt.c.followWater(p)
	diver := tt.c.diver(p)
	spotLoc := diver.tears.spot.location()

	// Wrong tile: wait message. Non-diver: falls through.
	p2, _ := newFossilUWPlayer(fossilUWSurface)
	if tt.c.tearsSearch(&plugins.ObjectInteractionEvent{Player: p2, Location: spotLoc}) {
		t.Fatal("non-diver search claimed")
	}
	if !tt.c.tearsSearch(&plugins.ObjectInteractionEvent{
		Player: p, Location: game.Location{X: 1, Y: 1, Z: 1}}) ||
		!fossilUWHasMessage(sess, fossilUWClosedMsg) {
		t.Fatalf("wrong-tile search messages = %v", sess.messages)
	}

	// First search of the dive: found lines, no tears, spent.
	tt.c.tearsSearch(&plugins.ObjectInteractionEvent{Player: p, Location: spotLoc})
	if !diver.tears.found ||
		!fossilUWHasMessage(sess, "You have successfully found an open clam") ||
		p.Inventory().GetAmount(fossilUWGlisteningTearID) != 0 {
		t.Fatalf("found state = %+v messages = %v", diver.tears, sess.messages)
	}
	tt.c.tearsSearch(&plugins.ObjectInteractionEvent{Player: p, Location: spotLoc})
	if !fossilUWHasMessage(sess, fossilUWClosedMsg) {
		t.Fatalf("spent opening messages = %v", sess.messages)
	}

	// Next opening: first search always succeeds, 4.5 XP each.
	tt.c.tearsClose(p, diver, false)
	diver.tears.opensAt = diver.tears.ticks
	tt.c.tearsTick(p, diver)
	spotLoc = diver.tears.spot.location()
	agilityBefore := p.Skills().Experience(game.SkillAgility)
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	tt.rand = 0.99 // would fail the roll; first of opening succeeds anyway
	tt.c.tearsSearch(&plugins.ObjectInteractionEvent{Player: p, Location: spotLoc})
	tt.advance(1)
	if p.Inventory().GetAmount(fossilUWGlisteningTearID) != 1 ||
		p.Inventory().GetAmount(fossilUWMermaidsTearID) != 1 {
		t.Fatalf("tears = %d/%d", p.Inventory().GetAmount(fossilUWGlisteningTearID),
			p.Inventory().GetAmount(fossilUWMermaidsTearID))
	}
	if p.Skills().Experience(game.SkillAgility)-agilityBefore != 45 ||
		p.Skills().Experience(game.SkillThieving)-thievingBefore != 45 {
		t.Fatalf("xp deltas = %d/%d tenths",
			p.Skills().Experience(game.SkillAgility)-agilityBefore,
			p.Skills().Experience(game.SkillThieving)-thievingBefore)
	}

	// Later search fails: nibble, sometimes costing breath.
	diver.oxygen = 500
	tt.queue = []float64{0.99, 0.1} // fail roll, breath roll
	tt.c.tearsSearch(&plugins.ObjectInteractionEvent{Player: p, Location: spotLoc})
	if !diver.tears.searching {
		t.Fatal("searching not set")
	}
	tt.advance(1) // resolve: fail, nibble scheduled
	tt.advance(1) // nibble end
	if diver.tears.searching || diver.oxygen != 480 ||
		!fossilUWHasMessage(sess, fossilUWNibbleBreath) {
		t.Fatalf("nibble searching = %v oxygen = %d messages = %v",
			diver.tears.searching, diver.oxygen, sess.messages)
	}

	// Puff restores 15% and eats the pufferfish; surface falls through.
	p.Inventory().Adds(fossilUWPufferfishID, 1)
	if !tt.c.tearsPuff(&plugins.PluginItemActionEvent{Player: p}) ||
		diver.oxygen != 630 ||
		p.Inventory().GetAmount(fossilUWPufferfishID) != 0 ||
		!fossilUWHasMessage(sess, fossilUWPuffMsg) {
		t.Fatalf("puff oxygen = %d messages = %v", diver.oxygen, sess.messages)
	}
	if tt.c.tearsPuff(&plugins.PluginItemActionEvent{Player: p2}) {
		t.Fatal("surface puff claimed")
	}

	// Full inventory: the usual line, no search.
	p3, sess3 := newFossilUWPlayer(fossilUWArrival)
	for i := 0; i < 28; i++ {
		p3.Inventory().Adds(1000+i, 1)
	}
	tt.c.followWater(p3)
	diver3 := tt.c.diver(p3)
	diver3.tears.found = true
	tt.c.tearsSearch(&plugins.ObjectInteractionEvent{
		Player: p3, Location: diver3.tears.spot.location()})
	if !fossilUWHasMessage(sess3, fossilUWFullMsg) || diver3.tears.searching {
		t.Fatalf("full search messages = %v searching = %v", sess3.messages, diver3.tears.searching)
	}
}

func TestFossilUWTraining(t *testing.T) {
	tt := newFossilUWTest()
	p, sess := newFossilUWPlayer(fossilUWSurface)
	p.Skills().SetLevel(game.SkillAgility, 99)
	p.Skills().SetLevel(game.SkillThieving, 99)

	// Rows answer only while the interface is open.
	click := func(child, op int) bool {
		return tt.c.trainingClick(&plugins.InterfaceActionClickEvent{
			Player: p, ButtonID: (fossilUWTrainingGroup << 16) | child,
			ChildID: child, HasChildID: true, OpID: op, HasOpID: true})
	}
	if click(3, 1) {
		t.Fatal("training click claimed with interface closed")
	}
	if !tt.c.trainingOpen(&plugins.NpcInteractionEvent{Player: p}) {
		t.Fatal("training open not claimed")
	}
	wantVarps := [][2]int{{261, 264}, {262, 970}, {263, 176}, {264, 646}}
	if len(sess.varps) < 4 || sess.varps[0] != wantVarps[0] ||
		sess.varps[1] != wantVarps[1] || sess.varps[2] != wantVarps[2] ||
		sess.varps[3] != wantVarps[3] {
		t.Fatalf("rate varps = %v", sess.varps)
	}
	if len(sess.interfaces) == 0 || sess.interfaces[len(sess.interfaces)-1] != 287 {
		t.Fatalf("interfaces = %v", sess.interfaces)
	}
	p.SetInterfaceId(fossilUWTrainingGroup)

	// None carried.
	click(3, 1)
	if !fossilUWHasMessage(sess, fossilUWNoneTearsMsg) {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Exchange-1 Agility at 99: 264 XP.
	p.Inventory().Adds(fossilUWGlisteningTearID, 10)
	before := p.Skills().Experience(game.SkillAgility)
	click(3, 1)
	if p.Inventory().GetAmount(fossilUWGlisteningTearID) != 9 ||
		p.Skills().Experience(game.SkillAgility)-before != 2640 ||
		!fossilUWHasMessage(sess, "exchanging one glistening tear for 264 Agility XP") {
		t.Fatalf("exchange-1 held = %d xp = %d messages = %v",
			p.Inventory().GetAmount(fossilUWGlisteningTearID),
			p.Skills().Experience(game.SkillAgility)-before, sess.messages)
	}
	// Exchange-5 both at 99: 882 Agility, 3,234 Thieving.
	agilityBefore := p.Skills().Experience(game.SkillAgility)
	thievingBefore := p.Skills().Experience(game.SkillThieving)
	click(7, 2)
	if p.Skills().Experience(game.SkillAgility)-agilityBefore != 8820 ||
		p.Skills().Experience(game.SkillThieving)-thievingBefore != 32340 {
		t.Fatalf("both xp = %d/%d tenths",
			p.Skills().Experience(game.SkillAgility)-agilityBefore,
			p.Skills().Experience(game.SkillThieving)-thievingBefore)
	}
	// Exchange-X prompts with the held count, then exchanges.
	click(5, 3)
	if len(sess.prompts) == 0 ||
		sess.prompts[len(sess.prompts)-1] != "How many glistening tears do you wish to exchange? (4)" {
		t.Fatalf("prompts = %v", sess.prompts)
	}
	action := p.GetEnteredAmountAction()
	if action == nil {
		t.Fatal("no entered-amount action armed")
	}
	action.Execute(2)
	if p.Inventory().GetAmount(fossilUWGlisteningTearID) != 2 {
		t.Fatalf("held after X = %d", p.Inventory().GetAmount(fossilUWGlisteningTearID))
	}
	// Exchange-All over 700: 700 exchanged, the rest confiscated.
	p.Inventory().Adds(fossilUWGlisteningTearID, 798)
	click(3, 4)
	if p.Inventory().GetAmount(fossilUWGlisteningTearID) != 0 ||
		!fossilUWHasMessage(sess, "Mairin confiscared a further 100 tears") { // upstream [sic]
		t.Fatalf("held after all = %d messages = %v",
			p.Inventory().GetAmount(fossilUWGlisteningTearID), sess.messages)
	}
	// Captured per-tear rates.
	if int(fossilUWPerTear(99, fossilUWTrainingAgilityRate)*10) != 2646 ||
		int(fossilUWPerTear(99, fossilUWTrainingThievingRate)*10) != 9702 ||
		int(fossilUWPerTear(83, fossilUWTrainingAgilityRate)*10) != 1860 {
		t.Fatal("per-tear rates wrong")
	}
}
