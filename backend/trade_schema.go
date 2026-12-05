package main

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed trade_schema.sql
var tradeSchemaSQL string

func tradeSchema(db *sql.DB) error {
	tables := []string{"trade_wallets", "trade_gear", "trade_history"}
	for i, stmt := range strings.Split(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(tradeSchemaSQL), ";")), ";") {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", tables[i]).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(stmt); err != nil {
				return fmt.Errorf("建立交易資料表 %s 失敗，或請管理員執行 backend/trade_schema.sql: %w", tables[i], err)
			}
		}
	}
	return nil
}
