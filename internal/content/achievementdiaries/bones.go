package achievementdiaries

import (
	"strings"

	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// Bones to Peaches (EffectSpells.handleSpell, the peaches
// half; Bananas stays unhandled). DEVIATION (named in the
// plan): TS gates the cast behind the Mage Training Arena
// unlock (Graveyard: outside the graveyard, without
// mage-training-arena:bones-to-peaches the cast is refused);
// MTA is unported, so the cast is ungated — but the unlock
// attribute is honoured when present: a present non-true
// value refuses with the TS message, so a future MTA persist
// default of false gates it again.
const (
	bonesToPeachesSpellID = 15877
	bonesToPeachesAliasID = 6884
	peachID               = 6883
	bonesUnlockAttribute  = "mage-training-arena:bones-to-peaches"
	bonesUnlockMessage    = "You can only learn this spell from the Mage Training Arena."
	bonesGraphic          = 141
	bonesGraphicHeight    = 50 // GraphicHeight.MIDDLE
	bonesAnimation        = 722
	bonesSound            = 114
	bonesBaseExperience   = 35 // 35.5 truncated, the int-XP gap class
)

func (s *state) castBonesToPeaches(event *plugins.SpellCastEvent) {
	if event == nil || event.Handled {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(event.SpellName), "bones to peaches") &&
		event.SpellItemID != bonesToPeachesSpellID && event.SpellItemID != bonesToPeachesAliasID {
		return
	}
	player := event.Player
	if player == nil {
		return
	}
	event.Handled = true
	if player.HasAttribute(bonesUnlockAttribute) &&
		!attributeBool(player, bonesUnlockAttribute) {
		player.SendMessage(bonesUnlockMessage)
		return
	}
	spell := game.GetUtilitySpell(bonesToPeachesSpellID)
	if spell == nil || !spell.CanCast(player, false) {
		return
	}
	if !player.ClickDelayElapsed(500) {
		return
	}
	inventory := player.Inventory()
	held := inventory.GetValidItems()
	hasBones := false
	for _, item := range held {
		if game.IsFruitBone(item.ID()) {
			hasBones = true
		}
	}
	if !hasBones {
		player.SendMessage("You aren't holding any bones!")
		return
	}
	if !spell.CanCast(player, true) {
		return
	}
	converted := 0
	for _, item := range held {
		if game.IsFruitBone(item.ID()) {
			inventory.DeleteNumber(item.ID(), 1)
			inventory.Adds(peachID, 1)
			converted++
		}
	}
	player.PerformGraphic(bonesGraphic, bonesGraphicHeight, 0)
	player.PerformAnimation(bonesAnimation, 0)
	game.SendSoundEffect(player, bonesSound, 1, 0, 255)
	player.Skills().AddExperiences(game.SkillMagic, bonesBaseExperience)
	player.ResetClickDelay()
	if converted > 0 {
		s.emit("magic:spell-effect-succeeded", map[string]any{
			"player": player, "spellName": "Bones to peaches", "amount": converted,
		})
	}
}
