// Reanimation: the Arceuus ensouled-head item spells and
// the Reanimation plugin's two behaviours (Phase 63,
// Slice D2).
//
//   - The four casts (ArceuusItemSpells.ts, 89 lines):
//     Basic/Adept/Expert/Master Reanimation on an ensouled
//     head spawn its reanimated creature at the caster's
//     tile, owned by the caster. Claimed on the
//     onSpellOnItem hub by spell name (the Superheat
//     precedent, smithing/superheat.go); TS matches by spell
//     id (ArceuusItemSpells.ts:58-61) — the event carries
//     the cache spell name, and the name resolves to the
//     same four rows. The head's cache item name resolves
//     through player.ItemName (the established seam,
//     player.go ItemName; cast.go's missing-items message
//     reads it the same way).
//   - The Prayer XP reward (Reanimation.plugin.js:52-58):
//     killing your own reanimated creature grants its head's
//     Prayer XP.
//   - Zealot's robes (Reanimation.plugin.js:35-50): the
//     "reanimation:head-consumed" answer — worn pieces may
//     spare the head. The piece gamevals and the 1.25%
//     per-piece chance are shared with the bone altars
//     (bone-altars.json:8-12, Phase 64's file; only the four
//     names and the chance are transcribed here, resolved
//     to item ids by cmd/server wiring).
package arceuus

import (
	"regexp"
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// ---- the four spells (ArceuusItemSpells.ts:25-28, 35-38) ----

// The reanimation spell ids (ArceuusItemSpells.ts:35-38:
// BASIC_REANIMATION and siblings) — the ids the
// onSpellDisabled gate sees, and the A Kingdom Divided
// lock's open set names them by cache name (questlock.go),
// so the lock never blocks a reanimation.
const (
	basicReanimationID  = 11997
	adeptReanimationID  = 2885
	expertReanimationID = 6208
	masterReanimationID = 6888
)

// The cast's presentation (ArceuusItemSpells.ts:85-86):
// arceuus_necromancy_playeranim 7198 with
// arceuus_necromancy_playerspot 1288 (rsprox captures).
const (
	reanimationAnimation = 7198
	reanimationGraphic   = 1288
)

// reanimationRefusal is the wrong-head line
// (ArceuusItemSpells.ts:70): no ensouled-head match, an
// unknown head, or a head of another tier.
const reanimationRefusal = "That head cannot be reanimated by this spell."

// The reanimation tiers (ArceuusItemSpells.ts:25-28: BASIC,
// ADEPT, EXPERT, MASTER). A head's tier derives from its
// NPC id (ArceuusItemSpells.ts:47-50) and the spell must
// match it exactly: a Master spell on a goblin head refuses
// just as a Basic spell on a dragon head does.
const (
	tierBasic = iota
	tierAdept
	tierExpert
	tierMaster
)

// reanimationSpells is the four tier rows
// (ArceuusItemSpells.ts:25-28), in the arceuusSpell shape
// so the casts share cast.go's checkOnly/pay pair (TS runs
// the same Spell.canCast check-then-pay,
// ArceuusItemSpells.ts:72). No cooldown, no shared cast
// delay, no cast animation on the row: the look plays after
// the spawn (ArceuusItemSpells.ts:85-86), so the handler
// plays it, not cast().
var reanimationSpells = []arceuusSpell{
	// BASIC (ArceuusItemSpells.ts:25): 16 Magic, 32 XP,
	// body x4 + nature x2.
	{
		name: "basic reanimation", spellID: basicReanimationID, level: 16, xp: 32,
		runes: [][2]int{{runeBody, 4}, {runeNature, 2}},
	},
	// ADEPT (ArceuusItemSpells.ts:26): 41, 80, body x4 +
	// nature x3 + soul.
	{
		name: "adept reanimation", spellID: adeptReanimationID, level: 41, xp: 80,
		runes: [][2]int{{runeBody, 4}, {runeNature, 3}, {runeSoul, 1}},
	},
	// EXPERT (ArceuusItemSpells.ts:27): 72, 138, blood +
	// nature x3 + soul x2.
	{
		name: "expert reanimation", spellID: expertReanimationID, level: 72, xp: 138,
		runes: [][2]int{{runeBlood, 1}, {runeNature, 3}, {runeSoul, 2}},
	},
	// MASTER (ArceuusItemSpells.ts:28): 90, 170, blood x2 +
	// nature x4 + soul x4.
	{
		name: "master reanimation", spellID: masterReanimationID, level: 90, xp: 170,
		runes: [][2]int{{runeBlood, 2}, {runeNature, 4}, {runeSoul, 4}},
	},
}

// reanimationByName is the four rows keyed by the
// lower-cased cache spell name (the event's SpellName
// match, as Superheat matches "Superheat Item").
var reanimationByName = func() map[string]*arceuusSpell {
	out := make(map[string]*arceuusSpell, len(reanimationSpells))
	for i := range reanimationSpells {
		out[reanimationSpells[i].name] = &reanimationSpells[i]
	}
	return out
}()

// reanimationFor resolves a reanimation spell by its event
// name, or nil when the name is none of the four (TS:
// castOnItem returns false, ArceuusItemSpells.ts:58-61, so
// the generic MAGIC_ITEMS route keeps the click).
func reanimationFor(name string) *arceuusSpell {
	return reanimationByName[strings.ToLower(strings.TrimSpace(name))]
}

// tierForSpell is a reanimation row's tier (its index in
// reanimationSpells, the BASIC..MASTER order).
func tierForSpell(spell *arceuusSpell) int {
	for i := range reanimationSpells {
		if &reanimationSpells[i] == spell {
			return i
		}
	}
	return -1
}

// ---- the heads (ArceuusItemSpells.ts:40-44, 47-50) ----

// ensouledHeadPattern is the head-name match
// (ArceuusItemSpells.ts:67: /^ensouled (.+) head$/ on the
// lower-cased item name).
var ensouledHeadPattern = regexp.MustCompile(`^ensouled (.+) head$`)

// npcByHead is NPC_BY_HEAD (ArceuusItemSpells.ts:40-44):
// the head's creature name (the pattern's capture) to its
// reanimated NPC id. 23 heads: goblin..unicorn Basic,
// dog..horror Adept, kalphite..demon and the hellhound
// Expert, aviansie/abyssal/dragon Master (Wiki: Ensouled
// heads, ArceuusItemSpells.ts:46-48).
var npcByHead = map[string]int{
	"goblin": 7018, "monkey": 7019, "imp": 7020, "minotaur": 7021, "scorpion": 7022, "bear": 7023, "unicorn": 7024,
	"dog": 7025, "chaos druid": 7026, "giant": 7027, "ogre": 7028, "elf": 7029, "troll": 7030, "horror": 7031,
	"kalphite": 7032, "dagannoth": 7033, "bloodveld": 7034, "tzhaar": 7035, "demon": 7036, "hellhound": 11463,
	"aviansie": 7037, "abyssal": 7038, "dragon": 7039,
}

// tierForNpcID is the head-tier derivation
// (ArceuusItemSpells.ts:49): goblin..unicorn (<=7024)
// Basic, ..horror (<=7031) Adept, ..demon (<=7036) and the
// hellhound (11463) Expert, the rest Master.
func tierForNpcID(npcID int) int {
	switch {
	case npcID <= 7024:
		return tierBasic
	case npcID <= 7031:
		return tierAdept
	case npcID <= 7036 || npcID == 11463:
		return tierExpert
	default:
		return tierMaster
	}
}

// ---- the head-consumed event (ArceuusItemSpells.ts:75-77) ----

// headConsumedEvent is the custom event a cast emits
// before it uses up its head (ArceuusItemSpells.ts:76:
// PluginManager.emitCustomEvent("reanimation:head-consumed",
// consumed)).
const headConsumedEvent = "reanimation:head-consumed"

// HeadConsumedPayload is the "reanimation:head-consumed"
// payload (ArceuusItemSpells.ts:75: { player, saved }): the
// caster and whether content spares the head. A handler
// sets Saved to keep the head; the cast still happens and
// still pays (ArceuusItemSpells.ts:74-77). The pointer form
// carries the answer back, as the other query payloads do.
type HeadConsumedPayload struct {
	Player *game.Player
	Saved  bool
}

// ---- the cast (ArceuusItemSpells.ts:57-89) ----

// castReanimationOnItem is the onSpellOnItem handler
// (ArceuusItemSpells.castOnItem, :57-89): only the four
// reanimation spells claim the cast, by name; a claimed
// cast is consumed whatever its outcome (TS returns true
// for every claimed path, the stale-slot one included).
func (a *arceuus) castReanimationOnItem(event *plugins.SpellOnItemEvent) {
	if event == nil || event.Player == nil {
		return
	}
	spell := reanimationFor(event.SpellName)
	if spell == nil {
		return
	}
	event.Handled = true
	a.reanimate(event.Player, spell, event.ItemID, event.Slot)
}

// reanimate is one claimed reanimation cast
// (ArceuusItemSpells.ts:62-89): the slot must still hold
// the clicked item (a stale slot ends the cast silently),
// the item's name must be an ensouled head of the spell's
// tier, the canCast check-then-pay pair runs, the
// head-consumed event may spare the head (else one head is
// deleted), the creature spawns at the player's tile owned
// by the player and never respawning, the look plays, and
// the Magic XP lands.
func (a *arceuus) reanimate(player *game.Player, spell *arceuusSpell, itemID, slot int) {
	inv := player.Inventory()
	if inv == nil || slot < 0 || slot >= inv.Capacity() {
		return
	}
	if held := inv.ItemAt(slot); !held.IsValid() || held.ID() != itemID {
		return
	}
	name := strings.ToLower(player.ItemName(itemID))
	match := ensouledHeadPattern.FindStringSubmatch(name)
	npcID, known := 0, false
	if match != nil {
		npcID, known = npcByHead[match[1]]
	}
	// The tier rule (ArceuusItemSpells.ts:49-55): the spell
	// must be the head's own tier, else reanimation()
	// returns null and the cast refuses.
	if !known || tierForNpcID(npcID) != tierForSpell(spell) {
		player.SendMessage(reanimationRefusal)
		return
	}
	if !a.checkOnly(player, spell) || !a.pay(player, spell) {
		return
	}
	// Zealot's robes may save the head (Wiki: Ensouled
	// head); the cast still happens and still pays
	// (ArceuusItemSpells.ts:74-77).
	consumed := &HeadConsumedPayload{Player: player}
	a.emitEvent(headConsumedEvent, consumed)
	if !consumed.Saved {
		inv.DeleteNumber(itemID, 1)
	}
	// The spawn (ArceuusItemSpells.ts:78-84): the creature
	// at the player's tile, skipDefaultRespawn, owner the
	// caster. Api.SpawnNpc with an owner already sets the
	// skip marker and the owner (spawnnpcwiring.go); both
	// are set again here as TS sets them on its spawn, so
	// the marks hold whatever spawner answers.
	if npc := a.spawnNpcAt(npcID, player.Location(), player); npc != nil {
		npc.SetOwner(player)
		npc.SetSkipDefaultRespawn(true)
	}
	player.PerformAnimation(reanimationAnimation, 0)
	player.PerformGraphic(reanimationGraphic, 0, 0)
	addMagicXP(player, spell.xp)
}

// spawnNpcAt spawns through the installed spawner: the
// test override when set, else the Api's world spawner
// (Api.SpawnNpc, plugins/spawnnpc.go). Nil when neither
// answers (no spawner installed): the cast's payment, look
// and XP stand, as TS's spawn cannot fail.
func (a *arceuus) spawnNpcAt(id int, loc game.Location, owner *game.Player) *game.NPC {
	if a.spawnNpc != nil {
		return a.spawnNpc(id, loc, owner)
	}
	if a.api != nil {
		return a.api.SpawnNpc(id, loc, owner)
	}
	return nil
}

// ---- Zealot's robes (Reanimation.plugin.js:35-50) ----

// ZealotPieceGamevals is the Zealot's robes piece gameval
// names (bone-altars.json:11 zealot.pieces, read by
// Reanimation.plugin.js:38), in file order: helm, top,
// bottom, boots. cmd/server wiring resolves them to item
// ids through the cache gamevals (CacheDefinitions.
// getObjId, Reanimation.plugin.js:42) and installs them
// with SetZealotPieces.
var ZealotPieceGamevals = []string{
	"shades_prayer_helm",
	"shades_prayer_top",
	"shades_prayer_bottom",
	"shades_prayer_boots",
}

// zealotChancePerPiece is zealot.chancePerPiece
// (bone-altars.json:12): 1.25% per worn piece (Wiki:
// Zealot's robes).
const zealotChancePerPiece = 0.0125

// headSavedMessage is HEAD_SAVED_MESSAGE
// (Reanimation.plugin.js:39).
const headSavedMessage = "Your Zealot's robes save the ensouled head but still grant you experience."

// SetZealotPieces installs the resolved Zealot's robes
// item ids the head-save roll counts (cmd/server wiring:
// CacheDefinitions.GetObjId per ZealotPieceGamevals name).
// An empty install (NoCache mode, or no name resolved)
// leaves the roll at zero pieces: no head is ever saved,
// the no-definitions degradation.
func SetZealotPieces(ids []int) {
	pieces := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id > 0 {
			pieces[id] = true
		}
	}
	shared.zealotPieces = pieces
}

// zealotPiecesWorn counts the worn Zealot's robes pieces
// (Reanimation.plugin.js:41-44: the equipment items whose
// id is a piece id). Unresolved pieces (no install) count
// nothing.
func (a *arceuus) zealotPiecesWorn(player *game.Player) int {
	if player == nil || len(a.zealotPieces) == 0 {
		return 0
	}
	eq := player.Equipment()
	if eq == nil {
		return 0
	}
	worn := 0
	for _, item := range eq.Items() {
		if item.IsValid() && a.zealotPieces[item.ID()] {
			worn++
		}
	}
	return worn
}

// onHeadConsumed is the "reanimation:head-consumed"
// subscription (Reanimation.plugin.js:63): the robes may
// spare the head.
func (a *arceuus) onHeadConsumed(payload any) {
	request, ok := payload.(*HeadConsumedPayload)
	if !ok || request == nil || request.Player == nil {
		return
	}
	a.maybeSaveHead(request)
}

// maybeSaveHead is maybeSaveHead (Reanimation.plugin.js:
// 47-51): one roll against the cumulative chance — worn
// pieces x 1.25%, not a roll per piece. Saved, the head
// stays and the line goes out; the cast's XP is granted
// either way by the cast itself.
func (a *arceuus) maybeSaveHead(request *HeadConsumedPayload) {
	chance := float64(a.zealotPiecesWorn(request.Player)) * zealotChancePerPiece
	if chance <= 0 || a.randFloat() >= chance {
		return
	}
	request.Saved = true
	request.Player.SendMessage(headSavedMessage)
}

// ---- the Prayer XP reward (Reanimation.plugin.js:11-17, 52-58) ----

// prayerXPByNpcID is PRAYER_XP_BY_NAME
// (Reanimation.plugin.js:11-17) keyed by NPC id through
// NPC_BY_HEAD: the reanimated creature -> Prayer XP on its
// death (Wiki: Ensouled heads table), 130 for the goblin
// to 1560 for the dragon. All 23, in the plugin's order.
var prayerXPByNpcID = map[int]int{
	7018:  130,  // REANIMATED_GOBLIN
	7019:  182,  // REANIMATED_MONKEY
	7020:  286,  // REANIMATED_IMP
	7021:  364,  // REANIMATED_MINOTAUR
	7022:  454,  // REANIMATED_SCORPION
	7023:  480,  // REANIMATED_BEAR
	7024:  494,  // REANIMATED_UNICORN
	7025:  520,  // REANIMATED_DOG
	7026:  584,  // REANIMATED_CHAOS_DRUID
	7027:  650,  // REANIMATED_GIANT
	7028:  716,  // REANIMATED_OGRE
	7029:  754,  // REANIMATED_ELF
	7030:  780,  // REANIMATED_TROLL
	7031:  832,  // REANIMATED_HORROR
	7032:  884,  // REANIMATED_KALPHITE
	7033:  936,  // REANIMATED_DAGANNOTH
	7034:  1040, // REANIMATED_BLOODVELD
	7035:  1104, // REANIMATED_TZHAAR
	7036:  1170, // REANIMATED_DEMON
	11463: 1200, // REANIMATED_HELLHOUND
	7037:  1234, // REANIMATED_AVIANSIE
	7038:  1300, // REANIMATED_ABYSSAL
	7039:  1560, // REANIMATED_DRAGON
}

// rewardReanimationKill is rewardReanimationKill
// (Reanimation.plugin.js:52-58): a reanimated creature's
// death grants its Prayer XP to its owner when the owner
// is the killer — the creature is the caster's own, so
// only its owner is rewarded (the plugin's inferred rule,
// Reanimation.plugin.js:4-6). TS checks owner.isPlayer();
// the Go Owner() is a *Player by construction, so a
// non-nil owner is the player check.
func (a *arceuus) rewardReanimationKill(event *plugins.NpcDeathEvent) {
	if event == nil || event.NPC == nil || event.Killer == nil {
		return
	}
	xp, ok := prayerXPByNpcID[event.NpcID]
	if !ok || xp <= 0 {
		return
	}
	owner := event.NPC.Owner()
	if owner == nil || owner != event.Killer {
		return
	}
	if skills := owner.Skills(); skills != nil {
		skills.AddExperiences(game.SkillPrayer, xp)
	}
}
