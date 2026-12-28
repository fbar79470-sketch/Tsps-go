// Package treasuretrails is the Go port of Treasure Trails
// (plugins/treasuretrails/, 30 files, 4,047 lines; Phase 109,
// PHASE109_PLAN.md): five plugin values — BeginnerTreasureTrails,
// CasketRewardScreen, ClueCapacity, RewardCaskets (members) and
// TreasureTrails (members).
//
// Clue steps are Jagex's clue-helper catalogue in the installed
// cache, loaded through the cache DB-row facade exactly as
// upstream (Catalogue.TreasureTrails.js / beginner Data). With
// no cache definitions installed (NoCache) catalogues are empty
// and clue reads/casket opens fail closed with a message;
// capacity still counts by the transcribed item-id tables.
//
// Reward tables are the exporter JSON upstream reads from
// data/definitions/, embedded verbatim under data/ (Tyler
// approved data imports generally 2026-12-17):
// clue-caskets.json SHA-256
// 87d26369d2408d11b19cb4bace5c741d628ac3283d29bcc2f6cc80b4df560c29,
// reward-caskets.json SHA-256
// 4bf2d9f7d11432258623ee4c2080a55dd9753aa6e674d21cb4520298e2e2903b.
package treasuretrails

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	mrand "math/rand"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// Tier is one row of trails/Tiers.TreasureTrails.js (beginner
// is its own runtime; difficulty 0).
type tier struct {
	name         string
	label        string
	difficulty   int
	minLen       int
	maxLen       int
	stashLevel   int
	stashXP      int
	stashPlank   int
	stashExtra   [][2]int // item id, amount
	digMessage   string
	uriDisplay   string // gameval name, medium only
	uriMessage   string
	puzzleImages []int
	puzzleBoxes  map[int]string // image -> gameval name (master)
	scrollID     int
	casketID     int
	boxID        int
	caseMinorID  int
	caseMajorID  int
}

const (
	spadeID         = 952
	eastfloorSpade  = 27873
	birdNestID      = 5075
	mimicCaseID     = 30926
	hammerID        = 2347
	goldLeafID      = 4692
	plankID         = 960
	oakPlankID      = 8778
	teakPlankID     = 8780
	mahoganyPlankID = 8782
)

// Item ids are upstream ItemIdentifiers values (the generic
// scroll/casket/box/case per tier).
var tiers = []*tier{
	{name: "beginner", label: "Beginner", difficulty: 0, minLen: 1, maxLen: 3,
		scrollID: 23182, casketID: 23245, boxID: 24361, caseMinorID: 30902, caseMajorID: 30904},
	{name: "easy", label: "Easy", difficulty: 1, minLen: 2, maxLen: 4,
		stashLevel: 27, stashXP: 150, stashPlank: plankID, digMessage: "You've found another clue!",
		scrollID: 2677, casketID: 20546, boxID: 24362, caseMinorID: 30906, caseMajorID: 30908},
	{name: "medium", label: "Medium", difficulty: 2, minLen: 3, maxLen: 5,
		stashLevel: 42, stashXP: 250, stashPlank: oakPlankID,
		uriDisplay: "trail_medium_emote_exp9", uriMessage: "You've been given a clue!",
		scrollID: 2801, casketID: 20545, boxID: 24363, caseMinorID: 30910, caseMajorID: 30912},
	{name: "hard", label: "Hard", difficulty: 3, minLen: 4, maxLen: 6,
		stashLevel: 55, stashXP: 400, stashPlank: teakPlankID, digMessage: "You've found another clue!",
		puzzleImages: []int{1, 2, 3},
		scrollID:     2722, casketID: 20544, boxID: 24364, caseMinorID: 30914, caseMajorID: 30916},
	{name: "elite", label: "Elite", difficulty: 4, minLen: 5, maxLen: 7,
		stashLevel: 77, stashXP: 600, stashPlank: mahoganyPlankID,
		scrollID: 12073, casketID: 20543, boxID: 24365, caseMinorID: 30918, caseMajorID: 30920},
	{name: "master", label: "Master", difficulty: 5, minLen: 6, maxLen: 8,
		stashLevel: 88, stashXP: 1500, stashPlank: mahoganyPlankID, stashExtra: [][2]int{{goldLeafID, 1}},
		puzzleImages: []int{4, 5, 6, 9},
		puzzleBoxes: map[int]string{4: "trail_master_zulrah_puzzlebox", 5: "trail_master_cerberus_puzzlebox",
			6: "trail_master_gnomechild_puzzlebox", 9: "trail_master_tob_puzzlebox"},
		scrollID: 19835, casketID: 19836, boxID: 24366, caseMinorID: 30922, caseMajorID: 30924},
}

var memberTiers = tiers[1:]

func tierByName(name string) *tier {
	for _, t := range tiers {
		if t.name == name {
			return t
		}
	}
	return nil
}

func metaKey(t *tier) string { return "treasure-trails:" + t.name }
func completedAttr(t *tier) string {
	return "treasure-trails:" + t.name + "-completed"
}

type sender interface {
	SendInterface(id int)
	SendString(text string, uid int)
	SendVarbit(id, value int)
	SendVarp(id, value int)
	GetVarbit(id int) int
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendInterfaceRemoval()
	SendEnterAmountPrompt(title string)
}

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
	rand    func() float64
	defs    *cache.CacheDefinitions
	members bool
	// test seams
	spawn  func(id int, loc game.Location, owner *game.Player) *game.NPC
	remove func(npc *game.NPC) bool

	mu         sync.Mutex
	catalogues map[string]*catalogue
	beginner   *beginnerCatalogue
	loaded     bool
	uris       map[*game.Player]*uriState
	encounters map[*game.Player]*encounterState
	encOwners  map[*game.NPC]*game.Player
	playing    map[*game.Player]int
	boards     map[*game.Player]*boardSession
	shown      map[*game.Player]bool
	vesselPend map[*game.Player]string
	doneMsg    string
}

var shared = &state{
	rand:       mrand.Float64,
	catalogues: map[string]*catalogue{},
	uris:       map[*game.Player]*uriState{},
	encounters: map[*game.Player]*encounterState{},
	encOwners:  map[*game.NPC]*game.Player{},
	playing:    map[*game.Player]int{},
	boards:     map[*game.Player]*boardSession{},
	shown:      map[*game.Player]bool{},
	vesselPend: map[*game.Player]string{},
}

// SetDefinitions installs the cache definitions the clue-helper
// catalogue loads from (karamja precedent). Nil in NoCache mode.
func SetDefinitions(defs *cache.CacheDefinitions) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	shared.defs = defs
	shared.catalogues = map[string]*catalogue{}
	shared.beginner = nil
	shared.loaded = false
}

// SetMembersWorld installs the members-world flag capacity and
// vessel gates read (guilds/shantaypass precedent).
func SetMembersWorld(members bool) { shared.members = members }

func (s *state) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *state) pickIndex(n int) int {
	if n <= 0 {
		return 0
	}
	i := int(s.rand() * float64(n))
	if i >= n {
		i = n - 1
	}
	if i < 0 {
		i = 0
	}
	return i
}

func newToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("token-%d", mrand.Int63())
	}
	return hex.EncodeToString(b[:])
}

func distance(a, b game.Location) int {
	if a.Z != b.Z {
		return math.MaxInt32
	}
	dx, dy := a.X-b.X, a.Y-b.Y
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		return dx
	}
	return dy
}

func boolAttr(p *game.Player, key string) bool {
	v, _ := p.GetAttribute(key).(bool)
	return v
}

func intAttr(p *game.Player, key string) int {
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return 0
}

func heldID(p *game.Player, id int) bool {
	for _, item := range p.Inventory().Items() {
		if item.ID() == id && item.Amount() > 0 {
			return true
		}
	}
	return false
}

func countID(p *game.Player, id int) int {
	n := 0
	for _, item := range p.Inventory().Items() {
		if item.ID() == id {
			n += item.Amount()
		}
	}
	return n
}

func freeSlot(p *game.Player) int {
	for i, item := range p.Inventory().Items() {
		if item.Amount() <= 0 || item.ID() < 0 {
			return i
		}
	}
	return -1
}

// forceAdd is Inventory.forceAdd: inventory first, remainder
// owned on the ground (barrows precedent).
func forceAdd(p *game.Player, item game.Item) {
	inv := p.Inventory()
	fit := inv.GetAddableAmount(item)
	if fit > 0 {
		added := game.NewItemWithMeta(item.ID(), fit, item.Meta())
		inv.Add(added, true)
	}
	if fit < item.Amount() && game.Hooks.DropGroundItem != nil {
		game.Hooks.DropGroundItem(game.NewItemWithMeta(item.ID(), item.Amount()-fit, item.Meta()), p.Location(), p)
	}
}

func (s *state) spawnNPC(id int, loc game.Location, owner *game.Player) *game.NPC {
	if s.spawn != nil {
		return s.spawn(id, loc, owner)
	}
	if s.api == nil {
		return nil
	}
	npc := s.api.SpawnNpc(id, loc, owner)
	if npc != nil {
		npc.SetOwnerOnly(true)
		npc.MovementCoordinator().SetRadius(0)
	}
	return npc
}

func (s *state) removeNPC(npc *game.NPC) {
	if npc == nil {
		return
	}
	if s.remove != nil {
		s.remove(npc)
		return
	}
	if s.api != nil {
		s.api.RemoveNpc(npc)
	}
}

// freeTiles is Runtime.freeTiles without the region collision
// check: Go content has no blocked/canMovestart seam, so the
// four neighbours in upstream order are offered as-is (named
// deviation, PHASE109_PLAN.md).
func freeTiles(p *game.Player) []game.Location {
	o := p.Location()
	return []game.Location{
		{X: o.X + 1, Y: o.Y, Z: o.Z}, {X: o.X - 1, Y: o.Y, Z: o.Z},
		{X: o.X, Y: o.Y + 1, Z: o.Z}, {X: o.X, Y: o.Y - 1, Z: o.Z},
	}
}

func playDig(s *state, p *game.Player) {
	anim := 830 // human_dig
	if s.defs != nil {
		if id, ok, err := s.defs.GetSeqId("human_dig"); err == nil && ok {
			anim = id
		}
	}
	p.PerformAnimation(anim, 0)
	if snd := senderOf(p); snd != nil {
		snd.SendSoundEffect(1470, 1, 0, 0)
	}
}

func isSpadeDig(s *state, e *plugins.CanUseItemEvent) bool {
	if e == nil || (e.Allow != nil && !*e.Allow) {
		return false
	}
	if !regexp.MustCompile(`(?i)\bdig\b`).MatchString(e.Option) {
		return false
	}
	if e.ItemID != spadeID && e.ItemID != eastfloorSpade {
		return false
	}
	return heldID(e.Player, e.ItemID)
}

// ---- payload reflection (achievementdiaries precedent) ----
// Producers emit fragmented struct types and maps; fields are
// read/written by name, case-insensitively, map keys likewise.

func payloadField(payload any, names ...string) (reflect.Value, bool) {
	v := reflect.ValueOf(payload)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return reflect.Value{}, false
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Map {
		for _, name := range names {
			for _, k := range v.MapKeys() {
				if ks, ok := k.Interface().(string); ok && strings.EqualFold(ks, name) {
					return v.MapIndex(k), true
				}
			}
		}
		return reflect.Value{}, false
	}
	if v.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	t := v.Type()
	for _, name := range names {
		for i := 0; i < t.NumField(); i++ {
			if strings.EqualFold(t.Field(i).Name, name) {
				return v.Field(i), true
			}
		}
	}
	return reflect.Value{}, false
}

func payloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		if p, ok := m["player"].(*game.Player); ok {
			return p
		}
	}
	if f, ok := payloadField(payload, "Player", "Killer"); ok {
		if p, ok := f.Interface().(*game.Player); ok {
			return p
		}
	}
	return nil
}

func payloadInt(payload any, names ...string) (int, bool) {
	if m, ok := payload.(map[string]any); ok {
		for _, name := range names {
			for k, v := range m {
				if strings.EqualFold(k, name) {
					return anyInt(v)
				}
			}
		}
		return 0, false
	}
	f, ok := payloadField(payload, names...)
	if !ok {
		return 0, false
	}
	return anyInt(f.Interface())
}

func anyInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case *int:
		if n != nil {
			return *n, true
		}
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() {
		return 0, false
	}
	switch rv.Kind() {
	case reflect.Pointer:
		if !rv.IsNil() {
			return anyInt(rv.Elem().Interface())
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return int(rv.Float()), true
	}
	return 0, false
}

func payloadString(payload any, names ...string) (string, bool) {
	if m, ok := payload.(map[string]any); ok {
		for _, name := range names {
			for k, v := range m {
				if strings.EqualFold(k, name) {
					s, ok := v.(string)
					return s, ok
				}
			}
		}
		return "", false
	}
	f, ok := payloadField(payload, names...)
	if !ok {
		return "", false
	}
	s, ok := f.Interface().(string)
	return s, ok
}

func payloadBool(payload any, names ...string) (bool, bool) {
	if m, ok := payload.(map[string]any); ok {
		for _, name := range names {
			for k, v := range m {
				if strings.EqualFold(k, name) {
					switch b := v.(type) {
					case bool:
						return b, true
					case *bool:
						if b != nil {
							return *b, true
						}
					}
					return false, false
				}
			}
		}
		return false, false
	}
	f, ok := payloadField(payload, names...)
	if !ok {
		return false, false
	}
	switch b := f.Interface().(type) {
	case bool:
		return b, true
	case *bool:
		if b != nil {
			return *b, true
		}
	}
	return false, false
}

// payloadSet writes a field/key by name when present (or always
// for maps, where the key is created as upstream JS would).
func payloadSet(payload any, value any, names ...string) bool {
	if m, ok := payload.(map[string]any); ok {
		for _, name := range names {
			for k := range m {
				if strings.EqualFold(k, name) {
					m[k] = value
					return true
				}
			}
		}
		m[names[0]] = value
		return true
	}
	f, ok := payloadField(payload, names...)
	if !ok || !f.CanSet() {
		return false
	}
	v := reflect.ValueOf(value)
	if v.Type().AssignableTo(f.Type()) {
		f.Set(v)
		return true
	}
	if f.Kind() == reflect.Pointer && v.Type().AssignableTo(f.Type().Elem()) {
		p := reflect.New(f.Type().Elem())
		p.Elem().Set(v)
		f.Set(p)
		return true
	}
	if v.Type().ConvertibleTo(f.Type()) && f.Kind() != reflect.Interface {
		f.Set(v.Convert(f.Type()))
		return true
	}
	return false
}

// payloadDrops reads a Drops slice of structs/maps with
// ItemID/Amount fields, returning a setter for the edited list
// in the same element shape when possible.
type dropEntry struct {
	ItemID int
	Amount int
	Noted  bool
}

func payloadDrops(payload any) ([]dropEntry, func([]dropEntry), bool) {
	f, ok := payloadField(payload, "Drops")
	if !ok || f.Kind() != reflect.Slice {
		if m, isMap := payload.(map[string]any); isMap {
			raw, has := m["drops"]
			if !has {
				return nil, nil, false
			}
			list, isList := raw.([]any)
			if !isList {
				return nil, nil, false
			}
			var out []dropEntry
			for _, e := range list {
				id, _ := payloadInt(e, "itemId", "ItemID")
				amt, _ := payloadInt(e, "amount", "Amount")
				noted, _ := payloadBool(e, "noted", "Noted")
				out = append(out, dropEntry{id, amt, noted})
			}
			return out, func(next []dropEntry) {
				var rebuilt []any
				for _, d := range next {
					rebuilt = append(rebuilt, map[string]any{"itemId": d.ItemID, "amount": d.Amount, "noted": d.Noted})
				}
				m["drops"] = rebuilt
			}, true
		}
		return nil, nil, false
	}
	var out []dropEntry
	for i := 0; i < f.Len(); i++ {
		e := f.Index(i).Interface()
		id, _ := payloadInt(e, "ItemID", "itemId")
		amt, _ := payloadInt(e, "Amount", "amount")
		noted, _ := payloadBool(e, "Noted", "noted")
		out = append(out, dropEntry{id, amt, noted})
	}
	set := func(next []dropEntry) {
		if !f.CanSet() {
			return
		}
		slice := reflect.MakeSlice(f.Type(), 0, len(next))
		for _, d := range next {
			elem := reflect.New(f.Type().Elem()).Elem()
			setField(elem, d.ItemID, "ItemID")
			setField(elem, d.Amount, "Amount")
			setField(elem, d.Noted, "Noted")
			slice = reflect.Append(slice, elem)
		}
		f.Set(slice)
	}
	return out, set, true
}

func setField(elem reflect.Value, value any, name string) {
	if elem.Kind() == reflect.Pointer {
		return
	}
	f := elem.FieldByName(name)
	if f.IsValid() && f.CanSet() {
		v := reflect.ValueOf(value)
		if v.Type().AssignableTo(f.Type()) {
			f.Set(v)
		}
	}
}
