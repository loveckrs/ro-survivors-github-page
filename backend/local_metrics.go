package main

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed local_metrics.sql
var localMetricsDDL string

func localMetricsSchema(db *sql.DB) error {
	var n int
	if e := db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name='local_api_metrics'").Scan(&n); e != nil {
		return e
	}
	if n > 0 {
		return nil
	}
	if _, e := db.Exec(localMetricsDDL); e != nil {
		return fmt.Errorf("建立本地計數資料表失敗；可請管理員執行 backend/local_metrics.sql: %w", e)
	}
	return nil
}

// Keep local aggregate counts only; do not retain IP, URL, query string,
// device fingerprint or the diagnostic request body from the hosted client.
func recordLocalMetric(ctx context.Context, db *sql.DB, kind string) error {
	_, e := db.ExecContext(ctx, "INSERT INTO local_api_metrics(day,kind,total) VALUES(UTC_DATE(),?,1) ON DUPLICATE KEY UPDATE total=total+1", kind)
	return e
}
