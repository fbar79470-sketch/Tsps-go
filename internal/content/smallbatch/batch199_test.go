package smallbatch

import (
	"testing"

	"osrs-go-server/internal/game"
)

func TestBarbarianAndBounty199(t *testing.T) {
	p, _ := testPlayer()
	lesson, ok := barbLessonByKey199("smithing")
	if !ok {
		t.Fatal("smithing lesson missing")
	}
	// Level gate: fresh player smithing is 1 < 5.
	if barbTeach199(p, lesson) {
		t.Fatal("taught below level gate")
	}
	p.Skills().SetLevel(game.SkillSmithing, 10)
	if !barbTeach199(p, lesson) || !attrBool194(p, "barbarian-training:smithing") {
		t.Fatal("smithing unlock not set")
	}
	if barbTeach199(p, lesson) {
		t.Fatal("re-taught")
	}
	// Herblore needs the started lesson first.
	herb, _ := barbLessonByKey199("herblore")
	p.Skills().SetLevel(game.SkillHerblore, 10)
	if barbTeach199(p, herb) {
		t.Fatal("herblore taught before started")
	}
	started, _ := barbLessonByKey199("herblore-start")
	if !barbTeach199(p, started) || !barbTeach199(p, herb) {
		t.Fatal("herblore lessons failed")
	}
	if bhEmblemValue199(1) != 100000 || bhEmblemValue199(10) != 4000000 {
		t.Fatal("emblem values wrong")
	}
	p.SetAttribute(bhTargetAttr199, "victim")
	if got := bhKill199(nil, p, "victim"); got != 5 {
		t.Fatalf("target kill points = %d", got)
	}
	if attrInt194(p, bhEmblemAttr199) != 1 {
		t.Fatal("emblem not upgraded")
	}
	if got := bhKill199(nil, p, "rogue"); got != 1 {
		t.Fatalf("rogue kill points = %d", got)
	}
}

func TestClansAndClanWars199(t *testing.T) {
	if !clans199.create("Test Clan 199", "owner199") {
		t.Fatal("clan create failed")
	}
	if clans199.create("test clan 199", "other") {
		t.Fatal("duplicate clan created")
	}
	if !clans199.join("Test Clan 199", "member199") {
		t.Fatal("join failed")
	}
	if len(clans199.roster("Test Clan 199")) != 2 {
		t.Fatal("roster wrong")
	}
	clans199.leave("Test Clan 199", "member199")
	if len(clans199.roster("Test Clan 199")) != 1 {
		t.Fatal("leave failed")
	}
	if clanWars199.join("Test Clan 199", "a") != 1 ||
		clanWars199.join("Test Clan 199", "b") != 2 ||
		clanWars199.leave("Test Clan 199", "a") != 1 {
		t.Fatal("clan wars roster wrong")
	}
	if len(forestryMembersEvents199) != 6 {
		t.Fatal("forestry members events wrong")
	}
}

func TestRandomEventsGapFix199(t *testing.T) {
	definitions := randomEventDefinitions199(nil)
	if len(definitions) < 10 {
		t.Fatal("definitions too few")
	}
	p, _ := testPlayer()
	if got := randomEventStart199(nil, p, 0); got != "started" {
		t.Fatalf("start = %s", got)
	}
	if got := randomEventStart199(nil, p, 1); got != "busy" {
		t.Fatalf("second start = %s", got)
	}
	p.SetAttribute("random-events:active", false)
	if got := randomEventStart199(nil, p, 999); got != "invalid" {
		t.Fatalf("bad index = %s", got)
	}
	// Typed payload helpers (rotten-potato shapes).
	type entry struct {
		Index int
		Name  string
	}
	list := &struct{ Events []entry }{}
	if !appendRandomList199(list, definitions) || len(list.Events) != len(definitions) {
		t.Fatal("typed list not filled")
	}
	start := &struct {
		Player *game.Player
		Index  int
		Result string
	}{Player: p, Index: 2}
	gotP, gotIndex, ok := randomStartFields199(start)
	if !ok || gotP != p || gotIndex != 2 {
		t.Fatal("typed start fields wrong")
	}
	setRandomResult199(start, "started")
	if start.Result != "started" {
		t.Fatal("typed result not set")
	}
	if special, ok := specialAttackFor199("dragon dagger"); !ok || special.drain != 25 {
		t.Fatal("special catalogue wrong")
	}
}

func TestRaids199(t *testing.T) {
	p, _ := testPlayer()
	cox199.start(nil, p)
	for i := 0; i < len(cox199.rooms); i++ {
		if !cox199.advance(nil, p) {
			t.Fatalf("cox advance %d failed", i)
		}
	}
	if attrInt194(p, cox199.attr) != 1 || attrBool194(p, cox199.attr+":inside") {
		t.Fatal("cox completion wrong")
	}
	if cox199.advance(nil, p) {
		t.Fatal("advanced while outside")
	}
	if toaRaidLevel199([]int{100, 50, 999}) != 600 {
		t.Fatal("toa raid level cap wrong")
	}
	if wintertodtCrates199(499) != 0 || wintertodtCrates199(500) != 1 ||
		wintertodtCrates199(1000) != 2 {
		t.Fatal("wintertodt crates wrong")
	}
	// Moons chest needs all three.
	if moonsChestReady199(p) {
		t.Fatal("chest ready with no moons down")
	}
	for _, moon := range moons199 {
		p.SetAttribute("moons-of-peril:down:"+moon, true)
	}
	if !moonsChestReady199(p) {
		t.Fatal("chest not ready with all moons down")
	}
	// GotR reclaim: no setting -> false; owns amulet -> false.
	if gotrCanReclaim199(nil, p) {
		t.Fatal("reclaim without setting")
	}
	p.SetAttribute("guardians-of-the-rift:amulet-obtained", true)
	give194(p, gotrAmulets199[0], 1)
	if gotrCanReclaim199(nil, p) {
		t.Fatal("reclaim while owning amulet")
	}
	// Search spends points.
	p.SetAttribute(gotrPointsAttr199, 150)
	if !gotrSearch199(nil, p) || attrInt194(p, gotrPointsAttr199) != 50 {
		t.Fatal("gotr search wrong")
	}
	if gotrSearch199(nil, p) {
		t.Fatal("gotr search below cost")
	}
}

func TestModes199(t *testing.T) {
	if lmsRank199(0) != "Bronze" || lmsRank199(5000) != "Grandmaster" {
		t.Fatal("lms ranks wrong")
	}
	if leaguePoints199(1) != 10 || leaguePoints199(5) != 400 ||
		leaguePoints199(99) != 400 {
		t.Fatal("league points wrong")
	}
	p, _ := testPlayer()
	if got := leagueUnlocked199(p); len(got) != 2 {
		t.Fatalf("default regions = %v", got)
	}
	if soulWarsZeal199("win") != 3 || soulWarsZeal199("loss") != 1 {
		t.Fatal("soul wars zeal wrong")
	}
	if !crossFloorCanSee199(2, 0) || crossFloorCanSee199(0, 2) ||
		crossFloorCanSee199(4, 0) {
		t.Fatal("cross-floor policy wrong")
	}
	a := game.Location{X: 3200, Y: 3200, Z: 0}
	if !voiceAudible199(a, game.Location{X: 3210, Y: 3200, Z: 0}) ||
		voiceAudible199(a, game.Location{X: 3210, Y: 3200, Z: 1}) ||
		voiceAudible199(a, game.Location{X: 3230, Y: 3200, Z: 0}) {
		t.Fatal("voice range wrong")
	}
	if !freeMoveOK199(1.5, 0, 1, false) || freeMoveOK199(3, 0, 1, false) ||
		!freeMoveOK199(3, 0, 1, true) || freeMoveOK199(0, 0, 0, true) {
		t.Fatal("free movement cap wrong")
	}
	if !characters199.add("acc199", "alt199") ||
		characters199.add("acc199", "ALT199") {
		t.Fatal("characters add wrong")
	}
	if CrossFloorPlugin.Enabled == nil || *CrossFloorPlugin.Enabled ||
		VoiceChatPlugin.Enabled == nil || *VoiceChatPlugin.Enabled {
		t.Fatal("cross-floor/voice must default off")
	}
}
