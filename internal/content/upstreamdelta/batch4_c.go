// Phase 142 upstream delta batch 4 (worker C): seven
// upstream plugins, behaviour transcribed from
// tsps-main/server/plugins (ids from the upstream generated
// identifier classes / cache gamevals; no verbatim imports):
//
//   - interface/NpcContact (members): the lunar_contact_npc
//     list (interface 75), its locked contacts, and the
//     conversation a pick opens.
//   - interface/KillLog (members): the Boss Kill Log
//     (kill_log), kill counts, resettable streaks.
//   - npcs/WizardJalarast (members): Trade opens the
//     splitbark skillmulti; the transcript's shop-dialogue
//     action and non-members condition.
//   - combat/Disease (members): the disease varp, its
//     30-tick skill drain, immunity and cures.
//   - npcs/ElunedEnchant (members): Enchant recharges
//     crystal teleport seeds for a falling fee.
//   - npcs/BasiliskKnights (members): melee/magic beside
//     the player, magic from where it can't step closer.
//   - npcs/CivilianCats (members): West Ardougne civilians
//     buy adult-or-later cats for Death runes.
//
// Seam census (Go, HEAD b90e8d0) and named gaps:
//
//   - NpcContact: the Go lunar port still opens its own
//     four-master option dialogue after emitting
//     magic:npc-contact (lunar/self.go openNpcContact);
//     upstream's spell only emits the event. This port
//     opens interface 75 on the event; until the
//     coordinator retires the lunar menu (and gives its
//     request a Handled leg), both UIs open. Contacts and
//     lock varbits resolve through SetDefinitionsBatch4C
//     (the npc_contact db table + npc gamevals); without
//     it the list opens but picks are inert.
//   - KillLog: Go's client-script args carry no arrays
//     (game.ClientScriptArg, protocol.ScriptArg), so the
//     killcounts draw is hand-encoded here (upstream
//     scriptArgs type 3/4 arrays) and sent as a raw
//     RUN_CLIENT_SCRIPT packet. Interface/component/varp
//     ids resolve through SetDefinitionsBatch4C; the
//     group falls back to upstream's 549, unresolved
//     buttons/varps fail closed (counts read 0).
//   - WizardJalarast: smalls' fresh Splitbark plugin
//     already claims Talk-to with its own menu, so the
//     transcript condition/action below are inert until
//     that Talk-to is retired; Trade is unclaimed and
//     live. The creation-menu seam is exact.
//   - Disease: Go has no showHitsplat seam (the vampyre
//     precedent), so the skill drain and the bracelet's
//     0 land without their splat; the Hitpoints fallback
//     is exact (pending damage, splat 4). The disease
//     varp id resolves through SetDefinitionsBatch4C;
//     without it the value still tracks and drains, only
//     the varp send is dropped. Nothing in Go emits
//     disease:inflict/cure or rejuvenation-pool:restored
//     yet; the handlers answer the typed events below
//     and the upstream map shapes.
//   - ElunedEnchant: diary:is-complete is answered by
//     achievementdiaries. The chant/sad seq ids resolve
//     through SetDefinitionsBatch4C; unresolved, the
//     lines keep the calm head.
//   - BasiliskKnights: content cannot build a
//     game.Combatant from a Mobile, so melee reach is
//     footprint adjacency without core's open-edge
//     (wall) check; beside-but-walled counts as melee
//     here where upstream casts. The mirror-shield drain
//     is slayer's existing table. Movement-queue
//     canMove/wasRouteInvalidated and the attack-speed
//     hook (game.Hooks.OnAttackSpeed) are exact.
//   - CivilianCats: no Go Pets plugin answers
//     pets:definitions, so the sellable set falls back
//     to the transcribed pet-table cat item ids when the
//     query goes unanswered, and the upstream
//     dependsOn: ["Pets"] is omitted (it would block
//     loading). diary:is-complete is answered.
package upstreamdelta

import (
	"encoding/binary"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
)

// --- shared state (batch4c-prefixed to avoid collisions) ---

// batch4cSender is the session surface this file sends
// through (PacketSender upstream); *session.Session
// satisfies it, a session without it drops the sends.
type batch4cSender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	GetVarp(id int) int
	SendInterface(id int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	IsSubInterfaceOpen(groupID int) bool
	SendPacket(packet []byte)
}

func batch4cSenderOf(p *game.Player) batch4cSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(batch4cSender)
	return s
}

type batch4cContact struct {
	name    string
	npcID   int // 0 = no conversation mapped
	variant string
}

type batch4cKillLogState struct {
	owner   *game.Player
	log     string
	pending int // row index, -1 = none
}

type batch4cStuck struct {
	x, y   int
	target *game.Mobile
	tx, ty int
}

type batch4cState struct {
	api   *plugins.Api
	emit  func(name string, payload any)
	tasks func() *game.TaskManager
	defs  *cache.CacheDefinitions

	// Cache-resolved ids; -1 = unresolved (fail closed).
	killLogGroup   int
	killLogReset   int
	killLogConfirm int
	killLogCancel  int
	killLogVarps   []int // per batch4cKillLogRows
	diseaseVarp    int
	chantSeq       int
	sadSeq         int
	contacts       map[int]batch4cContact
	lockVarbits    map[string]int

	openLogs     map[*game.Player]*batch4cKillLogState
	diseaseGen   map[*game.Player]int
	basiliskWait map[*game.NPC]batch4cStuck

	randFloat     func() float64             // test seam; nil = rand/v2
	randInt       func(n int) int            // test seam; nil = rand/v2
	scheduleDelay func(delay int, fn func()) // test seam; nil = task manager
}

func newBatch4cState() *batch4cState {
	return &batch4cState{
		killLogGroup:   -1,
		killLogReset:   -1,
		killLogConfirm: -1,
		killLogCancel:  -1,
		diseaseVarp:    -1,
		chantSeq:       -1,
		sadSeq:         -1,
		contacts:       map[int]batch4cContact{},
		lockVarbits:    map[string]int{},
		openLogs:       map[*game.Player]*batch4cKillLogState{},
		diseaseGen:     map[*game.Player]int{},
		basiliskWait:   map[*game.NPC]batch4cStuck{},
	}
}

var batch4c = newBatch4cState()

func (s *batch4cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
	s.tasks = api.GetTaskManager
}

func (s *batch4cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

func (s *batch4cState) float() float64 {
	if s.randFloat != nil {
		return s.randFloat()
	}
	return rand.Float64()
}

func (s *batch4cState) intn(n int) int {
	if n <= 0 {
		return 0
	}
	if s.randInt != nil {
		return s.randInt(n)
	}
	return rand.IntN(n)
}

// batch4cSchedule runs fn after delay ticks (upstream
// CountdownTask / Task(delay)); without a task manager
// the action never runs.
func (s *batch4cState) batch4cSchedule(delay int, fn func()) {
	if s.scheduleDelay != nil {
		s.scheduleDelay(delay, fn)
		return
	}
	if s.tasks != nil {
		if manager := s.tasks(); manager != nil {
			manager.Schedule(game.NewTask(delay, func(int64) bool {
				fn()
				return true
			}))
		}
	}
}

// SetDefinitionsBatch4C installs the cache definitions and
// resolves every gameval this file needs. The coordinator
// wiring must call it before hub load (the
// SetDefinitionsBatch3C precedent); entries that do not
// resolve stay inert.
func SetDefinitionsBatch4C(defs *cache.CacheDefinitions) {
	batch4c.defs = defs
	batch4c.resolveIDs()
}

func (s *batch4cState) resolveIDs() {
	s.killLogGroup, s.killLogReset = -1, -1
	s.killLogConfirm, s.killLogCancel = -1, -1
	s.diseaseVarp, s.chantSeq, s.sadSeq = -1, -1, -1
	s.killLogVarps = make([]int, len(batch4cKillLogRows))
	for i := range s.killLogVarps {
		s.killLogVarps[i] = -1
	}
	s.contacts = map[int]batch4cContact{}
	s.lockVarbits = map[string]int{}
	if s.defs == nil {
		return
	}
	iface := func(name string) int {
		if id, ok, err := s.defs.GetInterfaceId(name); err == nil && ok {
			return id
		}
		return -1
	}
	component := func(name string) int {
		if id, ok, err := s.defs.GetComponentId(name); err == nil && ok {
			return id
		}
		return -1
	}
	varp := func(name string) int {
		if id, ok, err := s.defs.GetVarpId(name); err == nil && ok {
			return id
		}
		return -1
	}
	s.killLogGroup = iface("kill_log")
	s.killLogReset = component("kill_log:reset")
	s.killLogConfirm = component("kill_log:confirm_reset")
	s.killLogCancel = component("kill_log:cancel_reset")
	for i, row := range batch4cKillLogRows {
		s.killLogVarps[i] = varp(row.varp)
	}
	s.diseaseVarp = varp("disease")
	if id, ok, err := s.defs.GetSeqId("chatchant1"); err == nil && ok {
		s.chantSeq = id
	}
	if id, ok, err := s.defs.GetSeqId("chatsad1"); err == nil && ok {
		s.sadSeq = id
	}
	for _, name := range batch4cLockVarbitNames {
		if id, ok, err := s.defs.GetVarbitId(name); err == nil && ok {
			s.lockVarbits[name] = id
		}
	}
	s.loadContacts()
}

// loadContacts reads the cache's npc_contact table (contact
// id + display name per row) and joins the transcribed
// conversation mapping (interface/data/npc-contact.json
// upstream: only the Slayer masters answer so far).
func (s *batch4cState) loadContacts() {
	table, ok, err := s.defs.GetDbTableId("npc_contact")
	if err != nil || !ok {
		return
	}
	contactColumn, ok1, err1 := s.defs.GetDbColumn(table, "contact_id")
	nameColumn, ok2, err2 := s.defs.GetDbColumn(table, "name")
	if err1 != nil || err2 != nil || !ok1 || !ok2 {
		return
	}
	rows, err := s.defs.GetDbTableRows(table)
	if err != nil {
		return
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		contactID := row.Int(contactColumn, -1)
		contact := batch4cContact{name: row.String(nameColumn)}
		if gameval, mapped := batch4cContactNPCs[contactID]; mapped {
			if id, ok, err := s.defs.GetNpcId(gameval); err == nil && ok {
				contact.npcID = id
			}
		}
		s.contacts[contactID] = contact
	}
}

func batch4cBoolPtr(b bool) *bool { return &b }

// batch4cAttrInt reads a numeric attribute (int in
// session, float64 after a JSON save round-trip).
func batch4cAttrInt(p *game.Player, key string) int {
	if p == nil {
		return 0
	}
	switch v := p.GetAttribute(key).(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// batch4cPayloadPlayer extracts the player from a custom
// event payload: the typed structs below, the upstream
// map shape, or another package's struct with a Player
// field (the lunar NPCContactRequest).
func batch4cPayloadPlayer(payload any) *game.Player {
	if m, ok := payload.(map[string]any); ok {
		player, _ := m["player"].(*game.Player)
		return player
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		if field := value.Elem().FieldByName("Player"); field.IsValid() {
			player, _ := field.Interface().(*game.Player)
			return player
		}
	}
	return nil
}

// batch4cPayloadInt reads an integer field from a map or
// struct payload (int/float64 tolerant); ok reports the
// field was present.
func batch4cPayloadInt(payload any, mapKey, field string) (int, bool) {
	if m, ok := payload.(map[string]any); ok {
		switch v := m[mapKey].(type) {
		case int:
			return v, true
		case int64:
			return int(v), true
		case float64:
			return int(v), true
		}
		return 0, false
	}
	value := reflect.ValueOf(payload)
	if value.Kind() == reflect.Pointer && !value.IsNil() &&
		value.Elem().Kind() == reflect.Struct {
		f := value.Elem().FieldByName(field)
		if f.IsValid() && f.CanInterface() {
			switch v := f.Interface().(type) {
			case int:
				return v, true
			case *int:
				if v != nil {
					return *v, true
				}
			}
		}
	}
	return 0, false
}

// batch4cDiaryCompleteRequest is the "diary:is-complete"
// query; the achievementdiaries answerer fills Complete.
type batch4cDiaryCompleteRequest struct {
	Player   *game.Player
	Diary    string
	Tier     string
	Complete bool
}

func (s *batch4cState) batch4cDiaryComplete(player *game.Player, diary, tier string) bool {
	request := &batch4cDiaryCompleteRequest{Player: player, Diary: diary, Tier: tier}
	s.emitEvent("diary:is-complete", request)
	return request.Complete
}

// Transcribed ids (upstream ItemIdentifiers/NpcIdentifiers,
// cache-derived).
const (
	batch4cCoinsID     = 995 // COINS
	batch4cDeathRuneID = 560 // DEATH_RUNE
)

// ---------------------------------------------------------------------------
// NpcContact (interface/NpcContact.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cContactInterface  = 75 // lunar_contact_npc
	batch4cContactListUID    = (batch4cContactInterface << 16) | 4
	batch4cMainModalScript   = 2524 // toplevel_mainmodal_open
	batch4cLastContactVarbit = 5006 // lunar_contact_lastid
)

// contact_id -> the NPC gameval whose conversation the
// contact opens (upstream data/npc-contact.json; no
// variant is used yet upstream).
var batch4cContactNPCs = map[int]string{
	6:  "slayer_master_1_tureal",
	7:  "slayer_master_2_mazchna",
	8:  "slayer_master_3",
	9:  "slayer_master_4",
	10: "slayer_master_nieve",
	11: "slayer_master_5_duradel",
	18: "slayer_master_7",
	20: "slayer_master_8",
	22: "slayer_master_9_active",
	23: "slayer_master_mortimer_vis",
}

var batch4cLockVarbitNames = []string{
	"handsand_quest", "porcine", "wilderness_master_warning",
	"konar_spoken", "mortimer_introduction", "dream_prog", "wgs",
	"zeah_playerhasvisited", "zeah_shayzien_metcrimefighter",
	"trail_watson_spoken", "con_contract_discussed",
}

// NpcContactSelectedEvent is the
// "magic:npc-contact-selected" payload ({player, name,
// contactId, handled} upstream): content may answer a
// contact first by setting Handled.
type NpcContactSelectedEvent struct {
	Player    *game.Player
	Name      string
	ContactID int
	Handled   bool
}

func (s *batch4cState) batch4cVarbit(player *game.Player, name string) int {
	id, ok := s.lockVarbits[name]
	if !ok {
		return 0
	}
	if sender := batch4cSenderOf(player); sender != nil {
		return sender.GetVarbit(id)
	}
	return 0
}

func batch4cVarp(player *game.Player, id int) int {
	if sender := batch4cSenderOf(player); sender != nil {
		return sender.GetVarp(id)
	}
	return 0
}

func batch4cBaseLevel(player *game.Player, skill int) int {
	if player == nil || player.Skills() == nil {
		return 0
	}
	return player.Skills().MaxLevel(skill)
}

// batch4cContactLocked is cs2 9733's lock conditions:
// when the cache shows the contact greyed out. Lanthus,
// Vannaka and Chaeldar are never locked; the other cs2
// conditions pick an alternate NPC, not a lock.
func (s *batch4cState) batch4cContactLocked(player *game.Player, contactID int) bool {
	switch contactID {
	case 1: // Honest Jimmy
		return batch4cBaseLevel(player, game.SkillCooking) < 40
	case 2: // Bert the Sandman
		return s.batch4cVarbit(player, "handsand_quest") < 160
	case 4: // Advisor Ghrim
		return batch4cVarp(player, 359) < 100
	case 5: // Dark Mage
		return batch4cVarp(player, 492) < 4
	case 22: // Spria
		return s.batch4cVarbit(player, "porcine") < 40
	case 18: // Krystilia
		return s.batch4cVarbit(player, "wilderness_master_warning") == 0
	case 20: // Konar
		return s.batch4cVarbit(player, "konar_spoken") == 0
	case 23: // Mortimer
		return s.batch4cVarbit(player, "mortimer_introduction") == 0
	case 12: // Murphy
		return batch4cBaseLevel(player, game.SkillFishing) < 15
	case 13: // Cyrisus
		return s.batch4cVarbit(player, "dream_prog") < 16 ||
			s.batch4cVarbit(player, "wgs") > 660
	case 14: // Smoggy
		return s.batch4cVarbit(player, "zeah_playerhasvisited") == 0
	case 15: // Ginea
		return s.batch4cVarbit(player, "zeah_shayzien_metcrimefighter") == 0
	case 16: // Watson
		return s.batch4cVarbit(player, "trail_watson_spoken") == 0
	case 19: // Barbarian Guard
		return batch4cVarp(player, 77) != 2 && batch4cVarp(player, 76) < 6
	case 21: // Amy
		return s.batch4cVarbit(player, "con_contract_discussed") == 0
	case 17: // Random
		return s.batch4cVarbit(player, "dream_prog") < 28
	}
	return false
}

// batch4cOpenNpcContact opens the contact list in the
// main modal, as live does. The client builds the list
// itself from the cache's npc_contact table.
func (s *batch4cState) batch4cOpenNpcContact(payload any) {
	player := batch4cPayloadPlayer(payload)
	if player == nil {
		return
	}
	if sender := batch4cSenderOf(player); sender != nil {
		sender.SendClientScript(batch4cMainModalScript,
			game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	}
	player.SendInterface(batch4cContactInterface)
}

// batch4cTriggerInts decodes if_triggeroplocal's zigzag
// varint arguments (widgetGroup.triggerInts upstream).
func batch4cTriggerInts(argsData []byte) []int {
	ints := []int{}
	value, shift := 0, uint(0)
	for _, b := range argsData {
		value |= int(b&0x7f) << shift
		shift += 7
		if b&0x80 != 0 {
			continue
		}
		ints = append(ints, (value>>1)^-(value&1))
		value, shift = 0, 0
	}
	return ints
}

// batch4cTalkContact opens the contact's conversation
// through npc-dialogue:start; false when none is mapped
// or nothing plays.
func (s *batch4cState) batch4cTalkContact(player *game.Player, contact batch4cContact) bool {
	if contact.npcID <= 0 {
		return false
	}
	request := &game.StartNamedRequest{
		Player:         player,
		NPCID:          contact.npcID,
		HasNPCID:       true,
		DefinitionName: contact.name,
		DefinitionID:   contact.npcID,
	}
	if contact.variant != "" {
		request.Variant = contact.variant
		request.HasVariant = true
		request.Exact = true
	}
	s.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

func (s *batch4cState) batch4cChooseContact(event *plugins.InterfaceActionClickEvent) {
	if event == nil || !event.ScriptTrigger ||
		event.ButtonID != batch4cContactListUID || event.Player == nil {
		return
	}
	player := event.Player
	if player.GetInterfaceId() != batch4cContactInterface {
		return
	}
	ints := batch4cTriggerInts(event.ArgsData)
	if len(ints) == 0 {
		return
	}
	contactID := ints[0]
	contact, ok := s.contacts[contactID]
	if !ok {
		return
	}
	event.Handled = true
	// A locked contact's row still has its Contact op; the
	// list stays open and nothing is sent.
	if s.batch4cContactLocked(player, contactID) {
		return
	}
	if sender := batch4cSenderOf(player); sender != nil {
		sender.SendVarbit(batch4cLastContactVarbit, contactID)
		sender.SendInterfaceRemoval()
	}
	selected := &NpcContactSelectedEvent{
		Player: player, Name: contact.name, ContactID: contactID,
	}
	s.emitEvent("magic:npc-contact-selected", selected)
	if selected.Handled || s.batch4cTalkContact(player, contact) {
		return
	}
	// No capture or transcript gives these contacts'
	// answers yet (upstream "Not covered").
	player.SendMessage("You contact " + contact.name + ".")
}

// NpcContactPlugin is interface/NpcContact (members).
var NpcContactPlugin = plugins.Plugin{
	Name:        "NpcContact",
	Description: "NPC Contact's contact list (interface 75) and the conversation each contact opens.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.OnCustomEvent("magic:npc-contact", batch4c.batch4cOpenNpcContact)
		api.OnInterfaceActionClick(batch4c.batch4cChooseContact)
	},
}

// ---------------------------------------------------------------------------
// KillLog (interface/KillLog.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cKillLogGroupFallback = 549 // kill_log
	batch4cKillcountsScript     = 9525
	batch4cKillLogFlagOp1       = 1 << 1
	batch4cAwakenedStreak       = -1
	batch4cStreakBasesAttr      = "kill-log:streak-bases"
	batch4cKillLogTitle         = "Boss Kill Log"
)

type batch4cKillLogRow struct {
	name     string
	varp     string
	streakOf string // the standard row an Awakened row shares its streak with
}

// The boss log's rows in capture order (upstream
// interface/data/kill-log.json); each count is its cache
// kill-count varp.
var batch4cKillLogRows = []batch4cKillLogRow{
	{"Abyssal Sire", "total_abyssalsire_kills", ""},
	{"Alchemical Hydra", "total_hydraboss_kills", ""},
	{"Amoxliatl", "total_amoxliatl_kills", ""},
	{"Araxxor", "total_araxxor_kills", ""},
	{"Artio", "total_artio_kills", ""},
	{"Barrows Chests", "total_barrows_chests", ""},
	{"Bryophyta", "total_bryophyta_kills", ""},
	{"Callisto", "total_callisto_kills", ""},
	{"Calvar'ion", "total_calvarion_kills", ""},
	{"Cerberus", "total_cerberus_kills", ""},
	{"Chambers of Xeric", "total_completed_xericchambers", ""},
	{"Chambers of Xeric: Challenge Mode", "total_completed_xericchambers_challenge", ""},
	{"Chaos Elemental", "total_chaosele_kills", ""},
	{"Chaos Fanatic", "total_chaosfanatic_kills", ""},
	{"Commander Zilyana", "total_saradomin_kills", ""},
	{"Corporeal Beast", "total_corp_kills", ""},
	{"Crazy Archaeologist", "total_crazyarchaeologist_kills", ""},
	{"Dagannoth Prime", "total_prime_kills", ""},
	{"Dagannoth Rex", "total_rex_kills", ""},
	{"Dagannoth Supreme", "total_supreme_kills", ""},
	{"Deranged Archaeologist", "total_derangedarchaeologist_kills", ""},
	{"Duke Sucellus", "total_duke_sucellus_kills", ""},
	{"Duke Sucellus (Awakened)", "total_duke_sucellus_awakened_kills", "Duke Sucellus"},
	{"General Graardor", "total_bandos_kills", ""},
	{"Giant Mole", "total_mole_kills", ""},
	{"Grotesque Guardians", "total_gargboss_kills", ""},
	{"Hespori", "total_hespori_kills", ""},
	{"The Hueycoatl", "total_huey_kills", ""},
	{"K'ril Tsutsaroth", "total_zamorak_kills", ""},
	{"Kalphite Queen", "total_kalphite_kills", ""},
	{"King Black Dragon", "total_kbd_kills", ""},
	{"Kraken", "total_kraken_boss_kills", ""},
	{"Kree'Arra", "total_armadyl_kills", ""},
	{"The Leviathan", "total_leviathan_kills", ""},
	{"The Leviathan (Awakened)", "total_leviathan_awakened_kills", "The Leviathan"},
	{"Mimic", "total_mimic_kills", ""},
	{"Moons of Peril Chests", "total_pmoon_chests", ""},
	{"Nex", "total_nex_kills", ""},
	{"Obor", "total_hillgiant_boss_kills", ""},
	{"Phantom Muspah", "total_muspah_kills", ""},
	{"Phosani's Nightmare", "total_nightmare_challenge_kills", ""},
	{"Scurrius", "total_rat_boss_kills", ""},
	{"Sarachnis", "total_sarachnis_kills", ""},
	{"Scorpia", "total_scorpia_kills", ""},
	{"Skotizo", "total_cata_boss_kills", ""},
	{"Sol Heredit", "total_sol_kills", ""},
	{"Spindel", "total_spindel_kills", ""},
	{"Tempoross", "total_tempoross_kills", ""},
	{"The Corrupted Gauntlet", "total_completed_gauntlet_hm", ""},
	{"The Gauntlet", "total_completed_gauntlet", ""},
	{"The Nightmare", "total_nightmare_kills", ""},
	{"The Royal Titans", "total_royal_titan_kills", ""},
	{"Theatre of Blood", "total_completed_theatreofblood", ""},
	{"Theatre of Blood: Entry Mode", "total_completed_theatreofblood_story", ""},
	{"Theatre of Blood: Hard Mode", "total_completed_theatreofblood_hard", ""},
	{"Thermonuclear Smoke Devil", "total_thermy_kills", ""},
	{"Tombs of Amascut", "total_completed_tombsofamascut", ""},
	{"Tombs of Amascut: Entry Mode", "total_completed_tombsofamascut_entry", ""},
	{"Tombs of Amascut: Expert Mode", "total_completed_tombsofamascut_expert", ""},
	{"TzKal-Zuk", "total_zuk_kills", ""},
	{"TzTok-Jad", "total_jad_kills", ""},
	{"Vardorvis", "total_vardorvis_kills", ""},
	{"Vardorvis (Awakened)", "total_vardorvis_awakened_kills", "Vardorvis"},
	{"Venenatis", "total_venenatis_kills", ""},
	{"Vet'ion", "total_vetion_kills", ""},
	{"Vorkath", "total_vorkath_kills", ""},
	{"The Whisperer", "total_whisperer_kills", ""},
	{"The Whisperer (Awakened)", "total_whisperer_awakened_kills", "The Whisperer"},
	{"Wintertodt", "total_wintertodt_kills", ""},
	{"Zalcano", "total_zalcano_kills", ""},
	{"Zulrah", "total_snakeboss_kills", ""},
}

// KillLogOpenEvent is the "kill-log:open" payload
// ({player, owner?, log: "boss"} upstream; Owner is whose
// log it is, for a visitor reading a house's adventure
// log). Handled is set when the log opens.
type KillLogOpenEvent struct {
	Player  *game.Player
	Owner   *game.Player
	Log     string
	Handled bool
}

func (s *batch4cState) batch4cKillLogGroupID() int {
	if s.killLogGroup >= 0 {
		return s.killLogGroup
	}
	return batch4cKillLogGroupFallback
}

// batch4cKills is the owner's count for one row: its
// kill-count varp's value, floored at 0.
func (s *batch4cState) batch4cKills(owner *game.Player, row int) int {
	if row < 0 || row >= len(s.killLogVarps) || s.killLogVarps[row] < 0 {
		return 0
	}
	return max(0, batch4cVarp(owner, s.killLogVarps[row]))
}

func batch4cStreakBases(owner *game.Player) map[string]int {
	bases := map[string]int{}
	if owner == nil {
		return bases
	}
	switch v := owner.GetAttribute(batch4cStreakBasesAttr).(type) {
	case map[string]int:
		for name, base := range v {
			bases[name] = base
		}
	case map[string]any:
		for name, raw := range v {
			switch n := raw.(type) {
			case int:
				bases[name] = n
			case int64:
				bases[name] = int(n)
			case float64:
				bases[name] = int(n)
			}
		}
	}
	return bases
}

// batch4cStreakKills is a standard row's kills with its
// Awakened rows', which share its streak.
func (s *batch4cState) batch4cStreakKills(owner *game.Player, row int) int {
	sum := 0
	for i, other := range batch4cKillLogRows {
		if i == row || other.streakOf == batch4cKillLogRows[row].name {
			sum += s.batch4cKills(owner, i)
		}
	}
	return sum
}

// batch4cStreak is the kills since the owner last reset
// the row (the whole count before any reset); an
// Awakened row reads -1, which the script shows as "---".
func (s *batch4cState) batch4cStreak(owner *game.Player, row int) int {
	if batch4cKillLogRows[row].streakOf != "" {
		return batch4cAwakenedStreak
	}
	base := batch4cStreakBases(owner)[batch4cKillLogRows[row].name]
	return max(0, s.batch4cStreakKills(owner, row)-base)
}

// batch4cKillcountsPacket hand-encodes the killcounts
// script call: Go's script args carry no arrays, so the
// stringarray/intarray arguments are written in upstream
// scriptArgs' form (type 4/3, u16 length, values) inside
// a RUN_CLIENT_SCRIPT packet.
func batch4cKillcountsPacket(names []string, kills, streaks []int, title string, canReset int) []byte {
	payload := make([]byte, 2)
	binary.BigEndian.PutUint16(payload, batch4cKillcountsScript)
	payload = append(payload, 5) // argument count
	// names: stringarray
	payload = append(payload, 4, byte(len(names)>>8), byte(len(names)))
	for _, name := range names {
		payload = append(payload, name...)
		payload = append(payload, 0)
	}
	for _, values := range [][]int{kills, streaks} {
		payload = append(payload, 3, byte(len(values)>>8), byte(len(values)))
		for _, value := range values {
			var buf [4]byte
			binary.BigEndian.PutUint32(buf[:], uint32(int32(value)))
			payload = append(payload, buf[:]...)
		}
	}
	// title: string, canReset: int
	payload = append(payload, 0)
	payload = append(payload, title...)
	payload = append(payload, 0, 1)
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], uint32(int32(canReset)))
	payload = append(payload, buf[:]...)
	packet, err := protocol.EncodePacket(protocol.ServerRunClientScript, payload)
	if err != nil {
		return nil
	}
	return packet
}

func (s *batch4cState) batch4cDrawKillLog(player *game.Player, state *batch4cKillLogState) {
	sender := batch4cSenderOf(player)
	if sender == nil {
		return
	}
	names := make([]string, len(batch4cKillLogRows))
	kills := make([]int, len(batch4cKillLogRows))
	streaks := make([]int, len(batch4cKillLogRows))
	for i, row := range batch4cKillLogRows {
		names[i] = row.name
		kills[i] = s.batch4cKills(state.owner, i)
		streaks[i] = s.batch4cStreak(state.owner, i)
	}
	canReset := 0
	if state.owner == player {
		canReset = 1
	}
	if packet := batch4cKillcountsPacket(names, kills, streaks, batch4cKillLogTitle, canReset); packet != nil {
		sender.SendPacket(packet)
	}
}

func (s *batch4cState) batch4cOpenKillLog(payload any) {
	var player, owner *game.Player
	log := "boss"
	var markHandled func()
	switch e := payload.(type) {
	case *KillLogOpenEvent:
		if e == nil {
			return
		}
		player, owner = e.Player, e.Owner
		if e.Log != "" {
			log = e.Log
		}
		markHandled = func() { e.Handled = true }
	case map[string]any:
		player, _ = e["player"].(*game.Player)
		owner, _ = e["owner"].(*game.Player)
		if name, ok := e["log"].(string); ok && name != "" {
			log = name
		}
		markHandled = func() { e["handled"] = true }
	default:
		return
	}
	if player == nil || log != "boss" {
		return
	}
	if owner == nil {
		owner = player
	}
	state := &batch4cKillLogState{owner: owner, log: log, pending: -1}
	s.openLogs[player] = state
	player.SendInterface(s.batch4cKillLogGroupID())
	if owner == player && s.killLogReset >= 0 {
		if sender := batch4cSenderOf(player); sender != nil {
			sender.SendInterfaceFlagsRange(s.killLogReset, 0,
				len(batch4cKillLogRows)-1, batch4cKillLogFlagOp1)
		}
	}
	s.batch4cDrawKillLog(player, state)
	markHandled()
}

// batch4cOpenKillLogState is the player's open log, while
// the kill log is still their modal.
func (s *batch4cState) batch4cOpenKillLogState(player *game.Player) *batch4cKillLogState {
	state := s.openLogs[player]
	if state == nil {
		return nil
	}
	if sender := batch4cSenderOf(player); sender != nil &&
		!sender.IsSubInterfaceOpen(s.batch4cKillLogGroupID()) {
		delete(s.openLogs, player)
		return nil
	}
	return state
}

// batch4cKillLogClick answers the reset/confirm/cancel
// buttons. Upstream's button hooks claim the click
// whether or not a log is open, so a matching button id
// is always claimed here.
func (s *batch4cState) batch4cKillLogClick(event *plugins.InterfaceActionClickEvent) {
	if event == nil || event.Player == nil {
		return
	}
	player := event.Player
	switch event.ButtonID {
	case s.killLogReset:
		if s.killLogReset < 0 {
			return
		}
		event.Handled = true
		state := s.batch4cOpenKillLogState(player)
		if state == nil || state.owner != player {
			return
		}
		// An Awakened row's reset is refused by the client
		// (script 1587); it never opens the box.
		state.pending = -1
		if event.HasSlot && event.Slot >= 0 && event.Slot < len(batch4cKillLogRows) &&
			batch4cKillLogRows[event.Slot].streakOf == "" {
			state.pending = event.Slot
		}
	case s.killLogConfirm:
		if s.killLogConfirm < 0 {
			return
		}
		event.Handled = true
		state := s.batch4cOpenKillLogState(player)
		if state == nil {
			return
		}
		row := state.pending
		state.pending = -1
		if row < 0 || state.owner != player {
			return
		}
		bases := batch4cStreakBases(player)
		bases[batch4cKillLogRows[row].name] = s.batch4cStreakKills(player, row)
		player.SetAttribute(batch4cStreakBasesAttr, bases)
		// Ours upstream: no capture confirms a reset, so the
		// server's answer (redrawing the log) is ours.
		s.batch4cDrawKillLog(player, state)
	case s.killLogCancel:
		if s.killLogCancel < 0 {
			return
		}
		event.Handled = true
		if state := s.batch4cOpenKillLogState(player); state != nil {
			state.pending = -1
		}
	}
}

// KillLogPlugin is interface/KillLog (members).
var KillLogPlugin = plugins.Plugin{
	Name:        "KillLog",
	Description: "The Boss Kill Log: each boss's kill count and the player's resettable streak, opened from the ring of wealth and the POH adventure log.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.PersistAttribute(batch4cStreakBasesAttr, map[string]int{})
		api.OnCustomEvent("kill-log:open", batch4c.batch4cOpenKillLog)
		api.OnInterfaceActionClick(batch4c.batch4cKillLogClick)
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil {
				delete(batch4c.openLogs, event.Player)
			}
		})
	},
}

// ---------------------------------------------------------------------------
// WizardJalarast (npcs/WizardJalarast.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cJalarastID        = 3232 // armourmaking_wizard
	batch4cJalarastName      = "Wizard Jalarast"
	batch4cBarkID            = 3239 // hollow_bark
	batch4cFineClothID       = 3470 // fine_cloth
	batch4cMenuTitle         = "How many do you wish to buy?"
	batch4cMenuMode          = 20 // skillmulti_setup's first argument
	batch4cShopVariant       = "shop-dialogue"
	batch4cShopAction        = "Continues with shop dialogue."
	batch4cNonMembersCond    = "If the player is on a non-members world:"
	batch4cHasSuppliesCond   = "If the player has the supplies:"
	batch4cLacksSuppliesCond = "If the player does not have the supplies:"
	batch4cRefusalSeq        = 611 // chatsad2
)

type batch4cSplitbarkPiece struct {
	id     int
	label  string
	option string
	pieces int // bark and fine cloth, each
	coins  int
}

// The menu's pieces in its order, with the transcript's
// option and the bark/cloth and coins it takes.
var batch4cSplitbarkPieces = []batch4cSplitbarkPiece{
	{3385, "Helm", "Buy Helm", 2, 6000},           // splitbark_helm
	{3387, "Body", "Buy Body", 4, 37000},          // splitbark_body
	{3389, "Legs", "Buy Legs", 3, 32000},          // splitbark_legs
	{3391, "Gauntlets", "Buy Gauntlets", 1, 1000}, // splitbark_gauntlets
	{3393, "Boots", "Buy Boots", 1, 1000},         // splitbark_greaves
}

func batch4cIsJalarast(npcID int, definitionName string) bool {
	return npcID == batch4cJalarastID || definitionName == batch4cJalarastName
}

func batch4cHasSupplies(player *game.Player, piece batch4cSplitbarkPiece) bool {
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	return inv.GetAmount(batch4cBarkID) >= piece.pieces &&
		inv.GetAmount(batch4cFineClothID) >= piece.pieces &&
		inv.GetAmount(batch4cCoinsID) >= piece.coins
}

// batch4cMakeSplitbark: the materials and coins go, then
// the piece comes into the room they leave. Only unnoted
// bark and cloth count (ours upstream).
func batch4cMakeSplitbark(player *game.Player, piece batch4cSplitbarkPiece) {
	inv := player.Inventory()
	inv.DeleteNumber(batch4cBarkID, piece.pieces)
	inv.DeleteNumber(batch4cFineClothID, piece.pieces)
	inv.DeleteNumber(batch4cCoinsID, piece.coins)
	inv.Adds(piece.id, 1)
	inv.RefreshItems()
}

// batch4cOutcomeSteps narrows the shop-dialogue variant
// to the picked piece's supplies-condition lines; the
// refusal keeps chatsad2, the made line the transcript's
// default head.
func batch4cOutcomeSteps(piece batch4cSplitbarkPiece, made bool) func([]definition.DialogueStep) []definition.DialogueStep {
	return func(steps []definition.DialogueStep) []definition.DialogueStep {
		for _, step := range steps {
			if step.Type != "choice" {
				continue
			}
			for _, option := range step.Options {
				if option.Text != piece.option {
					continue
				}
				wanted := batch4cLacksSuppliesCond
				if made {
					wanted = batch4cHasSuppliesCond
				}
				for _, branch := range option.Steps {
					if branch.Type == "condition" && branch.Text == wanted {
						lines := append([]definition.DialogueStep(nil), branch.Steps...)
						if !made {
							for i := range lines {
								if lines[i].HasNPC {
									lines[i].Expression = batch4cRefusalSeq
									lines[i].HasExpression = true
								}
							}
						}
						return lines
					}
				}
				return nil
			}
		}
		return nil
	}
}

func (s *batch4cState) batch4cChooseSplitbark(player *game.Player, npc *game.NPC, itemID int) {
	for _, piece := range batch4cSplitbarkPieces {
		if piece.id != itemID {
			continue
		}
		made := batch4cHasSupplies(player, piece)
		if made {
			batch4cMakeSplitbark(player, piece)
		}
		s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
			Player:          player,
			NPC:             npc,
			NPCID:           batch4cJalarastID,
			HasNPCID:        true,
			DefinitionName:  batch4cJalarastName,
			DefinitionID:    batch4cJalarastID,
			Variant:         batch4cShopVariant,
			VariantPage:     batch4cJalarastName,
			HasVariant:      true,
			VariantIsObject: true,
			Select:          batch4cOutcomeSteps(piece, made),
		})
		return
	}
}

func (s *batch4cState) batch4cOpenSplitbarkMenu(player *game.Player, npc *game.NPC) {
	items := make([]int, len(batch4cSplitbarkPieces))
	labels := make([]string, len(batch4cSplitbarkPieces))
	for i, piece := range batch4cSplitbarkPieces {
		items[i], labels[i] = piece.id, piece.label
	}
	one := 1
	menu := game.NewCreationMenu(batch4cMenuTitle, items,
		func(itemID, _ int) { s.batch4cChooseSplitbark(player, npc, itemID) },
		game.CreationMenuOptions{
			Labels: labels, MaxAmount: &one, LastAmount: &one, Mode: batch4cMenuMode,
		})
	if player.Session == nil {
		return
	}
	sender, ok := player.Session.(game.CreationMenuSender)
	if !ok {
		return
	}
	lastItem, hasLastItem := player.CreationMenuLastItem()
	sender.SendCreationMenu(menu, player.ItemName, lastItem, hasLastItem)
}

func (s *batch4cState) batch4cJalarastTrade(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	s.batch4cOpenSplitbarkMenu(event.Player, event.NPC)
	return true
}

// batch4cJalarastCondition answers the transcript's
// non-members branch false; this plugin is members-only,
// so on a free world it stays unanswered and the
// transcript's refusal plays.
func batch4cJalarastCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Text != batch4cNonMembersCond {
		return nil
	}
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if !batch4cIsJalarast(event.NpcID, name) {
		return nil
	}
	return batch4cBoolPtr(false)
}

// batch4cJalarastAction: Talk-to's "Can you make me some
// armour please?" carries on into the menu once the
// chatbox closes.
func (s *batch4cState) batch4cJalarastAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Handled || event.Player == nil ||
		event.Text != batch4cShopAction ||
		!batch4cIsJalarast(event.NPCID, event.DefinitionName) {
		return
	}
	event.Handled = true
	event.End = true
	player, npc := event.Player, event.NPC
	s.batch4cSchedule(1, func() {
		if player.IsRegistered() &&
			(player.GetDialogueManager() == nil || !player.GetDialogueManager().IsActive()) {
			s.batch4cOpenSplitbarkMenu(player, npc)
		}
	})
}

// WizardJalarastPlugin is npcs/WizardJalarast (members).
var WizardJalarastPlugin = plugins.Plugin{
	Name:        "WizardJalarast",
	Description: "Wizard Jalarast at the Wizards' Tower makes splitbark armour: Trade opens the purchase menu, and each piece takes its bark, fine cloth and coins.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.OnNpcInteraction(batch4cJalarastName, map[string]plugins.NpcInteractionHandler{
			"Trade": batch4c.batch4cJalarastTrade,
		})
		api.OnNpcDialogueCondition(batch4cJalarastCondition)
		api.OnCustomEvent("npc-dialogue:action", batch4c.batch4cJalarastAction)
	},
}

// ---------------------------------------------------------------------------
// Disease (combat/Disease.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cDiseaseAttr      = "disease:value"
	batch4cDiseaseStepTicks = 30
	batch4cDiseaseStrength  = 5
	batch4cDiseaseSplat     = 4 // the cache's hitsplat 4, on every drain
	batch4cInoculationID    = 11088
	batch4cDiseasedLine     = "You have become diseased!"
)

// DiseaseInflictEvent is the "disease:inflict" payload
// ({player, value} upstream).
type DiseaseInflictEvent struct {
	Player *game.Player
	Value  int
}

// DiseaseCureEvent is the "disease:cure" payload
// ({player, amount?, immunity?} upstream): Amount nil
// takes all of it off; once cured, Immunity steps of
// immunity are left and Cured is set.
type DiseaseCureEvent struct {
	Player   *game.Player
	Amount   *int
	Immunity int
	Cured    bool
}

// DiseaseStateEvent is the "disease:state" query
// ({player} -> value upstream; 0 = neither diseased nor
// immune, negative = immune).
type DiseaseStateEvent struct {
	Player *game.Player
	Value  int
}

func batch4cDiseaseValue(player *game.Player) int {
	return batch4cAttrInt(player, batch4cDiseaseAttr)
}

// batch4cSetDisease sets the value, sends the varp, and
// restarts the 30-tick clock (recorded upstream: the
// clock restarts whenever the varp is set).
func (s *batch4cState) batch4cSetDisease(player *game.Player, value int) {
	player.SetAttribute(batch4cDiseaseAttr, value)
	if s.diseaseVarp >= 0 {
		player.SendVarp(s.diseaseVarp, value)
	}
	s.diseaseGen[player]++
	if value != 0 {
		gen := s.diseaseGen[player]
		s.batch4cSchedule(batch4cDiseaseStepTicks, func() {
			s.batch4cDiseaseStep(player, gen)
		})
	}
}

func (s *batch4cState) batch4cDiseaseStep(player *game.Player, gen int) {
	if s.diseaseGen[player] != gen || !player.IsRegistered() {
		return
	}
	value := batch4cDiseaseValue(player)
	if value == 0 {
		return
	}
	next := value - 1
	if value < 0 {
		next = value + 1
	}
	player.SetAttribute(batch4cDiseaseAttr, next)
	if s.diseaseVarp >= 0 {
		player.SendVarp(s.diseaseVarp, next)
	}
	if value > 0 {
		amount := (value + batch4cDiseaseStrength - 1) / batch4cDiseaseStrength
		s.batch4cSchedule(1, func() {
			if player.IsRegistered() &&
				player.Skills().CurrentLevel(game.SkillHitpoints) > 0 {
				s.batch4cDiseaseDrain(player, amount)
			}
		})
	}
	if next != 0 {
		s.batch4cSchedule(batch4cDiseaseStepTicks, func() {
			s.batch4cDiseaseStep(player, gen)
		})
	}
}

func batch4cWearsInoculation(player *game.Player) bool {
	equipment := player.Equipment()
	if equipment == nil {
		return false
	}
	for _, item := range equipment.Items() {
		if item.IsValid() && (item.ID() == batch4cInoculationID ||
			player.ItemName(item.ID()) == "Inoculation bracelet") {
			return true
		}
	}
	return false
}

// batch4cDiseaseDrain drops one skill (not Hitpoints or
// Prayer, all equally likely) by amount; one already at
// 1 passes it to Hitpoints instead, so disease can kill.
// An inoculation bracelet stops the drain but does not
// cure. The drain's hitsplat has no Go seam (see header).
func (s *batch4cState) batch4cDiseaseDrain(player *game.Player, amount int) {
	if batch4cWearsInoculation(player) {
		return
	}
	skills := make([]int, 0, game.SkillCount-2)
	for skill := 0; skill < game.SkillCount; skill++ {
		if skill != game.SkillHitpoints && skill != game.SkillPrayer {
			skills = append(skills, skill)
		}
	}
	skill := skills[s.intn(len(skills))]
	manager := player.Skills()
	if manager == nil {
		return
	}
	level := manager.CurrentLevel(skill)
	if level <= 1 {
		player.GetCombat().HitQueue().AddPendingDamage([]*game.HitDamage{
			game.NewHitDamage(amount, game.HitMaskRed).
				SetSplatTypes(batch4cDiseaseSplat, batch4cDiseaseSplat),
		})
		return
	}
	manager.SetCurrentLevel(skill, max(1, level-amount), true)
}

func (s *batch4cState) batch4cDiseaseInflict(payload any) {
	player := batch4cPayloadPlayer(payload)
	amount, _ := batch4cPayloadInt(payload, "value", "Value")
	if player == nil || amount <= 0 || batch4cDiseaseValue(player) < 0 {
		return
	}
	was := batch4cDiseaseValue(player)
	s.batch4cSetDisease(player, amount)
	if was <= 0 {
		player.SendMessage(batch4cDiseasedLine)
	}
}

func (s *batch4cState) batch4cDiseaseCure(payload any) {
	player := batch4cPayloadPlayer(payload)
	if player == nil {
		return
	}
	value := batch4cDiseaseValue(player)
	amount := max(0, value)
	if given, ok := batch4cPayloadInt(payload, "amount", "Amount"); ok {
		amount = max(0, given)
	}
	immunity, _ := batch4cPayloadInt(payload, "immunity", "Immunity")
	immunity = max(0, immunity)
	left := 0
	if value > 0 {
		left = value - amount
	}
	switch e := payload.(type) {
	case *DiseaseCureEvent:
		e.Cured = left <= 0
	case map[string]any:
		e["cured"] = left <= 0
	}
	switch {
	case left > 0:
		s.batch4cSetDisease(player, left)
	case immunity > 0:
		// Immunity never shortens one already running.
		s.batch4cSetDisease(player, min(min(value, 0), -immunity))
	case value > 0:
		s.batch4cSetDisease(player, 0)
	}
}

func (s *batch4cState) batch4cDiseaseState(payload any) {
	player := batch4cPayloadPlayer(payload)
	if player == nil {
		return
	}
	switch e := payload.(type) {
	case *DiseaseStateEvent:
		e.Value = batch4cDiseaseValue(player)
	case map[string]any:
		e["value"] = batch4cDiseaseValue(player)
	}
}

// batch4cPoolRestored: the ornate rejuvenation pool
// cures disease (tier 4+, as Ferox Enclave's pool, -1).
func (s *batch4cState) batch4cPoolRestored(payload any) {
	player := batch4cPayloadPlayer(payload)
	tier, _ := batch4cPayloadInt(payload, "tier", "Tier")
	if player != nil && tier >= 4 {
		one := 1
		s.batch4cDiseaseCure(&DiseaseCureEvent{Player: player, Immunity: one})
	}
}

// DiseasePlugin is combat/Disease (members).
var DiseasePlugin = plugins.Plugin{
	Name:        "Disease",
	Description: "Disease: the disease varp, its skill drain every 18 seconds, its immunity, and the cures that end it.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.PersistAttribute(batch4cDiseaseAttr, 0)
		api.OnCustomEvent("disease:inflict", batch4c.batch4cDiseaseInflict)
		api.OnCustomEvent("disease:cure", batch4c.batch4cDiseaseCure)
		api.OnCustomEvent("disease:state", batch4c.batch4cDiseaseState)
		api.OnCustomEvent("rejuvenation-pool:restored", batch4c.batch4cPoolRestored)
		api.OnPlayerDeath(func(event *plugins.PlayerDeathEvent) {
			// Death and respawn cure disease, safe minigames
			// included; immunity is left as it was.
			if event != nil && event.Player != nil &&
				batch4cDiseaseValue(event.Player) > 0 {
				batch4c.batch4cSetDisease(event.Player, 0)
			}
		})
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			if event == nil || event.Player == nil {
				return
			}
			if value := batch4cDiseaseValue(event.Player); value != 0 {
				// Resend the varp and restart the clock.
				batch4c.batch4cSetDisease(event.Player, value)
			}
		})
		api.OnPlayerLogout(func(event *plugins.PlayerLogoutEvent) {
			if event != nil && event.Player != nil {
				batch4c.diseaseGen[event.Player]++
			}
		})
	},
}

// ---------------------------------------------------------------------------
// ElunedEnchant (npcs/ElunedEnchant.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cElunedName    = "Eluned"
	batch4cElunedVariant = "enchant-option"
	batch4cSeedID        = 6103  // CRYSTAL_TELEPORT_SEED
	batch4cCrystal3ID    = 6100  // TELEPORT_CRYSTAL_3_
	batch4cCrystal5ID    = 13102 // TELEPORT_CRYSTAL_5_
	batch4cNoSeedCond    = "If the player does not have a Crystal teleport seed:"
	batch4cHasSeedCond   = "If the player has a Crystal teleport seed:"
	batch4cChantedLine   = "Although you can't hear anything, your crystals have been chanted."
	batch4cTooFewCoins   = "I'm afraid you don't have enough money."
	batch4cChantText     = "   "
	batch4cChantTicks    = 4
	batch4cRechargesAttr = "teleport-crystal:recharges"
	batch4cFirstFee      = 750
	batch4cFeeStep       = 150
	batch4cMinFee        = 150
)

// Eluned's ids (NpcIdentifiers); the interaction hooks by
// name, these answer the dialogue legs when the
// definition name is absent.
var batch4cElunedIDs = map[int]bool{
	5304: true, 8766: true, 8767: true, 8829: true, 8830: true, 9145: true,
}

func batch4cIsEluned(npcID int, definitionName string) bool {
	return definitionName == batch4cElunedName || batch4cElunedIDs[npcID]
}

// batch4cFeeFor is the fee for the seed charged after
// charged earlier ones: 750 falling by 150 to 150.
func batch4cFeeFor(charged int) int {
	return max(batch4cMinFee, batch4cFirstFee-batch4cFeeStep*max(0, charged))
}

func batch4cCharged(player *game.Player) int {
	return max(0, batch4cAttrInt(player, batch4cRechargesAttr))
}

// batch4cTotalFee is the fee for seeds seeds, each at
// its own place in the count.
func batch4cTotalFee(player *game.Player, seeds int) int {
	total := 0
	for i := 0; i < seeds; i++ {
		total += batch4cFeeFor(batch4cCharged(player) + i)
	}
	return total
}

func batch4cSeedCount(player *game.Player) int {
	if player.Inventory() == nil {
		return 0
	}
	return player.Inventory().GetAmount(batch4cSeedID)
}

func (s *batch4cState) batch4cCrystalFor(player *game.Player) int {
	if s.batch4cDiaryComplete(player, "western", "hard") {
		return batch4cCrystal5ID
	}
	return batch4cCrystal3ID
}

func batch4cElunedCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil {
		return nil
	}
	name := ""
	if event.Definition != nil {
		name = event.Definition.Name()
	}
	if !batch4cIsEluned(event.NpcID, name) {
		return nil
	}
	switch event.Text {
	case batch4cNoSeedCond:
		return batch4cBoolPtr(batch4cSeedCount(event.Player) == 0)
	case batch4cHasSeedCond:
		return batch4cBoolPtr(batch4cSeedCount(event.Player) > 0)
	}
	return nil
}

func batch4cElunedCanPay(player *game.Player) bool {
	return player.Inventory() != nil &&
		player.Inventory().GetAmount(batch4cCoinsID) >=
			batch4cTotalFee(player, batch4cSeedCount(player))
}

// batch4cEnchantOne turns one seed into crystal, paying
// its own fee. False when there is no seed or too few
// coins.
func batch4cEnchantOne(player *game.Player, crystal int) bool {
	inv := player.Inventory()
	if inv == nil {
		return false
	}
	fee := batch4cFeeFor(batch4cCharged(player))
	if inv.GetAmount(batch4cCoinsID) < fee {
		return false
	}
	for slot := 0; slot < inv.Capacity(); slot++ {
		if inv.ItemAt(slot).ID() != batch4cSeedID {
			continue
		}
		inv.DeleteNumber(batch4cCoinsID, fee)
		inv.SetItem(slot, game.NewItem(crystal, 1))
		inv.RefreshItems()
		player.SetAttribute(batch4cRechargesAttr, batch4cCharged(player)+1)
		return true
	}
	return false
}

// batch4cElunedAction plays the "chanted" box: her chant
// line shows held, then one seed a tick is enchanted,
// then the box with the new crystal. Leaving the
// conversation stops the chant; seeds already done stay
// done.
func (s *batch4cState) batch4cElunedAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		event.Kind != "message" || event.Text != batch4cChantedLine ||
		!batch4cIsEluned(event.NPCID, event.DefinitionName) {
		return
	}
	event.Handled = true
	player := event.Player
	if batch4cSeedCount(player) == 0 || !batch4cElunedCanPay(player) {
		event.End = true
		return
	}
	crystal := s.batch4cCrystalFor(player)
	npcID := event.NPCID
	manager := player.GetDialogueManager()
	if manager == nil {
		event.End = true
		return
	}
	var chant *game.ActionDialogue
	var step func()
	step = func() {
		if manager.GetCurrent() != game.Dialogue(chant) {
			return
		}
		if batch4cEnchantOne(player, crystal) {
			s.batch4cSchedule(1, step)
			return
		}
		manager.Advance()
	}
	chant = game.NewActionDialogue(0, game.DialogueActionFunc(func() {
		line := game.NewNpcDialogue(0, npcID, batch4cChantText).
			WithSpeakerName(batch4cElunedName)
		if s.chantSeq >= 0 {
			line = line.WithExpression(game.DialogueExpression(s.chantSeq))
		}
		line.SendHeld(player)
		s.batch4cSchedule(batch4cChantTicks, step)
	})).WithSelfAdvancing(true)
	manager.StartDialogues(game.NewDialogueChainBuilder().
		Add(chant).
		Add(game.NewItemStatementDialogue(1, crystal, batch4cChantedLine)))
}

// batch4cElunedEnchant is the Enchant option: seeds but
// too few coins gets her no-money line and the transcript
// does not start (ours upstream: partial payment enchants
// nothing); otherwise the enchant-option variant plays.
func (s *batch4cState) batch4cElunedEnchant(event *plugins.NpcInteractionEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	player := event.Player
	if batch4cSeedCount(player) > 0 && !batch4cElunedCanPay(player) {
		line := game.NewNpcDialogue(0, event.NpcID, batch4cTooFewCoins).
			WithSpeakerName(batch4cElunedName)
		if s.sadSeq >= 0 {
			line = line.WithExpression(game.DialogueExpression(s.sadSeq))
		}
		if manager := player.GetDialogueManager(); manager != nil {
			manager.StartDialogues(game.NewDialogueChainBuilder().Add(line))
		}
		return true
	}
	request := &game.StartNamedRequest{
		Player:         player,
		NPC:            event.NPC,
		NPCID:          event.NpcID,
		HasNPCID:       true,
		DefinitionName: batch4cElunedName,
		DefinitionID:   event.NpcID,
		Variant:        batch4cElunedVariant,
		HasVariant:     true,
		Exact:          true,
	}
	s.emitEvent("npc-dialogue:start", request)
	return request.Handled
}

// ElunedEnchantPlugin is npcs/ElunedEnchant (members).
var ElunedEnchantPlugin = plugins.Plugin{
	Name:        "ElunedEnchant",
	Description: "Eluned's Enchant: recharges carried crystal teleport seeds into teleport crystals (3 charges, 5 after the hard Western Provinces Diary) for 750 coins falling to 150.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.PersistAttribute(batch4cRechargesAttr, 0)
		api.OnNpcInteraction(batch4cElunedName, map[string]plugins.NpcInteractionHandler{
			"Enchant": batch4c.batch4cElunedEnchant,
		})
		api.OnNpcDialogueCondition(batch4cElunedCondition)
		api.OnCustomEvent("npc-dialogue:action", batch4c.batch4cElunedAction)
	},
}

// ---------------------------------------------------------------------------
// BasiliskKnights (npcs/BasiliskKnights.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cBasiliskKnightID   = 9293 // basilisk_knight
	batch4cBasiliskSpeed      = 4
	batch4cBasiliskRange      = 10 // magicRange
	batch4cBasiliskMeleeAnim  = 8499
	batch4cBasiliskMagicAnim  = 8500
	batch4cBasiliskProjID     = 1735
	batch4cBasiliskProjStart  = 45
	batch4cBasiliskProjMinEnd = 60
	batch4cBasiliskProjBase   = 39
	batch4cBasiliskProjPer    = 6
	batch4cBasiliskProjAngle  = 2
	batch4cBasiliskProjProg   = 16
	batch4cBasiliskImpactID   = 1736
	batch4cBasiliskImpactH    = 104
	batch4cBasiliskLandSound  = 158
)

var (
	batch4cBasiliskMeleeSounds = [][2]int{{4199, 6}, {4198, 53}}
	batch4cBasiliskMagicSounds = [][2]int{{4210, 6}, {157, 12}}
)

func batch4cSizeOf(mobile *game.Mobile) int {
	if mobile == nil {
		return 1
	}
	if npc := mobile.AsNPC(); npc != nil && npc.Size() > 0 {
		return npc.Size()
	}
	return 1
}

// batch4cBesideEdge: the target touches the knight's
// footprint along an edge (not diagonally), on its floor.
func batch4cBesideEdge(npc, target *game.Mobile) bool {
	if npc == nil || target == nil {
		return false
	}
	a, b := npc.Location(), target.Location()
	if a.Z != b.Z {
		return false
	}
	aSize, bSize := batch4cSizeOf(npc), batch4cSizeOf(target)
	gapX := max(0, b.X-(a.X+aSize-1), a.X-(b.X+bSize-1))
	gapY := max(0, b.Y-(a.Y+aSize-1), a.Y-(b.Y+bSize-1))
	return (gapX == 1 && gapY == 0) || (gapX == 0 && gapY == 1)
}

// batch4cInMelee is melee range. Upstream also requires
// the shared edge open (a wall between them isn't melee);
// content has no Combatant seam for core's canReach, so
// adjacency stands in (see header).
func batch4cInMelee(npc, target *game.Mobile) bool {
	return batch4cBesideEdge(npc, target)
}

// batch4cCannotCloseIn reports whether the knight can't
// get any closer to its target, so it casts from where
// it stands: it can't move at all (a freeze), or its
// last step toward the target hit scenery. That holds
// while neither of them moves; once one does, the knight
// tries again.
func (s *batch4cState) batch4cCannotCloseIn(npc *game.NPC, target *game.Mobile) bool {
	if npc == nil || target == nil {
		return false
	}
	// Beside it there's no closer tile to step to; upstream
	// casts only across a wall, which adjacency can't see.
	if batch4cBesideEdge(&npc.Mobile, target) {
		return !batch4cInMelee(&npc.Mobile, target)
	}
	movement := npc.MovementQueue()
	if movement != nil && !movement.CanMove() {
		return true
	}
	at, to := npc.Location(), target.Location()
	if movement != nil && movement.WasRouteInvalidated() {
		s.basiliskWait[npc] = batch4cStuck{at.X, at.Y, target, to.X, to.Y}
		return true
	}
	if last, ok := s.basiliskWait[npc]; ok && last.target == target &&
		at.X == last.x && at.Y == last.y && to.X == last.tx && to.Y == last.ty {
		return true
	}
	delete(s.basiliskWait, npc)
	return false
}

func batch4cProjectileMobile(mobile *game.Mobile) game.ProjectileMobile {
	if mobile == nil {
		return nil
	}
	if npc := mobile.AsNPC(); npc != nil {
		return npc
	}
	if player := mobile.AsPlayer(); player != nil {
		return player
	}
	return nil
}

// batch4cLandingCycle is when the cast lands, in client
// cycles: end 60 up to 3 tiles from the knight's centre
// tile, then 6 more a tile.
func batch4cLandingCycle(npc, target *game.Mobile) int {
	from := npc.Location()
	if source := batch4cProjectileMobile(npc); source != nil {
		from = game.CentreOf(source)
	}
	to := target.Location()
	tiles := max(batch4cAbs(from.X-to.X), batch4cAbs(from.Y-to.Y))
	return max(batch4cBasiliskProjMinEnd, batch4cBasiliskProjBase+tiles*batch4cBasiliskProjPer)
}

func batch4cAbs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// batch4cBasiliskSpeedAgainst: out of melee range, the
// player's own attack speed, no faster than 4 ticks; 4
// beside them.
func (s *batch4cState) batch4cBasiliskSpeedAgainst(npc, target *game.Mobile) int {
	if target == nil || batch4cInMelee(npc, target) || target.AsPlayer() == nil {
		return batch4cBasiliskSpeed
	}
	// The player's swing interval after the attack-speed
	// hooks, as combat swings it.
	method := game.GetMethod(target)
	own := method.AttackSpeed(target)
	if game.Hooks.OnAttackSpeed != nil {
		event := &game.AttackSpeedEvent{
			Attacker: target, Target: npc, CombatType: method.Type(), Speed: own,
		}
		game.Hooks.OnAttackSpeed(event)
		own = event.Speed
	}
	return max(batch4cBasiliskSpeed, own)
}

func batch4cSendSounds(target *game.Mobile, sounds [][2]int) {
	if target == nil || target.AsPlayer() == nil {
		return
	}
	for _, sound := range sounds {
		game.SendSound(target, game.NewSound(sound[0], 1, sound[1], 0))
	}
}

// batch4cBasiliskMethod is one attack's method, made per
// attack so the style lives only for that attack.
type batch4cBasiliskMethod struct {
	game.BaseCombatMethod
	state   *batch4cState
	npc     *game.NPC
	style   *game.CombatType
	landing int
}

// Type: until an attack starts, melee's, so the knight
// walks up to the player's side (not a diagonal);
// magic's from wherever it can't step closer.
func (m *batch4cBasiliskMethod) Type() game.CombatType {
	if m.style != nil {
		return *m.style
	}
	if m.npc != nil {
		target := m.npc.GetCombat().Target()
		if !m.state.batch4cCannotCloseIn(m.npc, target) {
			return game.CombatTypeMelee
		}
	}
	return game.CombatTypeMagic
}

func (m *batch4cBasiliskMethod) AttackDistance(*game.Mobile) int {
	if m.Type() == game.CombatTypeMagic {
		return batch4cBasiliskRange
	}
	return 1
}

func (m *batch4cBasiliskMethod) AttackSpeed(attacker *game.Mobile) int {
	return m.state.batch4cBasiliskSpeedAgainst(attacker, attacker.GetCombat().Target())
}

func (m *batch4cBasiliskMethod) Start(attacker, target *game.Mobile) {
	// Beside the player either style; the split is ours
	// upstream. Out of range (only where it can't step
	// closer) only magic.
	melee := batch4cInMelee(attacker, target) && m.state.float() < 0.5
	style := game.CombatTypeMagic
	if melee {
		style = game.CombatTypeMelee
	}
	m.style = &style
	if melee {
		attacker.PerformAnimation(batch4cBasiliskMeleeAnim, 0)
		batch4cSendSounds(target, batch4cBasiliskMeleeSounds)
		return
	}
	m.landing = batch4cLandingCycle(attacker, target)
	attacker.PerformAnimation(batch4cBasiliskMagicAnim, 0)
	source := batch4cProjectileMobile(attacker)
	victim := batch4cProjectileMobile(target)
	if source != nil && victim != nil {
		game.NewProjectile(game.CentreOf(source), target.Location(), victim,
			batch4cBasiliskProjID, batch4cBasiliskProjStart, m.landing,
			20.0/4, 26.0/4, source.Area()).
			WithSource(source).WithAngle(batch4cBasiliskProjAngle).
			WithProgress(batch4cBasiliskProjProg).SendProjectile()
	}
	// Sent with the cast, timed to the landing, hit or miss.
	target.PerformGraphic(batch4cBasiliskImpactID, batch4cBasiliskImpactH, m.landing)
	batch4cSendSounds(target,
		append(append([][2]int{}, batch4cBasiliskMagicSounds...),
			[2]int{batch4cBasiliskLandSound, m.landing}))
}

func (m *batch4cBasiliskMethod) Hits(attacker, target *game.Mobile) []*game.PendingHit {
	delay := 1 // melee hitDelay
	if m.Type() != game.CombatTypeMelee {
		landing := m.landing
		if landing == 0 {
			landing = batch4cLandingCycle(attacker, target)
		}
		delay = game.TicksToLand(landing)
	}
	return []*game.PendingHit{game.NewPendingHit(attacker, target, m, delay)}
}

// BasiliskKnightsPlugin is npcs/BasiliskKnights (members).
var BasiliskKnightsPlugin = plugins.Plugin{
	Name:        "BasiliskKnights",
	Description: "Basilisk Knight combat: walks into melee range, then melee or magic beside the player; magic from where it can't step closer, at the player's attack speed (4 ticks at the fastest), with the captured cast.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.RegisterNpcCombatMethodProvider([]int{batch4cBasiliskKnightID},
			func(npc *game.NPC) any {
				return &batch4cBasiliskMethod{state: batch4c, npc: npc}
			}, false)
	},
}

// ---------------------------------------------------------------------------
// CivilianCats (npcs/CivilianCats.plugin.js, members)
// ---------------------------------------------------------------------------

const (
	batch4cCivilianVariant = "using-a-cat-on-the-civilian"
	batch4cReceiptStep     = "gRYTQp"
	batch4cReceiveStep     = "s3pDQD"
	batch4cPriceToken      = "[100/200]"
	batch4cCatBasePrice    = 100
	batch4cCatDiaryPrice   = 200
	batch4cPendingCatAttr  = "civilian-cats:pending"
	batch4cReceiptAttr     = "civilian-cats:receipt"
	batch4cWitchCatID      = 1491  // WITCHS_CAT
	batch4cWitchCat2ID     = 17163 // WITCHS_CAT_2
)

var batch4cCivilianIDs = map[int]bool{3505: true, 3506: true, 3507: true}

// Talk-to condition steps (the generated civilian
// variants 1-3, by anchor id).
var (
	batch4cNoCatSteps    = map[string]bool{"ADBD2l": true, "qiI7U-": true, "Uupep7": true}
	batch4cHasCatSteps   = map[string]bool{"D84Vce": true, "afUrcQ": true, "ZMFVmW": true}
	batch4cWitchCatSteps = map[string]bool{"Fqq4ma": true, "p8ihOR": true, "_mI9ZL": true}
)

// Only cats of the adult-or-later families sell; these
// enum names are the pet table's.
var batch4cSellableEnum = regexp.MustCompile(
	`^(PET_CAT|OVERGROWN_CAT|OVERGROWN_HELLCAT|HELLCAT|WILY_CAT|WILY_HELLCAT|LAZY_CAT|LAZY_HELLCAT)`)

// The pet table's sellable cat item ids, transcribed for
// when pets:definitions goes unanswered (no Go Pets
// plugin yet): adult 1561-1566, overgrown 1567-1572,
// hellcat 7582, overgrown hellcat 7581, wily 6555-6560,
// lazy 6549-6554, wily hellcat 7585, lazy hell cat 7584.
var batch4cSellableCatFallback = []int{
	1561, 1562, 1563, 1564, 1565, 1566,
	1567, 1568, 1569, 1570, 1571, 1572,
	7582, 7581,
	6556, 6555, 6557, 6558, 6559, 6560,
	6550, 6549, 6551, 6552, 6553, 6554,
	7585, 7584,
}

// PetDefinition is one row of the "pets:definitions"
// query answer ({enumName, itemId} upstream).
type PetDefinition struct {
	EnumName string
	ItemID   int
}

// PetsDefinitionsRequest is the "pets:definitions" query
// ({pets: []} upstream): the Pets plugin fills Pets.
type PetsDefinitionsRequest struct {
	Pets []PetDefinition
}

func batch4cIsCivilian(npcID int) bool { return batch4cCivilianIDs[npcID] }

func (s *batch4cState) batch4cSellableCatIDs() []int {
	request := &PetsDefinitionsRequest{}
	s.emitEvent("pets:definitions", request)
	if len(request.Pets) == 0 {
		return batch4cSellableCatFallback
	}
	ids := []int{}
	for _, pet := range request.Pets {
		if batch4cSellableEnum.MatchString(pet.EnumName) {
			ids = append(ids, pet.ItemID)
		}
	}
	return ids
}

func (s *batch4cState) batch4cCatPrice(player *game.Player) int {
	if s.batch4cDiaryComplete(player, "ardougne", "easy") {
		return batch4cCatDiaryPrice
	}
	return batch4cCatBasePrice
}

func (s *batch4cState) batch4cHeldSellableCat(player *game.Player) int {
	if player.Inventory() == nil {
		return 0
	}
	for _, id := range s.batch4cSellableCatIDs() {
		if player.Inventory().GetAmount(id) > 0 {
			return id
		}
	}
	return 0
}

func batch4cHeldWitchCat(player *game.Player) bool {
	return player.Inventory() != nil &&
		(player.Inventory().GetAmount(batch4cWitchCatID) > 0 ||
			player.Inventory().GetAmount(batch4cWitchCat2ID) > 0)
}

// batch4cSaleCat is the cat this sale is for: the item
// route's cat if it is still held, else a held sellable
// cat. 0 = none.
func (s *batch4cState) batch4cSaleCat(player *game.Player) int {
	pending := batch4cAttrInt(player, batch4cPendingCatAttr)
	if pending > 0 && player.Inventory() != nil &&
		player.Inventory().GetAmount(pending) > 0 {
		return pending
	}
	return s.batch4cHeldSellableCat(player)
}

// batch4cSellCat is the sale itself, at the receive
// step. The cat leaves first, so a full bag frees the
// slot the runes need; if the runes still do not fit,
// the cat goes back and nothing else changes.
func (s *batch4cState) batch4cSellCat(player *game.Player) bool {
	catID := s.batch4cSaleCat(player)
	receipt, _ := player.GetAttribute(batch4cReceiptAttr).(string)
	player.SetAttribute(batch4cPendingCatAttr, nil)
	player.SetAttribute(batch4cReceiptAttr, nil)
	if catID == 0 || player.Inventory() == nil {
		return false
	}
	inv := player.Inventory()
	price := s.batch4cCatPrice(player)
	inv.DeleteNumber(catID, 1)
	if inv.GetAddableAmount(game.NewItem(batch4cDeathRuneID, price)) < price {
		inv.Adds(catID, 1)
		return false
	}
	inv.Adds(batch4cDeathRuneID, price)
	if receipt != "" {
		player.SendMessage(receipt)
	}
	return true
}

// batch4cItemOnCivilian is the item route: the cat is
// used on a civilian. Nothing is sold here; the variant
// starts, and its receive step sells.
func (s *batch4cState) batch4cItemOnCivilian(event *plugins.PluginItemOnNpcEvent) {
	if event == nil || event.Player == nil || event.Target == nil ||
		!batch4cIsCivilian(event.NpcID) {
		return
	}
	player := event.Player
	sellable := false
	for _, id := range s.batch4cSellableCatIDs() {
		if id == event.ItemID {
			sellable = true
			break
		}
	}
	if !sellable || player.Inventory() == nil ||
		player.Inventory().GetAmount(event.ItemID) < 1 {
		return
	}
	player.SetAttribute(batch4cPendingCatAttr, event.ItemID)
	request := &game.StartNamedRequest{
		Player:         player,
		NPC:            event.Target,
		NPCID:          event.NpcID,
		HasNPCID:       true,
		DefinitionName: event.DefinitionName,
		DefinitionID:   event.NpcID,
		Variant:        batch4cCivilianVariant,
		HasVariant:     true,
		Exact:          true,
	}
	s.emitEvent("npc-dialogue:start", request)
	event.Handled = request.Handled
	if !event.Handled {
		player.SetAttribute(batch4cPendingCatAttr, nil)
	}
}

func batch4cOnCivilianPage(pages []game.TranscriptPageRef) bool {
	for _, page := range pages {
		if page.Page == "Civilian" {
			return true
		}
	}
	return false
}

// batch4cCivilianAction answers the receipt message, the
// Talk-to unavailable marker, and the receive step.
func (s *batch4cState) batch4cCivilianAction(payload any) {
	event, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || event == nil || event.Player == nil ||
		!batch4cIsCivilian(event.NPCID) {
		return
	}
	player := event.Player
	switch {
	case event.Kind == "message" && event.StepID == batch4cReceiptStep:
		// The receipt is held with the real price and sent
		// by the sale only once the runes are paid, so a
		// refused sale gives no "You hand over the cat" line.
		event.Handled = true
		player.SetAttribute(batch4cReceiptAttr, nil)
		if s.batch4cSaleCat(player) == 0 {
			return
		}
		text := event.Text
		if text == "" {
			text = event.Step.Text
		}
		player.SetAttribute(batch4cReceiptAttr,
			strings.Replace(text, batch4cPriceToken,
				batch4cItoa(s.batch4cCatPrice(player)), 1))
	case event.Step.Type == "unavailable" && batch4cOnCivilianPage(event.Pages):
		// Variant 1 ends at an unavailable marker before the
		// offer; continued, the runtime plays the offer, the
		// deal and the closing line. The sale itself stays
		// the use-on route; Talk-to only offers it.
		event.Handled = true
	case event.StepID == batch4cReceiveStep:
		event.Handled = s.batch4cSellCat(player)
	}
}

func batch4cItoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

// batch4cCivilianCondition answers the Talk-to cat
// conditions by step id.
func (s *batch4cState) batch4cCivilianCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil || event.Player == nil || !event.HasStepID ||
		!batch4cIsCivilian(event.NpcID) {
		return nil
	}
	switch {
	case batch4cHasCatSteps[event.StepID]:
		return batch4cBoolPtr(s.batch4cHeldSellableCat(event.Player) != 0)
	case batch4cWitchCatSteps[event.StepID]:
		return batch4cBoolPtr(batch4cHeldWitchCat(event.Player))
	case batch4cNoCatSteps[event.StepID]:
		return batch4cBoolPtr(s.batch4cHeldSellableCat(event.Player) == 0 &&
			!batch4cHeldWitchCat(event.Player))
	}
	return nil
}

// batch4cCivilianOfferLine fills the Talk-to offer's
// "[100/200]" with the real price, on the Civilian page
// only.
func (s *batch4cState) batch4cCivilianOfferLine(payload any) {
	event, ok := payload.(*game.NpcDialogueLineEvent)
	if !ok || event == nil || event.Player == nil ||
		!batch4cIsCivilian(event.NPCID) || !batch4cOnCivilianPage(event.Pages) {
		return
	}
	if !strings.Contains(event.Text, batch4cPriceToken) ||
		!strings.Contains(event.Text, "Death Runes for the cat") {
		return
	}
	event.Text = strings.Replace(event.Text, batch4cPriceToken,
		batch4cItoa(s.batch4cCatPrice(event.Player)), 1)
}

// CivilianCatsPlugin is npcs/CivilianCats (members).
var CivilianCatsPlugin = plugins.Plugin{
	Name:        "CivilianCats",
	Description: "West Ardougne civilians buy adult, overgrown, wily, lazy and hell cats for 100 Death runes (200 after the Ardougne easy diary) when the cat is used on them; Talk-to offers the price.",
	Members:     true,
	Register: func(api *plugins.Api) {
		batch4c.attach(api)
		api.OnItemOnNpc(batch4c.batch4cItemOnCivilian, nil)
		api.OnNpcDialogueCondition(batch4c.batch4cCivilianCondition)
		api.OnCustomEvent("npc-dialogue:action", batch4c.batch4cCivilianAction)
		api.OnCustomEvent("npc-dialogue:line", batch4c.batch4cCivilianOfferLine)
	},
}

func init() {
	plugins.Register(NpcContactPlugin)
	plugins.Register(KillLogPlugin)
	plugins.Register(WizardJalarastPlugin)
	plugins.Register(DiseasePlugin)
	plugins.Register(ElunedEnchantPlugin)
	plugins.Register(BasiliskKnightsPlugin)
	plugins.Register(CivilianCatsPlugin)
}
