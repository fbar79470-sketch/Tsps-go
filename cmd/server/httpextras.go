package main

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"sync"

	"osrs-go-server/internal/cache"
	"osrs-go-server/internal/config"
	"osrs-go-server/internal/game"
	"osrs-go-server/internal/plugins"
)

// G6 HTTP extras: the /api resources and /regions routes the
// survey (§5) left after Phase 88's registry. Shapes follow
// upstream registration sites (ItemDefinitionLoader,
// Content.LeagueMode, MultiCombatApi, NetworkBuilder).

func installHTTPExtras(hub *plugins.Hub, worldDef *config.World, defs *cache.CacheDefinitions, itemSource game.ItemDefinitionSource) {
	items, _ := itemSource.(game.ShopItemDefinitionSource)
	if hub == nil {
		return
	}
	hub.RegisterBuiltinContentEndpoint("custom-items", func(_ url.Values, segments []string) any {
		if len(segments) > 0 {
			return nil
		}
		rows := []map[string]any{}
		if defs != nil {
			for _, item := range defs.GetCustomItems() {
				row := map[string]any{"id": item.ID}
				if item.BaseItemID != nil {
					row["baseItemId"] = *item.BaseItemID
				}
				if item.ObjType != nil {
					row["objType"] = item.ObjType
				}
				if item.ItemDef != nil {
					row["itemDef"] = item.ItemDef
				}
				if item.Models != nil {
					row["models"] = item.Models
				}
				if item.SpecialAttack != nil {
					special := map[string]any{}
					if item.SpecialAttack.From != nil {
						special["from"] = *item.SpecialAttack.From
					}
					if item.SpecialAttack.Energy != nil {
						special["energy"] = *item.SpecialAttack.Energy
					}
					row["specialAttack"] = special
				}
				rows = append(rows, row)
			}
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i]["id"].(int) < rows[j]["id"].(int) })
		return rows
	})
	hub.RegisterBuiltinContentEndpoint("custom-models", func(_ url.Values, segments []string) any {
		// Go has no custom-model pipeline (cache/custom.go):
		// no models registered, list empty, single 404.
		if len(segments) > 0 {
			return nil
		}
		return []map[string]any{}
	})
	var alchemyOnce sync.Once
	var alchemy map[string][2]int
	hub.RegisterBuiltinContentEndpoint("item-alchemy", func(_ url.Values, segments []string) any {
		if len(segments) > 0 {
			return nil
		}
		alchemyOnce.Do(func() {
			alchemy = map[string][2]int{}
			if defs == nil || items == nil {
				return
			}
			for id := 0; id < defs.GetCounts().Items; id++ {
				if items.IsNoted(id) {
					continue
				}
				if _, prices, ok := game.ExaminePricesFor(id, items); ok && (prices.HA > 0 || prices.LA > 0) {
					alchemy[strconv.Itoa(id)] = [2]int{prices.HA, prices.LA}
				}
			}
		})
		return alchemy
	})
	hub.RegisterBuiltinContentEndpoint("league-content", func(_ url.Values, segments []string) any {
		if len(segments) > 0 {
			return nil
		}
		// Plain world: no Go league mode. Gateway ServedCache
		// reads league null as no-league, serving plain cache.
		return map[string]any{"league": nil, "datasets": []any{}}
	})
	hub.RegisterBuiltinContentEndpoint("multi-combat", func(_ url.Values, segments []string) any {
		if len(segments) > 0 {
			return nil
		}
		bounds := []map[string]any{}
		if worldDef != nil {
			for _, zone := range worldDef.Zones {
				multi := false
				for _, tag := range zone.Tags {
					if tag == "multi-combat" {
						multi = true
					}
				}
				if !multi {
					continue
				}
				if !zone.Bounded {
					for plane := 0; plane < 4; plane++ {
						bounds = append(bounds, map[string]any{
							"minX": 0, "maxX": 0x3fff, "minY": 0, "maxY": 0x3fff, "z": plane,
						})
					}
					continue
				}
				bounds = append(bounds, map[string]any{
					"minX": zone.MinX, "maxX": zone.MaxX,
					"minY": zone.MinY, "maxY": zone.MaxY, "z": zone.Z,
				})
			}
		}
		return bounds
	})
}

var (
	regionsTerrainPattern = regexp.MustCompile(`^/regions/(\d+)\.terrain$`)
	regionsPackPattern    = regexp.MustCompile(`^/regions/(\d+)\.pack$`)
)

// regionsResolver ports NetworkBuilder's /regions routes.
func regionsResolver(replacements *game.MapRegionReplacementManager) func(string) (string, []byte, bool) {
	return func(rawURL string) (string, []byte, bool) {
		if rawURL == "/regions" {
			ids := []int{}
			if replacements != nil {
				ids = replacements.GetRegionIDs()
			}
			body, _ := json.Marshal(map[string]any{"regions": ids})
			return "application/json", body, true
		}
		if match := regionsTerrainPattern.FindStringSubmatch(rawURL); match != nil {
			if replacements == nil {
				return "", nil, false
			}
			id, _ := strconv.Atoi(match[1])
			terrain, _, ok := replacements.GetReplacementMapData(id)
			if !ok || terrain == nil {
				return "", nil, false
			}
			return "application/octet-stream", terrain, true
		}
		if match := regionsPackPattern.FindStringSubmatch(rawURL); match != nil {
			if replacements == nil {
				return "", nil, false
			}
			id, _ := strconv.Atoi(match[1])
			pack, ok := replacements.GetRegionPack(id, nil)
			if !ok {
				return "", nil, false
			}
			return "application/octet-stream", pack, true
		}
		return "", nil, false
	}
}
