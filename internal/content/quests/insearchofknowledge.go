package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/content/xpreward"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// In Search of Knowledge (InSearchOfKnowledge.Quest.js,
// 808 lines, members miniquest, Forthos Dungeon).
//
// The monk Brother Aimeri (8704 injured / 8705 healed,
// one 8717 spawn whose transform varbit 8393 is the
// feeding counter) is fed five pieces of cooked food,
// then starts the miniquest. The three musty
// bookshelves (34847 sun, 34848 moon, 34849 temple,
// 34850 empty) hand out the tomes; pages drop from the
// dungeon's monsters and are used on their tome
// (varbits 8399-8401 count 0-4). Completed tomes are
// given to Logosia (7044), who hands over the lamp of
// knowledge (23516, 10,000 XP in a skill level 40+).
//
// State comes from the cache's Forthos varp 2231:
//   8403 hosdun_knowledge_search  1 started, 2 tomes
//        handed in, 3 complete
//   8393 hosdun_aimeri_status     0-4 injured, 5 healed
//   8399/8400/8401                sun/moon/temple
//        pages, 0-4
//   8404/8405/8406                moon/sun/temple tome
//        returned
//  10245 hosdun_page_prevention  1 stop receiving
//        pages from dungeon drops
// The varbits are mirrored from saved attributes so
// page/tome/fed progress survives a relog (the varp
// map is per session); the quest stage itself is
// persisted by registerQuest. Behaviour follows the
// OSRS Wiki and Quick guide; the wording is from
// Transcript:In Search of Knowledge and
// Transcript:Brother Aimeri, checked against rsprox
// recording 1702 (rev 226) upstream.
//
// Not built (upstream's gaps, kept): the tomes' Read
// option. Check and the page counters are implemented;
// the Wiki tome text is not. The food filter is ours:
// the Wiki asks for cooked fish, meat or vegetables,
// while the capture only exercises manta rays. The
// runtime's completion chat line and the miniquest
// counter (14162) belong in the quest runtime, a
// separate change. Go-side: Aimeri's feeding headbar
// has no Go surface yet (headbars are unported), so
// only the eat animation plays.

const (
	iskVarbitStage      = 8403 // hosdun_knowledge_search
	iskVarbitAimeri     = 8393 // hosdun_aimeri_status
	iskVarbitPrevention = 10245
	iskStageStarted     = 1
	iskStageHandedIn    = 2
	iskStageComplete    = 3
	iskAimeriFed        = 5
	iskPagesRequired    = 4

	// Item ids (ItemIdentifiers in the cache dump).
	iskSunPageID    = 23512 // TATTERED_SUN_PAGE
	iskMoonPageID   = 23510 // TATTERED_MOON_PAGE
	iskTemplePageID = 23514 // TATTERED_TEMPLE_PAGE
	iskSunTomeID    = 23506 // TOME_OF_THE_SUN
	iskMoonTomeID   = 23504 // TOME_OF_THE_MOON
	iskTempleTomeID = 23508 // TOME_OF_THE_TEMPLE
	iskLampID       = 23516 // LAMP_OF_KNOWLEDGE
	iskCoinsID      = 995   // COINS

	// The cache's transformed Aimeri ids. Interaction
	// events carry the resolved variant, so both are
	// accepted; 8717 itself is the nameless spawn.
	iskAimeriInjuredID = 8704 // BROTHER_AIMERI
	iskAimeriHealedID  = 8705 // BROTHER_AIMERI_2
	iskLogosiaID       = 7044 // LOGOSIA

	iskSunShelfID    = 34847 // ObjectIdentifiers.MUSTY_BOOKSHELF
	iskMoonShelfID   = 34848 // MUSTY_BOOKSHELF_2
	iskTempleShelfID = 34849 // MUSTY_BOOKSHELF_3
	iskEmptyShelfID  = 34850 // MUSTY_BOOKSHELF_4

	iskAimeriPage  = "Brother Aimeri"
	iskLogosiaPage = "Logosia"

	iskPagesAttr      = "in-search-of-knowledge:pages"
	iskReturnedAttr   = "in-search-of-knowledge:tomes-returned"
	iskFedAttr        = "in-search-of-knowledge:aimeri-fed"
	iskPreventionAttr = "in-search-of-knowledge:page-prevention"

	iskLampMinLevel = 40
	iskLampXP       = 10000
	iskPageValue    = 1000
	iskMaxStack     = 0x7fffffff
	iskEatSeq       = 829 // human_eat

	// Logosia's generated using-a-forthos-tome-on-logosia
	// conditions and messages.
	iskCondNotAll      = "PtKwvk"
	iskCondOneOther    = "zmZYKl"
	iskCondTwoOther    = "CLmQgd"
	iskCondStillNotAll = "phoFZJ"
	iskCondAll         = "jgDFoB"
	iskMsgShow         = "5vCu67"
	iskMsgOne          = "tSjXLd"
	iskMsgTwo          = "6L2i6E"
	iskMsgLamp         = "z_El-S"
	// The prevention toggle messages inside Logosia's
	// stop/start choices.
	iskMsgStopPages  = "WQyrhA"
	iskMsgStartPages = "XWXpa4"
)

// The Forthos Dungeon zone from the Quest Helper route
// (surface reds are outside it).
var iskForthosBounds = k132aZone{minX: 1792, maxX: 1856, minY: 9880, maxY: 9983, levels: []int{0}}

// Aimeri accepts cooked fish, meat and vegetables
// (Wiki). The cache only exposes an Eat action, so
// classify by the item name: sweets, cakes, bread,
// fruit and drinks are not in these families.
var (
	iskFishFood = regexp.MustCompile(`(?i)fish|shrimp|sardine|anchov|herring|mackerel|trout|cod|pike|salmon|tuna|lobster|bass|swordfish|monkfish|shark|turtle|manta|angler|crab|eel|karambwan|jubbly|bluefin|bream|haddock|halibut|marlin|squid|paddlefish|loach|carp|krill|roe|caviar|fillet|yellowfin|brawk|pysk|leckish|kyren|mycil|roqed|suphi`)
	iskMeatFood = regexp.MustCompile(`(?i)meat|chicken|rabbit|kebbit|graahk|kyatt|larupia|chompy|oomlie|beef|steak|sausage|bacon|ham|turkey|carne|kebab|jerky|snail|frog|locust|antelope|lizard|fox|shish|bird|\bbat\b|worm|spider|grub|toad|snake`)
	iskVegFood  = regexp.MustCompile(`(?i)cabbage|onion|potato|tomato|sweetcorn|corn|pumpkin|mushroom|seaweed|veg|vegetable|chilli|chili|spinach|eggplant|avocado|carrot|pepper|beet|artichoke|asparagus|broccoli|cauliflower|celery|cucumber|leek|lettuce|parsnip|\bpeas?\b|radish|turnip|zucchini|\btom\b`)
	// Stews, curries and pies whose name does not carry
	// the ingredient word.
	iskWholeDishNames = map[string]bool{
		"Admiral pie": true, "Botanical pie": true, "Curry": true,
		"Garden pie": true, "Stew": true, "Wild pie": true,
	}
	iskHandInConditions = map[string]bool{
		iskCondNotAll: true, iskCondOneOther: true, iskCondTwoOther: true,
		iskCondStillNotAll: true, iskCondAll: true,
	}
	// Artefact item id -> Aimeri's "showing" variant.
	iskArtefactVariants = map[int]string{
		iskSunPageID:    "showing-temple-artifacts-tattered-sun-page",
		iskMoonPageID:   "showing-temple-artifacts-tattered-moon-page",
		iskTemplePageID: "showing-temple-artifacts-tattered-temple-page",
		iskSunTomeID:    "showing-temple-artifacts-tome-of-the-sun",
		iskMoonTomeID:   "showing-temple-artifacts-tome-of-the-moon",
		iskTempleTomeID: "showing-temple-artifacts-tome-of-the-temple",
	}
)

// iskTome is one of the three Forthos tomes.
type iskTome struct {
	kind           string
	name           string
	tome           int
	page           int
	pagesVarbit    int
	returnedVarbit int
	bookshelf      int
	found          string
}

var iskTomes = []iskTome{
	{"sun", "Tome of the Sun", iskSunTomeID, iskSunPageID, 8399, 8405,
		iskSunShelfID, "You find a tome with a symbol of the sun."},
	{"moon", "Tome of the Moon", iskMoonTomeID, iskMoonPageID, 8400, 8404,
		iskMoonShelfID, "You find a tome with a symbol of the moon."},
	{"temple", "Tome of the Temple", iskTempleTomeID, iskTemplePageID, 8401, 8406,
		iskTempleShelfID, "You find a tome with a strange symbol on it."},
}

func iskTomeByID(id int) *iskTome {
	for i := range iskTomes {
		if iskTomes[i].tome == id {
			return &iskTomes[i]
		}
	}
	return nil
}

func iskTomeByPage(id int) *iskTome {
	for i := range iskTomes {
		if iskTomes[i].page == id {
			return &iskTomes[i]
		}
	}
	return nil
}

func iskTomeByShelf(id int) *iskTome {
	for i := range iskTomes {
		if iskTomes[i].bookshelf == id {
			return &iskTomes[i]
		}
	}
	return nil
}

func iskIsPageID(id int) bool { return iskTomeByPage(id) != nil }

// iskPending is Logosia's hand-in in progress: the used
// tome and the boxes waiting to be continued.
type iskPending struct {
	usedTome    *iskTome
	singleOther *iskTome
	multiOthers []*iskTome
}

type inSearchOfKnowledge struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	// The tome whose "showing" transcript is playing, for
	// its page-count condition.
	shownTome     map[*game.Player]*iskTome
	pendingHandIn map[*game.Player]*iskPending
}

func iskIsAimeri(npcID int) bool {
	return npcID == iskAimeriInjuredID || npcID == iskAimeriHealedID
}

// iskCounts reads a {sun, moon, temple} attribute (the
// object form, before or after a save round-trip).
func iskCounts(p *game.Player, key string) map[string]int {
	counts := map[string]int{"sun": 0, "moon": 0, "temple": 0}
	switch value := p.GetAttribute(key).(type) {
	case map[string]any:
		for kind := range counts {
			counts[kind] = attrInt(value[kind])
		}
	case map[string]int:
		for kind := range counts {
			counts[kind] = value[kind]
		}
	}
	return counts
}

func iskSetCounts(p *game.Player, key string, counts map[string]int) {
	stored := make(map[string]any, len(counts))
	for kind, value := range counts {
		stored[kind] = value
	}
	p.SetAttribute(key, stored)
}

func iskPagesOf(p *game.Player) map[string]int    { return iskCounts(p, iskPagesAttr) }
func iskReturnedOf(p *game.Player) map[string]int { return iskCounts(p, iskReturnedAttr) }
func iskFedOf(p *game.Player) int                 { return p81Attr(p, iskFedAttr) }
func iskPreventionOf(p *game.Player) int          { return p81Attr(p, iskPreventionAttr) }

func iskSendVarbit(p *game.Player, id, value int) {
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(id, value)
	}
}

func iskSetPageCount(p *game.Player, entry *iskTome, value int) {
	pages := iskPagesOf(p)
	pages[entry.kind] = value
	iskSetCounts(p, iskPagesAttr, pages)
	iskSendVarbit(p, entry.pagesVarbit, value)
}

func iskMarkReturned(p *game.Player, entry *iskTome) {
	returned := iskReturnedOf(p)
	returned[entry.kind] = 1
	iskSetCounts(p, iskReturnedAttr, returned)
	iskSendVarbit(p, entry.returnedVarbit, 1)
}

func iskSetFed(p *game.Player, value int) {
	p.SetAttribute(iskFedAttr, value)
	iskSendVarbit(p, iskVarbitAimeri, value)
}

func iskSetPrevention(p *game.Player, value int) {
	p.SetAttribute(iskPreventionAttr, value)
	iskSendVarbit(p, iskVarbitPrevention, value)
}

func iskReturnedCount(p *game.Player) int {
	returned := iskReturnedOf(p)
	count := 0
	for i := range iskTomes {
		if returned[iskTomes[i].kind] == 1 {
			count++
		}
	}
	return count
}

// syncVars sends the varbits the client's Forthos
// NPC/object transforms and dialogue read (login and
// bootstrap-complete).
func (q *inSearchOfKnowledge) syncVars(p *game.Player) {
	if p == nil {
		return
	}
	pages := iskPagesOf(p)
	returned := iskReturnedOf(p)
	for i := range iskTomes {
		iskSendVarbit(p, iskTomes[i].pagesVarbit, pages[iskTomes[i].kind])
		iskSendVarbit(p, iskTomes[i].returnedVarbit, returned[iskTomes[i].kind])
	}
	iskSendVarbit(p, iskVarbitAimeri, iskFedOf(p))
	iskSendVarbit(p, iskVarbitPrevention, iskPreventionOf(p))
}

// ---- dialogue selection and conditions ----

func (q *inSearchOfKnowledge) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if iskIsAimeri(ctx.NpcID) {
		variant := "injured"
		if ctx.NpcID == iskAimeriHealedID || iskFedOf(ctx.Player) >= iskAimeriFed {
			variant = "healed"
		}
		return p81Variant(iskAimeriPage, variant)
	}
	if ctx.NpcID == iskLogosiaID {
		variant := "standard-dialogue-if-the-player-has-not-completed-the-in-search-of-knowledge-miniquest-the-dialogue-will-always-go-to-the-next-two-options-regardless-of-which-option-is-chosen"
		if q.quest.IsComplete(ctx.Player) {
			variant = "standard-dialogue-if-the-player-has-completed-the-in-search-of-knowledge-miniquest"
		}
		return p81Variant(iskLogosiaPage, variant)
	}
	return nil
}

// iskIsAimeriFood reports an edible item in Aimeri's
// accepted families: cooked fish, meat or vegetables.
func iskIsAimeriFood(p *game.Player, itemID int) bool {
	source, ok := p.ItemDefinitions().(game.ItemActionSource)
	if !ok {
		return false
	}
	eat := false
	for _, action := range source.InventoryActions(itemID) {
		if action == "Eat" {
			eat = true
		}
	}
	if !eat {
		return false
	}
	name := p.ItemName(itemID)
	return iskWholeDishNames[name] || iskFishFood.MatchString(name) ||
		iskMeatFood.MatchString(name) || iskVegFood.MatchString(name)
}

func iskHasFood(p *game.Player) bool {
	if p.Inventory() == nil {
		return false
	}
	for _, item := range p.Inventory().Items() {
		if item.ID() > 0 && iskIsAimeriFood(p, item.ID()) {
			return true
		}
	}
	return false
}

// otherCompletedTomes are the completed, unreturned
// tomes still carried: what Logosia's hand-in can add
// to this one.
func (q *inSearchOfKnowledge) otherCompletedTomes(p *game.Player) []*iskTome {
	pages := iskPagesOf(p)
	returned := iskReturnedOf(p)
	var out []*iskTome
	for i := range iskTomes {
		entry := &iskTomes[i]
		if pages[entry.kind] >= iskPagesRequired && returned[entry.kind] != 1 &&
			p81Has(p, entry.tome, 1) {
			out = append(out, entry)
		}
	}
	return out
}

func iskHandInTome(p *game.Player, entry *iskTome) bool {
	if entry == nil || iskReturnedOf(p)[entry.kind] == 1 {
		return false
	}
	if !p81Has(p, entry.tome, 1) {
		return false
	}
	p81Delete(p, entry.tome, 1)
	iskMarkReturned(p, entry)
	return true
}

// settlePendingHandIn hands a tome over when the player
// continues past its objectbox, not when the box
// appears. Conditions are resolved after that continue,
// so settle there.
func (q *inSearchOfKnowledge) settlePendingHandIn(p *game.Player) {
	pending := q.pendingHandIn[p]
	if pending == nil {
		return
	}
	if pending.usedTome != nil {
		iskHandInTome(p, pending.usedTome)
		pending.usedTome = nil
	}
	if pending.singleOther != nil {
		iskHandInTome(p, pending.singleOther)
		pending.singleOther = nil
		if q.quest.GetStage(p) < iskStageHandedIn {
			q.quest.SetStage(p, iskStageHandedIn)
		}
	}
	if len(pending.multiOthers) > 0 {
		for _, entry := range pending.multiOthers {
			iskHandInTome(p, entry)
		}
		pending.multiOthers = nil
		if q.quest.GetStage(p) < iskStageHandedIn {
			q.quest.SetStage(p, iskStageHandedIn)
		}
	}
}

func (q *inSearchOfKnowledge) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	p := event.Player
	lower := strings.ToLower(event.Text)
	if iskIsAimeri(event.NpcID) {
		switch {
		case strings.Contains(lower, "if the player has food in inventory"):
			return p81Answer(iskHasFood(p))
		case strings.Contains(lower, "if the player has no food in inventory"):
			return p81Answer(!iskHasFood(p))
		case strings.Contains(lower, "if player uses anything other than food on him"):
			return p81Answer(false)
		case strings.Contains(lower, "if the altar has been cursed"):
			return p81Answer(false)
		case strings.Contains(lower, "if the player has received a temple key"):
			return p81Answer(false)
		case strings.Contains(lower, "if the player has a pristine spider silk"):
			return p81Answer(false)
		case strings.Contains(lower, "if the tome is missing pages"):
			entry := q.shownTome[p]
			return p81Answer(entry != nil && iskPagesOf(p)[entry.kind] < iskPagesRequired)
		case strings.Contains(lower, "if the final temple page has been added to the tome"):
			entry := q.shownTome[p]
			return p81Answer(entry != nil && iskPagesOf(p)[entry.kind] >= iskPagesRequired)
		}
		return nil
	}
	if event.NpcID == iskLogosiaID {
		if iskHandInConditions[event.StepID] {
			q.settlePendingHandIn(p)
			returned := iskReturnedCount(p)
			switch event.StepID {
			case iskCondNotAll, iskCondStillNotAll:
				return p81Answer(returned < len(iskTomes))
			case iskCondOneOther:
				return p81Answer(len(q.otherCompletedTomes(p)) == 1)
			case iskCondTwoOther:
				return p81Answer(len(q.otherCompletedTomes(p)) == 2)
			case iskCondAll:
				return p81Answer(returned >= len(iskTomes))
			}
		}
		if strings.Contains(lower, "if the player is currently looking for more tome pages") {
			return p81Answer(iskPreventionOf(p) == 0)
		}
		if strings.Contains(lower, "if the player is currently not looking for more tome pages") {
			return p81Answer(iskPreventionOf(p) == 1)
		}
	}
	return nil
}

// iskStripHandInJumps removes the generated two-other
// branch's "jump below" whose target the dump lost; the
// runtime resolves it to end, which skips Logosia's
// reward. Strip the jumps and let the sibling
// conditions run in order. The extra "Again..." line is
// not in the capture, so settle the other tomes there
// and skip it (handleLine).
func iskStripHandInJumps(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, 0, len(steps))
	for _, step := range steps {
		if step.Type == "jump" {
			continue
		}
		if step.Steps != nil {
			step.Steps = iskStripHandInJumps(step.Steps)
		}
		out = append(out, step)
	}
	return out
}

// iskSelectRewardSteps keeps only the reward
// condition's body: the resume path after all three
// tomes are handed in.
func iskSelectRewardSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		if step.Type == "condition" && step.ID == iskCondAll {
			return step.Steps
		}
	}
	return nil
}

func (q *inSearchOfKnowledge) resumeReward(p *game.Player, npc *game.NPC) {
	q.pendingHandIn[p] = &iskPending{}
	played := q.rt.startTranscriptSelect(p, iskLogosiaID, iskLogosiaPage,
		"using-a-forthos-tome-on-logosia", npc, iskSelectRewardSteps)
	if !played {
		delete(q.pendingHandIn, p)
		p.SendMessage("Logosia is not ready to reward you.")
	}
}

// handleLogosiaTalk resumes the reward when all three
// tomes are handed in but the lamp is not yet claimed.
// Without this, interrupting the hand-in at "Your
// contributions..." strands the player: the shelves
// refuse the returned tomes and the ordinary Talk-to is
// the library menu.
func (q *inSearchOfKnowledge) handleLogosiaTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || q.quest.IsComplete(event.Player) {
		return false
	}
	if iskReturnedCount(event.Player) < len(iskTomes) {
		return false
	}
	q.resumeReward(event.Player, event.NPC)
	return true
}

func (q *inSearchOfKnowledge) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if iskIsAimeri(event.NPCID) {
		if event.Text != "I'll keep my eyes open." {
			return
		}
		p := event.Player
		if q.quest.GetStage(p) != 0 || iskFedOf(p) < iskAimeriFed {
			return
		}
		q.quest.SetStage(p, iskStageStarted)
		return
	}
	if event.NPCID == iskLogosiaID &&
		event.Text == "Again, your donation to the library is appreciated" {
		if pending := q.pendingHandIn[event.Player]; pending != nil &&
			len(pending.multiOthers) > 0 {
			q.settlePendingHandIn(event.Player)
			event.Skip = true
		}
	}
}

func (q *inSearchOfKnowledge) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != iskLogosiaID {
		return
	}
	p := event.Player
	pending := q.pendingHandIn[p]

	// The lamp can be reached from a fresh resume (no
	// pending tome) as well as from the uninterrupted
	// hand-in, so claim it before the pending-box checks.
	if event.StepID == iskMsgLamp {
		if iskReturnedCount(p) >= len(iskTomes) && !q.quest.IsComplete(p) {
			if q.quest.GetStage(p) < iskStageHandedIn {
				q.quest.SetStage(p, iskStageHandedIn)
			}
			// Live has no completion jingle or scroll for
			// this miniquest.
			scroll := false
			q.quest.Complete(p, CompleteOptions{Scroll: &scroll})
		}
		event.Box = &game.NpcDialogueBox{Items: []int{iskLampID}}
		event.Handled = true
		delete(q.pendingHandIn, p)
		return
	}

	if pending != nil {
		switch event.StepID {
		case iskMsgShow:
			if pending.usedTome != nil {
				event.Box = &game.NpcDialogueBox{Items: []int{pending.usedTome.tome}}
				event.Handled = true
			}
			return
		case iskMsgOne:
			if others := q.otherCompletedTomes(p); len(others) > 0 {
				pending.singleOther = others[0]
				event.Box = &game.NpcDialogueBox{Items: []int{others[0].tome}}
				event.Handled = true
			}
			return
		case iskMsgTwo:
			if others := q.otherCompletedTomes(p); len(others) >= 2 {
				pending.multiOthers = others[:2]
				event.Box = &game.NpcDialogueBox{Items: []int{others[0].tome, others[1].tome}}
				event.Handled = true
			}
			return
		}
	}

	// WQyrhA is the "no longer receive pages" message
	// inside the stop choice; XWXpa4 the "now receive
	// pages" message inside the start choice.
	switch event.StepID {
	case iskMsgStopPages:
		iskSetPrevention(p, 1)
	case iskMsgStartPages:
		iskSetPrevention(p, 0)
	}
}

// ---- Aimeri: feeding and showing artefacts ----

func iskSay(p *game.Player, npcID int, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewNpcDialogue(0, npcID, text)))
	}
}

func (q *inSearchOfKnowledge) feedAimeri(p *game.Player, itemID, slot int, npc *game.NPC) {
	fed := iskFedOf(p)
	if fed >= iskAimeriFed {
		iskSay(p, iskAimeriHealedID, "No thanks, I'm not hungry anymore.")
		return
	}
	if slot >= 0 && p.Inventory().Get(slot).ID() == itemID {
		p.Inventory().DeleteAtSlot(slot, 1, true)
	} else {
		p81Delete(p, itemID, 1)
	}
	next := fed + 1
	iskSetFed(p, next)
	// Captured: Aimeri eats and there is no chat line.
	// His 30-wide headbar gains 6 per feed upstream; Go
	// has no headbar surface yet.
	if npc != nil {
		npc.PerformAnimation(iskEatSeq, 0)
	}
	if next >= iskAimeriFed {
		iskSay(p, iskAimeriHealedID, "Thanks for helping me. Is there anything you'd like to know about this temple? If you find anything in here, show it to me and I'll tell you what I know about it.")
	}
}

func (q *inSearchOfKnowledge) useItemOnAimeri(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !iskIsAimeri(event.NpcID) && event.DefinitionName != "Brother Aimeri" {
		return
	}
	event.Handled = true
	p := event.Player
	healed := event.NpcID == iskAimeriHealedID || iskFedOf(p) >= iskAimeriFed
	if !healed {
		if iskIsAimeriFood(p, event.ItemID) {
			q.feedAimeri(p, event.ItemID, event.Slot, event.Target)
			return
		}
		iskSay(p, iskAimeriInjuredID, "No thanks. I would rather eat fish, meat or vegetables.")
		return
	}
	if iskIsAimeriFood(p, event.ItemID) {
		iskSay(p, iskAimeriHealedID, "No thanks, I'm not hungry anymore.")
		return
	}
	if variant, ok := iskArtefactVariants[event.ItemID]; ok {
		if entry := iskTomeByID(event.ItemID); entry != nil {
			q.shownTome[p] = entry
		} else {
			delete(q.shownTome, p)
		}
		q.rt.startTranscript(p, event.NpcID, iskAimeriPage, variant, event.Target)
		return
	}
	delete(q.shownTome, p)
	q.rt.startTranscript(p, event.NpcID, iskAimeriPage,
		"showing-temple-artifacts-using-an-unrelated-item", event.Target)
}

// ---- musty bookshelves and the tomes ----

func (q *inSearchOfKnowledge) searchBookshelf(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if event.ObjectID == iskEmptyShelfID {
		p.SendMessage("You search the bookshelf but find nothing useful.")
		return true
	}
	entry := iskTomeByShelf(event.ObjectID)
	if entry == nil {
		return false
	}
	if iskReturnedOf(p)[entry.kind] == 1 {
		p.SendMessage("Logosia already has that tome.")
		return true
	}
	if k132aOwns(p, entry.tome) {
		p.SendMessage("You already have that tome.")
		return true
	}
	if p81FreeSlots(p) < 1 {
		p.Inventory().Full()
		return true
	}
	p81Give(p, entry.tome, 1)
	p.SendMessage(entry.found)
	return true
}

func (q *inSearchOfKnowledge) usePageOnTome(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	page := iskTomeByPage(event.UsedItemID)
	if page == nil {
		page = iskTomeByPage(event.UsedWithItemID)
	}
	tome := iskTomeByID(event.UsedItemID)
	if tome == nil {
		tome = iskTomeByID(event.UsedWithItemID)
	}
	if page == nil || tome == nil {
		return
	}
	event.Handled = true
	p := event.Player
	if page != tome {
		p.SendMessage("That page does not belong in the " + tome.name + ".")
		return
	}
	current := iskPagesOf(p)[tome.kind]
	if current >= iskPagesRequired {
		p.SendMessage("The " + tome.name + " already has all of its pages.")
		return
	}
	if !p81Has(p, tome.page, 1) {
		return
	}
	p81Delete(p, tome.page, 1)
	next := current + 1
	iskSetPageCount(p, tome, next)
	if next >= iskPagesRequired {
		p.SendMessage("You add the final " + tome.kind + " page to the " + tome.name +
			". Perhaps Logosia would be interested in this?")
	} else {
		p.SendMessage("You add a missing " + tome.kind + " page to the " + tome.name + ".")
	}
}

func (q *inSearchOfKnowledge) checkTome(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	entry := iskTomeByID(event.ItemID)
	if entry == nil {
		return false
	}
	missing := iskPagesRequired - iskPagesOf(event.Player)[entry.kind]
	switch missing {
	case 0:
		event.Player.SendMessage("There are 0 pages missing. Perhaps Logosia would be interested in this?")
	case 1:
		event.Player.SendMessage("There is 1 page missing.")
	default:
		event.Player.SendMessage("There are " + strconv.Itoa(missing) + " pages missing.")
	}
	return true
}

// ---- Logosia: the tome hand-in and spare-page trade ----

// startHandIn plays the generated hand-in variant and
// answers its conditions from the inventory/returned
// varbits. The capture's objectboxes are set on the
// variant's message steps in handleAction.
func (q *inSearchOfKnowledge) startHandIn(p *game.Player, usedTomeID int, npc *game.NPC) {
	if q.quest.IsComplete(p) {
		p.SendMessage("Logosia already has the tomes.")
		return
	}
	if q.quest.GetStage(p) < iskStageStarted {
		p.SendMessage("You should speak to Brother Aimeri before donating the tomes.")
		return
	}
	used := iskTomeByID(usedTomeID)
	if used == nil {
		return
	}
	if iskPagesOf(p)[used.kind] < iskPagesRequired {
		p.SendMessage("The " + used.name + " is missing pages. You should find them before showing it to Logosia.")
		return
	}
	if !p81Has(p, used.tome, 1) || iskReturnedOf(p)[used.kind] == 1 {
		p.SendMessage("Logosia already has that tome.")
		return
	}
	q.pendingHandIn[p] = &iskPending{usedTome: used}
	played := q.rt.startTranscriptSelect(p, iskLogosiaID, iskLogosiaPage,
		"using-a-forthos-tome-on-logosia", npc, iskStripHandInJumps)
	if !played {
		delete(q.pendingHandIn, p)
		p.SendMessage("Logosia is not interested in that tome.")
	}
}

// iskGrouped formats a coin amount with thousands
// separators (toLocaleString).
func iskGrouped(amount int) string {
	text := strconv.Itoa(amount)
	negative := strings.HasPrefix(text, "-")
	if negative {
		text = text[1:]
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	joined := strings.Join(parts, ",")
	if negative {
		return "-" + joined
	}
	return joined
}

func (q *inSearchOfKnowledge) sellPages(p *game.Player, itemID int) {
	entry := iskTomeByPage(itemID)
	if entry == nil || !q.quest.IsComplete(p) {
		return
	}
	amount := p.Inventory().GetAmount(itemID)
	if amount < 1 {
		return
	}
	payout := amount * iskPageValue
	// A capped coin stack would clamp adds() after the
	// pages were already deleted. Refuse first and keep
	// the pages; a sale always frees the slot for a new
	// stack.
	hasCoinStack := p.Inventory().GetAmount(iskCoinsID) > 0
	if payout > iskMaxStack ||
		(hasCoinStack && p.Inventory().GetAddableAmount(game.NewItem(iskCoinsID, payout)) < payout) {
		p.SendMessage("You do not have enough room to carry all of those coins.")
		return
	}
	p81Delete(p, itemID, amount)
	p81Give(p, iskCoinsID, payout)
	noun := "pages"
	if amount == 1 {
		noun = "page"
	}
	p.SendMessage("You sell " + strconv.Itoa(amount) + " " + entry.kind + " " + noun +
		" to Logosia for " + iskGrouped(payout) + " coins.")
}

func (q *inSearchOfKnowledge) useItemOnLogosia(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.NpcID != iskLogosiaID {
		return
	}
	if iskTomeByID(event.ItemID) != nil {
		event.Handled = true
		q.startHandIn(event.Player, event.ItemID, event.Target)
		return
	}
	if iskIsPageID(event.ItemID) && q.quest.IsComplete(event.Player) {
		event.Handled = true
		q.sellPages(event.Player, event.ItemID)
	}
}

// ---- lamp of knowledge ----

func (q *inSearchOfKnowledge) rubLamp(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != iskLampID {
		return false
	}
	p := event.Player
	q.api.EmitCustomEvent("xpreward:open", &xpreward.OpenRequest{
		Player:   p,
		MinLevel: iskLampMinLevel,
		Title:    "Choose the stat you wish to be advanced!",
		OnConfirm: func(skill int, name string) *string {
			// The lamp must still be held at Confirm: the
			// XP came first and the delete quietly did
			// nothing without it.
			if !p81Has(p, iskLampID, 1) {
				return nil
			}
			before := p.Skills().Experience(skill)
			p.Skills().AddExperienceWithMultipliers(skill, iskLampXP, true)
			if p.Skills().Experience(skill) == before {
				p.SendMessage("You cannot gain experience in that skill right now.")
				return nil
			}
			slot := -1
			for i, item := range p.Inventory().Items() {
				if item.ID() == iskLampID {
					slot = i
					break
				}
			}
			if slot >= 0 {
				p.Inventory().DeleteAtSlot(slot, 1, true)
			} else {
				p81Delete(p, iskLampID, 1)
			}
			text := "<col=0000ff>Your wish has been granted!</col> You have been awarded " +
				iskGrouped(iskLampXP) + " " + name + " experience!"
			return &text
		},
	})
	return true
}

// ---- page drops after asking Logosia to stop them ----

func iskFewestPageEntry(p *game.Player) *iskTome {
	pages := iskPagesOf(p)
	best := &iskTomes[0]
	for i := range iskTomes {
		if pages[iskTomes[i].kind] < pages[best.kind] {
			best = &iskTomes[i]
		}
	}
	return best
}

// filterPageDrops: the imported tables roll the three
// pages independently and on surface red dragons. The
// Wiki restricts them to Forthos kills, one page per
// kill, of the kind the player has fewest of. The
// per-NPC rates remain the dumper's concern.
func (q *inSearchOfKnowledge) filterPageDrops(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil || event.Killer == nil {
		return
	}
	pageDrops := 0
	for _, drop := range event.Drops {
		if iskIsPageID(drop.ItemID) {
			pageDrops++
		}
	}
	if pageDrops == 0 {
		return
	}
	inForthos := event.NPC != nil && iskForthosBounds.contains(event.NPC.Location())
	if iskPreventionOf(event.Killer) == 1 || !inForthos {
		kept := event.Drops[:0]
		for _, drop := range event.Drops {
			if !iskIsPageID(drop.ItemID) {
				kept = append(kept, drop)
			}
		}
		event.Drops = kept
		return
	}
	target := iskFewestPageEntry(event.Killer)
	kept := event.Drops[:0]
	keptPage := false
	for _, drop := range event.Drops {
		if iskIsPageID(drop.ItemID) {
			if keptPage {
				continue
			}
			keptPage = true
			drop.ItemID = target.page
			drop.Amount = 1
		}
		kept = append(kept, drop)
	}
	event.Drops = kept
}

// ---- journal and registration ----

func (q *inSearchOfKnowledge) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	if stage >= iskStageComplete {
		return []string{
			"<str>I fed Brother Aimeri and recovered the three tomes from</str>",
			"<str>the Forthos Dungeon.</str>",
			"<str>I gave the completed tomes to Logosia in the Arceuus Library.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	}
	if stage < iskStageStarted {
		return []string{
			"I can start this miniquest by talking to",
			"<col=800000>Brother Aimeri</col> in the <col=800000>Forthos Dungeon</col>,",
			"beneath Hosidius.",
		}
	}
	var lines []string
	pages := iskPagesOf(p)
	returned := iskReturnedOf(p)
	needsTome := false
	needsPages := false
	for i := range iskTomes {
		entry := &iskTomes[i]
		if !k132aOwns(p, entry.tome) && returned[entry.kind] != 1 {
			needsTome = true
		}
		if pages[entry.kind] < iskPagesRequired {
			needsPages = true
		}
	}
	if needsTome {
		lines = append(lines, "I should search the <col=800000>musty bookshelves</col> in the",
			"temple library for the three tomes.")
	}
	if needsPages {
		lines = append(lines, "I need to collect tattered pages from the dungeon's",
			"monsters and add them to the tomes.")
	} else {
		lines = append(lines, "I should take the completed tomes to <col=800000>Logosia</col>",
			"in the <col=800000>Arceuus Library</col>.")
	}
	return lines
}

func (q *inSearchOfKnowledge) handleLogin(event *plugins.PlayerLoginEvent) {
	if event != nil && event.Player != nil {
		q.syncVars(event.Player)
	}
}

func (q *inSearchOfKnowledge) handleBootstrap(payload any) {
	if p := bootstrapPlayer(payload); p != nil {
		q.syncVars(p)
	}
}

func (q *inSearchOfKnowledge) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	delete(q.shownTome, event.Player)
	delete(q.pendingHandIn, event.Player)
}

func registerInSearchOfKnowledge(rt *runtime, api *plugins.Api) *inSearchOfKnowledge {
	q := &inSearchOfKnowledge{
		rt: rt, api: api,
		shownTome:     make(map[*game.Player]*iskTome),
		pendingHandIn: make(map[*game.Player]*iskPending),
	}
	defaults := func() map[string]any {
		return map[string]any{"sun": 0, "moon": 0, "temple": 0}
	}
	api.PersistAttribute(iskPagesAttr, defaults())
	api.PersistAttribute(iskReturnedAttr, defaults())
	api.PersistAttribute(iskFedAttr, 0)
	api.PersistAttribute(iskPreventionAttr, 0)
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "in_search_of_knowledge",
		Name:            "In Search of Knowledge",
		VarbitID:        iskVarbitStage,
		HasVarbit:       true,
		StartedValue:    intPtr(iskStageStarted),
		CompletionValue: intPtr(iskStageComplete),
		QuestPoints:     0,
		RewardItemID:    intPtr(iskLampID),
		ScrollItemID:    intPtr(iskLampID),
		OtherRewards:    []string{"Lamp of knowledge (10,000 XP in any skill level 40+)"},
		BuildJournal:    q.journal,
	})
	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnNpcInteraction("Logosia", map[string]plugins.NpcInteractionHandler{
		"Talk-to": q.handleLogosiaTalk,
	})
	api.OnCustomEvent("npc-dialogue:line", q.handleLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	api.OnCustomEvent("npc-drops:roll", q.filterPageDrops)
	api.OnItemOnNpc(q.useItemOnAimeri, nil)
	api.OnItemOnNpc(q.useItemOnLogosia, nil)
	noted := false
	api.OnItemOnItem(q.usePageOnTome, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteractionNamed("Musty bookshelf", map[string]plugins.ObjectInteractionHandler{
		"Search": q.searchBookshelf,
	})
	for i := range iskTomes {
		api.OnItemActionNamed(iskTomes[i].name, map[string]plugins.ItemActionHandler{
			"Check": q.checkTome,
		}, nil)
	}
	api.OnItemActionNamed("Lamp of knowledge", map[string]plugins.ItemActionHandler{
		"Rub": q.rubLamp,
	}, nil)
	api.OnPlayerLogin(q.handleLogin)
	api.OnCustomEvent("player:bootstrap-complete", q.handleBootstrap)
	api.OnPlayerLogout(q.handleLogout)
	return q
}
