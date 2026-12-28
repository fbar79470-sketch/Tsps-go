package quests

import (
	"sort"

	"osrs-go-server/internal/game"
)

// Activity Adviser classification (ActivityAdviser.plugin.js),
// exposed for the interfaces package.

type AdviserEntry struct {
	Row   *Row
	Quest *Quest
	State string // done | started | unstarted
}

func adviserEntries(p *game.Player) []AdviserEntry {
	if shared.metadata == nil {
		return nil
	}
	byRow := map[int]*Quest{}
	for _, quest := range shared.quests {
		if row := shared.metadata.RowForQuest(quest.Name()); row != nil {
			byRow[row.RowID] = quest
		}
	}
	entries := []AdviserEntry{}
	for _, row := range shared.metadata.Rows() {
		quest := byRow[row.RowID]
		entries = append(entries, AdviserEntry{Row: row, Quest: quest, State: adviserState(p, row, quest)})
	}
	return entries
}

func adviserState(p *game.Player, row *Row, quest *Quest) string {
	if quest == nil || p == nil {
		return "unstarted"
	}
	sender := questSenderOf(p)
	if sender == nil {
		return "unstarted"
	}
	reader, ok := sender.(interface {
		GetVarbit(int) int
		GetVarp(int) int
	})
	if !ok {
		return "unstarted"
	}
	value := 0
	if quest.def.HasVarbit {
		value = reader.GetVarbit(quest.def.VarbitID)
	} else if quest.def.HasVarp {
		value = reader.GetVarp(quest.def.VarpID)
	} else {
		return "unstarted"
	}
	if row.EndStatePresent && value >= row.EndState {
		return "done"
	}
	unstarted := 0
	if row.UnstartedPresent {
		unstarted = row.UnstartedState
	}
	if value > unstarted {
		return "started"
	}
	return "unstarted"
}

func adviserMeetsStats(p *game.Player, row *Row) bool {
	if p == nil || p.Skills() == nil {
		return false
	}
	for i := 0; i+1 < len(row.RequirementStats); i += 2 {
		if p.Skills().MaxLevel(row.RequirementStats[i]) < row.RequirementStats[i+1] {
			return false
		}
	}
	points := attrInt(p.GetAttribute(questPointsAttribute))
	return points >= row.RequirementQP && p.Skills().CombatLevel() >= row.RequirementCombat
}

// AdviserSuggestions returns [kind, questId, reason] rows and
// every quest table id (for the journal flags range).
func AdviserSuggestions(p *game.Player, includeMembers bool) (rows [][3]int, ids []int) {
	entries := adviserEntries(p)
	byRowID := map[int]*AdviserEntry{}
	for i := range entries {
		byRowID[entries[i].Row.RowID] = &entries[i]
		if entries[i].Row.ID >= 0 {
			ids = append(ids, entries[i].Row.ID)
		}
	}
	questsDone := func(row *Row) bool {
		for _, rowID := range row.RequirementQuests {
			entry := byRowID[rowID]
			if entry == nil || entry.State != "done" {
				return false
			}
		}
		return true
	}
	order := func(list []*AdviserEntry) {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if (a.State == "started") != (b.State == "started") {
				return a.State == "started"
			}
			aOrder, bOrder := 1<<62, 1<<62
			if a.Row.StarterOrderPresent {
				aOrder = a.Row.StarterOrder
			}
			if b.Row.StarterOrderPresent {
				bOrder = b.Row.StarterOrder
			}
			if aOrder != bOrder {
				return aOrder < bOrder
			}
			return a.Row.SortName < b.Row.SortName
		})
	}
	var available, targets []*AdviserEntry
	for i := range entries {
		entry := &entries[i]
		row := entry.Row
		if entry.Quest == nil || !row.CanRecommendPresent || row.CanRecommend != 1 ||
			(row.ReleaseTypePresent && row.ReleaseType == 0) || row.HasParent() ||
			(!includeMembers && row.MembersPresent && row.Members == 1) ||
			entry.State == "done" {
			continue
		}
		if entry.State == "started" || (questsDone(row) && adviserMeetsStats(p, row)) {
			available = append(available, entry)
		} else if questsDone(row) {
			targets = append(targets, entry)
		}
	}
	order(available)
	order(targets)
	reasonFor := func(entry *AdviserEntry) int {
		if entry.State == "started" {
			return 4
		}
		if entry.Row.ReasonPrimaryPresent && entry.Row.ReasonPrimary == 1 {
			return 1
		}
		if entry.Row.SeriesPresent && entry.Row.SeriesNoPresent && entry.Row.SeriesNo > 1 {
			for i := range entries {
				other := &entries[i]
				if other.Row.SeriesPresent && other.Row.Series == entry.Row.Series &&
					other.Row.SeriesNoPresent && other.Row.SeriesNo == entry.Row.SeriesNo-1 &&
					other.State == "done" {
					return 3
				}
			}
		}
		if entry.Row.PrerequisiteDirect > 0 {
			return 6
		}
		return 1
	}
	for i, entry := range available {
		if i >= 10 {
			break
		}
		rows = append(rows, [3]int{1, entry.Row.ID, reasonFor(entry)})
	}
	for i, entry := range targets {
		if i >= 5 {
			break
		}
		rows = append(rows, [3]int{2, entry.Row.ID, 1})
	}
	return rows, ids
}
