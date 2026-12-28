package tutorialisland

import (
	"math"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Interface unit: what each step shows (varps, chatbox text,
// hint picture, hint arrow, flashing/unlocked tabs, highlights)
// and the tab clicks that complete steps.

const (
	varpProgress        = 281
	varpProgressOverlay = 406
	varbitFlashSide     = 3756
	varbitHintArrow     = 14192
	varbitAllowOverlap  = 10690
	varbitFreeStuff     = 9323

	scriptText               = 1974
	scriptHint               = 2584
	scriptHighlightItem      = 8461
	scriptClearItemHighlight = 8465
	scriptHighlightComponent = 8478
	scriptClearCompHighlight = 8484
	scriptSideButtonSwitch   = 915
	scriptClearAllComp       = 8486

	ifaceOverlay       = 614
	ifaceText          = 263
	ifaceChatboxText   = 10617399
	ifaceExperience    = 929
	ifaceExperienceOpt = 4
	ifaceAppearance    = 679

	overlayAtmosphereUID = (161 << 16) | 1
	overlayType          = 1
	flashSetupVarp       = 4922

	combatTab    = 0
	logoutTab    = 10
	inventoryTab = 3

	hintFollowTiles    = 14
	farNPCArrowHeight  = 45
	callToActionStyle  = 7034
	welcomePlayButton  = (378 << 16) | 72
	mobileClientAttr   = "mobile-client"
	clientLayoutAttr   = "client-layout-root"
	tutorialRunesTopUp = 25
	equipmentStatsBtn  = (387 << 16) | 1
	trainingLevelCap   = 3
	climbDownAnimation = 827
	climbUpAnimation   = 828
	pollBoothObject    = 26815
	tutorialSpawnX     = 3094
	tutorialSpawnY     = 3104
	lumbridgeX         = 3222
	lumbridgeY         = 3218
)

var tabGroup = []int{593, 320, 629, 149, 387, 541, 218, 707, 109, 429, 182, 116, 216, 239}

// unlockTabs: step value -> tab unlocked from there.
var unlockTabs = map[int]int{3: 11, 30: 3, 50: 1, 230: 2, 390: 4, 430: 0, 531: 8, 560: 5, 630: 6}

// stones: tab buttons per gameframe root.
var stones = map[int][]int{
	161: {59, 60, 61, 62, 63, 64, 65, 43, 44, 45, 46, 47, 48, 49},
	548: {64, 65, 66, 67, 68, 69, 70, 48, 49, 50, 51, 52, 53, 54},
	164: {52, 53, 54, 55, 56, 57, 58, 38, 39, 40, 34, 41, 42, 43},
}

var arrowPositions = map[string]int{"Center": 2, "West": 3, "East": 4, "South": 5, "North": 6}

var rockTiles = map[string][][2]int{
	"tin":    {{3073, 9504}, {3073, 9505}, {3073, 9506}, {3073, 9507}, {3074, 9502}, {3074, 9503}, {3075, 9501}, {3075, 9502}, {3075, 9504}, {3075, 9505}, {3075, 9506}, {3075, 9508}, {3076, 9504}, {3076, 9506}, {3076, 9509}, {3077, 9503}, {3077, 9504}, {3077, 9509}},
	"copper": {{3083, 9501}, {3084, 9500}, {3085, 9498}, {3085, 9499}, {3085, 9500}, {3085, 9501}, {3085, 9503}, {3086, 9498}, {3086, 9499}, {3086, 9501}, {3087, 9502}, {3087, 9503}, {3088, 9498}, {3088, 9499}, {3088, 9501}, {3088, 9502}, {3089, 9499}, {3090, 9501}, {3091, 9500}, {3091, 9501}},
}

var actionTexts = map[string]string{
	"fishing":     "Your character is now attempting to catch some shrimp. Sit back for a moment while [he/she] does all the hard work.",
	"woodcutting": "Your character is now attempting to cut down the tree. Sit back for a moment while [he/she] does all the hard work.",
	"firemaking":  "Your character is now attempting to light a fire. This should only take a few seconds.",
	"cooking":     "Your character is now attempting to cook some shrimp. This will only take a few seconds.",
	"baking":      "Your character is now attempting to bake some bread. This will only take a few seconds.",
	"mining":      "Your character is now attempting to mine the rock.<br>This should only take a few seconds.",
	"splash":      "Magic casting<br>You cast a spell! Sadly it didn't have any effect this time, but the more you practice, the better you'll get. Let's try again. Click on the spell to select it and then click on a chicken to cast it. Talk to the instructor if you need more runes.",
}

var appearanceText = []string{"Setting your appearance", "Before you get started, you'll need to set the appearance of your character. Please use the open interface to set your appearance."}

func tabContentChild(tab int) int { return (161 << 16) | (76 + tab) }

func (s *state) unlockedTabs(value int) map[int]bool {
	set := map[int]bool{}
	if value >= stepCompleted {
		for tab := range tabGroup {
			set[tab] = true
		}
		return set
	}
	set[logoutTab] = true
	for from, tab := range unlockTabs {
		if value >= from {
			set[tab] = true
		}
	}
	return set
}

// keepCombatTabLocked re-closes the combat tab a wield re-opened
// before its step.
func (s *state) keepCombatTabLocked(p *game.Player) {
	weapon := -1
	if item := p.Equipment().ItemAt(game.WeaponSlot); item.IsValid() {
		weapon = item.ID()
	}
	s.mu.Lock()
	last, seen := s.lastWeapon[p]
	s.lastWeapon[p] = weapon
	s.mu.Unlock()
	if seen && last == weapon {
		return
	}
	if s.unlockedTabs(s.progress(p))[combatTab] {
		return
	}
	if snd := senderOf(p); snd != nil {
		snd.CloseSubInterface(tabContentChild(combatTab))
	}
	s.mu.Lock()
	if tabs := s.openTabs[p]; tabs != nil {
		delete(tabs, combatTab)
	}
	s.mu.Unlock()
}

func (s *state) syncTabs(p *game.Player, value int) {
	s.mu.Lock()
	tracked := s.openTabs[p]
	s.mu.Unlock()
	if tracked == nil {
		return
	}
	snd := senderOf(p)
	unlocked := s.unlockedTabs(value)
	for tab := range tabGroup {
		s.mu.Lock()
		isOpen := tracked[tab]
		s.mu.Unlock()
		if unlocked[tab] && !isOpen {
			if tab == combatTab {
				game.AssignWeaponInterface(p)
			} else if snd != nil {
				snd.SendSubInterface(tabContentChild(tab), tabGroup[tab], 1)
			}
			if snd != nil {
				snd.SendGameframeTabSetup(tabGroup[tab])
			}
			s.emit("gameframe:tab-mounted", &tabMountedEvent{Player: p, Group: tabGroup[tab]})
			s.mu.Lock()
			tracked[tab] = true
			s.mu.Unlock()
		} else if !unlocked[tab] && isOpen {
			if snd != nil {
				snd.CloseSubInterface(tabContentChild(tab))
			}
			s.mu.Lock()
			delete(tracked, tab)
			s.mu.Unlock()
		}
	}
}

type tabMountedEvent struct {
	Player *game.Player
	Group  int
}

func (s *state) showText(p *game.Player, title, body string) {
	text := pronoun(p, body)
	if title != "" {
		text = "<col=0000ff>" + title + "</col><br>" + text
	}
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendSubInterface(ifaceChatboxText, ifaceText, overlayType)
	snd.SendVarbit(varbitAllowOverlap, 1)
	snd.SendClientScript(scriptText, game.ClientScriptString(text))
	s.mu.Lock()
	s.textUp[p] = true
	s.mu.Unlock()
}

func (s *state) hideText(p *game.Player) {
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitAllowOverlap, 0)
		snd.CloseSubInterface(ifaceChatboxText)
	}
	s.mu.Lock()
	delete(s.textUp, p)
	s.mu.Unlock()
}

func (s *state) showActionText(p *game.Player, key string) {
	text, ok := actionTexts[key]
	if !ok {
		return
	}
	if i := indexOf(text, "<br>"); i >= 0 && !hasPrefix(text, "Your character") {
		s.showText(p, text[:i], text[i+4:])
		return
	}
	s.showText(p, "", text)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func (s *state) showOverlay(p *game.Player, step *stepData) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendSubInterface(overlayAtmosphereUID, ifaceOverlay, overlayType)
	for _, child := range []int{1, 4} {
		snd.SendInterfaceDisplayState((ifaceOverlay<<16)|child, true)
	}
	if step != nil && step.hint >= 0 {
		snd.SendClientScript(scriptHint, game.ClientScriptInt(step.hint))
	}
}

func nearestTile(p *game.Player, tiles [][2]int) [2]int {
	at := p.Location()
	best := tiles[0]
	bestDist := math.Hypot(float64(best[0]-at.X), float64(best[1]-at.Y))
	for _, tile := range tiles[1:] {
		if dist := math.Hypot(float64(tile[0]-at.X), float64(tile[1]-at.Y)); dist < bestDist {
			best, bestDist = tile, dist
		}
	}
	return best
}

// findNPC is the nearest live NPC with id (world list seam, else
// the player's local list).
func (s *state) findNPC(npcID int, p *game.Player) *game.NPC {
	from := p.Location()
	var npcs []*game.NPC
	if s.npcs != nil {
		npcs = s.npcs()
	} else {
		npcs = p.LocalNPCs()
	}
	var found *game.NPC
	best := math.MaxInt
	for _, npc := range npcs {
		if npc == nil || npc.ContentID() != npcID || npc.CurrentHitpoints() <= 0 {
			continue
		}
		at := npc.Location()
		dist := math.MaxInt
		if at.Z == from.Z {
			dist = max(abs(at.X-from.X), abs(at.Y-from.Y))
		}
		if found == nil || dist < best {
			found, best = npc, dist
		}
	}
	return found
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func isFar(p *game.Player, npc *game.NPC) bool {
	from, at := p.Location(), npc.Location()
	return from.Z != at.Z || max(abs(at.X-from.X), abs(at.Y-from.Y)) > hintFollowTiles
}

func (s *state) pointAtNPC(p *game.Player, value int, npc *game.NPC) {
	snd := senderOf(p)
	far := isFar(p, npc)
	at := npc.Location()
	if snd != nil {
		if far {
			snd.SendPacket(hintPacket(2, at.X, at.Y, farNPCArrowHeight, (2&0x07)<<2|(at.Z&0x03)))
		} else {
			snd.SendPacket(hintPacket(1, npc.Index, 0, 0, 0))
		}
	}
	s.mu.Lock()
	s.arrowFollow[p] = &arrowState{value: value, far: far, x: at.X, y: at.Y, index: npc.Index}
	s.mu.Unlock()
}

func (s *state) pointAtRat(p *game.Player, rat *game.NPC) {
	s.mu.Lock()
	s.attackedRat[p] = rat
	s.mu.Unlock()
}

// arrowFor: the ranging step points at the Combat Instructor
// until the bow is handed over.
func (s *state) arrowFor(p *game.Player, step *stepData) *arrow {
	if step.value == stepRatKilled || (step.value == stepRangeRat && !hasItem(p, itemShortbow)) {
		return &arrow{npc: idsCombat[0]}
	}
	return step.arrow
}

func (s *state) showArrow(p *game.Player, step *stepData) {
	snd := senderOf(p)
	if snd != nil {
		snd.SendPacket(hintPacket(0, 0, 0, 0, 0))
	}
	s.mu.Lock()
	delete(s.arrowFollow, p)
	s.mu.Unlock()
	var arr *arrow
	if step != nil {
		arr = s.arrowFor(p, step)
	}
	if snd != nil {
		v := 0
		if arr != nil {
			v = 1
		}
		snd.SendVarbit(varbitHintArrow, v)
	}
	if arr == nil {
		return
	}
	switch {
	case arr.rocks != "":
		ore := itemTinOre
		other := "copper"
		if arr.rocks == "copper" {
			ore, other = itemCopperOre, "tin"
		}
		tiles := rockTiles[arr.rocks]
		if hasItem(p, ore) {
			tiles = rockTiles[other]
		}
		tile := nearestTile(p, tiles)
		if snd != nil {
			snd.SendPacket(hintPacket(2, tile[0], tile[1], arr.height, (2&0x07)<<2))
		}
	case arr.npc >= 0:
		s.mu.Lock()
		rat := s.attackedRat[p]
		s.mu.Unlock()
		var npc *game.NPC
		if arr.npc == npcRat && rat != nil && rat.CurrentHitpoints() > 0 {
			npc = rat
		} else {
			npc = s.findNPC(arr.npc, p)
		}
		if npc != nil {
			s.pointAtNPC(p, step.value, npc)
		}
	case arr.hasTile:
		pos := arrowPositions[arr.position]
		if pos == 0 {
			pos = 2
		}
		if snd != nil {
			snd.SendPacket(hintPacket(2, arr.tile[0], arr.tile[1], arr.height, ((pos & 0x07) << 2)))
		}
	}
}

// followArrow keeps an NPC arrow on its NPC, switching to its
// tile while out of view.
func (s *state) followArrow(p *game.Player) {
	value := s.progress(p)
	step := stepByValue[value]
	if step == nil {
		return
	}
	arr := s.arrowFor(p, step)
	if arr == nil || arr.npc < 0 {
		return
	}
	s.mu.Lock()
	st := s.arrowFollow[p]
	rat := s.attackedRat[p]
	s.mu.Unlock()
	var npc *game.NPC
	if st != nil {
		npc = s.npcByIndex(st.index)
	}
	switchedRat := arr.npc == npcRat && rat != nil && rat.CurrentHitpoints() > 0 && rat != npc
	if st == nil || st.value != value || npc == nil || npc.ContentID() != arr.npc || switchedRat {
		s.showArrow(p, step)
		return
	}
	if npc.CurrentHitpoints() <= 0 {
		return
	}
	far := isFar(p, npc)
	at := npc.Location()
	if st.far != far || (far && (st.x != at.X || st.y != at.Y)) {
		if snd := senderOf(p); snd != nil {
			snd.SendPacket(hintPacket(0, 0, 0, 0, 0))
		}
		s.pointAtNPC(p, value, npc)
	}
}

func (s *state) npcByIndex(index int) *game.NPC {
	var npcs []*game.NPC
	// The world seam is the only index source; without it the
	// arrow simply re-renders through findNPC.
	if s.npcs != nil {
		npcs = s.npcs()
	}
	for _, npc := range npcs {
		if npc != nil && npc.Index == index {
			return npc
		}
	}
	return nil
}

func (s *state) showHighlights(p *game.Player, step *stepData) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendClientScript(scriptClearItemHighlight)
	var highlights []highlight
	if step != nil {
		highlights = step.highlights
	}
	for _, h := range highlights {
		if h.style == callToActionStyle {
			snd.SendClientScript(scriptSideButtonSwitch, game.ClientScriptInt(inventoryTab))
			break
		}
	}
	for _, h := range highlights {
		snd.SendClientScript(scriptHighlightItem,
			game.ClientScriptInt(h.item), game.ClientScriptInt(h.style), game.ClientScriptInt(h.arg))
	}
}

func (s *state) showComponentHighlight(p *game.Player, step *stepData) {
	snd := senderOf(p)
	s.mu.Lock()
	shown := s.compHighlight[p]
	s.mu.Unlock()
	if step != nil && len(step.uiHighlight) > 0 {
		if snd != nil {
			args := make([]game.ClientScriptArg, len(step.uiHighlight))
			for i, v := range step.uiHighlight {
				args[i] = game.ClientScriptInt(v)
			}
			snd.SendClientScript(scriptHighlightComponent, args...)
		}
		s.mu.Lock()
		s.compHighlight[p] = step.uiHighlight
		s.mu.Unlock()
	} else if len(shown) >= 2 {
		if snd != nil {
			snd.SendClientScript(scriptClearCompHighlight,
				game.ClientScriptInt(shown[0]), game.ClientScriptInt(shown[1]))
		}
		s.mu.Lock()
		delete(s.compHighlight, p)
		s.mu.Unlock()
	}
}

func (s *state) openExperience(p *game.Player) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	snd.SendInterface(ifaceExperience)
	snd.SendInterfaceFlagsRange((ifaceExperience<<16)|ifaceExperienceOpt, 0, 3, 1)
}

// stepState applies the withItems alternate once its items are held.
func (s *state) stepState(p *game.Player, step *stepData) *stepData {
	if step == nil || step.withItems == nil {
		return step
	}
	for _, id := range step.withItems.items {
		if p.Inventory().GetAmount(id) <= 0 {
			return step
		}
	}
	alt := *step
	alt.text = step.withItems.text
	alt.hideText = false
	alt.arrow = nil
	alt.highlights = step.withItems.highlights
	return &alt
}

// render draws the whole step.
func (s *state) render(p *game.Player, value int) {
	step := s.stepState(p, stepByValue[value])
	snd := senderOf(p)
	if snd != nil {
		snd.SendVarp(varpProgress, value)
		if step != nil {
			snd.SendVarp(varpProgressOverlay, step.progressOverlay)
		}
	}
	if value >= stepCompleted || step == nil {
		s.finish(p)
		return
	}
	s.showOverlay(p, step)
	designing := value == stepPastExperience && p.GetInterfaceId() == ifaceAppearance
	switch {
	case designing:
		s.showText(p, appearanceText[0], appearanceText[1])
	case step.hideText:
		s.hideText(p)
	case len(step.text) >= 2:
		s.showText(p, step.text[0], step.text[1])
	}
	s.showArrow(p, step)
	s.showFlash(p, step)
	s.syncTabs(p, value)
	if step.flashTab >= 0 {
		s.later(1, func() { s.reflash(p, value) })
	}
	s.showHighlights(p, step)
	s.showComponentHighlight(p, step)
	if value == stepPastExperience && !designing {
		s.openExperience(p)
	}
}

func (s *state) showFlash(p *game.Player, step *stepData) {
	snd := senderOf(p)
	if snd == nil {
		return
	}
	if step.flashTab >= 0 && step.flashTab != inventoryTab {
		snd.SendClientScript(scriptSideButtonSwitch, game.ClientScriptInt(inventoryTab))
	}
	snd.SendVarp(flashSetupVarp, 1)
	snd.SendVarbit(varbitFlashSide, 0)
	v := 0
	if step.flashTab >= 0 {
		v = step.flashTab + 1
	}
	snd.SendVarbit(varbitFlashSide, v)
}

func (s *state) reflash(p *game.Player, value int) {
	if !s.isActive(p) || s.progress(p) != value {
		return
	}
	if step := stepByValue[value]; step != nil && step.flashTab >= 0 {
		s.showFlash(p, step)
	}
}

// finish clears the tutorial UI once the island is done.
func (s *state) finish(p *game.Player) {
	snd := senderOf(p)
	if snd != nil {
		snd.CloseSubInterface(overlayAtmosphereUID)
	}
	s.hideText(p)
	if snd != nil {
		snd.SendPacket(hintPacket(0, 0, 0, 0, 0))
		snd.SendVarbit(varbitHintArrow, 0)
		snd.SendVarbit(varbitFlashSide, 0)
		snd.SendClientScript(scriptClearItemHighlight)
		snd.SendClientScript(scriptClearAllComp, game.ClientScriptInt(3))
	}
	s.mu.Lock()
	delete(s.compHighlight, p)
	delete(s.arrowFollow, p)
	s.mu.Unlock()
	s.syncTabs(p, stepCompleted)
}

// applyUI puts the tutorial UI back on a rebuilt gameframe.
func (s *state) applyUI(p *game.Player) {
	tabs := map[int]bool{}
	for tab := range tabGroup {
		tabs[tab] = true
	}
	s.mu.Lock()
	s.openTabs[p] = tabs
	s.mu.Unlock()
	s.render(p, s.progress(p))
	if snd := senderOf(p); snd != nil {
		snd.SendVarbit(varbitAllowOverlap, 0)
	}
	s.later(1, func() {
		s.mu.Lock()
		up := s.textUp[p]
		s.mu.Unlock()
		if up {
			if snd := senderOf(p); snd != nil {
				snd.SendVarbit(varbitAllowOverlap, 1)
			}
		}
	})
}

func (s *state) onTabClicked(p *game.Player, tab int) bool {
	if !s.isActive(p) {
		return false
	}
	if step := stepByValue[s.progress(p)]; step != nil && step.flashTab == tab {
		s.setProgress(p, step.tabOpens)
	}
	return false
}

// gameframeRoot mirrors resolveGameframeRoot over live attributes.
func gameframeRoot(p *game.Player) int {
	if p.GetAttribute(mobileClientAttr) == true {
		return 601
	}
	if root, ok := attrInt(p.GetAttribute(clientLayoutAttr)); ok {
		if root == 548 || root == 164 || root == 161 {
			return root
		}
	}
	return 161
}

// tabsClickable: without tab buttons we can hear (mobile frame),
// talking to the instructor stands in for the click.
func tabsClickable(p *game.Player) bool {
	_, ok := stones[gameframeRoot(p)]
	return ok
}

func (s *state) registerInterface(api *plugins.Api) {
	api.OnCustomEvent("interface:closed", func(payload any) {
		if ev, ok := payload.(*game.InterfaceClosedEvent); ok && ev.Player != nil && s.isActive(ev.Player) {
			s.reflash(ev.Player, s.progress(ev.Player))
		}
	})
	api.OnPlayerProcess(func(event *plugins.PlayerProcessEvent) {
		p := event.Player
		if p == nil || !s.isActive(p) {
			return
		}
		s.mu.Lock()
		shown := s.shown[p]
		if !shown {
			s.shown[p] = true
		}
		s.mu.Unlock()
		if !shown {
			s.applyUI(p)
		}
		s.keepCombatTabLocked(p)
		s.followArrow(p)
	})
	api.OnInterfaceActionButton([]int{welcomePlayButton}, func(event *plugins.InterfaceActionClickEvent) bool {
		p := event.Player
		s.later(1, func() {
			s.mu.Lock()
			shown := s.shown[p]
			s.mu.Unlock()
			if s.isActive(p) && shown {
				s.applyUI(p)
			}
		})
		return false
	})
	for root, children := range stones {
		for tab, child := range children {
			tab := tab
			api.OnInterfaceActionButton([]int{(root << 16) | child}, func(event *plugins.InterfaceActionClickEvent) bool {
				return s.onTabClicked(event.Player, tab)
			})
		}
	}
}
