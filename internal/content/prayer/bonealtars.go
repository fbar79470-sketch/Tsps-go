// BoneAltars: offering bones on altars (BoneAltars.plugin.js,
// 239 lines, upstream commit bfd81e3) — the Western Chaos
// Altar's boosted Prayer XP with its bone-sparing roll, the
// repeating offering loop house altars offer through
// ("bone-altars:offer"), the non-bone offering query
// ("bone-altars:offering", unanswered in Go), and the
// Zealot's robes equipment-effects set text. Bones and
// their experience come from the Prayer plugin's
// "prayer:bone" answerer, as in TS.
//
// THE LOOP SHAPE: the Prayer burial precedent — a per-player
// sessions map plus ONE global 1-tick TaskManager task
// (ensureTask / processTick). TS gives each player a 1-tick
// Task whose tick counter advances only while not
// level-up-paused (keepOffering, BoneAltars.plugin.js:
// 141-157); the session's elapsed counter is that counter,
// so a level-up pop-up freezes the cadence instead of
// stretching it. The session is the player's current skill
// action (SetSkill + Cancel), and each tick re-checks that
// the player is still standing offering — the walk-stop
// does not depend on the inert "player:interaction-cleared"
// producer (registered anyway, as TS registers it).
//
// RESIDUALS (recorded, not silent):
//   - XP tenths truncation (Go-wide): the Chaos altar grants
//     15 for bones where TS grants 15.7 (see Blessing).
//   - No "player:interaction-cleared" or level-up pop-up
//     producer exists in Go yet; both handlers are
//     registered and start working when the producers land.
//     The walk-stop runs through the skill session instead.
//   - The "equipment:effects" query has no Go producer
//     (EquipmentStats is unported), so the Zealot set text
//     is registered but never displayed yet.
package prayer

import (
	"fmt"
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// boneAltars is the BoneAltars plugin's per-registration
// state: the TS module-level state (api, the offerings and
// lastOffering WeakMaps) as struct fields. One instance
// serves the registered BoneAltarsPlugin value; tests build
// their own with newBoneAltars.
type boneAltars struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded bone-altars data. Nil until
	// the coordinator installs them (SetBoneAltarsTables,
	// before hub Load); a nil table makes every handler a
	// no-op, the Prayer degradation.
	tables *BoneAltarsTables
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production resolves through the api
	// (the prayer taskManager precedent).
	tasks *game.TaskManager
	// sessions maps each offering player to their repeating
	// offering (the TS offerings WeakMap,
	// BoneAltars.plugin.js:136). The global 1-tick task
	// advances them all.
	sessions map[*game.Player]*offeringSession
	// lastOffering is the world cycle of each player's last
	// offering: one offering per cycle across re-clicks
	// (the TS lastOffering WeakMap, :132). Entries are
	// dropped on logout/disconnect.
	lastOffering map[*game.Player]int64
	// taskScheduled guards ensureTask.
	taskScheduled bool
	// tick is the last world cycle processTick ran on.
	tick int64
	// cycleFunc answers the world process cycle
	// (World.ProcessCycle, through the hub's cycle source —
	// the Construction cycleFunc seam shape). Nil resolves
	// through the api's Core.Cycle, which the coordinator
	// feeds from World.ProcessCycle; unit tests set it.
	cycleFunc func() int64
	// randFloat draws the spare rolls (TS Math.random);
	// injectable for the boundary tests (the smithing
	// randFloat precedent).
	randFloat func() float64
	// definitionFor resolves an object's definition for the
	// pray-altar check and the graphic tile's footprint.
	// Nil resolves through the api's ObjectManagerAPI
	// (Definition, the forPlayer lookup); unit tests set it.
	definitionFor func(id int, player *game.Player) plugins.ObjectDefinition
}

// newBoneAltars builds a boneAltars instance.
func newBoneAltars() *boneAltars {
	return &boneAltars{
		sessions:     make(map[*game.Player]*offeringSession),
		lastOffering: make(map[*game.Player]int64),
		randFloat:    func() float64 { return rand.Float64() },
	}
}

// boneAltarsShared is the instance behind BoneAltarsPlugin;
// SetBoneAltarsTables operates on it.
var boneAltarsShared = newBoneAltars()

func init() {
	plugins.Register(BoneAltarsPlugin)
}

// SetBoneAltarsTables installs the loaded BoneAltars tables
// for the registered BoneAltarsPlugin value. cmd/server
// calls it before hub Load; it defaults to nil.
func SetBoneAltarsTables(t *BoneAltarsTables) { boneAltarsShared.tables = t }

// BoneAltarsTablesInstalled returns the installed tables
// for the registered BoneAltarsPlugin value (for tests).
func BoneAltarsTablesInstalled() *BoneAltarsTables { return boneAltarsShared.tables }

// BoneAltarsPlugin is the registered BoneAltars plugin
// value (name, description and members flag verbatim from
// BoneAltars.plugin.js module.exports).
var BoneAltarsPlugin = boneAltarsShared.plugin()

func (b *boneAltars) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "BoneAltars",
		Description: "Offering bones on altars, including the Chaos Temple altar's boosted Prayer XP and house altars, repeating while bones last.",
		Members:     true,
		Register: func(api *plugins.Api) {
			b.api = api
			b.emit = api.EmitCustomEvent
			b.register(api)
		},
	}
}

// register wires the hooks (BoneAltars.plugin.js register):
// the item-on-object offering entry (unnoted only), the
// offer contract, the level-up pause, the interaction-
// cleared stop, the equipment-effects set text, and the
// session cleanup on death/logout/disconnect (TS relies on
// the task's isRegistered check; the handlers make the
// cleanup immediate, the burial precedent). Attach-only.
func (b *boneAltars) register(api *plugins.Api) {
	noted := false
	api.OnItemOnObject(b.useBoneOnAltar, &plugins.ItemUseFilter{Noted: &noted})
	api.OnCustomEvent(skillactions.LevelUpPopupOpenedEventName, b.pauseOffering)
	api.OnCustomEvent(BoneAltarsOfferEventName, b.offerOnAltar)
	api.OnCustomEvent(InteractionClearedEventName, b.stopOfferingOnInteractionCleared)
	api.OnCustomEvent(game.EquipmentEffectsEventName, b.onEquipmentEffects)
	api.OnPlayerDeath(b.stopOfferingOnDeath)
	api.OnPlayerLogout(b.stopOfferingOnLogout)
	api.OnPlayerDisconnect(b.stopOfferingOnDisconnect)
}

// ---- seams ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit drops it (the prayer emitEvent shape).
func (b *boneAltars) emitEvent(name string, payload any) {
	if b == nil || b.emit == nil {
		return
	}
	b.emit(name, payload)
}

// cycle returns the world process cycle: the injected
// cycleFunc, else the hub's cycle source (fed from
// World.ProcessCycle), else the last tick processTick ran.
func (b *boneAltars) cycle() int64 {
	if b == nil {
		return 0
	}
	if b.cycleFunc != nil {
		return b.cycleFunc()
	}
	if b.api != nil {
		if core := b.api.Core(); core != nil {
			return core.Cycle()
		}
	}
	return b.tick
}

// taskManager resolves the world's TaskManager lazily (the
// prayer taskManager precedent).
func (b *boneAltars) taskManager() *game.TaskManager {
	if b == nil {
		return nil
	}
	if b.api != nil {
		if tm := b.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return b.tasks
}

// ensureTask schedules the 1-tick global BoneAltarsTask
// once, on the lazily-resolved TaskManager. Idempotent.
func (b *boneAltars) ensureTask() {
	if b.taskScheduled {
		return
	}
	tm := b.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		b.processTick(cycle)
		return false
	})
	task.Name = "BoneAltarsTask"
	tm.Schedule(task)
	b.taskScheduled = true
}

// definition resolves the definition a player sees for an
// object id, or nil: the injected resolver, else the
// ObjectManagerAPI's Definition (the forPlayer lookup TS
// reads through object.getDefinition()).
func (b *boneAltars) definition(id int, player *game.Player) plugins.ObjectDefinition {
	if b == nil {
		return nil
	}
	if b.definitionFor != nil {
		return b.definitionFor(id, player)
	}
	if b.api != nil {
		if manager := b.api.GetObjectManager(); manager != nil {
			return manager.Definition(id, player)
		}
	}
	return nil
}

// ---- bone + offering queries ----

// boneFor asks "prayer:bone" for the item's bone row, or
// nil for a non-bone and for ground-only rows (boneFor,
// BoneAltars.plugin.js:55-59; the Prayer answerer answers
// inventory bones only).
func (b *boneAltars) boneFor(itemID int) *BoneRow {
	request := &BoneRequest{ItemID: itemID}
	b.emitEvent(BoneEventName, request)
	return request.Bone
}

// offeringInfo is what a non-bone counts as, validated
// (offeringFor, BoneAltars.plugin.js:62-68).
type offeringInfo struct {
	bone     *BoneRow
	cost     int
	anyAltar bool
}

// offeringFor asks "bone-altars:offering" what the item
// counts as, or nil: the answered boneItemId must resolve
// through "prayer:bone" to a non-nil bone, the cost reads
// as 1 unless it is a positive integer, and anyAltar is
// strict true (offeringFor, BoneAltars.plugin.js:62-68).
// With no answerer the item counts as nothing.
func (b *boneAltars) offeringFor(player *game.Player, itemID int) *offeringInfo {
	request := &BoneAltarsOfferingRequest{Player: player, ItemID: itemID, Cost: 1}
	b.emitEvent(BoneAltarsOfferingEventName, request)
	bone := b.boneFor(request.BoneItemID)
	if bone == nil {
		return nil
	}
	cost := 1
	if request.Cost > 0 {
		cost = request.Cost
	}
	return &offeringInfo{bone: bone, cost: cost, anyAltar: request.AnyAltar}
}

// standardAltar is a standard altar one prays at, offered
// on at the bone's burying experience (STANDARD_ALTAR,
// BoneAltars.plugin.js:71: experience = bone.xp, so Scale
// 1.0, with the file's message).
func (b *boneAltars) standardAltar() *BoneAltar {
	return &BoneAltar{
		Blessing: func(bone *BoneRow) *Blessing {
			return &Blessing{Scale: 1.0, Message: b.tables.Message}
		},
	}
}

// prayAltar reports whether the object is an altar one
// prays at: any definition interaction matching /^pray/i
// (prayAltar, BoneAltars.plugin.js:73-76).
func (b *boneAltars) prayAltar(objectID int, player *game.Player) bool {
	definition := b.definition(objectID, player)
	if definition == nil {
		return false
	}
	for _, action := range definition.Interactions() {
		if strings.HasPrefix(strings.ToLower(action), "pray") {
			return true
		}
	}
	return false
}

// ---- Zealot's robes ----

// zealotPieces counts the Zealot's robes pieces the player
// wears (zealotPieces, BoneAltars.plugin.js:87-90).
func (b *boneAltars) zealotPieces(player *game.Player) int {
	if b == nil || b.tables == nil || player == nil || player.Equipment() == nil {
		return 0
	}
	worn := make(map[int]bool)
	for _, item := range player.Equipment().Items() {
		if item.IsValid() {
			worn[item.ID()] = true
		}
	}
	count := 0
	for id := range b.tables.ZealotIDs {
		if worn[id] {
			count++
		}
	}
	return count
}

// onEquipmentEffects answers "equipment:effects": the full
// Zealot's robes add their set text to the panel
// (addZealotSetText, BoneAltars.plugin.js:84-86). The
// query has no Go producer yet; the handler is registered
// anyway (the gracefuloutfit precedent).
func (b *boneAltars) onEquipmentEffects(payload any) {
	request, ok := payload.(*game.EquipmentEffectsRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if b.tables == nil || b.tables.ZealotPieceCount == 0 {
		return
	}
	if b.zealotPieces(request.Player) == b.tables.ZealotPieceCount {
		request.SetTexts = append(request.SetTexts, zealotSetText)
	}
}

// spared rolls whether the offering keeps its bone: the
// altar's spare chance first, then the Zealot's robes at
// 1.25% a worn piece (spared, BoneAltars.plugin.js:93-96:
// two rolls — the robes roll is drawn even with no pieces
// worn, exactly as TS draws it). Returns "altar", "robes",
// or "".
func (b *boneAltars) spared(player *game.Player, altar *BoneAltar) string {
	if b.randFloat() < altar.SpareChance {
		return "altar"
	}
	if b.randFloat() < float64(b.zealotPieces(player))*b.tables.ZealotChancePerPiece {
		return "robes"
	}
	return ""
}

// ---- one offering ----

// graphicTile is the altar tile nearest the player, where
// the offering graphic plays: the player's tile clamped
// into the altar's footprint, with the footprint swapped
// when the altar is turned (face odd) (graphicTile,
// BoneAltars.plugin.js:98-107). The Chaos altar stands
// turned (dir 3), so its 2x1 footprint reads 1x2.
func (b *boneAltars) graphicTile(player *game.Player, object plugins.GameObject) game.Location {
	if object == nil {
		return player.Location()
	}
	location := object.Location()
	sizeX, sizeY := 1, 1
	if definition := b.definition(object.ID(), player); definition != nil {
		sizeX, sizeY = definition.SizeX(), definition.SizeY()
		if object.Face()%2 == 1 {
			sizeX, sizeY = sizeY, sizeX
		}
	}
	if sizeX < 1 {
		sizeX = 1
	}
	if sizeY < 1 {
		sizeY = 1
	}
	at := player.Location()
	clamp := func(value, low, size int) int {
		if value < low {
			return low
		}
		if value > low+size-1 {
			return low + size - 1
		}
		return value
	}
	return game.Location{
		X: clamp(at.X, location.X, sizeX),
		Y: clamp(at.Y, location.Y, sizeY),
		Z: location.Z,
	}
}

// offer makes one offering of the first itemID carried:
// false when there is none left (or too few for the cost)
// or the altar is gone (offer, BoneAltars.plugin.js:
// 118-130). The bone comes from the top-left slot of its
// kind, the blessing is asked fresh, the cycle stamp lands
// only after a non-null blessing, and the XP lands before
// the animation so a level-up pop-up cannot eat it.
func (b *boneAltars) offer(player *game.Player, object plugins.GameObject, altar *BoneAltar, itemID int, bone *BoneRow, cost int) bool {
	if player == nil || altar == nil || altar.Blessing == nil || bone == nil || b.tables == nil {
		return false
	}
	inventory := player.Inventory()
	if inventory == nil {
		return false
	}
	slot := inventory.GetSlotForItemID(itemID)
	if slot < 0 || (cost > 1 && inventory.GetAmount(itemID) < cost) {
		return false
	}
	blessing := altar.Blessing(bone)
	if blessing == nil {
		return false
	}
	b.lastOffering[player] = b.cycle()
	kept := b.spared(player, altar)
	if kept == "" {
		if cost > 1 {
			inventory.DeleteNumber(itemID, cost)
		} else {
			inventory.DeleteAtSlot(slot, 1, true)
		}
	}
	message := blessing.Message
	if kept == "altar" {
		message = altar.SpareMessage
	}
	player.SendTypedMessage(spamChatType, message, "")
	// Experience first: a level-up pop-up resets the
	// player's animation, and this offering's animation
	// still plays over it (BoneAltars.plugin.js:127-128).
	if player.Skills() != nil {
		if xp := int(float64(bone.XPTenths)*blessing.Scale) / 10; xp > 0 {
			player.Skills().AddExperiences(game.SkillPrayer, xp)
		}
	}
	tile := b.graphicTile(player, object)
	player.SetPositionToFace(&tile)
	player.PerformAnimation(b.tables.SeqID, 0)
	game.SendSoundEffect(player, b.tables.SoundID, 1, 0, 1)
	game.SendGlobalGraphic(b.tables.SpotanimID, 0, 0, tile, player.Area())
	return true
}

// ---- the repeating loop ----

// offeringSession is one player's repeating offering (the
// TS keepOffering Task, BoneAltars.plugin.js:141-157,
// retained in the offerings WeakMap): the altar, the item
// kind being offered, its bone and cost, the repeat
// interval, the elapsed-tick counter (frozen while
// level-up-paused), and the tile the offering started on.
// It is the player's current skill action: Cancel stops it,
// so a walk (movement stops the skillable) ends the loop.
type offeringSession struct {
	player        *game.Player
	owner         *boneAltars
	object        plugins.GameObject
	altar         *BoneAltar
	itemID        int
	bone          *BoneRow
	cost          int
	interval      int
	elapsed       int
	startLocation game.Location
	levelUpPaused bool
}

// SetLevelUpPaused implements skillactions.Session.
func (s *offeringSession) SetLevelUpPaused(paused bool) { s.levelUpPaused = paused }

// Cancel stops the offering for player (the skill slot's
// cancel: walking, burying, or another skill action).
func (s *offeringSession) Cancel(player *game.Player) {
	if s == nil || s.owner == nil {
		return
	}
	s.owner.stopOffering(player)
}

// keepOffering registers the repeating offering: one
// offering every interval ticks, the interval asked through
// "skills:action-interval" (content may offer faster)
// (keepOffering, BoneAltars.plugin.js:141-157). The session
// takes the skill slot, cancelling whatever action held it
// (the burySequence shape).
func (b *boneAltars) keepOffering(player *game.Player, object plugins.GameObject, altar *BoneAltar, itemID int, bone *BoneRow, cost int) {
	interval := skillactions.ActionInterval(b.emit, player, game.SkillPrayer, "offer", b.tables.IntervalTicks, 0)
	if player.Skills() != nil {
		player.Skills().StopSkillable()
	}
	sess := &offeringSession{
		player:        player,
		owner:         b,
		object:        object,
		altar:         altar,
		itemID:        itemID,
		bone:          bone,
		cost:          cost,
		interval:      interval,
		startLocation: player.Location(),
	}
	b.sessions[player] = sess
	player.SetSkill(sess)
	b.ensureTask()
}

// stopOffering ends a player's repeating offering
// (stopOffering, BoneAltars.plugin.js:159-162). A session
// holding the skill slot clears it and resets the animation
// when the player is still registered (the stopBurial
// shape). The last-offering stamp stays: one offering per
// cycle binds re-clicks too.
func (b *boneAltars) stopOffering(player *game.Player) {
	if b == nil || player == nil {
		return
	}
	sess, ok := b.sessions[player]
	if !ok {
		return
	}
	delete(b.sessions, player)
	if player.GetSkill() == sess {
		player.SetSkill(nil)
		if player.IsRegistered() {
			player.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
}

// stillOffering reports whether the offering may continue:
// still online, alive, standing where the offering started
// with an empty movement queue and no force movement, and
// still the player's current skill action (the stillBurying
// shape, bury.go). The movement check also reads IsMoving:
// a one-step route can drain between task ticks.
func (b *boneAltars) stillOffering(player *game.Player, sess *offeringSession) bool {
	if player == nil || sess == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
		return false
	}
	if !player.Location().Equals(sess.startLocation) {
		return false
	}
	if mq := player.MovementQueue(); mq != nil && (mq.Size() > 0 || mq.IsMoving()) {
		return false
	}
	if player.ForceMovement() != nil {
		return false
	}
	return player.GetSkill() == sess
}

// processTick runs one tick of the global BoneAltarsTask
// (the keepOffering Task's execute, BoneAltars.plugin.js:
// 148-154): a gone or dead player stops; a walked-off
// player stops; a level-up-paused session's counter
// freezes; every interval-th elapsed tick offers once, and
// a failed offering (bones out, altar gone, cost short)
// stops the loop.
func (b *boneAltars) processTick(cycle int64) {
	b.tick = cycle
	for player, sess := range b.sessions {
		if player == nil || sess == nil || !player.IsRegistered() || hitpoints(player) <= 0 {
			b.stopOffering(player)
			if player != nil && !player.IsRegistered() {
				delete(b.lastOffering, player)
			}
			continue
		}
		if !b.stillOffering(player, sess) {
			b.stopOffering(player)
			continue
		}
		if sess.levelUpPaused {
			continue
		}
		sess.elapsed++
		if sess.elapsed%sess.interval != 0 {
			continue
		}
		if !b.offer(player, sess.object, sess.altar, sess.itemID, sess.bone, sess.cost) {
			b.stopOffering(player)
		}
	}
}

// pauseOffering holds the offering through a level-up
// pop-up (pauseOffering, BoneAltars.plugin.js:164-166, via
// SkillActions pauseForLevelUp): the elapsed counter
// freezes and resumes where it left off — TS registers no
// resume animation for offerings.
func (b *boneAltars) pauseOffering(payload any) {
	event, ok := payload.(*skillactions.LevelUpPopupOpenedPayload)
	if !ok || event == nil {
		return
	}
	sessions := make(map[*game.Player]skillactions.Session, len(b.sessions))
	for player, sess := range b.sessions {
		sessions[player] = sess
	}
	skillactions.PauseForLevelUp(event, sessions, func(player *game.Player) {
		b.stopOffering(player)
	}, nil)
}

// stopOfferingOnInteractionCleared stops the offering when
// the player's interaction clears (stopOffering,
// BoneAltars.plugin.js:159-162). No Go producer emits the
// event yet; the skill session's walk-stop covers the same
// ground in production.
func (b *boneAltars) stopOfferingOnInteractionCleared(payload any) {
	event, ok := payload.(*InteractionClearedEvent)
	if !ok || event == nil {
		return
	}
	b.stopOffering(event.Player)
}

// stopOfferingOnDeath stops the offering on death.
func (b *boneAltars) stopOfferingOnDeath(event *plugins.PlayerDeathEvent) {
	if event == nil {
		return
	}
	b.stopOffering(event.Player)
}

// stopOfferingOnLogout stops the offering on logout and
// drops the last-offering stamp.
func (b *boneAltars) stopOfferingOnLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil {
		return
	}
	b.stopOffering(event.Player)
	delete(b.lastOffering, event.Player)
}

// stopOfferingOnDisconnect stops the offering on disconnect
// and drops the last-offering stamp.
func (b *boneAltars) stopOfferingOnDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil {
		return
	}
	b.stopOffering(event.Player)
	delete(b.lastOffering, event.Player)
}

// ---- starting an offering ----

// startOffering offers at once and then every few ticks
// (startOffering, BoneAltars.plugin.js:172-203): the item
// must be a bone (or count as one through
// "bone-altars:offering" — a real bone ignores the counted
// offering), the cost and Prayer-level gates claim the use
// with their refusals, the loop registers BEFORE the
// immediate offering so its first XP drop can pause it too,
// and one offering per world cycle binds re-clicks (using a
// bone again restarts the loop with an immediate offering,
// so offering by hand is faster than letting it repeat).
// Returns false only when the item is not offerable.
// offering is the already-fetched counted offering (the
// standard-altar branch), or nil to fetch it here.
func (b *boneAltars) startOffering(player *game.Player, object plugins.GameObject, altar *BoneAltar, itemID int, offering *offeringInfo) bool {
	if b == nil || b.tables == nil || player == nil || altar == nil || altar.Blessing == nil {
		return false
	}
	bone := b.boneFor(itemID)
	var counted *offeringInfo
	if bone == nil {
		counted = offering
		if counted == nil {
			counted = b.offeringFor(player, itemID)
		}
		if counted != nil {
			bone = counted.bone
		}
	}
	if bone == nil {
		return false
	}
	cost := 1
	if counted != nil {
		cost = counted.cost
	}
	inventory := player.Inventory()
	if inventory == nil {
		return false
	}
	if cost > 1 && inventory.GetAmount(itemID) < cost {
		player.SendMessage("You don't have enough to offer.")
		return true
	}
	if bone.Level > 0 && prayerLevel(player) < bone.Level {
		player.SendMessage(fmt.Sprintf("You need a Prayer level of %d to offer these bones.", bone.Level))
		return true
	}
	b.stopOffering(player)
	// Register the loop before the immediate offering so
	// its first XP drop can pause it too.
	b.keepOffering(player, object, altar, itemID, bone, cost)
	// Several uses in one tick each offered at once: one
	// offering a tick.
	if stamp, ok := b.lastOffering[player]; ok && stamp == b.cycle() {
		return true
	}
	if !b.offer(player, object, altar, itemID, bone, cost) {
		b.stopOffering(player)
	}
	return true
}

// useBoneOnAltar is the item-on-object entry
// (useBoneOnAltar, BoneAltars.plugin.js:205-216): a data
// altar at its exact tile takes the offering; otherwise an
// offering content allows on any pray altar runs there at
// burying XP — real bones never do (they belong to the
// data and house altars), a non-pray object never does, and
// a private area's altars are its owner's, offering through
// "bone-altars:offer" instead.
func (b *boneAltars) useBoneOnAltar(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || b.tables == nil {
		return
	}
	player := event.Player
	if altar := b.tables.altarAt(event.ObjectID, event.Location); altar != nil {
		if b.startOffering(player, event.Object, altar, event.ItemID, nil) {
			event.Handled = true
		}
		return
	}
	if b.boneFor(event.ItemID) != nil || !b.prayAltar(event.ObjectID, player) || player.PrivateArea() != nil {
		return
	}
	offering := b.offeringFor(player, event.ItemID)
	if offering != nil && offering.anyAltar && b.startOffering(player, event.Object, b.standardAltar(), event.ItemID, offering) {
		event.Handled = true
	}
}

// offerOnAltar answers "bone-altars:offer": another
// plugin's altar, offered on with this loop (offerOnAltar,
// BoneAltars.plugin.js:219-222). Handled is set iff the
// offering starts.
func (b *boneAltars) offerOnAltar(payload any) {
	request, ok := payload.(*BoneAltarsOfferRequest)
	if !ok || request == nil || request.Player == nil {
		return
	}
	if b.startOffering(request.Player, request.Object, request.Altar, request.ItemID, nil) {
		request.Handled = true
	}
}
