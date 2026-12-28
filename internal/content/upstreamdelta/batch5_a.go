// Phase 143 upstream delta batch 5 (worker A): five
// entries transcribed from tsps-main server/plugins/:
// Imps (npcs), BryophytasStaff (items, plus the
// PoweredStaff restricted/plainAmount/takePlain helpers it
// imports), PrifddinasRabbit (bosses), Nechryael (npcs)
// and EtchedFangs (items). Item/NPC ids are transcribed
// from upstream ItemIdentifiers/NpcIdentifiers; no cache
// gamevals are needed, so there is no
// SetDefinitionsBatch5A. No verbatim imports. Imps and
// BryophytasStaff carry no members flag upstream (F2P);
// the other three are members entries.
//
// Seam census (HEAD f214604): none of the five had Go
// handling (Nechryael appears only as a Slayer task name).
// The seams this file uses all exist: onCombatHitResolved
// with HitDamage.OnApplied, onServerStartup, the task
// manager, named item-on-item / item-action hooks,
// registerSpellRuneSource, the bank:item-op /
// bank:withdrawn-items custom events, entered-amount
// prompts, persistAttribute, registerArea (Process /
// PostLeave hooks), game.SetNpcRespawnTicks (the
// NpcDefinition.setRespawn form), the magic:thrall-attack
// emit, registerNpcCombatMethodProvider, Api.SpawnNpc /
// RemoveNpc, onCombatHitRoll's BypassProtectionPrayer,
// onCanAttack, Api.GetAreaManager().InMulti and
// Api.Core().Cycle(). World-player / world-NPC enumeration
// and region collision have no plugin-API accessor, so
// the exported SetBatch5AOnlinePlayers / SetBatch5ANpcs /
// SetBatch5ARegion setters are the coordinator wiring
// points (the batch2_a / batch4_b precedent).
//
// Wiring the coordinator must add (pluginwiring, in
// installPluginWorldSeams beside the batch 2/4 setters):
// SetBatch5ARegion(world.RegionManager()),
// SetBatch5AOnlinePlayers(func() []*game.Player { return
// world.Players().All() }) and
// SetBatch5ANpcs(world.NPCs().All). Unwired, those legs
// fail closed: imps never teleport (no landing tile, no
// seen-imps scan), death spawns are never summoned (no
// free tile beside the target, so the nechryael makes its
// normal melee attack instead), and the occupied-tile
// check sees no NPCs.
//
// Named gaps, fail-closed or degraded:
//   - No Go emitter for combat:magic-defence-roll,
//     magic:can-resurrect-thrall or magic:can-examine-npc
//     yet (the magic-defence roll is skipped in
//     combat_formulas.go; Monster Examine has no refusal
//     query; Resurrect thralls ask nothing before rising),
//     so the rabbit's Defence-based Magic defence, cave
//     thrall refusal and Monster Examine/Inspect refusal
//     are inert handlers answering the typed and map
//     payload shapes when those emitters land (the batch4_a
//     anchoring precedent). Hooks.ModifyDefenceRoll is not
//     chained instead: it carries no combat style, so
//     scaling there would also scale melee/ranged rolls.
//   - game.Area has no canFreeze hook, so the rabbit's
//     freeze immunity is its area Process clearing the
//     FREEZE timer every tick: a freeze holds it at most
//     one tick, and the first freeze still resets its
//     movement queue once (the FREEZE_IMMUNITY timer is
//     left, so repeat freezes do not re-reset the queue).
//     Walking under players needs no flag: dynamic
//     occupancy does not exist in Go, so players never
//     block NPCs. The combat:no-regen flag is set through
//     game.SetCombatFlag but nothing reads it; no NPC
//     hitpoints regeneration exists in Go to suppress, and
//     the 1-per-10-ticks regen below replaces it.
//   - The combat:bystander flag is likewise set on death
//     spawns but unread: a spawn's hits still mark the
//     target under attack, draw auto-retaliate and hold
//     logout, where upstream they do none of those. It is
//     always multi-combat, so it never single-combat-locks
//     the target.
//   - plugins.CanAttackEvent has no response field, so
//     refusing a death-spawn attack while fighting its
//     nechryael denies silently (CANT_ATTACK_IN_AREA,
//     interaction cancelled) instead of upstream's
//     ALREADY_UNDER_ATTACK spam line with the interaction
//     kept. No message is sent here: the hook also runs
//     for Retribution/scanner queries upstream excludes.
//   - The imp smokepuff uses game.SendGlobalGraphic,
//     whose viewable radius is 15 tiles, not upstream's
//     32; the area sound keeps its radius 10.
//   - league:near-bank has no Go answerer yet (the hunter
//     pouches and batch items_a ask it the same way), so
//     the Necklace of rupture combine always refuses as
//     away from a bank until that answer lands; the query
//     is emitted regardless.
//   - Go items are values, so bank Configure-Charges
//     re-locates the staff by bank tab/slot and a
//     withdrawn staff by id+charges in the inventory,
//     instead of upstream's object identity; a second
//     identical staff could take the top-up.
//   - Bryophyta's staff Uncharge and the Ultimate Ironman
//     death rule are unmodelled upstream too and stay so.
package upstreamdelta

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker A batch 5; batch5a-prefixed) ---

// Batch5ARegion is the region-collision surface the imp
// landing tiles and death-spawn free tiles read (upstream
// core.RegionManager). The world's *game.RegionManager
// satisfies it directly.
type Batch5ARegion interface {
	BlockedInArea(pos game.Location, area *game.PrivateArea) bool
	CanMoveInArea(startX, startY, endX, endY, level, xLength, yLength int, area *game.PrivateArea) bool
	IsWater(pos game.Location) bool
	IsRegionLoaded(regionID int) bool
}

type batch5aSpawnState struct {
	target  *game.Mobile
	leaves  int64
	joined  bool
	engaged bool
}

type batch5aState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager

	onlinePlayers func() []*game.Player
	npcs          func() []*game.NPC
	region        Batch5ARegion

	// Imps idle-roll bookkeeping (upstream ticks/nextRoll).
	impTicks    int64
	impNextRoll map[*game.NPC]int64
	impStarted  bool

	// Rabbit regeneration anchors (upstream lastRegen).
	rabbitLastRegen map[*game.NPC]int64

	// Nechryael death-spawn bookkeeping.
	spawnsOf   map[*game.NPC][]*game.NPC
	ownerOf    map[*game.NPC]*game.NPC
	spawnState map[*game.NPC]*batch5aSpawnState
	summoning  map[*game.Mobile]bool

	// Test seams; nil means the live route.
	scheduleFn    func(delay int, fn func() bool) bool
	randIntFn     func(n int) int
	randFloatFn   func() float64
	cycleFn       func() int64
	spawnFn       func(id int, loc game.Location) *game.NPC
	removeFn      func(npc *game.NPC) bool
	areaManagerFn func() plugins.AreaManagerQuery
	graphicFn     func(id, height int, loc game.Location, sourceArea *game.Area)
	areaSoundFn   func(opts game.PlayAreaSoundOptions)
}

func newBatch5aState() *batch5aState {
	return &batch5aState{
		impNextRoll:     map[*game.NPC]int64{},
		rabbitLastRegen: map[*game.NPC]int64{},
		spawnsOf:        map[*game.NPC][]*game.NPC{},
		ownerOf:         map[*game.NPC]*game.NPC{},
		spawnState:      map[*game.NPC]*batch5aSpawnState{},
		summoning:       map[*game.Mobile]bool{},
	}
}

var batch5a = newBatch5aState()

func (s *batch5aState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch5aState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetBatch5ARegion installs the region-collision surface
// (upstream core.RegionManager). The coordinator wiring
// must call it in installPluginWorldSeams; until then imp
// teleports and death-spawn summons fail closed.
func SetBatch5ARegion(region Batch5ARegion) { batch5a.region = region }

// SetBatch5AOnlinePlayers installs the online-player list
// the imp scan and chase read (upstream core.World player
// lookups). The coordinator wiring must call it in
// installPluginWorldSeams; until then no imp is seen and
// nobody chases.
func SetBatch5AOnlinePlayers(fn func() []*game.Player) {
	batch5a.onlinePlayers = fn
}

// SetBatch5ANpcs installs the world NPC list the imp scan
// and death-spawn occupied check read (upstream
// core.World.getNpcsNear). The coordinator wiring must
// call it in installPluginWorldSeams.
func SetBatch5ANpcs(fn func() []*game.NPC) { batch5a.npcs = fn }

// batch5aSchedule runs fn every delay ticks until it
// returns true, through the task manager. False when no
// scheduler is available (fail closed).
func (s *batch5aState) batch5aSchedule(delay int, fn func() bool) bool {
	if s.scheduleFn != nil {
		return s.scheduleFn(delay, fn)
	}
	if s.tasks == nil {
		return false
	}
	manager := s.tasks()
	if manager == nil {
		return false
	}
	manager.Schedule(game.NewTask(delay, func(int64) bool { return fn() }))
	return true
}

func (s *batch5aState) batch5aCanSchedule() bool {
	if s.scheduleFn != nil {
		return true
	}
	return s.tasks != nil && s.tasks() != nil
}

// batch5aRandInt is Misc.getRandom(n-1): 0..n-1.
func (s *batch5aState) batch5aRandInt(n int) int {
	if n <= 0 {
		return 0
	}
	if s.randIntFn != nil {
		return s.randIntFn(n)
	}
	return rand.IntN(n)
}

// batch5aRandFloat is Math.random(): 0 <= x < 1.
func (s *batch5aState) batch5aRandFloat() float64 {
	if s.randFloatFn != nil {
		return s.randFloatFn()
	}
	return rand.Float64()
}

// batch5aCycle is World.getProcessCycle().
func (s *batch5aState) batch5aCycle() int64 {
	if s.cycleFn != nil {
		return s.cycleFn()
	}
	if s.api != nil {
		return s.api.Core().Cycle()
	}
	return 0
}

func batch5aUnnoted() *plugins.ItemUseFilter {
	noted := false
	return &plugins.ItemUseFilter{Noted: &noted}
}

// batch5aSlotHolds reports whether inventory slot holds id
// with a positive amount.
func batch5aSlotHolds(p *game.Player, slot, id int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	held := p.Inventory().ItemAt(slot)
	return held.ID() == id && held.Amount() > 0
}

// batch5aFormatCount is toLocaleString("en-US").
func batch5aFormatCount(count int) string {
	digits := strconv.Itoa(count)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	var parts []string
	for len(digits) > 3 {
		parts = append([]string{digits[len(digits)-3:]}, parts...)
		digits = digits[:len(digits)-3]
	}
	parts = append([]string{digits}, parts...)
	if negative {
		return "-" + strings.Join(parts, ",")
	}
	return strings.Join(parts, ",")
}

// batch5aRestricted is PoweredStaff.restricted (EtchedFangs
// reads the same three meta flags directly): preset and
// other untradeable/unbankable copies never pay or craft.
func batch5aRestricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

const batch5aPresetText = "Preset items cannot be used for this."

// batch5aItemBoxOnly is the single object box with no End
// (the Bryophyta charge and etched-fang chains upstream).
func batch5aItemBoxOnly(p *game.Player, itemID int, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, itemID, text)))
		return
	}
	game.SendItemStatementDialogue(p, itemID, text)
}

// batch5aStatementBox is the single statement box with no
// End (EtchedFangs box without an item).
func batch5aStatementBox(p *game.Player, text string) {
	if p == nil {
		return
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, text)))
	}
}

// batch5aOptionAction adapts an option pick; the resume
// path delivers the 1-based child index.
type batch5aOptionAction struct {
	pick func(option int)
}

func (a batch5aOptionAction) ExecuteOption(option game.DialogueOption) {
	if a.pick != nil {
		a.pick(int(option))
	}
}

// batch5aAttrInt reads a numeric attribute (int in
// session, float64 after a JSON save round-trip).
func batch5aAttrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// batch5aMobileHitpoints is getHitpoints for either kind
// of mobile.
func batch5aMobileHitpoints(m *game.Mobile) int {
	if m == nil {
		return 0
	}
	if p := m.AsPlayer(); p != nil {
		return p.Skills().CurrentLevel(game.SkillHitpoints)
	}
	if npc := m.AsNPC(); npc != nil {
		return npc.CurrentHitpoints()
	}
	return 0
}

func init() {
	plugins.Register(ImpsPlugin)
	plugins.Register(BryophytasStaffPlugin)
	plugins.Register(PrifddinasRabbitPlugin)
	plugins.Register(NechryaelPlugin)
	plugins.Register(EtchedFangsPlugin)
}

// --- Imps ----------------------------------------------------------

const (
	batch5aImpID            = 5007 // Imp (IMP_2, gameval imp)
	batch5aSmokepuff        = 86
	batch5aSmokepuffHeight  = 124
	batch5aImpTeleportSound = 1931
	batch5aImpSoundRadius   = 10
	batch5aImpMinDistance   = 17
	batch5aImpMaxDistance   = 20
	batch5aImpTileAttempts  = 64
	batch5aImpIdleMinTicks  = 50
	batch5aImpIdleMaxTicks  = 200
	batch5aImpScanTicks     = 10
	batch5aImpViewRadius    = 15
	batch5aImpIdleChance    = 0.25
	batch5aImpHitChance     = 1.0 / 6.0
)

// ImpsPlugin is the Imps entry (F2P: no members flag
// upstream).
var ImpsPlugin = plugins.Plugin{
	Name:        "Imps",
	Description: "Imps teleport away in a puff of smoke, when hit and every 30-120 seconds.",
	Register: func(api *plugins.Api) {
		batch5a.attach(api)
		api.OnCombatHitResolved(batch5a.batch5aImpHitResolved)
		api.OnServerStartup(batch5a.batch5aImpStart)
	},
}

func batch5aIsImp(npc *game.NPC) bool {
	return npc != nil && npc.ID == batch5aImpID
}

// batch5aImpCanTeleport is upstream canTeleport.
func batch5aImpCanTeleport(npc *game.NPC) bool {
	return npc.IsRegistered() && npc.Visible &&
		npc.CurrentHitpoints() > 0 && !npc.Dying &&
		npc.PrivateArea() == nil
}

// batch5aImpLandingTile is upstream landingTile: a random
// loaded, unblocked, dry tile 17-20 tiles from from, or
// false. No region wired means no tile (fail closed).
func (s *batch5aState) batch5aImpLandingTile(from game.Location) (game.Location, bool) {
	if s.region == nil {
		return game.Location{}, false
	}
	for attempt := 0; attempt < batch5aImpTileAttempts; attempt++ {
		dx := -batch5aImpMaxDistance + s.batch5aRandInt(2*batch5aImpMaxDistance+1)
		dy := -batch5aImpMaxDistance + s.batch5aRandInt(2*batch5aImpMaxDistance+1)
		if max(absBatch5a(dx), absBatch5a(dy)) < batch5aImpMinDistance {
			continue
		}
		tile := game.Location{X: from.X + dx, Y: from.Y + dy, Z: from.Z}
		if !s.region.IsRegionLoaded(game.RegionIDForTile(tile.X, tile.Y)) {
			continue
		}
		if s.region.BlockedInArea(tile, nil) || s.region.IsWater(tile) {
			continue
		}
		return tile, true
	}
	return game.Location{}, false
}

func absBatch5a(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// batch5aImpFightingPlayers is upstream fightingPlayers.
func (s *batch5aState) batch5aImpFightingPlayers(npc *game.NPC) []*game.Player {
	if s.onlinePlayers == nil {
		return nil
	}
	var players []*game.Player
	for _, player := range s.onlinePlayers() {
		if player != nil && player.GetCombat().Target() == &npc.Mobile {
			players = append(players, player)
		}
	}
	return players
}

// batch5aImpChase is upstream chase: players whose fight
// the teleport dropped go after the imp again, unless they
// did something else that tick.
func (s *batch5aState) batch5aImpChase(npc *game.NPC, players []*game.Player) {
	if !batch5aImpCanTeleport(npc) {
		return
	}
	for _, player := range players {
		if !player.IsRegistered() ||
			player.Skills().CurrentLevel(game.SkillHitpoints) <= 0 ||
			player.GetCombat().Target() != nil {
			continue
		}
		if player.Teleporting() || player.GetCombat().Untargetable() ||
			player.MovementQueue().Size() > 0 {
			continue
		}
		player.GetCombat().Attack(&npc.Mobile)
	}
}

// batch5aSmokepuff is upstream smokepuff: the map anim on
// tile for nearby main-world players. SendGlobalGraphic's
// viewable radius is 15, not upstream's 32 (named gap).
func (s *batch5aState) batch5aSmokepuff(tile game.Location) {
	if s.graphicFn != nil {
		s.graphicFn(batch5aSmokepuff, batch5aSmokepuffHeight, tile, nil)
		return
	}
	game.SendGlobalGraphic(batch5aSmokepuff, batch5aSmokepuffHeight, 0, tile, nil)
}

// batch5aTeleportImp is upstream teleportImp: puff of
// smoke, sound, and the imp is elsewhere. Returns whether
// it moved.
func (s *batch5aState) batch5aTeleportImp(npc *game.NPC) bool {
	if !batch5aImpCanTeleport(npc) {
		return false
	}
	from := npc.Location()
	to, ok := s.batch5aImpLandingTile(from)
	if !ok {
		return false
	}
	chasers := s.batch5aImpFightingPlayers(npc)
	npc.GetCombat().Reset()
	npc.MovementQueue().Reset(true)
	npc.SetLocation(to)
	npc.NeedsPlacement = true
	if len(chasers) > 0 {
		s.batch5aSchedule(1, func() bool {
			s.batch5aImpChase(npc, chasers)
			return true
		})
	}
	s.batch5aSmokepuff(from)
	s.batch5aSmokepuff(to)
	opts := game.PlayAreaSoundOptions{
		SoundID: batch5aImpTeleportSound,
		X:       from.X, Y: from.Y, Level: from.Z,
		Loops: 1, Radius: batch5aImpSoundRadius, Source: npc,
	}
	if s.areaSoundFn != nil {
		s.areaSoundFn(opts)
	} else {
		game.PlayAreaSound(opts)
	}
	return true
}

// batch5aImpIdleDelay is upstream idleDelay: 50-200 ticks,
// uniformly.
func (s *batch5aState) batch5aImpIdleDelay() int64 {
	span := batch5aImpIdleMaxTicks - batch5aImpIdleMinTicks + 1
	return int64(batch5aImpIdleMinTicks +
		int(s.batch5aRandFloat()*float64(span)))
}

// batch5aImpDamageLanded is upstream damageLanded.
func (s *batch5aState) batch5aImpDamageLanded(npc *game.NPC, taken int) {
	if taken > 0 && npc.CurrentHitpoints() > 0 &&
		s.batch5aRandFloat() < batch5aImpHitChance {
		s.batch5aTeleportImp(npc)
	}
}

// batch5aImpHitResolved is upstream hitResolved: each
// damaging hit on an imp rolls on the tick its damage
// lands.
func (s *batch5aState) batch5aImpHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if !batch5aIsImp(npc) {
		return
	}
	hit, ok := event.Hit.(*game.PendingHit)
	if !ok || hit == nil {
		return
	}
	for _, damage := range hit.Hits() {
		if damage != nil && damage.Damage() > 0 {
			damage.OnApplied(func(taken int) {
				s.batch5aImpDamageLanded(npc, taken)
			})
		}
	}
}

// batch5aImpScan is upstream scan: the idle roll, for the
// imps players can see.
func (s *batch5aState) batch5aImpScan() {
	s.impTicks += batch5aImpScanTicks
	if s.onlinePlayers == nil || s.npcs == nil {
		return
	}
	seen := map[*game.NPC]bool{}
	var order []*game.NPC
	players := s.onlinePlayers()
	for _, npc := range s.npcs() {
		if !batch5aIsImp(npc) || !npc.IsRegistered() || !npc.Visible ||
			npc.PrivateArea() != nil {
			continue
		}
		for _, player := range players {
			if player == nil || player.PrivateArea() != nil {
				continue
			}
			if player.Location().IsWithinDistance(npc.Location(),
				batch5aImpViewRadius) {
				if !seen[npc] {
					seen[npc] = true
					order = append(order, npc)
				}
				break
			}
		}
	}
	for _, npc := range order {
		due, known := s.impNextRoll[npc]
		if !known {
			s.impNextRoll[npc] = s.impTicks + s.batch5aImpIdleDelay()
			continue
		}
		if s.impTicks < due {
			continue
		}
		s.impNextRoll[npc] = s.impTicks + s.batch5aImpIdleDelay()
		if s.batch5aRandFloat() < batch5aImpIdleChance {
			s.batch5aTeleportImp(npc)
		}
	}
}

// batch5aImpStart is upstream start: the repeating scan
// task. Without a scheduler the idle roll never runs; the
// hit roll still works.
func (s *batch5aState) batch5aImpStart(*plugins.ServerLifecycleEvent) {
	if s.impStarted {
		return
	}
	s.impStarted = s.batch5aSchedule(batch5aImpScanTicks, func() bool {
		s.batch5aImpScan()
		return false
	})
}

// --- BryophytasStaff -----------------------------------------------

const (
	batch5aBryoChargedID   = 22370 // Bryophyta's staff
	batch5aBryoUnchargedID = 22368 // Bryophyta's staff (uncharged)
	batch5aNatureRuneID    = 561   // Nature rune

	batch5aBryoMaxCharges     = 1000
	batch5aBryoChargesKey     = "bryophytas-staff:charges"
	batch5aBryoSaveChance     = 15
	batch5aBryoSaveMessage    = "Your staff saved you a nature rune."
	batch5aBryoWithdrawalAttr = "bryophytas-staff:withdrawal-charges"
	batch5aBryoConfigureOp    = 9
)

// BryophytasStaffPlugin is the BryophytasStaff entry (F2P:
// no members flag upstream).
var BryophytasStaffPlugin = plugins.Plugin{
	Name:        "BryophytasStaff",
	Description: "Bryophyta's staff: charged with up to 1,000 nature runes, Check, bank Configure-Charges, and worn it pays spells' nature runes with a 1/15 chance to save one.",
	Register: func(api *plugins.Api) {
		batch5a.attach(api)
		api.PersistAttribute(batch5aBryoWithdrawalAttr, 0)
		api.OnItemActionNamed("Bryophyta's staff",
			map[string]plugins.ItemActionHandler{
				"Check": batch5a.batch5aBryoCheck,
			}, nil)
		api.OnItemActionNamed("Bryophyta's staff (uncharged)",
			map[string]plugins.ItemActionHandler{
				"Check": batch5a.batch5aBryoCheck,
			}, nil)
		api.OnItemOnItemNamed("Nature rune", "Bryophyta's staff",
			batch5a.batch5aBryoChargeWithRunes, batch5aUnnoted())
		api.OnItemOnItemNamed("Nature rune", "Bryophyta's staff (uncharged)",
			batch5a.batch5aBryoChargeWithRunes, batch5aUnnoted())
		api.RegisterSpellRuneSource(batch5aBryoRuneSource{s: batch5a})
		api.OnCustomEvent(game.BankItemOpEventName,
			batch5a.batch5aBryoBankItemOp)
		api.OnCustomEvent(game.BankWithdrawnItemsEventName,
			batch5a.batch5aBryoWithdrawn)
	},
}

func batch5aIsBryoStaff(id int) bool {
	return id == batch5aBryoChargedID || id == batch5aBryoUnchargedID
}

// batch5aBryoCharges is upstream charges: only the charged
// staff holds charges, clamped to the cap.
func batch5aBryoCharges(item game.Item) int {
	if item.ID() != batch5aBryoChargedID {
		return 0
	}
	raw, ok := item.GetMetaValue(batch5aBryoChargesKey)
	if !ok {
		return 0
	}
	var saved float64
	if err := json.Unmarshal(raw, &saved); err != nil ||
		math.IsNaN(saved) || math.IsInf(saved, 0) {
		return 0
	}
	value := int(math.Floor(saved))
	if value < 0 {
		return 0
	}
	if value > batch5aBryoMaxCharges {
		return batch5aBryoMaxCharges
	}
	return value
}

// batch5aBryoSetCharges is upstream setCharges: stores the
// charges and swaps between the charged and uncharged
// staff to match, on a copy the caller writes back.
func batch5aBryoSetCharges(item game.Item, amount int) game.Item {
	left := amount
	if left < 0 {
		left = 0
	}
	if left > batch5aBryoMaxCharges {
		left = batch5aBryoMaxCharges
	}
	if left > 0 {
		item.SetMetaValue(batch5aBryoChargesKey,
			json.RawMessage(strconv.Itoa(left)))
		item.SetID(batch5aBryoChargedID)
	} else {
		item.SetMetaValue(batch5aBryoChargesKey, nil)
		item.SetID(batch5aBryoUnchargedID)
	}
	return item
}

// batch5aPlainAmount is PoweredStaff.plainAmount: how many
// of id can pay for a charge (the unrestricted copies).
func batch5aPlainAmount(p *game.Player, id int) int {
	total := 0
	for _, item := range p.Inventory().Items() {
		if item.ID() == id && !batch5aRestricted(item) {
			total += item.Amount()
		}
	}
	return total
}

// batch5aTakePlain is PoweredStaff.takePlain: takes amount
// of id from its unrestricted copies.
func batch5aTakePlain(p *game.Player, id, amount int) {
	left := amount
	for slot, item := range p.Inventory().Items() {
		if left <= 0 {
			return
		}
		if item.ID() != id || batch5aRestricted(item) {
			continue
		}
		taken := min(left, item.Amount())
		p.Inventory().DeleteAtSlot(slot, taken, false)
		left -= taken
	}
}

// batch5aBryoChargeWithRunes is upstream chargeWithRunes:
// every nature rune held goes in at once, no amount
// prompt.
func (s *batch5aState) batch5aBryoChargeWithRunes(event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	var staffSlot int
	var runes game.Item
	switch {
	case batch5aIsBryoStaff(event.UsedItemID) &&
		event.UsedWithItemID == batch5aNatureRuneID:
		staffSlot, runes = event.UsedItemSlot, event.UsedWithItem
	case batch5aIsBryoStaff(event.UsedWithItemID) &&
		event.UsedItemID == batch5aNatureRuneID:
		staffSlot, runes = event.UsedWithItemSlot, event.UsedItem
	default:
		return false
	}
	if p.Inventory() == nil {
		return false
	}
	staff := p.Inventory().ItemAt(staffSlot)
	if !batch5aIsBryoStaff(staff.ID()) || staff.Amount() <= 0 {
		return false
	}
	if batch5aRestricted(runes) {
		p.SendMessage(batch5aPresetText)
		return true
	}
	before := batch5aBryoCharges(staff)
	added := min(batch5aBryoMaxCharges-before,
		batch5aPlainAmount(p, batch5aNatureRuneID))
	if added <= 0 {
		p.SendMessage("Your Bryophyta's staff is already fully charged.")
		return true
	}
	batch5aTakePlain(p, batch5aNatureRuneID, added)
	staff = batch5aBryoSetCharges(staff, before+added)
	p.Inventory().SetItem(staffSlot, staff)
	p.Inventory().RefreshItems()
	batch5aItemBoxOnly(p, batch5aBryoChargedID, fmt.Sprintf(
		"Your Bryophyta's staff now has %s charges.",
		batch5aFormatCount(batch5aBryoCharges(staff))))
	return true
}

// batch5aBryoCheck is upstream check.
func (s *batch5aState) batch5aBryoCheck(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil ||
		!batch5aIsBryoStaff(event.ItemID) {
		return false
	}
	p := event.Player
	var item game.Item
	if event.InterfaceID == game.EquipmentInventoryInterfaceID {
		if p.Equipment() == nil {
			return false
		}
		item = p.Equipment().ItemAt(event.Slot)
	} else {
		if p.Inventory() == nil {
			return false
		}
		item = p.Inventory().ItemAt(event.Slot)
	}
	if item.ID() != event.ItemID || !item.IsValid() {
		return false
	}
	p.SendMessage(fmt.Sprintf("Your Bryophyta's staff has %s charges remaining.",
		batch5aFormatCount(batch5aBryoCharges(item))))
	return true
}

// batch5aBryoWornStaff is upstream wornStaff.
func batch5aBryoWornStaff(p *game.Player) (game.Item, bool) {
	if p == nil || p.Equipment() == nil {
		return game.NewItem(-1, 0), false
	}
	item := p.Equipment().ItemAt(game.WeaponSlot)
	return item, item.ID() == batch5aBryoChargedID
}

// batch5aBryoRuneSource is the registerSpellRuneSource
// pair (covers/spend): the worn, charged staff pays a
// spell's nature runes, never part of them, with a 1/15
// chance to save one charge.
type batch5aBryoRuneSource struct{ s *batch5aState }

func (r batch5aBryoRuneSource) Check(p *game.Player, missing []game.Item) bool {
	staff, ok := batch5aBryoWornStaff(p)
	if !ok {
		return false
	}
	left := batch5aBryoCharges(staff)
	if left <= 0 {
		return false
	}
	for _, item := range missing {
		if item.ID() != batch5aNatureRuneID || item.Amount() > left {
			return false
		}
	}
	return true
}

func (r batch5aBryoRuneSource) Consume(p *game.Player, missing []game.Item) {
	if !r.Check(p, missing) {
		return
	}
	staff, _ := batch5aBryoWornStaff(p)
	cost := 0
	for _, item := range missing {
		cost += item.Amount()
	}
	saved := int(r.s.batch5aRandFloat()*batch5aBryoSaveChance) == 0
	spent := cost
	if saved {
		spent = cost - 1
	}
	staff = batch5aBryoSetCharges(staff, batch5aBryoCharges(staff)-spent)
	p.Equipment().SetItem(game.WeaponSlot, staff)
	p.Equipment().RefreshItems()
	if saved {
		p.SendMessage(batch5aBryoSaveMessage)
	}
}

// batch5aBryoLiveBankSlot is upstream liveBankSlot, by
// tab/slot instead of object identity (named gap).
func batch5aBryoLiveBankSlot(p *game.Player, tab, slot int) bool {
	if !game.BankIsOpen(p) || tab < 0 || tab >= game.BankSearchTabIndex {
		return false
	}
	bank := p.Bank(tab)
	if bank == nil {
		return false
	}
	item := bank.ItemAt(slot)
	return item.ID() == batch5aBryoChargedID && item.Amount() == 1
}

// batch5aBryoBankItemOp is upstream bankItemOp:
// Configure-Charges on the banked staff.
func (s *batch5aState) batch5aBryoBankItemOp(payload any) {
	event, ok := payload.(*game.BankItemOpEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Op != batch5aBryoConfigureOp ||
		event.Item.ID() != batch5aBryoChargedID {
		return
	}
	event.Handled = true
	p, tab, slot := event.Player, event.Tab, event.Slot
	if !batch5aBryoLiveBankSlot(p, tab, slot) {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(amount int) {
			if !batch5aBryoLiveBankSlot(p, tab, slot) || amount < 0 {
				return
			}
			p.SetAttribute(batch5aBryoWithdrawalAttr,
				min(batch5aBryoMaxCharges, amount))
		},
	})
	if p.Session != nil {
		if sender, ok := p.Session.(interface {
			SendEnterAmountPrompt(string)
		}); ok {
			sender.SendEnterAmountPrompt(fmt.Sprintf(
				"How many charges would you like the item to have on withdrawal? (0 - %s)",
				batch5aFormatCount(batch5aBryoMaxCharges)))
		}
	}
}

// batch5aBryoTakeBankedRunes is upstream takeBankedRunes:
// up to wanted nature runes from the bank's tabs (not the
// search tab).
func batch5aBryoTakeBankedRunes(p *game.Player, wanted int) int {
	taken := 0
	for tab := 0; tab < game.BankSearchTabIndex && taken < wanted; tab++ {
		bank := p.Bank(tab)
		if bank == nil {
			continue
		}
		amount := min(wanted-taken, bank.GetAmount(batch5aNatureRuneID))
		if amount <= 0 {
			continue
		}
		bank.DeleteNumber(batch5aNatureRuneID, amount)
		taken += amount
	}
	return taken
}

// batch5aBryoWithdrawn is upstream withdrawn: a withdrawn
// charged staff is charged from the banked nature runes
// up to the configured amount. The staff is re-located by
// id+charges (named gap).
func (s *batch5aState) batch5aBryoWithdrawn(payload any) {
	event, ok := payload.(*game.BankWithdrawnItemsEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	target := min(batch5aBryoMaxCharges,
		batch5aAttrInt(p, batch5aBryoWithdrawalAttr))
	if target <= 0 || !game.BankIsOpen(p) || p.Inventory() == nil {
		return
	}
	usedSlots := map[int]bool{}
	changed := false
	for _, withdrawn := range event.Items {
		if withdrawn.ID() != batch5aBryoChargedID {
			continue
		}
		slot := -1
		for i, item := range p.Inventory().Items() {
			if usedSlots[i] {
				continue
			}
			if item.ID() == batch5aBryoChargedID &&
				batch5aBryoCharges(item) == batch5aBryoCharges(withdrawn) {
				slot = i
				break
			}
		}
		if slot < 0 {
			continue
		}
		usedSlots[slot] = true
		staff := p.Inventory().ItemAt(slot)
		before := batch5aBryoCharges(staff)
		if before >= target {
			continue
		}
		taken := batch5aBryoTakeBankedRunes(p, target-before)
		if taken > 0 {
			staff = batch5aBryoSetCharges(staff, before+taken)
			p.Inventory().SetItem(slot, staff)
			changed = true
		}
		if before+taken < target {
			p.SendMessage(fmt.Sprintf(
				"<col=ff3045>You did not have enough resources to charge your Bryophyta's staff up to %d.",
				target))
		}
	}
	if changed {
		p.Inventory().RefreshItems()
	}
}

// --- PrifddinasRabbit ----------------------------------------------

const (
	batch5aRabbitID           = 9118 // Rabbit (RABBIT_12, cache caerbannog)
	batch5aRabbitRespawnTicks = 36000
	batch5aRabbitRegenTicks   = 10
	batch5aRabbitNoRegenFlag  = "combat:no-regen"
	batch5aRabbitExamineRef   = "A strange magic stops your spell from casting."
	batch5aRabbitThrallRef    = "You can't resurrect a thrall here."
)

// The cave's walkable floor bounds (upstream CAVE).
const (
	batch5aCaveMinX = 3291
	batch5aCaveMaxX = 3300
	batch5aCaveMinY = 12574
	batch5aCaveMaxY = 12583
	batch5aCaveZ    = 0
)

// Batch5AMagicDefenceRollRequest is the
// "combat:magic-defence-roll" payload ({ attacker, target,
// defenceRoll } upstream). No Go emitter yet (named gap).
type Batch5AMagicDefenceRollRequest struct {
	Attacker    *game.Mobile
	Target      *game.Mobile
	DefenceRoll int
}

// Batch5ACanResurrectThrallRequest is the
// "magic:can-resurrect-thrall" payload ({ player, refusal }
// upstream). No Go emitter yet (named gap).
type Batch5ACanResurrectThrallRequest struct {
	Player  *game.Player
	Refusal string
}

// Batch5ACanExamineNpcRequest is the "magic:can-examine-npc"
// payload ({ player, npc, refusal } upstream). No Go
// emitter yet (named gap).
type Batch5ACanExamineNpcRequest struct {
	Player  *game.Player
	NPC     *game.NPC
	Refusal string
}

// PrifddinasRabbitPlugin is the PrifddinasRabbit entry
// (members).
var PrifddinasRabbitPlugin = plugins.Plugin{
	Name:        "PrifddinasRabbit",
	Description: "The Prifddinas rabbit in the Elven rabbit cave: its 6-hour respawn, Defence-based Magic defence, slow regeneration, walking under players, no thralls, freeze and Monster Examine immunity, and the reset when a player leaves.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5a.attach(api)
		api.OnServerStartup(batch5a.batch5aRabbitSetRespawn)
		api.OnCustomEvent("combat:magic-defence-roll",
			batch5a.batch5aRabbitMagicDefenceRoll)
		api.OnCustomEvent("magic:can-resurrect-thrall",
			batch5a.batch5aRabbitRefuseThrall)
		api.OnCustomEvent(game.ThrallAttackEventName,
			batch5a.batch5aRabbitThrallAttack)
		api.OnCustomEvent("magic:can-examine-npc",
			batch5a.batch5aRabbitRefuseExamine)
		api.RegisterArea(batch5a.batch5aRabbitCave())
	},
}

func batch5aIsRabbit(npc *game.NPC) bool {
	return npc != nil && npc.ID == batch5aRabbitID
}

func batch5aInCave(loc game.Location) bool {
	return loc.Z == batch5aCaveZ &&
		loc.X >= batch5aCaveMinX && loc.X <= batch5aCaveMaxX &&
		loc.Y >= batch5aCaveMinY && loc.Y <= batch5aCaveMaxY
}

// batch5aRabbitSetRespawn is upstream setRespawn.
func (s *batch5aState) batch5aRabbitSetRespawn(*plugins.ServerLifecycleEvent) {
	game.SetNpcRespawnTicks(batch5aRabbitID, batch5aRabbitRespawnTicks)
}

// batch5aRabbitMagicDefenceRoll is upstream
// magicDefenceRoll: (Magic + 9) becomes (Defence + 9),
// scaled so a handler that already changed the roll keeps
// its share. Both the typed payload and the upstream map
// shape are answered; no Go emitter yet (named gap).
func (s *batch5aState) batch5aRabbitMagicDefenceRoll(payload any) {
	scale := func(npc *game.NPC, roll int) int {
		magic := npc.CurrentLevel(game.SkillMagic) + 9
		defence := npc.CurrentLevel(game.SkillDefence) + 9
		if magic == 0 {
			return roll
		}
		return roll * defence / magic
	}
	switch event := payload.(type) {
	case *Batch5AMagicDefenceRollRequest:
		if event == nil || event.Target == nil {
			return
		}
		if npc := event.Target.AsNPC(); batch5aIsRabbit(npc) {
			event.DefenceRoll = scale(npc, event.DefenceRoll)
		}
	case map[string]any:
		target, _ := event["target"].(*game.Mobile)
		if target == nil {
			return
		}
		npc := target.AsNPC()
		if !batch5aIsRabbit(npc) {
			return
		}
		switch roll := event["defenceRoll"].(type) {
		case int:
			event["defenceRoll"] = scale(npc, roll)
		case float64:
			event["defenceRoll"] = scale(npc, int(roll))
		}
	}
}

// batch5aRabbitRefuseThrall is upstream refuseThrall. No
// Go emitter yet (named gap).
func (s *batch5aState) batch5aRabbitRefuseThrall(payload any) {
	switch event := payload.(type) {
	case *Batch5ACanResurrectThrallRequest:
		if event != nil && event.Player != nil &&
			batch5aInCave(event.Player.Location()) {
			event.Refusal = batch5aRabbitThrallRef
		}
	case map[string]any:
		player, _ := event["player"].(*game.Player)
		if player != nil && batch5aInCave(player.Location()) {
			event["refusal"] = batch5aRabbitThrallRef
		}
	}
}

// batch5aRabbitThrallAttack is upstream thrallAttack: the
// thrall still attacks; no hit lands.
func (s *batch5aState) batch5aRabbitThrallAttack(payload any) {
	switch event := payload.(type) {
	case *game.ThrallAttackPayload:
		if event != nil && event.Target != nil &&
			batch5aIsRabbit(event.Target.NPC()) {
			event.Cancelled = true
		}
	case map[string]any:
		target, _ := event["target"].(*game.Mobile)
		if target != nil && batch5aIsRabbit(target.AsNPC()) {
			event["cancelled"] = true
		}
	}
}

// batch5aRabbitRefuseExamine is upstream refuseExamine.
// No Go emitter yet (named gap).
func (s *batch5aState) batch5aRabbitRefuseExamine(payload any) {
	switch event := payload.(type) {
	case *Batch5ACanExamineNpcRequest:
		if event != nil && batch5aIsRabbit(event.NPC) {
			event.Refusal = batch5aRabbitExamineRef
		}
	case map[string]any:
		npc, _ := event["npc"].(*game.NPC)
		if batch5aIsRabbit(npc) {
			event["refusal"] = batch5aRabbitExamineRef
		}
	}
}

// batch5aRabbitRegenerate is upstream regenerate: 1
// Hitpoint per 10 ticks, counted from the game cycle so
// ticks it wasn't processed still count.
func (s *batch5aState) batch5aRabbitRegenerate(npc *game.NPC) {
	if !game.HasCombatFlag(&npc.Mobile, batch5aRabbitNoRegenFlag) {
		game.SetCombatFlag(&npc.Mobile, batch5aRabbitNoRegenFlag, true)
	}
	now := s.batch5aCycle()
	since, known := s.rabbitLastRegen[npc]
	if !known {
		s.rabbitLastRegen[npc] = now
		return
	}
	steps := (now - since) / batch5aRabbitRegenTicks
	if steps <= 0 {
		return
	}
	s.rabbitLastRegen[npc] = since + steps*batch5aRabbitRegenTicks
	hitpoints := npc.CurrentHitpoints()
	maxHitpoints := npc.Definition().Hitpoints()
	if hitpoints > 0 && hitpoints < maxHitpoints {
		npc.SetHitpoints(min(maxHitpoints, hitpoints+int(steps)))
	}
}

// batch5aRabbitReset is upstream resetRabbit: levels back
// to its own, fight dropped, Hitpoints stay.
func batch5aRabbitReset(npc *game.NPC) {
	npc.GetCombat().Reset()
	for _, skill := range []int{
		game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillRanged, game.SkillMagic,
	} {
		npc.SetCurrentLevels(skill, npc.MaxLevel(skill))
	}
}

// batch5aRabbitCave is upstream createCave: the Elven
// rabbit cave area. Freeze immunity is the Process timer
// clear (named gap); walking under players is Go's
// no-dynamic-occupancy degeneration.
func (s *batch5aState) batch5aRabbitCave() *game.Area {
	area := game.NewArea("Elven rabbit cave", []game.Boundary{
		game.NewBoundary(batch5aCaveMinX, batch5aCaveMaxX,
			batch5aCaveMinY, batch5aCaveMaxY, batch5aCaveZ),
	})
	area.ProcessHook = func(actor game.AreaActor) {
		npc := actor.AsNPC()
		if !batch5aIsRabbit(npc) {
			return
		}
		npc.GetTimers().Cancel(game.TimerKeyFreeze)
		s.batch5aRabbitRegenerate(npc)
	}
	area.PostLeaveHook = func(actor game.AreaActor, _ bool) {
		player := actor.AsPlayer()
		if player == nil {
			return
		}
		playersLeft := 0
		for _, other := range area.GetPlayers() {
			if other != player {
				playersLeft++
			}
		}
		for _, npc := range area.GetNPCs() {
			if !batch5aIsRabbit(npc) || npc.CurrentHitpoints() <= 0 {
				continue
			}
			if npc.GetCombat().Target() == &player.Mobile ||
				playersLeft == 0 {
				batch5aRabbitReset(npc)
			}
		}
	}
	return area
}

// --- Nechryael -----------------------------------------------------

const (
	batch5aDeathSpawnID       = 10 // Death spawn
	batch5aSummonAnimation    = 1529
	batch5aSummonSound        = 2418
	batch5aPortalGraphic      = 333
	batch5aPortalHeight       = 92
	batch5aMaxSpawns          = 2
	batch5aSummonOneIn        = 6
	batch5aSpawnLifetimeTicks = 99
	batch5aSpawnLeashTiles    = 7
	batch5aBystanderFlag      = "combat:bystander"
)

// batch5aNechryaelIDs is upstream NECHRYAEL_NAMES resolved:
// NECHRYAEL, NECHRYAEL_2, GREATER_NECHRYAEL,
// GREATER_NECHRYAEL_2.
var batch5aNechryaelIDs = []int{8, 11, 7278, 11240}

// Beside offsets, upstream BESIDE.
var batch5aBeside = [][2]int{
	{-1, 0}, {1, 0}, {0, -1}, {0, 1},
	{-1, -1}, {1, -1}, {-1, 1}, {1, 1},
}

// NechryaelPlugin is the Nechryael entry (members).
var NechryaelPlugin = plugins.Plugin{
	Name:        "Nechryael",
	Description: "Lets nechryael and greater nechryael summon up to two death spawns that hit through protection prayers and leave after a minute.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5a.attach(api)
		api.RegisterNpcCombatMethodProvider(batch5aNechryaelIDs,
			func(*game.NPC) any {
				return &batch5aNechMethod{s: batch5a}
			})
		api.OnCombatHitRoll(batch5a.batch5aDeathSpawnPierces)
		api.OnCanAttack(batch5a.batch5aRefuseSpawnWhileFightingOwner)
	},
}

// batch5aSpawnAlive is upstream alive.
func batch5aSpawnAlive(npc *game.NPC) bool {
	return npc != nil && npc.IsRegistered() && npc.CurrentHitpoints() > 0
}

// batch5aSpawnGone is upstream gone: dead, or out of the
// world after joining it. A pruned spawn (no state) is
// gone.
func (s *batch5aState) batch5aSpawnGone(spawn *game.NPC) bool {
	state := s.spawnState[spawn]
	if state == nil {
		return true
	}
	if spawn.CurrentHitpoints() <= 0 {
		return true
	}
	if spawn.IsRegistered() {
		state.joined = true
		return false
	}
	return state.joined
}

// batch5aLiveSpawns is upstream liveSpawns.
func (s *batch5aState) batch5aLiveSpawns(nechryael *game.NPC) []*game.NPC {
	var live []*game.NPC
	for _, spawn := range s.spawnsOf[nechryael] {
		if !s.batch5aSpawnGone(spawn) {
			live = append(live, spawn)
		}
	}
	s.spawnsOf[nechryael] = live
	return live
}

func batch5aIsDeathSpawn(npc *game.NPC) bool {
	return npc != nil && npc.ID == batch5aDeathSpawnID
}

// batch5aSpawnOccupied is upstream occupied.
func (s *batch5aState) batch5aSpawnOccupied(tile game.Location,
	area *game.PrivateArea) bool {
	if s.npcs == nil {
		return false
	}
	for _, npc := range s.npcs() {
		if npc == nil || npc.PrivateArea() != area {
			continue
		}
		if batch5aSpawnAlive(npc) && npc.Location() == tile {
			return true
		}
	}
	return false
}

// batch5aFreeTileBeside is upstream freeTileBeside: a
// random open tile of the eight beside the target, one
// step from it. No region wired means no tile (fail
// closed: the summon becomes a normal attack).
func (s *batch5aState) batch5aFreeTileBeside(target *game.Mobile) (game.Location, bool) {
	if s.region == nil {
		return game.Location{}, false
	}
	at := target.Location()
	area := target.PrivateArea()
	offsets := append([][2]int(nil), batch5aBeside...)
	for i := len(offsets) - 1; i > 0; i-- {
		j := s.batch5aRandInt(i + 1)
		offsets[i], offsets[j] = offsets[j], offsets[i]
	}
	for _, offset := range offsets {
		tile := game.Location{X: at.X + offset[0], Y: at.Y + offset[1], Z: at.Z}
		reachable := s.region.CanMoveInArea(at.X, at.Y, tile.X, tile.Y,
			at.Z, 1, 1, area)
		if !s.region.BlockedInArea(tile, area) && reachable &&
			!s.batch5aSpawnOccupied(tile, area) {
			return tile, true
		}
	}
	return game.Location{}, false
}

// batch5aSummon is upstream summon.
func (s *batch5aState) batch5aSummon(nechryael *game.NPC, target *game.Mobile) bool {
	if !s.batch5aCanSchedule() {
		return false
	}
	tile, ok := s.batch5aFreeTileBeside(target)
	if !ok {
		return false
	}
	var spawn *game.NPC
	if s.spawnFn != nil {
		spawn = s.spawnFn(batch5aDeathSpawnID, tile)
	} else if s.api != nil {
		spawn = s.api.SpawnNpc(batch5aDeathSpawnID, tile, nil)
	}
	if spawn == nil {
		return false
	}
	spawn.SetSkipDefaultRespawn(true)
	spawn.SetMultiCombat(true)
	game.SetCombatFlag(&spawn.Mobile, batch5aBystanderFlag, true)
	spawn.MovementCoordinator().SetRadius(0)
	if area := target.PrivateArea(); area != nil {
		area.Add(spawn)
	}
	s.spawnState[spawn] = &batch5aSpawnState{
		target: target,
		leaves: s.batch5aCycle() + batch5aSpawnLifetimeTicks,
	}
	s.spawnsOf[nechryael] = append(s.batch5aLiveSpawns(nechryael), spawn)
	s.ownerOf[spawn] = nechryael
	nechryael.PerformAnimation(batch5aSummonAnimation, 0)
	if player := target.AsPlayer(); player != nil {
		game.SendSoundEffect(player, batch5aSummonSound, 1, 0, 255)
	}
	var sourceArea *game.Area
	if target.PrivateArea() != nil {
		sourceArea = target.Area()
	}
	if s.graphicFn != nil {
		s.graphicFn(batch5aPortalGraphic, batch5aPortalHeight, tile, sourceArea)
	} else {
		game.SendGlobalGraphic(batch5aPortalGraphic, batch5aPortalHeight,
			0, tile, sourceArea)
	}
	s.batch5aSchedule(1, func() bool {
		return !s.batch5aTickDeathSpawn(spawn)
	})
	return true
}

// batch5aMaybeSummon is upstream maybeSummon: the summon
// roll on a nechryael's attack against a player, while it
// has room for a spawn.
func (s *batch5aState) batch5aMaybeSummon(nechryael *game.NPC,
	target *game.Mobile) bool {
	if target == nil || target.AsPlayer() == nil ||
		len(s.batch5aLiveSpawns(nechryael)) >= batch5aMaxSpawns {
		return false
	}
	if s.batch5aRandInt(batch5aSummonOneIn) != 0 {
		return false
	}
	return s.batch5aSummon(nechryael, target)
}

// batch5aTickDeathSpawn is upstream tickDeathSpawn: it
// attacks its target once it is in the world, leaves when
// its time is up and drops a target that went more than 7
// tiles away. False stops the task.
func (s *batch5aState) batch5aTickDeathSpawn(spawn *game.NPC) bool {
	if s.batch5aSpawnGone(spawn) {
		delete(s.spawnState, spawn)
		delete(s.ownerOf, spawn)
		return false
	}
	state := s.spawnState[spawn]
	if s.batch5aCycle() >= state.leaves {
		if s.removeFn != nil {
			s.removeFn(spawn)
		} else if s.api != nil {
			s.api.RemoveNpc(spawn)
		}
		delete(s.spawnState, spawn)
		delete(s.ownerOf, spawn)
		return false
	}
	if !spawn.IsRegistered() {
		return true
	}
	if !state.engaged {
		state.engaged = true
		if state.target != nil && state.target.IsRegistered() &&
			batch5aMobileHitpoints(state.target) > 0 {
			spawn.GetCombat().Attack(state.target)
		}
		return true
	}
	if target := spawn.GetCombat().Target(); target != nil &&
		!target.Location().IsWithinDistance(spawn.Location(),
			batch5aSpawnLeashTiles) {
		spawn.GetCombat().Reset()
	}
	return true
}

// batch5aNechMethod is upstream NechryaelCombatMethod: a
// summon attack plays no melee swing and hits nothing.
type batch5aNechMethod struct {
	game.BaseCombatMethod
	s *batch5aState
}

func (m *batch5aNechMethod) Type() game.CombatType {
	return game.CombatTypeMelee
}

func (m *batch5aNechMethod) Start(attacker, target *game.Mobile) {
	if nechryael := attacker.AsNPC(); nechryael != nil &&
		m.s.batch5aMaybeSummon(nechryael, target) {
		m.s.summoning[attacker] = true
		return
	}
	delete(m.s.summoning, attacker)
	game.MeleeMethod.Start(attacker, target)
}

func (m *batch5aNechMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if m.s.summoning[attacker] {
		return []*game.PendingHit{}
	}
	return game.MeleeMethod.Hits(attacker, target)
}

func (m *batch5aNechMethod) CanAttack(attacker, target *game.Mobile) bool {
	return game.MeleeMethod.CanAttack(attacker, target)
}

func (m *batch5aNechMethod) AttackDistance(attacker *game.Mobile) int {
	return game.MeleeMethod.AttackDistance(attacker)
}

// batch5aDeathSpawnPierces is upstream deathSpawnPierces:
// death spawn attacks hit through protection prayers.
func (s *batch5aState) batch5aDeathSpawnPierces(event *plugins.CombatHitRollEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	if batch5aIsDeathSpawn(event.Attacker.AsNPC()) &&
		event.Target.AsPlayer() != nil {
		event.BypassProtectionPrayer = true
	}
}

// batch5aFighting is upstream fighting.
func batch5aFighting(player *game.Player, nechryael *game.NPC) bool {
	if !batch5aSpawnAlive(nechryael) {
		return false
	}
	combat := player.GetCombat()
	return combat.Target() == &nechryael.Mobile ||
		combat.Attacker() == &nechryael.Mobile
}

// batch5aRefuseSpawnWhileFightingOwner is upstream
// refuseSpawnWhileFightingOwner: in single-way combat the
// player can't attack a death spawn until the nechryael
// they fight is dead. The denial is silent (named gap:
// no response field on the event).
func (s *batch5aState) batch5aRefuseSpawnWhileFightingOwner(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	player := event.Attacker.AsPlayer()
	spawn := event.Target.AsNPC()
	if player == nil || !batch5aIsDeathSpawn(spawn) {
		return
	}
	owner := s.ownerOf[spawn]
	if owner == nil {
		return
	}
	areas := s.areaManagerFn
	var manager plugins.AreaManagerQuery
	if areas != nil {
		manager = areas()
	} else if s.api != nil {
		manager = s.api.GetAreaManager()
	}
	if manager != nil && manager.InMulti(player) {
		return
	}
	if !batch5aFighting(player, owner) {
		return
	}
	allow := false
	event.Allow = &allow
}

// --- EtchedFangs ---------------------------------------------------

const batch5aChiselID = 1755 // Chisel

type batch5aEtchedRecipe struct {
	fang       int
	fangName   string
	etched     int
	etchedName string
	base       int
	baseName   string
	product    int
	level      int
	xp         int
	nearBank   bool

	noChisel     string
	noChiselItem int
	etchedText   string
	etchLevel    string
	noBank       string
	combineLevel string
	confirm      []string
	confirmItems bool
	title        string
	crafted      string
	unetchedText string
}

// batch5aEtchedRecipes is upstream recipes(), ids resolved
// from ItemIdentifiers.
var batch5aEtchedRecipes = []batch5aEtchedRecipe{
	{
		fang: 33634, fangName: "Elder venator fang",
		etched: 33636, etchedName: "Etched elder venator fang",
		base: 19547, baseName: "Necklace of anguish",
		product: 33639, level: 84, xp: 500, nearBank: true,
		noChisel:     "Etching an elder venator fang requires a chisel.",
		noChiselItem: -1,
		etchedText:   "You etch the elder venator fang.",
		etchLevel:    "You need a Crafting level of 84 to etch the elder venator fang.",
		noBank:       "Creating a necklace of rupture requires you to be near a bank.",
		combineLevel: "You need a Crafting level of 84 to create a necklace of rupture.",
		confirm: []string{
			"Do you wish to create a necklace of rupture using a etched elder venator fang and a necklace of anguish?",
			"This process is non-reversible and will consume both items.",
		},
		confirmItems: true,
		title:        "Do you wish to create a necklace of rupture?",
		crafted:      "You carefully craft a necklace of rupture.",
	},
	{
		fang: 29799, fangName: "Araxyte fang",
		etched: 33534, etchedName: "Etched araxyte fang",
		base: 19553, baseName: "Amulet of torture",
		product: 29801, level: 86, xp: 500, nearBank: false,
		noChisel:     "Creating a araxyte fang requires a chisel.",
		noChiselItem: batch5aChiselID,
		etchLevel:    "You need a Crafting level of 86 to etch the araxyte fang.",
		unetchedText: "You need to etch the fang in order to use it to craft.",
		combineLevel: "You need a Crafting level of 86 to create an amulet of rancour.",
		confirm: []string{
			"Do you wish to use the etched araxyte fang on your amulet of torture? This process is non-reversible and will consume both items.",
		},
		confirmItems: false,
		title:        "Do you wish to create a amulet of rancour?",
		crafted:      "You successfully create a amulet of rancour.",
	},
}

// EtchedFangsPlugin is the EtchedFangs entry (members).
var EtchedFangsPlugin = plugins.Plugin{
	Name:        "EtchedFangs",
	Description: "Etches the Elder venator and Araxyte fangs with a chisel, and crafts the etched fangs into the Necklace of rupture (with a Necklace of anguish, near a bank, 84 Crafting) and the Amulet of rancour (with an Amulet of torture, 86 Crafting), 500 XP each.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch5a.attach(api)
		for i := range batch5aEtchedRecipes {
			recipe := &batch5aEtchedRecipes[i]
			api.OnItemActionNamed(recipe.fangName,
				map[string]plugins.ItemActionHandler{
					"Etch": func(event *plugins.PluginItemActionEvent) bool {
						if event == nil || event.Player == nil {
							return false
						}
						return batch5a.batch5aEtch(recipe, event.Player, event.Slot)
					},
				}, nil)
			api.OnItemOnItemNamed("Chisel", recipe.fangName,
				func(event *plugins.PluginItemOnItemEvent) bool {
					return batch5a.batch5aChiselOn(recipe, event)
				}, batch5aUnnoted())
			api.OnItemOnItemNamed(recipe.etchedName, recipe.baseName,
				func(event *plugins.PluginItemOnItemEvent) bool {
					return batch5a.batch5aEtchedCombine(recipe, event)
				}, batch5aUnnoted())
			if recipe.unetchedText != "" {
				api.OnItemOnItemNamed(recipe.fangName, recipe.baseName,
					func(event *plugins.PluginItemOnItemEvent) bool {
						return batch5a.batch5aUnetched(recipe, event)
					}, batch5aUnnoted())
			}
		}
	},
}

// batch5aEtchedBox is upstream box.
func batch5aEtchedBox(p *game.Player, text string, itemID int) {
	if itemID > 0 {
		batch5aItemBoxOnly(p, itemID, text)
		return
	}
	batch5aStatementBox(p, text)
}

// batch5aPlainSlot is upstream plainSlot: the first
// unrestricted copy of id, or -1.
func batch5aPlainSlot(p *game.Player, id int) int {
	if p == nil || p.Inventory() == nil {
		return -1
	}
	for slot, item := range p.Inventory().Items() {
		if item.ID() == id && !batch5aRestricted(item) {
			return slot
		}
	}
	return -1
}

// batch5aEtch is upstream etch: the fang becomes the
// etched one in its own slot.
func (s *batch5aState) batch5aEtch(recipe *batch5aEtchedRecipe,
	p *game.Player, slot int) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	item := p.Inventory().ItemAt(slot)
	if item.ID() != recipe.fang || item.Amount() <= 0 {
		return false
	}
	if batch5aRestricted(item) {
		p.SendMessage(batch5aPresetText)
		return true
	}
	if !p.Inventory().Contains(batch5aChiselID) {
		batch5aEtchedBox(p, recipe.noChisel, recipe.noChiselItem)
		return true
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < recipe.level {
		p.SendMessage(recipe.etchLevel)
		return true
	}
	p.Inventory().SetItem(slot, game.NewItem(recipe.etched, 1))
	p.Inventory().RefreshItems()
	if recipe.etchedText != "" {
		batch5aEtchedBox(p, recipe.etchedText, recipe.etched)
	}
	return true
}

// batch5aChiselOn is upstream chiselOn: a chisel used on
// the fang, either way round, is its Etch option.
func (s *batch5aState) batch5aChiselOn(recipe *batch5aEtchedRecipe,
	event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	switch {
	case event.UsedItemID == recipe.fang:
		return s.batch5aEtch(recipe, event.Player, event.UsedItemSlot)
	case event.UsedWithItemID == recipe.fang:
		return s.batch5aEtch(recipe, event.Player, event.UsedWithItemSlot)
	}
	return false
}

// batch5aNearBank is upstream nearBank: the league:near-bank
// query. No Go answerer yet (named gap), so it refuses.
func (s *batch5aState) batch5aNearBank(p *game.Player) bool {
	query := map[string]any{"player": p, "near": false}
	s.emitEvent("league:near-bank", query)
	return query["near"] == true
}

// batch5aCanCombine is upstream canCombine, checked again
// when Yes is chosen.
func (s *batch5aState) batch5aCanCombine(recipe *batch5aEtchedRecipe,
	p *game.Player) bool {
	if recipe.nearBank && !s.batch5aNearBank(p) {
		batch5aEtchedBox(p, recipe.noBank, -1)
		return false
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < recipe.level {
		p.SendMessage(recipe.combineLevel)
		return false
	}
	return true
}

// batch5aEtchedCraft is upstream craft: the product takes
// the jewellery's slot.
func (s *batch5aState) batch5aEtchedCraft(recipe *batch5aEtchedRecipe,
	p *game.Player) {
	if p == nil || p.Inventory() == nil {
		return
	}
	base := batch5aPlainSlot(p, recipe.base)
	fang := batch5aPlainSlot(p, recipe.etched)
	if base < 0 || fang < 0 || !s.batch5aCanCombine(recipe, p) {
		return
	}
	p.Inventory().DeleteAtSlot(fang, 1, false)
	p.Inventory().SetItem(base, game.NewItem(recipe.product, 1))
	p.Inventory().RefreshItems()
	p.Skills().AddExperiences(game.SkillCrafting, recipe.xp)
	batch5aEtchedBox(p, recipe.crafted, recipe.product)
}

// batch5aEtchedCombine is upstream combine: the etched
// fang used on the base item, or the base item on the
// fang.
func (s *batch5aState) batch5aEtchedCombine(recipe *batch5aEtchedRecipe,
	event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	if !((ids[0] == recipe.base && ids[1] == recipe.etched) ||
		(ids[0] == recipe.etched && ids[1] == recipe.base)) {
		return false
	}
	p := event.Player
	if batch5aRestricted(event.UsedItem) ||
		batch5aRestricted(event.UsedWithItem) {
		p.SendMessage(batch5aPresetText)
		return true
	}
	if !s.batch5aCanCombine(recipe, p) {
		return true
	}
	manager := p.GetDialogueManager()
	if manager == nil {
		return true
	}
	chain := game.NewDialogueChainBuilder()
	for i, text := range recipe.confirm {
		if recipe.confirmItems {
			chain.Add(game.NewDoubleItemStatementDialogue(i,
				recipe.etched, recipe.base, text))
		} else {
			chain.Add(game.NewStatementDialogue(i, text))
		}
	}
	action := batch5aOptionAction{pick: func(option int) {
		manager.Reset()
		if option == 1 {
			s.batch5aEtchedCraft(recipe, p)
		}
	}}
	chain.Add(game.NewOptionDialogue(len(recipe.confirm), action,
		"Yes.", "No.").SetTitle(recipe.title))
	manager.StartDialogues(chain)
	return true
}

// batch5aUnetched is upstream unetched: the unetched fang
// used on the base item, either way round.
func (s *batch5aState) batch5aUnetched(recipe *batch5aEtchedRecipe,
	event *plugins.PluginItemOnItemEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	ids := [2]int{event.UsedItemID, event.UsedWithItemID}
	if !((ids[0] == recipe.base && ids[1] == recipe.fang) ||
		(ids[0] == recipe.fang && ids[1] == recipe.base)) {
		return false
	}
	batch5aEtchedBox(event.Player, recipe.unetchedText, recipe.etched)
	return true
}
