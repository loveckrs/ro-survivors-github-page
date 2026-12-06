package main

import (
	_ "embed"
	"encoding/json"
	"math"
)

// Derived from the bundled client gear/card definitions (build 7e733d390).
//
//go:embed trade_catalog.json
var tradeCatalogJSON []byte

type gearMeta struct {
	Slot          string
	Bonuses       int
	Starter, Rare bool
}
type cardMeta struct {
	Kind     string
	Tier     int
	Compound string
}

var tradeCatalog struct {
	Gear  map[int]gearMeta
	Cards map[int]cardMeta
}

func init() {
	if err := json.Unmarshal(tradeCatalogJSON, &tradeCatalog); err != nil {
		panic(err)
	}
}
func validTradeAmount(n int64) bool { return n >= 0 && n <= 1_000_000_000_000 }
func cardSale(id int) int64 {
	m, ok := tradeCatalog.Cards[id]
	if !ok {
		return 0
	}
	base := 150
	switch m.Kind {
	case "miniboss":
		base = 3400
	case "mvp":
		base = 9000
	}
	return int64(math.Round(float64(base) * math.Pow(1.35, float64(m.Tier-1))))
}
func gearSale(g tradePiece) int64 {
	m, ok := tradeCatalog.Gear[g.Item]
	if !ok || m.Starter || g.Quality < 0 || g.Quality > 5 || g.Refine < 0 || g.Refine > 10 || g.Tier < 0 || g.Tier > 50 || len(g.Affixes) > 16 || len(g.Cards) > 8 {
		return 0
	}
	base := 20 + 10*m.Bonuses
	if m.Rare {
		base *= 3
	}
	quality := [6]int{1, 2, 4, 8, 16, 24}
	sale := float64(base*quality[g.Quality]+15*len(g.Affixes)+10*len(g.Cards)) * math.Pow(1.35, float64(max(0, g.Tier-1)))
	var refine int64
	bonus := 0.0
	for i := 1; i <= g.Refine; i++ {
		switch {
		case i <= 4:
			refine += 7
		case i <= 7:
			refine += 20
			bonus += 0.08
		default:
			if m.Slot == "weapon" || m.Slot == "acc" || m.Slot == "head_mid" || m.Slot == "head_low" {
				refine += 175
			} else {
				refine += 125
			}
			bonus += 0.20
		}
	}
	return int64(math.Round(sale*(1+bonus))) + refine
}

// Values are kept in tenths, so 1.7 times the sale price is exact.
// The low offer must be at least 90 percent of the high offer.
func tradeBalanced(a, b int64) bool { return 10*min(a, b) >= 9*max(a, b) }
