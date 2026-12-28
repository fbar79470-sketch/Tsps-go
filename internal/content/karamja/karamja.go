// Package karamja is the Go port of Karamja
// (plugins/areas/Karamja.plugin.js, 67 lines, no members
// flag) and BrimhavenDungeon
// (plugins/areas/BrimhavenDungeon.plugin.js, 22 lines,
// members, with brimhavendungeon/Entry + Vines and
// areas/data/brimhaven-dungeon.json transcribed below — no
// verbatim import; Phase 108, PHASE108_PLAN.md).
//
// Karamja: the volcano rocks, cave entrance and climbing
// rope between the surface and the TzHaar city.
// BrimhavenDungeon: Saniboch's entry fee (875 once /
// 1,000,000 permanent), the dungeon entrance, the five
// vines that need an axe to go deeper, and the exit loc
// teleport (karam_dungeon_exit — LocTeleports is not ported
// in Go, so this one entry is wired here). Karamja agility
// shortcuts already live in internal/content/agility.
package karamja

import (
	"fmt"
	"math/rand"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/ladders"
	"osrs-go-server/internal/content/woodcutting"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

type sender interface{ SendVarbit(id, value int) }

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

type state struct {
	api     *plugins.Api
	emit    func(name string, payload any)
	tasks   *game.TaskManager // test override
	objects plugins.ObjectManagerAPI
	rand    func() float64
	defs    *cache.CacheDefinitions

	mu       sync.Mutex
	entering map[*game.Player]bool
	passes   map[*game.Player]*pass
	ids      resolvedIDs
	idsDone  bool
}

type pass struct{}

var shared = &state{
	rand:     rand.Float64,
	entering: map[*game.Player]bool{},
	passes:   map[*game.Player]*pass{},
}

// SetDefinitions installs the cache definitions used to
// resolve Saniboch's npc id, the entry varbits, the entrance
// and vine loc ids and the blessed axe (skillcapes
// precedent). Nil in NoCache mode: varbit sync is skipped
// and the Pay dialogue cannot start (fail-closed).
func SetDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

type resolvedIDs struct {
	sanibochNPC int
	entryFeeVB  int
	permanentVB int
	entranceLoc int
	blessedAxe  int
	vineLocs    map[string]int
}

func (s *state) resolveIDs() resolvedIDs {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idsDone {
		return s.ids
	}
	if s.defs == nil {
		return resolvedIDs{sanibochNPC: -1, entryFeeVB: -1, permanentVB: -1, entranceLoc: -1, blessedAxe: -1}
	}
	ids := resolvedIDs{sanibochNPC: -1, entryFeeVB: -1, permanentVB: -1, entranceLoc: -1, blessedAxe: -1, vineLocs: map[string]int{}}
	if id, ok, err := s.defs.GetNpcId("tribesman_doorman"); err == nil && ok {
		ids.sanibochNPC = id
	}
	if id, ok, err := s.defs.GetLocId("dungeon_tree_closed"); err == nil && ok {
		ids.entranceLoc = id
	}
	if id, ok, err := s.defs.GetObjId("blessed_axe"); err == nil && ok {
		ids.blessedAxe = id
	}
	for _, v := range vines {
		if id, ok, err := s.defs.GetLocId(v.loc); err == nil && ok {
			ids.vineLocs[v.loc] = id
		}
	}
	if names, err := s.defs.GetVarbitNames(); err == nil {
		for id, name := range names {
			switch name {
			case "karam_dungeon_entryfee":
				ids.entryFeeVB = id
			case "karam_dungeon_permanentaccess":
				ids.permanentVB = id
			}
		}
	}
	s.ids, s.idsDone = ids, true
	return ids
}

func (s *state) taskManager() *game.TaskManager {
	if s.tasks != nil {
		return s.tasks
	}
	if s.api != nil {
		return s.api.GetTaskManager()
	}
	return nil
}

func (s *state) objectManager() plugins.ObjectManagerAPI {
	if s.objects != nil {
		return s.objects
	}
	if s.api != nil {
		return s.api.GetObjectManager()
	}
	return nil
}

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *state) later(ticks int, action func()) {
	tm := s.taskManager()
	if tm == nil {
		return
	}
	tm.Schedule(game.NewTask(ticks, func(int64) bool {
		action()
		return true
	}))
}

func boolAttr(p *game.Player, key string) bool {
	v, _ := p.GetAttribute(key).(bool)
	return v
}

func skillLevel(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(skill)
}

// ---- Karamja (volcano) ----

const (
	rocksX, rocksY   = 2856, 3168
	rocksWestX       = 2855
	rocksEastX       = 2858
	dungeonLandingY  = 9568
	caveX, caveY     = 2863, 9571
	ropeX, ropeY     = 2856, 9569
	tzhaarX, tzhaarY = 2480, 5175
)

func sideX(p *game.Player) int {
	if p.Location().X <= rocksX {
		return rocksWestX
	}
	return rocksEastX
}

func (s *state) climbDownRocks(e *plugins.ObjectInteractionEvent) bool {
	if e.Location.X != rocksX || e.Location.Y != rocksY || e.Location.Z != 0 {
		return false
	}
	game.MovePlayerTo(e.Player, game.Location{X: sideX(e.Player), Y: dungeonLandingY, Z: 0})
	return true
}

func (s *state) enterTzhaar(e *plugins.ObjectInteractionEvent) bool {
	if e.Location.X != caveX || e.Location.Y != caveY || e.Location.Z != 0 {
		return false
	}
	game.MovePlayerTo(e.Player, game.Location{X: tzhaarX, Y: tzhaarY, Z: 0})
	return true
}

// claimClimbingRope is Ladders' "does anyone own this?" for
// the rope: it climbs up, beside the rocks.
func (s *state) claimClimbingRope(payload any) {
	req, ok := payload.(*ladders.ClimbClaimEvent)
	if !ok || req == nil || req.Handled || req.Object == nil || req.Player == nil {
		return
	}
	at := req.Object.Location()
	if at.X != ropeX || at.Y != ropeY || at.Z != 0 {
		return
	}
	req.Handled = true
	dest := game.Location{X: sideX(req.Player), Y: rocksY, Z: 0}
	s.emitEvent("ladders:climbUp", &ladders.ClimbEvent{Player: req.Player, Destination: &dest})
}

// ---- Brimhaven Dungeon entry ----

const (
	permanentAttribute = "brimhaven-dungeon:permanent-access"
	entryPaidAttribute = "brimhaven-dungeon:entry-paid"

	sanibochName   = "Saniboch"
	coinsID        = 995
	entryFee       = 875
	permanentFee   = 1000000
	enterAnim      = 832 // human_pickuptable
	insideX        = 2713
	insideY        = 9564
	exitLocID      = 20878 // karam_dungeon_exit
	exitX, exitY   = 2714, 9564
	exitToX        = 2745
	exitToY        = 3152
	notEnoughStep  = "-AWo6p"
	payOnceMessage = "You give Saniboch 875 coins."
	payPermMessage = "You give Saniboch 1,000,000 coins for permanent access to the dungeon."
	thanksOnce     = "Many thanks. You may now pass the door. May your death be a glorious one!"
)

var payVariants = struct{ permanent, paid, poor, once, menu string }{
	permanent: "standard-dialogue-right-click-pay-option-if-the-player-has-paid-for-permanent-access",
	paid:      "standard-dialogue-right-click-pay-option-if-the-player-has-paid-to-enter-once",
	poor:      "standard-dialogue-right-click-pay-option-if-the-player-does-not-have-at-least-875-coins-and-has-not-paid-for-permanent-access",
	once:      "standard-dialogue-right-click-pay-option-if-the-player-has-at-least-875-coins-but-less-than-1-million-coins",
	menu:      "standard-dialogue-right-click-pay-option-if-the-player-has-not-paid-for-permanent-access",
}

func coins(p *game.Player) int { return p.Inventory().GetAmount(coinsID) }
func hasPermanent(p *game.Player) bool {
	return boolAttr(p, permanentAttribute)
}
func hasPaidEntry(p *game.Player) bool { return boolAttr(p, entryPaidAttribute) }
func mayEnter(p *game.Player) bool     { return hasPermanent(p) || hasPaidEntry(p) }

func (s *state) syncVarbits(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	ids := s.resolveIDs()
	if ids.entryFeeVB >= 0 {
		v := 0
		if hasPaidEntry(p) {
			v = 1
		}
		snd.SendVarbit(ids.entryFeeVB, v)
	}
	if ids.permanentVB >= 0 {
		v := 0
		if hasPermanent(p) {
			v = 1
		}
		snd.SendVarbit(ids.permanentVB, v)
	}
}

func (s *state) conditions(p *game.Player) map[string]bool {
	paid := mayEnter(p)
	carried := coins(p)
	return map[string]bool{
		"If the entry cost has already been paid, or if the player has paid for permanent access:": paid,
		"If the entry cost has not been paid:":                                                     !paid,
		"If the player has at least 875 coins with them:":                                          carried >= entryFee,
		"If the player does not have at least 1,000,000 coins:":                                    carried < permanentFee,
		"If the player has at least 1,000,000 coins:":                                              carried >= permanentFee,
	}
}

func (s *state) answerCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e.Definition == nil || e.Definition.Name() != sanibochName {
		return nil
	}
	// The transcript's first "at least 875" condition leads to
	// "I haven't got that much money with me.", so it is the
	// other way round.
	if e.HasStepID && e.StepID == notEnoughStep {
		return plugins.BoolPtr(coins(e.Player) < entryFee)
	}
	if answer, ok := s.conditions(e.Player)[e.Text]; ok {
		return plugins.BoolPtr(answer)
	}
	return nil
}

// pay takes the fee if still carried and records what it
// bought. False when they can't pay.
func (s *state) pay(p *game.Player, fee int, attribute string) bool {
	if coins(p) < fee {
		return false
	}
	p.Inventory().DeleteNumber(coinsID, fee)
	p.Inventory().RefreshItems()
	p.SetAttribute(attribute, true)
	if attribute == permanentAttribute {
		p.SetAttribute(entryPaidAttribute, false)
	}
	s.syncVarbits(p)
	return true
}

func (s *state) dialogueAction(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.Kind != "message" || ev.DefinitionName != sanibochName {
		return
	}
	p := ev.Player
	once := ev.Text == payOnceMessage
	if !once && ev.Text != payPermMessage {
		return
	}
	if (once && mayEnter(p)) || (!once && hasPermanent(p)) {
		ev.Handled = true
		return
	}
	fee, attribute := permanentFee, permanentAttribute
	if once {
		fee, attribute = entryFee, entryPaidAttribute
	}
	if !s.pay(p, fee, attribute) {
		ev.Handled = true
		s.startPayment(p, ev.NPC, payVariants.poor)
		return
	}
	ev.Box = &game.NpcDialogueBox{Items: []int{coinsID}}
}

// payOnceOnYes rewrites "Pay 875 coins to enter?" Yes to the
// one-visit payment and his thanks.
func payOnceOnYes(steps []definition.DialogueStep) []definition.DialogueStep {
	out := make([]definition.DialogueStep, len(steps))
	copy(out, steps)
	for i, step := range out {
		if step.Type != "choice" {
			continue
		}
		options := make([]definition.DialogueOptionStep, len(step.Options))
		copy(options, step.Options)
		for j, option := range options {
			if option.Text == "Yes" {
				options[j].Steps = []definition.DialogueStep{
					{Type: "message", Text: payOnceMessage, HasText: true},
					{NPCText: thanksOnce, HasNPC: true},
				}
			}
		}
		out[i].Options = options
	}
	return out
}

func (s *state) payVariant(p *game.Player) string {
	switch {
	case hasPermanent(p):
		return payVariants.permanent
	case hasPaidEntry(p):
		return payVariants.paid
	case coins(p) < entryFee:
		return payVariants.poor
	case coins(p) < permanentFee:
		return payVariants.once
	default:
		return payVariants.menu
	}
}

func (s *state) startPayment(p *game.Player, npc *game.NPC, variant string) {
	if variant == "" {
		variant = s.payVariant(p)
	}
	req := &game.StartNamedRequest{
		Player:         p,
		NPC:            npc,
		DefinitionName: sanibochName,
		Variant:        variant,
		HasVariant:     true,
		Exact:          true,
	}
	if id := s.resolveIDs().sanibochNPC; id >= 0 {
		req.NPCID, req.HasNPCID = id, true
	}
	if variant == payVariants.once {
		req.Select = payOnceOnYes
	}
	s.emitEvent(plugins.NpcDialogueStartEventName, req)
}

func (s *state) payOption(e *plugins.NpcInteractionEvent) bool {
	s.startPayment(e.Player, e.NPC, "")
	return true
}

func (s *state) isEntrance(e *plugins.ObjectInteractionEvent) bool {
	if id := s.resolveIDs().entranceLoc; id >= 0 {
		return e.ObjectID == id
	}
	return true // name-matched handler, no cache to check against
}

func (s *state) payAtEntrance(e *plugins.ObjectInteractionEvent) bool {
	if !s.isEntrance(e) {
		return false
	}
	s.startPayment(e.Player, nil, "")
	return true
}

func (s *state) goInside(p *game.Player, start game.Location) {
	s.mu.Lock()
	delete(s.entering, p)
	s.mu.Unlock()
	if q := p.MovementQueue(); q != nil {
		q.SetBlockMovement(false)
	}
	if !p.IsRegistered() || skillLevel(p, game.SkillHitpoints) <= 0 ||
		p.Location() != start || !mayEnter(p) {
		return
	}
	if !hasPermanent(p) {
		p.SetAttribute(entryPaidAttribute, false)
		s.syncVarbits(p)
	}
	game.MovePlayerTo(p, game.Location{X: insideX, Y: insideY, Z: 0})
}

func (s *state) enter(e *plugins.ObjectInteractionEvent) bool {
	if !s.isEntrance(e) {
		return false
	}
	p := e.Player
	s.mu.Lock()
	already := s.entering[p]
	s.mu.Unlock()
	if already {
		return true
	}
	if !mayEnter(p) {
		s.startPayment(p, nil, "")
		return true
	}
	q := p.MovementQueue()
	if q != nil && q.IsMovementBlocked() {
		return true
	}
	s.mu.Lock()
	s.entering[p] = true
	s.mu.Unlock()
	if q != nil {
		q.SetBlockMovement(true)
		q.Reset(true)
	}
	p.PerformAnimation(enterAnim, 0)
	start := p.Location()
	s.later(1, func() { s.goInside(p, start) })
	return true
}

// exitDungeon is the karam_dungeon_exit loc teleport
// (20878 "Leave" at 2714,9564 -> 2745,3152, tick 0).
func (s *state) exitDungeon(e *plugins.ObjectInteractionEvent) bool {
	if e.Location.X != exitX || e.Location.Y != exitY || e.Location.Z != 0 {
		return false
	}
	game.MovePlayerTo(e.Player, game.Location{X: exitToX, Y: exitToY, Z: 0})
	return true
}

// ---- Brimhaven Dungeon vines ----

// VinesCutEvent is the "brimhaven-dungeon:vines-cut" payload.
type VinesCutEvent struct {
	Player *game.Player
	Vine   string
	Inward bool
}

type vine struct {
	loc   string
	at    game.Location
	outer game.Location
	inner game.Location
	level int
}

// vines is brimhaven-dungeon.json's vine table, transcribed:
// outer is the side nearer the entrance (axe + level needed
// from there, neither from inner).
var vines = []vine{
	{"karam_dungeon_vineblocking1", game.Location{X: 2690, Y: 9564}, game.Location{X: 2691, Y: 9564}, game.Location{X: 2689, Y: 9564}, 10},
	{"karam_dungeon_vineblocking2", game.Location{X: 2683, Y: 9569}, game.Location{X: 2683, Y: 9568}, game.Location{X: 2683, Y: 9570}, 27},
	{"karam_dungeon_vineblocking3", game.Location{X: 2673, Y: 9499}, game.Location{X: 2672, Y: 9499}, game.Location{X: 2674, Y: 9499}, 22},
	{"karam_dungeon_vineblocking4", game.Location{X: 2675, Y: 9479}, game.Location{X: 2674, Y: 9479}, game.Location{X: 2676, Y: 9479}, 34},
	{"karam_dungeon_vineblocking5", game.Location{X: 2694, Y: 9482}, game.Location{X: 2693, Y: 9482}, game.Location{X: 2695, Y: 9482}, 34},
}

// cutChanceChart is brimhaven-dungeon.json's cutChance,
// transcribed (the normal tree's chart; crystal like dragon).
var cutChanceChart = [][2]int{
	{64, 200}, {96, 300}, {128, 400}, {144, 450},
	{160, 500}, {192, 600}, {224, 700}, {240, 750},
}

const (
	tryMessage     = "You try to chop through the vines."
	successMessage = "You hack your way through the vines."
	noAxeMessage   = "You don't have an axe which you can use."
	rollTicks      = 2
	swingTicks     = 4
	regrowTicks    = 1
	passTicks      = 2
)

func cutChance(level int, axe *woodcutting.Axe) float64 {
	row := cutChanceChart[min(axe.Tier, len(cutChanceChart)-1)]
	successes := 1 + row[0]*(99-level)/98 + row[1]*(level-1)/98
	return min(1, float64(successes)/256)
}

// bestAxe is every axe held or wielded, best usable first,
// as Woodcutting judges them; the blessed axe doesn't cut.
func (s *state) bestAxe(p *game.Player) *woodcutting.Axe {
	excluded := s.resolveIDs().blessedAxe
	seen := map[int]bool{}
	var held []int
	if eq := p.Equipment(); eq != nil {
		held = append(held, eq.ItemAt(game.WeaponSlot).ID())
	}
	for _, item := range p.Inventory().Items() {
		held = append(held, item.ID())
	}
	var best *woodcutting.Axe
	for _, id := range held {
		if id <= 0 || id == excluded || seen[id] {
			continue
		}
		seen[id] = true
		itemID := id
		req := &woodcutting.AxeRequest{Player: p, ItemID: &itemID}
		s.emitEvent("woodcutting:axe", req)
		if req.Axe != nil && (best == nil || req.Axe.Tier > best.Tier) {
			best = req.Axe
		}
	}
	return best
}

func (s *state) liveVine(v *vine, clickedID int) plugins.GameObject {
	objects := s.objectManager()
	if objects == nil {
		return nil
	}
	id := clickedID
	if resolved, ok := s.resolveIDs().vineLocs[v.loc]; ok {
		id = resolved
	}
	return objects.Get(id, v.at)
}

func (s *state) walkThrough(p *game.Player, v *vine, to game.Location) {
	token := &pass{}
	s.mu.Lock()
	s.passes[p] = token
	s.mu.Unlock()
	q := p.MovementQueue()
	if q == nil {
		return
	}
	q.SetIgnoreClipping(true)
	q.AddSteps(v.at)
	q.AddSteps(to)
	s.later(passTicks, func() {
		s.mu.Lock()
		latest := s.passes[p] == token
		if latest {
			delete(s.passes, p)
		}
		s.mu.Unlock()
		if latest {
			q.SetIgnoreClipping(false)
		}
	})
}

func (s *state) hackThrough(p *game.Player, v *vine, object plugins.GameObject, to game.Location, inward bool) {
	p.SendMessage(successMessage)
	p.PerformAnimation(game.ResetAnimationID, 0)
	snapshot := struct{ id, typ, face int }{object.ID(), object.Type(), object.Face()}
	if objects := s.objectManager(); objects != nil {
		objects.Deregister(object, true)
	}
	s.later(regrowTicks, func() {
		objects := s.objectManager()
		if objects == nil || objects.Get(snapshot.id, v.at) != nil {
			return
		}
		objects.Register(game.NewGameObject(snapshot.id, v.at, snapshot.typ, snapshot.face, nil), true)
	})
	s.walkThrough(p, v, to)
	s.emitEvent("brimhaven-dungeon:vines-cut", &VinesCutEvent{Player: p, Vine: v.loc, Inward: inward})
}

// chopping rolls every 2 ticks; axe nil (by hand, going out)
// never fails. Keyed to the player index so walking off,
// combat or a new action stops it.
func (s *state) chopping(p *game.Player, v *vine, object plugins.GameObject, axe *woodcutting.Axe, to game.Location, inward bool) {
	start := p.Location()
	ticks := 0
	tm := s.taskManager()
	if tm == nil {
		return
	}
	task := game.NewTask(1, func(int64) bool {
		ticks++
		if !p.IsRegistered() || skillLevel(p, game.SkillHitpoints) <= 0 ||
			p.Location() != start || s.liveVine(v, object.ID()) != object {
			return true
		}
		if axe != nil && ticks%swingTicks == rollTicks {
			p.PerformAnimation(axe.AnimationID, 0)
		}
		if ticks%rollTicks != 0 {
			return false
		}
		if axe != nil && s.rand() >= cutChance(skillLevel(p, game.SkillWoodcutting), axe) {
			return false
		}
		s.hackThrough(p, v, object, to, inward)
		return true
	})
	task.Key = p.Index
	tm.Schedule(task)
}

func (s *state) chopDown(e *plugins.ObjectInteractionEvent) bool {
	var v *vine
	for i := range vines {
		if vines[i].at == e.Location {
			v = &vines[i]
			break
		}
	}
	if v == nil {
		return false
	}
	if resolved, ok := s.resolveIDs().vineLocs[v.loc]; ok && e.ObjectID != resolved {
		return false
	}
	p := e.Player
	object := s.liveVine(v, e.ObjectID)
	if object == nil {
		return true
	}
	at := p.Location()
	inward := at == v.outer
	if !inward && at != v.inner {
		return true
	}
	var axe *woodcutting.Axe
	if inward {
		axe = s.bestAxe(p)
		if axe == nil {
			p.SendMessage(noAxeMessage)
			return true
		}
		if skillLevel(p, game.SkillWoodcutting) < v.level {
			p.SendMessage(fmt.Sprintf("You need a Woodcutting level of %d to chop through these vines.", v.level))
			return true
		}
	}
	if tm := s.taskManager(); tm != nil {
		tm.CancelTasks(p.Index)
	}
	face := v.at
	p.SetPositionToFace(&face)
	p.SendMessage(tryMessage)
	if axe != nil {
		p.PerformAnimation(axe.AnimationID, 0)
	}
	to := v.outer
	if inward {
		to = v.inner
	}
	s.chopping(p, v, object, axe, to, inward)
	return true
}

// Plugin values, registered in init.

var KaramjaPlugin = plugins.Plugin{
	Name:        "Karamja",
	Description: "Karamja volcano access: the rocks, cave entrance and climbing rope between the surface and the TzHaar city.",
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.emit = api.EmitCustomEvent
		api.OnObjectInteractionNamed("Rocks", map[string]plugins.ObjectInteractionHandler{
			"Climb-down": shared.climbDownRocks,
		})
		api.OnObjectInteractionNamed("Cave entrance", map[string]plugins.ObjectInteractionHandler{
			"Enter": shared.enterTzhaar,
		})
		api.OnCustomEvent("ladders:climb", shared.claimClimbingRope)
	},
}

var BrimhavenDungeonPlugin = plugins.Plugin{
	Name:        "BrimhavenDungeon",
	Description: "Brimhaven Dungeon access: Saniboch's entry fee, the dungeon entrance and the vines that need an axe to go deeper.",
	Members:     true,
	Register: func(api *plugins.Api) {
		shared.api = api
		shared.emit = api.EmitCustomEvent
		api.PersistAttribute(permanentAttribute, false)
		api.PersistAttribute(entryPaidAttribute, false)
		api.OnPlayerLogin(func(e *plugins.PlayerLoginEvent) { shared.syncVarbits(e.Player) })
		api.OnNpcInteraction(sanibochName, map[string]plugins.NpcInteractionHandler{
			"Pay": shared.payOption,
		})
		api.OnObjectInteractionNamed("Dungeon entrance", map[string]plugins.ObjectInteractionHandler{
			"Enter": shared.enter,
			"Pay":   shared.payAtEntrance,
		})
		api.OnObjectInteractionNamed("Vines", map[string]plugins.ObjectInteractionHandler{
			"Chop-down": shared.chopDown,
		})
		api.OnObjectClick([]int{exitLocID}, 1, shared.exitDungeon)
		api.OnNpcDialogueCondition(shared.answerCondition)
		api.OnCustomEvent("npc-dialogue:action", shared.dialogueAction)
	},
}

func init() {
	plugins.Register(KaramjaPlugin)
	plugins.Register(BrimhavenDungeonPlugin)
}
