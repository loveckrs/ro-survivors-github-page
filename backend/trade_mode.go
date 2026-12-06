package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

//go:embed trade_mode_schema.sql
var tradeModeSQL string

type tradeMode struct {
	Mode       string     `json:"mode"`
	Generation uint64     `json:"generation"`
	Ready      bool       `json:"ready"`
	RulesReady bool       `json:"rulesReady"`
	Rules      tradeRules `json:"rules"`
}

func tradeModeSchema(db *sql.DB) error {
	for _, stmt := range strings.Split(tradeModeSQL, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if strings.HasPrefix(stmt, "CREATE TABLE IF NOT EXISTS ") {
			table := strings.Fields(stmt)[5]
			var n int
			if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", table).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				continue
			}
		}
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

type tradeModeReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readTradeMode(ctx context.Context, q tradeModeReader, lock bool) (tradeMode, error) {
	s := tradeMode{Mode: "original", Rules: defaultTradeRules()}
	query := "SELECT mode,generation FROM trade_mode WHERE id=1"
	if lock {
		query += " LOCK IN SHARE MODE"
	}
	err := q.QueryRowContext(ctx, query).Scan(&s.Mode, &s.Generation)
	if publicMissingMigration(err) || errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.Ready = true
	s.Rules, s.RulesReady, err = readTradeRules(ctx, q)
	return s, err
}

var tradeProtectedGear = func() map[int]bool {
	ids := map[int]bool{}
	for _, part := range strings.Split(os.Getenv("RO_TRADE_PROTECTED_GEAR_IDS"), ",") {
		if id, e := strconv.Atoi(strings.TrimSpace(part)); e == nil && id > 0 {
			ids[id] = true
		}
	}
	return ids
}()

func (s tradeMode) check(expected []uint64) error {
	if len(expected) > 0 && s.Generation != expected[0] {
		return tradeDenial{"rulesChanged", 0}
	}
	return nil
}

var tradeModeBus = struct {
	sync.Mutex
	subscribers map[chan uint64]struct{}
}{subscribers: make(map[chan uint64]struct{})}

func subscribeTradeMode() (<-chan uint64, func()) {
	c := make(chan uint64, 1)
	tradeModeBus.Lock()
	tradeModeBus.subscribers[c] = struct{}{}
	tradeModeBus.Unlock()
	return c, func() {
		tradeModeBus.Lock()
		delete(tradeModeBus.subscribers, c)
		tradeModeBus.Unlock()
	}
}
func pushTradeMode(revision uint64) {
	tradeModeBus.Lock()
	defer tradeModeBus.Unlock()
	for c := range tradeModeBus.subscribers {
		select {
		case c <- revision:
		default:
			select {
			case <-c:
			default:
			}
			c <- revision
		}
	}
}

func (a *localAdmin) tradeMode(w http.ResponseWriter, r *http.Request) {
	s, e := readTradeMode(r.Context(), a.db, false)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	reply(w, 200, s)
}
func (a *localAdmin) setTradeMode(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Mode       string          `json:"mode"`
		Generation uint64          `json:"generation"`
		Rules      json.RawMessage `json:"rules"`
	}
	if !readAdminJSON(w, r, &v) {
		return
	}
	if v.Mode != "open" && v.Mode != "original" {
		failure(w, 400, "mode")
		return
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	defer tx.Rollback()
	s := tradeMode{Ready: true}
	e = tx.QueryRow("SELECT mode,generation FROM trade_mode WHERE id=1 FOR UPDATE").Scan(&s.Mode, &s.Generation)
	if publicMissingMigration(e) || errors.Is(e, sql.ErrNoRows) {
		failure(w, 503, "tradeModeSchema")
		return
	}
	if e != nil {
		failure(w, 503, "database")
		return
	}
	if s.Generation != v.Generation {
		failure(w, 409, "tradeModeChanged")
		return
	}
	s.Rules, s.RulesReady, e = readTradeRules(r.Context(), tx)
	if e != nil {
		failure(w, 503, "database")
		return
	}
	rulesChanged := false
	if len(v.Rules) > 0 {
		if !s.RulesReady {
			failure(w, 503, "tradeModeSchema")
			return
		}
		rules, ok := parseTradeRules(v.Rules)
		if !ok {
			failure(w, 400, "tradeRules")
			return
		}
		rulesChanged = rules != s.Rules
		if rulesChanged {
			raw, _ := json.Marshal(rules)
			if _, e = tx.Exec("INSERT INTO trade_rule_settings(id,settings) VALUES(1,?) ON DUPLICATE KEY UPDATE settings=VALUES(settings)", raw); e != nil {
				failure(w, 503, "database")
				return
			}
			s.Rules = rules
		}
	}
	changed := v.Mode != s.Mode || rulesChanged
	if changed {
		s.Mode = v.Mode
		s.Generation++
		if _, e = tx.Exec("UPDATE trade_mode SET mode=?,generation=? WHERE id=1", s.Mode, s.Generation); e != nil {
			failure(w, 503, "database")
			return
		}
	}
	if e = tx.Commit(); e != nil {
		failure(w, 503, "database")
		return
	}
	if changed {
		pushTradeMode(s.Generation)
		log.Printf("本機管理台已更新交易設定：%s (revision %d)", s.Mode, s.Generation)
	}
	reply(w, 200, s)
}

func tradeOpenPiece(record ownedTradeGear) json.RawMessage { // immutable original proof remains separate
	if len(record.OpenRaw) > 0 {
		return record.OpenRaw
	}
	return record.Raw
}

func trackOpenPiece(tx *sql.Tx, p *tradePlayer, uid string, before, after json.RawMessage) error {
	record, ok := p.Ledger.Gear[uid]
	if !p.Ledger.Mode.Ready || !ok || (record.Status != 0 && record.Status != 1) {
		return nil
	}
	old, e1 := pieceOf(tradeOpenPiece(record))
	current, e2 := pieceOf(before)
	next, e3 := pieceOf(after)
	if e1 != nil || e2 != nil || e3 != nil || !sameTradePiece(old, current) || next.UID != old.UID || next.Item != old.Item {
		return nil
	}
	if _, e := tx.Exec("INSERT INTO trade_open_gear(uid,piece) VALUES(?,?) ON DUPLICATE KEY UPDATE piece=VALUES(piece)", uid, after); e != nil {
		return fmt.Errorf("record verified equipment change: %w", e)
	}
	record.OpenRaw = after
	p.Ledger.Gear[uid] = record
	return nil
}
