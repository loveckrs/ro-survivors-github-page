package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

//go:embed recovery_schema.sql
var recoveryDDL string

func recoverySchema(db *sql.DB) error {
	for _, stmt := range strings.Split(recoveryDDL, ";") {
		if stmt = strings.TrimSpace(stmt); stmt != "" {
			table := strings.Fields(stmt)[5]
			var exists int
			if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?", table).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				if _, err := db.Exec(stmt); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type recoveryQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func accountRecoveryState(ctx context.Context, q recoveryQuery, id uint64) (any, error) {
	var state string
	err := q.QueryRowContext(ctx, "SELECT state FROM account_recovery WHERE account_id = ?", id).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return state, err
}

func recoveryDigest(answers []string) ([32]byte, bool) {
	if len(answers) != len(validRecoveryKeys) {
		return [32]byte{}, false
	}
	for i, answer := range answers {
		if !validRecoveryKeys[i][answer] {
			return [32]byte{}, false
		}
	}
	// Hash the delimited answer set before bcrypt; bcrypt inputs are capped at 72 bytes.
	return sha256.Sum256([]byte(strings.Join(answers, "\x00"))), true
}

func configuredRecovery(answers []string, declined bool) (string, []byte, error) {
	if declined {
		if len(answers) != 0 {
			return "", nil, errRecoveryBad
		}
		return "declined", nil, nil
	}
	if len(answers) == 0 {
		return "", nil, nil
	}
	digest, ok := recoveryDigest(answers)
	if !ok {
		return "", nil, errRecoveryBad
	}
	hash, err := bcrypt.GenerateFromPassword(digest[:], bcrypt.DefaultCost)
	return "set", hash, err
}

var errRecoveryBad = errors.New("invalid recovery data")

func makeAuthToken() (string, [32]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", [32]byte{}, err
	}
	token := hex.EncodeToString(raw[:])
	return token, sha256.Sum256([]byte(token)), nil
}

func stageAccountSession(ctx context.Context, tx *sql.Tx, id uint64, name string) (map[string]any, error) {
	token, digest, err := makeAuthToken()
	if err != nil {
		return nil, err
	}
	var rev uint64
	var doc []byte
	if err := tx.QueryRowContext(ctx, "SELECT rev,doc FROM account_saves WHERE account_id=? FOR UPDATE", id).Scan(&rev, &doc); err != nil {
		return nil, err
	}
	var saved map[string]json.RawMessage
	if err := json.Unmarshal(doc,&saved); err != nil { return nil,err }
	migrated, err := storyMigrateStored(ctx,tx,id,saved,&rev)
	if err != nil {return nil,err}
	if migrated != nil {doc=migrated}
	state, err := accountRecoveryState(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 30 DAY)", digest[:], id); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "name": name, "token": token, "rev": rev, "doc": json.RawMessage(doc), "recovery": state}, nil
}

type recoveryRequest struct {
	Name     string   `json:"name"`
	Password string   `json:"password"`
	Answers  []string `json:"answers"`
	Ticket   string   `json:"ticket"`
}

func readRecovery(w http.ResponseWriter, r *http.Request, req *recoveryRequest) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(req) != nil {
		failure(w, 400, "bad")
		return false
	}
	return true
}

func recoverySource(r *http.Request) [32]byte {
	// Deliberately ignore user-supplied X-Forwarded-For. The application currently
	// listens directly; a reverse proxy can enforce an additional edge limit.
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if a, err := netip.ParseAddr(host); err == nil {
		a = a.Unmap()
		if a.Is6() {
			host = netip.PrefixFrom(a, 64).Masked().String()
		} else {
			host = a.String()
		}
	}
	return sha256.Sum256([]byte(host))
}

func allowRecoverySource(ctx context.Context, db *sql.DB, source [32]byte) (bool, error) {
	tax, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tax.Rollback()
	const q = "INSERT INTO account_recovery_sources(source_hash,started_at,attempts) VALUES(?,UTC_TIMESTAMP(),1) ON DUPLICATE KEY UPDATE attempts=IF(started_at<=UTC_TIMESTAMP()-INTERVAL 1 HOUR,1,LEAST(attempts+1,31)),started_at=IF(started_at<=UTC_TIMESTAMP()-INTERVAL 1 HOUR,UTC_TIMESTAMP(),started_at)"
	if _, err = tax.ExecContext(ctx, q, source[:]); err != nil {
		return false, err
	}
	var attempts int
	if err = tax.QueryRowContext(ctx, "SELECT attempts FROM account_recovery_sources WHERE source_hash=?", source[:]).Scan(&attempts); err != nil {
		return false, err
	}
	if err = tax.Commit(); err != nil {
		return false, err
	}
	return attempts <= 30, nil
}

const recoveryMaxAttempts = 3
const recoveryAttemptPeriod = 7 * 24 * 60 * 60

// bcrypt compares the same computational cost when the username is absent or lacks
// questions. This constant is only for dummy comparisons; it is not a credential.
const recoveryDummy = "$2a$10$7EqJtq98hPqEX7fNZaFWoO5F2WKnfz8yR6hq8YVdrRvS5nKr4DLiG"

func registerRecoveryRoutes(mux *http.ServeMux, db *sql.DB, auth func(*http.Request) (uint64, error)) {
	configure := func(decline bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, err := auth(r)
			if err != nil {
				failure(w, 401, "session")
				return
			}
			var req recoveryRequest
			if !readRecovery(w, r, &req) {
				return
			}
			state, hash, err := configuredRecovery(req.Answers, decline)
			if errors.Is(err, errRecoveryBad) || state == "" {
				failure(w, 400, "bad")
				return
			}
			if err != nil {
				failure(w, 500, "internal")
				return
			}
			ctx := r.Context()
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				failure(w, 500, "internal")
				return
			}
			defer tx.Rollback()
			var lockedID uint64
			if err = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE id=? FOR UPDATE", id).Scan(&lockedID); err != nil {
				failure(w, 500, "internal")
				return
			}
			prev, err := accountRecoveryState(ctx, tx, id)
			if err != nil {
				failure(w, 500, "internal")
				return
			}
			if prev != nil {
				if prev == "declined" && !decline {
					failure(w, 409, "declined")
					return
				}
				if decline && prev == "declined" {
					reply(w, 200, map[string]bool{"ok": true})
					return
				}
				failure(w, 409, "bad")
				return
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO account_recovery(account_id,state,answer_hash) VALUES(?,?,?)", id, state, hash); err != nil || tx.Commit() != nil {
				failure(w, 500, "internal")
				return
			}
			reply(w, 200, map[string]bool{"ok": true})
		}
	}
	mux.HandleFunc("POST /api/questions", configure(false))
	mux.HandleFunc("POST /api/questions/decline", configure(true))
	mux.HandleFunc("POST /api/recover/check", func(w http.ResponseWriter, r *http.Request) {
		var req recoveryRequest
		if !readRecovery(w, r, &req) {
			return
		}
		name := strings.TrimSpace(req.Name)
		digest, valid := recoveryDigest(req.Answers)
		if !valid || len(name) < 3 || len(name) > 64 {
			failure(w, 400, "bad")
			return
		}
		ctx := r.Context()
		allowed, err := allowRecoverySource(ctx, db, recoverySource(r))
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		if !allowed {
			failure(w, 429, "slow")
			return
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		defer tx.Rollback()
		var id uint64
		var state string
		var answerHash []byte
		var tries int
		var elapsed sql.NullInt64
		var until sql.NullInt64
		err = tx.QueryRowContext(ctx, "SELECT id FROM accounts WHERE name=? FOR UPDATE", name).Scan(&id)
		if err == nil {
			err = tx.QueryRowContext(ctx, "SELECT state,answer_hash,attempts,TIMESTAMPDIFF(SECOND,started_at,UTC_TIMESTAMP()),TIMESTAMPDIFF(SECOND,'1970-01-01',started_at+INTERVAL 7 DAY) FROM account_recovery WHERE account_id=? FOR UPDATE", id).Scan(&state, &answerHash, &tries, &elapsed, &until)
		}
		if errors.Is(err, sql.ErrNoRows) || (err == nil && state != "set") {
			_ = bcrypt.CompareHashAndPassword([]byte(recoveryDummy), digest[:])
			reply(w, 401, map[string]any{"error": "wrongAnswers", "left": 2})
			return
		}
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		expired := !elapsed.Valid || elapsed.Int64 >= recoveryAttemptPeriod
		if expired {
			tries = 0
		}
		if tries >= recoveryMaxAttempts {
			reply(w, 429, map[string]any{"error": "recoverLimit", "until": until.Int64 * 1000})
			return
		}
		if bcrypt.CompareHashAndPassword(answerHash, digest[:]) != nil {
			tries++
			if _, err = tx.ExecContext(ctx, "UPDATE account_recovery SET attempts=?,started_at=IF(?,UTC_TIMESTAMP(),started_at) WHERE account_id=?", tries, expired, id); err != nil || tx.Commit() != nil {
				failure(w, 500, "internal")
				return
			}
			reply(w, 401, map[string]any{"error": "wrongAnswers", "left": recoveryMaxAttempts - tries})
			return
		}
		token, tokenHash, err := makeAuthToken()
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO account_recovery_tickets(account_id,token_hash,expires_at) VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 10 MINUTE) ON DUPLICATE KEY UPDATE token_hash=VALUES(token_hash),expires_at=VALUES(expires_at)", id, tokenHash[:]); err != nil || tx.Commit() != nil {
			failure(w, 500, "internal")
			return
		}
		reply(w, 200, map[string]string{"ticket": token})
	})
	mux.HandleFunc("POST /api/recover", func(w http.ResponseWriter, r *http.Request) {
		var req recoveryRequest
		if !readRecovery(w, r, &req) {
			return
		}
		if len(req.Password) < 8 || len(req.Password) > 72 {
			failure(w, 400, "bad")
			return
		}
		if _, err := hex.DecodeString(req.Ticket); len(req.Ticket) != 64 || err != nil {
			failure(w, 400, "ticket")
			return
		}
		ctx := r.Context()
		hash := sha256.Sum256([]byte(req.Ticket))
		var id uint64
		err := db.QueryRowContext(ctx, "SELECT account_id FROM account_recovery_tickets WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()", hash[:]).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			failure(w, 400, "ticket")
			return
		}
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		defer tx.Rollback()
		var name string
		if err = tx.QueryRowContext(ctx, "SELECT name FROM accounts WHERE id=? FOR UPDATE", id).Scan(&name); err != nil {
			failure(w, 500, "internal")
			return
		}
		var ticketOwner uint64
		err = tx.QueryRowContext(ctx, "SELECT account_id FROM account_recovery_tickets WHERE account_id=? AND token_hash=? AND expires_at>UTC_TIMESTAMP() FOR UPDATE", id, hash[:]).Scan(&ticketOwner)
		if errors.Is(err, sql.ErrNoRows) {
			failure(w, 400, "ticket")
			return
		}
		if err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE accounts SET password_hash=? WHERE id=?", passwordHash, id); err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=?", id); err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM account_recovery_tickets WHERE account_id=?", id); err != nil {
			failure(w, 500, "internal")
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE account_recovery SET started_at=NULL,attempts=0 WHERE account_id=?", id); err != nil {
			failure(w, 500, "internal")
			return
		}
		result, err := stageAccountSession(ctx, tx, id, name)
		if err != nil || tx.Commit() != nil {
			failure(w, 500, "internal")
			return
		}
		reply(w, 200, result)
	})
}
