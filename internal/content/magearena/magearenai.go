package magearena

import (
	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// magearenai.go is MageArenaI.MageArena.js: the miniquest
// (varp 267; 1 started, 6 duel won, 7 cape chosen, 8 complete),
// Kolodion's introduction and duel offer, the five-form duel in
// the arena (magic only), and the Chamber guardian's staff.
// The arena remains public Wilderness.

const (
	progressVarpI   = 267
	stageStarted    = 1
	stageDuelWon    = 6
	stageCapeChosen = 7
	stageCompleteI  = 8
	requiredMagicI  = 60

	legacyStaffAttribute = "mage-arena-i:staff-received"
)

var (
	arenaArrival  = game.Location{X: 3105, Y: 3934, Z: 0}
	kolodionSpawn = game.Location{X: 3106, Y: 3934, Z: 0}
	bankReturn    = game.Location{X: 2541, Y: 4717, Z: 0}
	arenaZone     = &plugins.Zone{MinX: 3089, MaxX: 3117, MinY: 3921, MaxY: 3946, Levels: []int{0}}
)

// kolodionForm is one duel form (KOLODION_3..7 = 1605..1609).
type kolodionForm struct {
	npcID     int
	overhead  string
	animation int
	graphic   int
	height    int
}

var kolodionForms = []kolodionForm{
	{npcID: 1605, overhead: "You must prove yourself... now!"},
	{npcID: 1606, overhead: "This is only the beginning; you can't beat me!", animation: 134, graphic: 188, height: 124},
	{npcID: 1607, overhead: "Foolish mortal; I am unstoppable.", animation: 5324, graphic: 190, height: 16},
	{npcID: 1608, overhead: "Now you feel it... The dark energy.", animation: 715},
	{npcID: 1609, overhead: "Aaaaaaaarrgghhhh! The power!", animation: 4681, graphic: 191, height: 16},
}

func (s *shared) stageI(p *game.Player) int {
	if s.questI == nil {
		return 0
	}
	return s.questI.GetStage(p)
}

func (s *shared) hasUnfinishedDuel(p *game.Player) bool {
	stage := s.stageI(p)
	return stage >= stageStarted && stage < stageDuelWon
}

func (s *shared) canUseArena(p *game.Player) bool {
	return s.stageI(p) >= stageStarted
}

func (s *shared) canUseRewardChamber(p *game.Player) bool {
	return s.stageI(p) >= stageDuelWon
}

func (s *shared) recordCapeChoice(p *game.Player) {
	if s.questI != nil && s.stageI(p) < stageCapeChosen {
		s.questI.SetStage(p, stageCapeChosen)
	}
}

// restoreStaffCompletion keeps reading saves from the first
// version, which recorded the staff separately at stage 7.
func (s *shared) restoreStaffCompletion(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil || s.questI == nil {
		return
	}
	p := event.Player
	if p.GetAttribute(legacyStaffAttribute) != true {
		return
	}
	if !s.questI.IsComplete(p) {
		s.questI.SetStage(p, stageCompleteI)
	}
	p.SetAttribute(legacyStaffAttribute, false)
}

// --- journal ---

var journalSpoke = []string{
	"I spoke to Kolodion in the Mage Arena basement. He said I",
	"could train in the Mage Arena if I dueled him.",
}

var journalFormsKilled = [][]string{
	{"I have killed Kolodion's human form."},
	{"I have killed Kolodion's ogre form."},
	{"I have killed Kolodion's spider form."},
	{"I have killed Kolodion's ethereal form."},
	{"I have killed Kolodion's demonic form and finally defeated", "Kolodion."},
}

var journalCape = []string{
	"I travelled through the magical pool to find a chamber",
	"containing statues of the gods. I chanted at the statue of my",
	"chosen god and received a cape.",
}

var journalStaff = []string{
	"The Chamber Guardian presented me with a staff of my",
	"chosen god.",
}

func struck(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = "<str>" + line
	}
	return out
}

func (s *shared) buildJournalI(p *game.Player, _ *quests.Quest, stage int, _ *quests.Row) []string {
	if stage == 0 {
		return []string{"I can start by talking to Kolodion in the Mage Arena bank.", "I need level 60 Magic."}
	}
	killed := stage - stageStarted
	if killed > len(journalFormsKilled) {
		killed = len(journalFormsKilled)
	}
	if killed < 0 {
		killed = 0
	}
	duel := append([]string{}, journalSpoke...)
	for _, lines := range journalFormsKilled[:killed] {
		duel = append(duel, lines...)
	}
	if stage < stageDuelWon {
		return duel
	}
	if stage < stageCapeChosen {
		return append(struck(duel),
			"I should enter the sparkling pool and choose a god to", "represent.")
	}
	if stage < stageCompleteI {
		return append(struck(append(duel, journalCape...)),
			"I should speak to the Chamber guardian for my staff.")
	}
	return append(struck(append(append(duel, journalCape...), journalStaff...)),
		"", "<col=ff0000>MINIQUEST COMPLETE!")
}

// --- dialogue ---

// dialogueLine is one spoken line; player lines are the
// player's, the rest the NPC's.
type dialogueLine struct {
	text   string
	player bool
}

func npcLine(text string) dialogueLine    { return dialogueLine{text: text} }
func playerLine(text string) dialogueLine { return dialogueLine{text: text, player: true} }

type dialogueOption struct {
	text string
	fn   func()
}

type optionAction struct {
	player  *game.Player
	options []dialogueOption
}

// ExecuteOption runs the chosen option. The resume path
// delivers one-based child indices (see game.DialogueOption).
func (a optionAction) ExecuteOption(option game.DialogueOption) {
	sendInterfaceRemoval(a.player)
	index := int(option) - 1
	if index >= 0 && index < len(a.options) && a.options[index].fn != nil {
		a.options[index].fn()
	}
}

// show plays lines as a dialogue chain, then either an action
// or an option menu (exactly one of next/options may be set).
func show(p *game.Player, npcID int, lines []dialogueLine, next func(), options []dialogueOption) {
	chain := game.NewDialogueChainBuilder()
	for i, line := range lines {
		if line.player {
			chain.Add(game.NewPlayerDialogue(i, line.text))
		} else {
			chain.Add(game.NewNpcDialogue(i, npcID, line.text))
		}
	}
	if next != nil {
		chain.Add(game.NewActionDialogue(len(lines), game.DialogueActionFunc(next)))
	} else if options != nil {
		texts := make([]string, len(options))
		for i, option := range options {
			texts[i] = option.text
		}
		chain.Add(game.NewOptionDialogue(len(lines),
			optionAction{player: p, options: options}, texts...))
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (s *shared) introduction(p *game.Player, repeat bool) {
	var lines []dialogueLine
	if !repeat {
		lines = []dialogueLine{
			playerLine("Hello there. What is this place?"),
			npcLine("I am the great Kolodion, master of battle magic, and this is my battle arena. Top wizards travel from all over Gielinor to fight here."),
		}
	}
	show(p, kolodionNPCID, lines, nil, []dialogueOption{
		{"Can I fight here?", func() {
			show(p, kolodionNPCID, []dialogueLine{
				playerLine("Can I fight here?"),
				npcLine("My arena is open to any high level wizard, but this is no game. Many wizards fall in this arena, never to rise again. The strongest mages have been destroyed."),
				npcLine("If you're sure you want in?"),
			}, nil, s.joinOptions(p))
		}},
		{"What's the point of that?", func() {
			show(p, kolodionNPCID, []dialogueLine{
				playerLine("What's the point of that?"),
				npcLine("We learn how to use our magic to its fullest and how to channel the forces of the cosmos into our world..."),
				npcLine("But mainly, I just like blasting people into dust."),
			}, func() { s.introduction(p, true) }, nil)
		}},
		{"That's barbaric!", func() {
			show(p, kolodionNPCID, []dialogueLine{
				playerLine("That's barbaric!"),
				npcLine("Nope, it's magic. But I know what you mean. So do you want to join us?"),
			}, nil, s.joinOptions(p))
		}},
	})
}

func (s *shared) joinOptions(p *game.Player) []dialogueOption {
	return []dialogueOption{
		{"Yes indeedy.", func() {
			show(p, kolodionNPCID, []dialogueLine{
				playerLine("Yes indeedy."),
				npcLine("Good, good. You have a healthy sense of competition."),
				npcLine("Remember, traveller - in my arena, hand-to-hand combat is useless. Your strength will diminish as you enter the arena, but the spells you can learn are amongst the most powerful in all of Gielinor."),
				npcLine("Before I can accept you in, we must duel."),
			}, nil, []dialogueOption{
				{"Okay, let's fight.", func() {
					show(p, kolodionNPCID, []dialogueLine{
						playerLine("Okay, let's fight."),
						npcLine("I must first check that you are up to scratch."),
						playerLine("You don't need to worry about that."),
						npcLine("Not just any magician can enter - only the most powerful and most feared. Before you can use the power of this arena, you must prove yourself against me."),
					}, func() { s.enterDuel(p) }, nil)
				}},
				{"No thanks.", func() {
					show(p, kolodionNPCID, []dialogueLine{playerLine("No thanks.")}, nil, nil)
				}},
			})
		}},
		{"No I don't.", func() {
			show(p, kolodionNPCID, []dialogueLine{
				playerLine("No I don't."), npcLine("Your loss."),
			}, nil, nil)
		}},
	}
}

func (s *shared) afterDuel(p *game.Player, returning bool) {
	var lines []dialogueLine
	if returning {
		lines = append(lines, npcLine("Well done, young adventurer; you truly are a worthy battle mage."))
	} else {
		lines = append(lines,
			playerLine("Hello, Kolodion."),
			npcLine("Hello, young mage. You're a tough one."))
	}
	lines = append(lines,
		playerLine("What now?"),
		npcLine("Step into the magic pool. It will take you to a chamber. There, you must decide which god you will represent in the arena."),
		playerLine("Thanks, Kolodion."),
		npcLine("That's what I'm here for."))
	show(p, kolodionNPCID, lines, nil, nil)
}

func (s *shared) talkToKolodion(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.NpcID != kolodionNPCID || event.Player == nil {
		return false
	}
	p := event.Player
	stage := s.stageI(p)
	if stage >= stageCapeChosen {
		return false
	}
	if stage == stageDuelWon {
		s.afterDuel(p, false)
		return true
	}
	if p.Skills() == nil || p.Skills().MaxLevel(game.SkillMagic) < requiredMagicI {
		return false
	}
	s.introduction(p, false)
	return true
}

func (s *shared) refuseArena(p *game.Player) {
	show(p, kolodionNPCID, []dialogueLine{
		npcLine("You're not allowed in there. Come downstairs if you want to enter my arena."),
	}, nil, nil)
}

// chosenStaff is the staff matching a carried/worn god cape.
func chosenStaff(p *game.Player) int {
	for i := range gods {
		g := &gods[i]
		if (p.Inventory() != nil && p.Inventory().Contains(g.capeID)) ||
			(p.Equipment() != nil && p.Equipment().Contains(g.capeID)) {
			return g.staffID
		}
	}
	return 0
}

func (s *shared) grantStaff(p *game.Player) {
	staff := chosenStaff(p)
	if staff == 0 || s.questI == nil || s.questI.IsComplete(p) {
		return
	}
	if p.Inventory() == nil || p.Inventory().GetFreeSlots() < 1 {
		p.SendMessage("You don't have enough inventory space for the staff.")
		return
	}
	p.Inventory().Adds(staff, 1)
	no := false
	s.questI.Complete(p, quests.CompleteOptions{Scroll: &no, Announce: &no})
	chain := game.NewDialogueChainBuilder().Add(
		game.NewItemStatementDialogue(0, staff, "The guardian hands you an ornate magic staff."))
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

// talkToGuardian is the first staff from the guardian.
func (s *shared) talkToGuardian(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || s.questI == nil {
		return false
	}
	p := event.Player
	if !s.canUseRewardChamber(p) || s.questI.IsComplete(p) {
		return false
	}
	npcID := event.NpcID
	if s.stageI(p) == stageDuelWon {
		show(p, npcID, []dialogueLine{
			playerLine("Hello my friend, Kolodion sent me down."),
			npcLine("Sssshhh... the gods are talking. I can hear their whispers."),
			npcLine("Can you hear them adventurer, they're calling you."),
			playerLine("Erm... ok!"),
			npcLine("Go chant at the statue of the god you most wish to represent in this world, you will be rewarded."),
			npcLine("Once you are done, come back to me. I shall supply you with a mage staff ready for battle."),
		}, nil, nil)
		return true
	}
	opening := []dialogueLine{
		playerLine("Hi."),
		npcLine("Hello adventurer, have you made your choice?"),
		playerLine("I have."),
	}
	if chosenStaff(p) != 0 {
		show(p, npcID, append(opening,
			npcLine("Good, good, I hope you have chosen well. I will now present you with a magic staff. This, along with the cape awarded to you by your chosen god, are all the weapons and armour you will need here."),
		), func() { s.grantStaff(p) }, nil)
	} else {
		show(p, npcID, append(opening,
			npcLine("Good, good, I hope you have chosen well. Have you been rewarded with a cape from your chosen god?"),
			playerLine("I'm afraid I don't have it with me."),
			npcLine("Once you have your cape come back to me, and I shall supply you with a mage staff ready for battle."),
		), nil, nil)
	}
	return true
}

// --- the duel ---

func (s *shared) enterDuel(p *game.Player) {
	if s.canUseRewardChamber(p) || agility.IsBusy(p) {
		return
	}
	if s.stageI(p) == 0 && s.questI != nil {
		s.questI.SetStage(p, stageStarted)
	}
	sendInterfaceRemoval(p)
	agility.RunObstacle(p, nil, []agility.ObstacleStep{
		agility.AnimStep(714, 0),
		agility.GfxStep(111, 0, 92),
		agility.SoundStep(200, 0),
		agility.WaitStep(4),
		agility.TeleStep(arenaArrival),
	}, false)
}

func (s *shared) clearDuel(p *game.Player) {
	if p == nil {
		return
	}
	s.mu.Lock()
	npc := s.duels[p]
	delete(s.duels, p)
	if npc != nil {
		delete(s.owners, npc)
	}
	s.mu.Unlock()
	if npc == nil {
		return
	}
	npc.GetCombat().Reset()
	npc.GetCombat().HitQueue().Clear()
	s.removeNPC(npc)
}

func showForm(npc *game.NPC, form kolodionForm) {
	if form.animation != 0 {
		npc.PerformAnimation(form.animation, 0)
	}
	if form.graphic != 0 {
		npc.PerformGraphic(form.graphic, form.height, 0)
	}
	npc.ForceChat(form.overhead)
}

func (s *shared) startFight(event *plugins.ZoneEvent) {
	if event == nil || event.Player == nil {
		return
	}
	p := event.Player
	index := s.stageI(p) - stageStarted
	if index < 0 || index >= len(kolodionForms) {
		return
	}
	s.mu.Lock()
	_, duelling := s.duels[p]
	s.mu.Unlock()
	if duelling {
		return
	}
	form := kolodionForms[index]
	npc := s.spawnNPC(form.npcID, kolodionSpawn, p)
	if npc == nil {
		return
	}
	npc.SetOwnerOnly(true)
	if coord := npc.MovementCoordinator(); coord != nil {
		coord.SetRadius(0)
	}
	npc.GetCombat() // bind identity
	p.GetCombat()
	s.mu.Lock()
	s.duels[p] = npc
	s.owners[npc] = p
	s.mu.Unlock()
	s.later(2, func() {
		s.mu.Lock()
		current := s.duels[p]
		s.mu.Unlock()
		if current != npc || !npc.IsRegistered() {
			return
		}
		showForm(npc, form)
		npc.GetCombat().Attack(&p.Mobile)
	})
}

func (s *shared) duelOwner(npc *game.NPC) *game.Player {
	if npc == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.owners[npc]
}

// restrictAttacks: only the duellist's magic may touch
// Kolodion (onCanAttack half).
func (s *shared) restrictAttacks(event *plugins.CanAttackEvent) {
	if event == nil || event.Target == nil || event.Attacker == nil {
		return
	}
	player := s.duelOwner(event.Target.AsNPC())
	if player == nil {
		return
	}
	if event.Attacker == &player.Mobile && event.Method != nil &&
		event.Method.Type() == game.CombatTypeMagic {
		return
	}
	allow := false
	event.Allow = &allow
	if event.Attacker == &player.Mobile {
		now := s.now()
		s.mu.Lock()
		last, seen := s.lastMagicReminder[player]
		if !seen {
			last = -10
		}
		remind := now-last >= 10
		if remind {
			s.lastMagicReminder[player] = now
		}
		s.mu.Unlock()
		if remind {
			player.SendMessage("You can only use Magic against Kolodion.")
		}
	}
}

// protectDuel zeroes non-magic / non-owner hits on Kolodion
// (upstream onNpcHitModify; Go rides OnCombatHitDamage).
func (s *shared) protectDuel(event *plugins.CombatHitDamageEvent) {
	if event == nil || event.Target == nil {
		return
	}
	player := s.duelOwner(event.Target.AsNPC())
	if player == nil {
		return
	}
	if event.Attacker == &player.Mobile && event.CombatType == plugins.CombatTypeMagic {
		return
	}
	if damage, ok := event.Damage.(*game.HitDamage); ok && damage != nil {
		damage.SetDamage(0)
	}
}

func (s *shared) returnToBank(p *game.Player) {
	if !p.IsRegistered() {
		return
	}
	p.SetLocation(bankReturn)
	s.afterDuel(p, true)
}

// advanceForm transforms Kolodion on each form's death, or
// ends the duel after the demonic form.
func (s *shared) advanceForm(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	player := s.duelOwner(npc)
	if player == nil {
		return
	}
	event.PreventDeath = true
	next := s.stageI(player) + 1
	if s.questI != nil {
		s.questI.SetStage(player, next)
	}
	index := next - stageStarted
	if index < 0 || index >= len(kolodionForms) {
		s.clearDuel(player)
		s.returnToBank(player)
		return
	}
	form := kolodionForms[index]
	npc.GetCombat().Reset()
	npc.GetCombat().HitQueue().Clear()
	npc.SetNpcTransformationID(form.npcID)
	npc.SetHitpoints(npc.Definition().Hitpoints())
	showForm(npc, form)
	npc.GetCombat().Attack(&player.Mobile)
}

func (s *shared) registerMageArenaI(api *plugins.Api) {
	started, complete := stageStarted, stageCompleteI
	s.questI = quests.RegisterQuest(api, quests.QuestDef{
		Key:             "mage_arena_i",
		Name:            "Mage Arena I",
		VarpID:          progressVarpI,
		HasVarp:         true,
		StartedValue:    &started,
		CompletionValue: &complete,
		QuestPoints:     0,
		BuildJournal:    s.buildJournalI,
		OtherRewards:    []string{"God capes, a matching god staff, and access to the Mage Arena"},
	})
	api.PersistAttribute(legacyStaffAttribute, false)
	api.OnPlayerLogin(s.restoreStaffCompletion)
	api.OnNpcInteraction("Kolodion", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkToKolodion,
	})
	api.OnNpcInteraction("Chamber guardian", map[string]plugins.NpcInteractionHandler{
		"Talk-to": s.talkToGuardian,
	})
	api.OnZoneEnter(arenaZone, s.startFight)
	api.OnZoneExit(arenaZone, func(event *plugins.ZoneEvent) {
		if event != nil {
			s.clearDuel(event.Player)
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil {
			s.clearDuel(event.Player)
		}
	})
	api.OnCanAttack(s.restrictAttacks)
	api.OnCombatHitDamage(s.protectDuel)
	api.OnNpcBeforeDeath(s.advanceForm)
}
