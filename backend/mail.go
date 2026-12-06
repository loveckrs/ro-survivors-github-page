package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

//go:embed mail_schema.sql
var mailDDL string

func mailSchema(db *sql.DB) error {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='game_mail'").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	if _, err := db.Exec(mailDDL); err != nil {
		return fmt.Errorf("建立郵件資料表失敗；可請管理員執行 backend/mail_schema.sql: %w", err)
	}
	return nil
}

type mailText struct {
	ES string `json:"es"`
	EN string `json:"en,omitempty"`
	ZH string `json:"zh,omitempty"`
}
type mailItem struct {
	ID      int64           `json:"id"`
	Kind    string          `json:"kind"`
	Title   mailText        `json:"title"`
	Body    mailText        `json:"body"`
	At      int64           `json:"at"`
	Read    bool            `json:"read"`
	Claimed bool            `json:"claimed"`
	Attach  json.RawMessage `json:"attach,omitempty"`
}
type mailView struct {
	Mail    []mailItem `json:"mail"`
	Unread  int        `json:"unread"`
	Pending int        `json:"pending"`
}

func readMail(ctx context.Context, db *sql.DB, id uint64) (mailView, error) {
	v := mailView{Mail: []mailItem{}}
	rows, err := db.QueryContext(ctx, "SELECT id,kind,title,body,attachment,created_at,read_at IS NOT NULL,claimed_at IS NOT NULL FROM game_mail WHERE account_id=? ORDER BY id DESC LIMIT 500", id)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var m mailItem
		var title, body []byte
		var at time.Time
		if err = rows.Scan(&m.ID, &m.Kind, &title, &body, &m.Attach, &at, &m.Read, &m.Claimed); err != nil {
			return v, err
		}
		if string(m.Attach) == "null" {
			m.Attach = nil
		}
		if json.Unmarshal(title, &m.Title) != nil || json.Unmarshal(body, &m.Body) != nil {
			return v, errors.New("invalid mail text")
		}
		m.At = at.UnixMilli()
		v.Mail = append(v.Mail, m)
		if !m.Read {
			v.Unread++
		}
		if !m.Claimed && len(m.Attach) > 0 {
			v.Pending++
		}
	}
	return v, rows.Err()
}
func mailReadAll(ctx context.Context, db *sql.DB, id uint64) error {
	_, err := db.ExecContext(ctx, "UPDATE game_mail SET read_at=CURRENT_TIMESTAMP WHERE account_id=? AND read_at IS NULL", id)
	return err
}
func mailDelete(ctx context.Context, db *sql.DB, id uint64, msg int64) (mailView, error) {
	r, err := db.ExecContext(ctx, "DELETE FROM game_mail WHERE account_id=? AND id=? AND (attachment IS NULL OR JSON_TYPE(attachment)='NULL' OR claimed_at IS NOT NULL)", id, msg)
	if err != nil {
		return mailView{}, err
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return mailView{}, errTradeMissing
	}
	return readMail(ctx, db, id)
}

type mailAttachment struct {
	Gear   []map[string]json.RawMessage `json:"gear"`
	Cards  map[int]int64                `json:"cards"`
	Ores   map[int]int64                `json:"ores"`
	Kafra  int64                        `json:"kafra"`
	Bound  bool                         `json:"bound"`
	Jewels map[string]int64             `json:"jewels"`
	Pets   []json.RawMessage            `json:"pets"`
}

func applyMailClaim(ctx context.Context, db *sql.DB, account uint64, msg int64) (map[string]any, error) {
	if msg < 1 {
		return nil, errTradeMissing
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var raw []byte
	var claimed bool
	e = tx.QueryRowContext(ctx, "SELECT attachment,claimed_at IS NOT NULL FROM game_mail WHERE id=? AND account_id=? FOR UPDATE", msg, account).Scan(&raw, &claimed)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, errTradeMissing
	}
	if e != nil {
		return nil, e
	}
	if claimed || len(raw) == 0 || string(raw) == "null" {
		return nil, errTradeMissing
	}
	var a mailAttachment
	if json.Unmarshal(raw, &a) != nil || !validTradeAmount(a.Kafra) || len(a.Gear) > 200 {
		return nil, errTradeMissing
	}
	p, e := tradeLoadPlayer(tx, account, true)
	if e != nil {
		return nil, e
	}
	if e = applyMailAttachment(tx, &p, a); e != nil {
		return nil, e
	}
	raw, e = updateTradeSave(tx, account, p.Save)
	if e != nil {
		return nil, e
	}
	if e = writeTradeWallet(tx, account, p.Ledger); e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE game_mail SET claimed_at=CURRENT_TIMESTAMP,read_at=COALESCE(read_at,CURRENT_TIMESTAMP) WHERE account_id=? AND id=?", account, msg); e != nil {
		return nil, e
	}
	var rev uint64
	if e = tx.QueryRowContext(ctx, "SELECT rev FROM account_saves WHERE account_id=?", account).Scan(&rev); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return map[string]any{"rev": rev, "doc": json.RawMessage(raw), "trade": tradePublic(p.Save, p.Ledger)}, nil
}

func applyMailAttachment(tx *sql.Tx, p *tradePlayer, a mailAttachment) error {
	p.Save.Kafra += a.Kafra
	if !a.Bound {
		p.Ledger.Kafra += a.Kafra
	}
	if !validTradeAmount(p.Save.Kafra) || !validTradeAmount(p.Ledger.Kafra) {
		return errTradeMissing
	}
	for cid, n := range a.Cards {
		if (cardSale(cid) == 0 && !(cid == arenaPrizeCard && a.Bound && n == 1)) || n <= 0 || !validTradeAmount(n) || !validTradeAmount(p.Save.Cards[cid]+n) {
			return errTradeMissing
		}
		p.Save.Cards[cid] += n
		if !a.Bound {
			p.Ledger.Cards[cid] += n
		}
	}
	if e := mailStashCounts(p.Save.stash, "materials", a.Ores, func(id int) bool {
		switch id {
		case 1010, 1011, 984, 985, 7620, 7619:
			return true
		}
		return false
	}); e != nil {
		return e
	}
	if e := mailStashCounts(p.Save.stash, "jewels", a.Jewels, func(id string) bool { return len(id) > 0 && len(id) <= 80 }); e != nil {
		return e
	}
	if e := mailAddPets(p.Save.doc, a.Pets); e != nil {
		return e
	}
	for _, g := range a.Gear {
		if g == nil {
			return errTradeMissing
		}
		key, e := opRandomUID()
		if e != nil {
			return e
		}
		uid := tradePrefix + key
		g["uid"], _ = json.Marshal(uid)
		if g["cards"] == nil {
			g["cards"] = json.RawMessage("[]")
		}
		raw, e := json.Marshal(g)
		if e != nil {
			return e
		}
		item, e := pieceOf(raw)
		if e != nil || gearSale(item) == 0 || item.Owner != "" {
			return errTradeMissing
		}
		for _, card := range item.Cards {
			if card != 0 && cardSale(card) == 0 {
				return errTradeMissing
			}
		}
		state := 0
		if a.Bound {
			state = 4
		}
		if _, e = tx.Exec("INSERT INTO trade_gear(uid,account_id,piece,state) VALUES(?,?,?,?)", uid, p.ID, raw, state); e != nil {
			return e
		}
		p.Ledger.Gear[uid] = ownedTradeGear{Raw: raw, Status: state}
		p.Save.Gear = append(p.Save.Gear, raw)
	}
	return nil
}

func mailStashCounts[K comparable](doc map[string]json.RawMessage, key string, in map[K]int64, check func(K) bool) error {
	if len(in) == 0 {
		return nil
	}
	out := map[K]int64{}
	if x := doc[key]; len(x) > 0 && json.Unmarshal(x, &out) != nil {
		return errTradeMissing
	}
	if out == nil {
		out = map[K]int64{}
	}
	for k, n := range in {
		if !check(k) || !validTradeAmount(n) || n <= 0 || !validTradeAmount(out[k]+n) {
			return errTradeMissing
		}
		out[k] += n
	}
	b, e := json.Marshal(out)
	if e != nil {
		return e
	}
	doc[key] = b
	return nil
}

func mailClaim(w http.ResponseWriter, r *http.Request, db *sql.DB, account uint64, id int64) {
	out, e := applyMailClaim(r.Context(), db, account, id)
	if errors.Is(e, errTradeMissing) {
		failure(w, 400, "missing")
		return
	}
	if e != nil {
		logTradeFailure("mail claim", e)
		failure(w, 500, "internal")
		return
	}
	reply(w, 200, out)
}

var mailPetsByItem = map[int]string{9001: "poring", 9004: "lunatic", 9002: "drops", 9005: "picky", 9009: "savage_babe", 9010: "baby_desert_wolf", 9011: "rocker", 9138: "familiar", 9069: "mastering", 9045: "whisper", 9012: "spore", 9013: "poison_spore", 9003: "poporing", 9015: "smokie", 9019: "dokebi", 9095: "nine_tail", 9103: "willow", 9088: "angeling", 9018: "munak", 9025: "bon_gun", 9020: "sohee", 9093: "hyegun", 9096: "cat_o_nine_tail", 9112: "moonlight", 9022: "petite", 9046: "goblin_leader", 9148: "dark_snake_lord"}

func mailAddPets(doc map[string]json.RawMessage, in []json.RawMessage) error {
	if len(in) == 0 {
		return nil
	}
	if len(in) > 100 {
		return errTradeMissing
	}
	d := map[string]json.RawMessage{}
	if raw := doc["pets.v1"]; len(raw) > 0 {
		var s string
		if json.Unmarshal(raw, &s) != nil || json.Unmarshal([]byte(s), &d) != nil || d == nil {
			return errTradeMissing
		}
	}
	pets := map[string]json.RawMessage{}
	if raw := d["pets"]; len(raw) > 0 && (json.Unmarshal(raw, &pets) != nil || pets == nil) {
		return errTradeMissing
	}
	for _, raw := range in {
		var item struct {
			Item int `json:"item"`
		}
		if json.Unmarshal(raw, &item) != nil {
			return errTradeMissing
		}
		key, ok := mailPetsByItem[item.Item]
		if !ok {
			return errTradeMissing
		}
		if len(pets[key]) == 0 {
			pets[key], _ = json.Marshal(map[string]int64{"intimacy": 250, "at": time.Now().UnixMilli()})
		}
	}
	var err error
	d["pets"], err = json.Marshal(pets)
	if err != nil {
		return err
	}
	out, err := json.Marshal(d)
	if err != nil {
		return err
	}
	doc["pets.v1"], err = json.Marshal(string(out))
	return err
}
