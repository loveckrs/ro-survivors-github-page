package main

import (
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"
)

//go:embed reward_rules.json
var rewardRulesJSON []byte

type originalAffixItem struct {
	Offense int
	Skills  []int
}
type originalAffixRules struct {
	Primary, Utility         []string
	PrimaryValue, BasicBonus float64
	Abilities                map[string]float64
	Recipes                  [][]int
	SkillQuality             int
	Fallback                 string
	SkillBonus, TierMult     []float64
	Jobs                     []string
	Pools                    [][]string
	Items                    map[int]originalAffixItem
}

var rewardRules struct {
	Affix           originalAffixRules
	Eggs            map[string]int
	EggBoss, EggMob float64
	EggIntimacy     int
	GroupDivisors   []float64
}
var rewardPetForEgg map[int]string

func init() {
	if err := json.Unmarshal(rewardRulesJSON, &rewardRules); err != nil {
		panic(err)
	}
	rewardPetForEgg = make(map[int]string, len(rewardRules.Eggs))
	for mob, item := range rewardRules.Eggs {
		rewardPetForEgg[item] = mob
	}
}

type rewardAffix struct {
	Stat  string  `json:"stat"`
	Value float64 `json:"value"`
	Skill string  `json:"skill,omitempty"`
}
type rewardRNG func() (float64, error)

func rewardRandom() (float64, error) {
	var n [8]byte
	if _, err := rand.Read(n[:]); err != nil {
		return 0, err
	}
	return float64(binary.LittleEndian.Uint64(n[:])>>11) / (1 << 53), nil
}
func rewardChoice(rng rewardRNG, size int) (int, error) {
	if size < 1 {
		return 0, errTradeMissing
	}
	draw, err := rng()
	if err != nil {
		return 0, err
	}
	if math.IsNaN(draw) || draw < 0 || draw >= 1 {
		return 0, errTradeMissing
	}
	return int(draw * float64(size)), nil
}
func rewardAffixes(quality, tier, item int, job string, rng rewardRNG) ([]rewardAffix, error) {
	rules := rewardRules.Affix
	out := []rewardAffix{}
	if len(rules.Recipes) == 0 || len(rules.TierMult) == 0 {
		return nil, errTradeMissing
	}
	quality = min(max(0, quality), len(rules.Recipes)-1)
	mult := rules.TierMult[0]
	if tier > 0 && tier <= len(rules.TierMult) {
		mult = rules.TierMult[tier-1]
	}
	primary := append([]string{}, rules.Primary...)
	gear, known := rules.Items[item]
	if !known {
		return nil, errTradeMissing
	}
	for _, kind := range rules.Recipes[quality] {
		if kind == 1 || kind == 2 {
			i, e := rewardChoice(rng, len(primary))
			if e != nil {
				return nil, e
			}
			out = append(out, rewardAffix{Stat: primary[i], Value: rules.PrimaryValue * mult})
			primary = append(primary[:i], primary[i+1:]...)
			continue
		}
		options := rules.Utility
		if kind == 3 {
			options = rules.Pools[gear.Offense]
		}
		i, e := rewardChoice(rng, len(options))
		if e != nil {
			return nil, e
		}
		stat := options[i]
		out = append(out, rewardAffix{Stat: stat, Value: math.Round(rules.Abilities[stat]*mult*1000) / 1000})
	}
	if quality >= rules.SkillQuality {
		jobIndex := 0
		for i, id := range rules.Jobs {
			if id == job {
				jobIndex = i
				break
			}
		}
		skills := rules.Pools[gear.Skills[jobIndex]]
		i, e := rewardChoice(rng, len(skills)+1)
		if e != nil {
			return nil, e
		}
		if i == len(skills) {
			out = append(out, rewardAffix{Stat: rules.Fallback, Value: math.Round(rules.BasicBonus*mult*1000) / 1000})
		} else {
			draw, e := rng()
			if e != nil {
				return nil, e
			}
			lo, hi := rules.SkillBonus[0], rules.SkillBonus[1]
			out = append(out, rewardAffix{Stat: "skill", Skill: skills[i], Value: math.Round((lo+(hi-lo)*draw)*100) / 100})
		}
	}
	return out, nil
}

// Resolve the job from the account's actual registered character, not the
// final loot payload. Unknown/legacy characters use the original all-jobs pool.
func rewardRunJob(tx *sql.Tx, id uint64, runKey string) (string, error) {
	var char string
	var raw []byte
	err := tx.QueryRow(`SELECT r.char_id,s.doc FROM game_runs r
	 JOIN account_saves s ON s.account_id=r.account_id WHERE r.account_id=? AND r.run_key=?`, id, runKey).Scan(&char, &raw)
	if errors.Is(err, sql.ErrNoRows) || err == nil && char == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc map[string]json.RawMessage
	var chars []struct{ ID, Job string }
	var encoded string
	if json.Unmarshal(raw, &doc) != nil {
		return "", errTradeMissing
	}
	if v := doc["characters.v1"]; v == nil {
		return "", nil
	} else if json.Unmarshal(v, &encoded) != nil || json.Unmarshal([]byte(encoded), &chars) != nil {
		return "", errTradeMissing
	}
	for _, c := range chars {
		if c.ID == char {
			return c.Job, nil
		}
	}
	return "", nil
}

// Coin flip for at least one independent original egg roll. This is drawn by
// the server, unlike gear/card seeds the browser needs to render pickups.
func rewardEggChance(base float64, attempts int) float64 {
	if base <= 0 || attempts < 1 {
		return 0
	}
	if base >= 1 {
		return 1
	}
	return -math.Expm1(float64(attempts) * math.Log1p(-base))
}

func rewardEggs(stage soloStage, cfg soloDropRun, secs float64, kills map[string]int, rng rewardRNG) ([]int, error) {
	out := []int{}
	if len(stage.Festival) > 0 {
		return out, nil
	}
	names := make([]string, 0, len(kills))
	for id := range kills {
		if rewardRules.Eggs[id] > 0 && !cfg.SkipEgg[id] {
			names = append(names, id)
		}
	}
	sort.Strings(names)
	for _, id := range names {
		enemy, ok := soloDropData.Enemies[id]
		if !ok {
			continue
		}
		limit := soloMobsByTime(stage, id, secs)
		if enemy.Boss != "" {
			// Present ordinary boss pets do not belong to grouped encounters.
			// Without per-boss order, never pretend a grouped boss was the last.
			if enemy.Group != "" {
				continue
			}
			limit = soloBossKillsByTime(stage, id, secs)
		}
		n := min(kills[id], limit)
		if n < 1 {
			continue
		}
		scale := cfg.Mult / float64(max(1, cfg.Speed))
		base := rewardRules.EggMob * scale
		if enemy.Boss != "" {
			base = rewardRules.EggBoss * scale
		}
		chance := rewardEggChance(base, n)
		if cfg.Party && enemy.Boss == "" {
			// The websocket witness bins observed ordinary/elite deaths by
			// the original party scale. No group minion eggs without that evidence.
			observations := cfg.EggObservations[id]
			miss := 1.0
			for bucket := len(rewardRules.GroupDivisors) - 1; bucket >= 0 && n > 0; bucket-- {
				count := min(n, observations[bucket])
				miss *= 1 - rewardEggChance(base/rewardRules.GroupDivisors[bucket], count)
				n -= count
			}
			chance = 1 - miss
		}
		if chance <= 0 {
			continue
		}
		x, e := rng()
		if e != nil {
			return nil, e
		}
		if x < chance {
			out = append(out, rewardRules.Eggs[id])
		}
	}
	return out, nil
}

func rewardPetSection(doc map[string]json.RawMessage) (section, pets map[string]json.RawMessage, err error) {
	section = map[string]json.RawMessage{}
	pets = map[string]json.RawMessage{}
	if v := doc["pets.v1"]; len(v) > 0 {
		var encoded string
		if json.Unmarshal(v, &encoded) != nil || json.Unmarshal([]byte(encoded), &section) != nil || section == nil {
			return nil, nil, errTradeMissing
		}
	}
	if raw := section["pets"]; len(raw) > 0 && (json.Unmarshal(raw, &pets) != nil || pets == nil) {
		return nil, nil, errTradeMissing
	}
	return section, pets, nil
}

func rewardHasPet(pets map[string]json.RawMessage, species string) bool {
	raw := pets[species]
	return len(raw) > 0 && string(raw) != "null"
}

func rewardOwnedPets(tx *sql.Tx, id uint64, lock bool) (map[string]json.RawMessage, error) {
	var raw []byte
	// Fetch only the allies' pet compartment, not their inventory.
	query := `SELECT JSON_EXTRACT(doc, '$."pets.v1"') FROM account_saves WHERE account_id=?`
	if lock {
		query += " FOR UPDATE"
	}
	err := tx.QueryRow(query, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, pets, err := rewardPetSection(map[string]json.RawMessage{"pets.v1": raw})
	return pets, err
}

func rewardApplyEggs(doc map[string]json.RawMessage, eggs []int, now time.Time) error {
	if len(eggs) == 0 {
		return nil
	}
	section, pets, err := rewardPetSection(doc)
	if err != nil {
		return err
	}
	changed := false
	for _, egg := range eggs {
		mob, ok := rewardPetForEgg[egg]
		if !ok {
			return errTradeMissing
		}
		if rewardHasPet(pets, mob) {
			continue
		}
		pets[mob], _ = json.Marshal(map[string]int64{"intimacy": int64(rewardRules.EggIntimacy), "at": now.UnixMilli()})
		changed = true
	}
	if !changed {
		return nil
	}
	if section["pets"], err = json.Marshal(pets); err != nil {
		return err
	}
	raw, err := json.Marshal(section)
	if err != nil {
		return err
	}
	doc["pets.v1"], err = json.Marshal(string(raw))
	return err
}
