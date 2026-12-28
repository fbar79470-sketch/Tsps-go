package upstreamdelta

import (
	"strings"
	"testing"

	"osrs-go-server/internal/content/npcdrops"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// --- fakes (nb-prefixed: sibling files share this package) ---

type nbFakeSession struct {
	messages  []string
	varbits   map[int]int
	chatboxID int
}

func (f *nbFakeSession) SendChatboxInterface(groupID int, _ bool)      { f.chatboxID = groupID }
func (f *nbFakeSession) SendNpcHeadOnInterface(int, int)               {}
func (f *nbFakeSession) SendPlayerHeadOnInterface(int)                 {}
func (f *nbFakeSession) SendInterfaceAnimation(int, int)               {}
func (f *nbFakeSession) SendString(string, int)                        {}
func (f *nbFakeSession) SendClientScript(int, ...game.ClientScriptArg) {}
func (f *nbFakeSession) SendInterfaceFlagsRange(int, int, int, int)    {}
func (f *nbFakeSession) SendItemOnInterfaces(int, int, int)            {}
func (f *nbFakeSession) SendInterfaceScript(int)                       {}
func (f *nbFakeSession) SendInterface(int)                             {}
func (f *nbFakeSession) SendInterfaceRemoval()                         { f.chatboxID = 0 }
func (f *nbFakeSession) IsChatboxInterface(groupID int) bool           { return groupID == f.chatboxID }
func (f *nbFakeSession) WithChatboxOwner(_ any, present func())        { present() }
func (f *nbFakeSession) SendPacket([]byte)                             {}
func (f *nbFakeSession) SendVarbit(id, v int)                          { f.varbits[id] = v }
func (f *nbFakeSession) GetVarbit(id int) int                          { return f.varbits[id] }
func (f *nbFakeSession) SendRunEnergy(int, bool, int, int)             {}
func (f *nbFakeSession) SendDestination(int, int)                      {}
func (f *nbFakeSession) SendVarp(int, int)                             {}
func (f *nbFakeSession) FlushTick(int64) error                         { return nil }
func (f *nbFakeSession) Close(int, string)                             {}
func (f *nbFakeSession) IsOpen() bool                                  { return true }
func (f *nbFakeSession) SendGameMessage(m string)                      { f.messages = append(f.messages, m) }
func (f *nbFakeSession) SendTypedGameMessage(int, string, string)      {}
func (f *nbFakeSession) SendSoundEffect(int, int, int, int)            {}
func (f *nbFakeSession) has(substr string) bool {
	for _, m := range f.messages {
		if strings.Contains(m, substr) {
			return true
		}
	}
	return false
}

type nbFakeItemDefs struct{ names map[int]string }

func (f nbFakeItemDefs) IsStackable(id int) bool   { return id == nbCoinsID }
func (f nbFakeItemDefs) IsNoted(int) bool          { return false }
func (f nbFakeItemDefs) WeightGrams(int) int       { return 0 }
func (f nbFakeItemDefs) EquipmentSlot(int) int     { return -1 }
func (f nbFakeItemDefs) IsDoubleHanded(int) bool   { return false }
func (f nbFakeItemDefs) Requirements(int) []int    { return nil }
func (f nbFakeItemDefs) CombatRequirement(int) int { return 0 }
func (f nbFakeItemDefs) IsTradeable(int) bool      { return false }
func (f nbFakeItemDefs) IsSellable(int) bool       { return false }
func (f nbFakeItemDefs) IsDropable(int) bool       { return false }
func (f nbFakeItemDefs) UnNote(id int) int         { return id }
func (f nbFakeItemDefs) PlaceholderID(int) int     { return -1 }
func (f nbFakeItemDefs) ItemName(id int) string    { return f.names[id] }
func (f nbFakeItemDefs) IsMembersItem(int) bool    { return false }

func nbTestPlayer() (*game.Player, *nbFakeSession) {
	p := game.NewPlayer("tester", game.Location{X: 3200, Y: 3200, Z: 0})
	p.SetRegistered(true)
	p.GetCombat() // binds the player identity, as the pipeline does
	p.SetItemDefinitions(nbFakeItemDefs{names: map[int]string{
		4803: "Rune brutal",
		892:  "Rune arrow",
	}})
	fs := &nbFakeSession{varbits: map[int]int{}}
	p.Session = fs
	return p, fs
}

type nbNamedDef struct{ name string }

func (d nbNamedDef) Name() string                      { return d.name }
func (d nbNamedDef) Size() int                         { return 1 }
func (d nbNamedDef) IsAggressive() bool                { return false }
func (d nbNamedDef) BuildsAggressionTolerance() bool   { return true }
func (d nbNamedDef) CombatFollowDistance() int         { return 7 }
func (d nbNamedDef) AggressionRange(float64) int       { return 0 }
func (d nbNamedDef) HuntRange() int                    { return 3 }
func (d nbNamedDef) CombatLevel() int                  { return 1 }
func (d nbNamedDef) Respawn() int                      { return 25 }
func (d nbNamedDef) Hitpoints() int                    { return 10 }
func (d nbNamedDef) AttackType() definition.CombatType { return definition.CombatTypeMelee }

func nbTestNPC(name string) *game.NPC {
	npc := game.NewNPC(1, game.Location{X: 3201, Y: 3200, Z: 0})
	npc.GetCombat() // binds the NPC identity, as the pipeline does
	npc.SetDefinition(nbNamedDef{name: name})
	return npc
}

type nbFakeSpell struct{ id int }

func (s nbFakeSpell) SpellID() int                    { return s.id }
func (s nbFakeSpell) MaximumHit() int                 { return 15 }
func (s nbFakeSpell) BaseExperience() int             { return 0 }
func (s nbFakeSpell) SplashExperience() int           { return 0 }
func (s nbFakeSpell) AttackSpeed() int                { return 0 }
func (s nbFakeSpell) HitDelay() int                   { return 0 }
func (s nbFakeSpell) CanCast(*game.Player, bool) bool { return true }
func (s nbFakeSpell) CanCastOnTarget(*game.Player, *game.Mobile) bool {
	return true
}
func (s nbFakeSpell) StartCast(*game.Mobile, *game.Mobile)             {}
func (s nbFakeSpell) FinishCast(*game.Mobile, *game.Mobile, bool, int) {}
func (s nbFakeSpell) SpellRadius() int                                 { return 0 }

// nbHubApi loads answerer plugins plus the plugin under test
// on a members hub and returns the captured Api (for emits).
func nbHubApi(t *testing.T, list ...plugins.Plugin) *plugins.Api {
	t.Helper()
	var captured *plugins.Api
	capture := plugins.Plugin{
		Name: "NbCapture",
		Register: func(api *plugins.Api) {
			captured = api
		},
	}
	hub := plugins.NewHub(append([]plugins.Plugin{capture}, list...),
		plugins.HubOptions{MembersWorld: true})
	hub.Load()
	if captured == nil {
		t.Fatal("capture plugin did not register")
	}
	return captured
}

// --- Karim ---

func TestNbKarim(t *testing.T) {
	p, _ := nbTestPlayer()
	cond := func(text string) *bool {
		return nbKarimCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{
				Player: p, NpcID: nbKarimID,
				Pages: []plugins.NpcDialoguePage{{Page: "Karim"}},
			},
			Text: text,
		})
	}
	if got := cond("If the player has no coins:"); got == nil || !*got {
		t.Errorf("no coins condition = %v, want true", got)
	}
	if got := cond("If the player has at least one coin:"); got == nil || *got {
		t.Errorf("one coin condition = %v, want false", got)
	}
	if got := cond("Something else:"); got != nil {
		t.Errorf("unknown condition = %v, want nil", got)
	}
	// Wrong page: no answer.
	if got := nbKarimCondition(&plugins.NpcDialogueConditionEvent{
		NpcDialogueContext: plugins.NpcDialogueContext{
			Player: p, NpcID: nbKarimID,
			Pages: []plugins.NpcDialoguePage{{Page: "Other"}},
		},
		Text: "If the player has no coins:",
	}); got != nil {
		t.Errorf("wrong page condition = %v, want nil", got)
	}

	action := func() *game.NpcDialogueActionEvent {
		e := &game.NpcDialogueActionEvent{
			Player: p, NPCID: nbKarimID, Action: "receive",
			StepID: nbKarimReceiveStep,
			Pages:  []game.TranscriptPageRef{{Page: "Karim"}},
		}
		nbKarimAction(e)
		return e
	}
	// No coins: handled, nothing given.
	if e := action(); !e.Handled || p.Inventory().GetAmount(nbKebabID) != 0 {
		t.Errorf("no-coin receive: handled=%v kebabs=%d", e.Handled, p.Inventory().GetAmount(nbKebabID))
	}
	// One coin, full backpack: spending it frees the slot.
	p.Inventory().Adds(nbCoinsID, 1)
	for p.Inventory().GetFreeSlots() > 0 {
		p.Inventory().Adds(nbKebabID, 1)
	}
	kebabs := p.Inventory().GetAmount(nbKebabID)
	action()
	if p.Inventory().GetAmount(nbCoinsID) != 0 || p.Inventory().GetAmount(nbKebabID) != kebabs+1 {
		t.Errorf("last-coin receive: coins=%d kebabs=%d, want 0/%d",
			p.Inventory().GetAmount(nbCoinsID), p.Inventory().GetAmount(nbKebabID), kebabs+1)
	}
	// Two coins, full backpack: refused, coins kept.
	p.Inventory().DeleteNumber(nbKebabID, 1)
	p.Inventory().Adds(nbCoinsID, 2)
	action()
	if p.Inventory().GetAmount(nbCoinsID) != 2 {
		t.Errorf("full-backpack receive spent coins: %d left", p.Inventory().GetAmount(nbCoinsID))
	}
}

// --- Zogres ---

func TestNbZogreScale(t *testing.T) {
	for _, tc := range []struct {
		name          string
		damage        int
		crumble, brut bool
		want          int
	}{
		{"Zogre", 21, false, false, 5},
		{"Skogre", 3, false, false, 0},
		{"Slash Bash", 40, false, false, 10},
		{"Zogre", 30, true, false, 7},       // halved 15, capped 7
		{"Skogre", 10, true, false, 5},      // halved under cap
		{"Slash Bash", 30, true, false, 15}, // no cap
		{"Zogre", 21, false, true, 21},      // brutal unscaled
	} {
		if got := nbScaleZogreDamage(tc.name, tc.damage, tc.crumble, tc.brut); got != tc.want {
			t.Errorf("%s dmg %d crumble=%v brutal=%v -> %d, want %d",
				tc.name, tc.damage, tc.crumble, tc.brut, got, tc.want)
		}
	}
}

func TestNbZogreHit(t *testing.T) {
	p, _ := nbTestPlayer()
	hit := func(target string, ct plugins.CombatType, dmg int, spellID int) int {
		e := &plugins.CombatHitDamageEvent{
			Attacker: &p.Mobile, Target: &nbTestNPC(target).Mobile,
			CombatType: ct, Accurate: true,
			Damage: game.NewHitDamage(dmg, game.HitMaskRed),
		}
		if spellID != 0 {
			pending := game.NewPendingHit(&p.Mobile, e.Target, nil, 0)
			pending.SetSpell(nbFakeSpell{id: spellID})
			e.Hit = pending
		}
		nbZogreHit(e)
		return e.Damage.(*game.HitDamage).Damage()
	}
	if got := hit("Zogre", plugins.CombatTypeMelee, 21, 0); got != 5 {
		t.Errorf("melee on Zogre = %d, want 5", got)
	}
	if got := hit("Goblin", plugins.CombatTypeMelee, 21, 0); got != 21 {
		t.Errorf("melee on Goblin = %d, want 21", got)
	}
	if got := hit("Zogre", plugins.CombatTypeMagic, 30, nbCrumbleUndeadSpellID); got != 7 {
		t.Errorf("Crumble Undead on Zogre = %d, want 7", got)
	}
	if got := hit("Slash Bash", plugins.CombatTypeMagic, 30, nbCrumbleUndeadSpellID); got != 15 {
		t.Errorf("Crumble Undead on Slash Bash = %d, want 15", got)
	}
	if got := hit("Zogre", plugins.CombatTypeMagic, 30, 1152); got != 7 {
		t.Errorf("other spell on Zogre = %d, want 7 (quartered)", got)
	}
	// Brutal arrows from the ammo slot: full damage.
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(4803, 10))
	p.GetCombat().SetAmmunition(&game.AmmunitionData{ItemID: 4803})
	if got := hit("Zogre", plugins.CombatTypeRanged, 21, 0); got != 21 {
		t.Errorf("brutal on Zogre = %d, want 21", got)
	}
	// Brutal in slot but a weapon's own ammo firing: quartered.
	p.GetCombat().SetAmmunition(&game.AmmunitionData{ItemID: 33596})
	if got := hit("Zogre", plugins.CombatTypeRanged, 21, 0); got != 5 {
		t.Errorf("brutal not firing = %d, want 5", got)
	}
	// Ordinary arrows: quartered.
	p.Equipment().Set(game.AmmunitionSlot, game.NewItem(892, 10))
	p.GetCombat().SetAmmunition(&game.AmmunitionData{ItemID: 892})
	if got := hit("Zogre", plugins.CombatTypeRanged, 21, 0); got != 5 {
		t.Errorf("rune arrow on Zogre = %d, want 5", got)
	}
	// Inaccurate hits untouched.
	e := &plugins.CombatHitDamageEvent{
		Attacker: &p.Mobile, Target: &nbTestNPC("Zogre").Mobile,
		CombatType: plugins.CombatTypeMelee, Accurate: false,
		Damage: game.NewHitDamage(21, game.HitMaskRed),
	}
	nbZogreHit(e)
	if got := e.Damage.(*game.HitDamage).Damage(); got != 21 {
		t.Errorf("inaccurate hit = %d, want 21", got)
	}
}

// --- Pellem ---

func TestNbPellem(t *testing.T) {
	p, fs := nbTestPlayer()
	cond := func(step string) *bool {
		return nbPellemCondition(&plugins.NpcDialogueConditionEvent{
			NpcDialogueContext: plugins.NpcDialogueContext{Player: p, NpcID: nbPellemID},
			Text:               "If the player does have the required items:",
			StepID:             step,
		})
	}
	if got := cond("wzrRaR"); got == nil || *got {
		t.Errorf("empty-inventory condition = %v, want false", got)
	}
	if got := cond("unknown"); got != nil {
		t.Errorf("unknown step condition = %v, want nil", got)
	}
	// Top: 2 sunlight antelope fur + 20,000 coins.
	p.Inventory().Adds(nbSunlightAntelopeFurID, 2)
	p.Inventory().Adds(nbCoinsID, 20000)
	if got := cond("wzrRaR"); got == nil || !*got {
		t.Errorf("stocked condition = %v, want true", got)
	}
	e := &game.NpcDialogueActionEvent{
		Player: p, NPCID: nbPellemID, Kind: "message", StepID: "qWexjB",
	}
	nbPellemAction(e)
	if e.Handled {
		t.Error("successful make marked handled")
	}
	if p.Inventory().GetAmount(nbMixedHideTopID) != 1 ||
		p.Inventory().GetAmount(nbSunlightAntelopeFurID) != 0 ||
		p.Inventory().GetAmount(nbCoinsID) != 0 {
		t.Errorf("after make: top=%d fur=%d coins=%d, want 1/0/0",
			p.Inventory().GetAmount(nbMixedHideTopID),
			p.Inventory().GetAmount(nbSunlightAntelopeFurID),
			p.Inventory().GetAmount(nbCoinsID))
	}
	// Cannot make: handled + the space message (upstream sends
	// it for any canMake failure on the message step).
	e2 := &game.NpcDialogueActionEvent{
		Player: p, NPCID: nbPellemID, Kind: "message", StepID: "nVPPRx",
	}
	nbPellemAction(e2)
	if !e2.Handled || !fs.has("You need more inventory space to have Pellem make that.") {
		t.Errorf("failed make: handled=%v messages=%v", e2.Handled, fs.messages)
	}
	// Space arithmetic: full backpack, exact coins + furs frees
	// enough slots (free 0 + amount 1 + coin slot 1 >= 1).
	p2, _ := nbTestPlayer()
	p2.Inventory().Adds(nbJaguarFurID, 1)
	p2.Inventory().Adds(nbCoinsID, 20000)
	for p2.Inventory().GetFreeSlots() > 0 {
		p2.Inventory().Adds(nbKebabID, 1)
	}
	if !nbPellemCanMake(p2, nbPellemRecipes["q8AtCP"]) {
		t.Error("full backpack with exact payment should still make the cape")
	}
}

// --- KourendTalismanDrops ---

func TestNbKourendTalisman(t *testing.T) {
	diaryDone := true
	answerer := plugins.Plugin{
		Name: "NbDiaryAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("diary:is-complete", func(payload any) {
				if req, ok := payload.(*nbDiaryCompleteRequest); ok {
					if req.Diary != "kourend" || req.Tier != "easy" {
						t.Errorf("diary query = %s/%s, want kourend/easy", req.Diary, req.Tier)
					}
					req.Complete = diaryDone
				}
			})
		},
	}
	api := nbHubApi(t, answerer, KourendTalismanDropsPlugin)
	p, _ := nbTestPlayer()

	rulesFor := func(source string) []npcdrops.ChanceRule {
		var rules []npcdrops.ChanceRule
		nbKourendTalisman(api, &npcdrops.KillChanceEvent{
			Player: p, NPC: nbTestNPC(source), Source: source, Rules: &rules,
		})
		return rules
	}
	rules := rulesFor("Lizardman shaman")
	if len(rules) != 2 {
		t.Fatalf("shaman rules = %v, want 2", rules)
	}
	if rules[0].Multiplier != 2 || !npcdrops.MatchNamePattern(rules[0].Pattern, "Xeric's talisman (inert)") {
		t.Errorf("talisman rule = %+v", rules[0])
	}
	if rules[1].Multiplier != 38.0/40.0 || !npcdrops.MatchNamePattern(rules[1].Pattern, "Lizardman fang") {
		t.Errorf("fang rule = %+v", rules[1])
	}
	if rules := rulesFor("Lizardman brute"); len(rules) != 1 {
		t.Errorf("brute rules = %v, want 1 (no fang rule)", rules)
	}
	if rules := rulesFor("Goblin"); len(rules) != 0 {
		t.Errorf("goblin rules = %v, want none", rules)
	}
	diaryDone = false
	if rules := rulesFor("Lizardman"); len(rules) != 0 {
		t.Errorf("diary incomplete rules = %v, want none", rules)
	}
}

// --- KillCountMessages ---

func TestNbKillCountMessages(t *testing.T) {
	if len(nbKillCountMonsters) != 16 {
		t.Errorf("monster table = %d entries, want 16", len(nbKillCountMonsters))
	}
	counts := map[string]int{"DK: Rex": 42, "Vorkath": 0}
	answerer := plugins.Plugin{
		Name: "NbCountAnswerer",
		Register: func(api *plugins.Api) {
			api.OnCustomEvent("combat-achievements:count", func(payload any) {
				if m, ok := payload.(map[string]any); ok {
					if total, known := counts[m["monster"].(string)]; known {
						m["total"] = total
					}
				}
			})
		},
	}
	api := nbHubApi(t, answerer, KillCountMessagesPlugin)
	p, fs := nbTestPlayer()
	death := func(name string) {
		nbTellKillCount(api, &plugins.NpcDeathEvent{Killer: p, NPC: nbTestNPC(name)})
	}
	death("Dagannoth Rex")
	if !fs.has("Your Dagannoth Rex kill count is: <col=ff0000>42</col>.") {
		t.Errorf("messages = %v, want Rex count 42", fs.messages)
	}
	death("Vorkath") // total 0: silent
	death("Goblin")  // unlisted: silent
	death("Kraken")  // unanswered count: silent
	if len(fs.messages) != 1 {
		t.Errorf("messages = %v, want exactly the Rex line", fs.messages)
	}
}

// --- GrimstoneDungeon / CrombwickManor ---

func TestNbGrimstone(t *testing.T) {
	p, _ := nbTestPlayer()
	if !nbGrimstoneEnter(&plugins.ObjectInteractionEvent{Player: p, ObjectID: nbCaveEntranceID}) {
		t.Fatal("enter not handled")
	}
	if p.Location() != nbGrimstoneDungeonLanding {
		t.Errorf("after enter at %v, want %v", p.Location(), nbGrimstoneDungeonLanding)
	}
	if !nbGrimstoneExit(&plugins.ObjectInteractionEvent{Player: p, ObjectID: nbCaveExitID}) {
		t.Fatal("exit not handled")
	}
	if p.Location() != nbGrimstoneIslandLanding {
		t.Errorf("after exit at %v, want %v", p.Location(), nbGrimstoneIslandLanding)
	}
	if nbGrimstoneEnter(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 12345}) {
		t.Error("foreign cave entrance claimed")
	}
}

func TestNbCrombwick(t *testing.T) {
	p, _ := nbTestPlayer()
	// No tables: fail-closed fallthrough.
	SetNpcsBTables(nil)
	if nbCrombwickOpen(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 999}) {
		t.Error("door claimed without tables")
	}
	SetNpcsBTables(&NpcsBTables{CrombwickDoorIDs: map[int]bool{111: true, 222: true}})
	defer SetNpcsBTables(nil)
	if !nbCrombwickOpen(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 111}) {
		t.Error("manor door not claimed")
	}
	if nbCrombwickOpen(&plugins.ObjectInteractionEvent{Player: p, ObjectID: 333}) {
		t.Error("foreign door claimed")
	}
	// Nil cache loads empty tables, no error.
	tables, err := LoadNpcsBFromCache(nil)
	if err != nil || tables == nil || len(tables.CrombwickDoorIDs) != 0 {
		t.Errorf("nil-cache tables = %+v, err %v", tables, err)
	}
}

// Members flags as upstream: Karim none, the rest members.
func TestNbMembersFlags(t *testing.T) {
	if KarimPlugin.Members {
		t.Error("Karim must not be members-only")
	}
	for _, plugin := range []plugins.Plugin{
		ZogresPlugin, PellemPlugin, KourendTalismanDropsPlugin,
		KillCountMessagesPlugin, GrimstoneDungeonPlugin, CrombwickManorPlugin,
	} {
		if !plugin.Members {
			t.Errorf("%s must be members-only", plugin.Name)
		}
	}
}
