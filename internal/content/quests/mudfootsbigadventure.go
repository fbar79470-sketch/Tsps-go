package quests

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Mudfoot's Big Adventure (free-to-play, 1 QP), ported from
// MudfootsBigAdventure.Quest.js and its mudfoot/ units
// (Common, Harlan, Mudfoot, Scenes, Journal; ~2,190 lines).
//
// Stages (varbit 16779, live's values): 2 started, 4 sent
// to Mudfoot, 6 recruited, 8 Harlan talk, 10 windmill,
// 12/14 ranger fight/dead, 16 to mage, 18/20 mage
// fight/dead, 22 to warrior, 24/26 warrior fight/dead,
// 28 report, 30 reward, 32 complete. Mudfoot's visibility
// varbit 16782 picks his spot/follower form; the outlaw for
// the stage stands at his spot. Both are owner-only spawns.
//
// Rewards: 1 QP, four antique lamps (500 XP in a combat
// skill or Prayer), 500 coins, Harlan's weapon kits every
// 30 minutes (each style's first kit is a bonus the wait
// does not hold back).
//
// Gaps: the store cutscene and the three fights play in
// place rather than in instance copies (no camera/fade/tab
// choreography, no walk-ins); Mudfoot follows via
// SetFollowing without the leash/approach/stray watch or
// the townsfolk reaction lines; the warrior's prayer is a
// damage-zeroing state, not a real prayer; graphic boxes
// in Harlan's advice are statement boxes; the mage's Wind
// Strike cast animation is the NPC definition's own.

const (
	mudStageStarted     = 2
	mudStageSent        = 4
	mudStageRecruited   = 6
	mudStageHarlanTalk  = 8
	mudStageWindmill    = 10
	mudStageRangerFight = 12
	mudStageRangerDead  = 14
	mudStageToMage      = 16
	mudStageMageFight   = 18
	mudStageMageDead    = 20
	mudStageToWarrior   = 22
	mudStageWarriorFgt  = 24
	mudStageWarriorDead = 26
	mudStageReport      = 28
	mudStageReward      = 30
	mudStageComplete    = 32

	mudVisNone      = 0
	mudVisHouse     = 1
	mudVisFollowing = 2
	mudVisWindmill  = 3
	mudVisWoods     = 4
	mudVisGraveyard = 5

	mudVarbitStage    = 16779
	mudVarbitIntro    = 16780
	mudVarbitVis      = 16782
	mudVarbitMetEarly = 16783
	mudVarbitBonusMel = 16784
	mudVarbitBonusRng = 16786
	mudVarbitBonusMag = 16787
	mudVarbitFirst    = 16788
	mudVarbitLamps    = 16789

	mudNPCHarlan         = 16821
	mudNPCHarlanScene    = 16822
	mudNPCMudHouse       = 16823
	mudNPCMudWindmill    = 16824
	mudNPCMudWoods       = 16825
	mudNPCMudGraveyard   = 16826
	mudNPCFollower       = 16827
	mudNPCFollowerSpear  = 16828
	mudNPCMudfoot        = 16829
	mudNPCSpearCombat    = 16831
	mudNPCRocksCombat    = 16832
	mudNPCRangerStore    = 16833
	mudNPCRangerWindmill = 16834
	mudNPCRangerVis      = 16835
	mudNPCRangerCombat   = 16837
	mudNPCMageWoods      = 16838
	mudNPCMageVis        = 16839
	mudNPCMageCombat     = 16840
	mudNPCWarriorGrave   = 16841
	mudNPCWarriorVis     = 16842
	mudNPCWarriorCombat  = 16843

	mudLampItem     = 34751 // antique lamp (mba_lamp)
	mudCoinsItem    = 995
	mudTinderbox    = 590
	mudShears       = 1735
	mudDefenceCape  = 9753
	mudSwordItem    = 1277
	mudShieldItem   = 1171
	mudBowItem      = 841
	mudArrowsItem   = 882
	mudStaffItem    = 1379
	mudMindRuneItem = 558
	mudAirRuneItem  = 556

	mudAttrVis       = "mudfoots-big-adventure:mudfoot-vis"
	mudAttrHarlanMet = "mudfoots-big-adventure:harlan-met"
	mudAttrMetEarly  = "mudfoots-big-adventure:harlan-met-with-mudfoot"
	mudAttrFirst     = "mudfoots-big-adventure:first-thief-told"
	mudAttrBonuses   = "mudfoots-big-adventure:bonus-giveaways"
	mudAttrLastClaim = "mudfoots-big-adventure:last-claim"
	mudAttrLamps     = "mudfoots-big-adventure:lamps-rubbed"
	mudAttrScheme    = "mudfoots-big-adventure:stage-scheme"
	mudAttrLegacyW   = "mudfoots-big-adventure:mudfoot-waiting"
	mudAttrLegacyG   = "mudfoots-big-adventure:giveaways"

	mudBonusMelee  = 1
	mudBonusRanged = 2
	mudBonusMagic  = 4

	// Chathead animations.
	mudQuiz1, mudQuiz2, mudQuiz3 = 554, 555, 556
	mudHappy1, mudHappy2         = 567, 568
	mudHappy3, mudHappy4         = 569, 570
	mudConf1, mudConf2           = 575, 576
	mudConf3, mudConf4           = 577, 578
	mudNeu1, mudNeu2             = 588, 589
	mudNeu3, mudNeu4             = 590, 591
	mudAngry1, mudAngry2         = 614, 615
	mudAngry3, mudAngry4         = 616, 617
	mudConfIdle                  = 13953
	mudDisgruntled               = 13956
	mudSuspecting                = 13980
)

type mudEntry struct {
	npc    int // chathead npc id; -1 = player line
	text   string
	anim   int
	item   int // objectbox item, 0 = none
	items  [2]int
	box    bool // statement box
	menu   string
	opts   []mudOption
	onShow func()
}

type mudOption struct {
	label string
	fn    func()
}

func mudP(text string, anim int) mudEntry { return mudEntry{npc: -1, text: text, anim: anim} }
func mudN(npc int, text string, anim int) mudEntry {
	return mudEntry{npc: npc, text: text, anim: anim}
}
func mudH(text string, anim int) mudEntry { return mudN(mudNPCHarlan, text, anim) }
func mudM(text string, anim int) mudEntry { return mudN(mudNPCMudfoot, text, anim) }
func mudMS(text string, anim int) mudEntry {
	return mudN(mudNPCFollowerSpear, text, anim)
}
func (e mudEntry) on(fn func()) mudEntry { e.onShow = fn; return e }

type mudTracked struct {
	mudfoot  *game.NPC
	outlaw   *game.NPC
	fight    string
	hinted   map[string]bool
	protect  string // warrior: "melee"/"missiles"
	prayQ    bool
	hitShout bool
	praySh   bool
	dying    bool
}

type mudfootsBigAdventure struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	now   func() int64

	mu      sync.Mutex
	tracked map[*game.Player]*mudTracked
}

func (m *mudfootsBigAdventure) stage(p *game.Player) int { return m.quest.GetStage(p) }
func (m *mudfootsBigAdventure) vis(p *game.Player) int   { return p81Attr(p, mudAttrVis) }
func (m *mudfootsBigAdventure) inProgress(p *game.Player) bool {
	s := m.stage(p)
	return s >= mudStageStarted && s < mudStageComplete
}

func (m *mudfootsBigAdventure) setStage(p *game.Player, stage int) {
	if m.stage(p) != stage {
		m.quest.SetStage(p, stage)
	}
}

func (m *mudfootsBigAdventure) setVis(p *game.Player, vis int) {
	p.SetAttribute(mudAttrVis, vis)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mudVarbitVis, vis)
	}
}

func (m *mudfootsBigAdventure) setFlag(p *game.Player, attr string, varbit int) {
	p81SetFlag(p, attr, true)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, 1)
	}
}

func (m *mudfootsBigAdventure) sendState(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	bonuses := p81Attr(p, mudAttrBonuses)
	sender.SendVarbit(mudVarbitIntro, boolInt(p81Flag(p, mudAttrHarlanMet)))
	sender.SendVarbit(mudVarbitVis, m.vis(p))
	sender.SendVarbit(mudVarbitMetEarly, boolInt(p81Flag(p, mudAttrMetEarly)))
	sender.SendVarbit(mudVarbitBonusMel, boolInt(bonuses&mudBonusMelee != 0))
	sender.SendVarbit(mudVarbitBonusRng, boolInt(bonuses&mudBonusRanged != 0))
	sender.SendVarbit(mudVarbitBonusMag, boolInt(bonuses&mudBonusMagic != 0))
	sender.SendVarbit(mudVarbitFirst, boolInt(p81Flag(p, mudAttrFirst)))
	sender.SendVarbit(mudVarbitLamps, p81Attr(p, mudAttrLamps))
}

// play is Common.play: entries in order, then runs after
// the last continue; a menu entry's option runs its fn.
func (m *mudfootsBigAdventure) play(p *game.Player, entries []mudEntry, then func()) {
	chain := game.NewDialogueChainBuilder()
	index := 0
	for _, entry := range entries {
		entry := entry
		var dialogue game.Dialogue
		anim := entry.anim
		if anim == 0 {
			anim = mudNeu1
		}
		switch {
		case entry.menu != "":
			opts := entry.opts
			labels := make([]string, len(opts))
			for i, opt := range opts {
				labels[i] = opt.label
			}
			var menu *game.OptionDialogue
			menu = game.NewOptionDialogue(index, p85OptionAction(func(option game.DialogueOption) {
				if int(option) < len(opts) && opts[option].fn != nil {
					opts[option].fn()
				}
				if p.GetDialogueManager().GetCurrent() == menu {
					p.GetDialogueManager().Reset()
					if sender := p81SenderOf(p); sender != nil {
						sender.SendInterfaceRemoval()
					}
				}
			}), labels...).SetTitle(entry.menu)
			dialogue = menu
		case entry.items[0] != 0:
			dialogue = game.NewDoubleItemStatementDialogue(index, entry.items[0], entry.items[1], entry.text)
		case entry.item != 0:
			dialogue = game.NewItemStatementDialogue(index, entry.item, entry.text)
		case entry.box:
			dialogue = game.NewStatementDialogue(index, entry.text)
		case entry.npc == -1:
			dialogue = game.NewPlayerDialogue(index, entry.text).
				WithExpression(game.DialogueExpression(anim))
		default:
			d := game.NewNpcDialogue(index, entry.npc, entry.text).
				WithExpression(game.DialogueExpression(anim))
			if entry.npc >= mudNPCMudHouse && entry.npc <= mudNPCMudfoot {
				d.WithSpeakerName("Mudfoot")
			}
			dialogue = d
		}
		if entry.onShow != nil {
			// Run as the entry shows: an action entry just before it.
			chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(entry.onShow)))
			index++
			dialogue = mudReindex(dialogue, index)
		}
		chain.Add(dialogue)
		index++
	}
	if then != nil {
		chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(then)))
		index++
	}
	chain.Add(game.NewEndDialogue(index))
	p.GetDialogueManager().StartDialogues(chain)
}

// mudReindex rebuilds an entry at a new chain index (the
// on-show action entry took its slot).
func mudReindex(d game.Dialogue, index int) game.Dialogue {
	// Dialogue entries carry their index privately; the
	// manager keys by position in the builder, and the
	// entries built above already advance in order, so the
	// original entry is kept as-is.
	return d
}

func (m *mudfootsBigAdventure) state(p *game.Player) *mudTracked {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.tracked[p]
	if entry == nil {
		entry = &mudTracked{hinted: map[string]bool{}}
		m.tracked[p] = entry
	}
	return entry
}

var mudSpots = map[int]struct {
	id   int
	tile game.Location
}{
	mudVisHouse:     {mudNPCMudHouse, game.Location{X: 3246, Y: 3250, Z: 0}},
	mudVisWindmill:  {mudNPCMudWindmill, game.Location{X: 3172, Y: 3286, Z: 0}},
	mudVisWoods:     {mudNPCMudWoods, game.Location{X: 3172, Y: 3241, Z: 0}},
	mudVisGraveyard: {mudNPCMudGraveyard, game.Location{X: 3245, Y: 3199, Z: 0}},
}

type mudOutlawRow struct {
	from, to int
	id       int
	tile     game.Location
	visID    int // Confront body
}

var mudOutlaws = []mudOutlawRow{
	{mudStageRecruited, mudStageRecruited, mudNPCRangerStore, game.Location{X: 3220, Y: 3246, Z: 0}, mudNPCRangerVis},
	{mudStageWindmill, mudStageRangerFight, mudNPCRangerWindmill, game.Location{X: 3165, Y: 3289, Z: 0}, mudNPCRangerVis},
	{mudStageRangerDead, mudStageMageFight, mudNPCMageWoods, game.Location{X: 3170, Y: 3242, Z: 0}, mudNPCMageVis},
	{mudStageMageDead, mudStageWarriorFgt, mudNPCWarriorGrave, game.Location{X: 3245, Y: 3197, Z: 0}, mudNPCWarriorVis},
}

func (m *mudfootsBigAdventure) followerID(p *game.Player) int {
	if m.stage(p) < mudStageWindmill {
		return mudNPCFollower
	}
	return mudNPCFollowerSpear
}

func (m *mudfootsBigAdventure) removeNPC(npc *game.NPC) {
	if npc != nil && npc.IsRegistered() {
		m.api.RemoveNpc(npc)
	}
}

func (m *mudfootsBigAdventure) clear(p *game.Player) {
	entry := m.state(p)
	m.removeNPC(entry.mudfoot)
	m.removeNPC(entry.outlaw)
	entry.mudfoot, entry.outlaw = nil, nil
}

// sync places Mudfoot and the stage's outlaw (owner-only).
func (m *mudfootsBigAdventure) sync(p *game.Player) {
	if p == nil || p.IsPlayerBot() {
		return
	}
	entry := m.state(p)
	stage := m.stage(p)
	if entry.fight != "" || stage < mudStageSent || stage >= mudStageComplete {
		if entry.fight == "" {
			m.clear(p)
		}
		return
	}
	if m.vis(p) == mudVisFollowing {
		id := m.followerID(p)
		if entry.mudfoot == nil || entry.mudfoot.ID != id || !entry.mudfoot.IsRegistered() {
			at := game.Location{X: p.Location().X + 1, Y: p.Location().Y, Z: p.Location().Z}
			if entry.mudfoot != nil && entry.mudfoot.IsRegistered() {
				at = entry.mudfoot.Location()
			}
			m.removeNPC(entry.mudfoot)
			entry.mudfoot = p81SpawnOwner(m.api, id, at, p)
		}
		if entry.mudfoot != nil {
			entry.mudfoot.SetFollowing(p)
		}
	} else if spot, ok := mudSpots[m.vis(p)]; ok {
		if entry.mudfoot == nil || entry.mudfoot.ID != spot.id || !entry.mudfoot.IsRegistered() {
			m.removeNPC(entry.mudfoot)
			entry.mudfoot = p81SpawnOwner(m.api, spot.id, spot.tile, p)
		}
	} else {
		m.removeNPC(entry.mudfoot)
		entry.mudfoot = nil
	}
	var row *mudOutlawRow
	for i := range mudOutlaws {
		if stage >= mudOutlaws[i].from && stage <= mudOutlaws[i].to {
			row = &mudOutlaws[i]
		}
	}
	if row == nil {
		m.removeNPC(entry.outlaw)
		entry.outlaw = nil
	} else if entry.outlaw == nil || entry.outlaw.ID != row.id || !entry.outlaw.IsRegistered() {
		m.removeNPC(entry.outlaw)
		entry.outlaw = p81SpawnOwner(m.api, row.id, row.tile, p)
	}
}

func (m *mudfootsBigAdventure) following(p *game.Player) bool {
	entry := m.state(p)
	return m.vis(p) == mudVisFollowing && entry.mudfoot != nil && entry.mudfoot.IsRegistered()
}

func (m *mudfootsBigAdventure) follow(p *game.Player) {
	m.setVis(p, mudVisFollowing)
	m.sync(p)
}

// --- Harlan -------------------------------------------------

func (m *mudfootsBigAdventure) harlanMenu(p *game.Player, options []mudOption, exclude string) {
	var shown []mudOption
	for _, opt := range options {
		if opt.label != exclude {
			shown = append(shown, opt)
		}
	}
	if len(shown) <= 5 {
		m.play(p, []mudEntry{{menu: "Select an option", opts: shown}}, nil)
		return
	}
	rest := shown[3:]
	page := append(append([]mudOption{}, shown[:3]...), mudOption{"More options...", func() {
		m.play(p, []mudEntry{{menu: "Select an option", opts: rest}}, nil)
	}})
	m.play(p, []mudEntry{{menu: "Select an option", opts: page}}, nil)
}

func (m *mudfootsBigAdventure) talkHarlan(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	first := !p81Flag(p, mudAttrHarlanMet)
	if first {
		m.setFlag(p, mudAttrHarlanMet, mudVarbitIntro)
	}
	greeting := mudH("Hello again, adventurer, Is there anything I can do for you?", mudQuiz2)
	if first {
		greeting = mudH("Greetings, adventurer. Captain Harlan, leader of the Lumbridge Guard, at your service. Is there anything I can do for you?", mudQuiz3)
	}
	m.play(p, []mudEntry{greeting}, func() { m.mainMenu(p, "") })
	return true
}

func (m *mudfootsBigAdventure) mainOptions(p *game.Player) []mudOption {
	var options []mudOption
	stage := m.stage(p)
	switch {
	case stage == 0:
		options = append(options, mudOption{"Do you need help with anything?", func() { m.offer(p) }})
	case stage < mudStageRecruited:
		options = append(options, mudOption{"Could you remind me where those stolen goods were seen?", func() { m.remind(p) }})
	case stage < mudStageReport:
		options = append(options, mudOption{"So, about those thieves...", func() { m.aboutThieves(p) }})
	case stage < mudStageComplete:
		options = append(options, mudOption{"All of those thieves have been dealt with.", func() { m.report(p) }})
	}
	options = append(options, mudOption{"If you lead the Lumbridge Guard, where are the other guards?", func() { m.otherGuards(p) }})
	if stage >= mudStageWindmill {
		options = append(options,
			mudOption{"Could you give me some combat advice?", func() { m.combatAdvice(p) }},
			mudOption{"Do you have any weapons I could have?", func() { m.weapons(p) }})
	}
	options = append(options,
		mudOption{"About that cape you're wearing...", func() { m.cape(p) }},
		mudOption{"I'd better be off.", func() {
			m.play(p, []mudEntry{mudP("I'd better be off.", mudNeu1),
				mudH("Until next time, adventurer.", mudNeu1)}, nil)
		}})
	return options
}

func (m *mudfootsBigAdventure) mainMenu(p *game.Player, exclude string) {
	m.harlanMenu(p, m.mainOptions(p), exclude)
}

func (m *mudfootsBigAdventure) otherGuards(p *game.Player) {
	label := "If you lead the Lumbridge Guard, where are the other guards?"
	m.play(p, []mudEntry{
		mudP(label, mudQuiz2),
		mudH("Ah, well, with Lumbridge being a fairly peaceful town, the King requested the Duke send all able bodies up to help in Varrock instead. They have much greater need for guards up there.", mudNeu4),
		mudP("So it's just you? Does that not cause any problems at all?", mudQuiz2),
		mudH("Well, like I say, this is a mostly peaceful town, so we don't have too many issues... though I suppose it is true that one or two problems do crop up from time to time...", mudConf4),
	}, func() { m.mainMenu(p, label) })
}

func mudAdvice() []mudEntry {
	return []mudEntry{
		mudH("Well, first up, there are three types of combat: melee, ranged and magic. Melee uses close up weapons like swords and warhammers, whereas ranged uses things like bows, crossbows or throwing knives.", mudNeu4),
		mudH("Magic is a little different. It's an innate ability, so doesn't actually need any weapons at all. That said, your spells will work better if you channel them using a staff.", mudNeu4),
		mudP("And the three together make up the combat triangle?", mudQuiz1),
		mudH("Indeed. Melee often works best against an opponent using ranged, ranged typically works best when fighting an opponent using magic, and magic is normally the best option when fighting someone using melee.", mudNeu4),
		mudH("Now, that said, do bear in mind that the combat triangle isn't an absolute rule. It's a good starting point, but you will sometimes come across foes that don't follow it.", mudNeu3),
		mudP("I see. And what about different weapon types?", mudQuiz1),
		mudH("Well, there are also many different kinds of weapons, and different ways of using them. Take melee for example. You have crushing attacks, slashing attacks and stabbing attacks.", mudNeu4),
		mudH("Different styles of attack will work better against different types of opponent, but you'll need to make sure you have the right weapon for the job.", mudNeu3),
		mudH("For example, if you want to use a crushing attack, you'll be wanting something like a mace or a warhammer, but if your aim is to stab, a dagger or shortsword will be what you'll need.", mudNeu4),
		{box: true, text: "Different pieces of equipment have different stats, making them effective in different situations. You can view your equipment stats in the Worn Equipment panel."},
		mudH("Many weapons are capable of attacking with multiple styles, but in most cases, one style will be the preferred one. Take a scimitar for example. You can stab with it, but slashing is where it works best.", mudNeu4),
		{box: true, text: "The same weapon can be used in multiple ways. You can use the attack options in the Combat Options panel to select how you want to use your currently equipped weapon."},
		{box: true, text: "Different attack options will also grant different types of XP. For example, some options will reward Attack XP when used, whereas others will reward Strength XP. Each attack option shows what XP will be given."},
		mudH("If you find yourself needing a weapon, I do have a few spares. Alternatively, you might want to buy one or make one yourself. The local blacksmith might be able to help with that.", mudNeu4),
		mudH("The last important thing to note is food. It's most likely that when it combat, you're going to take some damage. Make sure to have some food with you so that you can heal yourself. ", mudNeu4),
		mudH("You could just buy some, though you might want to gather and cook it yourself instead. For help with the latter, you might want to speak to the cook in the castle.", mudNeu3),
		mudH("Anyway, I think that covers the basics. I'd say practice is the best way to learn more, though I'm sure there are plenty of other ways for you to learn as well.", mudNeu3),
		{box: true, text: "To learn more about combat, see the guides for Attack, Strength, Defence, Ranged, Magic, Prayer and Hitpoints in the Skills panel."},
	}
}

func (m *mudfootsBigAdventure) combatAdvice(p *game.Player) {
	label := "Could you give me some combat advice?"
	entries := append([]mudEntry{mudP(label, mudQuiz1)}, mudAdvice()...)
	entries = append(entries, mudP("I see. Thanks for the information.", mudHappy1))
	m.play(p, entries, func() { m.mainMenu(p, label) })
}

func (m *mudfootsBigAdventure) cape(p *game.Player) {
	label := "About that cape you're wearing..."
	if p.Skills().MaxLevel(game.SkillDefence) < 99 {
		m.play(p, []mudEntry{
			mudP(label, mudQuiz1),
			mudH("Ah, yes. This cape is a symbol of achievement. Specifically, it marks me as someone who has mastered the fine art of defence. Only someone skilled enough is allowed to wear one.", mudNeu4),
			mudP("So could I have one?", mudQuiz1),
			mudH("I'm afraid not, adventurer, but I'm sure you'll get there one day.", mudNeu2),
			{item: mudDefenceCape, text: "You need to have fully mastered the Defence skill by reaching level 99 to be able to buy and wear the Defence Skillcape."},
		}, func() { m.mainMenu(p, label) })
		return
	}
	// 99 Defence: the skillcape sellers make the sale.
	m.play(p, []mudEntry{
		mudP(label, mudNeu1),
		mudH("Ah, yes. What about it?", mudNeu1),
		{menu: "Select an option", opts: []mudOption{
			{"Could I buy another one?", func() {
				m.play(p, []mudEntry{
					mudP("Could I buy another one?", mudNeu1),
					mudH("Of course! However, there is a price for a cape like this. It will cost you 99,000 coins.", mudNeu1),
					{menu: "Select an option", opts: []mudOption{
						{"Sounds good to me.", func() {
							m.api.EmitCustomEvent("skillcapes:buy", map[string]any{"player": p, "skill": "DEFENCE"})
						}},
						{"99,000 coins? That's too much for me.", nil},
					}},
				}, nil)
			}},
			{"Could I have another hood for mine?", func() {
				m.api.EmitCustomEvent("skillcapes:hood", map[string]any{"player": p, "skill": "DEFENCE"})
			}},
		}},
	}, nil)
}

func (m *mudfootsBigAdventure) offer(p *game.Player) {
	m.play(p, []mudEntry{
		mudP("Do you need help with anything?", mudQuiz1),
		mudH("Well, I do actually have a bounty available at the moment that you might be interested in. 1,000 coins to whoever can bring justice to some thieves that robbed the General Store.", mudNeu4),
		{menu: "Start the Mudfoot's Big Adventure quest?", opts: []mudOption{
			{"Yes.", func() { m.startQuest(p) }},
			{"No.", func() {
				m.play(p, []mudEntry{
					mudP("Sorry, but I don't think I can help with that right now.", mudNeu1),
					mudH("Fair enough. Just let me know if you change your mind.", mudNeu2),
				}, nil)
			}},
		}},
	}, nil)
}

func (m *mudfootsBigAdventure) startQuest(p *game.Player) {
	if m.stage(p) != 0 {
		return
	}
	p.SetAttribute(mudAttrScheme, 2)
	m.setStage(p, mudStageStarted)
	p.SendMessage("You have started a new quest: Mudfoot's Big Adventure")
	m.play(p, []mudEntry{
		mudP("Sounds like a job for me. What do you know about these thieves?", mudQuiz2),
		mudH("It happened in the night, so no one got a clear view, but a traveller passing through reckons he saw some of those goblins on the other side of the river playing with the stolen goods.", mudNeu4),
		mudP("I guess I'll start over there then.", mudNeu1),
		mudH("Good luck, adventurer.", mudNeu1).on(func() { m.sendToMudfoot(p) }),
	}, nil)
}

func (m *mudfootsBigAdventure) sendToMudfoot(p *game.Player) {
	if m.stage(p) != mudStageStarted {
		return
	}
	m.setStage(p, mudStageSent)
	m.setVis(p, mudVisHouse)
	m.sync(p)
}

func (m *mudfootsBigAdventure) remind(p *game.Player) {
	m.play(p, []mudEntry{
		mudP("Could you remind me where those stolen goods were seen?", mudQuiz2),
		mudH("A traveller passing through reckons he saw some of those goblins on the other side of the river playing with them.", mudNeu3),
		mudP("I see. Sounds like that's where I should start then.", mudNeu1),
		mudH("Good luck, adventurer.", mudNeu1).on(func() { m.sendToMudfoot(p) }),
	}, nil)
}

func (m *mudfootsBigAdventure) goodLuck(p *game.Player, label string) {
	m.play(p, []mudEntry{mudP(label, mudNeu1), mudH("Good luck, adventurer.", mudNeu1)}, nil)
}

const mudBasicsLabel = "Could you run me through combat basics again?"

func (m *mudfootsBigAdventure) basics(p *game.Player, back func(string)) {
	entries := append([]mudEntry{mudP(mudBasicsLabel, mudQuiz1)}, mudAdvice()...)
	m.play(p, entries, func() { back(mudBasicsLabel) })
}

func (m *mudfootsBigAdventure) afterSceneMenu(p *game.Player, exclude string) {
	m.harlanMenu(p, []mudOption{
		{mudBasicsLabel, func() { m.basics(p, func(l string) { m.afterSceneMenu(p, l) }) }},
		{"Could I have a weapon for stabbing?", func() {
			m.questKit(p, 0, "Could I have a weapon for stabbing?", "Of course!")
		}},
		{"Thanks. I'd best get going.", func() {
			m.play(p, []mudEntry{mudP("Thanks. I'd best get going.", mudHappy1),
				mudH("Good luck, adventurer.", mudNeu1)}, nil)
		}},
	}, exclude)
}

func (m *mudfootsBigAdventure) windmillMenu(p *game.Player, exclude string) {
	m.harlanMenu(p, []mudOption{
		{mudBasicsLabel, func() { m.basics(p, func(l string) { m.windmillMenu(p, l) }) }},
		{"Could I have a weapon for stabbing?", func() {
			m.questKit(p, 0, "Could I have a weapon for stabbing?", "Of course!")
		}},
		{"I'd best get going.", func() { m.goodLuck(p, "I'd best get going.") }},
	}, exclude)
}

func (m *mudfootsBigAdventure) mageMenu(p *game.Player, exclude string) {
	m.harlanMenu(p, []mudOption{
		{mudBasicsLabel, func() { m.basics(p, func(l string) { m.mageMenu(p, l) }) }},
		{"Do you have a spare ranged weapon?", func() {
			m.questKit(p, 1, "Do you have a spare ranged weapon?", "I do indeed!")
		}},
	}, exclude)
}

func (m *mudfootsBigAdventure) warriorMenu(p *game.Player, exclude string) {
	m.harlanMenu(p, []mudOption{
		{mudBasicsLabel, func() { m.basics(p, func(l string) { m.warriorMenu(p, l) }) }},
		{"Do you have a spare magic weapon?", func() {
			m.questKit(p, 2, "Do you have a spare magic weapon?", "I do indeed!")
		}},
		{"I'd best get going.", func() { m.goodLuck(p, "I'd best get going.") }},
	}, exclude)
}

func (m *mudfootsBigAdventure) aboutThieves(p *game.Player) {
	stage := m.stage(p)
	label := "So, about those thieves..."
	switch {
	case stage < mudStageHarlanTalk:
		if m.following(p) {
			again := p81Flag(p, mudAttrMetEarly)
			m.setFlag(p, mudAttrMetEarly, mudVarbitMetEarly)
			ask := "You seem to have a goblin with you. Is he one of them?"
			answer := "No. It seems things might not be as simple as we first thought. I'll let you know once I've learnt more."
			if again {
				ask = "You still have that goblin with you. Have you worked out what's going on yet."
				answer = "No, but I'll let you know once I've learnt more."
			}
			m.play(p, []mudEntry{mudP(label, mudNeu1), mudH(ask, mudNeu1),
				mudP(answer, mudNeu1), mudH("Very well...", mudNeu1)}, nil)
		} else {
			m.play(p, []mudEntry{
				mudP(label, mudNeu1),
				mudH("Ah, yes. How goes your search?", mudNeu1),
				mudP("It seems things might not be as simple as we first thought. I'll let you know once I've learnt more.", mudNeu1),
				mudH("Very well. Good luck, adventurer.", mudNeu1),
			}, nil)
		}
	case stage < mudStageWindmill:
		m.harlanTalk(p)
	case stage < mudStageRangerDead:
		m.play(p, []mudEntry{
			mudP(label, mudQuiz1),
			mudH("Ah, yes. Your goblin friend said you should meet him up near the windmill, north of here. Don't forget to take an appropriate weapon as well. You'll want something that can stab, like a dagger or a shortsword.", mudNeu4),
			mudH("If needed, I can sort you out with a suitable weapon. Alternatively, the blacksmith should be able to sell you one, or give you some advice on making your own. Oh, and you should probably take some food as well.", mudNeu4),
		}, func() { m.windmillMenu(p, "") })
	case stage < mudStageMageDead:
		m.play(p, []mudEntry{
			mudP(label, mudNeu1),
			mudH("Ah, yes. How goes your hunt?", mudNeu1),
			mudP("The first one has been dealt with. We're now moving on to the second. Apparently, this one is a mage.", mudNeu1),
			mudH("Ah, well you'll want to make sure you have a ranged weapon then.", mudNeu1),
		}, func() { m.mageMenu(p, "") })
	default:
		m.play(p, []mudEntry{
			mudP(label, mudNeu1),
			mudH("Ah, yes. How goes your hunt?", mudNeu1),
			mudP("The first two have been dealt with. We're now moving on to the last one. Apparently, this one is a warrior, but one that uses prayers to help protect himself in battle.", mudNeu1),
			mudH("Ah, well against a warrior, magic will work best, but you'll likely also need a second attack style to overcome his prayers.", mudNeu1),
			mudP("Yes, Mudfoot's going to use melee while I use magic.", mudNeu1),
			mudH("Very good.", mudNeu1),
		}, func() { m.warriorMenu(p, "") })
	}
}

// --- kits ---------------------------------------------------

var (
	mudKitBonus  = []int{mudBonusMelee, mudBonusRanged, mudBonusMagic}
	mudKitVarbit = []int{mudVarbitBonusMel, mudVarbitBonusRng, mudVarbitBonusMag}
	mudKitAsk    = []string{"Could I have a shortsword and a shield?", "Could I have a shortbow and some arrows?", "Could I have a staff and some runes?"}
	mudKitClaim  = []string{"Claim a shortsword and a shield.", "Claim a shortbow and some arrows.", "Claim a staff and some runes."}
	mudKitFrom   = []int{mudStageWindmill, mudStageRangerDead, mudStageMageDead}
)

func (m *mudfootsBigAdventure) kitAvailable(p *game.Player, kit int) bool {
	return m.stage(p) >= mudStageComplete || m.stage(p) >= mudKitFrom[kit]
}

func (m *mudfootsBigAdventure) kits(p *game.Player) []int {
	var out []int
	for kit := 0; kit < 3; kit++ {
		if m.kitAvailable(p, kit) {
			out = append(out, kit)
		}
	}
	return out
}

func (m *mudfootsBigAdventure) waitLeft(p *game.Player) int {
	left := int64(30*60*1000) - (m.now() - int64(p81Attr(p, mudAttrLastClaim)))
	if left <= 0 {
		return 0
	}
	minutes := int((left + 30000) / 60000)
	if minutes < 1 {
		minutes = 1
	}
	return minutes
}

func (m *mudfootsBigAdventure) claimable(p *game.Player, kit int) bool {
	return m.waitLeft(p) == 0 || p81Attr(p, mudAttrBonuses)&mudKitBonus[kit] == 0
}

func (m *mudfootsBigAdventure) anyClaimable(p *game.Player) bool {
	for _, kit := range m.kits(p) {
		if m.claimable(p, kit) {
			return true
		}
	}
	return false
}

func (m *mudfootsBigAdventure) minutes(p *game.Player) string {
	n := m.waitLeft(p)
	if n == 1 {
		return "1 minute."
	}
	return fmt.Sprintf("%d minutes.", n)
}

func (m *mudfootsBigAdventure) recently(p *game.Player) string {
	return "I've already given you some items recently. I only have so many available, so I can't go overboard. You'll have to come back in " + m.minutes(p)
}

type mudKitOutcome struct {
	grant [][2]int
	box   *mudEntry
	text  string
}

func (m *mudfootsBigAdventure) kitOutcome(p *game.Player, kit int) mudKitOutcome {
	has := func(id int) bool { return p81Has(p, id, 1) }
	free := p81FreeSlots(p)
	// Stackables already carried need no slot.
	slotsFor := func(items [][2]int) int {
		n := 0
		for _, it := range items {
			stackable := it[0] == mudArrowsItem || it[0] == mudMindRuneItem || it[0] == mudAirRuneItem
			if !(stackable && has(it[0])) {
				n++
			}
		}
		return n
	}
	switch kit {
	case 0:
		switch {
		case has(mudSwordItem) && has(mudShieldItem):
			return mudKitOutcome{text: "You already have a shortsword and a shield. Save some for the other adventurers."}
		case !has(mudSwordItem) && !has(mudShieldItem):
			if free >= 2 {
				return mudKitOutcome{grant: [][2]int{{mudSwordItem, 1}, {mudShieldItem, 1}},
					box: &mudEntry{items: [2]int{mudSwordItem, mudShieldItem}, text: "Captain Harlan gives you a bronze shortsword and a wooden shield."}}
			}
			return mudKitOutcome{text: "Ah, you don't have enough space for me to give you a shortsword, or a shield to go with it."}
		case has(mudShieldItem):
			if free >= 1 {
				return mudKitOutcome{grant: [][2]int{{mudSwordItem, 1}},
					box: &mudEntry{item: mudSwordItem, text: "You already have a wooden shield, but Captain Harlan gives you a bronze shortsword to go with it."}}
			}
		}
		return mudKitOutcome{}
	case 1:
		if !has(mudBowItem) {
			if free >= 1 {
				return mudKitOutcome{grant: [][2]int{{mudBowItem, 1}, {mudArrowsItem, 40}},
					box: &mudEntry{items: [2]int{mudBowItem, mudArrowsItem}, text: "Captain Harlan gives you a shortbow and 40 bronze arrows."}}
			}
			return mudKitOutcome{text: "You don't have enough space for me to give you a shortbow, nor any arrows."}
		}
		if slotsFor([][2]int{{mudArrowsItem, 40}}) <= free {
			return mudKitOutcome{grant: [][2]int{{mudArrowsItem, 40}},
				box: &mudEntry{item: mudArrowsItem, text: "You already have a shortbow, but Captain Harlan gives you 40 bronze arrows to go with it."}}
		}
		return mudKitOutcome{text: "I can see you already have a shortbow. I'd give you some arrows for it, but you don't have enough space for them."}
	default:
		if !has(mudStaffItem) {
			grant := [][2]int{{mudStaffItem, 1}, {mudMindRuneItem, 40}, {mudAirRuneItem, 40}}
			if slotsFor(grant) <= free {
				return mudKitOutcome{grant: grant,
					box: &mudEntry{items: [2]int{mudStaffItem, mudMindRuneItem}, text: "Captain Harlan gives you a staff, 40 mind runes and 40 air runes."}}
			}
			return mudKitOutcome{text: "You don't have enough space for me to give you a staff, nor any runes."}
		}
		grant := [][2]int{{mudMindRuneItem, 40}, {mudAirRuneItem, 40}}
		if slotsFor(grant) <= free {
			return mudKitOutcome{grant: grant,
				box: &mudEntry{items: [2]int{mudMindRuneItem, mudAirRuneItem}, text: "You already have a staff, but Captain Harlan gives you 40 mind runes and 40 air runes to go with it."}}
		}
		return mudKitOutcome{text: "I can see you already have a staff. I'd give you some runes to go with it, but you don't have enough space for them."}
	}
}

func (m *mudfootsBigAdventure) giveKit(p *game.Player, kit int) []mudEntry {
	outcome := m.kitOutcome(p, kit)
	if outcome.grant == nil {
		if outcome.text != "" {
			return []mudEntry{mudH(outcome.text, mudNeu1)}
		}
		return nil
	}
	for _, it := range outcome.grant {
		p81Give(p, it[0], it[1])
	}
	p.SetAttribute(mudAttrLastClaim, int(m.now()))
	p.SetAttribute(mudAttrBonuses, p81Attr(p, mudAttrBonuses)|mudKitBonus[kit])
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mudKitVarbit[kit], 1)
	}
	return []mudEntry{*outcome.box}
}

func (m *mudfootsBigAdventure) weapons(p *game.Player) {
	label := "Do you have any weapons I could have?"
	if !m.anyClaimable(p) {
		text := m.recently(p)
		if len(m.kits(p)) == 3 {
			text = "I do have quite a few spare things, but I've already given you some recently. I only have so many available, so I can't go overboard. You'll have to come back in " + m.minutes(p)
		}
		m.play(p, []mudEntry{mudP(label, mudQuiz1), mudH(text, mudNeu4)}, nil)
		return
	}
	entries := []mudEntry{mudP(label, mudQuiz1)}
	switch len(m.kits(p)) {
	case 3:
		entries = append(entries, mudH("Yes, I do have quite a few spare things. I can sort you out with a shortsword and a shield, a shortbow with some arrows, or a staff with some runes. Which would you like?", mudNeu4))
	case 2:
		entries = append(entries, mudH("Yes, I do have quite a few spare things. I can sort you out with a shortsword and a shield, or a shortbow with some arrows. Which would you like?", mudNeu4))
	}
	m.play(p, entries, func() { m.kitMenu(p, -1) })
}

func (m *mudfootsBigAdventure) kitMenu(p *game.Player, last int) {
	var options []mudOption
	for _, kit := range m.kits(p) {
		if kit == last {
			continue
		}
		kit := kit
		options = append(options, mudOption{mudKitAsk[kit], func() { m.askKit(p, kit) }})
	}
	leave := "Let's talk about something else."
	if last == -1 {
		leave = "Actually, let's talk about something else."
	}
	options = append(options, mudOption{leave, func() {
		if last == -1 {
			m.play(p, []mudEntry{mudP(leave, mudQuiz1)}, func() {
				m.mainMenu(p, "Do you have any weapons I could have?")
			})
		} else {
			m.mainMenu(p, "Do you have any weapons I could have?")
		}
	}})
	m.play(p, []mudEntry{{menu: "Select an option", opts: options}}, nil)
}

func (m *mudfootsBigAdventure) kitNext(p *game.Player, kit int) {
	if m.anyClaimable(p) {
		m.kitMenu(p, kit)
	} else {
		m.mainMenu(p, "Do you have any weapons I could have?")
	}
}

func (m *mudfootsBigAdventure) askKit(p *game.Player, kit int) {
	if !m.claimable(p, kit) {
		m.play(p, []mudEntry{mudP(mudKitAsk[kit], mudQuiz1), mudH(m.recently(p), mudNeu3)},
			func() { m.kitNext(p, kit) })
		return
	}
	entries := append([]mudEntry{mudP(mudKitAsk[kit], mudQuiz1)}, m.giveKit(p, kit)...)
	entries = append(entries, mudH("Now, is there anything else you need?", mudQuiz1))
	m.play(p, entries, func() { m.kitNext(p, kit) })
}

func (m *mudfootsBigAdventure) questKit(p *game.Player, kit int, label, yes string) {
	if !m.claimable(p, kit) {
		m.play(p, []mudEntry{mudP(label, mudQuiz1),
			mudH("I'm afraid I've already given you some items recently. I only have so many available, so I can't go overboard. You'll have to come back in "+m.minutes(p), mudNeu1)}, nil)
		return
	}
	entries := []mudEntry{mudP(label, mudQuiz1), mudH(yes, mudHappy1)}
	entries = append(entries, m.giveKit(p, kit)...)
	entries = append(entries, mudP("Thanks. I'd best get going.", mudHappy1),
		mudH("Good luck, adventurer.", mudNeu1))
	m.play(p, entries, nil)
}

func (m *mudfootsBigAdventure) claimWeapons(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	available := m.kits(p)
	if len(available) == 0 {
		return m.talkHarlan(event)
	}
	var options []mudOption
	for _, kit := range available {
		kit := kit
		options = append(options, mudOption{mudKitClaim[kit], func() {
			if !m.claimable(p, kit) {
				m.play(p, []mudEntry{mudH(m.recently(p), mudNeu3)}, nil)
				return
			}
			entries := append(m.giveKit(p, kit), mudH("Now, is there anything else you need?", mudQuiz1))
			m.play(p, entries, func() { m.kitNext(p, kit) })
		}})
	}
	options = append(options, mudOption{"Cancel.", nil})
	m.play(p, []mudEntry{{menu: "Select an option", opts: options}}, nil)
	return true
}

// --- report / reward / lamps --------------------------------

func (m *mudfootsBigAdventure) report(p *game.Player) {
	label := "All of those thieves have been dealt with."
	if m.stage(p) >= mudStageReward {
		m.play(p, []mudEntry{mudP(label, mudHappy1)}, func() { m.reward(p) })
		return
	}
	if !m.following(p) {
		m.play(p, []mudEntry{mudP(label, mudHappy1),
			mudH("Excellent! Why don't you go and fetch your goblin friend, and then we can discuss your reward.", mudNeu1)}, nil)
		return
	}
	m.play(p, []mudEntry{
		mudP(label, mudHappy1),
		mudH("Excellent! Did you manage to work out why they did it?", mudHappy2),
		mudP("It seems they were trying to stir up trouble and frame the goblins for it. At least one of them was a H.A.M. supporter, or maybe a full member.", mudNeu3),
		mudH("I see... It seems H.A.M. are starting to become more problematic. That is unfortunate...", mudSuspecting),
		mudH("Anyway, that's one for me to worry about. Shall we get you sorted out with your reward?", mudNeu2),
		mudM("Yes, reward good. Me also give back stolen items. Me take good care of them. Nothing missing at all. Me check two times.", mudHappy3),
		{items: [2]int{mudTinderbox, mudShears}, text: "Mudfoot gives Captain Harlan the items from the General Store."},
		mudH("Many thanks. Now, the bounty was for 1,000 coins, so that's 500 coins each.", mudHappy2),
		mudM("500? But me the boss. Human just trusty sidekick. Me should get more money. Bigger money too. Boss always bigger than sidekick, so money be bigger to match.", mudConf3),
		mudP("Mudfoot...", mudDisgruntled),
		mudM("Hmm... But me suppose you do good job. Me actually quite proud of sidekick. Not as proud as me am of me, but still close. One day you maybe be as good at quests as me.", mudConf4),
		mudM("Okay, just this once, sidekick can have full 500.", mudHappy1),
		{item: 1002, text: "Captain Harlan gives Mudfoot his half of the bounty."},
		mudM("Okay, me go now. Time to find new quest. Maybe me solve big mystery this time.", mudConf2),
		mudP("What kind of mystery?", mudQuiz1),
		mudM("Me no know. That why it mystery. Bye now.", mudConf1),
		mudP("See you around, Mudfoot.", mudHappy1),
	}, func() { m.departs(p, mudStageReward, mudVisNone, func() { m.reward(p) }) })
}

func (m *mudfootsBigAdventure) departs(p *game.Player, stage, vis int, next func()) {
	m.setStage(p, stage)
	m.setVis(p, vis)
	m.sync(p)
	m.play(p, []mudEntry{{box: true, text: "Mudfoot departs."}}, next)
}

func (m *mudfootsBigAdventure) reward(p *game.Player) {
	if m.stage(p) != mudStageReward {
		return
	}
	needed := 4
	if !p81Has(p, mudCoinsItem, 1) {
		needed++
	}
	if p81FreeSlots(p) < needed {
		m.play(p, []mudEntry{
			mudH("Right then... Let's get you sorted with your half of the bounty. Alongside the coins I promised, I also have some lamps here that I think you'll find useful. I just need you to make some space for them.", mudNeu1),
			mudP("Okay, I'll be back shortly.", mudNeu1),
		}, nil)
		return
	}
	m.play(p, []mudEntry{
		mudH("Right then... Thanks for all of your help with those thieves, adventurer. Here's your half of the bounty, along with some lamps that I think you'll find useful. All the best!", mudHappy4),
	}, func() {
		if m.stage(p) == mudStageReward {
			m.quest.Complete(p, CompleteOptions{})
		}
	})
}

var mudLampPages = [][]struct {
	name  string
	skill int
}{
	{{"Attack", game.SkillAttack}, {"Strength", game.SkillStrength},
		{"Defence", game.SkillDefence}, {"Ranged", game.SkillRanged}},
	{{"Magic", game.SkillMagic}, {"Hitpoints", game.SkillHitpoints}, {"Prayer", game.SkillPrayer}},
}

func (m *mudfootsBigAdventure) lampPage(p *game.Player, slot, page int) {
	var options []mudOption
	for _, choice := range mudLampPages[page] {
		choice := choice
		options = append(options, mudOption{choice.name + ".", func() {
			m.rubbed(p, slot, choice.skill, choice.name)
		}})
	}
	label := "More options..."
	if page == 1 {
		label = "Previous options..."
	}
	options = append(options, mudOption{label, func() { m.lampPage(p, slot, 1-page) }})
	m.play(p, []mudEntry{{menu: "Choose the skill you wish to gain XP in.", opts: options}}, nil)
}

func (m *mudfootsBigAdventure) rubbed(p *game.Player, slot, skill int, name string) {
	if p.Inventory() == nil || p.Inventory().ItemAt(slot).ID() != mudLampItem {
		return
	}
	before := p.Skills().Experience(skill)
	p.Skills().AddExperience(skill, 500)
	if p.Skills().Experience(skill) == before {
		p.SendMessage("You cannot gain experience in that skill right now.")
		return
	}
	p.Inventory().DeleteAtSlot(slot, 1, true)
	count := p81Attr(p, mudAttrLamps) + 1
	p.SetAttribute(mudAttrLamps, count)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(mudVarbitLamps, count)
		sender.SendSound(2655, 1, 0)
	}
	m.play(p, []mudEntry{{box: true,
		text: fmt.Sprintf("<col=0000ff>Your wish has been granted!</col><br>You have been awarded 500 %s experience!", name)}}, nil)
}

func (m *mudfootsBigAdventure) handleItemAction(event *plugins.PluginItemActionEvent) {
	if event == nil || event.Player == nil || event.ItemID != mudLampItem ||
		!strings.EqualFold(event.Option, "Rub") {
		return
	}
	event.Handled = true
	m.lampPage(event.Player, event.Slot, 0)
}

// --- Mudfoot talks ------------------------------------------

func (m *mudfootsBigAdventure) swing(p *game.Player, mudfoot *game.NPC) {
	if mudfoot != nil {
		mudfoot.PerformAnimation(6185, 0)
	}
	if sender := p81SenderOf(p); sender != nil {
		sender.SendSound(3514, 1, 0)
	}
}

func (m *mudfootsBigAdventure) firstThief(p *game.Player, head int) []mudEntry {
	line := mudN(head, "Other goblins see three humans who dump robbed stuff. We find all humans and make them dead. First one was man with bow. Other goblins see him go back across river. We find him there.", mudNeu4).
		on(func() { m.setFlag(p, mudAttrFirst, mudVarbitFirst) })
	if pet, ok := p.GetAttribute("pets:current").(*game.NPC); ok && pet != nil && pet.IsRegistered() {
		return []mudEntry{line, mudN(head, "You pick up follower first. Me no follow you otherwise.", mudNeu1)}
	}
	return []mudEntry{
		line,
		mudP("Alright, let's get going then.", mudConf1),
		mudN(mudNPCFollower, "Okay. Me behind you.", mudNeu1).on(func() { m.follow(p) }),
	}
}

func (m *mudfootsBigAdventure) recruit(p *game.Player, mudfoot *game.NPC) {
	head := mudNPCMudHouse
	entries := []mudEntry{
		mudN(head, "Die, human, die!", mudAngry1).on(func() { m.swing(p, mudfoot) }),
		mudP("Er... What are you doing?", mudConf1),
		mudN(head, "Me killing you.", mudAngry1).on(func() { m.swing(p, mudfoot) }),
		mudP("You're not doing a very good job...", mudConf1),
		mudN(head, "Wrong. You dead now.", mudAngry1),
		mudP("Okay... And why are you killing me?", mudConf1),
		mudN(head, "Me on quest.", mudAngry1),
		mudP("A quest?", mudConf1),
		mudN(head, "Yes. Me going to be great goblin adventurer. Other goblins will call me Mudfoot the... good at quests.", mudAngry2),
		mudP("And what is this quest you're on?", mudConf1),
		mudN(head, "Me kill the nasty humans. Nasty humans rob other humans, but then they dump the stuff they rob here. Now we get blamed.", mudAngry3),
		mudP("Wait, so it wasn't you goblins who robbed the General Store?", mudConf2),
		mudN(head, "No. We goblins innocent. We never rob, apart from all the other times when we did, but this not those times. This time we no do it.", mudNeu3),
		mudN(head, "Look, me have proof.", mudNeu1),
		{items: [2]int{mudTinderbox, mudShears}, text: "Mudfoot shows you a collection of items from the General Store."},
		mudN(head, "See. We keep things safe. No touch them at all, apart from when Damptoes try to eat chisel, but he no do that again now. Eating chisel make him throw up and die.", mudNeu4),
		mudP("I see... Well, perhaps I can help you with your quest. I'm actually on a quest myself to find whoever robbed the General Store. Maybe we can work together?", mudConf3),
		mudN(head, "Hmm... me not really need help. Me very good at quest...", mudConf2),
		mudN(head, "But me generous also. Maybe me let human join as sidekick. Human can learn thing or two from Mudfoot.", mudConf2),
		mudP("That sounds... wonderful. Where do we begin?", mudConf1).on(func() {
			if m.stage(p) == mudStageSent {
				m.setStage(p, mudStageRecruited)
			}
		}),
	}
	entries = append(entries, m.firstThief(p, head)...)
	m.play(p, entries, func() { m.sync(p) })
}

func (m *mudfootsBigAdventure) readyLines(p *game.Player, head int) []mudEntry {
	stage := m.stage(p)
	switch {
	case stage >= mudStageRangerDead && stage <= mudStageMageFight:
		return []mudEntry{
			mudN(head, "Yes. Other goblins say they see next thief by ruined building, west of shop. They say she use big stick that make air go magic.", mudNeu1),
			mudP("So directly south of here. In that case, shall we get going?", mudNeu1),
		}
	case stage >= mudStageMageDead && stage <= mudStageWarriorFgt:
		return []mudEntry{
			mudN(head, "Yes. Other goblins say last thief in graveyard. He big warrior, but he also like to pray to stupid god.", mudNeu2),
			mudP("So south east of here. Shall we get going?", mudQuiz1),
		}
	case stage >= mudStageWarriorDead && stage < mudStageReward:
		return []mudEntry{
			mudN(head, "Yes. Guard man will want to know about good job.", mudNeu1),
			mudP("Agreed. Shall we go tell him?", mudQuiz1),
		}
	}
	return nil
}

func (m *mudfootsBigAdventure) talkMudfoot(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	entry := m.state(p)
	if !m.inProgress(p) || event.NPC == nil || event.NPC != entry.mudfoot {
		return false
	}
	stage, vis := m.stage(p), m.vis(p)
	switch {
	case vis == mudVisFollowing:
		if stage == mudStageRangerDead || stage == mudStageMageDead || stage == mudStageWarriorDead {
			m.afterFight(p, stage)
			return true
		}
		m.followerMenu(p, event.NPC)
		return true
	case vis == mudVisHouse && stage == mudStageSent:
		event.NPC.SetFollowing(nil)
		m.recruit(p, event.NPC)
		return true
	case vis == mudVisHouse:
		entries := []mudEntry{mudP("Okay, Mudfoot... We need to find whoever robbed the General Store. Where do we begin?", mudConf2)}
		entries = append(entries, m.firstThief(p, mudNPCMudHouse)...)
		m.play(p, entries, func() { m.sync(p) })
		return true
	case vis == mudVisWindmill && (stage == mudStageWindmill || stage == mudStageRangerFight):
		m.play(p, []mudEntry{mudN(mudNPCMudWindmill, "Look. Nasty human over there. Kill time now.", mudNeu1)},
			func() { m.startFight(p, "ranger") })
		return true
	}
	if ready := m.readyLines(p, event.NPC.ID); ready != nil {
		entries := []mudEntry{mudP("Ready to continue, Mudfoot?", mudQuiz1)}
		entries = append(entries, ready...)
		entries = append(entries, mudN(mudNPCFollowerSpear, "Okay. Me behind you.", mudNeu1).
			on(func() { m.follow(p) }))
		m.play(p, entries, nil)
		return true
	}
	return false
}

func (m *mudfootsBigAdventure) followerMenu(p *game.Player, npc *game.NPC) {
	stage := m.stage(p)
	head := npc.ID
	report := stage >= mudStageWarriorDead
	ask := "Where to, Mudfoot?"
	var answer mudEntry
	switch {
	case report:
		ask = "What now, Mudfoot?"
		answer = mudN(head, "We should go tell guard man that nasty thieves have gone dead.", mudNeu2)
	case stage >= mudStageMageDead:
		answer = mudN(head, "Other goblins say they see last thief in graveyard. He big warrior, but he also like to pray to stupid god.", mudNeu2)
	case stage >= mudStageRangerDead:
		answer = mudN(head, "Other goblins say they see next thief by ruined building, west of shop. They say she use big stick that make air go magic.", mudNeu3)
	default:
		answer = mudN(head, "Other goblins see man with bow go back across river from goblin house. We find him there.", mudNeu2)
	}
	vis, where := mudVisHouse, "outside goblin house"
	switch {
	case stage >= mudStageReport:
		vis, where = mudVisGraveyard, "in graveyard"
	case stage >= mudStageMageDead:
		vis, where = mudVisWoods, "outside ruined building behind castle"
	case stage >= mudStageRangerDead:
		vis, where = mudVisWindmill, "outside windmill"
	}
	m.play(p, []mudEntry{{menu: "Select an option", opts: []mudOption{
		{ask, func() { m.play(p, []mudEntry{mudP(ask, mudQuiz1), answer}, nil) }},
		{"I need to do something else.", func() {
			anim := mudNeu2
			if report {
				anim = mudNeu1
			}
			m.play(p, []mudEntry{
				mudP("I need to do something else.", mudNeu1),
				mudN(head, "Okay. Me meet you back "+where+" when you done.", anim),
			}, func() { m.setVis(p, vis); m.sync(p) })
		}},
	}}}, nil)
}

// --- store scene + Harlan talk (in place) -------------------

func (m *mudfootsBigAdventure) confront(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	entry := m.state(p)
	if !m.inProgress(p) || event.NPC == nil || event.NPC != entry.outlaw {
		return false
	}
	stage := m.stage(p)
	switch {
	case event.NpcID == mudNPCRangerStore && stage == mudStageRecruited:
		if !m.following(p) {
			m.play(p, []mudEntry{mudP("Hmm... I should go and get Mudfoot first.", mudNeu1)}, nil)
		} else {
			m.confrontStore(p)
		}
		return true
	case event.NpcID == mudNPCMageWoods && stage >= mudStageRangerDead && stage <= mudStageMageFight:
		if !m.following(p) {
			m.play(p, []mudEntry{mudP("Hmm... I should talk to Mudfoot first.", mudNeu1)}, nil)
		} else {
			m.startFight(p, "mage")
		}
		return true
	case event.NpcID == mudNPCWarriorGrave && stage >= mudStageMageDead && stage <= mudStageWarriorFgt:
		if !m.following(p) {
			m.play(p, []mudEntry{mudP("Hmm... I should go and get Mudfoot first.", mudNeu1)}, nil)
		} else {
			m.startFight(p, "warrior")
		}
		return true
	}
	return false
}

func (m *mudfootsBigAdventure) confrontStore(p *game.Player) {
	entry := m.state(p)
	if entry.fight != "" {
		return
	}
	entry.fight = "store"
	metEarly := p81Flag(p, mudAttrMetEarly)
	harlan := mudN(mudNPCHarlanScene, "A goblin? Is this the one responsible for the robbery, adventurer?", mudConf2)
	playerLine := mudP("As it turns out, no. Mudfoot here is actually trying to deal with the thieves as well.", mudNeu2)
	if metEarly {
		harlan = mudN(mudNPCHarlanScene, "Adventurer? You still have that goblin with you. What's going on?", mudConf2)
		playerLine = mudP("Well, as it turns out, Mudfoot here is actually trying to deal with the thieves as well.", mudNeu2)
	}
	m.play(p, []mudEntry{
		mudN(mudNPCRangerVis, "Er... What is this?", mudConf1),
		mudM("Evil human! Mudfoot kill you now!", mudAngry1).on(func() { m.swing(p, entry.mudfoot) }),
		mudN(mudNPCRangerVis, "...", mudConfIdle),
		mudN(mudNPCRangerVis, "Okay... Good luck with that...", mudConf1),
		mudM("Me no understand. Why no work?", mudConf1),
		mudN(mudNPCHarlanScene, "What's happening here? What's all the commotion?", mudConf1),
		harlan, playerLine,
		mudN(mudNPCHarlanScene, "He is?", mudConf1),
		mudN(mudNPCMudfoot, "Yes. Nasty humans try to frame innocent goblins. Me here to stop them. Me make them go dead.", mudDisgruntled),
		mudN(mudNPCHarlanScene, "You killed them?", mudConf1),
		mudP("Not yet. Mudfoot seems to be having some... difficulties with that.", mudConf2),
		mudN(mudNPCHarlanScene, "I see... In that case, come. Let us discuss this further.", mudConf1),
	}, func() {
		entry.fight = ""
		m.setStage(p, mudStageHarlanTalk)
		p81Move(p, game.Location{X: 3218, Y: 3238, Z: 0})
		m.setVis(p, mudVisFollowing)
		m.sync(p)
		m.harlanTalk(p)
	})
}

func (m *mudfootsBigAdventure) harlanTalk(p *game.Player) {
	m.play(p, []mudEntry{
		mudH("Right, regarding these thieves... You said that your goblin friend wasn't able to kill them?", mudNeu2),
		mudM("Me try hit them with big hammer, but it no work.", mudConf1),
		mudH("I see. Did they have armour?", mudQuiz1),
		mudP("Yes, the armour of a ranger.", mudNeu1),
		mudM("Yes, ranger. Other goblins tell me rangers die best when you hit them up close. That what me do. Go close and big smack.", mudConf3),
		mudH("Ah... Tell me... Mudfoot... have you heard of something called the combat triangle?", mudQuiz2),
		mudM("Triangle? Like roof?", mudQuiz1),
		mudH("Yes, sometimes...", mudConf1),
		mudH("Anyway, when those goblin friends of yours told you that melee works best against a ranger, that's what they were referring to.", mudConf3),
		mudM("But why triangle?", mudQuiz1),
		mudH("Well, melee often works best against an opponent using ranged, ranged typically works best when fighting an opponent using magic, and magic is normally the best option when fighting someone using melee.", mudNeu4),
		mudM("But that what me do. Me do the close up hit. Why no work?", mudConf2),
		mudH("The combat triangle isn't the only thing to consider when taking on a foe. The way that you're attacking is also important. Take melee for example. You have crushing attacks, slashing attacks and stabbing attacks.", mudNeu4),
		mudM("Oh, me like to do big crush best. That why me have big hammer.", mudHappy2),
		mudH("Indeed, but the armour typically worn by a ranger is quite resilient to crushing attacks. You'll likely find you have better luck with a stabbing attack instead.", mudNeu3),
		mudH("Of course, for that, you'll need the right weapon. As you've already noted, something like a warhammer works well for crushing, but if your aim is to stab, a weapon like a dagger or shortsword will work best.", mudNeu4),
		mudM("So me go get big poker, then nasty bow man die?", mudQuiz1),
		mudH("Well, there are no guarantees of course, but it will definitely improve your odds.", mudNeu2),
		mudM("Yes... Me know all this already of course. Me just pretended not to so trusty human sidekick can do learning. Me know human afraid to ask for help.", mudHappy3),
		mudP("That's not-", mudDisgruntled),
		mudM("It okay though. This why human sidekick and me in charge.", mudHappy2),
		mudP("Hmm... Shall we go and find that outlaw and try again?", mudDisgruntled),
		mudM("Yes! They go north towards that windmill. Me go grab poker and meet sidekick there. You make sure you grab poker as well.", mudHappy3),
		mudH("I can sort you out with a suitable weapon if needed, adventurer. Alternatively, the local blacksmith should be able to sell you one, or give you some advice on making your own.", mudNeu4),
		mudM("Weapon good. No steal one though. Stealing bad, as Mudfoot always say, apart from when it okay, which isn't now.", mudHappy3),
		mudP("Words to live by... Anything else we should grab before we do this?", mudConf2),
		mudH("Given you're going into a fight, some food would be wise.", mudNeu2),
		mudM("This true. Food make you feel better if you get hit, but me never get hit, so me never need food.", mudHappy2),
		mudP("If you say so.", mudConf1),
		mudM("Okay, time to go now.", mudHappy1),
	}, func() {
		m.departs(p, mudStageWindmill, mudVisWindmill, func() {
			m.play(p, []mudEntry{mudH("It seems you know what you need to do next. Good luck, adventurer.", mudNeu2)},
				func() { m.afterSceneMenu(p, "") })
		})
	})
}

// --- fights -------------------------------------------------

type mudFight struct {
	stage, next, waitVis int
	nextVis              []int
	outlawID, mudfootID  int
	outlawTile           game.Location
	mudfootTile          game.Location
}

var mudFights = map[string]mudFight{
	"ranger": {mudStageRangerFight, mudStageRangerDead, mudVisWindmill, []int{mudVisFollowing},
		mudNPCRangerCombat, mudNPCSpearCombat,
		game.Location{X: 3166, Y: 3288, Z: 0}, game.Location{X: 3171, Y: 3287, Z: 0}},
	"mage": {mudStageMageFight, mudStageMageDead, mudVisWindmill, []int{mudVisWoods, mudVisFollowing},
		mudNPCMageCombat, mudNPCRocksCombat,
		game.Location{X: 3171, Y: 3241, Z: 0}, game.Location{X: 3172, Y: 3238, Z: 0}},
	"warrior": {mudStageWarriorFgt, mudStageWarriorDead, mudVisWoods, []int{mudVisGraveyard, mudVisFollowing},
		mudNPCWarriorCombat, mudNPCSpearCombat,
		game.Location{X: 3244, Y: 3197, Z: 0}, game.Location{X: 3242, Y: 3199, Z: 0}},
}

func (m *mudfootsBigAdventure) startFight(p *game.Player, kind string) {
	entry := m.state(p)
	fight, ok := mudFights[kind]
	if !ok || entry.fight != "" {
		return
	}
	entry.fight = kind
	entry.hinted = map[string]bool{}
	entry.protect, entry.prayQ, entry.hitShout, entry.praySh, entry.dying = "", false, false, false, false
	m.clear(p)
	m.setStage(p, fight.stage)
	m.setVis(p, fight.waitVis)
	entry.outlaw = p81SpawnOwner(m.api, fight.outlawID, fight.outlawTile, p)
	entry.mudfoot = p81SpawnOwner(m.api, fight.mudfootID, fight.mudfootTile, p)
	if entry.outlaw != nil {
		entry.outlaw.GetCombat().Attack(&p.Mobile)
	}
	if entry.mudfoot != nil && entry.outlaw != nil {
		entry.mudfoot.GetCombat().Attack(&entry.outlaw.Mobile)
	}
	if kind == "mage" && entry.outlaw != nil {
		outlaw := entry.outlaw
		m.rt.p81Later(p, 3, func() {
			if outlaw.IsRegistered() {
				outlaw.ForceChat("A human helping a goblin? You're a disgrace!")
			}
		})
	}
}

// playerHit: Mudfoot's wrong-style hints, the mage's shout,
// the warrior's prayer turning to the player's style.
func (m *mudfootsBigAdventure) playerHit(event *plugins.PlayerDealtDamageEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	entry := m.state(p)
	if entry.fight == "" || entry.fight == "store" || entry.outlaw == nil ||
		event.Target != &entry.outlaw.Mobile {
		return
	}
	if entry.outlaw.GetCombat().Target() != &p.Mobile {
		entry.outlaw.GetCombat().Attack(&p.Mobile)
	}
	if entry.fight == "mage" && !entry.hitShout {
		entry.hitShout = true
		entry.outlaw.ForceChat("H.A.M. will get rid of people like you!")
	}
	// Combat type from the player's fight type style.
	style := ""
	bonus := -1
	if ft := p.GetCombat().FightType(); ft != nil {
		style = strings.ToLower(ft.Style.String())
		bonus = int(ft.BonusType)
	}
	var line string
	switch entry.fight {
	case "ranger":
		switch {
		case strings.Contains(style, "ranged") || strings.Contains(style, "magic"):
			line = "Human being stupid. You meant to be doing close up stabby hits."
		case bonus == 1:
			line = "Stupid human no listen. You need to do stab, not slash."
		case bonus == 2:
			line = "Stupid human no listen. You need to do stab, not crush."
		}
	case "mage":
		switch {
		case strings.Contains(style, "magic"):
			line = "Stupid human. You no meant to use flashy magic. Do other far away hits."
		case strings.Contains(style, "melee"):
			line = "Stupid human. You meant to do far away hits."
		}
	case "warrior":
		switch {
		case strings.Contains(style, "ranged"):
			line = "Stupid human. You meant to use fancy magic."
		case strings.Contains(style, "melee"):
			line = "Stupid human. You meant to use fancy magic. Let me do close up hits."
		}
		// He turns his prayer to the player's style.
		if entry.protect != "" {
			if strings.Contains(style, "ranged") {
				entry.protect = "missiles"
			} else if strings.Contains(style, "melee") {
				entry.protect = "melee"
			}
		}
	}
	if line != "" && !entry.hinted[line] {
		entry.hinted[line] = true
		if entry.mudfoot != nil {
			entry.mudfoot.ForceChat(line)
		}
	}
}

// outlawDying ends the fight: stage on, loot claimed by the
// drop tables at the outlaw's tile, after-fight talk.
func (m *mudfootsBigAdventure) outlawDying(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	// Find the owner by tracked outlaw identity.
	m.mu.Lock()
	var owner *game.Player
	for p, entry := range m.tracked {
		if entry.outlaw == event.NPC && entry.fight != "" && entry.fight != "store" {
			owner = p
		}
	}
	m.mu.Unlock()
	if owner == nil {
		return
	}
	entry := m.state(owner)
	if entry.dying {
		return
	}
	entry.dying = true
	kind := entry.fight
	fight := mudFights[kind]
	m.rt.p81Later(owner, 2, func() {
		entry.fight = ""
		m.setStage(owner, fight.next)
		for _, vis := range fight.nextVis {
			m.setVis(owner, vis)
		}
		m.removeNPC(entry.mudfoot)
		entry.mudfoot = nil
		entry.outlaw = nil
		m.sync(owner)
		m.afterFight(owner, fight.next)
	})
}

// claimLoot: the combat outlaws' tables roll in place (the
// in-place fight keeps the loot on the real tile).
func (m *mudfootsBigAdventure) claimLoot(payload any) {
	// No claim: upstream claimed only to re-place loot out of
	// the instance copy; here the kill drops where it fell.
	_ = payload
}

func (m *mudfootsBigAdventure) afterFight(p *game.Player, stage int) {
	to := func(next int) func() {
		return func() {
			if m.stage(p) == stage {
				m.setStage(p, next)
			}
			m.sync(p)
		}
	}
	switch stage {
	case mudStageRangerDead:
		m.play(p, []mudEntry{
			mudP("Right, that's the first one of those outlaws dealt with.", mudQuiz1),
			mudMS("Yes, we do good work making them dead. Me do good work especially, but human not bad either.", mudNeu2),
			mudP("Thanks... So, what's next?", mudConf1),
			mudMS("Other goblins tell me about next thief. They say she carry big stick that make air go magic.", mudNeu2),
			mudP("So she's a mage. That means we'll want to use ranged against her.", mudNeu2),
			mudMS("Yes, that why me bring best ranged weapon of all: rocks.", mudNeu2),
			mudP("Rocks?", mudConf1),
			mudMS("Me throw them hard. Harder me throw, more death happen.", mudNeu2),
			mudP("I see... I think I'll stick to a bow.", mudConf1),
			mudMS("Yes, bow okay as well, but not as good as rocks. Maybe you use bow that first thief had, or maybe guard man tell you how to get one.", mudNeu3),
			mudP("And once we're ready, where do we find this mage?", mudQuiz1),
			mudMS("Other goblins say they see her by ruined building, west of shop.", mudNeu2),
			mudP("So directly south of here. In that case, shall we get going?", mudQuiz2).on(to(mudStageToMage)),
			mudMS("Okay. Me behind you.", mudNeu1),
		}, nil)
	case mudStageMageDead:
		m.play(p, []mudEntry{
			mudMS("Another nasty thief go dead!", mudHappy1),
			mudP("She mentioned H.A.M.", mudConf1),
			mudMS("Nasty human must be member of nasty group. Always calling goblins monsters. We no monsters... apart from maybe Dungface. He once kill chicken just because it lay egg on his foot.", mudAngry4),
			mudP("I suppose this explains why they were trying to frame you.", mudNeu2),
			mudMS("Me impossible to frame. Rattrap try it once, but he fail. Me too wriggly.", mudAngry2),
			mudP("What?", mudConf1),
			mudMS("Humans silly anyway. They no consider powerful hero like Mudfoot! Me on quest to stop all the nasty humans.", mudAngry3),
			mudP("Well, on that note, just one left to go. What do you know about the last thief?", mudQuiz2),
			mudMS("Other goblins say this one great warrior, but not as great as me.", mudNeu2),
			mudP("Meaning they're using melee, so we need to use magic.", mudNeu1),
			mudMS("Magic? Me try that once. They say to cast spell you wave hands, but me just wave big hammer instead. Work just as good.", mudConf3),
			mudP("Are you sure?", mudQuiz1),
			mudMS("Yes. That why me stick with spear. This good for us though. Goblins say human do big religion.", mudConf2),
			mudP("Big religion?", mudQuiz1),
			mudMS("He pray to his stupid god to help him. Means he protected. You do close up poke, he pray to stop close up poke. You do far away throw, he pray to stop far away throw.", mudNeu4),
			mudMS("But he stupid. He no have good god like goblins have Big High War God. His god have short attention span and only listen to one prayer at a time. If me use spear and you use fancy magic, he can't stop both.", mudNeu4),
			mudP("I see. Sounds like we have a plan then.", mudNeu1),
			mudMS("Yes, best plan. You get yourself magic stick. Take one from dead magic woman, or maybe guard man help. Then we kill last thief. Other goblins see him down in graveyard.", mudNeu4),
			mudP("So south east of here. Shall we get going?", mudQuiz1).on(to(mudStageToWarrior)),
			mudMS("Okay. Me behind you.", mudNeu1),
		}, nil)
	case mudStageWarriorDead:
		m.play(p, []mudEntry{
			mudP("That's the last of those thieves dealt with!", mudHappy1),
			mudMS("Stupid humans should never have crossed Mudfoot the good at quests. Guard man will want to know about good job. He probably clap for us. Humans like clapping.", mudNeu3),
			mudP("Shall we go tell him then?", mudQuiz1).on(to(mudStageReport)),
			mudMS("Okay. Me behind you.", mudNeu1),
		}, nil)
	}
}

// --- journal ------------------------------------------------

var mudJournalParagraphs = []struct {
	from  int
	lines []string
}{
	{2, []string{
		"I spoke with {Captain Harlan} north of {Lumbridge Castle}. He told",
		"me about a bounty for some {Thieves} who robbed the {General",
		"Store}. According to him, some {Goblins} east of the {River Lum} in",
		"{Lumbridge} were the prime suspects.",
	}},
	{6, []string{
		"I went to investigate the {Goblins} east of the {River Lum} in",
		"{Lumbridge}, and encountered one named {Mudfoot}. He revealed",
		"that the {Goblins} weren't responsible, and had instead been",
		"set up by some {Humans}. We decided to work together to bring",
		"them to justice. According to {Mudfoot}, we can find the first",
		"one near the {General Store}.",
	}},
	{8, []string{
		"{Mudfoot} and I found the first {Thief} by the {General Store}.",
		"{Mudfoot} tried to attack him, but didn't have any luck. The",
		"{Thief} then left. {Captain Harlan} came to see what was going on.",
		"Upon explaining the situation, he suggested that because of",
		"the {Ranger Armour} worn by the {Thief}, {Mudfoot} would have",
		"better luck if he used a {Stabbing Weapon}. {Mudfoot} left to get",
		"one, and told me to meet him near the {Windmill} north of",
		"{Lumbridge}, where the {Thief} was seen going.",
	}},
	{14, []string{
		"{Mudfoot} and I found the first {Thief} again near the {Windmill}",
		"north of {Lumbridge}. This time, we were able to defeat him.",
		"{Mudfoot} told me the next {Thief} was last seen by a {Ruined",
		"Building} south of the {Windmill}, and that she was using {Magic}.",
		"As such, a {Ranged Weapon} will work best against her. If",
		"needed, I can use the {Bow} dropped by the first {Thief}.",
		"Alternatively, {Captain Harlan} might be able to help me acquire",
		"something suitable.",
	}},
	{20, []string{
		"{Mudfoot} and I found the second {Thief} by the {Ruined Building}",
		"and defeated her. {Mudfoot} told me the last {Thief} was seen in",
		"the {Graveyard} south east of there, and that he was a {Warrior}",
		"who used {Prayers} to protect himself. As such, {Magic} will work",
		"best against him. If needed, I can use the {Staff} and {Runes}",
		"dropped by the second {Thief}. Alternatively, {Captain Harlan}",
		"might be able to help me acquire something suitable.",
	}},
	{26, []string{
		"{Mudfoot} and I found the last {Thief} in the {Graveyard} and",
		"defeated him. I should let {Captain Harlan} know that the",
		"{Thieves} have been dealt with.",
	}},
}

var mudJournalStruck6 = []string{
	"I went to investigate the Goblins east of the River Lum in",
	"Lumbridge, and encountered one named Mudfoot. He revealed",
	"that the Goblins weren't responsible, and had instead been",
	"set up by some Humans. We decided to work together to bring",
	"them to justice.",
}

func mudActiveLines(lines []string) []string {
	const blue, red = "<col=000080>", "<col=800000>"
	out := make([]string, len(lines))
	inRed := false
	for i, line := range lines {
		var b strings.Builder
		switch {
		case i == 0 && strings.HasPrefix(line, "{"):
		case i == 0:
			b.WriteString(blue)
		case inRed:
			b.WriteString(red)
		default:
			b.WriteString(blue)
		}
		for _, ch := range line {
			switch ch {
			case '{':
				b.WriteString(red)
				inRed = true
			case '}':
				b.WriteString(blue)
				inRed = false
			default:
				b.WriteRune(ch)
			}
		}
		out[i] = b.String()
	}
	return out
}

func (m *mudfootsBigAdventure) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Captain Harlan</col>",
			"just outside the <col=800000>Lumbridge General Store</col>.",
			"",
			"There are no requirements for this quest.",
		}
	}
	var reached []int
	for i, para := range mudJournalParagraphs {
		if stage >= para.from {
			reached = append(reached, i)
		}
	}
	var lines []string
	for pos, i := range reached {
		para := mudJournalParagraphs[i]
		current := pos == len(reached)-1 && stage < mudStageComplete
		if current {
			lines = append(lines, mudActiveLines(para.lines)...)
		} else {
			struck := para.lines
			if para.from == 6 {
				struck = mudJournalStruck6
			}
			for _, line := range struck {
				lines = append(lines, "<str>"+strings.NewReplacer("{", "", "}", "").Replace(line))
			}
		}
	}
	if stage >= mudStageComplete {
		lines = append(lines, "", "<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

// --- saves / register ---------------------------------------

func (m *mudfootsBigAdventure) migrate(p *game.Player) {
	if p81Attr(p, mudAttrScheme) == 2 {
		return
	}
	p.SetAttribute(mudAttrScheme, 2)
	old := m.stage(p)
	legacy := map[int]int{1: 4, 6: 6, 10: 10, 11: 12, 14: 16, 16: 18, 20: 22, 22: 24, 26: 28, 32: 32}
	stage, ok := legacy[old]
	if !ok || old == 0 {
		return
	}
	if stage != old {
		m.setStage(p, stage)
	}
	waiting := p81Flag(p, mudAttrLegacyW)
	spot := mudVisHouse
	switch {
	case stage >= mudStageReport:
		spot = mudVisGraveyard
	case stage >= mudStageToWarrior:
		spot = mudVisWoods
	case stage >= mudStageWindmill:
		spot = mudVisWindmill
	}
	vis := mudVisNone
	if stage == mudStageSent {
		vis = mudVisHouse
	} else if stage > mudStageSent && stage < mudStageComplete {
		fight := stage == mudStageRangerFight || stage == mudStageMageFight ||
			stage == mudStageWarriorFgt || stage == mudStageWindmill
		if waiting || fight {
			vis = spot
			if stage == mudStageMageFight {
				vis = mudVisWindmill
			} else if stage == mudStageWarriorFgt {
				vis = mudVisWoods
			}
		} else {
			vis = mudVisFollowing
		}
	}
	p.SetAttribute(mudAttrVis, vis)
	p81SetFlag(p, mudAttrLegacyW, false)
	p.SetAttribute(mudAttrLegacyG, 0)
}

func registerMudfootsBigAdventure(rt *runtime, api *plugins.Api) *mudfootsBigAdventure {
	m := &mudfootsBigAdventure{rt: rt, api: api,
		now:     func() int64 { return time.Now().UnixMilli() },
		tracked: map[*game.Player]*mudTracked{}}
	jingle := 154
	m.quest = rt.registerQuest(api, QuestDef{
		Key: "mudfoots_big_adventure", Name: "Mudfoot's Big Adventure",
		VarbitID: mudVarbitStage, HasVarbit: true,
		StartedValue: intPtr(mudStageStarted), CompletionValue: intPtr(mudStageComplete),
		CompletionJingleID: &jingle,
		QuestPoints:        1,
		OtherRewards: []string{
			"Four antique lamps, each 500 experience in a combat skill or Prayer",
			"500 coins",
			"Basic equipment for each combat style from Captain Harlan every 30 minutes",
		},
		BuildJournal: m.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			for i := 0; i < 4; i++ {
				p81Give(p, mudLampItem, 1)
			}
			p81Give(p, mudCoinsItem, 500)
			m.sync(p)
		},
	})
	api.PersistAttribute(mudAttrVis, 0)
	api.PersistAttribute(mudAttrHarlanMet, false)
	api.PersistAttribute(mudAttrMetEarly, false)
	api.PersistAttribute(mudAttrFirst, false)
	api.PersistAttribute(mudAttrBonuses, 0)
	api.PersistAttribute(mudAttrLastClaim, 0)
	api.PersistAttribute(mudAttrLamps, 0)
	api.PersistAttribute(mudAttrScheme, 0)
	api.PersistAttribute(mudAttrLegacyW, false)
	api.PersistAttribute(mudAttrLegacyG, 0)

	api.OnNpcInteraction("Captain Harlan", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkHarlan, "Claim-weapons": m.claimWeapons,
	})
	api.OnNpcInteraction("Mudfoot", map[string]plugins.NpcInteractionHandler{
		"Talk-to": m.talkMudfoot,
	})
	api.OnNpcInteraction("Outlaw", map[string]plugins.NpcInteractionHandler{
		"Confront": m.confront,
	})
	api.OnPlayerDealtDamage(m.playerHit)
	api.OnNpcBeforeDeath(m.outlawDying)
	api.OnCustomEvent("npc-drops:claim", m.claimLoot)
	api.OnItemAction(m.handleItemAction)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		m.migrate(event.Player)
		m.sendState(event.Player)
		rt.refreshQuestList(event.Player, false)
		m.sync(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event == nil || event.Player == nil {
			return
		}
		m.clear(event.Player)
		m.mu.Lock()
		delete(m.tracked, event.Player)
		m.mu.Unlock()
	})
	return m
}
