package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

const storyPromotionStage = "prt_castle"

// The same base class mapping drives the existing rank-two equipment/job rules.
func storyBaseJob(job string) string {
	if job == "novice" {
		return "swordsman"
	}
	if base := economyJobBases[job]; base != "" {
		return base
	}
	return job
}
func storySecondJob(job, promotion string) string {
	if economyJobBases[job] != "" {
		return job
	}
	if promotion != "" && economyJobBases[promotion] == storyBaseJob(job) && economyJobBases[promotion] != "" {
		return promotion
	}
	return ""
}

type storyJobState struct {
	ID, Job, Promotion string
	JobLevel           int
	JobExp             float64
	BaseJobLevel       int
	Cleared            []string `json:"stagesCleared"`
	MVPs               []string `json:"mvpsDefeated"`
	Dev                bool
}

func storyJobRead(raw map[string]json.RawMessage) (storyJobState, error) {
	s := storyJobState{JobLevel: 1}
	b, e := json.Marshal(raw)
	if e != nil {
		return s, e
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return s, errTradeMissing
	}
	return s, nil
}

func storyRoster(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	if len(doc["characters.v1"]) == 0 {
		return nil, nil
	}
	var value string
	var chars []map[string]json.RawMessage
	if json.Unmarshal(doc["characters.v1"], &value) != nil || json.Unmarshal([]byte(value), &chars) != nil || len(chars) > 100 {
		return nil, errTradeMissing
	}
	seen := map[string]bool{}
	for _, char := range chars {
		var id string
		if json.Unmarshal(char["id"], &id) != nil || !validOpKey(id) || seen[id] {
			return nil, errTradeMissing
		}
		seen[id] = true
	}
	return chars, nil
}
func storyPut(raw map[string]json.RawMessage, key string, value any) bool {
	b, _ := json.Marshal(value)
	if bytes.Equal(raw[key], b) {
		return false
	}
	raw[key] = b
	return true
}
func storyRemove(raw map[string]json.RawMessage, key string) bool {
	if _, ok := raw[key]; !ok {
		return false
	}
	delete(raw, key)
	return true
}
func storyResetForPromotion(raw map[string]json.RawMessage, target string, baseLevel int) bool {
	changed := storyPut(raw, "job", target)
	changed = storyPut(raw, "baseJobLevel", baseLevel) || changed
	changed = storyPut(raw, "jobLevel", 1) || changed
	changed = storyPut(raw, "jobExp", 0) || changed
	changed = storyRemove(raw, "promotion") || changed
	changed = storyRemove(raw, "spec") || changed
	return changed
}

func storyMigrateLegacy(doc map[string]json.RawMessage) (bool, error) {
	chars, e := storyRoster(doc)
	if e != nil {
		return false, e
	}
	changed := false
	for _, raw := range chars {
		s, e := storyJobRead(raw)
		if e != nil {
			return false, e
		}
		if s.Dev || s.ID == "dev" {
			continue
		}
		second := storySecondJob(s.Job, s.Promotion)
		if second == "" {
			continue
		}
		if s.Job != second {
			// Before this release the first-job XP was frozen at promotion. Only
			// reset that one legacy field; ranks, inventory and character ID stay intact.
			changed = storyResetForPromotion(raw, second, min(50, max(1, s.JobLevel))) || changed
		} else {
			if s.BaseJobLevel < 1 || s.BaseJobLevel > 50 {
				changed = storyPut(raw, "baseJobLevel", 50) || changed
			}
			changed = storyRemove(raw, "promotion") || changed
		}
	}
	if changed {
		e = progressionStoreCloudObject(doc, "characters.v1", chars)
	}
	return changed, e
}

// IDs encode the job and branch in the bundled talent registry. Check
// job budgets without maintaining a duplicate catalog of node effects.
func storyTalentsValid(raw map[string]json.RawMessage, job string, jobLevel, baseLevel int) bool {
	if economyJobBases[job] == "" {
		return true
	}
	if jobLevel < 1 || jobLevel > 50 || baseLevel < 1 || baseLevel > 50 {
		return false
	}
	var spec *int
	if v := raw["spec"]; len(v) > 0 && (json.Unmarshal(v, &spec) != nil || spec != nil && (*spec < 0 || *spec > 2)) {
		return false
	}
	var values map[string]int
	if v := raw["talents"]; len(v) > 0 && json.Unmarshal(v, &values) != nil {
		return false
	}
	if len(values) > 1000 {
		return false
	}
	active, base, branch := 0, 0, -1
	for key, n := range values {
		if n == 0 {
			continue
		}
		parts := strings.SplitN(key, ".", 3)
		if n < 0 || n > 50 || len(parts) != 3 || parts[2] == "" || len(parts[1]) != 1 || parts[1][0] < '0' || parts[1][0] > '2' {
			return false
		}
		if parts[0] == job {
			b := int(parts[1][0] - '0')
			if branch >= 0 && branch != b || spec != nil && *spec != b {
				return false
			}
			branch = b
			active += n
		} else if parts[0] == economyJobBases[job] {
			base += n
		} else {
			return false
		}
	}
	return active <= jobLevel && base <= baseLevel
}

type storyPromotionAuth func(character string, skip bool) (bool, error)

// Keep the normal client-authored story result, but tie the one-time class
// change to that character's registered Castle run. Skip run keys are only
// minted by the existing same-account story skip route.
func storyValidateTransitions(oldDoc, newDoc map[string]json.RawMessage, run string, authorize storyPromotionAuth) (bool, error) {
	before, e := storyRoster(oldDoc)
	if e != nil {
		return false, e
	}
	after, e := storyRoster(newDoc)
	if e != nil {
		return false, e
	}
	old := map[string]map[string]json.RawMessage{}
	for _, raw := range before {
		var id string
		_ = json.Unmarshal(raw["id"], &id)
		old[id] = raw
	}
	changed := false
	usedRun := false
	for _, raw := range after {
		next, e := storyJobRead(raw)
		if e != nil {
			return false, e
		}
		orig := old[next.ID]
		nextSecond := storySecondJob(next.Job, next.Promotion)
		if orig == nil {
			// Guest import uses POST /api/register and has its own saved-document migration.
			if nextSecond != "" || next.Promotion != "" {
				return false, errTradeMissing
			}
			changed = storyRemove(raw, "baseJobLevel") || changed
			continue
		}
		prev, e := storyJobRead(orig)
		if e != nil {
			return false, e
		}
		previousSecond := storySecondJob(prev.Job, prev.Promotion)
		if previousSecond != "" {
			if (nextSecond != "" && nextSecond != previousSecond) || storyBaseJob(next.Job) != storyBaseJob(previousSecond) {
				return false, errTradeMissing
			}
			base := prev.BaseJobLevel
			if prev.Job != previousSecond {
				base = min(50, max(1, prev.JobLevel))
			}
			if base < 1 || base > 50 {
				base = 50
			}
			if prev.Job != previousSecond {
				changed = storyResetForPromotion(raw, previousSecond, base) || changed
			} else if next.Job != previousSecond {
				// A legacy tab may still send its old first-job levels and talents
				// after reconnecting. Restore the already-promoted server state.
				for _, k := range []string{"job", "jobLevel", "jobExp", "talents", "spec"} {
					if !bytes.Equal(raw[k], orig[k]) {
						if v, ok := orig[k]; ok {
							raw[k] = v
						} else {
							delete(raw, k)
						}
						changed = true
					}
				}
			}
			if lev, e := storyJobRead(raw); e != nil || lev.JobLevel < 1 || lev.JobLevel > 50 || lev.JobExp < 0 || lev.JobExp > 1e9 || (next.Job == previousSecond && !storyTalentsValid(raw, previousSecond, lev.JobLevel, base)) {
				return false, errTradeMissing
			}
			changed = storyPut(raw, "baseJobLevel", base) || changed
			changed = storyRemove(raw, "promotion") || changed
			continue
		}
		if nextSecond == "" {
			if next.Promotion != prev.Promotion || storyBaseJob(next.Job) != storyBaseJob(prev.Job) {
				return false, errTradeMissing
			}
			changed = storyRemove(raw, "baseJobLevel") || changed
			continue
		}
		skip := strings.HasPrefix(run, "skip-")
		if usedRun || prev.Dev || next.Dev || next.ID == "dev" || !validOpKey(run) || authorize == nil ||
			economyJobBases[nextSecond] != storyBaseJob(prev.Job) || prev.Promotion != "" || prev.JobLevel < 1 || prev.JobLevel > 50 ||
			slices.Contains(prev.Cleared, storyPromotionStage) || !slices.Contains(next.Cleared, storyPromotionStage) ||
			(!skip && (prev.JobLevel != 50 || !slices.Contains(prev.MVPs, "moonlight"))) {
			return false, errTradeMissing
		}
		ok, e := authorize(next.ID, skip)
		if e != nil {
			return false, e
		}
		if !ok {
			return false, errTradeMissing
		}
		usedRun = true
		changed = storyResetForPromotion(raw, nextSecond, prev.JobLevel) || changed
		if !storyTalentsValid(raw, nextSecond, 1, prev.JobLevel) {
			return false, errTradeMissing
		}
	}
	if changed {
		e = progressionStoreCloudObject(newDoc, "characters.v1", after)
	}
	return changed, e
}

func storyAuthorizePromotion(ctx context.Context, tx *sql.Tx, account uint64, run string) storyPromotionAuth {
	return func(character string, skip bool) (bool, error) {
		if skip && run != storySkipRunKey(character, storyPromotionStage) {
			return false, nil
		}
		var found bool
		e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM game_runs WHERE account_id=? AND run_key=? AND stage=? AND char_id=?)", account, run, storyPromotionStage, character).Scan(&found)
		return found, e
	}
}

func storyMigrateStored(ctx context.Context, tx *sql.Tx, account uint64, doc map[string]json.RawMessage, rev *uint64) (json.RawMessage, error) {
	changed, e := storyMigrateLegacy(doc)
	if e != nil || !changed {
		return nil, e
	}
	raw, e := json.Marshal(doc)
	if e != nil {
		return nil, e
	}
	if len(raw) > tradeMaxSave {
		return nil, errTradeMissing
	}
	if _, e = tx.ExecContext(ctx, "UPDATE account_saves SET rev=rev+1,doc=? WHERE account_id=?", raw, account); e != nil {
		return nil, e
	}
	*rev = *rev + 1
	return raw, nil
}
