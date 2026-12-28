package quests

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"

	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Demon Slayer (DemonSlayer.Quest.js, 1,340 lines).
// Words come from npc-dialogues.json; this file supplies
// the Aris/Sir Prysin/Captain Rovin/Wizard Traiborn
// variant selectors and prose-condition answers, the
// start vision (Wally at the stone circle: fade, camera,
// ForceMovement charge, incantation lines), the key hunt
// (Traiborn's 25 bones with the wardrobe ritual, Rovin's
// key, Prysin's key down the palace kitchen drain into
// the Varrock sewer), the Silverlight case scene, and
// the owner-only Delrith fight in the stone circle south
// of Varrock (summoning scene, weakened before-death
// banish by incantation, escape-and-return), plus the
// map-square sewer-key re-place and login varbits.
// Registered before Shield of Arrav, which stays last
// among the Varrock-sharing quests.
//
// Named gaps: Go has no player NPC-transformation state
// (appearance.go), so the vision plays untransformed
// where upstream swaps the player to Wally's model; the
// model id is carried on the scene and dropped. The
// session has no exported sendSong/noteSongSent, so the
// vision and Delrith songs go out as the play-song
// packet with the audio:play-song event (the sailing
// trial precedent) and restoreAreaSong degrades to
// nothing: the session resumes area music when its own
// track ends. No ground-item query seam reaches content,
// so the sewer key's placement is tracked locally and
// expires with the stack's despawn delay instead of
// asking the ground-item manager whether it still lies
// there.

const (
	demonVarp                  = 222
	demonVarbit                = 2561
	demonVarbitIncantation     = 2562 // + word index 0..4
	demonVarbitSilverlightCase = 2567
	demonVarbitDrainKey        = 2568
	demonVarbitSummoningSeen   = 2569
	demonVarbitWizardsKilled   = 2572

	demonStageStarted         = 1
	demonStageKeyHunt         = 2
	demonStageCollectingBones = 3
	demonStageTraibornKey     = 28
	demonStageSilverlight     = 29
	demonStageComplete        = 30
	demonBonesRequired        = 25

	arisNPCID           = 11868 // Aris
	arisLegacyNPCID     = 5082  // Aris (legacy cache id, no generated identifier)
	traibornNPCID       = 5081  // Wizard Traiborn
	sirPrysinNPCID      = 5083  // Sir Prysin
	sirPrysin2NPCID     = 5084  // Sir Prysin (holding Silverlight)
	sirPrysin3NPCID     = 12622 // Sir Prysin
	captainRovinNPCID   = 5085  // Captain Rovin
	captainRovin2NPCID  = 12627 // Captain Rovin
	delrithNPCID        = 5079  // Delrith
	weakenedDelrithID   = 5080  // Weakened Delrith
	denathNPCID         = 5091  // Denath
	wallyNPCID          = 5092  // Wally
	darkWizard7NPCID    = 5086  // Dark wizard
	darkWizard8NPCID    = 5087  // Dark wizard
	darkWizard9NPCID    = 5088  // Dark wizard
	demonPage           = "Demon Slayer"
	demonStartHook      = "quest:demon-slayer:start"
	demonRecommendedLvl = 15
	demonJingle         = 152
	demonSongWally      = 196
	demonSongDelrith    = 195

	traibornKeyItemID    = 2399 // Silverlight key (Traiborn's)
	rovinKeyItemID       = 2400 // Silverlight key (Rovin's)
	prysinKeyItemID      = 2401 // Silverlight key (Prysin's, down the drain)
	silverlightItemID    = 2402 // Silverlight
	silverlightDyedID    = 6745 // Silverlight (dyed, Shadow of the Storm)
	darklightItemID      = 6746 // Darklight
	demonBonesItemID     = 526  // Bones
	demonCoinsItemID     = 995  // Coins
	demonBucketOfWaterID = 1929 // Bucket of water
	demonEmptyBucketID   = 1925 // Bucket
	spinachRollItemID    = 1969 // Spinach roll

	palaceDrainObjectID  = 2843  // Drain (no generated identifier)
	drain6ObjectID       = 17423 // Drain
	drain7ObjectID       = 17424 // Drain
	wardrobeObjectID     = 17434 // Wardrobe
	silverlightCaseLocID = 17428 // Silverlight case
	stoneTable2ObjectID  = 17436 // Stone table
	stoneTable3ObjectID  = 17437 // Stone table
	stoneTable4ObjectID  = 17438 // Stone table

	animWallyCharge    = 4603
	animSwordGlint     = 4604
	animChant          = 4617
	animDelrithSummon  = 4623
	animDelrithBanish  = 4624
	animTableExplosion = 4622
	animPourWater      = 827
	animBoneRitual     = 4602
	animOpenCloset     = 536
	animWardrobeGone   = 4600
	animCaseOpens      = 4596
	animPrysinOpens    = 4597
	animPrysinTakes    = 4598
	animPrysinPresents = 4606
	animPrysinHolds    = 4607
	animPrysinGives    = 4608
	graphicGlint       = 778
	graphicBoneRitual  = 777

	soundCoin           = 2976
	soundCut            = 1678
	soundWallyCharge    = 2989
	soundGlint          = 2990
	soundPour           = 2982
	soundPourClink      = 2983
	soundBoneRitual     = 2973
	soundWardrobe       = 2977
	soundCloset         = 52
	soundWardrobeGone   = 2978
	soundCaseKey        = 58
	soundCaseOpens      = 50
	soundSpell          = 188
	soundTableExplosion = 2988
	soundDelrithRising  = 2974
	soundDelrithArrives = 2980
	soundDelrithWeak    = 2985
	soundVortex         = 2981
	soundVortexCloses   = 2986

	demonVisionFadeTicks    = 5
	demonVisionEndFadeTicks = 4
	demonIncantationTicks   = 3
	demonVortexTicks        = 16
	demonWardrobeTicks      = 14
	demonWizardWanderRadius = 5
	demonDelrithWander      = 2
	demonPrysinWander       = 1
	demonWeakenedTicks      = 100

	demonDrainAttr       = "demon_slayer.drain"
	demonIncantationAttr = "demon-slayer:incantation"
	// Temple of the Eye's stage attribute. Its tower
	// stages (6-25) give Traiborn dialogue of their own,
	// so Demon Slayer must not shadow him there.
	templeOfEyeStageAttr = "quest.temple_of_the_eye.stage"
	toteTowerStage       = 60
	toteCompleteStage    = 130

	demonCaseActionID      = "Y03t9O"
	demonDrainVariant      = "searching-the-drain-near-the-palace-kitchen"
	demonRovinKeyMessage   = "E0eUno"
	demonSpinachMessage    = "OZH22x"
	demonBonesSomeMessage  = "Sq4znF"
	demonBonesLastMessage  = "yjBusJ"
	demonTraibornKeyMsg    = "o1N_Vv"
	demonSilverlightMsg    = "AFDEAH"
	demonCompleteAction    = "WId-ED"
	demonSellSilverlight   = "p5BVZ5"
	demonLostSilverlight   = "VlRPCO"
	demonVisionAction      = "OzuYrk"
	demonSummonAction      = "xjQ9zZ"
	demonBonesChoiceText   = "i'll get the bones for you."
	demonTalkQuestText     = "talk about demon slayer"
	demonLastBonesVariant  = "getting-the-key-from-traiborn-returning-with-the-last-of-the-bones-to-traiborn"
	demonAllKeysVariant    = "getting-the-key-from-traiborn-returning-to-sir-prysin-with-all-the-keys"
	demonFinalBattle       = "the-final-battle"
	demonNoSilverlightVar  = "the-final-battle-attempting-to-attack-delrith-without-silverlight"
	demonAtmosphericVarbit = 16110 // option_camera_effect_atmospherics_disabled
)

// The stone circle south of Varrock where Delrith is
// summoned (owner-only fight).
var (
	demonWizardsTile    = game.Location{X: 3227, Y: 3367, Z: 0}
	demonDenathTile     = game.Location{X: 3229, Y: 3368, Z: 0}
	demonDenathExitTile = game.Location{X: 3239, Y: 3368, Z: 0}
	demonStoneTableTile = game.Location{X: 3227, Y: 3369, Z: 0}
	demonWardrobeTile   = game.Location{X: 3111, Y: 3163, Z: 1}
	demonCaseTile       = game.Location{X: 3204, Y: 3469, Z: 0}
	demonCaseApproach   = game.Location{X: 3204, Y: 3470, Z: 0}
	demonCaseFaceTile   = game.Location{X: 3204, Y: 3468, Z: 0}
	demonSewerKeyTile   = game.Location{X: 3227, Y: 9898, Z: 0}
	demonVisionTile     = game.Location{X: 3225, Y: 3371, Z: 0}
	demonVisionCharge   = game.Location{X: 3225, Y: 3363, Z: 0}
	demonBanishTile     = game.Location{X: 3226, Y: 3368, Z: 0}
	demonSummoners      = []struct {
		id, x, y, faceX, faceY int
	}{
		{darkWizard7NPCID, 3226, 3371, 3228, 3369},
		{darkWizard8NPCID, 3229, 3371, 3227, 3369},
		{darkWizard9NPCID, 3226, 3368, 3228, 3370},
		{denathNPCID, 3229, 3368, 3227, 3370},
	}
	demonPrysinIDs    = map[int]bool{sirPrysinNPCID: true, sirPrysin2NPCID: true, sirPrysin3NPCID: true}
	demonRovinIDs     = map[int]bool{captainRovinNPCID: true, captainRovin2NPCID: true}
	demonDrainIDs     = map[int]bool{palaceDrainObjectID: true, drain6ObjectID: true, drain7ObjectID: true}
	silverlightForms  = []int{silverlightItemID, silverlightDyedID, darklightItemID}
	demonWaterVessels = map[int]int{
		demonBucketOfWaterID: demonEmptyBucketID,
		1937:                 1935, // Jug of water -> Jug
		1921:                 1923, // Bowl of water -> Bowl
		227:                  229,  // Vial of water -> Vial
	}
	demonIncantation   = []string{"Carlem", "Aber", "Camerinthum", "Purchai", "Gabindo"}
	demonWordPattern   = regexp.MustCompile(`\[word (\d)\]`)
	demonSummonerHeads = map[string]struct {
		npcID, expression int
	}{
		"Dark wizards": {darkWizard8NPCID, 567}, // chathap1
		"Dark wizard":  {darkWizard7NPCID, 571}, // chatshock1
	}
)

// demonSender is the session surface the quest sends
// through (PacketSender).
type demonSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendString(text string, uid int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendInterfaceRemoval()
	SendJingle(id, delay int)
	SendSound(soundID, volume, delay int)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	CloseSubInterface(targetUID int)
	SendCameraMoveTo(x, y, height int, motion protocol.CameraMotion)
	SendCameraLookAt(x, y, height int, motion protocol.CameraMotion)
	SendCameraReset()
	SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency int)
	SendPacket(packet []byte)
}

func demonSenderOf(p *game.Player) demonSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(demonSender)
	return sender
}

// demonScene is one DemonSceneArea: the vision (vision
// true) or the Delrith fight arena, a private area over
// the stone circle.
type demonScene struct {
	owner      *game.Player
	vision     bool
	area       *game.PrivateArea
	returnTile game.Location
	// model is the Wally transformation the vision plays
	// under; dropped, as Go has no player transformation
	// state (see the file header).
	model    int
	running  *bool
	keepFade bool
}

// demonFight is one owner's Delrith encounter.
type demonFight struct {
	arena     *game.PrivateArea
	actors    []*game.NPC
	summoning bool
	delrith   *game.NPC
	weakened  *game.NPC
	// weakenedTicksLeft counts the weakened form's
	// remaining ticks before he slips away;
	// weakenedExpiry false is the TS undefined expiry
	// (the correct incantation was spoken).
	weakenedTicksLeft int
	weakenedExpiry    bool
	banished          bool
	wizardsKilled     int
}

// demonSlayer is the quest content state; the maps are
// the TS WeakMaps/WeakSets.
type demonSlayer struct {
	rt    *runtime
	api   *plugins.Api
	quest *Quest

	encounters    map[*game.Player]*demonFight
	escaped       map[*game.Player]bool
	visions       map[*game.Player]*demonScene
	prysinsAtCase map[*game.NPC]bool
	// sewerPlaced tracks a placed sewer key per player
	// until its despawn (see the file header).
	sewerPlaced map[*game.Player]*sewerKeyToken
	// circle is the public stone circle; its leave is
	// what clears escaped.
	circle *game.Area
}

type sewerKeyToken struct{ player *game.Player }

// later runs fn after ticks, keyed for cancellation
// (the TS SceneTask on TaskManager).
func (d *demonSlayer) later(key any, ticks int, fn func()) {
	tasks := d.rt.taskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

func (d *demonSlayer) cancelTasks(key any) {
	if tasks := d.rt.taskManager(); tasks != nil {
		tasks.CancelTasks(key)
	}
}

// fade is the cutscene fade: interface 174 driven by
// clientscript 948.
func (d *demonSlayer) fade(player *game.Player, out bool) {
	sender := demonSenderOf(player)
	if sender == nil {
		return
	}
	args := []protocol.ScriptArg{
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(0),
		protocol.ScriptArgInt(0), protocol.ScriptArgInt(255),
		protocol.ScriptArgInt(50),
	}
	if out {
		args[1] = protocol.ScriptArgInt(255)
		args[3] = protocol.ScriptArgInt(0)
	}
	sender.MountSubInterfaceWithOptions(sceneFadeUID, sceneFadeInterface, 1,
		protocol.WidgetOpenSubOptions{
			PostScripts: []protocol.WidgetScript{
				{ScriptID: sceneFadeScript, Args: args},
			},
		})
}

func demonBlankChatbox(player *game.Player) {
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	game.SendStatementDialogue(player, "", false)
}

// sendSong is PacketSender.sendSong: the play-song
// packet and the audio:play-song event (see the file
// header for the session gap).
func (d *demonSlayer) sendSong(player *game.Player, trackID int) {
	if sender := demonSenderOf(player); sender != nil {
		sender.SendPacket(protocol.EncodePlaySong(trackID, protocol.SongFadeDefaults))
	}
	d.rt.emitEvent("audio:play-song", map[string]any{"player": player, "trackId": trackID})
}

// restoreAreaSong re-sends the area's own track. The Go
// session owns area tracks and exposes no content
// accessor, so this degrades to nothing (see the file
// header).
func (d *demonSlayer) restoreAreaSong(player *game.Player) {}

// cameraShake is CameraShake.send(sender,
// "atmospheric", ...): the atmospheric master varbit
// gates it inline; a stopping shake always sends.
func demonCameraShake(player *game.Player, slot, randomAmplitude, sineAmplitude, sineFrequency int) {
	sender := demonSenderOf(player)
	if sender == nil {
		return
	}
	stopping := randomAmplitude == 0 && sineAmplitude == 0
	if stopping || sender.GetVarbit(demonAtmosphericVarbit) != 1 {
		sender.SendCameraShake(slot, randomAmplitude, sineAmplitude, sineFrequency)
	}
}

func demonCamera(player *game.Player, move bool, x, y, height, rate, rate2 int) {
	sender := demonSenderOf(player)
	if sender == nil {
		return
	}
	motion := protocol.CameraMotionRates(rate, rate2, false)
	if move {
		sender.SendCameraMoveTo(x, y, height, motion)
	} else {
		sender.SendCameraLookAt(x, y, height, motion)
	}
}

func demonSound(player *game.Player, soundID, delay int) {
	if sender := demonSenderOf(player); sender != nil {
		sender.SendSound(soundID, 1, delay)
	}
}

// setSceneControls takes or returns movement, targeting
// and the minimap/cutscene varbits.
func demonSetSceneControls(player *game.Player, active bool) {
	if queue := player.MovementQueue(); queue != nil {
		queue.SetBlockMovement(active)
	}
	if combat := player.GetCombat(); combat != nil {
		combat.SetUntargetable(active)
	}
	if sender := demonSenderOf(player); sender != nil {
		minimap := 0
		if active {
			minimap = 2
		}
		sender.SendVarbit(6719, minimap)
		cutscene := 0
		if active {
			cutscene = 1
		}
		sender.SendVarbit(12393, cutscene)
	}
}

// newDemonScene builds a DemonSceneArea over the stone
// circle, wiring its canTeleport/canAttack/process/
// postLeave hooks.
func (d *demonSlayer) newDemonScene(player *game.Player, vision bool) *demonScene {
	area := game.NewPrivateArea([]game.Boundary{
		game.NewBoundary(3216, 3240, 3352, 3384, 0),
	})
	scene := &demonScene{
		owner: player, vision: vision, area: area,
		returnTile: player.Location(),
	}
	no := false
	area.CanTeleportHook = func(p *game.Player, limit int, destination any) *bool {
		return &no
	}
	area.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		fight := d.encounters[scene.owner]
		if scene.vision || (fight != nil && fight.summoning) {
			return &no
		}
		// Live: combat stops when Delrith weakens; he is
		// banished by the incantation alone.
		if fight != nil && fight.weakened != nil &&
			(attacker.AsNPC() == fight.weakened || target.AsNPC() == fight.weakened) {
			return &no
		}
		if attacker.AsPlayer() == scene.owner && target.AsNPC() != nil &&
			target.AsNPC().ContentID() == delrithNPCID &&
			!demonSilverlightEquipped(scene.owner) {
			d.rt.startTranscript(scene.owner, arisNPCID, demonPage, demonNoSilverlightVar, nil)
			return &no
		}
		return nil
	}
	area.ProcessHook = func(actor game.AreaActor) {
		if !scene.vision && actor != nil && actor.AsPlayer() == scene.owner {
			d.handlePlayerProcess(scene.owner)
		}
	}
	prevPostLeave := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == scene.owner {
			scene.owner.SetArea(nil)
			if scene.vision {
				d.endVision(scene.owner)
			} else {
				d.clearDemonEncounter(scene.owner)
			}
			demonSetSceneControls(scene.owner, false)
			if !scene.vision {
				if sender := demonSenderOf(scene.owner); sender != nil {
					sender.SendCameraReset()
				}
				d.restoreAreaSong(scene.owner)
			}
		}
		if prevPostLeave != nil {
			prevPostLeave(actor, logout)
		}
	}
	return scene
}

// startVision plays Aris's vision of Wally banishing
// Delrith; the quest starts as it closes.
func (d *demonSlayer) startVision(player *game.Player) {
	if d.visions[player] != nil {
		return
	}
	scene := d.newDemonScene(player, true)
	d.visions[player] = scene
	demonSetSceneControls(player, true)
	demonBlankChatbox(player)
	d.fade(player, true)
	d.later(scene, demonVisionFadeTicks, func() {
		scene.area.Enter(player)
		game.MovePlayerTo(player, demonVisionTile)
		scene.model = wallyNPCID
		d.sendSong(player, demonSongWally)
		demonCamera(player, true, 3227, 3369, 300, 232, 232)
		demonCamera(player, false, 3229, 3367, 250, 232, 232)
		demonCameraShake(player, 1, 0, 10, 10)
		demonCameraShake(player, 3, 0, 90, 1)
		demonSound(player, soundCut, 0)
		d.fade(player, false)
		d.resumeVision(player, "Wally managed to arrive at the stone circle just as Delrith was summoned by a cult of chaos druids...")
	})
}

// closeVision is the vision's closing fade; the map
// returns under the black and the quest starts a tick
// later.
func (d *demonSlayer) closeVision(player *game.Player) {
	scene := d.visions[player]
	demonBlankChatbox(player)
	d.fade(player, true)
	d.later(scene, demonVisionEndFadeTicks, func() {
		if scene != nil {
			scene.keepFade = true
		}
		d.endVision(player)
		d.later(player, 1, func() {
			if !player.IsRegistered() {
				return
			}
			d.startQuest(player)
			d.fade(player, false)
			d.restoreAreaSong(player)
			d.resumeVision(player, "Delrith will come forth from the stone circle again.")
		})
	})
}

func (d *demonSlayer) endVision(player *game.Player) {
	scene := d.visions[player]
	if scene == nil {
		return
	}
	delete(d.visions, player)
	d.cancelTasks(scene)
	if scene.running != nil {
		player.SetRunning(*scene.running)
	}
	scene.model = -1
	player.SetForceMovement(nil)
	player.PerformAnimation(-1, 0)
	demonSetSceneControls(player, false)
	if sender := demonSenderOf(player); sender != nil {
		sender.SendCameraReset()
		if !scene.keepFade {
			sender.CloseSubInterface(sceneFadeUID)
		}
	}
	if player.Area() == scene.area.Area {
		scene.area.Leave(player, false)
	}
	game.MovePlayerTo(player, scene.returnTile)
	scene.area.Destroy()
}

// resumeVision replays the starting variant from the
// anchor line (inclusive, as upstream's transcriptTail).
func (d *demonSlayer) resumeVision(player *game.Player, text string) {
	d.rt.startTranscriptSelect(player, arisNPCID, demonPage, "starting-demon-slayer", nil,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if tail := demonTranscriptTail(steps, text); tail != nil {
				return tail
			}
			return []definition.DialogueStep{}
		})
}

// demonTranscriptTail returns the steps from the anchor
// step on, searching nested bodies and option branches
// (transcriptTail).
func demonTranscriptTail(steps []definition.DialogueStep, text string) []definition.DialogueStep {
	for i := range steps {
		step := steps[i]
		if step.Text == text || step.NPCText == text || step.PlayerText == text {
			return steps[i:]
		}
		for _, option := range step.Options {
			if tail := demonTranscriptTail(option.Steps, text); tail != nil {
				return tail
			}
		}
		if tail := demonTranscriptTail(step.Steps, text); tail != nil {
			return tail
		}
	}
	return nil
}

func demonHasItem(player *game.Player, itemID int) bool {
	return player.Inventory() != nil && player.Inventory().GetAmount(itemID) > 0
}

func demonBankHasItem(player *game.Player, itemID int) bool {
	for tab := 0; tab < player.BankCount(); tab++ {
		if bank := player.Bank(tab); bank != nil && bank.GetAmount(itemID) > 0 {
			return true
		}
	}
	return false
}

// demonOwnsItem is inventory, bank or equipment
// (Silverlight is a weapon, so can be wielded).
func demonOwnsItem(player *game.Player, itemID int) bool {
	if demonHasItem(player, itemID) || demonBankHasItem(player, itemID) {
		return true
	}
	if player.Equipment() != nil {
		for _, item := range player.Equipment().Items() {
			if item.ID() == itemID {
				return true
			}
		}
	}
	return false
}

// demonOwnsSilverlight reports whether the player has
// the sword in any form; Sir Prysin replaces it only
// when they have it in none.
func demonOwnsSilverlight(player *game.Player) bool {
	for _, itemID := range silverlightForms {
		if demonOwnsItem(player, itemID) {
			return true
		}
	}
	return false
}

func demonSilverlightEquipped(player *game.Player) bool {
	if player.Equipment() == nil {
		return false
	}
	for _, item := range player.Equipment().Items() {
		if item.ID() == silverlightItemID {
			return true
		}
	}
	return false
}

// incantationOrder is the player's shuffled word order,
// generated and saved on first read; a malformed saved
// value regenerates, as upstream.
func (d *demonSlayer) incantationOrder(player *game.Player) []int {
	order, ok := demonIncantationValue(player.GetAttribute(demonIncantationAttr))
	if !ok {
		order = make([]int, len(demonIncantation))
		for i := range order {
			order[i] = i
		}
		for i := len(order) - 1; i > 0; i-- {
			other := rand.Intn(i + 1)
			order[i], order[other] = order[other], order[i]
		}
		value := make([]any, len(order))
		for i, word := range order {
			value[i] = word
		}
		player.SetAttribute(demonIncantationAttr, value)
	}
	return order
}

func demonIncantationValue(raw any) ([]int, bool) {
	var values []int
	switch saved := raw.(type) {
	case []int:
		values = saved
	case []any:
		for _, entry := range saved {
			word, ok := demonAttrWord(entry)
			if !ok {
				return nil, false
			}
			values = append(values, word)
		}
	default:
		return nil, false
	}
	if len(values) != len(demonIncantation) {
		return nil, false
	}
	seen := make(map[int]bool, len(values))
	for _, word := range values {
		if word < 0 || word >= len(demonIncantation) || seen[word] {
			return nil, false
		}
		seen[word] = true
	}
	return values, true
}

func demonAttrWord(raw any) (int, bool) {
	switch value := raw.(type) {
	case int:
		return value, true
	case float64:
		if value == float64(int(value)) {
			return int(value), true
		}
	}
	return 0, false
}

func (d *demonSlayer) sendIncantation(player *game.Player) {
	sender := demonSenderOf(player)
	if sender == nil {
		return
	}
	for index, word := range d.incantationOrder(player) {
		sender.SendVarbit(demonVarbitIncantation+index, word)
	}
}

func demonHasAllKeys(player *game.Player) bool {
	return demonHasItem(player, traibornKeyItemID) &&
		demonHasItem(player, rovinKeyItemID) &&
		demonHasItem(player, prysinKeyItemID)
}

func demonCarriedKeyCount(player *game.Player) int {
	count := 0
	for _, itemID := range []int{traibornKeyItemID, rovinKeyItemID, prysinKeyItemID} {
		if demonHasItem(player, itemID) {
			count++
		}
	}
	return count
}

// Preserve saved legacy values: 0/1 unflushed, 2
// flushed, 3 collected. The client varbit uses 0
// unflushed, 1 flushed, 2 collected.
func demonDrainState(player *game.Player) int {
	return attrInt(player.GetAttribute(demonDrainAttr))
}

func demonSetDrainState(player *game.Player, value int) {
	player.SetAttribute(demonDrainAttr, value)
	if sender := demonSenderOf(player); sender != nil {
		wire := value - 1
		if wire < 0 {
			wire = 0
		}
		if wire > 2 {
			wire = 2
		}
		sender.SendVarbit(demonVarbitDrainKey, wire)
	}
}

func demonInSewer(player *game.Player) bool {
	at := player.Location()
	return abs(at.X-demonSewerKeyTile.X) <= 64 && abs(at.Y-demonSewerKeyTile.Y) <= 64
}

// ensureSewerKey re-places the owner's key in the sewer
// while it lies there flushed and uncollected: ground
// items despawn after ~3 minutes, so it is re-placed
// whenever they are in the sewer and it is missing (the
// drain stage itself is persisted on the player).
func (d *demonSlayer) ensureSewerKey(player *game.Player) {
	if demonDrainState(player) != 2 {
		return
	}
	if demonHasItem(player, prysinKeyItemID) || demonBankHasItem(player, prysinKeyItemID) {
		return
	}
	if !demonInSewer(player) {
		return
	}
	if d.sewerPlaced[player] != nil {
		return
	}
	if game.Hooks.DropGroundItem == nil {
		return
	}
	game.Hooks.DropGroundItem(game.NewItem(prysinKeyItemID, 1), demonSewerKeyTile, player)
	token := &sewerKeyToken{player: player}
	d.sewerPlaced[player] = token
	d.later(token, game.DespawnDelay, func() {
		if d.sewerPlaced[player] == token {
			delete(d.sewerPlaced, player)
		}
	})
}

func (d *demonSlayer) journal(player *game.Player, q *Quest, stage int, row *Row) []string {
	if stage == 0 {
		return []string{
			"I can start this quest by speaking to <col=800000>Aris</col> in the",
			"<col=800000>tent in Varrock's main square</col>.",
			"",
			"I must be able to defeat an apocalyptic demon!",
		}
	}
	history := []string{
		"<str>I spoke to Aris in Varrock Square, who saw my future.</str>",
		"<str>It involved killing Delrith, who almost destroyed Varrock.</str>",
	}
	if stage < demonStageKeyHunt {
		return append(history,
			"",
			"To defeat <col=800000>Delrith</col> I need the magical sword",
			"<col=800000>Silverlight</col>. I should speak to <col=800000>Sir Prysin</col> in Varrock Palace.")
	}
	if stage < demonStageSilverlight {
		lines := append(history,
			"",
			"Sir Prysin needs three keys before he can give me Silverlight.")
		if demonHasItem(player, prysinKeyItemID) {
			lines = append(lines, "<str>I have recovered Sir Prysin's key.</str>")
		} else {
			lines = append(lines, "His key was dropped down the palace kitchen drain.")
		}
		if demonHasItem(player, rovinKeyItemID) {
			lines = append(lines, "<str>I have Captain Rovin's key.</str>")
		} else {
			lines = append(lines, "Captain Rovin has another key in Varrock Palace.")
		}
		if demonHasItem(player, traibornKeyItemID) {
			lines = append(lines, "<str>I have Wizard Traiborn's key.</str>")
		} else if stage >= demonStageCollectingBones && stage <= demonStageTraibornKey {
			given := stage - demonStageCollectingBones
			remaining := demonBonesRequired - given
			if remaining < 0 {
				remaining = 0
			}
			lines = append(lines,
				fmt.Sprintf("Wizard Traiborn still needs %d sets of bones.", remaining))
		} else {
			lines = append(lines, "Wizard Traiborn has the third key at the Wizards' Tower.")
		}
		if demonHasAllKeys(player) {
			lines = append(lines, "", "I should take all three keys back to Sir Prysin.")
		}
		return lines
	}
	if stage == demonStageSilverlight {
		return append(history,
			"<str>I reclaimed Silverlight from Sir Prysin.</str>",
			"",
			"I should go to the stone circle south of Varrock and destroy",
			"<col=800000>Delrith</col> while wielding <col=800000>Silverlight</col>.")
	}
	return append(history,
		"<str>I reclaimed Silverlight from Sir Prysin.</str>",
		"<str>I used it and Aris's incantation to banish Delrith.</str>",
		"",
		"<col=ff0000>QUEST COMPLETE!</col>")
}

// templeOfTheEyeUsesTraiborn reports whether Temple of
// the Eye is in progress and using Traiborn (its tower
// stages: 6 brief, 7 apprentices, 8-25 riddle solved,
// on the saved 60..130 scale).
func demonTempleUsesTraiborn(player *game.Player) bool {
	stage := attrInt(player.GetAttribute(templeOfEyeStageAttr))
	return stage >= toteTowerStage && stage < toteCompleteStage
}

func demonVariant(page, variant string) *plugins.NpcDialogueVariantChoice {
	return plugins.DialogueVariantOnPage(page, variant)
}

// selectVariant picks which transcript each quest NPC
// plays, by quest stage / keys carried.
func (d *demonSlayer) selectVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx == nil || ctx.Player == nil {
		return nil
	}
	player, npcID := ctx.Player, ctx.NpcID
	stage := d.quest.GetStage(player)

	if npcID == arisNPCID || npcID == arisLegacyNPCID {
		switch {
		case stage >= demonStageComplete:
			return demonVariant("Aris", "after-demon-slayer")
		case stage >= demonStageSilverlight:
			return demonVariant(demonPage, "getting-the-key-from-traiborn-aris-after-acquiring-the-sword")
		case stage >= demonStageKeyHunt:
			return demonVariant(demonPage, "getting-the-key-from-traiborn-after-talking-to-sir-prysin")
		case stage >= demonStageStarted:
			return demonVariant(demonPage, "starting-demon-slayer-aris-after-starting-the-quest")
		default:
			return demonVariant(demonPage, "starting-demon-slayer")
		}
	}

	if demonPrysinIDs[npcID] {
		switch {
		case stage >= demonStageComplete:
			return demonVariant("Sir Prysin", "standard-dialogue")
		case stage >= demonStageSilverlight:
			return demonVariant(demonPage, "getting-the-key-from-traiborn-talking-to-sir-prysin-before-fighting-delrith")
		case stage >= demonStageKeyHunt:
			if demonHasAllKeys(player) {
				return demonVariant(demonPage, demonAllKeysVariant)
			}
			switch demonCarriedKeyCount(player) {
			case 0:
				return demonVariant(demonPage, "sir-prysin-talking-to-sir-prysin-again-before-getting-keys")
			case 1:
				return demonVariant(demonPage, "sir-prysin-returning-to-sir-prysin-with-one-key")
			default:
				return demonVariant(demonPage, "sir-prysin-talking-to-sir-prysin-with-two-keys")
			}
		default:
			return demonVariant(demonPage, "sir-prysin")
		}
	}

	if demonRovinIDs[npcID] {
		if stage >= demonStageKeyHunt && stage < demonStageSilverlight &&
			demonHasItem(player, rovinKeyItemID) {
			return demonVariant(demonPage, "getting-the-key-from-captain-rovin-talking-to-captain-rovin-again-after-obtaining-the-key")
		}
		return demonVariant(demonPage, "getting-the-key-from-captain-rovin")
	}

	if npcID == traibornNPCID {
		if stage == demonStageTraibornKey && !demonHasItem(player, traibornKeyItemID) &&
			!demonBankHasItem(player, traibornKeyItemID) {
			return demonVariant(demonPage, "getting-the-key-from-traiborn-traiborn-after-losing-the-key")
		}
		if stage >= demonStageCollectingBones && stage < demonStageTraibornKey {
			needed := demonBonesRequired - (stage - demonStageCollectingBones)
			available := needed
			if carried := player.Inventory().GetAmount(demonBonesItemID); carried < available {
				available = carried
			}
			switch {
			case available <= 0:
				return demonVariant(demonPage, "getting-the-key-from-traiborn-returning-with-no-bones-to-traiborn")
			case available >= needed:
				return demonVariant(demonPage, demonLastBonesVariant)
			default:
				return demonVariant(demonPage, "getting-the-key-from-traiborn-returning-with-some-bones-to-traiborn")
			}
		}
		if stage == demonStageTraibornKey {
			return demonVariant(demonPage, "getting-the-key-from-traiborn-traiborn-after-obtaining-the-key")
		}
		if stage == demonStageKeyHunt {
			return demonVariant(demonPage, "getting-the-key-from-traiborn")
		}
		// Stage 0/1 and stage >= Silverlight: generic
		// wizard talk, unless Temple of the Eye is in
		// progress and using Traiborn for its own quest.
		if demonTempleUsesTraiborn(player) {
			return nil
		}
		return demonVariant("Wizard Traiborn", "standard-dialogue")
	}

	// Only reachable if the human adds these ids to
	// npc-dialogue-index.json.
	if npcID == weakenedDelrithID {
		return demonVariant(demonPage, "the-final-battle-after-lowering-delrith-s-hitpoints-to-0")
	}
	if npcID == delrithNPCID {
		return demonVariant(demonPage, demonFinalBattle)
	}
	return nil
}

// answerCondition answers the transcript's prose
// conditions.
func (d *demonSlayer) answerCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	player, npcID := event.Player, event.NpcID
	value := strings.ToLower(event.Text)
	answer := func(v bool) *bool { return &v }
	coins := 0
	if player.Inventory() != nil {
		coins = player.Inventory().GetAmount(demonCoinsItemID)
	}

	if npcID == arisNPCID || npcID == arisLegacyNPCID {
		if strings.Contains(value, "doesn't have any money") {
			return answer(coins < 1)
		}
		return nil
	}

	if demonPrysinIDs[npcID] {
		switch {
		case strings.Contains(value, "keys from traiborn and rovin"):
			return answer(demonHasItem(player, traibornKeyItemID) && demonHasItem(player, rovinKeyItemID))
		case strings.Contains(value, "keys from rovin and the drain"):
			return answer(demonHasItem(player, rovinKeyItemID) && demonHasItem(player, prysinKeyItemID))
		case strings.Contains(value, "keys from traiborn and the drain"):
			return answer(demonHasItem(player, traibornKeyItemID) && demonHasItem(player, prysinKeyItemID))
		case strings.Contains(value, "key from captain rovin"):
			return answer(demonHasItem(player, rovinKeyItemID))
		case strings.Contains(value, "key from wizard traiborn"):
			return answer(demonHasItem(player, traibornKeyItemID))
		case strings.Contains(value, "key from the drain"):
			return answer(demonHasItem(player, prysinKeyItemID))
		case strings.Contains(value, "does not have silverlight"):
			return answer(!demonOwnsSilverlight(player))
		case strings.Contains(value, "has silverlight"):
			return answer(demonOwnsSilverlight(player))
		case strings.Contains(value, "does not have at least 500 coins"):
			return answer(coins < 500)
		case strings.Contains(value, "at least 500 coins"):
			return answer(coins >= 500 && !player.Inventory().IsFull())
		case strings.Contains(value, "lacks sufficient inventory space"):
			return answer(player.Inventory().IsFull())
		}
		return nil
	}

	if demonRovinIDs[npcID] {
		if strings.Contains(value, "key in their inventory") {
			return answer(demonHasItem(player, rovinKeyItemID))
		}
		if strings.Contains(value, "key in their bank") {
			return answer(demonBankHasItem(player, rovinKeyItemID))
		}
		return nil
	}
	return nil
}

// handleDialogueLine renders the dump's wiki
// placeholders and choreographs the vision, the bone
// ritual and the summoning lines.
func (d *demonSlayer) handleDialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, text := event.Player, event.NPCID, event.Text
	if text == "Okay, here you go." && (npcID == arisNPCID || npcID == arisLegacyNPCID) &&
		d.quest.GetStage(player) == 0 {
		event.After = func() { demonPayAris(player) }
	}
	if text == "I gave the other to the wizard Traiborn." && demonPrysinIDs[npcID] {
		event.After = func() {
			if stage := d.quest.GetStage(player); stage >= demonStageStarted && stage < demonStageKeyHunt {
				d.quest.SetStage(player, demonStageKeyHunt)
			}
		}
	}
	if strings.HasPrefix(text, "Wings of dark and colour too") && npcID == traibornNPCID {
		d.playBoneRitual(event)
	}
	if scene := d.visions[player]; scene != nil {
		switch {
		case text == "Die, foul demon!":
			event.Before = func() {
				running := player.IsRunning()
				scene.running = &running
				game.MovePlayerTo(player, demonVisionCharge)
				player.SetRunning(true)
				demonSound(player, soundCut, 0)
				force := game.NewForceMovementTask(player, 2, &game.ForceMovement{
					Start: demonVisionCharge, Delta: game.Location{X: 2, Y: 4, Z: 0},
					Speed: 0, ReverseSpeed: 60, Direction: 0, Animation: 824,
				})
				if tasks := d.rt.taskManager(); tasks != nil {
					tasks.Schedule(force.Task())
				}
				d.later(scene, 4, func() {
					if queue := player.MovementQueue(); queue != nil {
						queue.SetBlockMovement(true)
					}
					player.PerformAnimation(animWallyCharge, 0)
					demonSound(player, soundWallyCharge, 10)
				})
				demonCamera(player, false, 3227, 3367, 200, 2, 10)
				demonCamera(player, false, 3227, 3367, 100, 1, 10)
				demonCameraShake(player, 3, 0, 0, 0)
				if manager := player.GetDialogueManager(); manager != nil {
					manager.Reset()
				}
				game.NewNpcDialogue(0, wallyNPCID, text).Send(player)
				if sender := demonSenderOf(player); sender != nil {
					continueUID := (231 << 16) | 5
					sender.SendString("", continueUID)
					sender.SendInterfaceFlagsRange(continueUID, -1, -1, 0)
				}
				d.later(scene, 8, func() {
					if d.visions[player] == scene {
						d.resumeVision(player, "Now, what was that incantation again?")
					}
				})
			}
		case text == "Now, what was that incantation again?":
			event.Before = func() {
				demonCamera(player, true, 3227, 3369, 100, 2, 10)
				demonCameraShake(player, 1, 0, 10, 5)
				demonCameraShake(player, 3, 0, 2, 50)
				demonSound(player, soundCut, 0)
			}
		case text == "[word 1]... [word 2]... [word 3]... [word 4]... [word 5]!":
			event.After = func() {
				demonBlankChatbox(player)
				d.fade(player, true)
				d.later(scene, 4, func() {
					if d.visions[player] == scene {
						d.resumeVision(player, "I am the greatest demon slayer EVER!")
					}
				})
			}
		case text == "I am the greatest demon slayer EVER!":
			event.Before = func() {
				if sender := demonSenderOf(player); sender != nil {
					sender.CloseSubInterface(sceneFadeUID)
					sender.SendJingle(demonJingle, 0)
				}
				player.PerformAnimation(animSwordGlint, 0)
				player.PerformGraphic(graphicGlint, 0, 0)
				demonSound(player, soundCut, 0)
				demonSound(player, soundGlint, 0)
				demonCameraShake(player, 1, 0, 0, 0)
				demonCameraShake(player, 3, 0, 0, 0)
				demonCamera(player, true, 3225, 3363, 500, 232, 232)
				demonCamera(player, false, 3227, 3367, 200, 232, 232)
			}
		case strings.HasPrefix(text, "By reciting the correct magical incantation"):
			event.After = func() { d.closeVision(player) }
		}
	}
	// Capture 1843: the summoners' lines show the young
	// dark wizards' chatheads (the cache's first "Dark
	// wizard" has none).
	if head, ok := demonSummonerHeads[event.Step.Speaker]; ok {
		speakerID, expression := head.npcID, head.expression
		event.SpeakerID = &speakerID
		event.Expression = &expression
	}
	if fight := d.encounters[player]; fight != nil && fight.summoning {
		switch {
		case text == "Arise, Delrith!":
			// All four summoners chant the group line
			// overhead too.
			event.Before = func() {
				for _, actor := range fight.actors {
					actor.ForceChat(text)
				}
			}
		case strings.HasPrefix(text, "Ha ha ha! At last you are free"):
			event.Before = func() {
				for _, actor := range fight.actors {
					actor.PerformAnimation(-1, 0)
					face := demonWizardsTile
					actor.SetPositionToFace(&face)
				}
				if fight.delrith != nil {
					face := demonDenathTile
					fight.delrith.SetPositionToFace(&face)
				}
			}
		case text == "Who's that?":
			event.Before = func() {
				for _, actor := range fight.actors {
					if actor.ContentID() != denathNPCID {
						face := player.Location()
						actor.SetPositionToFace(&face)
					}
				}
			}
		case strings.HasPrefix(text, "I've got to get out of here"):
			// Capture 1843: Denath walks off east, the
			// young wizards spread out and the first one
			// attacks the player at once, whatever their
			// level.
			event.Before = func() {
				demonCamera(player, true, 3226, 3383, 1000, 1, 1)
				if len(fight.actors) > 0 {
					if queue := fight.actors[len(fight.actors)-1].MovementQueue(); queue != nil {
						queue.AddSteps(demonDenathExitTile)
					}
				}
			}
			event.After = func() { d.endSummoning(player, fight) }
		}
	}
	if npcID == traibornNPCID && strings.Contains(text, "[25-X]") {
		stage := d.quest.GetStage(player)
		remaining := demonBonesRequired - (stage - demonStageCollectingBones)
		if remaining < 0 {
			remaining = 0
		}
		event.Text = strings.Replace(text, "[25-X]", fmt.Sprint(remaining), 1)
		return
	}
	if (npcID == arisNPCID || npcID == arisLegacyNPCID) && strings.Contains(text, "[word") {
		d.sendIncantation(player)
		order := d.incantationOrder(player)
		event.Text = demonWordPattern.ReplaceAllStringFunc(text, func(match string) string {
			index := int(match[len(match)-2] - '0')
			if index < 1 || index > len(order) {
				return match
			}
			return demonIncantation[order[index-1]]
		})
	}
}

// handleDialogueChoice runs the option choices that
// carry no action id in the dump but gate quest state.
func (d *demonSlayer) handleDialogueChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.Player == nil || event.NPCID != traibornNPCID {
		return
	}
	player := event.Player
	text := strings.ToLower(event.Option)
	if text == demonBonesChoiceText {
		if stage := d.quest.GetStage(player); stage >= demonStageKeyHunt && stage < demonStageCollectingBones {
			d.quest.SetStage(player, demonStageCollectingBones)
		}
		return
	}
	if strings.Contains(text, demonTalkQuestText) {
		if d.quest.GetStage(player) == demonStageTraibornKey &&
			!demonHasItem(player, traibornKeyItemID) && !demonBankHasItem(player, traibornKeyItemID) {
			d.quest.SetStage(player, demonStageCollectingBones)
		}
	}
}

// handleDialogueHook runs the "Demon Slayer is
// started." slug; the reading cost 1 coin.
func (d *demonSlayer) handleDialogueHook(payload any) {
	event, ok := payload.(*game.NpcDialogueHookEvent)
	if !ok || event == nil || event.Player == nil || event.Hook != demonStartHook {
		return
	}
	if event.NPCID != arisNPCID && event.NPCID != arisLegacyNPCID {
		return
	}
	d.endVision(event.Player)
	d.startQuest(event.Player)
}

func (d *demonSlayer) startQuest(player *game.Player) {
	if d.quest.GetStage(player) >= demonStageStarted {
		return
	}
	d.quest.SetStage(player, demonStageStarted)
	d.sendIncantation(player)
	player.SendMessage("You've started a new quest: <col=0ab0ff>Demon Slayer</col>")
}

// demonPayAris takes the coin as the player finishes
// saying "Okay, here you go." (capture 1723).
func demonPayAris(player *game.Player) {
	if !demonHasItem(player, demonCoinsItemID) {
		return
	}
	player.Inventory().DeleteNumber(demonCoinsItemID, 1)
	demonSound(player, soundCoin, 0)
}

func (d *demonSlayer) warnBeforeStart(payload any) {
	event, ok := payload.(*game.NpcDialogueMenuEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if strings.Contains(event.Prompt, "Start the Demon Slayer quest") &&
		event.Player.Skills().CombatLevel() < demonRecommendedLvl {
		event.Warning = fmt.Sprintf(
			"Before starting this quest, be aware that your combat level is lower than the recommended level of %d.",
			demonRecommendedLvl)
	}
}

// demonAnimateObject plays a loc animation for the
// player (GameObject.performAnimation).
func demonAnimateObject(player *game.Player, object *game.GameObject, animation int) {
	if sender := demonSenderOf(player); sender != nil && object != nil {
		loc := object.Location()
		sender.SendPacket(protocol.EncodeLocAnim(object.ID(), loc.X, loc.Y, loc.Z,
			object.Type(), object.Face(), animation))
	}
}

// playBoneRitual is Traiborn's ritual: the wardrobe
// appears as he chants, and he hands the key over 4
// ticks after Continue.
func (d *demonSlayer) playBoneRitual(event *game.NpcDialogueLineEvent) {
	player, npc := event.Player, event.NPC
	wardrobe := game.NewGameObject(wardrobeObjectID, demonWardrobeTile, 11, 3, nil)
	event.Before = func() {
		if npc != nil {
			face := demonWardrobeTile
			npc.SetPositionToFace(&face)
			npc.PerformAnimation(animBoneRitual, 0)
			npc.PerformGraphic(graphicBoneRitual, 0, 0)
		}
		if manager := d.api.GetObjectManager(); manager != nil {
			manager.Register(wardrobe, true)
		}
		demonSound(player, soundBoneRitual, 0)
	}
	event.After = func() {
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		demonSound(player, soundWardrobe, 0)
		if sender := demonSenderOf(player); sender != nil {
			sender.SendInterfaceRemoval()
		}
		d.later(wardrobe, 2, func() {
			if npc != nil {
				npc.PerformAnimation(animOpenCloset, 0)
			}
			demonSound(player, soundCloset, 0)
		})
		d.later(wardrobe, 4, func() {
			demonAnimateObject(player, wardrobe, animWardrobeGone)
			if npc != nil {
				npc.SetMobileInteraction(&player.Mobile)
			}
			demonSound(player, soundWardrobeGone, 0)
			if !player.IsRegistered() {
				return
			}
			d.rt.startTranscriptSelect(player, traibornNPCID, demonPage, demonLastBonesVariant, npc,
				func(steps []definition.DialogueStep) []definition.DialogueStep {
					if tail := demonTranscriptTail(steps, "Traiborn hands you a key."); tail != nil {
						return tail
					}
					return []definition.DialogueStep{}
				})
		})
		d.later(wardrobe, demonWardrobeTicks, func() {
			if manager := d.api.GetObjectManager(); manager != nil {
				manager.Deregister(wardrobe, true)
			}
		})
	}
}

// playSilverlightCase walks Prysin to the case, opens
// it and presents the sword (capture 1843). False when
// the scene cannot play and the transcript line stands.
func (d *demonSlayer) playSilverlightCase(event *game.NpcDialogueActionEvent) bool {
	player, npc, npcID := event.Player, event.NPC, event.NPCID
	if npc == nil || !demonHasAllKeys(player) || demonOwnsItem(player, silverlightItemID) ||
		d.prysinsAtCase[npc] {
		return false
	}
	d.prysinsAtCase[npc] = true
	scene := &struct{ npc *game.NPC }{npc: npc}
	if manager := player.GetDialogueManager(); manager != nil {
		manager.Reset()
	}
	if sender := demonSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	if queue := player.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.SetBlockMovement(true)
	}
	if coordinator := npc.MovementCoordinator(); coordinator != nil {
		coordinator.SetRadius(0)
	}
	npc.SetMobileInteraction(nil)
	if queue := npc.MovementQueue(); queue != nil {
		queue.Reset(true)
		queue.AddSteps(demonCaseApproach)
	}
	d.later(scene, 2, func() {
		npc.SetLocation(demonCaseTile)
		npc.NeedsPlacement = true
		game.MovePlayerTo(player, demonCaseApproach)
	})
	d.later(scene, 3, func() {
		face := demonCaseFaceTile
		npc.SetPositionToFace(&face)
		player.SetPositionToFace(&face)
	})
	d.later(scene, 4, func() {
		npc.PerformAnimation(animPrysinOpens, 19)
		demonSound(player, soundCaseKey, 19)
	})
	d.later(scene, 9, func() {
		demonAnimateObject(player,
			game.NewGameObject(silverlightCaseLocID, demonCaseTile, 4, 3, nil), animCaseOpens)
		demonSound(player, soundCaseOpens, 0)
	})
	d.later(scene, 12, func() {
		if sender := demonSenderOf(player); sender != nil {
			sender.SendVarbit(demonVarbitSilverlightCase, 1)
		}
		npc.SetNpcTransformationID(sirPrysin2NPCID)
		npc.PerformAnimation(animPrysinTakes, 0)
	})
	d.later(scene, 15, func() {
		npc.SetMobileInteraction(&player.Mobile)
		npc.PerformAnimation(animPrysinPresents, 0)
	})
	d.later(scene, 16, func() {
		npc.PerformAnimation(animPrysinHolds, 0)
	})
	d.later(scene, 17, func() {
		delete(d.prysinsAtCase, npc)
		npc.SetNpcTransformationID(-1)
		npc.PerformAnimation(animPrysinGives, 0)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(demonPrysinWander)
		}
		if queue := player.MovementQueue(); queue != nil {
			queue.SetBlockMovement(false)
		}
		if !player.IsRegistered() {
			return
		}
		d.rt.startTranscriptSelect(player, npcID, demonPage, demonAllKeysVariant, npc,
			func(steps []definition.DialogueStep) []definition.DialogueStep {
				if tail := demonTranscriptTail(steps, "Sir Prysin hands you a very shiny sword."); tail != nil {
					return tail
				}
				return []definition.DialogueStep{}
			})
	})
	return true
}

// handleDialogueAction runs the key and bone hand-overs
// keyed off the transcript's message/action ids, the
// vision and summoning triggers, and completion.
func (d *demonSlayer) handleDialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player, npcID, stepID := event.Player, event.NPCID, event.StepID
	if stepID == demonVisionAction && (npcID == arisNPCID || npcID == arisLegacyNPCID) {
		d.startVision(player)
		event.Handled = true
		return
	}
	if stepID == demonSummonAction {
		if fight := d.encounters[player]; fight != nil && fight.summoning {
			d.summonDelrith(player)
			event.Handled = true
			if manager := player.GetDialogueManager(); manager != nil {
				manager.StartDialogues(game.NewDialogueChainBuilder().Add(
					game.NewActionDialogue(0, game.DialogueActionFunc(func() {
						game.SendStatementDialogue(player, "The wizards cast an evil spell...", false)
					})).WithSelfAdvancing(true)))
			}
			summoning := d.encounters[player]
			d.later(summoning, 14, func() {
				if d.encounters[player] == summoning && summoning.summoning {
					d.rt.startTranscriptSelect(player, denathNPCID, demonPage, demonFinalBattle, nil,
						func(steps []definition.DialogueStep) []definition.DialogueStep {
							if len(steps) <= 4 {
								return []definition.DialogueStep{}
							}
							return steps[4:]
						})
				}
			})
			return
		}
	}
	if stepID == demonRovinKeyMessage && demonRovinIDs[npcID] {
		stage := d.quest.GetStage(player)
		if !demonHasItem(player, rovinKeyItemID) && !demonBankHasItem(player, rovinKeyItemID) &&
			stage >= demonStageKeyHunt && stage < demonStageSilverlight &&
			!player.Inventory().IsFull() {
			player.Inventory().Adds(rovinKeyItemID, 1)
			event.Box = &game.NpcDialogueBox{Items: []int{rovinKeyItemID}}
		} else {
			event.Handled = true
		}
		return
	}

	if npcID == traibornNPCID {
		switch stepID {
		case demonSpinachMessage:
			if !player.Inventory().IsFull() {
				player.Inventory().Adds(spinachRollItemID, 1)
			}
			// Leave the transcript's own message to play.
		case demonBonesSomeMessage, demonBonesLastMessage:
			stage := d.quest.GetStage(player)
			if stage < demonStageCollectingBones || stage >= demonStageTraibornKey {
				event.Handled = true
				return
			}
			needed := demonBonesRequired - (stage - demonStageCollectingBones)
			available := needed
			if carried := player.Inventory().GetAmount(demonBonesItemID); carried < available {
				available = carried
			}
			if available <= 0 {
				event.Handled = true
				return
			}
			player.Inventory().DeleteNumber(demonBonesItemID, available)
			d.quest.SetStage(player, stage+available)
			plural := "s"
			if available == 1 {
				plural = ""
			}
			event.Text = fmt.Sprintf("You give Traiborn %d set%s of bones.", available, plural)
			event.Box = &game.NpcDialogueBox{Statement: true}
			event.Handled = true
		case demonTraibornKeyMsg:
			stage := d.quest.GetStage(player)
			if !demonHasItem(player, traibornKeyItemID) && !demonBankHasItem(player, traibornKeyItemID) &&
				stage >= demonStageTraibornKey && !player.Inventory().IsFull() {
				player.Inventory().Adds(traibornKeyItemID, 1)
				event.Box = &game.NpcDialogueBox{Items: []int{traibornKeyItemID}}
			}
			// Leave "Traiborn hands you a key." to play.
		}
		return
	}

	if demonPrysinIDs[npcID] {
		switch stepID {
		case demonCaseActionID:
			if d.playSilverlightCase(event) {
				event.Handled = true
			}
		case demonSilverlightMsg:
			if !demonOwnsSilverlight(player) && demonHasAllKeys(player) {
				player.Inventory().DeleteNumber(traibornKeyItemID, 1)
				player.Inventory().DeleteNumber(rovinKeyItemID, 1)
				player.Inventory().DeleteNumber(prysinKeyItemID, 1)
				player.Inventory().Adds(silverlightItemID, 1)
				d.quest.SetStage(player, demonStageSilverlight)
				if sender := demonSenderOf(player); sender != nil {
					sender.SendVarbit(demonVarbitSilverlightCase, 1)
				}
				player.PerformAnimation(animSwordGlint, 0)
				player.PerformGraphic(graphicGlint, 0, 0)
				demonSound(player, soundGlint, 0)
				demonSetDrainState(player, 3)
				event.Box = &game.NpcDialogueBox{Items: []int{silverlightItemID}}
			}
			// Leave the transcript's own message to play.
		case demonSellSilverlight:
			if player.Inventory().GetAmount(demonCoinsItemID) >= 500 &&
				!demonOwnsSilverlight(player) && !player.Inventory().IsFull() {
				player.Inventory().DeleteNumber(demonCoinsItemID, 500)
				player.Inventory().Adds(silverlightItemID, 1)
			}
			event.Handled = true
		}
		return
	}

	if stepID == demonCompleteAction {
		if npcID == weakenedDelrithID {
			if fight := d.encounters[player]; fight != nil && fight.weakened != nil &&
				d.quest.GetStage(player) == demonStageSilverlight {
				d.clearDemonEncounter(player)
				d.quest.Complete(player, CompleteOptions{})
			}
		}
		event.Handled = true
		event.End = true
	}
}

// handBonesToTraiborn routes bones used on Traiborn
// into the returning-with-bones conversation.
func (d *demonSlayer) handBonesToTraiborn(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.ItemID != demonBonesItemID ||
		event.NpcID != traibornNPCID {
		return
	}
	stage := d.quest.GetStage(event.Player)
	if stage < demonStageCollectingBones || stage >= demonStageTraibornKey {
		return
	}
	choice := d.selectVariant(&plugins.NpcDialogueContext{
		Player: event.Player, NPC: event.Target, NpcID: traibornNPCID,
	})
	if choice == nil {
		return
	}
	event.Handled = true
	d.rt.startTranscriptSelect(event.Player, traibornNPCID, choice.Page, choice.Variant, event.Target,
		func(steps []definition.DialogueStep) []definition.DialogueStep {
			if len(steps) < 2 || len(steps[1].Options) == 0 ||
				len(steps[1].Options[0].Steps) < 1 {
				return []definition.DialogueStep{}
			}
			return steps[1].Options[0].Steps[1:]
		})
}

// restoreSilverlightCondition gives Silverlight back on
// the lost-Silverlight branch of the pre-fight dialogue.
func (d *demonSlayer) restoreSilverlightCondition(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil ||
		!demonPrysinIDs[event.NPCID] || event.StepID != demonLostSilverlight {
		return
	}
	player := event.Player
	if demonOwnsSilverlight(player) || player.Inventory().IsFull() {
		return
	}
	player.Inventory().Adds(silverlightItemID, 1)
	if d.quest.GetStage(player) < demonStageSilverlight {
		d.quest.SetStage(player, demonStageSilverlight)
	}
	player.SendMessage("Sir Prysin returns Silverlight.")
}

// searchDrain searches the palace kitchen drain.
func (d *demonSlayer) searchDrain(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil || !demonDrainIDs[event.ObjectID] {
		return false
	}
	if d.keyIsInDrain(event.Player) {
		d.rt.startTranscript(event.Player, arisNPCID, demonPage, demonDrainVariant, nil)
	} else {
		event.Player.SendMessage("Nothing interesting seems to have been dropped down here today.")
	}
	return true
}

// keyIsInDrain reports whether Prysin's key still lies
// in the drain: outside the quest, and once washed
// down, the drain holds nothing.
func (d *demonSlayer) keyIsInDrain(player *game.Player) bool {
	stage := d.quest.GetStage(player)
	return stage >= demonStageKeyHunt && stage < demonStageSilverlight &&
		demonDrainState(player) != 2 &&
		!demonHasItem(player, prysinKeyItemID) && !demonBankHasItem(player, prysinKeyItemID)
}

// pourWaterOnDrain pours a vessel of water down the
// drain, washing the key into the sewer.
func (d *demonSlayer) pourWaterOnDrain(event *plugins.ItemOnObjectEvent) {
	if event == nil || event.Player == nil || !demonDrainIDs[event.ObjectID] {
		return
	}
	emptyContainer, ok := demonWaterVessels[event.ItemID]
	if !ok {
		return
	}
	player := event.Player
	if d.quest.GetStage(player) >= demonStageSilverlight {
		player.SendMessage("There is no reason to pour water there.")
		event.Handled = true
		return
	}
	if player.Inventory().GetAmount(event.ItemID) <= 0 {
		return
	}
	player.Inventory().DeleteNumber(event.ItemID, 1)
	player.Inventory().Adds(emptyContainer, 1)
	player.SendMessage("You pour the liquid down the drain.")
	player.PerformAnimation(animPourWater, 0)
	demonSound(player, soundPour, 0)
	demonSound(player, soundPourClink, 0)
	event.Handled = true
	if !d.keyIsInDrain(player) {
		return
	}
	demonSetDrainState(player, 2)
	d.ensureSewerKey(player)
	d.rt.startTranscript(player, arisNPCID, demonPage,
		"searching-the-drain-near-the-palace-kitchen-pouring-water-in-the-drain", nil)
}

// handlePlayerProcess drives the weakened expiry and
// the summoning, from the circle's and the arena's
// per-tick process.
func (d *demonSlayer) handlePlayerProcess(player *game.Player) {
	if player == nil || player.IsBot {
		return
	}
	if fight := d.encounters[player]; fight != nil && fight.weakened != nil && fight.weakenedExpiry {
		fight.weakenedTicksLeft--
		if fight.weakenedTicksLeft <= 0 {
			// Taken too long: Delrith is gone until the
			// player leaves the circle and comes back.
			// The fight's private scene reaches past the
			// circle; a player outside it has already
			// left. One inside is put straight back in
			// the circle, so the exit that clears the
			// mark is the one seen.
			inCircle := demonInDelrithZone(player.Location())
			d.clearDemonEncounter(player)
			if inCircle && d.circle != nil {
				d.escaped[player] = true
				d.circle.Enter(player)
				player.SetArea(d.circle)
			}
			return
		}
	}
	d.ensureDelrith(player)
}

func demonInDelrithZone(at game.Location) bool {
	return at.Z == 0 && at.X >= 3220 && at.X <= 3235 && at.Y >= 3362 && at.Y <= 3377
}

// ensureDelrith summons Delrith in the stone circle
// once the player has Silverlight obtained (stage
// Silverlight). The fight is owner-only: the spawned
// NPCs are hidden from, and never aggressive to, anyone
// but their owner.
func (d *demonSlayer) ensureDelrith(player *game.Player) {
	if player == nil || player.IsBot || d.quest.GetStage(player) != demonStageSilverlight {
		return
	}
	if d.escaped[player] {
		return
	}
	if fight := d.encounters[player]; fight != nil {
		if fight.summoning || fight.delrith != nil || fight.weakened != nil || fight.banished {
			return
		}
		d.summonDelrith(player)
		return
	}
	scene := d.newDemonScene(player, false)
	scene.area.Enter(player)
	fight := &demonFight{arena: scene.area, summoning: true}
	d.encounters[player] = fight
	demonSetSceneControls(player, true)
	for _, summoner := range demonSummoners {
		actor := d.api.SpawnNpc(summoner.id,
			game.Location{X: summoner.x, Y: summoner.y, Z: 0}, player)
		if actor == nil {
			continue
		}
		actor.SetOwnerOnly(true)
		if coordinator := actor.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(0)
		}
		scene.area.Enter(actor)
		face := game.Location{X: summoner.faceX, Y: summoner.faceY, Z: 0}
		actor.SetPositionToFace(&face)
		actor.PerformAnimation(animChant, 0)
		fight.actors = append(fight.actors, actor)
	}
	d.sendSong(player, demonSongDelrith)
	demonCamera(player, true, 3224, 3376, 475, 232, 232)
	demonCamera(player, false, 3227, 3369, 300, 232, 232)
	demonCamera(player, true, 3231, 3376, 475, 1, 1)
	d.rt.startTranscript(player, denathNPCID, demonPage, demonFinalBattle, nil)
}

// summonDelrith plays the table explosion and raises
// Delrith on the stone table.
func (d *demonSlayer) summonDelrith(player *game.Player) {
	fight := d.encounters[player]
	if fight == nil || fight.delrith != nil || fight.weakened != nil {
		return
	}
	if fight.summoning {
		placeTable := func(id int) *game.GameObject {
			table := game.NewGameObject(id, demonStoneTableTile, 10, 0, fight.arena)
			if manager := d.api.GetObjectManager(); manager != nil {
				manager.Register(table, true)
			}
			return table
		}
		table := placeTable(stoneTable2ObjectID)
		d.later(fight, 1, func() { demonAnimateObject(player, table, animTableExplosion) })
		d.later(fight, 6, func() { placeTable(stoneTable3ObjectID) })
		d.later(fight, 11, func() { placeTable(stoneTable4ObjectID) })
	}
	spawn := func() {
		if d.encounters[player] != fight || fight.delrith != nil || fight.weakened != nil {
			return
		}
		npc := d.api.SpawnNpc(delrithNPCID, demonStoneTableTile, player)
		if npc == nil {
			return
		}
		npc.SetOwnerOnly(true)
		if coordinator := npc.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(demonDelrithWander)
		}
		if fight.arena != nil {
			fight.arena.Enter(npc)
		}
		fight.delrith = npc
		npc.PerformAnimation(animDelrithSummon, 0)
	}
	if !fight.summoning {
		spawn()
		return
	}
	demonSound(player, soundSpell, 0)
	demonSound(player, soundTableExplosion, 0)
	demonCamera(player, false, 3227, 3369, 100, 232, 232)
	demonCamera(player, true, 3227, 3365, 500, 232, 232)
	d.later(fight, 2, func() { demonCameraShake(player, 0, 15, 0, 0) })
	d.later(fight, 3, func() { demonCameraShake(player, 0, 0, 0, 0) })
	d.later(fight, 6, func() {
		spawn()
		demonSound(player, soundDelrithRising, 10)
		demonSound(player, soundDelrithArrives, 0)
		demonCamera(player, false, 3227, 3369, 400, 1, 1)
	})
	// Live: Delrith walks off the altar to 3227,3367
	// before "Who's that?". He rises on the 2x2 table,
	// whose clipping blocks every step his 2x2 footprint
	// takes, so these two steps go over it, as an NPC
	// walks the map without collision.
	d.later(fight, 12, func() {
		if fight.delrith == nil {
			return
		}
		if queue := fight.delrith.MovementQueue(); queue != nil {
			queue.SetIgnoreClipping(true)
			queue.AddSteps(game.Location{X: 3227, Y: 3368, Z: 0})
		}
	})
	d.later(fight, 15, func() {
		if fight.delrith != nil {
			if queue := fight.delrith.MovementQueue(); queue != nil {
				queue.SetIgnoreClipping(false)
			}
		}
	})
	d.later(fight, 13, func() {
		if fight.delrith != nil {
			if queue := fight.delrith.MovementQueue(); queue != nil {
				queue.AddSteps(demonWizardsTile)
			}
		}
		demonCamera(player, true, 3226, 3375, 500, 232, 232)
		demonCamera(player, false, 3227, 3367, 300, 232, 232)
	})
}

// endSummoning loosens the young wizards up; Denath
// keeps walking off and the first wizard turns on the
// player (capture 1843).
func (d *demonSlayer) endSummoning(player *game.Player, fight *demonFight) {
	fight.summoning = false
	d.cancelTasks(fight)
	wizards := fight.actors
	if len(wizards) > 0 {
		wizards = wizards[:len(wizards)-1]
	}
	for _, wizard := range wizards {
		if coordinator := wizard.MovementCoordinator(); coordinator != nil {
			coordinator.SetRadius(demonWizardWanderRadius)
		}
	}
	if len(wizards) > 0 {
		if combat := wizards[0].GetCombat(); combat != nil {
			combat.Attack(&player.Mobile)
		}
	}
	if sender := demonSenderOf(player); sender != nil {
		sender.SendVarbit(demonVarbitSummoningSeen, 1)
		sender.SendCameraReset()
	}
	demonSetSceneControls(player, false)
}

// spawnWeakenedDelrith swaps the beaten Delrith into
// his weakened form and asks for the incantation.
func (d *demonSlayer) spawnWeakenedDelrith(player *game.Player, npc *game.NPC) {
	fight := d.encounters[player]
	demonSound(player, soundDelrithWeak, 0)
	npc.SetNpcTransformationID(weakenedDelrithID)
	npc.SetHitpoints(1)
	if combat := npc.GetCombat(); combat != nil {
		combat.Reset()
	}
	if combat := player.GetCombat(); combat != nil {
		combat.Reset()
	}
	fight.delrith = nil
	fight.weakened = npc
	fight.weakenedTicksLeft = demonWeakenedTicks
	fight.weakenedExpiry = true
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewPlayerDialogue(0, "Now what was that incantation again?")).
			Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
				d.promptIncantation(player, npc, nil)
			}))))
	}
}

func (d *demonSlayer) clearDemonEncounter(player *game.Player) {
	fight := d.encounters[player]
	if fight == nil {
		return
	}
	delete(d.encounters, player)
	d.cancelTasks(fight)
	if fight.delrith != nil {
		d.api.RemoveNpc(fight.delrith)
	}
	if fight.weakened != nil {
		d.api.RemoveNpc(fight.weakened)
	}
	for _, actor := range fight.actors {
		d.api.RemoveNpc(actor)
	}
	if fight.arena != nil && player.Area() == fight.arena.Area {
		fight.arena.Leave(player, false)
	}
	demonSetSceneControls(player, false)
}

// handleDelrithBeforeDeath keeps Delrith from dying:
// killing him swaps in the weakened form to be
// banished, and a hit already on its way to the
// weakened form leaves him at 1 hitpoint. Dark wizard
// deaths count toward the varbit.
func (d *demonSlayer) handleDelrithBeforeDeath(event *plugins.NpcBeforeDeathEvent) {
	if event == nil || event.NPC == nil {
		return
	}
	npc := event.NPC
	owner := npc.Owner()
	if owner == nil || d.quest.GetStage(owner) != demonStageSilverlight {
		return
	}
	fight := d.encounters[owner]
	if fight == nil {
		return
	}
	for _, actor := range fight.actors {
		if actor == npc {
			fight.wizardsKilled++
			if sender := demonSenderOf(owner); sender != nil {
				sender.SendVarbit(demonVarbitWizardsKilled, fight.wizardsKilled)
			}
			return
		}
	}
	if fight.weakened == npc {
		npc.SetHitpoints(1)
		event.PreventDeath = true
		return
	}
	if npc.ContentID() != delrithNPCID || fight.delrith != npc {
		return
	}
	d.spawnWeakenedDelrith(owner, npc)
	event.PreventDeath = true
}

// chooseIncantation banishes Delrith on the correct
// word order; the wrong one collapses the vortex and
// restores him.
func (d *demonSlayer) chooseIncantation(player *game.Player, npc *game.NPC, selected []string) {
	fight := d.encounters[player]
	if fight == nil || fight.weakened != npc {
		return
	}
	order := d.incantationOrder(player)
	correct := len(selected) == len(order)
	for index, word := range selected {
		if !correct || word != demonIncantation[order[index]] {
			correct = false
			break
		}
	}
	if correct {
		fight.weakenedExpiry = false
		fight.banished = true
		demonSetSceneControls(player, true)
		npc.PerformAnimation(animDelrithBanish, 0)
		demonSound(player, soundVortex, 10)
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		game.SendStatementDialogue(player, "Delrith is sucked into the vortex...", false)
		d.later(fight, demonVortexTicks, func() {
			d.api.RemoveNpc(npc)
			fight.weakened = nil
			if sender := demonSenderOf(player); sender != nil {
				sender.SendVarbit(demonVarbitSummoningSeen, 0)
			}
			demonSound(player, soundVortexCloses, 0)
			if manager := player.GetDialogueManager(); manager != nil {
				manager.StartDialogues(game.NewDialogueChainBuilder().
					Add(game.NewStatementDialogue(0, "...back into the dark dimension from which he came.")).
					Add(game.NewActionDialogue(1, game.DialogueActionFunc(func() {
						d.finishBanishment(player)
					}))))
			}
		})
		return
	}
	if manager := player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, "The vortex collapses. That was the wrong incantation.")))
	}
	npc.SetNpcTransformationID(-1)
	npc.SetHitpoints(npc.Definition().Hitpoints())
	fight.weakened = nil
	fight.delrith = npc
}

func (d *demonSlayer) finishBanishment(player *game.Player) {
	d.clearDemonEncounter(player)
	game.MovePlayerTo(player, demonBanishTile)
	player.PerformAnimation(animSwordGlint, 0)
	player.PerformGraphic(graphicGlint, 0, 0)
	demonSound(player, soundGlint, 0)
	d.quest.Complete(player, CompleteOptions{})
}

// banishWeakenedDelrith is the weakened form's Banish
// option.
func (d *demonSlayer) banishWeakenedDelrith(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.Player.IsBot {
		return true
	}
	fight := d.encounters[event.Player]
	if fight == nil || fight.weakened != event.NPC {
		return true
	}
	d.promptIncantation(event.Player, event.NPC, nil)
	return true
}

func (d *demonSlayer) promptIncantation(player *game.Player, npc *game.NPC, selected []string) {
	fight := d.encounters[player]
	if fight == nil || fight.weakened != npc {
		return
	}
	if len(selected) == len(demonIncantation) {
		d.chooseIncantation(player, npc, selected)
		return
	}
	pairs := make([]any, 0, len(demonIncantation)*2)
	for _, word := range demonIncantation {
		word := word
		pairs = append(pairs, word, plugins.PromptCallback(
			func(p *game.Player, optionIndex int, optionText string) {
				d.sayIncantationWord(player, npc, append(append([]string(nil), selected...), word))
			}))
	}
	d.api.SendMultiChatboxPrompt(player, "Select a word", pairs...)
}

// sayIncantationWord speaks a picked word: a tick after
// it is picked the player says it overhead and in a
// chatbox with no Continue; the next "Select a word",
// or the vortex after the last, comes three ticks
// after that (capture 1843).
func (d *demonSlayer) sayIncantationWord(player *game.Player, npc *game.NPC, selected []string) {
	fight := d.encounters[player]
	if fight == nil || fight.weakened != npc {
		return
	}
	spoken := selected[len(selected)-1]
	if len(selected) == len(demonIncantation) {
		spoken += "!"
	} else {
		spoken += "..."
	}
	if sender := demonSenderOf(player); sender != nil {
		sender.SendInterfaceRemoval()
	}
	d.later(fight, 1, func() {
		player.ForceChat(spoken)
		if manager := player.GetDialogueManager(); manager != nil {
			manager.Reset()
		}
		game.NewPlayerDialogue(0, spoken).Send(player)
		if sender := demonSenderOf(player); sender != nil {
			continueUID := (217 << 16) | 5
			sender.SendString("", continueUID)
			sender.SendInterfaceFlagsRange(continueUID, -1, -1, 0)
		}
		d.later(fight, demonIncantationTicks, func() {
			d.promptIncantation(player, npc, selected)
		})
	})
}

func (d *demonSlayer) handleLogout(event *plugins.PlayerLogoutEvent) {
	if event == nil || event.Player == nil {
		return
	}
	d.endVision(event.Player)
	d.clearDemonEncounter(event.Player)
	delete(d.escaped, event.Player)
}

// handleSewerKeyPickup marks Prysin's key collected
// when it is picked up in the sewer.
func (d *demonSlayer) handleSewerKeyPickup(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil || event.GroundItem == nil {
		return
	}
	if event.GroundItem.ItemID != prysinKeyItemID || event.Player.Inventory().IsFull() {
		return
	}
	if event.GroundItem.Position != demonSewerKeyTile {
		return
	}
	demonSetDrainState(event.Player, 3)
	delete(d.sewerPlaced, event.Player)
	if manager := event.Player.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewItemStatementDialogue(0, prysinKeyItemID, "You pick up an old rusty key.")))
	}
}

func (d *demonSlayer) handleMapSquareChange(event *plugins.PlayerMapSquareChangeEvent) {
	if event == nil || event.Player == nil {
		return
	}
	d.ensureSewerKey(event.Player)
}

func (d *demonSlayer) handleLogin(event *plugins.PlayerLoginEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	d.rt.refreshQuestList(player, false)
	d.ensureSewerKey(player)
	if player.GetAttribute(demonIncantationAttr) != nil {
		d.sendIncantation(player)
	}
	if sender := demonSenderOf(player); sender != nil {
		wire := demonDrainState(player) - 1
		if wire < 0 {
			wire = 0
		}
		if wire > 2 {
			wire = 2
		}
		sender.SendVarbit(demonVarbitDrainKey, wire)
		caseWire := 0
		if d.quest.GetStage(player) >= demonStageSilverlight {
			caseWire = 1
		}
		sender.SendVarbit(demonVarbitSilverlightCase, caseWire)
	}
}

// registerDemonSlayer wires the quest (the upstream
// register order: quest, attributes, dialogue, item on
// NPC, ground pickup, circle area, before-death,
// Banish, drain, login/logout, map-square).
func registerDemonSlayer(rt *runtime, api *plugins.Api) *demonSlayer {
	d := &demonSlayer{
		rt: rt, api: api,
		encounters:    make(map[*game.Player]*demonFight),
		escaped:       make(map[*game.Player]bool),
		visions:       make(map[*game.Player]*demonScene),
		prysinsAtCase: make(map[*game.NPC]bool),
		sewerPlaced:   make(map[*game.Player]*sewerKeyToken),
	}
	rt.demonSlayer = d
	scrollItem := silverlightItemID
	jingle := demonJingle
	d.quest = rt.registerQuest(api, QuestDef{
		Key:       "demon_slayer",
		Name:      "Demon Slayer",
		VarpID:    demonVarp,
		HasVarp:   true,
		VarbitID:  demonVarbit,
		HasVarbit: true,
		VarbitValue: func(stage int, p *game.Player) int {
			if stage >= demonStageComplete {
				return 3
			}
			if stage > demonStageKeyHunt {
				return demonStageKeyHunt
			}
			return stage
		},
		StartedValue:       intPtr(demonStageStarted),
		CompletionValue:    intPtr(demonStageComplete),
		QuestPoints:        3,
		ScrollItemID:       &scrollItem,
		RewardItemLabel:    "Silverlight",
		CompletionJingleID: &jingle,
		BuildJournal:       d.journal,
	})
	api.PersistAttribute(demonDrainAttr, 0)
	api.PersistAttribute(demonIncantationAttr)

	api.OnNpcDialogueVariant(d.selectVariant)
	api.OnNpcDialogueCondition(d.answerCondition)
	api.OnCustomEvent("npc-dialogue:menu", d.warnBeforeStart)
	api.OnCustomEvent("npc-dialogue:line", d.handleDialogueLine)
	api.OnCustomEvent("npc-dialogue:choice", d.handleDialogueChoice)
	api.OnCustomEvent("npc-dialogue:hook", d.handleDialogueHook)
	api.OnCustomEvent("npc-dialogue:action", d.handleDialogueAction)
	api.OnCustomEvent("npc-dialogue:condition", d.restoreSilverlightCondition)
	api.OnItemOnNpc(d.handBonesToTraiborn, nil)
	api.OnGroundItemPickup(d.handleSewerKeyPickup)

	// Delrith: owner-only summon in the stone circle,
	// weaken then banish.
	circle := game.NewArea("DelrithArea", []game.Boundary{
		game.NewBoundary(3220, 3235, 3362, 3377, 0),
	})
	circle.ProcessHook = func(actor game.AreaActor) {
		if actor != nil && actor.AsPlayer() != nil {
			d.handlePlayerProcess(actor.AsPlayer())
		}
	}
	circle.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() != nil {
			delete(d.escaped, actor.AsPlayer())
		}
	}
	circle.CanAttackHook = func(attacker, target game.AreaActor, method any) *bool {
		if target.AsNPC() == nil || target.AsNPC().ContentID() != delrithNPCID ||
			attacker.AsPlayer() == nil {
			return nil
		}
		if demonSilverlightEquipped(attacker.AsPlayer()) {
			return nil
		}
		d.rt.startTranscript(attacker.AsPlayer(), arisNPCID, demonPage, demonNoSilverlightVar, nil)
		no := false
		return &no
	}
	d.circle = circle
	api.RegisterArea(circle)
	api.OnNpcBeforeDeath(d.handleDelrithBeforeDeath)
	api.OnNpcInteraction("Weakened Delrith", map[string]plugins.NpcInteractionHandler{
		"Banish": d.banishWeakenedDelrith,
	})

	// Kitchen drain: search it, or pour a bucket of
	// water to wash the key down.
	api.OnObjectInteractionNamed("Drain", map[string]plugins.ObjectInteractionHandler{
		"Search": d.searchDrain,
	})
	noted := false
	api.OnItemOnObject(d.pourWaterOnDrain, &plugins.ItemUseFilter{Noted: &noted})

	api.OnPlayerLogin(d.handleLogin)
	api.OnPlayerLogout(d.handleLogout)
	api.OnPlayerMapSquareChange(d.handleMapSquareChange)
	return d
}
