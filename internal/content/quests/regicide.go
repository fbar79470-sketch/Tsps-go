package quests

import (
	"math"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Regicide (members), ported from Regicide.Quest.js
// (1,180 lines). The words come from the "Regicide"
// transcript page; this supplies the variant selector
// for King Lathas, the King's Messenger, Idris/Morvran/
// Essyllt, Lord Iorwerth, the Elf Tracker, General
// Hining, the Tyras guards, the Chemist and Arianwyn,
// the start hook, the prose-condition answers, the
// bomb-making hand-ins and the catapult that kills Tyras.
//
// Stages (varp 328): 1 King's message received, 2 spoken
// to Lathas, 3 met the scouts, 4 spoken to Iorwerth, 5
// tracker refused, 6 pendant shown, 7 footprints found,
// 8 tracker explained the forest, 9 guard defeated, 10
// camp found, 11 bomb book received, 12 Tyras killed, 13
// scroll from Iorwerth, 14 Arianwyn meeting, 15 complete.
// Rewards: 3 QP, 13,750 Agility XP, 15,000 coins, Arandar
// pass access.
//
// Gaps (upstream's, kept): the Regicide NPCs are not in
// the world spawns, so the King's Messenger is
// owner-spawned on login once Underground Pass is
// complete and Regicide has not started, and Idris (then
// Morvran and Essyllt) owner-spawn in Isafdar at stage 2;
// the fractionalising still is not simulated (a barrel of
// coal tar on the still gives naphtha directly); Arianwyn
// is met by talking to him rather than a zone ambush;
// completion happens on the hand-over message, so the
// king's remaining lines are skipped. The tripwire arrow
// traps send the sound, poison and the two delayed 5s;
// the arrow projectiles are not sent (no spotanim
// gameval seam). Underground Pass is not ported yet, so
// the messenger spawn fails closed until it registers
// (k132aQuestComplete reads the saved stage attribute).

const (
	regPage      = "Regicide"
	regStartHook = "quest:regicide:start"
	regVarp      = 328

	regStageReceivedMessage  = 1
	regStageSpokenLathas     = 2
	regStageSpokenScouts     = 3
	regStageSpokenIorwerth   = 4
	regStageSpokenTracker    = 5
	regStageShownPendant     = 6
	regStageFoundFootprints  = 7
	regStageSpokenTracker2   = 8
	regStageDefeatedGuard    = 9
	regStageEnteredCamp      = 10
	regStageSpokenIorwerth2  = 11
	regStageKilledTyras      = 12
	regStageReportedIorwerth = 13
	regStageSpokenArianwyn   = 14
	regStageComplete         = 15

	regKingsMessengerNPC = 3439
	regIdrisNPC          = 3414
	regEssylltNPC        = 3415
	regMorvranNPC        = 3416
	regElfTrackerNPC     = 8761
	regTyrasGuard5NPC    = 8762
	regChemistNPC        = 1146

	regKingsMessageItem     = 3206
	regIorwerthsMessageItem = 3207
	regCrystalPendantItem   = 3208
	regSulphurItem          = 3209
	regLimestoneItem        = 3211
	regQuicklimeItem        = 3213
	regPotOfQuicklimeItem   = 3214
	regGroundSulphurItem    = 3215
	regEmptyBarrelItem      = 3216
	regBarrelBombItem       = 3218
	regFusedBarrelBombItem  = 3219
	regBarrelOfCoalTarItem  = 3220
	regBarrelOfNaphthaItem  = 3221
	regNaphthaSulphurMix    = 3222
	regNaphthaQuicklimeMix  = 3223
	regStripOfClothItem     = 3224
	regCookedRabbitItem     = 3228
	regBigBookOfBangsItem   = 3230
	regScrollItem           = 3237
	regPestleAndMortarItem  = 233
	regPotItem              = 1931
	regTinderboxItem        = 590
	regBallOfWoolItem       = 1759
	regCoinsItem            = 995

	regDenseForest1      = 3937
	regDenseForest4      = 3998
	regSticksLoc         = 3922
	regIsafdarLogBalance = 3932
	regIorwerthLogBal    = 3931
	regWell1             = 4004
	regWell2             = 4005
	regHugeGate1         = 3944
	regHugeGate2         = 3945
	regCatapultLoc       = 3976
	regCoalTarLoc        = 3975
	regStillLoc          = 4026
	regFurnaceLoc        = 2030
	regSmallFurnaceLoc   = 3994
	regLoomLoc           = 787
	regFootprintsLoc     = 2004

	regGuardBribedAttr = "quest.regicide.guard_bribed"
	regScoutsLeaveTick = 50
)

var (
	regKingLathasNPCs  = map[int]bool{8046: true, 8842: true, 8843: true, 9005: true, 11022: true}
	regScoutNPCs       = map[int]bool{3414: true, 3415: true, 3416: true, 8869: true, 8870: true, 9149: true}
	regIorwerthNPCs    = map[int]bool{8758: true, 8873: true, 8874: true, 8875: true, 8876: true}
	regHiningNPCs      = map[int]bool{3437: true, 8944: true}
	regTyrasGuardNPCs  = map[int]bool{639: true, 1327: true, 3433: true, 3434: true, 3436: true, 8945: true, 8961: true, 8962: true, 8963: true, 8964: true}
	regArianwynNPCs    = map[int]bool{3432: true, 8866: true, 8867: true, 8868: true, 9014: true}
	regDenseForestLocs = map[int]bool{3937: true, 3938: true, 3939: true, 3998: true, 3999: true}
	regTripwireLocs    = map[int]bool{3920: true, 3921: true}
	regLeavesLocs      = map[int]bool{3923: true, 3924: true, 3925: true}
	regSulphurRocks    = map[int]bool{3962: true, 3963: true, 3964: true}
	regLimestoneRocks  = map[int]bool{11382: true, 11383: true, 11384: true}
)

type regicide struct {
	rt     *runtime
	api    *plugins.Api
	quest  *Quest
	random func() float64

	messengers map[*game.Player]*game.NPC
	scouts     map[*game.Player][]*game.NPC
}

func (r *regicide) stage(p *game.Player) int { return r.quest.GetStage(p) }

func (r *regicide) advance(p *game.Player, stage int) {
	if r.stage(p) < stage {
		r.quest.SetStage(p, stage)
	}
}

func regAgilityLevel(p *game.Player) int { return p.Skills().CurrentLevel(game.SkillAgility) }
func regCraftingLevel(p *game.Player) int {
	return p.Skills().CurrentLevel(game.SkillCrafting)
}

func (r *regicide) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= regStageComplete:
		return []string{
			"<str>I killed King Tyras with a bomb fired from his own catapult.</str>",
			"<str>I delivered Lord Iorwerth's message to King Lathas.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= regStageSpokenArianwyn:
		return []string{
			"Arianwyn showed me the truth behind Iorwerth's message.",
			"I must still deliver it to <col=800000>King Lathas</col> and act normal.",
		}
	case stage >= regStageReportedIorwerth:
		lines := []string{"I must take Lord Iorwerth's message to <col=800000>King Lathas</col>."}
		if !p81Has(p, regIorwerthsMessageItem, 1) {
			lines = append(lines, "I lost the message, Iorwerth will give me another copy.")
		}
		return lines
	case stage >= regStageKilledTyras:
		return []string{
			"The catapult bomb killed King Tyras.",
			"I should tell <col=800000>Lord Iorwerth</col>, then King Lathas.",
		}
	case stage >= regStageSpokenIorwerth2:
		lines := []string{"Lord Iorwerth has given me a book on explosives."}
		switch {
		case p81Has(p, regFusedBarrelBombItem, 1):
			lines = append(lines, "I have a fused barrel bomb ready for the catapult.")
		case p81Has(p, regBarrelBombItem, 1):
			lines = append(lines, "I need a strip of cloth to make a fuse for the barrel bomb.")
		case p81Has(p, regNaphthaQuicklimeMix, 1) || p81Has(p, regNaphthaSulphurMix, 1):
			lines = append(lines, "I need ground sulphur to finish the bomb.")
		case p81Has(p, regBarrelOfNaphthaItem, 1):
			lines = append(lines, "I need quicklime and ground sulphur, then a fuse.")
		case p81Has(p, regBarrelOfCoalTarItem, 1):
			lines = append(lines, "I should distil the coal tar in the fractionalising still.")
		default:
			lines = append(lines, "I need quicklime, sulphur and naphtha to make the bomb.")
		}
		return lines
	case stage >= regStageEnteredCamp:
		return []string{
			"I found Tyras's camp hidden in the woods; he is in his tent, well guarded.",
			"I should report back to <col=800000>Lord Iorwerth</col>.",
		}
	case stage >= regStageDefeatedGuard:
		return []string{"I fought off a Tyras guard in the undergrowth.", "His camp must be close."}
	case stage >= regStageSpokenTracker2:
		return []string{"The tracker showed me how to find gaps in the dense forest."}
	case stage >= regStageFoundFootprints:
		return []string{
			"I found tracks that lead into impassable woodland.",
			"The <col=800000>tracker</col> may know how to follow them.",
		}
	case stage >= regStageShownPendant:
		return []string{"I should search the west end of Tyras's old camp for signs of him."}
	case stage >= regStageSpokenTracker:
		if p81Has(p, regCrystalPendantItem, 1) {
			return []string{"I have Lord Iorwerth's pendant to prove I was sent."}
		}
		return []string{"The <col=800000>tracker</col> wants proof that Lord Iorwerth sent me."}
	case stage >= regStageSpokenIorwerth:
		return []string{
			"Lord Iorwerth's tracker waits at Tyras's old camp,",
			"south-east of the camp, north of the poisoned lake.",
		}
	case stage >= regStageSpokenScouts:
		return []string{"Elven scouts told me to speak with <col=800000>Lord Iorwerth</col>."}
	case stage >= regStageSpokenLathas:
		return []string{
			"King Lathas wants me to travel through the <col=800000>Well of Voyage</col>",
			"and kill his brother, King Tyras.",
			"Elves on the other side will help me.",
		}
	case stage >= regStageReceivedMessage:
		return []string{
			"A messenger gave me a summons from King Lathas.",
			"I should speak to him in <col=800000>Ardougne Castle</col>.",
		}
	}
	agility := "Level 56 Agility"
	if regAgilityLevel(p) >= 56 {
		agility = "<str>Level 56 Agility</str>"
	}
	crafting := "Level 10 Crafting"
	if regCraftingLevel(p) >= 10 {
		crafting = "<str>Level 10 Crafting</str>"
	}
	return []string{
		"I can start this quest by speaking to <col=800000>King Lathas</col>",
		"in <col=800000>Ardougne Castle</col>.",
		"",
		"This quest has the following requirements:",
		"Underground Pass",
		agility,
		crafting,
	}
}

// Which transcript variant each speaker plays, by stage.
func (r *regicide) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, r.stage(ctx.Player)
	variant := ""
	switch {
	case regKingLathasNPCs[npcID]:
		switch {
		case stage < regStageReceivedMessage:
			return nil
		case stage < regStageSpokenLathas:
			variant = "starting-off-talking-to-king-lathas"
		case stage < regStageReportedIorwerth:
			variant = "starting-off-talking-to-lathas-again"
		default:
			variant = "reporting-to-king-lathas-speaking-with-king-lathas"
		}
	case npcID == regKingsMessengerNPC:
		if stage != 0 {
			return nil
		}
		variant = "starting-off-message-from-the-king"
	case regScoutNPCs[npcID]:
		if stage != regStageSpokenLathas {
			return nil
		}
		variant = "entering-isafdar-encountering-idris-morvran-and-essyllt"
	case regIorwerthNPCs[npcID]:
		switch {
		case stage == regStageSpokenScouts:
			r.quest.SetStage(p, regStageSpokenIorwerth)
			variant = "entering-isafdar-speaking-with-lord-iorwerth"
		case stage == regStageSpokenIorwerth:
			variant = "entering-isafdar-talking-to-iorwerth-again"
		case stage == regStageSpokenTracker:
			variant = "tracking-tyras-camp-speaking-with-lord-iorwerth-again"
		case stage == regStageShownPendant || stage == regStageFoundFootprints:
			variant = "tracking-tyras-camp-speaking-with-lord-iorwerth-again-2"
		case stage >= regStageSpokenTracker2 && stage <= regStageEnteredCamp:
			variant = "making-a-bomb-speaking-with-lord-iorwerth"
		case stage == regStageSpokenIorwerth2:
			if p81Has(p, regBigBookOfBangsItem, 1) {
				variant = "making-a-bomb-speaking-with-lord-iorwerth-about-ingredients"
			} else {
				variant = "making-a-bomb-losing-the-book"
			}
		case stage == regStageKilledTyras:
			variant = "committing-regicide-reporting-to-lord-iorwerth"
		case stage == regStageReportedIorwerth && !p81Has(p, regIorwerthsMessageItem, 1):
			variant = "committing-regicide-losing-the-scroll"
		default:
			variant = "committing-regicide-talking-to-lord-iorwerth-again"
		}
	case npcID == regElfTrackerNPC:
		switch {
		case stage == regStageSpokenScouts:
			variant = "entering-isafdar-talking-to-the-elf-tracker-before-iorwerth"
		case stage == regStageSpokenIorwerth:
			// The tracker refuses; nothing else sets
			// "tracker refused", so this must.
			r.quest.SetStage(p, regStageSpokenTracker)
			variant = "tracking-tyras-camp-speaking-with-the-elf-tracker"
		case stage == regStageSpokenTracker:
			if p81Has(p, regCrystalPendantItem, 1) {
				variant = "tracking-tyras-camp-returning-to-the-elf-tracker"
			} else {
				variant = "tracking-tyras-camp-speaking-with-the-elf-tracker"
			}
		case stage == regStageShownPendant:
			variant = "tracking-tyras-camp-speaking-with-the-elf-tracker-again-before-finding-the-tracks"
		case stage == regStageFoundFootprints:
			r.quest.SetStage(p, regStageSpokenTracker2)
			variant = "tracking-tyras-camp-speaking-with-the-elf-tracker-again-after-finding-the-tracks"
		case stage == regStageSpokenTracker2 || stage == regStageDefeatedGuard:
			variant = "tracking-tyras-camp-speaking-with-the-elf-tracker-again-after-finding-the-tracks"
		case stage == regStageEnteredCamp:
			variant = "tracking-tyras-camp-returning-to-the-elf-tracker-after-finding-the-camp"
		case stage >= regStageKilledTyras:
			variant = "committing-regicide-talking-to-the-elf-tracker"
		default:
			return nil
		}
	case regHiningNPCs[npcID]:
		switch {
		case stage >= regStageKilledTyras:
			variant = "committing-regicide-talking-to-tyras-forces-after-killing-him-talking-to-general-hining"
		case stage == regStageEnteredCamp:
			variant = "tracking-tyras-camp-talking-to-general-hining"
		default:
			return nil
		}
	case npcID == regTyrasGuard5NPC:
		switch {
		case stage >= regStageKilledTyras:
			variant = "committing-regicide-talking-to-tyras-forces-after-killing-him-talking-to-the-catapult-guard"
		case stage == regStageSpokenIorwerth2 && p81Attr(p, regGuardBribedAttr) != 1:
			variant = "committing-regicide-bribing-the-guard"
		default:
			return nil
		}
	case regTyrasGuardNPCs[npcID]:
		if stage < regStageKilledTyras {
			return nil
		}
		variant = "committing-regicide-talking-to-tyras-forces-after-killing-him-talking-to-a-tyras-guard-in-the-camp"
	case npcID == regChemistNPC:
		if stage != regStageSpokenIorwerth2 {
			return nil
		}
		variant = "making-a-bomb-speaking-with-the-chemist"
	case regArianwynNPCs[npcID]:
		if stage != regStageReportedIorwerth {
			return nil
		}
		variant = "reporting-to-king-lathas-meeting-arianwyn"
	default:
		return nil
	}
	return p81Variant(regPage, variant)
}

func (r *regicide) isDialogueNPC(npcID int) bool {
	return regKingLathasNPCs[npcID] || npcID == regKingsMessengerNPC || regScoutNPCs[npcID] ||
		regIorwerthNPCs[npcID] || npcID == regElfTrackerNPC || regHiningNPCs[npcID] ||
		npcID == regTyrasGuard5NPC || regTyrasGuardNPCs[npcID] || npcID == regChemistNPC ||
		regArianwynNPCs[npcID]
}

// Answer the page's prose conditions, only for this
// quest's own NPCs.
func (r *regicide) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !r.isDialogueNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	full := p81FreeSlots(p) <= 0
	switch {
	case strings.Contains(value, "doesn't have enough inventory space") ||
		strings.Contains(value, "doesn't have any inventory space"):
		return p81Answer(full)
	case strings.Contains(value, "has enough inventory space") ||
		strings.Contains(value, "has inventory space"):
		return p81Answer(!full)
	case strings.Contains(value, "without a cooked rabbit"):
		return p81Answer(!p81Has(p, regCookedRabbitItem, 1))
	case strings.Contains(value, "with a cooked rabbit"):
		return p81Answer(p81Has(p, regCookedRabbitItem, 1))
	case strings.Contains(value, "doesn't have the scroll"):
		return p81Answer(!p81Has(p, regIorwerthsMessageItem, 1))
	case strings.Contains(value, "has the scroll"):
		return p81Answer(p81Has(p, regIorwerthsMessageItem, 1))
	}
	return nil
}

// Wiki: 56 Agility and 10 Crafting.
func (r *regicide) missingStartSkills(p *game.Player) []string {
	var missing []string
	if p.Skills().MaxLevel(game.SkillAgility) < 56 {
		missing = append(missing, "56 Agility")
	}
	if p.Skills().MaxLevel(game.SkillCrafting) < 10 {
		missing = append(missing, "10 Crafting")
	}
	return missing
}

func (r *regicide) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != regStartHook ||
		!regKingLathasNPCs[event.NPCID] {
		return
	}
	p := event.Player
	if r.stage(p) < regStageSpokenLathas {
		if missing := r.missingStartSkills(p); len(missing) > 0 {
			p.SendMessage("You need " + strings.Join(missing, " and ") + " to start this quest.")
			return
		}
		r.quest.SetStage(p, regStageSpokenLathas)
	}
}

// Message and action ids from the transcript drive the
// hand-ins and stages.
func (r *regicide) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "oJUE-4": // messenger scroll
		p81Grant(p, regKingsMessageItem)
		r.advance(p, regStageReceivedMessage)
		r.removeMessenger(p)
	case "Ru0gbO": // scouts kill Idris
		if r.stage(p) < regStageSpokenScouts {
			r.quest.SetStage(p, regStageSpokenScouts)
			r.scoutsKillIdris(p)
		}
		event.Handled = true
	case "Yq0Mj5": // pendant given
		p81Grant(p, regCrystalPendantItem)
	case "cZHYin": // show pendant
		r.advance(p, regStageShownPendant)
	case "YP6KIU": // footprints
		r.advance(p, regStageFoundFootprints)
	case "YFImo8": // book given
		p81Grant(p, regBigBookOfBangsItem)
		r.advance(p, regStageSpokenIorwerth2)
	case "GhpQNp": // book replaced
		p81Grant(p, regBigBookOfBangsItem)
	case "iCbSyT": // scroll given
		p81Grant(p, regIorwerthsMessageItem)
		r.advance(p, regStageReportedIorwerth)
	case "YGAr_i": // scroll replaced
		p81Grant(p, regIorwerthsMessageItem)
	case "cadgHq": // Arianwyn message
		r.advance(p, regStageSpokenArianwyn)
	case "HgxCWD": // king hand-over
		if regKingLathasNPCs[event.NPCID] {
			p81Delete(p, regIorwerthsMessageItem, 1)
			if !r.quest.IsComplete(p) {
				r.quest.Complete(p, CompleteOptions{})
			}
			event.Handled = true
			event.End = true
		}
	}
}

// Giving the guard the cooked rabbit distracts him from
// the catapult.
func (r *regicide) handleDialogueCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID != "lv8Qfz" {
		return
	}
	p := event.Player
	if p81Has(p, regCookedRabbitItem, 1) {
		p81Delete(p, regCookedRabbitItem, 1)
	}
	p.SetAttribute(regGuardBribedAttr, 1)
}

// --- Isafdar obstacles ---

func (r *regicide) crossDenseForest(event *plugins.ObjectInteractionEvent) {
	p, stage := event.Player, r.stage(event.Player)
	event.Handled = true
	if stage < regStageSpokenTracker2 {
		p.SendMessage("You can see no way to get past this.")
		return
	}
	if regAgilityLevel(p) < 56 {
		p.SendMessage("You need level 56 Agility to pass this.")
		return
	}
	if stage == regStageSpokenTracker2 {
		p.SendMessage("A Tyras guard spots you as you force your way through the dense forest!")
		r.quest.SetStage(p, regStageDefeatedGuard)
	} else if stage == regStageDefeatedGuard && event.ObjectID == regDenseForest4 {
		r.quest.SetStage(p, regStageEnteredCamp)
	}
	face, sizeX, sizeY := 0, 1, 1
	if event.Object != nil {
		face = event.Object.Face()
	}
	if event.Definition != nil {
		sizeX, sizeY = event.Definition.SizeX(), event.Definition.SizeY()
	}
	width, height := sizeX, sizeY
	if face%2 != 0 {
		width, height = sizeY, sizeX
	}
	loc, pos := event.Location, p.Location()
	x, y := pos.X, pos.Y
	// This cache placement opens onto the north-side path
	// only at these two collision-clear tiles.
	if loc.X == 2302 && loc.Y == 3214 && event.ObjectID == regDenseForest1 {
		if x < loc.X {
			x, y = 2305, 3213
		} else {
			x, y = 2301, 3215
		}
	} else if x < loc.X {
		x = loc.X + width
	} else if x >= loc.X+width {
		x = loc.X - 1
	} else if y < loc.Y {
		y = loc.Y + height
	} else {
		y = loc.Y - 1
	}
	p81Move(p, game.Location{X: x, Y: y, Z: pos.Z})
}

func (r *regicide) routeMeilyrDenseForest(event *plugins.ObjectRouteEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if regLeavesLocs[event.ObjectID] {
		if event.Object == nil {
			return
		}
		loc := event.Object.Location()
		bounds := r.leafTrapBounds(loc)
		from := event.SourceLocation
		clamp := func(v, lo, hi int) int { return max(lo, min(hi, v)) }
		var dest game.Location
		switch {
		case from.X < bounds[0]:
			dest = game.Location{X: bounds[0] - 1, Y: clamp(from.Y, bounds[2], bounds[3]), Z: from.Z}
		case from.X > bounds[1]:
			dest = game.Location{X: bounds[1] + 1, Y: clamp(from.Y, bounds[2], bounds[3]), Z: from.Z}
		case from.Y < bounds[2]:
			dest = game.Location{X: clamp(from.X, bounds[0], bounds[1]), Y: bounds[2] - 1, Z: from.Z}
		case from.Y > bounds[3]:
			dest = game.Location{X: clamp(from.X, bounds[0], bounds[1]), Y: bounds[3] + 1, Z: from.Z}
		default:
			return
		}
		event.Destination = &dest
		return
	}
	if event.ObjectID != regDenseForest1 || event.Object == nil ||
		event.Object.Location().X != 2302 || event.Object.Location().Y != 3214 {
		return
	}
	z := event.Object.Location().Z
	dest := game.Location{X: 2305, Y: 3213, Z: z}
	if event.SourceLocation.X < 2302 {
		dest = game.Location{X: 2301, Y: 3215, Z: z}
	}
	event.Destination = &dest
}

// The snag fires the wire's arrow traps: sound, then two
// 5 hits land 4 ticks later (captured ticks 157/161).
func (r *regicide) fireArrowTrap(p *game.Player, wire game.Location) {
	if sender := p81SenderOf(p); sender != nil {
		if trapID, ok := r.rt.gamevalID("loc", "regicide_trap_arrowtrip"); ok {
			animID, _ := r.rt.gamevalID("seq", "arrowtrip")
			for x := wire.X - 1; x <= wire.X+2; x++ {
				for y := wire.Y - 1; y <= wire.Y+2; y++ {
					sender.SendObjectAnimation(trapID, x, y, wire.Z, 10, 0, animID)
				}
			}
		}
		sender.SendSound(1360, 1, 20)
	}
	r.rt.p81Later("regicide:arrow-trap", 4, func() {
		if !p.IsRegistered() || p.GetCombat() == nil || p.GetCombat().HitQueue() == nil {
			return
		}
		p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(5, game.HitMaskRed),
			game.NewHitDamage(5, game.HitMaskRed),
		})
	})
}

// Wiki's chance chart is 31/256 at level 1, rising to
// 156/256 at level 99. A snag still crosses, poisons
// (severity 10) and fires the arrow traps.
func (r *regicide) stepOverTripwire(event *plugins.ObjectInteractionEvent) {
	if p81OptionOf(event) != "step-over" {
		return
	}
	p := event.Player
	event.Handled = true
	pos, loc := p.Location(), event.Location
	level := max(1, min(99, regAgilityLevel(p)))
	successChance := (31 + float64(level-1)*(156-31)/98) / 256
	snagged := r.random() >= successChance
	if snagged {
		p.SendMessage("You snag the trip wire as you step over it.")
		game.PoisonEntity(&p.Mobile, 10, 1)
	}
	face := 0
	if event.Object != nil {
		face = event.Object.Face()
	}
	span := 1
	if event.Definition != nil {
		span = event.Definition.SizeY()
	}
	dest := pos
	if face%2 == 0 { // cross on y
		if pos.Y > loc.Y {
			dest.Y = loc.Y - 1
		} else {
			dest.Y = loc.Y + span
		}
	} else {
		if pos.X > loc.X {
			dest.X = loc.X - 1
		} else {
			dest.X = loc.X + span
		}
	}
	p81Move(p, dest)
	if snagged {
		r.fireArrowTrap(p, loc)
	}
}

// leafTrapBounds flood-fills the leaf patch (max 25
// tiles, within 2 of the origin): [minX maxX minY maxY].
func (r *regicide) leafTrapBounds(origin game.Location) [4]int {
	manager := r.api.GetObjectManager()
	hasLeaves := func(x, y int) bool {
		if manager == nil {
			return x == origin.X && y == origin.Y
		}
		loc := game.Location{X: x, Y: y, Z: origin.Z}
		for _, object := range append(manager.ObjectsAt(loc), manager.MapObjectsAt(loc)...) {
			if object != nil && regLeavesLocs[object.ID()] {
				return true
			}
		}
		return false
	}
	queue := [][2]int{{origin.X, origin.Y}}
	visited := map[[2]int]bool{{origin.X, origin.Y}: true}
	var tiles [][2]int
	for i := 0; i < len(queue) && i < 25; i++ {
		x, y := queue[i][0], queue[i][1]
		if !hasLeaves(x, y) {
			continue
		}
		tiles = append(tiles, [2]int{x, y})
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			next := [2]int{x + d[0], y + d[1]}
			if visited[next] || absInt(next[0]-origin.X) > 2 || absInt(next[1]-origin.Y) > 2 {
				continue
			}
			visited[next] = true
			queue = append(queue, next)
		}
	}
	if len(tiles) == 0 {
		return [4]int{origin.X, origin.X, origin.Y, origin.Y}
	}
	bounds := [4]int{tiles[0][0], tiles[0][0], tiles[0][1], tiles[0][1]}
	for _, tile := range tiles {
		bounds[0] = min(bounds[0], tile[0])
		bounds[1] = max(bounds[1], tile[0])
		bounds[2] = min(bounds[2], tile[1])
		bounds[3] = max(bounds[3], tile[1])
	}
	return bounds
}

func (r *regicide) crossAgilityTrap(event *plugins.ObjectInteractionEvent, successChance func(int) float64, damage int, label string) {
	if p81OptionOf(event) != strings.ToLower(label) {
		return
	}
	p := event.Player
	event.Handled = true
	source := p.Location()
	if event.SourceLocation != nil {
		source = *event.SourceLocation
	}
	loc := event.Location
	level := max(1, min(99, regAgilityLevel(p)))
	if r.random() >= successChance(level) {
		hit := damage
		if regLeavesLocs[event.ObjectID] {
			hit = int(math.Floor(r.random()*float64(damage))) + 1
		}
		if p.GetCombat() != nil && p.GetCombat().HitQueue() != nil {
			p.GetCombat().HitQueue().AddPendingDamage(
				[]*game.HitDamage{game.NewHitDamage(hit, game.HitMaskRed)})
		}
		if regLeavesLocs[event.ObjectID] {
			p.SendMessage("You fall into the leaf trap and take damage.")
		} else {
			p.SendMessage("You fail to pass the trap and are knocked back.")
			dest := source
			switch {
			case source.X < loc.X:
				dest.X--
			case source.X > loc.X:
				dest.X++
			case source.Y < loc.Y:
				dest.Y--
			default:
				dest.Y++
			}
			p81Move(p, dest)
		}
		return
	}
	bounds := [4]int{loc.X, loc.X, loc.Y, loc.Y}
	if regLeavesLocs[event.ObjectID] {
		bounds = r.leafTrapBounds(loc)
	}
	dest := source
	switch {
	case source.X < bounds[0]:
		dest.X = bounds[1] + 1
	case source.X > bounds[1]:
		dest.X = bounds[0] - 1
	case source.Y < bounds[2]:
		dest.Y = bounds[3] + 1
	case source.Y > bounds[3]:
		dest.Y = bounds[2] - 1
	default:
		p.SendMessage("Stand beside the near edge of the trap before trying to cross it.")
		return
	}
	p81Move(p, dest)
}

func (r *regicide) jumpLeaves(event *plugins.ObjectInteractionEvent) {
	r.crossAgilityTrap(event, func(agility int) float64 {
		return math.Round(181+float64(agility-1)*75/98) / 256
	}, 18, "Jump")
}

func (r *regicide) passSticks(event *plugins.ObjectInteractionEvent) {
	r.crossAgilityTrap(event, func(agility int) float64 {
		return math.Round(31+float64(agility-1)*125/98) / 256
	}, 8, "Pass")
}

// Cache log endpoints connect the forest banks; land
// outside their collision.
func (r *regicide) crossIsafdarLogBalance(event *plugins.ObjectInteractionEvent) {
	p, loc := event.Player, event.Location
	if event.ObjectID == regIorwerthLogBal {
		if loc.Z != 0 || loc.Y != 3237 || (loc.X != 2197 && loc.X != 2201) ||
			(event.HasOption && strings.ToLower(event.Option) != "cross") {
			return
		}
		event.Handled = true
		if regAgilityLevel(p) < 45 {
			p.SendMessage("You need an Agility level of 45 to cross this log balance.")
			return
		}
		p.PerformAnimation(762, 0)
		if loc.X == 2197 {
			p81Move(p, game.Location{X: 2201, Y: 3236, Z: 0})
		} else {
			p81Move(p, game.Location{X: 2197, Y: 3238, Z: 0})
		}
		return
	}
	if loc.Z != 0 || loc.Y != 3250 || (loc.X != 2259 && loc.X != 2263) ||
		(event.HasOption && strings.ToLower(event.Option) != "cross") {
		return
	}
	event.Handled = true
	sourceX := p.Location().X
	if event.SourceLocation != nil {
		sourceX = event.SourceLocation.X
	}
	destX := 2262
	switch {
	case loc.X == 2259 && sourceX > loc.X:
		destX = 2258
	case loc.X == 2259:
		destX = 2259
	case sourceX < loc.X:
		destX = 2264
	}
	p.PerformAnimation(762, 0)
	p81Move(p, game.Location{X: destX, Y: 3250, Z: 0})
}

func (r *regicide) inspectFootprints(event *plugins.ObjectInteractionEvent) {
	p, stage := event.Player, r.stage(event.Player)
	event.Handled = true
	switch {
	case stage < regStageShownPendant:
		p.SendMessage("You are unable to make anything of the markings.")
	case stage >= regStageFoundFootprints:
		p.SendMessage("I know where those tracks lead.")
	default:
		if !r.rt.startTranscript(p, regElfTrackerNPC, regPage,
			"tracking-tyras-camp-finding-the-tracks", nil) {
			p.SendMessage("You try to follow the footprints but they lead into impassable woodland.")
		}
		r.quest.SetStage(p, regStageFoundFootprints)
	}
}

func (r *regicide) climbWell(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	// Once complete, the shared captured loc route owns
	// the well (the Underground Pass connection).
	if r.stage(p) < regStageReceivedMessage || r.quest.IsComplete(p) {
		return
	}
	event.Handled = true
	p.SendMessage("You climb into the well..")
	dest := game.Location{X: 2343, Y: 9622, Z: 0}
	if p.Location().Y > 9000 {
		dest = game.Location{X: 2312, Y: 3216, Z: 0}
	}
	p81Move(p, dest)
	r.ensureIdris(p, dest)
}

func (r *regicide) passArandarGate(event *plugins.ObjectInteractionEvent) {
	p, loc := event.Player, event.Location
	event.Handled = true
	if r.stage(p) < regStageReportedIorwerth {
		p.SendMessage("No human may enter Tirannwn. Unless you have the proper documentation, sealed by one of the great houses.")
		return
	}
	p.SendMessage("The guards recognise Lord Iorwerth's seal and let you pass.")
	sourceY := p.Location().Y
	if event.SourceLocation != nil {
		sourceY = event.SourceLocation.Y
	}
	destY := loc.Y - 2
	if sourceY < loc.Y {
		destY = loc.Y + 2
	}
	pos := p.Location()
	p81Move(p, game.Location{X: pos.X, Y: destY, Z: pos.Z})
}

func (r *regicide) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == regWell1 || event.ObjectID == regWell2:
		r.climbWell(event)
	case event.ObjectID == regHugeGate1 || event.ObjectID == regHugeGate2:
		r.passArandarGate(event)
	case event.ObjectID == regFootprintsLoc:
		r.inspectFootprints(event)
	case regDenseForestLocs[event.ObjectID]:
		r.crossDenseForest(event)
	case regTripwireLocs[event.ObjectID]:
		r.stepOverTripwire(event)
	case regLeavesLocs[event.ObjectID]:
		r.jumpLeaves(event)
	case event.ObjectID == regIsafdarLogBalance || event.ObjectID == regIorwerthLogBal:
		r.crossIsafdarLogBalance(event)
	case event.ObjectID == regSticksLoc:
		r.passSticks(event)
	case regSulphurRocks[event.ObjectID]:
		event.Handled = true
		p81Give(p, regSulphurItem, 1)
		p.SendMessage("You break off a piece of the formation.")
	case regLimestoneRocks[event.ObjectID]:
		event.Handled = true
		p81Give(p, regLimestoneItem, 1)
		p.SendMessage("You mine some limestone.")
	case event.ObjectID == regCoalTarLoc:
		event.Handled = true
		p.SendMessage("I need something to hold the coal tar.")
	}
}

func (r *regicide) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	swap := func(from, to int, message string) {
		event.Handled = true
		p81Delete(p, from, 1)
		p81Give(p, to, 1)
		p.SendMessage(message)
	}
	switch {
	case event.ItemID == regEmptyBarrelItem && event.ObjectID == regCoalTarLoc:
		swap(regEmptyBarrelItem, regBarrelOfCoalTarItem, "You fill the barrel with tar.")
	case event.ItemID == regBarrelOfCoalTarItem && event.ObjectID == regStillLoc:
		swap(regBarrelOfCoalTarItem, regBarrelOfNaphthaItem, "You distil the coal tar in the still.")
	case event.ItemID == regLimestoneItem &&
		(event.ObjectID == regFurnaceLoc || event.ObjectID == regSmallFurnaceLoc):
		event.Handled = true
		if r.stage(p) < regStageSpokenIorwerth2 {
			p.SendMessage("I see no reason to put this in the furnace.")
			return
		}
		swap(regLimestoneItem, regQuicklimeItem,
			"You put the limestone in the furnace and retrieve a block of quicklime.")
	case event.ItemID == regBallOfWoolItem && event.ObjectID == regLoomLoc:
		event.Handled = true
		if regCraftingLevel(p) < 10 {
			p.SendMessage("You need level 10 Crafting to make that.")
			return
		}
		if !p81Has(p, regBallOfWoolItem, 4) {
			p.SendMessage("You don't have enough balls of wool to weave a strip of cloth.")
			return
		}
		p81Delete(p, regBallOfWoolItem, 4)
		p81Give(p, regStripOfClothItem, 1)
		p.SendMessage("You weave the balls of wool into a strip of cloth.")
	case event.ItemID == regFusedBarrelBombItem && event.ObjectID == regCatapultLoc:
		event.Handled = true
		if r.stage(p) != regStageSpokenIorwerth2 {
			p.SendMessage("I think I've done enough damage with that.")
			return
		}
		if p81Attr(p, regGuardBribedAttr) != 1 {
			if !r.rt.startTranscript(p, regTyrasGuard5NPC, regPage,
				"committing-regicide-trying-to-use-the-catapult-before-distracting-the-guard", nil) {
				p.SendMessage("Oi! Don't mess with that.")
			}
			return
		}
		if !p81Has(p, regTinderboxItem, 1) {
			p.SendMessage("You need a tinderbox to light the fuse.")
			return
		}
		p81Delete(p, regFusedBarrelBombItem, 1)
		p.SendMessage("You load the barrel bomb into the catapult and light the fuse...")
		p.SendMessage("The burning barrel arcs through the air and explodes on King Tyras's tent!")
		r.quest.SetStage(p, regStageKilledTyras)
	}
}

// The bomb recipe: grind, mix, seal, fuse.
func (r *regicide) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	pair := func(x, y int) bool { return (a == x && b == y) || (a == y && b == x) }
	mix := func(x, y, out int, messages ...string) {
		event.Handled = true
		p81Delete(p, x, 1)
		p81Delete(p, y, 1)
		p81Give(p, out, 1)
		for _, message := range messages {
			p.SendMessage(message)
		}
	}
	switch {
	case pair(regPestleAndMortarItem, regSulphurItem):
		event.Handled = true
		p81Delete(p, regSulphurItem, 1)
		p81Give(p, regGroundSulphurItem, 1)
		p.SendMessage("You grind the sulphur into a fine dust.")
	case pair(regPestleAndMortarItem, regQuicklimeItem):
		event.Handled = true
		if !p81Has(p, regPotItem, 1) {
			p.SendMessage("You burn yourself on the caustic dust before spilling it on the ground.")
			p.SendMessage("Maybe you need something to store it in.")
			return
		}
		mix(regQuicklimeItem, regPotItem, regPotOfQuicklimeItem,
			"You grind the quicklime to dust and store it in a pot.")
	case pair(regBarrelOfNaphthaItem, regPotOfQuicklimeItem):
		mix(regBarrelOfNaphthaItem, regPotOfQuicklimeItem, regNaphthaQuicklimeMix,
			"You mix the quicklime dust into the naphtha.")
	case pair(regBarrelOfNaphthaItem, regGroundSulphurItem):
		mix(regBarrelOfNaphthaItem, regGroundSulphurItem, regNaphthaSulphurMix,
			"You mix the sulphur dust into the naphtha.")
	case pair(regNaphthaQuicklimeMix, regGroundSulphurItem):
		mix(regNaphthaQuicklimeMix, regGroundSulphurItem, regBarrelBombItem,
			"You mix the sulphur dust into the naphtha and seal the barrel.",
			"Now you just need to make a fuse for it.")
	case pair(regNaphthaSulphurMix, regPotOfQuicklimeItem):
		mix(regNaphthaSulphurMix, regPotOfQuicklimeItem, regBarrelBombItem,
			"You mix the quicklime dust into the naphtha and seal the barrel.",
			"Now you just need to make a fuse for it.")
	case pair(regBarrelBombItem, regStripOfClothItem):
		mix(regBarrelBombItem, regStripOfClothItem, regFusedBarrelBombItem,
			"You stuff cloth through a hole in the barrel to make a fuse.")
	}
}

// --- messenger + scouts ---

func (r *regicide) removeMessenger(p *game.Player) {
	if npc := r.messengers[p]; npc != nil && npc.IsRegistered() {
		r.api.RemoveNpc(npc)
	}
	delete(r.messengers, p)
}

func regScoutsInIsafdar(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= 2180 && loc.X <= 2330 && loc.Y >= 3130 && loc.Y <= 3260
}

func (r *regicide) spawnScout(p *game.Player, id int, at game.Location, dx, dy int) *game.NPC {
	return p81SpawnOwner(r.api, id, game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z}, p)
}

func (r *regicide) removeScouts(p *game.Player) {
	for _, npc := range r.scouts[p] {
		if npc != nil && npc.IsRegistered() {
			r.api.RemoveNpc(npc)
		}
	}
	delete(r.scouts, p)
}

// Idris appears a few tiles west of a stage-2 player
// arriving in the forest.
func (r *regicide) ensureIdris(p *game.Player, at game.Location) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	if r.stage(p) != regStageSpokenLathas || r.scouts[p] != nil || !regScoutsInIsafdar(at) {
		return
	}
	if idris := r.spawnScout(p, regIdrisNPC, at, -3, 0); idris != nil {
		r.scouts[p] = []*game.NPC{idris}
	}
}

// Morvran and Essyllt arrive and kill Idris; they leave
// a while after the briefing.
func (r *regicide) scoutsKillIdris(p *game.Player) {
	r.removeScouts(p)
	at := p.Location()
	var scouts []*game.NPC
	for _, spawn := range []struct{ id, dx, dy int }{
		{regMorvranNPC, -1, 1}, {regEssylltNPC, -1, -1},
	} {
		if npc := r.spawnScout(p, spawn.id, at, spawn.dx, spawn.dy); npc != nil {
			scouts = append(scouts, npc)
		}
	}
	r.scouts[p] = scouts
	r.rt.p81Later(scouts, regScoutsLeaveTick, func() {
		if len(r.scouts[p]) == len(scouts) && (len(scouts) == 0 || r.scouts[p][0] == scouts[0]) {
			r.removeScouts(p)
		}
	})
}

func (r *regicide) ensureMessenger(p *game.Player) {
	if p == nil || p.IsPlayerBot() || r.stage(p) != 0 {
		return
	}
	if !k132aQuestComplete(r.rt, p, "underground_pass") || r.messengers[p] != nil {
		return
	}
	pos := p.Location()
	npc := r.api.SpawnNpc(regKingsMessengerNPC, game.Location{X: pos.X + 1, Y: pos.Y, Z: pos.Z}, p)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(2)
	}
	r.messengers[p] = npc
}

func (r *regicide) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	r.removeMessenger(event.Player)
	r.removeScouts(event.Player)
}

func (r *regicide) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	r.rt.refreshQuestList(event.Player, false)
	r.ensureMessenger(event.Player)
	r.ensureIdris(event.Player, event.Player.Location())
}

func registerRegicide(rt *runtime, api *plugins.Api) *regicide {
	r := &regicide{
		rt: rt, api: api,
		random:     func() float64 { return float64(p81RandInt(1<<30)) / float64(1<<30) },
		messengers: map[*game.Player]*game.NPC{},
		scouts:     map[*game.Player][]*game.NPC{},
	}
	api.PersistAttribute(regGuardBribedAttr)
	r.quest = rt.registerQuest(api, QuestDef{
		Key: "regicide", Name: regPage, VarpID: regVarp, HasVarp: true,
		StartedValue: intPtr(regStageReceivedMessage), CompletionValue: intPtr(regStageComplete),
		QuestPoints:     3,
		XPRewards:       []XPReward{{SkillID: game.SkillAgility, Amount: 13750, Label: "Agility"}},
		RewardItemID:    intPtr(regCoinsItem),
		RewardItemLabel: "15,000 Coins",
		ScrollItemID:    intPtr(regScrollItem),
		OtherRewards:    []string{"Access to the Arandar pass"},
		BuildJournal:    r.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillAgility, 13750)
			// registerQuest adds the one coin that makes
			// the reward 15,000.
			p81Give(p, regCoinsItem, 14999)
		},
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", r.handleDialogueCondition)
	api.OnObjectInteraction(r.handleObjectInteraction)
	api.OnObjectRoute(r.routeMeilyrDenseForest)
	noted := false
	api.OnItemOnObject(r.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(r.handleItemOnItem, nil)
	api.OnPlayerLogout(r.handleLogout)
	api.OnPlayerLogin(r.handleLogin)
	return r
}
