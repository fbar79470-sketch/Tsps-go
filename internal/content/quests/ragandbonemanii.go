package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Rag and Bone Man II (RagAndBoneManII.Quest.js, 558
// lines, members). The words come from the "Rag and
// Bone Man II" transcript page and, for the start and
// post-quest reclaim/exchange conversations, the "Odd
// Old Man" page. This plugin owns the variant
// selector, the prose-condition answers, the 27-bone
// wish list, the hand-in, the drop gate, the
// vinegar/pot-boiler cleaning chain and the reward.
//
// Durable stages stay 1 started / 2 complete. The
// cache's progress reader reads varp 714 for this
// quest, completing at 6; Rag and Bone Man I uses the
// same varp, so the durable stage maps to the wire as
// 4 started / 6 complete, and while II is unstarted
// the wire follows Rag and Bone Man I (0/1, or 4 once
// I completes). Handed-in bones live in the persisted
// "quest.rag_and_bone_man_ii.bones" attribute bitset
// (one bit per species, in rb2Species order); the
// chosen reward(s) in
// "quest.rag_and_bone_man_ii.rewards" (bit 1 ram skull
// helm, bit 2 bonesack).
//
// Drops: the drop tables list each dirty bone 1/4
// from its monsters while the quest is in progress
// and the bone has not been handed in; this plugin
// answers the tables' quest condition
// ("npc-drops:quest-item"), so nothing drops before
// the quest starts or after it ends and no kill can
// drop the bone twice.
//
// Rewards: 1 quest point, 5,000 Prayer XP, and a
// bonesack and/or a ram skull helm chosen in the
// finishing dialogue. Post-quest replacement and
// exchange branches answer from the reward bits;
// ownership counts inventory, equipment and bank, and
// an exchange removes the item from whichever
// container holds it.
//
// Gaps/approximations (upstream's own, adapted):
// Talk-to is claimed by NPC name once Rag and Bone
// Man I is complete, because part I's variant
// selector always returns its post-quest variant and
// would shadow this quest's branches; the claim
// replays the right page/variant. The claim defers
// while Bone Voyage's Odd Old Man lucky-charm step is
// active. Part I owns the shared pot-boiler state
// machine: this quest loads its vinegar bones into
// that boiler, so both quests use the normal
// put-bone, light, wait, Remove-Pot, Remove-Bone and
// logout-refund lifecycle (a fallback boiler stands
// in only if part I is somehow unregistered). The
// shared Wish-list object's Read is part I's; after
// part I it lists this quest's species. Pot-boiler
// messages are this plugin's wording; the transcript
// has none.

const (
	rb2Page            = "Rag and Bone Man II"
	rb2OddOldManPage   = "Odd Old Man"
	rb2OddOldManName   = "Odd Old Man"
	rb2OddOldManNPCID  = 1259
	rb2PotOfVinegarID  = 7811 // ItemIdentifiers.POT_OF_VINEGAR
	rb2RamSkullHelmID  = 7917 // ItemIdentifiers.RAM_SKULL_HELM
	rb2BonesackID      = 7918 // ItemIdentifiers.BONESACK
	rb2Varp            = 714  // shared with Rag and Bone Man I
	rb2WireStarted     = 4
	rb2WireComplete    = 6
	rb2StageStarted    = 1
	rb2StageComplete   = 2
	rb2PrayerXP        = 5000
	rb2BonesAttr       = "quest.rag_and_bone_man_ii.bones"
	rb2RewardsAttr     = "quest.rag_and_bone_man_ii.rewards"
	rb2RewardHelmBit   = 1 << 0
	rb2RewardSackBit   = 1 << 1
	rb2PartIStageAttr  = "quest.rag_and_bone_man_i.stage"
	rb2PartIComplete   = 2
	rb2BoneVoyageKey   = "bone_voyage"
	rb2BoneVoyagePlan  = 9
	rb2BoneVoyageDone  = 11
	rb2BoneVoyageCharm = "quest.bone_voyage.charm"

	rb2VariantStart     = "talking-to-the-odd-old-man-without-any-bones"
	rb2VariantHandingIn = "handing-in-some-bones"
	rb2VariantUnclean   = "trying-to-hand-in-unclean-bones"
	rb2VariantFinishing = "finishing-up"
	rb2VariantPostQuest = "after-rag-and-bone-man-ii"
	rb2HandInLookLine   = "Great! Let me take a look at them."

	rb2InventoryFullCondID    = "_2B26o"
	rb2HelmActionID           = "xoRC1-"
	rb2BonesackActionID       = "apFl7S"
	rb2BothActionID           = "RB5AF3"
	rb2ReplaceHelmCondID      = "ou_17H"
	rb2ReplaceBonesackCondID  = "_IOmyc"
	rb2ExchangeHelmCondID     = "KTAIdv"
	rb2ExchangeBonesackCondID = "nJ-h1Q"
	rb2OwnsBothCondID         = "h0RXmB"

	rb2ExchangeHelmOption     = "Could I exchange this helm for the bonesack?"
	rb2ExchangeBonesackOption = "Could I exchange this bonesack for the helm?"
	rb2BothBonesackOption     = "Could I have a bonesack as well?"
	rb2BothHelmOption         = "Could I have a helm as well?"
	rb2ExchangeSpaceMessage   = "You need more inventory space to exchange the reward."
	rb2VinegarMessage         = "You put the bone in the pot of vinegar."
)

var rb2CompletionActions = map[string]string{
	rb2HelmActionID:     "helm",
	rb2BonesackActionID: "bonesack",
	rb2BothActionID:     "both",
}

type rb2Species struct {
	label   string
	dirty   int
	vinegar int
	clean   int
	bit     int
}

// The 27 wish-list species in cache id order: the
// dirty bone the monsters drop, and the bone in
// vinegar / polished bone the pot-boiler makes of it
// (dirty, vinegar and clean are consecutive ids).
var rb2SpeciesList = []rb2Species{
	{label: "Wolf bone", dirty: 7830, vinegar: 7831, clean: 7832},
	{label: "Bat wing", dirty: 7833, vinegar: 7834, clean: 7835},
	{label: "Rat bone", dirty: 7836, vinegar: 7837, clean: 7838},
	{label: "Baby dragon bone", dirty: 7839, vinegar: 7840, clean: 7841},
	{label: "Ogre ribs", dirty: 7842, vinegar: 7843, clean: 7844},
	{label: "Jogre bone", dirty: 7845, vinegar: 7846, clean: 7847},
	{label: "Zogre bone", dirty: 7848, vinegar: 7849, clean: 7850},
	{label: "Mogre bone", dirty: 7851, vinegar: 7852, clean: 7853},
	{label: "Dagannoth ribs", dirty: 7857, vinegar: 7858, clean: 7859},
	{label: "Snake spine", dirty: 7860, vinegar: 7861, clean: 7862},
	{label: "Zombie bone", dirty: 7863, vinegar: 7864, clean: 7865},
	{label: "Werewolf bone", dirty: 7866, vinegar: 7867, clean: 7868},
	{label: "Moss giant bone", dirty: 7869, vinegar: 7870, clean: 7871},
	{label: "Fire giant bone", dirty: 7872, vinegar: 7873, clean: 7874},
	{label: "Ice giant ribs", dirty: 7875, vinegar: 7876, clean: 7877},
	{label: "Terrorbird wing", dirty: 7878, vinegar: 7879, clean: 7880},
	{label: "Ghoul bone", dirty: 7881, vinegar: 7882, clean: 7883},
	{label: "Troll bone", dirty: 7884, vinegar: 7885, clean: 7886},
	{label: "Seagull wing", dirty: 7887, vinegar: 7888, clean: 7889},
	{label: "Undead cow ribs", dirty: 7890, vinegar: 7891, clean: 7892},
	{label: "Experiment bone", dirty: 7893, vinegar: 7894, clean: 7895},
	{label: "Rabbit bone", dirty: 7896, vinegar: 7897, clean: 7898},
	{label: "Basilisk bone", dirty: 7899, vinegar: 7900, clean: 7901},
	{label: "Desert lizard bone", dirty: 7902, vinegar: 7903, clean: 7904},
	{label: "Cave goblin skull", dirty: 7905, vinegar: 7906, clean: 7907},
	{label: "Vulture wing", dirty: 7911, vinegar: 7912, clean: 7913},
	{label: "Jackal bone", dirty: 7914, vinegar: 7915, clean: 7916},
}

func init() {
	for i := range rb2SpeciesList {
		rb2SpeciesList[i].bit = 1 << i
	}
}

const rb2AllBonesMask = (1 << 27) - 1

func rb2SpeciesByDirty(itemID int) *rb2Species {
	for i := range rb2SpeciesList {
		if rb2SpeciesList[i].dirty == itemID {
			return &rb2SpeciesList[i]
		}
	}
	return nil
}

func rb2SpeciesByVinegar(itemID int) *rb2Species {
	for i := range rb2SpeciesList {
		if rb2SpeciesList[i].vinegar == itemID {
			return &rb2SpeciesList[i]
		}
	}
	return nil
}

type ragAndBoneManII struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu            sync.Mutex
	rewardChoices map[*game.Player]string
	// pendingHandIn marks players whose current Odd
	// Old Man conversation is one of this quest's
	// hand-ins.
	pendingHandIn map[*game.Player]bool
	// Fallback boiler, used only when part I (the
	// shared boiler's owner) is unregistered.
	fallbackBoilers map[*game.Player]*rbBoiler
}

func (r *ragAndBoneManII) bones(p *game.Player) int { return p81Attr(p, rb2BonesAttr) }

func (r *ragAndBoneManII) hasBit(p *game.Player, bit int) bool {
	return r.bones(p)&bit != 0
}

func (r *ragAndBoneManII) setBit(p *game.Player, bit int) {
	p.SetAttribute(rb2BonesAttr, r.bones(p)|bit)
}

func (r *ragAndBoneManII) rewards(p *game.Player) int { return p81Attr(p, rb2RewardsAttr) }

func (r *ragAndBoneManII) hasReward(p *game.Player, bit int) bool {
	return r.rewards(p)&bit != 0
}

func (r *ragAndBoneManII) questActive(p *game.Player) bool {
	return r.quest.GetStage(p) >= rb2StageStarted && !r.quest.IsComplete(p)
}

func (r *ragAndBoneManII) partIComplete(p *game.Player) bool {
	request := &game.QuestStateRequest{Player: p, Key: "rag_and_bone_man_i"}
	r.api.EmitCustomEvent("quest:is-complete", request)
	if request.Answered && request.Complete {
		return true
	}
	return p81Attr(p, rb2PartIStageAttr) >= rb2PartIComplete
}

// Another registered quest's durable stage, or 0 when
// it is not registered.
func (r *ragAndBoneManII) otherQuestStage(p *game.Player, key string) int {
	request := &game.QuestStageRequest{Player: p, Key: key}
	r.api.EmitCustomEvent("quest:get-stage", request)
	if !request.Answered {
		return 0
	}
	return request.Stage
}

// Bone Voyage owns NPC 1259 while it wants the lucky
// bone charm; its variant selector must run instead
// of this quest's Talk-to transcript.
func (r *ragAndBoneManII) boneVoyageNeedsOddOldMan(p *game.Player) bool {
	stage := r.otherQuestStage(p, rb2BoneVoyageKey)
	if stage < rb2BoneVoyagePlan || stage >= rb2BoneVoyageDone {
		return false
	}
	return p81Attr(p, rb2BoneVoyageCharm) < 2
}

func rb2CarriedOrWorn(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		return true
	}
	if p == nil || p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == itemID {
			return true
		}
	}
	return false
}

func rb2HasItem(p *game.Player, itemID int) bool {
	if rb2CarriedOrWorn(p, itemID) {
		return true
	}
	return p83Owned(p, itemID)
}

// Removes one item from wherever the player owns it;
// true when removed.
func rb2RemoveItem(p *game.Player, itemID int) bool {
	if p81Has(p, itemID, 1) {
		p81Delete(p, itemID, 1)
		return true
	}
	if p.Equipment() != nil {
		for _, item := range p.Equipment().Items() {
			if item.ID() == itemID {
				p.Equipment().DeleteNumber(itemID, 1)
				return true
			}
		}
	}
	for tab := 0; tab < p.BankCount(); tab++ {
		if bank := p.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			bank.DeleteNumber(itemID, 1)
			return true
		}
	}
	return false
}

// Inventory if there is room (or a stack to join),
// else the floor under the player.
func rb2GiveItem(p *game.Player, itemID int) {
	if p81FreeSlots(p) > 0 || p81Has(p, itemID, 1) {
		p81Give(p, itemID, 1)
		return
	}
	p81Drop(p, itemID, 1, p.Location())
}

func (r *ragAndBoneManII) handInBones(p *game.Player) {
	for i := range rb2SpeciesList {
		species := &rb2SpeciesList[i]
		if r.hasBit(p, species.bit) || !p81Has(p, species.clean, 1) {
			continue
		}
		p81Delete(p, species.clean, 1)
		r.setBit(p, species.bit)
	}
}

// Cleaned bones carried that the Odd Old Man still
// needs.
func (r *ragAndBoneManII) readyBoneCount(p *game.Player) int {
	count := 0
	for i := range rb2SpeciesList {
		species := &rb2SpeciesList[i]
		if !r.hasBit(p, species.bit) && p81Has(p, species.clean, 1) {
			count++
		}
	}
	return count
}

func (r *ragAndBoneManII) remainingBoneCount(p *game.Player) int {
	count := 0
	for i := range rb2SpeciesList {
		if !r.hasBit(p, rb2SpeciesList[i].bit) {
			count++
		}
	}
	return count
}

func (r *ragAndBoneManII) carryingUncleanBones(p *game.Player) bool {
	for i := range rb2SpeciesList {
		species := &rb2SpeciesList[i]
		if p81Has(p, species.dirty, 1) || p81Has(p, species.vinegar, 1) {
			return true
		}
	}
	return false
}

func (r *ragAndBoneManII) allBonesHandedIn(p *game.Player) bool {
	return r.bones(p)&rb2AllBonesMask == rb2AllBonesMask
}

// This quest's durable stage on the varp shared with
// Rag and Bone Man I.
func rb2WireValue(stage int, p *game.Player) int {
	if stage >= rb2StageComplete {
		return rb2WireComplete
	}
	if stage >= rb2StageStarted {
		return rb2WireStarted
	}
	previous := p81Attr(p, rb2PartIStageAttr)
	if previous >= rb2PartIComplete {
		return rb2WireStarted
	}
	return previous
}

// Which wish-list variant the current state calls
// for; also starts the quest.
func (r *ragAndBoneManII) wishListVariant(p *game.Player) string {
	if r.quest.IsComplete(p) {
		r.setPendingHandIn(p, false)
		return rb2VariantPostQuest
	}
	if r.quest.GetStage(p) == 0 {
		r.quest.SetStage(p, rb2StageStarted)
		return rb2VariantStart
	}
	if r.allBonesHandedIn(p) {
		r.setPendingHandIn(p, false)
		return rb2VariantFinishing
	}
	if ready := r.readyBoneCount(p); ready > 0 {
		r.setPendingHandIn(p, true)
		if ready == r.remainingBoneCount(p) {
			return rb2VariantFinishing
		}
		return rb2VariantHandingIn
	}
	r.setPendingHandIn(p, false)
	if r.carryingUncleanBones(p) {
		return rb2VariantUnclean
	}
	return rb2VariantStart
}

func (r *ragAndBoneManII) setPendingHandIn(p *game.Player, pending bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if pending {
		r.pendingHandIn[p] = true
	} else {
		delete(r.pendingHandIn, p)
	}
}

func (r *ragAndBoneManII) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil || ctx.NpcID != rb2OddOldManNPCID {
		return nil
	}
	if !r.partIComplete(ctx.Player) {
		return nil
	}
	variant := r.wishListVariant(ctx.Player)
	page := rb2Page
	if variant == rb2VariantPostQuest {
		page = rb2OddOldManPage
	}
	return p81Variant(page, variant)
}

// Claims Talk-to once Rag and Bone Man I is complete:
// its plugin answers every variant request with its
// post-quest conversation, so the II branch has to
// replay the right page/variant itself.
func (r *ragAndBoneManII) talkToOddOldMan(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if !r.partIComplete(p) {
		return false
	}
	if r.boneVoyageNeedsOddOldMan(p) {
		return false
	}
	variant := r.wishListVariant(p)
	page := rb2Page
	if variant == rb2VariantPostQuest {
		page = rb2OddOldManPage
	}
	return r.rt.startTranscript(p, rb2OddOldManNPCID, page, variant, event.NPC)
}

func (r *ragAndBoneManII) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != rb2OddOldManNPCID {
		return nil
	}
	p := event.Player
	switch event.StepID {
	case rb2InventoryFullCondID:
		return p81Answer(p81FreeSlots(p) < 2)
	case rb2ReplaceHelmCondID:
		return p81Answer(r.hasReward(p, rb2RewardHelmBit) && !rb2HasItem(p, rb2RamSkullHelmID))
	case rb2ReplaceBonesackCondID:
		return p81Answer(r.hasReward(p, rb2RewardSackBit) && !rb2HasItem(p, rb2BonesackID))
	case rb2ExchangeHelmCondID:
		return p81Answer(r.hasReward(p, rb2RewardHelmBit) &&
			!r.hasReward(p, rb2RewardSackBit) && rb2HasItem(p, rb2RamSkullHelmID))
	case rb2ExchangeBonesackCondID:
		return p81Answer(r.hasReward(p, rb2RewardSackBit) &&
			!r.hasReward(p, rb2RewardHelmBit) && rb2HasItem(p, rb2BonesackID))
	case rb2OwnsBothCondID:
		return p81Answer(rb2HasItem(p, rb2RamSkullHelmID) && rb2HasItem(p, rb2BonesackID))
	}
	return nil
}

func (r *ragAndBoneManII) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != rb2OddOldManNPCID {
		return
	}
	if event.Text != rb2HandInLookLine || !r.questActive(event.Player) {
		return
	}
	r.mu.Lock()
	pending := r.pendingHandIn[event.Player]
	delete(r.pendingHandIn, event.Player)
	r.mu.Unlock()
	if !pending {
		return
	}
	r.handInBones(event.Player)
}

func (r *ragAndBoneManII) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != rb2OddOldManNPCID {
		return
	}
	choice, ok := rb2CompletionActions[event.StepID]
	if !ok {
		return
	}
	event.Handled = true
	event.End = true
	p := event.Player
	if r.quest.IsComplete(p) || !r.allBonesHandedIn(p) {
		return
	}
	r.mu.Lock()
	r.rewardChoices[p] = choice
	r.mu.Unlock()
	r.quest.Complete(p, CompleteOptions{})
}

// A replacement branch running hands the lost reward
// back.
func (r *ragAndBoneManII) handleConditionEffect(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != rb2OddOldManNPCID {
		return
	}
	p := event.Player
	if !r.quest.IsComplete(p) {
		return
	}
	switch event.StepID {
	case rb2ReplaceHelmCondID:
		if !rb2HasItem(p, rb2RamSkullHelmID) {
			rb2GiveItem(p, rb2RamSkullHelmID)
		}
	case rb2ReplaceBonesackCondID:
		if !rb2HasItem(p, rb2BonesackID) {
			rb2GiveItem(p, rb2BonesackID)
		}
	}
}

func (r *ragAndBoneManII) exchangeReward(p *game.Player, fromItemID, toItemID, rewardBits int) bool {
	fromCarried := p81Has(p, fromItemID, 1)
	if !fromCarried && p81FreeSlots(p) <= 0 {
		p.SendMessage(rb2ExchangeSpaceMessage)
		return false
	}
	if !rb2RemoveItem(p, fromItemID) {
		return false
	}
	before := 0
	if p.Inventory() != nil {
		before = p.Inventory().GetAmount(toItemID)
	}
	p81Give(p, toItemID, 1)
	if p.Inventory() == nil || p.Inventory().GetAmount(toItemID) == before {
		// Preserve the original reward if capacity
		// changes between preflight and receipt.
		rb2GiveItem(p, fromItemID)
		p.SendMessage(rb2ExchangeSpaceMessage)
		return false
	}
	p.SetAttribute(rb2RewardsAttr, rewardBits)
	return true
}

func (r *ragAndBoneManII) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != rb2OddOldManNPCID {
		return
	}
	p := event.Player
	if !r.quest.IsComplete(p) {
		return
	}
	switch event.Option {
	case rb2ExchangeHelmOption:
		r.exchangeReward(p, rb2RamSkullHelmID, rb2BonesackID, rb2RewardSackBit)
	case rb2ExchangeBonesackOption:
		r.exchangeReward(p, rb2BonesackID, rb2RamSkullHelmID, rb2RewardHelmBit)
	case rb2BothBonesackOption:
		if !rb2HasItem(p, rb2BonesackID) {
			rb2GiveItem(p, rb2BonesackID)
		}
		p.SetAttribute(rb2RewardsAttr, r.rewards(p)|rb2RewardSackBit)
	case rb2BothHelmOption:
		if !rb2HasItem(p, rb2RamSkullHelmID) {
			rb2GiveItem(p, rb2RamSkullHelmID)
		}
		p.SetAttribute(rb2RewardsAttr, r.rewards(p)|rb2RewardHelmBit)
	}
}

// The drop tables mark each dirty bone row with the
// wiki's quest condition; this answers it, so the
// bone drops while Rag and Bone Man II is in progress
// and still wants that species.
func (r *ragAndBoneManII) handleQuestItem(payload any) {
	request, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	species := rb2SpeciesByDirty(request.ItemID)
	if species == nil {
		return
	}
	allowed := r.questActive(request.Player) && !r.hasBit(request.Player, species.bit)
	request.Allowed = &allowed
}

func (r *ragAndBoneManII) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	species := rb2SpeciesByDirty(event.UsedItemID)
	if species == nil {
		species = rb2SpeciesByDirty(event.UsedWithItemID)
	}
	if species == nil {
		return
	}
	otherItemID := event.UsedWithItemID
	if event.UsedWithItemID == species.dirty {
		otherItemID = event.UsedItemID
	}
	if otherItemID != rb2PotOfVinegarID {
		return
	}
	p := event.Player
	if !p81Has(p, species.dirty, 1) || !p81Has(p, rb2PotOfVinegarID, 1) {
		return
	}
	event.Handled = true
	p81Delete(p, species.dirty, 1)
	p81Delete(p, rb2PotOfVinegarID, 1)
	p81Give(p, species.vinegar, 1)
	p.SendMessage(rb2VinegarMessage)
}

// ---- pot-boiler ----

// The first quest's boiler handler owns logs,
// tinderbox, timer, Remove-Pot and Remove-Bone; this
// loads a part II vinegar bone into that boiler. The
// fallback path below only runs when part I is
// unregistered.
func (r *ragAndBoneManII) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !rbBoilerObjectIDs[event.ObjectID] {
		return
	}
	p := event.Player
	if species := rb2SpeciesByVinegar(event.ItemID); species != nil {
		if !r.questActive(p) {
			return
		}
		event.Handled = true
		r.loadVinegarBone(p, species)
		return
	}
	if r.rt.ragAndBoneManI != nil {
		return // part I answers logs and the tinderbox
	}
	r.fallbackBoilerUse(event)
}

func (r *ragAndBoneManII) loadVinegarBone(p *game.Player, species *rb2Species) {
	bone := &rbBone{raw: species.dirty, vinegar: species.vinegar, cleaned: species.clean}
	if partI := r.rt.ragAndBoneManI; partI != nil {
		boiler := partI.boiler(p)
		partI.mu.Lock()
		state := boiler.state
		partI.mu.Unlock()
		switch state {
		case rbBoilerEmpty:
			p.SendMessage("You need to add some logs to the pot-boiler first.")
		case rbBoilerLogs:
			p81Delete(p, species.vinegar, 1)
			partI.mu.Lock()
			boiler.bone = bone
			partI.mu.Unlock()
			p.SetAttribute(rbBoilerAttr, species.vinegar)
			partI.showBoiler(p, rbBoilerBone)
		default:
			p.SendMessage("There is already a pot in the pot-boiler.")
		}
		return
	}
	boiler := r.fallbackBoiler(p)
	r.mu.Lock()
	state := boiler.state
	r.mu.Unlock()
	switch state {
	case rbBoilerEmpty:
		p.SendMessage("You need to add some logs to the pot-boiler first.")
	case rbBoilerLogs:
		p81Delete(p, species.vinegar, 1)
		r.mu.Lock()
		boiler.bone = bone
		r.mu.Unlock()
		p.SetAttribute(rbBoilerAttr, species.vinegar)
		r.showFallbackBoiler(p, rbBoilerBone)
	default:
		p.SendMessage("There is already a pot in the pot-boiler.")
	}
}

func (r *ragAndBoneManII) fallbackBoiler(p *game.Player) *rbBoiler {
	r.mu.Lock()
	defer r.mu.Unlock()
	boiler := r.fallbackBoilers[p]
	if boiler == nil {
		boiler = &rbBoiler{state: rbBoilerEmpty}
		r.fallbackBoilers[p] = boiler
	}
	return boiler
}

func (r *ragAndBoneManII) showFallbackBoiler(p *game.Player, state int) {
	boiler := r.fallbackBoiler(p)
	r.mu.Lock()
	boiler.state = state
	r.mu.Unlock()
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(rbBoilerVarbit, state)
	}
}

// Logs and the tinderbox for the fallback boiler,
// mirroring part I's handler.
func (r *ragAndBoneManII) fallbackBoilerUse(event *plugins.ItemOnObjectEvent) {
	p, itemID := event.Player, event.ItemID
	boiler := r.fallbackBoiler(p)
	r.mu.Lock()
	state := boiler.state
	r.mu.Unlock()
	{
		// Burnable-logs test, as part I's (by name,
		// pyre excluded).
		name := p.ItemName(itemID)
		if rbLogsName.MatchString(name) &&
			!strings.Contains(strings.ToLower(name), "pyre") {
			event.Handled = true
			switch state {
			case rbBoilerEmpty:
				p81Delete(p, itemID, 1)
				r.showFallbackBoiler(p, rbBoilerLogs)
			case rbBoilerLogs:
				p.SendMessage("There are already logs in the pot-boiler.")
			default:
				p.SendMessage("There is already a pot in the pot-boiler.")
			}
			return
		}
	}
	if itemID == rbTinderboxID {
		event.Handled = true
		switch state {
		case rbBoilerEmpty, rbBoilerLogs:
			p.SendMessage("You need to put a bone in the pot-boiler first.")
		case rbBoilerBone:
			p.PerformAnimation(rbLightSeq, 0)
			r.showFallbackBoiler(p, rbBoilerLit)
			scheduleLater(r.rt, rbBoilTicks, func() {
				if !p.IsRegistered() {
					return
				}
				boiler := r.fallbackBoiler(p)
				r.mu.Lock()
				lit := boiler.state == rbBoilerLit
				r.mu.Unlock()
				if lit {
					r.showFallbackBoiler(p, rbBoilerReady)
				}
			})
		}
	}
}

// Remove-Pot / Remove-Bone for the fallback boiler.
// With part I registered these return false and part
// I's handlers (which claim every click) serve both
// quests' bones.
func (r *ragAndBoneManII) removePot(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || r.rt.ragAndBoneManI != nil {
		return false
	}
	p := event.Player
	boiler := r.fallbackBoiler(p)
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
	r.showFallbackBoiler(p, rbBoilerEmpty)
	p81Give(p, bone.vinegar, 1)
	return true
}

func (r *ragAndBoneManII) removeBone(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || r.rt.ragAndBoneManI != nil {
		return false
	}
	p := event.Player
	boiler := r.fallbackBoiler(p)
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
	r.showFallbackBoiler(p, rbBoilerEmpty)
	p81Give(p, bone.cleaned, 1)
	return true
}

func (r *ragAndBoneManII) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if q.IsComplete(p) {
		return []string{
			"<str>I collected every bone on the Odd Old Man's wish list</str>",
			"<str>and he added them to his museum collection.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	}
	if stage >= rb2StageStarted {
		lines := []string{
			"The <col=800000>Odd Old Man</col> gave me a wish list of",
			"bones he needs for his museum collection:",
			"",
		}
		for i := range rb2SpeciesList {
			species := &rb2SpeciesList[i]
			if r.hasBit(p, species.bit) {
				lines = append(lines, "<str>"+species.label+"</str>")
			} else {
				lines = append(lines, species.label)
			}
		}
		return append(lines, "", "I should clean the bones in his pot-boiler and", "bring them back to him.")
	}
	return []string{
		"I can start this quest by talking to the",
		"<col=800000>Odd Old Man</col> by the Limestone Mine",
		"north-east of <col=800000>Varrock</col>.",
		"",
		"I must have completed <col=800000>Rag and Bone Man I</col>.",
	}
}

func (r *ragAndBoneManII) grantRewards(p *game.Player, q *Quest, opts CompleteOptions) {
	r.mu.Lock()
	choice, ok := r.rewardChoices[p]
	delete(r.rewardChoices, p)
	r.mu.Unlock()
	if !ok {
		choice = "bonesack"
	}
	rewardBits := 0
	if choice == "helm" || choice == "both" {
		rb2GiveItem(p, rb2RamSkullHelmID)
		rewardBits |= rb2RewardHelmBit
	}
	if choice == "bonesack" || choice == "both" {
		rb2GiveItem(p, rb2BonesackID)
		rewardBits |= rb2RewardSackBit
	}
	p.SetAttribute(rb2RewardsAttr, rewardBits)
	// Upstream grants the Prayer XP unconditionally.
	p.Skills().AddExperiences(game.SkillPrayer, rb2PrayerXP)
}

func (r *ragAndBoneManII) completionScrollItemID(p *game.Player) (int, bool) {
	if r.hasReward(p, rb2RewardHelmBit) {
		return rb2RamSkullHelmID, true
	}
	return rb2BonesackID, true
}

func (r *ragAndBoneManII) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Part I's login refunds a pending vinegar bone
	// (either quest's) and resets the boiler; only
	// the fallback boiler needs it here.
	if r.rt.ragAndBoneManI == nil {
		boiler := r.fallbackBoiler(p)
		r.mu.Lock()
		boiler.bone = nil
		r.mu.Unlock()
		r.showFallbackBoiler(p, rbBoilerEmpty)
		if pending := p81Attr(p, rbBoilerAttr); pending > 0 && p81FreeSlots(p) > 0 {
			p.SetAttribute(rbBoilerAttr, 0)
			p81Give(p, pending, 1)
		}
	}
	r.rt.refreshQuestList(p, false)
}

func registerRagAndBoneManII(rt *runtime, api *plugins.Api) *ragAndBoneManII {
	r := &ragAndBoneManII{
		rt: rt, api: api,
		rewardChoices:   map[*game.Player]string{},
		pendingHandIn:   map[*game.Player]bool{},
		fallbackBoilers: map[*game.Player]*rbBoiler{},
	}
	api.PersistAttribute(rb2BonesAttr, 0)
	api.PersistAttribute(rb2RewardsAttr, 0)
	r.quest = rt.registerQuest(api, QuestDef{
		Key:             "rag_and_bone_man_ii",
		Name:            rb2Page,
		VarpID:          rb2Varp,
		HasVarp:         true,
		VarpValue:       rb2WireValue,
		StartedValue:    intPtr(rb2StageStarted),
		CompletionValue: intPtr(rb2StageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: rb2PrayerXP, Label: "Prayer"},
		},
		ScrollItemFunc:  r.completionScrollItemID,
		RewardItemLabel: "A bonesack or ram skull helm",
		BuildJournal:    r.journal,
		OnReward:        r.grantRewards,
	})
	api.OnNpcDialogueVariant(r.selectVariant)
	api.OnNpcDialogueCondition(r.answerCondition)
	api.OnNpcInteraction(rb2OddOldManName, map[string]plugins.NpcInteractionHandler{
		"Talk-to": r.talkToOddOldMan,
	})
	api.OnCustomEvent("npc-dialogue:line", r.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", r.handleAction)
	api.OnCustomEvent("npc-dialogue:condition", r.handleConditionEffect)
	api.OnCustomEvent("npc-dialogue:choice", r.handleChoice)
	api.OnCustomEvent("npc-drops:quest-item", r.handleQuestItem)
	api.OnItemOnItem(r.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(r.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnObjectInteractionNamed("Pot-boiler", map[string]plugins.ObjectInteractionHandler{
		"Remove-Pot":  r.removePot,
		"Remove-Bone": r.removeBone,
	})
	api.OnPlayerLogin(r.handleLogin)
	return r
}
