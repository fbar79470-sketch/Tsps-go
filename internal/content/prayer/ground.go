// Ground-only bones (Prayer.plugin.js takeGroundOnlyBones
// / buryGroundOnlyBone / preventGroundOnlyBoneTransfer /
// preventGroundOnlyBoneTelegrab): bull bones and giant
// bones are handled on the ground, never in the inventory,
// at altars, or at the Ectofuntus.

package prayer

import (
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/listeners"
	"osrs-go-server/internal/plugins"
)

// groundBoneFor returns the item id and bone row when the
// ground item is a ground-only bone, or nil otherwise (TS
// groundBoneFor, Prayer.plugin.js:142-145).
func (p *prayer) groundBoneFor(itemID int) (int, *BoneRow) {
	bone := p.boneFor(itemID)
	if bone == nil || !bone.GroundOnly {
		return 0, nil
	}
	return itemID, bone
}

// takeGroundOnlyBones refuses the pickup of a ground-only
// bone (Prayer.plugin.js:147-151): the handler claims the
// pickup by setting Handled, and the player is told the
// bones will not fit in the backpack. A non-ground-only
// item leaves the event untouched.
func (p *prayer) takeGroundOnlyBones(event *plugins.GroundItemPickupEvent) {
	if event == nil || event.Player == nil {
		return
	}
	if _, bone := p.groundBoneFor(event.GroundItemID); bone == nil {
		return
	}
	event.Handled = true
	event.Player.SendMessage(GroundPickupRefusal)
}

// buryGroundOnlyBone buries a ground-only bone from the
// ground (Prayer.plugin.js:162-189): the click is claimed
// and, unless the player already asked not to be asked, a
// 3-option confirm prompt is shown first. The prompt's
// callbacks do the burying; the registry removes the
// interface before running them (game.MultiChatboxPrompt),
// so the callbacks do not remove it themselves.
func (p *prayer) buryGroundOnlyBone(event *plugins.GroundItemClickEvent) bool {
	if event == nil || event.Player == nil {
		return false
	}
	_, bone := p.groundBoneFor(event.GroundItemID)
	if bone == nil {
		return false
	}
	player := event.Player
	groundItem := event.GroundItem
	if player.GetAttribute(BuryWithoutAskingAttribute) == true {
		p.buryGroundBone(player, groundItem, bone)
		return true
	}
	if p.api == nil {
		return true
	}
	p.api.SendMultiChatboxPrompt(player, BuryConfirmation,
		"Yes", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			p.buryGroundBone(player, groundItem, bone)
		}),
		"No", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {}),
		"Yes, don't ask me again", plugins.PromptCallback(func(player *game.Player, optionIndex int, optionText string) {
			player.SetAttribute(BuryWithoutAskingAttribute, true)
			p.buryGroundBone(player, groundItem, bone)
		}))
	return true
}

// buryGroundBone buries one ground-only bone from its
// ground stack (the TS bury closure, Prayer.plugin.js:
// 164-172): a stack already pending removal is left alone;
// otherwise the stack is marked for removal, the bury
// animation and sound play, and the bone's XP is granted.
// No dig or bury messages, no restore: the ground bury
// gives XP only.
func (p *prayer) buryGroundBone(player *game.Player, groundItem *game.ItemOnGround, bone *BoneRow) {
	if player == nil || groundItem == nil || bone == nil {
		return
	}
	if groundItem.PendingRemoval {
		return
	}
	// Deregister the stack through the manager when the
	// seam is installed (DELETE fan-out to viewers); else
	// mark it PendingRemoval and let the manager clear it
	// on its next Process pass.
	if p.deregisterGroundItem != nil {
		p.deregisterGroundItem(groundItem)
	} else {
		groundItem.PendingRemoval = true
	}
	player.PerformAnimation(BuryAnimation, 0)
	game.SendSound(player, game.SoundBuryBones)
	recordBone253(player, groundBuriedAttr253, groundItem.ItemID)
	if player.Skills() != nil {
		player.Skills().AddExperiences(game.SkillPrayer, wholeXP(bone.XPTenths))
		add253(player, xpEarnedAttr253, wholeXP(bone.XPTenths))
	}
}

// preventGroundOnlyBoneTransfer refuses the transfer of a
// ground-only bone (Prayer.plugin.js:152-155): allow =
// false on the ground-items:take event.
func (p *prayer) preventGroundOnlyBoneTransfer(payload any) {
	event, ok := payload.(*listeners.GroundItemsTakeEvent)
	if !ok || event == nil {
		return
	}
	if _, bone := p.groundBoneFor(event.ItemID); bone == nil {
		return
	}
	event.Allow = false
}

// preventGroundOnlyBoneTelegrab refuses the telekinetic
// grab of a ground-only bone (Prayer.plugin.js:157-159):
// Allow = false on the magic:can-telekinetic-grab event.
func (p *prayer) preventGroundOnlyBoneTelegrab(payload any) {
	event, ok := payload.(*listeners.TelekineticGrabCheckEvent)
	if !ok || event == nil || event.GroundItem == nil {
		return
	}
	if _, bone := p.groundBoneFor(event.GroundItem.ItemID); bone == nil {
		return
	}
	event.Allow = false
}
