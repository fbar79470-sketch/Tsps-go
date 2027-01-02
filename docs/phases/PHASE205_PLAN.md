# Phase 205 — Gap-fixing batch 5 (2027-01-01)

HEAD 0694908 (Phase 204, content 685/685, quests 198/198).
Tyler approved processing; commit locally only, parent
merges/pushes/archives, no deploy. No verbatim upstream
imports; ids/data transcribed, logic reimplemented.
gopls ~/go/bin/gopls per touched file.

## Census

Sources: PORT_STATUS inert paragraphs (~214 named-gap
clauses after Phase 204), docs/SEAMS.md known limits,
per-file "Named gaps" headers, plus a hub-event census:
767 distinct literal emit names, 257 emit-only by literal
scan (mostly notifications / optional hooks; many
listeners register through helpers, so each candidate was
checked by hand). Highest impact fixable — dead actions
whose owner core already landed:

1. Grouping never answers grouping:leave/-disband/-stay
   (Phase 204 named them "no emitter"; batch8_a in fact
   emits all three from the GIM node, settings and
   creation sidepanel), and the snapshot's member
   "leaving" flag is hardcoded false, so the settings
   leave/stay toggle and pending-leave varbit can never
   move. grouping:leaving-period is answered by
   GroupIronman but nobody asks it.
2. Ironman never answers ironman:open-setup (Tutorial
   Island's Ironman dialogue option and skip-tutorial
   offer are dead) and answers ironman:mode only in the
   map shape — Tutorial Island's typed query reads mode
   "" forever, so the skip offer never even appears.
3. Pets never answers pets:wily-cat-status/
   -train-wily-cat/-naming-candidate: Ratcatchers'
   wily-cat training does nothing and its status reads
   no wily cat forever.
4. GiantsFoundry never listens giants-foundry:
   start-commission/-discard-preform (Sleeping Giants'
   tutorial commission starts nothing, Kovac's discard
   clears nothing), its tool use emits no foundry step
   (tutorial stages hammered/ground/finished never
   advance), and Sleeping Giants answers
   giants-foundry:access only in the typed shape while
   the foundry asks in the map shape, so mid-quest
   access always refuses.

5. Api.SendMultiChatboxPrompt accepts only
   PromptCallback values, but ~100 content call sites
   (prompt194's 65 plus direct sites) pass plain func()
   closures, so every one of those chatbox prompts
   silently never shows; prompts with more than five
   options (Ironman tutor, 7) are likewise rejected
   whole by the registry.

## Fixes

- SendMultiChatboxPrompt also accepts func() and
  func(*Player, int, string) callbacks, and paginates
  more than five options behind "More options..."
  (real option index/label preserved).
- Grouping: persisted member leaving flag (record,
  snapshot, groups.json, back-compatible omitempty);
  grouping:leave asks grouping:leaving-period — a
  formed group marks the member leaving (stay cancels),
  otherwise the member leaves immediately through the
  existing leave path; grouping:disband (leader) and
  grouping:stay answered. ::group leave unchanged.
- Ironman: ironman:mode answered in the typed shape
  too (Mode + Label); ironman:open-setup answered with
  the mode-choice prompt, Handled set, OnClosed fired
  exactly once on choose or decline.
- Pets: wily-cat status from held overgrown/wily cat
  items (1567-1572 -> 6555-6560, 7581 -> 7585, ids
  from data/definitions/item-gameplay.json) plus a
  persisted trained flag; train converts a held
  overgrown cat to its wily form; naming-candidate
  answered for a held cat/kitten/wily or follower.
- GiantsFoundry: start-commission seats a preform
  (tutorial tier) and records the commission;
  discard-preform clears it; tool use emits
  hammered/ground/finished steps. Sleeping Giants
  answers access/mould-access in the map shape too.

## Remaining (named, not hidden)

Templated raid/minigame scenes, scoreboard HUDs beyond
the boss bar, group matchmaking, shared/PvP minigame
instances, kicked/leaving removal after the leaving
period and step-down completion timing (no period
duration data), book:open viewer, league:pact-echo-hit
and combat:consume-charge/-melee-charge sparing (no
producer data), PvP-world map-flags bit, league region
gating, chatbox-driven interfaces, in-process
registries, Phase 200 engine-owned persistence limits.
None live/phone-verified.
