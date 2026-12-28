package hunter

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DriftNets.Hunter.js — drift-net fishing (anchors, chase,
// passive capture, harvest, Annette storage use, exit; fossil/
// clue rewards). Citations are line numbers in
// DriftNets.Hunter.js.
//
// SCOPE (plan §1.6): the Fossil Island underwater area plugin
// is NOT in this tree, so the cavern itself cannot be entered:
// enter() fails closed (see driftNetEnter). The anchor /
// chase / harvest / inspect / take-down units are ported in
// full and operate on sessions; a session can only exist via
// enter(), so today every session-gated path fails closed at
// the session check. The paths that fail closed, and why, are
// listed in driftNetEnter and in the Worker D report.

// driftNetInsideTile / driftNetOutsideTile are INSIDE_TILE /
// OUTSIDE_TILE (:11).
var driftNetInsideTile = game.Location{X: 3737, Y: 10299, Z: 1}
var driftNetOutsideTile = game.Location{X: 3729, Y: 10294, Z: 1}

// driftNetDayMs is DAY_MS (:66): a day pass runs to midnight
// UTC.
const driftNetDayMs = 86400000

// driftNetUnlimitedVarbit is UNLIMITED_ACCESS_VARBIT (:67):
// fossil_driftnet_unlimitedaccess.
const driftNetUnlimitedVarbit = 242

// driftNetPassiveMs is the passive capture interval
// (process, :329): one passive shoal per minute. ponytail:
// exact passive timing is unpublished.
const driftNetPassiveMs = 60000

// driftNetChaseTicks is the chase window (chase, :194):
// 30 ticks for the shoal to reach the net.
const driftNetChaseTicks = 30

// driftSession is one player's drift-net session
// (DriftNets.Hunter.js sessions, :7): the private cavern area
// and its fish shoals.
type driftSession struct {
	area *game.PrivateArea
	npcs []*game.NPC
}

// driftChase is one shoal being scared to a net (chase,
// :194): the player, the anchor object id, the net's count /
// last-capture snapshot (the net struct is rebuilt from the
// attribute on every read, so identity is the snapshot, not
// the pointer), and the due tick.
type driftChase struct {
	player *game.Player
	id     int
	count  int
	lastMs int64
	due    int64
}

// driftNet is one set net: count, last capture wall time,
// and the rolled rewards (nil until harvested).
type driftNet struct {
	count   int
	lastMs  int64
	rewards []itemAmount
	hasLoot bool
}

// ensureDriftNetState allocates the DriftNets slice state.
func (s *shared) ensureDriftNetState() {
	if s.driftNetState == nil {
		s.driftNetState = &driftNetState{}
	}
	if s.driftNetState.sessions == nil {
		s.driftNetState.sessions = map[*game.Player]*driftSession{}
	}
	if s.driftNetState.chasing == nil {
		s.driftNetState.chasing = map[*game.NPC]*driftChase{}
	}
}

// ensureDriftNetBases scans the cache for the drift-net
// anchor bases (DriftNets.Hunter.js initialize, :20-25):
// objects whose first transform is DRIFT_NET_ANCHORS. Lazy,
// like the birdhouse bases.
func (s *shared) ensureDriftNetBases() {
	s.ensureDriftNetState()
	if s.driftNetState.bases != nil {
		return
	}
	s.driftNetState.bases = map[int]int{}
	if !s.tablesOK() || s.tables.defs == nil {
		return
	}
	anchorsID := s.resolveLocIDD("DRIFT_NET_ANCHORS")
	if anchorsID <= 0 {
		return
	}
	for id := 0; id < s.tables.defs.GetCounts().Objects; id++ {
		def := s.tables.defs.GetObject(id)
		if def == nil || len(def.Transforms) == 0 || def.Transforms[0] != anchorsID {
			continue
		}
		s.driftNetState.bases[id] = def.TransformVarbit
	}
}

// driftNetAttr is DriftNets.Hunter.js state (:13-16).
func (s *shared) driftNetAttr(p *game.Player) map[string]any {
	m := attrMap(p, driftNetAttribute)
	if _, ok := m["nets"]; !ok {
		m["nets"] = map[string]any{}
	}
	if _, ok := m["stored"]; !ok {
		m["stored"] = 0
	}
	if _, ok := m["until"]; !ok {
		m["until"] = 0
	}
	return m
}

// driftNetNets reads the player's set nets as driftNet
// structs, keyed by anchor object id.
func (s *shared) driftNetNets(p *game.Player) map[int]*driftNet {
	out := map[int]*driftNet{}
	raw, _ := s.driftNetAttr(p)["nets"].(map[string]any)
	for key, v := range raw {
		m, _ := v.(map[string]any)
		if m == nil {
			continue
		}
		id := 0
		for _, c := range key {
			if c < '0' || c > '9' {
				id = -1
				break
			}
			id = id*10 + int(c-'0')
		}
		if id <= 0 {
			continue
		}
		net := &driftNet{count: attrInt(m["count"]), lastMs: attrInt64(m["last"])}
		if rewards, ok := m["rewards"].([]itemAmount); ok {
			net.rewards = rewards
			net.hasLoot = true
		} else if list, ok := m["rewards"].([]any); ok {
			for _, entry := range list {
				if pair, ok := entry.(map[string]any); ok {
					net.rewards = append(net.rewards, itemAmount{ID: attrInt(pair["id"]), Amount: attrInt(pair["amount"])})
				}
			}
			net.hasLoot = len(net.rewards) > 0
		}
		out[id] = net
	}
	return out
}

// driftNetSaveNet writes one net back to the attribute.
func (s *shared) driftNetSaveNet(p *game.Player, id int, net *driftNet) {
	attr := s.driftNetAttr(p)
	raw, _ := attr["nets"].(map[string]any)
	if raw == nil {
		raw = map[string]any{}
		attr["nets"] = raw
	}
	key := itoa(id)
	if net == nil {
		delete(raw, key)
		return
	}
	m := map[string]any{"count": net.count, "last": net.lastMs}
	if net.hasLoot {
		m["rewards"] = net.rewards
	}
	raw[key] = m
}

// itoa is strconv.Itoa without importing strconv here (the
// helper lives in birdhouses.go's file scope via strconv —
// kept local for symmetry with the other slice files).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// driftNetLevels is DriftNets.Hunter.js levels (:71-74): 44
// Hunter and 47 Fishing (max levels).
func (s *shared) driftNetLevels(p *game.Player) bool {
	if p == nil || p.Skills() == nil {
		return false
	}
	return p.Skills().MaxLevel(game.SkillHunter) >= 44 && p.Skills().MaxLevel(game.SkillFishing) >= 47
}

// driftNetPermitted is DriftNets.Hunter.js permitted (:27-31):
// levels plus Bone Voyage.
func (s *shared) driftNetPermitted(p *game.Player) bool {
	return s.driftNetLevels(p) && s.questComplete(p, "bone_voyage")
}

// driftNetHasAccess is DriftNets.Hunter.js hasAccess (:76-79).
func (s *shared) driftNetHasAccess(p *game.Player) bool {
	until := attrInt64(s.driftNetAttr(p)["until"])
	return until == -1 || until > s.nowFunc().UnixMilli()
}

// driftNetBuyDay is DriftNets.Hunter.js buyDay (:82-86): a day
// pass to midnight UTC for 200 numulites.
func (s *shared) driftNetBuyDay(p *game.Player) bool {
	if !s.exchange(p, []itemAmount{{ID: s.resolveItemIDD("NUMULITE"), Amount: 200}}, nil, true) {
		return false
	}
	now := s.nowFunc().UnixMilli()
	s.driftNetAttr(p)["until"] = (now/driftNetDayMs + 1) * driftNetDayMs
	return true
}

// driftNetBuyPermanent is DriftNets.Hunter.js buyPermanent
// (:88-93): permanent access for 20,000 numulites.
func (s *shared) driftNetBuyPermanent(p *game.Player) bool {
	if !s.exchange(p, []itemAmount{{ID: s.resolveItemIDD("NUMULITE"), Amount: 20000}}, nil, true) {
		return false
	}
	s.driftNetAttr(p)["until"] = int64(-1)
	s.driftNetSync(p)
	return true
}

// driftNetEnter is DriftNets.Hunter.js enter (:33-64), FAIL
// CLOSED: the cavern is reached by rowboats in
// plugins/areas/FossilIslandUnderwater.plugin.js, a separate
// area plugin NOT in this tree (plan §1.6), and Go has no seam
// to clone the cavern's map objects (MapObjects /
// RegionManager.loadMapFiles) into a private area — without
// the anchor objects and the shoal spawns there is no cavern
// to enter. The gates still run (levels/quest/access), and the
// player is told why; every session-gated unit below then
// fails closed at its session check. When the underwater area
// lands, enter() is where the private area, the anchor clones
// and the 11 shoal spawns belong.
func (s *shared) driftNetEnter(p *game.Player) {
	if p == nil {
		return
	}
	if !s.driftNetPermitted(p) {
		p.SendMessage("You need Bone Voyage, 44 Hunter and 47 Fishing to enter.")
		return
	}
	if !s.driftNetHasAccess(p) {
		p.SendMessage("Pay Ceto for access first.")
		return
	}
	p.SendMessage("The drift net cavern is not reachable yet.")
}

// driftNetInCavern is DriftNets.Hunter.js inCavern (:322-324).
func driftNetInCavern(loc game.Location) bool {
	return loc.Z == 1 && loc.X >= 3730 && loc.X <= 3752 && loc.Y >= 10285 && loc.Y <= 10305
}

// driftNetLogin is DriftNets.Hunter.js login (:95-102): a
// player logging in inside the cavern re-enters when still
// permitted, else is moved outside.
func (s *shared) driftNetLogin(p *game.Player) {
	if p == nil {
		return
	}
	if driftNetInCavern(p.Location()) {
		if s.driftNetPermitted(p) && s.driftNetHasAccess(p) {
			s.driftNetEnter(p)
		}
		if driftNetInCavern(p.Location()) {
			p.SetLocation(driftNetOutsideTile)
		}
	}
	s.driftNetSync(p)
}

// driftNetSync is DriftNets.Hunter.js sync (:104-110): the
// unlimited-access varbit and one varbit per anchor base.
func (s *shared) driftNetSync(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureDriftNetBases()
	until := attrInt64(s.driftNetAttr(p)["until"])
	access := 0
	if until == -1 {
		access = 1
	}
	hunterSendVarbit(p, driftNetUnlimitedVarbit, access)
	nets := s.driftNetNets(p)
	for id, varbit := range s.driftNetState.bases {
		value := 0
		if net, ok := nets[id]; ok {
			switch {
			case net.count >= 10:
				value = 3
			case net.count > 0:
				value = 2
			default:
				value = 1
			}
		}
		hunterSendVarbit(p, varbit, value)
	}
}

// driftNetExperience is DriftNets.Hunter.js experience
// (:113-117): XP scales to level 70 in both skills.
func driftNetExperience(level int, hunter bool) float64 {
	l := level
	if l > 70 {
		l = 70
	}
	if hunter {
		return float64(int((float64(l*l)/100+0.75*float64(l))*10)) / 10
	}
	return float64(int((float64(l*l)/200+0.75*float64(l))*10)) / 10
}

// driftNetAnchor finds a set anchor object in the player's
// session area (anchor, :119-121). Without a session there
// is no anchor: the session's area objects are the clones
// enter() would have made.
func (s *shared) driftNetAnchor(p *game.Player, id int) *game.GameObject {
	s.ensureDriftNetState()
	session := s.driftNetState.sessions[p]
	if session == nil || session.area == nil {
		return nil
	}
	for _, obj := range session.area.GetObjects() {
		if obj != nil && obj.ID() == id {
			return obj
		}
	}
	return nil
}

// driftNetSetup is DriftNets.Hunter.js setup (:123-137).
func (s *shared) driftNetSetup(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetBases()
	if _, ok := s.driftNetState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	obj := asGameObject(event.Object)
	s.ensureDriftNetState()
	if _, ok := s.driftNetState.sessions[p]; !ok {
		return true
	}
	if !s.driftNetPermitted(p) || obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	if _, ok := s.driftNetNets(p)[event.ObjectID]; ok {
		return true
	}
	id := event.ObjectID
	s.begin(p, 2, animNet, func() {
		nets := s.driftNetNets(p)
		if _, ok := nets[id]; ok {
			return
		}
		s.ensureDriftNetState()
		if _, ok := s.driftNetState.sessions[p]; !ok {
			return
		}
		if !s.driftNetPermitted(p) {
			return
		}
		attr := s.driftNetAttr(p)
		if stored := attrInt(attr["stored"]); stored > 0 {
			attr["stored"] = stored - 1
		} else if !s.exchange(p, []itemAmount{{ID: s.resolveItemIDD("DRIFT_NET"), Amount: 1}}, nil, true) {
			return
		}
		s.driftNetSaveNet(p, id, &driftNet{count: 0, lastMs: s.nowFunc().UnixMilli()})
		s.players[p] = true
		s.driftNetSync(p)
	}, nil)
	return true
}

// driftNetCapture is DriftNets.Hunter.js capture (:139-148).
func (s *shared) driftNetCapture(p *game.Player, net *driftNet, active bool) {
	if net == nil || net.count >= 10 || net.hasLoot {
		return
	}
	net.count++
	net.lastMs = s.nowFunc().UnixMilli()
	p.Skills().AddExperience(game.SkillFishing, int(driftNetExperience(p.Skills().MaxLevel(game.SkillFishing), false)))
	if active {
		s.xp(p, driftNetExperience(p.Skills().MaxLevel(game.SkillHunter), true), "drift-net", 0, nil)
	}
	if net.count == 10 {
		p.SendMessage("Your drift net is full.")
	}
	s.driftNetSync(p)
}

// driftNetChase is DriftNets.Hunter.js chase (:162-200).
func (s *shared) driftNetChase(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil || event.NPC == nil {
		return false
	}
	if event.NpcID != s.resolveNPCIDD("FISH_SHOAL") {
		return false
	}
	p := event.Player
	npc := event.NPC
	s.ensureDriftNetState()
	if _, ok := s.driftNetState.sessions[p]; !ok {
		return true
	}
	if !s.nearbyNPC(p, npc, 5) || !s.available(npc) || !s.driftNetPermitted(p) {
		return true
	}
	nets := s.driftNetNets(p)
	var bestID int
	var bestNet *driftNet
	bestDist := -1.0
	for id, net := range nets {
		if net.count >= 10 || net.hasLoot {
			continue
		}
		anchor := s.driftNetAnchor(p, id)
		anchorLoc := npc.Location()
		if anchor != nil {
			anchorLoc = anchor.Location()
		}
		d := distance(anchorLoc, npc.Location())
		if bestNet == nil || d < bestDist {
			bestID, bestNet, bestDist = id, net, d
		}
	}
	if bestNet == nil {
		full := false
		for _, net := range nets {
			if net.count >= 10 {
				full = true
			}
		}
		if full {
			p.SendMessage("All of your drift nets are full.")
		} else {
			p.SendMessage("Set an empty drift net before chasing fish.")
		}
		return true
	}
	id, net := bestID, bestNet
	s.reserve(npc)
	cancel := func() { s.releaseReservation(npc) }
	if !s.begin(p, 2, animNet, func() {
		cancel()
		nets := s.driftNetNets(p)
		cur, ok := nets[id]
		if !ok || cur.count != net.count || cur.lastMs != net.lastMs || net.count >= 10 || net.hasLoot {
			return
		}
		s.ensureDriftNetState()
		if _, ok := s.driftNetState.sessions[p]; !ok {
			return
		}
		if !s.available(npc) || !s.nearbyNPC(p, npc, 5) || !s.driftNetPermitted(p) {
			return
		}
		weapon := p.Equipment().ItemAt(game.WeaponSlot).ID()
		scare := 0.5
		for _, key := range []string{"MERFOLK_TRIDENT", "TRIDENT_OF_THE_SEAS", "TRIDENT_OF_THE_SWAMP", "DRAGON_HARPOON"} {
			if weapon == s.resolveItemIDD(key) {
				scare = 0.8
			}
		}
		// ponytail: Wiki does not publish scare odds; 0.5 /
		// 0.8 with a trident-class weapon are explicit
		// approximations (chase, :183-187).
		if mathRandFloat64() >= scare {
			p.SendMessage("The fish shoal evades you.")
			return
		}
		s.driftNetState.chasing[npc] = &driftChase{player: p, id: id, count: net.count, lastMs: net.lastMs, due: s.tick + driftNetChaseTicks}
		p.SendMessage("You scare the fish shoal towards your drift net.")
	}, cancel) {
		cancel()
	}
	return true
}

// driftNetFossil is DriftNets.Hunter.js fossil (:204-215):
// `fossils` multiplies the unidentified fossils' chances (not
// numulite's): a league fragment's.
func (s *shared) driftNetFossil(factor, max, fossils int) []itemAmount {
	draw := mathRandFloat64()
	cumulative := 9 * float64(factor) / 175
	if draw < cumulative {
		return []itemAmount{{ID: s.resolveItemIDD("NUMULITE"), Amount: roll(5, max)}}
	}
	for _, entry := range []struct {
		key     string
		divisor float64
	}{
		{"UNIDENTIFIED_SMALL_FOSSIL", 350}, {"UNIDENTIFIED_MEDIUM_FOSSIL", 700},
		{"UNIDENTIFIED_LARGE_FOSSIL", 875}, {"UNIDENTIFIED_RARE_FOSSIL", 3500},
	} {
		f := fossils
		if f < 1 {
			f = 1
		}
		cumulative += float64(factor) * float64(f) / entry.divisor
		if draw < cumulative {
			if id := s.resolveItemIDD(entry.key); id > 0 {
				return []itemAmount{{ID: id, Amount: 1}}
			}
			return nil
		}
	}
	return nil
}

// driftNetRewards is DriftNets.Hunter.js rewards (:217-243).
func (s *shared) driftNetRewards(p *game.Player, count int) []itemAmount {
	fish := []int{
		s.resolveItemIDD("OYSTER"), s.resolveItemIDD("PUFFERFISH"),
		s.resolveItemIDD("RAW_ANCHOVIES"), s.resolveItemIDD("RAW_SARDINE"), s.resolveItemIDD("RAW_TUNA"),
	}
	fishing := p.Skills().MaxLevel(game.SkillFishing)
	for _, gate := range []struct {
		min int
		key string
	}{
		{50, "RAW_LOBSTER"}, {60, "RAW_SWORDFISH"}, {70, "RAW_SHARK"},
		{80, "RAW_SEA_TURTLE"}, {90, "RAW_MANTA_RAY"},
	} {
		if fishing >= gate.min {
			fish = append(fish, s.resolveItemIDD(gate.key))
		}
	}
	clueID := s.resolveItemIDD("CLUE_BOTTLE_MEDIUM_")
	if s.questComplete(p, "x_marks_the_spot") {
		clueID = s.resolveItemIDD("SCROLL_BOX_MEDIUM_")
	}
	boost := map[string]any{"player": p, "vessel": "bottle", "tier": "medium", "multiplier": 1}
	s.emitEvent("treasure-trails:vessel-chance", boost)
	bottleOneIn := 600
	if m, ok := boost["multiplier"].(float64); ok && m > 1 {
		bottleOneIn = maxInt(1, int(600/m))
	} else if m, ok := boost["multiplier"].(int); ok && m > 1 {
		bottleOneIn = maxInt(1, 600/m)
	}
	fossils := map[string]any{"player": p, "minigame": "fossil-island", "kind": "fossil", "multiplier": 1}
	s.emitEvent("minigame:chance", fossils)
	fossilMult := 1
	if m, ok := fossils["multiplier"].(float64); ok {
		fossilMult = int(m)
	} else if m, ok := fossils["multiplier"].(int); ok {
		fossilMult = m
	}
	result := []itemAmount{}
	for i := 0; i < count; i++ {
		if roll(1, 25) == 1 {
			if f := s.driftNetFossil(3, 14, fossilMult); f != nil {
				result = append(result, f...)
			}
		} else if allowed, ok := boost["allowed"].(bool); !ok || allowed {
			if roll(1, bottleOneIn) == 1 {
				unavailable := s.ownsClue(p, "MEDIUM")
				for _, it := range result {
					if it.ID == clueID {
						unavailable = true
					}
				}
				if unavailable {
					result = append(result, itemAmount{ID: s.resolveItemIDD("PUFFERFISH"), Amount: 1})
					s.emitEvent("treasure-trails:missed-clue", map[string]any{"player": p, "tier": "medium"})
				} else {
					result = append(result, itemAmount{ID: clueID, Amount: 1})
				}
			} else {
				result = append(result, itemAmount{ID: fish[roll(0, len(fish)-1)], Amount: 1})
			}
		} else {
			result = append(result, itemAmount{ID: fish[roll(0, len(fish)-1)], Amount: 1})
		}
	}
	return result
}

// driftNetBank is DriftNets.Hunter.js bank (:245-257): bank
// the catch for 5 numulites.
func (s *shared) driftNetBank(p *game.Player, items []itemAmount) bool {
	if p == nil {
		return false
	}
	// Preflight the bank plan: no tab overflows, no stack
	// overflows.
	plan := map[int]map[int]int{}
	for _, it := range items {
		tab := game.BankGetTabForItem(p, it.ID)
		bank := p.Bank(tab)
		if bank == nil {
			return false
		}
		m := plan[tab]
		if m == nil {
			m = map[int]int{}
			for _, item := range bank.Items() {
				if item.ID() > 0 {
					m[item.ID()] = item.Amount()
				}
			}
			plan[tab] = m
		}
		m[it.ID] += it.Amount
		if len(m) > bank.Capacity() || m[it.ID] > 2147483647 {
			return false
		}
	}
	if !s.exchange(p, []itemAmount{{ID: s.resolveItemIDD("NUMULITE"), Amount: 5}}, nil, true) {
		return false
	}
	for _, it := range items {
		p.Bank(game.BankGetTabForItem(p, it.ID)).Adds(it.ID, it.Amount)
	}
	return true
}

// driftNetHarvest is DriftNets.Hunter.js harvest (:259-267).
func (s *shared) driftNetHarvest(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetBases()
	if _, ok := s.driftNetState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	nets := s.driftNetNets(p)
	net, ok := nets[event.ObjectID]
	if !ok {
		return true
	}
	s.ensureDriftNetState()
	if _, ok := s.driftNetState.sessions[p]; !ok {
		return true
	}
	obj := asGameObject(event.Object)
	if obj == nil || !s.nearbyObject(p, obj) {
		return true
	}
	if !net.hasLoot {
		net.rewards = s.driftNetRewards(p, net.count)
		net.hasLoot = true
		s.driftNetSaveNet(p, event.ObjectID, net)
	}
	id := event.ObjectID
	s.choose(p, []choiceEntry{
		{"Take catch", func() { s.driftNetFinish(p, id, net, "take") }},
		{"Bank catch (5 numulite)", func() { s.driftNetFinish(p, id, net, "bank") }},
		{"Discard catch", func() { s.driftNetFinish(p, id, net, "discard") }},
	}, func() bool {
		target := s.driftNetAnchor(p, id)
		return target != nil && s.nearbyObject(p, target)
	})
	return true
}

// driftNetFinish is DriftNets.Hunter.js finish (:269-281).
func (s *shared) driftNetFinish(p *game.Player, id int, net *driftNet, mode string) {
	if p == nil || net == nil {
		return
	}
	s.ensureDriftNetState()
	session, ok := s.driftNetState.sessions[p]
	if !ok {
		return
	}
	nets := s.driftNetNets(p)
	if cur, ok := nets[id]; !ok || cur.count != net.count || cur.lastMs != net.lastMs {
		return
	}
	if p.PrivateArea() != session.area {
		return
	}
	if !active(p) {
		return
	}
	target := s.driftNetAnchor(p, id)
	if target == nil || !s.nearbyObject(p, target) {
		return
	}
	switch mode {
	case "take":
		remaining := []itemAmount{}
		for _, item := range net.rewards {
			if !s.exchange(p, nil, []itemAmount{item}, true) {
				remaining = append(remaining, item)
			}
		}
		net.rewards = remaining
		net.hasLoot = len(remaining) > 0
		if len(remaining) > 0 {
			p.Inventory().Full()
			s.driftNetSaveNet(p, id, net)
			return
		}
	case "bank":
		if !s.driftNetBank(p, net.rewards) {
			return
		}
	}
	s.driftNetSaveNet(p, id, nil)
	s.driftNetSync(p)
}

// driftNetInspect is DriftNets.Hunter.js inspect (:283-288).
func (s *shared) driftNetInspect(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetBases()
	if _, ok := s.driftNetState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	if net, ok := s.driftNetNets(p)[event.ObjectID]; ok {
		p.SendMessage("Your drift net holds " + itoa(net.count) + "/10 fish shoals.")
	} else {
		p.SendMessage("No drift net is set here.")
	}
	return true
}

// driftNetTakeDown is DriftNets.Hunter.js takeDown (:290-299).
func (s *shared) driftNetTakeDown(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetBases()
	if _, ok := s.driftNetState.bases[event.ObjectID]; !ok {
		return false
	}
	p := event.Player
	nets := s.driftNetNets(p)
	net, ok := nets[event.ObjectID]
	if ok && net.count > 0 {
		return s.driftNetHarvest(event)
	}
	if net == nil {
		return true
	}
	s.ensureDriftNetState()
	obj := asGameObject(event.Object)
	if _, hasSession := s.driftNetState.sessions[p]; hasSession && obj != nil && s.nearbyObject(p, obj) &&
		s.exchange(p, nil, []itemAmount{{ID: s.resolveItemIDD("DRIFT_NET"), Amount: 1}}, true) {
		s.driftNetSaveNet(p, event.ObjectID, nil)
		s.driftNetSync(p)
	}
	return true
}

// driftNetUse is DriftNets.Hunter.js use (:301-305), the
// item-on-object step of the runtime objectUse dispatch: a
// drift net used on an anchor sets it up.
func (s *shared) driftNetUse(event *plugins.ItemOnObjectEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetBases()
	if _, ok := s.driftNetState.bases[event.ObjectID]; !ok {
		return false
	}
	if event.ItemID != s.resolveItemIDD("DRIFT_NET") {
		return false
	}
	return s.driftNetSetup(&plugins.ObjectInteractionEvent{
		Player: event.Player, Object: event.Object, ObjectID: event.ObjectID,
		Location: event.Location,
	})
}

// driftNetExit is DriftNets.Hunter.js exit (:307-312): the
// plant door out of the cavern.
func (s *shared) driftNetExit(event *plugins.ObjectInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.ensureDriftNetState()
	if _, ok := s.driftNetState.sessions[event.Player]; !ok {
		return false
	}
	s.cleanupDriftNets(event.Player)
	event.Player.SetLocation(driftNetOutsideTile)
	return true
}

// cleanupDriftNets is DriftNets.Hunter.js cleanup (:314-320).
func (s *shared) cleanupDriftNets(p *game.Player) {
	if p == nil {
		return
	}
	s.ensureDriftNetState()
	for npc, run := range s.driftNetState.chasing {
		if run.player == p {
			delete(s.driftNetState.chasing, npc)
			s.releaseReservation(npc)
		}
	}
	session, ok := s.driftNetState.sessions[p]
	if !ok {
		return
	}
	delete(s.driftNetState.sessions, p)
	if session.area != nil {
		session.area.Leave(p, false)
		session.area.Destroy()
	}
}

// processDriftNets is DriftNets.Hunter.js process (:326-347).
func (s *shared) processDriftNets() {
	s.ensureDriftNetState()
	// Drowning, a teleport or anything else that moves a
	// player out of the cavern ends their session.
	for p, session := range s.driftNetState.sessions {
		if !active(p) || session.area == nil || p.PrivateArea() != session.area || !driftNetInCavern(p.Location()) {
			s.cleanupDriftNets(p)
		}
	}
	for npc, run := range s.driftNetState.chasing {
		net := s.driftNetNets(run.player)[run.id]
		target := s.driftNetAnchor(run.player, run.id)
		if s.tick >= run.due || npc == nil || !npc.IsRegistered() || !npc.Visible || !active(run.player) ||
			net == nil || net.count != run.count || net.lastMs != run.lastMs || net.count >= 10 || net.hasLoot || target == nil {
			delete(s.driftNetState.chasing, npc)
			s.releaseReservation(npc)
			continue
		}
		// DEVIATION: TS routes the shoal with
		// PathFinder.calculateWalkRoute; Go has no NPC
		// pathfinder seam (MovementQueue.RequestWalk is
		// player-only), so the shoal steps one tile toward
		// the anchor every other tick instead.
		if s.tick%2 == 0 {
			npc.SetLocation(driftStepTowards(npc.Location(), target.Location()))
		}
		if s.footprintDistance(npc.Location(), target) <= 1 {
			s.driftNetCapture(run.player, net, true)
			s.hide(npc, 8, 0)
			delete(s.driftNetState.chasing, npc)
			s.releaseReservation(npc)
			s.driftNetSaveNet(run.player, run.id, net)
		}
	}
	for p := range s.players {
		for id, net := range s.driftNetNets(p) {
			if !net.hasLoot && net.count < 10 && s.nowFunc().UnixMilli()-net.lastMs >= driftNetPassiveMs {
				s.driftNetCapture(p, net, false)
				s.driftNetSaveNet(p, id, net)
			}
		}
	}
}

// driftStepTowards moves one tile (Chebyshev) toward the
// target, for the shoal chase (see processDriftNets).
func driftStepTowards(from, to game.Location) game.Location {
	step := func(a, b int) int {
		switch {
		case a < b:
			return a + 1
		case a > b:
			return a - 1
		default:
			return a
		}
	}
	return game.Location{X: step(from.X, to.X), Y: step(from.Y, to.Y), Z: from.Z}
}

// registerDriftNets wires the DriftNets hooks
// (Hunter.plugin.js:108-114): the fish shoal chase, the
// anchor actions, and the plant-door exit. use rides the
// runtime objectUse dispatch (driftNetUse).
func (s *shared) registerDriftNets(api *plugins.Api) {
	s.ensureDriftNetState()
	s.ensureDriftNetBases()
	api.OnNpcInteraction("Fish shoal", map[string]plugins.NpcInteractionHandler{
		"Chase": s.driftNetChase,
	})
	actions := map[string]plugins.ObjectInteractionHandler{
		"Set up":    s.driftNetSetup,
		"Take down": s.driftNetTakeDown,
		"Harvest":   s.driftNetHarvest,
		"Inspect":   s.driftNetInspect,
	}
	api.OnObjectInteractionNamed("Drift net anchors", actions)
	api.OnObjectInteractionNamed("Drift net (full)", actions)
	api.OnObjectInteractionNamed("Plant door", map[string]plugins.ObjectInteractionHandler{
		"Navigate": s.driftNetExit,
	})
}
