package playerbots

// Slice 2 (Phase 126): scripted activities, skilling loops,
// navigation, and site population. Data transcribed from
// bot-activities.json / bot-sites.json (tiers, templates,
// 12 skilling activities, lumbridge site); behaviour follows
// brain/ActivityRegistry + actions/InteractObject/Fish/Cook/
// Bank + brain/SiteSpawner in reduced Go form (see
// PHASE126_PLAN.md for named gaps: combat/PvP slice 4, sell
// falls back to drop, smelt/light-fire dispositions omitted,
// long routes/shortcuts deferred).

import (
	"sort"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Tier is one bot-activities.json tier band.
type Tier struct {
	SkillMin, SkillMax   int
	CombatMin, CombatMax int
}

var tiers = map[string]Tier{
	"novices":       {1, 19, 3, 30},
	"intermediates": {20, 39, 30, 60},
	"advanced":      {40, 59, 60, 90},
	"experts":       {60, 99, 90, 126},
}

// Activity is one transcribed skilling activity.
type Activity struct {
	ID       string
	Mode     string // woodcutting | mining | fishing
	Skill    int
	Level    int
	Capacity int
	// ObjectNames / Option for gather objects (tree/rock);
	// fishing uses SpotAction on Fishing spot NPCs.
	ObjectNames []string
	Option      string
	SpotAction  string
	ToolIDs     []int // granted on assignment (ensureItem)
	BaitID      int
	Resources   []int // produced item ids (disposition)
	Dishes      []int // cooked ids (fishing)
}

var activities = []Activity{
	{ID: "normal_trees", Mode: "woodcutting", Skill: game.SkillWoodcutting, Level: 1, Capacity: 300,
		ObjectNames: []string{"Tree"}, Option: "Chop down", ToolIDs: []int{1351, 590}, Resources: []int{1511}},
	{ID: "oak_trees", Mode: "woodcutting", Skill: game.SkillWoodcutting, Level: 15, Capacity: 160,
		ObjectNames: []string{"Oak tree"}, Option: "Chop down", ToolIDs: []int{1351, 590}, Resources: []int{1521}},
	{ID: "willow_trees", Mode: "woodcutting", Skill: game.SkillWoodcutting, Level: 30, Capacity: 160,
		ObjectNames: []string{"Willow tree"}, Option: "Chop down", ToolIDs: []int{1351, 590}, Resources: []int{1519}},
	{ID: "yew_trees", Mode: "woodcutting", Skill: game.SkillWoodcutting, Level: 60, Capacity: 160,
		ObjectNames: []string{"Yew tree"}, Option: "Chop down", ToolIDs: []int{1351, 590}, Resources: []int{1515}},
	{ID: "copper_tin_rocks", Mode: "mining", Skill: game.SkillMining, Level: 1, Capacity: 160,
		ObjectNames: []string{"Copper rocks", "Tin rocks"}, Option: "Mine", ToolIDs: []int{1265}, Resources: []int{436, 438}},
	{ID: "iron_rocks", Mode: "mining", Skill: game.SkillMining, Level: 15, Capacity: 160,
		ObjectNames: []string{"Iron rocks"}, Option: "Mine", ToolIDs: []int{1265}, Resources: []int{440}},
	{ID: "coal_rocks", Mode: "mining", Skill: game.SkillMining, Level: 30, Capacity: 160,
		ObjectNames: []string{"Coal rocks"}, Option: "Mine", ToolIDs: []int{1265}, Resources: []int{453}},
	{ID: "mithril_rocks", Mode: "mining", Skill: game.SkillMining, Level: 50, Capacity: 160,
		ObjectNames: []string{"Mithril rocks"}, Option: "Mine", ToolIDs: []int{1265}, Resources: []int{447}},
	{ID: "net_fishing", Mode: "fishing", Skill: game.SkillFishing, Level: 1, Capacity: 160,
		SpotAction: "Net", ToolIDs: []int{303}, Resources: []int{317, 321}, Dishes: []int{315, 319}},
	{ID: "fly_fishing", Mode: "fishing", Skill: game.SkillFishing, Level: 20, Capacity: 160,
		SpotAction: "Lure", ToolIDs: []int{309}, BaitID: 314, Resources: []int{335, 331}, Dishes: []int{333, 329}},
	{ID: "lobster_fishing", Mode: "fishing", Skill: game.SkillFishing, Level: 40, Capacity: 160,
		SpotAction: "Cage", ToolIDs: []int{301}, Resources: []int{377}, Dishes: []int{379}},
	{ID: "harpoon_fishing", Mode: "fishing", Skill: game.SkillFishing, Level: 60, Capacity: 160,
		SpotAction: "Harpoon", ToolIDs: []int{311}, Resources: []int{359, 371}, Dishes: []int{361, 373}},
}

// Activities returns the transcribed registry (tests/status).
func Activities() []Activity { return append([]Activity(nil), activities...) }

// PickActivity is the highest activity for mode the level
// qualifies for (requires gate), or nil.
func PickActivity(mode string, level int) *Activity {
	var best *Activity
	for i := range activities {
		a := &activities[i]
		if a.Mode == mode && level >= a.Level && (best == nil || a.Level > best.Level) {
			best = a
		}
	}
	return best
}

// Site is one bot-sites.json skilling site.
type Site struct {
	ID            string
	Enabled       bool
	X, Y          int
	SwitchMinutes [2]int
	Bots          map[string]int // mode -> count
}

// DefaultSites mirrors shipped bot-sites.json skilling sites
// (lumbridge disabled upstream; PvP hotspots in pvp.go).
func DefaultSites() []Site {
	return []Site{{
		ID: "lumbridge", Enabled: false, X: 3222, Y: 3218,
		SwitchMinutes: [2]int{15, 25},
		Bots:          map[string]int{"woodcutting": 5, "mining": 5, "fishing": 5, "combat_training": 10},
	}}
}

// SitesConfig is the parsed PlayerBots:sites override.
type SitesConfig struct {
	Sites      []Site
	Activities bool // AI bots also skill at their place
	// Slice 4 PvP (opt-in; upstream counts transcribed).
	Hotspots        []Hotspot
	PvpPoolEnabled  bool
	PvpPool         int // cap (upstream botPool 845)
	PvpPerRegion    int // upstream activeRegionBotsPerRegion 16
	RegionOverrides map[string]int
}

// ReadSitesConfig applies overrides over shipped sites:
// {"lumbridge":{"enabled":true,"bots":{"woodcutting":2}}}
// or {"sites":[{...}]}, plus {"activities":true} for AI bots.
func ReadSitesConfig(raw any) SitesConfig {
	out := SitesConfig{Sites: DefaultSites(), Hotspots: DefaultHotspots(), PvpPool: 845, PvpPerRegion: 16}
	m, ok := raw.(map[string]any)
	if !ok {
		return out
	}
	if v, ok := m["activities"].(bool); ok {
		out.Activities = v
	}
	apply := func(id string, sm map[string]any) {
		idx := -1
		for i := range out.Sites {
			if out.Sites[i].ID == id {
				idx = i
			}
		}
		if idx < 0 {
			out.Sites = append(out.Sites, Site{ID: id, Bots: map[string]int{}})
			idx = len(out.Sites) - 1
		}
		s := &out.Sites[idx]
		if v, ok := sm["enabled"].(bool); ok {
			s.Enabled = v
		}
		if v, ok := num(sm["x"]); ok {
			s.X = int(v)
		}
		if v, ok := num(sm["y"]); ok {
			s.Y = int(v)
		}
		if bots, ok := sm["bots"].(map[string]any); ok {
			s.Bots = map[string]int{}
			for mode, c := range bots {
				if n, ok := num(c); ok {
					s.Bots[mode] = int(n)
				} else if tiers, ok := c.(map[string]any); ok {
					total := 0
					for _, tc := range tiers {
						if n, ok := num(tc); ok {
							total += int(n)
						}
					}
					s.Bots[mode] = total
				}
			}
		}
	}
	for key, v := range m {
		if key == "activities" {
			continue
		}
		if key == "pvp" {
			if pm, ok := v.(map[string]any); ok {
				if b, ok := pm["enabled"].(bool); ok {
					out.PvpPoolEnabled = b
				}
				if n, ok := num(pm["pool"]); ok && n >= 0 {
					out.PvpPool = int(n)
				}
				if n, ok := num(pm["perRegion"]); ok && n >= 0 {
					out.PvpPerRegion = int(n)
				}
			}
			continue
		}
		hotspot := false
		for i := range out.Hotspots {
			if out.Hotspots[i].ID == key {
				hotspot = true
				if hm, ok := v.(map[string]any); ok {
					if b, ok := hm["enabled"].(bool); ok {
						out.Hotspots[i].Enabled = b
					}
					if n, ok := num(hm["bots"]); ok && n >= 0 {
						out.Hotspots[i].Bots = int(n)
					}
				}
			}
		}
		if hotspot {
			continue
		}
		if key == "sites" {
			if list, ok := v.([]any); ok {
				for _, e := range list {
					if sm, ok := e.(map[string]any); ok {
						if id, ok := sm["id"].(string); ok {
							apply(id, sm)
						}
					}
				}
			}
			continue
		}
		if sm, ok := v.(map[string]any); ok {
			apply(key, sm)
		}
	}
	return out
}

// SpotNPC is a fishing-spot candidate from the NPC seam.
type SpotNPC struct {
	NPC         *game.NPC
	Name        string
	Actions     []string
	CombatLevel int // slice 4 training bands
}

// SetNpcSeam installs nearby-NPC lookup (cmd/server wiring).
func SetNpcSeam(fn func(loc game.Location, radius int) []SpotNPC) { shared.npcsNear = fn }

type botPhase int

const (
	phaseSeek botPhase = iota
	phaseWalk
	phaseGather
	phaseDispose
)

type botWork struct {
	activity  *Activity
	site      *Site
	modes     []string
	modeIdx   int
	phase     botPhase
	target    game.Location
	targetID  int
	targetNPC *game.NPC
	claimKey  string
	dispose   string // drop | bank | cook
	lastCount int
	stallTill int64
	switchAt  int64
	lastPos   game.Location
	stuckAt   int64
	skips     map[string]int64
}

// bankTiles are known booth tiles for bank disposition.
var bankTiles = []game.Location{
	{X: 3093, Y: 3243}, {X: 3185, Y: 3436}, {X: 2946, Y: 3368},
	{X: 3094, Y: 3491}, {X: 2725, Y: 3491}, {X: 2809, Y: 3441},
	{X: 2655, Y: 3283}, {X: 3208, Y: 3220},
}

func nearestBank(loc game.Location) game.Location {
	best, bestD := bankTiles[0], 1<<30
	for _, t := range bankTiles {
		if d := chebyshev(loc, t); d < bestD {
			best, bestD = t, d
		}
	}
	return best
}

// assignWork gives a bot its activity: level rolled just above
// the activity gate (site levels analogue), agility 99
// (SiteSpawner), tools granted (ensureItem).
func (s *state) assignWork(b *bot, site *Site, mode string) {
	s.assignWorkMode(b, site, mode, false)
}

// assignWorkReal is assignWork for goal bots (Phase 178):
// the bot trains at its real level, no fake level roll.
func (s *state) assignWorkReal(b *bot, site *Site, mode string) {
	s.assignWorkMode(b, site, mode, true)
}

func (s *state) assignWorkMode(b *bot, site *Site, mode string, real bool) {
	if b.work == nil {
		b.work = &botWork{site: site, skips: map[string]int64{}}
	}
	w := b.work
	w.site = site
	if len(w.modes) == 0 {
		for m := range site.Bots {
			if m != "combat_training" {
				w.modes = append(w.modes, m)
			}
		}
		sort.Strings(w.modes)
	}
	level := 1 + int(s.rand()*19) // novice band
	if real {
		level = b.player.Skills().MaxLevel(modeSkill[mode])
	} else if a := PickActivity(mode, 99); a != nil && s.rand() < 0.5 {
		level = a.Level + int(s.rand()*10)
	}
	act := PickActivity(mode, level)
	if act == nil {
		act = PickActivity(mode, 1)
	}
	w.activity = act
	w.phase = phaseSeek
	w.claimKey = ""
	if act != nil {
		sm := b.player.Skills()
		if !real {
			sm.SetLevel(act.Skill, level)
			sm.SetLevel(game.SkillAgility, 99)
		}
		for _, id := range act.ToolIDs {
			if !b.player.Inventory().Contains(id) {
				b.player.Inventory().Adds(id, 1)
			}
		}
		if act.BaitID != 0 && b.player.Inventory().GetAmount(act.BaitID) < 100 {
			b.player.Inventory().Adds(act.BaitID, 500)
		}
	}
	if site.SwitchMinutes[1] > 0 {
		lo, hi := site.SwitchMinutes[0], site.SwitchMinutes[1]
		mins := lo + int(s.rand()*float64(hi-lo+1))
		w.switchAt = s.tick + int64(mins*120) // 120 ticks/min
	}
}

// scriptedQueue expands enabled sites into spawn jobs.
func scriptedQueue(cfg SitesConfig) []struct {
	Site *Site
	Mode string
} {
	var jobs []struct {
		Site *Site
		Mode string
	}
	for i := range cfg.Sites {
		site := &cfg.Sites[i]
		if !site.Enabled {
			continue
		}
		modes := make([]string, 0, len(site.Bots))
		for m := range site.Bots {
			modes = append(modes, m)
		}
		sort.Strings(modes)
		for _, mode := range modes {
			for n := 0; n < site.Bots[mode]; n++ {
				jobs = append(jobs, struct {
					Site *Site
					Mode string
				}{site, mode})
			}
		}
	}
	return jobs
}

func (s *state) sitesConfig() SitesConfig {
	if !s.sitesRead {
		s.sitesRead = true
		s.sites = ReadSitesConfig(nil)
		if s.api != nil {
			s.sites = ReadSitesConfig(s.api.GetPluginConfig("PlayerBots:sites", nil))
			if raw, ok := s.api.GetPluginConfig("PlayerBots:activeRegionBotsByRegion", nil).(map[string]any); ok {
				s.sites.RegionOverrides = map[string]int{}
				for key, v := range raw {
					if n, ok := num(v); ok && n >= 0 {
						s.sites.RegionOverrides[key] = int(n)
					}
				}
			}
		}
		s.jobs = scriptedQueue(s.sites)
	}
	return s.sites
}

// spawnScripted spawns one queued site bot (staggered by the
// brain tick like AI bots).
func (s *state) spawnScripted() {
	if s.jobIdx >= len(s.jobs) || s.spawn == nil {
		return
	}
	job := s.jobs[s.jobIdx]
	s.jobIdx++
	place := Place{ID: job.Site.ID, Name: job.Site.ID, X: job.Site.X, Y: job.Site.Y}
	name := BotName(s.config(), 1000+s.jobIdx)
	p := s.spawn(name, game.Location{X: job.Site.X, Y: job.Site.Y, Z: 0})
	if p == nil {
		return
	}
	p.IsBot = true
	b := &bot{player: p, place: place, idleTill: s.tick}
	if job.Mode == "combat_training" {
		s.assignTrain(b, job.Site)
	} else {
		s.assignWork(b, job.Site, job.Mode)
	}
	s.bots = append(s.bots, b)
	s.log("playerbots: scripted %s (%s) at %s", name, job.Mode, job.Site.ID)
}

// stepWork runs the activity state machine; true when the bot
// is working (wander suppressed).
func (s *state) stepWork(b *bot) bool {
	w := b.work
	if w == nil || w.activity == nil {
		return false
	}
	if w.switchAt > 0 && s.tick >= w.switchAt && len(w.modes) > 1 {
		w.modeIdx = (w.modeIdx + 1) % len(w.modes)
		s.assignWork(b, w.site, w.modes[w.modeIdx])
		return true
	}
	inv := b.player.Inventory()
	switch w.phase {
	case phaseSeek:
		if inv.IsFull() {
			s.beginDispose(b)
			return true
		}
		if s.seekTarget(b) {
			w.phase = phaseWalk
			w.stuckAt = s.tick
			w.lastPos = b.player.Location()
		} else {
			// Nothing nearby: walk a search leg around home.
			dest := game.Location{X: w.site.X + int(s.rand()*25) - 12,
				Y: w.site.Y + int(s.rand()*25) - 12, Z: 0}
			s.walkLeg(b, dest)
			b.idleTill = s.tick + 20
		}
	case phaseWalk:
		loc := b.player.Location()
		if chebyshev(loc, w.target) <= 1 {
			w.phase = phaseGather
			w.lastCount = s.resourceCount(b)
			w.stallTill = s.tick + 240 // stallSeconds 120
			s.interact(b)
		} else if s.tick-w.stuckAt > 60 && loc == w.lastPos {
			if !s.openNearbyDoor(b) {
				w.skips[w.claimKey] = s.tick + 240
				s.releaseClaim(b)
				w.phase = phaseSeek
			}
			w.stuckAt = s.tick
		} else {
			if loc != w.lastPos {
				w.lastPos, w.stuckAt = loc, s.tick
			}
			if !b.player.MovementQueue().IsMoving() {
				s.walkLeg(b, w.target)
			}
		}
	case phaseGather:
		count := s.resourceCount(b)
		if count > w.lastCount {
			w.lastCount = count
			w.stallTill = s.tick + 240
		}
		if inv.IsFull() {
			s.releaseClaim(b)
			s.beginDispose(b)
		} else if s.tick > w.stallTill {
			w.skips[w.claimKey] = s.tick + 240
			s.releaseClaim(b)
			w.phase = phaseSeek
		} else if w.targetNPC == nil && !s.targetStands(b) {
			s.releaseClaim(b)
			w.phase = phaseSeek
		}
	case phaseDispose:
		s.stepDispose(b)
	}
	return true
}

func (s *state) resourceCount(b *bot) int {
	n := 0
	for _, id := range b.work.activity.Resources {
		n += b.player.Inventory().GetAmount(id)
	}
	return n
}

// seekTarget scans nearby objects (or fishing NPCs), claims
// one gatherer per object, spreads among the nearest few.
func (s *state) seekTarget(b *bot) bool {
	w := b.work
	act := w.activity
	loc := b.player.Location()
	type cand struct {
		loc  game.Location
		id   int
		npc  *game.NPC
		dist int
	}
	var cands []cand
	if act.SpotAction != "" {
		if s.npcsNear == nil {
			return false
		}
		for _, spot := range s.npcsNear(loc, 32) {
			if !strings.Contains(spot.Name, "Fishing spot") {
				continue
			}
			ok := false
			for _, a := range spot.Actions {
				if strings.EqualFold(a, act.SpotAction) {
					ok = true
				}
			}
			if ok {
				cands = append(cands, cand{spot.NPC.Location(), spot.NPC.ContentID(), spot.NPC,
					chebyshev(loc, spot.NPC.Location())})
			}
		}
	} else {
		if s.api == nil || s.api.GetObjectManager() == nil {
			return false
		}
		om := s.api.GetObjectManager()
		const radius = 24
		for dx := -radius; dx <= radius; dx++ {
			for dy := -radius; dy <= radius; dy++ {
				tile := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
				for _, obj := range om.MapObjectsAt(tile) {
					def := om.Definition(obj.ID(), b.player)
					if def == nil {
						continue
					}
					nameOK := false
					for _, n := range act.ObjectNames {
						if def.Name() == n {
							nameOK = true
						}
					}
					if !nameOK {
						continue
					}
					optOK := false
					for _, in := range def.Interactions() {
						if strings.EqualFold(in, act.Option) {
							optOK = true
						}
					}
					if optOK {
						d := dx
						if dy > d {
							d = dy
						}
						if d < 0 {
							d = -d
						}
						cands = append(cands, cand{tile, obj.ID(), nil, chebyshev(loc, tile)})
					}
				}
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].dist < cands[j].dist })
	var pool []cand
	for _, c := range cands {
		key := claimKeyOf(c.id, c.loc)
		if w.skips[key] > s.tick || s.claimedByOther(key, b) {
			continue
		}
		pool = append(pool, c)
		if len(pool) >= 6 {
			break
		}
	}
	if len(pool) == 0 {
		return false
	}
	pick := pool[int(s.rand()*float64(len(pool)))%len(pool)]
	w.target, w.targetID, w.targetNPC = pick.loc, pick.id, pick.npc
	w.claimKey = claimKeyOf(pick.id, pick.loc)
	if s.claims == nil {
		s.claims = map[string]*bot{}
	}
	s.claims[w.claimKey] = b
	return true
}

func claimKeyOf(id int, loc game.Location) string {
	return strings.Join([]string{itoa(id), itoa(loc.X), itoa(loc.Y), itoa(loc.Z)}, ":")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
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

func (s *state) claimedByOther(key string, b *bot) bool {
	owner, ok := s.claims[key]
	return ok && owner != b
}

func (s *state) releaseClaim(b *bot) {
	if b.work != nil && b.work.claimKey != "" && s.claims[b.work.claimKey] == b {
		delete(s.claims, b.work.claimKey)
	}
	if b.work != nil {
		b.work.claimKey = ""
		b.work.targetNPC = nil
	}
}

func (s *state) targetStands(b *bot) bool {
	if s.api == nil || s.api.GetObjectManager() == nil {
		return true
	}
	return s.api.GetObjectManager().Get(b.work.targetID, b.work.target) != nil
}

// walkLeg requests a segmented leg (≤20 tiles, Navigation).
func (s *state) walkLeg(b *bot, dest game.Location) {
	loc := b.player.Location()
	if chebyshev(loc, dest) > 20 {
		step := dest
		if dest.X > loc.X+20 {
			step.X = loc.X + 20
		} else if dest.X < loc.X-20 {
			step.X = loc.X - 20
		}
		if dest.Y > loc.Y+20 {
			step.Y = loc.Y + 20
		} else if dest.Y < loc.Y-20 {
			step.Y = loc.Y - 20
		}
		dest = step
	}
	b.player.MovementQueue().RequestWalk(dest, nil)
}

// openNearbyDoor emits Open on an adjacent closed door/gate
// (DoorOpening reduced form).
func (s *state) openNearbyDoor(b *bot) bool {
	if s.api == nil || s.api.GetObjectManager() == nil {
		return false
	}
	om := s.api.GetObjectManager()
	loc := b.player.Location()
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			tile := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
			for _, obj := range om.MapObjectsAt(tile) {
				def := om.Definition(obj.ID(), b.player)
				if def == nil {
					continue
				}
				name := strings.ToLower(def.Name())
				if !strings.Contains(name, "door") && !strings.Contains(name, "gate") {
					continue
				}
				for _, in := range def.Interactions() {
					if strings.EqualFold(in, "Open") {
						src := loc
						s.api.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
							Player: b.player, Object: obj, Definition: def,
							ObjectID: obj.ID(), ClickType: 1, Option: "open",
							HasOption: true, Location: tile, SourceLocation: &src,
						})
						return true
					}
				}
			}
		}
	}
	return false
}

// interact fires the gather click through the plugin emits,
// exactly as a player click would route.
func (s *state) interact(b *bot) {
	w := b.work
	act := w.activity
	if s.api == nil {
		return
	}
	if act.SpotAction != "" {
		if w.targetNPC == nil {
			return
		}
		s.api.EmitNpcInteraction(&plugins.NpcInteractionEvent{
			Player: b.player, NPC: w.targetNPC, NpcID: w.targetNPC.ContentID(),
			ClickType: 1, Location: w.targetNPC.Location(),
			DefinitionName: "Fishing spot", Action: act.SpotAction,
			Actions: []string{act.SpotAction},
		})
		return
	}
	om := s.api.GetObjectManager()
	if om == nil {
		return
	}
	obj := om.Get(w.targetID, w.target)
	if obj == nil {
		return
	}
	src := b.player.Location()
	s.api.EmitObjectInteraction(&plugins.ObjectInteractionEvent{
		Player: b.player, Object: obj, Definition: om.Definition(w.targetID, b.player),
		ObjectID: w.targetID, ClickType: 1,
		Option: strings.ToLower(act.Option), HasOption: true,
		Location: w.target, SourceLocation: &src,
	})
}

// beginDispose picks the weighted disposition (choose):
// drop / bank / cook-then-bank (fish). Sell and smelt/light
// fall back to drop/bank (named gaps).
func (s *state) beginDispose(b *bot) {
	w := b.work
	roll := s.rand()
	switch {
	case w.activity.Mode == "fishing" && roll < 0.34:
		w.dispose = "cook"
	case roll < 0.67:
		w.dispose = "bank"
	default:
		w.dispose = "drop"
	}
	w.phase = phaseDispose
}

func (s *state) stepDispose(b *bot) {
	w := b.work
	inv := b.player.Inventory()
	switch w.dispose {
	case "drop":
		for _, id := range append(append([]int{}, w.activity.Resources...), w.activity.Dishes...) {
			if n := inv.GetAmount(id); n > 0 {
				inv.DeleteNumber(id, n)
			}
		}
		w.phase = phaseSeek
	case "cook":
		if s.cookOnce(b) {
			return // keep cooking until raw fish gone
		}
		w.dispose = "bank"
	case "bank":
		bank := nearestBank(b.player.Location())
		if chebyshev(b.player.Location(), bank) > 2 {
			if !b.player.MovementQueue().IsMoving() {
				s.walkLeg(b, bank)
			}
			return
		}
		for _, id := range append(append([]int{}, w.activity.Resources...), w.activity.Dishes...) {
			if n := inv.GetAmount(id); n > 0 {
				inv.DeleteNumber(id, n)
				b.player.Bank(0).AddItem(game.NewItem(id, n))
			}
		}
		w.phase = phaseSeek
	}
}

// cookOnce emits item-on-object for one raw fish on a nearby
// range/fire; false when none left or no cooker nearby.
func (s *state) cookOnce(b *bot) bool {
	w := b.work
	raw := 0
	for _, id := range w.activity.Resources {
		if b.player.Inventory().Contains(id) {
			raw = id
			break
		}
	}
	if raw == 0 || s.api == nil || s.api.GetObjectManager() == nil {
		return false
	}
	om := s.api.GetObjectManager()
	loc := b.player.Location()
	for dx := -12; dx <= 12; dx++ {
		for dy := -12; dy <= 12; dy++ {
			tile := game.Location{X: loc.X + dx, Y: loc.Y + dy, Z: loc.Z}
			for _, obj := range om.MapObjectsAt(tile) {
				def := om.Definition(obj.ID(), b.player)
				if def == nil {
					continue
				}
				name := strings.ToLower(def.Name())
				if name != "range" && name != "fire" && !strings.Contains(name, "stove") {
					continue
				}
				if chebyshev(loc, tile) > 1 {
					if !b.player.MovementQueue().IsMoving() {
						s.walkLeg(b, tile)
					}
					return true
				}
				s.api.EmitItemOnObject(&plugins.ItemOnObjectEvent{
					Player: b.player, Object: obj, ObjectID: obj.ID(),
					Item: game.NewItem(raw, 1), ItemID: raw,
					InterfaceType: 3214, Location: tile,
				})
				b.idleTill = s.tick + 8
				return true
			}
		}
	}
	return false
}
