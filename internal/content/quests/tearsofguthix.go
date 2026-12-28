package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tears of Guthix (TearsOfGuthix.Quest.js, 444 lines,
// members). The words come from the "Tears of Guthix"
// transcript page; this plugin supplies the variant
// selector for Juna (Quest Helper models her as a loc,
// and so does the cache: the placed multiloc 3193), the
// start hook, the prose-condition answers and the
// magic-stone/stone-bowl crafting.
//
// Stages (canonical varbit 451 "TOG_JUNA_BOWL", bits 0-1
// of shared varp 449; cache quest row 145 completes at
// 2): 0 not started, 1 told Juna a story / make the
// bowl, 2 complete. Stage changes write the varbit,
// never the whole varp, because the minigame's
// stories/counters are sibling varbits (452+).
//
// Flow: talk to Juna (43 Quest Points) -> the start hook
// sets stage 1 -> mine Magical rocks (20 Mining,
// pickaxe) -> chisel the Magic stone into a Stone bowl
// -> talk to Juna with the bowl
// ("returning-with-a-stone-bowl") -> the completion
// action takes the bowl and completes (1 QP, 1000
// Crafting XP, minigame access).
//
// The minigame after the quest (Juna's eligibility, the
// cave and the tears) is not ported yet; this file
// routes Juna's loc to her transcripts, keeps varbit
// 451 (her multiloc: "Story" appears once the quest is
// done) in step with the stage, and plays the random
// story she is told, out of the stories for quests the
// player has completed.
//
// Gaps (as upstream): the surface Dark hole's rope entry
// belongs to shared world travel; the exact carry
// animation/landing is uncaptured. Temple of Ikov does
// not track the Lucien choice, so both Lucien story
// conditions answer false. Hazeel Cult is unported, so
// its side query stays unanswered (neither story
// condition matches) until that quest lands.
//
// Chasm of Tears (cache region 12948, plane 2):
//   - Juna is the placed multiloc 3193 at 3252,9516,2:
//     it resolves to the cache locs 28928/28929 ("Juna",
//     Talk-to, and Story once the quest is done) by
//     varbit 451, so she is on the chasm floor with the
//     player and the Talk-to handler matches her
//     resolved name. (NPC 5785 also exists but the
//     shared spawn has it a floor up and the cache gives
//     that NPC no menu option; Juna is talked to as the
//     loc.)
//   - The pool between the ledges remains clipped. From
//     the ledge at 3239,9525,2, item-on-NPC uses the
//     quest-scoped eight-tile reach and projectile-clip
//     exception to route to a valid shore tile without
//     entering the pool. The lantern handler then
//     carries the player across.
//   - Juna's platform is reached from the chasm ledge
//     (3241,9525) by the shared "Rocks" 6673 climb, and
//     the rock side is reached by the lantern crossing.

const (
	togPage         = "Tears of Guthix"
	togJunaNPCID    = 5785 // NpcIdentifiers.JUNA
	togVarp         = 449
	togJunaBowlBit  = 451 // tog_juna_bowl, bits 0-1 of varp 449
	togStageBowl    = 1
	togStageDone    = 2
	togMinQP        = 43
	togMinMining    = 20
	togMinCrafting  = 20
	togMagicStoneID = 4703 // ItemIdentifiers.MAGIC_STONE
	togStoneBowlID  = 4704 // ItemIdentifiers.STONE_BOWL
	togChiselID     = 1755 // ItemIdentifiers.CHISEL
	// ItemIdentifiers.SAPPHIRE_LANTERN_3 (lit).
	togLitSapphireLanternID = 4702
	// Juna is a loc; her name carries the cache's colour
	// tags.
	togJunaLocName = "<col=ffff00>Juna</col>"
	// NpcIdentifiers.LIGHT_CREATURE_3, the Chasm of
	// Tears spawn.
	togLightCreatureNPCID = 5784
	// ObjectIdentifiers.ROCKS_27: the south-shelf rocks
	// climb back to the light-creature shelf.
	togRockClimbObjectID = 6672
	// The cache ledge is eight tiles from the nearest
	// 5784 spawn at the north edge.
	togLightCreatureUseRange = 8
	togStartHook             = "quest:tears-of-guthix:start"
	togCompleteActionID      = "BitWHU"
	// Juna's "You tell Juna some stories of your
	// adventures." box, which the export lost.
	togTellStoriesStepID  = "0upJBS"
	togTellStoriesMessage = "You tell Juna some stories of your adventures."
	togRandomStories      = "starting-off-random-stories"
	// Hazeel Cult sides (hazeel-cult:get-side).
	togSideCarnillean = 0
	togSideHazeel     = 1
)

// ObjectIdentifiers.MAGICAL_ROCKS{,_2,_3}.
var togMagicalRockIDs = map[int]bool{6669: true, 6670: true, 6671: true}

// "(A random story is selected from below.)" in the
// quest, and Juna's own "List of stories".
var togRandomStoryStepIDs = map[string]bool{"s6cYli": true, "nBzoOC": true}

var (
	togRockSideLanding = game.Location{X: 3229, Y: 9505, Z: 2}
	togJunaSideLanding = game.Location{X: 3241, Y: 9525, Z: 2}
)

// Light-creature tile bounds in the chasm.
const (
	togCreatureMinX = 3224
	togCreatureMaxX = 3226
	togCreatureMinY = 9516
	togCreatureMaxY = 9518
	togCreatureZ    = 2
)

type tearsOfGuthix struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func togQuestPoints(p *game.Player) int {
	return p81Attr(p, questPointsAttribute)
}

// otherQuestComplete queries another quest through the
// runtime's public cross-plugin contract; unregistered
// quests answer false, as upstream.
func (t *tearsOfGuthix) otherQuestComplete(p *game.Player, key string) bool {
	request := &game.QuestStateRequest{Player: p, Key: key}
	t.api.EmitCustomEvent("quest:is-complete", request)
	return request.Answered && request.Complete
}

// hazeelSide asks Hazeel Cult which side the player
// took; nil while that quest is unported (upstream's
// unanswered request).
func (t *tearsOfGuthix) hazeelSide(p *game.Player) (int, bool) {
	request := map[string]any{"player": p, "side": nil}
	t.api.EmitCustomEvent("hazeel-cult:get-side", request)
	side, ok := request["side"].(int)
	return side, ok
}

func togHasBowl(p *game.Player) bool { return p81Has(p, togStoneBowlID, 1) }

func (t *tearsOfGuthix) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= togStageDone {
		// The minigame appends its eligibility lines
		// through tears-of-guthix:journal when it lands.
		status := map[string]any{"player": p, "lines": []string{}}
		t.api.EmitCustomEvent("tears-of-guthix:journal", status)
		lines := []string{
			"<str>I met Juna the serpent in a deep chasm beneath the</str>",
			"<str>Lumbridge Swamp Caves. I made a bowl out of magical stone in</str>",
			"<str>order to catch the Tears of Guthix.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
			"",
			"Now Juna will let me into the cave to collect the Tears if I",
			"tell her stories of my adventures.",
			"",
		}
		if extra, ok := status["lines"].([]string); ok {
			lines = append(lines, extra...)
		}
		return lines
	}
	if stage >= togStageBowl {
		if togHasBowl(p) {
			return []string{
				"<str>I met Juna the serpent in a deep chasm beneath the</str>",
				"<str>Lumbridge Swamp Caves.</str>",
				"I made a bowl out of <col=800000>magical stone</col> in order to catch",
				"the <col=800000>Tears of Guthix</col>.",
				"",
				"I should take the bowl to Juna.",
			}
		}
		return []string{
			"<str>I met Juna the serpent in a deep chasm beneath the</str>",
			"<str>Lumbridge Swamp Caves.</str>",
			"I must mine <col=800000>magical stone</col> south of the chasm and",
			"use a <col=800000>chisel</col> to make a stone bowl for Juna.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Juna the serpent</col>",
		"deep in the <col=800000>Lumbridge Swamp Caves</col>.",
		"",
		"I need 43 Quest Points to tell her a story worth hearing.",
	}
}

func togReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillCrafting, 1000)
}

// Which transcript variant Juna plays, by quest stage.
func (t *tearsOfGuthix) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != togJunaNPCID {
		return nil
	}
	stage := t.quest.GetStage(ctx.Player)
	if stage >= togStageDone {
		// Post-quest minigame words are not on the page.
		return nil
	}
	if stage >= togStageBowl {
		if togHasBowl(ctx.Player) {
			return p81Variant(togPage, "returning-with-a-stone-bowl")
		}
		return p81Variant(togPage, "starting-off-talking-to-her-before-making-the-stone-bowl")
	}
	return p81Variant(togPage, "starting-off")
}

var togStoryConditionPattern = regexp.MustCompile(`^If (.+?) is complete(?:d:| \()`)

// storyCondition answers "If Animal Magnetism is
// completed:" guards on each story Juna can be told.
// The second result reports whether the prose matched.
func (t *tearsOfGuthix) storyCondition(p *game.Player, text string) (bool, bool) {
	match := togStoryConditionPattern.FindStringSubmatch(text)
	if match == nil {
		return false, false
	}
	for _, registered := range t.rt.registeredQuests() {
		if registered.Name() == match[1] {
			return registered.IsComplete(p), true
		}
	}
	return false, true
}

// Answer Juna's story-picker prose conditions.
func (t *tearsOfGuthix) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != togJunaNPCID {
		return nil
	}
	p := event.Player
	if answer, matched := t.storyCondition(p, event.Text); matched {
		return p81Answer(answer)
	}
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "stopped the cultists"):
		side, ok := t.hazeelSide(p)
		return p81Answer(t.otherQuestComplete(p, "hazeel_cult") && ok && side == togSideCarnillean)
	case strings.Contains(value, "helped the cultists"):
		side, ok := t.hazeelSide(p)
		return p81Answer(t.otherQuestComplete(p, "hazeel_cult") && ok && side == togSideHazeel)
	case strings.Contains(value, "has not completed making friends with my arm"):
		return p81Answer(!t.otherQuestComplete(p, "making_friends_with_my_arm"))
	case strings.Contains(value, "has finished making friends with my arm"):
		return p81Answer(t.otherQuestComplete(p, "making_friends_with_my_arm"))
	case strings.Contains(value, "has not finished dragon slayer ii"):
		return p81Answer(!t.otherQuestComplete(p, "dragon_slayer_ii"))
	case strings.Contains(value, "has finished dragon slayer ii"):
		return p81Answer(t.otherQuestComplete(p, "dragon_slayer_ii"))
	case strings.Contains(value, "has not completed a kingdom divided"):
		return p81Answer(!t.otherQuestComplete(p, "a_kingdom_divided"))
	case strings.Contains(value, "completed a kingdom divided"):
		return p81Answer(t.otherQuestComplete(p, "a_kingdom_divided"))
	case strings.Contains(value, "killed lucien") || strings.Contains(value, "helped lucien"):
		// Temple of Ikov stores no side flag, so neither
		// ending is claimed.
		return p81Answer(false)
	}
	return nil
}

// Wiki: 49 Firemaking with 43 quest points (20 Mining
// and 20 Crafting gate the cave).
var togStartSkills = []struct {
	skill int
	level int
	label string
}{
	{game.SkillFiremaking, 49, "Firemaking"},
	{game.SkillMining, togMinMining, "Mining"},
	{game.SkillCrafting, togMinCrafting, "Crafting"},
}

func togMissingStartSkills(p *game.Player) []int {
	var missing []int
	for i, requirement := range togStartSkills {
		if p.Skills().MaxLevel(requirement.skill) < requirement.level {
			missing = append(missing, i)
		}
	}
	return missing
}

func (t *tearsOfGuthix) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != togJunaNPCID || event.Hook != togStartHook {
		return
	}
	p := event.Player
	if t.quest.GetStage(p) != 0 {
		return
	}
	if togQuestPoints(p) < togMinQP {
		p.SendMessage("You need at least 43 Quest Points to start this quest.")
		return
	}
	if missing := togMissingStartSkills(p); len(missing) > 0 {
		for _, i := range missing {
			requirement := togStartSkills[i]
			p.SendMessage("You need a " + requirement.label +
				" level of at least " + itoa(requirement.level) + " to start this quest.")
		}
		return
	}
	t.quest.SetStage(p, togStageBowl)
}

// "Congratulations! Quest complete!" from the
// returning-with-a-stone-bowl variant.
func (t *tearsOfGuthix) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != togJunaNPCID {
		return
	}
	p := event.Player
	if event.StepID == togCompleteActionID {
		if t.quest.GetStage(p) != togStageBowl || !togHasBowl(p) {
			return
		}
		p81Delete(p, togStoneBowlID, 1)
		t.quest.Complete(p, CompleteOptions{})
		event.Handled = true
		event.End = true
		return
	}
	// The random story the player tells, and the box the
	// export lost before it.
	if event.StepID == togTellStoriesStepID {
		p.SendMessage(togTellStoriesMessage)
		event.Handled = true
		return
	}
	if togRandomStoryStepIDs[event.StepID] {
		if record := t.rt.transcriptRecord(togPage); record != nil {
			event.Steps = record.Variants[togRandomStories]
		}
		event.Handled = true
	}
}

func (t *tearsOfGuthix) mineMagicStone(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !togMagicalRockIDs[event.ObjectID] {
		return false
	}
	p := event.Player
	event.Handled = true
	if t.quest.IsComplete(p) {
		p.SendMessage("You no longer have any need for this stone.")
		return true
	}
	if p.Skills().CurrentLevel(game.SkillMining) < togMinMining {
		p.SendMessage("You need a Mining level of at least 20 to mine this rock.")
		return true
	}
	request := &mining.BestPickaxeRequest{Player: p}
	t.rt.emitEvent("mining:best-pickaxe", request)
	if request.Pickaxe == nil {
		p.SendMessage("You don't have a pickaxe which you can use.")
		return true
	}
	if p81Has(p, togMagicStoneID, 1) {
		p.SendMessage("You already have a piece of magic stone.")
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You need a free inventory space to mine the stone.")
		return true
	}
	p.PerformAnimation(request.Pickaxe.Animation, 0)
	p81Give(p, togMagicStoneID, 1)
	p.SendMessage("You manage to mine a piece of magic stone.")
	return true
}

// Chisel a magic stone into a bowl once Juna has asked
// for one.
func (t *tearsOfGuthix) handleChiselOnStone(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	pair := func(a, b int) bool {
		return (event.UsedItemID == a && event.UsedWithItemID == b) ||
			(event.UsedItemID == b && event.UsedWithItemID == a)
	}
	if !pair(togChiselID, togMagicStoneID) {
		return
	}
	p := event.Player
	event.Handled = true
	if t.quest.GetStage(p) != togStageBowl {
		p.SendMessage("You should speak to Juna about the Tears of Guthix first.")
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < togMinCrafting {
		p.SendMessage("You need a Crafting level of at least 20 to make a stone bowl.")
		return
	}
	p81Delete(p, togMagicStoneID, 1)
	p81Give(p, togStoneBowlID, 1)
	p.SendMessage("You make a stone bowl.")
}

func togIsChasmLightCreature(location game.Location) bool {
	return location.Z == togCreatureZ &&
		location.X >= togCreatureMinX && location.X <= togCreatureMaxX &&
		location.Y >= togCreatureMinY && location.Y <= togCreatureMaxY
}

// Using a magic stone on Juna has its own wiki variant;
// the lit sapphire lantern attracts a Chasm light
// creature across to the magic rocks.
func (t *tearsOfGuthix) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ItemID == togMagicStoneID && event.NpcID == togJunaNPCID {
		event.Handled = true
		t.rt.startTranscript(event.Player, togJunaNPCID, togPage,
			"starting-off-using-the-magic-stone-on-juna", event.Target)
		return
	}
	if event.ItemID != togLitSapphireLanternID || event.NpcID != togLightCreatureNPCID ||
		t.quest.GetStage(event.Player) != togStageBowl || event.Target == nil ||
		!togIsChasmLightCreature(event.Target.Location()) {
		return
	}
	event.Handled = true
	p81Move(event.Player, togRockSideLanding)
	event.Player.SendMessage("The light creature carries you across the chasm.")
}

// Quest Helper's lantern use targets the creature from
// the chasm's walkable ledge.
func (t *tearsOfGuthix) routeLanternToLightCreature(event *plugins.NpcRouteEvent) {
	if event == nil || event.Player == nil || event.ClickType != 0 ||
		event.ItemID != togLitSapphireLanternID ||
		event.NpcID != togLightCreatureNPCID ||
		t.quest.GetStage(event.Player) != togStageBowl ||
		!togIsChasmLightCreature(event.Location) {
		return
	}
	event.Range = togLightCreatureUseRange
	event.IgnoreProjectileClip = true
}

// The south-shelf rocks climb back to the ledge by Juna
// and the light creatures.
func (t *tearsOfGuthix) climbTogRocks(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != togRockClimbObjectID {
		return
	}
	// The packet listener lower-cases the option before
	// dispatching it, so the canonical option is
	// compared case-insensitively.
	if p81OptionOf(event) != "climb" {
		return
	}
	event.Handled = true
	p81Move(event.Player, togJunaSideLanding)
}

// Talk-to on Juna's loc plays her transcript; the
// variant selectors pick the page. Juna refuses a
// player without 43 Quest Points, and the generated
// page has no refusal variant, so the refusal is a
// system line and her acceptance lines stay unplayed
// for someone who cannot start the quest.
func (t *tearsOfGuthix) talkToJuna(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	event.Handled = true
	if t.quest.GetStage(p) == 0 && togQuestPoints(p) < togMinQP {
		p.SendMessage("You need at least 43 Quest Points to start this quest.")
		return true
	}
	t.api.EmitCustomEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player:         p,
		NPCID:          togJunaNPCID,
		HasNPCID:       true,
		DefinitionName: t.rt.npcDefinitionName(togJunaNPCID, p),
		DefinitionID:   togJunaNPCID,
	})
	return true
}

func (t *tearsOfGuthix) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		t.rt.refreshQuestList(event.Player, false)
	}
}

func registerTearsOfGuthix(rt *runtime, api *plugins.Api) *tearsOfGuthix {
	t := &tearsOfGuthix{rt: rt, api: api}
	t.quest = rt.registerQuest(api, QuestDef{
		Key:             "tears_of_guthix",
		Name:            togPage,
		VarpID:          togVarp,
		VarbitID:        togJunaBowlBit,
		HasVarbit:       true,
		StartedValue:    intPtr(togStageBowl),
		CompletionValue: intPtr(togStageDone),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCrafting, Amount: 1000, Label: "Crafting"},
		},
		OtherRewards: []string{"Access to the Tears of Guthix"},
		BuildJournal: t.journal,
		OnReward:     togReward,
	})
	api.OnNpcDialogueVariant(t.selectVariant)
	api.OnNpcDialogueCondition(t.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", t.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", t.handleAction)
	api.OnItemOnItem(t.handleChiselOnStone, nil)
	api.OnItemOnNpc(t.handleItemOnNpc, nil)
	api.OnNpcRoute(t.routeLanternToLightCreature)
	api.OnObjectInteraction(t.climbTogRocks)
	api.OnObjectInteractionNamed(togJunaLocName, map[string]plugins.ObjectInteractionHandler{
		"Talk-to": t.talkToJuna,
	})
	api.OnObjectInteractionNamed("Magical rocks", map[string]plugins.ObjectInteractionHandler{
		"Mine": t.mineMagicStone,
	})
	api.OnPlayerLogin(t.handleLogin)
	return t
}
