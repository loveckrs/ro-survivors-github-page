package main

import (
	"context"
	"net/http"
	"time"
)

type adminArenaSolo struct {
	ID                     string
	AccountID              uint64
	Name, Character, State string
	Attempts               int
	CreatedAt              time.Time
}
type adminArenaGroup struct {
	ID                  string
	HostID              uint64
	Name                string
	Cleared             bool
	Eligible, Confirmed int
	HostConfirmed       bool
	CreatedAt           time.Time
}
type adminArenaMail struct {
	ID                        string
	AccountID                 uint64
	Name, RunKey, Mode, State string
	CreatedAt                 time.Time
	ReadAt, ClaimedAt         *time.Time
}

func (a *localAdmin) arenaHistory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	switch r.URL.Query().Get("mode") {
	case "solo":
		rows, e := a.db.QueryContext(ctx, `SELECT r.run_key,r.account_id,a.name,r.char_id,r.state,r.attempts,r.created_at
   FROM arena_runs r JOIN accounts a ON a.id=r.account_id ORDER BY r.created_at DESC,r.account_id DESC,r.run_key DESC LIMIT 100`)
		if e != nil {
			failure(w, 503, "database")
			return
		}
		defer rows.Close()
		out := make([]adminArenaSolo, 0)
		for rows.Next() {
			var v adminArenaSolo
			if e = rows.Scan(&v.ID, &v.AccountID, &v.Name, &v.Character, &v.State, &v.Attempts, &v.CreatedAt); e != nil {
				failure(w, 500, "database")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			failure(w, 500, "database")
			return
		}
		reply(w, 200, out)
	case "group":
		rows, e := a.db.QueryContext(ctx, `SELECT g.group_key,g.host_account,COALESCE(a.name,''),g.cleared,
   COALESCE(JSON_LENGTH(g.eligible),0),COALESCE(JSON_LENGTH(g.confirmations),0),
   COALESCE(JSON_UNQUOTE(JSON_EXTRACT(g.confirmations,CONCAT('$."',g.host_account,'"')))='true',0),g.created_at
   FROM arena_group_finishes g LEFT JOIN accounts a ON a.id=g.host_account
   ORDER BY g.created_at DESC,g.group_key DESC LIMIT 100`)
		if e != nil {
			failure(w, 503, "database")
			return
		}
		defer rows.Close()
		out := make([]adminArenaGroup, 0)
		for rows.Next() {
			var v adminArenaGroup
			if e = rows.Scan(&v.ID, &v.HostID, &v.Name, &v.Cleared, &v.Eligible, &v.Confirmed, &v.HostConfirmed, &v.CreatedAt); e != nil {
				failure(w, 500, "database")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			failure(w, 500, "database")
			return
		}
		reply(w, 200, out)
	case "mail":
		rows, e := a.db.QueryContext(ctx, `SELECT CAST(p.mail_id AS CHAR),p.account_id,a.name,p.run_key,
   CASE WHEN r.account_id IS NOT NULL THEN 'solo' WHEN g.group_key IS NOT NULL THEN 'group' ELSE 'unclassified' END,
   CASE WHEN m.id IS NULL THEN 'deleted' WHEN m.claimed_at IS NOT NULL THEN 'claimed'
        WHEN m.read_at IS NOT NULL THEN 'read' ELSE 'unread' END,p.created_at,m.read_at,m.claimed_at
   FROM arena_prizes p JOIN accounts a ON a.id=p.account_id
   LEFT JOIN arena_runs r ON r.account_id=p.account_id AND r.run_key=p.run_key
   LEFT JOIN op_runs o ON o.account_id=p.account_id AND o.run_key=p.run_key AND o.stage='mvp_arena'
   LEFT JOIN arena_group_finishes g ON g.group_key=o.group_key
   LEFT JOIN game_mail m ON m.id=p.mail_id AND m.account_id=p.account_id
   ORDER BY p.created_at DESC,p.mail_id DESC LIMIT 100`)
		if e != nil {
			failure(w, 503, "database")
			return
		}
		defer rows.Close()
		out := make([]adminArenaMail, 0)
		for rows.Next() {
			var v adminArenaMail
			if e = rows.Scan(&v.ID, &v.AccountID, &v.Name, &v.RunKey, &v.Mode, &v.State, &v.CreatedAt, &v.ReadAt, &v.ClaimedAt); e != nil {
				failure(w, 500, "database")
				return
			}
			out = append(out, v)
		}
		if rows.Err() != nil {
			failure(w, 500, "database")
			return
		}
		reply(w, 200, out)
	default:
		failure(w, 400, "mode")
	}
}
