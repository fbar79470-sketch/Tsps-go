package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Death on the Isle (members), ported from
// DeathOnTheIsle.Quest.js (~2,090 lines).
//
// Stages are the cache's doti varbit 11210 (varp 4401):
// 2 started, 4 uniform hunt, 6 window/uniform, 8 Adala
// inside, 10 uniform worn, 12 ready to enter, 14 entered
// the villa, 15 Patzi inside/guests met, 16 wine request,
// 18 wine investigated (cellar), 19 body found, 20
// arrested, 21 interrogated, 22 cellar done, 24 reported,
// 26 pickpocketing, 27 evidence handed in, 28 accusations,
// 30 Adala confronted, 32 fight resolved, 33 Adala gone,
// 34 accusation done, 36 theatre, 38 backstage intro,
// 40 backstage done, 42 on stage, 45 Naiatli confronted,
// 49 case closed, 50 complete. Flag varbits 11211-11258
// mirror the persisted quest.death_on_the_isle.* flags.
//
// Requirements: 34 Thieving, 32 Agility, Children of the
// Sun complete. Rewards: 2 Quest Points, 10,000 Thieving,
// 7,500 Agility and 5,000 Crafting XP; post-quest masks,
// butler's tray, costume needle and the Aldarin pendant
// teleport (icon/statue chain).
//
// Gaps / approximations (fail closed, named):
//   - No private accusation/stage scenes: the actors are
//     the world's spawns and the transcript variants play
//     in place; stage-combat strikes are transcript actions
//     only (no combat-method resolver seam is claimed).
//   - The butler gear swap stores item id/amount pairs per
//     slot (upstream also keeps item metadata); metadata is
//     lost across the swap.
//   - The Adala fight spawns an owner-only boss through
//     the api seam and resolves non-lethally at <=10 HP via
//     combat-hit/death hooks; without a spawn seam the
//     fight cannot start and the stage does not advance.
//   - Changing-bookshelf multi-locs are not re-placed;
//     the passage object crosses the cellar wall directly.
//   - Follower (pet) condition reads false: no pet seam is
//     consulted, matching a player with no follower.

const (
	dotiPage      = "Death on the Isle"
	dotiStartHook = "quest:death-on-the-isle:start"

	dotiVarp          = 4401
	dotiVarbit        = 11210
	dotiVarbitMask    = 11231
	dotiVarbitFight   = 11258
	dotiVarbitPendant = 11178
	dotiVarbitAtes    = 11232

	dotiStageStarted   = 2
	dotiStageUniform   = 6
	dotiStageAdalaIn   = 8
	dotiStageWorn      = 10
	dotiStageReady     = 12
	dotiStageEntered   = 14
	dotiStagePatziIn   = 15
	dotiStageWineReq   = 16
	dotiStageWine      = 18
	dotiStageBody      = 19
	dotiStageArrested  = 20
	dotiStageInterrog  = 21
	dotiStageCellar    = 22
	dotiStageReported  = 24
	dotiStagePickpock  = 26
	dotiStageEvidence  = 27
	dotiStageAccuse    = 28
	dotiStageAdalaGone = 33
	dotiStageAccDone   = 34
	dotiStageTheatre   = 36
	dotiStageBackstage = 40
	dotiStageOnStage   = 42
	dotiStageClosed    = 49
	dotiStageComplete  = 50

	dotiPatzi       = 13818
	dotiPatziPP     = 13819
	dotiAdala       = 13820
	dotiAdalaNoMask = 13822
	dotiAdalaPP     = 13823
	dotiAdalaBoss   = 13824
	dotiConst       = 13825
	dotiConstPP     = 13826
	dotiCozyac      = 13827
	dotiCozyacPP    = 13828
	dotiXocotla     = 13829
	dotiXocotlaPP   = 13830
	dotiPavo        = 13831
	dotiPavoPP      = 13832
	dotiButler      = 13833
	dotiStradius    = 13834
	dotiHutza       = 13835
	dotiHutza2      = 13836
	dotiCostumer    = 13837
	dotiNaiatli     = 13838
	dotiClodius     = 13839
	dotiWanderGuard = 13840
	dotiVillaGuard  = 13871
	dotiLiviusBody  = 13872
	dotiLivius      = 13873

	dotiUniformTopVilla    = 29914
	dotiUniformBottomVilla = 29915
	dotiUniformTop         = 29916
	dotiUniformBottom      = 29918
	dotiTray               = 29912
	dotiVillaTray          = 30156
	dotiCaseFile           = 29922
	dotiChestKey           = 29923
	dotiFlask              = 29925
	dotiNote               = 29926
	dotiContract           = 29927
	dotiLabels             = 29928
	dotiNeedle             = 29920
	dotiPropSword          = 29911
	dotiIcon               = 29897

	dotiObjWindow      = 54701
	dotiObjWine        = 54704
	dotiObjJug         = 54708
	dotiObjPottery     = 54709
	dotiObjStorage     = 54710
	dotiObjBox         = 54711
	dotiObjStool       = 54712
	dotiObjStairVilla  = 54716
	dotiObjStairBack   = 54717
	dotiObjRack        = 54718
	dotiObjRocks1      = 54720
	dotiObjRocks2      = 54721
	dotiObjRocksDown   = 54722
	dotiObjWardrobe    = 54723
	dotiObjWardrobe2   = 54724
	dotiObjShelfClosed = 54726
	dotiObjShelfOpen   = 54727
	dotiObjPassage     = 54728
	dotiObjCrate       = 54731
	dotiObjBackstage   = 54715
	dotiObjChest       = 54736
	dotiObjFountain    = 54738
	dotiObjFountain2   = 54739
	dotiObjEntryway    = 54707
	dotiObjDoor        = 54706
	dotiObjCellar      = 55047
	dotiObjStatue      = 54553

	dotiGearAttr       = "death-on-the-isle:held-gear"
	dotiVillaGearAttr  = "death-on-the-isle:villa-gear"
	dotiFinalFightAttr = "death-on-the-isle:final-fight"
	dotiVersionAttr    = "death-on-the-isle:stage-version"

	dotiFightWon  = 2
	dotiFightLost = 3
)

var (
	dotiMasks    = []int{29929, 29930, 29931, 29932, 29933}
	dotiEvidence = []int{dotiLabels, dotiNote, dotiFlask, dotiContract}
	dotiUniforms = []int{
		dotiUniformTopVilla, dotiUniformBottomVilla,
		dotiUniformTop, dotiUniformBottom,
	}
	// flag name -> sibling varbit (0 = no varbit).
	dotiFlagVarbits = map[string]int{
		"initial": 11230, "met.const": 11214, "met.cozyac": 11212,
		"met.pavo": 11213, "met.xocotla": 11211,
		"investigated.const": 11227, "investigated.cozyac": 11225,
		"investigated.pavo": 11226, "investigated.xocotla": 11224,
		"investigated.patzi": 11234,
		"questioned.const":   11244, "questioned.cozyac": 11243,
		"questioned.pavo": 11246, "questioned.xocotla": 11245,
		"questioned.patzi": 11247,
		"accused.const":    11240, "accused.cozyac": 11239,
		"accused.pavo": 11242, "accused.xocotla": 11241,
		"accused.patzi":     11248,
		"pickpocket.cozyac": 11216, "pickpocket.pavo": 11217,
		"pickpocket.xocotla": 11215, "pickpocket.adala": 11228,
		"inspected.flask": 11235, "inspected.labels": 11236,
		"inspected.letter": 11237, "inspected.contract": 11238,
		"clue.jug": 11218, "clue.pottery": 11219, "clue.storage": 11220,
		"clue.box": 11221, "clue.stool": 11222, "body": 11223,
		"backstage.bookshelf": 11250, "backstage.poison": 11251,
		"backstage.clothing": 11252, "chat.actors": 11253,
		"chat.bookshelf": 11254, "chat.poison": 11255,
		"chat.clothing": 11256, "given": 11233,
		"backstage.intro": 11249, "accusation.intro": 11257,
		"pickpocket.const": 0, "fight.active": 0, "fight.won": 0,
		"fight.lost": 0, "on.stage": 0, "clodius.done": 0,
		"chest.opened": 0, "icon.found": 0, "wine": 0,
	}
	dotiButlerTile   = game.Location{X: 1426, Y: 2919, Z: 0}
	dotiWindowOut    = game.Location{X: 1401, Y: 2966, Z: 0}
	dotiWindowIn     = game.Location{X: 1401, Y: 2967, Z: 0}
	dotiInsideParty  = game.Location{X: 1434, Y: 2934, Z: 0}
	dotiRoomIn       = game.Location{X: 1438, Y: 2938, Z: 0}
	dotiRoomOut      = game.Location{X: 1438, Y: 2940, Z: 0}
	dotiTopFloor     = game.Location{X: 1444, Y: 2935, Z: 2}
	dotiCellarIn     = game.Location{X: 1445, Y: 9337, Z: 0}
	dotiCellarOut    = game.Location{X: 1450, Y: 2934, Z: 0}
	dotiBackstageIn  = game.Location{X: 1466, Y: 9330, Z: 0}
	dotiTheatreOut   = game.Location{X: 1472, Y: 2926, Z: 0}
	dotiStageLanding = game.Location{X: 1470, Y: 2931, Z: 0}
	dotiRock1Top     = game.Location{X: 1471, Y: 2918, Z: 0}
	dotiRock2Top     = game.Location{X: 1477, Y: 2925, Z: 0}
	dotiFinalVilla   = game.Location{X: 1444, Y: 2934, Z: 0}
	dotiBossTile     = game.Location{X: 1446, Y: 2933, Z: 2}
)

type dotiGuest struct {
	key, intro, repeat, investigate, accuse, accused, post string
	evidence                                               int
}

var dotiGuests = map[int]dotiGuest{
	dotiConst: {"const", "inside-villa-lucens-talking-to-constantinius",
		"inside-villa-lucens-talking-to-constantinius-talking-to-constantinius-again",
		"the-investigation-talking-to-constantinius", "the-accusation-constantinius",
		"the-accusation-talking-to-constantinius-afterwards",
		"post-quest-dialogue-talking-to-constantinius", 0},
	dotiCozyac: {"cozyac", "inside-villa-lucens-talking-to-cozyac",
		"inside-villa-lucens-talking-to-cozyac-talking-to-cozyac-again",
		"the-investigation-talking-to-cozyac", "the-accusation-cozyac",
		"the-accusation-talking-to-cozyac-afterwards",
		"the-accusation-talking-to-cozyac-afterwards", dotiNote},
	dotiXocotla: {"xocotla", "inside-villa-lucens-talking-to-xocotla",
		"inside-villa-lucens-talking-to-xocotla-again",
		"the-investigation-talking-to-xocotla", "the-accusation-xocotla",
		"the-accusation-talking-to-xocotla-afterwards",
		"the-accusation-talking-to-xocotla-afterwards", dotiContract},
	dotiPavo: {"pavo", "inside-villa-lucens-talking-to-pavo",
		"inside-villa-lucens-talking-to-pavo-again",
		"the-investigation-talking-to-pavo", "the-accusation-pavo",
		"the-accusation-talking-to-pavo-afterwards",
		"the-accusation-talking-to-pavo-afterwards", dotiFlask},
}

func init() {
	dotiGuests[dotiConstPP] = dotiGuests[dotiConst]
	dotiGuests[dotiCozyacPP] = dotiGuests[dotiCozyac]
	dotiGuests[dotiXocotlaPP] = dotiGuests[dotiXocotla]
	dotiGuests[dotiPavoPP] = dotiGuests[dotiPavo]
}

type deathOnTheIsle struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	boss  map[*game.Player]*game.NPC
}

func (q *deathOnTheIsle) stageOf(p *game.Player) int { return q.quest.GetStage(p) }

func dotiFlagKey(name string) string { return "quest.death_on_the_isle." + name }

func (q *deathOnTheIsle) flag(p *game.Player, name string) bool {
	return p81Flag(p, dotiFlagKey(name))
}

func (q *deathOnTheIsle) setFlag(p *game.Player, name string, on bool) {
	p81SetFlag(p, dotiFlagKey(name), on)
	if on {
		if varbit := dotiFlagVarbits[name]; varbit != 0 {
			pogSendVarbit(p, varbit, 1)
		}
	}
}

func (q *deathOnTheIsle) meetsRequirements(p *game.Player) bool {
	return p.Skills().MaxLevel(game.SkillThieving) >= 34 &&
		p.Skills().MaxLevel(game.SkillAgility) >= 32 &&
		k132aQuestComplete(q.rt, p, "children_of_the_sun")
}

func (q *deathOnTheIsle) play(p *game.Player, npcID int, variant string) bool {
	return q.rt.startTranscript(p, npcID, dotiPage, variant, nil)
}

func (q *deathOnTheIsle) hasAnyUniform(p *game.Player) bool {
	for _, id := range dotiUniforms {
		if p81Has(p, id, 1) {
			return true
		}
	}
	return false
}

func (q *deathOnTheIsle) wearingUniform(p *game.Player) bool {
	top := p.Equipment().ItemAt(game.BodySlot).ID()
	bottom := p.Equipment().ItemAt(game.LegSlot).ID()
	topOK := top == dotiUniformTopVilla || top == dotiUniformTop
	bottomOK := bottom == dotiUniformBottomVilla || bottom == dotiUniformBottom
	return topOK && bottomOK
}

func (q *deathOnTheIsle) allFlags(p *game.Player, names ...string) bool {
	for _, name := range names {
		if !q.flag(p, name) {
			return false
		}
	}
	return true
}

func (q *deathOnTheIsle) allMet(p *game.Player) bool {
	return q.allFlags(p, "met.const", "met.cozyac", "met.pavo", "met.xocotla")
}
func (q *deathOnTheIsle) allQuestioned(p *game.Player) bool {
	return q.allFlags(p, "questioned.const", "questioned.cozyac",
		"questioned.pavo", "questioned.xocotla")
}
func (q *deathOnTheIsle) allClues(p *game.Player) bool {
	return q.allFlags(p, "clue.jug", "clue.pottery", "clue.storage",
		"clue.box", "clue.stool", "body")
}
func (q *deathOnTheIsle) allEvidence(p *game.Player) bool {
	return q.allFlags(p, "pickpocket.adala", "pickpocket.cozyac",
		"pickpocket.pavo", "pickpocket.xocotla", "inspected.labels",
		"inspected.letter", "inspected.flask", "inspected.contract")
}
func (q *deathOnTheIsle) holdsEvidence(p *game.Player) bool {
	for _, id := range dotiEvidence {
		if !p81Has(p, id, 1) {
			return false
		}
	}
	return true
}

func (q *deathOnTheIsle) maybeClueStage(p *game.Player) {
	if q.stageOf(p) >= dotiStageInterrog && q.allClues(p) &&
		q.stageOf(p) < dotiStageCellar {
		q.quest.SetStage(p, dotiStageCellar)
	}
}

func (q *deathOnTheIsle) maybeBackstageStage(p *game.Player) {
	if q.allFlags(p, "backstage.bookshelf", "backstage.poison",
		"backstage.clothing", "chat.bookshelf", "chat.clothing",
		"chat.poison", "chat.actors") && q.stageOf(p) < dotiStageBackstage {
		q.quest.SetStage(p, dotiStageBackstage)
	}
}

func (q *deathOnTheIsle) maskAssignment(p *game.Player) int {
	v := p81Attr(p, dotiFlagKey("mask"))
	if v < 1 || v > len(dotiMasks) {
		return 1
	}
	return v
}

// ---- gear swap ----

func dotiSaveContainer(items []game.Item) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = []any{item.ID(), item.Amount()}
	}
	return out
}

func dotiLoadContainer(raw any, size int) []game.Item {
	items := make([]game.Item, size)
	for i := range items {
		items[i] = game.NewItem(-1, 0)
	}
	list, _ := raw.([]any)
	for i, entry := range list {
		if i >= size {
			break
		}
		pair, _ := entry.([]any)
		if len(pair) == 2 {
			items[i] = game.NewItem(attrInt(pair[0]), attrInt(pair[1]))
		}
	}
	return items
}

// swapGear stores the current containers under outgoing and
// installs the ones saved under incoming (or defaults).
func (q *deathOnTheIsle) swapGear(p *game.Player, outgoing, incoming string,
	defaultInv, defaultEq []game.Item) bool {
	savedInv := p.GetAttribute(incoming + ":inventory")
	savedEq := p.GetAttribute(incoming + ":equipment")
	if savedInv == nil && defaultInv == nil {
		return false
	}
	p.SetAttribute(outgoing+":inventory", dotiSaveContainer(p.Inventory().Items()))
	p.SetAttribute(outgoing+":equipment", dotiSaveContainer(p.Equipment().Items()))
	if savedInv != nil {
		p.Inventory().SetItems(dotiLoadContainer(savedInv, 28))
		p.Equipment().SetItems(dotiLoadContainer(savedEq, 14))
	} else {
		p.Inventory().SetItems(defaultInv)
		p.Equipment().SetItems(defaultEq)
	}
	p.SetAttribute(incoming+":inventory", nil)
	p.SetAttribute(incoming+":equipment", nil)
	p.Inventory().RefreshItems()
	p.Equipment().RefreshItems()
	return true
}

func (q *deathOnTheIsle) ownGear(p *game.Player) bool {
	return p.GetAttribute(dotiGearAttr+":inventory") != nil
}

func (q *deathOnTheIsle) enterVilla(p *game.Player) {
	if q.stageOf(p) < dotiStageReady {
		return
	}
	if !q.ownGear(p) {
		inv := make([]game.Item, 28)
		eq := make([]game.Item, 14)
		for i := range inv {
			inv[i] = game.NewItem(-1, 0)
		}
		for i := range eq {
			eq[i] = game.NewItem(-1, 0)
		}
		eq[game.BodySlot] = game.NewItem(dotiUniformTopVilla, 1)
		eq[game.LegSlot] = game.NewItem(dotiUniformBottomVilla, 1)
		eq[game.HeadSlot] = game.NewItem(dotiMasks[q.maskAssignment(p)-1], 1)
		eq[game.WeaponSlot] = game.NewItem(dotiVillaTray, 1)
		q.swapGear(p, dotiGearAttr, dotiVillaGearAttr, inv, eq)
	}
	if q.stageOf(p) < dotiStageEntered {
		q.quest.SetStage(p, dotiStageEntered)
	}
	p81Move(p, dotiInsideParty)
}

func (q *deathOnTheIsle) leaveVilla(p *game.Player) {
	if !q.ownGear(p) {
		return
	}
	q.swapGear(p, dotiVillaGearAttr, dotiGearAttr, nil, nil)
	p81Move(p, dotiButlerTile)
}

// ---- variant selection ----

const dotiUniformTalk = "getting-a-uniform-talking-to-adala-or-patzi-with-a-uniform"

func (q *deathOnTheIsle) patziVariant(p *game.Player, npcID int) string {
	stage := q.stageOf(p)
	switch {
	case q.quest.IsComplete(p):
		return "post-quest-dialogue-talking-to-patzi"
	case stage < dotiStageStarted:
		if npcID == dotiPatzi {
			return "starting-the-quest"
		}
		return ""
	case stage < dotiStageAdalaIn:
		if q.hasAnyUniform(p) || q.wearingUniform(p) {
			return dotiUniformTalk
		}
		return "getting-a-uniform-talking-to-patzi-without-a-uniform"
	case stage < dotiStageEntered:
		return "getting-a-uniform-talking-to-patzi-after-adala-is-gone"
	case stage < dotiStageWineReq:
		if stage < dotiStagePatziIn {
			return "inside-villa-lucens-talking-to-patzi"
		}
		if q.allMet(p) {
			return "inside-villa-lucens-talking-to-patzi-after-talking-to-everyone-else"
		}
		return "inside-villa-lucens-talking-to-patzi-talking-to-patzi-again"
	case stage < dotiStageInterrog:
		return "inside-villa-lucens-talking-to-patzi-again"
	case stage < dotiStageAccuse:
		return "the-investigation-talking-to-adala-or-patzi"
	case stage < dotiStageAdalaGone:
		return "the-accusation-adala-and-patzi"
	}
	return ""
}

func (q *deathOnTheIsle) adalaVariant(p *game.Player) string {
	stage := q.stageOf(p)
	switch {
	case q.quest.IsComplete(p):
		return ""
	case stage < dotiStageAdalaIn:
		if q.hasAnyUniform(p) || q.wearingUniform(p) {
			return dotiUniformTalk
		}
		return "getting-a-uniform-talking-to-adala-without-a-uniform"
	case stage >= dotiStageInterrog && stage < dotiStageAccuse:
		return "the-investigation-talking-to-adala-or-patzi"
	case stage >= dotiStageAccuse && stage < dotiStageAdalaGone:
		return "the-accusation-adala-and-patzi"
	}
	return ""
}

func (q *deathOnTheIsle) guestVariant(p *game.Player, npcID int) string {
	guest, ok := dotiGuests[npcID]
	if !ok {
		return ""
	}
	stage := q.stageOf(p)
	switch {
	case q.quest.IsComplete(p):
		return guest.post
	case stage >= dotiStageAccuse && stage < dotiStageAdalaGone:
		if q.flag(p, "accused."+guest.key) {
			return guest.accused
		}
		return guest.accuse
	case stage >= dotiStageInterrog && stage < dotiStageEvidence:
		return guest.investigate
	case stage >= dotiStageEntered && stage < dotiStageWine:
		if q.flag(p, "met."+guest.key) {
			return guest.repeat
		}
		return guest.intro
	}
	return ""
}

func (q *deathOnTheIsle) guardsVariant(p *game.Player, npcID int) string {
	stage := q.stageOf(p)
	hutza := npcID == dotiHutza || npcID == dotiHutza2
	switch {
	case q.quest.IsComplete(p):
		if hutza {
			return "post-quest-dialogue-talking-to-hutza"
		}
		return "post-quest-dialogue-talking-to-stradius"
	case stage >= dotiStageClosed:
		return "the-stage-attacking-naiatli-again"
	case stage >= dotiStageOnStage:
		if q.flag(p, "on.stage") {
			return "the-stage-talking-to-hutza"
		}
		return "the-stage-talking-to-hutza-or-stradius"
	case stage >= dotiStageBackstage:
		return "the-backstage-talking-to-hutza-or-stradius-after-investigating-the-backstage"
	case stage >= dotiStageTheatre:
		if !q.flag(p, "backstage.intro") {
			return "the-backstage-talking-to-hutza-or-stradius"
		}
		return "the-backstage-talking-to-hutza-or-stradius-without-investigating-the-backstage"
	case stage >= dotiStageAdalaGone:
		if stage < dotiStageAccDone {
			return "the-accusation-fighting-adala"
		}
		if hutza {
			return "the-accusation-talking-to-hutza"
		}
		return "the-accusation-talking-to-stradius"
	case stage >= dotiStageAccuse:
		if hutza {
			return "the-accusation-talking-to-hutza"
		}
		return "the-accusation-talking-to-stradius"
	case stage >= dotiStageEvidence:
		if q.allEvidence(p) && q.flag(p, "given") {
			return "the-investigation-talking-to-hutza-or-stradius-after-giving-them-the-evidence"
		}
		return "the-investigation-talking-to-hutza-or-stradius-after-pickpocketing-everyone"
	case stage >= dotiStagePickpock:
		if q.allEvidence(p) && (q.flag(p, "given") || q.holdsEvidence(p)) {
			return "the-investigation-talking-to-hutza-or-stradius-after-pickpocketing-everyone"
		}
		return "the-investigation-talking-to-hutza-or-stradius-without-pickpocketing-everyone"
	case stage >= dotiStageCellar:
		if q.allClues(p) {
			return "the-investigation-talking-to-hutza-or-stradius-after-investigating-everything"
		}
		return "the-investigation-talking-to-hutza-or-stradius"
	case stage == dotiStageArrested || stage == dotiStageBody:
		return "inside-villa-lucens-talking-to-hutza-or-stradius-after-interrupting-conversation"
	case stage >= dotiStageInterrog:
		return "the-investigation-talking-to-hutza-or-stradius"
	}
	return ""
}

// ---- NPC interactions ----

func (q *deathOnTheIsle) handleNpc(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p, npcID := event.Player, event.NpcID
	action := p81NpcOptionOf(event)
	talk := func(variant string) bool {
		if variant == "" {
			return true // quest NPC: claim, never fall through
		}
		q.play(p, npcID, variant)
		return true
	}
	if guest, ok := dotiGuests[npcID]; ok {
		switch action {
		case "Talk-to":
			variant := q.guestVariant(p, npcID)
			if variant == guest.investigate {
				q.setFlag(p, "investigated."+guest.key, true)
			}
			if variant == guest.accuse {
				q.setFlag(p, "questioned."+guest.key, true)
			}
			return talk(variant)
		case "Pickpocket":
			return talk(q.pickpocketGuestVariant(p, npcID, guest))
		}
		return false
	}
	switch npcID {
	case dotiPatzi, dotiPatziPP:
		if action == "Talk-to" {
			return talk(q.patziVariant(p, npcID))
		}
		if action == "Pickpocket" && q.stageOf(p) >= dotiStagePickpock &&
			q.stageOf(p) < dotiStageEvidence {
			return talk("the-investigation-pickpocketing-patzi")
		}
	case dotiAdala, dotiAdalaNoMask, dotiAdalaPP:
		if action == "Talk-to" {
			variant := q.adalaVariant(p)
			if variant == "the-investigation-talking-to-adala-or-patzi" {
				q.setFlag(p, "investigated.patzi", true)
			}
			return talk(variant)
		}
		if action == "Pickpocket" && q.stageOf(p) >= dotiStagePickpock &&
			q.stageOf(p) < dotiStageEvidence {
			if p81Has(p, dotiLabels, 1) {
				return talk("the-investigation-pickpocketing-adala-again")
			}
			return talk("the-investigation-pickpocketing-adala")
		}
	case dotiButler:
		if action != "Talk-to" {
			return false
		}
		return talk(q.butlerVariant(p, event))
	case dotiStradius, dotiHutza, dotiHutza2:
		if action == "Talk-to" || action == "Leave" {
			return talk(q.guardsVariant(p, npcID))
		}
	case dotiCostumer:
		if action != "Talk-to" {
			return false
		}
		if q.quest.IsComplete(p) {
			return talk("post-quest-dialogue-talking-to-the-costumer")
		}
		if q.stageOf(p) >= dotiStageTheatre {
			return talk("the-backstage-talking-to-costumer")
		}
		return true
	case dotiNaiatli:
		if action != "Talk-to" && action != "Attack" {
			return false
		}
		if q.stageOf(p) < dotiStageOnStage {
			return true
		}
		step := p81Attr(p, dotiFlagKey("fight.step"))
		variants := []string{"the-stage-talking-to-naiatli",
			"the-stage-talking-to-naiatli-again", "the-stage-attacking-naiatli",
			"the-stage-attacking-naiatli-again"}
		if step > 3 {
			step = 3
		}
		return talk(variants[step])
	case dotiClodius:
		if action != "Attack" && action != "Talk-to" {
			return false
		}
		q.setFlag(p, "clodius.done", true)
		return talk("the-stage-attacking-clodius")
	case dotiLiviusBody:
		if action != "Check-on" || !q.flag(p, "wine") {
			return false
		}
		q.play(p, dotiStradius, "inside-villa-lucens-investigating-the-man-on-the-floor")
		return true
	case dotiLivius:
		if action != "Inspect" || q.stageOf(p) < dotiStageInterrog {
			return false
		}
		variant := "the-investigation-inspecting-livius"
		if q.flag(p, "body") {
			variant = "the-investigation-inspecting-livius-again"
		}
		q.setFlag(p, "body", true)
		q.maybeClueStage(p)
		q.play(p, dotiLivius, variant)
		return true
	}
	return false
}

func (q *deathOnTheIsle) pickpocketGuestVariant(p *game.Player, npcID int, guest dotiGuest) string {
	if q.quest.IsComplete(p) {
		if npcID != dotiConstPP {
			return ""
		}
		if p81Has(p, dotiChestKey, 1) {
			return "post-quest-dialogue-pickpocketing-constantinius-pickpocketing-constantinius-while-already-having-the-key"
		}
		return "post-quest-dialogue-pickpocketing-constantinius"
	}
	if q.stageOf(p) < dotiStagePickpock || q.stageOf(p) >= dotiStageEvidence {
		return ""
	}
	if guest.key == "const" {
		return "the-investigation-pickpocketing-constantinius"
	}
	if guest.evidence != 0 && p81Has(p, guest.evidence, 1) {
		return "the-investigation-pickpocketing-" + guest.key + "-again"
	}
	return "the-investigation-pickpocketing-" + guest.key
}

func (q *deathOnTheIsle) butlerVariant(p *game.Player, event *plugins.NpcInteractionEvent) string {
	if q.quest.IsComplete(p) && !q.ownGear(p) {
		return "post-quest-dialogue-talking-to-the-head-butler"
	}
	own := event.Location.Y == dotiButlerTile.Y
	if own {
		if q.stageOf(p) >= dotiStageEntered {
			return "getting-inside-the-villa-talking-to-the-head-butler-again"
		}
		if q.wearingUniform(p) {
			return "getting-inside-the-villa-talking-to-the-head-butler-with-the-butler-uniform-worn"
		}
		return "getting-inside-the-villa-talking-to-the-head-butler-without-the-butler-uniform-worn"
	}
	if q.stageOf(p) >= dotiStageWorn {
		return "getting-inside-the-villa-exiting-via-staff-entrance"
	}
	return ""
}

// ---- dialogue events ----

func (q *deathOnTheIsle) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "wBmCn9":
		return p81Answer(!q.meetsRequirements(p))
	case "L0Lo69":
		return p81Answer(q.meetsRequirements(p))
	case "BJkOQT":
		return p81Answer(true) // no follower seam (see header)
	case "2JnDDN":
		return p81Answer(false)
	case "vD-rj5":
		return p81Answer(!k132aQuestComplete(q.rt, p, "the_fremennik_isles"))
	case "Wago-m":
		return p81Answer(k132aQuestComplete(q.rt, p, "the_fremennik_isles"))
	case "0UuB8z", "DuGw5u":
		return p81Answer(false)
	case "8P5Tr3":
		return p81Answer(true)
	case "wziBMm":
		return p81Answer(p81Attr(p, dotiFlagKey("fight.outcome")) == dotiFightLost)
	case "JPt8VE":
		return p81Answer(p81Attr(p, dotiFlagKey("fight.outcome")) == dotiFightWon)
	case "schJyj", "u6ubhU", "Mnv1nk", "QYv09w", "xhlA68", "A0FW9s":
		return p81Answer(!q.allQuestioned(p))
	case "bHTaru", "zZs-hy", "7bwOjA", "qqnBfK", "DlBJ9z", "AZe2y6":
		return p81Answer(q.allQuestioned(p))
	}
	return nil
}

func (q *deathOnTheIsle) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != dotiStartHook {
		return
	}
	if event.NPCID != dotiPatzi && event.NPCID != dotiPatziPP {
		return
	}
	p := event.Player
	if q.stageOf(p) != 0 || !q.meetsRequirements(p) {
		return // fail closed
	}
	p.SetAttribute(dotiVersionAttr, 1)
	q.quest.SetStage(p, dotiStageStarted)
}

func (q *deathOnTheIsle) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.Option == "Accuse Patzi.":
		q.setFlag(p, "accused.patzi", true)
	case event.Option == "I am." && event.NPCID == dotiButler &&
		q.stageOf(p) >= dotiStageEntered:
		q.enterVilla(p)
	case event.Option == "Yes.":
		if guest, ok := dotiGuests[event.NPCID]; ok {
			q.setFlag(p, "accused."+guest.key, true)
		}
	}
}

func (q *deathOnTheIsle) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, text := event.Player, event.Text
	if strings.Contains(text, "[player name]") {
		event.Text = strings.ReplaceAll(text, "[player name]", p.GetDisplayName())
	}
	advance := func(from, to int) {
		if q.stageOf(p) == from && q.stageOf(p) < to {
			q.quest.SetStage(p, to)
		}
	}
	switch text {
	case "Right... I guess I'm off to find a uniform then.":
		advance(dotiStageStarted, 4)
	case "I'll bet Adala went through it. You should've followed her! I think she headed somewhere along that hedgerow.":
		advance(dotiStageAdalaIn, dotiStageWorn)
	case "Right, I think that covers everything. Are you ready to enter?":
		if stage := q.stageOf(p); stage >= dotiStageWorn && stage <= dotiStageReady {
			if stage < dotiStageReady {
				mask := 1 + p81RandInt(len(dotiMasks))
				p.SetAttribute(dotiFlagKey("mask"), mask)
				pogSendVarbit(p, dotiVarbitMask, mask)
			}
			if q.stageOf(p) < dotiStageReady {
				q.quest.SetStage(p, dotiStageReady)
			}
		}
	case "No, no. I think you're doing more than enough right now, thank you.":
		if q.stageOf(p) == dotiStageEntered {
			q.setFlag(p, "initial", true)
			q.quest.SetStage(p, dotiStagePatziIn)
		}
	case "Alright, one glass of wine coming right up.":
		if q.stageOf(p) == dotiStagePatziIn && q.allMet(p) {
			q.quest.SetStage(p, dotiStageWineReq)
		}
	case "Stradius...":
		advance(dotiStageArrested, dotiStageInterrog)
	case "What if they hired someone to do it for them?":
		if q.stageOf(p) == dotiStageCellar && q.allClues(p) {
			q.quest.SetStage(p, dotiStageReported)
		}
	case "Hutza!":
		advance(dotiStageReported, dotiStagePickpock)
	case "Murder! What a ridiculous assertion! I may be a thief, but I'd never kill someone!":
		advance(dotiStageAccuse, 30)
	case "Go ahead.":
		advance(dotiStageTheatre, 38)
	case "Okay, I'll get to it.":
		if event.NPCID == dotiHutza || event.NPCID == dotiStradius {
			if stage := q.stageOf(p); stage >= dotiStageTheatre && stage <= 38 {
				q.setFlag(p, "backstage.intro", true)
			}
		}
	case "But did you find anything that could tell us who did it?":
		if q.stageOf(p) == dotiStageBackstage {
			q.setFlag(p, "accusation.intro", true)
		}
	case "Well then we'll have to just speed things along a bit. I'm going out there!":
		advance(dotiStageBackstage, dotiStageOnStage)
	case "Argh! You're stronger than I thought... I need to regroup!":
		advance(dotiStageOnStage, 45)
	case "Aha, villain! This is where you fall!":
		if q.stageOf(p) == 45 {
			p.SetAttribute(dotiFinalFightAttr, 2)
			pogSendVarbit(p, dotiVarbitFight, 2)
			p.SetAttribute(dotiFlagKey("fight.step"), 2)
		}
	case "Bravo!":
		if q.stageOf(p) == 45 {
			p.SetAttribute(dotiFinalFightAttr, 6)
			pogSendVarbit(p, dotiVarbitFight, 6)
		}
	default:
		if strings.HasPrefix(text, "Alright, ") &&
			strings.Contains(text, "just let us know when you want everyone gathered") {
			advance(dotiStagePickpock, dotiStageEvidence)
		}
		if strings.HasPrefix(text, "You win some and you lose some I guess.") &&
			q.stageOf(p) == dotiStageClosed {
			q.quest.Complete(p, CompleteOptions{})
		}
		// Guest introductions mark the guest met; costumer
		// chat lines set the backstage chat flags.
		if guest, ok := dotiGuests[event.NPCID]; ok &&
			q.stageOf(p) >= dotiStageEntered && q.stageOf(p) <= dotiStageWineReq {
			q.setFlag(p, "met."+guest.key, true)
		}
		if event.NPCID == dotiCostumer && q.stageOf(p) >= 38 &&
			q.stageOf(p) <= dotiStageBackstage {
			switch {
			case strings.HasPrefix(text, "I don't think so."):
				q.setFlag(p, "chat.actors", true)
			case strings.HasPrefix(text, "Ah, that was a gift from Constantinius."):
				q.setFlag(p, "chat.poison", true)
			case text == "Interesting...":
				q.setFlag(p, "chat.clothing", true)
			case strings.HasPrefix(text, "This is an old villa."):
				q.setFlag(p, "chat.bookshelf", true)
			}
			q.maybeBackstageStage(p)
		}
	}
}

func (q *deathOnTheIsle) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	boxes := map[string][]int{
		"0NeKgL": {dotiUniformTop, dotiUniformBottom},
		"5z2Lhi": {dotiLabels}, "SsD2Fw": {dotiNote},
		"Adb65_": {dotiFlask}, "XXxTM6": {dotiContract},
		"JwtSTS": {dotiFlask, dotiNote}, "FTSXlx": {dotiChestKey},
		"1XIQ80": {dotiIcon},
	}
	if items, ok := boxes[event.StepID]; ok {
		event.Handled = true
		event.Box = &game.NpcDialogueBox{Items: items}
	}
	switch event.StepID {
	case "Uj6RhJ":
		if q.stageOf(p) < dotiStageUniform {
			q.quest.SetStage(p, dotiStageUniform)
		}
	case "0NeKgL":
		if q.stageOf(p) < dotiStageUniform {
			q.quest.SetStage(p, dotiStageUniform)
		}
	case "VOULZt":
		event.Handled = true
		event.End = true
		if q.stageOf(p) < dotiStageAdalaIn {
			q.quest.SetStage(p, dotiStageAdalaIn)
		}
		q.play(p, dotiPatzi, dotiUniformTalk)
	case "wNdlW9":
		q.setFlag(p, "wine", true)
		if q.stageOf(p) == dotiStageWine {
			q.quest.SetStage(p, dotiStageBody)
		}
	case "5z2Lhi":
		p81Give(p, dotiLabels, 1)
		q.setFlag(p, "pickpocket.adala", true)
	case "SsD2Fw":
		p81Give(p, dotiNote, 1)
		q.setFlag(p, "pickpocket.cozyac", true)
	case "Adb65_":
		p81Give(p, dotiFlask, 1)
		q.setFlag(p, "pickpocket.pavo", true)
	case "XXxTM6":
		p81Give(p, dotiContract, 1)
		q.setFlag(p, "pickpocket.xocotla", true)
	case "JwtSTS":
		if !q.flag(p, "given") && !q.holdsEvidence(p) {
			event.Handled = true
			event.End = true
			p.SendMessage("You should recover the missing evidence first.")
			return
		}
		for _, id := range dotiEvidence {
			p81Delete(p, id, 1)
		}
		q.setFlag(p, "given", true)
	case "BpumsX":
		q.setFlag(p, "backstage.clothing", true)
		q.maybeBackstageStage(p)
	case "SAM47H":
		q.setFlag(p, "backstage.poison", true)
		q.maybeBackstageStage(p)
	case "nSxoFv":
		q.setFlag(p, "backstage.bookshelf", true)
		q.maybeBackstageStage(p)
	case "_txlA4":
		q.setFlag(p, "body", true)
		q.maybeClueStage(p)
	case "FTSXlx":
		if !p81Has(p, dotiChestKey, 1) {
			p81Give(p, dotiChestKey, 1)
		}
	case "1XIQ80":
		q.setFlag(p, "icon.found", true)
		if !p81Has(p, dotiIcon, 1) {
			p81Give(p, dotiIcon, 1)
		}
		pogSendVarbit(p, dotiVarbitAtes, 2)
	case "pn24Ai":
		p81Give(p, dotiMasks[0], 1)
	case "Jci-4K":
		p81Give(p, dotiMasks[1], 1)
	case "0IpxbG":
		p81Give(p, dotiMasks[2], 1)
	case "yy6sHr":
		p81Give(p, dotiMasks[3], 1)
	case "hklzpZ":
		p81Give(p, dotiMasks[4], 1)
	case "82ODj5":
		p81Give(p, dotiTray, 1)
	case "ajYdc-":
		p81Give(p, dotiNeedle, 1)
	case "9kVMFj":
		event.Handled = true
		q.enterVilla(p)
	case "GMJFxO":
		event.Handled = true
		q.leaveVilla(p)
	case "GTGWOB":
		event.Handled = true
		if q.stageOf(p) < dotiStageArrested {
			q.quest.SetStage(p, dotiStageArrested)
		}
		p81Move(p, dotiRoomIn)
	case "YgkOvV":
		event.Handled = true
		if !p81Has(p, dotiCaseFile, 1) {
			p81Give(p, dotiCaseFile, 1)
		}
		if q.stageOf(p) < dotiStageCellar {
			q.quest.SetStage(p, dotiStageCellar)
		}
		p81Move(p, dotiRoomOut)
	case "saoG_F":
		event.Handled = true
		if q.stageOf(p) < dotiStageAccuse {
			q.quest.SetStage(p, dotiStageAccuse)
		}
		p81Move(p, dotiTopFloor)
	case "fAjuOG":
		event.Handled = true
		q.startAdalaFight(p)
	case "k5CJTB":
		event.Handled = true
		q.removeBoss(p)
		if q.stageOf(p) < dotiStageAdalaGone {
			q.quest.SetStage(p, dotiStageAdalaGone)
		}
	case "QJgNYI":
		if q.stageOf(p) < dotiStageAccDone {
			q.quest.SetStage(p, dotiStageAccDone)
		}
	case "33aVQJ":
		event.Handled = true
		p.SetAttribute(dotiFinalFightAttr, 1)
		pogSendVarbit(p, dotiVarbitFight, 1)
		p.SetAttribute(dotiFlagKey("fight.step"), 1)
	case "-7LlHY":
		event.Handled = true
		p.SetAttribute(dotiFinalFightAttr, 3)
		pogSendVarbit(p, dotiVarbitFight, 3)
	case "Ek_VQn":
		event.Handled = true
		p.SetAttribute(dotiFinalFightAttr, 4)
		pogSendVarbit(p, dotiVarbitFight, 4)
		p.SetAttribute(dotiFlagKey("fight.step"), 3)
	case "_5FOD1", "PZ_3g5", "owpmxZ":
		event.Handled = true
	case "lPk2UZ":
		event.Handled = true
		if q.stageOf(p) < dotiStageBackstage {
			event.End = true
			return
		}
		if !p81Has(p, dotiPropSword, 1) {
			p81Give(p, dotiPropSword, 1)
		}
		if q.stageOf(p) < dotiStageOnStage {
			q.quest.SetStage(p, dotiStageOnStage)
		}
		q.setFlag(p, "on.stage", true)
		p.SetAttribute(dotiFlagKey("fight.step"), 0)
		p81Move(p, game.Location{X: 1472, Y: 2929, Z: 0})
	case "FuqU1o":
		event.Handled = true
		q.setFlag(p, "on.stage", false)
		p81Move(p, dotiBackstageIn)
	case "_CJ2qe", "-y3JVZ":
		event.Handled = true
		q.setFlag(p, "on.stage", true)
		p81Move(p, dotiStageLanding)
	case "SWcdkt":
		event.Handled = true
		p.SetAttribute(dotiFinalFightAttr, 5)
		pogSendVarbit(p, dotiVarbitFight, 5)
	case "wdaiPu":
		event.Handled = true
		q.setFlag(p, "on.stage", false)
		p81Delete(p, dotiPropSword, 1)
		p81Move(p, dotiFinalVilla)
		if q.stageOf(p) < dotiStageClosed {
			q.quest.SetStage(p, dotiStageClosed)
		}
	case "-1VVkQ":
		p81Delete(p, dotiIcon, 1)
		pogSendVarbit(p, dotiVarbitPendant, 1)
	}
}

// ---- Adala fight ----

func (q *deathOnTheIsle) startAdalaFight(p *game.Player) {
	q.setFlag(p, "fight.active", true)
	q.setFlag(p, "fight.won", false)
	q.setFlag(p, "fight.lost", false)
	p.SetAttribute(dotiFlagKey("fight.outcome"), 0)
	if npc := p81SpawnOwner(q.api, dotiAdalaBoss, dotiBossTile, p); npc != nil {
		q.boss[p] = npc
	}
}

func (q *deathOnTheIsle) removeBoss(p *game.Player) {
	if npc := q.boss[p]; npc != nil {
		q.api.RemoveNpc(npc)
		delete(q.boss, p)
	}
}

func (q *deathOnTheIsle) finishFight(p *game.Player, outcome int) {
	if !q.flag(p, "fight.active") {
		return
	}
	q.setFlag(p, "fight.active", false)
	p.SetAttribute(dotiFlagKey("fight.outcome"), outcome)
	pogSendVarbit(p, 11229, boolInt(outcome == dotiFightWon))
	q.setFlag(p, "fight.won", outcome == dotiFightWon)
	q.setFlag(p, "fight.lost", outcome == dotiFightLost)
	q.removeBoss(p)
	if q.stageOf(p) < 32 {
		q.quest.SetStage(p, 32)
	}
	q.play(p, dotiAdalaNoMask, "the-accusation-fighting-adala")
}

// ---- items / objects ----

func (q *deathOnTheIsle) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.Option != "Inspect" {
		return
	}
	info := map[int]struct{ flag, variant string }{
		dotiFlask:    {"inspected.flask", "the-investigation-inspecting-drinking-flask"},
		dotiNote:     {"inspected.letter", "the-investigation-inspecting-threatening-note"},
		dotiContract: {"inspected.contract", "the-investigation-inspecting-shipping-contract"},
		dotiLabels:   {"inspected.labels", "the-investigation-inspecting-wine-labels"},
	}[event.ItemID]
	if info.flag == "" {
		return
	}
	event.Handled = true
	q.setFlag(event.Player, info.flag, true)
	q.play(event.Player, dotiStradius, info.variant)
}

func (q *deathOnTheIsle) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, stage := event.Player, q.stageOf(event.Player)
	clue := func(flag, variant string) {
		if stage < dotiStageInterrog {
			return
		}
		event.Handled = true
		q.setFlag(p, flag, true)
		q.maybeClueStage(p)
		q.play(p, dotiStradius, variant)
	}
	switch event.ObjectID {
	case dotiObjWindow:
		if q.quest.IsComplete(p) || stage < dotiStageStarted || stage >= dotiStageEntered {
			return
		}
		event.Handled = true
		loc := p.Location()
		if loc.X >= 1392 && loc.X <= 1402 && loc.Y >= 2967 && loc.Y <= 2977 {
			p81Move(p, dotiWindowOut)
			return
		}
		p81Move(p, dotiWindowIn)
		q.play(p, dotiPatzi, "getting-a-uniform-sneaking-in")
	case dotiObjWardrobe, dotiObjWardrobe2:
		if stage < dotiStageStarted || stage >= dotiStageEntered {
			return
		}
		event.Handled = true
		if q.hasAnyUniform(p) {
			q.play(p, dotiPatzi, "getting-a-uniform-attempting-to-steal-another-uniform")
			return
		}
		if p81FreeSlots(p) < 2 {
			p.SendMessage("You need two free inventory spaces.")
			return
		}
		p81Give(p, dotiUniformTop, 1)
		p81Give(p, dotiUniformBottom, 1)
		q.play(p, dotiPatzi, "getting-a-uniform-stealing-a-uniform")
	case dotiObjCellar:
		event.Handled = true
		if stage < dotiStageWineReq {
			q.play(p, dotiPatzi, "inside-villa-lucens-attempting-to-enter-the-cellar-before-being-asked-to")
			return
		}
		if stage < dotiStageWine {
			q.quest.SetStage(p, dotiStageWine)
		}
		p81Move(p, dotiCellarIn)
	case dotiObjWine:
		if stage < dotiStageWineReq {
			return
		}
		event.Handled = true
		if q.flag(p, "wine") {
			variant := "inside-villa-lucens-attempting-to-investigate-the-antique-wine-again"
			if stage >= dotiStageInterrog {
				variant = "the-investigation-investigating-the-antique-wine"
			}
			q.play(p, dotiStradius, variant)
			return
		}
		q.play(p, dotiStradius, "inside-villa-lucens-investigating-the-antique-wine")
	case dotiObjJug:
		clue("clue.jug", "the-investigation-investigating-jug")
	case dotiObjPottery:
		clue("clue.pottery", "the-investigation-investigating-broken-pottery")
	case dotiObjStorage:
		clue("clue.storage", "the-investigation-investigating-wine-storage")
	case dotiObjBox:
		clue("clue.box", "the-investigation-investigating-small-box")
	case dotiObjStool:
		clue("clue.stool", "the-investigation-investigating-broken-stool")
	case dotiObjStairVilla:
		event.Handled = true
		p81Move(p, dotiCellarOut)
	case dotiObjStairBack:
		event.Handled = true
		p81Move(p, dotiTheatreOut)
	case dotiObjRack:
		if stage < dotiStageTheatre || stage >= dotiStageBackstage {
			return
		}
		event.Handled = true
		q.setFlag(p, "backstage.clothing", true)
		q.maybeBackstageStage(p)
		q.play(p, dotiCostumer, "the-backstage-searching-the-costume-rack")
	case dotiObjBackstage:
		event.Handled = true
		if stage < dotiStageTheatre || !q.flag(p, "backstage.intro") {
			q.play(p, dotiStradius,
				"the-backstage-attempting-to-enter-through-the-backstage-entrance-before-talking-to-hutza-or-stradius")
			return
		}
		p81Move(p, dotiBackstageIn)
	case dotiObjRocks1, dotiObjRocks2, dotiObjRocksDown:
		event.Handled = true
		if stage < dotiStageAccDone {
			q.play(p, dotiHutza, "the-backstage-attempting-to-climb-up-the-loose-rocks-before-being-asked-to")
			return
		}
		if event.ObjectID == dotiObjRocksDown {
			p81Move(p, dotiRock2Top)
			return
		}
		if stage < dotiStageTheatre {
			q.quest.SetStage(p, dotiStageTheatre)
		}
		p81Move(p, dotiRock1Top)
	case dotiObjShelfClosed, dotiObjShelfOpen:
		if stage < dotiStageTheatre || stage >= dotiStageBackstage {
			return
		}
		event.Handled = true
		q.setFlag(p, "backstage.bookshelf", true)
		q.maybeBackstageStage(p)
		q.play(p, dotiCostumer, "the-backstage-searching-the-bookshelf")
	case dotiObjPassage:
		event.Handled = true
		if p.Location().X > event.Location.X {
			p81Move(p, game.Location{X: 1457, Y: 9331, Z: 0})
		} else {
			p81Move(p, game.Location{X: 1462, Y: 9331, Z: 0})
		}
	case dotiObjCrate:
		if stage < dotiStageTheatre || stage >= dotiStageBackstage {
			return
		}
		event.Handled = true
		if q.flag(p, "backstage.bookshelf") && q.flag(p, "backstage.clothing") {
			q.play(p, dotiCostumer, "the-backstage-searching-the-crate-after-investigating-other-clues")
		} else {
			q.play(p, dotiCostumer, "the-backstage-searching-the-crate-before-investigating-other-clues")
		}
	case dotiObjChest:
		event.Handled = true
		if !q.quest.IsComplete(p) {
			if stage < dotiStageAdalaGone {
				q.play(p, dotiStradius, "inside-villa-lucens-attempting-to-open-the-fancy-chest")
			}
			return
		}
		if q.flag(p, "chest.opened") {
			return
		}
		if !p81Has(p, dotiChestKey, 1) {
			q.play(p, dotiStradius, "inside-villa-lucens-attempting-to-open-the-fancy-chest")
			return
		}
		p81Delete(p, dotiChestKey, 1)
		q.setFlag(p, "chest.opened", true)
		pogSendVarbit(p, dotiVarbitAtes, 1)
		q.play(p, dotiStradius, "post-quest-dialogue-opening-the-chest")
	case dotiObjFountain, dotiObjFountain2:
		if !q.quest.IsComplete(p) || !q.flag(p, "chest.opened") || q.flag(p, "icon.found") {
			return
		}
		event.Handled = true
		q.play(p, dotiStradius, "post-quest-dialogue-searching-the-south-western-fountain")
	case dotiObjStatue:
		if !p81Has(p, dotiIcon, 1) {
			return
		}
		event.Handled = true
		q.play(p, dotiCostumer, "post-quest-dialogue-activating-the-aldarin-statue")
	case dotiObjEntryway:
		event.Handled = true
		if event.Location.X == 1426 && event.Location.Y == 2933 &&
			stage >= dotiStageStarted && !q.quest.IsComplete(p) {
			q.play(p, dotiVillaGuard, "getting-inside-the-villa-attempting-to-enter-through-the-guest-entrance")
			return
		}
		loc := event.Location
		if p.Location().X <= loc.X {
			loc.X++
		} else {
			loc.X--
		}
		p81Move(p, loc)
	case dotiObjDoor:
		if stage == dotiStageArrested {
			event.Handled = true
			q.play(p, dotiHutza2,
				"inside-villa-lucens-attempting-to-open-the-room-s-door-before-finishing-the-conversation")
		}
	}
}

// ---- journal / login / registration ----

func (q *deathOnTheIsle) buildJournal(p *game.Player, _ *Quest, stage int, _ *Row) []string {
	switch {
	case stage >= dotiStageComplete:
		return []string{
			"<str>I posed as a butler at Villa Lucens and helped the guards</str>",
			"<str>investigate Livius' murder, proving it was Naiatli.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dotiStageOnStage:
		return []string{
			"<str>I searched the backstage area and deduced that Naiatli killed Livius.</str>",
			"I went on <col=800000>stage</col> to confront her. When it is done, I",
			"should discuss things with <col=800000>Stradius</col> and <col=800000>Hutza</col>.",
		}
	case stage >= dotiStageBackstage:
		return []string{
			"<str>I searched the backstage area and found the poison, the passage and</str>",
			"<str>Naiatli's wine-stained costume.</str>",
			"Tell <col=800000>Stradius</col> and <col=800000>Hutza</col> who I believe did it.",
		}
	case stage >= dotiStageTheatre:
		return []string{
			"<str>The play went ahead and I took the cliff path to the theatre.</str>",
			"Search the <col=800000>backstage area</col> for any new clues.",
		}
	case stage >= dotiStageAdalaGone:
		return []string{
			"<str>I accused Adala of the murder; she admitted the theft, not the</str>",
			"<str>murder, and was escorted away.</str>",
			"Speak to <col=800000>Stradius</col> and <col=800000>Hutza</col> about what to do next.",
		}
	case stage >= dotiStageAccuse:
		return []string{
			"<str>The guards gathered the suspects upstairs.</str>",
			"Question everyone, then decide who to <col=800000>accuse</col>.",
		}
	case stage >= dotiStageEvidence:
		return []string{
			"<str>I gave the guards the note, contract, flask and labels.</str>",
			"Tell them I am ready to make an <col=800000>accusation</col>.",
		}
	case stage >= dotiStagePickpock:
		return []string{
			"<str>The guards let me pickpocket the suspects for evidence.</str>",
			"Pick the pockets and inspect what I find.",
		}
	case stage >= dotiStageReported:
		return []string{
			"<str>I reported my cellar findings to the guards.</str>",
			"They suggested searching the suspects' <col=800000>pockets</col>.",
		}
	case stage >= dotiStageCellar:
		return []string{
			"<str>I examined the cellar crime scene and the body.</str>",
			"Tell <col=800000>Stradius</col> and <col=800000>Hutza</col> what I found.",
		}
	case stage >= dotiStageInterrog:
		return []string{
			"<str>The guards let me help investigate Livius' murder.</str>",
			"Search the <col=800000>wine cellar</col> for clues.",
		}
	case stage >= dotiStageArrested:
		return []string{
			"<str>I found a body in the wine cellar and was arrested.</str>",
			"Talk my way out of it with <col=800000>Stradius</col> and <col=800000>Hutza</col>.",
		}
	case stage >= dotiStageStarted:
		return []string{
			"<str>Patzi asked me to help her get into Villa Lucens.</str>",
			"I need a <col=800000>butler's uniform</col> to get inside.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Patzi</col>",
		"outside <col=800000>Villa Lucens</col> in Aldarin.", "",
		"Requirements: 34 Thieving, 32 Agility, Children of the Sun.",
	}
}

func (q *deathOnTheIsle) syncVarbits(p *game.Player) {
	for name, varbit := range dotiFlagVarbits {
		if varbit != 0 {
			pogSendVarbit(p, varbit, boolInt(q.flag(p, name)))
		}
	}
	pogSendVarbit(p, dotiVarbitMask, q.maskAssignment(p))
	pogSendVarbit(p, dotiVarbitFight, p81Attr(p, dotiFinalFightAttr))
	if q.quest.IsComplete(p) {
		pogSendVarbit(p, dotiVarbitPendant, boolInt(q.flag(p, "icon.found")))
		ates := 0
		if q.flag(p, "chest.opened") {
			ates = 1
		}
		if q.flag(p, "icon.found") {
			ates = 2
		}
		pogSendVarbit(p, dotiVarbitAtes, ates)
	}
}

func registerDeathOnTheIsle(rt *runtime, api *plugins.Api) *deathOnTheIsle {
	q := &deathOnTheIsle{rt: rt, api: api, boss: map[*game.Player]*game.NPC{}}
	for name := range dotiFlagVarbits {
		api.PersistAttribute(dotiFlagKey(name))
	}
	for _, attr := range []string{
		dotiFlagKey("mask"), dotiFlagKey("fight.outcome"),
		dotiFlagKey("fight.step"),
		dotiGearAttr + ":inventory", dotiGearAttr + ":equipment",
		dotiVillaGearAttr + ":inventory", dotiVillaGearAttr + ":equipment",
		dotiFinalFightAttr, dotiVersionAttr,
	} {
		api.PersistAttribute(attr)
	}
	q.quest = rt.registerQuest(api, QuestDef{
		Key: "death_on_the_isle", Name: dotiPage,
		VarpID: dotiVarp, HasVarp: true,
		VarbitID: dotiVarbit, HasVarbit: true,
		StartedValue: intPtr(dotiStageStarted), CompletionValue: intPtr(dotiStageComplete),
		QuestPoints:  2,
		ScrollItemID: intPtr(dotiMasks[0]),
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 10000, Label: "Thieving"},
			{SkillID: game.SkillAgility, Amount: 7500, Label: "Agility"},
			{SkillID: game.SkillCrafting, Amount: 5000, Label: "Crafting"},
		},
		OtherRewards: []string{
			"A costume needle from the costumer",
			"The masks and butler's tray from the Head Butler",
			"The North Aldarin teleport on the Pendant of Ates",
		},
		BuildJournal: q.buildJournal,
		OnReward: func(p *game.Player, _ *Quest, opts CompleteOptions) {
			if opts.experience() {
				p.Skills().AddExperiences(game.SkillThieving, 10000)
				p.Skills().AddExperiences(game.SkillAgility, 7500)
				p.Skills().AddExperiences(game.SkillCrafting, 5000)
			}
			p81Delete(p, dotiPropSword, 1)
			pogSendVarbit(p, dotiVarbitPendant, boolInt(q.flag(p, "icon.found")))
		},
	})
	actions := map[string]plugins.NpcInteractionHandler{}
	for _, action := range []string{"Talk-to", "Pickpocket", "Attack", "Check-on", "Inspect", "Leave"} {
		actions[action] = q.handleNpc
	}
	api.OnAnyNpcInteraction(actions)
	api.OnObjectInteraction(q.handleObject)
	api.OnItemAction(q.handleItemAction)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:choice", q.handleChoice)
	api.OnCustomEvent("npc-dialogue:hook", q.handleHook)
	api.OnNpcDeath(func(event *plugins.NpcDeathEvent) {
		if event != nil && event.NpcID == dotiAdalaBoss && event.Killer != nil &&
			q.flag(event.Killer, "fight.active") {
			q.finishFight(event.Killer, dotiFightWon)
		}
	})
	api.OnNpcBeforeDeath(func(event *plugins.NpcBeforeDeathEvent) {
		// Non-lethal fight: Adala regroups instead of dying.
		if event == nil || event.NPC == nil || event.NPC.ContentID() != dotiAdalaBoss {
			return
		}
		for p := range q.boss {
			if q.flag(p, "fight.active") {
				event.PreventDeath = true
				q.finishFight(p, dotiFightWon)
			}
		}
	})
	api.OnPlayerBeforeDeath(func(event *plugins.PlayerBeforeDeathEvent) {
		if event == nil || event.Player == nil || !q.flag(event.Player, "fight.active") {
			return
		}
		event.PreventDeath = true
		q.finishFight(event.Player, dotiFightLost)
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil && event.Player != nil {
			q.syncVarbits(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.removeBoss(event.Player)
		}
	})
	return q
}
