package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

var errGuestNameTaken = errors.New("guest character name is taken")

type guestImportCharacter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Dev  bool   `json:"dev"`
}

// The original register request carries the browser's save, whose values are
// JSON strings under storage keys. Keep the original data except for currencies
// that the registration form explicitly excludes. No trade ledger is created.
func prepareGuestImport(doc map[string]json.RawMessage, guest string) ([]guestImportCharacter, error) {
	if guest != "" {
		if len(guest) < 32 || len(guest) > 64 {
			return nil, errTradeMissing
		}
		if _, err := hex.DecodeString(guest); err != nil {
			return nil, errTradeMissing
		}
	}
	var chars []guestImportCharacter
	if v, ok := doc["characters.v1"]; ok {
		var src string
		if json.Unmarshal(v, &src) != nil || json.Unmarshal([]byte(src), &chars) != nil || len(chars) > 100 {
			return nil, errTradeMissing
		}
	}
	seenIDs := map[string]bool{}
	real := chars[:0]
	for _, ch := range chars {
		if ch.Dev {
			continue
		}
		ch.Name = strings.TrimSpace(ch.Name)
		if ch.ID == "" || len(ch.ID) > 128 || ch.Name == "" || utf8.RuneCountInString(ch.Name) > 64 || seenIDs[ch.ID] {
			return nil, errTradeMissing
		}
		seenIDs[ch.ID] = true
		real = append(real, ch)
	}
	sort.Slice(real, func(i, j int) bool { return real[i].Name < real[j].Name })
	if v, ok := doc["account.v1"]; ok {
		var src string
		var stash map[string]json.RawMessage
		if json.Unmarshal(v, &src) != nil || json.Unmarshal([]byte(src), &stash) != nil || stash == nil {
			return nil, errTradeMissing
		}
		stash["kafra"] = json.RawMessage("0")
		stash["materials"] = json.RawMessage("{}")
		raw, err := json.Marshal(stash)
		if err != nil {
			return nil, err
		}
		doc["account.v1"], err = json.Marshal(string(raw))
		if err != nil {
			return nil, err
		}
	}
	if _, err := storyMigrateLegacy(doc); err != nil {
		return nil, err
	}
	if _, err := decodeTradeSave(doc); err != nil {
		return nil, err
	}
	return real, nil
}

func registerGuestNames(ctx context.Context, tx *sql.Tx, accountID int64, key string, chars []guestImportCharacter) error {
	owner := fmt.Sprintf("a:%d", accountID)
	for _, ch := range chars {
		if key != "" {
			result, err := tx.ExecContext(ctx, "UPDATE character_names SET owner_key=? WHERE name=? AND owner_key=? AND char_id=?", owner, ch.Name, "g:"+key, ch.ID)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n == 1 {
				continue
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO character_names(name, owner_key, char_id) VALUES(?,?,?)", ch.Name, owner, ch.ID); err != nil {
			var my *mysql.MySQLError
			if errors.As(err, &my) && my.Number == 1062 {
				return errGuestNameTaken
			}
			return err
		}
	}
	return nil
}
