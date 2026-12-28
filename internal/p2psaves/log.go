package p2psaves

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"osrs-go-server/internal/persist"
)

// Event types in the action log.
const (
	EventGenesis    = "genesis"    // seeds starting XP/item/quest state
	EventXP         = "xp"         // XP delta for one skill
	EventItem       = "item"       // item-total delta for one item id
	EventQuest      = "quest"      // quest stage change
	EventTrade      = "trade"      // completed trade with a counterparty
	EventCheckpoint = "checkpoint" // binds log head to an envelope save hash
)

// ItemStack is one item id + amount in event payloads.
type ItemStack struct {
	ID     int   `json:"id"`
	Amount int64 `json:"amount"`
}

// Event payloads. One struct per type; Payload holds the JSON.
type GenesisPayload struct {
	XP     map[int]int64  `json:"xp,omitempty"`     // skill index -> total XP
	Items  map[int]int64  `json:"items,omitempty"`  // item id -> total held
	Quests map[string]int `json:"quests,omitempty"` // quest key -> stage
	Reason string         `json:"reason,omitempty"`
}

type XPPayload struct {
	Skill int   `json:"skill"`
	Delta int64 `json:"delta"` // may be negative only via admin/reset; validator flags
	Total int64 `json:"total"` // total XP in skill after the event
}

type ItemPayload struct {
	ID    int   `json:"id"`
	Delta int64 `json:"delta"`
	Total int64 `json:"total"` // total held after the event
}

type QuestPayload struct {
	Key   string `json:"key"`
	Stage int    `json:"stage"`
	// Complete marks the stage as the quest's completion stage as
	// reported by the save diff caller; stage numbers alone do not
	// say which is final. Diff-generated events set it only when the
	// caller supplies completion stages; see DiffOptions.
	Complete bool `json:"complete,omitempty"`
}

type TradePayload struct {
	TradeID      string      `json:"tradeId"`
	Counterparty string      `json:"counterparty"` // normalized username
	Gave         []ItemStack `json:"gave,omitempty"`
	Received     []ItemStack `json:"received,omitempty"`
}

type CheckpointPayload struct {
	EnvelopeSeq uint64 `json:"envelopeSeq"`
	SaveHash    string `json:"saveHash"`
	Reason      string `json:"reason,omitempty"`
}

// Event is one signed, hash-chained action-log entry.
type Event struct {
	Seq       uint64          `json:"seq"`
	Time      int64           `json:"time"` // epoch ms
	WorldID   int             `json:"worldId"`
	Account   string          `json:"account"`
	Profile   string          `json:"profile"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	PrevHash  string          `json:"prevHash"`
	Hash      string          `json:"hash"`
	Signer    string          `json:"signer"`
	Signature string          `json:"signature"`
}

func (e *Event) hashBytes() ([]byte, error) {
	clone := *e
	clone.Hash = ""
	clone.Signature = ""
	return json.Marshal(&clone)
}

func (e *Event) computeHash() (string, error) {
	data, err := e.hashBytes()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// Log is one character's in-memory action log (append-only).
type Log struct {
	Account string
	Profile string
	Events  []Event
}

// Head returns the last event hash and length.
func (l *Log) Head() (string, uint64) {
	if l == nil || len(l.Events) == 0 {
		return "", 0
	}
	return l.Events[len(l.Events)-1].Hash, uint64(len(l.Events))
}

// Append signs and appends one event.
func (l *Log) Append(id *Identity, worldID int, typ string, payload any, now time.Time) (Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Event{}, err
	}
	prev, _ := l.Head()
	ev := Event{
		Seq: uint64(len(l.Events)) + 1, Time: now.UnixMilli(), WorldID: worldID,
		Account: l.Account, Profile: l.Profile, Type: typ, Payload: raw,
		PrevHash: prev, Signer: id.PublicHex(),
	}
	hash, err := ev.computeHash()
	if err != nil {
		return Event{}, err
	}
	ev.Hash = hash
	msg, err := ev.hashBytes()
	if err != nil {
		return Event{}, err
	}
	// Sign hash+prev so the signature binds chain position.
	ev.Signature = hex.EncodeToString(id.Sign([]byte(ev.Hash + ":" + ev.PrevHash + ":" + string(msg))))
	l.Events = append(l.Events, ev)
	return ev, nil
}

// VerifyChain checks seq contiguity, hash chain, hashes and trusted
// signatures for a whole log.
func VerifyChain(events []Event, trust *TrustSet) error {
	prev := ""
	for i, ev := range events {
		if ev.Seq != uint64(i)+1 {
			return fmt.Errorf("p2psaves: log seq %d at position %d, not contiguous", ev.Seq, i)
		}
		if ev.PrevHash != prev {
			return fmt.Errorf("p2psaves: log event %d prevHash breaks chain", ev.Seq)
		}
		hash, err := ev.computeHash()
		if err != nil {
			return err
		}
		if hash != ev.Hash {
			return fmt.Errorf("p2psaves: log event %d hash mismatch (edited)", ev.Seq)
		}
		if trust == nil || !trust.Trusted(ev.Signer) {
			return ErrUntrustedSigner
		}
		sig, err := hex.DecodeString(ev.Signature)
		msg, err2 := ev.hashBytes()
		if err != nil || err2 != nil ||
			!trust.Verify(ev.Signer, []byte(ev.Hash+":"+ev.PrevHash+":"+string(msg)), sig) {
			return ErrBadSignature
		}
		prev = ev.Hash
	}
	return nil
}

// EncodeJSONL serializes events one JSON object per line.
func EncodeJSONL(events []Event) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, ev := range events {
		if err := enc.Encode(ev); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// DecodeJSONL parses JSONL events.
func DecodeJSONL(data []byte) ([]Event, error) {
	var events []Event
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, fmt.Errorf("p2psaves: decoding log line: %w", err)
		}
		events = append(events, ev)
	}
	return events, sc.Err()
}

// ItemTotals sums item amounts across inventory, equipment and banks.
func ItemTotals(save *persist.PlayerSave) map[int]int64 {
	totals := map[int]int64{}
	add := func(items []persist.Item) {
		for _, it := range items {
			if it.ID < 0 || it.Amount == 0 {
				continue
			}
			totals[it.ID] += int64(it.Amount)
		}
	}
	if save == nil {
		return totals
	}
	add(save.Inventory)
	add(save.Equipment)
	for _, tab := range save.Banks {
		add(tab)
	}
	return totals
}

// QuestStages reads quest.<key>.stage attributes from a save.
func QuestStages(save *persist.PlayerSave) map[string]int {
	stages := map[string]int{}
	if save == nil {
		return stages
	}
	for key, raw := range save.Attributes {
		if !strings.HasPrefix(key, "quest.") || !strings.HasSuffix(key, ".stage") {
			continue
		}
		quest := strings.TrimSuffix(strings.TrimPrefix(key, "quest."), ".stage")
		var stage int
		if err := json.Unmarshal(raw, &stage); err == nil && stage != 0 {
			stages[quest] = stage
		}
	}
	return stages
}

// GenesisPayloadFor seeds replay state from an existing save (first
// enable for an established character: history before the log exists
// is taken on trust from the issuing world, then everything after is
// replay-verifiable).
func GenesisPayloadFor(save *persist.PlayerSave, reason string) GenesisPayload {
	p := GenesisPayload{XP: map[int]int64{}, Items: ItemTotals(save), Quests: QuestStages(save), Reason: reason}
	if save != nil {
		for i, xp := range save.Skills.Experience {
			if xp != 0 {
				p.XP[i] = int64(xp)
			}
		}
	}
	return p
}

// DiffOptions tunes save-diff event generation.
type DiffOptions struct {
	// CompletionStages maps quest key -> completion stage, used to
	// mark quest events complete. Nil = never mark complete.
	CompletionStages map[string]int
}

// DiffEvents appends xp/item/quest events for the changes between
// prev and next saves. prev nil = genesis from next. Returns the
// events appended. Ordering is deterministic (skill, item id, quest).
func (l *Log) DiffEvents(id *Identity, worldID int, prev, next *persist.PlayerSave, opts DiffOptions, now time.Time) ([]Event, error) {
	if next == nil {
		return nil, errors.New("p2psaves: DiffEvents needs next save")
	}
	var out []Event
	appendEv := func(typ string, payload any) error {
		ev, err := l.Append(id, worldID, typ, payload, now)
		if err != nil {
			return err
		}
		out = append(out, ev)
		return nil
	}
	if prev == nil {
		if err := appendEv(EventGenesis, GenesisPayloadFor(next, "first p2p save")); err != nil {
			return out, err
		}
		return out, nil
	}
	for skill := 0; skill < persist.SkillCount; skill++ {
		var before, after int64
		if skill < len(prev.Skills.Experience) {
			before = int64(prev.Skills.Experience[skill])
		}
		if skill < len(next.Skills.Experience) {
			after = int64(next.Skills.Experience[skill])
		}
		if after != before {
			if err := appendEv(EventXP, XPPayload{Skill: skill, Delta: after - before, Total: after}); err != nil {
				return out, err
			}
		}
	}
	beforeItems, afterItems := ItemTotals(prev), ItemTotals(next)
	ids := map[int]bool{}
	for id := range beforeItems {
		ids[id] = true
	}
	for id := range afterItems {
		ids[id] = true
	}
	sorted := make([]int, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Ints(sorted)
	for _, itemID := range sorted {
		if afterItems[itemID] != beforeItems[itemID] {
			if err := appendEv(EventItem, ItemPayload{
				ID: itemID, Delta: afterItems[itemID] - beforeItems[itemID], Total: afterItems[itemID],
			}); err != nil {
				return out, err
			}
		}
	}
	beforeQ, afterQ := QuestStages(prev), QuestStages(next)
	keys := map[string]bool{}
	for k := range beforeQ {
		keys[k] = true
	}
	for k := range afterQ {
		keys[k] = true
	}
	sortedKeys := make([]string, 0, len(keys))
	for k := range keys {
		sortedKeys = append(sortedKeys, k)
	}
	sort.Strings(sortedKeys)
	for _, key := range sortedKeys {
		if afterQ[key] != beforeQ[key] {
			complete := opts.CompletionStages != nil && opts.CompletionStages[key] != 0 &&
				afterQ[key] >= opts.CompletionStages[key]
			if err := appendEv(EventQuest, QuestPayload{Key: key, Stage: afterQ[key], Complete: complete}); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// TradeIDFor derives a deterministic trade id both sides compute from
// the mirrored stacks + participants + minute bucket, so the two
// logs' trade events pair up without coordination. Callers that have
// a real unique id should pass it to RecordTrade instead.
func TradeIDFor(a, b string, gave, received []ItemStack, now time.Time) string {
	norm := func(stacks []ItemStack) string {
		sorted := append([]ItemStack(nil), stacks...)
		sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
		parts := make([]string, len(sorted))
		for i, s := range sorted {
			parts[i] = strconv.Itoa(s.ID) + "x" + strconv.FormatInt(s.Amount, 10)
		}
		return strings.Join(parts, ",")
	}
	lo, hi := a, b
	loStacks, hiStacks := norm(gave), norm(received)
	if hi < lo {
		lo, hi = hi, lo
		loStacks, hiStacks = hiStacks, loStacks
	}
	sum := sha256.Sum256([]byte(lo + "|" + hi + "|" + loStacks + "|" + hiStacks + "|" +
		strconv.FormatInt(now.Unix()/60, 10)))
	return hex.EncodeToString(sum[:16])
}
