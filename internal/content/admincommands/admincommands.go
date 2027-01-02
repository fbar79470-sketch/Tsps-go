// Package admincommands is the Go port of the AdminCommands plugin
// (server/plugins/commands/AdminCommands.plugin.js), the staff-command
// plugin. This package starts with the first command the Go port
// registers — ::item — and is the home later admin commands
// (::give, ::clearinv, ...) port into; the registration pattern
// established here (one Plugin value, one Register function calling
// api.RegisterCommand per command) is the one they follow.
// ::unlockprayers (Phase 64) follows it too. ::npc (Phase 67)
// ports npcSpawnCommand from the same plugin; ::npcperm and
// ::npcs remain unported.
//
// The ::item port is faithful to AdminCommands.plugin.js:1623-1635:
// default amount 1, amount capped at Number.MAX_SAFE_INTEGER, invalid
// args print "Usage: ::item id [amount]", success prints "Spawned
// item {id} x{amount}.", rights gate ADMINISTRATOR. The id is NOT
// validated against item definitions in this command (unlike the
// ::items search UI, which checks CacheDefinitions.hasItem): an
// unknown id goes through the inventory's add exactly like any other
// id — non-stackable per the definition source's DEFAULT shape, one
// item per slot, at most 28, then "You couldn't hold all those
// items." — and the success message still prints, because TS prints
// it unconditionally after adds.
//
// One deliberate deviation, forced by the language change: JS
// parseInt returns a float, so ::item 99999999999999999999 gives TS
// an id of 1e20 and prints it back as 100000000000000000000. Go has
// no float ids, so parseIntArg saturates at math.MaxInt64 and the
// same input prints 9223372036854775807. The divergence is observable
// only for ids >= 2^63 — no real item id is near that range — and
// the inventory behaviour (non-stackable, one per slot) is identical
// either way. Pinned by TestParseIntArgSaturates.
package admincommands

import (
	"fmt"
	"math"
	"strings"

	"osrs-go-server/internal/content/prayerunlocks"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// maxSafeInteger is Number.MAX_SAFE_INTEGER (2^53 - 1): the amount
// cap in the upstream command (AdminCommands.plugin.js:1631).
const maxSafeInteger = 9007199254740991

// parseIntWhitespace is the leading-whitespace set JS parseInt skips
// (String trim's WhiteSpace + LineTerminator, matching the cutset the
// command parser uses in internal/game/commands.go).
const parseIntWhitespace = " \t\n\v\f\r\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000\ufeff"

// parseIntArg ports parseIntArg (AdminCommands.plugin.js:172-175):
// Number.parseInt(value, 10), NaN → invalid. Leading whitespace is
// skipped, then an optional sign, then leading ASCII decimal digits
// ("12abc" → 12, "0x10" → 0, "1.5" → 1, "1e3" → 1, "+7" → 7, "-5" →
// -5); no digits at all → invalid. The value accumulates into int64
// and saturates at math.MaxInt64 / math.MinInt64 on overflow — JS
// keeps a float here (see the package comment for the one observable
// consequence, ids >= 2^63).
func parseIntArg(value string) (int64, bool) {
	s := strings.TrimLeft(value, parseIntWhitespace)
	if s == "" {
		return 0, false
	}
	negative := false
	if s[0] == '+' || s[0] == '-' {
		negative = s[0] == '-'
		s = s[1:]
	}
	if s == "" || s[0] < '0' || s[0] > '9' {
		return 0, false
	}
	var magnitude uint64
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		digit := uint64(s[i] - '0')
		if magnitude > (math.MaxUint64-digit)/10 {
			// Further digits cannot change the saturated result.
			if negative {
				return math.MinInt64, true
			}
			return math.MaxInt64, true
		}
		magnitude = magnitude*10 + digit
	}
	if negative {
		if magnitude > uint64(math.MaxInt64)+1 {
			return math.MinInt64, true
		}
		if magnitude == uint64(math.MaxInt64)+1 {
			return math.MinInt64, true
		}
		return -int64(magnitude), true
	}
	if magnitude > uint64(math.MaxInt64) {
		return math.MaxInt64, true
	}
	return int64(magnitude), true
}

// itemCommand is the ::item handler
// (AdminCommands.plugin.js:1623-1635). Parts is the parsed command:
// Parts[0] is the base name, Parts[1] the id, Parts[2] the optional
// amount; extra parts are ignored, as in TS.
// teleCommand ports ::tele (AdminCommands.plugin.js:979-993):
// raw placement at x y [z] (z defaults to the current plane),
// usage message on bad args, ADMINISTRATOR gate. Phase 70
// port: the AgentMcp command tool's examples lean on it.
func teleCommand(api *plugins.Api, e *game.CommandEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	// Phase 218: a non-coordinate argument asks the
	// adminpanel:teleport-destinations catalogue.
	if len(e.Parts) >= 2 {
		if _, ok := parseIntArg(e.Parts[1]); !ok {
			return teleCatalogue218(api, e)
		}
	}
	if len(e.Parts) < 3 || len(e.Parts) > 4 {
		e.Player.SendMessage("Usage: ::tele x y [z] | ::tele <name>|list")
		return true
	}
	x, okX := parseIntArg(e.Parts[1])
	y, okY := parseIntArg(e.Parts[2])
	z := int64(e.Player.Location().Z)
	okZ := true
	if len(e.Parts) == 4 {
		z, okZ = parseIntArg(e.Parts[3])
	}
	if !okX || !okY || !okZ {
		e.Player.SendMessage("Usage: ::tele x y [z] | ::tele <name>|list")
		return true
	}
	e.Player.SetLocation(game.Location{X: int(x), Y: int(y), Z: int(z)})
	return true
}

func itemCommand(e *game.CommandEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	var id int64
	var ok bool
	if len(e.Parts) > 1 {
		id, ok = parseIntArg(e.Parts[1])
	}
	if !ok {
		e.Player.SendMessage("Usage: ::item id [amount]")
		return true
	}
	amount := int64(1)
	if len(e.Parts) > 2 {
		var amountOk bool
		amount, amountOk = parseIntArg(e.Parts[2])
		if !amountOk {
			e.Player.SendMessage("Usage: ::item id [amount]")
			return true
		}
	}
	if id < 0 || amount <= 0 {
		e.Player.SendMessage("Usage: ::item id [amount]")
		return true
	}
	cappedAmount := amount
	if cappedAmount > maxSafeInteger {
		cappedAmount = maxSafeInteger
	}
	e.Player.Inventory().Adds(int(id), int(cappedAmount))
	e.Player.SendMessage(fmt.Sprintf("Spawned item %d x%d.", id, cappedAmount))
	return true
}

// maxNpcCommandSpawns is MAX_NPC_COMMAND_SPAWNS
// (AdminCommands.plugin.js:46): the per-command spawn cap.
const maxNpcCommandSpawns = 20

// maxNpcTypeID is MAX_NPC_TYPE_ID (AdminCommands.plugin.js:47):
// NPC updates encode the definition id in 16 bits.
const maxNpcTypeID = 0xffff

// npcCommand is the ::npc handler (npcSpawnCommand +
// spawnNpcs + validateNpcSpawn, AdminCommands.plugin.js:
// 302-371). It spawns amount copies (default 1, capped at
// 20) of the NPC at the player's tile, offsetting repeats
// in the TS 3x3 pattern, and reports with the TS messages.
// Two TS warning paths have no Go seam and are not ported:
// the world-capacity refusal (Go's QueueAddNPC never fails,
// so the branch is unreachable) — the model-visibility and
// local-display warnings ARE ported (Api.NpcSpawnInfo +
// Player.LocalNPCs). Spawns are unowned, as TS NPC.create
// leaves them; TS also adds the NPC to the player's
// private area, which Go's spawner only does for owned
// spawns, so a command spawn inside a house instance may
// not sync (documented residual, gap 50).
func npcCommand(api *plugins.Api, e *game.CommandEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	p := e.Player
	var id int64
	var ok bool
	if len(e.Parts) > 1 {
		id, ok = parseIntArg(e.Parts[1])
	}
	amount := int64(1)
	amountOk := true
	if len(e.Parts) > 2 {
		amount, amountOk = parseIntArg(e.Parts[2])
	}
	if !ok || id < 0 || !amountOk || amount < 1 {
		p.SendMessage("Usage: ::npc id [amount]")
		return true
	}
	name, hasModel, loaded := "", false, false
	if api != nil && id <= maxNpcTypeID {
		name, hasModel, loaded = api.NpcSpawnInfo(int(id), p)
	}
	if id > maxNpcTypeID || !loaded {
		p.SendMessage(fmt.Sprintf("NPC %d is not loaded in this world. For custom NPCs, save your changes, restart the world and reconnect, then try again.", id))
		return true
	}
	origin := p.Location()
	spawnCount := amount
	if spawnCount > maxNpcCommandSpawns {
		spawnCount = maxNpcCommandSpawns
	}
	spawned := int64(0)
	for i := int64(0); i < spawnCount; i++ {
		loc := origin
		if i > 0 {
			loc.X = origin.X + int(i%3) - 1
			loc.Y = origin.Y + int(i/3%3) - 1
		}
		npc := api.SpawnNpc(int(id), loc, nil)
		if npc == nil {
			break
		}
		if npc.Hitpoints <= 0 {
			npc.Hitpoints = 10
		}
		spawned++
	}
	if spawned > 0 {
		count := fmt.Sprintf("%d", spawned)
		if spawned != amount {
			count = fmt.Sprintf("%d of %d", spawned, amount)
		}
		limit := ""
		if amount > maxNpcCommandSpawns {
			limit = fmt.Sprintf(" (limit: %d per command)", maxNpcCommandSpawns)
		}
		p.SendMessage(fmt.Sprintf("Spawned %s x %s (%d) at %d,%d,%d%s.", count, name, id, origin.X, origin.Y, origin.Z, limit))
		if !hasModel {
			p.SendMessage(fmt.Sprintf("NPC %d is registered, but its current form has no visible model. Check the NPC's models and transforms.", id))
		}
		if len(p.LocalNPCs())+int(spawned) > game.MaxLocalNPCs {
			p.SendMessage(fmt.Sprintf("You are at the nearby NPC display limit (%d); some spawns may be hidden. Remove nearby NPCs or move to a quieter area.", game.MaxLocalNPCs))
		}
	}
	return true
}

// unlockPrayersCommand is the ::unlockprayers handler
// (AdminCommands.plugin.js:1645-1649): the argument picks
// Preserve (0), Rigour (1) or Augury (2) and the
// prayer:unlock event grants it. TS indexes
// [PRESERVE, RIGOUR, AUGURY] with parseIntArg(parts[1])
// and emits unconditionally: a missing, unparsable or
// out-of-range argument indexes undefined and the emit
// carries an undefined prayer, which PrayerUnlocks'
// handler ignores. Go emits the same way, with prayer
// -1 for the undefined case (the UnlockPrayerRequest
// contract ignores it). The command prints nothing and
// always claims the input, as TS returns true.
func unlockPrayersCommand(api *plugins.Api, e *game.CommandEvent) bool {
	if e == nil || e.Player == nil {
		return false
	}
	prayer := -1
	if len(e.Parts) > 1 {
		if idx, ok := parseIntArg(e.Parts[1]); ok && idx >= 0 && idx < 3 {
			prayer = [3]int{game.PrayerPreserve, game.PrayerRigour, game.PrayerAugury}[idx]
		}
	}
	if api != nil {
		api.EmitCustomEvent(prayerunlocks.UnlockEventName, &prayerunlocks.UnlockPrayerRequest{
			Player: e.Player, Prayer: prayer,
		})
	}
	return true
}

// Plugin is the registered AdminCommands plugin value: name and
// description from the plugin file (AdminCommands.plugin.js:969-970).
// ::item, ::unlockprayers and ::npc are registered so far; later
// admin commands register in this same Register function.
var Plugin = plugins.Plugin{
	Name:        "AdminCommands",
	Description: "Staff commands: teleporting, items and spawns, levels, kicks, mutes and bans, reloading data, and logging and debug tools.",
	Register: func(api *plugins.Api) {
		api.RegisterCommand("tele", func(e *game.CommandEvent) bool {
			return teleCommand(api, e)
		}, game.RightsAdministrator, "Teleport to coordinates")
		api.RegisterCommand("item", itemCommand, game.RightsAdministrator, "Spawn an item")
		api.RegisterCommand("unlockprayers", func(e *game.CommandEvent) bool {
			return unlockPrayersCommand(api, e)
		}, game.RightsOwner, "Unlock prayer")
		api.RegisterCommand("npc", func(e *game.CommandEvent) bool {
			return npcCommand(api, e)
		}, game.RightsOwner, "Spawn NPC")
	},
}

func init() {
	plugins.Register(Plugin)
}
