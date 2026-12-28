package quests

import (
	"strings"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Giant Dwarf (members), ported from
// GiantDwarf.Quest.js (~2,110 lines).
//
// Key "giant_dwarf" and stage attribute
// "quest.giant_dwarf.stage" are exactly what
// forgettabletale.go reads as its prerequisite (started 5,
// complete 50); the joined company is persisted under
// "quest.giant_dwarf.company", which Forgettable Tale also
// reads for its [company name] line.
//
// Stages are the cache's own (varbit 571, varp 482):
// 0 not started, 5 boat ride done/Veldaban asked, 10 task
// accepted (see Blasidar), 20 Blasidar's item list, 30
// items handed to Riki (consortium), 40 joined a company
// and promised support, 50 complete. Sibling varbits:
// 576 model_state (1 clothes, 2 boots, 4 axe), 577/578
// original/current company, 580 pie_given, 584
// vermundi_givenbook, 2781 fixed axe, 2782 got boot pair.
//
// Requirements at the start: 12 Crafting, 16 Firemaking,
// 33 Magic, 14 Thieving and the standard spellbook.
// Rewards: 2 Quest Points; 2,500 Mining/Smithing/Crafting
// and 1,500 Magic/Thieving/Firemaking XP; delivery tasks
// for the joined company.
//
// Gaps / approximations (fail closed, named):
//   - The boat crash opening is transcript-only: no
//     private scene/camera/interface choreography; the
//     start choice sets stage 5 and the arrival action
//     moves the player to the Black Guard HQ.
//   - Dromund is static, so both boot pickups (and the
//     Telekinetic Grab event, when the core emits it) use
//     upstream's inferred 50% "he is not looking" roll.
//     The cat branch answers false (upstream).
//   - Consortium: one task at a time, +20 ore / +12 bar
//     delivery, -2 cancel/fail, +20 once for the Purple
//     Pewter H.A.M. headstart, 75 points to reach the
//     director, 100 to join; wiki time limits are
//     wall-clock from "I'll take it." and expiry is silent
//     on the next secretary/director Talk-to. Per-company
//     scores persist as individual attributes rather than
//     upstream's single map attribute.
//   - "[company name]" is filled in spoken lines; option
//     labels keep the wiki placeholder (upstream).

const (
	gdwarfPage = "The Giant Dwarf"

	gdwarfVarp            = 482
	gdwarfVarbitStage     = 571
	gdwarfVarbitModel     = 576
	gdwarfVarbitOrigCo    = 577
	gdwarfVarbitCurrCo    = 578
	gdwarfVarbitPie       = 580
	gdwarfVarbitBook      = 584
	gdwarfVarbitFixedAxe  = 2781
	gdwarfVarbitGotPair   = 2782
	gdwarfCompanyOutsider = 9

	gdwarfStageStarted    = 5
	gdwarfStageBlasidar   = 10
	gdwarfStageItems      = 20
	gdwarfStageConsortium = 30
	gdwarfStageVeldaban   = 40
	gdwarfStageComplete   = 50

	gdwarfBoatmanCity  = 2433
	gdwarfBoatmanMines = 7725
	gdwarfBoatmanAfter = 7726
	gdwarfBoatmanRoot  = 2432
	gdwarfVeldaban     = 2228
	gdwarfVeldaban2    = 6045
	gdwarfBlasidar     = 2347
	gdwarfSantiri      = 2357
	gdwarfSaro         = 2358
	gdwarfVermundi     = 2367
	gdwarfLibrarian    = 2370
	gdwarfDromund      = 2374
	gdwarfReldo        = 4242
	gdwarfReldo2       = 4243
	gdwarfReldoNew     = 22428
	gdwarfThurgo       = 4733
	gdwarfRedAxeSec    = 5997
	gdwarfRedAxeDir    = 6025

	gdwarfBook         = 5065
	gdwarfClothes      = 5067
	gdwarfBoots        = 5064
	gdwarfLeftBoot     = 5062
	gdwarfRightBoot    = 5063
	gdwarfMeetingNotes = 5066
	gdwarfAxe          = 5056
	gdwarfAxeSharp     = 5057
	gdwarfAxeSapph     = 5058
	gdwarfAxeRestored  = 5059
	gdwarfCoins        = 995
	gdwarfSapphire     = 1607
	gdwarfCoal         = 453
	gdwarfLogs         = 1511
	gdwarfTinderbox    = 590
	gdwarfIronBar      = 2351
	gdwarfPie          = 2325

	gdwarfMachineObj  = 6080
	gdwarfBookcaseObj = 6092

	gdwarfClothesNone = 0
	gdwarfClothesTold = 1
	gdwarfClothesBook = 2
	gdwarfClothesDone = 5
	gdwarfMachineLoad = 1
	gdwarfMachineLit  = 2
	gdwarfBootsSaro   = 1
	gdwarfBootsDrom   = 2
	gdwarfModelCloth  = 1
	gdwarfModelBoots  = 2
	gdwarfModelAxe    = 4
	gdwarfModelAll    = 7

	gdwarfClothesAttr   = "quest.giant_dwarf.clothes"
	gdwarfLibrarianAttr = "quest.giant_dwarf.librarian"
	gdwarfMachineAttr   = "quest.giant_dwarf.machine"
	gdwarfBootsAttr     = "quest.giant_dwarf.boots"
	gdwarfAxeStartAttr  = "quest.giant_dwarf.axe-started"
	gdwarfAxeLibAttr    = "quest.giant_dwarf.axe-librarian"
	gdwarfAxeReldoAttr  = "quest.giant_dwarf.axe-reldo"
	gdwarfPieAttr       = "quest.giant_dwarf.pie"
	gdwarfBookAttr      = "quest.giant_dwarf.book-given"
	gdwarfModelAttr     = "quest.giant_dwarf.model"
	gdwarfPairAttr      = "quest.giant_dwarf.pair"
	gdwarfFixedAxeAttr  = "quest.giant_dwarf.fixed-axe"
	gdwarfDeclinedAttr  = "quest.giant_dwarf.declined"
	gdwarfCompanyAttr   = "quest.giant_dwarf.company"
	gdwarfPointsAttr    = "quest.giant_dwarf.points"
	gdwarfJoinedAttr    = "quest.giant_dwarf.joined"
	gdwarfHamAttr       = "quest.giant_dwarf.ham-bonus"
	gdwarfTaskKindAttr  = "quest.giant_dwarf.task-kind"
	gdwarfTaskItemAttr  = "quest.giant_dwarf.task-item"
	gdwarfTaskAmtAttr   = "quest.giant_dwarf.task-amount"
	gdwarfTaskActAttr   = "quest.giant_dwarf.task-active"
	gdwarfTaskDLAttr    = "giant-dwarf:task-deadline"
)

type gdwarfCompany struct {
	id        int
	name      string
	secretary int
	director  int
}

var (
	gdwarfCompanies = []gdwarfCompany{
		{1, "Purple Pewter", 5990, 5998},
		{2, "Yellow Fortune", 5991, 6000},
		{3, "Blue Opal", 5992, 5999},
		{4, "Green Gemstone", 5993, 6021},
		{5, "White Chisel", 5994, 6022},
		{6, "Silver Cog", 5995, 6023},
		{7, "Brown Engine", 5996, 6024},
	}
	gdwarfOres = []struct {
		id   int
		name string
	}{
		{436, "copper ore"}, {438, "tin ore"}, {434, "clay"},
		{440, "iron ore"}, {442, "silver ore"}, {453, "coal"},
		{444, "gold ore"}, {447, "mithril ore"},
	}
	gdwarfBars = []struct {
		id   int
		name string
	}{
		{2349, "bronze bar"}, {2351, "iron bar"}, {2353, "steel bar"},
		{2355, "silver bar"}, {2357, "gold bar"}, {2359, "mithril bar"},
	}
	gdwarfHamItems = map[int]bool{
		4302: true, 4298: true, 4300: true,
		4304: true, 4308: true, 4310: true,
	}
	gdwarfMinesLanding = game.Location{X: 2841, Y: 10129, Z: 0}
	gdwarfCityLanding  = game.Location{X: 2888, Y: 10226, Z: 0}
	gdwarfHQTile       = game.Location{X: 2827, Y: 10214, Z: 0}
	gdwarfBlasidarTile = game.Location{X: 2907, Y: 10206, Z: 0}
	gdwarfRightBootAt  = game.Location{X: 2836, Y: 10226, Z: 0}
)

type giantDwarf struct {
	rt       *runtime
	api      *plugins.Api
	quest    *Quest
	now      func() int64
	watching map[*game.Player]bool
	bootCase map[*game.Player]string
	lighting map[*game.Player]bool
	skipRet  map[*game.Player]bool
}

func (q *giantDwarf) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func (q *giantDwarf) setStage(p *game.Player, value int) {
	if q.stageOf(p) != value {
		q.quest.SetStage(p, value)
	}
}

func (q *giantDwarf) flag(p *game.Player, key string) bool { return p81Flag(p, key) }

func (q *giantDwarf) missingRequirements(p *game.Player) []string {
	var missing []string
	if p.Skills().MaxLevel(game.SkillCrafting) < 12 {
		missing = append(missing, "12 Crafting")
	}
	if p.Skills().MaxLevel(game.SkillFiremaking) < 16 {
		missing = append(missing, "16 Firemaking")
	}
	if p.Skills().MaxLevel(game.SkillMagic) < 33 {
		missing = append(missing, "33 Magic")
	}
	if p.Skills().MaxLevel(game.SkillThieving) < 14 {
		missing = append(missing, "14 Thieving")
	}
	if p.Spellbook() != game.SpellbookNormal {
		missing = append(missing, "the standard spellbook")
	}
	return missing
}

func (q *giantDwarf) modelState(p *game.Player) int { return p81Attr(p, gdwarfModelAttr) }

func (q *giantDwarf) setModelBit(p *game.Player, bit int) {
	next := q.modelState(p) | bit
	p.SetAttribute(gdwarfModelAttr, next)
	pogSendVarbit(p, gdwarfVarbitModel, next)
}

func (q *giantDwarf) hasAnyAxe(p *game.Player) bool {
	for _, id := range []int{gdwarfAxe, gdwarfAxeSharp, gdwarfAxeSapph, gdwarfAxeRestored} {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func gdwarfCompanyForNpc(npcID int) (gdwarfCompany, bool, bool) {
	for _, company := range gdwarfCompanies {
		if company.secretary == npcID {
			return company, true, true
		}
		if company.director == npcID {
			return company, false, true
		}
	}
	return gdwarfCompany{}, false, false
}

func gdwarfCompanyByID(id int) (gdwarfCompany, bool) {
	for _, company := range gdwarfCompanies {
		if company.id == id {
			return company, true
		}
	}
	return gdwarfCompany{}, false
}

func (q *giantDwarf) companyID(p *game.Player) int { return p81Attr(p, gdwarfCompanyAttr) }

func gdwarfSavedPointsAttr(companyID int) string {
	return "giant-dwarf:company-points." + itoa(companyID)
}

// points reads the score with the company the clicked NPC
// belongs to (npcID 0 = the player's current company).
func (q *giantDwarf) points(p *game.Player, npcID int) int {
	if company, _, ok := gdwarfCompanyForNpc(npcID); ok && company.id != q.companyID(p) {
		if v := p.GetAttribute(gdwarfSavedPointsAttr(company.id)); v != nil {
			return attrInt(v)
		}
		if q.companyID(p) == 0 && company.id == 1 && q.flag(p, gdwarfHamAttr) {
			return p81Attr(p, gdwarfPointsAttr)
		}
		return 0
	}
	return p81Attr(p, gdwarfPointsAttr)
}

func (q *giantDwarf) addPoints(p *game.Player, amount int) {
	next := q.points(p, 0) + amount
	if next < 0 {
		next = 0
	}
	p.SetAttribute(gdwarfPointsAttr, next)
}

func (q *giantDwarf) switchCompany(p *game.Player, company gdwarfCompany) bool {
	current := q.companyID(p)
	if current == 0 || current == company.id {
		return true
	}
	if q.flag(p, gdwarfJoinedAttr) {
		return false
	}
	if q.taskActive(p) || q.pendingTask(p) != nil {
		q.failTask(p)
	}
	p.SetAttribute(gdwarfSavedPointsAttr(current), q.points(p, 0))
	p.SetAttribute(gdwarfCompanyAttr, company.id)
	p.SetAttribute(gdwarfPointsAttr, attrInt(p.GetAttribute(gdwarfSavedPointsAttr(company.id))))
	q.syncVarbits(p)
	return true
}

// ---- consortium tasks ----

type gdwarfTask struct {
	kind   string
	itemID int
	name   string
	amount int
}

func (q *giantDwarf) taskActive(p *game.Player) bool { return q.flag(p, gdwarfTaskActAttr) }

func (q *giantDwarf) taskFromAttrs(p *game.Player) *gdwarfTask {
	itemID := p81Attr(p, gdwarfTaskItemAttr)
	if itemID == 0 {
		return nil
	}
	kind, _ := p.GetAttribute(gdwarfTaskKindAttr).(string)
	table := gdwarfOres
	if kind == "bar" {
		table = gdwarfBars
	}
	for _, entry := range table {
		if entry.id == itemID {
			return &gdwarfTask{kind, itemID, entry.name, p81Attr(p, gdwarfTaskAmtAttr)}
		}
	}
	return nil
}

func (q *giantDwarf) activeTask(p *game.Player) *gdwarfTask {
	if q.taskActive(p) {
		return q.taskFromAttrs(p)
	}
	return nil
}

func (q *giantDwarf) pendingTask(p *game.Player) *gdwarfTask {
	if q.taskActive(p) {
		return nil
	}
	return q.taskFromAttrs(p)
}

func (q *giantDwarf) clearTask(p *game.Player) {
	p.SetAttribute(gdwarfTaskActAttr, false)
	p.SetAttribute(gdwarfTaskDLAttr, 0)
	p.SetAttribute(gdwarfTaskItemAttr, 0)
	p.SetAttribute(gdwarfTaskAmtAttr, 0)
	p.SetAttribute(gdwarfTaskKindAttr, "")
}

func gdwarfTaskMinutes(task *gdwarfTask) int {
	if task.kind == "bar" {
		return 10 + task.amount*2
	}
	return 10 + task.amount
}

func (q *giantDwarf) failTask(p *game.Player) {
	q.addPoints(p, -2)
	q.clearTask(p)
}

func (q *giantDwarf) expireTask(p *game.Player) {
	task := q.activeTask(p)
	if task == nil {
		return
	}
	deadline := int64(p81Attr(p, gdwarfTaskDLAttr))
	if deadline == 0 {
		p.SetAttribute(gdwarfTaskDLAttr,
			int(q.now()+int64(gdwarfTaskMinutes(task))*60_000))
		return
	}
	if q.now() > deadline {
		q.failTask(p)
	}
}

func (q *giantDwarf) ensurePendingTask(p *game.Player, kind string) {
	if q.taskActive(p) || q.pendingTask(p) != nil {
		return
	}
	if q.companyID(p) != 0 && q.flag(p, gdwarfJoinedAttr) {
		return
	}
	table := gdwarfOres
	amount := 3 + p81RandInt(3)
	if kind == "bar" {
		table = gdwarfBars
		amount = 2 + p81RandInt(3)
	}
	entry := table[p81RandInt(len(table))]
	p.SetAttribute(gdwarfTaskKindAttr, kind)
	p.SetAttribute(gdwarfTaskItemAttr, entry.id)
	p.SetAttribute(gdwarfTaskAmtAttr, amount)
}

func (q *giantDwarf) promoteTask(p *game.Player, npcID int) {
	task := q.pendingTask(p)
	if task == nil {
		return
	}
	p.SetAttribute(gdwarfTaskActAttr, true)
	p.SetAttribute(gdwarfTaskDLAttr,
		int(q.now()+int64(gdwarfTaskMinutes(task))*60_000))
	if company, _, ok := gdwarfCompanyForNpc(npcID); ok && q.companyID(p) == 0 {
		score := q.points(p, npcID)
		p.SetAttribute(gdwarfCompanyAttr, company.id)
		p.SetAttribute(gdwarfPointsAttr, score)
		q.syncVarbits(p)
	}
}

func (q *giantDwarf) cancelPending(p *game.Player, npcID int) {
	if q.pendingTask(p) == nil {
		return
	}
	if company, _, ok := gdwarfCompanyForNpc(npcID); ok && company.id != q.companyID(p) {
		next := q.points(p, npcID) - 2
		if next < 0 {
			next = 0
		}
		p.SetAttribute(gdwarfSavedPointsAttr(company.id), next)
	} else {
		q.addPoints(p, -2)
	}
	q.clearTask(p)
}

func (q *giantDwarf) completeTask(p *game.Player, kind string) {
	task := q.activeTask(p)
	if task == nil || task.kind != kind || !p81Has(p, task.itemID, task.amount) {
		return
	}
	p81Delete(p, task.itemID, task.amount)
	if kind == "bar" {
		q.addPoints(p, 12)
	} else {
		q.addPoints(p, 20)
	}
	q.clearTask(p)
}

func (q *giantDwarf) joinCompany(p *game.Player, npcID int) {
	company, _, ok := gdwarfCompanyForNpc(npcID)
	if !ok {
		return
	}
	p.SetAttribute(gdwarfJoinedAttr, true)
	p.SetAttribute(gdwarfCompanyAttr, company.id)
	q.syncVarbits(p)
}

func (q *giantDwarf) syncVarbits(p *game.Player) {
	stage := q.stageOf(p)
	pogSendVarbit(p, gdwarfVarbitModel, q.modelState(p))
	orig := 0
	if stage >= gdwarfStageStarted {
		orig = gdwarfCompanyOutsider
	}
	pogSendVarbit(p, gdwarfVarbitOrigCo, orig)
	current := q.companyID(p)
	if current == 0 && stage >= gdwarfStageStarted {
		current = gdwarfCompanyOutsider
	}
	pogSendVarbit(p, gdwarfVarbitCurrCo, current)
	pogSendVarbit(p, gdwarfVarbitPie, boolInt(q.flag(p, gdwarfPieAttr)))
	pogSendVarbit(p, gdwarfVarbitBook, boolInt(q.flag(p, gdwarfBookAttr)))
	pogSendVarbit(p, gdwarfVarbitFixedAxe, boolInt(q.flag(p, gdwarfFixedAxeAttr)))
	pogSendVarbit(p, gdwarfVarbitGotPair, boolInt(q.flag(p, gdwarfPairAttr)))
}

// ---- variant selection ----

func (q *giantDwarf) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID, stage := ctx.Player, ctx.NpcID, q.stageOf(ctx.Player)
	variant := ""
	switch {
	case npcID == gdwarfBoatmanCity || npcID == gdwarfBoatmanMines ||
		npcID == gdwarfBoatmanAfter || npcID == gdwarfBoatmanRoot:
		if stage == 0 {
			if npcID == gdwarfBoatmanCity {
				return nil
			}
			variant = "starting-off-talking-to-dwarven-boatman"
		} else if npcID == gdwarfBoatmanCity {
			return p81Variant("Dwarven Boatman", "standard-dialogue-keldagrim")
		} else {
			return p81Variant("Dwarven Boatman", "standard-dialogue-mines")
		}
	case npcID == gdwarfVeldaban || npcID == gdwarfVeldaban2:
		if stage >= gdwarfStageComplete || stage < gdwarfStageStarted {
			return nil // Forgettable Tale may own him instead
		}
		if stage >= gdwarfStageVeldaban {
			variant = "art-by-committee-talking-to-commander-veldaban"
		} else {
			variant = "starting-off-talking-to-veldaban-again-after-agreeing-to-help"
		}
	case npcID == gdwarfBlasidar:
		switch {
		case stage >= gdwarfStageComplete || stage < gdwarfStageStarted:
			return nil
		case stage >= gdwarfStageConsortium:
			variant = "the-head-of-a-dwarf-talking-to-blasidar-the-sculptor-again"
		case stage >= gdwarfStageItems:
			if q.modelState(p) == gdwarfModelAll {
				variant = "the-head-of-a-dwarf-talking-to-blasidar-the-sculptor-after-giving-the-items-to-riki"
			} else {
				variant = "the-head-of-a-dwarf-talking-to-blasidar-the-sculptor-before-giving-the-items-to-riki"
			}
		case q.flag(p, gdwarfDeclinedAttr):
			variant = "starting-off-talking-to-blasidar-the-sculptor-talking-to-blasidar-after-declining-to-help"
		default:
			variant = "starting-off-talking-to-blasidar-the-sculptor"
		}
	case npcID >= 2348 && npcID <= 2355: // Riki transforms
		switch {
		case stage >= gdwarfStageComplete:
			return nil
		case stage >= gdwarfStageConsortium:
			variant = "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-after-talking-to-blasidar"
		case stage < gdwarfStageItems:
			variant = "starting-off-talking-to-riki-before-agreeing-to-help"
		case q.modelState(p) == gdwarfModelAll:
			variant = "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-after-giving-all-items-to-him"
		default:
			variant = q.rikiItemVariant(p)
		}
	case npcID == gdwarfSantiri:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete {
			return nil
		}
		if q.flag(p, gdwarfAxeStartAttr) {
			variant = "an-axe-fit-for-a-king-talking-to-santiri-again"
		} else {
			variant = "an-axe-fit-for-a-king-talking-to-santiri"
		}
	case npcID == gdwarfSaro:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete ||
			q.modelState(p)&gdwarfModelBoots != 0 || p81Has(p, gdwarfBoots, 1) {
			return nil
		}
		if p81Attr(p, gdwarfBootsAttr) >= gdwarfBootsSaro {
			variant = "boots-fit-for-a-king-talking-to-saro-again"
		} else {
			variant = "boots-fit-for-a-king-talking-to-saro"
		}
	case npcID == gdwarfVermundi:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete {
			return nil
		}
		switch clothes := p81Attr(p, gdwarfClothesAttr); {
		case clothes >= gdwarfClothesDone:
			return nil
		case clothes >= gdwarfClothesBook:
			variant = "clothes-fit-for-a-king-talking-to-vermundi-after-giving-her-the-book"
		case clothes >= gdwarfClothesTold:
			variant = "clothes-fit-for-a-king-returning-to-vermundi"
		default:
			variant = "clothes-fit-for-a-king-talking-to-vermundi"
		}
	case npcID == gdwarfLibrarian:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete {
			return nil
		}
		if q.flag(p, gdwarfAxeStartAttr) &&
			!k132aQuestComplete(q.rt, p, "the_knights_sword") &&
			!q.flag(p, gdwarfAxeLibAttr) {
			variant = "an-axe-fit-for-a-king-talking-to-hugi-with-the-knight-s-sword-incomplete"
		} else if p81Attr(p, gdwarfClothesAttr) <= gdwarfClothesTold &&
			!q.flag(p, gdwarfLibrarianAttr) {
			variant = "clothes-fit-for-a-king-talking-to-hugi"
		} else {
			return nil
		}
	case npcID == gdwarfDromund:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete ||
			q.modelState(p)&gdwarfModelBoots != 0 || p81Has(p, gdwarfBoots, 1) {
			return nil
		}
		if p81Attr(p, gdwarfBootsAttr) >= gdwarfBootsDrom {
			variant = "boots-fit-for-a-king-talking-to-dromund-again"
		} else {
			variant = "boots-fit-for-a-king-talking-to-dromund"
		}
	case npcID == gdwarfReldo || npcID == gdwarfReldo2 || npcID == gdwarfReldoNew:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete ||
			k132aQuestComplete(q.rt, p, "the_knights_sword") ||
			!q.flag(p, gdwarfAxeLibAttr) || q.flag(p, gdwarfAxeReldoAttr) {
			return nil
		}
		variant = "an-axe-fit-for-a-king-talking-to-reldo-with-the-knight-s-sword-incomplete"
	case npcID == gdwarfThurgo:
		if stage < gdwarfStageItems || stage >= gdwarfStageComplete {
			return nil
		}
		if p81Has(p, gdwarfAxe, 1) || p81Has(p, gdwarfAxeSharp, 1) ||
			p81Has(p, gdwarfAxeSapph, 1) {
			variant = "an-axe-fit-for-a-king-talking-to-thurgo"
		} else {
			return nil
		}
	default:
		return nil
	}
	if variant == "" {
		return nil
	}
	return p81Variant(gdwarfPage, variant)
}

func (q *giantDwarf) rikiItemVariant(p *game.Player) string {
	clothes := p81Has(p, gdwarfClothes, 1) && q.modelState(p)&gdwarfModelCloth == 0
	boots := p81Has(p, gdwarfBoots, 1) && q.modelState(p)&gdwarfModelBoots == 0
	axe := p81Has(p, gdwarfAxeRestored, 1) && q.modelState(p)&gdwarfModelAxe == 0
	count := boolInt(clothes) + boolInt(boots) + boolInt(axe)
	switch {
	case count == 3:
		return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-with-all-items"
	case count == 2:
		return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-with-two-items-left"
	case count == 1 && clothes:
		return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-with-clothes-but-not-other-items"
	case count == 1 && axe:
		return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-with-the-battleaxe-but-not-other-items"
	case count == 1:
		return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-with-one-item-left"
	}
	return "the-head-of-a-dwarf-talking-to-riki-the-sculptor-s-model-before-giving-him-anything"
}

// ---- conditions ----

func (q *giantDwarf) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	points := q.points(p, event.NpcID)
	switch event.StepID {
	case "N3znPB", "-yx6aT":
		return p81Answer(k132aQuestComplete(q.rt, p, "between_a_rock"))
	case "9Rn-rN":
		return p81Answer(k132aQuestStage(q.rt, p, "between_a_rock") > 0 &&
			!k132aQuestComplete(q.rt, p, "between_a_rock"))
	case "QdoL7y":
		return p81Answer(k132aQuestStage(q.rt, p, "between_a_rock") == 0)
	case "M0J4St":
		return p81Answer(!k132aQuestComplete(q.rt, p, "between_a_rock"))
	case "ttjvy8":
		return p81Answer(!q.flag(p, gdwarfLibrarianAttr) && !p81Has(p, gdwarfBook, 1))
	case "QaXKTZ":
		return p81Answer(!p81Has(p, gdwarfBook, 1) && p.CarriedWeightGrams() > 30000)
	case "QoVouj":
		return p81Answer(!p81Has(p, gdwarfBook, 1) && p.CarriedWeightGrams() <= 30000)
	case "4DpV4g", "Lj6XV-":
		return p81Answer(p81Has(p, gdwarfBook, 1))
	case "1rEz3k":
		return p81Answer(!q.flag(p, gdwarfLibrarianAttr))
	case "IBBd2G":
		return p81Answer(q.flag(p, gdwarfLibrarianAttr) &&
			!p81Has(p, gdwarfBook, 1) && !q.flag(p, gdwarfBookAttr))
	case "cNtTV7":
		if v, ok := q.lighting[p]; ok {
			return p81Answer(v)
		}
		return nil
	case "Cw1YG2":
		if v, ok := q.lighting[p]; ok {
			return p81Answer(!v)
		}
		return nil
	case "zBQbfw":
		return p81Answer(p81Attr(p, gdwarfMachineAttr) < gdwarfMachineLoad)
	case "yrtfGJ":
		return p81Answer(p81Has(p, gdwarfCoal, 1) && p81Has(p, gdwarfLogs, 1))
	case "29VfFc":
		return p81Answer(p81Attr(p, gdwarfMachineAttr) == gdwarfMachineLoad)
	case "C3OZ1G":
		return p81Answer(p81Attr(p, gdwarfMachineAttr) >= gdwarfMachineLit)
	case "oVsHBb":
		if v, ok := q.watching[p]; ok {
			return p81Answer(v)
		}
		return nil
	case "JMNr1p":
		if v, ok := q.watching[p]; ok {
			return p81Answer(!v)
		}
		return nil
	case "6GAow8":
		return p81Answer(q.bootCase[p] == "inside")
	case "iXgjbD", "3LEU5t", "JzxMzW", "sftv2b", "voELv5":
		return p81Answer(false)
	case "EiiuPN":
		return p81Answer(q.bootCase[p] == "los")
	case "tFYZ8M":
		return p81Answer(q.bootCase[p] == "clear")
	case "vl8wAf":
		return p81Answer(boolInt(p81Has(p, gdwarfLeftBoot, 1))+
			boolInt(p81Has(p, gdwarfRightBoot, 1)) == 1)
	case "vaffGf":
		return p81Answer(p81Has(p, gdwarfLeftBoot, 1) && p81Has(p, gdwarfRightBoot, 1))
	case "k_3nAW":
		return p81Answer(p81Has(p, gdwarfBoots, 1))
	case "pvB8bs":
		lvl := p.Skills().CurrentLevel(game.SkillSmithing)
		return p81Answer(lvl >= 1 && lvl <= 29)
	case "TCZDxp":
		lvl := p.Skills().CurrentLevel(game.SkillSmithing)
		return p81Answer(lvl >= 30 && lvl <= 74)
	case "LEwBqL":
		lvl := p.Skills().CurrentLevel(game.SkillSmithing)
		return p81Answer(lvl >= 75 && lvl <= 98)
	case "TjCJmD":
		return p81Answer(p.Skills().CurrentLevel(game.SkillSmithing) >= 99)
	case "4ue8O5", "Jw2WnN", "krV4vt":
		return p81Answer(!k132aQuestComplete(q.rt, p, "the_knights_sword"))
	case "LDHm8p", "a4sPGm", "0m9UNv":
		return p81Answer(k132aQuestComplete(q.rt, p, "the_knights_sword"))
	case "sQb13v":
		return p81Answer(q.hasAnyAxe(p))
	case "qL1UIV":
		return p81Answer(q.flag(p, gdwarfAxeStartAttr) && !q.hasAnyAxe(p))
	case "ejl4Ta":
		return p81Answer(p81Has(p, gdwarfAxeSapph, 1))
	case "Cm7FiC":
		return p81Answer(p81Has(p, gdwarfAxeSharp, 1))
	case "lQLlvm":
		return p81Answer(p81Has(p, gdwarfAxeRestored, 1))
	case "lHXWsz":
		return p81Answer(q.modelState(p)&gdwarfModelAxe != 0 ||
			q.stageOf(p) >= gdwarfStageConsortium)
	case "xlM8LZ":
		return p81Answer(!p81Has(p, gdwarfIronBar, 1))
	case "stP52K":
		return p81Answer(p81Has(p, gdwarfIronBar, 1))
	case "WfgzWH", "UH-MbK":
		return p81Answer(q.hasAnyAxe(p) && !p81Has(p, gdwarfAxeSapph, 1) &&
			!p81Has(p, gdwarfAxeRestored, 1))
	case "-w28Ah", "09akPM":
		return p81Answer(p81Has(p, gdwarfAxeSapph, 1) || p81Has(p, gdwarfAxeRestored, 1))
	case "en_Hhv", "WnLsAs", "HEWDLB":
		return p81Answer(p81Has(p, gdwarfPie, 1))
	case "FQow_g":
		return p81Answer(q.modelState(p)&gdwarfModelBoots == 0 && !p81Has(p, gdwarfBoots, 1))
	case "CZdTAG", "bKTj1I":
		if event.StepID == "bKTj1I" {
			return p81Answer(p81Has(p, gdwarfClothes, 1))
		}
		return p81Answer(p81Has(p, gdwarfBoots, 1))
	case "Oc0Nou":
		return p81Answer((q.modelState(p)&gdwarfModelBoots != 0 || p81Has(p, gdwarfBoots, 1)) &&
			q.modelState(p)&gdwarfModelCloth == 0 && !p81Has(p, gdwarfClothes, 1))
	case "tiFuDD":
		return p81Answer(q.modelState(p)&gdwarfModelBoots == 0 && !p81Has(p, gdwarfBoots, 1) &&
			q.modelState(p)&gdwarfModelCloth == 0 && !p81Has(p, gdwarfClothes, 1))
	case "hCNaGR":
		return p81Answer(q.modelState(p)&gdwarfModelAxe == 0 && !p81Has(p, gdwarfAxeRestored, 1))
	case "_CrNlB":
		return p81Answer(q.modelState(p)&gdwarfModelAxe == 0 &&
			(p81Has(p, gdwarfAxe, 1) || p81Has(p, gdwarfAxeSharp, 1) || p81Has(p, gdwarfAxeSapph, 1)))
	case "SmGxa5":
		return p81Answer(q.modelState(p)&gdwarfModelAxe == 0 && p81Has(p, gdwarfAxeRestored, 1))
	case "Mzu06u", "AlJWQd", "lWcEhC", "waIrdt", "TRnN0M", "Oto6R9":
		return p81Answer(points < 20)
	case "jzxdAM", "358NnA", "WG1P6M", "tRKFXE", "OsZ4_q":
		return p81Answer(points >= 20)
	case "j33FhT":
		return p81Answer(points >= 20 && points < 75)
	case "5mNpjN", "Rx8A7A", "pMsir8":
		return p81Answer(points >= 75)
	case "nhMUz4":
		return p81Answer(points < 75)
	case "OG9Fvx":
		task := q.activeTask(p)
		return p81Answer(task != nil && task.kind == "ore")
	case "b2W2BJ":
		task := q.activeTask(p)
		return p81Answer(task != nil && task.kind == "bar")
	case "Phv0rC":
		return p81Answer(!q.taskActive(p))
	case "DaQDI6", "idYwU6":
		return p81Answer(!q.flag(p, gdwarfJoinedAttr))
	case "98Qh1k":
		return p81Answer(q.flag(p, gdwarfJoinedAttr))
	case "RBg-Mt", "m5t76w":
		return p81Answer(points < 100)
	case "wJzWen", "yyCqHp":
		return p81Answer(points >= 100)
	case "eQt6ua":
		wearing := event.NpcID == 5990 && q.wearingHam(p)
		if wearing && !q.flag(p, gdwarfHamAttr) {
			if q.companyID(p) != 0 {
				q.addPoints(p, 20)
			} else {
				p.SetAttribute(gdwarfSavedPointsAttr(1), q.points(p, event.NpcID)+20)
			}
			p.SetAttribute(gdwarfHamAttr, true)
		}
		return p81Answer(wearing)
	case "SIqHdO", "8vyjs_":
		return p81Answer(true)
	}
	return nil
}

func (q *giantDwarf) wearingHam(p *game.Player) bool {
	pieces := 0
	for _, item := range p.Equipment().Items() {
		if gdwarfHamItems[item.ID()] {
			pieces++
		}
	}
	return pieces >= 3
}

// ---- dialogue events ----

func (q *giantDwarf) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.Text == "" {
		return
	}
	p, npcID, text := event.Player, event.NPCID, event.Text
	boatman := npcID == gdwarfBoatmanCity || npcID == gdwarfBoatmanMines ||
		npcID == gdwarfBoatmanAfter
	if boatman && text == "Yes, please take me." && q.stageOf(p) >= gdwarfStageStarted {
		q.boatmanJourney(p, npcID)
		return
	}
	_, isSecretary, isCompany := gdwarfCompanyForNpc(npcID)
	switch {
	case npcID == gdwarfSantiri &&
		(strings.HasPrefix(text, "I will entrust you with King Alvis' battleaxe") ||
			strings.HasPrefix(text, "I found it, actually")):
		if !q.hasAnyAxe(p) {
			p81Give(p, gdwarfAxe, 1)
			p.SetAttribute(gdwarfAxeStartAttr, true)
		}
	case npcID == gdwarfDromund && strings.HasPrefix(text, "Get out you pesky human!"):
		p.SetAttribute(gdwarfBootsAttr, gdwarfBootsDrom)
	case npcID == gdwarfVermundi &&
		strings.HasPrefix(text, "Great, thanks a lot, I'll check out the library!"):
		p.SetAttribute(gdwarfClothesAttr, gdwarfClothesTold)
	case isCompany && isSecretary:
		if strings.HasPrefix(text, "I've completed your task! Here is your ore!") {
			q.completeTask(p, "ore")
		} else if strings.HasPrefix(text, "We need ") {
			q.ensurePendingTask(p, "ore")
		}
	case isCompany && !isSecretary:
		if strings.HasPrefix(text, "I've completed your task! Here are your bars!") {
			q.completeTask(p, "bar")
		} else if strings.HasPrefix(text, "We need ") {
			q.ensurePendingTask(p, "bar")
		} else if strings.HasPrefix(text, "It is agreed then!") {
			q.joinCompany(p, npcID)
		}
	}
	// Fill placeholders in spoken lines.
	out := text
	task := q.activeTask(p)
	if task == nil {
		task = q.pendingTask(p)
	}
	if task != nil {
		out = strings.ReplaceAll(out, "in the next [number] minutes",
			"in the next "+itoa(gdwarfTaskMinutes(task))+" minutes")
		out = strings.ReplaceAll(out, "[number]", itoa(task.amount))
		out = strings.ReplaceAll(out,
			"[copper ore/tin ore/clay/iron ore/silver ore/coal/gold ore/mithril ore]", task.name)
		out = strings.ReplaceAll(out, "[bronze/iron/steel/silver/gold/mithril]", task.name)
	}
	if company, _, ok := gdwarfCompanyForNpc(npcID); ok {
		out = strings.ReplaceAll(out, "[company name]", company.name)
	} else if company, ok := gdwarfCompanyByID(q.companyID(p)); ok {
		out = strings.ReplaceAll(out, "[company name]", company.name)
		out = strings.ReplaceAll(out, "[chosen company name]", company.name)
	}
	if out != text {
		event.Text = out
	}
}

func (q *giantDwarf) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID := event.Player, event.NPCID
	boatman := npcID == gdwarfBoatmanCity || npcID == gdwarfBoatmanMines ||
		npcID == gdwarfBoatmanAfter || npcID == gdwarfBoatmanRoot
	_, isSecretary, isCompany := gdwarfCompanyForNpc(npcID)
	switch {
	case boatman && event.Option == "Yes." && q.stageOf(p) == 0:
		if missing := q.missingRequirements(p); len(missing) > 0 {
			p.SendMessage("You need " + strings.Join(missing, ", ") +
				" to start The Giant Dwarf.")
			event.End = true
			return
		}
		q.setStage(p, gdwarfStageStarted)
		q.syncVarbits(p)
	case (boatman || npcID == gdwarfVeldaban || npcID == gdwarfVeldaban2) &&
		event.Option == "Yes, I will do this." && q.stageOf(p) < gdwarfStageBlasidar:
		q.setStage(p, gdwarfStageBlasidar)
	case npcID == gdwarfBlasidar && event.Option == "Yes, I will do this.":
		p.SetAttribute(gdwarfDeclinedAttr, false)
		if q.stageOf(p) < gdwarfStageItems {
			q.setStage(p, gdwarfStageItems)
		}
	case npcID == gdwarfBlasidar && event.Option == "No, I can't be bothered.":
		p.SetAttribute(gdwarfDeclinedAttr, true)
	case npcID == gdwarfVermundi &&
		event.Option == "Yes, I'm looking for some special clothes." &&
		p81Attr(p, gdwarfClothesAttr) == gdwarfClothesNone:
		p.SetAttribute(gdwarfClothesAttr, gdwarfClothesTold)
	case npcID == gdwarfLibrarian &&
		event.Option == "Do you know anything about King Alvis' clothes?":
		p.SetAttribute(gdwarfLibrarianAttr, true)
	case npcID == gdwarfLibrarian &&
		event.Option == "Can you help me find an Imcando dwarf?":
		p.SetAttribute(gdwarfAxeLibAttr, true)
	case (npcID == gdwarfReldo || npcID == gdwarfReldo2 || npcID == gdwarfReldoNew) &&
		event.Option == "What do you know about the Imcando dwarves?":
		p.SetAttribute(gdwarfAxeReldoAttr, true)
	case npcID == gdwarfSaro &&
		event.Option == "Yes, I'm looking for a pair of special boots." &&
		p81Attr(p, gdwarfBootsAttr) == 0:
		p.SetAttribute(gdwarfBootsAttr, gdwarfBootsSaro)
	case npcID == gdwarfThurgo && event.Option == "Explore the area before returning.":
		q.skipRet[p] = true
	case isCompany && event.Option == "I'll take it.":
		q.promoteTask(p, npcID)
	case isCompany && event.Option == "No thanks.":
		q.cancelPending(p, npcID)
	case isCompany && !isSecretary &&
		event.Option == "I'd like to officially join your company." &&
		q.points(p, npcID) >= 100:
		q.joinCompany(p, npcID)
	}
}

func (q *giantDwarf) repairAxe(p *game.Player) {
	if !p81Has(p, gdwarfIronBar, 1) {
		return
	}
	p81Delete(p, gdwarfIronBar, 1)
	if p81Has(p, gdwarfAxeSapph, 1) {
		p81Delete(p, gdwarfAxeSapph, 1)
		p81Give(p, gdwarfAxeRestored, 1)
		p.SetAttribute(gdwarfFixedAxeAttr, true)
		return
	}
	if p81Has(p, gdwarfAxe, 1) {
		p81Delete(p, gdwarfAxe, 1)
		p81Give(p, gdwarfAxeSharp, 1)
	}
}

func (q *giantDwarf) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch event.StepID {
	case "RV7CMp", "2B7gDn", "GVSGRf":
		event.Handled = true // boat opening / offer remainder (transcript-only)
	case "rbNSPj":
		event.Handled = true
		if q.stageOf(p) != gdwarfStageStarted {
			event.End = true
			return
		}
		p81Move(p, gdwarfHQTile)
	case "TWPrRb":
		event.Handled = true
		if q.stageOf(p) < gdwarfStageStarted {
			event.End = true
		}
	case "3nitJs":
		if !p81Has(p, gdwarfBook, 1) {
			p81Give(p, gdwarfBook, 1)
		}
	case "pJyVnt":
		event.Handled = true
		p81Delete(p, gdwarfBook, 1)
		p.SetAttribute(gdwarfBookAttr, true)
		p.SetAttribute(gdwarfClothesAttr, gdwarfClothesBook)
		q.syncVarbits(p)
	case "23dies":
		p.SetAttribute(gdwarfMachineAttr, gdwarfMachineLit)
	case "xcf363":
		event.Handled = true
		if !p81Has(p, gdwarfCoins, 200) {
			p.SendMessage("You need 200 coins to pay Vermundi.")
			return
		}
		if !p81Has(p, gdwarfClothes, 1) && p81FreeSlots(p) < 1 &&
			p.Inventory().GetAmount(gdwarfCoins) > 200 {
			p.SendMessage("You couldn't hold all those items.")
			return
		}
		p81Delete(p, gdwarfCoins, 200)
		if !p81Has(p, gdwarfClothes, 1) {
			p81Give(p, gdwarfClothes, 1)
		}
		p.SetAttribute(gdwarfClothesAttr, gdwarfClothesDone)
	case "TtgU-I":
		event.Handled = true
		p81Delete(p, gdwarfLeftBoot, 1)
		p81Delete(p, gdwarfRightBoot, 1)
		if !p81Has(p, gdwarfBoots, 1) {
			p81Give(p, gdwarfBoots, 1)
		}
		p.SetAttribute(gdwarfPairAttr, true)
		q.syncVarbits(p)
	case "zNGGt4":
		event.Handled = true
		q.repairAxe(p)
		q.syncVarbits(p)
	case "e14etm":
		p81Delete(p, gdwarfPie, 1)
		p.SetAttribute(gdwarfPieAttr, true)
		q.syncVarbits(p)
	case "e1zjyh":
		event.Handled = true
		event.End = true
		if q.skipRet[p] {
			delete(q.skipRet, p)
			return
		}
		p81Move(p, gdwarfBlasidarTile)
	case "hd3pA-":
		event.Handled = true
		q.setStage(p, gdwarfStageConsortium)
	case "hp1hc7":
		q.setStage(p, gdwarfStageVeldaban)
	case "LsMtIf":
		event.Handled = true
		q.rt.startTranscript(p, gdwarfVeldaban, gdwarfPage,
			"art-by-committee-the-consortium-meeting", nil)
	case "lEFN0h":
		event.Handled = true
		event.End = true
		if !q.quest.IsComplete(p) {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "IZ752f":
		event.Handled = true
		if !p81Has(p, gdwarfMeetingNotes, 1) {
			p81Give(p, gdwarfMeetingNotes, 1)
		}
		if !q.quest.IsComplete(p) && q.stageOf(p) >= gdwarfStageVeldaban {
			q.quest.Complete(p, CompleteOptions{})
		}
	case "n9xSMg", "vjghj9":
		event.Handled = true
		p81Delete(p, gdwarfClothes, 1)
		q.setModelBit(p, gdwarfModelCloth)
	case "LnIhkv":
		event.Handled = true
		p81Delete(p, gdwarfBoots, 1)
		q.setModelBit(p, gdwarfModelBoots)
	case "JeBfp-", "RPHNH1":
		event.Handled = true
		p81Delete(p, gdwarfAxeRestored, 1)
		q.setModelBit(p, gdwarfModelAxe)
	}
}

// ---- NPC / item / object interactions ----

func (q *giantDwarf) boatmanJourney(p *game.Player, npcID int) bool {
	if q.stageOf(p) < gdwarfStageStarted {
		return false
	}
	if npcID == gdwarfBoatmanCity {
		p81Move(p, gdwarfMinesLanding)
	} else {
		p81Move(p, gdwarfCityLanding)
	}
	return true
}

func (q *giantDwarf) handleConsortium(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID := event.Player, event.NpcID
	stage := q.stageOf(p)
	if stage < gdwarfStageConsortium || stage >= gdwarfStageVeldaban {
		return false
	}
	q.expireTask(p)
	if npcID == gdwarfRedAxeSec {
		q.rt.startTranscript(p, npcID, gdwarfPage,
			"the-head-of-a-dwarf-talking-to-a-company-secretary-talking-to-the-red-axe-secretary", nil)
		return true
	}
	if npcID == gdwarfRedAxeDir {
		q.rt.startTranscript(p, npcID, gdwarfPage,
			"the-head-of-a-dwarf-talking-to-a-company-director-talking-to-the-red-axe-director", nil)
		return true
	}
	company, isSecretary, ok := gdwarfCompanyForNpc(npcID)
	if !ok {
		return false
	}
	task := q.activeTask(p)
	hasItems := task != nil && p81Has(p, task.itemID, task.amount)
	if isSecretary {
		if !q.switchCompany(p, company) {
			return true
		}
		variant := "the-head-of-a-dwarf-talking-to-a-company-secretary"
		if task != nil && task.kind == "ore" && hasItems {
			variant = "the-head-of-a-dwarf-talking-to-a-company-secretary-turning-in-items"
		}
		q.rt.startTranscript(p, npcID, gdwarfPage, variant, nil)
		return true
	}
	if q.companyID(p) != company.id {
		return true
	}
	variant := "the-head-of-a-dwarf-talking-to-a-company-director"
	if task != nil && task.kind == "bar" && hasItems {
		variant = "the-head-of-a-dwarf-talking-to-a-company-director-turning-in-items"
	}
	q.rt.startTranscript(p, npcID, gdwarfPage, variant, nil)
	return true
}

func (q *giantDwarf) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || event.ObjectID != gdwarfMachineObj {
		return
	}
	p := event.Player
	if q.stageOf(p) < gdwarfStageItems ||
		p81Attr(p, gdwarfClothesAttr) < gdwarfClothesBook {
		return
	}
	switch event.ItemID {
	case gdwarfCoal, gdwarfLogs:
		event.Handled = true
		if p81Attr(p, gdwarfMachineAttr) >= gdwarfMachineLoad {
			p.SendMessage("The spinning machine already has coal and logs in it.")
			return
		}
		if !p81Has(p, gdwarfCoal, 1) || !p81Has(p, gdwarfLogs, 1) {
			p.SendMessage("You need both some coal and some logs to fuel the spinning machine.")
			return
		}
		p81Delete(p, gdwarfCoal, 1)
		p81Delete(p, gdwarfLogs, 1)
		p.SetAttribute(gdwarfMachineAttr, gdwarfMachineLoad)
		p.SendMessage("You load the spinning machine with coal and logs.")
	case gdwarfTinderbox:
		event.Handled = true
		if p81Attr(p, gdwarfMachineAttr) >= gdwarfMachineLit {
			q.rt.startTranscript(p, gdwarfVermundi, gdwarfPage,
				"clothes-fit-for-a-king-attempting-to-light-the-spinning-machine-after-it-is-already-lit", nil)
			return
		}
		if p81Attr(p, gdwarfMachineAttr) != gdwarfMachineLoad {
			p.SendMessage("There is nothing in the spinning machine to light. It needs coal and logs first.")
			return
		}
		success := p.Skills().CurrentLevel(game.SkillFiremaking) >= 16
		q.lighting[p] = success
		if success {
			p.SetAttribute(gdwarfMachineAttr, gdwarfMachineLit)
		}
		q.rt.startTranscript(p, gdwarfVermundi, gdwarfPage,
			"clothes-fit-for-a-king-lighting-the-spinning-machine", nil)
		delete(q.lighting, p)
	}
}

func (q *giantDwarf) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	axeID := 0
	if event.UsedItemID == gdwarfSapphire {
		axeID = event.UsedWithItemID
	} else if event.UsedWithItemID == gdwarfSapphire {
		axeID = event.UsedItemID
	} else {
		return
	}
	if axeID != gdwarfAxe && axeID != gdwarfAxeSharp &&
		axeID != gdwarfAxeSapph && axeID != gdwarfAxeRestored {
		return
	}
	event.Handled = true
	if !q.flag(p, gdwarfAxeStartAttr) || axeID == gdwarfAxeSapph ||
		axeID == gdwarfAxeRestored {
		return
	}
	if p.Skills().CurrentLevel(game.SkillCrafting) < 12 {
		p.SendMessage("You need a Crafting level of 12 to set the sapphires.")
		return
	}
	if !p81Has(p, gdwarfSapphire, 3) {
		p.SendMessage("You need 3 cut sapphires.")
		return
	}
	p81Delete(p, gdwarfSapphire, 3)
	if axeID == gdwarfAxe {
		p81Delete(p, gdwarfAxe, 1)
		p81Give(p, gdwarfAxeSapph, 1)
		q.rt.startTranscript(p, gdwarfSantiri, gdwarfPage,
			"an-axe-fit-for-a-king-using-sapphires-on-the-axe-before-having-thurgo-repair-it", nil)
		return
	}
	p81Delete(p, gdwarfAxeSharp, 1)
	p81Give(p, gdwarfAxeRestored, 1)
	p.SetAttribute(gdwarfFixedAxeAttr, true)
	q.syncVarbits(p)
	q.rt.startTranscript(p, gdwarfSantiri, gdwarfPage,
		"an-axe-fit-for-a-king-using-the-sapphires-on-the-axe-after-having-thurgo-repair-it", nil)
}

func (q *giantDwarf) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.ItemID == gdwarfLeftBoot || event.ItemID == gdwarfRightBoot:
		if event.Option == "Wear" {
			event.Handled = true
			q.rt.startTranscript(p, gdwarfDromund, gdwarfPage,
				"boots-fit-for-a-king-wearing-the-boots", nil)
		} else if event.Option == "Drop" {
			if p81Has(p, gdwarfLeftBoot, 1) && p81Has(p, gdwarfRightBoot, 1) {
				other := gdwarfRightBoot
				if event.ItemID == gdwarfRightBoot {
					other = gdwarfLeftBoot
				}
				p81Delete(p, other, 1)
			}
			q.rt.startTranscript(p, gdwarfDromund, gdwarfPage,
				"boots-fit-for-a-king-dropping-the-boots", nil)
		}
	case event.ItemID == gdwarfClothes && event.Option == "Wear":
		event.Handled = true
		q.rt.startTranscript(p, gdwarfVermundi, gdwarfPage,
			"clothes-fit-for-a-king-wearing-the-clothes", nil)
	case event.ItemID == gdwarfAxeRestored && event.Option == "Wield":
		event.Handled = true
		q.rt.startTranscript(p, gdwarfSantiri, gdwarfPage,
			"an-axe-fit-for-a-king-trying-to-wield-the-restored-axe", nil)
	}
}

func (q *giantDwarf) handleGroundPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.GroundItemID != gdwarfLeftBoot && event.GroundItemID != gdwarfRightBoot {
		return
	}
	play := func(variant string) {
		q.rt.startTranscript(p, gdwarfDromund, gdwarfPage, variant, nil)
	}
	if q.modelState(p)&gdwarfModelBoots != 0 || p81Has(p, gdwarfBoots, 1) {
		event.Handled = true
		play("boots-fit-for-a-king-trying-to-pick-up-the-left-or-right-boot-while-already-having-the-exquisite-boots")
		return
	}
	if q.stageOf(p) < gdwarfStageItems || p81Attr(p, gdwarfBootsAttr) < gdwarfBootsSaro {
		event.Handled = true
		play("boots-fit-for-a-king-trying-to-take-the-boots-before-talking-to-dromund")
		return
	}
	if p81Has(p, event.GroundItemID, 1) {
		return
	}
	watching := p81RandInt(2) == 0
	if event.GroundItemID == gdwarfLeftBoot {
		if p.Skills().CurrentLevel(game.SkillThieving) < 14 {
			event.Handled = true
			p.SendMessage("You need a Thieving level of 14 to steal this boot.")
			return
		}
		q.watching[p] = watching
		if watching {
			event.Handled = true
		}
		play("boots-fit-for-a-king-taking-the-left-boot")
		delete(q.watching, p)
		return
	}
	if watching {
		q.bootCase[p] = "los"
		event.Handled = true
	} else {
		q.bootCase[p] = "clear"
	}
	play("boots-fit-for-a-king-taking-the-right-boot")
	delete(q.bootCase, p)
}

func (q *giantDwarf) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.ObjectID != gdwarfBookcaseObj {
		return
	}
	stage := q.stageOf(event.Player)
	if stage < gdwarfStageBlasidar || stage >= gdwarfStageConsortium {
		return
	}
	event.Handled = true
	q.rt.startTranscript(event.Player, gdwarfLibrarian, gdwarfPage,
		"clothes-fit-for-a-king-retrieving-the-book", nil)
}

// ---- journal / registration ----

func (q *giantDwarf) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	line := func(label string, done bool) string {
		if done {
			return "<str>I have the " + label + " for the sculptor.</str>"
		}
		return "I still need the <col=800000>" + label + "</col>."
	}
	switch {
	case stage >= gdwarfStageComplete:
		return []string{
			"<str>The boat I rode to Keldagrim crashed into the statue of King Alvis.</str>",
			"<str>I helped Blasidar the sculptor rebuild it, gathering boots, clothes</str>",
			"<str>and the king's axe, and joined a consortium company so its director</str>",
			"<str>could sit atop the new statue.</str>", "",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= gdwarfStageVeldaban:
		return []string{
			"<str>I promised the director of my company that I would speak for them</str>",
			"<str>at the Consortium meeting.</str>",
			"I should meet <col=800000>Commander Veldaban</col> west of the bank",
			"and attend the meeting in the palace.",
		}
	case stage >= gdwarfStageConsortium:
		return []string{
			"<str>Riki has the boots, clothes and axe, and Blasidar has built the</str>",
			"<str>statue up to the neck.</str>",
			"I need a company's <col=800000>director</col> to convince the Consortium",
			"whose head the statue should receive.",
		}
	case stage >= gdwarfStageItems:
		return []string{
			"<str>Blasidar asked me to find a pair of boots, some clothes and a</str>",
			"<str>battleaxe fit for King Alvis' statue.</str>", "",
			line("boots", p81Has(p, gdwarfBoots, 1) || q.modelState(p)&gdwarfModelBoots != 0),
			line("clothes", p81Has(p, gdwarfClothes, 1) || q.modelState(p)&gdwarfModelCloth != 0),
			line("battleaxe", p81Has(p, gdwarfAxeRestored, 1) || q.modelState(p)&gdwarfModelAxe != 0),
		}
	case stage >= gdwarfStageBlasidar:
		return []string{"I should speak to <col=800000>Blasidar the sculptor</col> in Keldagrim-East."}
	case stage >= gdwarfStageStarted:
		return []string{
			"<str>The boat I rode to Keldagrim crashed into the statue of King Alvis.</str>",
			"I should speak to <col=800000>Commander Veldaban</col> in the Black",
			"Guard headquarters about helping to rebuild it.",
		}
	}
	return []string{
		"I can start this quest by talking to the",
		"<col=800000>Dwarven Boatman</col> by the River Kelda, east of Rellekka.",
	}
}

func registerGiantDwarf(rt *runtime, api *plugins.Api) *giantDwarf {
	q := &giantDwarf{
		rt: rt, api: api,
		now:      func() int64 { return time.Now().UnixMilli() },
		watching: map[*game.Player]bool{},
		bootCase: map[*game.Player]string{},
		lighting: map[*game.Player]bool{},
		skipRet:  map[*game.Player]bool{},
	}
	for _, attr := range []string{
		gdwarfClothesAttr, gdwarfLibrarianAttr, gdwarfMachineAttr,
		gdwarfBootsAttr, gdwarfAxeStartAttr, gdwarfAxeLibAttr,
		gdwarfAxeReldoAttr, gdwarfPieAttr, gdwarfBookAttr,
		gdwarfModelAttr, gdwarfPairAttr, gdwarfFixedAxeAttr,
		gdwarfDeclinedAttr, gdwarfCompanyAttr, gdwarfPointsAttr,
		gdwarfJoinedAttr, gdwarfHamAttr, gdwarfTaskKindAttr,
		gdwarfTaskItemAttr, gdwarfTaskAmtAttr, gdwarfTaskActAttr,
		gdwarfTaskDLAttr,
	} {
		api.PersistAttribute(attr)
	}
	for _, company := range gdwarfCompanies {
		api.PersistAttribute(gdwarfSavedPointsAttr(company.id))
	}
	rewards := []XPReward{
		{SkillID: game.SkillMining, Amount: 2500, Label: "Mining"},
		{SkillID: game.SkillSmithing, Amount: 2500, Label: "Smithing"},
		{SkillID: game.SkillCrafting, Amount: 2500, Label: "Crafting"},
		{SkillID: game.SkillMagic, Amount: 1500, Label: "Magic"},
		{SkillID: game.SkillThieving, Amount: 1500, Label: "Thieving"},
		{SkillID: game.SkillFiremaking, Amount: 1500, Label: "Firemaking"},
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "giant_dwarf", Name: gdwarfPage,
		VarpID: gdwarfVarp, HasVarp: true,
		VarbitID: gdwarfVarbitStage, HasVarbit: true,
		StartedValue:    intPtr(gdwarfStageStarted),
		CompletionValue: intPtr(gdwarfStageComplete),
		QuestPoints:     2,
		XPRewards:       rewards,
		OtherRewards:    []string{"Ability to do more delivery tasks for the company you joined"},
		BuildJournal:    q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if !opts.experience() {
				return
			}
			for _, reward := range rewards {
				p.Skills().AddExperiences(reward.SkillID, reward.Amount)
			}
		},
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	secretaryNames := []string{"Red Axe Secretary"}
	directorNames := []string{"Red Axe Director"}
	for _, company := range gdwarfCompanies {
		secretaryNames = append(secretaryNames, company.name+" Secretary")
		directorNames = append(directorNames, company.name+" Director")
	}
	api.OnNpcsInteraction(secretaryNames, map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleConsortium,
	})
	api.OnNpcsInteraction(directorNames, map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleConsortium,
	})
	api.OnNpcInteraction("Dwarven Boatman", map[string]plugins.NpcInteractionHandler{
		"Travel": func(event *plugins.NpcInteractionEvent) bool {
			if event == nil || event.Player == nil {
				return false
			}
			return q.boatmanJourney(event.Player, event.NpcID)
		},
	})
	noted := false
	api.OnItemOnObject(q.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(q.handleItemOnItem, nil)
	api.OnItemAction(q.handleItemAction)
	api.OnGroundItemPickup(q.handleGroundPickup)
	api.OnObjectInteraction(q.handleObject)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.syncVarbits(event.Player)
		}
	})
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			q.syncVarbits(p)
		}
	})
	return q
}
