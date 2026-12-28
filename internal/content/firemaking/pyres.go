// BarbarianPyres: the Barbarian funeral pyres by Otto's
// Grotto (BarbarianPyres.plugin.js, 266 lines, upstream
// commit bfd81e3). The cache places the "Pyre site" loc
// around the lake; an axe and logs build the pyre ship,
// chewed or mangled bones load it, and a tinderbox or bow
// lights it. The state machine is 25286 (site) -> 25265
// (boat) -> 25266 (boat with bones) -> 25267 (lit) ->
// 25293 (floating) -> 25286, tile-keyed per-player state.
// Chewed bones on a magic-log boat emit
// "barbarian-pyre:built" (the Kandarin diary task);
// mangled bones spawn a ferocious barbarian spirit when
// the boat floats, expiring after 300 ticks. There is no
// Prayer XP and no quest gate upstream — Crafting and
// Firemaking XP only.
//
// THE TASK SHAPE: two one-shot TaskManager tasks, as TS
// submits them — a 6-tick two-step lighting task (float,
// then restore the site) and a 300-tick spirit expiry.
// Both resolve the TaskManager and ObjectManager at call
// time through the firemaking lazy seams (the Phase 32/50
// lesson: a Register-time capture reads nil in
// production). The lighting task identity-guards on the
// state map, so a disconnect reset makes it a no-op and
// it can never clobber a later player's pyre on the tile.
//
// RESIDUALS (recorded, not silent):
//   - Pyre state is keyed by tile + private area where TS
//     keys by tile only (the plan §2 recorded safe
//     deviation: the sites are world tiles, so the keying
//     is strictly safer and changes nothing there).
//   - XP tenths truncation (Go-wide): grants pay whole XP
//     (magic Crafting 75 vs TS 75.9, Firemaking 303 vs
//     303.8). The grants are raw — TS never queries the
//     Pyromancer multiplier here, and neither does this
//     port.
//   - The "barbarian-pyre:built" emit has no Go consumer
//     (no diary package yet); it fires anyway.
//   - Spirit NPC 5566 has no npc-combat-defs row; since
//     Phase 65 its combat stats come from the imported
//     monsters-complete.json (HP 190, max hit 18, crush,
//     aggressive) instead of the defaults.
//   - Mangled bones have no Go supply (the confused/lost
//     barbarian spirits are Barbarian Training spawns);
//     the mangled path is ::item-only until that content
//     lands.
//   - TS's spirits bookkeeping set (add/forget around the
//     expiry task) has no reader; the Go expiry task
//     captures the NPC directly instead.
//   - The carved-log locs 25263/25264 are never swapped
//     to upstream (the build goes site -> boat), so they
//     are not resolved or used.
package firemaking

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Pyre task timing (BarbarianPyres.plugin.js:28, :228,
// :130): the lit pyre floats after 6 ticks and restores
// after 6 more; the spirit expires after 300 ticks
// (roughly three minutes).
const (
	pyreLightTicks      = 6
	spiritLifetimeTicks = 300
	pyreSiteObjectName  = "Pyre site"
	pyreConstructOption = "Construct"
)

// pyreKey keys one pyre's state: the site tile plus its
// private area (TS keys by tile only; see the header
// deviation note).
type pyreKey struct {
	loc  game.Location
	area *game.PrivateArea
}

// pyreUse is one player's in-progress pyre (the TS pyres
// map values, :60): the owner, the logs it was built
// from, the bones loaded (0 until bones are placed; TS
// null), and the current state loc.
type pyreUse struct {
	player  *game.Player
	logsID  int
	bonesID int
	object  *game.GameObject
}

// barbarianPyres is the BarbarianPyres plugin's
// per-registration state: the TS module-level state (api,
// the pyres map) as struct fields. One instance serves
// the registered BarbarianPyresPlugin value; tests build
// their own with newBarbarianPyres. The fm reference
// shares the Firemaking plugin's lazy seams (tables,
// object/task managers, item names, bow detection) —
// production points it at the shared firemaking instance,
// whose tables cmd/server installs before hub Load. All
// mutation runs on the tick goroutine (handlers, tasks,
// disconnect).
type barbarianPyres struct {
	api  *plugins.Api
	emit func(name string, payload any)
	fm   *firemaking
	// spawnNpc / removeNpc are the unit-test overrides for
	// the world NPC seams (the arceuus spawnNpc shape);
	// production leaves them nil and delegates to
	// Api.SpawnNpc / Api.RemoveNpc.
	spawnNpc  func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeNpc func(npc *game.NPC) bool
	// pyres maps each claimed site tile to its in-progress
	// pyre (the TS pyres map, :60).
	pyres map[pyreKey]*pyreUse
}

// newBarbarianPyres builds a barbarianPyres instance over
// the given firemaking seams.
func newBarbarianPyres(fm *firemaking) *barbarianPyres {
	return &barbarianPyres{
		fm:    fm,
		pyres: make(map[pyreKey]*pyreUse),
	}
}

// pyresShared is the instance behind BarbarianPyresPlugin.
var pyresShared = newBarbarianPyres(shared)

func init() {
	plugins.Register(BarbarianPyresPlugin)
}

// BarbarianPyresPlugin is the registered BarbarianPyres
// plugin value (name, description, and members flag
// verbatim from BarbarianPyres.plugin.js:260-264). It is
// a second Plugin in this package (the standardeffects
// precedent): Firemaking itself is F2P (Members: false),
// the pyres are members content.
var BarbarianPyresPlugin = pyresShared.plugin()

func (p *barbarianPyres) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "BarbarianPyres",
		Description: "Barbarian funeral pyres by Otto's Grotto: carve a pyre ship, load bones, light it, with the elite clue and ferocious barbarian spirit.",
		Members:     true,
		Register: func(api *plugins.Api) {
			p.api = api
			p.emit = api.EmitCustomEvent
			p.register(api)
		},
	}
}

// register wires the hooks (BarbarianPyres.plugin.js
// attach, :250-256): the Construct action on the Pyre
// site, the item-on-object uses (logs on the site, bones
// and lighting on the boat — TS registers two handlers;
// one Go handler dispatching on ObjectID covers both),
// and the disconnect reset. Attach-only.
func (p *barbarianPyres) register(api *plugins.Api) {
	api.OnObjectInteractionNamed(pyreSiteObjectName, map[string]plugins.ObjectInteractionHandler{
		pyreConstructOption: p.handleConstruct,
	})
	api.OnItemOnObject(p.handleItemOnObject, &plugins.ItemUseFilter{Noted: plugins.BoolPtr(false)})
	api.OnPlayerDisconnect(p.handleDisconnect)
}

// ---- seams ----

// tables returns the loaded tables through the shared
// firemaking instance, read at call time (cmd/server
// installs them before hub Load; a nil table makes every
// handler a no-op).
func (p *barbarianPyres) tables() *Tables {
	if p == nil || p.fm == nil {
		return nil
	}
	return p.fm.tables
}

// objectManager resolves the world's ObjectManagerAPI at
// call time: this plugin's Api first, then the firemaking
// lazy seam (which carries the unit-test override).
func (p *barbarianPyres) objectManager() plugins.ObjectManagerAPI {
	if p == nil {
		return nil
	}
	if p.api != nil {
		if om := p.api.GetObjectManager(); om != nil {
			return om
		}
	}
	if p.fm != nil {
		return p.fm.objectManager()
	}
	return nil
}

// taskManager resolves the world's TaskManager at call
// time, in the same shape as objectManager.
func (p *barbarianPyres) taskManager() *game.TaskManager {
	if p == nil {
		return nil
	}
	if p.api != nil {
		if tm := p.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	if p.fm != nil {
		return p.fm.taskManager()
	}
	return nil
}

// emitEvent emits a custom event through the captured emit
// func; a nil emit drops it (the firemaking emitEvent
// shape).
func (p *barbarianPyres) emitEvent(name string, payload any) {
	if p == nil || p.emit == nil {
		return
	}
	p.emit(name, payload)
}

// spawnSpiritNPC spawns through the installed spawner: the
// test override when set, else Api.SpawnNpc. Nil when
// neither answers.
func (p *barbarianPyres) spawnSpiritNPC(id int, loc game.Location, owner *game.Player) *game.NPC {
	if p == nil {
		return nil
	}
	if p.spawnNpc != nil {
		return p.spawnNpc(id, loc, owner)
	}
	if p.api != nil {
		return p.api.SpawnNpc(id, loc, owner)
	}
	return nil
}

// removeSpiritNPC removes through the installed remover:
// the test override when set, else Api.RemoveNpc (queued
// removal next cycle; nil-safe).
func (p *barbarianPyres) removeSpiritNPC(npc *game.NPC) bool {
	if p == nil || npc == nil {
		return false
	}
	if p.removeNpc != nil {
		return p.removeNpc(npc)
	}
	if p.api != nil {
		return p.api.RemoveNpc(npc)
	}
	return false
}

// itemNameFor resolves an item id to its display name
// through the firemaking seam (the test override wins).
func (p *barbarianPyres) itemNameFor(player *game.Player, id int) string {
	if p == nil || p.fm == nil {
		if player == nil {
			return ""
		}
		return player.ItemName(id)
	}
	return p.fm.itemNameFor(player, id)
}

// ---- small helpers ----

// pyrePrivateArea returns the object's private area, or
// nil for a shared-world object (the mining
// objectPrivateArea precedent: only the concrete
// *game.GameObject carries it).
func pyrePrivateArea(obj plugins.GameObject) *game.PrivateArea {
	if concrete, ok := obj.(*game.GameObject); ok && concrete != nil {
		return concrete.PrivateArea()
	}
	return nil
}

// keyFor keys a pyre by the object's tile and private
// area (TS tileKey, :63, plus the area — see the header
// deviation note).
func keyFor(obj plugins.GameObject) pyreKey {
	return pyreKey{loc: obj.Location(), area: pyrePrivateArea(obj)}
}

// near reports whether the player is within interaction
// distance of the object (TS near, :139-141:
// object.isWithinInteractionDistance(player location)).
// The concrete *game.GameObject answers footprint-aware
// with the forPlayer definition's footprint (the
// blocksFireTile Definition pattern); a missing
// definition reads as 1x1, the GameObject fallback. Any
// other implementation falls back to Chebyshev distance
// on the same plane (the mining precedent).
func (p *barbarianPyres) near(player *game.Player, object plugins.GameObject) bool {
	if player == nil || object == nil {
		return false
	}
	if concrete, ok := object.(*game.GameObject); ok && concrete != nil {
		var def game.ObjectDef
		if om := p.objectManager(); om != nil {
			if d := om.Definition(object.ID(), player); d != nil {
				def = game.ObjectDef{SizeX: d.SizeX(), SizeY: d.SizeY()}
			}
		}
		return concrete.IsWithinInteractionDistance(player.Location(), def)
	}
	at := object.Location()
	from := player.Location()
	if from.Z != at.Z {
		return false
	}
	return absInt(from.X-at.X) <= 2 && absInt(from.Y-at.Y) <= 2
}

// swap replaces the object with the given loc id on the
// same tile, type, face, and private area (TS swap,
// :92-96): Register replaces the same-shape object on the
// tile, so the old state loc leaves as the new one lands.
func (p *barbarianPyres) swap(object plugins.GameObject, id int) *game.GameObject {
	next := game.NewGameObject(id, object.Location(), object.Type(), object.Face(), pyrePrivateArea(object))
	if om := p.objectManager(); om != nil {
		om.Register(next, true)
	}
	return next
}

// resetPyre restores the site and clears the state (TS
// resetPyre, :98-102). The identity guard makes a stale
// reset (a lighting task outliving a disconnect) a
// no-op.
func (p *barbarianPyres) resetPyre(key pyreKey, use *pyreUse) {
	if p == nil || use == nil || p.pyres[key] != use {
		return
	}
	if t := p.tables(); t != nil && use.object != nil {
		p.swap(use.object, t.PyreSiteID)
	}
	delete(p.pyres, key)
}

// grantPyreXP grants one pyre XP award: the table stores
// tenths, AddExperiences takes whole XP, so the tenths
// truncate with the +1e-6 epsilon (the
// grantFiremakingLogXp pattern). The grant is raw: TS
// calls addExperiences directly and never queries the
// Pyromancer multiplier for pyres, so no outfit bonus
// applies here.
func grantPyreXP(player *game.Player, skill, tenths int) {
	if player == nil || player.Skills() == nil {
		return
	}
	xp := int(math.Floor(float64(tenths)+1e-6)) / 10
	if xp > 0 {
		player.Skills().AddExperiences(skill, xp)
	}
}

// craftingLevel reads the player's current Crafting level
// (TS getCurrentLevel(CRAFTING)), or 0 without a skill
// manager.
func craftingLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillCrafting)
}

// isAxe reports whether the item is an axe the pyre build
// accepts (TS isAxe, :70-74): the lower-cased name ends
// with "axe" and contains none of pickaxe / battleaxe /
// thrownaxe / halberd. There is no level check and the
// axe is not consumed.
func (p *barbarianPyres) isAxe(player *game.Player, itemID int) bool {
	name := strings.ToLower(p.itemNameFor(player, itemID))
	return strings.HasSuffix(name, "axe") &&
		!strings.Contains(name, "pickaxe") &&
		!strings.Contains(name, "battleaxe") &&
		!strings.Contains(name, "thrownaxe") &&
		!strings.Contains(name, "halberd")
}

// hasAxe reports whether the player carries an axe (TS
// hasAxe, :81-83).
func (p *barbarianPyres) hasAxe(player *game.Player) bool {
	if player == nil {
		return false
	}
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	for _, item := range inv.Items() {
		if item.IsValid() && p.isAxe(player, item.ID()) {
			return true
		}
	}
	return false
}

// carriedPyreLog returns the first PYRE_LOGS row in table
// order the player carries (TS carriedLog, :85-91), or
// nil. Table order, not inventory order: plain logs win
// over magic logs when both are carried.
func (p *barbarianPyres) carriedPyreLog(player *game.Player) *PyreLogRow {
	t := p.tables()
	if t == nil || player == nil {
		return nil
	}
	inv := player.Inventory()
	if inv == nil {
		return nil
	}
	for _, row := range t.PyreLogs {
		if inv.Contains(row.ID) {
			return row
		}
	}
	return nil
}

// ---- handlers ----

// handleConstruct handles the Construct action on a Pyre
// site (TS construct, :143-147): build from the first
// carried pyre log in table order. It returns true
// (claiming the click) whenever the site matches —
// buildPyre claims silently when the player is out of
// reach, exactly as TS returns true there.
func (p *barbarianPyres) handleConstruct(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Object == nil {
		return false
	}
	t := p.tables()
	if t == nil || event.ObjectID != t.PyreSiteID {
		return false
	}
	p.buildPyre(event.Player, event.Object, p.carriedPyreLog(event.Player))
	return true
}

// handleItemOnObject handles the pyre item uses in one
// dispatch (TS itemOnSite, :150-155, and itemOnPyre,
// :186-244): a pyre log on the site builds that log's
// pyre; bones and lighting tools on a built pyre advance
// it. A use that matches nothing falls through unhandled.
func (p *barbarianPyres) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.Object == nil {
		return
	}
	t := p.tables()
	if t == nil {
		return
	}
	player := event.Player
	if event.ObjectID == t.PyreSiteID {
		row := t.PyreLogByID(event.ItemID)
		if row == nil {
			return
		}
		// Handled before building (TS :154): even a refused
		// build claims the use.
		event.Handled = true
		p.buildPyre(player, event.Object, row)
		return
	}
	key := keyFor(event.Object)
	use := p.pyres[key]
	if use == nil {
		return
	}
	if use.player != player {
		player.SendMessage("This pyre belongs to someone else.")
		event.Handled = true
		return
	}
	if !p.near(player, event.Object) {
		return
	}
	switch event.ObjectID {
	case t.PyreBoatID:
		p.placeBones(event, use)
	case t.PyreBoatBonesID:
		p.lightPyre(event, key, use)
	}
}

// buildPyre builds the pyre ship (TS buildPyre,
// :157-184). Gate order: out of reach claims silently;
// an occupied tile, a missing axe, missing logs, and the
// Crafting level refuse in that order. Success consumes
// one log, grants the Crafting XP, swaps the site for
// the boat, and records the owner.
func (p *barbarianPyres) buildPyre(player *game.Player, object plugins.GameObject, row *PyreLogRow) {
	if player == nil || object == nil {
		return
	}
	t := p.tables()
	if t == nil {
		return
	}
	if !p.near(player, object) {
		return
	}
	key := keyFor(object)
	if _, occupied := p.pyres[key]; occupied {
		player.SendMessage("There is already a pyre here.")
		return
	}
	if !p.hasAxe(player) {
		player.SendMessage("You need an axe to carve the pyre.")
		return
	}
	inv := player.Inventory()
	if row == nil || inv == nil || !inv.Contains(row.ID) {
		player.SendMessage("You need some logs to build the pyre.")
		return
	}
	if craftingLevel(player) < row.CraftLevel {
		player.SendMessage(fmt.Sprintf("You need a Crafting level of at least %d to build that pyre.", row.CraftLevel))
		return
	}
	inv.DeleteNumber(row.ID, 1)
	grantPyreXP(player, game.SkillCrafting, row.CraftXPTenths)
	next := p.swap(object, t.PyreBoatID)
	p.pyres[key] = &pyreUse{player: player, logsID: row.ID, object: next}
	player.SendMessage("You place the logs on the pyre.")
}

// placeBones loads bones onto the boat (TS itemOnPyre
// boat branch, :199-215): only chewed or mangled bones
// answer; the Firemaking gate refuses before anything is
// consumed. Chewed bones on a magic-log boat emit the
// diary credit.
func (p *barbarianPyres) placeBones(event *plugins.ItemOnObjectEvent, use *pyreUse) {
	t := p.tables()
	if t == nil {
		return
	}
	player := event.Player
	if event.ItemID != t.ChewedBonesID && event.ItemID != t.MangledBonesID {
		return
	}
	row := t.PyreLogByID(use.logsID)
	if row == nil {
		return
	}
	if firemakingLevel(player) < row.FiremakingLevel {
		player.SendMessage(fmt.Sprintf("You need a Firemaking level of at least %d to light that pyre.", row.FiremakingLevel))
		event.Handled = true
		return
	}
	if inv := player.Inventory(); inv != nil {
		inv.DeleteNumber(event.ItemID, 1)
	}
	use.bonesID = event.ItemID
	use.object = p.swap(event.Object, t.PyreBoatBonesID)
	player.SendMessage("You place the bones on the pyre.")
	if use.logsID == t.MagicLogsID && event.ItemID == t.ChewedBonesID {
		p.emitEvent(BarbarianPyreBuiltEventName, &BarbarianPyreBuiltPayload{
			Player: player, LogsID: use.logsID, BonesID: event.ItemID,
		})
	}
	event.Handled = true
}

// lightPyre lights the loaded pyre (TS itemOnPyre
// bones-boat branch, :217-241): a tinderbox or a
// firemaking bow answers; the Firemaking gate refuses
// before the XP lands. Lighting swaps to the lit loc and
// submits the 6-tick two-step task: float (spawning the
// spirit for mangled bones), then restore the site. No
// animation, sound, or success roll upstream.
func (p *barbarianPyres) lightPyre(event *plugins.ItemOnObjectEvent, key pyreKey, use *pyreUse) {
	t := p.tables()
	if t == nil {
		return
	}
	player := event.Player
	if event.ItemID != t.TinderboxID && (p.fm == nil || !p.fm.isFiremakingBow(player, event.ItemID)) {
		return
	}
	row := t.PyreLogByID(use.logsID)
	if row == nil {
		return
	}
	if firemakingLevel(player) < row.FiremakingLevel {
		player.SendMessage(fmt.Sprintf("You need a Firemaking level of at least %d to light that pyre.", row.FiremakingLevel))
		event.Handled = true
		return
	}
	grantPyreXP(player, game.SkillFiremaking, row.FiremakingXPTenths)
	use.object = p.swap(event.Object, t.PyreLitID)
	player.SendMessage("You light the pyre.")
	event.Handled = true
	floating := false
	task := game.NewTask(pyreLightTicks, func(cycle int64) bool {
		if p.pyres[key] != use {
			return true
		}
		tables := p.tables()
		if tables == nil {
			return true
		}
		if !floating {
			use.object = p.swap(use.object, tables.PyreFloatingID)
			floating = true
			if use.bonesID == tables.MangledBonesID {
				p.spawnFerociousSpirit(use)
			}
			return false
		}
		p.resetPyre(key, use)
		return true
	})
	task.Name = "BarbarianPyreTask"
	if tm := p.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

// spawnFerociousSpirit spawns the mangled-bones spirit
// at the pyre tile (TS spawnFerociousSpirit, :117-137):
// owned by the pyre's player (suppressing the ordinary
// respawn path), wander radius 0, expiring after 300
// ticks. A player who has left spawns nothing.
func (p *barbarianPyres) spawnFerociousSpirit(use *pyreUse) {
	if use == nil || use.player == nil || use.object == nil || !use.player.IsRegistered() {
		return
	}
	t := p.tables()
	if t == nil {
		return
	}
	npc := p.spawnSpiritNPC(t.FerociousSpiritID, use.object.Location(), use.player)
	if npc == nil {
		return
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	task := game.NewTask(spiritLifetimeTicks, func(cycle int64) bool {
		if npc.IsRegistered() {
			p.removeSpiritNPC(npc)
		}
		return true
	})
	task.Name = "BarbarianSpiritExpiry"
	if tm := p.taskManager(); tm != nil {
		tm.Schedule(task)
	}
}

// handleDisconnect releases every pyre the player owns
// (TS disconnected, :104-108): the site restores for the
// next player, and any pending lighting task no-ops on
// its identity guard.
func (p *barbarianPyres) handleDisconnect(event *plugins.PlayerDisconnectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	for key, use := range p.pyres {
		if use.player == event.Player {
			p.resetPyre(key, use)
		}
	}
}
