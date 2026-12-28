package areas

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/session"
)

// Phase 122 areas batch 3 shared helpers: gameval resolve,
// blocked step sequences, rich sender, attribute lists.

type richSender interface {
	SendSound(soundID, volume, delay int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendAreaSound(soundID, x, y, level, loops, delay, radius, attenuation int)
	SendGraphic(graphicID, height, delay, x, y, level int)
	SendVarbit(id, value int)
	SendInterface(id int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceRemoval()
	SendEnterAmountPrompt(title string)
	SendString(text string, componentID int)
	MountSubInterface(targetUID, groupID, typ int) *session.SubInterfaceMount
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(componentID, fromSlot, toSlot, flags int)
	SendPacket(data []byte)
}

func richSenderOf(p *game.Player) richSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(richSender)
	return s
}

// varbitID resolves a gameval varbit; -1 absent.
func (s *state) varbitID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetVarbitId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) locID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetLocId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) objID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetObjId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) npcID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetNpcId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) componentID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetComponentId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) interfaceID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetInterfaceId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) inventoryID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetInventoryId(name); err == nil && ok {
		return id
	}
	return -1
}

func (s *state) spotanimID(name string) int {
	if s.defs == nil {
		return -1
	}
	if id, ok, err := s.defs.GetSpotanimId(name); err == nil && ok {
		return id
	}
	return -1
}

func sendVarbit(p *game.Player, id, value int) {
	if id < 0 {
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(id, value)
	}
}

func hitpointsOf(p *game.Player) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(game.SkillHitpoints)
}

// runSteps runs tick-indexed steps with movement blocked until
// the last (Catacombs run): tick 0 now, stops (unblocking) if
// the player leaves or dies. False when already blocked.
func (s *state) runSteps(p *game.Player, steps map[int][]func()) bool {
	if p == nil || p.MovementQueue() == nil {
		return false
	}
	queue := p.MovementQueue()
	if queue.IsMovementBlocked() {
		return false
	}
	last := 0
	for tick := range steps {
		if tick > last {
			last = tick
		}
	}
	queue.SetBlockMovement(true)
	queue.Reset(true)
	for _, step := range steps[0] {
		step()
	}
	if last == 0 {
		queue.SetBlockMovement(false)
		return true
	}
	tick := 0
	tm := s.taskManager()
	if tm == nil {
		queue.SetBlockMovement(false)
		return true
	}
	task := game.NewTask(1, func(int64) bool {
		tick++
		if !p.IsRegistered() || hitpointsOf(p) <= 0 {
			queue.SetBlockMovement(false)
			return true
		}
		for _, step := range steps[tick] {
			step()
		}
		if tick >= last {
			queue.SetBlockMovement(false)
			return true
		}
		return false
	})
	tm.Schedule(task)
	return true
}

// attrStringList reads a persisted []string attribute in any of
// the shapes save/restore produces.
func attrStringList(p *game.Player, key string) []string {
	switch v := p.GetAttribute(key).(type) {
	case []string:
		return append([]string(nil), v...)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return nil
}

// rollRange is min + floor(rand*(max-min+1)).
func (s *state) rollRange(min, max int) int {
	return min + int(s.rand()*float64(max-min+1))
}

// pickIndex is floor(rand*n), clamped.
func (s *state) pickIndex(n int) int {
	if n <= 0 {
		return 0
	}
	i := int(s.rand() * float64(n))
	if i >= n {
		i = n - 1
	}
	if i < 0 {
		i = 0
	}
	return i
}

// groupThousands formats en-GB grouping (1,234,567).
func groupThousands(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// nearestNPCByID finds the closest registered NPC with a
// content id within radius (Chebyshev, same plane).
func (s *state) nearestNPCByID(center game.Location, radius int, ids ...int) *game.NPC {
	var best *game.NPC
	bestDist := radius + 1
	for _, npc := range s.npcsNear(center, radius) {
		match := false
		for _, id := range ids {
			if npc.ContentID() == id {
				match = true
			}
		}
		if !match {
			continue
		}
		at := npc.Location()
		dist := max(abs(at.X-center.X), abs(at.Y-center.Y))
		if dist < bestDist {
			best, bestDist = npc, dist
		}
	}
	return best
}

// statementDialogue is the one-line statement box upstream
// DialogueManager.start(StatementDialogue) sends.
func statementDialogue(p *game.Player, text string) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	chain.Add(game.NewStatementDialogue(0, text))
	chain.Add(game.NewEndDialogue(1))
	p.GetDialogueManager().StartDialogues(chain)
}
