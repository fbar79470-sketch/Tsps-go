package guilds

import (
	"fmt"
	"strings"

	"osrs-go-server/internal/content/doors"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/mining"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// MiningGuild (areas/MiningGuild.plugin.js): entry needs 60
// current Mining (boosts count); leaving is unrestricted.
// The members' area gives an invisible +7 Mining, halves
// rock respawn, and rolls unidentified minerals while
// Belona's toggle is on.
const (
	miningRequiredLevel = 60
	miningMembersBoost  = 7
	miningLadderID      = 30367 // LADDER_354
	miningDoorOuterID   = 30364 // DOOR_562
	miningDoorInner1ID  = 30365 // DOOR_563
	miningDoorInner2ID  = 30366 // DOOR_564
	belonaID            = 7719
	mineralItemID       = 21341
	mineralsAttribute   = "mining-guild:minerals"

	mineralFoundMessage = "You find some minerals while you mine."
	mineralsOnMessage   = "You will now receive unidentified minerals when you mine here."
	mineralsOffMessage  = "You will no longer receive unidentified minerals when you mine here."
)

// miningMembersArea is the members' area rectangles
// [minX, maxX, minY, maxY] at z 0: the main cave and the
// two corridors behind the inner doors.
var miningMembersArea = [][4]int{
	{2999, 3058, 9696, 9728},
	{3017, 3021, 9729, 9732},
	{3042, 3044, 9729, 9729},
}

func inMiningMembersArea(loc game.Location) bool {
	if loc.Z != 0 {
		return false
	}
	for _, r := range miningMembersArea {
		if loc.X >= r[0] && loc.X <= r[1] && loc.Y >= r[2] && loc.Y <= r[3] {
			return true
		}
	}
	return false
}

// mineralChance is ore item -> the rock's 1-in-N chance.
var mineralChance = map[int]int{
	440:   100, // iron
	453:   60,  // coal
	447:   40,  // mithril
	449:   30,  // adamantite
	451:   20,  // runite
	21347: 20,  // amethyst
}

// miningBoost answers "mining:level-boost".
func (s *state) miningBoost(payload any) {
	req, ok := payload.(*mining.LevelBoostRequest)
	if !ok || req == nil || req.Player == nil {
		return
	}
	if inMiningMembersArea(req.Player.Location()) {
		req.Boost += miningMembersBoost
	}
}

// miningHalveRespawn answers "mining:respawn-ticks": half
// the time for a rock standing in the area, except amethyst,
// which keeps its own time.
func (s *state) miningHalveRespawn(payload any) {
	req, ok := payload.(*mining.RespawnTicksRequest)
	if !ok || req == nil || req.Object == nil {
		return
	}
	if req.Rock == "Amethyst crystals" || !inMiningMembersArea(req.Object.Location()) {
		return
	}
	req.Ticks /= 2
}

// miningCanEnter checks 60 current Mining, with the
// statement dialogue refusal.
func (s *state) miningCanEnter(player *game.Player) bool {
	current, _ := skillLevels(player, game.SkillMining)
	if current >= miningRequiredLevel {
		return true
	}
	text := fmt.Sprintf("You need a Mining level of %d to access the Mining Guild.", miningRequiredLevel)
	if dm := player.GetDialogueManager(); dm != nil {
		dm.StartDialogues(game.NewDialogueChainBuilder().Add(game.NewStatementDialogue(0, text)))
	}
	return false
}

func (s *state) miningGuardLadder(payload any) {
	request, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || request == nil || request.Handled || request.ObjectID != miningLadderID || request.Player == nil {
		return
	}
	if !s.miningCanEnter(request.Player) {
		request.Handled = true
	}
}

// miningUseDoor answers "door:toggle" for the three guild
// doors: Doors' pass-through gates open them when this
// leaves the request unhandled. All three are north-facing
// walls: the guild side is the door's own tile, so entering
// is standing north of it. The inner doors are members-only.
func (s *state) miningUseDoor(payload any) {
	request, ok := payload.(*doors.DoorToggleEvent)
	if !ok || request == nil || request.Handled || request.Player == nil {
		return
	}
	switch request.ObjectID {
	case miningDoorOuterID, miningDoorInner1ID, miningDoorInner2ID:
	default:
		return
	}
	player := request.Player
	entering := player.Location().Y > request.Location.Y
	if !entering {
		return
	}
	if !s.miningCanEnter(player) {
		request.Handled = true
		return
	}
	if request.ObjectID != miningDoorOuterID && !s.membersWorld {
		request.Handled = true
		player.SendMessage("You need to be on a members' world to enter this part of the Mining Guild.")
	}
}

func mineralsEnabled(player *game.Player) bool {
	if player == nil {
		return false
	}
	enabled, ok := player.GetAttribute(mineralsAttribute).(bool)
	return !ok || enabled
}

func setMinerals(player *game.Player, enabled bool) {
	player.SetAttribute(mineralsAttribute, enabled)
	if enabled {
		player.SendMessage(mineralsOnMessage)
	} else {
		player.SendMessage(mineralsOffMessage)
	}
}

// miningToggleMinerals is Belona's right-click option.
func (s *state) miningToggleMinerals(event *plugins.NpcInteractionEvent) bool {
	setMinerals(event.Player, !mineralsEnabled(event.Player))
	return true
}

// miningAnswerMineralCondition answers Belona's dialogue
// branches from the toggle.
func (s *state) miningAnswerMineralCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.NpcID != belonaID {
		return nil
	}
	text := lower(event.Text)
	enabled := mineralsEnabled(event.Player)
	switch {
	case strings.Contains(text, "currently receiving unidentified minerals"):
		return &enabled
	case strings.Contains(text, "currently not receiving unidentified minerals"):
		answer := !enabled
		return &answer
	default:
		return nil
	}
}

// miningChooseMinerals: the dialogue choice itself flips
// the toggle (the branches carry no action of their own).
func (s *state) miningChooseMinerals(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil || event.NPCID != belonaID || event.Player == nil {
		return
	}
	option := lower(event.Option)
	switch {
	case strings.Contains(option, "don't want to receive minerals"):
		setMinerals(event.Player, false)
	case strings.Contains(option, "like to receive minerals"):
		setMinerals(event.Player, true)
	}
}

// miningRollMinerals answers "mining:success": one roll per
// ore mined in the members' area while the toggle is on.
// Upstream forceAdd drops what does not fit; Go containers
// have no forceAdd seam yet, so the mineral takes a plain
// inventory add (named gap, PHASE99_PLAN.md).
func (s *state) miningRollMinerals(payload any) {
	event, ok := payload.(*mining.SuccessEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	player := event.Player
	if !mineralsEnabled(player) {
		return
	}
	chance, ok := mineralChance[event.ItemID]
	if !ok || !inMiningMembersArea(event.Location) {
		return
	}
	if int(s.randFloat()*float64(chance)) != 0 {
		return
	}
	if inv := player.Inventory(); inv != nil {
		inv.Adds(mineralItemID, 1)
	}
	player.SendMessage(mineralFoundMessage)
}

// MiningGuildPlugin is the registered MiningGuild plugin.
var MiningGuildPlugin = plugins.Plugin{
	Name:        "MiningGuild",
	Description: "Mining Guild entry needs 60 Mining; its members' area gives an invisible +7 Mining level, halves rock respawn times and rolls unidentified minerals.",
	Register: func(api *plugins.Api) {
		shared.bind(api)
		api.PersistAttribute(mineralsAttribute, true)
		api.OnCustomEvent("ladders:climb", shared.miningGuardLadder)
		api.OnCustomEvent("door:toggle", shared.miningUseDoor)
		api.OnCustomEvent("mining:level-boost", shared.miningBoost)
		api.OnCustomEvent("mining:respawn-ticks", shared.miningHalveRespawn)
		api.OnCustomEvent("mining:success", shared.miningRollMinerals)
		api.OnNpcInteraction("Belona", map[string]plugins.NpcInteractionHandler{
			"Toggle-minerals": shared.miningToggleMinerals,
		})
		api.OnNpcDialogueCondition(shared.miningAnswerMineralCondition)
		api.OnCustomEvent("npc-dialogue:choice", shared.miningChooseMinerals)
	},
}

func init() { plugins.Register(MiningGuildPlugin) }
