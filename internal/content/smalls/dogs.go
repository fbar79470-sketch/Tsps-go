package smalls

import (
	"regexp"
	"strings"

	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

// StrayDogs + Gertrude (npcs/StrayDogs.plugin.js,
// npcs/Gertrude.plugin.js).

type dogRow struct {
	ears  string
	diary bool
	delay bool // woof two ticks later (Varlamore dogs)
}

var dogRows = map[string]dogRow{
	"Stray dog": {ears: "He doesn't approve of your ears.", diary: true},
	"Molossus":  {ears: "The dog doesn't approve of your ears.", delay: true},
	"Xolo":      {ears: "The dog doesn't approve of your ears.", delay: true},
}

type dogFollow struct {
	player *game.Player
	ticks  int
}

const dogFollowTicks = 100

func publicDog(name string, actions []string) *dogRow {
	row, ok := dogRows[name]
	if !ok {
		return nil
	}
	for _, a := range actions {
		if a == "Shoo-away" {
			return &row
		}
	}
	return nil
}

func (s *shared) stopDog(npc *game.NPC) {
	delete(s.dogs, npc)
	npc.SetFollowing(nil)
	npc.SetMobileInteraction(nil)
	if q := npc.MovementQueue(); q != nil {
		q.Reset(true)
	}
}

func (s *shared) followDog(p *game.Player, npc *game.NPC) {
	s.dogs[npc] = &dogFollow{player: p, ticks: dogFollowTicks}
	npc.SetFollowing(p)
}

// dogProcess ticks follows down (registered on player
// process via any player's tick; cheap map scan).
func (s *shared) dogProcess() {
	for npc, f := range s.dogs {
		f.ticks--
		p := f.player
		loc, ploc := npc.Location(), p.Location()
		far := abs(loc.X-ploc.X) > 15 || abs(loc.Y-ploc.Y) > 15 || loc.Z != ploc.Z
		if f.ticks <= 0 || !npc.IsRegistered() || !p.IsRegistered() ||
			p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || far ||
			npc.PrivateArea() != p.PrivateArea() {
			s.stopDog(npc)
			continue
		}
		// Indoor pause: dog waits outside (upstream isUnderRoof).
		if roofChecker != nil && roofChecker(ploc.X, ploc.Y, ploc.Z) {
			npc.SetFollowing(nil)
			if q := npc.MovementQueue(); q != nil {
				q.Reset(true)
			}
		} else {
			npc.SetFollowing(p)
		}
	}
}

func (s *shared) fleeDog(p *game.Player, npc *game.NPC) {
	s.stopDog(npc)
	tile, from := npc.Location(), p.Location()
	dx := sign(tile.X - from.X)
	if dx == 0 {
		dx = 1
	}
	dy := sign(tile.Y - from.Y)
	if q := npc.MovementQueue(); q != nil {
		q.AddSteps(game.Location{X: tile.X + dx*3, Y: tile.Y + dy*3, Z: tile.Z})
	}
}

func sign(n int) int {
	if n > 0 {
		return 1
	}
	if n < 0 {
		return -1
	}
	return 0
}

func (s *shared) catEars(p *game.Player, npc *game.NPC, row *dogRow) bool {
	if p.Equipment() == nil {
		return false
	}
	head := p.Equipment().ItemAt(game.HeadSlot).ID()
	if head != 24525 && head != 24527 {
		return false
	}
	npc.ForceChat("Bark!")
	p.SendMessage(row.ears)
	s.fleeDog(p, npc)
	return true
}

func woof(p *game.Player, npc *game.NPC) {
	npc.ForceChat("Woof!")
	game.SendSoundEffect(p, 652, 1, 0, 255)
}

func (s *shared) petDog(e *plugins.NpcInteractionEvent) bool {
	row := publicDog(e.DefinitionName, e.Actions)
	if row == nil || e.NPC == nil {
		return false
	}
	p, npc := e.Player, e.NPC
	if s.catEars(p, npc, row) {
		return true
	}
	p.ForceChat("Who's a good doggy!")
	if row.delay {
		if d := cacheDefs(); d != nil {
			if seq, ok, err := d.GetSeqId("human_pickupfloor"); err == nil && ok {
				p.PerformAnimation(seq, 0)
			}
		}
	}
	if row.delay {
		if s.api != nil {
			if tm := s.api.GetTaskManager(); tm != nil {
				tm.Schedule(game.NewTask(2, func(int64) bool {
					if npc.IsRegistered() && p.IsRegistered() {
						woof(p, npc)
					}
					return true
				}))
			}
		}
	} else {
		woof(p, npc)
	}
	s.followDog(p, npc)
	return true
}

func (s *shared) shooDog(e *plugins.NpcInteractionEvent) bool {
	row := publicDog(e.DefinitionName, e.Actions)
	if row == nil || e.NPC == nil {
		return false
	}
	p, npc := e.Player, e.NPC
	if s.catEars(p, npc, row) {
		return true
	}
	p.ForceChat("Thbbbbt!")
	npc.ForceChat("Whine!")
	game.SendSoundEffect(p, 911, 1, 0, 255)
	s.fleeDog(p, npc)
	return true
}

var bonesName = regexp.MustCompile(`(?i)\bbones$`)

var dogMeat = map[int]bool{2132: true, 2134: true, 2136: true, 2138: true, 2142: true}
var dogDisgusting = map[int]bool{3123: true, 3130: true, 3133: true}

func (s *shared) feedDog(e *plugins.PluginItemOnNpcEvent) {
	if e == nil || e.Player == nil || e.Target == nil || e.Handled {
		return
	}
	// Definition actions aren't on the item-on-npc event;
	// name match stands in (quest actors share the name only
	// in A Ruff Situation, named deviation).
	row, ok := dogRows[e.DefinitionName]
	if !ok {
		return
	}
	e.Handled = true
	p, npc := e.Player, e.Target
	if s.catEars(p, npc, &row) {
		return
	}
	if dogDisgusting[e.ItemID] {
		p.SendMessage("That's disgusting - you can't give it to the poor dog!")
		return
	}
	name := p.ItemName(e.ItemID)
	bones := bonesName.MatchString(name)
	meat := dogMeat[e.ItemID]
	noted := strings.HasSuffix(strings.ToLower(name), "(noted)")
	if noted || (!bones && !meat) {
		npc.ForceChat("Grrrr!")
		p.SendMessage("The dog doesn't seem interested in that.")
		return
	}
	if inv := p.Inventory(); inv != nil && e.Slot >= 0 && e.Slot < len(inv.Items()) {
		inv.DeleteAtSlot(e.Slot, 1, true)
	}
	npc.ForceChat("Woof woof!")
	if bones {
		p.SendMessage("You give the dog some nice bones.")
		p.SendMessage("It happily gnaws on them.")
	} else {
		p.SendMessage("You give the dog a nice piece of meat.")
		p.SendMessage("It gobbles it up.")
	}
	s.followDog(p, npc)
	if row.diary && e.ItemID == 526 {
		s.emitEvent("diary:task", map[string]any{
			"player": p, "diary": "varrock", "task": "give-a-dog-a-bone"})
	}
}

var StrayDogsPlugin = plugins.Plugin{
	Name:        "StrayDogs",
	Description: "Talk-to and petting for stray dogs and Varlamore's Molossus, Xolo and Chiribaya, with Wiki transcripts and captured animations.",
	Register: func(api *plugins.Api) {
		registerAll(api)
		actions := map[string]plugins.NpcInteractionHandler{
			"Pet": instance.petDog, "Shoo-away": instance.shooDog}
		for name := range dogRows {
			api.OnNpcInteraction(name, actions)
		}
		api.OnItemOnNpc(instance.feedDog, unnoted())
		api.OnPlayerProcess(func(e *plugins.PlayerProcessEvent) { instance.dogProcess() })
	},
}

// ---- Gertrude ----

const (
	kittenCost    = 100
	ringOfCharosA = 6465
)

var kittenIDs = []int{1555, 1556, 1557, 1558, 1559, 1560}
var kittenColours = []string{
	"Grey and black", "White", "Brown", "Black", "Grey and brown", "Grey and blue"}

func (s *shared) holdsKitten(p *game.Player) bool {
	if inv := p.Inventory(); inv != nil {
		for _, id := range kittenIDs {
			if inv.GetAmount(id) > 0 {
				return true
			}
		}
	}
	for i := 0; i < p.BankCount(); i++ {
		if bank := p.Bank(i); bank != nil {
			for _, id := range kittenIDs {
				if bank.GetAmount(id) > 0 {
					return true
				}
			}
		}
	}
	return false
}

func (s *shared) followingCat(p *game.Player) bool {
	req := map[string]any{"player": p, "pet": nil}
	s.emitEvent("pets:current", req)
	npc, _ := req["pet"].(*game.NPC)
	if npc == nil {
		return false
	}
	name := strings.ToLower(npcNameHint(npc))
	return strings.Contains(name, "cat") || strings.Contains(name, "kitten")
}

// npcNameHint resolves the pet's cache NPC name (Phase 116).
func npcNameHint(npc *game.NPC) string {
	if npc == nil {
		return ""
	}
	if d := cacheDefs(); d != nil {
		if def := d.GetNpc(npc.ContentID()); def != nil {
			return def.Name
		}
	}
	return ""
}

func (s *shared) canChooseKitten(p *game.Player) bool {
	if !s.questComplete(p, "gertrudes_cat") {
		p.SendMessage("You need to complete Gertrude's Cat first.")
		return false
	}
	if p.Equipment() == nil || p.Equipment().ItemAt(game.RingSlot).ID() != ringOfCharosA {
		p.SendMessage("You need to wear the activated Ring of Charos to choose a colour.")
		return false
	}
	if s.holdsKitten(p) || s.followingCat(p) {
		p.SendMessage("You are already looking after a cat.")
		return false
	}
	if p.Inventory() == nil || p.Inventory().GetAmount(coinsID) < kittenCost {
		p.SendMessage("You need 100 coins for another kitten.")
		return false
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory slot for a kitten.")
		return false
	}
	return true
}

func (s *shared) chooseKitten(p *game.Player, colour int) bool {
	if colour < 0 || colour >= len(kittenIDs) || !s.canChooseKitten(p) {
		return false
	}
	p.Inventory().DeleteNumber(coinsID, kittenCost)
	p.Inventory().Adds(kittenIDs[colour], 1)
	p.SendMessage("Gertrude gives you a " + strings.ToLower(kittenColours[colour]) + " kitten.")
	s.emitEvent("gertrude:kitten-colour-chosen", map[string]any{
		"player": p, "colour": colour, "itemId": kittenIDs[colour]})
	return true
}

func (s *shared) kittenMenu(p *game.Player, page int, onChoice func(int), onCancel func()) {
	const perPage = 4
	first := page * perPage
	end := min(first+perPage, len(kittenColours))
	labels := append([]string{}, kittenColours[first:end]...)
	more := end < len(kittenColours)
	if more {
		labels = append(labels, "More colours...")
	} else {
		labels = append(labels, "Cancel")
	}
	optionMenu(p, "Select a colour for your kitten", labels, func(pick int) {
		switch {
		case pick >= 0 && pick < end-first:
			if onChoice != nil {
				onChoice(kittenIDs[first+pick])
			} else {
				s.chooseKitten(p, first+pick)
			}
		case more && pick == end-first:
			s.kittenMenu(p, page+1, onChoice, onCancel)
		default:
			if onCancel != nil {
				onCancel()
			}
		}
	})
}

var GertrudePlugin = plugins.Plugin{
	Name:        "Gertrude",
	Description: "Lets players buy another kitten from Gertrude after her quest for 100 coins and pick its colour, if wearing an activated Ring of Charos.",
	Members:     true,
	DependsOn:   []string{"Quests"}, // upstream also Pets; pets:current unanswered in Go
	Register: func(api *plugins.Api) {
		registerAll(api)
		api.OnNpcInteraction("Gertrude", map[string]plugins.NpcInteractionHandler{
			"Kitten": func(e *plugins.NpcInteractionEvent) bool {
				if e == nil || e.Player == nil || !instance.canChooseKitten(e.Player) {
					return false
				}
				instance.kittenMenu(e.Player, 0, nil, nil)
				return true
			},
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			ev, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || ev == nil || ev.Player == nil || ev.Handled {
				return
			}
			if ev.StepID == "ft92fH" || ev.StepID == "xcCHN3" ||
				(ev.Action == "open_interface" && strings.Contains(strings.ToLower(ev.Target), "kitten")) {
				ev.Handled = true
				if instance.canChooseKitten(ev.Player) {
					instance.kittenMenu(ev.Player, 0, nil, nil)
				}
			}
		})
		api.OnCustomEvent("gertrude:initial-kitten-menu", func(payload any) {
			m, ok := payload.(map[string]any)
			if !ok {
				return
			}
			p, _ := m["player"].(*game.Player)
			choose, _ := m["choose"].(func(int))
			cancel, _ := m["cancel"].(func())
			if p == nil || choose == nil {
				return
			}
			m["opened"] = true
			instance.kittenMenu(p, 0, choose, cancel)
		})
	},
}
