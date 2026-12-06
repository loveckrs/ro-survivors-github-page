package main

import (
	"encoding/json"
)

type tradeOfferData struct {
	Gear  []map[string]any `json:"gear"`
	Cards [][]int          `json:"cards"`
	Ores  [][]int          `json:"ores"`
	Kafra int64            `json:"kafra"`
}
type tradePair struct {
	Key      string
	Version  uint64
	Rules    uint64
	Settings tradeRules
}
type tradeSide struct {
	Pair  *tradePair
	Quote tradeQuote
	Offer tradeOfferData
	Lock  bool
	OK    bool
}

func emptyTradeOffer() tradeOfferData {
	return tradeOfferData{Gear: []map[string]any{}, Cards: [][]int{}, Ores: [][]int{}}
}
func parseTradeOffer(v any) (tradeOfferData, bool) {
	o := emptyTradeOffer()
	b, e := json.Marshal(v)
	if e != nil || len(b) > 16384 {
		return o, false
	}
	if json.Unmarshal(b, &o) != nil || len(o.Gear) > 5 || len(o.Cards) > 10 || len(o.Ores) != 0 || !validTradeAmount(o.Kafra) {
		return o, false
	}
	seen := map[string]bool{}
	for _, g := range o.Gear {
		uid, ok := g["uid"].(string)
		if !ok || uid == "" || len(uid) > 128 || seen[uid] {
			return o, false
		}
		seen[uid] = true
	}
	cards := map[int]bool{}
	for _, c := range o.Cards {
		if len(c) != 2 || c[0] <= 0 || c[1] <= 0 || !validTradeAmount(int64(c[1])) || cards[c[0]] {
			return o, false
		}
		cards[c[0]] = true
	}
	return o, true
}
func tradeEmpty(o tradeOfferData) bool {
	return len(o.Gear) == 0 && len(o.Cards) == 0 && len(o.Ores) == 0 && o.Kafra == 0
}
