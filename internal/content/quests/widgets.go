package quests

import (
	"regexp"
	"strconv"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Quest list / journal / overview / completion widgets
// (QuestRuntime.js widget half): the native side-journal
// list 399 (cache CS2 owns rows and headers; the server
// sends flags + header varbits), the journal overlay
// 119, the overview 782, and the completion scroll 153.

const (
	questListGroup     = 399
	questListEntryUID  = (questListGroup << 16) | 7
	questListEntryFlag = 0x3e // native OP1-5

	questPointsTotalVarbit    = 1782
	questsCompletedVarbit     = 6347
	questsTotalVarbit         = 11877
	miniquestsCompletedVarbit = 14162

	journalGroup         = 119
	journalTitleChild    = 5
	journalCloseChild    = 8
	journalSwitchChild   = 9
	journalFirstLine     = 11
	varpQJLines          = 4398
	scriptQJReset        = 5240
	scriptQJScroll       = 2523
	latestQuestJournal   = 3679
	journalTextColour    = "<col=000080>"
	overviewGroup        = 782
	overviewShowMapSlot  = 1
	scriptOverviewSetup  = 6821
	worldMapNoClick      = (595 << 16) | 3
	scriptWorldMapMark   = 3331
	scriptWikiLookup     = 3300
	completedGroup       = 153
	completedTitleChild  = 3
	completedNameChild   = 4
	completedRewardChild = 5
	completedPointsChild = 6
	completedFirstLine   = 8
	completedLineCount   = 8
	completedCloseChild  = 16
	floaterOverlayUID    = (161 << 16) | 18
	scriptMainModal      = 2524
)

// questShopVersion matches a shop version named after a
// quest (QUEST_SHOP_VERSION).
var questShopVersion = regexp.MustCompile(`\((?:(After|During|Before) )?([^()]+)\)$`)

// startSentencePattern is START_SENTENCE.
var startSentencePattern = regexp.MustCompile(`^I can start this (?:mini)?quest by (.+)$`)

// tagPattern strips markup for startSentence's plain
// reads.
var tagPattern = regexp.MustCompile(`<[^>]*>`)

// sentenceEndPattern is startSentence's line-end test.
var sentenceEndPattern = regexp.MustCompile(`[.!?]\s*$`)

// questSender is the session surface the widgets send
// through (PacketSender).
type questSender interface {
	SendString(text string, uid int)
	SendInterfaceFlagsRange(uid, from, to, flags int)
	SendItemOnInterfaces(uid, itemID, amount int)
	SendInterfaceScriptWithArgs(scriptID int, args ...game.ClientScriptArg)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendInterface(id int)
	SendInterfaceRemoval()
	SendJingle(id, delay int)
	SendVarp(id, value int)
	GetVarp(id int) int
	SendVarbit(id, value int)
	GetVarbit(id int) int
	ToggleWorldMap(loc game.Location)
	IsWorldMapOpen() bool
}

// questSenderOf asserts the player's session as a
// questSender; nil when unattached.
func questSenderOf(p *game.Player) questSender {
	if p == nil || p.Session == nil {
		return nil
	}
	sender, _ := p.Session.(questSender)
	return sender
}

// ---- quest list ----

// refreshQuestList sends the quest list and its row
// flags; during a login hold it only marks the request.
func (rt *runtime) refreshQuestList(p *game.Player, force bool) {
	if p == nil {
		return
	}
	rt.mu.Lock()
	if _, held := rt.loginHold[p]; held {
		rt.loginHold[p] = true
		rt.mu.Unlock()
		return
	}
	rt.mu.Unlock()
	rt.sendQuestList(p, force)
}

// sendQuestList sends the row flags (0..max cache id)
// when forced or the range changed, then the header
// stats (sendQuestList).
func (rt *runtime) sendQuestList(p *game.Player, force bool) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	if max, ok := rt.metadata.MaxID(); ok {
		rt.mu.Lock()
		previous, sent := rt.sentMax[p]
		send := force || !sent || previous != max
		if send {
			rt.sentMax[p] = max
		}
		rt.mu.Unlock()
		if send {
			sender.SendInterfaceFlagsRange(questListEntryUID, 0, max, questListEntryFlag)
		}
	}
	rt.sendQuestHeaderStats(p)
}

// sendQuestHeaderStats sends the header varbits the
// cache CS2 renders "Quest Points: X/Y" and "Completed:
// X/Y" from (sendQuestHeaderStats). Earned QP is the
// saved gameplay value; the totals describe the cache
// list.
func (rt *runtime) sendQuestHeaderStats(p *game.Player) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	var all, main []*Row
	for _, row := range rt.metadata.Rows() {
		if !row.Released() {
			continue
		}
		all = append(all, row)
		if row.Type == 0 && !row.HasParent() {
			main = append(main, row)
		}
	}
	completed := func(questType int) int {
		count := 0
		for _, quest := range rt.quests {
			row := rt.metadata.RowForQuest(quest.def.Name)
			if row == nil || row.Type != questType || row.HasParent() {
				continue
			}
			if !row.EndStatePresent || row.EndState < 0 {
				continue
			}
			value, ok := questClientValue(sender, quest)
			if ok && value >= row.EndState {
				count++
			}
		}
		return count
	}
	sender.SendVarp(questPointsVarp, attrInt(p.GetAttribute(questPointsAttribute)))
	total := 0
	for _, row := range all {
		total += row.QuestPoints
	}
	sender.SendVarbit(questPointsTotalVarbit, total)
	sender.SendVarbit(questsCompletedVarbit, completed(0))
	sender.SendVarbit(questsTotalVarbit, len(main))
	sender.SendVarbit(miniquestsCompletedVarbit, completed(1))
}

// questClientValue reads a quest's varp/varbit as last
// sent to the client (the header count's value).
func questClientValue(sender questSender, quest *Quest) (int, bool) {
	if quest.def.HasVarbit {
		return sender.GetVarbit(quest.def.VarbitID), true
	}
	if quest.def.HasVarp {
		return sender.GetVarp(quest.def.VarpID), true
	}
	return 0, false
}

// questListAction is a native row op (questListAction):
// OP1 view info, OP2 read journal, OP3 show on map,
// OP4/5 wiki lookup. The slot is the cache `id` column.
func (rt *runtime) questListAction(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	op := 2
	if event.HasOpID {
		op = event.OpID
	} else {
		op = event.Action
	}
	if op < 1 || op > 5 {
		return true // pin journal is not enabled by live OP1-5 events
	}
	if !event.HasSlot {
		return true
	}
	row := rt.metadata.RowByCacheID(event.Slot)
	if row == nil || !row.Released() {
		return true
	}
	player := event.Player
	if op == 3 {
		rt.showQuestStartOnMap(player, row)
		return true
	}
	if op == 4 || op == 5 {
		if row.DisplayName != "" {
			name := row.DisplayName
			if op == 5 {
				name += "/Quick guide"
			}
			if sender := questSenderOf(player); sender != nil {
				sender.SendInterfaceScriptWithArgs(scriptWikiLookup,
					game.ClientScriptString("Search"), game.ClientScriptString(""),
					game.ClientScriptString(""), game.ClientScriptString(""),
					game.ClientScriptString(name))
			}
		}
		return true
	}
	quest := rt.metadata.NativeIndex(rt.quests)[event.Slot]
	start := questStartText[row.DisplayName]
	if op == 1 && start == "" && quest != nil {
		// View info always uses the unstarted journal,
		// without changing the saved stage.
		start = startSentence(row, rt.journalLines(quest, player, row, 0, true))
	}
	if op == 1 && start != "" {
		rt.openOverview(player, row.DisplayName, row, start)
	} else if quest != nil {
		rt.openJournal(player, quest, row)
	} else if start != "" {
		rt.openOverview(player, row.DisplayName, row, start)
	}
	return true
}

// closeFloater closes the floater overlay (journal /
// overview close and switch-view).
func (rt *runtime) closeFloater(event *plugins.InterfaceActionClickEvent) bool {
	if event != nil && event.Player != nil {
		if sender := questSenderOf(event.Player); sender != nil {
			sender.CloseSubInterface(floaterOverlayUID)
		}
	}
	return true
}

// closeScroll closes the completion scroll.
func (rt *runtime) closeScroll(event *plugins.InterfaceActionClickEvent) bool {
	if event != nil && event.Player != nil {
		if sender := questSenderOf(event.Player); sender != nil {
			sender.SendInterfaceRemoval()
		}
	}
	return true
}

// showStartOnMap is the overview's "Show on Map" line.
func (rt *runtime) showStartOnMap(event *plugins.InterfaceActionClickEvent) bool {
	if event == nil || event.Player == nil {
		return true
	}
	if event.HasSlot && event.Slot == overviewShowMapSlot {
		rt.mu.Lock()
		row := rt.overviews[event.Player]
		rt.mu.Unlock()
		rt.showQuestStartOnMap(event.Player, row)
	}
	return true
}

// showQuestStartOnMap marks the quest's start on the
// world map (showQuestStartOnMap).
func (rt *runtime) showQuestStartOnMap(p *game.Player, row *Row) {
	if row == nil || !row.StartCoordPresent || row.StartCoord < 0 {
		return
	}
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	if !sender.IsWorldMapOpen() {
		sender.ToggleWorldMap(p.Location())
	}
	mapElement := -1
	if row.MapElementPresent {
		mapElement = row.MapElement
	}
	sender.SendInterfaceScriptWithArgs(scriptWorldMapMark,
		game.ClientScriptInt(worldMapNoClick),
		game.ClientScriptInt(row.StartCoord),
		game.ClientScriptInt(mapElement))
}

// ---- journal ----

// journalLines renders a quest's journal lines; with
// view set the stage reads as given (the stage-0 view),
// else the player's saved stage.
func (rt *runtime) journalLines(quest *Quest, p *game.Player, row *Row, stage int, view bool) []string {
	if quest.def.BuildJournal == nil {
		return nil
	}
	if !view {
		stage = quest.GetStage(p)
	}
	return quest.def.BuildJournal(p, quest, stage, row)
}

// openJournal opens the journal overlay: the overview
// for a quest not started yet (when it has a start
// sentence), else the progress lines (openJournal).
func (rt *runtime) openJournal(p *game.Player, quest *Quest, row *Row) {
	lines := rt.journalLines(quest, p, row, 0, false)
	if row != nil && !quest.IsStarted(p) {
		if start := startSentence(row, lines); start != "" {
			name := row.DisplayName
			if name == "" {
				name = quest.def.Name
			}
			rt.openOverview(p, name, row, start)
			return
		}
	}
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	if row != nil {
		sender.SendVarp(latestQuestJournal, row.RowID)
	}
	sender.SendVarp(varpQJLines, len(lines))
	sender.SendSubInterface(floaterOverlayUID, journalGroup, 0)
	sender.SendInterfaceFlagsRange((journalGroup<<16)|journalCloseChild, -1, -1, 1<<1)
	sender.SendInterfaceFlagsRange((journalGroup<<16)|journalSwitchChild, -1, -1, 1<<1)
	sender.SendInterfaceScriptWithArgs(scriptQJReset)
	title := quest.def.Name
	if row != nil && row.DisplayName != "" {
		title = row.DisplayName
	}
	sender.SendString("<col=7f0000>"+title+"</col>", (journalGroup<<16)|journalTitleChild)
	for index, line := range lines {
		sender.SendString(journalText(line), (journalGroup<<16)|(journalFirstLine+index))
	}
	sender.SendInterfaceScriptWithArgs(scriptQJScroll,
		game.ClientScriptInt(0), game.ClientScriptInt(len(lines)))
}

// journalText renders a journal line as live OSRS sends
// it: navy text, highlights returning to navy; struck
// lines and the red QUEST COMPLETE keep their own.
func journalText(line string) string {
	if line == "" || strings.HasPrefix(line, "<str>") || strings.Contains(line, "<col=ff0000>") {
		return line
	}
	return journalTextColour + strings.ReplaceAll(line, "</col>", journalTextColour)
}

// startSentence is how the overview says the quest
// starts, after "I can start this quest by": the data
// file first, else the quest's own not-started journal
// line (which may wrap). "" when neither has one.
func startSentence(row *Row, lines []string) string {
	if row == nil {
		return ""
	}
	if known := questStartText[row.DisplayName]; known != "" {
		return known
	}
	plain := func(line string) string { return tagPattern.ReplaceAllString(line, "") }
	first := -1
	for i, line := range lines {
		if startSentencePattern.MatchString(line) {
			first = i
			break
		}
	}
	if first < 0 {
		return ""
	}
	last := first
	for last < len(lines)-1 && !sentenceEndPattern.MatchString(plain(lines[last])) && plain(lines[last+1]) != "" {
		last++
	}
	sentence := strings.Join(lines[first:last+1], " ")
	sentence = strings.Join(strings.Fields(sentence), " ")
	match := startSentencePattern.FindStringSubmatch(strings.ReplaceAll(sentence, "</col>", journalTextColour))
	if match == nil {
		return ""
	}
	return match[1]
}

// openOverview opens the quest overview (openOverview):
// the setup script draws the start point, difficulty,
// length and requirements from the cache row; the server
// sends only the start sentence.
func (rt *runtime) openOverview(p *game.Player, name string, row *Row, start string) {
	sender := questSenderOf(p)
	if sender == nil || row == nil {
		return
	}
	combatLevel := 3
	if skills := p.Skills(); skills != nil {
		combatLevel = skills.CombatLevel()
	}
	uid := func(child int) int { return (overviewGroup << 16) | child }
	sender.SendVarp(latestQuestJournal, row.RowID)
	sender.SendSubInterface(floaterOverlayUID, overviewGroup, 0)
	sender.SendString("<col=7f0000>"+name+"</col>", uid(5))
	sender.SendInterfaceFlagsRange(uid(7), overviewShowMapSlot, overviewShowMapSlot, 1<<1)
	sender.SendInterfaceScriptWithArgs(scriptOverviewSetup,
		game.ClientScriptInt(row.RowID),
		game.ClientScriptString(start),
		game.ClientScriptInt(uid(1)),
		game.ClientScriptInt(uid(7)),
		game.ClientScriptInt(uid(6)),
		game.ClientScriptInt(uid(8)),
		game.ClientScriptInt(uid(2)),
		game.ClientScriptInt(uid(4)),
		game.ClientScriptInt(uid(3)),
		game.ClientScriptInt(combatLevel))
	rt.mu.Lock()
	rt.overviews[p] = row
	rt.mu.Unlock()
}

// ---- completion scroll ----

// rewardLines is the scroll's reward groups after the
// quest points (rewardLines), sliced to the line count.
func rewardLines(quest *Quest) []string {
	lines := []string{"You are awarded:"}
	points := quest.def.QuestPoints
	line := strconv.Itoa(points) + " Quest Point"
	if points != 1 {
		line += "s"
	}
	lines = append(lines, line)
	xp := make([]string, 0, len(quest.def.XPRewards))
	for _, reward := range quest.def.XPRewards {
		xp = append(xp, groupThousands(reward.Amount)+" "+reward.Label+" XP")
	}
	var item []string
	if quest.def.RewardItemLabel != "" {
		item = []string{quest.def.RewardItemLabel}
	}
	groups := map[string][]string{"xp": xp, "item": item, "other": quest.def.OtherRewards}
	order := quest.def.RewardOrder
	if order == nil {
		order = []string{"xp", "item", "other"}
	}
	for _, group := range order {
		lines = append(lines, groups[group]...)
	}
	if len(lines) > completedLineCount {
		lines = lines[:completedLineCount]
	}
	return lines
}

// groupThousands formats an integer with en-US grouping
// (toLocaleString("en-US")).
func groupThousands(n int) string {
	negative := n < 0
	if negative {
		n = -n
	}
	digits := strconv.Itoa(n)
	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

// openCompletedScroll opens the completion scroll
// (openCompletedScroll).
func (rt *runtime) openCompletedScroll(p *game.Player, quest *Quest, questPoints int) {
	sender := questSenderOf(p)
	if sender == nil {
		return
	}
	sender.SendInterfaceRemoval()
	// The main modal's backdrop goes back to none, so one
	// an earlier modal set does not show around the scroll.
	sender.SendInterfaceScriptWithArgs(scriptMainModal,
		game.ClientScriptInt(-1), game.ClientScriptInt(-1))
	sender.SendInterface(completedGroup)
	sender.SendInterfaceFlagsRange((completedGroup<<16)|completedCloseChild, -1, -1, 1<<1)
	sender.SendString("Congratulations!", (completedGroup<<16)|completedTitleChild)
	sender.SendString("You have completed "+quest.def.Name+"!", (completedGroup<<16)|completedNameChild)
	if itemID, ok := scrollItemID(quest, p); ok {
		sender.SendItemOnInterfaces((completedGroup<<16)|completedRewardChild, itemID, 1)
	}
	sender.SendString("Quest points: "+strconv.Itoa(questPoints), (completedGroup<<16)|completedPointsChild)
	lines := rewardLines(quest)
	for i := 0; i < completedLineCount; i++ {
		text := ""
		if i < len(lines) {
			text = lines[i]
		}
		sender.SendString(text, (completedGroup<<16)|(completedFirstLine+i))
	}
}

// scrollItemID resolves the scroll's reward picture.
func scrollItemID(quest *Quest, p *game.Player) (int, bool) {
	if quest.def.ScrollItemFunc != nil {
		return quest.def.ScrollItemFunc(p)
	}
	if quest.def.ScrollItemID != nil {
		return *quest.def.ScrollItemID, true
	}
	if quest.def.RewardItemID != nil {
		return *quest.def.RewardItemID, true
	}
	return 0, false
}

// showCompletedScroll defers the scroll at least a tick
// and polls until no chatbox is up: the hand-in dialogue
// closes the interface right after the action returns
// and would wipe a scroll opened now. A player who logs
// out while waiting gets no scroll.
func (rt *runtime) showCompletedScroll(p *game.Player, quest *Quest, questPoints int) {
	if p == nil || !p.IsRegistered() {
		return
	}
	tm := rt.taskManager()
	if tm == nil {
		rt.openCompletedScroll(p, quest, questPoints)
		return
	}
	tm.Schedule(game.NewTask(1, func(cycle int64) bool {
		if !p.IsRegistered() {
			return true
		}
		if rt.chatboxOpen(p) {
			rt.showCompletedScroll(p, quest, questPoints)
			return true
		}
		rt.openCompletedScroll(p, quest, questPoints)
		return true
	}))
}

// chatboxOpen reports whether the player has a chatbox
// up: a running dialogue or a multi-option prompt.
func (rt *runtime) chatboxOpen(p *game.Player) bool {
	if dm := p.GetDialogueManager(); dm != nil && dm.IsActive() {
		return true
	}
	if rt.api != nil {
		if prompts := rt.api.MultiChatboxPrompt(); prompts != nil {
			if _, _, ok := prompts.GetPending(p); ok {
				return true
			}
		}
	}
	return false
}

// HasQuestJournal is QuestRuntime.hasQuestJournal: whether
// the quest table id has a journal to open (a registered quest
// resolves from the row, or start text exists), for other
// interfaces that link to a quest (SkillGuide's Quest XP tab).
func HasQuestJournal(id int) bool {
	row := shared.metadata.RowByCacheID(id)
	if row == nil || !row.Released() {
		return false
	}
	if _, ok := shared.metadata.NativeIndex(shared.quests)[id]; ok {
		return true
	}
	return questStartText[row.DisplayName] != ""
}

// OpenQuestJournal is QuestRuntime.openQuestJournal: the
// quest list's "Read journal" by quest table id.
func OpenQuestJournal(p *game.Player, id int) {
	if p == nil {
		return
	}
	shared.questListAction(&plugins.InterfaceActionClickEvent{
		Player: p, Slot: id, HasSlot: true, OpID: 2, HasOpID: true,
	})
}
