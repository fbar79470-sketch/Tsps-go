package quests

import (
	"sort"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/agility"
	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Ghosts Ahoy (members), ported from
// GhostsAhoy.Quest.js (1,352 lines) with its sub-units
// inlined: ghostsahoy/State (156), Runedraw (242),
// Shipwreck (540), Voyage (127) and Tomb (143).
//
// The words are the "Ghosts Ahoy" transcript's; this
// picks the variant, answers its conditions, shows its
// boxes as live does (item boxes and message boxes, not
// chat lines) and moves the quest on the page live
// does. Capture-aligned (rev 242 run
// 20261112T092603-5ab63b4).
//
// Stages are varbit 217 (ahoy_questvar) of varp 408:
// 1 asked Velorina, 2 Necrovarus refused, 3 sent to the
// Old crone, 4 the crone drank her tea, 5 the crone has
// the three materials, 6 amulet enchanted, 7 Necrovarus
// commanded, 8 complete. The subquests are the other
// varbits of varp 408 (205 windspeed, 206-208 given
// manual/robes/book, 209 signatures, 211 nettle tea,
// 212 bow, 213 temple door, 214 toy boat, 215 lobster),
// each saved as a ghosts-ahoy:* attribute and replayed
// at login; pre-varbit saves migrate once at login.
//
// Rewards: 2 Quest Points, 2,400 Prayer XP, the
// Ectophial and free Port Phasmatys entry. The
// Ectophial/Ectofuntus and the Port Phasmatys barriers
// are other plugins, already ported.
//
// Go adaptations, named:
// - The crone hand-in lines carry a handIn tag upstream;
//   DialogueStep has no such field, so a synthetic action
//   step (ghosts-ahoy:handin:<item>) is inserted before
//   each tagged line and takes the item as the line
//   shows.
// - Runedraw and the wind overlay resolve their
//   interface/component ids through the runtime gameval
//   seam (ahoy_runedraw, ahoy_windspeed); without it the
//   board/overlay cannot address their components and
//   fail closed visually (the game state still runs).
// - The rock jumps use the agility package's exported
//   ObstacleRunner; its hit step is not exported, so the
//   fall damage is a run step queueing the same
//   HitDamage the runner's hit step queues.
// - The tomb disciple is found among the player's local
//   NPCs (no world NPC list reaches this package).
// - Flag colours persist as []any of ints (the save
//   shape), read back tolerantly.

const (
	gahPage      = "Ghosts Ahoy"
	gahVarp      = 408
	gahQuestVar  = 217
	gahStartHook = "quest:ghosts-ahoy:start"

	gahStageStarted   = 1
	gahStagePleaded   = 2
	gahStageOldCrone  = 3
	gahStageCroneHelp = 4
	gahStageRitual    = 5
	gahStageEnchanted = 6
	gahStageCommanded = 7
	gahStageComplete  = 8

	gahVelorinaNPC   = 2985
	gahNecrovarusNPC = 2986
	gahGravingasNPC  = 2987
	gahDiscipleNPC   = 2988
	gahAkHaranuNPC   = 2989
	gahLobsterNPC    = 2994
	gahRobinNPC      = 2995
	gahOldCroneNPC   = 2996
	gahOldManNPC     = 2997
	gahVillagerNPC   = 2998
	gahInnkeeperNPC  = 3001
	gahCaptainNPC    = 3005

	gahAmulet          = 552
	gahEnchantedAmulet = 4250
	gahRobes           = 4247
	gahBook            = 4248
	gahManual          = 4249
	gahEctophial       = 4251
	gahEmptyEctophial  = 4252
	gahModelShip       = 4253
	gahRepairedShip    = 4254
	gahBoneKey         = 4272
	gahChestKey        = 4273
	gahMapScrap        = 4274
	gahMapScrap2       = 4275
	gahMapScrap3       = 4276
	gahTreasureMap     = 4277
	gahEctoToken       = 4278
	gahPetitionForm    = 4283
	gahBedsheet        = 4284
	gahGreenBedsheet   = 4285
	gahBucketOfSlime   = 4286
	gahAshes           = 592
	gahOakLongbow      = 845
	gahSignedBow       = 4236
	gahSilk            = 950
	gahNeedle          = 1733
	gahThread          = 1734
	gahKnife           = 946
	gahSpade           = 952
	gahCoins           = 995
	gahNettles         = 4241
	gahBowl            = 1923
	gahBowlOfWater     = 1921
	gahNettleWater     = 4237
	gahBowlTea         = 4239
	gahBowlTeaMilky    = 4240
	gahCupTea          = 4242
	gahCupTeaMilky     = 4243
	gahSpecialCup      = 4244
	gahSpecialCupTea   = 4245
	gahSpecialMilky    = 4246
	gahBucket          = 1925
	gahBucketOfMilk    = 1927
	gahBucketOfWater   = 1929

	gahChestClosed       = 16118
	gahChestOpen         = 16119
	gahLockedChest       = 16116
	gahLockedChestActive = 16117
	gahCoffin            = 16644
	gahCoffinOpen        = 16645
	gahTombDoor          = 5244
	gahMast              = 16640
	gahRock              = 16115
	gahGangplankA        = 16651
	gahGangplankB        = 16652

	gahRunedrawFee     = 25
	gahRunedrawLast    = "ghosts-ahoy:runedraw-last"
	gahRunedrawPaid    = "ghosts-ahoy:runedraw-paid"
	gahRunedrawWins    = "ghosts-ahoy:runedraw-wins"
	gahVillagerBribe   = "ghosts-ahoy:villager-bribe"
	gahToyFlagAttr     = "ghosts-ahoy:toy-flag"
	gahMastFlagAttr    = "ghosts-ahoy:mast-flag"
	gahToldCroneAttr   = "ghosts-ahoy:told-crone"
	gahSignaturesForm  = 1
	gahSignaturesFull  = 11
	gahSignaturesBurnt = 31
)

// Sub-state varbits of varp 408 and their attributes.
const (
	gahVarWindspeed   = 205
	gahVarGivenManual = 206
	gahVarGivenRobes  = 207
	gahVarGivenBook   = 208
	gahVarSignatures  = 209
	gahVarNettleTea   = 211
	gahVarBow         = 212
	gahVarTempleDoor  = 213
	gahVarToyBoat     = 214
	gahVarLobster     = 215
)

var gahStateAttrs = map[int]string{
	gahVarGivenManual: "ghosts-ahoy:given-manual",
	gahVarGivenRobes:  "ghosts-ahoy:given-robes",
	gahVarGivenBook:   "ghosts-ahoy:given-book",
	gahVarSignatures:  "ghosts-ahoy:signatures",
	gahVarNettleTea:   "ghosts-ahoy:nettle-tea",
	gahVarBow:         "ghosts-ahoy:bow",
	gahVarTempleDoor:  "ghosts-ahoy:temple-door",
	gahVarToyBoat:     "ghosts-ahoy:toy-boat",
	gahVarLobster:     "ghosts-ahoy:lobster",
}

var gahLegacyKeys = []string{
	"quest.ghosts_ahoy.bow", "quest.ghosts_ahoy.toy",
	"quest.ghosts_ahoy.signatures", "quest.ghosts_ahoy.petition_burned",
	"quest.ghosts_ahoy.given_book", "quest.ghosts_ahoy.given_manual",
	"quest.ghosts_ahoy.given_robes", "quest.ghosts_ahoy.tomb_unlocked",
	"quest.ghosts_ahoy.lobster_killed", "quest.ghosts_ahoy.told_crone",
	"quest.ghosts_ahoy.toy_top", "quest.ghosts_ahoy.toy_skull",
	"quest.ghosts_ahoy.toy_bottom", "quest.ghosts_ahoy.mast_top",
	"quest.ghosts_ahoy.mast_skull", "quest.ghosts_ahoy.mast_bottom",
}

var gahQuestNPCs = map[int]bool{
	gahVelorinaNPC: true, gahNecrovarusNPC: true, gahGravingasNPC: true,
	gahAkHaranuNPC: true, gahRobinNPC: true, gahOldCroneNPC: true,
	gahOldManNPC: true, gahVillagerNPC: true, gahInnkeeperNPC: true,
	gahCaptainNPC: true,
}

type gahSender interface {
	p81Sender
	SendInterfaceDisplayState(uid int, hide bool)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int,
		options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
}

func gahSenderOf(p *game.Player) gahSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(gahSender)
	return sender
}

type ghostsAhoy struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	asked    map[*game.Player]map[*game.NPC]bool
	games    map[*game.Player]*gahRunedraw
	lobsters map[*game.Player]*game.NPC
	windy    map[*game.Player]*gahWind
	sailing  map[*game.Player]game.Location
}

func (g *ghostsAhoy) stage(p *game.Player) int { return g.quest.GetStage(p) }

func (g *ghostsAhoy) setStageAtLeast(p *game.Player, value int) {
	if g.stage(p) < value {
		g.quest.SetStage(p, value)
	}
}

func gahHeld(p *game.Player, itemID int) bool { return p81Has(p, itemID, 1) }

func gahWearing(p *game.Player, slot, itemID int) bool {
	return p.Equipment() != nil && p.Equipment().ItemAt(slot).ID() == itemID
}

func gahWearingAmulet(p *game.Player) bool {
	return gahWearing(p, game.AmuletSlot, gahAmulet) ||
		gahWearing(p, game.AmuletSlot, gahEnchantedAmulet)
}

func gahCarryingAmulet(p *game.Player) bool {
	return gahHeld(p, gahAmulet) || gahHeld(p, gahEnchantedAmulet)
}

func gahHeadSlot(p *game.Player) int {
	if p.Equipment() == nil {
		return -1
	}
	return p.Equipment().ItemAt(game.HeadSlot).ID()
}

// ---- State ----

func (g *ghostsAhoy) stateGet(p *game.Player, varbit int) int {
	return p81Attr(p, gahStateAttrs[varbit])
}

func (g *ghostsAhoy) stateSet(p *game.Player, varbit, value int) {
	p.SetAttribute(gahStateAttrs[varbit], value)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(varbit, value)
	}
}

func (g *ghostsAhoy) stateReplay(p *game.Player) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	varbits := make([]int, 0, len(gahStateAttrs))
	for varbit := range gahStateAttrs {
		varbits = append(varbits, varbit)
	}
	sort.Ints(varbits)
	for _, varbit := range varbits {
		sender.SendVarbit(varbit, g.stateGet(p, varbit))
	}
}

func gahFlag(p *game.Player, attribute string) ([3]int, bool) {
	var parts [3]int
	switch value := p.GetAttribute(attribute).(type) {
	case []any:
		if len(value) != 3 {
			return parts, false
		}
		for i, part := range value {
			parts[i] = attrInt(part)
		}
		return parts, true
	case []int:
		if len(value) != 3 {
			return parts, false
		}
		copy(parts[:], value)
		return parts, true
	}
	return parts, false
}

func gahSetFlag(p *game.Player, attribute string, parts [3]int) {
	p.SetAttribute(attribute, []any{parts[0], parts[1], parts[2]})
}

// migrateLegacy converts a pre-varbit save once at login.
func (g *ghostsAhoy) migrateLegacy(p *game.Player, heldPetition bool) {
	present := false
	for _, key := range gahLegacyKeys {
		if p.GetAttribute(key) != nil {
			present = true
		}
	}
	if !present {
		return
	}
	number := func(key string) int { return attrInt(p.GetAttribute(key)) }
	carry := func(varbit, value int) {
		if value > g.stateGet(p, varbit) {
			p.SetAttribute(gahStateAttrs[varbit], value)
		}
	}
	carry(gahVarBow, min(8, number("quest.ghosts_ahoy.bow")))
	carry(gahVarToyBoat, min(3, number("quest.ghosts_ahoy.toy")))
	if number("quest.ghosts_ahoy.given_book") == 1 {
		carry(gahVarGivenBook, 1)
	}
	if number("quest.ghosts_ahoy.given_manual") == 1 {
		carry(gahVarGivenManual, 1)
	}
	if number("quest.ghosts_ahoy.given_robes") == 1 {
		carry(gahVarGivenRobes, 1)
	}
	if number("quest.ghosts_ahoy.tomb_unlocked") == 1 {
		carry(gahVarTempleDoor, 1)
	}
	if number("quest.ghosts_ahoy.lobster_killed") == 1 {
		carry(gahVarLobster, 1)
	}
	signatures := min(10, number("quest.ghosts_ahoy.signatures"))
	if number("quest.ghosts_ahoy.petition_burned") == 1 {
		carry(gahVarSignatures, gahSignaturesBurnt)
	} else if signatures > 0 || heldPetition {
		carry(gahVarSignatures, gahSignaturesForm+signatures)
	}
	if number("quest.ghosts_ahoy.told_crone") == 1 {
		p.SetAttribute(gahToldCroneAttr, 1)
	}
	toy := [3]int{
		number("quest.ghosts_ahoy.toy_top"),
		number("quest.ghosts_ahoy.toy_bottom"),
		number("quest.ghosts_ahoy.toy_skull"),
	}
	if toy[0] != 0 || toy[1] != 0 || toy[2] != 0 {
		if _, ok := gahFlag(p, gahToyFlagAttr); !ok {
			gahSetFlag(p, gahToyFlagAttr, toy)
		}
	}
	mast := [3]int{
		number("quest.ghosts_ahoy.mast_top"),
		number("quest.ghosts_ahoy.mast_bottom"),
		number("quest.ghosts_ahoy.mast_skull"),
	}
	if mast[0] != 0 && mast[1] != 0 && mast[2] != 0 {
		if _, ok := gahFlag(p, gahMastFlagAttr); !ok {
			gahSetFlag(p, gahMastFlagAttr, mast)
		}
	}
	for _, key := range gahLegacyKeys {
		p.SetAttribute(key, nil)
	}
}

// ---- boxes outside a conversation ----

func (g *ghostsAhoy) openBox(p *game.Player, dialogue game.Dialogue, after func()) {
	chain := game.NewDialogueChainBuilder().Add(dialogue)
	if after != nil {
		chain.Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
			if sender := p81SenderOf(p); sender != nil {
				sender.SendInterfaceRemoval()
			}
			after()
		})))
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(chain)
	}
}

func (g *ghostsAhoy) boxItem(p *game.Player, itemID int, text string, after func()) {
	g.openBox(p, game.NewItemStatementDialogue(0, itemID, text), after)
}

func (g *ghostsAhoy) boxStatement(p *game.Player, text string, after func()) {
	g.openBox(p, game.NewStatementDialogue(0, text), after)
}

func gahSpam(p *game.Player, text string) {
	if sender := p81SenderOf(p); sender != nil {
		sender.SendTypedGameMessage(protocol.ChatTypeSpam, text, "")
		return
	}
	p.SendMessage(text)
}

func gahSound(p *game.Player, soundID int) {
	game.SendSoundEffect(p, soundID, 1, 0, 0)
}

// ---- journal ----

func (g *ghostsAhoy) buildJournal(p *game.Player, q *Quest, stage int, row *Row) []string {
	if stage <= 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Velorina</col> in",
			"<col=800000>Port Phasmatys</col>, east of Varrock through the Haunted Woods.",
			"",
			"I must have completed <col=800000>Priest in Peril</col> and",
			"<col=800000>The Restless Ghost</col>.",
			"I need at least level 25 Agility and level 20 Cooking.",
			"I must also be able to defeat a level 32 monster.",
		}
	}
	lines := []string{
		"<str>Velorina told me the sad history of the ghosts of Port Phasmatys.</str>",
		"<str>She asked me to plead with Necrovarus to let any ghost who wishes pass over.</str>",
		"",
	}
	if stage == gahStageStarted {
		lines = append(lines, "I should speak to <col=800000>Necrovarus</col> in the Temple of Phasmatys.")
	}
	if stage >= gahStagePleaded {
		lines = append(lines, "<str>I pleaded with Necrovarus, to no avail.</str>")
	}
	if stage == gahStagePleaded {
		lines = append(lines, "", "I should tell <col=800000>Velorina</col> that Necrovarus will not listen.")
	}
	if stage >= gahStageOldCrone {
		lines = append(lines, "<str>Velorina spoke of an old woman who fled Port Phasmatys before its fall.</str>")
	}
	if stage == gahStageOldCrone {
		lines = append(lines, "", "I should find the <col=800000>old crone</col> in her shack.")
		if g.stateGet(p, gahVarNettleTea) >= 1 {
			lines = append(lines, "She would like a cup of <col=800000>nettle tea</col>, with milk, in her special cup.")
		}
	}
	if stage >= gahStageCroneHelp {
		lines = append(lines, "<str>The old crone will enchant my ghostspeak amulet.</str>")
	}
	if stage == gahStageCroneHelp {
		mark := func(varbit, itemID int, label string) string {
			if g.stateGet(p, varbit) == 1 || gahHeld(p, itemID) {
				return "<str>" + label + "</str>"
			}
			return label
		}
		lines = append(lines, "",
			"I need to bring the <col=800000>old crone</col>:",
			mark(gahVarGivenBook, gahBook, "The Book of Haricanto"),
			mark(gahVarGivenRobes, gahRobes, "The Robes of Necrovarus"),
			mark(gahVarGivenManual, gahManual, "Something to translate the Book of Haricanto"),
		)
		switch toy := g.stateGet(p, gahVarToyBoat); {
		case toy >= 2:
			lines = append(lines, "", "<str>I gave the old crone's toy boat to her son on the shipwreck.</str>")
		case toy == 1:
			lines = append(lines, "", "The <col=800000>old crone</col> gave me a <col=800000>toy boat</col> to pass on to her son. It is a model of the ship he sailed away on.")
		}
		switch bow := g.stateGet(p, gahVarBow); {
		case bow >= 8:
			lines = append(lines, "", "<str>Ak-Haranu traded me a translation manual for a signed oak longbow.</str>")
		case bow >= 1:
			lines = append(lines, "", "I agreed to bring <col=800000>Ak-Haranu</col> an oak longbow signed by <col=800000>Robin</col>, the Master Bowman staying at the Port Phasmatys inn.")
		}
		switch counter := g.stateGet(p, gahVarSignatures); {
		case counter == gahSignaturesBurnt:
			lines = append(lines, "", "<str>Necrovarus burned Gravingas's petition to ashes.</str>")
		case counter >= gahSignaturesForm:
			lines = append(lines, "", "<col=800000>Gravingas</col> asked me to collect 10 signatures for his petition. I have "+
				itoa(counter-gahSignaturesForm)+" so far.")
		}
	}
	if stage >= gahStageRitual {
		lines = append(lines, "<str>I brought the old crone the book, robes and translation manual.</str>")
	}
	if stage >= gahStageEnchanted {
		lines = append(lines, "<str>The old crone enchanted my ghostspeak amulet.</str>")
	}
	if stage == gahStageEnchanted {
		lines = append(lines, "", "I need to use the <col=800000>enchanted amulet</col> to command <col=800000>Necrovarus</col> in the Temple.")
	}
	if stage >= gahStageCommanded {
		lines = append(lines, "<str>I commanded Necrovarus to let the ghosts pass on.</str>")
	}
	if stage == gahStageCommanded {
		lines = append(lines, "", "I should tell <col=800000>Velorina</col> the news.")
	}
	if stage >= gahStageComplete {
		lines = append(lines, "",
			"<str>Velorina gave me the Ectophial as thanks, and the ghosts of Port Phasmatys are free.</str>",
			"", "<col=ff0000>QUEST COMPLETE!</col>")
	}
	return lines
}

// ---- variant selection ----

func (g *ghostsAhoy) materialsHeld(p *game.Player) bool {
	return gahHeld(p, gahRobes) || gahHeld(p, gahBook) || gahHeld(p, gahManual)
}

func (g *ghostsAhoy) allGiven(p *game.Player) bool {
	return g.stateGet(p, gahVarGivenRobes) == 1 &&
		g.stateGet(p, gahVarGivenBook) == 1 &&
		g.stateGet(p, gahVarGivenManual) == 1
}

func (g *ghostsAhoy) signatures(p *game.Player) int {
	return g.stateGet(p, gahVarSignatures)
}

func (g *ghostsAhoy) petitionInPlay(p *game.Player) bool {
	return g.signatures(p) != gahSignaturesBurnt &&
		g.signatures(p) >= gahSignaturesForm
}

func (g *ghostsAhoy) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	p := ctx.Player
	now := g.stage(p)
	variant := ""
	switch ctx.NpcID {
	case gahVelorinaNPC:
		switch {
		case now <= 0:
			variant = "starting-off-talking-to-velorina"
		case now == gahStageStarted:
			variant = "starting-off-talking-to-velorina-again"
		case now == gahStagePleaded:
			variant = "returning-to-velorina-after-talking-to-necrovarus"
		case now == gahStageOldCrone:
			variant = "returning-to-velorina-after-talking-to-necrovarus-talking-to-velorina-again"
		case now <= gahStageRitual:
			variant = "talking-to-velorina-after-talking-to-the-old-crone"
		case now == gahStageEnchanted:
			variant = "talking-to-velorina"
		case now == gahStageCommanded:
			variant = "talking-to-velorina-2"
		default:
			variant = "post-quest-dialogue-velorina"
		}
	case gahNecrovarusNPC:
		switch {
		case now <= 0:
			return nil
		case now == gahStageStarted:
			variant = "talking-to-necrovarus"
		case now <= gahStageOldCrone:
			variant = "talking-to-necrovarus-talking-to-necrovarus-again"
		case now <= gahStageRitual:
			if gahHeld(p, gahPetitionForm) && g.petitionInPlay(p) {
				variant = "robes-of-necrovarus-talking-to-necrovarus-whilst-collecting-signatures"
			} else {
				variant = "robes-of-necrovarus-talking-to-necrovarus-whilst-collecting-signatures-subsequent-dialogue-with-necrovarus"
			}
		case now == gahStageEnchanted:
			variant = "commanding-necrovarus-to-stand-down"
		default:
			variant = "commanding-necrovarus-to-stand-down-talking-to-necrovarus-after-freeing-port-phasmatys"
		}
	case gahGravingasNPC:
		switch {
		case now >= gahStageComplete:
			variant = "post-quest-dialogue-gravingas"
		case now < gahStageCroneHelp:
			variant = "robes-of-necrovarus-talking-to-gravingas"
		case g.signatures(p) >= gahSignaturesForm:
			variant = "robes-of-necrovarus-talking-to-gravingas-talking-to-gravingas-again"
		default:
			variant = "robes-of-necrovarus-talking-to-gravingas"
		}
	case gahAkHaranuNPC:
		bow := g.stateGet(p, gahVarBow)
		switch {
		case bow >= 8:
			variant = "something-to-translate-the-book-of-haricanto-talking-to-ak-haranu-after-getting-the-bow-signed-subsequent-dialogue-with-ak-haranu"
		case bow == 7 && gahHeld(p, gahSignedBow):
			variant = "something-to-translate-the-book-of-haricanto-talking-to-ak-haranu-after-getting-the-bow-signed"
		case bow >= 1:
			variant = "something-to-translate-the-book-of-haricanto-talking-to-ak-haranu-subsequent-dialogue-with-ak-haranu"
		default:
			variant = "something-to-translate-the-book-of-haricanto-talking-to-ak-haranu"
		}
	case gahRobinNPC:
		bow := g.stateGet(p, gahVarBow)
		switch {
		case bow >= 7:
			variant = "something-to-translate-the-book-of-haricanto-talking-to-robin-talking-to-robin-after-getting-the-bow-signed"
		case bow == 0 && gahHeld(p, gahBedsheet):
			variant = "robes-of-necrovarus-talking-to-the-ghost-innkeeper-talking-to-robin-with-the-innkeeper-s-task"
		default:
			variant = "something-to-translate-the-book-of-haricanto-talking-to-robin"
		}
	case gahOldManNPC:
		toy := g.stateGet(p, gahVarToyBoat)
		switch {
		case toy >= 3 || (toy == 2 && gahHeld(p, gahChestKey)):
			variant = "book-of-haricanto-at-the-shipwrecked-boat-talking-to-the-old-man-again"
		case toy == 2:
			variant = "book-of-haricanto-at-the-shipwrecked-boat-talking-to-the-old-man-after-losing-the-key"
		case toy == 1 && !gahHeld(p, gahModelShip) && !gahHeld(p, gahRepairedShip):
			variant = "book-of-haricanto-at-the-shipwrecked-boat-talking-to-the-old-man-again"
		default:
			variant = "book-of-haricanto-at-the-shipwrecked-boat-talking-to-the-old-man"
		}
	case gahOldCroneNPC:
		// Talk-to plays her composed talk; this is the
		// section it starts from.
		switch {
		case now < gahStageOldCrone:
			return nil
		case now == gahStageOldCrone:
			variant = "talking-to-the-old-crone"
		case now <= gahStageRitual:
			if g.materialsHeld(p) || now == gahStageRitual {
				variant = "talking-to-the-old-crone-with-the-materials"
			} else {
				variant = "talking-to-the-old-crone-talking-to-the-old-crone-again"
			}
		case now <= gahStageCommanded:
			variant = "talking-to-the-old-crone-with-the-materials-talking-to-the-old-crone-again"
		default:
			variant = "post-quest-dialogue-old-crone"
		}
	case gahInnkeeperNPC:
		variant = "robes-of-necrovarus-talking-to-the-ghost-innkeeper"
	case gahCaptainNPC:
		variant = "book-of-haricanto-travelling-to-dragontooth-island-talking-to-the-ghost-captain"
	case gahVillagerNPC:
		if now >= gahStageCroneHelp && g.petitionInPlay(p) && gahHeld(p, gahPetitionForm) {
			variant = "robes-of-necrovarus-talking-to-the-ghost-villagers"
		} else {
			return nil
		}
	default:
		return nil
	}
	return p81Variant(gahPage, variant)
}

// ---- conditions ----

func (g *ghostsAhoy) bribe(p *game.Player) int {
	if amount := p81Attr(p, gahVillagerBribe); amount != 0 {
		return amount
	}
	return 3
}

func (g *ghostsAhoy) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if !gahQuestNPCs[event.NpcID] && event.NpcID != gahDiscipleNPC {
		return nil
	}
	p := event.Player
	teaPlain := gahHeld(p, gahBowlTea) || gahHeld(p, gahBowlTeaMilky) ||
		gahHeld(p, gahCupTea) || gahHeld(p, gahCupTeaMilky)
	teaSpecial := gahHeld(p, gahSpecialCupTea)
	teaSpecialMilky := gahHeld(p, gahSpecialMilky)
	signatures := g.signatures(p)
	switch event.StepID {
	case "LJQs8Z":
		return p81Answer(teaPlain && !teaSpecial && !teaSpecialMilky)
	case "m3zVcU":
		return p81Answer(!teaPlain && !teaSpecial && !teaSpecialMilky)
	case "izojwO":
		return p81Answer(teaSpecial && !teaSpecialMilky)
	case "pnTKEw":
		return p81Answer(teaSpecialMilky)
	case "WLPenj", "LZkUu_":
		return p81Answer(!gahWearingAmulet(p) && !gahCarryingAmulet(p))
	case "Oq41_U":
		return p81Answer(!gahWearingAmulet(p) && gahCarryingAmulet(p))
	case "hspLEg":
		return p81Answer(gahWearingAmulet(p))
	case "pz4L0V":
		return p81Answer(gahHeld(p, gahBook))
	case "FpgXvG":
		return p81Answer(gahHeld(p, gahManual))
	case "LvSGlR":
		return p81Answer(gahHeld(p, gahRobes))
	case "BUgbCE":
		return p81Answer(g.allGiven(p))
	case "qxt2p9":
		return p81Answer(gahWearingAmulet(p) || gahCarryingAmulet(p))
	case "1-nLMH":
		return p81Answer(gahWearing(p, game.AmuletSlot, gahEnchantedAmulet) ||
			gahHeld(p, gahEnchantedAmulet))
	case "aOB6qY":
		return p81Answer(!gahWearing(p, game.AmuletSlot, gahEnchantedAmulet) &&
			!gahHeld(p, gahEnchantedAmulet))
	case "Ns_r6y":
		return p81Answer(gahHeld(p, gahModelShip) && !gahHeld(p, gahRepairedShip))
	case "ZNVZ1X":
		return p81Answer(gahHeld(p, gahRepairedShip) && !g.toyMatchesMast(p))
	case "fMzkSt":
		return p81Answer(gahHeld(p, gahRepairedShip) && g.toyMatchesMast(p))
	case "wPTjUJ", "AZZDOx":
		return p81Answer(!gahHeld(p, gahOakLongbow))
	case "fBLsOc", "lyGghs":
		return p81Answer(gahHeld(p, gahOakLongbow))
	case "H92qZ0":
		return p81Answer(!gahHeld(p, gahManual) &&
			g.stateGet(p, gahVarGivenManual) != 1)
	case "1inJJ2":
		return p81Answer(gahHeld(p, gahManual) ||
			g.stateGet(p, gahVarGivenManual) == 1)
	case "4sGI8H":
		return p81Answer(!p81Has(p, gahCoins, gahRunedrawFee))
	case "4W6TSD":
		return p81Answer(p81Has(p, gahCoins, gahRunedrawFee))
	case "QFKJLK":
		return p81Answer(gahHeld(p, gahBedsheet))
	case "wBcIe9":
		return p81Answer(!gahHeld(p, gahBedsheet))
	case "FJVPOs":
		return p81Answer(!gahHeld(p, gahBedsheet) && !gahHeld(p, gahGreenBedsheet))
	case "syVS4F":
		return p81Answer(gahHeld(p, gahBedsheet) || gahHeld(p, gahGreenBedsheet))
	case "ezNdTY", "bMP4Y2":
		return p81Answer(p81FreeSlots(p) < 1)
	case "SjVP8K", "9RQHuZ":
		return p81Answer(p81FreeSlots(p) >= 1)
	case "aQB-v4":
		return p81Answer(g.petitionInPlay(p) && !gahHeld(p, gahPetitionForm))
	case "LkehEl":
		return p81Answer(signatures == gahSignaturesForm)
	case "nO4ryS":
		return p81Answer(signatures >= gahSignaturesForm+1 &&
			signatures <= gahSignaturesForm+3)
	case "W_Hm-B":
		return p81Answer(signatures >= gahSignaturesForm+4 &&
			signatures <= gahSignaturesForm+6)
	case "kT-hiM":
		return p81Answer(signatures >= gahSignaturesForm+7 &&
			signatures <= gahSignaturesForm+8)
	case "TGmN9X":
		return p81Answer(signatures == gahSignaturesForm+9)
	case "Kpy_64":
		return p81Answer(signatures >= gahSignaturesFull &&
			signatures != gahSignaturesBurnt)
	case "ciiO1S":
		return p81Answer(gahHeld(p, gahPetitionForm) &&
			signatures < gahSignaturesFull)
	case "6RNM4P":
		return p81Answer(gahHeld(p, gahPetitionForm) &&
			signatures >= gahSignaturesFull)
	case "kwHrsW":
		return p81Answer(!gahHeld(p, gahBoneKey))
	case "RewmFS":
		return p81Answer(gahHeld(p, gahBoneKey))
	case "-UccxJ":
		return p81Answer(!gahWearing(p, game.AmuletSlot, gahEnchantedAmulet))
	case "VguG1C":
		return p81Answer(gahWearing(p, game.AmuletSlot, gahEnchantedAmulet))
	}
	value := strings.ToLower(event.Text)
	if strings.Contains(value, "ghostspeak") {
		if strings.Contains(value, "not wearing") ||
			strings.Contains(value, "does not have") ||
			strings.Contains(value, "doesn't have") ||
			strings.Contains(value, "without") {
			return p81Answer(!gahWearingAmulet(p))
		}
		if strings.Contains(value, "enchanted") {
			return p81Answer(gahWearing(p, game.AmuletSlot, gahEnchantedAmulet))
		}
		return p81Answer(gahWearingAmulet(p))
	}
	if event.NpcID == gahVillagerNPC {
		head := gahHeadSlot(p)
		switch {
		case strings.Contains(value, "not wearing a slimy bedsheet"):
			return p81Answer(head != gahGreenBedsheet && head != gahBedsheet)
		case strings.Contains(value, "wearing a bedsheet but not slime"):
			return p81Answer(head == gahBedsheet)
		case strings.Contains(value, "wearing a slime covered bedsheet"):
			return p81Answer(head == gahGreenBedsheet)
		case strings.Contains(value, "not have enough ecto-tokens"):
			return p81Answer(!p81Has(p, gahEctoToken, g.bribe(p)))
		case strings.Contains(value, "has at least"):
			return p81Answer(p81Has(p, gahEctoToken, g.bribe(p)))
		}
	}
	if event.NpcID == gahCaptainNPC {
		if strings.Contains(value, "500 ectotokens") {
			if strings.Contains(value, "does not have") {
				return p81Answer(!p81Has(p, gahEctoToken, 500))
			}
			return p81Answer(p81Has(p, gahEctoToken, 500))
		}
		if strings.Contains(value, "at least 25 ectotokens") {
			return p81Answer(g.canAffordVoyage(p))
		}
	}
	return nil
}

// ---- starting ----

func (g *ghostsAhoy) handleStartHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	if event.NPCID != gahVelorinaNPC || event.Hook != gahStartHook || g.stage(p) > 0 {
		return
	}
	missing := false
	for _, required := range []struct{ key, name string }{
		{"priest_in_peril", "Priest in Peril"},
		{"the_restless_ghost", "The Restless Ghost"},
	} {
		if !k132aQuestComplete(g.rt, p, required.key) {
			p.SendMessage("You must complete " + required.name + " to start this quest.")
			missing = true
		}
	}
	if missing {
		event.End = true
		return
	}
	g.quest.SetStage(p, gahStageStarted)
}

// ---- transcript step lookup ----

func (g *ghostsAhoy) variantSteps(page, variant string) []definition.DialogueStep {
	record := g.rt.transcriptRecord(page)
	if record == nil {
		return nil
	}
	return record.Variants[variant]
}

func gahFindNode(steps []definition.DialogueStep, id string) *definition.DialogueStep {
	for i := range steps {
		step := &steps[i]
		if step.ID == id {
			return step
		}
		if found := gahFindNode(step.Steps, id); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := gahFindNode(option.Steps, id); found != nil {
				return found
			}
		}
	}
	return nil
}

// ---- lines ----

func (g *ghostsAhoy) drinkTea(p *game.Player) {
	if g.stage(p) != gahStageOldCrone || !gahHeld(p, gahSpecialMilky) {
		return
	}
	p81Delete(p, gahSpecialMilky, 1)
	g.stateSet(p, gahVarNettleTea, 3)
	g.setStageAtLeast(p, gahStageCroneHelp)
}

// swapInSlot swaps from for to in its own inventory slot.
func gahSwapInSlot(p *game.Player, from, to int) {
	inventory := p.Inventory()
	slot := inventory.GetSlotForItemID(from)
	if slot < 0 {
		p81Delete(p, from, 1)
		p81Give(p, to, 1)
		return
	}
	inventory.SetItem(slot, game.NewItem(to, 1))
	inventory.RefreshItems()
}

func (g *ghostsAhoy) giveChestKey(p *game.Player) {
	if g.stateGet(p, gahVarToyBoat) != 1 || !gahHeld(p, gahRepairedShip) {
		return
	}
	gahSwapInSlot(p, gahRepairedShip, gahChestKey)
	g.stateSet(p, gahVarToyBoat, 2)
}

func (g *ghostsAhoy) robinWins(p *game.Player) int {
	if bow := g.stateGet(p, gahVarBow); bow >= 2 && bow <= 6 {
		return bow - 2
	}
	return p81Attr(p, gahRunedrawWins)
}

func (g *ghostsAhoy) robinDebt(p *game.Player) int {
	return gahRunedrawFee * g.robinWins(p)
}

func (g *ghostsAhoy) payForGame(p *game.Player) {
	p.SetAttribute(gahRunedrawPaid, false)
	if !p81Has(p, gahCoins, gahRunedrawFee) {
		return
	}
	p81Delete(p, gahCoins, gahRunedrawFee)
	p.SetAttribute(gahRunedrawPaid, true)
	if g.stateGet(p, gahVarBow) == 1 {
		g.stateSet(p, gahVarBow, 2)
	}
}

func (g *ghostsAhoy) handleLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil || !gahQuestNPCs[event.NPCID] {
		return
	}
	p := event.Player
	text := event.Text
	before := func(fn func()) {
		previous := event.Before
		event.Before = func() {
			if previous != nil {
				previous()
			}
			fn()
		}
	}
	switch {
	case event.NPCID == gahNecrovarusNPC &&
		text == "Get out of my sight!! Or I promise you that you will regret your insolence for the rest of eternity!!!":
		before(func() { g.setStageAtLeast(p, gahStagePleaded) })
	case event.NPCID == gahVelorinaNPC &&
		strings.HasPrefix(text, "She fled before the Ectofuntus took control over us,"):
		before(func() {
			if g.stage(p) == gahStagePleaded {
				g.setStageAtLeast(p, gahStageOldCrone)
			}
		})
	case event.NPCID == gahVelorinaNPC &&
		text == "Remember that once the Ectophial has been used you need to refill it from the Ectofuntus." &&
		g.stage(p) == gahStageCommanded:
		before(func() { g.quest.Complete(p, CompleteOptions{}) })
	case event.NPCID == gahOldCroneNPC &&
		text == "Yes, I would love a nice hot cup of nettle tea.":
		before(func() {
			if g.stage(p) == gahStageOldCrone && g.stateGet(p, gahVarNettleTea) < 1 {
				g.stateSet(p, gahVarNettleTea, 1)
			}
		})
	case event.NPCID == gahOldCroneNPC &&
		text == "Here's a lovely cup of milky tea for you, in your own special cup.":
		before(func() { g.drinkTea(p) })
	case event.NPCID == gahOldCroneNPC &&
		text == "Wonderful; that's everything I need.":
		before(func() {
			if g.stage(p) == gahStageCroneHelp {
				g.setStageAtLeast(p, gahStageRitual)
			}
		})
	case event.NPCID == gahInnkeeperNPC &&
		strings.HasPrefix(text, "Oh, thank you. Be careful with that Robin, though"):
		before(func() {
			if !gahHeld(p, gahBedsheet) && !gahHeld(p, gahGreenBedsheet) {
				p81Give(p, gahBedsheet, 1)
			}
		})
	case event.NPCID == gahOldManNPC && text == "The Captain says yes.":
		before(func() { g.giveChestKey(p) })
	case event.NPCID == gahRobinNPC && text == "Yes, I'll give you a game.":
		before(func() { g.payForGame(p) })
	case event.NPCID == gahVillagerNPC:
		// Every answer counts as having asked that ghost.
		if event.NPC != nil && event.Step.HasSpeaker &&
			!strings.HasPrefix(text, "You only just asked me the same thing!") {
			if g.asked[p] == nil {
				g.asked[p] = map[*game.NPC]bool{}
			}
			g.asked[p][event.NPC] = true
		}
	}
	// The [#] / [1-3] blanks the transcript leaves.
	if strings.Contains(text, "[") {
		switch event.NPCID {
		case gahRobinNPC:
			event.Text = strings.Replace(text, "[#]", itoa(g.robinDebt(p)), 1)
		case gahGravingasNPC:
			remaining := gahSignaturesFull - g.signatures(p)
			if remaining < 0 {
				remaining = 0
			}
			event.Text = strings.Replace(text, "[#]", itoa(remaining), 1)
		case gahVillagerNPC:
			if strings.Contains(text, "[1-3]") {
				amount := 1 + p81RandInt(3)
				p.SetAttribute(gahVillagerBribe, amount)
				event.Text = strings.Replace(text, "[1-3]", itoa(amount), 1)
			}
		}
	}
}

// ---- message steps: boxes, hand-outs and hand-ins ----

func (g *ghostsAhoy) tradeBow(p *game.Player) {
	if g.stateGet(p, gahVarBow) != 7 || !gahHeld(p, gahSignedBow) {
		return
	}
	p81Delete(p, gahSignedBow, 1)
	p81Give(p, gahManual, 1)
	g.stateSet(p, gahVarBow, 8)
}

func (g *ghostsAhoy) needsReenchant(p *game.Player) bool {
	return g.stage(p) == gahStageEnchanted &&
		!gahWearing(p, game.AmuletSlot, gahEnchantedAmulet) &&
		!gahHeld(p, gahEnchantedAmulet) &&
		(gahWearingAmulet(p) || gahCarryingAmulet(p))
}

func gahSwapAmulet(p *game.Player, from, to int) bool {
	if gahWearing(p, game.AmuletSlot, from) {
		p.Equipment().SetItem(game.AmuletSlot, game.NewItem(to, 1))
		p.Equipment().RefreshItems()
		return true
	}
	if gahHeld(p, from) {
		p81Delete(p, from, 1)
		p81Give(p, to, 1)
		return true
	}
	return false
}

func (g *ghostsAhoy) performRitual(p *game.Player, crone *game.NPC) {
	if g.stage(p) != gahStageRitual && !g.needsReenchant(p) {
		return
	}
	if crone != nil {
		crone.PerformAnimation(818, 0)
	}
	g.rt.p81Later(p, 3, func() {
		if !p.IsRegistered() ||
			(g.stage(p) != gahStageRitual && !g.needsReenchant(p)) {
			return
		}
		if !gahSwapAmulet(p, gahAmulet, gahEnchantedAmulet) {
			return
		}
		g.setStageAtLeast(p, gahStageEnchanted)
		text := "The ghostspeak amulet emits a green glow from its gem."
		if node := gahFindNode(
			g.variantSteps(gahPage, "talking-to-the-old-crone-with-the-materials"),
			"DseMBm"); node != nil && node.Text != "" {
			text = node.Text
		}
		g.boxItem(p, gahEnchantedAmulet, text, nil)
	})
}

func (g *ghostsAhoy) commandNecrovarus(p *game.Player) {
	if g.stage(p) != gahStageEnchanted {
		return
	}
	gahSwapAmulet(p, gahEnchantedAmulet, gahAmulet)
	g.setStageAtLeast(p, gahStageCommanded)
}

func (g *ghostsAhoy) sign(event *game.NpcDialogueActionEvent, bribed bool) {
	p := event.Player
	if !g.petitionInPlay(p) || !gahHeld(p, gahPetitionForm) ||
		g.signatures(p) >= gahSignaturesFull {
		event.Handled = true
		event.End = true
		return
	}
	if bribed {
		amount := g.bribe(p)
		if !p81Has(p, gahEctoToken, amount) {
			event.Handled = true
			event.End = true
			return
		}
		p81Delete(p, gahEctoToken, amount)
	}
	count := g.signatures(p) + 1
	g.stateSet(p, gahVarSignatures, count)
	obtained := count - gahSignaturesForm
	event.Box = &game.NpcDialogueBox{Items: []int{gahPetitionForm}}
	if count >= gahSignaturesFull {
		if node := gahFindNode(
			g.variantSteps(gahPage, "robes-of-necrovarus-talking-to-the-ghost-villagers"),
			"xKEU0g"); node != nil && node.Text != "" {
			event.Text = node.Text
		}
	} else {
		word := "signatures"
		if obtained == 1 {
			word = "signature"
		}
		event.Text = strings.Replace(
			strings.Replace(event.Text, "[#]", itoa(obtained), 1),
			"signature[s]", word, 1)
	}
}

func (g *ghostsAhoy) handleMessage(event *game.NpcDialogueActionEvent) {
	p := event.Player
	boxItems := func(itemID int) {
		event.Box = &game.NpcDialogueBox{Items: []int{itemID}}
	}
	boxStatement := func() {
		event.Box = &game.NpcDialogueBox{Statement: true}
	}
	switch event.StepID {
	case "fb8Gb1":
		boxItems(gahSpecialCup)
		if !gahHeld(p, gahSpecialCup) {
			p81Give(p, gahSpecialCup, 1)
		}
		if g.stateGet(p, gahVarNettleTea) < 2 {
			g.stateSet(p, gahVarNettleTea, 2)
		}
	case "oaDebF", "Ww-z3J", "TsByRG", "26f6qH", "iYWe40", "i6BWpA", "REAuy-":
		boxStatement()
	case "8jENtX":
		boxItems(gahRepairedShip)
		if g.stateGet(p, gahVarToyBoat) < 1 {
			g.stateSet(p, gahVarToyBoat, 1)
			g.mastFlag(p)
			if !gahHeld(p, gahModelShip) && !gahHeld(p, gahRepairedShip) {
				p81Give(p, gahModelShip, 1)
			}
		}
	case "DseMBm":
		event.End = true
		g.performRitual(p, event.NPC)
	case "T4JoYu":
		boxItems(gahRepairedShip)
	case "bm0gUS":
		boxItems(gahChestKey)
	case "s7MA3K":
		boxItems(gahChestKey)
		if !gahHeld(p, gahChestKey) {
			p81Give(p, gahChestKey, 1)
		}
	case "sbSrbg":
		boxItems(gahManual)
		g.tradeBow(p)
		npc := event.NPC
		event.After = func() {
			if npc != nil {
				npc.PerformAnimation(858, 0)
			}
		}
	case "2e7k7g":
		boxItems(gahManual)
		if !gahHeld(p, gahManual) {
			p81Give(p, gahManual, 1)
		}
	case "y4p5hS":
		boxItems(gahSignedBow)
		if gahHeld(p, gahOakLongbow) {
			p81Delete(p, gahOakLongbow, 1)
			p81Give(p, gahSignedBow, 1)
		}
		event.After = func() { g.stateSet(p, gahVarBow, 7) }
	case "0aJAGM":
		boxStatement()
		if gahHeld(p, gahPetitionForm) {
			p81Delete(p, gahPetitionForm, 1)
			p81Give(p, gahAshes, 1)
		}
		g.stateSet(p, gahVarSignatures, gahSignaturesBurnt)
	case "wxm-9t":
		boxStatement()
		if !gahHeld(p, gahBoneKey) {
			g.dropBoneKey(p)
		}
	case "CHrllM":
		boxItems(gahEnchantedAmulet)
		event.After = func() { g.commandNecrovarus(p) }
	case "ZWuPzZ", "trg18B", "TLt7cU", "rJ6tRy":
		boxItems(gahEnchantedAmulet)
	case "fZkoWx":
		boxItems(gahEctophial)
	case "xK-8eQ":
		event.Handled = true
		event.End = true
	case "8-6SLN":
		boxItems(gahEmptyEctophial)
		p81GiveOrDrop(p, gahEmptyEctophial)
	case "0rh2a0":
		g.sign(event, false)
	case "6iEugl":
		g.sign(event, true)
	}
}

// ---- actions and choices ----

var gahNoOpActions = map[string]bool{
	"YENHyy": true, "rWYHfe": true, "zy3bCu": true, "1p3ORv": true,
	"oPe4dE": true, "3jzsI_": true, "exeGvc": true, "t-Azeh": true,
	"xqZQgr": true,
}

func (g *ghostsAhoy) handleAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.Kind == "message" {
		if gahQuestNPCs[event.NPCID] || event.NPCID == gahDiscipleNPC {
			g.handleMessage(event)
		}
		return
	}
	p := event.Player
	if gahNoOpActions[event.StepID] {
		event.Handled = true
		return
	}
	// Crone hand-ins (synthetic steps, see header).
	if strings.HasPrefix(event.StepID, "ghosts-ahoy:handin:") {
		event.Handled = true
		itemID, _ := strconv.Atoi(strings.TrimPrefix(event.StepID, "ghosts-ahoy:handin:"))
		varbit := map[int]int{
			gahRobes: gahVarGivenRobes, gahBook: gahVarGivenBook,
			gahManual: gahVarGivenManual,
		}[itemID]
		if varbit != 0 && gahHeld(p, itemID) && g.stateGet(p, varbit) != 1 {
			p81Delete(p, itemID, 1)
			g.stateSet(p, varbit, 1)
		}
		return
	}
	switch event.StepID {
	case "2zNHiy", "0F6hip":
		if !gahHeld(p, gahPetitionForm) {
			p81Give(p, gahPetitionForm, 1)
		}
		g.stateSet(p, gahVarSignatures, gahSignaturesForm)
		delete(g.asked, p)
		event.Handled = true
	case "ELEZLT":
		g.openRunedraw(event)
	case "Ct4wPs", "d8PAqv":
		event.Handled = true
		if event.NPCID != gahCaptainNPC {
			return
		}
		if event.StepID == "d8PAqv" && !g.atDragontooth(p) &&
			!p81Has(p, gahEctoToken, 500) {
			return
		}
		if sender := p81SenderOf(p); sender != nil {
			sender.SendInterfaceRemoval()
		}
		if manager := p.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		g.sail(p)
	}
}

func (g *ghostsAhoy) handleChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	switch {
	case event.NPCID == gahAkHaranuNPC &&
		strings.HasPrefix(event.Option, "Okay, wait here - I'll get you your bow."):
		if g.stateGet(p, gahVarBow) < 1 {
			g.stateSet(p, gahVarBow, 1)
		}
	case event.NPCID == gahOldCroneNPC &&
		event.Option == "Good news! I have found your son!":
		p.SetAttribute(gahToldCroneAttr, 1)
	}
}

// ---- Runedraw ----

const (
	gahRunedrawInterface = "ahoy_runedraw"
	gahRunedrawSlots     = 10
	gahRuneZoom          = 80
	gahWonMessage        = "You've won the game of Runedraw!"
	gahLostMessage       = "You've lost the game of Runedraw."
	gahRobinVariant      = "something-to-translate-the-book-of-haricanto-talking-to-robin"
)

type gahRune struct {
	id    int
	value int
	death bool
}

var gahRunes = []gahRune{
	{556, 1, false}, {558, 2, false}, {555, 3, false}, {557, 4, false},
	{554, 5, false}, {559, 6, false}, {564, 7, false}, {562, 8, false},
	{561, 9, false}, {560, 0, true},
}

type gahRunedraw struct {
	bag     []gahRune
	mine    []gahRune
	robins  []gahRune
	held    bool
	over    bool
	result  string
	turn    int
	npc     *game.NPC
	onClose func(result string)
}

func (g *ghostsAhoy) runedrawComponent(name string) int {
	id, _ := g.rt.gamevalID("component", gahRunedrawInterface+":"+name)
	return id
}

func (g *ghostsAhoy) runedrawInterfaceID() int {
	if id, ok := g.rt.gamevalID("interface", gahRunedrawInterface); ok {
		return id
	}
	return 9 // ahoy_runedraw, as upstream's comment
}

func (g *ghostsAhoy) runedrawText(p *game.Player, name, text string) {
	if sender := p81SenderOf(p); sender != nil {
		if uid := g.runedrawComponent(name); uid != 0 {
			sender.SendString(text, uid)
		}
	}
}

func (g *ghostsAhoy) runedrawHide(p *game.Player, name string, hidden bool) {
	if sender := gahSenderOf(p); sender != nil {
		if uid := g.runedrawComponent(name); uid != 0 {
			sender.SendInterfaceDisplayState(uid, hidden)
		}
	}
}

func gahRuneTotal(drawn []gahRune) int {
	total := 0
	for _, rune := range drawn {
		total += rune.value
	}
	return total
}

func (g *ghostsAhoy) openRunedrawBoard(p *game.Player, npc *game.NPC) {
	bag := append([]gahRune(nil), gahRunes...)
	for i := len(bag) - 1; i > 0; i-- {
		j := p81RandInt(i + 1)
		bag[i], bag[j] = bag[j], bag[i]
	}
	gameState := &gahRunedraw{bag: bag, npc: npc}
	gameState.onClose = func(result string) { g.robinReplies(p, npc, result) }
	g.games[p] = gameState
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	for index := 0; index < gahRunedrawSlots*2; index++ {
		if uid := g.runedrawComponent("runedraw_slot_" + itoa(index+1)); uid != 0 {
			sender.SendItemOnInterfaces(uid, -1, 0)
		}
	}
	for _, name := range []string{
		"runedraw_score_l", "runedraw_score_r",
		"runedraw_totalscore_l", "runedraw_totalscore_r",
	} {
		g.runedrawText(p, name, "")
	}
	g.runedrawHide(p, "runedraw_layer_draw", false)
	g.runedrawHide(p, "runedraw_layer_hold", false)
	sender.SendInterfaceScriptWithArgs(2524,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(g.runedrawInterfaceID())
}

func (g *ghostsAhoy) openRunedraw(event *game.NpcDialogueActionEvent) {
	p := event.Player
	event.Handled = true
	if p.GetAttribute(gahRunedrawPaid) != true {
		if node := gahFindNode(g.variantSteps(gahPage, gahRobinVariant), "4sGI8H"); node != nil {
			event.Steps = node.Steps
		}
		return
	}
	p.SetAttribute(gahRunedrawPaid, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if manager := p.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	g.openRunedrawBoard(p, event.NPC)
}

func (g *ghostsAhoy) gameFinished(p *game.Player, result string) {
	p.SetAttribute(gahRunedrawLast, result)
	if result != "won" {
		return
	}
	bow := g.stateGet(p, gahVarBow)
	switch {
	case bow >= 2 && bow < 6:
		g.stateSet(p, gahVarBow, bow+1)
	case bow < 2 || bow > 6:
		p.SetAttribute(gahRunedrawWins, p81Attr(p, gahRunedrawWins)+1)
	}
}

func (g *ghostsAhoy) resultSteps(p *game.Player, result string) []definition.DialogueStep {
	steps := g.variantSteps(gahPage, gahRobinVariant)
	withoutMessage := func(node *definition.DialogueStep) []definition.DialogueStep {
		if node == nil {
			return nil
		}
		var out []definition.DialogueStep
		for _, step := range node.Steps {
			if step.Type == "message" &&
				(step.Text == gahWonMessage || step.Text == gahLostMessage) {
				continue
			}
			out = append(out, step)
		}
		return out
	}
	if result == "won" {
		owed := g.stateGet(p, gahVarBow) >= 6 && gahHeld(p, gahOakLongbow)
		if owed {
			return withoutMessage(gahFindNode(steps, "4gRzlH"))
		}
		return withoutMessage(gahFindNode(steps, "b8dZzm"))
	}
	if g.robinDebt(p) > 0 {
		return withoutMessage(gahFindNode(steps, "DXMtvO"))
	}
	return withoutMessage(gahFindNode(steps, "PxJuD9"))
}

func (g *ghostsAhoy) robinReplies(p *game.Player, npc *game.NPC, result string) {
	if !p.IsRegistered() {
		return
	}
	g.rt.startTranscriptSelect(p, gahRobinNPC, gahPage, gahRobinVariant, npc,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return g.resultSteps(p, result)
		})
}

func (g *ghostsAhoy) talkToRobin(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if p.GetAttribute(gahRunedrawLast) != "lost" {
		return false
	}
	if g.stateGet(p, gahVarBow) >= 7 {
		return false
	}
	g.rt.startTranscriptSelect(p, gahRobinNPC, gahPage, gahRobinVariant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			return g.resultSteps(p, "lost")
		})
	return true
}

func gahPlayersTurn(gameState *gahRunedraw) bool {
	return !gameState.over && !gameState.held &&
		len(gameState.mine) == len(gameState.robins)
}

func (g *ghostsAhoy) runedrawFinish(p *game.Player, gameState *gahRunedraw, result string) {
	gameState.over = true
	gameState.result = result
	g.runedrawHide(p, "runedraw_layer_draw", true)
	g.runedrawHide(p, "runedraw_layer_hold", true)
	status := "You lose!"
	message := gahLostMessage
	if result == "won" {
		status = "You win!"
		message = gahWonMessage
	}
	g.runedrawText(p, "runedraw_totalscore_l", status)
	g.runedrawText(p, "runedraw_totalscore_r", "")
	p.SendMessage(message)
	g.gameFinished(p, result)
}

func (g *ghostsAhoy) runedrawPlace(p *game.Player, index int, rune gahRune) {
	if sender := p81SenderOf(p); sender != nil {
		if uid := g.runedrawComponent("runedraw_slot_" + itoa(index+1)); uid != 0 {
			sender.SendItemOnInterfaces(uid, rune.id, gahRuneZoom)
		}
	}
}

func (g *ghostsAhoy) robinLater(p *game.Player, gameState *gahRunedraw, ticks int) {
	gameState.turn++
	turn := gameState.turn
	g.rt.p81Later(gameState, ticks, func() {
		if g.games[p] != gameState || gameState.over || gameState.turn != turn {
			return
		}
		g.robinDraws(p, gameState)
	})
}

func (g *ghostsAhoy) runedrawDraw(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	gameState := g.games[p]
	if gameState == nil || !gahPlayersTurn(gameState) || len(gameState.bag) == 0 {
		return true
	}
	rune := gameState.bag[0]
	gameState.bag = gameState.bag[1:]
	g.runedrawPlace(p, len(gameState.mine), rune)
	gameState.mine = append(gameState.mine, rune)
	if rune.death {
		g.runedrawFinish(p, gameState, "lost")
		return true
	}
	g.runedrawText(p, "runedraw_score_l", itoa(gahRuneTotal(gameState.mine)))
	g.runedrawHide(p, "runedraw_layer_draw", true)
	g.runedrawHide(p, "runedraw_layer_hold", true)
	g.runedrawText(p, "runedraw_totalscore_r", "Thinking...")
	g.runedrawText(p, "runedraw_totalscore_l", "")
	g.robinLater(p, gameState, 2+p81RandInt(3))
	return true
}

func (g *ghostsAhoy) runedrawHold(event *plugins.InterfaceActionClickEvent) bool {
	p := event.Player
	gameState := g.games[p]
	if gameState == nil || !gahPlayersTurn(gameState) ||
		gahRuneTotal(gameState.mine) <= gahRuneTotal(gameState.robins) {
		return true
	}
	gameState.held = true
	g.runedrawHide(p, "runedraw_layer_draw", true)
	g.runedrawHide(p, "runedraw_layer_hold", true)
	g.runedrawText(p, "runedraw_totalscore_r", "Thinking...")
	g.runedrawText(p, "runedraw_totalscore_l", "HELD")
	g.robinLater(p, gameState, 5)
	return true
}

func (g *ghostsAhoy) robinDraws(p *game.Player, gameState *gahRunedraw) {
	if len(gameState.bag) == 0 {
		return
	}
	rune := gameState.bag[0]
	gameState.bag = gameState.bag[1:]
	g.runedrawPlace(p, gahRunedrawSlots+len(gameState.robins), rune)
	gameState.robins = append(gameState.robins, rune)
	if rune.death {
		g.runedrawFinish(p, gameState, "won")
		return
	}
	robin := gahRuneTotal(gameState.robins)
	mine := gahRuneTotal(gameState.mine)
	g.runedrawText(p, "runedraw_score_r", itoa(robin))
	if gameState.held {
		if robin > mine {
			g.runedrawFinish(p, gameState, "lost")
			return
		}
		g.robinLater(p, gameState, 2+p81RandInt(3))
		return
	}
	g.runedrawHide(p, "runedraw_layer_draw", false)
	g.runedrawHide(p, "runedraw_layer_hold", !(mine > robin))
	g.runedrawText(p, "runedraw_totalscore_r", "")
	g.runedrawText(p, "runedraw_totalscore_l", "Your turn")
}

func (g *ghostsAhoy) runedrawClosed(payload any) {
	var event game.InterfaceClosedEvent
	switch value := payload.(type) {
	case game.InterfaceClosedEvent:
		event = value
	case *game.InterfaceClosedEvent:
		if value == nil {
			return
		}
		event = *value
	default:
		return
	}
	p := event.Player
	gameState := g.games[p]
	if gameState == nil || event.InterfaceID != g.runedrawInterfaceID() {
		return
	}
	delete(g.games, p)
	if !gameState.over {
		gameState.over = true
		gameState.result = "lost"
		g.gameFinished(p, "lost")
	}
	if gameState.onClose != nil {
		gameState.onClose(gameState.result)
	}
}

// ---- the Old crone: one talk, as live plays it ----

func (g *ghostsAhoy) croneSteps(p *game.Player) []definition.DialogueStep {
	now := g.stage(p)
	switch {
	case now == gahStageOldCrone:
		return g.variantSteps(gahPage, "talking-to-the-old-crone")
	case now == gahStageCroneHelp:
		if g.materialsHeld(p) {
			return g.handInSteps(p)
		}
		toy := g.stateGet(p, gahVarToyBoat)
		if toy >= 2 && p81Attr(p, gahToldCroneAttr) != 1 {
			return g.variantSteps(gahPage,
				"book-of-haricanto-talking-to-the-old-crone-after-finding-the-old-man")
		}
		if toy >= 1 {
			return g.variantSteps(gahPage,
				"talking-to-the-old-crone-talking-to-the-old-crone-again")
		}
		if node := gahFindNode(g.variantSteps(gahPage, "talking-to-the-old-crone"), "pnTKEw"); node != nil {
			for _, step := range node.Steps {
				if step.Type == "choice" {
					return []definition.DialogueStep{step}
				}
			}
		}
		return g.variantSteps(gahPage,
			"talking-to-the-old-crone-talking-to-the-old-crone-again")
	case now == gahStageRitual || g.needsReenchant(p):
		if node := gahFindNode(
			g.variantSteps(gahPage, "talking-to-the-old-crone-with-the-materials"),
			"BUgbCE"); node != nil {
			return node.Steps
		}
		return nil
	case now >= gahStageEnchanted && now <= gahStageCommanded:
		return g.variantSteps(gahPage,
			"talking-to-the-old-crone-with-the-materials-talking-to-the-old-crone-again")
	case now >= gahStageComplete:
		return g.variantSteps(gahPage, "post-quest-dialogue-old-crone")
	}
	return nil
}

// handInSteps: robes, then book, then manual, after one
// "I have something for you.", each handed over as its
// line shows; then, with all three in, her ritual.
func (g *ghostsAhoy) handInSteps(p *game.Player) []definition.DialogueStep {
	steps := g.variantSteps(gahPage, "talking-to-the-old-crone-with-the-materials")
	body := func(id string) []definition.DialogueStep {
		node := gahFindNode(steps, id)
		if node == nil {
			return nil
		}
		var out []definition.DialogueStep
		for _, step := range node.Steps {
			if step.Type != "jump" && step.Type != "end" {
				out = append(out, step)
			}
		}
		return out
	}
	handIn := func(itemID int) definition.DialogueStep {
		return definition.DialogueStep{
			Type: "action", ID: "ghosts-ahoy:handin:" + itoa(itemID),
		}
	}
	var out []definition.DialogueStep
	for _, entry := range []struct {
		id     string
		itemID int
		varbit int
	}{
		{"LvSGlR", gahRobes, gahVarGivenRobes},
		{"pz4L0V", gahBook, gahVarGivenBook},
		{"FpgXvG", gahManual, gahVarGivenManual},
	} {
		if !gahHeld(p, entry.itemID) || g.stateGet(p, entry.varbit) == 1 {
			continue
		}
		lines := body(entry.id)
		if len(lines) == 0 {
			continue
		}
		if len(out) == 0 {
			// The first item goes with the greeting.
			out = append(out, handIn(entry.itemID))
			out = append(out, lines...)
		} else {
			for _, line := range lines {
				out = append(out, handIn(entry.itemID), line)
			}
		}
	}
	if node := gahFindNode(steps, "BUgbCE"); node != nil {
		out = append(out, definition.DialogueStep{
			Type: "condition", ID: "BUgbCE", Text: node.Text,
			HasText: node.HasText, Steps: node.Steps, HasSteps: true,
		})
	}
	return out
}

func gahNormalOption(text string) string {
	return strings.Replace(text, "items you wanted.", "items you asked for.", 1)
}

// croneMenuBodies: her menus' "same as above" options,
// as her first talk has them.
func (g *ghostsAhoy) croneMenuBodies() map[string][]definition.DialogueStep {
	first := g.variantSteps(gahPage, "talking-to-the-old-crone")
	var milky []definition.DialogueStep
	if node := gahFindNode(first, "pnTKEw"); node != nil {
		milky = node.Steps
	}
	var answers []definition.DialogueStep
	for _, step := range milky {
		if step.ID == "WLPenj" || step.ID == "Oq41_U" || step.ID == "hspLEg" {
			answers = append(answers, step)
		}
	}
	bodies := map[string][]definition.DialogueStep{}
	for _, step := range milky {
		if step.Type != "choice" {
			continue
		}
		for _, option := range step.Options {
			var steps []definition.DialogueStep
			for _, inner := range option.Steps {
				switch inner.ID {
				case "6hETn9":
					steps = append(steps, answers...)
				case "4utF7H":
				default:
					steps = append(steps, inner)
				}
			}
			bodies[gahNormalOption(option.Text)] = steps
		}
	}
	return bodies
}

func (g *ghostsAhoy) resolveCroneMenus(steps []definition.DialogueStep) []definition.DialogueStep {
	bodies := g.croneMenuBodies()
	var resolve func(steps []definition.DialogueStep) []definition.DialogueStep
	resolve = func(steps []definition.DialogueStep) []definition.DialogueStep {
		out := make([]definition.DialogueStep, 0, len(steps))
		for _, step := range steps {
			if step.Type != "choice" {
				if step.Steps != nil {
					step.Steps = resolve(step.Steps)
				}
				out = append(out, step)
				continue
			}
			options := make([]definition.DialogueOptionStep, 0, len(step.Options))
			for _, option := range step.Options {
				own, ok := bodies[gahNormalOption(option.Text)]
				if !ok {
					own = option.Steps
				}
				ends := option.Text == "I am afraid I have not found your son yet."
				var branch []definition.DialogueStep
				for _, inner := range own {
					if inner.Type == "jump" &&
						strings.HasPrefix(strings.ToLower(inner.Reference), "initial") {
						if ends {
							continue
						}
						inner.Reference = "other"
					}
					branch = append(branch, inner)
				}
				option.Steps = branch
				options = append(options, option)
			}
			step.Options = options
			out = append(out, step)
		}
		return out
	}
	return resolve(steps)
}

// wrapCroneMenu: with Animal Magnetism done she asks
// which matter first.
func (g *ghostsAhoy) wrapCroneMenu(p *game.Player, steps []definition.DialogueStep) []definition.DialogueStep {
	if !k132aQuestComplete(g.rt, p, "animal_magnetism") {
		return steps
	}
	both := g.variantSteps("Old crone",
		"standard-dialogue-after-animal-magnetism-and-ghosts-ahoy")
	var menu *definition.DialogueStep
	for i := range both {
		if both[i].Type == "choice" {
			menu = &both[i]
			break
		}
	}
	if menu == nil || g.stage(p) >= gahStageComplete {
		if len(both) > 0 {
			return both
		}
		return steps
	}
	if len(menu.Options) < 2 || len(menu.Options[0].Steps) == 0 {
		return steps
	}
	necrovarus := menu.Options[0]
	necrovarus.Steps = append(
		[]definition.DialogueStep{necrovarus.Steps[0]}, steps...)
	wrapped := *menu
	wrapped.Options = []definition.DialogueOptionStep{necrovarus, menu.Options[1]}
	return []definition.DialogueStep{wrapped}
}

func (g *ghostsAhoy) animalMagnetismNeedsCrone(p *game.Player) bool {
	stage := k132aQuestStage(g.rt, p, "animal_magnetism")
	return stage >= 70 && stage <= 76
}

func (g *ghostsAhoy) talkToCrone(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if g.stage(p) < gahStageOldCrone || g.animalMagnetismNeedsCrone(p) {
		return false
	}
	steps := g.croneSteps(p)
	if len(steps) == 0 {
		return false
	}
	return g.rt.startTranscriptSelect(p, gahOldCroneNPC, gahPage,
		"talking-to-the-old-crone", event.NPC,
		func([]definition.DialogueStep) []definition.DialogueStep {
			return g.wrapCroneMenu(p, g.resolveCroneMenus(steps))
		})
}

// ---- ghost villagers ----

const gahVillagerVariant = "robes-of-necrovarus-talking-to-the-ghost-villagers"

func (g *ghostsAhoy) talkToVillager(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if g.stage(p) < gahStageCroneHelp || !g.petitionInPlay(p) ||
		!gahHeld(p, gahPetitionForm) || !gahWearingAmulet(p) {
		return false
	}
	if gahHeadSlot(p) != gahGreenBedsheet {
		return false
	}
	steps := g.variantSteps(gahPage, gahVillagerVariant)
	if g.signatures(p) >= gahSignaturesFull {
		return g.rt.startTranscriptSelect(p, gahVillagerNPC, gahPage,
			gahVillagerVariant, event.NPC,
			func([]definition.DialogueStep) []definition.DialogueStep {
				if node := gahFindNode(steps, "r1mXym"); node != nil {
					return node.Steps
				}
				return nil
			})
	}
	if !g.asked[p][event.NPC] {
		return false
	}
	return g.rt.startTranscriptSelect(p, gahVillagerNPC, gahPage,
		gahVillagerVariant, event.NPC,
		func([]definition.DialogueStep) []definition.DialogueStep {
			out := []definition.DialogueStep{{
				PlayerText: "Would you sign this petition form, please?",
				HasPlayer:  true,
			}}
			if node := gahFindNode(steps, "HQkg-C"); node != nil {
				out = append(out, node.Steps...)
			}
			return out
		})
}

// ---- Talk-to and Travel ----

func (g *ghostsAhoy) wail(event *plugins.NpcInteractionEvent) bool {
	variant, condition := "talking-to-necrovarus", "5bmhwZ"
	if event.NpcID == gahVelorinaNPC {
		variant, condition = "starting-off-talking-to-velorina", "l67HQ6"
	}
	return g.rt.startTranscriptSelect(event.Player, event.NpcID, gahPage,
		variant, event.NPC,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.ID == condition {
					return step.Steps
				}
			}
			return nil
		})
}

const gahCaptainVariant = "book-of-haricanto-travelling-to-dragontooth-island-talking-to-the-ghost-captain"

func (g *ghostsAhoy) travel(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if !gahWearingAmulet(p) {
		return g.rt.startTranscriptSelect(p, gahCaptainNPC, gahPage,
			gahCaptainVariant, event.NPC,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				for _, step := range steps {
					if step.ID == "kRoo5q" {
						return step.Steps
					}
				}
				return nil
			})
	}
	if !g.sail(p) {
		g.rt.startTranscript(p, gahCaptainNPC, gahPage, gahCaptainVariant, event.NPC)
	}
	return true
}

func (g *ghostsAhoy) handleNpcInteraction(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	option := strings.ToLower(p81NpcOptionOf(event))
	claimed := false
	switch {
	case event.NpcID == gahCaptainNPC && option == "travel":
		claimed = g.travel(event)
	case option != "talk-to":
		return false
	case (event.NpcID == gahVelorinaNPC || event.NpcID == gahNecrovarusNPC) &&
		!gahWearingAmulet(p) && !g.quest.IsComplete(p):
		claimed = g.wail(event)
	case event.NpcID == gahOldCroneNPC:
		claimed = g.talkToCrone(event)
	case event.NpcID == gahRobinNPC:
		claimed = g.talkToRobin(event)
	case event.NpcID == gahVillagerNPC:
		claimed = g.talkToVillager(event)
	}
	if claimed {
		event.Handled = true
	}
	return claimed
}

// ---- items: nettle tea, spade, map ----

var gahPours = [][4]int{
	{gahBowlTea, gahSpecialCup, gahBowl, gahSpecialCupTea},
	{gahBowlTeaMilky, gahSpecialCup, gahBowl, gahSpecialMilky},
	{gahBucketOfMilk, gahSpecialCupTea, gahBucket, gahSpecialMilky},
	{gahBucketOfMilk, gahBowlTea, gahBucket, gahBowlTeaMilky},
}

func (g *ghostsAhoy) handleItemOnItem(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	a, b := event.UsedItemID, event.UsedWithItemID
	pair := map[int]bool{a: true, b: true}
	switch {
	case pair[gahNettles] && pair[gahBowlOfWater]:
		p81Delete(p, gahNettles, 1)
		p81Delete(p, gahBowlOfWater, 1)
		p81Give(p, gahNettleWater, 1)
		p.SendMessage("You place the nettles into the bowl of water.")
		event.Handled = true
		return
	case pair[gahBedsheet] && pair[gahBucketOfSlime]:
		p81Delete(p, gahBedsheet, 1)
		p81Delete(p, gahBucketOfSlime, 1)
		p81Give(p, gahGreenBedsheet, 1)
		p81Give(p, gahBucket, 1)
		gahSpam(p, "You dip the bedsheet in the bucket of ectoplasm.")
		event.Handled = true
		return
	case pair[gahBedsheet] && (pair[gahBucketOfMilk] || pair[gahBucketOfWater]):
		p.SendMessage("Nothing interesting happens.")
		event.Handled = true
		return
	}
	for _, pour := range gahPours {
		from, into, emptied, made := pour[0], pour[1], pour[2], pour[3]
		if pair[from] && pair[into] && from != into {
			gahSwapInSlot(p, into, made)
			gahSwapInSlot(p, from, emptied)
			gahSound(p, 2401)
			event.Handled = true
			return
		}
	}
	g.combineScraps(event)
	if !event.Handled {
		g.useOnToyBoat(event)
	}
}

func (g *ghostsAhoy) boilNettleWater(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gahNettleWater {
		return
	}
	cooks := false
	if g.api != nil {
		if def := g.api.ObjectDefinition(event.ObjectID, p); def != nil {
			switch def.Name() {
			case "Cooking range", "Range", "Stove", "Fire", "Forester's Campfire":
				cooks = true
			}
			for _, interaction := range def.Interactions() {
				if interaction == "Cook" {
					cooks = true
				}
			}
		}
	}
	if !cooks {
		return
	}
	event.Handled = true
	if p.Skills().CurrentLevel(game.SkillCooking) < 20 {
		p.SendMessage("You need a Cooking level of at least 20 to cook this.")
		return
	}
	p81Delete(p, gahNettleWater, 1)
	p81Give(p, gahBowlTea, 1)
	p.Skills().AddExperiences(game.SkillCooking, 52)
	p.SendMessage("You boil the water and make nettle tea.")
}

var gahDigTile = game.Location{X: 3803, Y: 3530, Z: 0}

func (g *ghostsAhoy) dig(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if p.Location() != gahDigTile || !gahHeld(p, gahTreasureMap) {
		return false
	}
	if gahHeld(p, gahBook) || g.stateGet(p, gahVarGivenBook) == 1 {
		return false
	}
	g.rt.p81Later(p, 3, func() {
		if !p.IsRegistered() || gahHeld(p, gahBook) {
			return
		}
		p81Give(p, gahBook, 1)
		text := "You unearth the Book of Haricanto."
		if node := gahFindNode(g.variantSteps(gahPage,
			"book-of-haricanto-travelling-to-dragontooth-island-searching-with-the-map"),
			"DRLPdA"); node != nil && node.Text != "" {
			text = node.Text
		}
		g.boxItem(p, gahBook, text, nil)
	})
	return true
}

func (g *ghostsAhoy) followMap(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if !g.atDragontooth(p) {
		g.boxStatement(p, "This map is for use elsewhere.", nil)
		return true
	}
	steps := map[string][2]int{
		"North": {0, 1}, "East": {1, 0}, "South": {0, -1}, "West": {-1, 0},
	}
	walk := func(direction string, paces int) plugins.PromptCallback {
		return func(p *game.Player, index int, label string) {
			delta := steps[direction]
			at := p.Location()
			if queue := p.MovementQueue(); queue != nil {
				queue.Reset(true)
			}
			p81WalkTo(p, game.Location{
				X: at.X + delta[0]*paces, Y: at.Y + delta[1]*paces, Z: at.Z,
			}, nil)
		}
	}
	paces := func(direction string) plugins.PromptCallback {
		return func(p *game.Player, index int, label string) {
			g.api.SendMultiChatboxPrompt(p, "How far do you wish to walk?",
				"1 pace", walk(direction, 1),
				"2 paces", walk(direction, 2),
				"4 paces", walk(direction, 4),
				"10 paces", walk(direction, 10))
		}
	}
	g.api.SendMultiChatboxPrompt(p, "Which direction do you wish to walk?",
		"North", paces("North"), "East", paces("East"),
		"South", paces("South"), "West", paces("West"))
	return true
}

func (g *ghostsAhoy) readMap(event *plugins.PluginItemActionEvent) bool {
	g.boxStatement(event.Player, "This map is for use elsewhere.", nil)
	return true
}

func (g *ghostsAhoy) countPetition(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	count := g.signatures(p) - gahSignaturesForm
	if count < 0 {
		count = 0
	}
	if count == 0 {
		p.SendMessage("You haven't got any signatures yet.")
	} else {
		word := "signatures"
		if count == 1 {
			word = "signature"
		}
		p.SendMessage("You have obtained " + itoa(count) + " " + word + ".")
	}
	return true
}

func (g *ghostsAhoy) handleItemOnObject(event *plugins.ItemOnObjectEvent) {
	if event.Handled {
		return
	}
	g.boilNettleWater(event)
	if event.Handled {
		return
	}
	g.keyOnChest(event)
	if event.Handled {
		return
	}
	g.keyOnDoor(event)
}

// ---- Shipwreck ----

var gahColours = []string{
	"white", "red", "yellow", "blue", "orange", "green", "purple",
}

var gahDyeColours = map[int]int{
	1763: 1, 1765: 2, 1767: 3, 1769: 4, 1771: 5, 1773: 6,
}

var (
	gahLobsterChest = game.Location{X: 3618, Y: 3542, Z: 0}
	gahIslandChest  = game.Location{X: 3606, Y: 3564, Z: 0}
	gahOfficeChest  = game.Location{X: 3619, Y: 3545, Z: 1}
	gahLobsterSpawn = game.Location{X: 3616, Y: 3543, Z: 0}
	gahTopDeck      = plugins.Zone{
		MinX: 3614, MaxX: 3622, MinY: 3539, MaxY: 3547, Levels: []int{2},
	}
)

const (
	gahOverlayHUD        = (161 << 16) | 8
	gahWindspeedIface    = "ahoy_windspeed"
	gahWindspeedIndicate = "ahoy_windspeed:ahoy_windspeed_indicator"
)

// mastFlag rolls the mast's colours once per player.
func (g *ghostsAhoy) mastFlag(p *game.Player) [3]int {
	if parts, ok := gahFlag(p, gahMastFlagAttr); ok {
		return parts
	}
	parts := [3]int{1 + p81RandInt(6), 1 + p81RandInt(6), 1 + p81RandInt(6)}
	gahSetFlag(p, gahMastFlagAttr, parts)
	return parts
}

func (g *ghostsAhoy) toyFlag(p *game.Player) [3]int {
	parts, _ := gahFlag(p, gahToyFlagAttr)
	return parts
}

func (g *ghostsAhoy) toyMatchesMast(p *game.Player) bool {
	return g.toyFlag(p) == g.mastFlag(p)
}

func (g *ghostsAhoy) mapDone(p *game.Player) bool {
	return gahHeld(p, gahTreasureMap) || gahHeld(p, gahBook) ||
		g.stateGet(p, gahVarGivenBook) == 1
}

func (g *ghostsAhoy) hasScrap(p *game.Player, scrap int) bool {
	return gahHeld(p, scrap) || g.mapDone(p)
}

// replaceLoc swaps a loc for another id on the same tile.
func (g *ghostsAhoy) replaceLoc(object plugins.GameObject, id int) plugins.GameObject {
	manager := g.api.GetObjectManager()
	if manager == nil || object == nil {
		return nil
	}
	next := game.NewGameObject(id, object.Location(), object.Type(),
		object.Face(), nil)
	manager.Deregister(object, true)
	manager.Register(next, true)
	return next
}

func (g *ghostsAhoy) locStill(object plugins.GameObject, id int) bool {
	manager := g.api.GetObjectManager()
	if manager == nil || object == nil {
		return false
	}
	return manager.Get(id, object.Location()) == object
}

func (g *ghostsAhoy) openChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	p.PerformAnimation(536, 0)
	gahSound(p, 52)
	object := event.Object
	g.rt.p81Later(p, 1, func() {
		if g.locStill(object, gahChestClosed) {
			g.replaceLoc(object, gahChestOpen)
		}
	})
	return true
}

func (g *ghostsAhoy) closeChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	p.PerformAnimation(535, 0)
	gahSound(p, 51)
	object := event.Object
	g.rt.p81Later(p, 1, func() {
		if g.locStill(object, gahChestOpen) {
			g.replaceLoc(object, gahChestClosed)
		}
	})
	return true
}

func (g *ghostsAhoy) searchChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if g.quest.IsStarted(p) && g.stage(p) >= gahStageCroneHelp {
		if event.Location == gahLobsterChest {
			return g.searchLobsterChest(p)
		}
		if event.Location == gahIslandChest && !g.hasScrap(p, gahMapScrap3) {
			g.boxItem(p, gahMapScrap3,
				"You find a piece of a map inside the chest.", nil)
			p81Give(p, gahMapScrap3, 1)
			return true
		}
	}
	p.SendMessage("You search the chest but find nothing.")
	return true
}

func (g *ghostsAhoy) searchLobsterChest(p *game.Player) bool {
	if g.stateGet(p, gahVarLobster) != 1 {
		if g.lobsters[p] != nil {
			return true
		}
		g.spawnLobster(p)
		return true
	}
	if g.hasScrap(p, gahMapScrap2) {
		p.SendMessage("You search the chest but find nothing.")
		return true
	}
	p81Give(p, gahMapScrap2, 1)
	g.boxItem(p, gahMapScrap2,
		"You find a piece of a map inside the chest.", nil)
	return true
}

func (g *ghostsAhoy) spawnLobster(p *game.Player) {
	lobster := p81SpawnOwner(g.api, gahLobsterNPC, gahLobsterSpawn, p)
	if lobster == nil {
		return
	}
	g.lobsters[p] = lobster
	gahSpam(p, "You are attacked by a giant lobster!!")
	if sender := p81SenderOf(p); sender != nil {
		// Hint arrow on the lobster (type 1 = NPC index).
		sender.SendPacket(protocol.EncodeHintArrow(1, lobster.Index, 0, 0, 0))
	}
	if combat := lobster.GetCombat(); combat != nil {
		combat.Attack(&p.Mobile)
	}
}

func (g *ghostsAhoy) lobsterDied(event *plugins.NpcDeathEvent) {
	if event.NpcID != gahLobsterNPC {
		return
	}
	for p, lobster := range g.lobsters {
		if lobster != event.NPC {
			continue
		}
		delete(g.lobsters, p)
		g.stateSet(p, gahVarLobster, 1)
		if sender := p81SenderOf(p); sender != nil {
			sender.SendPacket(protocol.EncodeHintArrow(0, 0, 0, 0, 0))
		}
	}
}

func (g *ghostsAhoy) openLockedChest(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if event.Location != gahOfficeChest ||
		g.stateGet(p, gahVarToyBoat) < 3 {
		p.SendMessage("The chest is locked.")
		return true
	}
	shown := g.replaceLoc(event.Object, gahLockedChestActive)
	gahSound(p, 62)
	shut := func() {
		if shown != nil && g.locStill(shown, gahLockedChestActive) {
			g.replaceLoc(shown, gahLockedChest)
		}
	}
	if !g.hasScrap(p, gahMapScrap) {
		p81Give(p, gahMapScrap, 1)
		g.boxItem(p, gahMapScrap,
			"You find a piece of a map inside the chest.", func() {
				p.SendMessage("You search the chest but find nothing.")
				shut()
			})
		return true
	}
	p.SendMessage("You search the chest but find nothing.")
	g.rt.p81Later(p, 1, shut)
	return true
}

func (g *ghostsAhoy) keyOnChest(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gahChestKey || event.Location != gahOfficeChest ||
		event.ObjectID != gahLockedChest {
		return
	}
	event.Handled = true
	if !gahHeld(p, gahChestKey) {
		return
	}
	p81Delete(p, gahChestKey, 1)
	g.stateSet(p, gahVarToyBoat, 3)
	g.boxItem(p, gahChestKey, "You unlock the chest.", nil)
}

// ---- mast and wind ----

type gahWind struct {
	low   bool
	token int
}

func (g *ghostsAhoy) sendWind(p *game.Player, low bool) {
	sender := p81SenderOf(p)
	if sender == nil {
		return
	}
	value := 0
	text := "High"
	if low {
		value = 1
		text = "Low"
	}
	sender.SendVarbit(gahVarWindspeed, value)
	if uid, ok := g.rt.gamevalID("component", gahWindspeedIndicate); ok && uid != 0 {
		sender.SendString(text, uid)
	}
}

func (g *ghostsAhoy) nextGust(p *game.Player, wind *gahWind) {
	wind.token++
	token := wind.token
	g.rt.p81Later(wind, 2+p81RandInt(24), func() {
		if g.windy[p] != wind || wind.token != token {
			return
		}
		wind.low = !wind.low
		g.sendWind(p, wind.low)
		g.nextGust(p, wind)
	})
}

func (g *ghostsAhoy) deckEntered(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || g.windy[p] != nil {
		return
	}
	wind := &gahWind{}
	g.windy[p] = wind
	g.sendWind(p, false)
	if sender := p81SenderOf(p); sender != nil {
		if id, ok := g.rt.gamevalID("interface", gahWindspeedIface); ok && id != 0 {
			sender.SendSubInterface(gahOverlayHUD, id, 1)
		}
	}
	g.nextGust(p, wind)
}

func (g *ghostsAhoy) deckLeft(event *plugins.ZoneEvent) {
	p := event.Player
	if p == nil || g.windy[p] == nil {
		return
	}
	delete(g.windy, p)
	if sender := p81SenderOf(p); sender != nil {
		sender.CloseSubInterface(gahOverlayHUD)
	}
}

func (g *ghostsAhoy) searchMast(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	detail := "The wind is blowing too hard to make out any details."
	if wind := g.windy[p]; wind != nil && wind.low {
		parts := g.mastFlag(p)
		part := p81RandInt(3)
		colour := gahColours[parts[part]]
		switch part {
		case 0:
			detail = "The top half of the flag is coloured " + colour + "."
		case 1:
			detail = "The bottom half of the flag is coloured " + colour + "."
		default:
			detail = "The skull emblem is coloured " + colour + "."
		}
	}
	g.boxStatement(p,
		"You can see a tattered flag blowing in the wind.<br>"+detail, nil)
	return true
}

// ---- gangplanks and rocks ----

var gahGangplanks = []struct{ at, to game.Location }{
	{game.Location{X: 3605, Y: 3546, Z: 1}, game.Location{X: 3605, Y: 3548, Z: 0}},
	{game.Location{X: 3605, Y: 3547, Z: 0}, game.Location{X: 3605, Y: 3545, Z: 1}},
}

func (g *ghostsAhoy) crossGangplank(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	for _, plank := range gahGangplanks {
		if event.Location != plank.at {
			continue
		}
		to := plank.to
		g.rt.p81Later(p, 1, func() {
			gahSpam(p, "You cross the gangplank.")
			p81Move(p, to)
		})
		return true
	}
	return false
}

type gahJump struct{ rockX, rockY, fromX, fromY, toX, toY int }

var gahJumps = []gahJump{
	{3604, 3550, 3604, 3550, 3602, 3550},
	{3597, 3552, 3601, 3551, 3597, 3552},
	{3595, 3556, 3595, 3554, 3595, 3556},
	{3597, 3561, 3596, 3557, 3597, 3561},
	{3601, 3564, 3597, 3563, 3601, 3564},
	{3601, 3564, 3601, 3564, 3599, 3564},
	{3597, 3559, 3598, 3563, 3597, 3559},
	{3595, 3554, 3596, 3558, 3595, 3554},
	{3599, 3552, 3597, 3552, 3599, 3552},
	{3602, 3550, 3602, 3550, 3604, 3550},
	{3599, 3564, 3599, 3564, 3601, 3564},
}

func (g *ghostsAhoy) jumpToRock(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if agility.IsBusy(p) {
		return true
	}
	here := p.Location()
	var jump *gahJump
	best := 1 << 30
	for i := range gahJumps {
		candidate := &gahJumps[i]
		if candidate.rockX != event.Location.X ||
			candidate.rockY != event.Location.Y {
			continue
		}
		dx := candidate.fromX - here.X
		if dx < 0 {
			dx = -dx
		}
		dy := candidate.fromY - here.Y
		if dy < 0 {
			dy = -dy
		}
		distance := max(dx, dy)
		if distance < best {
			best = distance
			jump = candidate
		}
	}
	if jump == nil {
		return false
	}
	if p.Skills().CurrentLevel(game.SkillAgility) < 25 {
		p.SendMessage("You need an Agility level of 25 to jump to this rock.")
		return true
	}
	falls := p81RandInt(10) == 0
	var steps []agility.ObstacleStep
	if here.X != jump.fromX || here.Y != jump.fromY {
		steps = append(steps, agility.WalkStep(
			game.Location{X: jump.fromX, Y: jump.fromY, Z: 0}))
	}
	steps = append(steps,
		agility.SoundStep(2461, 0),
		agility.MoveAnimStep(
			game.Location{X: jump.toX, Y: jump.toY, Z: 0},
			1604, 26, [2]int{47, 59}, 2),
	)
	if falls {
		steps = append(steps,
			agility.AnimStep(767, 0),
			agility.SoundStep(2455, 0),
			agility.WaitStep(2),
			agility.RunStep(func(p *game.Player) {
				if combat := p.GetCombat(); combat != nil &&
					combat.HitQueue() != nil {
					combat.HitQueue().AddPendingDamage(
						[]*game.HitDamage{game.NewHitDamage(
							1+p81RandInt(3), game.HitMaskRed)})
				}
			}),
		)
	} else {
		steps = append(steps, agility.RunStep(func(p *game.Player) {
			p.Skills().AddExperiences(game.SkillAgility, 10)
		}))
	}
	agility.RunObstacle(p, event.Object, steps, true)
	return true
}

// ---- toy boat and map ----

func (g *ghostsAhoy) repairToyBoat(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	if !gahHeld(p, gahModelShip) {
		return true
	}
	for _, itemID := range []int{gahSilk, gahNeedle, gahThread, gahKnife} {
		if !gahHeld(p, itemID) {
			g.boxStatement(p,
				"You need some silk to replace the flag, something to sew it to the boat, and something to cut the flag to the right size.",
				nil)
			return true
		}
	}
	slot := p.Inventory().GetSlotForItemID(gahSilk)
	p81Delete(p, gahModelShip, 1)
	p81Delete(p, gahThread, 1)
	if slot >= 0 {
		p.Inventory().SetItem(slot, game.NewItem(gahRepairedShip, 1))
		p.Inventory().RefreshItems()
	} else {
		p81Delete(p, gahSilk, 1)
		p81Give(p, gahRepairedShip, 1)
	}
	g.boxItem(p, gahRepairedShip,
		"You replace the toy boat's missing flag.", nil)
	return true
}

func (g *ghostsAhoy) useOnToyBoat(event *plugins.PluginItemOnItemEvent) {
	p := event.Player
	pair := map[int]bool{event.UsedItemID: true, event.UsedWithItemID: true}
	if pair[gahModelShip] {
		for _, itemID := range []int{gahSilk, gahNeedle, gahThread, gahKnife} {
			if pair[itemID] {
				event.Handled = true
				g.repairToyBoat(&plugins.PluginItemActionEvent{Player: p})
				return
			}
		}
	}
	if !pair[gahRepairedShip] {
		return
	}
	dye := 0
	if _, ok := gahDyeColours[event.UsedItemID]; ok {
		dye = event.UsedItemID
	} else if _, ok := gahDyeColours[event.UsedWithItemID]; ok {
		dye = event.UsedWithItemID
	}
	if dye == 0 {
		return
	}
	event.Handled = true
	g.dyeToyBoat(p, dye)
}

func (g *ghostsAhoy) dyeToyBoat(p *game.Player, dye int) {
	colour := gahDyeColours[dye]
	apply := func(part int, label string) plugins.PromptCallback {
		return func(p *game.Player, index int, option string) {
			if !gahHeld(p, dye) || !gahHeld(p, gahRepairedShip) {
				return
			}
			p81Delete(p, dye, 1)
			parts := g.toyFlag(p)
			parts[part] = colour
			gahSetFlag(p, gahToyFlagAttr, parts)
			g.boxItem(p, gahRepairedShip,
				"You dye "+label+" "+gahColours[colour]+".", nil)
		}
	}
	g.api.SendMultiChatboxPrompt(p,
		"Which part of the flag do you want to dye?",
		"Top half", apply(0, "the top of the flag"),
		"Bottom half", apply(1, "the bottom of the flag"),
		"Skull emblem", apply(2, "the skull emblem"))
}

func (g *ghostsAhoy) inspectToyBoat(event *plugins.PluginItemActionEvent) bool {
	p := event.Player
	parts := g.toyFlag(p)
	g.boxItem(p, gahRepairedShip,
		"The top of the flag is "+gahColours[parts[0]]+
			". The skull emblem is "+gahColours[parts[2]]+
			". The bottom of the flag is "+gahColours[parts[1]]+".", nil)
	return true
}

func (g *ghostsAhoy) combineScraps(event *plugins.PluginItemOnItemEvent) {
	scraps := []int{gahMapScrap, gahMapScrap2, gahMapScrap3}
	isScrap := func(itemID int) bool {
		for _, scrap := range scraps {
			if scrap == itemID {
				return true
			}
		}
		return false
	}
	if !isScrap(event.UsedItemID) || !isScrap(event.UsedWithItemID) {
		return
	}
	p := event.Player
	event.Handled = true
	for _, scrap := range scraps {
		if !gahHeld(p, scrap) {
			g.boxStatement(p,
				"You don't have all the pieces of the map yet.", nil)
			return
		}
	}
	for _, scrap := range scraps {
		p81Delete(p, scrap, 1)
	}
	p81Give(p, gahTreasureMap, 1)
	g.boxItem(p, gahTreasureMap,
		"You piece the three map scraps together to form a complete map.", nil)
}

// ---- Voyage ----

const (
	gahFadeUID       = (161 << 16) | 1
	gahFadeInterface = 174
	gahFadeCaption   = (174 << 16) | 4
	gahFadeScript    = 948
	gahVoyageFare    = 25
	gahCharosFare    = 10
)

var (
	gahDragontoothLanding = game.Location{X: 3792, Y: 3559, Z: 0}
	gahPhasmatysLanding   = game.Location{X: 3702, Y: 3487, Z: 0}
)

func (g *ghostsAhoy) atDragontooth(p *game.Player) bool {
	at := p.Location()
	return at.Z == 0 && at.X >= 3776 && at.X <= 3812 &&
		at.Y >= 3520 && at.Y <= 3584
}

func (g *ghostsAhoy) voyageFare(p *game.Player) int {
	ring := -1
	if p.Equipment() != nil {
		ring = p.Equipment().ItemAt(game.RingSlot).ID()
	}
	if ring == 6465 || ring == 17756 {
		return gahCharosFare
	}
	return gahVoyageFare
}

func (g *ghostsAhoy) canAffordVoyage(p *game.Player) bool {
	return g.atDragontooth(p) ||
		p.Inventory().GetAmount(gahEctoToken) >= g.voyageFare(p)
}

func (g *ghostsAhoy) fade(p *game.Player, args [5]int, caption string) {
	sender := gahSenderOf(p)
	if sender == nil {
		return
	}
	scriptArgs := make([]protocol.ScriptArg, 5)
	for i, value := range args {
		scriptArgs[i] = protocol.ScriptArgInt(value)
	}
	sender.MountSubInterfaceWithOptions(gahFadeUID, gahFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: gahFadeScript, Args: scriptArgs},
			},
		})
	sender.SendString(caption, gahFadeCaption)
}

// sail sails to the other end; false (nothing taken)
// when the fare can't be paid.
func (g *ghostsAhoy) sail(p *game.Player) bool {
	if _, sailing := g.sailing[p]; sailing {
		return true
	}
	home := g.atDragontooth(p)
	if !home {
		cost := g.voyageFare(p)
		if p.Inventory().GetAmount(gahEctoToken) < cost {
			return false
		}
		p81Delete(p, gahEctoToken, cost)
	}
	landing := gahDragontoothLanding
	caption := "After a long boat trip you arrive at Dragontooth Island."
	if home {
		landing = gahPhasmatysLanding
		caption = "After a long boat trip you return to Port Phasmatys."
	}
	g.sailing[p] = landing
	movement := p.MovementQueue()
	if movement != nil {
		movement.Reset(true)
		movement.SetBlockMovement(true)
	}
	g.fade(p, [5]int{0, 255, 0, 0, 50}, caption)
	ticks := 0
	g.rt.p81Every(p, func() bool {
		ticks++
		if !p.IsRegistered() {
			return false
		}
		if ticks == 4 {
			p81Move(p, landing)
			if !home {
				g.api.EmitCustomEvent("diary:task", map[string]any{
					"player": p, "diary": "morytania",
					"task": "travel-to-dragontooth-isle",
				})
			}
		}
		if ticks == 5 {
			if movement != nil {
				movement.SetBlockMovement(false)
			}
			g.fade(p, [5]int{0, 0, 0, 255, 50}, "")
		}
		if ticks >= 7 {
			if sender := p81SenderOf(p); sender != nil {
				sender.CloseSubInterface(gahFadeUID)
			}
			delete(g.sailing, p)
			if movement != nil {
				movement.SetBlockMovement(false)
			}
			return false
		}
		return true
	})
	return true
}

// voyageLeave lands a logout mid-voyage at the far end.
func (g *ghostsAhoy) voyageLeave(p *game.Player) {
	landing, sailing := g.sailing[p]
	if !sailing {
		return
	}
	delete(g.sailing, p)
	if movement := p.MovementQueue(); movement != nil {
		movement.SetBlockMovement(false)
	}
	if at := p.Location(); at.X != landing.X || at.Y != landing.Y {
		p.SetLocation(landing)
	}
}

// ---- Tomb ----

var gahTombDoorTile = game.Location{X: 3656, Y: 3514, Z: 1}

func (g *ghostsAhoy) nearestDisciple(p *game.Player) *game.NPC {
	at := p.Location()
	var best *game.NPC
	bestDistance := 17
	for _, npc := range p.LocalNPCs() {
		if npc == nil || npc.ContentID() != gahDiscipleNPC {
			continue
		}
		there := npc.Location()
		if there.Z != at.Z {
			continue
		}
		distance := max(abs(there.X-at.X), abs(there.Y-at.Y))
		if distance <= 16 && distance < bestDistance {
			best = npc
			bestDistance = distance
		}
	}
	return best
}

func (g *ghostsAhoy) toggleDoor(payload any) {
	event, ok := payload.(*doors.DoorToggleEvent)
	if !ok || event == nil || event.Handled {
		return
	}
	if event.Location != gahTombDoorTile || event.ObjectID != gahTombDoor {
		return
	}
	p := event.Player
	if g.stateGet(p, gahVarTempleDoor) == 1 {
		return
	}
	event.Handled = true
	disciple := g.nearestDisciple(p)
	g.rt.startTranscriptSelect(p, gahDiscipleNPC, gahPage,
		"robes-of-necrovarus-entering-necrovarus-tomb", disciple,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			for _, step := range steps {
				if step.ID == "8bTImV" {
					return step.Steps
				}
			}
			return nil
		})
}

func (g *ghostsAhoy) keyOnDoor(event *plugins.ItemOnObjectEvent) {
	p := event.Player
	if event.ItemID != gahBoneKey || event.ObjectID != gahTombDoor ||
		event.Location != gahTombDoorTile {
		return
	}
	event.Handled = true
	if g.stateGet(p, gahVarTempleDoor) == 1 {
		p.SendMessage("The door is already unlocked.")
		return
	}
	gahSpam(p, "You unlock the door.")
	g.stateSet(p, gahVarTempleDoor, 1)
}

func (g *ghostsAhoy) openCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != gahCoffin {
		return false
	}
	p := event.Player
	p.SendMessage("The coffin creaks open...")
	gahSound(p, 54)
	g.replaceLoc(event.Object, gahCoffinOpen)
	return true
}

func (g *ghostsAhoy) closeCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != gahCoffinOpen {
		return false
	}
	p := event.Player
	gahSpam(p, "You close the coffin.")
	gahSound(p, 53)
	g.replaceLoc(event.Object, gahCoffin)
	return true
}

func (g *ghostsAhoy) searchCoffin(event *plugins.ObjectInteractionEvent) bool {
	if event.ObjectID != gahCoffinOpen {
		return false
	}
	p := event.Player
	wanted := g.stage(p) >= gahStageCroneHelp && !g.quest.IsComplete(p) &&
		!gahHeld(p, gahRobes) && g.stateGet(p, gahVarGivenRobes) != 1
	if !wanted {
		p.SendMessage("Nothing interesting happens.")
		return true
	}
	p81Give(p, gahRobes, 1)
	g.boxItem(p, gahRobes,
		"You take the Robes of Necrovarus from the remains of his mortal body.",
		func() { p.SendMessage("Nothing interesting happens.") })
	return true
}

// dropBoneKey drops the bone key at the player's feet.
func (g *ghostsAhoy) dropBoneKey(p *game.Player) {
	if game.Hooks.DropGroundItem == nil {
		p81Give(p, gahBoneKey, 1)
		return
	}
	p81Drop(p, gahBoneKey, 1, p.Location())
}

// ---- login/logout and registration ----

func (g *ghostsAhoy) handleLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	g.migrateLegacy(p, gahHeld(p, gahPetitionForm))
	g.stateReplay(p)
	g.rt.refreshQuestList(p, false)
	if sender := p81SenderOf(p); sender != nil {
		sender.SendVarbit(gahQuestVar, g.stage(p))
	}
}

func (g *ghostsAhoy) handleLogout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if lobster := g.lobsters[p]; lobster != nil {
		delete(g.lobsters, p)
		g.api.RemoveNpc(lobster)
	}
	delete(g.windy, p)
	delete(g.games, p)
	g.voyageLeave(p)
}

func (g *ghostsAhoy) shipChest(
	open func(*plugins.ObjectInteractionEvent) bool,
	locked func(*plugins.ObjectInteractionEvent) bool,
) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		if event.ObjectID == gahChestClosed || event.ObjectID == gahChestOpen {
			return open(event)
		}
		if locked != nil && event.ObjectID == gahLockedChest {
			return locked(event)
		}
		return false
	}
}

func gahOnlyID(id int,
	handler func(*plugins.ObjectInteractionEvent) bool,
) plugins.ObjectInteractionHandler {
	return func(event *plugins.ObjectInteractionEvent) bool {
		if event.ObjectID != id {
			return false
		}
		return handler(event)
	}
}

func registerGhostsAhoy(rt *runtime, api *plugins.Api) *ghostsAhoy {
	g := &ghostsAhoy{
		rt: rt, api: api,
		asked:    map[*game.Player]map[*game.NPC]bool{},
		games:    map[*game.Player]*gahRunedraw{},
		lobsters: map[*game.Player]*game.NPC{},
		windy:    map[*game.Player]*gahWind{},
		sailing:  map[*game.Player]game.Location{},
	}
	g.quest = rt.registerQuest(api, QuestDef{
		Key:             "ghosts_ahoy",
		Name:            gahPage,
		VarpID:          gahVarp,
		HasVarp:         true,
		VarbitID:        gahQuestVar,
		HasVarbit:       true,
		StartedValue:    intPtr(gahStageStarted),
		CompletionValue: intPtr(gahStageComplete),
		QuestPoints:     2,
		XPRewards: []XPReward{
			{SkillID: game.SkillPrayer, Amount: 2400, Label: "Prayer"},
		},
		RewardItemID:    intPtr(gahEctophial),
		RewardItemLabel: "An Ectophial",
		OtherRewards:    []string{"Free Port Phasmatys Entry"},
		BuildJournal:    g.buildJournal,
		OnReward: func(p *game.Player, q *Quest, opts CompleteOptions) {
			p.Skills().AddExperiences(game.SkillPrayer, 2400)
		},
	})
	for _, attribute := range gahStateAttrs {
		api.PersistAttribute(attribute, 0)
	}
	api.PersistAttribute(gahToldCroneAttr, 0)
	api.PersistAttribute(gahToyFlagAttr)
	api.PersistAttribute(gahMastFlagAttr)
	for _, key := range gahLegacyKeys {
		api.PersistAttribute(key)
	}

	api.OnNpcDialogueVariant(g.selectVariant)
	api.OnNpcDialogueCondition(g.answerCondition)
	api.OnCustomEvent("npc-dialogue:hook", g.handleStartHook)
	api.OnCustomEvent("npc-dialogue:line", g.handleLine)
	api.OnCustomEvent("npc-dialogue:action", g.handleAction)
	api.OnCustomEvent("npc-dialogue:choice", g.handleChoice)
	api.OnCustomEvent("door:toggle", g.toggleDoor)
	api.OnCustomEvent(game.InterfaceClosedEventName, g.runedrawClosed)
	api.OnAnyNpcInteraction(map[string]plugins.NpcInteractionHandler{
		"Talk-to": g.handleNpcInteraction,
		"Travel":  g.handleNpcInteraction,
	})
	api.OnNpcDeath(g.lobsterDied)
	api.OnItemOnItem(g.handleItemOnItem, nil)
	noted := false
	api.OnItemOnObject(g.handleItemOnObject, &plugins.ItemUseFilter{Noted: &noted})
	api.OnItemActionNamed("Spade", map[string]plugins.ItemActionHandler{
		"Dig": g.dig,
	}, nil)
	api.OnItemActionNamed("Model ship", map[string]plugins.ItemActionHandler{
		"Repair": g.repairToyBoat, "Inspect": g.inspectToyBoat,
	}, nil)
	api.OnItemActionNamed("Treasure map", map[string]plugins.ItemActionHandler{
		"Follow": g.followMap, "Read": g.readMap,
	}, nil)
	api.OnItemActionNamed("Petition form", map[string]plugins.ItemActionHandler{
		"Count": g.countPetition,
	}, nil)
	api.OnObjectInteractionNamed("Closed chest",
		map[string]plugins.ObjectInteractionHandler{
			"Open": g.shipChest(g.openChest, g.openLockedChest),
		})
	api.OnObjectInteractionNamed("Open chest",
		map[string]plugins.ObjectInteractionHandler{
			"Search": g.shipChest(g.searchChest, nil),
			"Close":  g.shipChest(g.closeChest, nil),
		})
	api.OnObjectInteractionNamed("Mast",
		map[string]plugins.ObjectInteractionHandler{
			"Search": gahOnlyID(gahMast, g.searchMast),
		})
	api.OnObjectInteractionNamed("Gangplank",
		map[string]plugins.ObjectInteractionHandler{
			"Cross": func(event *plugins.ObjectInteractionEvent) bool {
				if event.ObjectID != gahGangplankA &&
					event.ObjectID != gahGangplankB {
					return false
				}
				return g.crossGangplank(event)
			},
		})
	api.OnObjectInteractionNamed("Rock",
		map[string]plugins.ObjectInteractionHandler{
			"Jump-To": gahOnlyID(gahRock, g.jumpToRock),
		})
	api.OnObjectInteractionNamed("Coffin",
		map[string]plugins.ObjectInteractionHandler{
			"Open": g.openCoffin, "Search": g.searchCoffin,
			"Close": g.closeCoffin,
		})
	if draw := g.runedrawComponent("runedraw_btn_draw"); draw != 0 {
		api.OnInterfaceActionButton([]int{draw}, g.runedrawDraw)
	}
	if hold := g.runedrawComponent("runedraw_btn_hold"); hold != 0 {
		api.OnInterfaceActionButton([]int{hold}, g.runedrawHold)
	}
	topDeck := gahTopDeck
	api.OnZoneEnter(&topDeck, g.deckEntered)
	api.OnZoneExit(&topDeck, g.deckLeft)
	api.OnPlayerLogin(g.handleLogin)
	api.OnPlayerLogout(g.handleLogout)
	return g
}
