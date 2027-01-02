// Package fairyrings is the Go port of the FairyRings
// plugin (server/plugins/world/FairyRings.plugin.js, 829
// lines).
//
// Everything about the 64 dial combinations comes from
// the cache's fairy ring table (db table 89): the code,
// the destination, the values OSRS sends for the last
// destination, and the travel log's components and text.
// The codes/coords are therefore read from the cache at
// register time through SetCacheDefinitions, exactly as
// upstream reads CacheDefinitions; nothing is hardcoded
// and no verbatim data is imported. Without the cache
// seam the ring table is empty and every coded use fails
// closed (the Zanaris exit rings, whose destinations
// upstream hardcodes, still work).
//
//   - The dials (interface 398) are varbits 3985/3986/3987;
//     each value 0-3 is a letter in the dial's
//     anticlockwise order (A D C B, I L K J, P S R Q). The
//     rotate buttons turn them.
//   - The travel log (interface 381, beside the dials)
//     shows the codes the player has used, the Fairy
//     Queen's Hideout and up to 10 favourites.
//   - Confirm, "Last-destination" and "Zanaris" play the
//     fairy teleport. AJQ (Dorgesh-Kaan cave) first warns
//     a player without a light source (interface 578).
//   - Zanaris' two one-way exit rings ("Use") play the
//     same teleport with no staff or quest check: the one
//     by the shed's arrival tile to the Lumbridge Swamp
//     shed, the market's to behind Al Kharid bank.
//   - Quest-owned permission and special routes use
//     custom queries: "fairy-rings:access" (Fairytale II
//     answers from its permission stage 40) and
//     "fairy-rings:destination" (Fairytale II's hideout
//     sequence, Holy Grail's BJR realm). Arrival emits
//     "teleport:landed" with source "fairy-ring" and the
//     code (the diary listeners read those fields by
//     reflection, so the payload is a map) and
//     "fairy-rings:travelled" {player, code, destination}.
//
// Gate note: upstream's access query defaults to allowed
// ("with quests disabled, the network remains available
// to staff-wielding players"). This port additionally
// requires Fairytale II to read as started through
// "quest:is-started" (key fairytale_ii_cure_a_queen), so
// with the quest unregistered the rings fail closed
// instead of opening to any staff-wielder. In every
// registered state the two checks agree: permission
// (stage 40) implies started, and before permission the
// access answer already refuses.
//
// Go seams named: there is no teleport serial or
// walking-direction/region-change surface on the player,
// so a pending teleport validates by token, registration,
// hitpoints, dying state, private area and tile; the
// step onto the ring is a movement-queue reset plus a
// location set. The dials-open busy tick checks our own
// open-interface tracking (fed by interface:closed)
// rather than a session interface id.
package fairyrings

import (
	"regexp"
	"sort"
	"strings"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/content/quests"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Plugin is the FairyRings content plugin. Registration
// is attach-only; cmd/server blank-imports this package
// and installs the cache seam before the hub loads.
var Plugin = plugins.Plugin{
	Name: "FairyRings",
	Description: "Fairy rings: the three-dial interface for all 64 codes, " +
		"travel log with favourites, last-destination, quest-gated rings " +
		"and the Zanaris exit rings.",
	Members:  true,
	Register: func(api *plugins.Api) { shared.register(api) },
}

func init() { plugins.Register(Plugin) }

// SetCacheDefinitions installs the cache the ring table
// (db table 89), the Varlamore varbit and item names
// resolve through. Call before the plugin hub loads, as
// the other content packages' wiring does.
func SetCacheDefinitions(defs *cache.CacheDefinitions) { shared.defs = defs }

var shared = newState()

const (
	dialsInterface   = 398
	logInterface     = 381
	warningInterface = 578
	sideModal        = (161 << 16) | 74
	// toplevel_mainmodal_background: the dim backdrop.
	modalBackgroundScript = 917
	modalBackgroundUID    = 4212288
	modalBackgroundAlpha  = 50
	// toplevel_mainmodal_open, before the warning.
	modalOpenScript = 2524
	// meslayer_close: closes the chatbox input in mode
	// 28, the travel log's search.
	meslayerCloseScript = 101
	searchMeslayer      = 28
	fairyRingTable      = 89

	confirmChildID = 26
	closeChildID   = 27

	busyVarbit           = 12393
	destinationVarp      = 817
	lastLocationVarbit   = 5374
	lastLocationOpVarbit = 20251
	lastLocationOpShown  = 64

	darkWarningVarbit = 3865
	darkWarningCode   = "AJQ"
	warningYes        = 17
	warningNo         = 18
	warningDontAsk    = 20

	hideoutComponent  = 140
	hideoutCode       = "AIR"
	hideoutText       = "<col=ffffff>AIR</col> DLR DJQ AJS<br><col=ff981f>Fairy Queen's Hideout</col>"
	favouriteText     = 141
	favouriteCodeText = 151
	maxFavourites     = 10
	logFavouriteOp    = 2
	// fairyring_fave_1..10 start here; each slot is
	// 64 + the code's index, 0 when empty.
	favouriteVarbitBase  = 20240
	favouriteSet         = 64
	favouriteOpvisVarbit = 20239
	useCodeSound         = 2871

	flowersGraphic   = 569
	vanishAnimation  = 3265
	vanishDelay      = 30
	appearAnimation  = 3266
	teleportSound    = 1098
	hardlyMoved      = "Wow, fairy magic sure is useful, I hardly moved at all!"
	hardlyMovedExpr  = 588
	dramenStaff      = 772
	lunarStaff       = 9084
	fairytaleIIKey   = "fairytale_ii_cure_a_queen"
	lastCodeAttr     = "fairy-rings:last"
	usedCodesAttr    = "fairy-rings:used"
	favouritesAttr   = "fairy-rings:favourites"
	varlamoreVarbit  = "varlamore_visited"
	varlamoreRefusal = "You can't use the fairy ring to go there until you have visited Varlamore."
)

var (
	dialVarbits = [3]int{3985, 3986, 3987}
	// Each dial's letters by varbit value: anticlockwise.
	dialLetters = [3][4]string{
		{"A", "D", "C", "B"},
		{"I", "L", "K", "J"},
		{"P", "S", "R", "Q"},
	}
	// Rotate buttons: component -> [dial, step].
	dialButtons = map[int][2]int{
		19: {0, 1}, 20: {0, -1},
		21: {1, 1}, 22: {1, -1},
		23: {2, 1}, 24: {2, -1},
	}
	// The favourites' remove stars; 166 is not one.
	favouriteStars = []int{161, 162, 163, 164, 165, 167, 168, 169, 170, 171}

	// Zanaris' one-way exit rings by loc id (12094
	// fairy_mushroom_ring, 12003 fairy_mushroom_ring3).
	exitRings = map[int]game.Location{
		12094: {X: 3201, Y: 3169, Z: 0},
		12003: {X: 3260, Y: 3171, Z: 0},
	}

	lightSourceName = regexp.MustCompile(
		`(?i)^lit |\(lit\)$|^bullseye lantern|^kandarin headgear [2-4]`)
	tagPattern = regexp.MustCompile(`<[^>]+>`)
	spaceRun   = regexp.MustCompile(`\s+`)
)

// ring is one cache-table combination.
type ring struct {
	code          string
	destination   *game.Location // nil: no destination
	destinationID int
	index         int
	logText       string
	logComponent  int
	starComponent int
	// Per-teleport copies carry these; table rings don't.
	invalid bool
	refusal string
}

type codeLock struct {
	completeKey string
	stageKey    string
	stageMin    int
	varbitName  string
	message     string
}

// Every locked code: a quest done, a quest stage
// reached, or Varlamore visited (Wiki, Fairy ring; the
// stages and messages are TSPS choices, kept verbatim).
var codeLocks = map[string]codeLock{
	"AJQ": {completeKey: "death_to_the_dorgeshuun",
		message: "You need to complete Death to the Dorgeshuun to travel there."},
	"BJS": {completeKey: "regicide",
		message: "You need to complete Regicide to travel there."},
	"CIP": {completeKey: "fremennik_trials",
		message: "You need to complete The Fremennik Trials to travel there."},
	"CLR": {completeKey: "monkey_madness_i",
		message: "You need to complete Monkey Madness I to travel there."},
	"DLS": {completeKey: "in_search_of_the_myreque",
		message: "You need to complete In Search of the Myreque to travel there."},
	"AIS": {varbitName: varlamoreVarbit, message: varlamoreRefusal},
	"AJP": {varbitName: varlamoreVarbit, message: varlamoreRefusal},
	"CKQ": {varbitName: varlamoreVarbit, message: varlamoreRefusal},
	"AKP": {stageKey: "beneath_cursed_sands", stageMin: 14,
		message: "You can't use the fairy ring to go there until you have visited the Necropolis."},
	"BLQ": {stageKey: "land_of_the_goblins", stageMin: 52,
		message: "You can't use the fairy ring to go there until you have visited Yu'biusk."},
	"BJR": {stageKey: "holy_grail", stageMin: 4,
		message: "You can't use the fairy ring to go there until you have visited the Fisher King's realm."},
}

// Destination is one "fairy-rings:destinations" entry.
type Destination struct {
	Code     string
	Name     string
	Location game.Location
}

// DestinationsEvent is the "fairy-rings:destinations"
// payload: the answerer appends every combination with
// a destination. A map payload {"list": *[]Destination}
// or {"list": *[]any} (entries appended as maps with
// code/name/location) is answered too.
type DestinationsEvent struct {
	List []Destination
}

type pendingTeleport struct {
	cancelled bool
	landed    bool
}

type state struct {
	api  *plugins.Api
	defs *cache.CacheDefinitions

	rings            map[string]*ring
	ringsOrdered     []*ring
	ringsByComponent map[int]*ring

	going      map[*game.Player]bool
	configured map[*game.Player]*game.Location
	pending    map[*game.Player]*pendingTeleport
	openIface  map[*game.Player]int
}

func newState() *state {
	return &state{
		rings:            map[string]*ring{},
		ringsByComponent: map[int]*ring{},
		going:            map[*game.Player]bool{},
		configured:       map[*game.Player]*game.Location{},
		pending:          map[*game.Player]*pendingTeleport{},
		openIface:        map[*game.Player]int{},
	}
}

// sender is the session surface the rings send through.
type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	SendVarp(id, value int)
	SendString(text string, uid int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendSoundEffect(soundID, loopType, delay, volume int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func (s *state) register(api *plugins.Api) {
	s.api = api
	s.loadRings()
	api.PersistAttribute(lastCodeAttr)
	api.PersistAttribute(usedCodesAttr)
	api.PersistAttribute(favouritesAttr)
	api.OnCanAttack(s.protectRingCentre)
	api.OnObjectInteractionNamed("Fairy ring",
		map[string]plugins.ObjectInteractionHandler{
			"Zanaris":          s.objectZanaris,
			"Configure":        s.objectConfigure,
			"Last-destination": s.objectLastDestination,
			"Favourites":       s.objectFavourites,
			"Use":              s.objectUseExitRing,
		})
	api.OnInterfaceActionClick(s.interfaceAction)
	api.OnCustomEvent(game.InterfaceClosedEventName, s.interfaceClosed)
	api.OnPlayerDeath(s.playerDied)
	api.OnCustomEvent("fairy-rings:configure", s.eventConfigure)
	api.OnCustomEvent("fairy-rings:zanaris", s.eventZanaris)
	api.OnCustomEvent("fairy-rings:last-destination", s.eventLastDestination)
	api.OnCustomEvent("fairy-rings:destinations", s.destinationsEvent)
	api.OnPlayerLogin(s.sendLastOnLogin)
	s.registerScoreboard243(api)
}

// loadRings reads db table 89, as upstream loadRings.
func (s *state) loadRings() {
	s.rings = map[string]*ring{}
	s.ringsOrdered = nil
	s.ringsByComponent = map[int]*ring{}
	if s.defs == nil {
		return
	}
	rows, err := s.defs.GetDbTableRows(fairyRingTable)
	if err != nil {
		return
	}
	for _, row := range rows {
		code := spaceRun.ReplaceAllString(row.String(3), "")
		packed := row.Int(2)
		x := (packed >> 14) & 0x3fff
		y := packed & 0x3fff
		z := int(uint32(packed) >> 28)
		r := &ring{
			code:          code,
			destinationID: row.Int(0),
			index:         row.Int(1),
			logText:       row.String(8),
			logComponent:  row.Int(4, -1) & 0xffff,
			starComponent: row.Int(5, -1) & 0xffff,
		}
		// A combination with no destination has a
		// placeholder coordinate.
		if x > 100 && y > 100 {
			dest := game.Location{X: x, Y: y, Z: z}
			r.destination = &dest
		}
		if _, seen := s.rings[code]; !seen {
			s.ringsOrdered = append(s.ringsOrdered, r)
		}
		s.rings[code] = r
	}
	sort.SliceStable(s.ringsOrdered, func(i, j int) bool {
		return s.ringsOrdered[i].index < s.ringsOrdered[j].index
	})
	for _, r := range s.ringsOrdered {
		if r.logComponent > 0 {
			s.ringsByComponent[r.logComponent] = r
		}
		if r.starComponent > 0 {
			s.ringsByComponent[r.starComponent] = r
		}
	}
}

func (s *state) destinations() []Destination {
	var out []Destination
	for _, r := range s.ringsOrdered {
		if r.destination == nil {
			continue
		}
		name := strings.TrimSpace(spaceRun.ReplaceAllString(
			tagPattern.ReplaceAllString(r.logText, " "), " "))
		out = append(out, Destination{
			Code: r.code, Name: name, Location: *r.destination,
		})
	}
	return out
}

func (s *state) destinationsEvent(payload any) {
	switch request := payload.(type) {
	case *DestinationsEvent:
		if request != nil {
			request.List = append(request.List, s.destinations()...)
		}
	case map[string]any:
		switch list := request["list"].(type) {
		case *[]Destination:
			if list != nil {
				*list = append(*list, s.destinations()...)
			}
		case *[]any:
			if list != nil {
				for _, dest := range s.destinations() {
					*list = append(*list, map[string]any{
						"code": dest.Code, "name": dest.Name,
						"location": dest.Location,
					})
				}
			}
		}
	}
}

func (s *state) codeList(p *game.Player, attribute string) []string {
	saved, _ := p.GetAttribute(attribute).(string)
	var out []string
	for _, code := range strings.Split(saved, ",") {
		if _, ok := s.rings[code]; ok {
			out = append(out, code)
		}
	}
	return out
}

// Wiki: "If the elite Lumbridge & Draynor Diary is
// completed, no staff of either kind is needed."
func (s *state) eliteLumbridgeDiary(p *game.Player) bool {
	request := map[string]any{
		"player": p, "diary": "lumbridge", "tier": "elite",
		"complete": false,
	}
	s.api.EmitCustomEvent("diary:is-complete", request)
	complete, _ := request["complete"].(bool)
	return complete
}

func (s *state) wieldsFairyMagic(p *game.Player) bool {
	weapon := -1
	if p.Equipment() != nil {
		weapon = p.Equipment().ItemAt(game.WeaponSlot).ID()
	}
	return weapon == dramenStaff || weapon == lunarStaff ||
		s.eliteLumbridgeDiary(p)
}

func (s *state) questAllows(p *game.Player) bool {
	// Fairytale II answers from its permission stage;
	// the started check fails closed when the quest is
	// unregistered (see the package gate note).
	started := &game.QuestStateRequest{Player: p, Key: fairytaleIIKey}
	s.api.EmitCustomEvent("quest:is-started", started)
	if !started.Answered || !started.Started {
		return false
	}
	request := map[string]any{"player": p, "allowed": true}
	s.api.EmitCustomEvent("fairy-rings:access", request)
	allowed, _ := request["allowed"].(bool)
	return allowed
}

func (s *state) canUse(p *game.Player) bool {
	if !s.wieldsFairyMagic(p) {
		p.SendMessage("The fairy ring only works for those who wield fairy magic.")
		return false
	}
	if !s.questAllows(p) {
		p.SendMessage("You need to have started Fairytale II - Cure a Queen to use the fairy rings.")
		return false
	}
	return true
}

// codeLockRefusal is the refusal for a code the player
// hasn't unlocked, or "".
func (s *state) codeLockRefusal(p *game.Player, code string) string {
	lock, ok := codeLocks[code]
	if !ok {
		return ""
	}
	switch {
	case lock.completeKey != "":
		query := &game.QuestStateRequest{Player: p, Key: lock.completeKey}
		s.api.EmitCustomEvent("quest:is-complete", query)
		if query.Answered && query.Complete {
			return ""
		}
		return lock.message
	case lock.stageKey != "":
		query := &game.QuestStageRequest{Player: p, Key: lock.stageKey}
		s.api.EmitCustomEvent("quest:get-stage", query)
		if query.Answered && query.Stage >= lock.stageMin {
			return ""
		}
		return lock.message
	default:
		if s.defs != nil {
			if id, found, err := s.defs.GetVarbitId(lock.varbitName); err == nil && found {
				if snd := senderOf(p); snd != nil && snd.GetVarbit(id) > 0 {
					return ""
				}
			}
		}
		return lock.message
	}
}

// resolveRing lets content resolve a code differently
// without changing the cache's ordinary destination.
// Both payload shapes in the tree are emitted: the map
// Fairytale II answers, then the typed event Holy Grail
// asserts. A nil destination makes the ring unusable.
func (s *state) resolveRing(p *game.Player, r *ring, origin *game.Location) *ring {
	if r == nil {
		return nil
	}
	destination := r.destination
	request := map[string]any{
		"player": p, "code": r.code, "origin": origin,
	}
	if destination != nil {
		request["destination"] = *destination
	}
	s.api.EmitCustomEvent("fairy-rings:destination", request)
	switch value := request["destination"].(type) {
	case game.Location:
		destination = &value
	case *game.Location:
		destination = value
	case nil:
		destination = nil
	}
	event := &quests.FairyRingDestinationEvent{
		Player: p, Code: r.code, Destination: destination,
	}
	s.api.EmitCustomEvent("fairy-rings:destination", event)
	if event.Destination == nil {
		return nil
	}
	resolved := *r
	resolved.destination = event.Destination
	return &resolved
}

func (s *state) codeFromDials(p *game.Player) string {
	snd := senderOf(p)
	if snd == nil {
		return ""
	}
	var code strings.Builder
	for dial, varbit := range dialVarbits {
		code.WriteString(dialLetters[dial][snd.GetVarbit(varbit)&3])
	}
	return code.String()
}

func (s *state) setDials(p *game.Player, code string) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	for dial, varbit := range dialVarbits {
		value := 0
		if dial < len(code) {
			for i, letter := range dialLetters[dial] {
				if letter == code[dial:dial+1] {
					value = i
				}
			}
		}
		snd.SendVarbit(varbit, value)
	}
}

// favouriteSlots is the 10 favourite slots, in order,
// "" where empty.
func (s *state) favouriteSlots(p *game.Player) []string {
	saved, _ := p.GetAttribute(favouritesAttr).(string)
	parts := strings.Split(saved, ",")
	slots := make([]string, maxFavourites)
	for slot := 0; slot < maxFavourites; slot++ {
		if slot < len(parts) {
			if _, ok := s.rings[parts[slot]]; ok {
				slots[slot] = parts[slot]
			}
		}
	}
	for slot, code := range slots {
		if code == "" {
			continue
		}
		for earlier := 0; earlier < slot; earlier++ {
			if slots[earlier] == code {
				slots[slot] = ""
			}
		}
	}
	return slots
}

func saveFavourites(p *game.Player, slots []string) {
	p.SetAttribute(favouritesAttr,
		strings.TrimRight(strings.Join(slots, ","), ","))
}

func spacedCode(code string) string {
	return strings.Join(strings.Split(code, ""), " ")
}

func (s *state) sendFavouriteVarbits(p *game.Player, slots []string) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	filled := 0
	for slot, code := range slots {
		value := 0
		if r := s.rings[code]; r != nil {
			value = favouriteSet + r.index
			filled |= 1 << slot
		}
		snd.SendVarbit(favouriteVarbitBase+slot, value)
	}
	snd.SendVarbit(favouriteOpvisVarbit, filled)
}

func (s *state) sendFavourites(p *game.Player, slots []string) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	for slot, code := range slots {
		r := s.rings[code]
		logText, codeText := "", ""
		if r != nil {
			logText = r.logText
			codeText = spacedCode(r.code)
		}
		snd.SendString(logText, (logInterface<<16)|(favouriteText+slot))
		snd.SendString(codeText, (logInterface<<16)|(favouriteCodeText+slot))
	}
}

// sendTravelLog sends the used codes less the
// favourites, the hideout and the favourites.
func (s *state) sendTravelLog(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	slots := s.favouriteSlots(p)
	used := map[string]bool{}
	for _, code := range s.codeList(p, usedCodesAttr) {
		used[code] = true
	}
	favourite := map[string]bool{}
	for _, code := range slots {
		if code != "" {
			favourite[code] = true
		}
	}
	for _, r := range s.ringsOrdered {
		if r.logComponent <= 0 {
			continue
		}
		text := ""
		if used[r.code] && !favourite[r.code] {
			text = r.logText
		}
		snd.SendString(text, (logInterface<<16)|r.logComponent)
	}
	snd.SendString(hideoutText, (logInterface<<16)|hideoutComponent)
	s.sendFavourites(p, slots)
}

func (s *state) openDialInterfaces(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendClientScript(modalBackgroundScript,
		game.ClientScriptInt(modalBackgroundUID),
		game.ClientScriptInt(modalBackgroundAlpha))
	snd.SendInterface(dialsInterface)
	snd.SendSubInterface(sideModal, logInterface, 3)
	s.openIface[p] = dialsInterface
}

// refreshTravelLog: after a favourite is added or
// removed, the log's text again, both interfaces
// reopened and its search box closed.
func (s *state) refreshTravelLog(p *game.Player) {
	s.sendTravelLog(p)
	s.openDialInterfaces(p)
	if snd := senderOf(p); snd != nil {
		snd.SendClientScript(meslayerCloseScript,
			game.ClientScriptInt(searchMeslayer))
	}
}

// useCode turns the dials to a code picked from the log.
func (s *state) useCode(p *game.Player, code string) {
	if snd := senderOf(p); snd != nil {
		snd.SendSoundEffect(useCodeSound, 1, 0, 1)
	}
	s.setDials(p, code)
}

func (s *state) later(key any, ticks int, fn func()) {
	tasks := s.api.GetTaskManager()
	if tasks == nil {
		return
	}
	task := game.NewTask(ticks, func(cycle int64) bool {
		fn()
		return true
	})
	task.Key = key
	tasks.Schedule(task)
}

// openDial is Configure: OSRS sets busy the tick after
// the dials open (not on a dial click).
func (s *state) openDial(p *game.Player, location *game.Location) {
	if p == nil || !s.canUse(p) {
		return
	}
	s.configured[p] = location
	s.setDials(p, "")
	s.sendTravelLog(p)
	s.openDialInterfaces(p)
	s.later(p, 1, func() {
		if s.openIface[p] == dialsInterface {
			if snd := senderOf(p); snd != nil {
				snd.SendVarbit(busyVarbit, 1)
			}
		}
	})
}

func (s *state) closeDials(p *game.Player, teleporting bool) {
	if teleporting {
		s.going[p] = true
	}
	if snd := senderOf(p); snd != nil {
		snd.CloseSubInterface(sideModal)
		snd.SendInterfaceRemoval()
	}
	delete(s.going, p)
	delete(s.openIface, p)
}

// sendLastDestination sends the last destination as
// OSRS does: the ring's "Last-destination" goes there.
func (s *state) sendLastDestination(p *game.Player, r *ring) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendVarp(destinationVarp, r.destinationID)
	snd.SendVarbit(lastLocationVarbit, r.index)
	snd.SendVarbit(lastLocationOpVarbit, lastLocationOpShown+r.index)
}

func (s *state) rememberUse(p *game.Player, r *ring) {
	if r.code == "" {
		return
	}
	used := s.codeList(p, usedCodesAttr)
	for _, code := range used {
		if code == r.code {
			return
		}
	}
	p.SetAttribute(usedCodesAttr, strings.Join(append(used, r.code), ","))
}

// stepOntoRing is a walk step onto the ring's tile,
// bypassing collision as OSRS does.
func stepOntoRing(p *game.Player, tile game.Location) {
	at := p.Location()
	dx, dy := sign(tile.X-at.X), sign(tile.Y-at.Y)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	p.SetLocation(game.Location{X: at.X + dx, Y: at.Y + dy, Z: at.Z})
}

func sign(value int) int {
	switch {
	case value > 0:
		return 1
	case value < 0:
		return -1
	}
	return 0
}

func chebyshev(a, b game.Location) int {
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

func (s *state) cancelPending(p *game.Player, pending *pendingTeleport) bool {
	if pending == nil {
		return false
	}
	pending.cancelled = true
	if s.pending[p] != pending {
		return false
	}
	delete(s.pending, p)
	return true
}

// fairyTeleport plays the fairy teleport from the ring
// at from. A player not on the ring's tile steps onto
// it first, and the flowers appear a tick later; on it,
// at once. The player arrives 3 ticks after the flowers
// and is free a tick after that. fromClick: called
// while handling an interface click (between ticks), so
// the task's first run is on this tick rather than the
// next.
func (s *state) fairyTeleport(p *game.Player, r *ring, from *game.Location, fromClick bool) {
	if r == nil || r.destination == nil {
		return
	}
	snd := senderOf(p)
	onRing := from == nil || *from == p.Location()
	origin := p.Location()
	privateArea := p.PrivateArea()
	if !onRing {
		stepOntoRing(p, *from)
	}
	expectedTile := p.Location()
	delay := 0
	if !onRing {
		delay = 1
	}
	reference := p.Location()
	if from != nil {
		reference = *from
	}
	sameRing := chebyshev(*r.destination, reference) <= 1 &&
		r.destination.Z == reference.Z
	vanish := func() {
		if snd != nil {
			snd.SendVarbit(busyVarbit, 1)
			snd.SendSoundEffect(teleportSound, 1, 0, 1)
		}
		p.PerformGraphic(flowersGraphic, 0, 0)
		p.PerformAnimation(vanishAnimation, vanishDelay)
	}
	if delay == 0 {
		vanish()
	}
	tick := 0
	if fromClick {
		tick = -1
	}
	s.cancelPending(p, s.pending[p])
	pending := &pendingTeleport{}
	s.pending[p] = pending
	stillValid := func() bool {
		return !pending.cancelled && s.pending[p] == pending &&
			(pending.landed || (p.IsRegistered() &&
				p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
				!p.IsDying() && p.PrivateArea() == privateArea &&
				p.Location() == expectedTile))
	}
	var step func()
	step = func() {
		s.later(pending, 1, func() {
			tick++
			if !stillValid() {
				if s.cancelPending(p, pending) && p.IsRegistered() && snd != nil {
					snd.SendVarbit(busyVarbit, 0)
				}
				return
			}
			if tick == delay {
				vanish()
			}
			if tick == delay+3 {
				if sameRing {
					if p.Location() != *r.destination {
						game.MovePlayerTo(p, *r.destination)
					}
					pending.landed = true
					if !r.invalid && r.refusal == "" {
						s.rememberUse(p, r)
					}
				} else {
					teleportFrom := p.Location()
					game.MovePlayerTo(p, *r.destination)
					landed := p.Location()
					arrived := landed == *r.destination &&
						landed != teleportFrom &&
						p.PrivateArea() == privateArea &&
						p.Skills().CurrentLevel(game.SkillHitpoints) > 0 &&
						!p.IsDying() && p.IsRegistered()
					if !arrived {
						if s.cancelPending(p, pending) && p.IsRegistered() && snd != nil {
							snd.SendVarbit(busyVarbit, 0)
						}
						return
					}
					pending.landed = true
					s.api.EmitCustomEvent(game.TeleportLandedEventName,
						map[string]any{
							"player": p, "from": origin,
							"fromInstance": privateArea != nil,
							"to":           landed,
							"source":       "fairy-ring",
							"code":         r.code,
						})
					s.rememberUse(p, r)
				}
				if r.refusal == "" {
					s.api.EmitCustomEvent("fairy-rings:travelled",
						map[string]any{
							"player": p, "code": r.code,
							"destination": p.Location(),
						})
				}
				p.PerformAnimation(appearAnimation, 0)
			}
			if tick == delay+4 {
				if snd != nil {
					snd.SendVarbit(busyVarbit, 0)
				}
				p.PerformAnimation(game.ResetAnimationID, 0)
				s.cancelPending(p, pending)
				if r.refusal != "" {
					refusalBox(p, r.refusal)
				} else if sameRing {
					if manager := p.GetDialogueManager(); manager != nil {
						manager.StartDialogues(
							game.NewDialogueChainBuilder().Add(
								game.NewPlayerDialogue(0, hardlyMoved).
									WithExpression(game.DialogueExpression(hardlyMovedExpr))))
					}
				}
				return
			}
			step()
		})
	}
	step()
}

// refusalBox is the refusal's mesbox.
func refusalBox(p *game.Player, text string) {
	if manager := p.GetDialogueManager(); manager != nil {
		manager.StartDialogues(game.NewDialogueChainBuilder().
			Add(game.NewStatementDialogue(0, text)))
	}
}

// ringAt is the ring at a configured tile: the one
// whose arrival tile is on or beside it.
func (s *state) ringAt(from *game.Location) *ring {
	if from == nil {
		return nil
	}
	for _, r := range s.ringsOrdered {
		if r.destination != nil && r.destination.Z == from.Z &&
			chebyshev(*r.destination, *from) <= 1 {
			return r
		}
	}
	return nil
}

// refuseLockedCode: the code becomes the last
// destination, the fairy teleport plays back onto the
// player's own ring and, on arrival, a mesbox says why.
// Nothing goes in the travel log. Returns false when
// the teleport checks stop it.
func (s *state) refuseLockedCode(p *game.Player, r *ring, from *game.Location, fromClick bool, message string) bool {
	var back *game.Location
	if here := s.ringAt(from); here != nil {
		back = here.destination
	} else {
		back = from
	}
	checkTile := p.Location()
	if back != nil {
		checkTile = *back
	}
	if !game.CheckTeleportReqs(p, checkTile, 20, "") {
		return false
	}
	s.sendLastDestination(p, r)
	p.SetAttribute(lastCodeAttr, r.code)
	if back == nil {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(busyVarbit, 0)
		}
		refusalBox(p, message)
		return true
	}
	refused := *r
	refused.destination = back
	refused.refusal = message
	s.fairyTeleport(p, &refused, from, fromClick)
	return true
}

func (s *state) playerDied(event *plugins.PlayerDeathEvent) {
	p := event.Player
	if p == nil {
		return
	}
	if s.cancelPending(p, s.pending[p]) && p.IsRegistered() {
		if snd := senderOf(p); snd != nil {
			snd.SendVarbit(busyVarbit, 0)
		}
	}
}

// hasLightSource: a light source keeps AJQ's dark-cave
// warning away.
func (s *state) hasLightSource(p *game.Player) bool {
	cape := &game.SkillcapePerkRequest{
		Player: p, Skill: "FIREMAKING", Inventory: true,
	}
	s.api.EmitCustomEvent(game.SkillcapeHasPerkEventName, cape)
	if cape.Result {
		return true
	}
	if s.defs == nil {
		return false
	}
	lit := func(items []game.Item) bool {
		for _, item := range items {
			if item.ID() <= 0 {
				continue
			}
			if def := s.defs.GetItem(item.ID()); def != nil &&
				lightSourceName.MatchString(def.Name) {
				return true
			}
		}
		return false
	}
	if p.Inventory() != nil && lit(p.Inventory().Items()) {
		return true
	}
	return p.Equipment() != nil && lit(p.Equipment().Items())
}

func (s *state) confirmDial(p *game.Player) {
	if !s.canUse(p) {
		return
	}
	code := s.codeFromDials(p)
	r := s.resolveRing(p, s.rings[code], s.configured[p])
	if r == nil || r.destination == nil {
		s.api.EmitCustomEvent("fairy-rings:invalid",
			map[string]any{"player": p, "code": code})
		// The ring being used, as its own destination:
		// the same "hardly moved" outcome (Wiki).
		from := s.configured[p]
		here := s.ringAt(from)
		if here == nil {
			p.SendMessage("The fairy ring combination is not a valid destination.")
			return
		}
		s.closeDials(p, true)
		if !game.CheckTeleportReqs(p, *here.destination, 20, "") {
			if snd := senderOf(p); snd != nil {
				snd.SendVarbit(busyVarbit, 0)
			}
			return
		}
		invalid := *here
		invalid.invalid = true
		s.fairyTeleport(p, &invalid, from, true)
		return
	}
	// The open dials count as busy for the teleport
	// checks, so they close first.
	s.closeDials(p, true)
	snd := senderOf(p)
	if locked := s.codeLockRefusal(p, r.code); locked != "" {
		if !s.refuseLockedCode(p, r, s.configured[p], true, locked) && snd != nil {
			snd.SendVarbit(busyVarbit, 0)
		}
		return
	}
	if !game.CheckTeleportReqs(p, *r.destination, 20, "") {
		if snd != nil {
			snd.SendVarbit(busyVarbit, 0)
		}
		return
	}
	s.sendLastDestination(p, r)
	p.SetAttribute(lastCodeAttr, r.code)
	if r.code == darkWarningCode && !s.hasLightSource(p) && snd != nil {
		if snd.GetVarbit(darkWarningVarbit) != 2 {
			snd.SendVarbit(darkWarningVarbit, 1)
			snd.SendVarbit(busyVarbit, 1)
			snd.SendClientScript(modalOpenScript,
				game.ClientScriptInt(-1), game.ClientScriptInt(-1))
			snd.SendInterface(warningInterface)
			s.openIface[p] = warningInterface
			return
		}
	}
	s.fairyTeleport(p, r, s.configured[p], true)
}

// logAction handles travel log clicks: use a code, add
// or remove a favourite.
func (s *state) logAction(p *game.Player, childID, op int) {
	slots := s.favouriteSlots(p)
	favouriteSlot := -1
	if childID >= favouriteText && childID < favouriteText+maxFavourites {
		favouriteSlot = childID - favouriteText
	} else {
		for i, star := range favouriteStars {
			if star == childID {
				favouriteSlot = i
			}
		}
	}
	if favouriteSlot >= 0 {
		if slots[favouriteSlot] == "" {
			return
		}
		isStar := false
		for _, star := range favouriteStars {
			if star == childID {
				isStar = true
			}
		}
		if op == logFavouriteOp || isStar {
			slots[favouriteSlot] = ""
			saveFavourites(p, slots)
			s.sendFavouriteVarbits(p, slots)
			s.refreshTravelLog(p)
		} else {
			s.useCode(p, slots[favouriteSlot])
		}
		return
	}
	if childID == hideoutComponent {
		s.useCode(p, hideoutCode)
		return
	}
	r := s.ringsByComponent[childID]
	if r == nil {
		return
	}
	adding := op == logFavouriteOp || childID == r.starComponent
	if !adding {
		s.useCode(p, r.code)
		return
	}
	for _, code := range slots {
		if code == r.code {
			return
		}
	}
	free := -1
	for i, code := range slots {
		if code == "" {
			free = i
			break
		}
	}
	if free < 0 {
		p.SendMessage("You can't have more than 10 favourite fairy ring codes.")
		return
	}
	slots[free] = r.code
	saveFavourites(p, slots)
	p.SendMessage("Added " + spacedCode(r.code) + " to your favourites.")
	s.sendFavouriteVarbits(p, slots)
	s.refreshTravelLog(p)
}

func (s *state) interfaceAction(event *plugins.InterfaceActionClickEvent) {
	p := event.Player
	if p == nil || !event.HasGroupID || !event.HasChildID {
		return
	}
	snd := senderOf(p)
	switch event.GroupID {
	case dialsInterface:
		event.Handled = true
		if button, ok := dialButtons[event.ChildID]; ok {
			if snd != nil {
				varbit := dialVarbits[button[0]]
				snd.SendVarbit(varbit, (snd.GetVarbit(varbit)+button[1])&3)
			}
		} else if event.ChildID == confirmChildID {
			s.confirmDial(p)
		} else if event.ChildID == closeChildID {
			s.closeDials(p, false)
		}
	case logInterface:
		event.Handled = true
		op := event.Action
		if event.HasOpID {
			op = event.OpID
		}
		s.logAction(p, event.ChildID, op)
	case warningInterface:
		event.Handled = true
		if snd == nil {
			return
		}
		if event.ChildID == warningDontAsk {
			value := 2
			if snd.GetVarbit(darkWarningVarbit) == 2 {
				value = 1
			}
			snd.SendVarbit(darkWarningVarbit, value)
			return
		}
		if event.ChildID != warningYes && event.ChildID != warningNo {
			return
		}
		if event.ChildID == warningYes {
			s.going[p] = true
		}
		snd.SendInterfaceRemoval()
		delete(s.going, p)
		delete(s.openIface, p)
		if event.ChildID == warningYes {
			s.fairyTeleport(p, s.rings[darkWarningCode], s.configured[p], true)
		} else {
			snd.SendVarbit(busyVarbit, 0)
		}
	}
}

// interfaceClosed: closing the dials, by any route,
// closes the travel log and its search box. Closing
// them or the warning without going clears busy.
func (s *state) interfaceClosed(payload any) {
	event, ok := payload.(game.InterfaceClosedEvent)
	if !ok {
		if pointer, ok := payload.(*game.InterfaceClosedEvent); ok && pointer != nil {
			event = *pointer
		} else {
			return
		}
	}
	p := event.Player
	if p == nil || (event.InterfaceID != dialsInterface &&
		event.InterfaceID != warningInterface) {
		return
	}
	if s.openIface[p] == event.InterfaceID {
		delete(s.openIface, p)
	}
	snd := senderOf(p)
	if snd == nil {
		return
	}
	if event.InterfaceID == dialsInterface {
		snd.CloseSubInterface(sideModal)
		snd.SendClientScript(meslayerCloseScript,
			game.ClientScriptInt(searchMeslayer))
	}
	if !s.going[p] {
		snd.SendVarbit(busyVarbit, 0)
	}
}

func (s *state) lastDestination(p *game.Player, location *game.Location) {
	if p == nil || !s.canUse(p) {
		return
	}
	last, _ := p.GetAttribute(lastCodeAttr).(string)
	r := s.resolveRing(p, s.rings[last], location)
	if r == nil || r.destination == nil {
		p.SendMessage("You haven't used the fairy ring teleportation system yet.")
		return
	}
	if locked := s.codeLockRefusal(p, r.code); locked != "" {
		s.refuseLockedCode(p, r, location, false, locked)
		return
	}
	if !game.CheckTeleportReqs(p, *r.destination, 20, "") {
		return
	}
	s.fairyTeleport(p, r, location, false)
}

func (s *state) zanaris(p *game.Player, location *game.Location) {
	if p == nil || !s.canUse(p) {
		return
	}
	r := s.rings["BKS"]
	if r == nil || r.destination == nil {
		// No cache table: fail closed rather than
		// dereference upstream's assumed ring.
		p.SendMessage("The fairy ring combination is not a valid destination.")
		return
	}
	if !game.CheckTeleportReqs(p, *r.destination, 20, "") {
		return
	}
	s.fairyTeleport(p, r, location, false)
}

// useExitRing is "Use" on a Zanaris exit ring: the
// fairy teleport out, needing neither staff nor quest.
func (s *state) useExitRing(p *game.Player, objectID int, location *game.Location) {
	destination, ok := exitRings[objectID]
	if p == nil || !ok {
		return
	}
	if !game.CheckTeleportReqs(p, destination, 20, "") {
		return
	}
	s.fairyTeleport(p, &ring{destination: &destination}, location, false)
}

func (s *state) favouritesOption(p *game.Player) {
	if p != nil {
		p.SendMessage("You will need to select a favourite from the sub-menu.")
	}
}

// sendLastOnLogin sends the last destination and the
// favourite slots at login.
func (s *state) sendLastOnLogin(event *plugins.PlayerLoginEvent) {
	p := event.Player
	if p == nil {
		return
	}
	last, _ := p.GetAttribute(lastCodeAttr).(string)
	if r := s.rings[last]; r != nil {
		s.sendLastDestination(p, r)
	}
	slots := s.favouriteSlots(p)
	for _, code := range slots {
		if code != "" {
			s.sendFavouriteVarbits(p, slots)
			break
		}
	}
}

// protectRingCentre: monsters cannot attack a player
// standing in the centre of a fairy ring (Wiki).
func (s *state) protectRingCentre(event *plugins.CanAttackEvent) {
	if event == nil || event.Attacker == nil || event.Target == nil {
		return
	}
	if event.Attacker.AsNPC() == nil {
		return
	}
	target := event.Target.AsPlayer()
	if target == nil {
		return
	}
	location := target.Location()
	for _, r := range s.ringsOrdered {
		if r.destination != nil && *r.destination == location {
			allow := false
			event.Allow = &allow
			return
		}
	}
}

// ---- object options ----

func objectTile(event *plugins.ObjectInteractionEvent) *game.Location {
	tile := event.Location
	return &tile
}

func (s *state) objectZanaris(event *plugins.ObjectInteractionEvent) bool {
	s.zanaris(event.Player, objectTile(event))
	return true
}

func (s *state) objectConfigure(event *plugins.ObjectInteractionEvent) bool {
	s.openDial(event.Player, objectTile(event))
	return true
}

func (s *state) objectLastDestination(event *plugins.ObjectInteractionEvent) bool {
	s.lastDestination(event.Player, objectTile(event))
	return true
}

func (s *state) objectFavourites(event *plugins.ObjectInteractionEvent) bool {
	s.favouritesOption(event.Player)
	return true
}

func (s *state) objectUseExitRing(event *plugins.ObjectInteractionEvent) bool {
	if _, ok := exitRings[event.ObjectID]; !ok {
		return false
	}
	s.useExitRing(event.Player, event.ObjectID, objectTile(event))
	return true
}

// ---- custom-event forms ({player, location} maps) ----

func eventPlayerLocation(payload any) (*game.Player, *game.Location) {
	request, ok := payload.(map[string]any)
	if !ok {
		return nil, nil
	}
	p, _ := request["player"].(*game.Player)
	switch location := request["location"].(type) {
	case game.Location:
		return p, &location
	case *game.Location:
		return p, location
	}
	if p != nil {
		tile := p.Location()
		return p, &tile
	}
	return p, nil
}

func (s *state) eventConfigure(payload any) {
	p, location := eventPlayerLocation(payload)
	s.openDial(p, location)
}

func (s *state) eventZanaris(payload any) {
	p, location := eventPlayerLocation(payload)
	s.zanaris(p, location)
}

func (s *state) eventLastDestination(payload any) {
	p, location := eventPlayerLocation(payload)
	s.lastDestination(p, location)
}
