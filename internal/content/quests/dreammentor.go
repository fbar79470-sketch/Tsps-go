package quests

import (
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Dream Mentor (members), ported from DreamMentor.Quest.js
// (1,364 lines). The words come from the "Dream Mentor"
// transcript page; this file supplies the Talk-to dispatch
// for the fallen man/Cyrisus, 'Bird's-Eye' Jack and the
// Oneiromancer, the food/spirit recovery loop, the
// chest-and-armour check, the dream potion chain, the
// Dream Hall brazier and the four-monster dream fight.
//
// Stages (varbit 3618 "dream_prog", varp 1003; native
// mapping in VarbitValue): 2 helping, 6 named Cyrisus, 16
// armour requested, 18 dressed, 20 fear revealed, 22 plan
// agreed + vial, 24 potion made, 26 in the dream, 28
// fears conquered, 30 complete. Sibling varbits: 3621
// health, 3622 spirit, 3623 armament, 3624 banker intro,
// 3634 Cyrisus multi, 2430 brazier lit.
//
// Requirements: Lunar Diplomacy, Eadgar's Ruse, combat
// level 85. Rewards: 2 QP, 15,000 Hitpoints + 10,000
// Magic XP, dreamy lamp (15,000 XP wish), seven Lunar
// spells, Lunar bank access without a Seal of Passage.
//
// Gaps (upstream's): Cyrisus keeps one cave model; his
// bank is the chest item, not a container; an owner-only
// Jack spawns on the bank floor at 2099,3919 during
// stages 16-29; Astral Contact variants never play; the
// fight is one owner-only boss at a time, no Doubt, no
// overhead variants, the static Inadequacy is removed on
// entry and respawned on leaving; "Our lives" has no Read
// text.

const (
	dmPage      = "Dream Mentor"
	dmStartHook = "quest:dream-mentor:start"
	dmVarp      = 1003
	dmVarbit    = 3618

	dmStageStarted  = 2
	dmStageNamed    = 6
	dmStageArmour   = 16
	dmStageDressed  = 18
	dmStageFear     = 20
	dmStageVial     = 22
	dmStagePotion   = 24
	dmStageDream    = 26
	dmStageDefeated = 28
	dmStageComplete = 30

	dmFallenManNPC    = 3465
	dmFallenBareNPC   = 3466
	dmCyrisusSitNPC   = 3467
	dmCyrisusRangeNPC = 3469
	dmCyrisusMeleeNPC = 3470
	dmCyrisusMageNPC  = 3471
	dmJackNPC         = 3472
	dmOneiromancerNPC = 3835
	dmInadequacyNPC   = 3473
	dmEverlastingNPC  = 3474
	dmUntouchableNPC  = 3475
	dmIllusiveNPC     = 3476

	dmChestItem       = 11158
	dmVialEmptyItem   = 11151
	dmVialWaterItem   = 11152
	dmVialHerbItem    = 11153
	dmPotionItem      = 11154
	dmGroundAstral    = 11155
	dmAstralShards    = 11156
	dmDreamyLampItem  = 11157
	dmGoutweedItem    = 3261
	dmAstralRuneItem  = 9075
	dmHammerItem      = 2347
	dmPestleItem      = 233
	dmTinderboxItem   = 590
	dmOurLivesObj     = 11398
	dmBrazierUnlitObj = 16810
	dmBrazierLitObj   = 16811

	dmHealthAttr      = "quest.dream_mentor.health"
	dmSpiritAttr      = "quest.dream_mentor.spirit"
	dmArmamentAttr    = "quest.dream_mentor.armament"
	dmLastFoodAttr    = "quest.dream_mentor.last-food"
	dmWokenAttr       = "quest.dream_mentor.woken"
	dmNameKnownAttr   = "quest.dream_mentor.name-known"
	dmCheckpoint1Attr = "quest.dream_mentor.spirit-checkpoint-1"
	dmCheckpoint2Attr = "quest.dream_mentor.spirit-checkpoint-2"
	dmChestTakenAttr  = "quest.dream_mentor.chest-taken"
	dmChestItemsAttr  = "quest.dream_mentor.chest-items"
	dmArmourStyleAttr = "quest.dream_mentor.armour-style"
	dmGearCheckAttr   = "quest.dream_mentor.gear-checkpoint"
	dmFearToldAttr    = "quest.dream_mentor.fear-told"
	dmBankerIntroAttr = "quest.dream_mentor.banker-intro"
	dmBrazierAttr     = "quest.dream_mentor.brazier-lit"
	dmIntroPendAttr   = "quest.dream_mentor.intro-pending"
	dmBossIndexAttr   = "quest.dream_mentor.boss-index"
	dmConvoAttr       = "quest.dream_mentor.convo-active"
)

var (
	dmCaveNPCs    = map[int]bool{dmFallenManNPC: true, dmFallenBareNPC: true, dmCyrisusSitNPC: true}
	dmOutsideNPCs = map[int]bool{dmCyrisusRangeNPC: true, dmCyrisusMeleeNPC: true, dmCyrisusMageNPC: true}
	dmBossOrder   = []int{dmInadequacyNPC, dmEverlastingNPC, dmUntouchableNPC, dmIllusiveNPC}
	dmSinkObjs    = map[int]bool{16704: true, 16705: true}
	dmVialItems   = map[int]bool{dmVialEmptyItem: true, dmVialWaterItem: true, dmVialHerbItem: true}
	// Armour sets by style/slot (cache item ids).
	dmArmourSets = map[string]map[string]int{
		"melee":  {"head": 1149, "body": 4712, "legs": 4714, "feet": 2577, "weapon": 4151},
		"ranged": {"head": 3385, "body": 4736, "legs": 4751, "feet": 4129, "weapon": 861},
		"mage":   {"head": 2581, "body": 2513, "legs": 2497, "feet": 6920, "weapon": 4675},
	}
	dmCyrisOutsideValue = map[string]int{"melee": 1, "mage": 2, "ranged": 3}
	dmCyrisBrazierValue = map[string]int{"melee": 4, "mage": 5, "ranged": 6}
	dmCyrisByStyle      = map[string]int{
		"melee": dmCyrisusMeleeNPC, "mage": dmCyrisusMageNPC, "ranged": dmCyrisusRangeNPC,
	}
	dmDreamEntry = game.Location{X: 1824, Y: 5156, Z: 2}
	dmDreamExit  = game.Location{X: 2074, Y: 3913, Z: 0}
	dmStaticTile = game.Location{X: 1823, Y: 5149, Z: 2}
	dmBossTiles  = []game.Location{
		{X: 1824, Y: 5144, Z: 2}, {X: 1824, Y: 5146, Z: 2},
		{X: 1824, Y: 5150, Z: 2}, {X: 1824, Y: 5152, Z: 2},
	}
	dmBrazierTile  = game.Location{X: 2074, Y: 3911, Z: 0}
	dmJackTile     = game.Location{X: 2099, Y: 3919, Z: 0}
	dmRandomConvos = map[string]bool{"u0G8_8": true, "FGAqZp": true, "m-cazF": true, "o18slu": true}
	dmAllAttrs     = []string{
		dmHealthAttr, dmSpiritAttr, dmArmamentAttr, dmLastFoodAttr, dmWokenAttr,
		dmNameKnownAttr, dmCheckpoint1Attr, dmCheckpoint2Attr, dmChestTakenAttr,
		dmChestItemsAttr, dmArmourStyleAttr, dmGearCheckAttr, dmFearToldAttr,
		dmBankerIntroAttr, dmBrazierAttr, dmIntroPendAttr, dmBossIndexAttr, dmConvoAttr,
	}
)

type dreamMentor struct {
	rt            *runtime
	api           *plugins.Api
	quest         *Quest
	bosses        map[*game.Player]*game.NPC
	jacks         map[*game.Player]*game.NPC
	staticRemoved bool
	random        func(int) int
}

func (d *dreamMentor) stage(p *game.Player) int { return d.quest.GetStage(p) }
func (d *dreamMentor) setStage(p *game.Player, stage int) {
	if d.stage(p) != stage {
		d.quest.SetStage(p, stage)
	}
}
func dmClamp100(v int) int { return max(0, min(100, v)) }
func (d *dreamMentor) health(p *game.Player) int {
	return dmClamp100(p81Attr(p, dmHealthAttr))
}
func (d *dreamMentor) spirit(p *game.Player) int {
	return dmClamp100(p81Attr(p, dmSpiritAttr))
}
func (d *dreamMentor) armament(p *game.Player) int {
	return dmClamp100(p81Attr(p, dmArmamentAttr))
}
func (d *dreamMentor) setHealth(p *game.Player, v int) {
	p.SetAttribute(dmHealthAttr, v)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3621, v)
	}
}
func (d *dreamMentor) setSpirit(p *game.Player, v int) {
	p.SetAttribute(dmSpiritAttr, v)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3622, v)
	}
}
func (d *dreamMentor) nameKnown(p *game.Player) bool {
	return p81Flag(p, dmNameKnownAttr) || d.stage(p) >= dmStageNamed
}
func (d *dreamMentor) hasAnyVial(p *game.Player) bool {
	for item := range dmVialItems {
		if p81Has(p, item, 1) {
			return true
		}
	}
	return false
}
func (d *dreamMentor) meetsRequirements(p *game.Player) bool {
	return k132aQuestComplete(d.rt, p, "lunar_diplomacy") &&
		k132aQuestComplete(d.rt, p, "eadgars_ruse") &&
		p.Skills().CombatLevel() >= 85
}
func dmIsEdible(p *game.Player, itemID int) bool {
	src, ok := p.ItemDefinitions().(game.ItemActionSource)
	if !ok || src == nil {
		return false
	}
	for _, action := range src.InventoryActions(itemID) {
		if strings.EqualFold(action, "eat") || strings.EqualFold(action, "drink") {
			return true
		}
	}
	return false
}
func (d *dreamMentor) armourStyle(p *game.Player) string {
	if style, _ := p.GetAttribute(dmArmourStyleAttr).(string); style == "melee" ||
		style == "ranged" || style == "mage" {
		return style
	}
	skills := p.Skills()
	melee := max(skills.MaxLevel(game.SkillAttack), skills.MaxLevel(game.SkillStrength))
	ranged, magic := skills.MaxLevel(game.SkillRanged), skills.MaxLevel(game.SkillMagic)
	style := "melee"
	if magic > melee && magic >= ranged {
		style = "mage"
	} else if ranged > melee && ranged > magic {
		style = "ranged"
	}
	p.SetAttribute(dmArmourStyleAttr, style)
	return style
}
func (d *dreamMentor) cyrisusNpcID(p *game.Player) int {
	if id := dmCyrisByStyle[d.armourStyle(p)]; id != 0 {
		return id
	}
	return dmCyrisusMeleeNPC
}

// chestItems is stored as "slot=item,slot=item" so it
// persists as a plain string attribute.
func (d *dreamMentor) chestItems(p *game.Player) map[string]int {
	out := map[string]int{}
	raw, _ := p.GetAttribute(dmChestItemsAttr).(string)
	for _, part := range strings.Split(raw, ",") {
		slot, value, ok := strings.Cut(part, "=")
		if ok {
			if id, err := strconv.Atoi(value); err == nil {
				out[slot] = id
			}
		}
	}
	return out
}
func (d *dreamMentor) setChestItems(p *game.Player, items map[string]int) {
	slots := make([]string, 0, len(items))
	for slot := range items {
		slots = append(slots, slot)
	}
	sort.Strings(slots)
	parts := make([]string, 0, len(slots))
	for _, slot := range slots {
		parts = append(parts, slot+"="+strconv.Itoa(items[slot]))
	}
	p.SetAttribute(dmChestItemsAttr, strings.Join(parts, ","))
}
func (d *dreamMentor) gearCorrect(p *game.Player) bool {
	wanted := dmArmourSets[d.armourStyle(p)]
	stored := d.chestItems(p)
	for slot, item := range wanted {
		if stored[slot] != item {
			return false
		}
	}
	return true
}
func (d *dreamMentor) brazierLit(p *game.Player) bool {
	if p81Flag(p, dmBrazierAttr) {
		return true
	}
	if sender := questSenderOf(p); sender != nil && sender.GetVarbit(2430) > 0 {
		p81SetFlag(p, dmBrazierAttr, true)
		return true
	}
	return false
}
func (d *dreamMentor) variantSteps(variant string) []definition.DialogueStep {
	if record := d.rt.transcriptRecord(dmPage); record != nil {
		return record.Variants[variant]
	}
	return nil
}
func (d *dreamMentor) syncVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	stage := d.stage(p)
	sender.SendVarbit(3621, d.health(p))
	sender.SendVarbit(3622, d.spirit(p))
	sender.SendVarbit(3623, d.armament(p))
	sender.SendVarbit(3624, boolInt(p81Flag(p, dmBankerIntroAttr)))
	style, _ := p.GetAttribute(dmArmourStyleAttr).(string)
	cyris := 0
	if style != "" && stage >= dmStageFear && stage < dmStageComplete {
		if stage >= dmStagePotion && stage < dmStageDefeated {
			cyris = dmCyrisBrazierValue[style]
		} else {
			cyris = dmCyrisOutsideValue[style]
		}
	}
	sender.SendVarbit(3634, cyris)
	if stage >= dmStageStarted {
		sender.SendVarbit(2430, boolInt(d.brazierLit(p)))
	}
}
func (d *dreamMentor) play(p *game.Player, npcID int, variant string, npc *game.NPC) {
	d.rt.startTranscript(p, npcID, dmPage, variant, npc)
}

// ---- journal ----

func (d *dreamMentor) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= dmStageComplete:
		return []string{
			"<str>I found a fallen man in the caves north of the Lunar Isle mine</str>",
			"<str>and helped him recover. His name was Cyrisus.</str>",
			"<str>He was afraid of combat, so the Oneiromancer and I helped him</str>",
			"<str>enter a shared dream, where he conquered his fears.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= dmStageDefeated:
		return []string{
			"<str>I helped Cyrisus recover in the Lunar Isle mine and face his</str>",
			"<str>fear of combat in a shared dream.</str></str>", "",
			"I should speak to the <col=800000>Oneiromancer</col> about what we achieved.",
		}
	case stage >= dmStageDream:
		return []string{
			"<str>I helped Cyrisus recover in the Lunar Isle mine and make the</str>",
			"<str>Potion of Shared Dreaming.</str></str>", "",
			"I must defeat the monsters of <col=800000>Cyrisus's</col> fears in the dream:",
			"the <col=800000>Inadequacy</col>, the <col=800000>Everlasting</col>, the <col=800000>Untouchable</col>",
			"and the <col=800000>Illusive</col>.",
		}
	case stage >= dmStagePotion:
		return []string{
			"<str>I helped Cyrisus recover in the Lunar Isle mine and the</str>",
			"<str>Oneiromancer agreed to help him face his fear of combat.</str></str>", "",
			"I should light the <col=800000>ceremonial brazier</col> in the <col=800000>Dream Hall</col> with a",
			"tinderbox and speak to <col=800000>Cyrisus</col> beside it to enter the dream.",
		}
	case stage >= dmStageVial:
		return []string{
			"<str>I helped Cyrisus recover in the Lunar Isle mine and the</str>",
			"<str>Oneiromancer agreed to help him face his fear of combat.</str></str>", "",
			"I need to make the <col=800000>Potion of Shared Dreaming</col>: water, goutweed",
			"and a ground astral rune in the <col=800000>dream vial</col>.",
		}
	case stage >= dmStageFear:
		return []string{
			"<str>I helped Cyrisus recover and gave him a set of armour from</str>",
			"<str>his bank chest.</str></str>", "",
			"Cyrisus told me he is afraid of combat. I should meet him at the",
			"<col=800000>Oneiromancer</col> south-east of the Lunar Isle bank.",
		}
	case stage >= dmStageDressed:
		return []string{
			"<str>I found a fallen man in the caves north of the Lunar Isle mine</str>",
			"<str>and helped him recover. His name was Cyrisus.</str></str>", "",
			"Cyrisus likes the armour I brought. I should speak to him again",
			"about his fear of combat.",
		}
	case stage >= dmStageArmour:
		return []string{
			"<str>I found a fallen man in the caves north of the Lunar Isle mine</str>",
			"<str>and helped him recover. His name was Cyrisus.</str></str>", "",
			"Cyrisus needs armour before he can leave. I should talk to",
			"<col=800000>'Bird's-Eye' Jack</col> at the <col=800000>Lunar Isle bank</col> about his chest.",
		}
	case stage >= dmStageNamed:
		return []string{
			"<str>I found a fallen man in the caves north of the Lunar Isle mine</str>",
			"<str>and helped him recover. His name is Cyrisus.</str></str>", "",
			"I still need to improve his <col=800000>health</col> and <col=800000>spirit</col>.",
		}
	case stage >= dmStageStarted:
		return []string{
			"<str>I found a fallen man in the caves north of the Lunar Isle mine</str>",
			"<str>and agreed to help him.</str></str>", "",
			"He needs food to improve his <col=800000>health</col> and conversation to lift",
			"his <col=800000>spirit</col>.",
		}
	}
	return []string{
		"I can start this quest by talking to the <col=800000>fallen man</col> in the",
		"caves north of the <col=800000>Lunar Isle mine</col>.", "",
		"I must have completed <col=800000>Lunar Diplomacy</col> and <col=800000>Eadgar's Ruse</col>",
		"and have a combat level of 85.",
	}
}

// ---- recovery ----

func (d *dreamMentor) randomSpiritMenu() []definition.DialogueStep {
	var menus []definition.DialogueStep
	for _, step := range d.variantSteps("spirit-possible-conversations") {
		if step.Type == "choice" && len(step.Options) > 0 {
			menus = append(menus, step)
		}
	}
	if len(menus) == 0 {
		return nil
	}
	return []definition.DialogueStep{menus[d.random(len(menus))]}
}
func (d *dreamMentor) startSpiritConversation(p *game.Player) {
	menu := d.randomSpiritMenu()
	if len(menu) == 0 {
		return
	}
	p81SetFlag(p, dmConvoAttr, true)
	d.rt.startTranscriptSelect(p, dmFallenManNPC, dmPage,
		"spirit-possible-conversations", nil,
		func([]definition.DialogueStep) []definition.DialogueStep { return menu })
}
func (d *dreamMentor) recoveryChat(p *game.Player, npcID int, npc *game.NPC) {
	health, spirit := d.health(p), d.spirit(p)
	if !d.nameKnown(p) && health >= 70 && spirit >= 75 {
		p81SetFlag(p, dmNameKnownAttr, true)
		d.setStage(p, dmStageNamed)
		d.play(p, npcID, "spirit-reaching-food-and-spirit-threshold", npc)
		return
	}
	if d.nameKnown(p) {
		if spirit >= 100 && !p81Flag(p, dmCheckpoint2Attr) {
			p81SetFlag(p, dmCheckpoint2Attr, true)
			d.play(p, npcID, "spirit-checkpoint-reached-2", npc)
			return
		}
		if health >= 100 && spirit >= 100 {
			d.setStage(p, dmStageArmour)
			d.ensureJack(p)
			d.play(p, npcID, "spirit-reaching-both-thresholds-again", npc)
			return
		}
	}
	if spirit >= 100 && !p81Flag(p, dmCheckpoint2Attr) {
		p81SetFlag(p, dmCheckpoint2Attr, true)
		d.play(p, npcID, "spirit-checkpoint-reached-2", npc)
		return
	}
	if spirit >= 50 && !p81Flag(p, dmCheckpoint1Attr) {
		p81SetFlag(p, dmCheckpoint1Attr, true)
		d.play(p, npcID, "spirit-checkpoint-reached", npc)
		return
	}
	d.startSpiritConversation(p)
}
func (d *dreamMentor) feedFallenMan(p *game.Player, npcID, itemID int, npc *game.NPC) {
	if !dmIsEdible(p, itemID) {
		d.play(p, npcID, "recovery-using-inedible-items-on-him", npc)
		return
	}
	if d.health(p) >= 100 {
		d.play(p, npcID, "spirit-using-food-on-him-after-reaching-food-threshold", npc)
		return
	}
	if p81Attr(p, dmLastFoodAttr) == itemID {
		variant := "recovery-feeding-him-something-he-recently-ate"
		if d.nameKnown(p) {
			variant = "spirit-feeding-him-something-he-recently-ate-after-learning-his-name"
		}
		d.play(p, npcID, variant, npc)
		return
	}
	if !p81Has(p, itemID, 1) {
		return
	}
	p81Delete(p, itemID, 1)
	p.SetAttribute(dmLastFoodAttr, itemID)
	health := min(100, d.health(p)+5)
	d.setHealth(p, health)
	if !p81Flag(p, dmWokenAttr) && health >= 30 {
		p81SetFlag(p, dmWokenAttr, true)
		d.play(p, npcID, "recovery-waking-up", npc)
		return
	}
	variant := "recovery-using-edible-items-on-him"
	if d.nameKnown(p) {
		variant = "spirit-using-edible-items-on-him-after-learning-his-name"
	}
	d.play(p, npcID, variant, npc)
}

// ---- Talk-to dispatch ----

func (d *dreamMentor) talkCaveNpc(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !dmCaveNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	event.Handled = true
	switch {
	case d.quest.IsComplete(p) || stage >= dmStageFear:
		d.play(p, event.NpcID, "gearing-up-talking-to-cyrisus-again-2", event.NPC)
	case stage == 0:
		d.play(p, event.NpcID, "starting-off", event.NPC)
	case stage >= dmStageArmour:
		d.talkCaveAtArmour(p, event.NpcID, event.NPC)
	case !p81Flag(p, dmWokenAttr):
		d.play(p, event.NpcID, "starting-off-talking-to-the-fallen-man", event.NPC)
	default:
		d.recoveryChat(p, event.NpcID, event.NPC)
	}
	return true
}
func (d *dreamMentor) talkCaveAtArmour(p *game.Player, npcID int, npc *game.NPC) {
	if d.stage(p) == dmStageArmour {
		if !p81Has(p, dmChestItem, 1) {
			d.play(p, npcID, "gearing-up-talking-to-cyrisus-again", npc)
		} else {
			d.play(p, npcID, "gearing-up-bringing-him-gear-in-person", npc)
		}
		return
	}
	if !p81Flag(p, dmGearCheckAttr) {
		p81SetFlag(p, dmGearCheckAttr, true)
		d.play(p, npcID, "gearing-up-checkpoint-reached", npc)
		return
	}
	if !p81Flag(p, dmFearToldAttr) {
		d.play(p, npcID, "gearing-up-fully-restored", npc)
		return
	}
	d.play(p, npcID, "gearing-up-talking-to-cyrisus-again-2", npc)
}
func (d *dreamMentor) talkCyrisus(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || !dmOutsideNPCs[event.NpcID] {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	loc := p.Location()
	if event.NPC != nil {
		loc = event.NPC.Location()
	}
	event.Handled = true
	if coaAbs(loc.X-dmBrazierTile.X) <= 4 && coaAbs(loc.Y-dmBrazierTile.Y) <= 4 {
		switch stage {
		case dmStagePotion:
			d.play(p, event.NpcID, "dream-mentoring-talking-to-cyrisus-next-to-the-brazier", event.NPC)
		case dmStageDream:
			if d.brazierLit(p) {
				d.play(p, event.NpcID, "cyrisus-courage-re-entering-the-dream-after-leaving", event.NPC)
			} else {
				d.play(p, event.NpcID, "cyrisus-courage-trying-to-re-enter-with-the-brazier-unlit", event.NPC)
			}
		default:
			d.play(p, event.NpcID, "finishing-up-talking-to-cyrisus-after-conquering-his-fears", event.NPC)
		}
		return true
	}
	if stage >= dmStageDefeated {
		d.play(p, event.NpcID, "finishing-up-talking-to-cyrisus-after-conquering-his-fears", event.NPC)
	} else {
		d.play(p, event.NpcID, "dream-mentoring-talking-to-cyrisus-next-to-the-oneiromancer-first", event.NPC)
	}
	return true
}
func (d *dreamMentor) talkJack(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != dmJackNPC {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	if stage < dmStageArmour || stage >= dmStageComplete {
		return false
	}
	event.Handled = true
	switch {
	case !p81Flag(p, dmChestTakenAttr):
		d.play(p, event.NpcID, "gearing-up-talking-to-birds-eye-jack", event.NPC)
	case !p81Has(p, dmChestItem, 1):
		d.play(p, event.NpcID, "gearing-up-getting-a-new-chest-after-losing-it", event.NPC)
	default:
		d.play(p, event.NpcID, "gearing-up-talking-to-birds-eye-jack-2", event.NPC)
	}
	return true
}
func (d *dreamMentor) ownedJack(p *game.Player) *game.NPC {
	if npc := d.jacks[p]; npc != nil {
		return npc
	}
	if d.rt.npcsFunc != nil {
		for _, npc := range d.rt.npcsFunc() {
			if npc != nil && npc.ID == dmJackNPC && npc.Owner() == p {
				return npc
			}
		}
	}
	return nil
}
func (d *dreamMentor) ensureJack(p *game.Player) {
	if d.quest.IsComplete(p) || d.stage(p) < dmStageArmour {
		d.removeOwnedJack(p)
		return
	}
	if existing := d.ownedJack(p); existing != nil {
		if existing.Location() == dmJackTile {
			d.jacks[p] = existing
			return
		}
		d.api.RemoveNpc(existing)
		delete(d.jacks, p)
	}
	if npc := p81SpawnOwner(d.api, dmJackNPC, dmJackTile, p); npc != nil {
		d.jacks[p] = npc
	}
}
func (d *dreamMentor) removeOwnedJack(p *game.Player) {
	if npc := d.ownedJack(p); npc != nil {
		d.api.RemoveNpc(npc)
	}
	delete(d.jacks, p)
}
func (d *dreamMentor) talkOneiromancer(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NpcID != dmOneiromancerNPC {
		return false
	}
	p, stage := event.Player, d.stage(event.Player)
	if stage < dmStageFear || stage >= dmStageComplete {
		return false
	}
	event.Handled = true
	switch stage {
	case dmStageFear:
		d.play(p, event.NpcID, "dream-mentoring", event.NPC)
	case dmStageVial:
		switch {
		case p81Has(p, dmPotionItem, 1):
			d.play(p, event.NpcID, "dream-mentoring-talking-to-the-oneiromancer-after-making-the-potion", event.NPC)
		case d.hasAnyVial(p):
			d.play(p, event.NpcID, "dream-mentoring-talking-to-the-oneiromancer-again", event.NPC)
		default:
			d.play(p, event.NpcID, "dream-mentoring-getting-a-new-dream-vial-if-lost", event.NPC)
		}
	case dmStagePotion:
		d.play(p, event.NpcID, "dream-mentoring-talking-to-the-oneiromancer-after-making-the-potion", event.NPC)
	case dmStageDream:
		d.play(p, event.NpcID, "cyrisus-courage-talking-to-the-oneiromancer-after-entering-the-dream", event.NPC)
	default:
		d.play(p, event.NpcID, "finishing-up-talking-to-the-oneiromancer", event.NPC)
	}
	return true
}

// ---- the dream ----

func (d *dreamMentor) removeStaticInadequacy() {
	if d.staticRemoved || d.rt.npcsFunc == nil {
		return
	}
	for _, npc := range d.rt.npcsFunc() {
		if npc != nil && npc.ID == dmInadequacyNPC && npc.Owner() == nil {
			d.api.RemoveNpc(npc)
			d.staticRemoved = true
		}
	}
}
func (d *dreamMentor) restoreStaticInadequacy() {
	if !d.staticRemoved {
		return
	}
	d.staticRemoved = false
	if npc := d.api.SpawnNpc(dmInadequacyNPC, dmStaticTile, nil); npc != nil {
		if coord := npc.MovementCoordinator(); coord != nil {
			coord.SetRadius(0)
		}
	}
}
func (d *dreamMentor) despawnBosses(p *game.Player) {
	if npc := d.bosses[p]; npc != nil {
		d.api.RemoveNpc(npc)
		delete(d.bosses, p)
	}
}
func (d *dreamMentor) reconcileBosses(p *game.Player) {
	if d.rt.npcsFunc != nil {
		for _, npc := range d.rt.npcsFunc() {
			if npc == nil {
				continue
			}
			isBoss := false
			for _, id := range dmBossOrder {
				if npc.ID == id {
					isBoss = true
				}
			}
			if !isBoss {
				continue
			}
			if owner := npc.Owner(); owner == p || (owner != nil && !owner.IsRegistered()) {
				d.api.RemoveNpc(npc)
			}
		}
	}
	delete(d.bosses, p)
}
func (d *dreamMentor) spawnBoss(p *game.Player, index int) {
	tile := dmBossTiles[0]
	if index >= 0 && index < len(dmBossTiles) {
		tile = dmBossTiles[index]
	}
	if npc := p81SpawnOwner(d.api, dmBossOrder[index], tile, p); npc != nil {
		d.bosses[p] = npc
	}
	p.SetAttribute(dmBossIndexAttr, index)
}
func (d *dreamMentor) enterDream(p *game.Player) {
	stage := d.stage(p)
	if stage != dmStagePotion && stage != dmStageDream {
		return
	}
	d.reconcileBosses(p)
	d.removeStaticInadequacy()
	p81Delete(p, dmPotionItem, 1)
	p81Move(p, dmDreamEntry)
	if stage < dmStageDream {
		d.setStage(p, dmStageDream)
		p81SetFlag(p, dmIntroPendAttr, true)
	}
	p.SetAttribute(dmBossIndexAttr, 0)
	d.spawnBoss(p, 0)
}
func (d *dreamMentor) leaveDream(p *game.Player) {
	d.despawnBosses(p)
	p.SetAttribute(dmBossIndexAttr, 0)
	d.restoreStaticInadequacy()
	p81Move(p, dmDreamExit)
}
func (d *dreamMentor) respawnBossOnLogin(p *game.Player) {
	loc := p.Location()
	if d.stage(p) != dmStageDream || loc.Z != 2 || loc.Y < 5000 {
		d.restoreStaticInadequacy()
		return
	}
	d.reconcileBosses(p)
	index := max(0, min(len(dmBossOrder)-1, p81Attr(p, dmBossIndexAttr)))
	d.spawnBoss(p, index)
}

// ---- dialogue conditions / hooks / choices / actions / lines ----

func (d *dreamMentor) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case "akU__u", "huoan9", "TKFai5":
		return p81Answer(p.Inventory().IsFull())
	case "ZqbSxp":
		return p81Answer(false)
	case "n48ugZ":
		return p81Answer(d.stage(p) == dmStageArmour && !d.gearCorrect(p))
	case "yaQkbS":
		return p81Answer(d.stage(p) == dmStageArmour && d.gearCorrect(p))
	case "S9LK2E":
		return p81Answer(p81Has(p, dmPotionItem, 1))
	case "XoukMz":
		return p81Answer(!p81Has(p, dmPotionItem, 1) && !d.hasAnyVial(p))
	case "YveB34":
		return p81Answer(!p81Has(p, dmPotionItem, 1) && d.hasAnyVial(p))
	}
	return nil
}
func (d *dreamMentor) handleConditionChosen(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if event.StepID == "yaQkbS" && d.stage(p) == dmStageArmour {
		p.SetAttribute(dmArmamentAttr, 100)
		d.setChestItems(p, map[string]int{})
		d.setStage(p, dmStageDressed)
		d.syncVarbits(p)
	}
}
func (d *dreamMentor) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event.Player == nil || event.Hook != dmStartHook || event.NPCID != dmFallenManNPC {
		return
	}
	p := event.Player
	if d.stage(p) != 0 {
		return
	}
	if !d.meetsRequirements(p) {
		p.SendMessage("You must have completed Lunar Diplomacy and Eadgar's Ruse and have a combat level of 85 or higher to help this man.")
		return
	}
	d.setStage(p, dmStageStarted)
}
func (d *dreamMentor) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	if p81Flag(p, dmConvoAttr) {
		p81SetFlag(p, dmConvoAttr, false)
		d.setSpirit(p, min(100, d.spirit(p)+10))
	}
	switch {
	case event.Option == "Yes, let's go!":
		d.enterDream(p)
	case event.Option == "Leave" && d.stage(p) == dmStageDream:
		d.leaveDream(p)
	case event.Option == "Cyrisus." && event.NPCID == dmOneiromancerNPC &&
		d.stage(p) == dmStageFear:
		p.SetAttribute(dmArmourStyleAttr, d.armourStyle(p))
		d.setStage(p, dmStageVial)
		d.syncVarbits(p)
	}
}
func (d *dreamMentor) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.StepID == "VXda0S":
		event.Handled = true
		if p81Flag(p, dmIntroPendAttr) {
			p81SetFlag(p, dmIntroPendAttr, false)
			event.Steps = d.variantSteps("cyrisus-courage")
		}
	case event.StepID == "ySo6Z3":
		event.Handled, event.End = true, true
		if !d.quest.IsComplete(p) {
			d.quest.Complete(p, CompleteOptions{})
		}
	case dmRandomConvos[event.StepID]:
		event.Handled = true
		if menu := d.randomSpiritMenu(); len(menu) > 0 {
			p81SetFlag(p, dmConvoAttr, true)
			event.Steps = menu
		}
	case event.StepID == "g_2AMh":
		event.Handled = true
		if d.stage(p) < dmStageArmour {
			if menu := d.randomSpiritMenu(); len(menu) > 0 {
				p81SetFlag(p, dmConvoAttr, true)
				event.Steps = menu
			}
		}
	}
}
func (d *dreamMentor) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event.Player == nil {
		return
	}
	p, text := event.Player, event.Text
	switch {
	case event.NPCID == dmJackNPC &&
		(strings.HasPrefix(text, "I suppose you had better take this chest") ||
			strings.HasPrefix(text, "Well, I don't suppose it would be a problem to give you another")):
		d.giveChest(p)
	case event.NPCID == dmOneiromancerNPC &&
		(strings.HasPrefix(text, "Simple. I shall give you a vial") ||
			strings.HasPrefix(text, "Now that wasn't difficult, was it?")):
		d.giveDreamVial(p)
	case dmCaveNPCs[event.NPCID] && strings.HasPrefix(text, "Excellent! Please, you go on ahead"):
		p81SetFlag(p, dmFearToldAttr, true)
		d.setStage(p, dmStageFear)
		d.syncVarbits(p)
	case dmOutsideNPCs[event.NPCID] && strings.HasPrefix(text, "See you there!"):
		p81Move(p, dmDreamExit)
		p.SetAttribute(dmBossIndexAttr, len(dmBossOrder))
		d.restoreStaticInadequacy()
	}
}
func (d *dreamMentor) giveChest(p *game.Player) {
	if p81Has(p, dmChestItem, 1) {
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You do not have enough space for the chest.")
		return
	}
	p81Give(p, dmChestItem, 1)
	p81SetFlag(p, dmChestTakenAttr, true)
	p81SetFlag(p, dmBankerIntroAttr, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(3624, 1)
	}
}
func (d *dreamMentor) giveDreamVial(p *game.Player) {
	if p81Has(p, dmPotionItem, 1) || d.hasAnyVial(p) {
		return
	}
	if p.Inventory().IsFull() {
		p.SendMessage("You do not have enough space for the vial.")
		return
	}
	p81Give(p, dmVialEmptyItem, 1)
}

// ---- items ----

func (d *dreamMentor) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || !dmCaveNPCs[event.NpcID] {
		return
	}
	if stage := d.stage(event.Player); stage < dmStageStarted || stage >= dmStageArmour {
		return
	}
	event.Handled = true
	d.feedFallenMan(event.Player, event.NpcID, event.ItemID, event.Target)
}
func (d *dreamMentor) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	pair := func(x, y int) bool { return (a == x && b == y) || (a == y && b == x) }
	// Chest armour storage.
	if a == dmChestItem || b == dmChestItem {
		itemID := a
		if itemID == dmChestItem {
			itemID = b
		}
		event.Handled = true
		slot := ""
		for _, set := range dmArmourSets {
			for name, id := range set {
				if id == itemID {
					slot = name
				}
			}
		}
		if slot == "" {
			p.SendMessage("Cyrisus isn't going to want to wear that!")
			return
		}
		stored := d.chestItems(p)
		stored[slot] = itemID
		d.setChestItems(p, stored)
		p81Delete(p, itemID, 1)
		name := p.ItemName(itemID)
		if name == "" {
			name = "item"
		}
		p.SendMessage("You put the " + name + " in the chest.")
		return
	}
	switch {
	case pair(dmGoutweedItem, dmVialWaterItem):
		event.Handled = true
		if !p81Has(p, dmGoutweedItem, 1) || !p81Has(p, dmVialWaterItem, 1) {
			return
		}
		p81Delete(p, dmGoutweedItem, 1)
		p81Delete(p, dmVialWaterItem, 1)
		p81Give(p, dmVialHerbItem, 1)
		p.SendMessage("You add the goutweed to the dream vial.")
	case pair(dmGroundAstral, dmVialHerbItem):
		event.Handled = true
		if !p81Has(p, dmGroundAstral, 1) || !p81Has(p, dmVialHerbItem, 1) {
			return
		}
		p81Delete(p, dmGroundAstral, 1)
		p81Delete(p, dmVialHerbItem, 1)
		p81Give(p, dmPotionItem, 1)
		p.SendMessage("You add the ground astral rune to the dream vial. The potion is ready.")
		if d.stage(p) == dmStageVial {
			d.setStage(p, dmStagePotion)
			d.syncVarbits(p)
		}
	case pair(dmHammerItem, dmAstralRuneItem):
		event.Handled = true
		if !p81Has(p, dmAstralRuneItem, 1) {
			return
		}
		inv := p.Inventory()
		if inv.GetAddableAmount(game.NewItem(dmAstralShards, 1)) < 1 &&
			inv.GetAmount(dmAstralRuneItem) > 1 {
			inv.Full()
			return
		}
		p81Delete(p, dmAstralRuneItem, 1)
		p81Give(p, dmAstralShards, 1)
		p.SendMessage("You hammer the astral rune into shards.")
	case pair(dmPestleItem, dmAstralShards):
		event.Handled = true
		if !p81Has(p, dmAstralShards, 1) {
			return
		}
		p81Delete(p, dmAstralShards, 1)
		p81Give(p, dmGroundAstral, 1)
		p.SendMessage("You grind the astral rune shards into dust.")
	}
}
func (d *dreamMentor) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	objectID := event.ObjectID
	if def := d.api.ObjectDefinition(objectID, p); def != nil {
		objectID = def.ID()
	}
	if event.ItemID == dmVialEmptyItem && dmSinkObjs[objectID] {
		event.Handled = true
		if !p81Has(p, dmVialEmptyItem, 1) {
			return
		}
		p81Delete(p, dmVialEmptyItem, 1)
		p81Give(p, dmVialWaterItem, 1)
		p.SendMessage("You fill the dream vial with water.")
		return
	}
	if event.ItemID != dmTinderboxItem || d.stage(p) < dmStageVial {
		return
	}
	if objectID == dmBrazierLitObj {
		event.Handled = true
		p.SendMessage("The brazier is already lit.")
		return
	}
	if objectID != dmBrazierUnlitObj {
		return
	}
	event.Handled = true
	p81SetFlag(p, dmBrazierAttr, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(2430, 1)
	}
	p.SendMessage("You light the ceremonial brazier.")
}
func (d *dreamMentor) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p, option := event.Player, strings.ToLower(event.Option)
	switch {
	case event.ItemID == dmChestItem && option == "look-in":
		event.Handled = true
		stored := d.chestItems(p)
		if len(stored) == 0 {
			d.play(p, dmFallenManNPC, "gearing-up-looking-in-the-chest-while-it-s-empty", nil)
			return
		}
		var names []string
		for _, itemID := range stored {
			name := p.ItemName(itemID)
			if name == "" {
				name = "something"
			}
			names = append(names, name)
		}
		sort.Strings(names)
		p.SendMessage("The chest contains: " + strings.Join(names, ", ") + ".")
	case event.ItemID == dmDreamyLampItem && option == "rub":
		event.Handled = true
		slot := event.Slot
		d.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
			Player: p,
			Skills: []int{game.SkillStrength, game.SkillRanged, game.SkillMagic,
				game.SkillHitpoints, game.SkillDefence},
			Title: "Choose the stat you wish to be advanced!",
			OnConfirm: func(skill int, name string) *string {
				if p.Inventory().Get(slot).ID() != dmDreamyLampItem {
					return nil
				}
				skills := p.Skills()
				before := skills.Experience(skill)
				skills.AddExperienceWithMultipliers(skill, 15000, true)
				if skills.Experience(skill) == before {
					p.SendMessage("You cannot gain experience in that skill right now.")
					return nil
				}
				p.Inventory().DeleteAtSlot(slot, 1, true)
				text := "Your wish has been granted! You have been awarded 15,000 " + name + " experience!"
				return &text
			},
		})
	}
}

// ---- objects / deaths / login ----

func (d *dreamMentor) handleObjectInteraction(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.ObjectID != dmOurLivesObj {
		return false
	}
	if d.stage(event.Player) != dmStageDream {
		return false
	}
	event.Handled = true
	d.play(event.Player, d.cyrisusNpcID(event.Player),
		"cyrisus-courage-leaving-the-dream", nil)
	return true
}
func (d *dreamMentor) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	index := -1
	for i, id := range dmBossOrder {
		if event.NpcID == id {
			index = i
		}
	}
	if index < 0 {
		return
	}
	p := event.Killer
	if tracked := d.bosses[p]; tracked != nil && event.NPC != nil && tracked != event.NPC {
		return
	}
	delete(d.bosses, p)
	if d.stage(p) != dmStageDream {
		return
	}
	if index < len(dmBossOrder)-1 {
		d.spawnBoss(p, index+1)
		return
	}
	d.setStage(p, dmStageDefeated)
	d.syncVarbits(p)
	d.play(p, d.cyrisusNpcID(p), "cyrisus-courage-defeating-the-illusive", nil)
}
func (d *dreamMentor) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	d.rt.refreshQuestList(p, false)
	d.syncVarbits(p)
	d.respawnBossOnLogin(p)
	d.ensureJack(p)
}
func (d *dreamMentor) handleStageChanged(payload any) {
	event, ok := payload.(*game.QuestStageChangedEvent)
	if !ok || event.Player == nil || event.Key != "dream_mentor" {
		return
	}
	if event.Stage == 0 {
		d.resetQuestState(event.Player)
		return
	}
	d.syncVarbits(event.Player)
	d.ensureJack(event.Player)
}
func (d *dreamMentor) resetQuestState(p *game.Player) {
	for _, attr := range dmAllAttrs {
		p.SetAttribute(attr, nil)
	}
	d.despawnBosses(p)
	d.removeOwnedJack(p)
	d.restoreStaticInadequacy()
	d.syncVarbits(p)
}

func registerDreamMentor(rt *runtime, api *plugins.Api) *dreamMentor {
	d := &dreamMentor{
		rt: rt, api: api,
		bosses: map[*game.Player]*game.NPC{},
		jacks:  map[*game.Player]*game.NPC{},
		random: func(n int) int { return rand.IntN(n) },
	}
	d.quest = rt.registerQuest(api, QuestDef{
		Key: "dream_mentor", Name: dmPage, VarpID: dmVarp, HasVarp: true,
		VarbitID: dmVarbit, HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			switch {
			case stage >= dmStageComplete:
				return 28
			case stage >= dmStageDefeated:
				return 26
			case stage >= dmStagePotion:
				return 24
			case stage == dmStageStarted:
				return 4
			}
			return stage
		},
		StartedValue: intPtr(dmStageStarted), CompletionValue: intPtr(dmStageComplete),
		QuestPoints: 2,
		XPRewards: []XPReward{
			{SkillID: game.SkillHitpoints, Amount: 15000, Label: "Hitpoints"},
			{SkillID: game.SkillMagic, Amount: 10000, Label: "Magic"},
		},
		RewardItemID: intPtr(dmDreamyLampItem), RewardItemLabel: "Dreamy lamp",
		OtherRewards: []string{
			"Access to the Lunar spells Monster Examine, Humidify, Hunter Kit, Stat Spy, Dream, Plank Make and Spellbook Swap",
			"'Birds-Eye' Jack lets you use the Lunar Isle bank without a Seal of Passage",
		},
		BuildJournal: d.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillHitpoints, 15000)
			p.Skills().AddExperiences(game.SkillMagic, 10000)
			d.removeOwnedJack(p)
		},
	})
	for _, attr := range dmAllAttrs {
		api.PersistAttribute(attr)
	}
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
			return d.talkCaveNpc(event) || d.talkCyrisus(event) ||
				d.talkOneiromancer(event) || d.talkJack(event)
		},
	})
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", d.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", d.handleChoice)
	api.OnCustomEvent("npc-dialogue:action", d.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", d.handleConditionChosen)
	api.OnCustomEvent("npc-dialogue:line", d.handleLine)
	noted := false
	api.OnItemOnNpc(d.handleItemOnNpc, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnItem(d.handleItemOnItem, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemOnObject(d.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemAction(d.handleItemAction)
	api.OnObjectInteraction(func(event *plugins.ObjectInteractionEvent) {
		d.handleObjectInteraction(event)
	})
	api.OnNpcDeath(d.handleNpcDeath)
	api.OnPlayerLogin(d.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
		if p := bootstrapPlayer(payload); p != nil {
			d.syncVarbits(p)
			d.ensureJack(p)
		}
	})
	api.OnCustomEvent("quest:stage-changed", d.handleStageChanged)
	return d
}
