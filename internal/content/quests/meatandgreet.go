package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Meat and Greet (members), ported from
// MeatAndGreet.Quest.js (1,164 lines). Behaviour follows
// the complete quest in RSProx recording 1695 (revision
// 226, ticks 7980-8789); the words come from the "Meat
// and Greet" transcript page.
//
// Stages (varbit 11182 "mag", varp 4399), as captured:
// 0 not started, 2 started, 4 chasing the deliveries, 6
// both deliveries sorted, 8 working out the recipe, 10 a
// connoisseur loved it, 12 off to Lelia, 14 two kebabs
// for Lelia, 16 Lelia ate one, 18 ready for the advert,
// 20 the minotaur turned on the player, 22 minotaur
// dead, 24 Lelia sent the player back to Emelio, 26
// complete. The sibling varbits on varp 4399 carry the
// deliveries (mag_spice 11183, mag_meat 11184: 1 asked
// .. 4 sent), the recipe (mag_portions_* 11185-11188,
// 1-4 portions, 0 before the first "I think so.") and
// mag_testing_kebab 11189; they pack into the persisted
// "meat-and-greet:vars" attribute at their varp bit
// positions.
//
// Saves from the old 0-7 stage model are mapped onto the
// captured values once at bootstrap.
//
// Requirement: Children of the Sun (the start hook
// refuses otherwise).
//
// Rewards per the capture: 1 Quest point, 8,000 Cooking
// XP and access to Emelio's Kebab Shop (scroll icon: test
// kebab).
//
// Gaps (approximated, named):
//   - The den/arena scenes run through QuestScenes
//     private areas at the source coordinates, as
//     upstream's PrivateArea subclass does; scene loc
//     opFlags go through the factory's Loc.
//   - The minotaur combat method's state lives on the
//     method value the provider builds per NPC (upstream
//     keeps it on the NPC); the provider is non-singleton
//     as upstream registers it.

const (
	magPage      = "Meat and Greet"
	magStartHook = "quest:meat-and-greet:start"
	magVarp      = 4399
	magVarbit    = 11182

	magStageStarted      = 2
	magStageDeliveries   = 4
	magStageIngredients  = 6
	magStageRecipe       = 8
	magStageTested       = 10
	magStageMarketing    = 12
	magStageKebabs       = 14
	magStageLeliaAte     = 16
	magStageAdvert       = 18
	magStageFight        = 20
	magStageMinotaurDead = 22
	magStageTold         = 24
	magStageComplete     = 26

	magEmelioNPC        = 13804
	magSpiceMerchantNPC = 13337
	magAlbaNPC          = 13807
	magLeliaNPC         = 13806
	magAnnouncerNPC     = 13811 // gameval mag_announcer
	magDireWolfAlphaNPC = 13812
	magDireWolfNPC      = 13813 // gameval mag_direwolf_minion
	magCutsceneMinoNPC  = 13814 // MINOTAUR_6, mag_minotaur_cutscene
	magMinotaurNPC      = 13815 // MINOTAUR_7, mag_minotaur

	magTestKebab  = 29898 // the connoisseurs'
	magLeliaKebab = 29899 // Lelia's and the advert's

	magVarsAttr         = "meat-and-greet:vars"
	magStageVersionAttr = "meat-and-greet:stage-version"
	magFailedTestAttr   = "meat-and-greet:failed-test"
	magOldBitsAttr      = "quest.meat_and_greet.bits"
	magOldRecipeAttr    = "quest.meat_and_greet.recipe"
	magStageVersion     = 1

	// The spice box keypad (interface 888, clientscript
	// 7374) and its code, as captured.
	magKeypadInterface = 888
	magKeypadScript    = 7374
	magSpiceBoxCode    = 2546
	magKeypadClose     = 2147483647
	magUnlockSound     = 2419

	magCrawlAnimation = 11580
	magArenaTrackID   = 782 // "Are You Not Entertained?"
	magEatAnimation   = 829

	// Captured minotaur attacks: melee 11584, the "Moo!"
	// magic 11585 (gfx 2950, impact 2951 or splash 85 two
	// ticks later) every fourth swing, and the "Moooooo!"
	// shouts (11586, a camera shake) at 50% and 25%
	// hitpoints that make its attacks a tick faster.
	magMinoMelee      = 11584
	magMinoMagic      = 11585
	magMinoShout      = 11586
	magMinoCast       = 2950
	magMinoImpact     = 2951
	magMinoSplash     = 85
	magMinoCastSound  = 8035
	magMinoSpeed      = 5
	magMinoShoutSpeed = 3
	magMinoMagicEvery = 4

	magUnlockedStep    = "wKaVhu"
	magTasteStep       = "Zu920h"
	magKebabsMessage   = "NUZMwQ"
	magKebabsAction    = "_LMMpb"
	magLeliaEatsStep   = "rFr1Qu"
	magAdvertStep      = "8544ms"
	magAdvertEatStep   = "SnagHV"
	magStartLine       = "Okay, I guess I can go see where they've got to."
	magSpiceLookLine   = "Sure thing!"
	magSpiceSentLine   = "Kuani! You did it! I'll have these sent over to Emelio right away. Thanks for the help."
	magAlbaTaskLine    = "Okay, I'll head over there and deal with this wolf."
	magAlbaSentLine    = "Kuani! Thank you so much for the help, iknami. While you were gone, I was able to get Emelio's order finished. It's on the way to him now."
	magRecipeTaskLine  = "Head on out there and have a chat with them to see if you can work out the perfect ratio of meat, salad, spice and sauce."
	magMarketingLine   = "You must visit Lelia at the Colosseum at once. Take her a sample of our fine kebabs, and she will beg us to let her help sell them to the people of Varlamore!"
	magAdvertLine      = "Yup. Next contest starts soon and we don't have another slot for weeks."
	magFightLine       = "Oh boy..."
	magToldLine        = "Now, I need to get things ready for the next slot. Why don't you go and tell Emelio about the good impression his kebabs made."
	magDoneLine        = "Right..."
	magConnoisseurName = "[Lucas/Renata/Vincens]"
)

// Sibling varbits of varp 4399: name -> {varbit, first
// bit, width}.
var magVars = map[string][3]int{
	"spice":         {11183, 7, 4},
	"meat":          {11184, 11, 4},
	"meatPortions":  {11185, 15, 3},
	"saladPortions": {11186, 18, 3},
	"spicePortions": {11187, 21, 3},
	"saucePortions": {11188, 24, 3},
	"testing":       {11189, 27, 1},
}

var (
	magIngredients   = []string{"meat", "salad", "spice", "sauce"}
	magRecipe        = map[string]int{"meat": 4, "salad": 2, "spice": 1, "sauce": 3}
	magWords         = []string{"", "one", "two", "three", "four"}
	magConnoisseurs  = map[int]string{13808: "Lucas", 13809: "Renata", 13810: "Vincens"}
	magBoxSteps      = map[string]bool{"gRONbi": true, "6xwjpY": true}
	magTestKebabStep = map[string]bool{"7WnuHP": true, "CNNvQb": true}
	magTestKebabMsg  = map[string]bool{"sw-3DW": true, "92XhYq": true}
	magRestockMsg    = map[string]bool{"SWQ5Sk": true, "O43OKz": true}
	magSceneSpeakers = map[string]int{
		"Colosseum Announcer": magAnnouncerNPC,
		"Minotaur":            magCutsceneMinoNPC,
	}
	magPortionsRe = regexp.MustCompile(`\[number\] portion\[s\]`)
)

var (
	magDenBounds   = SceneBounds{MinX: 1464, MaxX: 1495, MinY: 9488, MaxY: 9519, Z: 1}
	magArenaBounds = SceneBounds{MinX: 1806, MaxX: 1842, MinY: 3088, MaxY: 3128, Z: 0}
	magDenEntry    = game.Location{X: 1486, Y: 9502, Z: 1}
	magDenExitTile = game.Location{X: 1499, Y: 3130, Z: 0}
	magLobbyTile   = game.Location{X: 1820, Y: 9484, Z: 0}
)

type magScene struct {
	name       string
	scene      *Scene
	alpha      *game.NPC
	pack       *game.NPC
	packCalled bool
	alphaDown  bool
	exit       *game.GameObject
	cutscene   *game.NPC
	minotaur   *game.NPC
	thresholds []float64
}

type meatAndGreet struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	scenes *QuestScenes
	scene  map[*game.Player]*magScene
	owner  map[*game.NPC]*game.Player
	method map[*game.NPC]*magMinotaurCombat
}

func (m *meatAndGreet) packed(p *game.Player) int { return p81Attr(p, magVarsAttr) }

func (m *meatAndGreet) sub(p *game.Player, name string) int {
	v := magVars[name]
	return (m.packed(p) >> v[1]) & ((1 << v[2]) - 1)
}

func (m *meatAndGreet) setSub(p *game.Player, name string, value int) {
	v := magVars[name]
	mask := ((1 << v[2]) - 1) << v[1]
	p.SetAttribute(magVarsAttr, (m.packed(p)&^mask)|((value<<v[1])&mask))
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(v[0], value)
	}
}

func (m *meatAndGreet) stage(p *game.Player) int { return m.quest.GetStage(p) }

func (m *meatAndGreet) advance(p *game.Player, value int) {
	if m.stage(p) < value {
		m.quest.SetStage(p, value)
	}
}

func magHeldCount(p *game.Player, itemID int) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(itemID)
}

func (m *meatAndGreet) questComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	m.api.EmitCustomEvent("quest:is-complete", request)
	return request.Complete
}

func (m *meatAndGreet) portions(p *game.Player) map[string]int {
	out := map[string]int{}
	for _, name := range magIngredients {
		out[name] = m.sub(p, name+"Portions")
	}
	return out
}

func (m *meatAndGreet) recipeCorrect(p *game.Player) bool {
	current := m.portions(p)
	for _, name := range magIngredients {
		if current[name] != magRecipe[name] {
			return false
		}
	}
	return true
}

func magAmount(count int) string {
	suffix := "s"
	if count == 1 {
		suffix = ""
	}
	word := ""
	if count >= 0 && count < len(magWords) {
		word = magWords[count]
	}
	return word + " portion" + suffix
}

// fillPortions fills the transcript's "[number]
// portion[s]" blanks, in meat/salad/spice/sauce order,
// in words.
func (m *meatAndGreet) fillPortions(p *game.Player, text string) string {
	current := m.portions(p)
	index := 0
	return magPortionsRe.ReplaceAllStringFunc(text, func(string) string {
		count := 1
		if index < len(magIngredients) && current[magIngredients[index]] != 0 {
			count = current[magIngredients[index]]
		}
		index++
		return magAmount(count)
	})
}

// deliveriesSorted: both deliveries sent moves the quest
// on, whichever finished last.
func (m *meatAndGreet) deliveriesSorted(p *game.Player) {
	if m.sub(p, "spice") == 4 && m.sub(p, "meat") == 4 {
		m.advance(p, magStageIngredients)
	}
}

func (m *meatAndGreet) later(key any, ticks int, fn func()) {
	m.scenes.Later(key, ticks, fn)
}

func (m *meatAndGreet) variantSteps(variant string) []definition.DialogueStep {
	if record := m.rt.transcriptRecord(magPage); record != nil {
		return record.Variants[variant]
	}
	return nil
}

// magLocate finds a step id anywhere in a variant: the
// step list holding it and its index there.
func magLocate(steps []definition.DialogueStep, id string) ([]definition.DialogueStep, int, bool) {
	for i, step := range steps {
		if step.ID == id {
			return steps, i, true
		}
		if list, index, ok := magLocate(step.Steps, id); ok {
			return list, index, true
		}
		for _, option := range step.Options {
			if list, index, ok := magLocate(option.Steps, id); ok {
				return list, index, true
			}
		}
	}
	return nil, 0, false
}

// ---- variants ----

func (m *meatAndGreet) selectEmelio(p *game.Player) (string, string) {
	current := m.stage(p)
	switch {
	case current == 0:
		return "", "starting-out-talking-to-emelio"
	case current <= magStageDeliveries:
		if m.sub(p, "spice") == 4 {
			return "", "searching-for-spices-talking-to-emelio-after-unlocking-the-box-before-taking-care-of-the-buffalo-meat"
		}
		if m.sub(p, "meat") == 4 {
			return "", "browsing-for-buffalo-meat-talking-to-emelio-after-taking-care-of-the-buffalo-meat-before-unlocking-the-spice-box"
		}
		return "", "starting-out-talking-to-emelio-again"
	case current == magStageIngredients:
		return "", "making-the-ultimate-kebab-talking-to-emelio"
	case current == magStageRecipe:
		if m.sub(p, "testing") == 1 {
			return "", "making-the-ultimate-kebab-talking-to-emilio-before-getting-a-connoisseur-to-taste-test-the-current-test-kebab"
		}
		if p.GetAttribute(magFailedTestAttr) == true {
			return "", "making-the-ultimate-kebab-talking-to-emelio-after-a-failed-taste-test"
		}
		return "", "making-the-ultimate-kebab-talking-to-emelio-again"
	case current == magStageTested:
		return "", "making-the-ultimate-kebab-talking-to-emelio-after-a-successful-taste-test"
	case current == magStageMarketing:
		return "", "making-the-ultimate-kebab-talking-to-emelio-again-after-a-successful-taste-test"
	case current == magStageKebabs:
		return "", "making-the-ultimate-kebab-talking-to-emelio-after-receiving-the-two-test-kebabs"
	case current < magStageFight:
		// Quest Helper's getAnotherKebabFromEmelio leg
		// applies once Lelia has eaten one.
		if magHeldCount(p, magLeliaKebab) == 0 {
			return "", "making-the-ultimate-kebab-talking-to-emelio-after-receiving-the-two-test-kebabs"
		}
		return "", "guerilla-marketing-talking-to-emilio-after-giving-leila-a-test-kebab"
	case current == magStageFight:
		return "", "guerilla-marketing-talking-to-emilio-after-leaving-the-fortis-colosseum-but-before-killing-the-minotaur"
	case current < magStageComplete:
		return "", "wrapping-up"
	default:
		return "Emelio", "standard-dialogue-after-meat-and-greet"
	}
}

func (m *meatAndGreet) selectSpiceMerchant(p *game.Player) string {
	if m.stage(p) != magStageDeliveries {
		return ""
	}
	spice := m.sub(p, "spice")
	// The unlock scene's final line sends the delivery;
	// resume it if interrupted.
	switch {
	case spice == 3:
		return "searching-for-spices-unlocking-the-box"
	case spice >= 4:
		return "searching-for-spices-talking-to-the-spice-merchant-after-unlocking-the-box"
	case spice == 2:
		return "searching-for-spices-talking-to-the-spice-merchant-again"
	default:
		return "searching-for-spices"
	}
}

func (m *meatAndGreet) selectAlba(p *game.Player) (string, string) {
	current := m.stage(p)
	if current > magStageDeliveries || (current == magStageDeliveries && m.sub(p, "meat") == 4) {
		return "Alba", "after-meat-and-greet"
	}
	if current != magStageDeliveries {
		return "Alba", "before-meat-and-greet"
	}
	switch m.sub(p, "meat") {
	case 3:
		return "", "browsing-for-buffalo-meat-talking-to-alba-after-killing-the-dire-wolf-alpha"
	case 2:
		return "", "browsing-for-buffalo-meat-talking-to-alba-talking-to-alba-again"
	default:
		return "", "browsing-for-buffalo-meat-talking-to-alba"
	}
}

func (m *meatAndGreet) selectConnoisseur(p *game.Player, name string) string {
	current := m.stage(p)
	suffix := strings.ToLower(name)
	switch {
	case current >= magStageTested:
		return "making-the-ultimate-kebab-talking-to-" + suffix + "-after-a-successful-taste-test"
	case current == magStageRecipe:
		if magHeldCount(p, magTestKebab) > 0 {
			return "making-the-ultimate-kebab-getting-the-connoisseurs-to-taste-test-the-current-test-kebab"
		}
		return "making-the-ultimate-kebab-talking-to-" + suffix
	case current == magStageIngredients:
		return "making-the-ultimate-kebab-talking-to-" + suffix + "-before-emelio"
	default:
		return ""
	}
}

func (m *meatAndGreet) selectLelia(p *game.Player) string {
	switch m.stage(p) {
	case magStageKebabs:
		return "guerilla-marketing"
	case magStageLeliaAte, magStageAdvert:
		return "guerilla-marketing-talking-to-leila-after-being-told-to-market-the-kebab"
	case magStageFight:
		return "guerilla-marketing-talking-to-lelia-after-leaving-the-fortis-colosseum-but-before-killing-the-minotaur"
	case magStageMinotaurDead:
		return "guerilla-marketing-talking-to-lelia-after-killing-the-minotaur"
	case magStageTold:
		return "guerilla-marketing-talking-to-lelia-again-after-killing-the-minotaur"
	default:
		return ""
	}
}

// selectVariant returns (page, variant); page "" is the
// quest page.
func (m *meatAndGreet) selectVariant(p *game.Player, npcID int) (string, string) {
	switch npcID {
	case magEmelioNPC:
		return m.selectEmelio(p)
	case magSpiceMerchantNPC:
		return "", m.selectSpiceMerchant(p)
	case magAlbaNPC:
		return m.selectAlba(p)
	case magLeliaNPC:
		return "", m.selectLelia(p)
	}
	if name, ok := magConnoisseurs[npcID]; ok {
		return "", m.selectConnoisseur(p, name)
	}
	return "", ""
}

func (m *meatAndGreet) dialogueVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	page, variant := m.selectVariant(ctx.Player, ctx.NpcID)
	if variant == "" {
		return nil
	}
	if page != "" {
		return plugins.DialogueVariantOnPage(page, variant)
	}
	return plugins.DialogueVariant(variant)
}

// shapeVariant repairs the variants whose Wiki "above"
// jumps the transcript cannot follow, and builds Emelio's
// recipe menus with the current portions, as captured.
func (m *meatAndGreet) shapeVariant(p *game.Player, variant string, steps []definition.DialogueStep) []definition.DialogueStep {
	switch variant {
	case "guerilla-marketing":
		if len(steps) == 0 {
			return steps
		}
		return append(append([]definition.DialogueStep{}, steps[:len(steps)-1]...),
			magReadyCheck(steps[len(steps)-1]))
	case "making-the-ultimate-kebab-talking-to-emelio-again":
		return m.recipeOpening(p, steps)
	case "making-the-ultimate-kebab-talking-to-emelio-after-a-failed-taste-test":
		if len(steps) < 3 {
			return steps
		}
		out := append([]definition.DialogueStep{}, steps[:2]...)
		summary := steps[2]
		summary.Text = m.fillPortions(p, summary.Text)
		out = append(out, summary)
		return append(out, m.recipeMenu(p)...)
	case "making-the-ultimate-kebab-talking-to-emelio-again-after-a-successful-taste-test":
		full := m.variantSteps("making-the-ultimate-kebab-talking-to-emelio-after-a-successful-taste-test")
		for i, step := range full {
			if step.Text == magMarketingLine {
				return full[i:]
			}
		}
		return steps
	case "guerilla-marketing-talking-to-leila-after-being-told-to-market-the-kebab":
		if len(steps) == 0 {
			return steps
		}
		conditions := []definition.DialogueStep{}
		for _, step := range m.variantSteps("guerilla-marketing") {
			if step.Type == "condition" {
				conditions = append(conditions, step)
			}
		}
		if len(conditions) == 0 {
			return steps
		}
		out := []definition.DialogueStep{steps[0]}
		out = append(out, conditions[:len(conditions)-1]...)
		return append(out, magReadyCheck(conditions[len(conditions)-1]))
	case "guerilla-marketing-talking-to-lelia-after-leaving-the-fortis-colosseum-but-before-killing-the-minotaur":
		if len(steps) == 0 {
			return steps
		}
		out := append([]definition.DialogueStep{}, steps[:len(steps)-1]...)
		return append(out, definition.DialogueStep{
			Type: "choice",
			Options: []definition.DialogueOptionStep{
				{Text: "I think so.", Steps: []definition.DialogueStep{
					{PlayerText: "I think so.", HasPlayer: true},
					{Type: "action", ID: "mag:fight-again"},
				}},
				{Text: "I need to prepare first.", Steps: []definition.DialogueStep{
					{PlayerText: "I need to prepare first.", HasPlayer: true},
					{Type: "line", Speaker: "Lelia", HasSpeaker: true, Text: "Well make it quick.", HasText: true},
				}},
			},
		})
	}
	return steps
}

// magReadyCheck: Lelia's "ready?" menu, as captured:
// "I think so." beside "I need to prepare first." (split
// apart in the export).
func magReadyCheck(condition definition.DialogueStep) definition.DialogueStep {
	if len(condition.Steps) < 3 {
		return condition
	}
	ready, prepare := condition.Steps[0], condition.Steps[2]
	if ready.Type != "choice" || prepare.Type != "choice" {
		return condition
	}
	ready.Options = append(append([]definition.DialogueOptionStep{}, ready.Options...), prepare.Options...)
	condition.Steps = []definition.DialogueStep{ready}
	return condition
}

func (m *meatAndGreet) recipeOpening(p *game.Player, steps []definition.DialogueStep) []definition.DialogueStep {
	if len(steps) < 2 || len(steps[1].Options) == 0 {
		return steps
	}
	opening, menu := steps[0], steps[1]
	thinkSo := menu.Options[0]
	firstTime := true
	for _, name := range magIngredients {
		if m.sub(p, name+"Portions") != 0 {
			firstTime = false
		}
	}
	var summary []definition.DialogueStep
	if firstTime {
		summary = []definition.DialogueStep{{Type: "action", ID: "mag:first-recipe"}}
		if len(thinkSo.Steps) > 0 {
			summary = append(summary, thinkSo.Steps[0])
		}
	} else {
		again := m.variantSteps("making-the-ultimate-kebab-talking-to-emelio-again-after-saying-that-the-ingredient-ratios-were-found")
		if len(again) > 0 {
			step := again[0]
			step.Text = m.fillPortions(p, step.Text)
			summary = []definition.DialogueStep{step}
		}
	}
	thinkSo.Steps = append([]definition.DialogueStep{
		{PlayerText: "I think so.", HasPlayer: true},
	}, summary...)
	thinkSo.Steps = append(thinkSo.Steps, definition.DialogueStep{Type: "action", ID: "mag:recipe-menu"})
	menu.Options = append([]definition.DialogueOptionStep{thinkSo}, menu.Options[1:]...)
	return []definition.DialogueStep{opening, menu}
}

// recipeMenu is Emelio's adjust menu: the current
// portions in the option text, as captured.
func (m *meatAndGreet) recipeMenu(p *game.Player) []definition.DialogueStep {
	current := m.portions(p)
	again := m.variantSteps("making-the-ultimate-kebab-talking-to-emelio-again")
	var perfect []definition.DialogueStep
	if len(again) > 1 && len(again[1].Options) > 0 {
		for _, step := range again[1].Options[0].Steps {
			if step.Type != "choice" {
				continue
			}
			for _, option := range step.Options {
				if option.Text == "I think that's perfect!" {
					perfect = option.Steps
				}
			}
		}
	}
	options := []definition.DialogueOptionStep{}
	for _, name := range magIngredients {
		count := current[name]
		if count == 0 {
			count = 1
		}
		options = append(options, definition.DialogueOptionStep{
			Text: "Adjust " + name + " (currently at " + magAmount(count) + ").",
			Steps: []definition.DialogueStep{
				{Type: "action", ID: "mag:adjust:" + name},
			},
		})
	}
	if len(perfect) >= 3 {
		said, summary, happy := perfect[0], perfect[1], perfect[2]
		summary.Text = m.fillPortions(p, summary.Text)
		if len(happy.Options) >= 2 {
			second := happy.Options[1]
			second.Steps = append(append([]definition.DialogueStep{}, second.Steps...),
				definition.DialogueStep{Type: "action", ID: "mag:recipe-menu"})
			happy.Options = []definition.DialogueOptionStep{happy.Options[0], second}
		}
		options = append(options, definition.DialogueOptionStep{
			Text:  "I think that's perfect!",
			Steps: []definition.DialogueStep{said, summary, happy},
		})
	}
	return []definition.DialogueStep{{
		Type: "choice", Prompt: "Select an option", Options: options,
	}}
}

func (m *meatAndGreet) portionMenu(p *game.Player, name string) []definition.DialogueStep {
	current := m.portions(p)[name]
	if current == 0 {
		current = 1
	}
	options := []definition.DialogueOptionStep{}
	for count := 1; count <= 4; count++ {
		word := magWords[count]
		text := strings.ToUpper(word[:1]) + word[1:]
		if count == current {
			text += " (current)"
		}
		text += "."
		reply := "Very well. Anything else?"
		if count == current {
			reply = "That's what we have already. Maybe we should change something else."
		}
		options = append(options, definition.DialogueOptionStep{
			Text: text,
			Steps: []definition.DialogueStep{
				{Type: "action", ID: "mag:set:" + name + ":" + strconv.Itoa(count)},
				{PlayerText: "Let's try " + magAmount(count) + " of " + name + ".", HasPlayer: true},
				{Type: "line", Speaker: "Emelio", HasSpeaker: true, Text: reply, HasText: true},
				{Type: "action", ID: "mag:recipe-menu"},
			},
		})
	}
	options = append(options, definition.DialogueOptionStep{
		Text:  "Cancel.",
		Steps: []definition.DialogueStep{{Type: "action", ID: "mag:recipe-menu"}},
	})
	return []definition.DialogueStep{{
		Type:    "choice",
		Prompt:  "Adjust number of " + name + " portions to:",
		Options: options,
	}}
}

// talkTo plays the quest's own variant, reshaped where
// the Wiki export needs it.
func (m *meatAndGreet) talkTo(npcID int) plugins.NpcInteractionHandler {
	return func(event *plugins.NpcInteractionEvent) bool {
		p := event.Player
		if event.NpcID != npcID || m.scene[p] != nil {
			return false
		}
		page, variant := m.selectVariant(p, npcID)
		if page != "" || variant == "" {
			return false
		}
		event.Handled = true
		m.rt.startTranscriptSelect(p, npcID, magPage, variant, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				return m.shapeVariant(p, variant, steps)
			})
		return true
	}
}

// ---- conditions, lines and actions ----

func (m *meatAndGreet) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID {
		return nil
	}
	p := event.Player
	free := p81FreeSlots(p)
	switch event.StepID {
	case "VVK8P_", "QCbFCI", "G_sGI4":
		return p81Answer(free == 0)
	case "PNqiJZ", "pt89vQ":
		return p81Answer(free > 0)
	case "xP8rLp":
		return p81Answer(magHeldCount(p, magTestKebab) == 0)
	case "yUPGB0":
		return p81Answer(magHeldCount(p, magTestKebab) > 0)
	case "3_tkee", "iIEWvT":
		return p81Answer(free < 2)
	case "r0O40y", "pii5SL":
		return p81Answer(free >= 2)
	case "V-2FC1":
		return p81Answer(magHeldCount(p, magLeliaKebab) == 1)
	case "cL9ltx":
		return p81Answer(magHeldCount(p, magLeliaKebab) == 0)
	case "iOngTK":
		return p81Answer(magHeldCount(p, magLeliaKebab) >= 2)
	case "nfs5Ro":
		if _, ok := magConnoisseurs[event.NpcID]; ok {
			return p81Answer(!m.recipeCorrect(p))
		}
	case "qy1Uj2":
		if _, ok := magConnoisseurs[event.NpcID]; ok {
			return p81Answer(m.recipeCorrect(p))
		}
	case "t1LsOv", "TK2D06", "Nf11kS":
		return p81Answer(magHeldCount(p, magLeliaKebab) == 0)
	case "1Ji6Ve", "6jK71j", "6-kSjK":
		return p81Answer(magHeldCount(p, magLeliaKebab) > 0)
	}
	return nil
}

// handleLine: line events fire as a run of lines is
// queued, so state the capture changes as a line appears
// goes in Before.
func (m *meatAndGreet) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	text := event.Text
	at := func(expected string, action func()) {
		if text == expected {
			previous := event.Before
			event.Before = func() {
				if previous != nil {
					previous()
				}
				action()
			}
		}
	}
	if strings.Contains(text, "[number] portion[s]") {
		event.Text = m.fillPortions(p, text)
	}
	if name, ok := magConnoisseurs[event.NPCID]; ok && event.Step.Speaker == magConnoisseurName {
		id := event.NPCID
		event.SpeakerID = &id
		event.SpeakerName = &name
	}
	if id, ok := magSceneSpeakers[event.Step.Speaker]; ok {
		speaker := event.Step.Speaker
		event.SpeakerID = &id
		event.SpeakerName = &speaker
	}
	current := m.stage(p)
	switch event.NPCID {
	case magEmelioNPC:
		if current == magStageStarted {
			at(magStartLine, func() {
				m.advance(p, magStageDeliveries)
				if m.sub(p, "spice") == 0 {
					m.setSub(p, "spice", 1)
				}
				if m.sub(p, "meat") == 0 {
					m.setSub(p, "meat", 1)
				}
			})
		}
		if current == magStageIngredients {
			at(magRecipeTaskLine, func() { m.advance(p, magStageRecipe) })
		}
		if current == magStageTested {
			at(magMarketingLine, func() { m.advance(p, magStageMarketing) })
		}
		// Stage 22 still owes Lelia's "tell Emelio"
		// conversation (24); only the told stage hands in.
		if current >= magStageTold && current < magStageComplete && text == magDoneLine {
			previous := event.After
			event.After = func() {
				if previous != nil {
					previous()
				}
				m.quest.Complete(p, CompleteOptions{})
			}
		}
	case magSpiceMerchantNPC:
		if m.sub(p, "spice") == 1 {
			at(magSpiceLookLine, func() { m.setSub(p, "spice", 2) })
		}
		if m.sub(p, "spice") == 3 {
			at(magSpiceSentLine, func() {
				m.setSub(p, "spice", 4)
				m.deliveriesSorted(p)
			})
		}
	case magAlbaNPC:
		if m.sub(p, "meat") == 1 {
			at(magAlbaTaskLine, func() { m.setSub(p, "meat", 2) })
		}
		if m.sub(p, "meat") == 3 {
			at(magAlbaSentLine, func() {
				m.setSub(p, "meat", 4)
				m.deliveriesSorted(p)
			})
		}
	case magLeliaNPC:
		if current == magStageLeliaAte {
			at(magAdvertLine, func() { m.advance(p, magStageAdvert) })
		}
		if current == magStageMinotaurDead {
			at(magToldLine, func() { m.advance(p, magStageTold) })
		}
		if current == magStageAdvert && text == magFightLine {
			previous := event.After
			event.After = func() {
				if previous != nil {
					previous()
				}
				m.startFight(p, true)
			}
		}
	}
}

func (m *meatAndGreet) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	id := event.StepID
	if strings.HasPrefix(id, "mag:") {
		event.Handled = true
		switch {
		case id == "mag:first-recipe":
			for _, name := range magIngredients {
				m.setSub(p, name+"Portions", 1)
			}
		case id == "mag:recipe-menu":
			event.Steps = m.recipeMenu(p)
		case strings.HasPrefix(id, "mag:adjust:"):
			event.Steps = m.portionMenu(p, strings.TrimPrefix(id, "mag:adjust:"))
		case strings.HasPrefix(id, "mag:set:"):
			parts := strings.Split(id, ":")
			if len(parts) == 4 {
				count, _ := strconv.Atoi(parts[3])
				m.setSub(p, parts[2]+"Portions", count)
			}
		case id == "mag:fight-again":
			m.startFight(p, false)
		}
		return
	}
	if event.Kind == "message" {
		if magTestKebabMsg[id] {
			event.Box = &game.NpcDialogueBox{Items: []int{magTestKebab}}
		}
		if id == magKebabsMessage || id == magLeliaEatsStep || magRestockMsg[id] {
			event.Box = &game.NpcDialogueBox{Items: []int{magLeliaKebab}}
		}
		if id == magUnlockedStep {
			event.Box = &game.NpcDialogueBox{Statement: true}
		}
	}
	if event.NPCID == magSpiceMerchantNPC && magBoxSteps[id] {
		event.Handled = true
		event.End = true
		// The transcript closes its chatbox as this action
		// ends; the keypad opens after.
		m.later(p, 1, func() { m.openSpiceBox(p) })
		return
	}
	if event.NPCID == magEmelioNPC {
		if magTestKebabMsg[id] {
			if magHeldCount(p, magTestKebab) == 0 {
				p81Give(p, magTestKebab, 1)
			}
			m.setSub(p, "testing", 1)
			p.SetAttribute(magFailedTestAttr, false)
		}
		if magTestKebabStep[id] || id == magKebabsAction {
			event.Handled = true
		}
		if id == magKebabsMessage {
			if give := 2 - magHeldCount(p, magLeliaKebab); give > 0 {
				p81Give(p, magLeliaKebab, give)
			}
			m.advance(p, magStageKebabs)
		}
		if magRestockMsg[id] {
			target := 2
			if m.stage(p) >= magStageLeliaAte {
				target = 1
			}
			if give := target - magHeldCount(p, magLeliaKebab); give > 0 {
				p81Give(p, magLeliaKebab, give)
			}
		}
		return
	}
	if _, ok := magConnoisseurs[event.NPCID]; ok && id == magTasteStep {
		event.Handled = true
		if magHeldCount(p, magTestKebab) > 0 {
			p81Delete(p, magTestKebab, 1)
		}
		if event.NPC != nil {
			event.NPC.PerformAnimation(magEatAnimation, 0)
		}
		if m.recipeCorrect(p) {
			m.advance(p, magStageTested)
		} else {
			m.setSub(p, "testing", 0)
			p.SetAttribute(magFailedTestAttr, true)
		}
		return
	}
	if event.NPCID == magLeliaNPC {
		if id == magLeliaEatsStep && m.stage(p) == magStageKebabs {
			// Without a kebab there is nothing to eat; the
			// transcript's ready check then sends the player
			// back to Emelio.
			if magHeldCount(p, magLeliaKebab) == 0 {
				return
			}
			p81Delete(p, magLeliaKebab, 1)
			if event.NPC != nil {
				event.NPC.PerformAnimation(magEatAnimation, 0)
			}
			m.advance(p, magStageLeliaAte)
		}
		if id == magAdvertStep {
			event.Handled = true
			if m.stage(p) == magStageLeliaAte {
				m.advance(p, magStageAdvert)
			}
			m.beginAdvert(p)
		}
		if id == magAdvertEatStep {
			event.Handled = true
			p.PerformAnimation(magEatAnimation, 0)
		}
	}
}

func (m *meatAndGreet) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != magEmelioNPC || event.Hook != magStartHook || m.stage(p) != 0 {
		return
	}
	if !m.questComplete(p, "children_of_the_sun") {
		event.End = true
		p.SendMessage("You must complete Children of the Sun before starting this quest.")
		return
	}
	p.SetAttribute(magVarsAttr, 0)
	p.SetAttribute(magStageVersionAttr, magStageVersion)
	m.quest.SetStage(p, magStageStarted)
	p.SendMessage("You've started a new quest: <col=081190>Meat and Greet</col>")
}

// ---- the spice box ----

type magSender interface {
	SendInterface(id int)
	SendInterfaceRemoval()
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSound(soundID, volume, delay int)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendGraphic(id, height, delay, x, y, level int)
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendCameraReset()
	SendPacket(packet []byte)
	SendVarbit(id, value int)
}

func magSenderOf(p *game.Player) magSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(magSender)
	return sender
}

func (m *meatAndGreet) openSpiceBox(p *game.Player) {
	if m.stage(p) != magStageDeliveries || m.sub(p, "spice") != 2 {
		return
	}
	if sender := magSenderOf(p); sender != nil {
		sender.SendInterface(magKeypadInterface)
		sender.SendClientScript(magKeypadScript,
			game.ClientScriptInt((magKeypadInterface<<16)|6),
			game.ClientScriptInt((magKeypadInterface<<16)|5),
			game.ClientScriptInt(2), game.ClientScriptInt(5),
			game.ClientScriptInt(4), game.ClientScriptInt(6),
			game.ClientScriptInt(2))
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(value int) { m.enterCode(p, value) },
	})
}

func (m *meatAndGreet) enterCode(p *game.Player, value int) {
	if m.stage(p) != magStageDeliveries || m.sub(p, "spice") != 2 {
		return
	}
	sender := magSenderOf(p)
	if sender != nil {
		sender.SendInterfaceRemoval()
	}
	// The number pad's close button sends the max 32-bit
	// int: just close.
	if value == magKeypadClose {
		return
	}
	// ponytail: a wrong code's reply is not recorded; the
	// box just stays shut.
	if value != magSpiceBoxCode {
		p.SendMessage("The box remains locked.")
		return
	}
	m.setSub(p, "spice", 3)
	if sender != nil {
		sender.SendSound(magUnlockSound, 1, 0)
	}
	m.rt.startTranscript(p, magSpiceMerchantNPC, magPage, "searching-for-spices-unlocking-the-box", nil)
}

// ---- scenes: the wolf den and the Colosseum ----

func magHold(p *game.Player) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().Add(
			game.NewActionDialogue(0, game.DialogueActionFunc(func() {
				game.SendStatementDialogue(p, "", false)
			}))))
	}
}

func magFace(p *game.Player, x, y int) {
	target := game.Location{X: x, Y: y, Z: p.Location().Z}
	p.SetPositionToFace(&target)
}

func (m *meatAndGreet) actor(p *game.Player, scene *magScene, id int, tile SourceTile, face *SourceTile) *game.NPC {
	npc := m.scenes.Actor(scene.scene, id, tile, face)
	if npc != nil {
		m.owner[npc] = p
	}
	return npc
}

func (m *meatAndGreet) openScene(p *game.Player, name string, bounds SceneBounds) *magScene {
	scene := &magScene{name: name}
	scene.scene = m.scenes.Open(p, name, []SceneBounds{bounds}, SceneRules{}, OpenOptions{})
	m.scene[p] = scene
	return scene
}

func (m *meatAndGreet) endScene(p *game.Player, logout bool) {
	scene := m.scene[p]
	if scene == nil {
		return
	}
	delete(m.scene, p)
	for npc, owner := range m.owner {
		if owner == p {
			delete(m.owner, npc)
		}
	}
	m.scenes.End(p, logout)
	if logout {
		if scene.name == "den" {
			p.SetLocation(magDenExitTile)
		} else {
			p.SetLocation(magLobbyTile)
		}
	}
}

// crawl: crawling in or out — the crawl, a fade, the
// move two ticks on and the fade back.
func (m *meatAndGreet) crawl(p *game.Player, arrive func()) {
	m.scenes.Controls(p, true, false)
	p.PerformAnimation(magCrawlAnimation, 0)
	m.scenes.Fade(p, true)
	m.later(p, 2, arrive)
	m.later(p, 3, func() {
		m.scenes.Fade(p, false)
		m.scenes.Controls(p, false, false)
	})
}

func (m *meatAndGreet) enterDen(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if m.sub(p, "meat") != 2 || m.scene[p] != nil {
		return false
	}
	m.crawl(p, func() {
		scene := m.openScene(p, "den", magDenBounds)
		p81Move(p, magDenEntry)
		magFace(p, magDenEntry.X-1, magDenEntry.Y)
		face := SourceTile{X: 1483, Y: 9501, Z: 1}
		scene.alpha = m.actor(p, scene, magDireWolfAlphaNPC,
			SourceTile{X: 1477, Y: 9501, Z: 1}, &face)
		zero := 0
		scene.exit = m.scenes.Loc(scene.scene, SceneLoc{
			ID: 54691, Tile: SourceTile{X: 1487, Y: 9501, Z: 1}, Type: 10, Face: 0,
		}, &zero)
		m.later(scene.scene, 2, func() {
			if scene.alpha != nil {
				scene.alpha.ForceChat("Grrr!")
			}
		})
	})
	return true
}

func (m *meatAndGreet) leaveDen(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	scene := m.scene[p]
	if scene == nil || scene.name != "den" {
		return false
	}
	if m.sub(p, "meat") < 3 {
		return true
	}
	m.crawl(p, func() {
		m.endScene(p, false)
		p81Move(p, magDenExitTile)
		magFace(p, magDenExitTile.X+1, magDenExitTile.Y)
	})
	return true
}

func (m *meatAndGreet) beginAdvert(p *game.Player) {
	if m.scene[p] != nil {
		return
	}
	magHold(p)
	m.scenes.Fade(p, true)
	m.later(p, 2, func() {
		scene := m.openScene(p, "arena", magArenaBounds)
		m.scenes.Controls(p, true, true)
		p81Move(p, game.Location{X: 1824, Y: 3098, Z: 0})
		magFace(p, 1824, 3099)
		face := SourceTile{X: 1824, Y: 3105, Z: 0}
		scene.cutscene = m.actor(p, scene, magCutsceneMinoNPC,
			SourceTile{X: 1824, Y: 3111, Z: 0}, &face)
		m.later(scene.scene, 1, func() {
			m.scenes.Camera(p, CameraTile{X: 1819, Y: 3099, Height: 600},
				CameraTile{X: 1826, Y: 3112, Height: 300}, DefaultCameraRates)
		})
		m.later(scene.scene, 2, func() { m.scenes.Fade(p, false) })
		m.later(scene.scene, 4, func() {
			m.rt.startTranscriptSelect(p, magLeliaNPC, magPage, "guerilla-marketing", nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if list, index, ok := magLocate(steps, magAdvertStep); ok {
						return list[index+1:]
					}
					return []definition.DialogueStep{}
				})
		})
	})
}

// startFight: the minotaur turns — fade, the fighting
// minotaur and the way out; or straight back in.
func (m *meatAndGreet) startFight(p *game.Player, fromAdvert bool) {
	if fromAdvert {
		m.advance(p, magStageFight)
		if magHeldCount(p, magLeliaKebab) > 0 {
			p81Delete(p, magLeliaKebab, 1)
		}
	}
	magHold(p)
	m.scenes.Fade(p, true)
	m.scenes.Controls(p, true, false)
	var key any = p
	if scene := m.scene[p]; scene != nil {
		key = scene.scene
	}
	m.later(key, 2, func() {
		scene := m.scene[p]
		if scene != nil {
			for _, npc := range scene.scene.Actors {
				m.scenes.RemoveActor(scene.scene, npc)
				delete(m.owner, npc)
			}
		} else {
			scene = m.openScene(p, "arena", magArenaBounds)
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		p81Move(p, game.Location{X: 1824, Y: 3105, Z: 0})
		magFace(p, 1824, 3106)
		face := SourceTile{X: 1824, Y: 3105, Z: 0}
		scene.minotaur = m.actor(p, scene, magMinotaurNPC,
			SourceTile{X: 1824, Y: 3113, Z: 0}, &face)
		m.scenes.Loc(scene.scene, SceneLoc{
			ID: 54689, Tile: SourceTile{X: 1823, Y: 3091, Z: 0}, Type: 10, Face: 1,
		}, nil)
		if sender := magSenderOf(p); sender != nil {
			sender.SendCameraReset()
			sender.SendVarbit(542, 0)
			sender.SendPacket(protocol.EncodePlaySong(magArenaTrackID, protocol.SongFadeDefaults))
		}
		if combat := p.GetCombat(); combat != nil {
			combat.SetUntargetable(false)
		}
		m.api.EmitCustomEvent("music:unlock-track", map[string]any{"player": p, "trackId": magArenaTrackID})
		m.later(scene.scene, 2, func() {
			m.scenes.Fade(p, false)
			m.scenes.Controls(p, false, false)
		})
	})
}

func (m *meatAndGreet) leaveArena(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	scene := m.scene[p]
	if scene == nil || scene.name != "arena" {
		return false
	}
	m.endScene(p, false)
	p81Move(p, magLobbyTile)
	magFace(p, magLobbyTile.X, magLobbyTile.Y+1)
	return true
}

// minotaurDefeated: back to Lelia in the lobby after the
// kill, and her verdict.
func (m *meatAndGreet) minotaurDefeated(p *game.Player) {
	scene := m.scene[p]
	if scene == nil {
		return
	}
	m.later(scene.scene, 1, func() {
		m.advance(p, magStageMinotaurDead)
		m.scenes.Fade(p, true)
		m.scenes.Controls(p, true, false)
	})
	m.later(scene.scene, 3, func() {
		m.endScene(p, false)
		p81Move(p, magLobbyTile)
		magFace(p, magLobbyTile.X, magLobbyTile.Y+1)
		m.scenes.Controls(p, true, false)
		m.later(p, 2, func() {
			m.scenes.Fade(p, false)
			m.scenes.Controls(p, false, false)
		})
		m.later(p, 4, func() {
			m.rt.startTranscript(p, magLeliaNPC, magPage,
				"guerilla-marketing-talking-to-lelia-after-killing-the-minotaur", nil)
		})
	})
}

// ---- combat: the alpha's pack call and the minotaur ----

type magMinotaurCombat struct {
	game.BaseCombatMethod
	owner   *meatAndGreet
	swings  int
	speed   int
	shouts  int
	current string
}

func (c *magMinotaurCombat) kind() string {
	if c.shouts > 0 {
		return "shout"
	}
	if c.swings%magMinoMagicEvery == magMinoMagicEvery-1 {
		return "magic"
	}
	return "melee"
}

func (c *magMinotaurCombat) Type() game.CombatType {
	if c.current == "magic" {
		return game.CombatTypeMagic
	}
	return game.CombatTypeMelee
}

func (c *magMinotaurCombat) AttackSpeed(attacker *game.Mobile) int {
	if c.kind() == "shout" {
		return magMinoShoutSpeed
	}
	if c.speed == 0 {
		return magMinoSpeed
	}
	return c.speed
}

func (c *magMinotaurCombat) AttackDistance(attacker *game.Mobile) int { return 1 }

func (c *magMinotaurCombat) Start(attacker, target *game.Mobile) {
	npc := attacker.AsNPC()
	if npc == nil {
		return
	}
	if c.speed == 0 {
		c.speed = magMinoSpeed
	}
	c.current = c.kind()
	switch c.current {
	case "shout":
		c.shouts--
		c.speed--
		npc.PerformAnimation(magMinoShout, 0)
		npc.ForceChat("Moooooo!")
		if player := target.AsPlayer(); player != nil {
			if sender := magSenderOf(player); sender != nil {
				for axis := 0; axis < 3; axis++ {
					sender.SendCameraShake(axis, 5, 0, 0)
				}
			}
			c.owner.later(npc, 2, func() {
				if sender := magSenderOf(player); sender != nil {
					sender.SendCameraReset()
				}
			})
		}
	case "magic":
		c.swings++
		npc.PerformAnimation(magMinoMagic, 0)
		if player := target.AsPlayer(); player != nil {
			if sender := magSenderOf(player); sender != nil {
				loc := npc.Location()
				sender.SendGraphic(magMinoCast, 0, 0, loc.X, loc.Y, loc.Z)
				sender.SendSound(magMinoCastSound, 1, 0)
			}
		}
	default:
		c.swings++
		npc.PerformAnimation(magMinoMelee, 0)
		// The "Moo!" warning comes half a cycle before the
		// magic swing.
		if c.kind() == "magic" {
			delay := c.speed - c.speed/2
			if delay < 1 {
				delay = 1
			}
			c.owner.later(npc, delay, func() { npc.ForceChat("Moo!") })
		}
	}
}

func (c *magMinotaurCombat) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	if c.current == "shout" {
		return []*game.PendingHit{}
	}
	if c.current != "magic" {
		return []*game.PendingHit{game.NewPendingHit(attacker, target, c, 0)}
	}
	hit := game.NewPendingHit(attacker, target, c, 2)
	blocked := !hit.IsAccurate() || game.PrayerActive(target, game.PrayerProtectFromMagic)
	if player := target.AsPlayer(); player != nil {
		if sender := magSenderOf(player); sender != nil {
			graphic := magMinoImpact
			if blocked {
				graphic = magMinoSplash
			}
			loc := player.Location()
			sender.SendGraphic(graphic, 60, 120, loc.X, loc.Y, loc.Z)
		}
	}
	return []*game.PendingHit{hit}
}

// handleHitResolved: the alpha calls one pack wolf; the
// minotaur shouts at its thresholds.
func (m *meatAndGreet) handleHitResolved(event *plugins.CombatHitResolvedEvent) {
	if event == nil || event.Target == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil {
		return
	}
	owner := m.owner[npc]
	if owner == nil {
		return
	}
	scene := m.scene[owner]
	if scene == nil {
		return
	}
	maxHP := 0
	if npc.Definition() != nil {
		maxHP = npc.Definition().Hitpoints()
	}
	if maxHP < 1 {
		maxHP = 1
	}
	ratio := float64(npc.Hitpoints) / float64(maxHP)
	if npc == scene.alpha {
		if npc.Hitpoints <= 0 {
			m.alphaDown(owner, scene)
		} else if !scene.packCalled && ratio <= 2.0/3.0 {
			// ponytail: one capture call at ~66% health; add
			// a second when a longer fight shows one.
			m.callPack(owner, scene)
		}
		return
	}
	if npc == scene.minotaur && npc.Hitpoints > 0 {
		if scene.thresholds == nil {
			scene.thresholds = []float64{0.5, 0.25}
		}
		for len(scene.thresholds) > 0 && ratio <= scene.thresholds[0] {
			scene.thresholds = scene.thresholds[1:]
			if method := m.method[npc]; method != nil {
				method.shouts++
			}
		}
	}
}

func (m *meatAndGreet) callPack(p *game.Player, scene *magScene) {
	scene.packCalled = true
	p.SendMessage("<col=e00a19>The dire wolf calls to its pack!")
	if scene.alpha != nil {
		scene.alpha.ForceChat("Aarrooooo!")
	}
	at := p.Location()
	face := SourceTile{X: at.X, Y: at.Y, Z: 1}
	scene.pack = m.actor(p, scene, magDireWolfNPC, SourceTile{X: 1485, Y: 9500, Z: 1}, &face)
	if scene.pack != nil {
		scene.pack.GetCombat().Attack(&p.Mobile)
	}
}

// alphaDown: the meat is sorted, the exit opens and the
// pack wolf flees.
func (m *meatAndGreet) alphaDown(p *game.Player, scene *magScene) {
	if scene.alphaDown {
		return
	}
	scene.alphaDown = true
	m.setSub(p, "meat", 3)
	if scene.exit != nil {
		scene.exit.SetOpFlags(1)
		if sender := p81SenderOf(p); sender != nil {
			loc := scene.exit.Location()
			sender.SendObjectAnimation(scene.exit.ID(), loc.X, loc.Y, loc.Z, scene.exit.Type(), scene.exit.Face(), -1)
		}
	}
	wolf := scene.pack
	if wolf == nil || wolf.Hitpoints <= 0 {
		return
	}
	wolf.GetCombat().Reset()
	wolf.ForceChat("Aarrooooo!")
	if queue := wolf.MovementQueue(); queue != nil {
		queue.AddSteps(game.Location{X: 1487, Y: 9501, Z: 1})
	}
	m.later(scene.scene, 3, func() {
		m.scenes.RemoveActor(scene.scene, wolf)
		delete(m.owner, wolf)
	})
}

func (m *meatAndGreet) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NPC == nil {
		return
	}
	owner := m.owner[event.NPC]
	if owner == nil {
		return
	}
	scene := m.scene[owner]
	if scene == nil {
		return
	}
	delete(m.owner, event.NPC)
	if event.NPC == scene.alpha {
		m.alphaDown(owner, scene)
	}
	if event.NPC == scene.minotaur && m.stage(owner) == magStageFight {
		m.minotaurDefeated(owner)
	}
}

// ---- saves from the old stage model ----

// migrate maps old stages 1-7 (and their bits) onto the
// captured values, once.
func (m *meatAndGreet) migrate(p *game.Player) {
	if p81Attr(p, magStageVersionAttr) == magStageVersion {
		return
	}
	old := m.stage(p)
	p.SetAttribute(magStageVersionAttr, magStageVersion)
	if old <= 0 || old > 7 {
		return
	}
	bits := p81Attr(p, magOldBitsAttr)
	has := func(bit int) bool { return bits&(1<<bit) != 0 }
	kebabStage := magStageKebabs
	if has(6) {
		kebabStage = magStageFight
	} else if has(5) {
		kebabStage = magStageAdvert
	}
	mapped := []int{0, magStageDeliveries, magStageIngredients, magStageRecipe,
		magStageTested, kebabStage, magStageMinotaurDead, magStageComplete}[old]
	p.SetAttribute(magVarsAttr, 0)
	spice, meat := 1, 1
	if old > 1 || has(1) {
		spice = 4
	} else if has(0) {
		spice = 2
	}
	if old > 1 || has(4) {
		meat = 4
	} else if has(3) {
		meat = 3
	} else if has(2) {
		meat = 2
	}
	m.setSub(p, "spice", spice)
	m.setSub(p, "meat", meat)
	if old >= 3 {
		recipe := p81Attr(p, magOldRecipeAttr)
		for index, name := range magIngredients {
			count := (recipe >> (index * 3)) & 7
			if count == 0 {
				count = 1
			}
			m.setSub(p, name+"Portions", count)
		}
	}
	m.quest.SetStage(p, mapped)
}

func (m *meatAndGreet) syncVars(payload any) {
	p := bootstrapPlayer(payload)
	if p == nil || p.IsBot {
		return
	}
	m.migrate(p)
	if sender := p81SenderOf(p); sender != nil {
		for name, v := range magVars {
			sender.SendVarbit(v[0], m.sub(p, name))
		}
	}
}

func (m *meatAndGreet) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		m.rt.refreshQuestList(event.Player, false)
	}
}

func (m *meatAndGreet) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event != nil && event.Player != nil {
		m.endScene(event.Player, true)
	}
}

// ---- journal and reward ----

func (m *meatAndGreet) deliveryLines(p *game.Player) []string {
	lines := []string{}
	spice, meat := m.sub(p, "spice"), m.sub(p, "meat")
	switch {
	case spice == 4:
		lines = append(lines, "I spoke to the Spice Merchant in the Bazaar and sorted out a missing Spice Delivery.")
	case spice >= 2:
		lines = append(lines, "The Spice Merchant told me the Spice Delivery had arrived, but asked me to help open it.")
	default:
		lines = append(lines, "I need to speak to the Spice Merchant in the Bazaar about a missing Spice Delivery.")
	}
	switch {
	case meat == 4:
		lines = append(lines, "I spoke to Alba at Ortus Farm and sorted out a missing Meat Delivery.")
	case meat == 3:
		lines = append(lines, "I dealt with the Wolves at the Den west of Ortus Farm. I should ask Alba to send the Meat Delivery.")
	case meat == 2:
		lines = append(lines, "Alba asked me to head to the Den west of the Farm and kill the Largest Wolf.")
	default:
		lines = append(lines, "I need to speak to Alba at Ortus Farm about a missing Meat Delivery.")
	}
	return lines
}

func (m *meatAndGreet) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	intro := []string{
		"I spoke to Emelio in Outer Fortis. He asked me for some help in",
		"setting up Varlamore's first Kebab Shop. To do so, I chased up",
		"some Missing Deliveries for him.",
	}
	recipe := []string{
		"With the Missing Deliveries sorted, Emelio and I needed to",
		"perfect the recipe for the Kebabs with the help of some",
		"'Connoisseurs'.",
	}
	join := func(parts ...[]string) []string {
		out := []string{}
		for _, part := range parts {
			out = append(out, part...)
		}
		return out
	}
	switch {
	case stage >= magStageComplete:
		return []string{
			"<str>I spoke to Emelio in Outer Fortis and helped him set up</str>",
			"<str>Varlamore's first Kebab Shop. I sorted out the missing</str>",
			"<str>deliveries, perfected the recipe with the Connoisseurs and</str>",
			"<str>advertised the Kebabs at the Fortis Colosseum.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= magStageMinotaurDead:
		return join(intro, recipe, []string{
			"Lelia arranged a slot for me to enter the Fortis Colosseum and",
			"advertise the Kebabs. A Minotaur went rogue and I had to defeat",
			"it, but the crowd was still impressed.",
			"I should let Emelio know.",
		})
	case stage >= magStageFight:
		return join(intro, recipe, []string{
			"Lelia arranged a slot for me to enter the Fortis Colosseum and",
			"advertise the Kebabs. However, a Minotaur involved in the",
			"advertisement went rogue. I'll need to defeat it.",
		})
	case stage >= magStageLeliaAte:
		return join(intro, recipe, []string{
			"Lelia at the Fortis Colosseum has arranged a slot for me to",
			"enter the Colosseum and advertise the Kebabs. I should speak",
			"to her when I'm ready to do so.",
		})
	case stage >= magStageMarketing:
		return join(intro, recipe, []string{
			"Before we can start selling the Kebabs, Emelio wants us to",
			"market them to the people of Varlamore. He's asked me to take",
			"some to Lelia in the Fortis Colosseum.",
		})
	case stage >= magStageTested:
		return join(intro, recipe[:2], []string{"'Connoisseurs'. I should see what Emelio needs now."})
	case stage >= magStageRecipe:
		return join(intro, []string{
			"With the Missing Deliveries sorted, Emelio now needs me to help",
			"perfect the recipe for the Kebabs. He's gathered a selection of",
			"'Connoisseurs' to help with this. I'll need to get their opinions",
			"on the right ratio of Ingredients to create the perfect Kebab.",
		})
	case stage >= magStageIngredients:
		return join(intro[:2], []string{"some Missing Deliveries for him. I should see what he needs now."})
	case stage >= magStageStarted:
		return join([]string{
			"I spoke to Emelio in Outer Fortis. He asked me for help in",
			"setting up Varlamore's first Kebab Shop. To do so, he needs me",
			"to chase up some Missing Deliveries.",
			"",
		}, m.deliveryLines(p))
	default:
		return []string{
			"I can start this quest by talking to <col=800000>Emelio</col> at his home",
			"in <col=800000>Outer Fortis</col>.",
			"",
			"I must have completed <col=800000>Children of the Sun</col> first.",
		}
	}
}

func registerMeatAndGreet(rt *runtime, api *plugins.Api) *meatAndGreet {
	m := &meatAndGreet{
		rt: rt, api: api,
		scene:  map[*game.Player]*magScene{},
		owner:  map[*game.NPC]*game.Player{},
		method: map[*game.NPC]*magMinotaurCombat{},
	}
	m.scenes = NewQuestScenes(api, SceneOptions{
		OnEnd: func(player *game.Player, scene *Scene, logout bool) {
			// endScene owns the quest-side bookkeeping; a
			// scene ending on its own (area leave) still
			// drops it.
			if current := m.scene[player]; current != nil && current.scene == scene {
				delete(m.scene, player)
				for npc, owner := range m.owner {
					if owner == player {
						delete(m.owner, npc)
					}
				}
			}
		},
	})
	api.PersistAttribute(magVarsAttr, 0)
	api.PersistAttribute(magStageVersionAttr)
	api.PersistAttribute(magFailedTestAttr, false)
	api.PersistAttribute(magOldBitsAttr)
	api.PersistAttribute(magOldRecipeAttr)
	m.quest = rt.registerQuest(api, QuestDef{
		Key:             "meat_and_greet",
		Name:            magPage,
		VarpID:          magVarp,
		HasVarp:         true,
		VarbitID:        magVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(magStageStarted),
		CompletionValue: intPtr(magStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCooking, Amount: 8000, Label: "Cooking"},
		},
		ScrollItemID: intPtr(magTestKebab),
		OtherRewards: []string{"Access to Emelio's Kebab Shop"},
		BuildJournal: m.journal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillCooking, 8000)
		},
	})
	api.OnNpcDialogueVariant(m.dialogueVariant)
	api.OnNpcDialogueCondition(m.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", m.handleAction)
	api.OnCustomEvent("npc-dialogue:line", m.handleLine)
	api.OnCustomEvent("npc-dialogue:hook", m.handleStartHook)
	talkers := []struct {
		name  string
		npcID int
	}{
		{"Emelio", magEmelioNPC}, {"Spice Merchant", magSpiceMerchantNPC},
		{"Alba", magAlbaNPC}, {"Lelia", magLeliaNPC},
		{"Lucas", 13808}, {"Renata", 13809}, {"Vincens", 13810},
	}
	for _, talker := range talkers {
		api.OnNpcInteraction(talker.name, map[string]plugins.NpcInteractionHandler{
			"Talk-to": m.talkTo(talker.npcID),
		})
	}
	api.OnObjectInteractionNamed("Wolf Den", map[string]plugins.ObjectInteractionHandler{
		"Enter": m.enterDen,
	})
	api.OnObjectInteractionNamed("Cave", map[string]plugins.ObjectInteractionHandler{
		"Exit": m.leaveDen, "Quick-exit": m.leaveDen,
	})
	api.OnObjectInteractionNamed("Gate", map[string]plugins.ObjectInteractionHandler{
		"Exit": m.leaveArena, "Quick-exit": m.leaveArena,
	})
	api.RegisterNpcCombatMethodProvider([]int{magMinotaurNPC}, func(npc *game.NPC) any {
		method := &magMinotaurCombat{owner: m, speed: magMinoSpeed}
		if npc != nil {
			m.method[npc] = method
		}
		return method
	}, false)
	api.OnCombatHitResolved(m.handleHitResolved)
	api.OnNpcDeath(m.handleNpcDeath)
	api.OnCustomEvent("player:bootstrap-complete", m.syncVars)
	api.OnPlayerLogin(m.handleLogin)
	api.OnPlayerLogout(m.handleLogout)
	return m
}
