package quests

import (
	"strings"

	"osrs-go-server/internal/cache"
)

// Quest table metadata (QuestList.QuestRuntime.js): cache
// DB table 0, one row per quest/miniquest, columns
// resolved by gameval name. The runtime matches a
// registered quest to its row by normalized display name;
// the native quest list addresses rows by the `id`
// column, walking parent_quest to the registered quest.

// questTableID is the cache DB table of quests
// (QUEST_TABLE).
const questTableID = 0

// Row is one quest table row: the columns the runtime
// reads, with presence tracked where TS distinguishes an
// absent column from a zero (release_type: absent counts
// as released; endstate/startcoord: absent is no value).
type Row struct {
	// RowID is the DB row id (TS rowId).
	RowID int
	// ID is the `id` column (the native list's row
	// identity), -1 when absent.
	ID int
	// DisplayName is the `displayname` column.
	DisplayName string
	// ReleaseType is the `release_type` column;
	// ReleaseTypePresent distinguishes absent (released)
	// from 0 (unreleased).
	ReleaseType        int
	ReleaseTypePresent bool
	// Type is the `type` column (0 quest, 1 miniquest),
	// default 0.
	Type int
	// ParentQuest is the `parent_quest` column (parent
	// row ids); empty means no parent.
	ParentQuest []int
	// EndState is the `endstate` column: the varp/varbit
	// value at which the native list counts the quest
	// complete.
	EndState        int
	EndStatePresent bool
	// QuestPoints is questpoints_override ?? questpoints
	// ?? 0 (rev 242 renamed the column).
	QuestPoints int
	// HasSubquests is the `has_subquests` column (1 when
	// the quest has subquest chapters; QuestCape's
	// catalogue filter).
	HasSubquests int
	// StartCoord is the `startcoord` column (packed tile
	// for Show-on-Map).
	StartCoord        int
	StartCoordPresent bool
	// MapElement is the `mapelement` column.
	MapElement        int
	MapElementPresent bool
	// Activity Adviser columns (phase 88).
	CanRecommend         int
	CanRecommendPresent  bool
	Members              int
	MembersPresent       bool
	UnstartedState       int
	UnstartedPresent     bool
	RequirementStats     []int
	RequirementQP        int
	RequirementCombat    int
	RequirementQuests    []int
	ReasonPrimary        int
	ReasonPrimaryPresent bool
	Series               int
	SeriesPresent        bool
	SeriesNo             int
	SeriesNoPresent      bool
	PrerequisiteDirect   int
	StarterOrder         int
	StarterOrderPresent  bool
	SortName             string
}

// Released reports whether the row counts as released
// (release_type !== 0; absent is released).
func (r *Row) Released() bool {
	return r != nil && (!r.ReleaseTypePresent || r.ReleaseType != 0)
}

// HasParent reports whether the row names a parent quest.
func (r *Row) HasParent() bool { return r != nil && len(r.ParentQuest) > 0 }

// Metadata is the loaded quest table with its indexes.
type Metadata struct {
	rows     []*Row
	byName   map[string]*Row
	byID     map[int]*Row
	byRowID  map[int]*Row
	maxID    int
	hasMaxID bool
}

// Rows returns every table row in load order.
func (m *Metadata) Rows() []*Row {
	if m == nil {
		return nil
	}
	return m.rows
}

// MaxID returns the largest `id` column value, the quest
// list's flags range end. ok is false with no rows.
func (m *Metadata) MaxID() (int, bool) {
	if m == nil {
		return 0, false
	}
	return m.maxID, m.hasMaxID
}

// RowForQuest returns a registered quest's row, matched
// by normalized display name (questMetadata), or nil.
func (m *Metadata) RowForQuest(name string) *Row {
	if m == nil {
		return nil
	}
	return m.byName[normalizeQuestName(name)]
}

// RowByCacheID returns the row whose `id` column is id
// (questRowById), or nil.
func (m *Metadata) RowByCacheID(id int) *Row {
	if m == nil || id < 0 {
		return nil
	}
	return m.byID[id]
}

// NativeIndex maps cache `id` values to registered quests
// (nativeQuestIndex): a row resolves to the registered
// quest on itself or its nearest registered ancestor via
// parent_quest. Ids outside [0, 65535) do not resolve.
func (m *Metadata) NativeIndex(quests []*Quest) map[int]*Quest {
	result := make(map[int]*Quest)
	if m == nil {
		return result
	}
	registered := make(map[int]*Quest)
	for _, quest := range quests {
		if row := m.RowForQuest(quest.Name()); row != nil {
			registered[row.RowID] = quest
		}
	}
	for _, row := range m.rows {
		current := row
		seen := make(map[int]bool)
		for current != nil && registered[current.RowID] == nil && !seen[current.RowID] {
			seen[current.RowID] = true
			if len(current.ParentQuest) == 0 {
				current = nil
				break
			}
			current = m.byRowID[current.ParentQuest[0]]
		}
		if current != nil && registered[current.RowID] != nil && row.ID >= 0 && row.ID < 65535 {
			result[row.ID] = registered[current.RowID]
		}
	}
	return result
}

// normalizeQuestName is QuestList's normalize: lowercase,
// non-alphanumerics stripped ("Doric's Quest" ->
// "doricsquest").
func normalizeQuestName(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// plainQuestName is questNamed's plain: lowercase, a
// leading "the " stripped, non-alphanumeric runs folded
// to single spaces, trimmed.
func plainQuestName(value string) string {
	lower := strings.ToLower(value)
	lower = strings.TrimPrefix(lower, "the ")
	var b strings.Builder
	space := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// LoadMetadata builds the quest metadata from the cache
// DB table 0 (QuestList.QuestRuntime.js metadata). A
// column the cache lacks reads absent on every row, as
// TS's row.column(undefined) does.
func LoadMetadata(defs *cache.CacheDefinitions) (*Metadata, error) {
	if defs == nil {
		return nil, nil
	}
	rows, err := defs.GetDbTableRows(questTableID)
	if err != nil {
		return nil, err
	}
	column := func(name string) (int, bool) {
		id, ok, err := defs.GetDbColumn(questTableID, name)
		if err != nil || !ok {
			return 0, false
		}
		return id, true
	}
	idCol, hasID := column("id")
	nameCol, hasName := column("displayname")
	releaseCol, hasRelease := column("release_type")
	typeCol, hasType := column("type")
	parentCol, hasParent := column("parent_quest")
	endCol, hasEnd := column("endstate")
	qpOverrideCol, hasQPOverride := column("questpoints_override")
	qpCol, hasQP := column("questpoints")
	subquestsCol, hasSubquests := column("has_subquests")
	startCol, hasStart := column("startcoord")
	mapCol, hasMap := column("mapelement")
	canRecCol, hasCanRec := column("cr_can_recommend")
	membersCol, hasMembers := column("members")
	unstartedCol, hasUnstarted := column("unstartedstate")
	reqStatsCol, hasReqStats := column("requirement_stats")
	reqQPCol, hasReqQP := column("requirement_questpoints")
	reqCombatCol, hasReqCombat := column("requirement_combat")
	reqQuestsCol, hasReqQuests := column("requirement_quests")
	reasonCol, hasReason := column("cr_recommendation_reason_is_primary")
	seriesCol, hasSeries := column("series")
	seriesNoCol, hasSeriesNo := column("seriesno")
	prereqCol, hasPrereq := column("prerequisite_direct")
	starterCol, hasStarter := column("starter_order")
	sortCol, hasSort := column("sortname")

	intAt := func(row *cache.DbRowType, col int, present bool) (int, bool) {
		if !present {
			return 0, false
		}
		values := row.Column(col)
		if len(values) == 0 {
			return 0, false
		}
		return row.Int(col), true
	}

	meta := &Metadata{
		byName:  make(map[string]*Row),
		byID:    make(map[int]*Row),
		byRowID: make(map[int]*Row),
	}
	for _, dbRow := range rows {
		row := &Row{RowID: dbRow.ID(), ID: -1}
		if v, ok := intAt(dbRow, idCol, hasID); ok {
			row.ID = v
		}
		if hasName {
			row.DisplayName = dbRow.String(nameCol)
		}
		if v, ok := intAt(dbRow, releaseCol, hasRelease); ok {
			row.ReleaseType, row.ReleaseTypePresent = v, true
		}
		if v, ok := intAt(dbRow, typeCol, hasType); ok {
			row.Type = v
		}
		if hasParent {
			for _, value := range dbRow.Column(parentCol) {
				switch n := value.(type) {
				case int:
					row.ParentQuest = append(row.ParentQuest, n)
				case int32:
					row.ParentQuest = append(row.ParentQuest, int(n))
				}
			}
		}
		if v, ok := intAt(dbRow, endCol, hasEnd); ok {
			row.EndState, row.EndStatePresent = v, true
		}
		if v, ok := intAt(dbRow, qpOverrideCol, hasQPOverride); ok {
			row.QuestPoints = v
		} else if v, ok := intAt(dbRow, qpCol, hasQP); ok {
			row.QuestPoints = v
		}
		if v, ok := intAt(dbRow, subquestsCol, hasSubquests); ok {
			row.HasSubquests = v
		}
		if v, ok := intAt(dbRow, startCol, hasStart); ok {
			row.StartCoord, row.StartCoordPresent = v, true
		}
		if v, ok := intAt(dbRow, mapCol, hasMap); ok {
			row.MapElement, row.MapElementPresent = v, true
		}
		if v, ok := intAt(dbRow, canRecCol, hasCanRec); ok {
			row.CanRecommend, row.CanRecommendPresent = v, true
		}
		if v, ok := intAt(dbRow, membersCol, hasMembers); ok {
			row.Members, row.MembersPresent = v, true
		}
		if v, ok := intAt(dbRow, unstartedCol, hasUnstarted); ok {
			row.UnstartedState, row.UnstartedPresent = v, true
		}
		if hasReqStats {
			for _, value := range dbRow.Column(reqStatsCol) {
				if n, ok := value.(int); ok {
					row.RequirementStats = append(row.RequirementStats, n)
				}
			}
		}
		if v, ok := intAt(dbRow, reqQPCol, hasReqQP); ok {
			row.RequirementQP = v
		}
		if v, ok := intAt(dbRow, reqCombatCol, hasReqCombat); ok {
			row.RequirementCombat = v
		}
		if hasReqQuests {
			for _, value := range dbRow.Column(reqQuestsCol) {
				if n, ok := value.(int); ok {
					row.RequirementQuests = append(row.RequirementQuests, n)
				}
			}
		}
		if v, ok := intAt(dbRow, reasonCol, hasReason); ok {
			row.ReasonPrimary, row.ReasonPrimaryPresent = v, true
		}
		if v, ok := intAt(dbRow, seriesCol, hasSeries); ok {
			row.Series, row.SeriesPresent = v, true
		}
		if v, ok := intAt(dbRow, seriesNoCol, hasSeriesNo); ok {
			row.SeriesNo, row.SeriesNoPresent = v, true
		}
		if v, ok := intAt(dbRow, prereqCol, hasPrereq); ok {
			row.PrerequisiteDirect = v
		}
		if v, ok := intAt(dbRow, starterCol, hasStarter); ok {
			row.StarterOrder, row.StarterOrderPresent = v, true
		}
		if hasSort {
			row.SortName = dbRow.String(sortCol)
		}
		meta.rows = append(meta.rows, row)
		meta.byName[normalizeQuestName(row.DisplayName)] = row
		meta.byRowID[row.RowID] = row
		if row.ID >= 0 {
			meta.byID[row.ID] = row
			if !meta.hasMaxID || row.ID > meta.maxID {
				meta.maxID, meta.hasMaxID = row.ID, true
			}
		}
	}
	return meta, nil
}
