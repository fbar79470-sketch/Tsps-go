package magearena

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// kolodion.go is Kolodion.MageArena.js: Kolodion in the Mage
// Arena bank after Mage Arena I. This unit picks his transcript
// variant, answers its conditions and does what its steps say;
// the words are the transcripts'. MageArenaI handles the duel
// offer and post-duel dialogue; this takes over once the player
// chooses a god cape at the statues.

const (
	kolodionName  = "Kolodion"
	kolodionPage  = "Mage Arena II"
	halfTrained   = 51
	almostTrained = 90
)

const (
	variantStart      = "starting-off"
	variantAgain      = "starting-off-talking-to-kolodion-again"
	variantAllRemains = "starting-off-after-handing-in-all-3-remains"
	variantAfter      = "talking-to-kolodion-after-the-mini-quest"
	variantHolding    = "talking-to-kolodion-after-the-mini-quest-if-remains-have-been-given-to-kolodion-but-not-yet-used-to-redeem-a-cape"
)

const (
	acceptOption      = "Great, I've been waiting for an improvement!"
	symbolHanded      = "Kolodion hands you an enchanted symbol."
	capeImbued        = "Kolodion takes your cape and imbues it with the power of the gods before handing it back."
	condNotMastered   = "If player hasn't mastered all the god spells yet:"
	condBelowMagic    = "If player doesn't have 75 Magic:"
	condReady         = "If player has mastered all the god spells and is 75 Magic:"
	condRoomForSymbol = "If the player has room in their inventory for the symbol:"
	condNoRoomSymbol  = "If the player doesn't have room in their inventory for the symbol:"
	condNoSymbol      = "If the player doesn't have an enchanted symbol:"
	condNoSymbolFull  = "If the player doesn't have an enchanted symbol and their inventory is full:"
)

var (
	holdingLinePattern = regexp.MustCompile(`^You may currently have .* imbued, just hand over the cape when you're ready\.$`)
	castCountPattern   = regexp.MustCompile(`^If player has cast (.+?) (less than|at least) (\d+) times:$`)
)

func handedMessage(f *follower) string {
	return fmt.Sprintf("You hand Kolodion the remains of %s.", f.handedIn)
}

// tierOf: 0 under 51 casts, 1: 51-89, 2: 90-99, 3: 100.
func tierOf(p *game.Player, g *god) int {
	casts := chargeOf(p, g)
	switch {
	case casts >= castsRequired:
		return 3
	case casts >= almostTrained:
		return 2
	case casts >= halfTrained:
		return 1
	default:
		return 0
	}
}

func mastered(p *game.Player) bool {
	for i := range gods {
		if chargeOf(p, &gods[i]) < castsRequired {
			return false
		}
	}
	return true
}

func castCondition(p *game.Player, match []string) *bool {
	var g *god
	for i := range gods {
		if gods[i].spellName == match[1] {
			g = &gods[i]
		}
	}
	if g == nil {
		return nil
	}
	casts := chargeOf(p, g)
	threshold, err := strconv.Atoi(match[3])
	if err != nil {
		return nil
	}
	var answer bool
	if match[2] == "less than" {
		answer = casts < threshold
	} else {
		// "at least" tiers are a ladder (51, 90, 100): only
		// the highest one reached applies.
		answer = casts >= threshold
		for _, rung := range []int{halfTrained, almostTrained, castsRequired} {
			if rung > threshold && casts >= rung {
				answer = false
				break
			}
		}
	}
	return &answer
}

func hasRoom(p *game.Player) bool {
	return p != nil && p.Inventory() != nil && p.Inventory().GetFreeSlots() > 0
}

// remainsToHandIn is the first carried remains Kolodion
// doesn't hold yet, Saradomin first.
func (s *shared) remainsToHandIn(p *game.Player) *follower {
	for i := range followers {
		f := &followers[i]
		if carriesRemains(p, f) && !holdsRemains(p, f) {
			return f
		}
	}
	return nil
}

// takeRemains takes every carried copy into Kolodion's keeping
// (duplicates are all taken).
func (s *shared) takeRemains(p *game.Player, f *follower) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	amount := p.Inventory().GetAmount(f.remainsID)
	if amount <= 0 {
		return false
	}
	p.Inventory().Delete(f.remainsID, amount)
	s.setComponents(p, componentsOf(p)|f.bit)
	p.SendMessage(handedMessage(f))
	return true
}

func isKolodionContext(definitionName string) bool {
	return definitionName == kolodionName
}

func (s *shared) pickVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil || event.Player == nil || event.Definition == nil ||
		!isKolodionContext(event.Definition.Name()) {
		return nil
	}
	p := event.Player
	if p.GetAttribute(capeReceivedAttribute) != true {
		return nil
	}
	switch s.stageII(p) {
	case stageIINotStarted:
		return plugins.DialogueVariant(variantStart)
	case stageIIStarted:
		return plugins.DialogueVariant(variantAgain)
	case stageIIHunting:
		f := s.remainsToHandIn(p)
		if f == nil {
			return plugins.DialogueVariant(variantAgain)
		}
		s.mu.Lock()
		s.pending[p] = f
		s.mu.Unlock()
		return plugins.DialogueVariant(f.handInVariant)
	case stageIIAllRemains:
		return plugins.DialogueVariant(variantAllRemains)
	default:
		// After the miniquest he keeps remains for later
		// capes: carried ones go into his keeping.
		for i := range followers {
			if carriesRemains(p, &followers[i]) {
				s.takeRemains(p, &followers[i])
			}
		}
		if componentsOf(p) != 0 {
			return plugins.DialogueVariant(variantHolding)
		}
		return plugins.DialogueVariant(variantAfter)
	}
}

func (s *shared) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.Definition == nil ||
		!isKolodionContext(event.Definition.Name()) {
		return nil
	}
	p := event.Player
	if match := castCountPattern.FindStringSubmatch(event.Text); match != nil {
		return castCondition(p, match)
	}
	var answer bool
	switch event.Text {
	case condNotMastered:
		answer = !mastered(p)
	case condBelowMagic:
		answer = !hasMageArenaMagic(p)
	case condReady:
		answer = mastered(p) && hasMageArenaMagic(p)
	case condRoomForSymbol:
		answer = hasRoom(p)
	case condNoRoomSymbol:
		answer = !hasRoom(p)
	case condNoSymbol:
		// A full pack gets the "free up a space" line
		// instead of a symbol.
		answer = !ownsItem(p, enchantedSymbol) && hasRoom(p)
	case condNoSymbolFull:
		answer = !ownsItem(p, enchantedSymbol) && !hasRoom(p)
	default:
		return nil
	}
	return &answer
}

func (s *shared) chooseOption(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil ||
		!isKolodionContext(event.DefinitionName) || event.Option != acceptOption {
		return
	}
	if s.stageII(event.Player) == stageIINotStarted {
		s.setStageII(event.Player, stageIIStarted)
	}
}

func (s *shared) giveSymbol(action *game.NpcDialogueActionEvent) {
	p := action.Player
	action.Handled = true
	if !ownsItem(p, enchantedSymbol) && hasRoom(p) {
		p.Inventory().Adds(enchantedSymbol, 1)
		action.Box = &game.NpcDialogueBox{Items: []int{enchantedSymbol}}
	}
	if s.stageII(p) < stageIIHunting {
		s.setStageII(p, stageIIHunting)
	}
}

// handInTail is a hand-in's lines after "Kolodion takes the
// <remains>.", without its closing "options above" jump.
func handInTail(steps []definition.DialogueStep) []definition.DialogueStep {
	taken := -1
	for i, step := range steps {
		if step.Type == "message" {
			taken = i
			break
		}
	}
	if taken < 0 {
		return steps
	}
	tail := steps[taken+1:]
	out := make([]definition.DialogueStep, 0, len(tail))
	for i, step := range tail {
		if step.Type == "jump" && i == len(tail)-1 {
			continue
		}
		out = append(out, step)
	}
	return out
}

// handInRemains: "Kolodion takes the <remains>." into his
// keeping, shown as its item box; any other carried remains
// follows in the same conversation, and the third moves
// straight on to the god cape.
func (s *shared) handInRemains(action *game.NpcDialogueActionEvent, f *follower) {
	p := action.Player
	s.mu.Lock()
	delete(s.pending, p)
	s.mu.Unlock()
	action.Handled = true
	if !s.takeRemains(p, f) {
		action.End = true
		return
	}
	last := componentsOf(p) == allComponents
	if last {
		s.setStageII(p, stageIIAllRemains)
	}
	var another *follower
	if !last {
		another = s.remainsToHandIn(p)
	}
	if another != nil {
		s.mu.Lock()
		s.pending[p] = another
		s.mu.Unlock()
	}
	request := &game.StartNamedRequest{
		Player: p, NPC: action.NPC, NPCID: action.NPCID, HasNPCID: true,
		DefinitionName: kolodionName, DefinitionID: action.DefinitionID,
		VariantPage: kolodionPage, HasVariant: true, VariantIsObject: true,
	}
	switch {
	case last:
		request.Variant = variantAllRemains
	case another != nil:
		request.Variant = another.handInVariant
	default:
		request.Variant = f.handInVariant
		request.Select = handInTail
	}
	chain := game.NewDialogueChainBuilder().
		Add(game.NewItemStatementDialogue(0, f.remainsID, action.Text)).
		Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			s.emitEvent("npc-dialogue:start", request)
		})))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

// canImbue: all three remains the first time, then that
// follower's remains (held or carried).
func (s *shared) canImbue(p *game.Player, f *follower) bool {
	stage := s.stageII(p)
	if stage == stageIIAllRemains {
		return true
	}
	return stage == stageIIComplete && (holdsRemains(p, f) || carriesRemains(p, f))
}

// imbue swaps the cape for its imbued one; the first imbue
// completes the miniquest.
func (s *shared) imbue(action *game.NpcDialogueActionEvent, f *follower) {
	p := action.Player
	s.mu.Lock()
	delete(s.pending, p)
	used := s.usedCape[p]
	delete(s.usedCape, p)
	s.mu.Unlock()
	action.Handled = true
	if p.Inventory() == nil {
		action.End = true
		return
	}
	cape := 0
	if used != 0 && p.Inventory().Contains(used) {
		cape = used
	} else {
		for _, id := range f.capeIDs {
			if p.Inventory().Contains(id) {
				cape = id
				break
			}
		}
	}
	if cape == 0 || !s.canImbue(p, f) {
		action.End = true
		return
	}
	p.Inventory().Delete(cape, 1)
	p.Inventory().Adds(f.imbuedID, 1)
	action.Box = &game.NpcDialogueBox{Items: []int{f.imbuedID}}
	if s.stageII(p) == stageIIAllRemains {
		s.setComponents(p, 0)
		s.completeII(p)
	} else {
		s.setComponents(p, componentsOf(p)&^f.bit)
	}
}

func (s *shared) runAction(payload any) {
	action, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || action == nil || action.Player == nil ||
		!isKolodionContext(action.DefinitionName) || action.Kind != "message" {
		return
	}
	if action.Text == symbolHanded {
		s.giveSymbol(action)
		return
	}
	s.mu.Lock()
	f := s.pending[action.Player]
	s.mu.Unlock()
	if f == nil {
		return
	}
	if action.Text == capeImbued {
		s.imbue(action, f)
		return
	}
	if s.stageII(action.Player) == stageIIHunting {
		s.handInRemains(action, f)
	}
}

// fillHoldingLine lists only the capes he holds remains for.
func (s *shared) fillHoldingLine(payload any) {
	line, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || line == nil || line.Player == nil ||
		!isKolodionContext(line.DefinitionName) ||
		!holdingLinePattern.MatchString(line.Text) {
		return
	}
	var capes []string
	for i := range followers {
		if holdsRemains(line.Player, &followers[i]) {
			capes = append(capes, "a "+followers[i].god.name+" cape")
		}
	}
	if len(capes) == 0 {
		return
	}
	list := capes[0]
	if len(capes) > 1 {
		list = strings.Join(capes[:len(capes)-1], ", ") + " and " + capes[len(capes)-1]
	}
	line.Text = fmt.Sprintf("You may currently have %s imbued, just hand over the cape when you're ready.", list)
}

// capeSteps: the cape variant's Yes/No menu when the cape can
// be imbued, otherwise only its "bring me the remains" line.
func (s *shared) capeSteps(p *game.Player, f *follower, steps []definition.DialogueStep) []definition.DialogueStep {
	var out []definition.DialogueStep
	if s.canImbue(p, f) {
		for _, step := range steps {
			if step.Type != "condition" {
				out = append(out, step)
			}
		}
		return out
	}
	for _, step := range steps {
		if step.Type == "condition" {
			out = append(out, step.Steps...)
		}
	}
	return out
}

// useCapeOnKolodion: a god cape used on Kolodion once he can
// imbue it (from all three remains handed in).
func (s *shared) useCapeOnKolodion(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil ||
		!isKolodionContext(event.DefinitionName) {
		return
	}
	p := event.Player
	f := followerByCape(event.ItemID)
	if f == nil || s.stageII(p) < stageIIAllRemains {
		return
	}
	if s.stageII(p) == stageIIComplete && carriesRemains(p, f) {
		s.takeRemains(p, f)
	}
	s.mu.Lock()
	s.pending[p] = f
	s.usedCape[p] = event.ItemID
	s.mu.Unlock()
	request := &game.StartNamedRequest{
		Player: p, NPC: event.Target, NPCID: event.NpcID, HasNPCID: true,
		DefinitionName: kolodionName,
		Variant:        f.capeVariant, VariantPage: kolodionPage,
		HasVariant: true, VariantIsObject: true,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			return s.capeSteps(p, f, steps)
		},
	}
	s.emitEvent("npc-dialogue:start", request)
	if request.Handled {
		event.Handled = true
	}
}

func (s *shared) registerKolodion(api *plugins.Api) {
	api.OnNpcDialogueVariant(s.pickVariant)
	api.OnNpcDialogueCondition(s.answerCondition)
	api.OnCustomEvent("npc-dialogue:choice", s.chooseOption)
	api.OnCustomEvent("npc-dialogue:action", s.runAction)
	api.OnCustomEvent("npc-dialogue:line", s.fillHoldingLine)
	api.OnItemOnNpc(s.useCapeOnKolodion, nil)
}
