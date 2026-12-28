package godwars

// common.go is Common.GodWars.js: the four factions (and
// Zaros's essence), essence, the general kill counts and the
// small helpers the other units use.

import (
	"fmt"
	"regexp"
	"strings"

	"osrs-go-server/internal/content/interfaces"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/protocol"
	"osrs-go-server/internal/session"
)

// Item ids (ItemIdentifiers.ts).
const (
	ropeItem          = 954   // ROPE
	hammerItem        = 2347  // HAMMER
	coinsItem         = 995   // COINS
	ecumenicalKeyItem = 11942 // ECUMENICAL_KEY
	spamChatType      = 105   // protocol.ChatTypeSpam
)

// Attributes (Common.GodWars.js).
const (
	altarAttribute        = "godwars:altar-prayed-at"
	chamberAttribute      = "godwars:private-chamber"
	entranceRopeAttribute = "godwars:entrance-rope"
)

func essenceAttribute(key string) string { return "godwars:essence-" + key }
func killsAttribute(key string) string   { return "godwars:kills-" + key }
func ropeAttribute(varbit int) string    { return fmt.Sprintf("godwars:rope-%d", varbit) }

// essenceGods is every god whose essence the dungeon keeps:
// the four factions and Zaros.
var essenceGods = append(append([]*faction{}, factions...), ancientGod)

// protection sets, built once from the transcribed name lists
// (lower-cased, as Common.protectionOf).
var protectionNames = map[*faction]map[string]bool{}

func init() {
	for _, f := range essenceGods {
		set := make(map[string]bool, len(f.protectionNames))
		for _, name := range f.protectionNames {
			set[strings.ToLower(name)] = true
		}
		protectionNames[f] = set
	}
}

// sender is the session seam the units send through.
type sender interface {
	SendVarbit(id, value int)
	SendSubInterface(targetUID, groupID, typ int)
	CloseSubInterface(targetUID int)
	SendString(text string, uid int)
	SendClientScript(scriptID int, args ...game.ClientScriptArg)
	MountSubInterfaceWithOptions(targetUID, groupID, typ int, options protocol.WidgetOpenSubOptions) *session.SubInterfaceMount
	SendSoundEffect(soundID, loopType, delay, volume int)
}

func senderOf(p *game.Player) sender {
	if p == nil || p.Session == nil {
		return nil
	}
	s, _ := p.Session.(sender)
	return s
}

func sendVarbit(p *game.Player, id, value int) {
	if s := senderOf(p); s != nil {
		s.SendVarbit(id, value)
	}
}

// inDungeon is Common.inDungeon.
func inDungeon(loc game.Location) bool {
	if loc.X < dungeonMinX || loc.X > dungeonMaxX || loc.Y < dungeonMinY || loc.Y > dungeonMaxY {
		return false
	}
	for _, plane := range dungeonPlanes {
		if loc.Z == plane {
			return true
		}
	}
	return false
}

func factionByKey(key string) *faction {
	for _, f := range essenceGods {
		if f.key == key {
			return f
		}
	}
	return nil
}

func factionForDoor(id int) *faction {
	for _, f := range factions {
		if f.door.id == id {
			return f
		}
	}
	return nil
}

func factionForAltar(id int) *faction {
	for _, f := range factions {
		if f.altar == id {
			return f
		}
	}
	return nil
}

// factionForNpc is the god an NPC id follows, general and
// bodyguards included.
func factionForNpc(id int) *faction {
	for _, f := range essenceGods {
		for _, span := range f.followers {
			if id >= span[0] && id <= span[1] {
				return f
			}
		}
	}
	return nil
}

// factionForRoom is the faction whose (real) chamber holds
// this tile.
func factionForRoom(loc game.Location) *faction {
	for _, f := range factions {
		if f.room.contains(loc) {
			return f
		}
	}
	return nil
}

// attrNumber reads a numeric attribute in any stored form.
func attrNumber(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case float32:
		return int(n)
	}
	return 0
}

func getEssence(p *game.Player, f *faction) int {
	if p == nil {
		return 0
	}
	return max(0, attrNumber(p.GetAttribute(essenceAttribute(f.key))))
}

func setEssence(p *game.Player, f *faction, value int) {
	essence := max(0, min(essenceMax, value))
	p.SetAttribute(essenceAttribute(f.key), essence)
	sendVarbit(p, f.essenceVarbit, essence)
}

func syncEssence(p *game.Player) {
	for _, f := range essenceGods {
		sendVarbit(p, f.essenceVarbit, getEssence(p, f))
	}
}

func resetEssence(p *game.Player) {
	for _, f := range essenceGods {
		setEssence(p, f, 0)
	}
}

var variantSuffix = regexp.MustCompile(` \([^()]*\)$`)

// isGodItem is Common.isGodItem: a variant named after its
// base item with a suffix counts as that item.
func isGodItem(f *faction, id int, name string) bool {
	for _, protectionID := range f.protectionIDs {
		if id == protectionID {
			return true
		}
	}
	lower := strings.ToLower(name)
	set := protectionNames[f]
	return set[lower] || set[variantSuffix.ReplaceAllString(lower, "")]
}

// godItemCount is how many of the god's items the player wears.
func godItemCount(p *game.Player, f *faction) int {
	if p == nil || p.Equipment() == nil {
		return 0
	}
	count := 0
	for _, item := range p.Equipment().Items() {
		if item.ID() <= 0 {
			continue
		}
		if isGodItem(f, item.ID(), p.ItemName(item.ID())) {
			count++
		}
	}
	return count
}

// addGeneralKill is Common.addGeneralKill: varp, attribute
// and the captured message.
func addGeneralKill(p *game.Player, f *faction, npcName string) {
	kills := attrNumber(p.GetAttribute(killsAttribute(f.key))) + 1
	p.SetAttribute(killsAttribute(f.key), kills)
	p.SendVarp(f.killsVarp, kills)
	interfaces.SendBossKillCount(p, fmt.Sprintf("Your %s kill count is: <col=ff0000>%d</col>.", npcName, kills))
}

func syncKills(p *game.Player) {
	for _, f := range factions {
		if kills := attrNumber(p.GetAttribute(killsAttribute(f.key))); kills > 0 {
			p.SendVarp(f.killsVarp, kills)
		}
	}
}

// areaSound is Common.areaSound: a sound everyone near the
// source hears.
func areaSound(source *game.Mobile, id int) {
	game.SendSound(source, game.NewSound(id, 1, 0, 0))
}

// swingDoor is Common.swingDoor: the boss door opening for a
// moment, as captured — the open door and its swung leaf
// replace the closed door, two ticks later it is back.
func (s *state) swingDoor(f *faction) {
	if s.api == nil {
		return
	}
	objects := s.api.GetObjectManager()
	if objects == nil {
		return
	}
	closed := objects.Get(f.door.id, f.door.tile)
	if closed == nil {
		return
	}
	open := game.NewGameObject(f.door.openID, f.door.tile, f.door.openType, f.door.openFace, nil)
	wall := game.NewGameObject(f.door.wallID, f.door.tile, f.door.wallType, f.door.wallFace, nil)
	objects.Deregister(closed, false)
	objects.Register(open, true)
	objects.Register(wall, true)
	s.later(nil, 2, func() {
		objects.Deregister(wall, true)
		objects.Deregister(open, false)
		objects.Register(game.NewGameObject(f.door.id, f.door.tile, 10, f.door.openFace, nil), true)
	})
}
