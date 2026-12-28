package areas

import (
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// b4Session extends fakeSession with the batch-4b sender surface.
type b4Session struct {
	*fakeSession
	display   [][2]any // uid, hide
	subs      [][3]int
	closedSub []int
	options   []string
	scripts   []int
	graphics  []int
	chatboxID int
}

func newB4Player(loc game.Location) (*game.Player, *b4Session) {
	p, sess := newPlayer(loc)
	b4sess := &b4Session{fakeSession: sess, chatboxID: -1}
	p.Session = b4sess
	return p, b4sess
}

func (f *b4Session) SendInterfaceDisplayState(uid int, hide bool) {
	f.display = append(f.display, [2]any{uid, hide})
}
func (f *b4Session) SendSubInterface(targetUID, groupID, typ int) {
	f.subs = append(f.subs, [3]int{targetUID, groupID, typ})
}
func (f *b4Session) CloseSubInterface(targetUID int) {
	f.closedSub = append(f.closedSub, targetUID)
}
func (f *b4Session) SendPlayerOption(slot int, option string, priority bool) {
	f.options = append(f.options, option)
}
func (f *b4Session) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
}
func (f *b4Session) SendGraphic(id, height, delay, x, y, level int) {
	f.graphics = append(f.graphics, id)
}
func (f *b4Session) GetChatboxGroupId() int { return f.chatboxID }

// b4Objects serves map objects from the standing map.
type b4Objects struct{ *fakeObjects }

func (m *b4Objects) MapObjectsAt(loc game.Location) []plugins.GameObject {
	if obj := m.standing[loc]; obj != nil {
		return []plugins.GameObject{obj}
	}
	return nil
}

type b4Object struct {
	id   int
	loc  game.Location
	typ  int
	face int
}

func (o *b4Object) ID() int                 { return o.id }
func (o *b4Object) Location() game.Location { return o.loc }
func (o *b4Object) Type() int               { return o.typ }
func (o *b4Object) Face() int               { return o.face }

// b4Defs is an item-definition source with names/slots.
type b4Defs struct {
	names map[int]string
	slots map[int]int
	iface map[int]string
}

func (d b4Defs) IsStackable(int) bool      { return true }
func (d b4Defs) IsNoted(int) bool          { return false }
func (d b4Defs) WeightGrams(int) int       { return 0 }
func (d b4Defs) EquipmentSlot(id int) int  { return d.slots[id] }
func (d b4Defs) IsDoubleHanded(int) bool   { return false }
func (d b4Defs) Requirements(int) []int    { return nil }
func (d b4Defs) CombatRequirement(int) int { return 0 }
func (d b4Defs) IsTradeable(int) bool      { return true }
func (d b4Defs) IsSellable(int) bool       { return true }
func (d b4Defs) IsDropable(int) bool       { return true }
func (d b4Defs) UnNote(id int) int         { return id }
func (d b4Defs) PlaceholderID(int) int     { return -1 }
func (d b4Defs) ItemName(id int) string    { return d.names[id] }
func (d b4Defs) WeaponAttackSpeed(int) int { return 4 }
func (d b4Defs) WeaponAttackRange(int) int { return 1 }
func (d b4Defs) WeaponInterfaceName(id int) string {
	return d.iface[id]
}
func (d b4Defs) WeaponAttackAnim(int, string) int { return -1 }
func (d b4Defs) WeaponBlockAnim(int) int          { return 424 }

// b4ZoneSource is a game.ZoneBoundarySource over a tag map.
type b4ZoneSource map[string][]game.Boundary

func (z b4ZoneSource) ZoneBoundaries(tag string) []game.Boundary { return z[tag] }

func resetBatch4b(t *testing.T) *state {
	t.Helper()
	b4 = newBatch4bState()
	s := testState()
	s.tasks = game.NewTaskManager()
	return s
}

func runTasks(s *state, ticks int) {
	for cycle := int64(1); cycle <= int64(ticks); cycle++ {
		s.tasks.Process(cycle)
	}
}

func hasVarbit(sess *fakeSession, id, value int) bool {
	for _, vb := range sess.varbits {
		if vb == [2]int{id, value} {
			return true
		}
	}
	return false
}

func TestFeroxBoundsAndBarrierCrossing(t *testing.T) {
	s := resetBatch4b(t)
	if !feroxInsideEnclave(game.Location{X: 3140, Y: 3630}) {
		t.Fatal("town centre not inside")
	}
	if feroxInsideEnclave(game.Location{X: 3125, Y: 3619}) {
		t.Fatal("west of the wall reads inside")
	}
	// Entering: outside -> inside in one step.
	p, sess := newB4Player(game.Location{X: 3125, Y: 3619})
	barrier := &b4Object{id: 39652, loc: game.Location{X: 3126, Y: 3619}, face: 0}
	if !s.feroxPassThrough(&plugins.ObjectInteractionEvent{Player: p, Object: barrier}) {
		t.Fatal("entering refused")
	}
	runTasks(s, 3)
	if p.Location() != (game.Location{X: 3126, Y: 3619}) {
		t.Fatalf("crossed to %v", p.Location())
	}
	if !hasVarbit(sess.fakeSession, feroxBusyVarbit, 1) ||
		!hasVarbit(sess.fakeSession, feroxBusyVarbit, 0) {
		t.Fatalf("busy varbits = %v", sess.varbits)
	}
	// Teleblocked entry is refused with the warning line.
	p2, sess2 := newB4Player(game.Location{X: 3125, Y: 3619})
	game.TeleBlockApply(p2, "tester")
	s.feroxPassThrough(&plugins.ObjectInteractionEvent{Player: p2, Object: barrier})
	runTasks(s, 3)
	if p2.Location() != (game.Location{X: 3125, Y: 3619}) {
		t.Fatalf("teleblocked player crossed to %v", p2.Location())
	}
	found := false
	for _, m := range sess2.messages {
		if strings.Contains(m, "too dangerous to allow you into the Enclave") {
			found = true
		}
	}
	if !found {
		t.Fatalf("messages = %v", sess2.messages)
	}
	// Leaving without don't-ask warns (prompt captured, Yes crosses).
	p3, _ := newB4Player(game.Location{X: 3126, Y: 3619})
	var promptTitle string
	var callbacks []plugins.PromptCallback
	s.prompt = func(player *game.Player, title string, pairs ...any) bool {
		promptTitle = title
		for i := 1; i < len(pairs); i += 2 {
			callbacks = append(callbacks, pairs[i].(plugins.PromptCallback))
		}
		return true
	}
	outBarrier := &b4Object{id: 39653, loc: game.Location{X: 3125, Y: 3619}, face: 0}
	s.feroxPassThrough(&plugins.ObjectInteractionEvent{Player: p3, Object: outBarrier})
	// Continue past the warning statement: the prompt opens.
	p3.GetDialogueManager().Advance()
	if promptTitle != "Continue through the Barrier?" || len(callbacks) != 3 {
		t.Fatalf("prompt = %q with %d callbacks", promptTitle, len(callbacks))
	}
	// "Yes, and don't ask again." sets the attribute and crosses.
	callbacks[1](p3, 1, "Yes, and don't ask again.")
	if !attrBool(p3, feroxDontAskAttr) {
		t.Fatal("don't-ask not set by prompt")
	}
	runTasks(s, 3)
	if p3.Location() != (game.Location{X: 3125, Y: 3619}) {
		t.Fatalf("don't-ask leaving crossed to %v", p3.Location())
	}
	// Setting 255 toggles don't-ask + varbit 10532.
	req := map[string]any{"player": p3, "settingId": 255, "handled": false}
	s.feroxWarningSettingClicked(req)
	if attrBool(p3, feroxDontAskAttr) || req["handled"] != true {
		t.Fatal("setting 255 did not toggle off / mark handled")
	}
	// Inside/buffer varbit sync.
	objects := &b4Objects{newFakeObjects()}
	objects.standing[game.Location{X: 3126, Y: 3619}] = barrier
	s.objects = objects
	p4, sess4 := newB4Player(game.Location{X: 3140, Y: 3630})
	s.feroxSyncState(p4)
	if !hasVarbit(sess4.fakeSession, feroxInsideVarbit, 1) {
		t.Fatalf("inside varbit missing: %v", sess4.varbits)
	}
	p5, sess5 := newB4Player(game.Location{X: 3125, Y: 3619})
	s.feroxSyncState(p5)
	if !hasVarbit(sess5.fakeSession, feroxBufferVarbit, 1) {
		t.Fatalf("buffer varbit missing: %v", sess5.varbits)
	}
	// Safe-zone attack denial, lifted by teleblock.
	atk, _ := newB4Player(game.Location{X: 3140, Y: 3630})
	tgt, _ := newB4Player(game.Location{X: 3141, Y: 3630})
	if got := s.feroxDenySafeZoneAttack(atk, tgt); got == nil || *got {
		t.Fatal("safe-zone attack not denied")
	}
	game.TeleBlockApply(tgt, "tester")
	if got := s.feroxDenySafeZoneAttack(atk, tgt); got != nil {
		t.Fatal("teleblocked target still safe-zone denied")
	}
}

func TestFeroxPoolRestore(t *testing.T) {
	s := resetBatch4b(t)
	p, sess := newB4Player(game.Location{X: 3140, Y: 3630})
	p.Skills().SetLevel(game.SkillAttack, 70)
	p.Skills().SetCurrentLevels(game.SkillAttack, 10)
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 5)
	p.SetPoisonDamage(6)
	p.SetVenomed(true)
	p.SetRunEnergy(20)
	var emitted []string
	s.emit = func(name string, payload any) { emitted = append(emitted, name) }
	if !s.feroxPoolDrink(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("pool drink refused")
	}
	if got := p.Skills().CurrentLevel(game.SkillAttack); got != 70 {
		t.Fatalf("attack = %d, want 70", got)
	}
	if got := hitpointsOf(p); got != p.Skills().MaxLevel(game.SkillHitpoints) {
		t.Fatalf("hp = %d, want max", got)
	}
	if p.PoisonDamage() != 0 || p.IsVenomed() {
		t.Fatal("poison/venom not cured")
	}
	if p.GetRunEnergyUnits() != game.RunEnergyMaxUnits {
		t.Fatalf("run energy = %d", p.GetRunEnergyUnits())
	}
	found := false
	for _, name := range emitted {
		if name == "pool-of-refreshment:drunk" {
			found = true
		}
	}
	if !found {
		t.Fatalf("emitted = %v", emitted)
	}
	joined := strings.Join(sess.messages, "|")
	if !strings.Contains(joined, "You feel reinvigorated") {
		t.Fatalf("messages = %v", sess.messages)
	}
	runTasks(s, 5)
	if !hasVarbit(sess.fakeSession, feroxBusyVarbit, 0) {
		t.Fatalf("busy not cleared: %v", sess.varbits)
	}
}

func TestFreeForAllArena(t *testing.T) {
	s := resetBatch4b(t)
	p, sess := newB4Player(game.Location{X: 3128, Y: 3629})
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 3)
	// Enter: restored and landed a tick later.
	s.ffaEnter(&plugins.ObjectInteractionEvent{Player: p})
	runTasks(s, 3)
	if p.Location() != ffaLanding {
		t.Fatalf("landed at %v", p.Location())
	}
	if hitpointsOf(p) != p.Skills().MaxLevel(game.SkillHitpoints) {
		t.Fatal("not restored on entry")
	}
	// Area postEnter: attribute + overlay varbit.
	area := s.ffaArena()
	area.PostEnterHook(p)
	if !attrBool(p, ffaInArenaAttr) || !hasVarbit(sess.fakeSession, ffaPvpAreaVarbit, 1) {
		t.Fatalf("postEnter state: attr=%v varbits=%v", attrBool(p, ffaInArenaAttr), sess.varbits)
	}
	// Safe zone south of the line denies; fighting area allows.
	other, _ := newB4Player(game.Location{X: 3327, Y: 4752})
	if got := area.CanAttackHook(p, other, nil); got == nil || *got {
		t.Fatal("safe-zone FFA attack allowed")
	}
	game.MovePlayerTo(p, game.Location{X: 3327, Y: 4770})
	game.MovePlayerTo(other, game.Location{X: 3328, Y: 4770})
	if got := area.CanAttackHook(p, other, nil); got == nil || !*got {
		t.Fatal("fighting-area FFA attack denied")
	}
	// XP toggle via prompt.
	var callbacks []plugins.PromptCallback
	s.prompt = func(player *game.Player, title string, pairs ...any) bool {
		callbacks = nil
		for i := 1; i < len(pairs); i += 2 {
			callbacks = append(callbacks, pairs[i].(plugins.PromptCallback))
		}
		return true
	}
	s.ffaToggleXP(&plugins.ObjectInteractionEvent{Player: p})
	if len(callbacks) != 2 {
		t.Fatalf("prompt callbacks = %d", len(callbacks))
	}
	callbacks[0](p, 0, "Yes.")
	if !attrBool(p, ffaXPDisableAttr) || !hasVarbit(sess.fakeSession, ffaXPDisableVarbit, 1) {
		t.Fatal("XP not disabled")
	}
	xpEvent := &plugins.CanGainExperienceEvent{Player: p, Skill: game.SkillAttack}
	s.ffaBlockXP(xpEvent)
	if xpEvent.Allow == nil || *xpEvent.Allow {
		t.Fatal("XP gain not blocked in arena")
	}
	// Safe death: keep items, respawn at Ferox with skull.
	p.SetSkullType(game.SkullTypeRed)
	p.SetSkullTimer(500)
	drop := &plugins.ShouldDropItemsOnDeathEvent{Player: p}
	s.ffaKeepItems(drop)
	if drop.ShouldDrop == nil || *drop.ShouldDrop {
		t.Fatal("FFA death drops items")
	}
	death := &plugins.PlayerDeathEvent{Player: p}
	s.ffaRespawn(death)
	if !death.Handled || p.Location() != ffaReturn {
		t.Fatalf("respawn handled=%v at %v", death.Handled, p.Location())
	}
	if p.SkullTimer() != 500 || p.SkullType() != game.SkullTypeRed {
		t.Fatalf("skull = %d/%v", p.SkullTimer(), p.SkullType())
	}
	// Exit portal only claims inside the arena.
	if s.ffaExit(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("exit claimed outside arena")
	}
	game.MovePlayerTo(p, ffaLanding)
	if !s.ffaExit(&plugins.ObjectInteractionEvent{Player: p}) {
		t.Fatal("exit refused inside arena")
	}
	runTasks(s, 4)
	if p.Location() != ffaReturn {
		t.Fatalf("exited to %v", p.Location())
	}
	// PostLeave restores + clears overlay.
	game.MovePlayerTo(p, game.Location{X: 3327, Y: 4770})
	p.Skills().SetCurrentLevels(game.SkillHitpoints, 2)
	area.PostLeaveHook(p, false)
	if attrBool(p, ffaInArenaAttr) || !hasVarbit(sess.fakeSession, ffaPvpAreaVarbit, 0) {
		t.Fatal("postLeave did not clear arena state")
	}
	if hitpointsOf(p) != p.Skills().MaxLevel(game.SkillHitpoints) {
		t.Fatal("postLeave did not restore")
	}
}

func TestWebSlash(t *testing.T) {
	s := resetBatch4b(t)
	objects := &b4Objects{newFakeObjects()}
	webLoc := game.Location{X: 3095, Y: 3957}
	web := &b4Object{id: webObjectID, loc: webLoc, typ: 0, face: 0}
	objects.standing[webLoc] = web
	s.objects = objects

	p, sess := newB4Player(game.Location{X: 3094, Y: 3957})
	p.SetItemDefinitions(b4Defs{
		names: map[int]string{946: "Knife", 1333: "Rune scimitar"},
		slots: map[int]int{946: -1, 1333: game.WeaponSlot},
	})
	// No blade.
	if !s.webSlash(p, web, webObjectID, 0, false) {
		t.Fatal("web slash not claimed")
	}
	if !strings.Contains(strings.Join(sess.messages, "|"), webNoBladeMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Knife, rand 0: success, slashed after 2 ticks, regrow 99.
	p.Inventory().Adds(946, 1)
	s.rand = func() float64 { return 0 }
	s.webSlash(p, web, webObjectID, 0, false)
	if !strings.Contains(strings.Join(sess.messages, "|"), webSlashMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}
	runTasks(s, 3)
	if objects.Get(webSlashedObjectID, webLoc) == nil {
		t.Fatal("web did not turn slashed")
	}
	runTasks(s, 120)
	if objects.Get(webObjectID, webLoc) == nil {
		t.Fatal("web did not regrow")
	}
	// Knife, rand high: fail, web stands.
	s.rand = func() float64 { return 0.9 }
	s.webSlash(p, web, webObjectID, 0, false)
	if !strings.Contains(strings.Join(sess.messages, "|"), webFailMessage) {
		t.Fatalf("messages = %v", sess.messages)
	}
	// Chance rules: knife 0.5, wilderness sword 1, noted 0.
	if got := s.webCutChance(p, 946); got != 0.5 {
		t.Fatalf("knife chance = %v", got)
	}
	p.SetItemDefinitions(b4Defs{
		names: map[int]string{21809: "Wilderness sword 4"},
		slots: map[int]int{21809: game.WeaponSlot},
	})
	if got := s.webCutChance(p, 21809); got != 1 {
		t.Fatalf("wilderness sword chance = %v", got)
	}
	// Aranea boots wade: no message, force movement installed.
	p2, sess2 := newB4Player(game.Location{X: 3094, Y: 3957})
	p2.Equipment().SetItem(game.FeetSlot, game.NewItem(29806, 1))
	s.webSlash(p2, web, webObjectID, 0, false)
	if len(sess2.messages) != 0 {
		t.Fatalf("wade messages = %v", sess2.messages)
	}
	if p2.ForceMovement() == nil {
		t.Fatal("wade force movement not installed")
	}
	runTasks(s, 3)
	if p2.Location() != webLoc {
		t.Fatalf("waded to %v, want web tile", p2.Location())
	}
}

func TestWildernessStatisticsAndOverlay(t *testing.T) {
	s := resetBatch4b(t)
	b4.wild = game.NewWilderness(b4ZoneSource{
		"pvp": {game.NewBoundary(2944, 3391, 3520, 4351, 0)},
	}, nil)
	killer, ksess := newB4Player(game.Location{X: 3100, Y: 3600})
	victim, vsess := newB4Player(game.Location{X: 3101, Y: 3600})
	// Toggle K/D.
	s.wildStatsToggle(&plugins.ObjectInteractionEvent{Player: killer})
	if !attrBool(killer, wildStatsShowKDAttr) ||
		!hasVarbit(ksess.fakeSession, wildStatsShowKDVB, 1) {
		t.Fatal("K/D toggle failed")
	}
	// Defeat in the wilderness records both sides.
	s.wildStatsRecordDefeat(&plugins.PlayerDefeatedEvent{Killer: killer, Victim: victim})
	if attrInt(killer, wildStatsKillsAttr) != 1 || attrInt(victim, wildStatsDeathsAttr) != 1 {
		t.Fatalf("kills/deaths = %d/%d",
			attrInt(killer, wildStatsKillsAttr), attrInt(victim, wildStatsDeathsAttr))
	}
	if !hasVarbit(ksess.fakeSession, wildStatsKillsVB, 1) ||
		!hasVarbit(vsess.fakeSession, wildStatsDeathsVB, 1) {
		t.Fatal("K/D varbits not synced")
	}
	// Self-kill and out-of-wilderness deaths do not count.
	s.wildStatsRecordDefeat(&plugins.PlayerDefeatedEvent{Killer: killer, Victim: killer})
	game.MovePlayerTo(victim, game.Location{X: 3200, Y: 3200})
	s.wildStatsRecordDefeat(&plugins.PlayerDefeatedEvent{Killer: killer, Victim: victim})
	if attrInt(killer, wildStatsKillsAttr) != 1 {
		t.Fatal("non-wilderness defeat counted")
	}
	// Overlay sync: in the wilderness the varbit + icons show;
	// leaving hides them.
	p, sess := newB4Player(game.Location{X: 3100, Y: 3600})
	s.wildProcessPlayer(p)
	if !hasVarbit(sess.fakeSession, wildVarbitInWilderness, 1) {
		t.Fatalf("in-wilderness varbit missing: %v", sess.varbits)
	}
	iconsShown := false
	for _, d := range sess.display {
		if d[0] == wildPvpIconsUID && d[1] == false {
			iconsShown = true
		}
	}
	if !iconsShown {
		t.Fatalf("pvp icons not shown: %v", sess.display)
	}
	game.MovePlayerTo(p, game.Location{X: 3200, Y: 3200})
	s.wildProcessPlayer(p)
	if !hasVarbit(sess.fakeSession, wildVarbitInWilderness, 0) {
		t.Fatalf("in-wilderness varbit not cleared: %v", sess.varbits)
	}
	iconsHidden := false
	for _, d := range sess.display {
		if d[0] == wildPvpIconsUID && d[1] == true {
			iconsHidden = true
		}
	}
	if !iconsHidden {
		t.Fatalf("pvp icons not hidden: %v", sess.display)
	}
	// canTeleport + aggression tolerance rules.
	deep, _ := newB4Player(game.Location{X: 3100, Y: 3900})
	if got := s.wildCanTeleport(deep, 20); got == nil || *got {
		t.Fatal("deep wilderness teleport allowed")
	}
	if got := s.wildNpcAggressionTolerance(deep); got == nil || !*got {
		t.Fatal("aggression tolerance missing in wilderness")
	}
	// wilderness:rules answerer.
	req := &WildernessRulesRequest{}
	s.wildAnswerRules(req)
	if req.Rules == nil || req.Rules.Process == nil || req.Rules.CanTeleport == nil {
		t.Fatal("rules answerer incomplete")
	}
}

func TestWildernessDiaryFountainDemonic(t *testing.T) {
	s := resetBatch4b(t)
	var diary []string
	s.emit = func(name string, payload any) {
		if name == "diary:task" {
			if m, ok := payload.(map[string]any); ok {
				diary = append(diary, m["task"].(string))
			}
		}
	}
	p, _ := newB4Player(game.Location{X: 3100, Y: 3600})
	s.wildDiaryOreMined(map[string]any{"player": p, "itemId": wildDiaryIronOreID})
	s.wildDiaryFished(map[string]any{"player": p, "itemId": wildDiaryRawLavaEelID})
	s.wildDiaryTeleported(map[string]any{"player": p, "name": "ghorrock teleport"})
	// Eggs: five pickups on a wilderness tile.
	for i := 0; i < 5; i++ {
		s.wildDiaryItemTaken(map[string]any{
			"player": p, "itemId": wildDiaryEggsID, "amount": 1,
			"groundItem": &game.ItemOnGround{Position: game.Location{X: 3100, Y: 3600}},
		})
	}
	want := []string{
		"mine-some-iron-ore-in-the-wilderness",
		"fish-some-raw-lava-eel-in-the-wilderness",
		"teleport-to-ghorrock",
		"collect-5-red-spiders-eggs-from-the-wilderness",
	}
	if strings.Join(diary, ",") != strings.Join(want, ",") {
		t.Fatalf("diary tasks = %v", diary)
	}
	// Demonic Ruins: message on enter, +1 prayer every 5 ticks.
	ruin, rsess := newB4Player(game.Location{X: 3294, Y: 3889})
	ruin.Skills().SetLevel(game.SkillPrayer, 70)
	ruin.Skills().SetCurrentLevels(game.SkillPrayer, 10)
	area := s.demonicArea()
	area.PostEnterHook(ruin)
	if !strings.Contains(strings.Join(rsess.messages, "|"), "dark and ancient energy") {
		t.Fatalf("messages = %v", rsess.messages)
	}
	for i := 0; i < 5; i++ {
		area.ProcessHook(ruin)
	}
	if got := ruin.Skills().CurrentLevel(game.SkillPrayer); got != 11 {
		t.Fatalf("prayer = %d, want 11", got)
	}
	// Fountain: no access without a fountain loc; with one in
	// range (and open ground) runes bypass + varbit lights.
	fp, fsess := newB4Player(game.Location{X: 3375, Y: 3895})
	if s.fountainHasAccess(fp) {
		t.Fatal("fountain access without fountain loc")
	}
	objects := &b4Objects{newFakeObjects()}
	fountainLoc := game.Location{X: 3377, Y: 3895}
	objects.standing[fountainLoc] = &b4Object{id: 31941, loc: fountainLoc}
	s.objects = objects
	if !s.fountainHasAccess(fp) {
		t.Fatal("fountain access refused in range")
	}
	bypass := &plugins.SpellRuneBypassEvent{Player: fp}
	s.fountainBypassRunes(bypass)
	if bypass.Bypass == nil || !*bypass.Bypass {
		t.Fatal("rune bypass not granted")
	}
	s.fountainSyncSpellbook(fp)
	if !hasVarbit(fsess.fakeSession, fountainActiveVarbit, 1) {
		t.Fatalf("fountain varbit missing: %v", fsess.varbits)
	}
	xp := &plugins.CanGainExperienceEvent{Player: fp, Skill: game.SkillMagic}
	s.fountainBlockMagicXP(xp)
	if xp.Allow == nil || *xp.Allow {
		t.Fatal("magic XP not blocked at fountain")
	}
}

func TestBatch4bPluginsLoad(t *testing.T) {
	resetBatch4b(t)
	savedAPI, savedEmit, savedPrompt := shared.api, shared.emit, shared.prompt
	defer func() { shared.api, shared.emit, shared.prompt = savedAPI, savedEmit, savedPrompt }()
	hub := plugins.NewHub(
		[]plugins.Plugin{FeroxEnclavePlugin, WildernessRemainderPlugin},
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	loaded := strings.Join(hub.Loaded(), ",")
	if !strings.Contains(loaded, "FeroxEnclave") ||
		!strings.Contains(loaded, "WildernessRemainder") {
		t.Fatalf("loaded = %v", hub.Loaded())
	}
	if FeroxEnclavePlugin.Members || WildernessRemainderPlugin.Members {
		t.Fatal("upstream plugins carry no members flag")
	}
}
