package upstreamdelta

import (
	"os"
	"strings"
	"testing"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/definition"
	"osrs-go-server/internal/game"
)

// --- harness (batch7b-prefixed) ---

type batch7bEmit struct {
	name    string
	payload any
}

type batch7bHarness struct {
	state  *batch7bState
	emits  []batch7bEmit
	ground []EchoBossItem
	rands  []float64
	cycle  int64
	config map[string]any
	logs   []string
}

func batch7bNewHarness() *batch7bHarness {
	h := &batch7bHarness{cycle: 100, config: map[string]any{}}
	h.state = newBatch7bState()
	h.state.emit = func(name string, payload any) {
		h.emits = append(h.emits, batch7bEmit{name, payload})
	}
	h.state.randFloatFn = func() float64 {
		if len(h.rands) > 0 {
			v := h.rands[0]
			h.rands = h.rands[1:]
			return v
		}
		return 0.99
	}
	h.state.cycleFn = func() int64 { return h.cycle }
	h.state.tokenFn = func() string { return "token-1" }
	h.state.configFn = func(key string, def any) any {
		if value, ok := h.config[key]; ok {
			return value
		}
		return def
	}
	h.state.logFn = func(format string, args ...any) {
		h.logs = append(h.logs, format)
	}
	h.state.groundFn = func(_ *game.Player, itemID, amount int, _ game.Location) {
		h.ground = append(h.ground, EchoBossItem{itemID, amount})
	}
	return h
}

func (h *batch7bHarness) emitted(name string) []any {
	var out []any
	for _, emit := range h.emits {
		if emit.name == name {
			out = append(out, emit.payload)
		}
	}
	return out
}

func (h *batch7bHarness) taskIDs() []string {
	var out []string
	for _, payload := range h.emitted("league:complete-task") {
		if task, ok := payload.(map[string]any); ok {
			out = append(out, task["id"].(string))
		}
	}
	return out
}

// batch7bPlayer is a Demonic Pacts league character
// carrying the given boss's echo orb.
func batch7bPlayer(boss string) (*game.Player, *batch4cSession) {
	p, sess := batch4cPlayer()
	p.Profile = "league"
	p.SetAttribute("league:type", 6)
	p.Skills().SetCurrentLevel(game.SkillHitpoints, 99, true)
	if orb, ok := batch7bOrbs[boss]; ok {
		p.Inventory().SetItem(0, game.NewItem(orb, 1))
	}
	return p, sess
}

type batch7bFakeDef struct {
	stats []int
}

func (batch7bFakeDef) Size() int                       { return 3 }
func (batch7bFakeDef) IsAggressive() bool              { return true }
func (batch7bFakeDef) BuildsAggressionTolerance() bool { return true }
func (batch7bFakeDef) CombatFollowDistance() int       { return 7 }
func (batch7bFakeDef) AggressionRange(float64) int     { return 8 }
func (batch7bFakeDef) HuntRange() int                  { return 3 }
func (batch7bFakeDef) CombatLevel() int                { return 318 }
func (batch7bFakeDef) Respawn() int                    { return 25 }
func (batch7bFakeDef) Hitpoints() int                  { return 600 }
func (batch7bFakeDef) AttackType() definition.CombatType {
	return definition.CombatTypeMelee
}
func (d batch7bFakeDef) Stats() []int     { return d.stats }
func (batch7bFakeDef) MaxHit() int        { return 44 }
func (batch7bFakeDef) AttackSpeed() int   { return 6 }
func (batch7bFakeDef) Name() string       { return "Cerberus" }
func (batch7bFakeDef) IsAttackable() bool { return true }
func (batch7bFakeDef) RangedDefenceBonus(string) int {
	return 100
}

// batch7bResolveFake installs a hand-resolved role so
// dress runs without the cache.
func (h *batch7bHarness) batch7bResolveFake(boss, role string) {
	if h.state.resolved == nil {
		h.state.resolved = map[string]*batch7bResolvedRole{}
	}
	for _, entry := range batch7bRoles {
		if entry.boss == boss && entry.role == role {
			h.state.resolved[boss+":"+role] = &batch7bResolvedRole{
				role: entry, normalID: 5862,
				custom: EchoBossTypeCustomisation{
					Name: "Cerberus (Echo)", CombatLevel: entry.profile.combatLevel,
					HasLevel: true, Models: []int{60373},
				},
			}
		}
	}
}

func batch7bClaimed(t *testing.T, h *batch7bHarness, p *game.Player, boss string) string {
	t.Helper()
	claim := &EchoBossClaimEvent{Player: p, Boss: boss}
	h.state.batch7bClaim(claim)
	if claim.Token == "" {
		t.Fatalf("claim %s refused", boss)
	}
	return claim.Token
}

func TestBatch7BPlugin(t *testing.T) {
	if EchoBossesPlugin.Name != "EchoBosses" || !EchoBossesPlugin.Members {
		t.Fatalf("plugin = %+v", EchoBossesPlugin)
	}
	if len(batch7bRoles) != 14 || len(batch7bBosses) != 9 || len(batch7bOrbs) != 9 {
		t.Fatalf("roles/bosses/orbs = %d/%d/%d", len(batch7bRoles), len(batch7bBosses), len(batch7bOrbs))
	}
}

func TestBatch7BClaimValidateRelease(t *testing.T) {
	h := batch7bNewHarness()
	p, _ := batch7bPlayer("cerberus")

	// A main character cannot claim, orb or not.
	main, _ := batch7bPlayer("cerberus")
	main.Profile = ""
	claim := &EchoBossClaimEvent{Player: main, Boss: "cerberus"}
	h.state.batch7bClaim(claim)
	if claim.Token != "" {
		t.Fatal("main character claimed")
	}
	// Wrong orb for the boss.
	claim = &EchoBossClaimEvent{Player: p, Boss: "hespori"}
	h.state.batch7bClaim(claim)
	if claim.Token != "" {
		t.Fatal("claimed without the boss's orb")
	}
	// Unknown boss.
	claim = &EchoBossClaimEvent{Player: p, Boss: "nex"}
	h.state.batch7bClaim(claim)
	if claim.Token != "" {
		t.Fatal("claimed an unknown boss")
	}

	token := batch7bClaimed(t, h, p, "cerberus")
	// One session per player; a token already set refuses.
	again := &EchoBossClaimEvent{Player: p, Boss: "cerberus"}
	h.state.batch7bClaim(again)
	if again.Token != "" {
		t.Fatal("second claim accepted")
	}
	validate := &EchoBossValidateEvent{Player: p, Boss: "cerberus", Token: token}
	h.state.batch7bValidate(validate)
	if !validate.Valid {
		t.Fatal("validate refused the live session")
	}
	// Dropping the orb invalidates.
	p.Inventory().SetItem(0, game.NewItem(-1, 0))
	h.state.batch7bValidate(validate)
	if validate.Valid {
		t.Fatal("validate accepted without the orb")
	}
	p.Inventory().SetItem(0, game.NewItem(batch7bOrbs["cerberus"], 1))

	// Release needs the token; then a fresh claim works.
	h.state.batch7bRelease(&EchoBossReleaseEvent{Player: p, Token: "wrong"})
	if h.state.sessions[p] == nil {
		t.Fatal("released on a wrong token")
	}
	h.state.batch7bRelease(&EchoBossReleaseEvent{Player: p, Token: token})
	if h.state.sessions[p] != nil {
		t.Fatal("session survived release")
	}
	batch7bClaimed(t, h, p, "cerberus")
	// Logout leaves.
	h.state.batch7bLeave(p)
	if h.state.sessions[p] != nil {
		t.Fatal("session survived leave")
	}
}

func TestBatch7BConfigureDresses(t *testing.T) {
	h := batch7bNewHarness()
	h.batch7bResolveFake("cerberus", "boss")
	p, _ := batch7bPlayer("cerberus")
	token := batch7bClaimed(t, h, p, "cerberus")

	npc := game.NewNPC(5862, game.Location{X: 1300, Y: 1300})
	stats := make([]int, 18)
	stats[6] = 14 // melee strength bonus: profile omits it
	npc.SetDefinition(batch7bFakeDef{stats: stats})
	npc.SetHitpoints(600)

	configure := &EchoBossConfigureEvent{
		Player: p, Boss: "cerberus", Role: "boss", NPC: npc, Token: token,
	}
	h.state.batch7bConfigure(configure)
	if !configure.Configured {
		t.Fatal("configure refused")
	}
	if npc.CurrentHitpoints() != 1620 {
		t.Fatalf("fresh hitpoints = %d, want Echo maximum 1620", npc.CurrentHitpoints())
	}
	def := npc.Definition()
	if def.Hitpoints() != 1620 || def.CombatLevel() != 477 {
		t.Fatalf("definition hp/level = %d/%d", def.Hitpoints(), def.CombatLevel())
	}
	combat, ok := def.(game.NPCCombatDefinition)
	if !ok {
		t.Fatal("wrapped definition lost the combat surface")
	}
	if combat.MaxHit() != 79 || combat.AttackSpeed() != 6 {
		t.Fatalf("max hit/speed = %d/%d", combat.MaxHit(), combat.AttackSpeed())
	}
	got := combat.Stats()
	if got[0] != 275 || got[2] != 115 || got[10] != 50 || got[14] != 70 || got[6] != 14 {
		t.Fatalf("stats = %v", got)
	}
	if named := def.(interface{ Name() string }).Name(); named != "Cerberus (Echo)" {
		t.Fatalf("name = %q", named)
	}
	if npc.GetAttribute(batch7bEncounterAttr) == nil {
		t.Fatal("encounter attribute not set")
	}

	// A form change on the same actor keeps the damage.
	npc.SetHitpoints(1000)
	h.state.batch7bConfigure(configure)
	if npc.CurrentHitpoints() != 1000 {
		t.Fatalf("form change reset hitpoints to %d", npc.CurrentHitpoints())
	}

	// An unknown role does not configure.
	other := game.NewNPC(5862, game.Location{X: 1301, Y: 1300})
	unknown := &EchoBossConfigureEvent{
		Player: p, Boss: "cerberus", Role: "soul", NPC: other, Token: token,
	}
	h.state.batch7bConfigure(unknown)
	if unknown.Configured {
		t.Fatal("unknown role configured")
	}
}

func TestBatch7BConfigureFailsClosedWithoutCache(t *testing.T) {
	h := batch7bNewHarness() // no definitions installed
	p, _ := batch7bPlayer("cerberus")
	token := batch7bClaimed(t, h, p, "cerberus")
	npc := game.NewNPC(5862, game.Location{X: 1300, Y: 1300})
	configure := &EchoBossConfigureEvent{
		Player: p, Boss: "cerberus", Role: "boss", NPC: npc, Token: token,
	}
	h.state.batch7bConfigure(configure)
	if configure.Configured {
		t.Fatal("configured without cache definitions")
	}
	if len(h.logs) == 0 {
		t.Fatal("dress failure not logged")
	}
}

func TestBatch7BCompletedGuaranteeAndProgress(t *testing.T) {
	h := batch7bNewHarness()
	h.batch7bResolveFake("cerberus", "boss")
	p, sess := batch7bPlayer("cerberus")
	// 49 kills, fang not yet received: the 50th guarantees it.
	p.SetAttribute(batch7bLootAttr, map[string]any{
		"version": 1, "kills": map[string]any{"cerberus": float64(49)},
		"received": map[string]any{},
	})
	token := batch7bClaimed(t, h, p, "cerberus")
	npc := game.NewNPC(5862, game.Location{X: 1300, Y: 1300})
	h.state.batch7bConfigure(&EchoBossConfigureEvent{
		Player: p, Boss: "cerberus", Role: "boss", NPC: npc, Token: token,
	})
	h.cycle = 100 + 250 // 250 ticks: 2:30.00
	var rewarded []EchoBossItem
	completed := &EchoBossCompletedEvent{
		Player: p, Boss: "cerberus", Token: token, NPCs: []*game.NPC{npc},
		QueueReward: func(items []EchoBossItem) { rewarded = items },
	}
	h.state.batch7bCompleted(completed)
	if len(rewarded) != 1 || rewarded[0].ItemID != 33249 {
		t.Fatalf("rewarded = %v, want the guaranteed fang", rewarded)
	}
	kills, received, ok := batch7bLootState(p)
	if !ok || kills["cerberus"] != 50 || !received["cerberus:33249"] {
		t.Fatalf("loot state = %v %v ok=%v", kills, received, ok)
	}
	joined := strings.Join(sess.messages, "\n")
	if !strings.Contains(joined, "kill count is: <col=ff3045>50</col>") {
		t.Fatalf("kill count message missing: %q", joined)
	}
	if !strings.Contains(joined, "You have set a new personal best: <col=ff3045>2:30.00</col>") {
		t.Fatalf("personal best message missing: %q", joined)
	}
	// 50 total kills also crosses the 25 total task.
	if tasks := h.taskIDs(); len(tasks) != 2 || tasks[0] != "defeat-1-unique-echo-boss" ||
		tasks[1] != "defeat-25-echo-bosses" {
		t.Fatalf("tasks = %v", tasks)
	}
	if stats := h.emitted("league:echo-statistics"); len(stats) != 1 {
		t.Fatalf("statistics emits = %d", len(stats))
	}
	// A committed session cannot complete twice.
	rewarded = nil
	h.state.batch7bCompleted(completed)
	if rewarded != nil {
		t.Fatal("completed twice")
	}
	// An actor outside the session cannot complete a new one.
	h.state.batch7bRelease(&EchoBossReleaseEvent{Player: p, Token: token})
	token = batch7bClaimed(t, h, p, "cerberus")
	stranger := game.NewNPC(5862, game.Location{X: 1302, Y: 1300})
	h.state.batch7bCompleted(&EchoBossCompletedEvent{
		Player: p, Boss: "cerberus", Token: token, NPCs: []*game.NPC{stranger},
		QueueReward: func(items []EchoBossItem) { rewarded = items },
	})
	if rewarded != nil {
		t.Fatal("completed with a foreign actor")
	}
}

func TestBatch7BLootRollAndMultiplier(t *testing.T) {
	h := batch7bNewHarness()
	// 1/25: a 0.03 roll hits (0.03*25=0.75 < 1), 0.99 misses.
	h.rands = []float64{0.03}
	if drops := h.state.batch7bRollUniques("cerberus", 1, map[string]bool{}); len(drops) != 1 {
		t.Fatalf("roll = %v, want the fang", drops)
	}
	if drops := h.state.batch7bRollUniques("cerberus", 1, map[string]bool{}); len(drops) != 0 {
		t.Fatalf("roll = %v, want nothing", drops)
	}
	// The boss rare multiplier applies once: 0.07*25=1.75 < 2.
	h.config["NpcDrops:bossRareMultiplier"] = 2.0
	h.rands = []float64{0.07}
	if drops := h.state.batch7bRollUniques("cerberus", 1, map[string]bool{}); len(drops) != 1 {
		t.Fatalf("boosted roll = %v, want the fang", drops)
	}
	// A multiplier at or below 1 is ignored.
	h.config["NpcDrops:bossRareMultiplier"] = 0.5
	h.rands = []float64{0.03}
	if drops := h.state.batch7bRollUniques("cerberus", 1, map[string]bool{}); len(drops) != 1 {
		t.Fatalf("roll = %v, want the fang at the unboosted rate", drops)
	}
	// Received items lose the guarantee but still roll.
	h.config = map[string]any{}
	if drops := h.state.batch7bRollUniques("cerberus", 50,
		map[string]bool{"cerberus:33249": true}); len(drops) != 0 {
		t.Fatalf("roll = %v, want no guarantee after receipt", drops)
	}
	// Thermy rolls both items on their own.
	h.rands = []float64{0.01, 0.99}
	drops := h.state.batch7bRollUniques("thermonuclear-smoke-devil", 1, map[string]bool{})
	if len(drops) != 1 || drops[0].ItemID != 30371 {
		t.Fatalf("thermy roll = %v", drops)
	}
}

func TestBatch7BMalformedLootFailsClosed(t *testing.T) {
	h := batch7bNewHarness()
	h.batch7bResolveFake("cerberus", "boss")
	p, _ := batch7bPlayer("cerberus")
	malformed := map[string]any{"version": 2, "kills": map[string]any{}, "received": map[string]any{}}
	p.SetAttribute(batch7bLootAttr, malformed)
	token := batch7bClaimed(t, h, p, "cerberus")
	npc := game.NewNPC(5862, game.Location{X: 1300, Y: 1300})
	h.state.batch7bConfigure(&EchoBossConfigureEvent{
		Player: p, Boss: "cerberus", Role: "boss", NPC: npc, Token: token,
	})
	rewarded := false
	h.state.batch7bCompleted(&EchoBossCompletedEvent{
		Player: p, Boss: "cerberus", Token: token, NPCs: []*game.NPC{npc},
		QueueReward: func([]EchoBossItem) { rewarded = true },
	})
	if rewarded {
		t.Fatal("rewarded from malformed loot state")
	}
	if p.GetAttribute(batch7bLootAttr) == nil {
		t.Fatal("malformed state overwritten")
	}
	if session := h.state.sessions[p]; session == nil || session.state != "failed" {
		t.Fatalf("session = %+v, want failed", session)
	}
}

func TestBatch7BDeliverFallback(t *testing.T) {
	h := batch7bNewHarness()
	p, _ := batch7bPlayer("cerberus")
	npc := game.NewNPC(5862, game.Location{X: 1300, Y: 1300})
	ev := &EchoBossCompletedEvent{Player: p, Boss: "cerberus", NPCs: []*game.NPC{npc}}
	h.state.batch7bDeliver(ev, []EchoBossItem{{33249, 1}})
	if len(h.ground) != 1 || h.ground[0].ItemID != 33249 {
		t.Fatalf("ground = %v", h.ground)
	}
	if len(h.emitted("npc-drops:roll")) != 1 || len(h.emitted("npc-drops:place")) != 1 {
		t.Fatalf("emits = %v", h.emits)
	}
	// Deliver takes precedence over the fallback.
	var delivered []EchoBossItem
	ev.Deliver = func(items []EchoBossItem) { delivered = items }
	h.state.batch7bDeliver(ev, []EchoBossItem{{33249, 1}})
	if len(delivered) != 1 || len(h.ground) != 1 {
		t.Fatalf("delivered = %v ground = %v", delivered, h.ground)
	}
}

func TestBatch7BProgressCredited(t *testing.T) {
	h := batch7bNewHarness()
	p, sess := batch7bPlayer("hespori")
	credit := func(killCount int, ticks int64) {
		h.state.batch7bCredited(&EchoBossCreditedEvent{
			Player: p, Boss: "hespori", Token: "t", KillCount: killCount, Ticks: ticks,
		})
	}
	credit(1, 95) // 0:57.00, first kill: no space after "is:"
	joined := strings.Join(sess.messages, "\n")
	if !strings.Contains(joined, "kill count is:<col=ff3045>1</col>") {
		t.Fatalf("first kill message: %q", joined)
	}
	if !strings.Contains(joined, "personal best: <col=ff3045>0:57.00</col>") {
		t.Fatalf("personal best: %q", joined)
	}
	// The same kill count again is a no-op.
	before := len(sess.messages)
	credit(1, 10)
	if len(sess.messages) != before {
		t.Fatal("duplicate credit messaged")
	}
	// A slower kill reports Duration, best unchanged.
	credit(2, 100)
	joined = strings.Join(sess.messages, "\n")
	if !strings.Contains(joined, "Duration: <col=ff3045>1:00.00</col>") {
		t.Fatalf("duration: %q", joined)
	}
	_, best, ok := batch7bProgressState(p)
	if !ok || best["hespori"] != 95 {
		t.Fatalf("best = %v ok=%v", best, ok)
	}
	// Unknown boss / empty token / non-league refuse.
	h.state.batch7bCredited(&EchoBossCreditedEvent{
		Player: p, Boss: "nex", Token: "t", KillCount: 1,
	})
	h.state.batch7bCredited(&EchoBossCreditedEvent{
		Player: p, Boss: "hespori", Token: "", KillCount: 3,
	})
	kills, _, _ := batch7bProgressState(p)
	if kills["hespori"] != 2 {
		t.Fatalf("kills = %v", kills)
	}
	if got := batch7bFormatTicks(1); got != "0:00.60" {
		t.Fatalf("formatTicks(1) = %q", got)
	}
}

func TestBatch7BProgressAnswerAndLogin(t *testing.T) {
	h := batch7bNewHarness()
	p, _ := batch7bPlayer("cerberus")
	p.SetAttribute(batch7bProgressAttr, map[string]any{
		"version": 1,
		"kills":   map[string]any{"cerberus": 20, "hespori": 5},
		"best":    map[string]any{"cerberus": 300},
	})
	answer := &EchoBossProgressEvent{Player: p}
	h.state.batch7bProgressEvent(answer)
	if answer.Total != 25 || answer.Distinct != 2 || answer.Kills["cerberus"] != 20 {
		t.Fatalf("answer = %+v", answer)
	}
	h.state.batch7bLogin(p)
	tasks := h.taskIDs()
	want := map[string]bool{
		"defeat-1-unique-echo-boss": true, "defeat-2-unique-echo-bosses": true,
		"defeat-25-echo-bosses": true,
	}
	if len(tasks) != len(want) {
		t.Fatalf("login tasks = %v", tasks)
	}
	for _, id := range tasks {
		if !want[id] {
			t.Fatalf("unexpected login task %q", id)
		}
	}
	// A main character gets no answer and no login publish.
	main, _ := batch7bPlayer("cerberus")
	main.Profile = ""
	answer = &EchoBossProgressEvent{Player: main}
	h.state.batch7bProgressEvent(answer)
	if answer.Total != 0 || answer.Kills != nil {
		t.Fatalf("main answer = %+v", answer)
	}
}

func TestBatch7BMapPayloads(t *testing.T) {
	h := batch7bNewHarness()
	h.batch7bResolveFake("kalphite-queen", "ground")
	p, _ := batch7bPlayer("kalphite-queen")
	claim := map[string]any{"player": p, "boss": "kalphite-queen", "token": nil}
	h.state.batch7bClaim(claim)
	if claim["token"] != "token-1" {
		t.Fatalf("map claim token = %v", claim["token"])
	}
	npc := game.NewNPC(963, game.Location{X: 3200, Y: 3200})
	configure := map[string]any{
		"player": p, "boss": "kalphite-queen", "role": "ground",
		"npc": npc, "token": "token-1",
	}
	h.state.batch7bConfigure(configure)
	if configure["configured"] != true {
		t.Fatalf("map configure = %v", configure)
	}
	maxHits, _ := configure["maxHits"].([]EchoBossMaxHit)
	if len(maxHits) != 3 || maxHits[2].Label != "magic" || maxHits[2].MaxHit != 49 {
		t.Fatalf("map maxHits = %v", maxHits)
	}
	if npc.CurrentHitpoints() != 561 {
		t.Fatalf("queen hitpoints = %d", npc.CurrentHitpoints())
	}
}

// TestBatch7BCacheLeg reads the real rev-242 cache
// (BATCH7_B_CACHE_DIR): every role resolves (normal and
// Echo gamevals, the two db-row models), the native
// counters resolve, and the transcribed orb/unique item
// ids exist.
func TestBatch7BCacheLeg(t *testing.T) {
	dir := os.Getenv("BATCH7_B_CACHE_DIR")
	if dir == "" {
		t.Skip("no cache dir")
	}
	store, err := cache.OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	defs, err := cache.NewCacheDefinitionsFromStore(cache.CacheInfo{}, store)
	if err != nil {
		t.Fatal(err)
	}
	h := batch7bNewHarness()
	h.state.defs = defs
	resolved, err := h.state.batch7bResolve()
	if err != nil {
		t.Fatal(err)
	}
	if len(resolved) != 14 {
		t.Fatalf("resolved %d roles", len(resolved))
	}
	hunllef := resolved["corrupted-hunllef:boss"].custom
	if hunllef.Name != "Corrupted Hunllef (Echo)" || hunllef.CombatLevel != 1117 ||
		len(hunllef.Models) == 0 {
		t.Fatalf("hunllef custom = %+v", hunllef)
	}
	if models := resolved["amoxliatl:boss"].custom.Models; len(models) != 3 || models[0] != 60338 {
		t.Fatalf("amoxliatl models = %v", models)
	}
	if models := resolved["king-black-dragon:boss"].custom.Models; len(models) != 1 || models[0] <= 0 {
		t.Fatalf("kbd row model = %v", models)
	}
	if name := resolved["thermonuclear-smoke-devil:boss"].custom.Name; name != "Thermonuclear Smoke Devil (Echo)" {
		t.Fatalf("thermy name = %q", name)
	}
	if !h.state.batch7bResolveCounters() || len(h.state.counters) != 9 {
		t.Fatal("native counters did not resolve")
	}
	for boss, orb := range batch7bOrbs {
		if item := defs.GetItem(orb); item == nil || !strings.Contains(item.Name, "echo orb") {
			t.Errorf("%s orb %d = %+v", boss, orb, item)
		}
	}
	for boss, uniques := range batch7bUniques {
		for _, unique := range uniques {
			if item := defs.GetItem(unique.itemID); item == nil || item.Name == "" {
				t.Errorf("%s unique %d = %+v", boss, unique.itemID, item)
			}
		}
	}
}
