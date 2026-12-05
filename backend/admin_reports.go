package main

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

//go:embed admin_schema.sql
var adminReportDDL string

func adminReportsSchema(db *sql.DB) error {
	for _, table := range []string{"player_reports", "player_report_limits"} {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", table).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			continue
		}
		for _, ddl := range strings.Split(adminReportDDL, ";") {
			ddl = strings.TrimSpace(ddl)
			if strings.HasPrefix(ddl, "CREATE TABLE IF NOT EXISTS "+table+" (") {
				if _, err := db.Exec(ddl); err != nil {
					return fmt.Errorf("建立檢舉資料表 %s 失敗: %w", table, err)
				}
				break
			}
		}
	}
	return nil
}

func storePlayerReport(ctx context.Context, db *sql.DB, reporter, target uint64, reporterName, targetName, why string) (bool, error) {
	if reporter == 0 || target == 0 || reporter == target || len(why) > 128 || !utf8.ValidString(why) {
		return false, nil
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "INSERT IGNORE INTO player_report_limits(reporter_id) VALUES(?)", reporter); err != nil {
		return false, err
	}
	var ready bool
	if err := tx.QueryRowContext(ctx, "SELECT until_at<=UTC_TIMESTAMP() FROM player_report_limits WHERE reporter_id=? FOR UPDATE", reporter).Scan(&ready); err != nil || !ready {
		return false, err
	}
	var dup int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM player_reports WHERE reporter_id=? AND target_id=? AND created_at>UTC_TIMESTAMP(3)-INTERVAL 1 HOUR LIMIT 1", reporter, target).Scan(&dup)
	if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO player_reports(reporter_id,target_id,reporter_character,target_character,reason) VALUES(?,?,?,?,?)", reporter, target, reporterName, targetName, why); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE player_report_limits SET until_at=UTC_TIMESTAMP()+INTERVAL 10 SECOND WHERE reporter_id=?", reporter); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
