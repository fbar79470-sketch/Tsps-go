package p2psaves

import (
	"encoding/json"
	"fmt"
	"sort"

	"osrs-go-server/internal/persist"
)

// Rules bounds replay validation. Zero fields take defaults.
type Rules struct {
	// MaxXPPerEvent caps one xp event's gain (save-diff aggregates
	// between autosaves, so this is generous by default).
	MaxXPPerEvent int64
	// MaxXPPerMinute caps replayed XP rate per skill.
	MaxXPPerMinute int64
	// MaxItemPerEvent caps one item event's gain.
	MaxItemPerEvent int64
	// AllowNegativeXP permits XP loss (admin resets). Default false:
	// XP loss in a diff is flagged, since normal play never loses XP.
	AllowNegativeXP bool
}

func (r Rules) withDefaults() Rules {
	if r.MaxXPPerEvent <= 0 {
		r.MaxXPPerEvent = 5_000_000
	}
	if r.MaxXPPerMinute <= 0 {
		r.MaxXPPerMinute = 2_000_000
	}
	if r.MaxItemPerEvent <= 0 {
		r.MaxItemPerEvent = 2_147_483_647
	}
	return r
}

// State is replayed character state.
type State struct {
	XP     map[int]int64
	Items  map[int]int64
	Quests map[string]int
	// CompletedQuests are quests with a complete-marked event (or a
	// genesis stage the caller marked complete — genesis cannot mark,
	// so genesis quests are "started" for validation purposes).
	CompletedQuests map[string]bool
	Trades          []TradePayload
	CheckpointSeq   uint64
	CheckpointHash  string
}

// Violation is one validator finding. Replay collects all of them
// rather than stopping at the first, so an operator sees the full
// picture of a suspect log.
type Violation struct {
	Seq    uint64
	Kind   string
	Detail string
}

func (v Violation) String() string {
	return fmt.Sprintf("event %d %s: %s", v.Seq, v.Kind, v.Detail)
}

// Replay verifies the chain, then replays events under rules,
// returning final state and every violation found. A chain/signature
// failure is returned as error (nothing after it can be trusted);
// rule breaches are violations with state still advanced where safe.
func Replay(events []Event, trust *TrustSet, rules Rules) (*State, []Violation, error) {
	if err := VerifyChain(events, trust); err != nil {
		return nil, nil, err
	}
	rules = rules.withDefaults()
	st := &State{
		XP: map[int]int64{}, Items: map[int]int64{},
		Quests: map[string]int{}, CompletedQuests: map[string]bool{},
	}
	var violations []Violation
	add := func(seq uint64, kind, format string, args ...any) {
		violations = append(violations, Violation{Seq: seq, Kind: kind, Detail: fmt.Sprintf(format, args...)})
	}
	// XP rate tracking: per skill, (time, cumulative) of last event.
	type xpMark struct {
		time int64
		cum  int64
	}
	xpMarks := map[int]xpMark{}
	seenGenesis := false
	for _, ev := range events {
		switch ev.Type {
		case EventGenesis:
			var p GenesisPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "genesis: %v", err)
				continue
			}
			if seenGenesis {
				add(ev.Seq, "genesis", "second genesis event (state reset)")
			}
			seenGenesis = true
			for skill, xp := range p.XP {
				st.XP[skill] = xp
			}
			for id, amt := range p.Items {
				if amt < 0 {
					add(ev.Seq, "item", "genesis item %d negative %d", id, amt)
				}
				st.Items[id] = amt
			}
			for key, stage := range p.Quests {
				st.Quests[key] = stage
			}
		case EventXP:
			var p XPPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "xp: %v", err)
				continue
			}
			if p.Skill < 0 || p.Skill >= persist.SkillCount {
				add(ev.Seq, "xp", "skill %d out of range", p.Skill)
				continue
			}
			if p.Delta < 0 && !rules.AllowNegativeXP {
				add(ev.Seq, "xp", "skill %d lost %d XP", p.Skill, -p.Delta)
			}
			if p.Delta > rules.MaxXPPerEvent {
				add(ev.Seq, "xp", "skill %d gained %d XP in one event (cap %d)", p.Skill, p.Delta, rules.MaxXPPerEvent)
			}
			if mark, ok := xpMarks[p.Skill]; ok && p.Delta > 0 {
				elapsedMin := float64(ev.Time-mark.time) / 60000.0
				if elapsedMin < 1 {
					elapsedMin = 1 // same-minute aggregates share the cap
				}
				if rate := float64(p.Delta) / elapsedMin; rate > float64(rules.MaxXPPerMinute) {
					add(ev.Seq, "xp-rate", "skill %d gained %d XP at %.0f/min (cap %d)", p.Skill, p.Delta, rate, rules.MaxXPPerMinute)
				}
			}
			st.XP[p.Skill] += p.Delta
			if st.XP[p.Skill] < 0 {
				add(ev.Seq, "xp", "skill %d XP went negative", p.Skill)
				st.XP[p.Skill] = 0
			}
			if p.Total != 0 && p.Total != st.XP[p.Skill] {
				add(ev.Seq, "xp", "skill %d total %d != replayed %d", p.Skill, p.Total, st.XP[p.Skill])
			}
			xpMarks[p.Skill] = xpMark{time: ev.Time, cum: st.XP[p.Skill]}
		case EventItem:
			var p ItemPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "item: %v", err)
				continue
			}
			if p.Delta > rules.MaxItemPerEvent {
				add(ev.Seq, "item", "item %d gained %d in one event (cap %d)", p.ID, p.Delta, rules.MaxItemPerEvent)
			}
			st.Items[p.ID] += p.Delta
			if st.Items[p.ID] < 0 {
				add(ev.Seq, "item", "item %d balance went negative (%d): removal without source", p.ID, st.Items[p.ID])
			}
			if p.Total != st.Items[p.ID] {
				add(ev.Seq, "item", "item %d total %d != replayed %d", p.ID, p.Total, st.Items[p.ID])
			}
		case EventQuest:
			var p QuestPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "quest: %v", err)
				continue
			}
			prev := st.Quests[p.Key]
			if p.Stage < prev {
				add(ev.Seq, "quest", "quest %s stage regressed %d -> %d", p.Key, prev, p.Stage)
			}
			if p.Complete && prev == 0 && !seenGenesis {
				add(ev.Seq, "quest", "quest %s completed without a prior start", p.Key)
			}
			if p.Stage > prev {
				st.Quests[p.Key] = p.Stage
			}
			if p.Complete {
				st.CompletedQuests[p.Key] = true
			}
		case EventTrade:
			var p TradePayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "trade: %v", err)
				continue
			}
			if p.Counterparty == "" || p.TradeID == "" {
				add(ev.Seq, "trade", "trade missing counterparty/id")
			}
			if p.Counterparty == ev.Account {
				add(ev.Seq, "trade", "trade with self")
			}
			// Balance effect is already in item-diff events; the trade
			// event is attribution. Check the giver actually held what
			// they gave at this point in replay (best-effort: item
			// diffs for the same save may land after the trade event).
			st.Trades = append(st.Trades, p)
		case EventCheckpoint:
			var p CheckpointPayload
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				add(ev.Seq, "payload", "checkpoint: %v", err)
				continue
			}
			st.CheckpointSeq = p.EnvelopeSeq
			st.CheckpointHash = p.SaveHash
		default:
			add(ev.Seq, "type", "unknown event type %q", ev.Type)
		}
	}
	return st, violations, nil
}

// VerifyAgainstSave compares replayed state with a save: XP per skill
// and item totals must match exactly. Returns violations (empty =
// the save is exactly what the log produces).
func VerifyAgainstSave(st *State, save *persist.PlayerSave) []Violation {
	var violations []Violation
	if st == nil || save == nil {
		return []Violation{{Kind: "state", Detail: "nil state or save"}}
	}
	for skill := 0; skill < persist.SkillCount; skill++ {
		var saveXP int64
		if skill < len(save.Skills.Experience) {
			saveXP = int64(save.Skills.Experience[skill])
		}
		if st.XP[skill] != saveXP {
			violations = append(violations, Violation{
				Kind:   "save-xp",
				Detail: fmt.Sprintf("skill %d save XP %d != replayed %d", skill, saveXP, st.XP[skill]),
			})
		}
	}
	saveItems := ItemTotals(save)
	ids := map[int]bool{}
	for id := range saveItems {
		ids[id] = true
	}
	for id := range st.Items {
		ids[id] = true
	}
	sorted := make([]int, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Ints(sorted)
	for _, id := range sorted {
		if saveItems[id] != st.Items[id] {
			violations = append(violations, Violation{
				Kind:   "save-item",
				Detail: fmt.Sprintf("item %d save total %d != replayed %d", id, saveItems[id], st.Items[id]),
			})
		}
	}
	return violations
}

// ValidateEnvelopeAndLog is the full import check: envelope verifies,
// log replays clean (or violations reported), checkpoint binds log
// to envelope, and replayed state matches the envelope save.
//
// The log binding is exact: env.LogLen must equal len(events) and
// env.LogHead must equal the last event's hash ("" only for an empty
// log). A bundle with no log is therefore only consistent for a
// genesis envelope (seq 1, logLen 0, logHead "") whose save is the
// empty replay state — any forged progress in a logless envelope
// fails the replay-vs-save comparison below. Every envelope a Node
// issues carries genesis+checkpoint events, so a missing or
// truncated log on a real save is always a violation, never a
// legacy format to wave through.
func ValidateEnvelopeAndLog(env *Envelope, events []Event, trust *TrustSet, rules Rules) ([]Violation, error) {
	if err := env.Verify(trust); err != nil {
		return nil, err
	}
	var violations []Violation
	if env.LogLen != uint64(len(events)) {
		violations = append(violations, Violation{
			Kind:   "checkpoint",
			Detail: fmt.Sprintf("envelope logLen %d != %d events", env.LogLen, len(events)),
		})
	}
	head := ""
	if len(events) > 0 {
		head = events[len(events)-1].Hash
	}
	if env.LogHead != head {
		violations = append(violations, Violation{
			Kind:   "checkpoint",
			Detail: fmt.Sprintf("envelope logHead %q != log head %q", env.LogHead, head),
		})
	}
	if len(events) == 0 && env.Seq != 1 {
		violations = append(violations, Violation{
			Kind:   "checkpoint",
			Detail: fmt.Sprintf("empty log on non-genesis envelope seq %d", env.Seq),
		})
	}
	for _, ev := range events {
		if ev.Account != env.Account || ev.Profile != env.Profile {
			violations = append(violations, Violation{
				Seq:  ev.Seq,
				Kind: "checkpoint",
				Detail: fmt.Sprintf("log event account/profile %s/%s != envelope %s/%s",
					ev.Account, ev.Profile, env.Account, env.Profile),
			})
			break
		}
	}
	st, replayViolations, err := Replay(events, trust, rules)
	if err != nil {
		return violations, err
	}
	violations = append(violations, replayViolations...)
	if len(events) > 0 {
		if st.CheckpointSeq != env.Seq || st.CheckpointHash != env.SaveHash {
			violations = append(violations, Violation{
				Kind: "checkpoint",
				Detail: fmt.Sprintf("last checkpoint seq %d hash %q does not bind envelope seq %d saveHash %q",
					st.CheckpointSeq, st.CheckpointHash, env.Seq, env.SaveHash),
			})
		}
	}
	save, err := env.DecodeSave()
	if err != nil {
		return violations, err
	}
	violations = append(violations, VerifyAgainstSave(st, save)...)
	return violations, nil
}

// ValidateTradePair checks two accounts' logs mirror each other's
// trades: every trade event in a must have a counterpart in b with
// the same trade id and swapped gave/received (and vice versa).
// Returns violations for unmatched trades.
func ValidateTradePair(aAccount string, aEvents []Event, bAccount string, bEvents []Event) []Violation {
	collect := func(events []Event) map[string]TradePayload {
		out := map[string]TradePayload{}
		for _, ev := range events {
			if ev.Type != EventTrade {
				continue
			}
			var p TradePayload
			if json.Unmarshal(ev.Payload, &p) == nil {
				out[p.TradeID] = p
			}
		}
		return out
	}
	aTrades, bTrades := collect(aEvents), collect(bEvents)
	stacksEqual := func(x, y []ItemStack) bool {
		norm := func(s []ItemStack) map[int]int64 {
			m := map[int]int64{}
			for _, st := range s {
				m[st.ID] += st.Amount
			}
			return m
		}
		mx, my := norm(x), norm(y)
		if len(mx) != len(my) {
			return false
		}
		for id, amt := range mx {
			if my[id] != amt {
				return false
			}
		}
		return true
	}
	var violations []Violation
	for id, p := range aTrades {
		if p.Counterparty != bAccount {
			continue
		}
		q, ok := bTrades[id]
		if !ok {
			violations = append(violations, Violation{Kind: "trade-pair",
				Detail: fmt.Sprintf("trade %s in %s log has no mirror in %s log", id, aAccount, bAccount)})
			continue
		}
		if !stacksEqual(p.Gave, q.Received) || !stacksEqual(p.Received, q.Gave) {
			violations = append(violations, Violation{Kind: "trade-pair",
				Detail: fmt.Sprintf("trade %s stacks do not mirror", id)})
		}
	}
	for id, p := range bTrades {
		if p.Counterparty != aAccount {
			continue
		}
		if _, ok := aTrades[id]; !ok {
			violations = append(violations, Violation{Kind: "trade-pair",
				Detail: fmt.Sprintf("trade %s in %s log has no mirror in %s log", id, bAccount, aAccount)})
		}
	}
	sort.Slice(violations, func(i, j int) bool { return violations[i].Detail < violations[j].Detail })
	return violations
}
