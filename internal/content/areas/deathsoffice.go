package areas

import (
	"encoding/json"
	"fmt"
	"sync"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// DeathsOffice (Phase 124): port of plugins/areas/
// DeathsOffice.plugin.js + deathsoffice/*.js (Common, Instance,
// Entrances, Death, Retrieval, Coffer, Tutorial) and
// data/deaths-office.json, transcribed to Go literals below; no
// verbatim JSON import. The Death's Domain entrances, a private
// templated copy of the office per visit with its own Death,
// Death's dialogue (grave greeting, early collection, grave
// style picker), the item-retrieval interface, Death's Coffer,
// the first-death tutorial, the drop confirmation and the
// login-inside return.
//
// Death storage is the Gravestones plugin's upstream, reached
// through gravestones:* custom events; Go has no Gravestones
// port yet, so this file speaks the upstream event contract
// with map[string]any payloads and fails closed while nobody
// answers: state reads as no grave, an empty office, a zero
// Coffer, the basic style, not in the tutorial, and
// "answered": false. Fees and Coffer adjustments are refused
// (the cannot-pay / coffer-full messages, nothing taken), and
// the Angel style is not sold (coins are never taken for a
// style nobody recorded). A future Gravestones port answers:
//
//	gravestones:state        {player} -> sets answered, grave
//	                         (nil or {officeFee}), office
//	                         ([]any of nil or {id, amount, fee,
//	                         meta}), coffer, style, metDeath,
//	                         inTutorial, ironman
//	gravestones:pay-fee      {player, amount, office: true} ->
//	                         sets source and message
//	gravestones:coffer-adjust {player, amount} -> sets ok
//	gravestones:office-take  {player, slot, count} -> sets taken
//	                         (and moves the items)
//	gravestones:expire, gravestones:set-style {player, style},
//	gravestones:met-death, gravestones:tutorial-end {player}
//	gravestones:first-grave  {player} -> this plugin sets
//	                         accepted (the tutorial arrival)
//
// and other plugins may use deaths-office:enter {player,
// entered}, deaths-office:exit {player, destination} (may
// replace destination), deaths-office:left {player,
// destination}, deaths-office:greet {player, context, handled},
// deaths-office:collect {player, handled} and
// deaths-office:talk {player, steps, then, handled}, as
// upstream.
//
// Named gaps: no Gravestones producer (above); the area's
// getName "Death's Office" and allowSummonPet false have no Go
// area seam (the copy is named TemplatedInstanceArea and pets
// are not barred); Rest in Peace rides the area MusicTrackHook
// instead of a one-shot sendSong; Death is pinned with scripted
// movement instead of a wander radius of 0 (the spawn seam has
// no radius); dropped items carry no private-area reference in
// Go, so a put-down stack is owner-only ground loot at the
// copy's tile rather than dying with the copy; examine sends
// the cache examine text without the price line; item values
// read the cache price (the item-prices overlay is not
// reachable from here). Upstream's own gaps stay: the death
// animation picker is unbuilt (changeDeath stops at the
// question) and the Coffer camera turn is missing.

// ---------------------------------------------------------------- data
// data/deaths-office.json, transcribed. Tiles are the office's
// own (static) coordinates; the instance copies cache map
// chunks x 3160-3191, y 5720-5735, planes 0-1.

const (
	deathsSrcChunkX    = 395
	deathsSrcChunkY    = 715
	deathsWidthChunks  = 4
	deathsHeightChunks = 2
	deathsPlanes       = 2
	deathsChunk        = 8
)

var (
	deathsTile         = game.Location{X: 3179, Y: 5726, Z: 0}
	deathsFace         = 6 // south, as captured
	deathsArrival      = game.Location{X: 3171, Y: 5726, Z: 0}
	deathsLoginArrival = game.Location{X: 3173, Y: 5726, Z: 0}
	deathsDesk         = game.Location{X: 3176, Y: 5726, Z: 0}
)

type deathsEntrance struct {
	loc   string // gameval
	place string
	exit  game.Location
}

// Entrances: each Death's Domain loc and where the exit portal
// puts a player who came in through it. Lumbridge and Civitas
// from captures, Ferox Enclave from the Wiki, the rest the tile
// in front of the loc (UNVERIFIED upstream).
var deathsEntrances = []deathsEntrance{
	{"death_office_access_grave", "Lumbridge", game.Location{X: 3238, Y: 3194, Z: 0}},
	{"civitas_death_entrance", "Civitas illa Fortis", game.Location{X: 1653, Y: 3135, Z: 0}},
	{"wildhub_death_entrance", "Ferox Enclave", game.Location{X: 3126, Y: 3629, Z: 0}},
	{"death_office_access_coffin", "Edgeville", game.Location{X: 3096, Y: 3475, Z: 0}},
	{"death_office_access_browngrave", "Seers' Village", game.Location{X: 2715, Y: 3466, Z: 0}},
	{"death_office_access_prif", "Prifddinas", game.Location{X: 3256, Y: 6118, Z: 0}},
	{"kourend_death_entrance", "Kourend", game.Location{X: 1622, Y: 3663, Z: 0}},
	{"death_office_access_whitecoffin", "Falador", game.Location{X: 2976, Y: 9737, Z: 0}},
}

const (
	deathsEntranceAttr = "deaths-office:entrance"
	deathsInsideAttr   = "deaths-office:inside"
	deathsHeardAttr    = "deaths-office:tutorial-heard"

	deathsKneel      = 827 // human_pickupfloor
	deathsKneelDelay = 20

	deathsRestInPeace       = 679
	deathsPortalTicks       = 2
	deathsDeskWalkTicks     = 10
	deathsWalkAfterMove     = 2
	deathsDropQuestion      = "Are you sure you want to put that down here?<br>If you leave, it'll be lost."
	deathsDeskRange         = 3
	deathsAngelPrice        = 200000
	deathsCoins             = 995
	deathsStyleBasic        = 0
	deathsStyleAngel        = 1
	deathsSelect            = "Select an option"
	deathsStylePickerGroup  = 140 // graphical_multi
	deathsStylePickerTitle  = 4
	deathsStylePickerBasic  = 2
	deathsStylePickerAngel  = 3
	deathsStylePickerBasicP = 5
	deathsStylePickerAngelP = 6
	deathsStyleBasicObj     = "sirens_tome"
	deathsStyleAngelObj     = "osb7_comb"

	deathsOfficeInv   = 636
	deathsOfficeSlots = 120
	deathsExamineOp   = 10

	deathsCreditPercent  = 105
	deathsMinCredit      = 10000
	deathsMaxCredit      = 2100000000
	deathsMaxCoffer      = 2147483647
	deathsBlankObj       = 6512
	deathsDisplayZoom    = 400
	deathsInventoryInv   = 93
	deathsInventorySlots = 28
	deathsSacrificeSound = 1595
	deathsPortalShrink   = "poh_portal_shrinkunshrinkloop"
	deathsPortalLoop     = "poh_portal_loop"
	deathsPortalLoopWait = 3

	deathsTopicGravestones = 1
	deathsTopicFees        = 2
	deathsTopicTimer       = 4
	deathsTopicKeptOnDeath = 8
	deathsAllTopics        = deathsTopicGravestones | deathsTopicFees |
		deathsTopicTimer | deathsTopicKeptOnDeath
	deathsIntroduced     = 16
	deathsSidebuttonSw   = 915
	deathsWornTab        = 4
	deathsSpeakDelay     = 2
	deathsGravestoneObj  = "sirens_tome"
	deathsPaymentSound   = 2115
	deathsPaymentDelay   = 10
	deathsPortalModel    = 39504
	deathsPortalColour   = 4128927
	deathsPortalSound    = 3952
	deathsScriptPortal   = 2893 // overlay_portal
	deathsScriptPortalRm = 2894 // overlay_portal_remove
	deathsScriptModal    = 2524 // toplevel_mainmodal_open
	deathsScriptModalBg  = 917
	deathsScriptInvInit  = 149 // interface_inv_init
	deathsOverlay        = 1
	deathsModal          = 0
	deathsOp1            = 1 << 1
	deathsOp10           = 1 << 10
	deathsLineWidth      = 53
)

var deathsEntranceNames = []string{"Death's Domain", "Death's domain"}
var deathsBondObjs = []string{"osrs_bond", "osrs_bond_untradeable"}

// Component gamevals (Common COMPONENT_NAMES).
var deathsComponents = map[string]string{
	"officeItems":       "death_office:items",
	"officeTake1":       "death_office:1",
	"officeTake5":       "death_office:5",
	"officeTakeX":       "death_office:x",
	"officeTakeAll":     "death_office:all",
	"officeTakeEvery":   "death_office:takeall",
	"portalBackground":  "overlay_portal:background",
	"portalForeground":  "overlay_portal:foreground",
	"overlayAtmosphere": "toplevel_osrs_stretch:overlay_atmosphere",
	"mainModal":         "toplevel_osrs_stretch:mainmodal",
	"sideModal":         "toplevel_osrs_stretch:sidemodal",
	"cofferDisplay":     "death_coffer:display",
	"cofferPortal":      "death_coffer:portal",
	"coffer1":           "death_coffer:1",
	"coffer5":           "death_coffer:5",
	"cofferX":           "death_coffer:x",
	"cofferAll":         "death_coffer:all",
	"cofferConfirm":     "death_coffer:confirm",
	"cofferSideItems":   "death_coffer_side:items",
}

// Chathead moods; the animation's 1-4 is the line count.
var deathsMoods = map[string]int{
	"neutral": 588, "happy": 567, "quiz": 554, "bored": 562,
	"shifty": 592, "laugh": 605, "sad": 610, "angry": 614,
}

var deathsMessages = struct {
	empty, noSpace, cannotPay, ultimate, untradeable, cheap, full string
}{
	empty:       "There's nothing here to take.",
	noSpace:     "You don't have enough inventory space.",
	cannotPay:   "You don't have enough coins with you or in your bank to pay the fee.",
	ultimate:    "Ultimate Iron Men do not use gravestones like other players do, by the way, so they are not invited to sacrifice items to Death's Coffer to pay the fees.",
	untradeable: "You cannot trade that item to Death.",
	cheap:       "Death will not accept items worth less than 10,000 coins per <col=ef1020>individual item</col>.",
	full:        "The coffer is too full to accommodate that.",
}

// ---------------------------------------------------------------- context

// deathsOfficeCtx is this plugin's own state: the shared areas
// state cannot grow fields from a new file, so sessions and the
// tutorial/picker sets live here (batch4a precedent).
// Production uses deathsOfficeShared (its embedded state is
// pointed at shared by the attach func); tests build isolated
// contexts with id/item overrides standing in for the cache.
type deathsOfficeCtx struct {
	*state

	mu       sync.Mutex
	sessions map[*game.Player]*deathsSession
	picking  map[*game.Player]bool
	arriving map[*game.Player]bool
	// entrances is entrance loc id -> row, resolved from the
	// cache at attach (and lazily at click while empty).
	entrances map[int]deathsEntrance

	// Test seams; nil in production.
	idOverrides  map[string]int // "loc:name" / "obj:name" / "npc:name" / "component:name" / "varp:name" / "seq:name"
	itemOverride func(id int) (price int, tradeable bool, unnoted int, ok bool)
}

var deathsOfficeShared = &deathsOfficeCtx{
	sessions:  map[*game.Player]*deathsSession{},
	picking:   map[*game.Player]bool{},
	arriving:  map[*game.Player]bool{},
	entrances: map[int]deathsEntrance{},
}

func newDeathsOfficeCtx(s *state) *deathsOfficeCtx {
	return &deathsOfficeCtx{
		state:     s,
		sessions:  map[*game.Player]*deathsSession{},
		picking:   map[*game.Player]bool{},
		arriving:  map[*game.Player]bool{},
		entrances: map[int]deathsEntrance{},
	}
}

// deathsSender is the session surface the office drives.
type deathsSender interface {
	SendSoundEffect(soundID, loopType, delay, volume int)
	SendInterfaceRemoval()
	SendEnterAmountPrompt(title string)
	SendVarp(id, value int)
	GetVarp(id int) int
	MountSubInterface(targetUID, groupID, typ int) *session.SubInterfaceMount
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendInterfaceFlagsRange(componentID, fromSlot, toSlot, flags int)
	SendInventory(inventoryID, capacity int, slots []protocol.ItemSlot)
	IsSubInterfaceOpen(groupID int) bool
	CloseInterface(groupID int)
	SendChatboxInterface(groupID int, unclamp bool)
	SendString(text string, uid int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendInterfaceAnimation(uid, animationID int)
}

func deathsSenderOf(p *game.Player) deathsSender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(deathsSender)
	return s
}

// ---------------------------------------------------------------- id resolution

func (c *deathsOfficeCtx) override(kind, name string) (int, bool) {
	if c.idOverrides == nil {
		return -1, false
	}
	id, ok := c.idOverrides[kind+":"+name]
	return id, ok
}

func (c *deathsOfficeCtx) locIDOf(name string) int {
	if id, ok := c.override("loc", name); ok {
		return id
	}
	return c.locID(name)
}

func (c *deathsOfficeCtx) objIDOf(name string) int {
	if id, ok := c.override("obj", name); ok {
		return id
	}
	return c.objID(name)
}

func (c *deathsOfficeCtx) npcIDOf(name string) int {
	if id, ok := c.override("npc", name); ok {
		return id
	}
	return c.npcID(name)
}

func (c *deathsOfficeCtx) componentOf(key string) int {
	name := deathsComponents[key]
	if id, ok := c.override("component", name); ok {
		return id
	}
	return c.componentID(name)
}

// interfaceOf is the group id of a component (upstream
// COMPONENT.x >>> 16); -1 when unresolved.
func (c *deathsOfficeCtx) interfaceOf(key string) int {
	uid := c.componentOf(key)
	if uid < 0 {
		return -1
	}
	return uid >> 16
}

func (c *deathsOfficeCtx) varpOf(name string) int {
	if id, ok := c.override("varp", name); ok {
		return id
	}
	if c.defs == nil {
		return -1
	}
	if id, ok, err := c.defs.GetVarpId(name); err == nil && ok {
		return id
	}
	return -1
}

func (c *deathsOfficeCtx) seqIDOf(name string) int {
	if id, ok := c.override("seq", name); ok {
		return id
	}
	return c.seqID(name)
}

func (c *deathsOfficeCtx) deathNPCID() int { return c.npcIDOf("death_office_death") }

func (c *deathsOfficeCtx) sound(p *game.Player, id, delay int) {
	if snd := deathsSenderOf(p); snd != nil {
		snd.SendSoundEffect(id, 1, delay, 255)
	}
}

func deathsFormatCoins(amount int64) string { return groupThousands(int(amount)) }

// ---------------------------------------------------------------- death storage

type deathsOfficeEntry struct {
	id     int
	amount int
	fee    int64
	meta   map[string]json.RawMessage
}

type deathsStorage struct {
	answered   bool
	hasGrave   bool
	officeFee  int64
	office     []*deathsOfficeEntry // nil slots stay empty
	coffer     int64
	style      int
	metDeath   bool
	inTutorial bool
	ironman    string
}

func deathsPayloadInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	}
	return 0, false
}

func deathsPayloadBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// storage asks the Gravestones plugin for the player's death
// storage (gravestones:state). Unanswered, it is the zero
// storage: no grave, empty office, empty Coffer, basic style.
func (c *deathsOfficeCtx) storage(p *game.Player) deathsStorage {
	query := map[string]any{"player": p}
	c.emitEvent("gravestones:state", query)
	out := deathsStorage{
		answered:   deathsPayloadBool(query["answered"]),
		metDeath:   deathsPayloadBool(query["metDeath"]),
		inTutorial: deathsPayloadBool(query["inTutorial"]),
	}
	if s, ok := query["ironman"].(string); ok {
		out.ironman = s
	}
	if n, ok := deathsPayloadInt(query["coffer"]); ok {
		out.coffer = n
	}
	if n, ok := deathsPayloadInt(query["style"]); ok {
		out.style = int(n)
	}
	switch grave := query["grave"].(type) {
	case map[string]any:
		out.hasGrave = true
		out.officeFee, _ = deathsPayloadInt(grave["officeFee"])
	case bool:
		out.hasGrave = grave
	}
	out.office = deathsParseOffice(query["office"])
	return out
}

func deathsParseOffice(v any) []*deathsOfficeEntry {
	var rows []any
	switch list := v.(type) {
	case []any:
		rows = list
	case []map[string]any:
		for _, row := range list {
			if row == nil {
				rows = append(rows, nil)
			} else {
				rows = append(rows, row)
			}
		}
	default:
		return nil
	}
	office := make([]*deathsOfficeEntry, len(rows))
	for slot, row := range rows {
		entry, ok := row.(map[string]any)
		if !ok || entry == nil {
			continue
		}
		id, _ := deathsPayloadInt(entry["id"])
		amount, _ := deathsPayloadInt(entry["amount"])
		fee, _ := deathsPayloadInt(entry["fee"])
		parsed := &deathsOfficeEntry{id: int(id), amount: int(amount), fee: fee}
		if meta, ok := entry["meta"].(map[string]json.RawMessage); ok {
			parsed.meta = meta
		}
		office[slot] = parsed
	}
	return office
}

func (s deathsStorage) entryAt(slot int) *deathsOfficeEntry {
	if slot < 0 || slot >= len(s.office) {
		return nil
	}
	return s.office[slot]
}

// payFee asks Gravestones to take a fee (gravestones:pay-fee);
// ok with the payment message, or refused.
func (c *deathsOfficeCtx) payFee(p *game.Player, amount int64) (string, bool) {
	request := map[string]any{
		"player": p, "amount": amount, "office": true,
		"source": nil, "message": nil,
	}
	c.emitEvent("gravestones:pay-fee", request)
	source, _ := request["source"].(string)
	if source == "" {
		return "", false
	}
	message, _ := request["message"].(string)
	return message, true
}

func (c *deathsOfficeCtx) adjustCoffer(p *game.Player, amount int64) bool {
	request := map[string]any{"player": p, "amount": amount, "ok": false}
	c.emitEvent("gravestones:coffer-adjust", request)
	return deathsPayloadBool(request["ok"])
}

func (c *deathsOfficeCtx) officeTake(p *game.Player, slot, count int) int {
	request := map[string]any{
		"player": p, "slot": slot, "count": count, "taken": 0,
	}
	c.emitEvent("gravestones:office-take", request)
	taken, _ := deathsPayloadInt(request["taken"])
	return int(taken)
}

// ---------------------------------------------------------------- dialogue

type deathsStep struct {
	kind   string // "npc", "player", "statement", "item"
	mood   string
	text   string
	itemID int
}

func deathsNPC(text, mood string) deathsStep {
	return deathsStep{kind: "npc", text: text, mood: mood}
}

func deathsPlayer(text, mood string) deathsStep {
	return deathsStep{kind: "player", text: text, mood: mood}
}

func deathsStatement(text string) deathsStep {
	return deathsStep{kind: "statement", text: text}
}

func deathsItem(itemID int, text string) deathsStep {
	return deathsStep{kind: "item", text: text, itemID: itemID}
}

// moodAnim is the chathead animation for a mood and line: the
// mood base plus the wrapped line count (1-4) minus one.
func deathsMoodAnim(mood, text string) int {
	base, ok := deathsMoods[mood]
	if !ok {
		base = deathsMoods["neutral"]
	}
	lines := len(game.WrapDialogueText(text, deathsLineWidth))
	return base + min(4, max(1, lines)) - 1
}

// talk plays steps in the chatbox, then then (an options
// prompt, an interface). An action only ever ends a chain.
func (c *deathsOfficeCtx) talk(p *game.Player, steps []deathsStep, then func()) {
	if p == nil || p.GetDialogueManager() == nil {
		return
	}
	chain := game.NewDialogueChainBuilder()
	for i, step := range steps {
		switch step.kind {
		case "player":
			d := game.NewPlayerDialogue(i, step.text)
			d.WithExpression(game.DialogueExpression(deathsMoodAnim(step.mood, step.text)))
			chain.Add(d)
		case "statement":
			chain.Add(game.NewStatementDialogue(i, step.text))
		case "item":
			chain.Add(game.NewItemStatementDialogue(i, step.itemID, step.text))
		default:
			d := game.NewNpcDialogue(i, c.deathNPCID(), step.text)
			d.WithExpression(game.DialogueExpression(deathsMoodAnim(step.mood, step.text)))
			chain.Add(d)
		}
	}
	if then != nil {
		chain.Add(game.NewActionDialogue(len(steps), game.DialogueActionFunc(then)))
	} else {
		chain.Add(game.NewEndDialogue(len(steps)))
	}
	p.GetDialogueManager().StartDialogues(chain)
}

type deathsOption struct {
	label string
	run   func()
}

// choose is the chatmenu prompt (sendMultiChatboxPrompt).
func (c *deathsOfficeCtx) choose(p *game.Player, title string, options ...deathsOption) {
	if c.prompt == nil {
		return
	}
	pairs := make([]any, 0, len(options)*2)
	for _, option := range options {
		run := option.run
		pairs = append(pairs, option.label, plugins.PromptCallback(
			func(*game.Player, int, string) { run() }))
	}
	c.prompt(p, title, pairs...)
}

// ---------------------------------------------------------------- instance

// deathsSession is one visit: the player's private copy of the
// office and its Death.
type deathsSession struct {
	ctx       *deathsOfficeCtx
	player    *game.Player
	area      *game.TemplatedInstanceArea
	death     *game.NPC
	dropAsked bool
	ended     bool
}

// tile is the copy's tile for one of the office's own.
func (s *deathsSession) tile(at game.Location) game.Location {
	return s.area.Tile(at.X-deathsSrcChunkX*deathsChunk,
		at.Y-deathsSrcChunkY*deathsChunk, at.Z)
}

func (c *deathsOfficeCtx) sessionOf(p *game.Player) *deathsSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions[p]
}

func (c *deathsOfficeCtx) inOffice(p *game.Player) bool {
	return c.sessionOf(p) != nil
}

// deathOf is the player's Death, when they are in their office.
func (c *deathsOfficeCtx) deathOf(p *game.Player) *game.NPC {
	if s := c.sessionOf(p); s != nil {
		return s.death
	}
	return nil
}

func (s *deathsSession) spawnDeath() {
	c := s.ctx
	id := c.deathNPCID()
	if id < 0 || c.spawnNPC == nil {
		return
	}
	npc := c.spawnNPC(id, s.tile(deathsTile), s.player)
	if npc == nil {
		return
	}
	npc.SetSkipDefaultRespawn(true)
	npc.SetFace(game.Direction(deathsFace))
	// Upstream spawns with wanderRadius 0; the Go spawn seam
	// has no radius, so scripted movement pins him instead.
	npc.SetScriptedMovement(true)
	s.area.Add(npc)
	s.death = npc
}

// end ends the visit. Leaving (not logging out) clears the
// inside flag and runs the tutorial's leaving hook; Death and
// anything put down go with the copy.
func (s *deathsSession) end(left bool) {
	if s.ended {
		return
	}
	s.ended = true
	c := s.ctx
	c.mu.Lock()
	if c.sessions[s.player] == s {
		delete(c.sessions, s.player)
	}
	c.mu.Unlock()
	if left {
		s.player.SetAttribute(deathsInsideAttr, nil)
		c.leftOffice(s.player)
	}
	if !s.area.Destroyed() {
		for _, entity := range s.area.Entities() {
			npc := entity.AsNPC()
			if npc == nil {
				continue
			}
			s.area.Detach(entity)
			if c.removeNPC != nil {
				c.removeNPC(npc)
			}
		}
		s.area.Destroy()
	}
}

// portalOverlay opens the portal's swirl over the game screen
// and plays its sound on the click's tick.
func (c *deathsOfficeCtx) portalOverlay(p *game.Player) {
	snd := deathsSenderOf(p)
	if snd == nil {
		return
	}
	background := c.componentOf("portalBackground")
	foreground := c.componentOf("portalForeground")
	snd.MountSubInterfaceWithOptions(c.componentOf("overlayAtmosphere"),
		c.interfaceOf("portalBackground"), deathsOverlay,
		protocol.WidgetOpenSubOptions{PostScripts: []protocol.WidgetScript{{
			ScriptID: deathsScriptPortal,
			Args: []protocol.ScriptArg{
				protocol.ScriptArgInt(background),
				protocol.ScriptArgInt(foreground),
				protocol.ScriptArgInt(deathsPortalModel),
				protocol.ScriptArgInt(deathsPortalColour),
				protocol.ScriptArgInt(-1),
				protocol.ScriptArgInt(-1),
			},
		}}})
	c.sound(p, deathsPortalSound, 0)
}

// throughPortal is the portal's swirl, move two ticks later,
// then the swirl clearing and the overlay closing a tick after.
func (c *deathsOfficeCtx) throughPortal(p *game.Player, move func()) {
	c.portalOverlay(p)
	if queue := p.MovementQueue(); queue != nil {
		queue.Reset(true)
	}
	c.after(deathsPortalTicks, func() {
		move()
		if snd := deathsSenderOf(p); snd != nil {
			snd.SendInterfaceScriptWithArgs(deathsScriptPortalRm,
				game.ClientScriptInt(c.componentOf("portalBackground")),
				game.ClientScriptInt(c.componentOf("portalForeground")),
				game.ClientScriptInt(-1), game.ClientScriptInt(-1))
			c.after(1, func() {
				if snd := deathsSenderOf(p); snd != nil {
					snd.CloseInterface(c.interfaceOf("portalBackground"))
				}
			})
		}
	})
}

// enter moves the player into a new copy of the office at
// arrival (an office tile), facing Death. Nil when no instance
// slot is free (the player stays where they are).
func (c *deathsOfficeCtx) enter(p *game.Player, arrival game.Location) (s *deathsSession) {
	if old := c.sessionOf(p); old != nil {
		old.end(true)
	}
	defer func() {
		if recover() != nil {
			s = nil
		}
	}()
	area := game.NewTemplatedInstanceArea(deathsWidthChunks, deathsHeightChunks)
	s = &deathsSession{ctx: c, player: p, area: area}
	for plane := 0; plane < deathsPlanes; plane++ {
		for cx := 0; cx < deathsWidthChunks; cx++ {
			for cy := 0; cy < deathsHeightChunks; cy++ {
				area.SetChunk(plane, cx, cy, &game.TemplateChunk{
					SourceChunkX: deathsSrcChunkX + cx,
					SourceChunkY: deathsSrcChunkY + cy,
					SourcePlane:  plane,
					Rotation:     0,
				})
			}
		}
	}
	// Rest in Peace while inside (upstream sends the song on
	// entry; the area hook is the Go form).
	area.MusicTrackHook = func(*game.Player) (int, bool) {
		return deathsRestInPeace, true
	}
	// Leaving by any route ends the copy. Logging out keeps
	// the player "inside", at the office's own tile, so the
	// next login builds a new copy around them.
	prev := area.PostLeaveHook
	area.PostLeaveHook = func(actor game.AreaActor, logout bool) {
		if actor != nil && actor.AsPlayer() == p && c.sessionOf(p) == s {
			if logout {
				p.SetLocation(deathsLoginArrival)
			}
			s.end(!logout)
		}
		if prev != nil {
			prev(actor, logout)
		}
	}
	c.mu.Lock()
	c.sessions[p] = s
	c.mu.Unlock()
	s.spawnDeath()
	area.Enter(p)
	game.MovePlayerTo(p, s.tile(arrival))
	if s.death != nil {
		at := s.death.Location()
		p.SetPositionToFace(&at)
	}
	p.SetAttribute(deathsInsideAttr, true)
	return s
}

// approachDesk walks the player to the tile in front of
// Death's desk, as a click there would, then atDesk (his
// greeting) on arrival. The walk starts once the teleport's
// movement reset has gone through (two ticks after the move
// in); walking elsewhere first cancels the greeting.
func (c *deathsOfficeCtx) approachDesk(p *game.Player, atDesk func()) {
	s := c.sessionOf(p)
	if s == nil {
		return
	}
	desk := s.tile(deathsDesk)
	ticks := 0
	var arrived func()
	arrived = func() {
		if c.sessionOf(p) != s {
			return
		}
		here := p.Location()
		if here.X == desk.X && here.Y == desk.Y {
			if s.death != nil {
				at := s.death.Location()
				p.SetPositionToFace(&at)
			}
			atDesk()
			return
		}
		ticks++
		if ticks <= deathsDeskWalkTicks && p.MovementQueue() != nil &&
			p.MovementQueue().IsMoving() {
			c.after(1, arrived)
		}
	}
	c.after(deathsWalkAfterMove, func() {
		if c.sessionOf(p) != s {
			return
		}
		if queue := p.MovementQueue(); queue != nil {
			queue.RequestWalk(desk, nil)
		}
		c.after(1, arrived)
	})
}

// leave leaves the office for destination (a world tile),
// ending the copy.
func (c *deathsOfficeCtx) leave(p *game.Player, destination game.Location) {
	s := c.sessionOf(p)
	if s != nil && !s.area.Destroyed() {
		s.area.Leave(p, false) // postLeave ends the session
	}
	game.MovePlayerTo(p, destination)
	if s != nil {
		s.end(true)
	}
}

// loginInside: logged in inside, a new copy, the walk to the
// desk, and Death speaks again.
func (c *deathsOfficeCtx) loginInside(p *game.Player) {
	if !attrBool(p, deathsInsideAttr) || c.inOffice(p) {
		return
	}
	c.enterAtLogin(p)
}

func (c *deathsOfficeCtx) enterAtLogin(p *game.Player) {
	if c.enter(p, deathsLoginArrival) == nil {
		return
	}
	c.approachDesk(p, func() {
		c.greet(p, map[string]any{"login": true})
	})
}

// enterRequest is deaths-office:enter {player}: another plugin
// puts the player in the office, arriving as a login inside
// does (a Hardcore character starting out). Sets entered.
func (c *deathsOfficeCtx) enterRequest(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || deathsPayloadBool(request["entered"]) {
		return
	}
	request["entered"] = true
	// Already inside (a login inside re-entered it): one
	// copy, one greeting.
	if c.inOffice(p) {
		return
	}
	c.enterAtLogin(p)
}

// dropItem asks before the first drop of a visit; once the
// player puts something down, later drops don't ask.
func (c *deathsOfficeCtx) dropItem(event *plugins.ItemDropEvent) {
	s := c.sessionOf(event.Player)
	if s == nil || s.dropAsked {
		return
	}
	event.Handled = true
	p, slot, itemID := event.Player, event.Slot, event.ItemID
	c.talk(p, []deathsStep{deathsStatement(deathsDropQuestion)}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"Put it down.", func() { c.putDown(p, slot, itemID) }},
			deathsOption{"Don't put it down.", func() {}},
		)
	})
}

func (c *deathsOfficeCtx) putDown(p *game.Player, slot, itemID int) {
	s := c.sessionOf(p)
	items := p.Inventory().Items()
	if s == nil || slot < 0 || slot >= len(items) || items[slot].ID() != itemID {
		return
	}
	item := items[slot].Clone()
	s.dropAsked = true
	if manager := c.groundManager(); manager != nil {
		meta := map[string]any{}
		for key, raw := range item.Meta() {
			meta[key] = raw
		}
		manager.Register(game.NewItemOnGround(
			game.GroundItemSeenByPlayer, p.Username, p.Location(),
			item.ID(), item.Amount(), meta, true, -1, false, nil))
	}
	p.Inventory().SetItem(slot, game.NewItem(-1, 0))
	p.Inventory().RefreshItems()
	game.SendSound(p, game.SoundDropItem)
}

// ---------------------------------------------------------------- entrances

func (c *deathsOfficeCtx) loadEntrances() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entrances = map[int]deathsEntrance{}
	for _, row := range deathsEntrances {
		if id := c.locIDOf(row.loc); id >= 0 {
			c.entrances[id] = row
		}
	}
}

func (c *deathsOfficeCtx) entranceRow(objectID int) (deathsEntrance, bool) {
	c.mu.Lock()
	row, ok := c.entrances[objectID]
	empty := len(c.entrances) == 0
	c.mu.Unlock()
	if !ok && empty {
		c.loadEntrances()
		c.mu.Lock()
		row, ok = c.entrances[objectID]
		c.mu.Unlock()
	}
	return row, ok
}

// exitOf is where the exit portal puts the player: outside the
// entrance they came in by, else the first entrance's exit.
func (c *deathsOfficeCtx) exitOf(p *game.Player) game.Location {
	loc, _ := p.GetAttribute(deathsEntranceAttr).(string)
	for _, row := range deathsEntrances {
		if row.loc == loc {
			return row.exit
		}
	}
	return deathsEntrances[0].exit
}

// destinationOf is the portal's destination, once the tutorial
// override and any game mode (deaths-office:exit) have had
// their say.
func (c *deathsOfficeCtx) destinationOf(p *game.Player) game.Location {
	destination := c.exitOf(p)
	if override, ok := c.exitAfterTutorial(p); ok {
		destination = override
	}
	query := map[string]any{"player": p, "destination": destination}
	c.emitEvent("deaths-office:exit", query)
	if changed, ok := query["destination"].(game.Location); ok {
		destination = changed
	}
	return destination
}

func (c *deathsOfficeCtx) enterOffice(event *plugins.ObjectInteractionEvent) bool {
	row, ok := c.entranceRow(event.ObjectID)
	if !ok {
		return false
	}
	p := event.Player
	p.SetAttribute(deathsEntranceAttr, row.loc)
	p.PerformAnimation(deathsKneel, deathsKneelDelay)
	c.throughPortal(p, func() {
		if c.enter(p, deathsArrival) == nil {
			return
		}
		c.approachDesk(p, func() {
			c.greet(p, map[string]any{"arrived": true})
		})
	})
	return true
}

func (c *deathsOfficeCtx) useExitPortal(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	if !c.inOffice(p) {
		return false
	}
	if c.keepInOffice(p) {
		return true
	}
	destination := c.destinationOf(p)
	c.throughPortal(p, func() {
		c.leave(p, destination)
		p.SetAttribute(deathsEntranceAttr, nil)
		c.emitEvent("deaths-office:left", map[string]any{
			"player": p, "destination": destination,
		})
	})
	return true
}

// ---------------------------------------------------------------- Death

// greet is Talk-to, or Death speaking when the player reaches
// his desk. context says why: {talk}, {login} (logged in
// inside) or {arrived} (came through an entrance). A game mode
// with a conversation of its own answers deaths-office:greet
// {player, context, handled} first.
func (c *deathsOfficeCtx) greet(p *game.Player, context map[string]any) {
	if c.tutorialTalk(p) {
		return
	}
	query := map[string]any{"player": p, "context": context, "handled": false}
	c.emitEvent("deaths-office:greet", query)
	if deathsPayloadBool(query["handled"]) {
		return
	}
	storage := c.storage(p)
	if storage.ironman == "ultimate" {
		c.ultimateIronman(p)
		return
	}
	if storage.hasGrave {
		c.graveGreeting(p, storage)
		return
	}
	c.talk(p, []deathsStep{
		deathsNPC("Hello mortal. Have you come to retrieve something you lost when you died?", "bored"),
	}, func() { c.mainOptions(p) })
}

func (c *deathsOfficeCtx) ultimateIronman(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsNPC("Hello mortal. If you're looking for something you lost when you died, I'm afraid I don't cater to Ultimate Ironmen. Your items would have fallen on the ground where you died.", "bored"),
		deathsPlayer("Can I change how I die?", "quiz"),
	}, func() { c.changeDeath(p) })
}

func (c *deathsOfficeCtx) graveGreeting(p *game.Player, storage deathsStorage) {
	c.talk(p, []deathsStep{
		deathsNPC("Hello mortal. I see you have a gravestone, somewhere in the world. Did you want to ask me about it?", "bored"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"Can I collect the items from that gravestone now?",
				func() { c.collectEarly(p, storage) }},
			deathsOption{"No, I want to talk about something else.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("No, I want to talk about something else.", "bored"),
					deathsNPC("Very well. Have you come to retrieve something you lost from a previous gravestone?", "happy"),
				}, func() { c.mainOptions(p) })
			}},
		)
	})
}

// collectEarly: since 10 April 2024 Death quotes his office's
// fee for the whole grave.
func (c *deathsOfficeCtx) collectEarly(p *game.Player, storage deathsStorage) {
	cost := "I however expect it to be free for this reclaim."
	if storage.officeFee > 0 {
		cost = fmt.Sprintf("I expect this fee to be about %s coins for this reclaim.",
			deathsFormatCoins(storage.officeFee))
	}
	c.talk(p, []deathsStep{
		deathsPlayer("Can I collect the items from that gravestone now?", "quiz"),
		deathsNPC("If you wish. However, I do charge for returning items here - you would likely pay less if you collect them from the gravestone directly. "+cost, "quiz"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"Bring my items here now; I'll pay your fee.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Bring my items here now; I'll pay your fee.", "angry"),
				}, func() {
					c.emitEvent("gravestones:expire", map[string]any{"player": p})
					c.openRetrieval(p)
				})
			}},
			deathsOption{"Actually I'll go and collect them at the gravestone.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Actually I'll go and collect them at the gravestone.", "neutral"),
				}, nil)
			}},
		)
	})
}

// ---------------------------------------------------------------- the menus

func (c *deathsOfficeCtx) mainOptions(p *game.Player) {
	c.choose(p, deathsSelect,
		deathsOption{"How does that work?", func() { c.howDoesThatWork(p) }},
		deathsOption{"What is this place?", func() { c.whatIsThisPlace(p) }},
		deathsOption{"Yes, have you got anything for me?", func() { c.anythingForMe(p) }},
		deathsOption{"More options...", func() { c.moreOptions(p) }},
	)
}

func (c *deathsOfficeCtx) moreOptions(p *game.Player) {
	c.choose(p, deathsSelect,
		deathsOption{"Can I choose a different-looking gravestone?",
			func() { c.chooseGravestone(p) }},
		deathsOption{"Can I change how I die?", func() { c.changeDeath(p) }},
		deathsOption{"Not just now, thanks.", func() { c.notNow(p) }},
		deathsOption{"Previous options...", func() { c.mainOptions(p) }},
	)
}

// UNVERIFIED upstream: live also turns the camera to the Coffer
// here; the client has no camera move yet.
func (c *deathsOfficeCtx) howDoesThatWork(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("How does that work?", "quiz"),
		deathsNPC("When you die, you often drop things you were carrying. In most cases, a gravestone appears near where you died, and your items can be retrieved there.", "bored"),
		deathsNPC("However, gravestones do not last for long. When your gravestone collapses, your items come here, to me. I can return them to you - though I charge a fee for my services.", "shifty"),
		deathsNPC("Aside from that, if you bring me your unwanted possessions, and sacrifice them into my Coffer here, I'll count their value against any future fees I charge you.", "happy"),
		deathsNPC("I don't accept just any junk, but I'll try to give you a good price for anything decent.", "shifty"),
		deathsNPC("So do you need to retrieve something you lost when you died?", "bored"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"What is this place?", func() { c.whatIsThisPlace(p) }},
			deathsOption{"Yes, have you got anything for me?", func() { c.anythingForMe(p) }},
			deathsOption{"Can I choose a different-looking gravestone?",
				func() { c.chooseGravestone(p) }},
			deathsOption{"Not just now, thanks.", func() { c.notNow(p) }},
		)
	})
}

func (c *deathsOfficeCtx) whatIsThisPlace(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("What is this place?", "quiz"),
		deathsNPC("As you should be able to see, I am Death. The Grim Reaper. The Inexorable One. The Inescapable Grasp of Mortal Destiny. And this is my little office. Nice, isn't it?", "neutral"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"It's lovely.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("It's lovely.", "happy"),
					deathsNPC("Thank you. I feel the colour scheme suits my style. Now, can I help you retrieve something you lost when you died?", "happy"),
				}, func() { c.mainOptions(p) })
			}},
			deathsOption{"Your decorations leave a bit to be desired.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Your decorations leave a bit to be desired.", "neutral"),
					deathsNPC("Sometimes it's hard to care for beauty when one's very existence is just seen as a curse upon the world. Now, do you actually want to retrieve something from me?", "sad"),
				}, func() { c.mainOptions(p) })
			}},
		)
	})
}

func (c *deathsOfficeCtx) anythingForMe(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("Yes, have you got anything for me?", "happy"),
	}, func() { c.openRetrieval(p) })
}

// The Wiki: the death animation picker opens here; it isn't
// built yet (upstream either), so Death stops at his question.
func (c *deathsOfficeCtx) changeDeath(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsNPC("Er... I suppose so.", "neutral"),
		deathsNPC("How would you like to... die?", "quiz"),
	}, nil)
}

func (c *deathsOfficeCtx) notNow(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("Not just now, thanks.", "neutral"),
		deathsNPC("Really? There isn't much else for you to do here. But you know your business.", "bored"),
	}, nil)
}

// ---------------------------------------------------------------- the grave style

func (c *deathsOfficeCtx) chooseGravestone(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("Can I choose a different-looking gravestone?", "quiz"),
	}, func() { c.openStylePicker(p) })
}

func deathsPickerUID(child int) int { return (deathsStylePickerGroup << 16) | child }

// openStylePicker is graphical_multi: the basic grave (free)
// and the angel (200k). UNVERIFIED upstream: the title.
func (c *deathsOfficeCtx) openStylePicker(p *game.Player) {
	snd := deathsSenderOf(p)
	if snd == nil {
		return
	}
	storage := c.storage(p)
	snd.SendChatboxInterface(deathsStylePickerGroup, false)
	snd.SendString(fmt.Sprintf("Death's Coffer: %s coins",
		deathsFormatCoins(storage.coffer)), deathsPickerUID(deathsStylePickerTitle))
	snd.SendItemOnInterfaces(deathsPickerUID(deathsStylePickerBasicP),
		c.objIDOf(deathsStyleBasicObj), 0)
	snd.SendItemOnInterfaces(deathsPickerUID(deathsStylePickerAngelP),
		c.objIDOf(deathsStyleAngelObj), 0)
	snd.SendString("<br><br><br><br>Basic: Free", deathsPickerUID(deathsStylePickerBasic))
	snd.SendString("<br><br><br><br>Angel: 200k coins", deathsPickerUID(deathsStylePickerAngel))
	c.mu.Lock()
	c.picking[p] = true
	c.mu.Unlock()
}

func (c *deathsOfficeCtx) pickStyle(p *game.Player, buttonID int) bool {
	c.mu.Lock()
	picking := c.picking[p]
	delete(c.picking, p)
	c.mu.Unlock()
	if !picking {
		return false
	}
	angel := buttonID == deathsPickerUID(deathsStylePickerAngel)
	if snd := deathsSenderOf(p); snd != nil {
		snd.CloseInterface(deathsStylePickerGroup)
	}
	storage := c.storage(p)
	if angel {
		c.pickAngel(p, storage)
	} else {
		c.pickBasic(p, storage)
	}
	return true
}

func (c *deathsOfficeCtx) tryAgain(p *game.Player) []deathsOption {
	return []deathsOption{
		{"Can I choose a different-looking gravestone?",
			func() { c.chooseGravestone(p) }},
		{"Actually, never mind.", func() {
			c.talk(p, []deathsStep{
				deathsPlayer("Actually, never mind.", "neutral"),
			}, nil)
		}},
	}
}

func (c *deathsOfficeCtx) pickBasic(p *game.Player, storage deathsStorage) {
	if storage.style == deathsStyleBasic {
		c.talk(p, []deathsStep{
			deathsNPC("You've already got the basic gravestone.", "bored"),
		}, func() { c.choose(p, deathsSelect, c.tryAgain(p)...) })
		return
	}
	c.talk(p, []deathsStep{
		deathsNPC("Do you really want to switch to the basic gravestone? I'm not offering to give back the fee you paid earlier.", "quiz"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"Yes, I want the basic gravestone.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Yes, I want the basic gravestone.", "neutral"),
				}, func() {
					c.setStyle(p, deathsStyleBasic)
					c.talk(p, []deathsStep{
						deathsItem(c.objIDOf(deathsStyleBasicObj),
							"Your gravestone is now the basic type."),
					}, nil)
				})
			}},
			deathsOption{"Actually, never mind.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Actually, never mind.", "neutral"),
				}, nil)
			}},
		)
	})
}

// "I can take coins from your inventory, or from my Coffer."
// UNVERIFIED upstream: which goes first when both could pay;
// the inventory's here.
func (c *deathsOfficeCtx) pickAngel(p *game.Player, storage deathsStorage) {
	if storage.style == deathsStyleAngel {
		// UNVERIFIED upstream: the Wiki has no line for
		// picking the angel again.
		c.talk(p, []deathsStep{
			deathsNPC("You've already got the Angel of Death.", "bored"),
		}, func() { c.choose(p, deathsSelect, c.tryAgain(p)...) })
		return
	}
	carried := p.Inventory().GetAmount(deathsCoins) >= deathsAngelPrice
	if !carried && storage.coffer < deathsAngelPrice {
		c.talk(p, []deathsStep{
			deathsNPC("You haven't got 200,000 coins to pay for that. I can take coins from your inventory, or from my Coffer.", "bored"),
		}, func() { c.choose(p, deathsSelect, c.tryAgain(p)...) })
		return
	}
	c.talk(p, []deathsStep{
		deathsNPC("Most people won't see your grave, by the way. It appears to you, but it aims to be invisible to everyone else. Are you sure you want to buy a cosmetic override for it?", "quiz"),
	}, func() {
		c.choose(p, deathsSelect,
			deathsOption{"Yes, I understand other people won't often see it.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("Yes, I understand other people won't often see it.", "happy"),
				}, func() { c.buyAngel(p) })
			}},
			deathsOption{"No thanks, it's not worth it.", func() {
				c.talk(p, []deathsStep{
					deathsPlayer("No thanks, it's not worth it.", "neutral"),
					deathsNPC("It is not for me to judge how people spend their money.", "bored"),
				}, nil)
			}},
		)
	})
}

func (c *deathsOfficeCtx) buyAngel(p *game.Player) {
	// Fail closed while no Gravestones plugin records the
	// style: never take the coins for nothing.
	if !c.storage(p).answered {
		return
	}
	inventory := p.Inventory()
	if inventory.GetAmount(deathsCoins) >= deathsAngelPrice {
		inventory.DeleteNumber(deathsCoins, deathsAngelPrice)
		inventory.RefreshItems()
	} else if !c.adjustCoffer(p, -deathsAngelPrice) {
		return
	}
	c.sound(p, deathsPaymentSound, deathsPaymentDelay)
	c.setStyle(p, deathsStyleAngel)
	c.talk(p, []deathsStep{
		deathsItem(c.objIDOf(deathsStyleAngelObj),
			"Your gravestone is now the Angel of Death."),
		deathsNPC("It is not for me to judge how people spend their money.", "bored"),
	}, nil)
}

func (c *deathsOfficeCtx) setStyle(p *game.Player, style int) {
	c.emitEvent("gravestones:set-style", map[string]any{
		"player": p, "style": style,
	})
}

// ---------------------------------------------------------------- options on Death

// Talk-to and Collect reach across his desk.
func (c *deathsOfficeCtx) reachAcrossDesk(event *plugins.NpcRouteEvent) {
	if event.NpcID == c.deathNPCID() && c.deathOf(event.Player) == event.NPC {
		event.Range = deathsDeskRange
	}
}

func (c *deathsOfficeCtx) talkTo(event *plugins.NpcInteractionEvent) bool {
	if c.deathOf(event.Player) != event.NPC {
		return false
	}
	c.greet(event.Player, map[string]any{"talk": true})
	return true
}

// collect opens the retrieval interface, even with nothing
// stored (rsprox recording 4266). A game mode with its own
// answer takes deaths-office:collect {player, handled} first.
func (c *deathsOfficeCtx) collect(event *plugins.NpcInteractionEvent) bool {
	p := event.Player
	if c.deathOf(p) != event.NPC {
		return false
	}
	if c.tutorialCollect(p) {
		return true
	}
	query := map[string]any{"player": p, "handled": false}
	c.emitEvent("deaths-office:collect", query)
	if deathsPayloadBool(query["handled"]) {
		return true
	}
	c.openRetrieval(p)
	return true
}

// talkRequest is deaths-office:talk {player, steps, then}:
// another plugin has Death (and the player) say steps with the
// office's own chatheads and moods ({npc|player: text, mood},
// {statement}, {item, text}), then runs then.
func (c *deathsOfficeCtx) talkRequest(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	rawSteps, ok := request["steps"].([]any)
	if p == nil || !ok || deathsPayloadBool(request["handled"]) {
		return
	}
	request["handled"] = true
	steps := make([]deathsStep, 0, len(rawSteps))
	for _, raw := range rawSteps {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		mood, _ := row["mood"].(string)
		switch {
		case row["npc"] != nil:
			text, _ := row["npc"].(string)
			steps = append(steps, deathsNPC(text, mood))
		case row["player"] != nil:
			text, _ := row["player"].(string)
			steps = append(steps, deathsPlayer(text, mood))
		case row["statement"] != nil:
			text, _ := row["statement"].(string)
			steps = append(steps, deathsStatement(text))
		case row["item"] != nil:
			id, _ := deathsPayloadInt(row["item"])
			text, _ := row["text"].(string)
			steps = append(steps, deathsItem(int(id), text))
		}
	}
	var then func()
	if fn, ok := request["then"].(func()); ok {
		then = fn
	}
	c.talk(p, steps, then)
}

// ---------------------------------------------------------------- retrieval

func (c *deathsOfficeCtx) retrievalOpen(p *game.Player) bool {
	snd := deathsSenderOf(p)
	id := c.interfaceOf("officeItems")
	return snd != nil && id >= 0 && snd.IsSubInterfaceOpen(id)
}

func (c *deathsOfficeCtx) sendOffice(p *game.Player, office []*deathsOfficeEntry) {
	snd := deathsSenderOf(p)
	if snd == nil {
		return
	}
	slots := make([]protocol.ItemSlot, 0, len(office))
	for slot, entry := range office {
		if entry != nil {
			slots = append(slots, protocol.ItemSlot{
				Slot: slot, ItemID: entry.id, Quantity: entry.amount,
			})
		}
	}
	snd.SendInventory(deathsOfficeInv, deathsOfficeSlots, slots)
}

func (c *deathsOfficeCtx) selectOffice(p *game.Player, slot int, fee int64) {
	snd := deathsSenderOf(p)
	if snd == nil {
		return
	}
	if id := c.varpOf("if3"); id >= 0 {
		snd.SendVarp(id, int(fee))
	}
	if id := c.varpOf("if2"); id >= 0 {
		snd.SendVarp(id, slot)
	}
}

func (c *deathsOfficeCtx) selectedSlot(p *game.Player) int {
	snd := deathsSenderOf(p)
	id := c.varpOf("if2")
	if snd == nil || id < 0 {
		return -1
	}
	return snd.GetVarp(id)
}

func (c *deathsOfficeCtx) clearSelection(p *game.Player) {
	if c.selectedSlot(p) != -1 {
		c.selectOffice(p, -1, 0)
	}
}

// openRetrieval opens the death_office interface. Opening
// closes the chatbox first (the dialogue that led here), as
// live.
func (c *deathsOfficeCtx) openRetrieval(p *game.Player) {
	snd := deathsSenderOf(p)
	if snd == nil {
		return
	}
	storage := c.storage(p)
	snd.SendInterfaceRemoval()
	if id := c.varpOf("if2"); id >= 0 {
		snd.SendVarp(id, -1)
	}
	c.sendOffice(p, storage.office)
	snd.SendInterfaceScriptWithArgs(deathsScriptModal,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	snd.MountSubInterface(c.componentOf("mainModal"),
		c.interfaceOf("officeItems"), deathsModal)
	snd.SendInterfaceFlagsRange(c.componentOf("officeItems"),
		0, deathsOfficeSlots-1, deathsOp1|deathsOp10)
}

// room is how many of entry the inventory can take right now.
func deathsRoom(p *game.Player, entry *deathsOfficeEntry) int {
	return p.Inventory().GetAddableAmount(
		game.NewItemWithMeta(entry.id, entry.amount, entry.meta))
}

func (c *deathsOfficeCtx) charge(p *game.Player, fee int64) bool {
	if fee <= 0 {
		return true
	}
	message, ok := c.payFee(p, fee)
	if !ok {
		p.SendMessage(deathsMessages.cannotPay)
		return false
	}
	p.SendMessage(message)
	return true
}

// takeOffice takes count of slot, charging Death's fee for
// each one taken.
func (c *deathsOfficeCtx) takeOffice(p *game.Player, slot, count int) {
	entry := c.storage(p).entryAt(slot)
	if entry == nil || count <= 0 {
		return
	}
	taking := min(count, deathsRoom(p, entry))
	if taking <= 0 {
		p.SendMessage(deathsMessages.noSpace)
		return
	}
	if !c.charge(p, entry.fee*int64(taking)) {
		return
	}
	c.officeTake(p, slot, taking)
	if entry.fee > 0 {
		c.sound(p, deathsPaymentSound, deathsPaymentDelay)
	}
	office := c.storage(p).office
	if slot >= len(office) || office[slot] == nil || entry.fee == 0 {
		c.clearSelection(p)
	}
	c.sendOffice(p, office)
}

// examine sends the item's examine text (or its name); the
// price line examineItem adds upstream is a named gap.
func (c *deathsOfficeCtx) examine(p *game.Player, itemID int) {
	text := ""
	if c.defs != nil {
		if def := c.defs.GetItem(itemID); def != nil {
			if def.Examine != nil {
				text = *def.Examine
			}
			if text == "" {
				text = def.Name
			}
		}
	}
	p.SendMessage(text)
}

func (c *deathsOfficeCtx) clickOfficeItem(p *game.Player, slot, op int) {
	if !c.retrievalOpen(p) {
		return
	}
	entry := c.storage(p).entryAt(slot)
	if entry == nil {
		return
	}
	if op == deathsExamineOp {
		c.examine(p, entry.id)
		return
	}
	if entry.fee > 0 {
		c.selectOffice(p, slot, entry.fee)
		return
	}
	c.takeOffice(p, slot, entry.amount)
}

func (c *deathsOfficeCtx) takeSelected(p *game.Player, count int) {
	if !c.retrievalOpen(p) {
		return
	}
	slot := c.selectedSlot(p)
	if entry := c.storage(p).entryAt(slot); entry != nil {
		c.takeOffice(p, slot, min(count, entry.amount))
	}
}

func (c *deathsOfficeCtx) takeSelectedX(p *game.Player) {
	if !c.retrievalOpen(p) || c.selectedSlot(p) < 0 {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { c.takeSelected(p, amount) },
	})
	if snd := deathsSenderOf(p); snd != nil {
		snd.SendEnterAmountPrompt("How many would you like to take?")
	}
}

// takeEverything is Take-All: every stored item that fits, in
// slot order, charging only for the paid ones taken. With paid
// items stored it closes the office and asks first, quoting
// the fee for every paid item stored.
func (c *deathsOfficeCtx) takeEverything(p *game.Player) {
	if !c.retrievalOpen(p) {
		return
	}
	office := c.storage(p).office
	any := false
	var quoted int64
	for _, entry := range office {
		if entry != nil {
			any = true
			quoted += entry.fee * int64(entry.amount)
		}
	}
	if !any {
		p.SendMessage(deathsMessages.empty)
		return
	}
	if quoted <= 0 {
		c.takeWhatFits(p)
		return
	}
	if snd := deathsSenderOf(p); snd != nil {
		snd.CloseInterface(c.interfaceOf("officeItems"))
	}
	c.choose(p, fmt.Sprintf("Death will charge %s coins.", deathsFormatCoins(quoted)),
		deathsOption{"Pay Death's fee.", func() {
			c.takeWhatFits(p)
			c.openRetrieval(p)
		}},
		deathsOption{"Cancel", func() {}},
	)
}

type deathsMove struct {
	slot  int
	count int
	fee   int64
}

// plan is what Take-All moves: each stored stack in turn, as
// far as the inventory holds it, reserving capacity on a copy
// (including metadata and stack headroom) before charging.
func deathsPlan(p *game.Player, office []*deathsOfficeEntry) []deathsMove {
	planned := game.NewInventory(p)
	planned.SetItems(p.Inventory().Items())
	var moves []deathsMove
	for slot, entry := range office {
		if entry == nil {
			continue
		}
		item := game.NewItemWithMeta(entry.id, entry.amount, entry.meta)
		count := planned.GetAddableAmount(item)
		if count <= 0 {
			continue
		}
		planned.Add(game.NewItemWithMeta(entry.id, count, entry.meta), false)
		moves = append(moves, deathsMove{slot: slot, count: count, fee: entry.fee})
	}
	return moves
}

func (c *deathsOfficeCtx) takeWhatFits(p *game.Player) {
	moves := deathsPlan(p, c.storage(p).office)
	if len(moves) == 0 {
		p.SendMessage(deathsMessages.noSpace)
		return
	}
	var fee int64
	for _, move := range moves {
		fee += move.fee * int64(move.count)
	}
	if !c.charge(p, fee) {
		return
	}
	for _, move := range moves {
		c.officeTake(p, move.slot, move.count)
	}
	if fee > 0 {
		c.sound(p, deathsPaymentSound, deathsPaymentDelay)
	}
	c.clearSelection(p)
	if c.retrievalOpen(p) {
		c.sendOffice(p, c.storage(p).office)
	}
}

// ---------------------------------------------------------------- coffer

// restricted: a preset or meta-untradeable copy was never paid
// for, so it buys no credit.
func deathsRestricted(item game.Item) bool {
	return item.IsPresetItem() || item.IsUntradeable() || item.IsUnbankable()
}

// plainCount is how many plain copies of itemID the inventory
// holds.
func deathsPlainCount(p *game.Player, itemID int) int {
	total := 0
	for _, held := range p.Inventory().Items() {
		if held.ID() == itemID && !deathsRestricted(held) {
			total += held.Amount()
		}
	}
	return total
}

// takePlain takes count plain copies, the selected slot first,
// leaving restricted copies alone.
func deathsTakePlain(p *game.Player, itemID, count, firstSlot int) {
	items := p.Inventory().Items()
	slots := make([]int, 0, len(items))
	if firstSlot >= 0 && firstSlot < len(items) {
		slots = append(slots, firstSlot)
	}
	for slot := range items {
		if slot != firstSlot {
			slots = append(slots, slot)
		}
	}
	left := count
	for _, slot := range slots {
		if left <= 0 {
			break
		}
		held := items[slot]
		if held.ID() != itemID || deathsRestricted(held) {
			continue
		}
		taken := min(left, held.Amount())
		p.Inventory().DeleteAtSlot(slot, taken, false)
		left -= taken
	}
}

func (c *deathsOfficeCtx) cofferOpen(p *game.Player) bool {
	snd := deathsSenderOf(p)
	id := c.interfaceOf("cofferDisplay")
	return snd != nil && id >= 0 && snd.IsSubInterfaceOpen(id)
}

func (c *deathsOfficeCtx) cofferVarp(p *game.Player, name string) int {
	snd := deathsSenderOf(p)
	id := c.varpOf(name)
	if snd == nil || id < 0 {
		return 0
	}
	return snd.GetVarp(id)
}

func (c *deathsOfficeCtx) setCofferVarp(p *game.Player, name string, value int) {
	if snd := deathsSenderOf(p); snd != nil {
		if id := c.varpOf(name); id >= 0 {
			snd.SendVarp(id, value)
		}
	}
}

func (c *deathsOfficeCtx) cofferDisplay(p *game.Player, itemID int) {
	if snd := deathsSenderOf(p); snd != nil {
		snd.SendItemOnInterfaces(c.componentOf("cofferDisplay"),
			itemID, deathsDisplayZoom)
	}
}

// baseItem is the item a coffer credit is for: the unnoted
// one's price, tradeability and id.
func (c *deathsOfficeCtx) baseItem(itemID int) (price int, tradeable bool, baseID int, ok bool) {
	if c.itemOverride != nil {
		price, tradeable, baseID, ok = c.itemOverride(itemID)
		return price, tradeable, baseID, ok
	}
	if c.defs == nil {
		return 0, false, itemID, false
	}
	def := c.defs.GetItem(itemID)
	if def == nil {
		return 0, false, itemID, false
	}
	baseID = itemID
	if def.NoteTemplate != -1 && def.Note >= 0 {
		baseID = def.Note
		if unnoted := c.defs.GetItem(baseID); unnoted != nil {
			def = unnoted
		}
	}
	return def.Price, def.IsTradable || baseID == deathsCoins, baseID, true
}

// credit is 105% of one item's value, rounded down, at most
// 2,100,000,000.
func (c *deathsOfficeCtx) credit(itemID int) int64 {
	price, _, _, ok := c.baseItem(itemID)
	if !ok {
		return 0
	}
	return min(int64(deathsMaxCredit),
		int64(price)*deathsCreditPercent/100)
}

func (c *deathsOfficeCtx) isBond(itemID int) bool {
	_, _, baseID, ok := c.baseItem(itemID)
	if !ok {
		return false
	}
	for _, name := range deathsBondObjs {
		if c.objIDOf(name) == baseID && baseID >= 0 {
			return true
		}
	}
	return false
}

func (c *deathsOfficeCtx) clearCofferSelection(p *game.Player) {
	c.setCofferVarp(p, "if4", 0)
	c.setCofferVarp(p, "if3", 0)
	c.setCofferVarp(p, "if2", -1)
	c.cofferDisplay(p, deathsBlankObj)
}

func (c *deathsOfficeCtx) openCoffer(event *plugins.ObjectInteractionEvent) bool {
	p := event.Player
	storage := c.storage(p)
	if storage.ironman == "ultimate" {
		p.SendMessage(deathsMessages.ultimate)
		return true
	}
	snd := deathsSenderOf(p)
	if snd == nil {
		return true
	}
	snd.SendInterfaceRemoval()
	c.setCofferVarp(p, "if3", 0)
	c.setCofferVarp(p, "if2", -1)
	c.setCofferVarp(p, "if1", int(storage.coffer))
	p.Inventory().RefreshItems()
	c.cofferDisplay(p, deathsBlankObj)
	snd.SendInterfaceScriptWithArgs(deathsScriptModalBg,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	snd.MountSubInterface(c.componentOf("mainModal"),
		c.interfaceOf("cofferDisplay"), deathsModal)
	snd.MountSubInterface(c.componentOf("sideModal"),
		c.interfaceOf("cofferSideItems"), deathsModal)
	snd.SendInterfaceScriptWithArgs(deathsScriptInvInit,
		game.ClientScriptInt(c.componentOf("cofferSideItems")),
		game.ClientScriptInt(deathsInventoryInv),
		game.ClientScriptInt(4), game.ClientScriptInt(7),
		game.ClientScriptInt(0), game.ClientScriptInt(-1),
		game.ClientScriptString("Select"),
		game.ClientScriptString(""), game.ClientScriptString(""),
		game.ClientScriptString(""), game.ClientScriptString(""))
	snd.SendInterfaceFlagsRange(c.componentOf("cofferSideItems"),
		0, deathsInventorySlots-1, deathsOp1|deathsOp10)
	return true
}

func (c *deathsOfficeCtx) selectCofferItem(p *game.Player, slot, op int) {
	if !c.cofferOpen(p) {
		return
	}
	items := p.Inventory().Items()
	if slot < 0 || slot >= len(items) || items[slot].ID() <= 0 {
		return
	}
	item := items[slot]
	if op == deathsExamineOp {
		c.examine(p, item.ID())
		return
	}
	if deathsRestricted(item) {
		p.SendMessage(deathsMessages.untradeable)
		return
	}
	c.setCofferVarp(p, "if4", int(c.credit(item.ID())))
	c.setCofferVarp(p, "if3", 1)
	c.setCofferVarp(p, "if2", slot)
	c.cofferDisplay(p, item.ID())
}

// Nothing happens without a selection.
func (c *deathsOfficeCtx) setCofferCount(p *game.Player, count int) {
	if !c.cofferOpen(p) || c.cofferVarp(p, "if2") < 0 {
		return
	}
	c.setCofferVarp(p, "if3", count)
}

func (c *deathsOfficeCtx) cofferCountX(p *game.Player) {
	if !c.cofferOpen(p) || c.cofferVarp(p, "if2") < 0 {
		return
	}
	p.SetEnteredAmountAction(&game.EnteredAmountAction{
		Execute: func(amount int) { c.setCofferCount(p, amount) },
	})
	if snd := deathsSenderOf(p); snd != nil {
		snd.SendEnterAmountPrompt("How many would you like to sacrifice?")
	}
}

func (c *deathsOfficeCtx) confirmCoffer(p *game.Player) {
	if !c.cofferOpen(p) {
		return
	}
	slot := c.cofferVarp(p, "if2")
	items := p.Inventory().Items()
	wanted := c.cofferVarp(p, "if3")
	if slot < 0 || slot >= len(items) || items[slot].ID() <= 0 || wanted <= 0 {
		return
	}
	item := items[slot]
	itemID := item.ID()
	_, tradeable, _, known := c.baseItem(itemID)
	if deathsRestricted(item) || !known || !tradeable || c.isBond(itemID) {
		p.SendMessage(deathsMessages.untradeable)
		return
	}
	each := c.credit(itemID)
	if each < deathsMinCredit {
		p.SendMessage(deathsMessages.cheap)
		return
	}
	count := min(wanted, deathsPlainCount(p, itemID))
	total := each * int64(count)
	if c.storage(p).coffer+total > deathsMaxCoffer ||
		!c.adjustCoffer(p, total) {
		p.SendMessage(deathsMessages.full)
		return
	}
	deathsTakePlain(p, itemID, count, slot)
	p.Inventory().RefreshItems()
	c.setCofferVarp(p, "if1", int(c.storage(p).coffer))
	c.clearCofferSelection(p)
	c.sound(p, deathsSacrificeSound, 0)
	c.sound(p, deathsPaymentSound, deathsPaymentDelay)
	c.portalAnimation(p, deathsPortalShrink)
	c.after(deathsPortalLoopWait, func() {
		if c.cofferOpen(p) {
			c.portalAnimation(p, deathsPortalLoop)
		}
	})
}

func (c *deathsOfficeCtx) portalAnimation(p *game.Player, seq string) {
	if id := c.seqIDOf(seq); id >= 0 {
		if snd := deathsSenderOf(p); snd != nil {
			snd.SendInterfaceAnimation(c.componentOf("cofferPortal"), id)
		}
	}
}

// interfaceClick dispatches the retrieval, Coffer and style
// picker buttons, matched by cache-resolved component id at
// click time (fossil storage precedent).
func (c *deathsOfficeCtx) interfaceClick(event *plugins.InterfaceActionClickEvent) {
	p := event.Player
	if p == nil || event.ButtonID < 0 {
		return
	}
	op := event.Action
	if event.HasOpID {
		op = event.OpID
	}
	slot := -1
	if event.HasSlot {
		slot = event.Slot
	}
	switch event.ButtonID {
	case deathsPickerUID(deathsStylePickerBasic),
		deathsPickerUID(deathsStylePickerAngel):
		if c.pickStyle(p, event.ButtonID) {
			event.Handled = true
		}
	case c.componentOf("officeItems"):
		event.Handled = true
		c.clickOfficeItem(p, slot, op)
	case c.componentOf("officeTake1"):
		event.Handled = true
		c.takeSelected(p, 1)
	case c.componentOf("officeTake5"):
		event.Handled = true
		c.takeSelected(p, 5)
	case c.componentOf("officeTakeX"):
		event.Handled = true
		c.takeSelectedX(p)
	case c.componentOf("officeTakeAll"):
		event.Handled = true
		c.takeSelected(p, int(^uint(0)>>1))
	case c.componentOf("officeTakeEvery"):
		event.Handled = true
		c.takeEverything(p)
	case c.componentOf("cofferSideItems"):
		event.Handled = true
		c.selectCofferItem(p, slot, op)
	case c.componentOf("coffer1"):
		event.Handled = true
		c.setCofferCount(p, 1)
	case c.componentOf("coffer5"):
		event.Handled = true
		c.setCofferCount(p, 5)
	case c.componentOf("cofferX"):
		event.Handled = true
		c.cofferCountX(p)
	case c.componentOf("cofferAll"):
		event.Handled = true
		c.setCofferCount(p, deathsMaxCoffer)
	case c.componentOf("cofferConfirm"):
		event.Handled = true
		c.confirmCoffer(p)
	}
}

// ---------------------------------------------------------------- tutorial

func deathsHeard(p *game.Player) int { return attrInt(p, deathsHeardAttr) }

func deathsHear(p *game.Player, bit int) {
	p.SetAttribute(deathsHeardAttr, deathsHeard(p)|bit)
}

func deathsHeardAll(p *game.Player) bool {
	return deathsHeard(p)&deathsAllTopics == deathsAllTopics
}

func (c *deathsOfficeCtx) inTutorial(p *game.Player) bool {
	return c.storage(p).inTutorial
}

// Options already heard are struck through; picking one plays
// it again.
func deathsTopicOption(p *game.Player, bit int, text string) string {
	if deathsHeard(p)&bit != 0 {
		return "<str>" + text + "</str>"
	}
	return text
}

// firstGrave: the Gravestones plugin asks whether the office
// takes a first grave's owner.
func (c *deathsOfficeCtx) firstGrave(payload any) {
	request, ok := payload.(map[string]any)
	if !ok {
		return
	}
	p, _ := request["player"].(*game.Player)
	if p == nil || deathsPayloadBool(request["accepted"]) ||
		c.storage(p).ironman == "ultimate" {
		return
	}
	request["accepted"] = true
	c.mu.Lock()
	c.arriving[p] = true
	c.mu.Unlock()
}

// arriveAtDeath: the death's respawn goes to Death's Office
// instead.
func (c *deathsOfficeCtx) arriveAtDeath(event *plugins.PlayerDeathEvent) {
	p := event.Player
	c.mu.Lock()
	arriving := c.arriving[p]
	delete(c.arriving, p)
	c.mu.Unlock()
	if !arriving || event.Handled {
		return
	}
	event.Handled = true
	p.SetAttribute(deathsHeardAttr, nil)
	c.emitEvent("gravestones:met-death", map[string]any{"player": p})
	if c.enter(p, deathsLoginArrival) == nil {
		return
	}
	c.approachDesk(p, func() {})
	c.after(deathsSpeakDelay, func() { c.introduction(p) })
}

func (c *deathsOfficeCtx) explainGravestones(again bool) []deathsStep {
	lead, mood := "Let me explain...", "bored"
	if again {
		lead, mood = "Gladly...", "happy"
	}
	obj := c.objIDOf(deathsGravestoneObj)
	return []deathsStep{
		deathsNPC(lead+" Across most of the land of Gielinor, when you die, some of the items you're carrying are dropped.", mood),
		deathsItem(obj, "A gravestone appears on the ground near where you died. You can go there and retrieve your items by clicking on it."),
		deathsItem(obj, "Your gravestone would be marked with an arrow to help to spot it. A grave icon appears on the world map too, if your grave is in a mapped area."),
		deathsItem(obj, "Gravestones charge a small fee to return especially valuable items, but most things are returned free of charge. Conveniently, a gravestone can take its fee straight from your bank."),
		deathsItem(obj, "A gravestone does not last forever. After about 15 minutes, a gravestone will collapse. Anything in it will be sent here, to me."),
		deathsNPC("I will look after such items, without a time limit. However, I do charge more for my services. It would be cheaper to retrieve them from the gravestone directly, if you can reach it in time.", "bored"),
	}
}

func (c *deathsOfficeCtx) introduction(p *game.Player) {
	if !c.inOffice(p) {
		return
	}
	deathsHear(p, deathsIntroduced)
	steps := []deathsStep{
		deathsNPC("So, mortal... you have died, as all mortals do. As you have suffered the loss of some items on this occasion, I have brought you here to explain for you how that works.", "bored"),
		deathsPlayer("I lost items? Can I get them back?", "quiz"),
	}
	steps = append(steps, c.explainGravestones(false)...)
	c.talk(p, steps, func() {
		deathsHear(p, deathsTopicGravestones)
		c.tutorialMenu(p)
	})
}

func (c *deathsOfficeCtx) tutorialMenu(p *game.Player) {
	c.choose(p, deathsSelect,
		deathsOption{
			deathsTopicOption(p, deathsTopicGravestones, "Tell me about gravestones again."),
			func() {
				steps := []deathsStep{
					deathsPlayer("Tell me about gravestones again.", "happy"),
				}
				steps = append(steps, c.explainGravestones(true)...)
				c.talk(p, steps, func() {
					deathsHear(p, deathsTopicGravestones)
					c.tutorialMenu(p)
				})
			}},
		deathsOption{
			deathsTopicOption(p, deathsTopicFees, "How do I pay a gravestone fee?"),
			func() {
				c.talk(p, []deathsStep{
					deathsPlayer("How do I pay a gravestone fee?", "quiz"),
					deathsNPC("Cash is always acceptable. Also, a gravestone can take it directly from you bank, in case you didn't have enough with you.", "happy"),
					deathsNPC("Besides that, take a look at my Coffer here. You can bring your unwanted possessions, and sacrifice them into my Coffer. I'll count their value against any future gravestone fees you're charged.", "shifty"),
					deathsItem(c.objIDOf(deathsGravestoneObj), "Death's Coffer won't accept items worth less than 10,000 coins per item - Death doesn't want cheap junk! But more valuable items can be sacrificed to pay down future reclamation fees."),
				}, func() {
					deathsHear(p, deathsTopicFees)
					c.tutorialMenu(p)
				})
			}},
		deathsOption{
			deathsTopicOption(p, deathsTopicTimer, "How long do I have to return to my gravestone?"),
			func() {
				obj := c.objIDOf(deathsGravestoneObj)
				c.talk(p, []deathsStep{
					deathsPlayer("How long do I have to return to my gravestone?", "quiz"),
					deathsItem(obj, "A gravestone lasts for at least 15 minutes before it collapses. However, that timer pauses if you become inactive, in case you have lost your connection to the world."),
					deathsItem(obj, "A timer on your head-up display shows the remaining time before your gravestone will collapse."),
				}, func() {
					deathsHear(p, deathsTopicTimer)
					c.tutorialMenu(p)
				})
			}},
		deathsOption{
			deathsTopicOption(p, deathsTopicKeptOnDeath, "How do I know what will happen to my items when I die?"),
			func() { c.keptOnDeath(p) }},
		deathsOption{"I think I'm done here.", func() { c.tutorialDone(p) }},
	)
}

// keptOnDeath: Death opens the Worn Items tab, where the Items
// Kept on Death menu is.
func (c *deathsOfficeCtx) keptOnDeath(p *game.Player) {
	c.talk(p, []deathsStep{
		deathsPlayer("How do I know what will happen to my items when I die?", "quiz"),
		deathsNPC("There is a menu to predict these things for you. Take a look at your Worn Items side-panel...", "happy"),
	}, func() {
		if snd := deathsSenderOf(p); snd != nil {
			snd.SendInterfaceScriptWithArgs(deathsSidebuttonSw,
				game.ClientScriptInt(deathsWornTab))
		}
		c.talk(p, []deathsStep{
			deathsItem(c.objIDOf(deathsGravestoneObj),
				"The Items Kept on Death menu tells you roughly what your items will do when you next die, including estimating gravestone fees."),
		}, func() {
			deathsHear(p, deathsTopicKeptOnDeath)
			c.tutorialMenu(p)
		})
	})
}

func (c *deathsOfficeCtx) tutorialDone(p *game.Player) {
	second := deathsNPC("I'm afraid we have more topics to cover before you leave. Speak to me when you are ready to continue.", "sad")
	if deathsHeardAll(p) {
		second = deathsNPC("Very well. Once you pass through my portal, you will have 15 minutes to reach your gravestone.", "happy")
	}
	c.talk(p, []deathsStep{
		deathsPlayer("I think I'm done here.", "bored"),
		second,
	}, nil)
}

// tutorialTalk is Talk-to (and the greeting on reaching the
// desk) during the tutorial, until every topic is heard. Once
// every topic is heard Death greets as usual, so the grave can
// be collected early (upstream's deviation from the Wiki).
func (c *deathsOfficeCtx) tutorialTalk(p *game.Player) bool {
	if !c.inTutorial(p) || deathsHeardAll(p) {
		return false
	}
	if deathsHeard(p)&deathsIntroduced == 0 {
		c.introduction(p)
		return true
	}
	c.talk(p, []deathsStep{
		deathsNPC("I believe I was explaining gravestones to you. We still have some more topics to cover.", "angry"),
	}, func() { c.tutorialMenu(p) })
	return true
}

// tutorialCollect: Death keeps talking until every topic is
// heard, then opens his item retrieval as usual. UNVERIFIED
// upstream (the Wiki is silent).
func (c *deathsOfficeCtx) tutorialCollect(p *game.Player) bool {
	return c.tutorialTalk(p)
}

// keepInOffice: the portal waits for the last topic.
func (c *deathsOfficeCtx) keepInOffice(p *game.Player) bool {
	if !c.inTutorial(p) || deathsHeardAll(p) {
		return false
	}
	c.talk(p, []deathsStep{
		deathsNPC(fmt.Sprintf("I haven't finished talking to you yet, %s. Please don't worry about your gravestone - it will wait until you leave this place.",
			p.GetDisplayName()), "neutral"),
	}, nil)
	return true
}

// exitAfterTutorial: after the tutorial the portal leads to
// the respawn point.
func (c *deathsOfficeCtx) exitAfterTutorial(p *game.Player) (game.Location, bool) {
	if c.inTutorial(p) {
		return game.DefaultRespawnLocation, true
	}
	return game.Location{}, false
}

// leftOffice: leaving the office (the portal, or a teleport)
// ends the tutorial; the grave's timer starts.
func (c *deathsOfficeCtx) leftOffice(p *game.Player) {
	if c.inTutorial(p) {
		c.emitEvent("gravestones:tutorial-end", map[string]any{"player": p})
	}
}

// ---------------------------------------------------------------- attach

func attachDeathsOffice(api *plugins.Api) {
	registerShared(api)
	c := deathsOfficeShared
	c.state = shared
	c.loadEntrances()
	api.PersistAttribute(deathsEntranceAttr)
	api.PersistAttribute(deathsInsideAttr)
	api.PersistAttribute(deathsHeardAttr)
	// Instance.
	api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
		c.loginInside(event.Player)
	})
	api.OnItemDropPolicy(c.dropItem)
	api.OnCustomEvent("deaths-office:enter", c.enterRequest)
	// Entrances. Definitions install before hub Load
	// (pluginwiring); without cache the loc ids are unknown
	// and the first-click hooks fail closed.
	for _, name := range deathsEntranceNames {
		api.OnObjectInteractionNamed(name, map[string]plugins.ObjectInteractionHandler{
			"Enter": c.enterOffice,
		})
	}
	if exitID := c.locIDOf("death_office_exitportal"); exitID >= 0 {
		api.OnObjectFirstClick([]int{exitID}, c.useExitPortal)
	}
	// Death.
	api.OnNpcRoute(c.reachAcrossDesk)
	api.OnNpcInteraction("Death", map[string]plugins.NpcInteractionHandler{
		"Talk-to": c.talkTo,
		"Collect": c.collect,
	})
	api.OnCustomEvent("deaths-office:talk", c.talkRequest)
	// Retrieval, Coffer and the style picker share the
	// interface-click dispatch.
	if cofferID := c.locIDOf("death_coffer_access"); cofferID >= 0 {
		api.OnObjectFirstClick([]int{cofferID}, c.openCoffer)
	}
	api.OnInterfaceActionClick(c.interfaceClick)
	// Tutorial.
	api.OnCustomEvent("gravestones:first-grave", c.firstGrave)
	api.OnPlayerDeath(c.arriveAtDeath)
}

// DeathsOfficePlugin is the registered plugin value. Upstream
// exports no members flag: Death's Office is free-to-play
// content (the Lumbridge entrance), so Members stays false.
var DeathsOfficePlugin = plugins.Plugin{
	Name:        "DeathsOffice",
	Description: "Death's Office: the Death's Domain entrances, a private office per visit, Death's item retrieval for collapsed graves and Death's Coffer.",
	Register:    attachDeathsOffice,
}
