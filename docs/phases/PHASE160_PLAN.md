# Phase 160 — Go gateway G6 HTTP extras (finish gateway)

HEAD 76c03d7 (G5). Server down, no deploy; parent pushes/archives.
Java sidecar stays working path; Go gateway opt-in GATEWAY_PORT.

Already landed pre-G6: ContentApi registry + ETag/304/404/405
(Phase 88), world-info, interfaces, item-prices, custom-animations,
sprites/login-screen; jav_config/worldlist (Phase 37).

G6 remaining per survey §5/G6:
- /api/custom-items, /api/custom-models[/<id>], /api/item-alchemy
  from Go cache/definition data (empty where no custom data).
- /api/league-content documented plain-world body
  {league:null,datasets:[]} (no Go league mode; gateway
  ServedCache treats as no-league).
- /api/multi-combat bounds from world.json zones.
- /regions, /regions/<id>.terrain, /regions/<id>.pack from
  MapRegionReplacementManager (NetworkBuilder.ts shapes).
- Cache-editor/world editor resources: dev-only upstream,
  not gateway-needed — named gap, not ported.
- Docs: PORT_STATUS gateway complete note + live checklist.

Transcribe only; no verbatim imports.
