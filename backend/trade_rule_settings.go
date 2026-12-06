package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type tradeRules struct {
	Preset         string `json:"preset"`
	BalanceEnabled bool   `json:"balanceEnabled"`
	BalancePercent int    `json:"balancePercent"`
	MinAgeDays     int    `json:"minAgeDays"`
	DailyLimit     int    `json:"dailyLimit"`
	Gear           [5]int `json:"gear"`
	Cards          [3]int `json:"cards"`
}

func defaultTradeRules() tradeRules {
	return tradeRules{"factory", true, 10, 3, 5, [5]int{2, 4, 8, 15, 25}, [3]int{12, 18, 30}}
}
func parseTradeRules(data []byte) (tradeRules, bool) {
	var v struct {
		Preset         string `json:"preset"`
		BalanceEnabled *bool  `json:"balanceEnabled"`
		BalancePercent *int   `json:"balancePercent"`
		MinAgeDays     *int   `json:"minAgeDays"`
		DailyLimit     *int   `json:"dailyLimit"`
		Gear           []*int `json:"gear"`
		Cards          []*int `json:"cards"`
	}
	if json.Unmarshal(data, &v) != nil || (v.Preset != "factory" && v.Preset != "custom") || v.BalanceEnabled == nil || v.BalancePercent == nil || *v.BalancePercent < 0 || *v.BalancePercent > 100 || v.MinAgeDays == nil || v.DailyLimit == nil || *v.MinAgeDays < 0 || *v.MinAgeDays > 3650 || *v.DailyLimit < 1 || *v.DailyLimit > 1000 || len(v.Gear) != 5 || len(v.Cards) != 3 {
		return tradeRules{}, false
	}
	r := tradeRules{Preset: v.Preset, BalanceEnabled: *v.BalanceEnabled, BalancePercent: *v.BalancePercent, MinAgeDays: *v.MinAgeDays, DailyLimit: *v.DailyLimit}
	for i, n := range v.Gear {
		if n == nil || *n < 0 || *n > 30 {
			return tradeRules{}, false
		}
		r.Gear[i] = *n
	}
	for i, n := range v.Cards {
		if n == nil || *n < 0 || *n > 30 {
			return tradeRules{}, false
		}
		r.Cards[i] = *n
	}
	return r, true
}
func readTradeRules(ctx context.Context, q tradeModeReader) (tradeRules, bool, error) {
	defaults := defaultTradeRules()
	var raw []byte
	err := q.QueryRowContext(ctx, "SELECT settings FROM trade_rule_settings WHERE id=1").Scan(&raw)
	if publicMissingMigration(err) {
		return defaults, false, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return defaults, true, nil
	}
	if err != nil {
		return defaults, false, err
	}
	data, ok := parseTradeRules(raw)
	if !ok {
		return defaults, false, errors.New("invalid saved trade requirements")
	}
	return data, true, nil
}
func (m tradeMode) requirements() tradeRules {
	if m.Rules.Preset != "custom" || m.Rules.DailyLimit < 1 {
		return defaultTradeRules()
	}
	return m.Rules
}

type tradeRequirementDenial struct {
	tradeDenial
	required int
}

func (d tradeRequirementDenial) Unwrap() error { return d.tradeDenial }

func (r tradeRules) balanced(a, b int64) bool {
	if !validTradeAmount(a) || !validTradeAmount(b) {
		return false
	}
	return !r.BalanceEnabled || min(a, b)*100 >= max(a, b)*int64(100-r.BalancePercent)
}
