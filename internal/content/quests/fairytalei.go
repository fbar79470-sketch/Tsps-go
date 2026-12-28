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

// Fairytale I - Growing Pains (members), ported from
// FairytaleIGrowingPains.Quest.js (1,199 lines).
//
// The words come from the "Fairytale I - Growing Pains"
// transcript page; the shared "Gatekeeper" and "Fairy Nuff"
// pages supply the refusal at the shady-grove gap and Nuff's
// post-quest line (both indexed to the same NPCs).
//
// Stages (varp 671 "fairytale_multi", varbit 1803
// "fairy_farmers_quest" bits 0-6). The cache's NPC and loc
// transforms only resolve at multiples of 10, so every stage
// is one: 0 not started, 10 Martin asked me to talk to five
// gardeners, 20 five gardeners reported (Martin sends me to a
// fairy), 30 the Fairy Godfather sent me to Fairy Nuff, 40
// Fairy Nuff gave me the symptoms list, 50 Zandar Horfyre
// diagnosed the Queen, 60 Malignius Mortifer taught me the
// recipe, 70 the Nature Spirit enchanted my secateurs, 80 the
// Tanglefoot is dead and I have the Queen's secateurs, 90
// complete. These are the cache's own progress values: its
// quest DB row completes at 90. Older saves used 30..80 for
// the stages after the Godfather conversation, so migrateStage
// moves them to 40..90 once; 0..20 are unchanged.
//
// Varbits sharing varp 671: 1804-1806 hold the three
// randomised nature items (positions 1-31 in the wiki's
// ordered table); 1807 hides the throne Queen and shows her
// bed in Nuff's room (spawned 5849 -> 1161, loc 12002 ->
// 12090); 1808 shows the Fairy Godfather and his henchmen
// (spawned 5850-5852 transform to 5837-5839); 1803 itself
// turns the grove gatekeeper 6534 into 5855 and the gap/wall
// locs 11999-12001.
//
// Requirements: Lost City and Nature Spirit (the start hook
// refuses otherwise).
//
// Rewards: 2 Quest Points, the magic secateurs (already made
// during the quest; scroll icon only), 3,500 Farming / 2,000
// Attack / 1,000 Magic XP. The fairy rings are the Fairytale
// II reward, not this quest's.
//
// Gaps/approximations (upstream's own, kept, plus one Go
// limit named last):
//   - Zandar's page has only the diagnosis variant. His own
//     transcript record is empty, so the selector must never
//     return null (the shared page would leak Martin's start
//     conversation); a post-diagnosis re-talk replays the
//     no-list branch.
//   - Fairy Nuff has no "I still have the list" variant;
//     talking to her while holding it falls back to her
//     standard-page dialogue.
//   - The lair's tunnel loops south of the entrance before
//     doubling back north, so the Tanglefoot waits at the north
//     end (2375,4385, the tile inferred from Quest Helper's
//     kill step, among the baby tanglefootii). The cache
//     clipping is open there and the tunnel is connected from
//     the real entrance. It is spawned per player, as it is
//     absent from npc-spawns.json. Only magic secateurs damage
//     it; the wiki's ring-of-recoil exception is not modelled,
//     and normal secateurs have no Wield option, so enchanting
//     consumes them from the inventory. Combat pursuit is
//     leashed to the walled north chamber: the cache map closes
//     it at x2383 with one doorway, and leaving that chamber
//     drops the fight (a boss ever carried outside is put back
//     at its spawn).
//   - The blessing scene uses the cache's own sequence names
//     (human_fairy_kneel_and_offer,
//     human_fairy_take_and_hold_up) and the fairy_flower_enchant
//     spotanim. No rsprox recording contains those ids, so the
//     order and timing come from the Wiki's own 58-frame
//     animation capture; the cache sequences carry no frame
//     sounds and no recording supplies a separate synth, so the
//     scene is silent rather than guessing a sound id.
//   - The wiki prose is authored for the two dig and damage
//     messages, which no transcript page carries. The grave has
//     no click action: the capture-confirmed native route is
//     the spade's inventory Dig option (capture 3209), which
//     plays human_dig_long for four ticks before the skull
//     appears. The existing spade-on-grave handler is retained;
//     that route was not captured.
//   - Go limit: upstream wraps quest.isComplete so a legacy
//     stage-80 save (pre-migration) already reads complete and
//     cannot be rewarded twice by league/quest-pack completion
//     running before login. Go's Quest handle has no such
//     override seam, so migration at login/bootstrap is the
//     only guard; a completion forced before either runs on an
//     unmigrated stage-80 save could pay out again.

const (
	ft1Page           = "Fairytale I - Growing Pains"
	ft1GatekeeperPage = "Gatekeeper"
	ft1StartHook      = "quest:fairytale-i-growing-pains:start"

	ft1MartinNPC      = 5832
	ft1ZandarNPC      = 5841
	ft1MaligniusNPC   = 1783
	ft1GatekeeperNPC  = 5855 // the grove guard (6534 transformed)
	ft1TanglefootNPC  = 5848
	ft1StageStarted   = 10
	ft1StageGardeners = 20
	ft1StageGodfather = 30
	ft1StageList      = 40
	ft1StageDiagnosed = 50
	ft1StageRecipe    = 60
	ft1StageMagicSec  = 70
	ft1StageTangle    = 80
	ft1StageComplete  = 90

	ft1StageSchemaAttr = "quest.fairytale-i-growing-pains:stage-schema"
	ft1StageSchema     = 1
	ft1Varp            = 671
	ft1VarbitQuest     = 1803 // "fairy_farmers_quest", bits 0-6
	ft1VarbitNature1   = 1804 // bits 7-11
	ft1VarbitNature2   = 1805 // bits 12-16
	ft1VarbitNature3   = 1806 // bits 17-21
	ft1VarbitQueen     = 1807 // 1 = Queen in Nuff's room, not on the throne
	ft1VarbitGodfather = 1808 // 1 = Godfather and henchmen visible

	ft1GardenersAttr = "quest.fairytale-i-growing-pains:gardeners"
	ft1MaligniusAttr = "quest.fairytale-i-growing-pains:malignius-asked"
	ft1NatureAttr    = "quest.fairytale-i-growing-pains:nature-items"

	ft1Secateurs      = 5329
	ft1MagicSecateurs = 7409
	ft1QueensSec      = 7410
	ft1SymptomsList   = 7411
	ft1DraynorSkull   = 7408
	ft1Ghostspeak     = 552
	ft1Spade          = 952

	ft1GraveObj   = 12125 // at 3106,3384
	ft1DigSeq     = 831   // human_dig_long
	ft1DigTicks   = 4
	ft1DigSound   = 1470
	ft1DigDelay   = 25
	ft1DigLoops   = 3
	ft1BlessTicks = 12 // sequence length 360 client cycles
	ft1BlessStart = 2  // the effect appears about 1.2s into the kneel

	ft1ZandarListCond  = "p_F3FX"
	ft1MaligniusSkull  = "k3Tam3"
	ft1MaligniusNo     = "9eMl-y"
	ft1NatureHasCond   = "vEqy6a"
	ft1NatureNoCond    = "bOMXdk"
	ft1LostSecCond     = "jC0-xh"
	ft1EnchantAction   = "JQyqMZ"
	ft1GroveEnter      = "EwGK2L"
	ft1GroveReenter    = "HxBLkD"
	ft1ReceiveSec      = "pZt1sS"
	ft1CompleteAction  = "Z_ZWiI"
	ft1GardenerQuest   = "Are you a member of the Group of Advanced Gardeners?"
	ft1GardenerReport  = "fairytale-i-growing-pains:gardener-reported"
	ft1GatekeeperRef   = "gatekeeper-near-the-entrance-to-the-tanglefoot-s-lair-attempting-to-enter-the-shady-grove-without-magic-secateurs"
	ft1GatekeeperAfter = "gatekeeper-near-the-entrance-to-the-tanglefoot-s-lair-after-fairytale-i"
	ft1ZandarVariant   = "at-the-dark-wizard-s-tower-talking-to-zandar-horfyre"
	ft1BlessingVariant = "in-the-nature-grotto-talking-to-the-nature-spirit"
	// 12004 is the static gap at 2397,4379; 11999 is the placed
	// loc at 2399,4379 whose varbit-1803 transform is 12041 "A
	// gap through the wall". Object click events carry the
	// placed id.
	ft1GroveWallObj = 11999
	ft1GroveGapObj  = 12004
)

var (
	ft1NuffIDs      = map[int]bool{1841: true, 5836: true}
	ft1GodfatherIDs = map[int]bool{1840: true, 5837: true}
	ft1NatureIDs    = map[int]bool{944: true, 943: true}
	ft1LegacyStages = map[int]int{30: 40, 40: 50, 50: 60, 60: 70, 70: 80, 80: 90}
	ft1GraveTile    = game.Location{X: 3106, Y: 3384, Z: 0}
	ft1GroveEntry   = game.Location{X: 2394, Y: 4379, Z: 0}
	ft1GroveExit    = game.Location{X: 2400, Y: 4379, Z: 0}
	ft1TangleSpawn  = game.Location{X: 2375, Y: 4385, Z: 0}
	ft1GroveZone    = plugins.Zone{MinX: 2368, MaxX: 2398, MinY: 4354, MaxY: 4399, Levels: []int{0}}
	ft1TangleRoom   = [4]int{2368, 2382, 4377, 4399}
	ft1NuffHandover = []string{
		"I believe he now resides in the Dark Wizard's tower near Falador,",
		"Well not to worry, I have a copy of it here.",
	}
	ft1GardenerSpeaker = regexp.MustCompile(`^\[Gardener(?: #\d+)?\]$`)
	ft1NatureItemRe    = regexp.MustCompile(`(?i)\[item\s*([123])\]`)
	// Group of Advanced Gardeners members that predate Old
	// School RuneScape.
	ft1GardenerIDs = map[int]bool{
		2663: true, 2664: true, 2665: true, 2666: true, 2667: true,
		2669: true, 2670: true, 2671: true, 2672: true, 2673: true,
		2674: true, 2675: true, 2676: true, 2677: true, 2678: true,
		2679: true, 2680: true, 2681: true, 2682: true, 2683: true,
		2684: true, 2685: true, 2686: true, 2687: true, 2689: true,
		3275: true, 3276: true, 3651: true, 5512: true, 11957: true,
	}
	// Farmers added after the OSRS launch: the invalid-gardener
	// answer.
	ft1InvalidGardenerIDs = map[int]bool{
		310: true, 2688: true, 6814: true, 6921: true,
	}
)

// The wiki's ordered nature-item list; a run of three
// consecutive positions.
var ft1NatureItems = []struct {
	id   int
	name string
}{
	{239, "white berries"},
	{2974, "a mort myre pear"},
	{2972, "a mort myre stem"},
	{2970, "a mort myre fungus"},
	{1462, "a nature talisman"},
	{261, "clean avantoe"},
	{259, "clean irit leaf"},
	{243, "a blue dragon scale"},
	{6319, "a proboscis"},
	{247, "jangerberries"},
	{3138, "a potato cactus"},
	{1633, "a crushed gem"},
	{3000, "clean snapdragon"},
	{6034, "supercompost"},
	{1532, "clean volencia moss"},
	{534, "babydragon bones"},
	{1617, "an uncut diamond"},
	{5001, "a raw cave eel"},
	{403, "edible seaweed"},
	{407, "an unopened oyster"},
	{973, "charcoal"},
	{25, "a red vine worm"},
	{3367, "a fat snail"},
	{223, "red spiders' eggs"},
	{3379, "a raw slimy eel"},
	{1987, "grapes"},
	{1619, "an uncut ruby"},
	{3125, "jogre bones"},
	{2162, "a king worm"},
	{231, "snape grass"},
	{2120, "a lime"},
}

type ft1Blessing struct {
	player  *game.Player
	npc     *game.NPC
	npcID   int
	start   game.Location
	ticks   int
	started bool
}

type ft1DigTask struct {
	f       *fairytaleI
	player  *game.Player
	left    int
	running bool
}

type fairytaleI struct {
	rt         *runtime
	api        *plugins.Api
	quest      *Quest
	tanglefoot map[*game.Player]*game.NPC
	digs       map[*game.Player]*ft1DigTask
	blessings  map[*game.Player]*ft1Blessing
}

// The magic secateurs are a weapon: a pair in the weapon slot
// is still the player's pair.
func ft1HasMagicSecateurs(p *game.Player) bool {
	return p81Has(p, ft1MagicSecateurs, 1) ||
		(p.Equipment() != nil &&
			p.Equipment().ItemAt(game.WeaponSlot).ID() == ft1MagicSecateurs)
}

func (f *fairytaleI) advance(p *game.Player, value int) {
	if f.quest.GetStage(p) < value && !f.quest.IsComplete(p) {
		f.quest.SetStage(p, value)
	}
}

// migrateStage moves saves written before the Godfather stage
// existed onto the cache's values.
func (f *fairytaleI) migrateStage(p *game.Player) {
	if p81Attr(p, ft1StageSchemaAttr) >= ft1StageSchema {
		return
	}
	migrated, ok := ft1LegacyStages[f.quest.GetStage(p)]
	p.SetAttribute(ft1StageSchemaAttr, ft1StageSchema)
	if ok {
		f.quest.SetStage(p, migrated)
	}
}

func ft1ActionOf(event *plugins.NpcInteractionEvent) string {
	if event.ClickType < 1 || event.ClickType > len(event.Actions) {
		return ""
	}
	return strings.ToLower(event.Actions[event.ClickType-1])
}

func ft1AskedGardeners(p *game.Player) []int {
	raw, _ := p.GetAttribute(ft1GardenersAttr).(string)
	asked := []int{}
	for _, part := range strings.Split(raw, ",") {
		if id, err := strconv.Atoi(part); err == nil && id > 0 {
			asked = append(asked, id)
		}
	}
	return asked
}

func ft1WearingGhostspeak(p *game.Player) bool {
	return p.Equipment() != nil &&
		p.Equipment().ItemAt(game.AmuletSlot).ID() == ft1Ghostspeak
}

func ft1NaturePositions(p *game.Player) []int {
	raw, _ := p.GetAttribute(ft1NatureAttr).(string)
	positions := []int{}
	for _, part := range strings.Split(raw, ",") {
		if pos, err := strconv.Atoi(part); err == nil &&
			pos >= 1 && pos <= len(ft1NatureItems) {
			positions = append(positions, pos)
		}
	}
	return positions
}

func ft1RequiredNatureItems(p *game.Player) []struct {
	id   int
	name string
} {
	positions := ft1NaturePositions(p)
	items := make([]struct {
		id   int
		name string
	}, 0, len(positions))
	for _, pos := range positions {
		items = append(items, ft1NatureItems[pos-1])
	}
	return items
}

func ft1HasEnchantingItems(p *game.Player) bool {
	items := ft1RequiredNatureItems(p)
	if len(items) != 3 || !p81Has(p, ft1Secateurs, 1) {
		return false
	}
	for _, item := range items {
		if !p81Has(p, item.id, 1) {
			return false
		}
	}
	return true
}

func ft1GiveSymptomsList(p *game.Player) bool {
	if !p81Has(p, ft1SymptomsList, 1) {
		p81Give(p, ft1SymptomsList, 1)
	}
	return p81Has(p, ft1SymptomsList, 1)
}

func (f *fairytaleI) rollNatureItems(p *game.Player) {
	first := 1 + p81RandInt(len(ft1NatureItems)-2)
	positions := []int{first, first + 1, first + 2}
	parts := make([]string, 3)
	for i, pos := range positions {
		parts[i] = strconv.Itoa(pos)
	}
	p.SetAttribute(ft1NatureAttr, strings.Join(parts, ","))
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(ft1VarbitNature1, positions[0])
		sender.SendVarbit(ft1VarbitNature2, positions[1])
		sender.SendVarbit(ft1VarbitNature3, positions[2])
	}
}

func (f *fairytaleI) sendProgressVarbits(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	started := 0
	if f.quest.GetStage(p) >= ft1StageStarted {
		started = 1
	}
	sender.SendVarbit(ft1VarbitQueen, started)
	sender.SendVarbit(ft1VarbitGodfather, started)
	positions := ft1NaturePositions(p)
	for i, varbit := range []int{ft1VarbitNature1, ft1VarbitNature2, ft1VarbitNature3} {
		value := 0
		if i < len(positions) {
			value = positions[i]
		}
		sender.SendVarbit(varbit, value)
	}
}

func ft1InsideGrove(p *game.Player) bool {
	loc := p.Location()
	return loc.Z == 0 && loc.X >= ft1GroveZone.MinX && loc.X <= ft1GroveZone.MaxX &&
		loc.Y >= ft1GroveZone.MinY && loc.Y <= ft1GroveZone.MaxY
}

func ft1InsideTangleRoom(loc game.Location) bool {
	return loc.Z == 0 && loc.X >= ft1TangleRoom[0] && loc.X <= ft1TangleRoom[1] &&
		loc.Y >= ft1TangleRoom[2] && loc.Y <= ft1TangleRoom[3]
}

// The Tanglefoot is an instance boss: it may chase anywhere
// inside its walled chamber, but a player who leaves the
// chamber ends the pursuit. Moving the boss back to its spawn
// is the instance reset if a step ever carries it out.
func (f *fairytaleI) leashTanglefoot(p *game.Player, npc *game.NPC) {
	home := npc.Spawn
	f.rt.p81Every(npc, func() bool {
		if f.tanglefoot[p] != npc || !npc.IsRegistered() {
			return false
		}
		playerInside := ft1InsideTangleRoom(p.Location())
		npcInside := ft1InsideTangleRoom(npc.Location())
		if playerInside && npcInside {
			return true
		}
		npc.GetCombat().Reset()
		npc.MovementQueue().Reset(true)
		if !npcInside {
			npc.SetLocation(home)
		}
		return true
	})
}

// The Tanglefoot exists only while the player on stage 70 is
// in its tunnel.
func (f *fairytaleI) ensureTanglefoot(p *game.Player) {
	if f.quest.GetStage(p) != ft1StageMagicSec {
		return
	}
	if existing := f.tanglefoot[p]; existing != nil && existing.IsRegistered() {
		return
	}
	npc := p81SpawnOwner(f.api, ft1TanglefootNPC, ft1TangleSpawn, p)
	if npc == nil {
		return
	}
	// The chamber task replaces the default spawn-radius leash.
	// Without this flag the generic seven-tile aggression range
	// would stop the fight in the middle of the chamber; with
	// it, the room boundary is the only leash.
	game.SetCombatFlag(&npc.Mobile, game.CombatFlagNoRetreat, true)
	f.tanglefoot[p] = npc
	f.leashTanglefoot(p, npc)
}

func (f *fairytaleI) removeTanglefoot(p *game.Player) {
	if npc := f.tanglefoot[p]; npc != nil {
		f.rt.p81Cancel(npc)
		npc.GetCombat().Reset()
		npc.MovementQueue().Reset(true)
		f.api.RemoveNpc(npc)
	}
	delete(f.tanglefoot, p)
}

// ---- transcript selection ----

func (f *fairytaleI) martinVariant(p *game.Player, stage int) string {
	if stage >= ft1StageGardeners {
		return ""
	}
	if stage < ft1StageStarted {
		return "starting-the-quest"
	}
	asked := ft1AskedGardeners(p)
	switch {
	case len(asked) >= 5:
		f.advance(p, ft1StageGardeners)
		return "talking-to-the-gardeners-returning-to-martin"
	case len(asked) > 0:
		return "talking-to-the-gardeners-gardener-" + itoa(len(asked)) + "-reporting-to-martin"
	}
	return "starting-the-quest-talking-to-martin-again"
}

func (f *fairytaleI) nuffVariant(p *game.Player, stage int) string {
	switch {
	case stage >= ft1StageTangle && stage < ft1StageComplete:
		return "after-defeating-the-tanglefoot-returning-to-fairy-nuff-first"
	case stage >= ft1StageDiagnosed:
		return "after-fairytale-part-1"
	case stage >= ft1StageList:
		if p81Has(p, ft1SymptomsList, 1) {
			return ""
		}
		return "entering-zanaris-talking-to-fairy-nuff-again"
	case stage >= ft1StageGardeners:
		return "entering-zanaris-talking-to-fairy-nuff"
	}
	return ""
}

func ft1GodfatherVariant(stage int) string {
	switch {
	case stage >= ft1StageComplete:
		return ""
	case stage >= ft1StageTangle:
		return "after-defeating-the-tanglefoot-returning-to-the-fairy-godfather"
	case stage >= ft1StageDiagnosed:
		return "entering-zanaris-trying-to-talk-to-the-fairy-godfather-again"
	case stage >= ft1StageStarted:
		return "entering-zanaris-talking-to-the-fairy-godfather"
	}
	return ""
}

func (f *fairytaleI) maligniusVariant(p *game.Player, stage int) string {
	switch {
	case stage < ft1StageDiagnosed:
		return ""
	case stage >= ft1StageRecipe:
		return "talking-to-malignius-mortifer-talking-to-malignius-again-after-learning-how-to-kill-the-tanglefoot"
	case p81Has(p, ft1DraynorSkull, 1):
		return "talking-to-malignius-mortifer"
	case p81Attr(p, ft1MaligniusAttr) > 0:
		return "talking-to-malignius-mortifer-talking-to-malignius-again-before-getting-the-skull"
	}
	return "talking-to-malignius-mortifer"
}

func (f *fairytaleI) natureSpiritVariant(p *game.Player, stage int) string {
	switch {
	case stage >= ft1StageRecipe && stage < ft1StageMagicSec:
		if !ft1WearingGhostspeak(p) {
			return "in-the-nature-grotto-without-a-ghostspeak-amulet"
		}
		return "in-the-nature-grotto-talking-to-the-nature-spirit"
	case stage >= ft1StageMagicSec && stage < ft1StageComplete &&
		!ft1HasMagicSecateurs(p):
		return "in-the-nature-grotto-talking-to-the-nature-spirit-after-losing-the-secateurs"
	}
	return ""
}

func ft1GatekeeperVariant(stage int) string {
	switch {
	case stage >= ft1StageTangle:
		return ft1GatekeeperAfter
	case stage >= ft1StageStarted:
		return "shady-grove"
	}
	return ""
}

func (f *fairytaleI) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	stage := f.quest.GetStage(ctx.Player)
	var variant string
	switch {
	case ctx.NpcID == ft1MartinNPC:
		variant = f.martinVariant(ctx.Player, stage)
	case ft1NuffIDs[ctx.NpcID]:
		variant = f.nuffVariant(ctx.Player, stage)
	case ft1GodfatherIDs[ctx.NpcID]:
		variant = ft1GodfatherVariant(stage)
	case ctx.NpcID == ft1ZandarNPC:
		variant = ft1ZandarVariant
	case ctx.NpcID == ft1MaligniusNPC:
		variant = f.maligniusVariant(ctx.Player, stage)
	case ft1NatureIDs[ctx.NpcID]:
		variant = f.natureSpiritVariant(ctx.Player, stage)
	case ctx.NpcID == ft1GatekeeperNPC:
		variant = ft1GatekeeperVariant(stage)
	}
	if variant == "" {
		return nil
	}
	return p81Variant(ft1Page, variant)
}

// ---- prose conditions ----

func (f *fairytaleI) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	switch {
	case event.NpcID == ft1MartinNPC:
		// The start conversation branches on pickpocketing
		// Martin; only the no-pickpocket and Farming-trained
		// answers are modelled.
		switch event.StepID {
		case "nWr7FB":
			return p81Answer(false)
		case "7kb35l":
			return p81Answer(true)
		case "O3O0GH":
			return p81Answer(p.Skills().MaxLevel(game.SkillFarming) <= 1)
		case "qeSx96":
			return p81Answer(p.Skills().MaxLevel(game.SkillFarming) > 1)
		}
	case event.NpcID == ft1ZandarNPC:
		switch event.StepID {
		case ft1ZandarListCond:
			return p81Answer(p81Has(p, ft1SymptomsList, 1))
		case "g4MTNC":
			return p81Answer(!p81Has(p, ft1SymptomsList, 1))
		}
	case event.NpcID == ft1MaligniusNPC:
		switch event.StepID {
		case ft1MaligniusSkull:
			return p81Answer(p81Has(p, ft1DraynorSkull, 1))
		case ft1MaligniusNo:
			return p81Answer(!p81Has(p, ft1DraynorSkull, 1))
		}
	case ft1NatureIDs[event.NpcID]:
		switch event.StepID {
		case ft1NatureHasCond:
			return p81Answer(ft1HasEnchantingItems(p))
		case ft1NatureNoCond:
			return p81Answer(!ft1HasEnchantingItems(p))
		}
	case event.NpcID == ft1GatekeeperNPC:
		if event.StepID == ft1LostSecCond {
			return p81Answer(!p81Has(p, ft1QueensSec, 1))
		}
	}
	return nil
}

// ---- dialogue events ----

func (f *fairytaleI) handleNuffDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !ft1NuffIDs[event.NPCID] {
		return
	}
	handover := false
	for _, line := range ft1NuffHandover {
		if strings.HasPrefix(event.Text, line) {
			handover = true
		}
	}
	if !handover {
		return
	}
	previous := event.After
	p := event.Player
	event.After = func() {
		if previous != nil {
			previous()
		}
		stage := f.quest.GetStage(p)
		if stage < ft1StageGardeners || stage >= ft1StageDiagnosed {
			return
		}
		if ft1GiveSymptomsList(p) {
			f.advance(p, ft1StageList)
		}
	}
}

func (f *fairytaleI) recordGardener(p *game.Player, npcID int) {
	if f.quest.GetStage(p) != ft1StageStarted || !ft1GardenerIDs[npcID] {
		return
	}
	asked := ft1AskedGardeners(p)
	if len(asked) >= 5 {
		return
	}
	for _, id := range asked {
		if id == npcID {
			return
		}
	}
	asked = append(asked, npcID)
	parts := make([]string, len(asked))
	for i, id := range asked {
		parts[i] = strconv.Itoa(id)
	}
	p.SetAttribute(ft1GardenersAttr, strings.Join(parts, ","))
}

func (f *fairytaleI) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	onPage := false
	for _, page := range event.Pages {
		if page.Page == ft1Page {
			onPage = true
		}
	}
	if !onPage {
		return
	}
	if event.NPCID == ft1MaligniusNPC && event.Step.Speaker == "Malignius Mortifer" {
		items := ft1RequiredNatureItems(event.Player)
		if len(items) == 3 {
			event.Text = ft1NatureItemRe.ReplaceAllStringFunc(event.Text, func(match string) string {
				sub := ft1NatureItemRe.FindStringSubmatch(match)
				index, _ := strconv.Atoi(sub[1])
				return items[index-1].name
			})
		}
		return
	}
	if !ft1GardenerIDs[event.NPCID] && !ft1InvalidGardenerIDs[event.NPCID] {
		return
	}
	if ft1GardenerSpeaker.MatchString(event.Step.Speaker) {
		name := event.DefinitionName
		event.SpeakerName = &name
	}
}

func (f *fairytaleI) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != ft1MartinNPC || event.Hook != ft1StartHook {
		return
	}
	p := event.Player
	if f.quest.GetStage(p) == 0 {
		missing := []string{}
		for _, req := range []struct{ key, name string }{
			{"lost_city", "Lost City"},
			{"nature_spirit", "Nature Spirit"},
		} {
			if !k132aQuestComplete(f.rt, p, req.key) {
				missing = append(missing, req.name)
			}
		}
		if len(missing) > 0 {
			event.End = true
			for _, name := range missing {
				p.SendMessage("You must complete " + name + " to start this quest.")
			}
			return
		}
	}
	f.advance(p, ft1StageStarted)
	f.sendProgressVarbits(p)
}

// The "Where's the Fairy Queen?" answer is the step that sends
// the player to Nuff.
func (f *fairytaleI) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !ft1GodfatherIDs[event.NPCID] || event.Option != "Where's the Fairy Queen?" {
		return
	}
	if f.quest.GetStage(event.Player) != ft1StageGardeners {
		return
	}
	f.advance(event.Player, ft1StageGodfather)
}

func (f *fairytaleI) handleConditionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID == ft1ZandarNPC && event.StepID == ft1ZandarListCond {
		if f.quest.GetStage(p) != ft1StageList || !p81Has(p, ft1SymptomsList, 1) {
			return
		}
		p81Delete(p, ft1SymptomsList, 1)
		f.advance(p, ft1StageDiagnosed)
		return
	}
	if event.NPCID != ft1MaligniusNPC {
		return
	}
	if event.StepID == ft1MaligniusNo {
		if f.quest.GetStage(p) == ft1StageDiagnosed {
			p.SetAttribute(ft1MaligniusAttr, 1)
		}
		return
	}
	if event.StepID != ft1MaligniusSkull {
		return
	}
	if f.quest.GetStage(p) != ft1StageDiagnosed || !p81Has(p, ft1DraynorSkull, 1) {
		return
	}
	p81Delete(p, ft1DraynorSkull, 1)
	f.rollNatureItems(p)
	f.advance(p, ft1StageRecipe)
}

func (f *fairytaleI) enchantSecateurs(p *game.Player) {
	items := ft1RequiredNatureItems(p)
	if len(items) == 3 && p81Has(p, ft1Secateurs, 1) {
		p81Delete(p, ft1Secateurs, 1)
		for _, item := range items {
			p81Delete(p, item.id, 1)
		}
	}
	if !ft1HasMagicSecateurs(p) {
		p81Give(p, ft1MagicSecateurs, 1)
	}
	f.advance(p, ft1StageMagicSec)
}

// The lines after the enchant action, so the scene can finish
// before "It is done!".
func ft1StepsAfterBlessing(steps []definition.DialogueStep) []definition.DialogueStep {
	for i, step := range steps {
		if step.Type == "action" && step.ID == ft1EnchantAction {
			return steps[i+1:]
		}
		if rest := ft1StepsAfterBlessing(step.Steps); rest != nil {
			return rest
		}
	}
	return nil
}

func (f *fairytaleI) cancelBlessing(p *game.Player) bool {
	scene := f.blessings[p]
	if scene == nil {
		return false
	}
	delete(f.blessings, p)
	f.rt.p81Cancel(scene)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	if p.Skills().CurrentLevel(game.SkillHitpoints) > 0 && !p.IsDying() {
		if id, _, ok := p.LastAnimation(); ok && id == f.blessingPlayerSeq() {
			p.PerformAnimation(game.ResetAnimationID, 0)
		}
	}
	return true
}

func (f *fairytaleI) blessingPlayerSeq() int {
	if id, ok := f.rt.gamevalID("seq", "human_fairy_kneel_and_offer"); ok {
		return id
	}
	return 3256
}

func (f *fairytaleI) blessingSpiritSeq() int {
	if id, ok := f.rt.gamevalID("seq", "human_fairy_take_and_hold_up"); ok {
		return id
	}
	return 3257
}

func (f *fairytaleI) blessingEffectID() int {
	if id, ok := f.rt.gamevalID("spotanim", "fairy_flower_enchant"); ok {
		return id
	}
	return 568
}

// beginBlessing runs the cache's blessing presentation: the
// player kneels and offers the secateurs for twelve ticks
// while the Nature Spirit takes and holds them up from tick
// two; the effect is the cache's fairy_flower_enchant
// spotanim. The items are consumed and the stage advances only
// when the scene finishes, so an interrupted scene leaves the
// player able to talk and try again.
func (f *fairytaleI) beginBlessing(p *game.Player, event *game.NpcDialogueActionEvent) {
	f.cancelBlessing(p)
	npc := event.NPC
	if npc == nil {
		for _, candidate := range p.LocalNPCs() {
			if ft1NatureIDs[candidate.ContentID()] {
				npc = candidate
				break
			}
		}
	}
	scene := &ft1Blessing{
		player: p, npc: npc, npcID: event.NPCID, start: p.Location(),
	}
	f.blessings[p] = scene
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	p.PerformAnimation(f.blessingPlayerSeq(), 0) // upstream priority 10; Go has no priority seam
	f.rt.p81Every(scene, func() bool {
		if f.blessings[p] != scene {
			return false
		}
		if !p.IsRegistered() ||
			p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || p.IsDying() ||
			!p.Location().Equals(scene.start) {
			f.cancelBlessing(p)
			return false
		}
		scene.ticks++
		if !scene.started && scene.ticks >= ft1BlessStart {
			scene.started = true
			at := p.Location()
			if scene.npc != nil {
				scene.npc.PerformAnimation(f.blessingSpiritSeq(), 0)
				at = scene.npc.Location()
			}
			if sender := p81SenderOf(p); sender != nil {
				sender.SendGraphic(f.blessingEffectID(), 0, 0, at.X, at.Y, at.Z)
			}
		}
		if scene.ticks >= ft1BlessTicks {
			f.finishBlessing(scene)
			return false
		}
		return true
	})
}

func (f *fairytaleI) finishBlessing(scene *ft1Blessing) {
	p := scene.player
	if f.blessings[p] != scene {
		return
	}
	// Inventory actions can remove recipe items while the timed
	// scene blocks walking.
	if f.quest.GetStage(p) < ft1StageMagicSec && !ft1HasEnchantingItems(p) {
		f.cancelBlessing(p)
		p.SendMessage("You no longer have all the materials needed to bless the secateurs.")
		return
	}
	delete(f.blessings, p)
	f.rt.p81Cancel(scene)
	if queue := p.MovementQueue(); queue != nil {
		queue.SetBlockMovement(false)
	}
	f.enchantSecateurs(p)
	// The lost-pair variant jumps to this same condition branch,
	// so the shared normal variant is the stable source for the
	// two closing lines.
	f.rt.startTranscriptSelect(p, scene.npcID, ft1Page, ft1BlessingVariant, scene.npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if rest := ft1StepsAfterBlessing(steps); rest != nil {
				return rest
			}
			return []definition.DialogueStep{}
		})
}

func (f *fairytaleI) handleActionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.Action == ft1GardenerReport:
		event.Handled = true
		f.recordGardener(p, event.NPCID)
	case event.StepID == ft1GroveEnter || event.StepID == ft1GroveReenter:
		event.Handled = true
		p81Move(p, ft1GroveEntry)
	case event.StepID == ft1ReceiveSec:
		event.Handled = true
		if !p81Has(p, ft1QueensSec, 1) {
			p81Give(p, ft1QueensSec, 1)
		}
	case event.StepID == ft1EnchantAction:
		if !ft1NatureIDs[event.NPCID] {
			return
		}
		event.Handled = true
		event.End = true
		f.beginBlessing(p, event)
	case event.StepID == ft1CompleteAction:
		if !ft1GodfatherIDs[event.NPCID] {
			return
		}
		event.Handled = true
		event.End = true
		if f.quest.GetStage(p) >= ft1StageTangle && !f.quest.IsComplete(p) {
			if p81Has(p, ft1QueensSec, 1) {
				p81Delete(p, ft1QueensSec, 1)
			}
			f.quest.Complete(p, CompleteOptions{})
		}
	}
}

// ---- world interactions ----

// The gardeners are shared NPCs; only claim them for the
// gathering stage.
func (f *fairytaleI) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	isGardener := ft1GardenerIDs[event.NpcID]
	if !isGardener && !ft1InvalidGardenerIDs[event.NpcID] {
		return false
	}
	if ft1ActionOf(event) != "talk-to" {
		return false
	}
	if f.quest.GetStage(p) != ft1StageStarted {
		return false
	}
	asked := ft1AskedGardeners(p)
	if len(asked) >= 5 {
		return false
	}
	for _, id := range asked {
		if id == event.NpcID {
			return false
		}
	}
	variant := "talking-to-the-gardeners-invalid-gardener"
	if isGardener {
		variant = "talking-to-the-gardeners-gardener-" + itoa(len(asked)+1)
	}
	f.rt.startTranscriptSelect(p, event.NpcID, ft1Page, variant, event.NPC, ft1GardenerMenu)
	return true
}

func ft1GardenerMenu(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	for i, step := range steps {
		out[i] = step
		if step.Type != "choice" {
			continue
		}
		options := make([]definition.DialogueOptionStep, len(step.Options))
		for j, option := range step.Options {
			options[j] = option
			switch option.Text {
			case ft1GardenerQuest:
				options[j].Steps = append(append([]definition.DialogueStep{}, option.Steps...),
					definition.DialogueStep{Type: "action", Action: ft1GardenerReport})
			case "Would you look after my crops for me?":
				options[j].Steps = []definition.DialogueStep{
					{Type: "action", Action: "farming:gardener-protect"},
				}
			}
		}
		out[i].Options = options
	}
	return out
}

func (f *fairytaleI) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	if event.ObjectID != ft1GroveGapObj && event.ObjectID != ft1GroveWallObj {
		return
	}
	event.Handled = true
	p := event.Player
	y := min(max(event.Location.Y, 4378), 4380)
	if p.Location().X < event.Location.X {
		p81Move(p, game.Location{X: ft1GroveExit.X, Y: y, Z: ft1GroveExit.Z})
		return
	}
	stage := f.quest.GetStage(p)
	if stage < ft1StageMagicSec || !ft1HasMagicSecateurs(p) {
		if stage < ft1StageStarted {
			p.SendMessage("I'm afraid nobody is allowed in there.")
			return
		}
		f.rt.startTranscript(p, ft1GatekeeperNPC, ft1GatekeeperPage, ft1GatekeeperRef, nil)
		return
	}
	variant := "shady-grove-entering-the-shady-grove"
	if stage >= ft1StageTangle {
		variant = "shady-grove-re-entering-the-shady-grove-after-obtaining-the-queen-s-secateurs"
	}
	f.rt.startTranscript(p, ft1GatekeeperNPC, ft1Page, variant, nil)
}

// ---- Draynor grave dig ----

func (f *fairytaleI) canContinueDig(p *game.Player) bool {
	if !p.IsRegistered() ||
		p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 || p.IsDying() ||
		!p81Has(p, ft1Spade, 1) ||
		!p.Location().IsWithinDistance(ft1GraveTile, 1) {
		return false
	}
	manager := f.api.GetObjectManager()
	return manager != nil && manager.Get(ft1GraveObj, ft1GraveTile) != nil
}

// Cancel is the Skillable slot's stop: walking away stops the
// dig like any other interruptible interaction.
func (t *ft1DigTask) Cancel(p *game.Player) { t.stop() }

func (t *ft1DigTask) stop() {
	p := t.player
	owns := p.GetSkill() == game.Skillable(t)
	// Not gated on the current animation: the engine clears it
	// every tick, so it reads empty by the time the dig ends.
	if t.running && owns &&
		p.Skills().CurrentLevel(game.SkillHitpoints) > 0 && !p.IsDying() {
		p.PerformAnimation(game.ResetAnimationID, 0)
	}
	if owns {
		p.SetSkill(nil)
	}
	if t.f.digs[p] == t {
		delete(t.f.digs, p)
	}
	t.running = false
}

func (f *fairytaleI) cancelDig(p *game.Player) {
	if task := f.digs[p]; task != nil {
		task.stop()
	}
	delete(f.digs, p)
}

func (f *fairytaleI) beginDig(p *game.Player, openingSound bool) bool {
	f.cancelDig(p)
	if !f.canContinueDig(p) {
		return true
	}
	p.Skills().StopSkillable()
	sequence := ft1DigSeq
	if id, ok := f.rt.gamevalID("seq", "human_dig_long"); ok {
		sequence = id
	}
	p.PerformAnimation(sequence, 0)
	p.SendTypedMessage(protocol.ChatTypeSpam, "You start digging...", "")
	if openingSound {
		game.SendSoundEffect(p, ft1DigSound, 1, 0, 1)
	}
	// The capture's second synth: three loops after 25 client
	// cycles.
	game.SendSoundEffect(p, ft1DigSound, ft1DigLoops, ft1DigDelay, 1)
	task := &ft1DigTask{f: f, player: p, left: ft1DigTicks, running: true}
	f.digs[p] = task
	p.SetSkill(task)
	f.rt.p81Every(task, func() bool {
		if !task.running {
			return false
		}
		if p.GetSkill() != game.Skillable(task) || !f.canContinueDig(p) {
			task.stop()
			return false
		}
		task.left--
		if task.left <= 0 {
			f.finishDig(p)
			task.stop()
			return false
		}
		return true
	})
	return true
}

func (f *fairytaleI) finishDig(p *game.Player) {
	task := f.digs[p]
	if task == nil || p.GetSkill() != game.Skillable(task) || !f.canContinueDig(p) {
		return
	}
	if p81Has(p, ft1DraynorSkull, 1) {
		p.SendMessage("You dig the grave but find nothing.")
		return
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(ft1DraynorSkull) > 0 {
			p.SendMessage("I think I've already stored the skull in my bank.")
			return
		}
	}
	if p81FreeSlots(p) == 0 {
		p.Inventory().Full()
		return
	}
	p81Give(p, ft1DraynorSkull, 1)
	p.SendMessage("You dig up a skull.")
}

// The Draynor skull is dug from the manor grave, quest or no
// quest.
func (f *fairytaleI) digGrave(p *game.Player, openingSound bool) bool {
	if !p.Location().IsWithinDistance(ft1GraveTile, 1) {
		return false
	}
	manager := f.api.GetObjectManager()
	if manager == nil || manager.Get(ft1GraveObj, ft1GraveTile) == nil {
		return false
	}
	return f.beginDig(p, openingSound)
}

func (f *fairytaleI) handleSpadeDig(event *plugins.PluginItemActionEvent) bool {
	// The shared Spade Dig handler has already sent the opening
	// 1470/loops=1 sound.
	return f.digGrave(event.Player, false)
}

func (f *fairytaleI) handleSpadeOnGrave(event *plugins.ItemOnObjectEvent) {
	if event.ItemID != ft1Spade || event.ObjectID != ft1GraveObj {
		return
	}
	if !event.Location.Equals(ft1GraveTile) {
		return
	}
	event.Handled = f.digGrave(event.Player, true)
}

// Only magic secateurs can harm the Tanglefoot (wiki: no other
// weapon). Upstream's onNpcHitModify has no Go hook; the
// combat-hit-damage hook carries the same facts.
func (f *fairytaleI) handleTanglefootHit(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	npc := event.Target.AsNPC()
	if npc == nil || npc.ContentID() != ft1TanglefootNPC {
		return
	}
	attacker := event.Attacker.AsPlayer()
	if attacker != nil && attacker.Equipment() != nil &&
		attacker.Equipment().ItemAt(game.WeaponSlot).ID() == ft1MagicSecateurs {
		return
	}
	damage, ok := event.Damage.(*game.HitDamage)
	if !ok || damage == nil {
		return
	}
	hadDamage := damage.Damage() > 0
	damage.SetDamage(0)
	if hadDamage && attacker != nil {
		attacker.SendMessage("I can't deal any damage with this weapon.")
	}
}

func (f *fairytaleI) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event.NPC == nil || event.NPC.ID != ft1TanglefootNPC {
		if event.NpcID != ft1TanglefootNPC {
			return
		}
	}
	killer := event.Killer
	if killer == nil {
		return
	}
	if f.quest.GetStage(killer) != ft1StageMagicSec {
		return
	}
	delete(f.tanglefoot, killer)
	// The Queen's secateurs come from the NPC's drop table
	// (always drop), so nothing is registered here.
	f.advance(killer, ft1StageTangle)
}

func (f *fairytaleI) handleZoneEnter(event *plugins.ZoneEvent) {
	if event.Player != nil {
		f.ensureTanglefoot(event.Player)
	}
}

func (f *fairytaleI) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	f.migrateStage(p)
	f.rt.refreshQuestList(p, false)
	f.sendProgressVarbits(p)
	if ft1InsideGrove(p) {
		f.ensureTanglefoot(p)
	}
}

func (f *fairytaleI) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		f.migrateStage(p)
		f.sendProgressVarbits(p)
	}
}

func (f *fairytaleI) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	f.removeTanglefoot(p)
	f.cancelDig(p)
	f.cancelBlessing(p)
}

func (f *fairytaleI) handlePlayerDeath(event *plugins.PlayerDeathEvent) {
	p := event.Player
	f.removeTanglefoot(p)
	f.cancelDig(p)
	f.cancelBlessing(p)
}

// ---- journal and rewards ----

func (f *fairytaleI) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ft1StageComplete:
		return []string{
			"<str>Martin the Master Gardener asked me to find out why the crops were failing.</str>",
			"<str>The fairies were to blame. I killed the Tanglefoot and returned the Queen's</str>",
			"<str>secateurs to the Fairy Godfather.</str>",
			"",
			"<str>I keep the magic secateurs, which improve some crop harvests.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ft1StageTangle:
		return []string{
			"I killed the <col=800000>Tanglefoot</col> and recovered the",
			"<col=800000>Queen's secateurs</col>. I should take them to the",
			"<col=800000>Fairy Godfather</col> in Zanaris.",
		}
	case stage >= ft1StageMagicSec:
		return []string{
			"The <col=800000>Nature Spirit</col> enchanted my secateurs.",
			"I should use the <col=800000>magic secateurs</col> to kill the",
			"<col=800000>Tanglefoot</col> at the end of the shady grove.",
		}
	case stage >= ft1StageRecipe:
		lines := []string{
			"Malignius Mortifer told me only enchanted secateurs can harm",
			"the Tanglefoot. I must take a pair of <col=800000>secateurs</col>",
			"and these items to the <col=800000>Nature Spirit</col>:",
			"",
		}
		for _, item := range ft1RequiredNatureItems(p) {
			if p81Has(p, item.id, 1) {
				lines = append(lines, "<str>"+item.name+"</str>")
			} else {
				lines = append(lines, item.name)
			}
		}
		return lines
	case stage >= ft1StageDiagnosed:
		return []string{
			"Zandar Horfyre says the Fairy Queen is losing her life essence.",
			"I should ask <col=800000>Malignius Mortifer</col> near Port Sarim",
			"how to defeat the <col=800000>Tanglefoot</col>.",
		}
	case stage >= ft1StageList:
		return []string{
			"Fairy Nuff gave me a list of the Fairy Queen's symptoms.",
			"I should take it to <col=800000>Zandar Horfyre</col> in the",
			"<col=800000>Dark Wizards' Tower</col>.",
		}
	case stage >= ft1StageGodfather:
		return []string{
			"The <col=800000>Fairy Godfather</col> told me the Queen is in an",
			"enchanted sleep. I should speak to <col=800000>Fairy Nuff</col>",
			"in Zanaris.",
		}
	case stage >= ft1StageGardeners:
		return []string{
			"The gardeners all blamed something different for the failing",
			"crops. Martin suggested the <col=800000>fairies</col> are behind",
			"it. I should travel to <col=800000>Zanaris</col>.",
		}
	case stage >= ft1StageStarted:
		return []string{
			"Martin the Master Gardener has asked me to find out why the",
			"crops are failing. I should ask five members of the",
			"<col=800000>Group of Advanced Gardeners</col>.",
			"",
			"I have spoken to " + itoa(len(ft1AskedGardeners(p))) + " of 5 gardeners.",
		}
	}
	return []string{
		"I can start this quest by speaking to",
		"<col=800000>Martin the Master Gardener</col> at the market in",
		"<col=800000>Draynor Village</col>.",
		"",
		"I need to have completed <col=800000>Lost City</col> and",
		"<col=800000>Nature Spirit</col>.",
	}
}

func (f *fairytaleI) grantReward(p *game.Player, q *Quest, opts CompleteOptions) {
	skills := p.Skills()
	skills.AddExperiences(game.SkillFarming, 3500)
	skills.AddExperiences(game.SkillAttack, 2000)
	skills.AddExperiences(game.SkillMagic, 1000)
}

func registerFairytaleI(rt *runtime, api *plugins.Api) *fairytaleI {
	f := &fairytaleI{
		rt: rt, api: api,
		tanglefoot: map[*game.Player]*game.NPC{},
		digs:       map[*game.Player]*ft1DigTask{},
		blessings:  map[*game.Player]*ft1Blessing{},
	}
	api.PersistAttribute(ft1GardenersAttr)
	api.PersistAttribute(ft1MaligniusAttr)
	api.PersistAttribute(ft1NatureAttr)
	api.PersistAttribute(ft1StageSchemaAttr, 0)
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "fairytale_i_growing_pains",
		Name:            ft1Page,
		VarpID:          ft1Varp,
		HasVarp:         true,
		VarbitID:        ft1VarbitQuest,
		HasVarbit:       true,
		StartedValue:    intPtr(ft1StageStarted),
		CompletionValue: intPtr(ft1StageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillFarming, Amount: 3500, Label: "Farming"},
			{SkillID: game.SkillAttack, Amount: 2000, Label: "Attack"},
			{SkillID: game.SkillMagic, Amount: 1000, Label: "Magic"},
		},
		RewardItemLabel: "Magic secateurs",
		ScrollItemID:    intPtr(ft1MagicSecateurs),
		BuildJournal:    f.buildJournal,
		OnReward:        f.grantReward,
	})

	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", f.handleNuffDialogueLine)
	api.OnCustomEvent("npc-dialogue:line", f.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:choice", f.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:condition", f.handleConditionEvent)
	api.OnCustomEvent("npc-dialogue:action", f.handleActionEvent)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleNpcInteraction,
	})
	api.OnObjectInteraction(f.handleObjectInteraction)
	noted := false
	api.OnItemOnObject(f.handleSpadeOnGrave, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": f.handleSpadeDig,
	}, nil)
	api.OnCombatHitDamage(f.handleTanglefootHit)
	api.OnNpcDeath(f.handleNpcDeath)
	groveZone := ft1GroveZone
	api.OnZoneEnter(&groveZone, f.handleZoneEnter)
	api.OnPlayerLogin(f.handleLogin)
	api.OnPlayerLogout(f.handleLogout)
	api.OnPlayerDeath(f.handlePlayerDeath)
	api.OnCustomEvent("player:bootstrap-complete", f.handleBootstrap)
	return f
}
