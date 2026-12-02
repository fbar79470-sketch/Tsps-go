package hunter

import (
	"fmt"
	"math"
	"strings"

	"tsps-go/internal/content/woodcutting"
	"tsps-go/internal/game"
)

// Context.Hunter.js helpers, ported one by one. Citations are
// line numbers in Context.Hunter.js. Methods on *shared read
// the tables and the H.* maps; the pure helpers (distance,
// probability, roll) are package functions.

// animIDs are the Hunter animation ids (Context.Hunter.js:5,
// ANIM).
const (
	animSet              = 5208
	animTake             = 5207
	animSmall            = 5212
	animNet              = 6605
	animOldNet           = 6606
	animButterfly        = 5209
	animHands            = 782
	animImplingHands     = 7171
	animImplingCaught    = 6615
	animFalcon           = 5162
	animNoose            = 5255
	animTease            = 5236
	animJump             = 3067
	animBirdhouse        = 7057
	animBirdhouseImcando = 8916
	animKick             = 423
	animPickup           = 827
	animHerbiAppear      = 7687
	animHerbiStun        = 7688
	animHerbiBurrow      = 7690
	animCatFall          = 5234
	animAntelopeFall     = 10928
	// resetAnimation is Animation.DEFAULT_RESET_ANIMATION
	// (65535); game.ResetAnimationID is unexported.
	resetAnimation = 65535
)

// outfitSetText is the full-outfit set-text id in the
// equipment effects panel (Context.Hunter.js:182, enum 3047).
const outfitSetText = 47

// itemAmount is one [item id, amount] pair (the TS [id, amount]
// tuples in exchange/drop/rewardItems).
type itemAmount struct {
	ID     int
	Amount int
}

// level is Context.Hunter.js level (:7-9): the player's
// current level in the skill (Hunter by default).
func level(p *game.Player, skill int) int {
	if p == nil || p.Skills() == nil {
		return 0
	}
	return p.Skills().CurrentLevel(skill)
}

// requireLevel is Context.Hunter.js requireLevel (:11-15).
func requireLevel(p *game.Player, required int, skill int) bool {
	if level(p, skill) >= required {
		return true
	}
	if p != nil {
		p.SendMessage(fmt.Sprintf("You need level %d %s to do this.", required, game.SkillName(skill)))
	}
	return false
}

// hasTool is Context.Hunter.js hasTool (:17-21): the hammer
// id also matches the imcando hammer (either hand) and the
// knife id also matches the fletching knife; the tool may sit
// in the inventory or the equipment. The tool argument is the
// primary id (tables.HammerIDs[0] / tables.KnifeIDs[0]); any
// other id matches itself only.
func (s *shared) hasTool(p *game.Player, tool int) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	ids := []int{tool}
	if tool > 0 && len(s.tables.HammerIDs) > 0 && tool == s.tables.HammerIDs[0] {
		ids = s.tables.HammerIDs
	} else if tool > 0 && len(s.tables.KnifeIDs) > 0 && tool == s.tables.KnifeIDs[0] {
		ids = s.tables.KnifeIDs
	}
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if p.Inventory().Contains(id) {
			return true
		}
		for _, item := range p.Equipment().Items() {
			if item.ID() == id {
				return true
			}
		}
	}
	return false
}

// distance is Context.Hunter.js distance (:23-26): Chebyshev
// distance, or +Inf across planes.
func distance(a, b game.Location) float64 {
	if a.Z != b.Z {
		return math.Inf(1)
	}
	return math.Max(math.Abs(float64(a.X-b.X)), math.Abs(float64(a.Y-b.Y)))
}

// footprintDistance is Context.Hunter.js footprintDistance
// (:28-36): the distance to a loc's whole footprint (drift-net
// anchors are 5x2), rotated with its face. Without definitions
// the footprint reads 1x1.
func (s *shared) footprintDistance(from game.Location, obj *game.GameObject) float64 {
	if obj == nil {
		return math.Inf(1)
	}
	at := obj.Location()
	if from.Z != at.Z {
		return math.Inf(1)
	}
	sizeX, sizeY := 1, 1
	if s.tablesOK() && s.tables.defs != nil {
		if def := s.tables.defs.GetObject(obj.ID()); def != nil {
			sizeX, sizeY = def.SizeX, def.SizeY
		}
	}
	turned := obj.Face()%2 == 1
	width, length := sizeX, sizeY
	if turned {
		width, length = sizeY, sizeX
	}
	gap := func(point, start, size int) float64 {
		return math.Max(0, math.Max(float64(start-point), float64(point-(start+size-1))))
	}
	return math.Max(gap(from.X, at.X, width), gap(from.Y, at.Y, length))
}

// nearbyAt is the core of Context.Hunter.js nearby (:38-42):
// the same private area and within range.
func nearbyAt(p *game.Player, area *game.PrivateArea, reach float64, rng int) bool {
	if p == nil || p.PrivateArea() != area {
		return false
	}
	return reach <= float64(rng)
}

// nearbyObject is nearby for a game object (footprint
// distance); nearbyNPC for an NPC (tile distance); both
// default to range 2 (Context.Hunter.js:38).
func (s *shared) nearbyObject(p *game.Player, obj *game.GameObject, rng ...int) bool {
	if obj == nil {
		return false
	}
	r := 2
	if len(rng) > 0 {
		r = rng[0]
	}
	return nearbyAt(p, obj.PrivateArea(), s.footprintDistance(p.Location(), obj), r)
}

func (s *shared) nearbyNPC(p *game.Player, npc *game.NPC, rng ...int) bool {
	if npc == nil {
		return false
	}
	r := 2
	if len(rng) > 0 {
		r = rng[0]
	}
	return nearbyAt(p, npc.PrivateArea(), distance(p.Location(), npc.Location()), r)
}

// active is Context.Hunter.js active (:44-46): registered with
// hitpoints left.
func active(p *game.Player) bool {
	return p != nil && p.IsRegistered() && p.Skills() != nil && p.Skills().CurrentLevel(game.SkillHitpoints) > 0
}

// available is Context.Hunter.js available (:48-52): a
// registered, visible, living NPC that is not dying, not
// untargetable, not reserved and not hidden.
//
// The untargetable read has no exported getter in Go
// (Combat.SetUntargetable exists; the flag is private), so
// Hunter adds the tiny exported Combat.Untargetable getter
// (internal/game/combat.go) rather than tracking the flag
// itself — a hide() that crashed mid-way would otherwise
// leave the NPC catchable forever.
func (s *shared) available(npc *game.NPC) bool {
	if npc == nil || !npc.IsRegistered() || !npc.Visible || npc.Hitpoints <= 0 || npc.Dying {
		return false
	}
	if npc.GetCombat() != nil && npc.GetCombat().Untargetable() {
		return false
	}
	if s.reserved[npc] {
		return false
	}
	if _, ok := s.hidden[npc]; ok {
		return false
	}
	return true
}

// reserve marks an NPC reserved (Context.Hunter.js H.reserved);
// releaseReservation drops the reservation.
func (s *shared) reserve(npc *game.NPC) {
	if npc == nil {
		return
	}
	s.reserved[npc] = true
}

func (s *shared) releaseReservation(npc *game.NPC) {
	if npc == nil {
		return
	}
	delete(s.reserved, npc)
}

// roll is Context.Hunter.js roll (:54-56): an inclusive
// uniform roll in [min, max].
func roll(min, max int) int {
	if max < min {
		max = min
	}
	return min + int(mathRandFloat64()*float64(max-min+1))
}

// rewardItems is Context.Hunter.js rewardItems (:58-60): each
// loot entry rolls its amount.
func rewardItems(loot []CreatureLootRow) []itemAmount {
	out := make([]itemAmount, 0, len(loot))
	for _, l := range loot {
		out = append(out, itemAmount{ID: l.Item, Amount: roll(l.Min, l.Max)})
	}
	return out
}

// isStackable answers ItemDefinition.forId(id).isStackable
// through the player's definitions, defaulting to
// non-stackable without them.
func (s *shared) isStackable(p *game.Player, id int) bool {
	if p == nil {
		return false
	}
	if src := p.ItemDefinitions(); src != nil {
		return src.IsStackable(id)
	}
	return false
}

// slotsAfter is Context.Hunter.js slotsAfter (:66-85): the
// inventory slots the exchange leaves used, or -1 with ok
// false when it cannot happen (a missing input, a bad item).
func (s *shared) slotsAfter(p *game.Player, remove, add []itemAmount) (int, bool) {
	if p == nil {
		return 0, false
	}
	inv := p.Inventory()
	counts := map[int]int{}
	for _, item := range inv.Items() {
		if item.ID() > 0 && item.Amount() > 0 {
			counts[item.ID()] += item.Amount()
		}
	}
	for _, r := range remove {
		if r.ID <= 0 || r.Amount <= 0 || counts[r.ID] < r.Amount {
			return 0, false
		}
		counts[r.ID] -= r.Amount
	}
	for _, a := range add {
		if a.ID <= 0 || a.Amount <= 0 {
			return 0, false
		}
		total := counts[a.ID] + a.Amount
		if total > 2147483647 {
			return 0, false
		}
		counts[a.ID] = total
	}
	slots := 0
	for id, amount := range counts {
		if amount > 0 {
			if s.isStackable(p, id) {
				slots++
			} else {
				slots += amount
			}
		}
	}
	return slots, true
}

// exchange is Context.Hunter.js exchange (:87-97): preflight
// the complete exchange, including stacks and slots freed by
// inputs, then commit it. It never partially adds.
func (s *shared) exchange(p *game.Player, remove, add []itemAmount, commit bool) bool {
	slots, ok := s.slotsAfter(p, remove, add)
	if !ok || slots > p.Inventory().Capacity() {
		return false
	}
	if commit {
		inv := p.Inventory()
		for _, r := range remove {
			inv.DeleteNumber(r.ID, r.Amount)
		}
		for _, a := range add {
			inv.Adds(a.ID, a.Amount)
		}
	}
	return true
}

// catchRefusal is Context.Hunter.js catchRefusal (:105-114):
// the "You don't have enough inventory space. You need N more
// free slot(s)." line, N being what the inventory is short of;
// when it fits, it fills the inventory instead (inv.full()).
func (s *shared) catchRefusal(p *game.Player, remove, add []itemAmount) {
	slots, ok := s.slotsAfter(p, remove, add)
	short := 0
	if ok {
		short = slots - p.Inventory().Capacity()
	}
	if short <= 0 {
		p.Inventory().Full()
		return
	}
	suffix := "s"
	if short == 1 {
		suffix = ""
	}
	p.SendMessage(fmt.Sprintf("You don't have enough inventory space. You need %d more free slot%s.", short, suffix))
}

// catchExchange is Context.Hunter.js catchExchange (:121-138):
// `exchange` for a catch's loot. Once it fits, an open meat
// or fur pouch takes what it has room for ("storage:gather",
// skill Hunter — the woodcutting.StorageGatherRequest shape,
// answered by the pouch handlers) and the rest goes to the
// inventory.
func (s *shared) catchExchange(p *game.Player, remove, add []itemAmount, commit bool) bool {
	if !s.exchange(p, remove, add, false) {
		return false
	}
	if !commit {
		return true
	}
	inv := p.Inventory()
	for _, r := range remove {
		inv.DeleteNumber(r.ID, r.Amount)
	}
	for _, a := range add {
		req := &woodcutting.StorageGatherRequest{Player: p, ItemID: a.ID, Amount: a.Amount, Stored: 0, Skill: game.SkillHunter}
		s.emitEvent("storage:gather", req)
		left := a.Amount - req.Stored
		if left > 0 {
			inv.Adds(a.ID, left)
		}
	}
	return true
}

// drop is Context.Hunter.js drop (:140-149): stackables drop
// as one stack, everything else one item at a time, at the
// given tile in the given area.
func (s *shared) drop(p *game.Player, items []itemAmount, at game.Location, area *game.PrivateArea) {
	if s.registerGroundItem == nil {
		return
	}
	owner := ""
	if p != nil {
		owner = p.Username
	}
	if area == nil && p != nil {
		area = p.PrivateArea()
	}
	for _, it := range items {
		if it.ID <= 0 || it.Amount <= 0 {
			continue
		}
		if s.isStackable(p, it.ID) {
			ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, owner, at, it.ID, it.Amount, nil, false, -1, false, nil)
			s.registerGroundItem(ground)
		} else {
			for i := 0; i < it.Amount; i++ {
				ground := game.NewItemOnGround(game.GroundItemSeenByPlayer, owner, at, it.ID, 1, nil, false, -1, false, nil)
				s.registerGroundItem(ground)
			}
		}
	}
}

// chinchompaPetBase is Context.Hunter.js chinchompaPetBase
// (:152-158): only chinchompas roll the baby chinchompa
// (Wiki base chances); -1 when the NPC is not one. The
// species comes from the creature row's TS key, never a
// hardcoded id.
func (s *shared) chinchompaPetBase(npcID int) int {
	if !s.tablesOK() {
		return -1
	}
	row := s.tables.CreatureByNPC[npcID]
	if row == nil {
		return -1
	}
	switch row.Key {
	case "CHINCHOMPA":
		return 131395
	case "CARNIVOROUS_CHINCHOMPA":
		return 98373
	case "BLACK_CHINCHOMPA":
		return 82758
	default:
		return -1
	}
}

// xp is Context.Hunter.js xp (:160-164): Hunter XP plus the
// "hunter:success" emit (method, npcId, xp, petBase and any
// extra fields). The amount floors to whole XP for
// AddExperience (the xpGain precedent); the event carries the
// original float.
func (s *shared) xp(p *game.Player, amount float64, method string, npcID int, extra map[string]any) {
	if p == nil {
		return
	}
	p.Skills().AddExperience(game.SkillHunter, int(math.Floor(amount+1e-9)))
	payload := map[string]any{
		"player": p, "skill": game.SkillHunter, "method": method,
		"npcId": npcID, "xp": amount, "petBase": nil,
	}
	if base := s.chinchompaPetBase(npcID); base >= 0 {
		payload["petBase"] = base
	}
	for k, v := range extra {
		payload[k] = v
	}
	s.emitEvent("hunter:success", payload)
}

// probability is Context.Hunter.js probability (:167-169):
// the OSRS Wiki Module:Skilling success chart — rounded
// interpolation on a 256-roll.
func probability(low, high, l int) float64 {
	v := float64(int(math.Floor(float64(low)+float64(high-low)*float64(l-1)/98+0.5))+1) / 256
	return math.Max(0, math.Min(1, v))
}

// outfit is Context.Hunter.js outfit (:171-175): the full
// guild hunter outfit worn.
func (s *shared) outfit(p *game.Player) bool {
	if p == nil || !s.tablesOK() {
		return false
	}
	worn := func(id int) bool {
		if id <= 0 {
			return false
		}
		for _, item := range p.Equipment().Items() {
			if item.ID() == id {
				return true
			}
		}
		return false
	}
	return worn(s.tables.GuildHunterHeadwear) && worn(s.tables.GuildHunterTop) &&
		worn(s.tables.GuildHunterLegs) && worn(s.tables.GuildHunterBoots)
}

// addOutfitSetText is Context.Hunter.js addOutfitSetText
// (:180-185): the full outfit in the equipment effects panel
// (enum 3047, set-text 47); it rides the existing
// equipment:effects event (game.EquipmentEffectsEventName).
func (s *shared) addOutfitSetText(req *game.EquipmentEffectsRequest) {
	if req == nil || req.Player == nil {
		return
	}
	if s.outfit(req.Player) {
		req.SetTexts = append(req.SetTexts, outfitSetText)
	}
}

// outfitCatchBonus is Context.Hunter.js outfitCatchBonus
// (:193-200): headwear 0.2%, top 0.8%, legs 0.6%, boots 0.4%,
// and the whole set another 0.5% (2.5% in all).
func (s *shared) outfitCatchBonus(p *game.Player) float64 {
	if p == nil || !s.tablesOK() {
		return 0
	}
	worn := func(id int) bool {
		if id <= 0 {
			return false
		}
		for _, item := range p.Equipment().Items() {
			if item.ID() == id {
				return true
			}
		}
		return false
	}
	bonus := 0.0
	for _, piece := range []struct {
		id    int
		bonus float64
	}{
		{s.tables.GuildHunterHeadwear, 0.002},
		{s.tables.GuildHunterTop, 0.008},
		{s.tables.GuildHunterLegs, 0.006},
		{s.tables.GuildHunterBoots, 0.004},
	} {
		if worn(piece.id) {
			bonus += piece.bonus
		}
	}
	if s.outfit(p) {
		bonus += 0.005
	}
	return bonus
}

// catchChanceRequest is the "hunter:catch-chance" answerable
// request (Context.Hunter.js chance, :203-209): content may
// raise the chance (a league relic that never fails).
type catchChanceRequest struct {
	Player *game.Player
	NPCID  int
	Chance float64
}

// chance is Context.Hunter.js chance (:203-209): the catch
// roll — the level gate, then the Wiki probability plus the
// caller's bonus plus the outfit bonus, answerable through
// "hunter:catch-chance".
func (s *shared) chance(p *game.Player, creature *CreatureRow, bonus float64, required int) bool {
	if p == nil || creature == nil {
		return false
	}
	l := level(p, game.SkillHunter)
	if l < required {
		return false
	}
	req := &catchChanceRequest{
		Player: p, NPCID: creature.NPC,
		Chance: math.Min(1, probability(creature.Low, creature.High, l)+bonus+s.outfitCatchBonus(p)),
	}
	s.emitEvent("hunter:catch-chance", req)
	return mathRandFloat64() < req.Chance
}

// choiceEntry is one [text, action] entry for choose.
type choiceEntry struct {
	Text string
	Run  func()
}

// choose is Context.Hunter.js choose (:211-219): an
// OptionDialogue whose options arrive one-based; picking one
// re-checks the player is active and (when nearby is given)
// still nearby before running it. nearby is a closure over
// the entity (e.g. func() bool { return s.nearbyNPC(p, npc)
// }); nil skips the check.
func (s *shared) choose(p *game.Player, entries []choiceEntry, nearby func() bool) {
	if p == nil || len(entries) == 0 {
		return
	}
	dm := p.GetDialogueManager()
	if dm == nil {
		return
	}
	texts := make([]string, len(entries))
	for i, e := range entries {
		texts[i] = e.Text
	}
	dialogue := game.NewOptionDialogue(0, dialogueOptionActionFunc(func(option game.DialogueOption) {
		if dm := p.GetDialogueManager(); dm != nil {
			dm.Advance()
		}
		number := int(option)
		if number < 1 || number > len(entries) {
			return
		}
		if !active(p) || (nearby != nil && !nearby()) {
			return
		}
		if run := entries[number-1].Run; run != nil {
			run()
		}
	}), texts...)
	dm.StartDialogues(game.NewDialogueChainBuilder().Add(dialogue))
}

// hunterAction is one running timed Hunter action
// (Context.Hunter.js begin, :234-245).
type hunterAction struct {
	due       int64
	location  game.Location
	area      *game.PrivateArea
	finish    func()
	cancel    func()
	reset     bool
	stepTicks int
	stepDue   int64
	stepRun   func()
	hasStep   bool
}

// beginOption tunes begin.
type beginOption func(*hunterAction)

// withReset sets whether begin resets the animation on finish
// (default true; Context.Hunter.js:232-233).
func withReset(reset bool) beginOption {
	return func(a *hunterAction) { a.reset = reset }
}

// withStep runs run once, that many ticks in, if the action is
// still going (Context.Hunter.js:241-242).
func withStep(ticks int, run func()) beginOption {
	return func(a *hunterAction) {
		a.hasStep = true
		a.stepTicks = ticks
		a.stepRun = run
	}
}

// playerBusy is Player.busy (Player.ts:831-845), the farming
// playerBusy precedent: an open interface, dead, awaiting
// placement, teleporting, in a modal status, or under a force
// movement. A nil player reads busy (fail closed).
func playerBusy(p *game.Player) bool {
	if p == nil {
		return true
	}
	if p.GetInterfaceId() >= 0 {
		return true
	}
	if p.Skills() == nil || p.Skills().CurrentLevel(game.SkillHitpoints) <= 0 {
		return true
	}
	if p.NeedsPlacement {
		return true
	}
	if p.Teleporting() {
		return true
	}
	if p.Status() != game.PlayerStatusNone {
		return true
	}
	return p.ForceMovement() != nil
}

// begin is Context.Hunter.js begin (:234-245): a timed Hunter
// action. It resets the player's animation when it finishes,
// unless reset is false: live leaves the deadfall's
// setting-up, dismantling and baiting animation to play out.
func (s *shared) begin(p *game.Player, ticks, animation int, finish, onCancel func(), opts ...beginOption) bool {
	if !active(p) || playerBusy(p) || s.actions[p] != nil {
		return false
	}
	p.Skills().StopSkillable()
	s.players[p] = true
	action := &hunterAction{
		due:      s.tick + int64(ticks),
		location: p.Location(),
		area:     p.PrivateArea(),
		finish:   finish,
		cancel:   onCancel,
		reset:    true,
	}
	for _, opt := range opts {
		opt(action)
	}
	if action.hasStep {
		action.stepDue = s.tick + int64(action.stepTicks)
	}
	s.actions[p] = action
	if animation >= 0 {
		p.PerformAnimation(animation, 0)
	}
	return true
}

// cancel is Context.Hunter.js cancel (:221-228).
func (s *shared) cancel(p *game.Player) {
	action := s.actions[p]
	if action == nil {
		return
	}
	delete(s.actions, p)
	if action.cancel != nil {
		action.cancel()
	}
	p.PerformAnimation(resetAnimation, 0)
}

// processActions is Context.Hunter.js processActions (:247-260):
// an action cancels when the player moves, changes area, or
// gains/loses a combat target; its mid-action step runs once
// in its window; at its due tick it finishes (resetting the
// animation unless reset is false).
func (s *shared) processActions() {
	for p, action := range s.actions {
		combat := p.GetCombat()
		if !active(p) || p.PrivateArea() != action.area || p.Location() != action.location ||
			(combat != nil && (combat.Target() != nil || combat.Attacker() != nil)) {
			s.cancel(p)
		} else if action.hasStep && s.tick >= action.stepDue && s.tick < action.due {
			run := action.stepRun
			action.stepRun = nil
			action.hasStep = false
			if run != nil {
				run()
			}
		} else if s.tick >= action.due {
			delete(s.actions, p)
			if action.reset {
				p.PerformAnimation(resetAnimation, 0)
			}
			if action.finish != nil {
				action.finish()
			}
		}
	}
}

// hiddenState is one H.hidden entry (Context.Hunter.js hide,
// :262-271).
type hiddenState struct {
	due          int64
	blocked      bool
	untargetable bool
	hideAt       int64
}

// hide is Context.Hunter.js hide (:262-271): the NPC stops
// moving, resets combat, goes untargetable, and vanishes (at
// once, or after animationTicks ticks).
func (s *shared) hide(npc *game.NPC, ticks, animationTicks int) {
	if npc == nil {
		return
	}
	s.releaseReservation(npc)
	queue := npc.MovementQueue()
	s.hidden[npc] = &hiddenState{
		due:          s.tick + int64(ticks),
		blocked:      queue.IsMovementBlocked(),
		untargetable: npc.GetCombat() != nil && npc.GetCombat().Untargetable(),
		hideAt:       s.tick + int64(animationTicks),
	}
	queue.Reset(false)
	queue.SetBlockMovement(true)
	if npc.GetCombat() != nil {
		npc.GetCombat().Reset()
		npc.GetCombat().SetUntargetable(true)
	}
	if animationTicks == 0 {
		npc.Visible = false
	}
}

// reveal is Context.Hunter.js reveal (:273-281): the NPC
// returns to its spawn, restores its movement block and
// untargetable flag, and becomes visible.
func (s *shared) reveal(npc *game.NPC) {
	if npc == nil {
		return
	}
	state := s.hidden[npc]
	delete(s.hidden, npc)
	if state == nil || !npc.IsRegistered() {
		return
	}
	npc.SetLocation(npc.Spawn)
	npc.MovementQueue().SetBlockMovement(state.blocked)
	if npc.GetCombat() != nil {
		npc.GetCombat().SetUntargetable(state.untargetable)
	}
	npc.Visible = true
}

// processHidden is Context.Hunter.js processHidden (:283-288).
func (s *shared) processHidden() {
	for npc, state := range s.hidden {
		if s.tick >= state.due || !npc.IsRegistered() {
			s.reveal(npc)
		} else if s.tick >= state.hideAt && npc.Visible {
			npc.Visible = false
		}
	}
}

// removeObject is Context.Hunter.js removeObject (:290-297):
// deregister the object and detach it from its private area.
// Runtime traps have no base-map counterpart to suppress on
// region reload, so there is no removed-objects bookkeeping.
func (s *shared) removeObject(obj *game.GameObject) {
	if obj == nil {
		return
	}
	if s.deregisterObject != nil {
		s.deregisterObject(obj, true)
	}
	if area := obj.PrivateArea(); area != nil {
		area.DetachObject(obj)
	}
}

// canReceiveClueRequest is the "treasure-trails:can-receive"
// query (Context.Hunter.js ownsClue, :299-307): Allowed
// answers whether the player may receive a clue of the tier;
// nil when unanswered, in which case ownsClue falls back to
// the inventory + bank name scan. (The woodcutting
// CanReceiveClueRequest shape, re-declared locally: no live
// handler answers either type today, so the fallback is what
// runs; the shape is kept so a future handler can answer it.)
type canReceiveClueRequest struct {
	Player  *game.Player
	Tier    string
	Allowed *bool
}

// ownsClue is Context.Hunter.js ownsClue (:299-307).
func (s *shared) ownsClue(p *game.Player, tier string) bool {
	if p == nil {
		return false
	}
	req := &canReceiveClueRequest{Player: p, Tier: tier}
	s.emitEvent("treasure-trails:can-receive", req)
	if req.Allowed != nil {
		return !*req.Allowed
	}
	lower := strings.ToLower(tier)
	names := map[string]bool{
		"Clue scroll (" + lower + ")": true,
		"Clue bottle (" + lower + ")": true,
		"Clue nest (" + lower + ")":   true,
		"Scroll box (" + lower + ")":  true,
	}
	contains := func(items []game.Item) bool {
		for _, item := range items {
			if item.Amount() > 0 && names[s.tables.itemName(item.ID())] {
				return true
			}
		}
		return false
	}
	if contains(p.Inventory().Items()) {
		return true
	}
	for tab := 0; tab < game.TotalBankTabs; tab++ {
		if bank := p.Bank(tab); bank != nil && contains(bank.Items()) {
			return true
		}
	}
	return false
}

// questCompleteRequest is the "quest:is-complete" query
// (Context.Hunter.js questComplete, :309-313): Complete
// answers whether the quest is done; nil when unanswered, in
// which case questComplete falls back to the stage attribute.
// (The fletching QuestStateRequest shape, re-declared locally
// — see canReceiveClueRequest.)
type questCompleteRequest struct {
	Player   *game.Player
	Key      string
	Complete *bool
}

// questComplete is Context.Hunter.js questComplete (:309-313).
func (s *shared) questComplete(p *game.Player, key string) bool {
	if p == nil {
		return false
	}
	req := &questCompleteRequest{Player: p, Key: key}
	s.emitEvent("quest:is-complete", req)
	if req.Complete != nil {
		return *req.Complete
	}
	return s.questStage(p, key) >= 2
}

// questStage is Context.Hunter.js questStage (:315-318).
func (s *shared) questStage(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch value := p.GetAttribute("quest." + key + ".stage").(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

// emitEvent emits a custom event through the hub when loaded,
// else drops it (the farming emit precedent: s.emit is nil
// before hub Load).
func (s *shared) emitEvent(name string, payload any) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit(name, payload)
}

// dialogueOptionActionFunc adapts a plain function to
// game.DialogueOptionAction (the farming precedent).
type dialogueOptionActionFunc func(game.DialogueOption)

// ExecuteOption runs the function.
func (fn dialogueOptionActionFunc) ExecuteOption(option game.DialogueOption) {
	if fn != nil {
		fn(option)
	}
}
