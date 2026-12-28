package achievementdiaries

import (
	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Emotes (plugins/interface/Emotes.plugin.js): the emotes tab
// dispatch, locks (data/emotes.json transcribed — no verbatim
// import approval for that file), unlock persistence, and the
// skillcape/air-guitar/quest-cape resolution. The ClientEmote
// opcode (254, index+loop) routes here through the listeners
// Deps seam as emote:perform, action 2 for loop, 1 otherwise —
// the interface-button actions TS dispatches on.
const (
	emotesGroupID     = 216
	emoteContentsUID  = (emotesGroupID << 16) | 2
	welcomePlayUID    = (378 << 16) | 72
	lastEmoteSlot     = 55
	emoteActionFlags  = (1 << 1) | (1 << 2)
	unlockedAttribute = "emotes:unlocked"
	skillcapeSlot     = 43
	airGuitarSlot     = 44
	questCapeSequence = 4945
	questCapeGraphic  = 816
	questCapeStall    = 15
	airGuitarSequence = 4751
	airGuitarGraphic  = 1239
)

type emoteRow struct {
	sequence  int
	loop      int
	graphic   string
	variants  []int
	skillcape bool
	airGuitar bool
	loopFirst bool
}

var emoteRows = []emoteRow{
	{sequence: 855, loop: 189}, {sequence: 856, loop: 190},
	{sequence: 858, loop: 192}, {sequence: 859, loop: 193},
	{sequence: 857, loop: 191}, {sequence: 863, loop: 197},
	{sequence: 2113, loop: 12056}, {sequence: 862, loop: 196},
	{sequence: 864, loop: 2691}, {sequence: 861, loop: 195},
	{sequence: 2109, loop: 12051}, {sequence: 2111, loop: 12053},
	{sequence: 866, loop: 10048}, {sequence: 2106, loop: 10049},
	{sequence: 2107, loop: 12085}, {sequence: 2108, loop: 10050},
	{sequence: 860, loop: 194}, {sequence: 1374, loop: 3803},
	{sequence: 2105, loop: 12050}, {sequence: 2110, loop: 12052},
	{sequence: 865, loop: 3193}, {sequence: 2112, loop: 12055},
	{sequence: 2127, loop: 12082}, {sequence: 2128, loop: 12074},
	{sequence: 1131, loop: 12068}, {sequence: 1130, loop: 12067},
	{sequence: 1129, loop: 10062}, {sequence: 1128, loop: 12066},
	{sequence: 4276, loop: 12072}, {sequence: 4278, loop: 12080},
	{sequence: 4280, loop: 12073}, {sequence: 4275, loop: 12071},
	{sequence: 3544, loop: 12070}, {sequence: 3543, loop: 12069},
	{sequence: 2836, loop: 12075}, {sequence: 6111, loop: 12057},
	{sequence: 874, loop: 12061}, {sequence: 872, loop: 12060},
	{sequence: 870, loop: 12059}, {sequence: 868, loop: 12058},
	{sequence: 8917, loop: 12064},
	{sequence: 1708, graphic: "hw07_arm_from_the_ground_spotanim"},
	{sequence: 7131, loop: 12062},
	{skillcape: true},
	{airGuitar: true},
	{sequence: 7278}, {sequence: 7533}, {variants: []int{7536, 7537}},
	{sequence: 7751}, {sequence: 8541, loop: 12063},
	{sequence: 9208}, {sequence: 10031, loop: 12065},
	{sequence: 10503, graphic: "hw23_emote_bat_spotanim"},
	{sequence: 10796, loop: 10797},
	{sequence: 10053, loop: 10061, loopFirst: true},
	{sequence: 10051, loop: 10052, loopFirst: true},
}

type skillcapeEmote struct {
	sequence   int
	graphic    int
	stallTicks int
}

var skillcapeEmotes = buildSkillcapeEmotes()

func buildSkillcapeEmotes() map[int]skillcapeEmote {
	rows := []struct {
		items []int
		emote skillcapeEmote
	}{
		{[]int{9747, 9748}, skillcapeEmote{4959, 823, 6}},
		{[]int{9750, 9751}, skillcapeEmote{4981, 828, 15}},
		{[]int{9753, 9754}, skillcapeEmote{4961, 824, 8}},
		{[]int{9756, 9757}, skillcapeEmote{4973, 832, 9}},
		{[]int{9759, 9760}, skillcapeEmote{4979, 829, 10}},
		{[]int{9762, 9763}, skillcapeEmote{4939, 813, 5}},
		{[]int{9765, 9766}, skillcapeEmote{4947, 817, 10}},
		{[]int{9768, 9769}, skillcapeEmote{4971, 833, 6}},
		{[]int{9771, 9772, 13340, 13341}, skillcapeEmote{4977, 830, 7}},
		{[]int{9774, 9775}, skillcapeEmote{4969, 835, 14}},
		{[]int{9777, 9778}, skillcapeEmote{4965, 826, 5}},
		{[]int{9780, 9781}, skillcapeEmote{4949, 818, 13}},
		{[]int{9783, 9784}, skillcapeEmote{4937, 812, 13}},
		{[]int{9786, 9787}, skillcapeEmote{4967, 827, 5}},
		{[]int{9789, 9790}, skillcapeEmote{4953, 820, 12}},
		{[]int{9792, 9793}, skillcapeEmote{4941, 814, 8}},
		{[]int{9795, 9796}, skillcapeEmote{4943, 815, 20}},
		{[]int{9798, 9799}, skillcapeEmote{4951, 819, 12}},
		{[]int{9801, 9802}, skillcapeEmote{4955, 821, 25}},
		{[]int{9804, 9805}, skillcapeEmote{4975, 831, 7}},
		{[]int{9807, 9808}, skillcapeEmote{4957, 822, 20}},
		{[]int{9810, 9811}, skillcapeEmote{4963, 825, 10}},
		{[]int{9948, 9949}, skillcapeEmote{5158, 907, 12}},
		{[]int{31288, 31290}, skillcapeEmote{13077, 3560, 15}},
		{[]int{13069, 19476}, skillcapeEmote{2709, 0, 32}},
		{[]int{13221, 13222, 14204, 14205}, skillcapeEmote{4751, 0, 0}},
		{[]int{13280, 13342, 13329, 21186, 13331, 13333, 13335, 13337, 20760, 21284,
			21285, 24133, 21776, 24232, 21780, 24233, 21784, 24234, 21898, 24135,
			24134, 24855, 27363, 27365, 28902, 28906}, skillcapeEmote{7121, 1286, 8}},
	}
	out := map[int]skillcapeEmote{}
	for _, row := range rows {
		for _, id := range row.items {
			out[id] = row.emote
		}
	}
	return out
}

type emoteLock struct {
	varbit  string
	varp    string
	min     int
	values  []int
	message string
}

// emoteLocks transcribes data/emotes.json locks (script 702's
// tests). Slots 0-21 and 54 have no lock; 43/44 resolve in
// code.
var emoteLocks = map[int]emoteLock{
	22: {varbit: "lost_tribe_quest", min: 7, message: "This emote can be unlocked during the Lost Tribe quest."},
	23: {varbit: "lost_tribe_quest", min: 7, message: "This emote can be unlocked during the Lost Tribe quest."},
	24: {varbit: "emote_glassbox", message: "This emote can be unlocked during the mime random event."},
	25: {varbit: "emote_climbrope", message: "This emote can be unlocked during the mime random event."},
	26: {varbit: "emote_lean", message: "This emote can be unlocked during the mime random event."},
	27: {varbit: "emote_glasswall", message: "This emote can be unlocked during the mime random event."},
	28: {varbit: "sos_emote_idea", message: "You can't use that emote yet - visit the Stronghold of Security to unlock it."},
	29: {varbit: "sos_emote_stamp", message: "You can't use that emote yet - visit the Stronghold of Security to unlock it."},
	30: {varbit: "sos_emote_flap", message: "You can't use that emote yet - visit the Stronghold of Security to unlock it."},
	31: {varbit: "sos_emote_doh", message: "You can't use that emote yet - visit the Stronghold of Security to unlock it."},
	32: {varbit: "emote_zombie_walk", message: "This emote can be unlocked during the gravedigger random event."},
	33: {varbit: "emote_zombie_dance", message: "This emote can be unlocked during the gravedigger random event."},
	34: {varbit: "emote_terrified", message: "This emote can be unlocked by doing a Halloween seasonal event."},
	35: {varbit: "emote_bunny_hop", message: "This emote can be unlocked by doing an Easter seasonal event."},
	36: {varbit: "emote_drilldemon", message: "You can't use that emote yet - complete the Drill Demon event to unlock them."},
	37: {varbit: "emote_drilldemon", message: "You can't use that emote yet - complete the Drill Demon event to unlock them."},
	38: {varbit: "emote_drilldemon", message: "You can't use that emote yet - complete the Drill Demon event to unlock them."},
	39: {varbit: "emote_drilldemon", message: "You can't use that emote yet - complete the Drill Demon event to unlock them."},
	40: {varbit: "emote_flex", message: "You can unlock this emote by completing Checkal's task in Below Ice Mountain."},
	41: {varbit: "emote_zombie_hand", message: "This emote can be unlocked by doing a Halloween seasonal event."},
	42: {varbit: "emote_ash", message: "This emote can be unlocked by doing a Halloween seasonal event."},
	45: {varbit: "emote_uri_transform", message: "This emote can be unlocked by completing at least 300 hard clue scrolls."},
	46: {varbit: "emote_hotline_bling", message: "This emote can be unlocked by doing a birthday event."},
	47: {varbit: "emote_gangnam", message: "This emote can be unlocked by doing a birthday event."},
	48: {varbit: "emote_premier_club_2018", message: "This emote is unlocked upon creating an account."},
	49: {varbit: "emote_explore", message: "This emote can be unlocked by completing at least 600 beginner clue scrolls."},
	50: {varbit: "poh_leaguehall_outfitstand_relichunter_type", values: []int{3, 6, 9, 12, 15, 18},
		message: "You can't use that emote unless you have stored a tier 3 relichunter outfit on the outfitstand in your player owned house League Hall."},
	51: {varbit: "emote_party", message: "This emote can be unlocked by doing a birthday event."},
	52: {varbit: "emote_trick", message: "This emote can be unlocked by doing a Halloween event."},
	53: {varp: "colosseum_glory", min: 20000,
		message: "This emote is unlocked by reaching <col=ff0000>Grand Champion</col> status in the Fortis Colosseum."},
	55: {varbit: "emote_crab", message: "This emote can be unlocked by charting the monument on Wintumber Isle."},
}

var unlockableVarbits = func() map[string]bool {
	out := map[string]bool{}
	for _, lock := range emoteLocks {
		if lock.varbit != "" {
			out[lock.varbit] = true
		}
	}
	return out
}()

// cacheDefs resolves varbit/varp/spotanim names; installed by
// SetCacheDefinitions (the equipmentstats precedent). Nil
// leaves locks unreadable (value 0, locked) and graphics
// unresolved, fail-closed.
var cacheDefs *cache.CacheDefinitions

// SetCacheDefinitions installs the cache definitions.
func SetCacheDefinitions(defs *cache.CacheDefinitions) { cacheDefs = defs }

func unlockedVarbits(player *game.Player) []string {
	return stringList(player.GetAttribute(unlockedAttribute))
}

func (s *state) emoteUnlocked(player *game.Player, lock emoteLock) bool {
	value := 0
	if cacheDefs != nil {
		if lock.varp != "" {
			if id, ok, err := cacheDefs.GetVarpId(lock.varp); err == nil && ok {
				if reader, ok := player.Session.(interface{ GetVarp(int) int }); ok {
					value = reader.GetVarp(id)
				}
			}
		} else if id, ok, err := cacheDefs.GetVarbitId(lock.varbit); err == nil && ok {
			if send := senderOf(player); send != nil {
				value = send.GetVarbit(id)
			}
		}
	}
	if lock.values != nil {
		for _, candidate := range lock.values {
			if value == candidate {
				return true
			}
		}
		return false
	}
	min := lock.min
	if min == 0 {
		min = 1
	}
	return value >= min
}

// unlockEmote answers emotes:unlock.
func (s *state) unlockEmote(payload any) {
	player := payloadPlayer(payload)
	varbit, _ := payloadString(payload, "Varbit")
	if player == nil || !unlockableVarbits[varbit] || cacheDefs == nil {
		return
	}
	id, ok, err := cacheDefs.GetVarbitId(varbit)
	if err != nil || !ok {
		return
	}
	saved := unlockedVarbits(player)
	for _, existing := range saved {
		if existing == varbit {
			return
		}
	}
	player.SetAttribute(unlockedAttribute, append(saved, varbit))
	sendVarbit(player, id, 1)
	setPayloadField(payload, "Unlocked", true)
}

func (s *state) restoreEmoteUnlocks(player *game.Player) {
	if cacheDefs == nil {
		return
	}
	for _, varbit := range unlockedVarbits(player) {
		if id, ok, err := cacheDefs.GetVarbitId(varbit); err == nil && ok {
			sendVarbit(player, id, 1)
		}
	}
}

func enableEmoteActions(player *game.Player) {
	if send := senderOf(player); send != nil {
		send.SendInterfaceFlagsRange(emoteContentsUID, 0, lastEmoteSlot, emoteActionFlags)
	}
}

type resolvedEmote struct {
	sequence   int
	graphic    int
	hasGraphic bool
	stallTicks int
}

func (s *state) resolveSkillcapeEmote(player *game.Player) (resolvedEmote, bool) {
	cape := player.Equipment().Get(game.CapeSlot)
	if cape.ID() <= 0 {
		return resolvedEmote{}, false
	}
	if cape.ID() == 9813 || cape.ID() == 13068 { // quest point cape (t)
		request := map[string]any{"player": player, "canUse": false}
		s.emit("quest-cape:can-use", request)
		if canUse, _ := request["canUse"].(bool); canUse {
			return resolvedEmote{questCapeSequence, questCapeGraphic, true, questCapeStall}, true
		}
		return resolvedEmote{}, false
	}
	if cape.ID() == 13221 || cape.ID() == 13222 || cape.ID() == 14204 || cape.ID() == 14205 {
		request := map[string]any{"player": player, "unlocked": false}
		s.emit("music:air-guitar-unlocked", request)
		if unlocked, _ := request["unlocked"].(bool); unlocked {
			return resolvedEmote{sequence: airGuitarSequence, graphic: airGuitarGraphic, hasGraphic: true}, true
		}
		return resolvedEmote{}, false
	}
	emote, ok := skillcapeEmotes[cape.ID()]
	if !ok {
		return resolvedEmote{}, false
	}
	return resolvedEmote{emote.sequence, emote.graphic, emote.graphic != 0, emote.stallTicks}, true
}

func (s *state) resolveEmote(player *game.Player, slot, action int) (resolvedEmote, bool) {
	row := emoteRows[slot]
	if row.skillcape {
		return s.resolveSkillcapeEmote(player)
	}
	if row.airGuitar {
		request := map[string]any{"player": player, "unlocked": false}
		s.emit("music:air-guitar-unlocked", request)
		if unlocked, _ := request["unlocked"].(bool); unlocked {
			return resolvedEmote{sequence: airGuitarSequence, graphic: airGuitarGraphic, hasGraphic: true}, true
		}
		return resolvedEmote{}, false
	}
	if row.variants != nil {
		s.mu.Lock()
		index := s.emoteVariants[player]
		s.emoteVariants[player] = (index + 1) % len(row.variants)
		s.mu.Unlock()
		return resolvedEmote{sequence: row.variants[index]}, true
	}
	loopSelected := action == 2
	if row.loopFirst {
		loopSelected = action == 1
	}
	sequence := row.sequence
	if loopSelected && row.loop != 0 {
		sequence = row.loop
	}
	resolved := resolvedEmote{sequence: sequence}
	if row.graphic != "" && cacheDefs != nil {
		if id, ok, err := cacheDefs.GetSpotanimId(row.graphic); err == nil && ok {
			resolved.graphic, resolved.hasGraphic = id, true
		}
	}
	return resolved, true
}

// performEmote is Emotes.performEmote.
func (s *state) performEmote(player *game.Player, slot, action int) bool {
	if player == nil || slot < 0 || slot > lastEmoteSlot {
		return false
	}
	if combat := player.GetCombat(); combat != nil && combat.IsAnimationStalled() {
		return true
	}
	if player.Busy() || game.InCombat(&player.Mobile) ||
		(emoteRows[slot].skillcape && player.MovementQueue().IsMovementBlocked()) {
		player.SendMessage("You cannot do this right now.")
		return true
	}
	if lock, ok := emoteLocks[slot]; ok && !s.emoteUnlocked(player, lock) {
		chain := game.NewDialogueChainBuilder()
		chain.Add(game.NewStatementDialogue(0, lock.message))
		player.GetDialogueManager().StartDialogues(chain)
		return true
	}
	emote, ok := s.resolveEmote(player, slot, action)
	if !ok {
		if emoteRows[slot].airGuitar {
			player.SendMessage("You need the Music cape to perform Air Guitar.")
			return true
		}
		cape := player.Equipment().Get(game.CapeSlot)
		if cape.ID() == 9813 || cape.ID() == 13068 {
			player.SendMessage("You need to complete every quest before performing the Quest point cape emote.")
			return true
		}
		player.SendMessage("You need to be wearing a skillcape in order to perform that emote.")
		return true
	}
	permission := map[string]any{
		"player": player, "slot": slot, "sequence": emote.sequence, "allow": true,
	}
	s.emit("player:can-emote", permission)
	if allow, _ := permission["allow"].(bool); !allow {
		return true
	}
	player.Skills().StopSkillable()
	player.MovementQueue().Reset(true)
	player.PerformAnimation(emote.sequence, 0)
	if emote.stallTicks > 0 {
		if combat := player.GetCombat(); combat != nil {
			combat.SetAnimationStall(emote.stallTicks)
		}
	}
	s.emit("player:emote", map[string]any{
		"player": player, "slot": slot, "sequence": emote.sequence,
	})
	if emote.hasGraphic {
		player.PerformGraphic(emote.graphic, 0, 0)
	}
	return true
}

func (s *state) emoteButtonClicked(event *plugins.InterfaceActionClickEvent) bool {
	action := event.Action
	if event.HasOpID {
		action = event.OpID
	}
	return s.performEmote(event.Player, event.Slot, action)
}

// emotePerformRequest answers emote:perform (the ClientEmote
// opcode route).
func (s *state) emotePerformRequest(payload any) {
	player := payloadPlayer(payload)
	slot, slotOK := payloadInt(payload, "Slot")
	action, _ := payloadInt(payload, "Action")
	if player != nil && slotOK {
		s.performEmote(player, slot, action)
	}
}

var emotesPlugin = plugins.Plugin{
	Name:        "Emotes",
	Description: "Emotes tab: plays the emote animations, locks emotes until earned, and restores unlocked emotes at login.",
	Register: func(api *plugins.Api) {
		shared.api = api
		api.PersistAttribute(unlockedAttribute, []string{})
		api.OnCustomEvent("emotes:unlock", shared.unlockEmote)
		api.OnCustomEvent("emote:perform", shared.emotePerformRequest)
		api.OnPlayerLogin(func(event *plugins.PlayerLoginEvent) {
			shared.restoreEmoteUnlocks(event.Player)
			// TS defers a microtask past the gameframe mount;
			// bootstrap-complete is Go's post-mount point, and
			// the welcome Play button / tab remount reapply.
			enableEmoteActions(event.Player)
		})
		api.OnCustomEvent("player:bootstrap-complete", func(payload any) {
			if player := payloadPlayer(payload); player != nil {
				enableEmoteActions(player)
			}
		})
		api.OnInterfaceActionButton([]int{welcomePlayUID}, func(event *plugins.InterfaceActionClickEvent) bool {
			enableEmoteActions(event.Player)
			return false
		})
		api.OnCustomEvent("gameframe:tab-mounted", func(payload any) {
			if group, ok := payloadInt(payload, "group"); ok && group == emotesGroupID {
				if player := payloadPlayer(payload); player != nil {
					enableEmoteActions(player)
				}
			}
		})
		api.OnInterfaceActionButton([]int{emoteContentsUID}, shared.emoteButtonClicked)
	},
}
