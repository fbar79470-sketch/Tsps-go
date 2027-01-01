package main

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/persist"
	"osrs-go-server/internal/plugins"
)

// Spellbook and autocast login restore: the cmd/server adapter
// between the carried save (persist.PlayerSave) and the live
// Player state (internal/game). It follows the sailing/relations
// entry-load precedents in savewiring.go exactly: a small
// applyEntry* function called from prepareCarriedSave, in both
// the carried-save and new-character branches, before the
// player is queued, so no tick can read the state half-loaded.

// applyEntrySpellbook restores the carried save's spellbook onto
// the live player (PlayerSave.ts:641,
// player.setSpellbook(this.spellBook)): the book is session-only
// state on Player (default NORMAL), and the save holds its
// interface id. The bootstrap's tab-6 mount and varbit 4070
// still read the save directly (session/bootstrap.go); this sets
// the live state the spellbook and autocast systems read. A nil
// player or save is a no-op; an unknown interface id reads
// NORMAL (game.SpellbookForInterfaceID).
func applyEntrySpellbook(p *game.Player, carried *persist.PlayerSave) {
	if p == nil || carried == nil {
		return
	}
	p.SetSpellbook(game.SpellbookForInterfaceID(carried.SpellBook.InterfaceID))
}

// restoreEntryAutocast restores the carried save's autocast
// spell on login (Player.onLogin, Player.ts:795-800), through
// game.RestoreAutocastOnLogin: a spell whose book is not the
// player's clears it, a spell the wielded staff can't cast
// clears it, and a spell with no staff equipped is remembered
// as the default. It runs in AddPlayer after
// game.AssignWeaponInterface, mirroring the TS onLogin order
// (WeaponInterfaceManager.assign first, then the autocast
// restore). The carried save is the player's own save; a nil
// player or save is a no-op.
func restoreEntryAutocast(p *game.Player, carried *persist.PlayerSave) {
	if p == nil || carried == nil {
		return
	}
	game.RestoreAutocastOnLogin(p, carried.AutocastSpellId)
}

// InstallSpellListeners wires the magic listeners' spell seams
// (listeners.SpellHooks, see internal/listeners/spellhooks.go)
// for a player entering the world: the cache spell-name
// lookup, the spell-widget-group check, the spellbook read, the combat spell cast, the
// spell-on-item, spell-on-object, and spell-cast hook emits, the rune/disabled gates, and the
// tick-task scheduling for delayed spell effects. Called once per entering player in
// AddPlayer, next to InstallCombatListeners. Every seam is
// nil-safe: a nil definitions facade skips the cache-name
// fallback (ids resolve by id only) and the group check (no
// widget group counts as a spell group), a nil world leaves the
// task seam unset (delayed spell effects cannot run), a nil
// hub leaves the spell emits unset (no hooks are
// wired), and the gate adapters read the game.Hooks spell
// fields at call time (populated by InstallCombatHooks in
// buildServer) so a hub installed after this call still takes
// effect.
//
// EmitSpellOnNpc wires the hub onSpellOnNpc family
// (PluginManager.emitSpellOnNpc, PluginManager.ts:
// 1967-1973; added Phase 187 for Monster Inspect), so a
// hook can claim a scripted cast. The listener casts are
// standard-book casts, so the
// gate adapters pass SpellbookNormal; alchemy/telegrab carry
// no CombatSpell, so SpellDisabled receives nil for the spell.
func InstallSpellListeners(deps *listeners.Deps, hub *plugins.Hub, defs *cache.CacheDefinitions, world *game.World) {
	if deps == nil {
		return
	}
	if hub != nil {
		deps.SpellHooks.EmitSpellOnItem = func(ev *listeners.SpellOnItemEvent) bool {
			if ev == nil {
				return false
			}
			hubEvent := &plugins.SpellOnItemEvent{
				Player:      ev.Player,
				SpellName:   ev.SpellName,
				SpellWidget: ev.SpellWidget,
				SpellItemID: ev.SpellItemID,
				ItemID:      ev.ItemID,
				Slot:        ev.Slot,
				Cycle:       ev.Cycle,
				Handled:     ev.Handled,
			}
			handled := hub.EmitSpellOnItem(hubEvent)
			ev.Handled = hubEvent.Handled
			return handled
		}
		deps.SpellHooks.EmitSpellOnObject = func(ev *listeners.SpellOnObjectEvent) bool {
			if ev == nil {
				return false
			}
			// ObjectEntry and plugins.GameObject carry the
			// same pinned accessors (ID/Location/Type/Face),
			// so the listener object satisfies the hub event
			// directly; a nil entry reads as a nil GameObject.
			var obj plugins.GameObject
			if ev.Object != nil {
				obj = ev.Object
			}
			hubEvent := &plugins.SpellOnObjectEvent{
				Player:      ev.Player,
				Object:      obj,
				ObjectID:    ev.ObjectID,
				SpellWidget: ev.SpellWidget,
				SpellChild:  ev.SpellChild,
				SpellItemID: ev.SpellItemID,
				SpellID:     ev.SpellID,
				Location:    ev.Location,
				Handled:     ev.Handled,
			}
			handled := hub.EmitSpellOnObject(hubEvent)
			ev.Handled = hubEvent.Handled
			return handled
		}
		deps.SpellHooks.EmitSpellOnNpc = func(ev *listeners.SpellOnNpcEvent) bool {
			if ev == nil {
				return false
			}
			hubEvent := &plugins.SpellOnNpcEvent{
				Player:       ev.Player,
				NPC:          ev.NPC,
				NpcID:        ev.NpcID,
				NpcIndex:     ev.NpcIndex,
				Spell:        ev.Spell,
				SpellID:      ev.SpellID,
				Location:     ev.Location,
				ConsumeRunes: ev.ConsumeRunes,
				Handled:      ev.Handled,
			}
			handled := hub.EmitSpellOnNpc(hubEvent)
			ev.Handled = hubEvent.Handled
			return handled
		}
		deps.SpellHooks.EmitSpellCast = func(ev *listeners.SpellCastEvent) bool {
			if ev == nil {
				return false
			}
			hubEvent := &plugins.SpellCastEvent{
				Player:      ev.Player,
				SpellName:   ev.SpellName,
				SpellWidget: ev.SpellWidget,
				SpellItemID: ev.SpellItemID,
				OpID:        ev.OpID,
				Handled:     ev.Handled,
			}
			handled := hub.EmitSpellCast(hubEvent)
			ev.Handled = hubEvent.Handled
			return handled
		}
	}
	if defs != nil {
		deps.SpellHooks.SpellName = func(widgetID, itemID int) (string, bool) {
			return defs.GetSpellName(widgetID, itemID)
		}
		deps.SpellHooks.IsSpellWidgetGroup = func(groupID int) bool {
			return defs.IsSpellWidgetGroup(groupID)
		}
	}
	deps.SpellHooks.SpellbookInterfaceID = func(p *game.Player) int {
		if p == nil {
			return game.SpellbookNormal.InterfaceID()
		}
		return p.Spellbook().InterfaceID()
	}
	deps.SpellHooks.CastSpell = func(attacker *game.Player, target *game.Mobile, spell game.CombatSpell) {
		if attacker == nil || target == nil || spell == nil {
			return
		}
		attacker.GetCombat().CastSpellOn(target, spell)
	}
	deps.SpellHooks.SpellRuneBypass = func(p *game.Player, spellID, itemID int) bool {
		if fn := game.Hooks.SpellRuneBypass; fn != nil {
			return fn(p, game.SpellbookNormal, spellID, itemID)
		}
		return false
	}
	deps.SpellHooks.SpellDisabled = func(p *game.Player, spellID int, spell any) bool {
		fn := game.Hooks.SpellDisabled
		if fn == nil {
			return false
		}
		var cs game.CombatSpell
		if s, ok := spell.(game.CombatSpell); ok {
			cs = s
		}
		return fn(p, game.SpellbookNormal, spellID, cs)
	}
	deps.SpellHooks.CheckSpellRuneSource = func(p *game.Player, missing []game.Item) bool {
		if fn := game.Hooks.CheckSpellRuneSource; fn != nil {
			return fn(p, missing)
		}
		return false
	}
	deps.SpellHooks.ConsumeSpellRuneSource = func(p *game.Player, missing []game.Item) {
		if fn := game.Hooks.ConsumeSpellRuneSource; fn != nil {
			fn(p, missing)
		}
	}
	if world != nil {
		deps.SpellHooks.ScheduleTask = func(task *game.Task) {
			if task != nil {
				world.Tasks().Schedule(task)
			}
		}
		// Teleports fail closed without a task submitter (no task starts,
		// runes are never spent): the teleport task runs on the world's
		// TaskManager, same as SpellHooks.ScheduleTask above.
		game.SetTeleportTaskSubmit(func(task *game.Task) {
			if task != nil {
				world.Tasks().Schedule(task)
			}
		})
	}
	// The onCanTeleport first-answer gate (phase 58: Agility's
	// blockTeleportMidObstacle is its first consumer): the
	// teleport handler asks the hub before a teleport starts.
	game.OnCanTeleport = canTeleportAdapter(hub)
}

// canTeleportAdapter translates a game can-teleport gate query
// to the hub onCanTeleport emit (PluginManager.emitCanTeleport,
// PluginManager.ts:1379-1392) and returns its tri-state
// answer: false denies, true allows, nil is no opinion. The
// destination and spell name pass through (empty when the
// caller has none).
func canTeleportAdapter(hub *plugins.Hub) func(player *game.Player, wildernessLevelLimit int, destination game.Location, spellName string) *bool {
	return func(player *game.Player, wildernessLevelLimit int, destination game.Location, spellName string) *bool {
		if hub == nil {
			return nil
		}
		return hub.EmitCanTeleport(player, wildernessLevelLimit, destination, spellName)
	}
}
