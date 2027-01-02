package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fallen From Grace (members), ported from
// FallenFromGrace.Quest.js (1,878 lines). Words come from
// the "Fallen From Grace" transcript page; this file supplies
// the variant selector for Cormac/Muriel/Mortimer, start
// hook, prose-condition answers, and object/item/NPC
// interactions.
//
// Stages (varp 5715 ffg_primary, varbit 15759 bits 0-6):
// 2 started, 3 sent to Muriel, 4 trail, 5 notebook,
// 6 hat, 8 Cormac explained, 9 cavern, 11 trolls asked,
// 13 rocks cleared, 14 dull core, 15 golem powered,
// 16 cathedral, 18 Mad Angel dead, 19 letter read,
// 20 complete. Flags mirror varbits 15760-15773.
//
// Requirements: 62 Sailing, 60 Crafting, 47 Runecraft,
// 53 Mining, Pandemonium.
// Rewards: 2 QP, 12,500 Sailing / 10,000 Crafting /
// 5,000 Mining / 5,000 Runecraft XP, cathedral access,
// golem crafting; letter taken back.
//
// Gaps: hat/journal are shared ground drops (no private
// ground-item seam used here); monolith Inspect folded into
// Mine; book reads print one-line summaries; hat camera pan
// omitted; chest directional lock and cathedral-door
// 5-pin lockpicking UIs are not in Go — both unlock on the
// click with their messages (fail-open deviation, noted so
// the quest stays completable); sailing into the cavern is
// the cave-entrance click plus the disembark greeting, the
// boat-approach portal watch is not ported; Mad Angel
// instance/pew seams answer through the custom events and
// angel death is read from the NPC death hook (16305-16315)
// since no Go MadAngel plugin exists yet; Elessia's letter
// text is summarised, not imported verbatim.

const (
	ffgPage      = "Fallen From Grace"
	ffgStartHook = "quest:fallen-from-grace:start"

	ffgVarp       = 5715
	ffgVarbit     = 15759
	ffgBankVarbit = 15774

	ffgStageStarted  = 2
	ffgStageMuriel   = 3
	ffgStageTrail    = 4
	ffgStageNotebook = 5
	ffgStageHat      = 6
	ffgStagePlan     = 8
	ffgStageCavern   = 9
	ffgStageTrolls   = 11
	ffgStageGolem    = 13
	ffgStageCore     = 14
	ffgStagePowered  = 15
	ffgStageCath     = 16
	ffgStageAngel    = 18
	ffgStageBody     = 19
	ffgStageComplete = 20

	ffgFlagsAttr    = "quest.fallen_from_grace.flags"
	ffgVersionAttr  = "fallen-from-grace:stage-version"
	ffgTrollAttr    = "quest.fallen_from_grace.troll-kills"
	ffgShortcutAttr = "fallen-from-grace:shortcut-cleared"
	ffgShortcutVB   = 15720

	ffgFlagMetCormac   = 1 << 0
	ffgFlagWarning     = 1 << 1
	ffgFlagKeenanBook  = 1 << 2
	ffgFlagCathBook    = 1 << 3
	ffgFlagBypass      = 1 << 4
	ffgFlagChest       = 1 << 5
	ffgFlagKeyUsed     = 1 << 6
	ffgFlagCathOpened  = 1 << 7
	ffgFlagNoteFound   = 1 << 8
	ffgFlagTrolls      = 1 << 9
	ffgFlagMurielHat   = 1 << 10
	ffgFlagWyrmsEntry  = 1 << 11
	ffgFlagMortIntro   = 1 << 12
	ffgFlagFoundBody   = 1 << 13
	ffgCormacNPC       = 16318
	ffgMurielNPC       = 16319
	ffgMortimerCut     = 16294
	ffgBrokenGolem     = 16321
	ffgPoweredGolem    = 16322
	ffgGolemMulti      = 16320
	ffgSunstone        = 34020
	ffgSunstoneCore    = 34022
	ffgCrystal         = 34032
	ffgHat             = 34044
	ffgJournal         = 34045
	ffgNotebook        = 34046
	ffgObservations    = 34051
	ffgWarningNote     = 34052
	ffgPrimer          = 34053
	ffgAncientCore     = 34054
	ffgStairKey        = 34055
	ffgDullCore        = 34056
	ffgLetter          = 34057
	ffgChisel          = 1755
	ffgJewChisel       = 34024
	ffgHammer          = 2347
	ffgBronzePick      = 1265
	ffgMonolith        = 62216
	ffgNotebookRocks   = 62371
	ffgTent            = 62270
	ffgChest           = 62376
	ffgBookcase        = 62378
	ffgBasementStairs  = 62255
	ffgCathedralStairs = 62254
	ffgCaveEntrance    = 62217
	ffgShortcutBlock   = 62263
	ffgShortcutRocks   = 62264
	ffgCrevice         = 62257
	ffgCorpse          = 62374
)

var (
	ffgFlagVarbits = []struct{ flag, varbit int }{
		{ffgFlagMetCormac, 15760}, {ffgFlagWarning, 15761},
		{ffgFlagKeenanBook, 15762}, {ffgFlagCathBook, 15763},
		{ffgFlagBypass, 15764}, {ffgFlagChest, 15765},
		{ffgFlagKeyUsed, 15766}, {ffgFlagCathOpened, 15767},
		{ffgFlagNoteFound, 15768}, {ffgFlagTrolls, 15769},
		{ffgFlagMurielHat, 15770}, {ffgFlagWyrmsEntry, 15771},
		{ffgFlagMortIntro, 15772}, {ffgFlagFoundBody, 15773},
	}
	ffgMortimerIDs = map[int]bool{16175: true, ffgMortimerCut: true}
	ffgTrollIDs    = map[int]bool{16330: true, 16331: true, 16332: true}
	ffgAngelIDs    = map[int]bool{
		16305: true, 16306: true, 16307: true, 16308: true, 16309: true,
		16310: true, 16311: true, 16312: true, 16314: true, 16315: true,
	}
	ffgCathDoors    = map[int]bool{62368: true, 62369: true}
	ffgShortcutTops = map[int]bool{62265: true, 62266: true, 62267: true}
	ffgPickaxes     = map[int]bool{
		1265: true, 1267: true, 1269: true, 12297: true, 1273: true,
		1271: true, 1275: true, 11920: true, 23680: true, 13243: true,
		23276: true, 12797: true, 20014: true, 23677: true,
	}
	ffgTrollSpawns = []game.Location{
		{X: 2593, Y: 8604, Z: 0}, {X: 2591, Y: 8610, Z: 0}, {X: 2588, Y: 8609, Z: 0},
	}
	ffgTrollIDsList = []int{16330, 16331, 16332}

	ffgHatTile       = game.Location{X: 2556, Y: 2198, Z: 0}
	ffgJournalTile   = game.Location{X: 2568, Y: 8660, Z: 0}
	ffgWarningTile   = game.Location{X: 2575, Y: 8657, Z: 0}
	ffgBasementTile  = game.Location{X: 2575, Y: 8657, Z: 0}
	ffgCathedralTile = game.Location{X: 2540, Y: 2214, Z: 0}
	ffgRocksTile     = game.Location{X: 2590, Y: 8613, Z: 0}
	ffgPassageTile   = game.Location{X: 2573, Y: 8655, Z: 0}
	ffgGolemTile     = game.Location{X: 2573, Y: 8649, Z: 0}
	ffgMortimerTile  = game.Location{X: 2601, Y: 8608, Z: 0}

	ffgSurfaceZone = k132aZone{minX: 2510, maxX: 2625, minY: 2150, maxY: 2310}
	ffgCavernZone  = k132aZone{minX: 2540, maxX: 2625, minY: 8580, maxY: 8645}

	ffgReadMessages = map[int]string{
		ffgNotebook:     "An almost scientific observation on sunstone: Keenan felt the monolith was watching him.",
		ffgPrimer:       "A dusty primer on crafting golems out of sunstone.",
		ffgWarningNote:  "Elessia had herself imprisoned in the cathedral. A substitution cipher is scrawled on the back.",
		ffgObservations: "A delicate book on Elessia, the Mad Angel who once led the first settlers here.",
	}
)

type ffgScene struct {
	mortimer *game.NPC
	trolls   []*game.NPC
}

type fallenFromGrace struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu     sync.Mutex
	scenes map[*game.Player]*ffgScene
}

func (f *fallenFromGrace) stage(p *game.Player) int { return f.quest.GetStage(p) }
func (f *fallenFromGrace) flags(p *game.Player) int { return p81Attr(p, ffgFlagsAttr) }
func (f *fallenFromGrace) hasFlag(p *game.Player, flag int) bool {
	return f.flags(p)&flag != 0
}
func (f *fallenFromGrace) setFlag(p *game.Player, flag int) {
	if f.hasFlag(p, flag) {
		return
	}
	p.SetAttribute(ffgFlagsAttr, f.flags(p)|flag)
	for _, entry := range ffgFlagVarbits {
		if entry.flag == flag {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(entry.varbit, 1)
			}
		}
	}
}

func ffgHeld(p *game.Player, id int) bool { return p81Has(p, id, 1) }

func (f *fallenFromGrace) active(p *game.Player) bool {
	return f.quest.IsStarted(p) && !f.quest.IsComplete(p)
}

func ffgGive(p *game.Player, id int) bool {
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You don't have enough inventory space.")
		return false
	}
	p81Give(p, id, 1)
	return true
}

func (f *fallenFromGrace) speak(p *game.Player, npcID int, variant string) bool {
	return f.rt.startTranscript(p, npcID, ffgPage, variant, nil)
}

func (f *fallenFromGrace) ensureHat(p *game.Player) {
	if f.active(p) {
		p81Drop(p, ffgHat, 1, ffgHatTile)
	}
}

func (f *fallenFromGrace) ensureBasementItems(p *game.Player) {
	if f.active(p) && f.stage(p) >= ffgStagePowered {
		p81Drop(p, ffgJournal, 1, ffgJournalTile)
		p81Drop(p, ffgWarningNote, 1, ffgWarningTile)
	}
}

// ---- variants ----

func (f *fallenFromGrace) cormacVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case f.quest.IsComplete(p):
		return &plugins.NpcDialogueVariantChoice{Page: "Cormac", HasPage: true}
	case stage == 0:
		if f.hasFlag(p, ffgFlagMetCormac) {
			return p81Variant(ffgPage, "starting-the-quest-talking-to-cormac-a-second-time-before-starting-the-quest")
		}
		f.setFlag(p, ffgFlagMetCormac)
		return p81Variant(ffgPage, "starting-the-quest-talking-to-cormac")
	case stage <= ffgStageMuriel:
		return p81Variant(ffgPage, "starting-the-quest-talking-to-cormac-after-starting-the-quest")
	case stage <= ffgStageTrail:
		return p81Variant(ffgPage, "following-the-trail-talking-to-cormac-after-muriel")
	case stage <= ffgStageNotebook:
		return p81Variant(ffgPage, "following-the-trail-talking-to-cormac-after-finding-the-notebook")
	case stage <= ffgStageHat:
		return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-cormac")
	case stage <= ffgStagePlan:
		f.setFlag(p, ffgFlagBypass)
		return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-cormac-again-before-going-to-the-cavern")
	case stage <= ffgStageTrolls:
		return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-cormac-after-meeting-mortimer")
	case stage <= ffgStagePowered:
		return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-cormac-after-investigating-the-broken-golem")
	case stage <= ffgStageAngel:
		return p81Variant(ffgPage, "entering-ardeaglais-talking-to-cormac-after-entering-the-basement")
	default:
		return p81Variant(ffgPage, "entering-ardeaglais-talking-to-cormac-and-finishing-the-quest")
	}
}

func (f *fallenFromGrace) murielVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	switch {
	case f.quest.IsComplete(p):
		return &plugins.NpcDialogueVariantChoice{Page: "Muriel", HasPage: true, Variant: "after-completion-of-fallen-from-grace"}
	case stage == 0:
		return &plugins.NpcDialogueVariantChoice{Page: "Muriel", HasPage: true, Variant: "before-starting-fallen-from-grace"}
	case stage <= ffgStageMuriel:
		return p81Variant(ffgPage, "following-the-trail-talking-to-muriel")
	case stage <= ffgStageTrail:
		return p81Variant(ffgPage, "following-the-trail-talking-to-muriel-again")
	case stage <= ffgStageNotebook:
		return p81Variant(ffgPage, "following-the-trail-talking-to-muriel-after-finding-the-notebook")
	case !f.hasFlag(p, ffgFlagMurielHat):
		f.setFlag(p, ffgFlagMurielHat)
		return p81Variant(ffgPage, "following-the-trail-talking-to-muriel-after-finding-the-large-hat")
	case stage <= ffgStagePlan:
		return p81Variant(ffgPage, "following-the-trail-talking-to-muriel-again-after-finding-the-large-hat")
	default:
		return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-muriel-after-cormac")
	}
}

func (f *fallenFromGrace) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p, stage := ctx.Player, f.stage(ctx.Player)
	switch {
	case ctx.NpcID == ffgCormacNPC:
		return f.cormacVariant(p, stage)
	case ctx.NpcID == ffgMurielNPC:
		return f.murielVariant(p, stage)
	case ffgMortimerIDs[ctx.NpcID]:
		switch {
		case stage == ffgStageCavern:
			return p81Variant(ffgPage, "the-way-under-ardeaglais-meeting-mortimer")
		case stage == ffgStageTrolls && f.hasFlag(p, ffgFlagTrolls):
			return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-mortimer-after-killing-the-trolls")
		case stage == ffgStageTrolls:
			return p81Variant(ffgPage, "the-way-under-ardeaglais-talking-to-mortimer-before-killing-the-trolls")
		default:
			return &plugins.NpcDialogueVariantChoice{Page: "Mortimer", HasPage: true, Variant: "standard-dialogue"}
		}
	}
	return nil
}

func (f *fallenFromGrace) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok {
		return
	}
	p := event.Player
	onPage := false
	for _, page := range event.Pages {
		if page.Page == ffgPage {
			onPage = true
		}
	}
	if !onPage {
		return
	}
	stage := f.stage(p)
	before := func(action func()) {
		prev := event.Before
		event.Before = func() {
			if prev != nil {
				prev()
			}
			action()
		}
	}
	switch {
	case stage == ffgStageStarted && event.NPCID == ffgCormacNPC &&
		strings.HasPrefix(event.Text, "I'll head over there right away."):
		before(func() {
			if f.stage(p) == ffgStageStarted {
				f.quest.SetStage(p, ffgStageMuriel)
			}
		})
	case stage >= ffgStageStarted && stage <= ffgStageMuriel && event.NPCID == ffgMurielNPC &&
		strings.HasPrefix(event.Text, "Thank you..."):
		before(func() {
			if f.stage(p) <= ffgStageMuriel {
				f.quest.SetStage(p, ffgStageTrail)
			}
		})
	case stage == ffgStageHat && event.NPCID == ffgCormacNPC &&
		strings.HasPrefix(event.Text, "Wonderful. I'll be sure to take care then."):
		prev := event.After
		event.After = func() {
			if prev != nil {
				prev()
			}
			if f.stage(p) == ffgStageHat {
				f.quest.SetStage(p, ffgStagePlan)
			}
		}
	case stage == ffgStageCavern && ffgMortimerIDs[event.NPCID] &&
		strings.HasPrefix(event.Text, "It was those three nearby trolls"):
		before(func() {
			if f.stage(p) != ffgStageCavern {
				return
			}
			f.quest.SetStage(p, ffgStageTrolls)
			if p81Attr(p, ffgTrollAttr) >= 3 {
				f.trollsDone(p)
			}
		})
	case ffgMortimerIDs[event.NPCID] && strings.HasPrefix(event.Text, "Hmm... a noble cause."):
		before(func() { f.setFlag(p, ffgFlagMortIntro) })
	}
}

func (f *fallenFromGrace) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	full := p81FreeSlots(p) <= 0
	core := ffgHeld(p, ffgAncientCore) || ffgHeld(p, ffgStairKey)
	primer := ffgHeld(p, ffgPrimer)
	switch event.StepID {
	case "v6wvpH", "4gomiy", "qltrcX", "XyokqA", "fb4isj", "IByR0Y":
		return p81Answer(full)
	case "Y9SeJ2":
		return p81Answer(!full)
	case "FLYqjv":
		return p81Answer(p81FreeSlots(p) == 1 && !core && !primer)
	case "V_7MqO":
		return p81Answer(core && !primer)
	case "lsOhfH":
		return p81Answer(primer && !core)
	case "DmlSMI":
		return p81Answer(core && primer)
	case "lXV1xY":
		return p81Answer(true)
	case "AHhU1K":
		return p81Answer(false)
	case "M0RI1R":
		return p81Answer(ffgHeld(p, ffgCrystal) || k132aBanked(p, ffgCrystal))
	case "Vp65PU":
		return p81Answer(!ffgHeld(p, ffgCrystal) && p81FreeSlots(p) > 0)
	case "OqO4kD":
		return p81Answer(!ffgHeld(p, ffgCrystal) && p81FreeSlots(p) <= 0)
	}
	return nil
}

func (f *fallenFromGrace) meetsRequirements(p *game.Player) bool {
	skills := p.Skills()
	return skills.MaxLevel(game.SkillSailing) >= 62 &&
		skills.MaxLevel(game.SkillCrafting) >= 60 &&
		skills.MaxLevel(game.SkillRunecrafting) >= 47 &&
		skills.MaxLevel(game.SkillMining) >= 53 &&
		k132aQuestComplete(f.rt, p, "pandemonium")
}

func (f *fallenFromGrace) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.NPCID != ffgCormacNPC || event.Hook != ffgStartHook {
		return
	}
	p := event.Player
	f.setFlag(p, ffgFlagMetCormac)
	if !f.meetsRequirements(p) {
		p.SendMessage("You need 62 Sailing, 60 Crafting, 47 Runecraft, 53 Mining and Pandemonium to start this quest.")
		return
	}
	f.quest.SetStage(p, ffgStageStarted)
	f.ensureHat(p)
}

func (f *fallenFromGrace) handleDialogueCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event.StepID != "Y9SeJ2" || f.stage(event.Player) != ffgStageGolem {
		return
	}
	p := event.Player
	if !ffgHeld(p, ffgDullCore) && !ffgGive(p, ffgDullCore) {
		return
	}
	f.quest.SetStage(p, ffgStageCore)
}

var ffgItemBoxes = map[string][]int{
	"3Vr-5r": {ffgNotebook},
	"tVIYxb": {ffgDullCore},
	"F1HVbQ": {ffgPrimer, ffgAncientCore},
	"_I7d-k": {ffgStairKey},
	"r_JYqP": {ffgLetter},
	"-XoYUm": {ffgAncientCore},
	"R8mrvW": {ffgPrimer},
	"YK7fFz": {ffgAncientCore},
}

func (f *fallenFromGrace) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok {
		return
	}
	p := event.Player
	if event.StepID == "gYcOjH" {
		if f.stage(p) < ffgStageBody {
			return
		}
		event.Handled = true
		event.End = true
		f.quest.Complete(p, CompleteOptions{})
		return
	}
	if event.Kind != "message" {
		return
	}
	if items, ok := ffgItemBoxes[event.StepID]; ok {
		if event.Box == nil {
			event.Box = &game.NpcDialogueBox{}
		}
		event.Box.Items = items
	}
	switch event.StepID {
	case "3Vr-5r":
		if f.stage(p) < ffgStageMuriel || f.stage(p) > ffgStageTrail || p81FreeSlots(p) <= 0 {
			return
		}
		if ffgGive(p, ffgNotebook) {
			f.quest.SetStage(p, ffgStageNotebook)
		}
	case "F1HVbQ":
		ffgGive(p, ffgAncientCore)
		ffgGive(p, ffgPrimer)
		f.setFlag(p, ffgFlagChest)
	case "-XoYUm", "YK7fFz":
		ffgGive(p, ffgAncientCore)
		f.setFlag(p, ffgFlagChest)
	case "R8mrvW":
		ffgGive(p, ffgPrimer)
		f.setFlag(p, ffgFlagChest)
	case "_I7d-k":
		ffgGive(p, ffgStairKey)
	case "RaMntH":
		p81Move(p, ffgPassageTile)
	case "cTymol":
		if f.stage(p) == ffgStageTrolls && f.hasFlag(p, ffgFlagTrolls) {
			f.quest.SetStage(p, ffgStageGolem)
			f.removeScene(p)
			p81Move(p, ffgRocksTile)
		}
	case "r_JYqP":
		if f.stage(p) != ffgStageAngel {
			return
		}
		if !ffgHeld(p, ffgLetter) && !k132aBanked(p, ffgLetter) {
			ffgGive(p, ffgLetter)
		}
		f.setFlag(p, ffgFlagFoundBody)
	case "IjKWK4":
		ffgGive(p, ffgCrystal)
	}
}

// ---- objects ----

func ffgPickaxe(p *game.Player) int {
	if id := upEquipped(p, game.WeaponSlot); ffgPickaxes[id] {
		return id
	}
	for id := range ffgPickaxes {
		if ffgHeld(p, id) {
			return id
		}
	}
	return 0
}

func (f *fallenFromGrace) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := f.stage(p)
	claim := func() { event.Handled = true }
	switch {
	case event.ObjectID == ffgMonolith || event.ObjectID == ffgNotebookRocks:
		option := p81OptionOf(event)
		if option != "mine" && option != "search" {
			return
		}
		if stage < ffgStageMuriel || stage >= ffgStagePowered {
			return
		}
		claim()
		switch {
		case stage < ffgStageNotebook:
			f.speak(p, ffgCormacNPC, "following-the-trail-inspecting-the-sunstone-monolith")
		case ffgHeld(p, ffgSunstone) || ffgHeld(p, ffgSunstoneCore):
			p.SendMessage("You already have some sunstone.")
		case ffgPickaxe(p) == 0:
			p.SendMessage("You need a pickaxe to mine the monolith.")
		case p81FreeSlots(p) <= 0:
			p.SendMessage("Your inventory is too full to hold any more sunstone.")
		default:
			p.SendMessage("You swing your pick at the monolith.")
			if ffgGive(p, ffgSunstone) {
				p.SendMessage("You manage to mine some sunstone.")
			}
		}
	case event.ObjectID == ffgTent:
		claim()
		found := false
		for _, id := range []int{ffgBronzePick, ffgHammer, ffgChisel} {
			if !ffgHeld(p, id) && p81FreeSlots(p) > 0 {
				p81Give(p, id, 1)
				found = true
			}
		}
		switch {
		case found:
			p.SendMessage("You search the tent and find some tools.")
		case ffgHeld(p, ffgBronzePick) && ffgHeld(p, ffgHammer) && ffgHeld(p, ffgChisel):
			p.SendMessage("You search the tent, but find nothing else of use.")
		default:
			p.SendMessage("You don't have enough inventory space.")
		}
	case event.ObjectID == ffgChest:
		if !f.active(p) || stage < ffgStagePowered {
			return
		}
		claim()
		if f.hasFlag(p, ffgFlagChest) {
			f.speak(p, ffgCormacNPC, "entering-ardeaglais-searching-the-chest-again")
			return
		}
		// Directional lock UI not in Go (see header): unlock.
		f.setFlag(p, ffgFlagChest)
		f.speak(p, ffgCormacNPC, "entering-ardeaglais-unlocking-the-chest")
	case event.ObjectID == ffgBookcase:
		if !f.active(p) || stage < ffgStageCath {
			return
		}
		claim()
		if f.hasFlag(p, ffgFlagCathBook) || ffgHeld(p, ffgObservations) {
			p.SendMessage("You have already searched this bookcase.")
			return
		}
		if ffgGive(p, ffgObservations) {
			f.setFlag(p, ffgFlagCathBook)
			p.SendMessage("You search the bookcase and find a delicate looking book.")
		}
	case event.ObjectID == ffgCrevice:
		if !f.active(p) || stage < ffgStagePowered {
			return
		}
		claim()
		y := 8652
		if p.Location().Y < 8654 {
			y = 8656
		}
		f.ensureBasementItems(p)
		p81Move(p, game.Location{X: 2573, Y: y, Z: 0})
	case event.ObjectID == ffgCorpse:
		if stage < ffgStageAngel || f.quest.IsComplete(p) {
			return
		}
		claim()
		first := stage == ffgStageAngel &&
			(!f.hasFlag(p, ffgFlagFoundBody) || (!ffgHeld(p, ffgLetter) && !k132aBanked(p, ffgLetter)))
		if first {
			f.speak(p, ffgCormacNPC, "entering-ardeaglais-inspecting-keenan-s-body")
		} else {
			f.speak(p, ffgCormacNPC, "entering-ardeaglais-inspecting-keenan-s-body-again")
		}
	case event.ObjectID == ffgCaveEntrance:
		claim()
		if stage < ffgStagePlan {
			p.SendMessage("You should speak to Cormac before sailing into the cavern.")
			return
		}
		f.setFlag(p, ffgFlagWyrmsEntry)
		if stage < ffgStageCavern {
			f.quest.SetStage(p, ffgStageCavern)
		}
		f.ensureScene(p)
		f.speak(p, ffgMortimerCut, "the-way-under-ardeaglais-meeting-mortimer")
	case ffgCathDoors[event.ObjectID]:
		if f.quest.IsComplete(p) || f.hasFlag(p, ffgFlagCathOpened) {
			return
		}
		claim()
		outside := p.Location().X >= 2542
		if stage < ffgStageCath || outside {
			f.speak(p, ffgCormacNPC, "the-way-under-ardeaglais-attempting-to-open-the-cathedral-door")
			return
		}
		// 5-pin lockpicking UI not in Go (see header): unlock.
		f.setFlag(p, ffgFlagCathOpened)
		p.SendMessage("You successfully pick the lock, only to see it crumble away in your hands.")
	case event.ObjectID == ffgShortcutBlock || event.ObjectID == ffgShortcutRocks:
		if stage < ffgStageBody || f.quest.IsComplete(p) || f.shortcutCleared(p) {
			return
		}
		claim()
		if ffgPickaxe(p) == 0 {
			p.SendMessage("You need a pickaxe to clear the rocks.")
			return
		}
		f.clearShortcut(p)
	case ffgShortcutTops[event.ObjectID]:
		if stage < ffgStageBody || !f.shortcutCleared(p) {
			return
		}
		claim()
		// Climb to the nearer shortcut end.
		if absInt(p.Location().X-2554) < absInt(p.Location().X-2550) {
			p81Move(p, game.Location{X: 2550, Y: 2209, Z: 0})
		} else {
			p81Move(p, game.Location{X: 2554, Y: 2209, Z: 0})
		}
	}
}

func (f *fallenFromGrace) shortcutCleared(p *game.Player) bool {
	return p.GetAttribute(ffgShortcutAttr) == true || f.quest.IsComplete(p)
}

func (f *fallenFromGrace) clearShortcut(p *game.Player) {
	p.SetAttribute(ffgShortcutAttr, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(ffgShortcutVB, 1)
	}
	p.SendMessage("You swing your pickaxe at the rocks...")
	p.SendMessage("...and successfully manage to clear them.")
}

func (f *fallenFromGrace) handleShortcutItem(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ObjectID != ffgShortcutBlock && event.ObjectID != ffgShortcutRocks {
		return
	}
	if f.stage(p) < ffgStageBody || f.quest.IsComplete(p) || f.shortcutCleared(p) {
		return
	}
	if pick := ffgPickaxe(p); pick == 0 || event.ItemID != pick {
		return
	}
	event.Handled = true
	f.clearShortcut(p)
}

// ---- items ----

func (f *fallenFromGrace) breakAncientCore(p *game.Player) {
	p81Delete(p, ffgAncientCore, 1)
	f.speak(p, ffgCormacNPC, "entering-ardeaglais-breaking-open-the-ancient-sunstone-core")
}

func (f *fallenFromGrace) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := []int{event.UsedItemID, event.UsedWithItemID}
	chisel := ids[0] == ffgChisel || ids[0] == ffgJewChisel ||
		ids[1] == ffgChisel || ids[1] == ffgJewChisel
	if !chisel {
		return
	}
	other := ids[0]
	if other == ffgChisel || other == ffgJewChisel {
		other = ids[1]
	}
	switch other {
	case ffgSunstone:
		if !ffgHeld(p, ffgSunstone) {
			return
		}
		event.Handled = true
		if p.Skills().CurrentLevel(game.SkillCrafting) < 60 {
			p.SendMessage("You need a Crafting level of 60 to make a sunstone core.")
			return
		}
		p81Delete(p, ffgSunstone, 1)
		p81Give(p, ffgSunstoneCore, 1)
		p.Skills().AddExperiences(game.SkillCrafting, 10)
		p.SendMessage("You chisel the sunstone into a sunstone core.")
	case ffgAncientCore:
		if !ffgHeld(p, ffgAncientCore) {
			return
		}
		event.Handled = true
		f.breakAncientCore(p)
	}
}

func (f *fallenFromGrace) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if event.ItemID != ffgSunstoneCore || event.NpcID != ffgBrokenGolem {
		return
	}
	if stage := f.stage(p); stage < ffgStageCore || stage >= ffgStagePowered {
		return
	}
	event.Handled = true
	p81Delete(p, ffgSunstoneCore, 1)
	f.quest.SetStage(p, ffgStagePowered)
	f.ensureBasementItems(p)
	f.speak(p, ffgCormacNPC, "entering-ardeaglais-putting-a-new-core-in-the-golem")
}

func (f *fallenFromGrace) handleGolemInvestigate(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if event.NpcID != ffgBrokenGolem && event.NpcID != ffgPoweredGolem && event.NpcID != ffgGolemMulti {
		return false
	}
	stage := f.stage(p)
	if f.active(p) && stage >= ffgStagePowered {
		event.Handled = true
		if p.Location().Y < 8654 {
			p81Move(p, ffgPassageTile)
		} else {
			p81Move(p, ffgGolemTile)
		}
		return true
	}
	if stage < ffgStageTrolls || stage >= ffgStagePowered {
		return false
	}
	event.Handled = true
	if stage <= ffgStageGolem {
		f.speak(p, ffgCormacNPC, "the-way-under-ardeaglais-searching-the-golem")
	} else {
		f.speak(p, ffgCormacNPC, "the-way-under-ardeaglais-searching-the-golem-after-taking-the-dull-core")
	}
	return true
}

func (f *fallenFromGrace) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	action := strings.ToLower(event.Option)
	switch {
	case action == "inspect" && event.ItemID == ffgDullCore:
		event.Handled = true
		f.speak(p, ffgCormacNPC, "the-way-under-ardeaglais-inspecting-the-core")
	case action == "inspect" && event.ItemID == ffgAncientCore:
		event.Handled = true
		f.speak(p, ffgCormacNPC, "entering-ardeaglais-inpsecting-the-ancient-sunstone-core")
	case action == "destroy" && event.ItemID == ffgAncientCore && ffgHeld(p, ffgAncientCore):
		event.Handled = true
		f.breakAncientCore(p)
	case action == "read" && event.ItemID == ffgLetter:
		event.Handled = true
		if f.stage(p) == ffgStageAngel {
			f.quest.SetStage(p, ffgStageBody)
		}
		f.rt.openBook(p, "", bookPagesFromSpreads([]BookSpread{
			{{{Text: "Elessia's letter: she confesses"}, {Text: "her illness and madness, leaves"}, {Text: "the golem to defend the island,"}, {Text: "and begs forgiveness."}, {Text: ""}, {Text: "Dame Elessia"}}, {}},
		}), nil)
	case action == "read" && ffgReadMessages[event.ItemID] != "":
		event.Handled = true
		if event.ItemID == ffgNotebook {
			f.setFlag(p, ffgFlagKeenanBook)
		}
		p.SendMessage(ffgReadMessages[event.ItemID])
	}
}

func (f *fallenFromGrace) investigateGround(p *game.Player, itemID int) {
	switch itemID {
	case ffgHat:
		if !f.active(p) {
			p.SendMessage("Someone's left their hat here. How odd.")
			return
		}
		if f.stage(p) == ffgStageNotebook {
			f.quest.SetStage(p, ffgStageHat)
			f.speak(p, ffgCormacNPC, "following-the-trail-investigating-the-large-hat")
			return
		}
		f.speak(p, ffgCormacNPC, "following-the-trail-investigating-the-large-hat-again")
	case ffgJournal:
		p.SendMessage("Elessia's worn journal: she had been ill for some time, and feared what she was becoming.")
	}
}

func (f *fallenFromGrace) handleGroundClick(event *plugins.GroundItemClickEvent) bool {
	if event.GroundItemID != ffgHat && event.GroundItemID != ffgJournal {
		return false
	}
	event.Handled = true
	f.investigateGround(event.Player, event.GroundItemID)
	return true
}

func (f *fallenFromGrace) handleGroundPickup(event *plugins.GroundItemPickupEvent) {
	p := event.Player
	if event.GroundItemID == ffgHat || event.GroundItemID == ffgJournal {
		event.Handled = true
		f.investigateGround(p, event.GroundItemID)
		return
	}
	if event.GroundItemID == ffgWarningNote && f.active(p) {
		f.setFlag(p, ffgFlagNoteFound)
	}
}

// ---- cavern scene / deaths ----

func (f *fallenFromGrace) ensureScene(p *game.Player) {
	stage := f.stage(p)
	if !f.active(p) || (stage != ffgStageCavern && stage != ffgStageTrolls) {
		return
	}
	if !ffgCavernZone.contains(p.Location()) && stage != ffgStageCavern {
		return
	}
	f.mu.Lock()
	if f.scenes[p] != nil {
		f.mu.Unlock()
		return
	}
	scene := &ffgScene{}
	f.scenes[p] = scene
	f.mu.Unlock()
	scene.mortimer = p81SpawnOwner(f.api, ffgMortimerCut, ffgMortimerTile, p)
	if !f.hasFlag(p, ffgFlagTrolls) {
		left := max(0, 3-p81Attr(p, ffgTrollAttr))
		for i := 3 - left; i < 3; i++ {
			if npc := p81SpawnOwner(f.api, ffgTrollIDsList[i], ffgTrollSpawns[i], p); npc != nil {
				scene.trolls = append(scene.trolls, npc)
			}
		}
	}
}

func (f *fallenFromGrace) removeScene(p *game.Player) {
	f.mu.Lock()
	scene := f.scenes[p]
	delete(f.scenes, p)
	f.mu.Unlock()
	if scene == nil {
		return
	}
	if scene.mortimer != nil {
		f.api.RemoveNpc(scene.mortimer)
	}
	for _, troll := range scene.trolls {
		f.api.RemoveNpc(troll)
	}
}

func (f *fallenFromGrace) trollsDone(p *game.Player) {
	f.setFlag(p, ffgFlagTrolls)
	p.SendMessage("You notice the skeleton calling you over.")
	f.mu.Lock()
	scene := f.scenes[p]
	f.mu.Unlock()
	if scene != nil && scene.mortimer != nil {
		scene.mortimer.ForceChat("Hey! Come give me a hand over here.")
	}
}

func (f *fallenFromGrace) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	if ffgAngelIDs[event.NpcID] {
		if f.stage(p) == ffgStageCath {
			f.quest.SetStage(p, ffgStageAngel)
		}
		return
	}
	if !ffgTrollIDs[event.NpcID] {
		return
	}
	stage := f.stage(p)
	if (stage != ffgStageCavern && stage != ffgStageTrolls) || f.hasFlag(p, ffgFlagTrolls) {
		return
	}
	if !ffgCavernZone.contains(event.Location) {
		return
	}
	kills := p81Attr(p, ffgTrollAttr) + 1
	p.SetAttribute(ffgTrollAttr, kills)
	if kills >= 3 && stage == ffgStageTrolls {
		f.trollsDone(p)
	}
}

func (f *fallenFromGrace) answerCrystalDrop(payload any) {
	event, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || event.ItemID != ffgCrystal || event.Player == nil {
		return
	}
	owned := ffgHeld(event.Player, ffgCrystal) || k132aBanked(event.Player, ffgCrystal) ||
		upEquipped(event.Player, game.AmuletSlot) == ffgCrystal
	allowed := !owned
	event.Allowed = &allowed
}

// ---- stairs / zones / login ----

func (f *fallenFromGrace) climbIntoCathedral(p *game.Player) {
	if f.stage(p) == ffgStagePowered {
		if ffgHeld(p, ffgStairKey) {
			p81Delete(p, ffgStairKey, 1)
		}
		f.setFlag(p, ffgFlagKeyUsed)
		p.SendMessage("You unlock a hatch at the top of the staircase and climb up into the cathedral.")
		f.quest.SetStage(p, ffgStageCath)
		if ffgHeld(p, ffgDullCore) {
			p81Delete(p, ffgDullCore, 1)
		}
	}
	p81Move(p, ffgCathedralTile)
}

func (f *fallenFromGrace) handleLadders(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request.Player == nil || request.Handled {
		return
	}
	p := request.Player
	switch request.ObjectID {
	case ffgBasementStairs:
		if f.quest.IsComplete(p) || f.stage(p) < ffgStagePowered {
			return
		}
		request.Handled = true
		if f.stage(p) >= ffgStageCath || f.hasFlag(p, ffgFlagKeyUsed) || ffgHeld(p, ffgStairKey) {
			f.climbIntoCathedral(p)
			return
		}
		f.speak(p, ffgCormacNPC, "entering-ardeaglais-attempting-to-climb-the-stairs")
	case ffgCathedralStairs:
		if f.stage(p) < ffgStagePowered && !f.quest.IsComplete(p) {
			return
		}
		request.Handled = true
		p81Move(p, ffgBasementTile)
	}
}

func (f *fallenFromGrace) sendFlagVarps(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	cleared := 0
	if f.shortcutCleared(p) {
		cleared = 1
	}
	sender.SendVarbit(ffgShortcutVB, cleared)
	for _, entry := range ffgFlagVarbits {
		value := 0
		if f.hasFlag(p, entry.flag) {
			value = 1
		}
		sender.SendVarbit(entry.varbit, value)
	}
}

func (f *fallenFromGrace) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p81Attr(p, ffgVersionAttr) != 2 {
		migrated := map[int]int{1: 2, 2: 3, 6: 5, 7: 5, 8: 6, 9: 6, 10: 8, 11: 8, 12: 9, 13: 11, 14: 13, 17: 18, 18: 19}
		if next, ok := migrated[f.stage(p)]; ok {
			f.quest.SetStage(p, next)
		}
		p.SetAttribute(ffgVersionAttr, 2)
	}
	f.ensureHat(p)
	f.ensureScene(p)
	f.sendFlagVarps(p)
}

func (f *fallenFromGrace) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ffgStageComplete:
		return []string{
			"<str>Keenan went missing on Wyrmscraig, and Cormac asked me</str>",
			"<str>to find him. I followed his trail to the cathedral of</str>",
			"<str>Ardeaglais, where the Mad Angel had killed him.</str>",
			"<str>I defeated the angel, read Elessia's letter, and brought</str>",
			"<str>the news back to Cormac.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ffgStageBody:
		return []string{
			"<str>I found Keenan dead in Ardeaglais, killed by the Mad Angel,</str>",
			"<str>and defeated her. I should bring the news back to Cormac.</str>",
		}
	case stage >= ffgStageAngel:
		return []string{
			"The Mad Angel is dead. I should search <col=800000>Keenan's body</col>",
			"in the cathedral and then report back to Cormac.",
		}
	case stage >= ffgStageCath:
		return []string{
			"I have entered Ardeaglais. The <col=800000>Mad Angel</col> guards",
			"Keenan's body somewhere inside; I must defeat her.",
		}
	case stage >= ffgStagePowered:
		return []string{
			"<str>I powered the broken golem with my sunstone core and it moved</str>",
			"<str>aside. Through the crevice is the cathedral basement.</str>",
			"",
			"I should search the <col=800000>chest</col> below Ardeaglais and",
			"climb the stairs to the cathedral.",
		}
	case stage >= ffgStageGolem:
		return []string{
			"<str>Mortimer cleared the rockfall and introduced himself.</str>",
			"",
			"I took the dull core from the <col=800000>broken golem</col>; it",
			"needs a new <col=800000>sunstone core</col> to power it.",
		}
	case stage >= ffgStageTrolls:
		return []string{
			"<str>I met Mortimer, the oldest Slayer Master, trapped behind a</str>",
			"<str>rockfall in the cavern. The three nearby trolls are dead.</str>",
			"",
			"I should speak to <col=800000>Mortimer</col> again.",
		}
	case stage >= ffgStageCavern:
		return []string{
			"I have entered the caverns beneath Wyrmscraig.",
			"A talking skeleton asked me to deal with the three nearby",
			"<col=800000>mountain trolls</col>.",
		}
	case stage >= ffgStagePlan:
		return []string{
			"<str>Cormac told me the cathedral is home to the Mad Angel, and</str>",
			"<str>that I might get in through the caverns on the south side.</str>",
			"",
			"I should sail into the <col=800000>caverns</col> beneath Wyrmscraig.",
		}
	case stage >= ffgStageHat:
		return []string{
			"<str>I found what looks like Keenan's hat on the rocks south of</str>",
			"<str>the cathedral.</str>",
			"",
			"I should tell <col=800000>Cormac</col> what I found.",
		}
	case stage >= ffgStageNotebook:
		lines := []string{"<str>I followed Keenan's trail from the sunstone monolith.</str>", ""}
		switch {
		case ffgHeld(p, ffgSunstoneCore):
			lines = append(lines, "<str>I have a sunstone core ready for whatever it powers.</str>")
		case ffgHeld(p, ffgSunstone):
			lines = append(lines, "I should chisel the <col=800000>sunstone</col> into a core.")
		default:
			lines = append(lines, "I should mine the <col=800000>sunstone monolith</col> and chisel a core.")
		}
		return append(lines, "", "A trail of dust leads south from the monolith.")
	case stage >= ffgStageMuriel:
		return []string{
			"<str>Cormac asked me to find Keenan, who has gone missing.</str>",
			"",
			"Muriel said Keenan was obsessed with the",
			"<col=800000>sunstone monolith</col> in the mine.",
			"I should inspect it.",
		}
	case stage >= ffgStageStarted:
		return []string{
			"<str>I spoke to Cormac in Auchrie and agreed to help find Keenan.</str>",
			"",
			"I should ask his mother <col=800000>Muriel</col>, whose house is",
			"north-east of Cormac's hut.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Cormac</col>",
		"in <col=800000>Auchrie</col> on the island of Wyrmscraig.",
		"",
		"Requirements: 62 Sailing, 60 Crafting, 47 Runecraft, 53 Mining",
		"and completion of Pandemonium.",
	}
}

func (f *fallenFromGrace) grantReward(p *game.Player) {
	p.Skills().AddExperiences(game.SkillCrafting, 10000)
	p.Skills().AddExperiences(game.SkillSailing, 12500)
	p.Skills().AddExperiences(game.SkillMining, 5000)
	p.Skills().AddExperiences(game.SkillRunecrafting, 5000)
	if ffgHeld(p, ffgLetter) {
		p81Delete(p, ffgLetter, 1)
	}
}

func registerFallenFromGrace(rt *runtime, api *plugins.Api) *fallenFromGrace {
	f := &fallenFromGrace{rt: rt, api: api, scenes: map[*game.Player]*ffgScene{}}
	api.PersistAttribute(ffgFlagsAttr)
	api.PersistAttribute(ffgVersionAttr, 0)
	api.PersistAttribute(ffgTrollAttr, 0)
	api.PersistAttribute(ffgShortcutAttr, false)
	f.quest = rt.registerQuest(api, QuestDef{
		Key: "fallen_from_grace", Name: ffgPage,
		VarpID: ffgVarp, HasVarp: true,
		VarbitID: ffgVarbit, HasVarbit: true,
		StartedValue: intPtr(ffgStageStarted), CompletionValue: intPtr(ffgStageComplete),
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillSailing, Amount: 12500, Label: "Sailing"},
			{SkillID: game.SkillCrafting, Amount: 10000, Label: "Crafting"},
			{SkillID: game.SkillMining, Amount: 5000, Label: "Mining"},
			{SkillID: game.SkillRunecrafting, Amount: 5000, Label: "Runecraft"},
		},
		OtherRewards: []string{"Wyrmscraig Cathedral access", "Ability to craft golems"},
		RewardOrder:  []string{"other", "xp"},
		BuildJournal: f.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			f.grantReward(p)
		},
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", f.handleDialogueCondition)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-dialogue:line", f.handleLine)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		// The producer emits *game.Player; the map shape is
		// the older contract.
		switch event := payload.(type) {
		case *game.Player:
			if event != nil {
				f.sendFlagVarps(event)
			}
		case map[string]any:
			if p, ok := event["player"].(*game.Player); ok && p != nil {
				f.sendFlagVarps(p)
			}
		}
	})
	api.OnObjectInteraction(f.handleObjectInteraction)
	api.OnCustomEvent("madangel:cathedral-door", func(payload any) {
		if event, ok := payload.(*plugins.ObjectInteractionEvent); ok {
			f.handleObjectInteraction(event)
		}
	})
	api.OnCustomEvent("madangel:instance-variant", func(payload any) {
		if request, ok := payload.(map[string]any); ok {
			if p, ok := request["player"].(*game.Player); ok && f.active(p) && f.stage(p) >= ffgStageCath {
				request["variant"] = "quest"
				request["defeated"] = f.stage(p) >= ffgStageAngel
			}
		}
	})
	api.OnCustomEvent("madangel:pew-climb", func(payload any) {
		if request, ok := payload.(map[string]any); ok {
			if p, ok := request["player"].(*game.Player); ok && f.active(p) && f.stage(p) >= ffgStageCath {
				request["prompt"] = true
			}
		}
	})
	api.OnCustomEvent("npc-drops:quest-item", f.answerCrystalDrop)
	api.OnItemOnItem(f.handleItemOnItem, nil)
	api.OnItemOnObject(f.handleShortcutItem, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnNpc(f.handleItemOnNpc, nil)
	api.OnItemAction(f.handleItemAction)
	api.OnNpcInteraction("Broken golem", map[string]plugins.NpcInteractionHandler{
		"Investigate": f.handleGolemInvestigate,
	})
	api.OnNpcInteraction("Powered golem", map[string]plugins.NpcInteractionHandler{
		"Investigate": f.handleGolemInvestigate,
	})
	api.OnGroundItemClick([]int{ffgHat, ffgJournal}, 3, f.handleGroundClick)
	api.OnGroundItemPickup(f.handleGroundPickup)
	api.OnNpcDeath(f.handleNpcDeath)
	api.OnCustomEvent("ladders:climb", f.handleLadders)
	api.OnZoneEnter(ffgSurfaceZone.pluginZone(), func(event *plugins.ZoneEvent) {
		f.ensureHat(event.Player)
	})
	api.OnZoneEnter(ffgCavernZone.pluginZone(), func(event *plugins.ZoneEvent) {
		p := event.Player
		if !f.active(p) {
			return
		}
		f.ensureScene(p)
		if f.stage(p) >= ffgStagePowered {
			f.ensureBasementItems(p)
		}
	})
	api.OnZoneExit(ffgCavernZone.pluginZone(), func(event *plugins.ZoneEvent) {
		f.removeScene(event.Player)
	})
	api.OnCustomEvent("sailing:left", func(payload any) {
		if event, ok := payload.(game.SailingLeftPayload); ok &&
			event.Reason == game.LeaveDisembark && f.stage(event.Player) == ffgStageCavern &&
			ffgCavernZone.contains(event.Player.Location()) {
			f.ensureScene(event.Player)
			f.speak(event.Player, ffgMortimerCut, "the-way-under-ardeaglais-meeting-mortimer")
		}
	})
	api.OnPlayerLogin(f.handleLogin)
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		f.removeScene(event.Player)
	})
	return f
}
