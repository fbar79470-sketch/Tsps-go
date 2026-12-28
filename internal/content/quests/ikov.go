package quests

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Temple of Ikov (TempleOfIkov.Quest.js, 645 lines).
// Words come from the "Temple of Ikov" transcript page;
// this file supplies the variant selector for Lucien,
// Winelda and the Guardians of Armadyl, the start hook,
// the prose-condition answers, the limpwurt-root
// teleport, the Fire Warrior kill and the staff hand-in
// that completes the quest.
//
// Stages (varp 26): 10 started, 50 crossed the lava, 60
// killed the Fire Warrior, 70 carrying the Staff of
// Armadyl, 80 complete.
//
// The world's Lucien spawns (3443/3444) are transform
// placeholders with no options in this cache, so each
// quester gets a private working Lucien: 13608 (Talk-to
// only) at the Flying Horse Inn and 13607 (level 14,
// Talk-to/Attack) at his house. Both are removed on
// completion/logout. The Fire Warrior (3448) is spawned
// when his door is opened; Winelda's teleports cross the
// lava; the push-wall and ice-arrow chest are wired. The
// staff and the Armadyl pendant live on no map object in
// this cache, so the plugin grants them on the
// transcript actions that hand them over.
//
// The player's side (varp-less attribute) drives the
// Guardians: agreeing to help them sets "guardians" and
// hands over the Armadyl pendant; taking Lucien's side
// in the dialogue sets "lucien" and unlocks taking the
// staff.

const (
	ikovPage      = "Temple of Ikov"
	ikovVarp      = 26
	ikovStartHook = "quest:temple-of-ikov:start"

	ikovStageStarted  = 10
	ikovStageCrossed  = 50
	ikovStageWarrior  = 60
	ikovStageStaff    = 70
	ikovStageComplete = 80

	// 13608 has Talk-to only (the inn informant); 13607
	// is the level-14 fight.
	ikovInnLucienNPC   = 13608
	ikovHouseLucienNPC = 13607
	ikovWineldaNPC     = 3447
	ikovFireWarriorNPC = 3448

	ikovLucienPendantItem   = 86
	ikovArmadylPendantItem  = 87
	ikovStaffItem           = 84
	ikovIceArrowsItem       = 78
	ikovLimpwurtItem        = 225
	ikovBootsItem           = 88
	ikovLimpwurtRequired    = 20
	ikovIceArrowsPerSearch  = 5
	ikovFireWarriorDoorObj  = 93
	ikovFireWarriorDoorType = 0
	ikovFireWarriorDoorFace = 1
	ikovPushWallObj         = 1597
	ikovIceChestObj         = 375

	ikovSideAttr      = "quest.temple_of_ikov.side"
	ikovSideNone      = 0
	ikovSideGuardians = 1
	ikovSideLucien    = 2

	ikovRangedXP    = 10500
	ikovFletchingXP = 8000

	// Winelda's root hand-in and her repeat teleport.
	ikovWineldaRootStep   = "UB9hSI"
	ikovWineldaRepeatStep = "7xhwuW"
	// The Fire Warrior's fire bolt knocks the player
	// back from the door.
	ikovKnockbackStep = "i4DijU"
	// The guardian attacks when Lucien's follower takes
	// the staff.
	ikovTakeStaffStep    = "zJVI_k"
	ikovArmadylPendantLn = "You will need this pendant to attack him."
)

var (
	ikovLucienNPCs = map[int]bool{
		13525: true, 13526: true, 13527: true,
		ikovHouseLucienNPC: true, ikovInnLucienNPC: true,
		13609: true, 3443: true, 3444: true,
	}
	ikovGuardianNPCs = map[int]bool{3445: true, 3446: true}
	// Lucien's two quest-complete endings.
	ikovCompleteSteps = map[string]bool{"f8loKo": true, "rgR_39": true}
	// Guardian "attacks the player" stage directions:
	// the player backed Lucien.
	ikovLucienLoyaltySteps = map[string]bool{
		"Z00rUz": true, "GUJaTp": true, "yPcDYb": true,
		"yW7QWI": true, "KcVBoC": true,
	}
	// World tiles (cache placements): Lucien
	// placeholders, the fire-warrior door, the wall
	// north of the skeletons and the ice chest.
	ikovInnTile       = game.Location{X: 2573, Y: 3321, Z: 0}
	ikovHouseTile     = game.Location{X: 3122, Y: 3483, Z: 0}
	ikovDoorTile      = game.Location{X: 2646, Y: 9870, Z: 0}
	ikovWarriorTile   = game.Location{X: 2646, Y: 9867, Z: 0}
	ikovKnockbackTile = game.Location{X: 2646, Y: 9874, Z: 0}
	ikovPushWallTile  = game.Location{X: 2643, Y: 9892, Z: 0}
	ikovIceChestTile  = game.Location{X: 2634, Y: 9908, Z: 0}
	// West side of the lava, in the skeleton corridor,
	// per Winelda's teleport.
	ikovLandingTile = game.Location{X: 2644, Y: 9890, Z: 0}
)

type ikovLucienSpawns struct {
	inn, house *game.NPC
}

type templeOfIkov struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	// Private owner-only NPCs, one set per player,
	// never world-visible.
	lucien      map[*game.Player]*ikovLucienSpawns
	fireWarrior map[*game.Player]*game.NPC
}

func (q *templeOfIkov) stage(p *game.Player) int { return q.quest.GetStage(p) }
func (q *templeOfIkov) sideOf(p *game.Player) int {
	return p83AttrInt(p, ikovSideAttr)
}
func (q *templeOfIkov) limpwurtCount(p *game.Player) int {
	if p == nil {
		return 0
	}
	return p.Inventory().GetAmount(ikovLimpwurtItem)
}
func (q *templeOfIkov) wearingArmadylPendant(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	for _, item := range p.Equipment().Items() {
		if item.ID() == ikovArmadylPendantItem {
			return true
		}
	}
	return false
}

func (q *templeOfIkov) journal(p *game.Player, quest *Quest, stage int, row *Row) []string {
	switch {
	case stage >= ikovStageComplete:
		return []string{
			"<str>I recovered the Staff of Armadyl.</str>",
			"<str>I decided the fate of Lucien and the guardians.</str>",
			"",
			"<col=ff0000>QUEST COMPLETE!</col>",
		}
	case stage >= ikovStageStaff:
		if q.sideOf(p) == ikovSideGuardians {
			return []string{
				"I refused to steal the Staff of Armadyl.",
				"I must defeat <col=800000>Lucien</col> while wearing the",
				"Armadyl pendant.",
			}
		}
		return []string{
			"I found the Guardians of Armadyl.",
			"I must decide who receives the <col=800000>Staff of Armadyl</col>.",
		}
	case stage >= ikovStageWarrior:
		return []string{
			"I defeated the Fire Warrior of Lesarkus.",
			"I should search the Temple of Ikov for the guardians.",
		}
	case stage >= ikovStageStarted:
		return []string{
			"Lucien gave me his pendant.",
			"I need <col=800000>20 limpwurt roots</col> and must find Winelda.",
		}
	default:
		return []string{
			"I can start this quest by speaking to <col=800000>Lucien</col>",
			"at the Flying Horse Inn in East Ardougne.",
			"It requires 42 Thieving.",
		}
	}
}

// selectVariant: which transcript variant each speaker
// plays, by quest stage and side.
func (q *templeOfIkov) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	p := ctx.Player
	stage := q.stage(p)
	variant := plugins.DialogueVariant
	switch {
	case ikovLucienNPCs[ctx.NpcID]:
		if ctx.NpcID == ikovHouseLucienNPC || ctx.NpcID == 3444 {
			if stage >= ikovStageStaff {
				return variant("finishing-up-talking-to-lucien-near-varrock")
			}
			return variant("starting-out-talking-to-lucien-again")
		}
		switch {
		case stage == 0:
			return variant("starting-out-talking-to-lucien")
		case stage < ikovStageComplete:
			return variant("starting-out-talking-to-lucien-again")
		default:
			return variant("finishing-up-talking-to-lucien-near-varrock")
		}
	case ctx.NpcID == ikovWineldaNPC:
		switch {
		case stage < ikovStageStarted:
			return variant("inside-the-dungeon-talking-to-winelda")
		case stage < ikovStageCrossed:
			return variant("inside-the-dungeon-talking-to-winelda-again")
		default:
			return variant("inside-the-dungeon-talking-to-winelda-after-giving-the-limpwurts")
		}
	case ikovGuardianNPCs[ctx.NpcID]:
		if stage >= ikovStageStaff {
			return variant("inside-the-dungeon-talking-to-a-guardian-of-armadyl-while-carrying-the-staff-of-armadyl")
		}
		switch q.sideOf(p) {
		case ikovSideGuardians:
			return variant("inside-the-dungeon-talking-to-the-guardian-of-armadyl-after-agreeing-to-kill-lucien")
		case ikovSideLucien:
			return variant("inside-the-dungeon-taking-the-staff-of-armadyl-while-helping-lucien")
		default:
			return variant("inside-the-dungeon-talking-to-a-guardian-of-armadyl-while-not-wearing-the-pendant-of-lucien")
		}
	case ctx.NpcID == ikovFireWarriorNPC:
		return variant("inside-the-dungeon-talking-to-the-fire-warrior-of-lesarkus")
	}
	return nil
}

// answerCondition answers the page's prose conditions.
func (q *templeOfIkov) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	if !ikovLucienNPCs[event.NpcID] && !ikovGuardianNPCs[event.NpcID] &&
		event.NpcID != ikovWineldaNPC && event.NpcID != ikovFireWarriorNPC {
		return nil
	}
	p := event.Player
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	switch {
	case strings.Contains(value, "inventory is full"):
		return answer(false)
	case strings.Contains(value, "lost the pendant"):
		return answer(!p83Held(p, ikovLucienPendantItem, 1))
	case strings.Contains(value, "still has the pendant"):
		return answer(p83Held(p, ikovLucienPendantItem, 1))
	case strings.Contains(value, "with 42 thieving"):
		return answer(p.Skills().CurrentLevel(game.SkillThieving) >= 42)
	case strings.Contains(value, "without 42 thieving"):
		return answer(p.Skills().CurrentLevel(game.SkillThieving) < 42)
	case strings.Contains(value, "chest has arrows"):
		return answer(false)
	case strings.Contains(value, "chest is empty"):
		return answer(true)
	case strings.Contains(value, "no limpwurt roots"):
		return answer(q.limpwurtCount(p) == 0)
	case strings.Contains(value, "1-19 limpwurt roots"):
		count := q.limpwurtCount(p)
		return answer(count >= 1 && count <= 19)
	case strings.Contains(value, "20 limpwurt roots"):
		return answer(q.limpwurtCount(p) >= ikovLimpwurtRequired)
	case strings.Contains(value, "lost the armadyl pendant"):
		return answer(!p83Held(p, ikovArmadylPendantItem, 1))
	case strings.Contains(value, "still has the armadyl pendant"):
		return answer(p83Held(p, ikovArmadylPendantItem, 1))
	case strings.Contains(value, "does not have the staff"):
		return answer(!p83Held(p, ikovStaffItem, 1))
	case strings.Contains(value, "has the staff"):
		return answer(p83Held(p, ikovStaffItem, 1))
	}
	return nil
}

// ---- private Lucien / Fire Warrior spawns ----

func (q *templeOfIkov) spawnPrivateNpc(p *game.Player, id int, tile game.Location) *game.NPC {
	npc := q.api.SpawnNpc(id, tile, p)
	if npc == nil {
		return nil
	}
	npc.SetOwner(p)
	npc.SetOwnerOnly(true)
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	// Without this the death task queues the
	// definition's own respawn.
	npc.SetSkipDefaultRespawn(true)
	return npc
}

// removeStalePrivateSpawns: a missed logout leaves a
// player's private NPCs in the world while the map
// forgets them (it is keyed by the discarded player
// object). Clear any leftover owner NPCs for this player
// before spawning a fresh set, so logins cannot pile
// copies on one tile. Ownership is matched by object
// first, then by username for spawns from an earlier
// session of the same account.
func (q *templeOfIkov) removeStalePrivateSpawns(p *game.Player, ids map[int]bool) {
	if q.rt.npcsFunc == nil {
		return
	}
	var stale []*game.NPC
	for _, npc := range q.rt.npcsFunc() {
		if npc == nil || !ids[npc.ID] || !npc.IsOwnerOnly() {
			continue
		}
		owner := npc.Owner()
		if owner == p || (owner != nil && owner.Username == p.Username) {
			stale = append(stale, npc)
		}
	}
	for _, npc := range stale {
		q.api.RemoveNpc(npc)
	}
}

// ensureLucien: the inn Lucien exists from login while
// the quest is open; his house double (the attackable
// one) exists once the quest has started.
func (q *templeOfIkov) ensureLucien(p *game.Player) {
	if q.quest.IsComplete(p) {
		q.removeLucien(p)
		return
	}
	entry := q.lucien[p]
	if entry == nil {
		q.removeStalePrivateSpawns(p, map[int]bool{
			ikovInnLucienNPC: true, ikovHouseLucienNPC: true,
		})
		entry = &ikovLucienSpawns{}
		q.lucien[p] = entry
	}
	if entry.inn == nil {
		entry.inn = q.spawnPrivateNpc(p, ikovInnLucienNPC, ikovInnTile)
	}
	if q.stage(p) >= ikovStageStarted && entry.house == nil {
		entry.house = q.spawnPrivateNpc(p, ikovHouseLucienNPC, ikovHouseTile)
	}
}

func (q *templeOfIkov) removeLucien(p *game.Player) {
	entry := q.lucien[p]
	if entry == nil {
		return
	}
	delete(q.lucien, p)
	if entry.inn != nil {
		q.api.RemoveNpc(entry.inn)
	}
	if entry.house != nil {
		q.api.RemoveNpc(entry.house)
	}
}

func (q *templeOfIkov) ensureFireWarrior(p *game.Player) *game.NPC {
	if existing := q.fireWarrior[p]; existing != nil {
		return existing
	}
	q.removeStalePrivateSpawns(p, map[int]bool{ikovFireWarriorNPC: true})
	npc := q.spawnPrivateNpc(p, ikovFireWarriorNPC, ikovWarriorTile)
	if npc != nil {
		q.fireWarrior[p] = npc
	}
	return npc
}

func (q *templeOfIkov) removeFireWarrior(p *game.Player) {
	npc := q.fireWarrior[p]
	if npc == nil {
		return
	}
	delete(q.fireWarrior, p)
	q.api.RemoveNpc(npc)
}

func (q *templeOfIkov) removeSpawns(p *game.Player) {
	q.removeLucien(p)
	q.removeFireWarrior(p)
}

// ---- dialogue hooks ----

// Wiki: 42 Thieving and 40 Ranged.
var ikovRequiredSkills = []struct {
	skill, level int
	label        string
}{
	{game.SkillThieving, 42, "Thieving"},
	{game.SkillRanged, 40, "Ranged"},
}

func (q *templeOfIkov) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if !ikovLucienNPCs[event.NPCID] || event.Hook != ikovStartHook {
		return
	}
	p := event.Player
	if q.stage(p) >= ikovStageStarted {
		return
	}
	missing := false
	for _, req := range ikovRequiredSkills {
		if p.Skills().MaxLevel(req.skill) < req.level {
			p.SendMessage("You need a " + req.label +
				" level of at least " + itoa(req.level) +
				" to start this quest.")
			missing = true
		}
	}
	if missing {
		return
	}
	q.quest.SetStage(p, ikovStageStarted)
	if !p83Held(p, ikovLucienPendantItem, 1) {
		p.Inventory().Adds(ikovLucienPendantItem, 1)
	}
	q.ensureLucien(p)
}

// handleDialogueLine: agreeing to help the Guardians
// hands over the Armadyl pendant.
func (q *templeOfIkov) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil ||
		!ikovGuardianNPCs[event.NPCID] {
		return
	}
	if !strings.Contains(event.Text, ikovArmadylPendantLn) {
		return
	}
	p := event.Player
	if q.stage(p) < ikovStageStarted {
		return
	}
	p.SetAttribute(ikovSideAttr, ikovSideGuardians)
	if !p83Held(p, ikovArmadylPendantItem, 1) {
		p.Inventory().Adds(ikovArmadylPendantItem, 1)
		p.SendMessage("The guardian hands you an Armadyl pendant.")
	}
}

func (q *templeOfIkov) takeLimpwurts(p *game.Player) {
	remaining := ikovLimpwurtRequired
	for remaining > 0 && p.Inventory().GetAmount(ikovLimpwurtItem) > 0 {
		p.Inventory().DeleteNumber(ikovLimpwurtItem, 1)
		remaining--
	}
}

func (q *templeOfIkov) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NPCID == ikovWineldaNPC && event.StepID == ikovWineldaRootStep:
		if q.stage(p) < ikovStageStarted || q.quest.IsComplete(p) {
			return
		}
		if q.stage(p) >= ikovStageCrossed {
			return
		}
		if q.limpwurtCount(p) < ikovLimpwurtRequired {
			return
		}
		q.takeLimpwurts(p)
		q.quest.SetStage(p, ikovStageCrossed)
		p83MoveTo(p, ikovLandingTile)
	case event.NPCID == ikovWineldaNPC && event.StepID == ikovWineldaRepeatStep:
		if q.stage(p) < ikovStageCrossed {
			return
		}
		p83MoveTo(p, ikovLandingTile)
	case event.NPCID == ikovFireWarriorNPC && event.StepID == ikovKnockbackStep:
		p83MoveTo(p, ikovKnockbackTile)
	case ikovGuardianNPCs[event.NPCID] && ikovLucienLoyaltySteps[event.StepID]:
		if q.stage(p) >= ikovStageStarted {
			p.SetAttribute(ikovSideAttr, ikovSideLucien)
		}
	case ikovGuardianNPCs[event.NPCID] && event.StepID == ikovTakeStaffStep:
		if q.stage(p) < ikovStageStaff {
			// Past this stage no one hands out another,
			// so with no room it stays and talking
			// again retries. The floor won't do: an
			// item there despawns, leaving the quest
			// stuck.
			if p.Inventory().GetAddableAmount(game.NewItem(ikovStaffItem, 1)) < 1 {
				p.SendMessage("You don't have enough inventory space.")
				return
			}
			p.Inventory().Adds(ikovStaffItem, 1)
			p.SendMessage("You take the Staff of Armadyl.")
			q.quest.SetStage(p, ikovStageStaff)
		}
	case ikovLucienNPCs[event.NPCID] && ikovCompleteSteps[event.StepID]:
		if !q.quest.IsComplete(p) {
			if p83Held(p, ikovStaffItem, 1) {
				p.Inventory().DeleteNumber(ikovStaffItem, 1)
			}
			q.quest.Complete(p, CompleteOptions{})
		}
	}
}

// handleFireWarriorDeath: killing the Fire Warrior
// advances the quest once the lava is crossed.
func (q *templeOfIkov) handleFireWarriorDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NpcID != ikovFireWarriorNPC {
		return
	}
	p := event.Killer
	delete(q.fireWarrior, p)
	if q.stage(p) >= ikovStageWarrior {
		return
	}
	if q.stage(p) >= ikovStageCrossed {
		q.quest.SetStage(p, ikovStageWarrior)
	}
}

// handleLucienDeath: killing the house Lucien wearing
// the Armadyl pendant is the good ending.
func (q *templeOfIkov) handleLucienDeath(event *plugins.NpcDeathEvent) {
	if event == nil || event.Killer == nil || event.NpcID != ikovHouseLucienNPC {
		return
	}
	p := event.Killer
	if entry := q.lucien[p]; entry != nil && entry.house != nil {
		q.api.RemoveNpc(entry.house)
		entry.house = nil
	}
	if q.quest.IsComplete(p) || q.sideOf(p) != ikovSideGuardians {
		return
	}
	if !q.wearingArmadylPendant(p) {
		return
	}
	q.rt.startTranscript(p, ikovHouseLucienNPC, ikovPage,
		"finishing-up-defeating-lucien", nil)
}

// canLaunchFireWarriorAttack: only ice arrows hurt him,
// launched from a bow that takes them or a thrown
// weapon (the ammo slot still holding the ice arrows).
func (q *templeOfIkov) canLaunchFireWarriorAttack(p *game.Player, method game.CombatMethod) bool {
	if method == nil || method.Type() != game.CombatTypeRanged {
		return false
	}
	arrows := p.Equipment().ItemAt(game.AmmunitionSlot)
	if arrows.ID() != ikovIceArrowsItem || arrows.Amount() < 1 {
		return false
	}
	if src, ok := p.ItemDefinitions().(game.WeaponInfoSource); ok && src != nil {
		switch src.WeaponInterfaceName(p.Equipment().GetWeapon().ID()) {
		case "DART", "KNIFE", "THROWNAXE", "OBBY_RINGS", "BLOWPIPE":
			return true
		}
	}
	weapon := p.GetCombat().RangedWeapon()
	if weapon == nil || weapon.UsesWeaponSlotAmmo {
		return false
	}
	for _, ammoID := range weapon.AmmoIDs {
		if ammoID == ikovIceArrowsItem {
			return true
		}
	}
	return false
}

func (q *templeOfIkov) handleCanAttack(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	attacker := event.Attacker.AsPlayer()
	target := event.Target.AsNPC()
	if attacker == nil || target == nil {
		return
	}
	if target.ID == ikovFireWarriorNPC && event.Method != nil {
		// Judge ordinary attacks before launch;
		// previously queued and reflected damage is
		// unchanged.
		if !q.canLaunchFireWarriorAttack(attacker, event.Method) {
			event.Allow = plugins.BoolPtr(false)
		}
		return
	}
	// Lucien instead requires the Armadyl pendant; his
	// transcript explains a refusal.
	if target.ID != ikovHouseLucienNPC {
		return
	}
	if q.wearingArmadylPendant(attacker) {
		return
	}
	event.Allow = plugins.BoolPtr(false)
	if !attacker.GetDialogueManager().IsActive() {
		q.rt.startTranscript(attacker, ikovHouseLucienNPC, ikovPage,
			"finishing-up-attacking-lucien-without-wearing-the-armadyl-pendant",
			nil)
	}
}

// ---- interactions ----

func ikovNpcAction(event *plugins.NpcInteractionEvent) string {
	if event.Action != "" {
		return strings.ToLower(event.Action)
	}
	if event.ClickType >= 1 && event.ClickType <= len(event.Actions) {
		return strings.ToLower(event.Actions[event.ClickType-1])
	}
	return ""
}

// handleNpcInteraction: the private Luciens are not
// indexed, so their Talk-to is replayed here.
func (q *templeOfIkov) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Handled {
		return false
	}
	p := event.Player
	action := ikovNpcAction(event)
	switch {
	case event.NpcID == ikovInnLucienNPC:
		if action != "talk-to" {
			return false
		}
		event.Handled = true
		variant := "starting-out-talking-to-lucien"
		if q.stage(p) >= ikovStageStarted {
			variant = "starting-out-talking-to-lucien-again"
		}
		q.rt.startTranscript(p, event.NpcID, ikovPage, variant, event.NPC)
		return true
	case event.NpcID == ikovHouseLucienNPC && action == "talk-to":
		event.Handled = true
		q.rt.startTranscript(p, event.NpcID, ikovPage,
			"finishing-up-talking-to-lucien-near-varrock", event.NPC)
		return true
	}
	return false
}

func (q *templeOfIkov) openIceChest(p *game.Player) {
	if p.Inventory().IsFull() {
		p.SendMessage("You do not have enough space for the arrows.")
		return
	}
	if p.Inventory().GetAmount(ikovIceArrowsItem) > 0 {
		p.SendMessage("You search the chest, but find nothing.")
		return
	}
	p.Inventory().Adds(ikovIceArrowsItem, ikovIceArrowsPerSearch)
	p.SendMessage("You found some ice arrows!")
}

// openFireWarriorDoorTile: OSRS swings the door open;
// the cache has no separate open loc for 93 (every
// "Door" sharing its models keeps clip type 2 and only
// differs by its Open/Close option), so opening it means
// taking the closed wall off the map: the doorway tile
// becomes walkable and stops blocking arrows, and the
// removal is broadcast and remembered across scene
// reloads like any Doors deregister.
func (q *templeOfIkov) openFireWarriorDoorTile() {
	if manager := q.api.GetObjectManager(); manager != nil {
		manager.Deregister(game.NewGameObject(
			ikovFireWarriorDoorObj, ikovDoorTile,
			ikovFireWarriorDoorType, ikovFireWarriorDoorFace, nil), true)
	}
}

func (q *templeOfIkov) openFireWarriorDoor(p *game.Player) {
	if q.stage(p) < ikovStageStarted || q.quest.IsComplete(p) {
		return
	}
	q.openFireWarriorDoorTile()
	q.ensureFireWarrior(p)
	q.rt.startTranscript(p, ikovFireWarriorNPC, ikovPage,
		"inside-the-dungeon-opening-door-in-the-fire-warrior-room", nil)
}

func (q *templeOfIkov) handleObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Player == nil || event.Handled {
		return
	}
	p := event.Player
	switch {
	case event.ObjectID == ikovFireWarriorDoorObj && event.Location == ikovDoorTile:
		if q.stage(p) < ikovStageStarted || q.quest.IsComplete(p) {
			return
		}
		event.Handled = true
		q.openFireWarriorDoor(p)
	case event.ObjectID == ikovPushWallObj && event.Location == ikovPushWallTile:
		event.Handled = true
		here := p.Location()
		y := ikovPushWallTile.Y - 1
		if here.Y <= ikovPushWallTile.Y {
			y = ikovPushWallTile.Y + 1
		}
		p83MoveTo(p, game.Location{X: ikovPushWallTile.X, Y: y, Z: here.Z})
	case event.ObjectID == ikovIceChestObj && event.Location == ikovIceChestTile:
		event.Handled = true
		q.openIceChest(p)
	}
}

func registerTempleOfIkov(rt *runtime, api *plugins.Api) *templeOfIkov {
	q := &templeOfIkov{
		rt: rt, api: api,
		lucien:      make(map[*game.Player]*ikovLucienSpawns),
		fireWarrior: make(map[*game.Player]*game.NPC),
	}
	rt.templeOfIkov = q
	q.quest = rt.registerQuest(api, QuestDef{
		Key:             "temple_of_ikov",
		Name:            "Temple of Ikov",
		VarpID:          ikovVarp,
		HasVarp:         true,
		StartedValue:    intPtr(ikovStageStarted),
		CompletionValue: intPtr(ikovStageComplete),
		QuestPoints:     1,
		XPRewards: []XPReward{
			{SkillID: game.SkillRanged, Amount: ikovRangedXP, Label: "Ranged"},
			{SkillID: game.SkillFletching, Amount: ikovFletchingXP, Label: "Fletching"},
		},
		RewardItemID:    intPtr(ikovBootsItem),
		RewardItemLabel: "Boots of lightness",
		OtherRewards:    []string{"Armies of Gielinor side unlocked"},
		BuildJournal:    q.journal,
		OnReward: func(p *game.Player, quest *Quest, opts CompleteOptions) {
			q.removeSpawns(p)
			if !opts.experience() {
				return
			}
			p.Skills().AddExperiences(game.SkillRanged, ikovRangedXP)
			p.Skills().AddExperiences(game.SkillFletching, ikovFletchingXP)
		},
	})
	api.PersistAttribute(ikovSideAttr, ikovSideNone)

	api.OnNpcDialogueVariant(q.selectVariant)
	api.OnNpcDialogueCondition(q.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", q.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", q.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:action", q.handleAction)
	// Talk-to is option 1 on both private Luciens
	// (inn Talk-to only; house Talk-to/Attack).
	api.OnNpcClick([]int{ikovInnLucienNPC, ikovHouseLucienNPC}, 1,
		q.handleNpcInteraction)
	api.OnObjectInteraction(q.handleObject)
	api.OnCanAttack(q.handleCanAttack)
	api.OnNpcDeath(q.handleFireWarriorDeath)
	api.OnNpcDeath(q.handleLucienDeath)
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if event == nil || event.Player == nil {
			return
		}
		rt.refreshQuestList(event.Player, false)
		q.ensureLucien(event.Player)
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		if event != nil && event.Player != nil {
			q.removeSpawns(event.Player)
		}
	})
	return q
}
