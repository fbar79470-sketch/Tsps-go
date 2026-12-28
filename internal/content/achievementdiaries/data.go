// Package achievementdiaries is the Go port of the
// AchievementDiaries plugin (server/plugins/achievements/
// AchievementDiaries.plugin.js + diaries/{Data,Progress,Journal,
// Rewards,Lamps,Actions,LumbridgeDraynorDiary,VarrockDiary,
// VarrockDiaryFinish,FaladorDiary,FaladorDiaryRemainder,Desert,
// DesertFinish,KaramjaDiary,KaramjaDiaryFinish,WildernessDiary,
// WildernessResourceDiary,WildernessTriosDiary,Morytania,
// MorytaniaActivities,Ardougne*,FremennikDiary,
// FremennikLighthouseDiary,KandarinDiary,KandarinDiaryFinish,
// KourendKebosDiary,KourendDiary*Finish,WesternProvincesDiary,
// Cape,NotedDrops,NotedDrops.FremennikDiary}.AchievementDiaries.js),
// Phases 75 + 94 + 117 + 118: diary progress, the journal
// scroll, reward claiming and lamps for all twelve diaries,
// with task wiring for all twelve diaries plus Cape/NotedDrops.
//
// The Hans age dialogue (plugins/npcs/Hans.plugin.js), the
// Emotes tab dispatch (plugins/interface/Emotes.plugin.js) and
// the Bones to Peaches effect-spell handler (EffectSpells.ts)
// ride in this package as the Lumbridge fold-ins the phase plan
// names; they register as their own plugins (Hans, Emotes) where
// TS has separate entries.
package achievementdiaries

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// DefaultPath is the repo-relative path of the imported diary
// data file (Tyler approved the verbatim import 2026-12-10;
// 134,247 B, SHA-256
// 4ddd4d87013a55f4a6ad471c574ff143f1afacb072a961dd7dcebc8982a93414,
// re-verified Phase 75).
const DefaultPath = "data/definitions/achievement-diaries.json"

// Tiers is TIERS (Data.AchievementDiaries.js), in order.
var Tiers = []string{"easy", "medium", "hard", "elite"}

// Task is one diary task: its key and journal lines.
type Task struct {
	Key   string   `json:"key"`
	Lines []string `json:"lines"`
}

// ClaimStep is one step of a tier's claim conversation: a player
// line, an NPC line, or the reward grant point.
type ClaimStep struct {
	Player *string `json:"player"`
	NPC    *string `json:"npc"`
	Reward bool    `json:"reward"`
}

// Requirement is a tier's claim skill requirement (Ardougne
// elite's Smithing 91 is the only one in the data).
type Requirement struct {
	Skill   string   `json:"skill"`
	Level   int      `json:"level"`
	Refusal []string `json:"refusal"`
}

// Tier is one diary tier's data.
type Tier struct {
	CountVarbit    int          `json:"countVarbit"`
	CompleteVarbit int          `json:"completeVarbit"`
	CompleteValue  *int         `json:"completeValue"`
	RewardVarbit   int          `json:"rewardVarbit"`
	RewardItems    []int        `json:"rewardItems"`
	JournalBefore  []string     `json:"journalBefore"`
	JournalAfter   []string     `json:"journalAfter"`
	NPCAt          string       `json:"npcAt"`
	Requirement    *Requirement `json:"requirement"`
	Claim          []ClaimStep  `json:"claim"`
	Tasks          []Task       `json:"tasks"`
}

// completeValue is completeValue ?? 1 (Karamja easy/medium/hard
// complete at 2).
func (t *Tier) completeValue() int {
	if t.CompleteValue != nil {
		return *t.CompleteValue
	}
	return 1
}

// Diary is one diary's data.
type Diary struct {
	Key           string           `json:"key"`
	Name          string           `json:"name"`
	Index         int              `json:"index"`
	Header        string           `json:"header"`
	AfterHeader   []string         `json:"afterHeader"`
	StartedVarbit int              `json:"startedVarbit"`
	NPC           string           `json:"npc"`
	NPCAt         string           `json:"npcAt"`
	ItemNoun      string           `json:"itemNoun"`
	OpenSuffix    string           `json:"openSuffix"`
	Tiers         map[string]*Tier `json:"tiers"`

	taskTier map[string]string
}

// tierOfTask is tierOfTask: the tier a task belongs to, or "".
func (d *Diary) tierOfTask(taskKey string) string {
	return d.taskTier[taskKey]
}

// Lamp is one reward lamp's data.
type Lamp struct {
	XP       int `json:"xp"`
	MinLevel int `json:"minLevel"`
}

// Tables is the loaded diary data with its indexes (BY_KEY,
// BY_INDEX, BY_NPC, LAMPS).
type Tables struct {
	Diaries []*Diary
	ByKey   map[string]*Diary
	ByIndex map[int]*Diary
	ByNPC   map[string]*Diary
	Lamps   map[int]Lamp
}

type rawData struct {
	Lamps   map[string]Lamp `json:"lamps"`
	Diaries []*Diary        `json:"diaries"`
}

// Load reads and validates the diary data file: 12 diaries, 48
// tiers, 492 unique task keys (the census counts), every tier
// carrying its varbits, reward items and claim steps.
func Load(path string) (*Tables, error) {
	if path == "" {
		path = DefaultPath
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var data rawData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	t := &Tables{
		ByKey:   map[string]*Diary{},
		ByIndex: map[int]*Diary{},
		ByNPC:   map[string]*Diary{},
		Lamps:   map[int]Lamp{},
	}
	for idText, lamp := range data.Lamps {
		id, err := strconv.Atoi(idText)
		if err != nil {
			return nil, fmt.Errorf("lamp id %q: %w", idText, err)
		}
		t.Lamps[id] = lamp
	}
	taskKeys := map[string]bool{}
	tiers := 0
	for _, diary := range data.Diaries {
		if diary.Key == "" || diary.Name == "" || diary.NPC == "" {
			return nil, fmt.Errorf("diary with empty key/name/npc: %+v", diary.Key)
		}
		if _, dup := t.ByKey[diary.Key]; dup {
			return nil, fmt.Errorf("duplicate diary key %q", diary.Key)
		}
		if _, dup := t.ByIndex[diary.Index]; dup {
			return nil, fmt.Errorf("duplicate diary index %d", diary.Index)
		}
		diary.taskTier = map[string]string{}
		for _, tierName := range Tiers {
			tier := diary.Tiers[tierName]
			if tier == nil {
				return nil, fmt.Errorf("diary %q missing tier %q", diary.Key, tierName)
			}
			tiers++
			if len(tier.Tasks) == 0 || len(tier.RewardItems) == 0 || len(tier.Claim) == 0 {
				return nil, fmt.Errorf("diary %q tier %q missing tasks/rewards/claim", diary.Key, tierName)
			}
			for _, task := range tier.Tasks {
				if task.Key == "" || len(task.Lines) == 0 {
					return nil, fmt.Errorf("diary %q tier %q task with empty key/lines", diary.Key, tierName)
				}
				if taskKeys[diary.Key+":"+task.Key] {
					return nil, fmt.Errorf("duplicate task key %q in diary %q", task.Key, diary.Key)
				}
				taskKeys[diary.Key+":"+task.Key] = true
				diary.taskTier[task.Key] = tierName
			}
		}
		t.Diaries = append(t.Diaries, diary)
		t.ByKey[diary.Key] = diary
		t.ByIndex[diary.Index] = diary
		t.ByNPC[diary.NPC] = diary
	}
	if len(t.Diaries) != 12 || tiers != 48 || len(taskKeys) != 492 {
		return nil, fmt.Errorf("diary data counts: %d diaries, %d tiers, %d task keys; want 12/48/492",
			len(t.Diaries), tiers, len(taskKeys))
	}
	sort.Slice(t.Diaries, func(i, j int) bool { return t.Diaries[i].Index < t.Diaries[j].Index })
	return t, nil
}

// shared is the instance behind Plugin; SetTables operates on it.
var shared = newState()

// SetTables installs the loaded tables before hub Load (the
// fletching precedent). Nil leaves every handler a no-op: the
// no-data degradation.
func SetTables(t *Tables) {
	shared.mu.Lock()
	shared.tables = t
	shared.mu.Unlock()
}

// TablesInstalled returns the installed tables (for tests).
func TablesInstalled() *Tables { return shared.tablesOrNil() }

type state struct {
	mu     sync.Mutex
	tables *Tables
	api    *plugins.Api
	// generations is tierGenerations: per player, per
	// diary:tier, the announce generation.
	generations map[playerKey]map[string]int
	// pendingLamps is Lamps' pending WeakMap.
	pendingLamps map[playerKey]*lampRequest
	// emoteVariants is Emotes' variantIndices WeakMap.
	emoteVariants map[playerKey]int
	// pendingHumidify is DesertFinish's pendingHumidify WeakMap.
	pendingHumidify map[playerKey]int64
	// emitHook is the unit-test emit seam (nil in production:
	// emits go through the hub api).
	emitHook func(name string, payload any)
}

func newState() *state {
	return &state{
		generations:   map[playerKey]map[string]int{},
		pendingLamps:  map[playerKey]*lampRequest{},
		emoteVariants: map[playerKey]int{},
	}
}

func (s *state) tablesOrNil() *Tables {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tables
}

// playerKey keys the per-player WeakMaps by player identity.
type playerKey = *game.Player
