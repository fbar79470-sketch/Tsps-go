package eagletransport

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The flights: a rope lassoed round a giant eagle's neck
// — its Quick-travel option, or a rope used on it. The
// network is a hub: the Peak's eagles fly out, a far
// eyrie's eagles only fly back. Eagles' Peak must be
// complete and a rope carried; the rope is kept.

const (
	questIncompleteText = "You must have completed the Eagles' Peak quest before you can try to lasso a giant eagle."
	noRopeText          = "You need a rope to lasso the eagle."
	lassoText           = "You lasso the eagle and it carries you off."
)

// destination is where this eagle flies to and the eyrie
// it reaches ("peak" for a far eyrie's eagle). Not ok if
// the eagle is neither a far eyrie's nor one of the
// Peak's standing in the Peak eyrie.
func (s *state) destination(npc *game.NPC) (game.Location, string, bool) {
	if npc == nil {
		return game.Location{}, "", false
	}
	s.mu.Lock()
	_, owned := s.home[npc]
	s.mu.Unlock()
	if owned {
		return peakArrive, "peak", true
	}
	ids := s.resolveIDs()
	spawned := npc.ContentID()
	for _, e := range eyries {
		if ids.farEagle[e.key] >= 0 && ids.farEagle[e.key] == spawned {
			return peakArrive, "peak", true
		}
	}
	if !peakBox.contains(npc.Location()) {
		return game.Location{}, "", false
	}
	for _, e := range eyries {
		if ids.peakEagle[e.key] >= 0 && ids.peakEagle[e.key] == spawned {
			return e.arrive, e.key, true
		}
	}
	return game.Location{}, "", false
}

func (s *state) fly(p *game.Player, npc *game.NPC) bool {
	to, eyrieKey, ok := s.destination(npc)
	if !ok {
		return false
	}
	if s.travelling(p) {
		return true
	}
	if !s.questComplete(p) {
		messageBox(p, questIncompleteText)
		return true
	}
	ids := s.resolveIDs()
	if ids.rope < 0 || !p.Inventory().Contains(ids.rope) {
		p.SendMessage(noRopeText)
		return true
	}
	at := npc.Location()
	p.SetPositionToFace(&at)
	if ids.lasso >= 0 {
		p.PerformAnimation(ids.lasso, 0)
	}
	p.SendMessage(lassoText)
	s.recordFlight249(p, npc, eyrieKey)
	s.travel(p, to, flightTicks, func() {
		s.emitEvent("eagle-transport:arrived",
			&ArrivedEvent{Player: p, Eyrie: eyrieKey, To: to})
		if eyrieKey == "desert" {
			s.emitEvent("diary:task", &DiaryTaskEvent{
				Player: p, Diary: "desert",
				Task: "travel-to-the-desert-via-eagle",
			})
		}
	})
	return true
}

func (s *state) quickTravel(event *plugins.NpcInteractionEvent) bool {
	return s.fly(event.Player, event.NPC)
}

func (s *state) ropeOnEagle(event *plugins.PluginItemOnNpcEvent) {
	ids := s.resolveIDs()
	if event.ItemID != ids.rope || event.Target == nil {
		return
	}
	if _, _, ok := s.destination(event.Target); ok {
		event.Handled = true
		s.fly(event.Player, event.Target)
	}
}

// --- The far eyries' eagles for a player who has done
// the quest (owner-only, the Peak's ids, which carry the
// Quick-travel option).

func (s *state) removeEagles(p *game.Player) {
	s.mu.Lock()
	npcs := s.owned[p]
	delete(s.owned, p)
	for _, npc := range npcs {
		delete(s.home, npc)
	}
	s.mu.Unlock()
	for _, npc := range npcs {
		if s.removeNPC != nil {
			s.removeNPC(npc)
		} else if s.api != nil {
			s.api.RemoveNpc(npc)
		}
	}
}

func (s *state) showEagles(p *game.Player, key string) {
	s.removeEagles(p)
	if !s.questComplete(p) {
		return
	}
	e := eyrieByKey(key)
	if e == nil {
		return
	}
	id := s.resolveIDs().peakEagle[key]
	if id < 0 {
		return
	}
	var npcs []*game.NPC
	for _, tile := range e.eagles {
		loc := game.Location{X: tile[0], Y: tile[1], Z: e.box.z}
		var npc *game.NPC
		if s.spawnNPC != nil {
			npc = s.spawnNPC(id, loc, p)
		} else if s.api != nil {
			npc = s.api.SpawnNpc(id, loc, p)
		}
		if npc == nil {
			continue
		}
		npc.SetSkipDefaultRespawn(true)
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		npcs = append(npcs, npc)
	}
	s.mu.Lock()
	s.owned[p] = npcs
	for _, npc := range npcs {
		s.home[npc] = key
	}
	s.mu.Unlock()
}
