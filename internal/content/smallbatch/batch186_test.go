package smallbatch

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestRisingSunInnRoute(t *testing.T) {
	p, _ := testPlayer()
	p.SetLocation(game.Location{X: 2960, Y: 3373, Z: 0})
	event := &plugins.NpcRouteEvent{
		Player: p, NpcID: emilyNPCID, ClickType: 1,
		Location: game.Location{X: 2954, Y: 3373, Z: 0}, Range: 1,
	}
	routeEmilyTalk(event)
	if event.Range != 2 || !event.IgnoreProjectileClip {
		t.Fatalf("route = range %d clip %v, want 2/true", event.Range, event.IgnoreProjectileClip)
	}
	// Behind the bar already: untouched.
	p.SetLocation(game.Location{X: 2953, Y: 3373, Z: 0})
	event.Range, event.IgnoreProjectileClip = 1, false
	routeEmilyTalk(event)
	if event.Range != 1 || event.IgnoreProjectileClip {
		t.Fatal("route widened from behind the bar")
	}
	// Other NPC / click type: untouched.
	p.SetLocation(game.Location{X: 2960, Y: 3373, Z: 0})
	event.NpcID = 1
	routeEmilyTalk(event)
	if event.Range != 1 {
		t.Fatal("route widened for another NPC")
	}
}

func TestSkullPrevention(t *testing.T) {
	game.SetCombatWildernessSource(func(game.Location) (bool, bool) { return true, false })
	t.Cleanup(func() { game.SetCombatWildernessSource(nil) })
	attacker, fs := testPlayer()
	target, _ := testPlayer()
	attacker.GetCombat()
	target.GetCombat()
	event := &plugins.CanAttackEvent{
		Attacker: &attacker.Mobile, Target: &target.Mobile,
		Method: game.MeleeMethod,
	}
	// Setting off: no opinion.
	blockSkullAttack(event)
	if event.Allow != nil {
		t.Fatal("blocked with setting off")
	}
	fs.varbits[skullPreventionVarbit] = 1
	blockSkullAttack(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("skulling attack not refused")
	}
	if !strings.Contains(event.Message, "getting skulled") {
		t.Fatalf("no refusal message: %q", event.Message)
	}
	// Secondary check (no method): refused; the line rides
	// event.Message and the core never speaks it here.
	fs.messages = nil
	event.Allow, event.Method, event.Message = nil, nil, ""
	blockSkullAttack(event)
	if event.Allow == nil || *event.Allow || len(fs.messages) != 0 {
		t.Fatal("secondary check not silent refusal")
	}
}

func TestBountyHunterWeapons(t *testing.T) {
	attacker, _ := testPlayer()
	target, _ := testPlayer()
	attacker.GetCombat()
	target.GetCombat()
	event := &plugins.CanAttackEvent{
		Attacker: &attacker.Mobile, Target: &target.Mobile,
		Method: game.MeleeMethod,
	}
	restrictBountyHunterWeapon(event)
	if event.Allow != nil {
		t.Fatal("ordinary weapon restricted")
	}
	wear(attacker, game.WeaponSlot, 27853)
	restrictBountyHunterWeapon(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("BH weapon not refused outside permitted areas")
	}
	if !strings.Contains(event.Message, "permitted PvP minigames") {
		t.Fatalf("no refusal message: %q", event.Message)
	}
}

func TestChargeFadeDelayAndKey(t *testing.T) {
	if got := chargeFadeDelay(700, 0); got != 700 {
		t.Fatalf("delay = %d, want 700", got)
	}
	if got := chargeFadeDelay(10, 25); got != 1 {
		t.Fatalf("past delay = %d, want 1", got)
	}
	p, _ := testPlayer()
	key := chargeKeyOf(p)
	if chargeKeyOf(p) != key {
		t.Fatal("charge key not stable per player")
	}
	if dropChargeKey(p) != key || dropChargeKey(p) != nil {
		t.Fatal("charge key drop wrong")
	}
}

func TestTrainingSkeletonPost(t *testing.T) {
	post := game.Location{X: 3109, Y: 3518, Z: 0}
	if !isTrainingSkeletonAtPost(82, post, game.Location{}) {
		t.Fatal("post not recognised")
	}
	if !isTrainingSkeletonAtPost(82, game.Location{X: 3110, Y: 3518}, game.Location{X: 3109, Y: 3517}) {
		t.Fatal("spawn fallback not recognised")
	}
	if isTrainingSkeletonAtPost(82, game.Location{X: 3200, Y: 3200}, game.Location{X: 3200, Y: 3200}) {
		t.Fatal("elsewhere recognised as post")
	}
	if isTrainingSkeletonAtPost(83, post, post) {
		t.Fatal("other skeleton recognised")
	}
	npc := game.NewNPC(82, post)
	npc.Spawn = post
	trainingSkeletonDeath(&plugins.NpcDeathEvent{NPC: npc, NpcID: 82, Location: post})
	// No spawner installed in tests; the skip marker is the
	// observable half (BeginRespawn reads it).
	if !npc.SkipDefaultRespawn() {
		t.Fatal("default respawn not skipped")
	}
}

func TestLeafyPalmTreeCooldown(t *testing.T) {
	p, fs := testPlayer()
	tree := game.NewGameObject(2975, game.Location{X: 2800, Y: 3000, Z: 0}, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{Player: p, Object: tree, ObjectID: 2975}
	if !shakePalmTree(event) {
		t.Fatal("shake unhandled")
	}
	if !fs.has("bamboo") || !fs.has("palm leaf appears") {
		t.Fatalf("shake messages = %v", fs.messages)
	}
	fs.messages = nil
	if !shakePalmTree(event) || len(fs.messages) != 0 {
		t.Fatal("cooldown shake not silent")
	}
	palmUsed.Lock()
	delete(palmUsed.byTile, treeKey(tree.Location()))
	palmUsed.Unlock()
}

func TestSandPitFill(t *testing.T) {
	p, fs := testPlayer()
	p.Inventory().SetItem(0, game.NewItem(bucketID, 1))
	if !fillSandBucket(p, 0, 1234, p.Location()) {
		t.Fatal("fill refused")
	}
	if got := p.Inventory().ItemAt(0).ID(); got != bucketOfSandID {
		t.Fatalf("slot item = %d, want bucket of sand", got)
	}
	if !fs.has("fill the bucket with sand") {
		t.Fatalf("no fill message: %v", fs.messages)
	}
	if fillSandBucket(p, 0, 1234, p.Location()) {
		t.Fatal("refilled a full bucket")
	}
	if sandPitIsChartLandmark(1234) {
		t.Fatal("chart landmark without cache")
	}
}

func TestSpadeDig(t *testing.T) {
	p, fs := testPlayer()
	event := &plugins.PluginItemActionEvent{Player: p, ItemID: 952, Option: "Dig"}
	if spadeDig(event) {
		t.Fatal("dig claimed the click; content digs must still run")
	}
	if !spadeDigFoundNothing(event) || !fs.has("Nothing interesting") {
		t.Fatalf("fallback message missing: %v", fs.messages)
	}
	fs.messages = nil
	if !largeSpadeDig(event) || !fs.has("cannot angle it") {
		t.Fatalf("large spade refusal missing: %v", fs.messages)
	}
}

func TestAttackDummies(t *testing.T) {
	p, fs := testPlayer()
	p.Skills().SetMaxLevel(game.SkillAttack, 1)
	dummy := game.NewGameObject(1764, game.Location{X: 3222, Y: 3298, Z: 0}, 10, 0, nil)
	event := &plugins.ObjectInteractionEvent{Player: p, Object: dummy, ObjectID: 1764}
	before := p.Skills().Experience(game.SkillAttack)
	if !hitDummy(event) {
		t.Fatal("dummy hit unhandled")
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got != 5 {
		t.Fatalf("dummy XP = %d, want 5", got)
	}
	if !fs.has("You hit the dummy.") {
		t.Fatalf("no hit message: %v", fs.messages)
	}
	// Same tick again: one hit per two ticks.
	if !hitDummy(event) {
		t.Fatal("second hit unhandled")
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got != 5 {
		t.Fatalf("dummy XP after repeat = %d, want 5", got)
	}
	dummyLastHit.Lock()
	delete(dummyLastHit.byPlayer, p)
	dummyLastHit.Unlock()
	// Past level 7: learned message, no XP.
	p.Skills().SetMaxLevel(game.SkillAttack, 8)
	if !hitDummy(event) || !fs.has("nothing more you can learn") {
		t.Fatalf("learned message missing: %v", fs.messages)
	}
	if got := p.Skills().Experience(game.SkillAttack) - before; got != 5 {
		t.Fatalf("dummy XP past level 7 = %d, want 5", got)
	}
	dummyLastHit.Lock()
	delete(dummyLastHit.byPlayer, p)
	dummyLastHit.Unlock()
	// Unknown dummy id falls through.
	other := game.NewGameObject(9999, dummy.Location(), 10, 0, nil)
	if hitDummy(&plugins.ObjectInteractionEvent{Player: p, Object: other, ObjectID: 9999}) {
		t.Fatal("unknown dummy claimed")
	}
}

func TestZombiePiratesTablePick(t *testing.T) {
	p, _ := testPlayer()
	regular := &npcdrops.Table{ID: "zombie_pirate_2"}
	diary := &npcdrops.Table{ID: "zombie_pirate"}
	event := &npcdrops.TableEvent{
		Killer: p, NpcID: 13489, Tables: []*npcdrops.Table{regular, diary},
	}
	// No diary answerer registered in this package test:
	// the regular table stands.
	chooseZombiePirateTable(event)
	if event.Table != nil {
		t.Fatal("diary table picked without diary")
	}
	event.NpcID = 9999
	chooseZombiePirateTable(event)
	if event.Table != nil {
		t.Fatal("table picked for another NPC")
	}
}

func TestAncientRingsGate(t *testing.T) {
	p, fs := testPlayer()
	event := &plugins.CanEquipEvent{Player: p, Item: game.NewItem(25485, 1)}
	canWearAncientRing(event)
	if event.Allow == nil || *event.Allow {
		t.Fatal("ultor ring wearable without the kill")
	}
	if !fs.has("slips off") {
		t.Fatalf("no slips-off message: %v", fs.messages)
	}
	other := &plugins.CanEquipEvent{Player: p, Item: game.NewItem(995, 1)}
	canWearAncientRing(other)
	if other.Allow != nil {
		t.Fatal("ordinary item gated")
	}
}

func TestRingOfRecoilOptions(t *testing.T) {
	p, fs := testPlayer()
	p.SetAttribute(game.RecoilDamageAttribute, 15)
	event := &plugins.PluginItemActionEvent{
		Player: p, ItemID: ringOfRecoilID, Slot: 0,
		InterfaceID: game.InventoryInterfaceID,
	}
	if !checkRecoilRing(event) || !fs.has("25 more points") {
		t.Fatalf("check message = %v", fs.messages)
	}
	// Worn Break falls through.
	worn := &plugins.PluginItemActionEvent{
		Player: p, ItemID: ringOfRecoilID,
		InterfaceID: game.EquipmentInventoryInterfaceID,
	}
	if askBreakRecoilRing(worn) {
		t.Fatal("worn break claimed")
	}
	// Full ring: refused with the statement (dialogue send
	// is observable only through the claim here).
	p.SetAttribute(game.RecoilDamageAttribute, 0)
	if !askBreakRecoilRing(event) {
		t.Fatal("full-ring break unhandled")
	}
	// Breaking a used ring resets the count.
	p.SetAttribute(game.RecoilDamageAttribute, 15)
	p.Inventory().SetItem(0, game.NewItem(ringOfRecoilID, 1))
	breakRecoilRing(p, 0)
	if p.Inventory().Contains(ringOfRecoilID) {
		t.Fatal("ring not shattered")
	}
	if got := recoilDamageLeft(p); got != recoilRingCharge {
		t.Fatalf("damage left after break = %d, want 40", got)
	}
}

func TestBaraekFurSale(t *testing.T) {
	p, _ := testPlayer()
	pages := []plugins.NpcDialoguePage{{Page: "Baraek"}}
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: baraekNPCID, Pages: pages},
		Text:               "If the player has 20 coins:",
	}
	if answer := baraekDialogueCondition(cond); answer == nil || *answer {
		t.Fatal("20-coin condition true with no coins")
	}
	p.Inventory().SetItem(0, game.NewItem(coinsID, 25))
	if answer := baraekDialogueCondition(cond); answer == nil || !*answer {
		t.Fatal("20-coin condition false with 25 coins")
	}
	cond.Text = "Unrelated prose"
	if baraekDialogueCondition(cond) != nil {
		t.Fatal("unrelated condition answered")
	}
	action := &game.NpcDialogueActionEvent{
		Player: p, NPCID: baraekNPCID, Kind: "message", StepID: "pIACpD",
		Pages: []game.TranscriptPageRef{{Page: "Baraek"}},
	}
	baraekSellFur(action)
	if !action.Handled || action.Box == nil || len(action.Box.Items) != 1 {
		t.Fatal("fur sale not handled as item box")
	}
	if got := p.Inventory().GetAmount(coinsID); got != 5 {
		t.Fatalf("coins after sale = %d, want 5", got)
	}
	if !p.Inventory().Contains(bearFurID) {
		t.Fatal("no fur given")
	}
	// Short of coins: statement refusal, nothing taken.
	action2 := &game.NpcDialogueActionEvent{
		Player: p, NPCID: baraekNPCID, Kind: "message", StepID: "CYQA8Q",
		Pages: []game.TranscriptPageRef{{Page: "Baraek"}},
	}
	baraekSellFur(action2)
	if !action2.Handled || action2.Box == nil || !action2.Box.Statement {
		t.Fatal("short-coins sale not refused as statement")
	}
	if got := p.Inventory().GetAmount(coinsID); got != 5 {
		t.Fatalf("coins taken on refusal: %d", got)
	}
}

func TestMartinThwaitGate(t *testing.T) {
	p, _ := testPlayer()
	p.Skills().SetMaxLevel(game.SkillThieving, 49)
	p.Skills().SetMaxLevel(game.SkillAgility, 99)
	if martinThwaitAccess(p) {
		t.Fatal("49 thieving admitted")
	}
	p.Skills().SetMaxLevel(game.SkillThieving, 50)
	p.Skills().SetMaxLevel(game.SkillAgility, 49)
	if martinThwaitAccess(p) {
		t.Fatal("50/49 admitted")
	}
	p.Skills().SetMaxLevel(game.SkillAgility, 50)
	if !martinThwaitAccess(p) {
		t.Fatal("50/50 refused")
	}
	p.Skills().SetMaxLevel(game.SkillThieving, 99)
	p.Skills().SetMaxLevel(game.SkillAgility, 1)
	if !martinThwaitAccess(p) {
		t.Fatal("99 thieving refused")
	}
	cond := &plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: martinThwaitNPCID},
		Text:               "If the player is over level 50 Thieving and Agility:",
	}
	if answer := martinThwaitCondition(cond); answer == nil || !*answer {
		t.Fatal("access condition not answered true")
	}
	cond.Text = "Something else entirely"
	if martinThwaitCondition(cond) != nil {
		t.Fatal("unrelated condition answered")
	}
}

func TestRingOfLifeSaveAndPhoenixAsk(t *testing.T) {
	p, fs := testPlayer()
	p.GetCombat()
	setHP(p, 99, 50)
	wear(p, game.RingSlot, ringOfLifeID)
	// Hit leaving 5 HP (<= 99/10): ring saves and breaks.
	// No teleport submitter in tests, so the destination
	// move itself is not observable; ring + message are.
	if got := ringOfLifeIncomingDamage(&p.Mobile, nil, 45); got != nil {
		t.Fatal("incoming damage modifier changed damage")
	}
	if wornID(p, game.RingSlot) != -1 {
		t.Fatal("ring of life not destroyed on save")
	}
	if !fs.has("ring of life saves you") {
		t.Fatalf("no save message: %v", fs.messages)
	}
	ringOfLifeSaving.Lock()
	delete(ringOfLifeSaving.byPlayer, p)
	ringOfLifeSaving.Unlock()
	// Hit leaving 20 HP: above 10%, nothing.
	wear(p, game.RingSlot, ringOfLifeID)
	ringOfLifeIncomingDamage(&p.Mobile, nil, 30)
	if wornID(p, game.RingSlot) != ringOfLifeID {
		t.Fatal("ring fired above 10% Hitpoints")
	}
	// Lethal hit: remaining <= 0, ring does not save.
	ringOfLifeIncomingDamage(&p.Mobile, nil, 50)
	if wornID(p, game.RingSlot) != ringOfLifeID {
		t.Fatal("ring fired on a lethal hit")
	}
	// Phoenix necklace about to heal goes first: the
	// will-trigger answerer is registered on the hub in
	// production; here the handler is wired by hand through
	// the package instance is not available, so exercise
	// the answerer shape directly.
	setHP(p, 99, 50)
	wear(p, game.AmuletSlot, 11090)
	request := map[string]any{"player": p, "remaining": 5, "active": false}
	phoenixWillTrigger(request)
	if request["active"] != true {
		t.Fatal("phoenix will-trigger not active at 5 HP remaining")
	}
}

func TestRingOfLifeToggleRespawnGate(t *testing.T) {
	p, fs := testPlayer()
	event := &plugins.PluginItemActionEvent{Player: p, ItemID: ringOfLifeID}
	if !toggleRingOfLifeRespawn(event) {
		t.Fatal("toggle unhandled")
	}
	if !fs.has("medium Ardougne Diary") {
		t.Fatalf("diary refusal missing: %v", fs.messages)
	}
	setRingOfLifeArdougne(p, true)
	if p.GetAttribute(ringOfLifeArdougneAtt) != true || !fs.has("changed to Ardougne") {
		t.Fatalf("ardougne set wrong: %v", fs.messages)
	}
	setRingOfLifeArdougne(p, true)
	if !fs.has("left as Ardougne") {
		t.Fatalf("ardougne keep wrong: %v", fs.messages)
	}
}

func TestRockCakePendingDamage(t *testing.T) {
	p, _ := testPlayer()
	p.GetCombat()
	setHP(p, 99, 3)
	// Queue 1 pending damage: after-pending is 2, so Eat
	// must not hurt again (upstream > 2 gate).
	p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
		game.NewHitDamage(1, game.HitMaskRed),
	})
	if got := p.HitpointsAfterPendingDamage(); got != 2 {
		t.Fatalf("after-pending = %d, want 2", got)
	}
	if !eatRockCake(&plugins.PluginItemActionEvent{Player: p, ItemID: rockCakeCoolID}) {
		t.Fatal("eat unhandled")
	}
	if got := p.HitpointsAfterPendingDamage(); got != 2 {
		t.Fatalf("eat queued more damage: after-pending = %d, want 2", got)
	}
	// Guzzle at after-pending 2: damage min(0+1, 1) = 1.
	if !guzzleRockCake(&plugins.PluginItemActionEvent{Player: p, ItemID: rockCakeCoolID}) {
		t.Fatal("guzzle unhandled")
	}
	if got := p.HitpointsAfterPendingDamage(); got != 1 {
		t.Fatalf("guzzle after-pending = %d, want 1", got)
	}
	// Guzzle again at 1: 0 damage, never the last Hitpoint.
	if !guzzleRockCake(&plugins.PluginItemActionEvent{Player: p, ItemID: rockCakeCoolID}) {
		t.Fatal("second guzzle unhandled")
	}
	if got := p.HitpointsAfterPendingDamage(); got != 1 {
		t.Fatalf("second guzzle took the last Hitpoint: %d", got)
	}
}
