package quests

import (
	"strconv"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The four Tower of Ascension trials (hod/Tower.
// TheHeartOfDarkness.js): the passphrase puzzle, the
// brawler waves, the traitor, and the duel with Itzla.
// State persists packed in "the-heart-of-darkness:tower"
// (letters/directions/phrase/traitor rolls and the
// trial flags); the scene cast lives on the unit.

const (
	hodTowerStateAttr = "the-heart-of-darkness:tower"

	hodTowerJanusNPC      = 13766
	hodTowerItzlaNPC      = 13770
	hodTowerItzlaFighter  = 13771
	hodTowerItzlaHurt     = 13772
	hodTowerItzlaOpponent = 13784
	hodTowerItzlaDown     = 13785

	hodTowerKeyItem     = 29877
	hodTowerBookItem    = 29878
	hodTowerPoemItem    = 29879
	hodTowerNoteItem    = 29883
	hodTowerBandageItem = 29884

	hodTowerGateLoc        = 55354
	hodTowerBookChestLoc   = 54372
	hodTowerLetterChestLoc = 54376
	hodTowerDirChestLoc    = 54374
	hodTowerMedicalBoxLoc  = 54378

	hodLetterInterface    = 809
	hodDirectionInterface = 810
	hodPaperInterface     = 808
	hodMainModalUID       = (161 << 16) | 16
)

var (
	hodTowerAscended   = []int{13767, 13768, 13769}
	hodTowerAcolytes   = []int{13780, 13781, 13782, 13783}
	hodTowerNames      = []string{"Tenoch", "Silia", "Adrius", "Eleuia"}
	hodTowerScraps     = []int{29880, 29881, 29882}
	hodTowerExitStairs = map[int]bool{54370: true, 54371: true}
	hodTowerWords      = [3][4]string{{"Chua", "Moki", "Lini", "Kualt"}, {"Chaki", "Koma", "Ueai", "Huka"}, {"Iknil", "Kemo", "Ami", "Ikam"}}
	hodTowerDirections = []string{"Makt", "Takam", "Uitt", "Silam"}
	hodTowerLetters    = []string{"DAWN", "RALO", "RANI"}
	hodTowerLobby      = game.Location{X: 1637, Y: 3221, Z: 0}
)

const (
	hodTVFirst        = "descending-into-the-tower-of-ascension-first-trial"
	hodTVHint         = "descending-into-the-tower-of-ascension-first-trial-talking-to-prince-itzla-arkan-before-receiving-the-poem"
	hodTVTranslate    = "descending-into-the-tower-of-ascension-first-trial-talking-to-prince-itzla-arkan-after-reading-the-poem"
	hodTVNote         = "descending-into-the-tower-of-ascension-first-trial-talking-to-prince-itzla-arkan-with-the-completed-note"
	hodTVPhrase       = "descending-into-the-tower-of-ascension-first-trial-talking-to-forebearer-janus-with-the-completed-note"
	hodTVAscended     = "descending-into-the-tower-of-ascension-first-trial-talking-to-an-emissary-ascended-before-completing-the-first-trial"
	hodTVAscendedDone = "descending-into-the-tower-of-ascension-talking-to-an-emissary-ascended-after-completing-the-first-trial"
	hodTVAfterFirst   = "descending-into-the-tower-of-ascension-talking-to-forebearer-janus-after-completing-the-first-trial"
	hodTVSecond       = "descending-into-the-tower-of-ascension-second-trial-talking-to-forebearer-janus"
	hodTVSecondItzla  = "descending-into-the-tower-of-ascension-second-trial-talking-to-itzla-before-beginning-the-fight"
	hodTVSecondDone   = "descending-into-the-tower-of-ascension-second-trial-after-the-fight"
	hodTVSecondItzlaD = "descending-into-the-tower-of-ascension-second-trial-after-the-fight-talking-to-itzla"
	hodTVThird        = "descending-into-the-tower-of-ascension-third-trial"
	hodTVThirdItzla   = "descending-into-the-tower-of-ascension-third-trial-talking-to-prince-itzla-again"
	hodTVChoose       = "descending-into-the-tower-of-ascension-third-trial-choosing-the-traitor"
	hodTVThirdDone    = "descending-into-the-tower-of-ascension-third-trial-talking-to-prince-itzla-arkan-after-the-execution"
	hodTVFourth       = "descending-into-the-tower-of-ascension-fourth-trial"
	hodTVYielded      = "descending-into-the-tower-of-ascension-speaking-to-forebearer-janus-after-defeating-prince-itzla"
	hodTVThirdJanus   = "descending-into-the-tower-of-ascension-third-trial-talking-to-janus-during-the-trial"
)

type hodTowerState struct {
	letters        int
	directions     [4]int
	phrase         [3]int
	traitor        int
	failed2        int
	consulted      int
	failed3        int
	failures       int
	gate           int
	lettersOpen    int
	directionsOpen int
	attempts       int
	readPoem       int
	translated     int
	accused        int
}

type hodTowerScene struct {
	scene     *Scene
	janus     *game.NPC
	itzla     *game.NPC
	acolytes  []*game.NPC
	wave      int
	pending   []hodTowerPending
	fighters  map[*game.NPC]bool
	bandages  map[string]int
	duel      *game.NPC
	defeated  map[*game.NPC]bool
	companion bool
}

type hodTowerPending struct {
	id     int
	target any // *game.Player or *game.NPC
	x, y   int
}

type hodTower struct {
	h      *heartOfDarkness
	scenes map[*game.Player]*hodTowerScene
	locks  map[*game.Player]int
}

func newHodTower(h *heartOfDarkness) *hodTower {
	return &hodTower{h: h, scenes: map[*game.Player]*hodTowerScene{}, locks: map[*game.Player]int{}}
}

func (t *hodTower) active(p *game.Player) *hodTowerScene {
	if scene := t.h.scenes.Get(p); scene != nil && scene.Name == "tower" {
		return t.scenes[p]
	}
	return nil
}

func (t *hodTower) inTrial(p *game.Player) bool { return t.active(p) != nil }

func (t *hodTower) reset(p *game.Player) { p.SetAttribute(hodTowerStateAttr, "") }

func hodShuffle(values []int) []int {
	out := append([]int(nil), values...)
	for i := len(out) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (t *hodTower) state(p *game.Player) hodTowerState {
	raw, _ := p.GetAttribute(hodTowerStateAttr).(string)
	parts := strings.Split(raw, ",")
	if len(parts) == 20 {
		var values [20]int
		ok := true
		for i, part := range parts {
			v, err := strconv.Atoi(part)
			if err != nil {
				ok = false
				break
			}
			values[i] = v
		}
		if ok {
			return hodTowerState{
				letters: values[0], directions: [4]int{values[1], values[2], values[3], values[4]},
				phrase: [3]int{values[5], values[6], values[7]}, traitor: values[8],
				failed2: values[9], consulted: values[10], failed3: values[11], failures: values[12],
				gate: values[13], lettersOpen: values[14], directionsOpen: values[15],
				attempts: values[16], readPoem: values[17], translated: values[18], accused: values[19],
			}
		}
	}
	directions := hodShuffle([]int{0, 1, 2, 3})
	state := hodTowerState{
		letters:    p81RandInt(3),
		directions: [4]int{directions[0], directions[1], directions[2], directions[3]},
		phrase:     [3]int{p81RandInt(4), p81RandInt(4), p81RandInt(4)},
		traitor:    p81RandInt(4),
		accused:    -1,
	}
	t.save(p, state)
	return state
}

func (t *hodTower) save(p *game.Player, s hodTowerState) {
	values := []int{s.letters, s.directions[0], s.directions[1], s.directions[2], s.directions[3],
		s.phrase[0], s.phrase[1], s.phrase[2], s.traitor, s.failed2, s.consulted, s.failed3,
		s.failures, s.gate, s.lettersOpen, s.directionsOpen, s.attempts, s.readPoem, s.translated, s.accused}
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.Itoa(v)
	}
	p.SetAttribute(hodTowerStateAttr, strings.Join(parts, ","))
}

func (t *hodTower) change(p *game.Player, mutate func(*hodTowerState)) {
	state := t.state(p)
	mutate(&state)
	t.save(p, state)
	t.syncVarbits(p)
}

func (t *hodTower) syncVarbits(p *game.Player) {
	if t.h.stage(p) < hodStageTrials {
		return
	}
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	data := t.state(p)
	for _, pair := range [][2]int{
		{11133, data.failed2}, {11134, data.consulted}, {11135, data.failed3},
		{11140, data.failures}, {11165, data.gate}, {11166, data.lettersOpen},
		{11167, data.directionsOpen}, {11168, data.attempts}, {11170, data.readPoem},
		{11171, data.translated},
	} {
		sender.SendVarbit(pair[0], pair[1])
	}
}

func (t *hodTower) box(p *game.Player, text string, items []int) {
	t.h.playSelect(p, hodTowerJanusNPC, hodTVFirst, nil,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return []definition.DialogueStep{
				{Type: "message", Text: text, HasText: true, ID: "hod-tower-box"},
			}
		})
	// The box items ride the action event; stash them on
	// the player for handleAction.
	p.SetAttribute("the-heart-of-darkness:tower-box", items)
}

func (t *hodTower) give(p *game.Player, ids []int, text string) {
	var missing []int
	for _, id := range ids {
		held := p81Has(p, id, 1)
		for _, scrap := range hodTowerScraps {
			if id == scrap && p81Has(p, hodTowerNoteItem, 1) {
				held = true
			}
		}
		if !held {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		t.box(p, "You open the chest, but there is nothing of interest inside.", nil)
		return
	}
	if p81FreeSlots(p) < len(missing) {
		t.box(p, strings.TrimSuffix(text, ".")+", but you don't have enough room to take them.", ids)
		return
	}
	for _, id := range missing {
		p81Give(p, id, 1)
	}
	t.box(p, text, ids)
}

func (t *hodTower) selectVariant(p *game.Player, npcID int) string {
	if t.active(p) == nil {
		return ""
	}
	current := t.h.stage(p)
	switch {
	case npcID == hodTowerJanusNPC:
		switch {
		case current == hodStageTrial1:
			if p81Has(p, hodTowerNoteItem, 1) {
				return hodTVPhrase
			}
			return hodTVFirst
		case current == hodStagePassphrase:
			return hodTVAfterFirst
		case current == hodStageTrial2:
			return hodTVSecond
		case current == hodStageSurvived:
			return hodTVThird
		case current == hodStageTrial3:
			return hodTVThirdJanus
		case current == hodStageTraitor:
			return hodTVFourth
		case current >= hodStageYielded:
			return hodTVYielded
		}
	case npcID == hodTowerItzlaNPC || npcID == hodTowerItzlaFighter || npcID == hodTowerItzlaHurt:
		switch {
		case current == hodStageTrial1:
			switch {
			case p81Has(p, hodTowerNoteItem, 1):
				return hodTVNote
			case t.state(p).readPoem != 0:
				return hodTVTranslate
			default:
				return hodTVHint
			}
		case current == hodStageTrial2:
			return hodTVSecondItzla
		case current == hodStageSurvived:
			return hodTVSecondItzlaD
		case current == hodStageTrial3:
			return hodTVThirdItzla
		case current == hodStageTraitor:
			return hodTVThirdDone
		}
	default:
		for _, id := range hodTowerAscended {
			if npcID == id {
				if current < hodStagePassphrase {
					return hodTVAscended
				}
				return hodTVAscendedDone
			}
		}
		for i, id := range hodTowerAcolytes {
			if npcID == id {
				return "descending-into-the-tower-of-ascension-third-trial-questioning-" +
					strings.ToLower(hodTowerNames[i])
			}
		}
	}
	return ""
}

var hodTraitorConditions = map[string][2]any{
	"DFyb_t": {0, false}, "rgz6SK": {0, false}, "eXupGb": {0, true}, "-Kj4rx": {0, true},
	"LX4ceH": {1, false}, "W981Jm": {1, false}, "rTbiB-": {1, true}, "eHBR0T": {1, true},
	"gA4fIP": {2, false}, "V9XCM3": {2, false}, "xfk_Av": {2, true}, "JQsjvj": {2, true},
	"ahMG0V": {3, false}, "Rp_XWa": {3, false}, "BoafeO": {3, true}, "F-P-z3": {3, true},
}

func (t *hodTower) answerCondition(p *game.Player, stepID string) *bool {
	if t.active(p) == nil {
		return nil
	}
	data := t.state(p)
	if condition, ok := hodTraitorConditions[stepID]; ok {
		index, yes := condition[0].(int), condition[1].(bool)
		return p81Answer((data.traitor == index) == yes)
	}
	heldScrap := false
	for _, scrap := range hodTowerScraps {
		heldScrap = heldScrap || p81Has(p, scrap, 1)
	}
	switch stepID {
	case "axmZBm":
		return p81Answer(false)
	case "HrF8WL":
		return p81Answer(!p81Has(p, hodTowerNoteItem, 1) && !heldScrap)
	case "fiET8W":
		return p81Answer(heldScrap && !p81Has(p, hodTowerNoteItem, 1))
	case "pI4GD8":
		return p81Answer(!p81Has(p, hodTowerKeyItem, 1) && data.gate == 0)
	case "EgeN2l":
		return p81Answer((p81Has(p, hodTowerKeyItem, 1) || data.gate != 0) && !p81Has(p, hodTowerBookItem, 1))
	case "vl7lj7":
		return p81Answer(p81Has(p, hodTowerBookItem, 1) && !p81Has(p, hodTowerPoemItem, 1))
	case "sWx0Gp":
		return p81Answer(!p81Has(p, hodTowerBandageItem, 1))
	case "QK5TP0":
		return p81Answer(p81Has(p, hodTowerBandageItem, 1))
	case "428YHT":
		return p81Answer(t.h.stage(p) >= hodStageSurvived)
	case "4c5cRY":
		return p81Answer(data.accused != data.traitor)
	case "LdzHnw":
		return p81Answer(data.accused == data.traitor)
	}
	return nil
}

func (t *hodTower) transition(p *game.Player, value, nextNPC int, variant string,
	transform func([]definition.DialogueStep) []definition.DialogueStep) {
	h := t.h
	h.scenes.Fade(p, true)
	h.scenes.Hold(p)
	h.scenes.Controls(p, true, false)
	key := any(p)
	if scene := h.scenes.Get(p); scene != nil {
		key = scene
	}
	h.scenes.Later(key, 2, func() {
		h.scenes.End(p, false)
		h.advance(p, value)
		var remove []int
		switch {
		case value >= hodStageTrial3:
			remove = []int{hodTowerBandageItem}
		case value == hodStageTrial2:
			remove = append([]int{hodTowerKeyItem, hodTowerBookItem, hodTowerPoemItem, hodTowerNoteItem},
				hodTowerScraps...)
		}
		for _, id := range remove {
			if amount := p.Inventory().GetAmount(id); amount > 0 {
				p81Delete(p, id, amount)
			}
		}
		plane := 2
		if value < hodStageTrial2 {
			plane = 1
		}
		scene := h.scenes.Open(p, "tower",
			[]SceneBounds{{MinX: 1632, MaxX: 1649, MinY: 3214, MaxY: 3229, Z: plane}},
			SceneRules{
				Multi: true,
				CanAttack: func(attacker, target game.AreaActor, method any) *bool {
					// Only the owner's fight: actors attack
					// the owner/companion and vice versa.
					return nil
				},
			}, OpenOptions{})
		p81Move(p, game.Location{X: 1637, Y: 3221, Z: plane})
		cast := &hodTowerScene{scene: scene, wave: -1, fighters: map[*game.NPC]bool{},
			bandages: map[string]int{}, defeated: map[*game.NPC]bool{}}
		cast.janus = h.scenes.Actor(scene, hodTowerJanusNPC, hodTile(1644, 3225, plane), hodFace(1642, 3223))
		itzlaID := hodTowerItzlaNPC
		if value == hodStageTrial2 {
			itzlaID = hodTowerItzlaFighter
		}
		cast.itzla = h.scenes.Actor(scene, itzlaID, hodTile(1638, 3220, plane), hodFace(1637, 3221))
		if value < hodStageTrial2 {
			for i, id := range hodTowerAscended {
				h.scenes.Actor(scene, id, hodTile(1637+i*3, 3225, plane), nil)
			}
		}
		if value == hodStageTrial3 {
			for i, id := range hodTowerAcolytes {
				cast.acolytes = append(cast.acolytes,
					h.scenes.Actor(scene, id, hodTile(1637+i*2, 3223, plane), hodFace(1640, 3221)))
			}
		}
		if value == hodStageTrial2 {
			for _, tile := range [][2]int{{1645, 3218}, {1645, 3219}, {1645, 3224}} {
				h.scenes.Loc(scene, SceneLoc{ID: hodTowerMedicalBoxLoc,
					Tile: hodTile(tile[0], tile[1], plane)}, nil)
			}
		}
		t.scenes[p] = cast
		h.scenes.Controls(p, false, false)
		h.scenes.Fade(p, false)
		h.scenes.Later(scene, 2, func() {
			h.scenes.CloseFade(p)
			if variant != "" {
				h.playSelect(p, nextNPC, variant, nil, transform)
			}
		})
	})
}

func (t *hodTower) afterFirst(steps []definition.DialogueStep) []definition.DialogueStep {
	phrase := t.h.variantSteps(hodTVPhrase)
	list, index, ok := hodLocate(phrase, "QtU6YH")
	if !ok || len(steps) == 0 {
		return steps
	}
	for _, step := range list[index].Steps {
		if step.Type == "choice" {
			return []definition.DialogueStep{steps[0], step}
		}
	}
	return steps
}

func (t *hodTower) climb(p *game.Player) {
	t.h.stopFollowing(p)
	current := t.h.stage(p)
	switch {
	case current <= hodStageTrial1:
		t.transition(p, hodStageTrial1, hodTowerJanusNPC, hodTVFirst,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if len(steps) > 1 {
					return steps[:1]
				}
				return steps
			})
	case current <= hodStageTrial2:
		if current == hodStagePassphrase {
			t.transition(p, current, hodTowerJanusNPC, hodTVAfterFirst, t.afterFirst)
		} else {
			t.transition(p, current, hodTowerJanusNPC, hodTVSecond, nil)
		}
	case current <= hodStageTrial3:
		if current == hodStageSurvived {
			t.transition(p, current, hodTowerJanusNPC, hodTVSecondDone, nil)
		} else {
			t.transition(p, current, hodTowerJanusNPC, hodTVThird, nil)
		}
	default:
		t.transition(p, current, hodTowerJanusNPC, hodTVFourth, nil)
	}
}

// The transcript nests every later word under only the
// last option; build all 64 paths.
func (t *hodTower) phraseMenu(index int, chosen []string) definition.DialogueStep {
	step := definition.DialogueStep{Type: "choice"}
	for _, word := range hodTowerWords[index] {
		option := definition.DialogueOptionStep{Text: word + "."}
		words := append(append([]string{}, chosen...), word)
		if index < 2 {
			option.Steps = []definition.DialogueStep{t.phraseMenu(index+1, words)}
		} else {
			option.Steps = []definition.DialogueStep{
				{Type: "action", ID: "hod-phrase", Text: strings.Join(words, " "), HasText: true},
			}
		}
		step.Options = append(step.Options, option)
	}
	return step
}

func (t *hodTower) talk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil {
		return false
	}
	p, npcID := event.Player, event.NpcID
	variant := t.selectVariant(p, npcID)
	if variant == "" {
		return false
	}
	event.Handled = true
	if npcID == hodTowerJanusNPC && t.h.stage(p) == hodStageTrial1 {
		t.h.playSelect(p, hodTowerJanusNPC, hodTVPhrase, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				var menu *definition.DialogueStep
				for i := range steps {
					if steps[i].Type == "choice" {
						menu = &steps[i]
						break
					}
				}
				if menu == nil || len(steps) == 0 {
					return steps
				}
				rebuilt := *menu
				rebuilt.Options = nil
				for _, option := range menu.Options {
					if option.Text != "About that passphrase..." {
						rebuilt.Options = append(rebuilt.Options, option)
						continue
					}
					branch := []definition.DialogueStep{
						{PlayerText: "About that passphrase...", HasPlayer: true},
						{Type: "line", Speaker: "Forebearer Janus", HasSpeaker: true,
							Text: "Do you have it yet?", HasText: true},
					}
					heldScrap := false
					for _, scrap := range hodTowerScraps {
						heldScrap = heldScrap || p81Has(p, scrap, 1)
					}
					if p81Has(p, hodTowerNoteItem, 1) || heldScrap {
						branch = append(branch,
							definition.DialogueStep{PlayerText: "I think so!", HasPlayer: true},
							t.phraseMenu(0, nil))
					} else {
						branch = append(branch,
							definition.DialogueStep{PlayerText: "Not quite yet, but I'll have it in no time.", HasPlayer: true},
							definition.DialogueStep{Type: "line", Speaker: "Forebearer Janus", HasSpeaker: true,
								Text: "We shall see.", HasText: true})
					}
					option.Steps = branch
					rebuilt.Options = append(rebuilt.Options, option)
				}
				return []definition.DialogueStep{steps[0], rebuilt}
			})
		return true
	}
	var transform func([]definition.DialogueStep) []definition.DialogueStep
	if npcID == hodTowerJanusNPC && t.h.stage(p) == hodStagePassphrase {
		transform = t.afterFirst
	}
	t.h.playSelect(p, npcID, variant, event.NPC, transform)
	return true
}

func (t *hodTower) pickpocket(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		t.h.stage(event.Player) != hodStageTrial1 {
		return false
	}
	ascended := false
	for _, id := range hodTowerAscended {
		ascended = ascended || event.NpcID == id
	}
	if !ascended {
		return false
	}
	p := event.Player
	event.Handled = true
	switch {
	case p81Has(p, hodTowerKeyItem, 1) || t.state(p).gate != 0:
		t.box(p, "There doesn't seem to be anything of value in their pocket.", nil)
	case p81FreeSlots(p) > 0:
		p.PerformAnimation(881, 0)
		t.h.scenes.Later(t.active(p).scene, 1, func() {
			t.give(p, []int{hodTowerKeyItem}, "You pull a key out of the cultist's pocket.")
			p.Skills().AddExperiences(game.SkillThieving, 10)
		})
	default:
		p.SendMessage("You need some free inventory space.")
	}
	return true
}

func (t *hodTower) unlockGate(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		event.ItemID != hodTowerKeyItem || event.ObjectID != hodTowerGateLoc ||
		t.h.stage(event.Player) != hodStageTrial1 {
		return
	}
	event.Handled = true
	p := event.Player
	if !p81Has(p, hodTowerKeyItem, 1) {
		return
	}
	p81Delete(p, hodTowerKeyItem, 1)
	t.change(p, func(s *hodTowerState) { s.gate = 1 })
	t.box(p, "You use the key to unlock the gate.", []int{hodTowerKeyItem})
}

func (t *hodTower) gate(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		event.ObjectID != hodTowerGateLoc {
		return false
	}
	p := event.Player
	event.Handled = true
	if t.state(p).gate == 0 {
		p.SendMessage("The gate is locked.")
		return true
	}
	// Walk across the gate row (doors.CrossingFor).
	face, typ := 0, 10
	if event.Object != nil {
		face, typ = event.Object.Face(), event.Object.Type()
	}
	if _, destination, ok := doors.CrossingFor(typ, face, event.Location, p.Location()); ok {
		p81WalkTo(p, destination, nil)
	} else {
		dest := event.Location
		if p.Location().X < dest.X {
			dest.X++
		} else {
			dest.X--
		}
		p81Move(p, dest)
	}
	return true
}

func (t *hodTower) chest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		t.h.stage(event.Player) != hodStageTrial1 {
		return false
	}
	id := event.ObjectID
	if id != hodTowerBookChestLoc && id != hodTowerLetterChestLoc && id != hodTowerDirChestLoc {
		return false
	}
	p := event.Player
	event.Handled = true
	if id == hodTowerBookChestLoc {
		if t.state(p).gate == 0 {
			return true
		}
		t.give(p, []int{hodTowerBookItem, hodTowerScraps[0]},
			"You open the chest and find a book and a scrap of paper inside.")
		return true
	}
	letters := id == hodTowerLetterChestLoc
	data := t.state(p)
	open := data.directionsOpen != 0
	if letters {
		open = data.lettersOpen != 0
	}
	if open {
		if letters {
			t.give(p, []int{hodTowerPoemItem, hodTowerScraps[1]},
				"You open the chest and find a poem and a scrap of paper inside.")
		} else {
			t.give(p, []int{hodTowerScraps[2]},
				"You open the chest and find a scrap of paper inside.")
		}
		return true
	}
	group := hodDirectionInterface
	if letters {
		group = hodLetterInterface
	}
	t.locks[p] = group
	p.SetInterfaceId(group)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSubInterface(hodMainModalUID, group, 0)
		if letters {
			sender.SendInterfaceScriptWithArgs(6963,
				game.ClientScriptInt((group<<16)|1), game.ClientScriptInt((group<<16)|4),
				game.ClientScriptInt(4), game.ClientScriptInt(3783), game.ClientScriptInt(1))
		} else {
			sender.SendInterfaceScriptWithArgs(1799, game.ClientScriptInt(4949))
		}
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(value int) {
		if t.locks[p] != group || t.active(p) == nil ||
			t.h.stage(p) != hodStageTrial1 || p.GetInterfaceId() != group {
			return
		}
		delete(t.locks, p)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		data := t.state(p)
		var correct bool
		if letters {
			// Wheel indices come from db rows 3698-3701;
			// without a db-row seam the code is the word's
			// letters at their alphabet positions (fail
			// closed unless the cache rows match).
			word := hodTowerLetters[data.letters]
			code := ""
			for i := 0; i < 4; i++ {
				code += strconv.Itoa(int(word[i] - 'A'))
			}
			correct = strconv.Itoa(value) == code+"00"
		} else {
			code := 0
			for i, direction := range data.directions {
				code += direction * hodPow4(i)
			}
			correct = value == code*10+4
		}
		if !correct {
			t.box(p, "That didn't seem to work.", nil)
			return
		}
		t.change(p, func(s *hodTowerState) {
			if letters {
				s.lettersOpen = 1
			} else {
				s.directionsOpen = 1
			}
		})
		if letters {
			t.give(p, []int{hodTowerPoemItem, hodTowerScraps[1]},
				"You unlock the chest and find a poem and a scrap of paper inside.")
		} else {
			t.give(p, []int{hodTowerScraps[2]},
				"You unlock the chest and find a scrap of paper inside.")
		}
	}})
	return true
}

func hodPow4(i int) int {
	out := 1
	for ; i > 0; i-- {
		out *= 4
	}
	return out
}

func (t *hodTower) read(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.Option != "" && !strings.EqualFold(event.Option, "Read") {
		return false
	}
	p, itemID := event.Player, event.ItemID
	isScrap := false
	for _, scrap := range hodTowerScraps {
		isScrap = isScrap || itemID == scrap
	}
	if itemID != hodTowerBookItem && itemID != hodTowerPoemItem &&
		itemID != hodTowerNoteItem && !isScrap {
		return false
	}
	if !p81Has(p, itemID, 1) {
		return false
	}
	event.Handled = true
	data := t.state(p)
	phrase := make([]string, 3)
	for i, index := range data.phrase {
		phrase[i] = hodTowerWords[i][index]
	}
	switch {
	case isScrap:
		all := true
		for _, scrap := range hodTowerScraps {
			all = all && p81Has(p, scrap, 1)
		}
		if all {
			for _, scrap := range hodTowerScraps {
				p81Delete(p, scrap, 1)
			}
			p81Give(p, hodTowerNoteItem, 1)
			t.box(p, "You combine the scraps of paper together.", []int{hodTowerNoteItem})
		} else {
			index := 0
			for i, scrap := range hodTowerScraps {
				if scrap == itemID {
					index = i
				}
			}
			t.paper(p, "", []string{phrase[index]})
		}
	case itemID == hodTowerNoteItem:
		t.paper(p, "", []string{strings.Join(phrase, " ")})
	case itemID == hodTowerPoemItem:
		t.change(p, func(s *hodTowerState) { s.readPoem = 1 })
		endings := []string{
			"the dawn whispers light's embrace.", "twilight's hues paint the sky's face.",
			"echoes tales of ancient lore.", "where dreams soar evermore.",
		}
		lines := make([]string, 4)
		for i, dir := range data.directions {
			lines[i] = "<col=faf9f6>" + hodTowerDirections[dir] + "</col>, " + endings[i]
		}
		t.paper(p, "Twilight", lines)
	default: // the book
		word := hodTowerLetters[data.letters]
		pick := func(index int, letter byte, yes, no string) string {
			if word[index] == letter {
				return yes
			}
			return no
		}
		t.h.rt.openBook(p, "The Recruit", []BookPage{{Lines: map[int]string{
			44: "I arrived at the tower,",
			45: "<col=FAF9F6>" + pick(0, 'D', "Disconcerted", "Restless") + "</col> and full of nerves.",
			46: "As I prepared for the trials", 47: "that <col=FAF9F6>Awaited</col>, I asked myself",
			48: "if I had what it took to join", 49: "the Emissaries?",
			51: "The tower was cold and",
			52: pick(2, 'W', "dark, isolated from the rest", "dark, with no sign of natural"),
			53: pick(2, 'W', "of the <col=FAF9F6>World</col>. Entering",
				"<col=FAF9F6>"+pick(2, 'L', "Light", "Nature")+"</col> anywhere. Entering"),
			54: "through the shadow-filled", 55: "gates, I hoped that all my",
			56: pick(3, 'N', "<col=FAF9F6>New</col>", "new") + " research would be",
			57: "enough.",
			60: "I prayed that I would be able",
			61: "to " + pick(3, 'O', "<col=FAF9F6>Obey</col>", "obey") + " their beliefs and",
			62: pick(3, 'I', "<col=FAF9F6>Invoke</col>", "deliver") + " the Final Dawn.",
		}}}, nil)
	}
	return true
}

func (t *hodTower) paper(p *game.Player, title string, lines []string) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for i := 5; i <= 18; i++ {
		sender.SendString("", (hodPaperInterface<<16)|i)
	}
	sender.SendString(title, (hodPaperInterface<<16)|7)
	for i, line := range lines {
		sender.SendString(line, (hodPaperInterface<<16)|(10+i*2))
	}
	p.SetInterfaceId(hodPaperInterface)
	sender.SendSubInterface(hodMainModalUID, hodPaperInterface, 0)
}

func (t *hodTower) handleLine(event *game.NpcDialogueLineEvent, text string) {
	p := event.Player
	if t.active(p) == nil {
		return
	}
	trigger := func(line string, value int, run func()) {
		if text != line {
			return
		}
		previous := event.After
		event.After = func() {
			if previous != nil {
				previous()
			}
			if t.h.stage(p) == value {
				run()
			}
		}
	}
	trigger("Welcome to your next trial. Here, there is one simple goal...", hodStagePassphrase, func() {
		t.transition(p, hodStageTrial2, hodTowerJanusNPC, hodTVPhrase,
			func([]definition.DialogueStep) []definition.DialogueStep {
				line := func(text string) definition.DialogueStep {
					return definition.DialogueStep{Type: "line", Speaker: "Forebearer Janus",
						HasSpeaker: true, Text: text, HasText: true}
				}
				return []definition.DialogueStep{line("Survive."), line("Speak to me when you are ready to start.")}
			})
	})
	trigger("Then let the trial commence.", hodStageTrial2, func() { t.startWaves(p) })
	if strings.HasPrefix(text, "Welcome to your third trial.") {
		trigger(text, hodStageSurvived, func() {
			t.transition(p, hodStageTrial3, hodTowerJanusNPC, hodTVThird,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					for _, step := range steps {
						if step.Type != "choice" {
							continue
						}
						for _, option := range step.Options {
							if option.Text == "Yes." && len(option.Steps) > 2 {
								return option.Steps[2:]
							}
						}
					}
					return nil
				})
		})
	}
	trigger("Ready yourselves! May the best warrior win!", hodStageTraitor, func() { t.startDuel(p) })
	if strings.HasPrefix(text, "You and your companion will fit in nicely here.") {
		trigger(text, hodStageYielded, func() { t.leave(p) })
	}
}

func (t *hodTower) handleAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if event.StepID == "hod-tower-box" {
		event.Handled = true
		items, _ := p.GetAttribute("the-heart-of-darkness:tower-box").([]int)
		if len(items) > 0 {
			event.Box = &game.NpcDialogueBox{Items: items}
		} else {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
		return
	}
	if t.active(p) == nil {
		return
	}
	switch event.StepID {
	case "hod-phrase":
		event.Handled, event.End = true, true
		words := strings.Fields(event.Text)
		data := t.state(p)
		correct := len(words) == 3
		for i := 0; correct && i < 3; i++ {
			correct = words[i] == hodTowerWords[i][data.phrase[i]]
		}
		if !correct {
			t.change(p, func(s *hodTowerState) {
				if s.attempts < 7 {
					s.attempts++
				}
			})
			t.h.playSelect(p, hodTowerJanusNPC, hodTVPhrase, nil,
				func([]definition.DialogueStep) []definition.DialogueStep {
					return []definition.DialogueStep{
						{PlayerText: strings.Join(words, " ") + ".", HasPlayer: true},
						{Type: "line", Speaker: "Forebearer Janus", HasSpeaker: true,
							Text: "No, that's not quite right.", HasText: true},
					}
				})
		} else {
			t.h.advance(p, hodStagePassphrase)
			t.h.playSelect(p, hodTowerJanusNPC, hodTVPhrase, nil,
				func([]definition.DialogueStep) []definition.DialogueStep {
					steps := t.h.variantSteps(hodTVPhrase)
					if list, index, ok := hodLocate(steps, "QtU6YH"); ok {
						return list[index].Steps
					}
					return nil
				})
		}
	case "7ZcbBM", "38TuFO":
		event.Handled = true
		cast, data := t.active(p), t.state(p)
		var npc *game.NPC
		if data.accused >= 0 && data.accused < len(cast.acolytes) {
			npc = cast.acolytes[data.accused]
		}
		if cast.janus != nil {
			cast.janus.PerformAnimation(9144, 0)
		}
		if npc != nil {
			npc.PerformGraphic(131, 0, 0)
		}
		if data.accused == data.traitor {
			t.h.advance(p, hodStageTraitor)
			t.h.scenes.Later(cast.scene, 2, func() {
				t.h.scenes.RemoveActor(cast.scene, npc)
			})
		} else {
			t.change(p, func(s *hodTowerState) {
				s.failed3 = 1
				if s.failures < 3 {
					s.failures++
				}
				s.traitor = p81RandInt(4)
			})
		}
	}
}

func (t *hodTower) choose(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		t.h.stage(event.Player) != hodStageTrial3 {
		return false
	}
	index := -1
	for i, id := range hodTowerAcolytes {
		if event.NpcID == id {
			index = i
		}
	}
	if index < 0 {
		return false
	}
	p := event.Player
	event.Handled = true
	t.change(p, func(s *hodTowerState) { s.accused = index })
	t.h.playSelect(p, hodTowerJanusNPC, hodTVChoose, nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return hodReplaceMemberName(steps, hodTowerNames[index])
		})
	return true
}

func hodReplaceMemberName(steps []definition.DialogueStep, name string) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		step.Text = strings.ReplaceAll(step.Text, "[member's name]", name)
		step.PlayerText = strings.ReplaceAll(step.PlayerText, "[member's name]", name)
		step.NPCText = strings.ReplaceAll(step.NPCText, "[member's name]", name)
		step.Steps = hodReplaceMemberName(step.Steps, name)
		options := make([]definition.DialogueOptionStep, len(step.Options))
		for j, option := range step.Options {
			option.Text = strings.ReplaceAll(option.Text, "[member's name]", name)
			option.Steps = hodReplaceMemberName(option.Steps, name)
			options[j] = option
		}
		step.Options = options
		out[i] = step
	}
	return out
}

func (t *hodTower) wave(p *game.Player, index int) {
	cast := t.active(p)
	if cast == nil || t.h.stage(p) != hodStageTrial2 {
		return
	}
	cast.wave = index
	cast.pending = nil
	cast.fighters = map[*game.NPC]bool{}
	if index == 4 {
		t.h.advance(p, hodStageSurvived)
		if cast.itzla != nil && cast.itzla.GetCombat() != nil {
			cast.itzla.GetCombat().Reset()
		}
		t.h.play(p, hodTowerJanusNPC, hodTVSecondDone, nil)
		return
	}
	ids := [4][4]int{
		{13773, 13774, 13773, 13774}, {13774, 13776, 13773, 13775},
		{13777, 13776, 13773, 13778}, {13775, 13778, 13777, 13776},
	}[index]
	origins := [4][4][2]int{
		{{1639, 3226}, {1640, 3227}, {1641, 3227}, {1642, 3226}},
		{{1645, 3223}, {1646, 3222}, {1646, 3221}, {1645, 3220}},
		{{1642, 3217}, {1641, 3216}, {1640, 3216}, {1639, 3217}},
		{{1637, 3217}, {1636, 3218}, {1636, 3225}, {1637, 3226}},
	}[index]
	if cast.janus != nil {
		cast.janus.ForceChat([]string{"Brawlers attack!",
			"Don't go so easy on them this time, brawlers!",
			"Conjurers, aid your brawlers!", "Brawlers attack!"}[index])
	}
	for i, id := range ids {
		var target any = p
		if i%2 != 0 {
			target = cast.itzla
		}
		cast.pending = append(cast.pending, hodTowerPending{id: id, target: target,
			x: origins[i][0], y: origins[i][1]})
	}
	delay := 6
	if index == 0 {
		delay = 3
	}
	t.h.scenes.Later(cast.scene, delay, func() {
		if t.active(p) != cast {
			return
		}
		count := 2
		if index == 3 {
			count = 4
		}
		for i := 0; i < count; i++ {
			t.reinforce(p, cast)
		}
	})
}

func (t *hodTower) reinforce(p *game.Player, cast *hodTowerScene) {
	if len(cast.pending) == 0 {
		return
	}
	next := cast.pending[0]
	cast.pending = cast.pending[1:]
	npc := t.h.scenes.Actor(cast.scene, next.id, hodTile(next.x, next.y, 2), nil)
	if npc == nil {
		return
	}
	cast.fighters[npc] = true
	if npc.GetCombat() != nil {
		switch target := next.target.(type) {
		case *game.Player:
			npc.GetCombat().Attack(&target.Mobile)
		case *game.NPC:
			if target != nil {
				npc.GetCombat().Attack(&target.Mobile)
				if cast.itzla != nil && cast.itzla.GetCombat() != nil {
					cast.itzla.GetCombat().Attack(&npc.Mobile)
				}
			}
		}
	}
}

func (t *hodTower) startWaves(p *game.Player) {
	cast := t.active(p)
	if cast == nil || cast.wave >= 0 {
		return
	}
	cast.companion = true
	t.change(p, func(s *hodTowerState) { s.failed2 = 0 })
	t.wave(p, 0)
}

func (t *hodTower) medical(event *plugins.ObjectInteractionEvent, amount int) bool {
	cast := t.active(event.Player)
	if cast == nil || t.h.stage(event.Player) != hodStageTrial2 ||
		event.ObjectID != hodTowerMedicalBoxLoc {
		return false
	}
	p := event.Player
	event.Handled = true
	loc := event.Location
	if event.Object != nil {
		loc = event.Object.Location()
	}
	key := strconv.Itoa(loc.X) + "," + strconv.Itoa(loc.Y)
	remaining, seen := cast.bandages[key]
	if !seen {
		remaining = 5
	}
	switch {
	case remaining == 0:
		t.box(p, "The box is empty.", nil)
	case p81FreeSlots(p) < 1:
		p.SendMessage("You need some free inventory space.")
	default:
		take := min(remaining, p81FreeSlots(p), amount)
		if take <= 0 {
			return true
		}
		p81Give(p, hodTowerBandageItem, take)
		cast.bandages[key] = remaining - take
		t.box(p, "You take some bandages from the box.", []int{hodTowerBandageItem})
	}
	return true
}

func (t *hodTower) medicalMany(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || t.active(event.Player) == nil ||
		t.h.stage(event.Player) != hodStageTrial2 || event.ObjectID != hodTowerMedicalBoxLoc {
		return false
	}
	event.Handled = true
	p := event.Player
	p.SetEnteredAmountAction(&game.EnteredAmountAction{Execute: func(amount int) {
		t.medical(event, amount)
	}})
	if sender := p81SenderOf(p); sender != nil {
		sender.SendClientScript(108, game.ClientScriptString("How many bandages would you like?"))
	}
	return true
}

func (t *hodTower) healPlayer(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != hodTowerBandageItem ||
		(event.Option != "" && !strings.EqualFold(event.Option, "Heal")) ||
		t.active(event.Player) == nil || !p81Has(event.Player, hodTowerBandageItem, 1) {
		return false
	}
	stage := t.h.stage(event.Player)
	if stage != hodStageTrial2 && stage != hodStageSurvived {
		return false
	}
	event.Handled = true
	p := event.Player
	p81Delete(p, hodTowerBandageItem, 1)
	p.Skills().IncreaseCurrentLevel(game.SkillHitpoints, 12, p.Skills().MaxLevel(game.SkillHitpoints))
	return true
}

func (t *hodTower) bandage(event *plugins.PluginItemOnNpcEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != hodTowerBandageItem {
		return false
	}
	cast := t.active(event.Player)
	if cast == nil || cast.itzla == nil || event.Target != cast.itzla ||
		!p81Has(event.Player, hodTowerBandageItem, 1) {
		return false
	}
	event.Handled = true
	p81Delete(event.Player, hodTowerBandageItem, 1)
	// No NPC heal seam in Go; the transform back to the
	// fighter form is the visible half.
	cast.itzla.SetNpcTransformationID(hodTowerItzlaFighter)
	return true
}

func (t *hodTower) beforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	for p, cast := range t.scenes {
		if t.active(p) != cast {
			continue
		}
		isFighter := cast.fighters[event.NPC]
		isCompanion := cast.companion && event.NPC == cast.itzla
		isDuel := event.NPC == cast.duel
		if !isFighter && !isCompanion && !isDuel {
			continue
		}
		event.PreventDeath = true
		if cast.defeated[event.NPC] {
			return
		}
		cast.defeated[event.NPC] = true
		if event.NPC.GetCombat() != nil {
			event.NPC.GetCombat().Reset()
		}
		switch {
		case isFighter:
			delete(cast.fighters, event.NPC)
			event.NPC.PerformAnimation(11558, 0)
			npc := event.NPC
			t.h.scenes.Later(cast.scene, 2, func() {
				t.h.scenes.RemoveActor(cast.scene, npc)
			})
			if len(cast.pending) > 0 {
				t.reinforce(p, cast)
			} else if len(cast.fighters) == 0 {
				t.wave(p, cast.wave+1)
			}
		case isCompanion:
			t.change(p, func(s *hodTowerState) { s.failed2 = 1 })
			p.SendMessage("Itzla is knocked out, causing you to fail the trial.")
			t.leave(p)
		default: // the duel
			if p.GetCombat() != nil {
				p.GetCombat().Reset()
			}
			event.NPC.ForceChat("I yield!")
			event.NPC.PerformAnimation(11558, 0)
			event.NPC.SetNpcTransformationID(hodTowerItzlaDown)
			t.h.advance(p, hodStageYielded)
			t.h.scenes.Later(cast.scene, 2, func() {
				t.h.play(p, hodTowerJanusNPC, hodTVYielded, nil)
			})
		}
		return
	}
}

func (t *hodTower) startDuel(p *game.Player) {
	cast := t.active(p)
	if cast == nil || cast.duel != nil {
		return
	}
	t.h.advance(p, hodStageTrial4)
	t.h.scenes.RemoveActor(cast.scene, cast.itzla)
	cast.duel = t.h.scenes.Actor(cast.scene, hodTowerItzlaOpponent, hodTile(1642, 3222, 2), hodFace(1640, 3222))
	if cast.duel != nil && cast.duel.GetCombat() != nil {
		cast.duel.GetCombat().Attack(&p.Mobile)
	}
}

// Itzla protects against the player's special attack.
func (t *hodTower) protectSpecial(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	p := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if p == nil || target == nil {
		return
	}
	cast := t.active(p)
	if cast == nil || cast.duel != target {
		return
	}
	// No special-activated read on the event; protect
	// only when the player's special bar is draining is
	// unknowable here, so this stays a named seam: the
	// damage stands.
	_ = event
}

func (t *hodTower) leave(p *game.Player) {
	delete(t.locks, p)
	delete(t.scenes, p)
	t.h.scenes.End(p, false)
	p81Move(p, hodTowerLobby)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
}

func (t *hodTower) stairs(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !hodTowerExitStairs[event.ObjectID] {
		return false
	}
	p := event.Player
	event.Handled = true
	if t.active(p) == nil {
		t.h.stopFollowing(p)
		p81Move(p, hodTowerLobby)
		return true
	}
	t.leave(p)
	return true
}

func (t *hodTower) logout(p *game.Player) {
	delete(t.locks, p)
	delete(t.scenes, p)
	loc := p.Location()
	if loc.X >= 1632 && loc.X <= 1649 && loc.Y >= 3214 && loc.Y <= 3229 && loc.Z > 0 {
		p81Move(p, hodTowerLobby)
	}
}

func (t *hodTower) register() {
	api := t.h.api
	api.PersistAttribute(hodTowerStateAttr)
	names := []string{"Forebearer Janus", "Prince Itzla Arkan", "Emissary Ascended"}
	names = append(names, hodTowerNames...)
	api.OnNpcsInteraction(names, map[string]plugins.NpcInteractionHandler{
		"Talk-to":    t.talk,
		"Pickpocket": t.pickpocket,
		"Choose":     t.choose,
		"Heal": func(event *plugins.NpcInteractionEvent) bool {
			// Bandaging Itzla by option: same as item-on-npc.
			if event == nil || event.Player == nil {
				return false
			}
			return t.bandage(&plugins.PluginItemOnNpcEvent{
				Player: event.Player, Target: event.NPC, ItemID: hodTowerBandageItem,
			})
		},
	})
	api.OnObjectInteractionNamed("Medical box", map[string]plugins.ObjectInteractionHandler{
		"Take-from": func(event *plugins.ObjectInteractionEvent) bool { return t.medical(event, 1) },
		"Take-many": t.medicalMany,
	})
	api.OnObjectInteractionNamed("Staircase", map[string]plugins.ObjectInteractionHandler{
		"Exit": t.stairs, "Quick-exit": t.stairs,
	})
	api.OnCustomEvent("door:toggle", func(payload any) {
		if event, ok := payload.(*doors.DoorToggleEvent); ok && event != nil {
			objectEvent := &plugins.ObjectInteractionEvent{
				Player: event.Player, Object: event.Object, ObjectID: event.ObjectID,
				Location: event.Location,
			}
			if t.gate(objectEvent) {
				event.Handled = true
			}
		}
	})
	api.OnItemOnObject(t.unlockGate, nil)
	api.OnItemOnNpc(func(event *plugins.PluginItemOnNpcEvent) { t.bandage(event) }, nil)
	api.OnItemAction(func(event *plugins.PluginItemActionEvent) {
		if t.read(event) || t.healPlayer(event) {
			event.Handled = true
		}
	})
	api.OnNpcBeforeDeath(t.beforeDeath)
	api.OnCombatHitDamage(t.protectSpecial)
}
