package quests

import (
	"reflect"
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Enter the Abyss (EnterTheAbyss.Quest.js, 701 lines,
// miniquest). varp 492 through: 0 speak to the Mage of
// Zamorak in the Wilderness north of Edgeville, 1 meet him at
// the Chaos Temple in south-east Varrock, 2 carry the scrying
// orb into the Rune Essence Mine from three different wizards,
// 3 return the charged orb, 4 complete. The five teleports it
// records are cache varbits 2314-2318 (varp 491), separate
// from the miniquest varp. Rewards: 1,000 Runecraft XP,
// Abyssal book and small pouch, 0 quest points.
//
// The Rune Essence teleports belong to runecrafting: its
// travel emits "teleport:landed" with where the player cast
// from, which is how a reading is attributed. The same plugin
// gates the Abyss teleport on this miniquest through
// quest:is-complete, so registering it flips that live lock.
//
// Dialogue is hand-built steps upstream (startDialogue), played
// through the shared p85 step player.

const (
	abyssVarp            = 492
	abyssStageMeet       = 1
	abyssStageCollecting = 2
	abyssStageReady      = 3
	abyssStageComplete   = 4
	abyssOrbEmptyItemID  = 5519
	abyssOrbFullItemID   = 5518
	abyssalBookItemID    = 5520
	abyssalBook2ItemID   = 19245
	smallPouchItemID     = 5509
	abyssReadingsAttr    = "enter-the-abyss:readings"
	abyssOfferMadeAttr   = "enter-the-abyss:offer-made"
	abyssPendingAttr     = "enter-the-abyss:pending-rewards"
)

var (
	abyssWildernessMageIDs = map[int]bool{2580: true, 2581: true, 3228: true}
	abyssVarrockMageIDs    = map[int]bool{2582: true, 3229: true}
	abyssWildernessTile    = game.Location{X: 3106, Y: 3558, Z: 0}
	abyssChapelTile        = game.Location{X: 3260, Y: 3383, Z: 0}
	abyssEssenceMine       = game.Location{X: 2913, Y: 4832, Z: 0}
)

type abyssEssenceSpot struct {
	key    string
	varbit int
	x, y   int
	label  string
}

var abyssEssenceSpots = []abyssEssenceSpot{
	{"wizardstower", 2314, 3103, 9571, "Archmage Sedridor"},
	{"aubury", 2315, 3253, 3402, "Aubury"},
	{"cromperty", 2316, 2683, 3326, "Wizard Cromperty"},
	{"brimstail", 2317, 2409, 9817, "Brimstail"},
	{"wizardsguild", 2318, 2594, 3089, "Wizard Distentor"},
}

type enterTheAbyss struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
}

func abyssNear(loc game.Location, x, y, radius int) bool {
	dx := loc.X - x
	if dx < 0 {
		dx = -dx
	}
	dy := loc.Y - y
	if dy < 0 {
		dy = -dy
	}
	return dx <= radius && dy <= radius
}

// mageKind is "varrock" or "wilderness" for a Mage of Zamorak,
// by where the NPC stands (Temple of the Eye spawns its own
// private 2580 at the chapel; the tiles distinguish them).
func (a *enterTheAbyss) mageKind(npcID int, npc *game.NPC, p *game.Player) string {
	var at *game.Location
	if npc != nil {
		loc := npc.Location()
		at = &loc
	} else if p != nil {
		loc := p.Location()
		at = &loc
	}
	if at != nil {
		if abyssNear(*at, abyssChapelTile.X, abyssChapelTile.Y, 8) {
			return "varrock"
		}
		if abyssNear(*at, abyssWildernessTile.X, abyssWildernessTile.Y, 8) {
			return "wilderness"
		}
	}
	if abyssVarrockMageIDs[npcID] {
		return "varrock"
	}
	if abyssWildernessMageIDs[npcID] {
		return "wilderness"
	}
	return ""
}

func (a *enterTheAbyss) readings(p *game.Player) []string {
	known := map[string]bool{}
	switch value := p.GetAttribute(abyssReadingsAttr).(type) {
	case []any:
		for _, entry := range value {
			if key, ok := entry.(string); ok {
				known[key] = true
			}
		}
	case []string:
		for _, key := range value {
			known[key] = true
		}
	}
	var out []string
	for _, spot := range abyssEssenceSpots {
		if known[spot.key] {
			out = append(out, spot.key)
		}
	}
	return out
}

func (a *enterTheAbyss) readingCount(p *game.Player) int {
	return len(a.readings(p))
}

var (
	abyssSaradominPattern = regexp.MustCompile(`(?i)saradomin`)
	abyssGuthixPattern    = regexp.MustCompile(`(?i)guthix`)
)

// wornGodItem: a worn Saradomin or Guthix item stops both
// mages talking.
func (a *enterTheAbyss) wornGodItem(p *game.Player) string {
	if p == nil || p.Equipment() == nil {
		return ""
	}
	for _, item := range p.Equipment().Items() {
		id := item.ID()
		if id <= 0 {
			continue
		}
		name := p.ItemName(id)
		if abyssSaradominPattern.MatchString(name) ||
			strings.EqualFold(name, "holy book") ||
			strings.EqualFold(name, "staff of light") {
			return "saradomin"
		}
		if abyssGuthixPattern.MatchString(name) ||
			strings.EqualFold(name, "book of balance") {
			return "guthix"
		}
	}
	return ""
}

func (a *enterTheAbyss) pendingRewards(p *game.Player) []int {
	var out []int
	switch value := p.GetAttribute(abyssPendingAttr).(type) {
	case []any:
		for _, entry := range value {
			out = append(out, attrInt(entry))
		}
	case []int:
		out = append(out, value...)
	}
	return out
}

func (a *enterTheAbyss) setPendingRewards(p *game.Player, pending []int) {
	value := make([]any, len(pending))
	for i, id := range pending {
		value[i] = id
	}
	p.SetAttribute(abyssPendingAttr, value)
}

func (a *enterTheAbyss) givePendingRewards(p *game.Player) (given, remaining []int) {
	for _, itemID := range a.pendingRewards(p) {
		if itemID != abyssalBookItemID && itemID != smallPouchItemID {
			continue
		}
		if p81FreeSlots(p) > 0 {
			p81Give(p, itemID, 1)
			given = append(given, itemID)
		} else {
			remaining = append(remaining, itemID)
		}
	}
	a.setPendingRewards(p, remaining)
	return given, remaining
}

func (a *enterTheAbyss) reward(p *game.Player, q *Quest, opts CompleteOptions) {
	if opts.experience() {
		p.Skills().AddExperiences(game.SkillRunecrafting, 1000)
	}
	var pending []int
	for _, itemID := range []int{abyssalBookItemID, smallPouchItemID} {
		if p81FreeSlots(p) > 0 {
			p81Give(p, itemID, 1)
		} else {
			pending = append(pending, itemID)
		}
	}
	if len(pending) > 0 {
		a.setPendingRewards(p, pending)
		p.SendMessage("You do not have enough inventory space for all of the Mage's rewards.")
		p.SendMessage("Speak to the Mage of Zamorak again when you have some free space.")
	}
}

// chargeOrb turns the carried empty orb into the charged one,
// in the same slot.
func (a *enterTheAbyss) chargeOrb(p *game.Player) bool {
	slot := p.Inventory().GetSlotForItemID(abyssOrbEmptyItemID)
	if slot < 0 {
		return false
	}
	p.Inventory().SetItem(slot, game.NewItem(abyssOrbFullItemID, 1))
	return true
}

func (a *enterTheAbyss) recordReading(p *game.Player, spot abyssEssenceSpot) {
	current := a.readings(p)
	for _, key := range current {
		if key == spot.key {
			return
		}
	}
	next := append(current, spot.key)
	value := make([]any, len(next))
	for i, key := range next {
		value[i] = key
	}
	p.SetAttribute(abyssReadingsAttr, value)
	if sender := questSenderOf(p); sender != nil {
		sender.SendVarbit(spot.varbit, 1)
	}
	if len(next) >= 3 {
		if a.quest.GetStage(p) < abyssStageReady {
			a.quest.SetStage(p, abyssStageReady)
		}
		a.chargeOrb(p)
	}
}

func (a *enterTheAbyss) acceptOffer(p *game.Player) {
	if p83Owned(p, abyssOrbEmptyItemID) || p83Owned(p, abyssOrbFullItemID) {
		if a.quest.GetStage(p) < abyssStageCollecting {
			a.quest.SetStage(p, abyssStageCollecting)
		}
		return
	}
	if p81FreeSlots(p) < 1 {
		p85Play(p, []p85Step{p85Statement("The Mage of Zamorak tries to hand you an orb, but you don't have enough room to take it.")})
		return
	}
	p81Give(p, abyssOrbEmptyItemID, 1)
	if a.quest.GetStage(p) < abyssStageCollecting {
		a.quest.SetStage(p, abyssStageCollecting)
	}
	p85Play(p, []p85Step{p85ItemStatement(abyssOrbEmptyItemID, "The Mage of Zamorak hands you an orb.")})
}

func (a *enterTheAbyss) replaceOrb(p *game.Player) {
	itemID := abyssOrbEmptyItemID
	if a.readingCount(p) >= 3 {
		itemID = abyssOrbFullItemID
		if a.quest.GetStage(p) < abyssStageReady {
			a.quest.SetStage(p, abyssStageReady)
		}
	}
	if p81FreeSlots(p) < 1 {
		p85Play(p, []p85Step{p85Statement("You don't have enough room to take another orb.")})
		return
	}
	p81Give(p, itemID, 1)
	p85Play(p, []p85Step{p85ItemStatement(itemID, "The Mage of Zamorak hands you an orb.")})
}

func (a *enterTheAbyss) runeMysteriesComplete(p *game.Player) bool {
	quest := a.rt.questByKey("rune_mysteries")
	return quest != nil && quest.IsComplete(p)
}

// ---- dialogue (transcribed step trees) ----

const (
	abyssGreeting = "You again. Have you managed to use that scrying orb to obtain the information I need?"
	abyssNotYet   = "You must carry it with you and teleport to the Rune Essence Mine from three different locations. Return to me once you have done so."
)

func (a *enterTheAbyss) acceptDealSteps(npcID int) []p85Step {
	return []p85Step{
		p85NPC(npcID, "Good. Now, all I need from you is the spell that will teleport me to the Rune Essence Mine."),
		p85Player("Err... I don't actually know the spell."),
		p85NPC(npcID, "What? Then how do you get there."),
		p85Player("Oh, well the people who do know the spell just teleport me there directly."),
		p85NPC(npcID, "Hmm... I see. That makes this slightly more complex, but no matter. You can still help us."),
		p85NPC(npcID, "I'll give you a scrying orb with a standard cypher spell cast upon it. The orb will absorb mystical energies that it is exposed to."),
		p85NPC(npcID, "If you teleport to the Rune Essence Mine from three different locations, the orb will absorb the energies of the spell and allow us to reverse-engineer the magic behind it."),
		p85NPC(npcID, "Do you know of three different people who can teleport you there?"),
		p85Player("Maybe?"),
		p85NPC(npcID, "Well if not, I'm sure one of those fools in the Order of Wizards can tell you. Now, here's the orb."),
		p85Act(func(p *game.Player) { a.acceptOffer(p) }),
	}
}

func (a *enterTheAbyss) dealChoices(npcID int) p85Step {
	return p85Choice(
		p85Opt("Deal.", a.acceptDealSteps(npcID)...),
		p85Opt("No deal.", p85NPC(npcID, "Fine. I will find another way.")),
		p85Opt("I need to think about it.", p85NPC(npcID, "I will be here once you have decided.")),
	)
}

func (a *enterTheAbyss) agreementSteps(npcID int) []p85Step {
	return []p85Step{
		p85Act(func(p *game.Player) { p.SetAttribute(abyssOfferMadeAttr, 1) }),
		p85NPC(npcID, "Alright, if you help us access the Rune Essence Mine, we will share our runecrafting secrets with you in return."),
		a.dealChoices(npcID),
	}
}

func (a *enterTheAbyss) offerSteps(npcID int) []p85Step {
	agreement := a.agreementSteps(npcID)
	return []p85Step{
		p85NPC(npcID, "Until recently, our runecrafting secrets allowed us to produce runes at a far superior rate compared to the inept Order of Wizards, but something has changed."),
		p85NPC(npcID, "From what we can gather, they've somehow rediscovered how to access the lost Rune Essence Mine."),
		p85Player("Ah, well I know all about that. I was actually the one to help them do it!"),
		p85NPC(npcID, "You did what? You helped the Order of Wizards?"),
		p85Player("Err..."),
		p85Choice(
			p85Opt("Yes, but I can still help you as well.", append([]p85Step{
				p85NPC(npcID, "So you're a mercenary with no allegiance? Not the type I like working with, but if you have knowledge of the Rune Essence Mine, I seemingly have little choice."),
			}, agreement...)...),
			p85Opt("I did it so that I could then steal their secrets.", append([]p85Step{
				p85NPC(npcID, "You did? Perhaps I underestimated you."),
			}, agreement...)...),
			p85Opt("Okay, fine. I don't really serve Zamorak.",
				p85NPC(npcID, "Then give me one good reason why I shouldn't have you teleported into the depths of a volcano!"),
				p85Choice(
					p85Opt("Because I can still help you.", append([]p85Step{
						p85NPC(npcID, "You would help both sides for your own gain? I suppose as a Zamorakian, I can respect that, even if I don't like it."),
					}, agreement...)...),
					p85Opt("Alright, I'll leave. Just don't go teleporting me anywhere.",
						p85NPC(npcID, "Be glad that I am merciful! Now go!")),
				),
			),
			p85Opt("Alright, I'll leave. Just don't go teleporting me anywhere.",
				p85NPC(npcID, "Be glad that I am merciful! Now go!")),
		),
	}
}

func (a *enterTheAbyss) requestShareSteps(npcID int) []p85Step {
	offer := a.offerSteps(npcID)
	return []p85Step{
		p85NPC(npcID, "Why would I? You are not a member of our institute. How do I know you won't just go and share all of our secrets with those Saradominist fools in the Order of Wizards."),
		p85Choice(
			p85Opt("Maybe I could make it worth your while?", append([]p85Step{
				p85NPC(npcID, "How? What do you have to offer?"),
				p85Player("Well what is it you want?"),
			}, offer...)...),
			p85Opt("But I'm a loyal servant of Zamorak as well!", append([]p85Step{
				p85NPC(npcID, "Even if you speak the truth, it takes more than just being a follower of Zamorak to gain the secrets of the institute. You would need to offer something in return."),
				p85Player("Like what?"),
			}, offer...)...),
			p85Opt("You're right. I'm a faithful follower of Saradomin.",
				p85NPC(npcID, "Then you have no place here! Leave, before I make you!")),
			p85Opt("Actually, I'm not interested.",
				p85NPC(npcID, "Then you should be gone, for I am very busy.")),
		),
	}
}

func (a *enterTheAbyss) runeExplanationSteps(npcID int) []p85Step {
	return []p85Step{
		p85NPC(npcID, "Well we craft them of course."),
		p85NPC(npcID, "My associates and I. Despite the best attempts of the Saradominists, there's still more of us around than they'd like."),
		p85Player("I can't imagine they like you crafting runes much. Do they not try and stop you?"),
		p85NPC(npcID, "Ha! I'm sure they'd love to, but we have methods of runecrafting that they can only dream of!"),
		p85Choice(
			p85Opt("Care to share?", a.requestShareSteps(npcID)...),
			p85Opt("Interesting. Thanks for the information."),
		),
	}
}

func (a *enterTheAbyss) varrockIntroSteps(npcID int) []p85Step {
	return []p85Step{
		p85NPC(npcID, "Ah, you again. The Wilderness is hardly the appropriate place for a conversation now, is it? What was it you wanted?"),
		p85Player("Err... I didn't really want anything."),
		p85NPC(npcID, "So why did you approach me?"),
		p85Player("I was just wondering why you sell runes in the Wilderness?"),
		p85NPC(npcID, "Well I can't go doing it in the middle of Varrock, can I? In case you hadn't noticed, I'm a servant of Zamorak. The Saradominists have made sure that people like me are not welcome in these parts."),
		p85Choice(
			p85Opt("Where do you get your runes from?", a.runeExplanationSteps(npcID)...),
			p85Opt("Interesting. Thanks for the information."),
		),
	}
}

func (a *enterTheAbyss) handInSteps(npcID int) []p85Step {
	return []p85Step{
		p85NPC(npcID, abyssGreeting),
		p85Player("Here you go."),
		p85NPC(npcID, "Right, let's take a look at this orb..."),
		p85NPC(npcID, "Yes, this will do nicely. Once again, the Zamorak Magical Institute has overcome the Order of Wizards!"),
		p85NPC(npcID, "You have done well. Now, time for us to uphold our end of the bargin."),
		p85NPC(npcID, "The reason we are able to craft so many runes is because we do not visit the runic altars in the traditional way. Instead, we have found a way to teleport to them directly."),
		p85Player("How?"),
		p85NPC(npcID, "Via another plane known as the Abyss. It is a complex place that cannot be easily explained, but I will share our research notes with you so you may better understand it."),
		p85NPC(npcID, "Visit me in the Wilderness whenever you wish to be teleported there. Just be careful, for it is a dangerous place."),
		p85Player("How is it dangerous?"),
		p85NPC(npcID, "There are creatures there that will hunt and attack any visitors on sight. The magic we use for teleporting there can also be a bit... unstable."),
		p85NPC(npcID, "Just don't expect to be using any prayers in there."),
		p85NPC(npcID, "Anyway, you may also have this pouch as well. I'm sure you will find it useful. Now, we're done here."),
		p85Act(func(p *game.Player) {
			if !p81Has(p, abyssOrbFullItemID, 1) {
				return
			}
			p81Delete(p, abyssOrbFullItemID, 1)
			a.quest.Complete(p, CompleteOptions{})
		}),
	}
}

func (a *enterTheAbyss) talkWildernessMage(p *game.Player, npcID int) bool {
	switch a.wornGodItem(p) {
	case "saradomin":
		p85Play(p, []p85Step{p85NPC(npcID, "I don't speak to Saradominist filth.")})
		return true
	case "guthix":
		p85Play(p, []p85Step{p85NPC(npcID, "Pathetic Guthixian... Don't bother me.")})
		return true
	}
	stage := a.quest.GetStage(p)
	if stage == 0 {
		if !a.runeMysteriesComplete(p) {
			return false
		}
		a.quest.SetStage(p, abyssStageMeet)
		p85Play(p, []p85Step{p85NPC(npcID, "If you want to talk, this isn't the place for it. Meet me in Varrock's Chaos Temple, by the rune shop. Unless you're here to buy something?")})
		return true
	}
	if stage < abyssStageComplete {
		p85Play(p, []p85Step{p85NPC(npcID, "I already told you to meet me in Varrock's Chaos Temple, by the rune shop. Unless you're here to buy something?")})
		return true
	}
	// After the miniquest the generic Wilderness page owns the
	// shop and Abyss teleport.
	return false
}

func (a *enterTheAbyss) nothingSteps(npcID int) []p85Step {
	return []p85Step{
		p85NPC(npcID, "Ah, you again. What do you want?"),
		p85Player("Nothing. I'm just looking around."),
		p85NPC(npcID, "Very well."),
	}
}

func (a *enterTheAbyss) bankedOrbSteps(npcID int, playerLine string) []p85Step {
	return []p85Step{
		p85NPC(npcID, abyssGreeting),
		p85Player(playerLine),
		p85NPC(npcID, "Well it is of no use there. Bring it to me."),
	}
}

func (a *enterTheAbyss) talkVarrockMage(p *game.Player, npcID int) bool {
	if a.wornGodItem(p) != "" {
		p85Play(p, []p85Step{p85NPC(npcID, "How dare you wear such disrespectful attire in this holy place? Remove those immediately if you wish to speak to me.")})
		return true
	}
	stage := a.quest.GetStage(p)
	switch stage {
	case 0:
		p85Play(p, a.nothingSteps(npcID))
		return true
	case abyssStageMeet:
		if !a.runeMysteriesComplete(p) {
			p85Play(p, a.nothingSteps(npcID))
			return true
		}
		if p81Attr(p, abyssOfferMadeAttr) != 0 {
			p85Play(p, []p85Step{
				p85NPC(npcID, "You again. Have you considered my offer? If you help us access the Rune Essence Mine, we will share our runecrafting secrets with you in return."),
				a.dealChoices(npcID),
			})
		} else {
			p85Play(p, a.varrockIntroSteps(npcID))
		}
		return true
	case abyssStageCollecting:
		if p81Has(p, abyssOrbFullItemID, 1) {
			p85Play(p, a.handInSteps(npcID))
			return true
		}
		if p81Has(p, abyssOrbEmptyItemID, 1) {
			p85Play(p, []p85Step{
				p85NPC(npcID, abyssGreeting),
				p85Player("Not yet."),
				p85NPC(npcID, abyssNotYet),
			})
			return true
		}
		if p83InBank(p, abyssOrbFullItemID) {
			p85Play(p, a.bankedOrbSteps(npcID, "Yes, but it's in my bank."))
			return true
		}
		if p83InBank(p, abyssOrbEmptyItemID) {
			p85Play(p, a.bankedOrbSteps(npcID, "It's in my bank."))
			return true
		}
		p85Play(p, []p85Step{
			p85NPC(npcID, abyssGreeting),
			p85Choice(
				p85Opt("I lost it. Could I have another?",
					p85Act(func(who *game.Player) { a.replaceOrb(who) })),
				p85Opt("Not yet.", p85NPC(npcID, abyssNotYet)),
			),
		})
		return true
	case abyssStageReady:
		if p81Has(p, abyssOrbEmptyItemID, 1) && a.readingCount(p) >= 3 {
			a.chargeOrb(p)
		}
		if p81Has(p, abyssOrbFullItemID, 1) {
			p85Play(p, a.handInSteps(npcID))
			return true
		}
		if p83InBank(p, abyssOrbFullItemID) {
			p85Play(p, a.bankedOrbSteps(npcID, "Yes, but it's in my bank."))
			return true
		}
		if p83InBank(p, abyssOrbEmptyItemID) {
			p85Play(p, a.bankedOrbSteps(npcID, "It's in my bank."))
			return true
		}
		p85Play(p, []p85Step{
			p85NPC(npcID, abyssGreeting),
			p85Choice(
				p85Opt("I lost it. Could I have another?",
					p85Act(func(who *game.Player) { a.replaceOrb(who) })),
				p85Opt("Not yet.", p85NPC(npcID, "Bring it to me when you are ready.")),
			),
		})
		return true
	}
	// Completed: quietly hand over any reward the player had
	// no room for.
	if len(a.pendingRewards(p)) > 0 {
		p85Play(p, []p85Step{
			p85NPC(npcID, "Ah, you again. I believe I still have something for you."),
			p85Act(func(who *game.Player) {
				given, remaining := a.givePendingRewards(who)
				for _, itemID := range given {
					who.SendMessage("The Mage of Zamorak hands you the " +
						strings.ToLower(who.ItemName(itemID)) + ".")
				}
				if len(remaining) > 0 {
					who.SendMessage("You still don't have enough room for the rest. Come back when you do.")
				}
			}),
		})
		return true
	}
	return false
}

func (a *enterTheAbyss) talkToMage(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	switch a.mageKind(event.NpcID, event.NPC, event.Player) {
	case "wilderness":
		return a.talkWildernessMage(event.Player, event.NpcID)
	case "varrock":
		return a.talkVarrockMage(event.Player, event.NpcID)
	}
	return false
}

// selectVariant: the generic picker takes the first
// "standard" variant for every Mage of Zamorak, which is the
// Wilderness page. The Chaos Temple mage needs the
// post-miniquest branch once there is nothing left here.
func (a *enterTheAbyss) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	if a.quest.IsComplete(ctx.Player) &&
		a.mageKind(ctx.NpcID, ctx.NPC, ctx.Player) == "varrock" {
		return p81Variant("Mage of Zamorak", "standard-dialogue-after-completing-enter-the-abyss")
	}
	return nil
}

// teleportLandedFields reads a teleport:landed payload: the
// game payload, a map, or runecrafting's own unexported
// struct (Player/From/To fields, read by reflection).
func teleportLandedFields(payload any) (p *game.Player, from, to game.Location, fromInstance, ok bool) {
	switch event := payload.(type) {
	case *game.TeleportLandedPayload:
		if event == nil {
			return nil, from, to, false, false
		}
		return event.Player, event.From, event.To, event.FromInstance, true
	case game.TeleportLandedPayload:
		return event.Player, event.From, event.To, event.FromInstance, true
	case map[string]any:
		p, _ = event["player"].(*game.Player)
		from, _ = event["from"].(game.Location)
		to, _ = event["to"].(game.Location)
		fromInstance, _ = event["fromInstance"].(bool)
		return p, from, to, fromInstance, p != nil
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, from, to, false, false
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, from, to, false, false
	}
	playerField := value.FieldByName("Player")
	fromField := value.FieldByName("From")
	toField := value.FieldByName("To")
	if !playerField.IsValid() || !fromField.IsValid() || !toField.IsValid() {
		return nil, from, to, false, false
	}
	p, _ = playerField.Interface().(*game.Player)
	from, _ = fromField.Interface().(game.Location)
	to, _ = toField.Interface().(game.Location)
	if field := value.FieldByName("FromInstance"); field.IsValid() {
		fromInstance, _ = field.Interface().(bool)
	}
	return p, from, to, fromInstance, p != nil
}

func (a *enterTheAbyss) handleTeleportLanded(payload any) {
	p, from, to, fromInstance, ok := teleportLandedFields(payload)
	if !ok || p == nil || p.IsPlayerBot() || fromInstance {
		return
	}
	if a.quest.GetStage(p) != abyssStageCollecting {
		return
	}
	if !p81Has(p, abyssOrbEmptyItemID, 1) {
		return
	}
	if !abyssNear(to, abyssEssenceMine.X, abyssEssenceMine.Y, 4) {
		return
	}
	for _, spot := range abyssEssenceSpots {
		if abyssNear(from, spot.x, spot.y, 8) {
			a.recordReading(p, spot)
			return
		}
	}
}

func (a *enterTheAbyss) restoreReadings(p *game.Player) {
	if p == nil {
		return
	}
	known := map[string]bool{}
	for _, key := range a.readings(p) {
		known[key] = true
	}
	if sender := questSenderOf(p); sender != nil {
		for _, spot := range abyssEssenceSpots {
			value := 0
			if known[spot.key] {
				value = 1
			}
			sender.SendVarbit(spot.varbit, value)
		}
	}
	if a.quest.GetStage(p) == abyssStageCollecting && a.readingCount(p) >= 3 {
		a.quest.SetStage(p, abyssStageReady)
		a.chargeOrb(p)
	}
}

func (a *enterTheAbyss) readAbyssalBook(event *plugins.PluginItemActionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	if event.ItemID != abyssalBookItemID && event.ItemID != abyssalBook2ItemID {
		return false
	}
	a.rt.openBook(event.Player, "Abyssal Research Notes",
		bookPagesFromSpreads(abyssalBookSpreads), nil)
	return true
}

func (a *enterTheAbyss) journal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage >= abyssStageComplete {
		return []string{
			"<str>I helped the Zamorak Magical Institute access the</str>",
			"<str>Rune Essence Mine.</str>",
			"<str>In return, I can now enter the Abyss.</str>",
			"",
			"<col=ff0000>MINIQUEST COMPLETE!</col>",
		}
	}
	if stage >= abyssStageReady {
		return []string{
			"<str>I have filled the scrying orb with the magic of three</str>",
			"<str>different teleports.</str>",
			"",
			"I should return the <col=800000>scrying orb</col> to the",
			"<col=800000>Mage of Zamorak</col> in south-east <col=800000>Varrock</col>.",
		}
	}
	if stage >= abyssStageCollecting {
		return []string{
			"I have taken the scrying orb to " + itoa(a.readingCount(p)) + " of the three",
			"locations the Mage of Zamorak needs.",
			"",
			"I should carry it to the <col=800000>Rune Essence Mine</col>",
			"from three different wizards, then return it to the",
			"<col=800000>Mage of Zamorak</col> in south-east <col=800000>Varrock</col>.",
		}
	}
	if stage >= abyssStageMeet {
		return []string{
			"<str>The Mage of Zamorak asked me to meet him at the</str>",
			"<str>Chaos Temple in south-east Varrock.</str>",
		}
	}
	return []string{
		"I can start this miniquest by speaking to the",
		"<col=800000>Mage of Zamorak</col> in the <col=800000>Wilderness</col>",
		"north of <col=800000>Edgeville</col>.",
		"",
		"I must have completed <col=800000>Rune Mysteries</col>.",
	}
}

func registerEnterTheAbyss(rt *runtime, api *plugins.Api) *enterTheAbyss {
	a := &enterTheAbyss{rt: rt, api: api}
	api.PersistAttribute(abyssReadingsAttr, []any{})
	api.PersistAttribute(abyssOfferMadeAttr, 0)
	api.PersistAttribute(abyssPendingAttr, []any{})
	a.quest = rt.registerQuest(api, QuestDef{
		Key:             "enter_the_abyss",
		Name:            "Enter the Abyss",
		VarpID:          abyssVarp,
		HasVarp:         true,
		StartedValue:    intPtr(abyssStageMeet),
		CompletionValue: intPtr(abyssStageComplete),
		QuestPoints:     0,
		XPRewards: []XPReward{
			{SkillID: game.SkillRunecrafting, Amount: 1000, Label: "Runecraft"},
		},
		ScrollItemID: intPtr(smallPouchItemID),
		OtherRewards: []string{"Abyssal book", "Small pouch", "Ability to enter the Abyss"},
		BuildJournal: a.journal,
		OnReward:     a.reward,
	})
	api.OnNpcInteraction("Mage of Zamorak", map[string]plugins.NpcInteractionHandler{
		"Talk-to": a.talkToMage,
	})
	api.OnNpcDialogueVariant(a.selectVariant)
	api.OnCustomEvent("teleport:landed", a.handleTeleportLanded)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event != nil {
			a.restoreReadings(event.Player)
		}
	})
	api.OnItemActionNamed("Abyssal book", map[string]plugins.ItemActionHandler{
		"Read": a.readAbyssalBook,
	}, nil)
	return a
}
