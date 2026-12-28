package quests

import (
	"reflect"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// The Frozen Door (members miniquest, no quest points),
// ported from FrozenDoor.Quest.js (407 lines).
//
// The messenger's five deliveries are the generated
// "Messenger (The Frozen Door)" transcript page; Ashuelot
// Reis's conversations are quest-owned dialogue lines
// played as a hand-built chain (the Barcrawl p85 player),
// and the Important letter is read in the shared book.
// This supplies the messenger scheduling/delivery, the
// letter read that starts the miniquest, the destroyed-
// letter redeliveries, the key-piece drop gate and
// varbits, Ashuelot's talks (first, safe-room, bank menu)
// and the journal.
//
// Stages (varbit 13175 "frozen_door", six bits of varp
// 3264): 1 letter read, 2 key assembled, 3 door unsealed
// (speak to Ashuelot), 10 complete (her first
// conversation has ended). Sibling varbits: 13176-13179
// the four key pieces, 13181 letters destroyed unread
// (three bits), 13182 which Ashuelot is shown (0 outer,
// 1 safe room Talk-to, 2 banking form). Ashuelot is
// 11288 (Talk-to) / 11289 (Talk-to, Bank, Collect) behind
// multi-NPCs 11295/11296; the messenger is 11287 and has
// no options: he is delivered, not clicked.
//
// Nex is unported, so the door/key seams fail closed
// through the custom events upstream names them by: this
// listens for "nex:frozen-key-assembled" and
// "nex:frozen-door-unsealed" (stage moves, story reset)
// and answers "nex:prison-door" (blocked with Ashuelot's
// line until she has departed). Nothing emits them yet,
// so stages 2-3 cannot be reached in play; a player with
// the pre-quest "nex:frozen-door-unlocked" attribute is
// put at the unsealed stage on login, as upstream.
//
// Gaps/seams:
// - The letter's book text is a short paraphrase, not the
//   upstream data file's paragraphs (no verbatim text
//   blocks); the facts it carries are the same.
// - Item ids are the cache ids from the identifier table
//   (letter 26366, pieces 26358/26360/26362/26364); the
//   quest gameval seam has no "obj" kind to resolve
//   nex_message / nex_frozen_key_* by name.
// - The messenger's occupied check covers underwater,
//   dialogue, combat and the book busy varbit; the
//   open-interface and private-area reads have no Go seam
//   here and are not checked.
// - Ashuelot's menu "collect" emits the upstream
//   open_interface action shape on npc-dialogue:action;
//   no Go handler opens the GE collection box from it yet
//   (the Collect click option is left to the GE plugin).

const (
	fzdQuestVarbit     = 13175
	fzdDestroyedVarbit = 13181
	fzdStoryVarbit     = 13182
	fzdBusyVarbit      = 12393 // the reading pose of a book

	fzdStageLetterRead = 1
	fzdStageKey        = 2
	fzdStageUnsealed   = 3
	fzdStageComplete   = 10

	fzdStoryOuter    = 0 // Ashuelot waits at the door; prison closed
	fzdStoryDeparted = 1 // she is in the safe room (Talk-to)
	fzdStoryBanking  = 2 // after the safe-room talk she banks

	fzdLetterItem    = 26366 // nex_message
	fzdMessengerNPC  = 11287 // nex_messenger
	fzdAshuelotNPC   = 11288 // nex_story_npc_1op
	fzdAshuelotBank  = 11289 // nex_story_npc_3op
	fzdMaxDestroyed  = 7     // varbit 13181 is three bits
	fzdMessengerStay = 150   // ticks before he leaves alone

	fzdLetterAttribute    = "frozen-door:letter"
	fzdDestroyedAttribute = "frozen-door:destroyed"
	fzdStoryAttribute     = "frozen-door:story"
	fzdPiecesAttribute    = "frozen-door:pieces"
	fzdUnlockedAttribute  = "nex:frozen-door-unlocked"

	fzdMessengerPage = "Messenger (The Frozen Door)"
	fzdStartMessage  = "You've started a new quest: <col=081190>The Frozen Door</col>"
)

// fzdGods are the key pieces in upstream's order, with
// their item ids and piece varbits (13176-13179).
var fzdGods = []string{"armadyl", "bandos", "zamorak", "saradomin"}

var fzdPieceItems = map[string]int{
	"armadyl": 26358, "bandos": 26360, "zamorak": 26362, "saradomin": 26364,
}

var fzdPieceVarbits = map[string]int{
	"armadyl": 13176, "bandos": 13177, "zamorak": 13178, "saradomin": 13179,
}

var fzdMessengerVariants = []string{
	"standard-dialogue-the-first-delivery",
	"standard-dialogue-if-the-player-destroys-the-first-letter-without-reading-it",
	"standard-dialogue-if-the-player-destroys-the-second-letter-without-reading-it",
	"standard-dialogue-if-the-player-destroys-the-third-letter-without-reading-it",
	"standard-dialogue-if-the-player-destroys-the-fourth-letter-without-reading-it",
}

// Fossil Island's sea floor: the messenger will no longer
// appear underwater (box [minX maxX minY maxY], plane).
var fzdUnderwaterBox = [4]int{3712, 3839, 10240, 10367}

const fzdUnderwaterPlane = 1

type frozenDoor struct {
	rt         *runtime
	api        *plugins.Api
	quest      *Quest
	pending    map[*game.Player]bool
	messengers map[*game.Player]*game.NPC
}

func (f *frozenDoor) count(p *game.Player, key string) int {
	if n := p81Attr(p, key); n > 0 {
		return n
	}
	return 0
}

func (f *frozenDoor) story(p *game.Player) int {
	return min(fzdStoryBanking, f.count(p, fzdStoryAttribute))
}

func (f *frozenDoor) desertTreasureDone(p *game.Player) bool {
	return k132aQuestComplete(f.rt, p, "desert_treasure_i")
}

func (f *frozenDoor) inProgress(p *game.Player) bool {
	stage := f.quest.GetStage(p)
	return stage >= fzdStageLetterRead && stage < fzdStageComplete
}

func (f *frozenDoor) holdsLetter(p *game.Player) bool {
	return p81Flag(p, fzdLetterAttribute)
}

func (f *frozenDoor) unsealedBefore(p *game.Player) bool {
	return p81Flag(p, fzdUnlockedAttribute)
}

// eligibleForMessenger: a player who opened the door
// before this quest existed has nothing to be told; they
// finish at Ashuelot.
func (f *frozenDoor) eligibleForMessenger(p *game.Player) bool {
	return f.quest.GetStage(p) == 0 && f.desertTreasureDone(p) &&
		!f.holdsLetter(p) && !f.unsealedBefore(p)
}

// ---- the varbits the client reads ----

func (f *frozenDoor) pieceFlags(p *game.Player) map[string]bool {
	flags := map[string]bool{}
	fmpJSONAttr(p, fzdPiecesAttribute, &flags)
	for _, god := range fzdGods {
		if p81Has(p, fzdPieceItems[god], 1) || f.quest.GetStage(p) >= fzdStageKey {
			flags[god] = true
		}
	}
	return flags
}

func (f *frozenDoor) sendState(p *game.Player) {
	flags := f.pieceFlags(p)
	p.SetAttribute(fzdPiecesAttribute, fmpJSONValue(flags))
	for _, god := range fzdGods {
		value := 0
		if flags[god] {
			value = 1
		}
		fmpSendVarbit(p, fzdPieceVarbits[god], value)
	}
	fmpSendVarbit(p, fzdDestroyedVarbit,
		min(fzdMaxDestroyed, f.count(p, fzdDestroyedAttribute)))
	fmpSendVarbit(p, fzdStoryVarbit, f.story(p))
}

func (f *frozenDoor) setStory(p *game.Player, value int) {
	p.SetAttribute(fzdStoryAttribute, value)
	fmpSendVarbit(p, fzdStoryVarbit, value)
}

// ---- the letter and the messenger ----

// fzdLetterParagraphs is the Important letter's content
// in short form: a treasure beneath Trollheim, four
// armies, a frozen door, and a warning to come prepared.
// [player name] is filled per reader.
var fzdLetterParagraphs = []string{
	"Dear [player name],",
	"I have come across some information I think you will find very exciting. I have long admired your work, and I wanted to share this with you.",
	"Deep beneath Trollheim there is an ancient dungeon where four armies are locked in endless battle. Within it is a frozen door, and behind that door lies a treasure unlike any other.",
	"The door is sealed, and opening it will not be easy. You will need to recover the four pieces of its key from the leaders of the four armies. Come well prepared: the dungeon is dangerous, and its inhabitants will not give up their pieces willingly.",
	"Good luck.",
}

// letterLines word-wraps the letter's paragraphs to the
// book's lines, a blank line between them.
func (f *frozenDoor) letterLines(p *game.Player) []string {
	name := p.GetDisplayName()
	if name == "" {
		name = "adventurer"
	}
	var lines []string
	for _, paragraph := range fzdLetterParagraphs {
		for _, part := range strings.Split(
			strings.ReplaceAll(paragraph, "[player name]", name), "\n") {
			line := ""
			for _, word := range strings.Split(part, " ") {
				switch {
				case line != "" && len(line)+1+len(word) > 34:
					lines = append(lines, line)
					line = word
				case line != "":
					line += " " + word
				default:
					line = word
				}
			}
			if line != "" {
				lines = append(lines, line)
			}
		}
		lines = append(lines, "")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func (f *frozenDoor) readLetter(p *game.Player) {
	lines := f.letterLines(p)
	var sides [][]string
	for at := 0; at < len(lines); at += 15 {
		sides = append(sides, lines[at:min(at+15, len(lines))])
	}
	var spreads []BookSpread
	for at := 0; at < len(sides); at += 2 {
		var spread BookSpread
		for side := 0; side < 2 && at+side < len(sides); side++ {
			for _, line := range sides[at+side] {
				spread[side] = append(spread[side], BookLine{Text: line})
			}
		}
		spreads = append(spreads, spread)
	}
	// The letter is read once the reader closes it: that
	// is what starts the miniquest.
	f.rt.openBook(p, "Important letter", bookPagesFromSpreads(spreads),
		func() { f.begin(p) })
}

func (f *frozenDoor) begin(p *game.Player) {
	if f.quest.GetStage(p) != 0 || !f.desertTreasureDone(p) {
		return
	}
	f.quest.SetStage(p, fzdStageLetterRead)
	p.SendMessage(fzdStartMessage)
	f.rt.refreshQuestList(p, false)
}

func (f *frozenDoor) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event.ItemID != fzdLetterItem ||
		!strings.EqualFold(event.Option, "read") {
		return
	}
	event.Handled = true
	f.readLetter(event.Player)
}

// tileBeside is a free tile beside the player, or the
// player's own.
func (f *frozenDoor) tileBeside(p *game.Player) game.Location {
	at := p.Location()
	for _, d := range [][2]int{
		{1, 0}, {0, 1}, {-1, 0}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
		{2, 0}, {0, 2}, {-2, 0}, {0, -2},
	} {
		tile := game.Location{X: at.X + d[0], Y: at.Y + d[1], Z: at.Z}
		if f.rt.clipping == nil ||
			f.rt.clipping(tile.X, tile.Y, tile.Z)&game.BlockedMask == 0 {
			return tile
		}
	}
	return at
}

func fzdUnderwater(p *game.Player) bool {
	at := p.Location()
	return at.Z == fzdUnderwaterPlane &&
		at.X >= fzdUnderwaterBox[0] && at.X <= fzdUnderwaterBox[1] &&
		at.Y >= fzdUnderwaterBox[2] && at.Y <= fzdUnderwaterBox[3]
}

// occupied: not while the player is under water, in a
// conversation, a fight or a book.
func (f *frozenDoor) occupied(p *game.Player) bool {
	if fzdUnderwater(p) {
		return true
	}
	if manager := p.GetDialogueManager(); manager != nil && manager.IsActive() {
		return true
	}
	if game.InCombat(&p.Mobile) {
		return true
	}
	if reader, ok := p.Session.(interface{ GetVarbit(int) int }); ok &&
		reader.GetVarbit(fzdBusyVarbit) == 1 {
		return true
	}
	return false
}

// dismiss sends npc (default: the messenger the player
// has out) away; an old timer never removes a newer one.
func (f *frozenDoor) dismiss(p *game.Player, npc *game.NPC) {
	if npc == nil {
		npc = f.messengers[p]
	}
	if f.messengers[p] == npc {
		delete(f.messengers, p)
	}
	if npc != nil && npc.IsRegistered() {
		f.api.RemoveNpc(npc)
	}
}

// deliver: the messenger appears beside the player and
// speaks at once (he has no options to click).
func (f *frozenDoor) deliver(p *game.Player) {
	if !p.IsRegistered() || !f.eligibleForMessenger(p) ||
		f.messengers[p] != nil {
		return
	}
	// Not now: under water, busy, or no room for the
	// letter (it would land on the floor and could be
	// lost).
	if f.occupied(p) || p81FreeSlots(p) < 1 {
		f.scheduleMessenger(p, 40, 120)
		return
	}
	npc := p81SpawnOwner(f.api, fzdMessengerNPC, f.tileBeside(p), p)
	if npc == nil {
		return
	}
	face := p.Location()
	npc.SetPositionToFace(&face)
	f.messengers[p] = npc
	variant := fzdMessengerVariants[min(
		f.count(p, fzdDestroyedAttribute), len(fzdMessengerVariants)-1)]
	if !f.rt.startTranscript(p, fzdMessengerNPC, fzdMessengerPage, variant, npc) {
		f.dismiss(p, npc)
		return
	}
	// Left alone, he goes after a while.
	f.rt.p81Later(p, fzdMessengerStay, func() { f.dismiss(p, npc) })
}

// scheduleMessenger: one messenger on the way at a time;
// a relog starts the wait again, so none can pile up.
func (f *frozenDoor) scheduleMessenger(p *game.Player, minTicks, maxTicks int) {
	if f.pending[p] || f.messengers[p] != nil || !f.eligibleForMessenger(p) {
		return
	}
	f.pending[p] = true
	ticks := minTicks + p81RandInt(maxTicks-minTicks+1)
	f.rt.p81Later(p, ticks, func() {
		delete(f.pending, p)
		f.deliver(p)
	})
}

func (f *frozenDoor) itemDestroyed(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	itemID := 0
	if req, ok := payload.(map[string]any); ok {
		itemID = attrInt(req["itemId"])
	}
	if p == nil || itemID != fzdLetterItem {
		return
	}
	// Only an unread letter brings another: once it is
	// read there is nothing more to deliver.
	if f.quest.GetStage(p) != 0 {
		return
	}
	p.SetAttribute(fzdLetterAttribute, false)
	p.SetAttribute(fzdDestroyedAttribute,
		min(fzdMaxDestroyed, f.count(p, fzdDestroyedAttribute)+1))
	f.sendState(p)
	f.scheduleMessenger(p, 20, 60)
}

func (f *frozenDoor) questCompleted(payload any) {
	var p *game.Player
	key := ""
	switch event := payload.(type) {
	case *game.QuestCompletedEvent:
		if event != nil {
			p, key = event.Player, event.Key
		}
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		if quest, ok := event["quest"].(map[string]any); ok {
			key, _ = quest["name"].(string)
		}
	}
	if p != nil && (key == "desert_treasure_i" || key == "Desert Treasure I") {
		f.scheduleMessenger(p, 30, 120)
	}
}

// ---- the key, the door and the drops (Nex seams) ----

func (f *frozenDoor) keyAssembled(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil {
		return
	}
	if f.quest.GetStage(p) == fzdStageLetterRead {
		f.quest.SetStage(p, fzdStageKey)
	}
	f.sendState(p)
}

func (f *frozenDoor) doorUnsealed(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil {
		return
	}
	// A player who unsealed the door before this quest
	// existed has no stage; they finish at Ashuelot all
	// the same.
	if f.quest.GetStage(p) < fzdStageUnsealed {
		f.quest.SetStage(p, fzdStageUnsealed)
	}
	f.setStory(p, fzdStoryOuter)
	f.sendState(p)
}

// questItem: key pieces drop only during the miniquest.
func (f *frozenDoor) questItem(payload any) {
	request, ok := payload.(*npcdrops.QuestItemEvent)
	if !ok || request == nil || request.Player == nil {
		return
	}
	for _, god := range fzdGods {
		if request.ItemID == fzdPieceItems[god] {
			allowed := f.inProgress(request.Player)
			request.Allowed = &allowed
			return
		}
	}
}

// ---- Ashuelot Reis ----

func fzdNpc(id int, text string) p85Step { return p85NPC(id, text) }

// ashuelotFirst is her first conversation; the departs
// message ends the miniquest a tick after the chat
// closes.
func (f *frozenDoor) ashuelotFirst(p *game.Player, npcID int) []p85Step {
	n := func(text string) p85Step { return fzdNpc(npcID, text) }
	return []p85Step{
		p85Player("Hello? Who are you? What is this place?"),
		n("I'm... Ashuelot... Ashuelot Reis. But I don't understand... How are you here?"),
		p85Player("Oh... Well I'm [player name], and I'm here because I was told there was a great treasure to be found."),
		n("Treasure? I fear you have been misled. There is no treasure here, only our great mistake."),
		p85Player("Mistake?"),
		n("This place is a prison. Here, a being of incomprehensible power was sealed away. Things would have stayed that way, if not for our foolishness."),
		p85Player("What happened?"),
		n("We thought we were doing good, but we were led astray. We opened the prison, and unleashed the horror within."),
		p85Player("But the door was locked until I came along."),
		n("Yes... After our great mistake, four opposing armies united to contain the evil again. They managed to reseal the prison, but they were unable to repair the original enchantments."),
		n("This place has remained vulnerable ever since."),
		p85Player("And now I've opened it again."),
		n("If what you've told me is true, you were fooled just as we were. But I suppose that means little now. With the prison now open again, there isn't much to prevent the evil escaping once more."),
		p85Player("There must be something I can do to stop it."),
		n("There is only one thing you can do. You can fight."),
		p85Player("Then that is what I will do."),
		p85Player("Though, now that I think about it, I'm still not overly clear what this evil is."),
		n("She is a being of darkness. A servant of the Ruinous Powers. She is the Angel of Death. She is Nex."),
		p85Player("I'll stop her."),
		n("I hope so. Nex can be found in the inner section of the prison. Join me there. But be warned, Nex was not imprisoned alone. You'll need to fight through her followers to reach her."),
		n("Good luck."),
		p85Msg("Ashuelot Reis departs for the inner section of the prison."),
		p85Act(func(p *game.Player) {
			f.rt.p81Later(p, 1, func() {
				f.setStory(p, fzdStoryDeparted)
				if f.quest.GetStage(p) < fzdStageComplete {
					f.quest.Complete(p, CompleteOptions{})
				}
				f.sendState(p)
			})
		}),
	}
}

// ashuelotSafeIntro ends by making her the banking form
// (the dialogue's own bank option needs it).
func (f *frozenDoor) ashuelotSafeIntro(p *game.Player, npcID int) []p85Step {
	n := func(text string) p85Step { return fzdNpc(npcID, text) }
	return []p85Step{
		n("You made it?"),
		p85Player("You didn't think I would?"),
		n("Nex's followers are capable of bringing down even the strongest of warriors. I did fear you might not make it past them."),
		n("Still, they are nothing compared to the Angel of Death herself."),
		p85Player("So how do I deal with her?"),
		n("You will never be able to truly defeat her. The best you can do is to try and keep her contained. When you are ready to face her, just go through the barrier."),
		n("If it helps, while my magic is limited here, I should still be able to transfer items in and out of the prison for you. Let me know if you'd like me to do this before you enter."),
		p85Act(func(p *game.Player) { f.setStory(p, fzdStoryBanking) }),
	}
}

// ashuelotMenu is her standing menu: Nex lore, bank,
// collect, leave.
func (f *frozenDoor) ashuelotMenu(p *game.Player, npcID int) []p85Step {
	n := func(text string) p85Step { return fzdNpc(npcID, text) }
	return []p85Step{
		p85Choice(
			p85Opt("Tell me more about Nex.",
				p85Player("Tell me more about Nex."),
				n("Long ago, these lands were dominated by a great empire, ruled over by an ancient god. The Empty Lord is what they often called him, but his true name was Zaros."),
				p85Player("Zaros? I've heard of him."),
				n("At the height of his power, Zaros seemed untouchable, but he was eventually defeated by those he trusted the most. With him gone, the empire collapsed. War broke out soon after."),
				n("Although their god was gone, many Zarosians fought to keep his empire alive. Among them was Nex. She was Zaros' most powerful weapon, and she led a great army to try and restore his empire."),
				n("Not that she needed an army of course. Nex alone was powerful enough to hold back hundreds of lesser beings."),
				p85Player("So how did she end up here?"),
				n("The forces of Saradomin knew that Nex needed to be dealt with. They were able to lure her into these caverns."),
				n("After great effort and sacrifice, they managed to place Nex and her followers into a frozen, enchanted sleep."),
				n("Once Nex was no longer an immediate threat, they built the Temple of Lost Ancients around her. Most of the temple has since fallen to ruin, but you can still see some of the remains."),
				p85Player("But she wasn't frozen forever, was she? You said you were fooled into freeing her."),
				n("Yes. Later in the war, a great battle broke out in the Temple of Lost Ancients. I was a Saradominist soldier at the time, and I was among those who fought for him in that battle."),
				n("By then, many of us had grown tired of war. One of our priests discovered this. He came to us and revealed that he felt the same way, and that he had secretly converted to Guthix. He encouraged us to join him."),
				n("We abandoned the cause of Saradomin and became followers of Guthix. Our new leader taught us the ways of the druids, including an ancient ritual that had the power to awaken Guthix himself."),
				n("We believed this ritual to be the only way to end the war."),
				p85Player("But I'm guessing that's not how things went?"),
				n("No... When our leader led us to perform the ritual, it was not Guthix we woke, but Nex and her forces. The ritual also destroyed the protective enchantments on their prison."),
				p85Player("And that was exactly what your leader wanted?"),
				n("It was. He had never been a follower of Guthix, or Saradomin. His real goal had always been to free Nex."),
				n("The rest is as I already told you. Nex posed such a danger, that the four armies temorarily joined forces to drive her back into the prison. They resealed it, but were unable to fix the enchantments we destroyed."),
				n("As for me, I was one of the first to fall after Nex was freed, but I didn't truly die. Something about our ritual tied me to this place. I've been trapped here ever since. Not dead, but not really alive either."),
				p85Player("I'm sorry."),
				n("Don't be. This is the punishment for my sins."),
				p85Player("What of the one that led the ritual. What came of him?"),
				n("He'd achieved his goal, so he left. I never saw him again."),
				p85Player("But who was he really?"),
				n("He never gave us his true name, but as Nex was freed, she spoke to him."),
				p85Player("She knew him?"),
				n("It seemed that way. I heard little of what they said, but I did hear what she called him."),
				p85Player("What was it?"),
				n("Sliske."),
				n("Forgive me, but this conversation has brought back many memories. Let us speak no more of this."),
				p85Player("Of course."),
			),
			p85Opt("Can I access my bank?",
				p85Player("Can I access my bank?"),
				n("Of course."),
				p85Act(func(p *game.Player) { game.BankOpen(p) }),
			),
			p85Opt("I'd like to collect some items.",
				p85Player("I'd like to collect some items."),
				n("Of course."),
				p85Act(func(p *game.Player) {
					// The upstream open_interface shape; no
					// Go handler opens the collection box
					// from it yet (fail-closed seam).
					f.rt.emitEvent("npc-dialogue:action", &game.NpcDialogueActionEvent{
						Player: p, NPCID: npcID, StepID: "fd:collect",
						Action: "open_interface",
						Target: "Grand Exchange collection box",
					})
				}),
			),
			p85Opt("I need to go.",
				p85Player("I need to go."),
				n("Good luck out there."),
			),
		),
	}
}

// playAshuelot plays quest-owned steps as Ashuelot, in
// the form her story varbit shows.
func (f *frozenDoor) playAshuelot(p *game.Player, steps []p85Step) {
	p85Play(p, steps)
}

func (f *frozenDoor) ashuelotForm(p *game.Player) int {
	if f.story(p) >= fzdStoryDeparted {
		return fzdAshuelotBank
	}
	return fzdAshuelotNPC
}

func (f *frozenDoor) talkToAshuelot(event *plugins.NpcInteractionEvent) {
	if event.NpcID != fzdAshuelotNPC && event.NpcID != fzdAshuelotBank {
		return
	}
	p := event.Player
	switch p81NpcOptionOf(event) {
	case "Bank":
		event.Handled = true
		game.BankOpen(p)
	case "Talk-to":
		event.Handled = true
		npcID := f.ashuelotForm(p)
		switch f.story(p) {
		case fzdStoryOuter:
			f.playAshuelot(p, f.ashuelotFirst(p, npcID))
		case fzdStoryDeparted:
			f.playAshuelot(p, append(f.ashuelotSafeIntro(p, npcID),
				f.ashuelotMenu(p, npcID)...))
		default:
			f.playAshuelot(p, f.ashuelotMenu(p, npcID))
		}
	}
}

// prisonDoor: between the entry room and the prison
// proper, Ashuelot will not let the player by until she
// has spoken. The Nex plugin asks through this event;
// unported, nothing asks yet.
func (f *frozenDoor) prisonDoor(payload any) {
	p, _, _ := fmpPayloadFields(payload)
	if p == nil || f.story(p) != fzdStoryOuter {
		return
	}
	if req, ok := payload.(map[string]any); ok {
		req["blocked"] = true
	} else if payload != nil {
		value := reflect.ValueOf(payload)
		if value.Kind() == reflect.Pointer && !value.IsNil() {
			if field := value.Elem().FieldByName("Blocked"); field.IsValid() && field.CanSet() {
				field.SetBool(true)
			}
		}
	}
	f.playAshuelot(p, []p85Step{fzdNpc(f.ashuelotForm(p), "I can't let you go in there.")})
}

// handleAction is the messenger's hand-over: the letter
// goes into the backpack (held only if it really went
// in; a full one would drop it on the floor, to be lost)
// and he leaves a few ticks later.
func (f *frozenDoor) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != fzdMessengerNPC || event.Action != "receive" ||
		!strings.Contains(event.Text, "Important letter") {
		return
	}
	event.Handled = true
	npc := f.messengers[p]
	f.rt.p81Later(p, 3, func() { f.dismiss(p, npc) })
	if p81FreeSlots(p) < 1 {
		f.scheduleMessenger(p, 40, 120)
		return
	}
	p81Give(p, fzdLetterItem, 1)
	p.SetAttribute(fzdLetterAttribute, true)
}

// ---- journal ----

var fzdLetterDone = []string{
	"<str>I received a Mysterious Letter from an Unknown Sender. It",
	"<str>encouraged me to head to an Ancient Dungeon deep beneath",
	"<str>Trollheim and open a Frozen Door there.",
}

var fzdKeyTodo = []string{
	"<col=000080>I managed to recover <col=800000>Four Key Pieces<col=000080> from the <col=800000>Leaders<col=000080> of the",
	"<col=000080><col=800000>Four Armies<col=000080> fighting in the <col=800000>Ancient Dungeon<col=000080>. I then used them",
	"<col=000080>to assemble a <col=800000>Frozen Key<col=000080>. Now I just need to use it to open",
	"<col=000080>the <col=800000>Frozen Door<col=000080>.",
}

func (f *frozenDoor) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= fzdStageComplete:
		return append(append([]string{}, fzdLetterDone...),
			"<str>I used a Frozen Key to open the Frozen Door and met Ashuelot Reis.",
			"", "<col=ff0000>QUEST COMPLETE!</col>")
	case stage >= fzdStageUnsealed:
		return append(append([]string{}, fzdLetterDone...),
			"<str>I assembled a Frozen Key and unsealed the Frozen Door.",
			"", "I should speak to <col=800000>Ashuelot Reis</col> inside.")
	case stage >= fzdStageKey:
		return append(append([]string{}, fzdLetterDone...), fzdKeyTodo...)
	case stage >= fzdStageLetterRead:
		flags := f.pieceFlags(p)
		var missing []string
		for _, god := range fzdGods {
			if !flags[god] {
				missing = append(missing, "<col=800000>"+
					strings.ToUpper(god[:1])+god[1:]+"</col>")
			}
		}
		todo := make([]string, len(fzdLetterDone))
		for i, line := range fzdLetterDone {
			todo[i] = strings.Replace(line, "<str>", "", 1)
		}
		need := "none"
		if len(missing) > 0 {
			need = strings.Join(missing, ", ")
		}
		return append(todo, "", "I still need the key pieces of: "+need+".")
	}
	return []string{
		"I can start this miniquest by waiting for a <col=800000>messenger</col> to bring me a letter",
		"once I have completed <col=800000>Desert Treasure I</col>.",
	}
}

// reconcileLetter: a letter in neither backpack nor bank
// is not held, whatever happened to it.
func (f *frozenDoor) reconcileLetter(p *game.Player) {
	if f.quest.GetStage(p) != 0 || !f.holdsLetter(p) {
		return
	}
	if !p81Has(p, fzdLetterItem, 1) && !k132aBanked(p, fzdLetterItem) {
		p.SetAttribute(fzdLetterAttribute, false)
	}
}

func (f *frozenDoor) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	f.reconcileLetter(p)
	// A player who opened the door before the quest
	// existed is at the door's stage: Ashuelot completes
	// it.
	if f.unsealedBefore(p) && !f.quest.IsComplete(p) &&
		f.quest.GetStage(p) < fzdStageUnsealed {
		f.quest.SetStage(p, fzdStageUnsealed)
	}
	f.rt.refreshQuestList(p, false)
	f.sendState(p)
	f.scheduleMessenger(p, 100, 400)
}

func (f *frozenDoor) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.dismiss(event.Player, nil)
	delete(f.pending, event.Player)
}

func registerFrozenDoor(rt *runtime, api *plugins.Api) *frozenDoor {
	f := &frozenDoor{
		rt: rt, api: api,
		pending:    map[*game.Player]bool{},
		messengers: map[*game.Player]*game.NPC{},
	}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "the_frozen_door",
		Name:            "The Frozen Door",
		VarbitID:        fzdQuestVarbit,
		HasVarbit:       true,
		StartedValue:    intPtr(fzdStageLetterRead),
		CompletionValue: intPtr(fzdStageComplete),
		QuestPoints:     0,
		OtherRewards:    []string{"Access to Nex in the Ancient Prison"},
		BuildJournal:    f.buildJournal,
	})
	api.PersistAttribute(fzdLetterAttribute, false)
	api.PersistAttribute(fzdDestroyedAttribute, 0)
	api.PersistAttribute(fzdStoryAttribute, 0)
	api.PersistAttribute(fzdPiecesAttribute, map[string]any{})

	api.OnItemAction(f.handleItemAction)
	api.OnBeforeNpcInteraction(f.talkToAshuelot)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("npc-drops:quest-item", f.questItem)
	api.OnCustomEvent("destroy-item:destroyed", f.itemDestroyed)
	api.OnCustomEvent("quest:completed", f.questCompleted)
	api.OnCustomEvent("nex:frozen-key-assembled", f.keyAssembled)
	api.OnCustomEvent("nex:frozen-door-unsealed", f.doorUnsealed)
	api.OnCustomEvent("nex:prison-door", f.prisonDoor)
	api.OnPlayerLogin(f.handleLogin)
	api.OnPlayerLogout(f.handleLogout)
	return f
}
