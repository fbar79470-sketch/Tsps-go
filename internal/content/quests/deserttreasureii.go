package quests

import (
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Desert Treasure II - The Fallen Empire, ported from the
// TS plugin of the same name (9,118 lines upstream, the
// largest quest in the tree). The transcript supplies the
// conversations; this file owns quest state and the world
// actions that move it.
//
// Stage map (upstream S; the client sees the native varbit
// 14862 milestones through VarbitValue):
//
//	 1 STARTED   inspect the four statues and plaque
//	 2 VAULT     Asgarnia Smith sends you to Terry Balando
//	 3 DIG       find Dr Banikan at the Digsite excavation
//	 4 ROCKS     mine through the rocks
//	 5 GUARDIAN  defeat the Ancient Guardian
//	 6 MACHINE   power the golem, search the four names
//	 7 CHAPTERS  four chapters, any order, one medallion each
//	11 FINALE    Sliske's four wights in the vault
//	12 COMPLETE  5 QP, ring of shadows, three ancient lamps
//
// Requirements: Ancient Magicks spellbook, 75 Firemaking,
// 75 Magic, 70 Thieving, 62 Herblore, 60 Runecraft, 60
// Construction, and Desert Treasure I, Secrets of the
// North, Enakhra's Lament, Temple of the Eye, The Garden
// of Death, Below Ice Mountain and His Faithful Servants.
//
// Gaps against upstream, each fail-closed and named where
// it bites. Upstream builds four instanced chapter areas
// (Stranglewood, the Scar, Ghorrock Prison, Lassar) with
// bespoke boss mechanics; this port keeps the quest
// completable through the shared world instead:
//   - No instanced areas or boss spawns: chapter bosses
//     are the world NPCs of the same name, and their deaths
//     (by NPC id, killer-gated) award the medallion.
//     Vardorvis' Temple key/Kasonde rematch, Sucellus' odd
//     key chest, the Leviathan debris search and the
//     Whisperer's remains/enrage phase are compressed into
//     the death award.
//   - Chapter sub-quests (serum, Scar mazes, prison escape,
//     shadow devices) are compressed to their talk chain:
//     each chapter's named NPCs play their transcript
//     variants and advance a per-chapter progress counter
//     that drives the chapter varbit and journal.
//   - The golem cell puzzle (interface 838) is compressed:
//     imbue cells at the altar, insert them in the golem,
//     then inspect it to read the four records in turn.
//   - The last-medallion prison cell and Mysterious Figure
//     fight are compressed: carrying the last medallion to
//     the vault door plays the disputes scene and opens
//     the finale. Pursuer meetings at the door are counted
//     (they move native progress) but not fought.
//   - Final wights are counted by NPC-id death in order;
//     their bespoke mechanics are not ported.

const (
	dt2Page = "Desert Treasure II - The Fallen Empire"

	dt2StageStarted  = 1
	dt2StageVault    = 2
	dt2StageDig      = 3
	dt2StageRocks    = 4
	dt2StageGuardian = 5
	dt2StageMachine  = 6
	dt2StageChapters = 7
	dt2StageFinale   = 11
	dt2StageComplete = 12

	dt2VarpID   = 3786
	dt2VarbitID = 14862

	// NPCs (cache ids from the upstream identifiers).
	dt2SmithNPC      = 12162 // Asgarnia Smith
	dt2SmithVaultNPC = 12292
	dt2TerryNPC      = 3639
	dt2BanikanNPC    = 12293
	dt2GolemNPC      = 12338
	dt2GuardianNPC   = 10654 // Ancient Guardian
	dt2Guardian2NPC  = 10665
	dt2ElissaNPC     = 5138
	dt2BarusNPC      = 12255
	dt2KasondeNPC    = 12256
	dt2CatalyticNPC  = 12383
	dt2PerstenNPC    = 12380
	dt2MalletaNPC    = 12070
	dt2RamarnoNPC    = 10670
	dt2PrescottNPC   = 12231
	dt2KetlaNPC      = 12232
	dt2FigureNPC     = 12297 // Mysterious Figure
	dt2SliskeNPC     = 12315

	// Boss NPC id sets (quest + post-quest variants).
	dt2VardorvisNPCs = "12223,12224,12228,12425,12426,13656"
	dt2LeviathanNPCs = "12214,12215,12219,12221,12591"
	dt2SucellusNPCs  = "12166,12167,12191,12192,12193,12194,12195,12196"
	dt2WhispererNPCs = "12204,12205,12206"

	// Final wights, in upstream order.
	dt2WightAssassinNPC = 12328 // The Forsaken Assassin
	dt2WightKetlaNPC    = 12329 // Ketla the Unworthy
	dt2WightKasondeNPC  = 12331 // Kasonde the Craven
	dt2WightPerstenNPC  = 12333 // Persten the Deceitful

	// Items.
	dt2RingVisibilityItem = 4657
	dt2RingShadowsItem    = 28327
	dt2RingShadowsUnchg   = 28329
	dt2AncientLampItem    = 28409
	dt2UnchargedCellItem  = 28402
	dt2ChargedCellItem    = 28403
	dt2BronzePickaxeItem  = 1265

	// Objects.
	dt2VaultDoorObj  = 46743
	dt2VaultDoor2Obj = 48933
	dt2PlaqueObj     = 48798
	dt2RocksObj      = 48921
	dt2CreviceObj    = 49510
	dt2WinchObj      = 48918
	dt2CrateObj      = 48923
	dt2GolemObj      = 49511
	dt2AltarObj      = 49512

	dt2MedallionPlacedSound = 7485
)

// dt2Chapter is one of the four chapters (upstream
// CHAPTERS): code is the medallion-slot value, statue the
// STATUES index, and entered/boss/killed/found/done the
// chapter varbit milestones.
type dt2Chapter struct {
	key     string
	code    int
	statue  int
	varbit  int
	entered int
	boss    int
	killed  int
	found   int
	done    int
	medal   int
	name    string // medallion display name
	bossIDs string
}

var dt2Chapters = []dt2Chapter{
	{"vardorvis", 1, 0, 15125, 12, 40, 42, 54, 56, 28404, "Vardorvis' medallion", dt2VardorvisNPCs},
	{"leviathan", 4, 3, 15128, 6, 40, 42, 48, 50, 28405, "Perseriya's medallion", dt2LeviathanNPCs},
	{"sucellus", 3, 2, 15127, 6, 62, 64, 68, 70, 28406, "Sucellus' medallion", dt2SucellusNPCs},
	{"whisperer", 2, 1, 15126, 8, 42, 44, 46, 48, 28407, "Whisperer's medallion", dt2WhispererNPCs},
}

// Statue objects by STATUES index, their titles and
// inspection varbits (upstream STATUES/STATUE_TITLES/
// STATUE_VARBITS), and the medallion each holds.
var (
	dt2StatueObjs   = []int{49499, 49501, 49503, 49505}
	dt2StatueTitles = []string{
		"Carnifex Maximus Vardorvis", "The Whisperer",
		"Duke Sucellus of the Sixth Legion", "Praefectus Classis Perseriya",
	}
	dt2StatueVarbits = []int{15106, 15109, 15108, 15107}
	dt2StatueMedals  = []int{28404, 28407, 28406, 28405}
)

const (
	dt2AttrStatues        = "desert-treasure-ii:statues"
	dt2AttrSmithIntro     = "desert-treasure-ii:smith-intro"
	dt2AttrCellsInserted  = "desert-treasure-ii:cells-inserted"
	dt2AttrGolemSolved    = "desert-treasure-ii:golem-solved"
	dt2AttrGolemInspected = "desert-treasure-ii:golem-inspected"
	dt2AttrAltarInspected = "desert-treasure-ii:altar-inspected"
	dt2AttrSearchedNames  = "desert-treasure-ii:searched-names"
	dt2AttrGolemFound     = "desert-treasure-ii:golem-found"
	dt2AttrBanikanBriefed = "desert-treasure-ii:banikan-briefed"
	dt2AttrBanikanLeft    = "desert-treasure-ii:banikan-left"
	dt2AttrPlaced         = "desert-treasure-ii:medallions-placed"
	dt2AttrFound          = "desert-treasure-ii:medallions-found"
	dt2AttrBossesStarted  = "desert-treasure-ii:bosses-started"
	dt2AttrMedalOrder     = "desert-treasure-ii:medallion-order"
	dt2AttrPursuer        = "desert-treasure-ii:pursuer-events"
	dt2AttrFirstMeeting   = "desert-treasure-ii:first-medallion-meeting"
	dt2AttrCutscene       = "desert-treasure-ii:final-cutscene-started"
	dt2AttrWightIndex     = "desert-treasure-ii:final-wight-index"
	dt2AttrWightsStarted  = "desert-treasure-ii:final-wights-started"
	dt2AttrWightsDone     = "desert-treasure-ii:final-wights-complete"
	dt2AttrAftermath      = "desert-treasure-ii:final-aftermath-progress"
	dt2AttrLampUsed       = "desert-treasure-ii:reward-lamp-used"
	dt2AttrVardorvisProg  = "desert-treasure-ii:vardorvis-progress"
)

// dt2ChapterProgressAttr is the compressed per-chapter
// progress counter (the chapter varbit value before the
// boss/found floors apply).
func dt2ChapterProgressAttr(key string) string {
	return "desert-treasure-ii:chapter-progress-" + key
}

var dt2PrereqKeys = []string{
	"desert_treasure_i", "secrets_of_the_north", "enakhras_lament",
	"temple_of_the_eye", "the_garden_of_death", "below_ice_mountain",
	"his_faithful_servants",
}

type desertTreasureII struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func (q *desertTreasureII) stage(p *game.Player) int {
	s := q.quest.GetStage(p)
	// Legacy chapter stages 8-10 read as the open chapters.
	if s >= 8 && s <= 10 {
		return dt2StageChapters
	}
	return s
}

func (q *desertTreasureII) setStage(p *game.Player, stage int) {
	if q.stage(p) < stage {
		q.quest.SetStage(p, stage)
	}
	q.syncNative(p)
}

func dt2Flag(p *game.Player, key string) bool { return p83AttrBool(p, key) }
func dt2Int(p *game.Player, key string) int   { return p83AttrInt(p, key) }
func dt2Has(p *game.Player, itemID int) bool  { return p83Held(p, itemID, 1) }

func (q *desertTreasureII) talk(p *game.Player, npcID int, variant string) bool {
	return q.talkSelect(p, npcID, variant, nil)
}

func (q *desertTreasureII) talkSelect(p *game.Player, npcID int, variant string,
	selectFn func([]definition.DialogueStep) []definition.DialogueStep) bool {
	if variant == "the-desert-treasure-aftermath" {
		inner := selectFn
		selectFn = func(steps []definition.DialogueStep) []definition.DialogueStep {
			if inner != nil {
				steps = inner(steps)
			}
			// The completion marker sits after `end` in the
			// export; move it before so the runner reaches it.
			selected := append([]definition.DialogueStep(nil), steps...)
			end, completion := -1, -1
			for i, step := range selected {
				if step.Type == "end" && end < 0 {
					end = i
				}
				if step.ID == "xGIiPZ" {
					completion = i
				}
			}
			if end >= 0 && completion > end {
				step := selected[completion]
				selected = append(selected[:completion], selected[completion+1:]...)
				selected = append(selected[:end], append([]definition.DialogueStep{step}, selected[end:]...)...)
			}
			return selected
		}
	}
	return q.rt.startTranscriptSelect(p, npcID, dt2Page, variant, nil, selectFn)
}

// ---- chapters ----

func dt2ChapterByKey(key string) *dt2Chapter {
	for i := range dt2Chapters {
		if dt2Chapters[i].key == key {
			return &dt2Chapters[i]
		}
	}
	return nil
}

func (q *desertTreasureII) placedMask(p *game.Player) int { return dt2Int(p, dt2AttrPlaced) }

func (q *desertTreasureII) chapterPlaced(p *game.Player, ch *dt2Chapter) bool {
	return q.placedMask(p)&(1<<ch.statue) != 0
}

func (q *desertTreasureII) placedCount(p *game.Player) int {
	n := 0
	for i := range dt2Chapters {
		if q.chapterPlaced(p, &dt2Chapters[i]) {
			n++
		}
	}
	return n
}

func (q *desertTreasureII) chapterFound(p *game.Player, ch *dt2Chapter) bool {
	return dt2Int(p, dt2AttrFound)&(1<<ch.statue) != 0 || q.chapterPlaced(p, ch)
}

func (q *desertTreasureII) chapterBossStarted(p *game.Player, ch *dt2Chapter) bool {
	return dt2Int(p, dt2AttrBossesStarted)&(1<<ch.statue) != 0
}

func (q *desertTreasureII) inChapter(p *game.Player, key string) bool {
	ch := dt2ChapterByKey(key)
	return p != nil && ch != nil && q.stage(p) == dt2StageChapters && !q.chapterPlaced(p, ch)
}

// lastChapter is the chapter left once three medallions
// are placed; its medallion is the "last medallion".
func (q *desertTreasureII) lastChapter(p *game.Player) *dt2Chapter {
	if q.stage(p) != dt2StageChapters || q.placedCount(p) != 3 {
		return nil
	}
	for i := range dt2Chapters {
		if !q.chapterPlaced(p, &dt2Chapters[i]) {
			return &dt2Chapters[i]
		}
	}
	return nil
}

func (q *desertTreasureII) pursuerMeetings(p *game.Player) int {
	n := dt2Int(p, dt2AttrPursuer)
	if dt2Flag(p, dt2AttrFirstMeeting) && n < 1 {
		n = 1
	}
	return n
}

// chapterValue is a chapter's varbit value (upstream
// chapterValue over the compressed progress counter).
func (q *desertTreasureII) chapterValue(p *game.Player, ch *dt2Chapter) int {
	s := q.stage(p)
	if s < dt2StageChapters {
		return 0
	}
	if s >= dt2StageFinale || q.chapterPlaced(p, ch) {
		return ch.done
	}
	value := dt2Int(p, dt2ChapterProgressAttr(ch.key))
	if value < 2 {
		value = 2 // CHAPTER_UNLOCKED
	}
	if q.chapterBossStarted(p, ch) && value < ch.boss {
		value = ch.boss
	}
	if q.chapterFound(p, ch) {
		value = ch.found
	}
	if value > ch.found {
		value = ch.found
	}
	return value
}

func (q *desertTreasureII) setChapterProgress(p *game.Player, ch *dt2Chapter, value int) {
	if dt2Int(p, dt2ChapterProgressAttr(ch.key)) < value {
		p.SetAttribute(dt2ChapterProgressAttr(ch.key), value)
	}
	q.syncNative(p)
}

func (q *desertTreasureII) medallionSlots(p *game.Player) [4]int {
	order := dt2Int(p, dt2AttrMedalOrder)
	var slots [4]int
	filled := 0
	for i := range slots {
		slots[i] = (order >> (3 * i)) & 7
		if slots[i] != 0 {
			filled++
		}
	}
	if filled == 3 && slots[3] == 0 {
		for i := range dt2Chapters {
			code := dt2Chapters[i].code
			seen := false
			for _, slot := range slots {
				if slot == code {
					seen = true
				}
			}
			if !seen {
				slots[3] = code
			}
		}
	}
	return slots
}

func (q *desertTreasureII) recordPlaced(p *game.Player, ch *dt2Chapter) {
	order := dt2Int(p, dt2AttrMedalOrder)
	for i := 0; i < 4; i++ {
		slot := (order >> (3 * i)) & 7
		if slot == ch.code {
			return
		}
		if slot == 0 {
			p.SetAttribute(dt2AttrMedalOrder, order|(ch.code<<(3*i)))
			return
		}
	}
}

func (q *desertTreasureII) markFound(p *game.Player, ch *dt2Chapter) {
	p.SetAttribute(dt2AttrFound, dt2Int(p, dt2AttrFound)|(1<<ch.statue))
	q.syncNative(p)
}

func (q *desertTreasureII) markBossStarted(p *game.Player, ch *dt2Chapter) {
	p.SetAttribute(dt2AttrBossesStarted, dt2Int(p, dt2AttrBossesStarted)|(1<<ch.statue))
	q.syncNative(p)
}

// chaptersProgress is the native progress inside the
// chapters: 42, then +2 per chapter milestone and pursuer
// meeting (upstream chaptersProgress).
func (q *desertTreasureII) chaptersProgress(p *game.Player) int {
	steps := q.pursuerMeetings(p)
	if steps > 3 {
		steps = 3
	}
	for i := range dt2Chapters {
		ch := &dt2Chapters[i]
		value := q.chapterValue(p, ch)
		for _, at := range []int{ch.entered, ch.boss, ch.killed, ch.found} {
			if value >= at {
				steps++
			}
		}
		if q.chapterPlaced(p, ch) {
			steps++
		}
	}
	return 42 + 2*steps
}

// nativeProgress maps the stage to the dt2 varbit value
// (upstream nativeProgress).
func (q *desertTreasureII) nativeProgress(stage int, p *game.Player) int {
	if p == nil {
		return 0
	}
	s := stage
	if s >= 8 && s <= 10 {
		s = dt2StageChapters
	}
	switch {
	case s >= dt2StageComplete:
		return 118
	case s == dt2StageFinale:
		if dt2Flag(p, dt2AttrWightsDone) {
			if v := dt2Int(p, dt2AttrAftermath); v > 110 {
				return v
			}
			return 110
		}
		if dt2Flag(p, dt2AttrWightsStarted) {
			return 102 + 2*dt2Int(p, dt2AttrWightIndex)
		}
		return 100
	case s == dt2StageChapters:
		if last := q.lastChapter(p); last != nil && q.chapterFound(p, last) {
			if dt2Has(p, last.medal) {
				return 96
			}
			return 94
		}
		return q.chaptersProgress(p)
	case s == dt2StageMachine:
		switch {
		case dt2Flag(p, dt2AttrBanikanLeft):
			return 40
		case dt2Int(p, dt2AttrSearchedNames) == 15:
			return 38
		case dt2Flag(p, dt2AttrGolemSolved):
			return 36
		case dt2Flag(p, dt2AttrCellsInserted):
			return 32
		case dt2Flag(p, dt2AttrGolemInspected):
			return 30
		case dt2Flag(p, dt2AttrBanikanBriefed):
			return 28
		}
		return 24
	case s == dt2StageStarted:
		if dt2Int(p, dt2AttrStatues)&31 == 31 {
			return 8
		}
		if dt2Flag(p, dt2AttrSmithIntro) {
			return 6
		}
		return 4
	}
	switch s {
	case dt2StageVault:
		return 10
	case dt2StageDig:
		return 12
	case dt2StageRocks:
		return 18
	case dt2StageGuardian:
		return 20
	}
	return 0
}

// syncNative sends the chapter/statue/slot varbits the
// client reads beside the main dt2 varbit (upstream
// syncNativeProgress, minus the compressed chapters'
// scenery varbits).
func (q *desertTreasureII) syncNative(p *game.Player) {
	if p == nil {
		return
	}
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	statues := dt2Int(p, dt2AttrStatues)
	plaque := 0
	if statues&16 != 0 {
		plaque = 1
	}
	sender.SendVarbit(15105, plaque)
	for i, varbit := range dt2StatueVarbits {
		v := 0
		if statues&(1<<i) != 0 {
			v = 1
		}
		sender.SendVarbit(varbit, v)
	}
	for i := range dt2Chapters {
		ch := &dt2Chapters[i]
		sender.SendVarbit(ch.varbit, q.chapterValue(p, ch))
	}
	slots := [4]int{}
	if q.stage(p) >= dt2StageChapters {
		slots = q.medallionSlots(p)
	}
	for i, varbit := range []int{15132, 15133, 15134, 15135} {
		sender.SendVarbit(varbit, slots[i])
	}
	catalytic := 0
	if q.stage(p) >= dt2StageFinale {
		catalytic = 2
	} else if q.stage(p) >= dt2StageChapters {
		catalytic = 1
		if dt2Int(p, dt2ChapterProgressAttr("leviathan")) > 2 {
			catalytic = 2
		}
	}
	sender.SendVarbit(15130, catalytic)
	ring := 0
	if q.stage(p) >= dt2StageComplete {
		ring = 1
	}
	sender.SendVarbit(15138, ring)
	lamp := 0
	if dt2Flag(p, dt2AttrLampUsed) {
		lamp = 1
	}
	sender.SendVarbit(15123, lamp)
	sender.SendVarbit(dt2VarbitID, q.nativeProgress(q.stage(p), p))
}

// ---- journal ----

func (q *desertTreasureII) journal(p *game.Player, _ *Quest, _ int, _ *Row) []string {
	s := q.stage(p)
	switch {
	case s >= dt2StageComplete:
		return []string{"<str>I found the Elder Horn and stopped Sliske.</str>", "", "<col=ff0000>QUEST COMPLETE!</col>"}
	case s >= dt2StageFinale:
		if dt2Flag(p, dt2AttrWightsDone) {
			return []string{"Speak to Azzanadra as Sliske's plan concludes."}
		}
		if dt2Flag(p, dt2AttrWightsStarted) {
			n := dt2Int(p, dt2AttrWightIndex) + 1
			if n > 4 {
				n = 4
			}
			return []string{"Defeat Sliske's four wights (" + dt2Itoa(n) + "/4)."}
		}
		if dt2Flag(p, dt2AttrCutscene) {
			return []string{"Descend into the vault and stop Sliske taking the Elder Horn."}
		}
		return []string{"Return to the Ancient Vault and speak to Asgarnia Smith."}
	case s == dt2StageChapters:
		if last := q.lastChapter(p); last != nil && q.chapterFound(p, last) {
			if dt2Has(p, last.medal) {
				return []string{"Take the last medallion back to the Ancient Vault."}
			}
			return []string{"Pick up the last medallion the Mysterious Figure dropped."}
		}
		var lines []string
		for i := range dt2Chapters {
			ch := &dt2Chapters[i]
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			switch {
			case q.chapterPlaced(p, ch):
				lines = append(lines, "<str>I returned "+strings.TrimSuffix(ch.name, " medallion")+" medallion to the Ancient Vault.</str>")
			case q.chapterFound(p, ch):
				lines = append(lines, "Return "+ch.name+" to its statue in the Ancient Vault.")
			default:
				lines = append(lines, q.chapterJournal(p, ch))
			}
		}
		return lines
	case s >= dt2StageMachine:
		return []string{"Use the golem to learn the forgotten four's names."}
	case s >= dt2StageGuardian:
		return []string{"Search the military installation beneath the Digsite."}
	case s >= dt2StageRocks:
		return []string{"Mine through the rocks and defeat the Ancient Guardian."}
	case s >= dt2StageDig:
		return []string{"Find Dr Banikan at the Digsite excavation."}
	case s >= dt2StageVault:
		return []string{"Speak to Asgarnia Smith about the statues and plaque."}
	case s >= dt2StageStarted:
		return []string{"Inspect the four statues and plaque in the Ancient Vault."}
	}
	return []string{"I can start this quest by investigating the <col=800000>Ancient Vault</col> north-east of <col=800000>Nardah</col>."}
}

func (q *desertTreasureII) chapterJournal(p *game.Player, ch *dt2Chapter) string {
	progress := dt2Int(p, dt2ChapterProgressAttr(ch.key))
	switch ch.key {
	case "vardorvis":
		if dt2Int(p, dt2AttrVardorvisProg) == 0 {
			return "Speak to Elissa at the Digsite about Vardorvis."
		}
		return "Follow Kasonde's trail and defeat Vardorvis."
	case "leviathan":
		if progress <= 2 {
			return "Speak to the Catalytic Guardian in the Temple of the Eye about the Scar."
		}
		return "Continue through the Scar and defeat the Leviathan."
	case "sucellus":
		if progress <= 2 {
			return "Enter the heavy door beneath Weiss and convince Captain Malleta."
		}
		return "Explore Ghorrock Prison and defeat Duke Sucellus."
	case "whisperer":
		if progress <= 2 {
			return "In Camdozaal, ask Ramarno whether he has seen the archaeologists investigating Lassar."
		}
		return "Search Lassar's shadow realm and defeat the Whisperer."
	}
	return ""
}

func dt2Itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

// ---- start / vault door ----

func (q *desertTreasureII) startRequirements(p *game.Player) (bool, string) {
	if p.Spellbook() != game.SpellbookAncient {
		return false, "You need to be on the Ancient Magicks spellbook to investigate the vault."
	}
	for _, req := range []struct {
		skill, level int
		label        string
	}{
		{game.SkillFiremaking, 75, "Firemaking"},
		{game.SkillMagic, 75, "Magic"},
		{game.SkillThieving, 70, "Thieving"},
		{game.SkillHerblore, 62, "Herblore"},
		{game.SkillRunecrafting, 60, "Runecraft"},
		{game.SkillConstruction, 60, "Construction"},
	} {
		if p.Skills().MaxLevel(req.skill) < req.level {
			return false, "You need " + dt2Itoa(req.level) + " " + req.label + " to investigate the vault."
		}
	}
	for _, key := range dt2PrereqKeys {
		if !questCompleteVia(q.api, p, key) {
			return false, "You must complete " + strings.ReplaceAll(key, "_", " ") + " first."
		}
	}
	return true, ""
}

func (q *desertTreasureII) startAtVaultDoor(p *game.Player) {
	if q.stage(p) != 0 {
		return
	}
	q.quest.SetStage(p, dt2StageStarted)
	p.SetAttribute(dt2AttrSmithIntro, false)
	p.SendMessage("You've started a new quest: <col=081190>" + dt2Page + "</col>")
	p83Statement(p, "You touch the vault door and a wave of ancient magic washes over you...")
	q.syncNative(p)
}

// vaultDoor is the Ancient Vault entrance north-east of
// Nardah (3511, 2970): start gate, pursuer meetings, and
// the last medallion's return.
func (q *desertTreasureII) vaultDoor(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil {
		return false
	}
	if abs(event.Location.X-3511) > 4 || abs(event.Location.Y-2970) > 4 {
		return false
	}
	s := q.stage(p)
	if s == 0 {
		if ok, message := q.startRequirements(p); !ok {
			p.SendMessage(message)
			return true
		}
		q.api.SendMultiChatboxPrompt(p, "Start the "+dt2Page+" quest?",
			"Yes.", plugins.PromptCallback(func(*game.Player, int, string) { q.startAtVaultDoor(p) }),
			"No.", plugins.PromptCallback(func(*game.Player, int, string) {}))
		return true
	}
	if s >= dt2StageComplete {
		return false
	}
	// The last medallion back: Smith's betrayal plays and
	// the finale opens (compressed cell/Figure fight).
	if last := q.lastChapter(p); last != nil && q.chapterFound(p, last) && dt2Has(p, last.medal) {
		p81Delete(p, last.medal, 1)
		p.SetAttribute(dt2AttrPlaced, q.placedMask(p)|(1<<last.statue))
		q.recordPlaced(p, last)
		p.SetAttribute(dt2AttrCutscene, true)
		q.setStage(p, dt2StageFinale)
		q.talk(p, dt2SmithVaultNPC, "the-desert-treasure-disputes-of-the-mahjarrat")
		return true
	}
	// Each medallion before the last meets the Mysterious
	// Figure on its way back (counted; the first plays its
	// transcript scene).
	meetings := q.pursuerMeetings(p)
	want := q.placedCount(p) + 1
	if want > 3 {
		want = 3
	}
	if s == dt2StageChapters && q.lastChapter(p) == nil && meetings < want && q.carriesUnplaced(p) {
		p.SetAttribute(dt2AttrPursuer, meetings+1)
		if meetings == 0 {
			p.SetAttribute(dt2AttrFirstMeeting, true)
			q.talk(p, dt2FigureNPC, "carnifex-maximus-vardorvis-returning-the-first-medallion")
		} else {
			p.SendMessage("The Mysterious Figure bars your way. \"Hand over the medallion!\"")
		}
		q.syncNative(p)
		return true
	}
	p.SendMessage("You enter the Ancient Vault.")
	q.syncNative(p)
	return true
}

func (q *desertTreasureII) carriesUnplaced(p *game.Player) bool {
	for i := range dt2Chapters {
		ch := &dt2Chapters[i]
		if !q.chapterPlaced(p, ch) && dt2Has(p, ch.medal) {
			return true
		}
	}
	return false
}

// ---- talks ----

func (q *desertTreasureII) talkSmith(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	s := q.stage(p)
	if s != dt2StageStarted && s != dt2StageVault && s != dt2StageFinale {
		return false
	}
	if s == dt2StageFinale && dt2Flag(p, dt2AttrWightsDone) {
		q.talk(p, event.NpcID, "the-desert-treasure-aftermath")
		return true
	}
	if s == dt2StageStarted && !dt2Flag(p, dt2AttrSmithIntro) {
		p.SetAttribute(dt2AttrSmithIntro, true)
		q.talk(p, event.NpcID, "familiar-faces-talking-to-asgarnia-smith")
		q.syncNative(p)
		return true
	}
	if s == dt2StageStarted && dt2Int(p, dt2AttrStatues)&31 != 31 {
		p.SendMessage("Asgarnia Smith asked you to inspect the four statues and plaque in the vault.")
		return true
	}
	if s == dt2StageFinale {
		if !dt2Flag(p, dt2AttrCutscene) {
			p.SetAttribute(dt2AttrCutscene, true)
			q.talk(p, event.NpcID, "the-desert-treasure-disputes-of-the-mahjarrat")
			return true
		}
		// Descend and face the wights.
		p.SetAttribute(dt2AttrWightIndex, 0)
		p.SetAttribute(dt2AttrWightsStarted, true)
		p.SendMessage("The Forsaken Assassin steps forward.")
		q.syncNative(p)
		return true
	}
	q.talk(p, event.NpcID, "familiar-faces-talking-to-asgarnia-smith-after-inspecting-the-vault")
	if s == dt2StageStarted {
		q.setStage(p, dt2StageVault)
	}
	return true
}

func (q *desertTreasureII) talkTerry(event *plugins.NpcInteractionEvent) bool {
	if q.stage(event.Player) != dt2StageVault {
		return false
	}
	q.talk(event.Player, event.NpcID, "familiar-faces-talking-to-terry-balando")
	q.setStage(event.Player, dt2StageDig)
	return true
}

func (q *desertTreasureII) talkBanikan(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	s := q.stage(p)
	if s < dt2StageDig || s >= dt2StageChapters || event.NpcID != dt2BanikanNPC {
		return false
	}
	switch {
	case s < dt2StageRocks:
		q.talk(p, event.NpcID, "familiar-faces-talking-to-dr-banikan")
		q.setStage(p, dt2StageRocks)
	case s == dt2StageRocks:
		q.talk(p, event.NpcID, "familiar-faces-talking-to-dr-banikan")
	case s == dt2StageGuardian:
		p.SendMessage("Defeat the Ancient Guardian in the military installation first.")
	case !dt2Flag(p, dt2AttrBanikanBriefed):
		p.SetAttribute(dt2AttrBanikanBriefed, true)
		q.talk(p, event.NpcID, "familiar-faces-entering-the-military-installation")
		q.syncNative(p)
	case !dt2Flag(p, dt2AttrGolemSolved):
		q.talk(p, event.NpcID, "familiar-faces-talking-to-dr-banikan-before-powering-up-the-golem-machine")
	case dt2Int(p, dt2AttrSearchedNames) != 15:
		q.talk(p, event.NpcID, "familiar-faces-powering-up-the-golem-machine-talking-to-dr-banikan-before-finishing-searching-for-all-of-the-names")
	default:
		// Banikan searches the golem himself, then leaves;
		// the Frostenhorn record opens the chapters.
		q.talk(p, event.NpcID, "familiar-faces-speaking-to-dr-banikan-again-before-he-decides-search-the-golem")
		p.SetAttribute(dt2AttrBanikanLeft, true)
		q.openChapters(p)
	}
	return true
}

func (q *desertTreasureII) openChapters(p *game.Player) {
	p.SetAttribute(dt2AttrVardorvisProg, 0)
	q.setStage(p, dt2StageChapters)
}

// Chapter talk chains (compressed sub-quests): each named
// NPC plays its variant and advances chapter progress.
func (q *desertTreasureII) talkElissa(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "vardorvis") {
		return false
	}
	if dt2Int(p, dt2AttrVardorvisProg) > 0 {
		q.talk(p, event.NpcID, "carnifex-maximus-vardorvis-talking-to-elissa-again")
		return true
	}
	q.talk(p, event.NpcID, "carnifex-maximus-vardorvis-talking-to-elissa")
	p.SetAttribute(dt2AttrVardorvisProg, 1)
	q.setChapterProgress(p, dt2ChapterByKey("vardorvis"), 4)
	return true
}

func (q *desertTreasureII) talkBarus(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "vardorvis") {
		return false
	}
	progress := dt2Int(p, dt2AttrVardorvisProg)
	if progress == 0 {
		p.SendMessage("Speak to Elissa at the Digsite about Vardorvis first.")
		return true
	}
	if progress > 1 {
		q.talk(p, event.NpcID, "carnifex-maximus-vardorvis-talking-to-barus-talking-to-barus-again")
		return true
	}
	q.talk(p, event.NpcID, "carnifex-maximus-vardorvis-talking-to-barus")
	p.SetAttribute(dt2AttrVardorvisProg, 2)
	q.setChapterProgress(p, dt2ChapterByKey("vardorvis"), 6)
	return true
}

func (q *desertTreasureII) talkKasonde(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "vardorvis") {
		return false
	}
	progress := dt2Int(p, dt2AttrVardorvisProg)
	if progress < 2 {
		p.SendMessage("Follow Kasonde's trail from Barus first.")
		return true
	}
	variant := "carnifex-maximus-vardorvis-talking-to-kasonde"
	if progress >= 6 {
		variant = "carnifex-maximus-vardorvis-talking-to-kasonde-talking-to-kasonde-again"
	}
	q.talk(p, event.NpcID, variant)
	if progress < 16 {
		p.SetAttribute(dt2AttrVardorvisProg, 16)
	}
	q.setChapterProgress(p, dt2ChapterByKey("vardorvis"),
		dt2ChapterByKey("vardorvis").entered)
	return true
}

func (q *desertTreasureII) talkCatalyticGuardian(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "leviathan") {
		return false
	}
	ch := dt2ChapterByKey("leviathan")
	if dt2Int(p, dt2ChapterProgressAttr("leviathan")) > 2 {
		q.talk(p, event.NpcID, "praefectus-classis-perseriya-talking-to-the-catalytic-guardian-talking-to-the-catalytic-guardian-after-exiting-the-scar-for-the-first-time")
		return true
	}
	q.talk(p, event.NpcID, "praefectus-classis-perseriya-talking-to-the-catalytic-guardian")
	q.setChapterProgress(p, ch, ch.entered)
	return true
}

func (q *desertTreasureII) talkPersten(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "leviathan") {
		return false
	}
	ch := dt2ChapterByKey("leviathan")
	progress := dt2Int(p, dt2ChapterProgressAttr("leviathan"))
	if progress <= 2 {
		p.SendMessage("Speak to the Catalytic Guardian about the Scar first.")
		return true
	}
	q.talk(p, event.NpcID, "praefectus-classis-perseriya-talking-to-wizard-persten")
	// The three passages, compressed: each report advances
	// toward the ship.
	next := progress + 12
	if next > 38 {
		next = 38
	}
	q.setChapterProgress(p, ch, next)
	return true
}

func (q *desertTreasureII) talkMalleta(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "sucellus") {
		return false
	}
	ch := dt2ChapterByKey("sucellus")
	q.talk(p, event.NpcID, "duke-sucellus-of-the-sixth-legion-talking-to-captain-malleta")
	q.setChapterProgress(p, ch, ch.entered)
	return true
}

func (q *desertTreasureII) talkRamarno(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "whisperer") {
		return false
	}
	ch := dt2ChapterByKey("whisperer")
	q.talk(p, event.NpcID, "the-whisperer-talking-to-ramarno")
	q.setChapterProgress(p, ch, 4)
	return true
}

func (q *desertTreasureII) talkPrescott(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "whisperer") {
		return false
	}
	ch := dt2ChapterByKey("whisperer")
	if dt2Int(p, dt2ChapterProgressAttr("whisperer")) < 4 {
		p.SendMessage("Prescott points you toward Ramarno by the Sacred Forge.")
		return true
	}
	q.talk(p, event.NpcID, "the-whisperer-talking-to-prescott")
	q.setChapterProgress(p, ch, ch.entered)
	return true
}

func (q *desertTreasureII) talkKetla(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !q.inChapter(p, "whisperer") {
		return false
	}
	ch := dt2ChapterByKey("whisperer")
	if dt2Int(p, dt2ChapterProgressAttr("whisperer")) < ch.entered {
		p.SendMessage("Descend into the Lassar Undercity first.")
		return true
	}
	variant := "the-whisperer-talking-to-ketla-after-coming-to"
	if dt2Has(p, dt2RingVisibilityItem) {
		variant = "the-whisperer-talking-to-ketla-with-the-ring-of-visibility"
	}
	q.talk(p, event.NpcID, variant)
	q.setChapterProgress(p, ch, 16)
	return true
}

// Boss talks mark the encounter started (upstream
// talk*Boss / progressBosses).
func (q *desertTreasureII) talkBoss(key string) func(*plugins.NpcInteractionEvent) bool {
	return func(event *plugins.NpcInteractionEvent) bool {
		p := event.Player
		if !q.inChapter(p, key) {
			return false
		}
		ch := dt2ChapterByKey(key)
		q.markBossStarted(p, ch)
		p.SendMessage("The encounter begins.")
		return true
	}
}

// ---- objects ----

func (q *desertTreasureII) objectInteraction(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if p == nil {
		return false
	}
	option := strings.ToLower(event.Option)
	switch event.ObjectID {
	case dt2VaultDoorObj, dt2VaultDoor2Obj:
		return q.vaultDoor(event)
	case dt2PlaqueObj:
		if q.stage(p) >= dt2StageStarted && q.stage(p) < dt2StageVault {
			p.SetAttribute(dt2AttrStatues, dt2Int(p, dt2AttrStatues)|16)
			q.syncNative(p)
		}
		p83Statement(p, "Let it be known that we, the ever faithful servants of the Empty Lord, have bound this vault in his name.")
		return true
	case dt2RocksObj, dt2CreviceObj:
		if q.stage(p) != dt2StageRocks {
			return false
		}
		if !q.hasPickaxe(p) {
			p.SendMessage("You need a pickaxe you can use to clear the rocks.")
			return true
		}
		p.SendMessage("You swing your pickaxe at the rocks...")
		q.setStage(p, dt2StageGuardian)
		p.SendMessage("...and successfully mine them away.")
		return true
	case dt2CrateObj:
		if q.stage(p) < dt2StageDig {
			return false
		}
		if q.hasPickaxe(p) {
			p.SendMessage("You already have a pickaxe you can use.")
		} else if p81FreeSlots(p) < 1 {
			p.SendMessage("You need a free inventory slot for the pickaxe.")
		} else {
			p81Give(p, dt2BronzePickaxeItem, 1)
			p.SendMessage("You take a bronze pickaxe from the crate.")
		}
		return true
	case dt2WinchObj:
		if q.stage(p) < dt2StageDig {
			return false
		}
		p83MoveTo(p, game.Location{X: 3404, Y: 9804, Z: 0})
		p.SendMessage("You descend the winch into the excavation.")
		return true
	case dt2AltarObj:
		return q.imbueCells(p)
	case dt2GolemObj:
		return q.inspectGolem(p)
	}
	// Statues: inspect (early) or place a medallion by
	// clicking with it carried (upstream uses item-on-
	// statue; both routes land here).
	for i, obj := range dt2StatueObjs {
		if event.ObjectID != obj {
			continue
		}
		return q.statue(p, i, option)
	}
	return false
}

func (q *desertTreasureII) hasPickaxe(p *game.Player) bool {
	// Any pickaxe the player carries counts (upstream
	// findBestPickaxe also checks level; compressed).
	for _, id := range []int{1265, 1267, 1269, 1271, 1273, 1275, 11920, 13243, 20014, 23677, 25376} {
		if dt2Has(p, id) {
			return true
		}
	}
	return false
}

func (q *desertTreasureII) statue(p *game.Player, index int, _ string) bool {
	s := q.stage(p)
	medal := dt2StatueMedals[index]
	// Placing: chapters open, medallion carried, not the
	// last chapter (Smith takes that one).
	if s == dt2StageChapters && dt2Has(p, medal) {
		var ch *dt2Chapter
		for i := range dt2Chapters {
			if dt2Chapters[i].statue == index {
				ch = &dt2Chapters[i]
			}
		}
		if ch != nil && !q.chapterPlaced(p, ch) {
			if last := q.lastChapter(p); last != nil && last.key == ch.key {
				p.SendMessage("Asgarnia Smith will want to see the last medallion first.")
				return true
			}
			p81Delete(p, medal, 1)
			p.SetAttribute(dt2AttrPlaced, q.placedMask(p)|(1<<index))
			q.recordPlaced(p, ch)
			p83Sound(p, dt2MedallionPlacedSound, 0)
			p83ItemStatement(p, medal, "You give the medallion to the statue.")
			q.syncNative(p)
			return true
		}
	}
	if s >= dt2StageStarted && s < dt2StageVault {
		p.SetAttribute(dt2AttrStatues, dt2Int(p, dt2AttrStatues)|(1<<index))
		q.syncNative(p)
	}
	holding := s >= dt2StageComplete || q.placedMask(p)&(1<<index) != 0
	if holding {
		p83Statement(p, "The statue is holding a medallion. A plaque on it reads: '"+dt2StatueTitles[index]+"'")
	} else {
		p83Statement(p, "The statue looks like it's meant to be holding something. A plaque on it reads: '"+dt2StatueTitles[index]+"'")
	}
	return true
}

// itemOnObject places a medallion on its statue (upstream
// handleItemOnObject statue branch).
func (q *desertTreasureII) itemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if p == nil || q.stage(p) != dt2StageChapters {
		return
	}
	for i, obj := range dt2StatueObjs {
		if event.ObjectID == obj && event.ItemID == dt2StatueMedals[i] {
			if q.statue(p, i, "") {
				event.Handled = true
			}
			return
		}
	}
}

func (q *desertTreasureII) imbueCells(p *game.Player) bool {
	if q.stage(p) != dt2StageMachine {
		return false
	}
	p.SetAttribute(dt2AttrAltarInspected, true)
	if p.Inventory().GetAmount(dt2ChargedCellItem) >= 8 || dt2Flag(p, dt2AttrCellsInserted) {
		p83Statement(p, "You've already imbued enough cells using this altar.")
		return true
	}
	amount := p.Inventory().GetAmount(dt2UnchargedCellItem)
	if amount == 0 {
		// Compressed: the war room crate of uncharged cells
		// is folded into the altar inspection.
		if p81FreeSlots(p) < 1 {
			p.SendMessage("You need inventory space for the uncharged cells.")
			return true
		}
		p81Give(p, dt2UnchargedCellItem, 8)
		amount = 8
	}
	p81Delete(p, dt2UnchargedCellItem, amount)
	p81Give(p, dt2ChargedCellItem, amount)
	p83ItemStatement(p, dt2ChargedCellItem, "You use the altar to imbue your cells with ancient energy.")
	q.syncNative(p)
	return true
}

// golemRecords in search order (upstream GOLEM_RECORDS).
var dt2GolemRecords = []struct {
	key     string
	bit     int
	variant string
}{
	{"vardorvis", 1, "familiar-faces-powering-up-the-golem-machine-vardorvis"},
	{"perseriya", 2, "familiar-faces-powering-up-the-golem-machine-perseriya"},
	{"sucellus", 4, "familiar-faces-powering-up-the-golem-machine-sucellus"},
	{"whisperer", 8, "familiar-faces-powering-up-the-golem-machine-the-whisperer-true-name-classified"},
}

func (q *desertTreasureII) inspectGolem(p *game.Player) bool {
	if q.stage(p) != dt2StageMachine {
		return false
	}
	if !dt2Flag(p, dt2AttrGolemInspected) {
		p.SetAttribute(dt2AttrGolemInspected, true)
		q.talk(p, dt2GolemNPC, "familiar-faces-inspecting-the-golem-machine")
		q.syncNative(p)
		return true
	}
	if !dt2Flag(p, dt2AttrCellsInserted) {
		if p.Inventory().GetAmount(dt2ChargedCellItem) < 8 {
			q.talk(p, dt2GolemNPC, "familiar-faces-inspecting-the-golem-machine-using-uncharged-cells-on-the-golem-machine")
			p.SendMessage("The golem needs eight charged cells. Imbue cells at the altar.")
			return true
		}
		p81Delete(p, dt2ChargedCellItem, 8)
		p.SetAttribute(dt2AttrCellsInserted, true)
		// Compressed puzzle: the arrangement is solved on
		// insertion (interface 838 not ported).
		p.SetAttribute(dt2AttrGolemSolved, true)
		q.talk(p, dt2GolemNPC, "familiar-faces-powering-up-the-golem-machine")
		q.syncNative(p)
		return true
	}
	// Search the records in turn.
	searched := dt2Int(p, dt2AttrSearchedNames)
	for _, record := range dt2GolemRecords {
		if searched&record.bit == 0 {
			p.SetAttribute(dt2AttrGolemFound, dt2Int(p, dt2AttrGolemFound)|record.bit)
			p.SetAttribute(dt2AttrSearchedNames, searched|record.bit)
			q.talk(p, dt2GolemNPC, record.variant)
			q.syncNative(p)
			return true
		}
	}
	q.talk(p, dt2GolemNPC, "familiar-faces-operating-the-golem-to-find-out-what-dr-banikan-searched")
	return true
}

// ---- deaths ----

func dt2IDIn(ids string, id int) bool {
	for _, part := range strings.Split(ids, ",") {
		if part == dt2Itoa(id) {
			return true
		}
	}
	return false
}

func (q *desertTreasureII) npcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	s := q.stage(p)
	// Ancient Guardian opens the war room.
	if s == dt2StageGuardian && (event.NpcID == dt2GuardianNPC || event.NpcID == dt2Guardian2NPC) {
		q.setStage(p, dt2StageMachine)
		p.SendMessage("The Ancient Guardian falls. Search the military installation.")
		return
	}
	// Final wights, in order.
	if s == dt2StageFinale && dt2Flag(p, dt2AttrWightsStarted) && !dt2Flag(p, dt2AttrWightsDone) {
		wights := []int{dt2WightAssassinNPC, dt2WightKetlaNPC, dt2WightKasondeNPC, dt2WightPerstenNPC}
		names := []string{"Ketla the Unworthy steps forward.", "Kasonde the Craven steps forward.", "Persten the Deceitful steps forward."}
		index := dt2Int(p, dt2AttrWightIndex)
		if index >= 0 && index < 4 && event.NpcID == wights[index] {
			next := index + 1
			p.SetAttribute(dt2AttrWightIndex, next)
			if next < 4 {
				p.SendMessage(names[next-1])
			} else {
				p.SetAttribute(dt2AttrWightsDone, true)
				p.SendMessage("Sliske's four wights are defeated. Speak with Azzanadra as the Mahjarrat's dispute concludes.")
				q.talk(p, dt2SliskeNPC, "the-desert-treasure-aftermath")
			}
			q.syncNative(p)
			return
		}
	}
	// Chapter bosses award their medallion.
	if s != dt2StageChapters {
		return
	}
	for i := range dt2Chapters {
		ch := &dt2Chapters[i]
		if q.chapterPlaced(p, ch) || !dt2IDIn(ch.bossIDs, event.NpcID) {
			continue
		}
		q.markBossStarted(p, ch)
		q.setChapterProgress(p, ch, ch.killed)
		if !dt2Has(p, ch.medal) {
			giveReward(p, ch.medal, 1)
		}
		q.markFound(p, ch)
		p.SendMessage("The medallion has fallen. Take it back to the Ancient Vault and place it on its statue.")
		return
	}
}

// ---- dialogue actions / rewards ----

func (q *desertTreasureII) dialogueAction(event *game.NpcDialogueActionEvent) {
	p := event.Player
	if p == nil {
		return
	}
	switch event.StepID {
	case "THImb4":
		if dt2Flag(p, dt2AttrWightsDone) {
			q.setAftermath(p, 112)
		}
	case "aP86Oy":
		if dt2Flag(p, dt2AttrWightsDone) {
			q.setAftermath(p, 114)
		}
	case "xGIiPZ":
		if dt2Flag(p, dt2AttrWightsDone) {
			q.rewardFinal(p)
		}
	case "acAj3M":
		if dt2Flag(p, dt2AttrWightsDone) {
			p.SendMessage("Sliske completes the spell and the Elder Horn vanishes in a burst of shadow.")
		}
	}
}

func (q *desertTreasureII) setAftermath(p *game.Player, value int) {
	if dt2Int(p, dt2AttrAftermath) < value {
		p.SetAttribute(dt2AttrAftermath, value)
	}
	q.syncNative(p)
}

// rewardFinal hands out the ring of shadows (replacing
// the ring of visibility) and three ancient lamps, then
// completes (upstream rewardFinalQuest).
func (q *desertTreasureII) rewardFinal(p *game.Player) {
	if q.quest.IsComplete(p) {
		return
	}
	p.SetAttribute(dt2AttrWightsDone, true)
	wornVisibility := false
	if eq := p.Equipment(); eq != nil {
		if eq.ItemAt(game.RingSlot).ID() == dt2RingVisibilityItem {
			wornVisibility = true
		}
		for _, id := range []int{dt2RingVisibilityItem, dt2RingShadowsItem} {
			if eq.GetAmount(id) > 0 {
				eq.DeleteNumber(id, eq.GetAmount(id))
			}
		}
	}
	for _, id := range []int{dt2RingVisibilityItem, dt2RingShadowsItem} {
		if p.Inventory().GetAmount(id) > 0 {
			p81Delete(p, id, p.Inventory().GetAmount(id))
		}
	}
	if wornVisibility && p.Equipment() != nil {
		p.Equipment().Set(game.RingSlot, game.NewItem(dt2RingShadowsUnchg, 1))
	} else {
		giveReward(p, dt2RingShadowsUnchg, 1)
	}
	for i := 0; i < 3; i++ {
		giveReward(p, dt2AncientLampItem, 1)
	}
	q.quest.Complete(p, CompleteOptions{})
	q.syncNative(p)
}

// ancientLamp is the reward lamp: 100,000 XP in a combat
// skill of level 60+ (upstream handleItemAction).
func (q *desertTreasureII) itemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	if p == nil || event.ItemID != dt2AncientLampItem ||
		!strings.EqualFold(event.Option, "rub") || !q.quest.IsComplete(p) {
		return
	}
	slot := event.Slot
	if p.Inventory().Get(slot).ID() != dt2AncientLampItem {
		event.Handled = true
		return
	}
	event.Handled = true
	skills := []int{game.SkillAttack, game.SkillStrength, game.SkillDefence,
		game.SkillHitpoints, game.SkillRanged, game.SkillMagic, game.SkillPrayer}
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player: p, MinLevel: 60, Skills: skills,
		OnConfirm: func(skill int, name string) *string {
			if p.Inventory().Get(slot).ID() != dt2AncientLampItem {
				return nil
			}
			allowed := false
			for _, s := range skills {
				if s == skill {
					allowed = true
				}
			}
			if !allowed || p.Skills().MaxLevel(skill) < 60 {
				return nil
			}
			before := p.Skills().Experience(skill)
			p.Skills().AddExperiences(skill, 100000)
			if p.Skills().Experience(skill) == before {
				return nil
			}
			p.Inventory().DeleteAtSlot(slot, 1, true)
			p.SetAttribute(dt2AttrLampUsed, true)
			q.syncNative(p)
			message := "You have been awarded 100,000 " + name + " XP!"
			return &message
		},
	})
}

func (q *desertTreasureII) canBankItem(event *plugins.CanBankItemEvent) {
	for i := range dt2Chapters {
		if event.Item.ID() == dt2Chapters[i].medal {
			allow := false
			event.Allow = &allow
			if event.Player != nil && !event.Quiet {
				event.Player.SendMessage("The medallion cannot be placed in the bank.")
			}
			return
		}
	}
}

// answerBossDefeated answers
// "desert-treasure-ii:boss-defeated" {player, boss}.
func (q *desertTreasureII) answerBossDefeated(payload any) {
	req, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := req["player"].(*game.Player)
	key, _ := req["boss"].(string)
	ch := dt2ChapterByKey(key)
	if p == nil || ch == nil {
		return
	}
	if q.chapterValue(p, ch) >= ch.killed {
		req["defeated"] = true
	}
}

func (q *desertTreasureII) login(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Legacy chapter stages rewrite to the open chapters,
	// with placed medallions taking their slots.
	if s := q.quest.GetStage(p); s >= 8 && s <= 10 {
		for i := range dt2Chapters {
			if q.chapterPlaced(p, &dt2Chapters[i]) {
				q.recordPlaced(p, &dt2Chapters[i])
			}
		}
		if q.pursuerMeetings(p) < q.placedCount(p) {
			p.SetAttribute(dt2AttrPursuer, q.placedCount(p))
		}
		q.quest.SetStage(p, dt2StageChapters)
	}
	q.syncNative(p)
}

func registerDesertTreasureII(rt *runtime, api *plugins.Api) *desertTreasureII {
	q := &desertTreasureII{rt: rt, api: api}

	for _, key := range []string{
		dt2AttrStatues, dt2AttrCellsInserted, dt2AttrGolemSolved,
		dt2AttrGolemInspected, dt2AttrAltarInspected, dt2AttrSearchedNames,
		dt2AttrBanikanBriefed, dt2AttrBanikanLeft, dt2AttrSmithIntro,
		dt2AttrFirstMeeting, dt2AttrCutscene, dt2AttrWightsStarted,
		dt2AttrWightsDone, dt2AttrVardorvisProg,
	} {
		api.PersistAttribute(key)
	}
	api.PersistAttribute(dt2AttrGolemFound, 0)
	api.PersistAttribute(dt2AttrPlaced, 0)
	api.PersistAttribute(dt2AttrFound, 0)
	api.PersistAttribute(dt2AttrBossesStarted, 0)
	api.PersistAttribute(dt2AttrMedalOrder, 0)
	api.PersistAttribute(dt2AttrPursuer, 0)
	api.PersistAttribute(dt2AttrAftermath, 0)
	api.PersistAttribute(dt2AttrWightIndex, 0)
	api.PersistAttribute(dt2AttrLampUsed, false)
	for i := range dt2Chapters {
		api.PersistAttribute(dt2ChapterProgressAttr(dt2Chapters[i].key), 0)
	}

	q.quest = rt.registerQuest(api, QuestDef{
		Key: "desert_treasure_ii", Name: dt2Page,
		VarpID: dt2VarpID, HasVarp: true,
		VarbitID: dt2VarbitID, HasVarbit: true,
		StartedValue:    intPtr(dt2StageStarted),
		CompletionValue: intPtr(dt2StageComplete),
		QuestPoints:     5,
		VarbitValue:     q.nativeProgress,
		OtherRewards: []string{
			"Ring of shadows",
			"Three ancient lamps",
			"Access to Vardorvis, the Leviathan, Duke Sucellus and the Whisperer",
		},
		BuildJournal: q.journal,
	})

	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		if q.objectInteraction(event) {
			event.Handled = true
		}
	})
	api.OnItemOnObject(q.itemOnObject, &plugins.ItemUseFilter{})
	api.OnItemAction(q.itemAction)
	api.OnCanBankItem(q.canBankItem)
	api.OnCustomEvent("npc-dialogue:action", func(payload any) {
		if event, ok := payload.(*game.NpcDialogueActionEvent); ok {
			q.dialogueAction(event)
		}
	})
	api.OnCustomEvent("desert-treasure-ii:boss-defeated", q.answerBossDefeated)
	api.OnNpcInteraction("Asgarnia Smith", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkSmith,
	})
	api.OnNpcInteraction("Terry Balando", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkTerry,
	})
	api.OnNpcInteraction("Dr Banikan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBanikan,
	})
	api.OnNpcInteraction("Elissa", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkElissa,
	})
	api.OnNpcInteraction("Barus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBarus,
	})
	api.OnNpcInteraction("Kasonde", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkKasonde,
	})
	api.OnNpcInteraction("Catalytic Guardian", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkCatalyticGuardian,
	})
	api.OnNpcInteraction("Wizard Persten", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkPersten,
	})
	api.OnNpcInteraction("Captain Malleta", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkMalleta,
	})
	api.OnNpcInteraction("Ramarno", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkRamarno,
	})
	api.OnNpcInteraction("Prescott", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkPrescott,
	})
	api.OnNpcInteraction("Ketla", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkKetla,
	})
	api.OnNpcInteraction("Vardorvis", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBoss("vardorvis"),
	})
	api.OnNpcInteraction("The Leviathan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBoss("leviathan"),
	})
	api.OnNpcInteraction("Duke Sucellus", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBoss("sucellus"),
	})
	api.OnNpcInteraction("The Whisperer", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.talkBoss("whisperer"),
	})
	api.OnNpcInteraction("Odd Figure", map[string]plugins.NpcInteractionHandler{
		"Disturb": q.talkBoss("whisperer"),
		"Talk-to": q.talkBoss("whisperer"),
	})
	api.OnNpcDeath(q.npcDeath)
	api.OnPlayerLogin(q.login)
	return q
}
