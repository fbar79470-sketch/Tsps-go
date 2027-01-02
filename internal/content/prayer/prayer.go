// Prayer: burying bones and scattering demonic ashes for
// Prayer XP, with the events other plugins use to bury,
// offer, or restore prayer (Prayer.plugin.js, 355 lines,
// upstream commit bfd81e3) and the prayer-recharge altar
// actions (objects/Altars.plugin.js, prayer half only).
//
// THE LOOP SHAPE: the smithing / Enchant Jewellery
// precedent — a per-player sessions map plus ONE global
// 1-tick TaskManager task (ensureTask / processTick). The
// task's Action receives the world cycle from
// TaskManager.Process, so the loop paces on the same clock
// the click's bury delay uses. A session buries one bone
// every two ticks until the inventory has no eligible bone,
// the player walks away, dies, or logs out. Starting a new
// burial stops any existing session first, exactly as TS
// stopBurial does on every accepted click.
//
// RESIDUALS (recorded, not silent):
//   - (a) The altar recharge cannot reset the drain
//     accumulator: PrayerState.pointDrain is unexported
//     (internal/game/combat_prayer.go:159) and no exported
//     reset exists (stopDrain, :387, is a method on the
//     unexported state). The recharge does everything else
//     (animation, sound, set-to-max, messages, events); the
//     reset needs a game seam from the coordinator.
//   - (b) The dead/dying altar guard checks hitpoints only:
//     there is no exported Dying accessor for a player
//     (Combat.dying is unexported; only the combatant
//     interface reads it). A player mid-death-sequence with
//     hitpoints still above 0 is not guarded.
//   - (c) The ground-only bury marks the stack
//     PendingRemoval directly: content has no
//     ItemOnGroundManager handle (plugins/core.go notes the
//     manager is owned by the cmd/server adapter), so the
//     DELETE fan-out of Deregister
//     (internal/game/grounditems.go:704) does not run. The
//     stack leaves the manager's list on its next Process
//     pass; viewers keep seeing it until then.
//   - (d) No SkillLevelUp emitter exists in Go, so the
//     level-up pop-up never pauses a sequential burial yet:
//     the pauseBurial handler is registered anyway (the
//     Enchant Jewellery precedent), exactly as TS registers
//     pauseBurial, so it starts working the moment the
//     emitter lands.
package prayer

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/plugins/skillactions"
)

// Constants (Prayer.plugin.js:22-31, 370-375;
// Altars.plugin.js:78-99).
const (
	// BuryDelayMs is the click delay for burying and
	// scattering (BURY_DELAY_MS, Prayer.plugin.js:22): two
	// OSRS game ticks.
	BuryDelayMs = 1200
	// BuryAnimation is the bury animation id
	// (BURY_ANIMATION, Prayer.plugin.js:23: human_pickupfloor).
	BuryAnimation = 827
	// DigMessage is the spam line sent when the bone is
	// consumed (Prayer.plugin.js:25).
	DigMessage = "You dig a hole in the ground..."
	// BuryMessage is the spam line sent on the tick after
	// the bone is consumed (Prayer.plugin.js:26).
	BuryMessage = "You bury the bones."
	// ScatterAnimation is the scatter animation id
	// (SCATTER_ANIMATION, Prayer.plugin.js:29:
	// farming_ingredient_sprinkle).
	ScatterAnimation = 2295
	// ScatterSoundID is the scatter sound id
	// (SCATTER_SOUND, Prayer.plugin.js:30: farming_sprinkle).
	ScatterSoundID = 2444
	// ScatterMessage is the spam line sent when ashes are
	// scattered (Prayer.plugin.js:390).
	ScatterMessage = "You scatter the ashes."
	// AltarAnimation is the pray-at-altar animation id
	// (Altars.plugin.js:16: human_pray).
	AltarAnimation = 645
	// RechargeMessage is the spam line sent when an altar
	// restores Prayer (Altars.plugin.js:96).
	RechargeMessage = "You recharge your Prayer points."
	// FullPrayerMessage is the full-Prayer line
	// (Altars.plugin.js:78).
	FullPrayerMessage = "You already have full Prayer points."
	// FullPrayerPointsMessage is the shrine's full-Prayer
	// line, with the capital P as captured
	// (Altars.plugin.js:282-285).
	FullPrayerPointsMessage = "You already have full Prayer Points."
	// GroundPickupRefusal is the line sent when a
	// ground-only bone cannot be picked up
	// (Prayer.plugin.js:148).
	GroundPickupRefusal = "I don't think those will fit in my backpack..."
	// BuryConfirmation is the ground-bury confirm prompt
	// title (Prayer.plugin.js:36).
	BuryConfirmation = "Bury the bones? (This grants Prayer XP)"
	// BuryWithoutAskingAttribute is the persisted attribute
	// for skipping the ground-bury confirm prompt
	// (Prayer.plugin.js:18).
	BuryWithoutAskingAttribute = "giant-lairs:bury-without-asking"
	// SequentialBuryingConfig is the plugin config key for
	// one-click sequential burying
	// (Prayer.plugin.js:39-42).
	SequentialBuryingConfig = "Prayer:sequentialBurying"
	// spamChatType is the chat channel for bury/scatter/
	// recharge lines (protocol.ChatTypeSpam, 105 — the game
	// package cannot import protocol, so the literal is
	// used; the woodcutting precedent).
	spamChatType = 105
	// sequentialBuryIntervalTicks is the ticks between
	// sequential burials (Task(2), Prayer.plugin.js:316).
	sequentialBuryIntervalTicks = 2
)

// prayer is the plugin's per-registration state: the TS
// module-level state (api, the burials map) as struct
// fields, per the Phase 21 race fix. One instance serves
// the registered Plugin value; tests build their own with
// newPrayer.
type prayer struct {
	api  *plugins.Api
	emit func(name string, payload any)
	// tables carries the loaded bone/ash rows. Nil until
	// the coordinator installs them (SetTables, before hub
	// Load — the woodcutting wiring precedent); a nil
	// table makes every lookup answer nil, so burying and
	// scattering are no-ops and no ground-click hook is
	// registered.
	tables *Tables
	// tasks is the directly-set TaskManager override (unit
	// tests set it); production leaves it nil and resolves
	// through the api instead — a Register-time capture
	// would read nil, because the TaskManager installs
	// after Load.
	tasks *game.TaskManager
	// membersWorld defaults true: the TS no-world fixture
	// path allows everything, and the dev world is a
	// members world. cmd/server installs the real flag
	// through SetMembersWorld before hub Load.
	membersWorld bool
	// isMembersItem answers an item definition's members
	// flag; installed through SetIsMembersItem before hub
	// Load, backed by the loaded cache definitions. A nil
	// lookup treats every item as non-members (the
	// woodcutting precedent).
	isMembersItem func(id int) bool
	// deregisterGroundItem removes a ground stack with the
	// manager's DELETE fan-out (GroundItemManager.Deregister);
	// installed through SetDeregisterGroundItem by cmd/server
	// once the ground-item manager exists. A nil deregister
	// (tests, standalone adapters) falls back to marking the
	// stack PendingRemoval, which the manager clears on its
	// next Process pass without the fan-out.
	deregisterGroundItem func(item *game.ItemOnGround)
	// sequentialOverride is the unit-test override for the
	// sequential-burying config; production leaves it nil
	// and reads the plugin config instead.
	sequentialOverride *bool
	// sessions maps each burying player to their active
	// sequential burial (the TS burials WeakMap,
	// Prayer.plugin.js:28). The global 1-tick task
	// advances them all.
	sessions map[*game.Player]*burialSession
	// taskScheduled guards ensureTask: the 1-tick global
	// task schedules once, on the first sequential burial.
	taskScheduled bool
	// tick is the last world cycle processTick ran on (the
	// woodcutting w.tick shape): burySequence paces the
	// first burial off it.
	tick int64
}

// newPrayer builds a prayer instance.
func newPrayer() *prayer {
	return &prayer{
		membersWorld: true,
		sessions:     make(map[*game.Player]*burialSession),
	}
}

// shared is the instance behind Plugin; SetTables,
// SetMembersWorld and SetIsMembersItem operate on it.
var shared = newPrayer()

func init() {
	plugins.Register(Plugin)
}

// SetTables installs the loaded bone/ash tables for the
// registered Plugin value (TS: the data files, resolved at
// load). cmd/server calls it before hub Load; it defaults
// to nil.
func SetTables(t *Tables) { shared.tables = t }

// TablesInstalled returns the installed tables for the
// registered Plugin value (for tests).
func TablesInstalled() *Tables { return shared.tables }

// SetMembersWorld installs the members-world flag for the
// registered Plugin value (TS: WorldDefinition.
// isMembersWorld()). cmd/server calls it before hub Load
// with the world definition's flag; it defaults true.
func SetMembersWorld(members bool) { shared.membersWorld = members }

// SetIsMembersItem installs the item-members lookup for the
// registered Plugin value. cmd/server calls it before hub
// Load, backed by the loaded cache definitions.
func SetIsMembersItem(fn func(id int) bool) { shared.isMembersItem = fn }

// SetDeregisterGroundItem installs the ground-stack remover
// for the registered Plugin value. cmd/server calls it once
// the ground-item manager exists, with its Deregister. A nil
// installer leaves the PendingRemoval fallback in place.
func SetDeregisterGroundItem(fn func(item *game.ItemOnGround)) {
	shared.deregisterGroundItem = fn
}

// Plugin is the registered Prayer plugin value.
var Plugin = shared.plugin()

func (p *prayer) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "Prayer",
		Description: "Burying bones and scattering demonic ashes for Prayer XP, with events other plugins use to bury, offer or restore prayer.",
		Members:     false,
		Register: func(api *plugins.Api) {
			p.api = api
			p.emit = api.EmitCustomEvent
			p.register(api)
		},
	}
}

// register wires the hooks (Prayer.plugin.js register +
// Altars.plugin.js register, prayer half only): the
// first-action bury/scatter, the ground-only bone hooks,
// the custom-event answerers, the burial interrupts, the
// level-up pause, and the altar recharge registrations.
// Attach-only, per the TS register shape.
func (p *prayer) register(api *plugins.Api) {
	api.OnItemFirstAction(p.buryBone)
	api.OnItemFirstAction(p.scatterAshes)
	api.PersistAttribute(BuryWithoutAskingAttribute, false)
	api.OnGroundItemPickup(p.takeGroundOnlyBones)
	if ids := p.groundOnlyBoneIDs(); len(ids) > 0 {
		api.OnGroundItemClick(ids, 3, p.buryGroundOnlyBone)
	}
	api.OnCustomEvent(GroundItemsTakeEventName, p.preventGroundOnlyBoneTransfer)
	api.OnCustomEvent(TelegrabCheckEventName, p.preventGroundOnlyBoneTelegrab)
	api.OnCustomEvent(BuryEventName, p.buryRequest)
	api.OnCustomEvent(BoneEventName, p.boneRequest)
	api.OnCanUseItem(p.interruptBurialForItem)
	api.OnPlayerLogout(p.stopBurialOnLogout)
	api.OnPlayerDisconnect(p.stopBurialOnDisconnect)
	api.OnPlayerDeath(p.stopBurialOnDeath)
	api.OnCustomEvent(skillactions.LevelUpPopupOpenedEventName, p.pauseBurial)
	api.OnObjectInteractionNamed("Altar", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": p.prayerAltar,
		"Pray":    p.prayerAltar,
	})
	api.OnObjectInteractionNamed("Altar of Guthix", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": p.prayerAltar,
	})
	api.OnObjectInteractionNamed("Chaos altar", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": p.prayAtChaosAltar,
	})
	api.OnObjectInteractionNamed("Altar of nature", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": p.natureAltar,
	})
	api.OnObjectInteractionNamed("Shrine", map[string]plugins.ObjectInteractionHandler{
		"Pray-at": p.prayAtShrine,
	})
	api.OnObjectInteractionNamed("Shrine of Ralos", map[string]plugins.ObjectInteractionHandler{
		"Bask": p.prayerAltar,
	})
	p.registerPrayerScoreboard253(api)
}

// ---- small helpers ----

// emitEvent emits a custom event through the captured emit
// func; a nil emit (before Register) drops the emit, which
// is the no-hooks default for every query (the mining
// precedent).
func (p *prayer) emitEvent(name string, payload any) {
	if p == nil || p.emit == nil {
		return
	}
	p.emit(name, payload)
}

// taskManager resolves the world's TaskManager lazily: the
// hub installs it after plugin Load (nil until installed,
// per the hub contract — cmd/server installs it from the
// built world), so a Register-time capture reads nil in
// production. The live Api value wins when present; the
// directly-set tasks field is the unit-test override. (The
// cooking/fletching taskManager pattern, Phase 32
// hub-contract lesson: lazy resolution, Schedule only on
// the tick goroutine.)
func (p *prayer) taskManager() *game.TaskManager {
	if p == nil {
		return nil
	}
	if p.api != nil {
		if tm := p.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return p.tasks
}

// ensureTask schedules the 1-tick global PrayerTask once,
// on the lazily-resolved TaskManager. Idempotent. A nil
// TaskManager schedules nothing and retries on the next
// call (the mining / smithing ensureTask shape).
func (p *prayer) ensureTask() {
	if p.taskScheduled {
		return
	}
	tm := p.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(cycle int64) bool {
		p.processTick(cycle)
		return false
	})
	task.Name = "PrayerTask"
	tm.Schedule(task)
	p.taskScheduled = true
}

// sendSpam sends a filterable chatbox line (sendSpam,
// Prayer.plugin.js:84-86: sendTypedMessage(ChatType.SPAM,
// text)).
func (p *prayer) sendSpam(player *game.Player, text string) {
	if player == nil {
		return
	}
	player.SendTypedMessage(spamChatType, text, "")
}

// removeInterface closes the player's open interfaces
// (PacketSender.sendInterfaceRemoval), through the
// DialogueSender seam (the trading/dialogue precedent: a
// session without a DialogueSender closes nothing).
func removeInterface(player *game.Player) {
	if player == nil || player.Session == nil {
		return
	}
	if sender, ok := player.Session.(interface{ SendInterfaceRemoval() }); ok && sender != nil {
		sender.SendInterfaceRemoval()
	}
}

// boneFor returns the bone row for item id, or nil (TS
// boneFor, Prayer.plugin.js:66-69).
func (p *prayer) boneFor(itemID int) *BoneRow {
	if p == nil {
		return nil
	}
	return p.tables.BoneFor(itemID)
}

// ashFor returns the ash row for item id, or nil (TS ashFor,
// Prayer.plugin.js:76-79).
func (p *prayer) ashFor(itemID int) *AshRow {
	if p == nil {
		return nil
	}
	return p.tables.AshFor(itemID)
}

// inventoryBoneFor returns the bone row for item id when the
// bone may be held in the inventory, or nil for a non-bone
// and for ground-only rows (TS inventoryBoneFor,
// Prayer.plugin.js:71-74).
func (p *prayer) inventoryBoneFor(itemID int) *BoneRow {
	if p == nil {
		return nil
	}
	return p.tables.InventoryBoneFor(itemID)
}

// groundOnlyBoneIDs returns the resolved ids of the
// ground-only bone rows for the click registration, or nil
// when no tables are installed.
func (p *prayer) groundOnlyBoneIDs() []int {
	if p == nil {
		return nil
	}
	return p.tables.GroundOnlyBoneIDs()
}

// sequentialBurying reports whether one Bury click continues
// through the inventory's bones (Prayer.plugin.js:39-42:
// world.json pluginConfig "Prayer:sequentialBurying", off
// by default). The unit-test override wins when set.
func (p *prayer) sequentialBurying() bool {
	if p == nil {
		return false
	}
	if p.sequentialOverride != nil {
		return *p.sequentialOverride
	}
	if p.api == nil {
		return false
	}
	return p.api.GetPluginConfig(SequentialBuryingConfig, false) == true
}

// prayerLevel reads the player's max Prayer level (the
// level gate reads the max, Prayer.plugin.js:238).
func prayerLevel(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(game.SkillPrayer)
}

// hitpoints reads the player's current Hitpoints level, or 0
// without a skill manager.
func hitpoints(player *game.Player) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().CurrentLevel(game.SkillHitpoints)
}
