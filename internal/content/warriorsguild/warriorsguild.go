// Package warriorsguild is the Go port of the WarriorsGuild
// plugin (server/plugins/areas/WarriorsGuild.plugin.js + the
// warriors-guild/ units Common, Tokens, Entrance, Animator,
// Dummies, Catapult, ShotPut, Kegs, Cyclopes, Chatter; PHASE80_PLAN.md
// carries the per-file census): Ghommal's door (99 Attack/Strength
// or 130 combined), the token-earning rooms (animated armour,
// dummies, catapult, shot put, keg balancing), the staff ledger
// payouts, and the cyclopes rooms dropping defenders up to dragon.
// The guild shops (armoury 1370 / food 1371 / potion 1372) are
// shops.json rows already bound by Shopkeepers; nothing to wire.
//
// Residuals (fail-closed, PHASE80_PLAN.md): the Combat
// Achievements token multiplier reads 1 (that plugin is unported;
// the combat-achievements:tier emit still fires), Attack-cape free
// cyclopes entry is inert (SkillCapes unported; skillcape:has-perk
// emit still fires), keg balance render animations have no Go
// state (the barrel head item still shows), and the per-player
// door-leaf hide / entity-hint sends have no session seam (the
// cross-door glide still runs). Ghommal/Harrallak/Sloane accept
// both the dialogue-index ids (13613/13615/13616, upstream's
// identifiers) and the spawn-file ids (13646/13648/13649).
package warriorsguild

import (
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Item ids (ItemIdentifiers.ts).
const (
	tokenItem          = 8851
	defensiveShield    = 8856
	shot18Item         = 8858
	shot22Item         = 8859
	oneBarrelItem      = 8860
	groundAshesItem    = 8865
	ashesItem          = 592
	dragonDefenderItem = 12954
)

// NPC ids (NpcIdentifiers.ts; spawn-file variants noted).
const (
	ghommalNPC    = 13613
	ghommalSpawn  = 13646
	harrallakNPC  = 13615
	harrallakSpwn = 13648
	sloaneNPC     = 13616
	sloaneSpawn   = 13649
	gamfredNPC    = 2459
	ajjatNPC      = 2460
	kamfreenaNPC  = 2461
	shanomiNPC    = 2462
	jimmyNPC      = 6072
	refNorthNPC   = 6073
	refSouthNPC   = 6074
	lorelaiNPC    = 2135
)

// npcNames maps dialogue ids to transcript names (StartNamedRequest).
var npcNames = map[int]string{
	ghommalNPC: "Ghommal", ghommalSpawn: "Ghommal",
	harrallakNPC: "Harrallak Menarous", harrallakSpwn: "Harrallak Menarous",
	sloaneNPC: "Sloane", sloaneSpawn: "Sloane",
	gamfredNPC: "Gamfred", ajjatNPC: "Ajjat", kamfreenaNPC: "Kamfreena",
	shanomiNPC: "Shanomi", jimmyNPC: "Jimmy",
	refNorthNPC: "Ref", refSouthNPC: "Ref", lorelaiNPC: "Lorelai",
}

// Attributes (Common/Tokens/Animator/ShotPut/Kegs/Cyclopes units).
const (
	ledgerAttr       = "warriors-guild:tokens"
	lostArmourAttr   = "warriors-guild:lost-armour"
	dustedAttr       = "warriors-guild:dusted-hands"
	kegLedgerAttr    = "warriors-guild:keg-tokens"
	defenderAttr     = "warriors-guild:defender"
	basementAttr     = "warriors-guild:basement-unlocked"
	roomAttr         = "warriors-guild:room"
	presetText       = "Preset items cannot be used for this."
	walkAnimation    = 819
	graphicHeightHi  = 100
	needSetStatement = "You need a suitable platebody, legs and full helm of the same type to activate the armour animator."
)

// sender is the session seam the guild sends through.
type sender interface {
	SendVarbit(id, value int)
	SendInterface(id int)
	SendTabInterface(tabID, interfaceID int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	SendProjectile(start, end game.Location, offset, speed, projectileID int, startHeight, endHeight float64, lockonIndex, delay, angle, distanceOffset, sourceIndex int)
	SendObjectAnimation(objID, x, y, z, objType, objFace, animID int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

// guild is the per-registration state (TS module-level state).
type guild struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks *game.TaskManager
	// randFloat / randInt are injectable rolls (tests).
	randFloat func() float64
	randInt   func(min, max int) int
	// prompt overrides Api.SendMultiChatboxPrompt in tests.
	prompt func(p *game.Player, title string, pairs ...any) bool
	// spawnNPC / removeNPC override the Api seams in tests.
	spawnNPC  func(id int, loc game.Location, owner *game.Player) *game.NPC
	removeNPC func(npc *game.NPC) bool
	// objects overrides Api.GetObjectManager in tests.
	objects plugins.ObjectManagerAPI
	// cycle overrides Core.Cycle in tests.
	cycleFn func() int64
	// npcNearFn overrides the local-NPC scan in tests.
	npcNearFn func(p *game.Player, ids ...int) *game.NPC

	players  map[*game.Player]bool
	animated map[*game.Player]*animState
	staff    map[int]staffLines
	// dummies round
	dummy     *dummyDef
	dummyTick int
	hitBy     map[*game.Player]bool
	// catapult
	stances  map[*game.Player]int
	shielded map[*game.Player]bool
	catTick  int
	catShot  *catShot
	// kegs
	balancing map[*game.Player]*kegState
	// cyclopes
	inside map[*game.Player]*roomState
	// chatter
	chatterTicks int
	shanomiLine  int
	started      bool
}

func newGuild() *guild {
	return &guild{
		players:   make(map[*game.Player]bool),
		animated:  make(map[*game.Player]*animState),
		hitBy:     make(map[*game.Player]bool),
		stances:   make(map[*game.Player]int),
		shielded:  make(map[*game.Player]bool),
		balancing: make(map[*game.Player]*kegState),
		inside:    make(map[*game.Player]*roomState),
	}
}

var shared = newGuild()

// registerGroundItem is installed by cmd/server (firemaking precedent).
var registerGroundItem func(item *game.ItemOnGround)

// SetRegisterGroundItem installs the ground-stack adder (shot put landing).
func SetRegisterGroundItem(fn func(item *game.ItemOnGround)) { registerGroundItem = fn }

func init() { plugins.Register(Plugin) }

// Plugin is the registered WarriorsGuild plugin value.
var Plugin = shared.plugin()

func (g *guild) plugin() plugins.Plugin {
	return plugins.Plugin{
		Name:        "WarriorsGuild",
		Description: "Warriors' Guild in Burthorpe: Ghommal's door, the token-earning rooms, token payouts and cyclopes dropping defenders.",
		Members:     true,
		Register: func(api *plugins.Api) {
			g.api = api
			g.emit = api.EmitCustomEvent
			g.register(api)
		},
	}
}

// register wires every unit's hooks in upstream attach order
// (Tokens, Entrance, Animator, Dummies, Catapult, ShotPut, Kegs,
// Cyclopes, Chatter). Doors/ladders/heavy doors ride
// OnBeforeObjectInteraction: upstream sits under areas/ so they
// precede Doors/Ladders, whose Go plugins register earlier.
func (g *guild) register(api *plugins.Api) {
	g.staff = staffTable()
	// Tokens
	api.PersistAttribute(ledgerAttr, 0)
	g.registerScoreboard237(api)
	for _, name := range []string{"Gamfred", "Ajjat", "Kamfreena", "Shanomi", "Ref", "Lorelai", "Sloane"} {
		api.OnNpcInteraction(name, map[string]plugins.NpcInteractionHandler{"Claim-Tokens": g.claimTokens})
	}
	// Entrance + Cyclopes doors/ladders + ShotPut heavy doors.
	api.OnBeforeObjectInteraction(g.beforeObject)
	api.OnNpcDialogueCondition(g.dialogueCondition)
	api.OnNpcDialogueVariant(g.dialogueVariant)
	api.OnCustomEvent("npc-dialogue:action", g.dialogueAction)
	api.OnCustomEvent("npc-dialogue:line", g.dialogueLine)
	api.OnCustomEvent("npc-dialogue:condition", g.dialogueConditionEvent)
	// Animator
	api.PersistAttribute(lostArmourAttr, []any{})
	api.OnObjectInteractionNamed("Magical Animator", map[string]plugins.ObjectInteractionHandler{"Animate": g.useAnimator})
	api.OnItemOnObject(g.useItemOnAnimator, nil)
	api.OnNpcDeath(g.armourKilled)
	api.OnNpcBeforeDeath(g.armourDying)
	// Dummies + information scrolls
	api.OnObjectInteractionNamed("Dummy", map[string]plugins.ObjectInteractionHandler{"Hit": g.hitDummy})
	api.OnObjectInteractionNamed("Information Scroll", map[string]plugins.ObjectInteractionHandler{"View": g.viewScroll})
	// Catapult
	api.OnInterfaceActionButton(styleButtonUIDs(), g.chooseStance)
	api.OnNpcInteraction("Gamfred", map[string]plugins.NpcInteractionHandler{"Claim-Shield": g.claimShield})
	// ShotPut
	api.OnObjectRoute(g.routeToLane)
	api.OnObjectInteractionNamed("Shot", map[string]plugins.ObjectInteractionHandler{"Throw": g.takeShot})
	api.OnGroundItemPickup(g.keepShotsInRoom)
	api.OnItemOnItemNamed("Ashes", "Pestle and mortar", g.grindAshes, nil)
	api.OnItemActionNamed("Ground ashes", map[string]plugins.ItemActionHandler{"Dust-hands": g.dustHands}, nil)
	// Kegs
	api.PersistAttribute(kegLedgerAttr, 0)
	api.OnObjectFirstClick(kegObjectIDs(), g.pickUpKeg)
	// Cyclopes
	api.PersistAttribute(defenderAttr, -1)
	api.PersistAttribute(basementAttr, false)
	api.PersistAttribute(roomAttr, map[string]any{})
	api.OnItemOnNpc(g.showDefender, nil)
	// Shared lifecycle / combat
	api.OnCustomEvent("npc-drops:roll", g.dropsRoll)
	api.OnCombatHitDamage(g.meleeOnly)
	api.OnCanEquip(g.canEquip)
	api.OnCanUnequip(g.canUnequip)
	api.OnPlayerProcess(g.playerProcess)
	api.OnPlayerLogin(g.login)
	api.OnPlayerLogout(g.logout)
	api.OnPlayerDeath(g.playerDeath)
	api.OnServerStartup(func(*plugins.ServerLifecycleEvent) { g.startGlobal() })
}

// --- helpers ---------------------------------------------------------

func (g *guild) emitEvent(name string, payload any) {
	if g.emit != nil {
		g.emit(name, payload)
	}
}

func (g *guild) roll() float64 {
	if g.randFloat != nil {
		return g.randFloat()
	}
	return rand.Float64()
}

// random is Guild.random: uniform integer in [min, max].
func (g *guild) random(min, max int) int {
	if g.randInt != nil {
		return g.randInt(min, max)
	}
	if max <= min {
		return min
	}
	return min + int(g.roll()*float64(max-min+1))
}

func (g *guild) taskManager() *game.TaskManager {
	if g.api != nil {
		if tm := g.api.GetTaskManager(); tm != nil {
			return tm
		}
	}
	return g.tasks
}

func (g *guild) cycle() int64 {
	if g.cycleFn != nil {
		return g.cycleFn()
	}
	if g.api != nil && g.api.Core() != nil {
		return g.api.Core().Cycle()
	}
	return 0
}

// later runs action after ticks (Guild.later).
func (g *guild) later(owner *game.Player, ticks int, action func()) {
	tm := g.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(ticks, func(int64) bool { action(); return true })
	if owner != nil {
		task.Key = owner
	}
	task.Name = "warriors-guild:later"
	tm.Schedule(task)
}

func (g *guild) objectManager() plugins.ObjectManagerAPI {
	if g.objects != nil {
		return g.objects
	}
	if g.api != nil {
		return g.api.GetObjectManager()
	}
	return nil
}

func attrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case float32:
		return int(v)
	case uint64:
		return int(v)
	}
	return 0
}

func baseLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().MaxLevel(skill)
}

func at(p *game.Player, x, y, z int) bool {
	loc := p.Location()
	return loc.X == x && loc.Y == y && loc.Z == z
}

// npcNear is Guild.npcNear over the player's local NPC list (no
// world NPC list reaches content): last match within range wins.
func (g *guild) npcNear(p *game.Player, ids ...int) *game.NPC {
	if g.npcNearFn != nil {
		return g.npcNearFn(p, ids...)
	}
	if p == nil {
		return nil
	}
	from := p.Location()
	var found *game.NPC
	for _, npc := range p.LocalNPCs() {
		if npc == nil {
			continue
		}
		match := false
		for _, id := range ids {
			if npc.ContentID() == id {
				match = true
			}
		}
		if !match || npc.Location().Z != from.Z {
			continue
		}
		dx, dy := npc.Location().X-from.X, npc.Location().Y-from.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		if dx <= 16 && dy <= 16 {
			found = npc
		}
	}
	return found
}

func facePlayer(npc *game.NPC, p *game.Player) {
	if npc != nil && p != nil {
		loc := p.Location()
		npc.SetPositionToFace(&loc)
	}
}

// talkStep is one Guild.talk step.
type talkStep struct {
	npc       int
	player    string
	statement string
	action    func()
}

// talk is Guild.talk: a short conversation outside the transcripts.
func (g *guild) talk(p *game.Player, steps []talkStep) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	index := 0
	for i, step := range steps {
		if step.action != nil {
			rest := steps[i+1:]
			action := step.action
			chain.Add(game.NewActionDialogue(index, game.DialogueActionFunc(func() {
				action()
				if len(rest) > 0 {
					g.talk(p, rest)
				} else if s := senderOf(p); s != nil {
					s.SendInterfaceRemoval()
				}
			})))
			p.GetDialogueManager().StartDialogues(chain)
			return
		}
		switch {
		case step.npc != 0:
			facePlayer(g.npcNear(p, step.npc, spawnVariant(step.npc)), p)
			chain.Add(game.NewNpcDialogue(index, step.npc, step.statement))
		case step.player != "":
			chain.Add(game.NewPlayerDialogue(index, step.player))
		default:
			chain.Add(game.NewStatementDialogue(index, step.statement))
		}
		index++
	}
	chain.Add(game.NewEndDialogue(index))
	p.GetDialogueManager().StartDialogues(chain)
}

func spawnVariant(id int) int {
	switch id {
	case ghommalNPC:
		return ghommalSpawn
	case harrallakNPC:
		return harrallakSpwn
	case sloaneNPC:
		return sloaneSpawn
	}
	return id
}

func (g *guild) npcSays(p *game.Player, npcID int, lines ...string) {
	steps := make([]talkStep, len(lines))
	for i, line := range lines {
		steps[i] = talkStep{npc: npcID, statement: line}
	}
	g.talk(p, steps)
}

// playTranscript is Guild.playTranscript (npc-dialogue:start).
func (g *guild) playTranscript(p *game.Player, npcID int, variant string) bool {
	npc := g.npcNear(p, npcID, spawnVariant(npcID))
	facePlayer(npc, p)
	req := &game.StartNamedRequest{
		Player: p, NPC: npc, NPCID: npcID, HasNPCID: true,
		DefinitionName: npcNames[npcID], DefinitionID: npcID,
		Variant: variant, HasVariant: true,
	}
	g.emitEvent(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

// crossDoor is Guild.crossDoor minus the per-player leaf hide/restore
// sends (no session seam; see package doc).
func (g *guild) crossDoor(p *game.Player, to game.Location) {
	if p == nil || p.ForceMovement() != nil {
		return
	}
	from := p.Location()
	dx, dy := to.X-from.X, to.Y-from.Y
	if abs(dx)+abs(dy) != 1 {
		game.MovePlayerTo(p, to)
		return
	}
	direction := 3
	switch {
	case dy > 0:
		direction = 0
	case dx > 0:
		direction = 1
	case dy < 0:
		direction = 2
	}
	tm := g.taskManager()
	if tm == nil {
		game.MovePlayerTo(p, to)
		return
	}
	tm.Schedule(game.NewForceMovementTask(p, 2, &game.ForceMovement{
		Start: from, Delta: game.Location{X: dx, Y: dy},
		Speed: 0, ReverseSpeed: 30, Direction: direction, Animation: walkAnimation,
	}).Task())
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func wearing(p *game.Player, slot int, ids ...int) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	got := p.Equipment().ItemAt(slot).ID()
	for _, id := range ids {
		if got == id {
			return true
		}
	}
	return false
}

// wearsAttackCape is Guild.wearsAttackCape (no answerer in Go yet).
func (g *guild) wearsAttackCape(p *game.Player) bool {
	req := &game.SkillcapePerkRequest{Player: p, Skill: "ATTACK"}
	g.emitEvent(game.SkillcapeHasPerkEventName, req)
	return req.Result
}

func damage(p *game.Player, amount int) {
	if p == nil || p.GetCombat() == nil {
		return
	}
	p.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{game.NewHitDamage(amount, game.HitMaskRed)})
}

// --- token ledger (Common + Tokens) ----------------------------------

func ledger(p *game.Player) int { return attrInt(p, ledgerAttr) }

type caTierRequest struct {
	Player              *game.Player
	Tier                string
	Claimed             bool
	CurrentThresholdMet bool
}

// tokenMultiplier is Guild.tokenMultiplier (CA unported: reads 1).
func (g *guild) tokenMultiplier(p *game.Player) int {
	easy := &caTierRequest{Player: p, Tier: "Easy"}
	g.emitEvent("combat-achievements:tier", easy)
	if !easy.Claimed || !easy.CurrentThresholdMet {
		return 1
	}
	medium := &caTierRequest{Player: p, Tier: "Medium"}
	g.emitEvent("combat-achievements:tier", medium)
	if medium.Claimed && medium.CurrentThresholdMet {
		return 3
	}
	return 2
}

// credit is Guild.credit: minigame:points first, then CA multiplier.
func (g *guild) credit(p *game.Player, amount int) {
	award := map[string]any{"player": p, "minigame": "warriors-guild", "points": amount}
	g.emitEvent("minigame:points", award)
	points := amount
	if v, ok := award["points"].(int); ok {
		points = v
	}
	credited := points * g.tokenMultiplier(p)
	p.SetAttribute(ledgerAttr, ledger(p)+credited)
	noteTokensEarned237(p, credited)
}

func hasRoom(p *game.Player) bool {
	inv := p.Inventory()
	return inv.Contains(tokenItem) || inv.GetFreeSlots() > 0
}

// payOut is Guild.payOut.
func payOut(p *game.Player) bool {
	amount := ledger(p)
	if amount <= 0 || !hasRoom(p) {
		return false
	}
	p.Inventory().Adds(tokenItem, amount)
	p.SetAttribute(ledgerAttr, 0)
	return true
}

type staffLines struct {
	none, noneReply, full, fullReply string
	paid                             func(amount int) string
}

func plainLines() staffLines {
	return staffLines{
		none:      "I'm afraid you have not earned any tokens yet. Try some of the activities around the guild to earn some.",
		noneReply: "Ok, I'll go see what I can find.",
		full:      "You don't have space to carry them.",
		paid: func(amount int) string {
			return "Of course! Here you go, you've earned " + strconv.Itoa(amount) + " token" + plural(amount) + "!"
		},
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func staffTable() map[int]staffLines {
	plain := plainLines()
	shanomi := staffLines{
		none:      "No tokens earned have you. In training activities participate you must.",
		noneReply: "Okay, I'll go see what I can find to do around here to earn some tokens.",
		full:      "No space you have carry them for.",
		fullReply: "Right, I need space in my pack for them. I'll be back!",
		paid: func(amount int) string {
			return "Yes yes! Earned you have " + strconv.Itoa(amount) + " token" + plural(amount) + "!"
		},
	}
	return map[int]staffLines{
		gamfredNPC: plain, ajjatNPC: plain, kamfreenaNPC: plain, shanomiNPC: shanomi,
		refNorthNPC: plain, refSouthNPC: plain, lorelaiNPC: plain,
		sloaneNPC: plain, sloaneSpawn: plain,
	}
}

func (g *guild) claimTokens(event *plugins.NpcInteractionEvent) bool {
	lines, ok := g.staff[event.NpcID]
	if !ok {
		return false
	}
	p, npcID := event.Player, event.NpcID
	amount := ledger(p)
	ask := talkStep{player: "May I claim my tokens please?"}
	switch {
	case amount <= 0:
		g.talk(p, []talkStep{ask, {npc: npcID, statement: lines.none}, {player: lines.noneReply}})
	case !hasRoom(p):
		steps := []talkStep{ask, {npc: npcID, statement: lines.full}}
		if lines.fullReply != "" {
			steps = append(steps, talkStep{player: lines.fullReply})
		}
		g.talk(p, steps)
	default:
		g.talk(p, []talkStep{ask, {npc: npcID, statement: lines.paid(amount)},
			{action: func() { payOut(p) }}, {player: "Thanks!"}})
	}
	return true
}

// --- entrance ---------------------------------------------------------

func qualifies(p *game.Player) bool {
	attack := baseLevel(p, game.SkillAttack)
	strength := baseLevel(p, game.SkillStrength)
	return attack >= 99 || strength >= 99 || attack+strength >= 130
}

func (g *guild) useEntranceDoor(event *plugins.ObjectInteractionEvent) bool {
	loc := event.Location
	if loc.X != 2877 || loc.Y != 3546 || loc.Z != 0 {
		return false
	}
	p := event.Player
	entering := p.Location().X >= 2877
	if entering && !qualifies(p) {
		g.npcSays(p, ghommalNPC,
			"Adventurer, stop! You may not enter this guild yet.",
			"You need either level 99 in Attack or Strength, or a combination of both of at least 130 to enter the Warriors' guild.")
		return true
	}
	if entering {
		g.crossDoor(p, game.Location{X: 2876, Y: 3546, Z: 0})
	} else {
		g.crossDoor(p, game.Location{X: 2877, Y: 3546, Z: 0})
	}
	return true
}

// beforeObject routes the guild's doors, ladders and heavy doors
// before the generic Doors/Ladders plugins (areas precedence).
func (g *guild) beforeObject(event *plugins.ObjectInteractionEvent) {
	if event == nil || event.Handled || event.Player == nil {
		return
	}
	option := ""
	if event.Definition != nil && event.ClickType >= 1 && event.ClickType <= len(event.Definition.Interactions()) {
		option = event.Definition.Interactions()[event.ClickType-1]
	}
	if option == "" {
		option = event.Option
	}
	switch strings.ToLower(option) {
	case "open":
		if g.useEntranceDoor(event) || g.useTopDoor(event) || g.useBasementDoor(event) || g.pushHeavyDoor(event) {
			event.Handled = true
		}
	case "climb-down", "climb-up":
		if g.climbLadder(event) {
			event.Handled = true
		}
	}
}

// --- dialogue hooks ---------------------------------------------------

func boolPtr(b bool) *bool { return &b }

// dialogueCondition answers every guild transcript condition
// (Entrance, Tokens, Animator/Shanomi, Catapult/Gamfred, Kegs/Jimmy,
// Cyclopes/Lorelai), first-answer as upstream registration order.
func (g *guild) dialogueCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	p, npcID, text := event.Player, event.NpcID, event.Text
	// Entrance: Ghommal.
	if npcID == ghommalNPC || npcID == ghommalSpawn {
		switch text {
		case "If the player meets the requirements to enter the Warrior's Guild:":
			return boolPtr(qualifies(p))
		case "If the player does not meet the requirements to enter the Warrior's Guild:":
			return boolPtr(!qualifies(p))
		}
	}
	// Tokens: staff.
	if _, ok := g.staff[npcID]; ok {
		earned := ledger(p) > 0
		switch text {
		case "If the player has earned Warrior guild tokens, but has no inventory space:",
			"If the player's inventory is full:":
			return boolPtr(earned && !hasRoom(p))
		case "If the player has earned Warrior guild tokens:",
			"If the player has tokens to claim:":
			// Jimmy's keg ledger is answered below (he is not staff).
			return boolPtr(earned)
		case "If the player is eligible to receive tokens:":
			return boolPtr(earned && hasRoom(p))
		case "If the player has not earned Warrior guild tokens:",
			"If the player has no tokens to claim:",
			"If the player is not eligible to receive tokens:":
			return boolPtr(!earned)
		case "If the player has no inventory space:":
			if npcID == sloaneNPC || npcID == sloaneSpawn {
				return boolPtr(!hasRoom(p))
			}
			// Gamfred asks the same about his shield (below).
		}
	}
	// Animator: Shanomi lost-armour space.
	if npcID == shanomiNPC {
		switch text {
		case "If the player does not have inventory space:":
			return boolPtr(p.Inventory().GetFreeSlots() < 3)
		case "If the player has inventory space:":
			return boolPtr(p.Inventory().GetFreeSlots() >= 3)
		}
	}
	// Catapult: Gamfred shield.
	if npcID == gamfredNPC {
		switch text {
		case "If the player has a defensive shield:":
			return boolPtr(hasShield(p))
		case "If the player has no inventory space:":
			return boolPtr(p.Inventory().GetFreeSlots() == 0)
		case "If the player does not have a defensive shield:":
			return boolPtr(!hasShield(p))
		}
	}
	// Kegs: Jimmy.
	if npcID == jimmyNPC {
		switch text {
		case "If the player has tokens to claim:":
			return boolPtr(attrInt(p, kegLedgerAttr) > 0)
		case "If the player has no tokens to claim:":
			return boolPtr(attrInt(p, kegLedgerAttr) == 0)
		}
	}
	// Cyclopes: Lorelai.
	if npcID == lorelaiNPC {
		switch text {
		case "If the player has not shown her a rune defender:":
			return boolPtr(!basementUnlocked(p))
		case "If the player has already show her a rune defender:":
			return boolPtr(basementUnlocked(p))
		case "If the player does not have a rune defender:":
			return boolPtr(!hasRuneDefender(p))
		case "If the player has a rune defender:":
			return boolPtr(hasRuneDefender(p))
		}
	}
	return nil
}

// dialogueVariant: Shanomi's lost-armour variant.
func (g *guild) dialogueVariant(ctx *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if ctx.NpcID == shanomiNPC && len(lostSets(ctx.Player)) > 0 {
		return plugins.DialogueVariant("standard-dialogue-if-the-animated-armour-despawns-after-5-minutes-of-not-being-killed")
	}
	return nil
}

var tokenActionRe = regexp.MustCompile(`(?i)warrior guild tokens`)

// dialogueAction: token pay-out, lost armour hand-back, Gamfred
// shield, Jimmy ledger scribble.
func (g *guild) dialogueAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	p := event.Player
	// Tokens pay-out (non-message steps only).
	if _, isStaff := g.staff[event.NPCID]; isStaff && event.Kind != "message" && tokenActionRe.MatchString(event.Text) {
		payOut(p)
		event.Handled = true
		return
	}
	// Shanomi returns a lost set.
	if event.NPCID == shanomiNPC && event.Text == "the set of lost armour" {
		sets := lostSets(p)
		if len(sets) > 0 && p.Inventory().GetFreeSlots() >= len(sets[0]) {
			for _, id := range sets[0] {
				p.Inventory().Adds(id, 1)
			}
			setLostSets(p, sets[1:])
		}
		event.Handled = true
		return
	}
	// Gamfred shield.
	if event.NPCID == gamfredNPC && event.Text == "Defensive shield" {
		if !hasShield(p) && p.Inventory().GetFreeSlots() > 0 {
			p.Inventory().Adds(defensiveShield, 1)
		}
		event.Handled = true
		return
	}
	// Jimmy scribbles keg tokens into the main ledger.
	if event.NPCID == jimmyNPC && strings.Contains(event.Text, "scribbles the tokens") {
		g.credit(p, attrInt(p, kegLedgerAttr))
		p.SetAttribute(kegLedgerAttr, 0)
	}
}

// dialogueConditionEvent: Lorelai unlocks as her rune-defender
// branch is chosen.
func (g *guild) dialogueConditionEvent(payload any) {
	event, ok := payload.(*game.NpcDialogueConditionEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if event.NPCID == lorelaiNPC && event.Text == "If the player has a rune defender:" {
		unlockBasement(event.Player)
	}
}

var (
	blankTokenRe  = regexp.MustCompile(`\[(?:number|amount|X)\] token\[s\]`)
	blankNumberRe = regexp.MustCompile(`\[(?:number|amount|X)\]`)
	blankNameRe   = regexp.MustCompile(`(?i)\[player name\]`)
	blankPairRe   = regexp.MustCompile(`\[(\w+)/(\w+)\]`)
	maleFirstRe   = regexp.MustCompile(`(?i)^(he|him|his|boy|man|sir|lad|brave warrior)$`)
)

// dialogueLine fills transcript blanks for guild speakers.
func (g *guild) dialogueLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil {
		return
	}
	if _, isStaff := g.staff[event.NPCID]; !isStaff &&
		event.NPCID != ghommalNPC && event.NPCID != ghommalSpawn &&
		event.NPCID != harrallakNPC && event.NPCID != harrallakSpwn &&
		event.NPCID != jimmyNPC {
		return
	}
	p := event.Player
	amount := ledger(p)
	male := p.Appearance() == nil || p.Appearance().IsMale()
	pick := func(m, f string) string {
		if male {
			return m
		}
		return f
	}
	text := blankTokenRe.ReplaceAllString(event.Text, strconv.Itoa(amount)+" token"+plural(amount))
	text = blankNumberRe.ReplaceAllString(text, strconv.Itoa(amount))
	text = blankNameRe.ReplaceAllString(text, p.GetDisplayName())
	text = strings.ReplaceAll(text, "[Madam/Sir]", pick("Sir", "Madam"))
	text = blankPairRe.ReplaceAllStringFunc(text, func(match string) string {
		parts := blankPairRe.FindStringSubmatch(match)
		if maleFirstRe.MatchString(parts[1]) {
			return pick(parts[1], parts[2])
		}
		return match
	})
	text = strings.ReplaceAll(text, "[brave warrior/fair lady]", pick("brave warrior", "fair lady"))
	event.Text = text
}

// dropsRoll: animated-armour CA token bonus + cyclopes defenders.
func (g *guild) dropsRoll(payload any) {
	event, ok := payload.(*npcdrops.RollEvent)
	if !ok || event == nil {
		return
	}
	g.bonusArmourTokens(event)
	g.dropDefenders(event)
}

// --- lifecycle --------------------------------------------------------

func (g *guild) playerProcess(event *plugins.PlayerProcessEvent) {
	p := event.Player
	if p == nil {
		return
	}
	g.players[p] = true
	g.tickArmour(p)
	g.watchShield(p)
	g.balance(p)
	g.spendTime(p)
}

func (g *guild) login(event *plugins.PlayerLoginEvent) {
	if event.Player != nil {
		g.players[event.Player] = true
		g.resumeRoom(event.Player)
	}
}

func (g *guild) logout(event *plugins.PlayerLogoutEvent) {
	p := event.Player
	if p == nil {
		return
	}
	delete(g.players, p)
	g.abandon(p, true)
	delete(g.stances, p)
	delete(g.shielded, p)
	if state := g.balancing[p]; state != nil {
		g.clearKegs(p, state)
	}
	g.leaveRooms(p)
}

func (g *guild) playerDeath(event *plugins.PlayerDeathEvent) {
	p := event.Player
	if p == nil {
		return
	}
	g.abandon(p, false)
	if state := g.balancing[p]; state != nil {
		g.clearKegs(p, state)
	}
}

// startGlobal starts the dummies/catapult/chatter tick (upstream
// Guild.every(null, ...) per unit; one task drives all three).
func (g *guild) startGlobal() {
	if g.started {
		return
	}
	tm := g.taskManager()
	if tm == nil {
		return
	}
	g.started = true
	task := game.NewTask(1, func(int64) bool {
		g.tickDummies()
		g.fireCatapult()
		g.chatter()
		return false
	})
	task.Name = "warriors-guild:global"
	tm.Schedule(task)
}

// nearbyPlayers is the global rooms' viewer scan over tracked players.
func (g *guild) nearbyPlayers(x, y, z, distance int) []*game.Player {
	var near []*game.Player
	for p := range g.players {
		loc := p.Location()
		if loc.Z == z && abs(loc.X-x) <= distance && abs(loc.Y-y) <= distance {
			near = append(near, p)
		}
	}
	return near
}
