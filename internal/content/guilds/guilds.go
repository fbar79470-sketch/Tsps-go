// Package guilds is the Go port of the guild area plugins
// (plugins/areas/CooksGuild, CraftingGuild, ChampionsGuild,
// MiningGuild, RangingGuild, MythsGuild and MythsGuildBarrier,
// commit bfd81e3; Phase 99, PHASE99_PLAN.md). Each upstream
// plugin is one plugin value here; the Fishing Guild door rides
// the fishing package, as upstream rides Guild.Fishing.js.
//
// Loc ids are the rev-242 cache gameval ids upstream resolves
// through CacheDefinitions.getLocId, transcribed as constants
// (the doors-catalog precedent); npc/item ids are the upstream
// identifier-table values. No verbatim imports: the ranging
// ticket-exchange rows are transcribed to Go literals.
package guilds

import (
	"math/rand"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// state is the shared instance behind the seven plugins: the
// Api/emit surface (set at each Register; every plugin gets its
// own Api but they share the hub), the members-world flag for
// the Mining Guild inner doors, and the mineral roll source.
type state struct {
	api          *plugins.Api
	emit         func(name string, payload any)
	membersWorld bool
	randFloat    func() float64
}

var shared = &state{membersWorld: true, randFloat: rand.Float64}

// SetMembersWorld installs the members-world flag (the
// boltenchanting precedent): cmd/server calls it before hub
// Load. The default true is the TS no-world fixture.
func SetMembersWorld(members bool) { shared.membersWorld = members }

func (s *state) bind(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *state) emitEvent(name string, payload any) {
	if s != nil && s.emit != nil {
		s.emit(name, payload)
	}
}

// later schedules action after ticks on the world TaskManager
// (the upstream TaskManager.submit one-shot Task). A nil task
// manager (no world) drops the action, the woodcutting
// precedent.
func (s *state) later(name string, ticks int, action func()) {
	if s == nil || s.api == nil || action == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(max(1, ticks), func(int64) bool {
		action()
		return true
	})
	task.Name = name
	tm.Schedule(task)
}

// forceMove schedules a ForceMovementTask glide (delay ticks
// until the landing move), as upstream submits it.
func (s *state) forceMove(player *game.Player, delay int, fm *game.ForceMovement) {
	if s == nil || s.api == nil || player == nil {
		return
	}
	tm := s.api.GetTaskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewForceMovementTask(player, delay, fm).Task())
}

// wornName is the display name of the item worn in slot, ""
// for an empty slot (wornName upstream).
func wornName(player *game.Player, slot int) string {
	if player == nil || player.Equipment() == nil {
		return ""
	}
	item := player.Equipment().ItemAt(slot)
	if !item.IsValid() || item.ID() <= 0 {
		return ""
	}
	return player.ItemName(item.ID())
}

// capePerk asks "skillcape:has-perk" for skill (COOKING /
// CRAFTING upstream): a worn skillcape, max cape or variant.
func (s *state) capePerk(player *game.Player, skill string) bool {
	req := &game.SkillcapePerkRequest{Player: player, Skill: skill}
	s.emitEvent(game.SkillcapeHasPerkEventName, req)
	return req.Result
}

// diaryCompleteRequest is the "diary:is-complete" query; the
// diaries answerer reads/writes fields by reflection.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

// diaryComplete asks whether a diary tier is complete.
func (s *state) diaryComplete(player *game.Player, diary, tier string) bool {
	req := &diaryCompleteRequest{Player: player, Diary: diary, Tier: tier}
	s.emitEvent("diary:is-complete", req)
	return req.Complete
}

// diaryTaskEvent is the "diary:task" payload.
type diaryTaskEvent struct {
	Player    *game.Player
	Diary     string
	Task      string
	Completed bool
}

func (s *state) diaryTask(player *game.Player, diary, task string) {
	s.emitEvent("diary:task", &diaryTaskEvent{Player: player, Diary: diary, Task: task})
}

// startDialogue plays one named transcript variant of an NPC
// ("npc-dialogue:start" upstream): the head chef's refusals,
// the Master Crafter's welcome, the Guildmaster, the doorman.
func (s *state) startDialogue(player *game.Player, npcID int, variant string) {
	req := &game.StartNamedRequest{
		Player: player, NPCID: npcID, HasNPCID: true,
		Variant: variant, HasVariant: true,
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
}

// skillLevels reads (current, base) for a skill.
func skillLevels(player *game.Player, skill int) (int, int) {
	if player == nil || player.Skills() == nil {
		return 0, 0
	}
	return player.Skills().CurrentLevel(skill), player.Skills().MaxLevel(skill)
}

// objectSender is the per-player loc send surface
// (PacketSender.sendObject / sendObjectRemoval / sendSound);
// *session.Session satisfies it.
type objectSender interface {
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
	SendSound(soundID, volume, delay int)
}

func senderOf(player *game.Player) objectSender {
	if player == nil || player.Session == nil {
		return nil
	}
	s, _ := player.Session.(objectSender)
	return s
}

// privateAreaOf reads a GameObject's private area when it
// carries one (the woodcutting guild precedent).
func privateAreaOf(obj plugins.GameObject) *game.PrivateArea {
	if pa, ok := obj.(interface{ PrivateArea() *game.PrivateArea }); ok {
		return pa.PrivateArea()
	}
	return nil
}

func lower(s string) string { return strings.ToLower(s) }
