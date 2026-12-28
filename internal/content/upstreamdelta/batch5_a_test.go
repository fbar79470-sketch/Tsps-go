package upstreamdelta

import (
	"encoding/json"
	"strings"
	"testing"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- harness (batch5a-prefixed) ---

type batch5aSession struct {
	messages []string
	strings  map[int]string
	prompts  []string
	sounds   [][4]int
}

func (f *batch5aSession) SendPacket([]byte)                 {}
func (f *batch5aSession) SendRunEnergy(int, bool, int, int) {}
func (f *batch5aSession) SendDestination(int, int)          {}
func (f *batch5aSession) SendVarp(int, int)                 {}
func (f *batch5aSession) FlushTick(int64) error             { return nil }
func (f *batch5aSession) Close(int, string)                 {}
func (f *batch5aSession) IsOpen() bool                      { return true }
func (f *batch5aSession) SendGameMessage(m string) {
	f.messages = append(f.messages, m)
}
func (f *batch5aSession) SendTypedGameMessage(_ int, m, _ string) {
	f.messages = append(f.messages, m)
}
func (f *batch5aSession) SendChatboxInterface(int, bool)  {}
func (f *batch5aSession) SendNpcHeadOnInterface(int, int) {}
func (f *batch5aSession) SendPlayerHeadOnInterface(int)   {}
func (f *batch5aSession) SendInterfaceAnimation(int, int) {}
func (f *batch5aSession) SendClientScript(int, ...game.ClientScriptArg) {
}
func (f *batch5aSession) SendInterfaceFlagsRange(int, int, int, int) {}
func (f *batch5aSession) SendItemOnInterfaces(int, int, int)         {}
func (f *batch5aSession) SendInterfaceScript(int)                    {}
func (f *batch5aSession) IsChatboxInterface(int) bool                { return false }
func (f *batch5aSession) WithChatboxOwner(_ any, present func())     { present() }
func (f *batch5aSession) SendString(text string, uid int) {
	if f.strings == nil {
		f.strings = map[int]string{}
	}
	f.strings[uid] = text
}
func (f *batch5aSession) SendInterface(int)     {}
func (f *batch5aSession) SendInterfaceRemoval() {}
func (f *batch5aSession) CloseInterface(int)    {}
func (f *batch5aSession) SendVarbit(int, int)   {}
func (f *batch5aSession) GetVarbit(int) int     { return 0 }
func (f *batch5aSession) SendSoundEffect(id, loop, delay, volume int) {
	f.sounds = append(f.sounds, [4]int{id, loop, delay, volume})
}
func (f *batch5aSession) SendAreaSound(int, int, int, int, int, int, int, int) {
}
func (f *batch5aSession) SendEnterAmountPrompt(prompt string) {
	f.prompts = append(f.prompts, prompt)
}
func (f *batch5aSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	for _, s := range f.strings {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}

type batch5aFakeDefs struct{}

func (batch5aFakeDefs) IsStackable(id int) bool {
	return id == batch5aNatureRuneID
}
func (batch5aFakeDefs) IsNoted(int) bool          { return false }
func (batch5aFakeDefs) WeightGrams(int) int       { return 0 }
func (batch5aFakeDefs) EquipmentSlot(int) int     { return -1 }
func (batch5aFakeDefs) IsDoubleHanded(int) bool   { return false }
func (batch5aFakeDefs) Requirements(int) []int    { return nil }
func (batch5aFakeDefs) CombatRequirement(int) int { return 0 }
func (batch5aFakeDefs) IsTradeable(int) bool      { return true }
func (batch5aFakeDefs) IsSellable(int) bool       { return true }
func (batch5aFakeDefs) IsDropable(int) bool       { return true }
func (batch5aFakeDefs) UnNote(id int) int         { return id }
func (batch5aFakeDefs) PlaceholderID(int) int     { return -1 }
func (batch5aFakeDefs) ItemName(int) string       { return "" }
func (batch5aFakeDefs) IsMembersItem(int) bool    { return true }

func batch5aPlayer() (*game.Player, *batch5aSession) {
	p := game.NewPlayer("batch5a", game.Location{X: 3200, Y: 3200})
	p.SetRegistered(true)
	p.SetItemDefinitions(batch5aFakeDefs{})
	sess := &batch5aSession{}
	p.Session = sess
	p.GetCombat() // bind the combatant identity (AsPlayer)
	return p, sess
}

func batch5aGive(p *game.Player, slot, id, amount int) {
	p.Inventory().SetItem(slot, game.NewItem(id, amount))
}

func batch5aGiveCharges(p *game.Player, slot, charges int) {
	p.Inventory().SetItem(slot, game.NewItemWithMeta(batch5aBryoChargedID, 1,
		map[string]json.RawMessage{
			batch5aBryoChargesKey: json.RawMessage(jsonNumber(charges)),
		}))
}

func jsonNumber(n int) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

type batch5aFakeNPCDef struct {
	hp    int
	stats []int
}

func (d batch5aFakeNPCDef) Size() int                       { return 1 }
func (d batch5aFakeNPCDef) IsAggressive() bool              { return false }
func (d batch5aFakeNPCDef) BuildsAggressionTolerance() bool { return true }
func (d batch5aFakeNPCDef) CombatFollowDistance() int       { return 7 }
func (d batch5aFakeNPCDef) AggressionRange(float64) int     { return 8 }
func (d batch5aFakeNPCDef) HuntRange() int                  { return 3 }
func (d batch5aFakeNPCDef) CombatLevel() int                { return 0 }
func (d batch5aFakeNPCDef) Respawn() int                    { return 25 }
func (d batch5aFakeNPCDef) Hitpoints() int                  { return max(d.hp, 10) }
func (d batch5aFakeNPCDef) AttackType() definition.CombatType {
	return definition.CombatTypeMelee
}
func (d batch5aFakeNPCDef) IsAttackable() bool   { return true }
func (d batch5aFakeNPCDef) DoesRetreat() bool    { return false }
func (d batch5aFakeNPCDef) DoesFightBack() bool  { return true }
func (d batch5aFakeNPCDef) IsPoisonous() bool    { return false }
func (d batch5aFakeNPCDef) IsVenomous() bool     { return false }
func (d batch5aFakeNPCDef) IsPoisonImmune() bool { return false }
func (d batch5aFakeNPCDef) IsVenomImmune() bool  { return false }
func (d batch5aFakeNPCDef) FreezeResistance() int {
	return 0
}
func (d batch5aFakeNPCDef) IsDemon() bool     { return false }
func (d batch5aFakeNPCDef) MaxHit() int       { return 1 }
func (d batch5aFakeNPCDef) AttackSpeed() int  { return 4 }
func (d batch5aFakeNPCDef) AttackAnim() int   { return -1 }
func (d batch5aFakeNPCDef) DefenceAnim() int  { return -1 }
func (d batch5aFakeNPCDef) DeathAnim() int    { return -1 }
func (d batch5aFakeNPCDef) DeathTicks() int   { return 5 }
func (d batch5aFakeNPCDef) Stats() []int      { return d.stats }
func (d batch5aFakeNPCDef) ProjectileID() int { return -1 }
func (d batch5aFakeNPCDef) RangedDefenceBonus(string) int {
	return 0
}

func batch5aNPC(id int, loc game.Location, hp int, stats []int) *game.NPC {
	npc := game.NewNPC(id, loc)
	npc.SetDefinition(batch5aFakeNPCDef{hp: hp, stats: stats})
	npc.SetRegistered(true)
	npc.Visible = true
	npc.SetHitpoints(hp)
	npc.GetCombat() // bind the combatant identity (AsNPC)
	return npc
}

type batch5aFakeRegion struct {
	blocked map[game.Location]bool
	water   map[game.Location]bool
	loaded  bool
	canMove bool
}

func (r *batch5aFakeRegion) BlockedInArea(pos game.Location,
	_ *game.PrivateArea) bool {
	return r.blocked[pos]
}
func (r *batch5aFakeRegion) CanMoveInArea(_, _, _, _, _, _, _ int,
	_ *game.PrivateArea) bool {
	return r.canMove
}
func (r *batch5aFakeRegion) IsWater(pos game.Location) bool {
	return r.water[pos]
}
func (r *batch5aFakeRegion) IsRegionLoaded(int) bool { return r.loaded }

type batch5aScheduled struct {
	delay int
	fn    func() bool
}

type batch5aHarness struct {
	state     *batch5aState
	scheduled []batch5aScheduled
	graphics  []int
	areaSnds  []game.PlayAreaSoundOptions
	randInts  []int
	randFloat []float64
	cycle     int64
	players   []*game.Player
	npcs      []*game.NPC
	nearBank  bool
	emits     []string
	removed   []*game.NPC
	inMulti   bool
}

type batch5aFakeAreas struct{ inMulti bool }

func (a batch5aFakeAreas) Get(game.Location) *game.Area { return nil }
func (a batch5aFakeAreas) Inside(game.Location, *game.Area) bool {
	return false
}
func (a batch5aFakeAreas) InMulti(game.AreaActor) bool { return a.inMulti }

func batch5aNewHarness() *batch5aHarness {
	h := &batch5aHarness{}
	h.state = newBatch5aState()
	h.state.region = &batch5aFakeRegion{loaded: true, canMove: true}
	h.state.onlinePlayers = func() []*game.Player { return h.players }
	h.state.npcs = func() []*game.NPC { return h.npcs }
	h.state.scheduleFn = func(delay int, fn func() bool) bool {
		h.scheduled = append(h.scheduled, batch5aScheduled{delay, fn})
		return true
	}
	h.state.randIntFn = func(n int) int {
		if len(h.randInts) > 0 {
			v := h.randInts[0]
			h.randInts = h.randInts[1:]
			return v
		}
		return 0
	}
	h.state.randFloatFn = func() float64 {
		if len(h.randFloat) > 0 {
			v := h.randFloat[0]
			h.randFloat = h.randFloat[1:]
			return v
		}
		return 0.99
	}
	h.state.cycleFn = func() int64 { return h.cycle }
	h.state.graphicFn = func(id, _ int, _ game.Location, _ *game.Area) {
		h.graphics = append(h.graphics, id)
	}
	h.state.areaSoundFn = func(opts game.PlayAreaSoundOptions) {
		h.areaSnds = append(h.areaSnds, opts)
	}
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, name)
		if name == "league:near-bank" {
			if query, ok := payload.(map[string]any); ok {
				query["near"] = h.nearBank
			}
		}
	}
	h.state.spawnFn = func(id int, loc game.Location) *game.NPC {
		npc := batch5aNPC(id, loc, 10, nil)
		npc.SetRegistered(false) // joins the world next tick
		h.npcs = append(h.npcs, npc)
		return npc
	}
	h.state.removeFn = func(npc *game.NPC) bool {
		h.removed = append(h.removed, npc)
		npc.SetRegistered(false)
		return true
	}
	h.state.areaManagerFn = func() plugins.AreaManagerQuery {
		return batch5aFakeAreas{inMulti: h.inMulti}
	}
	return h
}

// runScheduled runs the captured tasks once, keeping the
// ones that ask to run again.
func (h *batch5aHarness) runScheduled() {
	pending := h.scheduled
	h.scheduled = nil
	for _, task := range pending {
		if !task.fn() {
			h.scheduled = append(h.scheduled, task)
		}
	}
}

// batch5aFakeCombatant is a Combatant carrying only an NPC
// identity (the thrall-attack target read).
type batch5aFakeCombatant struct {
	game.Combatant
	npc *game.NPC
}

func (c batch5aFakeCombatant) NPC() *game.NPC { return c.npc }

func TestBatch5APluginMetadata(t *testing.T) {
	for _, c := range []struct {
		plugin  plugins.Plugin
		name    string
		members bool
	}{
		{ImpsPlugin, "Imps", false},
		{BryophytasStaffPlugin, "BryophytasStaff", false},
		{PrifddinasRabbitPlugin, "PrifddinasRabbit", true},
		{NechryaelPlugin, "Nechryael", true},
		{EtchedFangsPlugin, "EtchedFangs", true},
	} {
		if c.plugin.Name != c.name || c.plugin.Members != c.members ||
			c.plugin.Register == nil || c.plugin.Description == "" {
			t.Fatalf("plugin %+v, want %s members=%v", c.plugin, c.name, c.members)
		}
	}
}

// --- Imps ---

func TestBatch5AImpTeleportAndChase(t *testing.T) {
	h := batch5aNewHarness()
	p, _ := batch5aPlayer()
	h.players = []*game.Player{p}
	imp := batch5aNPC(batch5aImpID, game.Location{X: 3200, Y: 3200}, 8, nil)
	h.npcs = []*game.NPC{imp}
	p.GetCombat().Attack(&imp.Mobile)
	// dx = -20, dy = 0: lands 20 tiles west.
	h.randInts = []int{0, 20}
	if !h.state.batch5aTeleportImp(imp) {
		t.Fatal("teleport refused")
	}
	if imp.Location() != (game.Location{X: 3180, Y: 3200}) {
		t.Fatalf("imp at %v", imp.Location())
	}
	if len(h.graphics) != 2 || h.graphics[0] != batch5aSmokepuff {
		t.Fatalf("graphics %v", h.graphics)
	}
	if len(h.areaSnds) != 1 || h.areaSnds[0].SoundID != batch5aImpTeleportSound ||
		h.areaSnds[0].Radius != batch5aImpSoundRadius {
		t.Fatalf("area sounds %+v", h.areaSnds)
	}
	if len(h.scheduled) != 1 || h.scheduled[0].delay != 1 {
		t.Fatalf("scheduled %+v", h.scheduled)
	}
	// The core drops the fight whose target moved; the chase
	// re-engages a tick later.
	p.GetCombat().Reset()
	h.runScheduled()
	if p.GetCombat().Target() != &imp.Mobile {
		t.Fatal("chase did not re-engage")
	}
}

func TestBatch5AImpLandingRefusals(t *testing.T) {
	h := batch5aNewHarness()
	imp := batch5aNPC(batch5aImpID, game.Location{X: 3200, Y: 3200}, 8, nil)
	// Every candidate tile blocked: no teleport.
	region := h.state.region.(*batch5aFakeRegion)
	region.blocked = map[game.Location]bool{}
	for x := 3180; x <= 3220; x++ {
		for y := 3180; y <= 3220; y++ {
			region.blocked[game.Location{X: x, Y: y}] = true
		}
	}
	if h.state.batch5aTeleportImp(imp) {
		t.Fatal("teleported onto a blocked tile")
	}
	// Unloaded region: no teleport.
	region.blocked = nil
	region.loaded = false
	if h.state.batch5aTeleportImp(imp) {
		t.Fatal("teleported into an unloaded region")
	}
	// No region wired: fail closed.
	h.state.region = nil
	if h.state.batch5aTeleportImp(imp) {
		t.Fatal("teleported with no region wired")
	}
	if imp.Location() != (game.Location{X: 3200, Y: 3200}) {
		t.Fatalf("imp moved to %v", imp.Location())
	}
}

func TestBatch5AImpHitRollAndIdleScan(t *testing.T) {
	h := batch5aNewHarness()
	p, _ := batch5aPlayer()
	h.players = []*game.Player{p}
	imp := batch5aNPC(batch5aImpID, game.Location{X: 3201, Y: 3200}, 8, nil)
	h.npcs = []*game.NPC{imp}
	// A damaging hit registers the applied observer; the
	// 1/6 roll (float 0) teleports when the damage lands.
	damage := 3
	hit := game.NewPendingHitConfig(&p.Mobile, &imp.Mobile, game.MeleeMethod,
		game.PendingHitConfig{StatusDamage: true, Damage: &damage})
	h.state.batch5aImpHitResolved(&plugins.CombatHitResolvedEvent{
		Attacker: &p.Mobile, Target: &imp.Mobile, Hit: hit,
	})
	if len(hit.Hits()) == 0 {
		t.Fatal("pending hit has no hitsplats")
	}
	h.randFloat = []float64{0}
	h.randInts = []int{0, 20}
	hit.Hits()[0].NotifyApplied(3)
	if imp.Location().X != 3181 {
		t.Fatalf("imp at %v after hit roll", imp.Location())
	}
	// Idle scan: first sighting schedules the roll, a due
	// roll at 25% (float 0) teleports.
	imp.SetLocation(game.Location{X: 3201, Y: 3200})
	h.state.batch5aImpScan()
	due, known := h.state.impNextRoll[imp]
	if !known || due <= h.state.impTicks {
		t.Fatalf("next roll %d known=%v ticks=%d", due, known, h.state.impTicks)
	}
	h.state.impTicks = due - batch5aImpScanTicks
	h.randFloat = []float64{0, 0} // idle delay draw, then the chance
	h.randInts = []int{0, 20}
	h.state.batch5aImpScan()
	if imp.Location().X != 3181 {
		t.Fatalf("imp at %v after idle roll", imp.Location())
	}
	// An unseen imp is never scheduled.
	far := batch5aNPC(batch5aImpID, game.Location{X: 3400, Y: 3400}, 8, nil)
	h.npcs = append(h.npcs, far)
	h.state.batch5aImpScan()
	if _, known := h.state.impNextRoll[far]; known {
		t.Fatal("unseen imp scheduled")
	}
}

// --- BryophytasStaff ---

func batch5aBryoEvent(p *game.Player, usedID, usedSlot, withID, withSlot int) *plugins.PluginItemOnItemEvent {
	return &plugins.PluginItemOnItemEvent{
		Player:           p,
		UsedItem:         p.Inventory().ItemAt(usedSlot),
		UsedItemID:       usedID,
		UsedItemSlot:     usedSlot,
		UsedWithItem:     p.Inventory().ItemAt(withSlot),
		UsedWithItemID:   withID,
		UsedWithItemSlot: withSlot,
	}
}

func TestBatch5ABryoChargeAndCheck(t *testing.T) {
	h := batch5aNewHarness()
	p, sess := batch5aPlayer()
	batch5aGive(p, 0, batch5aBryoUnchargedID, 1)
	batch5aGive(p, 1, batch5aNatureRuneID, 31)
	if !h.state.batch5aBryoChargeWithRunes(
		batch5aBryoEvent(p, batch5aNatureRuneID, 1, batch5aBryoUnchargedID, 0)) {
		t.Fatal("charge not claimed")
	}
	staff := p.Inventory().ItemAt(0)
	if staff.ID() != batch5aBryoChargedID || batch5aBryoCharges(staff) != 31 {
		t.Fatalf("staff %d charges %d", staff.ID(), batch5aBryoCharges(staff))
	}
	if p.Inventory().GetAmount(batch5aNatureRuneID) != 0 {
		t.Fatal("nature runes not consumed")
	}
	if !sess.has("Your Bryophyta's staff now has 31 charges.") {
		t.Fatalf("messages %v strings %v", sess.messages, sess.strings)
	}
	// Check reads the charges back.
	if !h.state.batch5aBryoCheck(&plugins.PluginItemActionEvent{
		Player: p, ItemID: batch5aBryoChargedID, Slot: 0,
	}) || !sess.has("has 31 charges remaining") {
		t.Fatalf("check messages %v", sess.messages)
	}
	// A full staff refuses and keeps the runes.
	batch5aGiveCharges(p, 0, batch5aBryoMaxCharges)
	batch5aGive(p, 1, batch5aNatureRuneID, 5)
	h.state.batch5aBryoChargeWithRunes(
		batch5aBryoEvent(p, batch5aNatureRuneID, 1, batch5aBryoChargedID, 0))
	if !sess.has("already fully charged") ||
		p.Inventory().GetAmount(batch5aNatureRuneID) != 5 {
		t.Fatalf("full: messages %v runes %d", sess.messages,
			p.Inventory().GetAmount(batch5aNatureRuneID))
	}
	// Restricted runes never pay.
	p2, sess2 := batch5aPlayer()
	batch5aGive(p2, 0, batch5aBryoUnchargedID, 1)
	p2.Inventory().SetItem(1, game.NewItemWithMeta(batch5aNatureRuneID, 10,
		map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}))
	h.state.batch5aBryoChargeWithRunes(
		batch5aBryoEvent(p2, batch5aNatureRuneID, 1, batch5aBryoUnchargedID, 0))
	if !sess2.has(batch5aPresetText) ||
		p2.Inventory().ItemAt(0).ID() != batch5aBryoUnchargedID {
		t.Fatalf("restricted: messages %v", sess2.messages)
	}
}

func TestBatch5ABryoRuneSource(t *testing.T) {
	h := batch5aNewHarness()
	p, sess := batch5aPlayer()
	batch5aGiveCharges(p, 0, 10)
	p.Equipment().SetItem(game.WeaponSlot, p.Inventory().ItemAt(0))
	source := batch5aBryoRuneSource{s: h.state}
	missing := []game.Item{game.NewItem(batch5aNatureRuneID, 3)}
	if !source.Check(p, missing) {
		t.Fatal("covers refused")
	}
	if source.Check(p, []game.Item{game.NewItem(554, 1)}) {
		t.Fatal("covers a fire rune")
	}
	if source.Check(p, []game.Item{game.NewItem(batch5aNatureRuneID, 11)}) {
		t.Fatal("covers more than the charges")
	}
	// No save: 10 - 3 = 7.
	h.randFloat = []float64{0.5}
	source.Consume(p, missing)
	if got := batch5aBryoCharges(p.Equipment().ItemAt(game.WeaponSlot)); got != 7 {
		t.Fatalf("charges %d, want 7", got)
	}
	// Save roll: one charge spared, message sent.
	h.randFloat = []float64{0}
	source.Consume(p, missing)
	if got := batch5aBryoCharges(p.Equipment().ItemAt(game.WeaponSlot)); got != 5 {
		t.Fatalf("charges %d, want 5", got)
	}
	if !sess.has(batch5aBryoSaveMessage) {
		t.Fatalf("messages %v", sess.messages)
	}
	// The last charges spent turn it uncharged.
	p.Equipment().SetItem(game.WeaponSlot,
		batch5aBryoSetCharges(p.Equipment().ItemAt(game.WeaponSlot), 2))
	h.randFloat = []float64{0.5}
	source.Consume(p, []game.Item{game.NewItem(batch5aNatureRuneID, 2)})
	if p.Equipment().ItemAt(game.WeaponSlot).ID() != batch5aBryoUnchargedID {
		t.Fatal("emptied staff stayed charged")
	}
}

func TestBatch5ABryoBankConfigureAndWithdraw(t *testing.T) {
	h := batch5aNewHarness()
	p, sess := batch5aPlayer()
	p.SetStatus(game.PlayerStatusBanking)
	p.SetInterfaceId(game.BankMainInterfaceID)
	// Banked charged staff (5 charges) and 100 nature runes.
	p.Bank(0).SetItem(0, game.NewItemWithMeta(batch5aBryoChargedID, 1,
		map[string]json.RawMessage{
			batch5aBryoChargesKey: json.RawMessage("5"),
		}))
	p.Bank(0).SetItem(1, game.NewItem(batch5aNatureRuneID, 100))
	event := &game.BankItemOpEvent{
		Player: p, Item: p.Bank(0).ItemAt(0), Tab: 0, Slot: 0,
		Op: batch5aBryoConfigureOp,
	}
	h.state.batch5aBryoBankItemOp(event)
	if !event.Handled {
		t.Fatal("configure op not handled")
	}
	if len(sess.prompts) != 1 ||
		!strings.Contains(sess.prompts[0], "(0 - 1,000)") {
		t.Fatalf("prompts %v", sess.prompts)
	}
	action := p.GetEnteredAmountAction()
	if action == nil || !action.AcceptsZero {
		t.Fatalf("entered action %+v", action)
	}
	action.Execute(50)
	if got := batch5aAttrInt(p, batch5aBryoWithdrawalAttr); got != 50 {
		t.Fatalf("withdrawal charges %d, want 50", got)
	}
	// Withdrawal tops the staff up from the banked runes.
	batch5aGiveCharges(p, 0, 5)
	h.state.batch5aBryoWithdrawn(&game.BankWithdrawnItemsEvent{
		Player: p, Items: []game.Item{p.Inventory().ItemAt(0)},
	})
	if got := batch5aBryoCharges(p.Inventory().ItemAt(0)); got != 50 {
		t.Fatalf("withdrawn charges %d, want 50", got)
	}
	if got := p.Bank(0).GetAmount(batch5aNatureRuneID); got != 55 {
		t.Fatalf("banked runes %d, want 55", got)
	}
	// Shortfall: the message names the target.
	action.Execute(1000)
	h.state.batch5aBryoWithdrawn(&game.BankWithdrawnItemsEvent{
		Player: p, Items: []game.Item{p.Inventory().ItemAt(0)},
	})
	if got := batch5aBryoCharges(p.Inventory().ItemAt(0)); got != 105 {
		t.Fatalf("charges %d, want 105", got)
	}
	if !sess.has("did not have enough resources to charge your Bryophyta's staff up to 1000") {
		t.Fatalf("messages %v", sess.messages)
	}
	// A non-configure op falls through unhandled.
	other := &game.BankItemOpEvent{
		Player: p, Item: p.Bank(0).ItemAt(0), Tab: 0, Slot: 0, Op: 1,
	}
	h.state.batch5aBryoBankItemOp(other)
	if other.Handled {
		t.Fatal("withdraw op claimed")
	}
}

// --- PrifddinasRabbit ---

func batch5aRabbit(hp int) *game.NPC {
	// Attack, Strength, Defence, Ranged, Magic (monsters-complete).
	stats := []int{600, 200, 450, 1, 300}
	rabbit := batch5aNPC(batch5aRabbitID,
		game.Location{X: 3295, Y: 12581}, 2000, stats)
	rabbit.SetHitpoints(hp)
	return rabbit
}

func TestBatch5ARabbitRespawnAndRefusals(t *testing.T) {
	h := batch5aNewHarness()
	h.state.batch5aRabbitSetRespawn(nil)
	if got := game.NpcRespawnTicks(batch5aRabbitID); got != batch5aRabbitRespawnTicks {
		t.Fatalf("respawn %d, want %d", got, batch5aRabbitRespawnTicks)
	}
	rabbit := batch5aRabbit(2000)
	// Magic defence roll scales Magic+9 to Defence+9.
	request := &Batch5AMagicDefenceRollRequest{
		Target: &rabbit.Mobile, DefenceRoll: 309 * 214,
	}
	h.state.batch5aRabbitMagicDefenceRoll(request)
	if request.DefenceRoll != 459*214 {
		t.Fatalf("defence roll %d, want %d", request.DefenceRoll, 459*214)
	}
	// Thrall refusal only inside the cave.
	p, _ := batch5aPlayer()
	p.SetLocation(game.Location{X: 3295, Y: 12581})
	thrall := &Batch5ACanResurrectThrallRequest{Player: p}
	h.state.batch5aRabbitRefuseThrall(thrall)
	if thrall.Refusal != batch5aRabbitThrallRef {
		t.Fatalf("thrall refusal %q", thrall.Refusal)
	}
	p.SetLocation(game.Location{X: 3200, Y: 3200})
	thrall.Refusal = ""
	h.state.batch5aRabbitRefuseThrall(thrall)
	if thrall.Refusal != "" {
		t.Fatal("thrall refused outside the cave")
	}
	// Thrall hits on the rabbit are cancelled.
	attack := &game.ThrallAttackPayload{
		Target: batch5aFakeCombatant{npc: rabbit},
	}
	h.state.batch5aRabbitThrallAttack(attack)
	if !attack.Cancelled {
		t.Fatal("thrall attack not cancelled")
	}
	// Monster Examine refusal.
	examine := &Batch5ACanExamineNpcRequest{NPC: rabbit}
	h.state.batch5aRabbitRefuseExamine(examine)
	if examine.Refusal != batch5aRabbitExamineRef {
		t.Fatalf("examine refusal %q", examine.Refusal)
	}
}

func TestBatch5ARabbitAreaRegenFreezeAndReset(t *testing.T) {
	h := batch5aNewHarness()
	area := h.state.batch5aRabbitCave()
	if area.GetName() != "Elven rabbit cave" {
		t.Fatalf("area name %q", area.GetName())
	}
	rabbit := batch5aRabbit(1900)
	rabbit.Definition() // hp cap 2000 through the fake def
	p, _ := batch5aPlayer()
	p.SetLocation(game.Location{X: 3295, Y: 12580})
	area.Enter(rabbit)
	area.Enter(p)
	// Regen: 1 per 10 ticks from the cycle.
	h.cycle = 100
	area.Process(rabbit)
	h.cycle = 135
	area.Process(rabbit)
	if rabbit.CurrentHitpoints() != 1903 {
		t.Fatalf("hp %d, want 1903", rabbit.CurrentHitpoints())
	}
	// Freeze cleared each tick.
	rabbit.GetTimers().Registers(game.TimerKeyFreeze, 20)
	area.Process(rabbit)
	if rabbit.GetTimers().Has(game.TimerKeyFreeze) {
		t.Fatal("freeze timer survived Process")
	}
	// Drained stats and a fight reset when the player
	// leaves; hitpoints stay.
	rabbit.SetCurrentLevels(game.SkillDefence, 400)
	rabbit.GetCombat().Attack(&p.Mobile)
	area.Leave(p, false)
	if rabbit.GetCombat().Target() != nil {
		t.Fatal("fight not dropped on leave")
	}
	if rabbit.CurrentLevel(game.SkillDefence) != 450 {
		t.Fatalf("defence %d, want 450", rabbit.CurrentLevel(game.SkillDefence))
	}
	if rabbit.CurrentHitpoints() != 1903 {
		t.Fatalf("hp %d after reset, want 1903", rabbit.CurrentHitpoints())
	}
}

// --- Nechryael ---

func TestBatch5ANechryaelSummonAndSpawnLifecycle(t *testing.T) {
	h := batch5aNewHarness()
	p, sess := batch5aPlayer()
	nech := batch5aNPC(7278, game.Location{X: 3201, Y: 3200}, 100, nil)
	h.npcs = []*game.NPC{nech}
	method := &batch5aNechMethod{s: h.state}
	// Summon roll succeeds (randInt 0): no melee hit, a
	// death spawn beside the player, portal graphic, sound.
	h.randInts = []int{0, 0, 0, 0, 0, 0, 0, 0}
	method.Start(&nech.Mobile, &p.Mobile)
	if hits := method.Hits(&nech.Mobile, &p.Mobile); hits == nil || len(hits) != 0 {
		t.Fatalf("summon hits %v", hits)
	}
	spawns := h.state.batch5aLiveSpawns(nech)
	if len(spawns) != 1 {
		t.Fatalf("spawns %d", len(spawns))
	}
	spawn := spawns[0]
	if spawn.ID != batch5aDeathSpawnID || !spawn.IsMultiCombat() {
		t.Fatalf("spawn id %d multi %v", spawn.ID, spawn.IsMultiCombat())
	}
	if !p.Location().IsWithinDistance(spawn.Location(), 1) ||
		spawn.Location() == p.Location() {
		t.Fatalf("spawn at %v, player at %v", spawn.Location(), p.Location())
	}
	if len(h.graphics) != 1 || h.graphics[0] != batch5aPortalGraphic {
		t.Fatalf("graphics %v", h.graphics)
	}
	foundSound := false
	for _, sound := range sess.sounds {
		if sound[0] == batch5aSummonSound {
			foundSound = true
		}
	}
	if !foundSound {
		t.Fatalf("sounds %v", sess.sounds)
	}
	// It engages once registered, then leaves at 99 ticks.
	spawn.SetRegistered(true)
	h.runScheduled()
	if spawn.GetCombat().Target() != &p.Mobile {
		t.Fatal("spawn did not engage")
	}
	// Leash: a target more than 7 tiles away is dropped.
	p.SetLocation(game.Location{X: 3210, Y: 3200})
	h.runScheduled()
	if spawn.GetCombat().Target() != nil {
		t.Fatal("spawn kept a far target")
	}
	h.cycle = batch5aSpawnLifetimeTicks
	h.runScheduled()
	if len(h.removed) != 1 || h.removed[0] != spawn {
		t.Fatalf("removed %v", h.removed)
	}
	if len(h.state.batch5aLiveSpawns(nech)) != 0 {
		t.Fatal("spawn still live after leaving")
	}
}

func TestBatch5ANechryaelCapPierceAndRefusal(t *testing.T) {
	h := batch5aNewHarness()
	p, _ := batch5aPlayer()
	nech := batch5aNPC(8, game.Location{X: 3201, Y: 3200}, 100, nil)
	h.npcs = []*game.NPC{nech}
	// Two summons fill the cap; the third attack is melee.
	for i := 0; i < 2; i++ {
		h.randInts = []int{0, 0, 0, 0, 0, 0, 0, 0}
		if !h.state.batch5aMaybeSummon(nech, &p.Mobile) {
			t.Fatalf("summon %d refused", i)
		}
		h.npcs[len(h.npcs)-1].SetRegistered(true)
	}
	h.randInts = []int{0}
	if h.state.batch5aMaybeSummon(nech, &p.Mobile) {
		t.Fatal("third summon past the cap")
	}
	// A failed roll is a normal attack.
	nech2 := batch5aNPC(11, game.Location{X: 3202, Y: 3200}, 100, nil)
	h.randInts = []int{3}
	if h.state.batch5aMaybeSummon(nech2, &p.Mobile) {
		t.Fatal("summon on a failed roll")
	}
	// Death spawn hits pierce protection prayers.
	spawn := h.state.batch5aLiveSpawns(nech)[0]
	roll := &plugins.CombatHitRollEvent{
		Attacker: &spawn.Mobile, Target: &p.Mobile,
	}
	h.state.batch5aDeathSpawnPierces(roll)
	if !roll.BypassProtectionPrayer {
		t.Fatal("death spawn does not pierce")
	}
	// In single-way combat the player fighting the owner
	// cannot attack the spawn; in multi they can.
	p.GetCombat().Attack(&nech.Mobile)
	event := &plugins.CanAttackEvent{
		Attacker: &p.Mobile, Target: &spawn.Mobile,
	}
	h.state.batch5aRefuseSpawnWhileFightingOwner(event)
	if event.Allow == nil || *event.Allow {
		t.Fatalf("allow %v, want deny", event.Allow)
	}
	h.inMulti = true
	event.Allow = nil
	h.state.batch5aRefuseSpawnWhileFightingOwner(event)
	if event.Allow != nil {
		t.Fatal("refused in multi-combat")
	}
	// Not fighting the owner: no refusal.
	h.inMulti = false
	p.GetCombat().Reset()
	event.Allow = nil
	h.state.batch5aRefuseSpawnWhileFightingOwner(event)
	if event.Allow != nil {
		t.Fatal("refused while not fighting the owner")
	}
}

// --- EtchedFangs ---

func TestBatch5AEtchedFangsEtch(t *testing.T) {
	h := batch5aNewHarness()
	elder := &batch5aEtchedRecipes[0]
	araxyte := &batch5aEtchedRecipes[1]
	p, sess := batch5aPlayer()
	p.Skills().SetLevel(game.SkillCrafting, 90)
	// No chisel: the elder fang's message, no box item.
	batch5aGive(p, 0, elder.fang, 1)
	if !h.state.batch5aEtch(elder, p, 0) ||
		p.Inventory().ItemAt(0).ID() != elder.fang {
		t.Fatal("etched without a chisel")
	}
	if !sess.has("Etching an elder venator fang requires a chisel.") {
		t.Fatalf("messages %v strings %v", sess.messages, sess.strings)
	}
	// With a chisel at 84+: etched in place, with the box.
	batch5aGive(p, 1, batch5aChiselID, 1)
	if !h.state.batch5aEtch(elder, p, 0) ||
		p.Inventory().ItemAt(0).ID() != elder.etched {
		t.Fatal("elder fang not etched")
	}
	if !sess.has("You etch the elder venator fang.") {
		t.Fatalf("strings %v", sess.strings)
	}
	// Below the level: refused.
	p2, sess2 := batch5aPlayer()
	p2.Skills().SetLevel(game.SkillCrafting, 80)
	batch5aGive(p2, 0, araxyte.fang, 1)
	batch5aGive(p2, 1, batch5aChiselID, 1)
	h.state.batch5aEtch(araxyte, p2, 0)
	if p2.Inventory().ItemAt(0).ID() != araxyte.fang ||
		!sess2.has("You need a Crafting level of 86 to etch the araxyte fang.") {
		t.Fatalf("level refusal: messages %v", sess2.messages)
	}
	// Araxyte etch is silent (no message, no box).
	p2.Skills().SetLevel(game.SkillCrafting, 86)
	before := len(sess2.messages) + len(sess2.strings)
	h.state.batch5aEtch(araxyte, p2, 0)
	if p2.Inventory().ItemAt(0).ID() != araxyte.etched {
		t.Fatal("araxyte fang not etched")
	}
	if len(sess2.messages)+len(sess2.strings) != before {
		t.Fatalf("araxyte etch spoke: %v %v", sess2.messages, sess2.strings)
	}
	// Chisel on the fang is the Etch option.
	p3, _ := batch5aPlayer()
	p3.Skills().SetLevel(game.SkillCrafting, 90)
	batch5aGive(p3, 0, batch5aChiselID, 1)
	batch5aGive(p3, 1, elder.fang, 1)
	if !h.state.batch5aChiselOn(elder, batch5aBryoEvent(p3,
		batch5aChiselID, 0, elder.fang, 1)) ||
		p3.Inventory().ItemAt(1).ID() != elder.etched {
		t.Fatal("chisel-on did not etch")
	}
}

func TestBatch5AEtchedFangsCombine(t *testing.T) {
	h := batch5aNewHarness()
	elder := &batch5aEtchedRecipes[0]
	araxyte := &batch5aEtchedRecipes[1]
	// Rupture away from a bank refuses (near-bank unanswered
	// by default in the harness).
	p, sess := batch5aPlayer()
	p.Skills().SetLevel(game.SkillCrafting, 90)
	batch5aGive(p, 0, elder.etched, 1)
	batch5aGive(p, 1, elder.base, 1)
	if !h.state.batch5aEtchedCombine(elder, batch5aBryoEvent(p,
		elder.etched, 0, elder.base, 1)) {
		t.Fatal("combine not claimed")
	}
	if !sess.has("Creating a necklace of rupture requires you to be near a bank.") {
		t.Fatalf("strings %v", sess.strings)
	}
	if p.Inventory().GetAmount(elder.etched) != 1 {
		t.Fatal("fang consumed away from a bank")
	}
	// Near a bank: confirm chain, Yes crafts with 500 XP.
	h.nearBank = true
	xpBefore := p.Skills().Experience(game.SkillCrafting)
	h.state.batch5aEtchedCombine(elder, batch5aBryoEvent(p,
		elder.etched, 0, elder.base, 1))
	p.GetDialogueManager().Advance()
	p.GetDialogueManager().Advance()
	menu, ok := p.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if !ok || menu.GetTitle() != elder.title {
		t.Fatalf("menu %+v", p.GetDialogueManager().GetCurrent())
	}
	menu.Execute(game.DialogueOption(1))
	if p.Inventory().GetAmount(elder.product) != 1 ||
		p.Inventory().GetAmount(elder.etched) != 0 ||
		p.Inventory().GetAmount(elder.base) != 0 {
		t.Fatalf("inventory after craft: product %d etched %d base %d",
			p.Inventory().GetAmount(elder.product),
			p.Inventory().GetAmount(elder.etched),
			p.Inventory().GetAmount(elder.base))
	}
	if p.Skills().Experience(game.SkillCrafting) <= xpBefore {
		t.Fatal("no Crafting XP for the rupture")
	}
	// Rancour needs no bank; the unetched fang explains.
	p2, sess2 := batch5aPlayer()
	p2.Skills().SetLevel(game.SkillCrafting, 90)
	batch5aGive(p2, 0, araxyte.fang, 1)
	batch5aGive(p2, 1, araxyte.base, 1)
	if !h.state.batch5aUnetched(araxyte, batch5aBryoEvent(p2,
		araxyte.fang, 0, araxyte.base, 1)) ||
		!sess2.has("You need to etch the fang in order to use it to craft.") {
		t.Fatalf("unetched: strings %v", sess2.strings)
	}
	batch5aGive(p2, 0, araxyte.etched, 1)
	h.nearBank = false
	h.state.batch5aEtchedCombine(araxyte, batch5aBryoEvent(p2,
		araxyte.base, 1, araxyte.etched, 0))
	p2.GetDialogueManager().Advance()
	menu2, ok := p2.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	if !ok || menu2.GetTitle() != araxyte.title {
		t.Fatalf("menu %+v", p2.GetDialogueManager().GetCurrent())
	}
	menu2.Execute(game.DialogueOption(2)) // No.
	if p2.Inventory().GetAmount(araxyte.product) != 0 {
		t.Fatal("crafted after No")
	}
	h.state.batch5aEtchedCombine(araxyte, batch5aBryoEvent(p2,
		araxyte.etched, 0, araxyte.base, 1))
	p2.GetDialogueManager().Advance()
	menu2, _ = p2.GetDialogueManager().GetCurrent().(*game.OptionDialogue)
	menu2.Execute(game.DialogueOption(1))
	if p2.Inventory().GetAmount(araxyte.product) != 1 {
		t.Fatal("rancour not crafted")
	}
	// Restricted copies are refused.
	p3, sess3 := batch5aPlayer()
	p3.Skills().SetLevel(game.SkillCrafting, 90)
	p3.Inventory().SetItem(0, game.NewItemWithMeta(araxyte.etched, 1,
		map[string]json.RawMessage{game.ItemPresetMeta: json.RawMessage("true")}))
	batch5aGive(p3, 1, araxyte.base, 1)
	h.state.batch5aEtchedCombine(araxyte, batch5aBryoEvent(p3,
		araxyte.etched, 0, araxyte.base, 1))
	if !sess3.has(batch5aPresetText) ||
		p3.Inventory().GetAmount(araxyte.product) != 0 {
		t.Fatalf("restricted combine: messages %v", sess3.messages)
	}
}
