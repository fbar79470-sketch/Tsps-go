package toxicblowpipe

import (
	"encoding/json"
	"strings"
	"testing"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 77 ToxicBlowpipe tests, grounded in
// ToxicBlowpipe.plugin.js.

type fakeSession struct {
	game.SessionPort
	chatboxID int
	messages  []string
	varbits   map[int]int
	scripts   []int
}

func (s *fakeSession) SendGameMessage(message string)      { s.messages = append(s.messages, message) }
func (s *fakeSession) SendDestination(int, int)            {}
func (s *fakeSession) SendVarp(int, int)                   {}
func (s *fakeSession) SendVarbit(int, int)                 {}
func (s *fakeSession) SendTabInterface(int, int)           {}
func (s *fakeSession) SendPacket([]byte)                   {}
func (s *fakeSession) SendRunEnergy(int, bool, int, int)   {}
func (s *fakeSession) SendInterfaceDisplayState(int, bool) {}
func (s *fakeSession) SendJingle(int, int)                 {}
func (s *fakeSession) SendTypedGameMessage(int, string, string) {
}
func (s *fakeSession) SendSoundEffect(int, int, int, int) {}
func (s *fakeSession) SendAreaSound(int, int, int, int, int, int, int, int) {
}
func (s *fakeSession) SendChatboxInterface(groupID int, unclamp bool) { s.chatboxID = groupID }
func (s *fakeSession) SendNpcHeadOnInterface(int, int)                {}
func (s *fakeSession) SendPlayerHeadOnInterface(int)                  {}
func (s *fakeSession) SendInterfaceAnimation(int, int)                {}
func (s *fakeSession) SendString(string, int)                         {}
func (s *fakeSession) SendClientScript(id int, args ...game.ClientScriptArg) {
	s.scripts = append(s.scripts, id)
}
func (s *fakeSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (s *fakeSession) SendItemOnInterfaces(int, int, int)         {}
func (s *fakeSession) SendInterfaceScript(int)                    {}
func (s *fakeSession) SendInterfaceRemoval()                      { s.chatboxID = -1 }
func (s *fakeSession) IsChatboxInterface(groupID int) bool        { return groupID == s.chatboxID }
func (s *fakeSession) WithChatboxOwner(owner any, present func()) { present() }
func (s *fakeSession) GetVarbit(id int) int                       { return s.varbits[id] }

func (s *fakeSession) lastMessage() string {
	if len(s.messages) == 0 {
		return ""
	}
	return s.messages[len(s.messages)-1]
}

type testDefs struct{}

func (testDefs) IsStackable(id int) bool {
	switch id {
	case 12934, 806, 807, 808, 809, 810, 811, 3093, 25849, 11230:
		return true
	}
	return false
}
func (testDefs) IsNoted(int) bool          { return false }
func (testDefs) WeightGrams(int) int       { return 0 }
func (testDefs) EquipmentSlot(int) int     { return -1 }
func (testDefs) IsDoubleHanded(int) bool   { return false }
func (testDefs) Requirements(int) []int    { return nil }
func (testDefs) CombatRequirement(int) int { return 0 }
func (testDefs) IsTradeable(int) bool      { return true }
func (testDefs) IsSellable(int) bool       { return true }
func (testDefs) IsDropable(int) bool       { return true }
func (testDefs) UnNote(id int) int         { return id }
func (testDefs) PlaceholderID(int) int     { return -1 }
func (testDefs) ItemName(id int) string {
	switch id {
	case 807:
		return "Iron dart"
	case 11230:
		return "Dragon dart"
	case 11231:
		return "Dragon dart(p++)"
	case 12934:
		return "Zulrah's scales"
	case 12926, 12924:
		return "Toxic blowpipe"
	case 30374, 30373:
		return "Drygore blowpipe"
	case 21000:
		return "Serpentine helm"
	}
	return ""
}
func (testDefs) ItemBonuses(id int) []float64 {
	bonuses := make([]float64, 14)
	if id == 12926 {
		bonuses[4] = 30
		bonuses[11] = 20
	}
	return bonuses
}

func newPlayer(t *testing.T) (*game.Player, *fakeSession) {
	t.Helper()
	p := game.NewPlayer("bp", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	session := &fakeSession{chatboxID: -1, varbits: map[int]int{}}
	p.Session = session
	p.SetItemDefinitions(testDefs{})
	p.GetCombat()
	return p, session
}

func pipeItem(id, scales, dartID, dartAmount int) game.Item {
	item := game.NewItem(id, 1)
	writeState(&item, state{Scales: scales, DartID: dartID, DartAmount: dartAmount})
	return item
}

func TestSanitizeAndIDSwap(t *testing.T) {
	// Over-cap and invalid dart sanitize down.
	item := game.NewItem(12924, 1)
	raw, _ := json.Marshal(map[string]any{"scales": 99999, "dartId": 999, "dartAmount": 50})
	item.SetMetaValue(metaKey, raw)
	st := readState(item)
	if st.Scales != maxScales || st.DartID != -1 || st.DartAmount != 0 {
		t.Errorf("sanitized = %+v, want scales capped, dart dropped", st)
	}
	// Scales alone charge a toxic pipe; emptying swaps back
	// and deletes meta.
	charged := pipeItem(12924, 100, -1, 0)
	if charged.ID() != 12926 {
		t.Errorf("scales-only pipe id = %d, want 12926", charged.ID())
	}
	emptied := pipeItem(12926, 0, -1, 0)
	if emptied.ID() != 12924 {
		t.Errorf("emptied pipe id = %d, want 12924", emptied.ID())
	}
	if _, ok := emptied.GetMetaValue(metaKey); ok {
		t.Error("emptied pipe kept meta, want deleted")
	}
	// Darts alone charge a drygore.
	dry := pipeItem(30373, 0, 807, 10)
	if dry.ID() != 30374 {
		t.Errorf("drygore id = %d, want 30374", dry.ID())
	}
}

func useOn(p *game.Player, usedSlot, withSlot int) *plugins.PluginItemOnItemEvent {
	used := p.Inventory().ItemAt(usedSlot)
	with := p.Inventory().ItemAt(withSlot)
	event := &plugins.PluginItemOnItemEvent{
		Player: p, UsedItem: used, UsedItemID: used.ID(), UsedItemSlot: usedSlot,
		UsedWithItem: with, UsedWithItemID: with.ID(), UsedWithItemSlot: withSlot,
	}
	itemOnItem(event)
	return event
}

func TestChargeScalesAndDarts(t *testing.T) {
	p, session := newPlayer(t)
	inv := p.Inventory()
	inv.SetItem(0, game.NewItem(12924, 1))
	inv.SetItem(1, game.NewItem(12934, 500))
	inv.SetItem(2, game.NewItem(807, 100))

	event := useOn(p, 1, 0) // scales on pipe
	if !event.Handled {
		t.Fatal("scales charge not handled")
	}
	pipe := inv.ItemAt(0)
	if pipe.ID() != 12926 || readState(pipe).Scales != 500 {
		t.Errorf("pipe = %d %+v, want charged with 500 scales", pipe.ID(), readState(pipe))
	}
	if inv.ItemAt(1).IsValid() {
		t.Error("scales stack not consumed")
	}
	if !strings.Contains(session.lastMessage(), "Scales: <col=007f00>500 (3.1%)</col>.") {
		t.Errorf("check line = %q", session.lastMessage())
	}

	useOn(p, 2, 0) // darts on pipe
	pipe = inv.ItemAt(0)
	st := readState(pipe)
	if st.DartID != 807 || st.DartAmount != 100 || st.Scales != 500 {
		t.Errorf("state = %+v, want 100 iron darts + 500 scales", st)
	}
	if !strings.Contains(session.lastMessage(), "Darts: <col=007f00>Iron dart x 100</col>.") {
		t.Errorf("check line = %q", session.lastMessage())
	}

	// Swap darts: old darts return, scales stay.
	inv.SetItem(2, game.NewItem(11230, 10))
	useOn(p, 2, 0)
	pipe = inv.ItemAt(0)
	st = readState(pipe)
	if st.DartID != 11230 || st.DartAmount != 10 || st.Scales != 500 {
		t.Errorf("after swap state = %+v, want 10 dragon darts + 500 scales", st)
	}
	found := false
	for _, held := range inv.Items() {
		if held.ID() == 807 && held.Amount() == 100 {
			found = true
		}
	}
	if !found {
		t.Error("swapped-out iron darts not returned")
	}
}

func TestChargeCapsAndRefusals(t *testing.T) {
	p, session := newPlayer(t)
	inv := p.Inventory()
	inv.SetItem(0, pipeItem(12926, maxScales, 807, maxDarts))
	inv.SetItem(1, game.NewItem(12934, 10))
	inv.SetItem(2, game.NewItem(807, 10))
	useOn(p, 1, 0)
	if session.lastMessage() != "Your blowpipe cannot hold any more scales." {
		t.Errorf("message = %q, want scales cap", session.lastMessage())
	}
	useOn(p, 2, 0)
	if session.lastMessage() != "Your blowpipe cannot hold any more darts." {
		t.Errorf("message = %q, want darts cap", session.lastMessage())
	}
	// Preset scales refused.
	preset := game.NewItem(12934, 10)
	preset.SetMetaValue(game.ItemPresetMeta, json.RawMessage("true"))
	inv.SetItem(1, preset)
	inv.SetItem(0, game.NewItem(12924, 1))
	useOn(p, 1, 0)
	if session.lastMessage() != presetText {
		t.Errorf("message = %q, want preset refusal", session.lastMessage())
	}
	// Drygore rejects poisoned darts.
	inv.SetItem(0, game.NewItem(30373, 1))
	inv.SetItem(2, game.NewItem(11231, 10))
	useOn(p, 2, 0)
	if session.lastMessage() != poisonText {
		t.Errorf("message = %q, want poisoned-dart refusal", session.lastMessage())
	}
}

func action(p *game.Player, slot int, option string) bool {
	item := p.Inventory().ItemAt(slot)
	event := &plugins.PluginItemActionEvent{
		Player: p, ItemID: item.ID(), Slot: slot, Option: option,
	}
	switch option {
	case "Check":
		return checkAction(event)
	case "Unload":
		return unloadAction(event)
	case "Uncharge":
		return unchargeAction(event)
	case "Dismantle":
		return dismantleAction(event)
	}
	return false
}

func confirm(p *game.Player, act int) bool {
	return confirmPrompt(&plugins.InterfaceActionClickEvent{
		Player: p, ButtonID: confirmBtn, Action: act,
	})
}

func TestUnloadUnchargeConfirm(t *testing.T) {
	p, session := newPlayer(t)
	inv := p.Inventory()
	inv.SetItem(0, pipeItem(12926, 794, 807, 1687))

	// Check line exact form.
	action(p, 0, "Check")
	want := "Darts: <col=007f00>Iron dart x 1,687</col>. Scales: <col=007f00>794 (4.8%)</col>."
	if session.lastMessage() != want {
		t.Errorf("check = %q, want %q", session.lastMessage(), want)
	}

	// Unload: confirm opens (584 + script 814), No keeps.
	action(p, 0, "Unload")
	if session.chatboxID != confirmGrp {
		t.Fatalf("chatbox = %d, want 584", session.chatboxID)
	}
	if len(session.scripts) == 0 || session.scripts[len(session.scripts)-1] != confirmScr {
		t.Errorf("scripts = %v, want 814", session.scripts)
	}
	if !confirm(p, 0) {
		t.Fatal("No not claimed")
	}
	if readState(inv.ItemAt(0)).DartAmount != 1687 {
		t.Error("No unloaded the darts")
	}

	// Unload Yes: darts back, scales stay, pipe stays charged.
	action(p, 0, "Unload")
	if !confirm(p, 1) {
		t.Fatal("Yes not claimed")
	}
	pipe := inv.ItemAt(0)
	st := readState(pipe)
	if st.DartAmount != 0 || st.Scales != 794 || pipe.ID() != 12926 {
		t.Errorf("after unload = %d %+v, want scales-only charged", pipe.ID(), st)
	}
	found := false
	for _, held := range inv.Items() {
		if held.ID() == 807 && held.Amount() == 1687 {
			found = true
		}
	}
	if !found {
		t.Error("unloaded darts not returned")
	}

	// Uncharge Yes: everything back, empty pipe.
	action(p, 0, "Uncharge")
	confirm(p, 1)
	pipe = inv.ItemAt(0)
	if pipe.ID() != 12924 || readState(pipe).Scales != 0 {
		t.Errorf("after uncharge = %d %+v, want empty", pipe.ID(), readState(pipe))
	}
	found = false
	for _, held := range inv.Items() {
		if held.ID() == 12934 && held.Amount() == 794 {
			found = true
		}
	}
	if !found {
		t.Error("uncharged scales not returned")
	}
}

func TestUnloadNoSpace(t *testing.T) {
	p, session := newPlayer(t)
	inv := p.Inventory()
	inv.SetItem(0, pipeItem(12926, 100, 807, 50))
	for slot := 1; slot < inv.Capacity(); slot++ {
		inv.SetItem(slot, game.NewItem(4151, 1))
	}
	action(p, 0, "Unload")
	if session.lastMessage() != noSpace {
		t.Errorf("message = %q, want no-space", session.lastMessage())
	}
	if session.chatboxID == confirmGrp {
		t.Error("confirm opened despite no space")
	}
}

func TestDismantle(t *testing.T) {
	p, _ := newPlayer(t)
	inv := p.Inventory()
	inv.SetItem(0, game.NewItem(12924, 1))
	if !action(p, 0, "Dismantle") {
		t.Fatal("dismantle not claimed")
	}
	if got := inv.ItemAt(0); got.ID() != 12934 || got.Amount() != 20000 {
		t.Errorf("slot 0 = %d x %d, want 20000 scales", got.ID(), got.Amount())
	}
}

func TestFillCharges(t *testing.T) {
	item := game.NewItem(30373, 1)
	payload := map[string]any{"item": &item, "handled": false}
	fillCharges(payload)
	st := readState(item)
	if payload["handled"] != true || item.ID() != 30374 || st.Scales != 0 ||
		st.DartID != 11230 || st.DartAmount != maxDarts {
		t.Errorf("drygore fill = %d %+v handled=%v", item.ID(), st, payload["handled"])
	}
}

func TestPickupDartsAndScales(t *testing.T) {
	p, session := newPlayer(t)
	session.varbits[ammoVarbit] = 1
	inv := p.Inventory()
	inv.SetItem(0, pipeItem(12926, 100, 807, 50))

	ground := &game.ItemOnGround{ItemID: 807, Amount: 25}
	event := &plugins.GroundItemPickupEvent{Player: p, GroundItem: ground, GroundItemID: 807}
	pickupIntoBlowpipe(event)
	if !event.Handled {
		t.Fatal("dart pickup not handled")
	}
	if got := readState(inv.ItemAt(0)).DartAmount; got != 75 {
		t.Errorf("darts = %d, want 75", got)
	}
	if !ground.PendingRemoval {
		t.Error("ground stack not deregistered/marked")
	}

	// Scales into the only scale user.
	ground = &game.ItemOnGround{ItemID: 12934, Amount: 40}
	event = &plugins.GroundItemPickupEvent{Player: p, GroundItem: ground, GroundItemID: 12934}
	pickupIntoBlowpipe(event)
	if got := readState(inv.ItemAt(0)).Scales; got != 140 {
		t.Errorf("scales = %d, want 140", got)
	}

	// A second scale user blocks the scales route.
	inv.SetItem(1, game.NewItem(21000, 1))
	ground = &game.ItemOnGround{ItemID: 12934, Amount: 40}
	event = &plugins.GroundItemPickupEvent{Player: p, GroundItem: ground, GroundItemID: 12934}
	pickupIntoBlowpipe(event)
	if event.Handled {
		t.Error("scales pickup handled with two scale users")
	}

	// Setting off: darts stay on the ground.
	session.varbits[ammoVarbit] = 0
	ground = &game.ItemOnGround{ItemID: 807, Amount: 5}
	event = &plugins.GroundItemPickupEvent{Player: p, GroundItem: ground, GroundItemID: 807}
	pickupIntoBlowpipe(event)
	if event.Handled {
		t.Error("dart pickup handled with setting off")
	}
}

func wearPipe(p *game.Player, item game.Item) {
	p.Equipment().SetItem(game.WeaponSlot, item)
}

func TestMethodSpeedAndReady(t *testing.T) {
	p, session := newPlayer(t)
	target := game.NewPlayer("target", game.Location{X: 3203, Y: 3200, Z: 0})
	target.SetRegistered(true)
	target.Session = &fakeSession{chatboxID: -1, varbits: map[int]int{}}
	target.GetCombat()
	game.RegisterRangedDataResolver(game.ResolveRangedData)
	game.RegisterRangedAmmunitionData()
	game.RegisterCombatMethodResolver(methodResolver)
	wearPipe(p, pipeItem(12926, 100, 807, 50))
	p.GetCombat().SetTarget(&target.Mobile)
	if got := ordinaryMethod.AttackSpeed(&p.Mobile); got != 4 {
		t.Errorf("PvP speed = %d, want 4", got)
	}
	npc := game.NewNPC(1, game.Location{X: 3203, Y: 3200, Z: 0})
	npc.SetRegistered(true)
	npc.GetCombat()
	p.GetCombat().SetTarget(&npc.Mobile)
	if got := ordinaryMethod.AttackSpeed(&p.Mobile); got != 3 {
		t.Errorf("PvM speed = %d, want 3", got)
	}
	if !ordinaryMethod.CanAttack(&p.Mobile, &npc.Mobile) {
		t.Error("ready pipe cannot attack")
	}
	// No scales: refusal + reset.
	wearPipe(p, pipeItem(12926, 0, 807, 50))
	if ordinaryMethod.CanAttack(&p.Mobile, &npc.Mobile) {
		t.Error("scaleless toxic pipe can attack")
	}
	if !strings.Contains(session.lastMessage(), "recharge your Toxic blowpipe") {
		t.Errorf("message = %q", session.lastMessage())
	}
	// Drygore needs no scales.
	wearPipe(p, pipeItem(30374, 0, 807, 50))
	if !ordinaryMethod.CanAttack(&p.Mobile, &npc.Mobile) {
		t.Error("drygore with darts cannot attack")
	}
}

func TestSpendAndRunOut(t *testing.T) {
	p, session := newPlayer(t)
	old := rollRandom
	defer func() { rollRandom = old }()
	// Ava never recovers (99), scale always spends (2 != 0).
	rollRandom = func(n int) int {
		if n == 99 {
			return 99
		}
		return 2
	}
	wearPipe(p, pipeItem(12926, 1, 807, 1))
	pendingSpend[p] = armedShot{itemID: 12926, meta: metaFingerprint(p.Equipment().GetWeapon())}
	spendArmedShot(p)
	item := p.Equipment().GetWeapon()
	st := readState(item)
	if st.DartAmount != 0 || st.Scales != 0 || item.ID() != 12924 {
		t.Errorf("after spend = %d %+v, want empty", item.ID(), st)
	}
	joined := strings.Join(session.messages, "|")
	if !strings.Contains(joined, "has run out of darts!") || !strings.Contains(joined, "has run out of scales!") {
		t.Errorf("messages = %q, want both run-out lines", joined)
	}
}

func TestBonusProvider(t *testing.T) {
	p, _ := newPlayer(t)
	wearPipe(p, pipeItem(12926, 100, 11230, 50))
	var bonuses [14]float64
	bonuses[4] = 30
	bonuses[11] = 20
	bonusProvider(p, &bonuses, testDefs{}.ItemBonuses)
	// kind 30/20 + dragon dart 35, definition 30/20 replaced.
	if bonuses[4] != 30 || bonuses[11] != 55 {
		t.Errorf("bonuses = %v/%v, want 30/55", bonuses[4], bonuses[11])
	}
	// Not ready (no scales): no adjustment.
	wearPipe(p, pipeItem(12926, 0, 11230, 50))
	bonuses = [14]float64{}
	bonusProvider(p, &bonuses, testDefs{}.ItemBonuses)
	if bonuses[4] != 0 || bonuses[11] != 0 {
		t.Errorf("unready bonuses adjusted: %v", bonuses)
	}
}

func TestAmmoResolverAndCheck(t *testing.T) {
	game.RegisterRangedAmmunitionData()
	p, _ := newPlayer(t)
	wearPipe(p, pipeItem(12926, 100, 807, 50))
	ammo := ammoResolver(p, p.Equipment().GetWeapon())
	if ammo == nil || ammo.ItemID != 807 {
		t.Errorf("ammo = %+v, want iron dart", ammo)
	}
	// Empty pipe: no ammo.
	empty := game.NewItem(12924, 1)
	if ammoResolver(p, empty) != nil {
		t.Error("empty pipe resolved ammo")
	}
}

func TestVenomAndSpecialHeal(t *testing.T) {
	p, _ := newPlayer(t)
	game.RegisterRangedDataResolver(game.ResolveRangedData)
	game.RegisterRangedAmmunitionData()
	game.RegisterCombatMethodResolver(methodResolver)
	// Max ranged so hits land and damage.
	p.Skills().SetMaxLevel(game.SkillRanged, 99)
	p.Skills().SetCurrentLevel(game.SkillRanged, 99, false)
	p.Skills().SetMaxLevel(game.SkillHitpoints, 99)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 50, false)
	wearPipe(p, pipeItem(12926, 1000, 11230, 1000))
	game.RefreshRangedData(p)

	npc := game.NewNPC(1, game.Location{X: 3203, Y: 3200, Z: 0})
	npc.SetRegistered(true)
	npc.GetCombat()

	old := rollRandom
	defer func() { rollRandom = old }()
	rollRandom = func(n int) int { return 0 } // venom always; scale never spends

	var hit *game.PendingHit
	for i := 0; i < 200 && hit == nil; i++ {
		candidate := ordinaryMethod.Hits(&p.Mobile, &npc.Mobile)[0]
		if candidate.IsAccurate() && candidate.TotalDamage() > 0 {
			hit = candidate
		}
	}
	if hit == nil {
		t.Fatal("no accurate damaging hit in 200 rolls")
	}
	ordinaryMethod.HandleAfterHitEffects(hit)
	if !npc.Mobile.IsPoisoned() {
		t.Error("venom did not apply on accurate damaging hit")
	}

	// Special heal: half the uncapped damage, capped at max.
	uncappedDamage[hit] = 20
	specialMethod.HandleAfterHitEffects(hit)
	if got := p.Skills().CurrentLevel(game.SkillHitpoints); got != 60 {
		t.Errorf("hitpoints after heal = %d, want 60 (50 + 20/2)", got)
	}
}
