package upstreamdelta

import (
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- fakes ---------------------------------------------------------

type batch2aFakeSession struct {
	messages   []string
	strings    []string
	scripts    []int
	interfaces []int
	prompts    []string
	sounds     [][4]int
	chatboxes  []int
}

func (f *batch2aFakeSession) SendChatboxInterface(id int, _ bool) {
	f.chatboxes = append(f.chatboxes, id)
}
func (f *batch2aFakeSession) SendNpcHeadOnInterface(int, int) {}
func (f *batch2aFakeSession) SendPlayerHeadOnInterface(int)   {}
func (f *batch2aFakeSession) SendInterfaceAnimation(int, int) {}
func (f *batch2aFakeSession) SendString(text string, _ int) {
	f.strings = append(f.strings, text)
}
func (f *batch2aFakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	f.scripts = append(f.scripts, id)
	for _, arg := range args {
		f.strings = append(f.strings, arg.StringValue())
	}
}
func (f *batch2aFakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *batch2aFakeSession) SendItemOnInterfaces(int, int, int)         {}
func (f *batch2aFakeSession) SendInterfaceScript(int)                    {}
func (f *batch2aFakeSession) SendInterface(id int) {
	f.interfaces = append(f.interfaces, id)
}
func (f *batch2aFakeSession) SendInterfaceRemoval()       {}
func (f *batch2aFakeSession) IsChatboxInterface(int) bool { return false }
func (f *batch2aFakeSession) WithChatboxOwner(_ any, present func()) {
	present()
}
func (f *batch2aFakeSession) SendPacket([]byte)                 {}
func (f *batch2aFakeSession) SendVarbit(int, int)               {}
func (f *batch2aFakeSession) GetVarbit(int) int                 { return 0 }
func (f *batch2aFakeSession) SendRunEnergy(int, bool, int, int) {}
func (f *batch2aFakeSession) SendDestination(int, int)          {}
func (f *batch2aFakeSession) SendVarp(int, int)                 {}
func (f *batch2aFakeSession) FlushTick(int64) error             { return nil }
func (f *batch2aFakeSession) Close(int, string)                 {}
func (f *batch2aFakeSession) IsOpen() bool                      { return true }
func (f *batch2aFakeSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch2aFakeSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch2aFakeSession) SendSoundEffect(id, volume, delay, loop int) {
	f.sounds = append(f.sounds, [4]int{id, volume, delay, loop})
}
func (f *batch2aFakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {}
func (f *batch2aFakeSession) SendEnterAmountPrompt(prompt string) {
	f.prompts = append(f.prompts, prompt)
}
func (f *batch2aFakeSession) SendEnterInputPrompt(prompt string) {
	f.prompts = append(f.prompts, prompt)
}
func (f *batch2aFakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}
func (f *batch2aFakeSession) hasString(substr string) bool {
	for _, m := range f.strings {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type batch2aFakeDefs struct{ names map[int]string }

func (d batch2aFakeDefs) IsStackable(int) bool      { return false }
func (d batch2aFakeDefs) IsNoted(int) bool          { return false }
func (d batch2aFakeDefs) WeightGrams(int) int       { return 0 }
func (d batch2aFakeDefs) EquipmentSlot(int) int     { return -1 }
func (d batch2aFakeDefs) IsDoubleHanded(int) bool   { return false }
func (d batch2aFakeDefs) Requirements(int) []int    { return nil }
func (d batch2aFakeDefs) CombatRequirement(int) int { return 0 }
func (d batch2aFakeDefs) IsTradeable(int) bool      { return true }
func (d batch2aFakeDefs) IsSellable(int) bool       { return true }
func (d batch2aFakeDefs) IsDropable(int) bool       { return true }
func (d batch2aFakeDefs) UnNote(id int) int         { return id }
func (d batch2aFakeDefs) PlaceholderID(int) int     { return -1 }
func (d batch2aFakeDefs) ItemName(id int) string    { return d.names[id] }
func (d batch2aFakeDefs) IsMembersItem(int) bool    { return false }

func batch2aTestPlayer(name string) (*game.Player, *batch2aFakeSession) {
	p := game.NewPlayer(name, game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(batch2aFakeDefs{names: map[int]string{
		995: "Coins", 4151: "Abyssal whip",
	}})
	fs := &batch2aFakeSession{}
	p.Session = fs
	return p, fs
}

// batch2aScheduler captures scheduled actions for manual ticks.
type batch2aScheduler struct {
	actions []func() bool
}

func (s *batch2aScheduler) schedule(_ int, action func() bool) bool {
	s.actions = append(s.actions, action)
	return true
}

func (s *batch2aScheduler) tick(n int) {
	for i := 0; i < n; i++ {
		var pending []func() bool
		for _, action := range s.actions {
			if !action() {
				pending = append(pending, action)
			}
		}
		s.actions = pending
	}
}

type batch2aEmit struct {
	name    string
	payload any
}

func batch2aTestState() (*batch2aState, *batch2aScheduler, *[]batch2aEmit) {
	scheduler := &batch2aScheduler{}
	emits := &[]batch2aEmit{}
	state := &batch2aState{
		combining:   map[*game.Player]bool{},
		setStatsGen: map[*game.Player]int{},
		scheduleFn:  scheduler.schedule,
		randomFn:    func() float64 { return 0 },
		emit: func(name string, payload any) {
			*emits = append(*emits, batch2aEmit{name, payload})
		},
	}
	return state, scheduler, emits
}

func batch2aSetRights(t *testing.T, rights map[*game.Player]int) {
	t.Helper()
	previous := game.TeleportRightsSource
	game.TeleportRightsSource = func(p *game.Player) int { return rights[p] }
	t.Cleanup(func() { game.TeleportRightsSource = previous })
}

func TestBatch2APluginFlags(t *testing.T) {
	for _, plugin := range []plugins.Plugin{
		ItemInspectsPlugin, MeiyerditchTattyNotePlugin,
		CalcifiedMothPlugin, ZurielsStaffPlugin,
		BurningClawsPlugin, TeleportSpheresPlugin,
	} {
		if !plugin.Members {
			t.Errorf("%s: Members = false, want true", plugin.Name)
		}
	}
	if RottenPotatoPlugin.Members {
		t.Error("RottenPotato: Members = true, want false (no upstream flag)")
	}
	names := []string{
		RottenPotatoPlugin.Name, ItemInspectsPlugin.Name,
		MeiyerditchTattyNotePlugin.Name, CalcifiedMothPlugin.Name,
		ZurielsStaffPlugin.Name, BurningClawsPlugin.Name,
		TeleportSpheresPlugin.Name,
	}
	want := "RottenPotato,ItemInspects,MeiyerditchTattyNote," +
		"CalcifiedMoth,ZurielsStaff,BurningClaws,TeleportSpheres"
	if strings.Join(names, ",") != want {
		t.Errorf("plugin names = %v, want %s", names, want)
	}
}

func batch2aPickMenu(t *testing.T, p *game.Player, option int) {
	t.Helper()
	current := p.GetDialogueManager().GetCurrent()
	dialogue, ok := current.(*game.OptionDialogue)
	if !ok {
		t.Fatalf("current dialogue = %T, want OptionDialogue", current)
	}
	// Resume delivers the 1-based child index.
	dialogue.Execute(game.DialogueOption(option))
}

func TestBatch2ARottenPotatoGateAndEat(t *testing.T) {
	state, scheduler, emits := batch2aTestState()
	owner, fs := batch2aTestPlayer("owner")
	guest, guestFS := batch2aTestPlayer("guest")
	batch2aSetRights(t, map[*game.Player]int{owner: game.RightsOwner})

	// Below owner: the refusal line, no menu.
	if !state.batch2aPotatoEat(&plugins.PluginItemActionEvent{
		Player: guest, ItemID: batch2aPotatoID}) {
		t.Fatal("eat not claimed for guest")
	}
	if !guestFS.has(batch2aRefusal) || len(guestFS.chatboxes) != 0 {
		t.Fatalf("guest msgs=%v chatboxes=%v", guestFS.messages, guestFS.chatboxes)
	}

	// Owner: Eat menu, Set all stats prompts, then one skill
	// a tick in order with the setstat lines.
	owner.Inventory().SetItem(0, game.NewItem(batch2aPotatoID, 1))
	owner.Inventory().SetItem(1, game.NewItem(995, 100))
	if !state.batch2aPotatoEat(&plugins.PluginItemActionEvent{
		Player: owner, ItemID: batch2aPotatoID}) {
		t.Fatal("eat not claimed for owner")
	}
	batch2aPickMenu(t, owner, 1)
	if len(fs.prompts) != 1 || fs.prompts[0] != "Enter a level:" {
		t.Fatalf("prompts = %v", fs.prompts)
	}
	owner.GetEnteredAmountAction().Execute(50)
	scheduler.tick(1)
	if !fs.has("setstat attack 50") {
		t.Fatalf("after 1 tick msgs=%v", fs.messages)
	}
	scheduler.tick(30)
	if !fs.has("... finished cheating.") ||
		owner.Skills().MaxLevel(game.SkillAttack) != 50 ||
		owner.Skills().MaxLevel(game.SkillHitpoints) != 50 ||
		owner.Skills().Experience(game.SkillAttack) !=
			game.ExperienceForLevel(50) {
		t.Fatalf("set stats: msgs=%v attack=%d hp=%d",
			fs.messages, owner.Skills().MaxLevel(game.SkillAttack),
			owner.Skills().MaxLevel(game.SkillHitpoints))
	}

	// Out-of-range level refuses; Hitpoints floors at 10.
	state.batch2aSetAllStats(owner, 100)
	if !fs.has("Enter a level from 1 to 99.") {
		t.Fatalf("level refusal missing: %v", fs.messages)
	}
	state.batch2aSetStat(owner, game.SkillHitpoints, 1)
	if owner.Skills().MaxLevel(game.SkillHitpoints) != 10 {
		t.Fatalf("hp floor = %d, want 10",
			owner.Skills().MaxLevel(game.SkillHitpoints))
	}

	// Wipe inventory keeps the potato and saves.
	state.batch2aWipeInventory(owner)
	if owner.Inventory().GetAmount(995) != 0 ||
		owner.Inventory().GetAmount(batch2aPotatoID) != 1 {
		t.Fatalf("wipe: coins=%d potato=%d",
			owner.Inventory().GetAmount(995),
			owner.Inventory().GetAmount(batch2aPotatoID))
	}
	foundSave := false
	for _, emit := range *emits {
		if emit.name == "persistence:save" {
			foundSave = true
		}
	}
	if !foundSave {
		t.Fatalf("no persistence:save emit in %v", *emits)
	}

	// Setup POH unheard refuses.
	state.batch2aSetupHouse(owner)
	if !fs.has("Your house couldn't be set up.") {
		t.Fatalf("house refusal missing: %v", fs.messages)
	}
}

func TestBatch2ARottenPotatoSlicePeelMash(t *testing.T) {
	state, _, emits := batch2aTestState()
	owner, fs := batch2aTestPlayer("owner")
	batch2aSetRights(t, map[*game.Player]int{owner: game.RightsDeveloper})

	// Slice with no random-events listener: the chooser line.
	state.batch2aPotatoSlice(&plugins.PluginItemActionEvent{
		Player: owner, ItemID: batch2aPotatoID})
	if !fs.has("There are no random events to choose from.") {
		t.Fatalf("slice msgs=%v", fs.messages)
	}
	if got := batch2aRandomEventResult("busy", "X"); !strings.Contains(got, "busy") {
		t.Fatalf("busy result = %q", got)
	}

	// Peel > Teleport to RARE! with no ground manager.
	state.batch2aTeleportToRare(owner)
	if !fs.has("There are no rares on the ground.") {
		t.Fatalf("rare msgs=%v", fs.messages)
	}

	// Mash: keep logged in, transmogrify back to normal.
	state.batch2aPotatoMash(&plugins.PluginItemActionEvent{
		Player: owner, ItemID: batch2aPotatoID})
	batch2aPickMenu(t, owner, 1)
	if !fs.has("You will not be logged out for inactivity.") {
		t.Fatalf("mash msgs=%v", fs.messages)
	}
	owner.SetNpcTransformationID(123)
	state.batch2aSetTransformation(owner, -1)
	if owner.NpcTransformationID() != -1 {
		t.Fatalf("transformation = %d, want -1", owner.NpcTransformationID())
	}
	// Unknown NPC id refuses (no spawn-info resolver wired).
	state.batch2aTransform(owner, 999999)
	if !fs.has("There is no NPC 999999.") {
		t.Fatalf("transform msgs=%v", fs.messages)
	}
	_ = emits
}

func TestBatch2ARottenPotatoUses(t *testing.T) {
	state, _, emits := batch2aTestState()
	owner, fs := batch2aTestPlayer("owner")
	guest, _ := batch2aTestPlayer("guest")
	target, _ := batch2aTestPlayer("target")
	batch2aSetRights(t, map[*game.Player]int{owner: game.RightsOwner})

	// Item on potato deletes the whole stack.
	owner.Inventory().SetItem(0, game.NewItem(batch2aPotatoID, 1))
	owner.Inventory().SetItem(1, game.NewItem(995, 2500))
	event := &plugins.PluginItemOnItemEvent{
		Player: owner, UsedItemID: 995, UsedItemSlot: 1,
		UsedWithItemID: batch2aPotatoID, UsedWithItemSlot: 0,
	}
	state.batch2aPotatoItemOnItem(event)
	if !event.Handled || owner.Inventory().GetAmount(995) != 0 ||
		!fs.has("Whee... Coins All gone!") {
		t.Fatalf("delete: handled=%v coins=%d msgs=%v",
			event.Handled, owner.Inventory().GetAmount(995), fs.messages)
	}
	// Below owner it falls through quietly.
	guest.Inventory().SetItem(0, game.NewItem(batch2aPotatoID, 1))
	guest.Inventory().SetItem(1, game.NewItem(995, 5))
	event = &plugins.PluginItemOnItemEvent{
		Player: guest, UsedItemID: batch2aPotatoID, UsedItemSlot: 0,
		UsedWithItemID: 995, UsedWithItemSlot: 1,
	}
	state.batch2aPotatoItemOnItem(event)
	if event.Handled || guest.Inventory().GetAmount(995) != 5 {
		t.Fatal("guest item-on-potato claimed or deleted")
	}

	// Potato on object emits the party-chest request and
	// falls through unheard.
	objectEvent := &plugins.ItemOnObjectEvent{
		Player: owner, ItemID: batch2aPotatoID, ObjectID: 12345,
	}
	state.batch2aPotatoOnObject(objectEvent)
	if objectEvent.Handled {
		t.Fatal("party chest claimed unheard")
	}
	found := false
	for _, emit := range *emits {
		if emit.name == "party-room:fill-chest" {
			request := emit.payload.(*Batch2APartyChestRequest)
			found = len(request.Items) == 6 &&
				request.Items[0].ID == 1038
		}
	}
	if !found {
		t.Fatalf("party chest emit missing/wrong: %v", *emits)
	}

	// Potato on player lists the inventory, counted.
	target.Inventory().SetItem(0, game.NewItem(995, 1500))
	target.Inventory().SetItem(1, game.NewItem(4151, 1))
	target.Inventory().SetItem(2, game.NewItem(995, 500))
	playerEvent := &plugins.PluginItemOnPlayerEvent{
		Player: owner, Target: target, ItemID: batch2aPotatoID,
	}
	state.batch2aPotatoOnPlayer(playerEvent)
	if !playerEvent.Handled || !fs.has("target's inventory:") ||
		!fs.has("2,000 x Coins") || !fs.has("1 x Abyssal whip") {
		t.Fatalf("inventory list: handled=%v msgs=%v",
			playerEvent.Handled, fs.messages)
	}
}

func TestBatch2AItemInspects(t *testing.T) {
	if len(batch2aInspects) != 15 {
		t.Fatalf("inspects = %d, want 15", len(batch2aInspects))
	}
	p, fs := batch2aTestPlayer("tester")
	line := batch2aInspects[13].line // Vorkath's head
	if !batch2aInspect(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 21907}, line) {
		t.Fatal("inspect not claimed")
	}
	if !fs.hasString("Perhaps Ava would like to see this?") {
		t.Fatalf("inspect strings=%v", fs.strings)
	}
	// Long lines wrap with <br>.
	long := batch2aInspects[0].line
	batch2aInspect(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 1}, long)
	if !fs.hasString("<br>") {
		t.Fatalf("wrapped line missing <br>: %v", fs.strings)
	}
}

func TestBatch2AMeiyerditchTattyNote(t *testing.T) {
	state, _, _ := batch2aTestState()
	p, fs := batch2aTestPlayer("tester")

	// Wrong skeleton falls through.
	if state.batch2aSearchSkeleton(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: 123}) {
		t.Fatal("wrong skeleton claimed")
	}
	// Search gives the note with its object box.
	if !state.batch2aSearchSkeleton(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch2aSkeletonID}) {
		t.Fatal("search not claimed")
	}
	if p.Inventory().GetAmount(batch2aTattyNoteID) != 1 ||
		!fs.hasString(batch2aNoteFound) {
		t.Fatalf("note=%d strings=%v",
			p.Inventory().GetAmount(batch2aTattyNoteID), fs.strings)
	}
	// Holding it, the search finds nothing.
	state.batch2aSearchSkeleton(&plugins.ObjectInteractionEvent{
		Player: p, ObjectID: batch2aSkeletonID})
	if !fs.has(batch2aNoteNothing) ||
		p.Inventory().GetAmount(batch2aTattyNoteID) != 1 {
		t.Fatalf("second search msgs=%v", fs.messages)
	}
	// Read opens the long scroll with the note text.
	if !state.batch2aReadNote(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch2aTattyNoteID}) {
		t.Fatal("read not claimed")
	}
	if len(fs.interfaces) != 1 || fs.interfaces[0] != 625 ||
		len(fs.scripts) == 0 || fs.scripts[len(fs.scripts)-1] != 418 ||
		!fs.hasString("He stabbed me!") {
		t.Fatalf("read: interfaces=%v scripts=%v strings=%v",
			fs.interfaces, fs.scripts, fs.strings)
	}
	if !strings.Contains(batch2aNoteText, "<br><br>") {
		t.Fatal("note text missing paragraph breaks")
	}
}

func TestBatch2ACalcifiedMoth(t *testing.T) {
	state, _, emits := batch2aTestState()
	stage := 0
	state.emit = func(name string, payload any) {
		*emits = append(*emits, batch2aEmit{name, payload})
		if request, ok := payload.(*game.QuestStageRequest); ok {
			request.Stage = stage
			request.Answered = true
		}
	}
	p, fs := batch2aTestPlayer("tester")
	p.Inventory().SetItem(0, game.NewItem(batch2aCalcifiedMothID, 1))

	// Before the city opens: locked, moth kept.
	if !state.batch2aCrushMoth(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch2aCalcifiedMothID}) {
		t.Fatal("crush not claimed")
	}
	if !fs.has(batch2aMothLocked) ||
		p.Inventory().GetAmount(batch2aCalcifiedMothID) != 1 {
		t.Fatalf("locked: msgs=%v moth=%d", fs.messages,
			p.Inventory().GetAmount(batch2aCalcifiedMothID))
	}

	// City open: the moth is consumed and the teleport lands
	// in Cam Torum, emitting cam-torum:arrived.
	stage = batch2aCityOpenStage
	manager := game.NewTaskManager()
	game.SetTeleportTaskSubmit(manager.Schedule)
	t.Cleanup(func() { game.SetTeleportTaskSubmit(nil) })
	if !state.batch2aCrushMoth(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch2aCalcifiedMothID}) {
		t.Fatal("crush not claimed when open")
	}
	if p.Inventory().GetAmount(batch2aCalcifiedMothID) != 0 ||
		!fs.has(batch2aCrushMessage) {
		t.Fatalf("crush: moth=%d msgs=%v",
			p.Inventory().GetAmount(batch2aCalcifiedMothID), fs.messages)
	}
	for cycle := int64(1); cycle <= 10; cycle++ {
		manager.Process(cycle)
	}
	if p.Location() != batch2aCamTorum {
		t.Fatalf("landed at %v, want %v", p.Location(), batch2aCamTorum)
	}
	found := false
	for _, emit := range *emits {
		if emit.name == "cam-torum:arrived" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no cam-torum:arrived in %v", *emits)
	}

	// The adminpanel destination describes itself.
	request := &Batch2ATeleportDestinationsRequest{}
	state.batch2aDescribeMothTeleport(request)
	if len(request.List) != 1 || request.List[0].Key != "cam-torum" ||
		request.List[0].Tile != batch2aCamTorum {
		t.Fatalf("destinations = %+v", request.List)
	}
}

type batch2aFakeSpell struct {
	id   int
	book game.Spellbook
}

func (s batch2aFakeSpell) SpellID() int          { return s.id }
func (s batch2aFakeSpell) MaximumHit() int       { return 30 }
func (s batch2aFakeSpell) BaseExperience() int   { return 0 }
func (s batch2aFakeSpell) SplashExperience() int { return 0 }
func (s batch2aFakeSpell) AttackSpeed() int      { return 5 }
func (s batch2aFakeSpell) HitDelay() int         { return -1 }
func (s batch2aFakeSpell) SpellRadius() int      { return 0 }
func (s batch2aFakeSpell) Spellbook() game.Spellbook {
	return s.book
}
func (s batch2aFakeSpell) CanCast(*game.Player, bool) bool { return true }
func (s batch2aFakeSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s batch2aFakeSpell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s batch2aFakeSpell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}

func TestBatch2AZurielsStaff(t *testing.T) {
	state, _, _ := batch2aTestState()
	p, _ := batch2aTestPlayer("tester")
	p.Equipment().SetItem(game.WeaponSlot,
		game.NewItem(batch2aZurielsStaffID, 1))
	_ = p.GetCombat() // bind the combatant identity
	if !batch2aWieldsZuriel(&p.Mobile) {
		t.Fatal("staff not wielded")
	}

	// Standard and Ancient casts speed to 4; Lunar does not.
	for _, tc := range []struct {
		spell batch2aFakeSpell
		want  int
	}{
		{batch2aFakeSpell{id: 1152, book: game.SpellbookNormal}, 4},
		{batch2aFakeSpell{id: 12891, book: game.SpellbookAncient}, 4},
		{batch2aFakeSpell{id: 1, book: game.SpellbookLunar}, 5},
	} {
		p.GetCombat().SetCastSpell(tc.spell)
		event := &game.AttackSpeedEvent{
			Attacker: &p.Mobile, CombatType: game.CombatTypeMagic, Speed: 5,
		}
		state.batch2aZurielAttackSpeed(event)
		if event.Speed != tc.want {
			t.Errorf("spell %d speed = %d, want %d",
				tc.spell.id, event.Speed, tc.want)
		}
	}
	// Melee swings and other weapons are untouched.
	p.GetCombat().SetCastSpell(
		batch2aFakeSpell{id: 12891, book: game.SpellbookAncient})
	event := &game.AttackSpeedEvent{
		Attacker: &p.Mobile, CombatType: game.CombatTypeMelee, Speed: 5,
	}
	state.batch2aZurielAttackSpeed(event)
	if event.Speed != 5 {
		t.Fatalf("melee speed = %d, want 5", event.Speed)
	}

	// Ice accuracy +10% on the roll; Blood does not.
	if got := state.batch2aZurielIceAccuracy(&p.Mobile, 1000); got != 1100 {
		t.Fatalf("ice roll = %d, want 1100", got)
	}
	p.GetCombat().SetCastSpell(
		batch2aFakeSpell{id: 12929, book: game.SpellbookAncient})
	if got := state.batch2aZurielIceAccuracy(&p.Mobile, 1000); got != 1000 {
		t.Fatalf("blood roll = %d, want 1000", got)
	}

	// Effect multipliers: Blood x1.5, Smoke/Shadow x2, Ice x1.
	for id, want := range map[int]float64{
		12929: 1.5, 12975: 2, 13023: 2, 12891: 1,
	} {
		payload := &game.MagicHitEffectsPayload{
			Attacker: &p.Mobile, Allowed: true, EffectMultiplier: 1,
			Spell: batch2aFakeSpell{id: id, book: game.SpellbookAncient},
		}
		state.batch2aZurielAncientEffect(payload)
		if payload.EffectMultiplier != want {
			t.Errorf("spell %d multiplier = %v, want %v",
				id, payload.EffectMultiplier, want)
		}
	}
	// A vetoed effect is left alone.
	payload := &game.MagicHitEffectsPayload{
		Attacker: &p.Mobile, Allowed: false, EffectMultiplier: 1,
		Spell: batch2aFakeSpell{id: 12929, book: game.SpellbookAncient},
	}
	state.batch2aZurielAncientEffect(payload)
	if payload.EffectMultiplier != 1 {
		t.Fatal("vetoed effect scaled")
	}
}

func TestBatch2ABurningClawsCombine(t *testing.T) {
	state, scheduler, _ := batch2aTestState()
	p, fs := batch2aTestPlayer("tester")
	for slot := 0; slot < 4; slot++ {
		p.Inventory().SetItem(slot, game.NewItem(995, 1))
	}
	p.Inventory().SetItem(4, game.NewItem(batch2aBurningClawID, 1))
	p.Inventory().SetItem(5, game.NewItem(batch2aBurningClawID, 1))

	// Same slot does nothing.
	state.batch2aCombineClaws(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch2aBurningClawID, UsedItemSlot: 4,
		UsedWithItemID: batch2aBurningClawID, UsedWithItemSlot: 4,
	})
	if len(scheduler.actions) != 0 {
		t.Fatal("same-slot combine scheduled")
	}

	// The pair combines on the 4th tick, not before.
	if !state.batch2aCombineClaws(&plugins.PluginItemOnItemEvent{
		Player: p, UsedItemID: batch2aBurningClawID, UsedItemSlot: 4,
		UsedWithItemID: batch2aBurningClawID, UsedWithItemSlot: 5,
	}) {
		t.Fatal("combine not claimed")
	}
	if len(fs.sounds) != 1 || fs.sounds[0][0] != batch2aClawCombineSound ||
		fs.sounds[0][2] != batch2aClawSoundDelay {
		t.Fatalf("sounds = %v", fs.sounds)
	}
	scheduler.tick(3)
	if p.Inventory().GetAmount(batch2aBurningClawsID) != 0 {
		t.Fatal("combined before 4 ticks")
	}
	scheduler.tick(1)
	if p.Inventory().GetAmount(batch2aBurningClawID) != 0 ||
		p.Inventory().GetAmount(batch2aBurningClawsID) != 1 ||
		p.Inventory().ItemAt(4).ID() != batch2aBurningClawsID {
		t.Fatalf("combined: claw=%d claws=%d slot4=%d",
			p.Inventory().GetAmount(batch2aBurningClawID),
			p.Inventory().GetAmount(batch2aBurningClawsID),
			p.Inventory().ItemAt(4).ID())
	}
	if !fs.hasString(batch2aClawCombineText) {
		t.Fatalf("combine box missing: %v", fs.strings)
	}

	// A claw moved meanwhile: nothing is made.
	p2, _ := batch2aTestPlayer("tester2")
	p2.Inventory().SetItem(0, game.NewItem(batch2aBurningClawID, 1))
	p2.Inventory().SetItem(1, game.NewItem(batch2aBurningClawID, 1))
	state.batch2aCombineClaws(&plugins.PluginItemOnItemEvent{
		Player: p2, UsedItemID: batch2aBurningClawID, UsedItemSlot: 0,
		UsedWithItemID: batch2aBurningClawID, UsedWithItemSlot: 1,
	})
	p2.Inventory().SetItem(1, game.NewItem(995, 1))
	scheduler.tick(4)
	if p2.Inventory().GetAmount(batch2aBurningClawsID) != 0 ||
		p2.Inventory().GetAmount(batch2aBurningClawID) != 1 {
		t.Fatal("moved claw still combined")
	}
}

func TestBatch2ABurningClawsSpecial(t *testing.T) {
	state, _, emits := batch2aTestState()
	state.batch2aRegisterClawSpecial()
	special := game.CombatSpecialForItem(batch2aBurningClawsID)
	if special == nil || special.ID != "burning_claws" ||
		special.DrainAmount != 35 || special.Traits == nil ||
		*special.Traits.HitCount != 3 ||
		*special.Traits.AccuracyRollCount != 3 ||
		len(special.Traits.FirstSuccessfulAccuracyDamageRanges) != 3 ||
		len(special.FireSounds) != 2 {
		t.Fatalf("special = %+v", special)
	}
	ranges := special.Traits.FirstSuccessfulAccuracyDamageRanges
	if *ranges[0].MinimumDamageMultiplier != 0.75 ||
		*ranges[0].MaximumDamageMultiplier != 1.75 ||
		ranges[1].HitDamageBonuses[2] != 2 ||
		ranges[2].HitDamageBonuses[2] != -2 {
		t.Fatalf("ranges = %+v", ranges)
	}

	// Start drains 35.
	p, _ := batch2aTestPlayer("tester")
	p.Equipment().SetItem(game.WeaponSlot,
		game.NewItem(batch2aBurningClawsID, 1))
	p.GetCombat().SetSpecialPercentage(100)
	p.GetCombat().SetSpecialActivated(true)
	method := special.Method
	method.Start(&p.Mobile, &p.Mobile)
	if p.GetCombat().SpecialPercentage() != 65 {
		t.Fatalf("special energy = %d, want 65",
			p.GetCombat().SpecialPercentage())
	}

	// Burn rolls: random 0 always burns, per hitsplat.
	if got := state.batch2aClawBurnRolls(0, 3); got != 3 {
		t.Fatalf("burns = %d, want 3", got)
	}
	state.randomFn = func() float64 { return 0.99 }
	if got := state.batch2aClawBurnRolls(2, 3); got != 0 {
		t.Fatalf("burns at 0.99 = %d, want 0", got)
	}
	state.randomFn = func() float64 { return 0.2 }
	if got := state.batch2aClawBurnRolls(0, 1); got != 0 {
		t.Fatal("0.2 should miss the 15% first-roll burn")
	}
	if got := state.batch2aClawBurnRolls(1, 1); got != 1 {
		t.Fatal("0.2 should land the 30% second-roll burn")
	}
	_ = emits
}

func TestBatch2ATeleportSpheres(t *testing.T) {
	state, scheduler, _ := batch2aTestState()
	p, fs := batch2aTestPlayer("tester")
	p.Inventory().SetItem(0, game.NewItem(10972, 1))

	if !state.batch2aBreakSphere(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 10972}, "Dorgesh-kaan sphere") {
		t.Fatal("break not claimed")
	}
	// Consumed on the click with the break line and sound.
	if p.Inventory().GetAmount(10972) != 0 ||
		!fs.has(batch2aSphereMessage) {
		t.Fatalf("sphere=%d msgs=%v",
			p.Inventory().GetAmount(10972), fs.messages)
	}
	if len(fs.sounds) != 1 || fs.sounds[0][0] != batch2aSphereSound ||
		fs.sounds[0][2] != batch2aSphereDelay {
		t.Fatalf("sounds = %v", fs.sounds)
	}
	// Lands on the 11th tick (random 0 picks the first tile).
	scheduler.tick(10)
	if p.Location().X == 2729 {
		t.Fatal("landed before 11 ticks")
	}
	scheduler.tick(1)
	if p.Location() != (game.Location{X: 2729, Y: 5313, Z: 0}) {
		t.Fatalf("landed at %v", p.Location())
	}
	scheduler.tick(1) // the repeated reset; task ends

	// Unknown sphere falls through.
	if state.batch2aBreakSphere(&plugins.PluginItemActionEvent{
		Player: p, ItemID: 10972}, "Nope sphere") {
		t.Fatal("unknown sphere claimed")
	}
	// Landing tiles are the captured ones.
	if len(batch2aSpheres["Dorgesh-kaan sphere"]) != 3 ||
		len(batch2aSpheres["Goblin village sphere"]) != 2 ||
		len(batch2aSpheres["Plain of Mud sphere"]) != 1 {
		t.Fatalf("spheres = %v", batch2aSpheres)
	}
}

// TestBatch2ACacheLeg reads the real rev-242 cache
// (BATCH2_A_CACHE_DIR): the transcribed item ids carry the
// upstream names and options, every inspect name is a real
// item with an Inspect option, and the sequence/spotanim
// gamevals resolve to the transcribed ids.
func TestBatch2ACacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH2_A_CACHE_DIR")
	if dir == "" {
		t.Skip("no cache dir")
	}
	store, err := cache.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{}, store)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]struct {
		name   string
		action string
	}{
		batch2aPotatoID:        {"Rotten potato", "Eat"},
		batch2aTattyNoteID:     {"Tatty note", "Read"},
		batch2aCalcifiedMothID: {"Calcified moth", "Crush"},
		batch2aZurielsStaffID:  {"Zuriel's staff (bh)", "Wield"},
		batch2aBurningClawID:   {"Burning claw", ""},
		batch2aBurningClawsID:  {"Burning claws", "Wield"},
		10972:                  {"Dorgesh-kaan sphere", "Break"},
		11060:                  {"Goblin village sphere", "Break"},
		26577:                  {"Plain of Mud sphere", "Break"},
	} {
		obj := defs.GetItem(id)
		if obj == nil || obj.Name != want.name {
			t.Errorf("item %d = %+v, want %q", id, obj, want.name)
			continue
		}
		if want.action != "" &&
			!strings.Contains(strings.Join(obj.InventoryActions, " "), want.action) {
			t.Errorf("item %d actions = %v, want %q",
				id, obj.InventoryActions, want.action)
		}
	}
	if obj := defs.GetObject(batch2aSkeletonID); obj == nil ||
		obj.Name != "Skeleton" ||
		!strings.Contains(strings.Join(obj.Actions, " "), "Search") {
		t.Errorf("skeleton = %+v", obj)
	}
	for name, want := range map[string]int{
		"human_crafting_bone_claws":    batch2aClawCombineSeq,
		"dorgesh_artifact_spell_human": batch2aSphereSeq,
	} {
		id, ok, err := defs.GetSeqId(name)
		if err != nil || !ok || id != want {
			t.Errorf("seq %s = %d ok=%v err=%v, want %d",
				name, id, ok, err, want)
		}
	}
	id, ok, err := defs.GetSpotanimId("dorgesh_artifact_spell_spot")
	if err != nil || !ok || id != batch2aSphereSpotanim {
		t.Errorf("spotanim = %d ok=%v err=%v, want %d",
			id, ok, err, batch2aSphereSpotanim)
	}
	// Every inspect name exists with an Inspect option.
	found := map[string]bool{}
	for itemID := 0; itemID < defs.GetCounts().Items; itemID++ {
		obj := defs.GetItem(itemID)
		if obj == nil {
			continue
		}
		for _, inspect := range batch2aInspects {
			if obj.Name == inspect.name &&
				strings.Contains(strings.Join(obj.InventoryActions, " "), "Inspect") {
				found[inspect.name] = true
			}
		}
	}
	for _, inspect := range batch2aInspects {
		if !found[inspect.name] {
			t.Errorf("inspect item %q not in cache with Inspect", inspect.name)
		}
	}
}

func TestBatch2ARottenPotatoMenuPagingAndRares(t *testing.T) {
	state, _, _ := batch2aTestState()
	p, _ := batch2aTestPlayer("owner")
	picked := ""
	entries := []batch2aMenuEntry{}
	for _, label := range []string{"a", "b", "c", "d", "e", "f"} {
		label := label
		entries = append(entries, batch2aMenuEntry{
			label:   label,
			handler: func(*game.Player) { picked = label },
		})
	}
	// Six entries page four at a time: More... is option 5,
	// then e/f are options 1/2 of page two.
	state.batch2aMenu(p, "Test", entries, 0)
	current := p.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if len(current.GetOptions()) != 5 ||
		current.GetOptions()[4] != batch2aMore {
		t.Fatalf("page one options = %v", current.GetOptions())
	}
	batch2aPickMenu(t, p, 5)
	current = p.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if len(current.GetOptions()) != 3 {
		t.Fatalf("page two options = %v", current.GetOptions())
	}
	batch2aPickMenu(t, p, 2)
	if picked != "f" {
		t.Fatalf("picked = %q, want f", picked)
	}

	// Rares spawn tiles: the whole 11x11 square but the
	// player's own tile on open ground (no region seam, no
	// objects), all within radius 5.
	tiles := state.batch2aSpawnTiles(p)
	if len(tiles) != 120 {
		t.Fatalf("spawn tiles = %d, want 120", len(tiles))
	}
	for _, tile := range tiles {
		if tile == p.Location() ||
			absBatch2a(tile.X-p.Location().X) > 5 ||
			absBatch2a(tile.Y-p.Location().Y) > 5 {
			t.Fatalf("bad spawn tile %v", tile)
		}
	}
	if len(batch2aRareIDs) != 15 || len(batch2aPartyhatIDs) != 6 {
		t.Fatal("rare/partyhat tables wrong size")
	}
}
