package areas

import (
	"testing"

	"osrs-go-server/internal/content/slayer"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

func TestForthosPickLock(t *testing.T) {
	s := testState()
	p, sess := newPlayer(game.Location{X: 1710, Y: 10000, Z: 0})
	ev := &plugins.ObjectInteractionEvent{
		Player: p, ObjectID: forthosDoorID,
		Location: game.Location{X: 1711, Y: 10000, Z: 0},
	}
	s.forthosPickLock(ev)
	if len(sess.messages) != 1 {
		t.Fatalf("refusal messages = %v", sess.messages)
	}
	p.Skills().SetLevel(game.SkillThieving, 57)
	s.forthosPickLock(ev)
	if p.Location().X != 1712 {
		t.Fatalf("crossed to %v", p.Location())
	}
	if sess.messages[len(sess.messages)-1] != "You pick the lock on the gate." {
		t.Fatalf("messages = %v", sess.messages)
	}
}

func TestKalphiteAndWyvernGuards(t *testing.T) {
	s := testState()
	p, sess := newPlayer(game.Location{X: 3300, Y: 9500, Z: 0})
	npc := game.NewNPC(955, game.Location{X: 3301, Y: 9500, Z: 0})
	npc.SetRegistered(true)
	var emitted []any
	s.emit = func(_ string, payload any) { emitted = append(emitted, payload) }
	if s.onSlayerTask(p, npc) {
		t.Fatal("off-task reported on task")
	}
	s.kalphiteRefuse(p)
	if len(sess.messages) != 1 || sess.messages[0] != kalphiteMessage {
		t.Fatalf("messages = %v", sess.messages)
	}
	// On-task answerer form.
	s.emit = func(_ string, payload any) {
		if req, ok := payload.(*slayer.SlayerTaskEvent); ok {
			req.OnTask = true
		}
	}
	if !s.onSlayerTask(p, npc) {
		t.Fatal("on-task not answered")
	}
	if !wyvernNames["Ancient Wyvern"] || wyvernNames["Kalphite"] {
		t.Fatal("wyvern names wrong")
	}
	s.wyvernRefuse(p)
	if sess.messages[len(sess.messages)-1] != wyvernMessage {
		t.Fatalf("messages = %v", sess.messages)
	}
}

func TestSulphurDamageAndSafeBox(t *testing.T) {
	if sulphurDamage(true, func() float64 { return 0.99 }) != 1 ||
		sulphurDamage(false, func() float64 { return 0 }) != 1 ||
		sulphurDamage(false, func() float64 { return 0.99 }) != 3 {
		t.Fatal("sulphur damage wrong")
	}
	if !sulphurInSafeBox(game.Location{X: 1450, Y: 3850, Z: 0}) ||
		sulphurInSafeBox(game.Location{X: 1430, Y: 3870, Z: 0}) {
		t.Fatal("safe box wrong")
	}
	if !sulphurFilterPattern.MatchString("Slayer helmet (i)") ||
		sulphurFilterPattern.MatchString("Dragon full helm") {
		t.Fatal("filter pattern wrong")
	}
}

func TestKeldagrimFerryman(t *testing.T) {
	s := testState()
	p, _ := newPlayer(game.Location{X: 2836, Y: 10130, Z: 0})
	p.Inventory().Adds(coinsID, 5)
	s.keldagrimFerry(p, 4896, nil)
	if p.Location() != (game.Location{X: 2836, Y: 10140, Z: 0}) ||
		p.Inventory().GetAmount(coinsID) != 3 {
		t.Fatalf("ferry to %v coins %d", p.Location(), p.Inventory().GetAmount(coinsID))
	}
	zero := 0
	s.keldagrimFerry(p, 4897, &zero)
	if p.Inventory().GetAmount(coinsID) != 3 {
		t.Fatal("charm crossing charged")
	}
	if keldagrimPassages[5014] != (game.Location{X: 2730, Y: 3713, Z: 0}) {
		t.Fatal("passage wrong")
	}
}

func TestGhostspeakAndConditions(t *testing.T) {
	s := testState()
	p, _ := newPlayer(game.Location{X: 3680, Y: 3500, Z: 0})
	if understandsGhosts(p) {
		t.Fatal("bare player understands ghosts")
	}
	p.Equipment().Set(game.AmuletSlot, game.NewItem(552, 1))
	if !understandsGhosts(p) || !wearsGhostspeak(p) {
		t.Fatal("ghostspeak not worn")
	}
	p.Equipment().Set(game.AmuletSlot, game.NewItem(-1, 0))
	p.Equipment().Set(game.LegSlot, game.NewItem(13114, 1))
	if !understandsGhosts(p) || wearsGhostspeak(p) {
		t.Fatal("morytania legs wrong")
	}
	if !ghostConditionRe.MatchString(
		"If the player wears either an amulet of ghostspeak or the Morytania legs 2+:") ||
		!ghostConditionRe.MatchString("If the player is not wearing a ghostspeak amulet:") ||
		ghostConditionRe.MatchString("If the player has 2 coins:") {
		t.Fatal("ghost condition regex wrong")
	}
	_ = s
}

func TestResourceAreaFeeAndLogin(t *testing.T) {
	s := testState()
	p, _ := newPlayer(resourceOutsideTile)
	if fee := s.resourceFee(p); fee != 7500 {
		t.Fatalf("full fee = %d", fee)
	}
	s.emit = func(_ string, payload any) {
		if req, ok := payload.(*diaryCompleteRequest); ok && req.Tier == "medium" {
			req.Complete = true
		}
	}
	if fee := s.resourceFee(p); fee != 6000 {
		t.Fatalf("medium fee = %d", fee)
	}
	if !resourceInArea(game.Location{X: 3184, Y: 3944, Z: 0}) ||
		resourceInArea(resourceOutsideTile) {
		t.Fatal("resource area bounds wrong")
	}
	if !resourceNearGate(p) || !resourceIsOutside(p) {
		t.Fatal("gate stands wrong")
	}
}

func TestDorgeshuunRoutes(t *testing.T) {
	if dorgeshuunRoutes["Kazgar"]["Follow"] != (game.Location{X: 3309, Y: 9613, Z: 0}) ||
		dorgeshuunRoutes["Mistag"]["Cellar"] != (game.Location{X: 3235, Y: 9610, Z: 0}) {
		t.Fatal("guide routes wrong")
	}
	if !dorgeshuunWatermillSteps["ccERZh"] || dorgeshuunWatermillSteps["m471ps"] {
		t.Fatal("watermill steps wrong")
	}
}
