package areas

import (
	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Phase 121 areas batch 2 shared helpers: fade overlay
// (174/script 948), ghostspeak, slayer:on-task, seq resolve.

const (
	fadeUID       = (161 << 16) | 1
	fadeInterface = 174
	fadeScript    = 948
	fadeCycles    = 50
	spamChatType  = 105
	coinsID       = 995
)

type fadeSender interface {
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendVarbit(id, value int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendObject(id, x, y, z, typ, face int)
	SendObjectRemoval(x, y, z, typ, face int)
}

func fadeSenderOf(p *game.Player) fadeSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(fadeSender)
	return s
}

// fade mounts overlay 174 driven by script 948; alpha is the
// darkened level (255 full, 200 Dorgeshuun guides).
func fade(p *game.Player, out bool, alpha int) {
	snd := fadeSenderOf(p)
	if snd == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(alpha),
		protocol.ScriptArgInt(fadeCycles),
	}
	if out {
		args[1] = protocol.ScriptArgInt(alpha)
		args[3] = protocol.ScriptArgInt(0)
	}
	snd.MountSubInterfaceWithOptions(fadeUID, fadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{{ScriptID: fadeScript, Args: args}},
		})
}

func closeFade(p *game.Player) {
	if snd := fadeSenderOf(p); snd != nil {
		snd.CloseSubInterface(fadeUID)
	}
}

// seqID resolves a gameval seq name via cache; -1 absent.
func (s *state) seqID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetSeqId(name); err == nil && ok {
		return id
	}
	return -1
}

// understandsGhosts: PortPhasmatysBarrier.plugin.js
// understandsGhosts — ghostspeak amulet 552/4250 worn, or
// Morytania legs 2+ (13113-13115).
func understandsGhosts(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	switch p.Equipment().ItemAt(game.AmuletSlot).ID() {
	case 552, 4250:
		return true
	}
	switch p.Equipment().ItemAt(game.LegSlot).ID() {
	case 13113, 13114, 13115:
		return true
	}
	return false
}

func wearsGhostspeak(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	id := p.Equipment().ItemAt(game.AmuletSlot).ID()
	return id == 552 || id == 4250
}

func (s *state) onSlayerTask(p *game.Player, npc *game.NPC) bool {
	req := &slayer.SlayerTaskEvent{Player: p, NPC: npc}
	s.emitEvent("slayer:on-task", req)
	return req.OnTask
}

// ownPendingAttack: refusal aloud only for the player's own
// pending, non-auto-retaliating attack on target.
func ownPendingAttack(p *game.Player, target *game.NPC) bool {
	if p == nil || target == nil {
		return false
	}
	combat := p.GetCombat()
	if combat == nil {
		return false
	}
	return combat.Target() == &target.Mobile && !combat.IsAutoRetaliating()
}

func boolPtr(v bool) *bool { return &v }

// npcName resolves an NPC's definition name via cache; ""
// without cache.
func (s *state) npcName(npc *game.NPC) string {
	if npc == nil || s.defs == nil {
		return ""
	}
	if def := s.defs.GetNpc(npc.ContentID()); def != nil {
		return def.Name
	}
	return ""
}

// diaryCompleteRequest is the "diary:is-complete" query.
type diaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *state) diaryComplete(p *game.Player, diary, tier string) bool {
	req := &diaryCompleteRequest{Player: p, Diary: diary, Tier: tier}
	s.emitEvent("diary:is-complete", req)
	return req.Complete
}

var _ = plugins.Plugin{}
