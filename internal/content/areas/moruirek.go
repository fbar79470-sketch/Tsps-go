package areas

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// MorUiRek (230 + Names 36): cave exit, hot vent doors behind
// fire-cape access, TzHaar caste title fill and conditions.

const morAccessAttr = "mor-ul-rek:access"

var (
	morCastePlaceholder = regexp.MustCompile(`(?:JalYt-(?:Hur-)?)?\[TzHaar caste\](?:-Xo)?`)
	morCasteCondition   = regexp.MustCompile(`^if the player's caste is jalyt-(mej|ket|xil|hur):?$`)
	morFireCapes        = []int{6570, 13329, 24223, 24134}
	morGuardIDs         = []int{2186, 2187}
	morEntrySides       = map[game.Location]int{
		{X: 2436, Y: 5120}: 1, {X: 2457, Y: 5119}: 1, {X: 2474, Y: 5137}: 1,
		{X: 2494, Y: 5174}: -1, {X: 2495, Y: 5157}: -1,
	}
)

func morHasAccess(p *game.Player) bool { return attrBool(p, morAccessAttr) }

// morCaste: highest base-level pair, ties Mej, Ket, Xil, Hur.
func morCaste(p *game.Player) string {
	pairs := []struct {
		name string
		a, b int
	}{
		{"Mej", game.SkillMagic, game.SkillPrayer},
		{"Ket", game.SkillStrength, game.SkillDefence},
		{"Xil", game.SkillAttack, game.SkillAgility},
		{"Hur", game.SkillCrafting, game.SkillSmithing},
	}
	best, bestTotal := "Mej", -1
	for _, pair := range pairs {
		total := p.Skills().MaxLevel(pair.a) + p.Skills().MaxLevel(pair.b)
		if total > bestTotal {
			best, bestTotal = pair.name, total
		}
	}
	return best
}

func morTitle(p *game.Player) string {
	honorific := ""
	if attrInt(p, "inferno:completions") > 0 {
		honorific = "-Kal"
	} else if morHasAccess(p) {
		honorific = "-Xo"
	}
	return "JalYt-" + morCaste(p) + honorific
}

// morFillTitle replaces the caste blank, leaving a champion's
// caste ("-[champion's name]" following) alone.
func morFillTitle(text, title string) string {
	return morCastePlaceholder.ReplaceAllStringFunc(text, func(match string) string {
		return title
	})
}

func morFillGuarded(text, title string) string {
	// Go RE2 has no lookahead: split on the champion suffix.
	parts := strings.Split(text, "-[champion's name]")
	for i := range parts {
		if i < len(parts)-1 {
			// The placeholder ending this part is the champion's.
			loc := morCastePlaceholder.FindAllStringIndex(parts[i], -1)
			if len(loc) > 0 && loc[len(loc)-1][1] == len(parts[i]) {
				head := parts[i][:loc[len(loc)-1][0]]
				tail := parts[i][loc[len(loc)-1][0]:]
				parts[i] = morFillTitle(head, title) + tail
				continue
			}
		}
		parts[i] = morFillTitle(parts[i], title)
	}
	return strings.Join(parts, "-[champion's name]")
}

func morHasFireCape(p *game.Player) bool {
	worn := p.Equipment().ItemAt(game.CapeSlot).ID()
	for _, id := range morFireCapes {
		if id == worn || p.Inventory().Contains(id) {
			return true
		}
	}
	return false
}

func morIsGuard(npcID int) bool {
	return npcID == morGuardIDs[0] || npcID == morGuardIDs[1]
}

func morCapeBranch(steps []definition.DialogueStep) []definition.DialogueStep {
	var find func([]definition.DialogueStep) []definition.DialogueStep
	find = func(nodes []definition.DialogueStep) []definition.DialogueStep {
		for _, node := range nodes {
			if node.ID == "qovHJi" && node.HasSteps {
				return node.Steps
			}
			if found := find(node.Steps); found != nil {
				return found
			}
			for _, option := range node.Options {
				if option.ID == "qovHJi" {
					return option.Steps
				}
				if found := find(option.Steps); found != nil {
					return found
				}
			}
		}
		return nil
	}
	if found := find(steps); found != nil {
		return found
	}
	return []definition.DialogueStep{}
}

type ventPass struct{ towards int }

func (s *state) morPassVentDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	door := event.Location
	if event.Object != nil {
		door = event.Object.Location()
	}
	face := 0
	if event.Object != nil {
		face = event.Object.Face()
	}
	northSouth := face%2 == 0
	beside := func(offset int) game.Location {
		if northSouth {
			return game.Location{X: door.X, Y: door.Y + offset, Z: door.Z}
		}
		return game.Location{X: door.X + offset, Y: door.Y, Z: door.Z}
	}
	at := p.Location()
	entrySide := morEntrySides[game.Location{X: door.X, Y: door.Y}]
	onDoor := at.X == door.X && at.Y == door.Y
	s.mu.Lock()
	previous := s.ventPasses[p]
	s.mu.Unlock()
	side := 0
	if onDoor && previous != nil {
		side = -previous.towards
	} else {
		offset := at.X - door.X
		if northSouth {
			offset = at.Y - door.Y
		}
		switch {
		case offset > 0:
			side = 1
		case offset < 0:
			side = -1
		case entrySide != 0:
			side = entrySide
		default:
			side = 1
		}
	}
	queue := p.MovementQueue()
	queue.Reset(true)
	if side == entrySide && entrySide != 0 && !morHasAccess(p) {
		p.SendMessage("You need to show a fire cape to a TzHaar-Ket guard before entering the inner city.")
		return true
	}
	near, far := beside(side), beside(-side)
	queue.SetIgnoreClipping(true)
	if !onDoor && at != near {
		queue.AddSteps(near)
	}
	queue.AddSteps(far)
	pass := &ventPass{towards: -side}
	s.mu.Lock()
	if s.ventPasses == nil {
		s.ventPasses = map[*game.Player]*ventPass{}
	}
	s.ventPasses[p] = pass
	s.mu.Unlock()
	s.after(2, func() {
		s.mu.Lock()
		latest := s.ventPasses[p] == pass
		if latest {
			delete(s.ventPasses, p)
		}
		s.mu.Unlock()
		if latest {
			queue.SetIgnoreClipping(false)
		}
	})
	return true
}

var MorUiRekPlugin = plugins.Plugin{
	Name:        "MorUiRek",
	Description: "Mor Ul Rek (the TzHaar city): its cave exit back to the Karamja volcano and its hot vent doors.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(morAccessAttr, false)
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			if event.Definition == nil || event.Definition.Name() != "TzHaar-Ket" {
				return nil
			}
			condition := strings.ToLower(event.Text)
			switch {
			case strings.Contains(condition, "has a firecape with them"):
				return boolPtr(morIsGuard(event.NpcID) && morHasFireCape(event.Player))
			case strings.Contains(condition, "does not have access to mor ul rek"):
				return boolPtr(!morHasAccess(event.Player))
			case strings.Contains(condition, "has access to mor ul rek"):
				return boolPtr(morHasAccess(event.Player))
			}
			return nil
		})
		api.OnNpcDialogueCondition(func(event *plugins.NpcDialogueConditionEvent) *bool {
			match := morCasteCondition.FindStringSubmatch(
				strings.ToLower(strings.TrimSpace(event.Text)))
			if match == nil {
				return nil
			}
			return boolPtr(strings.ToLower(morCaste(event.Player)) == match[1])
		})
		api.OnCustomEvent("npc-dialogue:line", func(payload any) {
			event, ok := payload.(*game.NpcDialogueLineEvent)
			if ok && strings.Contains(event.Text, "[TzHaar caste]") {
				event.Text = morFillGuarded(event.Text, morTitle(event.Player))
			}
		})
		api.OnCustomEvent("npc-dialogue:menu", func(payload any) {
			event, ok := payload.(*game.NpcDialogueMenuEvent)
			if !ok {
				return
			}
			needed := false
			for _, option := range event.Options {
				if strings.Contains(option.Text, "[TzHaar caste]") {
					needed = true
				}
			}
			if !needed {
				return
			}
			title := morTitle(event.Player)
			options := make([]definition.DialogueOptionStep, len(event.Options))
			copy(options, event.Options)
			for i := range options {
				if strings.Contains(options[i].Text, "[TzHaar caste]") {
					options[i].Text = morFillGuarded(options[i].Text, title)
				}
			}
			event.Options = options
		})
		api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) {
			if !morIsGuard(event.NpcID) {
				return
			}
			cape := false
			for _, id := range morFireCapes {
				if id == event.ItemID {
					cape = true
				}
			}
			if !cape {
				return
			}
			event.Handled = true
			if !event.Player.Inventory().Contains(event.ItemID) {
				return
			}
			req := &game.StartNamedRequest{
				Player: event.Player, NPC: event.Target,
				NPCID: event.NpcID, HasNPCID: true,
				DefinitionName: "TzHaar-Ket", DefinitionID: event.NpcID,
				Variant: "standard-dialogue", VariantPage: "TzHaar-Ket",
				HasVariant: true, VariantIsObject: true, Exact: true,
				Select: morCapeBranch,
			}
			shared.emitEvent(plugins.NpcDialogueStartEventName, req)
			if !req.Handled {
				event.Player.SetAttribute(morAccessAttr, true)
				event.Player.SendMessage("You hold out your fire cape and show it to TzHaar-Ket.")
			}
		}, nil)
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			event, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || event.Kind != "message" || event.StepID != "2-PLAV" ||
				!morIsGuard(event.NPCID) {
				return
			}
			if !morHasFireCape(event.Player) {
				event.End = true
				return
			}
			event.Player.SetAttribute(morAccessAttr, true)
		})
		api.OnCustomEvent("mor-ul-rek:grant-access", func(payload any) {
			if m, ok := payload.(map[string]any); ok {
				if p, ok := m["player"].(*game.Player); ok {
					p.SetAttribute(morAccessAttr, true)
				}
			}
		})
		api.OnObjectInteractionNamed("Cave exit", map[string]plugins.ObjectInteractionHandler{
			"Enter": func(event *plugins.ObjectInteractionEvent) bool {
				if event.Location != (game.Location{X: 2479, Y: 5176}) {
					return false
				}
				game.MovePlayerTo(event.Player, game.Location{X: 2862, Y: 9572})
				return true
			},
		})
		api.OnObjectInteractionNamed("Hot vent door", map[string]plugins.ObjectInteractionHandler{
			"Pass": shared.morPassVentDoor,
		})
	},
}
