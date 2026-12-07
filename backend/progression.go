package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"slices"
)

// Only the trusted replay worker constructs this value. HTTP decoders must
// never read XP, timing or victory from claims sent by the player.
type progressionEvidence struct {
	BaseXP, JobXP, Seconds float64
	RunLevel, TotalKills   int
	Kills                  map[string]int
	MVPs                   []string
	Won                    bool
}

type progressionStart struct {
	BaseLevel, JobLevel, Rules int
	BaseXP, JobXP              float64
	Job, Promotion, Pet        string
}

var errProgressionStale = errors.New("verified run progression snapshot has changed")

const progressionBaseCap = 99
const progressionRules = 5
const progressionPetStart = 250
const progressionPetMax = 1000

// Original build 7e733d390: NQ, VQ and XK from soul_linker-JI7_ZzFw.js.
func progressionBaseNeed(l int) float64 {
	level := float64(l)
	return math.Round(30 * level * level * math.Pow(1.07, level))
}
func progressionJobNeed(l int) float64 {
	a := .47 * float64(l)
	return max(10, math.Round(.75*.47*30*a*a*math.Pow(1.07, a)))
}
func progressionJobMax(_ string) int {
	// All selectable jobs in the current build are rank 1 or 2 (max 50).
	// The client's rank 3 ceiling of 70 is not used by a selectable job.
	return 50
}

func progressionLevelXP(level int, xp, gain float64, need func(int) float64, cap int) (int, float64) {
	for xp += gain; level < cap && xp >= need(level); level++ {
		xp -= need(level)
	}
	if level >= cap {
		return cap, 0
	}
	return level, xp
}

type progressionCharacter struct {
	ID, Job, Promotion, Pet     string
	Level, JobLevel, LevelRules int
	BaseJobLevel                int
	Exp, JobExp                 float64
}

func progressionParseChars(doc map[string]json.RawMessage) ([]map[string]json.RawMessage, error) {
	raw := doc["characters.v1"]
	if len(raw) == 0 {
		return []map[string]json.RawMessage{}, nil
	}
	var text string
	var items []map[string]json.RawMessage
	if json.Unmarshal(raw, &text) != nil || json.Unmarshal([]byte(text), &items) != nil || items == nil || len(items) > 96 {
		return nil, errTradeMissing
	}
	seen := map[string]bool{}
	for _, c := range items {
		var id string
		if json.Unmarshal(c["id"], &id) != nil || !validOpKey(id) || seen[id] {
			return nil, errTradeMissing
		}
		seen[id] = true
	}
	return items, nil
}

func progressionDecodeCharacter(raw map[string]json.RawMessage) (progressionCharacter, error) {
	c := progressionCharacter{Level: 1, JobLevel: 1}
	b, e := json.Marshal(raw)
	if e != nil {
		return c, e
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, errTradeMissing
	}
	if c.Job == "novice" {
		c.Job = "swordsman"
	}
	if c.Level < 1 || c.Level > progressionBaseCap || c.JobLevel < 1 || c.JobLevel > progressionJobMax(c.Job) || c.Exp < 0 || c.JobExp < 0 || c.Exp > 1e9 || c.JobExp > 1e9 {
		return c, errTradeMissing
	}
	if c.LevelRules < 1 {
		c.LevelRules = 1
	}
	return c, nil
}

func progressionFindCharacter(doc map[string]json.RawMessage, charID string) ([]map[string]json.RawMessage, map[string]json.RawMessage, progressionCharacter, error) {
	if !validOpKey(charID) || charID == "dev" {
		return nil, nil, progressionCharacter{}, errTradeMissing
	}
	chars, e := progressionParseChars(doc)
	if e != nil {
		return nil, nil, progressionCharacter{}, e
	}
	for _, raw := range chars {
		var id string
		_ = json.Unmarshal(raw["id"], &id)
		if id == charID {
			c, e := progressionDecodeCharacter(raw)
			return chars, raw, c, e
		}
	}
	return nil, nil, progressionCharacter{}, errTradeMissing
}

func progressionCurrent(c progressionCharacter) progressionStart {
	return progressionStart{BaseLevel: c.Level, JobLevel: c.JobLevel, Rules: c.LevelRules, BaseXP: c.Exp, JobXP: c.JobExp, Job: c.Job, Promotion: c.Promotion, Pet: c.Pet}
}

func progressionSnapshot(doc map[string]json.RawMessage, charID string) (progressionStart, error) {
	_, _, c, e := progressionFindCharacter(doc, charID)
	return progressionCurrent(c), e
}

func progressionStoreCloudObject(doc map[string]json.RawMessage, key string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return economyStoreJSON(doc, key, string(b))
}

func progressionDecodeCloudObject(doc map[string]json.RawMessage, key string) (map[string]json.RawMessage, error) {
	v := map[string]json.RawMessage{}
	if raw := doc[key]; len(raw) > 0 {
		var text string
		if json.Unmarshal(raw, &text) != nil || json.Unmarshal([]byte(text), &v) != nil || v == nil {
			return nil, errTradeMissing
		}
	}
	return v, nil
}

// No replay receipt or revision manipulation here: caller is responsible for an
// atomic MariaDB lock and an idempotent claim. Keep item grants and XP in the same
// write, never in a second retried side effect. The snapshot is taken at start
// from server-owned data and must not come from a later client post.
func progressionApplyVerified(doc map[string]json.RawMessage, charID, stage string, start progressionStart, proof progressionEvidence) (map[string]int, error) {
	cfg, ok := soloDropData.Stages[stage]
	if !ok || len(cfg.Bosses) == 0 || proof.TotalKills < 0 || proof.TotalKills > 100000 || proof.RunLevel < 1 || proof.RunLevel > 1000 || proof.Seconds < 0 || proof.Seconds > 86400 ||
		proof.BaseXP < 0 || proof.JobXP < 0 || proof.BaseXP > 1e9 || proof.JobXP > 1e9 ||
		math.IsNaN(proof.BaseXP) || math.IsNaN(proof.JobXP) || math.IsNaN(proof.Seconds) || len(proof.Kills) > 256 || len(proof.MVPs) > 32 {
		return nil, errTradeMissing
	}
	count := 0
	for mob, n := range proof.Kills {
		if !validOpKey(mob) || n < 0 || n > 100000 || count+n > proof.TotalKills {
			return nil, errTradeMissing
		}
		count += n
	}
	last := cfg.Bosses[len(cfg.Bosses)-1].ID
	validMVPs := map[string]bool{}
	for _, b := range cfg.Bosses {
		validMVPs[b.ID] = soloDropData.Enemies[b.ID].Boss == "mvp"
	}
	if cfg.Rare != nil {
		validMVPs[cfg.Rare.ID] = soloDropData.Enemies[cfg.Rare.ID].Boss == "mvp"
	}
	seen := map[string]bool{}
	for _, id := range proof.MVPs {
		if !validMVPs[id] || seen[id] || proof.Kills[id] < 1 {
			return nil, errTradeMissing
		}
		seen[id] = true
	}
	if proof.Won && !seen[last] {
		return nil, errTradeMissing
	}
	chars, raw, c, e := progressionFindCharacter(doc, charID)
	if e != nil {
		return nil, e
	}
	now := progressionCurrent(c)
	// A replay already started on the old placeholder remains valid when the
	// account migrates mid-run. That run never earned second-job XP.
	previousPromotion := storySecondJob(start.Job, start.Promotion)
	legacyRun := start.Promotion != "" && previousPromotion != "" && previousPromotion == c.Job &&
		c.Promotion == "" && c.BaseJobLevel == start.JobLevel && c.JobLevel == 1 && c.JobExp == 0
	if legacyRun {
		start.Job, start.Promotion, start.JobLevel, start.JobXP = c.Job, "", 1, 0
	}
	// Selecting another pet in town while a replay is pending cannot redirect
	// the earned intimacy to it. The original frozen pet remains the recipient.
	now.Pet = start.Pet
	if now != start {
		return nil, errProgressionStale
	}
	if c.LevelRules != progressionRules {
		return nil, errProgressionStale
	}
	base, job := math.Round(proof.BaseXP), math.Round(proof.JobXP)
	if c.Promotion != "" || legacyRun {
		job = 0
	}
	lev, xp := progressionLevelXP(c.Level, c.Exp, base, progressionBaseNeed, progressionBaseCap)
	jlev, jxp := progressionLevelXP(c.JobLevel, c.JobExp, job, progressionJobNeed, progressionJobMax(c.Job))
	for k, v := range map[string]any{"level": lev, "exp": xp, "jobLevel": jlev, "jobExp": jxp} {
		if e = economyStoreJSON(raw, k, v); e != nil {
			return nil, e
		}
	}

	record, e := progressionNestedMap(raw, "record")
	if e != nil {
		return nil, e
	}
	secs := int64(math.Floor(proof.Seconds))
	for k, n := range map[string]int64{"runs": 1, "totalTime": secs, "totalKills": int64(proof.TotalKills)} {
		if e = progressionCounter(record, k, n, false); e != nil {
			return nil, e
		}
	}
	if proof.Won {
		if e = progressionCounter(record, "wins", 1, false); e != nil {
			return nil, e
		}
	}
	for k, n := range map[string]int64{"bestTime": secs, "bestLevel": int64(proof.RunLevel), "bestKills": int64(proof.TotalKills)} {
		if e = progressionCounter(record, k, n, true); e != nil {
			return nil, e
		}
	}
	if e = economyStoreJSON(raw, "record", record); e != nil {
		return nil, e
	}
	for _, id := range proof.MVPs {
		if e = progressionAppendUnique(raw, "mvpsDefeated", id); e != nil {
			return nil, e
		}
	}
	if seen[last] {
		if e = progressionAppendUnique(raw, "stagesCleared", stage); e != nil {
			return nil, e
		}
	}
	if e = progressionStoreCloudObject(doc, "characters.v1", chars); e != nil {
		return nil, e
	}
	if e = progressionApplyAchievement(doc, stage, c.Job, proof, seen[last]); e != nil {
		return nil, e
	}
	if e = progressionApplyIntimacy(doc, start.Pet, secs); e != nil {
		return nil, e
	}
	return map[string]int{
		"exp": int(base), "levelsGained": lev - c.Level, "newLevel": lev, "statPoints": progressionStatBudget(lev) - progressionStatBudget(c.Level),
		"jobExp": int(job), "jobLevelsGained": jlev - c.JobLevel, "newJobLevel": jlev, "talentPoints": jlev - c.JobLevel,
	}, nil
}

func progressionNestedMap(doc map[string]json.RawMessage, key string) (map[string]json.RawMessage, error) {
	v := map[string]json.RawMessage{}
	if raw := doc[key]; len(raw) > 0 {
		if json.Unmarshal(raw, &v) != nil || v == nil {
			return nil, errTradeMissing
		}
	}
	return v, nil
}
func progressionCounter(doc map[string]json.RawMessage, k string, n int64, high bool) error {
	var old int64
	if raw := doc[k]; len(raw) > 0 {
		if json.Unmarshal(raw, &old) != nil || !validTradeAmount(old) {
			return errTradeMissing
		}
	}
	if high {
		n = max(old, n)
	} else {
		n += old
	}
	if !validTradeAmount(n) {
		return errTradeMissing
	}
	return economyStoreJSON(doc, k, n)
}
func progressionAppendUnique(doc map[string]json.RawMessage, k, value string) error {
	var out []string
	if raw := doc[k]; len(raw) > 0 && json.Unmarshal(raw, &out) != nil {
		return errTradeMissing
	}
	if slices.Contains(out, value) {
		return nil
	}
	if len(out) > 1024 {
		return errTradeMissing
	}
	return economyStoreJSON(doc, k, append(out, value))
}
func progressionApplyAchievement(doc map[string]json.RawMessage, stage, job string, p progressionEvidence, cleared bool) error {
	ach, e := progressionDecodeCloudObject(doc, "achievements.v1")
	if e != nil {
		return e
	}
	kills, e := progressionNestedMap(ach, "kills")
	if e != nil {
		return e
	}
	for k, n := range p.Kills {
		if e = progressionCounter(kills, k, int64(n), false); e != nil {
			return e
		}
	}
	if e = economyStoreJSON(ach, "kills", kills); e != nil {
		return e
	}
	for k, n := range map[string]int64{"runs": 1, "totalKills": int64(p.TotalKills)} {
		if e = progressionCounter(ach, k, n, false); e != nil {
			return e
		}
	}
	if e = progressionAppendUnique(ach, "jobs", job); e != nil {
		return e
	}
	if p.Won {
		if e = progressionCounter(ach, "wins", 1, false); e != nil {
			return e
		}
	}
	if cleared {
		if e = progressionAppendUnique(ach, "stages", stage); e != nil {
			return e
		}
	}
	return progressionStoreCloudObject(doc, "achievements.v1", ach)
}
func progressionApplyIntimacy(doc map[string]json.RawMessage, pet string, secs int64) error {
	if pet == "" || secs < 5 {
		return nil
	}
	bag, e := progressionDecodeCloudObject(doc, "pets.v1")
	if e != nil {
		return e
	}
	pets, e := progressionNestedMap(bag, "pets")
	if e != nil {
		return e
	}
	if len(pets[pet]) == 0 {
		return nil
	}
	p, e := progressionNestedMap(pets, pet)
	if e != nil {
		return e
	}
	var intimacy int64
	if x := p["intimacy"]; len(x) != 0 && json.Unmarshal(x, &intimacy) != nil {
		return errTradeMissing
	}
	if intimacy < 0 || intimacy > progressionPetMax {
		return errTradeMissing
	}
	if e = economyStoreJSON(p, "intimacy", min(progressionPetMax, intimacy+secs/5)); e != nil {
		return e
	}
	if e = economyStoreJSON(pets, pet, p); e != nil {
		return e
	}
	if e = economyStoreJSON(bag, "pets", pets); e != nil {
		return e
	}
	return progressionStoreCloudObject(doc, "pets.v1", bag)
}

func progressionStatBudget(level int) int {
	out := 48
	for i := 1; i < level; i++ {
		out += i/5 + 3
	}
	return out
}
func progressionValidStats(raw json.RawMessage, level int) bool {
	if len(raw) == 0 {
		return true
	}
	p := map[string]int{}
	if json.Unmarshal(raw, &p) != nil || p == nil || len(p) > 6 {
		return false
	}
	used := 0
	for key, stat := range p {
		if !slices.Contains([]string{"str", "agi", "vit", "int", "dex", "luk"}, key) || stat < 1 || stat > 99 {
			return false
		}
		for i := 1; i < stat; i++ {
			used += (i-1)/10 + 2
		}
	}
	return used <= progressionStatBudget(level)
}

// An opt-in save guard for an authority-enabled character. Existing account
// data is a migration baseline, not new progression proof. Keep other client-
// writable UI fields, but not combat-earned fields. Never enable this for an
// unsupported mode until its progression is produced by the server.
func progressionProtectCloud(previous, incoming map[string]json.RawMessage, managed map[string]bool, petAuthority bool) (bool, error) {
	if len(managed) == 0 && !petAuthority {
		return false, nil
	}
	changed := false
	if len(managed) > 0 {
		before, e := progressionParseChars(previous)
		if e != nil {
			return false, e
		}
		after, e := progressionParseChars(incoming)
		if e != nil {
			return false, e
		}
		old := map[string]map[string]json.RawMessage{}
		for _, c := range before {
			var id string
			_ = json.Unmarshal(c["id"], &id)
			old[id] = c
		}
		for _, c := range after {
			var id string
			_ = json.Unmarshal(c["id"], &id)
			if !managed[id] {
				continue
			}
			orig := old[id]
			if orig == nil {
				return false, errTradeMissing
			}
			for _, key := range []string{"job", "promotion", "baseJobLevel", "level", "jobLevel", "exp", "jobExp", "levelRules", "stagesCleared", "mvpsDefeated", "record"} {
				if !bytes.Equal(c[key], orig[key]) {
					if val, ok := orig[key]; ok {
						c[key] = val
					} else {
						delete(c, key)
					}
					changed = true
				}
			}
			serverCharacter, e := progressionDecodeCharacter(orig)
			if e != nil {
				return false, e
			}
			if !progressionValidStats(c["stats"], serverCharacter.Level) {
				if val, ok := orig["stats"]; ok {
					c["stats"] = val
				} else {
					delete(c, "stats")
				}
				changed = true
			}
		}
		if changed {
			if e = progressionStoreCloudObject(incoming, "characters.v1", after); e != nil {
				return false, e
			}
		}
	}
	if petAuthority {
		for _, key := range []string{"pets.v1", "achievements.v1"} {
			if !bytes.Equal(previous[key], incoming[key]) {
				if val, ok := previous[key]; ok {
					incoming[key] = val
				} else {
					delete(incoming, key)
				}
				changed = true
			}
		}
	}
	return changed, nil
}
