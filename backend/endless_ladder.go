package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"time"
)

type endlessLadderRow struct {
	Rank  int    `json:"rank"`
	Name  string `json:"name"`
	Job   string `json:"job"`
	Score int64  `json:"score"`
	Wave  int    `json:"wave"`
	Mine  bool   `json:"mine"`
}

var endlessJobFilter = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

func endlessSeason(raw string, now time.Time) (string, time.Time, time.Time, bool) {
	if raw == "" || raw == "current" {
		raw = now.UTC().Format("2006-01")
	}
	if raw == "all" {
		return raw, time.Time{}, time.Time{}, true
	}
	s, e := time.Parse("2006-01", raw)
	if e != nil || s.Year() < 1 || s.Year() > 9998 {
		return "", time.Time{}, time.Time{}, false
	}
	return raw, s, s.AddDate(0, 1, 0), true
}
func endlessLadder(w http.ResponseWriter, r *http.Request, db *sql.DB, user uint64) {
	season, since, until, ok := endlessSeason(r.URL.Query().Get("season"), time.Now())
	job := r.URL.Query().Get("job")
	if job == "" {
		job = "all"
	}
	if !ok || !endlessJobFilter.MatchString(job) {
		failure(w, 400, "bad")
		return
	}
	filter := "WHERE wave>0 AND score>0"
	args := []any{}
	if season != "all" {
		filter += " AND verified_at>=? AND verified_at<?"
		args = append(args, since.Format("2006-01-02"), until.Format("2006-01-02"))
	}
	if job != "all" {
		filter += " AND job=?"
		args = append(args, job)
	}
	args = append(args, user)
	// Exactly one highest score per character, higher cleared floor breaks a
	// score tie. Further ties are stable (first verified result, then row ID).
	query := `WITH all_verified AS (
 SELECT id, account_id, char_id, char_name, job, score, wave, verified_at,
 ROW_NUMBER() OVER (PARTITION BY account_id,char_id ORDER BY score DESC,wave DESC,verified_at,id) AS best_in_char
 FROM endless_verified_results ` + filter + `
 ), ranked AS (
 SELECT account_id,char_name,job,score,wave,
 ROW_NUMBER() OVER (ORDER BY score DESC,wave DESC,verified_at,id) AS rank_no
 FROM all_verified WHERE best_in_char=1
 ) SELECT account_id,char_name,job,score,wave,rank_no FROM ranked
 WHERE rank_no<=50 OR account_id=? ORDER BY rank_no`
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		failure(w, 500, "internal")
		return
	}
	defer rows.Close()
	top, me := []endlessLadderRow{}, []endlessLadderRow{}
	for rows.Next() {
		var x endlessLadderRow
		var id uint64
		if err = rows.Scan(&id, &x.Name, &x.Job, &x.Score, &x.Wave, &x.Rank); err != nil {
			failure(w, 500, "internal")
			return
		}
		x.Mine = id == user
		if x.Rank <= 50 {
			top = append(top, x)
		}
		if x.Mine {
			me = append(me, x)
		}
	}
	if rows.Err() != nil {
		failure(w, 500, "internal")
		return
	}
	reply(w, 200, map[string]any{"season": season, "rows": top, "me": me})
}
