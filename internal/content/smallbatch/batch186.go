package smallbatch

import (
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 186 small batch (docs/phases/PHASE186_PLAN.md):
// PvpTutorial, RisingSunInn, SkullPrevention,
// BountyHunterWeapons, DesertTreasureScoreboards,
// ClickTeleport, ChargeFade and TrainingSkeleton in this
// file; LeafyPalmTree, SandPits, Spade, AttackDummies and
// ZombiePirates in batch186_world.go; AncientRings,
// RingOfRecoil, Baraek and MartinThwait in
// batch186_items.go. Transcribed/reimplemented from
// tsps-main server/plugins; ids transcribed from upstream
// ItemIdentifiers/NpcIdentifiers. No verbatim imports.
//
// Named gaps: onCanAttack carries no message field, so the
// two refusal entries send their line themselves, only on
// method-carrying (chosen-attack) checks; the scoreboard /
// PvP-tutorial varp+varbit writes skip silently without
// cache gamevals (upstream throws for the scoreboard one).

// --- PvpTutorial --------------------------------------------------

const pvpTutorialVarp = "pvptut_active_tutorial"

var PvpTutorialPlugin = plugins.Plugin{
	Name:        "PvpTutorial",
	Description: "No PvP tutorial is active, so spells count the player's own runes in instances and on boats.",
	Register: func(api *plugins.Api) {
		instance.remember("PvpTutorial", api)
		api.OnPlayerLogin(noActivePvpTutorial)
	},
}

// noActivePvpTutorial is upstream noActiveTutorial: the
// active-tutorial varp starts at 0 on login and must read -1
// (no tutorial) or the client counts tutorial runes in
// instances. No cache gameval leaves it unsent, as upstream.
func noActivePvpTutorial(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarpId(pvpTutorialVarp)
	if err != nil || !ok {
		return
	}
	event.Player.SendVarp(id, -1)
}

// --- RisingSunInn -------------------------------------------------

const (
	emilyNPCID       = 1315 // EMILY
	risingSunPublicX = 2955
)

var RisingSunInnPlugin = plugins.Plugin{
	Name:        "RisingSunInn",
	Description: "Lets players talk to Emily across the Rising Sun Inn bar.",
	Register: func(api *plugins.Api) {
		instance.remember("RisingSunInn", api)
		api.OnNpcRoute(routeEmilyTalk)
	},
}

// routeEmilyTalk is upstream routeEmilyTalk: Emily behind
// the bar (wander bounds 2952-2956, 3371-3375) is talked to
// from the public side at range 2, ignoring the counter's
// projectile clip.
func routeEmilyTalk(event *plugins.NpcRouteEvent) {
	if event == nil || event.NpcID != emilyNPCID || event.ClickType != 1 {
		return
	}
	playerLoc := event.Player.Location()
	if playerLoc.Z != 0 || playerLoc.X < risingSunPublicX {
		return
	}
	loc := event.Location
	if loc.Z != 0 || loc.X < 2952 || loc.X > 2956 || loc.Y < 3371 || loc.Y > 3375 {
		return
	}
	event.Range = 2
	event.IgnoreProjectileClip = true
}

// --- SkullPrevention ----------------------------------------------

const (
	skullPreventionVarbit  = 13131 // skull_prevent_enabled
	skullPreventionMessage = "You cannot attack this target as it would result in you getting skulled."
)

var SkullPreventionPlugin = plugins.Plugin{
	Name:        "SkullPrevention",
	Description: "The PK Skull Prevention setting, which refuses attacks that would skull the player.",
	Register: func(api *plugins.Api) {
		instance.remember("SkullPrevention", api)
		api.OnCanAttack(blockSkullAttack)
	},
}

// blockSkullAttack is upstream blockSkullAttack. The Go
// can-attack event has no message field for the core to
// speak once per click, so the line is sent here only on
// method-carrying checks (the chosen attack); area-attack
// bystander and passive checks (method nil) stay silent.
func blockSkullAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsPlayer()
	if attacker == nil || target == nil || attacker.Session == nil {
		return
	}
	reader, ok := attacker.Session.(varbitReader)
	if !ok || reader.GetVarbit(skullPreventionVarbit) == 0 {
		return
	}
	if !game.WouldSkull(attacker, target) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	if event.Method != nil {
		attacker.SendMessage(skullPreventionMessage)
	}
}

// --- BountyHunterWeapons ------------------------------------------

// Imbued Bounty Hunter weapon ids (ItemIdentifiers,
// transcribed): dark bow (bh), abyssal dagger (bh) and its
// poisoned forms, Zuriel's staff (bh).
var bountyHunterWeaponIDs = map[int]bool{
	27853: true, // DARK_BOW_BH_
	27861: true, // ABYSSAL_DAGGER_BH_
	27863: true, // ABYSSAL_DAGGER_BH_P_
	27865: true, // ABYSSAL_DAGGER_BH_P_PLUS_
	27867: true, // ABYSSAL_DAGGER_BH_P_PLUS_PLUS_
	27920: true, // ZURIELS_STAFF_BH_
}

const bountyHunterWeaponMessage = "This weapon can only be used in the permitted PvP minigames and combat rings."

var BountyHunterWeaponsPlugin = plugins.Plugin{
	Name:        "BountyHunterWeapons",
	Description: "Restricts imbued Bounty Hunter weapons, like the dark bow (BH), abyssal daggers (BH) and Zuriel's staff (bh), to permitted PvP minigames and combat rings.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("BountyHunterWeapons", api)
		api.OnCanAttack(restrictBountyHunterWeapon)
	},
}

// restrictBountyHunterWeapon is upstream restrictWeapon:
// the area answerers (construction combat rings, FFA) reply
// to bounty-hunter:weapon-area; unanswered means refused.
// The refusal line follows the SkullPrevention shape (sent
// here, method-carrying checks only).
func restrictBountyHunterWeapon(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	if attacker == nil || !bountyHunterWeaponIDs[wornID(attacker, game.WeaponSlot)] {
		return
	}
	var target any
	if event.Target != nil {
		if tp := event.Target.AsPlayer(); tp != nil {
			target = tp
		} else {
			target = event.Target
		}
	}
	request := map[string]any{"attacker": attacker, "target": target, "allowed": false}
	instance.emit("BountyHunterWeapons", "bounty-hunter:weapon-area", request)
	if allowed, _ := request["allowed"].(bool); allowed {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	if event.Method != nil {
		attacker.SendMessage(bountyHunterWeaponMessage)
	}
}

// --- DesertTreasureScoreboards ------------------------------------

const (
	desertTreasureIIQuestKey = "desert_treasure_ii"
	dt2ScoreboardsVarbit     = "dt2_scoreboards"
)

var DesertTreasureScoreboardsPlugin = plugins.Plugin{
	Name:        "DesertTreasureScoreboards",
	Description: "Unlocks the Desert Treasure II post-quest scoreboards for players who completed the quest, setting the shared scoreboard varbit on login and completion.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("DesertTreasureScoreboards", api)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event != nil {
				refreshScoreboards(event.Player)
			}
		})
		api.OnCustomEvent("quest:completed", func(payload any) {
			if event, ok := payload.(*game.QuestCompletedEvent); ok && event != nil &&
				event.Key == desertTreasureIIQuestKey {
				refreshScoreboards(event.Player)
			}
		})
	},
}

// refreshScoreboards is upstream refresh: a completed
// Desert Treasure II sets the shared scoreboard varbit to
// at least 1 (normal; 2 is the awakened option the bosses
// own). No cache gameval skips silently (upstream throws).
func refreshScoreboards(p *game.Player) {
	if p == nil || p.Session == nil || cacheDefs == nil {
		return
	}
	request := &game.QuestStateRequest{Player: p, Key: desertTreasureIIQuestKey}
	instance.emit("DesertTreasureScoreboards", "quest:is-complete", request)
	if !request.Complete {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(dt2ScoreboardsVarbit)
	if err != nil || !ok {
		return
	}
	if reader, ok := p.Session.(varbitReader); ok && reader.GetVarbit(id) >= 1 {
		return
	}
	if sender, ok := p.Session.(varbitSender); ok {
		sender.SendVarbit(id, 1)
	}
}

// --- ClickTeleport ------------------------------------------------

const ctrlShiftClick = 2

var ClickTeleportPlugin = plugins.Plugin{
	Name:        "ClickTeleport",
	Description: "Lets staff teleport to a clicked tile with Ctrl+Shift click; for everyone else the click is a plain Ctrl-click walk.",
	Register: func(api *plugins.Api) {
		instance.remember("ClickTeleport", api)
		api.OnCustomEvent("player:world-input", clickTeleport)
	},
}

// clickTeleport is upstream clickTeleport: a Ctrl+Shift
// walk click (modifier flags 2) from a player allowed to
// ::tele jumps to the clicked tile on their own plane and
// takes the packet over.
func clickTeleport(payload any) {
	event, ok := payload.(*plugins.WorldInputEvent)
	if !ok || event == nil || event.Player == nil || event.PacketType != "move" {
		return
	}
	req, ok := event.Packet.(game.MovementRequest)
	if !ok || req.ModifierFlags != ctrlShiftClick {
		return
	}
	api := instance.apis["ClickTeleport"]
	if api == nil || api.Core() == nil || api.Core().Hub() == nil {
		return
	}
	if !api.Core().Hub().Commands().PlayerHasCommandRights(event.Player, "tele") {
		return
	}
	p := event.Player
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.SetLocation(game.Location{X: req.X, Y: req.Y, Z: p.Location().Z})
	event.Handled = true
}

// --- ChargeFade ---------------------------------------------------

const chargeFadeMessage = "<col=ef1020>Your magical charge fades away.</col>"

// chargeKeys holds each caster's private task key, so the
// ordinary cancelTasks(player) calls elsewhere cannot end
// the fade task (upstream's WeakMap of key objects).
var chargeKeys = struct {
	sync.Mutex
	byPlayer map[*game.Player]*struct{}
}{byPlayer: map[*game.Player]*struct{}{}}

func chargeKeyOf(p *game.Player) *struct{} {
	chargeKeys.Lock()
	defer chargeKeys.Unlock()
	key := chargeKeys.byPlayer[p]
	if key == nil {
		key = &struct{}{}
		chargeKeys.byPlayer[p] = key
	}
	return key
}

func dropChargeKey(p *game.Player) *struct{} {
	chargeKeys.Lock()
	defer chargeKeys.Unlock()
	key := chargeKeys.byPlayer[p]
	delete(chargeKeys.byPlayer, p)
	return key
}

var ChargeFadePlugin = plugins.Plugin{
	Name:        "ChargeFade",
	Description: "Tells the player 'Your magical charge fades away' when the Charge spell expires after 700 ticks.",
	Members:     true,
	Register: func(api *plugins.Api) {
		instance.remember("ChargeFade", api)
		api.OnCustomEvent("magic:charge-cast", chargeCast)
		api.OnPlayerLogout(chargeLogout)
	},
}

// chargeFadeDelay is upstream's task delay: ticks until the
// Charge expiry cycle, at least 1.
func chargeFadeDelay(until, now int64) int {
	delay := until - now
	if delay < 1 {
		delay = 1
	}
	return int(delay)
}

// chargeCast is upstream charged: a recast replaces the
// earlier fade task.
func chargeCast(payload any) {
	event, ok := payload.(*game.MagicChargeCastPayload)
	if !ok || event == nil || event.Player == nil {
		return
	}
	api := instance.apis["ChargeFade"]
	if api == nil {
		return
	}
	tm := api.GetTaskManager()
	if tm == nil {
		return
	}
	p := event.Player
	key := chargeKeyOf(p)
	tm.CancelTasks(key)
	var now int64
	if api.Core() != nil {
		now = api.Core().Cycle()
	}
	task := game.NewTask(chargeFadeDelay(event.Until, now), func(int64) bool {
		dropChargeKey(p)
		p.SendMessage(chargeFadeMessage)
		return true
	})
	task.Key = key
	tm.Schedule(task)
}

// chargeLogout is upstream cancel.
func chargeLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	key := dropChargeKey(event.Player)
	if key == nil {
		return
	}
	if api := instance.apis["ChargeFade"]; api != nil {
		if tm := api.GetTaskManager(); tm != nil {
			tm.CancelTasks(key)
		}
	}
}

// --- TrainingSkeleton ---------------------------------------------

const (
	trainingSkeletonID = 82 // SKELETON_13
	trainingSkeletonX  = 3109
)

var TrainingSkeletonPlugin = plugins.Plugin{
	Name:        "TrainingSkeleton",
	Description: "Respawns the Edgeville training skeleton at its post as soon as it dies, rather than after the normal delay.",
	Register: func(api *plugins.Api) {
		instance.remember("TrainingSkeleton", api)
		api.OnNpcDeath(trainingSkeletonDeath)
	},
}

func isTrainingSkeletonAtPost(npcID int, loc, spawn game.Location) bool {
	if npcID != trainingSkeletonID {
		return false
	}
	for _, point := range []game.Location{loc, spawn} {
		if point.X == trainingSkeletonX && (point.Y == 3518 || point.Y == 3517) {
			return true
		}
	}
	return false
}

// trainingSkeletonDeath is upstream's onNpcDeath: skip the
// default respawn and queue a fresh skeleton at the post
// (it appears next cycle through the spawn queue).
func trainingSkeletonDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	spawn := event.NPC.Spawn
	if !isTrainingSkeletonAtPost(event.NpcID, event.Location, spawn) {
		return
	}
	event.NPC.SetSkipDefaultRespawn(true)
	if spawn.X == 0 && spawn.Y == 0 {
		spawn = event.Location
	}
	if api := instance.apis["TrainingSkeleton"]; api != nil {
		api.SpawnNpc(trainingSkeletonID, spawn, nil)
	}
}
