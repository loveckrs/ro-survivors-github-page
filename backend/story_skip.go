package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
)

// Match the original frontend's story-only filter and same-account prerequisite.
// The original client applies the selected story reward without EXP; it is
// never registered as a normal loot run or a source of verified trade assets.
func authorizeStorySkip(doc []byte, character, stage string) bool {
	if (stage != "sunken_story" && stage != "prt_castle") || character == "" || len(character) > 128 {
		return false
	}
	var d map[string]json.RawMessage
	var raw string
	var cs []struct {
		ID        string   `json:"id"`
		Job       string   `json:"job"`
		Dev       bool     `json:"dev"`
		Promotion string   `json:"promotion"`
		Cleared   []string `json:"stagesCleared"`
	}
	if json.Unmarshal(doc, &d) != nil || json.Unmarshal(d["characters.v1"], &raw) != nil || json.Unmarshal([]byte(raw), &cs) != nil {
		return false
	}
	target, clearedOther := false, false
	for _, c := range cs {
		cleared := slices.Contains(c.Cleared, stage) || stage == storyPromotionStage && storySecondJob(c.Job, c.Promotion) != ""
		if c.ID == character {
			if target || cleared || c.Dev {
				return false
			}
			target = true
		} else if c.ID != "" && !c.Dev && cleared {
			clearedOther = true
		}
	}
	return target && clearedOther
}
func storySkipRunKey(character,stage string) string {
 key:=sha256.Sum256([]byte(character+"\x00"+stage))
 return "skip-"+hex.EncodeToString(key[:16])
}
func storySkip(w http.ResponseWriter, r *http.Request, db *sql.DB, account uint64, character, stage string) {
	tx, e := db.BeginTx(r.Context(), nil)
	if e != nil {
		failure(w, 500, "internal")
		return
	}
	defer tx.Rollback()
	var doc []byte
	if e = tx.QueryRowContext(r.Context(), "SELECT doc FROM account_saves WHERE account_id=? FOR UPDATE", account).Scan(&doc); e != nil {
		failure(w, 500, "internal")
		return
	}
	if !authorizeStorySkip(doc, character, stage) {
		failure(w, 403, "missing")
		return
	}
	run := storySkipRunKey(character, stage)
	if _, e = tx.ExecContext(r.Context(), "INSERT INTO game_runs(account_id,run_key,stage,char_id) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE run_key=VALUES(run_key)", account, run, stage, character); e != nil {
		failure(w, 500, "internal")
		return
	}
	if e = tx.Commit(); e != nil {
		failure(w, 500, "internal")
		return
	}
	reply(w, 200, map[string]any{"run": run, "inc": 0})
}
