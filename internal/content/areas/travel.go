package areas

import (
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Phase 121 travel areas: ForthosDungeon, Rellekka,
// Keldagrim, Wyrmscraig, DorgeshuunGuides.

// --- ForthosDungeon (58): grubby gate pick-lock.

const (
	forthosDoorID    = 34840
	forthosThieving  = 57
	forthosLockXP    = 10
	forthosPickSeq   = "human_pickuptable"
	forthosDoorSound = 62 // Sound.DOOR_OPEN
)

func (s *state) forthosPickLock(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil {
		return true
	}
	if p.Skills().CurrentLevel(game.SkillThieving) < forthosThieving {
		p.SendMessage("You need a Thieving level of at least 57 to pick this lock.")
		return true
	}
	if seq := s.seqID(forthosPickSeq); seq >= 0 {
		p.PerformAnimation(seq, 0)
	}
	at := event.Location
	if event.Object != nil {
		at = event.Object.Location()
	}
	dest := game.Location{X: at.X - 1, Y: at.Y, Z: at.Z}
	if p.Location().X < at.X {
		dest.X = at.X + 1
	}
	game.MovePlayerTo(p, dest)
	if snd := senderOf(p); snd != nil {
		snd.SendSound(forthosDoorSound, 1, 0)
	}
	p.Skills().AddExperiences(game.SkillThieving, forthosLockXP)
	p.SendMessage("You pick the lock on the gate.")
	return true
}

var ForthosDungeonPlugin = plugins.Plugin{
	Name:        "ForthosDungeon",
	Description: "Forthos Dungeon's grubby gate: 57 Thieving unlocks it and hands the player across.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Grubby Door", map[string]plugins.ObjectInteractionHandler{
			"Pick-lock": func(e *plugins.ObjectInteractionEvent) bool {
				if e.ObjectID != forthosDoorID {
					return false
				}
				return shared.forthosPickLock(e)
			},
		})
	},
}

// --- Rellekka (30): tunnel to Keldagrim entrance cave.

var RellekkaPlugin = plugins.Plugin{
	Name:        "Rellekka",
	Description: "Rellekka's tunnel entrance to Keldagrim's entrance cave.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Tunnel", map[string]plugins.ObjectInteractionHandler{
			"Enter": func(e *plugins.ObjectInteractionEvent) bool {
				if e.Location != (game.Location{X: 2731, Y: 3712, Z: 0}) {
					return false
				}
				game.MovePlayerTo(e.Player, game.Location{X: 2773, Y: 10162, Z: 0})
				return true
			},
		})
	},
}

// --- Keldagrim (147).

var keldagrimPassages = map[int]game.Location{
	5014: {X: 2730, Y: 3713, Z: 0},  // TUNNEL_10 cave -> Rellekka
	5973: {X: 2838, Y: 10124, Z: 0}, // CAVE_ENTRANCE_29 cave -> city
	5998: {X: 2780, Y: 10161, Z: 0}, // ENTRANCE_8 city -> cave
}

var keldagrimStairs = map[int]bool{6085: true, 6086: true, 6087: true, 6088: true, 6089: true}

type ferryman struct {
	variant string
	to      game.Location
}

var keldagrimFerrymen = map[int]ferryman{
	4896: {"standard-dialogue-south-ferryman", game.Location{X: 2836, Y: 10140, Z: 0}},
	4897: {"standard-dialogue-north-ferryman", game.Location{X: 2857, Y: 10133, Z: 0}},
}

const (
	keldagrimFare       = 2
	keldagrimFerryMsg   = "The dwarf ferries you across the river."
	keldagrimNoFareCond = "If the player doesn't have 2 coins:"
	keldagrimCharosID   = 6465 // RING_OF_CHAROS_A_
)

var keldagrimCharmSteps = map[string]bool{"d9TbkS": true, "PJ6RxL": true}

func (s *state) keldagrimGoThrough(e *plugins.ObjectInteractionEvent) bool {
	to, ok := keldagrimPassages[e.ObjectID]
	if !ok {
		return false
	}
	game.MovePlayerTo(e.Player, to)
	return true
}

func (s *state) keldagrimClimb(e *plugins.ObjectInteractionEvent, up bool) bool {
	if !keldagrimStairs[e.ObjectID] {
		return false
	}
	name := "ladders:climbDown"
	if up {
		name = "ladders:climbUp"
	}
	s.emitEvent(name, &ladders.ClimbEvent{
		Player: e.Player, Object: e.Object, ObjectID: e.ObjectID,
		Definition: e.Definition, Location: e.Location,
		SourceLocation: e.SourceLocation, ClickType: e.ClickType,
	})
	return true
}

func keldagrimCoins(p *game.Player) int {
	if p == nil || p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(coinsID)
}

func (s *state) keldagrimFerry(p *game.Player, npcID int, fare *int) {
	man, ok := keldagrimFerrymen[npcID]
	if !ok || p == nil {
		return
	}
	amount := keldagrimFare
	if held := keldagrimCoins(p); held < amount {
		amount = held
	}
	if fare != nil {
		amount = *fare
	}
	if amount > 0 {
		p.Inventory().DeleteNumber(coinsID, amount)
	}
	game.MovePlayerTo(p, man.to)
}

func (s *state) keldagrimRefuseFare(p *game.Player, npc *game.NPC, npcID int) bool {
	man := keldagrimFerrymen[npcID]
	req := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npcID, HasNPCID: true,
		DefinitionName: "Dwarven Ferryman", DefinitionID: npcID,
		Variant: man.variant, HasVariant: true, Exact: true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			if found := findConditionSteps(steps, keldagrimNoFareCond); found != nil {
				return found
			}
			return []definition.DialogueStep{}
		},
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

func findConditionSteps(steps []definition.DialogueStep, text string) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type == "condition" && step.Text == text {
			return step.Steps
		}
		if found := findConditionSteps(step.Steps, text); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := findConditionSteps(option.Steps, text); found != nil {
				return found
			}
		}
	}
	return nil
}

func (s *state) keldagrimTravel(e *plugins.NpcInteractionEvent) bool {
	if _, ok := keldagrimFerrymen[e.NpcID]; !ok {
		return false
	}
	if keldagrimCoins(e.Player) < 1 {
		s.keldagrimRefuseFare(e.Player, e.NPC, e.NpcID)
		return true
	}
	s.keldagrimFerry(e.Player, e.NpcID, nil)
	e.Player.SendMessage(keldagrimFerryMsg)
	return true
}

var KeldagrimPlugin = plugins.Plugin{
	Name:        "Keldagrim",
	Description: "Keldagrim access: the cave exit to Rellekka, the cave-to-city passage, the house stairs and the ferrymen across the river.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		for _, name := range []string{"Tunnel", "Cave entrance", "Entrance"} {
			option := "Go-through"
			if name == "Tunnel" {
				option = "Enter"
			}
			api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
				option: shared.keldagrimGoThrough,
			})
		}
		entered := func(e *plugins.ZoneEvent) {
			shared.emitEvent("keldagrim:entered-city", map[string]any{"player": e.Player})
		}
		api.OnZoneEnter(&plugins.Zone{MinX: 2880, MaxX: 2943, MinY: 10112, MaxY: 10239, Levels: []int{0}}, entered)
		api.OnZoneEnter(&plugins.Zone{MinX: 2816, MaxX: 2879, MinY: 10177, MaxY: 10239, Levels: []int{0}}, entered)
		api.OnObjectInteractionNamed("Stairs", map[string]plugins.ObjectInteractionHandler{
			"Climb-up":   func(e *plugins.ObjectInteractionEvent) bool { return shared.keldagrimClimb(e, true) },
			"Climb-down": func(e *plugins.ObjectInteractionEvent) bool { return shared.keldagrimClimb(e, false) },
		})
		api.OnNpcInteraction("Dwarven Ferryman", map[string]plugins.NpcInteractionHandler{
			"Travel": shared.keldagrimTravel,
		})
		api.OnNpcDialogueVariant(func(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
			if man, ok := keldagrimFerrymen[ctx.NpcID]; ok {
				return plugins.DialogueVariant(man.variant)
			}
			return nil
		})
		api.OnNpcDialogueCondition(func(e *plugins.NpcDialogueConditionEvent) *bool {
			if _, ok := keldagrimFerrymen[e.NpcID]; !ok {
				return nil
			}
			switch e.Text {
			case "If the player has 2 coins:":
				return boolPtr(keldagrimCoins(e.Player) >= keldagrimFare)
			case keldagrimNoFareCond:
				return boolPtr(keldagrimCoins(e.Player) < keldagrimFare)
			case "If the player has exactly 1 coin:":
				return boolPtr(keldagrimCoins(e.Player) == 1)
			case "If the player has the Ring of Charos equipped:":
				return boolPtr(e.Player != nil && e.Player.Equipment() != nil &&
					e.Player.Equipment().ItemAt(game.RingSlot).ID() == keldagrimCharosID)
			}
			return nil
		})
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			ev, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || ev.Kind != "message" || ev.Text != keldagrimFerryMsg {
				return
			}
			if _, ok := keldagrimFerrymen[ev.NPCID]; !ok {
				return
			}
			if keldagrimCharmSteps[ev.StepID] {
				zero := 0
				shared.keldagrimFerry(ev.Player, ev.NPCID, &zero)
			} else {
				shared.keldagrimFerry(ev.Player, ev.NPCID, nil)
			}
		})
	},
}

// --- Wyrmscraig (18+109+9 data transcribed).

const (
	wyrmscraigAnim      = 2796
	wyrmscraigSound     = 2454
	wyrmscraigBusyVB    = 12393
	wyrmscraigEntrance  = 62219
	wyrmscraigExit      = 62220
	wyrmscraigResetAnim = -1 // Animation.DEFAULT_RESET_ANIMATION
)

func (s *state) wyrmscraigTravel(p *game.Player, to, face game.Location) {
	snd := fadeSenderOf(p)
	if snd != nil {
		snd.SendVarbit(wyrmscraigBusyVB, 1)
	}
	fade(p, true, 255)
	s.after(2, func() {
		if p == nil || !p.IsRegistered() {
			return
		}
		game.MovePlayerTo(p, to)
		p.SetPositionToFace(&face)
		s.after(1, func() {
			if !p.IsRegistered() {
				return
			}
			p.PerformAnimation(wyrmscraigResetAnim, 0)
			fade(p, false, 255)
			if snd != nil {
				snd.SendVarbit(wyrmscraigBusyVB, 0)
			}
			s.after(2, func() {
				if p.IsRegistered() {
					closeFade(p)
				}
			})
		})
	})
}

func (s *state) wyrmscraigCrawl(e *plugins.ObjectInteractionEvent, to, face game.Location) bool {
	p := e.Player
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	if e.Object != nil {
		loc := e.Object.Location()
		p.SetPositionToFace(&loc)
	}
	p.PerformAnimation(wyrmscraigAnim, 0)
	if snd := fadeSenderOf(p); snd != nil {
		snd.SendSoundEffect(wyrmscraigSound, 3, 4, 1)
	}
	s.wyrmscraigTravel(p, to, face)
	return true
}

var WyrmscraigPlugin = plugins.Plugin{
	Name:        "Wyrmscraig",
	Description: "The cave under Ardeaglais on Wyrmscraig, with its Fallen From Grace cliff state; its shortcuts and the Mad Angel are separate plugins.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{
			"Enter": func(e *plugins.ObjectInteractionEvent) bool {
				if e.ObjectID != wyrmscraigEntrance {
					return false
				}
				return shared.wyrmscraigCrawl(e,
					game.Location{X: 2564, Y: 8630, Z: 0}, game.Location{X: 2565, Y: 8630, Z: 0})
			},
			"Exit": func(e *plugins.ObjectInteractionEvent) bool {
				if e.ObjectID != wyrmscraigExit {
					return false
				}
				return shared.wyrmscraigCrawl(e,
					game.Location{X: 2530, Y: 2205, Z: 0}, game.Location{X: 2530, Y: 2204, Z: 0})
			},
		})
	},
}

// --- DorgeshuunGuides (116).

var dorgeshuunRoutes = map[string]map[string]game.Location{
	"Kazgar": {"Follow": {X: 3309, Y: 9613, Z: 0}, "Mines": {X: 3309, Y: 9613, Z: 0},
		"Watermill": {X: 3245, Y: 9646, Z: 0}},
	"Mistag": {"Follow": {X: 3235, Y: 9610, Z: 0}, "Cellar": {X: 3235, Y: 9610, Z: 0},
		"Watermill": {X: 3245, Y: 9646, Z: 0}},
	"Dartog": {"Mines": {X: 3309, Y: 9613, Z: 0}, "Cellar": {X: 3235, Y: 9610, Z: 0}},
}

type dorgeshuunDialogueRoute struct {
	name string
	to   game.Location
}

var dorgeshuunDialogueRoutes = map[string]dorgeshuunDialogueRoute{
	"m471ps": {"Kazgar", game.Location{X: 3309, Y: 9613, Z: 0}},
	"ccERZh": {"Kazgar", game.Location{X: 3242, Y: 9648, Z: 0}},
	"yWjjdW": {"Mistag", game.Location{X: 3235, Y: 9610, Z: 0}},
	"uzpbCL": {"Mistag", game.Location{X: 3235, Y: 9610, Z: 0}},
	"_mrum5": {"Mistag", game.Location{X: 3245, Y: 9645, Z: 0}},
	"SCTNDo": {"Dartog", game.Location{X: 3309, Y: 9613, Z: 0}},
	"S9W4wW": {"Dartog", game.Location{X: 3235, Y: 9610, Z: 0}},
}

var dorgeshuunWatermillSteps = map[string]bool{"ccERZh": true, "_mrum5": true}

func (s *state) dorgeshuunGuide(p *game.Player, name string, tile game.Location) bool {
	if p == nil {
		return true
	}
	p.SendTypedMessage(spamChatType, name+" shows you the way through the tunnels.", "")
	fade(p, true, 200)
	queue := p.MovementQueue()
	if queue != nil {
		queue.SetBlockMovement(true)
		queue.Reset(true)
	}
	s.after(3, func() {
		if p.IsRegistered() {
			game.MovePlayerTo(p, tile)
		}
	})
	s.after(4, func() {
		if queue != nil {
			queue.SetBlockMovement(false)
		}
		if p.IsRegistered() {
			fade(p, false, 200)
		}
	})
	s.after(6, func() {
		if queue != nil {
			queue.SetBlockMovement(false)
		}
		if p.IsRegistered() {
			closeFade(p)
		}
	})
	return true
}

var DorgeshuunGuidesPlugin = plugins.Plugin{
	Name:        "DorgeshuunGuides",
	Description: "Kazgar, Mistag and Dartog's guided travel through the Dorgeshuun tunnels.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		for name, options := range dorgeshuunRoutes {
			actions := map[string]plugins.NpcInteractionHandler{}
			for option, tile := range options {
				guideName, dest := name, tile
				actions[option] = func(e *plugins.NpcInteractionEvent) bool {
					return shared.dorgeshuunGuide(e.Player, guideName, dest)
				}
			}
			api.OnNpcInteraction(name, actions)
		}
		api.OnCustomEvent("npc-dialogue:action", func(payload any) {
			ev, ok := payload.(*game.NpcDialogueActionEvent)
			if !ok || ev.Kind != "message" {
				return
			}
			route, ok := dorgeshuunDialogueRoutes[ev.StepID]
			if !ok || ev.Text != route.name+" shows you the way through the tunnels." {
				return
			}
			ev.Handled = true
			if dorgeshuunWatermillSteps[ev.StepID] {
				req := &game.QuestStateRequest{Player: ev.Player, Key: "death_to_the_dorgeshuun"}
				shared.emitEvent("quest:is-complete", req)
				if !req.Complete {
					return
				}
			}
			shared.dorgeshuunGuide(ev.Player, route.name, route.to)
		})
	},
}
