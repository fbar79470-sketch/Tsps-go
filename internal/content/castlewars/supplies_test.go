package castlewars

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/consumables"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// suppliesFakeDefs is a suppliesDefs stub with fixed ids.
type suppliesFakeDefs struct {
	items map[int]*cache.ObjType
}

func (f *suppliesFakeDefs) GetNpcId(name string) (int, bool, error) {
	switch name {
	case "castlewars_rabbit":
		return 9001, true, nil
	case "castlewars_imp":
		return 9002, true, nil
	case "castlewars_sheep":
		return 9003, true, nil
	}
	return 0, false, nil
}
func (f *suppliesFakeDefs) GetLocId(name string) (int, bool, error) {
	if name == scoreboardLocName {
		return 7777, true, nil
	}
	return 0, false, nil
}
func (f *suppliesFakeDefs) GetInterfaceId(name string) (int, bool, error) {
	if name == scoreboardInterfaceName {
		return 8888, true, nil
	}
	return 0, false, nil
}
func (f *suppliesFakeDefs) GetComponentId(name string) (int, bool, error) {
	switch name {
	case scoreboardInterfaceName + ":castlewars_saradomin_totalscore":
		return (8888 << 16) | 3, true, nil
	case scoreboardInterfaceName + ":castlewars_zamorak_totalscore":
		return (8888 << 16) | 4, true, nil
	case "orbs:specbutton":
		return (160 << 16) | 29, true, nil
	}
	return 0, false, nil
}
func (f *suppliesFakeDefs) GetVarpId(name string) (int, bool, error) {
	if name == plauditsVarpName {
		return 9999, true, nil
	}
	return 0, false, nil
}
func (f *suppliesFakeDefs) GetDbRowName(id int) (string, bool, error) {
	if id == 4242 {
		return plauditsCurrencyName, true, nil
	}
	return "", false, nil
}
func (f *suppliesFakeDefs) GetItem(id int) *cache.ObjType {
	if f.items != nil {
		if item, ok := f.items[id]; ok {
			return item
		}
	}
	return &cache.ObjType{WearPos: -1, NoteTemplate: -1, PlaceholderTemplate: -1}
}
func (f *suppliesFakeDefs) GetSpellName(widgetID, itemID int) (string, bool) {
	if widgetID == 5555 {
		return "Vengeance", true
	}
	return "", false
}
func (f *suppliesFakeDefs) GetSpellByName(name string) (cache.SpellRef, bool) {
	if name == "Vengeance" {
		return cache.SpellRef{WidgetID: 5555, ItemID: 6666}, true
	}
	return cache.SpellRef{}, false
}

// suppliesSession extends fakeSession with the interface/tab
// sends the scoreboard and waiting form use.
type suppliesSession struct {
	*fakeSession
}

func (f *suppliesSession) SendInterface(id int) { f.record("interface %d", id) }
func (f *suppliesSession) SendTabInterface(tab, group int) {
	f.record("tab %d %d", tab, group)
}
func (f *suppliesSession) SendGameframeTabSetup(group int) {
	f.record("gameframe %d", group)
}

func newSuppliesPlayer(name string) (*game.Player, *suppliesSession) {
	p := game.NewPlayer(name, lobbyTeleport)
	sess := &suppliesSession{fakeSession: &fakeSession{}}
	p.Session = sess
	return p, sess
}

// playingState returns a state mid-game with one player per
// team in the arena.
func playingState() (*state, *game.Player, *game.Player) {
	s := newTestState()
	s.phase = phasePlaying
	s.ticksLeft = gameTicks
	sara, _ := newSuppliesPlayer("sara")
	zam, _ := newSuppliesPlayer("zam")
	s.inGame[sara] = &participant{team: teamSaradomin, idleTicks: spawnIdleTicks}
	s.inGame[zam] = &participant{team: teamZamorak, idleTicks: spawnIdleTicks}
	game.MovePlayerTo(sara, teams[teamSaradomin].startRoom)
	game.MovePlayerTo(zam, teams[teamZamorak].startRoom)
	sara.SetArea(s.gameArea)
	zam.SetArea(s.gameArea)
	return s, sara, zam
}

func TestSupplyTables(t *testing.T) {
	s, sara, _ := playingState()
	loc := game.Location{X: 2426, Y: 3076, Z: 1}

	s.takeSupply(&plugins.ObjectInteractionEvent{
		Player: sara, ObjectID: objSupplyTableBandages1, ClickType: 1, Location: loc,
	})
	if got := sara.Inventory().GetAmount(itemBandages); got != 1 {
		t.Fatalf("bandages after click 1 = %d, want 1", got)
	}
	s.takeSupply(&plugins.ObjectInteractionEvent{
		Player: sara, ObjectID: objSupplyTableBandages2, ClickType: 2, Location: loc,
	})
	if got := sara.Inventory().GetAmount(itemBandages); got != 6 {
		t.Fatalf("bandages after take-five = %d, want 6", got)
	}
	// Outside the arena bounds the table is inert.
	s.takeSupply(&plugins.ObjectInteractionEvent{
		Player: sara, ObjectID: objSupplyTableRock, ClickType: 1, Location: lobbyTeleport,
	})
	if got := sara.Inventory().GetAmount(itemRock); got != 0 {
		t.Fatalf("rock outside arena = %d, want 0", got)
	}
	// The pouch is one per player.
	s.giveSupply(sara, itemRunePouch, 1, "pouch")
	s.giveSupply(sara, itemRunePouch, 1, "pouch")
	if got := sara.Inventory().GetAmount(itemRunePouch); got != 1 {
		t.Fatalf("pouches = %d, want 1", got)
	}
	// Full inventory refuses.
	for slot := 0; slot < 28; slot++ {
		sara.Inventory().SetItem(slot, game.NewItem(995, 1))
	}
	s.giveSupply(sara, itemBandages, 1, "bandages")
	if got := sara.Inventory().GetAmount(itemBandages); got != 0 {
		t.Fatalf("bandages with full inventory = %d, want 0", got)
	}
}

func TestSupplyRequiresPlaying(t *testing.T) {
	s := newTestState()
	p, sess := newSuppliesPlayer("idle")
	s.giveSupply(p, itemBandages, 1, "bandages")
	if p.Inventory().GetAmount(itemBandages) != 0 {
		t.Fatal("supply given outside a game")
	}
	if !sess.has("You can only do that during a game of Castle Wars.") {
		t.Errorf("refusal message missing: %v", sess.messages)
	}
}

func TestBandages(t *testing.T) {
	s, sara, zam := playingState()
	ally, _ := newSuppliesPlayer("ally")
	s.inGame[ally] = &participant{team: teamSaradomin}
	for _, p := range []*game.Player{sara, ally, zam} {
		p.Skills().SetLevel(game.SkillHitpoints, 99)
		p.Skills().SetCurrentLevels(game.SkillHitpoints, 50)
	}
	sara.Inventory().Adds(itemBandages, 3)
	sara.SetRunEnergy(50)
	sara.SetPoisonDamage(6)

	if !s.healSelfWithBandage(&plugins.PluginItemActionEvent{Player: sara, ItemID: itemBandages}) {
		t.Fatal("self heal refused")
	}
	// 10% of 99 = 9, run +30, poison cured, one bandage spent.
	if hp := sara.Skills().CurrentLevel(game.SkillHitpoints); hp != 59 {
		t.Errorf("hp after bandage = %d, want 59", hp)
	}
	if energy := sara.GetRunEnergy(); energy != 80 {
		t.Errorf("run energy = %v, want 80", energy)
	}
	if sara.PoisonDamage() != 0 {
		t.Errorf("poison = %d, want 0", sara.PoisonDamage())
	}
	if got := sara.Inventory().GetAmount(itemBandages); got != 2 {
		t.Errorf("bandages left = %d, want 2", got)
	}

	// Teammate heal works; enemy heal refuses with the message.
	s.healTeammateWithBandage(&plugins.PluginItemOnPlayerEvent{
		Player: sara, Target: ally, ItemID: itemBandages,
	})
	if hp := ally.Skills().CurrentLevel(game.SkillHitpoints); hp != 59 {
		t.Errorf("ally hp = %d, want 59", hp)
	}
	event := &plugins.PluginItemOnPlayerEvent{Player: sara, Target: zam, ItemID: itemBandages}
	s.healTeammateWithBandage(event)
	if hp := zam.Skills().CurrentLevel(game.SkillHitpoints); hp != 50 {
		t.Errorf("enemy hp = %d, want 50 (unhealed)", hp)
	}
	if !event.Handled {
		t.Error("enemy bandage use not handled")
	}

	// Bracelet effect: 50% more, capped at 18.
	s.setBraceletEffect(ally)
	ally.Skills().SetCurrentLevels(game.SkillHitpoints, 50)
	if !s.useBandageOn(sara, ally) {
		t.Fatal("scripted bandage refused")
	}
	if hp := ally.Skills().CurrentLevel(game.SkillHitpoints); hp != 50+14 {
		t.Errorf("bracelet bandage hp = %d, want 64 (floor(99*0.15)=14)", hp)
	}
	if s.useBandageOn(sara, zam) {
		t.Error("scripted enemy bandage allowed")
	}
}

func TestBraceletCharge(t *testing.T) {
	s, sara, zam := playingState()

	// Worn bracelet degrades 3 -> 2 and activates.
	sara.Equipment().Set(game.HandsSlot, game.NewItem(itemBracelet3, 1))
	s.chargeBracelet(sara)
	if got := sara.Equipment().ItemAt(game.HandsSlot).ID(); got != itemBracelet2 {
		t.Errorf("bracelet after charge = %d, want %d", got, itemBracelet2)
	}
	if !s.hasBraceletEffect(sara) {
		t.Error("bracelet effect not active")
	}
	// A stored charge spends before the worn bracelet.
	sara.SetAttribute(braceletStoredChargesKey, 2)
	s.chargeBracelet(sara)
	if got, _ := attrInt(sara.GetAttribute(braceletStoredChargesKey)); got != 1 {
		t.Errorf("stored charges = %d, want 1", got)
	}
	if got := sara.Equipment().ItemAt(game.HandsSlot).ID(); got != itemBracelet2 {
		t.Errorf("worn bracelet spent despite stored charge: %d", got)
	}
	// Automatic charges off: stored charge is kept.
	sara.SetAttribute(braceletAutoChargeKey, false)
	if _, spent := s.spendStoredBraceletCharge(sara); spent {
		t.Error("stored charge spent with automatic charges off")
	}
	// Last worn charge crumbles.
	zam.Equipment().Set(game.HandsSlot, game.NewItem(itemBracelet1, 1))
	s.chargeBracelet(zam)
	if got := zam.Equipment().ItemAt(game.HandsSlot).ID(); got > 0 {
		t.Errorf("bracelet(1) after charge = %d, want gone", got)
	}
	// Reset clears effects.
	s.clearBraceletEffects()
	if s.hasBraceletEffect(sara) || s.hasBraceletEffect(zam) {
		t.Error("bracelet effects survived reset")
	}
}

func TestBraceletDamageBonus(t *testing.T) {
	s, sara, zam := playingState()
	s.setBraceletEffect(sara)
	// Zamorak carries Saradomin's standard.
	zam.Equipment().Set(game.WeaponSlot, game.NewItem(itemSaradominBanner, 1))
	sara.GetCombat().Attack(&zam.Mobile)
	if got := s.boostAgainstFlagCarrier(&sara.Mobile, 40); got != 48 {
		t.Errorf("boosted max hit = %d, want 48", got)
	}
	// No bonus against a non-carrier.
	zam.Equipment().Set(game.WeaponSlot, game.NewItem(-1, 0))
	if got := s.boostAgainstFlagCarrier(&sara.Mobile, 40); got != 40 {
		t.Errorf("max hit vs non-carrier = %d, want 40", got)
	}
	// No bonus without the effect.
	zam.Equipment().Set(game.WeaponSlot, game.NewItem(itemSaradominBanner, 1))
	s.clearBraceletEffects()
	if got := s.boostAgainstFlagCarrier(&sara.Mobile, 40); got != 40 {
		t.Errorf("max hit without effect = %d, want 40", got)
	}
}

func TestCloakSurrender(t *testing.T) {
	s, sara, _ := playingState()
	sara.Equipment().Set(game.CapeSlot, game.NewItem(itemSaradominCloak, 1))
	sara.Skills().SetLevel(game.SkillHitpoints, 100)
	sara.Skills().SetLevel(game.SkillPrayer, 70)
	sara.Skills().SetCurrentLevels(game.SkillPrayer, 10)
	game.MovePlayerTo(sara, game.Location{X: 2400, Y: 3100, Z: 0})

	event := &plugins.PluginItemActionEvent{
		Player: sara, InterfaceID: game.EquipmentInventoryInterfaceID,
		Slot: game.CapeSlot, ItemID: itemSaradominCloak,
	}
	sara.Skills().SetCurrentLevels(game.SkillHitpoints, 15)
	s.surrenderCloak(event)
	if sara.Location().X != 2400 {
		t.Fatal("surrender allowed at exactly 15% Hitpoints")
	}
	sara.Skills().SetCurrentLevels(game.SkillHitpoints, 14)
	s.surrenderCloak(event)
	if sara.Location() != teams[teamSaradomin].startRoom {
		t.Fatalf("surrender landed at %v, want start room", sara.Location())
	}
	if hp := sara.Skills().CurrentLevel(game.SkillHitpoints); hp != 100 {
		t.Errorf("hp after surrender = %d, want 100", hp)
	}
	if prayer := sara.Skills().CurrentLevel(game.SkillPrayer); prayer != 70 {
		t.Errorf("prayer after surrender = %d, want 70", prayer)
	}
}

func TestBrew(t *testing.T) {
	s, sara, _ := playingState()
	var emits []string
	var stamina *consumables.ApplyStaminaRequest
	s.emit = func(name string, payload any) {
		emits = append(emits, name)
		if request, ok := payload.(*consumables.ApplyStaminaRequest); ok {
			stamina = request
		}
	}
	for skill := 0; skill < game.SkillCount; skill++ {
		sara.Skills().SetLevel(skill, 99)
	}
	sara.Skills().SetCurrentLevels(game.SkillAttack, 50) // drained: restore 8+24=32 -> 82, boost +19 -> cap 118, lands 101
	sara.Skills().SetCurrentLevels(game.SkillHitpoints, 50)
	s.applyBrew(sara)
	if got := sara.Skills().CurrentLevel(game.SkillAttack); got != 101 {
		t.Errorf("attack after brew = %d, want 101", got)
	}
	if got := sara.Skills().CurrentLevel(game.SkillHitpoints); got != 50 {
		t.Errorf("hitpoints after brew = %d, want 50 (not restored)", got)
	}
	if got := sara.Skills().CurrentLevel(game.SkillRanged); got != 99+13 {
		t.Errorf("ranged after brew = %d, want 112 (4+9 boost)", got)
	}
	if got := sara.Skills().CurrentLevel(game.SkillMagic); got != 99+10 {
		t.Errorf("magic after brew = %d, want 109 (1+9 boost)", got)
	}
	if stamina == nil || stamina.Player != sara || stamina.Energy != 20 {
		t.Errorf("stamina emit = %+v, want player + energy 20", stamina)
	}

	// Registration and area answer.
	s.registerSupplyPotions()
	found := false
	for _, name := range emits {
		if name == "potions:register" {
			found = true
		}
	}
	if !found {
		t.Error("potions:register not emitted")
	}
	area := &consumables.PotionsAreaRequest{Player: sara, Area: supplyPotionArea}
	s.allowSupplyPotions(area)
	if !area.Inside {
		t.Error("brew area refused while playing")
	}
	idle, _ := newSuppliesPlayer("idle")
	area = &consumables.PotionsAreaRequest{Player: idle, Area: supplyPotionArea}
	s.allowSupplyPotions(area)
	if area.Inside {
		t.Error("brew area allowed while not playing")
	}
}

func TestNoCombatExperience(t *testing.T) {
	s, sara, _ := playingState()
	sara.SetAttribute(combatXPDisabledAttr, true)
	for _, skill := range []int{game.SkillAttack, game.SkillMagic, game.SkillHitpoints} {
		event := &plugins.CanGainExperienceEvent{Player: sara, Skill: skill}
		s.noCombatExperience(event)
		if event.Allow == nil || *event.Allow {
			t.Errorf("skill %d XP allowed with combat XP disabled", skill)
		}
	}
	event := &plugins.CanGainExperienceEvent{Player: sara, Skill: game.SkillPrayer}
	s.noCombatExperience(event)
	if event.Allow != nil {
		t.Error("prayer XP blocked by combat-XP toggle")
	}
	// Pouch blocks Magic XP even with combat XP enabled.
	sara.SetAttribute(combatXPDisabledAttr, false)
	sara.Inventory().Adds(itemRunePouch, 1)
	event = &plugins.CanGainExperienceEvent{Player: sara, Skill: game.SkillMagic}
	s.noCombatExperience(event)
	if event.Allow == nil || *event.Allow {
		t.Error("magic XP allowed with rune pouch")
	}
}

func TestSupplyRunesLunar(t *testing.T) {
	s, sara, _ := playingState()
	s.sup().defs = &suppliesFakeDefs{items: map[int]*cache.ObjType{
		6666: {Params: cache.ParamsMap{336: int32(2), 2259: int32(1)}},
	}}
	sara.Inventory().Adds(itemRunePouch, 1)
	event := &plugins.SpellRuneBypassEvent{
		Player: sara, Spellbook: game.SpellbookLunar, SpellID: 5555,
	}
	s.supplyRunes(event)
	if event.Bypass == nil || !*event.Bypass {
		t.Error("pouch-supplied lunar spell not bypassed")
	}
	// Without the pouch there is no bypass.
	sara.Inventory().Delete(itemRunePouch, 1)
	event = &plugins.SpellRuneBypassEvent{
		Player: sara, Spellbook: game.SpellbookLunar, SpellID: 5555,
	}
	s.supplyRunes(event)
	if event.Bypass != nil {
		t.Error("rune bypass without pouch")
	}
}

func TestCastleWarsAmmoRestriction(t *testing.T) {
	s, sara, _ := playingState()
	// In the arena: allowed.
	permission := &castleWarsAmmoPermission{Player: sara, ItemID: itemCastleWarsArrow, Allowed: true}
	s.restrictCastleWarsAmmo(permission)
	if !permission.Allowed {
		t.Error("castle wars ammo refused inside arena")
	}
	// Outside: refused with the message.
	game.MovePlayerTo(sara, lobbyTeleport)
	sara.SetArea(nil)
	permission = &castleWarsAmmoPermission{Player: sara, ItemID: itemCastleWarsBolts, Allowed: true}
	s.restrictCastleWarsAmmo(permission)
	if permission.Allowed {
		t.Error("castle wars ammo allowed outside arena")
	}
	// Ordinary ammunition is untouched.
	permission = &castleWarsAmmoPermission{Player: sara, ItemID: 892, Allowed: true}
	s.restrictCastleWarsAmmo(permission)
	if !permission.Allowed {
		t.Error("ordinary ammo refused")
	}
}

func TestRewardShopPlaudits(t *testing.T) {
	s := newTestState()
	s.sup().defs = &suppliesFakeDefs{}
	p, sess := newSuppliesPlayer("shopper")

	s.setPlauditsBalance(p, 25)
	if plauditsBalance(p) != 25 || sess.varps[9999] != 25 {
		t.Fatalf("balance/varp = %d/%d, want 25/25", plauditsBalance(p), sess.varps[9999])
	}
	// Currency query answers balance + setter for our row only.
	request := &game.OmnishopCurrencyRequest{Player: p, Shop: plauditsShopName, Currency: 4242}
	s.plauditsCurrency(request)
	if request.Balance != 25 || request.Set == nil {
		t.Fatalf("currency answer = %+v", request)
	}
	request.Set(10)
	if plauditsBalance(p) != 10 {
		t.Errorf("balance after set = %d, want 10", plauditsBalance(p))
	}
	other := &game.OmnishopCurrencyRequest{Player: p, Shop: "other_shop", Currency: 4242}
	s.plauditsCurrency(other)
	if other.Set != nil {
		t.Error("currency answered for another shop")
	}
	// Reward preparation: allow + commit, whole-award refusal at cap.
	reward := &castleWarsRewardPlauditsEvent{Player: p, Amount: 3, Allow: true}
	s.preparePlauditsReward(reward)
	if !reward.Allow || reward.Commit == nil {
		t.Fatal("plaudits reward not prepared")
	}
	reward.Commit(3)
	if plauditsBalance(p) != 13 {
		t.Errorf("balance after commit = %d, want 13", plauditsBalance(p))
	}
	s.setPlauditsBalance(p, plauditsMax)
	reward = &castleWarsRewardPlauditsEvent{Player: p, Amount: 1, Allow: true}
	s.preparePlauditsReward(reward)
	if reward.Allow {
		t.Error("plaudits reward allowed past the cap")
	}
	// Corrupt balance reads as zero.
	p.SetAttribute(plauditsAttributeKey, -5)
	if plauditsBalance(p) != 0 {
		t.Error("negative balance not read as zero")
	}
}

func TestScoreboard(t *testing.T) {
	s := newTestState()
	s.sup().defs = &suppliesFakeDefs{}
	s.sup().scoreboardFile = filepath.Join(t.TempDir(), "saves", "castle-wars-scoreboard.json")
	p, sess := newSuppliesPlayer("reader")

	s.scoreboardPlayerResult(&CastleWarsPlayerResultEvent{Player: p, Result: "win"})
	s.scoreboardPlayerResult(&CastleWarsPlayerResultEvent{Player: p, Result: "tie"})
	s.scoreboardPlayerResult(&CastleWarsPlayerResultEvent{Player: p, Result: "loss"})
	if text := scoreboardStatsText(p); text != "You've played 3 games of Castle Wars.<br>Won: 1 Lost: 1" {
		t.Errorf("stats text = %q", text)
	}

	s.scoreboardGameWon(&CastleWarsGameWonEvent{Team: "saradomin"})
	s.scoreboardGameWon(&CastleWarsGameWonEvent{Team: "saradomin"})
	s.scoreboardGameWon(&CastleWarsGameWonEvent{Team: "zamorak"})
	s.scoreboardGameWon(&CastleWarsGameWonEvent{Team: "guthix"}) // ignored
	totals := s.scoreboardTotals()
	if totals[teamSaradomin] != 2 || totals[teamZamorak] != 1 {
		t.Fatalf("totals = %v, want saradomin 2 zamorak 1", totals)
	}
	if _, err := os.Stat(s.sup().scoreboardFile); err != nil {
		t.Fatalf("scoreboard file not saved: %v", err)
	}
	// A fresh state loads the saved totals.
	fresh := newTestState()
	fresh.sup().scoreboardFile = s.sup().scoreboardFile
	if totals := fresh.scoreboardTotals(); totals[teamSaradomin] != 2 {
		t.Errorf("reloaded totals = %v", totals)
	}

	// View opens the interface and writes both lines; a
	// foreign scoreboard is refused.
	if !s.scoreboardView(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 7777}) {
		t.Fatal("scoreboard view refused")
	}
	if !sess.called("interface 8888") ||
		!sess.called(`"Saradomin: 2"`) || !sess.called(`"Zamorak: 1"`) {
		t.Errorf("scoreboard view calls = %v", sess.calls)
	}
	if s.scoreboardView(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 1234}) {
		t.Error("foreign scoreboard claimed")
	}
}

func TestSettings(t *testing.T) {
	s := newTestState()
	p, sess := newSuppliesPlayer("editor")
	if !s.settingsEditable(p) {
		t.Fatal("settings locked in an empty idle lobby")
	}
	if got := s.practiceSettings(); got != defaultCWSettings() {
		t.Errorf("defaults = %+v", got)
	}
	if limit := s.barricadeLimit(); limit != maxBarricades {
		t.Errorf("barricade limit = %d, want %d", limit, maxBarricades)
	}

	// Join practice queues under the settings and flags practice.
	s.joinPractice(settingsContext{player: p, requestedTeam: teamSaradomin, portalGod: "saradomin"})
	if s.teamOf(p) != teamSaradomin {
		t.Fatalf("practice joiner team = %d", s.teamOf(p))
	}
	if !s.isPractice() {
		t.Error("practice flag not set after join")
	}
	// Now the lobby is occupied: settings lock.
	if s.settingsEditable(p) {
		t.Error("settings editable with a queued player")
	}
	if !sess.has("Castle Wars settings are locked until the lobby is empty.") {
		t.Errorf("locked message missing: %v", sess.messages)
	}
}

func TestSettingsTeamCapAndShove(t *testing.T) {
	s := newTestState()
	s.sup().settings.teamSize = 0
	p, sess := newSuppliesPlayer("capped")
	s.joinPractice(settingsContext{player: p, requestedTeam: teamSaradomin, portalGod: "saradomin"})
	if s.teamOf(p) != teamNone {
		t.Fatal("practice join allowed past the team cap")
	}
	if !sess.has("That Castle Wars team is full.") {
		t.Errorf("cap message missing: %v", sess.messages)
	}

	// Shove rule: no freeze immunity inside a game.
	playing, sara, zam := playingState()
	event := &castleWarsShoveRulesEvent{
		Attacker: sara, Target: zam, Allow: true, FreezeImmunityTicks: 10,
	}
	playing.castleShoveRules(event)
	if event.FreezeImmunityTicks != 0 {
		t.Errorf("freeze immunity = %d, want 0 in castle wars", event.FreezeImmunityTicks)
	}
}

func TestWaitingForm(t *testing.T) {
	s := newTestState()
	s.sup().defs = &suppliesFakeDefs{items: map[int]*cache.ObjType{
		// Zamorak god item worn in the amulet slot.
		5001: {WearPos: game.AmuletSlot, NoteTemplate: -1, PlaceholderTemplate: -1,
			Params: cache.ParamsMap{41: int32(1)}},
		// Saradomin god item.
		5002: {WearPos: game.AmuletSlot, NoteTemplate: -1, PlaceholderTemplate: -1,
			Params: cache.ParamsMap{40: int32(1)}},
	}}
	p, sess := newSuppliesPlayer("transformed")
	p.Equipment().Set(game.AmuletSlot, game.NewItem(5001, 1))

	// Through the Saradomin portal wearing Zamorak gear: rabbit.
	s.prepareWaitingForm(p, "saradomin")
	s.waiting[p] = teamSaradomin
	s.processWaitingForm(p)
	if !s.isWaitingTransformed(p) {
		t.Fatal("waiting form not applied")
	}
	if got := p.NpcTransformationID(); got != 9001 {
		t.Errorf("form npc = %d, want 9001 (rabbit)", got)
	}
	if !sess.has("You have been turned into a rabbit for wearing an item of another god.") {
		t.Errorf("form message missing: %v", sess.messages)
	}
	if !sess.called("close ") {
		t.Errorf("tabs not hidden: %v", sess.calls)
	}

	// Activity refused; exit portal allowed.
	allow := (*bool)(nil)
	s.refuseTransformedActivity(p, "action", &allow)
	if allow == nil || *allow {
		t.Error("transformed activity allowed")
	}
	allow = nil
	s.refuseTransformedActivity(p, "bonus", &allow)
	if allow != nil {
		t.Error("bonus action refused while transformed")
	}
	exit := &plugins.ObjectInteractionEvent{Player: p, ObjectID: objWaitingExitPortal1}
	s.refuseTransformedObject(exit)
	if exit.Handled {
		t.Error("waiting exit portal refused while transformed")
	}
	other := &plugins.ObjectInteractionEvent{Player: p, ObjectID: objBankChest}
	s.refuseTransformedObject(other)
	if !other.Handled {
		t.Error("object click allowed while transformed")
	}

	// Leaving the queue clears the form and restores tabs.
	delete(s.waiting, p)
	s.processWaitingForm(p)
	if s.isWaitingTransformed(p) || p.NpcTransformationID() != -1 {
		t.Error("waiting form not cleared on leave")
	}
	if !sess.called("tab 77 320") && !sess.called("tab 79 149") {
		t.Errorf("tabs not restored: %v", sess.calls)
	}

	// Own-god gear through its own portal: no form.
	p.Equipment().Set(game.AmuletSlot, game.NewItem(5002, 1))
	s.prepareWaitingForm(p, "saradomin")
	s.waiting[p] = teamSaradomin
	s.processWaitingForm(p)
	if s.isWaitingTransformed(p) {
		t.Error("form applied for own-god equipment")
	}
}

func TestPracticeHelpers(t *testing.T) {
	s, sara, _ := playingState()
	game.MovePlayerTo(sara, game.Location{X: 2420, Y: 3076, Z: 1})
	barricade := game.NewNPC(npcBarricadeZamorak, game.Location{X: 2421, Y: 3076, Z: 1})
	barricade.SetRegistered(true)
	barricade.SetHitpoints(100)
	npcs := []*game.NPC{barricade}

	if !isPracticeRole(practiceScorer) || isPracticeRole("mixed") {
		t.Error("practice role check wrong")
	}
	if got := s.practiceNearestBarricade(sara, npcs, 1); got != barricade {
		t.Errorf("nearest barricade = %v", got)
	}
	// The barricade blocks the step east toward the goal.
	goal := game.Location{X: 2424, Y: 3076, Z: 1}
	sara.MovementQueue().AddCheckpoint(goal)
	if got := s.practiceBlockingBarricade(sara, npcs, &goal); got != barricade {
		t.Errorf("blocking barricade = %v", got)
	}

	// Scorer tools: reaction beat, then explosive potion use.
	var usedItem int
	s.sup().emitItemOnNpc = func(e *plugins.PluginItemOnNpcEvent) bool {
		usedItem = e.ItemID
		return true
	}
	st := &practiceState{role: practiceScorer, goal: &goal}
	ctx := practiceCtx{player: sara, nowMs: 1000, npcs: npcs}
	if got := s.practiceScorerTools(ctx, st); got != practiceRunning || st.pendingClear == nil {
		t.Fatalf("scorer tools first beat = %s pending=%v", got, st.pendingClear)
	}
	ctx.nowMs = 1000 + practiceClearReactionMs
	if got := s.practiceScorerTools(ctx, st); got != practiceRunning {
		t.Fatalf("scorer tools clear beat = %s", got)
	}
	if usedItem != itemExplosivePotion {
		t.Errorf("clear item = %d, want explosive potion", usedItem)
	}
	// Burning barricade gets the bucket of water.
	barricade.SetNpcTransformationID(npcBarricadeZamorak + 1)
	if !practiceBarricadeBurning(barricade) {
		t.Fatal("burning form not detected")
	}
	ctx.nowMs += practiceClearReactionMs
	s.practiceScorerTools(ctx, st)
	if usedItem != itemBucketOfWater {
		t.Errorf("burning clear item = %d, want bucket of water", usedItem)
	}
}

func TestPracticeDefenderAttack(t *testing.T) {
	game.InstallStandardSpells()
	s, sara, zam := playingState()
	ctx := practiceCtx{player: sara, nowMs: 0}
	st := &practiceState{role: practiceDefender}

	// No Magic level: plain attack with the kodai wand.
	sara.Skills().SetLevel(game.SkillMagic, 1)
	if got := s.practiceDefenderAttack(ctx, st, zam); got != practiceRunning {
		t.Fatalf("defender attack = %s", got)
	}
	if got := sara.Equipment().ItemAt(game.WeaponSlot).ID(); got != itemKodaiWand {
		t.Errorf("defender weapon = %d, want kodai wand", got)
	}
	// Frozen adjacent target + special energy: hasta spear.
	game.MovePlayerTo(zam, game.Location{X: 2427, Y: 3076, Z: 1})
	zam.GetTimers().Registers(game.TimerKeyFreeze, 10)
	sara.GetCombat().SetSpecialPercentage(100)
	if got := s.practiceDefenderAttack(ctx, st, zam); got != practiceRunning {
		t.Fatalf("defender spear = %s", got)
	}
	if got := sara.Equipment().ItemAt(game.WeaponSlot).ID(); got != itemZamorakianHasta {
		t.Errorf("defender weapon = %d, want zamorakian hasta", got)
	}
	if !strings.Contains(practiceScorer, "scorer") {
		t.Fatal("unreachable")
	}
}
