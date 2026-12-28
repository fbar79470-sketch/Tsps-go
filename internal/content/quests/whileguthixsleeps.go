package quests

import (
	"strings"
	"sync"

	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// While Guthix Sleeps (members), ported from
// WhileGuthixSleeps.Quest.js plus its wgs/ modules
// (Movario, Fellowship, DarkSquall, Surok, Alliance, Chasm,
// Temple, Stone, Rewards; ~1,620 lines total). Words come
// from the "While Guthix Sleeps" transcript page.
//
// Stages (varp 4092, varbit 9653): 10 started, 30 assassins
// defeated, 40 Movario lead, 100 Movario's base, 200
// fellowship, 210 mercenaries, 220-280 spy/seed, 300 first
// recruits, 310 serum, 320 sketch, 340 all recruits, 400
// Dark Squall, 490 catacombs, 520 Silif's cell, 530/540
// Silif fed/restored, 550 armour given, 560 escort, 580
// Silif left, 590 Surok, 597 Surok down, 610 orb planted,
// 620 alliance, 630 swap, 650, 700 chasm lead, 710 Movario
// persuaded, 720 chasm, 760 cube, 800 temple door, 805
// Balance Elemental, 820 elemental down, 850 Stone touched,
// 880 tormented demons down, 900 complete.
//
// Requirements: 180 QP, 72 Thieving, 67 Magic, 66 Agility,
// 65 Farming/Herblore, 62 Hunter, Attack+Strength 130 (or
// 99 in either), and Defender of Varrock, Path of
// Glouphrie, Fight Arena, Dream Mentor, Hand in the Sand,
// Wanted!, Temple of the Eye, Tears of Guthix, Nature
// Spirit, A Tail of Two Cats.
// Rewards: 5 QP, 80,000 Thieving, 75,000 Farming/Herblore,
// 50,000 Hunter XP, Ancient Guthixian Temple access.
//
// Gaps: private-area instances (assassin ambush, Movario's
// base, catacombs, chasm, temple, Stone) are owner-only
// spawns without area isolation or scenery replacement;
// scripted combat (Thaerisk's damage, Surok/Balance/demon
// mechanics, guard prayers) is plain NPC combat with death
// hooks; Movario resource pallets and statue/gauge puzzle
// keep their rules but weight reads carried quest weights
// only; charge-orb spell seam absent, so an unpowered orb
// used on the carved tile opens the trapdoor; temple statue
// puzzle folded into the door at stage 760+; synapse weapon
// crafting simplified to anvil + iron bar.

const (
	wgsPage = "While Guthix Sleeps"

	wgsVarp   = 4092
	wgsVarbit = 9653

	wgsIvy        = 13510
	wgsThaerisk   = 13511
	wgsAssassin1  = 13514
	wgsAssassin2  = 13515
	wgsLaunderer  = 13516
	wgsHunter     = 1504
	wgsBroav      = 13518
	wgsIdria      = 13540
	wgsAkrisae    = 13543
	wgsSilif      = 13519
	wgsJailSilif  = 13524
	wgsArmSilif   = 13521
	wgsSurok      = 13482
	wgsSquallNPC  = 13565
	wgsFallen     = 13551
	wgsMovario    = 13567
	wgsBalance    = 13528
	wgsKuradal    = 13623
	wgsDirtyShirt = 29521
	wgsBroavItem  = 29518
	wgsTrained    = 29519
	wgsCoins      = 995
	wgsFungus     = 2970
	wgsCharos     = 6465
	wgsNotes1     = 29525
	wgsNotes2     = 29526
	wgsRubyKey    = 29523
	wgsBasket     = 29522
	wgsTeleorb    = 29536
	wgsSerum      = 29532
	wgsSuperSerum = 29531
	wgsSketch     = 29533
	wgsCellKey    = 29534
	wgsStrangeOrb = 29535
	wgsEnriched   = 29538
	wgsSynapse    = 29580
	wgsDuradel    = 29596

	wgsAttrAssassins = "while-guthix-sleeps:assassins-defeated"
	wgsAttrShirt     = "while-guthix-sleeps:shirt-paid"
	wgsAttrBroav     = "while-guthix-sleeps:broav-trained"
	wgsAttrTrail     = "while-guthix-sleeps:broav-trail"
	wgsAttrNotes     = "while-guthix-sleeps:notes-read"
	wgsAttrWires     = "while-guthix-sleeps:wires"
	wgsAttrStairs    = "while-guthix-sleeps:stairs-safe"
	wgsAttrBookcase  = "while-guthix-sleeps:bookcase-open"
	wgsAttrBed       = "while-guthix-sleeps:bed-chest"
	wgsAttrPainting  = "while-guthix-sleeps:painting-open"
	wgsAttrGauge     = "while-guthix-sleeps:pressure-gauge"
	wgsAttrWeights   = "while-guthix-sleeps:statue-weights"
	wgsAttrTries     = "while-guthix-sleeps:door-tries"
	wgsAttrRune      = "while-guthix-sleeps:door-rune"
	wgsAttrMerc      = "while-guthix-sleeps:mercenaries-defeated"
	wgsAttrRecruits  = "while-guthix-sleeps:recruits"
	wgsAttrOrbOpen   = "while-guthix-sleeps:catacomb-open"
	wgsAttrSilifFood = "while-guthix-sleeps:silif-fed"
	wgsAttrSilifPot  = "while-guthix-sleeps:silif-restored"
	wgsAttrArmour    = "while-guthix-sleeps:silif-armour"
	wgsAttrBlocks    = "while-guthix-sleeps:elemental-blocks"
	wgsAttrDuradel   = "while-guthix-sleeps:duradel-notes"
	wgsAttrDurRead   = "while-guthix-sleeps:duradel-notes-read"
)

var (
	wgsPrereqs = []string{
		"defender_of_varrock", "the_path_of_glouphrie", "fight_arena",
		"dream_mentor", "hand_in_the_sand", "wanted", "temple_of_the_eye",
		"tears_of_guthix", "nature_spirit", "a_tail_of_two_cats",
	}
	wgsMercenaries = map[int]int{13535: 0, 13536: 1, 13537: 2}
	wgsRecruitIDs  = map[int]int{
		13618: 0, 13620: 1, 13622: 2, 13559: 3, 13613: 4, 13615: 5, 13616: 6,
	}
	wgsEliteArmour = []int{29560, 29562, 29564}
	wgsSquallRobes = []int{29566, 29568, 29570}
	wgsDemons      = map[int]bool{13601: true, 13602: true}
	wgsRunes       = []int{556, 557, 554, 555, 558}
	wgsWeights     = []int{29527, 29528, 29529}
	wgsKilos       = []int{1, 2, 5}
)

type whileGuthixSleeps struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	mu      sync.Mutex
	spawned map[*game.Player][]*game.NPC
	demons  map[*game.Player]map[int]bool
}

func (w *whileGuthixSleeps) stage(p *game.Player) int { return w.quest.GetStage(p) }
func (w *whileGuthixSleeps) advance(p *game.Player, stage int) {
	if w.stage(p) < stage {
		w.quest.SetStage(p, stage)
	}
}
func wgsHeld(p *game.Player, id int) bool { return p81Has(p, id, 1) }
func wgsVal(p *game.Player, key string) int {
	return p81Attr(p, key)
}

func wgsGive(p *game.Player, id int) bool {
	if wgsHeld(p, id) {
		return true
	}
	if p81FreeSlots(p) <= 0 {
		p.SendMessage("You need a free inventory space.")
		return false
	}
	p81Give(p, id, 1)
	return true
}

func (w *whileGuthixSleeps) play(p *game.Player, npcID int, variant string) bool {
	return w.rt.startTranscript(p, npcID, wgsPage, variant, nil)
}

func (w *whileGuthixSleeps) requirement(p *game.Player) bool {
	skills := p.Skills()
	for _, req := range []struct{ skill, level int }{
		{game.SkillThieving, 72}, {game.SkillMagic, 67}, {game.SkillAgility, 66},
		{game.SkillFarming, 65}, {game.SkillHerblore, 65}, {game.SkillHunter, 62},
	} {
		if skills.MaxLevel(req.skill) < req.level {
			return false
		}
	}
	if p81Attr(p, questPointsAttribute) < 180 {
		return false
	}
	attack, strength := skills.MaxLevel(game.SkillAttack), skills.MaxLevel(game.SkillStrength)
	if attack+strength < 130 && attack < 99 && strength < 99 {
		return false
	}
	for _, key := range wgsPrereqs {
		if !k132aQuestComplete(w.rt, p, key) {
			return false
		}
	}
	return true
}

func (w *whileGuthixSleeps) spawn(p *game.Player, id int, tile game.Location) *game.NPC {
	npc := p81SpawnOwner(w.api, id, tile, p)
	if npc != nil {
		w.mu.Lock()
		w.spawned[p] = append(w.spawned[p], npc)
		w.mu.Unlock()
	}
	return npc
}

func (w *whileGuthixSleeps) ambush(p *game.Player) {
	w.spawn(p, wgsThaerisk, game.Location{X: 2913, Y: 3451, Z: 1})
	for i, id := range []int{wgsAssassin1, wgsAssassin2} {
		if wgsVal(p, wgsAttrAssassins)&(1<<uint(i)) == 0 {
			if npc := w.spawn(p, id, game.Location{X: 2913 + i*3, Y: 3450 + i, Z: 1}); npc != nil {
				npc.SetHitpoints(275)
			}
		}
	}
}

// ---- NPC talks ----

func (w *whileGuthixSleeps) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	stage := w.stage(p)
	action := p81NpcOptionOf(event)
	if action != "Talk-to" && action != "Plant-orb" {
		return false
	}
	switch event.NpcID {
	case wgsIvy:
		if stage == 0 && !w.requirement(p) {
			p.SendMessage("You do not yet meet the requirements for While Guthix Sleeps.")
			event.Handled = true
			return true
		}
		variant := "the-crux-eqal-talking-to-ivy-sophista"
		if stage >= 200 {
			variant = "forming-a-fellowship-talking-to-ivy-sophista"
		} else if stage > 0 {
			variant = "the-crux-eqal-talking-to-ivy-sophista-talking-to-ivy-again"
		}
		event.Handled = true
		return w.play(p, event.NpcID, variant)
	case wgsThaerisk:
		if stage >= 900 {
			event.Handled = true
			return w.play(p, event.NpcID, "post-quest-dialogue-talking-to-thaerisk")
		}
		if stage >= 300 {
			return false
		}
		variant := "the-crux-eqal-talking-to-thaerisk-before-starting-the-quest"
		switch {
		case stage >= 200:
			variant = "forming-a-fellowship-talking-to-thaerisk-with-movario-s-notes-talking-to-thaerisk-again"
		case stage >= 100:
			if wgsHeld(p, wgsNotes1) && wgsHeld(p, wgsNotes2) && wgsVal(p, wgsAttrNotes) != 3 {
				p.SendMessage("Read both volumes of Movario's notes all the way through before showing them to Thaerisk.")
				event.Handled = true
				return true
			}
			if wgsHeld(p, wgsNotes1) && wgsHeld(p, wgsNotes2) {
				variant = "forming-a-fellowship-talking-to-thaerisk-with-movario-s-notes"
			} else {
				variant = "forming-a-fellowship-talking-to-thaerisk-without-movario-s-notes"
			}
		case stage >= 40:
			variant = "the-crux-eqal-talking-to-thaerisk-after-killing-the-assassins-talking-to-thaerisk-again"
		case stage >= 30:
			variant = "the-crux-eqal-talking-to-thaerisk-after-killing-the-assassins"
		case stage > 0:
			variant = "the-crux-eqal-talking-to-thaerisk-after-starting-the-quest"
		}
		event.Handled = true
		return w.play(p, event.NpcID, variant)
	case wgsLaunderer:
		if stage < 40 || stage >= 200 {
			return false
		}
		if wgsVal(p, wgsAttrShirt) != 0 && !wgsHeld(p, wgsDirtyShirt) {
			wgsGive(p, wgsDirtyShirt)
		}
		variant := "monitoring-movario-talking-to-the-khazard-launderer"
		if wgsVal(p, wgsAttrShirt) != 0 {
			variant += "-talking-to-the-khazard-launderer-again"
		}
		event.Handled = true
		return w.play(p, event.NpcID, variant)
	case wgsHunter:
		if stage < 40 || stage >= 200 {
			return false
		}
		variant := "monitoring-movario-talking-to-the-hunting-expert"
		if wgsHeld(p, wgsBroavItem) {
			variant += "-with-a-broav"
		}
		event.Handled = true
		return w.play(p, event.NpcID, variant)
	case wgsIdria, wgsAkrisae:
		if stage < 200 {
			return false
		}
		event.Handled = true
		return w.play(p, event.NpcID, "forming-a-fellowship-talking-to-idria")
	case wgsJailSilif, wgsArmSilif:
		if stage < 400 {
			return false
		}
		event.Handled = true
		return w.play(p, event.NpcID, "the-dark-squall-talking-to-silif")
	case wgsMovario:
		if stage < 700 {
			return false
		}
		event.Handled = true
		return w.play(p, event.NpcID, "the-chasm-of-tears-talking-to-movario")
	case wgsKuradal:
		event.Handled = true
		if stage >= 900 && wgsVal(p, wgsAttrDuradel) == 0 {
			p.SetAttribute(wgsAttrDuradel, 1)
			wgsGive(p, wgsDuradel)
		}
		return w.play(p, event.NpcID, "post-quest-dialogue-talking-to-kuradal")
	}
	if bit, ok := wgsRecruitIDs[event.NpcID]; ok && stage >= 200 && stage < 400 {
		event.Handled = true
		p.SetAttribute(wgsAttrRecruits, wgsVal(p, wgsAttrRecruits)|(1<<uint(bit)))
		recruits := wgsVal(p, wgsAttrRecruits)
		if stage == 280 && recruits&15 == 15 {
			w.advance(p, 300)
		}
		if stage == 320 && recruits&127 == 127 {
			w.advance(p, 340)
		}
		return w.play(p, event.NpcID, "forming-a-fellowship-recruiting-the-heroes")
	}
	return false
}

func (w *whileGuthixSleeps) handleHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok {
		return
	}
	if event.Hook == "quest:while-guthix-sleeps:start" && w.stage(event.Player) == 0 &&
		w.requirement(event.Player) {
		w.advance(event.Player, 10)
	}
}

func (w *whileGuthixSleeps) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok {
		return
	}
	p := event.Player
	stage := w.stage(p)
	after := func(action func()) {
		prev := event.After
		event.After = func() {
			if prev != nil {
				prev()
			}
			action()
		}
	}
	switch {
	case event.NPCID == wgsThaerisk && stage == 30 &&
		strings.HasPrefix(event.Text, "According to our spies, Movario has hired"):
		after(func() { w.advance(p, 40) })
	case event.NPCID == wgsThaerisk && stage >= 100 && stage < 200 &&
		strings.HasPrefix(event.Text, "Head for the hidden entrance to the temple at McGrubor"):
		after(func() { w.advance(p, 200) })
	case stage == 610 && event.Text == "Let's finish this.":
		after(func() { w.advance(p, 620) })
	case stage >= 650 && stage < 700 && event.Text == "Good luck, [player name].":
		after(func() { w.advance(p, 700) })
	case stage >= 880 && stage < 900 && event.Text == "And the world will be safe once more.":
		after(func() {
			if !k132aQuestComplete(w.rt, p, "dragon_slayer_ii") {
				w.quest.Complete(p, CompleteOptions{})
			}
		})
	case stage >= 880 && stage < 900 && event.Text == "Yes! The dragonkin will rise once more!":
		after(func() { w.quest.Complete(p, CompleteOptions{}) })
	case stage == 700 && event.NPCID == wgsMovario &&
		strings.HasPrefix(event.Text, "Okay, fine! Given I have no choice"):
		after(func() { w.advance(p, 710) })
	case (event.NPCID == wgsJailSilif || event.NPCID == wgsArmSilif) &&
		event.Text == "Very well. I'm right behind you.":
		after(func() { w.advance(p, 560) })
	}
}

func (w *whileGuthixSleeps) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok {
		return
	}
	p := event.Player
	stage := w.stage(p)
	switch event.StepID {
	case "c_eyt5":
		if event.NPCID == wgsThaerisk && stage < 30 {
			w.ambush(p)
		}
	case "Ydfl3K":
		if event.NPCID == wgsLaunderer && wgsVal(p, wgsAttrShirt) == 0 &&
			p.Inventory().GetAmount(wgsCoins) >= 500 {
			p81Delete(p, wgsCoins, 500)
			p.SetAttribute(wgsAttrShirt, 1)
		}
	case "B-CCWE":
		if event.NPCID == wgsLaunderer {
			p.SetAttribute(wgsAttrShirt, 1)
			wgsGive(p, wgsDirtyShirt)
		}
	case "yDZ8x8":
		if event.NPCID == wgsHunter {
			wgsGive(p, wgsFungus)
		}
	case "bti8GZ":
		if event.NPCID == wgsHunter && wgsHeld(p, wgsBroavItem) {
			p81Delete(p, wgsBroavItem, 1)
			wgsGive(p, wgsTrained)
			p.SetAttribute(wgsAttrBroav, 1)
		}
	case "M-1iYQ":
		if stage == 210 {
			w.advance(p, 220)
		}
	case "-nHiI-":
		if stage == 220 && wgsGive(p, wgsTeleorb) {
			w.advance(p, 230)
		}
	case "IEZmjv":
		if stage == 240 {
			w.advance(p, 250)
		}
	case "gZGuU3":
		if stage == 300 && wgsHeld(p, wgsSuperSerum) {
			p81Delete(p, wgsSuperSerum, 1)
			w.advance(p, 310)
		}
	case "jRTuWB":
		if stage == 310 && wgsHeld(p, wgsSketch) {
			p81Delete(p, wgsSketch, 1)
			w.advance(p, 320)
		}
	case "sFonMo":
		if stage == 340 {
			w.advance(p, 400)
		}
	case "HNclnD":
		if w.hasEliteArmour(p) {
			for _, id := range wgsEliteArmour {
				p81Delete(p, id, 1)
			}
			p.SetAttribute(wgsAttrArmour, 1)
			w.advance(p, 550)
		}
	case "IjPhKv":
		wgsGive(p, wgsTeleorb)
	case "MWB2tX":
		w.advance(p, 650)
		p81Move(p, game.Location{X: 2945, Y: 3820, Z: 0})
	}
}

func (w *whileGuthixSleeps) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p := event.Player
	onPage := false
	for _, page := range event.Pages {
		if strings.TrimPrefix(page.Page, "Transcript:") == wgsPage {
			onPage = true
		}
	}
	if !onPage {
		return nil
	}
	coins := p.Inventory().GetAmount(wgsCoins)
	switch event.StepID {
	case "-FdFB2", "eX5ZCW":
		return p81Answer(true)
	case "CrWVlN", "ty1vnJ":
		return p81Answer(false)
	case "MTSYQB":
		return p81Answer(coins < 500)
	case "XDhCSl":
		return p81Answer(coins >= 500)
	case "fybOZL":
		return p81Answer(p81FreeSlots(p) <= 0)
	case "eg19BN":
		return p81Answer(upEquipped(p, game.RingSlot) == wgsCharos)
	}
	if strings.Contains(event.Text, "sided with Lucien") {
		return p81Answer(false)
	}
	if strings.Contains(event.Text, "sided with the Guardians of Armadyl") {
		return p81Answer(true)
	}
	return nil
}

func (w *whileGuthixSleeps) hasEliteArmour(p *game.Player) bool {
	for _, id := range wgsEliteArmour {
		if !wgsHeld(p, id) {
			return false
		}
	}
	return true
}

func wgsDressed(p *game.Player, ids []int) bool {
	for _, id := range ids {
		found := false
		for _, slot := range []int{game.HeadSlot, game.BodySlot, game.LegSlot} {
			if upEquipped(p, slot) == id {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (w *whileGuthixSleeps) handleNpcDeath(event *plugins.NpcDeathEvent) {
	p := event.Killer
	if p == nil {
		return
	}
	stage := w.stage(p)
	switch {
	case event.NpcID == wgsAssassin1 || event.NpcID == wgsAssassin2:
		bit := 0
		if event.NpcID == wgsAssassin2 {
			bit = 1
		}
		p.SetAttribute(wgsAttrAssassins, wgsVal(p, wgsAttrAssassins)|(1<<uint(bit)))
		if wgsVal(p, wgsAttrAssassins)&3 == 3 && stage < 30 {
			w.advance(p, 30)
			p.SendMessage("Both assassins have been defeated. Speak to Thaerisk.")
		}
	case wgsMercenaries[event.NpcID] >= 0 && (event.NpcID == 13535 || event.NpcID == 13536 || event.NpcID == 13537):
		p.SetAttribute(wgsAttrMerc, wgsVal(p, wgsAttrMerc)|(1<<uint(wgsMercenaries[event.NpcID])))
		if wgsVal(p, wgsAttrMerc)&7 == 7 && stage == 200 {
			w.advance(p, 210)
			p.SendMessage("The mercenaries have been defeated. Speak to Idria.")
			p81Move(p, game.Location{X: 2657, Y: 3501, Z: 0})
		}
	case event.NpcID == wgsSurok || event.NpcID == wgsSquallNPC:
		if stage >= 580 && stage < 597 {
			w.advance(p, 597)
			w.spawn(p, wgsFallen, game.Location{X: 4145, Y: 4850, Z: 1})
			p.SendMessage("Surok collapses. Plant the teleorb on him.")
		}
	case event.NpcID == wgsBalance:
		if stage >= 800 && stage < 820 {
			w.advance(p, 820)
			p.SendMessage("The Balance Elemental falls. Touch the Stone of Jas.")
		}
	case wgsDemons[event.NpcID]:
		w.mu.Lock()
		if w.demons[p] == nil {
			w.demons[p] = map[int]bool{}
		}
		w.demons[p][event.NpcID] = true
		both := len(w.demons[p]) >= 2
		w.mu.Unlock()
		if both && stage >= 850 && stage < 880 {
			w.advance(p, 880)
			p.SendMessage("Both tormented demons have been defeated. Speak to Idria.")
		}
	case event.NpcID == 13463 || event.NpcID == 13464:
		if stage >= 490 && stage < 900 {
			for _, id := range wgsEliteArmour {
				if !wgsHeld(p, id) {
					p81Drop(p, id, 1, event.Location)
					break
				}
			}
		}
	}
}

// ---- items on NPCs / objects ----

func (w *whileGuthixSleeps) handleItemOnNpc(event *plugins.PluginItemOnNpcEvent) {
	p := event.Player
	stage := w.stage(p)
	switch {
	case event.ItemID == wgsDirtyShirt && event.NpcID == wgsBroav:
		event.Handled = true
		loc := p.Location()
		if absInt(loc.X-2519) > 15 || absInt(loc.Y-3249) > 15 {
			p.SendMessage("The broav cannot pick up a scent here. Try the ruined building near the battlefield.")
			return
		}
		if wgsVal(p, wgsAttrTrail) != 0 {
			return
		}
		p.SendMessage("You let the broav sniff the dirty shirt...")
		p.SetAttribute(wgsAttrTrail, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(10840, 1)
		}
		p.SendMessage("The broav seems to have found something interesting...")
	case event.ItemID == wgsTeleorb && stage >= 230 && stage < 240:
		// Planting on the spy.
		event.Handled = true
		p81Delete(p, wgsTeleorb, 1)
		w.advance(p, 240)
		p.SendMessage("You plant the teleorb on the stranger.")
	case event.ItemID == wgsTeleorb && (event.NpcID == wgsFallen || event.NpcID == wgsSurok) && stage >= 597:
		event.Handled = true
		p81Delete(p, wgsTeleorb, 1)
		w.advance(p, 610)
		p81Move(p, game.Location{X: 4142, Y: 4854, Z: 1})
		p.SendMessage("You plant the teleorb on Surok. Return to the alliance at Falador.")
	case event.ItemID == wgsSuperSerum && stage >= 300:
		event.Handled = true
		p81Delete(p, wgsSuperSerum, 1)
		w.advance(p, 310)
	case (event.NpcID == wgsJailSilif) && stage >= 520:
		if w.hasEliteArmour(p) && wgsVal(p, wgsAttrSilifFood) != 0 && wgsVal(p, wgsAttrSilifPot) != 0 {
			event.Handled = true
			for _, id := range wgsEliteArmour {
				p81Delete(p, id, 1)
			}
			p.SetAttribute(wgsAttrArmour, 1)
			w.advance(p, 550)
			return
		}
		name := strings.ToLower(p.ItemName(event.ItemID))
		isPotion := strings.HasPrefix(name, "restore potion")
		if isPotion && wgsVal(p, wgsAttrSilifPot) == 0 {
			event.Handled = true
			p81Delete(p, event.ItemID, 1)
			p.SetAttribute(wgsAttrSilifPot, 1)
			w.silifAdvance(p)
			p.SendMessage("You carefully administer the restoration potion to Silif.")
		} else if !isPotion && wgsVal(p, wgsAttrSilifFood) == 0 && event.ItemID == 379 {
			event.Handled = true
			p81Delete(p, event.ItemID, 1)
			p.SetAttribute(wgsAttrSilifFood, 1)
			w.silifAdvance(p)
			p.SendMessage("You carefully feed the food to Silif.")
		}
	}
}

func (w *whileGuthixSleeps) silifAdvance(p *game.Player) {
	if wgsVal(p, wgsAttrSilifFood) != 0 && wgsVal(p, wgsAttrSilifPot) != 0 {
		w.advance(p, 540)
	} else {
		w.advance(p, 530)
	}
}

func (w *whileGuthixSleeps) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	ids := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	// Serum + sketch supplies / enriched seed combinations
	// simplified: serum on sketch materials.
	if ids[wgsSerum] && w.stage(p) >= 250 && w.stage(p) < 300 {
		event.Handled = true
		p81Delete(p, wgsSerum, 1)
		wgsGive(p, wgsSuperSerum)
		return
	}
	if ids[wgsSynapse] && ids[2347] {
		event.Handled = true
		p.SendMessage("You need an iron bar to do that.")
	}
}

func (w *whileGuthixSleeps) handleItemAction(event *plugins.PluginItemActionEvent) {
	p := event.Player
	switch event.ItemID {
	case wgsNotes1, wgsNotes2:
		if strings.EqualFold(event.Option, "Read") {
			event.Handled = true
			bit := 1
			if event.ItemID == wgsNotes2 {
				bit = 2
			}
			p.SetAttribute(wgsAttrNotes, wgsVal(p, wgsAttrNotes)|bit)
			p.SendMessage("You read Movario's research notes.")
		}
	case wgsBasket:
		if strings.EqualFold(event.Option, "Search") {
			event.Handled = true
			wgsGive(p, wgsRubyKey)
		}
	case wgsDuradel:
		if strings.EqualFold(event.Option, "Read") {
			event.Handled = true
			p.SetAttribute(wgsAttrDurRead, 1)
			p.SendMessage("Duradel's notes describe forging demon parts into weapons.")
		}
	case wgsSynapse:
		if strings.EqualFold(event.Option, "Inspect") {
			event.Handled = true
			if wgsVal(p, wgsAttrDurRead) != 0 {
				p.SendMessage("Duradel's notes mentioned creating a weapon out of demon parts... Maybe I should try it with this.")
			} else {
				p.SendMessage("I'm not sure what to do with this... Maybe I could ask one of the heroes that confronted Lucien for some ideas.")
			}
		}
	}
}

// Movario base + catacombs + chasm/temple/stone objects.
func (w *whileGuthixSleeps) handleObjectInteraction(event *plugins.ObjectInteractionEvent) {
	p := event.Player
	stage := w.stage(p)
	claim := func() { event.Handled = true }
	id := event.ObjectID
	switch {
	case id == 53277 || id == 53278 || id == 53279: // broav table
		claim()
		if wgsVal(p, wgsAttrTrail) == 0 {
			return
		}
		switch id {
		case 53277:
			p.SetAttribute(wgsAttrTrail, 2)
			p.SendMessage("You find a trapdoor underneath the broken table.")
		case 53278:
			p.SetAttribute(wgsAttrTrail, 3)
		case 53279:
			p81Delete(p, wgsDirtyShirt, 1)
			w.advance(p, 100)
			p81Move(p, game.Location{X: 4147, Y: 4954, Z: 0})
			for _, guard := range []struct {
				id   int
				tile game.Location
			}{{13531, game.Location{X: 4144, Y: 4954, Z: 0}},
				{13532, game.Location{X: 4137, Y: 4947, Z: 0}},
				{13533, game.Location{X: 4128, Y: 4959, Z: 0}},
				{13534, game.Location{X: 4120, Y: 4974, Z: 0}}} {
				w.spawn(p, guard.id, guard.tile)
			}
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendVarbit(10840, wgsVal(p, wgsAttrTrail))
		}
	case id == 53347: // Taverley up
		claim()
		p81Move(p, game.Location{X: 2914, Y: 3450, Z: 1})
	case id == 53348:
		claim()
		p81Move(p, game.Location{X: 2914, Y: 3450, Z: 0})
	case stage >= 100 && id >= 53914 && id <= 53920: // wire bookcases
		claim()
		index := id - 53914
		progress := wgsVal(p, wgsAttrWires)
		switch {
		case progress >= 7:
			p.SendMessage("The electric gate is already deactivated.")
		case index != progress:
			p.SendMessage("You find no lever here. Follow the illuminated floor wire.")
		default:
			p.SetAttribute(wgsAttrWires, progress+1)
			if progress == 6 {
				p.SendMessage("The electric gate is deactivated.")
			} else {
				p.SendMessage("You hear a click as you pull a lever. A floor wire illuminates.")
			}
		}
	case stage >= 100 && (id == 53921 || id == 53922): // electric gate
		claim()
		if wgsVal(p, wgsAttrWires) < 7 {
			p.SendMessage("The live gate gives you an electric shock.")
			return
		}
		y := 4952
		if p.Location().Y < 4953 {
			y = 4954
		}
		p81Move(p, game.Location{X: 4181, Y: y, Z: 0})
	case stage >= 100 && id == 53924: // spiral stairs
		claim()
		if strings.Contains(strings.ToLower(p81OptionOf(event)), "search") {
			p.SetAttribute(wgsAttrStairs, 1)
			p.SendMessage("You find and disable a trap in the stairs.")
			return
		}
		if wgsVal(p, wgsAttrStairs) == 0 {
			p.SendMessage("A trap springs from the staircase! Search it before climbing.")
			return
		}
		p81Move(p, game.Location{X: 4180, Y: 4950, Z: 1})
	case stage >= 100 && id == 53927:
		claim()
		p81Move(p, game.Location{X: 4180, Y: 4950, Z: 0})
	case stage >= 100 && (id == 53941 || id == 53940): // desk
		claim()
		wgsGive(p, wgsNotes1)
	case stage >= 100 && id == 53938: // waste basket
		claim()
		wgsGive(p, wgsBasket)
	case stage >= 100 && id == 53939: // ruby bookcase
		claim()
		p.SendMessage("There is a ruby-coloured lock in this bookcase.")
	case stage >= 100 && id == 53949: // bed
		claim()
		if wgsVal(p, wgsAttrBed) == 0 {
			p.SetAttribute(wgsAttrBed, 1)
		}
		p.SendMessage("There is a chest hidden beneath the bed.")
	case stage >= 100 && id >= 53950 && id <= 53953: // bed chest
		claim()
		bed := wgsVal(p, wgsAttrBed)
		option := strings.ToLower(p81OptionOf(event))
		switch {
		case bed < 2:
			p.SendMessage("The bed chest is locked.")
		case option == "open" && bed < 3:
			p.SendMessage("A trap springs from the chest! Search it before opening.")
		case option == "open":
			p.SetAttribute(wgsAttrBed, 4)
		case bed == 2:
			p.SetAttribute(wgsAttrBed, 3)
			p.SendMessage("You disable the trap in the bed chest.")
		case bed == 3:
			p.SendMessage("The chest is safe. Open it first.")
		default:
			wgsGive(p, wgsNotes2)
		}
	case stage >= 100 && id == 53885: // painting
		claim()
		p.SetAttribute(wgsAttrPainting, 1)
		p.SendMessage("A lever is hidden behind the painting. You pull it.")
	case stage >= 100 && id == 53884: // broken wall
		claim()
		y := 4949
		if p.Location().Y > 4948 {
			y = 4946
		}
		p81Move(p, game.Location{X: 4179, Y: y, Z: 1})
	case stage >= 100 && id == 53937: // gauge
		claim()
		if wgsVal(p, wgsAttrGauge) == 0 {
			p.SetAttribute(wgsAttrGauge, 5+p81RandInt(36))
		}
		p.SendMessage("The pressure gauge reads " +
			itoaSmall(wgsVal(p, wgsAttrGauge)+wgsVal(p, wgsAttrWeights)) + " tickits.")
	case stage >= 100 && id == 53935: // pile of weights
		claim()
		wgsGive(p, wgsWeights[1])
	case stage >= 100 && id == 53897: // exit door
		claim()
		if p.Location().X < 4160 {
			y := 4956
			if p.Location().Y > 4955 {
				y = 4954
			}
			p81Move(p, game.Location{X: p.Location().X, Y: y, Z: 0})
			return
		}
		if wgsVal(p, wgsAttrGauge) == 0 {
			p.SetAttribute(wgsAttrGauge, 5+p81RandInt(36))
		}
		carried := 0
		for i, wid := range wgsWeights {
			carried += p.Inventory().GetAmount(wid) * wgsKilos[i]
		}
		if carried != wgsVal(p, wgsAttrGauge)+wgsVal(p, wgsAttrWeights) {
			tries := (wgsVal(p, wgsAttrTries) + 1) % 3
			p.SetAttribute(wgsAttrTries, tries)
			if tries != 0 {
				p.SendMessage("The door stays locked. " + itoaSmall(3-tries) + " attempts remain.")
				return
			}
			for _, nid := range []int{wgsNotes1, wgsNotes2} {
				p81Delete(p, nid, p.Inventory().GetAmount(nid))
			}
			p.SendMessage("Gas fills the room. You wake in a jail cell, and your research notes have been confiscated.")
			p81Move(p, game.Location{X: 4128, Y: 4938, Z: 0})
			return
		}
		p.SetAttribute(wgsAttrTries, 3)
		p81Move(p, game.Location{X: 4188, Y: 4953, Z: 1})
		p.SendMessage("The weights balance and the eastern door unlocks. You can now teleport out.")
	case stage >= 100 && id == 53892: // entry ladder
		claim()
		p81Move(p, game.Location{X: 2519, Y: 3248, Z: 0})
	case stage >= 400 && id == 53349: // carved tile
		claim()
		p.SendMessage("The green carved tile bears the symbol of an orb.")
	case stage >= 400 && id == 53350: // trapdoor
		claim()
		if wgsVal(p, wgsAttrOrbOpen) == 0 {
			p.SendMessage("The trapdoor is sealed. Charge an orb on the carved tile.")
			return
		}
		w.advance(p, 490)
		p81Move(p, game.Location{X: 4105, Y: 4675, Z: 1})
		w.spawn(p, wgsJailSilif, game.Location{X: 4135, Y: 4790, Z: 2})
	case stage >= 490 && id == 53443: // Silif cell
		claim()
		if !wgsHeld(p, wgsCellKey) && stage < 520 {
			p.SendMessage("The cell is locked. Find its key in the inner base.")
			return
		}
		w.advance(p, 520)
	case stage >= 490 && (id == 53361 || id == 53362):
		claim()
		for _, item := range wgsEliteArmour {
			wgsGive(p, item)
		}
	case stage >= 490 && (id == 53372 || id == 53374):
		claim()
		for _, item := range wgsSquallRobes {
			wgsGive(p, item)
		}
	case stage >= 490 && id == 53359:
		claim()
		wgsGive(p, wgsStrangeOrb)
	case stage >= 490 && id == 53363:
		claim()
		wgsGive(p, wgsCellKey)
	case stage >= 490 && id == 53367:
		claim()
		wgsGive(p, 379)
		wgsGive(p, 2430)
	case stage >= 560 && id == 53370: // ladder to Surok
		claim()
		if stage < 590 {
			w.advance(p, 590)
			w.spawn(p, wgsSquallNPC, game.Location{X: 4145, Y: 4850, Z: 1})
			w.spawn(p, wgsSurok, game.Location{X: 4145, Y: 4852, Z: 1})
		}
		p81Move(p, game.Location{X: 4142, Y: 4854, Z: 1})
	case stage >= 620 && stage < 630 && id == 53281: // alliance cell swap
		claim()
		if !wgsDressed(p, wgsSquallRobes) {
			p.SendMessage("Put on the Dark Squall robes before exchanging places with Surok.")
			return
		}
		w.advance(p, 630)
		p81Move(p, game.Location{X: 4136, Y: 4849, Z: 2})
	case stage >= 700 && (id == 54084 || id == 53693): // stone cube
		claim()
		w.advance(p, 760)
		w.play(p, wgsMovario, "the-chasm-of-tears-inspecting-the-stone-cube")
	case stage >= 760 && id == 53694: // temple door
		claim()
		w.advance(p, 800)
		p.SendMessage("The huge door opens.")
		w.spawn(p, wgsBalance, game.Location{X: 4135, Y: 4383, Z: 0})
		w.advance(p, 805)
	case stage >= 820 && id == 53823: // Stone of Jas
		claim()
		w.advance(p, 850)
		for id := range wgsDemons {
			w.spawn(p, id, game.Location{X: 4135, Y: 4385, Z: 0})
		}
		p.SendMessage("You touch the Stone of Jas. Tormented demons appear!")
	}
}

func (w *whileGuthixSleeps) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	stage := w.stage(p)
	switch {
	case stage >= 100 && event.ItemID == wgsRubyKey && event.ObjectID == 53939:
		event.Handled = true
		p.SetAttribute(wgsAttrBookcase, 1)
		p.SendMessage("The bookcase moves aside to reveal stairs.")
	case stage >= 100 && event.ItemID == wgsRubyKey && event.ObjectID >= 53950 && event.ObjectID <= 53953:
		event.Handled = true
		if wgsVal(p, wgsAttrBed) != 0 && wgsVal(p, wgsAttrBed) < 2 {
			p.SetAttribute(wgsAttrBed, 2)
		}
	case stage >= 100 && event.ObjectID >= 53928 && event.ObjectID <= 53933:
		for i, wid := range wgsWeights {
			if event.ItemID == wid {
				event.Handled = true
				p81Delete(p, wid, 1)
				p.SetAttribute(wgsAttrWeights, wgsVal(p, wgsAttrWeights)+wgsKilos[i])
				p.SendMessage("You add the weight to the statue.")
			}
		}
	case stage >= 400 && event.ObjectID == 53349 && event.ItemID == 567:
		// Charge-orb spell seam absent (see header).
		event.Handled = true
		if wgsVal(p, wgsAttrOrbOpen) != 0 {
			p.SendMessage("The trapdoor is already revealed.")
			return
		}
		if p.Skills().CurrentLevel(game.SkillMagic) < 56 {
			p.SendMessage("You need the standard spellbook and the Magic level for this spell.")
			return
		}
		p81Delete(p, 567, 1)
		p.SetAttribute(wgsAttrOrbOpen, 1)
		w.play(p, wgsAkrisae, "the-dark-squall-opening-the-trapdoor-to-the-black-knight-catacombs")
	case event.ItemID == wgsEnriched && stage >= 250 && stage < 280:
		event.Handled = true
		p81Delete(p, wgsEnriched, 1)
		w.advance(p, 280)
		p.SendMessage("You plant the enriched snapdragon seed.")
	case event.ItemID == wgsSynapse:
		event.Handled = true
		if !wgsHeld(p, 2351) {
			p.SendMessage("You need an iron bar to do that.")
			return
		}
		p81Delete(p, wgsSynapse, 1)
		p81Delete(p, 2351, 1)
		wgsGive(p, 29589) // Emberlight
		p.SendMessage("You forge the tormented synapse into Emberlight.")
	}
}

func (w *whileGuthixSleeps) handleLadders(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request.Player == nil {
		return
	}
	p := request.Player
	if request.ObjectID == 53347 {
		request.Handled = true
		p81Move(p, game.Location{X: 2914, Y: 3450, Z: 1})
	}
	if request.ObjectID == 53348 {
		request.Handled = true
		p81Move(p, game.Location{X: 2914, Y: 3450, Z: 0})
	}
}

func (w *whileGuthixSleeps) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	switch {
	case stage >= 900:
		return []string{"I helped the alliance discover Lucien's plan.", "The Ancient Guthixian Temple is now accessible."}
	case stage >= 880:
		return []string{"Return to the alliance after defeating Lucien's tormented demons."}
	case stage >= 700:
		return []string{"Find Movario in the Chasm of Tears and explore the Ancient Guthixian Temple."}
	case stage >= 500:
		return []string{"Infiltrate the Black Knight Catacombs and investigate the Dark Squall."}
	case stage >= 300:
		return []string{"Work with the alliance at the White Knights' Castle to find Lucien."}
	case stage >= 200:
		return []string{"Show both volumes to Thaerisk and find Idria at McGrubor's Wood."}
	case stage >= 100:
		return []string{
			"Explore Movario's base and recover both volumes of his research notes.",
			"Follow the lit floor wires, disable the staircase and chest traps, and balance the pressure gauge.",
		}
	case stage >= 40:
		return []string{
			"Obtain Movario's dirty shirt from the Khazard Launderer.",
			"Ask the Feldip Hills hunting expert about catching and training a broav.",
			"Use the shirt on your trained broav in the ruined battlefield building.",
		}
	case stage >= 30:
		return []string{"Speak to Thaerisk about Movario and investigate the Fight Arena."}
	case stage > 0:
		return []string{"Speak to Thaerisk upstairs and defend him from Lucien's assassins."}
	}
	return []string{
		"Speak to Ivy Sophista in Taverley, in the crystal chest house.",
		"I need 180 Quest Points, 72 Thieving, 67 Magic, 66 Agility, 65 Farming and Herblore, and 62 Hunter.",
	}
}

func registerWhileGuthixSleeps(rt *runtime, api *plugins.Api) *whileGuthixSleeps {
	w := &whileGuthixSleeps{
		rt: rt, api: api,
		spawned: map[*game.Player][]*game.NPC{},
		demons:  map[*game.Player]map[int]bool{},
	}
	for _, key := range []string{
		wgsAttrAssassins, wgsAttrShirt, wgsAttrBroav, wgsAttrTrail, wgsAttrNotes,
		wgsAttrWires, wgsAttrStairs, wgsAttrBookcase, wgsAttrBed, wgsAttrPainting,
		wgsAttrGauge, wgsAttrWeights, wgsAttrTries, wgsAttrRune, wgsAttrMerc,
		wgsAttrRecruits, wgsAttrOrbOpen, wgsAttrSilifFood, wgsAttrSilifPot,
		wgsAttrArmour, wgsAttrBlocks, wgsAttrDuradel, wgsAttrDurRead,
	} {
		api.PersistAttribute(key, 0)
	}
	w.quest = rt.registerQuest(api, QuestDef{
		Key: "while_guthix_sleeps", Name: wgsPage,
		VarpID: wgsVarp, HasVarp: true,
		VarbitID: wgsVarbit, HasVarbit: true,
		StartedValue: intPtr(1), CompletionValue: intPtr(900),
		QuestPoints: 5,
		XPRewards: []XPReward{
			{SkillID: game.SkillThieving, Amount: 80000, Label: "Thieving"},
			{SkillID: game.SkillFarming, Amount: 75000, Label: "Farming"},
			{SkillID: game.SkillHerblore, Amount: 75000, Label: "Herblore"},
			{SkillID: game.SkillHunter, Amount: 50000, Label: "Hunter"},
		},
		OtherRewards: []string{"Access to the Ancient Guthixian Temple"},
		BuildJournal: w.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillThieving, 80000)
			p.Skills().AddExperiences(game.SkillFarming, 75000)
			p.Skills().AddExperiences(game.SkillHerblore, 75000)
			p.Skills().AddExperiences(game.SkillHunter, 50000)
		},
	})
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": w.handleNpcInteraction, "Plant-orb": w.handleNpcInteraction,
	})
	api.OnNpcDeath(w.handleNpcDeath)
	api.OnNpcDialogueCondition(w.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", w.handleHook)
	api.OnCustomEvent("npc-dialogue:line", w.handleLine)
	api.OnCustomEvent("npc-dialogue:action", w.handleAction)
	api.OnObjectInteraction(w.handleObjectInteraction)
	api.OnItemOnNpc(w.handleItemOnNpc, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemOnItem(w.handleItemOnItem, nil)
	api.OnItemOnObject(w.handleItemOnObject, &plugins.ItemUseFilter{Noted: boolPtr(false)})
	api.OnItemAction(w.handleItemAction)
	api.OnCustomEvent("ladders:climb", w.handleLadders)
	api.OnCustomEvent("wgs:enter-movario", func(payload any) {
		if event, ok := payload.(map[string]any); ok {
			if p, ok := event["player"].(*game.Player); ok {
				w.advance(p, 100)
				p81Move(p, game.Location{X: 4147, Y: 4954, Z: 0})
			}
		}
	})
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		if sender := p81SenderOf(event.Player); sender != nil {
			sender.SendVarbit(10840, wgsVal(event.Player, wgsAttrTrail))
		}
	})
	api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
		w.mu.Lock()
		npcs := w.spawned[event.Player]
		delete(w.spawned, event.Player)
		delete(w.demons, event.Player)
		w.mu.Unlock()
		for _, npc := range npcs {
			api.RemoveNpc(npc)
		}
	})
	return w
}
