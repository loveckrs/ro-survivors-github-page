package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"
)

const groupDropRunTable = `CREATE TABLE IF NOT EXISTS op_group_drop_runs (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	stage VARCHAR(128) NOT NULL,
	seed INT UNSIGNED NOT NULL,
	mult DOUBLE NOT NULL,
	easy BOOLEAN NOT NULL,
	terminal_account BIGINT UNSIGNED NULL,
	terminal_elapsed INT UNSIGNED NULL,
	observed_kills JSON NULL
) ENGINE=InnoDB`

const groupDropMemberTable = `CREATE TABLE IF NOT EXISTS op_group_drop_members (
	group_key VARCHAR(128) NOT NULL,
	account_id BIGINT UNSIGNED NOT NULL,
	run_key VARCHAR(128) NOT NULL,
	PRIMARY KEY (group_key,account_id),
	UNIQUE KEY (account_id,run_key),
	FOREIGN KEY (account_id,run_key) REFERENCES op_runs(account_id,run_key) ON DELETE CASCADE
) ENGINE=InnoDB`

const groupDropBallotTable = `CREATE TABLE IF NOT EXISTS op_group_drop_items (
	group_key VARCHAR(128) NOT NULL PRIMARY KEY,
	items JSON NOT NULL,
	FOREIGN KEY (group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE
) ENGINE=InnoDB`

type groupDropPlan struct {
	stage string
	cfg   soloDropRun
}

// The ready check has authenticated the group plan and everyone accepts the
// same difficulty. As in Sn/DT in the client, party pace is always 1 and the
// five party ranges contribute up to .2 apiece to the loot multiplier.
func makeGroupDropPlan(trip map[string]any) groupDropPlan {
	stage, _ := trip["stage"].(string)
	diff, _ := trip["diff"].(map[string]any)
	mult := 1.0
	for _, a := range []struct {
		key string
		max float64
	}{{"count", 3}, {"damage", 1.5}, {"hp", 2}, {"speed", 1.5}, {"events", 2}} {
		n, _ := diff[a.key].(float64)
		if math.IsNaN(n) || math.IsInf(n, 0) {
			n = 1
		}
		mult += .2 * (min(a.max, max(1, n)) - 1) / (a.max - 1)
	}
	easy, _ := diff["easy"].(float64)
	var challengeMask uint8
	if easy != 1 && soloDropData.Stages[stage].Tier >= 3 {
		for i, k := range []string{"bossUp", "revenge", "totem", "caster"} {
			if n, _ := diff[k].(float64); n == 1 {
				challengeMask |= 1 << i
			}
		}
	}
	return groupDropPlan{stage, soloDropRun{Mult: mult, Speed: 1, Easy: easy == 1, ChallengeMask: challengeMask}}
}

func groupRegisterDrops(ctx context.Context, db *sql.DB, runs *runHub, id uint64, group, key, stageID string) (soloDropRun, soloDropCap, bool, error) {
	var cap soloDropCap
	plan, ok := runs.groupDropPlan(group, id)
	if !ok || plan.stage != "" && plan.stage != stageID {
		return plan.cfg, cap, false, errTradeMissing
	}
	stage, known := soloDropData.Stages[stageID]
	// Non-loot registrations and legacy rooms retain their old behavior.
	if plan.stage == "" {
		return plan.cfg, cap, false, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return plan.cfg, cap, false, err
	}
	defer tx.Rollback()
	var actual string
	var groupKey sql.NullString
	var done bool
	if err = tx.QueryRowContext(ctx,
		"SELECT stage,group_key,finished FROM op_runs WHERE account_id=? AND run_key=? FOR UPDATE", id, key,
	).Scan(&actual, &groupKey, &done); err != nil {
		return plan.cfg, cap, false, err
	}
	if !groupKey.Valid || groupKey.String != group || actual != stageID || done {
		return plan.cfg, cap, false, errTradeMissing
	}
	seed, err := newSoloSeed()
	if err != nil {
		return plan.cfg, cap, false, err
	}
	if stage.Tier >= 3 {
		seed = soloChallengeSeed(seed, plan.cfg.ChallengeMask)
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO op_group_drop_runs(group_key,stage,seed,mult,easy)
		VALUES(?,?,?,?,?) ON DUPLICATE KEY UPDATE group_key=group_key`,
		group, stageID, seed, plan.cfg.Mult, plan.cfg.Easy); err != nil {
		return plan.cfg, cap, false, err
	}
	cfg := soloDropRun{Speed: 1}
	var storedStage string
	var terminal sql.NullInt64
	if err = tx.QueryRowContext(ctx,
		"SELECT stage,seed,mult,easy,terminal_account FROM op_group_drop_runs WHERE group_key=?", group,
	).Scan(&storedStage, &cfg.Seed, &cfg.Mult, &cfg.Easy, &terminal); err != nil {
		return cfg, cap, false, err
	}
	if storedStage != stageID || terminal.Valid {
		return cfg, cap, false, errTradeMissing
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO op_group_drop_members(group_key,account_id,run_key)
	 VALUES(?,?,?) ON DUPLICATE KEY UPDATE run_key=run_key`, group, id, key); err != nil {
		return cfg, cap, false, err
	}
	var boundKey string
	if err = tx.QueryRowContext(ctx, "SELECT run_key FROM op_group_drop_members WHERE group_key=? AND account_id=?", group, id).Scan(&boundKey); err != nil {
		return cfg, cap, false, err
	}
	if boundKey != key {
		return cfg, cap, false, errTradeMissing
	}
	if !known {
		return cfg, cap, false, tx.Commit()
	}
	return cfg, soloMakeCap(stage), true, tx.Commit()
}

// Group game state is mirrored from its authenticated current host, not
// recomputed by the backend. Record unique spawn/death pairs actually seen
// on that socket; never grant a drop solely because a final HTTP report
// names a monster or claims an item. These are bounded observations, not a
// cryptographic proof that a hostile simulation host played honestly.
type groupDropWitness struct {
	started   time.Time
	ended     bool
	live      map[uint64]string
	elite     map[uint64]int
	seen      map[uint64]bool
	kills     map[string]int
	eggCounts map[string]map[int]int
}

func (g *groupDropWitness) newHost() {
	// Replica promotion starts a new numbering epoch; keep observed kills,
	// but wait for the new authenticated host to send its spawn snapshots.
	g.live = nil
	g.elite = nil
	g.seen = nil
}
func (g *groupDropWitness) goSince(at time.Time, secs *float64) {
	if g.ended || !g.started.IsZero() || secs == nil || *secs < 0 || *secs > 10 {
		return
	}
	g.started = at.Add(time.Duration(*secs * float64(time.Second)))
}
func (g *groupDropWitness) observe(at time.Time, raw json.RawMessage, players ...int) {
	if g.ended || g.started.IsZero() || at.Before(g.started) {
		return
	}
	var packet struct {
		New  [][]json.RawMessage `json:"n"`
		Dead []uint64            `json:"d"`
		Gone []uint64            `json:"g"`
	}
	if json.Unmarshal(raw, &packet) != nil || len(packet.New) > 256 || len(packet.Dead) > 2048 || len(packet.Gone) > 2048 {
		return
	}
	if g.live == nil {
		g.live = map[uint64]string{}
		g.elite = map[uint64]int{}
		g.seen = map[uint64]bool{}
	}
	for _, x := range packet.New {
		if len(x) < 2 || len(g.seen) >= 60000 {
			continue
		}
		var n uint64
		var species string
		if json.Unmarshal(x[0], &n) != nil || n == 0 || g.seen[n] || json.Unmarshal(x[1], &species) != nil {
			continue
		}
		if _, ok := soloDropData.Enemies[species]; ok {
			g.seen[n] = true
			g.live[n] = species
			if len(x) >= 3 {
				var e int
				if json.Unmarshal(x[2], &e) == nil && (e == 0 || e == 1) {
					g.elite[n] = e
				}
			}
		}
	}
	for _, id := range packet.Dead {
		if species, ok := g.live[id]; ok {
			if g.kills == nil {
				g.kills = map[string]int{}
			}
			g.kills[species] = min(g.kills[species]+1, 60000)
			if elite, ok := g.elite[id]; ok && len(players) > 0 && players[0] > 0 && rewardRules.Eggs[species] != 0 && soloDropData.Enemies[species].Boss == "" {
				// The original elite drop has no party divisor. Ordinary
				// mobs use x$ indexed by the active party size at observation.
				bucket := min(players[0], len(rewardRules.GroupDivisors)-1)
				if elite == 1 {
					bucket = 1
				}
				if g.eggCounts == nil {
					g.eggCounts = map[string]map[int]int{}
				}
				if g.eggCounts[species] == nil {
					g.eggCounts[species] = map[int]int{}
				}
				g.eggCounts[species][bucket] = min(g.eggCounts[species][bucket]+1, 60000)
			}
			delete(g.elite, id)
			delete(g.live, id)
		}
	}
	for _, id := range packet.Gone {
		delete(g.elite, id)
		delete(g.live, id)
	}
}

func (g *groupDropWitness) finish(db *sql.DB, plan groupDropPlan, group string, id uint64, at time.Time) error {
	if g.ended || plan.stage == "" {
		return nil
	}
	stage, ok := soloDropData.Stages[plan.stage]
	if !ok {
		return nil
	}
	elapsed := 0
	if !g.started.IsZero() {
		elapsed = max(0, min(stage.RunLength, int(at.Sub(g.started)/time.Second)))
	}
	kills := g.kills
	if kills == nil || elapsed == 0 {
		kills = map[string]int{}
	}
	k, err := json.Marshal(groupRewardObservation{Kills: kills, EggCounts: g.eggCounts})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// An unregistered host cannot close a loot run. The first authenticated
	// terminal report is immutable, including across reconnects.
	result, err := db.ExecContext(ctx, `UPDATE op_group_drop_runs d SET d.terminal_account=?,d.terminal_elapsed=?,d.observed_kills=?
		WHERE d.group_key=? AND d.terminal_account IS NULL
		AND EXISTS (
		  SELECT 1 FROM op_group_drop_members m JOIN op_runs r
		    ON r.account_id=m.account_id AND r.run_key=m.run_key
		  WHERE m.account_id=? AND m.group_key=d.group_key AND r.stage=d.stage AND r.group_key=d.group_key
		)`,
		id, elapsed, k, group, id)
	if err == nil {
		n, e := result.RowsAffected()
		g.ended = e == nil && n > 0
	}
	return err
}

type groupDropItem struct {
	Drop        opDrop         `json:"drop"`
	Gear        map[string]any `json:"gear,omitempty"`
	EggEligible []int          `json:"eggEligible,omitempty"`
}

func legacyGroupDropItems(drops []opDrop) []groupDropItem {
	items := make([]groupDropItem, 0, len(drops))
	for _, d := range drops {
		items = append(items, groupDropItem{Drop: d})
	}
	return items
}

func groupFrozenDrops(tx *sql.Tx, key string, legacyResult int) ([]groupDropItem, error) {
	var data []byte
	err := tx.QueryRow("SELECT items FROM op_group_drop_items WHERE group_key=?", key).Scan(&data)
	if err == nil {
		var items []groupDropItem
		err = json.Unmarshal(data, &items)
		return items, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if legacyResult >= 0 {
		drops := make([]opDrop, 0, legacyResult)
		for i := 0; i < legacyResult; i++ {
			drops = append(drops, opDrop{Kind: "gear", Ref: opRewardItem(key, 0), Quality: 0, Need: true})
		}
		return legacyGroupDropItems(drops), nil
	}
	items, err := groupVerifyReportedDrops(tx, key)
	if err != nil {
		return nil, err
	}
	data, err = json.Marshal(items)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec("INSERT INTO op_group_drop_items(group_key,items) VALUES(?,?)", key, data)
	return items, err
}

func groupVerifyReportedDrops(tx *sql.Tx, key string) ([]groupDropItem, error) {
	var stageID string
	var host sql.NullInt64
	var elapsed sql.NullInt64
	var observed []byte
	cfg := soloDropRun{Speed: 1}
	err := tx.QueryRow(`SELECT stage,seed,mult,easy,terminal_account,terminal_elapsed,observed_kills
		FROM op_group_drop_runs WHERE group_key=?`, key).Scan(&stageID, &cfg.Seed, &cfg.Mult, &cfg.Easy, &host, &elapsed, &observed)
	if errors.Is(err, sql.ErrNoRows) {
		drops, e := groupStarterDrops(tx, key)
		return legacyGroupDropItems(drops), e
	}
	items := []groupDropItem{}
	if err != nil {
		return nil, err
	}
	stage, ok := soloDropData.Stages[stageID]
	if !ok || !host.Valid || !elapsed.Valid || elapsed.Int64 == 0 {
		return items, nil
	}
	var progress []byte
	var keyInRun string
	err = tx.QueryRow(`SELECT r.progress,r.run_key FROM op_group_drop_members d JOIN op_runs r ON r.account_id=d.account_id AND r.run_key=d.run_key
		INNER JOIN op_group_members m ON m.group_key=d.group_key AND m.account_id=d.account_id
		WHERE d.group_key=? AND d.account_id=? AND r.stage=? AND r.group_key=d.group_key AND r.finished=1 AND m.done=1`,
		key, host.Int64, stageID).Scan(&progress, &keyInRun)
	if errors.Is(err, sql.ErrNoRows) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	var req opRequest
	proof, proofErr := readGroupRewardObservation(observed)
	if json.Unmarshal(progress, &req) != nil || proofErr != nil {
		return items, nil
	}
	kills, _, err := soloDecodeClaims(req)
	if err != nil {
		return items, nil
	}
	for id, n := range kills {
		kills[id] = min(n, proof.Kills[id])
	}
	req.Kills, err = json.Marshal(kills)
	if err != nil {
		return nil, err
	}
	rare, err := groupRecordedRare(tx, key, host.Int64, stage, kills)
	if err != nil {
		return nil, err
	}
	cfg.Party = true
	cfg.EggObservations = proof.EggCounts
	eggEligible, err := groupRewardEggEligible(tx, key)
	if err != nil {
		return nil, err
	}
	cfg.SkipEgg = make(map[string]bool, len(rewardRules.Eggs))
	for species := range rewardRules.Eggs {
		cfg.SkipEgg[species] = len(eggEligible[species]) == 0
	}
	cfg.Job, err = rewardRunJob(tx, uint64(host.Int64), keyInRun)
	if err != nil {
		return nil, err
	}
	cfg.ChallengeMask = soloSeedChallengeMask(cfg.Seed)
	grant, err := soloDropGrantWithRare(stage, cfg, int(elapsed.Int64), req, rare)
	if errors.Is(err, errTradeMissing) {
		return items, nil
	}
	if err != nil {
		return nil, err
	}
	for _, item := range grant.Gear {
		id, idOK := item["itemId"].(int)
		q, qOK := item["quality"].(int)
		if idOK && qOK {
			items = append(items, groupDropItem{Drop: opDrop{"gear", id, q, true}, Gear: item})
		}
	}
	for _, card := range grant.Cards {
		items = append(items, groupDropItem{Drop: opDrop{"card", card, 0, true}})
	}
	for _, egg := range grant.Eggs {
		items = append(items, groupDropItem{Drop: opDrop{"egg", egg, 0, true}, EggEligible: eggEligible[rewardPetForEgg[egg]]})
	}
	return items, nil
}

// The normal browser asks /api/rare on the current group host. A rare
// observation is eligible only when that same terminal host's bound run
// carries a persisted affirmative decision, in addition to both deaths.
func groupRecordedRare(tx *sql.Tx, group string, host int64, stage soloStage, kills map[string]int) (bool, error) {
	if stage.Rare == nil || kills[stage.Rare.ID] < 1 || kills["bacsojin"] < 1 {
		return false, nil
	}
	var won bool
	err := tx.QueryRow(`SELECT EXISTS (
   SELECT 1 FROM op_group_drop_members m JOIN op_rare_rolls r
    ON r.account_id=m.account_id AND r.run_key=m.run_key
   WHERE m.group_key=? AND m.account_id=? AND r.rare=1)`, group, host).Scan(&won)
	return won, err
}

func groupWonGrant(items []groupDropItem, rolls []*opRoll, owner int, key string) (opGrant, error) {
	grant := emptyGrant()
	if len(rolls) != len(items) {
		return grant, errTradeMissing
	}
	for i, roll := range rolls {
		if roll == nil || roll.Win != owner {
			continue
		}
		item := items[i]
		switch item.Drop.Kind {
		case "gear":
			if item.Gear != nil {
				grant.Gear = append(grant.Gear, item.Gear)
			} else {
				g, err := opOneGear(key, 0)
				if err != nil {
					return grant, err
				}
				grant.Gear = append(grant.Gear, g.Gear...)
			}
		case "card":
			grant.Cards = append(grant.Cards, item.Drop.Ref)
		case "egg":
			grant.Eggs = append(grant.Eggs, item.Drop.Ref)
		}
	}
	return grant, nil
}

func groupDropViews(items []groupDropItem) []opDrop {
	out := make([]opDrop, 0, len(items))
	for _, item := range items {
		out = append(out, item.Drop)
	}
	return out
}

func groupAllPicked(members []opMember, count int) bool {
	for _, m := range members {
		if !m.Done {
			continue
		}
		for idx := 0; idx < count; idx++ {
			if m.Picks[strconv.Itoa(idx)] == "" {
				return false
			}
		}
	}
	return true
}
