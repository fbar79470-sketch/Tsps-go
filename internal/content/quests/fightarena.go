package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Fight Arena (FightArena.Quest.js, 883 lines, members).
// The words come from the "Fight Arena" transcript page;
// this plugin supplies the variant selector for Lady
// Servil, Hengrad, Sammy/Jeremy, Justin, the Khazard
// guards (Head Guard and Door Guards included), Joe/
// Kelvin, the slaves, the Spectator and General Khazard,
// the start hook, the prose-condition answers, the
// armour chest and cell-key/lock object interactions, the
// arena-fight deaths (Khazard Ogre -> Khazard Scorpion ->
// Bouncer -> General Khazard), the jail teleports and the
// Lady Servil completion action.
//
// Stages (varp 17): 1 started, 2 armour obtained, 3 told
// of the Khali brew, 5 Head Guard drunk + cell keys, 6
// Sammy freed / first arena fight, 8 ogre defeated, 9
// jailed, 10 scorpion defeated, 11 Bouncer defeated, 12
// Servils freed / Khazard attacks, 13 Khazard defeated,
// 14 complete, 15 complete (Khazard defeated).
// Gaps (upstream's own): the cutscenes/camera moves and
// NPC pathing are not reproduced; the arena's east-side
// pens cannot be opened (the cache map seals the cage
// gates), so each fight spawns the beast on the open
// arena floor, as the reference does when it releases
// one; the Khazard barman (1214) is indexed to the
// "Khazard Barman" page, whose flat transcript has no
// Khali-brew option, so this plugin plays the Fight Arena
// barman branch directly through startTranscript once the
// brew is known.

const (
	fightPage                   = "Fight Arena"
	fightVarp                   = 17
	fightStageStarted           = 1
	fightStageArmour            = 2
	fightStageToldBrew          = 3
	fightStageGivenBrew         = 5
	fightStageOgreFight         = 6
	fightStageDefeatedOgre      = 8
	fightStageJail              = 9
	fightStageDefeatedScorpion  = 10
	fightStageDefeatedBouncer   = 11
	fightStageFreedServils      = 12
	fightStageDefeatedKhazard   = 13
	fightStageComplete          = 14
	fightStageCompleteDefeated  = 15
	fightStartHook              = "quest:fight-arena:start"
	fightSammyFreedVariant      = "getting-the-keys-talking-to-sammy-servil-after-getting-the-keys"
	fightSammyFreedFirstStep    = 4
	fightKhazardSceneDelayTicks = 3
	fightKhazardHelmetID        = 74
	fightKhazardArmourID        = 75
	fightKhazardCellKeysID      = 76
	fightKhaliBrewID            = 77
	fightArmourChestObjectID    = 75 // CHEST, shut, "Search"
	fightPrisonDoorObjectID     = 79 // PRISON_GATE_3
	fightSammyCellDoorObjectID  = 80 // PRISON_GATE_4
	fightArenaDoorObjectID      = 82 // DOOR_9
	fightHeadGuardNPCID         = 1209
	fightKhazardBarmanNPCID     = 1214
	fightHengradNPCID           = 1218
	fightSpectatorNPCID         = 1223
	fightGeneralKhazardSpawnID  = 12025
	fightKhazardOgreSpawnID     = 1225
	fightKhazardScorpionSpawnID = 1226
	fightBouncerSpawnID         = 1224
	fightSammySpawnID           = 12030
	fightBarmanBrewMessageID    = "Dg8YuY"
	fightHandBrewMessageID      = "tRXEfT"
	fightKeysGivenMessageID     = "rUfSrN"
	fightSpareKeysMessageID     = "Ck1lJV"
	fightFollowIntoArenaID      = "0Xedz5"
	fightJailTeleportID         = "ND1rhG"
	fightOgreDefeatJailID       = "l2eYgD"
	fightJailReturnID           = "CDVO1E"
	fightArenaTeleportID        = "XDkdB3"
	fightKhazardAttacksID       = "ZGx6Rg"
	fightOgreAttacksID          = "jXf_Wp"
	fightCompleteEscapedID      = "VZ72SC"
	fightCompleteDefeatedID     = "aAxtbU"
	fightSecretsStageAttr       = "quest.secrets_of_the_north.stage"
)

// Cell / arena / jail tiles from the reference coords.
// The arena's east-side beast pens are sealed in the
// cache map, so the player only stands on the open floor
// west of them and the fight beasts are spawned there.
// The jail teleport lands inside Hengrad's cell (Quest
// Helper's cell zone).
var (
	fightJailTile           = game.Location{X: 2599, Y: 3143, Z: 0}
	fightArenaTile          = game.Location{X: 2603, Y: 3156, Z: 0}
	fightArenaDoorTile      = game.Location{X: 2606, Y: 3152, Z: 0}
	fightOgreTile           = game.Location{X: 2604, Y: 3163, Z: 0}
	fightScorpionTile       = game.Location{X: 2603, Y: 3161, Z: 0}
	fightBouncerTile        = game.Location{X: 2604, Y: 3165, Z: 0}
	fightGeneralKhazardTile = game.Location{X: 2603, Y: 3164, Z: 0}
)

func fightIDSet(ids ...int) map[int]bool {
	set := make(map[int]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

var (
	fightKhazardGuardIDs = fightIDSet(
		1208, 1210, 1211, 12019, 12020, 12021, 12022, 12023, 12024)
	fightDoorGuardIDs  = fightIDSet(12017, 12018)
	fightJoeKelvinIDs  = fightIDSet(1216, 1215)
	fightSlaveIDs      = fightIDSet(1217, 12028)
	fightSammyIDs      = fightIDSet(12030, 12031, 12032, 1220, 1221)
	fightLadyServilIDs = fightIDSet(12029, 1219)
	fightJustinIDs     = fightIDSet(12034, 12035)
	// Arena Khazard only (fight form 12025-12027 and the
	// static host 12054). 3510 and 12055-12059 are
	// Secrets of the North's Khazard forms; claiming them
	// here hijacked that quest's dialogue and death state.
	fightGeneralKhazardIDs  = fightIDSet(12025, 12026, 12027, 12054)
	fightKhazardOgreIDs     = fightIDSet(1225, 12040, 12041)
	fightKhazardScorpionIDs = fightIDSet(1226, 12043, 12044)
	fightBouncerIDs         = fightIDSet(1224, 3508, 3509, 6355, 12037, 12038)
)

func fightIsDialogueNPC(npcID int) bool {
	return fightKhazardGuardIDs[npcID] || npcID == fightHeadGuardNPCID ||
		fightDoorGuardIDs[npcID] || fightJoeKelvinIDs[npcID] ||
		fightSlaveIDs[npcID] || fightSammyIDs[npcID] ||
		fightLadyServilIDs[npcID] || npcID == fightHengradNPCID ||
		fightJustinIDs[npcID] || npcID == fightSpectatorNPCID ||
		fightGeneralKhazardIDs[npcID] || npcID == fightKhazardBarmanNPCID
}

type fightArena struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest
	mu    sync.Mutex
	// general / beast are the owner-only fight spawns.
	general map[*game.Player]*game.NPC
	beast   map[*game.Player]*game.NPC
}

func fightWorn(p *game.Player, slot int) int {
	if p == nil || p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(slot).ID()
}

func fightWearingArmour(p *game.Player) bool {
	return fightWorn(p, game.HeadSlot) == fightKhazardHelmetID &&
		fightWorn(p, game.BodySlot) == fightKhazardArmourID
}

func fightHasHelmet(p *game.Player) bool {
	return p81Has(p, fightKhazardHelmetID, 1) ||
		fightWorn(p, game.HeadSlot) == fightKhazardHelmetID
}

func fightHasArmour(p *game.Player) bool {
	return p81Has(p, fightKhazardArmourID, 1) ||
		fightWorn(p, game.BodySlot) == fightKhazardArmourID
}

func fightJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= fightStageComplete:
		return []string{
			"<str>General Khazard's men kidnapped the Servil family</str>",
			"<str>for his Fight Arena. I rescued Sammy, fought the</str>",
			"<str>ogre, scorpion and Bouncer, and Lady Servil paid me.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= fightStageDefeatedKhazard:
		return []string{
			"I defeated General Khazard in battle.",
			"I should return to <col=800000>Lady Servil</col> for my reward.",
		}
	case stage >= fightStageFreedServils:
		return []string{
			"The Servils are free, but General Khazard is attacking me.",
			"I should defeat him or escape and speak to <col=800000>Lady Servil</col>.",
		}
	case stage >= fightStageDefeatedBouncer:
		return []string{
			"I killed Bouncer. General Khazard is furious and attacks me.",
			"I must survive and speak to <col=800000>Lady Servil</col>.",
		}
	case stage >= fightStageDefeatedScorpion:
		return []string{
			"I defeated the Khazard Scorpion.",
			"General Khazard has set his pet <col=800000>Bouncer</col> on me.",
		}
	case stage >= fightStageJail:
		return []string{
			"General Khazard locked me in his jail.",
			"I should talk to <col=800000>Hengrad</col> and fight my way out.",
		}
	case stage >= fightStageDefeatedOgre:
		return []string{
			"I defeated the Khazard Ogre and saved Justin Servil.",
			"I should talk to <col=800000>Sammy Servil</col>.",
		}
	case stage >= fightStageOgreFight:
		return []string{
			"Sammy ran into the arena to help his father.",
			"I must defeat the <col=800000>Khazard Ogre</col>.",
		}
	case stage >= fightStageGivenBrew:
		return []string{
			"The Head Guard gave me the Khazard cell keys.",
			"I should use them on <col=800000>Sammy's cell</col> and free him.",
		}
	case stage >= fightStageToldBrew:
		return []string{
			"The Head Guard wants a <col=800000>Khali brew</col>.",
			"I should buy one from the Khazard barman and give it to him.",
		}
	case stage >= fightStageArmour:
		return []string{
			"I stole a set of Khazard armour from the guards' chest.",
			"I should infiltrate the Fight Arena to the south.",
		}
	case stage >= fightStageStarted:
		return []string{
			"General Khazard's men kidnapped Sir Servil and his son",
			"Jeremy/Sammy for the Fight Arena. I need to find them.",
			"A guard's chest in the building may hold a disguise.",
		}
	}
	return []string{
		"I can start this quest by speaking to <col=800000>Lady Servil</col>",
		"north-east of the <col=800000>Fight Arena</col>.",
		"",
		"There are no requirements, but combat level 50 is recommended.",
	}
}

func fightReward(p *game.Player, q *Quest, opts CompleteOptions) {
	p.Skills().AddExperiences(game.SkillAttack, 12175)
	p.Skills().AddExperiences(game.SkillThieving, 2175)
	// All 1,000 at once: a full bag drops the whole
	// stack rather than losing 999 to a silent failed
	// add and keeping only the old single-coin top-up.
	giveReward(p, coinsItemID, 1000)
}

// ---- dialogue variant selection ----

func (f *fightArena) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p, npcID := ctx.Player, ctx.NpcID
	stage := f.quest.GetStage(p)
	bare := func(variant string) *plugins.NpcDialogueVariantChoice {
		if variant == "" {
			return nil
		}
		return plugins.DialogueVariant(variant)
	}
	switch {
	case fightKhazardGuardIDs[npcID]:
		return bare(f.guardVariant(p, stage))
	case npcID == fightHeadGuardNPCID:
		return bare(f.headGuardVariant(p, stage))
	case fightDoorGuardIDs[npcID]:
		return bare(f.doorGuardVariant(stage))
	case fightJoeKelvinIDs[npcID]:
		if stage >= fightStageArmour {
			return bare("getting-the-keys-talking-to-joe-or-kelvin")
		}
		return bare("entering-the-arena-talking-to-joe-or-kelvin")
	case fightSlaveIDs[npcID]:
		if stage >= fightStageArmour {
			return bare("getting-the-keys-talking-to-a-slave")
		}
		return bare("entering-the-arena-talking-to-slave")
	case fightSammyIDs[npcID]:
		return bare(f.sammyVariant(p, stage))
	case fightLadyServilIDs[npcID]:
		if stage >= fightStageComplete {
			return p81Variant("Lady Servil", "standard-dialogue-after-fight-arena")
		}
		return bare(f.ladyServilVariant(stage))
	case npcID == fightHengradNPCID:
		return bare(f.hengradVariant(stage))
	case fightJustinIDs[npcID]:
		if stage >= fightStageJail {
			return bare("the-battles-talking-to-hengrad-in-the-jail-cell")
		}
		return nil
	case npcID == fightSpectatorNPCID:
		return bare(f.spectatorVariant(stage))
	case fightGeneralKhazardIDs[npcID]:
		return bare(f.generalKhazardVariant(stage))
	}
	return nil
}

func (f *fightArena) ladyServilVariant(stage int) string {
	switch {
	case stage >= fightStageDefeatedKhazard:
		return "the-battles-talking-to-lady-servil-after-defeating-khazard"
	// Quest Helper lets the player leave the arena as
	// soon as Bouncer dies (stage 11) without talking
	// to, or killing, General Khazard.
	case stage >= fightStageDefeatedBouncer:
		return "the-battles-talking-to-lady-servil-after-khazard-attacks"
	case stage >= fightStageOgreFight:
		return "the-battles-talking-to-lady-servil-after-freeing-sammy-from-the-jail"
	case stage >= fightStageToldBrew:
		return "getting-the-keys-talking-to-lady-servil-after-entering-the-arena"
	case stage >= fightStageArmour:
		return "entering-the-arena-talking-to-lady-servil-after-getting-armour"
	case stage >= fightStageStarted:
		return "getting-started-talking-to-lady-servil-after-starting-the-quest"
	}
	return "getting-started-talking-to-lady-servil"
}

func (f *fightArena) hengradVariant(stage int) string {
	switch {
	case stage >= fightStageDefeatedScorpion:
		return "the-battles-talking-to-hengrad-in-the-jail-cell-talking-to-hengrad-after-teleporting-out-of-a-fight"
	case stage >= fightStageJail:
		return "the-battles-talking-to-hengrad-in-the-jail-cell"
	case stage >= fightStageToldBrew:
		return "getting-the-keys-talking-to-hengrad"
	}
	return "entering-the-arena-talking-to-hengrad"
}

func (f *fightArena) sammyVariant(p *game.Player, stage int) string {
	switch {
	case stage >= fightStageDefeatedBouncer:
		return "the-battles-upon-killing-bouncer"
	case stage >= fightStageDefeatedOgre:
		return "the-battles-upon-killing-the-khazard-ogre"
	case stage >= fightStageGivenBrew:
		if p81Has(p, fightKhazardCellKeysID, 1) {
			return fightSammyFreedVariant
		}
		return "getting-the-keys-talking-to-sammy-again"
	case stage >= fightStageStarted:
		return "getting-the-keys-talking-to-sammy-servil"
	}
	return ""
}

func (f *fightArena) headGuardVariant(p *game.Player, stage int) string {
	wearing := fightWearingArmour(p)
	switch {
	case stage >= fightStageOgreFight:
		return "getting-the-keys-talking-to-the-head-guard-after-getting-the-keys"
	case stage >= fightStageGivenBrew:
		if !wearing {
			return "getting-the-keys-talking-to-the-head-guard-after-getting-him-drunk-without-khazard-armour-equipped"
		}
		if p81Has(p, fightKhazardCellKeysID, 1) {
			return "getting-the-keys-talking-to-the-head-guard-after-getting-the-keys"
		}
		return "getting-the-keys-talking-to-the-head-guard-after-losing-the-keys"
	case stage >= fightStageToldBrew:
		if !wearing {
			return "entering-the-arena-talking-to-the-head-guard-without-khazard-armour-equipped"
		}
		if p81Has(p, fightKhaliBrewID, 1) {
			return "getting-the-keys-talking-to-the-head-guard-while-holding-khali-brew"
		}
		return "entering-the-arena-talking-to-the-head-guard-again"
	case stage >= fightStageArmour:
		if !wearing {
			return "entering-the-arena-talking-to-the-head-guard-without-khazard-armour-equipped"
		}
		if stage < fightStageToldBrew {
			f.quest.SetStage(p, fightStageToldBrew)
		}
		return "entering-the-arena-talking-to-the-head-guard-with-khazard-armour-equipped"
	}
	return "entering-the-arena-talking-to-the-head-guard-without-khazard-armour-equipped"
}

func (f *fightArena) guardVariant(p *game.Player, stage int) string {
	switch {
	case stage >= fightStageFreedServils:
		return "the-battles-upon-killing-bouncer-opening-the-door-to-the-arena-after-khazard-attacks"
	case stage >= fightStageOgreFight:
		if fightWearingArmour(p) {
			return "entering-the-arena-talking-to-khazard-guards-with-khazard-armour-equipped"
		}
		return "entering-the-arena-talking-to-a-khazard-guard-inside-the-building-with-the-armour-unequipped"
	case stage >= fightStageArmour:
		return "entering-the-arena-talking-to-khazard-guard-by-the-armour-chest-after-stealing-the-armour"
	}
	return "entering-the-arena-talking-to-off-duty-khazard-guard-by-the-armour-chest"
}

func (f *fightArena) doorGuardVariant(stage int) string {
	// The jail return is the stage-8 leg only. After the
	// scorpion (stage 10) and Bouncer (stage 11) it
	// would teleport into a sealed cell, so those stages
	// fall back to the Door Guard's own generated page.
	if stage >= fightStageDefeatedOgre && stage < fightStageDefeatedScorpion {
		return "the-battles-talking-to-a-spectator-after-defeating-the-ogre-talking-to-a-door-guard"
	}
	if stage >= fightStageStarted && stage < fightStageDefeatedScorpion {
		return "entering-the-arena-talking-to-the-door-guard-with-khazard-armour-equipped"
	}
	return ""
}

func (f *fightArena) spectatorVariant(stage int) string {
	switch {
	case stage >= fightStageDefeatedBouncer:
		return "the-battles-upon-killing-bouncer-talking-to-the-spectator-after-defeating-khazard"
	case stage >= fightStageDefeatedOgre:
		return "the-battles-talking-to-a-spectator-after-defeating-the-ogre"
	case stage >= fightStageOgreFight:
		return "the-battles-talking-to-a-spectator"
	case stage >= fightStageArmour:
		return "entering-the-arena-talking-to-spectator-after-getting-the-armour"
	case stage >= fightStageStarted:
		return "getting-started-talking-to-spectator-after-starting-the-quest"
	}
	return ""
}

func (f *fightArena) generalKhazardVariant(stage int) string {
	switch {
	case stage >= fightStageDefeatedKhazard:
		return "the-battles-upon-defeating-general-khazard"
	// The Khazard attack (ZGx6Rg) is the only step that
	// sets stage 12, and it lives in the post-Bouncer
	// conversation, so that conversation has to be
	// offered at stage 11 (Bouncer dead) or stages 12/13
	// are unreachable.
	case stage >= fightStageDefeatedBouncer:
		return "the-battles-upon-killing-bouncer"
	case stage >= fightStageDefeatedScorpion:
		return "the-battles-upon-killing-the-scorpion"
	case stage >= fightStageDefeatedOgre:
		return "the-battles-upon-killing-the-khazard-ogre"
	}
	return ""
}

// Answers the Fight Arena page's prose conditions.
func (f *fightArena) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !fightIsDialogueNPC(event.NpcID) {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "full inventory") {
		return p81Answer(p.Inventory() != nil && p.Inventory().IsFull())
	}
	if strings.Contains(value, "does not have the khazard armour equipped") ||
		strings.Contains(value, "doesn't have the khazard armour equipped") ||
		strings.Contains(value, "without the khazard armour equipped") {
		return p81Answer(!fightWearingArmour(p))
	}
	if strings.Contains(value, "with the khazard armour equipped") ||
		strings.Contains(value, "has the khazard armour equipped") {
		return p81Answer(fightWearingArmour(p))
	}
	if strings.Contains(value, "5 coins") {
		return p81Answer(p.Inventory().GetAmount(coinsItemID) < 5)
	}
	return nil
}

// ---- start hook / dialogue actions ----

func (f *fightArena) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !fightLadyServilIDs[event.NPCID] || event.Hook != fightStartHook {
		return
	}
	if f.quest.GetStage(event.Player) < fightStageStarted {
		f.quest.SetStage(event.Player, fightStageStarted)
	}
}

func (f *fightArena) spawnGeneralKhazard(p *game.Player) {
	f.mu.Lock()
	_, exists := f.general[p]
	f.mu.Unlock()
	if exists {
		return
	}
	npc := p81SpawnOwner(f.api, fightGeneralKhazardSpawnID,
		fightGeneralKhazardTile, p)
	if npc != nil {
		npc.SetSkipDefaultRespawn(true)
		f.mu.Lock()
		f.general[p] = npc
		f.mu.Unlock()
	}
}

func (f *fightArena) removeGeneralKhazard(p *game.Player) {
	f.mu.Lock()
	npc := f.general[p]
	delete(f.general, p)
	f.mu.Unlock()
	if npc != nil && f.api != nil {
		f.api.RemoveNpc(npc)
	}
}

// The east-side pens are sealed, so the fight beast is
// spawned on the open floor.
func (f *fightArena) spawnFightBeast(p *game.Player, npcID int, tile game.Location) {
	f.removeFightBeast(p)
	npc := p81SpawnOwner(f.api, npcID, tile, p)
	if npc != nil {
		npc.SetSkipDefaultRespawn(true)
		f.mu.Lock()
		f.beast[p] = npc
		f.mu.Unlock()
	}
}

func (f *fightArena) removeFightBeast(p *game.Player) {
	f.mu.Lock()
	npc := f.beast[p]
	delete(f.beast, p)
	f.mu.Unlock()
	if npc != nil && f.api != nil {
		f.api.RemoveNpc(npc)
	}
}

// Sammy runs into the arena and the ogre attacks: bring
// the player in and start the fight. Runs from the
// follow step (10) and again from the ogre step (12), so
// closing the chatbox between them still leaves the
// player in the arena with the ogre; the second call
// keeps the ogre already spawned.
func (f *fightArena) startOgreFight(p *game.Player) {
	if f.quest.GetStage(p) < fightStageOgreFight {
		f.quest.SetStage(p, fightStageOgreFight)
	}
	p81Move(p, fightArenaTile)
	f.mu.Lock()
	current := f.beast[p]
	f.mu.Unlock()
	if current != nil && current.ContentID() == fightKhazardOgreSpawnID &&
		current.IsRegistered() {
		return
	}
	f.spawnFightBeast(p, fightKhazardOgreSpawnID, fightOgreTile)
}

// Item hand-outs and teleports hidden in transcript
// message/action steps.
func (f *fightArena) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil || event.StepID == "" {
		return
	}
	p, stepID := event.Player, event.StepID

	// Message steps fire twice: once as an action, once
	// with kind "message".
	if event.Kind == "message" {
		switch stepID {
		case fightBarmanBrewMessageID:
			if p.Inventory().GetAmount(coinsItemID) >= 5 {
				p81Delete(p, coinsItemID, 5)
				p81Give(p, fightKhaliBrewID, 1)
			}
		case fightHandBrewMessageID:
			if p81Has(p, fightKhaliBrewID, 1) {
				p81Delete(p, fightKhaliBrewID, 1)
			}
			if !p81Has(p, fightKhazardCellKeysID, 1) {
				p81Give(p, fightKhazardCellKeysID, 1)
			}
			if f.quest.GetStage(p) < fightStageGivenBrew {
				f.quest.SetStage(p, fightStageGivenBrew)
			}
		case fightKeysGivenMessageID, fightSpareKeysMessageID:
			if !p81Has(p, fightKhazardCellKeysID, 1) {
				p81Give(p, fightKhazardCellKeysID, 1)
			}
			if f.quest.GetStage(p) < fightStageGivenBrew {
				f.quest.SetStage(p, fightStageGivenBrew)
			}
		}
		return
	}

	switch stepID {
	case fightCompleteEscapedID, fightCompleteDefeatedID:
		if f.quest.IsComplete(p) {
			event.Handled = true
			event.End = true
			return
		}
		defeatedKhazard := f.quest.GetStage(p) >= fightStageDefeatedKhazard
		f.quest.Complete(p, CompleteOptions{})
		if defeatedKhazard {
			f.quest.SetStage(p, fightStageCompleteDefeated)
		}
		event.Handled = true
		event.End = true
	case fightFollowIntoArenaID:
		if f.quest.GetStage(p) < fightStageDefeatedOgre {
			f.startOgreFight(p)
		} else {
			p81Move(p, fightArenaTile)
		}
		event.Handled = true
	case fightOgreAttacksID:
		f.startOgreFight(p)
		event.Handled = true
	case fightOgreDefeatJailID:
		stage := f.quest.GetStage(p)
		if stage < fightStageDefeatedOgre || stage >= fightStageDefeatedScorpion {
			event.Handled = true
			return
		}
		p81Move(p, fightJailTile)
		if stage < fightStageJail {
			f.quest.SetStage(p, fightStageJail)
		}
		event.Handled = true
	case fightJailTeleportID:
		if f.quest.GetStage(p) < fightStageJail {
			f.quest.SetStage(p, fightStageJail)
		}
		p81Move(p, fightJailTile)
		event.Handled = true
	case fightArenaTeleportID:
		p81Move(p, fightArenaTile)
		if stage := f.quest.GetStage(p); stage >= fightStageJail &&
			stage < fightStageDefeatedScorpion {
			f.spawnFightBeast(p, fightKhazardScorpionSpawnID, fightScorpionTile)
		}
		event.Handled = true
	case fightJailReturnID:
		// The door guard's "back to the jail" branch is
		// another way into the Hengrad/scorpion leg;
		// without stage 9 his jail dialogue is not
		// offered. Outside the stage-8/9 window the
		// variant is not offered, and a stale action must
		// not move or advance the player.
		stage := f.quest.GetStage(p)
		if stage < fightStageDefeatedOgre || stage >= fightStageDefeatedScorpion {
			event.Handled = true
			return
		}
		// The jail leg is persisted only once the return
		// actually happened: the player must land in
		// Hengrad's cell before stage 9 is durable.
		p81Move(p, fightJailTile)
		if f.quest.GetStage(p) < fightStageJail {
			f.quest.SetStage(p, fightStageJail)
		}
		event.Handled = true
	case fightKhazardAttacksID:
		if f.quest.GetStage(p) < fightStageFreedServils {
			f.quest.SetStage(p, fightStageFreedServils)
		}
		f.spawnGeneralKhazard(p)
		event.Handled = true
	}
}

// Secrets of the North owns the barman's 100-coin branch
// at its stages 3-5.
func fightSecretsOwnsBarman(p *game.Player) bool {
	stage := p81Attr(p, fightSecretsStageAttr)
	return stage >= 3 && stage <= 5
}

// The Khazard barman's Fight Arena branch is unreachable
// through the index.
func (f *fightArena) handleBarmanTalk(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil ||
		event.NpcID != fightKhazardBarmanNPCID {
		return false
	}
	if action := p81NpcOptionOf(event); action != "" && action != "Talk-to" {
		return false
	}
	p := event.Player
	if f.quest.GetStage(p) < fightStageToldBrew {
		return false
	}
	if fightSecretsOwnsBarman(p) {
		return false
	}
	return f.rt.startTranscript(p, fightKhazardBarmanNPCID, fightPage,
		"getting-the-keys-talking-to-khazard-barman-after-learning-about-the-khali-brew",
		event.NPC)
}

// ---- object interactions ----

func (f *fightArena) searchArmourChest(p *game.Player) {
	stage := f.quest.GetStage(p)
	if stage < fightStageStarted {
		p.SendMessage("The chest is securely locked.")
		return
	}
	helmet, armour := fightHasHelmet(p), fightHasArmour(p)
	if helmet && armour {
		p.SendMessage("You search the chest, but find nothing.")
		if stage == fightStageStarted {
			f.quest.SetStage(p, fightStageArmour)
		}
		return
	}
	var missing []int
	if !helmet {
		missing = append(missing, fightKhazardHelmetID)
	}
	if !armour {
		missing = append(missing, fightKhazardArmourID)
	}
	if p81FreeSlots(p) < len(missing) {
		p.SendMessage("You search the chest and find a helmet and platebody. However, you don't have enough room to take them.")
		return
	}
	for _, itemID := range missing {
		p81Give(p, itemID, 1)
	}
	switch {
	case len(missing) == 2:
		p.SendMessage("You search the chest, and find a helmet and armour of a Khazard guard.")
	case missing[0] == fightKhazardHelmetID:
		p.SendMessage("You search the chest, and find the helmet of a Khazard guard.")
	default:
		p.SendMessage("You search the chest, and find the armour of a Khazard guard.")
	}
	if stage == fightStageStarted {
		f.quest.SetStage(p, fightStageArmour)
	}
}

func (f *fightArena) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if event.ObjectID == fightArmourChestObjectID {
		event.Handled = true
		f.searchArmourChest(event.Player)
		return
	}
	if event.ObjectID == fightSammyCellDoorObjectID ||
		event.ObjectID == fightPrisonDoorObjectID {
		event.Handled = true
		event.Player.SendMessage("The gate is securely locked.")
	}
}

// Doors owns the Door/Open hook; answer its door:toggle
// event first.
func (f *fightArena) handleDoorToggle(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Player == nil || event.Handled {
		return
	}
	if event.ObjectID != fightArenaDoorObjectID {
		return
	}
	option := ""
	if event.Definition != nil {
		interactions := event.Definition.Interactions()
		if event.ClickType >= 1 && event.ClickType <= len(interactions) {
			option = interactions[event.ClickType-1]
		}
	}
	if option != "Open" {
		return
	}
	// Scoped to the arena door's own tile: only loc 82's
	// placement may be locked, never another "Door" that
	// happens to share the id or the name.
	if event.Location.X != fightArenaDoorTile.X ||
		event.Location.Y != fightArenaDoorTile.Y {
		return
	}
	if f.quest.GetStage(event.Player) >= fightStageOgreFight {
		return
	}
	event.Handled = true
	event.Player.SendMessage("The door is securely locked.")
}

func (f *fightArena) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil ||
		event.ItemID != fightKhazardCellKeysID {
		return
	}
	p := event.Player
	if event.ObjectID == fightSammyCellDoorObjectID {
		event.Handled = true
		stage := f.quest.GetStage(p)
		if stage < fightStageGivenBrew {
			p.SendMessage("The gate is securely locked.")
			return
		}
		if stage == fightStageGivenBrew {
			// The wiki plays this as a cutscene with
			// chatbox dialogue; the ogre fight starts
			// from the transcript's own action steps.
			// Steps 0-3 are the chat before the
			// cutscene; the cell is unlocked from
			// step 4 ("Alright, the coast is clear.").
			f.rt.startTranscriptSelect(p, fightSammySpawnID, fightPage,
				fightSammyFreedVariant, nil,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if len(steps) <= fightSammyFreedFirstStep {
						return nil
					}
					return steps[fightSammyFreedFirstStep:]
				})
			return
		}
		if stage < fightStageDefeatedBouncer {
			p.SendMessage("Sammy is in the arena with his father now.")
			return
		}
		p.SendMessage("You've already rescued Sammy from the fight arena.")
		return
	}
	if event.ObjectID == fightPrisonDoorObjectID {
		event.Handled = true
		p.SendMessage("The gate is locked, but Sammy's not in there anyway.")
	}
}

// ---- arena fights ----

// After the kill animation, plays General Khazard's wiki
// scene as chatbox dialogue.
func (f *fightArena) playKhazardScene(p *game.Player, variant string, onStart func()) {
	scheduleLater(f.rt, fightKhazardSceneDelayTicks, func() {
		if onStart != nil {
			onStart()
		}
		f.rt.startTranscript(p, fightGeneralKhazardSpawnID, fightPage, variant, nil)
	})
}

func (f *fightArena) handleNpcDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil {
		return
	}
	p, npcID := event.Killer, event.NpcID
	stage := f.quest.GetStage(p)
	switch {
	case fightKhazardOgreIDs[npcID] && stage >= fightStageOgreFight &&
		stage < fightStageDefeatedOgre:
		f.mu.Lock()
		delete(f.beast, p)
		f.mu.Unlock()
		f.quest.SetStage(p, fightStageDefeatedOgre)
		f.playKhazardScene(p, "the-battles-upon-killing-the-khazard-ogre", nil)
	case fightKhazardScorpionIDs[npcID] && stage >= fightStageJail &&
		stage < fightStageDefeatedScorpion:
		f.mu.Lock()
		delete(f.beast, p)
		f.mu.Unlock()
		f.quest.SetStage(p, fightStageDefeatedScorpion)
		f.playKhazardScene(p, "the-battles-upon-killing-the-scorpion",
			func() {
				f.spawnFightBeast(p, fightBouncerSpawnID, fightBouncerTile)
			})
	case fightBouncerIDs[npcID] && stage >= fightStageDefeatedScorpion &&
		stage < fightStageDefeatedBouncer:
		f.mu.Lock()
		delete(f.beast, p)
		f.mu.Unlock()
		f.quest.SetStage(p, fightStageDefeatedBouncer)
		f.playKhazardScene(p, "the-battles-upon-killing-bouncer", nil)
	case fightGeneralKhazardIDs[npcID] && stage >= fightStageFreedServils &&
		stage < fightStageDefeatedKhazard:
		f.mu.Lock()
		delete(f.general, p)
		f.mu.Unlock()
		f.quest.SetStage(p, fightStageDefeatedKhazard)
		f.playKhazardScene(p, "the-battles-upon-defeating-general-khazard", nil)
	}
}

// Relogging mid-fight loses the owner-only beast;
// respawn the required one.
func (f *fightArena) restoreFight(p *game.Player) {
	stage := f.quest.GetStage(p)
	switch {
	case stage >= fightStageOgreFight && stage < fightStageDefeatedOgre:
		f.spawnFightBeast(p, fightKhazardOgreSpawnID, fightOgreTile)
	case stage >= fightStageJail && stage < fightStageDefeatedScorpion:
		f.spawnFightBeast(p, fightKhazardScorpionSpawnID, fightScorpionTile)
	case stage >= fightStageDefeatedScorpion && stage < fightStageDefeatedBouncer:
		f.spawnFightBeast(p, fightBouncerSpawnID, fightBouncerTile)
	}
}

func (f *fightArena) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.restoreFight(event.Player)
	f.rt.refreshQuestList(event.Player, false)
}

func (f *fightArena) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	f.removeGeneralKhazard(event.Player)
	f.removeFightBeast(event.Player)
}

func registerFightArena(rt *runtime, api *plugins.Api) *fightArena {
	f := &fightArena{
		rt: rt, api: api,
		general: map[*game.Player]*game.NPC{},
		beast:   map[*game.Player]*game.NPC{},
	}
	f.quest = rt.registerQuest(api, QuestDef{
		Key:             "fight_arena",
		Name:            "Fight Arena",
		VarpID:          fightVarp,
		HasVarp:         true,
		StartedValue:    intPtr(fightStageStarted),
		CompletionValue: intPtr(fightStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillAttack, Amount: 12175, Label: "Attack"},
			{SkillID: game.SkillThieving, Amount: 2175, Label: "Thieving"},
		},
		ScrollItemID:    intPtr(coinsItemID),
		RewardItemLabel: "1,000 Coins",
		OtherRewards:    []string{"Access to the Fight Arena"},
		BuildJournal:    fightJournal,
		OnReward:        fightReward,
	})
	api.OnNpcDialogueVariant(f.selectVariant)
	api.OnNpcDialogueCondition(f.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", f.handleStartHook)
	api.OnCustomEvent("npc-dialogue:action", f.handleAction)
	api.OnCustomEvent("door:toggle", f.handleDoorToggle)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": f.handleBarmanTalk,
	})
	api.OnObjectInteraction(f.handleObject)
	noted := false
	api.OnItemOnObject(f.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnNpcDeath(f.handleNpcDeath)
	api.OnPlayerLogin(f.handleLogin)
	api.OnPlayerLogout(f.handleLogout)
	return f
}
