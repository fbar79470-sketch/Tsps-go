package quests

import (
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rag and Bone Man I (RagAndBoneManI.Quest.js, 623
// lines). The words come from the "Rag and Bone Man I"
// transcript page; this plugin supplies the variant
// selector, the start hook, the completion action, the
// wish-list run-down's skips, the hand-in, Fortunato's
// wine shop and the pot-boiler.
//
// Eight bones, each cleaned in a pot of vinegar: the
// raw bone soaks in the pot, the pot goes in the
// pot-boiler over logs, the tinderbox lights it, and
// twenty ticks later the cleaned bone comes out.
// Handing a cleaned bone in is the Odd Old Man's line
// ("Wonderful! I'll put this with the rest." / "That's
// the last of them!"); the eighth turns the talk into
// "finishing-up" and its action completes the quest.
//
// Varp 714 (rag_quest) is shared with Rag and Bone Man
// II (deferred): the durable stages are 0/1/2 here, the
// wire values 0/1/4, and part II takes the varp over
// from 4. 1 quest point, 500 Cooking XP, 500 Prayer XP.
//
// The raw bones drop only while the quest wants them
// (the drop tables' quest rows, answered through
// "npc-drops:quest-item").
//
// Gaps (upstream's own): the post-quest talk is the Odd
// Old Man's and Fortunato's own pages' variants; the
// wish-list on the wall shows the whole list with no
// strike-through of the handed-in bones; taking the pot
// out mid-boil hands the vinegar bone back (not
// documented); the bone-in-vinegar Empty option is not
// implemented, so a bone cannot be destroyed there; the
// boil timer is not persisted (a logout mid-boil is
// refunded the vinegar bone on the next login); logs
// are accepted by name (pyre excluded), the Firemaking
// level for them is not enforced and lighting the
// boiler grants no Firemaking XP.

const (
	rbPage               = "Rag and Bone Man I"
	rbVarp               = 714
	rbStageStarted       = 1
	rbStageComplete      = 2
	rbWireStarted        = 1
	rbWireComplete       = 4
	rbStartHook          = "quest:rag-and-bone-man-i:start"
	rbCompleteActionID   = "TzmM_e" // "Quest complete!"
	rbOddOldManNPCID     = 1259
	rbFortunatoNPCID     = 1260
	rbWineShopID         = 1383
	rbJugOfVinegarID     = 7810
	rbPotOfVinegarID     = 7811
	rbPotItemID          = 1931
	rbTinderboxID        = 590
	rbPotBoilerObjectID  = 14004 // rag_pot_boiler
	rbWishListObjectName = "Wish-list"
	rbBoilerVarbit       = 2046 // rag_boiler
	rbBoilTicks          = 20
	rbLightSeq           = 733 // human_light_fire
	rbHandedAttr         = "quest.rag_and_bone_man_i.handed"
	rbDeclinedAttr       = "quest.rag_and_bone_man_i.declined"
	rbVinegarAskedAttr   = "quest.rag_and_bone_man_i.vinegar-asked"
	rbBoilerAttr         = "quest.rag_and_bone_man_i.boiler"
)

// Boiler states (rag_boiler varbit).
const (
	rbBoilerEmpty = 0
	rbBoilerLogs  = 1
	rbBoilerBone  = 2
	rbBoilerLit   = 3
	rbBoilerReady = 4
)

var rbBoilerObjectIDs = map[int]bool{
	14004: true, // rag_pot_boiler
	14005: true, // logs
	14006: true, // empty
	14007: true, // pot
	14008: true, // lit
	14009: true, // done
}

// rbWineShopStepIDs: Fortunato's shop steps.
var rbWineShopStepIDs = map[string]bool{
	"gW205J": true, // "Open Fortunato's Wine shop."
	"QsclKe": true, // "The Fortunato's wine shop opens."
	"CeVOhV": true, // "Fortunato's Wine shop opens."
}

type rbBone struct {
	key     string
	label   string
	raw     int
	vinegar int
	cleaned int
	bit     int
	// The wish-list run-down's two lines, for skipping.
	runDown  string
	runDown2 string
}

var rbBones = []rbBone{
	{key: "goblin", label: "Goblin", raw: 7812, vinegar: 7813, cleaned: 7814,
		runDown: "You still need to bring me a Goblin bone.", runDown2: "Goblins are relatively common."},
	{key: "bear", label: "Bear", raw: 7815, vinegar: 7816, cleaned: 7817,
		runDown: "You still need to bring me a Bear bone.", runDown2: "I heard that there are some Bears over"},
	{key: "big-frog", label: "Big Frog", raw: 7908, vinegar: 7909, cleaned: 7910,
		runDown: "You still need to bring me a Big Frog bone.", runDown2: "This might be a little tricky"},
	{key: "ram", label: "Ram", raw: 7818, vinegar: 7819, cleaned: 7820,
		runDown: "You still need to bring me a Ram bone.", runDown2: "I'm sure you will be able to find a ram"},
	{key: "unicorn", label: "Unicorn", raw: 7821, vinegar: 7822, cleaned: 7823,
		runDown: "You still need to bring me a Unicorn bone.", runDown2: "I seem to remember that there were Unicorns"},
	{key: "monkey", label: "Monkey", raw: 7854, vinegar: 7855, cleaned: 7856,
		runDown: "You still need to bring me a Monkey bone.", runDown2: "Monkeys tend to live in Jungle areas"},
	{key: "giant-rat", label: "Giant Rat", raw: 7824, vinegar: 7825, cleaned: 7826,
		runDown: "You still need to bring me a Giant Rat bone.", runDown2: "If you can't find one in a sewer"},
	{key: "giant-bat", label: "Giant Bat", raw: 7827, vinegar: 7828, cleaned: 7829,
		runDown: "You still need to bring me a Giant Bat bone.", runDown2: "Giant bats tend to live underground"},
}

func init() {
	for i := range rbBones {
		rbBones[i].bit = 1 << i
	}
}

func rbBoneByRaw(itemID int) *rbBone {
	for i := range rbBones {
		if rbBones[i].raw == itemID {
			return &rbBones[i]
		}
	}
	return nil
}

func rbBoneByVinegar(itemID int) *rbBone {
	for i := range rbBones {
		if rbBones[i].vinegar == itemID {
			return &rbBones[i]
		}
	}
	return nil
}

const rbAllHanded = 0xff

var rbLogsName = regexp.MustCompile(`(?i)\blogs$`)

type rbBoiler struct {
	state int
	bone  *rbBone
}

type ragAndBoneManI struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu      sync.Mutex
	boilers map[*game.Player]*rbBoiler
	// pendingSkips remembers a handed-in bone whose
	// run-down lines are being skipped.
	pendingSkips map[*game.Player]int
}

func (r *ragAndBoneManI) handed(p *game.Player) int {
	return p81Attr(p, rbHandedAttr)
}

func (r *ragAndBoneManI) held(p *game.Player, itemID int) bool {
	return p81Has(p, itemID, 1)
}

func (r *ragAndBoneManI) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= rbStageComplete {
		return []string{
			"<str>I helped the Odd Old Man complete his collection of bones</str>",
			"<str>for the museum displays in Silvarea.</str>",
			"<str>I cleaned each bone in a pot of vinegar before handing it over.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage == rbStageStarted {
		lines := []string{
			"The <col=800000>Odd Old Man</col> in Silvarea asked me to collect",
			"fresh bones for the museum, cleaning them in a pot of vinegar.",
			"",
		}
		handed := r.handed(p)
		for _, bone := range rbBones {
			if handed&bone.bit != 0 {
				lines = append(lines, "<str>"+bone.label+" bone</str>")
			} else {
				lines = append(lines,
					"I still need to bring him a <col=800000>"+bone.label+" bone</col>.")
			}
		}
		return lines
	}
	return []string{
		"I can start this quest by speaking to the",
		"<col=800000>Odd Old Man</col> at the bone pit in <col=800000>Silvarea</col>,",
		"north-east of Varrock.",
		"",
		"There aren't any requirements for this quest.",
	}
}

func rbReward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillCooking, 500)
		p.Skills().AddExperiences(game.SkillPrayer, 500)
	}
}

// finishing reports whether handing in every cleaned
// bone held finishes the collection.
func (r *ragAndBoneManI) finishing(p *game.Player) bool {
	handed := r.handed(p)
	if handed == rbAllHanded {
		return true
	}
	for _, bone := range rbBones {
		if handed&bone.bit == 0 && !r.held(p, bone.cleaned) {
			return false
		}
	}
	return true
}

func (r *ragAndBoneManI) oddOldManVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	if stage >= rbStageComplete {
		return p81Variant(rbPage, "after-rag-and-bone-man-i")
	}
	if stage < rbStageStarted {
		if p81Attr(p, rbDeclinedAttr) != 0 {
			return p81Variant(rbPage, "starting-off-after-initally-declining-the-quest")
		}
		return p81Variant(rbPage, "starting-off")
	}
	handed := r.handed(p)
	if handed == rbAllHanded {
		return p81Variant(rbPage, "finishing-up")
	}
	has := func(pick func(rbBone) int) bool {
		for _, bone := range rbBones {
			if handed&bone.bit == 0 && r.held(p, pick(bone)) {
				return true
			}
		}
		return false
	}
	if has(func(b rbBone) int { return b.cleaned }) {
		// The final hand-in's talk is the finishing-up one
		// (its lines carry the last of them).
		if r.finishing(p) {
			return p81Variant(rbPage, "finishing-up")
		}
		return p81Variant(rbPage, "handing-in-some-bones")
	}
	if has(func(b rbBone) int { return b.raw }) {
		return p81Variant(rbPage, "trying-to-hand-in-unclean-bones")
	}
	if has(func(b rbBone) int { return b.vinegar }) {
		return p81Variant(rbPage, "trying-to-hand-in-a-bone-while-its-in-a-pot-of-vinegar")
	}
	return p81Variant(rbPage, "before-having-any-bones")
}

func (r *ragAndBoneManI) fortunatoVariant(p *game.Player, stage int) *plugins.NpcDialogueVariantChoice {
	if stage >= rbStageComplete {
		return p81Variant(rbPage, "standard-dialogue-after-rag-and-bone-man-i")
	}
	if stage < rbStageStarted {
		return nil
	}
	if p81Attr(p, rbVinegarAskedAttr) == 0 {
		p.SetAttribute(rbVinegarAskedAttr, 1)
		return p81Variant(rbPage, "getting-the-vinegar")
	}
	return p81Variant(rbPage, "getting-the-vinegar-need-more-vinegar")
}

func (r *ragAndBoneManI) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	stage := r.quest.GetStage(ctx.Player)
	switch ctx.NpcID {
	case rbOddOldManNPCID:
		return r.oddOldManVariant(ctx.Player, stage)
	case rbFortunatoNPCID:
		return r.fortunatoVariant(ctx.Player, stage)
	}
	return nil
}

func (r *ragAndBoneManI) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != rbOddOldManNPCID || event.Hook != rbStartHook {
		return
	}
	if r.quest.GetStage(event.Player) < rbStageStarted {
		p := event.Player
		p.SetAttribute(rbDeclinedAttr, 0)
		p.SetAttribute(rbHandedAttr, 0)
		p.SetAttribute(rbVinegarAskedAttr, 0)
		p.SetAttribute(rbBoilerAttr, 0)
		r.quest.SetStage(p, rbStageStarted)
	}
}

func (r *ragAndBoneManI) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == rbOddOldManNPCID &&
		r.quest.GetStage(event.Player) < rbStageStarted &&
		event.Option == "No" {
		event.Player.SetAttribute(rbDeclinedAttr, 1)
	}
}

// handInBones consumes one cleaned bone of each missing
// type held.
func (r *ragAndBoneManI) handInBones(p *game.Player) {
	handed := r.handed(p)
	for _, bone := range rbBones {
		if handed&bone.bit == 0 && r.held(p, bone.cleaned) {
			p81Delete(p, bone.cleaned, 1)
			handed |= bone.bit
		}
	}
	p.SetAttribute(rbHandedAttr, handed)
}

func rbRunDownBit(text string) int {
	for _, bone := range rbBones {
		if strings.HasPrefix(text, bone.runDown) ||
			strings.HasPrefix(text, bone.runDown2) {
			return bone.bit
		}
	}
	return 0
}

// handleLine skips the handed-in bones' run-down lines
// and runs the hand-in on its line.
func (r *ragAndBoneManI) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != rbOddOldManNPCID {
		return
	}
	p, text := event.Player, event.Text
	r.mu.Lock()
	pending := r.pendingSkips[p]
	r.mu.Unlock()
	if pending != 0 {
		if strings.HasPrefix(text, "Mumblemumble") {
			event.Skip = true
			r.mu.Lock()
			delete(r.pendingSkips, p)
			r.mu.Unlock()
			return
		}
		if rbRunDownBit(text) == pending {
			event.Skip = true
			return
		}
		r.mu.Lock()
		delete(r.pendingSkips, p)
		r.mu.Unlock()
	}
	if bit := rbRunDownBit(text); bit != 0 && r.handed(p)&bit != 0 {
		event.Skip = true
		r.mu.Lock()
		r.pendingSkips[p] = bit
		r.mu.Unlock()
		return
	}
	if strings.HasPrefix(text, "Wonderful! I'll put this with the rest.") ||
		strings.HasPrefix(text, "That's the last of them!") {
		r.handInBones(p)
	}
}

func (r *ragAndBoneManI) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p, npcID, stepID := event.Player, event.NPCID, event.StepID
	if stepID == rbCompleteActionID && npcID == rbOddOldManNPCID {
		if r.handed(p) != rbAllHanded || r.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		event.End = true
		r.quest.Complete(p, CompleteOptions{})
		return
	}
	if rbWineShopStepIDs[stepID] && npcID == rbFortunatoNPCID {
		event.Handled = true
		event.End = true
		// The conversation closes first (the interface
		// removal is sent right after this step), so the
		// shop opens a tick later.
		scheduleLater(r.rt, 1, func() {
			if !p.IsRegistered() || r.api == nil || r.api.Core() == nil {
				return
			}
			if manager := r.api.Core().ShopManager(); manager != nil {
				manager.Open(p, rbWineShopID, true)
			}
		})
	}
}

// handleItemOnItem: a jug of vinegar into a pot, and a
// raw bone into the pot of vinegar.
func (r *ragAndBoneManI) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	used, with := event.UsedItemID, event.UsedWithItemID
	if (used == rbJugOfVinegarID && with == rbPotItemID) ||
		(used == rbPotItemID && with == rbJugOfVinegarID) {
		event.Handled = true
		p81Delete(p, rbJugOfVinegarID, 1)
		p81Delete(p, rbPotItemID, 1)
		p81Give(p, rbPotOfVinegarID, 1)
		return
	}
	var bone *rbBone
	if with == rbPotOfVinegarID {
		bone = rbBoneByRaw(used)
	} else if used == rbPotOfVinegarID {
		bone = rbBoneByRaw(with)
	}
	if bone == nil {
		return
	}
	event.Handled = true
	p81Delete(p, bone.raw, 1)
	p81Delete(p, rbPotOfVinegarID, 1)
	p81Give(p, bone.vinegar, 1)
}

func (r *ragAndBoneManI) boiler(p *game.Player) *rbBoiler {
	r.mu.Lock()
	defer r.mu.Unlock()
	boiler := r.boilers[p]
	if boiler == nil {
		boiler = &rbBoiler{state: rbBoilerEmpty}
		r.boilers[p] = boiler
	}
	return boiler
}

func (r *ragAndBoneManI) showBoiler(p *game.Player, state int) {
	boiler := r.boiler(p)
	r.mu.Lock()
	boiler.state = state
	r.mu.Unlock()
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(rbBoilerVarbit, state)
	}
}

func (r *ragAndBoneManI) finishBoil(p *game.Player) {
	boiler := r.boiler(p)
	r.mu.Lock()
	lit := boiler.state == rbBoilerLit
	r.mu.Unlock()
	if lit {
		r.showBoiler(p, rbBoilerReady)
	}
}

func (r *ragAndBoneManI) isBurnableLogs(p *game.Player, itemID int) bool {
	name := p.ItemName(itemID)
	return rbLogsName.MatchString(name) &&
		!strings.Contains(strings.ToLower(name), "pyre")
}

// handleItemOnBoiler: logs, the vinegar bone, and the
// tinderbox on the pot-boiler.
func (r *ragAndBoneManI) handleItemOnBoiler(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if !rbBoilerObjectIDs[event.ObjectID] {
		return
	}
	p, itemID := event.Player, event.ItemID
	boiler := r.boiler(p)
	r.mu.Lock()
	state := boiler.state
	r.mu.Unlock()
	if r.isBurnableLogs(p, itemID) {
		event.Handled = true
		switch state {
		case rbBoilerEmpty:
			p81Delete(p, itemID, 1)
			r.showBoiler(p, rbBoilerLogs)
		case rbBoilerLogs:
			p.SendMessage("There are already logs in the pot-boiler.")
		default:
			p.SendMessage("There is already a pot in the pot-boiler.")
		}
		return
	}
	if bone := rbBoneByVinegar(itemID); bone != nil {
		event.Handled = true
		switch state {
		case rbBoilerEmpty:
			p.SendMessage("You need to add some logs to the pot-boiler first.")
		case rbBoilerLogs:
			p81Delete(p, itemID, 1)
			r.mu.Lock()
			boiler.bone = bone
			r.mu.Unlock()
			p.SetAttribute(rbBoilerAttr, bone.vinegar)
			r.showBoiler(p, rbBoilerBone)
		default:
			p.SendMessage("There is already a pot in the pot-boiler.")
		}
		return
	}
	if itemID == rbTinderboxID {
		event.Handled = true
		switch state {
		case rbBoilerEmpty, rbBoilerLogs:
			p.SendMessage("You need to put a bone in the pot-boiler first.")
		case rbBoilerBone:
			p.PerformAnimation(rbLightSeq, 0)
			r.showBoiler(p, rbBoilerLit)
			scheduleLater(r.rt, rbBoilTicks, func() {
				if p.IsRegistered() {
					r.finishBoil(p)
				}
			})
		}
	}
}

func (r *ragAndBoneManI) removePot(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	boiler := r.boiler(p)
	r.mu.Lock()
	bone, state := boiler.bone, boiler.state
	r.mu.Unlock()
	if bone == nil || state != rbBoilerBone {
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	r.mu.Lock()
	boiler.bone = nil
	r.mu.Unlock()
	p.SetAttribute(rbBoilerAttr, 0)
	r.showBoiler(p, rbBoilerEmpty)
	p81Give(p, bone.vinegar, 1)
	return true
}

func (r *ragAndBoneManI) removeBone(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	boiler := r.boiler(p)
	r.mu.Lock()
	bone, state := boiler.bone, boiler.state
	r.mu.Unlock()
	if bone == nil || state != rbBoilerReady {
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.SendMessage("You don't have enough inventory space.")
		return true
	}
	r.mu.Lock()
	boiler.bone = nil
	r.mu.Unlock()
	p.SetAttribute(rbBoilerAttr, 0)
	r.showBoiler(p, rbBoilerEmpty)
	p81Give(p, bone.cleaned, 1)
	return true
}

// readWishList: the wish-list on the wall; part II's
// list after completion.
func (r *ragAndBoneManI) readWishList(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	text := "Wish List: Goblin, Bear, Big Frog, Ram, Unicorn, Monkey, Giant Rat, and Giant Bat."
	if r.quest.IsComplete(p) {
		text = "Wish List: Wolf, Bat, Rat, Baby Blue Dragon, Ogre, Jogre, Zogre, Mogre, " +
			"Dagannoth, Snake, Zombie, Werewolf, Moss Giant, Fire Giant, Ice Giant, " +
			"Terrorbird, Ghoul, Troll, Seagull, Undead Cow, Experiment, Rabbit, " +
			"Basilisk, Massive Desert Lizard, Cave Goblin, Vulture and Jackal."
	}
	builder := game.NewDialogueChainBuilder()
	builder.Add(game.NewStatementDialogue(0, text))
	builder.Add(game.NewEndDialogue(1))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(builder)
	}
	return true
}

// answerDrop: the raw bones drop only while the quest
// wants them.
func (r *ragAndBoneManI) answerDrop(payload any) {
	request, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	bone := rbBoneByRaw(request.ItemID)
	if bone == nil {
		return
	}
	p := request.Player
	allowed := r.quest.GetStage(p) == rbStageStarted &&
		r.handed(p)&bone.bit == 0
	request.Allowed = &allowed
}

// handleLogin: the boiler does not survive a relog; a
// pending vinegar bone is refunded.
func (r *ragAndBoneManI) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	boiler := r.boiler(p)
	r.mu.Lock()
	boiler.bone = nil
	r.mu.Unlock()
	r.showBoiler(p, rbBoilerEmpty)
	pending := p81Attr(p, rbBoilerAttr)
	if pending > 0 && p81FreeSlots(p) > 0 {
		p.SetAttribute(rbBoilerAttr, 0)
		p81Give(p, pending, 1)
	}
	r.rt.refreshQuestList(p, false)
}

func registerRagAndBoneManI(rt *runtime, api *plugins.Api) *ragAndBoneManI {
	r := &ragAndBoneManI{
		rt: rt, api: api,
		boilers:      map[*game.Player]*rbBoiler{},
		pendingSkips: map[*game.Player]int{},
	}
	r.quest = rt.registerQuest(api, QuestDef{
		Key:     "rag_and_bone_man_i",
		Name:    rbPage,
		VarpID:  rbVarp,
		HasVarp: true,
		VarpValue: func(stage int, p *game.Player) int {
			switch {
			case stage >= rbStageComplete:
				return rbWireComplete
			case stage >= rbStageStarted:
				return rbWireStarted
			default:
				return 0
			}
		},
		StartedValue:    intPtr(rbStageStarted),
		CompletionValue: intPtr(rbStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillCooking, Amount: 500, Label: "Cooking"},
			{SkillID: game.SkillPrayer, Amount: 500, Label: "Prayer"},
		},
		BuildJournal: r.journal,
		OnReward:     rbReward,
	})
	rt.ragAndBoneManI = r
	for _, key := range []string{rbHandedAttr, rbDeclinedAttr, rbVinegarAskedAttr, rbBoilerAttr} {
		api.PersistAttribute(key, 0)
	}
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnCustomEvent("npc-dialogue:hook", r.handleStartHook)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("npc-dialogue:line", r.handleLine)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-drops:quest-item", r.answerDrop)
	api.OnItemOnItem(r.handleItemOnItem, nil)
	api.OnItemOnObject(r.handleItemOnBoiler, nil)
	api.OnObjectInteractionNamed("Pot-boiler", map[string]plugins.ObjectInteractionHandler{
		"Remove-Pot":  r.removePot,
		"Remove-Bone": r.removeBone,
	})
	api.OnObjectInteractionNamed(rbWishListObjectName, map[string]plugins.ObjectInteractionHandler{
		"Read": r.readWishList,
	})
	api.OnPlayerLogin(r.handleLogin)
	return r
}
