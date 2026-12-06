// The schematics handed out by people
// (schematics/Sources.Schematics.js): Ava's ballistic
// attractor schematic after Animal Magnetism, and Elder
// Raley's bosun's workbench schematic after The Red Reef.
// Quest completion fails closed (no quest system yet), so
// both stay unhanded until a quest answerer exists.
package sailing

import (
	"tsps-go/internal/game"
	"tsps-go/internal/plugins"
)

const (
	avaNPCID   = 4407
	raleyNPCID = 15002

	avaMessageStep  = "xcs6-R"
	avaReadyStep    = "bYHaYD"
	avaOwnsStep     = "BN_FyY"
	animalMagnetism = "animal_magnetism"
	redReefQuest    = "the_red_reef"
	raleyHandsText  = "Elder Raley hands you a schematic."
)

// schematicByKey returns a schematic by its data key.
func (s *shared) schematicByKey(key string) (schematicResolved, bool) {
	for _, resolved := range s.resolveSchematics() {
		if resolved.row.Key == key {
			return resolved, true
		}
	}
	return schematicResolved{}, false
}

// ownsSchematic reports whether the player has a
// schematic: learned, or held (schematics/Sources.
// Schematics.js owns).
func ownsSchematic(p *game.Player, resolved schematicResolved) bool {
	return schematicLearned(p, resolved.row) || ownsItem(p, resolved.row.ItemID)
}

// giveSchematic hands a schematic over: added when there's
// room, with the collection-log emit
// (schematics/Sources.Schematics.js give).
func (s *shared) giveSchematic(p *game.Player, resolved schematicResolved) bool {
	inventory := p.Inventory()
	if inventory == nil || inventory.GetAddableAmount(game.NewItem(resolved.row.ItemID, 1)) < 1 {
		if inventory != nil {
			inventory.Full()
		}
		return false
	}
	inventory.Add(game.NewItem(resolved.row.ItemID, 1), true)
	s.emitEvent("collection-log:obtain", &collectionLogObtainEvent{
		Player: p, ItemID: resolved.row.ItemID, Amount: 1, Ensure: true,
	})
	return true
}

// avaReady reports whether Ava can hand over the ballistic
// schematic (schematics/Sources.Schematics.js ready).
func (s *shared) avaReady(p *game.Player) bool {
	return s.questComplete(p, animalMagnetism) && s.pandemoniumDone(p)
}

// avaDialogueAction answers Ava's message step: the
// schematic changes hands, and the conversation carries on
// (schematics/Sources.Schematics.js avaAction).
func (s *shared) avaDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != avaNPCID {
		return
	}
	if event.Kind != "message" || event.StepID != avaMessageStep {
		return
	}
	resolved, ok := s.schematicByKey(ballisticSchematic)
	if ok && s.avaReady(event.Player) && !ownsSchematic(event.Player, resolved) &&
		s.giveSchematic(event.Player, resolved) {
		return
	}
	event.Handled = true
	event.End = true
}

// avaCondition answers Ava's ready/owns conditions
// (schematics/Sources.Schematics.js the Ava conditions).
func (s *shared) avaCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != avaNPCID {
		return nil
	}
	if event.StepID != avaReadyStep && event.StepID != avaOwnsStep {
		return nil
	}
	resolved, ok := s.schematicByKey(ballisticSchematic)
	if !ok {
		return nil
	}
	ready := s.avaReady(event.Player)
	owns := ownsSchematic(event.Player, resolved)
	var answer bool
	if event.StepID == avaReadyStep {
		answer = ready && !owns
	} else {
		answer = ready && owns
	}
	return &answer
}

// raleyBeforeInteraction hands over the bosun's workbench
// schematic on Elder Raley's Talk-to after The Red Reef
// (schematics/Sources.Schematics.js the Raley click).
func (s *shared) raleyBeforeInteraction(event *plugins.NpcInteractionEvent) {
	if event == nil || event.Player == nil || event.NPC == nil || event.NPC.ID != raleyNPCID || event.ClickType != 1 {
		return
	}
	p := event.Player
	if !s.questComplete(p, redReefQuest) || playerBusy(p) {
		return
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return
	}
	resolved, ok := s.schematicByKey(bosunsSchematic)
	if !ok || ownsSchematic(p, resolved) {
		return
	}
	event.Handled = true
	if s.giveSchematic(p, resolved) {
		schematicItemBox(p, resolved.row.ItemID, raleyHandsText)
	}
}

// redReefCompleted emits the bosun's schematic's
// collection-log entry when The Red Reef completes
// (schematics/Sources.Schematics.js the quest hook).
func (s *shared) redReefCompleted(payload any) {
	var p *game.Player
	var quest string
	switch event := payload.(type) {
	case map[string]any:
		quest, _ = event["key"].(string)
		if quest == "" {
			quest, _ = event["quest"].(string)
		}
		p, _ = event["player"].(*game.Player)
	case *questCompletedEvent:
		quest, p = event.Key, event.Player
	case questCompletedEvent:
		quest, p = event.Key, event.Player
	}
	if quest != redReefQuest || p == nil {
		return
	}
	if resolved, ok := s.schematicByKey(bosunsSchematic); ok {
		s.emitEvent("collection-log:obtain", &collectionLogObtainEvent{
			Player: p, ItemID: resolved.row.ItemID, Amount: 1, Ensure: true,
		})
	}
}

// questCompletedEvent is the "quest:completed" payload
// shape this slice accepts.
type questCompletedEvent struct {
	Player *game.Player
	Key    string
}

// registerSchematicSources wires the sources
// (schematics/Sources.Schematics.js register).
func (s *shared) registerSchematicSources() {
	s.api.OnCustomEvent("npc-dialogue:action", s.avaDialogueAction)
	s.api.OnNpcDialogueCondition(s.avaCondition)
	s.api.OnBeforeNpcInteraction(s.raleyBeforeInteraction)
	s.api.OnCustomEvent("quest:completed", s.redReefCompleted)
}
