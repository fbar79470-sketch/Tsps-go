// Package charterships is the Go port of the CharterShips plugin
// (server/plugins/world/CharterShips.plugin.js): Trader Stan and
// his crew sail players between charter ports for a coin fare,
// picked on the sailing map (sailing_menu + chartering_menu_side)
// or by Charter-to the previous destination. Destinations, decks
// and port zones come from the cache chartering_destinations
// table; availability is client script 9104 transcribed; fares are
// the Wiki directed table (fares.go), halved by a worn ring of
// charos(a) and by Cabin Fever (both quarter). Rum/bedsheet cargo
// is refused in the traders' own transcript lines; Trade opens
// Trader Stan's Trading Post for every crew variant.
//
// Deviations: the fade overlay's postScripts mount-then-script
// (same packet order); without cache definitions destinations are
// empty and chartering is inert (TS table-miss form).
package charterships

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

const (
	tableName        = "chartering_destinations"
	rowPrefix        = "chartering_destination_"
	mapInterfaceName = "sailing_menu"
	mapMarkersName   = "sailing_menu:content"
	sideInterface    = "chartering_menu_side"
	sideListName     = "chartering_menu_side:list_content"
	mainModal        = (161 << 16) | 16
	sideModal        = (161 << 16) | 74
	sideModalType    = 3
	overlayUID       = (161 << 16) | 1
	modalBgScript    = 917
	op1Flags         = 1 << 1
	slotsPerRow      = 2
	fadeOverlay      = 174
	fadeScript       = 948
	fadeCycles       = 50
	sailJingle       = 171
	minimapOff       = 2

	previousDestVarbit   = "chartering_previous_destination"
	confirmWarningVarbit = "settings_warning_confirmation_charter_ships"
	sailingContentVarbit = "content_restrict_sailing_serverside"
	minimapStateVarbit   = "minimap_state"
	busyVarbit           = "busy"
	previousDestAttr     = "charter-ships:previous-destination"
	skipConfirmAttr      = "charter-ships:skip-confirmation"
	skipConfirmSetting   = 294

	cabinFeverQuest   = "cabin_fever"
	tradingPostShopID = 1354
	charterToPrefix   = "Charter-to "
	currentPortVar    = "right-click-charter-to-current-location"
	coinsID           = 995
	ringOfCharosAID   = 6465
	crandorSlug       = "crandor"
	greatConchPort    = "summer_shore"
)

var traders = []string{"Trader Crewmember", "Trader crewmember", "Trader Stan"}
var rumObjs = []string{"karamja_rum", "tbwt_banana_in_karamja_rum", "tbwt_sliced_banana_in_karamja_rum"}

const (
	bedsheetObj     = "ahoy_bedsheet"
	ectoBedsheetObj = "ahoy_bedsheetgreen"
)

// need is one script-9104 requirement (varp or varbit range).
type need struct {
	varp   string
	varbit string
	min    int
	max    int
	hasMax bool
}

type rule struct {
	needs   []need
	notFrom []string
	never   bool
}

// rules is client script 9104 by destination slug.
var rules = map[string]rule{
	"portsarim":     {notFrom: []string{"musapoint", "pandemonium", "piscarilius", "landsend"}},
	"mosleharmless": {needs: []need{{varp: "fever_quest", min: 140}, {varp: "priestperil", min: 61}}, notFrom: []string{"portphasmatys"}},
	"musapoint":     {notFrom: []string{"portsarim", "pandemonium"}},
	"portphasmatys": {needs: []need{{varp: "priestperil", min: 61}}, notFrom: []string{"mosleharmless"}},
	"shipyard":      {needs: []need{{varp: "mm_main", min: 2}, {varp: "grandtree", min: 160}}},
	"porttyras":     {needs: []need{{varp: "regicide_quest", min: 15}}},
	"prifddinas":    {needs: []need{{varbit: "sote", min: 200}}},
	"piscarilius":   {needs: []need{{varbit: "zeah_playerhasvisited", min: 1}}, notFrom: []string{"portsarim", "landsend"}},
	"landsend":      {needs: []need{{varbit: "zeah_playerhasvisited", min: 1}}, notFrom: []string{"portsarim", "piscarilius"}},
	"fortis":        {needs: []need{{varbit: "varlamore_visited", min: 1}}},
	"aldarin":       {needs: []need{{varbit: "varlamore_visited", min: 1}}, notFrom: []string{"sunsetcoast"}},
	"sunsetcoast":   {needs: []need{{varbit: "varlamore_visited", min: 1}}, notFrom: []string{"aldarin"}},
	"tempestus":     {never: true},
	"crandor":       {needs: []need{{varp: "dragonquest", min: 2, max: 9, hasMax: true}}},
	"pandemonium":   {needs: []need{{varbit: "sailing_intro", min: 16}}, notFrom: []string{"portsarim", "musapoint"}},
	"summer_shore":  {needs: []need{{varbit: "tt", min: 12}}},
	"red_rock":      {needs: []need{{varbit: "trr", min: 12}}},
	"barracuda_hq":  {never: true},
	"deepfin_point": {needs: []need{{varbit: "deepfin_point_visited", min: 1}}},
	"port_roberts":  {needs: []need{{varbit: "port_roberts_visited", min: 1}}},
}

// destination is one chartering_destinations row.
type destination struct {
	index      int
	slug       string
	id         int
	name       string
	inlineName string
	deck       *game.Location
	zoneLow    game.Location
	zoneHigh   game.Location
	hasZone    bool
	restricted bool
}

type sender interface {
	SendVarbit(id, value int)
	GetVarbit(id int) int
	GetVarp(id int) int
	SendInterface(id int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterfaceRemoval()
	SendInterfaceFlagsRange(uid, fromSlot, toSlot, flags int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	SendJingle(id, delay int)
	SendTypedGameMessage(chatType int, message, from string)
	GetSubInterfaceAt(targetUID int) (*session.SubInterfaceMount, bool)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

var pluginAPI *plugins.Api

// Test seams (defaults wire through the hub Api).
var (
	promptFn   func(p *game.Player, title string, pairs ...any) bool
	scheduleFn func(task *game.Task)
	cycleFn    func() int64
	emitFn     func(name string, payload any)
)

func prompt(p *game.Player, title string, pairs ...any) bool {
	if promptFn != nil {
		return promptFn(p, title, pairs...)
	}
	if pluginAPI == nil {
		return false
	}
	return pluginAPI.SendMultiChatboxPrompt(p, title, pairs...)
}

func schedule(task *game.Task) {
	if scheduleFn != nil {
		scheduleFn(task)
		return
	}
	if pluginAPI != nil {
		if tm := pluginAPI.GetTaskManager(); tm != nil {
			tm.Schedule(task)
		}
	}
}

func cycle() int64 {
	if cycleFn != nil {
		return cycleFn()
	}
	if pluginAPI != nil && pluginAPI.Core() != nil {
		return pluginAPI.Core().Cycle()
	}
	return 0
}

func emit(name string, payload any) {
	if emitFn != nil {
		emitFn(name, payload)
		return
	}
	if pluginAPI != nil {
		pluginAPI.EmitCustomEvent(name, payload)
	}
}

// --- cache injection / destinations ----------------------------------

var (
	cacheMu   sync.Mutex
	cacheDefs *cache.CacheDefinitions
	rowsCache []*destination
	rowsSet   bool
)

// SetCacheDefinitions installs cache definitions before hub Load
// (Settings precedent).
func SetCacheDefinitions(defs *cache.CacheDefinitions) {
	cacheMu.Lock()
	cacheDefs = defs
	rowsCache, rowsSet = nil, false
	cacheMu.Unlock()
}

func defs() *cache.CacheDefinitions {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cacheDefs
}

func coord(packed int) game.Location {
	return game.Location{X: (packed >> 14) & 0x3fff, Y: packed & 0x3fff, Z: (packed >> 28) & 0x3}
}

func destinations() []*destination {
	cacheMu.Lock()
	if rowsSet {
		rows := rowsCache
		cacheMu.Unlock()
		return rows
	}
	d := cacheDefs
	cacheMu.Unlock()
	rows := loadDestinations(d)
	cacheMu.Lock()
	rowsCache, rowsSet = rows, true
	cacheMu.Unlock()
	return rows
}

func loadDestinations(d *cache.CacheDefinitions) []*destination {
	if d == nil {
		return nil
	}
	table, ok, err := d.GetDbTableId(tableName)
	if err != nil || !ok {
		return nil
	}
	col := func(name string) int {
		id, ok, err := d.GetDbColumn(table, name)
		if err != nil || !ok {
			return -1
		}
		return id
	}
	idCol, nameCol, inlineCol := col(rowPrefix+"id"), col(rowPrefix+"name"), col(rowPrefix+"inline_name")
	portCol, zoneCol, restrictedCol := col(rowPrefix+"port_coord"), col(rowPrefix+"inzone"), col("restricted_content")
	dbRows, err := d.GetDbTableRows(table)
	if err != nil {
		return nil
	}
	rows := make([]*destination, 0, len(dbRows))
	for i, row := range dbRows {
		dest := &destination{index: i, id: row.Int(idCol), name: row.String(nameCol), restricted: row.Int(restrictedCol) == 1}
		dest.inlineName = row.String(inlineCol)
		if dest.inlineName == "" {
			dest.inlineName = dest.name
		}
		if rowName, ok, err := d.GetDbRowName(row.ID()); err == nil && ok {
			dest.slug = strings.TrimPrefix(rowName, rowPrefix)
		}
		if packed := row.Int(portCol); packed != 0 {
			deck := coord(packed)
			dest.deck = &deck
		}
		zone := row.Column(zoneCol)
		if len(zone) >= 2 {
			low := coord(anyInt(zone[0]))
			high := coord(anyInt(zone[1]))
			if low.X != 0 || high.X != 0 {
				dest.zoneLow, dest.zoneHigh, dest.hasZone = low, high, true
			}
		}
		rows = append(rows, dest)
	}
	return rows
}

func anyInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

// --- varbit/varp by name ----------------------------------------------

// testIDs overrides name resolution in tests (no cache).
var testIDs map[string]int

func varbitID(name string) (int, bool) {
	if id, ok := testIDs["varbit:"+name]; ok {
		return id, true
	}
	d := defs()
	if d == nil {
		return 0, false
	}
	id, ok, err := d.GetVarbitId(name)
	return id, err == nil && ok
}

func varpID(name string) (int, bool) {
	if id, ok := testIDs["varp:"+name]; ok {
		return id, true
	}
	d := defs()
	if d == nil {
		return 0, false
	}
	id, ok, err := d.GetVarpId(name)
	return id, err == nil && ok
}

func getVarbit(p *game.Player, name string) int {
	id, ok := varbitID(name)
	if !ok {
		return 0
	}
	if s := senderOf(p); s != nil {
		return s.GetVarbit(id)
	}
	return 0
}

func setVarbit(p *game.Player, name string, value int) {
	id, ok := varbitID(name)
	if !ok {
		return
	}
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

func getVarp(p *game.Player, name string) int {
	id, ok := varpID(name)
	if !ok {
		return 0
	}
	if s := senderOf(p); s != nil {
		return s.GetVarp(id)
	}
	return 0
}

func interfaceID(name string) (int, bool) {
	if id, ok := testIDs["interface:"+name]; ok {
		return id, true
	}
	d := defs()
	if d == nil {
		return 0, false
	}
	id, ok, err := d.GetInterfaceId(name)
	return id, err == nil && ok
}

func componentID(name string) (int, bool) {
	if id, ok := testIDs["component:"+name]; ok {
		return id, true
	}
	d := defs()
	if d == nil {
		return 0, false
	}
	id, ok, err := d.GetComponentId(name)
	return id, err == nil && ok
}

func objID(name string) (int, bool) {
	if id, ok := testIDs["obj:"+name]; ok {
		return id, true
	}
	d := defs()
	if d == nil {
		return 0, false
	}
	id, ok, err := d.GetObjId(name)
	return id, err == nil && ok
}

// --- ports / availability / fares -------------------------------------

func portAt(loc game.Location) *destination {
	for _, dest := range destinations() {
		if dest.hasZone && loc.Z == dest.zoneLow.Z &&
			loc.X >= dest.zoneLow.X && loc.X <= dest.zoneHigh.X &&
			loc.Y >= dest.zoneLow.Y && loc.Y <= dest.zoneHigh.Y {
			return dest
		}
	}
	return nil
}

func meets(p *game.Player, n need) bool {
	value := 0
	if n.varp != "" {
		value = getVarp(p, n.varp)
	} else {
		value = getVarbit(p, n.varbit)
	}
	return value >= n.min && (!n.hasMax || value <= n.max)
}

// available is client script 9104.
func available(p *game.Player, port, dest *destination) bool {
	if dest == nil {
		return false
	}
	if ((port != nil && port.restricted) || dest.restricted) && getVarbit(p, sailingContentVarbit) != 1 {
		return false
	}
	r := rules[dest.slug]
	if r.never {
		return false
	}
	if port != nil {
		for _, slug := range r.notFrom {
			if slug == port.slug {
				return false
			}
		}
	}
	for _, n := range r.needs {
		if !meets(p, n) {
			return false
		}
	}
	return true
}

func wearingCharosRing(p *game.Player) bool {
	if p == nil || p.Equipment() == nil {
		return false
	}
	return p.Equipment().ItemAt(game.RingSlot).ID() == ringOfCharosAID
}

func questComplete(p *game.Player, key string) bool {
	req := &game.QuestStateRequest{Player: p, Key: key}
	emit("quest:is-complete", req)
	return req.Complete
}

func fareBetween(from, to string) (int, bool) {
	fare, ok := fares[from+"|"+to]
	return fare, ok
}

func fareFor(p *game.Player, port, dest *destination) (int, bool) {
	if port == nil || dest == nil {
		return 0, false
	}
	base, ok := fareBetween(port.name, dest.name)
	if !ok {
		return 0, false
	}
	multiplier := 1.0
	if wearingCharosRing(p) {
		multiplier /= 2
	}
	if !cabinFeverIncluded[port.name] && !cabinFeverIncluded[dest.name] && questComplete(p, cabinFeverQuest) {
		multiplier /= 2
	}
	return int(float64(base) * multiplier), true
}

func formatCoins(amount int) string {
	s := fmt.Sprintf("%d", amount)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ",")
	if neg {
		out = "-" + out
	}
	return out
}

// --- cargo refusal ------------------------------------------------------

func hasAny(p *game.Player, names []string) bool {
	if p == nil || p.Inventory() == nil {
		return false
	}
	for _, name := range names {
		if id, ok := objID(name); ok && p.Inventory().Contains(id) {
			return true
		}
	}
	return false
}

// refusalCarried: nil = condition not about cargo.
func refusalCarried(p *game.Player, text string) *bool {
	value := strings.ToLower(text)
	if strings.Contains(value, "does not have") {
		return nil
	}
	var carried bool
	switch {
	case strings.Contains(value, "ectoplasm"):
		carried = hasAny(p, []string{ectoBedsheetObj})
	case strings.Contains(value, "bedsheet"):
		carried = hasAny(p, []string{bedsheetObj})
	case strings.Contains(value, "rum"):
		carried = hasAny(p, rumObjs)
	default:
		return nil
	}
	return &carried
}

func carriesRefused(p *game.Player) bool {
	return hasAny(p, append(append([]string{}, rumObjs...), bedsheetObj, ectoBedsheetObj))
}

func findCondition(steps []definition.DialogueStep, test func(definition.DialogueStep) bool) *definition.DialogueStep {
	for i := range steps {
		step := &steps[i]
		if step.Type == "condition" && test(*step) {
			return step
		}
		if found := findCondition(step.Steps, test); found != nil {
			return found
		}
		for _, option := range step.Options {
			if found := findCondition(option.Steps, test); found != nil {
				return found
			}
		}
	}
	return nil
}

type traderRef struct {
	npc   *game.NPC
	npcID int
	name  string
}

func playCondition(p *game.Player, trader *traderRef, test func(definition.DialogueStep) bool) bool {
	req := &game.StartNamedRequest{
		Player: p,
		Select: func(steps []definition.DialogueStep) []definition.DialogueStep {
			if found := findCondition(steps, test); found != nil {
				return found.Steps
			}
			return nil
		},
	}
	if trader != nil {
		req.NPC, req.NPCID, req.HasNPCID = trader.npc, trader.npcID, true
		req.DefinitionName = trader.name
	}
	emit(plugins.NpcDialogueStartEventName, req)
	return req.Handled
}

func refuseCargo(p *game.Player, trader *traderRef) bool {
	if !carriesRefused(p) {
		return false
	}
	return playCondition(p, trader, func(step definition.DialogueStep) bool {
		carried := refusalCarried(p, step.Text)
		return carried != nil && *carried
	})
}

// --- state ---------------------------------------------------------------

type voyage struct {
	landing bool
	from    *destination
}

var (
	stateMu  sync.Mutex
	voyages  = map[*game.Player]*voyage{}
	traderOf = map[*game.Player]*traderRef{}
	reasked  = map[*game.Player]int64{}
)

func voyageOf(p *game.Player) *voyage {
	stateMu.Lock()
	defer stateMu.Unlock()
	return voyages[p]
}

func portOf(p *game.Player) *destination {
	if port := portAt(p.Location()); port != nil {
		return port
	}
	stateMu.Lock()
	trader := traderOf[p]
	stateMu.Unlock()
	if trader != nil && trader.npc != nil {
		return portAt(trader.npc.Location())
	}
	return nil
}

func attrInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func skipConfirmation(p *game.Player) bool {
	v, _ := p.GetAttribute(skipConfirmAttr).(bool)
	return v
}

func setSkipConfirmation(p *game.Player, skip bool) {
	p.SetAttribute(skipConfirmAttr, skip)
	if skip {
		setVarbit(p, confirmWarningVarbit, 1)
	} else {
		setVarbit(p, confirmWarningVarbit, 0)
	}
}

func setPreviousDestination(p *game.Player, dest *destination) {
	p.SetAttribute(previousDestAttr, dest.id)
	setVarbit(p, previousDestVarbit, dest.id)
}

// --- map -------------------------------------------------------------------

func mapID() (int, bool) { return interfaceID(mapInterfaceName) }

func openMap(p *game.Player) {
	if voyageOf(p) != nil {
		return
	}
	s := senderOf(p)
	if s == nil {
		return
	}
	setVarbit(p, sailingContentVarbit, 1)
	markers, _ := componentID(mapMarkersName)
	list, _ := componentID(sideListName)
	last := len(destinations())*slotsPerRow - 1
	s.SendClientScript(modalBgScript, game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	if id, ok := mapID(); ok {
		s.SendInterface(id)
	}
	if side, ok := interfaceID(sideInterface); ok {
		s.SendSubInterface(sideModal, side, sideModalType)
	}
	s.SendInterfaceFlagsRange(markers, 0, last, op1Flags)
	s.SendInterfaceFlagsRange(list, 0, last, op1Flags)
	task := game.NewTask(1, func(cycle int64) bool {
		if id, ok := mapID(); ok && p.GetInterfaceId() == id {
			setVarbit(p, busyVarbit, 1)
		}
		return true
	})
	task.Key = p
	schedule(task)
}

func closeMap(p *game.Player) {
	if s := senderOf(p); s != nil {
		s.CloseSubInterface(sideModal)
		s.SendInterfaceRemoval()
	}
}

func mapClosed(payload any) {
	ev, ok := payload.(*game.InterfaceClosedEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	if id, ok := mapID(); !ok || ev.InterfaceID != id {
		return
	}
	if s := senderOf(ev.Player); s != nil {
		s.CloseSubInterface(sideModal)
	}
	if voyageOf(ev.Player) == nil {
		setVarbit(ev.Player, busyVarbit, 0)
	}
}

// --- voyage ------------------------------------------------------------------

func sendFade(p *game.Player, out bool) {
	s := senderOf(p)
	if s == nil {
		return
	}
	s.SendSubInterface(overlayUID, fadeOverlay, 1)
	if out {
		s.SendClientScript(fadeScript, game.ClientScriptInt(0), game.ClientScriptInt(255), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(fadeCycles))
	} else {
		s.SendClientScript(fadeScript, game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(0), game.ClientScriptInt(255), game.ClientScriptInt(fadeCycles))
	}
}

func cancelVoyage(p *game.Player) {
	stateMu.Lock()
	_, ok := voyages[p]
	if ok {
		delete(voyages, p)
	}
	stateMu.Unlock()
	if !ok {
		return
	}
	setVarbit(p, minimapStateVarbit, 0)
	setVarbit(p, busyVarbit, 0)
	if s := senderOf(p); s != nil {
		s.CloseSubInterface(overlayUID)
	}
	if !p.IsDying() {
		if q := p.MovementQueue(); q != nil {
			q.SetBlockMovement(false)
		}
	}
}

func voyageInterrupted(p *game.Player, target game.Location) {
	if v := voyageOf(p); v != nil && !v.landing {
		cancelVoyage(p)
	}
}

func sail(p *game.Player, dest *destination, fare int, dontAskAgain bool) {
	if voyageOf(p) != nil || dest == nil || dest.deck == nil {
		return
	}
	port := portOf(p)
	if dest == port || !available(p, port, dest) {
		setVarbit(p, busyVarbit, 0)
		return
	}
	now, ok := fareFor(p, port, dest)
	if !ok {
		return
	}
	if now != fare {
		offerFare(p, dest, now, true)
		return
	}
	if p.Inventory().GetAmount(coinsID) < fare {
		offerFare(p, dest, fare, false)
		return
	}
	if !game.DestinationAllowed(p, *dest.deck, game.DefaultWildernessLevelLimit, "") {
		return
	}
	v := &voyage{from: port}
	stateMu.Lock()
	voyages[p] = v
	stateMu.Unlock()
	setPreviousDestination(p, dest)
	if dontAskAgain {
		setSkipConfirmation(p, true)
	}
	p.Inventory().DeleteNumber(coinsID, fare)
	// Phase 246: a paid fare counts lifetime.
	p.SetAttribute(voyagesAttr246, attr246(p, voyagesAttr246)+1)
	p.SetAttribute(coinsSpentAttr246, attr246(p, coinsSpentAttr246)+fare)
	p.Inventory().RefreshItems()
	if s := senderOf(p); s != nil {
		s.SendTypedGameMessage(protocol.ChatTypeSpam, fmt.Sprintf("You pay %s coins and sail to %s.", formatCoins(fare), dest.inlineName), "")
		s.SendJingle(sailJingle, 0)
	}
	sendFade(p, true)
	if q := p.MovementQueue(); q != nil {
		q.SetBlockMovement(true)
		q.Reset(true)
	}
	tick := 0
	task := game.NewTask(1, func(cycle int64) bool {
		if voyageOf(p) != v {
			return true
		}
		if !p.IsRegistered() {
			stateMu.Lock()
			delete(voyages, p)
			stateMu.Unlock()
			return true
		}
		if p.IsDying() {
			cancelVoyage(p)
			return true
		}
		tick++
		switch tick {
		case 1:
			setVarbit(p, minimapStateVarbit, minimapOff)
			setVarbit(p, busyVarbit, 1)
		case 3:
			v.landing = true
			game.MovePlayerTo(p, *dest.deck)
			v.landing = false
			// Phase 211: slug strings, not the destination
			// structs — slug is unexported, so the Karamja
			// diary's reflection read of From.Slug always
			// yielded "" and its shipyard task never fired.
			fromSlug := ""
			if v.from != nil {
				fromSlug = v.from.slug
			}
			emit("charter-ships:arrived", map[string]any{
				"player": p, "from": fromSlug, "to": dest.slug,
			})
		case 4:
			setVarbit(p, minimapStateVarbit, 0)
			setVarbit(p, busyVarbit, 0)
			if q := p.MovementQueue(); q != nil {
				q.SetBlockMovement(false)
			}
			sendFade(p, false)
		}
		if tick >= 6 {
			if s := senderOf(p); s != nil {
				s.CloseSubInterface(overlayUID)
			}
			stateMu.Lock()
			delete(voyages, p)
			stateMu.Unlock()
			return true
		}
		return false
	})
	task.Key = p
	task.OnStop = func() {
		if voyageOf(p) == v {
			cancelVoyage(p)
		}
	}
	schedule(task)
}

func offerFare(p *game.Player, dest *destination, fare int, reask bool) {
	cancel := func() { setVarbit(p, busyVarbit, 0) }
	chooseAgain := func() { openMap(p) }
	if p.Inventory().GetAmount(coinsID) < fare {
		prompt(p, fmt.Sprintf("Sailing to %s costs %s coins.", dest.name, formatCoins(fare)),
			"Choose again", chooseAgain, "Cancel", cancel)
		return
	}
	if !reask && skipConfirmation(p) {
		sail(p, dest, fare, false)
		return
	}
	if reask {
		stateMu.Lock()
		reasked[p] = cycle()
		stateMu.Unlock()
	}
	answer := func(dontAskAgain bool) {
		if reask {
			stateMu.Lock()
			at := reasked[p]
			stateMu.Unlock()
			if at == cycle() {
				offerFare(p, dest, fare, true)
				return
			}
		}
		sail(p, dest, fare, dontAskAgain)
	}
	prompt(p, fmt.Sprintf("Sail to %s for %s coins?", dest.name, formatCoins(fare)),
		"Yes.", func() { answer(false) },
		"Choose again.", chooseAgain,
		"Yes, and don't ask again.", func() { answer(true) },
		"Cancel.", cancel)
}

var crandorRe = regexp.MustCompile(`(?i)crandor`)

func choose(p *game.Player, dest *destination) bool {
	if voyageOf(p) != nil || dest == nil {
		return false
	}
	stateMu.Lock()
	trader := traderOf[p]
	stateMu.Unlock()
	port := portOf(p)
	if dest == port || !available(p, port, dest) {
		return false
	}
	if dest.slug == crandorSlug {
		closeMap(p)
		playCondition(p, trader, func(step definition.DialogueStep) bool { return crandorRe.MatchString(step.Text) })
		return true
	}
	fare, ok := fareFor(p, port, dest)
	if !ok {
		return false
	}
	closeMap(p)
	offerFare(p, dest, fare, false)
	return true
}

// --- handlers ------------------------------------------------------------------

func traderFromEvent(e *plugins.NpcInteractionEvent) *traderRef {
	return &traderRef{npc: e.NPC, npcID: e.NpcID, name: e.DefinitionName}
}

func charter(e *plugins.NpcInteractionEvent) bool {
	p := e.Player
	trader := traderFromEvent(e)
	if refuseCargo(p, trader) {
		return true
	}
	stateMu.Lock()
	traderOf[p] = trader
	stateMu.Unlock()
	openMap(p)
	return true
}

func openTradingPost(e *plugins.NpcInteractionEvent) bool {
	if pluginAPI == nil || pluginAPI.Core() == nil {
		return false
	}
	manager := pluginAPI.Core().ShopManager()
	if manager == nil {
		return false
	}
	return manager.Open(e.Player, tradingPostShopID, false)
}

func charterToLast(e *plugins.NpcInteractionEvent) bool {
	label := ""
	if e.ClickType >= 1 && e.ClickType <= len(e.Actions) {
		label = e.Actions[e.ClickType-1]
	}
	isTrader := false
	for _, name := range traders {
		if e.DefinitionName == name {
			isTrader = true
		}
	}
	if !isTrader || !strings.HasPrefix(label, charterToPrefix) {
		return false
	}
	e.Handled = true
	p := e.Player
	trader := traderFromEvent(e)
	if refuseCargo(p, trader) {
		return true
	}
	stateMu.Lock()
	traderOf[p] = trader
	stateMu.Unlock()
	previous, _ := attrInt(p.GetAttribute(previousDestAttr))
	var dest *destination
	for _, row := range destinations() {
		if row.id == previous && row.id != 0 {
			dest = row
		}
	}
	if dest != nil && dest == portAt(p.Location()) {
		req := &game.StartNamedRequest{
			Player: p, NPC: trader.npc, NPCID: trader.npcID, HasNPCID: true,
			DefinitionName: trader.name, Variant: currentPortVar, HasVariant: true, Exact: true,
		}
		emit(plugins.NpcDialogueStartEventName, req)
		if req.Handled {
			return true
		}
	}
	if !choose(p, dest) {
		openMap(p)
	}
	return true
}

func chooseOnMap(e *plugins.InterfaceActionClickEvent) bool {
	component := e.ButtonID
	if e.HasGroupID || e.HasChildID {
		component = (e.GroupID << 16) | e.ChildID
	}
	markers, _ := componentID(mapMarkersName)
	list, _ := componentID(sideListName)
	if component != markers && component != list {
		return false
	}
	e.Handled = true
	p := e.Player
	if id, ok := mapID(); !ok || p.GetInterfaceId() != id {
		return true
	}
	slot := -1
	if e.HasSlot {
		slot = e.Slot
	}
	rows := destinations()
	index := slot / slotsPerRow
	if slot < 0 || index >= len(rows) {
		return true
	}
	choose(p, rows[index])
	return true
}

func transcriptOpensMap(payload any) {
	ev, ok := payload.(*game.NpcDialogueActionEvent)
	if !ok || ev == nil || ev.Player == nil {
		return
	}
	isTrader := false
	for _, name := range traders {
		if ev.DefinitionName == name {
			isTrader = true
		}
	}
	if !isTrader {
		return
	}
	opens := (ev.Action == "open_interface" && ev.Target == "Charter ship") ||
		strings.Contains(strings.ToLower(ev.Text), "charter map")
	if !opens {
		return
	}
	ev.Handled = true
	ev.End = true
	p := ev.Player
	stateMu.Lock()
	traderOf[p] = &traderRef{npc: ev.NPC, npcID: ev.NPCID, name: ev.DefinitionName}
	stateMu.Unlock()
	task := game.NewTask(1, func(cycle int64) bool {
		if p.IsRegistered() {
			if s := senderOf(p); s != nil {
				if _, occupied := s.GetSubInterfaceAt(mainModal); !occupied {
					openMap(p)
				}
			}
		}
		return true
	})
	task.Key = p
	schedule(task)
}

func answerTranscriptCondition(e *plugins.NpcDialogueConditionEvent) *bool {
	if e == nil || e.Player == nil || e.Definition == nil {
		return nil
	}
	isTrader := false
	for _, name := range traders {
		if e.Definition.Name() == name {
			isTrader = true
		}
	}
	if !isTrader {
		return nil
	}
	value := strings.ToLower(e.Text)
	if value == "at the great conch" {
		port := portAt(e.Player.Location())
		answer := port != nil && port.slug == greatConchPort
		return &answer
	}
	if strings.Contains(value, "does not have") {
		answer := !carriesRefused(e.Player)
		return &answer
	}
	if strings.Contains(value, "crandor") {
		answer := false
		return &answer
	}
	return refusalCarried(e.Player, e.Text)
}

func confirmationSettingClicked(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	settingID, _ := attrInt(request["settingId"])
	if settingID != skipConfirmSetting {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil {
		return
	}
	request["handled"] = true
	setSkipConfirmation(p, !skipConfirmation(p))
}

func restore(e *plugins.PlayerLoginEvent) {
	p := e.Player
	if p == nil || p.IsPlayerBot() {
		return
	}
	previous, _ := attrInt(p.GetAttribute(previousDestAttr))
	setVarbit(p, previousDestVarbit, previous)
	if skipConfirmation(p) {
		setVarbit(p, confirmWarningVarbit, 1)
	}
}

var beforeTeleportOnce sync.Once

// Plugin is the registered CharterShips plugin.
var Plugin = plugins.Plugin{
	Name:        "CharterShips",
	Description: "Charter ship crew: pay a fare to sail between ports on the map, or trade with them, with Ring of Charos discounts and Sailing ports.",
	Members:     true,
	Register: func(api *plugins.Api) {
		pluginAPI = api
		api.PersistAttribute(previousDestAttr, 0)
		api.PersistAttribute(skipConfirmAttr, false)
		api.OnPlayerLogin(restore)
		api.OnCustomEvent("settings:setting-clicked", confirmationSettingClicked)
		beforeTeleportOnce.Do(func() { game.OnBeforeTeleport(voyageInterrupted) })
		api.OnNpcsInteraction(traders, map[string]plugins.NpcInteractionHandler{
			"Charter": charter,
			"Trade":   openTradingPost,
		})
		api.OnBeforeNpcInteraction(func(e *plugins.NpcInteractionEvent) { charterToLast(e) })
		api.OnInterfaceActionClick(func(e *plugins.InterfaceActionClickEvent) { chooseOnMap(e) })
		api.OnCustomEvent(game.InterfaceClosedEventName, mapClosed)
		api.OnCustomEvent(plugins.NpcDialogueActionEventName, transcriptOpensMap)
		api.OnNpcDialogueCondition(answerTranscriptCondition)
		registerCharterScoreboard246(api)
	},
}

func init() {
	plugins.Register(Plugin)
}
