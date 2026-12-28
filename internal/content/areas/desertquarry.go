package areas

import (
	"fmt"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DesertQuarry.plugin.js + data/desert-quarry.json transcribed:
// sandstone ground in the grinder (grinder_machine) becomes
// buckets of sand Drew (grinder_drew) sells for 50 coins each,
// into buckets he holds. Both counts persisted attributes; no
// varp, as live. Caps 25,000 buckets / 25,000 sand.
const (
	quarryBucketsAttr = "desert-quarry:buckets"
	quarrySandAttr    = "desert-quarry:sand"
	quarryMaxBuckets  = 25000
	quarryMaxSand     = 25000
	quarryManyBuckets = 20001
	quarrySandPrice   = 50
)

// Chathead animations from the data file's anim table.
const (
	animQuiz     = 554
	animNeutral  = 588
	animNeutral2 = 589
	animNeutral3 = 590
	animContent  = 575
	animContent2 = 576
	animHappy    = 567
	animHappy2   = 568
	animHappy3   = 569
	animLaugh2   = 606
	animLaugh4   = 608
	animAngry2   = 615
)

func quarryAmount(value int) string {
	text := strconv.Itoa(value)
	var out strings.Builder
	for i, digit := range text {
		if i > 0 && (len(text)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteRune(digit)
	}
	return out.String()
}

func (s *state) quarryBuckets(p *game.Player) int { return attrInt(p, quarryBucketsAttr) }
func (s *state) quarrySand(p *game.Player) int    { return attrInt(p, quarrySandAttr) }

// drewTalk plays Drew/player lines, then then (an action entry
// ending the chain, as upstream) or End.
func (s *state) drewTalk(p *game.Player, lines []dialogueLine, then func()) {
	drew := s.resolveIDs().drewNPC
	for i := range lines {
		if !lines[i].player {
			lines[i].npcID = drew
		}
	}
	if then == nil {
		say(p, lines, nil)
		return
	}
	say(p, lines, func(index int) game.Dialogue {
		return game.NewActionDialogue(index, game.DialogueActionFunc(then))
	})
}

func drewLine(anim int, text string) dialogueLine {
	return dialogueLine{text: text, anim: anim}
}
func playerLine(anim int, text string) dialogueLine {
	return dialogueLine{player: true, text: text, anim: anim}
}

func (s *state) quarryChoose(p *game.Player, title string, options []struct {
	label string
	run   func()
}) {
	if s.prompt == nil {
		return
	}
	pairs := make([]any, 0, len(options)*2)
	for _, option := range options {
		run := option.run
		pairs = append(pairs, option.label, plugins.PromptCallback(
			func(*game.Player, int, string) { run() }))
	}
	s.prompt(p, title, pairs...)
}

func (s *state) quarryAskAmount(p *game.Player, prompt string, then func(count int)) {
	// acceptsZero: Drew has his own line for 0.
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		AcceptsZero: true,
		Execute: func(count int) {
			if count < 0 {
				count = 0
			}
			then(count)
		},
	})
	if snd := senderOf(p); snd != nil {
		snd.SendEnterAmountPrompt(prompt)
	}
}

func (s *state) drewMenu(p *game.Player) {
	s.quarryChoose(p, "Select an option", []struct {
		label string
		run   func()
	}{
		{"Tell me about yourself.", func() {
			s.drewTalk(p, []dialogueLine{
				drewLine(animHappy2, "My name is Drew and I man this here grinding machine. I call her Sandstorm!"),
				drewLine(animHappy, "I can also look after any buckets ya want me to."),
				drewLine(animHappy3, "Me and Sandstorm go way back, we started off back in the desert mining camp, I was a slave and I had the honour of looking after Sandstorm."),
				playerLine(animContent2, "How did you and Sandstorm get out of the mining camp?"),
				drewLine(animNeutral2, "Well, because I was in charge of looking after Sandstorm, I was able to look at the inner workings."),
				drewLine(animLaugh4, "While the guards weren't looking, I would take apart Sandstorm piece by piece and place the pieces in boxes and barrels, when Sandstorms inners were all gutted, I tricked the cart driver by telling him cart jokes."),
				drewLine(animLaugh2, "So, he didn't bother to check his cargo and I was able to board as he was driving off."),
				drewLine(animNeutral2, "Anyway, that's all in the past. Can I help ya with anything else?"),
			}, func() { s.drewMenu(p) })
		}},
		{"Deposit buckets.", func() { s.drewDepositBuckets(p) }},
		{"Withdraw buckets of sand.", func() { s.drewClaimSand(p) }},
		{"Check my buckets and sand.", func() { s.drewCheck(p) }},
		{"Nothing.", func() {
			s.drewTalk(p, []dialogueLine{
				playerLine(animNeutral, "Nothing sorry. I have to be going now."),
				drewLine(animContent, "Oh, bye then."),
			}, nil)
		}},
	})
}

func (s *state) drewHolding(count int) dialogueLine {
	switch {
	case count == 1:
		return drewLine(animNeutral, "I am only holding onto one bucket for ya.")
	case count >= quarryManyBuckets:
		return drewLine(animNeutral2, fmt.Sprintf(
			"I am holding onto %s buckets for ya. Why would ya want so many buckets?",
			quarryAmount(count)))
	default:
		return drewLine(animNeutral, fmt.Sprintf(
			"I am holding onto %s buckets for ya.", quarryAmount(count)))
	}
}

// drewDepositBuckets: noted or unnoted empty buckets, up to
// the 25,000 Drew holds.
func (s *state) drewDepositBuckets(p *game.Player) {
	ids := s.resolveIDs()
	bucketIDs := []int{ids.bucketEmpty, ids.bucketCert}
	held := 0
	for _, id := range bucketIDs {
		if id >= 0 {
			held += p.Inventory().GetAmount(id)
		}
	}
	if held <= 0 {
		s.drewTalk(p, []dialogueLine{drewLine(animContent,
			"You haven't got any buckets for me to hold.")}, nil)
		return
	}
	if s.quarryBuckets(p) >= quarryMaxBuckets {
		s.drewTalk(p, []dialogueLine{drewLine(animNeutral,
			"I can't hold any more buckets for you.")}, nil)
		return
	}
	s.quarryAskAmount(p, "How many buckets do you wish to deposit?", func(count int) {
		if count <= 0 {
			s.drewTalk(p, []dialogueLine{drewLine(animContent,
				"You can't deposit zero buckets.")}, nil)
			return
		}
		left := min(count, quarryMaxBuckets-s.quarryBuckets(p))
		for _, id := range bucketIDs {
			if id < 0 || left <= 0 {
				continue
			}
			taken := min(left, p.Inventory().GetAmount(id))
			if taken <= 0 {
				continue
			}
			p.Inventory().DeleteNumber(id, taken)
			left -= taken
			p.SetAttribute(quarryBucketsAttr, s.quarryBuckets(p)+taken)
		}
		p.Inventory().RefreshItems()
		s.drewTalk(p, []dialogueLine{s.drewHolding(s.quarryBuckets(p))}, nil)
	})
}

func (s *state) drewCheck(p *game.Player) {
	line := drewLine(animNeutral2, fmt.Sprintf(
		"I have %s of your buckets and you've ground enough sandstone for %s buckets of sand.",
		quarryAmount(s.quarryBuckets(p)), quarryAmount(s.quarrySand(p))))
	if s.quarryBuckets(p) <= 0 || s.quarrySand(p) <= 0 {
		s.drewTalk(p, []dialogueLine{line}, nil)
		return
	}
	s.drewTalk(p, []dialogueLine{line,
		drewLine(animQuiz, "Would ya like to purchase some buckets of sand?")},
		func() {
			s.quarryChoose(p, "Select an option", []struct {
				label string
				run   func()
			}{
				{"Yes.", func() { s.drewClaimSand(p) }},
				{"No.", func() {
					s.drewTalk(p, []dialogueLine{drewLine(animNeutral, "Ok, goodbye.")}, nil)
				}},
			})
		})
}

// quarryDeliverable: how many of wanted noted sand the
// inventory takes; paying every coin frees the coins' slot.
func quarryDeliverable(p *game.Player, note, wanted, coins int) int {
	addable := p.Inventory().GetAddableAmount(game.NewItem(note, wanted))
	if addable > 0 || coins != wanted*quarrySandPrice {
		return addable
	}
	if p.Inventory().GetAmount(note) > 0 {
		return 0
	}
	return wanted
}

// drewClaimSand: buckets of sand, noted, 50 coins each.
func (s *state) drewClaimSand(p *game.Player) {
	ids := s.resolveIDs()
	if min(s.quarryBuckets(p), s.quarrySand(p)) <= 0 {
		s.drewTalk(p, []dialogueLine{drewLine(animNeutral3,
			"Ya don't have any buckets of sand to withdraw. Ya need to give me empty buckets, and grind sandstone in my grinder, then I'll sell ya buckets of sand.")}, nil)
		return
	}
	if p.Inventory().GetAmount(ids.coins) < quarrySandPrice {
		s.drewTalk(p, []dialogueLine{drewLine(animNeutral3, quarryPoorLine)}, nil)
		return
	}
	s.quarryAskAmount(p, "How many buckets of sand do ya want? (50 coins each)", func(count int) {
		if count <= 0 {
			s.drewTalk(p, []dialogueLine{drewLine(animAngry2,
				"Come back when ya actually want some buckets of sand.")}, nil)
			return
		}
		coins := p.Inventory().GetAmount(ids.coins)
		wanted := min(count, s.quarryBuckets(p), s.quarrySand(p), coins/quarrySandPrice)
		if wanted <= 0 {
			s.drewTalk(p, []dialogueLine{drewLine(animNeutral3, quarryPoorLine)}, nil)
			return
		}
		given := quarryDeliverable(p, ids.sandCert, wanted, coins)
		if given <= 0 {
			s.drewTalk(p, []dialogueLine{drewLine(animNeutral3,
				"Ya don't have room in your pack for the sand.")}, nil)
			return
		}
		p.Inventory().DeleteNumber(ids.coins, given*quarrySandPrice)
		p.Inventory().Add(game.NewItem(ids.sandCert, given), true)
		p.Inventory().RefreshItems()
		p.SetAttribute(quarryBucketsAttr, s.quarryBuckets(p)-given)
		p.SetAttribute(quarrySandAttr, s.quarrySand(p)-given)
		s.drewTalk(p, []dialogueLine{drewLine(animHappy2,
			"If ya need any more sand, please come back and use Sandstorm again.")}, nil)
	})
}

const quarryPoorLine = "Ya do not have enough money to withdraw even one bucket of sand; I charge 50 coins per bucket. Come back to me when ya have more money."

// quarryGrind: every unnoted sandstone goes in at once, up to
// the 25,000 buckets' worth Sandstorm holds.
func (s *state) quarryGrind(p *game.Player) {
	ids := s.resolveIDs()
	held := false
	for id := range ids.sandstone {
		if p.Inventory().GetAmount(id) > 0 {
			held = true
		}
	}
	if !held {
		p.SendMessage("You do not have any sandstone to grind.")
		return
	}
	ground := 0
	for id, per := range ids.sandstone {
		fits := (quarryMaxSand - s.quarrySand(p) - ground) / per
		count := min(p.Inventory().GetAmount(id), max(0, fits))
		if count <= 0 {
			continue
		}
		p.Inventory().DeleteNumber(id, count)
		ground += count * per
	}
	p.Inventory().RefreshItems()
	p.SetAttribute(quarrySandAttr, s.quarrySand(p)+ground)
	p.SendMessage(fmt.Sprintf(
		"The grinder is holding enough sandstone for %s buckets of sand.",
		quarryAmount(s.quarrySand(p))))
}

func (s *state) isGrinder(objectID int) bool {
	grinder := s.resolveIDs().grinderLoc
	return grinder >= 0 && objectID == grinder
}

func (s *state) isDrew(npcID int) bool {
	drew := s.resolveIDs().drewNPC
	return drew >= 0 && npcID == drew
}

// DesertQuarryPlugin is the registered plugin value.
var DesertQuarryPlugin = plugins.Plugin{
	Name:        "DesertQuarry",
	Description: "Desert Quarry's grinder and Drew: ground sandstone becomes buckets of sand that Drew sells for 50 coins each.",
	Members:     true,
	Register: func(api *plugins.Api) {
		registerShared(api)
		api.PersistAttribute(quarryBucketsAttr, 0)
		api.PersistAttribute(quarrySandAttr, 0)
		api.OnNpcInteraction("Drew", map[string]plugins.NpcInteractionHandler{
			"Talk-to": func(event *plugins.NpcInteractionEvent) bool {
				if !shared.isDrew(event.NpcID) {
					return false
				}
				shared.drewTalk(event.Player, []dialogueLine{
					drewLine(animQuiz, "Hey there, what can I do for ya?"),
				}, func() { shared.drewMenu(event.Player) })
				return true
			},
			"Claim Sand": func(event *plugins.NpcInteractionEvent) bool {
				if !shared.isDrew(event.NpcID) {
					return false
				}
				shared.drewClaimSand(event.Player)
				return true
			},
			"Check": func(event *plugins.NpcInteractionEvent) bool {
				if !shared.isDrew(event.NpcID) {
					return false
				}
				shared.drewCheck(event.Player)
				return true
			},
			"Deposit buckets": func(event *plugins.NpcInteractionEvent) bool {
				if !shared.isDrew(event.NpcID) {
					return false
				}
				shared.drewDepositBuckets(event.Player)
				return true
			},
		})
		api.OnObjectInteractionNamed("Grinder", map[string]plugins.ObjectInteractionHandler{
			"Deposit": func(event *plugins.ObjectInteractionEvent) bool {
				if !shared.isGrinder(event.ObjectID) {
					return false
				}
				shared.quarryGrind(event.Player)
				return true
			},
		})
		api.OnItemOnObject(func(event *plugins.ItemOnObjectEvent) {
			if event == nil || event.Handled || !shared.isGrinder(event.ObjectID) {
				return
			}
			ids := shared.resolveIDs()
			baseID := event.ItemID
			noted := false
			if defs := event.Player.ItemDefinitions(); defs != nil {
				noted = defs.IsNoted(event.ItemID)
				if noted {
					baseID = defs.UnNote(event.ItemID)
				}
			}
			if _, ok := ids.sandstone[baseID]; !ok {
				return
			}
			event.Handled = true
			if noted {
				shared.drewTalk(event.Player, []dialogueLine{drewLine(animContent2,
					"Sorry mate, ya can't turn noted sandstone into sand. Come back with some real sandstone.")}, nil)
				return
			}
			shared.quarryGrind(event.Player)
		}, nil)
	},
}
