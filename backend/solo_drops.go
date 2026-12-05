package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
)

//go:embed solo_drop_catalog.json
var soloDropCatalog []byte

//go:embed solo_drop_schema.sql
var soloDropDDL string

type soloWave struct {
	From, To, PerSecond float64
	Pool                []string
}
type soloBoss struct {
	T  float64
	ID string
}
type soloStage struct {
	Tier, ItemLevel, RunLength int
	Waves                      []soloWave
	Bosses                     []soloBoss
}
type soloGear struct {
	ID                       int
	Rate                     float64
	Weapon, Physical, Unique bool
}
type soloEnemy struct {
	Card, Rolls int
	Boss, Group string
	Gear        []soloGear
}

var soloDropData struct {
	Stages  map[string]soloStage
	Enemies map[string]soloEnemy
}

func init() {
	if e := json.Unmarshal(soloDropCatalog, &soloDropData); e != nil {
		panic(e)
	}
}

type soloDropRun struct {
	Seed  uint32
	Mult  float64
	Speed int
	Easy  bool
}
type soloDropCap struct {
	Mob  int            `json:"mob"`
	Card int            `json:"card"`
	Boss map[string]int `json:"boss"`
}

const soloMobCap = 64
const soloCardCap = 16
const soloSpawnToleranceSeconds = 3

func soloBossGroup(id string, e soloEnemy) string {
	if e.Group != "" {
		return e.Group
	}
	return id
}
func soloMakeCap(stage soloStage) soloDropCap {
	c := soloDropCap{Mob: soloMobCap, Card: soloCardCap, Boss: map[string]int{}}
	for _, boss := range stage.Bosses {
		e := soloDropData.Enemies[boss.ID]
		g := soloBossGroup(boss.ID, e)
		c.Boss[g] = max(c.Boss[g], max(1, e.Rolls))
	}
	return c
}
func newSoloSeed() (uint32, error) {
	var buf [4]byte
	if _, e := rand.Read(buf[:]); e != nil {
		return 0, e
	}
	return binary.LittleEndian.Uint32(buf[:])&0x7fffffff | 1, nil
}
func soloSettings(mult, speed float64, easy bool) soloDropRun {
	if math.IsNaN(mult) || math.IsInf(mult, 0) || mult < 1 {
		mult = 1
	}
	pace := 1
	if speed == 2 || speed == 3 {
		pace = int(speed)
	}
	return soloDropRun{Mult: min(3, mult), Speed: pace, Easy: easy}
}
func soloRegister(ctx context.Context, db *sql.DB, id uint64, key, stage string, cfg soloDropRun) (soloDropRun, error) {
	seed, e := newSoloSeed()
	if e != nil {
		return cfg, e
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return cfg, e
	}
	defer tx.Rollback()
	var actual string
	var group sql.NullString
	var done bool
	if e = tx.QueryRowContext(ctx, "SELECT stage,group_key,finished FROM op_runs WHERE account_id=? AND run_key=? FOR UPDATE", id, key).Scan(&actual, &group, &done); e != nil {
		return cfg, e
	}
	if group.Valid || actual != stage || done {
		return cfg, errTradeMissing
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO op_solo_drop_runs(account_id,run_key,seed,mult,speed,easy) VALUES(?,?,?,?,?,?) ON DUPLICATE KEY UPDATE seed=seed", id, key, seed, cfg.Mult, cfg.Speed, cfg.Easy); e != nil {
		return cfg, e
	}
	cfg, e = soloReadConfig(tx, id, key)
	if e != nil {
		return cfg, e
	}
	return cfg, tx.Commit()
}
func soloReadConfig(tx *sql.Tx, id uint64, key string) (cfg soloDropRun, e error) {
	e = tx.QueryRow("SELECT seed,mult,speed,easy FROM op_solo_drop_runs WHERE account_id=? AND run_key=?", id, key).Scan(&cfg.Seed, &cfg.Mult, &cfg.Speed, &cfg.Easy)
	return
}

// Byte-for-byte parity with the original seeded roll for its ASCII mob IDs.
func soloRoll(seed uint32, id string, kill, kind int) float64 {
	h := seed ^ 2654435769
	s := id + ":" + strconv.Itoa(kill) + ":" + strconv.Itoa(kind)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 1540483477
		h ^= h >> 15
	}
	h ^= h >> 16
	h *= 2246822507
	h ^= h >> 13
	h *= 3266489909
	h ^= h >> 16
	return float64(h) / 4294967296
}
func soloRate(g soloGear, boss bool) float64 {
	if boss && g.Physical {
		return .15
	}
	if g.Rate <= 0 {
		return 0
	}
	t := max(0, min(1, (math.Log(g.Rate)-math.Log(2))/(math.Log(2000)-math.Log(2))))
	if boss {
		return (.1 + .05*t) * 3
	}
	return (.00015 + .00015*t) * 3
}
func soloEquipmentRoll(cfg soloDropRun, id string, e soloEnemy, idx int) (soloGear, bool) {
	miss := 1.0
	for _, v := range e.Gear {
		miss *= 1 - min(1, soloRate(v, e.Boss != "")*cfg.Mult/float64(cfg.Speed))
	}
	if soloRoll(cfg.Seed, id, idx, 0) >= 1-miss {
		return soloGear{}, false
	}
	total := 0.0
	for _, v := range e.Gear {
		if !v.Unique {
			total += soloRate(v, e.Boss != "")
		}
	}
	r := soloRoll(cfg.Seed, id, idx, 2) * total
	for _, v := range e.Gear {
		if v.Unique {
			continue
		}
		r -= soloRate(v, e.Boss != "")
		if r < 0 {
			return v, true
		}
	}
	return soloGear{}, false
}
func soloQuality(r float64, kind string, disc int, easy bool) int {
	minQ := 0
	switch kind {
	case "mini":
		minQ = 1
	case "mvp":
		minQ = 2
	}
	d := max(0, min(3, float64(disc)/1000))
	scale := 1 + d/(1+d)
	weights := [6]float64{55, 25, 13, 6.6, 1.5, 0}
	total, power := 0.0, 1.0
	for i, w := range weights {
		if i < minQ {
			weights[i] = 0
		} else {
			weights[i] = w * power
			total += weights[i]
		}
		power *= scale
	}
	if easy {
		factors := [6]float64{1, 1, 1, .7, .33, .33}
		removed, reuse := 0.0, 0.0
		for i, w := range weights {
			if factors[i] < 1 {
				removed += w * (1 - factors[i])
			} else {
				reuse += w
			}
		}
		if removed > 0 && reuse > 0 {
			for i, w := range weights {
				if factors[i] < 1 {
					weights[i] = w * factors[i]
				} else {
					weights[i] = w * (reuse + removed) / reuse
				}
			}
		}
	}
	n := r * total
	for i, w := range weights {
		n -= w
		if n < 0 {
			return i
		}
	}
	return minQ
}

func soloMobsByTime(stage soloStage, id string, secs float64) int {
	budget := 0.0
	for _, w := range stage.Waves {
		for _, x := range w.Pool {
			if x == id {
				budget += max(0, min(secs, w.To)-w.From) * w.PerSecond
				break
			}
		}
	}
	// Count difficulty can raise spawn throughput; bursts and summons add slack.
	if budget <= 0 {
		return 0
	}
	return int(math.Ceil(budget*4 + 40))
}
func soloBossKillsByTime(stage soloStage, id string, secs float64) int {
	count := 0
	for _, b := range stage.Bosses {
		if b.ID == id && secs >= b.T {
			count++
		}
	}
	return count
}
func soloDecodeClaims(a opRequest) (map[string]int, map[string][][]int, error) {
	kills := map[string]int{}
	claims := map[string][][]int{}
	if len(a.Kills) > 0 && json.Unmarshal(a.Kills, &kills) != nil {
		return nil, nil, errTradeMissing
	}
	if len(a.DR) > 0 && json.Unmarshal(a.DR, &claims) != nil {
		return nil, nil, errTradeMissing
	}
	if len(kills) > 256 || len(claims) > 256 {
		return nil, nil, errTradeMissing
	}
	for _, n := range kills {
		if n < 0 || n > 100000 {
			return nil, nil, errTradeMissing
		}
	}
	return kills, claims, nil
}
func soloDropGrant(stage soloStage, cfg soloDropRun, elapsed int, a opRequest) (opGrant, error) {
	g := emptyGrant()
	g.Bound = true
	kills, claims, e := soloDecodeClaims(a)
	if e != nil {
		return g, e
	}
	if len(claims) == 0 {
		return g, nil
	}
	// The browser is still the simulation host. These bounds verify candidate
	// eligibility and time, not that a player genuinely killed every mob.
	secs := min(float64(stage.RunLength), min(a.Secs, float64(elapsed*cfg.Speed)+soloSpawnToleranceSeconds))
	if a.Secs > float64(elapsed*cfg.Speed)+soloSpawnToleranceSeconds && a.Secs-float64(elapsed*cfg.Speed) > 10 {
		return g, errTradeMissing
	}
	cap := soloMakeCap(stage)
	ids := make([]string, 0, len(claims))
	for id := range claims {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	bossUsed := map[string]int{}
	mobCount := 0
	for _, id := range ids {
		enemy, ok := soloDropData.Enemies[id]
		if !ok {
			continue
		}
		limit := soloMobsByTime(stage, id, secs)
		if enemy.Boss != "" {
			limit = soloBossKillsByTime(stage, id, secs)
		}
		k := min(kills[id], limit)
		if k < 1 {
			continue
		}
		bids := claims[id]
		if len(bids) < 3 || len(bids) > 5 || len(bids[0]) != len(bids[2]) || len(bids[0]) > soloMobCap+32 || len(bids[1]) > soloCardCap {
			return g, errTradeMissing
		}
		equipmentSeen := map[int]bool{}
		for j, idx := range bids[0] {
			if idx < 1 || idx > k*max(1, enemy.Rolls) || equipmentSeen[idx] || bids[2][j] < 0 || bids[2][j] > 1_000_000 {
				continue
			}
			equipmentSeen[idx] = true
			group := soloBossGroup(id, enemy)
			if (enemy.Boss == "" && mobCount >= cap.Mob) || (enemy.Boss != "" && bossUsed[group] >= cap.Boss[group]) {
				continue
			}
			item, ok := soloEquipmentRoll(cfg, id, enemy, idx)
			if !ok {
				continue
			}
			q := soloQuality(soloRoll(cfg.Seed, id, idx, 3), enemy.Boss, bids[2][j], cfg.Easy)
			uid, e := opRandomUID()
			if e != nil {
				return g, e
			}
			counts := [6]int{0, 0, 1, 1, 2, 2}
			if item.Weapon {
				counts = [6]int{0, 1, 2, 3, 4, 4}
			}
			if enemy.Boss == "" {
				mobCount++
			} else {
				bossUsed[group]++
			}
			g.Gear = append(g.Gear, map[string]any{"uid": tradePrefix + uid, "itemId": item.ID, "quality": q, "tier": stage.Tier, "ilvl": stage.ItemLevel, "cards": make([]int, counts[q]), "affixes": []any{}})
		}
		if enemy.Card == 0 || enemy.Boss != "" && cfg.Easy {
			continue
		}
		chance := .001
		if enemy.Boss != "" {
			chance = .01
		} else if cfg.Easy {
			chance *= .5
		}
		chance *= cfg.Mult / float64(cfg.Speed)
		cardSeen := map[int]bool{}
		for _, idx := range bids[1] {
			if len(g.Cards) >= cap.Card {
				break
			}
			if idx < 1 || idx > k || cardSeen[idx] {
				continue
			}
			cardSeen[idx] = true
			if soloRoll(cfg.Seed, id, idx, 1) < chance {
				g.Cards = append(g.Cards, enemy.Card)
			}
		}
	}
	return g, nil
}
func soloMaybeGrant(tx *sql.Tx, id uint64, stageID string, elapsed int, a opRequest) (opGrant, bool, error) {
	stage, ok := soloDropData.Stages[stageID]
	if !ok {
		return emptyGrant(), false, nil
	}
	cfg, e := soloReadConfig(tx, id, a.Key)
	if errors.Is(e, sql.ErrNoRows) {
		return emptyGrant(), false, nil
	}
	if e != nil {
		return emptyGrant(), false, e
	}
	g, e := soloDropGrant(stage, cfg, elapsed, a)
	return g, true, e
}
