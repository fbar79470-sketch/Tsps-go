package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Bear Your Soul (BearYourSoul.Quest.js, 330 lines,
// miniquest). Speech is the generated "Aretha" and
// "Key Master" transcripts; this plugin finds/reads
// "The Journey of Souls" in the Arceuus Library,
// answers Aretha's prose conditions, patches in the
// wiki's post-recovery branch the generated page
// lacks, digs up the damaged soul bearer in the
// Arceuus church crypt and has the Key Master repair
// it.
//
// Stages (varbit 5078 "arceuus_soulbearer_story",
// bits 30-31 of varp 695; cache quest row 5 completes
// at 3): 0 not started, 1 book read, 2 Aretha gave
// the directions, 3 complete. No quest points; the
// soul bearer is handed over in the repair box, with
// no completion jingle, scroll or chat line, as
// upstream.
//
// Approximations (upstream's own): OSRS pins the book
// to one random Arceuus Library shelf; any shelf
// there finds it while unread, yielding to the
// library activity's shelf claim when it is loaded.
// Digging is scoped to the crypt area rather than a
// single tile, matching the wiki's "dig anywhere".
// Login replay is the runtime's varbit send; the
// quest itself registers no login hook upstream.

const (
	bysVarp           = 695
	bysVarbit         = 5078 // arceuus_soulbearer_story
	bysStageBookRead  = 1
	bysStageStarted   = 2
	bysStageComplete  = 3
	bysArethaNPCID    = 7042  // NpcIdentifiers.ARETHA
	bysKeyMasterNPCID = 12599 // NpcIdentifiers.KEY_MASTER
	bysSoulJourneyID  = 19637 // ItemIdentifiers.SOUL_JOURNEY
	bysDamagedBearer  = 19636 // ItemIdentifiers.DAMAGED_SOUL_BEARER
	bysSoulBearerID   = 19634 // ItemIdentifiers.SOUL_BEARER
	bysSpadeID        = 952   // ItemIdentifiers.SPADE
	bysSearchAnim     = 832   // human_pickuptable
	bysDigAnim        = 830   // human_dig
	bysDigSound       = 1470
	bysRepairSound    = 1595

	bysKeyMasterPage    = "Key Master"
	bysRepairVariant    = "during-bear-your-soul"
	bysRepairActionID   = "VKnY1K"
	bysBookTitle        = "The Journey of Souls"
	bysBookFoundMessage = "You find:<br><col=00007f>The Journey of Souls, by Aretha.</col><br>You take a copy."
	bysBookReadMessage  = "The book referred to an artefact being buried in Kourend, but the author did not specify where it was buried. Maybe you could persuade her to change her mind."
	bysBearerFound      = "You have found the soul bearer."
	bysBearerAlready    = "You have already found the soul bearer."
	bysRepairedLine     = "I got it repaired by the Key Master"
	bysReminderLine     = "Use it carefully, traveller"
)

// The Arceuus Library shelves (the ones Depths of
// Despair also searches) and the open centre of the
// Arceuus church; Quest Helper digs at (1699, 3794, 0).
var (
	bysLibraryZone = k132aZone{minX: 1600, maxX: 1665, minY: 3780, maxY: 3835, levels: []int{0, 1, 2}}
	bysCryptZone   = k132aZone{minX: 1690, maxX: 1708, minY: 3784, maxY: 3804, levels: []int{0}}
)

type bearYourSoul struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func bysOwnsDamaged(p *game.Player) bool { return p83Owned(p, bysDamagedBearer) }
func bysOwnsBearer(p *game.Player) bool  { return p83Owned(p, bysSoulBearerID) }

func (b *bearYourSoul) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= bysStageComplete {
		return []string{
			"<str>I read 'The Journey of Souls' and spoke to Aretha at the Soul Altar.</str>",
			"<str>I dug up the damaged soul bearer in the Arceuus church crypt.</str>",
			"<str>The Key Master repaired it into a soul bearer.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	}
	if bysOwnsDamaged(p) {
		return []string{
			"I found the <col=800000>damaged soul bearer</col> in the crypt.",
			"I should take it to the <col=800000>Key Master</col> in Cerberus' Lair",
			"beneath Taverley for repair.",
		}
	}
	if stage >= bysStageStarted {
		return []string{
			"Aretha told me the soul bearer is buried in the crypt of the",
			"<col=800000>Arceuus church</col>. I should dig there with a spade.",
		}
	}
	if stage >= bysStageBookRead {
		return []string{
			"I've read <col=800000>The Journey of Souls</col>.",
			"I should speak to <col=800000>Aretha</col> at the Soul Altar.",
		}
	}
	return []string{
		"I can start this miniquest by reading the",
		"<col=800000>Journey of Souls</col> book, which can be found in the",
		"<col=800000>Arceuus Library</col>.",
	}
}

// Any Arceuus Library shelf hands over the unread
// book (see the module note).
func (b *bearYourSoul) searchBookshelf(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Handled {
		return false
	}
	p := event.Player
	location := event.Location
	if location == (game.Location{}) {
		location = p.Location()
	}
	if !bysLibraryZone.contains(location) {
		return false
	}
	if b.quest.GetStage(p) != 0 || p83Owned(p, bysSoulJourneyID) {
		return false
	}
	// The Kourend Library activity owns its randomised
	// shelf layout; yield to it when loaded.
	claim := map[string]any{"player": p, "location": location, "handled": false}
	b.api.EmitCustomEvent("arceuus-library:shelf-claim", claim)
	if handled, _ := claim["handled"].(bool); handled {
		return false
	}
	p.PerformAnimation(bysSearchAnim, 0)
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.Inventory().Full()
		event.Handled = true
		return true
	}
	// Live plays the search on this tick, then sends
	// the inventory add and the item box together on
	// the next.
	scheduleLater(b.rt, 1, func() {
		if !p.IsRegistered() {
			return
		}
		p81Give(p, bysSoulJourneyID, 1)
		p83ItemStatement(p, bysSoulJourneyID, bysBookFoundMessage)
	})
	event.Handled = true
	return true
}

func (b *bearYourSoul) readBook(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != bysSoulJourneyID {
		return false
	}
	if !strings.Contains(strings.ToLower(event.Option), "read") {
		return false
	}
	p := event.Player
	if !p81Has(p, bysSoulJourneyID, 1) {
		return false
	}
	b.rt.openBook(p, bysBookTitle, bysBookPages, func() { b.finishReadingBook(p) })
	event.Handled = true
	return true
}

// Live moves the stage and shows the hint only once
// the book is closed.
func (b *bearYourSoul) finishReadingBook(p *game.Player) {
	if b.quest.GetStage(p) != 0 {
		return
	}
	b.quest.SetStage(p, bysStageBookRead)
	p83ItemStatement(p, bysSoulJourneyID, bysBookReadMessage)
}

func (b *bearYourSoul) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || event.NpcID != bysArethaNPCID {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	switch {
	case strings.Contains(value, "not yet found the soul bearer"):
		// Still askable after the directions (stage 2)
		// until the bearer is dug up.
		return p81Answer(b.quest.GetStage(p) >= bysStageBookRead &&
			!bysOwnsDamaged(p) && !b.quest.IsComplete(p))
	case strings.Contains(value, "started/completed the bear your soul miniquest"):
		return p81Answer(bysOwnsDamaged(p) || b.quest.IsComplete(p))
	}
	return nil
}

// The wiki's post-recovery branch is missing from the
// generated transcript. Replace the repaired-bearer
// line with the damaged-bearer one and add the rest
// of that section after the first reply. The stage
// also moves 1 -> 2 on the directions line.
func (b *bearYourSoul) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != bysArethaNPCID {
		return
	}
	p := event.Player
	// Live moves 1 -> 2 after the Key Master line,
	// just before this one.
	if b.quest.GetStage(p) == bysStageBookRead &&
		strings.Contains(event.Text, "Now, we buried the artefact") {
		event.Before = func() {
			if b.quest.GetStage(p) == bysStageBookRead {
				b.quest.SetStage(p, bysStageStarted)
			}
		}
		return
	}
	if !bysOwnsDamaged(p) {
		return
	}
	if strings.Contains(event.Text, bysRepairedLine) {
		event.Text = "About the soul bearer... I've dug it up, but it's damaged."
		return
	}
	if strings.Contains(event.Text, bysReminderLine) {
		event.Text = "This should be of no surprise to you, adventurer, if you paid attention to my book. Indeed, I even spoke of this matter when I first told you where the artefact was buried."
		event.After = func() { b.playDamagedBearerReminder(p) }
	}
}

func (b *bearYourSoul) playDamagedBearerReminder(p *game.Player) {
	p85Play(p, []p85Step{
		p85NPC(bysArethaNPCID, "Although the Elders of Arceuus never had the knowledge to repair it, I told you of one who may be able to help."),
		p85NPC(bysArethaNPCID, "I spoke of the Key Master, he who watches over the cave of the three-headed Guardian of the River. He has been there for countless years, and will have absorbed power from the River in that time."),
		p85Player("Oh yes, I see."),
	})
}

func (b *bearYourSoul) digForBearer(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil || event.ItemID != bysSpadeID {
		return false
	}
	if strings.ToLower(event.Option) != "dig" {
		return false
	}
	p := event.Player
	if !bysCryptZone.contains(p.Location()) {
		return false
	}
	if b.quest.GetStage(p) < bysStageStarted {
		return false
	}
	if bysOwnsDamaged(p) || bysOwnsBearer(p) {
		p.SendMessage(bysBearerAlready)
		event.Handled = true
		return true
	}
	if p.Inventory() != nil && p.Inventory().IsFull() {
		p.Inventory().Full()
		event.Handled = true
		return true
	}
	p.PerformAnimation(bysDigAnim, 0)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(bysDigSound, 1, 0)
	}
	p81Give(p, bysDamagedBearer, 1)
	p83ItemStatement(p, bysDamagedBearer, bysBearerFound)
	event.Handled = true
	return true
}

func (b *bearYourSoul) talkToKeyMaster(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	p := event.Player
	if b.quest.GetStage(p) < bysStageStarted || !p81Has(p, bysDamagedBearer, 1) {
		return false
	}
	return b.rt.startTranscript(p, bysKeyMasterNPCID, bysKeyMasterPage, bysRepairVariant, event.NPC)
}

func (b *bearYourSoul) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID != bysKeyMasterNPCID || event.StepID != bysRepairActionID {
		return
	}
	p := event.Player
	if !p81Has(p, bysDamagedBearer, 1) {
		event.Handled = true
		event.End = true
		return
	}
	before := p.Inventory().GetAmount(bysDamagedBearer)
	p81Delete(p, bysDamagedBearer, 1)
	if p.Inventory().GetAmount(bysDamagedBearer) == before {
		event.Handled = true
		event.End = true
		return
	}
	p81Give(p, bysSoulBearerID, 1)
	// Live sends only the repair sound and item box
	// here; the completion jingle, scroll and
	// "Congratulations" line are not part of this
	// miniquest.
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(bysRepairSound, 1, 0)
	}
	event.Box = &game.NpcDialogueBox{Items: []int{bysSoulBearerID}}
	no := false
	b.quest.Complete(p, CompleteOptions{Scroll: &no, Announce: &no})
}

func registerBearYourSoul(rt *runtime, api *plugins.Api) *bearYourSoul {
	b := &bearYourSoul{rt: rt, api: api}
	b.quest = rt.registerQuest(api, QuestDef{
		Key:             "bear_your_soul",
		Name:            "Bear Your Soul",
		VarpID:          bysVarp,
		VarbitID:        bysVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(bysStageBookRead),
		CompletionValue: intPtr(bysStageComplete),
		QuestPoints:     0,
		ScrollItemID:    intPtr(bysSoulBearerID),
		RewardItemLabel: "Soul bearer",
		BuildJournal:    b.journal,
	})
	api.OnObjectInteractionNamed("Bookshelf", map[string]plugins.ObjectInteractionHandler{
		"Search": b.searchBookshelf,
	})
	api.OnItemActionNamed("Soul Journey", map[string]plugins.ItemActionHandler{
		"Read": b.readBook,
	}, nil)
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": b.digForBearer,
	}, nil)
	api.OnNpcInteraction("Key Master", map[string]plugins.NpcInteractionHandler{
		"Talk-to": b.talkToKeyMaster,
	})
	api.OnNpcDialogueCondition(b.answerCondition)
	api.OnCustomEvent("npc-dialogue:line", b.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", b.handleDialogueAction)
	return b
}
