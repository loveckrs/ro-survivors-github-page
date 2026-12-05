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
	switch kind {
	case "gear":
		return aff >= tradeGearAffinity(quality) && aff <= 30
	case "card":
		return aff >= tradeCardAffinity(cardKind) && aff <= 30
	}
	return false
}
