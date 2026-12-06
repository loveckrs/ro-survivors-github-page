package main

// Quality indexes follow the original common/uncommon/rare/epic/legendary order.
func tradeGearAffinity(quality int) int {
	switch quality {
	case 0:
		return 2
	case 1:
		return 4
	case 2:
		return 8
	case 3:
		return 15
	case 4:
		return 25
	}
	return 31
}
func tradeCardAffinity(kind string) int {
	switch kind {
	case "normal":
		return 12
	case "miniboss":
		return 18
	case "mvp":
		return 30
	}
	return 31
}

// Values must be computed from authoritative inventory and item metadata.
// Kafra is never exempt; unknown item classifications are never exempt.
func tradeAffinityExempt(aff int, kind string, quality int, cardKind string) bool {
	return defaultTradeRules().affinityExempt(aff, kind, quality, cardKind)
}
func (r tradeRules) affinityExempt(aff int, kind string, quality int, cardKind string) bool {
	if aff < 0 || aff > 30 {
		return false
	}
	switch kind {
	case "gear":
		return quality >= 0 && quality < len(r.Gear) && aff >= r.Gear[quality]
	case "card":
		for i, k := range [...]string{"normal", "miniboss", "mvp"} {
			if cardKind == k {
				return aff >= r.Cards[i]
			}
		}
	}
	return false
}
