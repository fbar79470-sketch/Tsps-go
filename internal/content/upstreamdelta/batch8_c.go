// Phase 147 upstream delta batch 8 (worker C): the
// DeadmanMode entry only, transcribed from tsps-main
// server/plugins/modes/DeadmanMode.plugin.js +
// modes/deadman/{WorldType,Preparation}.DeadmanMode.js
// (178 LOC, members). Upstream is explicit that this is
// opt-in preparation, not a playable Deadman world:
// with "DeadmanMode:enabled" off (the default) only the
// world-type dialogue condition answers; with it on, an
// isolated "deadman" character profile is claimed, all
// XP and player combat are locked, stat-setting and
// presets are refused, and the 12-hour PvP-protection
// clock is prepared through the Doomsayer transcript.
// No XP curve, progression or PvP rules are selected
// upstream and none are invented here. No verbatim
// imports or data dumps: the deadman_mode varbit
// resolves by cache gameval, the protection transcript
// is the runtime dialogue catalogue's.
//
// Seam census (HEAD 524f448): no Go deadman handling
// existed (grep deadman finds only unrelated item/
// varbit names). Seams that exist and are used:
// GetPluginConfig + the Plugin.Config declaration,
// OnNpcDialogueCondition / OnNpcDialogueVariant,
// OnCanGainExperience, OnCanAttack, OnCustomEvent /
// EmitCustomEvent (account:play-time is answered by
// SideJournalDefaults; npc-dialogue:choice and
// npc-dialogue:start are the transcript playback's),
// PersistAttribute, OnPlayerLogin, OnNpcInteraction,
// game.SendVarbit, and Player.Profile (the
// player.getProfile() read, "deadman" for a
// participant). Seams that do NOT exist:
//   - api.setWorldProfile: hooks.go lists it
//     adapter-owned with no plugin surface, and
//     internal/persist knows only main/league/hardcore
//     profiles, so nothing claims the isolated
//     "deadman" character and no login can arrive with
//     Profile "deadman" yet. The locks are installed
//     before the claim upstream precisely so an invalid
//     mixed-profile deployment fails closed, and that
//     order is kept: enabling the config today locks
//     XP/PvP/stat-setting/presets for everyone and the
//     login hook panics (recovered and logged by the
//     hub, as upstream's throw) until the profile
//     wiring below lands. Do not enable it before then.
//   - The skills:can-set-level emitter (SkillManager.
//     setLevel upstream) and the presets:can-use
//     emitter (PvpMode presets, unported): Go SetLevel
//     emits nothing and there are no presets, so those
//     two locks answer only once an emitter exists.
//     They accept the upstream {player, allow, message}
//     request as a map, as DeadmanLockRequest, or as
//     any struct pointer with Allow/Message fields
//     (the misc_c recoil-target precedent).
//
// Wiring the coordinator must add:
//   - SetDefinitionsBatch8C(defs) before hub load
//     (pluginwiring beside the batch 7 setters):
//     resolves the deadman_mode varbit gameval. Only
//     consulted when the config is enabled; enabled
//     with the varbit unresolved panics out of Register
//     after the locks are installed, as upstream throws
//     ("Missing deadman_mode cache identity"), so the
//     plugin fails to load but XP/PvP stay locked.
//   - The world-profile claim, before anyone enables
//     "DeadmanMode:enabled": a "deadman" profile in
//     internal/persist (ProfileDeadman in Profiles /
//     Valid / OtherProfiles) plus the adapter seam that
//     logs every account into that isolated character
//     when the config is on (upstream setWorldProfile),
//     so Player.Profile reads "deadman", the fresh
//     profile's play-time clock starts at its first
//     login, and no main progress is copied. Until
//     then the entry is preparation only, exactly as
//     upstream labels it.
//   - Optionally, when they land: the
//     skills:can-set-level emit in SkillManager.SetLevel
//     and the presets:can-use emit in the presets
//     entry, in either payload form above; and a
//     deadman:protection querier (nothing asks yet
//     upstream either — the query is answered for
//     participants in map, DeadmanProtectionRequest or
//     struct form).
//
// Named gaps, fail-closed or degraded:
//   - No setWorldProfile (above): the participant
//     checks, protection clock and Doomsayer removal
//     are inert in play until the profile wiring lands;
//     the world-type condition and (when enabled) the
//     locks are live regardless.
//   - Login and the online-time query panic on a
//     missing profile / unanswered account:play-time,
//     transcribing upstream's throws; the hub recovers
//     and logs each, so a misconfigured world is loud,
//     never silently ordinary-rate.
//   - Protection remaining is float milliseconds, as
//     upstream's Number arithmetic; the persisted
//     attribute default is the full 12 hours, so a
//     save without the key starts protected.
package upstreamdelta

import (
	"errors"
	"math"
	"reflect"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- shared state (worker C batch 8; batch8c-prefixed) ---

const (
	batch8cProfile            = "deadman"
	batch8cProtectionEndAttr  = "deadman:protection-end-online"
	batch8cProtectionMS       = 12 * 60 * 60 * 1000
	batch8cFiveMinutesMS      = 5 * 60 * 1000
	batch8cOneMinuteMS        = 60 * 1000
	batch8cPage               = "Doomsayer"
	batch8cVariant            = "deadman-mode-worlds"
	batch8cRemoveOption       = "I'd like to remove my PvP protection."
	batch8cNowOption          = "Yes, remove my PvP protection right now."
	batch8cMinuteOption       = "Yes, arrange for my PvP protection to end in 1 minute."
	batch8cConfigKey          = "DeadmanMode:enabled"
	batch8cLoginMessage       = "Deadman source preparation is unfinished. Experience and player combat are disabled."
	batch8cStatMessage        = "Deadman preparation is unfinished. Skill levels cannot be set."
	batch8cPresetMessage      = "Deadman preparation is unfinished. Presets cannot be loaded."
	batch8cShortenMessage     = "Your protection can no longer be shortened here."
	batch8cNoProfileMessage   = "Deadman preparation did not obtain its isolated character profile"
	batch8cNoClockMessage     = "Deadman preparation requires the canonical online-time query"
	batch8cNoVarbitMessage    = "Missing deadman_mode cache identity"
	batch8cDeadmanCondition   = "if the player is on a deadman mode world"
	batch8cNotDeadmanCond     = "if the player is not on a deadman mode world"
	batch8cNoProtectionText   = "No protection left:"
	batch8cLessProtectionText = "Have less than 5 minutes of protection left:"
	batch8cMoreProtectionText = "Have more than 5 minutes of protection left:"
)

type batch8cState struct {
	api  *plugins.Api
	emit func(name string, payload any)
	defs *cache.CacheDefinitions

	// deadmanWorld is the WorldType answer, read from
	// the config at register on every world.
	deadmanWorld bool
	// modeVarbit is the deadman_mode varbit; -1 until
	// SetDefinitionsBatch8C resolves it.
	modeVarbit int
}

func newBatch8cState() *batch8cState {
	return &batch8cState{modeVarbit: -1}
}

var batch8c = newBatch8cState()

func (s *batch8cState) attach(api *plugins.Api) {
	s.api = api
	s.emit = api.EmitCustomEvent
}

func (s *batch8cState) emitEvent(name string, payload any) {
	if s.emit != nil {
		s.emit(name, payload)
	}
}

// SetDefinitionsBatch8C installs the cache definitions
// the deadman_mode varbit resolves through (upstream
// api.core.CacheDefinitions.getVarbitId). The
// coordinator wiring must call it before hub load; the
// id is only required when the config is enabled.
func SetDefinitionsBatch8C(defs *cache.CacheDefinitions) {
	batch8c.defs = defs
	batch8c.modeVarbit = -1
	if defs == nil {
		return
	}
	if id, ok, err := defs.GetVarbitId("deadman_mode"); err == nil && ok {
		batch8c.modeVarbit = id
	}
}

func init() {
	plugins.Register(DeadmanModePlugin)
}

// DeadmanModePlugin is the DeadmanMode entry (members,
// opt-in preparation; see the file header).
var DeadmanModePlugin = plugins.Plugin{
	Name:        "DeadmanMode",
	Description: "Unfinished permanent Deadman character entry and protection preparation. XP and PvP are disabled.",
	Members:     true,
	Config: map[string]plugins.ConfigDeclaration{
		batch8cConfigKey: {
			Type:       "boolean",
			Label:      "Deadman source preparation",
			Default:    false,
			HasDefault: true,
			Help:       "Unfinished isolated character preparation. Blocks all XP and PvP; not a playable Deadman world. Restart to change.",
		},
	},
	Register: func(api *plugins.Api) {
		batch8c.attach(api)
		batch8c.batch8cRegisterWorldType(api)
		batch8c.batch8cRegisterPreparation(api)
	},
}

func (s *batch8cState) batch8cEnabled(api *plugins.Api) bool {
	return api.GetPluginConfig(batch8cConfigKey, false) == true
}

// --- WorldType ---------------------------------------------
//
// Transcripts guard Deadman-only lines with the world
// type ("If the player is on a Deadman Mode world:",
// Brugsen Bursen's respawn talk): answered on every
// world, from this world's setting.

func (s *batch8cState) batch8cRegisterWorldType(api *plugins.Api) {
	s.deadmanWorld = s.batch8cEnabled(api)
	api.OnNpcDialogueCondition(s.batch8cWorldTypeCondition)
}

func (s *batch8cState) batch8cWorldTypeCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil {
		return nil
	}
	// String(text ?? "").trim().replace(/:$/, "")
	// .toLowerCase(): one trailing colon, no re-trim.
	value := strings.TrimSpace(event.Text)
	value = strings.TrimSuffix(value, ":")
	value = strings.ToLower(value)
	switch value {
	case batch8cDeadmanCondition:
		return plugins.BoolPtr(s.deadmanWorld)
	case batch8cNotDeadmanCond:
		return plugins.BoolPtr(!s.deadmanWorld)
	}
	return nil
}

// --- Preparation -------------------------------------------
//
// No XP curve is selected here. These are preparation
// locks, not post-protection retail rules.

func (s *batch8cState) batch8cRegisterPreparation(api *plugins.Api) {
	if !s.batch8cEnabled(api) {
		return
	}
	// Install the preparation locks before claiming a
	// profile; invalid combinations cannot gain
	// ordinary XP. (The claim itself has no Go seam
	// yet; see the file header.)
	api.OnCanGainExperience(s.batch8cBlockExperience)
	api.OnCanAttack(s.batch8cBlockPlayerCombat)
	api.OnCustomEvent("skills:can-set-level", s.batch8cBlockStatSetting)
	api.OnCustomEvent("presets:can-use", s.batch8cBlockPresets)
	if s.modeVarbit < 0 {
		panic(errors.New(batch8cNoVarbitMessage))
	}
	api.PersistAttribute(batch8cProtectionEndAttr, batch8cProtectionMS)
	api.OnPlayerLogin(s.batch8cLogin)
	api.OnCustomEvent("deadman:protection", s.batch8cQueryProtection)
	api.OnNpcDialogueVariant(s.batch8cSelectVariant)
	api.OnNpcDialogueCondition(s.batch8cProtectionCondition)
	api.OnCustomEvent("npc-dialogue:choice", s.batch8cChoice)
	api.OnNpcInteraction(batch8cPage, map[string]plugins.NpcInteractionHandler{
		"Remove-protection": s.batch8cRemoveProtection,
	})
}

func batch8cParticipant(player *game.Player) bool {
	return player != nil && player.Profile == batch8cProfile
}

// batch8cNumber reads a JS Number out of an attribute
// or payload value; ok is Number.isFinite.
func batch8cNumber(value any) (float64, bool) {
	var number float64
	switch v := value.(type) {
	case float64:
		number = v
	case float32:
		number = float64(v)
	case int:
		number = float64(v)
	case int64:
		number = float64(v)
	case int32:
		number = float64(v)
	case uint64:
		number = float64(v)
	default:
		return 0, false
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}

// batch8cOnlineTime is the canonical online-time query:
// account:play-time must answer finite, non-negative
// milliseconds, or upstream throws.
func (s *batch8cState) batch8cOnlineTime(player *game.Player) float64 {
	request := map[string]any{"player": player}
	s.emitEvent("account:play-time", request)
	milliseconds, ok := batch8cNumber(request["milliseconds"])
	if !ok || milliseconds < 0 {
		panic(errors.New(batch8cNoClockMessage))
	}
	return milliseconds
}

func batch8cProtectionEnd(player *game.Player) float64 {
	if value, ok := batch8cNumber(player.GetAttribute(batch8cProtectionEndAttr)); ok && value >= 0 {
		return value
	}
	return batch8cProtectionMS
}

func (s *batch8cState) batch8cRemaining(player *game.Player) float64 {
	return math.Max(0, batch8cProtectionEnd(player)-s.batch8cOnlineTime(player))
}

func (s *batch8cState) batch8cLogin(event *plugins.PlayerLoginEvent) {
	if event == nil {
		return
	}
	player := event.Player
	if !batch8cParticipant(player) {
		panic(errors.New(batch8cNoProfileMessage))
	}
	// The canonical fresh profile's online clock starts
	// at its first login. No main progress is copied.
	s.batch8cOnlineTime(player)
	game.SendVarbit(player, s.modeVarbit, 1)
	player.SendMessage(batch8cLoginMessage)
}

// batch8cBlockExperience also fails closed on an
// invalid mixed-profile deployment: no ordinary-rate
// fallback.
func (s *batch8cState) batch8cBlockExperience(event *plugins.CanGainExperienceEvent) {
	if event != nil {
		event.Allow = plugins.BoolPtr(false)
	}
}

func (s *batch8cState) batch8cBlockPlayerCombat(event *plugins.CanAttackEvent) {
	if event != nil && event.Attacker != nil && event.Target != nil &&
		event.Attacker.IsPlayer() && event.Target.IsPlayer() {
		event.Allow = plugins.BoolPtr(false)
	}
}

// DeadmanLockRequest is the {player, allow, message}
// request the skills:can-set-level and presets:can-use
// emitters pass; the preparation locks answer it (and
// the map / struct forms) with allow false.
type DeadmanLockRequest struct {
	Player  *game.Player
	Allow   bool
	Message string
}

func batch8cRefuse(payload any, message string) {
	switch p := payload.(type) {
	case *DeadmanLockRequest:
		if p != nil {
			p.Allow = false
			p.Message = message
		}
		return
	case map[string]any:
		p["allow"] = false
		p["message"] = message
		return
	}
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() ||
		value.Elem().Kind() != reflect.Struct {
		return
	}
	elem := value.Elem()
	if allow := elem.FieldByName("Allow"); allow.IsValid() && allow.CanSet() {
		switch allow.Kind() {
		case reflect.Bool:
			allow.SetBool(false)
		case reflect.Pointer:
			if allow.Type().Elem().Kind() == reflect.Bool {
				allow.Set(reflect.ValueOf(plugins.BoolPtr(false)))
			}
		}
	}
	if field := elem.FieldByName("Message"); field.IsValid() && field.CanSet() {
		switch field.Kind() {
		case reflect.String:
			field.SetString(message)
		case reflect.Pointer:
			if field.Type().Elem().Kind() == reflect.String {
				field.Set(reflect.ValueOf(&message))
			}
		}
	}
}

func (s *batch8cState) batch8cBlockStatSetting(payload any) {
	batch8cRefuse(payload, batch8cStatMessage)
}

func (s *batch8cState) batch8cBlockPresets(payload any) {
	batch8cRefuse(payload, batch8cPresetMessage)
}

// DeadmanProtectionRequest is the "deadman:protection"
// query: RemainingMilliseconds is answered for a
// participant, left untouched otherwise.
type DeadmanProtectionRequest struct {
	Player                *game.Player
	RemainingMilliseconds float64
}

func (s *batch8cState) batch8cQueryProtection(payload any) {
	switch p := payload.(type) {
	case *DeadmanProtectionRequest:
		if p != nil && batch8cParticipant(p.Player) {
			p.RemainingMilliseconds = s.batch8cRemaining(p.Player)
		}
		return
	case map[string]any:
		player, _ := p["player"].(*game.Player)
		if batch8cParticipant(player) {
			p["remainingMilliseconds"] = s.batch8cRemaining(player)
		}
		return
	}
	value := reflect.ValueOf(payload)
	if value.Kind() != reflect.Pointer || value.IsNil() ||
		value.Elem().Kind() != reflect.Struct {
		return
	}
	elem := value.Elem()
	playerField := elem.FieldByName("Player")
	remainingField := elem.FieldByName("RemainingMilliseconds")
	if !playerField.IsValid() || !remainingField.IsValid() || !remainingField.CanSet() {
		return
	}
	player, _ := playerField.Interface().(*game.Player)
	if !batch8cParticipant(player) {
		return
	}
	remaining := s.batch8cRemaining(player)
	switch remainingField.Kind() {
	case reflect.Float64, reflect.Float32:
		remainingField.SetFloat(remaining)
	case reflect.Int, reflect.Int64, reflect.Int32:
		remainingField.SetInt(int64(remaining))
	}
}

// batch8cDoomsayer is the shared Doomsayer gate: a
// participant talking to the Doomsayer definition or
// on a Doomsayer transcript page.
func batch8cDoomsayer(player *game.Player, definitionName string, pages []string) bool {
	if !batch8cParticipant(player) {
		return false
	}
	if definitionName == batch8cPage {
		return true
	}
	for _, page := range pages {
		if page == batch8cPage {
			return true
		}
	}
	return false
}

func batch8cContextPages(pages []plugins.NpcDialoguePage) []string {
	out := make([]string, len(pages))
	for i, page := range pages {
		out[i] = page.Page
	}
	return out
}

func batch8cChoicePages(pages []game.TranscriptPageRef) []string {
	out := make([]string, len(pages))
	for i, page := range pages {
		out[i] = page.Page
	}
	return out
}

func (s *batch8cState) batch8cSelectVariant(event *plugins.NpcDialogueContext) *plugins.NpcDialogueVariantChoice {
	if event == nil {
		return nil
	}
	definitionName := ""
	if event.Definition != nil {
		definitionName = event.Definition.Name()
	}
	if !batch8cDoomsayer(event.Player, definitionName, batch8cContextPages(event.Pages)) {
		return nil
	}
	return plugins.DialogueVariantOnPage(batch8cPage, batch8cVariant)
}

func (s *batch8cState) batch8cProtectionCondition(event *plugins.NpcDialogueConditionEvent) *bool {
	if event == nil {
		return nil
	}
	definitionName := ""
	if event.Definition != nil {
		definitionName = event.Definition.Name()
	}
	if !batch8cDoomsayer(event.Player, definitionName, batch8cContextPages(event.Pages)) {
		return nil
	}
	left := s.batch8cRemaining(event.Player)
	switch event.Text {
	case batch8cNoProtectionText:
		return plugins.BoolPtr(left == 0)
	case batch8cLessProtectionText:
		return plugins.BoolPtr(left > 0 && left < batch8cFiveMinutesMS)
	case batch8cMoreProtectionText:
		return plugins.BoolPtr(left > batch8cFiveMinutesMS)
	}
	// At exactly five minutes neither ungrounded
	// boundary branch is invented: both texts above
	// answer false there, and any other text falls
	// through.
	return nil
}

func (s *batch8cState) batch8cChoice(payload any) {
	event, ok := payload.(*game.NpcDialogueChoiceEvent)
	if !ok || event == nil {
		return
	}
	if !batch8cDoomsayer(event.Player, event.DefinitionName, batch8cChoicePages(event.Pages)) ||
		(event.Option != batch8cNowOption && event.Option != batch8cMinuteOption) {
		return
	}
	// Revalidate at choice time: an old menu cannot
	// extend or repeatedly renew a one-minute deadline.
	now := s.batch8cOnlineTime(event.Player)
	end := batch8cProtectionEnd(event.Player)
	if end-now <= batch8cFiveMinutesMS {
		event.End = true
		event.Player.SendMessage(batch8cShortenMessage)
		return
	}
	delay := float64(batch8cOneMinuteMS)
	if event.Option == batch8cNowOption {
		delay = 0
	}
	event.Player.SetAttribute(batch8cProtectionEndAttr, math.Min(end, now+delay))
}

// batch8cRemovalSteps picks the removal branch out of
// the transcript: the first option with the removal
// text, at the top level as upstream searches.
func batch8cRemovalSteps(steps []definition.DialogueStep) []definition.DialogueStep {
	for _, step := range steps {
		for _, option := range step.Options {
			if option.Text == batch8cRemoveOption {
				return option.Steps
			}
		}
	}
	// Missing source transcript is not replaced with
	// invented dialogue.
	return nil
}

func (s *batch8cState) batch8cRemoveProtection(event *plugins.NpcInteractionEvent) bool {
	if event == nil || !batch8cParticipant(event.Player) {
		return false
	}
	s.emitEvent("npc-dialogue:start", &game.StartNamedRequest{
		Player:          event.Player,
		NPC:             event.NPC,
		NPCID:           event.NpcID,
		HasNPCID:        true,
		DefinitionName:  event.DefinitionName,
		DefinitionID:    event.NpcID,
		Variant:         batch8cVariant,
		VariantPage:     batch8cPage,
		HasVariant:      true,
		VariantIsObject: true,
		Exact:           true,
		Select:          batch8cRemovalSteps,
	})
	return true
}
