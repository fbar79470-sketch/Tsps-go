package quests

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/smithing"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Between a Rock... (members), ported from
// BetweenARock.Quest.js (1,194 lines).
//
// The words come from the "Between a Rock..." transcript page;
// this file supplies the variant selector for Dondakan, the
// Dwarven Engineer, Rolad, Khorvak and the Librarian, the
// prose-condition answers for the page-finding, schematic and
// Arzinian-mine branches, the page drops (scorpions, mine
// cart, ore rocks), the golden cannonball, the gold helmet and
// assembled schematic, the shot into Dondakan's mine and the
// Arzinian Avatar fight.
//
// Stage varbit: 299 "dwarfrock_quest" (varp 433
// "dwarfrock_main", bits 0-7). The spawned Dondakan (npc 6262)
// is a varbit-299 transform into 4890/4891, whose dialogue
// index points at this page; the values are Quest Helper's
// stage steps (10,20,...,100). Sibling bits of varp 433 are
// mirrored where the cache reads them: 300
// dwarfrock_lookingforinfo, 301 dwarfrock_gold_cannonball, 305
// dwarfrock_schematics_solved, 308 dwarfrock_inside_visited,
// 313 dwarfrock_fired_gold_cannonball.
//
// Stages (varbit 299): 10 started (Dondakan told me to
// research the rock), 20 the Dwarven Engineer sent me to
// Rolad, 30 Rolad lost his book's pages; find them in the
// Dwarven Mine, 40 I have the Dwarven lore book and should
// read it, 50 read; return to Dondakan with a gold bar, 60
// Dondakan wants a golden cannonball (gold bar shown), 70 the
// cannonball went through; he wants schematics + golden
// helmet, 80 gathering/assembling the four schematics; then
// get fired in, 90 inside the rock; mine gold, kill the
// Arzinian Avatar, 100 complete. nativeProgress: 90 fights the
// Avatar, 100 returns to Dondakan; cache DB completes at 110.
// Durable stage 100 already means the reward was paid, so old
// saves keep that meaning.
//
// Requirements: 50 Smithing, 40 Mining, 30 Defence, Dwarf
// Cannon and Fishing Contest.
//
// Rewards: 2 Quest Points, 5,000 Defence, Mining and Smithing
// XP, a rune pickaxe and a gold helmet (the helmet is smithed
// during the quest; the scroll labels both).
//
// Gaps/approximations (upstream's own, kept):
//   - The three book pages stay separate items; the combined
//     "Pages" items (4572/4573) are never created. The page-3
//     rock drop and page-1 scorpion drop are guaranteed on the
//     first success (the wiki says they may take several
//     attempts); when the inventory is full the page is dropped
//     on the ground as the transcript says.
//   - The schematic-assembly puzzle interface is not simulated:
//     "Assemble" on a schematic part consumes all four parts
//     and grants the assembled schematic.
//   - The gold helmet and golden cannonball are made with
//     direct messages ("Assemble"/use gold bar on anvil/
//     furnace); the cache's smithing/smelting interfaces have
//     no Between a Rock recipes, so this is the documented
//     fallback.
//   - The cutscene has no scenes: choosing "Yes." on "Skip
//     cutscene?" fires the player immediately; the
//     "between-a-rock-golden-helmet-timer" and
//     "between-a-rock-randomly-while-mining-gold" page variants
//     are replayed as messages (an 8-minute area timer in
//     Dondakan's mine) and the mining taunts are skipped. The
//     Avatar's health regeneration without enough gold ore is
//     not simulated (it only changes the spawned level).
//   - The post-quest granite-boot haggling uses an input step
//     the runtime cannot run, so only the wear/not-wear
//     branches answer.

const (
	btarPage      = "Between a Rock..."
	btarStartHook = "quest:between-a-rock:start"

	btarDondakan   = 4890
	btarDondakan2  = 4891
	btarDondakan3  = 4892
	btarEngineer   = 4893
	btarRolad      = 4894
	btarKhorvak    = 4895
	btarLibrarian  = 2370
	btarBeing      = 1236
	btarScorpion   = 3024 // the level-14 Dwarven Mine scorpions
	btarAvatarStr  = 1227
	btarAvatarStr2 = 1228 // level 125
	btarAvatarStr3 = 1229 // level 75
	btarAvatarRng  = 1230
	btarAvatarRng2 = 1231 // level 125
	btarAvatarRng3 = 1232 // level 75
	btarAvatarMag  = 1233
	btarAvatarMag2 = 1234 // level 125
	btarAvatarMag3 = 1235 // level 75

	btarLoreBook       = 4568
	btarPage1          = 4569
	btarPage2          = 4570
	btarPage3          = 4571
	btarBaseSchematic  = 4574
	btarSchemDondakan  = 4575
	btarSchemEngineer  = 4576
	btarSchemKhorvak   = 4577
	btarSchemAssembled = 4578
	btarGoldHelmet     = 4567
	btarGoldCannonball = 4579
	btarGoldBar        = 2357
	btarGoldOre        = 444
	btarPerfectGoldBar = 2365
	btarAmmoMould      = 4
	btarDoubleMould    = 27012
	btarHammer         = 2347
	btarDwarvenStout   = 1913
	btarRunePickaxe    = 1275
	btarGraniteBoots   = 21643

	btarBookMineCart = 6045 // the Dwarven Mine book cart

	btarVarp              = 433 // "dwarfrock_main"
	btarVarbitStage       = 299 // dwarfrock_quest, bits 0-7
	btarVarbitLooking     = 300
	btarVarbitGoldBall    = 301 // the gold bar has been shown to Dondakan
	btarVarbitSolved      = 305
	btarVarbitInside      = 308
	btarVarbitFired       = 313
	btarStageStarted      = 10
	btarStageEngineer     = 20
	btarStagePages        = 30
	btarStageBook         = 40
	btarStageDondakanBook = 50
	btarStageGold         = 60
	btarStageSchematics   = 70
	btarStageAssemble     = 80
	btarStageMine         = 90
	btarStageComplete     = 100
	btarGoldShownAttr     = "quest.between_a_rock.gold-shown"
	btarSolvedAttr        = "quest.between_a_rock.schematics-solved"
	btarInsideAttr        = "quest.between_a_rock.inside"
	btarFiredAttr         = "quest.between_a_rock.fired-cannonball"
	btarAvatarKilledAttr  = "quest.between_a_rock.avatar-killed"
	btarMineTicksAttr     = "quest.between_a_rock.mine-ticks"
	btarPresetText        = "Preset items cannot be used for this."
)

var (
	btarDondakanIDs = map[int]bool{btarDondakan: true, btarDondakan2: true, btarDondakan3: true}
	btarAvatarIDs   = map[int]bool{
		btarAvatarStr: true, btarAvatarStr2: true, btarAvatarStr3: true,
		btarAvatarRng: true, btarAvatarRng2: true, btarAvatarRng3: true,
		btarAvatarMag: true, btarAvatarMag2: true, btarAvatarMag3: true,
	}
	btarPageItems      = []int{btarPage1, btarPage2, btarPage3}
	btarSchematicParts = map[int]bool{
		btarBaseSchematic: true, btarSchemDondakan: true,
		btarSchemEngineer: true, btarSchemKhorvak: true,
	}
	btarFlameObjs = map[int]bool{5979: true, 5980: true}
	btarRockObjs  = map[int]bool{
		11360: true, 11361: true, // tin rocks
		11362: true, 11363: true, // clay rocks
		11364: true, 11365: true, // iron rocks
		10943: true, 11161: true, // copper rocks
	}
	btarMineLanding  = game.Location{X: 2364, Y: 4944, Z: 0}
	btarDondakanTile = game.Location{X: 2824, Y: 10168, Z: 0}
	btarAvatarTile   = game.Location{X: 2375, Y: 4952, Z: 0}
	// The Dwarven Mine (scorpions, book cart, tin/clay/copper/
	// iron rocks): x 2960-3070, y 9690-9860.
	btarDwarvenMine = [4]int{2960, 3070, 9690, 9860}
	// Dondakan's mine ends before map square 38: that square
	// holds the Recruitment Drive rooms.
	btarArzinianMine = [4]int{2300, 2431, 4920, 5010}
	// The wiki golden-helmet warning messages, by tick spent
	// inside the rock.
	btarHelmetTimer = []struct {
		at      int
		message string
	}{
		{100, "The helmet seems to become even heavier"},
		{250, "You feel a headache coming on... oh wait, it's just your helmet."},
		{400, "You feel like you're being pushed into the ground by the weight of the golden helmet."},
		{500, "You stumble and nearly fall. You can only keep this  helmet on for a few more minutes!"},
		{600, "You fight the urge to take off your helmet. It's getting harder and harder to resist!"},
		{700, "You don't think you can keep on this helmet  for more than a minute. Whatever you want to accomplish here, do it fast!"},
		{750, "Must... not... take... off... helmet!"},
		{775, "The weight of the helmet is becoming unbearable. You can't keep it on for more than a few seconds now!"},
	}
	btarOreBarName = regexp.MustCompile(`(?i)ore|bar`)
)

type betweenARock struct {
	rt      *runtime
	api     *plugins.Api
	quest   *Quest
	avatars map[*game.Player]*game.NPC
	// Players whose next mining success may yield Rolad's
	// third page.
	pendingPage map[*game.Player]bool
}

func (b *betweenARock) stageOf(p *game.Player) int { return b.quest.GetStage(p) }

func btarHasSpace(p *game.Player) bool { return p81FreeSlots(p) > 0 }

func btarWearing(p *game.Player, slot, itemID int) bool {
	return p.Equipment() != nil && p.Equipment().ItemAt(slot).ID() == itemID
}

func btarWearingHelmet(p *game.Player) bool {
	return btarWearing(p, game.HeadSlot, btarGoldHelmet)
}

func btarGoldOreCount(p *game.Player) int {
	if p.Inventory() == nil {
		return 0
	}
	return p.Inventory().GetAmount(btarGoldOre)
}

func btarInBounds(p *game.Player, bounds [4]int) bool {
	loc := p.Location()
	return loc.X >= bounds[0] && loc.X <= bounds[1] &&
		loc.Y >= bounds[2] && loc.Y <= bounds[3]
}

func btarPageCount(p *game.Player) int {
	count := 0
	for _, itemID := range btarPageItems {
		if p81Has(p, itemID, 1) {
			count++
		}
	}
	return count
}

func btarHasAllParts(p *game.Player) bool {
	for itemID := range btarSchematicParts {
		if !p81Has(p, itemID, 1) {
			return false
		}
	}
	return true
}

func btarHasAnyPart(p *game.Player) bool {
	for itemID := range btarSchematicParts {
		if p81Has(p, itemID, 1) {
			return true
		}
	}
	return false
}

func (b *betweenARock) avatarKilled(p *game.Player) bool {
	return p81Flag(p, btarAvatarKilledAttr)
}

func btarHighestCombatStat(p *game.Player) string {
	skills := p.Skills()
	melee := max(skills.MaxLevel(game.SkillAttack), skills.MaxLevel(game.SkillStrength))
	ranged := skills.MaxLevel(game.SkillRanged)
	magic := skills.MaxLevel(game.SkillMagic)
	if melee >= ranged && melee >= magic {
		return "melee"
	}
	if ranged >= magic {
		return "ranged"
	}
	return "magic"
}

func (b *betweenARock) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	send := func(varbit int, on bool) {
		value := 0
		if on {
			value = 1
		}
		sender.SendVarbit(varbit, value)
	}
	send(btarVarbitLooking, b.stageOf(p) >= btarStageStarted)
	send(btarVarbitGoldBall, p81Flag(p, btarGoldShownAttr))
	send(btarVarbitSolved, p81Flag(p, btarSolvedAttr))
	send(btarVarbitInside, p81Flag(p, btarInsideAttr))
	send(btarVarbitFired, p81Flag(p, btarFiredAttr))
}

func (b *betweenARock) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	// Logging out inside the rock exits the mine; drop the
	// timer and the spawn.
	if !btarInBounds(p, btarArzinianMine) {
		p.SetAttribute(btarInsideAttr, false)
		p.SetAttribute(btarMineTicksAttr, 0)
		b.removeAvatar(p)
	}
	b.syncVarbits(p)
}

func (b *betweenARock) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		b.syncVarbits(p)
	}
}

// ---- variant selection ----

func (b *betweenARock) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	var variant string
	switch {
	case btarDondakanIDs[ctx.NpcID]:
		variant = b.selectDondakanVariant(p)
	case ctx.NpcID == btarEngineer:
		variant = b.selectEngineerVariant(p)
	case ctx.NpcID == btarRolad:
		variant = b.selectRoladVariant(p)
	case ctx.NpcID == btarKhorvak:
		variant = b.selectKhorvakVariant(p)
	case ctx.NpcID == btarLibrarian:
		variant = b.selectLibrarianVariant(p)
	case ctx.NpcID == btarBeing:
		if b.stageOf(p) == btarStageMine && !b.avatarKilled(p) {
			variant = "between-a-rock-facing-the-arzinian-being"
		} else {
			variant = "between-a-rock-randomly-while-mining-gold"
		}
	}
	if variant == "" {
		return nil
	}
	return p81Variant(btarPage, variant)
}

func (b *betweenARock) selectDondakanVariant(p *game.Player) string {
	stage := b.stageOf(p)
	switch {
	case stage >= btarStageComplete:
		return "post-quest-dondakan"
	case stage >= btarStageMine:
		if b.avatarKilled(p) {
			return "between-a-rock-finishing-up"
		}
		return "between-a-rock-talking-to-dondakan-after-being-shot-into-the-mine"
	case stage >= btarStageAssemble:
		return "between-a-rock-returning-to-dondakan"
	case stage >= btarStageSchematics:
		if stage == btarStageSchematics {
			b.quest.SetStage(p, btarStageAssemble)
		}
		return "finding-the-schematics-talking-to-dondakan"
	case stage >= btarStageBook:
		return "going-for-the-gold-returning-to-dondakan"
	case stage >= btarStageEngineer:
		return "an-unbreakable-rock-or-stone-talking-to-dondakan-after-learning-about-the-book"
	case stage >= btarStageStarted:
		return "an-unbreakable-rock-or-stone-talking-to-dondakan-after-accepting-the-quest"
	}
	return "an-unbreakable-rock-or-stone"
}

func (b *betweenARock) selectEngineerVariant(p *game.Player) string {
	stage := b.stageOf(p)
	if stage == btarStageStarted {
		b.quest.SetStage(p, btarStageEngineer)
		return "an-unbreakable-rock-or-stone-engineer-i-need-your-attention"
	}
	if stage >= btarStageAssemble {
		if p81Has(p, btarSchemEngineer, 1) {
			return "finding-the-schematics-talking-to-the-dwarven-engineer-again-with-the-schematic"
		}
		return "finding-the-schematics-talking-to-the-dwarven-engineer"
	}
	return "an-unbreakable-rock-or-stone-engineer-i-need-your-attention"
}

func (b *betweenARock) selectRoladVariant(p *game.Player) string {
	stage := b.stageOf(p)
	switch {
	case stage == btarStageEngineer:
		return "an-unbreakable-rock-or-stone-rolad-the-scholar"
	case stage == btarStagePages:
		return "an-unbreakable-rock-or-stone-talking-to-rolad-again"
	case stage >= btarStageAssemble:
		if p81Has(p, btarBaseSchematic, 1) || p81Has(p, btarSchemAssembled, 1) ||
			p81Flag(p, btarSolvedAttr) {
			return "finding-the-schematics-talking-to-rolad-after-finding-the-schematic"
		}
		if !p81Has(p, btarLoreBook, 1) {
			p81Give(p, btarLoreBook, 1)
			return "finding-the-schematics-talking-to-rolad-while-having-lost-the-dwarven-lore-book"
		}
		return "finding-the-schematics-back-to-rolad"
	case stage >= btarStageDondakanBook:
		return "an-unbreakable-rock-or-stone-talking-to-rolad-after-reading-the-book"
	case stage >= btarStageBook:
		return "an-unbreakable-rock-or-stone-talking-to-rolad-before-reading-the-book"
	}
	return ""
}

func (b *betweenARock) selectKhorvakVariant(p *game.Player) string {
	if b.stageOf(p) < btarStageAssemble {
		return ""
	}
	if p81Has(p, btarSchemKhorvak, 1) {
		return "finding-the-schematics-talking-to-khorvak-after-receiving-his-schematic"
	}
	return "finding-the-schematics-talking-to-khorvak"
}

func (b *betweenARock) selectLibrarianVariant(p *game.Player) string {
	if b.quest.IsComplete(p) {
		return "post-quest-hugi-the-librarian"
	}
	if b.stageOf(p) >= btarStageStarted {
		return "an-unbreakable-rock-or-stone-knowledge-of-rocks"
	}
	return ""
}

// ---- condition answers ----

func (b *betweenARock) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	switch event.StepID {
	// Rolad's page-progress fork.
	case "n9bwRN":
		return p81Answer(btarPageCount(p) == 0)
	case "ztNzxN":
		return p81Answer(btarPageCount(p) == 1)
	case "nzuQkP":
		return p81Answer(btarPageCount(p) == 2)
	case "D2RqyY":
		return p81Answer(btarPageCount(p) == 3)
	// Inventory-space guards around every schematic hand-out.
	case "3ovfDb", "_mObD5", "8c_fZH", "u2PO7A", "C10iR_", "C3DIma":
		return p81Answer(btarHasSpace(p))
	case "2rdt3A", "e4h6Rv", "MKvCDX", "YLsq6M", "5IFw4y", "rK1Ytx", "ZDcvjN":
		return p81Answer(!btarHasSpace(p))
	// Dondakan has lost his own schematic.
	case "vOmfs9":
		return p81Answer(b.stageOf(p) >= btarStageSchematics &&
			!p81Has(p, btarSchemDondakan, 1) && !p81Has(p, btarSchemAssembled, 1))
	// Ready-to-fire fork.
	case "5mrgn0":
		return p81Answer(!p81Has(p, btarSchemAssembled, 1) && btarHasAllParts(p) &&
			!p81Has(p, btarGoldHelmet, 1))
	case "ehPlcC":
		return p81Answer(!p81Has(p, btarSchemAssembled, 1) && btarHasAllParts(p) &&
			p81Has(p, btarGoldHelmet, 1))
	case "dM_N-J":
		return p81Answer(false)
	case "sCsZPB":
		return p81Answer(p81Has(p, btarSchemAssembled, 1) &&
			!p81Has(p, btarGoldHelmet, 1) && !btarWearingHelmet(p))
	case "MGz01q":
		return p81Answer(!p81Has(p, btarSchemAssembled, 1) &&
			p81Has(p, btarGoldHelmet, 1) && !p81Has(p, btarSchemDondakan, 1) &&
			btarHasAnyPart(p))
	case "0qcHXZ":
		return p81Answer(!p81Has(p, btarSchemAssembled, 1) && !btarHasAllParts(p))
	case "Obzvy6":
		return p81Answer(p81Has(p, btarSchemAssembled, 1) &&
			p81Has(p, btarGoldHelmet, 1) && !btarWearingHelmet(p))
	case "95tum0":
		return p81Answer(p81Has(p, btarSchemAssembled, 1) &&
			(btarWearingHelmet(p) || p81Has(p, btarGoldHelmet, 1)))
	// The cutscene instances do not exist here.
	case "iv_G2w":
		return p81Answer(false)
	case "o5PcZh":
		return p81Answer(true)
	// Golden-helmet checks when re-entering the rock.
	case "nwpUgk", "bSJoCg":
		return p81Answer(!btarWearingHelmet(p))
	case "V-xtPu", "9VFdbw":
		return p81Answer(btarWearingHelmet(p))
	// The Arzinian Avatar's form and strength.
	case "P-TIlE":
		return p81Answer(btarHighestCombatStat(p) == "melee")
	case "0wS2ES":
		return p81Answer(btarHighestCombatStat(p) == "ranged")
	case "zIj6KN":
		return p81Answer(btarHighestCombatStat(p) == "magic")
	case "ls9q3a":
		return p81Answer(btarGoldOreCount(p) < 5)
	case "qss2L2":
		return p81Answer(btarGoldOreCount(p) >= 5 && btarGoldOreCount(p) < 15)
	case "FUvWcx":
		return p81Answer(btarGoldOreCount(p) >= 15)
	// The full-inventory rune pickaxe message in the epilogue.
	case "naq7ua":
		return p81Answer(!btarHasSpace(p))
	// Post-quest granite-boot haggling (the offer amount is an
	// input step).
	case "D2J2yF":
		return p81Answer(!btarWearing(p, game.FeetSlot, btarGraniteBoots))
	case "l5Yu_4":
		return p81Answer(btarWearing(p, game.FeetSlot, btarGraniteBoots))
	}
	return nil
}

// ---- transcript hooks / actions / conditions / choices ----

var (
	btarRequiredSkills = []struct {
		skill int
		level int
		label string
	}{
		{game.SkillSmithing, 50, "Smithing"},
		{game.SkillMining, 40, "Mining"},
		{game.SkillDefence, 30, "Defence"},
	}
	btarRequiredQuests = []struct{ key, name string }{
		{"dwarf_cannon", "Dwarf Cannon"},
		{"fishing_contest", "Fishing Contest"},
	}
)

func (b *betweenARock) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Hook != btarStartHook || !btarDondakanIDs[event.NPCID] {
		return
	}
	p := event.Player
	if b.quest.GetStage(p) != 0 {
		return
	}
	missingSkills := []struct {
		skill int
		level int
		label string
	}{}
	for _, req := range btarRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			missingSkills = append(missingSkills, req)
		}
	}
	missingQuests := []struct{ key, name string }{}
	for _, req := range btarRequiredQuests {
		if !k132aQuestComplete(b.rt, p, req.key) {
			missingQuests = append(missingQuests, req)
		}
	}
	if len(missingSkills) > 0 || len(missingQuests) > 0 {
		event.End = true
		for _, req := range missingSkills {
			p.SendMessage("You need a " + req.label + " level of at least " +
				itoa(req.level) + " to start this quest.")
		}
		for _, req := range missingQuests {
			p.SendMessage("You must complete " + req.name + " to start this quest.")
		}
		return
	}
	b.quest.SetStage(p, btarStageStarted)
	b.syncVarbits(p)
}

func (b *betweenARock) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	switch event.StepID {
	case "_p3Vas": // Rolad discovers the pages are missing
		if npcID == btarRolad && b.stageOf(p) == btarStageEngineer {
			b.quest.SetStage(p, btarStagePages)
		}
	case "2Av3E2": // Rolad receives the three pages, hands over the book
		if npcID == btarRolad {
			for _, itemID := range btarPageItems {
				p81Delete(p, itemID, 1)
			}
			if !p81Has(p, btarLoreBook, 1) {
				p81Give(p, btarLoreBook, 1)
			}
			if b.stageOf(p) == btarStagePages {
				b.quest.SetStage(p, btarStageBook)
			}
		}
	case "e2X7B0": // finished reading the book
		if npcID == btarRolad && b.stageOf(p) == btarStageBook {
			b.quest.SetStage(p, btarStageDondakanBook)
		}
	case "-ian1p": // Dondakan wants a stronger material
		if btarDondakanIDs[npcID] && b.stageOf(p) == btarStageDondakanBook {
			b.quest.SetStage(p, btarStageGold)
		}
	case "3j4Hdi": // the golden cannonball is fired through the rock
		if btarDondakanIDs[npcID] && p81Has(p, btarGoldCannonball, 1) {
			p81Delete(p, btarGoldCannonball, 1)
		}
		p.SetAttribute(btarFiredAttr, true)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(btarVarbitFired, 1)
		}
		if b.stageOf(p) < btarStageSchematics {
			b.quest.SetStage(p, btarStageSchematics)
		}
	// Schematic hand-outs.
	case "On25m7", "SFdap4":
		if !p81Has(p, btarSchemDondakan, 1) {
			p81Give(p, btarSchemDondakan, 1)
		}
	case "73WGfD":
		if !p81Has(p, btarSchemEngineer, 1) {
			p81Give(p, btarSchemEngineer, 1)
		}
	case "WQRznH", "fAJORE":
		if !p81Has(p, btarSchemKhorvak, 1) {
			p81Give(p, btarSchemKhorvak, 1)
		}
	case "KjD1IE": // tearing the base schematic out of the book
		if !p81Has(p, btarBaseSchematic, 1) {
			p81Give(p, btarBaseSchematic, 1)
		}
		if p81Has(p, btarLoreBook, 1) {
			p81Delete(p, btarLoreBook, 1)
		}
	case "jbZ7gu", "ucl68v": // the cannon fires the player into the rock
		if btarDondakanIDs[npcID] && btarWearingHelmet(p) {
			b.fireIntoMine(p)
		}
	case "ZQsP2t": // the furnace messages: the last creates the cannonball
		if p81Has(p, btarGoldBar, 1) {
			p81Delete(p, btarGoldBar, 1)
			if !p81Has(p, btarGoldCannonball, 1) {
				p81Give(p, btarGoldCannonball, 1)
			}
		}
	case "5yAnic": // quest complete
		if btarDondakanIDs[npcID] && b.stageOf(p) >= btarStageMine && !b.quest.IsComplete(p) {
			event.Handled = true
			event.End = true
			b.removeAvatar(p)
			b.quest.Complete(p, CompleteOptions{})
		}
	case "BETNCt": // post-quest: the cannon fires the player straight back in
		if b.quest.IsComplete(p) && btarWearingHelmet(p) {
			p81Move(p, btarMineLanding)
		}
	}
}

func (b *betweenARock) handleCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Dondakan's lost schematic is handed back without a
	// receive action.
	if event.StepID == "MGz01q" {
		if !p81Has(p, btarSchemDondakan, 1) && btarHasSpace(p) {
			p81Give(p, btarSchemDondakan, 1)
		}
		return
	}
	// The Arzinian Being's taunt ends with the gold-count line;
	// the avatar attacks.
	if event.StepID == "ls9q3a" || event.StepID == "qss2L2" || event.StepID == "FUvWcx" {
		b.spawnAvatar(p)
	}
}

func (b *betweenARock) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	// "Skip cutscene? Yes." fires the player straight into the
	// rock.
	if event.Option == "Yes." && btarDondakanIDs[event.NPCID] &&
		b.stageOf(event.Player) == btarStageAssemble &&
		p81Has(event.Player, btarSchemAssembled, 1) {
		b.fireIntoMine(event.Player)
	}
}

// fireIntoMine plays the shake/fade stage direction and moves
// the player into Dondakan's mine.
func (b *betweenARock) fireIntoMine(p *game.Player) {
	if b.stageOf(p) < btarStageAssemble || b.quest.IsComplete(p) {
		return
	}
	b.removeAvatar(p)
	p.SetAttribute(btarAvatarKilledAttr, false)
	p.SetAttribute(btarInsideAttr, true)
	p.SetAttribute(btarMineTicksAttr, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(btarVarbitInside, 1)
	}
	b.quest.SetStage(p, btarStageMine)
	p81Move(p, btarMineLanding)
}

// exitMine teleports a player out of the rock; the timer and
// the Avatar do not follow.
func (b *betweenARock) exitMine(p *game.Player) {
	p.SetAttribute(btarInsideAttr, false)
	p.SetAttribute(btarMineTicksAttr, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(btarVarbitInside, 0)
	}
	p81Move(p, btarDondakanTile)
}

func (b *betweenARock) removeHelmetInMine(p *game.Player) {
	p.SendMessage("The world turns black and you feel as if you're being sucked out of the rock.")
	if btarGoldOreCount(p) > 0 {
		p81Delete(p, btarGoldOre, btarGoldOreCount(p))
		p.SendMessage("You suddenly notice all the gold in your inventory has disappeared! It must have been absorbed into the rock!")
	}
	b.removeAvatar(p)
	b.exitMine(p)
}

// ---- items ----

func (b *betweenARock) giveQuestPage(p *game.Player, itemID int, foundText, fullText string) {
	if p81Has(p, itemID, 1) {
		return
	}
	if btarHasSpace(p) {
		p81Give(p, itemID, 1)
		p.SendMessage(foundText)
	} else {
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(game.NewItem(itemID, 1), p.Location(), p)
		}
		if fullText != "" {
			p.SendMessage(fullText)
		}
	}
	if btarPageCount(p) == 3 {
		p.SendMessage("You've found all three of Rolad's missing pages. Return them to him so he can put them back in his book.")
	}
}

func (b *betweenARock) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != btarGoldBar {
		return
	}
	name := ""
	if event.Object != nil {
		if manager := b.api.GetObjectManager(); manager != nil {
			if def := manager.Definition(event.ObjectID, p); def != nil {
				name = def.Name()
			}
		}
	}
	if strings.Contains(name, "Furnace") {
		if b.stageOf(p) < btarStageGold || b.stageOf(p) >= btarStageMine {
			return
		}
		event.Handled = true
		b.makeGoldenCannonball(p)
		return
	}
	if name == "Anvil" {
		// Wiki (Gold helmet): "Partial completion of Between a
		// Rock..." (no step named; the lower bound here, the
		// golden cannonball, is inferred and sits right before
		// the Quick guide's helmet step) and, after the quest,
		// "smith it on any anvil". The Wilderness Diary row: not
		// "while you already have a gold helmet in your inventory
		// or bank"; that row is not limited to after the quest,
		// so the rule holds at every stage.
		if b.stageOf(p) < btarStageGold || btarHoldsGoldHelmet(p) {
			return
		}
		event.Handled = true
		b.smithGoldHelmet(p)
	}
}

func (b *betweenARock) makeGoldenCannonball(p *game.Player) {
	if !p81Has(p, btarAmmoMould, 1) && !p81Has(p, btarDoubleMould, 1) {
		p.SendMessage("You need an ammo mould to make a golden cannonball.")
		return
	}
	if !p81Has(p, btarGoldBar, 1) {
		return
	}
	b.rt.startTranscript(p, btarDondakan, btarPage,
		"going-for-the-gold-using-gold-bar-on-a-furnace-with-an-ammo-mould", nil)
}

func btarHoldsGoldHelmet(p *game.Player) bool {
	if p81Has(p, btarGoldHelmet, 1) {
		return true
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(btarGoldHelmet) > 0 {
			return true
		}
	}
	return false
}

// btarPlainAmount counts unrestricted copies (preset /
// untradeable / unbankable copies do not count).
func btarPlainAmount(p *game.Player, itemID int) int {
	total := 0
	for _, item := range p.Inventory().Items() {
		if item.ID() == itemID && !item.IsPresetItem() &&
			!item.IsUntradeable() && !item.IsUnbankable() {
			total += item.Amount()
		}
	}
	return total
}

func btarTakePlain(p *game.Player, itemID, amount int) {
	inv := p.Inventory()
	for slot, item := range inv.Items() {
		if amount <= 0 {
			break
		}
		if item.ID() != itemID || item.IsPresetItem() ||
			item.IsUntradeable() || item.IsUnbankable() {
			continue
		}
		take := min(amount, item.Amount())
		amount -= take
		if take >= item.Amount() {
			inv.SetItem(slot, game.NewItem(-1, 0))
		} else {
			item.SetAmount(item.Amount() - take)
			inv.SetItem(slot, item)
		}
	}
	inv.RefreshItems()
}

func (b *betweenARock) smithGoldHelmet(p *game.Player) {
	// Wiki: the 50 Smithing is boostable, so the current level
	// counts.
	if p.Skills().CurrentLevel(game.SkillSmithing) < 50 {
		p.SendMessage("You need a Smithing level of 50 to make a golden helmet.")
		return
	}
	if !p81Has(p, btarHammer, 1) {
		p.SendMessage("You need a hammer to smith a golden helmet.")
		return
	}
	if !p81Has(p, btarGoldBar, 3) {
		p.SendMessage("You need three gold bars to make a golden helmet.")
		return
	}
	// Preset bars are not the player's own: they make no helmet
	// (and so no diary credit).
	if btarPlainAmount(p, btarGoldBar) < 3 {
		p.SendMessage(btarPresetText)
		return
	}
	btarTakePlain(p, btarGoldBar, 3)
	p81Give(p, btarGoldHelmet, 1)
	// Wiki (Gold helmet): 30 Smithing XP.
	p.Skills().AddExperiences(game.SkillSmithing, 30)
	p.SendMessage("You hammer the gold bars into a golden helmet.")
	// The Wilderness Diary credits it in the Resource Area.
	b.api.EmitCustomEvent("smithing:success", &smithing.SmithingSuccessEvent{
		Player: p, Skill: game.SkillSmithing, ItemID: btarGoldHelmet, Amount: 1,
	})
}

func (b *betweenARock) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if !btarDondakanIDs[event.NpcID] {
		if event.NpcID == btarKhorvak && event.ItemID == btarDwarvenStout {
			b.useStoutOnKhorvak(event)
		}
		return
	}
	stage := b.stageOf(p)
	if stage < btarStageGold || stage >= btarStageAssemble {
		return
	}
	event.Handled = true
	play := func(variant string) {
		b.rt.startTranscript(p, event.NpcID, btarPage, variant, event.Target)
	}
	switch {
	case stage == btarStageGold && event.ItemID == btarGoldCannonball:
		play("going-for-the-gold-using-the-golden-cannonball-on-dondakan")
	case event.ItemID == btarGoldBar || event.ItemID == btarGoldOre:
		if p81Flag(p, btarGoldShownAttr) {
			play("going-for-the-gold-using-a-gold-ore-bar-on-dondakan-again")
		} else {
			p.SetAttribute(btarGoldShownAttr, true)
			if sender := p81SenderOf(p); sender != nil {
				sender.SendVarbit(btarVarbitGoldBall, 1)
			}
			play("going-for-the-gold-using-gold-ore-bar-on-dondakan")
		}
	case event.ItemID == btarPerfectGoldBar:
		play("going-for-the-gold-using-perfect-gold-on-dondakan")
	case btarOreBarName.MatchString(p.ItemName(event.ItemID)):
		play("going-for-the-gold-using-different-metal-ores-bars-on-dondakan")
	default:
		play("going-for-the-gold-using-random-items-on-dondakan")
	}
}

func (b *betweenARock) useStoutOnKhorvak(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	if b.stageOf(p) < btarStageAssemble || p81Has(p, btarSchemKhorvak, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, btarDwarvenStout, 1)
	b.rt.startTranscript(p, btarKhorvak, btarPage,
		"finding-the-schematics-using-a-dwarven-stout-on-khorvak", event.Target)
}

func (b *betweenARock) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	switch {
	case event.ItemID == btarLoreBook && event.Option == "Read":
		event.Handled = true
		b.readDwarvenLore(p)
	case btarSchematicParts[event.ItemID] && event.Option == "Assemble":
		event.Handled = true
		b.assembleSchematics(p)
	}
}

func (b *betweenARock) readDwarvenLore(p *game.Player) {
	switch {
	case b.stageOf(p) >= btarStageAssemble:
		b.rt.startTranscript(p, btarRolad, btarPage,
			"finding-the-schematics-reading-the-dwarven-lore-book", nil)
	case b.stageOf(p) >= btarStageBook:
		b.rt.startTranscript(p, btarRolad, btarPage,
			"an-unbreakable-rock-or-stone-after-reading-the-book", nil)
	}
}

func (b *betweenARock) assembleSchematics(p *game.Player) {
	if p81Has(p, btarSchemAssembled, 1) {
		p.SendMessage("The schematics are already assembled.")
		return
	}
	if !btarHasAllParts(p) {
		p.SendMessage("You need all four parts of the schematics to assemble them.")
		return
	}
	for itemID := range btarSchematicParts {
		p81Delete(p, itemID, 1)
	}
	p81Give(p, btarSchemAssembled, 1)
	p.SetAttribute(btarSolvedAttr, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(btarVarbitSolved, 1)
	}
	p.SendMessage("That's it! It all makes sense now! If you were a dwarf, that is...")
}

// ---- objects ----

func btarObjectOption(event *plugins.ObjectInteractionEvent) string {
	if event.Definition == nil {
		return ""
	}
	interactions := event.Definition.Interactions()
	click := event.ClickType
	if click < 1 {
		click = 1
	}
	if click > len(interactions) {
		return ""
	}
	return interactions[click-1]
}

func (b *betweenARock) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	option := btarObjectOption(event)
	switch {
	case event.ObjectID == btarBookMineCart && option == "Search":
		if b.stageOf(p) != btarStagePages || p81Has(p, btarPage2, 1) {
			return
		}
		event.Handled = true
		b.giveQuestPage(p, btarPage2,
			"At the bottom of the cart you find a missing page of Rolad's book!",
			"At the bottom of the cart you find a missing page of Rolad's book! Unfortunately, you can't carry it and are forced to drop it on the ground.")
	case btarRockObjs[event.ObjectID] && option == "Mine":
		if b.stageOf(p) == btarStagePages && !p81Has(p, btarPage3, 1) &&
			btarInBounds(p, btarDwarvenMine) {
			b.pendingPage[p] = true
		}
	case btarFlameObjs[event.ObjectID] && option == "Talk-to":
		if b.stageOf(p) != btarStageMine || b.avatarKilled(p) {
			return
		}
		event.Handled = true
		b.rt.startTranscript(p, btarBeing, btarPage,
			"between-a-rock-facing-the-arzinian-being", nil)
	}
}

func (b *betweenARock) handleMiningSuccess(payload any) {
	event, ok := payload.(*mining.SuccessEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if !b.pendingPage[p] {
		return
	}
	delete(b.pendingPage, p)
	if b.stageOf(p) != btarStagePages || !btarInBounds(p, btarDwarvenMine) {
		return
	}
	if p81Has(p, btarPage3, 1) {
		return
	}
	b.giveQuestPage(p, btarPage3,
		"You see something lying just behind the rock you just mined... it's a missing page of Rolad's book!",
		"Unfortunately, you can't carry it and are forced to drop it on the ground.")
}

// ---- combat ----

func (b *betweenARock) handleDropContext(payload any) {
	event, ok := payload.(*npcdrops.KillContextEvent)
	if !ok || event == nil || event.Context == nil {
		return
	}
	// The quest awards this page with its mine, stage and
	// inventory checks.
	if event.Context.HandledItemIDs == nil {
		event.Context.HandledItemIDs = map[int]bool{}
	}
	event.Context.HandledItemIDs[btarPage1] = true
}

func (b *betweenARock) handleNpcDeath(event *plugins.NpcDeathEvent) {
	killer := event.Killer
	if killer == nil {
		return
	}
	if event.NpcID == btarScorpion {
		if b.stageOf(killer) != btarStagePages || p81Has(killer, btarPage1, 1) {
			return
		}
		if !btarInBounds(killer, btarDwarvenMine) {
			return
		}
		b.giveQuestPage(killer, btarPage1,
			"You turn over the corpse of the scorpion and find a missing page of Rolad's book!",
			"You turn over the corpse of the scorpion and find a missing page of Rolad's book! Unfortunately, you can't carry it and are forced to drop it on the ground.")
		return
	}
	if !btarAvatarIDs[event.NpcID] {
		return
	}
	if b.avatars[killer] == event.NPC {
		delete(b.avatars, killer)
	}
	if b.stageOf(killer) == btarStageMine && !b.avatarKilled(killer) {
		killer.SetAttribute(btarAvatarKilledAttr, true)
		if sender := p81SenderOf(killer); sender != nil {
			sender.SendVarbit(btarVarbitStage, b.nativeProgress(b.stageOf(killer), killer))
		}
		b.exitMine(killer)
	}
}

func (b *betweenARock) spawnAvatar(p *game.Player) {
	if b.stageOf(p) != btarStageMine || b.avatarKilled(p) {
		return
	}
	if existing := b.avatars[p]; existing != nil && existing.IsRegistered() {
		return
	}
	level75 := btarGoldOreCount(p) >= 15
	var id int
	switch btarHighestCombatStat(p) {
	case "melee":
		id = btarAvatarMag2
		if level75 {
			id = btarAvatarMag3
		}
	case "ranged":
		id = btarAvatarStr2
		if level75 {
			id = btarAvatarStr3
		}
	default:
		id = btarAvatarRng2
		if level75 {
			id = btarAvatarRng3
		}
	}
	if npc := p81SpawnOwner(b.api, id, btarAvatarTile, p); npc != nil {
		b.avatars[p] = npc
	}
}

func (b *betweenARock) removeAvatar(p *game.Player) {
	if npc := b.avatars[p]; npc != nil {
		delete(b.avatars, p)
		b.api.RemoveNpc(npc)
	}
}

// ---- Dondakan's mine (the helmet timer) ----

func (b *betweenARock) arzinianMineArea() *game.Area {
	area := game.NewArea("DondakanMineArea", []game.Boundary{
		game.NewBoundary(btarArzinianMine[0], btarArzinianMine[1],
			btarArzinianMine[2], btarArzinianMine[3], 0),
	})
	area.ProcessHook = func(actor game.AreaActor) {
		if actor == nil {
			return
		}
		p := actor.AsPlayer()
		if p == nil {
			return
		}
		if b.stageOf(p) != btarStageMine || b.quest.IsComplete(p) || b.avatarKilled(p) {
			return
		}
		if !btarWearingHelmet(p) {
			b.removeHelmetInMine(p)
			return
		}
		ticks := p81Attr(p, btarMineTicksAttr) + 1
		p.SetAttribute(btarMineTicksAttr, ticks)
		for _, warning := range btarHelmetTimer {
			if ticks == warning.at {
				p.SendMessage(warning.message)
			}
		}
		if ticks >= 800 {
			p.SendMessage("Just as you feel your neck is about to snap, you take off your helmet.")
			b.removeAvatar(p)
			b.exitMine(p)
		}
	}
	return area
}

// ---- journal and rewards ----

func (b *betweenARock) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= btarStageComplete:
		return []string{
			"<str>Dondakan asked me to research his impenetrable rock.</str>",
			"<str>Rolad's book revealed gold and a demon inside; a golden</str>",
			"<str>cannonball opened the way and I killed the Arzinian Avatar.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= btarStageMine:
		return []string{
			"<str>Dondakan fired me into the rock with the golden helmet on.</str>",
			"Mine at least 6 <col=800000>gold ore</col> (15 to weaken it), then",
			"talk to the <col=800000>wall of flame</col> and kill the avatar.",
		}
	case stage >= btarStageAssemble:
		schematics := "Collect all four <col=800000>schematics</col> and assemble one."
		if p81Has(p, btarSchemAssembled, 1) {
			schematics = "<str>I assembled the schematics.</str>"
		}
		helmet := "Smith a <col=800000>golden helmet</col> from 3 gold bars at an anvil."
		if p81Has(p, btarGoldHelmet, 1) {
			helmet = "<str>I have a golden helmet; wear it and return to Dondakan.</str>"
		}
		return []string{
			"<str>Dondakan wants schematics and a golden helmet.</str>",
			schematics,
			helmet,
		}
	case stage >= btarStageSchematics:
		return []string{
			"<str>The golden cannonball passed through the rock.</str>",
			"Dondakan wants the <col=800000>schematics</col> to modify his cannon:",
			"one from him, the engineer, Khorvak or the book, and a golden helmet.",
		}
	case stage >= btarStageGold:
		return []string{
			"<str>Dondakan wants a material harder than runite or granite.</str>",
			"Show him a <col=800000>gold bar</col>, make a <col=800000>golden cannonball</col>",
			"at a furnace with an ammo mould and give it to him.",
		}
	case stage >= btarStageDondakanBook:
		return []string{
			"<str>I read Rolad's book: the rock holds gold and a demon.</str>",
			"Return to <col=800000>Dondakan</col> with a <col=800000>gold bar</col>.",
		}
	case stage >= btarStageBook:
		return []string{
			"<str>Rolad gave me his Dwarven lore book.</str>",
			"I should <col=800000>read</col> it to learn the rock's secret.",
		}
	case stage >= btarStagePages:
		return []string{
			"<str>Rolad lost three pages of his book in the Dwarven Mine.</str>",
			"Kill <col=800000>scorpions</col>, search the <col=800000>mine carts</col>",
			"and mine <col=800000>ore rocks</col> until I find them all.",
		}
	case stage >= btarStageEngineer:
		return []string{
			"<str>The Dwarven Engineer pointed me to Rolad the scholar.</str>",
			"Talk to <col=800000>Rolad</col> at the Dwarven Mine by Ice Mountain.",
		}
	case stage >= btarStageStarted:
		return []string{
			"<str>Dondakan asked me to research his impenetrable rock.</str>",
			"Ask around <col=800000>Keldagrim</col> or the <col=800000>librarian</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to <col=800000>Dondakan</col>",
		"at the mines north-east of Rellekka.",
	}
}

func (b *betweenARock) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillDefence, 5000)
	skills.AddExperiences(game.SkillMining, 5000)
	skills.AddExperiences(game.SkillSmithing, 5000)
	if btarHasSpace(p) {
		p81Give(p, btarRunePickaxe, 1)
	} else {
		if game.Hooks.DropGroundItem != nil {
			game.Hooks.DropGroundItem(game.NewItem(btarRunePickaxe, 1), p.Location(), p)
		}
		p.SendMessage("Dondakan tried to hand you a rune pickaxe, but you dropped it on the ground.")
	}
}

// nativeProgress: 90 fights the Avatar, 100 returns to
// Dondakan; cache DB completes at 110. Durable stage 100
// already means the reward was paid, so old saves keep that
// meaning.
func (b *betweenARock) nativeProgress(stage int, p *game.Player) int {
	if stage >= btarStageComplete {
		return 110
	}
	if stage == btarStageMine && p != nil && b.avatarKilled(p) {
		return 100
	}
	return stage
}

func registerBetweenARock(rt *runtime, api *plugins.Api) *betweenARock {
	b := &betweenARock{
		rt: rt, api: api,
		avatars:     map[*game.Player]*game.NPC{},
		pendingPage: map[*game.Player]bool{},
	}
	api.PersistAttribute(btarGoldShownAttr)
	api.PersistAttribute(btarSolvedAttr)
	api.PersistAttribute(btarInsideAttr, false)
	api.PersistAttribute(btarFiredAttr)
	api.PersistAttribute(btarAvatarKilledAttr)
	api.PersistAttribute(btarMineTicksAttr, 0)
	b.quest = rt.registerQuest(api, QuestDef{
		Key:       "between_a_rock",
		Name:      btarPage,
		VarpID:    btarVarp,
		HasVarp:   true,
		VarbitID:  btarVarbitStage,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			return b.nativeProgress(stage, p)
		},
		StartedValue:    intPtr(btarStageStarted),
		CompletionValue: intPtr(btarStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillDefence, Amount: 5000, Label: "Defence"},
			{SkillID: game.SkillMining, Amount: 5000, Label: "Mining"},
			{SkillID: game.SkillSmithing, Amount: 5000, Label: "Smithing"},
		},
		RewardItemLabel: "A Rune pickaxe and a Gold helmet",
		OtherRewards: []string{
			"Access to the Arzinian Mine",
			"The ability to teleport to Dondakan's rock with a ring of wealth",
		},
		BuildJournal: b.buildJournal,
		OnReward:     b.grantReward,
	})

	api.OnNpcDialogueVariant(b.selectVariant)
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", b.handleHook)
	api.OnCustomEvent("npc-dialogue:action", b.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", b.handleCondition)
	api.OnCustomEvent("npc-dialogue:choice", b.handleChoice)
	api.OnItemAction(b.handleItemAction)
	noted := false
	api.OnItemOnObject(b.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnNpc(b.handleItemOnNpc, nil)
	api.OnObjectInteraction(b.handleObjectInteraction)
	api.OnCustomEvent("mining:success", b.handleMiningSuccess)
	api.OnNpcDeath(b.handleNpcDeath)
	api.OnCustomEvent("npc-drops:context", b.handleDropContext)
	api.OnPlayerLogin(b.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", b.handleBootstrap)
	api.RegisterArea(b.arzinianMineArea())
	return b
}
