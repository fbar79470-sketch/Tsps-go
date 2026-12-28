// Package combatachievements is the Go port of
// CombatAchievements.plugin.js: cache-read task/tier/monster
// data, progress, kill counts, the five interfaces, and the
// combat-achievements:* event contract other content already
// emits (slice 1, Phase 130), plus Rewards claiming (Ghommal/
// Laidee), fight tracking, description-derived rules and the
// tasks/ units (slice 2, Phase 131).
package combatachievements

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

const (
	typeStamina     = 1
	typePerfection  = 2
	typeKillCount   = 3
	typeMechanical  = 4
	typeRestriction = 5
	typeSpeed       = 6
)

// taskVarps: ca_task_completed_0..20, task id N at bit N%32 of
// the (N/32)th.
var taskVarps = []int{3116, 3117, 3118, 3119, 3120, 3121, 3122, 3123, 3124, 3125, 3126, 3127, 3128, 3387, 3718, 3773, 3774, 4204, 4496, 4721, 5673}

var (
	tierCompletedVarbits = []int{12885, 12886, 12887, 12888, 12889, 12890}
	tierThresholdVarbits = []int{4132, 10660, 10661, 14812, 14813, 14814}
	tierStatusVarbits    = []int{12863, 12864, 12865, 12866, 12867, 12868}
	tierLampVarbits      = []int{12869, 12870, 12871, 12872, 12873, 12874}
)

const pointsVarbit = 14815

type task struct {
	id          int
	structID    int
	name        string
	description string
	tier        int
	typ         int
	typeName    string
	monster     *monster
	killCount   int // -1: not a plain kill-count task
}

func (t *task) points() int { return t.tier }

type monster struct {
	key         int
	name        string
	tasks       []*task
	killVarps   []int
	tasksVarbit int // -1 none
	byEvent     bool
	npcNames    []string
}

type tier struct {
	tier      int
	index     int
	name      string
	lamp      int
	hilt      int
	tasks     []*task
	threshold int
}

type bossEntry struct {
	position int
	name     string
	monster  *monster
}

type dataSet struct {
	tasks       map[int]*task
	byName      map[string]*task
	tiers       []*tier
	monsters    map[int]*monster
	byMonster   map[string]*monster
	byNPCName   map[string]*monster
	bossList    []bossEntry
	bossStructs map[int]int // position -> struct id
	totalPoints int
}

type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendSubInterface(targetUID, groupID, typ int)
	CloseInterface(groupID int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendClientScript(id int, args ...game.ClientScriptArg)
	IsWorldMapOpen() bool
	ToggleWorldMap(loc game.Location)
}

func senderOf(p *game.Player) sender {
	if p == nil {
		return nil
	}
	send, _ := p.Session.(sender)
	return send
}

type state struct {
	mu   sync.Mutex
	api  *plugins.Api
	defs *cache.CacheDefinitions
	data *dataSet

	// cycleFunc overrides the world tick in tests; nil reads
	// api.Core().Cycle(). npcNameFunc/itemNameFunc likewise
	// override the cache name reads in tests.
	cycleFunc    func() int64
	npcNameFunc  func(*game.NPC) string
	itemNameFunc func(int) string

	// Fight tracking (fights.go), guarded by fightMu.
	fightMu      sync.Mutex
	fights       map[*game.NPC]*fightSet
	taken        map[*game.Player][]takenHit
	lastFought   map[*game.Player]int64
	defence      map[*game.NPC]*defenceSeen
	rules        map[string][]fightRule
	pendingRules []pendingRule
	derived      bool
	// taskUnitsRegistered keeps a second hub Load in one
	// process from registering the tasks/ units twice.
	taskUnitsRegistered bool
	dkDeaths            map[*game.Player]map[string]int64

	// Reward claiming (rewards.go), guarded by rewardMu.
	rewardMu       sync.Mutex
	rewardSessions map[*game.Player]*rewardSession
	pendingClaim   map[*game.Player]*claimRequest
	pendingRub     map[*game.Player]*rubRequest
}

var shared = &state{}

// SetDefinitions installs the cache definitions task data is
// read from (nil in NoCache mode: data stays empty, events
// fail closed).
func SetDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	shared.defs = defs
	shared.data = nil
	shared.mu.Unlock()
}

func (s *state) emit(name string, payload any) {
	if s.api != nil {
		s.api.EmitCustomEvent(name, payload)
	}
}

var killCountPattern = regexp.MustCompile(`(?i)^(?:Kill|Defeat|Subdue|Complete|Open) (.+?)(?: (once|\d[\d,]* times))?\.?$`)
var killCountCondition = regexp.MustCompile(`(?i)\b(?:in|after|within|without|and|while|using|with|on|under|levels?|at|from|before|waves?|solo|duo|trio|awakened)\b|,`)
var killCountNumber = regexp.MustCompile(`\D`)

// killCountTarget is Data.killCountTarget: -1 when the task is
// not a plain kill-count task.
func killCountTarget(typ int, description string) int {
	if typ != typeKillCount {
		return -1
	}
	match := killCountPattern.FindStringSubmatch(strings.TrimSpace(description))
	if match == nil || killCountCondition.MatchString(match[1]) {
		return -1
	}
	if match[2] == "" || strings.EqualFold(match[2], "once") {
		return 1
	}
	n, err := strconv.Atoi(killCountNumber.ReplaceAllString(match[2], ""))
	if err != nil {
		return -1
	}
	return n
}

func npcNamesFor(name string, plural bool) []string {
	if override, ok := npcNameOverrides[name]; ok {
		return override
	}
	base := name
	for _, prefix := range []string{"DK: ", "HM: ", "EM: ", "CM: ", "XM: "} {
		base = strings.TrimPrefix(base, prefix)
	}
	if strings.HasSuffix(base, ", The") {
		base = "The " + strings.TrimSuffix(base, ", The")
	}
	names := []string{base}
	if plural && strings.HasSuffix(base, "s") {
		names = append(names, strings.TrimSuffix(base, "s"))
	}
	if strings.HasPrefix(name, "DK: ") {
		names = append(names, "Dagannoth "+base)
	}
	if strings.HasPrefix(base, "The ") {
		names = append(names, strings.TrimPrefix(base, "The "))
	}
	return names
}

func paramInt(params cache.ParamsMap, key int) int {
	switch v := params[key].(type) {
	case int32:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func paramString(params cache.ParamsMap, key int) string {
	if v, ok := params[key].(string); ok {
		return v
	}
	return ""
}

// load reads the data set from the cache on first use
// (Data.load). Nil defs or a cache error leaves an empty set.
func (s *state) load() *dataSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data != nil {
		return s.data
	}
	empty := &dataSet{
		tasks: map[int]*task{}, byName: map[string]*task{},
		monsters: map[int]*monster{}, byMonster: map[string]*monster{},
		byNPCName: map[string]*monster{}, bossStructs: map[int]int{},
	}
	s.data = empty
	if s.defs == nil {
		return empty
	}
	enumOf := func(id int) cache.ParamsMap {
		values, err := s.defs.GetEnumValues(id)
		if err != nil {
			return cache.ParamsMap{}
		}
		return values
	}
	structOf := func(id int) cache.ParamsMap {
		params, err := s.defs.GetStructParams(id)
		if err != nil {
			return cache.ParamsMap{}
		}
		return params
	}
	tierNames := enumOf(3967)
	typeNames := enumOf(3968)
	byEvent := map[string]bool{}
	for _, name := range countedByEvent {
		byEvent[name] = true
	}
	for key, value := range enumOf(3970) {
		if key <= 0 {
			continue
		}
		name, _ := value.(string)
		empty.monsters[key] = &monster{
			key: key, name: name, tasksVarbit: -1, byEvent: byEvent[name],
		}
	}
	for _, boss := range bossesData {
		if m := empty.monsters[boss.key]; m != nil {
			m.killVarps = boss.killVarps
			m.tasksVarbit = boss.tasksVarbit
		}
	}
	for _, m := range empty.monsters {
		if !m.byEvent {
			m.npcNames = npcNamesFor(m.name, len(m.killVarps) == 0)
		}
		empty.byMonster[strings.ToLower(m.name)] = m
		for _, npcName := range m.npcNames {
			empty.byNPCName[strings.ToLower(npcName)] = m
		}
	}
	rewards := enumOf(3980)
	for index := 0; index < 6; index++ {
		reward := structOf(paramInt(rewards, index))
		empty.tiers = append(empty.tiers, &tier{
			tier: index + 1, index: index,
			name: paramString(tierNames, index+1),
			lamp: paramInt(reward, 1333), hilt: paramInt(reward, 1335),
		})
	}
	for _, enumID := range []int{3981, 3982, 3983, 3984, 3985, 3986} {
		for _, value := range enumOf(enumID) {
			structID := 0
			switch v := value.(type) {
			case int32:
				structID = int(v)
			case int:
				structID = v
			}
			params := structOf(structID)
			t := &task{
				id: paramInt(params, 1306), structID: structID,
				name: paramString(params, 1308), description: paramString(params, 1309),
				tier: paramInt(params, 1310), typ: paramInt(params, 1311),
			}
			t.typeName = paramString(typeNames, t.typ)
			t.monster = empty.monsters[paramInt(params, 1312)]
			t.killCount = killCountTarget(t.typ, t.description)
			if t.tier < 1 || t.tier > 6 {
				continue
			}
			empty.tasks[t.id] = t
			empty.byName[strings.ToLower(t.name)] = t
			empty.tiers[t.tier-1].tasks = append(empty.tiers[t.tier-1].tasks, t)
			if t.monster != nil {
				t.monster.tasks = append(t.monster.tasks, t)
			}
		}
	}
	cumulative := 0
	for _, tr := range empty.tiers {
		cumulative += len(tr.tasks) * tr.tier
		tr.threshold = cumulative
	}
	empty.totalPoints = cumulative
	for position, value := range enumOf(3987) {
		structID := 0
		switch v := value.(type) {
		case int32:
			structID = int(v)
		case int:
			structID = v
		}
		params := structOf(structID)
		empty.bossStructs[position] = structID
		empty.bossList = append(empty.bossList, bossEntry{
			position: position, name: paramString(params, 1313),
			monster: empty.monsters[paramInt(params, 1315)],
		})
	}
	sort.Slice(empty.bossList, func(i, j int) bool {
		return empty.bossList[i].position < empty.bossList[j].position
	})
	return empty
}

func (d *dataSet) taskNamed(name string) *task {
	return d.byName[strings.ToLower(name)]
}

func (d *dataSet) monsterNamed(name string) *monster {
	key := strings.ToLower(name)
	if m := d.byMonster[key]; m != nil {
		return m
	}
	if strings.HasPrefix(key, "the ") {
		return d.byMonster[strings.TrimPrefix(key, "the ")+", the"]
	}
	if strings.HasSuffix(key, ", the") {
		return d.byMonster["the "+strings.TrimSuffix(key, ", the")]
	}
	return nil
}

func (d *dataSet) tierNamed(name string) *tier {
	for _, tr := range d.tiers {
		if strings.EqualFold(tr.name, name) {
			return tr
		}
	}
	return nil
}
